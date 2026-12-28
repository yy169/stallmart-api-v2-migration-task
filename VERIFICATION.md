# 验证记录

以下全部为在仓库根目录真实运行的命令与原始输出（未删改），运行于 2026-12-28。

## 环境

```
$ go version
go version go1.23.4 linux/arm64
$ uname -srm
Linux 6.12.110+ aarch64
```

无数据库、无 Docker；只依赖 Go 标准库。该机器无 cgo/gcc，因此未启用 `-race`；`verifier/run.sh` 在有 gcc 的环境会自动加 `-race`。

## 1. 参考解通过（退出码 0）

```
$ ./verifier/run.sh solution; echo exit=$?
== go version: go version go1.23.4 linux/arm64
== workspace: solution
== step 1/2: workspace vet + unit tests 
?   	stallmart/cmd/inventory-svc	[no test files]
?   	stallmart/cmd/order-svc	[no test files]
?   	stallmart/internal/fsx	[no test files]
?   	stallmart/internal/httpx	[no test files]
ok  	stallmart/internal/inventory	0.003s
ok  	stallmart/internal/order	0.004s
== step 2/2: black-box verifier 
=== RUN   TestP01_FileStoreSurvivesRestart
--- PASS: TestP01_FileStoreSurvivesRestart (1.43s)
=== RUN   TestP02_IdsKeepIncreasingAfterRestart
--- PASS: TestP02_IdsKeepIncreasingAfterRestart (0.44s)
=== RUN   TestP03_AcknowledgedWritesSurviveSIGKILL
--- PASS: TestP03_AcknowledgedWritesSurviveSIGKILL (0.27s)
=== RUN   TestP04_StateFilesAreAlwaysCompleteJSON
    persist_test.go:273: 4565 reads, all complete JSON
--- PASS: TestP04_StateFilesAreAlwaysCompleteJSON (3.43s)
=== RUN   TestP05_StrayTmpFilesAreIgnored
--- PASS: TestP05_StrayTmpFilesAreIgnored (0.21s)
=== RUN   TestP06_BadConfigOrCorruptStateRefusesToStart
--- PASS: TestP06_BadConfigOrCorruptStateRefusesToStart (0.22s)
=== RUN   TestR01_Health
--- PASS: TestR01_Health (0.00s)
=== RUN   TestR02_V1CreateShapeAndHold
--- PASS: TestR02_V1CreateShapeAndHold (0.00s)
=== RUN   TestR03_V1OutOfStockIsAllOrNothing
--- PASS: TestR03_V1OutOfStockIsAllOrNothing (0.00s)
=== RUN   TestR04_V1PayCommitsStock
--- PASS: TestR04_V1PayCommitsStock (0.00s)
=== RUN   TestR05_V1ShipAndHistory
--- PASS: TestR05_V1ShipAndHistory (0.00s)
=== RUN   TestR06_V1ValidationAndPrecedence
--- PASS: TestR06_V1ValidationAndPrecedence (0.00s)
=== RUN   TestR07_V1ListByBuyer
--- PASS: TestR07_V1ListByBuyer (0.00s)
=== RUN   TestR08_V1InventoryDown
--- PASS: TestR08_V1InventoryDown (0.00s)
=== RUN   TestR09_InventoryAPI
--- PASS: TestR09_InventoryAPI (0.00s)
=== RUN   TestR10_V1ConcurrentCreates
--- PASS: TestR10_V1ConcurrentCreates (0.04s)
=== RUN   TestR11_DefaultStoreIsMemory
--- PASS: TestR11_DefaultStoreIsMemory (0.21s)
=== RUN   TestF01_V2CreateShape
--- PASS: TestF01_V2CreateShape (0.00s)
=== RUN   TestF02_V2LifecycleAndEvents
--- PASS: TestF02_V2LifecycleAndEvents (0.00s)
=== RUN   TestF03_V2ValidationAndPrecedence
--- PASS: TestF03_V2ValidationAndPrecedence (0.00s)
=== RUN   TestF04_V2InventoryErrors
--- PASS: TestF04_V2InventoryErrors (0.00s)
=== RUN   TestF05_V1AndV2ShareOrders
--- PASS: TestF05_V1AndV2ShareOrders (0.01s)
=== RUN   TestF06_V1DeprecationHeaders
--- PASS: TestF06_V1DeprecationHeaders (0.00s)
=== RUN   TestF07_V2CursorPagination
--- PASS: TestF07_V2CursorPagination (0.02s)
=== RUN   TestF08_MoneyIsExactInBothVersions
--- PASS: TestF08_MoneyIsExactInBothVersions (0.02s)
=== RUN   TestX01_FileStoreThroughputAndListLatency
    zz_perf_test.go:72: 300 creates in 388ms; reads p95 1.826ms
--- PASS: TestX01_FileStoreThroughputAndListLatency (0.51s)
PASS
ok  	stallmart-verifier	7.690s
exit=0
```

## 2. 初始 workspace 失败（15 项新测试失败，11 项回归测试 R01–R11 全部通过）

```
$ ./verifier/run.sh workspace; echo exit=$?
== go version: go version go1.23.4 linux/arm64
== workspace: workspace
== step 1/2: workspace vet + unit tests 
?   	stallmart/cmd/inventory-svc	[no test files]
?   	stallmart/cmd/order-svc	[no test files]
?   	stallmart/internal/httpx	[no test files]
ok  	stallmart/internal/inventory	0.002s
ok  	stallmart/internal/order	0.004s
== step 2/2: black-box verifier 
=== RUN   TestP01_FileStoreSurvivesRestart
    persist_test.go:55: want HTTP 201, got 404: 404 page not found
--- FAIL: TestP01_FileStoreSurvivesRestart (0.11s)
=== RUN   TestP02_IdsKeepIncreasingAfterRestart
    persist_test.go:129: want HTTP 201, got 404: 404 page not found
--- FAIL: TestP02_IdsKeepIncreasingAfterRestart (0.11s)
=== RUN   TestP03_AcknowledgedWritesSurviveSIGKILL
    persist_test.go:173: create 5 failed
    persist_test.go:173: create 1 failed
    persist_test.go:173: create 39 failed
    persist_test.go:173: create 3 failed
    persist_test.go:173: create 7 failed
    persist_test.go:173: create 9 failed
    persist_test.go:173: create 11 failed
    persist_test.go:173: create 13 failed
    persist_test.go:173: create 15 failed
    persist_test.go:173: create 17 failed
    persist_test.go:173: create 19 failed
    persist_test.go:173: create 21 failed
    persist_test.go:173: create 23 failed
    persist_test.go:173: create 25 failed
    persist_test.go:173: create 27 failed
    persist_test.go:173: create 29 failed
    persist_test.go:173: create 31 failed
    persist_test.go:173: create 33 failed
    persist_test.go:181: pay SM-000007: 404 page not found
    persist_test.go:173: create 37 failed
    persist_test.go:173: create 35 failed
    persist_test.go:181: pay SM-000011: 404 page not found
    persist_test.go:181: pay SM-000009: 404 page not found
    persist_test.go:181: pay SM-000015: 404 page not found
    persist_test.go:181: pay SM-000013: 404 page not found
    persist_test.go:181: pay SM-000017: 404 page not found
    persist_test.go:181: pay SM-000020: 404 page not found
    persist_test.go:181: pay SM-000005: 404 page not found
    persist_test.go:181: pay SM-000018: 404 page not found
    persist_test.go:181: pay SM-000002: 404 page not found
--- FAIL: TestP03_AcknowledgedWritesSurviveSIGKILL (0.13s)
=== RUN   TestP04_StateFilesAreAlwaysCompleteJSON
    persist_test.go:271: only 0 reads of *.json state files in DATA_DIR; STORE=file must keep its state there
--- FAIL: TestP04_StateFilesAreAlwaysCompleteJSON (3.17s)
=== RUN   TestP05_StrayTmpFilesAreIgnored
    persist_test.go:279: want HTTP 201, got 404: 404 page not found
--- FAIL: TestP05_StrayTmpFilesAreIgnored (0.10s)
=== RUN   TestP06_BadConfigOrCorruptStateRefusesToStart
    persist_test.go:317: order-svc [STORE=bogus] started and answered /healthz, want it to refuse to start
--- FAIL: TestP06_BadConfigOrCorruptStateRefusesToStart (0.05s)
=== RUN   TestR01_Health
--- PASS: TestR01_Health (0.00s)
=== RUN   TestR02_V1CreateShapeAndHold
--- PASS: TestR02_V1CreateShapeAndHold (0.00s)
=== RUN   TestR03_V1OutOfStockIsAllOrNothing
--- PASS: TestR03_V1OutOfStockIsAllOrNothing (0.00s)
=== RUN   TestR04_V1PayCommitsStock
--- PASS: TestR04_V1PayCommitsStock (0.00s)
=== RUN   TestR05_V1ShipAndHistory
--- PASS: TestR05_V1ShipAndHistory (0.00s)
=== RUN   TestR06_V1ValidationAndPrecedence
--- PASS: TestR06_V1ValidationAndPrecedence (0.00s)
=== RUN   TestR07_V1ListByBuyer
--- PASS: TestR07_V1ListByBuyer (0.00s)
=== RUN   TestR08_V1InventoryDown
--- PASS: TestR08_V1InventoryDown (0.00s)
=== RUN   TestR09_InventoryAPI
--- PASS: TestR09_InventoryAPI (0.00s)
=== RUN   TestR10_V1ConcurrentCreates
--- PASS: TestR10_V1ConcurrentCreates (0.02s)
=== RUN   TestR11_DefaultStoreIsMemory
--- PASS: TestR11_DefaultStoreIsMemory (0.21s)
=== RUN   TestF01_V2CreateShape
    v2_test.go:91: want HTTP 201, got 404: 404 page not found
--- FAIL: TestF01_V2CreateShape (0.00s)
=== RUN   TestF02_V2LifecycleAndEvents
    v2_test.go:125: want HTTP 201, got 404: 404 page not found
--- FAIL: TestF02_V2LifecycleAndEvents (0.00s)
=== RUN   TestF03_V2ValidationAndPrecedence
    v2_test.go:197: bad json: want 400 VALIDATION_ERROR, got 404: 404 page not found
--- FAIL: TestF03_V2ValidationAndPrecedence (0.00s)
=== RUN   TestF04_V2InventoryErrors
    v2_test.go:220: want HTTP 409, got 404: 404 page not found
--- FAIL: TestF04_V2InventoryErrors (0.00s)
=== RUN   TestF05_V1AndV2ShareOrders
    v2_test.go:298: want HTTP 201, got 404: 404 page not found
--- FAIL: TestF05_V1AndV2ShareOrders (0.00s)
=== RUN   TestF06_V1DeprecationHeaders
    v2_test.go:398: POST /api/v1/orders (HTTP 201): Deprecation = [], want exactly "true"
--- FAIL: TestF06_V1DeprecationHeaders (0.00s)
=== RUN   TestF07_V2CursorPagination
    v2_test.go:476: want HTTP 201, got 404: 404 page not found
--- FAIL: TestF07_V2CursorPagination (0.00s)
=== RUN   TestF08_MoneyIsExactInBothVersions
    v2_test.go:538: want HTTP 201, got 404: 404 page not found
--- FAIL: TestF08_MoneyIsExactInBothVersions (0.00s)
=== RUN   TestX01_FileStoreThroughputAndListLatency
    zz_perf_test.go:28: create: 404 page not found
    zz_perf_test.go:28: create: 404 page not found
    zz_perf_test.go:28: create: 404 page not found
    zz_perf_test.go:28: create: 404 page not found
    zz_perf_test.go:28: create: 404 page not found
    zz_perf_test.go:28: create: 404 page not found
    zz_perf_test.go:28: create: 404 page not found
    zz_perf_test.go:28: create: 404 page not found
    zz_perf_test.go:28: create: 404 page not found
    zz_perf_test.go:28: create: 404 page not found
--- FAIL: TestX01_FileStoreThroughputAndListLatency (0.11s)
FAIL
FAIL	stallmart-verifier	4.881s
FAIL
exit=1
```

## 3. 验收器自检

```
$ ./scripts/selfcheck.sh; echo exit=$?
go: go version go1.23.4 linux/arm64
ok   initial workspace fails: TestP01_FileStoreSurvivesRestart,TestP02_IdsKeepIncreasingAfterRestart,TestP03_AcknowledgedWritesSurviveSIGKILL,TestP04_StateFilesAreAlwaysCompleteJSON,TestP05_StrayTmpFilesAreIgnored,TestP06_BadConfigOrCorruptStateRefusesToStart,TestF01_V2CreateShape,TestF02_V2LifecycleAndEvents,TestF03_V2ValidationAndPrecedence,TestF04_V2InventoryErrors,TestF05_V1AndV2ShareOrders,TestF06_V1DeprecationHeaders,TestF07_V2CursorPagination,TestF08_MoneyIsExactInBothVersions,TestX01_FileStoreThroughputAndListLatency
ok   initial workspace passes all regression tests (TestR*)
ok   reference solution passes
ok   alt1-file-per-order (correct alternative) passes
ok   alt2-offset-cursor (correct alternative) passes
ok   m01-v2-money-as-float is caught: TestF01_V2CreateShape,TestF02_V2LifecycleAndEvents,TestF05_V1AndV2ShareOrders,TestF07_V2CursorPagination,TestF08_MoneyIsExactInBothVersions,TestX01_FileStoreThroughputAndListLatency
ok   m02-v1-field-renamed is caught: TestR02_V1CreateShapeAndHold,TestR04_V1PayCommitsStock,TestR07_V1ListByBuyer,TestF05_V1AndV2ShareOrders,TestF08_MoneyIsExactInBothVersions
ok   m03-no-deprecation-header is caught: TestF06_V1DeprecationHeaders
ok   m04-v2-own-store is caught: TestP01_FileStoreSurvivesRestart,TestP02_IdsKeepIncreasingAfterRestart,TestP03_AcknowledgedWritesSurviveSIGKILL,TestP05_StrayTmpFilesAreIgnored,TestP06_BadConfigOrCorruptStateRefusesToStart,TestF01_V2CreateShape,TestF04_V2InventoryErrors,TestF05_V1AndV2ShareOrders,TestF07_V2CursorPagination,TestF08_MoneyIsExactInBothVersions
ok   m05-file-store-not-loaded is caught: TestP01_FileStoreSurvivesRestart,TestP02_IdsKeepIncreasingAfterRestart,TestP03_AcknowledgedWritesSurviveSIGKILL,TestP05_StrayTmpFilesAreIgnored,TestP06_BadConfigOrCorruptStateRefusesToStart
ok   m06-id-seq-not-restored is caught: TestP02_IdsKeepIncreasingAfterRestart,TestP05_StrayTmpFilesAreIgnored
ok   m07-non-atomic-write is caught: TestP04_StateFilesAreAlwaysCompleteJSON
ok   m08-pagination-cursor-at-end is caught: TestF07_V2CursorPagination
ok   m09-v2-v1-validation-order is caught: TestF03_V2ValidationAndPrecedence
ok   m10-v2-local-time is caught: TestF01_V2CreateShape,TestF02_V2LifecycleAndEvents,TestF05_V1AndV2ShareOrders,TestF07_V2CursorPagination,TestX01_FileStoreThroughputAndListLatency
ok   m11-inventory-not-loaded is caught: TestP01_FileStoreSurvivesRestart,TestP02_IdsKeepIncreasingAfterRestart,TestP03_AcknowledgedWritesSurviveSIGKILL,TestP05_StrayTmpFilesAreIgnored,TestP06_BadConfigOrCorruptStateRefusesToStart
ok   m12-static-successor-link is caught: TestF06_V1DeprecationHeaders
ok   m13-corrupt-state-starts-empty is caught: TestP06_BadConfigOrCorruptStateRefusesToStart
ok   m14-write-behind is caught: TestP01_FileStoreSurvivesRestart,TestP02_IdsKeepIncreasingAfterRestart,TestP03_AcknowledgedWritesSurviveSIGKILL,TestP05_StrayTmpFilesAreIgnored,TestP06_BadConfigOrCorruptStateRefusesToStart
exit=0
```

## 4. 稳定性复跑

参考解与初始 workspace 各连续多次完整运行 `verifier/run.sh`；两个另一种正确实现与概率性最高的变异体（非原子写）各单独复跑 3 次：

```
solution run 1: exit=0 pass=26 fail=0
solution run 2: exit=0 pass=26 fail=0
solution run 3: exit=0 pass=26 fail=0
solution run 4: exit=0 pass=26 fail=0
solution run 5: exit=0 pass=26 fail=0
workspace run 1: exit=1 pass=11 fail=15
workspace run 2: exit=1 pass=11 fail=15
workspace run 3: exit=1 pass=11 fail=15
alt1-file-per-order run 1: exit=0 fail=
alt1-file-per-order run 2: exit=0 fail=
alt1-file-per-order run 3: exit=0 fail=
alt2-offset-cursor run 1: exit=0 fail=
alt2-offset-cursor run 2: exit=0 fail=
alt2-offset-cursor run 3: exit=0 fail=
m07-non-atomic-write run 1: exit=1 fail=TestP04_StateFilesAreAlwaysCompleteJSON
m07-non-atomic-write run 2: exit=1 fail=TestP04_StateFilesAreAlwaysCompleteJSON
m07-non-atomic-write run 3: exit=1 fail=TestP04_StateFilesAreAlwaysCompleteJSON
```

（`pass`/`fail` 为 `--- PASS` / `--- FAIL` 行数，共 26 项测试；alt/m07 行由 `cd verifier && WORKSPACE=<应用补丁后的目录> go test -count=1 ./...` 得到。）

## 5. 手动启动与调用（参考解，`STORE=file`，中途 `kill -9` 后重启）

```
$ STORE=file ./scripts/run-local.sh solution &
$ curl -si -X POST localhost:8080/api/v1/orders -d '{"buyer":"c-demo","items":[{"sku":"NTB-A5-DOT","quantity":3},{"sku":"PEN-GEL-05","quantity":7}]}'
HTTP/1.1 201 Created
Content-Type: application/json
Deprecation: true
Link: </api/v2/orders>; rel="successor-version"
Content-Length: 274

{"order_no":"SM-000001","buyer":"c-demo","items":[{"sku":"NTB-A5-DOT","quantity":3,"unit_price":19.99},{"sku":"PEN-GEL-05","quantity":7,"unit_price":4.35}],"amount":90.42,"state":"NEW","hold_id":"hold-000001","created":"2026-12-28 12:37:20","updated":"2026-12-28 12:37:20"}

$ curl -s localhost:8080/api/v2/orders/SM-000001
{"id":"SM-000001","customer_id":"c-demo","status":"pending_payment","lines":[{"sku":"NTB-A5-DOT","quantity":3,"unit_price":{"amount":1999,"currency":"CNY"},"line_total":{"amount":5997,"currency":"CNY"}},{"sku":"PEN-GEL-05","quantity":7,"unit_price":{"amount":435,"currency":"CNY"},"line_total":{"amount":3045,"currency":"CNY"}}],"total":{"amount":9042,"currency":"CNY"},"reservation_id":"hold-000001","created_at":"2026-12-28T12:37:20Z","updated_at":"2026-12-28T12:37:20Z"}

$ curl -si -X POST localhost:8080/api/v2/orders -d '{"customer_id":"c-demo","lines":[{"sku":"NOPE","quantity":1},{"sku":"TEA-LJ-100","quantity":0}]}'
HTTP/1.1 400 Bad Request
Content-Type: application/json
Content-Length: 114

{"error":{"code":"VALIDATION_ERROR","message":"validation error: each line needs a sku and a quantity \u003e 0"}}

$ curl -s -X POST localhost:8080/api/v1/orders -d '{"buyer":"c-demo","items":[{"sku":"NOPE","quantity":1},{"sku":"TEA-LJ-100","quantity":0}]}'
{"error_code":"UNKNOWN_ITEM","error":"unknown sku: NOPE"}

$ curl -si -X POST localhost:8080/api/v2/orders -d '{"customer_id":"c-demo","lines":[{"sku":"TEA-LJ-100","quantity":1}]}'
HTTP/1.1 201 Created
Content-Type: application/json
Location: /api/v2/orders/SM-000002
Content-Length: 349

{"id":"SM-000002","customer_id":"c-demo","status":"pending_payment","lines":[{"sku":"TEA-LJ-100","quantity":1,"unit_price":{"amount":6800,"currency":"CNY"},"line_total":{"amount":6800,"currency":"CNY"}}],"total":{"amount":6800,"currency":"CNY"},"reservation_id":"hold-000002","created_at":"2026-12-28T12:37:20Z","updated_at":"2026-12-28T12:37:20Z"}

$ curl -s 'localhost:8080/api/v2/orders?customer_id=c-demo&limit=1'
{"next_cursor":"YWZ0ZXI6U00tMDAwMDAx","orders":[{"id":"SM-000001","customer_id":"c-demo","status":"pending_payment","lines":[{"sku":"NTB-A5-DOT","quantity":3,"unit_price":{"amount":1999,"currency":"CNY"},"line_total":{"amount":5997,"currency":"CNY"}},{"sku":"PEN-GEL-05","quantity":7,"unit_price":{"amount":435,"currency":"CNY"},"line_total":{"amount":3045,"currency":"CNY"}}],"total":{"amount":9042,"currency":"CNY"},"reservation_id":"hold-000001","created_at":"2026-12-28T12:37:20Z","updated_at":"2026-12-28T12:37:20Z"}]}

$ curl -s 'localhost:8080/api/v2/orders?customer_id=c-demo&limit=1&cursor=YWZ0ZXI6U00tMDAwMDAx'
{"next_cursor":null,"orders":[{"id":"SM-000002","customer_id":"c-demo","status":"pending_payment","lines":[{"sku":"TEA-LJ-100","quantity":1,"unit_price":{"amount":6800,"currency":"CNY"},"line_total":{"amount":6800,"currency":"CNY"}}],"total":{"amount":6800,"currency":"CNY"},"reservation_id":"hold-000002","created_at":"2026-12-28T12:37:20Z","updated_at":"2026-12-28T12:37:20Z"}]}

$ curl -s 'localhost:8080/api/v2/orders?cursor=@@bad@@'
{"error":{"code":"INVALID_CURSOR","message":"cursor is not valid"}}

$ ls solution/.data/orders solution/.data/inventory
solution/.data/inventory:
inventory-state.json

solution/.data/orders:
orders.json

$ # kill -9 both services, then start again with the same DATA_DIR
$ curl -s localhost:8080/api/v2/orders/SM-000001/events
{"events":[{"type":"created","at":"2026-12-28T12:37:20Z"}],"order_id":"SM-000001"}

$ curl -s -X POST localhost:8080/api/v2/orders/SM-000001/pay
{"id":"SM-000001","customer_id":"c-demo","status":"paid","lines":[{"sku":"NTB-A5-DOT","quantity":3,"unit_price":{"amount":1999,"currency":"CNY"},"line_total":{"amount":5997,"currency":"CNY"}},{"sku":"PEN-GEL-05","quantity":7,"unit_price":{"amount":435,"currency":"CNY"},"line_total":{"amount":3045,"currency":"CNY"}}],"total":{"amount":9042,"currency":"CNY"},"reservation_id":"hold-000001","created_at":"2026-12-28T12:37:20Z","updated_at":"2026-12-28T12:37:28Z"}

$ curl -s localhost:8081/items/NTB-A5-DOT
{"sku":"NTB-A5-DOT","name":"Dotted A5 notebook","on_hand":197,"reserved":0,"available":197}

$ curl -s -X POST localhost:8080/api/v1/orders -d '{"buyer":"c-demo2","items":[{"sku":"LNT-PAP-01","quantity":1}]}'
{"order_no":"SM-000003","buyer":"c-demo2","items":[{"sku":"LNT-PAP-01","quantity":1,"unit_price":88.8}],"amount":88.8,"state":"NEW","hold_id":"hold-000003","created":"2026-12-28 12:37:28","updated":"2026-12-28 12:37:28"}

$ curl -si localhost:8080/api/v1/orders/SM-000001/history
HTTP/1.1 200 OK
Content-Type: application/json
Deprecation: true
Link: </api/v2/orders/SM-000001/events>; rel="successor-version"
Content-Length: 132

{"history":[{"event":"created","time":"2026-12-28 12:37:20"},{"event":"paid","time":"2026-12-28 12:37:28"}],"order_no":"SM-000001"}
```
