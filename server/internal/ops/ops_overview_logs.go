package ops

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/npmmirror"
	"github.com/vantaloom/hub/internal/updater"
)

// GET /api/ops/overview
func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	var snap ListenerSnapshot
	if s.opts.PublicMgr != nil {
		snap = s.opts.PublicMgr.Snapshot()
	}
	s.cfgMu.RLock()
	cfgCopy := *s.opts.Config
	s.cfgMu.RUnlock()

	var verifyEmail, regOpen, mailerReady bool
	var onlineMachines, relayControls int
	if s.opts.APIServer != nil {
		verifyEmail, regOpen, mailerReady = s.opts.APIServer.GetRuntimeAuthPolicy()
		onlineMachines, relayControls = s.opts.APIServer.RuntimeOverviewCounts()
	} else {
		verifyEmail = cfgCopy.VerifyEmail
		regOpen = cfgCopy.RegistrationOpen
	}

	users, _ := s.opts.Store.ListAllUsers()
	adminCount := 0
	disabledCount := 0
	for _, u := range users {
		if u.IsAdmin {
			adminCount++
		}
		if u.Disabled {
			disabledCount++
		}
	}
	stats, _ := s.opts.Store.GetAdminStats()
	dbBytes, walBytes := s.opts.Store.DatabaseFileSizes(s.opts.DBPath)
	failed24h, _ := s.opts.Store.CountFailedSecurityEventsSince(time.Now().UTC().Add(-24 * time.Hour))
	_, globalVer, _ := s.opts.Store.CurrentTokenVersions("")

	writeOpsJSON(w, http.StatusOK, map[string]any{
		"version":     updater.NormalizeVersion(updater.Version),
		"pid":         os.Getpid(),
		"mgmtPort":    s.opts.MgmtPort,
		"startedAt":   s.opts.StartedAt.Format(time.RFC3339),
		"uptimeSec":   int64(time.Since(s.opts.StartedAt).Seconds()),
		"supervised":  s.opts.Supervised,
		"restarts":    s.opts.RestartCount,
		"goroutines":  runtime.NumGoroutine(),
		"memAllocBytes": mem.Alloc,
		"memSysBytes":   mem.Sys,
		"dataDir":       s.opts.DataDir,
		"dbPath":        s.opts.DBPath,
		"dbSizeBytes":   dbBytes,
		"walSizeBytes":  walBytes,
		"logFilePath":   s.opts.LogFilePath,
		"listener": map[string]any{
			"publicHost":      snap.Host,
			"publicPort":      snap.Port,
			"publicAddr":      snap.BoundAddr,
			"publicRunning":   snap.Running,
			"publicLastError": snap.LastError,
			"interfaces":      ListBindableInterfaces(),
		},
		"settings": map[string]any{
			"publicUrl":        cfgCopy.PublicURL,
			"verifyEmail":      verifyEmail,
			"registrationOpen": regOpen,
			"mailerConfigured": mailerReady,
			"mirrorUrl":        cfgCopy.MirrorURL,
		},
		"ingress":    s.buildIngressOverviewPayload(cfgCopy),
		"edgeBridge": s.buildEdgeBridgeOverviewPayload(cfgCopy),
		"search":     s.buildSearchOverviewPayload(cfgCopy),
		"traffic":    s.buildTrafficOverviewPayload(cfgCopy),
		"smtp":       s.buildSMTPOverviewPayload(cfgCopy.SMTP),
		"npmMirror": func() any {
			if s.opts.NpmMirror != nil {
				return s.opts.NpmMirror.Snapshot()
			}
			return npmmirror.StatusSnapshot{
				Enabled:         cfgCopy.NpmMirror.Enabled,
				IntervalMinutes: cfgCopy.NpmMirror.IntervalMinutes,
				UpstreamSource:  cfgCopy.NpmMirror.UpstreamSource,
				Platforms:       cfgCopy.NpmMirror.Platforms,
				RetainVersions:  cfgCopy.NpmMirror.RetainVersions,
				Packages:        []npmmirror.CachedVersion{},
			}
		}(),
		"counts": map[string]any{
			"totalUsers":     len(users),
			"adminUsers":     adminCount,
			"disabledUsers":  disabledCount,
			"totalMachines":  stats.TotalMachines,
			"onlineMachines": onlineMachines,
			"relayControls":  relayControls,
		},
		"security": map[string]any{
			"failedEvents24h":     failed24h,
			"globalTokenVersion":  globalVer,
			"recoveryCodesRemain": s.recoveryRemaining(),
		},
	})
}

// PUT /api/ops/listener {publicHost, publicPort}
func (s *Server) handleUpdateListener(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PublicHost string `json:"publicHost"`
		PublicPort int    `json:"publicPort"`
	}
	if err := decodeOpsJSON(r, &req); err != nil {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体无效"})
		return
	}
	if s.opts.PublicMgr == nil {
		writeOpsJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "对外监听器未挂载"})
		return
	}
	snap, err := s.opts.PublicMgr.Rebind(req.PublicHost, req.PublicPort, s.opts.MgmtPort)
	if err != nil {
		writeOpsJSON(w, http.StatusBadRequest, map[string]any{
			"error":    err.Error(),
			"listener": snap,
		})
		return
	}

	s.cfgMu.Lock()
	s.opts.Config.PublicHost = snap.Host
	s.opts.Config.PublicPort = snap.Port
	cfgCopy := *s.opts.Config
	s.cfgMu.Unlock()
	_ = SaveConfig(s.opts.ConfigPath, &cfgCopy)

	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		Event:     "ops_listener_rebound",
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    fmt.Sprintf("对外监听热切换为 %s", snap.BoundAddr),
	})
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"listener": snap,
	})
}

// PUT /api/ops/settings
func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PublicURL        *string `json:"publicUrl"`
		VerifyEmail      *bool   `json:"verifyEmail"`
		RegistrationOpen *bool   `json:"registrationOpen"`
		MirrorURL        *string `json:"mirrorUrl"`
	}
	if err := decodeOpsJSON(r, &req); err != nil {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体无效"})
		return
	}

	s.cfgMu.Lock()
	if req.PublicURL != nil {
		s.opts.Config.PublicURL = strings.TrimRight(strings.TrimSpace(*req.PublicURL), "/")
	}
	if req.VerifyEmail != nil {
		s.opts.Config.VerifyEmail = *req.VerifyEmail
	}
	if req.RegistrationOpen != nil {
		s.opts.Config.RegistrationOpen = *req.RegistrationOpen
	}
	if req.MirrorURL != nil {
		s.opts.Config.MirrorURL = strings.TrimSpace(*req.MirrorURL)
	}
	cfgCopy := *s.opts.Config
	s.cfgMu.Unlock()

	if s.opts.APIServer != nil {
		s.opts.APIServer.SetRuntimeAuthPolicy(cfgCopy.VerifyEmail, cfgCopy.RegistrationOpen)
		if req.PublicURL != nil {
			_ = ApplyIngressToRuntime(s.opts.RuntimeCtx, s.opts.DirectTLS, s.opts.APIServer, &cfgCopy)
		}
	}
	_ = SaveConfig(s.opts.ConfigPath, &cfgCopy)

	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		Event:     "ops_settings_updated",
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    fmt.Sprintf("verifyEmail=%t registrationOpen=%t", cfgCopy.VerifyEmail, cfgCopy.RegistrationOpen),
	})
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"settings": map[string]any{
			"publicUrl":        cfgCopy.PublicURL,
			"verifyEmail":      cfgCopy.VerifyEmail,
			"registrationOpen": cfgCopy.RegistrationOpen,
			"mirrorUrl":        cfgCopy.MirrorURL,
		},
	})
}

// GET /api/ops/logs?lines=200
func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	if lines <= 0 || lines > 500 {
		lines = 200
	}
	var out []string
	if s.opts.LogFilePath != "" {
		out = tailFileLines(s.opts.LogFilePath, lines)
	}
	if len(out) == 0 && s.opts.LogRing != nil {
		out = s.opts.LogRing.Tail(lines)
	}
	if out == nil {
		out = []string{}
	}
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"lines":       out,
		"logFilePath": s.opts.LogFilePath,
	})
}

func tailFileLines(path string, maxLines int) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() == 0 {
		return nil
	}
	const maxRead = 256 << 10
	offset := int64(0)
	if st.Size() > maxRead {
		offset = st.Size() - maxRead
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxRead))
	if err != nil {
		return nil
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	parts := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if offset > 0 && len(parts) > 1 {
		parts = parts[1:] // 丢掉可能截断的首行
	}
	if len(parts) > maxLines {
		parts = parts[len(parts)-maxLines:]
	}
	return parts
}

// GET /api/ops/security-logs?onlyFailed=true&category=all|anomaly|auth
func (s *Server) handleSecurityLogs(w http.ResponseWriter, r *http.Request) {
	onlyFailed := r.URL.Query().Get("onlyFailed") == "true"
	category := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("category")))
	entries, err := s.opts.Store.ListRecentSecurityLogs(160, onlyFailed)
	if err != nil {
		writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取安全日志失败"})
		return
	}
	if category == "anomaly" || category == "auth" {
		filtered := make([]models.SecurityLogEntry, 0, len(entries))
		for _, item := range entries {
			isNet := strings.HasPrefix(item.Event, "net_")
			if category == "anomaly" && (isNet || !item.Success) {
				filtered = append(filtered, item)
			} else if category == "auth" && !isNet {
				filtered = append(filtered, item)
			}
		}
		entries = filtered
	}
	if len(entries) > 100 {
		entries = entries[:100]
	}
	writeOpsJSON(w, http.StatusOK, map[string]any{"events": entries})
}

// POST /api/ops/security/revoke-all
func (s *Server) handleRevokeAllTokens(w http.ResponseWriter, r *http.Request) {
	ver, err := s.opts.Store.RevokeAllTokens()
	if err != nil {
		writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "吊销全站令牌失败"})
		return
	}
	if s.opts.APIServer != nil {
		s.opts.APIServer.EvictAllRuntime()
	}
	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		Event:     "ops_global_revoke",
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    fmt.Sprintf("全站 JWT 会话与长连接已应急强制下线 (global_version=%d)", ver),
	})
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"status":             "revoked_all",
		"globalTokenVersion": ver,
	})
}

// ── 应急账号接管与救援 ──

type opsUserItem struct {
	models.User
	MachineCount int `json:"machineCount"`
}
