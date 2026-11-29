package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// 注册验证码的参数。验证码只在内存里：10 分钟就过期，Hub 重启丢掉也只是让人重发一次。
const (
	emailCodeTTL         = 10 * time.Minute
	emailCodeMaxAttempts = 5 // 同一个码输错这么多次就作废
	emailCodeResendGap   = 60 * time.Second
	emailCodePerEmailHr  = 5  // 每个邮箱每小时最多发几封
	emailCodePerIPHour   = 10 // 每个 IP 每小时最多发几封
	emailCodePerIPDay    = 30
	// 全站每天的发信上限，保护发信邮箱不被打到风控封号。可用 HUB_MAIL_DAILY_LIMIT 覆盖。
	emailCodeGlobalDayDefault = 300
)

var (
	errCodeMissing  = errors.New("请先获取并填写邮箱验证码")
	errCodeWrong    = errors.New("验证码不正确")
	errCodeExpired  = errors.New("验证码已过期，请重新获取")
	errCodeTooMany  = errors.New("验证码输错次数过多，请重新获取")
	errCodeNotFound = errors.New("请先获取邮箱验证码")
)

// rateLimitError 告诉调用方多久之后再试。
type rateLimitError struct {
	retryAfter time.Duration
	message    string
}

func (e *rateLimitError) Error() string { return e.message }

// emailCodeStore 管注册验证码的签发、校验与发信限频。
type emailCodeStore struct {
	mu          sync.Mutex
	now         func() time.Time
	globalDay   int
	codes       map[string]*emailCodeEntry // 规范化邮箱 → 当前有效的码
	emailSends  map[string][]time.Time     // 规范化邮箱 → 近一小时的发信时间
	ipSends     map[string][]time.Time     // 客户端 IP → 近一天的发信时间
	globalSends []time.Time                // 近一天全站的发信时间
}

type emailCodeEntry struct {
	hash     [32]byte
	expires  time.Time
	attempts int
}

func newEmailCodeStore(globalDay int) *emailCodeStore {
	if globalDay <= 0 {
		globalDay = emailCodeGlobalDayDefault
	}
	return &emailCodeStore{
		now:        time.Now,
		globalDay:  globalDay,
		codes:      make(map[string]*emailCodeEntry),
		emailSends: make(map[string][]time.Time),
		ipSends:    make(map[string][]time.Time),
	}
}

func (s *emailCodeStore) setGlobalDayLimit(limit int) {
	if limit <= 0 {
		limit = emailCodeGlobalDayDefault
	}
	s.mu.Lock()
	s.globalDay = limit
	s.mu.Unlock()
}

func (s *emailCodeStore) getGlobalDayLimit() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.globalDay
}

func hashEmailCode(email, code string) [32]byte {
	return sha256.Sum256([]byte(email + "\x00" + code))
}

func keepSince(ts []time.Time, since time.Time) []time.Time {
	out := ts[:0]
	for _, t := range ts {
		if t.After(since) {
			out = append(out, t)
		}
	}
	return out
}

func countSince(ts []time.Time, since time.Time) int {
	n := 0
	for _, t := range ts {
		if t.After(since) {
			n++
		}
	}
	return n
}

// retryAt 返回「窗口内第 limit 新的那条记录滑出窗口」的时刻：再等到那时就能发了。
func retryAt(ts []time.Time, limit int, window time.Duration) time.Time {
	if len(ts) < limit {
		return time.Time{}
	}
	return ts[len(ts)-limit].Add(window)
}

// issue 检查限频并签发一个新码（覆盖该邮箱之前的码）。返回明文码，调用方负责发信；
// 发信失败要调 release。
func (s *emailCodeStore) issue(email, ip string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.pruneLocked(now)

	es := s.emailSends[email]
	if n := len(es); n > 0 && now.Sub(es[n-1]) < emailCodeResendGap {
		wait := emailCodeResendGap - now.Sub(es[n-1])
		return "", &rateLimitError{wait, fmt.Sprintf("发送太频繁，请 %d 秒后再试", int(wait.Seconds())+1)}
	}
	if t := retryAt(es, emailCodePerEmailHr, time.Hour); !t.IsZero() {
		return "", &rateLimitError{t.Sub(now), "这个邮箱一小时内获取验证码次数过多，请稍后再试"}
	}
	is := s.ipSends[ip]
	if countSince(is, now.Add(-time.Hour)) >= emailCodePerIPHour || len(is) >= emailCodePerIPDay {
		return "", &rateLimitError{time.Hour, "当前网络获取验证码次数过多，请稍后再试"}
	}
	if len(s.globalSends) >= s.globalDay {
		return "", &rateLimitError{time.Hour, "今日验证码发送量已达上限，请明天再试"}
	}

	code, err := randomDigits(6)
	if err != nil {
		return "", err
	}
	s.codes[email] = &emailCodeEntry{hash: hashEmailCode(email, code), expires: now.Add(emailCodeTTL)}
	s.emailSends[email] = append(es, now)
	s.ipSends[ip] = append(is, now)
	s.globalSends = append(s.globalSends, now)
	return code, nil
}

// release 撤销一次失败的发信：码作废，该邮箱的冷却也撤掉（让用户能马上重试）。
// IP 与全站计数**不退**——发信服务挂着的时候，反复点也不该能无限打它。
func (s *emailCodeStore) release(email string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.codes, email)
	if es := s.emailSends[email]; len(es) > 0 {
		s.emailSends[email] = es[:len(es)-1]
	}
}

// forget 让当前的码作废，但保留发信计数（给「邮箱已注册、改发提醒」那条路用）。
func (s *emailCodeStore) forget(email string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.codes, email)
}

// verify 校验并在成功时消费掉这个码。
func (s *emailCodeStore) verify(email, code string) error {
	code = strings.TrimSpace(code)
	if code == "" {
		return errCodeMissing
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.codes[email]
	if e == nil {
		return errCodeNotFound
	}
	if s.now().After(e.expires) {
		delete(s.codes, email)
		return errCodeExpired
	}
	want := e.hash
	got := hashEmailCode(email, code)
	if subtle.ConstantTimeCompare(want[:], got[:]) != 1 {
		e.attempts++
		if e.attempts >= emailCodeMaxAttempts {
			delete(s.codes, email)
			return errCodeTooMany
		}
		return errCodeWrong
	}
	delete(s.codes, email)
	return nil
}

func (s *emailCodeStore) pruneLocked(now time.Time) {
	for k, e := range s.codes {
		if now.After(e.expires) {
			delete(s.codes, k)
		}
	}
	for k, ts := range s.emailSends {
		if ts = keepSince(ts, now.Add(-time.Hour)); len(ts) == 0 {
			delete(s.emailSends, k)
		} else {
			s.emailSends[k] = ts
		}
	}
	for k, ts := range s.ipSends {
		if ts = keepSince(ts, now.Add(-24*time.Hour)); len(ts) == 0 {
			delete(s.ipSends, k)
		} else {
			s.ipSends[k] = ts
		}
	}
	s.globalSends = keepSince(s.globalSends, now.Add(-24*time.Hour))
}

func randomDigits(n int) (string, error) {
	max := big.NewInt(1)
	for i := 0; i < n; i++ {
		max.Mul(max, big.NewInt(10))
	}
	v, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", n, v), nil
}

// ── 登录失败限速 ──

const (
	loginFailWindow   = 15 * time.Minute
	loginFailPerEmail = 10 // 同一个账号 15 分钟内失败这么多次就先锁住
	loginFailPerIP    = 30 // 同一个 IP 15 分钟内失败这么多次就先锁住
)

// loginLimiter 只数**失败**：正常用户输对密码不受任何影响；成功登录清掉该账号的计数。
type loginLimiter struct {
	mu      sync.Mutex
	now     func() time.Time
	byEmail map[string][]time.Time
	byIP    map[string][]time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{now: time.Now, byEmail: make(map[string][]time.Time), byIP: make(map[string][]time.Time)}
}

// blocked 在尝试之前调用：已经超限就直接拒绝，不去比对密码（bcrypt 本身也是 CPU 成本）。
func (l *loginLimiter) blocked(email, ip string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	since := now.Add(-loginFailWindow)
	// keepSince 原地复用底层数组，结果必须写回 map，否则 map 里留着的是被搅乱的旧切片。
	es := keepSince(l.byEmail[email], since)
	is := keepSince(l.byIP[ip], since)
	l.store(l.byEmail, email, es)
	l.store(l.byIP, ip, is)
	if t := retryAt(es, loginFailPerEmail, loginFailWindow); !t.IsZero() {
		return &rateLimitError{t.Sub(now), "这个账号密码错误次数过多，请 15 分钟后再试"}
	}
	if t := retryAt(is, loginFailPerIP, loginFailWindow); !t.IsZero() {
		return &rateLimitError{t.Sub(now), "当前网络登录失败次数过多，请稍后再试"}
	}
	return nil
}

func (l *loginLimiter) store(m map[string][]time.Time, key string, ts []time.Time) {
	if len(ts) == 0 {
		delete(m, key)
		return
	}
	m[key] = ts
}

// fail 记一次失败，返回该账号窗口内的失败次数（给审计日志用）。
func (l *loginLimiter) fail(email, ip string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	since := now.Add(-loginFailWindow)
	if len(l.byEmail) > 8192 || len(l.byIP) > 8192 {
		l.pruneLocked(since)
	}
	l.byEmail[email] = append(keepSince(l.byEmail[email], since), now)
	l.byIP[ip] = append(keepSince(l.byIP[ip], since), now)
	return len(l.byEmail[email])
}

func (l *loginLimiter) succeed(email string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.byEmail, email)
}

func (l *loginLimiter) pruneLocked(since time.Time) {
	for k, ts := range l.byEmail {
		if ts = keepSince(ts, since); len(ts) == 0 {
			delete(l.byEmail, k)
		} else {
			l.byEmail[k] = ts
		}
	}
	for k, ts := range l.byIP {
		if ts = keepSince(ts, since); len(ts) == 0 {
			delete(l.byIP, k)
		} else {
			l.byIP[k] = ts
		}
	}
}

// authClientIP 是限频与审计日志用的客户端 IP。
//
// 只有当连接来自本机回环（= cloudflared 隧道）时才采信 CF-Connecting-IP：生产 Hub 绑
// 127.0.0.1，所有 HTTP 流量都经隧道进来，RemoteAddr 恒为 127.0.0.1，真实来源只在这个头里。
// 自建 Hub 若直接暴露在公网，任何人都能自己写这个头——那时就只认 RemoteAddr，免得
// 换个头就绕过限频。
func authClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); net.ParseIP(cf) != nil {
			return cf
		}
	}
	return host
}
