# 验收器自检用变异体

每个 `*.diff` 都相对 `solution/`（`git apply -p1`），由 `scripts/selfcheck.sh` 逐个应用并运行验收器。补丁只修改文件、不删除任何文件（Windows 上 `git apply` 删除文件可能留下 0 字节文件，导致编译失败被误判为「被抓」）。

- `m*`：必须能 `go build ./...` 且 `go vet ./...` 通过；是否被抓只看黑盒验收器（至少一个具名测试失败）。不运行参考解自带的单元测试（部分变异体会让 `filestore_test.go` 失败，那不计入）。
- `alt*`：必须通过 `go vet`、自身单元测试和黑盒验收器。`alt1` 的状态文件布局不同，所以补丁里把 `internal/order/filestore_test.go` 的「损坏文件」用例改为写坏一个 `order-SM-000001.json`（修改而非删除）。

| 补丁 | 改动 | 期望 |
|---|---|---|
| `m01-v2-money-as-float` | v2 金额输出浮点「元」 | 被抓 |
| `m02-v1-field-renamed` | v1 `amount` 改名为 `total` | 被抓 |
| `m03-no-deprecation-header` | v1 不加 `Deprecation`/`Link` | 被抓 |
| `m04-v2-own-store` | v2 使用自己独立的内存仓储（不与 v1 共享） | 被抓 |
| `m05-file-store-not-loaded` | order-svc 文件存储启动时不读取已有状态 | 被抓 |
| `m06-id-seq-not-restored` | 重启后订单号序列从 1 重新开始 | 被抓 |
| `m07-non-atomic-write` | 直接 `os.WriteFile` 覆盖（截断后再写） | 被抓 |
| `m08-pagination-cursor-at-end` | 末页恰好装满时仍返回 `next_cursor` | 被抓 |
| `m09-v2-v1-validation-order` | v2 沿用 v1 的逐行判定顺序 | 被抓 |
| `m10-v2-local-time` | v2 时间用本地时区（`+08:00`） | 被抓 |
| `m11-inventory-not-loaded` | inventory-svc 文件存储启动时不读取已有状态 | 被抓 |
| `m12-static-successor-link` | `Link` 一律指向 `/api/v2/orders` | 被抓 |
| `m13-corrupt-state-starts-empty` | 状态文件损坏时当空库启动 | 被抓 |
| `m14-write-behind` | 应答后 300 ms 异步落盘 | 被抓 |
| `alt1-file-per-order` | 另一种正确实现：每单一个 `order-SM-xxxxxx.json`，编号由文件推导 | 通过 |
| `alt2-offset-cursor` | 另一种正确实现：十六进制偏移量游标、用 map 构造 v1 响应、另一种 UTC 时间格式化 | 通过 |
