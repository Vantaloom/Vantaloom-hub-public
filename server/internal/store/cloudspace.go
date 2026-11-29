package store

import (
	"database/sql"
	"time"

	"github.com/vantaloom/hub/internal/models"
)

// ── Hub 云空间（Cloud Space，relay-only v1）存储层 ─────────────────────────
//
// 设计见主仓 docs/hub-cloud-space-design.md。表结构在 sqlite.go 的 migrate()。
// 三层门的数据面：账号级开通（grants）、机器级开放（machines.cloud_space_opt_in）、
// 会话令牌（sessions，只存哈希）。所有查询都把 user_id 放进 WHERE——一个有效的 JWT
// 不能靠猜 id 碰到别人账号的任何东西。

// ── 账号级开通（grants）──

// SetCloudSpaceGrant 开通或更新一个用户的云空间（管理员操作）。首次写入记 granted_at，
// 之后只刷新 updated_at。enabled=false = 停用（保留行以留痕）。maxSessions<1 归一到 1。
func (s *Store) SetCloudSpaceGrant(userID string, enabled bool, maxSessions int, expiresAt *time.Time, grantedBy string) error {
	if maxSessions < 1 {
		maxSessions = 1
	}
	now := timeStr(time.Now().UTC())
	var exp any
	if expiresAt != nil {
		exp = timeStr(expiresAt.UTC())
	}
	// 先尝试更新；影响 0 行则插入。SQLite 没有 ON CONFLICT DO UPDATE 的历史包袱，
	// 但这里用「update-then-insert」避免覆盖 granted_at/granted_by。
	res, err := s.db.Exec(
		`UPDATE cloud_space_grants SET enabled = ?, max_sessions = ?, expires_at = ?, updated_at = ? WHERE user_id = ?`,
		boolToInt(enabled), maxSessions, exp, now, userID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	_, err = s.db.Exec(
		`INSERT INTO cloud_space_grants (user_id, enabled, max_sessions, expires_at, granted_by, granted_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		userID, boolToInt(enabled), maxSessions, exp, grantedBy, now, now,
	)
	return err
}

// GetCloudSpaceGrant 返回一个用户的开通记录；没有记录返回 (nil, nil)。
func (s *Store) GetCloudSpaceGrant(userID string) (*models.CloudSpaceGrant, error) {
	row := s.db.QueryRow(
		`SELECT user_id, enabled, max_sessions, expires_at, granted_by, granted_at, updated_at
		 FROM cloud_space_grants WHERE user_id = ?`,
		userID,
	)
	g, err := scanCloudSpaceGrant(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return g, nil
}

// CloudSpaceEnabled 报告一个用户当前是否可用云空间：有开通记录、enabled=1、且未过期。
func (s *Store) CloudSpaceEnabled(userID string) (bool, *models.CloudSpaceGrant, error) {
	g, err := s.GetCloudSpaceGrant(userID)
	if err != nil || g == nil {
		return false, g, err
	}
	if !g.Enabled {
		return false, g, nil
	}
	if g.ExpiresAt != nil && g.ExpiresAt.Before(time.Now().UTC()) {
		return false, g, nil
	}
	return true, g, nil
}

// rowScanner is defined in billing.go (same package) — reuse it here.

func scanCloudSpaceGrant(row rowScanner) (*models.CloudSpaceGrant, error) {
	var g models.CloudSpaceGrant
	var enabled int
	var expiresAt sql.NullString
	var grantedBy sql.NullString
	var grantedAt, updatedAt string
	if err := row.Scan(&g.UserID, &enabled, &g.MaxSessions, &expiresAt, &grantedBy, &grantedAt, &updatedAt); err != nil {
		return nil, err
	}
	g.Enabled = enabled != 0
	if expiresAt.Valid && expiresAt.String != "" {
		t := parseTime(expiresAt.String)
		g.ExpiresAt = &t
	}
	g.GrantedBy = grantedBy.String
	g.GrantedAt = parseTime(grantedAt)
	g.UpdatedAt = parseTime(updatedAt)
	return &g, nil
}

// ListCloudSpaceGrants 列出全部开通记录（管理台用），带用户名/邮箱与活跃会话数。
func (s *Store) ListCloudSpaceGrants() ([]models.CloudSpaceGrantView, error) {
	rows, err := s.db.Query(
		`SELECT g.user_id, g.enabled, g.max_sessions, g.expires_at, g.granted_by, g.granted_at, g.updated_at,
		        u.name, u.email,
		        (SELECT COUNT(*) FROM cloud_space_sessions s
		           WHERE s.user_id = g.user_id AND s.revoked = 0 AND s.expires_at > ?)
		 FROM cloud_space_grants g
		 JOIN users u ON u.id = g.user_id
		 ORDER BY g.updated_at DESC`,
		timeStr(time.Now().UTC()),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.CloudSpaceGrantView
	for rows.Next() {
		var v models.CloudSpaceGrantView
		var enabled int
		var expiresAt, grantedBy sql.NullString
		var grantedAt, updatedAt string
		if err := rows.Scan(&v.UserID, &enabled, &v.MaxSessions, &expiresAt, &grantedBy, &grantedAt, &updatedAt,
			&v.UserName, &v.UserEmail, &v.ActiveSessions); err != nil {
			return nil, err
		}
		v.Enabled = enabled != 0
		if expiresAt.Valid && expiresAt.String != "" {
			t := parseTime(expiresAt.String)
			v.ExpiresAt = &t
		}
		v.GrantedBy = grantedBy.String
		v.GrantedAt = parseTime(grantedAt)
		v.UpdatedAt = parseTime(updatedAt)
		out = append(out, v)
	}
	return out, nil
}

// ── 机器级开放（machines.cloud_space_opt_in）──

// SetMachineCloudSpaceOptIn 设置/清除一台机器的云空间开放标志，OWNER 作用域。
// 返回 false = 机器不存在或不属于该用户（照 UpdateMachineHeartbeat 的 404 语义）。
func (s *Store) SetMachineCloudSpaceOptIn(userID, machineID string, optIn bool) (bool, error) {
	res, err := s.db.Exec(
		`UPDATE machines SET cloud_space_opt_in = ? WHERE id = ? AND user_id = ?`,
		boolToInt(optIn), machineID, userID,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// GetMachineCloudSpaceOptIn 读一台机器的开放标志（随带属主校验）。
// 返回 (optIn, ownerID, found, err)。
func (s *Store) GetMachineCloudSpaceOptIn(machineID string) (optIn bool, ownerID string, found bool, err error) {
	var v int
	err = s.db.QueryRow(
		`SELECT cloud_space_opt_in, user_id FROM machines WHERE id = ?`, machineID,
	).Scan(&v, &ownerID)
	if err == sql.ErrNoRows {
		return false, "", false, nil
	}
	if err != nil {
		return false, "", false, err
	}
	return v != 0, ownerID, true, nil
}

// ── 会话令牌（sessions）──

// CreateCloudSpaceSession 新建一个云空间会话。tokenHash 是 sha256(令牌)（调用方算，
// 本层绝不见明文）。返回含高熵 id 的会话记录。
func (s *Store) CreateCloudSpaceSession(userID, machineID, tokenHash string, ttl time.Duration, clientIP, userAgent string) (*models.CloudSpaceSession, error) {
	now := time.Now().UTC()
	sess := &models.CloudSpaceSession{
		ID:         newID(),
		UserID:     userID,
		MachineID:  machineID,
		CreatedAt:  now,
		ExpiresAt:  now.Add(ttl),
		LastSeenAt: now,
		ClientIP:   clientIP,
		UserAgent:  userAgent,
	}
	_, err := s.db.Exec(
		`INSERT INTO cloud_space_sessions (id, token_hash, user_id, machine_id, created_at, expires_at, last_seen_at, revoked, client_ip, user_agent)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?)`,
		sess.ID, tokenHash, userID, machineID, timeStr(sess.CreatedAt), timeStr(sess.ExpiresAt), timeStr(sess.LastSeenAt), clientIP, userAgent,
	)
	if err != nil {
		return nil, err
	}
	return sess, nil
}

// GetValidCloudSpaceSessionByTokenHash 按令牌哈希查一个**仍然有效**的会话
// （未吊销、未过期）。查不到或失效返回 (nil, nil)。用于独立源上令牌换 cookie 的落地。
func (s *Store) GetValidCloudSpaceSessionByTokenHash(tokenHash string) (*models.CloudSpaceSession, error) {
	row := s.db.QueryRow(
		`SELECT id, user_id, machine_id, created_at, expires_at, last_seen_at, revoked, client_ip, user_agent
		 FROM cloud_space_sessions WHERE token_hash = ?`,
		tokenHash,
	)
	return scanValidSession(row)
}

// GetValidCloudSpaceSessionByID 按 id 查一个**仍然有效**的会话（未吊销、未过期）。
// 查不到或失效返回 (nil, nil)。插件面板通道用它：钥匙只记会话 id，每次请求都现查有效性，
// 会话被吊销 / 过期的那一刻面板也跟着进不去。
func (s *Store) GetValidCloudSpaceSessionByID(id string) (*models.CloudSpaceSession, error) {
	row := s.db.QueryRow(
		`SELECT id, user_id, machine_id, created_at, expires_at, last_seen_at, revoked, client_ip, user_agent
		 FROM cloud_space_sessions WHERE id = ?`,
		id,
	)
	return scanValidSession(row)
}

func scanValidSession(row rowScanner) (*models.CloudSpaceSession, error) {
	var sess models.CloudSpaceSession
	var revoked int
	var createdAt, expiresAt, lastSeen string
	err := row.Scan(&sess.ID, &sess.UserID, &sess.MachineID, &createdAt, &expiresAt, &lastSeen, &revoked, &sess.ClientIP, &sess.UserAgent)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sess.CreatedAt = parseTime(createdAt)
	sess.ExpiresAt = parseTime(expiresAt)
	sess.LastSeenAt = parseTime(lastSeen)
	sess.Revoked = revoked != 0
	if sess.Revoked || sess.ExpiresAt.Before(time.Now().UTC()) {
		return nil, nil
	}
	return &sess, nil
}

// RotateCloudSpaceSessionToken 把会话的令牌哈希从 oldHash 换成 newHash：落地时把链接里
// 的令牌一次性换掉，链接本身随即作废。只有令牌仍是 oldHash、未吊销的那一行会被换，
// 返回是否换成——同一条链接并发落地两次，只有一次成功。
func (s *Store) RotateCloudSpaceSessionToken(id, oldHash, newHash string) (bool, error) {
	res, err := s.db.Exec(
		`UPDATE cloud_space_sessions SET token_hash = ? WHERE id = ? AND token_hash = ? AND revoked = 0`,
		newHash, id, oldHash,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

// TouchCloudSpaceSession 刷新 last_seen_at（best-effort，失败不影响请求）。
func (s *Store) TouchCloudSpaceSession(id string) error {
	_, err := s.db.Exec(`UPDATE cloud_space_sessions SET last_seen_at = ? WHERE id = ?`, timeStr(time.Now().UTC()), id)
	return err
}

// CountActiveCloudSpaceSessions 统计一个用户当前未吊销、未过期的会话数（配额执法用）。
func (s *Store) CountActiveCloudSpaceSessions(userID string) (int, error) {
	var n int
	err := s.db.QueryRow(
		`SELECT COUNT(*) FROM cloud_space_sessions WHERE user_id = ? AND revoked = 0 AND expires_at > ?`,
		userID, timeStr(time.Now().UTC()),
	).Scan(&n)
	return n, err
}

// RevokeOldestCloudSpaceSessions 吊销一个用户最旧的活跃会话，只留最新的 keep 个；返回
// 被吊销的会话 id。新开会话撞上并发上限时用它腾位置（新的顶替旧的）。created_at 只精确
// 到秒，同一秒里按插入顺序（rowid）分先后。
func (s *Store) RevokeOldestCloudSpaceSessions(userID string, keep int) ([]string, error) {
	if keep < 0 {
		keep = 0
	}
	rows, err := s.db.Query(
		`SELECT id FROM cloud_space_sessions WHERE user_id = ? AND revoked = 0 AND expires_at > ?
		 ORDER BY created_at DESC, rowid DESC`,
		userID, timeStr(time.Now().UTC()),
	)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) <= keep {
		return nil, nil
	}
	stale := ids[keep:]
	for _, id := range stale {
		if _, err := s.db.Exec(`UPDATE cloud_space_sessions SET revoked = 1 WHERE id = ?`, id); err != nil {
			return nil, err
		}
	}
	return stale, nil
}

// RevokeCloudSpaceSession 吊销单个会话（按 id）。
func (s *Store) RevokeCloudSpaceSession(id string) error {
	_, err := s.db.Exec(`UPDATE cloud_space_sessions SET revoked = 1 WHERE id = ?`, id)
	return err
}

// RevokeCloudSpaceSessionsForMachine 吊销一台机器的全部活跃会话（opt-out / 删机器）。
// 返回被吊销的会话 id 列表，供调用方断开对应浏览器会话。
func (s *Store) RevokeCloudSpaceSessionsForMachine(machineID string) ([]string, error) {
	return s.revokeSessionsWhere(`machine_id = ? AND revoked = 0`, machineID)
}

// RevokeCloudSpaceSessionsForUser 吊销一个用户的全部活跃会话（管理员停用）。
func (s *Store) RevokeCloudSpaceSessionsForUser(userID string) ([]string, error) {
	return s.revokeSessionsWhere(`user_id = ? AND revoked = 0`, userID)
}

func (s *Store) revokeSessionsWhere(where string, arg string) ([]string, error) {
	rows, err := s.db.Query(`SELECT id FROM cloud_space_sessions WHERE `+where, arg)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if len(ids) == 0 {
		return nil, nil
	}
	if _, err := s.db.Exec(`UPDATE cloud_space_sessions SET revoked = 1 WHERE `+where, arg); err != nil {
		return ids, err
	}
	return ids, nil
}

// DeleteExpiredCloudSessions 删除已过期的会话（GC 调，与 DeleteExpiredTempKeys 同处挂）。
func (s *Store) DeleteExpiredCloudSessions() (int64, error) {
	res, err := s.db.Exec(`DELETE FROM cloud_space_sessions WHERE expires_at <= ?`, timeStr(time.Now().UTC()))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ── 审计（append-only）──

// AppendCloudSpaceAudit 追加一条审计。detail 是自由文本（通常是一小段 JSON 摘要）。
func (s *Store) AppendCloudSpaceAudit(actorID, action, targetUser, targetMachine, detail string) error {
	_, err := s.db.Exec(
		`INSERT INTO cloud_space_audit (id, at, actor_id, action, target_user, target_machine, detail)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		newID(), timeStr(time.Now().UTC()), actorID, action, targetUser, targetMachine, detail,
	)
	return err
}

// ListCloudSpaceAudit 返回最近的审计条目（最新在前），上限 limit。
func (s *Store) ListCloudSpaceAudit(limit int) ([]models.CloudSpaceAuditEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(
		`SELECT id, at, actor_id, action, target_user, target_machine, detail
		 FROM cloud_space_audit ORDER BY at DESC LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.CloudSpaceAuditEntry
	for rows.Next() {
		var e models.CloudSpaceAuditEntry
		var at string
		var tu, tm sql.NullString
		if err := rows.Scan(&e.ID, &at, &e.ActorID, &e.Action, &tu, &tm, &e.Detail); err != nil {
			return nil, err
		}
		e.At = parseTime(at)
		e.TargetUser = tu.String
		e.TargetMachine = tm.String
		out = append(out, e)
	}
	return out, nil
}
