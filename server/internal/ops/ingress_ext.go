package ops

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/vantaloom/hub/internal/api"
	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/edgebridge"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/netstats"
	"github.com/vantaloom/hub/internal/relay"
	"github.com/vantaloom/hub/internal/searchchan"
	"github.com/vantaloom/hub/internal/store"
)

const (
	opsTextSearchKey  = "ops_search_key_sealed"
	searchSealPurpose = "ops-search-key"

	opsTextEdgeSSHKey  = "ops_edge_ssh_key_sealed"
	edgeSSHSealPurpose = "ops-edge-ssh-key"
)

func splitCSV(raw string) []string {
	var out []string
	for _, item := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// DeriveRelayWSSURL 计算实际对外下发的反代 WSS 中继地址：显式填写优先，留空时随 PublicURL 自动推导。
func DeriveRelayWSSURL(publicURL, explicitWSS string) string {
	if explicit := strings.TrimSpace(explicitWSS); explicit != "" {
		return explicit
	}
	pub := strings.TrimSpace(publicURL)
	if pub == "" {
		return ""
	}
	u, err := url.Parse(pub)
	if err != nil || u.Host == "" {
		return ""
	}
	scheme := "wss"
	if strings.EqualFold(u.Scheme, "http") {
		scheme = "ws"
	}
	return scheme + "://" + u.Host + "/api/loom-relay"
}

// SeedIngressAndSearchFromEnvIfUnset 首次启动时把环境变量里的多源接入、云空间域名、搜索网关与外部隧道状态无损导入运行时配置。
func SeedIngressAndSearchFromEnvIfUnset(st *store.Store, cfg *RuntimeConfig) bool {
	if cfg == nil {
		return false
	}
	changed := false

	if !cfg.Ingress.Initialized {
		if tcpAddr := strings.TrimSpace(os.Getenv("LOOM_RELAY_TCP_ADDR")); tcpAddr != "" && !strings.Contains(tcpAddr, "YOUR_PUBLIC_IP") {
			cfg.Ingress.DirectEnabled = true
			cfg.Ingress.DirectPublicAddr = tcpAddr
		}
		if wssURL := strings.TrimSpace(os.Getenv("LOOM_RELAY_WSS_URL")); wssURL != "" && !strings.Contains(wssURL, "example.com") {
			cfg.Ingress.RelayWSSURL = wssURL
			if cfg.PublicURL == "" {
				if u, err := url.Parse(wssURL); err == nil && u.Host != "" {
					pubScheme := "https"
					if strings.EqualFold(u.Scheme, "ws") {
						pubScheme = "http"
					}
					cfg.PublicURL = pubScheme + "://" + u.Host
				}
			}
		}
		if spaceHost := strings.TrimSpace(os.Getenv("HUB_SPACE_HOST")); spaceHost != "" {
			cfg.Ingress.CloudSpaceHost = spaceHost
		}
		if quicAddr := strings.TrimSpace(os.Getenv("LOOM_RELAY_QUIC_ADDR")); quicAddr != "" && !strings.Contains(quicAddr, "YOUR_PUBLIC_IP") {
			cfg.Ingress.RelayQUICAddr = quicAddr
			advRaw := strings.ToLower(strings.TrimSpace(os.Getenv("LOOM_RELAY_QUIC_ADVERTISE")))
			cfg.Ingress.AdvertiseQUIC = advRaw != "off" && advRaw != "0" && advRaw != "false" && advRaw != "no"
		}
		if stuns := strings.TrimSpace(os.Getenv("LOOM_STUN_ADDRS")); stuns != "" {
			cfg.Ingress.StunAddrs = stuns
		}
		if origins := strings.TrimSpace(os.Getenv("LOOM_RELAY_ALLOWED_ORIGINS")); origins != "" {
			cfg.Ingress.AllowedOrigins = origins
		}
		if cfg.EdgeBridge.Mode == edgebridge.ModeOff && edgebridge.DetectExternalProbeOnBoot(cfg.EdgeBridge.BasePort) {
			cfg.EdgeBridge.Mode = edgebridge.ModeProbe
		}
		cfg.Ingress.Initialized = true
		cfg.Ingress.Normalize()
		cfg.EdgeBridge.Normalize()
		changed = true
	}

	if !cfg.Search.Initialized {
		if sURL := strings.TrimSpace(os.Getenv("VANTALOOM_HUB_SEARCH_URL")); sURL != "" {
			cfg.Search.Endpoint = sURL
		}
		if sKey := strings.TrimSpace(os.Getenv("VANTALOOM_HUB_SEARCH_KEY")); sKey != "" && st != nil {
			if sealed, err := auth.SealAppValue(searchSealPurpose, sKey); err == nil {
				_ = st.SetHubText("env-seed", opsTextSearchKey, sealed)
			}
		}
		cfg.Search.Initialized = true
		cfg.Search.Normalize()
		changed = true
	}

	return changed
}

func LoadSealedSearchKey(st *store.Store) (string, bool) {
	if st == nil {
		return "", false
	}
	sealed, ok, err := st.GetHubText(opsTextSearchKey)
	if err != nil || !ok || strings.TrimSpace(sealed) == "" {
		return "", false
	}
	plain, err := auth.OpenAppValue(searchSealPurpose, sealed)
	if err != nil || plain == "" {
		return "", false
	}
	return plain, true
}

func LoadSealedEdgePrivateKey(st *store.Store) string {
	if st == nil {
		return ""
	}
	sealed, ok, err := st.GetHubText(opsTextEdgeSSHKey)
	if err != nil || !ok || strings.TrimSpace(sealed) == "" {
		return ""
	}
	plain, err := auth.OpenAppValue(edgeSSHSealPurpose, sealed)
	if err != nil {
		return ""
	}
	return plain
}

func ValidatePublicHostPort(raw string) (string, int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", 0, errors.New("公网直连坐标不能为空（格式如 203.0.113.10:443）")
	}
	h, pStr, err := net.SplitHostPort(raw)
	if err != nil {
		return "", 0, errors.New("公网直连坐标格式无效，请填写 IP或域名:端口（如 203.0.113.10:443）")
	}
	h = strings.TrimSpace(h)
	p, perr := strconv.Atoi(pStr)
	if h == "" || perr != nil || p < 1 || p > 65535 {
		return "", 0, errors.New("公网直连坐标端口必须在 1 到 65535 之间")
	}
	return net.JoinHostPort(h, strconv.Itoa(p)), p, nil
}

// ApplyIngressToRuntime 将多源接入配置热应用到中继服务与 API 服务（含直连 443 热启停、云空间独立域名、WSS/STUN 坐标）。
func ApplyIngressToRuntime(ctx context.Context, relaySrv *relay.Server, apiSrv *api.Server, cfg *RuntimeConfig) error {
	if cfg == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if relaySrv != nil {
		_, _ = relaySrv.EnsureCertificate()
		relay.SetDynamicAllowedOrigins(splitCSV(cfg.Ingress.AllowedOrigins))
		if cfg.Ingress.DirectEnabled {
			pubAddr, pubPort, err := ValidatePublicHostPort(cfg.Ingress.DirectPublicAddr)
			if err != nil {
				return err
			}
			listenPort := cfg.Ingress.DirectListenPort
			if listenPort <= 0 {
				listenPort = pubPort
			}
			listenSpec := fmt.Sprintf(":%d", listenPort)
			if _, err := relaySrv.ReconfigureWSSDirect(ctx, listenSpec, pubAddr); err != nil {
				return fmt.Errorf("启动直连 TLS 监听 (%s) 失败: %w", listenSpec, err)
			}
		} else {
			relaySrv.StopWSSDirect()
		}
	}

	if apiSrv != nil {
		apiSrv.ConfigureCloudSpaceHost(cfg.Ingress.CloudSpaceHost)
		apiSrv.SetRuntimeOverlayConfig(&api.RuntimeOverlayConfig{
			WSSURL:        DeriveRelayWSSURL(cfg.PublicURL, cfg.Ingress.RelayWSSURL),
			QUICAddr:      cfg.Ingress.RelayQUICAddr,
			StunAddr2:     os.Getenv("LOOM_RELAY_STUN_ADDR"),
			StunAddrs:     splitCSV(cfg.Ingress.StunAddrs),
			AdvertiseQUIC: cfg.Ingress.AdvertiseQUIC,
		})
	}
	return nil
}

// ApplySearchToRuntime 将内置计量搜索网关地址与密封 API Key 热应用到 API 服务。
func ApplySearchToRuntime(st *store.Store, apiSrv *api.Server, cfg *RuntimeConfig) {
	if apiSrv == nil || cfg == nil {
		return
	}
	key, _ := LoadSealedSearchKey(st)
	apiSrv.SetRuntimeBuiltinSearch(cfg.Search.Endpoint, key)
}

func (s *Server) buildIngressOverviewPayload(cfg RuntimeConfig) map[string]any {
	var spki, keyFile, directBound string
	var directRunning, quicRunning bool
	if s.opts.RelayServer != nil {
		_, _ = s.opts.RelayServer.EnsureCertificate()
		spki = s.opts.RelayServer.SPKIFingerprint()
		keyFile = s.opts.RelayServer.KeyFilePath()
		directRunning = s.opts.RelayServer.WSSDirectAddr() != ""
		directBound = s.opts.RelayServer.DirectBoundAddr()
		quicRunning = s.opts.RelayServer.Running()
	}
	return map[string]any{
		"directEnabled":    cfg.Ingress.DirectEnabled,
		"directPublicAddr": cfg.Ingress.DirectPublicAddr,
		"directListenPort": cfg.Ingress.DirectListenPort,
		"directRunning":    directRunning,
		"directBoundAddr":  directBound,
		"relayWssUrl":      cfg.Ingress.RelayWSSURL,
		"effectiveWssUrl":  DeriveRelayWSSURL(cfg.PublicURL, cfg.Ingress.RelayWSSURL),
		"cloudSpaceHost":   cfg.Ingress.CloudSpaceHost,
		"relayQuicAddr":    cfg.Ingress.RelayQUICAddr,
		"quicRunning":      quicRunning,
		"advertiseQuic":    cfg.Ingress.AdvertiseQUIC,
		"stunAddrs":        cfg.Ingress.StunAddrs,
		"allowedOrigins":   cfg.Ingress.AllowedOrigins,
		"relaySpki":        spki,
		"relayKeyFile":     keyFile,
	}
}

func (s *Server) buildEdgeBridgeOverviewPayload(cfg RuntimeConfig) map[string]any {
	var st edgebridge.Status
	if s.opts.EdgeBridge != nil {
		st = s.opts.EdgeBridge.Status()
	} else {
		st = edgebridge.Status{
			Mode:               cfg.EdgeBridge.Mode,
			JumpTarget:         cfg.EdgeBridge.JumpTarget,
			BasePort:           cfg.EdgeBridge.BasePort,
			Lanes:              cfg.EdgeBridge.Lanes,
			HasPrivateKey:      LoadSealedEdgePrivateKey(s.opts.Store) != "",
			CloudflaredCommand: edgebridge.BuildCloudflaredCommand(cfg.EdgeBridge.BasePort, cfg.EdgeBridge.Lanes),
			LaneItems:          []edgebridge.LaneStatus{},
		}
	}
	return map[string]any{
		"mode":               st.Mode,
		"jumpTarget":         st.JumpTarget,
		"basePort":           st.BasePort,
		"lanes":              st.Lanes,
		"knownHostLine":      cfg.EdgeBridge.KnownHostLine,
		"hasPrivateKey":      st.HasPrivateKey,
		"onlineLanes":        st.OnlineLanes,
		"totalRestarts":      st.TotalRestarts,
		"cloudflaredReady":   st.CloudflaredReady,
		"cloudflaredCommand": st.CloudflaredCommand,
		"checkedAt":          st.CheckedAt,
		"laneItems":          st.LaneItems,
	}
}

func (s *Server) buildSearchOverviewPayload(cfg RuntimeConfig) map[string]any {
	key, hasKey := LoadSealedSearchKey(s.opts.Store)
	hint := ""
	if hasKey {
		hint = searchchan.KeyHint(key)
	}
	return map[string]any{
		"endpoint":  cfg.Search.Endpoint,
		"hasApiKey": hasKey,
		"keyHint":   hint,
	}
}

func (s *Server) buildTrafficOverviewPayload(cfg RuntimeConfig) map[string]any {
	var ctrlMap map[string]int64
	var relayControlsTotal int
	if s.opts.RelayServer != nil {
		ctrlMap = s.opts.RelayServer.ControlBreakdown()
		relayControlsTotal = s.opts.RelayServer.ActiveControlCount()
	}
	var snap netstats.SummarySnapshot
	if s.opts.NetStats != nil {
		snap = s.opts.NetStats.Snapshot(ctrlMap)
	} else {
		snap = netstats.NewTracker().Snapshot(ctrlMap)
	}
	var sigOnline, cloudTunnels int
	if s.opts.APIServer != nil {
		sigOnline, cloudTunnels = s.opts.APIServer.LiveEndpointCounts()
	}
	return map[string]any{
		"capturedAt":       snap.CapturedAt,
		"totalActiveConns": snap.TotalActiveConn,
		"totalRxBps":       snap.TotalRxBps,
		"totalTxBps":       snap.TotalTxBps,
		"totalBps":         snap.TotalBps,
		"totalBytes":       snap.TotalBytes,
		"totalErrors":      snap.TotalErrors,
		"signalingOnline":  sigOnline,
		"cloudTunnels":     cloudTunnels,
		"relayControls":    relayControlsTotal,
		"channels":         snap.Channels,
		"edgeBridge":       s.buildEdgeBridgeOverviewPayload(cfg),
	}
}

// PUT /api/ops/ingress
func (s *Server) handleUpdateIngress(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PublicURL        *string `json:"publicUrl"`
		DirectEnabled    bool    `json:"directEnabled"`
		DirectPublicAddr string  `json:"directPublicAddr"`
		DirectListenPort int     `json:"directListenPort"`
		RelayWSSURL      string  `json:"relayWssUrl"`
		CloudSpaceHost   string  `json:"cloudSpaceHost"`
		RelayQUICAddr    string  `json:"relayQuicAddr"`
		AdvertiseQUIC    bool    `json:"advertiseQuic"`
		StunAddrs        string  `json:"stunAddrs"`
		AllowedOrigins   string  `json:"allowedOrigins"`
	}
	if err := decodeOpsJSON(r, &req); err != nil {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体格式无效"})
		return
	}

	if req.DirectEnabled {
		pubNorm, pubPort, err := ValidatePublicHostPort(req.DirectPublicAddr)
		if err != nil {
			writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		req.DirectPublicAddr = pubNorm
		effPort := req.DirectListenPort
		if effPort <= 0 {
			effPort = pubPort
		}
		if effPort == s.opts.MgmtPort {
			writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "直连监听端口不能与本机内部运维端口相同"})
			return
		}
	}
	if wss := strings.TrimSpace(req.RelayWSSURL); wss != "" {
		u, err := url.Parse(wss)
		if err != nil || (u.Scheme != "wss" && u.Scheme != "ws") || u.Host == "" {
			writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "反代 WSS 中继地址必须以 wss:// 或 ws:// 开头"})
			return
		}
	}
	if sh := strings.TrimSpace(req.CloudSpaceHost); sh != "" && strings.ContainsAny(sh, "/ ?#\\") {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "云空间独立源请只填写域名（如 cloud.example.com），不要带 http:// 或路径"})
		return
	}

	s.cfgMu.Lock()
	prevCfg := *s.opts.Config
	nextCfg := prevCfg
	if req.PublicURL != nil {
		nextCfg.PublicURL = strings.TrimRight(strings.TrimSpace(*req.PublicURL), "/")
	}
	nextCfg.Ingress = RuntimeIngressConfig{
		Initialized:      true,
		DirectEnabled:    req.DirectEnabled,
		DirectPublicAddr: req.DirectPublicAddr,
		DirectListenPort: req.DirectListenPort,
		RelayWSSURL:      req.RelayWSSURL,
		CloudSpaceHost:   req.CloudSpaceHost,
		RelayQUICAddr:    req.RelayQUICAddr,
		AdvertiseQUIC:    req.AdvertiseQUIC,
		StunAddrs:        req.StunAddrs,
		AllowedOrigins:   req.AllowedOrigins,
	}
	nextCfg.Normalize()
	s.cfgMu.Unlock()

	if err := ApplyIngressToRuntime(s.opts.RuntimeCtx, s.opts.RelayServer, s.opts.APIServer, &nextCfg); err != nil {
		_ = ApplyIngressToRuntime(s.opts.RuntimeCtx, s.opts.RelayServer, s.opts.APIServer, &prevCfg)
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	s.cfgMu.Lock()
	*s.opts.Config = nextCfg
	s.cfgMu.Unlock()
	_ = SaveConfig(s.opts.ConfigPath, &nextCfg)

	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		Event:     "ops_ingress_updated",
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    fmt.Sprintf("多源接入已更新 direct=%t(%s) space=%s quicAdv=%t", nextCfg.Ingress.DirectEnabled, nextCfg.Ingress.DirectPublicAddr, nextCfg.Ingress.CloudSpaceHost, nextCfg.Ingress.AdvertiseQUIC),
	})
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"publicUrl": nextCfg.PublicURL,
		"ingress":   s.buildIngressOverviewPayload(nextCfg),
	})
}

// PUT /api/ops/edge-bridge
func (s *Server) handleUpdateEdgeBridge(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode            string  `json:"mode"`
		JumpTarget      string  `json:"jumpTarget"`
		BasePort        int     `json:"basePort"`
		Lanes           int     `json:"lanes"`
		KnownHostLine   string  `json:"knownHostLine"`
		PrivateKeyPEM   *string `json:"privateKeyPem"`
		ClearPrivateKey bool    `json:"clearPrivateKey"`
	}
	if err := decodeOpsJSON(r, &req); err != nil {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体格式无效"})
		return
	}

	nextBridge := edgebridge.Config{
		Mode:          req.Mode,
		JumpTarget:    req.JumpTarget,
		BasePort:      req.BasePort,
		Lanes:         req.Lanes,
		KnownHostLine: req.KnownHostLine,
	}
	nextBridge.Normalize()

	var keyUpdate *string
	if req.ClearPrivateKey {
		empty := ""
		keyUpdate = &empty
	} else if req.PrivateKeyPEM != nil && strings.TrimSpace(*req.PrivateKeyPEM) != "" {
		trimmed := strings.TrimSpace(*req.PrivateKeyPEM)
		keyUpdate = &trimmed
	}

	if s.opts.EdgeBridge != nil {
		if err := s.opts.EdgeBridge.UpdateConfig(nextBridge, keyUpdate); err != nil {
			writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	} else if nextBridge.Mode == edgebridge.ModeManaged {
		if _, _, err := edgebridge.ParseJumpTarget(nextBridge.JumpTarget); err != nil {
			writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}

	if keyUpdate != nil {
		if *keyUpdate == "" {
			_ = s.opts.Store.SetHubText("ops-edge", opsTextEdgeSSHKey, "")
		} else {
			sealed, err := auth.SealAppValue(edgeSSHSealPurpose, *keyUpdate)
			if err != nil {
				writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "加密保存 SSH 私钥失败"})
				return
			}
			if err := s.opts.Store.SetHubText("ops-edge", opsTextEdgeSSHKey, sealed); err != nil {
				writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "写入 SSH 私钥失败"})
				return
			}
		}
	}

	s.cfgMu.Lock()
	s.opts.Config.EdgeBridge = nextBridge
	cfgCopy := *s.opts.Config
	s.cfgMu.Unlock()
	_ = SaveConfig(s.opts.ConfigPath, &cfgCopy)

	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		Event:     "ops_edge_bridge_updated",
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    fmt.Sprintf("香港/境外边缘隧道模式=%s lanes=%d basePort=%d", nextBridge.Mode, nextBridge.Lanes, nextBridge.BasePort),
	})
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"status":     "ok",
		"edgeBridge": s.buildEdgeBridgeOverviewPayload(cfgCopy),
	})
}

// PUT /api/ops/search
func (s *Server) handleUpdateSearch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Endpoint string  `json:"endpoint"`
		APIKey   *string `json:"apiKey"`
		ClearKey bool    `json:"clearKey"`
	}
	if err := decodeOpsJSON(r, &req); err != nil {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "请求体格式无效"})
		return
	}
	ep := strings.TrimSpace(req.Endpoint)
	if ep == "" {
		ep = DefaultSearchEndpoint
	}
	u, err := url.Parse(ep)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		writeOpsJSON(w, http.StatusBadRequest, map[string]string{"error": "搜索接口地址必须是合法的 http(s):// URL"})
		return
	}

	if req.ClearKey {
		_ = s.opts.Store.SetHubText("ops-search", opsTextSearchKey, "")
	} else if req.APIKey != nil && strings.TrimSpace(*req.APIKey) != "" {
		sealed, serr := auth.SealAppValue(searchSealPurpose, strings.TrimSpace(*req.APIKey))
		if serr != nil {
			writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "加密保存搜索密钥失败"})
			return
		}
		if err := s.opts.Store.SetHubText("ops-search", opsTextSearchKey, sealed); err != nil {
			writeOpsJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存搜索密钥失败"})
			return
		}
	}

	s.cfgMu.Lock()
	s.opts.Config.Search = RuntimeSearchConfig{
		Initialized: true,
		Endpoint:    ep,
	}
	cfgCopy := *s.opts.Config
	s.cfgMu.Unlock()
	_ = SaveConfig(s.opts.ConfigPath, &cfgCopy)

	ApplySearchToRuntime(s.opts.Store, s.opts.APIServer, &cfgCopy)

	s.opts.Store.AppendSecurityLog(models.SecurityLogEntry{
		Event:     "ops_search_updated",
		Success:   true,
		IP:        "127.0.0.1",
		UserAgent: r.UserAgent(),
		Detail:    "内置计量搜索网关已更新 endpoint=" + ep,
	})
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"search": s.buildSearchOverviewPayload(cfgCopy),
	})
}

// POST /api/ops/search/test
func (s *Server) handleTestSearch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Endpoint string `json:"endpoint"`
		APIKey   string `json:"apiKey"`
	}
	_ = decodeOpsJSON(r, &req)

	s.cfgMu.RLock()
	ep := s.opts.Config.Search.Endpoint
	s.cfgMu.RUnlock()
	if strings.TrimSpace(req.Endpoint) != "" {
		ep = strings.TrimSpace(req.Endpoint)
	}
	key := strings.TrimSpace(req.APIKey)
	if key == "" {
		key, _ = LoadSealedSearchKey(s.opts.Store)
	}
	if s.opts.APIServer == nil {
		writeOpsJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "API 服务未挂载"})
		return
	}

	count, latMs, err := s.opts.APIServer.ProbeBuiltinSearch(r.Context(), ep, key)
	if err != nil {
		writeOpsJSON(w, http.StatusBadRequest, map[string]any{
			"ok":        false,
			"latencyMs": latMs,
			"error":     "搜索网关连通测试失败: " + err.Error(),
		})
		return
	}
	if count == 0 {
		writeOpsJSON(w, http.StatusBadRequest, map[string]any{
			"ok":        false,
			"latencyMs": latMs,
			"error":     "请求到达上游但返回 0 条结果，请核对接口地址与密钥",
		})
		return
	}
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"count":     count,
		"latencyMs": latMs,
	})
}

// GET /api/ops/traffic
func (s *Server) handleTraffic(w http.ResponseWriter, r *http.Request) {
	s.cfgMu.RLock()
	cfgCopy := *s.opts.Config
	s.cfgMu.RUnlock()
	writeOpsJSON(w, http.StatusOK, s.buildTrafficOverviewPayload(cfgCopy))
}
