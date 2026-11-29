package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/official"
	"github.com/vantaloom/hub/internal/store"
)

// 官方渠道的转发网关（Vantaloom-hub#3 #6）。
//
//	POST /api/official/v1/chat/completions   OpenAI Chat
//	POST /api/official/v1/responses          OpenAI Responses
//	POST /api/official/v1/messages           Anthropic Messages
//
// 同一个处理器挂两处：Hub 的主 mux（经 Cloudflare）与中继的直连监听（公网 TCP，不经
// Cloudflare，见 main.go）。它**自己鉴权**（签名会话），不走 JWT 中间件。
//
// 顺序：签名 → 机器在线且仍属于账号 → 模型与协议 → 额度 → 并发 → 改写请求体（换上游模型名、
// 加云端系统提示）→ 原样转发并流式回传 → 从流里取用量记账。鉴权与额度只在开始时判一次，
// 已经在输出的请求不会因为续期、断线而被掐断。

// maxOfficialRequestBody 是请求体上限（带图片的长对话可以很大）。
const maxOfficialRequestBody = 64 << 20

// OfficialGateway 返回官方渠道网关处理器（main.go 把它挂到直连监听上）。
func (s *Server) OfficialGateway() http.Handler {
	return http.HandlerFunc(s.handleOfficialGateway)
}

// gatewayProtocolForPath 按路径认出客户端说的是哪种协议。
func gatewayProtocolForPath(path string) (protocol, upstreamPath string, ok bool) {
	switch strings.TrimPrefix(path, "/api/official/v1") {
	case "/chat/completions":
		return models.OfficialProtocolOpenAI, "/chat/completions", true
	case "/responses":
		return models.OfficialProtocolResponses, "/responses", true
	case "/messages":
		return models.OfficialProtocolAnthropic, "/messages", true
	case "/jev":
		// jev 判据（Vantaloom-hub#7）：不是 LLM，鉴权之后走 serveOfficialJev。
		return "jev", "", true
	}
	return "", "", false
}

func (s *Server) handleOfficialGateway(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, officialError("method", "只接受 POST"))
		return
	}
	protocol, upstreamPath, ok := gatewayProtocolForPath(r.URL.Path)
	if !ok {
		writeJSON(w, http.StatusNotFound, officialError("not_found", "没有这个接口"))
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxOfficialRequestBody+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, officialError("bad_request", "读取请求失败"))
		return
	}
	bodyRead := time.Now()
	if len(body) > maxOfficialRequestBody {
		writeJSON(w, http.StatusRequestEntityTooLarge, officialError("too_large", "请求太大"))
		return
	}

	// 1. 签名会话。
	sess, err := s.official.sessions.Verify(r.Method, r.URL.Path, body, official.SignedHeaders{
		Session:   r.Header.Get(official.HeaderSession),
		Timestamp: r.Header.Get(official.HeaderTimestamp),
		Nonce:     r.Header.Get(official.HeaderNonce),
		Signature: r.Header.Get(official.HeaderSignature),
		Runtime:   r.Header.Get(official.HeaderRuntime),
	})
	if err != nil {
		code := "unauthorized"
		switch {
		case errors.Is(err, official.ErrSessionUnknown):
			code = "session_unknown"
		case errors.Is(err, official.ErrSessionExpired):
			code = "session_expired"
		case errors.Is(err, official.ErrStaleRequest):
			code = "clock_skew"
		}
		writeJSON(w, http.StatusUnauthorized, officialError(code, "官方渠道鉴权失败："+err.Error()))
		return
	}

	// 2. 机器仍属于账号、没被隔离，且在线（短暂断线有宽限）。
	exists, isolated, err := s.store.MachineIsolation(sess.UserID, sess.MachineID)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, officialError("retry", "暂时无法确认本机状态，请稍后重试"))
		return
	}
	if !exists || isolated {
		s.official.sessions.RevokeMachine(sess.MachineID)
		writeJSON(w, http.StatusForbidden, officialError("machine_revoked", "这台机器已不能使用官方渠道（被移出账号或被隔离）"))
		return
	}
	if _, online := s.signaling.MachineOnline(sess.MachineID, officialOnlineGrace); !online {
		writeJSON(w, http.StatusForbidden, officialError("offline", "本机与 Hub 的连接断开了，连上之后才能继续使用官方渠道"))
		return
	}

	if protocol == "jev" {
		s.serveOfficialJev(w, r, sess, body, start)
		return
	}

	// 3. 模型与协议。
	var head struct {
		Model string `json:"model"`
	}
	_ = json.Unmarshal(body, &head)
	if head.Model == "" {
		writeJSON(w, http.StatusBadRequest, officialError("bad_request", "请求里没有 model"))
		return
	}
	model, err := s.store.GetOfficialModel(head.Model)
	if err != nil || !model.Enabled {
		writeJSON(w, http.StatusNotFound, officialError("model_unavailable", "官方渠道里没有这个模型（可能已下架）："+head.Model))
		return
	}
	provider, err := s.store.GetOfficialProvider(model.ProviderID)
	if err != nil || !provider.Enabled {
		writeJSON(w, http.StatusServiceUnavailable, officialError("model_unavailable", "这个模型的供应商暂时停用了："+head.Model))
		return
	}
	if provider.Protocol != protocol {
		writeJSON(w, http.StatusBadRequest, officialError("protocol_mismatch",
			fmt.Sprintf("模型 %s 走 %s 协议，请求发到了 %s 的接口", model.ID, provider.Protocol, protocol)))
		return
	}

	// 4. 额度（订阅有效、两个窗口都有余量）。
	if _, err := s.store.BeginOfficialUsage(sess.UserID, time.Now().UTC()); err != nil {
		writeOfficialQuotaError(w, err)
		return
	}

	// 5. 并发上限。
	release, ok := s.official.limiter.Acquire(sess.UserID, sess.MachineID)
	if !ok {
		writeJSON(w, http.StatusTooManyRequests, officialError("busy", "同时进行的官方渠道请求太多了，稍等再试"))
		return
	}
	defer release()

	// 6. 改写请求体：上游模型名 + 云端系统提示（管理员可关，#9）（+ OpenAI 流式补 include_usage）。
	upBody, _, err := official.PrepareUpstreamBody(protocol, body, model.UpstreamModel, s.gatewayPreamble())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, officialError("bad_request", err.Error()))
		return
	}

	// 7. 转发。
	upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, provider.BaseURL+upstreamPath, bytes.NewReader(upBody))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, officialError("internal", "构造上游请求失败"))
		return
	}
	upReq.Header.Set("Content-Type", "application/json")
	if accept := r.Header.Get("Accept"); accept != "" {
		upReq.Header.Set("Accept", accept)
	}
	if protocol == models.OfficialProtocolAnthropic {
		for _, h := range []string{"anthropic-version", "anthropic-beta"} {
			if v := r.Header.Get(h); v != "" {
				upReq.Header.Set(h, v)
			}
		}
	}
	applyUpstreamAuth(upReq, protocol, provider.APIKey)
	upStart := time.Now()
	resp, err := s.official.upstream.Do(upReq)
	upHeaders := time.Now()
	if err != nil {
		s.recordOfficialUsage(sess, model, provider, official.Usage{}, 0, false, http.StatusBadGateway, start, 0, "upstream_unreachable: "+err.Error())
		if r.Context().Err() != nil {
			return
		}
		log.Printf("[official] upstream %s unreachable: %v", provider.Name, err)
		writeJSON(w, http.StatusBadGateway, officialError("upstream_unreachable", "官方渠道的上游暂时连不上，请稍后重试"))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// 上游错误原样回传（客户端靠原文做 4xx 自愈），不计费。
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		snippet := strings.TrimSpace(string(errBody))
		if len(snippet) > 360 {
			snippet = snippet[:360]
		}
		s.recordOfficialUsage(sess, model, provider, official.Usage{}, 0, false, resp.StatusCode, start, upHeaders.Sub(upStart).Milliseconds(), snippet)
		if ct := resp.Header.Get("Content-Type"); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(errBody)
		return
	}

	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(resp.StatusCode)
	tap := official.NewUsageTap(protocol)
	flusher, _ := w.(http.Flusher)
	buf := make([]byte, 32*1024)
	var firstByte time.Time
	var outBytes int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if firstByte.IsZero() {
				firstByte = time.Now()
			}
			outBytes += int64(n)
			_, _ = tap.Write(buf[:n])
			if _, werr := w.Write(buf[:n]); werr != nil {
				break
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if rerr != nil {
			break
		}
	}
	usage, found := tap.Finish()
	logOfficialTiming(model.ID, len(body), outBytes, start, bodyRead, upStart, upHeaders, firstByte, time.Now())
	prices := official.Prices{
		Input: model.PriceInputMicro, Output: model.PriceOutputMicro,
		CacheRead: model.PriceCacheReadMicro, CacheWrite: model.PriceCacheWriteMicro,
	}
	cost := official.Cost(usage.Billable(), prices)
	if cost > 0 {
		if err := s.store.ChargeOfficialUsage(sess.UserID, cost, time.Now().UTC()); err != nil {
			log.Printf("[official] charge %s %d micro: %v", sess.UserID, cost, err)
		}
	}
	if !found {
		log.Printf("[official] no usage reported: model=%s provider=%s", model.ID, provider.Name)
	}
	var ttftMs int64
	if !firstByte.IsZero() {
		ttftMs = firstByte.Sub(upStart).Milliseconds()
	}
	s.recordOfficialUsage(sess, model, provider, usage, cost, true, resp.StatusCode, start, ttftMs, "")
}

// recordOfficialUsage 把一次请求记进 usage_records（异步写，不挡请求；仅失败时写 errorDetail）。
func (s *Server) recordOfficialUsage(sess *official.Session, model models.OfficialModel, provider models.OfficialProvider, usage official.Usage, cost int64, success bool, status int, start time.Time, ttftMs int64, errMsg string) {
	b := usage.Billable()
	recID := gatewayID()
	errDetail := ""
	if !success {
		code := "upstream_error"
		retryable := status == 429 || status >= 500
		if status == 429 {
			code = "upstream_rate_limited"
		} else if status == 504 {
			code = "gateway_timeout"
		} else if status == 400 {
			code = "bad_request"
		}
		if errMsg == "" {
			errMsg = fmt.Sprintf("HTTP %d", status)
		}
		if tr := s.statsTracker(); tr != nil && (status >= 500 || status == 429) {
			tr.RecordAnomaly("", "net_official_upstream_error", provider.Name, fmt.Sprintf("官方渠道上游异常 model=%s status=%d %s", model.ID, status, errMsg))
		}
		raw, _ := json.Marshal(map[string]any{
			"httpStatus": status,
			"errorCode":  code,
			"message":    errMsg,
			"requestId":  recID,
			"retryable":  retryable,
		})
		errDetail = string(raw)
	}
	s.store.Usage.Enqueue(models.UsageRecord{
		ID:                recID,
		UserID:            sess.UserID,
		ModelID:           model.ID,
		Channel:           "official:" + provider.Name,
		InputTokens:       b.Uncached,
		OutputTokens:      b.Output,
		CacheCreateTokens: b.CacheWrite,
		CacheReadTokens:   b.CacheRead,
		CostMicro:         cost,
		Success:           success,
		StatusCode:        status,
		LatencyMs:         time.Since(start).Milliseconds(),
		TTFTMs:            ttftMs,
		ErrorDetail:       errDetail,
		CreatedAt:         start,
	})
}

// writeOfficialQuotaError 把额度检查的错误翻成客户端能判断的错误体。
func writeOfficialQuotaError(w http.ResponseWriter, err error) {
	var quota *store.QuotaExceededError
	switch {
	case errors.As(err, &quota):
		label := "5 小时"
		code := "quota_5h"
		if quota.Window == "7d" {
			label, code = "7 天", "quota_7d"
		}
		body := officialError(code, fmt.Sprintf("订阅的%s额度已用完，%s 恢复", label, quota.ResetsAt.Local().Format("01-02 15:04")))
		detail := body["error"].(map[string]any)
		detail["resetsAt"] = quota.ResetsAt.UTC()
		detail["expiresAt"] = quota.ExpiresAt.UTC()
		// waitable：订阅到期之前等得到重置。客户端只在 waitable 时才挂起等待（Vantaloom-hub#8）。
		detail["waitable"] = quota.Waitable()
		writeJSON(w, http.StatusTooManyRequests, body)
	case errors.Is(err, store.ErrNoSubscription):
		writeJSON(w, http.StatusPaymentRequired, officialError("no_subscription", "还没有订阅：到 设置 → 订阅计划 用兑换码开通"))
	case errors.Is(err, store.ErrSubscriptionExpired):
		writeJSON(w, http.StatusPaymentRequired, officialError("subscription_expired", "订阅已到期：到 设置 → 订阅计划 用兑换码续期"))
	case errors.Is(err, store.ErrPlanUnavailable):
		writeJSON(w, http.StatusPaymentRequired, officialError("plan_unavailable", "你的套餐已下线，请联系管理员"))
	default:
		log.Printf("[official] quota check: %v", err)
		writeJSON(w, http.StatusServiceUnavailable, officialError("retry", "暂时无法确认订阅额度，请稍后重试"))
	}
}

// logOfficialTiming 记一次官方渠道请求的分段耗时（主仓 #274「经 Hub 中转首字慢」）。只有时间与字节数，
// 不记任何内容。几段的含义：
//   - read：从收到请求到读完请求体 = 客户端把整段对话传到 Hub 的时间（长会话的请求体可以有几 MB）；
//   - prep：鉴权、查额度、改写请求体；
//   - up_headers：把请求体发给上游、等到上游的响应头（上游排队 + 上传）；
//   - up_first：响应头之后到上游的第一块字节（流式时约等于上游的首字）；
//   - stream：第一块到最后一块（上游的输出速度，加上转发给客户端的时间）。
func logOfficialTiming(model string, inBytes int, outBytes int64, start, bodyRead, upStart, upHeaders, firstByte, end time.Time) {
	ms := func(a, b time.Time) int64 {
		if a.IsZero() || b.IsZero() {
			return -1
		}
		return b.Sub(a).Milliseconds()
	}
	log.Printf("[official] timing model=%s in=%dKB out=%dKB read=%dms prep=%dms up_headers=%dms up_first=%dms stream=%dms total=%dms",
		model, inBytes/1024, outBytes/1024,
		ms(start, bodyRead), ms(bodyRead, upStart), ms(upStart, upHeaders), ms(upHeaders, firstByte), ms(firstByte, end), ms(start, end))
}
