package order

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// ErrInventoryUnavailable means the inventory service could not be reached or
// answered with a server error.
var ErrInventoryUnavailable = errors.New("inventory service unavailable")

// InventoryError is a 4xx answer from the inventory service.
type InventoryError struct {
	Status  int
	Code    string
	Message string
}

func (e *InventoryError) Error() string {
	return fmt.Sprintf("inventory %d %s: %s", e.Status, e.Code, e.Message)
}

// Line is a quantity of one SKU.
type Line struct {
	SKU string `json:"sku"`
	Qty int    `json:"qty"`
}

// ReservationInfo is the part of an inventory reservation the order service uses.
type ReservationInfo struct {
	ID     string `json:"reservation_id"`
	Status string `json:"status"`
}

// InventoryClient talks to inventory-svc over HTTP.
type InventoryClient struct {
	BaseURL string
	HTTP    *http.Client
}

// NewInventoryClient builds a client with a short timeout.
func NewInventoryClient(baseURL string) *InventoryClient {
	return &InventoryClient{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    &http.Client{Timeout: 3 * time.Second},
	}
}

func (c *InventoryClient) do(ctx context.Context, method, path string, body any) (ReservationInfo, error) {
	var rdr *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return ReservationInfo{}, err
		}
		rdr = bytes.NewReader(b)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, rdr)
	if err != nil {
		return ReservationInfo{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return ReservationInfo{}, fmt.Errorf("%w: %v", ErrInventoryUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 500 {
		return ReservationInfo{}, fmt.Errorf("%w: status %d", ErrInventoryUnavailable, resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		var eb struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&eb)
		return ReservationInfo{}, &InventoryError{Status: resp.StatusCode, Code: eb.Error.Code, Message: eb.Error.Message}
	}
	var info ReservationInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return ReservationInfo{}, fmt.Errorf("%w: bad body: %v", ErrInventoryUnavailable, err)
	}
	return info, nil
}

// Reserve holds stock for an order (idempotent per orderID on the inventory side).
func (c *InventoryClient) Reserve(ctx context.Context, orderID string, lines []Line) (ReservationInfo, error) {
	return c.do(ctx, http.MethodPost, "/reservations", map[string]any{"order_id": orderID, "lines": lines})
}

// Commit deducts held stock when an order is paid.
func (c *InventoryClient) Commit(ctx context.Context, reservationID string) (ReservationInfo, error) {
	return c.do(ctx, http.MethodPost, "/reservations/"+reservationID+"/commit", nil)
}
