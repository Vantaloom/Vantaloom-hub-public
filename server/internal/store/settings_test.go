package store

import "testing"

// TestFlatSearchPriceRoundTrip covers the settings round-trip: an unset price
// reads as 0, a set value reads back, and a subsequent set upserts (overwrites).
func TestFlatSearchPriceRoundTrip(t *testing.T) {
	s := newTestStore(t)

	got, err := s.GetFlatSearchPrice()
	if err != nil {
		t.Fatalf("get (unset): %v", err)
	}
	if got != 0 {
		t.Fatalf("unset price = %d, want 0", got)
	}

	if err := s.SetFlatSearchPrice(2500); err != nil {
		t.Fatalf("set: %v", err)
	}
	got, err = s.GetFlatSearchPrice()
	if err != nil {
		t.Fatalf("get after set: %v", err)
	}
	if got != 2500 {
		t.Fatalf("price = %d, want 2500", got)
	}

	// Upsert: a second set overwrites the prior value.
	if err := s.SetFlatSearchPrice(0); err != nil {
		t.Fatalf("set zero: %v", err)
	}
	got, err = s.GetFlatSearchPrice()
	if err != nil {
		t.Fatalf("get after upsert: %v", err)
	}
	if got != 0 {
		t.Fatalf("price after upsert = %d, want 0", got)
	}
}
