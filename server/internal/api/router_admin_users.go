package api

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
)

func (s *Server) handleAdminStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.store.GetAdminStats()
	if err != nil {
		log.Printf("admin stats error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if s.signaling != nil {
		stats.OnlineMachines = len(s.signaling.GetOnlineMachineIDs())
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListAllUsers()
	if err != nil {
		log.Printf("admin list users error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if users == nil {
		users = make([]models.User, 0)
	}
	s.fillTwoFactorFlags(users)
	writeJSON(w, http.StatusOK, users)
}

func (s *Server) handleAdminMachines(w http.ResponseWriter, r *http.Request) {
	machines, err := s.store.ListAllMachines()
	if err != nil {
		log.Printf("admin list machines error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if machines == nil {
		machines = make([]models.Machine, 0)
	}
	nameByUser := map[string]string{}
	if users, uerr := s.store.ListAllUsers(); uerr == nil {
		for _, u := range users {
			nameByUser[u.ID] = u.Name
		}
	}
	online := s.onlineSet()
	type adminMachine struct {
		models.Machine
		OwnerName string `json:"ownerName"`
	}
	out := make([]adminMachine, 0, len(machines))
	for i := range machines {
		machines[i].Status = liveStatus(online, machines[i].ID)
		machines[i].NetStatus = s.netStatusFor(machines[i].ID, machines[i].Status)
		out = append(out, adminMachine{Machine: machines[i], OwnerName: nameByUser[machines[i].UserID]})
	}
	writeJSON(w, http.StatusOK, out)
}

// EvictUserRuntime disconnects an account's live signaling sessions and official VMH sessions.
func (s *Server) EvictUserRuntime(userID string) {
	if userID == "" {
		return
	}
	if machines, err := s.store.ListMachinesByUser(userID); err == nil {
		for _, m := range machines {
			s.netStatus.drop(m.ID)
		}
	}
	if s.signaling != nil {
		s.signaling.DisconnectUser(userID)
	}
	if s.official != nil && s.official.sessions != nil {
		s.official.sessions.RevokeUser(userID)
	}
}

func (s *Server) EvictAllRuntime() {
	if s.signaling != nil {
		s.signaling.DisconnectAll()
	}
	if s.official != nil && s.official.sessions != nil {
		s.official.sessions.RevokeAll()
	}
}

func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	callerID := auth.UserIDFromContext(r.Context())
	if userID == callerID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "不能删除当前登录的管理员账号"})
		return
	}

	s.EvictUserRuntime(userID)
	if err := s.store.AdminDeleteUser(userID); err != nil {
		log.Printf("admin delete user error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleAdminSetUserDisabled(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	callerID := auth.UserIDFromContext(r.Context())
	var req struct {
		Disabled bool `json:"disabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.Disabled && targetID == callerID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "不能禁用当前登录的管理员账号"})
		return
	}
	if err := s.store.SetUserDisabled(targetID, req.Disabled); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	if req.Disabled {
		s.EvictUserRuntime(targetID)
	}
	ev := "account_enabled"
	if req.Disabled {
		ev = "account_disabled"
	}
	s.store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    targetID,
		Event:     ev,
		Success:   true,
		IP:        authClientIP(r),
		UserAgent: r.UserAgent(),
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "disabled": req.Disabled})
}

func (s *Server) handleAdminSetUserAdmin(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	callerID := auth.UserIDFromContext(r.Context())
	var req struct {
		IsAdmin bool `json:"isAdmin"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if !req.IsAdmin && targetID == callerID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "不能在网页后台撤销自己的管理员权限（请在内网本机运维台操作）"})
		return
	}
	if err := s.store.SetUserAdmin(targetID, req.IsAdmin); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	ev := "admin_revoked"
	if req.IsAdmin {
		ev = "admin_granted"
	}
	s.store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    targetID,
		Event:     ev,
		Success:   true,
		IP:        authClientIP(r),
		UserAgent: r.UserAgent(),
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "isAdmin": req.IsAdmin})
}

func (s *Server) handleAdminRevokeUserSessions(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	if err := s.store.RevokeUserTokens(targetID); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	s.EvictUserRuntime(targetID)
	s.store.AppendSecurityLog(models.SecurityLogEntry{
		UserID:    targetID,
		Event:     "sessions_revoked",
		Success:   true,
		IP:        authClientIP(r),
		UserAgent: r.UserAgent(),
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

func (s *Server) handleAdminUserSecurityLogs(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	user, err := s.store.GetUserByID(targetID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	payload, err := s.buildUserSecurityLogsPayload(targetID, user.Email)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleAdminDeleteMachine(w http.ResponseWriter, r *http.Request) {
	machineID := r.PathValue("id")

	if err := s.store.AdminDeleteMachine(machineID); err != nil {
		log.Printf("admin delete machine error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	s.store.DeleteTopologyEdgesForMachine(machineID)
	if s.signaling != nil {
		s.signaling.DisconnectMachine(machineID)
	}
	s.netStatus.drop(machineID)

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	body, err := json.Marshal(data)
	if err != nil {
		log.Printf("[api] 响应编码失败 (status=%d): %v", status, err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("{\"error\":\"response encoding failed\"}\n"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(append(body, '\n'))
}

const maxJSONBodyBytes = 2 << 20 // 2 MiB default bound for JSON endpoints

func decodeJSON(r *http.Request, v any) error {
	if r.Body == nil {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBodyBytes+1))
	if err != nil {
		return err
	}
	if len(body) > maxJSONBodyBytes {
		return fmt.Errorf("request body exceeds 2 MiB limit")
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return nil
	}
	return json.Unmarshal(body, v)
}
