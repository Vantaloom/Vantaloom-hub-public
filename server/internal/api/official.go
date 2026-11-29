package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/official"
	"github.com/vantaloom/hub/internal/store"
)

// 官方渠道（Vantaloom-hub#3 #4 #5 #6）：管理端的供应商 / 模型 / 套餐，用户端的目录 /
// 订阅 / 会话。转发网关在 official_gateway.go。
//
// 官方渠道只给 Vantaloom 客户端用：客户端拿机器的 Hub 登录换短期会话、每个请求签名
// （internal/official/session.go）。这里没有任何「复制一把 API Key 出去用」的入口。

// preambleKey 是云端强制系统提示在 hub_texts 里的键。
const preambleKey = "official_preamble"

// preambleEnabledKey 是云端系统提示的开关（Vantaloom-hub#9）："off" = 关，其余（含没设过）= 开。
// 关掉只是转发时不加，内容照旧留着，再打开就是原来那段。
const preambleEnabledKey = "official_preamble_enabled"

// officialOnlineGrace 是「机器刚断开信令多久之内仍算在线」：WS 重连的那几秒里发出的
// 请求不该被拒。
const officialOnlineGrace = 3 * time.Minute

// officialState 是官方渠道的进程内状态（会话表、并发上限、上游客户端）。
type officialState struct {
	sessions *official.SessionStore
	limiter  *official.Limiter
	upstream *http.Client
	// directBase / directSPKI：直连入口（不经 Cloudflare）的地址与证书指纹，由
	// main.go 在直连监听起来之后经 ConfigureOfficialDirect 设置。空 = 没有直连入口。
	directBase func() (base, spki string)
}

func newOfficialState() *officialState {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 10 * time.Minute,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConnsPerHost:   32,
		ForceAttemptHTTP2:     true,
	}
	return &officialState{
		sessions: official.NewSessionStore(),
		limiter:  official.NewLimiter(8, 16),
		// 没有整体超时：流式输出可以很长，取消跟着客户端的连接走。
		upstream: &http.Client{Transport: transport},
	}
}

// ConfigureOfficialDirect 告诉官方渠道直连入口在哪（main.go 调用）。fn 每次现取：
// 直连监听可能晚起、也可能退出。
func (s *Server) ConfigureOfficialDirect(fn func() (base, spki string)) {
	s.official.directBase = fn
}

// RunOfficialGC 定时清理过期会话（main.go 起一个 goroutine）。
func (s *Server) RunOfficialGC(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.official.sessions.Purge()
		}
	}
}

// officialPreambleEnabled 报告云端系统提示开没开（读不到按开：默认行为是加）。
func (s *Server) officialPreambleEnabled() bool {
	value, ok, err := s.store.GetHubText(preambleEnabledKey)
	if err != nil {
		log.Printf("[official] read preamble switch: %v", err)
		return true
	}
	return !ok || value != "off"
}

// gatewayPreamble 是网关这一次要加的云端系统提示；关着就是空串（PrepareUpstreamBody 不加）。
func (s *Server) gatewayPreamble() string {
	if !s.officialPreambleEnabled() {
		return ""
	}
	return s.officialPreamble()
}

func (s *Server) officialPreamble() string {
	text, ok, err := s.store.GetHubText(preambleKey)
	if err != nil {
		log.Printf("[official] read preamble: %v", err)
	}
	if err != nil || !ok {
		return official.DefaultPreamble
	}
	return text
}

// usdToMicro 把界面上的美元数换成 micro-USD（四舍五入）。
func usdToMicro(usd float64) int64 {
	if math.IsNaN(usd) || math.IsInf(usd, 0) {
		return 0
	}
	return int64(math.Round(usd * 1_000_000))
}

// ── 管理：供应商 ──

type providerRequest struct {
	Name     string `json:"name"`
	BaseURL  string `json:"baseUrl"`
	Protocol string `json:"protocol"`
	APIKey   string `json:"apiKey"`
	Enabled  *bool  `json:"enabled"`
}

// normalizeBaseURL 校验并规整供应商地址（去掉结尾的 /）。
func normalizeBaseURL(raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("Base URL 必须是 http(s):// 开头的地址，例如 https://api.example.com/v1")
	}
	return trimmed, nil
}

func (s *Server) handleAdminListOfficialProviders(w http.ResponseWriter, r *http.Request) {
	providers, err := s.store.ListOfficialProviders()
	if err != nil {
		log.Printf("[official] list providers: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": providers})
}

func (s *Server) handleAdminSaveOfficialProvider(w http.ResponseWriter, r *http.Request) {
	var req providerRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	id := r.PathValue("id")
	p := models.OfficialProvider{ID: id, Name: strings.TrimSpace(req.Name), Protocol: req.Protocol, APIKey: strings.TrimSpace(req.APIKey), Enabled: true}
	if req.Enabled != nil {
		p.Enabled = *req.Enabled
	}
	if p.Name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请填写供应商名称"})
		return
	}
	if !models.ValidOfficialProtocol(p.Protocol) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "协议只能是 openai-v1 / openai-responses / anthropic"})
		return
	}
	base, err := normalizeBaseURL(req.BaseURL)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	p.BaseURL = base
	if id == "" && p.APIKey == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请填写 API Key"})
		return
	}
	saved, err := s.store.SaveOfficialProvider(p)
	if errors.Is(err, store.ErrOfficialNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "供应商不存在"})
		return
	}
	if err != nil {
		log.Printf("[official] save provider: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleAdminDeleteOfficialProvider(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteOfficialProvider(r.PathValue("id")); err != nil {
		log.Printf("[official] delete provider: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// fetchedModel 是从供应商拉回来的一个模型。
type fetchedModel struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName,omitempty"`
	ContextK    int    `json:"contextK,omitempty"`
}

// handleAdminFetchOfficialModels 拉供应商的模型列表：可以是已保存的供应商（providerId，
// 密钥不填就用存着的），也可以是还没保存的草稿（baseUrl + apiKey + protocol）。
func (s *Server) handleAdminFetchOfficialModels(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProviderID string `json:"providerId"`
		providerRequest
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	protocol, base, key := req.Protocol, req.BaseURL, strings.TrimSpace(req.APIKey)
	if req.ProviderID != "" {
		p, err := s.store.GetOfficialProvider(req.ProviderID)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "供应商不存在"})
			return
		}
		if protocol == "" {
			protocol = p.Protocol
		}
		if strings.TrimSpace(base) == "" {
			base = p.BaseURL
		}
		if key == "" {
			key = p.APIKey
		}
	}
	if !models.ValidOfficialProtocol(protocol) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "协议只能是 openai-v1 / openai-responses / anthropic"})
		return
	}
	normalized, err := normalizeBaseURL(base)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	list, err := s.fetchUpstreamModels(r.Context(), protocol, normalized, key)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": list})
}

func (s *Server) fetchUpstreamModels(ctx context.Context, protocol, base, key string) ([]fetchedModel, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return nil, err
	}
	applyUpstreamAuth(req, protocol, key)
	resp, err := s.official.upstream.Do(req)
	if err != nil {
		return nil, fmt.Errorf("连不上供应商：%v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("供应商返回 HTTP %d：%s", resp.StatusCode, truncateText(string(body), 300))
	}
	var payload struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("供应商的模型列表不是预期的格式（应为 {\"data\":[{\"id\":…}]}）")
	}
	out := []fetchedModel{}
	seen := map[string]bool{}
	for _, item := range payload.Data {
		id, _ := item["id"].(string)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		m := fetchedModel{ID: id}
		if name, _ := item["display_name"].(string); name != "" {
			m.DisplayName = name
		}
		for _, k := range []string{"context_length", "context_window", "max_context_length", "max_input_tokens"} {
			if v, ok := item[k].(float64); ok && v > 0 {
				m.ContextK = int(v / 1000)
				break
			}
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	if len(out) == 0 {
		return nil, errors.New("供应商没有返回任何模型")
	}
	return out, nil
}

// applyUpstreamAuth 按协议放供应商密钥。
func applyUpstreamAuth(req *http.Request, protocol, key string) {
	if key == "" {
		return
	}
	if protocol == models.OfficialProtocolAnthropic {
		req.Header.Set("x-api-key", key)
		if req.Header.Get("anthropic-version") == "" {
			req.Header.Set("anthropic-version", "2023-06-01")
		}
		return
	}
	req.Header.Set("Authorization", "Bearer "+key)
}

func truncateText(s string, n int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "…"
}

// ── 管理：官方模型 ──

type officialModelRequest struct {
	ID              string  `json:"id"`
	ProviderID      string  `json:"providerId"`
	UpstreamModel   string  `json:"upstreamModel"`
	DisplayName     string  `json:"displayName"`
	ContextK        int     `json:"contextK"`
	PriceInput      float64 `json:"priceInput"`
	PriceOutput     float64 `json:"priceOutput"`
	PriceCacheRead  float64 `json:"priceCacheRead"`
	PriceCacheWrite float64 `json:"priceCacheWrite"`
	Enabled         *bool   `json:"enabled"`
	SortOrder       int     `json:"sortOrder"`
}

func (req officialModelRequest) toModel() (models.OfficialModel, error) {
	m := models.OfficialModel{
		ID:                   strings.TrimSpace(req.ID),
		ProviderID:           strings.TrimSpace(req.ProviderID),
		UpstreamModel:        strings.TrimSpace(req.UpstreamModel),
		DisplayName:          strings.TrimSpace(req.DisplayName),
		ContextK:             req.ContextK,
		PriceInputMicro:      usdToMicro(req.PriceInput),
		PriceOutputMicro:     usdToMicro(req.PriceOutput),
		PriceCacheReadMicro:  usdToMicro(req.PriceCacheRead),
		PriceCacheWriteMicro: usdToMicro(req.PriceCacheWrite),
		Enabled:              true,
		SortOrder:            req.SortOrder,
	}
	if req.Enabled != nil {
		m.Enabled = *req.Enabled
	}
	if m.UpstreamModel == "" {
		return m, errors.New("请填写上游模型名")
	}
	if m.ID == "" {
		m.ID = m.UpstreamModel
	}
	if strings.ContainsAny(m.ID, " \t\r\n/") {
		return m, errors.New("模型名不能含空白或 /")
	}
	if m.ProviderID == "" {
		return m, errors.New("请选择供应商")
	}
	if m.ContextK < 0 || m.PriceInputMicro < 0 || m.PriceOutputMicro < 0 || m.PriceCacheReadMicro < 0 || m.PriceCacheWriteMicro < 0 {
		return m, errors.New("上下文与价格不能是负数")
	}
	return m, nil
}

func (s *Server) handleAdminListOfficialModels(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListOfficialModels(false)
	if err != nil {
		log.Printf("[official] list models: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": list})
}

// handleAdminSaveOfficialModel：POST 新建（可一次多个），PUT /{id} 更新（可改名）。
func (s *Server) handleAdminSaveOfficialModel(w http.ResponseWriter, r *http.Request) {
	oldID := r.PathValue("id")
	var batch []officialModelRequest
	if oldID == "" {
		var req struct {
			Models []officialModelRequest `json:"models"`
		}
		if err := decodeJSON(r, &req); err != nil || len(req.Models) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		batch = req.Models
	} else {
		var req officialModelRequest
		if err := decodeJSON(r, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		batch = []officialModelRequest{req}
	}
	saved := []models.OfficialModel{}
	for _, item := range batch {
		m, err := item.toModel()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if _, err := s.store.GetOfficialProvider(m.ProviderID); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "供应商不存在"})
			return
		}
		out, err := s.store.SaveOfficialModel(oldID, m)
		switch {
		case errors.Is(err, store.ErrOfficialModelExists):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "已经有一个叫 " + m.ID + " 的官方模型了，换个名字"})
			return
		case errors.Is(err, store.ErrOfficialNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "模型不存在"})
			return
		case err != nil:
			log.Printf("[official] save model: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
		saved = append(saved, out)
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": saved})
}

func (s *Server) handleAdminDeleteOfficialModel(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteOfficialModel(r.PathValue("id")); err != nil {
		log.Printf("[official] delete model: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleAdminGetOfficialPreamble(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"preamble": s.officialPreamble(),
		"default":  official.DefaultPreamble,
		"enabled":  s.officialPreambleEnabled(),
	})
}

// handleAdminSetOfficialPreamble 改云端系统提示的内容和 / 或开关（两项都可选，给了哪项改哪项）。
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
			// 清空 = 恢复默认（要不加这段话用开关，别存一段空文本）。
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

// ── 管理：套餐 ──

type planRequest struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Quota5h     float64 `json:"quota5h"`
	Quota7d     float64 `json:"quota7d"`
	CycleDays   int     `json:"cycleDays"`
	Listed      *bool   `json:"listed"`
	SortOrder   int     `json:"sortOrder"`
}

func (s *Server) handleAdminListPlans(w http.ResponseWriter, r *http.Request) {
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

// handleAdminResetPlanWeekly 按套餐一键重置 7 天额度（类似 GPT 的 reset card）。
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

// ── 管理：余额与审计 ──

// handleAdminAdjustBalance 给一个用户充值（正数）或扣减（负数），必须写备注。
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

func (s *Server) handleAdminListUserBilling(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.ListUserBilling()
	if err != nil {
		log.Printf("[official] list user billing: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": rows})
}

func (s *Server) handleAdminBillingAudit(w http.ResponseWriter, r *http.Request) {
	entries, err := s.store.ListBillingAudit(200)
	if err != nil {
		log.Printf("[official] billing audit: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

// ── 用户端 ──

// catalogModel 是给用户 / 客户端看的官方模型（不含供应商信息）。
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

// officialCatalog 列出当前可用的官方模型（模型与供应商都启用）。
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

// GET /api/official/catalog —— 可用模型 + 上架套餐 + 我的订阅 + 余额（订阅页与客户端共用）。
func (s *Server) handleOfficialCatalog(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	catalog, err := s.officialCatalog()
	if err != nil {
		log.Printf("[official] catalog: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	plans, err := s.store.ListPlans(true)
	if err != nil {
		log.Printf("[official] catalog plans: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	status, err := s.store.SubscriptionStatus(userID, time.Now().UTC())
	if err != nil {
		log.Printf("[official] catalog subscription: %v", err)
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

// GET /api/official/subscription —— 只要我的订阅（客户端轮询额度用，轻量）。
func (s *Server) handleOfficialSubscription(w http.ResponseWriter, r *http.Request) {
	status, err := s.store.SubscriptionStatus(auth.UserIDFromContext(r.Context()), time.Now().UTC())
	if err != nil {
		log.Printf("[official] subscription: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"subscription": status, "serverTime": time.Now().UTC()})
}

// POST /api/official/session {machineId, runtime} —— 在线的本机换一个短期签名会话。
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
	exists, isolated, err := s.store.MachineIsolation(userID, machineID)
	if err != nil {
		log.Printf("[official] session machine lookup: %v", err)
		writeJSON(w, http.StatusServiceUnavailable, officialError("retry", "暂时无法确认本机状态，请稍后重试"))
		return
	}
	if !exists {
		writeJSON(w, http.StatusForbidden, officialError("machine_unknown", "这台机器不在你的账号里"))
		return
	}
	if isolated {
		writeJSON(w, http.StatusForbidden, officialError("isolated", "隔离状态的机器不能使用官方渠道"))
		return
	}
	// 必须保持在线：申请会话时这台机器与 Hub 的长连接要在（刚断开一分钟内也算）。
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
		"sessionId":  sess.ID,
		"secret":     base64.RawURLEncoding.EncodeToString(sess.Secret),
		"expiresAt":  sess.ExpiresAt.UTC(),
		"renewAfter": sess.IssuedAt.Add(official.SessionTTL / 2).UTC(),
		// 每台机器的并发上限：客户端在本机排队，不再把第 N+1 个请求发过来吃 429 busy。
		"concurrency": s.official.limiter.MachineLimit(),
	}
	if s.official.directBase != nil {
		if base, spki := s.official.directBase(); base != "" && spki != "" {
			resp["direct"] = map[string]string{"baseUrl": base, "spki": spki}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// officialError 是官方渠道统一的错误体：code 给客户端判断（会话过期就自动换一个重试、
// 额度用完就显示多久后恢复），message 给人看。
func officialError(code, message string) map[string]any {
	return map[string]any{"error": map[string]any{"type": "vmh_error", "code": code, "message": message}}
}
