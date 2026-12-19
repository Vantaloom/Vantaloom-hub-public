package api

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"
)

// Extension developer docs (ExtensionDoc).
//
// The doc set is EMBEDDED in the hub binary rather than read from a directory
// on the box (unlike skills, which are user-curated content). Docs describe the
// plugin contract of a specific runtime version, so they must ship and version
// together with the binary — a docs directory that deploy forgets to sync is
// worse than no docs at all.
//
// The index is DERIVED from the files' frontmatter, never stored separately:
// adding a page = dropping one .md into extdocs/ with a frontmatter block. There
// is no manifest to keep in sync (and therefore no way for it to drift).
//
// Surface (all public, no auth — this is developer documentation):
//
//	GET /api/extension-docs           → JSON index {revision, hostVersion, docs:[…]}
//	GET /api/extension-docs/llms.txt  → agent-friendly plain-text index (llms.txt)
//	GET /api/extension-docs/all.md    → every doc concatenated, one fetch
//	GET /api/extension-docs/{slug}    → one doc's raw markdown (.md suffix optional)
//
// Go 1.22 mux precedence puts the two literal paths ahead of the {slug}
// wildcard, so "llms.txt"/"all.md" can never be shadowed by a doc named that.

//go:embed all:extdocs
var extensionDocsFS embed.FS

const extensionDocsRoot = "extdocs"

// extensionDocsRevision dates the doc set. Bump it when the docs change in a way
// consumers should re-fetch for.
const extensionDocsRevision = "2026-09-15"

// extensionDocsHostVersion is the Vantaloom runtime version whose plugin
// contract these docs describe.
const extensionDocsHostVersion = "0.16.63"

// extensionDoc is one documentation page. Body is the markdown WITHOUT its
// frontmatter block (the frontmatter is index metadata, not prose).
type extensionDoc struct {
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Category    string `json:"category,omitempty"`
	Order       int    `json:"order"`
	Bytes       int    `json:"bytes"`
	body        string
}

// loadExtensionDocs reads and parses every embedded page, sorted by
// (order, slug). Parsing is cheap (a dozen small files) and happens per request
// so a doc edit never needs a process restart in development.
func loadExtensionDocs() []extensionDoc {
	entries, err := fs.ReadDir(extensionDocsFS, extensionDocsRoot)
	if err != nil {
		return nil
	}
	docs := make([]extensionDoc, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		raw, rerr := extensionDocsFS.ReadFile(path.Join(extensionDocsRoot, entry.Name()))
		if rerr != nil {
			continue
		}
		fm := parseFrontmatter(raw)
		slug := fm["slug"]
		if slug == "" {
			slug = strings.TrimSuffix(entry.Name(), ".md")
		}
		body := stripFrontmatter(string(raw))
		title := fm["title"]
		if title == "" {
			title = slug
		}
		order, _ := strconv.Atoi(fm["order"])
		docs = append(docs, extensionDoc{
			Slug:        slug,
			Title:       title,
			Description: fm["description"],
			Category:    fm["category"],
			Order:       order,
			Bytes:       len(body),
			body:        body,
		})
	}
	sort.Slice(docs, func(i, j int) bool {
		if docs[i].Order != docs[j].Order {
			return docs[i].Order < docs[j].Order
		}
		return docs[i].Slug < docs[j].Slug
	})
	return docs
}

// parseFrontmatter extracts simple YAML key: value pairs from a leading ---...--- block.
func parseFrontmatter(raw []byte) map[string]string {
	out := map[string]string{}
	text := strings.TrimPrefix(string(raw), "\ufeff")
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(strings.TrimLeft(normalized, " \t\n"), "---") {
		return out
	}
	lines := strings.Split(normalized, "\n")
	start := -1
	for i, ln := range lines {
		if strings.TrimSpace(ln) == "---" {
			start = i
			break
		}
	}
	if start < 0 {
		return out
	}
	for i := start + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "---" {
			break
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		idx := strings.IndexByte(trimmed, ':')
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(trimmed[:idx])
		v := strings.TrimSpace(trimmed[idx+1:])
		v = strings.Trim(v, `"'`)
		if k != "" {
			out[k] = v
		}
	}
	return out
}

// stripFrontmatter removes a leading ---…--- block, returning the prose. When
// there is no frontmatter the input is returned unchanged.
func stripFrontmatter(text string) string {
	text = strings.TrimPrefix(text, "\ufeff")
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(strings.TrimLeft(normalized, " \t\n"), "---") {
		return normalized
	}
	lines := strings.Split(normalized, "\n")
	start := -1
	for i, ln := range lines {
		if strings.TrimSpace(ln) == "---" {
			start = i
			break
		}
		if strings.TrimSpace(ln) != "" {
			return normalized
		}
	}
	if start < 0 {
		return normalized
	}
	for i := start + 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return strings.TrimLeft(strings.Join(lines[i+1:], "\n"), "\n")
		}
	}
	return normalized
}

// handleListExtensionDocs answers the JSON index.
func (s *Server) handleListExtensionDocs(w http.ResponseWriter, r *http.Request) {
	docs := loadExtensionDocs()
	out := make([]extensionDoc, 0, len(docs))
	out = append(out, docs...)
	writeJSON(w, http.StatusOK, map[string]any{
		"revision":    extensionDocsRevision,
		"hostVersion": extensionDocsHostVersion,
		"count":       len(out),
		"docs":        out,
		// Spelled out so an agent that fetched only the index knows how to
		// reach everything else without guessing.
		"endpoints": map[string]string{
			"index":  "/api/extension-docs",
			"doc":    "/api/extension-docs/{slug}",
			"all":    "/api/extension-docs/all.md",
			"llms":   "/api/extension-docs/llms.txt",
			"format": "text/markdown",
		},
	})
}

// handleGetExtensionDoc serves one page's raw markdown. The .md suffix is
// optional so both /api/extension-docs/manifest and .../manifest.md work.
func (s *Server) handleGetExtensionDoc(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSuffix(r.PathValue("slug"), ".md")
	if slug == "" || strings.ContainsAny(slug, `/\`) || strings.Contains(slug, "..") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid doc slug"})
		return
	}
	for _, doc := range loadExtensionDocs() {
		if doc.Slug != slug {
			continue
		}
		writeMarkdown(w, doc.body)
		return
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "doc not found"})
}

// handleAllExtensionDocs concatenates every page into one markdown document —
// the single fetch an agent needs to hold the whole contract in context.
func (s *Server) handleAllExtensionDocs(w http.ResponseWriter, r *http.Request) {
	docs := loadExtensionDocs()
	var b strings.Builder
	b.WriteString("# Vantaloom 扩展开发文档（全集）\n\n")
	b.WriteString("修订：" + extensionDocsRevision + " ｜ 对应运行时：" + extensionDocsHostVersion + "\n\n")
	b.WriteString("本文件是 " + strconv.Itoa(len(docs)) + " 篇文档的顺序拼接。单篇获取：`GET /api/extension-docs/{slug}`。\n\n")
	for _, doc := range docs {
		b.WriteString("\n\n---\n\n")
		b.WriteString("<!-- doc: " + doc.Slug + " -->\n\n")
		b.WriteString(doc.body)
		b.WriteString("\n")
	}
	writeMarkdown(w, b.String())
}

// handleExtensionDocsLLMs answers the llms.txt discovery convention: a plain
// text index with one link per page, so an agent handed only the site root can
// enumerate the doc set.
func (s *Server) handleExtensionDocsLLMs(w http.ResponseWriter, r *http.Request) {
	docs := loadExtensionDocs()
	base := "https://" + r.Host
	if r.TLS == nil && (strings.HasPrefix(r.Host, "127.0.0.1") || strings.HasPrefix(r.Host, "localhost")) {
		base = "http://" + r.Host
	}

	var b strings.Builder
	b.WriteString("# Vantaloom 扩展开发文档\n\n")
	b.WriteString("> Vantaloom 插件（扩展）系统的开发者文档。插件用 JavaScript 或 MCP 服务器编写，")
	b.WriteString("经清单声明能力、经用户授权获得权限，向 agent 贡献工具、卡片、斜杠命令与对外 HTTP 路由。\n\n")
	b.WriteString("修订 " + extensionDocsRevision + "，对应运行时 " + extensionDocsHostVersion + "。\n\n")
	b.WriteString("全部内容一次取回：" + base + "/api/extension-docs/all.md\n")
	b.WriteString("机器可读索引：" + base + "/api/extension-docs\n\n")
	b.WriteString("## 文档\n\n")
	for _, doc := range docs {
		line := "- [" + doc.Title + "](" + base + "/api/extension-docs/" + doc.Slug + ".md)"
		if doc.Description != "" {
			line += "：" + doc.Description
		}
		b.WriteString(line + "\n")
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

func writeMarkdown(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}
