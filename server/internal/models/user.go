package models

import (
	"encoding/json"
	"time"
)

type User struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	IsAdmin      bool      `json:"isAdmin"`
	Disabled     bool      `json:"disabled,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
	// TwoFactorEnabled 只在 /api/auth/me 与管理后台的用户列表里填（见 api/twofactor.go）。
	TwoFactorEnabled bool `json:"twoFactorEnabled,omitempty"`
}

// SecurityLogEntry 记录账号登录、双因素校验、密码修改、封禁与会话吊销等安全事件。
type SecurityLogEntry struct {
	ID        string    `json:"id"`
	UserID    string    `json:"userId"`
	Email     string    `json:"email,omitempty"`
	Event     string    `json:"event"`
	Success   bool      `json:"success"`
	IP        string    `json:"ip"`
	UserAgent string    `json:"userAgent"`
	Detail    string    `json:"detail,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

type AdminStats struct {
	TotalUsers     int `json:"totalUsers"`
	TotalMachines  int `json:"totalMachines"`
	OnlineMachines int `json:"onlineMachines"`
	TotalApiKeys   int `json:"totalApiKeys"`
}

type Machine struct {
	ID     string `json:"id"`
	UserID string `json:"userId"`
	Name   string `json:"name"`
	// HardwareID is the stable device identity used for (user, hardware_id)
	// upsert dedup. Exposed in the OWNER-scoped machines list so a device can
	// recognize its own former registrations (identity-scheme migrations) and
	// clean up the stale rows — it is the user's own device id, never shown
	// for other users' machines.
	HardwareID string  `json:"hardwareId,omitempty"`
	Platform   string  `json:"platform"` // windows, darwin, linux
	Arch       string  `json:"arch"`     // amd64, arm64
	PublicIP   *string `json:"publicIp"`
	LocalIP  string  `json:"localIp"`
	// Status ("online"/"offline") is computed by the API layer from live WS
	// presence — it is NOT a DB column (the stale write-only column was
	// dropped in the 2026-07 network-layer rebuild).
	Status   string `json:"status"`
	Role     string `json:"role"`     // "" = normal runtime machine, "controller" = control-only node (excluded from peer run/proxy targets)
	Isolated bool   `json:"isolated"` // 机器隔离：别人能连它，它连不了别人，也不参与账号级同步（api/isolation.go）
	// CloudSpaceOptIn 是机器是否主动开放进云空间（设计 §4）。默认 false。只在
	// OWNER 作用域的列表里填充（ListMachinesByUser）；管理员全量列表与 peer 列表
	// 不带它（零值 false）。
	CloudSpaceOptIn bool      `json:"cloudSpaceOptIn"`
	LastHeartbeat   time.Time `json:"lastHeartbeat"`
	CreatedAt       time.Time `json:"createdAt"`
	// NetStatus 是机器随心跳上报的连接概况（api/netstatus.go）：三类连接方式可不可用
	// + 此刻每条活连接的路径。不是数据库列，只在在线时由 API 层填充。
	NetStatus json.RawMessage `json:"netStatus,omitempty"`
}

type ApiKey struct {
	ID          string    `json:"id"`
	UserID      string    `json:"userId"`
	Name        string    `json:"name"`
	KeyHash     string    `json:"-"`
	KeyPrefix   string    `json:"keyPrefix"`
	LastUsedAt  *time.Time `json:"lastUsedAt"`
	CreatedAt   time.Time `json:"createdAt"`
}

type DeviceToken struct {
	Token     string    `json:"token"`
	UserID    string    `json:"userId"`
	ExpiresAt time.Time `json:"expiresAt"`
	Used      bool      `json:"used"`
}
