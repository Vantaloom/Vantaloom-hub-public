package api

import (
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/store"
)

// 本文件是余额/用量/兑换（计费系统）。0.16.63 下线转卖模型 API 时，这里的
// /api/models/health · /api/models/catalog · /api/models/temp-key 三条随之删除
// ——它们服务的是被转卖的模型目录，而余额本身并没有下线：计费搜索
// （POST /api/search，见 search_gateway.go）按次从这里扣费。

// parseRange maps a range query string to a window start time and the bucket
// duration to use for time-series aggregation. Defaults to 7d.
func parseRange(rng string) (since time.Time, bucket time.Duration) {
	now := time.Now().UTC()
	switch rng {
	case "24h":
		return now.Add(-24 * time.Hour), time.Hour
	case "30d":
		return now.Add(-30 * 24 * time.Hour), 24 * time.Hour
	case "7d":
		fallthrough
	default:
		return now.Add(-7 * 24 * time.Hour), 24 * time.Hour
	}
}

// GET /api/billing/balance
func (s *Server) handleBillingBalance(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	bal, err := s.store.GetBalance(userID)
	if err != nil {
		log.Printf("billing balance error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"balanceMicro": bal,
		"balanceUsd":   float64(bal) / 1_000_000,
	})
}

// GET /api/billing/usage?range=24h|7d|30d&model=<id>
func (s *Server) handleBillingUsage(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	since, bucket := parseRange(r.URL.Query().Get("range"))
	modelID := r.URL.Query().Get("model")

	points, err := s.store.QueryUsageSeries(userID, since, bucket, modelID)
	if err != nil {
		log.Printf("billing usage error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if points == nil {
		points = []models.UsagePoint{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"points": points})
}

// POST /api/billing/redeem  body {"code":"..."}
func (s *Server) handleBillingRedeem(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	var req struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.Code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "code is required"})
		return
	}

	// 两类码：余额码充余额；套餐码开通 / 续期订阅（Vantaloom-hub#4）。
	result, err := s.store.RedeemAnyCode(req.Code, userID, time.Now().UTC())
	if err != nil {
		switch {
		case errors.Is(err, store.ErrCodeNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "兑换码不存在"})
		case errors.Is(err, store.ErrCodeAlreadyUsed):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "兑换码已经用过了"})
		case errors.Is(err, store.ErrPlanUnavailable):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "这个兑换码对应的套餐已经下线，请联系管理员"})
		default:
			log.Printf("redeem code error: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		}
		return
	}
	// 订阅变了：这个账号的机器立刻刷新官方渠道（Vantaloom-hub#8）。
	s.broadcastOfficial("official-subscription-changed", userID)
	writeJSON(w, http.StatusOK, result)
}
