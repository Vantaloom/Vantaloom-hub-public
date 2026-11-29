package ops

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vantaloom/hub/internal/api"
	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/edgebridge"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/netstats"
	"github.com/vantaloom/hub/internal/relay"
	"github.com/vantaloom/hub/internal/signaling"
	"github.com/vantaloom/hub/internal/store"
)

func TestOps_IngressEdgeBridgeSearchAndTrafficAudit(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.New(filepath.Join(tmp, "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	t.Setenv("LOOM_RELAY_WSS_URL", "wss://vanta.example.org/api/loom-relay")
	t.Setenv("HUB_SPACE_HOST", "cloud.example.org")
	t.Setenv("LOOM_RELAY_QUIC_ADDR", "203.0.113.8:7343")
	t.Setenv("LOOM_RELAY_QUIC_ADVERTISE", "off")
	t.Setenv("VANTALOOM_HUB_SEARCH_KEY", "sk-secret-search-key-9999")

	cfgPath := filepath.Join(tmp, "hub-config.json")
	cfg, _, err := LoadOrInitConfig(cfgPath, DefaultConfigOverrides{})
	if err != nil {
		t.Fatal(err)
	}
	if !SeedIngressAndSearchFromEnvIfUnset(st, cfg) {
		t.Fatal("expected SeedIngressAndSearchFromEnvIfUnset to seed from env")
	}
	if cfg.PublicURL != "https://vanta.example.org" || cfg.Ingress.CloudSpaceHost != "cloud.example.org" || cfg.Ingress.AdvertiseQUIC {
		t.Fatalf("unexpected seeded config: %+v", cfg)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tracker := netstats.NewTracker()
	tracker.SetAuditSink(func(event, source, detail string) {
		st.AppendSecurityLog(models.SecurityLogEntry{
			Event:   event,
			Success: false,
			IP:      source,
			Detail:  detail,
		})
	})

	sig := signaling.NewServer()
	relaySrv := relay.NewServer("")
	relaySrv.SetKeyFile(filepath.Join(tmp, "relay-key.pem"))
	relaySrv.SetStatsTracker(tracker)
	relaySrv.SetDirectHandler("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	apiSrv := api.NewServer(st, sig, relaySrv, filepath.Join(tmp, "skills"), filepath.Join(tmp, "plugins"), cfg.Search.Endpoint, "")
	apiSrv.SetStatsTracker(tracker)
	ApplySearchToRuntime(st, apiSrv, cfg)
	if err := ApplyIngressToRuntime(ctx, relaySrv, apiSrv, cfg); err != nil {
		t.Fatalf("ApplyIngressToRuntime: %v", err)
	}

	ebSvc, err := edgebridge.NewService(edgebridge.Options{
		RootDir:       filepath.Join(tmp, "edge-bridge"),
		InitialConfig: cfg.EdgeBridge,
		Stats:         tracker,
	})
	if err != nil {
		t.Fatal(err)
	}

	opsSrv := NewServer(ServerOptions{
		Store:       st,
		APIServer:   apiSrv,
		RelayServer: relaySrv,
		EdgeBridge:  ebSvc,
		NetStats:    tracker,
		RuntimeCtx:  ctx,
		Config:      cfg,
		ConfigPath:  cfgPath,
		MgmtPort:    9800,
	})

	// 初始化 2FA 会话
	rec, setupOut := doOpsReq(t, opsSrv, http.MethodPost, "/api/ops/auth/setup", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("setup failed: %d %v", rec.Code, setupOut)
	}
	secret := setupOut["secret"].(string)
	code, err := auth.TOTPCodeAt(secret, auth.TOTPStep(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	rec, verifyOut := doOpsReq(t, opsSrv, http.MethodPost, "/api/ops/auth/verify-setup", "", map[string]any{"code": code})
	if rec.Code != http.StatusOK {
		t.Fatalf("verify-setup failed: %d %v", rec.Code, verifyOut)
	}
	tok := verifyOut["sessionToken"].(string)

	// 1. 热开启直连 TLS 入口
	directPort := pickFreeLocalPort(t)
	rec, ingOut := doOpsReq(t, opsSrv, http.MethodPut, "/api/ops/ingress", tok, map[string]any{
		"directEnabled":    true,
		"directPublicAddr": "203.0.113.8:443",
		"directListenPort": directPort,
		"cloudSpaceHost":   "space.vanta.example.org",
		"stunAddrs":        DefaultStunAddrs,
		"advertiseQuic":    false,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/ops/ingress failed: %d %v", rec.Code, ingOut)
	}
	defer relaySrv.StopWSSDirect()
	ingMap := ingOut["ingress"].(map[string]any)
	if ingMap["directRunning"] != true || len(ingMap["relaySpki"].(string)) != 64 {
		t.Fatalf("expected directRunning=true and 64-hex relaySpki, got %v", ingMap)
	}

	// 2. 负向测试：香港边缘隧道拒绝 SSH 参数注入
	pemHdr := "-----BEGIN " + "OPENSSH PRIVATE KEY-----"
	pemFtr := "-----END " + "OPENSSH PRIVATE KEY-----"
	rec, _ = doOpsReq(t, opsSrv, http.MethodPut, "/api/ops/edge-bridge", tok, map[string]any{
		"mode":          "managed",
		"jumpTarget":    "-oProxyCommand=calc.exe",
		"privateKeyPem": pemHdr + "\ntest\n" + pemFtr,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for SSH option injection, got %d", rec.Code)
	}

	// 正向保存香港探活配置 + 密封私钥，且 overview 绝不回显私钥明文
	secretPEM := pemHdr + "\nTOP_SECRET_EDGE_KEY_MATERIAL\n" + pemFtr
	rec, ebOut := doOpsReq(t, opsSrv, http.MethodPut, "/api/ops/edge-bridge", tok, map[string]any{
		"mode":          "probe",
		"jumpTarget":    "relay@hk.example.org:22",
		"basePort":      17850,
		"lanes":         4,
		"privateKeyPem": secretPEM,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/ops/edge-bridge probe failed: %d %v", rec.Code, ebOut)
	}

	// 3. 搜索网关热更新与连通测试（本地 mock Tavily 服务）
	mockSearch := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"title":"News 1","url":"https://example.org/1","content":"ok"}]}`))
	}))
	defer mockSearch.Close()

	rec, sOut := doOpsReq(t, opsSrv, http.MethodPut, "/api/ops/search", tok, map[string]any{
		"endpoint": mockSearch.URL,
		"apiKey":   "tvly-live-secret-8888",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/ops/search failed: %d %v", rec.Code, sOut)
	}
	rec, testOut := doOpsReq(t, opsSrv, http.MethodPost, "/api/ops/search/test", tok, map[string]any{})
	if rec.Code != http.StatusOK || testOut["ok"] != true {
		t.Fatalf("POST /api/ops/search/test failed: %d %v", rec.Code, testOut)
	}

	// 4. Overview 绝不泄露任何密钥明文，且包含 traffic 快照
	rec, ov := doOpsReq(t, opsSrv, http.MethodGet, "/api/ops/overview", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/ops/overview failed: %d", rec.Code)
	}
	rawBody := rec.Body.String()
	if strings.Contains(rawBody, "TOP_SECRET_EDGE_KEY_MATERIAL") || strings.Contains(rawBody, "tvly-live-secret-8888") {
		t.Fatalf("overview leaked secret material: %s", rawBody)
	}
	if ov["traffic"] == nil {
		t.Fatalf("expected traffic snapshot in overview")
	}

	// 5. 触发一条渠道异常并验证 category=anomaly 审计筛选
	tracker.RecordAnomaly(netstats.ChanDirectTLS, "net_relay_invalid_token", "198.51.100.42", "WSS 中继升级携带无效令牌")
	rec, secOut := doOpsReq(t, opsSrv, http.MethodGet, "/api/ops/security-logs?category=anomaly", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/ops/security-logs?category=anomaly failed: %d", rec.Code)
	}
	events, _ := secOut["events"].([]any)
	if len(events) == 0 {
		t.Fatalf("expected anomaly event in security-logs?category=anomaly, got 0")
	}
}
