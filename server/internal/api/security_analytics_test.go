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
	}); err != nil {
		t.Fatal(err)
	}

	// Query GET /api/billing/logs
	logsRec, logsOut := doAuthedJSON(t, s, http.MethodGet, "/api/billing/logs?range=7d&page=1&pageSize=50", tok, nil)
	if logsRec.Code != http.StatusOK {
		t.Fatalf("billing logs got %d: %s", logsRec.Code, logsRec.Body.String())
	}
	items, _ := logsOut["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("expected 2 usage log items, got %d", len(items))
	}
	// First item is newest (u_err_1 -> errorDetail present), second is u_ok_1 (errorDetail absent!)
	errItem := items[0].(map[string]any)
	okItem := items[1].(map[string]any)
	if errItem["status"] != "error" || errItem["errorDetail"] == nil {
		t.Fatalf("failed item missing errorDetail: %v", errItem)
	}
	if okItem["status"] != "ok" || okItem["errorDetail"] != nil {
		t.Fatalf("success item must NOT expose errorDetail: %v", okItem)
	}

	// Reactivate cooldown: 1st call 200, 2nd immediate call 429 with Retry-After
	r1, _ := doAuthedJSON(t, s, http.MethodPost, "/api/machines/reactivate", tok, nil)
	if r1.Code != http.StatusOK {
		t.Fatalf("1st reactivate got %d", r1.Code)
	}
	r2, r2Out := doAuthedJSON(t, s, http.MethodPost, "/api/machines/reactivate", tok, nil)
	if r2.Code != http.StatusTooManyRequests || r2.Header().Get("Retry-After") == "" {
		t.Fatalf("2nd reactivate got %d (%v), want 429 with Retry-After", r2.Code, r2Out)
	}

	// Relay traffic & Admin SLA & User Relay/Cloud Analytics
	rtRec, rtOut := doAuthedJSON(t, s, http.MethodGet, "/api/relay/traffic", tok, nil)
	if rtRec.Code != http.StatusOK || rtOut["monthlyQuotaBytes"] == nil {
		t.Fatalf("relay traffic got %d (%v)", rtRec.Code, rtOut)
	}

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

	rcRec, rcOut := doAuthedJSON(t, s, http.MethodGet, "/api/admin/users/"+adminUser.ID+"/relay-cloud-analytics", tok, nil)
	if rcRec.Code != http.StatusOK || rcOut["slaAvailability7dPct"] == nil {
		t.Fatalf("relay-cloud-analytics got %d (%v)", rcRec.Code, rcOut)
	}

	// Priority order sync via preferences -> overlay/config
	_, _ = doAuthedJSON(t, s, http.MethodPut, "/api/user/preferences", tok, map[string]any{
		"data": map[string]any{
			"connection": map[string]any{
				"direct":        true,
				"p2p":           true,
				"relay":         false,
				"priorityOrder": []string{"p2p", "direct"},
			},
		},
		"updatedAt": now.Format(time.RFC3339),
	})
	ovRec, ovOut := doAuthedJSON(t, s, http.MethodGet, "/api/overlay/config", tok, nil)
	if ovRec.Code != http.StatusOK {
		t.Fatalf("overlay/config got %d", ovRec.Code)
	}
	connCfg, _ := ovOut["connection"].(map[string]any)
	prio, _ := connCfg["priorityOrder"].([]any)
	if len(prio) != 2 || prio[0] != "p2p" || prio[1] != "direct" {
		t.Fatalf("overlay/config priorityOrder mismatch: %v", connCfg)
	}
}
