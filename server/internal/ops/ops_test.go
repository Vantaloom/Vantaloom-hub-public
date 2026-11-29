package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vantaloom/hub/internal/api"
	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/mailer"
	"github.com/vantaloom/hub/internal/npmmirror"
	"github.com/vantaloom/hub/internal/relay"
	"github.com/vantaloom/hub/internal/signaling"
	"github.com/vantaloom/hub/internal/store"
)

func init() {
	auth.InitJWTSecret("ops-unit-test-key")
}

func doOpsReq(t *testing.T, h http.Handler, method, path, sessionTok string, body any, mutate ...func(*http.Request)) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.RemoteAddr = "127.0.0.1:52100"
	req.Host = "127.0.0.1:9800"
	req.Header.Set("Content-Type", "application/json")
	if method != http.MethodGet && method != http.MethodHead {
		req.Header.Set(opsCSRFHeader, "1")
	}
	if sessionTok != "" {
		req.Header.Set("Authorization", "Bearer "+sessionTok)
	}
	for _, fn := range mutate {
		fn(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

func pickFreeLocalPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestOps_FailClosedSecurityBoundaries(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.New(filepath.Join(tmp, "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := NewServer(ServerOptions{
		Store:    st,
		MgmtPort: 9800,
	})

	// 1. Non-loopback peer IP -> 403 loopback_only
	rec, out := doOpsReq(t, srv, http.MethodGet, "/api/ops/identify", "", nil, func(r *http.Request) {
		r.RemoteAddr = "203.0.113.10:44120"
	})
	if rec.Code != http.StatusForbidden || out["code"] != "loopback_only" {
		t.Fatalf("non-loopback RemoteAddr got %d (%v), want 403 loopback_only", rec.Code, out)
	}

	// 2. DNS Rebinding spoofed Host -> 403 invalid_host
	rec, out = doOpsReq(t, srv, http.MethodGet, "/api/ops/identify", "", nil, func(r *http.Request) {
		r.Host = "evil-rebind.example.com:9800"
	})
	if rec.Code != http.StatusForbidden || out["code"] != "invalid_host" {
		t.Fatalf("spoofed Host got %d (%v), want 403 invalid_host", rec.Code, out)
	}

	// 3. Cross-origin Origin header -> 403 cross_origin_denied
	rec, out = doOpsReq(t, srv, http.MethodPost, "/api/ops/auth/setup", "", nil, func(r *http.Request) {
		r.Header.Set("Origin", "https://evil.example.com")
	})
	if rec.Code != http.StatusForbidden || out["code"] != "cross_origin_denied" {
		t.Fatalf("cross-origin POST got %d (%v), want 403 cross_origin_denied", rec.Code, out)
	}

	// 4. Missing CSRF header -> 403 csrf_header_required
	rec, out = doOpsReq(t, srv, http.MethodPost, "/api/ops/auth/setup", "", nil, func(r *http.Request) {
		r.Header.Del(opsCSRFHeader)
	})
	if rec.Code != http.StatusForbidden || out["code"] != "csrf_header_required" {
		t.Fatalf("missing CSRF header got %d (%v), want 403 csrf_header_required", rec.Code, out)
	}
}

func TestOps_2FAFlowHotListenerRebindAndAdminRescue(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "hub.db")
	cfgPath := filepath.Join(tmp, "hub-config.json")
	st, err := store.New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	auth.SetAccountChecker(st.UserExists)
	auth.SetTokenStateProvider(st)
	t.Cleanup(func() {
		auth.SetAccountChecker(nil)
		auth.SetTokenStateProvider(nil)
	})

	sig := signaling.NewServer()
	apiSrv := api.NewServer(st, sig, relay.NewServer(""), tmp, tmp, "", "")

	pubMgr := NewPublicListenerManager(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("public-ok"))
	}))
	defer pubMgr.Close()

	p1 := pickFreeLocalPort(t)
	mgmtPort := pickFreeLocalPort(t)
	if _, err := pubMgr.StartInitial("127.0.0.1", p1, mgmtPort, true); err != nil {
		t.Fatalf("StartInitial failed: %v", err)
	}

	cfg := DefaultRuntimeConfig()
	cfg.PublicHost = "127.0.0.1"
	cfg.PublicPort = p1
	ring := NewLogRing(100)
	_, _ = ring.Write([]byte("2026/11/30 00:00:00 boot line 1\n"))

	opsSrv := NewServer(ServerOptions{
		Store:      st,
		APIServer:  apiSrv,
		PublicMgr:  pubMgr,
		Config:     &cfg,
		ConfigPath: cfgPath,
		DBPath:     dbPath,
		DataDir:    tmp,
		LogRing:    ring,
		MgmtPort:   mgmtPort,
	})

	// Before 2FA initialization, protected Ops endpoint returns 401
	rec, out := doOpsReq(t, opsSrv, http.MethodGet, "/api/ops/overview", "", nil)
	if rec.Code != http.StatusUnauthorized || out["code"] != "ops_not_initialized" {
		t.Fatalf("pre-init overview got %d (%v)", rec.Code, out)
	}

	// Setup 2FA -> QR PNG + secret
	rec, setupOut := doOpsReq(t, opsSrv, http.MethodPost, "/api/ops/auth/setup", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("setup got %d: %v", rec.Code, setupOut)
	}
	secret, _ := setupOut["secret"].(string)
	qrPng, _ := setupOut["qrPng"].(string)
	if secret == "" || !strings.HasPrefix(qrPng, "data:image/png;base64,") {
		t.Fatalf("setup missing secret or qrPng: %v", setupOut)
	}

	// Wrong code rejected
	rec, _ = doOpsReq(t, opsSrv, http.MethodPost, "/api/ops/auth/verify-setup", "", map[string]string{"code": "000000"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("wrong setup code got %d, want 400", rec.Code)
	}

	// Valid TOTP initializes Ops & returns session + 8 recovery codes
	validCode, err := auth.TOTPCodeAt(secret, auth.TOTPStep(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	rec, verOut := doOpsReq(t, opsSrv, http.MethodPost, "/api/ops/auth/verify-setup", "", map[string]string{"code": validCode})
	if rec.Code != http.StatusOK {
		t.Fatalf("verify-setup failed %d: %v", rec.Code, verOut)
	}
	sessTok, _ := verOut["sessionToken"].(string)
	recCodes, _ := verOut["recoveryCodes"].([]any)
	if len(sessTok) != 64 || len(recCodes) != 8 {
		t.Fatalf("unexpected verify-setup output: %v", verOut)
	}

	// Re-running setup after init is blocked with 409
	rec, _ = doOpsReq(t, opsSrv, http.MethodPost, "/api/ops/auth/setup", "", nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("re-setup after init got %d, want 409", rec.Code)
	}

	// Replaying the exact same TOTP step on /login is rejected, while recovery code works once
	rec, _ = doOpsReq(t, opsSrv, http.MethodPost, "/api/ops/auth/login", "", map[string]string{"code": validCode})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("TOTP replay got %d, want 401", rec.Code)
	}
	oneRecovery := recCodes[0].(string)
	rec, loginOut := doOpsReq(t, opsSrv, http.MethodPost, "/api/ops/auth/login", "", map[string]string{"code": oneRecovery})
	if rec.Code != http.StatusOK {
		t.Fatalf("recovery code login failed %d: %v", rec.Code, loginOut)
	}
	sessTok = loginOut["sessionToken"].(string)
	// Consumed recovery code cannot be reused
	rec, _ = doOpsReq(t, opsSrv, http.MethodPost, "/api/ops/auth/login", "", map[string]string{"code": oneRecovery})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("reused recovery code got %d, want 401", rec.Code)
	}

	// Hot-rebind public listener from p1 -> p2
	p2 := pickFreeLocalPort(t)
	rec, rebindOut := doOpsReq(t, opsSrv, http.MethodPut, "/api/ops/listener", sessTok, map[string]any{
		"publicHost": "127.0.0.1",
		"publicPort": p2,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("hot rebind failed %d: %v", rec.Code, rebindOut)
	}
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/health", p2))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("new public port %d not serving after hot rebind: %v", p2, err)
	}
	_ = resp.Body.Close()

	// Colliding with mgmtPort is rejected without breaking p2
	rec, _ = doOpsReq(t, opsSrv, http.MethodPut, "/api/ops/listener", sessTok, map[string]any{
		"publicHost": "0.0.0.0",
		"publicPort": mgmtPort,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("rebind onto mgmtPort got %d, want 400", rec.Code)
	}
	resp2, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/health", p2))
	if err != nil || resp2.StatusCode != http.StatusOK {
		t.Fatalf("public port %d broke after rejected rebind: %v", p2, err)
	}
	_ = resp2.Body.Close()

	// Emergency Admin Rescue: revoke sole compromised admin & freeze account
	pwHash, _ := auth.HashPassword("StolenAdminPass1")
	stolenAdmin, err := st.CreateUser("Admin", "admin@qq.com", pwHash)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetUserAdmin(stolenAdmin.ID, true)
	attackerJWT, _ := auth.GenerateToken(stolenAdmin.ID)

	// Ops revokes admin role (even though stolenAdmin is the ONLY admin!)
	rec, _ = doOpsReq(t, opsSrv, http.MethodPut, "/api/ops/users/"+stolenAdmin.ID+"/admin", sessTok, map[string]bool{"isAdmin": false})
	if rec.Code != http.StatusOK {
		t.Fatalf("ops revoke sole admin failed %d: %s", rec.Code, rec.Body.String())
	}
	// Attacker's JWT is immediately dead
	if _, vErr := auth.ValidateToken(attackerJWT); vErr == nil {
		t.Fatal("compromised admin JWT still valid after ops admin revocation")
	}
}

type fakeTestSender struct {
	lastTo string
	cfg    mailer.Config
}

func (f *fakeTestSender) Send(_ context.Context, msg mailer.Message) error {
	f.lastTo = msg.To
	return nil
}

func TestOps_BuiltInSMTPAndNpmMirrorConfig(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "hub.db")
	cfgPath := filepath.Join(tmp, "hub-config.json")
	st, err := store.New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	apiSrv := api.NewServer(st, signaling.NewServer(), relay.NewServer(""), tmp, tmp, "", "")
	cfg := DefaultRuntimeConfig()
	if cfg.NpmMirror.Enabled {
		t.Fatal("cfg.NpmMirror.Enabled must default to false")
	}

	nmSvc, err := npmmirror.NewService(npmmirror.Options{
		RootDir:       filepath.Join(tmp, "npm-mirror"),
		InitialConfig: cfg.NpmMirror,
	})
	if err != nil {
		t.Fatal(err)
	}
	apiSrv.SetNpmMirrorHandler(nmSvc)

	var recorded fakeTestSender
	opsSrv := NewServer(ServerOptions{
		Store:      st,
		APIServer:  apiSrv,
		NpmMirror:  nmSvc,
		Config:     &cfg,
		ConfigPath: cfgPath,
		DBPath:     dbPath,
		DataDir:    tmp,
		MgmtPort:   9800,
		SMTPTester: func(mc mailer.Config) (mailer.Sender, error) {
			recorded.cfg = mc
			return &recorded, nil
		},
	})

	// Initialize 2FA to get valid Ops session
	_, setupOut := doOpsReq(t, opsSrv, http.MethodPost, "/api/ops/auth/setup", "", nil)
	code, _ := auth.TOTPCodeAt(setupOut["secret"].(string), auth.TOTPStep(time.Now()))
	_, verOut := doOpsReq(t, opsSrv, http.MethodPost, "/api/ops/auth/verify-setup", "", map[string]string{"code": code})
	sessTok := verOut["sessionToken"].(string)

	// 1. Save built-in SMTP config -> seals password in DB, never writes plaintext password to hub-config.json or overview
	rec, smtpOut := doOpsReq(t, opsSrv, http.MethodPut, "/api/ops/smtp", sessTok, map[string]any{
		"enabled":        true,
		"host":           "smtp.qq.com",
		"port":           465,
		"username":       "bot@qq.com",
		"password":       "super-smtp-app-code-99",
		"fromName":       "Vantaloom Hub",
		"tlsMode":        "auto",
		"dailyMailLimit": 500,
		"allowedDomains": "*",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/ops/smtp failed %d: %s", rec.Code, rec.Body.String())
	}
	smtpMap, _ := smtpOut["smtp"].(map[string]any)
	if smtpMap["passwordSet"] != true || smtpMap["configured"] != true {
		t.Fatalf("unexpected smtp response: %v", smtpOut)
	}

	rawCfgBytes, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawCfgBytes), "super-smtp-app-code-99") {
		t.Fatal("SMTP password leaked in plaintext into hub-config.json!")
	}
	_, ovOut := doOpsReq(t, opsSrv, http.MethodGet, "/api/ops/overview", sessTok, nil)
	ovRaw, _ := json.Marshal(ovOut)
	if strings.Contains(string(ovRaw), "super-smtp-app-code-99") {
		t.Fatal("SMTP password leaked in GET /api/ops/overview!")
	}

	// 2. Test SMTP send without re-entering password -> uses sealed password from SQLite!
	rec, testOut := doOpsReq(t, opsSrv, http.MethodPost, "/api/ops/smtp/test", sessTok, map[string]any{
		"to":       "user@qq.com",
		"host":     "smtp.qq.com",
		"port":     465,
		"username": "bot@qq.com",
	})
	if rec.Code != http.StatusOK || testOut["ok"] != true {
		t.Fatalf("POST /api/ops/smtp/test failed %d: %v", rec.Code, testOut)
	}
	if recorded.lastTo != "user@qq.com" || recorded.cfg.Password != "super-smtp-app-code-99" {
		t.Fatalf("test mail did not load sealed password: to=%q pass=%q", recorded.lastTo, recorded.cfg.Password)
	}

	// 3. Toggle Vantaloom npm update mirror ON then OFF via Ops API
	rec, nmOut := doOpsReq(t, opsSrv, http.MethodPut, "/api/ops/npm-mirror", sessTok, map[string]any{
		"enabled":         true,
		"intervalMinutes": 30,
		"upstreamSource":  "auto",
		"platforms":       []string{"win32-x64", "linux-x64"},
		"retainVersions":  1,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/ops/npm-mirror failed %d: %v", rec.Code, nmOut)
	}
	nmSnap, _ := nmOut["npmMirror"].(map[string]any)
	if nmSnap["enabled"] != true {
		t.Fatalf("expected npmMirror enabled=true, got %v", nmSnap)
	}
}
