package order

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Repository is where orders live. Implementations: MemoryStore and FileStore.
type Repository interface {
	// NextID allocates a new, never used order id (SM-000001, SM-000002, ...).
	NextID() string
	// Put inserts or replaces an order; when it returns nil the order is durable
	// as far as the implementation promises.
	Put(o Order) error
	// Get returns a copy of one order.
	Get(id string) (Order, bool)
	// List returns copies of all orders (optionally for one customer) sorted by id.
	List(customerID string) []Order
}

func formatID(n int) string { return fmt.Sprintf("SM-%06d", n) }

// idNumber parses SM-000042 -> 42 (0 when the id has another shape).
func idNumber(id string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(id, "SM-"))
	if err != nil || !strings.HasPrefix(id, "SM-") {
		return 0
	}
	return n
}

// memIndex is the in-memory part shared by both repositories.
type memIndex struct {
	mu     sync.Mutex
	orders map[string]Order
	seq    int
}

func newMemIndex() memIndex { return memIndex{orders: make(map[string]Order)} }

func (s *memIndex) NextID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	return formatID(s.seq)
}

func (s *memIndex) Get(id string) (Order, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[id]
	if !ok {
		return Order{}, false
	}
	return o.clone(), true
}

func (s *memIndex) List(customerID string) []Order {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listLocked(customerID)
}

func (s *memIndex) listLocked(customerID string) []Order {
	out := []Order{}
	for _, o := range s.orders {
		if customerID == "" || o.CustomerID == customerID {
			out = append(out, o.clone())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// MemoryStore keeps orders in memory only (STORE=memory, the default).
type MemoryStore struct{ memIndex }

// NewMemoryStore returns an empty in-memory repository.
func NewMemoryStore() *MemoryStore { return &MemoryStore{newMemIndex()} }

// NewStore is kept for existing callers; it returns a MemoryStore.
func NewStore() *MemoryStore { return NewMemoryStore() }

// Put inserts or replaces an order.
func (s *MemoryStore) Put(o Order) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orders[o.ID] = o.clone()
	return nil
}
