package api

import (
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/auth"
)

// ── 1. Paginated Usage Request Logs (GET /api/billing/logs & /api/admin/users/{id}/usage-logs) ──

func (s *Server) serveUsageLogsForUser(w http.ResponseWriter, r *http.Request, userID string) {
	q := r.URL.Query()
	rng := q.Get("range")
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("pageSize"))
	modelFilter := q.Get("model")
	statusFilter := q.Get("status")
	search := q.Get("q")
	tzOffsetMin, _ := strconv.Atoi(q.Get("tzOffset"))

	res, err := s.store.QueryUsageLogPage(userID, rng, page, pageSize, modelFilter, statusFilter, search, tzOffsetMin)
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

// ── 2. Admin Channel SLA & Security Analytics ──

// GET /api/admin/channels/sla
func (s *Server) handleAdminChannelSLA(w http.ResponseWriter, r *http.Request) {
	channels, err := s.store.QueryChannelSLA()
	if err != nil {
		log.Printf("[admin-sla] query error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	needRefresh := false
	for i := range channels {
		if channels[i].Status == "outage" && channels[i].Samples7d == 0 && channels[i].SampleWindow == "none" {
			continue
		}
		if s.channelPinger != nil {
			channels[i].EndpointPingMs = s.channelPinger.get(channels[i].ID)
			if !s.channelPinger.isFresh(channels[i].ID) {
				needRefresh = true
			}
		}
	}
	if needRefresh {
		s.TriggerChannelPingAsync()
	}
	writeJSON(w, http.StatusOK, map[string]any{"channels": channels})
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
