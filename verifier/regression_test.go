package verifier

// Regression (TestR*): API v1 and inventory-svc behaviour that the initial
// workspace already has. It must keep working unchanged after the migration.

import (
	"fmt"
	"regexp"
	"strconv"
	"sync"
	"testing"
	"time"
)

var (
	reOrderNo = regexp.MustCompile(`^SM-\d{6}$`)
	reHoldID  = regexp.MustCompile(`^hold-\d{6}$`)
	reV1Time  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$`)
)

// yuan renders minor units the way API v1 does (a JSON number in yuan).
func yuan(c int64) string { return strconv.FormatFloat(float64(c)/100, 'f', -1, 64) }

// checkV1Order validates the frozen v1 order shape.
func checkV1Order(t *testing.T, o map[string]any) {
	t.Helper()
	keysExactly(t, "v1 order", o, "order_no", "buyer", "items", "amount", "state", "hold_id", "created", "updated")
	if !reOrderNo.MatchString(str(o["order_no"])) {
		t.Fatalf("order_no = %v", o["order_no"])
	}
	if !reHoldID.MatchString(str(o["hold_id"])) {
		t.Fatalf("hold_id = %v", o["hold_id"])
	}
	var sum int64
	for _, it := range arr(o["items"]) {
		m := obj(it)
		keysExactly(t, "v1 item", m, "sku", "quantity", "unit_price")
		c, ok := catalogCents[str(m["sku"])]
		if !ok || fmt.Sprint(m["unit_price"]) != yuan(c) || !isInt(m["quantity"]) {
			t.Fatalf("v1 item %v: unit_price must be %s (yuan), quantity an integer", m, yuan(c))
		}
		sum += c * num(m["quantity"])
	}
	if fmt.Sprint(o["amount"]) != yuan(sum) {
		t.Fatalf("v1 amount = %v, want %s", o["amount"], yuan(sum))
	}
	for _, k := range []string{"created", "updated"} {
		s := str(o[k])
		tm, err := time.Parse(v1Layout, s)
		if !reV1Time.MatchString(s) || err != nil || time.Since(tm) > 10*time.Minute || time.Until(tm) > time.Minute {
			t.Fatalf("v1 %s = %q, want UTC \"YYYY-MM-DD hh:mm:ss\" close to now (%s UTC)", k, s, time.Now().UTC().Format(v1Layout))
		}
	}
	switch str(o["state"]) {
	case "NEW", "PAID", "SHIPPED":
	default:
		t.Fatalf("v1 state = %v", o["state"])
	}
}

func TestR01_Health(t *testing.T) {
	expect(t, call(t, "GET", orderURL+"/healthz", nil), 200, "")
	expect(t, call(t, "GET", invURL+"/healthz", nil), 200, "")
}

func TestR02_V1CreateShapeAndHold(t *testing.T) {
	nb0, pen0 := stock(t, "NTB-A5-DOT"), stock(t, "PEN-GEL-05")
	o := v1Create(t, orderURL, newCustomer(), ln{"NTB-A5-DOT", 3}, ln{"PEN-GEL-05", 7})
	checkV1Order(t, o)
	if str(o["state"]) != "NEW" || fmt.Sprint(o["amount"]) != "90.42" {
		t.Fatalf("state/amount: %v", o)
	}
	nb1, pen1 := stock(t, "NTB-A5-DOT"), stock(t, "PEN-GEL-05")
	if nb1.Reserved-nb0.Reserved != 3 || pen1.Reserved-pen0.Reserved != 7 || nb1.OnHand != nb0.OnHand {
		t.Fatalf("hold not applied: %+v -> %+v, %+v -> %+v", nb0, nb1, pen0, pen1)
	}
	g := call(t, "GET", orderURL+"/api/v1/orders/"+str(o["order_no"]), nil)
	expectV1(t, g, 200, "")
	checkV1Order(t, g.Body)
	if g.Body["order_no"] != o["order_no"] || fmt.Sprint(g.Body["amount"]) != "90.42" || g.Body["created"] != o["created"] {
		t.Fatalf("GET differs from create: %s", g.Raw)
	}
	r := call(t, "GET", invURL+"/reservations/"+str(o["hold_id"]), nil)
	expect(t, r, 200, "")
	if str(r.Body["status"]) != "active" || str(r.Body["order_id"]) != str(o["order_no"]) {
		t.Fatalf("hold: %s", r.Raw)
	}
}

func TestR03_V1OutOfStockIsAllOrNothing(t *testing.T) {
	lamp, nb0 := stock(t, "LNT-PAP-01"), stock(t, "NTB-A5-DOT")
	r := call(t, "POST", orderURL+"/api/v1/orders", map[string]any{"buyer": newCustomer(),
		"items": []ln{{"NTB-A5-DOT", 1}, {"LNT-PAP-01", int(lamp.Available) + 1}}})
	expectV1(t, r, 409, "OUT_OF_STOCK")
	if nb1 := stock(t, "NTB-A5-DOT"); nb1 != nb0 {
		t.Fatalf("partial hold leaked: %+v -> %+v", nb0, nb1)
	}
}

func TestR04_V1PayCommitsStock(t *testing.T) {
	k0 := stock(t, "KTL-IRN-1L")
	o := v1Create(t, orderURL, newCustomer(), ln{"KTL-IRN-1L", 2})
	no := str(o["order_no"])
	p := call(t, "POST", orderURL+"/api/v1/orders/"+no+"/pay", nil)
	expectV1(t, p, 200, "")
	checkV1Order(t, p.Body)
	if str(p.Body["state"]) != "PAID" {
		t.Fatalf("state after pay: %s", p.Raw)
	}
	if k1 := stock(t, "KTL-IRN-1L"); k1.OnHand != k0.OnHand-2 || k1.Reserved != k0.Reserved {
		t.Fatalf("pay did not commit: %+v -> %+v", k0, k1)
	}
	expectV1(t, call(t, "POST", orderURL+"/api/v1/orders/"+no+"/pay", nil), 409, "BAD_STATE")
}

func TestR05_V1ShipAndHistory(t *testing.T) {
	o := v1Create(t, orderURL, newCustomer(), ln{"STK-KRF-10", 4})
	no := str(o["order_no"])
	expectV1(t, call(t, "POST", orderURL+"/api/v1/orders/"+no+"/ship", nil), 409, "BAD_STATE")
	expectV1(t, call(t, "POST", orderURL+"/api/v1/orders/"+no+"/pay", nil), 200, "")
	s := call(t, "POST", orderURL+"/api/v1/orders/"+no+"/ship", nil)
	expectV1(t, s, 200, "")
	if str(s.Body["state"]) != "SHIPPED" {
		t.Fatalf("state after ship: %s", s.Raw)
	}
	h := call(t, "GET", orderURL+"/api/v1/orders/"+no+"/history", nil)
	expectV1(t, h, 200, "")
	keysExactly(t, "v1 history body", h.Body, "order_no", "history")
	var evs []string
	for _, e := range arr(h.Body["history"]) {
		m := obj(e)
		keysExactly(t, "v1 history entry", m, "event", "time")
		if !reV1Time.MatchString(str(m["time"])) {
			t.Fatalf("history time %v", m["time"])
		}
		evs = append(evs, str(m["event"]))
	}
	if fmt.Sprint(evs) != "[created paid shipped]" || str(h.Body["order_no"]) != no {
		t.Fatalf("history = %s", h.Raw)
	}
}

func TestR06_V1ValidationAndPrecedence(t *testing.T) {
	post := func(body any) resp { return call(t, "POST", orderURL+"/api/v1/orders", body) }
	c := newCustomer()
	expectV1(t, post(map[string]any{"buyer": c, "items": []ln{{"NOPE-1", 1}}}), 400, "UNKNOWN_ITEM")
	expectV1(t, post(map[string]any{"buyer": c, "items": []ln{}}), 400, "BAD_REQUEST")
	expectV1(t, post(map[string]any{"buyer": c}), 400, "BAD_REQUEST")
	expectV1(t, post(map[string]any{"items": []ln{{"PEN-GEL-05", 1}}}), 400, "BAD_REQUEST")
	expectV1(t, post(map[string]any{"buyer": "   ", "items": []ln{{"PEN-GEL-05", 1}}}), 400, "BAD_REQUEST")
	expectV1(t, post(map[string]any{"buyer": c, "items": []ln{{"PEN-GEL-05", 0}}}), 400, "BAD_REQUEST")
	expectV1(t, post(map[string]any{"buyer": c, "items": []ln{{"", 1}}}), 400, "BAD_REQUEST")
	expectV1(t, post("{not json"), 400, "BAD_REQUEST")
	expectV1(t, post(`{"buyer":"x","items":[{"sku":"PEN-GEL-05","quantity":1.5}]}`), 400, "BAD_REQUEST")
	expectV1(t, post(map[string]any{"customer_id": c, "lines": []ln{{"PEN-GEL-05", 1}}}), 400, "BAD_REQUEST")
	// v1 checks lines one by one, in request order.
	expectV1(t, post(map[string]any{"buyer": c, "items": []ln{{"NOPE-1", 1}, {"PEN-GEL-05", 0}}}), 400, "UNKNOWN_ITEM")
	expectV1(t, post(map[string]any{"buyer": c, "items": []ln{{"PEN-GEL-05", 0}, {"NOPE-1", 1}}}), 400, "BAD_REQUEST")
	for _, p := range []string{"", "/history"} {
		expectV1(t, call(t, "GET", orderURL+"/api/v1/orders/SM-999999"+p, nil), 404, "NOT_FOUND")
	}
	for _, p := range []string{"/pay", "/ship"} {
		expectV1(t, call(t, "POST", orderURL+"/api/v1/orders/SM-999999"+p, nil), 404, "NOT_FOUND")
	}
	expect(t, call(t, "GET", invURL+"/items/NOPE-1", nil), 404, "NOT_FOUND")
	l := call(t, "GET", orderURL+"/api/v1/orders?buyer="+c, nil)
	if len(arr(l.Body["orders"])) != 0 {
		t.Fatalf("rejected creates must not store orders: %s", l.Raw)
	}
}

func TestR07_V1ListByBuyer(t *testing.T) {
	c := newCustomer()
	a := v1Create(t, orderURL, c, ln{"WSK-BMB-S", 1})
	b := v1Create(t, orderURL, c, ln{"TEA-LJ-100", 2})
	v1Create(t, orderURL, newCustomer(), ln{"TEA-LJ-100", 1})
	r := call(t, "GET", orderURL+"/api/v1/orders?buyer="+c, nil)
	expectV1(t, r, 200, "")
	keysExactly(t, "v1 list body", r.Body, "orders")
	os := arr(r.Body["orders"])
	if len(os) != 2 || obj(os[0])["order_no"] != a["order_no"] || obj(os[1])["order_no"] != b["order_no"] {
		t.Fatalf("want [%v %v] for %s: %s", a["order_no"], b["order_no"], c, r.Raw)
	}
	for _, o := range os {
		checkV1Order(t, obj(o))
	}
	e := call(t, "GET", orderURL+"/api/v1/orders?buyer=nobody-"+c, nil)
	if e.Status != 200 || e.Body["orders"] == nil || len(arr(e.Body["orders"])) != 0 {
		t.Fatalf("empty list must be {\"orders\":[]}: %s", e.Raw)
	}
}

func TestR08_V1InventoryDown(t *testing.T) {
	c := newCustomer()
	for _, mode := range []int32{1, 2} {
		proxyMode.Store(mode)
		r := call(t, "POST", orderURL+"/api/v1/orders", map[string]any{"buyer": c, "items": []ln{{"PEN-GEL-05", 1}}})
		proxyMode.Store(0)
		expectV1(t, r, 502, "INVENTORY_DOWN")
	}
	l := call(t, "GET", orderURL+"/api/v1/orders?buyer="+c, nil)
	if len(arr(l.Body["orders"])) != 0 {
		t.Fatalf("failed create must not store an order: %s", l.Raw)
	}
	o := v1Create(t, orderURL, c, ln{"PEN-GEL-05", 1})
	proxyMode.Store(1)
	r := call(t, "POST", orderURL+"/api/v1/orders/"+str(o["order_no"])+"/pay", nil)
	proxyMode.Store(0)
	expectV1(t, r, 502, "INVENTORY_DOWN")
	g := call(t, "GET", orderURL+"/api/v1/orders/"+str(o["order_no"]), nil)
	if str(g.Body["state"]) != "NEW" {
		t.Fatalf("failed pay must leave the order NEW: %s", g.Raw)
	}
}

func TestR09_InventoryAPI(t *testing.T) {
	r := call(t, "GET", invURL+"/items", nil)
	expect(t, r, 200, "")
	items := arr(r.Body["items"])
	if len(items) != 8 {
		t.Fatalf("items: %s", r.Raw)
	}
	prev := ""
	for _, it := range items {
		m := obj(it)
		keysExactly(t, "item", m, "sku", "name", "on_hand", "reserved", "available")
		if str(m["sku"]) <= prev || num(m["available"]) != num(m["on_hand"])-num(m["reserved"]) {
			t.Fatalf("items not sorted / inconsistent: %s", r.Raw)
		}
		prev = str(m["sku"])
	}
	oid := fmt.Sprintf("verifier-%d", time.Now().UnixNano())
	body := map[string]any{"order_id": oid, "lines": []map[string]any{{"sku": "CUP-CEL-2P", "qty": 1}, {"sku": "CUP-CEL-2P", "qty": 2}}}
	c0 := stock(t, "CUP-CEL-2P")
	a := call(t, "POST", invURL+"/reservations", body)
	expect(t, a, 201, "")
	b := call(t, "POST", invURL+"/reservations", body)
	expect(t, b, 200, "")
	if a.Body["reservation_id"] != b.Body["reservation_id"] || !reHoldID.MatchString(str(a.Body["reservation_id"])) {
		t.Fatalf("reserve must be idempotent per order_id: %s / %s", a.Raw, b.Raw)
	}
	if c1 := stock(t, "CUP-CEL-2P"); c1.Reserved-c0.Reserved != 3 {
		t.Fatalf("reserved %+v -> %+v", c0, c1)
	}
	id := str(a.Body["reservation_id"])
	expect(t, call(t, "POST", invURL+"/reservations/"+id+"/commit", nil), 200, "")
	expect(t, call(t, "POST", invURL+"/reservations/"+id+"/commit", nil), 200, "")
	if c2 := stock(t, "CUP-CEL-2P"); c2.OnHand != c0.OnHand-3 || c2.Reserved != c0.Reserved {
		t.Fatalf("commit %+v -> %+v", c0, c2)
	}
	expect(t, call(t, "POST", invURL+"/reservations/hold-999999/commit", nil), 404, "NOT_FOUND")
	expect(t, call(t, "POST", invURL+"/reservations", map[string]any{"order_id": oid + "x", "lines": []map[string]any{{"sku": "NOPE", "qty": 1}}}), 400, "UNKNOWN_SKU")
}

func TestR10_V1ConcurrentCreates(t *testing.T) {
	p0 := stock(t, "PEN-GEL-05")
	const n = 30
	var wg sync.WaitGroup
	ids := make([]string, n)
	errs := make(chan string, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r, err := do("POST", orderURL+"/api/v1/orders", map[string]any{"buyer": newCustomer(), "items": []ln{{"PEN-GEL-05", 2}}})
			if err != nil {
				errs <- err.Error()
				return
			}
			if r.Status != 201 {
				errs <- r.Raw
				return
			}
			ids[i] = str(r.Body["order_no"])
		}(i)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatalf("concurrent create failed: %s", e)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Fatalf("duplicate order_no %s", id)
		}
		seen[id] = true
	}
	if p1 := stock(t, "PEN-GEL-05"); p1.Reserved-p0.Reserved != 2*n {
		t.Fatalf("reserved %+v -> %+v, want +%d", p0, p1, 2*n)
	}
}

func TestR11_DefaultStoreIsMemory(t *testing.T) {
	invDir, ordDir := t.TempDir(), t.TempDir()
	// DATA_DIR alone does not switch storage: STORE unset means memory.
	p := startPair(t, []string{"DATA_DIR=" + invDir}, []string{"DATA_DIR=" + ordDir})
	o := v1Create(t, p.OrderURL, newCustomer(), ln{"TEA-LJ-100", 1})
	p.kill()
	for _, d := range []string{invDir, ordDir} {
		if m, _ := filepathGlob(d, "*"); len(m) != 0 {
			t.Fatalf("STORE unset must not write to DATA_DIR, found %v", m)
		}
	}
	p = startPair(t, []string{"DATA_DIR=" + invDir}, []string{"DATA_DIR=" + ordDir})
	expectV1(t, call(t, "GET", p.OrderURL+"/api/v1/orders/"+str(o["order_no"]), nil), 404, "NOT_FOUND")
}
