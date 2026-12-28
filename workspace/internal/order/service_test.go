package order

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"stallmart/internal/inventory"
)

func newTestService(t *testing.T) (*Service, *inventory.Store) {
	t.Helper()
	inv := inventory.NewStore([]inventory.Item{{SKU: "A", Name: "a", OnHand: 10}, {SKU: "B", Name: "b", OnHand: 1}})
	srv := httptest.NewServer(inventory.Handler(inv))
	t.Cleanup(srv.Close)
	svc := NewService(NewStore(), NewInventoryClient(srv.URL), map[string]int64{"A": 1290, "B": 435})
	return svc, inv
}

func TestCreatePayShip(t *testing.T) {
	svc, inv := newTestService(t)
	ctx := context.Background()
	o, err := svc.Create(ctx, "c1", []Line{{"A", 2}, {"B", 1}})
	if err != nil {
		t.Fatal(err)
	}
	if o.State != StateNew || o.TotalCents != 3015 || o.HoldID == "" || o.ID != "SM-000001" {
		t.Fatalf("unexpected order: %+v", o)
	}
	if a, _ := inv.Item("A"); a.Reserved != 2 {
		t.Fatalf("stock not held: %+v", a)
	}
	if o, err = svc.Pay(ctx, o.ID); err != nil || o.State != StatePaid {
		t.Fatalf("pay: %+v %v", o, err)
	}
	if a, _ := inv.Item("A"); a.OnHand != 8 || a.Reserved != 0 {
		t.Fatalf("stock not committed: %+v", a)
	}
	if _, err = svc.Pay(ctx, o.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("second pay: want ErrInvalidState, got %v", err)
	}
	if o, err = svc.Ship(o.ID); err != nil || o.State != StateShipped {
		t.Fatalf("ship: %+v %v", o, err)
	}
	if len(o.Events) != 3 || o.Events[2].Type != "shipped" {
		t.Fatalf("events: %+v", o.Events)
	}
}

func TestCreateErrors(t *testing.T) {
	svc, inv := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Create(ctx, "c1", []Line{{"B", 2}}); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("want ErrInsufficient, got %v", err)
	}
	if _, err := svc.Create(ctx, "c1", []Line{{"X", 1}}); !errors.Is(err, ErrUnknownSKU) {
		t.Fatalf("want ErrUnknownSKU, got %v", err)
	}
	if _, err := svc.Create(ctx, " ", []Line{{"A", 1}}); !errors.Is(err, ErrValidation) {
		t.Fatalf("want ErrValidation, got %v", err)
	}
	if b, _ := inv.Item("B"); b.Reserved != 0 {
		t.Fatalf("failed create leaked a hold: %+v", b)
	}
	if len(svc.List("")) != 0 {
		t.Fatal("failed creates must not store orders")
	}
}

func TestParsePrice(t *testing.T) {
	for in, want := range map[string]int64{"19.99": 1999, "68": 6800, "4.3": 430, "0.05": 5, "459.00": 45900} {
		if got, err := ParsePrice(in); err != nil || got != want {
			t.Fatalf("ParsePrice(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "-1", "1.234", "a.10", "1.x"} {
		if _, err := ParsePrice(in); err == nil {
			t.Fatalf("ParsePrice(%q) should fail", in)
		}
	}
}
