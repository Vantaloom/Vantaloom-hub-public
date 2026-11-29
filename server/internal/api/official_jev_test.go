package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/vantaloom/hub/internal/models"
)

// fakeJev 是一个假的 System One 端点：key 对就回答案与 usage，不对就 401。
type fakeJev struct {
	mu        sync.Mutex
	key       string
	hits      int
	lastModel any
	lastAuth  string
}

func (f *fakeJev) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		f.mu.Lock()
		f.hits++
		f.lastModel, f.lastAuth = m["model"], r.Header.Get("Authorization")
		ok := f.lastAuth == "Bearer "+f.key
		f.mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":"bad key"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"answers":{"q":{"noul":0.9}},"usage":{"input_tokens":2000000}}`))
	})
}

// waitSignal 读信令消息直到出现指定类型（其它消息如 presence 跳过）。
func waitSignal(t *testing.T, conn *websocket.Conn, msgType string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		conn.SetReadDeadline(deadline)
		_, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("等 %s 时读信令失败: %v", msgType, err)
		}
		var msg struct {
			Type string `json:"type"`
		}
		json.Unmarshal(data, &msg)
		if msg.Type == msgType {
			return
		}
	}
	t.Fatalf("没收到 %s", msgType)
}

func TestOfficialJevGatewayEndToEnd(t *testing.T) {
	os := setupOfficial(t)
	sig := dialSignal(t, os)
	defer sig.Close()

	good := &fakeJev{key: "jk-good-0001"}
	goodSrv := httptest.NewServer(good.handler())
	defer goodSrv.Close()
	bad := &fakeJev{key: "jk-other"}
	badSrv := httptest.NewServer(bad.handler())
	defer badSrv.Close()

	// 地址必须以 /systemone 结尾。
	if code, body := adminJSON(t, os, "PUT", "/api/admin/official/jev", map[string]any{
		"priceInputUsd": 0.5, "upstreams": []any{map[string]any{"baseUrl": goodSrv.URL + "/v1", "apiKey": "jk-good-0001", "enabled": true}},
	}); code != http.StatusBadRequest || !strings.Contains(string(body), "systemone") {
		t.Fatalf("地址校验: %d %s", code, body)
	}
	code, body := adminJSON(t, os, "PUT", "/api/admin/official/jev", map[string]any{
		"priceInputUsd": 0.5, "model": "jev-latest",
		"upstreams": []any{
			map[string]any{"baseUrl": badSrv.URL + "/v1/systemone", "apiKey": "jk-wrong", "enabled": true},
			map[string]any{"baseUrl": goodSrv.URL + "/v1/systemone/", "apiKey": "jk-good-0001", "enabled": true},
		},
	})
	if code != 200 || strings.Contains(string(body), "jk-good-0001") || !strings.Contains(string(body), `"available":true`) {
		t.Fatalf("保存 jev: %d %s", code, body)
	}
	waitSignal(t, sig, "official-catalog-changed")

	var saved struct {
		Jev models.OfficialJevConfig `json:"jev"`
	}
	json.Unmarshal(body, &saved)
	if len(saved.Jev.Upstreams) != 2 || !saved.Jev.Upstreams[1].APIKeySet || saved.Jev.Upstreams[1].KeyHint != "…0001" {
		t.Fatalf("上游回显: %+v", saved.Jev.Upstreams)
	}
	// 测试按钮：好的那条通，坏的那条报原因。
	if code, body := adminJSON(t, os, "POST", "/api/admin/official/jev/test", map[string]any{"id": saved.Jev.Upstreams[1].ID}); code != 200 || !strings.Contains(string(body), `"ok":true`) {
		t.Fatalf("测试好上游: %d %s", code, body)
	}
	if code, body := adminJSON(t, os, "POST", "/api/admin/official/jev/test", map[string]any{"id": saved.Jev.Upstreams[0].ID}); code != 200 || !strings.Contains(string(body), `"ok":false`) {
		t.Fatalf("测试坏上游: %d %s", code, body)
	}
	// 只改价格、密钥留空 = 沿用原密钥。
	if code, body := adminJSON(t, os, "PUT", "/api/admin/official/jev", map[string]any{
		"priceInputUsd": 0.5, "model": "jev-latest",
		"upstreams": []any{
			map[string]any{"id": saved.Jev.Upstreams[0].ID, "baseUrl": badSrv.URL + "/v1/systemone", "enabled": true},
			map[string]any{"id": saved.Jev.Upstreams[1].ID, "baseUrl": goodSrv.URL + "/v1/systemone", "enabled": true},
		},
	}); code != 200 || !strings.Contains(string(body), "…0001") {
		t.Fatalf("留空沿用密钥: %d %s", code, body)
	}

	// 套餐（5 小时额度 1 美元）+ 兑换：本账号的机器收到订阅变化。
	code, body = adminJSON(t, os, "POST", "/api/admin/plans", map[string]any{"name": "Lite", "quota5h": 1.0, "quota7d": 20.0, "cycleDays": 30})
	if code != 200 {
		t.Fatalf("create plan: %d %s", code, body)
	}
	var plan models.SubscriptionPlan
	json.Unmarshal(body, &plan)
	code, body = adminJSON(t, os, "POST", "/api/admin/redemption-codes", map[string]any{"kind": "plan", "planId": plan.ID, "count": 1})
	if code != 200 {
		t.Fatalf("create code: %d %s", code, body)
	}
	var codes struct{ Codes []string }
	json.Unmarshal(body, &codes)
	if code, body = jsonCall(t, os.srv.URL, "POST", "/api/billing/redeem", os.jwt, map[string]any{"code": codes.Codes[0]}); code != 200 {
		t.Fatalf("redeem: %d %s", code, body)
	}
	waitSignal(t, sig, "official-subscription-changed")

	// 目录里有 jev 的可用性与单价。
	code, body = jsonCall(t, os.srv.URL, "GET", "/api/official/catalog", os.jwt, nil)
	if code != 200 || !strings.Contains(string(body), `"jev":{"available":true,"priceInputMicro":500000}`) {
		t.Fatalf("catalog jev: %d %s", code, body)
	}

	sess, code, body := issueSession(t, os)
	if code != 200 {
		t.Fatalf("issue session: %d %s", code, body)
	}
	const path = "/api/official/v1/jev"
	reqBody := []byte(`{"model":"client-pick","state":{"x":1},"questions":{"q":{"type":"noul","instructions":"?"}}}`)
	resp, out := signedGatewayCall(t, os.srv.URL, sess, os.machineID, path, reqBody)
	if resp.StatusCode != 200 || !strings.Contains(string(out), `"noul":0.9`) {
		t.Fatalf("jev 网关: %d %s", resp.StatusCode, out)
	}
	good.mu.Lock()
	model, upAuth := good.lastModel, good.lastAuth
	good.mu.Unlock()
	if model != "jev-latest" || upAuth != "Bearer jk-good-0001" {
		t.Fatalf("上游请求：模型由 Hub 决定、带好密钥: model=%v auth=%q", model, upAuth)
	}

	// 计费：200 万输入 token × $0.5/百万 = 1 美元。
	st, _ := os.st.SubscriptionStatus(os.userID, time.Now().UTC())
	if st.Window5h.UsedMicro != 1_000_000 {
		t.Fatalf("jev 记账应为 1 USD: %+v", st.Window5h)
	}

	// 5 小时额度用完：429，带重置时间，且订阅到期前等得到（waitable）。
	resp, out = signedGatewayCall(t, os.srv.URL, sess, os.machineID, path, reqBody)
	if resp.StatusCode != http.StatusTooManyRequests || !strings.Contains(string(out), "quota_5h") ||
		!strings.Contains(string(out), `"waitable":true`) || !strings.Contains(string(out), "resetsAt") {
		t.Fatalf("额度用完: %d %s", resp.StatusCode, out)
	}
}
