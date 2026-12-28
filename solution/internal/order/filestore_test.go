package order

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFileStoreRoundTripAndSeq(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for i := 0; i < 3; i++ {
		o := Order{ID: s.NextID(), CustomerID: "c", Lines: []OrderLine{{"A", 2, 199}}, TotalCents: 398,
			State: StateNew, HoldID: "hold-000001", CreatedAt: now, UpdatedAt: now, Events: []Event{{"created", now}}}
		if err := s.Put(o); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(dir, "orders.json.123.tmp"), []byte("{"), 0o644)
	s2, err := OpenFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(s2.List("")); got != 3 {
		t.Fatalf("want 3 orders, got %d", got)
	}
	o, _ := s2.Get("SM-000002")
	if o.TotalCents != 398 || !o.CreatedAt.Equal(now) || len(o.Events) != 1 {
		t.Fatalf("round trip: %+v", o)
	}
	if id := s2.NextID(); id != "SM-000004" {
		t.Fatalf("next id after reopen = %s", id)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(m) != 0 {
		t.Fatalf("stale tmp files left: %v", m)
	}
}

func TestFileStoreCorruptFileIsAnError(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "orders.json"), []byte(`{"orders":[`), 0o644)
	if _, err := OpenFileStore(dir); err == nil {
		t.Fatal("want an error for a corrupt state file")
	}
}
