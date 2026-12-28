package inventory

import (
	"errors"
	"net/http"

	"stallmart/internal/httpx"
)

type itemView struct {
	SKU       string `json:"sku"`
	Name      string `json:"name"`
	OnHand    int    `json:"on_hand"`
	Reserved  int    `json:"reserved"`
	Available int    `json:"available"`
}

func view(it Item) itemView {
	return itemView{it.SKU, it.Name, it.OnHand, it.Reserved, it.Available()}
}

// Handler returns the inventory service's HTTP routes.
func Handler(s *Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "inventory"})
	})
	mux.HandleFunc("GET /items", func(w http.ResponseWriter, r *http.Request) {
		items := s.Items()
		out := make([]itemView, 0, len(items))
		for _, it := range items {
			out = append(out, view(it))
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
	})
	mux.HandleFunc("GET /items/{sku}", func(w http.ResponseWriter, r *http.Request) {
		it, err := s.Item(r.PathValue("sku"))
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, view(it))
	})
	mux.HandleFunc("POST /reservations", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			OrderID string `json:"order_id"`
			Lines   []Line `json:"lines"`
		}
		if err := httpx.DecodeJSON(r, &req, false); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body: "+err.Error())
			return
		}
		res, created, err := s.Reserve(req.OrderID, req.Lines)
		if err != nil {
			writeErr(w, err)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		httpx.WriteJSON(w, status, res)
	})
	mux.HandleFunc("GET /reservations/{id}", func(w http.ResponseWriter, r *http.Request) {
		res, err := s.Reservation(r.PathValue("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /reservations/{id}/commit", func(w http.ResponseWriter, r *http.Request) {
		res, err := s.Commit(r.PathValue("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, res)
	})
	return mux
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, ErrUnknownSKU):
		httpx.WriteError(w, http.StatusBadRequest, "UNKNOWN_SKU", err.Error())
	case errors.Is(err, ErrValidation):
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, ErrInsufficient):
		httpx.WriteError(w, http.StatusConflict, "INSUFFICIENT_STOCK", err.Error())
	case errors.Is(err, ErrInvalidState):
		httpx.WriteError(w, http.StatusConflict, "INVALID_STATE", err.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
	}
}
