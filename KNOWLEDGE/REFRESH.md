# sing-box 分支知识刷新协议（sing-box Fork Knowledge Refresh Protocol）

> 仓库：`Piggy-Cat-bit-shadow/JiejieBox`（原 `sing-box` 地址会重定向）
>
> 目的：定义一套**长期、可重复的流程**，用来刷新本仓库的 AI 知识库；记录维护所需的设计与证据，无须复制整套源码，也无须在每次提交后刷新。

---

## 正式发布必做

每次执行[正式发布指引](../docs/RELEASE-WINDOWS.md)都包含一次**本版范围的知识刷新**，由发布执行人随版本完成。先读下表，再按 §28A 取证。普通功能提交沿用增量阅读方式。全库校准另按 §35–41 执行。

| 时点 | 执行动作 | 完成依据 |
| --- | --- | --- |
| 准备与冻结（发布指引 §1；批准环境见附录 A.4） | 从 GitHub 按公开时间找上一正式版，排除草稿、预发布和只有 tag 的版本。按[模板](releases/TEMPLATE.md)在候选树外起草版本页、交接和日志，记录候选 SHA 与差异范围。 | 按 §25A、§28A 核对每个变化仓及受影响模块。重新冻结时重算差异，失效证据重新取证。草稿不进入正式索引，不为补文档改动已批准候选。 |
| 内核公开（发布指引 §1 第 5–6 步） | 核对远端 tag、剥离提交、候选树、发布时间、运行和附件。按 §43.3 在 [ci-release.md](modules/ci-release.md) 建立发布事实块，核对并回读本版完整正文。 | 按实际 tag 建立版本页和[索引行](releases/README.md)。若候选与发布树不同，查清差异再引用候选证据。未公开的失败尝试只记录在交接或草稿。 |
| 下游分发（发布指引 §5、§2） | 内核验收后按指引推进 Satelite 与 TestFlight，同时更新知识页。 | 依 §43.5 分别记录 Satelite 的消费提交和双 ABI，以及两个独立 TF 来源（正式 Release / 独立 iOS 候选）的结果与上传、处理和测试组状态。仅确认上传时，其余阶段写未回读。 |
| 产品分支收尾（§5） | 在 `testing` 按下表更新受影响的知识和交接，复核 §28A.5、§28A.7 后提交。 | 交接列出事实块、版本页、模块链接、检查结果和缺口。恢复中断任务时先读已有记录，只补缺项，不重发已有产物。 |

### 本版变化应写到哪里

按「变化仓 → 用户可见行为 → 受影响模块」逐项回查，尤其检查只改依赖或客户端就改变行为的情况。将结果写在版本页 §6，避免只更新版本号与附件清单。

| 变化 | 知识维护要求 |
| --- | --- |
| 每次正式发布 | 更新 [入口](README.md) 的公开版、[版本索引](releases/README.md) 的前后版关系、状态和覆盖统计。核对 §5A–5C 的撤回、仓库反查、升级提示。版本页写本版差异，发布事实块保存各渠道证据，交接链接二者。 |
| 实现、默认值、协议或生命周期改变 | 从[模块地图](modules/README.md)定位主模块及调用方，写明旧行为、现行为、适用平台、边界、固定提交、验证方法及未验项。跨模块变化同步检查 [ARCHITECTURE.md](ARCHITECTURE.md)、[INVARIANTS.md](INVARIANTS.md)、[ACCEPTANCE.md](ACCEPTANCE.md)。配置或交付变化同时核对项目 README 和配置文档。 |
| 依赖、构建或客户端改变 | 按 tag 树查根与测试模块、替换关系、客户端 gitlink、嵌套 Dashboard、原生库和生成产物。核对 [BASELINE.md](BASELINE.md) 的当前消费与 [child-repositories.md](modules/child-repositories.md)。发布后的新 pin 单独标明来源与日期。 |
| 模块新增、拆分或证据更新 | 更新 [INDEX.md](INDEX.md) 和模块地图。按变化核对 [PROJECT.md](PROJECT.md)、[COMMIT-INDEX.md](COMMIT-INDEX.md) 与 [PERFORMANCE-FACTORS.md](PERFORMANCE-FACTORS.md)。新增研究报告同步登记[报告索引](reports/README.md)。历史实测保留原日期和对象。 |

例如仅更新 sing-tun 就改变 UDP 映射的回收时机时，版本页写明哪些连接受影响，转发模块记录由哪一方向的流量刷新计时，验收页给出单向下载的复验方法。若只有打包变化，写明影响的构建档位及运行时无变化的依据。

公开版、验收目标、当前消费、模块校准范围及生产基线分别核对。只推进有新证据的范围，保留未重审章节的原坐标。`FILLED` 只描述版本页覆盖程度。缺证据时按 §28A.6、§43.5 记录 `PARTIAL`、原因、复查入口与下一步。发布成功和知识刷新状态分开报告。

# 2026-11-13 执行修订：先建立系统图，再刷新模块

过去仅从 Git 路径或六窗口清单出发，会把协议、内存、配置、客户端分别写成孤立增量，漏掉跨层的设计目的。大型版本刷新按以下顺序进行；后文详细步骤仍适用。本节是刷新方法，不能替代源码审查。

1. **确认当前目标。** 读取实际 `testing`/远端 SHA、最近已发布 tag、当前 worktree 与子仓固定 pin。历史报告都带自己的旧 SHA；同名“最终”不是当前性证明。旧版知识基线和本次目标分开。
2. **画产品链路。** 从配置及 Provider/规则产物，沿 DNS、路由/策略组、真实拨号和复用、TCP/UDP 转发、换网/低功耗/内存压力、关闭与恢复，到 libbox/daemon/客户端状态反馈，逐段列 owner、输入、输出、失败结算。另列编译档位、依赖 fork 与客户端 pin。遗漏一段就不能宣称整系统刷新。
3. **明确两个建设层次。** v0.1.5–v0.1.6 建立低功耗 governor、路径模型、运行时协调、Go TUN/XHTTP 等基础；本轮 0.1.45 扩展 TrustTunnel/AWG，并深化创建与缓冲预算、跨代驻留、规则配置事务、诊断及跨端请求合同。用两个时期的更新日志寻找主题；以当前源码和依赖消费检查主题是否成立，不把发布文案当证明。
4. **建立“设计目的→生产接点→依赖消费者→反例→证据”矩阵。** 对每项记录父仓/子仓源码、注册与实际调用者、构建标签、相邻模块、不变量、失败/取消/替换/关闭路径、单测/loopback/互通/设备/性能/CI 等级。内存尤其区分创建许可、排队逻辑字节、数组容量、进程 footprint、原生资源与旧代驻留；协议性能区分版本前后、1→4 流并发和不同台架。不得把几个局部上限相加为全局内存承诺。
5. **校准旧知识再写新内容。** 搜索旧模块中“尚无”“不支持”“待做”、硬编码 SHA/构建档位与过期限制；逐条判断现行、被取代、仍未验证。新事实放模块主责位置，交叉模块只放短链接，防止多个版本事实互相矛盾。报告中的缺陷状态应与当前代码复核，不能机械复制。
6. **逐层验收并移动基线。** 更新 PROJECT、ARCHITECTURE、模块图、INVARIANTS、ACCEPTANCE、COMMIT-INDEX，再做跨文件检查。只有所有受影响模块与子仓消费完成事实核对，才将广泛 Production Baseline 移至目标 SHA。若只能完成专题刷新，固定专题目标、记录未审模块及原因，广泛基线不动，不能称“全量刷新完成”。

本次大增量的核对清单：协议注册及 H2/H3/TCP/UDP 角色；Provider/组/规则的配置与版本恢复；DNS/双栈/换网时请求和资源身份；创建、排队、字节、数组、驻留与回收；数据报/MTU/嗅探/半关闭；电源、设备与五端回执；fork 的 root pin、嵌套 gitlink、native 来源、release profile；原始台架及测试反例。任何一项不得仅凭“有测试文件”升格为“本次测试通过”。

---
# 1. 本文档是什么（What this document is）

本仓库采用**快照 + Git 增量**模型：知识库记录已核实的生产基线，使用时再结合基线之后的改动。知识库不要求始终与最新 `HEAD` 同步。

```text
KNOWLEDGE
= verified project understanding up to a pinned Production Baseline

Current AI Context
= KNOWLEDGE
+ production-relevant Git delta after that baseline
```

知识刷新是明确发起的维护工作，适合在以下时机进行：

- 大版本发布或大规模子系统重写之后；
- 较长开发间隔之后，或重大发布冻结之前；
- 上游历史重写或大幅变基之后；
- `baseline..HEAD` 增量过多，已无法高效阅读时。

正常的功能/修复提交**不需要**更新 `KNOWLEDGE/`。

---

# 2. 事实来源层级（Source-of-truth hierarchy）

始终使用以下顺序：

```text
1. Current source code and executable tests
2. Git history / diffs / tags / branch topology
3. CI / build / artifact / interop / device evidence
4. KNOWLEDGE/
5. Historical reports / closure notes / old docs
```

如果 `KNOWLEDGE/` 与当前源码冲突：

> 以源码为准。

如果一份旧报告与当前源码冲突：

> 把该报告当作历史证据，而不是当前事实。

不要为了让文档与代码一致而悄悄重写历史。

应当改为记录：

```text
old claim
current reality
superseding commit
current evidence
```

---

# 3. 核心规则：把增量评审与校准结合起来（Core rule: combine delta review with calibration）

用增量确定深度评审的优先级，但不要假定未变的文档就是正确的。
盘点每一条现存知识，抽样核对它的源码锚点与跨模块结论，再归类为有效、需要更新、
需重写、已过时或证据不足。抽样一旦发现漂移，就扩大评审范围。
历史报告要明确限定在它原有的代码树范围内。

刷新流程是：

```text
read current knowledge baseline
↓
compute baseline..HEAD
↓
classify the delta
↓
map changed paths/commits to subsystems
↓
deep-read only affected subsystems
↓
calibrate existing claims and check coverage gaps even when the delta is empty
↓
update relevant module knowledge
↓
re-check cross-module invariants
↓
move the Production Baseline
```

目标是在保留高重建成本理解的同时，避免重复做全仓库考古。

---

# 4. 第一步：识别真正的生产基线（First step: identify the real Production Baseline）

先查明仓库根目录、worktree 状态、本地与远端分支、远端 head、标签与
发布记录。从仓库入口点确认当前生效的刷新协议；不要假定另一份检出、或
一个名为 `main` 的分支就是权威。保留已存在的改动。目标 SHA 与已发布的标签
要分开记录，并证明两者的祖先关系。如果网络或发布数据不可用，就标记为未知。
绝不要从版本文件推断发布状态。

阅读：

```text
KNOWLEDGE/BASELINE.md
```

提取当前的：

```text
Production Baseline
Release Baseline
Upstream Baseline
Knowledge reviewed date
```

不要把知识文档所在的提交当作生产基线。

这些是不同的概念：

## 生产基线（Production Baseline）

知识库完整描述的最新生产代码 SHA。

它是下列命令的参照点：

```bash
git log  --oneline <production-baseline>..HEAD
git diff --stat    <production-baseline>..HEAD
git diff --name-only <production-baseline>..HEAD
```

### 首次阅读路线的验收（why the entry is checked, not just updated）

外部读者从 `README.md`（开发层入口）进入，先看到什么，本身就是收尾的一部分：范围声明各自正确，整体路径
仍可能把人送到旧结论。因此「入口随流程或模块地图调整」不足以收尾，还要在一次刷新结束前走一遍三条阅读路线：

1. 普通用户从根 `README.md` 选一个特性，能走到用法；
2. 技术读者从开发入口沿一个真实问题理解一个机制及其优化证据；
3. 熟悉上游的读者沿同一页追出原版差异、源码与子仓库的真实消费关系。

三条路线中任一条落到「当前」却指向旧版本标签，就是本轮的缺口，回同一批修正，不另开一期公告。

## 知识修订（Knowledge Revision）

用于标识知识文档最近一次修订的提交。当前基线文件的修订可用 `git log -1 --format=%H -- KNOWLEDGE/BASELINE.md` 查询。

仅含文档的提交**不会**移动生产基线；不要把知识修订 SHA 当作生产基线。

---

# 5. 阅读 diff 之前，先对增量分类（Before reading diffs, classify the delta）

先取得一个粗粒度的视图：

```bash
git log --oneline --decorate <baseline>..HEAD
git diff --stat <baseline>..HEAD
git diff --name-only <baseline>..HEAD
```

不要立刻阅读每一个 diff。

把变更的文件与提交划分为以下高层分组：

```text
PRODUCTION
TEST
CI
BUILD
RELEASE
PLATFORM
DOC
REPOSITORY-HYGIENE
VENDOR/SUBMODULE
```

再按子系统给生产变更分类。

仅含文档的增量通常**不**需要完整知识刷新。

仅涉及 CI 的增量可能只需要更新：

```text
ACCEPTANCE.md
modules/ci-release.md
possibly build-pruning-release.md
```

协议实现的增量不应连带要求重写无关的平台/发布知识。

---

# 6. 分支增量优先（Fork-delta first）

本知识库的作用是描述：

> 本分支相对上游改动了什么。

它**不是**上游 sing-box 文档的替代品。

刷新期间：

```text
fork-owned changes
fork-modified source
fork-added tests
fork-specific CI/build/release behavior
```

优先处理。

只有在回答下列问题之一时，才阅读上游：

```text
What did the fork change from?
What contract did it preserve?
Was this fix inherited or independently implemented?
Was an upstream fix absorbed?
Did upstream rewrite history or rename the equivalent implementation?
```

不要总结无关的上游包。

---

# 7. 上游历史在本仓库中有其特殊性（Upstream history is special in this repository）

`upstream/testing` 可能被强制重写。

因此：

> 仅凭 SHA 祖先关系，并不总能确定来源。

绝不要假定凡是当前无法从 `upstream/*` 到达的提交，都是 fork 创作的。

来源重要时，要多做几项检查。

推荐：

```bash
git rev-list --count <sha> --not --remotes=upstream
git show <sha>
git patch-id --stable
git diff <candidate-a> <candidate-b>
git hash-object <file>
```

谨慎解读。

使用以下来源类别：

```text
OWN
UPSTREAM-INHERITED
UPSTREAM-ABSORBED
EXTERNAL-ADAPTED
CORE-CLIENT-COORDINATED
SUPERSEDED
ARCHIVE-ONLY
UNKNOWN
```

定义：

### 增量合并规则（where a new fact has to land）

对行为有实质影响的增量，必须在**首次相关解释处**合并，或紧邻该处放一条明确的继任指针，并处理与新事实
冲突的旧句与标题。原始增量、run 记录与适用范围仍按原方式保留，用于追溯——它们不代替正文。

判断标准不是「文档里有没有提到」，而是「第一次读到这里的人会不会得到过时的结论」。追加在模块末尾、而
正文前部仍按旧版范围展开，正是修订稿记录的那类缺口。

### 日常归档与集中刷新分开记

日常施工可以把原始日志、实测报告、失败尝试和交接放进既有报告区，附日期、对应提交或 run、覆盖与未决项；
这**不表示正文已重审**。集中刷新是另一个动作：重审旧正文、合并增量、校准范围、修正入口，并留下本轮记录：
日期、固定主仓 SHA、该 SHA 的锁或实际子仓快照、实审范围。某模块审核面窄、缺平台或只是证据搬迁，直接标注。

## 自有（OWN）

由 fork 创作、仍然存活的变更。

## 上游继承（UPSTREAM-INHERITED）

当前存在的行为，只是因为 fork 保留了上游行为。

不要逐一列出继承来的上游提交。只有当继承本身对未来的决策重要时，才记录它。

## 上游吸收（UPSTREAM-ABSORBED）

上游的某个修复或行为被有意引入 fork，可能换了 SHA，也可能以重写的实现出现。

## 外部改编（EXTERNAL-ADAPTED）

fork 实质上派生自另一个实现或项目，之后作了改编。

只在有真实来源证据时使用。绝不要仅凭代码相似就推断。

## 核心-客户端协同（CORE-CLIENT-COORDINATED）

它的正确性依赖对应的 Apple / Android / libbox 客户端契约变更。

## 被取代（SUPERSEDED）

一个历史 fork 提交，它的行为已不是当前行为。

只有它能解释以下内容时才保留：

- 为什么最终设计看起来不寻常，
- 为什么某个诱人的做法是错的，
- 为什么回归很容易被重新引入。

## 仅归档（ARCHIVE-ONLY）

有意排除在当前行为之外的历史证据。

---

# 8. 提交分类法（Commit classification taxonomy）

每一个重要的存活变更都应按语义归类。

可以使用一个或多个：

```text
FEATURE
FIX
HARDENING
PERF
MEMORY
ZERO-COPY
COMPAT
LIFECYCLE
ROUTING
DNS
SNIFF
CHAIN-PROXY
MASQUE
NAIVE
PLATFORM
LIBBOX
BUILD
PRUNING
TEST
INTEROP
CI
RELEASE
DOC
REPOSITORY-HYGIENE
```

不要强行把提交归入单一类别。

示例：

```text
Commit: abc123
Subsystems:
- MASQUE
- buffer ownership

Types:
- FIX
- HARDENING
- ZERO-COPY

Provenance:
- OWN
```

---

# 9. 不要以扁平列表的方式来记录提交（Do not document commits as a flat list）

提交索引只是导航。

真正的知识必须按**演进主题**组织。

错误示例：

```text
abc123 -> FIX
def456 -> FIX
ghi789 -> TEST
```

正确示例：

```md
## Upload scheduler backpressure

Initial problem:
...

Evolution:
- abc123 introduced ...
- def456 corrected ...
- ghi789 added the regression guard ...

Superseded approach:
- xyz999 ...

Final behavior:
...

Why this design:
...

Evidence:
...

AI caution:
...
```

真正要记录的是**最终设计主题**，而不是单个提交。

---

# 10. 子系统地图（Subsystem map）

每次刷新都不要假定当前的模块地图永久正确。

从既有地图出发，但要重新评估：变更的代码应归入既有子系统，还是需要拆分/合并。

当前主要知识域可能包括：

```text
Core lifecycle / runtime coordination
Path selection / physical-path validation
Routing
DNS / consumer-driven demand
Chain proxy / detour
Sniff
MASQUE / CONNECT-IP
Naive / HTTP transport
Network epoch / reuse
Data-path optimization
Traffic scheduling / classes
Buffer ownership / zero-copy / splice
MTU / buffer geometry
Power / mobile lifecycle
libbox / platform contract
Build tags / pruning
Apple / Android build linkage
CI / release / artifact provenance
Interop / adversarial verification
```

这些是**所有权域**，不是强制的文件名。

---

# 11. 何时拆分模块（When to split a module）

以下条件中至少有两项为真时，就拆分模块：

```text
different invariants
different commit evolution
different acceptance gates
different source ownership
different AI cautions
different likely future tasks
```

示例：

如果将来一个修 `sniff` 的 Agent 必须加载大量无关的 MASQUE 与 DNS 知识，这个模块就太宽了。

---

# 12. 何时合并模块（When to merge modules）

出现下列情况时，合并两个模块：

```text
they always change together
they share the same ownership
they share the same invariants
they share the same verification path
their separation causes duplicated explanations
```

不要为了让目录看起来有条理就拆分。

---

# 13. 每个重要模块的必需结构（Required structure for every important module）

每个被维护的子系统文件只应包含真正增加价值的章节，但推荐的结构是：

```md
# <Subsystem>

## Scope


## Evidence level

证据标签**只有一套**，定义在 §16。写模块时从下列里选，不自造新词：

```text
VERIFIED_SOURCE  读清了源码并能指出位置
VERIFIED_GIT     从提交/树对象读回的事实
VERIFIED_UNIT    单元测试覆盖（写出测试名）
VERIFIED_INTEGRATION / VERIFIED_INTEROP / VERIFIED_CI / VERIFIED_ARTIFACT / VERIFIED_DEVICE
INFERRED         推断，未直接验证
UNVERIFIED       未验，写清缺什么
UNKNOWN / BLOCKED_BY_ENVIRONMENT
```

一些便捷说法必须映射到上表，不得当标签用：「本轮 CI 实跑」→ `VERIFIED_CI`；「从远端/文件
读回」→ `VERIFIED_SOURCE` 或 `VERIFIED_GIT`（按对象选）；「未执行」→ `BLOCKED_BY_ENVIRONMENT`。**`SKIP` 不等于 `PASS`**。

## Current design

## Why it is designed this way

## Relationship to upstream

### Inherited unchanged
### Modified
### Extended
### Upstream fixes absorbed
### Intentionally not modified

## Provenance

### Important commits
### Superseded attempts
### External/client coordination

## Hard invariants

## Current conventions

## Important evolution

## Verification

## Known limitations

## AI cautions

## Follow-up
```

不是每个模块都需要全部标题。

不要添加空的样板章节。

---

# 14. 硬性不变量必须在每次刷新时重新审计（Hard Invariants must be re-audited on every refresh）

先前的不变量不会自动永久有效。

对每一条现存不变量逐条提问：

```text
Is this still true?
Why must it be true?
What fails if it is violated?
What evidence supports it?
Has a newer implementation made it obsolete?
Is it actually only a convention?
```

只有当某条规则得到以下一项或多项支持时，才保留为**硬性不变量（Hard Invariant）**：

```text
protocol correctness
memory / ownership safety
ABI contract
platform hard constraint
verified concurrency/lifecycle bug
release artifact integrity
explicit product ownership
repeatable test/interop evidence
```

否则降级为：

```text
Current Convention
Optimization Strategy
Design Preference
Implementation Detail
```

不要无意间把当前实现冻结下来。

---

# 15. 硬性不变量与当前约定（Hard Invariant vs Current Convention）

严格区分这两者。

## 硬性不变量（Hard Invariant）

除非架构本身有意改变，否则未来代码必须遵守的规则。

示例：

```text
A buffer cannot be retained after ownership transfer.
A snapshot must not be interpreted as a transition edge.
A route validation pass must not dial a real outbound.
A released artifact must correspond to the verified binary.
```

## 当前约定（Current Convention）

一种当前成熟的设计，日后可以被更好的实现替换。

示例：

```text
Current scheduler data structure
Current cache organization
Current helper naming
Current build-script layout
```

---

# 16. 证据分级（Evidence classification）

每一项重要结论都应标注精确的证据级别。

允许的级别：

```text
VERIFIED_SOURCE
VERIFIED_GIT
VERIFIED_UNIT
VERIFIED_INTEGRATION
VERIFIED_INTEROP
VERIFIED_CI
VERIFIED_ARTIFACT
VERIFIED_DEVICE
INFERRED
UNVERIFIED
UNKNOWN
BLOCKED_BY_ENVIRONMENT
```

绝不要提升证据级别。

禁止的示例：

```text
unit test -> interop proof
CI declaration -> CI execution proof
build success -> runtime proof
static audit -> device behavior
one platform -> all platforms
SKIP -> PASS
```

### 三类内容分开写（stable mechanism / fixed snapshot / live identity）

稳定机制说明写「为什么这样设计、必须保住什么」；固定历史快照写「某候选在某日期的实测」，带日期与 SHA，
可以长期保留；实时工程身份（当前 pin、当前生产者 run、当前公开版本）不手抄，指向权威文件：
`release/source-lock.json`、`release/android-libbox-binding.json`、客户端的 `libbox.lock.properties` 与
`release/pin-runs.json`。

当前说法不得依赖旧段落「碰巧命中」门禁：`scripts/ci/check-knowledge-facts.py` 只校验模块名与 SHA 出现在
同一行，不校验同一行的说明、生产者、真实分支或构建是否执行过——通过只证明它实际检查的内容。

## 16.1 声明状态（claim status）与证据级别分开

证据级别回答「这条结论有多可信」；**声明状态**回答「文档说的东西在树里到哪一步」。两者不得混用：
`DECLARED-NOT-IMPLEMENTED` 是 claim status，不是 §16 的证据级别，也不得用它替代
`UNVERIFIED`/`BLOCKED_BY_ENVIRONMENT`。

```text
DECLARED-NOT-IMPLEMENTED   文档/注释声明了能力，树里没有实现、没有接线
IMPLEMENTED-NOT-RUN        有 workflow/脚本/注册，但没有执行证据（无 run ID/产物）
IMPLEMENTED-BLOCKED        已接线，执行被外部环境阻塞（钥匙串、签名、设备、凭证）
IMPLEMENTED-VERIFIED       有具体 run ID + 产物/回读
```

规则：

- 状态必须落在对应模块的 `Known limitations`/`Follow-up`（标题不存在就新建），不能只写在正文叙述里。
- `IMPLEMENTED-BLOCKED` 必须记录：阻塞点、证据（错误原文/run ID）、所需环境/凭证、下一步动作。
- 任何发布面（内核/Satelite/TestFlight）为 `IMPLEMENTED-BLOCKED` 时，不得把整轮发布写成完成（见 §43.5）。
- **主落点与镜像**：claim status 的**主落点**是对应模块的 `Known limitations`/`Follow-up`；`modules/ci-release.md`
  的发布事实块与 §40 的 declared-vs-implemented 表是**镜像**，必须与主落点一致，不得只写在镜像里。
- **判定检查（可复跑）**：用 `git ls-files '.github/workflows/*' 'scripts/*'` 与 registry/服务注册判断
  「有无实现或接线」；用 `gh run list --commit <sha>` / artifact 判断「有无执行证据」。workflow 仅文件存在
  不等于接线：还要看 `on:`/调用方（`grep -n '^on:' .github/workflows/<file>`、`gh workflow list`），
  无触发入口或无调用方仍判 `DECLARED-NOT-IMPLEMENTED`。四态映射：无实现或接线 → `DECLARED-NOT-IMPLEMENTED`；
  有实现/接线、无执行证据 → `IMPLEMENTED-NOT-RUN`；执行被钥匙串/签名/设备/凭证阻塞 → `IMPLEMENTED-BLOCKED`；
  有具体 run ID + 产物回读 → `IMPLEMENTED-VERIFIED`。

---

# 17. 验证条目应当可执行（Verification entries should be executable）

重要的验收规则要记录：

```text
Requirement
Subsystem
Why
Evidence level
Current status
Relevant source/test
How to re-check
Required environment
```

优先写命令，不要写散文。

示例：

```text
Requirement:
Start-time physical-path validation performs no dial side effect.

Evidence:
VERIFIED_UNIT

Re-check:
go test ./common/physicalpath/... -run <test>
```

如果命令无法在当前环境中运行：

```text
BLOCKED_BY_ENVIRONMENT
```

不要标记为 PASS。

---

# 18. 嗅探刷新规则（Sniff refresh rules）

嗅探相关文件变更时，检查增量是否影响以下方面：

```text
peek/read behavior
buffer ownership
allocation
partial payload handling
timeout behavior
TCP/UDP semantics
TLS detection
HTTP detection
QUIC detection
fragmentation
metadata propagation
routing contract
chain-proxy interaction
false positive / false negative behavior
```

谨慎地给变更分类：

```text
PERF
FIX
HARDENING
BEHAVIOR CHANGE
TEST ONLY
```

除非行为确实改变，否则不要把分配次数减少描述成协议语义变更。

---

# 18A. TUN 与系统代理路径（TUN and system-proxy paths）

当 TUN、Mixed 入站或它们使用的路由与拷贝路径发生变化时，应分别追踪 TCP 和 UDP：

1. 确认流量从哪个入口进入，以及协议识别、认证、首包缓存和路由元数据在哪里处理。
2. 检查 TUN 栈启动与网络重置的交接、本地目的地址处理、FakeIP 和 DNS 劫持的先后顺序。
3. 区分普通 TUN、Linux auto-redirect 和系统代理入口：逐一核对是否消费旁路裁决、能否接管 splice、失败后如何回退，不能把某条路径的优化推广到所有入口。
4. 检查嗅探读取的超时、分片、首包重放和缓冲区所有权；根据 §18 区分性能优化与行为变化。
5. 更新 `modules/data-path-optimization.md`、`modules/sniff.md` 及相关索引和验收条目。分别记录源码、测试替身、真实设备和端到端验证的范围；没有实测时不要给出吞吐提升数字。

---

# 19. 链式代理 / 路径选择刷新规则（Chain proxy / path-selection refresh rules）

路由 / selector / detour / 链式逻辑变更时，要显式评估：

```text
ControlPath
PhysicalPath
group selection
detour
failover
cycle detection
start-time validation
runtime selection
DNS lookup side effects
dial side effects
state mutation
```

最重要的问题是：

> 校验只检视了拓扑，还是意外执行了选择/拨号/解析？

行为改变时，更新：

```text
path-selection module
routing module
DNS module if relevant
ACCEPTANCE
INVARIANTS
COMMIT-INDEX
```

---

# 20. DNS / 路由刷新规则（DNS / routing refresh rules）

检查变更是否影响：

```text
consumer demand
DNS transport activation
cache behavior
FakeIP
rule-set demand
route lookup
resolver detour
network epoch
stale state
network switch
leak prevention
```

如果新行为明确是横切的（cross-cutting），就不要把 DNS 与路由分开记录。

但也不要因为一个提交同时触及两者，就把它们合并成一个模块。

---

# 21. MASQUE 刷新规则（MASQUE refresh rules）

MASQUE 是 fork 的高价值领域。

任何 MASQUE 相关的刷新都应检视：

```text
CONNECT-IP
CONNECT-UDP
HTTP/2
HTTP/3
DATAGRAM
capsules
fallback
session lifetime
stream lifetime
buffer ownership
batching
PREF64
PTB
MTU
DNS role
error handling
cleanup
interop
```

始终区分：

```text
upstream inherited base
fork-added feature
fork fix
fork hardening
interop evidence
```

如果某个变更只改了一条传输路径，就不要声称所有 MASQUE 路径都变了。

---

# 22. Naive 刷新规则（Naive refresh rules）

Naive / HTTP 传输变更时，检视：

```text
client
server
CONNECT behavior
auth
headers
TLS
transport reuse
shutdown
error mapping
dependency compatibility
interop
```

不要仅凭依赖变更就推断“原生 Naive 对等性（Native Naive parity）”。

---

# 23. 缓冲区所有权 / 零拷贝刷新规则（Buffer ownership / zero-copy refresh rules）

这个领域要格外谨慎地记录，因为未来的“优化”可能悄悄破坏正确性。

对变更的热路径回答：

```text
Who owns the buffer?
When is ownership transferred?
When can it be reused?
When must it be copied?
Can the callee retain it?
Can it return to a pool?
Can a later async path still reference it?
```

记录：

```text
ownership invariant
copy boundary
pool/release rule
relevant tests
known unsafe tempting optimization
```

不要只写：

```text
"zero-copy optimized"
```

---

# 24. 网络 epoch / 复用刷新规则（Network epoch / reuse refresh rules）

如果网络切换、DNS 失效、路由失效、连接复用、接口切换或资源退役有变更，就要确定：

```text
who produces the epoch
who consumes it
whether the epoch is global or partial
what becomes stale
when stale resources are retired
whether rebuild is eager or lazy
what happens to live connections
```

没有证明时，绝不要把某个子系统内部的代次计数器泛化成全 fork 的不变量。

---

# 25. 移动生命周期 / 平台契约刷新规则（Mobile lifecycle / platform contract refresh rules）

核心/客户端生命周期 API 变更时，检视与以下对象的契约：

```text
sing-box-for-apple
satelite-one
```

仅在必要时。

区分：

```text
raw platform fact
level
edge
snapshot
event
core policy
client policy
```

首选的所有权模型应当经过验证，不能假定：

```text
client reports platform facts
core interprets policy
```

API 变更时，更新：

```text
libbox-platform-contract
power/mobile lifecycle
relevant acceptance rows
client coordination provenance
```

子仓库的变更属于核心知识范围：源码级评审与所有权按 §25A 执行。知识保持简洁，不要复制整个客户端仓库。

---

# 25A. 子仓库属于内核知识范围（Child repositories are part of the kernel knowledge scope）

内核知识库也覆盖内核使用或随产品发布的关联仓库，包括客户端 gitlink、嵌套 gitlink、
fork 的 Go 模块和受控原生组件。每次刷新时，应从 `.gitmodules`、`go.mod`、`test/go.mod`
以及现有发布清单和锁文件发现依赖，不要依赖固定仓库列表。

分别核对并记录：

1. 父仓库基线和目标版本中的 gitlink 或 replace SHA，以及对应子仓库的固定版本。
2. 子仓库当前产品分支的名称和分支头，确认它是否与固定版本一致。子仓库可能在父仓库没有
   新提交时独立更新；尚未被父仓库引用的改动要单独标注，不能写成已发布的内核行为。
3. 比较子仓库的新旧源码与测试，不只看提交标题或历史报告。检查嵌套依赖、ABI 和客户端
   契约、构建输入、生命周期及发布证据。源码对象无法获取，或平台、符号链接影响检查时，
   要明确记录；子仓库变化重大时应扩大审阅范围。
4. 更新受影响的模块、索引、模块表、不变量和验收记录。保留有价值的设计原因、故障模式和
   复查入口，但不复制整个子仓库，也不把 gitlink 本身当作源码已经审阅的证据。
5. 提交前重新核对固定版本和分支头。知识刷新不应改动客户端工作树、gitlink、子仓库分支、
   Go pin、工作流或发布配置；可以安全抓取 Git 对象或读取远端源码。重要且必需的子仓库
   版本无法检查时，应标记覆盖不完整，保留原生产基线。

父仓库基线只说明它固定使用了哪些版本，不代表子仓库各分支的最新状态。应另行记录检查的
子仓库分支头和时间，并区分静态检查、单元测试、CI、构建与真实设备测试的证据范围。

---

# 26. 构建 / 裁剪刷新规则（Build / pruning refresh rules）

构建标签、协议注册、生成器或发布 profile 变更时，确定：

```text
which binaries/platforms are affected
which protocols are included/excluded
whether config validation changes
whether dependency closure changes
whether binary size or memory is the goal
whether a client/server build profile differs
```

没有证据时，绝不要把临时的发布 profile 变成永久不变量。

---

# 27. Apple / Android 构建链接刷新规则（Apple / Android build-linkage refresh rules）

任一客户端 pin 或 libbox 构建契约变更时，验证：

```text
core SHA
client SHA
ABI/API compatibility
build scripts
provenance checks
artifact content
```

单个元数据值不能作为二进制来源证明。

优先使用：

```text
binary inspection
artifact hash
embedded build info
ABI gate
```

前提是仓库已经提供。

---

# 28. CI / 发布刷新规则（CI / release refresh rules）

工作流或发布代码变更时，分别归类：

```text
workflow declared
workflow actually ran
artifact produced
artifact verified
artifact released
```

不要把它们混为一谈。

工作流触发器变更时，记录：

```text
branches
tags
paths filter
manual dispatch
automatic gate scope
```

如果仅文档的 push 触发了昂贵的验证，那属于工作流的属性，不是生产代码的事实。

本节只管「发布链路本身」的事实。**这一版在代码上变了什么**由 §28A 的版本页回答；两层的分工与
主落点见 §28A。

---

# 28A. 版本增量整理（version delta）：从冻结候选到版本页

§28 把发布面的四件事（声明、执行、产物、发布）分开，§43.3 规定每版必须留下的发布事实块。
两者都不回答用户真正的第一个问题：**这一版相对上一版，代码上变了什么、我看得到什么差别。**
版本页补这一层，主落点是 [`releases/README.md`](releases/README.md) 的索引与
`releases/vX.Y.Z.md`；字段定义与 [`releases/TEMPLATE.md`](releases/TEMPLATE.md) 是同一份，
改字段必须两处同时改。

## 28A.1 两层事实来源，不得混用

| 层 | 回答什么 | 权威文件 / 读法 | 什么时候固定 | 典型误用 |
|---|---|---|---|---|
| **发布身份** | 这一版发布了什么：tag → 剥离 SHA、锁、附件、运行、三个发布面 | `git show '<tag>^{}:release/source-lock.json'`、`...:go.mod`、`git ls-remote`、`gh release view` | 发布后**永不移动** | 把候选期或树 tip 的 SHA 写成发布身份 |
| **当前消费** | 树 tip 现在在用哪组 pin | [`BASELINE.md`](BASELINE.md) 的 pin 表、`release/source-lock.json`（工作树） | 随分支移动 | 把 BASELINE 的 pin 抄进版本页 —— 那是 tag **之后**的消费 |

只需一句判据：**版本页里的每个 pin 都必须能从 `'<tag>^{}'` 读出来**。读不出来的，是当前消费，
不是本版发布内容。tag 之后 `testing` 会继续前进、换 pin、甚至换 `release/JIEJIE_VERSION` 的方向，
这是正常的，不是矛盾；把两者写混才是矛盾。

## 28A.2 三段时间轴

1. **冻结候选后（正式发布先起草）**：范围是 `<上一正式版>^{}..<候选>^{}`（**左开右闭，上一版在左**），
   页面状态只能是 `PARTIAL`，页首写候选 SHA，并注明「发布身份待回读」。这一步的目的只是把差异和证据先固定下来，
   避免发布后再回查 700 个提交。
   **方向写反会得到一个静默的零**：同一组提交 `git rev-list --count 'v0.1.59^{}..v0.1.60^{}'` 是 **706**，
   反过来 `'v0.1.60^{}..v0.1.59^{}'` 是 **0**——不报错，只是把「这一版变了什么」写成「什么都没变」。
   写完先看一眼数字是不是 0。
2. **发布后（必须做）**：回读 tag → 剥离 SHA、附件清单、三个发布面各自的运行与状态；把页首的「候选」
   换成 tag 的真实值，并核对候选树与 tag 树是否同一棵（`git rev-parse '<候选>^{tree}'` 与 tag 树比对）。
3. **固定版本页（`FILLED`）**：页首六项齐全、覆盖清单齐全、不确定项单列。此后本页是**固定历史快照**，
   只有在发现事实错误时才改，并把更正写进页末的变更记录。

## 28A.3 输入清单（每次按同一顺序跑）

```sh
# 0. 身份：tag 存在吗、剥离到哪
git ls-remote origin 'refs/tags/v0.1.60' 'refs/tags/v0.1.60^{}'
git rev-parse 'v0.1.59^{}' 'v0.1.60^{}'

# 1. 规模：完整范围、第一父链、合并提交、文件增删
git rev-list --count 'v0.1.59^{}..v0.1.60^{}'
git rev-list --count --first-parent 'v0.1.59^{}..v0.1.60^{}'
git rev-list --count --merges 'v0.1.59^{}..v0.1.60^{}'
git diff --shortstat 'v0.1.59^{}' 'v0.1.60^{}'

# 2. 落点：哪些目录真的在动（决定写哪几个模块小节）
git log --no-merges --name-only --format='@@%h %s' 'v0.1.59^{}..v0.1.60^{}'   # 再按一级/二级目录计数

# 3. 锁与消费：主仓依赖、客户端 gitlink、嵌套子仓
git diff 'v0.1.59^{}' 'v0.1.60^{}' -- go.mod .gitmodules clients/ release/source-lock.json release/dependencies.json

# 4. 发布面：附件与运行
gh release view v0.1.60 --json assets,publishedAt
gh run view <id> --json jobs,conclusion,headSha
```

依赖仓与客户端仓**各自**按 §4 表格里的 `旧..新` 再跑一遍 `git log`／`git diff`；
「锁没变」也要写一行「已核、无变化」，否则覆盖清单是空的。

## 28A.4 归并规则：把几百个提交写成十几条概述

- **按用户可理解的变化归并，不按提交列。** 一个改动横跨主仓 + 依赖 + 客户端时合成一条主条，
  下面挂各仓证据；不要让同一次改动在三个模块里各写一遍。
- **同一改动的多轮修补合成一条**，用首个提交与最后一个修正作证据；中间的重试只在负例里出现。
- **例行提交批量归并**：`chore`／`test`／`docs`／`ci` 里不影响运行时的，归到覆盖清单的「已核」，
  不占正文。但**构建档位、发布工具、原生库重建**不属于例行提交——它们改变产物身份。
- **上游同步与自有实现分开记**：`docs/fork/` 的台账、`release/pin-runs.json` 的 `observed_tips`
  是归属的线索，不是结论；结论按最终树与可比补丁给（§7，且遵守 `AGENTS.md` 的 provenance 警告）。
- **默认值变化优先写**：不写字段也会变的默认值，是升级影响里最容易漏、后果最直接的一类。

## 28A.5 覆盖检查（按仓回查）

1. 从**每个变化仓**出发，回到版本页：要么有一条用户可见条目，要么在覆盖清单里写「已核、无用户可见变化」，
   要么写「未核 + 缺什么」。三种之外没有第四种写法。
2. 从**每个条目**出发，回到仓：证据里的 `commit` 必须落在 `<该版索引的「对比基线」>^{}..<本版 tag>^{}` 内
   （依赖仓则落在自己的 pin 区间内）。**不要写成「本版号减一」**：跨版本线时上一正式版是上一条线的最后一个
   （例如 `v0.2.0` 的基线是 `v0.1.60`），减一会得到不存在的版本名；首版则没有基线，范围从首个正式版自身起算。落在区间外的提交不是本版的证据。
3. 依赖清单里**未变的 pin 也要列**，写「同前」；否则读者无法区分「没变」与「没看」。
4. 负例至少一条：回滚、未接入、只改测试、pin 未消费，四类里有哪类写哪类。

## 28A.6 历史回填（同一套输入，证据强度递减）

- **可用资料的边界**（截至 2026-12-12 实测）：`0.1.47` 起有 §43.3 发布事实块；`0.1.42` 起有逐版
  `docs/releases/*-HANDOFF.md`；更早只有 tag、当时的公告与零散报告。回填时先查该版落在哪一档，
  再决定能写到什么程度——**不要用后期的资料去装饰早期的版本**。
- **早期没有 `release/source-lock.json`**：从 tag 树的 `go.mod`（`replace` 段）、`.gitmodules`、
  `clients/*` 的 gitlink 重建「仓 → pin」，并把重建结果与同一时期的 `docs/` 记录交叉核对。
  对象缺失时写清缺的是哪个仓、哪一版，不推测 pin。
- **版本存在性不能只看今天的 tag**：`0.1.38` 的 tag 曾存在，因产物与承诺不一致被弃用；今天既无本地 ref 也无远端 ref，
  **推送与删除的过程没有留下记录**。可写的只有"当时有候选 tag、现无 ref、过程未证实"这三段，不要写成"被删除"。
  只有提交正文留有证据（见 `releases/README.md` §3）。判定一版是否存在过，要同时查 tag、
  GitHub Releases、交接文档与提交正文。
- **`PARTIAL` 的判据只针对"该版实际提供的交付面"**：某一版根本没有安排 Satelite/TF 这类面时，记 `不适用`，
  不记成"证据缺失"，也不拉低整版状态；只有该版提供了那个面、却缺证据时才算 `PARTIAL`。
- **未确认的版本单列**，状态用 `GAP` 或 `NOT-A-RELEASE`，不建版本页；它们的提交已经落在相邻两版的
  比较范围内，在那一版的不确定项里按名列出即可。
- **回填怎么留证据**（2026-12-12 全量回填 49 版时的做法，可复跑）：一版一份证据 JSON（区间计数、
  diffstat、按目录 numstat、全部非例行提交、两端依赖 pin、客户端 gitlink、交接与附件），页面只写它能支持的结论；
  写完后用脚本校验"每条被引 commit 必须落在 `<前一版>..<本版>`"，跨仓 SHA 必须能在对应仓查到。三条约束缺一不可：
  **数字抄证据、引用落区间、状态从页面派生**（索引行与汇总不许手改）。工具与输出留在交付包的 `证据/` 下
  （`collect-evidence.py`、`validate-pages.py`、`sync-index-status.py`、`append-cross-repo.py`）。

## 28A.7A 三条硬要求（2026-12-13 起适用）

### 28A.7A.1 缺锁条目时的重建，与分叉依赖的计数口径

`release/source-lock.json` 不是每一版都有。缺它时，**回查该版的有效 `go.mod`**（`require` + `replace` 两段）
与 `.gitmodules`、`clients/*` 的 gitlink 重建「仓 → pin」，并写清重建来源；不要把当前版本的锁当成历史事实。

分叉依赖（本仓 fork 了上游的仓）在写「领先 / 落后」时必须给**双向独有数**，再**直接比较两端树**：

```sh
# 计数是范围证据，不是内容证据
gh api repos/<fork>/compare/<upstream-branch>...<owner>:<fork-branch> --jq '.ahead_by, .behind_by'
# 真正说明差异的是树与补丁
git diff --stat <upstream-pin> <fork-pin>
git log --oneline <upstream-pin>..<fork-pin>   # 与反向各一次
```

祖先计数只能证明拓扑与范围；**未做内容比较或比较被跳过时，如实写「未比较」并计数**，不要用「领先 N 条」代替
「这些差异有没有处置」。实际消费（主仓锁里的 pin + gitlink）与拓扑（两端独有数）分别取证，两者不可互相顶替。

### 28A.7A.2 发布面各自取证；Cronet 四层身份单列

每个发布面（内核 tag、Android/SFA、Apple Libbox/TestFlight、Desktop、Dashboard、Satelite）用**自己的**
tag、构建记录与实际消费身份取证。**主仓锁不能替独立仓和 TestFlight 背书**：锁只说明内核锁了哪个客户端 commit，
不说明那个客户端的产物被构建、签名、上传或可测。

缺证据时写清**影响**与**恢复条件**（缺哪个产物/哪次上传/哪台设备），不要用相邻面的绿灯顶替。该版**没有安排**
的交付面记 `不适用`，不记 `证据缺失`，也不因此拉低整版状态。

Cronet 的四层身份必须单列，不能合成一句「Cronet 已更新」：

| 层 | 身份 |
| --- | --- |
| 源码 | `cronet-go` 的源码提交 |
| 原生构建 | 产出 `lib/*` 的那次构建 |
| `go` 发布线 | 模块发布提交（`all` 与 29 个平台模块同代） |
| 内核消费 | 主仓 `go.mod` 的 `replace` 指向的版本 |

四层任意两层不一致时，写清哪一层是旧的、影响哪些平台、以及重新对齐的条件。

### 28A.7A.3 发布正文与知识页的完成顺序

1. 冻结后沿用 §28A.2 的 `PARTIAL` 草稿。新候选正文唯一来源是 `CHANGELOG.md` 中该版本的一个非空 `## [vX.Y.Z](...)` 节；`release-notes.py` 在 `kernel-release` freeze、`release.yml` 解析后和共享 publisher 写入前校验，缺节/重复/空白/错版会阻断，且 draft/public 都按 API 回读同源正文。`.github/RELEASE_NOTES.md` 不再被读取，不能靠旧文件或“发布后再补”绕行。**当前候选已加入 v0.1.68 非空节并通过提取预览**；它不能在旧 SHA 批准上直接发布——加入正文改变了候选 SHA，必须按最终候选重新冻结、重新取得同 SHA 证据与批准。唯一历史例外是 **tagged recovery** 对自身无版本节的历史 tag（当前登记 `v0.1.67`）使用 `scripts/ci/historical-release-notes/manifest.json` 绑定公开正文（版本/tag/剥离 SHA/`body_sha256`/来源）；新候选从不接受 fallback，未知 tag 或摘要不符也拒绝。
2. 公开后按[发布指引](../docs/RELEASE-WINDOWS.md) §1 第 6 步回读资产与正文；正文必须与冻结前已审核的来源一致，不从发布后日志反向生成新的事实。旧版本 v0.1.66 的空白/后补与 v0.1.67 的历史记录只作失败教训，旧「略」占位已结束。读回一致后再推进下游分发。
3. 各发布面有结果后同步更新正文、[CHANGELOG.md](../CHANGELOG.md) 和交接。对外只用一句汇总涉及仓库数与新增提交总数，按仓计算过程留在版本页。证据不足时注明未核范围。核实覆盖后再按模板判定版本页状态，补证只改记录，保留已发布的 tag、资产和签名。

## 28A.7 职责、触发时机与门禁

| 项 | 约定 |
|---|---|
| 谁写 | 发布执行人之外的维护者可以先起草；至少由**撰写者之外的一人**抽样复算一条主仓结论、一条依赖结论、一条客户端结论 |
| 何时触发 | 正式发布按[正式发布必做](#正式发布必做)执行，冻结后起草，公开后补齐。普通功能提交不触发 |
| 主落点 | 发布身份 → `modules/ci-release.md` 发布事实块；代码变化 → `releases/vX.Y.Z.md`；机制 → `modules/`。同一事实只在一处维护，另处用链接 |
| 门禁 | `scripts/ci/check-knowledge-facts.py`：covers 入口版本与目标 SHA、报告索引、55 项矩阵、`verify-evidence` 规则；**does-not-cover** 版本页内容、pin 是否等于 tag 锁、链接是否可达、概述是否漏了某个仓。`scripts/ci/check-release-pages.py` 另管版本索引：每个**本项目**的 `v*` tag 有且只有一行（继承的上游 tag 用 `git ls-remote --tags upstream` 排除；问不到就降级并明说），每行的剥离 SHA 与上一正式版邻接，行只能链自己的版本页。后四项靠 §28A.5 的人工回查与复核者抽查，`门禁 PASS` 不代表它们通过（§43.4） |
| 复核命令 | 见 `releases/README.md` 末尾「复核命令」；只读，可在任意 checkout 上跑 |

---

# 29. 历史文档（Historical documents）

历史报告在以下方面有用：

```text
why a fix exists
failed approaches
device evidence
interop evidence
branch consolidation
release incidents
```

但把它们当作当前事实就有危险。

每次刷新都要给重要文档分类：

```text
KEEP
ABSORB
ARCHIVE
DELETE
```

## 保留（KEEP）

仍在运维上有用，且当前有效。

## 吸收（ABSORB）

包含应当归入 `KNOWLEDGE/` 的持久知识。

## 归档（ARCHIVE）

有用的历史证据，但不是当前事实。

## 删除（DELETE）

本轮的实际分类结果见 [历史文档分类 2026-12-09](ARCHIVE-CLASSIFICATION-2026-12-09.md)：它把每一类落到具体路径与理由上，本节的四段定义是判据，不是清单。

重复、过期，或已被完全取代、不再有任何证据价值的。

拿不准时：

```text
ARCHIVE
```

---

# 30. AI 注意事项（AI cautions）

每个子系统只应保留高价值的注意事项。

一条有用的 AI 注意事项，描述的是这样一类变更：

```text
looks reasonable locally
but violates a non-local design or proven constraint
```

示例：

```text
Do not preview a route by actually selecting/dialing it.
Do not merge snapshot and event semantics.
Do not retain a transferred pooled buffer.
Do not assume a metadata pin proves binary provenance.
Do not rebuild all stale resources merely because an epoch changed.
Do not duplicate policy interpretation in mobile clients.
```

避免下面这种泛泛的警告：

```text
"be careful"
"run tests"
```

---

# 31. 跨文件一致性检查（Cross-file consistency pass）

移动基线之前，比较：

```text
AGENTS.md
KNOWLEDGE/README.md
KNOWLEDGE/BASELINE.md
KNOWLEDGE/PROJECT.md
KNOWLEDGE/ARCHITECTURE.md
KNOWLEDGE/INVARIANTS.md
KNOWLEDGE/ACCEPTANCE.md
KNOWLEDGE/COMMIT-INDEX.md
KNOWLEDGE/modules/*
README.md
important historical reports
```

查找：

```text
same SHA described differently
same subsystem with conflicting ownership
same claim with different evidence status
fixed issue still listed as active
superseded commit described as current
upstream inherited behavior mislabeled OWN
fork feature mislabeled upstream
release baseline confused with knowledge revision
```

结束之前要解决它们。

检查本地 Markdown 链接与源码路径/符号时，用符号搜索，不要假定历史行号仍然适用。
把 TUN/网络变更、路由/DNS/快速路径权威、双栈拨号与回退、协议/TLS/QUIC 生命周期、
平台回调以及 fork 依赖 pin 放在一起评审。盘点真正注册的协议、平台构建门禁与测试，
不要假定本协议中的列表已经穷尽。每个关键结论都要记录范围、源码锚点与证据级别；
区分源码、实际运行过的测试、CI 运行、互操作、
设备与测量。没有匹配的基准测试时，
不要声称量化性能结果。

如果被中断，保留一份简明的台账，记录已评审条目、目标 SHA、未解决的矛盾和
剩余检查。核对 HEAD 与 worktree 之后，从台账恢复；绝不要让基线越过
未解决的关键缺口继续前移。作为知识刷新的一部分，不要修改运行时代码、依赖、构建或
发布配置。不要递归地刷新本协议。

---

# 32. 更新 COMMIT-INDEX.md（Updating COMMIT-INDEX.md）

`COMMIT-INDEX.md` 是一个导航层。

只加入有助于解释当前产品的提交。

提交属于以下情况时，就应放入其中：

```text
the origin of a surviving feature
a key bug fix
a hardening step
the final replacement of a superseded approach
the test/interop gate that protects a major invariant
a release/build change with lasting consequence
```

不要索引：

```text
every docs commit
every typo
every intermediate retry
every merge with no unique semantic effect
```

---

# 33. 更新 BASELINE.md（Updating BASELINE.md）

所有已变更的子系统都核对完之后，再更新：

```text
Production Baseline
Release Baseline if relevant
Upstream Baseline if relevant
Knowledge reviewed date
Post-baseline production delta
```

不要把生产基线设成仅含文档的提交。

新的生产基线应当是：

> 刷新后的知识所完整描述的最新生产实现 SHA。

---

# 34. 更新 README.md / AGENTS.md（Updating README.md / AGENTS.md）

只有刷新流程或模块地图改变时，才修改这些文件。

不要仅因为基线 SHA 变了就更新它们，除非文件里重复了那个 SHA。

优先用动态引用：

```text
Read KNOWLEDGE/BASELINE.md
```

不要在多个文件中硬编码基线值。

重复的 SHA 越少，将来过期就越少。

---

# 35. 知识刷新报告（Knowledge refresh report）

每次显式刷新都应产出一份简明报告：

```text
KNOWLEDGE_REFRESH_<DATE_OR_RELEASE>.md
```

或者按仓库选定的刷新报告约定更新。

它应包含：

```text
Old Production Baseline
New Production Baseline
Release/tag context
Upstream baseline change
Commits coarse-scanned
Commits deep-read
Subsystems changed
Modules updated
Invariants added/removed/downgraded
Acceptance rows changed
Important provenance changes
Historical docs disposition
Unverified/blocked findings
Production code changed by refresh? NO
Git history rewritten? NO
```

不要给每个子系统各创建一份报告。

---

# 36. 使用 Harness / 多 Agent 系统的推荐刷新工作流（Recommended refresh workflow with Harness / multi-Agent systems）

对大增量，在当前生效的执行指令允许时，可以使用并行 agent；
否则按顺序执行同样的独立评审。

## 阶段 1——粗粒度地图（Phase 1 — coarse map）

主控 Agent：

```text
read baseline
compute delta
classify paths
cluster commits
identify affected subsystems
```

## 阶段 2——子系统 agent（Phase 2 — subsystem agents）

每个受影响的子系统配一个 agent。

每个 agent 获得：

```text
old module knowledge
changed commits
changed source
relevant tests
necessary upstream context
```

每个 agent 返回：

```text
CONFIRMED
CHANGED
REMOVED
NEW
SUPERSEDED
UNVERIFIED
```

## 阶段 3——来源 agent（Phase 3 — provenance agent）

独立审计：

```text
OWN
UPSTREAM-INHERITED
UPSTREAM-ABSORBED
EXTERNAL-ADAPTED
```

尤其在上游历史被重写之后。

## 阶段 4——验证 agent（Phase 4 — verification agent）

独立检查：

```text
tests
CI
interop
artifact
device evidence
```

## 阶段 5——主控收敛（Phase 5 — master convergence）

主控：

```text
deduplicates
resolves contradictions
re-reads disputed source
updates knowledge
runs cross-file consistency
moves baseline
```

不要直接拼接子 agent 的报告。

---

# 37. 小增量刷新工作流（Small-delta refresh workflow）

如果只有少数提交改动了一个子系统：

```text
1. Read BASELINE
2. Inspect baseline..HEAD
3. Read the affected module
4. Read changed source + relevant diffs
5. Run/review relevant tests
6. Update that module
7. Update ACCEPTANCE / COMMIT-INDEX only if needed
8. Check INVARIANTS
9. Move Production Baseline
10. Update reviewed date
```

不要为微不足道的变更启动完整的多 agent 审计。

---

# 38. 大增量刷新工作流（Large-delta refresh workflow）

出现下列情况时，使用完整且经独立核查的刷新：

```text
> several hundred relevant commits
multiple subsystem rewrites
release architecture changed
upstream history rewritten
platform ABI changed
major protocol feature added
knowledge baseline is months old
```

大规模刷新中：

```text
coarse scan all relevant commits
deep-read only semantic clusters
do not deep-read every commit
```

---

# 39. 何时不要移动基线（When NOT to move the baseline）

出现下列情况时，不要移动生产基线：

```text
important changed subsystem remains UNVERIFIED
knowledge still contradicts current source
commit provenance remains unresolved for a load-bearing change
a major module is knowingly missing
cross-file consistency fails
```

这种情况下：

```text
REFRESH = INCOMPLETE
```

保留旧基线。

---

# 40. 最终刷新验收清单（Final refresh acceptance checklist）

只有当新的 AI 能做到以下各项时，刷新才算完成：

```text
1. Read AGENTS.md
2. Read KNOWLEDGE/README.md
3. Identify the Production Baseline
4. Inspect baseline..HEAD
5. Map changed paths to modules
6. Avoid reading unrelated modules
7. Distinguish fork behavior from upstream
8. Trace important behavior to commits
9. See why the design exists
10. Re-run the relevant acceptance checks
11. Recognize superseded approaches
12. Avoid known reasonable-but-wrong changes
13. Produce a path:line -> symbol -> commit review table for every cited line
14. Produce a declared-vs-implemented table with each surface's claim status (§16.1)
15. Read the release fact block for the shipped version, and write it after each release
16. Produce a gate coverage row: covers / does-not-cover / evidence / re-check
```

如果仍有重要子系统需要全仓库考古：

> 刷新尚未完成。

---

# 41. 最终状态块（Final status block）

每份刷新报告都应以以下内容结尾：

```text
KNOWLEDGE_REFRESH = COMPLETE / INCOMPLETE

OLD_PRODUCTION_BASELINE = <sha>
NEW_PRODUCTION_BASELINE = <sha>

PRODUCTION_CODE_CHANGED_BY_REFRESH = NO
RUNTIME_BEHAVIOR_CHANGED_BY_REFRESH = NO
PROTOCOL_BEHAVIOR_CHANGED_BY_REFRESH = NO
ABI_CHANGED_BY_REFRESH = NO
GIT_HISTORY_REWRITTEN = NO

DELTA_CLASSIFIED = YES / NO
AFFECTED_SUBSYSTEMS_REAUDITED = YES / NO
COMMIT_PROVENANCE_UPDATED = YES / NO
INVARIANTS_REAUDITED = YES / NO
ACCEPTANCE_UPDATED = YES / NO
HISTORICAL_DOCS_RECONCILED = YES / NO
CROSS_FILE_CONSISTENCY = PASS / FAIL
FUTURE_AI_INCREMENTAL_READ = PASS / FAIL
```

---

# 42. 需要保留的原则（The principle to preserve）

知识系统在以下条件下才算成功：

```text
source stays authoritative
Git stays authoritative for change history
knowledge stays compact
knowledge is allowed to become stale
staleness is explicit
refreshes are periodic
future AI reads only the necessary delta
```

不要把 `KNOWLEDGE/` 变成代码库的持续同步影子副本。

本系统的目的是：

> **保留那些重建成本高昂的上下文，同时把实现事实留在源码中、把变更事实留在 Git 中。**

---

# 43. 五条由实际故障引出的强制区分（Five distinctions forced by real failures）

本节不是风格建议。每一条都对应 0.1.58 发布周期里**实际发生**的失效，因此写明"不这么做会怎样"——
下一次刷新需要知道这条约束为什么存在，而不是照抄它。§31 的「用符号搜索、不要假定历史行号」是本节
43.1 的前身；43.1 是它的执行细则，不是另一条独立规则。

## 43.1 引用必须区分「稳定符号」与「瞬时行号」

本节引用的文件行号**截至 `e312cf457`**（远端 `testing` 可见；实测被引文件自该提交未改）。11 行计数是**本文所在提交的工作树**上的结果，用 `git log -1 --format=%H -- KNOWLEDGE/REFRESH.md` 解析当前提交；不把某个本地提交当作永久锚点。

- **故障一（钉住的修订漂移）**：`ACCEPTANCE.md:339`、`modules/buffer-ownership.md:33/107/161` 共四处把
  `1729220c46c4` 写成"splice 路径上确切的 pinned sing 修订版"；而 `go.mod` 与 `source-lock.json` 当前是
  `4f6e9634fb36`。pin 移动了，叙述没有，门禁也不读叙述。
  （`git grep -n '1729220c46c4' -- KNOWLEDGE` 为 11 行；其中 2 行是本指南自身引用，其余 9 行是既有引用——
  4 处在当前验收/模块正文，5 处在历史报告。写"共四处"时必须限定为"当前正文四处"，否则读者会以为全库只有四处。）
- **故障二（文件名与行号来自不同文件）**：同一条「owned-datagram 成功时转移所有权、完全跳过释放」的结论，
  `modules/buffer-ownership.md` 的 B12 行引 `transport/http/client_h3.go:507`，`modules/masque-connectip.md`
  的 M1 行引同文件 `:511`。真实位置是 `transport/masque/session.go` 的 `(*session).writePackets`：
  `:496-501` 是 `SendDatagramOwned` 成功后 `continue`（因此跳过释放）。`client_h3.go:507` 是
  `Host: c.authority`、`:511` 是 `return nil, err`——两行都不是所有权语句。
  注意 `session.go:507` 的 `datagram.Release()` 属于**另一条分支**（非 owned 的 `SendDatagram` 成功路径），
  `session.go:511` 是注释；所以「行号来自正确的文件」只对 507 的一半成立，511 两处都不成立。
  该能力的稳定锚点是 `(*http3RequestDatagramStream).SendDatagramOwned`（`client_h3.go:690`）与
  `SendDatagramsOwned`（`:718`），不是 507/511。
- **规则**：
  - 重构后仍需成立的定位，写成「路径 + 符号名」（函数/类型/字段）；行号只允许出现在「截至某提交」的
    陈述里，并同时写明该提交。
  - 引用依赖修订时，写当前 `go.mod`/锁文件的实际值；刷新时把知识库里所有 pin 与锁文件对一遍。
  - 刷新时产出一张 `path:line → symbol → commit` 的复核表；或加 CI 检查：未带提交的 `\.go:[0-9]+`
    引用直接失败。复核不通过就改成符号形式，而不是留旧行号。
- **不这么做的后果**：读者按引用找不到东西，会判定整个知识库不可信，从而不再引用它——知识库的价值是
  被引用，不是被留存。

## 43.2 必须区分「文档声称」与「实际存在」

- **故障**：`docs/TESTFLIGHT-MAC.md` 描述了 TestFlight 流程，`modules/ci-release.md` 写「TF 在内核正式版
  验收后独立进行」，措辞读起来像已有能力；0.1.58 发布时才发现**缺的是自动化入口**。`apple-testflight.yml`
  是 `44af7edea`（2026-12-02 06:06，`e312cf457` 的祖先）才加入的；在此之前树里只有
  `scripts/publish-apple-beta.sh` / `release-apple.sh testflight` 的人工流程。
  在 `44af7edea` 之后写「树里没有任何 TestFlight workflow」就是**错误实例**；当前 0.1.58 的 TF 状态是
  `IMPLEMENTED-BLOCKED`（workflow 已实现，上传卡在钥匙串/签名环境），不是 `DECLARED-NOT-IMPLEMENTED`。
  44af 之前的状态**不是** `DECLARED-NOT-IMPLEMENTED`（脚本已存在，缺的是自动化入口）；这个例子说明为什么
  需要四态矩阵，而不是四态中的第一态。
- **规则**：§16.1 的 claim status（`DECLARED-NOT-IMPLEMENTED` / `IMPLEMENTED-NOT-RUN` /
  `IMPLEMENTED-BLOCKED` / `IMPLEMENTED-VERIFIED`）必须落在对应模块的 `Known limitations` 或 `Follow-up`
  小节里；小节不存在就新建。它是 claim status，不是 §16 的证据级别。
- **不这么做的后果**：这是最容易被继承的一类错误。下一轮读者引用上一轮的措辞，而措辞比代码活得久。

## 43.3 每次**发布后**的刷新必须留下可核对的发布事实块

- **故障**：0.1.58 发布时要重建 tag → 剥离 SHA、附件清单、客户端契约、TF 状态，全部靠现场查询；知识库里
  没有一处能直接对照。
- **规则**：每个**已发布版本**的刷新（无新版本时本表不填），在 `modules/ci-release.md` 的该版小节内记录：

  | 字段 | 要求 |
  |---|---|
  | 内核 tag → 剥离 SHA | 两段都要，`^{}` 的提交 |
  | 附件 | 名称清单与数量 |
  | `SHA256SUMS` | 是否存在 |
  | Satelite | tag / 客户端 SHA / versionCode / 双 ABI 名称 |
  | TestFlight | iOS 与 macOS **各自**的 §16.1 状态；阻塞时写阻塞点与环境 |
  | 运行 | 内核、Satelite、TF 各自的 run ID |

- **回读来源（必须可复跑）**：
  - tag/剥离 SHA：`git ls-remote origin 'refs/tags/v<ver>' 'refs/tags/v<ver>^{}'`
  - 附件：`gh release view v<ver> --json assets`；按发布指引 §3 回读 `SHA256SUMS` 与对应运行的校验结果，区分 Actions 校验和本地复算
  - 运行：`gh run list --commit <sha>` / `gh run view <id> --json jobs,headSha,conclusion`
  - 外部阻塞：run/步骤链接 + 错误原文 + 所需环境（钥匙串/签名证书/设备）
- **不这么做的后果**：下一轮刷新的起点是「上一版到底发布了什么」，不是「上一版大概做了什么」。

## 43.4 门禁必须写清它不检查什么，也写清它检查什么

- **故障**：`check-knowledge-facts.py` PASS 被当成「知识库一致」，而它既不检查行号、也不检查文档与工作流的
  对应关系（见 43.1 与 43.2 的实例）。
- **规则**：指南里每提到一个门禁，写一行 `covers / does-not-cover / evidence / re-check`。
  例：`check-knowledge-facts.py` —— covers：入口 SHA/版本、报告索引、55 项矩阵、verify-evidence 规则；
  does-not-cover：行号、文档↔workflow 对应；evidence：脚本 docstring；re-check：
  `python scripts/ci/check-knowledge-facts.py`。`门禁 PASS` 只等于其声明范围内通过。
- **不这么做的后果**：把门禁当成覆盖它没做的事，就是把「没测」读成「没问题」。本项目在 race 门（`-count=1`
  对并发只是抽样）与 iOS 归档日志（`tail` 吞掉诊断行）上各踩过一次同形的坑。

## 43.5 发布面完整性：内核、Satelite、TestFlight 分别记录

- **故障**：0.1.58 的内核绿了，但 Satelite 与 TF 各有自己的状态；把内核 success 当成整轮完成，是 43.2 的
  发布面版本。
- **规则**：按 §16.1 分别记录内核 / Satelite / TestFlight 三面；任一面不是 `IMPLEMENTED-VERIFIED` 时，
  整轮结论只能是「有条件」，并写明阻塞点、证据、所需环境与下一步（0.1.58 的 TF 钥匙串即实例）。
- **不这么做的后果**：发布结论会比证据走得远——这正是本指南存在的理由。
