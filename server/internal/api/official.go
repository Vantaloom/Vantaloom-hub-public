package api

import (
	"context"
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

	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/official"
	"github.com/vantaloom/hub/internal/store"
)

// 官方渠道：管理端的供应商 / 模型 / 套餐，用户端的目录 /
// 订阅 / 会话。转发网关在 official_gateway.go。
//
// 官方渠道只给 Vantaloom 客户端用：客户端拿机器的 Hub 登录换短期会话、每个请求签名
// （internal/official/session.go）。这里没有任何「复制一把 API Key 出去用」的入口。

// preambleKey 是云端强制系统提示在 hub_texts 里的键。
const preambleKey = "official_preamble"

// preambleEnabledKey 是云端系统提示的开关："off" = 关，其余（含没设过）= 开。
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
	s.TriggerChannelPingAsync()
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
