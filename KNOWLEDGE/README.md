## 开发入口（Development entry, 2026-12-21）

> **140b 整改快照（2026-12-21 10:55 +08）**：canonical worktree `140b637105f867f8227f31b8080a891b99d71ace`；Dashboard 官方消费链闭合（Dashboard 1822cfc→Desktop 959c23c→root 29f992）、F10 QUICHE fake-clock scoped PASS、Q05/P3-FX e70ba/fb20/d55 整改已入；最终 candidate/CI 未固定，未最终通过/未发布。

这是 fork 的知识库入口。**先区分以下五项**：读任何结论前，先确认它属于哪一档；混用这四档是本知识库
历史上最主要的错误来源。

| 身份 | 当前值 | 说明 |
| --- | --- | --- |
| **公开版**（public release） | `v0.1.65` | 最新对外正式版：tag `v0.1.65`（annotated `7e1732791e8f7c649a5fbb6aeba5f8e4640b9856`）→ 剥离 `569dcc2f187355c4b4672907f7267d04d65b7020`，发布于 2026-12-16T19:08:19Z，11 项附件、无 DMG；Release 正文与 CHANGELOG 经 Codex 起草后由用户重写（4 仓 38 口径）并回填。上一版 `v0.1.64`。Satelite 已发布（tag `v0.1.65` → `80cf7deb1806`，versionCode 77），TestFlight 已上传（构建号 `202612161912`，iOS/macOS；ASC 处理与内部测试组可用性未回读）。逐版索引与版本页见 [`releases/README.md`](releases/README.md)、[`releases/v0.1.65.md`](releases/v0.1.65.md) |
| **当前验收目标（快照）**（current acceptance target：本知识库正文描述的候选） | 版本 **`0.1.66` 候选**（`release/JIEJIE_VERSION` / source-lock `release_version` 已是 0.1.66；**未公开、未被声明占用**）；`testing` **最终候选** **`605d24e22869da6e3a89a828444c6bc05b3a5bc2`** | **暂定候选目标，不是 tag/发布身份**（`BASELINE.md` 首节、[报告 06](reports/p3-tun-integration-2026-12-21/06-open-items-and-release-gates.md)）。P3-TUN 只覆盖 r24→605 的增量，不是全库/全 P3 轮次重审；**三类提前源码审仍有效**（main `79ebbed8` on af9c、protocol `de85f1c7`、deps `12fa1d34`；都是源码批，不是最终整审）。Cronet Go-only 已消费（root/all `86ab484d435f`，native 仍 `42b76a0`/`9560131` 不变）；**Android rebind 已完成**（CE497 双 producer run 50703653023/50703656794 success；client pin `af094c33ed02f446db8b1d7be785715f8cd78016`；binding/verify PASS）；当前 lock digest `0f2f0c6bf03e` 的 offline `check-pin-runs` PASS（覆盖 run 50705699834，head b7ab0a2c05）。**仍待 final CI 回读、最终整项目 review、公开回读**。公开版仍是 `v0.1.65` / tag 树 `569dcc2f…` |
| **树 tip 的当前消费**（不是快照） | **`testing` 最终候选 `605d24e228`**：Android **`af094c33ed02f446db8b1d7be785715f8cd78016`**、Apple `c36c4cba59af3de9f8b724ac3449854a79a5cdfc`、Desktop `55e2f960a625945a1c5a18793e1347059665547e`、dashboard `3b6d4eea410bd21edf619fdf0a6a6db79ae8de49`；Go pin 13 条 + client 3 条见 `BASELINE.md` 顶部暂定节 / [child-repositories](modules/child-repositories.md)。Cronet root/all 已到 `86ab484d435f`，其他 11 条 Go pin 与 Apple/Desktop client 未变；Satelite 的公开 0.1.65 记录仍为 `80cf7deb…` | 这一档随分支移动，**不属于**公开版 `v0.1.65` 的 tag 快照。r24→605 中 Android client gitlink 经 a9f4fa Android rebind 到 af094c33（ARM64 run 50703653023 / x86_64 50703656794，ce497 0.1.66 producer）；binding/verify PASS。Apple/Android/桌面真机行为未验。 |
| **核验范围**（verified scope） | 五项内核判据（U10 / F12·F10 / H3-08 / R1-02 / F01）经独立复核通过；Android 双 ABI 装配与消费入口经定向复审通过 | 范围之外的一律按未验处理，见下 |
| **生产基线**（production baseline：模块校准的历史点） | `0.1.45` 源码目标 `3032ca5199dbd151be0b2cd006fba191b87cc1e8`；`v0.1.47`–`v0.1.59` 的模块级校准（2026-12-02 窗口） | 归档性质，见本节之后的各历史窗口 |

**明确未验**（不得据本知识库推断为已验）：Apple 客户端 0.1.65 pin `7931887` 的真机行为（`IOS-FI-01`/`IOS-FI-04` 保持 `NEEDS_DEVICE`，用户已明确批准该边界发布）、macOS native-TUN 设备行为、arm64 真机与 Doze、官方服务端互通、TestFlight 的 App Store Connect 处理完成与内部测试组可用；
Android 客户端的真实设备安装/VPNService 行为，以及 Desktop/dashboard 的真机/打包运行行为。
`SKIP` 不算 `PASS`。`v0.1.65` 的**公开发布**本身已有回读证据（tag annotated `7e173279` → 剥离 `569dcc2f`、11 项附件、
`Kernel release` run `49871963508` attempt 2、Satelite run `49880813613` 与 TestFlight upload run `49881149445`），
见 [`modules/ci-release.md`](modules/ci-release.md) 的 `v0.1.65 发布事实` 与 [`releases/v0.1.65.md`](releases/v0.1.65.md)；
内核 168 行内容验收仍按 `CONTENT-COMPLETE=NO` 保留。

**P3-TUN 候选的明确边界（2026-12-21；596 快照）**：最终候选 `596272a1acf77d46fab3a60690ce5eeeff640e08`（树内容=605d24e228 代码 + KNOWLEDGE 文档）；**r1–r23 早期覆盖已由 [09 附录](reports/p3-tun-integration-2026-12-21/09-r1-r23-early-coverage-appendix.md) 补全**。596 final CI 已回读（Verify 50707024277 attempt2 success、binding 50707045687 success）；最终 review 退回（五组整改），未发布/未通过。`605d24e228` 代码树仍是 **0.1.66 未发布候选**（版本已 bump，
`release/source-lock.json` 的 `release_version` 同值）；**三类提前源码审仍有效**——协议
`de85f1c7`、依赖 `12fa1d34`、主仓 `79ebbed8`（candidate af9c；后续仅 Cronet pin 消费/版本
bump/source-lock 元数据，无源码修复改写该结论）——仍不是最终整项目终审。r37/r38/r39 的
ownership/flags 闭合见报告 03。**Cronet Go-only 已成功**：main `0419d737`→go `86ab484d435f`
（run `50700096671` success，go_only=true）；root/all pin 已消费为 `86ab484d435f`，29 个
native lib 仍是五目标 `42b76a07535c` + 余 24 `956013155a1e`；旧 `01801c0821fb` 归档，不重编
Chromium/native。Android 已通过 ce497 双 producer 重建并绑定到 client **af094c33**（binding/verify
PASS）；当前 lock 的 offline `check-pin-runs` PASS（run 50705699834 覆盖；head b7ab0a2c05）。
**仍待**：final CI 回读（605d24e228 的 run 见报告 05）、最终整项目 review 与公开回读。
**没有最终 CI、final SHA、正式版本页或发布事实**；
即将准备的 `0.1.66` 版本页/公告只是 DRAFT/PARTIAL。新增正文主入口见
[P3-TUN 报告目录](reports/p3-tun-integration-2026-12-21/README.md) 与
[packet-destination-guard 模块](modules/packet-destination-guard.md)。

### 这个 fork 改了什么（按机制索引，不按版本）

| 想了解 | 读 |
| --- | --- |
| 嗅探与 Fake-IP 域名归属 | [`modules/sniff.md`](modules/sniff.md) |
| DNS 缓存、Fake-IP 耗尽策略 | [`modules/dns-demand.md`](modules/dns-demand.md) |
| HTTP 客户端回退与关闭语义（H3→H2→HTTP/1.1、Cordone） | [`modules/http-client-fallback.md`](modules/http-client-fallback.md) |
| TrustTunnel 会话代际与流槽位 | [`modules/trusttunnel-transport.md`](modules/trusttunnel-transport.md) |
| 各传输与协议 | [`modules/`](modules/README.md) 的模块地图（按任务查文件） |
| 子仓库、fork 依赖与当前 pin | [`modules/child-repositories.md`](modules/child-repositories.md) |
| **这一版相对上一版变了什么、证据在哪**（逐版索引与版本页） | [`releases/README.md`](releases/README.md)，样板 [`releases/v0.1.60.md`](releases/v0.1.60.md)，模板 [`releases/TEMPLATE.md`](releases/TEMPLATE.md) |
| 哪些旧文档还能当当前事实读 | [`ARCHIVE-CLASSIFICATION-2026-12-09.md`](ARCHIVE-CLASSIFICATION-2026-12-09.md) |
| 怎么刷新这个知识库 | [`REFRESH.md`](REFRESH.md) |
| P3-TUN 候选（r24→fe13，0.1.66 候选）的 guard、协议/依赖修、Debug 方式与开放门禁 | [报告目录](reports/p3-tun-integration-2026-12-21/README.md)；[packet guard](modules/packet-destination-guard.md)、[classic protocols](modules/classic-protocol-audits.md) |

### 三条阅读路线（提交前需自行走通）

1. **普通用户**：从根 `README.md` 选一个特性 → 走到用法；
2. **技术读者**：从本页选一个机制 → 读到实现与证据；
3. **熟悉上游的人**：从同一页追出与上游的差异、源码位置和子仓库消费关系。

任一条落到"当前"却指向旧版本或旧 pin，就是本轮的缺口。

---

# 分支知识库（Fork knowledge base）

## 0.1.59 与上游融合（2026-12-02）

已发布 `v0.1.59` 的 tag 剥离到 `42912dab39acbd944642bbabfaaa5b4225353828`；产品树在本节写作时更晚，为
`574533d32e6a`（`release: record the runs that built the new pin set`）。两者都要看：tag 剥离是**发布身份**，
树 tip 是**当前消费**。

本轮知识库只做三件事：把入口对齐到 0.1.59，补上 `v0.1.47`–`v0.1.59` 的 §43.3 发布事实块，并把本轮**真正验证过**的东西写下来。**不宣称补齐 0.1.47–0.1.59 的模块级正文**——13 个版本现在只有发布事实块，没有逐版校准，见下方「覆盖缺口」。完整记录见 [2026-12-02 刷新报告](KNOWLEDGE_REFRESH_2026-12-02-0.1.59.md)（`KNOWLEDGE_REFRESH = INCOMPLETE`）。

### 本轮确立的、有证据的事实

- **上游祖先同步已完成**：`SagerNet/sing-box@testing` 的 `21ce047e1941` 已是产品分支祖先，behind 0
  （合并提交 `7347a794c`；`git rev-list --count HEAD..21ce047e1941` = 0）。
- **该合并树与第一父逐字节相同**（`git diff 1c7536a083 7347a794c` 为空，合并树 `05b59218db`），因此
  **`CONTENT-COMPLETE = NO`**。
- **101 条上游提交全部有处置，行为级吸收只有 11 行**（上游 10 + 我方 1）。**证据等级说明**：台账 `DISPOSITION-101.md`、`relands.tsv`、`recheck-H-39.md` 都**不在本仓树内**（在审核交付目录），所以这一条依据合并提交 `7347a794c` 的正文，**未在本 checkout 内独立复跑**。
- **合并守卫有负控**：历史事故合并 `012e63e95c` 被 `scripts/ci/upstream-merge-guard.py` **REFUSED 12 闸**，
  真实合并 PASS。守卫存在的意义就是能拒绝，而不只是能通过。
- **9 个依赖仓（10 个 Go 模块，`cronet-go` 占两个）逐条有处置**，按交付形态分五类，合计 9：**4 个内容合并**（`sing`、`quic-go`、`sing-quic`、`mieru`）、**1 个保持旧 pin**（`wireguard-go`，分支头已到 `245e8567`、pin 仍 `f29ef572`，`relation=behind`，见下一条）、**1 个无需合并**（`utls`，pin 与跟踪分支头一致）、**2 个仅记录祖先**（`sing-tun` 零 Go 差异且 53 条 `DEFERRED`；`sing-anytls` 已被我方 `f386524` 超集覆盖）、**1 个生成线未重建**（`cronet-go` 的源码修复在其 fork 的 `main`，`go` 线未重建）。**其中 8 个的 pin 与跟踪分支头一致，只有 `wireguard-go` 仍 behind**，依据是 `release/pin-runs.json` 的 `observed_tips[].relation`；逐条 pin 以 [BASELINE.md](BASELINE.md) 的 pin 表为准。这里的 behind 只比较依赖仓；客户端 `clients/desktop` 是 `report` 策略且同样落后，见 [BASELINE.md](BASELINE.md) 的客户端行。
- **`wireguard-go` 分支已前进但内核不消费**：新分支改了 `tun.Device.Read` 签名，钉住的 tailscale
  `v1.102.1` 仍是旧签名；pin 保持 `f29ef572d821`。
- **发布前门禁四项全绿**（对应**树 tip** 的锁 `0514dece96a6`，不是 `v0.1.59` tag 剥离的 `ff5af4f39bd5`），包括「pin 必须被真实运行构建过」：`release-freeze.py verify --lock release/source-lock.json --strict`、
  `check-pin-runs.py`（"every pin in the lock is carried by an executed run at the same pin set"）、
  `check-knowledge-facts.py`、`check-release-workflows.py`。
- **TestFlight 走 self-hosted macOS + 本地 0600 口令文件**（运行 `46812286358` / `46812460471`）；
  签名链路的凭据处理另有独立安全审核，不并入本文结论。

### 覆盖缺口（必须显式记录，不许写成已覆盖）

`v0.1.47` 到 `v0.1.59` 现在各有 `modules/ci-release.md` 的 §43.3 发布事实块（13 个版本，2026-12-02 补齐）；但这只是**发布身份**，不是逐版模块校准：0.1.47–0.1.59 的运行时代码、协议、平台与依赖变化**没有**逐模块重审，仍按各自 `UNKNOWN` 处理。核实命令（第一条证明 13 个 tag 都存在，第二条列出本树内的 13 个事实块标题）：

```bash
# 1) the tags exist
git ls-remote --tags origin | grep -E 'refs/tags/v0\.1\.(4[7-9]|5[0-9])\^\{\}$'
# 2) the 13 fact-block headings are present exactly once
git grep -n -E '^## v0\.1\.(4[7-9]|5[0-9]) 发布事实' -- KNOWLEDGE/
```

第二条应输出 13 行（`v0.1.47`–`v0.1.59`，`ci-release.md`），每版恰好一次。它证明的是**存在发布事实块**；不能证明 0.1.58 之后修过的模块已被重新审计——那些结论仍要按各自固定目标读取。

本节之前的最后一篇逐版专题是 `0.1.46`（2026-11-13）。所以：**0.1.46 之前的模块级结论仍按各自固定目标计算增量；
0.1.47 到 0.1.59 之间没有逐版模块校准**（只有发布事实块）。要补这一段，正确做法是按 [REFRESH.md](REFRESH.md) 的流程逐版做，
并像本文这样给每条结论配可复跑证据，而不是把发布说明抄成知识。

### 读什么（当前真相在哪）

- 事实与规则：[ACCEPTANCE.md](ACCEPTANCE.md)、[INVARIANTS.md](INVARIANTS.md) —— 这两个文件在 2026-12-02 被修正过，
  但它们的**正文主体仍是 0.1.46 范围**，引用时注意其固定目标
- 刷新流程：[REFRESH.md](REFRESH.md)，正式发布见[本版刷新流程](REFRESH.md#正式发布必做)
- 模块级结论：[modules/](modules/) 下的各模块，按各自固定目标计算增量
- **未随 0.1.59 刷新**：[PROJECT.md](PROJECT.md)、[ARCHITECTURE.md](ARCHITECTURE.md)、[modules/README.md](modules/README.md) 仍固定在 **0.1.45 / `3032ca5` / 2026-11-13**；PROJECT/ARCHITECTURE 顶部已加 2026-12-02 的范围说明（0.1.48–0.1.59 生产增量未逐模块重审）。`modules/README.md` 是 `AGENTS.md` 规定的必读入口，读它时要记得它描述的是 0.1.45。

## 0.1.46 发布后专题增量（2026-11-13）

固定源码目标为已发布 `v0.1.46` / `c795bb5cbbcd9b6a4d2d2f18e854b629915335f5`。本次覆盖 TrustTunnel H3→H2 回退、DNS 测试同步修复、发布前检查与正式发布证据；见 [专题刷新](CALIBRATION-0.1.46.md)、[协议模块](modules/protocols-0145.md)和 [CI 发布模块](modules/ci-release.md)。全局广泛生产基线仍保留 `0067b03e377fbfbe5ecc7ae01d0deaf9e1e10f28`，0.1.45 专题与更早模块仍按各自固定目标计算增量；本次不宣称全仓重新验收。

## 0.1.45 专题刷新（2026-11-13）

本轮专题源码目标为 `3032ca5199dbd151be0b2cd006fba191b87cc1e8`，位于已发布 v0.1.44 之后。广泛知识基线仍见 [BASELINE.md](BASELINE.md)；本专题覆盖的模块与证据见 [刷新报告](KNOWLEDGE_REFRESH_2026-11-13.md)和[模块校准台账](MODULE_CALIBRATION_2026-11-13.md)。历史章节保留原固定目标，不能自动视作当前状态。

当前入口：[协议扩展](modules/protocols-0145.md)、[创建准入](modules/resource-admission.md)、[缓冲区所有权](modules/buffer-ownership.md)、[生命周期](modules/core-lifecycle-runtime.md)、[电源与回收](modules/power-mobile-lifecycle.md)、[路径选择](modules/path-selection-validation.md)、[DNS](modules/dns-demand.md)、[Provider](modules/outbound-provider.md)、[XHTTP](modules/xhttp-client-transport.md)、[平台契约](modules/libbox-platform-contract.md)、[依赖仓库](modules/child-repositories.md)、[构建与发布](modules/ci-release.md)。


## 当前增量入口（Current delta）

0.1.46 是最后一篇逐版专题；最近回读的公开正式版见本文开头「0.1.59 与上游融合」一节。以下保留较早的专题来源。出站 Provider 的初始专题目标与此后的发布修复分开记录，见[2026-11-07 专题刷新](CALIBRATION-2026-11-07.md)、[v0.1.44 专题增量](CALIBRATION-2026-11-08.md)和[出站 Provider 模块](modules/outbound-provider.md)。各自的固定目标见 [BASELINE.md](BASELINE.md)。

### v0.1.39 历史校准

早期覆盖见 [2026-11-05 增量校准](CALIBRATION-2026-11-05.md)。下表的 v0.1.34 是保留的广泛知识快照。
本轮补齐 [资源准入](modules/resource-admission.md)、[Apple 自签/回环](modules/apple-selfsign-loopback.md)、[监听安全](modules/listener-security.md) 与 Cronet patch5 消费状态，并更新相关模块入口与验收规则。
历史性能统一从 [测量对照](../docs/PERFORMANCE-COMPARISONS.md) 进入；保留测试条件、落后结果和旧 SDK 范围。
旧基线后的增量包含生产、平台、依赖与发布改动，绝非只有文档。

**知识库 + Git 增量 = 当前 AI 上下文。** 本知识库重点记录本项目相对于上游 sing-box 的改动、
设计原因和维护时容易踩的坑。它不代替上游文档，也不要求每次接手任务都重新梳理历史提交。

## 基线——使用其他任何内容之前先读这里（Baseline — read this before using anything else）

| | |
|---|---|
| 仓库 | `Piggy-Cat-bit-shadow/JiejieBox` |
| 产品分支 | `testing` |
| **广泛生产基线** | `0067b03e377fbfbe5ecc7ae01d0deaf9e1e10f28` —— 2026-10-31 完整校准的旧快照 |
| **当前验收目标（0.1.59 上游融合）** | `42912dab39acbd944642bbabfaaa5b4225353828` —— 已发布 `v0.1.59` 的 tag 剥离提交；范围与证据见 [0.1.59 融合基线](BASELINE.md)。当前产品树更晚（`574533d32e6a`，pin-runs 回填后），两者关系见同一节 |
| **v0.1.44 历史专题** | `3b6ec64f7145a2add99656d47caaa4f22a1cc478`；范围与证据见 [2026-11-08 专题刷新](CALIBRATION-2026-11-08.md) |
| 广泛基线对应发布版 | **`v0.1.34`**，仅表示旧完整校准点；较新的正式发布记录见 [BASELINE.md](BASELINE.md) |
| **历史上游锚点** | `e4b7e692f4545890bfc9d43960328e1449fa803b` —— 供 v0.1.9 时期的对比使用，而非当前的上游合并基（merge-base） |
| 基线之后的生产增量 | 计算 `git diff --name-only 0067b03e377fbfbe5ecc7ae01d0deaf9e1e10f28..HEAD`；见 `BASELINE.md` |
| 广泛基线审阅时间 | 2026-10-31；0.1.45 / 0.1.46 专题审阅 2026-11-13；0.1.59 入口审阅 2026-12-02 |
| 知识修订 | 动态解析：`git log -1 --format=%H -- KNOWLEDGE/BASELINE.md` |
| 树内版本 | `release/JIEJIE_VERSION`（本次回读为 0.1.59）；正式发布身份另以 tag 与 Release 验收为准，见本文开头「0.1.59 与上游融合」一节的证据 |

知识库描述的是上表中的源码基线，不一定与当前 `HEAD` 一致。使用前请先检查基线之后的 Git 增量。
发布历史、上游来源的核对方法和标签注意事项见 `BASELINE.md`。

**历史 2026-10-28 校准：** 最初的目标是 `011f3fdcd99173acd3e80483b50cb76b07bf6ff4`，
比 v0.1.9 多 791 个提交；最终的生产目标比它晚四个提交。`v0.1.30` 已经发布过，也是最初目标的
祖先；它之后的修复没有进 v0.1.30。后来发布的
[v0.1.31 Release](https://github.com/Piggy-Cat-bit-shadow/sing-box/releases/tag/v0.1.31)
落在更晚的 `cb71cf80d72` 目标上。见 `BASELINE.md`、[校准台账](CALIBRATION-2026-10-28.md)
以及当前源码。

在当时的 v0.1.31 校准中，目标提交与远端 `upstream/testing` 的观察值
`e5d91fa79f6319d5de940d6c81d81f0fe53b9476` 的 merge-base 是 `a6952ccf6907c18e18917fcb763a433e8e36937b`。
这只反映当时的 Git 祖先关系，不能据此判断作者；分支更新后应重新计算。

此前的 `a267e99e0`（`v0.1.6`）基线曾连续两个版本没有更新。当时文档仍写着没有 `.go` 源码变更，
实际却已新增 181 个提交并修改了 12 个生产文件。`BASELINE.md` 保留了这次失效记录：
静态的增量描述会过期，使用时必须重新计算。

客户端和依赖子仓库及其独立分支也在维护范围内。如何区分父仓库固定版本与子仓库分支头，
见 `modules/child-repositories.md` 和 `REFRESH.md` §25A。

配置语法以上游 sing-box `v1.15.0-alpha.13` 为参考：该标签是当前基线的祖先，所记录的上游合并基还包含其后两个提交。配置的实际可用性仍取决于平台、构建标签和上游弃用规则；本项目扩展字段须使用配套内核。首页 [README](../README.md) 概述了统一生命周期、协议复用与链式代理，具体边界见 `modules/core-lifecycle-runtime.md` 和 `modules/path-selection-validation.md`。

当前的增量和局限记录在 [2026-10-31 校准](CALIBRATION-2026-10-31.md)
和 [全面的第二轮审阅](CALIBRATION-2026-10-31-REVIEW.md) 里。

## 阅读顺序（Reading order）

1. [基线](BASELINE.md)：确认知识库描述的源码版本，并计算基线之后的改动。
2. [索引](INDEX.md)：按任务、关键词或源码路径找到对应章节。
3. [项目概览](PROJECT.md)：了解项目与上游的关系及改造范围。
4. [架构](ARCHITECTURE.md)：了解需要保留的核心边界。
5. [模块地图](modules/README.md)：按职责选择相关模块，再阅读当前任务涉及的文档。
6. [不变量](INVARIANTS.md)：修改关键行为之前，检查必须保持的约束。
7. [验收索引](ACCEPTANCE.md)：查找需求、证据和复检方法。
8. [提交索引](COMMIT-INDEX.md)：追溯行为背后的提交。
9. [历史报告](reports/README.md)：查看审计时间、对象和当时的结论。

> `reports/` 保存各次审计和收尾报告。先读其中的 `README.md`：每份报告只描述其审阅时的源码版本。
> 当前结论见 `BASELINE.md`、`INDEX.md` 和 `modules/`；报告与源码不一致时，以源码为准。
> 新增报告不等于刷新知识库，也不会改变生产基线。

`modules/README.md` 是模块总览，说明每个模块负责什么；`INDEX.md` 是详细索引，
可以按任务、源码路径或符号找到具体章节。根据当前任务选择需要的模块即可。

## 事实来源优先级（Source-of-truth order）

1. 当前源码与测试。
2. Git 历史和差异。
3. 构建与 CI 配置。
4. 本知识库。
5. 仓库中的其他文档。

本知识库和源码冲突时，**以源码为准**；发现冲突时应记录并核实原因，再更新知识库。

## 四种状态标签（The four status labels）

| 标签 | 含义 |
|---|---|
| **VERIFIED** | 直接的源码、历史、测试、CI 声明或产物证据——并且始终指明具体级别 |
| **INFERRED** | 有推理依据的解读，但没有直接锚点 |
| **UNVERIFIED** | 项目没有充分证据 |
| **UNKNOWN** | 现有信息不足以判断 |

证据级别始终带限定：`VERIFIED_SOURCE`、`VERIFIED_GIT`、`VERIFIED_UNIT`、
`VERIFIED_INTEGRATION`、`VERIFIED_INTEROP`、`VERIFIED_CI`、`VERIFIED_ARTIFACT`、`VERIFIED_DEVICE`、
`INFERRED`、`UNVERIFIED`、`UNKNOWN`、`BLOCKED_BY_ENVIRONMENT`。

使用证据时要注意两点：

* 工作流中声明了 CI 任务，不代表任务实际运行或通过。标记 `VERIFIED_CI` 时，应给出可核查的运行记录和 SHA。
* `SKIP` 不等于 `PASS`。部分检查即使退出码为 0，也可能输出 `PARTIAL`；应查看具体检查结果。

## 刷新策略（Refresh policy）

知识刷新是明确发起的维护工作：检查源码、Git、测试和 CI，更新受影响的知识，并在满足条件时
推进基线。普通开发提交不要求同步修改知识库；使用者应根据 `BASELINE.md` 计算基线后的增量。
每次[正式发布](../docs/RELEASE-WINDOWS.md)均按[本版刷新流程](REFRESH.md#正式发布必做)补齐版本页、发布事实、相关模块和入口。单独发起的全面刷新按 `REFRESH.md` 执行。

**语言约定：** 正文使用简体中文；`file:line`、符号、测试名、命令、JSON 字段、SHA 和
`VERIFIED_*` 等证据标签保持英文。标题写成“中文（English original）”，既方便中文阅读，也保留
按原英文名路由的能力；fenced code block 不翻译。产品名、协议名和源码中的术语应保留原文；
通用技术词优先采用自然、准确的中文，可能产生歧义时保留英文。润色不得改变原有条件、
证据范围、命令或代码，也不要为了直译而牺牲可读性。

## 模块（Modules）

先在 `INDEX.md` 中按任务或源码路径查找具体章节。下表列出各模块的大致范围。

| 模块 | 覆盖范围 |
|---|---|
| `modules/windows-daemon-security.md` | `experimental/boxdd/**`：守护进程/服务/worker 角色、命名管道对端握手、可执行文件与签名者身份、Authenticode 语义、签名者 pin、服务安装、更新路径 |
| `modules/core-lifecycle-runtime.md` | `adapter.Scope`、`Box` 启动/关闭顺序、`common/runtimecoord`、`route.ReferenceManager` |
| `modules/path-selection-validation.md` | `common/physicalpath`、`common/routeflow`、启动期校验（start-time validation）、`detour`、组、环、故障转移 |
| `modules/dns-demand.md` | DNS 传输、代次、缓存提交、FakeIP、消费者需求 |
| `modules/dns-adblock-action.md` | 只在 DNS 上生效的 `adblock` 规则动作：本地 NXDOMAIN + SOA、零上游，以及它为什么既不算 `reject`，也不算负缓存条目 |
| `modules/sniff.md` | sniffer、peek/read 所有权、分片 QUIC、sniff→routing 契约 |
| `modules/masque-connectip.md` | MASQUE 端点与数据面、capsule、会话、DNS 角色、MTU/PTB |
| `modules/naive-http-transport.md` | Native Naive、`transport/http`、`http_clients`、UoT 目标 ACL |
| `modules/xhttp-client-transport.md` | XHTTP / SplitHTTP 客户端契约：`transport/v2rayxhttp`、模式、XMUX 复用、X-Padding |
| `modules/fast-path-group-policy.md` | `fast_path`：组级策略字段、三种状态，以及它不绕过什么 |
| `modules/data-path-optimization.md` | Direct Offload、流量类别（traffic class）、上传调度器、拨号调速器（dial governor） |
| `modules/buffer-ownership.md` | 不能被优化掉的缓冲区/零拷贝/splice 规则 |
| `modules/power-mobile-lifecycle.md` | 设备轴、睡眠、屏幕/锁、裁剪、复用档位、定时器普查 |
| `modules/mtu-and-geometry.md` | 三个 MTU 量、包大小边界、`common/bufgeom`、低内存配置档 |
| `modules/libbox-platform-contract.md` | 面向客户端的 ABI 接口与平台边界 |
| `modules/child-repositories.md` | 客户端 gitlink、嵌套 dashboard、分叉的 Go 模块与受控的原生 pin、子分支头 |
| `modules/mieru.md` | Mieru 入站/出站、TCP/UDP 下层、需显式启用的回退与会话生命周期 |
| `modules/build-pruning-release.md` | 构建标签、裁剪、发布配置档、生成器、pin |
| `modules/ci-release.md` | 工作流、门禁、证据，以及哪些结论缺少证据 |

全分支范围：`BASELINE.md`、`INDEX.md`、`PROJECT.md`、`ARCHITECTURE.md`、`INVARIANTS.md`、
`ACCEPTANCE.md`、`PERFORMANCE-FACTORS.md`、`COMMIT-INDEX.md`、`REFRESH.md`。

## 本知识库不覆盖的内容（What this knowledge base does not cover）

本知识库不替代上游协议的线格式文档，也不完整覆盖 Clash/V2Ray API 的内部实现。
Apple、Android、桌面客户端及其他关联仓库的关键改动属于维护范围，见
`modules/child-repositories.md`；它们各自的完整源码仍以对应仓库为准。子模块可能尚未初始化，
检查时应区分本地检出、父仓库固定的 gitlink 和子仓库分支头。

Windows 守护进程 `experimental/boxdd/**` 由 `modules/windows-daemon-security.md` 覆盖。
该模块记录的限制仍然适用：其信任边界没有文档化的端到端测试。仓库声明了
`.github/workflows/windows-boxdd-tests.yml`，但工作流存在不代表它已经运行；详见模块 §15。
