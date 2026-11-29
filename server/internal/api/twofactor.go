package api

import (
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/store"
)

// twofactor.go —— 双因素认证（2026-11）。
//
// 选型：TOTP（RFC 6238）。它是开放标准，不绑任何一家——Microsoft Authenticator、Google
// Authenticator、1Password、Bitwarden 扫同一个二维码都能用；不需要短信网关、不依赖手机
// 联网、Hub 不额外保管任何第三方凭据。外加 8 个一次性恢复码，手机丢了还能自救；再不行
// 管理员可以在后台关掉。
//
// 流程：
//
//   - 开启：POST /api/auth/2fa/setup（要当前密码）生成一把待定密钥，回二维码；
//     POST /api/auth/2fa/enable 带上验证器里的码——**这一步就是自测**，码对了才真正开启，
//     同时一次性返回恢复码。码不对什么都不改。
//   - 登录：开了双因素的账号，密码对了还要带 totpCode（验证码或恢复码）。
//     旧客户端根本不知道要带码：它的请求里没有 twoFactor 能力标记，Hub 回 403
//     two_factor_client_outdated，并说清要更新到哪个版本——而不是让它卡在一个永远填不出来
//     的错误里。
//   - 关闭：本人要密码 + 验证码（或恢复码）；管理员可以直接替用户关闭（认证不可用时的兜底）。
//
// 已经签出去的令牌不受影响（开启那一刻不把正在跑的机器踢下线）；双因素管的是「登录」
// 这一个口子——令牌续期不需要密码，也不需要验证码。

// TwoFactorMinRuntime 是支持双因素登录的最低 Vantaloom 运行时版本。
const TwoFactorMinRuntime = "0.23.12"

const recoveryCodeCount = 8

func twoFactorOutdatedMessage() string {
	return "这个账号开启了双因素认证，当前版本的 Vantaloom 不支持输入验证码。请把 Vantaloom 更新到 " +
		TwoFactorMinRuntime + " 或更高版本后再登录（也可以在 Hub 网页上登录）。"
}

// loginTwoFactor 是登录时的双因素一关。返回 true = 放行；false 时已经写好了响应。
// supported = 客户端声明了 twoFactor 能力；code = 用户填的验证码 / 恢复码。
func (s *Server) loginTwoFactor(w http.ResponseWriter, r *http.Request, userID, key, ip string, supported bool, code string) bool {
	state, err := s.store.GetTwoFactor(userID)
	if err != nil {
		log.Printf("[auth] 2fa lookup error user=%s: %v", userID, err)
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return false
	}
	if !state.Enabled {
		return true
	}
	if !supported {
		log.Printf("[auth] login refused: 2fa enabled but client outdated user=%s ip=%s", userID, ip)
		writeAuthError(w, http.StatusForbidden, "two_factor_client_outdated", twoFactorOutdatedMessage())
		return false
	}
	if strings.TrimSpace(code) == "" {
		writeAuthError(w, http.StatusUnauthorized, "two_factor_required", "请输入验证器里的 6 位验证码（或一个恢复码）")
		return false
	}
	ok, err := s.verifySecondFactor(userID, state, code)
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "internal", "双因素校验失败："+err.Error())
		return false
	}
	if !ok {
		n := s.loginLimit.fail(key, ip)
		ua := ""
		if r != nil {
			ua = r.UserAgent()
		}
		s.store.AppendSecurityLog(models.SecurityLogEntry{
			UserID:    userID,
			Email:     key,
			Event:     "2fa_failed",
			Success:   false,
			IP:        ip,
			UserAgent: ua,
			Detail:    "双因素验证码不匹配或重放",
		})
		log.Printf("[auth] login 2fa failed user=%s ip=%s fails=%d", userID, ip, n)
		writeAuthError(w, http.StatusUnauthorized, "invalid_two_factor", "验证码不对或已经用过，请等下一个码再试")
		return false
	}
	return true
}

// verifySecondFactor 认验证码或恢复码（恢复码用一次就作废）。
func (s *Server) verifySecondFactor(userID string, state store.TwoFactorState, code string) (bool, error) {
	if auth.LooksLikeRecoveryCode(code) {
		used, err := s.store.ConsumeRecoveryCode(userID, auth.HashRecoveryCode(code))
		if err != nil {
			return false, err
		}
		if used {
			log.Printf("[auth] recovery code used user=%s", userID)
		}
		return used, nil
	}
	secret, err := auth.OpenTOTPSecret(state.SealedSecret)
	if err != nil {
		if errors.Is(err, auth.ErrTOTPSecretUnreadable) {
			return false, errors.New("双因素密钥无法读取，请联系管理员关闭后重新开启")
		}
		return false, err
	}
	step, ok := auth.VerifyTOTP(secret, code, time.Now(), state.LastStep)
	if !ok {
		return false, nil
	}
	_ = s.store.SetTwoFactorLastStep(userID, step)
	return true, nil
}

// GET /api/auth/2fa
func (s *Server) handleTwoFactorStatus(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	state, err := s.store.GetTwoFactor(userID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":           state.Enabled,
		"enabledAt":         state.EnabledAt,
		"recoveryRemaining": len(state.RecoveryHash),
		"minRuntimeVersion": TwoFactorMinRuntime,
	})
}

// POST /api/auth/2fa/setup {password}
func (s *Server) handleTwoFactorSetup(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	var req struct {
		Password string `json:"password"`
	}
	if !decodeAuthBody(w, r, &req) {
		return
	}
	user, err := s.store.GetUserByID(userID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	if !auth.CheckPassword(req.Password, user.PasswordHash) {
		writeAuthError(w, http.StatusUnauthorized, "invalid_credentials", "当前密码不正确")
		return
	}
	if state, err := s.store.GetTwoFactor(userID); err == nil && state.Enabled {
		writeAuthError(w, http.StatusConflict, "already_enabled", "双因素认证已经开启")
		return
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	sealed, err := auth.SealTOTPSecret(secret)
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	if err := s.store.SetTwoFactorPending(userID, sealed); err != nil {
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	uri := auth.TOTPURI(secret, user.Email)
	qr := ""
	if png, err := qrcode.Encode(uri, qrcode.Medium, 256); err == nil {
		qr = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"secret":     secret,
		"otpauthUri": uri,
		"qrPng":      qr,
	})
}

// POST /api/auth/2fa/enable {code} —— 自测：验证器里的码对得上才开启。
func (s *Server) handleTwoFactorEnable(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	var req struct {
		Code string `json:"code"`
	}
	if !decodeAuthBody(w, r, &req) {
		return
	}
	state, err := s.store.GetTwoFactor(userID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	if state.Enabled {
		writeAuthError(w, http.StatusConflict, "already_enabled", "双因素认证已经开启")
		return
	}
	if state.SealedPending == "" {
		writeAuthError(w, http.StatusBadRequest, "no_pending_setup", "请先开始设置（扫码那一步）")
		return
	}
	secret, err := auth.OpenTOTPSecret(state.SealedPending)
	if err != nil {
		writeAuthError(w, http.StatusBadRequest, "no_pending_setup", "设置已失效，请重新开始")
		return
	}
	step, ok := auth.VerifyTOTP(secret, req.Code, time.Now(), 0)
	if !ok {
		writeAuthError(w, http.StatusBadRequest, "invalid_two_factor", "验证码不对：确认手机时间准确、扫的是刚才这个二维码，再输入验证器里当前显示的 6 位数字")
		return
	}
	codes, err := auth.GenerateRecoveryCodes(recoveryCodeCount)
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	hashes := make([]string, 0, len(codes))
	for _, code := range codes {
		hashes = append(hashes, auth.HashRecoveryCode(code))
	}
	if err := s.store.EnableTwoFactor(userID, state.SealedPending, hashes, step); err != nil {
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	log.Printf("[auth] 2fa enabled user=%s", userID)
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":           true,
		"recoveryCodes":     codes,
		"minRuntimeVersion": TwoFactorMinRuntime,
	})
}

// POST /api/auth/2fa/disable {password, code}
func (s *Server) handleTwoFactorDisable(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if !decodeAuthBody(w, r, &req) {
		return
	}
	user, err := s.store.GetUserByID(userID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	if !auth.CheckPassword(req.Password, user.PasswordHash) {
		writeAuthError(w, http.StatusUnauthorized, "invalid_credentials", "当前密码不正确")
		return
	}
	state, err := s.store.GetTwoFactor(userID)
	if err != nil || !state.Enabled {
		writeJSON(w, http.StatusOK, map[string]bool{"enabled": false})
		return
	}
	ok, err := s.verifySecondFactor(userID, state, req.Code)
	if err != nil || !ok {
		writeAuthError(w, http.StatusUnauthorized, "invalid_two_factor", "验证码或恢复码不对")
		return
	}
	if err := s.store.DisableTwoFactor(userID); err != nil {
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	log.Printf("[auth] 2fa disabled by user=%s", userID)
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": false})
}

// POST /api/auth/2fa/recovery-codes {code} —— 换一套恢复码（旧的全部作废）。
func (s *Server) handleTwoFactorRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	var req struct {
		Code string `json:"code"`
	}
	if !decodeAuthBody(w, r, &req) {
		return
	}
	state, err := s.store.GetTwoFactor(userID)
	if err != nil || !state.Enabled {
		writeAuthError(w, http.StatusBadRequest, "not_enabled", "双因素认证没有开启")
		return
	}
	if auth.LooksLikeRecoveryCode(req.Code) {
		writeAuthError(w, http.StatusBadRequest, "invalid_two_factor", "换恢复码要用验证器里的验证码")
		return
	}
	ok, err := s.verifySecondFactor(userID, state, req.Code)
	if err != nil || !ok {
		writeAuthError(w, http.StatusUnauthorized, "invalid_two_factor", "验证码不对")
		return
	}
	codes, err := auth.GenerateRecoveryCodes(recoveryCodeCount)
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	hashes := make([]string, 0, len(codes))
	for _, code := range codes {
		hashes = append(hashes, auth.HashRecoveryCode(code))
	}
	if err := s.store.ReplaceRecoveryCodes(userID, hashes); err != nil {
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes})
}

// POST /api/admin/users/{id}/2fa/disable —— 管理员替用户关闭（验证器丢了、恢复码也没了）。
func (s *Server) handleAdminDisableTwoFactor(w http.ResponseWriter, r *http.Request) {
	target := r.PathValue("id")
	if err := s.store.DisableTwoFactor(target); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	log.Printf("[auth] 2fa disabled by admin=%s target=%s", auth.UserIDFromContext(r.Context()), target)
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": false})
}

// fillTwoFactorFlags 给用户列表标上谁开了双因素。
func (s *Server) fillTwoFactorFlags(users []models.User) {
	enabled, err := s.store.TwoFactorEnabledUsers()
	if err != nil {
		return
	}
	for i := range users {
		users[i].TwoFactorEnabled = enabled[users[i].ID]
	}
}
