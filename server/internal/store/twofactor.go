package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// twofactor.go —— 双因素认证的持久化（2026-11，见 internal/auth/totp.go）。
//
// users 表上加几列（迁移在 migrateTwoFactor）：
//
//	totp_secret     已开启的密钥（加密后）
//	totp_pending    正在设置、还没通过自测的密钥（加密后）；开启成功即清空
//	totp_enabled    1 = 已开启
//	totp_recovery   恢复码哈希的 JSON 数组（用一个删一个）
//	totp_last_step  最后一次成功用过的时间步（防重放）
//	totp_enabled_at 开启时间

// TwoFactorState 是一个账号的双因素状态。
type TwoFactorState struct {
	Enabled       bool
	SealedSecret  string
	SealedPending string
	RecoveryHash  []string
	LastStep      int64
	EnabledAt     string
}

func (s *Store) migrateTwoFactor() {
	for _, stmt := range []string{
		`ALTER TABLE users ADD COLUMN totp_secret TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE users ADD COLUMN totp_pending TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE users ADD COLUMN totp_enabled INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE users ADD COLUMN totp_recovery TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE users ADD COLUMN totp_last_step INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE users ADD COLUMN totp_enabled_at TEXT NOT NULL DEFAULT ''`,
	} {
		s.db.Exec(stmt) // ADD COLUMN 不幂等：已存在时报错，忽略即可（同 is_admin 的做法）
	}
}

// GetTwoFactor 读一个账号的双因素状态。
func (s *Store) GetTwoFactor(userID string) (TwoFactorState, error) {
	var state TwoFactorState
	var enabled int
	var recovery string
	err := s.db.QueryRow(`SELECT totp_enabled, totp_secret, totp_pending, totp_recovery, totp_last_step, totp_enabled_at FROM users WHERE id = ?`, userID).
		Scan(&enabled, &state.SealedSecret, &state.SealedPending, &recovery, &state.LastStep, &state.EnabledAt)
	if err != nil {
		return state, err
	}
	state.Enabled = enabled == 1
	if recovery != "" {
		_ = json.Unmarshal([]byte(recovery), &state.RecoveryHash)
	}
	return state, nil
}

// SetTwoFactorPending 记下一把正在设置的密钥（覆盖上一次没完成的）。
func (s *Store) SetTwoFactorPending(userID, sealed string) error {
	return execOne(s.db, `UPDATE users SET totp_pending = ? WHERE id = ?`, sealed, userID)
}

// EnableTwoFactor 把通过自测的密钥正式启用，换上新的恢复码。
func (s *Store) EnableTwoFactor(userID, sealedSecret string, recoveryHashes []string, step int64) error {
	recovery, _ := json.Marshal(recoveryHashes)
	return execOne(s.db, `UPDATE users SET totp_enabled = 1, totp_secret = ?, totp_pending = '', totp_recovery = ?, totp_last_step = ?, totp_enabled_at = ? WHERE id = ?`,
		sealedSecret, string(recovery), step, time.Now().UTC().Format(time.RFC3339), userID)
}

// DisableTwoFactor 关闭双因素并清掉所有相关数据。
func (s *Store) DisableTwoFactor(userID string) error {
	return execOne(s.db, `UPDATE users SET totp_enabled = 0, totp_secret = '', totp_pending = '', totp_recovery = '', totp_last_step = 0, totp_enabled_at = '' WHERE id = ?`, userID)
}

// SetTwoFactorLastStep 记下这次成功用掉的时间步（只往前推，不往回退）。
func (s *Store) SetTwoFactorLastStep(userID string, step int64) error {
	_, err := s.db.Exec(`UPDATE users SET totp_last_step = ? WHERE id = ? AND totp_last_step < ?`, step, userID, step)
	return err
}

// ReplaceRecoveryCodes 换一整套恢复码。
func (s *Store) ReplaceRecoveryCodes(userID string, hashes []string) error {
	recovery, _ := json.Marshal(hashes)
	return execOne(s.db, `UPDATE users SET totp_recovery = ? WHERE id = ?`, string(recovery), userID)
}

// ConsumeRecoveryCode 用掉一个恢复码：命中就从列表里删掉并返回 true。
func (s *Store) ConsumeRecoveryCode(userID, hash string) (bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var recovery string
	if err := tx.QueryRow(`SELECT totp_recovery FROM users WHERE id = ?`, userID).Scan(&recovery); err != nil {
		return false, err
	}
	var hashes []string
	if recovery != "" {
		_ = json.Unmarshal([]byte(recovery), &hashes)
	}
	kept := hashes[:0]
	found := false
	for _, h := range hashes {
		if !found && h == hash {
			found = true
			continue
		}
		kept = append(kept, h)
	}
	if !found {
		return false, nil
	}
	data, _ := json.Marshal(kept)
	if _, err := tx.Exec(`UPDATE users SET totp_recovery = ? WHERE id = ?`, string(data), userID); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// TwoFactorEnabledUsers 返回开启了双因素的账号 id 集合（管理后台用）。
func (s *Store) TwoFactorEnabledUsers() (map[string]bool, error) {
	rows, err := s.db.Query(`SELECT id FROM users WHERE totp_enabled = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func execOne(db *sql.DB, query string, args ...any) error {
	res, err := db.Exec(query, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("user not found: %w", errNoUser)
	}
	return nil
}

var errNoUser = errors.New("no such user")
