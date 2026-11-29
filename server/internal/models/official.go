package models

import "time"

// 官方渠道（Vantaloom-hub#3/#4）：Hub 自己的模型路由 + 订阅套餐。
//
// 金额一律 int64 micro-USD（1 USD = 1_000_000）；价格是「micro-USD / 百万 token」。

// OfficialProtocol 是官方供应商的线上协议。Hub 不做协议互转：客户端按模型的协议发，
// Hub 原样转给这个协议的供应商。
const (
	OfficialProtocolOpenAI    = "openai-v1"
	OfficialProtocolResponses = "openai-responses"
	OfficialProtocolAnthropic = "anthropic"
)

// ValidOfficialProtocol 报告 p 是不是三种官方协议之一。
func ValidOfficialProtocol(p string) bool {
	switch p {
	case OfficialProtocolOpenAI, OfficialProtocolResponses, OfficialProtocolAnthropic:
		return true
	}
	return false
}

// OfficialProvider 是一个上游供应商。APIKey 只写不读：出门永远只有 APIKeySet。
type OfficialProvider struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	BaseURL   string    `json:"baseUrl"`
	Protocol  string    `json:"protocol"`
	APIKey    string    `json:"-"`
	APIKeySet bool      `json:"apiKeySet"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// OfficialModel 是一个对客户端公开的官方模型（一个模型对应一个供应商的一个上游模型）。
type OfficialModel struct {
	// ID 是客户端请求里写的模型名（默认 = 上游模型名，可改）。
	ID            string `json:"id"`
	ProviderID    string `json:"providerId"`
	UpstreamModel string `json:"upstreamModel"`
	DisplayName   string `json:"displayName"`
	// ContextK 是上下文长度（千 token）。0 = 未设置。
	ContextK int `json:"contextK"`
	// 四档价格（micro-USD / 百万 token）。
	PriceInputMicro      int64     `json:"priceInputMicro"`
	PriceOutputMicro     int64     `json:"priceOutputMicro"`
	PriceCacheReadMicro  int64     `json:"priceCacheReadMicro"`
	PriceCacheWriteMicro int64     `json:"priceCacheWriteMicro"`
	Enabled              bool      `json:"enabled"`
	SortOrder            int       `json:"sortOrder"`
	CreatedAt            time.Time `json:"createdAt"`
	UpdatedAt            time.Time `json:"updatedAt"`
}

// SubscriptionPlan 是一种订阅套餐（只能兑换，不能购买）。
type SubscriptionPlan struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Quota5hMicro int64  `json:"quota5hMicro"`
	Quota7dMicro int64  `json:"quota7dMicro"`
	// CycleDays 是一次开通 / 续期的完整周期（天）。
	CycleDays int       `json:"cycleDays"`
	Listed    bool      `json:"listed"`
	SortOrder int       `json:"sortOrder"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// UserSubscription 是一个用户当前的订阅（每人最多一条）。
type UserSubscription struct {
	UserID    string    `json:"userId"`
	PlanID    string    `json:"planId"`
	StartedAt time.Time `json:"startedAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	// Win5Start 为零值 = 5 小时窗口还没开始（窗口外的第一次使用才开始计时）。
	Win5Start     time.Time `json:"win5Start"`
	Win5UsedMicro int64     `json:"win5UsedMicro"`
	Win7Start     time.Time `json:"win7Start"`
	Win7UsedMicro int64     `json:"win7UsedMicro"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// QuotaWindow 是一个额度窗口给用户看的样子。
type QuotaWindow struct {
	LimitMicro     int64 `json:"limitMicro"`
	UsedMicro      int64 `json:"usedMicro"`
	RemainingMicro int64 `json:"remainingMicro"`
	// ResetsAt 为 nil = 窗口还没开始（5 小时窗口在下一次使用时开始计时）。
	ResetsAt *time.Time `json:"resetsAt"`
}

// SubscriptionStatus 是「我的订阅」接口的回答。Active=false 时其余字段可能为空。
type SubscriptionStatus struct {
	Active    bool              `json:"active"`
	Plan      *SubscriptionPlan `json:"plan"`
	StartedAt *time.Time        `json:"startedAt"`
	ExpiresAt *time.Time        `json:"expiresAt"`
	Window5h  QuotaWindow       `json:"window5h"`
	Window7d  QuotaWindow       `json:"window7d"`
	// Expired = 有过订阅但已经过期（区分「从没开通」与「过期了」两种提示）。
	Expired bool `json:"expired"`
}

// OfficialJevUpstream 是 jev 官方渠道的一条上游（Vantaloom-hub#7）：以 /systemone 结尾的
// 端点 + 一把密钥。请求在启用的上游之间轮询。APIKey 只写不读。
type OfficialJevUpstream struct {
	ID        string `json:"id"`
	BaseURL   string `json:"baseUrl"`
	APIKey    string `json:"-"`
	APIKeySet bool   `json:"apiKeySet"`
	// KeyHint 是密钥末四位（让管理员认得出是哪一把，不泄露密钥本身）。
	KeyHint   string    `json:"keyHint,omitempty"`
	Enabled   bool      `json:"enabled"`
	SortOrder int       `json:"sortOrder"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// OfficialJevConfig 是 jev 官方渠道的整份配置。jev 只有输入一种 token（没有输出、没有缓存），
// 所以只有一个价格。
type OfficialJevConfig struct {
	// PriceInputMicro 是 micro-USD / 百万输入 token。
	PriceInputMicro int64 `json:"priceInputMicro"`
	// Model 为空 = 不指定，用上游自己的默认模型。
	Model     string                `json:"model"`
	Upstreams []OfficialJevUpstream `json:"upstreams"`
}

// Available 报告有没有能用的上游。
func (c OfficialJevConfig) Available() bool {
	for _, u := range c.Upstreams {
		if u.Enabled && u.APIKeySet && u.BaseURL != "" {
			return true
		}
	}
	return false
}
