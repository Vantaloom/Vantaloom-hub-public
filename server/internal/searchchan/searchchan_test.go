package searchchan

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// 每种检索服务：请求格式（地址、Key 放哪、参数名）对，回答归一成 Tavily 形状。
func TestProvidersSpeakTheirOwnFormatAndNormalize(t *testing.T) {
	cases := []struct {
		provider string
		check    func(t *testing.T, r *http.Request, body map[string]any)
		reply    string
	}{
		{
			provider: "tavily",
			check: func(t *testing.T, r *http.Request, body map[string]any) {
				if r.Header.Get("Authorization") != "Bearer k-1" || body["api_key"] != "k-1" || body["query"] != "q" || body["max_results"] != float64(3) {
					t.Errorf("tavily request: %v %v", r.Header, body)
				}
			},
			reply: `{"results":[{"title":"T","url":"https://t","content":"C"}],"answer":"x"}`,
		},
		{
			provider: "bocha",
			check: func(t *testing.T, r *http.Request, body map[string]any) {
				if r.Header.Get("Authorization") != "Bearer k-1" || body["query"] != "q" || body["count"] != float64(3) {
					t.Errorf("bocha request: %v %v", r.Header, body)
				}
			},
			reply: `{"data":{"webPages":{"value":[{"name":"T","url":"https://t","snippet":"S","summary":"C"}]}}}`,
		},
		{
			provider: "brave",
			check: func(t *testing.T, r *http.Request, _ map[string]any) {
				if r.Method != http.MethodGet || r.Header.Get("X-Subscription-Token") != "k-1" || r.URL.Query().Get("q") != "q" || r.URL.Query().Get("count") != "3" {
					t.Errorf("brave request: %s %v %v", r.Method, r.Header, r.URL.Query())
				}
			},
			reply: `{"web":{"results":[{"title":"T","url":"https://t","description":"C"}]}}`,
		},
		{
			provider: "serper",
			check: func(t *testing.T, r *http.Request, body map[string]any) {
				if r.Header.Get("X-API-KEY") != "k-1" || body["q"] != "q" || body["num"] != float64(3) {
					t.Errorf("serper request: %v %v", r.Header, body)
				}
			},
			reply: `{"organic":[{"title":"T","link":"https://t","snippet":"C"}]}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				raw, _ := io.ReadAll(r.Body)
				_ = json.Unmarshal(raw, &body)
				tc.check(t, r, body)
				_, _ = io.WriteString(w, tc.reply)
			}))
			defer srv.Close()
			got, err := Search(context.Background(), srv.Client(), Channel{Provider: tc.provider, Endpoint: srv.URL, APIKey: " k-1 "}, "q", 3)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0] != (Result{Title: "T", URL: "https://t", Content: "C"}) {
				t.Fatalf("normalized = %+v", got)
			}
		})
	}
}

// 上游拒绝：报出状态码与一小段原话；连不上：错误里没有网址（Brave 的网址里就是用户搜的词）。
func TestErrorsCarryTheReasonButNotTheQuery(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"invalid api key"}`)
	}))
	defer srv.Close()
	_, err := Search(context.Background(), srv.Client(), Channel{Provider: "serper", Endpoint: srv.URL, APIKey: "bad"}, "q", 3)
	var upstream *UpstreamError
	if !errors.As(err, &upstream) || upstream.Status != http.StatusUnauthorized || !strings.Contains(err.Error(), "invalid api key") {
		t.Fatalf("err = %v", err)
	}

	dead := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	addr := dead.URL
	dead.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err = Search(ctx, http.DefaultClient, Channel{Provider: "brave", Endpoint: addr, APIKey: "k"}, "我的私密搜索词", 3)
	if err == nil || strings.Contains(err.Error(), "私密") || strings.Contains(err.Error(), "%E6") {
		t.Fatalf("连不上的错误里不该带用户搜的词: %v", err)
	}

	if _, err := Search(context.Background(), http.DefaultClient, Channel{Provider: "nope"}, "q", 3); err == nil {
		t.Fatal("不认识的检索服务应当报错")
	}
}

func TestKeyHint(t *testing.T) {
	for in, want := range map[string]string{"": "", "abc": "••••", "sk-1234567890": "••••7890"} {
		if got := KeyHint(in); got != want {
			t.Errorf("KeyHint(%q) = %q, want %q", in, got, want)
		}
	}
}
