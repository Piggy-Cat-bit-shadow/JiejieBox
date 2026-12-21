# 验证与 CI 证据索引（候选 605d24e228 / 0.1.66 候选；非最终）

> **v0.1.66 已正式发布（2026-12-21T11:14:32Z）**：annotated tag `v0.1.66` object `fced0a9816ad40e7441543ff93926f5421da440b` → peeled `1d022440784ca5c19917b4c08907950f2a0dd052`；Kernel release run **50782264159** success；GitHub Release 非 draft/非 prerelease，**11 项附件**。正式版本页见 [releases/v0.1.66.md](../../releases/v0.1.66.md)，发布事实见 [ci-release.md](../../modules/ci-release.md)。Satelite v0.1.66 已公开发布并回读（run 50788976756 success；Release 2026-12-21T11:39:02Z；5 附件；app 0.1.66/code78；client 67c3b9e）；TestFlight preflight 50790918802 + upload 50791347628 completed/success（iOS 与 macOS 均已上传，build 202612211133；SFI 11:41:25Z/SFM 11:48:11Z）；仅上传层已验，Apple-side processing/TestFlight 内部测试组未确认；以下 140b/596 段是发布前历史过程，以本公开事实为准。

> 固定坐标：`testing` 候选 **`605d24e22869da6e3a89a828444c6bc05b3a5bc2`**（**0.1.66 候选，未发布**）。
> 本页区分「作者/独立复核的台账记录」「本知识提交读到的源码/锁」「fe13 08:56:56 的 CI 快照」
> 与「尚未执行的最终门禁」。任何一项都不是 `VERIFIED_DEVICE` 或最终通过。**三类提前源码审
> 仍有效**（main `79ebbed8` on af9c；protocol `de85f1c7`；deps `12fa1d34`）；之后 a5d/ce497/fe13
> 只改 Cronet pin/版本/source-lock 元数据，没有改写被审运行时源码；不自动成为最终整项目终审。

## 1. 证据层级与读法

- **VERIFIED_SOURCE / VERIFIED_GIT**：本知识提交读到的 fe13 树文件、符号、`release/source-lock.json`
  （release_version=0.1.66）、`go.mod` 等；不重跑测试。
- **VERIFIED_UNIT / VERIFIED_INTEGRATION / VERIFIED_INTEROP**：作者或独立复核在指定 SHA/主机上的
  记录（多为 Windows 本机、WSL、loopback、真实 reference binary loopback）。它们在外部台账与
  日志原件中，本目录 `evidence/` 只库存关键回执/摘要（见 [evidence/README.md](evidence/README.md)）。
- **VERIFIED_CI**：必须有实际 run ID + 同一 SHA + 结论回读，且只覆盖该 job/该 SHA。fe13 08:56
  的 in_progress/pending、0ae 07:53 的历史快照都不是 final 的 `VERIFIED_CI`。
- **UNVERIFIED / BLOCKED_BY_ENVIRONMENT**：真机、物理 NIC/TUN、移动切换、长期压力、外网等。
- 「独立复核 PASS/REJECT」是评审记录，不是 §16 标签；每个 PASS 只限该回复点名的 SHA。
- `verify-evidence/**` 按自身规则 stale，不引用。`KNOWLEDGE` PASS 只等于其声明覆盖的检查。

## 2. 候选 CI 状态与快照（均非最终）

### 2.0-final 596 快照（2026-12-21 10:17 +08；CI 已过、final review 退回）

- **固定候选 596**：`596272a1acf77d46fab3a60690ce5eeeff640e08`（树内容等于 605 代码树 +
  KNOWLEDGE 文档；testing，未发布）。其 **Verify run 50707024277 attempt 2 success**（attempt 1
  verify job 因 Go proxy 取 `github.com/pierrec/lz4/v4@v4.1.26` TLS timeout 失败，属网络瞬时；
  race attempt1 success；只重跑失败 job 的 attempt2 后 verify+race 均 success）。
  Android libbox binding manual run **50707045687 success**；Release contract **50707028253
  success**；Upstream guard **50706821888**、Maintenance ledger **50706821681**、Android Core
  ARM64 **50706821675** success。上述为该固定 596 的 CI 记录，**不是发布的替代，也不是最终
  整项目审核通过**。
- 最终整专项 review 已回复**退回**（id `63841103-ec1b-4792-a14f-50c7435c5687`），五组整改
  包括 r1–r23 KB 覆盖（本目录 09 附录补全）、Dashboard 正式消费差额、F10/native 确定性验证、
  Q05 组合/准入证据与最终分母对账；后续候选可能变化，届时重跑/重读 CI，不沿用 596 的绿。
- **140b637105 整改快照（10:55 +08，final candidate 仍待定）**：29f992 消费 Dashboard
  `1822cfc4f591`→Desktop `959c23c0cc3b` 并写 source-lock nested pin；dashboard standalone
  本地 install/generate/lint/lint:css/140 tests/build PASS，remote Deploy run 50716818016
  success@exact1822（install/generate/tsc/vite/pages hash match）；GitHub fork CI auto push/PR
  未运行，本地命令不冒充 remote CI。F10 真实 QUICHE fake-clock 报告
  `C:\Deepseek\.tools\absorb-20261220\logs\lane-cronet-native\f10-quiche-fakeclock-REPORT.md`
  new28/28 old26/26，independent PASS scoped；完整 GN/GTEST/Windows 重编未做、DF04 timing
  INCONCLUSIVE。Q05 test 81ccb/f053、sing-quic e70ba（c67d 消费）、main fb20→dfc048、d55→140b；
  Q05 current candidate prod 12.264/count3 36.496/race 16.467 s PASS。**尚无新候选 CI/最终
  review 通过**。

### 2.0 当前最终候选 `605d24e228`（2026-12-21 09:16:32 +08 读数）

- `gh run list --repo Piggy-Cat-bit-shadow/JiejieBox --commit 605d24e22869da6e3a89a828444c6bc05b3a5bc2
  --limit 30` 返回 **6 条**，全部 `event=push`、`headSha=605d24e228`；`origin/testing=605d24e228…`。

| run ID | workflow / name | 09:16 状态 |
|---|---|---|
| 50706030526 | Android Core ARM64 | completed / success |
| 50706030544 | Maintenance ledger | completed / success |
| 50706030584 | Release contract verification | completed / success |
| 50706030557 | Upstream merge guard | completed / success |
| 50706030489 | Android libbox binding | in_progress |
| 50706030606 | Verify | in_progress |

- **Android rebind 已完成（非 in_progress）**：a9f4fa63fb 把 ce49712b 双 producer 绑定到 client
  **af094c33ed02f446db8b1d7be785715f8cd78016**（ARM64 run 50703653023、x86_64 run 50703656794，
  均 success）；`release/android-libbox-binding.json` 更新，lock_sha256 d1f6b079…、build_inputs.digest
  **210f4f8dbce92e0aa350c5c25ebc9e84ffb027873b79facacbb6ef4f03c31b1e**、lock digest
  **0f2f0c6bf03e**；bind/verify 全链 PASS。240e 更新 BASELINE pin；9ea 观察 rebind tip。
  AAR sha256：ARM64 main 5d33d3ba…/legacy 72edff55…；x86_64 main ba215141…/legacy 2bf380af…。
- **pin-runs 覆盖（offline）**：`python scripts/ci/check-pin-runs.py --repo .` **PASS**，当前 lock
  digest **0f2f0c6bf03e** 每条 pin 由 executed run **50705699834** 覆盖（head b7ab0a2c05，
  Release contract success）；`605d24e228` 将 run 记入 pin-runs。前序 `8769e1633d` 记 run
  50704093524（head fe13，旧 lock 983e9d8f…）；旧记录不覆盖当前 lock。
- **三类提前源码审仍有效**：协议 `de85f1c7`、依赖 `12fa1d34`、主仓 `79ebbed8`（af9c）；之后
  Cronet/version/source-lock/Android rebind/pin-run 元数据未改被审运行时源码。**仍非最终整项目终审。**
- **Cronet（已成功并消费）**：run 50700096671 success；main 0419d737→build 782738344ee5→go
  86ab484d435f；root/all pin 86ab；native 29 个仍 42b76a07535c/956013155a1e；旧 01801 归档；
  独立 consumer review PASS a5d；tagged naive tests 2.564 s。
- **ce497 初次 CI Maintenance 失败**（release_version 0.1.65）已由 fe13 只改 source-lock 0.1.66
  修复；当前 09:16 看到 4 success/2 in_progress，**final Verify/Android binding 未回读完成，不能
  写最终 CI 通过**。

> 上节是 **605 当时**的 09:16 过程快照；596 的最终状态以上方 2.0-final 为准。保留旧快照用于
> 说明失败分型与不借用旧绿。

### 2.1 历史 candidate 快照（不作为 final）

- 0ae 07:53:42 的 8 条 `push` run（台账原记录）：50696549239 Verify in_progress、50696549257
  Maintenance ledger completed success、50696549274 Upstream merge guard completed success、
  50696549219 Android Core ARM64 in_progress、50696549406 Android libbox binding in_progress、
  50696549302 Release contract verification completed success、50696549241 linux-netns-verify
  completed success、50696549297 Mobile contract verification in_progress。
- fbf 08:04:50 与 af9c 08:29:59 的 `gh run list --commit` 都返回 0 行；当时 origin/testing 仍 0ae。
- **fbf `fbf38d4e6d` 的 pin-run metadata**：`release/pin-runs.json` parent_runs 新增 Run
  `50696549302`（head 0ae，同 lock 708da3e4a41b，success）；offline `check-pin-runs` PASS 只覆盖
  该 run。fe13 的 lock/pin-runs 尚待 final verify，旧记录不自动覆盖新锁。

### 2.2 更早失败分型（仅用于说明，不借用旧绿）

- r24 8e852：`./common/redir` 测试无 workflow；Android binding 等 final AAR；Maintenance TSV 漂移。
- r25 a373：`common/process` euid 写死 42（`eb2b915e` test-only 修）；TrustTunnel GOAWAY 5 s 是
  wrapper/legacy 状态差异（`a6b475ff` test-only）；H3 reset-order 等待被 defer stop 取消（`acb934e4`
  test-only）；`common/redir` 缺 workflow（`04368758`）。
- b7fd：Verify 仅 check-pin-runs 无覆盖 fail；Maintenance/upstream guard/kernel-verify 有 success；
  Android binding 预期失败。**这些不是 fe13 结果**。
- 维护台账/TSV 文档提交：`b7fd4030`、`0ae08950`、`b734d46587`（docs-only）。
- Cronet 失败路径（保留为负例）：reuse-only run `50697353301` 被 `validateNativeRefreshEvidence`
  拒绝（metadata-only）；真实重建五目标 `50697913241` 也失败（android_amd64 native bytes 与
  origin/go 相同）。之后显式 go_only 模式 `0419d737` 的 `50700096671` 才 success。

## 3. 作者/独立复核记录速查（非本知识提交执行）

| 范围 | 代表性命令/测试 | 记录结果（仅所引 SHA） | 未证 / 备注 |
|---|---|---|---|
| guard 反例 | `route/packet_destination_guard_adversarial_test.go` | ab65 3 HIGH 红 → 605f 绿；独立 PASS focused 2.339 s / WSL race 7.514 s；full 460.198 s | 只有主机 loopback |
| guard 组合/对象链 | `..._generation_test.go`、`..._fakeip_e2e_test.go`、`..._topology_test.go`、`..._copy_paths_test.go` | b332→633b PASS；a71ed/cf167 focused 2.630 s/race 7.533 s；471.394 s EXIT0 | 初版被 9a0d21be 两 HIGH 退回 |
| r37 FakeIP 永久 ownership | `fakeip_return_attribution_test.go` | `2b4ca0a3`→`daaa0f6e2e`：focused 2.622 s/WSL race 8.154 s；full 471.023 s EXIT0 | 后又被 r38/r39 补 single-target fallback ownership/flag |
| r38/r39 fallback ownership/flag | `TestFakeIPNATSingleTargetFallbackRegistersOwnershipBeforeDelivery`、`TestFakeIPNATFullTableRefusesUntrackedSingleTargetFallback`、`TestR39FallbackIdentityUploadMustDisableFallback` | r38 `4692d81b`→`2830b4f8ca`、r39 `422f4327`→`af9c90269b`；focused 2.707 s/race 7.793 s/full 471.860 s EXIT0；独立 PASS；主仓提前源码审 `79ebbed8` 通过 | 仍非最终整项目终审；fe13 未改运行时代码 |
| Cronet Go-only 消费 | `go test -tags with_naive_outbound,with_purego ./protocol/naive`（记录 2.564 s）、root build/tidy/list/verify | run 50700096671 success；go 86ab484d435f；root/all pin 86ab；29 native lib 不变；独立 consumer review PASS a5d | final CI/真实网络/真机未验 |
| MASQUE | `transport/masque`、`transport/http`、`option`、reference loopback | c3b670bd/a67cf838/79234513 独立 PASS；F05 Windows loopback PASS；reference loopback 约 85 s | 真实外网/VPS/物理 TUN/切换/新 fuzz 未验 |
| Naive / XHTTP | `protocol/naive`、`transport/v2rayxhttp`；官方 Xray 矩阵 | `c55a695` 独立 PASS；`e884fe7e` 独立 PASS；Xray 12 环境/24 次 0 fail/0 mismatch | 真实 CDN/REALITY/丢包乱序/长期未证；O1 未决 |
| TrustTunnel | `transport/trusttunnel`、官方 endpoint loopback | `a30758fb` 独立 PASS；full tags 约 68 s；官方 H2/H3 大多 PASS | 官方 H3 halfclose EOF 5 s 超时；ICMP/HTTP1.1；真实外网/长时未验 |
| H1/H2/TUIC 容量 | sing-quic H1/H2/TUIC 测试（pin `616b6cc0`） | H1 full/race/vet/count3 与组合独立 PASS；H2 512×4096 等预算边界 | 无真实 H1 长时攻击；empty udpConnMap cap 未加 |
| Mieru | `protocol/mieru`、`option/mieru.go`、SDK 默认/opt-in/热更新 | 默认 UDP 禁、TCP E2E、mixed、热更新、opt-in gate 复核 PASS；内核 fe13 pin 测试记录 | 新安全 UDP 未完成；`NewPacketUnderlay` 绕过；真实 mita 互通未验 |
| 经典协议 | Trojan/vmess/vless/shadowsocks/shadowsocks2/wireguard 对应 fork 测试 | 846187ef/0fd6b495/22b76cd/0683bfcb/20c14314 最终复核 PASS；sing-quic 1de6b458 独立 PASS | 外部 peer/物理 UDP/AWG 未验；中间失败 commit 见 04 |
| 零长度 UDP/缓冲区 | sing `c9c5041c`、route CopyPacket/waiter/batch、真实 MASQUE zero-length | 独立复核 PASS；Windows/WSL loopback；wrapper 删除复核 PASS | Darwin/BSD/设备未验 |
| CI/test-only | `04368758`、`eb2b915`、`a6b475ff`、`acb934e4` | 台账的定向/复跑记录见 01/04 与台账 | 不是最终 CI |

**本知识提交自己的只读验证**（不是运行代码测试）：`check-knowledge-facts.py`、`check-release-pages.py`、
`git diff --check`、本地链接检查；结果记于提交说明。这些门禁只覆盖其声明范围。

## 4. 原始证据位置（外部）

- 真实台账：`C:\Deepseek\.codex-collab\JiejieBox-全仓上游吸收与正式消费-2026-12-17\执行状态与验收台账.md`
  （本次编辑基于 2026-12-21 08:56 工作副本 827951 B；之后仍增长，最终以 final 更新）。
- Codex 回执/会诊：`C:\Deepseek\.tools\absorb-20261220\logs\codex-r26-*.md`（清单见 `evidence/README.md`）。
- guard：`C:\Deepseek\logs\lane-main-routing-r26-guard\`（`AUDIT.md`、`VALIDATION-ROUND35..39.md`、`evidence\r35-*`/`r36-*`/`r37-*`/`r39-*`）。
- Cronet：`C:\Deepseek\.tools\absorb-20261220\logs\lane-cronet-gate\round27-goonly\`、
  `lane-review-net-r23\cronet-goonly-*`、`cronet-r26-publish-fail*.log`；publish run `50700096671`。
- 机器可读：`release/source-lock.json`（release_version 0.1.66、go 13+client3、Cronet root/all 86ab）、
  `release/pin-runs.json`、`release/dependencies.json`、`release/cronet-source-revisions.txt`。
  pin-runs 已记录的 fbf run 50696549302 是旧 lock/旧 head；af9c/fe13 是否覆盖仍要 final CI 回读。
- `nested[].pinned=null`（dashboard 3b6d4ee来自 BASELINE/子仓读回，不当锁字段）。
