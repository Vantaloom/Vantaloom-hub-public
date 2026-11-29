package store

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/vantaloom/hub/internal/models"
)

// TestInsertAndListTelemetry covers the round-trip: insert stamps an id, the
// network blob normalizes to a JSON object, and ListTelemetry returns reports
// newest-first with the deviceId/since filters applied.
func TestInsertAndListTelemetry(t *testing.T) {
	s := newTestStore(t)

	older := models.TelemetryReport{
		DeviceID:     "dev-A",
		AppVersion:   "0.7.0",
		OS:           "windows",
		Arch:         "amd64",
		ErrorKind:    "tls_reset",
		ProviderHost: "api.example.com",
		Network:      json.RawMessage(`{"proxyMode":"system","enableUTLS":true}`),
		OccurredAt:   time.Now().UTC().Add(-2 * time.Hour),
		ReceivedAt:   time.Now().UTC().Add(-2 * time.Hour),
	}
	r1, err := s.InsertTelemetry(older)
	if err != nil {
		t.Fatalf("insert older: %v", err)
	}
	if r1.ID == "" {
		t.Fatal("expected an auto-assigned id")
	}

	newer := models.TelemetryReport{
		DeviceID:   "dev-B",
		ErrorKind:  "timeout",
		ReceivedAt: time.Now().UTC(),
	}
	if _, err := s.InsertTelemetry(newer); err != nil {
		t.Fatalf("insert newer: %v", err)
	}

	// No filter: newest first.
	all, err := s.ListTelemetry(TelemetryListFilter{Limit: 100})
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 reports, got %d", len(all))
	}
	if all[0].DeviceID != "dev-B" {
		t.Fatalf("expected newest (dev-B) first, got %s", all[0].DeviceID)
	}

	// deviceId filter.
	onlyA, err := s.ListTelemetry(TelemetryListFilter{DeviceID: "dev-A", Limit: 100})
	if err != nil {
		t.Fatalf("list dev-A: %v", err)
	}
	if len(onlyA) != 1 || onlyA[0].DeviceID != "dev-A" {
		t.Fatalf("deviceId filter failed: got %+v", onlyA)
	}
	// Network blob preserved as a JSON object.
	if !strings.Contains(string(onlyA[0].Network), "enableUTLS") {
		t.Fatalf("expected network blob preserved, got %s", onlyA[0].Network)
	}

	// since filter excludes the 2h-old report.
	recent, err := s.ListTelemetry(TelemetryListFilter{Since: time.Now().UTC().Add(-1 * time.Hour), Limit: 100})
	if err != nil {
		t.Fatalf("list since: %v", err)
	}
	if len(recent) != 1 || recent[0].DeviceID != "dev-B" {
		t.Fatalf("since filter failed: got %+v", recent)
	}
}

// TestInsertTelemetryNormalizesNetwork proves an empty/invalid network blob
// collapses to "{}" rather than null or invalid JSON.
func TestInsertTelemetryNormalizesNetwork(t *testing.T) {
	s := newTestStore(t)

	r, err := s.InsertTelemetry(models.TelemetryReport{DeviceID: "d", ReceivedAt: time.Now().UTC()})
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if string(r.Network) != "{}" {
		t.Fatalf("expected empty network to normalize to {}, got %q", r.Network)
	}

	got, err := s.GetTelemetry(r.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if string(got.Network) != "{}" {
		t.Fatalf("expected stored network {}, got %q", got.Network)
	}
}

// TestMessageCap proves an oversized error message is truncated rather than
// rejected or stored unbounded.
func TestMessageCap(t *testing.T) {
	s := newTestStore(t)
	huge := strings.Repeat("x", maxTelemetryMessageBytes+5000)
	r, err := s.InsertTelemetry(models.TelemetryReport{DeviceID: "d", Message: huge, ReceivedAt: time.Now().UTC()})
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if len(r.Message) != maxTelemetryMessageBytes {
		t.Fatalf("expected message capped to %d, got %d", maxTelemetryMessageBytes, len(r.Message))
	}
}

// TestGetTelemetryNotFound proves a missing id returns the sentinel.
func TestGetTelemetryNotFound(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.GetTelemetry("nope"); err != ErrTelemetryNotFound {
		t.Fatalf("expected ErrTelemetryNotFound, got %v", err)
	}
}
