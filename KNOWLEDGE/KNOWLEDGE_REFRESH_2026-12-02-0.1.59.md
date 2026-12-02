# 知识库刷新报告：v0.1.59 的发布事实补齐（2026-12-02）

> **范围声明**：这是一次**部分刷新**（partial refresh），不是全库重新认证。本轮只做三件事：
> 给 `v0.1.47`–`v0.1.59` 补齐 `modules/ci-release.md` 的 §43.3 发布事实块，修正入口文档里
> 因此过期的覆盖声明，并给 `PROJECT.md`/`ARCHITECTURE.md` 的 0.1.45 版本陈述加范围说明。
> **0.1.47–0.1.59 的运行时代码没有逐模块重审**；生产基线不移动。

## 1. 基线（Baselines）

| 字段 | 值 |
|---|---|
| Old Production Baseline | `0067b03e377fbfbe5ecc7ae01d0deaf9e1e10f28` —— 2026-10-31 广泛快照（[BASELINE.md](BASELINE.md) 的「当前校准基线——2026-10-31」） |
| New Production Baseline | `0067b03e377fbfbe5ecc7ae01d0deaf9e1e10f28`（**不变**） |
| Release baseline / 发布身份 | `v0.1.59`，注释 tag `490ee019bdd3b7e8ed8fed3b78f4cede7588c2cf`，剥离到 `42912dab39acbd944642bbabfaaa5b4225353828` |
| 知识修订（动态） | `git log -1 --format=%H -- KNOWLEDGE/BASELINE.md` = `c6c68bd56ca1fb7a65609ae66f276c15e4bc9056`；本报告与同批改动**未提交**，工作树 `HEAD` = `883c2be537bdfcc77bc9311a06043a898f4ab1ba` |

**为什么不动生产基线**：`REFRESH.md` §39 列出 `REFRESH = INCOMPLETE` 的保留旧基线条件——重要变更子系统
仍未验证、知识仍不能完整描述当前源码、承重改动的来源仍未解决。本轮只补发布面，0.1.47–0.1.59 的
生产增量（协议、传输、内存、平台、依赖 pin）仍未审计，因此按 §39 保留旧基线；新的生产基线必须是
「刷新后的知识所完整描述的最新生产实现 SHA」（§33），当前不满足。发布身份 `42912dab3` 只是 release baseline，
**不是** production baseline，两者不得混用。

## 2. 发布 / 标签上下文（Release/tag context）

- **内核**：`v0.1.59`，注释 tag `490ee019bdd3`，剥离提交 `42912dab39acbd944642bbabfaaa5b4225353828`；
  Release 非 draft、非 prerelease，`publishedAt=2026-12-02T04:27:52Z`，8 项附件，`SHA256SUMS` 存在。
- **Satelite**：独立仓库 `Piggy-Cat-bit-shadow/satelite-one` 的 `v0.1.59` 是轻量 tag，即客户端提交
  `933365e7f6e68a5368a50fb80187e2fbbe334307`；`build-info.json` 的 `app_version=0.1.59`、
  `app_version_code=71`、`core_commit=42912dab3…`；双 ABI 签名 APK + 3 项元数据，Release 5 项附件；
  `Release APK` 运行 `46810215676` success。
- **TestFlight**：iOS `IMPLEMENTED-BLOCKED`（`apple-testflight.yml` 已实现；`46812286358`、`46812460471`
  success，`46811648325` failure；签名 Mac 的专用钥匙串一次性设置未完成，且没有回读 App Store Connect build）；
  macOS 未开始（同一阻塞）。详见 `modules/ci-release.md` 的 v0.1.59 事实块与末尾 `Known limitations`。

## 3. 上游基线（Upstream baseline change）

`SagerNet/sing-box@testing` 的 `21ce047e1941` 已是产品分支祖先：合并提交 `7347a794c`；本轮实测
`git rev-parse '7347a794c^{tree}'` = `05b59218db790bed12ee6ff423672648cf232e8a` =
`git rev-parse '1c7536a083^{tree}'`，且 `git diff --stat 1c7536a083 7347a794c` 为空；
`git rev-list --count HEAD..21ce047e1941` = 0。

`CONTENT-COMPLETE = NO`：合并提交正文记录 101 条上游提交全部有处置、行为级吸收 11 行（上游 10 + 我方 1）。
该处置台账（`DISPOSITION-101.md`、`relands.tsv`、`recheck-H-39.md`）**不在本 checkout 内**，本轮没有独立复跑；
这一条的证据等级只是「合并提交正文声明 + 祖先/树相同可复跑」，不能读成内容完整性已验证。

## 4. 提交扫描（Commits coarse-scanned / deep-read）

- **Coarse-scanned**：13 个相邻 tag 区间（`v0.1.46`→`v0.1.59`），共 **1034** 个提交。只读提交标题、
  发布正文与发布交接记录，用于写每版 `本版要点`；没有按子系统读 diff。
- **Deep-read**：**0** 个生产提交。

| 区间 | 提交数 | 改动路径数 |
|---|---|---|
| `v0.1.46..v0.1.47` | 24 | 86 |
| `v0.1.47..v0.1.48` | 56 | 185 |
| `v0.1.48..v0.1.49` | 6 | 11 |
| `v0.1.49..v0.1.50` | 89 | 32 |
| `v0.1.50..v0.1.51` | 21 | 40 |
| `v0.1.51..v0.1.52` | 19 | 50 |
| `v0.1.52..v0.1.53` | 29 | 38 |
| `v0.1.53..v0.1.54` | 70 | 136 |
| `v0.1.54..v0.1.55` | 52 | 81 |
| `v0.1.55..v0.1.56` | 198 | 355 |
| `v0.1.56..v0.1.57` | 270 | 108 |
| `v0.1.57..v0.1.58` | 51 | 162 |
| `v0.1.58..v0.1.59` | 149 | 45 |

## 5. 发生变更的子系统（Subsystems changed）

**`UNKNOWN` —— 本轮未审计。** 发布说明与交接记录声称 0.1.47–0.1.59 涉及：内存与增长预算、控制通道、
官方 Go 1.27.4 工具链、TrustTunnel 断流/恢复、fake-IP 与传输代际、依赖 CVE、上游祖先合并、
TestFlight 发布链路。以上都只是**发布面说法**，没有在本轮做源码级复核，不能写成知识结论。

例如 `v0.1.59` 的上游合并树与第一父相同（可复跑），但这只证明「树没变」，不证明吸收的内容正确或完整。

## 6. 更新的模块（Modules updated）

- `KNOWLEDGE/modules/ci-release.md`：新增 12 个 §43.3 发布事实块（`v0.1.59`、`v0.1.57`…`v0.1.47`，
  每块含 tag→剥离 SHA、8 项附件、`SHA256SUMS`、Satelite、TestFlight 双平台 claim status、三面 run id、
  回读方式与 `本版要点`）；非成功运行按数据文件原文逐条保留。原有的 v0.1.58 块未改。
- `KNOWLEDGE/PROJECT.md`、`KNOWLEDGE/ARCHITECTURE.md`：在 0.1.45 版本陈述旁加 2026-12-02 的范围说明——
  描述仍固定在 0.1.45，0.1.48–0.1.59 的生产增量未逐模块重审，本轮只覆盖发布事实块，其余 `UNKNOWN`。
  没有把架构描述改写成「已在 0.1.59 复核」。
- `KNOWLEDGE/README.md`、`KNOWLEDGE/BASELINE.md`、`KNOWLEDGE/INDEX.md`：撤掉「0.1.47–0.1.57 没有任何正文 /
  0.1.58 只有一段」的过期覆盖声明，改为「13 个版本有发布事实块、但没有逐版模块正文」。
- 本报告。

## 7. 不变量与验收（Invariants / Acceptance）

- 未新增、删除或降级任何硬性不变量；`INVARIANTS.md` 未改。
- 未改动任何验收行；`ACCEPTANCE.md` 未改。
- 0.1.45 / 0.1.46 的 scoped 声明仍按各自固定目标有效，不被本轮发布事实块升级为「当前已认证」。

## 8. 重要来源变化（Important provenance changes）

- **TestFlight 自动化入口**：`.github/workflows/apple-testflight.yml` 的引入提交是
  `44af7edea28cbb68d41bc8c6915a1a41a6b14a02`（`2026-12-02T06:06:39+08:00`，即 `2026-12-01T22:06:39Z`）。
  `git merge-base --is-ancestor 44af7edea <peeled>` 对 `v0.1.47`–`v0.1.58` 均为 false，对 `v0.1.59` 为 true；
  `git cat-file -e <peeled>:.github/workflows/apple-testflight.yml` 同样只有 v0.1.59 命中。
  这解释了为什么 0.1.47–0.1.56 的事实块把 TestFlight 判为 `IMPLEMENTED-NOT-RUN` 而不是
  `DECLARED-NOT-IMPLEMENTED`：人工入口 `scripts/publish-apple-beta.sh`（最早 `ef5ab6797`，2026-10-04）、
  `scripts/release-apple.sh testflight` 与 `docs/TESTFLIGHT-MAC.md`（`89a16b578`，2026-11-07）在每个剥离提交里都存在，
  `REFRESH.md` §43.2 明确说明这种「脚本已存在、只缺自动化入口」的状态不是第一态。
- **Satelite 身份**：13 个版本的 tag→客户端提交、`app_version_code`、`core_commit` 已用
  `git ls-remote https://github.com/Piggy-Cat-bit-shadow/satelite-one 'refs/tags/v<ver>' 'refs/tags/v<ver>^{}'`
  与 `gh release download … build-info.json` 回读核对；`app_version_code` 与数据文件逐版一致。
  这批值**不在** `RELEASE-FACTS-0.1.47-0.1.59.md` 里，属于本轮新增的可复跑证据。
- **v0.1.50 Satelite 的两组记录**：交接记录写首次发布 `2026-11-14T20:38:46Z`、`versionCode=61`；
  当前 Release 创建于 `2026-11-15T06:58:50Z`、tag 剥离到 `e795e6e44`、`versionCode=62`。
  两者不是同一次发布。事实块写当前回读值，首次发布保留在交接记录里；差异未进一步追因。

## 9. 发布事实覆盖（Release-fact coverage）

`modules/ci-release.md` 现在有 **13 个版本 × §43.3 发布事实块**（`v0.1.47`–`v0.1.59`），每版恰好一个
`## v0.1.NN 发布事实（Release facts）` 标题。核实：`git grep -n -E '^## v0\.1\.(4[7-9]|5[0-9]) 发布事实' -- KNOWLEDGE/`
应命中 13 行（v0.1.58 的标题更长，旧的「精确到（Release facts）」正则只会命中 12 行）。**没有版本缺交接文档**——`docs/releases/` 里有 0.1.47–0.1.59 全部 13 个 handoff 文件；
但其中 4 个是**补记 stub**，只固定 tag→剥离 SHA 并明确声明不记录发布流程/验证/依赖状态。

| 版本 | 事实块 | 交接文档 | `本版要点` 来源 |
|---|---|---|---|
| v0.1.59 | 本轮新增 | `RELEASE-0.1.59-HANDOFF.md`（发布当日） | handoff §一/§三 + 发布正文 |
| v0.1.58 | 原有，未改 | `RELEASE-0.1.58-HANDOFF.md`（补记） | 原有块无此字段 |
| v0.1.57 | 本轮新增 | `RELEASE-0.1.57-HANDOFF.md`（发布当日） | handoff §三/§四 + 发布正文 |
| v0.1.56 | 本轮新增 | `RELEASE-0.1.56-HANDOFF.md` | handoff + 发布正文 |
| v0.1.55 | 本轮新增 | `RELEASE-0.1.55-HANDOFF.md` | handoff + 发布正文 |
| v0.1.54 | 本轮新增 | `RELEASE-0.1.54-HANDOFF.md`（补记 stub） | `RELEASE-FACTS` 的发布正文前几行 |
| v0.1.53 | 本轮新增 | `RELEASE-0.1.53-HANDOFF.md`（补记 stub） | `RELEASE-FACTS` 的发布正文前几行 |
| v0.1.52 | 本轮新增 | `RELEASE-0.1.52-HANDOFF.md`（补记 stub） | `RELEASE-FACTS` 的发布正文前几行 |
| v0.1.51 | 本轮新增 | `RELEASE-0.1.51-HANDOFF.md` | handoff + 发布正文 |
| v0.1.50 | 本轮新增 | `RELEASE-0.1.50-HANDOFF.md` | handoff + 发布正文 |
| v0.1.49 | 本轮新增 | `RELEASE-0.1.49-HANDOFF.md` | handoff + 发布正文 |
| v0.1.48 | 本轮新增 | `RELEASE-0.1.48-HANDOFF.md`（补记 stub） | `RELEASE-FACTS` 的发布正文前几行 |
| v0.1.47 | 本轮新增 | `RELEASE-0.1.47-HANDOFF.md` | handoff §失败与恢复 + 发布正文 |

补记 stub 的 `本版要点` 没有退回到 `git log`：`RELEASE-FACTS` 的发布正文前几行本身就是发布方写下的
版本摘要；`git log` 只在核对区间规模时使用（见 §4）。

## 10. 未验证 / 阻塞（Unverified/blocked findings）

1. **TestFlight macOS 面未开始**；iOS 上传虽有两个 success 运行，但签名 Mac 的专用钥匙串一次性设置
   仍未完成，也没有 App Store Connect build 回读——不能写 `IMPLEMENTED-VERIFIED`。
2. **0.1.59 发布提交上的 `base-construct-delta` 内存预算门禁为红**（观测 96 816 / 预算 25 608；
   `dd8c7e366` 的阶段漂移）。修复 `f046c261b` 只有本机复跑证据，且**不在** 0.1.59 产物内；
   `windows-boxdd-tests` 的 path filter 仍不含 `box.go`/`dns/**`。
3. **0.1.47–0.1.59 的代码/协议/平台增量未审计**（§5）。`PROJECT.md`/`ARCHITECTURE.md` 的 0.1.45 描述
   仍是唯一较完整的架构知识。
4. **v0.1.50 Satelite 的 61/62 两组 versionCode** 未追因（§8）。
5. `v0.1.59` tag 的锁 `ff5af4f39bd5` 与树 tip 的锁 `0514dece96a6` 是两组 pin（`BASELINE.md` 已记录，
   本轮未重新核对）；引用「当前 pin」时必须区分 tag 与树 tip。
6. 0.1.59 交接记录列出的未覆盖项（iOS 自签 VPN 注册顺序、`sing-tun` 53 条延后、`cronet-go` 的 `go` 线、
   原生 29 模块、真机证据）本轮未复核。

## 11. 历史文档处置（Historical docs disposition）

`docs/releases/RELEASE-0.1.47..0.1.59-HANDOFF.md` 全部保留原样，没有改写成新格式；4 个补记 stub 的
「不声称记录当日流程/验证」限制继续有效。0.1.46 及更早的 `KNOWLEDGE/CALIBRATION-*`、`reports/`
与旧模块正文未改；它们仍按各自固定目标计算增量，不因本轮发布事实块而升级为当前认证。

## 12. 跨文件一致性（REFRESH §31）

**修正的明确矛盾**：

- `README.md` 的「覆盖缺口」原来断言 `v0.1.47`–`v0.1.57` 没有正文、`v0.1.58` 只有一段，且给出的 grep
  预期输出只有一行——本轮新增 12 块后这三处都变成假；已改为「13 个版本有事实块、没有逐版模块正文」，
  并给出新的 13 行核实命令。
- `BASELINE.md` 与 `INDEX.md` 重复了同一过期覆盖声明，同步修正。
- `README.md` 把 `PROJECT.md`/`ARCHITECTURE.md`/`modules/README.md` 的固定目标写成 `0.1.45 / 4286ef359`，
  而这三个文件实际写的是 `3032ca5`；已改为 `3032ca5`，并记录 PROJECT/ARCHITECTURE 新增的 2026-12-02 范围说明。

**刻意未改**：`COMMIT-INDEX.md`（纯导航，0.1.45 scoped，未发现矛盾）；`INVARIANTS.md`/`ACCEPTANCE.md`
（0.1.46/0.1.45 scoped，未发现与发布事实冲突）；`modules/README.md`（0.1.45 scoped）；历史校准报告与
`reports/`（各自固定目标）；`docs/releases/**`（另一个允许目录，但本轮不需要动）。

`python scripts/ci/check-knowledge-facts.py`：PASS（退出码 0）。该门禁的 covers/does-not-cover 见
`REFRESH.md` §43.4；它不检查本节的行号、也不检查文档与 workflow 的对应关系。

## 13. 剩余工作与下一步（Remaining work / next action）

**没有重审的子系统**（旧基线 `0067b03e` → 0.1.59，重点是 0.1.46 之后）：
配置/订阅/规则与 Provider 发布、DNS 与策略、协议创建与传输（TrustTunnel、AWG、XHTTP、Mieru、MASQUE、
Naive）、数据转发/缓冲区/内存预算、换网/电源/关闭与代际、诊断/客户端/libbox ABI、构建标签与依赖 pin、
Apple/Android/Windows 平台契约、TestFlight 与发布面（发布面只补了事实块，未验证）。

**下一步**：按 `REFRESH.md` §37/§38 对 `v0.1.46`（`c795bb5c…`）→ `v0.1.59`（`42912dab…`）的 1034 个提交做
「路径→模块」映射，按子系统分批做增量审计；先处理发布面阻塞（TestFlight 钥匙串与 build 回读、
内存预算门禁的 CI 证据），再处理协议/内存/平台子系统。只有这些完成、且跨文件一致性通过后，
才按 §33 讨论是否把生产基线前移。

## 14. 最终状态块

```text
KNOWLEDGE_REFRESH = INCOMPLETE

OLD_PRODUCTION_BASELINE = 0067b03e377fbfbe5ecc7ae01d0deaf9e1e10f28
NEW_PRODUCTION_BASELINE = 0067b03e377fbfbe5ecc7ae01d0deaf9e1e10f28

PRODUCTION_CODE_CHANGED_BY_REFRESH = NO
RUNTIME_BEHAVIOR_CHANGED_BY_REFRESH = NO
PROTOCOL_BEHAVIOR_CHANGED_BY_REFRESH = NO
ABI_CHANGED_BY_REFRESH = NO
GIT_HISTORY_REWRITTEN = NO

DELTA_CLASSIFIED = NO
AFFECTED_SUBSYSTEMS_REAUDITED = NO
COMMIT_PROVENANCE_UPDATED = YES
INVARIANTS_REAUDITED = NO
ACCEPTANCE_UPDATED = NO
HISTORICAL_DOCS_RECONCILED = NO
CROSS_FILE_CONSISTENCY = PASS
FUTURE_AI_INCREMENTAL_READ = FAIL
```

> 注：`COMMIT_PROVENANCE_UPDATED = YES` 只指发布面——13 个内核 tag→剥离 SHA 与 13 个 Satelite
> tag→客户端提交已经落地并可复跑；`COMMIT-INDEX.md` 与代码提交来源**未**更新。
> `CROSS_FILE_CONSISTENCY = PASS` 只指本轮改动后的入口文件与门禁；它不抵消 §5/§13 的未审计缺口。


---

## 2026-12-02 收尾闭环轮追加：增量分类完成，内存预算模块补上

> 本轮**没有**深读生产代码，因此 `KNOWLEDGE_REFRESH` 仍是 `INCOMPLETE`、生产基线仍不移动。
> 变的是「缺口从一句『没审计』变成一张可执行的清单」。

### 分类结果（可复跑，命令见下）

| 项 | 值 | 命令 |
|---|---|---|
| 分类区间 | `v0.1.46^{}` (`c795bb5c…`) → `v0.1.59^{}` (`42912dab…`) | `git rev-parse "v0.1.46^{}" "v0.1.59^{}"` |
| 提交总数 | **1034** | `git rev-list --count v0.1.46^{}..v0.1.59^{}` |
| 端点 diff 规模 | 1101 文件 / +147966 / −3712 | `git diff --shortstat v0.1.46^{}..v0.1.59^{}` |
| 命中任一 PRODUCTION 路径的提交 | **482**（`v0.1.47..`）/ 492（含 `v0.1.46`） | 见分类表 §1 |
| 生产基线口径（交叉核对） | 2184 | `git rev-list --count 0067b03e..v0.1.59^{}` |

**口径冲突已处理**：`BASELINE.md` 的生产基线 `0067b03e`（0.1.34）到 `v0.1.59` 是 2184 个提交，而本任务
说的「约 1034」精确对应 `v0.1.46`→`v0.1.59` —— 知识库自己在本文 `:48` 与 `:184` 就是这么写的。
`0067b03e..v0.1.46` 的 1150 个提交已有 0.1.44 / 0.1.45 / 0.1.46 三次 scoped 校准，再分类一次会把
已校准区间误计成缺口，所以分类区间取 1034，2184 只作交叉核对。

按需深读的单位是 **7 个语义簇 / 482 个提交**（8 个 PRODUCTION 组减去 APPLE/ANDROID/DESKTOP ——
那三组在本仓只有 gitlink，源码在客户端仓）。分类表（每组的文件数、+/−、提交数、前 5 文件、三个关键
提交、待答问题）在 `C:\Deepseek\.audit-kernel-0.1.58\kb-refresh\R10-DELTA-CLASSIFICATION.md`。

### 本轮真正补上的缺口：内存预算整块无正文

分类发现两个**文件级**缺口，其中一个整块无主：

1. **（已补）内存预算与门禁**：`memorystudy`、`receivebudget`、`quicwindow`、`quicpolicy`、
   `cache_budget`、`conn_growth`、`resourceguard` 在整个 `KNOWLEDGE/` 里 grep 命中 **0**，
   28/32 个改动文件无任何正文。**0.1.59 上为红的 `base-construct-delta` 门禁（96 816 / 25 608）
   此前没有任何模块能解释它测什么、上限从哪来。**
   本轮新增 [modules/receive-budget-and-memory-gate.md](modules/receive-budget-and-memory-gate.md)：
   背压与门禁的分界、`receivebudget`/`quicpolicy` 的所有权、DNS 字节预算的三条记账规则、
   增长预算的剥壳探测（MD-005）、`memorystudy` 的预算推导（×1.25、schema /2 vs legacy /1）、
   `base-construct-delta` 的阶段漂移根因与 `f046c261b`、8 条硬不变量、7 条 AI 注意事项，
   并逐条标注 `VERIFIED_SOURCE` / `VERIFIED_CI` / `VERIFIED_UNIT` / **`UNKNOWN`**。
2. **（未补，已记录）DNS 字节预算的固定目标仍是 `3032ca5`**：`dns-demand.md` 没覆盖
   `dns/cache_budget.go` 之后的形态；本轮把该文件的规则写进了新模块，但没有回头改 `dns-demand.md`。

### 仍然是 UNKNOWN 的部分（不得当作已审计）

- 482 个提交里**一个都没有深读**；分类只用了路径与提交标题。
- 所有知识模块的固定目标最高只到 `c795bb5`（0.1.46），**没有模块覆盖这 1034 个提交**。
- `common/resourceguard/**`（约 63 KB）、`service/oomkiller` 的 post-close reclaim 内部、`quicpolicy`
  的逐构造点生效路径：本轮只核了对外位置与用途。
- APPLE/ANDROID/DESKTOP 的源码不在本 worktree，内核深读覆盖不到。
- 端点 diff 之外另有 **437 条**「区间内改过但两端都不存在」的路径（含 `memorystudy.exe` 二进制入库后
  删除），端点等价不等于未改动；分类表只统计端点 diff 的 1101 个文件并说明了这一点。

### 复跑

```bash
git -C C:\mj-release rev-list --count v0.1.46^{}..v0.1.59^{}          # 1034
git -C C:\mj-release diff --shortstat v0.1.46^{}..v0.1.59^{}          # 1101 / +147966 / -3712
git -C C:\mj-release log --diff-merges=first-parent --numstat --format='__C__%H%x09%s' v0.1.46^{}..v0.1.59^{}
git -C C:\mj-release log --oneline --full-history v0.1.46^{}..v0.1.59^{} -- clients/android   # 默认简化会漏
git -C C:\mj-release grep -l -i -E "memorystudy|receivebudget|quicwindow|quicpolicy|cache_budget|conn_growth" -- KNOWLEDGE
```
