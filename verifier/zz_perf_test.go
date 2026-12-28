package verifier

// Performance (TestX*): generous budgets that only a pathological
// implementation (e.g. sleeping, O(n²) per request, debounce timers) misses.

import (
	"net/url"
	"sort"
	"sync"
	"testing"
	"time"
)

func TestX01_FileStoreThroughputAndListLatency(t *testing.T) {
	invDir, ordDir := t.TempDir(), t.TempDir()
	p := startFilePair(t, invDir, ordDir)
	c := newCustomer()
	const workers, per = 10, 30 // 300 orders
	start := time.Now()
	var wg sync.WaitGroup
	var errs errList
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < per; i++ {
				r, err := do("POST", p.OrderURL+"/api/v2/orders", map[string]any{"customer_id": c, "lines": []ln{{"STK-KRF-10", 1}}})
				if err != nil || r.Status != 201 {
					errs.add("create: %v %s", err, r.Raw)
					return
				}
			}
		}()
	}
	wg.Wait()
	took := time.Since(start)
	errs.report(t)
	if took > 30*time.Second {
		t.Fatalf("300 creates with STORE=file took %v, budget 30s", took)
	}
	var lat []time.Duration
	var ids []string
	cursor := ""
	for {
		q := "customer_id=" + url.QueryEscape(c) + "&limit=50"
		if cursor != "" {
			q += "&cursor=" + url.QueryEscape(cursor)
		}
		t0 := time.Now()
		pg := listV2(t, p.OrderURL, q)
		lat = append(lat, time.Since(t0))
		ids = append(ids, pg.ids...)
		if pg.next == nil {
			break
		}
		cursor = str(pg.next)
	}
	if len(ids) != workers*per {
		t.Fatalf("paged %d orders, want %d", len(ids), workers*per)
	}
	for i := 0; i < 50; i++ {
		t0 := time.Now()
		getJSON(t, p.OrderURL+"/api/v2/orders/"+ids[i*5])
		lat = append(lat, time.Since(t0))
	}
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	p95 := lat[len(lat)*95/100]
	if p95 > 500*time.Millisecond {
		t.Fatalf("read p95 = %v, budget 500ms", p95)
	}
	t.Logf("300 creates in %v; reads p95 %v", took.Round(time.Millisecond), p95.Round(time.Microsecond))
}
