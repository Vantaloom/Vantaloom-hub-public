package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/relay"
	"github.com/vantaloom/hub/internal/signaling"
	"github.com/vantaloom/hub/internal/store"
)

func init() {
	// Protected routes go through RequireAuth, so tests need a real JWT secret.
	auth.InitJWTSecret("api-test-secret")
}

// newAPITestServer builds a fully-wired API server backed by a temp store.
func newAPITestServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.New(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	sig := signaling.NewServer()
	s := NewServer(st, sig, relay.NewServer(""), t.TempDir(), t.TempDir(), "", "")
	return s, st
}

// bearer returns an Authorization header value carrying a valid JWT for userID.
func bearer(t *testing.T, userID string) string {
	t.Helper()
	tok, err := auth.GenerateToken(userID)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	return "Bearer " + tok
}

// TestHeartbeatPersistsOverlay proves the metadata heartbeat accepts
// overlayFingerprint + overlayEndpoints and persists them (LAN-only shape; the
// retired status/connectivity/peer_port fields are gone).
func TestHeartbeatPersistsOverlay(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")
	self, _ := st.UpsertMachine(u.ID, "hw-self", "self", "linux", "amd64", "10.0.0.1", "")
	target, _ := st.UpsertMachine(u.ID, "hw-tgt", "tgt", "windows", "amd64", "10.0.0.2", "")

	body := `{"machineId":"` + target.ID + `",` +
		`"publicIp":"203.0.113.8","localIp":"192.168.1.9",` +
		`"overlayFingerprint":"fp-xyz",` +
		`"overlayEndpoints":{"lan":["192.168.1.9"],"udpPort":5000}}`
	req := httptest.NewRequest(http.MethodPost, "/api/machines/heartbeat", strings.NewReader(body))
	req.Header.Set("Authorization", bearer(t, u.ID))
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("heartbeat status = %d, want 200 (body=%s)", rr.Code, rr.Body.String())
	}

	peers, err := st.ListPeerMachines(u.ID, self.ID, false)
	if err != nil {
		t.Fatalf("list peers: %v", err)
	}
	if len(peers) != 1 {
		t.Fatalf("want 1 peer, got %d", len(peers))
	}
	p := peers[0]
	if p.OverlayFingerprint != "fp-xyz" {
		t.Errorf("persisted fingerprint = %q, want fp-xyz", p.OverlayFingerprint)
	}
	machines, err := st.ListMachinesByUser(u.ID)
	if err != nil {
		t.Fatalf("list machines: %v", err)
	}
	for _, machine := range machines {
		if machine.ID != target.ID {
			continue
		}
		if machine.PublicIP == nil || *machine.PublicIP != "203.0.113.8" {
			t.Errorf("persisted public IP = %v, want 203.0.113.8", machine.PublicIP)
		}
		if machine.LocalIP != "192.168.1.9" {
			t.Errorf("persisted local IP = %q, want 192.168.1.9", machine.LocalIP)
		}
	}
	var ep struct {
		LAN     []string `json:"lan"`
		UDPPort int      `json:"udpPort"`
	}
	_ = json.Unmarshal(p.OverlayEndpoints, &ep)
	if ep.UDPPort != 5000 || len(ep.LAN) != 1 || ep.LAN[0] != "192.168.1.9" {
		t.Errorf("persisted endpoints = %s, want lan=[192.168.1.9] udpPort=5000", string(p.OverlayEndpoints))
	}
}

// TestPeerListOverlayJSON proves the exact wire JSON FetchWorkgroupMachines
// reads: each peer carries overlayFingerprint + overlayEndpoints (object), and
// none of the retired fields (virtualIp, peerPort, connectivity).
func TestPeerListOverlayJSON(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")
	self, _ := st.UpsertMachine(u.ID, "hw-self", "self", "linux", "amd64", "10.0.0.1", "")
	target, _ := st.UpsertMachine(u.ID, "hw-tgt", "tgt", "windows", "amd64", "10.0.0.2", "")
	_, _ = st.UpdateMachineHeartbeat(u.ID, target.ID, store.MachineHeartbeatUpdate{
		OverlayFingerprint:   "fp-1",
		OverlayEndpointsJSON: `{"lan":["10.0.0.5"],"udpPort":7000}`,
		UpdateOverlay:        true,
	})

	req := httptest.NewRequest(http.MethodGet, "/api/machines/peers?machineId="+self.ID, nil)
	req.Header.Set("Authorization", bearer(t, u.ID))
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("peers status = %d, want 200 (body=%s)", rr.Code, rr.Body.String())
	}

	var peers []map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &peers); err != nil {
		t.Fatalf("unmarshal peers: %v (body=%s)", err, rr.Body.String())
	}
	if len(peers) != 1 {
		t.Fatalf("want 1 peer, got %d: %s", len(peers), rr.Body.String())
	}
	p := peers[0]
	for _, retired := range []string{"virtualIp", "peerPort", "connectivity"} {
		if _, ok := p[retired]; ok {
			t.Errorf("peer JSON still exposes retired field %s: %s", retired, rr.Body.String())
		}
	}
	if p["overlayFingerprint"] != "fp-1" {
		t.Errorf("overlayFingerprint = %v, want fp-1", p["overlayFingerprint"])
	}
	ep, ok := p["overlayEndpoints"].(map[string]any)
	if !ok {
		t.Fatalf("overlayEndpoints not an object: %v", p["overlayEndpoints"])
	}
	if ep["udpPort"] != float64(7000) {
		t.Errorf("overlayEndpoints.udpPort = %v, want 7000", ep["udpPort"])
	}
	// Status and Reachable share one source (no live WS in this test → offline).
	if p["status"] != "offline" || p["reachable"] != false {
		t.Errorf("status/reachable = %v/%v, want offline/false", p["status"], p["reachable"])
	}
}

// TestHeartbeatRejectsForeignMachine proves a valid JWT cannot update another
// account's last heartbeat, IPs, or overlay routing identity by guessing its ID.
func TestHeartbeatRejectsForeignMachine(t *testing.T) {
	s, st := newAPITestServer(t)
	owner, _ := st.CreateUser("Owner", "owner@example.com", "hash")
	attacker, _ := st.CreateUser("Attacker", "attacker@example.com", "hash")
	self, _ := st.UpsertMachine(owner.ID, "hw-self", "self", "linux", "amd64", "10.0.0.1", "")
	target, _ := st.UpsertMachine(owner.ID, "hw-target", "target", "linux", "amd64", "10.0.0.2", "")
	oldPublicIP := "198.51.100.10"
	updated, err := st.UpdateMachineHeartbeat(owner.ID, target.ID, store.MachineHeartbeatUpdate{
		PublicIP:             &oldPublicIP,
		LocalIP:              "10.0.0.9",
		OverlayFingerprint:   "fp-old",
		OverlayEndpointsJSON: `{"lan":["10.0.0.9"],"udpPort":4100}`,
		UpdateOverlay:        true,
	})
	if err != nil || !updated {
		t.Fatalf("seed heartbeat: updated=%v err=%v", updated, err)
	}
	beforeMachines, _ := st.ListMachinesByUser(owner.ID)
	var beforeHeartbeat string
	for _, machine := range beforeMachines {
		if machine.ID == target.ID {
			beforeHeartbeat = machine.LastHeartbeat.String()
		}
	}

	body := `{"machineId":"` + target.ID + `",` +
		`"publicIp":"203.0.113.99","localIp":"10.9.9.9",` +
		`"overlayFingerprint":"fp-stolen",` +
		`"overlayEndpoints":{"lan":["10.9.9.9"],"udpPort":9999}}`
	req := httptest.NewRequest(http.MethodPost, "/api/machines/heartbeat", strings.NewReader(body))
	req.Header.Set("Authorization", bearer(t, attacker.ID))
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("foreign heartbeat status = %d, want 404 (body=%s)", rr.Code, rr.Body.String())
	}

	afterMachines, _ := st.ListMachinesByUser(owner.ID)
	for _, machine := range afterMachines {
		if machine.ID != target.ID {
			continue
		}
		if machine.PublicIP == nil || *machine.PublicIP != oldPublicIP {
			t.Errorf("public IP mutated by foreign heartbeat: %v", machine.PublicIP)
		}
		if machine.LocalIP != "10.0.0.9" {
			t.Errorf("local IP mutated by foreign heartbeat: %q", machine.LocalIP)
		}
		if machine.LastHeartbeat.String() != beforeHeartbeat {
			t.Errorf("last heartbeat mutated by foreign heartbeat: before=%s after=%s", beforeHeartbeat, machine.LastHeartbeat)
		}
	}
	peers, _ := st.ListPeerMachines(owner.ID, self.ID, false)
	if len(peers) != 1 {
		t.Fatalf("owner peers = %d, want 1", len(peers))
	}
	if peers[0].OverlayFingerprint != "fp-old" || string(peers[0].OverlayEndpoints) != `{"lan":["10.0.0.9"],"udpPort":4100}` {
		t.Errorf("overlay mutated by foreign heartbeat: fp=%q endpoints=%s", peers[0].OverlayFingerprint, peers[0].OverlayEndpoints)
	}
}

func TestHeartbeatClearsStaleOverlayWhenClientReportsNoNode(t *testing.T) {
	s, st := newAPITestServer(t)
	user, _ := st.CreateUser("Clear", "clear@example.com", "hash")
	target, _ := st.UpsertMachine(user.ID, "hw-clear", "clear", "android", "arm64", "127.0.0.1", "")
	updated, err := st.UpdateMachineHeartbeat(user.ID, target.ID, store.MachineHeartbeatUpdate{
		OverlayFingerprint:   "stale-fingerprint",
		OverlayEndpointsJSON: `{"lan":["10.0.0.8"],"udpPort":5000}`,
		UpdateOverlay:        true,
	})
	if err != nil || !updated {
		t.Fatalf("seed overlay: updated=%v err=%v", updated, err)
	}

	body := `{"machineId":"` + target.ID + `","overlayFingerprint":"","overlayEndpoints":{}}`
	req := httptest.NewRequest(http.MethodPost, "/api/machines/heartbeat", strings.NewReader(body))
	req.Header.Set("Authorization", bearer(t, user.ID))
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("clear heartbeat status = %d body=%s", rr.Code, rr.Body.String())
	}

	peers, err := st.ListPeerMachines(user.ID, "different-self", false)
	if err != nil || len(peers) != 1 {
		t.Fatalf("list cleared peer: peers=%v err=%v", peers, err)
	}
	if peers[0].OverlayFingerprint != "" || string(peers[0].OverlayEndpoints) != "{}" {
		t.Fatalf("stale overlay remained: fp=%q endpoints=%s", peers[0].OverlayFingerprint, peers[0].OverlayEndpoints)
	}
}

// TestOverlayConfigRoute proves the GET /api/overlay/config endpoint returns the
// relay coordinates from LOOM_RELAY_QUIC_ADDR / LOOM_RELAY_WSS_URL. When neither
// env var is set, relay is null (client treats relay as unavailable). The relay
// chain was re-added (内置进 Hub 主进程) after the 2026-07 network-layer rebuild.
func TestOverlayConfigRoute(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")

	// 无环境变量 → relay=null
	req := httptest.NewRequest(http.MethodGet, "/api/overlay/config", nil)
	req.Header.Set("Authorization", bearer(t, u.ID))
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("overlay config status = %d, want 200 (body=%s)", rr.Code, rr.Body.String())
	}
	var resp struct {
		Relay *struct {
			QUICAddr string `json:"quicAddr"`
			WSSURL   string `json:"wssUrl"`
		} `json:"relay"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v (body=%s)", err, rr.Body.String())
	}
	if resp.Relay != nil {
		t.Errorf("无环境变量时 relay 应为 null，got %+v", resp.Relay)
	}

	// 配了坐标但中继没跑起来 → 只下发 WSS，绝不下发死的 QUIC 坐标：客户端
	// 拿着它反复拨一个没人监听的端口，失败原因还查不出来（禁静默兜底）。
	t.Setenv("LOOM_RELAY_QUIC_ADDR", "relay.example.com:7343")
	t.Setenv("LOOM_RELAY_WSS_URL", "wss://relay.example.com/api/loom-relay")
	resp2 := getOverlayConfig(t, s, u.ID)
	if resp2.Relay == nil {
		t.Fatal("配置了 WSS 时 relay 不应为 null")
	}
	if resp2.Relay.QUICAddr != "" {
		t.Errorf("中继未运行时不应下发 quicAddr，got %q", resp2.Relay.QUICAddr)
	}
	if resp2.Relay.WSSURL != "wss://relay.example.com/api/loom-relay" {
		t.Errorf("wssUrl = %q, want wss://relay.example.com/api/loom-relay", resp2.Relay.WSSURL)
	}

	// 中继真跑起来 → 坐标照常下发（含派生的第二个 STUN 观测点）。
	running := relay.NewServer("127.0.0.1:0")
	if err := running.Start(t.Context()); err != nil {
		t.Fatalf("start relay: %v", err)
	}
	t.Cleanup(func() { running.Close() })
	sLive := NewServer(st, signaling.NewServer(), running, t.TempDir(), t.TempDir(), "", "")
	resp3 := getOverlayConfig(t, sLive, u.ID)
	if resp3.Relay == nil {
		t.Fatal("中继运行时 relay 不应为 null")
	}
	if resp3.Relay.QUICAddr != "relay.example.com:7343" {
		t.Errorf("quicAddr = %q, want relay.example.com:7343", resp3.Relay.QUICAddr)
	}
	if len(resp3.Relay.StunAddrs) != 2 {
		t.Errorf("stunAddrs = %v, want 2 个观测点", resp3.Relay.StunAddrs)
	}
	if resp3.Relay.RelaySPKI == "" {
		t.Error("中继运行时应下发 relaySpki 供客户端钉扎")
	}
}

// overlayConfigBody 是 /api/overlay/config 的响应形状（测试侧镜像）。
type overlayConfigBody struct {
	Relay *struct {
		QUICAddr  string   `json:"quicAddr"`
		WSSURL    string   `json:"wssUrl"`
		StunAddrs []string `json:"stunAddrs"`
		RelaySPKI string   `json:"relaySpki"`
	} `json:"relay"`
}

func getOverlayConfig(t *testing.T, s *Server, userID string) overlayConfigBody {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/overlay/config", nil)
	req.Header.Set("Authorization", bearer(t, userID))
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("overlay config status = %d, want 200 (body=%s)", rr.Code, rr.Body.String())
	}
	var body overlayConfigBody
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v (body=%s)", err, rr.Body.String())
	}
	return body
}

// Hub 的 UDP 端口对外关着时：中继照常运行（WSS、指纹都在），但不下发 QUIC 坐标；
// STUN 观测点换成公共服务器（打洞的牵头仍走 Hub 信令），顺序原样保留。
func TestOverlayConfigPublicSTUNAndHiddenQUIC(t *testing.T) {
	_, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")
	t.Setenv("LOOM_RELAY_QUIC_ADDR", "relay.example.com:7343")
	t.Setenv("LOOM_RELAY_WSS_URL", "wss://relay.example.com/api/loom-relay")
	t.Setenv("LOOM_RELAY_QUIC_ADVERTISE", "off")
	t.Setenv("LOOM_STUN_ADDRS", " stun.miwifi.com:3478, stun.cloudflare.com:3478 ,,stun.chat.bilibili.com:3478")

	running := relay.NewServer("127.0.0.1:0")
	if err := running.Start(t.Context()); err != nil {
		t.Fatalf("start relay: %v", err)
	}
	t.Cleanup(func() { running.Close() })
	s := NewServer(st, signaling.NewServer(), running, t.TempDir(), t.TempDir(), "", "")

	resp := getOverlayConfig(t, s, u.ID)
	if resp.Relay == nil {
		t.Fatal("relay 不应为 null")
	}
	if resp.Relay.QUICAddr != "" {
		t.Errorf("QUIC 坐标不该下发，got %q", resp.Relay.QUICAddr)
	}
	want := []string{"stun.miwifi.com:3478", "stun.cloudflare.com:3478", "stun.chat.bilibili.com:3478"}
	if strings.Join(resp.Relay.StunAddrs, ",") != strings.Join(want, ",") {
		t.Errorf("stunAddrs = %v, want %v", resp.Relay.StunAddrs, want)
	}
	if resp.Relay.WSSURL == "" || resp.Relay.RelaySPKI == "" {
		t.Errorf("WSS 中继与指纹照常下发，got wss=%q spki=%q", resp.Relay.WSSURL, resp.Relay.RelaySPKI)
	}
}
