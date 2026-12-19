package api

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/signaling"
	"github.com/vantaloom/hub/internal/store"
)

func init() {
	auth.InitJWTSecret("api-unit-test-secret")
}

func newAPITestServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	tmp := t.TempDir()
	st, err := store.New(filepath.Join(tmp, "hub.db"))
	if err != nil {
		t.Fatalf("open test store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	sig := signaling.NewServer()
	s := NewServer(st, sig, nil, tmp, tmp, "", "")
	return s, st
}

func bearer(t *testing.T, userID string) string {
	t.Helper()
	tok, err := auth.GenerateToken(userID)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	return "Bearer " + tok
}

func apiCall(t *testing.T, s *Server, method, path, authHeader, body string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func wsURL(httpBase, path string) string {
	return "ws" + strings.TrimPrefix(httpBase, "http") + path
}

func waitFor(t *testing.T, label string, pred func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if pred() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", label)
}
