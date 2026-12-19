package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/vantaloom/hub/internal/models"
)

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
		if err := rows.Scan(&k.ID, &k.UserID, &k.Name, &k.KeyPrefix, &lastUsed, &ca); err != nil {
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
	if err := row.Scan(&k.ID, &k.UserID, &k.Name, &k.KeyHash, &k.KeyPrefix, &lastUsed, &ca); err != nil {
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
	_, err := s.db.Exec(`DELETE FROM api_keys WHERE id = ? AND user_id = ?`, keyID, userID)
	return err
}

func (s *Store) TouchApiKey(keyID string) error {
	_, err := s.db.Exec(`UPDATE api_keys SET last_used_at = ? WHERE id = ?`, timeStr(time.Now().UTC()), keyID)
	return err
}

// ── Device Tokens ──

func (s *Store) CreateDeviceToken(userID string) (string, error) {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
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

type DeviceGrant struct {
	UserID string
}

func (s *Store) ConsumeDeviceGrant(token string) (DeviceGrant, error) {
	row := s.db.QueryRow(
		`SELECT user_id, expires_at, used FROM device_tokens WHERE token = ?`,
		token,
	)

	var userID, expiresAt string
	var used int
	if err := row.Scan(&userID, &expiresAt, &used); err != nil {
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

	return DeviceGrant{UserID: userID}, nil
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
		`SELECT id, user_id, name, platform, arch, public_ip, local_ip, overlay_fingerprint, role, last_heartbeat, created_at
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
			&publicIP, &m.LocalIP, &m.OverlayFingerprint, &m.Role, &hb, &ca); err != nil {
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
	s.db.QueryRow(`SELECT COUNT(*) FROM api_keys`).Scan(&stats.TotalApiKeys)
	return stats, nil
}

func (s *Store) AdminDeleteUser(userID string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM api_keys WHERE user_id = ?`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM device_tokens WHERE user_id = ?`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM machine_topology_edges WHERE user_id = ?`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM machines WHERE user_id = ?`, userID); err != nil {
		return err
	}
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
	s.DeleteTopologyEdgesForMachine(machineID)
	return nil
}
