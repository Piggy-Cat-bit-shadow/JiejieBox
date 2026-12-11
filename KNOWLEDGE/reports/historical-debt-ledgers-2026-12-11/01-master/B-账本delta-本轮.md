# B 账本 delta（2026-12-05 本轮）

基线：`C:\Deepseek\审核交付\JiejieBox-历史债务全面攻坚\2026-12-05-final\05-账本\seeds-all.tsv`（379 行 / 377 唯一 id / 244 行 needs_work）。
本轮**不修改**该封包（封包哈希仍为 `9daf56f3…152421`），delta 以本文 + 两份 disposition TSV 交付，供下一版账本基线合并。

## 1. 状态改判（11 行，全部有本轮新增执行证据）

| (_group,id) | 旧状态 | 新状态 | 本轮证据 | 备注 |
| --- | --- | --- | --- | --- |
| g10-fpv/NEW-F-01 | IMPLEMENTED_VERIFICATION_OWED | **FIXED_AND_VERIFIED** | 新增主仓 e2e `route/udp_nat_cancel_test.go`（3 例 3/3 PASS，`./route/...` 整树 PASS 457.953s）；依赖侧 3/3 PASS；变异（去掉 `context.WithCancel`）3/3 FAIL | 账本需把主仓用例写进 `evidence_locs`；依赖版本串 `45ebbd2a6c2e` 已陈旧（当前 pin `499a8eb5a40f`） |
| g13-obct/CT02 | IMPLEMENTED_VERIFICATION_OWED | **FIXED_AND_VERIFIED**（含产品修复） | 4 条既有用例 + 1 条新用例全 PASS；整包 `./daemon` 90.346s 0 FAIL；红证：`expected "saved" actual ""` | 验收句"恢复态报告 Persistence 非空"在原候选为假且无用例 ⇒ 非单纯复跑可核销，已修 `daemon/started_service.go:779-788` |
| g13-obct/CT03 | IMPLEMENTED_VERIFICATION_OWED | **FIXED_AND_VERIFIED**（unit 层） | 3/3 PASS；封包绿日志逐例 RUN=1/PASS=1，该日志 0 FAIL / 6 SKIP（均非本行） | 四消费面中 gRPC 读路径 PASS；boxdd/libbox 仅源码核对；Apple UI 截图需 macOS ⇒ 建议另记 `BLOCKED_BY_ENVIRONMENT` 子项 |
| g13-obct/CT07 | FIXED（无原始日志） | **FIXED_AND_VERIFIED** | `DEFAULT_BUILD_TAGS_WINDOWS` 5/5 PASS；无 tag 5/5 PASS | 账本两处修正：验收列 4 例但断言 5 例（第 5 例 `TestAnInterruptedSnapshotIsNotABaseline` 只在 seeds 里）；Windows 不能用 Darwin tag 集（cronet-go/all 约束） |
| g14-dp/DP10 | FIXED（无原始日志） | **FIXED_AND_VERIFIED** | 3/3 PASS（`client_shared_offer_test.go:177-252` 即账本 evidence_locs 指向的合并用例） | 补齐 §3.3(a) 缺的原始 stdout；evidence_level `VERIFIED_SOURCE`→`VERIFIED_UNIT` |
| g14-dp/DP11 | FIXED（无原始日志） | **FIXED_AND_VERIFIED** | 2/2 PASS（`xmux_close_boundary_test.go:17-58`） | 同上 |
| g9-stqmh/MH03 | IMPLEMENTED_VERIFICATION_OWED | **FIXED_AND_VERIFIED** | 验收正则 5/5 PASS；整包 21/21 PASS | notes 里"无文件级用例"已过时（`store_test.go:154/:107` 覆盖）；剩余缺口应改写为"删除仍被活动客户端使用的 cache 文件" |
| g11-dsrt/DS02 | FIXED | **FIXED_AND_VERIFIED** | 新增 `protocol/group/urltest_parallel_passthrough_test.go`；group 包 326 PASS/0 FAIL；变异（窄面转发）→ 叶子 calls=0 FAIL | **这是 328:DS02（URLTest 双栈拨号），不是旧审 P1 `DS-02`（准入超时）** |
| g11-dsrt/RT07 | IMPLEMENTED_VERIFICATION_OWED | **FIXED_AND_VERIFIED** | 新增 `loadbalance_forced_retest_round_test.go`；327 PASS/0 FAIL；变异（`requestForcedRetest` no-op）→ 强制轮从未测量 FAIL | — |
| g11-dsrt/RT08 | IMPLEMENTED_VERIFICATION_OWED | **FIXED_AND_VERIFIED** | 新增 `include/dns_group_config_test.go`；43 PASS/0 FAIL/0 SKIP；变异（去掉 `dnsgroup.RegisterTransport`）→ `unknown transport type: group` | — |
| g11-dsrt/RT09 | IMPLEMENTED_VERIFICATION_OWED | **FIXED_AND_VERIFIED** | 新增 `protocol/masque/generation_recovery_test.go`；masque+route 1210 PASS/0 FAIL/7 SKIP；两个变异各 FAIL | 需要 `with_quic`（在 OTHERS 集内）；无该 tag 时按设计 SKIP |

小计（**已按 Codex 第 1 轮 B-LEDGER-02 更正计数**）：
- 基线里 `g11-dsrt/DS02`、`g13-obct/CT07`、`g14-dp/DP10`、`g14-dp/DP11` **本来就是 `FIXED_AND_VERIFIED`**，本轮对其做的是 `needs_work=VERIFY → NO` 的**核验**，不产生新的 `FIXED_AND_VERIFIED`。
- 因此本轮状态转换是：`needs_work` 由 244 降到 **237（7 行全部核销时）**，`FIXED_AND_VERIFIED` 至多 **+7**（NEW-F-01、CT02、CT03、MH03、RT07、RT08、RT09），不是 +11。
- 其中 `CT03`、`CT07`、`RT09`、`MH03` 的原 acceptance 还有未覆盖入口（四消费面 / 真实 gRPC 缺片 / route settle 联合 / 活缓存删除），按 Codex B-EVID-01 的要求：**单元层可核销，整行保持 VERIFY 或拆出带原 acceptance 的可追踪子项**；子项结果见 `B-subentry-补测.md`，最终计数以该文件为准。
- `NEW-DS-02` 是**新增行**，独立计账，不计入上述 7 行。
- 旧审 P1 `DS-02` 的第二条残留（`failoverExhausted` 守卫在第一跳已是 marker 时会丢掉决定性备用错误）**已由本轮 C-DS 修复关闭**（`cab332e7b`），账本应标为「历史已解决」，不再列为残留。
- `RT09` 的 `requireHTTP3Client` 类 SKIP 探针与本次目标是不同维度，单独说明。

## 2. 必须新增的一行（账本结构性缺口）

| 建议键 | 内容 |
| --- | --- |
| `_group` | `g11-dsrt`（或新建 `fix-ledger-3`；**不要把裸标签写成 `DS02`**，会与 328:DS02 撞行） |
| `id` | **`NEW-DS-02`** |
| source / 原编号 | 旧审 P1 `DS-02`（本地准入超时是否终止外层改选 / "决定性结果"），来源前缀 `P1:` |
| owner | `route` / `protocol/group` |
| work_pkg | 独立于 `WP-DS-GROUP-PARALLEL`、`WP-RT-FAILURE-FACTS` |
| acceptance | `go test -count=1 -tags "$(cat release/DEFAULT_BUILD_TAGS_OTHERS)" ./protocol/group/`；断言：本地准入超时必须终止外层改选；三层嵌套下外层不得为"目标已回答"的流再拨；`RetryThisFlow` 语义与 `FailureFacts` 不被 marker 覆盖 |
| evidence_locs | `protocol/group/loadbalance_failover.go:1098-1102`、`:204-212`；提交 `a33aad142`、`eb5ce96c6`、`41b4c62ef`；`06-取证/impl-ds02/impl.md` |
| 本轮复核 | `03-查漏/C-P1-DS02-现状核验.md`：`CLOSED_ON_CURRENT_CANDIDATE`；5 条用例 5/5 PASS（带 tag 与不带 tag 各一次）；整包 510 RUN/324 顶层 PASS/0 FAIL/0 SKIP；overlay 撤掉正修 → 精确重现 `the target answered, so the outer group must make ZERO further dials; got 1 healthy dial(s)` |
| 状态 | `FIXED_AND_VERIFIED`（needs_work = NO） |
| 残留子项 | ①`ErrWaitTimeout` 标记面只有 H3 缝（`transport/http/client_h3.go:397-399`），其它创建缝的裸 `DeadlineExceeded` 仍是"可重试" ②`failoverExhausted` 守卫在第一跳已是 marker 时会丢掉决定性备用错误（不多拨，只影响错误身份） ③UDP/MASQUE packet 路径按设计无 failover |

## 3. 标签与路径收口

1. `06-取证/impl-ds02/` 建议改名 `impl-p1-ds02-admission`（或加 `P1:` 前缀），并在 `coverage-328.md` §4 碰撞表补上第三种所指。
2. 两处证据路径写错需在账本更正：
   - `g15-h/H03`：`transport/openvpn/device_system.go:108`、`transport/openconnect/device_system.go:108` 在本仓**从未存在**（实际修复在 `protocol/tun/inbound.go:48-51` + `protocol/tun/inbound_route_test.go:16`）。
   - `g6-cam/C05`：`src/views/ProfileViews.module.css`、`stylelint.config.js` 不在 JiejieBox 仓，实际在独立仓 `C:\Deepseek\sing-box-dashboard`（该仓未进 `release/source-lock.json` 的 pin 集，可追溯性弱）。
3. 三处行号越界（HEAD 实际行数）：`g10-fpv/PV10` `daemon/provider_refresh_rpc.go:60`（现 56）、`g15-h/H16` `option/format_roundtrip_test.go:128`（现 127）、`g4-llx/LX03` `transport/v2raygrpclite/service_name.go:70`（现 63）；另有行号在范围内但语义漂移的一类（`D07`、`U11`、`P07`、`U13`、`NEW-CT-01`、`NEW-CT-02`、`H14`）。
4. `NEW-CT-01` 账本引用的符号 `serviceConfigFileName` 在 `daemon/` 零命中（符号写错，机制本身存在）。

## 4. 文档计数陈旧（6 处，实测口径）

| 位置 | 现文 | 实测 |
| --- | --- | --- |
| `README-审核入口.md:13` | 表外 46 条（45 NEW-* + G11） | **49 条 = 46 NEW-* + 1 G11 + 2 条 `fix-ledger-2` 十六进制 id**；330 + 49 = 379 |
| `coverage-328.md` | 376 行 / 374 行、268 / 21 work_pkg | 379 行、270 work_pkg / 20（按 `(_group,id)` 计） |
| `06-取证/fix-c1a/` 路径 | 任务书写作 `06-取证` | 实际绿日志在 `07-原始日志/fix-c1a/` |

## 5. 六类历史缺件现状

| 类 | 状态 |
| --- | --- |
| 11-19 第二批 28 未核验 | **已补**：`batch-1119-dispositions.tsv` 128 行 = mapped 53 / N/A 41 / superseded 6 / unverified 28，复算精确成立 |
| 116→328 的 34 条不适用 | **已补**：独立复算 116 行，76/6/34 与声称 diff=0 |
| 11-18 首批 128 | **未补**：`S-042` `exists=no`，整批 UNVERIFIED，恢复路径已诚实标注 |
| 12-02 的 427（sing 22 / quic-go 396 / sing-anytls 1 / Cronet 8） | **未补**：复算成立；quic-go 396 实为 behind 计数，台账只到 63 文件级行 |
| 11-11 的 16 个缺一一锚点 | **未补**：31 条中 15 有旁证、16 无 1:1 行 |
| 退役 HOLD（`059`/`082`） | 仍 HOLD 且无机制行 |
