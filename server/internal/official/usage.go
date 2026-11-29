// Package official 是 Hub 官方渠道的纯逻辑部分（Vantaloom-hub#3 #6）：用量归一化与
// 计费、从上游响应流里取用量、云端强制系统提示、请求签名会话。HTTP 接线在 api 包。
package official

import (
	"encoding/json"
)

// Usage 与本体 modelroutes.Usage 同口径（照抄，主仓 apps/api/internal/modelroutes/
// runtime.go 的 parseOpenAIUsage / parseResponsesUsage / parseAnthropicUsage）。
//
// PromptTokens 是这次请求**完整的**输入 token 数（含缓存读取与缓存写入）：
//   - OpenAI Chat 的 prompt_tokens、Responses 的 input_tokens 本来就含缓存命中的那部分；
//   - Anthropic 的 input_tokens 不含 cache_read / cache_creation，三者相加才是完整输入。
type Usage struct {
	InputTokens              int64 `json:"inputTokens,omitempty"`
	OutputTokens             int64 `json:"outputTokens,omitempty"`
	TotalTokens              int64 `json:"totalTokens,omitempty"`
	CachedInputTokens        int64 `json:"cachedInputTokens,omitempty"`
	CacheCreationInputTokens int64 `json:"cacheCreationInputTokens,omitempty"`
	ReasoningOutputTokens    int64 `json:"reasoningOutputTokens,omitempty"`
	PromptTokens             int64 `json:"promptTokens,omitempty"`
}

// Billable 是四个**互不重叠**的计费桶。同一批 token 只会落在其中一个桶里。
type Billable struct {
	Uncached   int64 `json:"uncached"`
	CacheRead  int64 `json:"cacheRead"`
	CacheWrite int64 `json:"cacheWrite"`
	Output     int64 `json:"output"`
}

// Billable 把归一化后的用量拆成四个计费桶：非缓存输入 = 完整输入 − 缓存读取 − 缓存写入。
// 推理 token 已经包含在输出里（OpenAI 的 completion_tokens、Anthropic 的 output_tokens
// 都含），不另算。
func (u Usage) Billable() Billable {
	prompt := u.PromptTokens
	if prompt == 0 {
		prompt = u.InputTokens
	}
	uncached := prompt - u.CachedInputTokens - u.CacheCreationInputTokens
	if uncached < 0 {
		uncached = 0
	}
	return Billable{
		Uncached:   uncached,
		CacheRead:  max64(0, u.CachedInputTokens),
		CacheWrite: max64(0, u.CacheCreationInputTokens),
		Output:     max64(0, u.OutputTokens),
	}
}

// Prices 是四档价格（micro-USD / 百万 token）。
type Prices struct {
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
}

// Cost 按四档价格算这次请求的费用（micro-USD，四舍五入一次）。
func Cost(b Billable, p Prices) int64 {
	total := b.Uncached*p.Input + b.CacheRead*p.CacheRead + b.CacheWrite*p.CacheWrite + b.Output*p.Output
	if total <= 0 {
		return 0
	}
	return (total + 500_000) / 1_000_000
}

func parseOpenAIUsage(value any) *Usage {
	payload, _ := value.(map[string]any)
	if payload == nil {
		return nil
	}
	usage := Usage{
		InputTokens:  intFromMap(payload, "prompt_tokens", "input_tokens"),
		OutputTokens: intFromMap(payload, "completion_tokens", "output_tokens"),
		TotalTokens:  intFromMap(payload, "total_tokens"),
	}
	if details, _ := payload["prompt_tokens_details"].(map[string]any); details != nil {
		usage.CachedInputTokens = intFromMap(details, "cached_tokens")
	}
	if details, _ := payload["input_tokens_details"].(map[string]any); details != nil {
		usage.CachedInputTokens = intFromMap(details, "cached_tokens")
	}
	if details, _ := payload["completion_tokens_details"].(map[string]any); details != nil {
		usage.ReasoningOutputTokens = intFromMap(details, "reasoning_tokens")
	}
	if details, _ := payload["output_tokens_details"].(map[string]any); details != nil {
		usage.ReasoningOutputTokens = intFromMap(details, "reasoning_tokens")
	}
	usage.CachedInputTokens = firstPositive(usage.CachedInputTokens, intFromMap(payload, "prompt_cache_hit_tokens"))
	cacheMiss := intFromMap(payload, "prompt_cache_miss_tokens")
	if cacheMiss > 0 && usage.InputTokens > 0 && usage.CachedInputTokens == 0 {
		usage.CachedInputTokens = max64(0, usage.InputTokens-cacheMiss)
	}
	// OpenAI 的 prompt_tokens 已经含缓存命中的那部分，完整输入就是它本身。
	foldExcludedCache(&usage)
	usage.PromptTokens = usage.InputTokens
	return &usage
}

// foldExcludedCache 认出「prompt_tokens 不含缓存命中」的上游，把缓存加回去
// （与本体 modelroutes 同名函数同口径，主仓 #273）。
//
// 按 OpenAI 的口径 cached_tokens 是 prompt_tokens 的子集；但有的中转报的 prompt_tokens
// 只是没命中缓存的新读部分。照原样算，非缓存输入 = prompt − cached 被夹成 0，新读的那部分
// 一个都没计费（minimax-m3.1-flash 实测）。同一个上游还会时含时不含，所以逐条响应判：
//  1. cached_tokens > prompt_tokens —— 子集不可能比全集大；
//  2. total_tokens == prompt + cached + completion —— 总数把缓存另算了一遍。
func foldExcludedCache(usage *Usage) {
	cached := usage.CachedInputTokens
	if cached <= 0 {
		return
	}
	prompt := usage.InputTokens
	exclusive := cached > prompt ||
		(usage.TotalTokens > 0 && usage.TotalTokens == prompt+cached+usage.OutputTokens)
	if !exclusive {
		return
	}
	usage.InputTokens = prompt + cached
	if total := usage.InputTokens + usage.OutputTokens; usage.TotalTokens < total {
		usage.TotalTokens = total
	}
}

func parseResponsesUsage(value any) *Usage {
	payload, _ := value.(map[string]any)
	if payload == nil {
		return nil
	}
	return parseOpenAIUsage(map[string]any{
		"input_tokens":          payload["input_tokens"],
		"output_tokens":         payload["output_tokens"],
		"total_tokens":          payload["total_tokens"],
		"input_tokens_details":  payload["input_tokens_details"],
		"output_tokens_details": payload["output_tokens_details"],
	})
}

func parseAnthropicUsage(value any) *Usage {
	payload, _ := value.(map[string]any)
	if payload == nil {
		return nil
	}
	usage := Usage{
		InputTokens:              intFromMap(payload, "input_tokens"),
		OutputTokens:             intFromMap(payload, "output_tokens"),
		CachedInputTokens:        intFromMap(payload, "cache_read_input_tokens"),
		CacheCreationInputTokens: intFromMap(payload, "cache_creation_input_tokens"),
	}
	// Anthropic 的 input_tokens 不含 cache_read / cache_creation，三者相加才是完整输入。
	usage.PromptTokens = usage.InputTokens + usage.CachedInputTokens + usage.CacheCreationInputTokens
	if usage.PromptTokens > 0 || usage.OutputTokens > 0 {
		usage.TotalTokens = usage.PromptTokens + usage.OutputTokens
	}
	return &usage
}

// mergeUsage 用后到的非零字段覆盖先到的（流里 usage 会分几次给：Anthropic 的
// message_start 给输入、message_delta 给累计输出）。
func mergeUsage(current Usage, next Usage) Usage {
	if next.InputTokens > 0 {
		current.InputTokens = next.InputTokens
	}
	if next.OutputTokens > 0 {
		current.OutputTokens = next.OutputTokens
	}
	if next.TotalTokens > 0 {
		current.TotalTokens = next.TotalTokens
	}
	if next.CachedInputTokens > 0 {
		current.CachedInputTokens = next.CachedInputTokens
	}
	if next.CacheCreationInputTokens > 0 {
		current.CacheCreationInputTokens = next.CacheCreationInputTokens
	}
	if next.ReasoningOutputTokens > 0 {
		current.ReasoningOutputTokens = next.ReasoningOutputTokens
	}
	if next.PromptTokens > 0 {
		current.PromptTokens = next.PromptTokens
	}
	return current
}

func intFromMap(payload map[string]any, keys ...string) int64 {
	if payload == nil {
		return 0
	}
	for _, key := range keys {
		switch value := payload[key].(type) {
		case float64:
			return int64(value)
		case int64:
			return value
		case int:
			return int64(value)
		case json.Number:
			number, _ := value.Int64()
			return number
		}
	}
	return 0
}

func firstPositive(values ...int64) int64 {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}
	return 0
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
