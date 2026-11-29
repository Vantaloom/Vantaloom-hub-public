package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/mailer"
	"github.com/vantaloom/hub/internal/models"
)

// 注册 / 登录（2026-10-18 加固，见 Vantaloom-hub#1）。
//
// 注册 = 先 POST /api/auth/register/code 拿邮箱验证码，再 POST /api/auth/register 带上它。
// 三条不变量：
//  1. 邮箱必须过 emailPolicy（主流后缀白名单、不许「+」别名），并按小写规范化入库。
//  2. 发码接口对「已注册」与「未注册」的邮箱回**一模一样**的成功——已注册的那边收到的
//     是一封「这个邮箱已经注册过」的提醒。注册接口的「已注册」只在验证码对了之后才会
//     出现，而拿到验证码要能收那个邮箱的信——于是不再有探测邮箱是否存在的口子。
//  3. 要求验证却没配发信时，注册**明确关闭**（503），绝不悄悄放行。唯一例外是全站
//     还没有任何用户时的第一个账号（它会成为管理员；没有它自建 Hub 根本起不来）。

const (
	maxAuthBodyBytes   = 16 << 10
	maxNameRunes       = 64
	maxPasswordBytes   = 72 // bcrypt 只看前 72 字节，超出 GenerateFromPassword 直接报错
	sendCodeTimeout    = 25 * time.Second
	registrationOffMsg = "注册暂不可用：服务器还没有配置发信邮箱，请联系管理员"
)

// dummyPasswordHash 让「账号不存在」与「密码错」花同样的时间，堵住按响应耗时探账号。
var dummyPasswordHash = func() string {
	h, err := auth.HashPassword("vantaloom-dummy-password-for-timing")
	if err != nil {
		panic(err)
	}
	return h
}()

type authError struct {
	Error      string `json:"error"`
	Code       string `json:"code,omitempty"`
	RetryAfter int    `json:"retryAfter,omitempty"`
}

func writeAuthError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, authError{Error: message, Code: code})
}

func writeRateLimited(w http.ResponseWriter, rl *rateLimitError) {
	secs := int(rl.retryAfter.Seconds() + 0.999)
	if secs < 1 {
		secs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	writeJSON(w, http.StatusTooManyRequests, authError{Error: rl.message, Code: "rate_limited", RetryAfter: secs})
}

func decodeAuthBody(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxAuthBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeAuthError(w, http.StatusBadRequest, "invalid_request", "invalid request body")
		return false
	}
	return true
}

// emailVerificationRequired 报告这次注册要不要验证码，以及是否因管理员显式关闭注册而拒绝。
func (s *Server) emailVerificationRequired() (required bool, bootstrap bool, regOpen bool) {
	s.policyMu.RLock()
	ve := s.verifyEmail
	open := s.registrationOpen
	s.policyMu.RUnlock()
	if !open {
		// 即使关闭开放注册，全站还没有任何用户时仍允许创建第一个引导账号（也可由运维台开启后再建）。
		if n, err := s.store.CountUsers(); err == nil && n == 0 {
			return false, true, true
		}
		return false, false, false
	}
	if !ve {
		return false, false, true
	}
	if n, err := s.store.CountUsers(); err == nil && n == 0 {
		return false, true, true
	}
	return true, false, true
}

// findUserByEmail 先精确匹配（老账号的邮箱按原样入库，可能带大写），再按大小写不敏感找。
func (s *Server) findUserByEmail(raw string) (userFound bool, user *userLookup, err error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false, nil, nil
	}
	u, err := s.store.GetUserByEmail(trimmed)
	if err == nil {
		return true, &userLookup{ID: u.ID, Email: u.Email, PasswordHash: u.PasswordHash, Disabled: u.Disabled}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, nil, err
	}
	u, err = s.store.GetUserByEmailFold(trimmed)
	if err == nil {
		return true, &userLookup{ID: u.ID, Email: u.Email, PasswordHash: u.PasswordHash, Disabled: u.Disabled}, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil, nil
	}
	return false, nil, err
}

type userLookup struct {
	ID           string
	Email        string
	PasswordHash string
	Disabled     bool
}

// handleSendRegisterCode — POST /api/auth/register/code {email}
func (s *Server) handleSendRegisterCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if !decodeAuthBody(w, r, &req) {
		return
	}
	ip := authClientIP(r)
	s.policyMu.RLock()
	pol := s.emailPolicy
	activeMailer := s.mailer
	s.policyMu.RUnlock()

	email, err := pol.checkRegisterEmail(req.Email)
	if err != nil {
		code, msg, _ := asPolicyError(err)
		log.Printf("[auth] register-code rejected reason=%s email=%q ip=%s", code, req.Email, ip)
		writeAuthError(w, http.StatusBadRequest, code, msg)
		return
	}
	required, _, regOpen := s.emailVerificationRequired()
	if !regOpen {
		writeAuthError(w, http.StatusServiceUnavailable, "registration_unavailable", "管理员已关闭新用户注册")
		return
	}
	if !required {
		writeJSON(w, http.StatusOK, map[string]any{"status": "not_required"})
		return
	}
	if activeMailer == nil {
		writeAuthError(w, http.StatusServiceUnavailable, "registration_unavailable", registrationOffMsg)
		return
	}

	code, err := s.emailCodes.issue(email, ip)
	if err != nil {
		var rl *rateLimitError
		if errors.As(err, &rl) {
			log.Printf("[auth] register-code rate-limited email=%s ip=%s", email, ip)
			writeRateLimited(w, rl)
			return
		}
		log.Printf("[auth] register-code issue error: %v", err)
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}

	found, _, lookupErr := s.findUserByEmail(email)
	if lookupErr != nil {
		s.emailCodes.release(email)
		log.Printf("[auth] register-code lookup error: %v", lookupErr)
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	var msg mailer.Message
	if found {
		// 已注册：不发码（码当场作废），改发一封提醒。对调用方的回包与未注册时完全相同。
		s.emailCodes.forget(email)
		msg = alreadyRegisteredMail(email, r.Host)
	} else {
		msg = registerCodeMail(email, code)
	}

	ctx, cancel := context.WithTimeout(r.Context(), sendCodeTimeout)
	defer cancel()
	if err := activeMailer.Send(ctx, msg); err != nil {
		s.emailCodes.release(email)
		log.Printf("[auth] register-code send failed email=%s ip=%s: %v", email, ip, err)
		writeAuthError(w, http.StatusBadGateway, "email_send_failed", "验证码发送失败，请检查邮箱地址或稍后再试")
		return
	}
	log.Printf("[auth] register-code sent email=%s ip=%s existing=%t", email, ip, found)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":      "sent",
		"resendAfter": int(emailCodeResendGap.Seconds()),
		"expiresIn":   int(emailCodeTTL.Seconds()),
	})
}

// handleRegister — POST /api/auth/register {name, email, password, code}
func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if !decodeAuthBody(w, r, &req) {
		return
	}
	ip := authClientIP(r)
	reject := func(status int, code, msg string) {
		log.Printf("[auth] register rejected reason=%s email=%q ip=%s", code, req.Email, ip)
		writeAuthError(w, status, code, msg)
	}

	name := strings.TrimSpace(req.Name)
	switch {
	case name == "":
		reject(http.StatusBadRequest, "name_required", "请填写用户名")
		return
	case utf8.RuneCountInString(name) > maxNameRunes:
		reject(http.StatusBadRequest, "name_too_long", fmt.Sprintf("用户名不能超过 %d 个字", maxNameRunes))
		return
	case len(req.Password) < 8:
		reject(http.StatusBadRequest, "password_too_short", "密码至少 8 位")
		return
	case len(req.Password) > maxPasswordBytes:
		reject(http.StatusBadRequest, "password_too_long", "密码太长了（最多 72 个英文字符）")
		return
	}
	s.policyMu.RLock()
	regPol := s.emailPolicy
	regMailer := s.mailer
	s.policyMu.RUnlock()

	email, err := regPol.checkRegisterEmail(req.Email)
	if err != nil {
		code, msg, _ := asPolicyError(err)
		reject(http.StatusBadRequest, code, msg)
		return
	}

	required, bootstrap, regOpen := s.emailVerificationRequired()
	if !regOpen {
		reject(http.StatusServiceUnavailable, "registration_unavailable", "管理员已关闭新用户注册")
		return
	}
	if required {
		if regMailer == nil {
			reject(http.StatusServiceUnavailable, "registration_unavailable", registrationOffMsg)
			return
		}
		if strings.TrimSpace(req.Code) == "" {
			// 旧版客户端走到这里：它的注册表单里没有验证码这一栏。
			reject(http.StatusBadRequest, "email_code_required", registerNeedsCodeMsg(r.Host))
			return
		}
		if err := s.emailCodes.verify(email, req.Code); err != nil {
			reject(http.StatusBadRequest, "email_code_invalid", err.Error())
			return
		}
	}

	found, _, err := s.findUserByEmail(email)
	if err != nil {
		log.Printf("[auth] register lookup error: %v", err)
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	if found {
		reject(http.StatusConflict, "email_taken", "该邮箱已注册，请直接登录")
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	user, err := s.store.CreateUser(name, email, hash)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			reject(http.StatusConflict, "email_taken", "该邮箱已注册，请直接登录")
			return
		}
		log.Printf("create user error: %v", err)
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}

	// First user becomes admin automatically
	if count, err := s.store.CountUsers(); err == nil && count == 1 {
		if err := s.store.SetUserAdmin(user.ID, true); err == nil {
			user.IsAdmin = true
			log.Printf("First user %s set as admin", user.Email)
		}
	}

	token, err := auth.GenerateToken(user.ID)
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	log.Printf("[auth] register ok user=%s email=%s ip=%s verified=%t bootstrap=%t", user.ID, email, ip, required, bootstrap)
	writeJSON(w, http.StatusCreated, map[string]any{
		"token": token,
		"user":  user,
	})
}

// handleLogin — POST /api/auth/login {email, password}
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		// TwoFactor = 客户端会填验证码（2026-11 起的网页 / 运行时 ≥ TwoFactorMinRuntime）。
		// 旧客户端不带它：开了双因素的账号直接告诉它去更新（twofactor.go）。
		TwoFactor bool   `json:"twoFactor"`
		TOTPCode  string `json:"totpCode"`
	}
	if !decodeAuthBody(w, r, &req) {
		return
	}
	ip := authClientIP(r)
	key := strings.ToLower(strings.TrimSpace(req.Email))

	if err := s.loginLimit.blocked(key, ip); err != nil {
		var rl *rateLimitError
		if errors.As(err, &rl) {
			log.Printf("[auth] login blocked email=%q ip=%s", key, ip)
			writeRateLimited(w, rl)
			return
		}
	}

	found, u, err := s.findUserByEmail(req.Email)
	if err != nil {
		log.Printf("[auth] login lookup error: %v", err)
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	ok := false
	if found {
		ok = auth.CheckPassword(req.Password, u.PasswordHash)
	} else {
		auth.CheckPassword(req.Password, dummyPasswordHash) // 耗时与「密码错」对齐
	}
	if !ok {
		n := s.loginLimit.fail(key, ip)
		foundID := ""
		if found && u != nil {
			foundID = u.ID
		}
		s.store.AppendSecurityLog(models.SecurityLogEntry{
			UserID:    foundID,
			Email:     key,
			Event:     "login_failed",
			Success:   false,
			IP:        ip,
			UserAgent: r.UserAgent(),
			Detail:    "密码校验未通过",
		})
		log.Printf("[auth] login failed email=%q ip=%s known=%t fails=%d", key, ip, found, n)
		writeAuthError(w, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
		return
	}
	if u.Disabled {
		s.store.AppendSecurityLog(models.SecurityLogEntry{
			UserID:    u.ID,
			Email:     u.Email,
			Event:     "login_disabled",
			Success:   false,
			IP:        ip,
			UserAgent: r.UserAgent(),
			Detail:    "账号已被禁用，拒绝登录",
		})
		writeAuthError(w, http.StatusForbidden, "account_disabled", "该账号已被管理员禁用")
		return
	}
	// 双因素（twofactor.go）：密码对了，开了双因素的账号还要过这一关。
	if !s.loginTwoFactor(w, r, u.ID, key, ip, req.TwoFactor, req.TOTPCode) {
		return
	}
	s.loginLimit.succeed(key)

	user, err := s.store.GetUserByID(u.ID)
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	if state, err := s.store.GetTwoFactor(user.ID); err == nil {
		user.TwoFactorEnabled = state.Enabled
	}
	token, err := auth.GenerateToken(user.ID)
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	s.store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    user.ID,
		Email:     user.Email,
		Event:     "login_ok",
		Success:   true,
		IP:        ip,
		UserAgent: r.UserAgent(),
	})
	log.Printf("[auth] login ok user=%s ip=%s", user.ID, ip)
	writeJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"user":  user,
	})
}

func siteURL(host string) string {
	host = strings.TrimSpace(host)
	if host == "" || strings.ContainsAny(host, "/\\ \r\n<>\"'") {
		return ""
	}
	if strings.HasPrefix(host, "127.0.0.1") || strings.HasPrefix(host, "localhost") {
		return "http://" + host
	}
	return "https://" + host
}

func registerNeedsCodeMsg(host string) string {
	msg := "注册需要先验证邮箱，当前版本的注册页还不支持。请把 Vantaloom 更新到最新版本"
	if u := siteURL(host); u != "" {
		return msg + "，或在网页上注册：" + u + "/register"
	}
	return msg + "，或到 Hub 网站上注册"
}

func registerCodeMail(to, code string) mailer.Message {
	text := fmt.Sprintf("你的 Vantaloom 注册验证码是：%s\n\n验证码 %d 分钟内有效。如果不是你本人在注册，忽略这封邮件即可。\n", code, int(emailCodeTTL.Minutes()))
	htmlBody := fmt.Sprintf(`<div style="font-family:-apple-system,'PingFang SC','Microsoft YaHei',sans-serif;max-width:480px;margin:0 auto;padding:24px;color:#111">
<p style="margin:0 0 16px;font-size:15px">你的 Vantaloom 注册验证码是：</p>
<p style="margin:0 0 20px;font-size:32px;font-weight:700;letter-spacing:6px">%s</p>
<p style="margin:0;font-size:13px;color:#666">验证码 %d 分钟内有效。如果不是你本人在注册，忽略这封邮件即可。</p>
</div>`, html.EscapeString(code), int(emailCodeTTL.Minutes()))
	return mailer.Message{To: to, Subject: "Vantaloom 注册验证码：" + code, Text: text, HTML: htmlBody}
}

func alreadyRegisteredMail(to, host string) mailer.Message {
	login := ""
	if u := siteURL(host); u != "" {
		login = u + "/login"
	}
	textLogin, htmlLogin := "。", "。"
	if login != "" {
		textLogin = "：" + login
		esc := html.EscapeString(login)
		htmlLogin = `：<a href="` + esc + `">` + esc + `</a>`
	}
	text := "有人（可能是你）用这个邮箱申请了 Vantaloom 的注册验证码。\n\n这个邮箱已经注册过账号，直接登录即可" + textLogin +
		"\n\n如果不是你本人操作，忽略这封邮件即可，你的账号不受影响。\n"
	htmlBody := `<div style="font-family:-apple-system,'PingFang SC','Microsoft YaHei',sans-serif;max-width:480px;margin:0 auto;padding:24px;color:#111">
<p style="margin:0 0 12px;font-size:15px">有人（可能是你）用这个邮箱申请了 Vantaloom 的注册验证码。</p>
<p style="margin:0 0 12px;font-size:15px">这个邮箱<b>已经注册过账号</b>，直接登录即可` + htmlLogin + `</p>
<p style="margin:0;font-size:13px;color:#666">如果不是你本人操作，忽略这封邮件即可，你的账号不受影响。</p>
</div>`
	return mailer.Message{To: to, Subject: "Vantaloom：这个邮箱已经注册过了", Text: text, HTML: htmlBody}
}
