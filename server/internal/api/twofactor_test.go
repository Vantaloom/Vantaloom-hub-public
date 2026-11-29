package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/vantaloom/hub/internal/auth"
)

// 双因素认证的端到端闸门：真的 store、真的路由、真的 TOTP 计算。

func TestTOTPRFC6238Vectors(t *testing.T) {
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" // ASCII "12345678901234567890"
	for ts, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 2000000000: "279037"} {
		got, err := auth.TOTPCodeAt(secret, ts/30)
		if err != nil || got != want {
			t.Errorf("T=%d: got %s want %s (%v)", ts, got, want, err)
		}
	}
	now := time.Unix(1111111109, 0)
	if _, ok := auth.VerifyTOTP(secret, "081 804", now, 0); !ok {
		t.Fatal("带空格的码应当通过")
	}
	step, _ := auth.VerifyTOTP(secret, "081804", now, 0)
	if _, ok := auth.VerifyTOTP(secret, "081804", now, step); ok {
		t.Fatal("同一步的码不能用第二次")
	}
	sealed, err := auth.SealTOTPSecret(secret)
	if err != nil {
		t.Fatal(err)
	}
	if opened, err := auth.OpenTOTPSecret(sealed); err != nil || opened != secret {
		t.Fatalf("加解密往返：%q %v", opened, err)
	}
	if !auth.LooksLikeRecoveryCode("abcd-ef23") || auth.LooksLikeRecoveryCode("123456") {
		t.Fatal("恢复码 / 验证码的区分不对")
	}
}

func authed(token string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }
}

func getAuthed(t *testing.T, s *Server, path, token string) map[string]any {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Host = "vanta.example.test"
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func TestTwoFactorEndToEnd(t *testing.T) {
	s, st := newRegisterTestServer(t, &recordingMailer{})
	hash, _ := auth.HashPassword("right-password")
	user, err := st.CreateUser("me", "me@qq.com", hash)
	if err != nil {
		t.Fatal(err)
	}
	login := func(body map[string]any, ip string) (int, map[string]any) {
		body["email"] = "me@qq.com"
		if _, ok := body["password"]; !ok {
			body["password"] = "right-password"
		}
		rec, out := postJSON(t, s, "/api/auth/login", body, fromIP(ip))
		return rec.Code, out
	}
	code, out := login(map[string]any{}, "198.51.100.1")
	if code != http.StatusOK {
		t.Fatalf("没开双因素时普通登录：%d %v", code, out)
	}
	token := out["token"].(string)

	// 设置：要密码；拿到二维码与密钥。
	if rec, _ := postJSON(t, s, "/api/auth/2fa/setup", map[string]string{"password": "wrong"}, authed(token)); rec.Code != http.StatusUnauthorized {
		t.Fatalf("设置要正确的当前密码：%d", rec.Code)
	}
	rec, setup := postJSON(t, s, "/api/auth/2fa/setup", map[string]string{"password": "right-password"}, authed(token))
	if rec.Code != http.StatusOK || setup["secret"] == "" || setup["qrPng"] == "" {
		t.Fatalf("setup：%d %v", rec.Code, setup)
	}
	secret := setup["secret"].(string)

	// 自测失败：不开启。
	if rec, _ := postJSON(t, s, "/api/auth/2fa/enable", map[string]string{"code": "000000"}, authed(token)); rec.Code != http.StatusBadRequest {
		t.Fatalf("错码不能开启：%d", rec.Code)
	}
	if state, _ := st.GetTwoFactor(user.ID); state.Enabled {
		t.Fatal("自测没通过就不该开启")
	}
	// 自测成功：开启 + 恢复码。
	current, _ := auth.TOTPCodeAt(secret, auth.TOTPStep(time.Now()))
	rec, enabled := postJSON(t, s, "/api/auth/2fa/enable", map[string]string{"code": current}, authed(token))
	codes, _ := enabled["recoveryCodes"].([]any)
	if rec.Code != http.StatusOK || len(codes) != recoveryCodeCount {
		t.Fatalf("enable：%d %v", rec.Code, enabled)
	}

	// 旧客户端（不带 twoFactor）：403 + 让它去更新。
	code, out = login(map[string]any{}, "198.51.100.2")
	if code != http.StatusForbidden || out["code"] != "two_factor_client_outdated" {
		t.Fatalf("旧客户端应当被告知去更新：%d %v", code, out)
	}
	// 新客户端没带码：401 two_factor_required（不算失败）。
	code, out = login(map[string]any{"twoFactor": true}, "198.51.100.3")
	if code != http.StatusUnauthorized || out["code"] != "two_factor_required" {
		t.Fatalf("应当要验证码：%d %v", code, out)
	}
	// 错码：401 invalid_two_factor。
	code, out = login(map[string]any{"twoFactor": true, "totpCode": "111111"}, "198.51.100.4")
	if code != http.StatusUnauthorized || out["code"] != "invalid_two_factor" {
		t.Fatalf("错码：%d %v", code, out)
	}
	// 密码错时根本走不到双因素（不泄露账号开没开）。
	code, out = login(map[string]any{"twoFactor": true, "password": "wrong"}, "198.51.100.5")
	if code != http.StatusUnauthorized || out["code"] != "invalid_credentials" {
		t.Fatalf("错密码：%d %v", code, out)
	}
	// 对的码（下一个时间步：开启时用掉的那一步不能再用）。
	next, _ := auth.TOTPCodeAt(secret, auth.TOTPStep(time.Now())+1)
	code, out = login(map[string]any{"twoFactor": true, "totpCode": next}, "198.51.100.6")
	if code != http.StatusOK || out["token"] == nil {
		t.Fatalf("对的码应当登录成功：%d %v", code, out)
	}
	// 同一个码重放：拒绝。
	if code, _ = login(map[string]any{"twoFactor": true, "totpCode": next}, "198.51.100.7"); code != http.StatusUnauthorized {
		t.Fatalf("同一个码不能用两次：%d", code)
	}
	// 恢复码：能用一次。
	recovery := codes[0].(string)
	if code, out = login(map[string]any{"twoFactor": true, "totpCode": recovery}, "198.51.100.8"); code != http.StatusOK {
		t.Fatalf("恢复码应当能登录：%d %v", code, out)
	}
	if code, _ = login(map[string]any{"twoFactor": true, "totpCode": recovery}, "198.51.100.9"); code != http.StatusUnauthorized {
		t.Fatalf("恢复码只能用一次：%d", code)
	}

	// /me 与管理员列表标出开启状态；管理员关闭后普通登录恢复。
	if me := getAuthed(t, s, "/api/auth/me", token); me["twoFactorEnabled"] != true {
		t.Fatalf("/me 应当标出已开启：%v", me)
	}
	hashAdmin, _ := auth.HashPassword("admin-password")
	admin, _ := st.CreateUser("admin", "admin@qq.com", hashAdmin)
	if err := st.SetUserAdmin(admin.ID, true); err != nil {
		t.Skipf("没有设管理员的接口：%v", err)
	}
	adminToken, _ := auth.GenerateToken(admin.ID)
	if rec, out := postJSON(t, s, "/api/admin/users/"+user.ID+"/2fa/disable", map[string]any{}, authed(adminToken)); rec.Code != http.StatusOK {
		t.Fatalf("管理员关闭：%d %v", rec.Code, out)
	}
	if code, out = login(map[string]any{}, "198.51.100.10"); code != http.StatusOK {
		t.Fatalf("关闭后旧客户端也能登录：%d %v", code, out)
	}
}
