package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/official"
)

// 云端系统提示可开关（Vantaloom-hub#9）：关掉之后转发不再加这段话，内容照旧留着；再打开就回来。
func TestOfficialPreambleSwitch(t *testing.T) {
	os := setupOfficial(t)
	sig := dialSignal(t, os)
	defer sig.Close()
	code, body := adminJSON(t, os, "POST", "/api/admin/plans", map[string]any{"name": "Pro", "quota5h": 5.0, "quota7d": 20.0, "cycleDays": 30})
	if code != 200 {
		t.Fatalf("create plan: %d %s", code, body)
	}
	var plan models.SubscriptionPlan
	json.Unmarshal(body, &plan)
	_, body = adminJSON(t, os, "POST", "/api/admin/redemption-codes", map[string]any{"kind": "plan", "planId": plan.ID, "count": 1})
	var codes struct{ Codes []string }
	json.Unmarshal(body, &codes)
	if code, body = jsonCall(t, os.srv.URL, "POST", "/api/billing/redeem", os.jwt, map[string]any{"code": codes.Codes[0]}); code != 200 {
		t.Fatalf("redeem: %d %s", code, body)
	}
	sess, code, body := issueSession(t, os)
	if code != 200 {
		t.Fatalf("issue session: %d %s", code, body)
	}
	const path = "/api/official/v1/chat/completions"
	reqBody := []byte(`{"model":"vm-gpt","stream":true,"messages":[{"role":"system","content":"core"},{"role":"user","content":"ping"}]}`)
	firstSystem := func() string {
		t.Helper()
		resp, out := signedGatewayCall(t, os.srv.URL, sess, os.machineID, path, reqBody)
		if resp.StatusCode != 200 {
			t.Fatalf("gateway: %d %s", resp.StatusCode, out)
		}
		os.up.mu.Lock()
		defer os.up.mu.Unlock()
		return os.up.lastBody["messages"].([]any)[0].(map[string]any)["content"].(string)
	}

	// 默认开着。
	if got := firstSystem(); !strings.HasPrefix(got, official.DefaultPreamble) {
		t.Fatalf("默认应加云端提示: %q", got)
	}
	code, body = adminJSON(t, os, "GET", "/api/admin/official/preamble", nil)
	if code != 200 || !strings.Contains(string(body), `"enabled":true`) {
		t.Fatalf("GET 默认开: %d %s", code, body)
	}

	// 改一段自定义内容，再关掉：转发不加，内容还在。
	if code, body = adminJSON(t, os, "PUT", "/api/admin/official/preamble", map[string]any{"preamble": "自定义提示"}); code != 200 {
		t.Fatalf("set text: %d %s", code, body)
	}
	if code, body = adminJSON(t, os, "PUT", "/api/admin/official/preamble", map[string]any{"enabled": false}); code != 200 ||
		!strings.Contains(string(body), `"enabled":false`) || !strings.Contains(string(body), "自定义提示") {
		t.Fatalf("关开关: %d %s", code, body)
	}
	if got := firstSystem(); got != "core" {
		t.Fatalf("关掉后系统提示应原样: %q", got)
	}

	// 再打开：用的还是那段自定义内容。
	if code, body = adminJSON(t, os, "PUT", "/api/admin/official/preamble", map[string]any{"enabled": true}); code != 200 {
		t.Fatalf("开开关: %d %s", code, body)
	}
	if got := firstSystem(); !strings.HasPrefix(got, "自定义提示") || !strings.HasSuffix(got, "core") {
		t.Fatalf("打开后应加回自定义内容: %q", got)
	}

	// 什么都不给：400。
	if code, _ = adminJSON(t, os, "PUT", "/api/admin/official/preamble", map[string]any{}); code != http.StatusBadRequest {
		t.Fatalf("空请求应 400: %d", code)
	}
}
