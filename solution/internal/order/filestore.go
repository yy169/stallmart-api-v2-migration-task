package order

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"stallmart/internal/fsx"
)

// FileStore keeps every order in DATA_DIR/orders.json. Each Put rewrites the
// file atomically (temp file + rename) before returning, so a 2xx answer means
// the change survives a crash of the process.
type FileStore struct {
	memIndex
	path string
}

type fileLine struct {
	SKU            string `json:"sku"`
	Qty            int    `json:"qty"`
	UnitPriceCents int64  `json:"unit_price_cents"`
}

type fileEvent struct {
	Type string    `json:"type"`
	At   time.Time `json:"at"`
}

type fileOrder struct {
	ID         string      `json:"id"`
	CustomerID string      `json:"customer_id"`
	Lines      []fileLine  `json:"lines"`
	TotalCents int64       `json:"total_cents"`
	State      string      `json:"state"`
	HoldID     string      `json:"hold_id"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`
	Events     []fileEvent `json:"events"`
}

type fileState struct {
	Version int         `json:"version"`
	Seq     int         `json:"seq"`
	Orders  []fileOrder `json:"orders"`
}

// OpenFileStore loads (or creates) the order file in dir. A state file that
// cannot be parsed is an error: starting empty would silently lose data.
func OpenFileStore(dir string) (*FileStore, error) {
	if err := fsx.PrepareDir(dir); err != nil {
		return nil, err
	}
	s := &FileStore{memIndex: newMemIndex(), path: filepath.Join(dir, "orders.json")}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var st fileState
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, fmt.Errorf("corrupt order state %s: %w", s.path, err)
	}
	s.seq = st.Seq
	for _, fo := range st.Orders {
		o := Order{ID: fo.ID, CustomerID: fo.CustomerID, TotalCents: fo.TotalCents, State: fo.State,
			HoldID: fo.HoldID, CreatedAt: fo.CreatedAt, UpdatedAt: fo.UpdatedAt}
		for _, l := range fo.Lines {
			o.Lines = append(o.Lines, OrderLine{SKU: l.SKU, Qty: l.Qty, UnitPriceCents: l.UnitPriceCents})
		}
		for _, e := range fo.Events {
			o.Events = append(o.Events, Event{Type: e.Type, At: e.At})
		}
		s.orders[o.ID] = o
		if n := idNumber(o.ID); n > s.seq {
			s.seq = n
		}
	}
	return s, nil
}

// Put stores the order and rewrites the file; on a write error the in-memory
// state is rolled back.
func (s *FileStore) Put(o Order) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev, had := s.orders[o.ID]
	s.orders[o.ID] = o.clone()
	if err := s.flushLocked(); err != nil {
		if had {
			s.orders[o.ID] = prev
		} else {
			delete(s.orders, o.ID)
		}
		return err
	}
	return nil
}

func (s *FileStore) flushLocked() error {
	st := fileState{Version: 1, Seq: s.seq, Orders: []fileOrder{}}
	for _, o := range s.listLocked("") {
		fo := fileOrder{ID: o.ID, CustomerID: o.CustomerID, TotalCents: o.TotalCents, State: o.State,
			HoldID: o.HoldID, CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt}
		for _, l := range o.Lines {
			fo.Lines = append(fo.Lines, fileLine{l.SKU, l.Qty, l.UnitPriceCents})
		}
		for _, e := range o.Events {
			fo.Events = append(fo.Events, fileEvent{e.Type, e.At})
		}
		st.Orders = append(st.Orders, fo)
	}
	b, err := json.MarshalIndent(st, "", " ")
	if err != nil {
		return err
	}
	return fsx.WriteFileAtomic(s.path, b)
}
