package api

import (
	"context"
	"net/http"
	"strings"
)

type directIngressKey struct{}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	info := map[string]string{"status": "ok", "service": "vantaloom-hub"}
	if s.official.directBase != nil {
		base, pin := s.official.directBase()
		if root, ok := strings.CutSuffix(base, "/api/official/v1"); ok && pin != "" {
			info["directEndpoint"] = root
			info["directSPKI"] = pin
		}
	}
	writeJSON(w, http.StatusOK, info)
}

// MachineIngress shares the authenticated handlers, never the website or admin mux.
func (s *Server) MachineIngress() http.Handler {
	routes := http.NewServeMux()
	slots := make(chan struct{}, 4)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, name := range []string{"CF-Connecting-IP", "X-Forwarded-For", "X-Real-IP", "True-Client-IP", "Forwarded"} {
			r.Header.Del(name)
		}
		var limit int64 = 1 << 20
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/official/v1/"):
			limit = maxOfficialRequestBody
		case strings.HasPrefix(r.URL.Path, "/api/issues/"):
			limit = 16 << 20
		}
		if r.ContentLength > limit {
			http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
			return
		}
		if r.ContentLength > 1<<20 || r.ContentLength < 0 {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			default:
				http.Error(w, "busy", http.StatusTooManyRequests)
				return
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		s.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), directIngressKey{}, true)))
	})
	for _, pattern := range []string{
		"GET /api/health", "GET /api/ws/signal", "POST /api/connect",
		"GET /api/auth/me", "POST /api/auth/renew",
		"GET /api/machines", "GET /api/machines/peers", "POST /api/machines/token",
		"POST /api/machines/heartbeat", "POST /api/machines/public",
		"GET /api/machines/topology", "POST /api/machines/topology/edges",
		"PUT /api/machines/topology/edges", "DELETE /api/machines/topology/edges",
		"GET /api/official/catalog", "GET /api/official/subscription", "POST /api/official/session",
		"POST /api/official/v1/{action}", "POST /api/official/v1/chat/completions",
		"GET /api/billing/balance", "POST /api/search", "GET /api/issues", "POST /api/issues",
		"GET /api/issues/{id}/images/{imageId}", "POST /api/issues/{id}/images",
		"GET /api/issues/{id}/comments", "POST /api/issues/{id}/comments",
		"GET /api/issues/{id}/attachments/{attachmentId}", "POST /api/issues/{id}/attachments",
	} {
		routes.Handle(pattern, handler)
	}
	return routes
}
