package ops

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"
	"github.com/vantaloom/hub/internal/api"
	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/edgebridge"
	"github.com/vantaloom/hub/internal/mailer"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/netstats"
	"github.com/vantaloom/hub/internal/npmmirror"
	"github.com/vantaloom/hub/internal/relay"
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
	RelayServer   *relay.Server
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
func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	initDone := s.isInitialized()
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"initialized":       initDone,
		"authenticated":     initDone && s.isSessionValid(r),
		"recoveryRemaining": s.recoveryRemaining(),
		"version":           updater.NormalizeVersion(updater.Version),
	})
}

// POST /api/ops/auth/setup — 仅首次未初始化时生成二维码与密钥。
func (s *Server) handleAuthSetup(w http.ResponseWriter, r *http.Request) {
	if s.isInitialized() {
		writeOpsJSON(w, http.StatusConflict, map[string]string{
			"error": "本机运维台已完成 2FA 绑定，请直接输入 6 位动态码登录",
			"code":  "already_initialized",
		})
		return
	}

	var secret string
	if pendingSealed, ok, err := s.opts.Store.GetHubText(opsTextPendingKey); err == nil && ok && pendingSealed != "" {
		secret, _ = auth.OpenTOTPSecret(pendingSealed)
	}
	if secret == "" {
		var err error
		secret, err = auth.GenerateTOTPSecret()
		if err != nil {
			writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to generate 2FA key"})
			return
		}
		sealed, err := auth.SealTOTPSecret(secret)
		if err != nil {
			writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to seal 2FA key"})
			return
		}
		if err := s.opts.Store.SetHubText("ops-init", opsTextPendingKey, sealed); err != nil {
			writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to persist pending 2FA"})
			return
		}
	}

	uri := buildOpsTOTPURI(secret)
	qrDataURL := ""
	if png, err := qrcode.Encode(uri, qrcode.Medium, 256); err == nil {
		qrDataURL = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	}
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"secret":     secret,
		"otpauthUri": uri,
		"qrPng":      qrDataURL,
	})
}

func buildOpsTOTPURI(secret string) string {
	issuer := "Vantaloom Hub Ops"
	label := url.PathEscape(issuer + ":localhost")
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// POST /api/ops/auth/verify-setup {code}
func (s *Server) handleAuthVerifySetup(w http.ResponseWriter, r *http.Request) {
	if s.isInitialized() {
		writeOpsJSON(w, http.StatusConflict, map[string]string{
			"error": "已完成初始化，请直接登录",
			"code":  "already_initialized",
		})
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := decodeOpsJSON(r, &req); err != nil {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	pendingSealed, ok, err := s.opts.Store.GetHubText(opsTextPendingKey)
	if err != nil || !ok || pendingSealed == "" {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "请先刷新二维码后再试"})
		return
	}
	secret, err := auth.OpenTOTPSecret(pendingSealed)
	if err != nil {
		writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "密钥读取失败"})
		return
	}
	step, valid := auth.VerifyTOTP(secret, req.Code, time.Now(), 0)
	if !valid {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{
			"error": "6 位动态验证码不正确或已过期，请核对手机系统时间后重试",
			"code":  "invalid_code",
		})
		return
	}

	recoveryCodes, err := auth.GenerateRecoveryCodes(8)
	if err != nil {
		writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "生成恢复码失败"})
		return
	}
	hashes := make([]string, len(recoveryCodes))
	for i, c := range recoveryCodes {
		hashes[i] = auth.HashRecoveryCode(c)
	}
	hashesJSON, _ := json.Marshal(hashes)

	if err := s.opts.Store.SetHubText("ops-init", opsTextSealedKey, pendingSealed); err != nil {
		writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存 2FA 配置失败"})
		return
	}
	_ = s.opts.Store.SetHubText("ops-init", opsTextPendingKey, "")
	_ = s.opts.Store.SetHubText("ops-init", opsTextLastStepKey, strconv.FormatInt(step, 10))
	_ = s.opts.Store.SetHubText("ops-init", opsTextRecoveryKey, string(hashesJSON))

	tok, err := s.issueSession(w)
	if err != nil {
		writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "签发会话失败"})
		return
	}
	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		Event:     "ops_2fa_initialized",
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    "本机内部运维台完成首次 2FA 绑定",
	})
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"sessionToken":  tok,
		"recoveryCodes": recoveryCodes,
	})
}

// POST /api/ops/auth/login {code}
func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if !s.isInitialized() {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{
			"error": "尚未初始化 2FA，请先扫码绑定",
			"code":  "ops_not_initialized",
		})
		return
	}
	now := time.Now()
	if retrySec, allowed := s.loginLim.check(now); !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(retrySec))
		writeOpsJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":      fmt.Sprintf("验证码连续错误过多，请 %d 秒后再试", retrySec),
			"code":       "rate_limited",
			"retryAfter": retrySec,
		})
		return
	}

	var req struct {
		Code string `json:"code"`
	}
	if err := decodeOpsJSON(r, &req); err != nil {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}

	sealed, ok, err := s.opts.Store.GetHubText(opsTextSealedKey)
	if err != nil || !ok || sealed == "" {
		writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "2FA 状态异常"})
		return
	}
	secret, err := auth.OpenTOTPSecret(sealed)
	if err != nil {
		writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "2FA 密钥无法解密，可执行 vantaloom-hub reset-2fa 重置"})
		return
	}

	code := strings.TrimSpace(req.Code)
	verified := false
	usedRecovery := false

	if auth.LooksLikeRecoveryCode(code) {
		rawHashes, _, _ := s.opts.Store.GetHubText(opsTextRecoveryKey)
		var hashes []string
		_ = json.Unmarshal([]byte(rawHashes), &hashes)
		want := auth.HashRecoveryCode(code)
		nextHashes := make([]string, 0, len(hashes))
		for _, h := range hashes {
			if !verified && subtle.ConstantTimeCompare([]byte(h), []byte(want)) == 1 {
				verified = true
				usedRecovery = true
				continue
			}
			nextHashes = append(nextHashes, h)
		}
		if verified {
			b, _ := json.Marshal(nextHashes)
			_ = s.opts.Store.SetHubText("ops", opsTextRecoveryKey, string(b))
		}
	} else {
		lastStepStr, _, _ := s.opts.Store.GetHubText(opsTextLastStepKey)
		lastStep, _ := strconv.ParseInt(strings.TrimSpace(lastStepStr), 10, 64)
		if step, valid := auth.VerifyTOTP(secret, code, now, lastStep); valid {
			verified = true
			_ = s.opts.Store.SetHubText("ops", opsTextLastStepKey, strconv.FormatInt(step, 10))
		}
	}

	if !verified {
		s.loginLim.recordFailure(now)
		s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
			Event:     "ops_login_failed",
			Success:   false,
			IP:        "127.0.0.1",
			UserAgent: r.UserAgent(),
			Detail:    "本机运维台 2FA 验证码错误",
		})
		writeOpsJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "验证码或恢复码无效",
			"code":  "invalid_code",
		})
		return
	}

	s.loginLim.reset()
	tok, err := s.issueSession(w)
	if err != nil {
		writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "签发会话失败"})
		return
	}
	detail := "TOTP 动态码登录"
	if usedRecovery {
		detail = "一次性恢复码登录"
	}
	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		Event:     "ops_login_ok",
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    detail,
	})
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"authenticated":     true,
		"sessionToken":      tok,
		"recoveryRemaining": s.recoveryRemaining(),
	})
}

// POST /api/ops/auth/logout
func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if tok := s.extractSessionToken(r); tok != "" {
		s.sessMu.Lock()
		delete(s.sessions, tok)
		s.sessMu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     opsSessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
	writeOpsJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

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
			_ = ApplyIngressToRuntime(s.opts.RuntimeCtx, s.opts.RelayServer, s.opts.APIServer, &cfgCopy)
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

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.opts.Store.ListAllUsers()
	if err != nil {
		writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取用户列表失败"})
		return
	}
	if s.opts.APIServer != nil {
		s.opts.APIServer.FillUserTwoFactorFlags(users)
	}
	machines, _ := s.opts.Store.ListAllMachines()
	mCount := map[string]int{}
	for _, m := range machines {
		mCount[m.UserID]++
	}
	out := make([]opsUserItem, 0, len(users))
	for _, u := range users {
		out = append(out, opsUserItem{
			User:         u,
			MachineCount: mCount[u.ID],
		})
	}
	writeOpsJSON(w, http.StatusOK, map[string]any{"users": out})
}

func (s *Server) handleSetUserAdmin(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	var req struct {
		IsAdmin bool `json:"isAdmin"`
	}
	if err := decodeOpsJSON(r, &req); err != nil {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体无效"})
		return
	}
	if err := s.opts.Store.SetUserAdmin(targetID, req.IsAdmin); err != nil {
		writeOpsJSON(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	// 撤销管理员权限时连带吊销其现有令牌并踢掉实时连接，确保被盗管理员会话瞬间失效
	if !req.IsAdmin {
		_ = s.opts.Store.RevokeUserTokens(targetID)
		if s.opts.APIServer != nil {
			s.opts.APIServer.EvictUserRuntime(targetID)
		}
	}
	ev := "ops_admin_revoked"
	if req.IsAdmin {
		ev = "ops_admin_granted"
	}
	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    targetID,
		Event:     ev,
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    fmt.Sprintf("本机运维台强制设置 isAdmin=%t", req.IsAdmin),
	})
	writeOpsJSON(w, http.StatusOK, map[string]any{"status": "ok", "isAdmin": req.IsAdmin})
}

func (s *Server) handleSetUserDisabled(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	var req struct {
		Disabled bool `json:"disabled"`
	}
	if err := decodeOpsJSON(r, &req); err != nil {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体无效"})
		return
	}
	if err := s.opts.Store.SetUserDisabled(targetID, req.Disabled); err != nil {
		writeOpsJSON(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	if req.Disabled && s.opts.APIServer != nil {
		s.opts.APIServer.EvictUserRuntime(targetID)
	}
	ev := "ops_user_enabled"
	if req.Disabled {
		ev = "ops_user_disabled"
	}
	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    targetID,
		Event:     ev,
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    fmt.Sprintf("本机运维台设置账号禁用=%t", req.Disabled),
	})
	writeOpsJSON(w, http.StatusOK, map[string]any{"status": "ok", "disabled": req.Disabled})
}

func (s *Server) handleResetUserPassword(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	var req struct {
		NewPassword string `json:"newPassword"`
	}
	if err := decodeOpsJSON(r, &req); err != nil {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体无效"})
		return
	}
	if len(req.NewPassword) < 8 || len(req.NewPassword) > 72 {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "新密码长度须在 8 到 72 字节之间"})
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "密码哈希失败"})
		return
	}
	if err := s.opts.Store.UpdateUserPassword(targetID, hash); err != nil {
		writeOpsJSON(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	_ = s.opts.Store.RevokeUserTokens(targetID)
	if s.opts.APIServer != nil {
		s.opts.APIServer.EvictUserRuntime(targetID)
	}
	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    targetID,
		Event:     "ops_password_reset",
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    "本机运维台强制重置密码并下线存量会话",
	})
	writeOpsJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleResetUser2FA(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	if _, err := s.opts.Store.GetUserByID(targetID); err != nil {
		writeOpsJSON(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	if err := s.opts.Store.DisableTwoFactor(targetID); err != nil {
		writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "解除 2FA 失败"})
		return
	}
	_ = s.opts.Store.RevokeUserTokens(targetID)
	if s.opts.APIServer != nil {
		s.opts.APIServer.EvictUserRuntime(targetID)
	}
	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    targetID,
		Event:     "ops_user_2fa_reset",
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    "本机运维台强制清除用户 2FA 并吊销会话",
	})
	writeOpsJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleRevokeUserSessions(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	if err := s.opts.Store.RevokeUserTokens(targetID); err != nil {
		writeOpsJSON(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	if s.opts.APIServer != nil {
		s.opts.APIServer.EvictUserRuntime(targetID)
	}
	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    targetID,
		Event:     "ops_user_sessions_revoked",
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    "本机运维台强制踢出用户全部会话",
	})
	writeOpsJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	targetUser, err := s.opts.Store.GetUserByID(targetID)
	if err != nil {
		writeOpsJSON(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	if s.opts.APIServer != nil {
		s.opts.APIServer.EvictUserRuntime(targetID)
	}
	if err := s.opts.Store.AdminDeleteUser(targetID); err != nil {
		writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "删除用户失败"})
		return
	}
	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    targetID,
		Email:     targetUser.Email,
		Event:     "ops_user_deleted",
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    "本机运维台彻底删除账号",
	})
	writeOpsJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// ── GitHub Release 自更新 ──

func (s *Server) resolveUpdaterOpts(overrideMirror string) updater.Options {
	opts := s.opts.UpdaterOpts
	if strings.TrimSpace(overrideMirror) != "" {
		opts.MirrorURL = strings.TrimSpace(overrideMirror)
	} else {
		s.cfgMu.RLock()
		opts.MirrorURL = s.opts.Config.MirrorURL
		s.cfgMu.RUnlock()
		if opts.MirrorURL == "" {
			opts.MirrorURL = strings.TrimSpace(os.Getenv("VANTALOOM_HUB_MIRROR"))
		}
	}
	return opts
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	info, err := updater.CheckLatest(ctx, s.resolveUpdaterOpts(r.URL.Query().Get("mirror")))
	if err != nil {
		writeOpsJSON(w, http.StatusBadGateway, map[string]string{
			"error": "检查 GitHub Release 失败: " + err.Error(),
		})
		return
	}
	writeOpsJSON(w, http.StatusOK, info)
}

func (s *Server) handleUpdateApply(w http.ResponseWriter, r *http.Request) {
	s.updateMu.Lock()
	if s.updating {
		s.updateMu.Unlock()
		writeOpsJSON(w, http.StatusConflict, map[string]string{"error": "正在执行更新，请勿重复提交"})
		return
	}
	s.updating = true
	s.updateMu.Unlock()
	defer func() {
		s.updateMu.Lock()
		s.updating = false
		s.updateMu.Unlock()
	}()

	var req struct {
		Mirror string `json:"mirror"`
	}
	_ = decodeOpsJSON(r, &req)
	uopts := s.resolveUpdaterOpts(req.Mirror)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	info, err := updater.CheckLatest(ctx, uopts)
	if err != nil {
		writeOpsJSON(w, http.StatusBadGateway, map[string]string{"error": "查询最新版本失败: " + err.Error()})
		return
	}
	if !info.HasUpdate {
		writeOpsJSON(w, http.StatusOK, map[string]any{
			"status":         "already_latest",
			"currentVersion": info.CurrentVersion,
		})
		return
	}

	binBytes, mirrorUsed, err := updater.DownloadAndVerify(ctx, info, uopts)
	if err != nil {
		writeOpsJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	if err := updater.ReplaceExecutable("", binBytes); err != nil {
		writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		Event:     "ops_self_updated",
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    fmt.Sprintf("已更新二进制至 v%s (mirror=%q)", info.LatestVersion, mirrorUsed),
	})

	writeOpsJSON(w, http.StatusOK, map[string]any{
		"status":        "restarting",
		"targetVersion": info.LatestVersion,
		"mirrorUsed":    mirrorUsed,
	})

	if s.opts.OnStopRequest != nil {
		go func() {
			time.Sleep(250 * time.Millisecond)
			s.opts.OnStopRequest(true)
		}()
	}
}

// ── 静态前端托管（注入 window.__VANTALOOM_HUB_MODE__="ops"） ──

const opsModeScriptTag = `<script>window.__VANTALOOM_HUB_MODE__="ops";</script>`

func (s *Server) serveOpsFrontend() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cleanPath := strings.TrimPrefix(filepath.ToSlash(filepath.Clean("/"+r.URL.Path)), "/")
		if cleanPath == "" || cleanPath == "." {
			s.serveInjectedIndex(w)
			return
		}
		for _, seg := range strings.Split(cleanPath, "/") {
			if strings.HasPrefix(seg, ".") {
				http.NotFound(w, r)
				return
			}
		}

		// 1. 优先读磁盘 webRoot
		if s.opts.WebRoot != "" {
			diskTarget := filepath.Join(s.opts.WebRoot, filepath.FromSlash(cleanPath))
			if st, err := os.Stat(diskTarget); err == nil && !st.IsDir() {
				if strings.EqualFold(filepath.Base(diskTarget), "index.html") {
					s.serveInjectedIndex(w)
					return
				}
				http.ServeFile(w, r, diskTarget)
				return
			}
		}

		// 2. 回退内置静态资源 FS
		if s.opts.EmbeddedWeb != nil {
			if f, err := s.opts.EmbeddedWeb.Open(cleanPath); err == nil {
				defer f.Close()
				if st, serr := f.Stat(); serr == nil && !st.IsDir() {
					if strings.EqualFold(filepath.Base(cleanPath), "index.html") {
						s.serveInjectedIndex(w)
						return
					}
					if rs, ok := f.(io.ReadSeeker); ok {
						http.ServeContent(w, r, st.Name(), st.ModTime(), rs)
						return
					}
					data, _ := io.ReadAll(f)
					http.ServeContent(w, r, st.Name(), st.ModTime(), bytes.NewReader(data))
					return
				}
			}
		}

		if strings.Contains(filepath.Base(cleanPath), ".") {
			http.NotFound(w, r)
			return
		}
		s.serveInjectedIndex(w)
	}
}

func (s *Server) serveInjectedIndex(w http.ResponseWriter) {
	var raw []byte
	if s.opts.WebRoot != "" {
		raw, _ = os.ReadFile(filepath.Join(s.opts.WebRoot, "index.html"))
	}
	if len(raw) == 0 && s.opts.EmbeddedWeb != nil {
		if f, err := s.opts.EmbeddedWeb.Open("index.html"); err == nil {
			raw, _ = io.ReadAll(f)
			_ = f.Close()
		}
	}
	if len(raw) == 0 {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<!doctype html><html><head><meta charset=\"utf-8\"><title>Vantaloom Hub Ops</title>" + opsModeScriptTag + "</head><body><p>Vantaloom Hub Ops API running on 127.0.0.1</p></body></html>"))
		return
	}
	htmlStr := string(raw)
	if idx := strings.Index(htmlStr, "</head>"); idx >= 0 {
		htmlStr = htmlStr[:idx] + opsModeScriptTag + htmlStr[idx:]
	} else {
		htmlStr = opsModeScriptTag + htmlStr
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(htmlStr))
}

func writeOpsJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		log.Printf("[ops] encode error: %v", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("{\"error\":\"encode failed\"}\n"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(append(body, '\n'))
}

func decodeOpsJSON(r *http.Request, v any) error {
	if r.Body == nil {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 256<<10))
	if err != nil {
		return err
	}
	if len(body) >= 256<<10 {
		return fmt.Errorf("request body too large")
	}
	if strings.TrimSpace(string(body)) == "" {
		return nil
	}
	return json.Unmarshal(body, v)
}
