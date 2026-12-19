package api

import (
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/official"
	"github.com/vantaloom/hub/internal/store"
)

func (s *Server) handleAdminGetOfficialPreamble(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"preamble": s.officialPreamble(),
		"default":  official.DefaultPreamble,
		"enabled":  s.officialPreambleEnabled(),
	})
}

func (s *Server) handleAdminSetOfficialPreamble(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Preamble *string `json:"preamble"`
		Enabled  *bool   `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.Preamble == nil && req.Enabled == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "没有要改的内容"})
		return
	}
	adminID := auth.UserIDFromContext(r.Context())
	if req.Preamble != nil {
		text := strings.TrimSpace(*req.Preamble)
		if text == "" {
			text = official.DefaultPreamble
		}
		if len([]rune(text)) > 4000 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "云端系统提示最长 4000 字"})
			return
		}
		if err := s.store.SetHubText(adminID, preambleKey, text); err != nil {
			log.Printf("[official] set preamble: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
	}
	if req.Enabled != nil {
		value := "on"
		if !*req.Enabled {
			value = "off"
		}
		if err := s.store.SetHubText(adminID, preambleEnabledKey, value); err != nil {
			log.Printf("[official] set preamble switch: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"preamble": s.officialPreamble(), "enabled": s.officialPreambleEnabled()})
}

type planRequest struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Quota5h     float64 `json:"quota5h"`
	Quota7d     float64 `json:"quota7d"`
	CycleDays   int     `json:"cycleDays"`
	Listed      *bool   `json:"listed"`
	SortOrder   int     `json:"sortOrder"`
}

func (s *Server) handleAdminListPlans(w http.ResponseWriter, _ *http.Request) {
	plans, err := s.store.ListPlans(false)
	if err != nil {
		log.Printf("[official] list plans: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	counts, err := s.store.CountActiveSubscriptions()
	if err != nil {
		counts = map[string]int{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"plans": plans, "activeCounts": counts})
}

func (s *Server) handleAdminSavePlan(w http.ResponseWriter, r *http.Request) {
	var req planRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	p := models.SubscriptionPlan{
		ID:           r.PathValue("id"),
		Name:         strings.TrimSpace(req.Name),
		Description:  strings.TrimSpace(req.Description),
		Quota5hMicro: usdToMicro(req.Quota5h),
		Quota7dMicro: usdToMicro(req.Quota7d),
		CycleDays:    req.CycleDays,
		Listed:       true,
		SortOrder:    req.SortOrder,
	}
	if req.Listed != nil {
		p.Listed = *req.Listed
	}
	switch {
	case p.Name == "":
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请填写套餐名称"})
		return
	case p.Quota5hMicro <= 0 || p.Quota7dMicro <= 0:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "5 小时与 7 天额度都必须大于 0"})
		return
	case p.CycleDays <= 0 || p.CycleDays > 3660:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "周期天数必须在 1 到 3660 之间"})
		return
	}
	saved, err := s.store.SavePlan(auth.UserIDFromContext(r.Context()), p)
	if errors.Is(err, store.ErrOfficialNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "套餐不存在"})
		return
	}
	if err != nil {
		log.Printf("[official] save plan: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleAdminDeletePlan(w http.ResponseWriter, r *http.Request) {
	err := s.store.DeletePlan(auth.UserIDFromContext(r.Context()), r.PathValue("id"))
	switch {
	case errors.Is(err, store.ErrPlanInUse):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "还有有效订阅在用这个套餐，先下架它，等订阅都到期了再删"})
	case errors.Is(err, store.ErrOfficialNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "套餐不存在"})
	case err != nil:
		log.Printf("[official] delete plan: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
	default:
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	}
}

func (s *Server) handleAdminResetPlanWeekly(w http.ResponseWriter, r *http.Request) {
	n, err := s.store.ResetPlanWeeklyQuota(auth.UserIDFromContext(r.Context()), r.PathValue("id"), time.Now().UTC())
	if errors.Is(err, store.ErrOfficialNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "套餐不存在"})
		return
	}
	if err != nil {
		log.Printf("[official] reset plan weekly: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reset": n})
}

func (s *Server) handleAdminAdjustBalance(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AmountUSD float64 `json:"amountUsd"`
		Note      string  `json:"note"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	micro := usdToMicro(req.AmountUSD)
	if micro == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "金额不能为 0"})
		return
	}
	if strings.TrimSpace(req.Note) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请写一句备注（会记进审计）"})
		return
	}
	userID := r.PathValue("id")
	if u, err := s.store.GetUserByID(userID); err != nil || u == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	bal, err := s.store.AdminAdjustBalance(auth.UserIDFromContext(r.Context()), userID, micro, strings.TrimSpace(req.Note))
	if err != nil {
		log.Printf("[official] adjust balance: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"balanceMicro": bal})
}

func (s *Server) handleAdminListUserBilling(w http.ResponseWriter, _ *http.Request) {
	rows, err := s.store.ListUserBilling()
	if err != nil {
		log.Printf("[official] list user billing: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": rows})
}

func (s *Server) handleAdminBillingAudit(w http.ResponseWriter, _ *http.Request) {
	entries, err := s.store.ListBillingAudit(200)
	if err != nil {
		log.Printf("[official] billing audit: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

type catalogModel struct {
	ID                   string `json:"id"`
	DisplayName          string `json:"displayName"`
	Protocol             string `json:"protocol"`
	ContextK             int    `json:"contextK"`
	PriceInputMicro      int64  `json:"priceInputMicro"`
	PriceOutputMicro     int64  `json:"priceOutputMicro"`
	PriceCacheReadMicro  int64  `json:"priceCacheReadMicro"`
	PriceCacheWriteMicro int64  `json:"priceCacheWriteMicro"`
}

func (s *Server) officialCatalog() ([]catalogModel, error) {
	providers, err := s.store.ListOfficialProviders()
	if err != nil {
		return nil, err
	}
	byID := map[string]models.OfficialProvider{}
	for _, p := range providers {
		if p.Enabled {
			byID[p.ID] = p
		}
	}
	list, err := s.store.ListOfficialModels(true)
	if err != nil {
		return nil, err
	}
	out := []catalogModel{}
	for _, m := range list {
		p, ok := byID[m.ProviderID]
		if !ok {
			continue
		}
		name := m.DisplayName
		if name == "" {
			name = m.ID
		}
		out = append(out, catalogModel{
			ID: m.ID, DisplayName: name, Protocol: p.Protocol, ContextK: m.ContextK,
			PriceInputMicro: m.PriceInputMicro, PriceOutputMicro: m.PriceOutputMicro,
			PriceCacheReadMicro: m.PriceCacheReadMicro, PriceCacheWriteMicro: m.PriceCacheWriteMicro,
		})
	}
	return out, nil
}

func (s *Server) handleOfficialCatalog(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	catalog, err := s.officialCatalog()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	plans, err := s.store.ListPlans(true)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	status, err := s.store.SubscriptionStatus(userID, time.Now().UTC())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	balance, _ := s.store.GetBalance(userID)
	jevView := map[string]any{"available": false, "priceInputMicro": int64(0)}
	if jevCfg, err := s.store.GetJevConfig(); err == nil {
		jevView = map[string]any{"available": jevCfg.Available(), "priceInputMicro": jevCfg.PriceInputMicro}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"jev":          jevView,
		"models":       catalog,
		"plans":        plans,
		"subscription": status,
		"balanceMicro": balance,
		"serverTime":   time.Now().UTC(),
	})
}

func (s *Server) handleOfficialSubscription(w http.ResponseWriter, r *http.Request) {
	status, err := s.store.SubscriptionStatus(auth.UserIDFromContext(r.Context()), time.Now().UTC())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"subscription": status, "serverTime": time.Now().UTC()})
}

func (s *Server) handleOfficialSession(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	var req struct {
		MachineID string `json:"machineId"`
		Runtime   string `json:"runtime"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.MachineID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "machineId is required"})
		return
	}
	machineID := strings.TrimSpace(req.MachineID)
	if bound := auth.TokenMachineID(r.Context()); bound != "" && bound != machineID {
		writeJSON(w, http.StatusForbidden, officialError("machine_mismatch", "这张登录令牌属于另一台机器"))
		return
	}
	exists, err := s.store.UserCanReachMachine(userID, machineID)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, officialError("retry", "暂时无法确认本机状态，请稍后重试"))
		return
	}
	if !exists {
		writeJSON(w, http.StatusForbidden, officialError("machine_unknown", "这台机器不在你的账号里"))
		return
	}
	if owner, online := s.signaling.MachineOnline(machineID, time.Minute); !online || (owner != "" && owner != userID) {
		writeJSON(w, http.StatusForbidden, officialError("offline", "本机与 Hub 的连接没有建立，连上之后才能使用官方渠道"))
		return
	}
	runtime := strings.TrimSpace(req.Runtime)
	if len(runtime) > 120 {
		runtime = runtime[:120]
	}
	sess := s.official.sessions.Issue(userID, machineID, runtime)
	resp := map[string]any{
		"sessionId":   sess.ID,
		"secret":      base64.RawURLEncoding.EncodeToString(sess.Secret),
		"expiresAt":   sess.ExpiresAt.UTC(),
		"renewAfter":  sess.IssuedAt.Add(official.SessionTTL / 2).UTC(),
		"concurrency": s.official.limiter.MachineLimit(),
	}
	if s.official.directBase != nil {
		if base, spki := s.official.directBase(); base != "" && spki != "" {
			resp["direct"] = map[string]string{"baseUrl": base, "spki": spki}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func officialError(code, message string) map[string]any {
	return map[string]any{"error": map[string]any{"type": "vmh_error", "code": code, "message": message}}
}
