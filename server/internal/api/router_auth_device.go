package api

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
)

func (s *Server) handleRenewToken(w http.ResponseWriter, r *http.Request) {
	claims := auth.ClaimsFromContext(r.Context())
	if claims == nil || claims.UserID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	token, err := auth.RenewToken(claims)
	if err != nil {
		log.Printf("renew token error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	user, err := s.store.GetUserByID(userID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	if state, err := s.store.GetTwoFactor(userID); err == nil {
		user.TwoFactorEnabled = state.Enabled
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	var req struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if len(req.NewPassword) < 8 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "new password must be at least 8 characters"})
		return
	}
	user, err := s.store.GetUserByID(userID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	if !auth.CheckPassword(req.CurrentPassword, user.PasswordHash) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "current password is incorrect"})
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if err := s.store.UpdateUserPassword(userID, hash); err != nil {
		log.Printf("change password error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	s.store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    userID,
		Email:     user.Email,
		Event:     "password_changed",
		Success:   true,
		IP:        authClientIP(r),
		UserAgent: r.UserAgent(),
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleAdminResetPassword(w http.ResponseWriter, r *http.Request) {
	targetUserID := r.PathValue("id")
	var req struct {
		NewPassword string `json:"newPassword"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if len(req.NewPassword) < 8 || len(req.NewPassword) > maxPasswordBytes {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "new password must be 8 to 72 characters"})
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if err := s.store.UpdateUserPassword(targetUserID, hash); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	_ = s.store.RevokeUserTokens(targetUserID)
	s.EvictUserRuntime(targetUserID)
	s.store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    targetUserID,
		Event:     "password_reset",
		Success:   true,
		IP:        authClientIP(r),
		UserAgent: r.UserAgent(),
		Detail:    "管理员重置密码并吊销旧会话",
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleDeviceConnect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeviceToken string `json:"deviceToken"`
		HardwareID  string `json:"hardwareId"`
		Name        string `json:"name"`
		Platform    string `json:"platform"`
		Arch        string `json:"arch"`
		LocalIP     string `json:"localIp"`
		Role        string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	grant, err := s.store.ConsumeDeviceGrant(req.DeviceToken)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	userID := grant.UserID

	if owner, found, oerr := s.store.MachineOwnerByHardwareID(req.HardwareID); oerr != nil {
		log.Printf("device owner lookup error: %v", oerr)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	} else if found && owner != userID {
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "此设备已绑定到其他账户。请先让原账户在“机器管理”中移除该设备，然后才能用其它账户登录。",
		})
		return
	}

	role := ""
	if req.Role == "controller" {
		role = "controller"
	}

	machine, err := s.store.UpsertMachine(userID, req.HardwareID, req.Name, req.Platform, req.Arch, req.LocalIP, role)
	if err != nil {
		log.Printf("upsert machine error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	token, err := auth.GenerateMachineToken(userID, machine.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"token":   token,
		"machine": machine,
	})
}
