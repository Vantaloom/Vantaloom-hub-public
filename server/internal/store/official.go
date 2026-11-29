package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/models"
)

// 官方渠道的存储（Vantaloom-hub#3 #4 #5）：供应商 / 官方模型 / 订阅套餐 / 用户订阅 /
// 计费审计，以及「现有余额一次性清零」那条数据迁移。

var (
	ErrOfficialNotFound    = errors.New("not found")
	ErrOfficialModelExists = errors.New("official model id already exists")
	ErrPlanInUse           = errors.New("plan has active subscriptions")
	ErrNoSubscription      = errors.New("no subscription")
	ErrSubscriptionExpired = errors.New("subscription expired")
	ErrPlanUnavailable     = errors.New("plan no longer exists")
)

// QuotaExceededError 表示某个额度窗口用完了。Window 是 "5h" 或 "7d"。
//
// ExpiresAt 是订阅到期时间：客户端据此判断「等到窗口重置」值不值得（重置在到期之后
// 就等不到了，Vantaloom-hub#8）。
type QuotaExceededError struct {
	Window    string
	ResetsAt  time.Time
	ExpiresAt time.Time
}

// Waitable 报告订阅到期之前等得到这个窗口重置。
func (e *QuotaExceededError) Waitable() bool {
	return e.ResetsAt.Before(e.ExpiresAt)
}

func (e *QuotaExceededError) Error() string {
	return fmt.Sprintf("%s quota exhausted until %s", e.Window, e.ResetsAt.Format(time.RFC3339))
}

const (
	quotaWindow5h = 5 * time.Hour
	quotaWindow7d = 7 * 24 * time.Hour

	// balanceResetMigrationKey 记「2026-10-19 现有余额一次性清零」跑过没有
	// （Vantaloom-hub#5：之前余额用不了，用户裁定清掉）。只跑一次。
	balanceResetMigrationKey = "migration_balance_reset_20261019"
)

func (s *Store) migrateOfficial() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS official_providers (
			id         TEXT PRIMARY KEY,
			name       TEXT NOT NULL,
			base_url   TEXT NOT NULL,
			protocol   TEXT NOT NULL,
			api_key    TEXT NOT NULL DEFAULT '',
			enabled    INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS official_models (
			id                      TEXT PRIMARY KEY,
			provider_id             TEXT NOT NULL,
			upstream_model          TEXT NOT NULL,
			display_name            TEXT NOT NULL DEFAULT '',
			context_k               INTEGER NOT NULL DEFAULT 0,
			price_input_micro       INTEGER NOT NULL DEFAULT 0,
			price_output_micro      INTEGER NOT NULL DEFAULT 0,
			price_cache_read_micro  INTEGER NOT NULL DEFAULT 0,
			price_cache_write_micro INTEGER NOT NULL DEFAULT 0,
			enabled                 INTEGER NOT NULL DEFAULT 1,
			sort_order              INTEGER NOT NULL DEFAULT 0,
			created_at              TEXT NOT NULL,
			updated_at              TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_official_models_provider ON official_models(provider_id)`,
		`CREATE TABLE IF NOT EXISTS subscription_plans (
			id            TEXT PRIMARY KEY,
			name          TEXT NOT NULL,
			description   TEXT NOT NULL DEFAULT '',
			quota_5h_micro INTEGER NOT NULL DEFAULT 0,
			quota_7d_micro INTEGER NOT NULL DEFAULT 0,
			cycle_days    INTEGER NOT NULL DEFAULT 30,
			listed        INTEGER NOT NULL DEFAULT 1,
			sort_order    INTEGER NOT NULL DEFAULT 0,
			created_at    TEXT NOT NULL,
			updated_at    TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS user_subscriptions (
			user_id         TEXT PRIMARY KEY,
			plan_id         TEXT NOT NULL,
			started_at      TEXT NOT NULL,
			expires_at      TEXT NOT NULL,
			win5_start      TEXT NOT NULL DEFAULT '',
			win5_used_micro INTEGER NOT NULL DEFAULT 0,
			win7_start      TEXT NOT NULL,
			win7_used_micro INTEGER NOT NULL DEFAULT 0,
			updated_at      TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_user_subscriptions_plan ON user_subscriptions(plan_id)`,
		// 计费审计（append-only）：充值、按套餐重置、套餐增删改、余额清零。
		`CREATE TABLE IF NOT EXISTS billing_audit (
			id          TEXT PRIMARY KEY,
			at          TEXT NOT NULL,
			actor_id    TEXT NOT NULL,
			action      TEXT NOT NULL,
			target_user TEXT NOT NULL DEFAULT '',
			detail      TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_billing_audit_at ON billing_audit(at)`,
		// 写锁占位表：读-改-写的事务先在这里写一下，把 SQLite 的写锁拿在手里再读，
		// 否则 WAL 下「读到一半别人写了」会让升级写锁直接失败（SQLITE_BUSY_SNAPSHOT，
		// busy_timeout 救不了）。
		`CREATE TABLE IF NOT EXISTS write_lock (id INTEGER PRIMARY KEY)`,
		// 文本类设置（settings 表只存整数）：目前只有官方渠道的云端系统提示。
		`CREATE TABLE IF NOT EXISTS hub_texts (
			key        TEXT PRIMARY KEY,
			value      TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("official migration: %w", err)
		}
	}
	// 兑换码分两类：余额码 / 套餐码。存量行都是余额码。
	s.db.Exec(`ALTER TABLE redemption_codes ADD COLUMN kind TEXT NOT NULL DEFAULT 'balance'`)
	s.db.Exec(`ALTER TABLE redemption_codes ADD COLUMN plan_id TEXT NOT NULL DEFAULT ''`)
	if err := s.migrateOfficialJev(); err != nil {
		return err
	}
	return s.resetBalancesOnce()
}

// resetBalancesOnce 把所有用户余额清零，只跑一次（settings 里记标记）。
func (s *Store) resetBalancesOnce() error {
	var done int64
	err := s.db.QueryRow(`SELECT value_micro FROM settings WHERE key = ?`, balanceResetMigrationKey).Scan(&done)
	if err == nil {
		return nil
	}
	if err != sql.ErrNoRows {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := timeStr(time.Now().UTC())
	res, err := tx.Exec(`UPDATE user_balance SET balance_micro = 0, updated_at = ? WHERE balance_micro != 0`, now)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if _, err := tx.Exec(`INSERT INTO settings (key, value_micro, updated_at) VALUES (?, 1, ?)`, balanceResetMigrationKey, now); err != nil {
		return err
	}
	if _, err := tx.Exec(
		`INSERT INTO billing_audit (id, at, actor_id, action, detail) VALUES (?, ?, 'system', 'balance-reset-all', ?)`,
		newID(), now, fmt.Sprintf("一次性清零现有余额（Vantaloom-hub#5），影响 %d 个账号", n),
	); err != nil {
		return err
	}
	return tx.Commit()
}

// GetHubText 读一条文本设置；没设过返回 ("", false, nil)。
func (s *Store) GetHubText(key string) (string, bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM hub_texts WHERE key = ?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

// SetHubText 写一条文本设置，并记审计。
func (s *Store) SetHubText(adminID, key, value string) error {
	tx, err := s.beginWrite()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO hub_texts (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, value, timeStr(time.Now().UTC())); err != nil {
		return err
	}
	if err := appendBillingAudit(tx, adminID, "text-set", "", key); err != nil {
		return err
	}
	return tx.Commit()
}

// UserBillingRow 是管理页「用户」列表里每个账号的余额与订阅摘要。
type UserBillingRow struct {
	UserID       string     `json:"userId"`
	BalanceMicro int64      `json:"balanceMicro"`
	PlanID       string     `json:"planId,omitempty"`
	ExpiresAt    *time.Time `json:"expiresAt,omitempty"`
}

// ListUserBilling 返回所有有余额或订阅记录的账号的摘要。
func (s *Store) ListUserBilling() ([]UserBillingRow, error) {
	rows, err := s.db.Query(`
		SELECT u.id, COALESCE(b.balance_micro, 0), COALESCE(sub.plan_id, ''), COALESCE(sub.expires_at, '')
		FROM users u
		LEFT JOIN user_balance b ON b.user_id = u.id
		LEFT JOIN user_subscriptions sub ON sub.user_id = u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserBillingRow{}
	for rows.Next() {
		var r UserBillingRow
		var expires string
		if err := rows.Scan(&r.UserID, &r.BalanceMicro, &r.PlanID, &expires); err != nil {
			return nil, err
		}
		if expires != "" {
			t := parseTime(expires)
			r.ExpiresAt = &t
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// beginWrite 开一个事务并立刻拿到写锁（见 write_lock 表的说明）。
func (s *Store) beginWrite() (*sql.Tx, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO write_lock (id) VALUES (1)`); err != nil {
		tx.Rollback()
		return nil, err
	}
	return tx, nil
}

func appendBillingAudit(tx *sql.Tx, actor, action, targetUser, detail string) error {
	_, err := tx.Exec(
		`INSERT INTO billing_audit (id, at, actor_id, action, target_user, detail) VALUES (?, ?, ?, ?, ?, ?)`,
		newID(), timeStr(time.Now().UTC()), actor, action, targetUser, detail,
	)
	return err
}

// BillingAuditEntry 是一条计费审计。
type BillingAuditEntry struct {
	ID         string    `json:"id"`
	At         time.Time `json:"at"`
	ActorID    string    `json:"actorId"`
	Action     string    `json:"action"`
	TargetUser string    `json:"targetUser"`
	Detail     string    `json:"detail"`
}

// ListBillingAudit 返回最近 limit 条计费审计（新的在前）。
func (s *Store) ListBillingAudit(limit int) ([]BillingAuditEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(
		`SELECT id, at, actor_id, action, target_user, detail FROM billing_audit ORDER BY at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BillingAuditEntry{}
	for rows.Next() {
		var e BillingAuditEntry
		var at string
		if err := rows.Scan(&e.ID, &at, &e.ActorID, &e.Action, &e.TargetUser, &e.Detail); err != nil {
			return nil, err
		}
		e.At = parseTime(at)
		out = append(out, e)
	}
	return out, rows.Err()
}

// AdminAdjustBalance 由管理员给用户加（正）/ 扣（负）余额，并记审计。
func (s *Store) AdminAdjustBalance(adminID, userID string, micro int64, note string) (int64, error) {
	tx, err := s.beginWrite()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(
		`INSERT INTO user_balance (user_id, balance_micro, updated_at)
		 VALUES (?, ?, ?)
		 ON CONFLICT(user_id) DO UPDATE SET
		   balance_micro = balance_micro + excluded.balance_micro,
		   updated_at = excluded.updated_at`,
		userID, micro, timeStr(time.Now().UTC()),
	); err != nil {
		return 0, err
	}
	var bal int64
	if err := tx.QueryRow(`SELECT balance_micro FROM user_balance WHERE user_id = ?`, userID).Scan(&bal); err != nil {
		return 0, err
	}
	detail := fmt.Sprintf("%+.6f USD，余额 %.6f USD；备注：%s", float64(micro)/1e6, float64(bal)/1e6, note)
	if err := appendBillingAudit(tx, adminID, "balance-adjust", userID, detail); err != nil {
		return 0, err
	}
	return bal, tx.Commit()
}

// ── Providers ──

func scanOfficialProvider(sc rowScanner) (models.OfficialProvider, error) {
	var p models.OfficialProvider
	var enabled int
	var createdAt, updatedAt string
	if err := sc.Scan(&p.ID, &p.Name, &p.BaseURL, &p.Protocol, &p.APIKey, &enabled, &createdAt, &updatedAt); err != nil {
		return p, err
	}
	p.APIKeySet = p.APIKey != ""
	p.Enabled = enabled != 0
	p.CreatedAt = parseTime(createdAt)
	p.UpdatedAt = parseTime(updatedAt)
	return p, nil
}

const officialProviderCols = `id, name, base_url, protocol, api_key, enabled, created_at, updated_at`

// ListOfficialProviders 列出全部供应商（含密钥：调用方出门前必须只给 APIKeySet）。
func (s *Store) ListOfficialProviders() ([]models.OfficialProvider, error) {
	rows, err := s.db.Query(`SELECT ` + officialProviderCols + ` FROM official_providers ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.OfficialProvider{}
	for rows.Next() {
		p, err := scanOfficialProvider(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetOfficialProvider 取一个供应商（含密钥）。
func (s *Store) GetOfficialProvider(id string) (models.OfficialProvider, error) {
	p, err := scanOfficialProvider(s.db.QueryRow(`SELECT `+officialProviderCols+` FROM official_providers WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return p, ErrOfficialNotFound
	}
	return p, err
}

// SaveOfficialProvider 新建（ID 为空）或更新供应商。APIKey 为空 = 保留原密钥。
func (s *Store) SaveOfficialProvider(p models.OfficialProvider) (models.OfficialProvider, error) {
	now := timeStr(time.Now().UTC())
	if p.ID == "" {
		p.ID = newID()
		if _, err := s.db.Exec(
			`INSERT INTO official_providers (`+officialProviderCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			p.ID, p.Name, p.BaseURL, p.Protocol, p.APIKey, boolToInt(p.Enabled), now, now,
		); err != nil {
			return p, err
		}
		return s.GetOfficialProvider(p.ID)
	}
	res, err := s.db.Exec(
		`UPDATE official_providers SET name = ?, base_url = ?, protocol = ?,
		   api_key = CASE WHEN ? = '' THEN api_key ELSE ? END,
		   enabled = ?, updated_at = ?
		 WHERE id = ?`,
		p.Name, p.BaseURL, p.Protocol, p.APIKey, p.APIKey, boolToInt(p.Enabled), now, p.ID,
	)
	if err != nil {
		return p, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return p, ErrOfficialNotFound
	}
	return s.GetOfficialProvider(p.ID)
}

// DeleteOfficialProvider 删除供应商及其名下全部官方模型。
func (s *Store) DeleteOfficialProvider(id string) error {
	tx, err := s.beginWrite()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM official_models WHERE provider_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM official_providers WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// ── Official models ──

const officialModelCols = `id, provider_id, upstream_model, display_name, context_k,
	price_input_micro, price_output_micro, price_cache_read_micro, price_cache_write_micro,
	enabled, sort_order, created_at, updated_at`

func scanOfficialModel(sc rowScanner) (models.OfficialModel, error) {
	var m models.OfficialModel
	var enabled int
	var createdAt, updatedAt string
	if err := sc.Scan(&m.ID, &m.ProviderID, &m.UpstreamModel, &m.DisplayName, &m.ContextK,
		&m.PriceInputMicro, &m.PriceOutputMicro, &m.PriceCacheReadMicro, &m.PriceCacheWriteMicro,
		&enabled, &m.SortOrder, &createdAt, &updatedAt); err != nil {
		return m, err
	}
	m.Enabled = enabled != 0
	m.CreatedAt = parseTime(createdAt)
	m.UpdatedAt = parseTime(updatedAt)
	return m, nil
}

// ListOfficialModels 列出官方模型（排序 + id）。enabledOnly 只给启用的。
func (s *Store) ListOfficialModels(enabledOnly bool) ([]models.OfficialModel, error) {
	q := `SELECT ` + officialModelCols + ` FROM official_models`
	if enabledOnly {
		q += ` WHERE enabled = 1`
	}
	q += ` ORDER BY sort_order ASC, id ASC`
	rows, err := s.db.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.OfficialModel{}
	for rows.Next() {
		m, err := scanOfficialModel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetOfficialModel 取一个官方模型。
func (s *Store) GetOfficialModel(id string) (models.OfficialModel, error) {
	m, err := scanOfficialModel(s.db.QueryRow(`SELECT `+officialModelCols+` FROM official_models WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return m, ErrOfficialNotFound
	}
	return m, err
}

// SaveOfficialModel 新建或更新一个官方模型。oldID 非空且与 m.ID 不同 = 改名
// （新名字已被占用时返回 ErrOfficialModelExists）。oldID 为空 = 新建（同名已存在同样报错）。
func (s *Store) SaveOfficialModel(oldID string, m models.OfficialModel) (models.OfficialModel, error) {
	tx, err := s.beginWrite()
	if err != nil {
		return m, err
	}
	defer tx.Rollback()
	now := timeStr(time.Now().UTC())
	createdAt := now
	if oldID != "" {
		var existing string
		if err := tx.QueryRow(`SELECT created_at FROM official_models WHERE id = ?`, oldID).Scan(&existing); err == sql.ErrNoRows {
			return m, ErrOfficialNotFound
		} else if err != nil {
			return m, err
		}
		createdAt = existing
	}
	if oldID == "" || oldID != m.ID {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM official_models WHERE id = ?`, m.ID).Scan(&n); err != nil {
			return m, err
		}
		if n > 0 {
			return m, ErrOfficialModelExists
		}
	}
	if oldID != "" {
		if _, err := tx.Exec(`DELETE FROM official_models WHERE id = ?`, oldID); err != nil {
			return m, err
		}
	}
	if _, err := tx.Exec(
		`INSERT INTO official_models (`+officialModelCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.ProviderID, m.UpstreamModel, m.DisplayName, m.ContextK,
		m.PriceInputMicro, m.PriceOutputMicro, m.PriceCacheReadMicro, m.PriceCacheWriteMicro,
		boolToInt(m.Enabled), m.SortOrder, createdAt, now,
	); err != nil {
		return m, err
	}
	if err := tx.Commit(); err != nil {
		return m, err
	}
	return s.GetOfficialModel(m.ID)
}

// DeleteOfficialModel 删除一个官方模型。
func (s *Store) DeleteOfficialModel(id string) error {
	_, err := s.db.Exec(`DELETE FROM official_models WHERE id = ?`, id)
	return err
}

// ── Plans ──

const planCols = `id, name, description, quota_5h_micro, quota_7d_micro, cycle_days, listed, sort_order, created_at, updated_at`

func scanPlan(sc rowScanner) (models.SubscriptionPlan, error) {
	var p models.SubscriptionPlan
	var listed int
	var createdAt, updatedAt string
	if err := sc.Scan(&p.ID, &p.Name, &p.Description, &p.Quota5hMicro, &p.Quota7dMicro, &p.CycleDays,
		&listed, &p.SortOrder, &createdAt, &updatedAt); err != nil {
		return p, err
	}
	p.Listed = listed != 0
	p.CreatedAt = parseTime(createdAt)
	p.UpdatedAt = parseTime(updatedAt)
	return p, nil
}

// ListPlans 列出套餐。listedOnly 只给上架的。
func (s *Store) ListPlans(listedOnly bool) ([]models.SubscriptionPlan, error) {
	q := `SELECT ` + planCols + ` FROM subscription_plans`
	if listedOnly {
		q += ` WHERE listed = 1`
	}
	q += ` ORDER BY sort_order ASC, created_at ASC`
	rows, err := s.db.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.SubscriptionPlan{}
	for rows.Next() {
		p, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPlan 取一个套餐。
func (s *Store) GetPlan(id string) (models.SubscriptionPlan, error) {
	p, err := scanPlan(s.db.QueryRow(`SELECT `+planCols+` FROM subscription_plans WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return p, ErrOfficialNotFound
	}
	return p, err
}

// SavePlan 新建（ID 为空）或更新套餐，并记审计。
func (s *Store) SavePlan(adminID string, p models.SubscriptionPlan) (models.SubscriptionPlan, error) {
	tx, err := s.beginWrite()
	if err != nil {
		return p, err
	}
	defer tx.Rollback()
	now := timeStr(time.Now().UTC())
	action := "plan-update"
	if p.ID == "" {
		p.ID = newID()
		action = "plan-create"
		if _, err := tx.Exec(`INSERT INTO subscription_plans (`+planCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			p.ID, p.Name, p.Description, p.Quota5hMicro, p.Quota7dMicro, p.CycleDays, boolToInt(p.Listed), p.SortOrder, now, now,
		); err != nil {
			return p, err
		}
	} else {
		res, err := tx.Exec(`UPDATE subscription_plans SET name = ?, description = ?, quota_5h_micro = ?, quota_7d_micro = ?,
			cycle_days = ?, listed = ?, sort_order = ?, updated_at = ? WHERE id = ?`,
			p.Name, p.Description, p.Quota5hMicro, p.Quota7dMicro, p.CycleDays, boolToInt(p.Listed), p.SortOrder, now, p.ID)
		if err != nil {
			return p, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return p, ErrOfficialNotFound
		}
	}
	detail := fmt.Sprintf("%s：5 小时 %.2f USD / 7 天 %.2f USD / 周期 %d 天 / 上架 %v",
		p.Name, float64(p.Quota5hMicro)/1e6, float64(p.Quota7dMicro)/1e6, p.CycleDays, p.Listed)
	if err := appendBillingAudit(tx, adminID, action, "", detail); err != nil {
		return p, err
	}
	if err := tx.Commit(); err != nil {
		return p, err
	}
	return s.GetPlan(p.ID)
}

// DeletePlan 删除套餐。还有有效订阅在用时拒绝（ErrPlanInUse）——下架即可。
func (s *Store) DeletePlan(adminID, id string) error {
	tx, err := s.beginWrite()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM user_subscriptions WHERE plan_id = ? AND expires_at > ?`,
		id, timeStr(time.Now().UTC())).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ErrPlanInUse
	}
	var name string
	if err := tx.QueryRow(`SELECT name FROM subscription_plans WHERE id = ?`, id).Scan(&name); err == sql.ErrNoRows {
		return ErrOfficialNotFound
	} else if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM subscription_plans WHERE id = ?`, id); err != nil {
		return err
	}
	if err := appendBillingAudit(tx, adminID, "plan-delete", "", name); err != nil {
		return err
	}
	return tx.Commit()
}

// CountActiveSubscriptions 按套餐数一下有效订阅（管理页显示）。
func (s *Store) CountActiveSubscriptions() (map[string]int, error) {
	rows, err := s.db.Query(`SELECT plan_id, COUNT(*) FROM user_subscriptions WHERE expires_at > ? GROUP BY plan_id`,
		timeStr(time.Now().UTC()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// ── Subscriptions ──

const subCols = `user_id, plan_id, started_at, expires_at, win5_start, win5_used_micro, win7_start, win7_used_micro, updated_at`

func scanSubscription(sc rowScanner) (models.UserSubscription, error) {
	var u models.UserSubscription
	var started, expires, win5, win7, updated string
	if err := sc.Scan(&u.UserID, &u.PlanID, &started, &expires, &win5, &u.Win5UsedMicro, &win7, &u.Win7UsedMicro, &updated); err != nil {
		return u, err
	}
	u.StartedAt = parseTime(started)
	u.ExpiresAt = parseTime(expires)
	if win5 != "" {
		u.Win5Start = parseTime(win5)
	}
	u.Win7Start = parseTime(win7)
	u.UpdatedAt = parseTime(updated)
	return u, nil
}

func optTimeStr(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return timeStr(t)
}

func writeSubscription(tx *sql.Tx, u models.UserSubscription) error {
	_, err := tx.Exec(
		`INSERT INTO user_subscriptions (`+subCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(user_id) DO UPDATE SET plan_id = excluded.plan_id, started_at = excluded.started_at,
		   expires_at = excluded.expires_at, win5_start = excluded.win5_start, win5_used_micro = excluded.win5_used_micro,
		   win7_start = excluded.win7_start, win7_used_micro = excluded.win7_used_micro, updated_at = excluded.updated_at`,
		u.UserID, u.PlanID, timeStr(u.StartedAt), timeStr(u.ExpiresAt), optTimeStr(u.Win5Start), u.Win5UsedMicro,
		timeStr(u.Win7Start), u.Win7UsedMicro, timeStr(time.Now().UTC()),
	)
	return err
}

// RollQuotaWindows 把订阅的两个额度窗口推进到 now：
//   - 7 天窗口从开通时刻起每满 7 天清零（锚点按整 7 天往前推，不漂移）；
//   - 5 小时窗口过期就关掉；start5h=true 时，窗口外的这一次使用开启一个新窗口。
//
// 纯函数，单测钉住。
func RollQuotaWindows(u models.UserSubscription, now time.Time, start5h bool) models.UserSubscription {
	if !u.Win7Start.IsZero() && !now.Before(u.Win7Start.Add(quotaWindow7d)) {
		periods := now.Sub(u.Win7Start) / quotaWindow7d
		u.Win7Start = u.Win7Start.Add(periods * quotaWindow7d)
		u.Win7UsedMicro = 0
	}
	if !u.Win5Start.IsZero() && !now.Before(u.Win5Start.Add(quotaWindow5h)) {
		u.Win5Start = time.Time{}
		u.Win5UsedMicro = 0
	}
	if start5h && u.Win5Start.IsZero() {
		u.Win5Start = now
		u.Win5UsedMicro = 0
	}
	return u
}

// subscriptionStatusOf 把订阅 + 套餐装成给用户看的样子（不改库）。
func subscriptionStatusOf(u models.UserSubscription, plan models.SubscriptionPlan, now time.Time) models.SubscriptionStatus {
	rolled := RollQuotaWindows(u, now, false)
	started, expires := rolled.StartedAt, rolled.ExpiresAt
	st := models.SubscriptionStatus{
		Active:    now.Before(rolled.ExpiresAt),
		Plan:      &plan,
		StartedAt: &started,
		ExpiresAt: &expires,
	}
	st.Expired = !st.Active
	st.Window5h = quotaWindowView(plan.Quota5hMicro, rolled.Win5UsedMicro, rolled.Win5Start, quotaWindow5h)
	st.Window7d = quotaWindowView(plan.Quota7dMicro, rolled.Win7UsedMicro, rolled.Win7Start, quotaWindow7d)
	return st
}

func quotaWindowView(limit, used int64, start time.Time, span time.Duration) models.QuotaWindow {
	w := models.QuotaWindow{LimitMicro: limit, UsedMicro: used, RemainingMicro: limit - used}
	if w.RemainingMicro < 0 {
		w.RemainingMicro = 0
	}
	if !start.IsZero() {
		reset := start.Add(span)
		w.ResetsAt = &reset
	}
	return w
}

// SubscriptionStatus 返回用户当前订阅（没有订阅 = Active=false、Plan=nil）。
func (s *Store) SubscriptionStatus(userID string, now time.Time) (models.SubscriptionStatus, error) {
	u, err := scanSubscription(s.db.QueryRow(`SELECT `+subCols+` FROM user_subscriptions WHERE user_id = ?`, userID))
	if err == sql.ErrNoRows {
		return models.SubscriptionStatus{}, nil
	}
	if err != nil {
		return models.SubscriptionStatus{}, err
	}
	plan, err := s.GetPlan(u.PlanID)
	if errors.Is(err, ErrOfficialNotFound) {
		// 套餐被删了（只有过期的才删得掉）：按过期处理。
		return models.SubscriptionStatus{Expired: true}, nil
	}
	if err != nil {
		return models.SubscriptionStatus{}, err
	}
	return subscriptionStatusOf(u, plan, now), nil
}

// BeginOfficialUsage 是一次官方渠道请求开始前的额度检查：订阅有效、两个窗口都还有
// 余量才放行。窗口外的这次使用会开启新的 5 小时窗口（所以要写库）。
func (s *Store) BeginOfficialUsage(userID string, now time.Time) (models.SubscriptionStatus, error) {
	tx, err := s.beginWrite()
	if err != nil {
		return models.SubscriptionStatus{}, err
	}
	defer tx.Rollback()
	u, err := scanSubscription(tx.QueryRow(`SELECT `+subCols+` FROM user_subscriptions WHERE user_id = ?`, userID))
	if err == sql.ErrNoRows {
		return models.SubscriptionStatus{}, ErrNoSubscription
	}
	if err != nil {
		return models.SubscriptionStatus{}, err
	}
	if !now.Before(u.ExpiresAt) {
		return models.SubscriptionStatus{}, ErrSubscriptionExpired
	}
	plan, err := scanPlan(tx.QueryRow(`SELECT `+planCols+` FROM subscription_plans WHERE id = ?`, u.PlanID))
	if err == sql.ErrNoRows {
		return models.SubscriptionStatus{}, ErrPlanUnavailable
	}
	if err != nil {
		return models.SubscriptionStatus{}, err
	}
	// 先看 7 天窗口（它满了的话开 5 小时窗口也没用，别为一次注定被拒的请求开窗）。
	peek := RollQuotaWindows(u, now, false)
	if peek.Win7UsedMicro >= plan.Quota7dMicro {
		return models.SubscriptionStatus{}, &QuotaExceededError{Window: "7d", ResetsAt: peek.Win7Start.Add(quotaWindow7d), ExpiresAt: u.ExpiresAt}
	}
	rolled := RollQuotaWindows(u, now, true)
	if rolled.Win5UsedMicro >= plan.Quota5hMicro {
		return models.SubscriptionStatus{}, &QuotaExceededError{Window: "5h", ResetsAt: rolled.Win5Start.Add(quotaWindow5h), ExpiresAt: u.ExpiresAt}
	}
	if rolled != u {
		if err := writeSubscription(tx, rolled); err != nil {
			return models.SubscriptionStatus{}, err
		}
		if err := tx.Commit(); err != nil {
			return models.SubscriptionStatus{}, err
		}
	}
	return subscriptionStatusOf(rolled, plan, now), nil
}

// ChargeOfficialUsage 把一次请求的真实费用记到两个窗口上（请求结束时调用）。
func (s *Store) ChargeOfficialUsage(userID string, costMicro int64, now time.Time) error {
	if costMicro <= 0 {
		return nil
	}
	tx, err := s.beginWrite()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	u, err := scanSubscription(tx.QueryRow(`SELECT `+subCols+` FROM user_subscriptions WHERE user_id = ?`, userID))
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	// 请求可能跨过窗口边界（长输出）：先推进，再记到当前窗口上。
	u = RollQuotaWindows(u, now, true)
	u.Win5UsedMicro += costMicro
	u.Win7UsedMicro += costMicro
	if err := writeSubscription(tx, u); err != nil {
		return err
	}
	return tx.Commit()
}

// ResetPlanWeeklyQuota 把一个套餐所有有效订阅的 7 天已用额度清零，7 天倒计时从 now
// 重新起算满 7 天（Vantaloom-hub#4，类似 GPT 的 reset card）。返回影响的订阅数。
func (s *Store) ResetPlanWeeklyQuota(adminID, planID string, now time.Time) (int64, error) {
	tx, err := s.beginWrite()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var name string
	if err := tx.QueryRow(`SELECT name FROM subscription_plans WHERE id = ?`, planID).Scan(&name); err == sql.ErrNoRows {
		return 0, ErrOfficialNotFound
	} else if err != nil {
		return 0, err
	}
	nowStr := timeStr(now)
	res, err := tx.Exec(`UPDATE user_subscriptions SET win7_used_micro = 0, win7_start = ?, updated_at = ?
		WHERE plan_id = ? AND expires_at > ?`, nowStr, nowStr, planID, nowStr)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if err := appendBillingAudit(tx, adminID, "plan-reset-7d", "", fmt.Sprintf("%s：重置 %d 个有效订阅的 7 天额度", name, n)); err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

// applyPlanCode 在兑换事务里开通 / 续期套餐：
//   - 没有订阅、已过期、或换了套餐：立即生效，周期从 now 起算，两个窗口都从零开始；
//   - 同一套餐还在有效期：到期时间顺延一个周期，窗口不动。
func applyPlanCode(tx *sql.Tx, userID string, plan models.SubscriptionPlan, now time.Time) (models.UserSubscription, error) {
	cycle := time.Duration(plan.CycleDays) * 24 * time.Hour
	u, err := scanSubscription(tx.QueryRow(`SELECT `+subCols+` FROM user_subscriptions WHERE user_id = ?`, userID))
	switch {
	case err == nil && u.PlanID == plan.ID && now.Before(u.ExpiresAt):
		u.ExpiresAt = u.ExpiresAt.Add(cycle)
	case err == nil || err == sql.ErrNoRows:
		u = models.UserSubscription{
			UserID: userID, PlanID: plan.ID,
			StartedAt: now, ExpiresAt: now.Add(cycle),
			Win7Start: now,
		}
	default:
		return u, err
	}
	return u, writeSubscription(tx, u)
}

// RedeemResult 是一次兑换的结果。
type RedeemResult struct {
	Kind         string                     `json:"kind"`
	ValueMicro   int64                      `json:"valueMicro,omitempty"`
	BalanceMicro int64                      `json:"balanceMicro"`
	Subscription *models.SubscriptionStatus `json:"subscription,omitempty"`
}

// RedeemAnyCode 兑换一个码（余额码或套餐码）。码不存在 / 已用过返回对应错误；
// 套餐码对应的套餐已被删除时返回 ErrPlanUnavailable（码不作废）。
func (s *Store) RedeemAnyCode(code, userID string, now time.Time) (RedeemResult, error) {
	code = strings.TrimSpace(code)
	tx, err := s.beginWrite()
	if err != nil {
		return RedeemResult{}, err
	}
	defer tx.Rollback()

	var kind, planID string
	var valueMicro int64
	var redeemedBy sql.NullString
	err = tx.QueryRow(`SELECT kind, plan_id, value_micro, redeemed_by FROM redemption_codes WHERE code = ?`, code).
		Scan(&kind, &planID, &valueMicro, &redeemedBy)
	if err == sql.ErrNoRows {
		return RedeemResult{}, ErrCodeNotFound
	}
	if err != nil {
		return RedeemResult{}, err
	}
	if redeemedBy.Valid && redeemedBy.String != "" {
		return RedeemResult{}, ErrCodeAlreadyUsed
	}
	nowStr := timeStr(now)
	out := RedeemResult{Kind: kind}
	switch kind {
	case models.RedemptionKindPlan:
		plan, err := scanPlan(tx.QueryRow(`SELECT `+planCols+` FROM subscription_plans WHERE id = ?`, planID))
		if err == sql.ErrNoRows {
			return RedeemResult{}, ErrPlanUnavailable
		}
		if err != nil {
			return RedeemResult{}, err
		}
		sub, err := applyPlanCode(tx, userID, plan, now)
		if err != nil {
			return RedeemResult{}, err
		}
		status := subscriptionStatusOf(sub, plan, now)
		out.Subscription = &status
	default:
		out.Kind = models.RedemptionKindBalance
		out.ValueMicro = valueMicro
		if _, err := tx.Exec(
			`INSERT INTO user_balance (user_id, balance_micro, updated_at) VALUES (?, ?, ?)
			 ON CONFLICT(user_id) DO UPDATE SET balance_micro = balance_micro + excluded.balance_micro,
			   updated_at = excluded.updated_at`,
			userID, valueMicro, nowStr,
		); err != nil {
			return RedeemResult{}, err
		}
	}
	if _, err := tx.Exec(`UPDATE redemption_codes SET redeemed_by = ?, redeemed_at = ? WHERE code = ?`, userID, nowStr, code); err != nil {
		return RedeemResult{}, err
	}
	if err := tx.QueryRow(`SELECT COALESCE((SELECT balance_micro FROM user_balance WHERE user_id = ?), 0)`, userID).
		Scan(&out.BalanceMicro); err != nil {
		return RedeemResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return RedeemResult{}, err
	}
	return out, nil
}
