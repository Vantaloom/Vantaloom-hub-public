package api

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/vantaloom/hub/internal/directtls"
	"github.com/vantaloom/hub/internal/store"
)

func TestMachineIngress(t *testing.T) {
	s, _ := newAPITestServer(t)
	s.ConfigureOfficialDirect(func() (string, string) { return "https://192.0.2.10:18443/api/official/v1", strings.Repeat("a", 64) })
	h := s.MachineIngress()
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/api/health", 200}, {"GET", "/api/admin/stats", 404}, {"GET", "/", 404},
		{"GET", "/api/extension-docs", 404}, {"GET", "/api/machines/topology", 401},
		{"POST", "/api/auth/login", 404}, {"POST", "/api/official/v1/chat/completions", 401},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(tc.method, tc.path, nil)
		r.Header.Set("CF-Connecting-IP", "192.0.2.12")
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("%s got %d", tc.path, w.Code)
		}
		if tc.path == "/api/health" && (w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), "192.0.2.10:18443") || r.Header.Get("CF-Connecting-IP") != "") {
			t.Fatal("invalid direct health")
		}
	}
	r := httptest.NewRequest(http.MethodPost, "/api/connect", nil)
	r.ContentLength = 2 << 20
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 413 {
		t.Fatal(w.Code)
	}
}

func checkDirectGateway(t *testing.T, os officialSetup, sess issuedSession, path string, body []byte) {
	t.Helper()
	listener := directtls.NewServer()
	listener.SetDirectHandler("/api/", os.s.MachineIngress())
	addr, err := listener.ReconfigureDirect(t.Context(), "127.0.0.1:0", "127.0.0.1:18443")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.StopDirect()
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(cs tls.ConnectionState) error {
		if fmt.Sprintf("%x", sha256.Sum256(cs.PeerCertificates[0].RawSubjectPublicKeyInfo)) != listener.SPKIFingerprint() {
			return fmt.Errorf("unexpected Hub key")
		}
		return nil
	}}
	base := "https://" + addr.String()
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}, Timeout: 5 * time.Second}
	defer client.CloseIdleConnections()
	response, data := signedGatewayCallWithClient(t, client, base, sess, os.machineID, path, body)
	if response.StatusCode != 200 || !bytes.Contains(data, []byte("pong")) || !bytes.Contains(data, []byte("[DONE]")) || !strings.Contains(response.Header.Get("Content-Type"), "event-stream") {
		t.Fatalf("direct VMH stream HTTP %d", response.StatusCode)
	}
	dialer := websocket.Dialer{TLSClientConfig: cfg, HandshakeTimeout: 3 * time.Second}
	endpoint := "wss://" + addr.String() + "/api/ws/signal?machineId=" + os.machineID
	headers := http.Header{"Authorization": {"Bearer " + os.jwt}, "Origin": {"https://other.invalid"}}
	if conn, res, err := dialer.Dial(endpoint, headers); err == nil || res == nil || res.StatusCode != 403 {
		if conn != nil {
			conn.Close()
		}
		t.Fatal("expected cross-origin request to be refused")
	}
	headers.Set("Origin", base)
	conn, _, err := dialer.Dial(endpoint, headers)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
}

func TestMachineIngressRequiresObservedSource(t *testing.T) {
	os := setupOfficial(t)
	os.s.ConfigureOfficialDirect(func() (string, string) { return "https://192.0.2.1:18443/api/official/v1", strings.Repeat("b", 64) })
	key, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(key)
	if err != nil {
		t.Fatal(err)
	}
	fp := fmt.Sprintf("%x", sha256.Sum256(der))
	ok, err := os.st.UpdateMachineHeartbeat(os.userID, os.machineID, store.MachineHeartbeatUpdate{UpdateOverlay: true, OverlayFingerprint: fp, OverlayEndpointsJSON: "{}"})
	if !ok || err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	peer, err := os.st.UpsertMachine(os.userID, "hw-2", "peer", "linux", "amd64", "10.0.0.2", "")
	if err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().UnixMilli()
	send := func(handler http.Handler, action string, remote string) *httptest.ResponseRecorder {
		stamp++
		payload, err := json.Marshal(publicCommand{Action: action, Machine: os.machineID, Port: 12345, Stamp: stamp, Limit: 1, Mbps: 1, Allowed: []string{peer.ID}})
		if err != nil {
			t.Fatal(err)
		}
		signature := ed25519.Sign(priv, append([]byte("loomnet-public-v1\n"), payload...))
		raw, err := json.Marshal(publicEnvelope{Key: hex.EncodeToString(key), Payload: payload, Signature: signature})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/api/machines/public", bytes.NewReader(raw))
		req.RemoteAddr = remote
		req.Header.Set("Authorization", "Bearer "+os.jwt)
		req.Header.Set("CF-Connecting-IP", "8.8.8.8")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	direct := os.s.MachineIngress()
	for _, action := range []string{"test", "publish"} {
		if r := send(os.s, action, "127.0.0.1:1234"); r.Code != 400 || !strings.Contains(r.Body.String(), "直连端口") {
			t.Fatal(r.Code, r.Body.String())
		}
	}
	if r := send(direct, "test", "127.0.0.1:1234"); r.Code != 400 || !strings.Contains(r.Body.String(), "未直接观察") {
		t.Fatal(r.Code, r.Body.String())
	}
	// Pre-seed a verified lease so the test never dials the Internet.
	os.s.publicNet.leases[os.userID+"/"+os.machineID] = publicLease{FP: fp, Seen: time.Now(), Checked: time.Now(), Address: "8.8.8.8:12345"}
	if r := send(direct, "publish", "8.8.8.8:2345"); r.Code != 200 || !strings.Contains(r.Body.String(), `"Published":true`) {
		t.Fatal(r.Code, r.Body.String())
	}
	if r := send(os.s, "sync", "127.0.0.1:1234"); r.Code != 400 || !strings.Contains(r.Body.String(), "直连端口") {
		t.Fatal(r.Code, r.Body.String())
	}
}
