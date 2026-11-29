package api

import (
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/store"
)

// Telemetry ingest limits.
const (
	maxTelemetryBodyBytes  = 16 << 10 // 16 KB hard cap on the request body
	telemetryDefaultLimit  = 100
	telemetryMaxLimit      = 500
	telemetryRatePerMinute = 30 // best-effort, per device-or-IP
	telemetryRateBurst     = 10
)

// telemetryLimiter is a tiny in-memory token-bucket rate limiter keyed by
// device id (falling back to coarse IP). It is best-effort only: state is
// process-local and pruned lazily, so a restart resets all buckets. This guards
// the unauthenticated ingest endpoint from a single noisy client without any
// external dependency.
type telemetryLimiter struct {
	mu      sync.Mutex
	buckets map[string]*tokenBucket
}

type tokenBucket struct {
	tokens   float64
	last     time.Time
	lastSeen time.Time
}

func newTelemetryLimiter() *telemetryLimiter {
	return &telemetryLimiter{buckets: make(map[string]*tokenBucket)}
}

// allow consumes one token for key, refilling at telemetryRatePerMinute. It
// returns false when the bucket is empty.
func (l *telemetryLimiter) allow(key string) bool {
	now := time.Now()
	refillPerSec := float64(telemetryRatePerMinute) / 60.0

	l.mu.Lock()
	defer l.mu.Unlock()

	// Opportunistically prune stale buckets so the map can't grow unbounded.
	if len(l.buckets) > 4096 {
		for k, b := range l.buckets {
			if now.Sub(b.lastSeen) > 10*time.Minute {
				delete(l.buckets, k)
			}
		}
	}

	b := l.buckets[key]
	if b == nil {
		b = &tokenBucket{tokens: telemetryRateBurst, last: now}
		l.buckets[key] = b
	}
	// Refill.
	b.tokens += now.Sub(b.last).Seconds() * refillPerSec
	if b.tokens > telemetryRateBurst {
		b.tokens = telemetryRateBurst
	}
	b.last = now
	b.lastSeen = now

	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// handleIngestTelemetry accepts an opt-in network-diagnostic report. NO login is
// required (a local app may report pre-auth). The body is hard-capped, fields
// are capped in the store, and a best-effort per-device/IP rate limit applies.
// ReceivedAt and a coarse client IP are stamped server-side. Returns 204 on
// success; 400 on oversized/malformed; 429 when rate-limited.
//
// POST /api/telemetry
func (s *Server) handleIngestTelemetry(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxTelemetryBodyBytes+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "读取请求体失败"})
		return
	}
	if len(body) > maxTelemetryBodyBytes {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体过大（上限 16KB）"})
		return
	}

	var report models.TelemetryReport
	dec := json.NewDecoder(strings.NewReader(string(body)))
	if err := dec.Decode(&report); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体格式错误"})
		return
	}

	coarseIP := coarseClientIP(r)

	// Rate-limit per device id, falling back to coarse IP when none supplied.
	rateKey := report.DeviceID
	if rateKey == "" {
		rateKey = "ip:" + coarseIP
	}
	if !s.telemetry.allow(rateKey) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "上报过于频繁，请稍后再试"})
		return
	}

	// Server-stamped, never client-trusted.
	report.ID = ""
	report.ReceivedAt = time.Now().UTC()
	report.ClientIPCoarse = coarseIP

	if _, err := s.store.InsertTelemetry(report); err != nil {
		log.Printf("insert telemetry error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// telemetryAuthorized gates the read endpoints: it accepts EITHER the admin JWT
// (first-user=admin) OR a SERVICE token whose bearer value is the Hub JWT secret
// itself. Returns true when the caller may read telemetry.
func (s *Server) telemetryAuthorized(r *http.Request) bool {
	authHeader := r.Header.Get("Authorization")
	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return false
	}
	bearer := strings.TrimSpace(parts[1])

	// Service token = the Hub JWT secret itself (constant-time compare).
	if auth.ServiceTokenValid(bearer) {
		return true
	}
	// Otherwise require a valid admin JWT.
	claims, err := auth.ValidateToken(bearer)
	if err != nil || claims.MachineID != "" { // 机器令牌永远不是管理员凭据
		return false
	}
	admin, err := s.store.IsUserAdmin(claims.UserID)
	return err == nil && admin
}

// handleListTelemetry returns reports newest-first for an operator/Claude.
// Protected by telemetryAuthorized (admin JWT or the service token).
//
// GET /api/telemetry?deviceId=&since=<RFC3339>&limit=<n>
func (s *Server) handleListTelemetry(w http.ResponseWriter, r *http.Request) {
	if !s.telemetryAuthorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "需要管理员或服务令牌"})
		return
	}

	q := r.URL.Query()
	filter := store.TelemetryListFilter{
		DeviceID: q.Get("deviceId"),
		Limit:    telemetryDefaultLimit,
	}
	if v := q.Get("since"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "since 必须为 RFC3339 时间格式"})
			return
		}
		filter.Since = t.UTC()
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "limit 必须为正整数"})
			return
		}
		filter.Limit = n
	}
	if filter.Limit > telemetryMaxLimit {
		filter.Limit = telemetryMaxLimit
	}

	reports, err := s.store.ListTelemetry(filter)
	if err != nil {
		log.Printf("list telemetry error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if reports == nil {
		reports = []models.TelemetryReport{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"reports": reports, "count": len(reports)})
}

// handleGetTelemetry returns one full report by id.
//
// GET /api/telemetry/{id}
func (s *Server) handleGetTelemetry(w http.ResponseWriter, r *http.Request) {
	if !s.telemetryAuthorized(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "需要管理员或服务令牌"})
		return
	}
	id := r.PathValue("id")
	report, err := s.store.GetTelemetry(id)
	if err != nil {
		if err == store.ErrTelemetryNotFound {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "report not found"})
			return
		}
		log.Printf("get telemetry error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"report": report})
}

// coarseClientIP returns a privacy-preserving client IP: the /24 network for
// IPv4 (last octet zeroed) or "" when no usable address can be determined. The
// X-Forwarded-For / X-Real-IP headers are honored (the Hub sits behind a
// Cloudflare Tunnel). IPv6 is omitted entirely for privacy.
func coarseClientIP(r *http.Request) string {
	raw := ""
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		// First hop is the original client.
		raw = strings.TrimSpace(strings.SplitN(xff, ",", 2)[0])
	} else if xr := r.Header.Get("X-Real-IP"); xr != "" {
		raw = strings.TrimSpace(xr)
	} else {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		raw = host
	}

	ip := net.ParseIP(raw)
	if ip == nil {
		return ""
	}
	v4 := ip.To4()
	if v4 == nil {
		// IPv6: omit for privacy.
		return ""
	}
	v4[3] = 0
	return v4.String() + "/24"
}
