package order

import (
	"errors"
	"net/http"

	"stallmart/internal/httpx"
)

// Wire format of API v1. These shapes are what existing clients depend on.

type v1Item struct {
	SKU       string  `json:"sku"`
	Quantity  int     `json:"quantity"`
	UnitPrice float64 `json:"unit_price"` // yuan
}

type v1Order struct {
	OrderNo string   `json:"order_no"`
	Buyer   string   `json:"buyer"`
	Items   []v1Item `json:"items"`
	Amount  float64  `json:"amount"` // yuan
	State   string   `json:"state"`
	HoldID  string   `json:"hold_id"`
	Created string   `json:"created"`
	Updated string   `json:"updated"`
}

type v1Event struct {
	Event string `json:"event"`
	Time  string `json:"time"`
}

// v1TimeLayout is the legacy timestamp format (always UTC, no zone suffix).
const v1TimeLayout = "2006-01-02 15:04:05"

func toV1(o Order) v1Order {
	items := make([]v1Item, 0, len(o.Lines))
	for _, l := range o.Lines {
		items = append(items, v1Item{SKU: l.SKU, Quantity: l.Qty, UnitPrice: float64(l.UnitPriceCents) / 100})
	}
	return v1Order{
		OrderNo: o.ID,
		Buyer:   o.CustomerID,
		Items:   items,
		Amount:  float64(o.TotalCents) / 100,
		State:   o.State,
		HoldID:  o.HoldID,
		Created: o.CreatedAt.UTC().Format(v1TimeLayout),
		Updated: o.UpdatedAt.UTC().Format(v1TimeLayout),
	}
}

// Handler returns the order service's HTTP routes.
func Handler(s *Service) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "order"})
	})
	mux.HandleFunc("POST /api/v1/orders", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Buyer string `json:"buyer"`
			Items []struct {
				SKU      string `json:"sku"`
				Quantity int    `json:"quantity"`
			} `json:"items"`
		}
		if err := httpx.DecodeJSON(r, &req, false); err != nil {
			writeV1Err(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body: "+err.Error())
			return
		}
		lines := make([]Line, 0, len(req.Items))
		for _, it := range req.Items {
			lines = append(lines, Line{SKU: it.SKU, Qty: it.Quantity})
		}
		o, err := s.Create(r.Context(), req.Buyer, lines)
		if err != nil {
			v1Err(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, toV1(o))
	})
	mux.HandleFunc("GET /api/v1/orders", func(w http.ResponseWriter, r *http.Request) {
		orders := s.List(r.URL.Query().Get("buyer"))
		out := make([]v1Order, 0, len(orders))
		for _, o := range orders {
			out = append(out, toV1(o))
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"orders": out})
	})
	mux.HandleFunc("GET /api/v1/orders/{no}", func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Get(r.PathValue("no"))
		if err != nil {
			v1Err(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, toV1(o))
	})
	mux.HandleFunc("GET /api/v1/orders/{no}/history", func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Get(r.PathValue("no"))
		if err != nil {
			v1Err(w, err)
			return
		}
		h := make([]v1Event, 0, len(o.Events))
		for _, e := range o.Events {
			h = append(h, v1Event{Event: e.Type, Time: e.At.UTC().Format(v1TimeLayout)})
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"order_no": o.ID, "history": h})
	})
	mux.HandleFunc("POST /api/v1/orders/{no}/pay", func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Pay(r.Context(), r.PathValue("no"))
		if err != nil {
			v1Err(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, toV1(o))
	})
	mux.HandleFunc("POST /api/v1/orders/{no}/ship", func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Ship(r.PathValue("no"))
		if err != nil {
			v1Err(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, toV1(o))
	})
	return mux
}

// writeV1Err writes the legacy error body {"error_code": "...", "error": "..."}.
func writeV1Err(w http.ResponseWriter, status int, code, msg string) {
	httpx.WriteJSON(w, status, struct {
		Code string `json:"error_code"`
		Msg  string `json:"error"`
	}{code, msg})
}

func v1Err(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		writeV1Err(w, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, ErrValidation):
		writeV1Err(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
	case errors.Is(err, ErrUnknownSKU):
		writeV1Err(w, http.StatusBadRequest, "UNKNOWN_ITEM", err.Error())
	case errors.Is(err, ErrInsufficient):
		writeV1Err(w, http.StatusConflict, "OUT_OF_STOCK", err.Error())
	case errors.Is(err, ErrInvalidState):
		writeV1Err(w, http.StatusConflict, "BAD_STATE", err.Error())
	case errors.Is(err, ErrInventoryUnavailable):
		writeV1Err(w, http.StatusBadGateway, "INVENTORY_DOWN", err.Error())
	default:
		writeV1Err(w, http.StatusInternalServerError, "INTERNAL", err.Error())
	}
}
