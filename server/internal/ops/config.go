package ops

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/vantaloom/hub/internal/edgebridge"
	"github.com/vantaloom/hub/internal/npmmirror"
)

const (
	// DefaultOpsPort 是 CLI 不带端口参数启动时默认监听的本机内部管理端口（127.0.0.1:9800）。
	DefaultOpsPort = 9800
	// DefaultPublicPort 是对外 Hub 服务默认端口（0.0.0.0:6050，可在内部管理页热修改）。
	DefaultPublicPort = 6050
	// DefaultPublicHost 默认监听所有网卡（对外服务）。
	DefaultPublicHost = "0.0.0.0"
	// DefaultStunAddrs 默认内置经线上验证的高可用国内外公共 STUN 观测点，开箱支持 P2P 打洞。
	DefaultStunAddrs = "stun.miwifi.com:3478, stun.cloudflare.com:3478, stun.chat.bilibili.com:3478"
	// DefaultSearchEndpoint 是内置计量搜索网关的默认 Tavily 兼容上游地址。
	DefaultSearchEndpoint = "https://grok.2capi.com/v1/search"
)

// RuntimeIngressConfig 描述多源连入（公网 443 直连、CF/反代 WSS、云空间独立域名、P2P STUN 与 QUIC 坐标策略）。
type RuntimeIngressConfig struct {
	Initialized      bool   `json:"initialized,omitempty"`
	DirectEnabled    bool   `json:"directEnabled"`
	DirectPublicAddr string `json:"directPublicAddr,omitempty"` // 如 203.0.113.10:443
	DirectListenPort int    `json:"directListenPort,omitempty"` // 0 = 自动取 DirectPublicAddr 端口
	RelayWSSURL      string `json:"relayWssUrl,omitempty"`      // 留空时可随 PublicURL 自动推导 wss://<host>/api/loom-relay
	CloudSpaceHost   string `json:"cloudSpaceHost,omitempty"`   // 如 cloud.example.com
	RelayQUICAddr    string `json:"relayQuicAddr,omitempty"`    // 如 203.0.113.10:7343
	AdvertiseQUIC    bool   `json:"advertiseQuic"`              // 默认 false（云安全组未放通 UDP 时不让客户端白试）
	StunAddrs        string `json:"stunAddrs,omitempty"`
	AllowedOrigins   string `json:"allowedOrigins,omitempty"`
}

func (g *RuntimeIngressConfig) Normalize() {
	g.DirectPublicAddr = strings.TrimSpace(g.DirectPublicAddr)
	if g.DirectListenPort < 0 || g.DirectListenPort > 65535 {
		g.DirectListenPort = 0
	}
	g.RelayWSSURL = strings.TrimSpace(g.RelayWSSURL)
	g.CloudSpaceHost = strings.ToLower(strings.TrimSpace(g.CloudSpaceHost))
	g.RelayQUICAddr = strings.TrimSpace(g.RelayQUICAddr)
	g.StunAddrs = strings.TrimSpace(g.StunAddrs)
	if g.StunAddrs == "" {
		g.StunAddrs = DefaultStunAddrs
	}
	g.AllowedOrigins = strings.TrimSpace(g.AllowedOrigins)
}

// RuntimeSearchConfig 描述内置计量搜索网关（POST /api/search）的上游地址配置（API Key 单独 AES-GCM 密封入库）。
type RuntimeSearchConfig struct {
	Initialized bool   `json:"initialized,omitempty"`
	Endpoint    string `json:"endpoint,omitempty"`
}

func (sc *RuntimeSearchConfig) Normalize() {
	sc.Endpoint = strings.TrimSpace(sc.Endpoint)
	if sc.Endpoint == "" {
		sc.Endpoint = DefaultSearchEndpoint
	}
}

// RuntimeSMTPConfig 描述可在内网运维台配置并热生效的内置发信参数（授权码单独 AES-GCM 密封存于数据库，不写明文 JSON）。
type RuntimeSMTPConfig struct {
	Enabled        bool   `json:"enabled"`
	Host           string `json:"host,omitempty"`
	Port           int    `json:"port,omitempty"`
	Username       string `json:"username,omitempty"`
	From           string `json:"from,omitempty"`
	FromName       string `json:"fromName,omitempty"`
	TLSMode        string `json:"tlsMode,omitempty"` // "auto" | "tls" | "starttls"
	DailyMailLimit int    `json:"dailyMailLimit,omitempty"`
	AllowedDomains string `json:"allowedDomains,omitempty"`
}

func (s *RuntimeSMTPConfig) Normalize() {
	s.Host = strings.TrimSpace(s.Host)
	if s.Port <= 0 || s.Port > 65535 {
		s.Port = 465
	}
	s.Username = strings.TrimSpace(s.Username)
	s.From = strings.TrimSpace(s.From)
	s.FromName = strings.TrimSpace(s.FromName)
	if s.FromName == "" {
		s.FromName = "Vantaloom"
	}
	switch strings.ToLower(strings.TrimSpace(s.TLSMode)) {
	case "tls", "starttls", "auto":
		s.TLSMode = strings.ToLower(strings.TrimSpace(s.TLSMode))
	default:
		s.TLSMode = "auto"
	}
	if s.DailyMailLimit <= 0 {
		s.DailyMailLimit = 300
	}
	if s.DailyMailLimit > 100000 {
		s.DailyMailLimit = 100000
	}
	s.AllowedDomains = strings.TrimSpace(s.AllowedDomains)
}

// RuntimeConfig 持久化保存在 <dataDir>/hub-config.json，支持内部运维页热修改并跨重启保留。
type RuntimeConfig struct {
	PublicHost       string               `json:"publicHost"`
	PublicPort       int                  `json:"publicPort"`
	PublicURL        string               `json:"publicUrl,omitempty"`
	VerifyEmail      bool                 `json:"verifyEmail"`
	RegistrationOpen bool                 `json:"registrationOpen"`
	MirrorURL        string               `json:"mirrorUrl,omitempty"`
	Ingress          RuntimeIngressConfig `json:"ingress"`
	EdgeBridge       edgebridge.Config    `json:"edgeBridge"`
	Search           RuntimeSearchConfig  `json:"search"`
	SMTP             RuntimeSMTPConfig    `json:"smtp"`
	NpmMirror        npmmirror.Config     `json:"npmMirror"`
}

func DefaultRuntimeConfig() RuntimeConfig {
	cfg := RuntimeConfig{
		PublicHost:       DefaultPublicHost,
		PublicPort:       DefaultPublicPort,
		VerifyEmail:      false,
		RegistrationOpen: true,
		EdgeBridge:       edgebridge.DefaultConfig(), // 默认关闭 (Mode: "off")
		NpmMirror:        npmmirror.DefaultConfig(),  // 默认关闭 (Enabled: false)
	}
	cfg.Ingress.Normalize()
	cfg.EdgeBridge.Normalize()
	cfg.Search.Normalize()
	cfg.SMTP.Normalize()
	return cfg
}

func (c *RuntimeConfig) Normalize() {
	c.PublicHost = strings.TrimSpace(c.PublicHost)
	if c.PublicHost == "" {
		c.PublicHost = DefaultPublicHost
	}
	if c.PublicPort <= 0 || c.PublicPort > 65535 {
		c.PublicPort = DefaultPublicPort
	}
	c.PublicURL = strings.TrimRight(strings.TrimSpace(c.PublicURL), "/")
	c.MirrorURL = strings.TrimSpace(c.MirrorURL)
	c.Ingress.Normalize()
	c.EdgeBridge.Normalize()
	c.Search.Normalize()
	c.SMTP.Normalize()
	c.NpmMirror.Normalize()
}

// LoadOrInitConfig 读取运行配置；首次启动不存在时写入默认配置并返回 existed=false。
func LoadOrInitConfig(configPath string, fallback DefaultConfigOverrides) (*RuntimeConfig, bool, error) {
	if raw, err := os.ReadFile(configPath); err == nil {
		cfg := DefaultRuntimeConfig()
		if jerr := json.Unmarshal(raw, &cfg); jerr == nil {
			cfg.Normalize()
			return &cfg, true, nil
		}
	}

	cfg := DefaultRuntimeConfig()
	if fallback.PublicHost != "" {
		cfg.PublicHost = fallback.PublicHost
	}
	if fallback.PublicPort > 0 {
		cfg.PublicPort = fallback.PublicPort
	}
	if fallback.VerifyEmailSet {
		cfg.VerifyEmail = fallback.VerifyEmail
	}
	cfg.Normalize()
	if configPath != "" {
		_ = SaveConfig(configPath, &cfg)
	}
	return &cfg, false, nil
}

type DefaultConfigOverrides struct {
	PublicHost     string
	PublicPort     int
	VerifyEmail    bool
	VerifyEmailSet bool
}

// SaveConfig 原子落盘运行配置（0600 权限）。
func SaveConfig(configPath string, cfg *RuntimeConfig) error {
	if configPath == "" || cfg == nil {
		return nil
	}
	cfg.Normalize()
	if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := configPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, configPath)
}
