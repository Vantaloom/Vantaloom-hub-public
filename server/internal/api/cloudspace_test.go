package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/store"
)

// wireFrame mirrors the cloudbridge wire protocol (internal/cloudbridge). The test
// acts as the machine-side client to prove the documented protocol is enough to
// build the other half (which lives in the main repo). http.Header round-trips as
// a JSON object of string arrays; []byte round-trips as base64.
type wireFrame struct {
	Type    string              `json:"type"`
	Stream  string              `json:"stream"`
	Method  string              `json:"method,omitempty"`
	Path    string              `json:"path,omitempty"`
	Query   string              `json:"query,omitempty"`
	Headers map[string][]string `json:"headers,omitempty"`
	Status  int                 `json:"status,omitempty"`
	Body    []byte              `json:"body,omitempty"`
	Error   string              `json:"error,omitempty"`
}

func header(f wireFrame, key string) string {
	if f.Headers == nil {
		return ""
	}
	if vs := f.Headers[http.CanonicalHeaderKey(key)]; len(vs) > 0 {
		return vs[0]
	}
	if vs := f.Headers[key]; len(vs) > 0 {
		return vs[0]
	}
	return ""
}

// adminUser creates an admin user and returns its id.
func adminUser(t *testing.T, st *store.Store, email string) string {
	t.Helper()
	u, err := st.CreateUser("Admin", email, "hash")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	if err := st.SetUserAdmin(u.ID, true); err != nil {
		t.Fatalf("set admin: %v", err)
	}
	return u.ID
}

func wsURL(httpURL, path string) string {
	return "ws" + strings.TrimPrefix(httpURL, "http") + path
}

// waitFor polls cond until true or the deadline, failing the test otherwise.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("超时等待: %s", what)
}

// fakeMachine dials the cloudbridge connect endpoint as the machine and answers
// `req` frames via respond(). It records each incoming req frame on reqs.
type fakeMachine struct {
	conn *websocket.Conn
	reqs chan wireFrame
}

func dialFakeMachine(t *testing.T, srvURL, machineID, jwt string, respond func(req wireFrame) []wireFrame) *fakeMachine {
	t.Helper()
	u := wsURL(srvURL, "/api/cloudbridge/connect?machineId="+machineID+"&token="+jwt)
	c, resp, err := websocket.DefaultDialer.Dial(u, nil)
	if err != nil {
		code := 0
		if resp != nil {
			code = resp.StatusCode
		}
		t.Fatalf("dial cloudbridge: %v (status %d)", err, code)
	}
	fm := &fakeMachine{conn: c, reqs: make(chan wireFrame, 16)}
	go func() {
		for {
			_, msg, err := c.ReadMessage()
			if err != nil {
				return
			}
			var f wireFrame
			if json.Unmarshal(msg, &f) != nil {
				continue
			}
			if f.Type != "req" {
				continue
			}
			fm.reqs <- f
			for _, out := range respond(f) {
				out.Stream = f.Stream
				_ = c.WriteJSON(out)
			}
		}
	}()
	t.Cleanup(func() { c.Close() })
	return fm
}

// restReply is a respond() that returns a single body with the given content type.
func restReply(status int, contentType, body string) func(wireFrame) []wireFrame {
	return func(req wireFrame) []wireFrame {
		return []wireFrame{
			{Type: "resp", Status: status, Headers: map[string][]string{"Content-Type": {contentType}}},
			{Type: "data", Body: []byte(body)},
			{Type: "end"},
		}
	}
}

// testSpaceHost 是测试里云空间的独立源（HUB_SPACE_HOST）。请求带这个 Host 就是打在
// 独立源上；不带（httptest 的 127.0.0.1:port）就是控制台域名。
const testSpaceHost = "space.test"

type cloudSpaceSetup struct {
	srv       *httptest.Server
	userID    string
	machineID string
	jwt       string
	machine   *fakeMachine
}

// spaceRequest 造一个打在独立源上的请求（经同一个 httptest 服务器，Host 换成独立源）。
func spaceRequest(t *testing.T, cs cloudSpaceSetup, method, path, cookie string) *http.Request {
	t.Helper()
	req, err := http.NewRequest(method, cs.srv.URL+path, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Host = testSpaceHost
	if cookie != "" {
		req.Header.Set("Cookie", cloudSpaceCookieName+"="+cookie)
	}
	return req
}

// setupCloudSpace wires an admin-granted, opted-in, online machine + a fake
// cloudbridge machine behind a real httptest server whose handler is the same
// chain main.go builds (independent space origin dispatched first).
func setupCloudSpace(t *testing.T, respond func(wireFrame) []wireFrame) (*Server, *store.Store, cloudSpaceSetup) {
	t.Helper()
	s, st := newAPITestServer(t)
	s.ConfigureCloudSpaceHost(testSpaceHost)
	srv := httptest.NewServer(s.WithCloudSpaceHost(s))
	t.Cleanup(srv.Close)

	u, _ := st.CreateUser("Al", "al@example.com", "hash")
	m, _ := st.UpsertMachine(u.ID, "hw-1", "box", "linux", "amd64", "10.0.0.1", "")
	if err := st.SetCloudSpaceGrant(u.ID, true, 1, nil, "admin"); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if ok, _ := st.SetMachineCloudSpaceOptIn(u.ID, m.ID, true); !ok {
		t.Fatal("opt-in failed")
	}
	jwt, _ := auth.GenerateToken(u.ID)

	// 信令 WS → 机器在线（launch 要求在线）。
	sigConn, _, err := websocket.DefaultDialer.Dial(wsURL(srv.URL, "/api/ws/signal?machineId="+m.ID+"&token="+jwt), nil)
	if err != nil {
		t.Fatalf("dial signaling: %v", err)
	}
	t.Cleanup(func() { sigConn.Close() })
	waitFor(t, "machine online via signaling", func() bool {
		for _, id := range s.signaling.GetOnlineMachineIDs() {
			if id == m.ID {
				return true
			}
		}
		return false
	})

	// cloudbridge WS → 数据面隧道就绪。
	fm := dialFakeMachine(t, srv.URL, m.ID, jwt, respond)
	waitFor(t, "cloudbridge tunnel attached", func() bool { return s.cloudBridge.HasTunnel(m.ID) })

	return s, st, cloudSpaceSetup{srv: srv, userID: u.ID, machineID: m.ID, jwt: jwt, machine: fm}
}

// launchAndExchange runs POST /api/cloud-space/launch (console origin) and the
// token → cookie exchange on the independent space origin, returning the cookie value.
func launchAndExchange(t *testing.T, cs cloudSpaceSetup) string {
	t.Helper()
	token := launchToken(t, cs)
	return exchangeToken(t, cs, token)
}

// launchToken runs POST /api/cloud-space/launch and returns the token from the entry URL.
func launchToken(t *testing.T, cs cloudSpaceSetup) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"machineId": cs.machineID})
	req, _ := http.NewRequest(http.MethodPost, cs.srv.URL+"/api/cloud-space/launch", strings.NewReader(string(body)))
	req.Header.Set("Authorization", "Bearer "+cs.jwt)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("launch 应 201，得到 %d: %s", resp.StatusCode, b)
	}
	var out struct {
		URL string `json:"url"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	prefix := "https://" + testSpaceHost + spaceEnterPath + "?t="
	if !strings.HasPrefix(out.URL, prefix) {
		t.Fatalf("launch url 应指向独立源的落地路径 %q…，得到 %q", prefix, out.URL)
	}
	return strings.TrimPrefix(out.URL, prefix)
}

// exchangeToken lands an entry token on the space origin and returns the session cookie.
func exchangeToken(t *testing.T, cs cloudSpaceSetup, token string) string {
	t.Helper()
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	er, err := noRedirect.Do(spaceRequest(t, cs, http.MethodGet, spaceEnterPath+"?t="+token, ""))
	if err != nil {
		t.Fatalf("space entry: %v", err)
	}
	defer er.Body.Close()
	if er.StatusCode != http.StatusFound {
		t.Fatalf("落地应 302，得到 %d", er.StatusCode)
	}
	if loc := er.Header.Get("Location"); loc != "/" {
		t.Fatalf("302 应去向独立源的根（令牌已抹掉），得到 %q", loc)
	}
	var cookie string
	for _, c := range er.Cookies() {
		if c.Name == cloudSpaceCookieName {
			if !c.HttpOnly || c.Path != "/" || c.Domain != "" {
				t.Fatalf("会话 cookie 必须 HttpOnly、Path=/、不写 Domain（只属于独立源），得到 %+v", c)
			}
			cookie = c.Value
		}
	}
	if cookie == "" {
		t.Fatal("落地应种下会话 cookie")
	}
	return cookie
}

// TestCloudBridgeBoundTokenOnlyTunnelsItself 钉住：绑定到某台机器的令牌（接入码接入的
// 机器）不能替同账号的另一台机器接隧道——新隧道会顶掉旧的，放过去就是冒名接管。
func TestCloudBridgeBoundTokenOnlyTunnelsItself(t *testing.T) {
	s, st, cs := setupCloudSpace(t, restReply(200, "application/json", `{}`))
	other, err := st.UpsertMachine(cs.userID, "hw-2", "enrolled", "linux", "amd64", "10.0.0.2", "")
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	bound, _ := auth.GenerateMachineToken(cs.userID, other.ID)

	u := wsURL(cs.srv.URL, "/api/cloudbridge/connect?machineId="+cs.machineID+"&token="+bound)
	c, resp, err := websocket.DefaultDialer.Dial(u, nil)
	if err == nil {
		c.Close()
		t.Fatal("绑定到另一台机器的令牌不应能接上这台机器的隧道")
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		code := 0
		if resp != nil {
			code = resp.StatusCode
		}
		t.Fatalf("应 403，得到 %d", code)
	}
	if !s.cloudBridge.HasTunnel(cs.machineID) {
		t.Fatal("被拒的握手不应顶掉原来的隧道")
	}

	// 绑定到自己的令牌照常能接（开放标记由属主给）。
	if ok, _ := st.SetMachineCloudSpaceOptIn(cs.userID, other.ID, true); !ok {
		t.Fatal("opt-in failed")
	}
	self := wsURL(cs.srv.URL, "/api/cloudbridge/connect?machineId="+other.ID+"&token="+bound)
	c2, resp2, err := websocket.DefaultDialer.Dial(self, nil)
	if err != nil {
		code := 0
		if resp2 != nil {
			code = resp2.StatusCode
		}
		t.Fatalf("绑定到自己的令牌应能接隧道: %v (status %d)", err, code)
	}
	c2.Close()
}

// TestCloudSpaceEndToEndRelay 打通中继全链路：开通 → 开放 → 在线 → launch →
// cookie 门 → 独立源上按根路径反代 REST，并钉住强制权限姿态与反伪造。
func TestCloudSpaceEndToEndRelay(t *testing.T) {
	// 机器回的 Set-Cookie 不许落到浏览器上（独立源与控制台同站，cookie 可以写到父域）。
	respond := func(req wireFrame) []wireFrame {
		return []wireFrame{
			{Type: "resp", Status: 200, Headers: map[string][]string{
				"Content-Type": {"application/json"},
				"Set-Cookie":   {"hub_session=planted; Path=/"},
			}},
			{Type: "data", Body: []byte(`{"pong":true}`)},
			{Type: "end"},
		}
	}
	_, _, cs := setupCloudSpace(t, respond)
	cookie := launchAndExchange(t, cs)

	req := spaceRequest(t, cs, http.MethodGet, "/v1/ping?x=1", cookie)
	req.Header.Set("X-Vantaloom-Permission-Posture", "unrestricted") // 浏览器自带的 X-Vantaloom-*：必须被剥掉
	req.Header.Set("X-Loom-From", "some-other-machine")              // 伪造对端身份：必须被剥掉
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("space proxy: %v", err)
	}
	defer resp.Body.Close()
	bodyBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(bodyBytes), `"pong":true`) {
		t.Fatalf("反代响应不对: %d %s", resp.StatusCode, bodyBytes)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type 应来自机器（application/json），得到 %q", ct)
	}
	if got := resp.Header.Values("Set-Cookie"); len(got) != 0 {
		t.Fatalf("机器的 Set-Cookie 不该转给浏览器，得到 %v", got)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("独立源上不该带控制台 API 的 CORS 放行头，得到 %q", got)
	}

	// 机器侧看到的 req 帧：路径原样（独立源按根路径反代）、带强制头、伪造头被覆盖、无 Cookie。
	select {
	case rf := <-cs.machine.reqs:
		if rf.Path != "/v1/ping" {
			t.Fatalf("机器应收到 /v1/ping，得到 %q", rf.Path)
		}
		if rf.Query != "x=1" {
			t.Fatalf("query 应透传 x=1，得到 %q", rf.Query)
		}
		if got := header(rf, "X-Vantaloom-Permission-Posture"); got != "" {
			t.Fatalf("浏览器自带的 X-Vantaloom-* 头必须被剥掉，机器收到了 %q", got)
		}
		if got := header(rf, "X-Vantaloom-Cloud-Space"); got != "1" {
			t.Fatalf("应带 X-Vantaloom-Cloud-Space:1，得到 %q", got)
		}
		if got := header(rf, "X-Vantaloom-Cloud-Space-User"); got != cs.userID {
			t.Fatalf("应带授权用户头 %q，得到 %q", cs.userID, got)
		}
		if header(rf, "Cookie") != "" {
			t.Fatal("Hub 会话 cookie 不该转发给机器")
		}
		if header(rf, "X-Loom-From") != "" {
			t.Fatal("浏览器伪造的 X-Loom-From 必须被剥掉")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("机器没有收到 req 帧")
	}
}

// TestCloudSpaceSSEStreams 证明 SSE（分块响应）能流过隧道。
func TestCloudSpaceSSEStreams(t *testing.T) {
	respond := func(req wireFrame) []wireFrame {
		return []wireFrame{
			{Type: "resp", Status: 200, Headers: map[string][]string{"Content-Type": {"text/event-stream"}}},
			{Type: "data", Body: []byte("data: 1\n\n")},
			{Type: "data", Body: []byte("data: 2\n\n")},
			{Type: "data", Body: []byte("data: 3\n\n")},
			{Type: "end"},
		}
	}
	_, _, cs := setupCloudSpace(t, respond)
	cookie := launchAndExchange(t, cs)

	resp, err := http.DefaultClient.Do(spaceRequest(t, cs, http.MethodGet, "/v1/events", cookie))
	if err != nil {
		t.Fatalf("sse: %v", err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("SSE Content-Type 应为 text/event-stream，得到 %q", ct)
	}
	body, _ := io.ReadAll(resp.Body)
	for _, want := range []string{"data: 1", "data: 2", "data: 3"} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("SSE 流应含 %q，得到 %q", want, body)
		}
	}
}

// TestCloudSpaceCookieGate 钉住无 cookie / 吊销后独立源一律 401，不静默放行。
func TestCloudSpaceCookieGate(t *testing.T) {
	_, st, cs := setupCloudSpace(t, restReply(200, "application/json", `{}`))
	cookie := launchAndExchange(t, cs)

	resp, _ := http.DefaultClient.Do(spaceRequest(t, cs, http.MethodGet, "/v1/ping", ""))
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("无 cookie 应 401，得到 %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 吊销该机器的会话（模拟 opt-out 的副作用）→ 原 cookie 变 401。
	if _, err := st.RevokeCloudSpaceSessionsForMachine(cs.machineID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	resp2, _ := http.DefaultClient.Do(spaceRequest(t, cs, http.MethodGet, "/v1/ping", cookie))
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("吊销后 cookie 应 401，得到 %d", resp2.StatusCode)
	}
	resp2.Body.Close()
}

// TestCloudSpaceLaunchValidations 钉住 launch 的三道门：未开通 / 未开放 / 离线都明确报错。
func TestCloudSpaceLaunchValidations(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")
	m, _ := st.UpsertMachine(u.ID, "hw-1", "box", "linux", "amd64", "10.0.0.1", "")
	jwt := bearer(t, u.ID)

	s.ConfigureCloudSpaceHost(testSpaceHost)
	launch := func() *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"machineId": m.ID})
		req := httptest.NewRequest(http.MethodPost, "/api/cloud-space/launch", strings.NewReader(string(body)))
		req.Header.Set("Authorization", jwt)
		rr := httptest.NewRecorder()
		s.ServeHTTP(rr, req)
		return rr
	}

	if rr := launch(); rr.Code != http.StatusForbidden {
		t.Fatalf("未开通应 403，得到 %d: %s", rr.Code, rr.Body.String())
	}
	_ = st.SetCloudSpaceGrant(u.ID, true, 1, nil, "admin")
	if rr := launch(); rr.Code != http.StatusBadRequest {
		t.Fatalf("未开放应 400，得到 %d: %s", rr.Code, rr.Body.String())
	}
	_, _ = st.SetMachineCloudSpaceOptIn(u.ID, m.ID, true)
	if rr := launch(); rr.Code != http.StatusConflict {
		t.Fatalf("离线应 409，得到 %d: %s", rr.Code, rr.Body.String())
	}
}

// TestCloudSpaceAdminGate 钉住开通台要管理员，普通用户 403。
func TestCloudSpaceAdminGate(t *testing.T) {
	s, st := newAPITestServer(t)
	admin := adminUser(t, st, "admin@example.com")
	target, _ := st.CreateUser("Target", "t@example.com", "hash")

	plain, _ := st.CreateUser("Plain", "p@example.com", "hash")
	body, _ := json.Marshal(map[string]any{"enabled": true, "maxSessions": 2})
	req := httptest.NewRequest(http.MethodPut, "/api/admin/cloud-space/grants/"+target.ID, strings.NewReader(string(body)))
	req.Header.Set("Authorization", bearer(t, plain.ID))
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("普通用户应 403，得到 %d", rr.Code)
	}

	req = httptest.NewRequest(http.MethodPut, "/api/admin/cloud-space/grants/"+target.ID, strings.NewReader(string(body)))
	req.Header.Set("Authorization", bearer(t, admin))
	rr = httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("管理员开通应 200，得到 %d: %s", rr.Code, rr.Body.String())
	}

	sreq := httptest.NewRequest(http.MethodGet, "/api/cloud-space/status", nil)
	sreq.Header.Set("Authorization", bearer(t, target.ID))
	srr := httptest.NewRecorder()
	s.ServeHTTP(srr, sreq)
	var status struct {
		Enabled     bool `json:"enabled"`
		MaxSessions int  `json:"maxSessions"`
	}
	json.Unmarshal(srr.Body.Bytes(), &status)
	if !status.Enabled || status.MaxSessions != 2 {
		t.Fatalf("开通后 status 应 enabled=true maxSessions=2，得到 %+v", status)
	}

	lreq := httptest.NewRequest(http.MethodGet, "/api/admin/cloud-space/grants", nil)
	lreq.Header.Set("Authorization", bearer(t, admin))
	lrr := httptest.NewRecorder()
	s.ServeHTTP(lrr, lreq)
	if lrr.Code != http.StatusOK || !strings.Contains(lrr.Body.String(), target.ID) {
		t.Fatalf("grants 列表应含目标用户，得到 %d: %s", lrr.Code, lrr.Body.String())
	}
}
