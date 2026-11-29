package official

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 官方渠道的请求鉴权（Vantaloom-hub#6）。
//
// 客户端不持有任何可复制的静态密钥：本机在线时用它的 Hub 登录换一个短期会话，会话
// 密钥只活在两边的内存里（Hub 重启 = 全部作废，客户端在还没收到输出前自动换一个
// 会话重试，用户看不到）。每个请求都带时间戳、一次性随机数与请求体摘要的签名：
//
//	sig = base64url(HMAC-SHA256(secret,
//	        METHOD "\n" PATH "\n" TIMESTAMP_MS "\n" NONCE "\n" hex(sha256(body)) "\n" MACHINE_ID))
//
// 头：X-VMH-Session / X-VMH-Timestamp / X-VMH-Nonce / X-VMH-Signature。
// 签名只在请求开始时校验——正在输出的请求不会因为续期、断线而被掐断。

const (
	HeaderSession   = "X-VMH-Session"
	HeaderTimestamp = "X-VMH-Timestamp"
	HeaderNonce     = "X-VMH-Nonce"
	HeaderSignature = "X-VMH-Signature"
	HeaderRuntime   = "X-Vantaloom-Runtime"

	// SessionTTL 是一个会话的寿命。客户端过了一半就在后台续期。
	SessionTTL = 12 * time.Hour
	// clockSkew 是请求时间戳允许的偏差。
	clockSkew = 5 * time.Minute
	// maxSessionsPerMachine：续期期间新旧会话并存；再多就淘汰最旧的。
	maxSessionsPerMachine = 3
)

var (
	ErrSessionMissing = errors.New("missing session headers")
	ErrSessionUnknown = errors.New("unknown session")
	ErrSessionExpired = errors.New("session expired")
	ErrStaleRequest   = errors.New("request timestamp out of range")
	ErrReplay         = errors.New("nonce reused")
	ErrBadSignature   = errors.New("bad signature")
	ErrRuntimeChanged = errors.New("runtime header does not match the session")
)

// Session 是一个官方渠道会话。
type Session struct {
	ID        string
	UserID    string
	MachineID string
	Runtime   string
	Secret    []byte
	IssuedAt  time.Time
	ExpiresAt time.Time

	nonces map[string]time.Time
}

// SessionStore 是内存里的会话表（并发安全）。
type SessionStore struct {
	mu       sync.Mutex
	sessions map[string]*Session
	now      func() time.Time
}

// NewSessionStore 建一个空会话表。
func NewSessionStore() *SessionStore {
	return &SessionStore{sessions: map[string]*Session{}, now: time.Now}
}

func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Issue 给一台机器开一个新会话。同一台机器最多并存 maxSessionsPerMachine 个（续期时
// 新旧并存，旧的自然过期），超出就淘汰最旧的。
func (st *SessionStore) Issue(userID, machineID, runtime string) *Session {
	now := st.now()
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	sess := &Session{
		ID:        "vmhs_" + randomToken(18),
		UserID:    userID,
		MachineID: machineID,
		Runtime:   runtime,
		Secret:    secret,
		IssuedAt:  now,
		ExpiresAt: now.Add(SessionTTL),
		nonces:    map[string]time.Time{},
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	st.purgeLocked(now)
	var same []*Session
	for _, s := range st.sessions {
		if s.MachineID == machineID {
			same = append(same, s)
		}
	}
	for len(same) >= maxSessionsPerMachine {
		oldest := 0
		for i := range same {
			if same[i].IssuedAt.Before(same[oldest].IssuedAt) {
				oldest = i
			}
		}
		delete(st.sessions, same[oldest].ID)
		same = append(same[:oldest], same[oldest+1:]...)
	}
	st.sessions[sess.ID] = sess
	return sess
}

// purgeLocked 清掉过期会话与过期的一次性随机数。
func (st *SessionStore) purgeLocked(now time.Time) {
	for id, s := range st.sessions {
		if !now.Before(s.ExpiresAt) {
			delete(st.sessions, id)
			continue
		}
		for nonce, at := range s.nonces {
			if now.Sub(at) > 2*clockSkew {
				delete(s.nonces, nonce)
			}
		}
	}
}

// Purge 由后台定时调用。
func (st *SessionStore) Purge() {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.purgeLocked(st.now())
}

// RevokeMachine 作废一台机器的全部会话（机器被删除 / 被隔离）。
func (st *SessionStore) RevokeMachine(machineID string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for id, s := range st.sessions {
		if s.MachineID == machineID {
			delete(st.sessions, id)
		}
	}
}

// RevokeUser 作废一个账号的全部会话（账号被删除 / 禁用 / 吊销）。
func (st *SessionStore) RevokeUser(userID string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for id, s := range st.sessions {
		if s.UserID == userID {
			delete(st.sessions, id)
		}
	}
}

// RevokeAll 作废全站全部官方渠道会话（安全应急一键吊销）。
func (st *SessionStore) RevokeAll() {
	st.mu.Lock()
	defer st.mu.Unlock()
	clear(st.sessions)
}

// Canonical 是签名的原文（客户端与 Hub 必须逐字节一致）。
func Canonical(method, path, timestamp, nonce string, body []byte, machineID string) string {
	sum := sha256.Sum256(body)
	return strings.ToUpper(method) + "\n" + path + "\n" + timestamp + "\n" + nonce + "\n" + hex.EncodeToString(sum[:]) + "\n" + machineID
}

// Sign 算签名（客户端与测试用）。
func Sign(secret []byte, canonical string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(canonical))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// SignedHeaders 是一次请求要带的签名头。
type SignedHeaders struct {
	Session, Timestamp, Nonce, Signature, Runtime string
}

// Verify 校验一次请求。成功返回会话（一次性随机数随即记下，重放会被拒）。
func (st *SessionStore) Verify(method, path string, body []byte, h SignedHeaders) (*Session, error) {
	if h.Session == "" || h.Timestamp == "" || h.Nonce == "" || h.Signature == "" {
		return nil, ErrSessionMissing
	}
	if len(h.Nonce) < 16 || len(h.Nonce) > 128 {
		return nil, ErrBadSignature
	}
	now := st.now()
	ms, err := strconv.ParseInt(h.Timestamp, 10, 64)
	if err != nil {
		return nil, ErrStaleRequest
	}
	ts := time.UnixMilli(ms)
	if ts.Before(now.Add(-clockSkew)) || ts.After(now.Add(clockSkew)) {
		return nil, ErrStaleRequest
	}

	st.mu.Lock()
	defer st.mu.Unlock()
	sess, ok := st.sessions[h.Session]
	if !ok {
		return nil, ErrSessionUnknown
	}
	if !now.Before(sess.ExpiresAt) {
		delete(st.sessions, sess.ID)
		return nil, ErrSessionExpired
	}
	want := Sign(sess.Secret, Canonical(method, path, h.Timestamp, h.Nonce, body, sess.MachineID))
	if !hmac.Equal([]byte(want), []byte(h.Signature)) {
		return nil, ErrBadSignature
	}
	if sess.Runtime != "" && h.Runtime != sess.Runtime {
		return nil, ErrRuntimeChanged
	}
	if _, seen := sess.nonces[h.Nonce]; seen {
		return nil, ErrReplay
	}
	sess.nonces[h.Nonce] = now
	return sess, nil
}

// Limiter 限制同时进行的请求数（每台机器 / 每个账号）。
type Limiter struct {
	mu         sync.Mutex
	perMachine map[string]int
	perUser    map[string]int
	maxMachine int
	maxUser    int
}

// MachineLimit 是每台机器同时进行的请求上限（会话回答里告诉客户端，它在本机排队）。
func (l *Limiter) MachineLimit() int { return l.maxMachine }

// NewLimiter 建一个并发上限。
func NewLimiter(maxPerMachine, maxPerUser int) *Limiter {
	return &Limiter{perMachine: map[string]int{}, perUser: map[string]int{}, maxMachine: maxPerMachine, maxUser: maxPerUser}
}

// Acquire 占一个名额；满了返回 false。成功时必须调用返回的 release。
func (l *Limiter) Acquire(userID, machineID string) (func(), bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.perMachine[machineID] >= l.maxMachine || l.perUser[userID] >= l.maxUser {
		return nil, false
	}
	l.perMachine[machineID]++
	l.perUser[userID]++
	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			if l.perMachine[machineID]--; l.perMachine[machineID] <= 0 {
				delete(l.perMachine, machineID)
			}
			if l.perUser[userID]--; l.perUser[userID] <= 0 {
				delete(l.perUser, userID)
			}
		})
	}, true
}
