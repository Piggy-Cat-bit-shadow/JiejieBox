# 验证与 CI 证据索引（候选 0ae；非最终）

> 固定坐标：`testing` 候选 **`0ae08950830ec0a978758b6b6b98a02ac0cb49eb`**（未发布）。
> 本页区分「作者/独立复核的台账记录」「本知识提交实际读到的源码/锁」「2026-12-21 07:53 的 CI
> 快照」与「尚未执行的最终门禁」。任何一项都不是 `VERIFIED_DEVICE` 或最终通过。

## 1. 证据层级与读法

- **VERIFIED_SOURCE / VERIFIED_GIT**：本知识提交读到的 0ae 树文件、符号、`release/source-lock.json`、
  `go.mod`、`docs/fork` 等；不重跑测试。
- **VERIFIED_UNIT / VERIFIED_INTEGRATION / VERIFIED_INTEROP**：作者或独立复核在指定 SHA/主机上的
  记录（多为 Windows 本机、WSL、loopback、真实 reference binary loopback）。它们在外部台账与
  日志原件中，本目录 `evidence/` 只库存少量关键回执/摘要（见 [evidence/README.md](evidence/README.md)）。
- **VERIFIED_CI**：必须有实际 run ID + 同一 SHA + 结论回读，且只覆盖该 job/该 SHA。本页 07:53 的
  in_progress 或作者记录都不是最终 `VERIFIED_CI`。
- **UNVERIFIED / BLOCKED_BY_ENVIRONMENT**：真机、物理 NIC/TUN、移动切换、长期压力、外网等。
- 「独立复核 PASS/REJECT」是评审记录，不是 §16 标签；每个 PASS 只限该回复点名的 SHA。
- `verify-evidence/**` 按自身规则 stale，不引用。`KNOWLEDGE` 任何 PASS 都只等于它声明覆盖的检查。

## 2. 当前候选 CI 快照（2026-12-21 07:53:42 +08:00 实读）

命令：`gh run list --repo Piggy-Cat-bit-shadow/JiejieBox --commit 0ae08950830ec0a978758b6b6b98a02ac0cb49eb --limit 40 --json databaseId,name,workflowName,status,conclusion,event`；
共返回 8 条，全部 `event=push`、`headSha=0ae0895083…`：

| run ID | workflow / name | 07:53 状态 |
|---|---|---|
| 50696549239 | Verify | `in_progress` |
| 50696549257 | Maintenance ledger | `completed / success` |
| 50696549274 | Upstream merge guard | `completed / success` |
| 50696549219 | Android Core ARM64 | `in_progress` |
| 50696549406 | Android libbox binding | `in_progress` |
| 50696549302 | Release contract verification | `completed / success` |
| 50696549241 | linux-netns-verify | `completed / success` |
| 50696549297 | Mobile contract verification | `in_progress` |

**不要把这个快照写成最终 CI**：它只说明该时刻的 run 状态；final SHA 会重跑/更新。台账 (2944) 也是
在相同 run IDs 列出后等待；没有任何 final Verify/CI 回读记录。后续将以 final SHA 的新 run 为准。

### 2.1 前面的候选 CI 记录（仅用于说明失败分型，不能借用）

- r24 `8e852` 的首轮验证暴露 3 类准备问题：`./common/redir` 增加了测试但无 workflow 运行
  （Verify package-execution 红）；Android binding 因 final AAR 尚未重建/重绑而预期失败；
  Maintenance ledger 的 TSV 与树漂移。
- r25 a373 的失败：Linux `common/process` miss-cache 测试把 euid 写死为 42（非特权 CI 预期不符）；
  TrustTunnel GOAWAY 5 s 超时是 stdlib wrapper 与 legacy state 差异（`a6b475ff` test-only 修）；
  H3 reset-order 等待 2 s 的 AfterFunc 被 `defer stop()` 取消（`acb934e4` test-only 修）；
  `common/redir` Linux pure-logic 缺 workflow（`04368758`）。
- b7fd 记录：Maintenance ledger / Upstream merge guard / linux-kernel-verify **success**；Verify
  **仅 check-pin-runs 失败（无覆盖该候选的 run）**；Android binding 仍失败（预期，待 rebind）；
  Verify 其余作业在台账快照时未全部结束。**这些不是 0ae 的结果**。
- 维护台账/TSV 的正式生成脚本结果与文档提交：`b7fd4030`、`0ae08950`；见 `docs/fork/upstream-retirement-batch2.tsv`。
- 候选的最终整审仍退回：`a60973bb`（b7fd）→ `9a0d21be`（0ae）两 HIGH；最终 `VERIFIED_CI` 与整审
  都不存在（报告 06）。

## 3. 作者/独立复核记录速查（非本知识提交执行）

| 范围 | 代表性命令/测试 | 记录结果（仅所引 SHA） | 未证 / 备注 |
|---|---|---|---|
| guard 反例 | `route/packet_destination_guard_adversarial_test.go`（`TestR33Guard*`） | ab65 3 HIGH 红 → 605f 绿；独立 PASS focused 2.339 s / WSL race 7.514 s；作者 route full 460.198 s | 只有主机 loopback，TTL/remote-resolving 限制见 03 |
| guard 组合/对象链 | `..._generation_test.go`、`..._fakeip_e2e_test.go`、`..._topology_test.go`、`..._copy_paths_test.go` | b332→633b PASS；a71ed/cf167 独立 focused 2.630 s / race 7.533 s；route full 471.394 s EXIT0 | **9a0d21be 2 HIGH** 未修；最终 CI 未定 |
| MASQUE | `transport/masque`、`transport/http`、`option`、真实 reference loopback | c3b670bd/a67cf838/79234513 独立 PASS；F05 两载 Windows loopback PASS；官方参考 loopback 约 85 s | 真实外网/VPS/物理 TUN/切换/新 fuzz 未验；1MiB→64KiB 头限制旧差异等边界在 04 |
| Naive | `protocol/naive` 定向 + tags/race/vet；真实 Chromium TLS H2 loopback（Cronet f05d） | `c55a695` 独立 PASS；f05d 仅 source PASS | Cronet f05d 未发布/未消费；官方 Naive/H3/外部 peer 未证 |
| TrustTunnel | `transport/trusttunnel`、官方 endpoint loopback | `a30758fb` 独立 PASS；full tags 约 68 s、protocol 0.585 s、race、vet；官方 H2/H3 大多 PASS | 官方 H3 halfclose EOF 5 s 超时；ICMP/HTTP1.1；真实外网/长时未验 |
| XHTTP | `transport/v2rayxhttp` tags/race/vet；官方 Xray 矩阵 | e884fe7e 独立 PASS；full 约 30 s、race 约 32 s；官方 12 个环境/24 次 0 fail/0 mismatch，rotate 2 次 0 fail | 真实 CDN/REALITY/丢包乱序/长期未证；O1 未决 |
| H1/H2/TUIC 容量 | sing-quic H1/H2/TUIC 测试（外部依赖 pin `616b6cc0`） | H1 full/race/vet/count3、H1/H2/TUIC 组合独立 PASS；H2 512×4096 等预算边界记录 | 无真实 H1 长时攻击；empty udpConnMap cap 未加；无真实 peer 矩阵 |
| Mieru | `protocol/mieru`、`option/mieru.go`、SDK 默认/opt-in/热更新 | 默认 UDP 禁、TCP E2E、mixed、热更新、opt-in gate 复核 PASS；内核 0ae pin 测试记录 | 新安全 UDP 未完成；`NewPacketUnderlay` 绕过；真实 mita 外部互通未验 |
| 经典协议 | Trojan/vmess/vless/shadowsocks/shadowsocks2/wireguard 相应 fork 测试 | 846187ef/0fd6b495/22b76cd/0683bfcb/20c14314 最终复核 PASS；sing-quic 1de6b458 独立 PASS | 各合法边界与外部 peer 有限；中间失败 commit 见 04；物理 UDP/AWG 未验 |
| 零长度 UDP/缓冲区 | sing `c9c5041c`、route CopyPacket/waiter/batch、真实 MASQUE zero-length | 独立复核 PASS；Windows/WSL loopback；wrapper 删除复核 PASS | Darwin/BSD/POSIX 仅 WSL；真实设备未验 |
| CI/test-only | `04368758`、`eb2b915`、`a6b475ff`、`acb934e4` | 台账的定向/复跑记录（process euid、GOAWAY、H3 -count300 等）见 01/04 与台账 | 不是最终 CI；候选 0ae 仅 4 个 completed success、4 个 in_progress（见上） |

**本知识提交自己的只读验证**（仅证明文档一致性/引用/格式，不是运行代码测试）：

- `python scripts/ci/check-knowledge-facts.py --repo .`：**PASS**（tree version 0.1.65，scoped target
  declared，55 项矩阵 intact；仅证明其声明的入口/目录检查范围）；
- `python scripts/ci/check-release-pages.py`：**PASS**（210 links resolved、54 version pages；候选
  没有新版本页，旧版保持不变）；
- `git diff --check` / 本地链接与路径核对（以最终提交说明为准）。
- 这些门禁仅覆盖其 docstring 声明的事项，不证明模块结论或测试真的重跑。

## 4. 原始证据位置（外部）

- 真实台账：`C:\Deepseek\.codex-collab\JiejieBox-全仓上游吸收与正式消费-2026-12-17\执行状态与验收台账.md`
  （本次编辑基于 2026-12-21 07:46 的 2947 行快照；之后仍会增长，最终以 final 更新）。
- Codex 回执/会诊：`C:\Deepseek\.tools\absorb-20261220\logs\codex-r26-*.md`（复制清单见 `evidence/README.md`）。
- guard 复核：`C:\Deepseek\logs\lane-main-routing-r26-guard\`（`AUDIT.md`、`VALIDATION-ROUND35.md`、
  `VALIDATION-ROUND36.md`、`evidence\r35-*.log`、`r36-*.log`）。
- 其它 lane 日志：`C:\Deepseek\logs\lane-proto-*`、`lane-f04`、`lane-ci-r25-fail` 等；
  大日志未全部复制入库，保留路径/时间/run ID/摘要；需要时以原文件/最终台账读回。
- 机器可读 pin/run 事实：`release/source-lock.json`、`release/pin-runs.json`、`release/dependencies.json`。
  `pin-runs` 覆盖的是已记录 run；候选 final 是否被覆盖要等 final CI/check-pin-runs，不拿旧记录冒充。
- 本候选的 `release/source-lock.json` pin 数 13 go + 3 clients；`nested[].pinned=null`（dashboard
  3b6d4ee 来自 BASELINE/子仓读回，不当锁字段）。
