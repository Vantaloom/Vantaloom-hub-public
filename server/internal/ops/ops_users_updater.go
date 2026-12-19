package ops

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/updater"
)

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
