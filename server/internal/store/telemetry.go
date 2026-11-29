package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/models"
)

// ErrTelemetryNotFound is returned when a telemetry report id doesn't exist.
var ErrTelemetryNotFound = errors.New("telemetry report not found")

// Per-field caps applied at the store boundary (defense in depth; the handler
// also caps the request body). Message is the only large field.
const (
	maxTelemetryMessageBytes = 8 << 10 // ~8 KB
	maxTelemetryFieldBytes   = 256     // small string fields
	maxTelemetryNetworkBytes = 4 << 10 // ~4 KB for the network JSON blob
)

func capStr(s string, max int) string {
	if len(s) > max {
		return s[:max]
	}
	return s
}

// TelemetryListFilter narrows a telemetry read query.
type TelemetryListFilter struct {
	DeviceID string    // empty = any device
	Since    time.Time // zero = no lower bound
	Limit    int       // already clamped by the caller
}

// InsertTelemetry stores one report. The caller is expected to have stamped
// ReceivedAt and (optionally) ClientIPCoarse. Oversized fields are truncated
// rather than rejected so a noisy client can't lose its whole report. The
// Network blob is validated/normalized to a JSON object ("{}" when empty or
// invalid).
// sanitizeProviderHost is server-side defense-in-depth: even though the client
// contract is "host only", strip any userinfo (credentials before '@') and any
// path/query (from the first '/' or '?') so a misbehaving/old client can never
// persist "user:pass@host/secret-path" into telemetry.
func sanitizeProviderHost(h string) string {
	h = strings.TrimSpace(h)
	if h == "" {
		return ""
	}
	// drop a scheme prefix if present (http://, https://)
	if i := strings.Index(h, "://"); i >= 0 {
		h = h[i+3:]
	}
	// drop userinfo
	if i := strings.LastIndex(h, "@"); i >= 0 {
		h = h[i+1:]
	}
	// drop path/query/fragment — keep host[:port] only
	if i := strings.IndexAny(h, "/?#"); i >= 0 {
		h = h[:i]
	}
	return h
}

func (s *Store) InsertTelemetry(r models.TelemetryReport) (models.TelemetryReport, error) {
	if r.ID == "" {
		r.ID = newID()
	}
	if r.ReceivedAt.IsZero() {
		r.ReceivedAt = time.Now().UTC()
	}

	r.DeviceID = capStr(r.DeviceID, maxTelemetryFieldBytes)
	r.AppVersion = capStr(r.AppVersion, maxTelemetryFieldBytes)
	r.OS = capStr(r.OS, maxTelemetryFieldBytes)
	r.Arch = capStr(r.Arch, maxTelemetryFieldBytes)
	r.GoVersion = capStr(r.GoVersion, maxTelemetryFieldBytes)
	r.Locale = capStr(r.Locale, maxTelemetryFieldBytes)
	r.TZ = capStr(r.TZ, maxTelemetryFieldBytes)
	r.ProviderName = capStr(r.ProviderName, maxTelemetryFieldBytes)
	r.ProviderHost = capStr(sanitizeProviderHost(r.ProviderHost), maxTelemetryFieldBytes)
	r.ErrorKind = capStr(r.ErrorKind, maxTelemetryFieldBytes)
	r.FallbackPath = capStr(r.FallbackPath, maxTelemetryFieldBytes)
	r.Message = capStr(r.Message, maxTelemetryMessageBytes)

	networkStr := normalizeNetworkJSON(r.Network)

	_, err := s.db.Exec(
		`INSERT INTO telemetry_reports
			(id, device_id, app_version, os, arch, go_version, num_cpu, locale, tz,
			 network, provider_name, provider_host, status_code, error_kind, message,
			 fallback_path, occurred_at, received_at, client_ip_coarse)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.DeviceID, r.AppVersion, r.OS, r.Arch, r.GoVersion, r.NumCPU, r.Locale, r.TZ,
		networkStr, r.ProviderName, r.ProviderHost, r.StatusCode, r.ErrorKind, r.Message,
		r.FallbackPath, occurredStr(r.OccurredAt), timeStr(r.ReceivedAt), r.ClientIPCoarse,
	)
	if err != nil {
		return models.TelemetryReport{}, err
	}
	r.Network = json.RawMessage(networkStr)
	return r, nil
}

// normalizeNetworkJSON returns a compact JSON object string. Empty/invalid input
// (or a non-object) collapses to "{}", and the result is capped so a hostile
// client can't bloat the row.
func normalizeNetworkJSON(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return "{}"
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
		return "{}"
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return "{}"
	}
	if len(b) > maxTelemetryNetworkBytes {
		return "{}"
	}
	return string(b)
}

// occurredStr formats a client timestamp, leaving it empty when unset (zero)
// rather than emitting the Go zero-time string.
func occurredStr(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return timeStr(t)
}

// ListTelemetry returns reports newest-first, filtered by the given criteria.
func (s *Store) ListTelemetry(f TelemetryListFilter) ([]models.TelemetryReport, error) {
	query := `SELECT id, device_id, app_version, os, arch, go_version, num_cpu, locale, tz,
		network, provider_name, provider_host, status_code, error_kind, message,
		fallback_path, occurred_at, received_at, client_ip_coarse
		FROM telemetry_reports WHERE 1=1`
	args := []any{}
	if f.DeviceID != "" {
		query += ` AND device_id = ?`
		args = append(args, f.DeviceID)
	}
	if !f.Since.IsZero() {
		query += ` AND received_at >= ?`
		args = append(args, timeStr(f.Since))
	}
	query += ` ORDER BY received_at DESC`
	if f.Limit > 0 {
		query += ` LIMIT ?`
		args = append(args, f.Limit)
	}

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.TelemetryReport{}
	for rows.Next() {
		r, err := scanTelemetry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetTelemetry returns a single report by id, or ErrTelemetryNotFound.
func (s *Store) GetTelemetry(id string) (models.TelemetryReport, error) {
	row := s.db.QueryRow(
		`SELECT id, device_id, app_version, os, arch, go_version, num_cpu, locale, tz,
			network, provider_name, provider_host, status_code, error_kind, message,
			fallback_path, occurred_at, received_at, client_ip_coarse
		 FROM telemetry_reports WHERE id = ?`, id,
	)
	r, err := scanTelemetry(row)
	if errors.Is(err, sql.ErrNoRows) {
		return models.TelemetryReport{}, ErrTelemetryNotFound
	}
	if err != nil {
		return models.TelemetryReport{}, err
	}
	return r, nil
}

// scanner abstracts *sql.Row and *sql.Rows so one scan helper serves both.
type scanner interface {
	Scan(dest ...any) error
}

func scanTelemetry(sc scanner) (models.TelemetryReport, error) {
	var r models.TelemetryReport
	var network sql.NullString
	var occurred, received string
	if err := sc.Scan(
		&r.ID, &r.DeviceID, &r.AppVersion, &r.OS, &r.Arch, &r.GoVersion, &r.NumCPU,
		&r.Locale, &r.TZ, &network, &r.ProviderName, &r.ProviderHost, &r.StatusCode,
		&r.ErrorKind, &r.Message, &r.FallbackPath, &occurred, &received, &r.ClientIPCoarse,
	); err != nil {
		return models.TelemetryReport{}, err
	}
	netStr := network.String
	if strings.TrimSpace(netStr) == "" {
		netStr = "{}"
	}
	r.Network = json.RawMessage(netStr)
	r.OccurredAt = parseTime(occurred)
	r.ReceivedAt = parseTime(received)
	return r, nil
}
