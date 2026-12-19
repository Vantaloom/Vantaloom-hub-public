package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/models"
)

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

func (s *Store) MachineOwner(machineID string) (string, error) {
	var ownerID string
	err := s.db.QueryRow(`SELECT user_id FROM machines WHERE id = ?`, machineID).Scan(&ownerID)
	if err != nil {
		return "", err
	}
	return ownerID, nil
}

func (s *Store) UpsertMachine(userID, hardwareID, name, platform, arch, localIP, role string) (*models.Machine, error) {
	if hardwareID != "" {
		row := s.db.QueryRow(
			`SELECT id, created_at, name, name_custom, local_ip FROM machines WHERE user_id = ? AND hardware_id = ?`,
			userID, hardwareID,
		)
		var existingID, createdAt, existingName, existingLocalIP string
		var nameCustom int
		if err := row.Scan(&existingID, &createdAt, &existingName, &nameCustom, &existingLocalIP); err == nil {
			if nameCustom != 0 {
				name = existingName
			}
			if localIP == "" {
				localIP = existingLocalIP
			}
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
				HardwareID:    hardwareID,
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

	m := &models.Machine{
		ID:            newID(),
		UserID:        userID,
		HardwareID:    hardwareID,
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
		`SELECT id, user_id, name, hardware_id, platform, arch, public_ip, local_ip, overlay_fingerprint, role, last_heartbeat, created_at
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
		var hb, ca string
		if err := rows.Scan(&m.ID, &m.UserID, &m.Name, &m.HardwareID, &m.Platform, &m.Arch,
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

type MachineHeartbeatUpdate struct {
	PublicIP             *string
	LocalIP              string
	OverlayFingerprint   string
	OverlayEndpointsJSON string
	UpdateOverlay        bool
}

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

func (s *Store) ListPeerMachines(userID string, excludeMachineID string, includeControllers bool) ([]models.PeerMachineInfo, error) {
	var clauses []string
	if !includeControllers {
		clauses = append(clauses, "AND m.role != 'controller'")
	}
	clauses = append(clauses, "AND m.role != 'worker'")
	roleFilter := strings.Join(clauses, "\n		   ")
	rows, err := s.db.Query(
		`SELECT m.id, m.name, m.platform, m.arch,
		        m.overlay_fingerprint, m.overlay_endpoints, m.public_ip, m.local_ip,
		        m.last_heartbeat, m.user_id, u.name, m.role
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
		if err := rows.Scan(&p.ID, &p.Name, &p.Platform, &p.Arch,
			&p.OverlayFingerprint, &endpoints, &publicIP, &p.LocalIP,
			&p.LastHeartbeat, &p.OwnerID, &p.OwnerName, &p.Role); err != nil {
			return nil, err
		}
		p.PublicIP = publicIP.String
		if e := strings.TrimSpace(endpoints); e == "" || e == "null" {
			p.OverlayEndpoints = json.RawMessage("{}")
		} else {
			p.OverlayEndpoints = json.RawMessage(endpoints)
		}
		peers = append(peers, p)
	}
	return peers, nil
}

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
	s.DeleteTopologyEdgesForMachine(machineID)
	return nil
}
