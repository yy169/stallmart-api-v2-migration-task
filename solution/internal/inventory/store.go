// Package inventory implements the stock-keeping service of stallmart: items,
// reservations (holds) and their lifecycle, used by the order service.
package inventory

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"
)

// Reservation statuses.
const (
	StatusActive    = "active"    // stock is held (reserved), not yet deducted
	StatusCommitted = "committed" // stock has been deducted from on_hand
)

var (
	ErrNotFound     = errors.New("not found")
	ErrUnknownSKU   = errors.New("unknown sku")
	ErrInsufficient = errors.New("insufficient stock")
	ErrInvalidState = errors.New("invalid state")
	ErrValidation   = errors.New("validation error")
)

// Item is one stock-keeping unit.
type Item struct {
	SKU      string `json:"sku"`
	Name     string `json:"name"`
	OnHand   int    `json:"on_hand"`
	Reserved int    `json:"reserved"`
}

// Available is what can still be reserved.
func (i Item) Available() int { return i.OnHand - i.Reserved }

// Line is a quantity of one SKU.
type Line struct {
	SKU string `json:"sku"`
	Qty int    `json:"qty"`
}

// Reservation holds stock for one order.
type Reservation struct {
	ID        string    `json:"reservation_id"`
	OrderID   string    `json:"order_id"`
	Lines     []Line    `json:"lines"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Store is an in-memory, concurrency-safe inventory.
type Store struct {
	mu      sync.Mutex
	items   map[string]*Item
	res     map[string]*Reservation
	byOrder map[string]string
	seq     int
	now     func() time.Time
	// save, when set (STORE=file), persists the whole state; it runs under mu
	// after every change and before the change is reported as done.
	save func() error
}

// NewStore builds a store from seed items.
func NewStore(seed []Item) *Store {
	s := &Store{
		items:   make(map[string]*Item),
		res:     make(map[string]*Reservation),
		byOrder: make(map[string]string),
		now:     time.Now,
	}
	for _, it := range seed {
		it := it
		it.Reserved = 0
		s.items[it.SKU] = &it
	}
	return s
}

// LoadSeed reads items from a JSON file.
func LoadSeed(path string) ([]Item, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var items []Item
	if err := json.Unmarshal(b, &items); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return items, nil
}

// Item returns a copy of one item.
func (s *Store) Item(sku string) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.items[sku]
	if !ok {
		return Item{}, ErrNotFound
	}
	return *it, nil
}

// Items returns all items sorted by SKU.
func (s *Store) Items() []Item {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Item, 0, len(s.items))
	for _, it := range s.items {
		out = append(out, *it)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SKU < out[j].SKU })
	return out
}

// Reservation returns a copy of one reservation.
func (s *Store) Reservation(id string) (Reservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.res[id]
	if !ok {
		return Reservation{}, ErrNotFound
	}
	return copyRes(r), nil
}

func copyRes(r *Reservation) Reservation {
	c := *r
	c.Lines = append([]Line(nil), r.Lines...)
	return c
}

// mergeLines validates lines and merges duplicate SKUs, keeping first-seen order.
func mergeLines(lines []Line) ([]Line, error) {
	if len(lines) == 0 {
		return nil, fmt.Errorf("%w: lines must not be empty", ErrValidation)
	}
	idx := map[string]int{}
	var out []Line
	for _, l := range lines {
		if l.SKU == "" || l.Qty <= 0 {
			return nil, fmt.Errorf("%w: each line needs a sku and qty > 0", ErrValidation)
		}
		if i, ok := idx[l.SKU]; ok {
			out[i].Qty += l.Qty
			continue
		}
		idx[l.SKU] = len(out)
		out = append(out, l)
	}
	return out, nil
}

// Reserve holds stock for an order, all-or-nothing. Calling it again with the
// same orderID returns the existing reservation (idempotent) and created=false.
func (s *Store) Reserve(orderID string, lines []Line) (Reservation, bool, error) {
	if orderID == "" {
		return Reservation{}, false, fmt.Errorf("%w: order_id is required", ErrValidation)
	}
	merged, err := mergeLines(lines)
	if err != nil {
		return Reservation{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if id, ok := s.byOrder[orderID]; ok {
		return copyRes(s.res[id]), false, nil
	}
	for _, l := range merged {
		it, ok := s.items[l.SKU]
		if !ok {
			return Reservation{}, false, fmt.Errorf("%w: %s", ErrUnknownSKU, l.SKU)
		}
		if it.Available() < l.Qty {
			return Reservation{}, false, fmt.Errorf("%w: %s has %d available, %d requested", ErrInsufficient, l.SKU, it.Available(), l.Qty)
		}
	}
	for _, l := range merged {
		s.items[l.SKU].Reserved += l.Qty
	}
	s.seq++
	now := s.now().UTC()
	r := &Reservation{
		ID:        fmt.Sprintf("hold-%06d", s.seq),
		OrderID:   orderID,
		Lines:     merged,
		Status:    StatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.res[r.ID] = r
	s.byOrder[orderID] = r.ID
	if err := s.saveLocked(); err != nil {
		for _, l := range merged {
			s.items[l.SKU].Reserved -= l.Qty
		}
		delete(s.res, r.ID)
		delete(s.byOrder, orderID)
		s.seq--
		return Reservation{}, false, err
	}
	return copyRes(r), true, nil
}

// Commit turns held stock into a deduction from on_hand (called when an order
// is paid). Committing an already committed reservation is a no-op.
func (s *Store) Commit(id string) (Reservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.res[id]
	if !ok {
		return Reservation{}, ErrNotFound
	}
	switch r.Status {
	case StatusCommitted:
		return copyRes(r), nil
	case StatusActive:
		for _, l := range r.Lines {
			it := s.items[l.SKU]
			it.Reserved -= l.Qty
			it.OnHand -= l.Qty
		}
		prevAt := r.UpdatedAt
		r.Status = StatusCommitted
		r.UpdatedAt = s.now().UTC()
		if err := s.saveLocked(); err != nil {
			for _, l := range r.Lines {
				it := s.items[l.SKU]
				it.Reserved += l.Qty
				it.OnHand += l.Qty
			}
			r.Status, r.UpdatedAt = StatusActive, prevAt
			return Reservation{}, err
		}
		return copyRes(r), nil
	default:
		return Reservation{}, fmt.Errorf("%w: reservation is %s", ErrInvalidState, r.Status)
	}
}

func (s *Store) saveLocked() error {
	if s.save == nil {
		return nil
	}
	return s.save()
}
