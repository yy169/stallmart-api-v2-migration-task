package verifier

// Migration (TestF*): API v2, v1 deprecation headers, and v1/v2 sharing one
// set of orders. The initial workspace fails all of these.

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	reRFC3339Z = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$`)
	reCursor   = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

func checkMoney(t *testing.T, what string, v any, want int64) {
	t.Helper()
	m := obj(v)
	keysExactly(t, what, m, "amount", "currency")
	if !isInt(m["amount"]) || num(m["amount"]) != want || str(m["currency"]) != "CNY" {
		t.Fatalf("%s = %v, want {\"amount\": %d (integer minor units), \"currency\": \"CNY\"}", what, m, want)
	}
}

func checkTS(t *testing.T, what string, v any) time.Time {
	t.Helper()
	s := str(v)
	tm, err := time.Parse(time.RFC3339, s)
	if !reRFC3339Z.MatchString(s) || err != nil {
		t.Fatalf("%s = %q, want RFC 3339 UTC like 2026-01-02T03:04:05Z", what, s)
	}
	if time.Since(tm) > 10*time.Minute || time.Until(tm) > time.Minute {
		t.Fatalf("%s = %q is not close to now (%s)", what, s, time.Now().UTC().Format(time.RFC3339))
	}
	return tm
}

// checkV2Order validates the v2 order shape and its arithmetic.
func checkV2Order(t *testing.T, o map[string]any) {
	t.Helper()
	keysExactly(t, "v2 order", o, "id", "customer_id", "status", "lines", "total", "reservation_id", "created_at", "updated_at")
	if !reOrderNo.MatchString(str(o["id"])) || !reHoldID.MatchString(str(o["reservation_id"])) || str(o["customer_id"]) == "" {
		t.Fatalf("v2 id/reservation_id/customer_id: %v", o)
	}
	switch str(o["status"]) {
	case "pending_payment", "paid", "shipped":
	default:
		t.Fatalf("v2 status = %v", o["status"])
	}
	lines := arr(o["lines"])
	if len(lines) == 0 {
		t.Fatalf("v2 lines empty: %v", o)
	}
	var sum int64
	for i, l := range lines {
		m := obj(l)
		keysExactly(t, "v2 line", m, "sku", "quantity", "unit_price", "line_total")
		price, ok := catalogCents[str(m["sku"])]
		if !ok || !isInt(m["quantity"]) || num(m["quantity"]) < 1 {
			t.Fatalf("v2 line %d: %v", i, m)
		}
		checkMoney(t, fmt.Sprintf("lines[%d].unit_price", i), m["unit_price"], price)
		checkMoney(t, fmt.Sprintf("lines[%d].line_total", i), m["line_total"], price*num(m["quantity"]))
		sum += price * num(m["quantity"])
	}
	checkMoney(t, "total", o["total"], sum)
	c := checkTS(t, "created_at", o["created_at"])
	u := checkTS(t, "updated_at", o["updated_at"])
	if u.Before(c) {
		t.Fatalf("updated_at %v before created_at %v", u, c)
	}
}

func noDeprecation(t *testing.T, r resp) {
	t.Helper()
	if v := r.Header.Values("Deprecation"); len(v) != 0 {
		t.Fatalf("v2 / health responses must not carry Deprecation, got %v", v)
	}
}

func TestF01_V2CreateShape(t *testing.T) {
	nb0, st0 := stock(t, "NTB-A5-DOT"), stock(t, "STK-KRF-10")
	c := newCustomer()
	r := call(t, "POST", orderURL+"/api/v2/orders", map[string]any{"customer_id": c,
		"lines": []ln{{"NTB-A5-DOT", 3}, {"PEN-GEL-05", 7}, {"STK-KRF-10", 9}}})
	expect(t, r, 201, "")
	noDeprecation(t, r)
	o := r.Body
	checkV2Order(t, o)
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q", ct)
	}
	if str(o["status"]) != "pending_payment" || str(o["customer_id"]) != c || num(obj(o["total"])["amount"]) != 10077 {
		t.Fatalf("v2 create: %s", r.Raw)
	}
	if loc := r.Header.Get("Location"); loc != "/api/v2/orders/"+str(o["id"]) {
		t.Fatalf("Location = %q, want /api/v2/orders/%s", loc, str(o["id"]))
	}
	want := []ln{{"NTB-A5-DOT", 3}, {"PEN-GEL-05", 7}, {"STK-KRF-10", 9}}
	for i, l := range arr(o["lines"]) {
		m := obj(l)
		if str(m["sku"]) != want[i].SKU || num(m["quantity"]) != int64(want[i].Qty) {
			t.Fatalf("lines must keep request order: %s", r.Raw)
		}
	}
	if nb1, st1 := stock(t, "NTB-A5-DOT"), stock(t, "STK-KRF-10"); nb1.Reserved-nb0.Reserved != 3 || st1.Reserved-st0.Reserved != 9 {
		t.Fatalf("stock not held: %+v -> %+v, %+v -> %+v", nb0, nb1, st0, st1)
	}
	g := call(t, "GET", orderURL+"/api/v2/orders/"+str(o["id"]), nil)
	expect(t, g, 200, "")
	noDeprecation(t, g)
	checkV2Order(t, g.Body)
	if fmt.Sprint(g.Body) != fmt.Sprint(o) {
		t.Fatalf("GET differs from create:\n%s\n%s", g.Raw, r.Raw)
	}
}

func TestF02_V2LifecycleAndEvents(t *testing.T) {
	k0 := stock(t, "KTL-IRN-1L")
	o := v2Create(t, orderURL, newCustomer(), ln{"KTL-IRN-1L", 1}, ln{"KTL-IRN-1L", 2})
	id := str(o["id"])
	expect(t, call(t, "POST", orderURL+"/api/v2/orders/"+id+"/ship", nil), 409, "INVALID_STATE")
	p := call(t, "POST", orderURL+"/api/v2/orders/"+id+"/pay", nil)
	expect(t, p, 200, "")
	checkV2Order(t, p.Body)
	if str(p.Body["status"]) != "paid" || len(arr(p.Body["lines"])) != 2 {
		t.Fatalf("after pay: %s", p.Raw)
	}
	if k1 := stock(t, "KTL-IRN-1L"); k1.OnHand != k0.OnHand-3 || k1.Reserved != k0.Reserved {
		t.Fatalf("pay did not commit: %+v -> %+v", k0, k1)
	}
	expect(t, call(t, "POST", orderURL+"/api/v2/orders/"+id+"/pay", nil), 409, "INVALID_STATE")
	s := call(t, "POST", orderURL+"/api/v2/orders/"+id+"/ship", nil)
	expect(t, s, 200, "")
	checkV2Order(t, s.Body)
	if str(s.Body["status"]) != "shipped" {
		t.Fatalf("after ship: %s", s.Raw)
	}
	e := call(t, "GET", orderURL+"/api/v2/orders/"+id+"/events", nil)
	expect(t, e, 200, "")
	noDeprecation(t, e)
	keysExactly(t, "v2 events body", e.Body, "order_id", "events")
	var types []string
	var last time.Time
	for _, ev := range arr(e.Body["events"]) {
		m := obj(ev)
		keysExactly(t, "v2 event", m, "type", "at")
		at := checkTS(t, "event.at", m["at"])
		if at.Before(last) {
			t.Fatalf("events out of order: %s", e.Raw)
		}
		last = at
		types = append(types, str(m["type"]))
	}
	if fmt.Sprint(types) != "[created paid shipped]" || str(e.Body["order_id"]) != id {
		t.Fatalf("events = %s", e.Raw)
	}
}

func TestF03_V2ValidationAndPrecedence(t *testing.T) {
	c := newCustomer()
	nb0 := stock(t, "NTB-A5-DOT")
	post := func(body any) resp { return call(t, "POST", orderURL+"/api/v2/orders", body) }
	cases := []struct {
		name   string
		body   any
		status int
		code   string
	}{
		{"bad json", "{not json", 400, "VALIDATION_ERROR"},
		{"unknown field", map[string]any{"buyer": c, "lines": []ln{{"NTB-A5-DOT", 1}}}, 400, "VALIDATION_ERROR"},
		{"v1 field names", map[string]any{"customer_id": c, "items": []ln{{"NTB-A5-DOT", 1}}}, 400, "VALIDATION_ERROR"},
		{"fractional quantity", `{"customer_id":"` + c + `","lines":[{"sku":"NTB-A5-DOT","quantity":1.5}]}`, 400, "VALIDATION_ERROR"},
		{"missing customer", map[string]any{"lines": []ln{{"NTB-A5-DOT", 1}}}, 400, "VALIDATION_ERROR"},
		{"blank customer", map[string]any{"customer_id": "  ", "lines": []ln{{"NTB-A5-DOT", 1}}}, 400, "VALIDATION_ERROR"},
		{"missing lines", map[string]any{"customer_id": c}, 400, "VALIDATION_ERROR"},
		{"empty lines", map[string]any{"customer_id": c, "lines": []ln{}}, 400, "VALIDATION_ERROR"},
		{"zero quantity", map[string]any{"customer_id": c, "lines": []ln{{"NTB-A5-DOT", 0}}}, 400, "VALIDATION_ERROR"},
		{"negative quantity", map[string]any{"customer_id": c, "lines": []ln{{"NTB-A5-DOT", -2}}}, 400, "VALIDATION_ERROR"},
		{"empty sku", map[string]any{"customer_id": c, "lines": []ln{{"NTB-A5-DOT", 1}, {"", 1}}}, 400, "VALIDATION_ERROR"},
		{"unknown sku", map[string]any{"customer_id": c, "lines": []ln{{"NTB-A5-DOT", 1}, {"NOPE-1", 1}}}, 400, "UNKNOWN_SKU"},
		// precedence: every line's shape is checked before any catalog lookup
		{"unknown sku then bad qty", map[string]any{"customer_id": c, "lines": []ln{{"NOPE-1", 1}, {"NTB-A5-DOT", 0}}}, 400, "VALIDATION_ERROR"},
		{"unknown sku then empty sku", map[string]any{"customer_id": c, "lines": []ln{{"NOPE-1", 1}, {"", 3}}}, 400, "VALIDATION_ERROR"},
		{"blank customer and unknown sku", map[string]any{"customer_id": "", "lines": []ln{{"NOPE-1", 1}}}, 400, "VALIDATION_ERROR"},
		// catalog before inventory
		{"unknown sku and out of stock", map[string]any{"customer_id": c, "lines": []ln{{"LNT-PAP-01", 999}, {"NOPE-1", 1}}}, 400, "UNKNOWN_SKU"},
	}
	for _, tc := range cases {
		r := post(tc.body)
		if r.Status != tc.status || r.errCode() != tc.code {
			t.Fatalf("%s: want %d %s, got %d: %s", tc.name, tc.status, tc.code, r.Status, r.Raw)
		}
		checkEnvelope(t, r)
		noDeprecation(t, r)
	}
	for _, p := range []string{"", "/events"} {
		expect(t, call(t, "GET", orderURL+"/api/v2/orders/SM-999999"+p, nil), 404, "NOT_FOUND")
	}
	for _, p := range []string{"/pay", "/ship"} {
		expect(t, call(t, "POST", orderURL+"/api/v2/orders/SM-999999"+p, nil), 404, "NOT_FOUND")
	}
	l := call(t, "GET", orderURL+"/api/v2/orders?customer_id="+c, nil)
	if l.Status != 200 || len(arr(l.Body["orders"])) != 0 {
		t.Fatalf("rejected creates must not store orders: %s", l.Raw)
	}
	if nb1 := stock(t, "NTB-A5-DOT"); nb1 != nb0 {
		t.Fatalf("rejected creates must not hold stock: %+v -> %+v", nb0, nb1)
	}
}

func TestF04_V2InventoryErrors(t *testing.T) {
	c := newCustomer()
	lamp, nb0 := stock(t, "LNT-PAP-01"), stock(t, "NTB-A5-DOT")
	expect(t, call(t, "POST", orderURL+"/api/v2/orders", map[string]any{"customer_id": c,
		"lines": []ln{{"NTB-A5-DOT", 1}, {"LNT-PAP-01", int(lamp.Available) + 1}}}), 409, "INSUFFICIENT_STOCK")
	if nb1 := stock(t, "NTB-A5-DOT"); nb1 != nb0 {
		t.Fatalf("partial hold leaked: %+v -> %+v", nb0, nb1)
	}
	for _, mode := range []int32{1, 2} {
		proxyMode.Store(mode)
		r := call(t, "POST", orderURL+"/api/v2/orders", map[string]any{"customer_id": c, "lines": []ln{{"PEN-GEL-05", 1}}})
		proxyMode.Store(0)
		expect(t, r, 502, "INVENTORY_UNAVAILABLE")
	}
	l := call(t, "GET", orderURL+"/api/v2/orders?customer_id="+c, nil)
	if len(arr(l.Body["orders"])) != 0 {
		t.Fatalf("failed creates must not store orders: %s", l.Raw)
	}
	o := v2Create(t, orderURL, c, ln{"PEN-GEL-05", 1})
	proxyMode.Store(1)
	r := call(t, "POST", orderURL+"/api/v2/orders/"+str(o["id"])+"/pay", nil)
	proxyMode.Store(0)
	expect(t, r, 502, "INVENTORY_UNAVAILABLE")
	if g := call(t, "GET", orderURL+"/api/v2/orders/"+str(o["id"]), nil); str(g.Body["status"]) != "pending_payment" {
		t.Fatalf("failed pay must leave the order pending: %s", g.Raw)
	}
	expect(t, call(t, "POST", orderURL+"/api/v2/orders/"+str(o["id"])+"/pay", nil), 200, "")
}

// sameOrder compares a v1 and a v2 view of one order field by field.
func sameOrder(t *testing.T, v1, v2 map[string]any) {
	t.Helper()
	state := map[string]string{"NEW": "pending_payment", "PAID": "paid", "SHIPPED": "shipped"}
	bad := func(f string, a, b any) { t.Fatalf("v1/v2 disagree on %s: %v vs %v\nv1=%v\nv2=%v", f, a, b, v1, v2) }
	if v1["order_no"] != v2["id"] {
		bad("id", v1["order_no"], v2["id"])
	}
	if v1["buyer"] != v2["customer_id"] {
		bad("customer", v1["buyer"], v2["customer_id"])
	}
	if state[str(v1["state"])] != str(v2["status"]) {
		bad("status", v1["state"], v2["status"])
	}
	if v1["hold_id"] != v2["reservation_id"] {
		bad("reservation", v1["hold_id"], v2["reservation_id"])
	}
	if fmt.Sprint(v1["amount"]) != yuan(num(obj(v2["total"])["amount"])) {
		bad("total", v1["amount"], v2["total"])
	}
	if v1ToRFC(str(v1["created"])) != str(v2["created_at"]) {
		bad("created", v1["created"], v2["created_at"])
	}
	if v1ToRFC(str(v1["updated"])) != str(v2["updated_at"]) {
		bad("updated", v1["updated"], v2["updated_at"])
	}
	a, b := arr(v1["items"]), arr(v2["lines"])
	if len(a) != len(b) {
		bad("lines", a, b)
	}
	for i := range a {
		x, y := obj(a[i]), obj(b[i])
		if x["sku"] != y["sku"] || num(x["quantity"]) != num(y["quantity"]) || fmt.Sprint(x["unit_price"]) != yuan(num(obj(y["unit_price"])["amount"])) {
			bad(fmt.Sprintf("line %d", i), x, y)
		}
	}
}

func getBoth(t *testing.T, base, id string) (map[string]any, map[string]any) {
	t.Helper()
	a := call(t, "GET", base+"/api/v1/orders/"+id, nil)
	expectV1(t, a, 200, "")
	b := call(t, "GET", base+"/api/v2/orders/"+id, nil)
	expect(t, b, 200, "")
	checkV1Order(t, a.Body)
	checkV2Order(t, b.Body)
	return a.Body, b.Body
}

func TestF05_V1AndV2ShareOrders(t *testing.T) {
	c := newCustomer()
	o1 := v1Create(t, orderURL, c, ln{"TEA-LJ-100", 2}, ln{"WSK-BMB-S", 1})
	o2 := v2Create(t, orderURL, c, ln{"CUP-CEL-2P", 1}, ln{"STK-KRF-10", 3})
	id1, id2 := str(o1["order_no"]), str(o2["id"])
	if id2 <= id1 {
		t.Fatalf("v1 and v2 must share one id sequence: %s then %s", id1, id2)
	}
	a, b := getBoth(t, orderURL, id1)
	sameOrder(t, a, b)
	a, b = getBoth(t, orderURL, id2)
	sameOrder(t, a, b)

	// pay through v1, ship through v2, read both
	expectV1(t, call(t, "POST", orderURL+"/api/v1/orders/"+id2+"/pay", nil), 200, "")
	if _, b = getBoth(t, orderURL, id2); str(b["status"]) != "paid" {
		t.Fatalf("pay via v1 not visible via v2: %v", b)
	}
	expect(t, call(t, "POST", orderURL+"/api/v2/orders/"+id2+"/ship", nil), 200, "")
	a, b = getBoth(t, orderURL, id2)
	if str(a["state"]) != "SHIPPED" {
		t.Fatalf("ship via v2 not visible via v1: %v", a)
	}
	sameOrder(t, a, b)
	expect(t, call(t, "POST", orderURL+"/api/v2/orders/"+id2+"/pay", nil), 409, "INVALID_STATE")
	expectV1(t, call(t, "POST", orderURL+"/api/v1/orders/"+id1+"/ship", nil), 409, "BAD_STATE")
	expect(t, call(t, "POST", orderURL+"/api/v2/orders/"+id1+"/pay", nil), 200, "")
	expectV1(t, call(t, "POST", orderURL+"/api/v1/orders/"+id1+"/pay", nil), 409, "BAD_STATE")

	h := call(t, "GET", orderURL+"/api/v1/orders/"+id2+"/history", nil)
	e := call(t, "GET", orderURL+"/api/v2/orders/"+id2+"/events", nil)
	ha, ea := arr(h.Body["history"]), arr(e.Body["events"])
	if len(ha) != 3 || len(ha) != len(ea) {
		t.Fatalf("history/events differ:\n%s\n%s", h.Raw, e.Raw)
	}
	for i := range ha {
		x, y := obj(ha[i]), obj(ea[i])
		if x["event"] != y["type"] || v1ToRFC(str(x["time"])) != str(y["at"]) {
			t.Fatalf("history/events differ at %d:\n%s\n%s", i, h.Raw, e.Raw)
		}
	}

	l1 := call(t, "GET", orderURL+"/api/v1/orders?buyer="+url.QueryEscape(c), nil)
	l2 := call(t, "GET", orderURL+"/api/v2/orders?customer_id="+url.QueryEscape(c), nil)
	x, y := arr(l1.Body["orders"]), arr(l2.Body["orders"])
	if len(x) != 2 || len(y) != 2 || obj(x[0])["order_no"] != id1 || obj(y[0])["id"] != id1 || obj(x[1])["order_no"] != id2 || obj(y[1])["id"] != id2 {
		t.Fatalf("lists must show orders from both versions:\n%s\n%s", l1.Raw, l2.Raw)
	}
	for i := range x {
		sameOrder(t, obj(x[i]), obj(y[i]))
	}

	// concurrent creates through both versions share one id sequence
	var wg sync.WaitGroup
	var mu sync.Mutex
	var errs errList
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			var r resp
			var err error
			if i%2 == 0 {
				r, err = do("POST", orderURL+"/api/v1/orders", map[string]any{"buyer": c, "items": []ln{{"PEN-GEL-05", 1}}})
			} else {
				r, err = do("POST", orderURL+"/api/v2/orders", map[string]any{"customer_id": c, "lines": []ln{{"PEN-GEL-05", 1}}})
			}
			if err != nil {
				errs.add("%v", err)
				return
			}
			id := str(r.Body["order_no"]) + str(r.Body["id"])
			mu.Lock()
			defer mu.Unlock()
			if id == "" || seen[id] {
				errs.add("missing or duplicate id %q: %s", id, r.Raw)
			}
			seen[id] = true
		}(i)
	}
	wg.Wait()
	errs.report(t)
	if l := call(t, "GET", orderURL+"/api/v1/orders?buyer="+url.QueryEscape(c), nil); len(arr(l.Body["orders"])) != 22 {
		t.Fatalf("want 22 orders for %s via v1, got %d", c, len(arr(l.Body["orders"])))
	}
}

func TestF06_V1DeprecationHeaders(t *testing.T) {
	o := v1Create(t, orderURL, newCustomer(), ln{"PEN-GEL-05", 1})
	id := str(o["order_no"])
	cases := []struct {
		method, path, successor string
	}{
		{"POST", "/api/v1/orders", "/api/v2/orders"},
		{"GET", "/api/v1/orders?buyer=x", "/api/v2/orders"},
		{"GET", "/api/v1/orders/" + id, "/api/v2/orders/" + id},
		{"GET", "/api/v1/orders/" + id + "/history", "/api/v2/orders/" + id + "/events"},
		{"POST", "/api/v1/orders/" + id + "/ship", "/api/v2/orders/" + id + "/ship"}, // 409
		{"POST", "/api/v1/orders/" + id + "/pay", "/api/v2/orders/" + id + "/pay"},
		{"GET", "/api/v1/orders/SM-999999", "/api/v2/orders/SM-999999"}, // 404
	}
	for _, tc := range cases {
		var body any
		if tc.method == "POST" && tc.path == "/api/v1/orders" {
			body = map[string]any{"buyer": newCustomer(), "items": []ln{{"PEN-GEL-05", 1}}}
		}
		r := call(t, tc.method, orderURL+tc.path, body)
		if got := r.Header.Values("Deprecation"); len(got) != 1 || got[0] != "true" {
			t.Fatalf("%s %s (HTTP %d): Deprecation = %q, want exactly \"true\"", tc.method, tc.path, r.Status, got)
		}
		want := "<" + tc.successor + `>; rel="successor-version"`
		if got := r.Header.Values("Link"); len(got) != 1 || got[0] != want {
			t.Fatalf("%s %s: Link = %q, want %q", tc.method, tc.path, got, want)
		}
	}
	// validation error path too
	r := call(t, "POST", orderURL+"/api/v1/orders", "{bad")
	expectV1(t, r, 400, "BAD_REQUEST")
	if r.Header.Get("Deprecation") != "true" {
		t.Fatalf("v1 error responses must be marked deprecated too")
	}
	noDeprecation(t, call(t, "GET", orderURL+"/healthz", nil))
	noDeprecation(t, call(t, "GET", orderURL+"/api/v2/orders/"+id, nil))
	noDeprecation(t, call(t, "GET", orderURL+"/api/v2/orders?limit=1", nil))
}

type page struct {
	ids  []string
	next any
}

func listV2(t *testing.T, base, query string) page {
	t.Helper()
	r := call(t, "GET", base+"/api/v2/orders?"+query, nil)
	expect(t, r, 200, "")
	keysExactly(t, "v2 list body", r.Body, "orders", "next_cursor")
	if r.Body["orders"] == nil {
		t.Fatalf("orders must be an array: %s", r.Raw)
	}
	var p page
	for _, o := range arr(r.Body["orders"]) {
		checkV2Order(t, obj(o))
		p.ids = append(p.ids, str(obj(o)["id"]))
	}
	p.next = r.Body["next_cursor"]
	if p.next != nil && !reCursor.MatchString(str(p.next)) {
		t.Fatalf("next_cursor must be null or a non-empty [A-Za-z0-9_-] string: %s", r.Raw)
	}
	return p
}

// walk pages through a customer's orders; returns the ids and the page sizes.
func walk(t *testing.T, base, cust string, limit int, between func(int)) ([]string, []int) {
	t.Helper()
	var ids []string
	var sizes []int
	cursor := ""
	for i := 0; i < 50; i++ {
		q := "customer_id=" + url.QueryEscape(cust)
		if limit > 0 {
			q += fmt.Sprintf("&limit=%d", limit)
		}
		if cursor != "" {
			q += "&cursor=" + url.QueryEscape(cursor)
		}
		p := listV2(t, base, q)
		ids = append(ids, p.ids...)
		sizes = append(sizes, len(p.ids))
		if p.next == nil {
			return ids, sizes
		}
		cursor = str(p.next)
		if between != nil {
			between(i)
		}
	}
	t.Fatal("pagination does not terminate")
	return nil, nil
}

func createN(t *testing.T, cust string, n int) []string {
	var ids []string
	for i := 0; i < n; i++ {
		if i%3 == 1 {
			ids = append(ids, str(v1Create(t, orderURL, cust, ln{"STK-KRF-10", 1})["order_no"]))
		} else {
			ids = append(ids, str(v2Create(t, orderURL, cust, ln{"STK-KRF-10", 1})["id"]))
		}
	}
	return ids
}

func TestF07_V2CursorPagination(t *testing.T) {
	a := newCustomer()
	want := createN(t, a, 5)
	got, sizes := walk(t, orderURL, a, 2, nil)
	if fmt.Sprint(got) != fmt.Sprint(want) || fmt.Sprint(sizes) != "[2 2 1]" {
		t.Fatalf("limit=2 over 5 orders: ids %v sizes %v, want %v sizes [2 2 1]", got, sizes, want)
	}
	b := newCustomer()
	want = createN(t, b, 4)
	if got, sizes = walk(t, orderURL, b, 2, nil); fmt.Sprint(got) != fmt.Sprint(want) || fmt.Sprint(sizes) != "[2 2]" {
		t.Fatalf("limit=2 over exactly 4 orders: ids %v sizes %v; next_cursor must be null on the last page", got, sizes)
	}
	if got, sizes = walk(t, orderURL, b, 100, nil); fmt.Sprint(got) != fmt.Sprint(want) || fmt.Sprint(sizes) != "[4]" {
		t.Fatalf("limit=100: %v %v", got, sizes)
	}
	cc := newCustomer()
	want = createN(t, cc, 23)
	if got, sizes = walk(t, orderURL, cc, 0, nil); fmt.Sprint(got) != fmt.Sprint(want) || fmt.Sprint(sizes) != "[20 3]" {
		t.Fatalf("default limit must be 20: sizes %v", sizes)
	}
	// orders created while paging show up on a later page, nothing is skipped or repeated
	d := newCustomer()
	want = createN(t, d, 3)
	got, _ = walk(t, orderURL, d, 2, func(i int) {
		if i == 0 {
			want = append(want, createN(t, d, 2)...)
		}
	})
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("orders created between pages: got %v want %v", got, want)
	}
	if p := listV2(t, orderURL, "customer_id=nobody-"+d); len(p.ids) != 0 || p.next != nil {
		t.Fatalf("empty result must be {\"orders\":[],\"next_cursor\":null}")
	}
	// without a customer filter: ascending ids over everything
	all := listV2(t, orderURL, "limit=100")
	for i := 1; i < len(all.ids); i++ {
		if all.ids[i] <= all.ids[i-1] {
			t.Fatalf("orders must be sorted by id ascending: %v", all.ids)
		}
	}
	for _, q := range []string{"limit=0", "limit=101", "limit=abc", "limit=-1", "limit=2.5", "limit=0&cursor=@@bad@@"} {
		expect(t, call(t, "GET", orderURL+"/api/v2/orders?"+q, nil), 400, "VALIDATION_ERROR")
	}
	for _, q := range []string{"cursor=@@bad@@", "limit=5&cursor=" + url.QueryEscape("a b"), "cursor=" + url.QueryEscape("x/y=")} {
		expect(t, call(t, "GET", orderURL+"/api/v2/orders?"+q, nil), 400, "INVALID_CURSOR")
	}
}

func TestF08_MoneyIsExactInBothVersions(t *testing.T) {
	c := newCustomer()
	for sku, price := range catalogCents {
		if sku == "LNT-PAP-01" {
			continue
		}
		for _, q := range []int{1, 3, 7, 9, 13} {
			o := v2Create(t, orderURL, c, ln{sku, q}, ln{"STK-KRF-10", 3})
			want := price*int64(q) + 345
			checkMoney(t, "total", o["total"], want)
			v := call(t, "GET", orderURL+"/api/v1/orders/"+str(o["id"]), nil)
			if fmt.Sprint(v.Body["amount"]) != yuan(want) {
				t.Fatalf("%s x%d: v1 amount %v, want %s", sku, q, v.Body["amount"], yuan(want))
			}
		}
	}
}
