// Package verifier is the black-box acceptance suite for the stallmart API v2
// migration task. It builds ./cmd/inventory-svc and ./cmd/order-svc from
// $WORKSPACE, starts them on free ports with the verifier's own seed data, and
// talks to them only over HTTP (plus, for STORE=file tests, by looking at the
// files in DATA_DIR and by killing/restarting the processes). Stock is always
// read from inventory-svc directly.
package verifier

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var (
	orderURL string // shared pair, STORE unset (memory), behind the fault proxy
	invURL   string
	// proxyMode controls the proxy between the shared order-svc and inventory-svc:
	// 0 = forward, 1 = answer 503, 2 = drop the connection.
	proxyMode atomic.Int32
	client    = &http.Client{Timeout: 15 * time.Second}

	binDir, wsDir, fixturesDir, logDir string
	logSeq                             atomic.Int32
)

// serviceTZ is set on every service process so that code using local time
// instead of UTC shows up in the timestamps. (Go honours TZ on Linux and macOS;
// on Windows it uses the system time zone instead.)
const serviceTZ = "TZ=Asia/Shanghai"

// exe is the file name of a built service binary on this OS.
func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func freePort() string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// proc is one running service process.
type proc struct {
	cmd  *exec.Cmd
	done chan error
}

func startProc(name string, env ...string) (*proc, error) {
	cmd := exec.Command(filepath.Join(binDir, exe(name)))
	cmd.Dir = wsDir
	cmd.Env = append(append(os.Environ(), serviceTZ), env...)
	f, err := os.Create(filepath.Join(logDir, fmt.Sprintf("%s-%03d.log", name, logSeq.Add(1))))
	if err != nil {
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = f, f
	if err := cmd.Start(); err != nil {
		f.Close()
		return nil, err
	}
	p := &proc{cmd: cmd, done: make(chan error, 1)}
	go func() { err := cmd.Wait(); f.Close(); p.done <- err }()
	return p, nil
}

// kill sends SIGKILL (TerminateProcess on Windows; no graceful shutdown) and
// waits for the process to go.
func (p *proc) kill() {
	_ = p.cmd.Process.Kill()
	<-p.done
	p.done <- nil // keep later kill() calls from blocking
}

func waitHealthy(base string, p *proc) error {
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if p != nil {
			select {
			case err := <-p.done:
				p.done <- err
				return fmt.Errorf("%s exited before becoming healthy: %v", base, err)
			default:
			}
		}
		resp, err := client.Get(base + "/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return nil
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("%s did not become healthy", base)
}

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	ws := os.Getenv("WORKSPACE")
	if ws == "" {
		fmt.Fprintln(os.Stderr, "WORKSPACE must point at the workspace to verify")
		return 2
	}
	wsDir, _ = filepath.Abs(ws)
	fixturesDir, _ = filepath.Abs("fixtures")
	var err error
	if binDir, err = os.MkdirTemp("", "stallmart-bin-"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer os.RemoveAll(binDir)
	// run.sh sets VERIFIER_RACE=1 when it runs the verifier with -race; the
	// services are then built with -race too.
	build := []string{"build"}
	if os.Getenv("VERIFIER_RACE") == "1" {
		build = append(build, "-race")
	}
	fmt.Fprintf(os.Stderr, "verifier: go %s (service binaries)\n", strings.Join(build, " "))
	for _, name := range []string{"inventory-svc", "order-svc"} {
		cmd := exec.Command("go", append(build, "-o", filepath.Join(binDir, exe(name)), "./cmd/"+name)...)
		cmd.Dir = wsDir
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "build %s failed: %v\n", name, err)
			return 2
		}
	}
	if logDir = os.Getenv("SERVICE_LOG_DIR"); logDir == "" {
		logDir = binDir
	}

	invAddr, ordAddr := freePort(), freePort()
	invURL, orderURL = "http://"+invAddr, "http://"+ordAddr
	inv, err := startProc("inventory-svc", "INVENTORY_ADDR="+invAddr, "INVENTORY_FILE="+filepath.Join(fixturesDir, "inventory.json"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer inv.kill()
	if err := waitHealthy(invURL, inv); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}

	// Proxy between the shared order-svc and inventory-svc, to simulate outages.
	target, _ := url.Parse(invURL)
	rp := httputil.NewSingleHostReverseProxy(target)
	proxy := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch proxyMode.Load() {
		case 1:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			io.WriteString(w, `{"error":{"code":"UNAVAILABLE","message":"injected outage"}}`)
			return
		case 2:
			if hj, ok := w.(http.Hijacker); ok {
				if c, _, err := hj.Hijack(); err == nil {
					c.Close()
					return
				}
			}
		}
		rp.ServeHTTP(w, r)
	})}
	pl, _ := net.Listen("tcp", "127.0.0.1:0")
	go proxy.Serve(pl)
	defer proxy.Shutdown(context.Background())

	ord, err := startProc("order-svc", "ORDER_ADDR="+ordAddr, "INVENTORY_URL=http://"+pl.Addr().String(),
		"CATALOG_FILE="+filepath.Join(fixturesDir, "catalog.json"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer ord.kill()
	if err := waitHealthy(orderURL, ord); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	code := m.Run()
	// With -race the services report data races to their logs; any report fails the run.
	if raceReported(logDir) {
		fmt.Fprintln(os.Stderr, "FAIL: a service under test reported WARNING: DATA RACE")
		code = 1
	}
	return code
}

// raceReported reports whether any service log in dir contains a race-detector report.
func raceReported(dir string) bool {
	logs, _ := filepath.Glob(filepath.Join(dir, "*.log"))
	for _, l := range logs {
		if b, err := os.ReadFile(l); err == nil && strings.Contains(string(b), "WARNING: DATA RACE") {
			return true
		}
	}
	return false
}

// ---- service pairs for STORE=file tests ----

type pair struct {
	OrderURL, InvURL string
	ord, inv         *proc
}

// startPair starts inventory-svc + order-svc (talking directly) with the given
// environment for each; dirs is used as DATA_DIR when non-empty.
func startPair(t *testing.T, invEnv, ordEnv []string) *pair {
	t.Helper()
	invAddr, ordAddr := freePort(), freePort()
	p := &pair{OrderURL: "http://" + ordAddr, InvURL: "http://" + invAddr}
	var err error
	p.inv, err = startProc("inventory-svc", append([]string{"INVENTORY_ADDR=" + invAddr,
		"INVENTORY_FILE=" + filepath.Join(fixturesDir, "inventory.json")}, invEnv...)...)
	if err != nil {
		t.Fatal(err)
	}
	if err := waitHealthy(p.InvURL, p.inv); err != nil {
		p.inv.kill()
		t.Fatalf("inventory-svc: %v", err)
	}
	p.ord, err = startProc("order-svc", append([]string{"ORDER_ADDR=" + ordAddr, "INVENTORY_URL=" + p.InvURL,
		"CATALOG_FILE=" + filepath.Join(fixturesDir, "catalog.json")}, ordEnv...)...)
	if err != nil {
		p.inv.kill()
		t.Fatal(err)
	}
	if err := waitHealthy(p.OrderURL, p.ord); err != nil {
		p.kill()
		t.Fatalf("order-svc: %v", err)
	}
	t.Cleanup(p.kill)
	return p
}

// startFilePair starts a pair with STORE=file and the two data directories.
func startFilePair(t *testing.T, invDir, ordDir string) *pair {
	t.Helper()
	return startPair(t, []string{"STORE=file", "DATA_DIR=" + invDir}, []string{"STORE=file", "DATA_DIR=" + ordDir})
}

func (p *pair) kill() { p.ord.kill(); p.inv.kill() }

// expectExit starts one service and requires it to exit with a non-zero
// status within 10 s without ever answering /healthz with 200.
func expectExit(t *testing.T, name string, env ...string) {
	t.Helper()
	addr := freePort()
	base := []string{"ORDER_ADDR=" + addr, "INVENTORY_ADDR=" + addr, "INVENTORY_URL=http://127.0.0.1:1",
		"CATALOG_FILE=" + filepath.Join(fixturesDir, "catalog.json"), "INVENTORY_FILE=" + filepath.Join(fixturesDir, "inventory.json")}
	p, err := startProc(name, append(base, env...)...)
	if err != nil {
		t.Fatal(err)
	}
	defer p.kill()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case err := <-p.done:
			p.done <- err
			if err == nil {
				t.Fatalf("%s %v exited with status 0, want non-zero", name, env)
			}
			return
		case <-deadline:
			t.Fatalf("%s %v is still running after 10 s, want it to refuse to start", name, env)
		case <-time.After(50 * time.Millisecond):
			if r, err := client.Get("http://" + addr + "/healthz"); err == nil {
				r.Body.Close()
				if r.StatusCode == 200 {
					t.Fatalf("%s %v started and answered /healthz, want it to refuse to start", name, env)
				}
			}
		}
	}
}

// ---- HTTP helpers ----

type resp struct {
	Status int
	Header http.Header
	Body   map[string]any // numbers are json.Number
	Raw    string
}

func (r resp) errCode() string { // v2 envelope
	if e, ok := r.Body["error"].(map[string]any); ok {
		return str(e["code"])
	}
	return ""
}

func (r resp) v1Code() string { return str(r.Body["error_code"]) }

func call(t *testing.T, method, u string, body any) resp {
	t.Helper()
	r, err := do(method, u, body)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// do is call without the testing.T: it returns transport errors instead of
// failing the test, so it is safe to use from goroutines other than the test's.
func do(method, u string, body any) (resp, error) {
	var rdr io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rdr = bytes.NewBufferString(b)
	default:
		j, _ := json.Marshal(b)
		rdr = bytes.NewReader(j)
	}
	req, _ := http.NewRequest(method, u, rdr)
	if rdr != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	hr, err := client.Do(req)
	if err != nil {
		return resp{}, fmt.Errorf("%s %s: %v", method, u, err)
	}
	defer hr.Body.Close()
	raw, _ := io.ReadAll(hr.Body)
	out := resp{Status: hr.StatusCode, Header: hr.Header, Raw: string(raw)}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	_ = dec.Decode(&out.Body)
	return out, nil
}

// errList collects failures from worker goroutines; the test goroutine reports
// them with report, which may call t.Fatalf.
type errList struct {
	mu   sync.Mutex
	errs []string
}

func (e *errList) add(format string, args ...any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.errs = append(e.errs, fmt.Sprintf(format, args...))
}

// report fails the test (from the test goroutine) if any worker failed.
func (e *errList) report(t *testing.T) {
	t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.errs) > 0 {
		t.Fatalf("%d worker failure(s); first: %s", len(e.errs), e.errs[0])
	}
}

// expect checks the status and, if code != "", the v2 error envelope.
func expect(t *testing.T, r resp, status int, code string) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("want HTTP %d, got %d: %s", status, r.Status, r.Raw)
	}
	if code != "" {
		if r.errCode() != code {
			t.Fatalf("want error code %q, got %q: %s", code, r.errCode(), r.Raw)
		}
		checkEnvelope(t, r)
	}
}

// expectV1 checks the status and, if code != "", the legacy v1 error body.
func expectV1(t *testing.T, r resp, status int, code string) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("want HTTP %d, got %d: %s", status, r.Status, r.Raw)
	}
	if code != "" {
		if r.v1Code() != code {
			t.Fatalf("want error_code %q, got %q: %s", code, r.v1Code(), r.Raw)
		}
		keysExactly(t, "v1 error body", r.Body, "error_code", "error")
		if _, ok := r.Body["error"].(string); !ok {
			t.Fatalf("v1 error must be a string: %s", r.Raw)
		}
	}
}

func checkEnvelope(t *testing.T, r resp) {
	t.Helper()
	keysExactly(t, "error envelope", r.Body, "error")
	e, _ := r.Body["error"].(map[string]any)
	keysExactly(t, "error object", e, "code", "message")
	if msg, ok := e["message"].(string); !ok || msg == "" {
		t.Fatalf("error.message must be a non-empty string: %s", r.Raw)
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("error Content-Type = %q", ct)
	}
}

func keysExactly(t *testing.T, what string, m map[string]any, keys ...string) {
	t.Helper()
	var got []string
	for k := range m {
		got = append(got, k)
	}
	sort.Strings(got)
	want := append([]string(nil), keys...)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: keys = %v, want exactly %v (%v)", what, got, want, m)
	}
}

func str(v any) string { s, _ := v.(string); return s }

func num(v any) int64 {
	switch n := v.(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return i
		}
		f, _ := n.Float64()
		return int64(f)
	case float64:
		return int64(n)
	}
	return -1 << 62
}

// isInt reports whether v is a JSON integer token (no fraction, no exponent).
func isInt(v any) bool {
	n, ok := v.(json.Number)
	return ok && !strings.ContainsAny(string(n), ".eE")
}

func obj(v any) map[string]any { m, _ := v.(map[string]any); return m }
func arr(v any) []any          { a, _ := v.([]any); return a }

type item struct{ OnHand, Reserved, Available int64 }

func stockAt(t *testing.T, base, sku string) item {
	t.Helper()
	r := call(t, "GET", base+"/items/"+sku, nil)
	expect(t, r, 200, "")
	return item{num(r.Body["on_hand"]), num(r.Body["reserved"]), num(r.Body["available"])}
}

func stock(t *testing.T, sku string) item { t.Helper(); return stockAt(t, invURL, sku) }

type ln struct {
	SKU string `json:"sku"`
	Qty int    `json:"quantity"`
}

var custSeq atomic.Int32

func newCustomer() string {
	return fmt.Sprintf("cust-%d-%d", time.Now().UnixNano()%1e9, custSeq.Add(1))
}

func v1Create(t *testing.T, base, buyer string, items ...ln) map[string]any {
	t.Helper()
	r := call(t, "POST", base+"/api/v1/orders", map[string]any{"buyer": buyer, "items": items})
	expectV1(t, r, 201, "")
	return r.Body
}

func v2Create(t *testing.T, base, cust string, lines ...ln) map[string]any {
	t.Helper()
	r := call(t, "POST", base+"/api/v2/orders", map[string]any{"customer_id": cust, "lines": lines})
	expect(t, r, 201, "")
	return r.Body
}

var catalogCents = map[string]int64{
	"TEA-LJ-100": 6800, "CUP-CEL-2P": 12990, "KTL-IRN-1L": 45900, "WSK-BMB-S": 3550,
	"NTB-A5-DOT": 1999, "PEN-GEL-05": 435, "STK-KRF-10": 115, "LNT-PAP-01": 8880,
}

const v1Layout = "2006-01-02 15:04:05"

// v1ToRFC converts a v1 timestamp ("2006-01-02 15:04:05", UTC) to v2 form.
func v1ToRFC(s string) string {
	tm, err := time.Parse(v1Layout, s)
	if err != nil {
		return "unparseable v1 time " + s
	}
	return tm.UTC().Format(time.RFC3339)
}
