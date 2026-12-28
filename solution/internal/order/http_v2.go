package order

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"stallmart/internal/httpx"
)

// Wire format of API v2.

type money struct {
	Amount   int64  `json:"amount"` // minor units (fen)
	Currency string `json:"currency"`
}

type v2Line struct {
	SKU       string `json:"sku"`
	Quantity  int    `json:"quantity"`
	UnitPrice money  `json:"unit_price"`
	LineTotal money  `json:"line_total"`
}

type v2Order struct {
	ID            string   `json:"id"`
	CustomerID    string   `json:"customer_id"`
	Status        string   `json:"status"`
	Lines         []v2Line `json:"lines"`
	Total         money    `json:"total"`
	ReservationID string   `json:"reservation_id"`
	CreatedAt     string   `json:"created_at"`
	UpdatedAt     string   `json:"updated_at"`
}

type v2Event struct {
	Type string `json:"type"`
	At   string `json:"at"`
}

var v2Status = map[string]string{
	StateNew:     "pending_payment",
	StatePaid:    "paid",
	StateShipped: "shipped",
}

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func toV2(o Order) v2Order {
	lines := make([]v2Line, 0, len(o.Lines))
	for _, l := range o.Lines {
		lines = append(lines, v2Line{
			SKU:       l.SKU,
			Quantity:  l.Qty,
			UnitPrice: money{l.UnitPriceCents, Currency},
			LineTotal: money{l.UnitPriceCents * int64(l.Qty), Currency},
		})
	}
	return v2Order{
		ID:            o.ID,
		CustomerID:    o.CustomerID,
		Status:        v2Status[o.State],
		Lines:         lines,
		Total:         money{o.TotalCents, Currency},
		ReservationID: o.HoldID,
		CreatedAt:     ts(o.CreatedAt),
		UpdatedAt:     ts(o.UpdatedAt),
	}
}

const cursorPrefix = "after:"

func encodeCursor(lastID string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(cursorPrefix + lastID))
}

func decodeCursor(c string) (string, bool) {
	b, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil || !strings.HasPrefix(string(b), cursorPrefix) {
		return "", false
	}
	return strings.TrimPrefix(string(b), cursorPrefix), true
}

func registerV2(mux *http.ServeMux, s *Service) {
	mux.HandleFunc("POST /api/v2/orders", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			CustomerID string `json:"customer_id"`
			Lines      []struct {
				SKU      string `json:"sku"`
				Quantity int    `json:"quantity"`
			} `json:"lines"`
		}
		if err := httpx.DecodeJSON(r, &req, false); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body: "+err.Error())
			return
		}
		lines := make([]Line, 0, len(req.Lines))
		for _, l := range req.Lines {
			lines = append(lines, Line{SKU: l.SKU, Qty: l.Quantity})
		}
		o, err := s.CreateV2(r.Context(), req.CustomerID, lines)
		if err != nil {
			v2Err(w, err)
			return
		}
		w.Header().Set("Location", "/api/v2/orders/"+o.ID)
		httpx.WriteJSON(w, http.StatusCreated, toV2(o))
	})
	mux.HandleFunc("GET /api/v2/orders", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		limit := 20
		if v := q.Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 100 {
				httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "limit must be an integer between 1 and 100")
				return
			}
			limit = n
		}
		after := ""
		if c := q.Get("cursor"); c != "" {
			id, ok := decodeCursor(c)
			if !ok {
				httpx.WriteError(w, http.StatusBadRequest, "INVALID_CURSOR", "cursor is not valid")
				return
			}
			after = id
		}
		all := s.List(q.Get("customer_id"))
		page := make([]v2Order, 0, limit)
		var next any
		for _, o := range all {
			if o.ID <= after {
				continue
			}
			if len(page) == limit {
				next = encodeCursor(page[len(page)-1].ID)
				break
			}
			page = append(page, toV2(o))
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"orders": page, "next_cursor": next})
	})
	mux.HandleFunc("GET /api/v2/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Get(r.PathValue("id"))
		if err != nil {
			v2Err(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, toV2(o))
	})
	mux.HandleFunc("GET /api/v2/orders/{id}/events", func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Get(r.PathValue("id"))
		if err != nil {
			v2Err(w, err)
			return
		}
		evs := make([]v2Event, 0, len(o.Events))
		for _, e := range o.Events {
			evs = append(evs, v2Event{Type: e.Type, At: ts(e.At)})
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"order_id": o.ID, "events": evs})
	})
	mux.HandleFunc("POST /api/v2/orders/{id}/pay", func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Pay(r.Context(), r.PathValue("id"))
		if err != nil {
			v2Err(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, toV2(o))
	})
	mux.HandleFunc("POST /api/v2/orders/{id}/ship", func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Ship(r.PathValue("id"))
		if err != nil {
			v2Err(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, toV2(o))
	})
}

func v2Err(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, ErrValidation):
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, ErrUnknownSKU):
		httpx.WriteError(w, http.StatusBadRequest, "UNKNOWN_SKU", err.Error())
	case errors.Is(err, ErrInsufficient):
		httpx.WriteError(w, http.StatusConflict, "INSUFFICIENT_STOCK", err.Error())
	case errors.Is(err, ErrInvalidState):
		httpx.WriteError(w, http.StatusConflict, "INVALID_STATE", err.Error())
	case errors.Is(err, ErrInventoryUnavailable):
		httpx.WriteError(w, http.StatusBadGateway, "INVENTORY_UNAVAILABLE", err.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
	}
}
