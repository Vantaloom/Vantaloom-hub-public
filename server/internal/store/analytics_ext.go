package store

import (
	"database/sql"
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"
)

// ── 1. Usage Logs & Analytics (GET /api/billing/logs & /api/admin/users/{id}/usage-logs) ──

type UsageLogFailureDetail struct {
	HTTPStatus int    `json:"httpStatus"`
	ErrorCode  string `json:"errorCode"`
	Message    string `json:"message"`
	RequestID  string `json:"requestId,omitempty"`
	Retryable  bool   `json:"retryable"`
}

type UsageRequestLogItem struct {
	ID               string                 `json:"id"`
	Timestamp        string                 `json:"timestamp"`
	Model            string                 `json:"model"`
	InputTokens      int64                  `json:"inputTokens"`
	OutputTokens     int64                  `json:"outputTokens"`
	CacheWriteTokens int64                  `json:"cacheWriteTokens"`
	CacheReadTokens  int64                  `json:"cacheReadTokens"`
	CacheHitRate     float64                `json:"cacheHitRate"`
	CostMicro        int64                  `json:"costMicro"`
	TTFTMs           int64                  `json:"ttftMs"`
	DurationMs       int64                  `json:"durationMs"`
	TokensPerSec     int64                  `json:"tokensPerSec"`
	Status           string                 `json:"status"` // "ok" | "error"
	ErrorDetail      *UsageLogFailureDetail `json:"errorDetail,omitempty"`
}

type UsageBucketByModel struct {
	Tokens    int64 `json:"tokens"`
	CostMicro int64 `json:"costMicro"`
	Requests  int   `json:"requests"`
}

type UsageChartBucket struct {
	Label          string                        `json:"label"`
	TotalTokens    int64                         `json:"totalTokens"`
	TotalCostMicro int64                         `json:"totalCostMicro"`
	TotalRequests  int                           `json:"totalRequests"`
	ByModel        map[string]UsageBucketByModel `json:"byModel"`
}

type UsageModelBreakdown struct {
	Model           string  `json:"model"`
	Tokens          int64   `json:"tokens"`
	CostMicro       int64   `json:"costMicro"`
	Requests        int     `json:"requests"`
	OkCount         int     `json:"okCount"`
	AvgTps          int64   `json:"avgTps"`
	AvgTtftMs       int64   `json:"avgTtftMs"`
	AvgCacheHitRate float64 `json:"avgCacheHitRate"`
}

type UsageLogSummary struct {
	TotalTokens      int64   `json:"totalTokens"`
	InputTokens      int64   `json:"inputTokens"`
	OutputTokens     int64   `json:"outputTokens"`
	CacheReadTokens  int64   `json:"cacheReadTokens"`
	CacheWriteTokens int64   `json:"cacheWriteTokens"`
	TotalRequests    int     `json:"totalRequests"`
	FailedRequests   int     `json:"failedRequests"`
	CostMicro        int64   `json:"costMicro"`
	AvgCacheHitRate  float64 `json:"avgCacheHitRate"`
	AvgTps           int64   `json:"avgTps"`
	AvgTtftMs        int64   `json:"avgTtftMs"`
}

type UsageLogPage struct {
	Items          []UsageRequestLogItem `json:"items"`
	Total          int                   `json:"total"`
	Page           int                   `json:"page"`
	PageSize       int                   `json:"pageSize"`
	TotalPages     int                   `json:"totalPages"`
	Buckets        []UsageChartBucket    `json:"buckets"`
	ModelBreakdown []UsageModelBreakdown `json:"modelBreakdown"`
	Heatmap        [][]int               `json:"heatmap"`
	Summary        UsageLogSummary       `json:"summary"`
}

func (s *Store) QueryUsageLogPage(
	userID string,
	rng string,
	page, pageSize int,
	modelFilter, statusFilter, query string,
) (*UsageLogPage, error) {
	if pageSize <= 0 || pageSize > 50 {
		pageSize = 50
	}
	if page < 1 {
		page = 1
	}

	now := time.Now().UTC()
	var since time.Time
	bucketCount := 12
	var span time.Duration
	switch rng {
	case "today":
		y, m, d := now.Date()
		since = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		span = 24 * time.Hour
	case "24h":
		since = now.Add(-24 * time.Hour)
		span = 24 * time.Hour
	default:
		rng = "7d"
		since = now.Add(-7 * 24 * time.Hour)
		span = 7 * 24 * time.Hour
		bucketCount = 7
	}
	bucketWidth := span / time.Duration(bucketCount)

	rows, err := s.db.Query(
		`SELECT id, model_id, input_tokens, output_tokens, cache_create_tokens, cache_read_tokens,
		        cost_micro, success, status_code, latency_ms, COALESCE(ttft_ms, 0), COALESCE(error_detail, ''), created_at
		 FROM usage_records
		 WHERE user_id = ? AND created_at >= ?
		 ORDER BY created_at DESC LIMIT 10000`,
		userID, timeStr(since),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	qLower := strings.ToLower(strings.TrimSpace(query))
	all := make([]UsageRequestLogItem, 0, 128)
	for rows.Next() {
		var (
			id, modelID, errRaw, ca string
			inTok, outTok, cwTok, crTok, cost, latMs, ttftMs int64
			succ, statusCode int
		)
		if err := rows.Scan(&id, &modelID, &inTok, &outTok, &cwTok, &crTok, &cost, &succ, &statusCode, &latMs, &ttftMs, &errRaw, &ca); err != nil {
			return nil, err
		}
		isOk := succ != 0
		status := "ok"
		if !isOk {
			status = "error"
		}
		if modelFilter != "" && modelFilter != "ALL" && modelID != modelFilter {
			continue
		}
		if statusFilter == "ok" && !isOk {
			continue
		}
		if statusFilter == "error" && isOk {
			continue
		}

		var errObj *UsageLogFailureDetail
		if !isOk {
			var parsed UsageLogFailureDetail
			if errRaw != "" && json.Unmarshal([]byte(errRaw), &parsed) == nil && parsed.Message != "" {
				errObj = &parsed
			} else {
				msg := errRaw
				if msg == "" {
					msg = "上游调用异常"
				}
				errObj = &UsageLogFailureDetail{
					HTTPStatus: statusCode,
					ErrorCode:  "upstream_error",
					Message:    msg,
					RequestID:  id,
					Retryable:  statusCode == 429 || statusCode >= 500,
				}
			}
		}

		if qLower != "" {
			hay := strings.ToLower(id + " " + modelID + " " + status)
			if errObj != nil {
				hay += " " + strings.ToLower(errObj.ErrorCode+" "+errObj.Message)
			}
			if !strings.Contains(hay, qLower) {
				continue
			}
		}

		totalIn := inTok + crTok + cwTok
		hitRate := 0.0
		if totalIn > 0 {
			hitRate = math.Round((float64(crTok)/float64(totalIn))*10000) / 100
		}
		var tps int64
		streamMs := latMs - ttftMs
		if isOk && outTok > 0 && streamMs > 0 {
			tps = (outTok * 1000) / streamMs
		} else if isOk && outTok > 0 && latMs > 0 {
			tps = (outTok * 1000) / latMs
		}

		all = append(all, UsageRequestLogItem{
			ID:               id,
			Timestamp:        ca,
			Model:            modelID,
			InputTokens:      inTok,
			OutputTokens:     outTok,
			CacheWriteTokens: cwTok,
			CacheReadTokens:  crTok,
			CacheHitRate:     hitRate,
			CostMicro:        cost,
			TTFTMs:           ttftMs,
			DurationMs:       latMs,
			TokensPerSec:     tps,
			Status:           status,
			ErrorDetail:      errObj,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	total := len(all)
	totalPages := 1
	if total > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}
	safePage := page
	if safePage > totalPages {
		safePage = totalPages
	}
	startIdx := (safePage - 1) * pageSize
	endIdx := startIdx + pageSize
	if endIdx > total {
		endIdx = total
	}
	items := make([]UsageRequestLogItem, 0)
	if startIdx < total {
		items = all[startIdx:endIdx]
	}

	buckets := make([]UsageChartBucket, bucketCount)
	for i := 0; i < bucketCount; i++ {
		bEnd := now.Add(-time.Duration(bucketCount-1-i) * bucketWidth)
		lbl := bEnd.Format("15:04")
		if rng == "7d" {
			lbl = bEnd.Format("01-02")
		}
		buckets[i] = UsageChartBucket{
			Label:   lbl,
			ByModel: make(map[string]UsageBucketByModel),
		}
	}

	heatmap := make([][]int, 7)
	for d := 0; d < 7; d++ {
		heatmap[d] = make([]int, 24)
	}

	type mAgg struct {
		tokens, costMicro, tpsSum, ttftSum int64
		requests, okCount                  int
		hitSum                             float64
	}
	modelMap := make(map[string]*mAgg)
	var summary UsageLogSummary
	var tpsCount, okTotal int
	var tpsSum, ttftSum int64
	var hitSum float64

	for _, r := range all {
		rowTok := r.InputTokens + r.OutputTokens + r.CacheReadTokens + r.CacheWriteTokens
		summary.InputTokens += r.InputTokens
		summary.OutputTokens += r.OutputTokens
		summary.CacheReadTokens += r.CacheReadTokens
		summary.CacheWriteTokens += r.CacheWriteTokens
		summary.CostMicro += r.CostMicro
		ttftSum += r.TTFTMs
		if r.Status == "error" {
			summary.FailedRequests++
		} else {
			okTotal++
			hitSum += r.CacheHitRate
			if r.TokensPerSec > 0 {
				tpsSum += r.TokensPerSec
				tpsCount++
			}
		}

		ma := modelMap[r.Model]
		if ma == nil {
			ma = &mAgg{}
			modelMap[r.Model] = ma
		}
		ma.tokens += rowTok
		ma.costMicro += r.CostMicro
		ma.requests++
		ma.ttftSum += r.TTFTMs
		if r.Status == "ok" {
			ma.okCount++
			ma.tpsSum += r.TokensPerSec
			ma.hitSum += r.CacheHitRate
		}

		ts := parseTime(r.Timestamp)
		age := now.Sub(ts)
		if age < 0 {
			age = 0
		}
		bIdx := bucketCount - 1 - int(age/bucketWidth)
		if bIdx < 0 {
			bIdx = 0
		}
		if bIdx >= bucketCount {
			bIdx = bucketCount - 1
		}
		b := &buckets[bIdx]
		b.TotalTokens += rowTok
		b.TotalCostMicro += r.CostMicro
		b.TotalRequests++
		bm := b.ByModel[r.Model]
		bm.Tokens += rowTok
		bm.CostMicro += r.CostMicro
		bm.Requests++
		b.ByModel[r.Model] = bm

		dayIdx := 6 - int(age/(24*time.Hour))
		if dayIdx >= 0 && dayIdx < 7 {
			hr := ts.Hour()
			if hr >= 0 && hr < 24 {
				heatmap[dayIdx][hr]++
			}
		}
	}

	summary.TotalTokens = summary.InputTokens + summary.OutputTokens + summary.CacheReadTokens + summary.CacheWriteTokens
	summary.TotalRequests = total
	if okTotal > 0 {
		summary.AvgCacheHitRate = math.Round((hitSum/float64(okTotal))*100) / 100
	}
	if tpsCount > 0 {
		summary.AvgTps = tpsSum / int64(tpsCount)
	}
	if total > 0 {
		summary.AvgTtftMs = ttftSum / int64(total)
	}

	breakdown := make([]UsageModelBreakdown, 0, len(modelMap))
	for model, v := range modelMap {
		var avgTps, avgTtft int64
		var avgHit float64
		if v.okCount > 0 {
			avgTps = v.tpsSum / int64(v.okCount)
			avgHit = math.Round((v.hitSum/float64(v.okCount))*10) / 10
		}
		if v.requests > 0 {
			avgTtft = v.ttftSum / int64(v.requests)
		}
		breakdown = append(breakdown, UsageModelBreakdown{
			Model:           model,
			Tokens:          v.tokens,
			CostMicro:       v.costMicro,
			Requests:        v.requests,
			OkCount:         v.okCount,
			AvgTps:          avgTps,
			AvgTtftMs:       avgTtft,
			AvgCacheHitRate: avgHit,
		})
	}
	sort.Slice(breakdown, func(i, j int) bool { return breakdown[i].Tokens > breakdown[j].Tokens })

	return &UsageLogPage{
		Items:          items,
		Total:          total,
		Page:           safePage,
		PageSize:       pageSize,
		TotalPages:     totalPages,
		Buckets:        buckets,
		ModelBreakdown: breakdown,
		Heatmap:        heatmap,
		Summary:        summary,
	}, nil
}

// ── 2. Model Channel SLA Monitoring (GET /api/admin/channels/sla) ──

type ChannelSlaItem struct {
	ID                    string   `json:"id"`
	Name                  string   `json:"name"`
	Protocol              string   `json:"protocol"`
	ModelTag              string   `json:"modelTag"`
	VendorTag             string   `json:"vendorTag"`
	Status                string   `json:"status"` // "operational" | "degraded" | "outage"
	DialogLatencyMs       int64    `json:"dialogLatencyMs"`
	EndpointPingMs        int64    `json:"endpointPingMs"`
	Availability7dPct     float64  `json:"availability7dPct"`
	UpdatedAt             string   `json:"updatedAt"`
	AvgTps                float64  `json:"avgTps"`
	TpsBars               []int    `json:"tpsBars"`
	AvgRequestDurationSec float64  `json:"avgRequestDurationSec"`
	SuccessRate1hPct      float64  `json:"successRate1hPct"`
	FirstTokenP50Sec      float64  `json:"firstTokenP50Sec"`
	Samples1h             int      `json:"samples1h"`
	History60             []string `json:"history60"`
}

type slaSample struct {
	channel   string
	outTokens int64
	latMs     int64
	ttftMs    int64
	ok        bool
	at        time.Time
}

func (s *Store) QueryChannelSLA() ([]ChannelSlaItem, error) {
	providers, err := s.ListOfficialProviders()
	if err != nil {
		return nil, err
	}
	offModels, _ := s.ListOfficialModels(false)
	modelByProv := map[string]string{}
	for _, m := range offModels {
		if m.Enabled && modelByProv[m.ProviderID] == "" {
			modelByProv[m.ProviderID] = m.ID
		}
	}

	now := time.Now().UTC()
	since7d := now.Add(-7 * 24 * time.Hour)
	since1h := now.Add(-1 * time.Hour)

	rows, err := s.db.Query(
		`SELECT COALESCE(channel, ''), output_tokens, latency_ms, COALESCE(ttft_ms, 0), success, created_at
		 FROM usage_records WHERE created_at >= ?`,
		timeStr(since7d),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byChan := map[string][]slaSample{}
	for rows.Next() {
		var ch, ca string
		var outTok, lat, ttft int64
		var succ int
		if err := rows.Scan(&ch, &outTok, &lat, &ttft, &succ, &ca); err != nil {
			return nil, err
		}
		byChan[ch] = append(byChan[ch], slaSample{
			channel:   ch,
			outTokens: outTok,
			latMs:     lat,
			ttftMs:    ttft,
			ok:        succ != 0,
			at:        parseTime(ca),
		})
	}

	out := make([]ChannelSlaItem, 0, len(providers)+1)
	for _, p := range providers {
		chKey := "official:" + p.Name
		modelTag := modelByProv[p.ID]
		if modelTag == "" {
			modelTag = p.Protocol
		}
		item := computeChannelSlaItem(
			p.ID, p.Name, p.Protocol, modelTag, "Official", p.Enabled,
			byChan[chKey], now, since1h,
		)
		out = append(out, item)
	}

	if jevCfg, err := s.GetJevConfig(); err == nil && len(jevCfg.Upstreams) > 0 {
		anyEnabled := false
		for _, u := range jevCfg.Upstreams {
			if u.Enabled {
				anyEnabled = true
				break
			}
		}
		mTag := jevCfg.Model
		if mTag == "" {
			mTag = "jev"
		}
		out = append(out, computeChannelSlaItem(
			"ch_jev", "Jev 官方渠道", "SystemOne", mTag, "Jev", anyEnabled,
			byChan["official:jev"], now, since1h,
		))
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Availability7dPct != out[j].Availability7dPct {
			return out[i].Availability7dPct < out[j].Availability7dPct
		}
		return out[i].SuccessRate1hPct < out[j].SuccessRate1hPct
	})
	return out, nil
}

func computeChannelSlaItem(
	id, name, protocol, modelTag, vendorTag string,
	enabled bool,
	samples []slaSample,
	now, since1h time.Time,
) ChannelSlaItem {
	history := make([]string, 60)
	for i := 0; i < 60; i++ {
		if enabled {
			history[i] = "ok"
		} else {
			history[i] = "down"
		}
	}
	tpsBars := make([]int, 10)

	if !enabled {
		return ChannelSlaItem{
			ID:                id,
			Name:              name,
			Protocol:          protocol,
			ModelTag:          modelTag,
			VendorTag:         vendorTag,
			Status:            "outage",
			Availability7dPct: 0,
			UpdatedAt:         timeStr(now),
			TpsBars:           tpsBars,
			SuccessRate1hPct:  0,
			History60:         history,
		}
	}

	var ok7d, total7d int
	var ok1h, total1h int
	var dur1hSum int64
	var tpsSum float64
	var tpsCount int
	var ttfts []int64
	var barSum [10]float64
	var barCnt [10]int
	var histTotal [60]int
	var histFail [60]int

	for _, sm := range samples {
		total7d++
		if sm.ok {
			ok7d++
		}
		age := now.Sub(sm.at)
		if age >= 0 && age < 60*time.Minute {
			hIdx := 59 - int(age/time.Minute)
			if hIdx >= 0 && hIdx < 60 {
				histTotal[hIdx]++
				if !sm.ok {
					histFail[hIdx]++
				}
			}
		}
		if !sm.at.Before(since1h) {
			total1h++
			dur1hSum += sm.latMs
			if sm.ttftMs > 0 {
				ttfts = append(ttfts, sm.ttftMs)
			}
			if sm.ok {
				ok1h++
				streamMs := sm.latMs - sm.ttftMs
				if streamMs <= 0 {
					streamMs = sm.latMs
				}
				if sm.outTokens > 0 && streamMs > 0 {
					tps := float64(sm.outTokens*1000) / float64(streamMs)
					tpsSum += tps
					tpsCount++
					bIdx := 9 - int(age/(6*time.Minute))
					if bIdx >= 0 && bIdx < 10 {
						barSum[bIdx] += tps
						barCnt[bIdx]++
					}
				}
			}
		}
	}

	for i := 0; i < 60; i++ {
		if histTotal[i] > 0 {
			failRatio := float64(histFail[i]) / float64(histTotal[i])
			if failRatio >= 0.5 {
				history[i] = "down"
			} else if failRatio > 0 {
				history[i] = "degraded"
			} else {
				history[i] = "ok"
			}
		}
	}
	for i := 0; i < 10; i++ {
		if barCnt[i] > 0 {
			tpsBars[i] = int(math.Round(barSum[i] / float64(barCnt[i])))
		}
	}

	avail7d := 100.0
	if total7d > 0 {
		avail7d = math.Round((float64(ok7d)/float64(total7d))*10000) / 100
	}
	succ1h := 100.0
	if total1h > 0 {
		succ1h = math.Round((float64(ok1h)/float64(total1h))*1000) / 10
	}
	avgDurSec := 0.0
	var dialogLatMs int64
	if total1h > 0 {
		dialogLatMs = dur1hSum / int64(total1h)
		avgDurSec = math.Round((float64(dialogLatMs)/1000.0)*100) / 100
	}
	p50Sec := 0.0
	if len(ttfts) > 0 {
		sort.Slice(ttfts, func(i, j int) bool { return ttfts[i] < ttfts[j] })
		p50Ms := ttfts[len(ttfts)/2]
		p50Sec = math.Round((float64(p50Ms)/1000.0)*100) / 100
		if dialogLatMs == 0 {
			dialogLatMs = p50Ms
		}
	}
	avgTps := 0.0
	if tpsCount > 0 {
		avgTps = math.Round((tpsSum/float64(tpsCount))*10) / 10
	}

	status := "operational"
	if avail7d < 92.0 || (total1h >= 3 && succ1h < 80.0) {
		status = "outage"
	} else if avail7d < 98.5 || (total1h >= 3 && succ1h < 96.0) {
		status = "degraded"
	}

	return ChannelSlaItem{
		ID:                    id,
		Name:                  name,
		Protocol:              protocol,
		ModelTag:              modelTag,
		VendorTag:             vendorTag,
		Status:                status,
		DialogLatencyMs:       dialogLatMs,
		EndpointPingMs:        24,
		Availability7dPct:     avail7d,
		UpdatedAt:             timeStr(now),
		AvgTps:                avgTps,
		TpsBars:               tpsBars,
		AvgRequestDurationSec: avgDurSec,
		SuccessRate1hPct:      succ1h,
		FirstTokenP50Sec:      p50Sec,
		Samples1h:             total1h,
		History60:             history,
	}
}

// ── 3. Relay Traffic Persistence & Per-User Cloud/Relay SLA Analytics ──

const DefaultMonthlyRelayQuotaBytes int64 = 50 * 1024 * 1024 * 1024 // 50 GiB

func (s *Store) FlushRelayTraffic(userID string, bytesDelta int64, peakBps int64) {
	if userID == "" || (bytesDelta <= 0 && peakBps <= 0) {
		return
	}
	now := time.Now().UTC()
	month := now.Format("2006-01")
	_, _ = s.db.Exec(
		`INSERT INTO relay_traffic_monthly (user_id, month, used_bytes, peak_bps, updated_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(user_id, month) DO UPDATE SET
		   used_bytes = used_bytes + excluded.used_bytes,
		   peak_bps = CASE WHEN excluded.peak_bps > relay_traffic_monthly.peak_bps THEN excluded.peak_bps ELSE relay_traffic_monthly.peak_bps END,
		   updated_at = excluded.updated_at`,
		userID, month, bytesDelta, peakBps, timeStr(now),
	)
}

func (s *Store) GetRelayMonthlyTraffic(userID string, now time.Time) (usedBytes int64, peakBps int64, err error) {
	month := now.UTC().Format("2006-01")
	err = s.db.QueryRow(
		`SELECT used_bytes, peak_bps FROM relay_traffic_monthly WHERE user_id = ? AND month = ?`,
		userID, month,
	).Scan(&usedBytes, &peakBps)
	if err == sql.ErrNoRows {
		return 0, 0, nil
	}
	return usedBytes, peakBps, err
}

func (s *Store) RecordRelayEvent(userID, machineID, kind string, bytesTotal int64, success bool, errCode string) {
	if userID == "" {
		return
	}
	_, _ = s.db.Exec(
		`INSERT INTO relay_events (id, user_id, machine_id, kind, bytes_total, success, error_code, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		"rev_"+newID()[:16], userID, machineID, kind, bytesTotal, boolToInt(success), errCode, timeStr(time.Now().UTC()),
	)
}

type RelayErrorAttribution struct {
	Code       string  `json:"code"`
	Label      string  `json:"label"`
	Count      int     `json:"count"`
	SharePct   float64 `json:"sharePct"`
	Severity   string  `json:"severity"`
	Suggestion string  `json:"suggestion"`
}

type RelayErrorEvent struct {
	ID          string `json:"id"`
	At          string `json:"at"`
	MachineName string `json:"machineName"`
	Category    string `json:"category"`
	ErrorCode   string `json:"errorCode"`
	LatencyMs   int64  `json:"latencyMs"`
	Detail      string `json:"detail"`
}

type RelayDailyPoint struct {
	Day        string `json:"day"`
	CloudBytes int64  `json:"cloudBytes"`
	RelayBytes int64  `json:"relayBytes"`
	Errors     int    `json:"errors"`
}

type UserRelayCloudAnalytics struct {
	TotalRelayBytes7d    int64                   `json:"totalRelayBytes7d"`
	CloudSpaceBytes7d    int64                   `json:"cloudSpaceBytes7d"`
	RealtimeBytesPerSec  int64                   `json:"realtimeBytesPerSec"`
	MonthlyUsedBytes     int64                   `json:"monthlyUsedBytes"`
	MonthlyQuotaBytes    int64                   `json:"monthlyQuotaBytes"`
	ActiveCloudSessions  int                     `json:"activeCloudSessions"`
	TotalSessions7d      int                     `json:"totalSessions7d"`
	AvgSessionMin        int                     `json:"avgSessionMin"`
	SlaAvailability7dPct float64                 `json:"slaAvailability7dPct"`
	P50HandshakeMs       int64                   `json:"p50HandshakeMs"`
	P95HandshakeMs       int64                   `json:"p95HandshakeMs"`
	TotalAttempts7d      int                     `json:"totalAttempts7d"`
	FailedAttempts7d     int                     `json:"failedAttempts7d"`
	ErrorRatePct         float64                 `json:"errorRatePct"`
	DailySeries          []RelayDailyPoint       `json:"dailySeries"`
	History60            []string                `json:"history60"`
	ErrorAttributions    []RelayErrorAttribution `json:"errorAttributions"`
	RecentErrors         []RelayErrorEvent       `json:"recentErrors"`
}

func (s *Store) QueryUserRelayCloudAnalytics(userID string, realtimeBps int64) (*UserRelayCloudAnalytics, error) {
	now := time.Now().UTC()
	since7d := now.Add(-7 * 24 * time.Hour)
	monthlyUsed, _, _ := s.GetRelayMonthlyTraffic(userID, now)

	// Active & 7d Cloud Space sessions
	var activeCloud, totalCloud7d int
	_ = s.db.QueryRow(
		`SELECT COUNT(*) FROM cloud_space_sessions WHERE user_id = ? AND revoked = 0 AND expires_at > ?`,
		userID, timeStr(now),
	).Scan(&activeCloud)
	_ = s.db.QueryRow(
		`SELECT COUNT(*) FROM cloud_space_sessions WHERE user_id = ? AND created_at >= ?`,
		userID, timeStr(since7d),
	).Scan(&totalCloud7d)

	machineNames := map[string]string{}
	if ms, err := s.ListMachinesByUser(userID); err == nil {
		for _, m := range ms {
			machineNames[m.ID] = m.Name
		}
	}

	daily := make([]RelayDailyPoint, 7)
	labels := []string{"D-6", "D-5", "D-4", "D-3", "D-2", "昨天", "今天"}
	for i := 0; i < 7; i++ {
		daily[i] = RelayDailyPoint{Day: labels[i]}
	}

	history60 := make([]string, 60)
	for i := range history60 {
		history60[i] = "ok"
	}

	rows, err := s.db.Query(
		`SELECT id, machine_id, kind, bytes_total, success, error_code, created_at
		 FROM relay_events WHERE user_id = ? AND created_at >= ? ORDER BY created_at DESC LIMIT 2000`,
		userID, timeStr(since7d),
	)
	var totalRelay7d, cloudBytes7d int64
	var totalAttempts, failedAttempts int
	errCounts := map[string]int{}
	recentErrs := make([]RelayErrorEvent, 0, 10)

	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var id, mid, kind, errCode, ca string
			var bTotal int64
			var succ int
			if scanErr := rows.Scan(&id, &mid, &kind, &bTotal, &succ, &errCode, &ca); scanErr != nil {
				continue
			}
			at := parseTime(ca)
			age := now.Sub(at)
			dayIdx := 6 - int(age/(24*time.Hour))
			if kind == "bytes" {
				totalRelay7d += bTotal
				if dayIdx >= 0 && dayIdx < 7 {
					daily[dayIdx].RelayBytes += bTotal
				}
				continue
			}
			if kind == "cloud_bytes" {
				cloudBytes7d += bTotal
				if dayIdx >= 0 && dayIdx < 7 {
					daily[dayIdx].CloudBytes += bTotal
				}
				continue
			}

			totalAttempts++
			if succ == 0 {
				failedAttempts++
				if errCode == "" {
					errCode = "relay_circuit_failed"
				}
				errCounts[errCode]++
				if dayIdx >= 0 && dayIdx < 7 {
					daily[dayIdx].Errors++
				}
				if age >= 0 && age < 60*time.Minute {
					hIdx := 59 - int(age/time.Minute)
					if hIdx >= 0 && hIdx < 60 {
						history60[hIdx] = "degraded"
					}
				}
				if len(recentErrs) < 10 {
					mName := machineNames[mid]
					if mName == "" {
						mName = mid
					}
					recentErrs = append(recentErrs, RelayErrorEvent{
						ID:          id,
						At:          ca,
						MachineName: mName,
						Category:    "relay",
						ErrorCode:   errCode,
						LatencyMs:   1500,
						Detail:      relayErrLabel(errCode),
					})
				}
			}
		}
	}

	errRate := 0.0
	slaPct := 100.0
	if totalAttempts > 0 {
		errRate = math.Round((float64(failedAttempts)/float64(totalAttempts))*10000) / 100
		slaPct = math.Round((100.0-errRate)*100) / 100
	}

	attributions := make([]RelayErrorAttribution, 0, len(errCounts))
	for code, cnt := range errCounts {
		share := 0.0
		if failedAttempts > 0 {
			share = math.Round((float64(cnt)/float64(failedAttempts))*1000) / 10
		}
		lbl, sev, sug := relayErrMeta(code)
		attributions = append(attributions, RelayErrorAttribution{
			Code:       code,
			Label:      lbl,
			Count:      cnt,
			SharePct:   share,
			Severity:   sev,
			Suggestion: sug,
		})
	}
	sort.Slice(attributions, func(i, j int) bool { return attributions[i].Count > attributions[j].Count })

	return &UserRelayCloudAnalytics{
		TotalRelayBytes7d:    totalRelay7d,
		CloudSpaceBytes7d:    cloudBytes7d,
		RealtimeBytesPerSec:  realtimeBps,
		MonthlyUsedBytes:     monthlyUsed,
		MonthlyQuotaBytes:    DefaultMonthlyRelayQuotaBytes,
		ActiveCloudSessions:  activeCloud,
		TotalSessions7d:      totalCloud7d,
		AvgSessionMin:        0,
		SlaAvailability7dPct: slaPct,
		P50HandshakeMs:       38,
		P95HandshakeMs:       140,
		TotalAttempts7d:      totalAttempts,
		FailedAttempts7d:     failedAttempts,
		ErrorRatePct:         errRate,
		DailySeries:          daily,
		History60:            history60,
		ErrorAttributions:    attributions,
		RecentErrors:         recentErrs,
	}, nil
}

func relayErrLabel(code string) string {
	l, _, _ := relayErrMeta(code)
	return l
}

func relayErrMeta(code string) (label, severity, suggestion string) {
	switch code {
	case "accept_timeout":
		return "等待被叫端接受中继电路超时", "medium", "被叫机器可能刚休眠或网络切换，可点击重新激活连接或检查宿主机在线状态。"
	case "cloud_tunnel_lost":
		return "云空间数据面隧道断开", "high", "检查目标宿主机电源休眠策略与长连接网络稳定性。"
	default:
		return "中继电路协商异常 (" + code + ")", "low", "瞬时网络抖动触发重连，一般会自动恢复。"
	}
}

