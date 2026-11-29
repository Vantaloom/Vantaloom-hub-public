package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/official"
	"github.com/vantaloom/hub/internal/store"
)

// jev 官方渠道（Vantaloom-hub#7）。
//
// jev 不是 LLM：一个 POST，收 state + questions，回每个问题的概率与 usage.input_tokens。
// 所以这条路不改写系统提示、不做流式，只做三件事：鉴权与额度（与模型同一套签名会话、
// 同一个订阅窗口）→ 在管理员配的若干条上游之间轮询转发 → 按输入 token × 单价计费。

const (
	// officialJevPath 挂在网关前缀下面，直连入口与常规地址两条路一起生效。
	officialJevPath = "/api/official/v1/jev"
	// jevUpstreamTimeout：jev 是快请求，挂住的上游不能把客户端拖住。
	jevUpstreamTimeout = 90 * time.Second
	// maxJevResponse：回包上限（走错地址可能回一整个网页）。
	maxJevResponse = 4 << 20
)

// jevCursor 是上游轮询游标（进程内，不落盘）。
var jevCursor atomic.Uint64

// ── 管理 ──

func (s *Server) handleAdminGetJev(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.GetJevConfig()
	if err != nil {
		log.Printf("[official] get jev: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jev": cfg, "available": cfg.Available()})
}

// normalizeJevBaseURL 校验 jev 端点：http(s)，路径以 /systemone 结尾（System One 的约定）。
func normalizeJevBaseURL(raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("jev 地址必须是 http(s):// 开头，例如 https://api.typesafe.ai/v1/systemone")
	}
	if !strings.HasSuffix(strings.ToLower(u.Path), "/systemone") {
		return "", errors.New("jev 地址要以 /systemone 结尾，例如 https://api.typesafe.ai/v1/systemone")
	}
	return trimmed, nil
}

func (s *Server) handleAdminSaveJev(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PriceInputUSD float64                  `json:"priceInputUsd"`
		Model         string                   `json:"model"`
		Upstreams     []store.JevUpstreamInput `json:"upstreams"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.PriceInputUSD < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "价格不能是负数"})
		return
	}
	if len(req.Upstreams) > 64 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "上游最多 64 条"})
		return
	}
	for i := range req.Upstreams {
		base, err := normalizeJevBaseURL(req.Upstreams[i].BaseURL)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("第 %d 条：%s", i+1, err.Error())})
			return
		}
		req.Upstreams[i].BaseURL = base
		if req.Upstreams[i].ID == "" && strings.TrimSpace(req.Upstreams[i].APIKey) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("第 %d 条：新加的上游要填 API Key", i+1)})
			return
		}
	}
	cfg, err := s.store.SaveJevConfig(auth.UserIDFromContext(r.Context()), usdToMicro(req.PriceInputUSD), req.Model, req.Upstreams)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jev": cfg, "available": cfg.Available()})
}

// jevProbeBody 是测试用的最小 jev 请求（一个是非题）。
var jevProbeBody = []byte(`{"state":{"probe":"vantaloom-hub"},"questions":{"ok":{"type":"noul","instructions":"This is a connectivity test. Answer yes."}}}`)

// handleAdminTestJev 测一条上游（按 id 测已保存的；或者带 baseUrl + apiKey 测还没保存的）。
func (s *Server) handleAdminTestJev(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID      string `json:"id"`
		BaseURL string `json:"baseUrl"`
		APIKey  string `json:"apiKey"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	base, key := strings.TrimSpace(req.BaseURL), strings.TrimSpace(req.APIKey)
	if req.ID != "" {
		cfg, err := s.store.GetJevConfig()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
		for _, u := range cfg.Upstreams {
			if u.ID == req.ID {
				if base == "" {
					base = u.BaseURL
				}
				if key == "" {
					key = u.APIKey
				}
			}
		}
	}
	normalized, err := normalizeJevBaseURL(base)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if key == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "没有 API Key"})
		return
	}
	cfg, _ := s.store.GetJevConfig()
	body := jevProbeBody
	if cfg.Model != "" {
		body, _ = jevRewriteModel(body, cfg.Model)
	}
	started := time.Now()
	status, raw, err := s.sendJev(r.Context(), normalized, key, body)
	latency := time.Since(started).Milliseconds()
	switch {
	case err != nil:
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "latencyMs": latency, "error": "连不上：" + err.Error()})
	case status < 200 || status >= 300:
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "latencyMs": latency, "error": fmt.Sprintf("上游返回 %d：%s", status, truncateText(string(raw), 300))})
	default:
		var parsed struct {
			Answers map[string]json.RawMessage `json:"answers"`
		}
		if json.Unmarshal(raw, &parsed) != nil || parsed.Answers == nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "latencyMs": latency, "error": "返回里没有 answers，这个地址多半不是 jev 端点"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "latencyMs": latency})
	}
}

// ── 网关 ──

// jevRewriteModel 让 Hub 决定模型：配了就写上，没配就整个去掉（用上游默认）。
// 客户端带来的 model 一律不认——用哪个 jev 模型是官方渠道的定价口径，不由调用方选。
func jevRewriteModel(body []byte, model string) ([]byte, error) {
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, errors.New("请求体不是合法的 JSON")
	}
	if _, ok := payload["questions"]; !ok {
		return nil, errors.New("请求里没有 questions")
	}
	delete(payload, "model")
	if model = strings.TrimSpace(model); model != "" {
		encoded, _ := json.Marshal(model)
		payload["model"] = encoded
	}
	return json.Marshal(payload)
}

func (s *Server) sendJev(ctx context.Context, base, key string, body []byte) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, jevUpstreamTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := s.official.upstream.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxJevResponse))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, raw, nil
}

// jevRotatable 判断「换下一条上游值不值得」：密钥层面的拒绝、限流、上游自己坏了。
// 其它 4xx 是请求本身的问题，换多少条都一样。
func jevRotatable(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden ||
		status == http.StatusTooManyRequests || status >= 500
}

// serveOfficialJev 处理一次已通过签名与在线校验的 jev 请求。
func (s *Server) serveOfficialJev(w http.ResponseWriter, r *http.Request, sess *official.Session, body []byte, start time.Time) {
	cfg, err := s.store.GetJevConfig()
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, officialError("retry", "暂时读不到 jev 配置，请稍后重试"))
		return
	}
	var upstreams []models.OfficialJevUpstream
	for _, u := range cfg.Upstreams {
		if u.Enabled && u.APIKeySet && u.BaseURL != "" {
			upstreams = append(upstreams, u)
		}
	}
	if len(upstreams) == 0 {
		writeJSON(w, http.StatusServiceUnavailable, officialError("jev_unavailable", "官方渠道暂时没有可用的 jev"))
		return
	}
	upBody, err := jevRewriteModel(body, cfg.Model)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, officialError("bad_request", err.Error()))
		return
	}
	if _, err := s.store.BeginOfficialUsage(sess.UserID, time.Now().UTC()); err != nil {
		writeOfficialQuotaError(w, err)
		return
	}
	release, ok := s.official.limiter.Acquire(sess.UserID, sess.MachineID)
	if !ok {
		writeJSON(w, http.StatusTooManyRequests, officialError("busy", "同时进行的官方渠道请求太多了，稍等再试"))
		return
	}
	defer release()

	first := int(jevCursor.Add(1)-1) % len(upstreams)
	var (
		status int
		raw    []byte
		sent   bool
	)
	for i := 0; i < len(upstreams); i++ {
		if r.Context().Err() != nil {
			return
		}
		u := upstreams[(first+i)%len(upstreams)]
		st, data, sendErr := s.sendJev(r.Context(), u.BaseURL, u.APIKey, upBody)
		if sendErr != nil {
			log.Printf("[official] jev upstream #%d unreachable: %v", (first+i)%len(upstreams)+1, sendErr)
			continue
		}
		status, raw, sent = st, data, true
		if st >= 200 && st < 300 || !jevRotatable(st) {
			break
		}
	}
	if !sent {
		s.recordJevUsage(sess, 0, 0, false, http.StatusBadGateway, start)
		if r.Context().Err() != nil {
			return
		}
		writeJSON(w, http.StatusBadGateway, officialError("upstream_unreachable", "jev 上游暂时连不上，请稍后重试"))
		return
	}
	if status < 200 || status >= 300 {
		s.recordJevUsage(sess, 0, 0, false, status, start)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(raw)
		return
	}
	var parsed struct {
		Usage *struct {
			InputTokens int64 `json:"input_tokens"`
		} `json:"usage"`
	}
	_ = json.Unmarshal(raw, &parsed)
	var tokens, cost int64
	if parsed.Usage != nil && parsed.Usage.InputTokens > 0 {
		tokens = parsed.Usage.InputTokens
		cost = (tokens*cfg.PriceInputMicro + 500_000) / 1_000_000
	} else {
		log.Printf("[official] jev response without usage (not billed)")
	}
	if cost > 0 {
		if err := s.store.ChargeOfficialUsage(sess.UserID, cost, time.Now().UTC()); err != nil {
			log.Printf("[official] charge jev %s %d micro: %v", sess.UserID, cost, err)
		}
	}
	s.recordJevUsage(sess, tokens, cost, true, status, start)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

func (s *Server) recordJevUsage(sess *official.Session, tokens, cost int64, success bool, status int, start time.Time) {
	s.store.Usage.Enqueue(models.UsageRecord{
		ID:          gatewayID(),
		UserID:      sess.UserID,
		ModelID:     "jev",
		Channel:     "official:jev",
		InputTokens: tokens,
		CostMicro:   cost,
		Success:     success,
		StatusCode:  status,
		LatencyMs:   time.Since(start).Milliseconds(),
		CreatedAt:   start,
	})
}

// ── 变化推送（Vantaloom-hub#8） ──

// statusCapture 记下处理器写出的状态码，好在成功之后再推送。
type statusCapture struct {
	http.ResponseWriter
	status int
}

func (c *statusCapture) WriteHeader(code int) {
	c.status = code
	c.ResponseWriter.WriteHeader(code)
}

// notifyOfficialOnSuccess 包一个管理员的写操作：成功（2xx）之后通知所有在线机器
// 「官方目录变了」，客户端立刻重新拉目录。读操作原样放过。
func (s *Server) notifyOfficialOnSuccess(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		capture := &statusCapture{ResponseWriter: w, status: http.StatusOK}
		next(capture, r)
		if r.Method != http.MethodGet && capture.status >= 200 && capture.status < 300 {
			s.broadcastOfficial("official-catalog-changed", "")
		}
	}
}

// broadcastOfficial 经信令通道推一条官方渠道变化（userID 为空 = 所有账号）。
func (s *Server) broadcastOfficial(msgType, userID string) {
	if s.signaling == nil {
		return
	}
	s.signaling.BroadcastOfficial(msgType, userID)
}
