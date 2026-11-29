package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/relay"
	"github.com/vantaloom/hub/internal/signaling"
	"github.com/vantaloom/hub/internal/store"
)

func searchJSON(t *testing.T, srv *httptest.Server, token, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, srv.URL+path, rd)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	if strings.Contains(string(raw), "bocha-secret") || strings.Contains(string(raw), "builtin-secret") {
		t.Fatalf("响应里出现了 API Key 原文: %s", raw)
	}
	return resp.StatusCode, out
}

// 整条路：内置渠道 → 加一个博查渠道 → 搜不通时不让切 → 修好了切过去 → /api/search 回 Tavily 形状
// → 删掉正在用的 ⇒ 退回内置。
func TestSearchChannelsEndToEnd(t *testing.T) {
	var builtinHits atomic.Int32
	builtin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		builtinHits.Add(1)
		if r.Header.Get("Authorization") != "Bearer builtin-secret" {
			t.Errorf("内置渠道没带 Key")
		}
		_, _ = io.WriteString(w, `{"results":[{"title":"内置","url":"https://builtin","content":"b"}]}`)
	}))
	defer builtin.Close()

	var bochaHealthy atomic.Bool
	var bochaHits atomic.Int32
	bocha := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bochaHits.Add(1)
		if !bochaHealthy.Load() {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"msg":"invalid key"}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer bocha-secret" {
			t.Errorf("博查渠道没带 Key")
		}
		_, _ = io.WriteString(w, `{"data":{"webPages":{"value":[{"name":"博查","url":"https://bocha","snippet":"s","summary":"摘要"}]}}}`)
	}))
	defer bocha.Close()

	st, err := store.New(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := NewServer(st, signaling.NewServer(), relay.NewServer(""), t.TempDir(), t.TempDir(), builtin.URL, "builtin-secret")
	srv := httptest.NewServer(s)
	defer srv.Close()

	admin, _ := st.CreateUser("admin", "admin@example.com", "h")
	_ = st.SetUserAdmin(admin.ID, true)
	adminJWT, _ := auth.GenerateToken(admin.ID)
	user, _ := st.CreateUser("u", "u@example.com", "h")
	userJWT, _ := auth.GenerateToken(user.ID)

	search := func() map[string]any {
		t.Helper()
		code, body := searchJSON(t, srv, userJWT, "POST", "/api/search", map[string]any{"query": "hello", "count": 3})
		if code != http.StatusOK {
			t.Fatalf("/api/search → %d %v", code, body)
		}
		return body
	}
	firstTitle := func(body map[string]any) string {
		results, _ := body["results"].([]any)
		if len(results) == 0 {
			return ""
		}
		return results[0].(map[string]any)["title"].(string)
	}

	if got := firstTitle(search()); got != "内置" {
		t.Fatalf("没选渠道时应当走内置，got %q", got)
	}

	// 普通用户碰不到管理接口。
	if code, _ := searchJSON(t, srv, userJWT, "GET", "/api/admin/search-channels", nil); code != http.StatusForbidden {
		t.Fatalf("非管理员 → %d", code)
	}

	code, body := searchJSON(t, srv, adminJWT, "POST", "/api/admin/search-channels", map[string]any{
		"provider": "bocha", "endpoint": bocha.URL, "apiKey": "bocha-secret",
	})
	if code != http.StatusCreated || body["activeId"] != "builtin" {
		t.Fatalf("新建 → %d %v", code, body)
	}
	id, _ := body["createdId"].(string)
	channels := body["channels"].([]any)
	if len(channels) != 2 || channels[1].(map[string]any)["keyHint"] != "••••cret" || channels[1].(map[string]any)["name"] != "博查" {
		t.Fatalf("列表 = %v", channels)
	}

	if code, _ := searchJSON(t, srv, adminJWT, "POST", "/api/admin/search-channels", map[string]any{"provider": "bocha", "endpoint": "ftp://x"}); code != http.StatusBadRequest {
		t.Fatalf("非 http(s) 地址应当 400，got %d", code)
	}

	// 搜不通（401）：测试报出原因；选用被拒，仍然走内置。
	code, body = searchJSON(t, srv, adminJWT, "POST", "/api/admin/search-channels/test", map[string]any{"id": id})
	if code != http.StatusOK || body["ok"] != false || !strings.Contains(body["error"].(string), "401") {
		t.Fatalf("测试 → %d %v", code, body)
	}
	code, body = searchJSON(t, srv, adminJWT, "POST", "/api/admin/search-channels/"+id+"/activate", nil)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("搜不通也切过去了: %d %v", code, body)
	}
	if got := firstTitle(search()); got != "内置" {
		t.Fatalf("切换被拒后应当仍走内置，got %q", got)
	}

	// 修好了：测试通过，选用成功，/api/search 走博查、回 Tavily 形状（content = 摘要）。
	bochaHealthy.Store(true)
	code, body = searchJSON(t, srv, adminJWT, "POST", "/api/admin/search-channels/"+id+"/activate", nil)
	if code != http.StatusOK || body["activeId"] != id {
		t.Fatalf("选用 → %d %v", code, body)
	}
	got := search()
	results := got["results"].([]any)
	first := results[0].(map[string]any)
	if first["title"] != "博查" || first["url"] != "https://bocha" || first["content"] != "摘要" || got["query"] != "hello" {
		t.Fatalf("结果 = %v", got)
	}

	// 改名字、不填 Key ⇒ Key 不变，照样能搜。
	code, _ = searchJSON(t, srv, adminJWT, "PUT", "/api/admin/search-channels/"+id, map[string]any{
		"name": "博查备用", "provider": "bocha", "endpoint": bocha.URL, "apiKey": "",
	})
	if code != http.StatusOK || firstTitle(search()) != "博查" {
		t.Fatalf("改名后 → %d", code)
	}

	// 草稿测试（还没保存的参数）：Key 用请求里的。
	code, body = searchJSON(t, srv, adminJWT, "POST", "/api/admin/search-channels/test", map[string]any{
		"provider": "tavily", "endpoint": builtin.URL, "apiKey": "builtin-secret", "query": "x",
	})
	if code != http.StatusOK || body["ok"] != true || body["count"] != float64(1) {
		t.Fatalf("草稿测试 → %d %v", code, body)
	}

	// 内置渠道不能改、不能删。
	if code, _ := searchJSON(t, srv, adminJWT, "DELETE", "/api/admin/search-channels/builtin", nil); code != http.StatusBadRequest {
		t.Fatalf("删内置 → %d", code)
	}

	// 删掉正在用的 ⇒ 退回内置。
	code, body = searchJSON(t, srv, adminJWT, "DELETE", "/api/admin/search-channels/"+id, nil)
	if code != http.StatusOK || body["activeId"] != "builtin" {
		t.Fatalf("删除 → %d %v", code, body)
	}
	before := builtinHits.Load()
	if firstTitle(search()) != "内置" || builtinHits.Load() != before+1 {
		t.Fatal("删掉正在用的渠道后应当退回内置")
	}
}
