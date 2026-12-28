package order

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotFound     = errors.New("order not found")
	ErrValidation   = errors.New("validation error")
	ErrUnknownSKU   = errors.New("unknown sku")
	ErrInsufficient = errors.New("insufficient stock")
	ErrInvalidState = errors.New("invalid state")
)

// Inventory is what the service needs from inventory-svc.
type Inventory interface {
	Reserve(ctx context.Context, orderID string, lines []Line) (ReservationInfo, error)
	Commit(ctx context.Context, reservationID string) (ReservationInfo, error)
}

// Service holds the order use cases.
type Service struct {
	store   Repository
	inv     Inventory
	catalog map[string]int64
	now     func() time.Time

	locksMu sync.Mutex
	locks   map[string]*sync.Mutex
}

// NewService wires a service.
func NewService(store Repository, inv Inventory, catalog map[string]int64) *Service {
	return &Service{store: store, inv: inv, catalog: catalog, now: time.Now, locks: map[string]*sync.Mutex{}}
}

// lock serialises state changes of one order (calls to inventory included).
func (s *Service) lock(id string) func() {
	s.locksMu.Lock()
	m, ok := s.locks[id]
	if !ok {
		m = &sync.Mutex{}
		s.locks[id] = m
	}
	s.locksMu.Unlock()
	m.Lock()
	return m.Unlock
}

// Get returns one order.
func (s *Service) Get(id string) (Order, error) {
	o, ok := s.store.Get(id)
	if !ok {
		return Order{}, ErrNotFound
	}
	return o, nil
}

// List returns orders sorted by id, optionally for one customer.
func (s *Service) List(customerID string) []Order { return s.store.List(customerID) }

// Create prices the lines, holds stock and stores a NEW order (API v1 rules:
// lines are checked one by one, in request order).
func (s *Service) Create(ctx context.Context, customerID string, lines []Line) (Order, error) {
	return s.create(ctx, customerID, lines, false)
}

// CreateV2 is Create with the API v2 validation order: every line is checked
// for shape (sku, quantity) before any sku is looked up in the catalog.
func (s *Service) CreateV2(ctx context.Context, customerID string, lines []Line) (Order, error) {
	return s.create(ctx, customerID, lines, true)
}

func (s *Service) create(ctx context.Context, customerID string, lines []Line, shapeFirst bool) (Order, error) {
	customerID = strings.TrimSpace(customerID)
	if customerID == "" {
		return Order{}, fmt.Errorf("%w: customer is required", ErrValidation)
	}
	if len(lines) == 0 {
		return Order{}, fmt.Errorf("%w: at least one line is required", ErrValidation)
	}
	badShape := func(l Line) bool { return l.SKU == "" || l.Qty <= 0 }
	if shapeFirst {
		for _, l := range lines {
			if badShape(l) {
				return Order{}, fmt.Errorf("%w: each line needs a sku and a quantity > 0", ErrValidation)
			}
		}
	}
	var (
		priced []OrderLine
		total  int64
	)
	for _, l := range lines {
		if badShape(l) {
			return Order{}, fmt.Errorf("%w: each line needs a sku and a quantity > 0", ErrValidation)
		}
		p, ok := s.catalog[l.SKU]
		if !ok {
			return Order{}, fmt.Errorf("%w: %s", ErrUnknownSKU, l.SKU)
		}
		priced = append(priced, OrderLine{SKU: l.SKU, Qty: l.Qty, UnitPriceCents: p})
		total += p * int64(l.Qty)
	}
	id := s.store.NextID()
	res, err := s.inv.Reserve(ctx, id, lines)
	if err != nil {
		return Order{}, mapInventoryErr(err)
	}
	now := s.now().UTC()
	o := Order{
		ID:         id,
		CustomerID: customerID,
		Lines:      priced,
		TotalCents: total,
		State:      StateNew,
		HoldID:     res.ID,
		CreatedAt:  now,
		UpdatedAt:  now,
		Events:     []Event{{Type: "created", At: now}},
	}
	if err := s.store.Put(o); err != nil {
		return Order{}, fmt.Errorf("save order: %w", err)
	}
	return o, nil
}

// Pay commits the stock hold and marks the order PAID.
func (s *Service) Pay(ctx context.Context, id string) (Order, error) {
	defer s.lock(id)()
	o, ok := s.store.Get(id)
	if !ok {
		return Order{}, ErrNotFound
	}
	if o.State != StateNew {
		return Order{}, fmt.Errorf("%w: order is %s", ErrInvalidState, o.State)
	}
	if _, err := s.inv.Commit(ctx, o.HoldID); err != nil {
		return Order{}, mapInventoryErr(err)
	}
	now := s.now().UTC()
	o.State = StatePaid
	o.UpdatedAt = now
	o.Events = append(o.Events, Event{Type: "paid", At: now})
	if err := s.store.Put(o); err != nil {
		return Order{}, fmt.Errorf("save order: %w", err)
	}
	return o, nil
}

// Ship marks a PAID order as SHIPPED.
func (s *Service) Ship(id string) (Order, error) {
	defer s.lock(id)()
	o, ok := s.store.Get(id)
	if !ok {
		return Order{}, ErrNotFound
	}
	if o.State != StatePaid {
		return Order{}, fmt.Errorf("%w: order is %s", ErrInvalidState, o.State)
	}
	now := s.now().UTC()
	o.State = StateShipped
	o.UpdatedAt = now
	o.Events = append(o.Events, Event{Type: "shipped", At: now})
	if err := s.store.Put(o); err != nil {
		return Order{}, fmt.Errorf("save order: %w", err)
	}
	return o, nil
}

func mapInventoryErr(err error) error {
	var ie *InventoryError
	if errors.As(err, &ie) {
		switch {
		case ie.Code == "INSUFFICIENT_STOCK":
			return fmt.Errorf("%w: %s", ErrInsufficient, ie.Message)
		case ie.Code == "UNKNOWN_SKU":
			return fmt.Errorf("%w: %s", ErrUnknownSKU, ie.Message)
		case ie.Status == http.StatusConflict:
			return fmt.Errorf("%w: inventory: %s", ErrInvalidState, ie.Message)
		}
		// Any other 4xx means the two services disagree: treat as unavailable.
		return fmt.Errorf("%w: %v", ErrInventoryUnavailable, err)
	}
	return err
}
