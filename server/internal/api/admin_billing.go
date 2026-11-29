package api

import (
	"log"
	"net/http"
	"strings"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
)

// 计费相关的管理端点：兑换码、按次搜索定价、全局用量分析。
//
// 0.16.63 下线转卖模型 API 后，本文件原来的另一半（CPA 管理反向代理、对外模型
// 目录 /api/admin/models、分档定价 /api/admin/pricing）整体删除；文件也从
// admin_llm.go 改名成 admin_billing.go —— 留下来的这三组管的是余额与计费搜索，
// 和「把模型 API 转卖出去」没有关系。

// ── Redemption codes ──

// POST /api/admin/redemption-codes — generate a batch of codes.
func (s *Server) handleAdminCreateCodes(w http.ResponseWriter, r *http.Request) {
	adminUserID := auth.UserIDFromContext(r.Context())
	var req struct {
		// Kind: "balance"（缺省，充余额）或 "plan"（开通 / 续期 PlanID 套餐）。
		Kind       string `json:"kind"`
		PlanID     string `json:"planId"`
		Batch      string `json:"batch"`
		Count      int    `json:"count"`
		ValueMicro int64  `json:"valueMicro"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.Count <= 0 || req.Count > 1000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "数量必须在 1 到 1000 之间"})
		return
	}
	if req.Kind == models.RedemptionKindPlan {
		if _, err := s.store.GetPlan(req.PlanID); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "套餐不存在"})
			return
		}
	} else if req.ValueMicro <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "金额必须大于 0"})
		return
	}
	codes, err := s.store.CreateRedemptionCodes(req.Kind, req.PlanID, req.Batch, req.Count, req.ValueMicro, adminUserID)
	if err != nil {
		log.Printf("admin create codes error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"codes": codes})
}

// GET /api/admin/redemption-codes?batch=&used= — list codes.
func (s *Server) handleAdminListCodes(w http.ResponseWriter, r *http.Request) {
	batch := r.URL.Query().Get("batch")
	var used *bool
	switch strings.ToLower(r.URL.Query().Get("used")) {
	case "true":
		v := true
		used = &v
	case "false":
		v := false
		used = &v
	}
	codes, err := s.store.ListRedemptionCodes(batch, used)
	if err != nil {
		log.Printf("admin list codes error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if codes == nil {
		codes = []models.RedemptionCode{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"codes": codes})
}

// ── Search price ──

// GET /api/admin/search-price → the flat per-search charge in micro-USD.
func (s *Server) handleAdminGetSearchPrice(w http.ResponseWriter, r *http.Request) {
	price, err := s.store.GetFlatSearchPrice()
	if err != nil {
		log.Printf("admin get search price error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"flatSearchPriceMicro": price})
}

// PUT /api/admin/search-price — set the flat per-search charge (micro-USD).
func (s *Server) handleAdminSetSearchPrice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FlatSearchPriceMicro int64 `json:"flatSearchPriceMicro"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.FlatSearchPriceMicro < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "flatSearchPriceMicro must not be negative"})
		return
	}
	if err := s.store.SetFlatSearchPrice(req.FlatSearchPriceMicro); err != nil {
		log.Printf("admin set search price error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"flatSearchPriceMicro": req.FlatSearchPriceMicro})
}

// ── Usage analytics ──

// GET /api/admin/usage/analytics?range=24h|7d|30d — global usage rollup.
func (s *Server) handleAdminUsageAnalytics(w http.ResponseWriter, r *http.Request) {
	since, _ := parseRange(r.URL.Query().Get("range"))
	analytics, err := s.store.QueryAdminAnalytics(since)
	if err != nil {
		log.Printf("admin usage analytics error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, analytics)
}
