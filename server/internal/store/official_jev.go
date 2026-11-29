package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/models"
)

// jev 官方渠道的存储（Vantaloom-hub#7）：一组上游（端点 + 密钥，轮询）+ 一个价格 + 可选模型名。

const (
	// jevPriceSettingKey 存在 settings（整数表）里：micro-USD / 百万输入 token。
	jevPriceSettingKey = "official_jev_price_micro"
	// jevModelTextKey 存在 hub_texts 里：空 = 不指定模型。
	jevModelTextKey = "official_jev_model"
)

func (s *Store) migrateOfficialJev() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS official_jev_upstreams (
		id         TEXT PRIMARY KEY,
		base_url   TEXT NOT NULL,
		api_key    TEXT NOT NULL DEFAULT '',
		enabled    INTEGER NOT NULL DEFAULT 1,
		sort_order INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`)
	if err != nil {
		return fmt.Errorf("official jev migration: %w", err)
	}
	return nil
}

func keyHint(key string) string {
	key = strings.TrimSpace(key)
	if len(key) < 8 {
		return ""
	}
	return "…" + key[len(key)-4:]
}

// GetJevConfig 读 jev 官方渠道的整份配置（含密钥：调用方出门前只能给 APIKeySet / KeyHint）。
func (s *Store) GetJevConfig() (models.OfficialJevConfig, error) {
	cfg := models.OfficialJevConfig{Upstreams: []models.OfficialJevUpstream{}}
	err := s.db.QueryRow(`SELECT value_micro FROM settings WHERE key = ?`, jevPriceSettingKey).Scan(&cfg.PriceInputMicro)
	if err != nil && err != sql.ErrNoRows {
		return cfg, err
	}
	if model, _, err := s.GetHubText(jevModelTextKey); err != nil {
		return cfg, err
	} else {
		cfg.Model = model
	}
	rows, err := s.db.Query(`SELECT id, base_url, api_key, enabled, sort_order, created_at, updated_at
		FROM official_jev_upstreams ORDER BY sort_order ASC, created_at ASC`)
	if err != nil {
		return cfg, err
	}
	defer rows.Close()
	for rows.Next() {
		var u models.OfficialJevUpstream
		var enabled int
		var createdAt, updatedAt string
		if err := rows.Scan(&u.ID, &u.BaseURL, &u.APIKey, &enabled, &u.SortOrder, &createdAt, &updatedAt); err != nil {
			return cfg, err
		}
		u.APIKeySet = u.APIKey != ""
		u.KeyHint = keyHint(u.APIKey)
		u.Enabled = enabled != 0
		u.CreatedAt = parseTime(createdAt)
		u.UpdatedAt = parseTime(updatedAt)
		cfg.Upstreams = append(cfg.Upstreams, u)
	}
	return cfg, rows.Err()
}

// JevUpstreamInput 是保存时的一条上游。ID 为空 = 新建；APIKey 为空 = 沿用原密钥。
type JevUpstreamInput struct {
	ID      string `json:"id"`
	BaseURL string `json:"baseUrl"`
	APIKey  string `json:"apiKey"`
	Enabled bool   `json:"enabled"`
}

// SaveJevConfig 整份替换 jev 官方渠道的配置（上游按给出的顺序排；没出现的上游删掉），记审计。
func (s *Store) SaveJevConfig(adminID string, priceMicro int64, model string, upstreams []JevUpstreamInput) (models.OfficialJevConfig, error) {
	tx, err := s.beginWrite()
	if err != nil {
		return models.OfficialJevConfig{}, err
	}
	defer tx.Rollback()
	now := timeStr(time.Now().UTC())

	existing := map[string]string{}
	rows, err := tx.Query(`SELECT id, api_key FROM official_jev_upstreams`)
	if err != nil {
		return models.OfficialJevConfig{}, err
	}
	for rows.Next() {
		var id, key string
		if err := rows.Scan(&id, &key); err != nil {
			rows.Close()
			return models.OfficialJevConfig{}, err
		}
		existing[id] = key
	}
	rows.Close()

	keep := map[string]bool{}
	for i, in := range upstreams {
		key := strings.TrimSpace(in.APIKey)
		if in.ID != "" {
			old, ok := existing[in.ID]
			if !ok {
				return models.OfficialJevConfig{}, fmt.Errorf("上游 %s 不存在", in.ID)
			}
			if key == "" {
				key = old
			}
			if _, err := tx.Exec(`UPDATE official_jev_upstreams SET base_url = ?, api_key = ?, enabled = ?, sort_order = ?, updated_at = ? WHERE id = ?`,
				in.BaseURL, key, boolToInt(in.Enabled), i, now, in.ID); err != nil {
				return models.OfficialJevConfig{}, err
			}
			keep[in.ID] = true
			continue
		}
		id := newID()
		if _, err := tx.Exec(`INSERT INTO official_jev_upstreams (id, base_url, api_key, enabled, sort_order, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, in.BaseURL, key, boolToInt(in.Enabled), i, now, now); err != nil {
			return models.OfficialJevConfig{}, err
		}
		keep[id] = true
	}
	for id := range existing {
		if !keep[id] {
			if _, err := tx.Exec(`DELETE FROM official_jev_upstreams WHERE id = ?`, id); err != nil {
				return models.OfficialJevConfig{}, err
			}
		}
	}
	if _, err := tx.Exec(`INSERT INTO settings (key, value_micro, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value_micro = excluded.value_micro, updated_at = excluded.updated_at`,
		jevPriceSettingKey, priceMicro, now); err != nil {
		return models.OfficialJevConfig{}, err
	}
	if _, err := tx.Exec(`INSERT INTO hub_texts (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		jevModelTextKey, strings.TrimSpace(model), now); err != nil {
		return models.OfficialJevConfig{}, err
	}
	detail := fmt.Sprintf("jev 上游 %d 条，单价 %.4f USD/百万输入 token", len(upstreams), float64(priceMicro)/1e6)
	if err := appendBillingAudit(tx, adminID, "jev-config", "", detail); err != nil {
		return models.OfficialJevConfig{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.OfficialJevConfig{}, err
	}
	return s.GetJevConfig()
}
