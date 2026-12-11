# B 批次 5 · route / DNS 面 4 行施工报告（NEW-RT-01、DS10、NEW-L-01、M09）

- 实现者：`impl-b-route`（子代理；独立 worktree）
- 日期：2026-12-05（Asia/Shanghai）
- 基线（任务指定）：`1836b168073427418bcba4f83bf538cba9784064`（`integ/2026-12-05` / `origin/testing`）
- worktree / 分支：`C:\Deepseek\.worktrees\b5-route` / `fix/b5-route`，HEAD `778470a18c…`（4 个提交，见 §0）
- 工具链：Go `1.27.4 windows/amd64`、`CGO_ENABLED=0`、`GOMODCACHE=D:\Go\mod-cache`
- `$tags = (Get-Content release/DEFAULT_BUILD_TAGS_OTHERS -Raw).Trim()`（19 项，含 `with_quic`）
- 主 checkout：只读，未 checkout/未提交/未改动；施工前后 `git status` 均为 `M clients/android`、`M clients/desktop`（他人未提交 gitlink），HEAD 仍 `e63ffd175`。未 push、未改他人 worktree。
- 产物：`audit\B-batch5-dispositions.tsv`、本文件、`audit\log\b5-*.log`（每行 `-v` 回归 + `-evidence.log` 含缺口/变异/聚焦证据）

## 0. 结论与提交（4/4 CLOSED_BY_THIS_WORK，0 行“未做”）

| # | 行 | work_pkg | 结论 | 提交 | 关键断言 |
| ---: | --- | --- | --- | --- | --- |
| 1 | g11-dsrt/NEW-RT-01 | WP-RT-FAILOVER-COVERAGE | **CLOSED_BY_THIS_WORK** | `1ba59a695` | 拆除多候选豁免后，多候选流仍由 failover 组拥有拨号：primary 一次拿到**完整候选表+策略**，可重试失败后**恰好一次** alternate 拿到同一候选表；无并行面的成员仍按序逐个候选（经 `dialer.DialSerialNetwork`）。整条流的提交选择数 = 2（primary+alternate），与候选数无关。 |
| 2 | g11-dsrt/DS10 | WP-RT-FAILURE-FACTS | **CLOSED_BY_THIS_WORK** | `d054c7350` | 带 `adapter.TargetFailureFacts` 的目标侧拒绝/超时（含非 context 的 net timeout）**不清选择、不请求健康重检**（`recheckRequested==0`）、保留测量；direct/block 成员的失败即使无 facts 也不清（`adapter.DialsDestination` 结构判定）；**两个负向对照**：分类为 Path 的失败与未分类错误仍清选择+重检。 |
| 3 | g4-llx/NEW-L-01 | WP-LIFE-ASYNC | **CLOSED_BY_THIS_WORK** | `4a04d2727` | 相位预算耗尽后仍阻塞的 listener 在 teardown 被 join：Close 不在其运行期间返回，释放后 Close 返回且 listener goroutine 已退出；join 有界（缺失时报错，不永久阻塞）。 |
| 4 | g3-dm/M09 | WP-GUARD-PRESSURE-READONLY | **CLOSED_BY_THIS_WORK** | `778470a18` | `Level()`/`Stats()` 只读：读 100 次不推进状态机、不改计划、**不跑 shed hooks**；构建准入（含 50 次压力读取）不再触发 `CloseIdle/CloseAll`；只有显式 `Advance()`（或准入路径）推进并恰好 shed 一次。 |

改动规模：4 个提交、32 个文件、**+1051 / −312**（含 4 个新测试文件；逐提交 `git show --stat`）。

## 1. g11-dsrt/NEW-RT-01 — 拆除多候选豁免（与 RT03 同一补丁）

### 1.1 入口与旧行为

| 项 | 值 |
| --- | --- |
| 施工点 | `route/failover.go:78-97 routeDialDecision`（豁免在基线的 `:80-82`）；`route/failover.go:184-193 failoverDialer.DialParallelNetwork`（候选经 `adapter.FailoverDialOptions` 走 context）；`protocol/group/loadbalance_failover.go:1183-1198 dialMember` |
| 组侧转发 | `protocol/group/loadbalance.go:830-849 DialParallelNetwork`（选一次成员→转发整表；成员无并行面时自己走 `D.SialSerialNetwork`） |
| 旧行为 | `len(metadata.DestinationAddresses) > 1` → `owner = nil`：该流按“无 failover 能力”处理，resolution 提交一次选择，leaf 逐个候选拨号，**完全没有 alternate** |
| 旧测试 | 基线 `route/loadbalance_failover_route_test.go:171 TestRouteFailoverDoesNotReSelectPerAddress`（断言 `owner==nil`、cursor==1、leaf 直拨） |

**立论为何被推翻**：豁免写于组还不能并行转发之前。现在组“选一次成员 + 转发候选”（`LoadBalance.DialParallelNetwork`），且 route shim 把候选表放进 context 后由 `dialMember` 应用到 primary 与唯一 alternate——每个候选地址**不再消耗一次选择**。保留豁免只会让双栈流静默失去配置要求的重试。

### 1.2 改动

1. `route/failover.go`：删除 `len(DestinationAddresses)>1 → owner=nil`；`routeDialDecision` 文档改写为记录“为什么旧立论不再成立”。
2. `protocol/group/loadbalance_failover.go dialMember`：`FailoverDialOptions` 非零且成员**没有**并行面时，改用 `dialer.DialSerialNetwork(...)`（即连接管理器原先对该流做的事）而非 `leaf.DialContext`。**没有这一行，拆除豁免会丢掉 proxy 成员的候选表**——这是“无行为回归”的必要条件，也是第二个红证。
3. 新用例 `route/failover_multicandidate_test.go`：
   - `TestFailoverMultiCandidateFlowKeepsOneAlternate`：两个候选地址；primary 的 `DialParallelNetwork` 收到完整表+策略并返回 `ENETUNREACH`；alternate 收到同一表并成功；cursor==2；成员窄面调用为 0。
   - `TestFailoverMultiCandidateSerialMemberTriesEveryCandidate`：proxy 型成员（无并行面）primary 按序拨两个候选全失败，alternate 按序拨到第一个成功；cursor==2。
4. 基线旧测试被**替换**为指向新契约的说明（不是悄悄删除）：其 premise 正是被推翻的那条，保留会让同一个事实出现两个相反断言。

### 1.3 红证（`-overlay`，原始输出在 `-evidence.log`）

| 变异 | 结果 |
| --- | --- |
| 恢复 `len>1 → owner=nil` 豁免 | 两个新用例 **FAIL**（`owner == nil`） |
| `dialMember` 回退为 `leaf.DialContext`（丢候选表） | 串行成员用例 **FAIL**（primary 只被问第一个候选） |

### 1.4 回归

| 命令 | exit | 命中 |
| --- | ---: | --- |
| `go test -tags "$tags" -count=1 -run 'TestFailover|TestMultiCandidate' -v ./route/` | 0 | **2 PASS / 0 FAIL / 0 SKIP** |
| `go test -tags "$tags" -count=1 ./route/... ./protocol/group/` | 0 | route+rule **1018 PASS / 0 FAIL / 4 SKIP**（route 458.730s、route/rule 5.080s，树 `4a04d2727`，含本行与 NEW-L-01）；protocol/group **331 PASS / 0 FAIL / 0 SKIP** |
| `go vet -tags "$tags" ./route/ ./protocol/group/` / `gofmt -l` | 0 / 0 | 无输出 / 无文件 |

SKIP 清单（4，均为既有 opt-in/设备项，与本行无关）：`TestDeviceCapabilityProbe`、`TestDeviceTransitionProbe`、`TestBuildPressureSample`、`TestRuleSetScaleCensusLarge`。

### 1.5 边界

- 只断言“候选表到达成员 + 一次 alternate + 选择数不随候选数增长”，不重复 `common/dialer` 的双栈调度/竞速语义（已有独立用例）。
- DS05（尝试预算叠加）未在本行处理；候选数不增加选择数这一点已由 cursor==2 钉住。

## 2. g11-dsrt/DS10 — 目标侧失败不再移动 URLTest 选择

### 2.1 入口与缺口

| 项 | 值 |
| --- | --- |
| 入口 | `protocol/group/urltest.go:728 dialFailureMovesSelection`（4 个调用点：`:753` DialContext、`:773` ListenPacket、`:798` DialParallelNetwork、`:826` ListenSerialNetworkPacket）→ `:2563 clearSelectionFor` → `:2594-2603` `interruptGroup.InvalidateSetup` + `:2612 requestHealthRecheck` |
| 旧行为 | 只排除诊断拨号、`ctx.Err()`、`context.Canceled/DeadlineExceeded`。**不读 `adapter.FailureFacts`**：目标侧拒绝/超时照样清选择并触发一轮全成员探针 |
| 对照 | `loadbalance_failover.go:321 PenalizeMemberGlobally` 的窄判定（结构判定 `adapter.DialsDestination` + facts 的 Caller/Local/Target 否决） |

### 2.2 改动

`dialFailureMovesSelection(ctx, outbound, err)`：
1. 保留原有 诊断/取消 否决；
2. 新增结构判定：`adapter.DialsDestination(outbound)`（direct/block 成员的拨号就是目的地拨号）→ false；
3. 新增 facts 判定：`adapter.FailureFactsOf(err)` 的 Origin 为 `Caller`/`Local`/`Target` → false；
4. 其余（Path/Proxy/未分类）→ true，行为不变。

### 2.3 用例（`protocol/group/urltest_failure_facts_test.go`）

| 用例 | 断言 |
| --- | --- |
| `TestATargetSideDialFailureDoesNotClearTheSelectionOrRequestARecheck` | Target 事实（拒绝）：选择仍是该成员、`recheckRequested==0`、测量仍在、错误仍上报且 facts 透传 |
| `TestATargetSideTimeoutDoesNotClearTheSelection` | Target 事实 + **非 context 的 net timeout**（用 `context.DeadlineExceeded` 会让断言依赖旧规则而变空） |
| `TestADirectMembersTargetFailureDoesNotClearTheSelection` | direct 成员 + 裸 `ECONNREFUSED`（无 facts）→ 不清、不重检 |
| `TestAPathSideDialFailureStillClearsTheSelectionAndRequestsARecheck`（负向对照） | Path 事实 → 清空 + 重检 |
| `TestAnUnclassifiedDialFailureStillClearsTheSelection`（负向对照） | 无 facts → 保持历史行为（清空 + 重检） |

红证：把旧判定（不读 facts）overlay 回去，前三个用例 **FAIL**（选择被清）。

### 2.4 回归

`go test -tags "$tags" -count=1 -v ./protocol/group/...` → exit 0，**331 PASS / 0 FAIL / 0 SKIP**（`b5-g11-dsrt-DS10.log`）。

### 2.5 边界

- 未改 `requestHealthRecheck` 自身语义；只改“什么算该成员的证据”。
- 未引入 timeout 的全局否决：未分类的拨号超时仍会触发重检（URLTest 的工作就是重测），这是与 LoadBalance（保守惩罚）不同的问题。

## 3. g4-llx/NEW-L-01 — teardown join 掉队的 listener

### 3.1 入口与缺口

| 项 | 值 |
| --- | --- |
| 入口 | `route/network.go:1786 notifyNetworkChangeListeners`（相位：`WithoutCancel`+`networkChangeListenerBudget`）、`:1748 performTransitionLockedWithReason`、`:628` PostStart 的 `resetRunAccess` cleanup |
| 旧行为 | 相位在预算处 `select` 返回并记日志，**但 listener goroutine 继续跑**；`sync.WaitGroup` 是函数局部量，teardown 无从 join → 7s 的 listener 可以活过 6s 预算并活过 `Box.Close()`，在已拆掉的 transport/pause manager 上继续跑 |
| 相关既有 cleanup | PostStart 已有“取 `resetRunAccess`”的 cleanup（join 过渡体），但它 join 不到预算之后仍存活的 listener |

### 3.2 改动（`route/network.go`）

1. `NetworkManager` 新增 `listenerPhaseDone chan struct{}` / `listenerPhaseInFlight bool`（`listenerPhaseAccess` 保护）。相位在启动任何 listener **之前**发布 done，由既有的 join goroutine 在最后一个 listener 返回时关闭并清 in-flight（相位不会重叠：都在 `resetRunAccess` 内）。
2. 新增 `awaitNetworkChangeListeners()`：循环读 in-flight/done，等待 `done`；预算 `networkChangeListenerBudget` 内有界，超时记 Error 并返回（不让永不返回的 listener 永久拖住 teardown）。
3. PostStart **最先**注册该 cleanup（`Scope.Close` 逆序 → 最后执行），即在前述 `resetRunAccess` cleanup 之后：先 join 过渡体，再 join 落队的 listener goroutine。
4. `networkChangeListenerBudget` 由 `const` 改为 `var`（注释写明：只为测试可缩短；生产从不写）。

### 3.3 用例（`route/network_listener_teardown_test.go`）

`TestCloseWaitsForANetworkChangeListenerThatOutlivedThePhaseBudget`（预算缩到 500ms）：
1. 阻塞 listener 进入后，用 `resetRunAccess.TryLock()` join 到“过渡体已返回而 listener 仍阻塞”，并断言 `NetworkTransitionStable()` 为真；
2. 启动 `Scope.Close()`；150ms 内**不得返回**；
3. 释放 listener → Close 返回，且 listener 的 `exited` 已关闭（Close 没有先返回）。

红证：删掉 `scope.Add(r.awaitNetworkChangeListeners)` → 用例 **FAIL**（“Close returned while a network-change listener that outlived the phase budget was still running”）。

### 3.4 回归

`go test -tags "$tags" -count=1 ./route/...` → **1018 PASS / 0 FAIL / 4 SKIP**（route 458.730s；`b5-route-full-final.log`）。注意：该包内含既有的 **6 分钟**内核超时观测用例 `TestBackpressure_KernelGiveUpWindow`，用 `-timeout 150s` 会把它误判为 hang（本轮先遇到并已核实为既有设计）。

### 3.5 边界

- 只 join **预算耗尽后仍存活**的 listener；正常相位的行为不变（仍是并发 + 预算）。
- 若 listener 无视 context 永不返回：teardown 预算到期后记录并继续（与相位自身的规则一致），不承诺“goroutine 计数=0”。验收的两种表述中取“仍然等待其退出（有界）”。

## 4. g3-dm/M09 — 只读 Level 与显式 Advance

### 4.1 入口与缺口

| 项 | 值 |
| --- | --- |
| 入口 | `common/resourceguard/guard.go:284 Level()`（旧：`observe`+`apply`，可 shed）、`:397 apply` 的 `runShed`、`:452 Stats()`（旧同样 observe+apply） |
| 消费方 | `box_buildgate.go:59-70 buildPressure`、`adapter/outbound/reclaim.go:398-407 defaultDeferredReclaimPressure`（都是压力**读**路径） |
| 缺陷 | 两个消费方在普通工作路径上调用 `guard.Level()`；旧实现会推进状态机并在进入 Critical 时执行 shed hooks（生产里是 `protocol/anytls/outbound.go:129`、`protocol/trusttunnel/outbound.go:157` 注册的 `CloseIdleConnections`）。即：**一次构建准入**（读压力）就可能对 outbound 连接池执行 CloseIdle/CloseAll；回收策略读压力还可能触发它正在决策的回收。 |

### 4.2 改动

| 文件 | 改动 |
| --- | --- |
| `common/resourceguard/guard.go` | `Level()` 变成纯读（`Level(g.applied.Load())`，无 observe/apply/shed）；新增 `Advance() Level`（observe+apply+必要时 shed）；`AcquireFor` 显式 `g.Advance()`；`Stats()` 同样只读（`applied` + gate plan 同锁读，天然自洽），文档改写 |
| `box_buildgate.go` / `adapter/outbound/reclaim.go` | 保持调用 `Level()`（现在即只读 API），补注释说明“读不推进、不 shed” |
| `common/buildgate/buildgate.go` | `Gate.Level()` 改调 `g.inner.Advance()`（推进**预约自己的**内层 guard，无 shed hooks，保证预约形状跟随压力函数；进程 guard 只被读）；`Budget()` 先 `g.Level()` 再读 stats，保持诊断新鲜 |
| 既有测试 | 13 处把 `Level()` 当“驱动器”的调用改为 `Advance()`（resourceguard 10 个文件、`service/oomkiller`、`daemon` 3 个、`protocol/anytls`、根 `box`）；`guard_reentrant_shed_test.go`、`guard_stats_snapshot_test.go`、`background_test.go` 按新契约改写（旧断言写的是“读有副作用”，正是本行要改掉的行为），其余断言逐字保留 |

### 4.3 新用例

| 用例 | 位置 | 断言 |
| --- | --- | --- |
| `TestReadingTheLevelDoesNotAdvanceThePolicyOrRunShedHooks` | `common/resourceguard/guard_readonly_level_test.go` | 压力已 Critical 时读 100 次：Level/Stats 报 Normal、`Transitions==0`、计划仍是 normal、shed==0；`Advance()` 后为 Critical、shed==1、计划 critical；再读 100 次 shed 仍 1 |
| `TestABuildAdmissionReadsPressureWithoutReclaiming` | `box_buildgate_pressure_test.go` | 真实 build gate + 真实注册 guard + 真实 shed hook：压力上升后 1 次构建准入 + 50 次压力读 → shed==0、guard 仍 Normal、准入仍按 normal 计划；`guard.Advance()` → shed==1、`buildPressure==Critical`、`gate.Level()==Critical`、`Budget().Limit==1`；之后再读不 shed |

红证（overlay 让 `Level()` 重新 `Advance()`）：resourceguard 用例 **FAIL**（读报出源电平）；根 box 用例 **FAIL**（`a build admission ran the process guard's reclaim hooks: CloseIdle/CloseAll could be invoked on outbound pools by a configuration build`）。

### 4.4 回归

| 命令 | exit | 命中 |
| --- | ---: | --- |
| `go test -tags "$tags" -count=1 -v ./common/resourceguard/... ./adapter/outbound/...`（acceptance） | 0 | **251 PASS / 0 FAIL / 2 SKIP**（resourceguard 1.199s、adapter/outbound 0.769s、catalog 0.203s、debugcombat 0.093s） |
| `go test -tags "$tags" -count=1 .`（根 box 包） | 0 | ok 30.795s |
| `./common/buildgate/ ./service/oomkiller/ ./protocol/anytls/ ./protocol/naive/` | 0 | 全 ok |
| `./daemon/`（`-v`） | 0 | **247 PASS / 0 FAIL / 4 SKIP**（95.574s） |
| `go vet`（上述包） / `gofmt -l`（本批改动文件） | 0 / 0 | 无输出 / 无文件 |

SKIP 清单（2+4，均为既有 opt-in：采样/设备/产品 fixture；与本行无关）：`TestRelayGrowthShapedAB`、`TestCatalogMeasureSample`、`TestBoxCycleSettles`、`TestCatalogBoxHeapSample`、`TestWriteProductFixtureDocuments`、`TestMemoryReloadPeakSample`。

### 4.5 边界与取舍（请复验者注意）

1. `Stats()` 也改为只读（超出字面“拆出 Level”一步）。理由：它与 Level 同一类读路径，OOM 报告/构建预算都会调用；保留 observe+apply 会让“报告”仍可能触发回收，且新的一致性论证（`applied` 与 gate plan 同锁）已不再需要 observe。
2. 只读化后，状态机在生产里由 **准入路径（`Acquire`）** 与显式 `Advance()` 推进；`service/oomkiller` 的轮询本身不调用 guard，因此“无人拨号时进入 Critical 也不 shed”是新的、可感知的语义：shed 从“任意读者触发”收紧为“准入/所有者触发”。这是本行要的方向，但属于行为变化，已在此显式声明。
3. 13 处既有测试调用点由 `Level()` 改为 `Advance()`：均为“驱动状态机”的意图，断言未改。两个重写用例的旧契约（“读有副作用”）与新契约相反，已在新文首记录原因。
4. `common/buildgate.Gate.Level()/Budget()` 推进的是**内层预约 guard**（无 shed hooks），不是进程 guard；这是保持预约形状跟随压力函数所必需，也是与 M09 缺陷的边界。

## 5. 复跑清单

```powershell
$env:PATH = "C:\Deepseek\.tools\go1.27.4\go\bin;" + $env:PATH
$env:GOMODCACHE='D:\Go\mod-cache'; $env:CGO_ENABLED='0'
cd C:\Deepseek\.worktrees\b5-route
$tags = (Get-Content release/DEFAULT_BUILD_TAGS_OTHERS -Raw).Trim()

# NEW-RT-01
go test -tags "$tags" -count=1 -run 'TestFailover|TestMultiCandidate' -v ./route/
go test -tags "$tags" -count=1 ./route/... ./protocol/group/

# DS10
go test -tags "$tags" -count=1 -v ./protocol/group/...

# NEW-L-01（route 包含 6 分钟内核超时观测用例，勿用 -timeout 150s）
go test -tags "$tags" -count=1 ./route/...

# M09
go test -tags "$tags" -count=1 -v ./common/resourceguard/... ./adapter/outbound/...
go test -tags "$tags" -count=1 . ./common/buildgate/ ./service/oomkiller/ ./protocol/anytls/ ./protocol/naive/ ./daemon/
```

变异 overlay 与变异源在工作 tree 之外：`C:\Deepseek\.evidence-b5-route\{newrt01-exemption,newrt01-serial,ds10-old-verdict,newl01-nocleanup,m09-level-advances}\`（含 `overlay.json` 与变异副本）；提交后的树内没有任何 `*mutant*` 或证据临时文件。

## 6. 日志索引

| 行 | 日志 |
| --- | --- |
| NEW-RT-01 | `log/b5-g11-dsrt-NEW-RT-01.log`（聚焦验收）、`log/b5-g11-dsrt-NEW-RT-01-evidence.log`（缺口/两处红证/聚焦）、`log/b5-route-full-final.log`（`./route/...` 全量，树 `4a04d2727`） |
| DS10 | `log/b5-g11-dsrt-DS10.log`（`./protocol/group/...` 全量）、`log/b5-g11-dsrt-DS10-evidence.log` |
| NEW-L-01 | `log/b5-g4-llx-NEW-L-01.log`（聚焦）、`log/b5-g4-llx-NEW-L-01-evidence.log`、`log/b5-route-full-final.log` |
| M09 | `log/b5-g3-dm-M09.log`（acceptance）、`log/b5-g3-dm-M09-evidence.log`、`log/b5-g3-dm-M09-daemon.log`（daemon 全量） |

## 7. 诚实边界

1. 4 行都是本机包级/单测级验证；无真机、无外网对端、无 CI 云端运行。“PASS”仅指上述命令在本机 Go 1.27.4 windows/amd64 上的真实退出码与命中数。
2. NEW-RT-01 未做“真实双栈拨号胜负”的互通验证（属 `common/dialer`）；断言止于组是否把候选表交给成员、以及选择数是否被候选数放大。
3. NEW-L-01 不承诺“永不返回的 listener 也能被 join 到 goroutine 计数=0”；有界等待 + 超时记录是所选语义。
4. M09 的只读化把“shed 的触发点”从任意读者改为准入/所有者（见 §4.5.2），是行为变化；如产品需要“无拨号时也按轮询 shed”，应由政策所有者在自己的 poll 里显式 `Advance()`（本轮未接线，避免扩大改动面）。
5. 未 push、未合并、未改主 checkout；账本改判（status/needs_work）留给 owner 在独立复验后统一处理。
