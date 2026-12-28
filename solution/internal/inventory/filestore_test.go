package inventory

import "testing"

func TestFileStoreRestart(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenFileStore(dir, seed())
	if err != nil {
		t.Fatal(err)
	}
	r1, _, err := s.Reserve("o1", []Line{{"A", 2}})
	if err != nil {
		t.Fatal(err)
	}
	r2, _, _ := s.Reserve("o2", []Line{{"B", 1}})
	if _, err := s.Commit(r2.ID); err != nil {
		t.Fatal(err)
	}
	// reopen: the seed is ignored once state exists
	s2, err := OpenFileStore(dir, []Item{{SKU: "A", OnHand: 999}})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := s2.Item("A")
	b, _ := s2.Item("B")
	if a.OnHand != 5 || a.Reserved != 2 || b.OnHand != 1 || b.Reserved != 0 {
		t.Fatalf("state after reopen: %+v %+v", a, b)
	}
	again, created, _ := s2.Reserve("o1", []Line{{"A", 1}})
	if created || again.ID != r1.ID {
		t.Fatalf("reserve must stay idempotent across restarts: %+v", again)
	}
	r3, _, _ := s2.Reserve("o3", []Line{{"A", 1}})
	if r3.ID == r1.ID || r3.ID == r2.ID {
		t.Fatalf("reservation id reused: %s", r3.ID)
	}
}
