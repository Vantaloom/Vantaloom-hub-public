package models

import "time"

// All monetary values are int64 micro-USD (1 USD = 1_000_000 micro-USD).
// Prices are micro-USD per 1,000,000 tokens.

// UserBalance is a user's prepaid balance in micro-USD.
type UserBalance struct {
	UserID       string    `json:"userId"`
	BalanceMicro int64     `json:"balanceMicro"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// UsageRecord is a single billed LLM request.
type UsageRecord struct {
	ID                string    `json:"id"`
	UserID            string    `json:"userId"`
	ModelID           string    `json:"modelId"`
	Channel           string    `json:"channel"`
	InputTokens       int64     `json:"inputTokens"`
	OutputTokens      int64     `json:"outputTokens"`
	CacheCreateTokens int64     `json:"cacheCreateTokens"`
	CacheReadTokens   int64     `json:"cacheReadTokens"`
	CostMicro         int64     `json:"costMicro"`
	Success           bool      `json:"success"`
	StatusCode        int       `json:"statusCode"`
	LatencyMs         int64     `json:"latencyMs"`
	TTFTMs            int64     `json:"ttftMs,omitempty"`
	ErrorDetail       string    `json:"errorDetail,omitempty"`
	CreatedAt         time.Time `json:"createdAt"`
}

// RedemptionCode is a one-time code. Kind "balance" credits ValueMicro to the
// user's balance; kind "plan" opens / renews the subscription plan PlanID.
type RedemptionCode struct {
	Code       string     `json:"code"`
	Kind       string     `json:"kind"`
	PlanID     string     `json:"planId,omitempty"`
	ValueMicro int64      `json:"valueMicro"`
	Batch      string     `json:"batch"`
	CreatedBy  string     `json:"createdBy"`
	CreatedAt  time.Time  `json:"createdAt"`
	RedeemedBy *string    `json:"redeemedBy"`
	RedeemedAt *time.Time `json:"redeemedAt"`
}

// Redemption code kinds.
const (
	RedemptionKindBalance = "balance"
	RedemptionKindPlan    = "plan"
)

// ExposedModel is a model id surfaced to clients, optionally mapped to one or
// more upstream model refs (multi-upstream → one exposed id).
type ExposedModel struct {
	ID              string    `json:"id"`
	DisplayName     string    `json:"displayName"`
	MaxContext      int64     `json:"maxContext"`
	Enabled         bool      `json:"enabled"`
	UpstreamTargets []string  `json:"upstreamTargets"`
	SortOrder       int       `json:"sortOrder"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// ModelPricingTier is one context-size tier of a model's pricing. A tier applies
// when the request's input/context token count <= CtxThreshold; tiers are ordered
// by TierIndex (lower index = lower threshold), and the highest index acts as the
// catch-all (use a large threshold).
type ModelPricingTier struct {
	ModelID         string `json:"modelId"`
	TierIndex       int    `json:"tierIndex"`
	CtxThreshold    int64  `json:"ctxThreshold"`
	InputPerM       int64  `json:"inputPerM"`
	OutputPerM      int64  `json:"outputPerM"`
	CacheCreatePerM int64  `json:"cacheCreatePerM"`
	CacheReadPerM   int64  `json:"cacheReadPerM"`
}

// TempApiKey is a short-lived API key bound to a user (only the hash is stored).
type TempApiKey struct {
	KeyHash   string    `json:"-"`
	UserID    string    `json:"userId"`
	ExpiresAt time.Time `json:"expiresAt"`
	CreatedAt time.Time `json:"createdAt"`
}

// UsagePoint is a time-bucketed aggregate of usage records.
type UsagePoint struct {
	Time        string `json:"time"`
	CostMicro   int64  `json:"costMicro"`
	Requests    int    `json:"requests"`
	TotalTokens int64  `json:"totalTokens"`
}

// ModelHealth summarizes per-model request success over a window.
type ModelHealth struct {
	ModelID         string  `json:"modelId"`
	Requests        int     `json:"requests"`
	Failures        int     `json:"failures"`
	SuccessRate     float64 `json:"successRate"`
	AvailabilityPct float64 `json:"availabilityPct"`
}

// AdminAnalytics is a global (all-users) usage rollup over a window, broken down
// by model, channel and user. All rows are ordered by CostMicro descending.
type AdminAnalytics struct {
	Totals    AnalyticsTotals   `json:"totals"`
	ByModel   []ModelUsageRow   `json:"byModel"`
	ByChannel []ChannelUsageRow `json:"byChannel"`
	ByUser    []UserUsageRow    `json:"byUser"`
	Daily     []UsagePoint      `json:"daily"`
}

// AnalyticsTotals are the aggregate counters across the whole window.
type AnalyticsTotals struct {
	Requests    int   `json:"requests"`
	Failures    int   `json:"failures"`
	CostMicro   int64 `json:"costMicro"`
	TotalTokens int64 `json:"totalTokens"`
}

// ModelUsageRow is per-model usage within the analytics window.
type ModelUsageRow struct {
	ModelID     string `json:"modelId"`
	Requests    int    `json:"requests"`
	Failures    int    `json:"failures"`
	CostMicro   int64  `json:"costMicro"`
	TotalTokens int64  `json:"totalTokens"`
}

// ChannelUsageRow is per-channel usage within the analytics window.
type ChannelUsageRow struct {
	Channel     string `json:"channel"`
	Requests    int    `json:"requests"`
	Failures    int    `json:"failures"`
	CostMicro   int64  `json:"costMicro"`
	TotalTokens int64  `json:"totalTokens"`
}

// UserUsageRow is per-user usage within the analytics window. UserName is
// resolved from the users table when available.
type UserUsageRow struct {
	UserID      string `json:"userId"`
	UserName    string `json:"userName"`
	Requests    int    `json:"requests"`
	Failures    int    `json:"failures"`
	CostMicro   int64  `json:"costMicro"`
	TotalTokens int64  `json:"totalTokens"`
}
