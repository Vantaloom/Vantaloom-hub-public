package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// 控制台域名上不反代任何机器页面：拿着有效 cookie 走 /space/*、拿着有效令牌走
// /space?t= 都只得到一句指路的话，机器一个请求都收不到，也不种 cookie。
func TestCloudSpaceConsoleHostNeverProxies(t *testing.T) {
	_, _, cs := setupCloudSpace(t, restReply(200, "application/json", `{"pong":true}`))
	cookie := launchAndExchange(t, cs)

	req, _ := http.NewRequest(http.MethodGet, cs.srv.URL+"/space/v1/ping", nil)
	req.Header.Set("Cookie", cloudSpaceCookieName+"="+cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("console /space: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound || strings.Contains(string(body), "pong") {
		t.Fatalf("控制台域名上的 /space/* 不该反代，得到 %d %s", resp.StatusCode, body)
	}
	for _, c := range resp.Cookies() {
		if c.Name == cloudSpaceCookieName {
			t.Fatal("控制台域名上不该种云空间 cookie")
		}
	}
	select {
	case rf := <-cs.machine.reqs:
		t.Fatalf("控制台域名的请求不该到机器，机器收到了 %q", rf.Path)
	case <-time.After(150 * time.Millisecond):
	}
}

// 独立源上只有云空间这一面：控制台的 API 路径也原样反代给机器（机器前端的 /api/local、
// /v1 都住在同名路径下），Hub 自己的接口在这里不可达。
func TestCloudSpaceSpaceHostServesOnlyTheMachine(t *testing.T) {
	_, _, cs := setupCloudSpace(t, restReply(200, "application/json", `{"from":"machine"}`))
	cookie := launchAndExchange(t, cs)

	resp, err := http.DefaultClient.Do(spaceRequest(t, cs, http.MethodGet, "/api/cloud-space/status", cookie))
	if err != nil {
		t.Fatalf("space /api: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), `"from":"machine"`) {
		t.Fatalf("独立源上的 /api/* 应当反代给机器，得到 %d %s", resp.StatusCode, body)
	}
	select {
	case rf := <-cs.machine.reqs:
		if rf.Path != "/api/cloud-space/status" {
			t.Fatalf("机器应收到原样路径，得到 %q", rf.Path)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("机器没有收到 req 帧")
	}

	// 没 cookie 时独立源上的 Hub 接口同样不可达（只有一句指路的话，不是 Hub 的 JSON）。
	resp2, _ := http.DefaultClient.Do(spaceRequest(t, cs, http.MethodGet, "/api/health", ""))
	b2, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusUnauthorized || strings.Contains(string(b2), `"status"`) {
		t.Fatalf("独立源上不该服务 Hub 自己的接口，得到 %d %s", resp2.StatusCode, b2)
	}
}

// 没配独立源：launch 明说打不开且一个会话都不铸；status 如实报告；/space 只给指路页。
func TestCloudSpaceWithoutSpaceHost(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")
	m, _ := st.UpsertMachine(u.ID, "hw-1", "box", "linux", "amd64", "10.0.0.1", "")
	_ = st.SetCloudSpaceGrant(u.ID, true, 1, nil, "admin")
	_, _ = st.SetMachineCloudSpaceOptIn(u.ID, m.ID, true)

	body, _ := json.Marshal(map[string]string{"machineId": m.ID})
	req := httptest.NewRequest(http.MethodPost, "/api/cloud-space/launch", strings.NewReader(string(body)))
	req.Header.Set("Authorization", bearer(t, u.ID))
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("没配独立源时 launch 应 503，得到 %d: %s", rr.Code, rr.Body.String())
	}
	if n, _ := st.CountActiveCloudSpaceSessions(u.ID); n != 0 {
		t.Fatalf("没配独立源不该铸会话，得到 %d 个", n)
	}

	sreq := httptest.NewRequest(http.MethodGet, "/api/cloud-space/status", nil)
	sreq.Header.Set("Authorization", bearer(t, u.ID))
	srr := httptest.NewRecorder()
	s.ServeHTTP(srr, sreq)
	var status struct {
		SpaceReady bool `json:"spaceReady"`
	}
	_ = json.Unmarshal(srr.Body.Bytes(), &status)
	if status.SpaceReady {
		t.Fatal("没配独立源时 spaceReady 应为 false")
	}
	s.ConfigureCloudSpaceHost(testSpaceHost)
	srr = httptest.NewRecorder()
	s.ServeHTTP(srr, sreq)
	_ = json.Unmarshal(srr.Body.Bytes(), &status)
	if !status.SpaceReady {
		t.Fatal("配了独立源 spaceReady 应为 true")
	}

	// 没配独立源时包装器原样透传，控制台的 /space 只给指路页。
	s2, _ := newAPITestServer(t)
	if h := s2.WithCloudSpaceHost(s2); h != http.Handler(s2) {
		t.Fatal("没配独立源时 WithCloudSpaceHost 应原样返回下一层")
	}
	prr := httptest.NewRecorder()
	s2.ServeHTTP(prr, httptest.NewRequest(http.MethodGet, "/space", nil))
	if prr.Code != http.StatusNotFound {
		t.Fatalf("控制台 /space 应 404 指路页，得到 %d", prr.Code)
	}
}

func TestCloudSpaceHostMatching(t *testing.T) {
	cases := []struct {
		configured, requested string
		want                  bool
	}{
		{"cloud.example.com", "cloud.example.com", true},
		{"cloud.example.com", "CLOUD.example.com:443", true},
		{"cloud.example.com", "console.example.com", false},
		{"cloud.example.com", "cloud.example.com.evil.test", false},
		{"space.localhost:6050", "space.localhost:6050", true},
		{"space.localhost:6050", "space.localhost:7000", false},
	}
	for _, c := range cases {
		if got := sameHost(c.configured, c.requested); got != c.want {
			t.Errorf("sameHost(%q, %q) = %v, want %v", c.configured, c.requested, got, c.want)
		}
	}

	s, _ := newAPITestServer(t)
	if msg := s.ConfigureCloudSpaceHost("bad host/with path"); !strings.Contains(msg, "DISABLED") || s.spaceHost != "" {
		t.Fatalf("非法的 HUB_SPACE_HOST 应当禁用而不是半用，得到 %q / %q", msg, s.spaceHost)
	}
}

// 独立源上的响应只许浏览器缓存：隧道前面的 CDN 按扩展名缓存、缓存键不含 cookie，机器的
// public / CDN 专用缓存指令要是原样转出去，私人文件会被边缘缓存、免 cookie 可取。
func TestCloudSpaceResponsesAreNeverSharedCacheable(t *testing.T) {
	respond := func(req wireFrame) []wireFrame {
		h := map[string][]string{"Content-Type": {"image/png"}}
		if req.Path == "/_next/static/app.js" {
			h["Cache-Control"] = []string{"public, max-age=31536000, immutable"}
			h["CDN-Cache-Control"] = []string{"max-age=86400"}
			h["Surrogate-Control"] = []string{"max-age=86400"}
		}
		return []wireFrame{
			{Type: "resp", Status: 200, Headers: h},
			{Type: "data", Body: []byte("x")},
			{Type: "end"},
		}
	}
	_, _, cs := setupCloudSpace(t, respond)
	cookie := launchAndExchange(t, cs)

	for _, c := range []struct{ path, want string }{
		{"/_next/static/app.js", "private, max-age=31536000, immutable"},
		{"/v1/files/photo.png", "private"},
	} {
		resp, err := http.DefaultClient.Do(spaceRequest(t, cs, http.MethodGet, c.path, cookie))
		if err != nil {
			t.Fatalf("%s: %v", c.path, err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if got := resp.Header.Get("Cache-Control"); got != c.want {
			t.Errorf("%s: Cache-Control = %q，应为 %q", c.path, got, c.want)
		}
		for _, k := range []string{"CDN-Cache-Control", "Cloudflare-CDN-Cache-Control", "Surrogate-Control"} {
			if v := resp.Header.Get(k); v != "" {
				t.Errorf("%s: 机器的 %s 不该转给浏览器，得到 %q", c.path, k, v)
			}
		}
	}
}

// 落地链接只能用一次：落地时换一枚新令牌进 cookie，链接里那枚随即作废——链接泄进日志 /
// 历史也换不出第二个会话；拿链接里的令牌直接当 cookie 用同样不行。
func TestCloudSpaceEnterLinkIsSingleUse(t *testing.T) {
	_, _, cs := setupCloudSpace(t, restReply(200, "application/json", `{"ok":true}`))
	token := launchToken(t, cs)
	cookie := exchangeToken(t, cs, token)
	if cookie == token {
		t.Fatal("cookie 里的令牌必须是落地时新换的，不能就是链接里那枚")
	}

	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	again, err := noRedirect.Do(spaceRequest(t, cs, http.MethodGet, spaceEnterPath+"?t="+token, ""))
	if err != nil {
		t.Fatalf("second entry: %v", err)
	}
	again.Body.Close()
	if again.StatusCode != http.StatusUnauthorized || len(again.Cookies()) != 0 {
		t.Fatalf("同一条链接第二次落地应 401 且不种 cookie，得到 %d %v", again.StatusCode, again.Cookies())
	}

	for _, tc := range []struct {
		cookie string
		want   int
	}{{token, http.StatusUnauthorized}, {cookie, http.StatusOK}} {
		resp, err := http.DefaultClient.Do(spaceRequest(t, cs, http.MethodGet, "/v1/ping", tc.cookie))
		if err != nil {
			t.Fatalf("space request: %v", err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Fatalf("cookie=%.12s… 应 %d，得到 %d", tc.cookie, tc.want, resp.StatusCode)
		}
	}
}

// 独立源与同一注册域下的兄弟子站「同站」，SameSite 挡不住它们：同站 / 跨站来的请求只放行
// 顶层导航；改状态的方法必须带独立源自己的 Origin。机器回的 CORS 头不转给浏览器。
func TestCloudSpaceOriginGate(t *testing.T) {
	_, _, cs := setupCloudSpace(t, func(req wireFrame) []wireFrame {
		return []wireFrame{
			{Type: "resp", Status: 200, Headers: map[string][]string{
				"Content-Type":                     {"application/json"},
				"Access-Control-Allow-Origin":      {"http://127.0.0.1:5173"},
				"Access-Control-Allow-Credentials": {"true"},
			}},
			{Type: "data", Body: []byte(`{"ok":true}`)},
			{Type: "end"},
		}
	})
	cookie := launchAndExchange(t, cs)

	for _, tc := range []struct {
		name    string
		method  string
		headers map[string]string
		want    int
	}{
		{"写请求没带 Origin", http.MethodPost, nil, http.StatusForbidden},
		{"写请求来自兄弟子站", http.MethodPost, map[string]string{"Origin": "http://sibling.test"}, http.StatusForbidden},
		{"写请求 Origin 为 null", http.MethodDelete, map[string]string{"Origin": "null"}, http.StatusForbidden},
		{"同站 fetch", http.MethodGet, map[string]string{"Sec-Fetch-Site": "same-site", "Sec-Fetch-Mode": "cors", "Sec-Fetch-Dest": "empty"}, http.StatusForbidden},
		{"同站 iframe", http.MethodGet, map[string]string{"Sec-Fetch-Site": "same-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "iframe"}, http.StatusForbidden},
		{"跨站表单 POST", http.MethodPost, map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document", "Origin": "http://" + testSpaceHost}, http.StatusForbidden},
		{"自己的写请求", http.MethodPost, map[string]string{"Origin": "http://" + testSpaceHost, "Sec-Fetch-Site": "same-origin"}, http.StatusOK},
		{"自己的读请求", http.MethodGet, map[string]string{"Sec-Fetch-Site": "same-origin", "Sec-Fetch-Mode": "cors"}, http.StatusOK},
		{"从控制台点开（同站顶层导航）", http.MethodGet, map[string]string{"Sec-Fetch-Site": "same-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document"}, http.StatusOK},
		{"手打地址", http.MethodGet, map[string]string{"Sec-Fetch-Site": "none", "Sec-Fetch-Mode": "navigate"}, http.StatusOK},
	} {
		req := spaceRequest(t, cs, tc.method, "/v1/thing", cookie)
		for k, v := range tc.headers {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Fatalf("%s: 应 %d，得到 %d", tc.name, tc.want, resp.StatusCode)
		}
		if resp.StatusCode == http.StatusOK {
			for k := range resp.Header {
				if strings.HasPrefix(k, "Access-Control-") {
					t.Fatalf("%s: 机器回的 CORS 头 %s 不该转给浏览器", tc.name, k)
				}
			}
		}
	}
}

// 撞上并发上限时新的顶替最旧的：关掉标签页不会结束会话，拒绝就等于把人锁在门外到 TTL。
// 上限照样管着同时在用的个数——被顶替的那个下一个请求就是 401。
func TestCloudSpaceNewSessionSupersedesOldestAtCap(t *testing.T) {
	_, st, cs := setupCloudSpace(t, restReply(200, "application/json", `{"ok":true}`)) // 上限 1
	first := launchAndExchange(t, cs)
	second := launchAndExchange(t, cs)

	for _, tc := range []struct {
		name   string
		cookie string
		want   int
	}{{"被顶替的旧会话", first, http.StatusUnauthorized}, {"新会话", second, http.StatusOK}} {
		resp, err := http.DefaultClient.Do(spaceRequest(t, cs, http.MethodGet, "/v1/ping", tc.cookie))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Fatalf("%s 应 %d，得到 %d", tc.name, tc.want, resp.StatusCode)
		}
	}
	if n, _ := st.CountActiveCloudSpaceSessions(cs.userID); n != 1 {
		t.Fatalf("上限 1 时活跃会话应恰好 1 个，得到 %d", n)
	}
}

// https 上会话 cookie 用 __Host- 前缀（兄弟子站没法往父域上种同名 cookie），且只认它：
// 同一枚令牌换成不带前缀的名字递上来也不算数。
func TestCloudSpaceSecureCookieUsesHostPrefix(t *testing.T) {
	_, _, cs := setupCloudSpace(t, restReply(200, "application/json", `{"ok":true}`))
	token := launchToken(t, cs)

	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	enter := spaceRequest(t, cs, http.MethodGet, spaceEnterPath+"?t="+token, "")
	enter.Header.Set("X-Forwarded-Proto", "https")
	er, err := noRedirect.Do(enter)
	if err != nil {
		t.Fatalf("entry: %v", err)
	}
	er.Body.Close()
	var got *http.Cookie
	for _, c := range er.Cookies() {
		if c.Name == "__Host-"+cloudSpaceCookieName {
			got = c
		}
		if c.Name == cloudSpaceCookieName {
			t.Fatal("https 上不该种不带前缀的会话 cookie")
		}
	}
	if got == nil || !got.Secure || got.Path != "/" || got.Domain != "" || !got.HttpOnly {
		t.Fatalf("https 上应种 Secure、Path=/、无 Domain、HttpOnly 的 __Host- cookie，得到 %+v", got)
	}

	for _, tc := range []struct {
		name string
		want int
	}{{cloudSpaceCookieName, http.StatusUnauthorized}, {"__Host-" + cloudSpaceCookieName, http.StatusOK}} {
		req := spaceRequest(t, cs, http.MethodGet, "/v1/ping", "")
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("Cookie", tc.name+"="+got.Value)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("space request: %v", err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Fatalf("https 上 cookie 名 %s 应 %d，得到 %d", tc.name, tc.want, resp.StatusCode)
		}
	}
}
