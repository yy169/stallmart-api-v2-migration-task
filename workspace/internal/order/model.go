package order

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Order states. These are the legacy names used since the first release.
const (
	StateNew     = "NEW"     // created, stock held, waiting for payment
	StatePaid    = "PAID"    // paid, stock deducted
	StateShipped = "SHIPPED" // handed to the carrier
)

// Currency of every price in the catalog.
const Currency = "CNY"

// OrderLine is one priced line of an order.
type OrderLine struct {
	SKU            string
	Qty            int
	UnitPriceCents int64 // minor units (fen)
}

// Event is one entry of an order's history.
type Event struct {
	Type string // created | paid | shipped
	At   time.Time
}

// Order is the order aggregate.
type Order struct {
	ID         string
	CustomerID string
	Lines      []OrderLine
	TotalCents int64
	State      string
	HoldID     string // inventory reservation id
	CreatedAt  time.Time
	UpdatedAt  time.Time
	Events     []Event
}

func (o Order) clone() Order {
	c := o
	c.Lines = append([]OrderLine(nil), o.Lines...)
	c.Events = append([]Event(nil), o.Events...)
	return c
}

// ParsePrice turns a decimal string such as "19.99" or "68" into minor units.
func ParsePrice(s string) (int64, error) {
	s = strings.TrimSpace(s)
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" || len(frac) > 2 || strings.HasPrefix(whole, "-") {
		return 0, fmt.Errorf("bad price %q", s)
	}
	for len(frac) < 2 {
		frac += "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("bad price %q", s)
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("bad price %q", s)
	}
	return w*100 + f, nil
}

// LoadCatalog reads the price list: [{"sku": "...", "price": "12.50"}, ...].
func LoadCatalog(path string) (map[string]int64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		SKU   string `json:"sku"`
		Price string `json:"price"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	m := make(map[string]int64, len(rows))
	for _, r := range rows {
		c, err := ParsePrice(r.Price)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", path, r.SKU, err)
		}
		m[r.SKU] = c
	}
	return m, nil
}
