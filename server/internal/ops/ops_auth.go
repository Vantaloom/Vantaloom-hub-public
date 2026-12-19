package ops

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"
	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/updater"
)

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
