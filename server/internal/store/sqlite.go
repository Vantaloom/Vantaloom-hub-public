package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/models"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
	// Usage is the async usage-record writer; the gateway calls Usage.Enqueue to
	// keep metering off the request hot path. Run Usage.Start(ctx) at startup.
	Usage *UsageWriter
	guard *accountGuardCache
}

func New(dbPath string) (*Store, error) {
	// modernc.org/sqlite 只认 _pragma=…：曾经写的 _journal_mode / _busy_timeout 是另一个
	// 驱动（mattn）的约定，这里被静默忽略；而补的那句 PRAGMA busy_timeout 只落在连接池里
	// 恰好执行它的那一条连接上——其余连接遇到并发写时等待时间为 0，当场报
	// 「database is locked (SQLITE_BUSY)」（生产日志里心跳一直在报，云空间加载页面时几十个
	// 并发请求把它放大成落地失败）。_pragma 对池里每一条新连接都生效。
	sep := "?"
	if strings.Contains(dbPath, "?") {
		sep = "&"
	}
	dsn := dbPath + sep + "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	// :memory: 数据库每条连接各自独立，必须限 1；磁盘库限制连接池上限以避免高并发锁风暴。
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

		// ── LLM-API billing (Phase 1) ──
		// All monetary values are int64 micro-USD (1 USD = 1_000_000); prices are
		// micro-USD per 1,000,000 tokens.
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

		// ── Issue feedback (问题反馈) ──
		`CREATE TABLE IF NOT EXISTS issues (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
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

		// ── Network-diagnostic telemetry (opt-in, non-private) ──
		// device_id is a client-supplied stable RANDOM id (a correlation handle),
		// NOT a hardware/user identity. network is a raw JSON object snapshot of the
		// client's network stack. No login is required to ingest; received_at +
		// client_ip_coarse are stamped server-side.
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

		// ── Generic key-value settings ──
		// Admin-tunable int64 micro-USD values (e.g. the flat per-search price under
		// key 'flat_search_price'). value_micro is int64 micro-USD (1 USD = 1_000_000).
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value_micro INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL
		)`,

		// ── Per-account synced user preferences ──
		// Machine-independent UI preferences (appearance theme, dark/light mode,
		// …) synced across a user's devices: one JSON blob per user plus a
		// client-supplied RFC3339 UTC timestamp for last-write-wins. The Hub is
		// the only cross-device channel — no peer-to-peer copies of this state.
		`CREATE TABLE IF NOT EXISTS user_prefs (
			user_id TEXT PRIMARY KEY,
			data TEXT NOT NULL DEFAULT '{}',
			updated_at TEXT NOT NULL DEFAULT ''
		)`,

		// ── 模型路由云端同步（0.15.38，账户危险操作，默认关闭）──
		// 按条目的共享账本：主键与客户端的合并键 (id, sourceMachine) 逐字对齐，
		// 云端只做同一套 LWW 仲裁（payload 原文不解析）。删除靠 deleted 墓碑而
		// 非「这次没上传」，所以一台本地 0 条路由的新机器不可能清空云端。
		// rev 是每用户单调递增的批次号，供客户端做增量拉取的游标。
		`CREATE TABLE IF NOT EXISTS model_route_sync (
			user_id TEXT NOT NULL,
			kind TEXT NOT NULL,
			item_id TEXT NOT NULL,
			source_machine TEXT NOT NULL DEFAULT '',
			sync_seq INTEGER NOT NULL DEFAULT 0,
			deleted INTEGER NOT NULL DEFAULT 0,
			payload TEXT NOT NULL DEFAULT '{}',
			rev INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (user_id, kind, item_id, source_machine)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_model_route_sync_rev ON model_route_sync(user_id, rev)`,
		`CREATE TABLE IF NOT EXISTS model_route_sync_rev (
			user_id TEXT PRIMARY KEY,
			rev INTEGER NOT NULL DEFAULT 0
		)`,

		// ── 会话分享（0.16.54）──
		// 一行 = 一次分享：元信息 + 整份载荷 BLOB（本机上传的紧凑转录 JSON，
		// Hub 侧不改写一个字节，渲染时才解）。id 是**唯一的准入凭据**——分享页
		// 公开无鉴权，链接本身就是密码，所以它必须是高熵随机串（见 shares.go 的
		// newShareID），绝不能是自增或按时间派生的。
		`CREATE TABLE IF NOT EXISTS shared_conversations (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			title TEXT NOT NULL,
			machine_id TEXT,
			conversation_id TEXT,
			conv_count INTEGER,
			rounds INTEGER,
			size INTEGER,
			payload BLOB NOT NULL,
			created_at TIMESTAMP,
			views INTEGER DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_shared_conv_user_created ON shared_conversations(user_id, created_at)`,

		// ── Hub 云空间（Cloud Space，relay-only v1）──
		// 设计见主仓 docs/hub-cloud-space-design.md §3.4。三张表 + machines 的一列。
		// 默认全关：账号级开通只有管理员能授予，机器级开放要属主自己点。
		//
		// 账号级开通（管理员授予）。enabled=0 的行保留 = 停用但留痕。
		`CREATE TABLE IF NOT EXISTS cloud_space_grants (
			user_id       TEXT PRIMARY KEY REFERENCES users(id),
			enabled       INTEGER NOT NULL DEFAULT 0,
			max_sessions  INTEGER NOT NULL DEFAULT 1,
			expires_at    TEXT,
			granted_by    TEXT,
			granted_at    TEXT NOT NULL,
			updated_at    TEXT NOT NULL
		)`,
		// 云空间会话（活跃会话 + 可吊销；令牌只存哈希，照 api_keys.key_hash）。
		`CREATE TABLE IF NOT EXISTS cloud_space_sessions (
			id            TEXT PRIMARY KEY,
			token_hash    TEXT NOT NULL,
			user_id       TEXT NOT NULL REFERENCES users(id),
			machine_id    TEXT NOT NULL,
			created_at    TEXT NOT NULL,
			expires_at    TEXT NOT NULL,
			last_seen_at  TEXT NOT NULL,
			revoked       INTEGER NOT NULL DEFAULT 0,
			client_ip     TEXT NOT NULL DEFAULT '',
			user_agent    TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_cloud_sessions_user   ON cloud_space_sessions(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_cloud_sessions_token  ON cloud_space_sessions(token_hash)`,
		`CREATE INDEX IF NOT EXISTS idx_cloud_sessions_machine ON cloud_space_sessions(machine_id)`,
		`CREATE INDEX IF NOT EXISTS idx_cloud_sessions_expire ON cloud_space_sessions(expires_at)`,
		// 审计（append-only）：开通/停用/开放/关闭/会话创建与吊销。
		`CREATE TABLE IF NOT EXISTS cloud_space_audit (
			id          TEXT PRIMARY KEY,
			at          TEXT NOT NULL,
			actor_id    TEXT NOT NULL,
			action      TEXT NOT NULL,
			target_user TEXT,
			target_machine TEXT,
			detail      TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_cloud_audit_at ON cloud_space_audit(at)`,
		// 官方搜索的检索渠道（search_channels.go）。active 至多一行为 1；都为 0 = 用内置渠道。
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

	// Add is_admin / disabled / token_version columns if they don't exist
	s.db.Exec(`ALTER TABLE users ADD COLUMN is_admin INTEGER NOT NULL DEFAULT 0`)
	s.db.Exec(`ALTER TABLE users ADD COLUMN disabled INTEGER NOT NULL DEFAULT 0`)
	s.db.Exec(`ALTER TABLE users ADD COLUMN token_version INTEGER NOT NULL DEFAULT 0`)
	if err := s.migrateSecurityAndAnalytics(); err != nil {
		return err
	}
	// 双因素认证（twofactor.go）。
	s.migrateTwoFactor()

	// Add hardware_id column for stable per-machine identity. This is the device's
	// persistent hardware-derived ID (from the local Go backend's data/machine-id),
	// used to upsert machines so re-registration reuses the same row instead of
	// creating duplicates on every login.
	s.db.Exec(`ALTER TABLE machines ADD COLUMN hardware_id TEXT NOT NULL DEFAULT ''`)
	// Enforce one machine per (user, hardware_id). Partial index excludes legacy
	// rows with empty hardware_id so they don't collide.
	s.db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_machines_user_hardware
		ON machines(user_id, hardware_id) WHERE hardware_id != ''`)

	// loomnet overlay identity + endpoints, reported by the machine's backend via
	// heartbeat (replaces the retired EasyTier virtual_ip). overlay_fingerprint is
	// base64(sha256(cert SPKI)); overlay_endpoints is an opaque JSON blob
	// {"lan":[],"udpPort":0} stored and relayed verbatim.
	s.db.Exec(`ALTER TABLE machines ADD COLUMN overlay_fingerprint TEXT NOT NULL DEFAULT ''`)
	s.db.Exec(`ALTER TABLE machines ADD COLUMN overlay_endpoints TEXT NOT NULL DEFAULT ''`)

	// Retired columns. GUARDED: older SQLite builds that predate DROP COLUMN
	// (SQLite < 3.35) will error here, which we intentionally tolerate (the Exec
	// error is ignored, matching the ADD COLUMN calls) — the column simply
	// lingers unused, since no SELECT references it anymore. modernc.org/sqlite
	// (this driver) bundles a modern SQLite that supports it.
	//   - virtual_ip: EasyTier era.
	//   - status: write-only dead state (clients hardcoded "online", nothing
	//     ever wrote offline); online is derived from WS liveness.
	//   - connectivity: clients hardcoded "relay"; the real link kind is derived
	//     live by each peer.
	//   - peer_port: mirrored overlayEndpoints.udpPort; the blob is the source.
	s.db.Exec(`ALTER TABLE machines DROP COLUMN virtual_ip`)
	s.db.Exec(`ALTER TABLE machines DROP COLUMN status`)
	s.db.Exec(`ALTER TABLE machines DROP COLUMN connectivity`)
	s.db.Exec(`ALTER TABLE machines DROP COLUMN peer_port`)

	// Machine role: '' = normal runtime machine (controllable run/proxy target),
	// 'controller' = control-only node (e.g. Android control app) that stays in the
	// full machine list but is excluded from the peer run/proxy target list.
	// Additive + idempotent: ALTER TABLE ADD COLUMN errors harmlessly if the column
	// already exists, and existing rows default to '' (normal). Safe for the live DB.
	s.db.Exec(`ALTER TABLE machines ADD COLUMN role TEXT NOT NULL DEFAULT ''`)

	// User-customized machine name flag. When set (via RenameMachine), a later
	// re-registration (UpsertMachine) must NOT overwrite the name with the
	// client-derived default — otherwise the custom name is lost on every login.
	s.db.Exec(`ALTER TABLE machines ADD COLUMN name_custom INTEGER NOT NULL DEFAULT 0`)

	// 机器隔离 + 一次性接入码（isolation.go）与问题上报附件（issue_attachments.go），2026-10。
	// 全部是加列 / 建表，旧行默认「不隔离」「普通设备令牌」「没有来源机器」。
	s.migrateIsolation()
	if err := s.migrateIssueAttachments(); err != nil {
		return err
	}

	// Hub 云空间（设计 §3.4）：机器是否主动开放进云空间。Additive + idempotent，
	// 存量行默认 0（未开放）。管理员开通了账号也要这台机器显式开放，云空间才指得到它。
	s.db.Exec(`ALTER TABLE machines ADD COLUMN cloud_space_opt_in INTEGER NOT NULL DEFAULT 0`)

	// 官方渠道 + 订阅套餐（Vantaloom-hub#3 #4 #5）：建表、兑换码分类、现有余额一次性清零。
	return s.migrateOfficial()
}

// ── Helpers ──

func newID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func timeStr(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

// ── Users ──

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
	err := row.Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &createdAt, &isAdmin, &disabled)
	if err != nil {
		return nil, err
	}
	u.CreatedAt = parseTime(createdAt)
	u.IsAdmin = isAdmin != 0
	u.Disabled = disabled != 0
	return u, nil
}

// GetUserByEmailFold 按大小写不敏感查邮箱（老账号的邮箱按原样入库，可能带大写；
// 2026-10-18 起新注册一律小写入库）。多于一条时取最早注册的那个。
func (s *Store) GetUserByEmailFold(email string) (*models.User, error) {
	row := s.db.QueryRow(
		`SELECT id, name, email, password_hash, created_at, is_admin, disabled FROM users WHERE lower(email) = lower(?) ORDER BY created_at LIMIT 1`,
		email,
	)
	u := &models.User{}
	var createdAt string
	var isAdmin, disabled int
	err := row.Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &createdAt, &isAdmin, &disabled)
	if err != nil {
		return nil, err
	}
	u.CreatedAt = parseTime(createdAt)
	u.IsAdmin = isAdmin != 0
	u.Disabled = disabled != 0
	return u, nil
}

// UserExists 报告这个账号是否还在且未被禁用（鉴权中间件兜底用）。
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
	err := row.Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &createdAt, &isAdmin, &disabled)
	if err != nil {
		return nil, err
	}
	u.CreatedAt = parseTime(createdAt)
	u.IsAdmin = isAdmin != 0
	u.Disabled = disabled != 0
	return u, nil
}

// ── Machines ──

// UpdateUserPassword sets a user's bcrypt password hash and bumps token_version
// when revokeSessions is true.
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

func (s *Store) CreateMachine(userID, name, platform, arch, localIP string) (*models.Machine, error) {
	m := &models.Machine{
		ID:            newID(),
		UserID:        userID,
		Name:          name,
		Platform:      platform,
		Arch:          arch,
		LocalIP:       localIP,
		Status:        "online",
		LastHeartbeat: time.Now().UTC(),
		CreatedAt:     time.Now().UTC(),
	}

	_, err := s.db.Exec(
		`INSERT INTO machines (id, user_id, name, platform, arch, local_ip, last_heartbeat, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.UserID, m.Name, m.Platform, m.Arch, m.LocalIP,
		timeStr(m.LastHeartbeat), timeStr(m.CreatedAt),
	)
	if err != nil {
		return nil, err
	}
	return m, nil
}

// MachineOwnerByHardwareID returns the userID that owns the machine with the
// given stable hardware ID, regardless of which user is asking. Used to bind a
// physical device to its first owner: once a hardwareID is registered, no other
// account may connect from it until the owner removes the machine. Returns
// ("", false, nil) when no machine with that hardwareID exists (or hardwareID is
// empty, which can't be enforced).
func (s *Store) MachineOwnerByHardwareID(hardwareID string) (string, bool, error) {
	if hardwareID == "" {
		return "", false, nil
	}
	var ownerID string
	err := s.db.QueryRow(
		`SELECT user_id FROM machines WHERE hardware_id = ? LIMIT 1`,
		hardwareID,
	).Scan(&ownerID)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return ownerID, true, nil
}

// MachineOwner returns the userID that owns the machine with the given ID, or
// ("", sql.ErrNoRows) if no such machine exists.
func (s *Store) MachineOwner(machineID string) (string, error) {
	var ownerID string
	err := s.db.QueryRow(`SELECT user_id FROM machines WHERE id = ?`, machineID).Scan(&ownerID)
	if err != nil {
		return "", err
	}
	return ownerID, nil
}

// UpsertMachine registers a machine by its stable hardware ID. If a machine with
// the same (userID, hardwareID) already exists, it updates the mutable fields and
// returns the EXISTING machine (preserving its ID) — this is what prevents duplicate
// machine rows from accumulating on every login/re-registration. If hardwareID is
// empty (legacy client that doesn't report one), it falls back to creating a new row.
func (s *Store) UpsertMachine(userID, hardwareID, name, platform, arch, localIP, role string) (*models.Machine, error) {
	if hardwareID != "" {
		// Look for an existing machine with this hardware ID for this user.
		row := s.db.QueryRow(
			`SELECT id, created_at, name, name_custom, local_ip FROM machines WHERE user_id = ? AND hardware_id = ?`,
			userID, hardwareID,
		)
		var existingID, createdAt, existingName, existingLocalIP string
		var nameCustom int
		if err := row.Scan(&existingID, &createdAt, &existingName, &nameCustom, &existingLocalIP); err == nil {
			// Preserve a user-customized name across re-registration; otherwise
			// keep the client-derived default already passed in `name`.
			if nameCustom != 0 {
				name = existingName
			}
			// An empty localIP means "no change": the metadata heartbeat owns
			// this field, and clients that can't know their LAN IP at
			// registration time (control nodes; a runtime whose backend
			// identity fetch failed) must not wipe the heartbeat-reported
			// value on every re-register (the web self-heals registration on
			// EVERY app open).
			if localIP == "" {
				localIP = existingLocalIP
			}
			// Found — update mutable fields and bump heartbeat, keep the same ID.
			_, err := s.db.Exec(
				`UPDATE machines SET name = ?, platform = ?, arch = ?, local_ip = ?,
				        role = ?, last_heartbeat = ? WHERE id = ?`,
				name, platform, arch, localIP, role, timeStr(time.Now().UTC()), existingID,
			)
			if err != nil {
				return nil, err
			}
			return &models.Machine{
				ID:            existingID,
				UserID:        userID,
				Name:          name,
				Platform:      platform,
				Arch:          arch,
				LocalIP:       localIP,
				Status:        "online",
				Role:          role,
				LastHeartbeat: time.Now().UTC(),
				CreatedAt:     parseTime(createdAt),
			}, nil
		}
	}

	// No existing machine (or no hardware ID) — create a fresh row.
	m := &models.Machine{
		ID:            newID(),
		UserID:        userID,
		Name:          name,
		Platform:      platform,
		Arch:          arch,
		LocalIP:       localIP,
		Status:        "online",
		Role:          role,
		LastHeartbeat: time.Now().UTC(),
		CreatedAt:     time.Now().UTC(),
	}
	_, err := s.db.Exec(
		`INSERT INTO machines (id, user_id, hardware_id, name, platform, arch, local_ip, role, last_heartbeat, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.UserID, hardwareID, m.Name, m.Platform, m.Arch, m.LocalIP,
		m.Role, timeStr(m.LastHeartbeat), timeStr(m.CreatedAt),
	)
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (s *Store) ListMachinesByUser(userID string) ([]models.Machine, error) {
	rows, err := s.db.Query(
		`SELECT id, user_id, name, hardware_id, platform, arch, public_ip, local_ip, role, isolated, cloud_space_opt_in, last_heartbeat, created_at
		 FROM machines WHERE user_id = ? ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var machines []models.Machine
	for rows.Next() {
		var m models.Machine
		var publicIP sql.NullString
		var optIn int
		var hb, ca string
		var isolated int
		if err := rows.Scan(&m.ID, &m.UserID, &m.Name, &m.HardwareID, &m.Platform, &m.Arch,
			&publicIP, &m.LocalIP, &m.Role, &isolated, &optIn, &hb, &ca); err != nil {
			return nil, err
		}
		m.Isolated = isolated != 0
		if publicIP.Valid {
			m.PublicIP = &publicIP.String
		}
		m.CloudSpaceOptIn = optIn != 0
		m.LastHeartbeat = parseTime(hb)
		m.CreatedAt = parseTime(ca)
		machines = append(machines, m)
	}
	return machines, nil
}

type MachineHeartbeatUpdate struct {
	PublicIP             *string
	LocalIP              string
	OverlayFingerprint   string
	OverlayEndpointsJSON string
	UpdateOverlay        bool
}

// UpdateMachineHeartbeat records all metadata carried by a heartbeat in one
// owner-scoped statement. The authenticated user is part of the WHERE clause,
// so a valid JWT can never mutate another account's machine by guessing its ID.
// It returns false when the machine is missing or belongs to another user.
func (s *Store) UpdateMachineHeartbeat(userID, machineID string, update MachineHeartbeatUpdate) (bool, error) {
	sets := []string{"public_ip = ?", "last_heartbeat = ?"}
	args := []any{update.PublicIP, timeStr(time.Now().UTC())}
	if update.LocalIP != "" {
		sets = append(sets, "local_ip = ?")
		args = append(args, update.LocalIP)
	}
	if update.UpdateOverlay {
		sets = append(sets, "overlay_fingerprint = ?", "overlay_endpoints = ?")
		args = append(args, update.OverlayFingerprint, update.OverlayEndpointsJSON)
	}
	args = append(args, machineID, userID)

	res, err := s.db.Exec(
		`UPDATE machines SET `+strings.Join(sets, ", ")+` WHERE id = ? AND user_id = ?`,
		args...,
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

// RenameMachine sets a user-customized display name for a machine the user owns
// and marks it as custom so later re-registrations won't overwrite it. Returns
// an error if the machine doesn't exist or isn't owned by the user.
func (s *Store) RenameMachine(machineID, userID, name string) error {
	res, err := s.db.Exec(
		`UPDATE machines SET name = ?, name_custom = 1 WHERE id = ? AND user_id = ?`,
		name, machineID, userID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("machine not found or not owned by user")
	}
	return nil
}

// ListPeerMachines returns all OTHER machines owned by the same account (user),
// excluding the specified machine.
//
// includeControllers gates controller-only nodes (phones). Default (false)
// keeps the legacy runtime-only wire shape so pre-0.14.6 clients never see a
// controller (they would probe/dial it). New clients pass true: they need the
// controller's overlay fingerprint in the inbound-mTLS trust set (otherwise
// verifyInbound rejects every connection the phone dials) and its row for
// device views — while excluding role=="controller" from every dial/run/proxy
// target list themselves.
//
// Retired headless worker rows (role=="worker") are never returned at all.
func (s *Store) ListPeerMachines(userID string, excludeMachineID string, includeControllers bool) ([]models.PeerMachineInfo, error) {
	// Role gating is opt-in so old clients keep their exact wire shape:
	//   - controllers (phones) only with includeControllers=1 (≥0.14.6 clients).
	// A pre-0.14.6 runtime therefore never sees a controller row; it would
	// otherwise probe/dial a phone that can never take a run.
	var clauses []string
	if !includeControllers {
		clauses = append(clauses, "AND m.role != 'controller'")
	}
	// Retired headless worker nodes (role='worker', the abandoned PC 被控端
	// feature) are never listed: the client-side feature is gone, and routing a
	// worker row to a peer would hand it a dial target it cannot reach. Any
	// orphan row left in an existing database stays invisible here.
	clauses = append(clauses, "AND m.role != 'worker'")
	roleFilter := strings.Join(clauses, "\n		   ")
	rows, err := s.db.Query(
		`SELECT m.id, m.name, m.platform, m.arch,
		        m.overlay_fingerprint, m.overlay_endpoints, m.public_ip, m.local_ip,
		        m.last_heartbeat, m.user_id, u.name, m.role, m.isolated
		 FROM machines m
		 JOIN users u ON u.id = m.user_id
		 WHERE m.user_id = ?
		   AND m.id != ?
		   `+roleFilter+`
		 ORDER BY m.name`,
		userID, excludeMachineID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var peers []models.PeerMachineInfo
	for rows.Next() {
		var p models.PeerMachineInfo
		var publicIP sql.NullString
		var endpoints string
		var isolated int
		if err := rows.Scan(&p.ID, &p.Name, &p.Platform, &p.Arch,
			&p.OverlayFingerprint, &endpoints, &publicIP, &p.LocalIP,
			&p.LastHeartbeat, &p.OwnerID, &p.OwnerName, &p.Role, &isolated); err != nil {
			return nil, err
		}
		p.Isolated = isolated != 0
		p.PublicIP = publicIP.String
		// Always emit a valid JSON object for overlayEndpoints. Machines that have
		// not reported overlay endpoints yet (legacy / pre-0.13 runtimes) get "{}".
		if e := strings.TrimSpace(endpoints); e == "" || e == "null" {
			p.OverlayEndpoints = json.RawMessage("{}")
		} else {
			p.OverlayEndpoints = json.RawMessage(endpoints)
		}
		peers = append(peers, p)
	}
	return peers, nil
}

// UserCanReachMachine reports whether a user is authorized to connect to a
// machine: true iff the machine is owned by that user. Used by the scheme-A
// direct-connection authorization check.
func (s *Store) UserCanReachMachine(userID, machineID string) (bool, error) {
	var exists int
	err := s.db.QueryRow(
		`SELECT EXISTS(SELECT 1 FROM machines WHERE id = ? AND user_id = ?)`,
		machineID, userID,
	).Scan(&exists)
	if err != nil {
		return false, err
	}
	return exists != 0, nil
}

func (s *Store) DeleteMachine(machineID, userID string) error {
	// Verify ownership first so a user can't delete someone else's machine.
	var owner string
	if err := s.db.QueryRow(`SELECT user_id FROM machines WHERE id = ?`, machineID).Scan(&owner); err != nil {
		return err
	}
	if owner != userID {
		return fmt.Errorf("machine not owned by user")
	}

	if _, err := s.db.Exec(`DELETE FROM machines WHERE id = ? AND user_id = ?`, machineID, userID); err != nil {
		return err
	}

	return nil
}

// ── API Keys ──

func (s *Store) CreateApiKey(userID, name, keyHash, keyPrefix string) (*models.ApiKey, error) {
	k := &models.ApiKey{
		ID:        newID(),
		UserID:    userID,
		Name:      name,
		KeyHash:   keyHash,
		KeyPrefix: keyPrefix,
		CreatedAt: time.Now().UTC(),
	}

	_, err := s.db.Exec(
		`INSERT INTO api_keys (id, user_id, name, key_hash, key_prefix, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		k.ID, k.UserID, k.Name, k.KeyHash, k.KeyPrefix, timeStr(k.CreatedAt),
	)
	if err != nil {
		return nil, err
	}
	return k, nil
}

func (s *Store) ListApiKeysByUser(userID string) ([]models.ApiKey, error) {
	rows, err := s.db.Query(
		`SELECT id, user_id, name, key_prefix, last_used_at, created_at
		 FROM api_keys WHERE user_id = ? ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var keys []models.ApiKey
	for rows.Next() {
		var k models.ApiKey
		var lastUsed sql.NullString
		var ca string
		if err := rows.Scan(&k.ID, &k.UserID, &k.Name, &k.KeyPrefix,
			&lastUsed, &ca); err != nil {
			return nil, err
		}
		if lastUsed.Valid {
			t := parseTime(lastUsed.String)
			k.LastUsedAt = &t
		}
		k.CreatedAt = parseTime(ca)
		keys = append(keys, k)
	}
	return keys, nil
}

func (s *Store) GetApiKeyByHash(keyHash string) (*models.ApiKey, error) {
	row := s.db.QueryRow(
		`SELECT id, user_id, name, key_hash, key_prefix, last_used_at, created_at
		 FROM api_keys WHERE key_hash = ?`,
		keyHash,
	)

	k := &models.ApiKey{}
	var lastUsed sql.NullString
	var ca string
	err := row.Scan(&k.ID, &k.UserID, &k.Name, &k.KeyHash, &k.KeyPrefix,
		&lastUsed, &ca)
	if err != nil {
		return nil, err
	}
	if lastUsed.Valid {
		t := parseTime(lastUsed.String)
		k.LastUsedAt = &t
	}
	k.CreatedAt = parseTime(ca)
	return k, nil
}

func (s *Store) DeleteApiKey(keyID, userID string) error {
	_, err := s.db.Exec(
		`DELETE FROM api_keys WHERE id = ? AND user_id = ?`,
		keyID, userID,
	)
	return err
}

func (s *Store) TouchApiKey(keyID string) error {
	_, err := s.db.Exec(
		`UPDATE api_keys SET last_used_at = ? WHERE id = ?`,
		timeStr(time.Now().UTC()), keyID,
	)
	return err
}

// ── Device Tokens ──

func (s *Store) CreateDeviceToken(userID string) (string, error) {
	b := make([]byte, 24)
	rand.Read(b)
	token := "vtl_dev_" + hex.EncodeToString(b)

	_, err := s.db.Exec(
		`INSERT INTO device_tokens (token, user_id, expires_at, used) VALUES (?, ?, ?, 0)`,
		token, userID, timeStr(time.Now().UTC().Add(24*time.Hour)),
	)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *Store) ConsumeDeviceToken(token string) (string, error) {
	grant, err := s.ConsumeDeviceGrant(token)
	if err != nil {
		return "", err
	}
	return grant.UserID, nil
}

// DeviceGrant 是兑换一张设备令牌得到的东西：属于哪个账号、是不是接入码
// （接入码兑换出来的机器默认隔离，见 isolation.go）。
type DeviceGrant struct {
	UserID     string
	Enrollment bool
}

// ConsumeDeviceGrant 兑换一张设备令牌（普通配对令牌或一次性接入码）。
//
// 兑换是**原子**的：「查到没用过 → 再标记已用」之间若有第二个请求插进来，
// 两边都会以为自己拿到了它——对普通配对令牌只是多一行机器，对接入码则是
// 「一次性」不成立。所以标记已用用条件更新（used = 0 才改），只有改到那一行
// 的请求算数。
func (s *Store) ConsumeDeviceGrant(token string) (DeviceGrant, error) {
	row := s.db.QueryRow(
		`SELECT user_id, expires_at, used, isolated FROM device_tokens WHERE token = ?`,
		token,
	)

	var userID, expiresAt string
	var used, isolated int
	if err := row.Scan(&userID, &expiresAt, &used, &isolated); err != nil {
		return DeviceGrant{}, fmt.Errorf("invalid device token")
	}

	if used != 0 {
		return DeviceGrant{}, fmt.Errorf("device token already used")
	}

	if parseTime(expiresAt).Before(time.Now().UTC()) {
		return DeviceGrant{}, fmt.Errorf("device token expired")
	}

	var disabled int
	if err := s.db.QueryRow(`SELECT disabled FROM users WHERE id = ?`, userID).Scan(&disabled); err != nil {
		return DeviceGrant{}, fmt.Errorf("account no longer exists")
	}
	if disabled != 0 {
		return DeviceGrant{}, fmt.Errorf("account has been disabled")
	}

	res, err := s.db.Exec(`UPDATE device_tokens SET used = 1 WHERE token = ? AND used = 0`, token)
	if err != nil {
		return DeviceGrant{}, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return DeviceGrant{}, fmt.Errorf("device token already used")
	}

	return DeviceGrant{UserID: userID, Enrollment: isolated != 0}, nil
}

// ── Admin ──

func (s *Store) IsUserAdmin(userID string) (bool, error) {
	var isAdmin, disabled int
	err := s.db.QueryRow(`SELECT is_admin, disabled FROM users WHERE id = ?`, userID).Scan(&isAdmin, &disabled)
	if err != nil {
		return false, err
	}
	return isAdmin != 0 && disabled == 0, nil
}

func (s *Store) SetUserAdmin(userID string, isAdmin bool) error {
	_, err := s.db.Exec(`UPDATE users SET is_admin = ? WHERE id = ?`, boolToInt(isAdmin), userID)
	if err == nil {
		s.guard.invalidateUser(userID)
	}
	return err
}

func (s *Store) CountUsers() (int, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count)
	return count, err
}

func (s *Store) ListAllUsers() ([]models.User, error) {
	rows, err := s.db.Query(
		`SELECT id, name, email, password_hash, created_at, is_admin, disabled FROM users ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []models.User
	for rows.Next() {
		var u models.User
		var createdAt string
		var isAdmin, disabled int
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &createdAt, &isAdmin, &disabled); err != nil {
			return nil, err
		}
		u.CreatedAt = parseTime(createdAt)
		u.IsAdmin = isAdmin != 0
		u.Disabled = disabled != 0
		users = append(users, u)
	}
	return users, nil
}

func (s *Store) ListAllMachines() ([]models.Machine, error) {
	rows, err := s.db.Query(
		`SELECT id, user_id, name, platform, arch, public_ip, local_ip, role, last_heartbeat, created_at
		 FROM machines ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var machines []models.Machine
	for rows.Next() {
		var m models.Machine
		var publicIP sql.NullString
		var hb, ca string
		if err := rows.Scan(&m.ID, &m.UserID, &m.Name, &m.Platform, &m.Arch,
			&publicIP, &m.LocalIP, &m.Role, &hb, &ca); err != nil {
			return nil, err
		}
		if publicIP.Valid {
			m.PublicIP = &publicIP.String
		}
		m.LastHeartbeat = parseTime(hb)
		m.CreatedAt = parseTime(ca)
		machines = append(machines, m)
	}
	return machines, nil
}

func (s *Store) GetAdminStats() (*models.AdminStats, error) {
	stats := &models.AdminStats{}

	s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&stats.TotalUsers)
	s.db.QueryRow(`SELECT COUNT(*) FROM machines`).Scan(&stats.TotalMachines)
	// OnlineMachines is filled by the API layer from live WS presence — the DB
	// has no status column anymore.
	s.db.QueryRow(`SELECT COUNT(*) FROM api_keys`).Scan(&stats.TotalApiKeys)

	return stats, nil
}

func (s *Store) AdminDeleteUser(userID string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Delete user's API keys
	if _, err := tx.Exec(`DELETE FROM api_keys WHERE user_id = ?`, userID); err != nil {
		return err
	}

	// Delete user's device tokens
	if _, err := tx.Exec(`DELETE FROM device_tokens WHERE user_id = ?`, userID); err != nil {
		return err
	}

	// Delete user's machines
	if _, err := tx.Exec(`DELETE FROM machines WHERE user_id = ?`, userID); err != nil {
		return err
	}

	// Delete user's cloud-space grant + sessions (avoid orphan rows referencing a
	// deleted user; the audit log is append-only and intentionally NOT purged).
	if _, err := tx.Exec(`DELETE FROM cloud_space_grants WHERE user_id = ?`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM cloud_space_sessions WHERE user_id = ?`, userID); err != nil {
		return err
	}

	// Delete the user
	if _, err := tx.Exec(`DELETE FROM users WHERE id = ?`, userID); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	s.guard.invalidateUser(userID)
	return nil
}

func (s *Store) AdminDeleteMachine(machineID string) error {
	if _, err := s.db.Exec(`DELETE FROM machines WHERE id = ?`, machineID); err != nil {
		return err
	}
	return nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
