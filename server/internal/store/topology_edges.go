package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// TopologyEdge represents a persisted unidirectional access relationship (`FromMachineID -> ToMachineID`)
// within an account's mesh topology. Reverse access (`ToMachineID -> FromMachineID`) is an independent row.
type TopologyEdge struct {
	PinnedVia           string   `json:"pinnedVia,omitempty"`
	ID                  string   `json:"id"`
	UserID              string   `json:"userId"`
	FromMachineID       string   `json:"fromMachineId"`
	ToMachineID         string   `json:"toMachineId"`
	AuthState           string   `json:"authState"` // "pending" | "granted" | "denied"
	Connected           bool     `json:"connected"`
	Transport           string   `json:"transport"`
	ViaMachineIDs       []string `json:"viaMachineIds"`
	RTTMs               int      `json:"rttMs"`
	TxBytes             int64    `json:"txBytes"`
	RxBytes             int64    `json:"rxBytes"`
	TxBytesPerSec       int64    `json:"txBytesPerSec"`
	RxBytesPerSec       int64    `json:"rxBytesPerSec"`
	LastHandshakeUnixMs int64    `json:"lastHandshakeUnixMs,omitempty"`
	LastError           string   `json:"lastError,omitempty"`
	CreatedAt           string   `json:"createdAt"`
	UpdatedAt           string   `json:"updatedAt"`
}

func newTopologyEdgeID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "edge_" + hex.EncodeToString(b)
}

func (s *Store) ensureTopologyEdgesSchema() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS machine_topology_edges (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			from_machine_id TEXT NOT NULL,
			to_machine_id TEXT NOT NULL,
			auth_state TEXT NOT NULL DEFAULT 'pending',
			connected INTEGER NOT NULL DEFAULT 0,
			transport TEXT NOT NULL DEFAULT 'offline',
			via_machine_ids TEXT NOT NULL DEFAULT '[]',
			rtt_ms INTEGER NOT NULL DEFAULT 0,
			tx_bytes INTEGER NOT NULL DEFAULT 0,
			rx_bytes INTEGER NOT NULL DEFAULT 0,
			tx_rate_bps INTEGER NOT NULL DEFAULT 0,
			rx_rate_bps INTEGER NOT NULL DEFAULT 0,
			last_handshake_unix_ms INTEGER NOT NULL DEFAULT 0,
			last_error TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE(user_id, from_machine_id, to_machine_id)
		);
		CREATE INDEX IF NOT EXISTS idx_topology_edges_user ON machine_topology_edges(user_id);
	`)
	if err != nil {
		return err
	}
	// 旧库就地补列，仅忽略已存在的列。
	for _, column := range []string{
		"pinned_via TEXT NOT NULL DEFAULT ''",
		"tx_rate_bps INTEGER NOT NULL DEFAULT 0",
		"rx_rate_bps INTEGER NOT NULL DEFAULT 0",
		"last_handshake_unix_ms INTEGER NOT NULL DEFAULT 0",
	} {
		if _, err := s.db.Exec("ALTER TABLE machine_topology_edges ADD COLUMN " + column); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
			return err
		}
	}
	return nil
}

func normalizeEdgeAuthState(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "granted":
		return "granted"
	case "denied":
		return "denied"
	default:
		return "pending"
	}
}

func (s *Store) ListTopologyEdgesByUser(userID string) ([]TopologyEdge, error) {
	rows, err := s.db.Query(`
		SELECT pinned_via, id, user_id, from_machine_id, to_machine_id, auth_state, connected,
		       transport, via_machine_ids, rtt_ms, tx_bytes, rx_bytes, tx_rate_bps, rx_rate_bps, last_handshake_unix_ms, last_error, created_at, updated_at
		FROM machine_topology_edges
		WHERE user_id = ?
		ORDER BY created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]TopologyEdge, 0)
	for rows.Next() {
		var e TopologyEdge
		var connInt int
		var viaRaw string
		if err := rows.Scan(
			&e.PinnedVia, &e.ID, &e.UserID, &e.FromMachineID, &e.ToMachineID, &e.AuthState, &connInt,
			&e.Transport, &viaRaw, &e.RTTMs, &e.TxBytes, &e.RxBytes, &e.TxBytesPerSec, &e.RxBytesPerSec, &e.LastHandshakeUnixMs, &e.LastError, &e.CreatedAt, &e.UpdatedAt,
		); err != nil {
			return nil, err
		}
		e.Connected = connInt != 0
		if viaRaw != "" {
			_ = json.Unmarshal([]byte(viaRaw), &e.ViaMachineIDs)
		}
		if e.ViaMachineIDs == nil {
			e.ViaMachineIDs = []string{}
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) CreateOrTouchDirectionalEdge(userID, fromMachineID, toMachineID string, viaMachineIDs []string, pin ...string) (TopologyEdge, error) {
	fromID := strings.TrimSpace(fromMachineID)
	toID := strings.TrimSpace(toMachineID)
	if userID == "" || fromID == "" || toID == "" || fromID == toID {
		return TopologyEdge{}, errors.New("valid distinct fromMachineId and toMachineId are required")
	}
	viaClean := make([]string, 0, len(viaMachineIDs))
	for _, v := range viaMachineIDs {
		vt := strings.TrimSpace(v)
		if vt != "" && vt != fromID && vt != toID {
			viaClean = append(viaClean, vt)
		}
	}
	var pinned any
	if len(pin) > 0 {
		pinned = pin[0]
	}
	viaBytes, _ := json.Marshal(viaClean)
	now := time.Now().UTC().Format(time.RFC3339)

	// If edge already exists and is "granted", preserve "granted"; if "denied", reset to "pending" on new drag request.
	var pinID string
	if len(pin) > 0 {
		pinID = pin[0]
	}
	var existingPin, existingID, existingAuth, existingViaRaw, createdAt string
	var connInt, rtt int
	var transport, lastErr string
	var txB, rxB, txRate, rxRate, lastHandshake int64
	err := s.db.QueryRow(`
		SELECT pinned_via, id, auth_state, connected, transport, via_machine_ids, rtt_ms, tx_bytes, rx_bytes, tx_rate_bps, rx_rate_bps, last_handshake_unix_ms, last_error, created_at
		FROM machine_topology_edges
		WHERE user_id = ? AND from_machine_id = ? AND to_machine_id = ?
	`, userID, fromID, toID).Scan(&existingPin, &existingID, &existingAuth, &connInt, &transport, &existingViaRaw, &rtt, &txB, &rxB, &txRate, &rxRate, &lastHandshake, &lastErr, &createdAt)
	if err == nil {
		if pinned == nil {
			pinID = existingPin
		}
		if pinID != existingPin {
			connInt = 0
		}
		nextAuth := existingAuth
		if nextAuth == "denied" {
			nextAuth = "pending"
			connInt = 0
		}
		finalVia := viaClean
		finalViaJSON := string(viaBytes)
		if viaMachineIDs == nil {
			finalViaJSON = existingViaRaw
			if finalViaJSON == "" {
				finalViaJSON = "[]"
			}
			_ = json.Unmarshal([]byte(finalViaJSON), &finalVia)
			if finalVia == nil {
				finalVia = []string{}
			}
		}
		updated, uErr := s.db.Exec(`
			UPDATE machine_topology_edges
			SET pinned_via=coalesce(?,pinned_via),auth_state = ?, connected = ?, via_machine_ids = ?, updated_at = ?
			WHERE id = ? AND auth_state = ? AND pinned_via = ?
		`, pinned, nextAuth, connInt, finalViaJSON, now, existingID, existingAuth, existingPin)
		if uErr != nil {
			return TopologyEdge{}, uErr
		}
		if rows, err := updated.RowsAffected(); err != nil || rows != 1 {
			return TopologyEdge{}, errors.New("连线授权已变化，请刷新")
		}
		return TopologyEdge{
			PinnedVia: pinID, ID: existingID, UserID: userID, FromMachineID: fromID, ToMachineID: toID,
			AuthState: nextAuth, Connected: connInt != 0, Transport: transport,
			ViaMachineIDs: finalVia, RTTMs: rtt, TxBytes: txB, RxBytes: rxB,
			TxBytesPerSec: txRate, RxBytesPerSec: rxRate, LastHandshakeUnixMs: lastHandshake,
			LastError: lastErr, CreatedAt: createdAt, UpdatedAt: now,
		}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return TopologyEdge{}, err
	}

	id := newTopologyEdgeID()
	tr := "offline"
	if len(viaClean) > 0 {
		tr = "mesh"
	}
	_, iErr := s.db.Exec(`
		INSERT INTO machine_topology_edges
		(pinned_via,id, user_id, from_machine_id, to_machine_id, auth_state, connected, transport, via_machine_ids, rtt_ms, tx_bytes, rx_bytes, last_error, created_at, updated_at)
		VALUES (coalesce(?,''),?, ?, ?, ?, 'pending', 0, ?, ?, 0, 0, 0, '等待被访问端接受授权', ?, ?)
	`, pinned, id, userID, fromID, toID, tr, string(viaBytes), now, now)
	if iErr != nil {
		return TopologyEdge{}, iErr
	}
	return TopologyEdge{
		PinnedVia: pinID, ID: id, UserID: userID, FromMachineID: fromID, ToMachineID: toID,
		AuthState: "pending", Connected: false, Transport: tr,
		ViaMachineIDs: viaClean, LastError: "等待被访问端接受授权", CreatedAt: now, UpdatedAt: now,
	}, nil
}

type TopologyEdgeUpdate struct {
	AuthState           string
	Connected           bool
	Transport           string
	ViaMachineIDs       []string
	RTTMs               int
	TxBytes             int64
	RxBytes             int64
	TxBytesPerSec       int64
	RxBytesPerSec       int64
	LastHandshakeUnixMs int64
	LastError           string
}

func (s *Store) UpsertTopologyEdgeState(userID, fromMachineID, toMachineID string, up TopologyEdgeUpdate) (TopologyEdge, error) {
	// A late heartbeat must not recreate a deleted grant or move a denial back to pending.
	var existing TopologyEdge
	var viaRaw string
	err := s.db.QueryRow(`SELECT id,auth_state,pinned_via,transport,via_machine_ids FROM machine_topology_edges
		WHERE user_id=? AND from_machine_id=? AND to_machine_id=?`, userID, fromMachineID, toMachineID).Scan(&existing.ID, &existing.AuthState, &existing.PinnedVia, &existing.Transport, &viaRaw)
	if err != nil {
		return TopologyEdge{}, err
	}
	if err = json.Unmarshal([]byte(viaRaw), &existing.ViaMachineIDs); err != nil {
		return TopologyEdge{}, err
	}
	authSt := existing.AuthState
	if strings.TrimSpace(up.AuthState) != "" {
		authSt = normalizeEdgeAuthState(up.AuthState)
	}
	connInt := 0
	if authSt == "granted" && up.Connected {
		if pin := existing.PinnedVia; pin != "" && (up.Transport != "public" || len(up.ViaMachineIDs) != 1 || up.ViaMachineIDs[0] != pin) {
			return TopologyEdge{}, errors.New("状态上报与固定跳板不一致，请刷新")
		}
		connInt = 1
	}
	tr := strings.TrimSpace(up.Transport)
	if tr == "" {
		tr = existing.Transport
		if tr == "" {
			tr = "direct"
		}
	}
	viaClean := up.ViaMachineIDs
	if viaClean == nil {
		viaClean = existing.ViaMachineIDs
		if viaClean == nil {
			viaClean = []string{}
		}
	}
	viaBytes, _ := json.Marshal(viaClean)
	now := time.Now().UTC().Format(time.RFC3339)

	result, err := s.db.Exec(`
		UPDATE machine_topology_edges
		SET auth_state = ?, connected = ?, transport = ?, via_machine_ids = ?,
		    rtt_ms = ?, tx_bytes = ?, rx_bytes = ?, tx_rate_bps = ?, rx_rate_bps = ?, last_handshake_unix_ms = ?, last_error = ?, updated_at = ?
		WHERE id = ? AND auth_state=? AND pinned_via=?
	`, authSt, connInt, tr, string(viaBytes), up.RTTMs, up.TxBytes, up.RxBytes, up.TxBytesPerSec, up.RxBytesPerSec, up.LastHandshakeUnixMs, strings.TrimSpace(up.LastError), now, existing.ID, existing.AuthState, existing.PinnedVia)
	if err != nil {
		return TopologyEdge{}, err
	}
	if rows, err := result.RowsAffected(); err != nil || rows != 1 {
		return TopologyEdge{}, errors.New("连线授权已变化，请刷新")
	}
	list, err := s.ListTopologyEdgesByUser(userID)
	if err != nil {
		return TopologyEdge{}, err
	}
	for _, item := range list {
		if item.FromMachineID == fromMachineID && item.ToMachineID == toMachineID {
			return item, nil
		}
	}
	return TopologyEdge{}, sql.ErrNoRows
}

func (s *Store) DeleteTopologyEdge(userID, fromMachineID, toMachineID string) error {
	_, err := s.db.Exec(`
		DELETE FROM machine_topology_edges
		WHERE user_id = ? AND from_machine_id = ? AND to_machine_id = ?
	`, userID, strings.TrimSpace(fromMachineID), strings.TrimSpace(toMachineID))
	return err
}

func (s *Store) DeleteTopologyEdgesForMachine(machineID string) {
	_, _ = s.db.Exec(`DELETE FROM machine_topology_edges WHERE from_machine_id = ? OR to_machine_id = ?`, machineID, machineID)
}
