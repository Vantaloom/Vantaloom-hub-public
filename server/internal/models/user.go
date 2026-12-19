package models

import (
	"encoding/json"
	"time"
)

type User struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	Email            string    `json:"email"`
	PasswordHash     string    `json:"-"`
	IsAdmin          bool      `json:"isAdmin"`
	Disabled         bool      `json:"disabled,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
	TwoFactorEnabled bool      `json:"twoFactorEnabled,omitempty"`
}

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
	ID                 string          `json:"id"`
	UserID             string          `json:"userId"`
	Name               string          `json:"name"`
	HardwareID         string          `json:"hardwareId,omitempty"`
	Platform           string          `json:"platform"`
	Arch               string          `json:"arch"`
	PublicIP           *string         `json:"publicIp"`
	LocalIP            string          `json:"localIp"`
	OverlayFingerprint string          `json:"overlayFingerprint,omitempty"`
	Status             string          `json:"status"`
	Role               string          `json:"role"`
	LastHeartbeat      time.Time       `json:"lastHeartbeat"`
	CreatedAt          time.Time       `json:"createdAt"`
	NetStatus          json.RawMessage `json:"netStatus,omitempty"`
}

type ApiKey struct {
	ID         string     `json:"id"`
	UserID     string     `json:"userId"`
	Name       string     `json:"name"`
	KeyHash    string     `json:"-"`
	KeyPrefix  string     `json:"keyPrefix"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type DeviceToken struct {
	Token     string    `json:"token"`
	UserID    string    `json:"userId"`
	ExpiresAt time.Time `json:"expiresAt"`
	Used      bool      `json:"used"`
}
