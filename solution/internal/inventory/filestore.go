package inventory

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"stallmart/internal/fsx"
)

type fileState struct {
	Version      int           `json:"version"`
	Seq          int           `json:"seq"`
	Items        []Item        `json:"items"`
	Reservations []Reservation `json:"reservations"`
}

// OpenFileStore returns a Store persisted in dir/inventory-state.json. When the
// file does not exist yet the store starts from seed; afterwards the file wins
// and the seed is ignored. A state file that cannot be parsed is an error.
func OpenFileStore(dir string, seed []Item) (*Store, error) {
	if err := fsx.PrepareDir(dir); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "inventory-state.json")
	s := NewStore(seed)
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		var st fileState
		if err := json.Unmarshal(b, &st); err != nil {
			return nil, fmt.Errorf("corrupt inventory state %s: %w", path, err)
		}
		s = NewStore(nil)
		for _, it := range st.Items {
			it := it
			s.items[it.SKU] = &it
		}
		s.seq = st.Seq
		for _, r := range st.Reservations {
			r := r
			s.res[r.ID] = &r
			s.byOrder[r.OrderID] = r.ID
			if n, err := strconv.Atoi(strings.TrimPrefix(r.ID, "hold-")); err == nil && n > s.seq {
				s.seq = n
			}
		}
	}
	s.save = func() error {
		st := fileState{Version: 1, Seq: s.seq, Items: []Item{}, Reservations: []Reservation{}}
		for _, it := range s.items {
			st.Items = append(st.Items, *it)
		}
		for _, r := range s.res {
			st.Reservations = append(st.Reservations, copyRes(r))
		}
		sort.Slice(st.Items, func(i, j int) bool { return st.Items[i].SKU < st.Items[j].SKU })
		sort.Slice(st.Reservations, func(i, j int) bool { return st.Reservations[i].ID < st.Reservations[j].ID })
		b, err := json.MarshalIndent(st, "", " ")
		if err != nil {
			return err
		}
		return fsx.WriteFileAtomic(path, b)
	}
	if err := s.save(); err != nil { // write the initial state right away
		return nil, err
	}
	return s, nil
}
