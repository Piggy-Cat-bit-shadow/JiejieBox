# 验证与 CI 证据索引（候选 af9c90269b；非最终）

> 固定坐标：`testing` 候选 **`af9c90269bc548e37152741528dd997fbd7ffe60`**（未发布）。
> 本页区分「作者/独立复核的台账记录」「本知识提交实际读到的源码/锁」「0ae 07:53 / fbf 08:04 /
> af9c 08:29:59 的 run 查询与 pin-run 记录」与「尚未执行的最终门禁」。任何一项都不是
> `VERIFIED_DEVICE` 或最终通过。**三类提前源码审已通过**（main `79ebbed8` on af9c；protocol
> `de85f1c7`；deps `12fa1d34`），但它们不是最终整项目终审。

## 1. 证据层级与读法

- **VERIFIED_SOURCE / VERIFIED_GIT**：本知识提交读到的 af9c 树文件、符号、`release/source-lock.json`、
  `go.mod`、`docs/fork` 等；不重跑测试。
- **VERIFIED_UNIT / VERIFIED_INTEGRATION / VERIFIED_INTEROP**：作者或独立复核在指定 SHA/主机上的
  记录（多为 Windows 本机、WSL、loopback、真实 reference binary loopback）。它们在外部台账与
  日志原件中，本目录 `evidence/` 只库存少量关键回执/摘要（见 [evidence/README.md](evidence/README.md)）。
- **VERIFIED_CI**：必须有实际 run ID + 同一 SHA + 结论回读，且只覆盖该 job/该 SHA。下列 0ae
  07:53 快照或 fbf/af9c 查询都不是 final 的 `VERIFIED_CI`。
- **UNVERIFIED / BLOCKED_BY_ENVIRONMENT**：真机、物理 NIC/TUN、移动切换、长期压力、外网等。
- 「独立复核 PASS/REJECT」是评审记录，不是 §16 标签；每个 PASS 只限该回复点名的 SHA。
- `verify-evidence/**` 按自身规则 stale，不引用。`KNOWLEDGE` 任何 PASS 都只等于它声明覆盖的检查。

## 2. 候选 CI 状态与快照（均非最终）

### 2.0 当前 r25 目标 `af9c90269b`（2026-12-21 08:29:59 +08 读数）

- `gh run list --repo Piggy-Cat-bit-shadow/JiejieBox --commit af9c90269bc548e37152741528dd997fbd7ffe60
  --limit 20 --json databaseId,name,workflowName,status,conclusion,event` **返回 0 行**；同一时点
  `git ls-remote origin refs/heads/testing` 仍返回 `0ae0895083…`。即 af9c 当时是 lead/本地 r25
  目标，尚无远端 run；**af9c 的 Verify/最终 CI 未回读、pending**。
- 前一个 `fbf38d4e6d`（08:04:50 查询）也是 0 行；它只把 **Release contract verification run
  `50696549302`** 加入 `release/pin-runs.json` 的 `parent_runs`：`head_sha=0ae0895083…`、push、
  success；lock digest 与当前 pin 集 `708da3e4a41b` 相同。台账记录 offline `check-pin-runs.py`
  **PASS 只覆盖此 run**。这不是 af9c 的 Verify/最终 CI；af9c 的 pin-runs verify 仍待 final。
- **三类提前源码审已通过**：协议 `de85f1c7`（source pass）+ 依赖 `12fa1d34`（source pass）+ 主仓
  `79ebbed8`（candidate af9c；FakeIP 永久 ownership、r38/r39 fallback ownership/flag 闭合与
  generation 契约）。它们只是源码批，不是最终整项目终审；仍待 Cronet 新 go pin、版本号 `0.1.66`、
  Android producers/rebind、final CI/pin-runs verify、最终整项目 review。
- **Cronet（08:30 读数）**：f05d source PASS；reuse-only `50697353301` 与真实五目标重建
  `50697913241` 都被 `validateNativeRefreshEvidence` 拒绝（`android_amd64` bytes 与 origin/go
  相同）；显式 `go_only` 模式源 `0419d737` 复核 PASS，publish run **`50700096671`**（head 0419d，
  go_only=true，reuse 50697913241）为 **in_progress**；go 发布线仍 `01801c0821fb`、**pin 未更新**。

### 2.1 前一候选 0ae 的 CI 快照（2026-12-21 07:53:42 +08:00 实读，历史）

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

**不要把这个快照写成最终 CI**：它只说明 0ae 该时刻的 run 状态；final SHA 会重跑/更新。没有任何
final Verify/CI 回读记录。后续以 final SHA 的新 run 为准。

### 2.2 前面的候选 CI 记录（仅用于说明失败分型，不能借用）

- r24 `8e852` 首轮验证暴露 3 类准备问题：`./common/redir` 增加了测试但无 workflow 运行；Android
  binding 因 final AAR 未重建/重绑而预期失败；Maintenance ledger TSV 与树漂移。
- r25 a373 的失败：`common/process` miss-cache 测试把 euid 写死 42；TrustTunnel GOAWAY 5 s 超时是
  stdlib wrapper 与 legacy state 差异（`a6b475ff` test-only 修）；H3 reset-order 等待的 AfterFunc 被
  `defer stop()` 取消（`acb934e4` test-only 修）；`common/redir` workflow（`04368758`）。
- b7fd 记录：Maintenance ledger / Upstream merge guard / linux-kernel-verify success；Verify 仅
  `check-pin-runs` 失败（无覆盖）；Android binding 仍预期失败。**这些不是 af9c 的结果**。
- 维护台账/TSV 的正式生成脚本结果与文档提交：`b7fd4030`、`0ae08950`；见
  `docs/fork/upstream-retirement-batch2.tsv`。
- 整审链：`a60973bb`（b7fd）暂缓 → `9a0d21be`（0ae）两 HIGH → `393a0b1e`（fbf）仍余 single-target
  fallback → r38 `4692d81b`→主仓 `2830b4f8ca` 又被复核抓出 flag 旁路 → r39 `422f4327`→主仓
  `af9c90269b` 闭合 → **`79ebbed8`（af9c）通过**。最终整项目终审仍未进行。

## 3. 作者/独立复核记录速查（非本知识提交执行）

| 范围 | 代表性命令/测试 | 记录结果（仅所引 SHA） | 未证 / 备注 |
|---|---|---|---|
| guard 反例 | `route/packet_destination_guard_adversarial_test.go`（`TestR33Guard*`） | ab65 3 HIGH 红 → 605f 绿；独立 PASS focused 2.339 s / WSL race 7.514 s；route full 460.198 s | 只有主机 loopback，TTL/remote-resolving 限制见 03 |
| guard 组合/对象链 | `..._generation_test.go`、`..._fakeip_e2e_test.go`、`..._topology_test.go`、`..._copy_paths_test.go` | b332→633b PASS；a71ed/cf167 focused 2.630 s/race 7.533 s；471.394 s EXIT0 | 初版被 `9a0d21be` 两 HIGH 退回；见 r37 行 |
| r37 FakeIP 永久 ownership | `fakeip_return_attribution_test.go` | `2b4ca0a3`→`daaa0f6e2e`：独立 focused PASS 2.622 s/WSL race 8.154 s；full route 471.023 s EXIT0；永久表/512 硬上限/TTL 只 reply window/无多目标 fallback/Close | 393a0b1e 后仍有 fallback ownership 一项 → r38/r39 |
| r38/r39 fallback ownership/flag | `TestFakeIPNATSingleTargetFallbackRegistersOwnershipBeforeDelivery`、`TestFakeIPNATFullTableRefusesUntrackedSingleTargetFallback`、`TestR39FallbackIdentityUploadMustDisableFallback` | r38 `4692d81b`→`2830b4f8ca` 交付前登记 ownership/满表拒/UpdateDestination 旧 key；r39 `422f4327`→`af9c90269b` 置 `hasNonOriginRequest` 关闭旁路；focused 2.707 s/race 7.793 s/full route 471.860 s EXIT0；独立 PASS | **主仓提前源码审 79ebbed8（af9c）通过**；非最终整项目终审 |
| MASQUE | `transport/masque`、`transport/http`、`option`、真实 reference loopback | c3b670bd/a67cf838/79234513 独立 PASS；F05 两载 Windows loopback PASS；官方参考 loopback 约 85 s | 真实外网/VPS/物理 TUN/切换/新 fuzz 未验；1MiB→64KiB 头限制旧差异等边界在 04 |
| Naive | `protocol/naive` 定向 + tags/race/vet；真实 Chromium TLS H2 loopback（Cronet f05d） | `c55a695` 独立 PASS；f05d 与 go_only 模式 `0419d737` 只 source PASS | publish run 50700096671 在途，Cronet 未发布/未消费/pin 未更新；官方 Naive/H3/外部 peer 未证 |
| TrustTunnel | `transport/trusttunnel`、官方 endpoint loopback | `a30758fb` 独立 PASS；full tags 约 68 s、protocol 0.585 s、race、vet；官方 H2/H3 大多 PASS | 官方 H3 halfclose EOF 5 s 超时；ICMP/HTTP1.1；真实外网/长时未验 |
| XHTTP | `transport/v2rayxhttp` tags/race/vet；官方 Xray 矩阵 | e884fe7e 独立 PASS；full 约 30 s、race 约 32 s；官方 12 个环境/24 次 0 fail/0 mismatch，rotate 2 次 0 fail | 真实 CDN/REALITY/丢包乱序/长期未证；O1 未决 |
| H1/H2/TUIC 容量 | sing-quic H1/H2/TUIC 测试（外部依赖 pin `616b6cc0`） | H1 full/race/vet/count3、H1/H2/TUIC 组合独立 PASS；H2 512×4096 等预算边界记录 | 无真实 H1 长时攻击；empty udpConnMap cap 未加；无真实 peer 矩阵 |
| Mieru | `protocol/mieru`、`option/mieru.go`、SDK 默认/opt-in/热更新 | 默认 UDP 禁、TCP E2E、mixed、热更新、opt-in gate 复核 PASS；内核 af9c pin 测试记录 | 新安全 UDP 未完成；`NewPacketUnderlay` 绕过；真实 mita 外部互通未验 |
| 经典协议 | Trojan/vmess/vless/shadowsocks/shadowsocks2/wireguard 相应 fork 测试 | 846187ef/0fd6b495/22b76cd/0683bfcb/20c14314 最终复核 PASS；sing-quic 1de6b458 独立 PASS | 各合法边界与外部 peer 有限；中间失败 commit 见 04；物理 UDP/AWG 未验 |
| 零长度 UDP/缓冲区 | sing `c9c5041c`、route CopyPacket/waiter/batch、真实 MASQUE zero-length | 独立复核 PASS；Windows/WSL loopback；wrapper 删除复核 PASS | Darwin/BSD/POSIX 仅 WSL；真实设备未验 |
| CI/test-only | `04368758`、`eb2b915`、`a6b475ff`、`acb934e4` | 台账的定向/复跑记录（process euid、GOAWAY、H3 -count300 等）见 01/04 与台账 | 不是最终 CI；0ae 有 4 个 completed success/4 in_progress；fbf/af9c 查询无 run |

**本知识提交自己的只读验证**（仅证明文档一致性/引用/格式，不是运行代码测试）：

- `python scripts/ci/check-knowledge-facts.py --repo .`：**PASS**（tree version 0.1.65，scoped target
  declared，55 项矩阵 intact；仅证明其声明的入口/目录检查范围）；
- `python scripts/ci/check-release-pages.py`：**PASS**（候选无新版本页，旧版保持不变）；
- `git diff --check` / 本地链接与路径核对（结果记于提交说明）。
- 这些门禁仅覆盖其 docstring 声明的事项，不证明模块结论或测试真的重跑。

## 4. 原始证据位置（外部）

- 真实台账：`C:\Deepseek\.codex-collab\JiejieBox-全仓上游吸收与正式消费-2026-12-17\执行状态与验收台账.md`
  （本次编辑基于 2026-12-21 08:22 的工作副本 825384 B；之后仍会增长，最终以 final 更新）。
- Codex 回执/会诊：`C:\Deepseek\.tools\absorb-20261220\logs\codex-r26-*.md`（复制清单见 `evidence/README.md`）。
- guard 复核：`C:\Deepseek\logs\lane-main-routing-r26-guard\`（最新 `AUDIT.md`、`VALIDATION-ROUND35.md`、
  `VALIDATION-ROUND36.md`、`VALIDATION-ROUND37.md`、`VALIDATION-ROUND38.md`、`VALIDATION-ROUND39.md`
  与 `evidence\r35-*`/`r36-*`/`r37-*`/`r39-*`）。Codex 主仓回执 `codex-r26-main-batch-r4-reply.md`
  （2026-12-21 08:22：`79ebbed8` 主仓提前审通过）。Cronet 证据 `cronet-r26-publish-fail2.log` 等。
- 其它 lane 日志：`C:\Deepseek\logs\lane-proto-*`、`lane-f04`、`lane-ci-r25-fail`、`lane-cronet-gate` 等；
  大日志未全部复制入库，保留路径/时间/run ID/摘要；需要时以原文件/最终台账读回。
- 机器可读 pin/run 事实：`release/source-lock.json`、`release/pin-runs.json`、`release/dependencies.json`。
  `pin-runs` 覆盖的是已记录 run（fbf 的 50696549302 对应 head 0ae）；af9c/final 是否被覆盖要等 final
  CI/check-pin-runs，不拿旧记录冒充。
- 本候选的 `release/source-lock.json` pin 数 13 go + 3 clients；`nested[].pinned=null`（dashboard
  3b6d4ee 来自 BASELINE/子仓读回，不当锁字段）。
