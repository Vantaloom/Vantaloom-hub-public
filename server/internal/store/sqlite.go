package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/models"

	_ "modernc.org/sqlite"
)

type Store struct {
	db    *sql.DB
	Usage *UsageWriter
	guard *accountGuardCache
}

func New(dbPath string) (*Store, error) {
	sep := "?"
	if strings.Contains(dbPath, "?") {
		sep = "&"
	}
	dsn := dbPath + sep + "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	if dbPath == ":memory:" || strings.Contains(dbPath, "mode=memory") {
		db.SetMaxOpenConns(1)
	} else {
		db.SetMaxOpenConns(8)
		db.SetMaxIdleConns(4)
	}

	s := &Store{
		db:    db,
		guard: newAccountGuardCache(),
	}
	if err := s.migrate(); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	s.Usage = NewUsageWriter(s)
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	migrations := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			email TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS machines (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL REFERENCES users(id),
			name TEXT NOT NULL,
			platform TEXT NOT NULL DEFAULT '',
			arch TEXT NOT NULL DEFAULT '',
			public_ip TEXT,
			local_ip TEXT NOT NULL DEFAULT '',
			last_heartbeat TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS api_keys (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL REFERENCES users(id),
			name TEXT NOT NULL,
			key_hash TEXT NOT NULL,
			key_prefix TEXT NOT NULL,
			last_used_at TEXT,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS device_tokens (
			token TEXT PRIMARY KEY,
			user_id TEXT NOT NULL REFERENCES users(id),
			expires_at TEXT NOT NULL,
			used INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS user_balance (
			user_id TEXT PRIMARY KEY,
			balance_micro INTEGER NOT NULL DEFAULT 0,
			updated_at TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS usage_records (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			model_id TEXT NOT NULL,
			channel TEXT,
			input_tokens INTEGER DEFAULT 0,
			output_tokens INTEGER DEFAULT 0,
			cache_create_tokens INTEGER DEFAULT 0,
			cache_read_tokens INTEGER DEFAULT 0,
			cost_micro INTEGER DEFAULT 0,
			success INTEGER DEFAULT 1,
			status_code INTEGER DEFAULT 0,
			latency_ms INTEGER DEFAULT 0,
			created_at TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_usage_user_created ON usage_records(user_id, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_usage_model_created ON usage_records(model_id, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_usage_created ON usage_records(created_at)`,
		`CREATE TABLE IF NOT EXISTS redemption_codes (
			code TEXT PRIMARY KEY,
			value_micro INTEGER NOT NULL,
			batch TEXT,
			created_by TEXT,
			created_at TIMESTAMP,
			redeemed_by TEXT,
			redeemed_at TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_redemption_batch ON redemption_codes(batch)`,
		`CREATE INDEX IF NOT EXISTS idx_redemption_redeemed_by ON redemption_codes(redeemed_by)`,
		`CREATE TABLE IF NOT EXISTS exposed_models (
			id TEXT PRIMARY KEY,
			display_name TEXT,
			max_context INTEGER DEFAULT 0,
			enabled INTEGER DEFAULT 1,
			upstream_targets TEXT DEFAULT '[]',
			sort_order INTEGER DEFAULT 0,
			created_at TIMESTAMP,
			updated_at TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS model_pricing (
			model_id TEXT,
			tier_index INTEGER,
			ctx_threshold INTEGER,
			input_per_m INTEGER DEFAULT 0,
			output_per_m INTEGER DEFAULT 0,
			cache_create_per_m INTEGER DEFAULT 0,
			cache_read_per_m INTEGER DEFAULT 0,
			PRIMARY KEY (model_id, tier_index)
		)`,
		`CREATE TABLE IF NOT EXISTS temp_apikeys (
			key_hash TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			expires_at TIMESTAMP,
			created_at TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_temp_apikeys_expires ON temp_apikeys(expires_at)`,
		`CREATE INDEX IF NOT EXISTS idx_temp_apikeys_user ON temp_apikeys(user_id)`,
		`CREATE TABLE IF NOT EXISTS issues (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			machine_id TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL,
			type TEXT NOT NULL,
			content TEXT,
			status TEXT NOT NULL DEFAULT 'pending',
			sort_order INTEGER DEFAULT 0,
			created_at TIMESTAMP,
			updated_at TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_issues_status_sort ON issues(status, sort_order)`,
		`CREATE INDEX IF NOT EXISTS idx_issues_user_created ON issues(user_id, created_at)`,
		`CREATE TABLE IF NOT EXISTS issue_images (
			id TEXT PRIMARY KEY,
			issue_id TEXT NOT NULL,
			filename TEXT,
			mime TEXT NOT NULL,
			size INTEGER,
			data BLOB NOT NULL,
			created_at TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_issue_images_issue ON issue_images(issue_id)`,
		`CREATE TABLE IF NOT EXISTS issue_comments (
			id TEXT PRIMARY KEY,
			issue_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			author_name TEXT NOT NULL DEFAULT '',
			admin INTEGER NOT NULL DEFAULT 0,
			content TEXT NOT NULL,
			created_at TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_issue_comments_issue ON issue_comments(issue_id, created_at)`,
		`CREATE TABLE IF NOT EXISTS telemetry_reports (
			id TEXT PRIMARY KEY,
			device_id TEXT NOT NULL DEFAULT '',
			app_version TEXT NOT NULL DEFAULT '',
			os TEXT NOT NULL DEFAULT '',
			arch TEXT NOT NULL DEFAULT '',
			go_version TEXT NOT NULL DEFAULT '',
			num_cpu INTEGER NOT NULL DEFAULT 0,
			locale TEXT NOT NULL DEFAULT '',
			tz TEXT NOT NULL DEFAULT '',
			network TEXT NOT NULL DEFAULT '{}',
			provider_name TEXT NOT NULL DEFAULT '',
			provider_host TEXT NOT NULL DEFAULT '',
			status_code INTEGER NOT NULL DEFAULT 0,
			error_kind TEXT NOT NULL DEFAULT '',
			message TEXT NOT NULL DEFAULT '',
			fallback_path TEXT NOT NULL DEFAULT '',
			occurred_at TEXT NOT NULL DEFAULT '',
			received_at TEXT NOT NULL DEFAULT '',
			client_ip_coarse TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_telemetry_received ON telemetry_reports(received_at)`,
		`CREATE INDEX IF NOT EXISTS idx_telemetry_device_received ON telemetry_reports(device_id, received_at)`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value_micro INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS search_channels (
			id         TEXT PRIMARY KEY,
			name       TEXT NOT NULL,
			provider   TEXT NOT NULL,
			endpoint   TEXT NOT NULL DEFAULT '',
			api_key    TEXT NOT NULL DEFAULT '',
			active     INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
	}

	for _, m := range migrations {
		if _, err := s.db.Exec(m); err != nil {
			return fmt.Errorf("exec migration: %w", err)
		}
	}

	s.db.Exec(`ALTER TABLE users ADD COLUMN is_admin INTEGER NOT NULL DEFAULT 0`)
	s.db.Exec(`ALTER TABLE users ADD COLUMN disabled INTEGER NOT NULL DEFAULT 0`)
	s.db.Exec(`ALTER TABLE users ADD COLUMN token_version INTEGER NOT NULL DEFAULT 0`)
	s.db.Exec(`ALTER TABLE issues ADD COLUMN machine_id TEXT NOT NULL DEFAULT ''`)

	if err := s.migrateSecurityAndAnalytics(); err != nil {
		return err
	}
	s.migrateTwoFactor()

	s.db.Exec(`ALTER TABLE machines ADD COLUMN hardware_id TEXT NOT NULL DEFAULT ''`)
	s.db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_machines_user_hardware
		ON machines(user_id, hardware_id) WHERE hardware_id != ''`)
	s.db.Exec(`ALTER TABLE machines ADD COLUMN overlay_fingerprint TEXT NOT NULL DEFAULT ''`)
	s.db.Exec(`ALTER TABLE machines ADD COLUMN overlay_endpoints TEXT NOT NULL DEFAULT ''`)
	s.db.Exec(`ALTER TABLE machines DROP COLUMN virtual_ip`)
	s.db.Exec(`ALTER TABLE machines DROP COLUMN status`)
	s.db.Exec(`ALTER TABLE machines DROP COLUMN connectivity`)
	s.db.Exec(`ALTER TABLE machines DROP COLUMN peer_port`)
	s.db.Exec(`ALTER TABLE machines ADD COLUMN role TEXT NOT NULL DEFAULT ''`)
	s.db.Exec(`ALTER TABLE machines ADD COLUMN name_custom INTEGER NOT NULL DEFAULT 0`)

	if err := s.ensureTopologyEdgesSchema(); err != nil {
		return err
	}
	if err := s.migrateIssueAttachments(); err != nil {
		return err
	}
	return s.migrateOfficial()
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func timeStr(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *Store) CreateUser(name, email, passwordHash string) (*models.User, error) {
	u := &models.User{
		ID:           newID(),
		Name:         name,
		Email:        email,
		PasswordHash: passwordHash,
		CreatedAt:    time.Now().UTC(),
	}

	_, err := s.db.Exec(
		`INSERT INTO users (id, name, email, password_hash, created_at) VALUES (?, ?, ?, ?, ?)`,
		u.ID, u.Name, u.Email, u.PasswordHash, timeStr(u.CreatedAt),
	)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Store) GetUserByEmail(email string) (*models.User, error) {
	row := s.db.QueryRow(
		`SELECT id, name, email, password_hash, created_at, is_admin, disabled FROM users WHERE email = ?`,
		email,
	)
	u := &models.User{}
	var createdAt string
	var isAdmin, disabled int
	if err := row.Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &createdAt, &isAdmin, &disabled); err != nil {
		return nil, err
	}
	u.CreatedAt = parseTime(createdAt)
	u.IsAdmin = isAdmin != 0
	u.Disabled = disabled != 0
	return u, nil
}

func (s *Store) GetUserByEmailFold(email string) (*models.User, error) {
	row := s.db.QueryRow(
		`SELECT id, name, email, password_hash, created_at, is_admin, disabled FROM users WHERE lower(email) = lower(?) ORDER BY created_at LIMIT 1`,
		email,
	)
	u := &models.User{}
	var createdAt string
	var isAdmin, disabled int
	if err := row.Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &createdAt, &isAdmin, &disabled); err != nil {
		return nil, err
	}
	u.CreatedAt = parseTime(createdAt)
	u.IsAdmin = isAdmin != 0
	u.Disabled = disabled != 0
	return u, nil
}

func (s *Store) UserExists(id string) (bool, error) {
	var disabled int
	err := s.db.QueryRow(`SELECT disabled FROM users WHERE id = ?`, id).Scan(&disabled)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return disabled == 0, nil
}

func (s *Store) GetUserByID(id string) (*models.User, error) {
	row := s.db.QueryRow(
		`SELECT id, name, email, password_hash, created_at, is_admin, disabled FROM users WHERE id = ?`,
		id,
	)
	u := &models.User{}
	var createdAt string
	var isAdmin, disabled int
	if err := row.Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &createdAt, &isAdmin, &disabled); err != nil {
		return nil, err
	}
	u.CreatedAt = parseTime(createdAt)
	u.IsAdmin = isAdmin != 0
	u.Disabled = disabled != 0
	return u, nil
}

func (s *Store) UpdateUserPassword(userID, passwordHash string) error {
	res, err := s.db.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("user not found")
	}
	s.guard.invalidateUser(userID)
	return nil
}
