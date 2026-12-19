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
	"github.com/vantaloom/hub/internal/directtls"
	"github.com/vantaloom/hub/internal/edgebridge"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/store"
)

const (
	opsTextSearchKey  = "ops_search_key_sealed"
	searchSealPurpose = "ops-search-key"

	opsTextEdgeSSHKey  = "ops_edge_ssh_key_sealed"
	edgeSSHSealPurpose = "ops-edge-ssh-key"
)

func DeriveSignalingWSSURL(publicURL string) string {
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
	return scheme + "://" + u.Host + "/api/ws/signal"
}

func SeedIngressAndSearchFromEnvIfUnset(st *store.Store, cfg *RuntimeConfig) bool {
	if cfg == nil {
		return false
	}
	changed := false

	if !cfg.Ingress.Initialized {
		if tcpAddr := strings.TrimSpace(os.Getenv("HUB_DIRECT_TCP_ADDR")); tcpAddr != "" && !strings.Contains(tcpAddr, "YOUR_PUBLIC_IP") {
			cfg.Ingress.DirectEnabled = true
			cfg.Ingress.DirectPublicAddr = tcpAddr
		}
		if pubURL := strings.TrimSpace(os.Getenv("HUB_PUBLIC_URL")); pubURL != "" && cfg.PublicURL == "" {
			cfg.PublicURL = strings.TrimRight(pubURL, "/")
		}
		if stuns := strings.TrimSpace(os.Getenv("LOOM_STUN_ADDRS")); stuns != "" {
			cfg.Ingress.StunAddrs = stuns
		}
		if origins := strings.TrimSpace(os.Getenv("HUB_ALLOWED_ORIGINS")); origins != "" {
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

// ApplyIngressToRuntime hot-applies direct TLS listener settings for VMH official gateway and Hub API.
func ApplyIngressToRuntime(ctx context.Context, directSrv *directtls.Server, _ *api.Server, cfg *RuntimeConfig) error {
	if cfg == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if directSrv != nil {
		_, _ = directSrv.EnsureCertificate()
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
			if _, err := directSrv.ReconfigureDirect(ctx, listenSpec, pubAddr); err != nil {
				return fmt.Errorf("启动直连 TLS 监听 (%s) 失败: %w", listenSpec, err)
			}
		} else {
			directSrv.StopDirect()
		}
	}
	return nil
}

func ApplySearchToRuntime(st *store.Store, apiSrv *api.Server, cfg *RuntimeConfig) {
	if apiSrv == nil || cfg == nil {
		return
	}
	key, _ := LoadSealedSearchKey(st)
	apiSrv.SetRuntimeBuiltinSearch(cfg.Search.Endpoint, key)
}

func (s *Server) buildIngressOverviewPayload(cfg RuntimeConfig) map[string]any {
	var spki, keyFile, directBound string
	var directRunning bool
	if s.opts.DirectTLS != nil {
		_, _ = s.opts.DirectTLS.EnsureCertificate()
		spki = s.opts.DirectTLS.SPKIFingerprint()
		keyFile = s.opts.DirectTLS.KeyFilePath()
		directRunning = s.opts.DirectTLS.DirectPublicAddr() != ""
		directBound = s.opts.DirectTLS.DirectBoundAddr()
	}
	return map[string]any{
		"directEnabled":    cfg.Ingress.DirectEnabled,
		"directPublicAddr": cfg.Ingress.DirectPublicAddr,
		"directListenPort": cfg.Ingress.DirectListenPort,
		"directRunning":    directRunning,
		"directBoundAddr":  directBound,
		"effectiveWssUrl":  DeriveSignalingWSSURL(cfg.PublicURL),
		"stunAddrs":        cfg.Ingress.StunAddrs,
		"allowedOrigins":   cfg.Ingress.AllowedOrigins,
		"directSpki":       spki,
		"directKeyFile":    keyFile,
	}
}

// PUT /api/ops/ingress
func (s *Server) handleUpdateIngress(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PublicURL        *string `json:"publicUrl"`
		DirectEnabled    bool    `json:"directEnabled"`
		DirectPublicAddr string  `json:"directPublicAddr"`
		DirectListenPort int     `json:"directListenPort"`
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
		StunAddrs:        req.StunAddrs,
		AllowedOrigins:   req.AllowedOrigins,
	}
	nextCfg.Normalize()
	s.cfgMu.Unlock()

	if err := ApplyIngressToRuntime(s.opts.RuntimeCtx, s.opts.DirectTLS, s.opts.APIServer, &nextCfg); err != nil {
		_ = ApplyIngressToRuntime(s.opts.RuntimeCtx, s.opts.DirectTLS, s.opts.APIServer, &prevCfg)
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
		Detail:    fmt.Sprintf("多源接入已更新 direct=%t(%s)", nextCfg.Ingress.DirectEnabled, nextCfg.Ingress.DirectPublicAddr),
	})
	writeOpsJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"publicUrl": nextCfg.PublicURL,
		"ingress":   s.buildIngressOverviewPayload(nextCfg),
	})
}
