package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// ── 会话分享（0.16.54）的回归 ──
//
// 这一组盯住三件**出了事就没法补救**的性质：
//   - 4MiB 上限真的拒收（不然一份几百 MB 的转录能把 Hub 的内存打穿）；
//   - 删除只对属主生效，且别人删不到时**不泄露存在性**；
//   - 渲染页对载荷一律转义。分享页是公网页面、载荷全是用户内容，这里漏一处
//     就是一个任何人都能触发的存储型 XSS。

// samplePayload 造一份最小合法载荷。callers 可以先改再序列化。
func samplePayload() sharePayload {
	return sharePayload{
		Version:    1,
		Title:      "0.16.53 发版",
		ExportedAt: "2026-09-09T08:00:00Z",
		Source:     shareSource{MachineID: "machine-1", ConversationID: "conv-1"},
		Conversations: []shareConversation{{
			ID:    "conv-1",
			Title: "0.16.53 发版",
			Role:  "main",
			Rounds: []shareRound{{
				N:    1,
				AtMs: 1757404800000,
				Items: []shareItem{
					{T: "user", Text: "帮我把发版链路再核一遍", AtMs: 1757404800000},
					{T: "assistant", Text: "好的，先看 dist-tags。"},
					{T: "tool", Label: "命令", Title: "准备 npm 发版事项", Status: "done"},
					{T: "note", Title: "系统提示", Text: "子代理已回报"},
					{T: "subagent", Label: "子代理 探索", Title: "查 registry", Text: "四个平台都是 0.16.53", ChildID: "conv-2", Status: "done"},
				},
			}},
		}},
	}
}

// postShare 以 userID 的身份发一次创建请求。
func postShare(t *testing.T, s *Server, userID string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/share", strings.NewReader(string(body)))
	req.Header.Set("Authorization", bearer(t, userID))
	req.Header.Set("X-Forwarded-Host", "vanta.timefiles.online")
	req.Header.Set("X-Forwarded-Proto", "https")
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	return rr
}

// createShare 创建一条分享并返回它的 id 与 url。
func createShare(t *testing.T, s *Server, userID string, payload sharePayload) (string, string) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	rr := postShare(t, s, userID, body)
	if rr.Code != http.StatusCreated {
		t.Fatalf("创建分享应当 201，得到 %d：%s", rr.Code, rr.Body.String())
	}
	var out struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatalf("回执解码失败：%v（body=%s）", err, rr.Body.String())
	}
	if out.ID == "" || out.URL == "" {
		t.Fatalf("回执必须同时带 id 与 url，得到 %+v", out)
	}
	return out.ID, out.URL
}

func TestShareCreateReturnsPublicURL(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")

	id, url := createShare(t, s, u.ID, samplePayload())

	want := "https://vanta.timefiles.online/share/" + id
	if url != want {
		t.Fatalf("链接应从转发头推导：得到 %q，期望 %q", url, want)
	}
	// 公网地址是裸域名（Cloudflare Tunnel 443）。带上本机绑定口必 502。
	if strings.Contains(url, ":6050") {
		t.Fatalf("链接里绝不能出现 :6050（那是服务器本机绑定口）：%q", url)
	}
	// id 是这条链接**唯一的**保护，短到能被枚举就等于没有保护。
	if len(id) < 20 {
		t.Fatalf("分享 id 太短（%d 字符），它是公开页面唯一的准入凭据：%q", len(id), id)
	}
}

// TestShareRejectsOversizePayload —— 4MiB 上限必须在读取阶段就拒收。
func TestShareRejectsOversizePayload(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")

	payload := samplePayload()
	// 撑到刚好越过上限：JSON 信封本身还有几百字节，所以正文取满上限就够越线。
	payload.Conversations[0].Rounds[0].Items[0].Text = strings.Repeat("x", shareMaxPayloadBytes)
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if len(body) <= shareMaxPayloadBytes {
		t.Fatalf("用例自身没造出超限载荷：%d 字节", len(body))
	}

	rr := postShare(t, s, u.ID, body)
	if rr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("超过 4MiB 必须 413，得到 %d：%s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "上限") {
		t.Fatalf("拒收要给一句人话，得到 %s", rr.Body.String())
	}

	// 一个字节都不该落库。
	recs, err := st.ListSharedConversationsByUser(u.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(recs) != 0 {
		t.Fatalf("被拒的上传不该留下记录，实际 %d 条", len(recs))
	}
}

func TestShareRejectsBadVersionAndEmptyConversations(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")

	bad := samplePayload()
	bad.Version = 2
	body, _ := json.Marshal(bad)
	if rr := postShare(t, s, u.ID, body); rr.Code != http.StatusBadRequest {
		t.Fatalf("version != 1 应当 400，得到 %d：%s", rr.Code, rr.Body.String())
	}

	empty := samplePayload()
	empty.Conversations = nil
	body, _ = json.Marshal(empty)
	if rr := postShare(t, s, u.ID, body); rr.Code != http.StatusBadRequest {
		t.Fatalf("空 conversations 应当 400，得到 %d：%s", rr.Code, rr.Body.String())
	}
}

func TestShareListOmitsPayloadAndCountsRounds(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")
	id, _ := createShare(t, s, u.ID, samplePayload())

	req := httptest.NewRequest(http.MethodGet, "/api/share", nil)
	req.Header.Set("Authorization", bearer(t, u.ID))
	req.Header.Set("X-Forwarded-Host", "vanta.timefiles.online")
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("列表应当 200，得到 %d：%s", rr.Code, rr.Body.String())
	}
	var out struct {
		Shares []map[string]any `json:"shares"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatalf("解码失败：%v（body=%s）", err, rr.Body.String())
	}
	if len(out.Shares) != 1 {
		t.Fatalf("应当列出 1 条，得到 %d", len(out.Shares))
	}
	row := out.Shares[0]
	if row["id"] != id {
		t.Fatalf("id 对不上：%v", row["id"])
	}
	if _, ok := row["payload"]; ok {
		t.Fatalf("列表绝不能带正文，实际带了：%v", row)
	}
	if row["rounds"].(float64) != 1 || row["convCount"].(float64) != 1 {
		t.Fatalf("轮次/会话数应当在写入时算好：%v", row)
	}
	if !strings.HasSuffix(row["url"].(string), "/share/"+id) {
		t.Fatalf("列表行也要带可复制的链接：%v", row["url"])
	}
}

// TestShareDeleteByOtherUserIs404AndKeepsTheRow —— 属主之外谁都删不掉，
// 而且**不泄露存在性**（不是 403「这条不是你的」，是 404）。
func TestShareDeleteByOtherUserIs404AndKeepsTheRow(t *testing.T) {
	s, st := newAPITestServer(t)
	owner, _ := st.CreateUser("Al", "al@example.com", "hash")
	other, _ := st.CreateUser("Bo", "bo@example.com", "hash")
	id, _ := createShare(t, s, owner.ID, samplePayload())

	req := httptest.NewRequest(http.MethodDelete, "/api/share/"+id, nil)
	req.Header.Set("Authorization", bearer(t, other.ID))
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("删别人的分享必须 404（不是 403，403 等于确认了它存在），得到 %d：%s", rr.Code, rr.Body.String())
	}

	// 记录必须还在，页面也必须还打得开。
	if _, _, err := st.GetSharedConversation(id); err != nil {
		t.Fatalf("非属主的删除请求不该真的删掉记录：%v", err)
	}
	recs, _ := st.ListSharedConversationsByUser(owner.ID)
	if len(recs) != 1 {
		t.Fatalf("属主的列表应当还有 1 条，实际 %d", len(recs))
	}

	// 属主删就该真的删掉，之后页面变「已被作者删除」。
	req = httptest.NewRequest(http.MethodDelete, "/api/share/"+id, nil)
	req.Header.Set("Authorization", bearer(t, owner.ID))
	rr = httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("属主删除应当 200，得到 %d：%s", rr.Code, rr.Body.String())
	}

	page := getSharePage(t, s, id)
	if page.Code != http.StatusNotFound {
		t.Fatalf("删掉之后页面应当 404，得到 %d", page.Code)
	}
	if !strings.Contains(page.Body.String(), "这个分享已被作者删除或不存在") {
		t.Fatalf("404 页要说人话，实际：%s", page.Body.String())
	}
}

// getSharePage 拉一次公开分享页（**不带任何认证头**——这条路是公开的）。
func getSharePage(t *testing.T, s *Server, id string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/share/"+id, nil)
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	return rr
}

func TestSharePageIsPublicAndBumpsViews(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")
	id, _ := createShare(t, s, u.ID, samplePayload())

	rr := getSharePage(t, s, id)
	if rr.Code != http.StatusOK {
		t.Fatalf("分享页应当免登录可读，得到 %d：%s", rr.Code, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("必须覆盖 ServeHTTP 预置的 application/json，实际 %q", ct)
	}
	body := rr.Body.String()
	for _, want := range []string{
		"<!DOCTYPE html>", "0.16.53 发版", "[R1]", "帮我把发版链路再核一遍",
		"命令", "准备 npm 发版事项", "prefers-color-scheme:dark",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少 %q", want)
		}
	}
	// 自包含：没有任何外部请求。
	for _, forbidden := range []string{"<script", "http://", "https://cdn", "<link"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("分享页必须自包含且无脚本，出现了 %q", forbidden)
		}
	}

	getSharePage(t, s, id)
	recs, _ := st.ListSharedConversationsByUser(u.ID)
	if len(recs) != 1 || recs[0].Views != 2 {
		t.Fatalf("浏览计数应当每次渲染 +1，实际 %+v", recs)
	}
}

// TestSharePageEscapesEverything —— 分享页是公网页面，载荷全是用户内容。
// 标题、用户消息、工具标题里的裸 HTML 一律不能原样出现在输出里。
func TestSharePageEscapesEverything(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")

	const scriptTag = `<script>alert(1)</script>`
	const imgBreakout = `"><img src=x onerror=alert(1)>`

	payload := samplePayload()
	payload.Title = scriptTag + " 标题"
	payload.Conversations[0].Title = payload.Title
	payload.Conversations[0].Rounds[0].Items = []shareItem{
		{T: "user", Text: scriptTag + "\n" + imgBreakout},
		{T: "assistant", Text: imgBreakout},
		{T: "tool", Label: imgBreakout, Title: scriptTag, Status: "done"},
		{T: "note", Title: scriptTag, Text: imgBreakout},
		{T: "subagent", Label: scriptTag, Title: imgBreakout, Text: scriptTag, ChildID: imgBreakout},
	}
	// 第二个会话走 <details> 那条渲染路径，它也必须转义。
	second := payload.Conversations[0]
	second.ID = "conv-2"
	second.Role = "subagent"
	second.Name = imgBreakout
	second.Title = scriptTag
	payload.Conversations = append(payload.Conversations, second)

	id, _ := createShare(t, s, u.ID, payload)
	rr := getSharePage(t, s, id)
	if rr.Code != http.StatusOK {
		t.Fatalf("页面应当 200，得到 %d", rr.Code)
	}
	body := rr.Body.String()

	// 判据是「有没有真的标签开出来」：`onerror=` 这样的**文本**在转义之后照样
	// 出现（它就是用户写的字），那不是漏洞；漏洞是 `<script` / `<img` 这种能被
	// 解析成标签的字节。
	for _, raw := range []string{
		scriptTag,
		imgBreakout,
		"<script",
		"<img",
	} {
		if strings.Contains(body, raw) {
			t.Fatalf("原始 HTML 片段 %q 出现在了输出里——分享页是公网页面，"+
				"载荷必须全程 html.EscapeString，且绝不解析 markdown", raw)
		}
	}
	// 转义之后的形态必须在（否则「没出现」只是因为内容被整段丢了）。
	for _, want := range []string{
		"&lt;script&gt;alert(1)&lt;/script&gt;",
		"&#34;&gt;&lt;img src=x onerror=alert(1)&gt;",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("内容应当以转义形态原样呈现，缺少 %q", want)
		}
	}
	// <title> 也是注入面（早年 </title> 断出去的经典）。
	if strings.Contains(body, "<title>"+scriptTag) {
		t.Fatalf("<title> 里也必须转义")
	}
}

// TestShareBaseURLFallsBackToPublicDomain —— 推导不出域名时回落到裸域名，
// 且任何情况下都不拼端口。
func TestShareBaseURLFallsBackToPublicDomain(t *testing.T) {
	cases := []struct {
		name     string
		host     string
		fwdHost  string
		fwdProto string
		want     string
	}{
		{"转发头优先", "127.0.0.1:6050", "vanta.timefiles.online", "https", "https://vanta.timefiles.online"},
		{"隧道保留原 Host", "vanta.timefiles.online", "", "https", "https://vanta.timefiles.online"},
		{"本机直连用 http", "127.0.0.1:6050", "", "", "http://127.0.0.1:6050"},
		{"畸形转发头忽略", "vanta.timefiles.online", "evil host/../x", "https", "https://vanta.timefiles.online"},
		{"没有 Host 就回落", "", "", "", shareFallbackBaseURL},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/share", nil)
			req.Host = tc.host
			if tc.fwdHost != "" {
				req.Header.Set("X-Forwarded-Host", tc.fwdHost)
			}
			if tc.fwdProto != "" {
				req.Header.Set("X-Forwarded-Proto", tc.fwdProto)
			}
			if got := shareBaseURL(req); got != tc.want {
				t.Fatalf("shareBaseURL = %q，期望 %q", got, tc.want)
			}
		})
	}
}

// TestShareUnknownIDRendersMissingPage —— 猜 id 的人看到的是同一张 404 页，
// 从中读不出「这个 id 曾经存在过」。
func TestShareUnknownIDRendersMissingPage(t *testing.T) {
	s, _ := newAPITestServer(t)
	rr := getSharePage(t, s, "definitely-not-a-real-id")
	if rr.Code != http.StatusNotFound {
		t.Fatalf("未知 id 应当 404，得到 %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "这个分享已被作者删除或不存在") {
		t.Fatalf("404 页文案不对：%s", rr.Body.String())
	}
}

// TestShareRequiresAuth —— 三条管理路由都要登录。
func TestShareRequiresAuth(t *testing.T) {
	s, _ := newAPITestServer(t)
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/share"},
		{http.MethodGet, "/api/share"},
		{http.MethodDelete, "/api/share/abc"},
	} {
		rr := httptest.NewRecorder()
		s.ServeHTTP(rr, httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}")))
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s 未登录应当 401，得到 %d", tc.method, tc.path, rr.Code)
		}
	}
}

// TestShareHumanBytes 钉住页头那行的量级换算。
func TestShareHumanBytes(t *testing.T) {
	cases := map[int]string{
		512:                "512 B",
		2048:               "2.0 KB",
		4 << 20:            "4.0 MB",
		1<<20 + 1<<19:      "1.5 MB",
		shareTitleMaxRunes: fmt.Sprintf("%d B", shareTitleMaxRunes),
	}
	for n, want := range cases {
		if got := shareHumanBytes(n); got != want {
			t.Fatalf("shareHumanBytes(%d) = %q，期望 %q", n, got, want)
		}
	}
}
