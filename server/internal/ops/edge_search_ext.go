package ops

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/edgebridge"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/netstats"
	"github.com/vantaloom/hub/internal/searchchan"
)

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
	var snap netstats.SummarySnapshot
	if s.opts.NetStats != nil {
		snap = s.opts.NetStats.Snapshot(nil)
	} else {
		snap = netstats.NewTracker().Snapshot(nil)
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
		"relayControls":    0,
		"channels":         snap.Channels,
		"edgeBridge":       s.buildEdgeBridgeOverviewPayload(cfg),
	}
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
