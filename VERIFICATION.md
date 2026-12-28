# 验证记录

以下全部为在仓库根目录真实运行的命令与原始输出（未删改），运行于 2026-12-28，被测代码为提交 `4032874`（工作区干净，`git status --short` 为空）。本文件所在的下一个提交只修改 `VERIFICATION.md` 本身。文中路径均相对仓库根目录。

## 环境

```
$ go version
go version go1.23.4 linux/arm64
$ uname -srm
Linux 6.12.110+ aarch64
```

无数据库、无 Docker；只依赖 Go 标准库。

**未能在本机验证的部分：**

- 该机器无 cgo/gcc，所以 `-race` 未启用。有 gcc 时 `verifier/run.sh` 会给 workspace 单元测试、验收器进程加 `-race`，并通过 `VERIFIER_RACE=1` 让验收器以 `go build -race` 构建两个服务；本机只确认了该开关会把 `-race` 传给 `go build`（因缺 cgo 报 `-race requires cgo` 退出），带 race 的完整运行没有跑过。
- Windows 与 macOS 只做了交叉编译（第 6 节），**没有真实运行**。代码层面已处理：服务二进制加 `.exe`、`run-local.sh` 用 `go env GOEXE`、参考解原子写在 Windows 上跳过目录 fsync 并在目标被占用时短暂重试 rename、变异补丁不删除文件。仍可能不同、无法在此验证：Go 在 Windows 上忽略 `TZ`（用系统时区），若机器时区为 UTC，`m10-v2-local-time` 可能不被抓；`Process.Kill` 在 Windows 上是 `TerminateProcess`；P04 并发读状态文件时 Windows 的文件共享语义与 POSIX 不同（读者打开文件会让 rename 失败，参考解对此重试，验收器读失败则跳过该次读取）。

## 1. 参考解通过（退出码 0），连续 3 次

第 1 次完整输出：

```
$ ./verifier/run.sh solution; echo exit=$?
== go version: go version go1.23.4 linux/arm64
== workspace: solution
== step 1/2: workspace vet + unit tests 
?   	stallmart/cmd/inventory-svc	[no test files]
?   	stallmart/cmd/order-svc	[no test files]
?   	stallmart/internal/httpx	[no test files]
?   	stallmart/internal/fsx	[no test files]
ok  	stallmart/internal/inventory	0.007s
ok  	stallmart/internal/order	0.011s
== step 2/2: black-box verifier 
verifier: go build (service binaries)
=== RUN   TestP01_FileStoreSurvivesRestart
--- PASS: TestP01_FileStoreSurvivesRestart (1.44s)
=== RUN   TestP02_IdsKeepIncreasingAfterRestart
--- PASS: TestP02_IdsKeepIncreasingAfterRestart (0.46s)
=== RUN   TestP03_AcknowledgedWritesSurviveSIGKILL
--- PASS: TestP03_AcknowledgedWritesSurviveSIGKILL (0.27s)
=== RUN   TestP04_StateFilesAreAlwaysCompleteJSON
    persist_test.go:282: 3239 reads, all complete JSON
--- PASS: TestP04_StateFilesAreAlwaysCompleteJSON (3.70s)
=== RUN   TestP05_StrayTmpFilesAreIgnored
--- PASS: TestP05_StrayTmpFilesAreIgnored (0.24s)
=== RUN   TestP06_BadConfigOrCorruptStateRefusesToStart
--- PASS: TestP06_BadConfigOrCorruptStateRefusesToStart (0.27s)
=== RUN   TestR01_Health
--- PASS: TestR01_Health (0.00s)
=== RUN   TestR02_V1CreateShapeAndHold
--- PASS: TestR02_V1CreateShapeAndHold (0.00s)
=== RUN   TestR03_V1OutOfStockIsAllOrNothing
--- PASS: TestR03_V1OutOfStockIsAllOrNothing (0.00s)
=== RUN   TestR04_V1PayCommitsStock
--- PASS: TestR04_V1PayCommitsStock (0.01s)
=== RUN   TestR05_V1ShipAndHistory
--- PASS: TestR05_V1ShipAndHistory (0.00s)
=== RUN   TestR06_V1ValidationAndPrecedence
--- PASS: TestR06_V1ValidationAndPrecedence (0.01s)
=== RUN   TestR07_V1ListByBuyer
--- PASS: TestR07_V1ListByBuyer (0.00s)
=== RUN   TestR08_V1InventoryDown
--- PASS: TestR08_V1InventoryDown (0.01s)
=== RUN   TestR09_InventoryAPI
--- PASS: TestR09_InventoryAPI (0.00s)
=== RUN   TestR10_V1ConcurrentCreates
--- PASS: TestR10_V1ConcurrentCreates (0.03s)
=== RUN   TestR11_DefaultStoreIsMemory
--- PASS: TestR11_DefaultStoreIsMemory (0.22s)
=== RUN   TestF01_V2CreateShape
--- PASS: TestF01_V2CreateShape (0.00s)
=== RUN   TestF02_V2LifecycleAndEvents
--- PASS: TestF02_V2LifecycleAndEvents (0.00s)
=== RUN   TestF03_V2ValidationAndPrecedence
--- PASS: TestF03_V2ValidationAndPrecedence (0.00s)
=== RUN   TestF04_V2InventoryErrors
--- PASS: TestF04_V2InventoryErrors (0.01s)
=== RUN   TestF05_V1AndV2ShareOrders
--- PASS: TestF05_V1AndV2ShareOrders (0.03s)
=== RUN   TestF06_V1DeprecationHeaders
--- PASS: TestF06_V1DeprecationHeaders (0.01s)
=== RUN   TestF07_V2CursorPagination
--- PASS: TestF07_V2CursorPagination (0.07s)
=== RUN   TestF08_MoneyIsExactInBothVersions
--- PASS: TestF08_MoneyIsExactInBothVersions (0.07s)
=== RUN   TestX01_FileStoreThroughputAndListLatency
    zz_perf_test.go:71: 300 creates in 611ms; reads p95 2.564ms
--- PASS: TestX01_FileStoreThroughputAndListLatency (0.75s)
PASS
ok  	stallmart-verifier	8.844s
exit=0
```

3 次汇总（`pass`/`fail` 为 `--- PASS` / `--- FAIL` 行数，共 26 项）：

```
solution run 1: exit=0 pass=26 fail=0
solution run 2: exit=0 pass=26 fail=0
solution run 3: exit=0 pass=26 fail=0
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
ok  	stallmart/internal/inventory	0.004s
ok  	stallmart/internal/order	0.016s
== step 2/2: black-box verifier 
verifier: go build (service binaries)
=== RUN   TestP01_FileStoreSurvivesRestart
    persist_test.go:55: want HTTP 201, got 404: 404 page not found
--- FAIL: TestP01_FileStoreSurvivesRestart (0.11s)
=== RUN   TestP02_IdsKeepIncreasingAfterRestart
    persist_test.go:129: want HTTP 201, got 404: 404 page not found
--- FAIL: TestP02_IdsKeepIncreasingAfterRestart (0.11s)
=== RUN   TestP03_AcknowledgedWritesSurviveSIGKILL
    persist_test.go:188: 30 worker failure(s); first: create 35 failed: <nil> 404 page not found
--- FAIL: TestP03_AcknowledgedWritesSurviveSIGKILL (0.14s)
=== RUN   TestP04_StateFilesAreAlwaysCompleteJSON
    persist_test.go:280: only 0 reads of *.json state files in DATA_DIR; STORE=file must keep its state there
--- FAIL: TestP04_StateFilesAreAlwaysCompleteJSON (3.15s)
=== RUN   TestP05_StrayTmpFilesAreIgnored
    persist_test.go:288: want HTTP 201, got 404: 404 page not found
--- FAIL: TestP05_StrayTmpFilesAreIgnored (0.13s)
=== RUN   TestP06_BadConfigOrCorruptStateRefusesToStart
    persist_test.go:326: order-svc [STORE=bogus] started and answered /healthz, want it to refuse to start
--- FAIL: TestP06_BadConfigOrCorruptStateRefusesToStart (0.07s)
=== RUN   TestR01_Health
--- PASS: TestR01_Health (0.00s)
=== RUN   TestR02_V1CreateShapeAndHold
--- PASS: TestR02_V1CreateShapeAndHold (0.01s)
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
--- PASS: TestR08_V1InventoryDown (0.01s)
=== RUN   TestR09_InventoryAPI
--- PASS: TestR09_InventoryAPI (0.00s)
=== RUN   TestR10_V1ConcurrentCreates
--- PASS: TestR10_V1ConcurrentCreates (0.04s)
=== RUN   TestR11_DefaultStoreIsMemory
--- PASS: TestR11_DefaultStoreIsMemory (0.24s)
=== RUN   TestF01_V2CreateShape
    v2_test.go:91: want HTTP 201, got 404: 404 page not found
--- FAIL: TestF01_V2CreateShape (0.01s)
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
    v2_test.go:404: POST /api/v1/orders (HTTP 201): Deprecation = [], want exactly "true"
--- FAIL: TestF06_V1DeprecationHeaders (0.01s)
=== RUN   TestF07_V2CursorPagination
    v2_test.go:482: want HTTP 201, got 404: 404 page not found
--- FAIL: TestF07_V2CursorPagination (0.00s)
=== RUN   TestF08_MoneyIsExactInBothVersions
    v2_test.go:544: want HTTP 201, got 404: 404 page not found
--- FAIL: TestF08_MoneyIsExactInBothVersions (0.00s)
=== RUN   TestX01_FileStoreThroughputAndListLatency
    zz_perf_test.go:37: 10 worker failure(s); first: create: <nil> 404 page not found
--- FAIL: TestX01_FileStoreThroughputAndListLatency (0.12s)
FAIL
FAIL	stallmart-verifier	6.336s
FAIL
exit=1
```

汇总：`workspace: exit=1 pass=11 fail=15`

## 3. 验收器自检

`selfcheck.sh` 对每个变异体要求：补丁不删除文件、能应用、`go build ./...` 与 `go vet ./...` 通过、验收器正常构建服务，且至少一个具名测试（`Test[RFPX]NN_…`）失败；失败列表为空或出现构建错误都判 FAIL。两个 alt 另需通过自身 `go vet` 与单元测试。

```
$ ./scripts/selfcheck.sh; echo exit=$?
go: go version go1.23.4 linux/arm64
ok   initial workspace fails: TestP01_FileStoreSurvivesRestart,TestP02_IdsKeepIncreasingAfterRestart,TestP03_AcknowledgedWritesSurviveSIGKILL,TestP04_StateFilesAreAlwaysCompleteJSON,TestP05_StrayTmpFilesAreIgnored,TestP06_BadConfigOrCorruptStateRefusesToStart,TestF01_V2CreateShape,TestF02_V2LifecycleAndEvents,TestF03_V2ValidationAndPrecedence,TestF04_V2InventoryErrors,TestF05_V1AndV2ShareOrders,TestF06_V1DeprecationHeaders,TestF07_V2CursorPagination,TestF08_MoneyIsExactInBothVersions,TestX01_FileStoreThroughputAndListLatency
ok   initial workspace passes all regression tests (TestR*)
ok   reference solution passes
ok   alt1-file-per-order (correct alternative) passes vet, unit tests and verifier
ok   alt2-offset-cursor (correct alternative) passes vet, unit tests and verifier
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

另外用 3 个故意构造的坏补丁（编译失败、`go vet` 失败、删除 `_test.go`）在仓库副本里确认 selfcheck 会判失败。该副本在提交前生成，其 `scripts/selfcheck.sh` 与 `verifier/`（除 `mutants/`）和 `4032874` 逐字节相同；坏补丁未提交。以下为输出节选（只保留这三个变异体的判定行和退出码，略去打印出的编译 / vet 错误）：

```
FAIL: m90-does-not-build does not build / vet
FAIL: m91-vet-fails does not build / vet
FAIL: m92-deletes-test deletes files
exit=1
```

## 4. 稳定性复跑

概率性最高的变异体（非原子写）与两个另一种正确实现各单独复跑 3 次（`cd verifier && WORKSPACE=<应用补丁后的 solution 副本> go test -count=1 ./...`）：

```
m07-non-atomic-write run 1: exit=1 fail=TestP04_StateFilesAreAlwaysCompleteJSON
m07-non-atomic-write run 2: exit=1 fail=TestP04_StateFilesAreAlwaysCompleteJSON
m07-non-atomic-write run 3: exit=1 fail=TestP04_StateFilesAreAlwaysCompleteJSON
alt1-file-per-order run 1: exit=0 fail=
alt1-file-per-order run 2: exit=0 fail=
alt1-file-per-order run 3: exit=0 fail=
alt2-offset-cursor run 1: exit=0 fail=
alt2-offset-cursor run 2: exit=0 fail=
alt2-offset-cursor run 3: exit=0 fail=
```

## 5. `solution.patch` 可用性

```
$ cp -r workspace ../ws-copy && cp solution.patch ../
$ cd ../ws-copy && git apply -p1 --check ../solution.patch && git apply -p1 ../solution.patch; echo exit=$?
exit=0
$ diff -r . <repo>/solution; echo exit=$?
exit=0
$ cd <repo> && grep -cE "^(deleted file mode|\+\+\+ /dev/null)" solution.patch verifier/mutants/*.diff | paste -sd" " -
solution.patch:0 verifier/mutants/alt1-file-per-order.diff:0 verifier/mutants/alt2-offset-cursor.diff:0 verifier/mutants/m01-v2-money-as-float.diff:0 verifier/mutants/m02-v1-field-renamed.diff:0 verifier/mutants/m03-no-deprecation-header.diff:0 verifier/mutants/m04-v2-own-store.diff:0 verifier/mutants/m05-file-store-not-loaded.diff:0 verifier/mutants/m06-id-seq-not-restored.diff:0 verifier/mutants/m07-non-atomic-write.diff:0 verifier/mutants/m08-pagination-cursor-at-end.diff:0 verifier/mutants/m09-v2-v1-validation-order.diff:0 verifier/mutants/m10-v2-local-time.diff:0 verifier/mutants/m11-inventory-not-loaded.diff:0 verifier/mutants/m12-static-successor-link.diff:0 verifier/mutants/m13-corrupt-state-starts-empty.diff:0 verifier/mutants/m14-write-behind.diff:0
```

（在本仓库之外的 workspace 拷贝里运行；若拷贝在仓库内，需在仓库根目录用 `git apply -p1 --directory=ws-copy solution.patch`，见 README。两种方式都验证过与 `solution/` 逐字节一致。）

## 6. 交叉编译（Windows / macOS，仅编译，未运行）

```
$ for t in windows/amd64 darwin/arm64; do o=${t%/*}; a=${t#*/}
    (cd verifier && GOOS=$o GOARCH=$a go vet . && GOOS=$o GOARCH=$a go test -c -o ../vt.bin . && rm -f ../vt.bin && echo "verifier  GOOS=$o GOARCH=$a: go vet ok, go test -c ok")
    (cd solution && GOOS=$o GOARCH=$a go vet ./... && GOOS=$o GOARCH=$a go build ./... && echo "solution  GOOS=$o GOARCH=$a: go vet ok, go build ok")
  done
verifier  GOOS=windows GOARCH=amd64: go vet ok, go test -c ok
solution  GOOS=windows GOARCH=amd64: go vet ok, go build ok
verifier  GOOS=darwin GOARCH=arm64: go vet ok, go test -c ok
solution  GOOS=darwin GOARCH=arm64: go vet ok, go build ok
```

## 7. 手动启动与调用（参考解，`STORE=file`，干净环境，中途 `kill -9` 后重启）

开始前确认没有残留服务进程、8080/8081 无人监听、没有旧的 `solution/.data`；结束后停止服务，并删除了生成的 `solution/.data` 与 `solution/.bin`（二者在 `.gitignore` 中）。

```
$ git log -1 --format=%h; git status --short | wc -l
4032874
0

$ pgrep -fc '\.bin/(order|inventory)-svc'   # no stale service process
0

$ curl -s localhost:8080/healthz; curl -s localhost:8081/healthz; echo "exit=$?"   # nothing listening yet
exit=7

$ ls solution/.data 2>&1   # no state yet
ls: cannot access 'solution/.data': No such file or directory

$ STORE=file ./scripts/run-local.sh solution &

$ curl -si -X POST localhost:8080/api/v1/orders -d '{"buyer":"c-demo","items":[{"sku":"NTB-A5-DOT","quantity":3},{"sku":"PEN-GEL-05","quantity":7}]}'
HTTP/1.1 201 Created
Content-Type: application/json
Deprecation: true
Link: </api/v2/orders>; rel="successor-version"
Date: Mon, 28 Dec 2026 14:19:09 GMT
Content-Length: 274

{"order_no":"SM-000001","buyer":"c-demo","items":[{"sku":"NTB-A5-DOT","quantity":3,"unit_price":19.99},{"sku":"PEN-GEL-05","quantity":7,"unit_price":4.35}],"amount":90.42,"state":"NEW","hold_id":"hold-000001","created":"2026-12-28 14:19:09","updated":"2026-12-28 14:19:09"}


$ curl -s localhost:8080/api/v2/orders/SM-000001
{"id":"SM-000001","customer_id":"c-demo","status":"pending_payment","lines":[{"sku":"NTB-A5-DOT","quantity":3,"unit_price":{"amount":1999,"currency":"CNY"},"line_total":{"amount":5997,"currency":"CNY"}},{"sku":"PEN-GEL-05","quantity":7,"unit_price":{"amount":435,"currency":"CNY"},"line_total":{"amount":3045,"currency":"CNY"}}],"total":{"amount":9042,"currency":"CNY"},"reservation_id":"hold-000001","created_at":"2026-12-28T14:19:09Z","updated_at":"2026-12-28T14:19:09Z"}


$ curl -si -X POST localhost:8080/api/v2/orders -d '{"customer_id":"c-demo","lines":[{"sku":"NOPE","quantity":1},{"sku":"TEA-LJ-100","quantity":0}]}'
HTTP/1.1 400 Bad Request
Content-Type: application/json
Date: Mon, 28 Dec 2026 14:19:09 GMT
Content-Length: 114

{"error":{"code":"VALIDATION_ERROR","message":"validation error: each line needs a sku and a quantity \u003e 0"}}


$ curl -s -X POST localhost:8080/api/v1/orders -d '{"buyer":"c-demo","items":[{"sku":"NOPE","quantity":1},{"sku":"TEA-LJ-100","quantity":0}]}'
{"error_code":"UNKNOWN_ITEM","error":"unknown sku: NOPE"}


$ curl -si -X POST localhost:8080/api/v2/orders -d '{"customer_id":"c-demo","lines":[{"sku":"TEA-LJ-100","quantity":1}]}'
HTTP/1.1 201 Created
Content-Type: application/json
Location: /api/v2/orders/SM-000002
Date: Mon, 28 Dec 2026 14:19:09 GMT
Content-Length: 349

{"id":"SM-000002","customer_id":"c-demo","status":"pending_payment","lines":[{"sku":"TEA-LJ-100","quantity":1,"unit_price":{"amount":6800,"currency":"CNY"},"line_total":{"amount":6800,"currency":"CNY"}}],"total":{"amount":6800,"currency":"CNY"},"reservation_id":"hold-000002","created_at":"2026-12-28T14:19:09Z","updated_at":"2026-12-28T14:19:09Z"}


$ curl -s 'localhost:8080/api/v2/orders?customer_id=c-demo&limit=1'
{"next_cursor":"YWZ0ZXI6U00tMDAwMDAx","orders":[{"id":"SM-000001","customer_id":"c-demo","status":"pending_payment","lines":[{"sku":"NTB-A5-DOT","quantity":3,"unit_price":{"amount":1999,"currency":"CNY"},"line_total":{"amount":5997,"currency":"CNY"}},{"sku":"PEN-GEL-05","quantity":7,"unit_price":{"amount":435,"currency":"CNY"},"line_total":{"amount":3045,"currency":"CNY"}}],"total":{"amount":9042,"currency":"CNY"},"reservation_id":"hold-000001","created_at":"2026-12-28T14:19:09Z","updated_at":"2026-12-28T14:19:09Z"}]}


$ curl -s 'localhost:8080/api/v2/orders?customer_id=c-demo&limit=1&cursor=YWZ0ZXI6U00tMDAwMDAx'
{"next_cursor":null,"orders":[{"id":"SM-000002","customer_id":"c-demo","status":"pending_payment","lines":[{"sku":"TEA-LJ-100","quantity":1,"unit_price":{"amount":6800,"currency":"CNY"},"line_total":{"amount":6800,"currency":"CNY"}}],"total":{"amount":6800,"currency":"CNY"},"reservation_id":"hold-000002","created_at":"2026-12-28T14:19:09Z","updated_at":"2026-12-28T14:19:09Z"}]}


$ curl -s 'localhost:8080/api/v2/orders?cursor=@@bad@@'
{"error":{"code":"INVALID_CURSOR","message":"cursor is not valid"}}


$ ls solution/.data/orders solution/.data/inventory
solution/.data/inventory:
inventory-state.json

solution/.data/orders:
orders.json


$ kill -9 -- -<process group of run-local.sh>   # SIGKILL both services, no graceful shutdown
$ curl -s localhost:8080/healthz  -> exit=7 (down)

$ STORE=file ./scripts/run-local.sh solution &   # same DATA_DIR

$ curl -s localhost:8080/api/v2/orders/SM-000001/events
{"events":[{"type":"created","at":"2026-12-28T14:19:09Z"}],"order_id":"SM-000001"}


$ curl -s -X POST localhost:8080/api/v2/orders/SM-000001/pay
{"id":"SM-000001","customer_id":"c-demo","status":"paid","lines":[{"sku":"NTB-A5-DOT","quantity":3,"unit_price":{"amount":1999,"currency":"CNY"},"line_total":{"amount":5997,"currency":"CNY"}},{"sku":"PEN-GEL-05","quantity":7,"unit_price":{"amount":435,"currency":"CNY"},"line_total":{"amount":3045,"currency":"CNY"}}],"total":{"amount":9042,"currency":"CNY"},"reservation_id":"hold-000001","created_at":"2026-12-28T14:19:09Z","updated_at":"2026-12-28T14:19:10Z"}


$ curl -s localhost:8081/items/NTB-A5-DOT
{"sku":"NTB-A5-DOT","name":"Dotted A5 notebook","on_hand":197,"reserved":0,"available":197}


$ curl -s -X POST localhost:8080/api/v1/orders -d '{"buyer":"c-demo2","items":[{"sku":"LNT-PAP-01","quantity":1}]}'
{"order_no":"SM-000003","buyer":"c-demo2","items":[{"sku":"LNT-PAP-01","quantity":1,"unit_price":88.8}],"amount":88.8,"state":"NEW","hold_id":"hold-000003","created":"2026-12-28 14:19:10","updated":"2026-12-28 14:19:10"}


$ curl -si localhost:8080/api/v1/orders/SM-000001/history
HTTP/1.1 200 OK
Content-Type: application/json
Deprecation: true
Link: </api/v2/orders/SM-000001/events>; rel="successor-version"
Date: Mon, 28 Dec 2026 14:19:10 GMT
Content-Length: 132

{"history":[{"event":"created","time":"2026-12-28 14:19:09"},{"event":"paid","time":"2026-12-28 14:19:10"}],"order_no":"SM-000001"}


$ kill -- -<process group of run-local.sh>   # stop both services
$ pgrep -fc '\.bin/(order|inventory)-svc'   # nothing left running
0
```

## 附：Windows 实跑（独立复核者，2026-12-28）

在 Windows 11（10.0.26200）、`go1.26.2 windows/amd64`、Git Bash、git 2.55.0（`core.autocrlf=true`）、`CGO_ENABLED=0` 上，对 commit `c602767` 的干净克隆运行：`./verifier/run.sh solution` exit 0（26/26）；`./verifier/run.sh workspace` exit 1（P01–P06、F01–F08、X01 失败，R01–R11 通过）；`./scripts/selfcheck.sh` exit 0（m01–m14 均被具名测试抓到，alt1、alt2 通过；m10 在系统时区 +0800 的机器上被抓到）；`solution.patch` 应用后与 `solution/` 无差异。原始输出由复核者保存，未在此转录。之后的提交只改了：加 `.gitattributes`（LF）、`-race` 时扫描服务日志中的 `WARNING: DATA RACE` 并判失败。`-race` 仍未在任何机器上实跑。
