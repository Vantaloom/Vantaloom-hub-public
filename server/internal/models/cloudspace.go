package models

import "time"

// ── Hub 云空间（Cloud Space）数据模型 ──────────────────────────────────────
//
// 设计见主仓 docs/hub-cloud-space-design.md 的「relay-only v1」。三层门：
//  1. 账号级开通（CloudSpaceGrant，仅管理员可授予，默认关）
//  2. 机器级开放（machines.cloud_space_opt_in，机器属主自己点）
//  3. 会话令牌（CloudSpaceSession，一次一机一人、短 TTL、可吊销）
//
// 这些类型只承载 Hub 侧状态；浏览器↔机器的数据面（cloudbridge 隧道）在
// internal/cloudbridge，机器侧客户端在主仓（本版只留接缝）。

// CloudSpaceGrant 是账号级开通记录（管理员授予）。enabled=false 的行保留着是为了
// 审计与「停用」语义——停用不是删行，而是把 enabled 置 0 并吊销活跃会话。
type CloudSpaceGrant struct {
	UserID      string `json:"userId"`
	Enabled     bool   `json:"enabled"`
	MaxSessions int    `json:"maxSessions"`
	// ExpiresAt 为空 = 不过期。
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	GrantedBy string     `json:"grantedBy,omitempty"`
	GrantedAt time.Time  `json:"grantedAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// CloudSpaceGrantView 是管理台列表的一行：开通记录 + 用户名/邮箱 + 活跃会话数。
type CloudSpaceGrantView struct {
	CloudSpaceGrant
	UserName       string `json:"userName"`
	UserEmail      string `json:"userEmail"`
	ActiveSessions int    `json:"activeSessions"`
}

// CloudSpaceSession 是一个活跃的云空间会话。令牌**只存哈希**（token_hash =
// sha256(令牌)），绝不存明文——与 api_keys.key_hash 同纪律。cookie 携带的就是这枚
// 令牌（HttpOnly），URL 里的令牌在落地后被 302 抹掉。
type CloudSpaceSession struct {
	ID         string    `json:"id"`
	UserID     string    `json:"userId"`
	MachineID  string    `json:"machineId"`
	CreatedAt  time.Time `json:"createdAt"`
	ExpiresAt  time.Time `json:"expiresAt"`
	LastSeenAt time.Time `json:"lastSeenAt"`
	Revoked    bool      `json:"revoked"`
	ClientIP   string    `json:"clientIp,omitempty"`
	UserAgent  string    `json:"userAgent,omitempty"`
}

// CloudSpaceAuditEntry 是一条审计（append-only）。对标 0.19.3 给注册加的 [auth] 审计。
type CloudSpaceAuditEntry struct {
	ID            string    `json:"id"`
	At            time.Time `json:"at"`
	ActorID       string    `json:"actorId"`
	Action        string    `json:"action"`
	TargetUser    string    `json:"targetUser,omitempty"`
	TargetMachine string    `json:"targetMachine,omitempty"`
	Detail        string    `json:"detail,omitempty"`
}

// 审计动作常量（与设计 §3.4 的枚举逐字对齐）。
const (
	CloudSpaceActionGrant         = "grant"
	CloudSpaceActionRevokeGrant   = "revoke-grant"
	CloudSpaceActionOptIn         = "opt-in"
	CloudSpaceActionOptOut        = "opt-out"
	CloudSpaceActionSessionOpen   = "session-open"
	CloudSpaceActionSessionRevoke = "session-revoke"
)

// CloudSpaceStatus 是 GET /api/cloud-space/status 的返回：客户端据此决定「开放进
// 云空间」的开关是否可见/可用。未开通时 Enabled=false，开关应隐藏或禁用。
type CloudSpaceStatus struct {
	Enabled        bool       `json:"enabled"`
	MaxSessions    int        `json:"maxSessions"`
	ExpiresAt      *time.Time `json:"expiresAt,omitempty"`
	ActiveSessions int        `json:"activeSessions"`
	// SpaceReady = 这个 Hub 配置了云空间的独立源（HUB_SPACE_HOST）；false 时打不开。
	SpaceReady bool `json:"spaceReady"`
}
