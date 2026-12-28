# 任务：stallmart 订单服务 API v1 → v2 迁移 + 存储层重构（可持久化）

> English summary: migrate the order API of a two-service Go system (order-svc +
> inventory-svc) from the legacy v1 shape to a new v2 shape (integer minor-unit money,
> nested lines, RFC 3339 UTC timestamps, error envelope, cursor pagination) while v1
> keeps working unchanged and is marked deprecated; both versions share one set of
> orders. Refactor storage so both services support `STORE=memory` (default) and
> `STORE=file` + `DATA_DIR`, with atomic writes, durability across `SIGKILL` and
> restart, and ids that never collide.

> **包结构**：本仓库同时含初始代码 `workspace/`（解题者在这里改）、参考解 `solution/`、验收器 `verifier/`。交给解题者时只给本文件和 `workspace/`。验收命令一律对**解题者改好的目录**运行：`./verifier/run.sh <目录>`。仓库里自带的 `workspace/` 是初始版，直接验收会失败（这是预期的）。

## 背景

`workspace/` 是一个小型杂货铺（茶叶、茶具、文具）电商后端，由两个 Go 微服务组成，只用标准库（Go ≥ 1.22），通过 HTTP 互相调用：

| 服务 | 默认地址 | 职责 |
|---|---|---|
| `cmd/inventory-svc` | `:8081` | 商品库存（`on_hand` 实物、`reserved` 已占用）、预留单（hold）生命周期。**内部接口，本题不改它的 HTTP 接口** |
| `cmd/order-svc` | `:8080` | 下单定价、支付、发货、订单历史；对外暴露 **API v1**（`/api/v1/...`） |

现状：

- 订单只存在内存里，进程一重启全部丢失；inventory-svc 也是每次从种子文件重建库存。
- API v1 是早期设计：金额是浮点数「元」，字段扁平，状态是大写旧名，时间是不带时区的 `"2006-01-02 15:04:05"`，错误体是 `{"error_code":..,"error":..}`，列表不分页。
- 价目表 `data/catalog.json` 里价格是十进制字符串（`"19.99"`），已被解析成「分」（整数）保存在内存里。币种固定为 `CNY`。

你的任务有两部分：**(A) 增加 API v2，同时保持 v1 不变并标记为废弃；(B) 重构两个服务的存储层，支持文件持久化。**

---

## A. API v2

所有 v2 路由在 `/api/v2/` 下，与 v1 **读写同一份订单数据**：用 v1 创建的订单能用 v2 查到、支付、发货，反之亦然；两个版本共用同一个订单号序列。

### A.1 订单对象（v2）

```json
{
  "id": "SM-000042",
  "customer_id": "c-123",
  "status": "pending_payment",
  "lines": [
    {
      "sku": "NTB-A5-DOT",
      "quantity": 3,
      "unit_price": {"amount": 1999, "currency": "CNY"},
      "line_total": {"amount": 5997, "currency": "CNY"}
    }
  ],
  "total": {"amount": 5997, "currency": "CNY"},
  "reservation_id": "hold-000017",
  "created_at": "2026-12-28T04:05:06Z",
  "updated_at": "2026-12-28T04:05:06Z"
}
```

- 字段**恰好**是上面这 8 个（不多不少）；`lines[]` 每项恰好 4 个字段；金额对象恰好 `amount`、`currency` 两个字段。
- **金额**：`amount` 是以「分」为单位的 **JSON 整数**（不能出现小数点或指数，例如 `1999`，不能是 `19.99` 或 `1999.0`），`currency` 固定 `"CNY"`。`line_total = unit_price × quantity`，`total = Σ line_total`，必须精确。
- **`lines`** 保持下单请求中的顺序，**不合并**重复 SKU（与 v1 一致）。
- **`status`** 映射：v1 `NEW` → `pending_payment`，`PAID` → `paid`，`SHIPPED` → `shipped`。
- **时间**：RFC 3339、**UTC**、以 `Z` 结尾、精确到秒，无小数秒（Go 中即 `t.UTC().Format(time.RFC3339)`）。与 v1 的 `created`/`updated` 必须表示同一时刻（同一秒）。服务进程的本地时区可能不是 UTC，验收时会以 `TZ=Asia/Shanghai` 启动服务。
- `id` 即 v1 的 `order_no`，`customer_id` 即 v1 的 `buyer`，`reservation_id` 即 v1 的 `hold_id`。

### A.2 接口

| 方法与路径 | 成功 | 说明 |
|---|---|---|
| `POST /api/v2/orders` | `201` + 订单对象，响应头 `Location: /api/v2/orders/{id}` | 请求体见下 |
| `GET /api/v2/orders/{id}` | `200` + 订单对象 | |
| `POST /api/v2/orders/{id}/pay` | `200` + 订单对象 | 仅 `pending_payment` 可支付 |
| `POST /api/v2/orders/{id}/ship` | `200` + 订单对象 | 仅 `paid` 可发货 |
| `GET /api/v2/orders/{id}/events` | `200` + `{"order_id": "...", "events": [{"type": "created", "at": "...Z"}, ...]}` | `type` ∈ `created`/`paid`/`shipped`，按发生顺序；`at` 格式同 A.1 |
| `GET /api/v2/orders?customer_id=&limit=&cursor=` | `200` + `{"orders": [...], "next_cursor": ...}` | 见 A.4 |

所有 v2 响应 `Content-Type: application/json`，且**不得**带 `Deprecation` 响应头。

创建请求体：`{"customer_id": "c-123", "lines": [{"sku": "NTB-A5-DOT", "quantity": 3}]}`。

### A.3 错误与校验顺序（v2）

错误体统一为 `{"error": {"code": "...", "message": "..."}}`（外层只有 `error`，内层恰好 `code`、`message`，`message` 为非空字符串，内容不做要求）。

| HTTP | code | 场景 |
|---|---|---|
| 400 | `VALIDATION_ERROR` | 请求体不是合法 JSON / 含未知字段（例如 v1 的 `buyer`、`items`）/ 类型不对（如 `quantity: 1.5`）；`customer_id` 去首尾空白后为空；`lines` 缺失或为空；某行 `sku` 为空或 `quantity < 1`；列表的 `limit` 非法 |
| 400 | `UNKNOWN_SKU` | 某行 SKU 不在价目表 |
| 400 | `INVALID_CURSOR` | 列表的 `cursor` 无法识别 |
| 404 | `NOT_FOUND` | 订单不存在 |
| 409 | `INSUFFICIENT_STOCK` | 库存不足（整单不下，不留下任何占用） |
| 409 | `INVALID_STATE` | 状态不允许（如重复支付、未支付就发货） |
| 502 | `INVENTORY_UNAVAILABLE` | inventory-svc 不可达、断连、返回 5xx；此时不落单、订单状态不变 |

`POST /api/v2/orders` 多个错误同时成立时，按以下顺序**取第一个**：

1. 请求体解析失败 / 未知字段 / 类型错误 → `VALIDATION_ERROR`
2. `customer_id` 为空 → `VALIDATION_ERROR`
3. `lines` 缺失或为空 → `VALIDATION_ERROR`
4. **先检查全部行的形状**：任一行 `sku` 为空或 `quantity < 1` → `VALIDATION_ERROR`
5. 再按请求顺序查价目表：任一 SKU 未知 → `UNKNOWN_SKU`
6. 调用 inventory-svc 预留：库存不足 → `INSUFFICIENT_STOCK`；不可用 → `INVENTORY_UNAVAILABLE`

例：`lines = [{"sku":"NOPE","quantity":1},{"sku":"NTB-A5-DOT","quantity":0}]` 在 v2 返回 `VALIDATION_ERROR`。注意 **v1 的顺序不同且必须保持原样**：v1 逐行检查（先形状后价目表，一行查完再查下一行），同样的请求在 v1 返回 `UNKNOWN_ITEM`。

### A.4 游标分页

`GET /api/v2/orders`：

- 按 `id` 升序返回；`customer_id` 可选，给了就只返回该客户的订单（与游标配合时，调用方每页都传同样的 `customer_id`）。
- `limit`：缺省（或空字符串）为 `20`；必须是 `1..100` 的十进制整数，否则 `400 VALIDATION_ERROR`（如 `0`、`101`、`-1`、`abc`、`2.5`）。带正号或前导零的写法（如 `+5`、`007`）行为不作要求，不在验收范围。`limit` 的校验先于 `cursor`。
- `cursor`：缺省（或空字符串）表示第一页；否则必须是**本服务此前返回过的 `next_cursor`**。游标格式由你决定，但必须是只含 `[A-Za-z0-9_-]` 的非空字符串；含其他字符的游标、或格式无法被你的实现识别的游标，必须返回 `400 INVALID_CURSOR`。格式可识别、但并非本服务签发的游标（例如自行拼出的合法格式游标），行为不作要求，不在验收范围。
- 响应恰好两个字段：`orders`（数组，可以为空 `[]`，不能是 `null`）和 `next_cursor`。当且仅当本页之后**还有**订单时 `next_cursor` 为字符串，否则为 JSON `null`（例如 4 条订单、`limit=2` 时，第 2 页的 `next_cursor` 就是 `null`）。
- 依次跟随 `next_cursor` 翻页，必须恰好一次、按序得到全部订单，不重复不遗漏；翻页途中新建的订单（id 更大）要出现在后续页里。

### A.5 v1 保持不变 + 废弃标记

- v1 的路由、请求体、响应字段（键集合、类型、取值、金额数字的写法如 `90.42`）、状态名、错误码、错误体格式、校验顺序全部**保持初始 workspace 的行为**。不要求字节级相同的键顺序或空白，但不能增删改字段。
- **所有** `/api/v1/` 下的响应（含 4xx/5xx）必须带：
  - `Deprecation: true`
  - `Link: <{v2 路径}>; rel="successor-version"`，其中 v2 路径是同一资源的 v2 地址（不带查询串）：

| v1 路径 | Link 指向 |
|---|---|
| `/api/v1/orders` | `/api/v2/orders` |
| `/api/v1/orders/{id}` | `/api/v2/orders/{id}` |
| `/api/v1/orders/{id}/pay` | `/api/v2/orders/{id}/pay` |
| `/api/v1/orders/{id}/ship` | `/api/v2/orders/{id}/ship` |
| `/api/v1/orders/{id}/history` | `/api/v2/orders/{id}/events` |

  例：`Link: </api/v2/orders/SM-000042/events>; rel="successor-version"`。每个头只出现一次。`/healthz` 和 v2 响应不带这两个头。

---

## B. 存储层重构（两个服务都要做）

两个服务都支持环境变量：

| 变量 | 取值 | 说明 |
|---|---|---|
| `STORE` | 未设置或 `memory`（默认）/ `file` | 其他任何值：进程以非 0 状态退出，不得开始服务 |
| `DATA_DIR` | 目录 | `STORE=file` 时必填（为空则非 0 退出）；不存在就创建。两个服务各用自己的目录 |

- **`STORE=memory`（默认）**：行为与现在一样，不往 `DATA_DIR`（即便设置了）写任何文件，重启后数据清空。
- **`STORE=file`**：
  1. **状态文件**：服务的全部状态保存在 `DATA_DIR` 目录下（直接位于该目录，不放子目录）的一个或多个 `*.json` 文件里，文件布局和内容格式自定。
  2. **持久化后再应答**：任何改变状态的请求，在返回 2xx 之前必须已经把新状态写入状态文件。进程随后被 `SIGKILL` 也不能丢失已确认的变更（订单、状态、事件、库存、预留单）。
  3. **原子写**：任何时刻读取 `DATA_DIR` 下任一 `*.json` 文件，读到的都必须是**完整、合法的 JSON**（旧内容或新内容）。做法：写到同目录下以 `.tmp` 结尾的临时文件，再 `rename` 覆盖。
  4. **残留临时文件**：启动时 `DATA_DIR` 中以 `.tmp` 结尾的文件（中断写入留下的半截文件）必须被忽略（可以删除），不得影响启动和数据。
  5. **损坏的状态文件**：若某个 `*.json` 状态文件无法解析，进程必须以非 0 状态退出，**不能**当作空库启动（避免静默丢数据）。
  6. **重启**：用相同的 `DATA_DIR` 重启后，所有订单（v1、v2 视图的全部字段，含时间戳、事件历史）、库存（`on_hand`/`reserved`）、预留单状态与重启前完全一致；重启前未支付的订单重启后仍可支付并正确扣减库存。
  7. **编号不冲突**：重启后新建的订单号必须大于此前返回过的所有订单号；inventory-svc 新建的预留单号同样必须大于此前所有预留单号；不得覆盖已有订单。
  8. inventory-svc：`DATA_DIR` 里没有状态时从 `INVENTORY_FILE` 种子初始化；已有状态时以状态为准、忽略种子。
- 性能：`STORE=file` 下 10 路并发共创建 300 单应在 30 秒内完成，读接口 p95 不超过 500 ms（宽松预算，正常实现远低于此）。

建议（不强制）：在 order-svc 中抽出仓储接口（如 `Repository`），内存与文件两种实现；`Service` 依赖接口而非具体类型。

---

## 约束

- 只用 Go 标准库，不要引入第三方依赖，不要改 `go.mod` 的 module 路径（`stallmart`）。
- 已有环境变量（`ORDER_ADDR`、`INVENTORY_ADDR`、`INVENTORY_URL`、`CATALOG_FILE`、`INVENTORY_FILE`）和 inventory-svc 的接口保持不变；`/healthz` 不变。
- `workspace` 自带的单元测试必须继续通过（可以随重构调整其内部调用，但不能删掉它们所覆盖的行为）；`go vet ./...` 必须干净。

## 怎样算完成

```bash
./verifier/run.sh <你改好的 workspace 目录>      # 退出码 0 即通过
```

验收器会从你的目录编译两个服务，用验收方自己的种子数据（不读你目录里的 `data/`）在随机端口、`TZ=Asia/Shanghai` 下启动，只通过 HTTP 黑盒检查；持久化测试会用临时 `DATA_DIR` 启动、`SIGKILL`、重启进程，并在运行中直接读取 `DATA_DIR` 下的 `*.json` 文件检查其完整性。库存一律直接向 inventory-svc 查询。验收只比状态码、错误码、字段集合与取值，不比对错误文案。

## 不在验收范围

- 磁盘故障（写盘失败、磁盘满等）下的行为：例如库存已预留、订单落盘失败时返回 `500`，此时预留不要求回收（本题 inventory 没有释放接口）。
- 状态文件内容是合法 JSON 但语义为空（如 `{}`）时的处理：只要求「无法解析时进程以非零码退出」，不要求识别这类文件。
