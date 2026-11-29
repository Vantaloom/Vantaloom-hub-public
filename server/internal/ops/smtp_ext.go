package ops

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/mailer"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/npmmirror"
	"github.com/vantaloom/hub/internal/store"
)

const (
	opsTextSMTPPassKey = "ops_smtp_pass_sealed"
	smtpSealPurpose    = "smtp-pass"
)

// SeedSMTPFromEnvIfUnset 首次启动且内网后台未配置过 SMTP 时，若检测到 HUB_SMTP_* 环境变量则自动导入并密封保存授权码。
func SeedSMTPFromEnvIfUnset(st *store.Store, cfg *RuntimeConfig) bool {
	if st == nil || cfg == nil || cfg.SMTP.Host != "" {
		return false
	}
	envCfg, err := mailer.FromEnv()
	if err != nil {
		return false
	}
	tlsMode := "auto"
	switch strings.ToLower(strings.TrimSpace(os.Getenv("HUB_SMTP_STARTTLS"))) {
	case "1", "true", "yes":
		tlsMode = "starttls"
	case "0", "false", "no":
		tlsMode = "tls"
	}
	daily := 300
	if v := strings.TrimSpace(os.Getenv("HUB_MAIL_DAILY_LIMIT")); v != "" {
		if n, aerr := strconv.Atoi(v); aerr == nil && n > 0 {
			daily = n
		}
	}
	cfg.SMTP = RuntimeSMTPConfig{
		Enabled:        true,
		Host:           envCfg.Host,
		Port:           envCfg.Port,
		Username:       envCfg.Username,
		From:           envCfg.From,
		FromName:       envCfg.FromName,
		TLSMode:        tlsMode,
		DailyMailLimit: daily,
		AllowedDomains: strings.TrimSpace(os.Getenv("HUB_REGISTER_EMAIL_DOMAINS")),
	}
	cfg.SMTP.Normalize()
	if sealed, serr := auth.SealAppValue(smtpSealPurpose, envCfg.Password); serr == nil {
		_ = st.SetHubText("env-seed", opsTextSMTPPassKey, sealed)
	}
	return true
}

func loadSealedSMTPPassword(st *store.Store) (string, bool) {
	if st == nil {
		return "", false
	}
	sealed, ok, err := st.GetHubText(opsTextSMTPPassKey)
	if err != nil || !ok || strings.TrimSpace(sealed) == "" {
		return "", false
	}
	plain, err := auth.OpenAppValue(smtpSealPurpose, sealed)
	if err != nil || plain == "" {
		return "", false
	}
	return plain, true
}

func resolveStartTLS(tlsMode string, port int) bool {
	switch strings.ToLower(strings.TrimSpace(tlsMode)) {
	case "starttls":
		return true
	case "tls":
		return false
	default:
		return port != 465
	}
}

// BuildMailerFromRuntime 根据持久化配置与加密存储的授权码构造 mailer.Sender。
func BuildMailerFromRuntime(st *store.Store, smtpCfg RuntimeSMTPConfig) (mailer.Sender, bool, error) {
	smtpCfg.Normalize()
	pass, hasPass := loadSealedSMTPPassword(st)
	if !smtpCfg.Enabled || smtpCfg.Host == "" {
		return nil, hasPass, nil
	}
	if !hasPass {
		return nil, false, fmt.Errorf("尚未配置 SMTP 授权码/密码")
	}
	from := smtpCfg.From
	if from == "" {
		from = smtpCfg.Username
	}
	sender, err := mailer.NewSMTPSender(mailer.Config{
		Host:     smtpCfg.Host,
		Port:     smtpCfg.Port,
		Username: smtpCfg.Username,
		Password: pass,
		From:     from,
		FromName: smtpCfg.FromName,
		StartTLS: resolveStartTLS(smtpCfg.TLSMode, smtpCfg.Port),
		Timeout:  20 * time.Second,
	})
	if err != nil {
		return nil, hasPass, err
	}
	return sender, hasPass, nil
}

func (s *Server) buildSMTPOverviewPayload(cfg RuntimeSMTPConfig) map[string]any {
	cfg.Normalize()
	_, hasPass := loadSealedSMTPPassword(s.opts.Store)
	var active bool
	if s.opts.APIServer != nil {
		_, _, active = s.opts.APIServer.GetRuntimeAuthPolicy()
	} else if cfg.Enabled && cfg.Host != "" && hasPass {
		active = true
	}
	return map[string]any{
		"enabled":        cfg.Enabled,
		"configured":     active,
		"host":           cfg.Host,
		"port":           cfg.Port,
		"username":       cfg.Username,
		"passwordSet":    hasPass,
		"from":           cfg.From,
		"fromName":       cfg.FromName,
		"tlsMode":        cfg.TLSMode,
		"dailyMailLimit": cfg.DailyMailLimit,
		"allowedDomains": cfg.AllowedDomains,
	}
}

// PUT /api/ops/smtp
func (s *Server) handleUpdateSMTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled        bool   `json:"enabled"`
		Host           string `json:"host"`
		Port           int    `json:"port"`
		Username       string `json:"username"`
		Password       string `json:"password"`
		ClearPassword  bool   `json:"clearPassword"`
		From           string `json:"from"`
		FromName       string `json:"fromName"`
		TLSMode        string `json:"tlsMode"`
		DailyMailLimit int    `json:"dailyMailLimit"`
		AllowedDomains string `json:"allowedDomains"`
	}
	if err := decodeOpsJSON(r, &req); err != nil {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}

	nextSMTP := RuntimeSMTPConfig{
		Enabled:        req.Enabled,
		Host:           req.Host,
		Port:           req.Port,
		Username:       req.Username,
		From:           req.From,
		FromName:       req.FromName,
		TLSMode:        req.TLSMode,
		DailyMailLimit: req.DailyMailLimit,
		AllowedDomains: req.AllowedDomains,
	}
	nextSMTP.Normalize()

	if req.ClearPassword {
		_ = s.opts.Store.SetHubText("ops", opsTextSMTPPassKey, "")
	} else if strings.TrimSpace(req.Password) != "" {
		sealed, err := auth.SealAppValue(smtpSealPurpose, strings.TrimSpace(req.Password))
		if err != nil {
			writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "加密保存授权码失败"})
			return
		}
		if err := s.opts.Store.SetHubText("ops", opsTextSMTPPassKey, sealed); err != nil {
			writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "写入数据库失败"})
			return
		}
	}

	var sender mailer.Sender
	if nextSMTP.Enabled {
		if nextSMTP.Host == "" || nextSMTP.Username == "" {
			writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "启用 SMTP 时必须填写服务器地址与发信账号"})
			return
		}
		var err error
		sender, _, err = BuildMailerFromRuntime(s.opts.Store, nextSMTP)
		if err != nil {
			writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}

	s.cfgMu.Lock()
	s.opts.Config.SMTP = nextSMTP
	cfgCopy := *s.opts.Config
	s.cfgMu.Unlock()

	if s.opts.APIServer != nil {
		s.opts.APIServer.SetRuntimeMailerAndDomains(sender, nextSMTP.DailyMailLimit, nextSMTP.AllowedDomains)
	}
	_ = SaveConfig(s.opts.ConfigPath, &cfgCopy)

	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		Event:     "ops_smtp_updated",
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    fmt.Sprintf("enabled=%t host=%s:%d", nextSMTP.Enabled, nextSMTP.Host, nextSMTP.Port),
	})
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"smtp":   s.buildSMTPOverviewPayload(nextSMTP),
	})
}

// POST /api/ops/smtp/test
func (s *Server) handleTestSMTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To       string `json:"to"`
		Host     string `json:"host"`
		Port     int    `json:"port"`
		Username string `json:"username"`
		Password string `json:"password"`
		From     string `json:"from"`
		FromName string `json:"fromName"`
		TLSMode  string `json:"tlsMode"`
	}
	if err := decodeOpsJSON(r, &req); err != nil {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	to := strings.TrimSpace(req.To)
	if to == "" {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "请填写测试收件人邮箱地址"})
		return
	}

	s.cfgMu.RLock()
	saved := s.opts.Config.SMTP
	s.cfgMu.RUnlock()

	draft := RuntimeSMTPConfig{
		Enabled:  true,
		Host:     firstNonEmpty(req.Host, saved.Host),
		Port:     req.Port,
		Username: firstNonEmpty(req.Username, saved.Username),
		From:     firstNonEmpty(req.From, saved.From),
		FromName: firstNonEmpty(req.FromName, saved.FromName),
		TLSMode:  firstNonEmpty(req.TLSMode, saved.TLSMode),
	}
	if draft.Port <= 0 {
		draft.Port = saved.Port
	}
	draft.Normalize()

	pass := strings.TrimSpace(req.Password)
	if pass == "" {
		pass, _ = loadSealedSMTPPassword(s.opts.Store)
	}
	if draft.Host == "" || draft.Username == "" || pass == "" {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{
			"error": "请填写完整的 SMTP 服务器、登录账号与授权码后再发测试邮件",
		})
		return
	}

	from := draft.From
	if from == "" {
		from = draft.Username
	}
	var sender mailer.Sender
	if s.opts.SMTPTester != nil {
		var err error
		sender, err = s.opts.SMTPTester(mailer.Config{
			Host:     draft.Host,
			Port:     draft.Port,
			Username: draft.Username,
			Password: pass,
			From:     from,
			FromName: draft.FromName,
			StartTLS: resolveStartTLS(draft.TLSMode, draft.Port),
			Timeout:  20 * time.Second,
		})
		if err != nil {
			writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	} else {
		sm, err := mailer.NewSMTPSender(mailer.Config{
			Host:     draft.Host,
			Port:     draft.Port,
			Username: draft.Username,
			Password: pass,
			From:     from,
			FromName: draft.FromName,
			StartTLS: resolveStartTLS(draft.TLSMode, draft.Port),
			Timeout:  20 * time.Second,
		})
		if err != nil {
			writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		sender = sm
	}

	start := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), 22*time.Second)
	defer cancel()
	err := sender.Send(ctx, mailer.Message{
		To:      to,
		Subject: "Vantaloom Hub 邮件服务连通性测试",
		Text:    fmt.Sprintf("这是一封来自 Vantaloom Hub 本机内部运维台的 SMTP 连通性测试邮件。\n发送节点：%s:%d\n发送时间：%s", draft.Host, draft.Port, time.Now().Format(time.RFC3339)),
		HTML:    fmt.Sprintf("<div style=\"font-family:system-ui,sans-serif;padding:16px;color:#141416;\"><h3 style=\"margin:0 0 8px;\">Vantaloom Hub 邮件通道测试成功</h3><p style=\"margin:0;color:#52525b;font-size:14px;\">内置 SMTP 服务 (%s:%d) 已正常完成 TLS 握手与鉴权投递。</p></div>", draft.Host, draft.Port),
	})
	elapsedMs := time.Since(start).Milliseconds()
	if err != nil {
		writeOpsJSON(w, http.StatusBadGateway, map[string]any{
			"ok":        false,
			"error":     err.Error(),
			"latencyMs": elapsedMs,
		})
		return
	}
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"to":        to,
		"latencyMs": elapsedMs,
	})
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return strings.TrimSpace(b)
}

// ── Vantaloom 本体 npm 更新包镜像管理端点 ──

// PUT /api/ops/npm-mirror
func (s *Server) handleUpdateNpmMirror(w http.ResponseWriter, r *http.Request) {
	if s.opts.NpmMirror == nil {
		writeOpsJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "npm 镜像服务未挂载"})
		return
	}
	var req npmmirror.Config
	if err := decodeOpsJSON(r, &req); err != nil {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	req.Normalize()

	s.cfgMu.Lock()
	s.opts.Config.NpmMirror = req
	cfgCopy := *s.opts.Config
	s.cfgMu.Unlock()

	s.opts.NpmMirror.ApplyConfig(req)
	_ = SaveConfig(s.opts.ConfigPath, &cfgCopy)

	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		Event:     "ops_npm_mirror_updated",
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    fmt.Sprintf("enabled=%t interval=%dm source=%s", req.Enabled, req.IntervalMinutes, req.UpstreamSource),
	})
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"npmMirror": s.opts.NpmMirror.Snapshot(),
	})
}

// POST /api/ops/npm-mirror/sync
func (s *Server) handleTriggerNpmMirrorSync(w http.ResponseWriter, r *http.Request) {
	if s.opts.NpmMirror == nil {
		writeOpsJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "npm 镜像服务未挂载"})
		return
	}
	s.opts.NpmMirror.TriggerSyncAsync()
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"status":    "started",
		"npmMirror": s.opts.NpmMirror.Snapshot(),
	})
}

// DELETE /api/ops/npm-mirror/cache
func (s *Server) handleClearNpmMirrorCache(w http.ResponseWriter, r *http.Request) {
	if s.opts.NpmMirror == nil {
		writeOpsJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "npm 镜像服务未挂载"})
		return
	}
	if err := s.opts.NpmMirror.ClearCache(); err != nil {
		writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		Event:     "ops_npm_mirror_cleared",
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    "已清空本地缓存的 Vantaloom npm 更新包",
	})
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"status":    "cleared",
		"npmMirror": s.opts.NpmMirror.Snapshot(),
	})
}
