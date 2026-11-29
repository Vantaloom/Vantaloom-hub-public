package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeSkill is a tiny helper to drop a SKILL.md into dir/<name>/SKILL.md.
func writeSkill(t *testing.T, dir, name, content string) {
	t.Helper()
	sd := filepath.Join(dir, name)
	if err := os.MkdirAll(sd, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sd, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func newSkillsServer(skillsDir string) http.Handler {
	// The skills handlers only need skillsDir; the route table is wired in
	// routes(), which references store/signaling only for OTHER routes that we
	// never hit here. Construct just enough to register and serve /api/skills.
	s := &Server{mux: http.NewServeMux(), skillsDir: skillsDir}
	s.mux.HandleFunc("GET /api/skills", s.handleListSkills)
	s.mux.HandleFunc("GET /api/skills/{name}", s.handleGetSkill)
	return s.mux
}

func TestListSkills(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "official-readme", "---\nname: official-readme\ndescription: How official skills work.\nversion: 1.0\n---\n# body\n")
	writeSkill(t, dir, "code-review", "---\nname: code-review\ndescription: Review checklist.\nversion: \"2.1\"\n---\n# body\n")
	// A sub-dir without SKILL.md must be ignored.
	if err := os.MkdirAll(filepath.Join(dir, "not-a-skill"), 0o755); err != nil {
		t.Fatal(err)
	}

	srv := newSkillsServer(dir)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/skills", nil))

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	var items []skillListItem
	if err := json.Unmarshal(rr.Body.Bytes(), &items); err != nil {
		t.Fatalf("unmarshal: %v (body=%s)", err, rr.Body.String())
	}
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2: %+v", len(items), items)
	}
	// Sorted by name: code-review < official-readme.
	if items[0].Name != "code-review" || items[0].Version != "2.1" {
		t.Errorf("items[0] = %+v", items[0])
	}
	if items[1].Name != "official-readme" || items[1].Description != "How official skills work." {
		t.Errorf("items[1] = %+v", items[1])
	}
}

func TestListSkillsMissingDir(t *testing.T) {
	srv := newSkillsServer(filepath.Join(t.TempDir(), "does-not-exist"))
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/skills", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	if got := strings.TrimSpace(rr.Body.String()); got != "[]" {
		t.Fatalf("body = %q, want []", got)
	}
}

func TestGetSkill(t *testing.T) {
	dir := t.TempDir()
	body := "---\nname: official-readme\ndescription: d\nversion: 1.0\n---\n# Official\nbody text\n"
	writeSkill(t, dir, "official-readme", body)

	srv := newSkillsServer(dir)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/skills/official-readme", nil))

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/markdown") {
		t.Errorf("Content-Type = %q, want text/markdown", ct)
	}
	if rr.Body.String() != body {
		t.Errorf("body mismatch:\n got %q\nwant %q", rr.Body.String(), body)
	}
}

func TestGetSkillByFrontmatterName(t *testing.T) {
	dir := t.TempDir()
	// Dir name differs from frontmatter name.
	body := "---\nname: fancy-name\ndescription: d\n---\n# x\n"
	writeSkill(t, dir, "dir-name", body)

	srv := newSkillsServer(dir)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/skills/fancy-name", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%s)", rr.Code, rr.Body.String())
	}
	if rr.Body.String() != body {
		t.Errorf("body mismatch")
	}
}

func TestGetSkillNotFound(t *testing.T) {
	srv := newSkillsServer(t.TempDir())
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/skills/nope", nil))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rr.Code)
	}
}

func TestGetSkillRejectsTraversal(t *testing.T) {
	// safeSkillName is the handler-level defense; ".." style paths that survive
	// the mux's path-cleaning must be rejected with 400.
	if safeSkillName("..") || safeSkillName("foo..bar") || safeSkillName("a/b") || safeSkillName(`a\b`) {
		t.Fatal("safeSkillName accepted a traversal/separator name")
	}
	if !safeSkillName("official-readme") {
		t.Fatal("safeSkillName rejected a valid kebab name")
	}

	srv := newSkillsServer(t.TempDir())
	// "foo..bar" reaches the handler (no separator) → 400 from safeSkillName.
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/skills/foo..bar", nil))
	if rr.Code != http.StatusBadRequest {
		t.Errorf("name foo..bar: status = %d, want 400", rr.Code)
	}
}

func TestParseFrontmatter(t *testing.T) {
	fm := parseFrontmatter([]byte("---\nname: a\ndescription: 'quoted: value'\nversion: 1.0 # comment\n---\nbody\n"))
	if fm["name"] != "a" {
		t.Errorf("name = %q", fm["name"])
	}
	if fm["description"] != "quoted: value" {
		t.Errorf("description = %q", fm["description"])
	}
	if fm["version"] != "1.0" {
		t.Errorf("version = %q", fm["version"])
	}
	if got := parseFrontmatter([]byte("no frontmatter here")); len(got) != 0 {
		t.Errorf("expected empty map, got %+v", got)
	}
}
