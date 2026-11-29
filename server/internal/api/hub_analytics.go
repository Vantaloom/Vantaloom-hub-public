package api

import (
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/store"
)

// ── 1. Live Relay Traffic Metering & 60s Reactivation Cooldown ──

const userReactivateCooldown = 60 * time.Second

type reactivateCooldownStore struct {
	mu   sync.Mutex
	last map[string]time.Time
}

func newReactivateCooldownStore() *reactivateCooldownStore {
	return &reactivateCooldownStore{last: make(map[string]time.Time)}
}

func (c *reactivateCooldownStore) tryAcquire(userID string, now time.Time) (allowed bool, retrySec int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.last) > 4096 {
		for k, at := range c.last {
			if now.Sub(at) > 5*time.Minute {
				delete(c.last, k)
			}
		}
	}
	if prev, ok := c.last[userID]; ok {
		elapsed := now.Sub(prev)
		if elapsed < userReactivateCooldown {
			rem := int((userReactivateCooldown - elapsed).Seconds() + 0.999)
			if rem < 1 {
				rem = 1
			}
			return false, rem
		}
	}
	c.last[userID] = now
	return true, 0
}

type userRelayLive struct {
	windowStart time.Time
	windowBytes int64
	currentBps  int64
	peakBps     int64
	unflushed   int64
	lastFlush   time.Time
	series      [12]int64
	seriesIdx   int
}

type relayTrafficTracker struct {
	mu    sync.Mutex
	store *store.Store
	users map[string]*userRelayLive
}

func newRelayTrafficTracker(st *store.Store) *relayTrafficTracker {
	return &relayTrafficTracker{
		store: st,
		users: make(map[string]*userRelayLive),
	}
}

func (t *relayTrafficTracker) addBytes(userID string, n int64) {
	if n <= 0 || userID == "" {
		return
	}
	now := time.Now()
	var flushDelta, flushPeak int64
	shouldFlush := false

	t.mu.Lock()
	u := t.users[userID]
	if u == nil {
		u = &userRelayLive{windowStart: now, lastFlush: now}
		t.users[userID] = u
	}
	elapsed := now.Sub(u.windowStart)
	if elapsed >= 5*time.Second {
		bps := int64(float64(u.windowBytes) / elapsed.Seconds())
		u.currentBps = bps
		if bps > u.peakBps {
			u.peakBps = bps
		}
		u.series[u.seriesIdx%12] = bps
		u.seriesIdx++
		u.windowStart = now
		u.windowBytes = n
	} else {
		u.windowBytes += n
		secs := elapsed.Seconds()
		if secs < 1 {
			secs = 1
		}
		bps := int64(float64(u.windowBytes) / secs)
		u.currentBps = bps
		if bps > u.peakBps {
			u.peakBps = bps
		}
	}
	u.unflushed += n
	if u.unflushed >= 256*1024 || now.Sub(u.lastFlush) >= 10*time.Second {
		flushDelta = u.unflushed
		flushPeak = u.peakBps
		u.unflushed = 0
		u.lastFlush = now
		shouldFlush = true
	}
	t.mu.Unlock()

	if shouldFlush && t.store != nil {
		t.store.FlushRelayTraffic(userID, flushDelta, flushPeak)
		t.store.RecordRelayEvent(userID, "", "bytes", flushDelta, true, "")
	}
}

func (t *relayTrafficTracker) snapshot(userID string) (currentBps, peakBps, unflushed int64, realtimeSeries []int) {
	now := time.Now()
	realtimeSeries = make([]int, 12)
	t.mu.Lock()
	u := t.users[userID]
	if u != nil {
		if now.Sub(u.windowStart) > 10*time.Second {
			u.currentBps = 0
		}
		currentBps = u.currentBps
		peakBps = u.peakBps
		unflushed = u.unflushed
		maxVal := int64(1)
		var ordered [12]int64
		for i := 0; i < 12; i++ {
			v := u.series[(u.seriesIdx+i)%12]
			ordered[i] = v
			if v > maxVal {
				maxVal = v
			}
		}
		for i := 0; i < 12; i++ {
			if ordered[i] > 0 {
				realtimeSeries[i] = int((ordered[i] * 100) / maxVal)
			}
		}
	}
	t.mu.Unlock()
	return currentBps, peakBps, unflushed, realtimeSeries
}

// GET /api/relay/traffic
func (s *Server) handleRelayTraffic(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	now := time.Now().UTC()

	curBps, livePeak, unflushed, rtSeries := s.relayTraffic.snapshot(userID)
	dbUsed, dbPeak, _ := s.store.GetRelayMonthlyTraffic(userID, now)
	usedBytes := dbUsed + unflushed
	peakBps := dbPeak
	if livePeak > peakBps {
		peakBps = livePeak
	}

	activeRelayMachines := 0
	if s.relay != nil {
		if machines, err := s.store.ListMachinesByUser(userID); err == nil {
			for _, m := range machines {
				if s.relay.HasControl(m.ID) {
					activeRelayMachines++
				}
			}
		}
	}

	// Days until next month reset
	firstOfNext := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	resetsInDays := int(firstOfNext.Sub(now).Hours()/24) + 1
	if resetsInDays < 1 {
		resetsInDays = 1
	}

	monthSeries := make([]int, 12)
	if usedBytes > 0 {
		pct := int((usedBytes * 100) / store.DefaultMonthlyRelayQuotaBytes)
		if pct < 4 {
			pct = 4
		}
		if pct > 100 {
			pct = 100
		}
		for i := 0; i < 12; i++ {
			monthSeries[i] = (pct * (i + 1)) / 12
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"currentBytesPerSec":  curBps,
		"peakBytesPerSec":     peakBps,
		"activeRelayMachines": activeRelayMachines,
		"monthlyUsedBytes":    usedBytes,
		"monthlyQuotaBytes":   store.DefaultMonthlyRelayQuotaBytes,
		"resetsInDays":        resetsInDays,
		"realtimeSeries":      rtSeries,
		"monthlySeries":       monthSeries,
	})
}

// POST /api/machines/reactivate — 用户从仪表盘主动触发名下所有在线机器重连 Hub 中继（60 秒冷却）。
func (s *Server) handleUserReactivateConnections(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	now := time.Now().UTC()

	allowed, retrySec := s.reactivateCd.tryAcquire(userID, now)
	if !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(retrySec))
		writeJSON(w, http.StatusTooManyRequests, authError{
			Error:      "激活操作冷却中，请稍后再试",
			Code:       "rate_limited",
			RetryAfter: retrySec,
		})
		return
	}

	machines, err := s.store.ListMachinesByUser(userID)
	if err != nil {
		log.Printf("[reactivate] list machines error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	online := s.onlineSet()
	triggered := 0
	for _, m := range machines {
		if !online[m.ID] || m.Role == "controller" {
			continue
		}
		s.relayWatch.forget(m.ID)
		s.reactivateRelay(userID, m.ID, "用户仪表盘主动激活")
		triggered++
	}
	if triggered == 0 && s.signaling != nil {
		s.signaling.BroadcastToUser("connection-prefs-changed", userID)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"triggeredCount":  triggered,
		"cooldownSeconds": int(userReactivateCooldown.Seconds()),
		"triggeredAt":     now.Format(time.RFC3339),
	})
}

// ── 2. Paginated Usage Request Logs (GET /api/billing/logs & /api/admin/users/{id}/usage-logs) ──

func (s *Server) serveUsageLogsForUser(w http.ResponseWriter, r *http.Request, userID string) {
	q := r.URL.Query()
	rng := q.Get("range")
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("pageSize"))
	modelFilter := q.Get("model")
	statusFilter := q.Get("status")
	search := q.Get("q")

	res, err := s.store.QueryUsageLogPage(userID, rng, page, pageSize, modelFilter, statusFilter, search)
	if err != nil {
		log.Printf("[billing-logs] query error user=%s: %v", userID, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleBillingLogs(w http.ResponseWriter, r *http.Request) {
	s.serveUsageLogsForUser(w, r, auth.UserIDFromContext(r.Context()))
}

func (s *Server) handleAdminUserUsageLogs(w http.ResponseWriter, r *http.Request) {
	s.serveUsageLogsForUser(w, r, r.PathValue("id"))
}

// ── 3. Admin Channel SLA & Drilled User Relay/Cloud + Security Analytics ──

// GET /api/admin/channels/sla
func (s *Server) handleAdminChannelSLA(w http.ResponseWriter, r *http.Request) {
	channels, err := s.store.QueryChannelSLA()
	if err != nil {
		log.Printf("[admin-sla] query error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"channels": channels})
}

// GET /api/admin/users/{id}/relay-cloud-analytics
func (s *Server) handleAdminUserRelayCloudAnalytics(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	curBps, _, _, _ := s.relayTraffic.snapshot(targetID)
	data, err := s.store.QueryUserRelayCloudAnalytics(targetID, curBps)
	if err != nil {
		log.Printf("[admin-relay-analytics] query error user=%s: %v", targetID, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, data)
}

type adminUserSecurityEventDTO struct {
	ID         string `json:"id"`
	At         string `json:"at"`
	Success    bool   `json:"success"`
	IP         string `json:"ip"`
	Geo        string `json:"geo"`
	Method     string `json:"method"`
	Client     string `json:"client"`
	FailReason string `json:"failReason,omitempty"`
}

func formatSecurityClient(ua string) string {
	u := strings.ToLower(ua)
	switch {
	case strings.Contains(u, "vantaloom"):
		return ua
	case strings.Contains(u, "edg/"):
		return "Edge Web"
	case strings.Contains(u, "chrome/"):
		return "Chrome Web"
	case strings.Contains(u, "firefox/"):
		return "Firefox Web"
	case strings.Contains(u, "safari/"):
		return "Safari Web"
	case ua == "":
		return "Hub Client"
	default:
		if len(ua) > 36 {
			return ua[:36]
		}
		return ua
	}
}

func mapSecurityMethod(event string) string {
	switch event {
	case "2fa_failed", "2fa_enabled", "2fa_disabled":
		return "totp"
	case "device_connect":
		return "device-token"
	default:
		return "password"
	}
}

// GET /api/admin/users/{id}/security-logs
func (s *Server) buildUserSecurityLogsPayload(userID, email string) (map[string]any, error) {
	raw, err := s.store.ListUserSecurityLogs(userID, email, 80)
	if err != nil {
		return nil, err
	}
	since7d := time.Now().UTC().Add(-7 * 24 * time.Hour)
	events := make([]adminUserSecurityEventDTO, 0, len(raw))
	var lastSuccess *adminUserSecurityEventDTO
	failed7d := 0
	ips7d := map[string]struct{}{}

	for _, entry := range raw {
		dto := adminUserSecurityEventDTO{
			ID:      entry.ID,
			At:      entry.CreatedAt.UTC().Format(time.RFC3339),
			Success: entry.Success,
			IP:      entry.IP,
			Geo:     "—",
			Method:  mapSecurityMethod(entry.Event),
			Client:  formatSecurityClient(entry.UserAgent),
		}
		if !entry.Success {
			dto.FailReason = entry.Detail
			if dto.FailReason == "" {
				dto.FailReason = entry.Event
			}
		}
		if entry.Success && entry.Event == "login_ok" && lastSuccess == nil {
			cp := dto
			lastSuccess = &cp
		}
		if !entry.CreatedAt.Before(since7d) {
			if !entry.Success {
				failed7d++
			}
			if entry.IP != "" {
				ips7d[entry.IP] = struct{}{}
			}
		}
		events = append(events, dto)
	}

	return map[string]any{
		"lastSuccessLogin": lastSuccess,
		"failedCount7d":    failed7d,
		"uniqueIps7d":      len(ips7d),
		"events":           events,
	}, nil
}
