# P3-TUN testing 最终候选知识归档（2026-12-21）

> **v0.1.66 已正式发布（2026-12-21T11:14:32Z）**：annotated tag `v0.1.66` object `fced0a9816ad40e7441543ff93926f5421da440b` → peeled `1d022440784ca5c19917b4c08907950f2a0dd052`；Kernel release run **50782264159** success；GitHub Release 非 draft/非 prerelease，**11 项附件**。正式版本页见 [releases/v0.1.66.md](../../releases/v0.1.66.md)，发布事实见 [ci-release.md](../../modules/ci-release.md)。Satelite v0.1.66 已公开发布并回读（run 50788976756 success；Release 2026-12-21T11:39:02Z；5 附件；app 0.1.66/code78；client 67c3b9e）；TestFlight preflight 50790918802 + upload 50791347628 completed/success（iOS 与 macOS 均已上传，build 202612211133；SFI 11:41:25Z/SFM 11:48:11Z）；仅上传层已验，Apple-side processing/TestFlight 内部测试组未确认；以下 140b/596 段是发布前历史过程，以本公开事实为准。

> **140b 整改快照**：canonical worktree `140b637105f867f8227f31b8080a891b99d71ace`；Dashboard 官方消费链闭合、F10 fake-clock scoped PASS、Q05/P3-FX 整改见 06 §0.1；最终 candidate/CI 未固定，未发布。

> **596 候选快照（2026-12-21 10:17 +08）**：当前目标 596272a1acf77d46fab3a60690ce5eeeff640e08（树=605 代码+KNOWLEDGE 文档）；final CI 已过，最终 review 退回/未发布；后续候选可能再变。r1–r23 早期覆盖已由 09 附录补全。

> **状态：最终候选快照，PARTIAL；三类提前源码审通过，最终整项目 review/公开发布未完成。** 固定坐标为
> `testing` 最终候选 **`605d24e22869da6e3a89a828444c6bc05b3a5bc2`**（**0.1.66 候选，未声明占用、未发布**）。
> `release/JIEJIE_VERSION` 与 `release/source-lock.json` 的 `release_version` 已是 **0.1.66**，
> 但**没有 v0.1.66 tag、正式版本页、附件或 §43.3 发布事实**；公开版仍是 `v0.1.65`。本目录保存
> Debug 方法、逐轮台账化证据、口径、final CI/final review 门禁与 DRAFT 草稿；final CI 回读、
> 最终整项目 review 与公开回读后再更新页首和受影响结论，不改写已公开旧版本事实。

## 阅读地图

| 你想查 | 打开 |
|---|---|
| 本会话如何 Debug、红绿与独立复核的规则、典型陷阱 | [01-session-debug-playbook.md](01-session-debug-playbook.md) |
| r24 `8e852` → `605d24e228` 改了什么（60 commits）、每个变化落在哪个模块、覆盖与负例 | [02-r24-to-605d24e-delta-and-coverage.md](02-r24-to-605d24e-delta-and-coverage.md) |
| OPEN-26 逐数据报目的地 guard 的完整演进、反例、bench、r37–r39 FakeIP ownership/flags 闭合 | [03-packet-destination-guard.md](03-packet-destination-guard.md) |
| MASQUE/Naive/TrustTunnel/XHTTP/Mieru/Trojan/VMess/SS/SS2/WG/sing-quic 协议深审；Cronet Go-only 四层 | [04-protocol-audits-and-dependency-fixes.md](04-protocol-audits-and-dependency-fixes.md) |
| 证据等级、作者/复核记录速查、09:16 final CI 快照、Android producer/binding、pin-runs 与不借用旧 CI 规则 | [05-verification-and-ci-evidence.md](05-verification-and-ci-evidence.md) |
| final candidate 还要闭合什么：final CI 回读、最终整项目 review、发布回读 | [06-open-items-and-release-gates.md](06-open-items-and-release-gates.md) |
| **DRAFT** 0.1.66 版本页（不进入正式索引，未发布） | [07-DRAFT-release-page-v0.1.66.md](07-DRAFT-release-page-v0.1.66.md) |
| **DRAFT** 0.1.66 对外公告/更新日志草稿（未发布） | [08-DRAFT-release-notes-v0.1.66.md](08-DRAFT-release-notes-v0.1.66.md) |
| **r1–r23 早期覆盖回填附录**（逐仓/逐模块矩阵、反例根因、修复与消费） | [09-r1-r23-early-coverage-appendix.md](09-r1-r23-early-coverage-appendix.md) |
| 可入库的外部回执副本与来源清单 | [evidence/README.md](evidence/README.md) |

机制主落点见 [modules/README.md](../../modules/README.md)；当前暂定候选与 pin 见
[BASELINE.md](../../BASELINE.md)；待验收项见 [ACCEPTANCE.md](../../ACCEPTANCE.md) 与
[INVARIANTS.md](../../INVARIANTS.md)。

## 这一候选项已经记录了什么

- **三类提前源码审仍有效（源码批，不是最终整项目终审）**：协议 `de85f1c7`、依赖 `12fa1d34`、
  主仓 **`79ebbed8`**（candidate af9c）。其后 `b734d46587`、`a5d150719d`、`ce49712b06`、
  `fe13fc2764`、`8769e1633d`、`a9f4fa63fb`、`b7ab0a2c05`、`9ea5c7b7ca`、`240e574173`、
  `605d24e228` 仅文档/Cronet pin/版本/source-lock/Android rebind/pin-run 元数据，没有改写被审
  运行时源码；**最终整项目 review 仍未进行**。
- **逐数据报 guard / FakeIP 已闭合**：`daaa0f6e2e` 永久 ownership/512 硬上限/TTL 只 reply
  window/无多目标 fallback/Close；`2830b4f8ca` single-target fallback 交付前登记 ownership/满表拒/
  UpdateDestination 保留旧 key；`af9c90269b` shown non-origin identity / existing-entry 刷新
  立即置 `hasNonOriginRequest`，关闭 fallback 旁路。r39 focused 2.707 s/WSL race 7.793 s、
  full route 471.860 s EXIT0、独立 PASS；`79ebbed8` 源码审通过。
- **Cronet Go-only 发布成功并已消费（a5d）**：main `0419d737` → build `782738344ee5` → go
  **86ab484d435f**；run `50700096671`（go_only=true，reuse 50697913241）publish success。root
  canonical `v0.0.1-143.0.7499.109-2.0.20261221003209-86ab484d435f`，all
  `v0.0.0-20261221003209-86ab484d435f`。root/all replace 更新为 86ab；**29 个 native lib 未变**
  （五目标 42b76a07535c、其余 24 956013155a1e），不重编 Chromium/native；旧 go tip 01801c0821fb
  归档。独立 consumer review PASS a5d；tagged naive tests 2.564 s PASS。
- **Android rebind 已完成**：a9f4fa63fb 绑定 ce49712b 双 producer（ARM64 run **50703653023**、
  x86_64 run **50703656794**，均 success）到客户端 **af094c33ed02f446db8b1d7be785715f8cd78016**；
  binding `release/android-libbox-binding.json` 更新，`build_inputs.digest`
  **210f4f8dbce92e0aa350c5c25ebc9e84ffb027873b79facacbb6ef4f03c31b1e**，lock_sha256 d1f6b079…；
  bind/verify 全链 PASS；240e 更新 pin，9ea 观察 tip。AAR 主/legacy sha256 见报告 05。真机/设备未验。
- **版本 / 进给**：`ce49712b06` 版本→0.1.66，`fe13fc2764` source-lock `release_version`→0.1.66。
  `8769e1633d` 记入 Release contract run **50704093524**（head fe13）；`605d24e228` 记入
  **50705699834**（head **b7ab0a2c05**，success）。当前 lock digest **0f2f0c6bf03e** 的 offline
  `check-pin-runs` **PASS**（每条 pin 由 50705699834 覆盖）。**仍待 final CI 回读、最终整项目
  review、公开回读**；0.1.66 未公开，无 tag/正式版本页/发布事实。
- **未验边界**：Apple/Android 真机、macOS native-TUN、物理网卡/移动切换、真实外网、官方服务端
  全矩阵、长时/恶意 peer/压力等未验；不得拿本机/WSL loopback 或单元测试替代。

## 证据与口径

- 真实台账（外部工作区，非仓库文件）：
  `C:\Deepseek\.codex-collab\JiejieBox-全仓上游吸收与正式消费-2026-12-17\执行状态与验收台账.md`
  （本报告固定读取至 2026-12-21 08:56 的工作副本；之后 Android/ rebind、pin-run 的最终事实
  取自 git 提交与 `check-pin-runs.py` 实跑；台账后续仍会增长）。
- 依赖/source-lock 事实：605 候选树的 `release/source-lock.json`（release_version=0.1.66；
  13 go + 3 clients；Cronet root/all 86ab484d435f；Android af094c33）与 `go.mod`；最终发布回读后再重读。
- 外部回执：`C:\Deepseek\.tools\absorb-20261220\logs\`、`C:\Deepseek\logs\lane-main-routing-r26-guard\`、
  `C:\Deepseek\logs\` 等；库存副本与 SHA-256 见 [evidence/README.md](evidence/README.md)。
- 证据标签统一使用 `VERIFIED_SOURCE`、`VERIFIED_GIT`、`VERIFIED_UNIT`、`VERIFIED_INTEGRATION`、
  `VERIFIED_INTEROP`、`VERIFIED_CI`、`VERIFIED_DEVICE`、`UNVERIFIED`、`BLOCKED_BY_ENVIRONMENT`。
  「作者/独立复核 PASS」是审计记录，不是新的证据级别；本知识提交没有重跑这些外部命令。
- **DRAFT 07/08 不是正式版本页/公告**：未进入 `releases/README.md` 正式索引、未写 ci-release
  发布事实；公开后由发布执行人替换为最终 tag 证据、回读附件/三面运行并 FILLED。
