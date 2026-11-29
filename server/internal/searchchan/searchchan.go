// Package searchchan 是 Hub 官方搜索（POST /api/search）背后的检索渠道。
//
// 以前上游只有一个：start-hub.ps1 注入的 VANTALOOM_HUB_SEARCH_URL / _KEY（Grok 搜索，
// Tavily 格式）。现在管理员可以在「搜索计费」页再加几个渠道——Tavily、博查、Brave、Serper，
// 与 Vantaloom 本体「设置 → 模型 → 联网搜索」的检索渠道同一套请求格式——自己填 API Key 与
// 接口地址，选一个用，用之前先真搜一次看通不通。
//
// 不管上游是哪家，/api/search 回给客户端的永远是 Tavily 形状
// {"query": ..., "results": [{"title","url","content"}]}：本体的 hub 渠道按这个解析
// （apps/api/internal/server/search_tool.go 的 hubSearchFn），换上游不需要客户端更新。
package searchchan

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Provider 是一种检索服务的请求格式。
type Provider struct {
	ID              string `json:"id"`
	Label           string `json:"label"`
	DefaultEndpoint string `json:"defaultEndpoint"`
}

// Providers 是能选的检索服务（顺序即界面上的顺序）。
var Providers = []Provider{
	{ID: "tavily", Label: "Tavily", DefaultEndpoint: "https://api.tavily.com/search"},
	{ID: "bocha", Label: "博查", DefaultEndpoint: "https://api.bochaai.com/v1/web-search"},
	{ID: "brave", Label: "Brave", DefaultEndpoint: "https://api.search.brave.com/res/v1/web/search"},
	{ID: "serper", Label: "Serper", DefaultEndpoint: "https://google.serper.dev/search"},
}

// LookupProvider 按 id 找检索服务。
func LookupProvider(id string) (Provider, bool) {
	for _, p := range Providers {
		if p.ID == id {
			return p, true
		}
	}
	return Provider{}, false
}

// Channel 是一次搜索要用的渠道参数。
type Channel struct {
	Provider string
	Endpoint string // 空 = 这种服务的默认地址
	APIKey   string
}

// Result 是一条搜索结果（Tavily 形状的字段名）。
type Result struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Content string `json:"content"`
}

// Response 是 /api/search 回给客户端的形状。
type Response struct {
	Query   string   `json:"query"`
	Results []Result `json:"results"`
}

// UpstreamError 是上游回了非 2xx。Body 只截一小段，给管理员测试时看原因。
type UpstreamError struct {
	Provider string
	Status   int
	Body     string
}

func (e *UpstreamError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("%s 返回 HTTP %d", e.Provider, e.Status)
	}
	return fmt.Sprintf("%s 返回 HTTP %d：%s", e.Provider, e.Status, e.Body)
}

const maxBody = 4 << 20

// Search 用 ch 搜一次 query，最多 n 条，结果归一成 Tavily 形状。
func Search(ctx context.Context, client *http.Client, ch Channel, query string, n int) ([]Result, error) {
	p, ok := LookupProvider(ch.Provider)
	if !ok {
		return nil, fmt.Errorf("不认识的检索服务 %q", ch.Provider)
	}
	endpoint := strings.TrimSpace(ch.Endpoint)
	if endpoint == "" {
		endpoint = p.DefaultEndpoint
	}
	key := strings.TrimSpace(ch.APIKey)
	switch p.ID {
	case "tavily":
		return tavily(ctx, client, p, endpoint, key, query, n)
	case "bocha":
		return bocha(ctx, client, p, endpoint, key, query, n)
	case "brave":
		return brave(ctx, client, p, endpoint, key, query, n)
	case "serper":
		return serper(ctx, client, p, endpoint, key, query, n)
	}
	return nil, fmt.Errorf("不认识的检索服务 %q", ch.Provider)
}

func send(client *http.Client, req *http.Request, p Provider) ([]byte, error) {
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		// *url.Error 带着完整网址——Brave 的网址里就是用户搜的词，不能进日志。只留原因。
		var ue *url.Error
		if errors.As(err, &ue) {
			if errors.Is(ue.Err, context.DeadlineExceeded) || ue.Timeout() {
				return nil, fmt.Errorf("%s 超时没有回答", p.Label)
			}
			return nil, fmt.Errorf("连不上 %s：%v", p.Label, ue.Err)
		}
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(body))
		if r := []rune(msg); len(r) > 300 {
			msg = string(r[:300])
		}
		return nil, &UpstreamError{Provider: p.Label, Status: resp.StatusCode, Body: msg}
	}
	return body, nil
}

func postJSON(ctx context.Context, client *http.Client, p Provider, endpoint string, payload any, headers map[string]string) ([]byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	return send(client, req, p)
}

func parseErr(p Provider, err error) error {
	return fmt.Errorf("%s 的回答不是预期的格式：%w", p.Label, err)
}

// Tavily：POST {api_key, query, max_results}，Key 同时放 Bearer（新版接口）。
// 内置的 Grok 搜索也是这个形状。
func tavily(ctx context.Context, client *http.Client, p Provider, endpoint, key, query string, n int) ([]Result, error) {
	payload := map[string]any{"query": query, "max_results": n, "search_depth": "basic"}
	headers := map[string]string{}
	if key != "" {
		payload["api_key"] = key
		headers["Authorization"] = "Bearer " + key
	}
	body, err := postJSON(ctx, client, p, endpoint, payload, headers)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Results []Result `json:"results"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, parseErr(p, err)
	}
	return parsed.Results, nil
}

// 博查：POST {query, count, summary}，Bearer；回答是 Bing 形状。
func bocha(ctx context.Context, client *http.Client, p Provider, endpoint, key, query string, n int) ([]Result, error) {
	body, err := postJSON(ctx, client, p, endpoint, map[string]any{"query": query, "count": n, "summary": true},
		map[string]string{"Authorization": bearer(key)})
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Data struct {
			WebPages struct {
				Value []struct {
					Name    string `json:"name"`
					URL     string `json:"url"`
					Snippet string `json:"snippet"`
					Summary string `json:"summary"`
				} `json:"value"`
			} `json:"webPages"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, parseErr(p, err)
	}
	out := make([]Result, 0, len(parsed.Data.WebPages.Value))
	for _, r := range parsed.Data.WebPages.Value {
		content := r.Snippet
		if strings.TrimSpace(r.Summary) != "" {
			content = r.Summary
		}
		out = append(out, Result{Title: r.Name, URL: r.URL, Content: content})
	}
	return out, nil
}

// Brave：GET ?q=&count=，X-Subscription-Token。
func brave(ctx context.Context, client *http.Client, p Provider, endpoint, key, query string, n int) ([]Result, error) {
	q := url.Values{}
	q.Set("q", query)
	q.Set("count", strconv.Itoa(n))
	sep := "?"
	if strings.Contains(endpoint, "?") {
		sep = "&"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+sep+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	if key != "" {
		req.Header.Set("X-Subscription-Token", key)
	}
	body, err := send(client, req, p)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Web struct {
			Results []struct {
				Title       string `json:"title"`
				URL         string `json:"url"`
				Description string `json:"description"`
			} `json:"results"`
		} `json:"web"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, parseErr(p, err)
	}
	out := make([]Result, 0, len(parsed.Web.Results))
	for _, r := range parsed.Web.Results {
		out = append(out, Result{Title: r.Title, URL: r.URL, Content: r.Description})
	}
	return out, nil
}

// Serper：POST {q, num}，X-API-KEY。
func serper(ctx context.Context, client *http.Client, p Provider, endpoint, key, query string, n int) ([]Result, error) {
	body, err := postJSON(ctx, client, p, endpoint, map[string]any{"q": query, "num": n},
		map[string]string{"X-API-KEY": key})
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Organic []struct {
			Title   string `json:"title"`
			Link    string `json:"link"`
			Snippet string `json:"snippet"`
		} `json:"organic"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, parseErr(p, err)
	}
	out := make([]Result, 0, len(parsed.Organic))
	for _, r := range parsed.Organic {
		out = append(out, Result{Title: r.Title, URL: r.Link, Content: r.Snippet})
	}
	return out, nil
}

func bearer(key string) string {
	if key == "" {
		return ""
	}
	return "Bearer " + key
}

// KeyHint 给界面看的 Key 提示：只露最后 4 位。
func KeyHint(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	r := []rune(key)
	if len(r) <= 4 {
		return "••••"
	}
	return "••••" + string(r[len(r)-4:])
}
