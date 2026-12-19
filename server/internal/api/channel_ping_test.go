package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
)

func TestChannelSLA_AdaptiveWindowIdleAndRealPing(t *testing.T) {
	// Local HTTP server to test real TCP endpoint ping without external network dependency.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	rtt := probeEndpointRTT(context.Background(), ts.URL)
	if rtt < 1 {
		t.Fatalf("expected real TCP RTT >= 1ms for %s, got %d", ts.URL, rtt)
	}

	s, st := newRegisterTestServer(t, &recordingMailer{})
	hash, _ := auth.HashPassword("StrongPass123")
	adminUser, err := st.CreateUser("Owner", "owner@qq.com", hash)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetUserAdmin(adminUser.ID, true)
	tok, _ := auth.GenerateToken(adminUser.ID)

	// Provider A: only has calls 3 hours ago -> should auto-fallback to "24h" window!
	pA, err := st.SaveOfficialProvider(models.OfficialProvider{
		Name:     "Prov-24h",
		BaseURL:  ts.URL,
		Protocol: "openai-v1",
		APIKey:   "sk-test-a",
		Enabled:  true,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Provider B: 0 calls in 7 days -> sampleWindow "none", 100% availability/success, all history60 == "ok"
	_, err = st.SaveOfficialProvider(models.OfficialProvider{
		Name:     "Prov-Unused",
		BaseURL:  ts.URL,
		Protocol: "anthropic",
		APIKey:   "sk-test-b",
		Enabled:  true,
	})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	if err := st.InsertUsageRecords([]models.UsageRecord{
		{
			ID:           "sla_24h_1",
			UserID:       adminUser.ID,
			ModelID:      "gpt-test",
			Channel:      "official:" + pA.Name,
			InputTokens:  500,
			OutputTokens: 400,
			LatencyMs:    2400,
			TTFTMs:       400,
			Success:      true,
			CreatedAt:    now.Add(-3 * time.Hour),
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Run real synchronous probe once
	s.probeAllChannels(context.Background())

	rec, out := doAuthedJSON(t, s, http.MethodGet, "/api/admin/channels/sla", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/admin/channels/sla got %d: %s", rec.Code, rec.Body.String())
	}
	chans, _ := out["channels"].([]any)
	if len(chans) != 2 {
		t.Fatalf("expected 2 SLA channels, got %d", len(chans))
	}

	byName := map[string]map[string]any{}
	for _, raw := range chans {
		m := raw.(map[string]any)
		byName[m["name"].(string)] = m
	}

	chA := byName["Prov-24h"]
	if chA["sampleWindow"] != "24h" {
		t.Fatalf("Prov-24h sampleWindow = %v, want 24h", chA["sampleWindow"])
	}
	if chA["samples1h"] != float64(1) || chA["samples7d"] != float64(1) {
		t.Fatalf("Prov-24h samples mismatch: 1h=%v 7d=%v", chA["samples1h"], chA["samples7d"])
	}
	if chA["endpointPingMs"].(float64) < 1 {
		t.Fatalf("Prov-24h expected real endpointPingMs >= 1, got %v", chA["endpointPingMs"])
	}
	if chA["avgTps"].(float64) <= 0 || chA["firstTokenP50Sec"].(float64) <= 0 {
		t.Fatalf("Prov-24h expected non-zero avgTps and TTFT, got tps=%v ttft=%v", chA["avgTps"], chA["firstTokenP50Sec"])
	}

	chB := byName["Prov-Unused"]
	if chB["sampleWindow"] != "none" || chB["samples7d"] != float64(0) {
		t.Fatalf("Prov-Unused expected sampleWindow=none samples7d=0, got %v", chB)
	}
	if chB["availability7dPct"] != float64(100) || chB["successRate1hPct"] != float64(100) {
		t.Fatalf("Prov-Unused expected 100%% avail/success, got avail=%v succ=%v", chB["availability7dPct"], chB["successRate1hPct"])
	}
	histB, _ := chB["history60"].([]any)
	if len(histB) != 60 || histB[0] != "ok" || histB[59] != "ok" {
		t.Fatalf("Prov-Unused history60 should be ok (green), got len=%d first=%v", len(histB), histB[0])
	}
}
