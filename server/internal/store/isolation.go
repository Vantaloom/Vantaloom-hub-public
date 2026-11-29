package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// ── 机器隔离 + 一次性接入码（2026-10）──
//
// 隔离是单向的：账号里的其它机器能看见、连接、操控一台隔离机器；隔离机器
// 看不见、连不上它们，也不参与任何账号级同步。执法在 api/isolation.go，
// 这里只存两样东西：
//
//   - machines.isolated —— 这台机器现在是不是隔离的（设置里可以随时切换）；
//   - device_tokens.isolated —— 这张设备令牌是不是**接入码**：用它接入的机器
//     默认隔离，拿到的是绑定到那台机器的令牌，而不是账号级的通行证。

// ErrMachineNotFound 表示机器不存在或不属于该账号。
var ErrMachineNotFound = errors.New("machine not found")

// 接入码的有效期上下限。接入码是给「agent 经 SSH 帮你装另一台机器」用的，
// 装完就用掉——默认 15 分钟，最长 1 小时，不留长期可用的东西在外面。
const (
	EnrollmentCodeDefaultTTL = 15 * time.Minute
	EnrollmentCodeMaxTTL     = time.Hour
	enrollmentCodePrefix     = "vtl_enr_"
)

func (s *Store) migrateIsolation() {
	// ALTER TABLE ADD COLUMN 不幂等：列已存在时报错，与本文件其它迁移一样忽略。
	s.db.Exec(`ALTER TABLE machines ADD COLUMN isolated INTEGER NOT NULL DEFAULT 0`)
	s.db.Exec(`ALTER TABLE device_tokens ADD COLUMN isolated INTEGER NOT NULL DEFAULT 0`)
}

// CreateEnrollmentCode 签发一张一次性接入码：属于 userID，ttl 内有效、只能用一次，
// 用它接入的机器默认隔离。ttl 落在 (0, EnrollmentCodeMaxTTL] 之外时取默认值。
func (s *Store) CreateEnrollmentCode(userID string, ttl time.Duration) (string, time.Time, error) {
	if ttl <= 0 || ttl > EnrollmentCodeMaxTTL {
		ttl = EnrollmentCodeDefaultTTL
	}
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", time.Time{}, err
	}
	code := enrollmentCodePrefix + hex.EncodeToString(b)
	expires := time.Now().UTC().Add(ttl)
	_, err := s.db.Exec(
		`INSERT INTO device_tokens (token, user_id, expires_at, used, isolated) VALUES (?, ?, ?, 0, 1)`,
		code, userID, timeStr(expires),
	)
	if err != nil {
		return "", time.Time{}, err
	}
	return code, expires, nil
}

// MachineIsolation 报告 userID 名下的 machineID 是否存在、是否隔离。
func (s *Store) MachineIsolation(userID, machineID string) (exists, isolated bool, err error) {
	var v int
	err = s.db.QueryRow(
		`SELECT isolated FROM machines WHERE id = ? AND user_id = ?`,
		machineID, userID,
	).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return true, v != 0, nil
}

// MachineIsolationByHardwareID 查 userID 名下有没有这个硬件 id 的机器、它隔离没有。
func (s *Store) MachineIsolationByHardwareID(userID, hardwareID string) (found, isolated bool, err error) {
	var v int
	err = s.db.QueryRow(
		`SELECT isolated FROM machines WHERE user_id = ? AND hardware_id = ?`,
		userID, hardwareID,
	).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return true, v != 0, nil
}

// SetMachineIsolated 切换 userID 名下一台机器的隔离状态。
func (s *Store) SetMachineIsolated(userID, machineID string, isolated bool) error {
	v := 0
	if isolated {
		v = 1
	}
	res, err := s.db.Exec(
		`UPDATE machines SET isolated = ? WHERE id = ? AND user_id = ?`,
		v, machineID, userID,
	)
	if err != nil {
		return fmt.Errorf("set machine isolation: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrMachineNotFound
	}
	return nil
}

// MachineIsolatedByID 只按 id 查隔离状态（信令 / 中继层只有 machineID）。
// 机器不存在时返回 false。
func (s *Store) MachineIsolatedByID(machineID string) (bool, error) {
	var v int
	err := s.db.QueryRow(`SELECT isolated FROM machines WHERE id = ?`, machineID).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return v != 0, nil
}
