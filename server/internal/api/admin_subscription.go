package api

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/store"
)

// 管理员直接管一个用户的订阅（Vantaloom-hub#13）：看额度明细、不经兑换码直接开通 / 续期。

// adminUsageLookback 是用户没有订阅（或没有 7 天窗口）时，额度明细里用量统计往回看多久。
const adminUsageLookback = 7 * 24 * time.Hour

// handleAdminUserSubscription 回一个用户的订阅与额度：套餐、起止时间、5 小时 / 7 天窗口
// 已用 / 剩余 / 何时重置，以及当前 7 天窗口里按模型的用量（没有订阅时看最近 7 天）。
func (s *Server) handleAdminUserSubscription(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	if u, err := s.store.GetUserByID(userID); err != nil || u == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	now := time.Now().UTC()
	status, err := s.store.SubscriptionStatus(userID, now)
	if err != nil {
		log.Printf("[official] admin subscription status: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	since, inWindow, err := s.store.SubscriptionWindowStart(userID, now)
	if err != nil {
		log.Printf("[official] admin subscription window: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if !inWindow || !status.Active {
		since, inWindow = now.Add(-adminUsageLookback), false
	}
	rows, err := s.store.OfficialUsageByModel(userID, since)
	if err != nil {
		log.Printf("[official] admin usage by model: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	var total int64
	for _, row := range rows {
		total += row.CostMicro
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"subscription": status,
		"usage": map[string]any{
			"since":          since,
			"currentWindow":  inWindow,
			"models":         rows,
			"totalCostMicro": total,
		},
		"serverTime": now,
	})
}

// handleAdminGrantPlan 不经兑换码直接给用户开通 / 续期套餐。规则与兑换套餐码相同。
func (s *Server) handleAdminGrantPlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PlanID string `json:"planId"`
		Cycles int    `json:"cycles"`
		Note   string `json:"note"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if strings.TrimSpace(req.PlanID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请选择套餐"})
		return
	}
	if req.Cycles == 0 {
		req.Cycles = 1
	}
	if req.Cycles < 1 || req.Cycles > store.MaxGrantCycles {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "周期数要在 1 到 24 之间"})
		return
	}
	userID := r.PathValue("id")
	if u, err := s.store.GetUserByID(userID); err != nil || u == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	status, err := s.store.AdminGrantPlan(auth.UserIDFromContext(r.Context()), userID, strings.TrimSpace(req.PlanID),
		req.Cycles, req.Note, time.Now().UTC())
	if errors.Is(err, store.ErrOfficialNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "套餐不存在"})
		return
	}
	if err != nil {
		log.Printf("[official] admin grant plan: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	// 订阅变了：这个账号的机器立刻刷新官方渠道（与兑换同一条推送）。
	s.broadcastOfficial("official-subscription-changed", userID)
	writeJSON(w, http.StatusOK, map[string]any{"subscription": status})
}
