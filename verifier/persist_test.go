package verifier

// Storage (TestP*): STORE=file with DATA_DIR. State survives SIGKILL and
// restart, ids keep increasing, files are always complete JSON, stray *.tmp
// files are ignored, a corrupt state file stops the service from starting.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func filepathGlob(dir, pat string) ([]string, error) { return filepath.Glob(filepath.Join(dir, pat)) }

// jsonFiles lists the *.json files directly in dir.
func jsonFiles(dir string) []string {
	m, _ := filepathGlob(dir, "*.json")
	return m
}

func getJSON(t *testing.T, u string) map[string]any {
	t.Helper()
	r := call(t, "GET", u, nil)
	if r.Status != 200 {
		t.Fatalf("GET %s: %d %s", u, r.Status, r.Raw)
	}
	return r.Body
}

func idNum(id string) int {
	var n int
	fmt.Sscanf(strings.TrimPrefix(id, "SM-"), "%d", &n)
	return n
}

func holdNum(id string) int {
	var n int
	fmt.Sscanf(strings.TrimPrefix(id, "hold-"), "%d", &n)
	return n
}

func TestP01_FileStoreSurvivesRestart(t *testing.T) {
	invDir, ordDir := t.TempDir(), t.TempDir()
	p := startFilePair(t, invDir, ordDir)
	c := newCustomer()
	o1 := str(v1Create(t, p.OrderURL, c, ln{"TEA-LJ-100", 2}, ln{"NTB-A5-DOT", 1})["order_no"])
	o2 := str(v2Create(t, p.OrderURL, c, ln{"CUP-CEL-2P", 1})["id"])
	o3 := str(v2Create(t, p.OrderURL, c, ln{"KTL-IRN-1L", 1}, ln{"PEN-GEL-05", 4})["id"])
	expect(t, call(t, "POST", p.OrderURL+"/api/v2/orders/"+o2+"/pay", nil), 200, "")
	expectV1(t, call(t, "POST", p.OrderURL+"/api/v1/orders/"+o3+"/pay", nil), 200, "")
	expect(t, call(t, "POST", p.OrderURL+"/api/v2/orders/"+o3+"/ship", nil), 200, "")
	time.Sleep(1100 * time.Millisecond) // make "restart rewrote the timestamps" visible

	snap := func(p *pair) map[string]any {
		s := map[string]any{"items": getJSON(t, p.InvURL+"/items"),
			"list1": getJSON(t, p.OrderURL+"/api/v1/orders?buyer="+c), "list2": getJSON(t, p.OrderURL+"/api/v2/orders?customer_id="+c)}
		for _, id := range []string{o1, o2, o3} {
			s[id+"v1"] = getJSON(t, p.OrderURL+"/api/v1/orders/"+id)
			s[id+"v2"] = getJSON(t, p.OrderURL+"/api/v2/orders/"+id)
			s[id+"h"] = getJSON(t, p.OrderURL+"/api/v1/orders/"+id+"/history")
			s[id+"e"] = getJSON(t, p.OrderURL+"/api/v2/orders/"+id+"/events")
			s[id+"r"] = getJSON(t, p.InvURL+"/reservations/"+str(getJSON(t, p.OrderURL+"/api/v2/orders/"+id)["reservation_id"]))
		}
		return s
	}
	before := snap(p)
	if len(jsonFiles(ordDir)) == 0 || len(jsonFiles(invDir)) == 0 {
		t.Fatalf("STORE=file must keep its state in *.json files in DATA_DIR (order: %v, inventory: %v)", jsonFiles(ordDir), jsonFiles(invDir))
	}
	p.kill()
	p = startFilePair(t, invDir, ordDir)
	after := snap(p)
	for k := range before {
		if !reflect.DeepEqual(before[k], after[k]) {
			t.Fatalf("%s changed across restart:\nbefore %v\nafter  %v", k, before[k], after[k])
		}
	}
	// the hold of the unpaid order is still there: paying it works and commits stock
	t0 := stockAt(t, p.InvURL, "TEA-LJ-100")
	expect(t, call(t, "POST", p.OrderURL+"/api/v2/orders/"+o1+"/pay", nil), 200, "")
	if t1 := stockAt(t, p.InvURL, "TEA-LJ-100"); t1.OnHand != t0.OnHand-2 || t1.Reserved != t0.Reserved-2 {
		t.Fatalf("pay after restart: %+v -> %+v", t0, t1)
	}
	expect(t, call(t, "POST", p.OrderURL+"/api/v2/orders/"+o2+"/pay", nil), 409, "INVALID_STATE")
	// and that change survives a second restart
	p.kill()
	p = startFilePair(t, invDir, ordDir)
	if s := str(getJSON(t, p.OrderURL+"/api/v2/orders/"+o1)["status"]); s != "paid" {
		t.Fatalf("status after second restart = %s", s)
	}
	if t2 := stockAt(t, p.InvURL, "TEA-LJ-100"); t2.OnHand != t0.OnHand-2 || t2.Reserved != t0.Reserved-2 {
		t.Fatalf("stock after second restart: %+v", t2)
	}
}

func TestP02_IdsKeepIncreasingAfterRestart(t *testing.T) {
	invDir, ordDir := t.TempDir(), t.TempDir()
	p := startFilePair(t, invDir, ordDir)
	old := map[string]string{} // id -> customer
	holds := map[string]bool{}
	maxID, maxHold := 0, 0
	add := func(id, cust, hold string) {
		if _, dup := old[id]; dup {
			t.Fatalf("order id %s reused", id)
		}
		if holds[hold] {
			t.Fatalf("reservation id %s reused", hold)
		}
		if idNum(id) <= maxID || holdNum(hold) <= maxHold {
			t.Fatalf("ids must keep increasing: %s after SM-%06d, %s after hold-%06d", id, maxID, hold, maxHold)
		}
		old[id], holds[hold], maxID, maxHold = cust, true, idNum(id), holdNum(hold)
	}
	for round := 0; round < 3; round++ {
		for i := 0; i < 3; i++ {
			c := newCustomer()
			if i == 1 {
				o := v1Create(t, p.OrderURL, c, ln{"WSK-BMB-S", 1})
				add(str(o["order_no"]), c, str(o["hold_id"]))
			} else {
				o := v2Create(t, p.OrderURL, c, ln{"WSK-BMB-S", 1})
				add(str(o["id"]), c, str(o["reservation_id"]))
			}
		}
		// a failed create in between must not break anything either
		expect(t, call(t, "POST", p.OrderURL+"/api/v2/orders", map[string]any{"customer_id": "x", "lines": []ln{{"LNT-PAP-01", 99}}}), 409, "INSUFFICIENT_STOCK")
		p.kill()
		p = startFilePair(t, invDir, ordDir)
		for id, cust := range old {
			if got := str(getJSON(t, p.OrderURL+"/api/v2/orders/"+id)["customer_id"]); got != cust {
				t.Fatalf("round %d: order %s now belongs to %q, want %q (overwritten?)", round, id, got, cust)
			}
		}
	}
	if l := getJSON(t, p.OrderURL+"/api/v2/orders?limit=100"); len(arr(l["orders"])) != len(old) {
		t.Fatalf("want %d orders after restarts, got %d", len(old), len(arr(l["orders"])))
	}
}

func TestP03_AcknowledgedWritesSurviveSIGKILL(t *testing.T) {
	invDir, ordDir := t.TempDir(), t.TempDir()
	p := startFilePair(t, invDir, ordDir)
	pen0 := stockAt(t, p.InvURL, "PEN-GEL-05")
	c := newCustomer()
	const n = 40
	type res struct {
		id   string
		paid bool
	}
	out := make([]res, n)
	var wg sync.WaitGroup
	var errs errList
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			var r resp
			var err error
			if i%2 == 0 {
				r, err = do("POST", p.OrderURL+"/api/v1/orders", map[string]any{"buyer": c, "items": []ln{{"PEN-GEL-05", 3}}})
			} else {
				r, err = do("POST", p.OrderURL+"/api/v2/orders", map[string]any{"customer_id": c, "lines": []ln{{"PEN-GEL-05", 3}}})
			}
			id := str(r.Body["order_no"]) + str(r.Body["id"])
			if err != nil || id == "" {
				errs.add("create %d failed: %v %s", i, err, r.Raw)
				return
			}
			out[i].id = id
			if i%4 < 2 {
				r, err := do("POST", p.OrderURL+"/api/v2/orders/"+id+"/pay", nil)
				out[i].paid = err == nil && r.Status == 200
				if !out[i].paid {
					errs.add("pay %s: %v %s", id, err, r.Raw)
				}
			}
		}(i)
	}
	wg.Wait()
	errs.report(t)
	p.kill() // immediately: everything acknowledged must already be durable
	p = startFilePair(t, invDir, ordDir)
	paid := 0
	for _, r := range out {
		o := call(t, "GET", p.OrderURL+"/api/v2/orders/"+r.id, nil)
		want := "pending_payment"
		if r.paid {
			want = "paid"
			paid++
		}
		if o.Status != 200 || str(o.Body["status"]) != want {
			t.Fatalf("after SIGKILL+restart order %s: want %s, got %d %s", r.id, want, o.Status, o.Raw)
		}
	}
	pen1 := stockAt(t, p.InvURL, "PEN-GEL-05")
	if pen1.OnHand != pen0.OnHand-int64(3*paid) || pen1.Reserved != pen0.Reserved+int64(3*(n-paid)) {
		t.Fatalf("stock after SIGKILL+restart: %+v -> %+v (paid %d of %d)", pen0, pen1, paid, n)
	}
}

func TestP04_StateFilesAreAlwaysCompleteJSON(t *testing.T) {
	invDir, ordDir := t.TempDir(), t.TempDir()
	p := startFilePair(t, invDir, ordDir)
	// grow the files first so a non-atomic rewrite has a wide window
	var wg sync.WaitGroup
	var errs errList
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 25; i++ {
				if _, err := do("POST", p.OrderURL+"/api/v2/orders", map[string]any{"customer_id": newCustomer(),
					"lines": []ln{{"NTB-A5-DOT", 1}, {"PEN-GEL-05", 2}, {"STK-KRF-10", 3}, {"TEA-LJ-100", 1}}}); err != nil {
					errs.add("%v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
	errs.report(t)
	var stop atomic.Bool
	var reads, bad atomic.Int64
	var badMsg atomic.Value
	var rg sync.WaitGroup
	for _, dir := range []string{ordDir, invDir} {
		for k := 0; k < 2; k++ {
			rg.Add(1)
			go func(dir string) {
				defer rg.Done()
				for !stop.Load() {
					for _, f := range jsonFiles(dir) {
						b, err := os.ReadFile(f)
						if err != nil {
							continue // renamed away between glob and read
						}
						reads.Add(1)
						if !json.Valid(b) {
							bad.Add(1)
							badMsg.Store(fmt.Sprintf("%s: %d bytes, not valid JSON", filepath.Base(f), len(b)))
						}
					}
				}
			}(dir)
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(deadline) {
				r, err := do("POST", p.OrderURL+"/api/v2/orders", map[string]any{"customer_id": newCustomer(), "lines": []ln{{"PEN-GEL-05", 1}}})
				if err == nil && r.Status == 201 {
					_, err = do("POST", p.OrderURL+"/api/v2/orders/"+str(r.Body["id"])+"/pay", nil)
				}
				if err != nil {
					errs.add("%v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
	stop.Store(true)
	rg.Wait()
	errs.report(t)
	if bad.Load() > 0 {
		t.Fatalf("%d of %d reads saw an incomplete state file (e.g. %v): writes must be atomic (temp file + rename)", bad.Load(), reads.Load(), badMsg.Load())
	}
	if reads.Load() < 50 {
		t.Fatalf("only %d reads of *.json state files in DATA_DIR; STORE=file must keep its state there", reads.Load())
	}
	t.Logf("%d reads, all complete JSON", reads.Load())
}

func TestP05_StrayTmpFilesAreIgnored(t *testing.T) {
	invDir, ordDir := t.TempDir(), t.TempDir()
	p := startFilePair(t, invDir, ordDir)
	o := v2Create(t, p.OrderURL, newCustomer(), ln{"TEA-LJ-100", 1})
	before := getJSON(t, p.OrderURL+"/api/v2/orders/"+str(o["id"]))
	items := getJSON(t, p.InvURL+"/items")
	p.kill()
	// what an interrupted write could leave behind
	for _, dir := range []string{ordDir, invDir} {
		for _, name := range []string{"orders.json.tmp", "inventory-state.json.tmp", "state.json.123456.tmp", "x.tmp"} {
			os.WriteFile(filepath.Join(dir, name), []byte(`{"orders":[{"id":"SM-0`), 0o644)
		}
	}
	p = startFilePair(t, invDir, ordDir)
	if after := getJSON(t, p.OrderURL+"/api/v2/orders/"+str(o["id"])); !reflect.DeepEqual(before, after) {
		t.Fatalf("order changed: %v -> %v", before, after)
	}
	if got := getJSON(t, p.InvURL+"/items"); !reflect.DeepEqual(items, got) {
		t.Fatalf("stock changed: %v -> %v", items, got)
	}
	o2 := v2Create(t, p.OrderURL, newCustomer(), ln{"TEA-LJ-100", 1})
	if idNum(str(o2["id"])) <= idNum(str(o["id"])) {
		t.Fatalf("new id %v after %v", o2["id"], o["id"])
	}
}

func corruptAll(t *testing.T, dir string) {
	t.Helper()
	fs := jsonFiles(dir)
	if len(fs) == 0 {
		t.Fatalf("no *.json state files in %s", filepath.Base(dir))
	}
	sort.Strings(fs)
	for _, f := range fs {
		b, _ := os.ReadFile(f)
		os.WriteFile(f, b[:len(b)/2], 0o644)
	}
}

func TestP06_BadConfigOrCorruptStateRefusesToStart(t *testing.T) {
	for _, name := range []string{"order-svc", "inventory-svc"} {
		expectExit(t, name, "STORE=bogus")
		expectExit(t, name, "STORE=file", "DATA_DIR=")
	}
	invDir, ordDir := t.TempDir(), t.TempDir()
	p := startFilePair(t, invDir, ordDir)
	for i := 0; i < 3; i++ {
		v2Create(t, p.OrderURL, newCustomer(), ln{"CUP-CEL-2P", 1})
	}
	p.kill()
	ordCopy, invCopy := t.TempDir(), t.TempDir()
	copyDir(t, ordDir, ordCopy)
	copyDir(t, invDir, invCopy)
	corruptAll(t, ordDir)
	expectExit(t, "order-svc", "STORE=file", "DATA_DIR="+ordDir)
	corruptAll(t, invCopy)
	expectExit(t, "inventory-svc", "STORE=file", "DATA_DIR="+invCopy)
	// the untouched copies still start fine
	p = startFilePair(t, invDir, ordCopy)
	if l := getJSON(t, p.OrderURL+"/api/v2/orders"); len(arr(l["orders"])) != 3 {
		t.Fatalf("want 3 orders from the intact copy: %v", l)
	}
}

func copyDir(t *testing.T, from, to string) {
	t.Helper()
	ents, _ := os.ReadDir(from)
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(from, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(to, e.Name()), b, 0o644)
	}
}
