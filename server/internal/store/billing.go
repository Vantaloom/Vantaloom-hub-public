package store

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/vantaloom/hub/internal/models"
)

// Sentinel errors for redemption-code operations.
var (
	ErrCodeNotFound    = errors.New("redemption code not found")
	ErrCodeAlreadyUsed = errors.New("redemption code already used")
)

// randHex returns n random bytes as a lowercase hex string (2n chars).
func randHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// ── Balance ──

// GetBalance returns a user's balance in micro-USD (0 if no row exists).
func (s *Store) GetBalance(userID string) (int64, error) {
	var bal int64
	err := s.db.QueryRow(`SELECT balance_micro FROM user_balance WHERE user_id = ?`, userID).Scan(&bal)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return bal, nil
}

// CreditBalance atomically adds micro to a user's balance (upsert) and returns
// the new balance.
func (s *Store) CreditBalance(userID string, micro int64) (int64, error) {
	tx, err := s.db.Begin()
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

	var newBal int64
	if err := tx.QueryRow(`SELECT balance_micro FROM user_balance WHERE user_id = ?`, userID).Scan(&newBal); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return newBal, nil
}

// TryDebitBalance atomically deducts micro only if the balance is sufficient.
// Returns (ok, newBalance): ok is false (and the balance unchanged) when funds
// are insufficient.
func (s *Store) TryDebitBalance(userID string, micro int64) (bool, int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return false, 0, err
	}
	defer tx.Rollback()

	res, err := tx.Exec(
		`UPDATE user_balance SET balance_micro = balance_micro - ?, updated_at = ?
		 WHERE user_id = ? AND balance_micro >= ?`,
		micro, timeStr(time.Now().UTC()), userID, micro,
	)
	if err != nil {
		return false, 0, err
	}
	n, _ := res.RowsAffected()

	var bal int64
	// Read the current balance regardless (0 if no row exists).
	if err := tx.QueryRow(`SELECT balance_micro FROM user_balance WHERE user_id = ?`, userID).Scan(&bal); err != nil && err != sql.ErrNoRows {
		return false, 0, err
	}
	if err := tx.Commit(); err != nil {
		return false, 0, err
	}
	return n > 0, bal, nil
}

// ── Settings (generic key-value, int64 micro-USD) ──

// flatSearchPriceKey is the settings row holding the admin-configured flat
// per-search charge in micro-USD.
const flatSearchPriceKey = "flat_search_price"

// GetFlatSearchPrice returns the admin-configured flat per-search price in
// micro-USD (0 if unset).
func (s *Store) GetFlatSearchPrice() (int64, error) {
	var micro int64
	err := s.db.QueryRow(`SELECT value_micro FROM settings WHERE key = ?`, flatSearchPriceKey).Scan(&micro)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return micro, nil
}

// SetFlatSearchPrice upserts the flat per-search price (micro-USD).
func (s *Store) SetFlatSearchPrice(micro int64) error {
	_, err := s.db.Exec(
		`INSERT INTO settings (key, value_micro, updated_at)
		 VALUES (?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET
		   value_micro = excluded.value_micro,
		   updated_at = excluded.updated_at`,
		flatSearchPriceKey, micro, timeStr(time.Now().UTC()),
	)
	return err
}

// ── Usage records ──

// InsertUsageRecord inserts a single usage record.
func (s *Store) InsertUsageRecord(r models.UsageRecord) error {
	return s.InsertUsageRecords([]models.UsageRecord{r})
}

// InsertUsageRecords inserts a batch of usage records in a single transaction.
func (s *Store) InsertUsageRecords(rs []models.UsageRecord) error {
	if len(rs) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(
		`INSERT INTO usage_records
		   (id, user_id, model_id, channel, input_tokens, output_tokens,
		    cache_create_tokens, cache_read_tokens, cost_micro, success,
		    status_code, latency_ms, ttft_ms, error_detail, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
	)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, r := range rs {
		id := r.ID
		if id == "" {
			id = newID()
		}
		created := r.CreatedAt
		if created.IsZero() {
			created = time.Now().UTC()
		}
		errDetail := ""
		if !r.Success {
			errDetail = r.ErrorDetail
			if len(errDetail) > 1024 {
				errDetail = errDetail[:1024]
			}
		}
		if _, err := stmt.Exec(
			id, r.UserID, r.ModelID, r.Channel, r.InputTokens, r.OutputTokens,
			r.CacheCreateTokens, r.CacheReadTokens, r.CostMicro, boolToInt(r.Success),
			r.StatusCode, r.LatencyMs, r.TTFTMs, errDetail, timeStr(created.UTC()),
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// QueryUsageSeries groups usage records into time buckets since the given time.
// modelID is optional (empty = all models). Buckets are derived from created_at
// truncated to the bucket duration.
func (s *Store) QueryUsageSeries(userID string, since time.Time, bucket time.Duration, modelID string) ([]models.UsagePoint, error) {
	if bucket <= 0 {
		bucket = time.Hour
	}
	q := `SELECT cost_micro, input_tokens, output_tokens, cache_create_tokens, cache_read_tokens, created_at
	      FROM usage_records WHERE user_id = ? AND created_at >= ?`
	args := []any{userID, timeStr(since.UTC())}
	if modelID != "" {
		q += ` AND model_id = ?`
		args = append(args, modelID)
	}
	q += ` ORDER BY created_at ASC`

	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type agg struct {
		cost   int64
		reqs   int
		tokens int64
	}
	buckets := map[string]*agg{}
	var order []string
	for rows.Next() {
		var cost, in, out, cc, cr int64
		var ca string
		if err := rows.Scan(&cost, &in, &out, &cc, &cr, &ca); err != nil {
			return nil, err
		}
		t := parseTime(ca)
		key := timeStr(t.Truncate(bucket))
		a := buckets[key]
		if a == nil {
			a = &agg{}
			buckets[key] = a
			order = append(order, key)
		}
		a.cost += cost
		a.reqs++
		a.tokens += in + out + cc + cr
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	points := make([]models.UsagePoint, 0, len(order))
	for _, key := range order {
		a := buckets[key]
		points = append(points, models.UsagePoint{
			Time:        key,
			CostMicro:   a.cost,
			Requests:    a.reqs,
			TotalTokens: a.tokens,
		})
	}
	return points, nil
}

// QueryModelHealth returns per-model request/failure counts and success rate
// since the given time. If userID is empty, it aggregates across all users.
func (s *Store) QueryModelHealth(userID string, since time.Time) ([]models.ModelHealth, error) {
	q := `SELECT model_id,
	             COUNT(*) AS reqs,
	             COALESCE(SUM(CASE WHEN success = 0 THEN 1 ELSE 0 END), 0) AS failures
	      FROM usage_records WHERE created_at >= ?`
	args := []any{timeStr(since.UTC())}
	if userID != "" {
		q += ` AND user_id = ?`
		args = append(args, userID)
	}
	q += ` GROUP BY model_id ORDER BY reqs DESC`

	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.ModelHealth
	for rows.Next() {
		var h models.ModelHealth
		if err := rows.Scan(&h.ModelID, &h.Requests, &h.Failures); err != nil {
			return nil, err
		}
		if h.Requests > 0 {
			h.SuccessRate = float64(h.Requests-h.Failures) / float64(h.Requests)
		}
		h.AvailabilityPct = h.SuccessRate
		out = append(out, h)
	}
	return out, rows.Err()
}

// QueryAdminAnalytics returns a global (all-users) usage rollup since the given
// time, broken down by model, channel and user. ByUser rows are joined against
// the users table for display names. All rows are ordered by cost descending.
func (s *Store) QueryAdminAnalytics(since time.Time) (models.AdminAnalytics, error) {
	var out models.AdminAnalytics
	out.ByModel = []models.ModelUsageRow{}
	out.ByChannel = []models.ChannelUsageRow{}
	out.ByUser = []models.UserUsageRow{}
	out.Daily = []models.UsagePoint{}

	sinceStr := timeStr(since.UTC())
	tokenExpr := `input_tokens + output_tokens + cache_create_tokens + cache_read_tokens`
	// COALESCE so an empty window yields 0, not NULL (NULL→int scan fails).
	failExpr := `COALESCE(SUM(CASE WHEN success = 0 THEN 1 ELSE 0 END), 0)`

	// Totals.
	err := s.db.QueryRow(
		`SELECT COUNT(*), `+failExpr+`, COALESCE(SUM(cost_micro),0), COALESCE(SUM(`+tokenExpr+`),0)
		 FROM usage_records WHERE created_at >= ?`, sinceStr,
	).Scan(&out.Totals.Requests, &out.Totals.Failures, &out.Totals.CostMicro, &out.Totals.TotalTokens)
	if err != nil && err != sql.ErrNoRows {
		return out, err
	}

	// By model.
	mrows, err := s.db.Query(
		`SELECT model_id, COUNT(*), `+failExpr+`, COALESCE(SUM(cost_micro),0), COALESCE(SUM(`+tokenExpr+`),0)
		 FROM usage_records WHERE created_at >= ?
		 GROUP BY model_id ORDER BY SUM(cost_micro) DESC`, sinceStr,
	)
	if err != nil {
		return out, err
	}
	for mrows.Next() {
		var r models.ModelUsageRow
		if err := mrows.Scan(&r.ModelID, &r.Requests, &r.Failures, &r.CostMicro, &r.TotalTokens); err != nil {
			mrows.Close()
			return out, err
		}
		out.ByModel = append(out.ByModel, r)
	}
	if err := mrows.Err(); err != nil {
		mrows.Close()
		return out, err
	}
	mrows.Close()

	// By channel.
	crows, err := s.db.Query(
		`SELECT channel, COUNT(*), `+failExpr+`, COALESCE(SUM(cost_micro),0), COALESCE(SUM(`+tokenExpr+`),0)
		 FROM usage_records WHERE created_at >= ?
		 GROUP BY channel ORDER BY SUM(cost_micro) DESC`, sinceStr,
	)
	if err != nil {
		return out, err
	}
	for crows.Next() {
		var r models.ChannelUsageRow
		if err := crows.Scan(&r.Channel, &r.Requests, &r.Failures, &r.CostMicro, &r.TotalTokens); err != nil {
			crows.Close()
			return out, err
		}
		out.ByChannel = append(out.ByChannel, r)
	}
	if err := crows.Err(); err != nil {
		crows.Close()
		return out, err
	}
	crows.Close()

	// By user (joined to users for display names).
	urows, err := s.db.Query(
		`SELECT u.user_id, COALESCE(usr.name, ''), u.reqs, u.failures, u.cost, u.tokens
		 FROM (
		   SELECT user_id,
		          COUNT(*) AS reqs,
		          `+failExpr+` AS failures,
		          COALESCE(SUM(cost_micro),0) AS cost,
		          COALESCE(SUM(`+tokenExpr+`),0) AS tokens
		   FROM usage_records WHERE created_at >= ?
		   GROUP BY user_id
		 ) u
		 LEFT JOIN users usr ON usr.id = u.user_id
		 ORDER BY u.cost DESC`, sinceStr,
	)
	if err != nil {
		return out, err
	}
	for urows.Next() {
		var r models.UserUsageRow
		if err := urows.Scan(&r.UserID, &r.UserName, &r.Requests, &r.Failures, &r.CostMicro, &r.TotalTokens); err != nil {
			urows.Close()
			return out, err
		}
		out.ByUser = append(out.ByUser, r)
	}
	if err := urows.Err(); err != nil {
		urows.Close()
		return out, err
	}
	urows.Close()

	// Daily rollup (UTC YYYY-MM-DD) for real trend sparklines without fabricated series.
	drows, err := s.db.Query(
		`SELECT substr(created_at, 1, 10) AS day, COUNT(*), COALESCE(SUM(cost_micro),0), COALESCE(SUM(`+tokenExpr+`),0)
		 FROM usage_records WHERE created_at >= ?
		 GROUP BY day ORDER BY day ASC`, sinceStr,
	)
	if err == nil {
		dailyByDay := map[string]models.UsagePoint{}
		for drows.Next() {
			var p models.UsagePoint
			if scanErr := drows.Scan(&p.Time, &p.Requests, &p.CostMicro, &p.TotalTokens); scanErr == nil {
				dailyByDay[p.Time] = p
			}
		}
		drows.Close()
		nowDay := time.Now().UTC().Truncate(24 * time.Hour)
		startDay := since.UTC().Truncate(24 * time.Hour)
		spanDays := int(nowDay.Sub(startDay)/(24*time.Hour)) + 1
		if spanDays < 1 {
			spanDays = 1
		}
		if spanDays > 31 {
			spanDays = 31
			startDay = nowDay.AddDate(0, 0, -(spanDays - 1))
		}
		for i := 0; i < spanDays; i++ {
			k := startDay.AddDate(0, 0, i).Format("2006-01-02")
			if p, ok := dailyByDay[k]; ok {
				out.Daily = append(out.Daily, p)
			} else {
				out.Daily = append(out.Daily, models.UsagePoint{Time: k})
			}
		}
	}

	return out, nil
}

// ── Redemption codes ──

// CreateRedemptionCodes generates count unique codes and inserts them in one
// transaction, returning the plaintext codes. kind "balance" codes credit
// valueMicro; kind "plan" codes open / renew planID (valueMicro is ignored).
func (s *Store) CreateRedemptionCodes(kind, planID, batch string, count int, valueMicro int64, createdBy string) ([]string, error) {
	if count <= 0 {
		return nil, fmt.Errorf("count must be positive")
	}
	prefix := "vtl_rc_"
	if kind == models.RedemptionKindPlan {
		prefix = "vtl_pc_"
		valueMicro = 0
	} else {
		kind = models.RedemptionKindBalance
		planID = ""
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(
		`INSERT INTO redemption_codes (code, kind, plan_id, value_micro, batch, created_by, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
	)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()

	now := timeStr(time.Now().UTC())
	codes := make([]string, 0, count)
	for i := 0; i < count; i++ {
		hexPart, err := randHex(10) // 20 hex chars
		if err != nil {
			return nil, err
		}
		code := prefix + hexPart
		if _, err := stmt.Exec(code, kind, planID, valueMicro, batch, createdBy, now); err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return codes, nil
}

// ListRedemptionCodes returns codes filtered by batch (empty = all) and used
// state (nil = all, true = redeemed, false = unredeemed).
func (s *Store) ListRedemptionCodes(batch string, used *bool) ([]models.RedemptionCode, error) {
	q := `SELECT code, kind, plan_id, value_micro, batch, created_by, created_at, redeemed_by, redeemed_at
	      FROM redemption_codes WHERE 1=1`
	var args []any
	if batch != "" {
		q += ` AND batch = ?`
		args = append(args, batch)
	}
	if used != nil {
		if *used {
			q += ` AND redeemed_by IS NOT NULL AND redeemed_by != ''`
		} else {
			q += ` AND (redeemed_by IS NULL OR redeemed_by = '')`
		}
	}
	q += ` ORDER BY created_at DESC`

	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.RedemptionCode
	for rows.Next() {
		var c models.RedemptionCode
		var batchVal, createdBy sql.NullString
		var createdAt sql.NullString
		var redeemedBy, redeemedAt sql.NullString
		if err := rows.Scan(&c.Code, &c.Kind, &c.PlanID, &c.ValueMicro, &batchVal, &createdBy, &createdAt, &redeemedBy, &redeemedAt); err != nil {
			return nil, err
		}
		c.Batch = batchVal.String
		c.CreatedBy = createdBy.String
		c.CreatedAt = parseTime(createdAt.String)
		if redeemedBy.Valid && redeemedBy.String != "" {
			rb := redeemedBy.String
			c.RedeemedBy = &rb
		}
		if redeemedAt.Valid && redeemedAt.String != "" {
			t := parseTime(redeemedAt.String)
			c.RedeemedAt = &t
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ── Exposed models ──

// ListExposedModels returns exposed models ordered by sort_order. When
// enabledOnly is true, only enabled models are returned.
func (s *Store) ListExposedModels(enabledOnly bool) ([]models.ExposedModel, error) {
	q := `SELECT id, display_name, max_context, enabled, upstream_targets, sort_order, created_at, updated_at
	      FROM exposed_models`
	if enabledOnly {
		q += ` WHERE enabled = 1`
	}
	q += ` ORDER BY sort_order ASC, id ASC`

	rows, err := s.db.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.ExposedModel
	for rows.Next() {
		m, err := scanExposedModel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetExposedModel returns a single exposed model by id.
func (s *Store) GetExposedModel(id string) (models.ExposedModel, error) {
	row := s.db.QueryRow(
		`SELECT id, display_name, max_context, enabled, upstream_targets, sort_order, created_at, updated_at
		 FROM exposed_models WHERE id = ?`, id,
	)
	return scanExposedModel(row)
}

// rowScanner abstracts *sql.Row and *sql.Rows for shared scanning.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanExposedModel(sc rowScanner) (models.ExposedModel, error) {
	var m models.ExposedModel
	var displayName sql.NullString
	var enabled int
	var targets sql.NullString
	var createdAt, updatedAt sql.NullString
	if err := sc.Scan(&m.ID, &displayName, &m.MaxContext, &enabled, &targets, &m.SortOrder, &createdAt, &updatedAt); err != nil {
		return m, err
	}
	m.DisplayName = displayName.String
	m.Enabled = enabled != 0
	m.UpstreamTargets = []string{}
	if targets.Valid && targets.String != "" {
		_ = json.Unmarshal([]byte(targets.String), &m.UpstreamTargets)
		if m.UpstreamTargets == nil {
			m.UpstreamTargets = []string{}
		}
	}
	m.CreatedAt = parseTime(createdAt.String)
	m.UpdatedAt = parseTime(updatedAt.String)
	return m, nil
}

// UpsertExposedModel inserts or updates an exposed model. created_at is preserved
// on update; updated_at is bumped to now.
func (s *Store) UpsertExposedModel(m models.ExposedModel) error {
	targets := m.UpstreamTargets
	if targets == nil {
		targets = []string{}
	}
	tj, err := json.Marshal(targets)
	if err != nil {
		return err
	}
	now := timeStr(time.Now().UTC())
	_, err = s.db.Exec(
		`INSERT INTO exposed_models
		   (id, display_name, max_context, enabled, upstream_targets, sort_order, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   display_name = excluded.display_name,
		   max_context = excluded.max_context,
		   enabled = excluded.enabled,
		   upstream_targets = excluded.upstream_targets,
		   sort_order = excluded.sort_order,
		   updated_at = excluded.updated_at`,
		m.ID, m.DisplayName, m.MaxContext, boolToInt(m.Enabled), string(tj), m.SortOrder, now, now,
	)
	return err
}

// DeleteExposedModel removes an exposed model by id.
func (s *Store) DeleteExposedModel(id string) error {
	_, err := s.db.Exec(`DELETE FROM exposed_models WHERE id = ?`, id)
	return err
}

// ── Model pricing ──

// GetModelPricing returns a model's pricing tiers ordered by tier_index.
func (s *Store) GetModelPricing(modelID string) ([]models.ModelPricingTier, error) {
	rows, err := s.db.Query(
		`SELECT model_id, tier_index, ctx_threshold, input_per_m, output_per_m, cache_create_per_m, cache_read_per_m
		 FROM model_pricing WHERE model_id = ? ORDER BY tier_index ASC`, modelID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.ModelPricingTier
	for rows.Next() {
		var t models.ModelPricingTier
		if err := rows.Scan(&t.ModelID, &t.TierIndex, &t.CtxThreshold, &t.InputPerM, &t.OutputPerM, &t.CacheCreatePerM, &t.CacheReadPerM); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetModelPricing replaces all tiers for a model in a single transaction.
func (s *Store) SetModelPricing(modelID string, tiers []models.ModelPricingTier) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM model_pricing WHERE model_id = ?`, modelID); err != nil {
		return err
	}
	stmt, err := tx.Prepare(
		`INSERT INTO model_pricing
		   (model_id, tier_index, ctx_threshold, input_per_m, output_per_m, cache_create_per_m, cache_read_per_m)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
	)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, t := range tiers {
		if _, err := stmt.Exec(modelID, t.TierIndex, t.CtxThreshold, t.InputPerM, t.OutputPerM, t.CacheCreatePerM, t.CacheReadPerM); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ── Temp API keys ──

// CreateTempApiKey issues a short-lived API key for userID, storing only its
// sha256 hash. Returns the plaintext key and its expiry.
func (s *Store) CreateTempApiKey(userID string, ttl time.Duration) (string, time.Time, error) {
	hexPart, err := randHex(24) // 48 hex chars
	if err != nil {
		return "", time.Time{}, err
	}
	plaintext := "vtl_tk_" + hexPart
	now := time.Now().UTC()
	expiresAt := now.Add(ttl)
	_, err = s.db.Exec(
		`INSERT INTO temp_apikeys (key_hash, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`,
		sha256Hex(plaintext), userID, timeStr(expiresAt), timeStr(now),
	)
	if err != nil {
		return "", time.Time{}, err
	}
	return plaintext, expiresAt, nil
}

// LookupTempApiKey resolves a plaintext temp key to its user, verifying it is not
// expired. Returns ("", false, nil) when not found or expired.
func (s *Store) LookupTempApiKey(plaintextKey string) (string, bool, error) {
	var userID, expiresAt string
	err := s.db.QueryRow(
		`SELECT user_id, expires_at FROM temp_apikeys WHERE key_hash = ?`,
		sha256Hex(plaintextKey),
	).Scan(&userID, &expiresAt)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if parseTime(expiresAt).Before(time.Now().UTC()) {
		return "", false, nil
	}
	return userID, true, nil
}

// ── GC ──

// DeleteExpiredTempKeys removes temp keys whose expiry is in the past.
func (s *Store) DeleteExpiredTempKeys() (int64, error) {
	res, err := s.db.Exec(`DELETE FROM temp_apikeys WHERE expires_at < ?`, timeStr(time.Now().UTC()))
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// DeleteUsageRecordsOlderThan removes usage records created before t.
func (s *Store) DeleteUsageRecordsOlderThan(t time.Time) (int64, error) {
	res, err := s.db.Exec(`DELETE FROM usage_records WHERE created_at < ?`, timeStr(t.UTC()))
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}
