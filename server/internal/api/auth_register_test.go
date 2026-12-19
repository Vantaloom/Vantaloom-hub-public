package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/mailer"
	"github.com/vantaloom/hub/internal/store"
)

// 注册 / 登录加固的端到端闸门：真的 store、真的路由，发信换成记录器。

type recordingMailer struct {
	mu   sync.Mutex
	sent []mailer.Message
	fail error
}

func (m *recordingMailer) Send(_ context.Context, msg mailer.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	m.sent = append(m.sent, msg)
	return nil
}

func (m *recordingMailer) last(t *testing.T) mailer.Message {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.sent) == 0 {
		t.Fatal("没有发出任何邮件")
	}
	return m.sent[len(m.sent)-1]
}

func (m *recordingMailer) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sent)
}

var codeRe = regexp.MustCompile(`\b(\d{6})\b`)

func codeFrom(t *testing.T, msg mailer.Message) string {
	t.Helper()
	m := codeRe.FindStringSubmatch(msg.Text)
	if m == nil {
		t.Fatalf("邮件里找不到 6 位验证码：%q", msg.Text)
	}
	return m[1]
}

func newRegisterTestServer(t *testing.T, m mailer.Sender) (*Server, *store.Store) {
	t.Helper()
	s, st := newAPITestServer(t)
	t.Setenv("HUB_REGISTER_EMAIL_DOMAINS", "") // 用缺省白名单
	s.ConfigureRegistration(RegistrationConfig{Mailer: m, VerifyEmail: true})
	return s, st
}

func postJSON(t *testing.T, s *Server, path string, body any, mutate ...func(*http.Request)) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	req.Host = "vanta.example.test"
	for _, f := range mutate {
		f(req)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

func fromIP(ip string) func(*http.Request) {
	return func(r *http.Request) {
		r.RemoteAddr = "127.0.0.1:50000"
		r.Header.Set("CF-Connecting-IP", ip)
	}
}

// seedFirstUser 让全站已经有一个账号，之后的注册才走验证码这条路。
func seedFirstUser(t *testing.T, st *store.Store) {
	t.Helper()
	hash, _ := auth.HashPassword("admin-password")
	if _, err := st.CreateUser("admin", "owner@qq.com", hash); err != nil {
		t.Fatal(err)
	}
}

func TestClosedRegistrationIncludesFirstAccount(t *testing.T) {
	s, st := newRegisterTestServer(t, nil)
	s.SetRuntimeAuthPolicy(false, false)
	body := map[string]string{"name": "me", "email": "new@qq.com", "password": "12345678"}
	for _, path := range []string{"/api/auth/register/code", "/api/auth/register"} {
		rec, out := postJSON(t, s, path, body)
		if rec.Code != http.StatusServiceUnavailable || out["code"] != "registration_unavailable" {
			t.Fatalf("%s: got HTTP %d, want registration_unavailable", path, rec.Code)
		}
	}
	if count, err := st.CountUsers(); err != nil || count != 0 {
		t.Fatalf("closed registration: users=%d, err=%v", count, err)
	}
}

func TestFirstAccountNeedsNoCodeAndBecomesAdmin(t *testing.T) {
	s, _ := newRegisterTestServer(t, nil) // 连发信都没配：第一个账号照样能建
	rec, out := postJSON(t, s, "/api/auth/register", map[string]string{"name": "me", "email": "Me@QQ.com", "password": "12345678"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("第一个账号注册回 %d（%v），want 201", rec.Code, out)
	}
	user := out["user"].(map[string]any)
	if user["isAdmin"] != true {
		t.Errorf("第一个账号必须是管理员：%v", user)
	}
	if user["email"] != "me@qq.com" {
		t.Errorf("邮箱应规范化成小写入库，得到 %v", user["email"])
	}
}

func TestRegisterWithEmailCodeEndToEnd(t *testing.T) {
	m := &recordingMailer{}
	s, st := newRegisterTestServer(t, m)
	seedFirstUser(t, st)

	rec, out := postJSON(t, s, "/api/auth/register/code", map[string]string{"email": " Alice@Gmail.com "}, fromIP("203.0.113.7"))
	if rec.Code != http.StatusOK || out["status"] != "sent" {
		t.Fatalf("发码回 %d %v", rec.Code, out)
	}
	msg := m.last(t)
	if msg.To != "alice@gmail.com" {
		t.Errorf("收件人 = %q, want 规范化后的 alice@gmail.com", msg.To)
	}
	code := codeFrom(t, msg)

	// 码错一次：拒绝，但码还在
	rec, out = postJSON(t, s, "/api/auth/register", map[string]string{"name": "alice", "email": "alice@gmail.com", "password": "12345678", "code": wrongOf(code)})
	if rec.Code != http.StatusBadRequest || out["code"] != "email_code_invalid" {
		t.Fatalf("错码应回 400 email_code_invalid，得到 %d %v", rec.Code, out)
	}
	// 码对：注册成功，且邮箱按小写入库
	rec, out = postJSON(t, s, "/api/auth/register", map[string]string{"name": "alice", "email": "ALICE@gmail.com", "password": "12345678", "code": code})
	if rec.Code != http.StatusCreated {
		t.Fatalf("带对码注册回 %d %v", rec.Code, out)
	}
	if out["user"].(map[string]any)["isAdmin"] == true {
		t.Error("第二个账号不能是管理员")
	}
	if _, err := st.GetUserByEmail("alice@gmail.com"); err != nil {
		t.Errorf("库里应有小写的 alice@gmail.com: %v", err)
	}
	// 码只能用一次
	rec, out = postJSON(t, s, "/api/auth/register", map[string]string{"name": "alice2", "email": "alice@gmail.com", "password": "12345678", "code": code})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("同一个码第二次用应被拒，得到 %d %v", rec.Code, out)
	}
}

func wrongOf(code string) string {
	b := []byte(code)
	b[0] = '0' + (b[0]-'0'+1)%10
	return string(b)
}

func TestRegisterWithoutCodeTellsOldClientsWhereToGo(t *testing.T) {
	s, st := newRegisterTestServer(t, &recordingMailer{})
	seedFirstUser(t, st)
	rec, out := postJSON(t, s, "/api/auth/register", map[string]string{"name": "bob", "email": "bob@163.com", "password": "12345678"})
	if rec.Code != http.StatusBadRequest || out["code"] != "email_code_required" {
		t.Fatalf("旧客户端不带码应回 400 email_code_required，得到 %d %v", rec.Code, out)
	}
	if msg, _ := out["error"].(string); !strings.Contains(msg, "https://vanta.example.test/register") {
		t.Errorf("提示里应带上网页注册地址，得到 %q", msg)
	}
}

func TestRegistrationClosedWithoutMailer(t *testing.T) {
	s, st := newRegisterTestServer(t, nil)
	seedFirstUser(t, st)
	for _, path := range []string{"/api/auth/register/code", "/api/auth/register"} {
		rec, out := postJSON(t, s, path, map[string]string{"name": "x", "email": "x@qq.com", "password": "12345678", "code": "123456"})
		if rec.Code != http.StatusServiceUnavailable || out["code"] != "registration_unavailable" {
			t.Errorf("%s：没配发信时应 503 registration_unavailable，得到 %d %v", path, rec.Code, out)
		}
	}
}

func TestEmailPolicyRejectsBeforeSending(t *testing.T) {
	m := &recordingMailer{}
	s, st := newRegisterTestServer(t, m)
	seedFirstUser(t, st)
	cases := map[string]string{
		"probe_admin_9@proton.me": "email_domain_not_allowed",
		"admin@corp.example":  "email_domain_not_allowed",
		"me+1@gmail.com":          "email_alias_not_allowed",
		"not-an-email":            "email_invalid",
		"Name <a@qq.com>":         "email_invalid",
	}
	for email, want := range cases {
		rec, out := postJSON(t, s, "/api/auth/register/code", map[string]string{"email": email})
		if rec.Code != http.StatusBadRequest || out["code"] != want {
			t.Errorf("%q：want 400 %s，得到 %d %v", email, want, rec.Code, out)
		}
	}
	if m.count() != 0 {
		t.Errorf("被策略拒掉的邮箱一封信都不该发，实际发了 %d 封", m.count())
	}
}

// 发码接口对已注册与未注册的邮箱必须回一模一样的东西——否则它又成了探测邮箱的口子。
func TestSendCodeDoesNotRevealRegisteredEmails(t *testing.T) {
	m := &recordingMailer{}
	s, st := newRegisterTestServer(t, m)
	seedFirstUser(t, st) // owner@qq.com

	recKnown, outKnown := postJSON(t, s, "/api/auth/register/code", map[string]string{"email": "OWNER@qq.com"}, fromIP("198.51.100.1"))
	recNew, outNew := postJSON(t, s, "/api/auth/register/code", map[string]string{"email": "fresh@qq.com"}, fromIP("198.51.100.2"))
	if recKnown.Code != recNew.Code || recKnown.Body.String() != recNew.Body.String() {
		t.Fatalf("已注册 / 未注册的回包不同：%d %v vs %d %v", recKnown.Code, outKnown, recNew.Code, outNew)
	}
	if m.count() != 2 {
		t.Fatalf("两边都应发一封信，实际 %d", m.count())
	}
	notice := m.sent[0]
	if notice.To != "owner@qq.com" || codeRe.MatchString(notice.Text) || !strings.Contains(notice.Text, "已经注册过") {
		t.Errorf("已注册邮箱应收到不带验证码的提醒，得到 %+v", notice)
	}
	// 已注册邮箱拿不到可用的码：随便猜一个都注册不了
	rec, out := postJSON(t, s, "/api/auth/register", map[string]string{"name": "x", "email": "owner@qq.com", "password": "12345678", "code": "123456"})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("已注册邮箱靠猜码注册应被拒，得到 %d %v", rec.Code, out)
	}
}

func TestSendCodeRateLimits(t *testing.T) {
	m := &recordingMailer{}
	s, st := newRegisterTestServer(t, m)
	seedFirstUser(t, st)

	rec, _ := postJSON(t, s, "/api/auth/register/code", map[string]string{"email": "a@qq.com"}, fromIP("192.0.2.1"))
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	rec, out := postJSON(t, s, "/api/auth/register/code", map[string]string{"email": "a@qq.com"}, fromIP("192.0.2.1"))
	if rec.Code != http.StatusTooManyRequests || out["code"] != "rate_limited" || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("60 秒内重发应 429 + Retry-After，得到 %d %v", rec.Code, out)
	}
	// 同一 IP 换邮箱狂发：第 11 封被拒（每小时 10 封）
	got := 1
	for i := 0; i < 15; i++ {
		rec, _ := postJSON(t, s, "/api/auth/register/code", map[string]string{"email": "user" + string(rune('a'+i)) + "@163.com"}, fromIP("192.0.2.1"))
		if rec.Code == http.StatusOK {
			got++
		}
	}
	if got != emailCodePerIPHour {
		t.Errorf("同一 IP 每小时应最多发 %d 封，实际 %d", emailCodePerIPHour, got)
	}
}

func TestSendFailureReleasesCooldown(t *testing.T) {
	m := &recordingMailer{fail: errors.New("smtp down")}
	s, st := newRegisterTestServer(t, m)
	seedFirstUser(t, st)
	rec, out := postJSON(t, s, "/api/auth/register/code", map[string]string{"email": "c@qq.com"})
	if rec.Code != http.StatusBadGateway || out["code"] != "email_send_failed" {
		t.Fatalf("发信失败应 502 email_send_failed，得到 %d %v", rec.Code, out)
	}
	m.fail = nil
	rec, _ = postJSON(t, s, "/api/auth/register/code", map[string]string{"email": "c@qq.com"})
	if rec.Code != http.StatusOK {
		t.Fatalf("发信失败后应能立刻重试，得到 %d %s", rec.Code, rec.Body.String())
	}
}

func TestLoginLimitsFailuresAndAcceptsMixedCase(t *testing.T) {
	s, st := newRegisterTestServer(t, &recordingMailer{})
	hash, _ := auth.HashPassword("right-password")
	if _, err := st.CreateUser("old", "Old.User@QQ.com", hash); err != nil { // 老账号：邮箱带大写
		t.Fatal(err)
	}

	rec, out := postJSON(t, s, "/api/auth/login", map[string]string{"email": "old.user@qq.com", "password": "right-password"})
	if rec.Code != http.StatusOK {
		t.Fatalf("小写邮箱登录带大写入库的老账号应成功，得到 %d %v", rec.Code, out)
	}
	for i := 0; i < loginFailPerEmail; i++ {
		rec, _ = postJSON(t, s, "/api/auth/login", map[string]string{"email": "Old.User@QQ.com", "password": "wrong"}, fromIP("192.0.2.9"))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("第 %d 次错密码应 401，得到 %d", i+1, rec.Code)
		}
	}
	rec, out = postJSON(t, s, "/api/auth/login", map[string]string{"email": "old.user@qq.com", "password": "right-password"}, fromIP("192.0.2.10"))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("错 %d 次之后该账号应先锁住（连对的密码也不试），得到 %d %v", loginFailPerEmail, rec.Code, out)
	}
	// 不存在的账号与错密码回同样的东西
	rec, out = postJSON(t, s, "/api/auth/login", map[string]string{"email": "nobody@qq.com", "password": "whatever"}, fromIP("192.0.2.11"))
	if rec.Code != http.StatusUnauthorized || out["code"] != "invalid_credentials" {
		t.Errorf("不存在的账号应 401 invalid_credentials，得到 %d %v", rec.Code, out)
	}
}

// 删号 = 吊销：被删账号手里的令牌既不能访问受保护接口，也不能再续期。
func TestDeletedAccountTokenIsRevoked(t *testing.T) {
	s, st := newRegisterTestServer(t, nil)
	auth.SetAccountChecker(st.UserExists)
	t.Cleanup(func() { auth.SetAccountChecker(nil) })

	hash, _ := auth.HashPassword("pw-12345678")
	u, err := st.CreateUser("gone", "gone@qq.com", hash)
	if err != nil {
		t.Fatal(err)
	}
	tok, _ := auth.GenerateToken(u.ID)
	call := func(path string) int {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := call("/api/auth/renew"); code != http.StatusOK {
		t.Fatalf("账号还在时续期应 200，得到 %d", code)
	}
	if err := st.AdminDeleteUser(u.ID); err != nil {
		t.Fatal(err)
	}
	if code := call("/api/auth/renew"); code != http.StatusUnauthorized {
		t.Errorf("删号后续期应 401，得到 %d——被删账号的令牌还能无限续命", code)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("删号后访问受保护接口应 401，得到 %d", rec.Code)
	}
}

func TestEmailCodeExpiresAndLocksAfterAttempts(t *testing.T) {
	cs := newEmailCodeStore(0)
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	cs.now = func() time.Time { return now }

	code, err := cs.issue("a@qq.com", "1.1.1.1")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(emailCodeTTL + time.Second)
	if err := cs.verify("a@qq.com", code); !errors.Is(err, errCodeExpired) {
		t.Errorf("过期的码应报 errCodeExpired，得到 %v", err)
	}

	now = now.Add(2 * emailCodeResendGap)
	code, _ = cs.issue("a@qq.com", "1.1.1.1")
	wrong := wrongOf(code)
	for i := 1; i < emailCodeMaxAttempts; i++ {
		if err := cs.verify("a@qq.com", wrong); !errors.Is(err, errCodeWrong) {
			t.Fatalf("第 %d 次错码应报 errCodeWrong，得到 %v", i, err)
		}
	}
	if err := cs.verify("a@qq.com", wrong); !errors.Is(err, errCodeTooMany) {
		t.Fatalf("第 %d 次错码应作废，得到 %v", emailCodeMaxAttempts, err)
	}
	if err := cs.verify("a@qq.com", code); err == nil {
		t.Error("作废之后对的码也不能再用")
	}
}

func TestAuthClientIPTrustsCloudflareHeaderOnlyFromLoopback(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("CF-Connecting-IP", "203.0.113.5")
	if got := authClientIP(r); got != "203.0.113.5" {
		t.Errorf("经隧道（回环）来的请求应取 CF-Connecting-IP，得到 %q", got)
	}
	r.RemoteAddr = "198.51.100.9:1234"
	if got := authClientIP(r); got != "198.51.100.9" {
		t.Errorf("直接从公网来的请求不能采信自报的头，得到 %q", got)
	}
}
