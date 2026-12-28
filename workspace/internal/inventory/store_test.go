package inventory

import (
	"errors"
	"testing"
)

func seed() []Item {
	return []Item{{SKU: "A", Name: "a", OnHand: 5}, {SKU: "B", Name: "b", OnHand: 2}}
}

func TestReserveAllOrNothing(t *testing.T) {
	s := NewStore(seed())
	_, _, err := s.Reserve("o1", []Line{{"A", 1}, {"B", 3}})
	if !errors.Is(err, ErrInsufficient) {
		t.Fatalf("want ErrInsufficient, got %v", err)
	}
	a, _ := s.Item("A")
	if a.Reserved != 0 {
		t.Fatalf("partial reservation leaked: %+v", a)
	}
}

func TestReserveIdempotentPerOrder(t *testing.T) {
	s := NewStore(seed())
	r1, created, err := s.Reserve("o1", []Line{{"A", 2}, {"A", 1}})
	if err != nil || !created {
		t.Fatalf("reserve: %v created=%v", err, created)
	}
	if len(r1.Lines) != 1 || r1.Lines[0].Qty != 3 {
		t.Fatalf("duplicate skus not merged: %+v", r1.Lines)
	}
	r2, created, err := s.Reserve("o1", []Line{{"A", 2}})
	if err != nil || created || r2.ID != r1.ID {
		t.Fatalf("second reserve should return the first: %+v %v %v", r2, created, err)
	}
	a, _ := s.Item("A")
	if a.Reserved != 3 || a.Available() != 2 {
		t.Fatalf("unexpected item: %+v", a)
	}
}

func TestCommitDeductsOnce(t *testing.T) {
	s := NewStore(seed())
	r, _, _ := s.Reserve("o1", []Line{{"B", 2}})
	for i := 0; i < 2; i++ {
		if _, err := s.Commit(r.ID); err != nil {
			t.Fatalf("commit %d: %v", i, err)
		}
	}
	b, _ := s.Item("B")
	if b.OnHand != 0 || b.Reserved != 0 {
		t.Fatalf("unexpected item after commit: %+v", b)
	}
	if _, err := s.Commit("nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestValidation(t *testing.T) {
	s := NewStore(seed())
	cases := [][]Line{nil, {{"A", 0}}, {{"", 1}}}
	for _, lines := range cases {
		if _, _, err := s.Reserve("o", lines); !errors.Is(err, ErrValidation) {
			t.Fatalf("lines %+v: want ErrValidation, got %v", lines, err)
		}
	}
	if _, _, err := s.Reserve("o", []Line{{"ZZZ", 1}}); !errors.Is(err, ErrUnknownSKU) {
		t.Fatalf("want ErrUnknownSKU, got %v", err)
	}
}
