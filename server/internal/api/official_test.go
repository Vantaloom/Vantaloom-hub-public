package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/official"
	"github.com/vantaloom/hub/internal/store"
)

// fakeUpstream 是一个假的 OpenAI 兼容供应商：记下收到的请求，回一段带 usage 的流。
type fakeUpstream struct {
	mu       sync.Mutex
	lastBody map[string]any
	lastAuth string
	lastPath string
}

func (f *fakeUpstream) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"data":[{"id":"gpt-up"},{"id":"other","context_length":128000}]}`))
			return
		}
		body, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		f.mu.Lock()
		f.lastBody, f.lastAuth, f.lastPath = m, r.Header.Get("Authorization"), r.URL.Path
		f.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"pong\"}}]}\n\n"))
		w.Write([]byte("data: {\"choices\":[],\"usage\":{\"prompt_tokens\":1000000,\"completion_tokens\":100000,\"prompt_tokens_details\":{\"cached_tokens\":600000}}}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	})
}

type officialSetup struct {
	srv       *httptest.Server
	s         *Server
	st        *store.Store
	userID    string
	machineID string
	jwt       string
	admin     string
	up        *fakeUpstream
}

func adminJSON(t *testing.T, os officialSetup, method, path string, body any) (int, []byte) {
	t.Helper()
	return jsonCall(t, os.srv.URL, method, path, os.admin, body)
}

func jsonCall(t *testing.T, base, method, path, token string, body any) (int, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, base+path, rdr)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

// setupOfficial：管理员配好一个供应商 + 一个官方模型 + 一个套餐，普通用户的机器在线。
func setupOfficial(t *testing.T) officialSetup {
	t.Helper()
	s, st := newAPITestServer(t)
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	up := &fakeUpstream{}
	upSrv := httptest.NewServer(up.handler())
	t.Cleanup(upSrv.Close)

	adminUser, _ := st.CreateUser("admin", "admin@example.com", "h")
	if err := st.SetUserAdmin(adminUser.ID, true); err != nil {
		t.Fatal(err)
	}
	adminJWT, _ := auth.GenerateToken(adminUser.ID)
	u, _ := st.CreateUser("al", "al@example.com", "h")
	m, _ := st.UpsertMachine(u.ID, "hw-1", "box", "linux", "amd64", "10.0.0.1", "")
	jwt, _ := auth.GenerateToken(u.ID)
	os := officialSetup{srv: srv, s: s, st: st, userID: u.ID, machineID: m.ID, jwt: jwt, admin: adminJWT, up: up}

	code, body := adminJSON(t, os, "POST", "/api/admin/official/providers", map[string]any{
		"name": "Up", "baseUrl": upSrv.URL + "/v1/", "protocol": "openai-v1", "apiKey": "sk-upstream",
	})
	if code != 200 {
		t.Fatalf("create provider: %d %s", code, body)
	}
	var p models.OfficialProvider
	json.Unmarshal(body, &p)
	if strings.Contains(string(body), "sk-upstream") {
		t.Fatal("供应商密钥绝不能出现在响应里")
	}
	code, body = adminJSON(t, os, "POST", "/api/admin/official/fetch-models", map[string]any{"providerId": p.ID})
	if code != 200 || !strings.Contains(string(body), "gpt-up") || !strings.Contains(string(body), `"contextK":128`) {
		t.Fatalf("fetch models: %d %s", code, body)
	}
	code, body = adminJSON(t, os, "POST", "/api/admin/official/models", map[string]any{"models": []any{map[string]any{
		"id": "vm-gpt", "providerId": p.ID, "upstreamModel": "gpt-up", "contextK": 200,
		"priceInput": 2.0, "priceOutput": 8.0, "priceCacheRead": 0.5, "priceCacheWrite": 0,
	}}})
	if code != 200 {
		t.Fatalf("create model: %d %s", code, body)
	}
	return os
}

func dialSignal(t *testing.T, os officialSetup) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(wsURL(os.srv.URL, "/api/ws/signal?machineId="+os.machineID+"&token="+os.jwt), nil)
	if err != nil {
		t.Fatalf("dial signaling: %v", err)
	}
	waitFor(t, "machine online", func() bool {
		_, ok := os.s.signaling.MachineOnline(os.machineID, 0)
		return ok
	})
	return conn
}

type issuedSession struct {
	SessionID string `json:"sessionId"`
	Secret    string `json:"secret"`
}

func issueSession(t *testing.T, os officialSetup) (issuedSession, int, []byte) {
	t.Helper()
	code, body := jsonCall(t, os.srv.URL, "POST", "/api/official/session", os.jwt, map[string]any{"machineId": os.machineID, "runtime": "0.20.0/test"})
	var sess issuedSession
	json.Unmarshal(body, &sess)
	return sess, code, body
}

// gatewayNonceSeq 让每次调用的 nonce 都不同：只用纳秒时间戳的话，Windows 的时钟粒度下
// 连着两次调用会拿到同一个值，被网关当成重放（「nonce reused」，偶发）。
var gatewayNonceSeq atomic.Int64

func signedGatewayCall(t *testing.T, base string, sess issuedSession, machineID, path string, body []byte) (*http.Response, []byte) {
	t.Helper()
	return signedGatewayCallWithClient(t, http.DefaultClient, base, sess, machineID, path, body)
}

func signedGatewayCallWithClient(t *testing.T, client *http.Client, base string, sess issuedSession, machineID, path string, body []byte) (*http.Response, []byte) {
	t.Helper()
	secret, _ := base64.RawURLEncoding.DecodeString(sess.Secret)
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	nonce := "n-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "-" + strconv.FormatInt(gatewayNonceSeq.Add(1), 36) + "-abcdef"
	req, _ := http.NewRequest("POST", base+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(official.HeaderSession, sess.SessionID)
	req.Header.Set(official.HeaderTimestamp, ts)
	req.Header.Set(official.HeaderNonce, nonce)
	req.Header.Set(official.HeaderRuntime, "0.20.0/test")
	req.Header.Set(official.HeaderSignature, official.Sign(secret, official.Canonical("POST", path, ts, nonce, body, machineID)))
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("gateway: %v", err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp, out
}

func TestOfficialGatewayEndToEnd(t *testing.T) {
	os := setupOfficial(t)
	const path = "/api/official/v1/chat/completions"
	reqBody := []byte(`{"model":"vm-gpt","stream":true,"messages":[{"role":"system","content":"core"},{"role":"user","content":"ping"}]}`)

	// 离线机器拿不到会话。
	if _, code, body := issueSession(t, os); code != http.StatusForbidden || !strings.Contains(string(body), "offline") {
		t.Fatalf("离线机器: %d %s", code, body)
	}
	sig := dialSignal(t, os)
	defer sig.Close()
	sess, code, body := issueSession(t, os)
	if code != 200 || sess.SessionID == "" || sess.Secret == "" {
		t.Fatalf("issue session: %d %s", code, body)
	}

	// 没有订阅：402，且不碰上游。
	resp, out := signedGatewayCall(t, os.srv.URL, sess, os.machineID, path, reqBody)
	if resp.StatusCode != http.StatusPaymentRequired || !strings.Contains(string(out), "no_subscription") {
		t.Fatalf("没有订阅: %d %s", resp.StatusCode, out)
	}

	// 管理员建套餐、发套餐码，用户兑换。
	code, body = adminJSON(t, os, "POST", "/api/admin/plans", map[string]any{"name": "Pro", "quota5h": 5.0, "quota7d": 20.0, "cycleDays": 30})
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

	// 签名请求：流式回传，上游收到上游模型名 + 云端系统提示 + include_usage + 供应商密钥。
	resp, out = signedGatewayCall(t, os.srv.URL, sess, os.machineID, path, reqBody)
	if resp.StatusCode != 200 || !strings.Contains(string(out), "pong") || !strings.Contains(resp.Header.Get("Content-Type"), "event-stream") {
		t.Fatalf("gateway: %d %s", resp.StatusCode, out)
	}
	os.up.mu.Lock()
	got, upAuth, upPath := os.up.lastBody, os.up.lastAuth, os.up.lastPath
	os.up.mu.Unlock()
	if got["model"] != "gpt-up" || upAuth != "Bearer sk-upstream" || upPath != "/v1/chat/completions" {
		t.Fatalf("上游请求: model=%v auth=%q path=%q", got["model"], upAuth, upPath)
	}
	first := got["messages"].([]any)[0].(map[string]any)["content"].(string)
	if !strings.HasPrefix(first, official.DefaultPreamble) || !strings.HasSuffix(first, "core") {
		t.Fatalf("云端系统提示没加上: %q", first)
	}
	if so, _ := got["stream_options"].(map[string]any); so["include_usage"] != true {
		t.Fatal("流式要补 include_usage")
	}

	// 记账：40 万非缓存×$2 + 60 万缓存读×$0.5 + 10 万输出×$8 = 0.8+0.3+0.8 = 1.9 USD。
	st, _ := os.st.SubscriptionStatus(os.userID, time.Now().UTC())
	if st.Window5h.UsedMicro != 1_900_000 || st.Window7d.UsedMicro != 1_900_000 {
		t.Fatalf("记账应为 1.9 USD：5h=%+v 7d=%+v", st.Window5h, st.Window7d)
	}

	checkDirectGateway(t, os, sess, path, reqBody)

	// 重放同一个签名请求（同一个随机数）被拒：手工复制一次。
	secret, _ := base64.RawURLEncoding.DecodeString(sess.Secret)
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	nonce := "fixed-nonce-0123456789"
	mk := func() *http.Request {
		r, _ := http.NewRequest("POST", os.srv.URL+path, bytes.NewReader(reqBody))
		r.Header.Set(official.HeaderSession, sess.SessionID)
		r.Header.Set(official.HeaderTimestamp, ts)
		r.Header.Set(official.HeaderNonce, nonce)
		r.Header.Set(official.HeaderRuntime, "0.20.0/test")
		r.Header.Set(official.HeaderSignature, official.Sign(secret, official.Canonical("POST", path, ts, nonce, reqBody, os.machineID)))
		return r
	}
	r1, _ := http.DefaultClient.Do(mk())
	r1.Body.Close()
	r2, _ := http.DefaultClient.Do(mk())
	r2b, _ := io.ReadAll(r2.Body)
	r2.Body.Close()
	if r2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("重放应 401: %d %s", r2.StatusCode, r2b)
	}

	// 发错协议的接口：400。
	resp, out = signedGatewayCall(t, os.srv.URL, sess, os.machineID, "/api/official/v1/messages", reqBody)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(out), "protocol_mismatch") {
		t.Fatalf("协议不符: %d %s", resp.StatusCode, out)
	}

	// 不认识的会话：401 session_unknown（客户端据此自动换会话重试）。
	bad := sess
	bad.SessionID = "vmhs_gone"
	resp, out = signedGatewayCall(t, os.srv.URL, bad, os.machineID, path, reqBody)
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(string(out), "session_unknown") {
		t.Fatalf("未知会话: %d %s", resp.StatusCode, out)
	}

	// 目录：用户看得到模型（含价格、协议），看不到供应商密钥与地址。
	code, body = jsonCall(t, os.srv.URL, "GET", "/api/official/catalog", os.jwt, nil)
	if code != 200 || !strings.Contains(string(body), `"id":"vm-gpt"`) || strings.Contains(string(body), "sk-upstream") ||
		strings.Contains(string(body), "127.0.0.1") || !strings.Contains(string(body), `"protocol":"openai-v1"`) {
		t.Fatalf("catalog: %d %s", code, body)
	}

	// 机器被移出账号之后，已有会话立即失效。
	if err := os.st.DeleteMachine(os.machineID, os.userID); err != nil {
		t.Fatal(err)
	}
	resp, out = signedGatewayCall(t, os.srv.URL, sess, os.machineID, path, reqBody)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(out), "machine_revoked") {
		t.Fatalf("移除机器后: %d %s", resp.StatusCode, out)
	}
}

func TestOfficialAdminRoutesRequireAdmin(t *testing.T) {
	os := setupOfficial(t)
	for _, p := range []string{"/api/admin/official/providers", "/api/admin/plans", "/api/admin/billing/audit"} {
		if code, _ := jsonCall(t, os.srv.URL, "GET", p, os.jwt, nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
			t.Fatalf("%s 普通用户应被拒，得到 %d", p, code)
		}
	}
}
