## 2026-12-06 11:20 · 新增债务项 NEW-HTTP-01 与总账登记

**新发现（固定候选 `8c1d2c6ee` 上连续两次 linux 红）**：`common/httpclient` 的 `TestFirstUploadReadErrorStillClosesTheBody` 断言"上传体首读失败 ⇒ `RoundTrip` 返回 error"，在 `linux / linux-amd64` 的 `unit tests (production tags)` 连续两次失败（run `47596511667` step 7），而同 SHA 的 `e61e7dd26` 上该测试是绿的。

**归因（NEW-HTTP-01 负责人实测，结论：断言过强，不是产品缺陷）**：
1. 首读失败时客户端**确实 reset 流**（对端读到 `H3_REQUEST_CANCELLED 0x10c`、0 字节，不是 FIN）——数据面行为正确。
2. 竞速/fallback 没有吞错误：quic-go 只把 body 错误通过 `httptrace.WroteRequest` 上报（`client.go:397-423`、`trace.go:77-81`），`http3_transport.go:588/:641` 根本收不到。
3. 于是 `RoundTrip` 一旦拿到响应就返回 `nil` error——`require.Error` 断言了 quic-go **不保证**的契约。旧测试 29/30 的"通过"是 reset 抢在 HEADERS 之前的假绿。

**处置**：commit `271a0a15d`（cherry-pick 自 `3c22215a1`）把断言改成盯**线上行为**：首读失败必须让对端观测到被取消的流（0 字节 + 取消码），并保留"body 恰好 close 一次"的断言；新增 `common/httpclient/http3_upload_error_test.go` 承载新的线上断言与最小实验。`http3_transport.go` **未改**（无产品缺陷可修）。
- 红/绿：修前 `-count=30` = 29 PASS / 1 FAIL；修后 `-count=10` = 20 PASS / 0 FAIL；用 overlay 去掉 `requestBodyOwner.Close` 时 lifetime 用例仍会红（close 断言未被削弱）。
- 影响面：`./common/httpclient ./transport/http ./protocol/http` 全绿；本机 `-count=3` 整包绿。
- 集成后 `Kernel release` run `47596511667` 在 `8c1d2c6ee` 上**整轮 success**（重跑后；此前两次 linux 红即本项）。

**总账登记**：新增行 `_group=NEW-2026-12-06`、`id=NEW-HTTP-01`，状态 `FIXED_AND_VERIFIED/YES`，证据指向本文件与 `audit/NEW-HTTP-01-上传体错误.md`，复核人 W5（待其复跑 linux 生产 tags）。
