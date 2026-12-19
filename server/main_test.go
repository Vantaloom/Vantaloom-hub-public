package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTopMuxRoutesAPIAndInstallersBeforeStaticFallback(t *testing.T) {
	webRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(webRoot, "index.html"), []byte("STATIC-INDEX"), 0o644); err != nil {
		t.Fatalf("write index: %v", err)
	}

	apiHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("API:" + r.URL.Path))
	})
	mux := newTopMux(apiHandler, webRoot)

	cases := []struct{ path, want string }{
		{"/install.ps1", "API:/install.ps1"},
		{"/install.sh", "API:/install.sh"},
		{"/api/health", "API:/api/health"},
		{"/api/machines/topology", "API:/api/machines/topology"},
		{"/v1/models", "API:/v1/models"},
		{"/dashboard/topology", "STATIC-INDEX"},
		{"/", "STATIC-INDEX"},
	}
	for _, tc := range cases {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if got := rr.Body.String(); got != tc.want {
			t.Fatalf("%s routed to wrong handler: got %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestStaticWebHandlerDeniesDotfiles(t *testing.T) {
	webRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(webRoot, "index.html"), []byte("STATIC-INDEX"), 0o644); err != nil {
		t.Fatalf("write index: %v", err)
	}
	if err := os.WriteFile(filepath.Join(webRoot, ".jwt-secret"), []byte("TOP-SECRET"), 0o644); err != nil {
		t.Fatalf("write dotfile: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(webRoot, ".hidden"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(webRoot, ".hidden", "leak.txt"), []byte("TOP-SECRET"), 0o644); err != nil {
		t.Fatalf("write hidden file: %v", err)
	}

	handler := staticWebHandler(webRoot)
	for _, path := range []string{"/.jwt-secret", "/.env", "/.hidden/leak.txt", "/.hidden"} {
		rr := httptest.NewRecorder()
		handler(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusNotFound {
			t.Fatalf("%s should return 404, got %d", path, rr.Code)
		}
		if strings.Contains(rr.Body.String(), "TOP-SECRET") {
			t.Fatalf("%s leaked file contents", path)
		}
	}

	if err := os.WriteFile(filepath.Join(webRoot, "page.html"), []byte("PAGE"), 0o644); err != nil {
		t.Fatalf("write page: %v", err)
	}
	rr := httptest.NewRecorder()
	handler(rr, httptest.NewRequest(http.MethodGet, "/page.html", nil))
	if rr.Code != http.StatusOK || rr.Body.String() != "PAGE" {
		t.Fatalf("normal file blocked: %d %q", rr.Code, rr.Body.String())
	}
}

func TestTopMuxRoutesPluginCatalogToAPI(t *testing.T) {
	webRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(webRoot, "index.html"), []byte("STATIC-INDEX"), 0o644); err != nil {
		t.Fatalf("write index: %v", err)
	}
	apiHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("API:" + r.URL.Path))
	})
	mux := newTopMux(apiHandler, webRoot)

	cases := []struct{ path, want string }{
		{"/api/plugins", "API:/api/plugins"},
		{"/api/plugins/", "API:/api/plugins/"},
		{"/api/plugins/official.vmh-1.0.0.vtlx", "API:/api/plugins/official.vmh-1.0.0.vtlx"},
		{"/plugins", "STATIC-INDEX"},
	}
	for _, tc := range cases {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if got := rr.Body.String(); got != tc.want {
			t.Fatalf("%s routed to wrong handler: got %q, want %q", tc.path, got, tc.want)
		}
	}
}
