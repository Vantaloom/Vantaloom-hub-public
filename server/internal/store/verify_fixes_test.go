package store

import (
	"path/filepath"
	"testing"
)

// newTestStore creates an isolated store backed by a temp DB file.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	s, err := New(dbPath)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// TestUpsertMachineDedup verifies deduplication: re-registering the same hardware ID
// reuses the same machine row (no duplicates) and updates mutable fields.
func TestUpsertMachineDedup(t *testing.T) {
	s := newTestStore(t)
	u, err := s.CreateUser("Alice", "alice@example.com", "hash")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	m1, err := s.UpsertMachine(u.ID, "hw-abc", "laptop", "darwin", "arm64", "127.0.0.1", "")
	if err != nil {
		t.Fatalf("upsert 1: %v", err)
	}
	m2, err := s.UpsertMachine(u.ID, "hw-abc", "laptop-renamed", "darwin", "arm64", "127.0.0.1", "")
	if err != nil {
		t.Fatalf("upsert 2: %v", err)
	}

	if m1.ID != m2.ID {
		t.Fatalf("expected same machine ID on re-register, got %s vs %s", m1.ID, m2.ID)
	}
	if m2.Name != "laptop-renamed" {
		t.Fatalf("expected name updated to laptop-renamed, got %s", m2.Name)
	}

	machines, err := s.ListMachinesByUser(u.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(machines) != 1 {
		t.Fatalf("expected exactly 1 machine after double-register, got %d", len(machines))
	}

	// A different hardware ID must create a separate machine.
	m3, err := s.UpsertMachine(u.ID, "hw-xyz", "desktop", "windows", "amd64", "127.0.0.1", "")
	if err != nil {
		t.Fatalf("upsert 3: %v", err)
	}
	if m3.ID == m1.ID {
		t.Fatal("different hardware ID should yield a different machine")
	}
	machines, _ = s.ListMachinesByUser(u.ID)
	if len(machines) != 2 {
		t.Fatalf("expected 2 machines for 2 distinct hardware IDs, got %d", len(machines))
	}
}

// TestDeleteMachine proves a machine the user owns is removed and no longer
// appears in the user's machine list.
func TestDeleteMachine(t *testing.T) {
	s := newTestStore(t)
	u, _ := s.CreateUser("Bob", "bob@example.com", "hash")

	m, err := s.UpsertMachine(u.ID, "hw-1", "box", "linux", "amd64", "10.0.0.1", "")
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}

	if err := s.DeleteMachine(m.ID, u.ID); err != nil {
		t.Fatalf("delete machine: %v", err)
	}

	machines, _ := s.ListMachinesByUser(u.ID)
	if len(machines) != 0 {
		t.Fatalf("expected 0 machines after delete, got %d", len(machines))
	}
}

// TestDeleteMachineRejectsForeignOwner proves a user can't delete another
// user's machine.
func TestDeleteMachineRejectsForeignOwner(t *testing.T) {
	s := newTestStore(t)
	owner, _ := s.CreateUser("Owner", "owner@example.com", "hash")
	other, _ := s.CreateUser("Other", "other@example.com", "hash")

	m, _ := s.UpsertMachine(owner.ID, "hw-owned", "box", "linux", "amd64", "10.0.0.2", "")

	if err := s.DeleteMachine(m.ID, other.ID); err == nil {
		t.Fatal("expected error when deleting a machine owned by another user")
	}
	// Machine must still exist for the real owner.
	machines, _ := s.ListMachinesByUser(owner.ID)
	if len(machines) != 1 {
		t.Fatalf("expected owner's machine to survive foreign delete attempt, got %d", len(machines))
	}
}
