package store

import "testing"

func TestUserPrefsLastWriteWins(t *testing.T) {
	s := newTestStore(t)

	// Empty before any write.
	data, at, err := s.GetUserPrefs("u1")
	if err != nil || data != "" || at != "" {
		t.Fatalf("empty read: %q %q %v", data, at, err)
	}

	// First write applies.
	applied, err := s.SetUserPrefs("u1", `{"theme":"jelly"}`, "2026-07-14T01:00:00Z")
	if err != nil || !applied {
		t.Fatalf("first write: applied=%v err=%v", applied, err)
	}

	// Stale write (older timestamp) is rejected atomically.
	applied, err = s.SetUserPrefs("u1", `{"theme":"default"}`, "2026-07-14T00:59:59Z")
	if err != nil || applied {
		t.Fatalf("stale write must not apply: applied=%v err=%v", applied, err)
	}
	data, at, _ = s.GetUserPrefs("u1")
	if data != `{"theme":"jelly"}` || at != "2026-07-14T01:00:00Z" {
		t.Fatalf("stale write clobbered row: %q %q", data, at)
	}

	// Newer write wins.
	applied, err = s.SetUserPrefs("u1", `{"theme":"default"}`, "2026-07-14T01:00:01Z")
	if err != nil || !applied {
		t.Fatalf("newer write: applied=%v err=%v", applied, err)
	}
	data, _, _ = s.GetUserPrefs("u1")
	if data != `{"theme":"default"}` {
		t.Fatalf("newer write not stored: %q", data)
	}

	// Equal timestamp does NOT apply (strictly-newer rule) — idempotent replays
	// of the same push are no-ops.
	applied, err = s.SetUserPrefs("u1", `{"theme":"x"}`, "2026-07-14T01:00:01Z")
	if err != nil || applied {
		t.Fatalf("equal-timestamp write must not apply: applied=%v err=%v", applied, err)
	}

	// Per-user isolation.
	if _, err := s.SetUserPrefs("u2", `{"theme":"jelly"}`, "2026-07-14T02:00:00Z"); err != nil {
		t.Fatal(err)
	}
	data, _, _ = s.GetUserPrefs("u1")
	if data != `{"theme":"default"}` {
		t.Fatalf("cross-user bleed: %q", data)
	}
}
