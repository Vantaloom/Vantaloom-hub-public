package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
)

func doAuthedJSON(t *testing.T, s *Server, method, path, token string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var reader *strings.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = strings.NewReader(string(raw))
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Host = "vanta.example.test"
	req.RemoteAddr = "127.0.0.1:50000"
	req.Header.Set("CF-Connecting-IP", "198.51.100.22")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

func TestSecurityAndAnalytics_DisableRevokeAndLogs(t *testing.T) {
	s, st := newRegisterTestServer(t, &recordingMailer{})
	auth.SetAccountChecker(st.UserExists)
	auth.SetTokenStateProvider(st)
	t.Cleanup(func() {
		auth.SetAccountChecker(nil)
		auth.SetTokenStateProvider(nil)
	})

	hash, _ := auth.HashPassword("StrongPass123")
	adminUser, err := st.CreateUser("Owner", "owner@qq.com", hash)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserAdmin(adminUser.ID, true); err != nil {
		t.Fatal(err)
	}
	member, err := st.CreateUser("Alice", "alice@qq.com", hash)
	if err != nil {
		t.Fatal(err)
	}

	adminTok, err := auth.GenerateToken(adminUser.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Member logs in normally -> security log recorded
	loginRec, loginOut := postJSON(t, s, "/api/auth/login", map[string]string{
		"email":    "alice@qq.com",
		"password": "StrongPass123",
	}, fromIP("198.51.100.88"))
	if loginRec.Code != http.StatusOK {
		t.Fatalf("member login got %d: %v", loginRec.Code, loginOut)
	}
	memberTok := loginOut["token"].(string)

	// Failed login attempt -> recorded in security logs
	failRec, _ := postJSON(t, s, "/api/auth/login", map[string]string{
		"email":    "alice@qq.com",
		"password": "wrong-password",
	}, fromIP("198.51.100.99"))
	if failRec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password got %d, want 401", failRec.Code)
	}

	// Admin freezes member -> existing JWT immediately 401, login 403 account_disabled
	rec, _ := doAuthedJSON(t, s, http.MethodPut, "/api/admin/users/"+member.ID+"/disabled", adminTok, map[string]bool{"disabled": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("disable user got %d: %s", rec.Code, rec.Body.String())
	}
	meRec, _ := doAuthedJSON(t, s, http.MethodGet, "/api/auth/me", memberTok, nil)
	if meRec.Code != http.StatusUnauthorized {
		t.Fatalf("disabled user JWT still accepted (%d), want 401", meRec.Code)
	}
	disabledLoginRec, disabledOut := postJSON(t, s, "/api/auth/login", map[string]string{
		"email":    "alice@qq.com",
		"password": "StrongPass123",
	}, fromIP("198.51.100.88"))
	if disabledLoginRec.Code != http.StatusForbidden || disabledOut["code"] != "account_disabled" {
		t.Fatalf("disabled login got %d (%v), want 403 account_disabled", disabledLoginRec.Code, disabledOut)
	}

	// Admin re-enables member -> fresh login succeeds, then revoke-sessions invalidates token
	rec, _ = doAuthedJSON(t, s, http.MethodPut, "/api/admin/users/"+member.ID+"/disabled", adminTok, map[string]bool{"disabled": false})
	if rec.Code != http.StatusOK {
		t.Fatalf("re-enable user got %d", rec.Code)
	}
	loginRec2, loginOut2 := postJSON(t, s, "/api/auth/login", map[string]string{
		"email":    "alice@qq.com",
		"password": "StrongPass123",
	}, fromIP("198.51.100.88"))
	if loginRec2.Code != http.StatusOK {
		t.Fatalf("re-enabled login got %d", loginRec2.Code)
	}
	freshTok := loginOut2["token"].(string)

	revRec, _ := doAuthedJSON(t, s, http.MethodPost, "/api/admin/users/"+member.ID+"/revoke-sessions", adminTok, nil)
	if revRec.Code != http.StatusOK {
		t.Fatalf("revoke sessions got %d", revRec.Code)
	}
	afterRevoke, _ := doAuthedJSON(t, s, http.MethodGet, "/api/auth/me", freshTok, nil)
	if afterRevoke.Code != http.StatusUnauthorized {
		t.Fatalf("revoked user token still accepted (%d), want 401", afterRevoke.Code)
	}

	// Security logs endpoint returns structured events
	secRec, secOut := doAuthedJSON(t, s, http.MethodGet, "/api/admin/users/"+member.ID+"/security-logs", adminTok, nil)
	if secRec.Code != http.StatusOK {
		t.Fatalf("security logs got %d: %s", secRec.Code, secRec.Body.String())
	}
	events, _ := secOut["events"].([]any)
	if len(events) < 3 {
		t.Fatalf("expected >= 3 security log events, got %d (%v)", len(events), secOut)
	}

	// Global token revocation invalidates even admin token without rotating JWT secret
	if _, err := st.RevokeAllTokens(); err != nil {
		t.Fatal(err)
	}
	globalCheck, _ := doAuthedJSON(t, s, http.MethodGet, "/api/auth/me", adminTok, nil)
	if globalCheck.Code != http.StatusUnauthorized {
		t.Fatalf("token before RevokeAllTokens still accepted (%d), want 401", globalCheck.Code)
	}
	// Newly issued token after RevokeAllTokens works
	newAdminTok, err := auth.GenerateToken(adminUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	okCheck, _ := doAuthedJSON(t, s, http.MethodGet, "/api/auth/me", newAdminTok, nil)
	if okCheck.Code != http.StatusOK {
		t.Fatalf("fresh token after RevokeAllTokens rejected (%d)", okCheck.Code)
	}
}

func TestSecurityAndAnalytics_UsageLogsCooldownAndSLA(t *testing.T) {
	s, st := newRegisterTestServer(t, &recordingMailer{})
	hash, _ := auth.HashPassword("StrongPass123")
	adminUser, err := st.CreateUser("Owner", "owner@qq.com", hash)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserAdmin(adminUser.ID, true); err != nil {
		t.Fatal(err)
	}
	tok, _ := auth.GenerateToken(adminUser.ID)

	// Seed 1 success usage record (errorDetail SHOULD be omitted) and 1 failed record (errorDetail PRESENT)
	now := time.Now().UTC()
	errDetailJSON := `{"httpStatus":429,"errorCode":"upstream_rate_limited","message":"429 Too Many Requests","requestId":"req_1","retryable":true}`
	if err := st.InsertUsageRecords([]models.UsageRecord{
		{
			ID:                "u_ok_1",
			UserID:            adminUser.ID,
			ModelID:           "claude-sonnet-4-6",
			Channel:           "official:Anthropic-Edge",
			InputTokens:       2000,
			OutputTokens:      500,
			CacheReadTokens:   8000,
			CacheCreateTokens: 0,
			CostMicro:         12000,
			LatencyMs:         1800,
			TTFTMs:            420,
			Success:           true,
			ErrorDetail:       errDetailJSON, // Even if passed accidentally, InsertUsageRecords strips details on success!
			CreatedAt:         now.Add(-5 * time.Minute),
		},
		{
			ID:          "u_err_1",
			UserID:      adminUser.ID,
			ModelID:     "claude-sonnet-4-6",
			Channel:     "official:Anthropic-Edge",
			LatencyMs:   950,
			TTFTMs:      950,
			Success:     false,
			ErrorDetail: errDetailJSON,
			CreatedAt:   now.Add(-2 * time.Minute),
		},
		{
			ID:           "u_ok_2",
			UserID:       adminUser.ID,
			ModelID:      "deepseek-v3.2",
			Channel:      "official:DeepSeek",
			InputTokens:  1200,
			OutputTokens: 300,
			CostMicro:    3500,
			LatencyMs:    1100,
			TTFTMs:       280,
			Success:      true,
			CreatedAt:    now.Add(-1 * time.Minute),
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Query GET /api/billing/logs unfiltered
	logsRec, logsOut := doAuthedJSON(t, s, http.MethodGet, "/api/billing/logs?range=7d&page=1&pageSize=50&tzOffset=480", tok, nil)
	if logsRec.Code != http.StatusOK {
		t.Fatalf("billing logs got %d: %s", logsRec.Code, logsRec.Body.String())
	}
	items, _ := logsOut["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("expected 3 usage log items, got %d", len(items))
	}
	// Newest is u_ok_2 (ok), second is u_err_1 (errorDetail present), third is u_ok_1 (errorDetail absent!)
	errItem := items[1].(map[string]any)
	okItem := items[2].(map[string]any)
	if errItem["status"] != "error" || errItem["errorDetail"] == nil {
		t.Fatalf("failed item missing errorDetail: %v", errItem)
	}
	if okItem["status"] != "ok" || okItem["errorDetail"] != nil {
		t.Fatalf("success item must NOT expose errorDetail: %v", okItem)
	}

	// Filtering by one model still returns ALL real models in availableModels
	filtRec, filtOut := doAuthedJSON(t, s, http.MethodGet, "/api/billing/logs?range=7d&model=deepseek-v3.2&tzOffset=480", tok, nil)
	if filtRec.Code != http.StatusOK {
		t.Fatalf("filtered billing logs got %d", filtRec.Code)
	}
	filtItems, _ := filtOut["items"].([]any)
	availModels, _ := filtOut["availableModels"].([]any)
	if len(filtItems) != 1 || len(availModels) != 2 {
		t.Fatalf("expected 1 filtered item and 2 availableModels, got items=%d avail=%v", len(filtItems), availModels)
	}

	// Admin analytics returns real daily rollup series
	anaRec, anaOut := doAuthedJSON(t, s, http.MethodGet, "/api/admin/usage/analytics?range=7d", tok, nil)
	if anaRec.Code != http.StatusOK {
		t.Fatalf("admin usage analytics got %d", anaRec.Code)
	}
	dailyPts, _ := anaOut["daily"].([]any)
	if len(dailyPts) < 7 {
		t.Fatalf("expected >= 7 daily points in admin analytics, got %v", anaOut["daily"])
	}

	// Admin SLA endpoint
	_, _ = st.SaveOfficialProvider(models.OfficialProvider{
		Name:     "Anthropic-Edge",
		BaseURL:  "https://api.example.com/v1",
		Protocol: "anthropic",
		Enabled:  true,
	})
	slaRec, slaOut := doAuthedJSON(t, s, http.MethodGet, "/api/admin/channels/sla", tok, nil)
	if slaRec.Code != http.StatusOK {
		t.Fatalf("admin sla got %d: %s", slaRec.Code, slaRec.Body.String())
	}
	chans, _ := slaOut["channels"].([]any)
	if len(chans) == 0 {
		t.Fatalf("expected >= 1 SLA channel, got %v", slaOut)
	}
	if ch0, ok := chans[0].(map[string]any); ok && ch0["endpointPingMs"] != float64(0) {
		t.Fatalf("expected unmeasured endpointPingMs=0, got %v", ch0["endpointPingMs"])
	}

	// Verify removed CloudSpace / Relay / Sync routes return 404 (not 200 fallback)
	for _, removed := range []string{"/api/relay/traffic", "/api/cloud-space/status", "/api/user/preferences"} {
		remRec, _ := doAuthedJSON(t, s, http.MethodGet, removed, tok, nil)
		if remRec.Code != http.StatusNotFound {
			t.Fatalf("removed endpoint %s returned %d, want 404", removed, remRec.Code)
		}
	}
}
