package ops

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/vantaloom/hub/internal/api"
	"github.com/vantaloom/hub/internal/directtls"
	"github.com/vantaloom/hub/internal/edgebridge"
	"github.com/vantaloom/hub/internal/mailer"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/netstats"
	"github.com/vantaloom/hub/internal/npmmirror"
	"github.com/vantaloom/hub/internal/store"
	"github.com/vantaloom/hub/internal/updater"
)

const (
	opsTextPendingKey  = "ops_totp_pending"
	opsTextSealedKey   = "ops_totp_sealed"
	opsTextLastStepKey = "ops_totp_last_step"
	opsTextRecoveryKey = "ops_recovery_hashes"

	opsSessionCookieName = "vtl_ops_sid"
	opsSessionTTL        = 12 * time.Hour
	opsCSRFHeader        = "X-Vantaloom-Ops"
	opsControlHeader     = "X-Vantaloom-Control-Token"
)

// LogRing 在内存中保留最近 N 行运行日志，供本机运维面板即时查看，同时可读取磁盘轮转日志文件尾部。
type LogRing struct {
	mu    sync.Mutex
	lines []string
	max   int
	rem   string
}

func NewLogRing(maxLines int) *LogRing {
	if maxLines <= 0 {
		maxLines = 400
	}
	return &LogRing{max: maxLines, lines: make([]string, 0, maxLines)}
}

func (r *LogRing) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	chunk := r.rem + string(p)
	parts := strings.Split(chunk, "\n")
	r.rem = parts[len(parts)-1]
	for _, line := range parts[:len(parts)-1] {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		if len(r.lines) >= r.max {
			copy(r.lines, r.lines[1:])
			r.lines[len(r.lines)-1] = line
		} else {
			r.lines = append(r.lines, line)
		}
	}
	return len(p), nil
}

func (r *LogRing) Tail(limit int) []string {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit <= 0 || limit > len(r.lines) {
		limit = len(r.lines)
	}
	out := make([]string, limit)
	copy(out, r.lines[len(r.lines)-limit:])
	return out
}

type opsLoginLimiter struct {
	mu          sync.Mutex
	failures    int
	lockedUntil time.Time
	windowStart time.Time
}

func (l *opsLoginLimiter) check(now time.Time) (int, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Before(l.lockedUntil) {
		rem := int(l.lockedUntil.Sub(now).Seconds() + 0.999)
		if rem < 1 {
			rem = 1
		}
		return rem, false
	}
	return 0, true
}

func (l *opsLoginLimiter) recordFailure(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.windowStart) > 5*time.Minute {
		l.failures = 0
		l.windowStart = now
	}
	l.failures++
	if l.failures >= 5 {
		l.lockedUntil = now.Add(5 * time.Minute)
		l.failures = 0
	}
}

func (l *opsLoginLimiter) reset() {
	l.mu.Lock()
	l.failures = 0
	l.lockedUntil = time.Time{}
	l.mu.Unlock()
}

type ServerOptions struct {
	Store         *store.Store
	APIServer     *api.Server
	DirectTLS     *directtls.Server
	PublicMgr     *PublicListenerManager
	EdgeBridge    *edgebridge.Service
	NetStats      *netstats.Tracker
	NpmMirror     *npmmirror.Service
	RuntimeCtx    context.Context
	SMTPTester    func(mailer.Config) (mailer.Sender, error)
	Config        *RuntimeConfig
	ConfigPath    string
	DBPath        string
	DataDir       string
	LogFilePath   string
	LogRing       *LogRing
	WebRoot       string
	EmbeddedWeb   fs.FS
	MgmtPort      int
	Supervised    bool
	RestartCount  int
	ControlToken  string
	StartedAt     time.Time
	OnStopRequest func(restart bool)
	UpdaterOpts   updater.Options
}

type Server struct {
	opts      ServerOptions
	cfgMu     sync.RWMutex
	sessMu    sync.Mutex
	sessions  map[string]time.Time
	loginLim  opsLoginLimiter
	mux       *http.ServeMux
	updateMu  sync.Mutex
	updating  bool
}

func NewServer(opts ServerOptions) *Server {
	if opts.StartedAt.IsZero() {
		opts.StartedAt = time.Now().UTC()
	}
	if opts.Config == nil {
		d := DefaultRuntimeConfig()
		opts.Config = &d
	}
	s := &Server{
		opts:     opts,
		sessions: make(map[string]time.Time),
		mux:      http.NewServeMux(),
	}
	s.routes()
	return s
}

// ResetTwoFactor 供服务器本机命令行 `vantaloom-hub reset-2fa` 在丢失手机验证器时重置内部运维 2FA。
func ResetTwoFactor(st *store.Store) error {
	for _, k := range []string{opsTextSealedKey, opsTextPendingKey, opsTextLastStepKey, opsTextRecoveryKey} {
		if err := st.SetHubText("cli-local", k, ""); err != nil {
			return err
		}
	}
	st.AppendSecurityLog(models.SecurityLogEntry{
		Event:   "ops_2fa_reset_cli",
		Success: true,
		IP:      "127.0.0.1",
		Detail:  "Reset via local CLI command",
	})
	return nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.enforceLoopbackBoundary(w, r) {
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if strings.HasPrefix(r.URL.Path, "/api/") {
		w.Header().Set("Cache-Control", "no-store")
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) enforceLoopbackBoundary(w http.ResponseWriter, r *http.Request) bool {
	// 1. TCP 对端必须是本机回环地址（127.0.0.1 / ::1）
	hostStr, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		hostStr = strings.TrimSpace(r.RemoteAddr)
	}
	peerIP := net.ParseIP(strings.Trim(hostStr, "[]"))
	if peerIP == nil || !peerIP.IsLoopback() {
		writeOpsJSON(w, http.StatusForbidden, map[string]string{
			"error": "内部运维端仅允许本机回环地址 (127.0.0.1 / localhost) 访问",
			"code":  "loopback_only",
		})
		return false
	}

	// 2. Host 头必须是本机回环主机名，阻断 DNS Rebinding 攻击
	reqHost := strings.TrimSpace(r.Host)
	if h, _, splitErr := net.SplitHostPort(reqHost); splitErr == nil {
		reqHost = h
	}
	reqHost = strings.ToLower(strings.Trim(reqHost, "[]"))
	if !isLoopbackHostName(reqHost) {
		writeOpsJSON(w, http.StatusForbidden, map[string]string{
			"error": "拒绝非本机 Host 头请求（防 DNS 重绑定保护）",
			"code":  "invalid_host",
		})
		return false
	}

	// 3. 写操作强制校验 Origin 与自定义防跨站请求头
	if strings.HasPrefix(r.URL.Path, "/api/ops/") && r.Method != http.MethodGet && r.Method != http.MethodHead {
		if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
			u, uerr := url.Parse(origin)
			origHost := ""
			if uerr == nil {
				origHost = strings.ToLower(strings.Trim(u.Hostname(), "[]"))
			}
			if !isLoopbackHostName(origHost) {
				writeOpsJSON(w, http.StatusForbidden, map[string]string{
					"error": "拒绝跨源请求",
					"code":  "cross_origin_denied",
				})
				return false
			}
		}
		hasCSRF := r.Header.Get(opsCSRFHeader) == "1"
		hasCtrl := s.opts.ControlToken != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get(opsControlHeader)), []byte(s.opts.ControlToken)) == 1
		if !hasCSRF && !hasCtrl {
			writeOpsJSON(w, http.StatusForbidden, map[string]string{
				"error": "缺少本机运维防跨站校验头",
				"code":  "csrf_header_required",
			})
			return false
		}
	}
	return true
}

func isLoopbackHostName(h string) bool {
	return h == "127.0.0.1" || h == "localhost" || h == "::1"
}

func (s *Server) routes() {
	// 本机免会话探测（供 CLI 端口占用识别 & 前端首屏状态检查）
	s.mux.HandleFunc("GET /api/ops/identify", s.handleIdentify)
	s.mux.HandleFunc("POST /api/ops/control/stop", s.handleControlStop)
	s.mux.HandleFunc("GET /api/ops/auth/status", s.handleAuthStatus)
	s.mux.HandleFunc("POST /api/ops/auth/setup", s.handleAuthSetup)
	s.mux.HandleFunc("POST /api/ops/auth/verify-setup", s.handleAuthVerifySetup)
	s.mux.HandleFunc("POST /api/ops/auth/login", s.handleAuthLogin)
	s.mux.HandleFunc("POST /api/ops/auth/logout", s.handleAuthLogout)

	// 需要本机 2FA 会话的内部管理接口
	authed := http.NewServeMux()
	authed.HandleFunc("GET /api/ops/overview", s.handleOverview)
	authed.HandleFunc("GET /api/ops/traffic", s.handleTraffic)
	authed.HandleFunc("PUT /api/ops/listener", s.handleUpdateListener)
	authed.HandleFunc("PUT /api/ops/ingress", s.handleUpdateIngress)
	authed.HandleFunc("PUT /api/ops/edge-bridge", s.handleUpdateEdgeBridge)
	authed.HandleFunc("PUT /api/ops/settings", s.handleUpdateSettings)
	authed.HandleFunc("PUT /api/ops/search", s.handleUpdateSearch)
	authed.HandleFunc("POST /api/ops/search/test", s.handleTestSearch)
	authed.HandleFunc("PUT /api/ops/smtp", s.handleUpdateSMTP)
	authed.HandleFunc("POST /api/ops/smtp/test", s.handleTestSMTP)
	authed.HandleFunc("PUT /api/ops/npm-mirror", s.handleUpdateNpmMirror)
	authed.HandleFunc("POST /api/ops/npm-mirror/sync", s.handleTriggerNpmMirrorSync)
	authed.HandleFunc("DELETE /api/ops/npm-mirror/cache", s.handleClearNpmMirrorCache)
	authed.HandleFunc("GET /api/ops/logs", s.handleLogs)
	authed.HandleFunc("GET /api/ops/security-logs", s.handleSecurityLogs)
	authed.HandleFunc("POST /api/ops/security/revoke-all", s.handleRevokeAllTokens)

	// 应急账号接管与救援（管理员被盗号时本机最高权限处置）
	authed.HandleFunc("GET /api/ops/users", s.handleListUsers)
	authed.HandleFunc("PUT /api/ops/users/{id}/admin", s.handleSetUserAdmin)
	authed.HandleFunc("PUT /api/ops/users/{id}/disabled", s.handleSetUserDisabled)
	authed.HandleFunc("POST /api/ops/users/{id}/password", s.handleResetUserPassword)
	authed.HandleFunc("POST /api/ops/users/{id}/2fa-reset", s.handleResetUser2FA)
	authed.HandleFunc("POST /api/ops/users/{id}/revoke-sessions", s.handleRevokeUserSessions)
	authed.HandleFunc("DELETE /api/ops/users/{id}", s.handleDeleteUser)

	// GitHub Release 在线检查与一键自更新（含国内镜像回退）
	authed.HandleFunc("GET /api/ops/update/check", s.handleUpdateCheck)
	authed.HandleFunc("POST /api/ops/update/apply", s.handleUpdateApply)

	s.mux.Handle("/api/ops/", s.requireOpsSession(authed))
	s.mux.HandleFunc("/", s.serveOpsFrontend())
}

func (s *Server) isInitialized() bool {
	val, ok, err := s.opts.Store.GetHubText(opsTextSealedKey)
	return err == nil && ok && strings.TrimSpace(val) != ""
}

func (s *Server) recoveryRemaining() int {
	raw, ok, err := s.opts.Store.GetHubText(opsTextRecoveryKey)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return 0
	}
	var list []string
	if json.Unmarshal([]byte(raw), &list) != nil {
		return 0
	}
	return len(list)
}

func (s *Server) issueSession(w http.ResponseWriter) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(buf)
	now := time.Now()
	s.sessMu.Lock()
	for k, exp := range s.sessions {
		if now.After(exp) {
			delete(s.sessions, k)
		}
	}
	s.sessions[tok] = now.Add(opsSessionTTL)
	s.sessMu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     opsSessionCookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(opsSessionTTL.Seconds()),
	})
	return tok, nil
}

func (s *Server) extractSessionToken(r *http.Request) string {
	if authz := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(authz, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(authz, "Bearer "))
	}
	if c, err := r.Cookie(opsSessionCookieName); err == nil {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

func (s *Server) isSessionValid(r *http.Request) bool {
	tok := s.extractSessionToken(r)
	if len(tok) != 64 {
		return false
	}
	now := time.Now()
	s.sessMu.Lock()
	defer s.sessMu.Unlock()
	exp, ok := s.sessions[tok]
	if !ok {
		return false
	}
	if now.After(exp) {
		delete(s.sessions, tok)
		return false
	}
	return true
}

func (s *Server) requireOpsSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.isInitialized() {
			writeOpsJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "本机运维台尚未完成首次 2FA 初始化",
				"code":  "ops_not_initialized",
			})
			return
		}
		if !s.isSessionValid(r) {
			writeOpsJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "请先通过 2FA 动态码认证",
				"code":  "ops_unauthorized",
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// GET /api/ops/identify
func (s *Server) handleIdentify(w http.ResponseWriter, r *http.Request) {
	var snap ListenerSnapshot
	if s.opts.PublicMgr != nil {
		snap = s.opts.PublicMgr.Snapshot()
	}
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"service":       "vantaloom-hub-ops",
		"version":       updater.NormalizeVersion(updater.Version),
		"pid":           os.Getpid(),
		"mgmtPort":      s.opts.MgmtPort,
		"initialized":   s.isInitialized(),
		"publicHost":    snap.Host,
		"publicPort":    snap.Port,
		"publicAddr":    snap.BoundAddr,
		"publicRunning": snap.Running,
		"startedAt":     s.opts.StartedAt.Format(time.RFC3339),
	})
}

// POST /api/ops/control/stop — 供本机 CLI `stop` / `restart` 安全关停常驻实例。
func (s *Server) handleControlStop(w http.ResponseWriter, r *http.Request) {
	ctrlHeader := r.Header.Get(opsControlHeader)
	validCtrl := s.opts.ControlToken != "" && subtle.ConstantTimeCompare([]byte(ctrlHeader), []byte(s.opts.ControlToken)) == 1
	if !validCtrl && !s.isSessionValid(r) {
		writeOpsJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized control request"})
		return
	}
	var req struct {
		Restart bool `json:"restart"`
	}
	_ = decodeOpsJSON(r, &req)
	writeOpsJSON(w, http.StatusOK, map[string]any{"status": "stopping", "restart": req.Restart})
	if s.opts.OnStopRequest != nil {
		go func(restart bool) {
			time.Sleep(120 * time.Millisecond)
			s.opts.OnStopRequest(restart)
		}(req.Restart)
	}
}

// GET /api/ops/auth/status
