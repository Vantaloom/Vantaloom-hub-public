package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/vantaloom/hub/internal/auth"
)

func connectTestSignalingWS(t *testing.T, s *Server, httpURL, token, machineID string) *websocket.Conn {
	t.Helper()
	u := wsURL(httpURL, "/api/ws/signal?machineId="+machineID+"&token="+token)
	conn, _, err := websocket.DefaultDialer.Dial(u, nil)
	if err != nil {
		t.Fatalf("dial signaling ws for %s: %v", machineID, err)
	}
	waitFor(t, "signaling online "+machineID, func() bool {
		_, ok := s.signaling.MachineOnline(machineID, 0)
		return ok
	})
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestDirectionalTopology_UnidirectionalEdgesJumpHostAndOfflineDegrade(t *testing.T) {
	s, st := newRegisterTestServer(t, &recordingMailer{})
	s.signaling.SetMachineAuthorizer(func(userID, machineID string) bool {
		ok, err := st.UserCanReachMachine(userID, machineID)
		return err == nil && ok
	})

	hash, _ := auth.HashPassword("StrongPass123")
	user, err := st.CreateUser("Alice", "alice@qq.com", hash)
	if err != nil {
		t.Fatal(err)
	}
	adminUser, err := st.CreateUser("Admin", "admin@qq.com", hash)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetUserAdmin(adminUser.ID, true)

	userTok, _ := auth.GenerateToken(user.ID)
	adminTok, _ := auth.GenerateToken(adminUser.ID)

	mA, err := st.UpsertMachine(user.ID, "hw-node-a", "Workstation-A", "windows", "amd64", "192.168.1.10", "")
	if err != nil {
		t.Fatal(err)
	}
	mB, err := st.UpsertMachine(user.ID, "hw-node-b", "Gateway-B", "linux", "amd64", "192.168.1.20", "")
	if err != nil {
		t.Fatal(err)
	}
	mC, err := st.UpsertMachine(user.ID, "hw-node-c", "Airgapped-C", "darwin", "arm64", "10.0.0.30", "")
	if err != nil {
		t.Fatal(err)
	}

	// Bring A and B directly online on Hub signaling WS; C has no direct Hub WS!
	ts := httptest.NewServer(s)
	defer ts.Close()
	connA := connectTestSignalingWS(t, s, ts.URL, userTok, mA.ID)
	_ = connA
	connB := connectTestSignalingWS(t, s, ts.URL, userTok, mB.ID)

	// B reports via heartbeat that C is reachable through B as a jump-host!
	hbRec, _ := doAuthedJSON(t, s, http.MethodPost, "/api/machines/heartbeat", userTok, map[string]any{
		"machineId": mB.ID,
		"localIp":   "192.168.1.20",
		"transitNeighbors": []map[string]any{
			{"machineId": mC.ID, "transport": "lan", "rttMs": 4},
		},
	})
	if hbRec.Code != http.StatusOK {
		t.Fatalf("heartbeat got %d: %s", hbRec.Code, hbRec.Body.String())
	}

	// 1. Default: all 3 machines are isolated islands (0 edges); C shows hubViaMachineId = B!
	rec0, top0 := doAuthedJSON(t, s, http.MethodGet, "/api/machines/topology", userTok, nil)
	if rec0.Code != http.StatusOK {
		t.Fatalf("get topology got %d: %s", rec0.Code, rec0.Body.String())
	}
	edges0, _ := top0["edges"].([]any)
	if len(edges0) != 0 {
		t.Fatalf("expected 0 edges initially, got %d", len(edges0))
	}
	machines0, _ := top0["machines"].([]any)
	foundBridgedC := false
	for _, rawM := range machines0 {
		mm := rawM.(map[string]any)
		if mm["id"] == mC.ID {
			if mm["hubViaMachineId"] == mB.ID && mm["hubViaMachineName"] == "Gateway-B" {
				foundBridgedC = true
			}
		}
	}
	if !foundBridgedC {
		t.Fatalf("expected Airgapped-C to show hubViaMachineId=%s (Gateway-B), got %v", mB.ID, machines0)
	}

	// 2. Drag A -> C unidirectional request -> starts gray dashed ("pending", connected=false) and auto-infers jump-host B!
	createAC, createOut := doAuthedJSON(t, s, http.MethodPost, "/api/machines/topology/edges", userTok, map[string]any{
		"fromMachineId": mA.ID,
		"toMachineId":   mC.ID,
	})
	if createAC.Code != http.StatusCreated {
		t.Fatalf("create edge A->C got %d: %s", createAC.Code, createAC.Body.String())
	}
	topAfterDrag := createOut["topology"].(map[string]any)
	dragEdges := topAfterDrag["edges"].([]any)
	if len(dragEdges) != 1 {
		t.Fatalf("expected 1 unidirectional edge A->C, got %d", len(dragEdges))
	}
	eAC := dragEdges[0].(map[string]any)
	if eAC["authState"] != "pending" || eAC["connected"] != false {
		t.Fatalf("expected pending gray-dashed edge, got %v", eAC)
	}
	viaNames, _ := eAC["viaMachineNames"].([]any)
	if len(viaNames) != 1 || viaNames[0] != "Gateway-B" {
		t.Fatalf("expected jump-host viaMachineNames=[Gateway-B], got %v", eAC["viaMachineNames"])
	}

	// 3. Target approves A -> C and establishes link -> turns solid ("granted", connected=true, rttMs=11)
	updRec, updOut := doAuthedJSON(t, s, http.MethodPut, "/api/machines/topology/edges", userTok, map[string]any{
		"fromMachineId": mA.ID,
		"toMachineId":   mC.ID,
		"authState":     "granted",
		"connected":     true,
		"transport":     "quic-transit",
		"viaMachineIds": []string{mB.ID},
		"rttMs":         11,
		"txBytes":       65536,
		"rxBytes":       131072,
	})
	if updRec.Code != http.StatusOK {
		t.Fatalf("approve edge A->C got %d: %s", updRec.Code, updRec.Body.String())
	}
	solidEdge := updOut["topology"].(map[string]any)["edges"].([]any)[0].(map[string]any)
	if solidEdge["authState"] != "granted" || solidEdge["connected"] != true || solidEdge["rttMs"] != float64(11) {
		t.Fatalf("expected granted+connected solid edge, got %v", solidEdge)
	}

	// 3b. Telemetry PUT from initiator without authState/viaMachineIds MUST preserve granted + viaMachineIds!
	mATok, _ := auth.GenerateMachineToken(user.ID, mA.ID)
	telRec, telOut := doAuthedJSON(t, s, http.MethodPut, "/api/machines/topology/edges", mATok, map[string]any{
		"fromMachineId":       mA.ID,
		"toMachineId":         mC.ID,
		"connected":           true,
		"transport":           "mesh",
		"rttMs":               9,
		"txBytes":             99000,
		"rxBytes":             188000,
		"txBytesPerSec":       1024,
		"rxBytesPerSec":       2048,
		"lastHandshakeUnixMs": 1797600000000,
	})
	if telRec.Code != http.StatusOK {
		t.Fatalf("initiator telemetry PUT got %d: %s", telRec.Code, telRec.Body.String())
	}
	telEdge := telOut["topology"].(map[string]any)["edges"].([]any)[0].(map[string]any)
	if telEdge["authState"] != "granted" || telEdge["connected"] != true || telEdge["rttMs"] != float64(9) {
		t.Fatalf("telemetry PUT must NOT overwrite granted authState to pending, got %v", telEdge)
	}
	telVia, _ := telEdge["viaMachineNames"].([]any)
	if len(telVia) != 1 || telVia[0] != "Gateway-B" {
		t.Fatalf("telemetry PUT must preserve viaMachineIds, got %v", telEdge["viaMachineNames"])
	}
	if telEdge["txBytesPerSec"] != float64(1024) || telEdge["rxBytesPerSec"] != float64(2048) || telEdge["lastHandshakeUnixMs"] != float64(1797600000000) {
		t.Fatalf("telemetry PUT must expose real-time rates and latest handshake, got %v", telEdge)
	}
	if telEdge["diagnostics"] == "" {
		t.Fatalf("expected topology diagnostics to be populated, got %v", telEdge)
	}

	// 4. Admin creates reverse C -> A edge -> now dual opposite edges exist; deleting C -> A leaves A -> C intact!
	admCreate, _ := doAuthedJSON(t, s, http.MethodPost, "/api/admin/users/"+user.ID+"/topology/edges", adminTok, map[string]any{
		"fromMachineId": mC.ID,
		"toMachineId":   mA.ID,
	})
	if admCreate.Code != http.StatusCreated {
		t.Fatalf("admin create C->A got %d: %s", admCreate.Code, admCreate.Body.String())
	}
	admDel, admDelOut := doAuthedJSON(t, s, http.MethodDelete, "/api/admin/users/"+user.ID+"/topology/edges?from="+mC.ID+"&to="+mA.ID, adminTok, nil)
	if admDel.Code != http.StatusOK {
		t.Fatalf("admin delete C->A got %d", admDel.Code)
	}
	remEdges := admDelOut["topology"].(map[string]any)["edges"].([]any)
	if len(remEdges) != 1 || remEdges[0].(map[string]any)["fromMachineId"] != mA.ID {
		t.Fatalf("deleting C->A must preserve unidirectional A->C, got %v", remEdges)
	}

	// 5. Disconnect jump-host B -> C becomes unreachable, so granted edge A -> C dynamically degrades to red-dashed (connected=false)!
	_ = connB.Close()
	s.signaling.DisconnectMachine(mB.ID)
	degRec, degOut := doAuthedJSON(t, s, http.MethodGet, "/api/machines/topology", userTok, nil)
	if degRec.Code != http.StatusOK {
		t.Fatal(degRec.Code)
	}
	degEdge := degOut["edges"].([]any)[0].(map[string]any)
	if degEdge["authState"] != "granted" || degEdge["connected"] != false {
		t.Fatalf("expected offline jump-host to degrade granted edge to red-dashed (connected=false), got %v", degEdge)
	}

	// Test the public installer routes without depending on a live release.
	t.Setenv("HUB_RELEASES_DIR", "")
	upstream := fakeDownloadUpstream(t, new(atomic.Int32), new(atomic.Bool))
	defer upstream.Close()
	s.downloads = testDownloadsCache(upstream.URL)
	ps1Rec := httptest.NewRecorder()
	s.ServeHTTP(ps1Rec, httptest.NewRequest(http.MethodGet, "/install.ps1", nil))
	if ps1Rec.Code != http.StatusOK || !strings.Contains(ps1Rec.Body.String(), "-legacy") {
		t.Fatalf("GET /install.ps1 failed (%d): %s", ps1Rec.Code, ps1Rec.Body.String())
	}
	shRec := httptest.NewRecorder()
	s.ServeHTTP(shRec, httptest.NewRequest(http.MethodGet, "/install.sh", nil))
	if shRec.Code != http.StatusOK || !strings.Contains(shRec.Body.String(), "-legacy") {
		t.Fatalf("GET /install.sh failed (%d): %s", shRec.Code, shRec.Body.String())
	}

	// 7. H-07(1): Machine-scoped JWT for initiator mA MUST NOT be able to self-approve (`authState="granted"`) outbound edge `mA -> mB`!
	createAB, _ := doAuthedJSON(t, s, http.MethodPost, "/api/machines/topology/edges", userTok, map[string]any{
		"fromMachineId": mA.ID,
		"toMachineId":   mB.ID,
	})
	if createAB.Code != http.StatusCreated {
		t.Fatalf("create edge A->B got %d", createAB.Code)
	}
	tokA, _ := auth.GenerateMachineToken(user.ID, mA.ID)
	tokB, _ := auth.GenerateMachineToken(user.ID, mB.ID)
	tokC, _ := auth.GenerateMachineToken(user.ID, mC.ID)

	selfApproveRec, _ := doAuthedJSON(t, s, http.MethodPut, "/api/machines/topology/edges", tokA, map[string]any{
		"fromMachineId": mA.ID,
		"toMachineId":   mB.ID,
		"authState":     "granted",
		"connected":     true,
	})
	if selfApproveRec.Code != http.StatusForbidden {
		t.Fatalf("H-07(1) security regression: initiator machine token mA self-approved edge A->B (%d)!", selfApproveRec.Code)
	}
	unrelatedRec, _ := doAuthedJSON(t, s, http.MethodPut, "/api/machines/topology/edges", tokC, map[string]any{
		"fromMachineId": mA.ID,
		"toMachineId":   mB.ID,
		"connected":     true,
	})
	if unrelatedRec.Code != http.StatusForbidden {
		t.Fatalf("expected unrelated machine token mC to be 403 on A->B, got %d", unrelatedRec.Code)
	}
	deleteRec, _ := doAuthedJSON(t, s, http.MethodDelete, "/api/machines/topology/edges?from="+mA.ID+"&to="+mB.ID, tokC, nil)
	if deleteRec.Code != http.StatusForbidden {
		t.Fatalf("unrelated machine deletion returned %d", deleteRec.Code)
	}
	// Target machine token mB IS allowed to approve inbound edge `mA -> mB`, and initiator mA IS allowed to report telemetry without authState!
	targetApproveRec, _ := doAuthedJSON(t, s, http.MethodPut, "/api/machines/topology/edges", tokB, map[string]any{
		"fromMachineId": mA.ID,
		"toMachineId":   mB.ID,
		"authState":     "granted",
		"connected":     true,
	})
	if targetApproveRec.Code != http.StatusOK {
		t.Fatalf("expected target machine token mB to approve inbound A->B (200), got %d: %s", targetApproveRec.Code, targetApproveRec.Body.String())
	}
	telemetryRec, _ := doAuthedJSON(t, s, http.MethodPut, "/api/machines/topology/edges", tokA, map[string]any{
		"fromMachineId": mA.ID,
		"toMachineId":   mB.ID,
		"connected":     true,
		"rttMs":         4,
	})
	if telemetryRec.Code != http.StatusOK {
		t.Fatalf("expected initiator machine token mA to update telemetry without authState (200), got %d", telemetryRec.Code)
	}
}
