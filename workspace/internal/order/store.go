package order

import (
	"fmt"
	"sort"
	"sync"
)

// Store is the in-memory order repository.
type Store struct {
	mu     sync.Mutex
	orders map[string]Order
	seq    int
}

// NewStore returns an empty store.
func NewStore() *Store { return &Store{orders: make(map[string]Order)} }

// NextID allocates an order id: SM-000001, SM-000002, ...
func (s *Store) NextID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	return fmt.Sprintf("SM-%06d", s.seq)
}

// Put inserts or replaces an order.
func (s *Store) Put(o Order) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orders[o.ID] = o.clone()
}

// Get returns a copy of one order.
func (s *Store) Get(id string) (Order, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[id]
	if !ok {
		return Order{}, false
	}
	return o.clone(), true
}

// List returns orders, optionally filtered by customer, sorted by id.
func (s *Store) List(customerID string) []Order {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Order{}
	for _, o := range s.orders {
		if customerID == "" || o.CustomerID == customerID {
			out = append(out, o.clone())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
