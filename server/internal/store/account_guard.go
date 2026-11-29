package store

import (
	"database/sql"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
)

const (
	globalTokenVersionKey = "global_token_version"
	guardCacheTTL         = 2 * time.Second
)

type cachedUserGuard struct {
	exists       bool
	disabled     bool
	tokenVersion int64
	expiresAt    time.Time
}

type accountGuardCache struct {
	mu           sync.RWMutex
	users        map[string]cachedUserGuard
	globalVer    int64
	globalLoaded bool
	globalExp    time.Time
}

func newAccountGuardCache() *accountGuardCache {
	return &accountGuardCache{
		users: make(map[string]cachedUserGuard),
	}
}

func (c *accountGuardCache) invalidateUser(userID string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.users, userID)
	c.mu.Unlock()
}

func (c *accountGuardCache) invalidateAll() {
	if c == nil {
		return
	}
	c.mu.Lock()
	clear(c.users)
	c.globalLoaded = false
	c.mu.Unlock()
}

func (s *Store) migrateSecurityAndAnalytics() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS auth_security_logs (
			id         TEXT PRIMARY KEY,
			user_id    TEXT NOT NULL DEFAULT '',
			email      TEXT NOT NULL DEFAULT '',
			event      TEXT NOT NULL,
			success    INTEGER NOT NULL DEFAULT 0,
			ip         TEXT NOT NULL DEFAULT '',
			user_agent TEXT NOT NULL DEFAULT '',
			detail     TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_auth_sec_user_created ON auth_security_logs(user_id, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_auth_sec_created ON auth_security_logs(created_at)`,
		`CREATE TABLE IF NOT EXISTS relay_traffic_monthly (
			user_id    TEXT NOT NULL,
			month      TEXT NOT NULL,
			used_bytes INTEGER NOT NULL DEFAULT 0,
			peak_bps   INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL,
			PRIMARY KEY (user_id, month)
		)`,
		`CREATE TABLE IF NOT EXISTS relay_events (
			id          TEXT PRIMARY KEY,
			user_id     TEXT NOT NULL,
			machine_id  TEXT NOT NULL DEFAULT '',
			kind        TEXT NOT NULL,
			bytes_total INTEGER NOT NULL DEFAULT 0,
			success     INTEGER NOT NULL DEFAULT 1,
			error_code  TEXT NOT NULL DEFAULT '',
			created_at  TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_relay_events_user_created ON relay_events(user_id, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_relay_events_created ON relay_events(created_at)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("security/analytics migration: %w", err)
		}
	}
	// 扩展 usage_records：记录上游首字延迟 ttft_ms 与仅失败时写入的 error_detail。
	s.db.Exec(`ALTER TABLE usage_records ADD COLUMN ttft_ms INTEGER DEFAULT 0`)
	s.db.Exec(`ALTER TABLE usage_records ADD COLUMN error_detail TEXT DEFAULT ''`)
	return nil
}

func (s *Store) getGlobalTokenVersion() (int64, error) {
	now := time.Now()
	if s.guard != nil {
		s.guard.mu.RLock()
		if s.guard.globalLoaded && now.Before(s.guard.globalExp) {
			v := s.guard.globalVer
			s.guard.mu.RUnlock()
			return v, nil
		}
		s.guard.mu.RUnlock()
	}

	var ver int64
	err := s.db.QueryRow(`SELECT value_micro FROM settings WHERE key = ?`, globalTokenVersionKey).Scan(&ver)
	if err == sql.ErrNoRows {
		ver = 0
		err = nil
	}
	if err != nil {
		return 0, err
	}

	if s.guard != nil {
		s.guard.mu.Lock()
		s.guard.globalVer = ver
		s.guard.globalLoaded = true
		s.guard.globalExp = now.Add(guardCacheTTL)
		s.guard.mu.Unlock()
	}
	return ver, nil
}

func (s *Store) getUserGuardState(userID string) (cachedUserGuard, error) {
	now := time.Now()
	if s.guard != nil {
		s.guard.mu.RLock()
		if entry, ok := s.guard.users[userID]; ok && now.Before(entry.expiresAt) {
			s.guard.mu.RUnlock()
			return entry, nil
		}
		s.guard.mu.RUnlock()
	}

	var disabled int
	var tokenVer int64
	err := s.db.QueryRow(`SELECT disabled, token_version FROM users WHERE id = ?`, userID).Scan(&disabled, &tokenVer)
	var out cachedUserGuard
	if err == sql.ErrNoRows {
		out = cachedUserGuard{exists: false, expiresAt: now.Add(guardCacheTTL)}
	} else if err != nil {
		return cachedUserGuard{}, err
	} else {
		out = cachedUserGuard{
			exists:       true,
			disabled:     disabled != 0,
			tokenVersion: tokenVer,
			expiresAt:    now.Add(guardCacheTTL),
		}
	}

	if s.guard != nil {
		s.guard.mu.Lock()
		if len(s.guard.users) > 4096 {
			clear(s.guard.users)
		}
		s.guard.users[userID] = out
		s.guard.mu.Unlock()
	}
	return out, nil
}

// CurrentTokenVersions 实现 auth.TokenStateProvider，供签发令牌时写入最新代际。
func (s *Store) CurrentTokenVersions(userID string) (int64, int64, error) {
	gv, err := s.getGlobalTokenVersion()
	if err != nil {
		return 0, 0, err
	}
	if userID == "" {
		return 0, gv, nil
	}
	ust, err := s.getUserGuardState(userID)
	if err != nil {
		return 0, gv, err
	}
	return ust.tokenVersion, gv, nil
}

// ValidateClaimsState 实现 auth.TokenStateProvider：删号、禁用、单账号吊销、全站吊销一处把关。
func (s *Store) ValidateClaimsState(claims *auth.Claims) (bool, string, error) {
	if claims == nil || claims.UserID == "" {
		return false, "missing user", nil
	}
	gv, err := s.getGlobalTokenVersion()
	if err != nil {
		return true, "", err
	}
	if claims.GlobalVer != gv {
		return false, "session revoked globally", nil
	}
	ust, err := s.getUserGuardState(claims.UserID)
	if err != nil {
		return true, "", err
	}
	if !ust.exists {
		return false, "account no longer exists", nil
	}
	if ust.disabled {
		return false, "account disabled", nil
	}
	if claims.TokenVer != ust.tokenVersion {
		return false, "session revoked", nil
	}
	return true, "", nil
}

// SetUserDisabled 禁用或解禁指定账号；禁用时连带递增 token_version 让已签发令牌立即作废。
func (s *Store) SetUserDisabled(userID string, disabled bool) error {
	var res sql.Result
	var err error
	if disabled {
		res, err = s.db.Exec(
			`UPDATE users SET disabled = 1, token_version = token_version + 1 WHERE id = ?`,
			userID,
		)
	} else {
		res, err = s.db.Exec(`UPDATE users SET disabled = 0 WHERE id = ?`, userID)
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("user not found")
	}
	s.guard.invalidateUser(userID)
	return nil
}

// RevokeUserTokens 递增单账号 token_version，使该账号此前签发的所有 JWT 立即失效。
func (s *Store) RevokeUserTokens(userID string) error {
	res, err := s.db.Exec(`UPDATE users SET token_version = token_version + 1 WHERE id = ?`, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("user not found")
	}
	s.guard.invalidateUser(userID)
	return nil
}

// RevokeAllTokens 原子递增全站 global_token_version，使全站存量 JWT 立即失效且不破坏 2FA 加密密钥。
func (s *Store) RevokeAllTokens() (int64, error) {
	tx, err := s.beginWrite()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	now := timeStr(time.Now().UTC())
	if _, err := tx.Exec(
		`INSERT INTO settings (key, value_micro, updated_at) VALUES (?, 1, ?)
		 ON CONFLICT(key) DO UPDATE SET value_micro = value_micro + 1, updated_at = excluded.updated_at`,
		globalTokenVersionKey, now,
	); err != nil {
		return 0, err
	}
	var next int64
	if err := tx.QueryRow(`SELECT value_micro FROM settings WHERE key = ?`, globalTokenVersionKey).Scan(&next); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	s.guard.invalidateAll()
	return next, nil
}

// AppendSecurityLog 写入一条账号/系统安全审计日志（最佳努力，不阻塞业务主流程）。
func (s *Store) AppendSecurityLog(e models.SecurityLogEntry) {
	id := e.ID
	if id == "" {
		id = "sec_" + newID()[:16]
	}
	at := e.CreatedAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	if len(e.UserAgent) > 256 {
		e.UserAgent = e.UserAgent[:256]
	}
	if len(e.Detail) > 512 {
		e.Detail = e.Detail[:512]
	}
	_, _ = s.db.Exec(
		`INSERT INTO auth_security_logs (id, user_id, email, event, success, ip, user_agent, detail, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, e.UserID, e.Email, e.Event, boolToInt(e.Success), e.IP, e.UserAgent, e.Detail, timeStr(at.UTC()),
	)
}

// ListUserSecurityLogs 查询单个用户的最近安全审计记录（含按 user_id 或其注册邮箱匹配的失败登录）。
func (s *Store) ListUserSecurityLogs(userID, email string, limit int) ([]models.SecurityLogEntry, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var rows *sql.Rows
	var err error
	if email != "" {
		rows, err = s.db.Query(
			`SELECT id, user_id, email, event, success, ip, user_agent, detail, created_at
			 FROM auth_security_logs
			 WHERE user_id = ? OR (user_id = '' AND lower(email) = lower(?))
			 ORDER BY created_at DESC LIMIT ?`,
			userID, email, limit,
		)
	} else {
		rows, err = s.db.Query(
			`SELECT id, user_id, email, event, success, ip, user_agent, detail, created_at
			 FROM auth_security_logs
			 WHERE user_id = ?
			 ORDER BY created_at DESC LIMIT ?`,
			userID, limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSecurityLogs(rows)
}

// ListRecentSecurityLogs 查询全站最近安全事件（供内部运维控制台审计查看）。
func (s *Store) ListRecentSecurityLogs(limit int, onlyFailed bool) ([]models.SecurityLogEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `SELECT id, user_id, email, event, success, ip, user_agent, detail, created_at FROM auth_security_logs`
	if onlyFailed {
		q += ` WHERE success = 0`
	}
	q += ` ORDER BY created_at DESC LIMIT ?`
	rows, err := s.db.Query(q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSecurityLogs(rows)
}

// CountFailedSecurityEventsSince 统计某时间起全站认证失败次数。
func (s *Store) CountFailedSecurityEventsSince(since time.Time) (int, error) {
	var n int
	err := s.db.QueryRow(
		`SELECT COUNT(*) FROM auth_security_logs WHERE success = 0 AND created_at >= ?`,
		timeStr(since.UTC()),
	).Scan(&n)
	return n, err
}

// DatabaseFileSizes 返回主库文件与 WAL 文件字节体积（供运维健康检查展示）。
func (s *Store) DatabaseFileSizes(dbPath string) (dbBytes int64, walBytes int64) {
	if dbPath == "" || dbPath == ":memory:" {
		return 0, 0
	}
	if st, err := os.Stat(dbPath); err == nil {
		dbBytes = st.Size()
	}
	if st, err := os.Stat(dbPath + "-wal"); err == nil {
		walBytes = st.Size()
	}
	return dbBytes, walBytes
}

func scanSecurityLogs(rows *sql.Rows) ([]models.SecurityLogEntry, error) {
	out := make([]models.SecurityLogEntry, 0)
	for rows.Next() {
		var e models.SecurityLogEntry
		var succ int
		var ca string
		if err := rows.Scan(&e.ID, &e.UserID, &e.Email, &e.Event, &succ, &e.IP, &e.UserAgent, &e.Detail, &ca); err != nil {
			return nil, err
		}
		e.Success = succ != 0
		e.CreatedAt = parseTime(ca)
		out = append(out, e)
	}
	return out, rows.Err()
}
