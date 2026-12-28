# stallmart · Go 微服务重构迁移题：API v1 → v2 + 可持久化存储

一道完整的「Go 微服务 · 重构/迁移」评测题，包含：

| 目录 / 文件 | 内容 |
|---|---|
| [`TASK.md`](TASK.md) | 交给解题者的任务说明（v2 接口与字段、错误码与判定顺序、分页、v1 兼容与废弃头、存储要求、验收方式） |
| [`workspace/`](workspace) | 初始 workspace：order-svc（仅 API v1、纯内存）+ inventory-svc（纯内存），种子数据、既有单元测试 |
| [`solution/`](solution) · [`solution.patch`](solution.patch) | 参考解（完整代码树，以及相对 `workspace/` 的补丁，`git apply -p1` 可用） |
| [`verifier/`](verifier) | 验收器：黑盒 HTTP + 进程级测试（11 项回归 R01–R11、8 项迁移 F01–F08、6 项存储 P01–P06、1 项性能 X01），自带种子数据、故障注入代理 |
| [`verifier/mutants/`](verifier/mutants) | 验收器自检用：14 个「错误实现」补丁 + 2 个「另一种正确实现」补丁（均相对 `solution/`） |
| [`scripts/selfcheck.sh`](scripts/selfcheck.sh) | 一键检查验收器本身：初始失败且回归全过、参考解通过、错误实现全被抓、另两种正确实现通过 |
| [`scripts/run-local.sh`](scripts/run-local.sh) | 本地启动两个服务手动调试 |
| [`VERIFICATION.md`](VERIFICATION.md) | 真实运行的命令与原始输出、环境版本、稳定性复跑 |
| [`SOURCES_AND_LICENSE.md`](SOURCES_AND_LICENSE.md) · [`LICENSE`](LICENSE) | 来源与授权说明 |

## 包结构（初始 workspace）

```
workspace/
  go.mod                      module stallmart（只用标准库）
  cmd/inventory-svc/main.go   INVENTORY_ADDR, INVENTORY_FILE
  cmd/order-svc/main.go       ORDER_ADDR, INVENTORY_URL, CATALOG_FILE
  data/catalog.json           价目表（价格为十进制字符串）
  data/inventory.json         库存种子
  internal/httpx/             JSON 小工具 + {"error":{code,message}} 错误体
  internal/inventory/         库存、预留单（hold）、HTTP 接口、单元测试
  internal/order/             订单模型、内存 Store、Service、库存客户端、API v1 处理器、单元测试
```

参考解新增 `internal/fsx`（原子写）、`internal/order/{store.go 中的 Repository 接口, filestore.go, http.go, http_v2.go}`、`internal/inventory/filestore.go` 及对应单元测试。

## 环境与平台

| 用途 | 需要 |
|---|---|
| `verifier/run.sh` | bash、Go ≥ 1.22（`go.mod` 为 `go 1.22`），只用标准库，无数据库 / Docker / 第三方依赖，离线可跑 |
| `scripts/selfcheck.sh` | 以上 + `git`（`git apply` 打补丁）、`grep`、`awk`、`paste`、`mktemp` |
| `scripts/run-local.sh` 手动调试 | bash、Go；示例命令另用 `curl` |

- **实际运行验证过的平台只有 Linux arm64**（go1.23.4，见 [`VERIFICATION.md`](VERIFICATION.md)）。
- **Windows 已由独立复核者实跑通过（Windows 11 + go1.26.2，见 VERIFICATION.md 附录）；macOS 只做了交叉编译**。以下为当时的交叉编译说明：`GOOS=windows GOARCH=amd64` 与 `GOOS=darwin GOARCH=arm64` 下 `verifier` 能 `go vet` 并 `go test -c` 编译，`solution/` 能 `go vet` 并 `go build`。为 Windows 做的处理：验收器构建和启动服务时二进制名加 `.exe`；`run-local.sh` 用 `go env GOEXE`；参考解的原子写在 Windows 上跳过目录 fsync，并在目标文件被其他进程占用时短暂重试 rename；变异补丁不删除文件（Windows 上 `git apply` 删除文件可能留下 0 字节文件）。已知 Windows 差异（未实测）：Go 在 Windows 上不读 `TZ` 环境变量而用系统时区，若该机系统时区就是 UTC，「v2 用本地时区」这类错误可能抓不到；`SIGKILL` 对应 `TerminateProcess`；`run.sh`/`selfcheck.sh` 需要 Git Bash 一类的 bash，且 `git` 不要开 `core.autocrlf` 改写补丁换行。
- `STORE=memory`（默认）每次启动从 JSON 种子重建；`STORE=file` 用临时 `DATA_DIR`，验收器每项测试新建目录，结果可稳定复现。
- 有 cgo/gcc 时 `verifier/run.sh` 自动加 `-race`：workspace 单元测试、验收器进程，以及验收器构建的两个服务二进制（经环境变量 `VERIFIER_RACE=1` 传给 `TestMain`）都带 `-race`。验证机无 gcc，`-race` 路径未实际跑过。

## 参考解补丁 `solution.patch`

相对 `workspace/` 的完整补丁（只新增/修改文件，不删除文件）。在 workspace 的一份拷贝里应用，拷贝要放在本仓库之外：

```bash
cp -r workspace ../ws-copy && cp solution.patch ../
cd ../ws-copy && git apply -p1 ../solution.patch
diff -r . <本仓库>/solution && echo identical   # 与 solution/ 逐字节一致
```

注意：在 git 仓库的子目录里运行 `git apply` 时，补丁路径按仓库根目录解释，不在当前子目录下的文件会被**静默跳过**（`-v` 可见 `Skipped patch`）。若拷贝放在本仓库里（例如 `./ws-copy`），请在仓库根目录用 `git apply -p1 --directory=ws-copy solution.patch`。两种方式都已验证：`git apply --check` 通过，应用后 `diff -r` 与 `solution/` 无差异。

## 快速开始

```bash
# 验收参考解（应全部通过，退出码 0）
./verifier/run.sh solution

# 验收初始 workspace（应失败：15 项新测试不过，11 项回归测试通过）
./verifier/run.sh workspace

# 检查验收器本身（约 3–4 分钟）
./scripts/selfcheck.sh

# 手动玩（文件存储）
STORE=file ./scripts/run-local.sh solution
curl -si -X POST localhost:8080/api/v1/orders -d '{"buyer":"c-demo","items":[{"sku":"NTB-A5-DOT","quantity":3}]}'
curl -s localhost:8080/api/v2/orders/SM-000001
curl -s 'localhost:8080/api/v2/orders?limit=1'
```

## 验收器设计

- **黑盒**：从被测目录 `go build` 两个服务，用 `verifier/fixtures/` 的种子数据（不读被测目录里的数据）在随机端口、`TZ=Asia/Shanghai` 下启动，只通过 HTTP 交互；库存一律直接向 inventory-svc 查询。
- **故障注入**：共享的 order-svc 经验收器内置反向代理访问 inventory-svc，可让代理返回 503 或直接断开连接。
- **进程级**：存储测试各自启动独立的服务对，使用临时 `DATA_DIR`，`SIGKILL` 后重启；运行中并发读取 `DATA_DIR/*.json` 检查原子性；写入残留 `*.tmp`、截断状态文件、非法 `STORE` 检查启动行为。
- **覆盖**

| 测试 | 检查点 |
|---|---|
| R01–R10 | v1 回归：健康检查；创建的字段集合/类型/金额写法/时间格式与预留；库存不足全有或全无；支付扣减与重复支付；发货与历史；校验错误码与 v1 逐行判定顺序；按买家列表；库存不可用 502 且不落单；inventory 接口；并发创建 |
| R11 | 默认 `STORE` 为内存：设置了 `DATA_DIR` 也不写文件，重启后数据清空 |
| F01 | v2 创建：字段恰好 8 个、金额为整数分 + `CNY`、行合计/总额精确、RFC 3339 UTC、`Location` 头、保持行顺序、预留生效 |
| F02 | v2 支付/发货/事件流，状态名与时间格式 |
| F03 | v2 校验与判定顺序（先全部行形状再查价目表、价目表先于库存）、未知字段、错误包络、拒绝的请求不落单不占库存 |
| F04 | v2 库存不足 409、库存服务 503/断连 502 不落单、支付失败订单不变 |
| F05 | v1/v2 共享数据：互相可见、字段逐项一致（金额、时间同一秒、状态映射）、跨版本支付/发货、历史=事件、列表、并发下共用一个编号序列 |
| F06 | v1 所有响应（含 4xx）带 `Deprecation: true` 和逐资源的 `Link … rel="successor-version"`；v2 与 `/healthz` 不带 |
| F07 | 游标分页：5 条/limit 2 → 2,2,1；恰好整除时末页 `next_cursor: null`；默认 20；翻页中新建订单不漏不重；limit/cursor 校验与先后 |
| F08 | 全部 SKU × 多个数量的金额：v2 整数分精确、v1 元的数字写法不变 |
| P01 | `STORE=file`：SIGKILL 重启后 v1/v2 订单、历史、库存、预留单完全一致；重启后支付旧订单正确扣减并再次持久化 |
| P02 | 三轮重启：订单号、预留单号持续递增，旧订单不被覆盖 |
| P03 | 40 路并发创建/支付，收到 2xx 立即 SIGKILL：重启后全部存在、状态与库存精确 |
| P04 | 高并发写入期间持续读取 `DATA_DIR/*.json`：每次读到的都是完整 JSON（原子写） |
| P05 | 残留的半截 `*.tmp` 被忽略，数据不变、编号继续 |
| P06 | `STORE=bogus`、`STORE=file` 缺 `DATA_DIR`、状态文件损坏 → 非 0 退出；未损坏的副本正常启动 |
| X01 | 性能：`STORE=file` 10 路并发 300 单 ≤ 30 s，读 p95 ≤ 500 ms |

- **区分度**：`scripts/selfcheck.sh` 证明 14 个典型错误实现各自至少挂一项：v2 金额用浮点元、v1 字段改名、缺 Deprecation 头、v2 用独立存储、文件存储不加载、重启后编号从头、非原子写、分页末页仍给游标、v2 沿用 v1 的校验顺序、v2 用本地时区、库存服务不加载、Link 一律指向列表、损坏文件当空库启动、异步延迟落盘。一个变异体只有在「补丁能应用且不删除文件、`go build ./...` 与 `go vet ./...` 通过、验收器正常构建并启动服务、且至少一个具名黑盒测试（`TestR01_…`/`TestF01_…`/`TestP01_…`/`TestX01_…`）失败」时才算被抓，否则 selfcheck 判失败。两种不同写法的正确实现（每单一个文件 + 由文件推导编号；十六进制偏移游标 + map 构造 v1 响应 + 另一种时间格式化）照样通过，且通过它们自己的 `go vet` 与单元测试。
- **不比对**：错误文案、JSON 键顺序与空白、游标的具体格式、状态文件的布局与格式。
