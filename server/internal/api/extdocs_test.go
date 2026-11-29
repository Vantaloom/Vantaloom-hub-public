package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The doc index is DERIVED from frontmatter, so a page that forgets its
// frontmatter (or misspells a key) would silently fall back to its filename and
// land in an unnamed category. This test is the guard: every embedded page must
// carry the four index fields, and slugs must be unique.
func TestExtensionDocsIndexIsWellFormed(t *testing.T) {
	docs := loadExtensionDocs()
	if len(docs) == 0 {
		t.Fatal("没有加载到任何扩展文档（embed 路径或目录名不对？）")
	}
	seen := map[string]bool{}
	for _, doc := range docs {
		if seen[doc.Slug] {
			t.Errorf("slug 重复: %q", doc.Slug)
		}
		seen[doc.Slug] = true
		if doc.Title == "" || doc.Title == doc.Slug {
			t.Errorf("%s: 缺少 frontmatter title", doc.Slug)
		}
		if doc.Description == "" {
			t.Errorf("%s: 缺少 frontmatter description", doc.Slug)
		}
		if doc.Category == "" {
			t.Errorf("%s: 缺少 frontmatter category", doc.Slug)
		}
		if doc.Order == 0 {
			t.Errorf("%s: 缺少 frontmatter order（排序会退化成字母序）", doc.Slug)
		}
		if strings.HasPrefix(strings.TrimSpace(doc.body), "---") {
			t.Errorf("%s: frontmatter 没被剥掉", doc.Slug)
		}
		if len(doc.body) < 200 {
			t.Errorf("%s: 正文过短（%d 字节），可能是解析出错", doc.Slug, len(doc.body))
		}
	}
	// Sorted by (order, slug).
	for i := 1; i < len(docs); i++ {
		if docs[i-1].Order > docs[i].Order {
			t.Fatalf("索引未按 order 排序: %s(%d) 在 %s(%d) 之前",
				docs[i-1].Slug, docs[i-1].Order, docs[i].Slug, docs[i].Order)
		}
	}
}

func TestExtensionDocsEndpoints(t *testing.T) {
	s := &Server{}

	// Index.
	rec := httptest.NewRecorder()
	s.handleListExtensionDocs(rec, httptest.NewRequest(http.MethodGet, "/api/extension-docs", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("索引状态码 = %d", rec.Code)
	}
	var index struct {
		Count int `json:"count"`
		Docs  []struct {
			Slug string `json:"slug"`
		} `json:"docs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &index); err != nil {
		t.Fatalf("索引不是合法 JSON: %v", err)
	}
	if index.Count != len(index.Docs) || index.Count == 0 {
		t.Fatalf("索引 count=%d docs=%d", index.Count, len(index.Docs))
	}

	// Every listed slug must resolve, with and without the .md suffix.
	for _, doc := range index.Docs {
		for _, path := range []string{doc.Slug, doc.Slug + ".md"} {
			r := httptest.NewRequest(http.MethodGet, "/api/extension-docs/"+path, nil)
			r.SetPathValue("slug", path)
			w := httptest.NewRecorder()
			s.handleGetExtensionDoc(w, r)
			if w.Code != http.StatusOK {
				t.Fatalf("%s: 状态码 = %d", path, w.Code)
			}
			if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/markdown") {
				t.Fatalf("%s: Content-Type = %q", path, ct)
			}
			if w.Body.Len() == 0 {
				t.Fatalf("%s: 空正文", path)
			}
		}
	}

	// Unknown slug → 404, traversal → 400.
	for _, tc := range []struct {
		slug string
		want int
	}{
		{"nope", http.StatusNotFound},
		{"..", http.StatusBadRequest},
	} {
		r := httptest.NewRequest(http.MethodGet, "/api/extension-docs/x", nil)
		r.SetPathValue("slug", tc.slug)
		w := httptest.NewRecorder()
		s.handleGetExtensionDoc(w, r)
		if w.Code != tc.want {
			t.Fatalf("slug %q: 状态码 = %d，期望 %d", tc.slug, w.Code, tc.want)
		}
	}

	// all.md contains every page.
	w := httptest.NewRecorder()
	s.handleAllExtensionDocs(w, httptest.NewRequest(http.MethodGet, "/api/extension-docs/all.md", nil))
	all := w.Body.String()
	for _, doc := range index.Docs {
		if !strings.Contains(all, "<!-- doc: "+doc.Slug+" -->") {
			t.Fatalf("all.md 缺少 %s", doc.Slug)
		}
	}

	// llms.txt links every page absolutely.
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/extension-docs/llms.txt", nil)
	req.Host = "vanta.timefiles.online"
	s.handleExtensionDocsLLMs(w, req)
	llms := w.Body.String()
	for _, doc := range index.Docs {
		if !strings.Contains(llms, "https://vanta.timefiles.online/api/extension-docs/"+doc.Slug+".md") {
			t.Fatalf("llms.txt 缺少 %s 的绝对链接", doc.Slug)
		}
	}
}

// The routes must actually be reachable through the mux, and the two literal
// paths must win over the {slug} wildcard (Go 1.22 precedence) — otherwise
// "llms.txt" would be looked up as a doc slug and 404.
func TestExtensionDocsRoutePrecedence(t *testing.T) {
	mux := http.NewServeMux()
	s := &Server{mux: mux}
	s.mux.HandleFunc("GET /api/extension-docs", s.handleListExtensionDocs)
	s.mux.HandleFunc("GET /api/extension-docs/llms.txt", s.handleExtensionDocsLLMs)
	s.mux.HandleFunc("GET /api/extension-docs/all.md", s.handleAllExtensionDocs)
	s.mux.HandleFunc("GET /api/extension-docs/{slug}", s.handleGetExtensionDoc)

	for path, wantPrefix := range map[string]string{
		"/api/extension-docs":             "application/json",
		"/api/extension-docs/llms.txt":    "text/plain",
		"/api/extension-docs/all.md":      "text/markdown",
		"/api/extension-docs/overview":    "text/markdown",
		"/api/extension-docs/overview.md": "text/markdown",
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s: 状态码 = %d", path, w.Code)
		}
		if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, wantPrefix) {
			t.Fatalf("%s: Content-Type = %q，期望前缀 %q", path, ct, wantPrefix)
		}
	}
}
