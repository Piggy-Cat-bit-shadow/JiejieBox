# JiejieBox 第二阶段 §5 两两组合覆盖表（开工/执行记录）

来源：`C:\Deepseek\.codex-collab\JiejieBox-02-资源回收与生命周期协同-深度Debug指引.md` §5。
基线 worktree：`C:\Deepseek\.worktrees\absorb-20261217`（分支 `phase2/reclaim-lifecycle-20261218`）。
本表只认实际运行过的命令和断言；**单机制回归不等于该组合已经完成覆盖**。未运行的明确写 `NOT_EXECUTED`，不能写成 PASS。

## 覆盖原则

- 以 §5 的 11 个 mandatory pair 为行；每行至少一个正负对照/反例，必要时补双机制三机制实验。
- 因子：触发（CloseAll/idle/pressure/trim）、生命周期（start/reload/stop/restart/sleep/wake/network change）、所有权（单/多 holder、旧+新代、排队/创建中）、数据面（TCP/UDP/shared carrier/TUN）、调用边界（Go/daemon/FFI/真实产品）、失败性（取消/超时/回调延迟/错误）。
- 当前先做与第一阶段已改代码直接相关的 Batch 1（4 行），剩余行保留待执行。

## Batch 1（2026-12-19 已运行第一轮相关回归）

命令日志：`C:\Deepseek\.tools\absorb-20261218\pairwise-batch1.log`（全部 exit=0）。

| 组合 ID | 本批实际运行的断言 | 当前结果 |
|---|---|---|
| `RES-01/R1-pressure`（部分） | `service/oomkiller`: `TestPostCloseReclaimCrisisSupersessionKeepsOperationID`, `TestReportOnlyCrisisCollectsOnceAfterTheOwedPoolLayer`, `TestReportOnlyCrisisWithoutAnOwedPassCollectsOnce`, `TestStopDuringContinuationHandoffDropsTheLateWriteBack` | **相关单点回归 PASS**；尚未完成 CloseAll × idle/cooldown × pressure 的全因子矩阵，也未覆盖 resourceguard shed 与 crisis executor 的真实重叠，标记 PARTIAL。 |
| `RES-01/R1-R2`（部分） | `adapter/outbound`: `TestADeferredReclaimRequestDuringSweepIsNotLost`, `TestAttackProviderReplaceDuringFirstBuildDiscardsTheLateResult`, `TestAttackEvictRefusedWhileAnOldProviderObjectDrains`, `TestAttackSweepReachesTheConfiguredTargetUnderPressure` | **相关单点回归 PASS**；尚未把 explicit reclaim 与 acquire/build/rebuild 窗口全部组合，标记 PARTIAL。 |
| `LIFE-01/R3-failure` | start/reload × cancellation/cleanup failure/Stop；初始化半完成、回调重入、取消后的失败、Scope逆序、错误归属、幂等、终态和恢复 | **PASS（主机范围，Codex bd249b80 签收 7fe54237）**：真实组件 cleanup four-cases — old-gen cleanup fault→new success/Restarted nil error+structured warning；failed start errors.Join(start,cleanup)/Failed；interrupt nil error+report cleanup；last-good Recovered 保留前候选错误与恢复代；统一 closeInstanceForTeardown seam、ServiceCleanupFailure(Stage/InstanceID/Revision/Error)+日志；apply report 在 lifecycleAccess 锁内 finalize 后一次发布（TestCleanupReportPublicationIsImmutable -race3）。最后 `TestConcurrentStopInterruptsFailingComponentStartAndKeepsCleanupVisible`（Initialize注册真实cleanup、Start gate返回start error，同时CloseService interrupt）验证 Interrupted/nil error、cleanup恰1、状态IDLE、后续clean Started；-race10 PASS、daemon -short PASS 64.964s。复用既有Scope逆序/初始化回滚/回调重入/取消/恢复失败测试。 |
| `LIFE-01/R3-R4` | libbox stream × service state/reload/Disconnect；OnResult内close、parent loss、旧订阅停止通知与新订阅并存，无deadlock、一次终态、正确代际、跨语言资源解除 | **主机 Go 路径 PASS（Codex cc7d5d07；合入418bfee9-gated断言后可收口）**：真实daemon/gRPC/CommandClient：旧订阅包含真实旧流的批次被卡在消费者（parkedBatch identity+New事件oldID），真实reload产生新instance，Connections.activeInstanceID实际采用新实例后才放行旧批；放行后旧ID不出现、新实例仍当前、newManager新流被新订阅收到；另有回调阻塞时CloseConnections收敛及same-Box真实SOCKS/TCP字节往返；四测-race3 PASS（2.963s）。真实Swift/Kotlin FFI/UI资源与自然footprint仍BLOCKED_DEVICE。 |

## 尚未执行（必须保留为缺口）

| 组合 ID | 计划攻击的交互/断言 | 状态 |
|---|---|---|
| `LIFE-01/R1-R3` | CloseAll × reload/stop/start：卡住 close traversal，替换 instance；request/opID 留捕获旧代，旧代资源完全退出，新代真实流量正常 | **PASS，仅限 changed-profile reload 的主机子场景**：`TestReviewG08CloseAllReloadKeepsExistingNewGenerationFlowsAndCorrelatesReports`（`daemon/g08_closeall_reload_interleave_test.go`，采纳 Codex 补测的强断言）同一次执行：A 有真实 TCP+UDP 流；捕获 A 后阻塞 connectionManager.CloseAll；reload 关闭 A 并发布 B；B 在旧操作释放前建立同一 TCP flow/UDP association，释放后继续传输；A 的 oomkiller requests=1、B=0；A active connections=0、catalog Closed/records=0/refs=0；powerreport requested/traversal 同 operationID、connectionsAfter=0、reclaimAccepted=false。既有 3 条 stop/start/归属控制另作覆盖说明。未跑 p2ios accepted/executed。 |
| `RES-01/R1-pressure` | 完整 CloseAll × idle/cooldown × memory pressure；resourceguard shed / crisis executor 抢占，执行权/欠账/层真实命中/有界重复 | **PASS（主机组合范围，Codex 4bc74e0c 签收 db89bb63）**：PostClose×pressure 合并且显式层保持（TestPostClosePassPressureNotificationKeepsExplicitIntentBounded）、ordinary trim×CloseAll（TestExplicitCloseAllArrivingDuringIdleTrimIsNotMergedAway）、guard shed↔crisis/CloseAll 双向 claim 竞逐、pressure cache+GC 保留、停止取消等待、真实 startTimer 绑定；原 crisis/撤销/report-only/晚归 owner 等回归计入。Android 构建/设备非本行主机范围。 |
| `RES-01/R1-R2` | idle/pool/explicit reclaim × deferred expansion/rebuild 的 acquire 前后/build 窗口 | **PASS（主机组合范围；Codex 82e0d97f 签收 build waiter 8867be71，并确认真实入口补齐后可收口）**：显式 sweep×Evict×waiting demand×rebuild×follow-up×zero-cap重收（TestExplicitSweepDuringEvictionKeepsWaitingDemandAndRebuilds，-count20）；build waiter×eviction-owned Retiring（TestBuildWaiterSurvivesEvictionImmediatelyAfterPublication，-race10）；真实 Box `Network().TrimMemory`/`CloseIdleConnections`→deferred sweep→保留 lease 的 Trojan 扩展/淘汰空闲/归还租约后回收/需求重建（TestRealBoxTrimAndIdleWalkRespectExpansionLease，-race count3）；既有 build/sweep/lease 回归复用。未覆盖非相关设备侧。 |
| `FLOW-02/R2-provider` | selector/provider publish × dial/ListenPacket/probe/并发 eviction；旧对象排队/拨号/持有流时发布新对象，lease 归属、最后退出清理、不套错代 | **PASS（主机组合范围，Codex dc26783b 复核后收口）**：签名 aba5 packet-listener 代际计数/关闭隔离（明确 stub.WriteTo 恒成功不证明真实网络传输）；永久纳入 `TestReplacementDuringSweepKeepsOldLeasedHandoffAndNewPublisher`（sweep×ReplaceOwned×旧租约×重建，-race5）；既有 provider replace/build discard、leased build、evict refusal、probe handoff、真实 Provider+selector 并发 dial/ListenPacket/failed publish/旧探测隔离等回归复用。真实网络替换后传输由具体协议所有权另证；设备侧不属主机范围。 |
| `NET-02/R2-tun` | TUN TCP FIN/RST/UDP idle × pressure/reload/network handover；actual packet/flow、NAT map 水位、pool/selector/mapping 归还、旧代退出、后续报文 | **PASS（主机范围，Codex 9b434b46 签收 f9f32121）**：真实 MemoryTun/go stack/Box Router 的UDP trim/reset组合（TestTUNUDPActiveIdleTrimMemoryAndResetNetwork：active/idle两映射、UDPTimeout180ms下idle到期重建、TrimMemory保active、ResetNetwork同tuple新映射，delegations2→3→3→4）与确定性屏障旧代迟到回复隔离（TestTUNUDPOldGenerationLateReplyCannotReachNewGeneration，晚回old1不污染新代same-tuple、new2/new3真实echo；已采纳Codex gated加强版，-race）。既有真实TUN FIN/RST/closeall、独立复跑UDP timeout/reset/新流保护、pinned sing-tun f2de NAT9项作为复用。 |
| `LIFE-01/R3-device-network` | device sleep/resume/unlock/snapshot × network pause/wake/interface switch；重复乱序、后台短醒、显式 idle、旧回调无副作用 | **PARTIAL**：`-overlay p2ios-current-overlay.json -tags p2ios ./experimental/libbox` 全包 PASS（20.5s，`pairwise-r3-device.log`；device lock/screen/reconcile/reload 轴），仍未覆盖 network pause/wake/interface switch 组合 |
| `RES-02/R1-R4` | 真 FFI client × CloseAll/post-close reclaim，snapshot/callback期间关闭，UI/Go/native refs、自然footprint与再入 | **主机 Go 路径 PASS（Codex cc7d5d07 签收 418bfee9）**：真实 daemon/Box/gRPC/CommandClient+真实SOCKS/TCP入口：CloseConnections RPC完成且回调阻塞时收敛、同Box新连接真实字节往返；旧订阅挂起→reload→新Reset快照应用→旧批不回滚（加强断言后 -race3）。**真机 FFI/UI/native refs/自然footprint仍BLOCKED_DEVICE待验，不属主机签收。** |
| `FLOW-03/R2-budget` | receive budget/growth permit × ReadWaiter/close/cancel/half-close；迟到 stream/packet、共享 underlay 不被慢会话阻塞、首尾包/buffer所有权 | **PASS（主机组合范围，Codex a5066798 复核后收口）**：真实 route copy 的 Critical 拒绝→同copy Normal恢复增长→逐字节/EOF/permit InUse=1→half-close归还/Granted==Released（TestGrowthRefusedUnderPressureRecoveryInsideTheSameCopy，-count10，-race3；route -short PASS 96.620s）。真实 Mieru 配额满/关闭释放/归还、共享 underlay 慢会话不阻塞快会话、真实 TCP/UDP relay 半关闭响应完整；Mieru SDK 固定版本 `TestReceiveQuotaContextCancelWhileFull`/`TestLateDeliveryAfterCloseDoesNotRevive`/`TestPacketSessionDeliversLateTailThroughRealUnderlay` 等（codex-flow03-4c996-mieru-{live,sdk}.log）通过。sing SDK ReadWaiter EOF/error/permit 及 transport/http CONNECT-UDP、transport/masque close/cancel/buffer ownership 包级 -race 回归通过（packet-ownership-race.log）。设备/真实平台层不在本主机行范围。 |
| `RES-01/R2-shared` | shared carrier × 最后 holder 释放/pressure；交错短流、长流、重连、池回收或协议 endpoint idle/wake，实际消费者 | **PASS（主机范围，Codex e0d9bd0d 签收 745fa0c9）**：真实 Mieru high-mux 共享单TCP underlay：short退出后 `Outbound.CloseIdleConnections` 保留 long echo/live=1，long退出后释放到 live=0，下一次需求新underlay+echo（TestSharedUnderlayReclaimKeepsLongFlowAndReleasesLastHolder，count5/race2）；真实 XHTTP H3 pool maxConnections=1：long+short 共用，short后trim不驱逐(Opened/Generation不变/Active1/Released0)、下一短流复用同carrier；全部流关闭后trim Released+1/Pooled0，下一需求Opened+1真实echo（TestH3TrimKeepsLongFlowOnTheSharedPoolAndReleasesLastHolder，with_quic&&with_xhttp,count5/race2）。结合 Codex 独立复跑 QUIC/H2/H3/Naive(Cronet)/WireGuard/MASQUE 压力/重连/代际/隔离证据（codex-r2-shared-quic-http.log、naive-native.log）。 |

## 说明

- 本表是**执行记录**，不是完成证明；Batch 1 的命中也只是相关单点，不得把 PARTIAL 写成 PASS。
- 下一批：把上述 NOT_EXECUTED 逐行补为实际可复跑入口；需要真实 FFI/设备/外部服务且环境不具备的写 `BLOCKED_DEVICE`/`BLOCKED_ENV`，不能以主机 overlay 代替。
- 关联台账第 129–130 轮及后续；相关 source fix 已落 `testing=7ac17c4922…`（CI 状态见台账）。


## 追加执行记录

- `LIFE-01/R1-R3`（**历史 PARTIAL，2026-12-19 之前**）：3 个 daemon close-all × reload/stop 测试当时只验证 request/opID 留捕获旧代与不重定向，日志 `pairwise-r1-r3.log`；后续同执行 reload 子场景见上表 PASS（限定范围）。

- Batch2（2026-12-19）：日志 `C:\Deepseek\.tools\absorb-20261218\pairwise-batch2.log`；`route` (11.779s)、`protocol/tun` (0.510s)、`protocol/wireguard` (0.090s) 退出 0；`transport/v2rayquic` 默认 tags 无测试（需 with_quic，记为未执行）。属于相关单点 PARTIAL。

- 追加：官方 `release/DEFAULT_BUILD_TAGS_WINDOWS` 下 `transport/v2rayquic` 6 条 shared offer 测试 PASS（0.102s，`pairwise-batch2-quic.log`）。

- 追加：p2ios device-axis 全包在 2026-12-19 当前树 PASS（20.512s，`pairwise-r3-device.log`），标记 R3-device-network PARTIAL（缺 interface switch/真实设备）。

- 追加：`NET-02/R2-tun` 记 PARTIAL（route TUN 单点）；`RES-02/R1-R4` 记 PARTIAL / BLOCKED_DEVICE（仅主机 p2ios witness，不是真 FFI）。

- 2026-12-19 R1-R3 补测证据（Codex overlay）：`codex-g08-closeall-reload-132567.go.txt/.log`；强断言已并入永久 `daemon/g08_closeall_reload_interleave_test.go`，并采用 atomic.Bool 一次性认领 gate、失败路径 release（overlay 建议已落实）。

- 2026-12-19 新组合证据（本地 test-only，based on signed `838848a1`）：`RES-01/R1-pressure` — `service/oomkiller/postclose_pressure_matrix_test.go::TestPostClosePassPressureNotificationKeepsExplicitIntentBounded`：普通 idle 在 cooldown 内被抑制；显式 CloseAll 请求在 L1 执行中连续收到两次 `notifyPressure`（Darwin critical callback）→ 显式 pass 保持全部 cache/pools/runtime 层，重复压力合并为恰好一次 pressure action（cache+gc），resets=0、结束后 flags/executor 清；`go test -short ./service/oomkiller` PASS。该行有真实组合回归，但未覆盖全部 idle/pressure/crisis 因子，仍标 PARTIAL。

- 2026-12-19 RES-01/R1-pressure 复核新增证据（local f1ffe77c，基于已签 838848a1）：
  - 修复 `resourceguard.ReclaimClaim` 生产接线（Service.startTimer + explicit request attach into adaptiveTimer；runReclaim 取共享 claim；automatic idle/pressure claim-busy skip; explicit postClose/crisis wait for claim until lifecycle stop）。Codex 的 actual crisis reset probe 通过：reset 中 claim Running=true、guard shed=0。
  - `service/oomkiller/reclaim_claim_wiring_test.go`：`TestCrisisExecutorOwnsSharedGuardClaimDuringReset`、`TestGuardShedClaimFirstDefersExplicitCloseAllUntilClaimReturn`、`TestGuardShedClaimFirstDoesNotDropCrisis`（双向竞逐、请求保留、一次动作、claim归还；-race PASS）。
  - `service/oomkiller/postclose_pressure_matrix_test.go::TestExplicitCloseAllArrivingDuringIdleTrimIsNotMergedAway`：ordinary idle trim 执行中收到显式 CloseAll，idle action 后 explicit postclose 独立全层并保 operationID（PASS）。
  - 加上之前 `TestPostClosePassPressureNotificationKeepsExplicitIntentBounded`，本行新增实际组合证据增加；仍标 PARTIAL 待 Codex 复核整行。

- 2026-12-19 RES-01/R1-pressure 复核返修：`ReclaimClaim.TryClaimWait(stop)` 以 holder 归还通知等待（不再 1ms 轮询/累计 Skipped）；oomkiller 仅 idle 自动推断在 guard claim 占用时 fail-fast，pressure（缓存清理+GC未被 guard 的池 shed 覆盖）/actual CloseAll/crisis 都等待并在释放后执行。新增 `TestGuardShedClaimFirstDoesNotConsumePressureCollection`、`TestStopWhileGuardHoldsClaimDiscardsWaitingCloseAll`、`TestStartTimerAttachesSharedGuardClaim`；原双向 claim 测试+停止测试+race PASS。

- 2026-12-19 RES-01/R1-R2 新组合证据（本地 test-only，based on signed host 838848 + RES-01/R1-pressure claim fixes）：`adapter/outbound/reclaim_rebuild_matrix_test.go::TestExplicitSweepDuringEvictionKeepsWaitingDemandAndRebuilds`。显式 sweep 正在 Evict LRU cleanup（gate）时：该节点 demand 进入 retirement wait 不报 os.ErrClosed；第二个 explicit request 合并 follow-up；释放后 demand 经由普通 lazy rebuild 成功（Builds=2）、保持 conn 使 follow-up 选择另一 idle generation；关连接后 per-unit zero cap 显式回收重建代，旧代/新代 cleanup 各恰一次、count归位0、无第三次 build。单跑20次通过、-race count3通过、adapter/outbound -short全包PASS。仍标 PARTIAL，待复核其余因子。

- 2026-12-19 RES-01/R1-R2 复核返修（e47d0a44）：Codex 红测 `TestBuildWaiterSurvivesEvictionImmediatelyAfterPublication` 指出 `acquireRuntime` 的 Building 等待分支将 eviction-owned Retiring 当 os.ErrClosed。已修复为在锁内识别 `state==Retiring && !closing && settled!=nil` 则 continue 回首循环走既有可重建 Retiring 等待；Close-owned 仍 ErrClosed。采纳 strengthened matrix 测试（waiterProbe 确认等待、最终同时等 NeverBuilt+cleanup），新增 permanent build-waiter 回归；`-count=20` matrix PASS、build-waiter `-race -count=10` PASS、adapter/outbound -short PASS。另：真实 TrimMemory/CloseIdleConnections × acquire/build 入口覆盖仍待补。

- 2026-12-19 FLOW-02/R2-provider 新组合证据（本地 test-only based on signed f34d94de）：`adapter/outbound/provider_packet_matrix_test.go::TestProviderReplacementKeepsPacketListenerAccountingAndCloseIsolationAcrossGenerations`。旧 provider 对象有打开的 NetPacketConn listener（Conns=1）时发布新 provider generation 并 CompletePublication：旧对象从 Ready→Closed 且 cleanup恰1/ direct close0，旧 listener包装仍委托其旧 stub且 bottom closed=0（注意 attackPacketConn.WriteTo 恒成功，仅说明计数/关闭隔离，不证明真实协议替换后仍可传输）；新对象冷启动，下一次 ListenPacket 只构建新代（每 runtime packetCalls各1），旧 Listener.Close只影响旧 tracking/新代仍 Conns=1并可写，新 Listener.Close后 Conns=0且新代Ready、旧代Closed。`-count=20` PASS、`-race count=3` PASS、outbound -short PASS。仍 PARTIAL待复核（provide probe/并发 eviction等是否还缺）。

- 2026-12-19 FLOW-02/R2-provider 复核返修（dc26783b）：签收 aba5 packet listener 代际计数/关闭隔离证据，但明确 stub.WriteTo 恒成功，不能证明真实 provider 替换后存量传输。已将测试改名/注释改成只声明计数、cleanup、Close隔离。采纳独立组合探针 `provider_replacement_sweep_matrix_test.go::TestReplacementDuringSweepKeepsOldLeasedHandoffAndNewPublisher`：sweep cleanup held + old Leased handoff→ReplaceOwned/CompletePublication同tag→old 继续等待重建到Ready(B=2)，Release后Closed且runtimes各cleanup1；新descriptor冷启动、后续expand构建新代(B=1)且不清理。待复核并入整行收口。

- 2026-12-19 FLOW-03/R2-budget 新组合证据（本地 test-only based on signed 0dd36fe2）：`route/conn_growth_recovery_matrix_test.go::TestGrowthRefusedUnderPressureRecoveryInsideTheSameCopy`。真实 TCP route copy+生产 growth seam：Critical 下 4MiB paced upload 在首个 growth boundary Refused≥1，inbound.grownReads保持false；中途 Normal 后同一次 copy 在下一里程碑重新申请并 grownReads=true，写端写完后 CloseWrite 真实半关使 copy 返回，permit InUse→0，Granted≥1/Refused≥1/DoubleReleases=0。`-count=10` PASS、`-race count=3` PASS、`go test -short ./route` PASS 96.620s。合计既有 quiet/halfclose/reset/geometry/cancel/milestones route回归+growth unit+pressure rescale可复用；仍 PARTIAL待复核，迟到stream/packet、ReadWaiter取消边界、共享underlay不阻塞/首尾buffer仍待对账。

- 2026-12-19 LIFE-01/R3-failure 定向会诊 1451aa6d 裁决：reload/start-failure 丢弃真实组件 cleanup error 是确定缺陷。本轮本地修复：新增 `ServiceChangeReport.CleanupFailures []ServiceCleanupFailure`（Stage/InstanceID/Revision/Error，JSON可选字段）+ 服务警告日志；统一 closeInstance seam 用于 CloseService/旧代 reload/candidate interrupted/failed cleanup；旧代热替换成功返回nil但带 previous_generation failure（新代 healthy），failed start 返回 `errors.Join(startErr, cleanupErr)` 且报告含 candidate_start_failed；interrupted 维持nil错误+报告 candidate_start_interrupted；last-good recovery report保留failed candidate start+cleanup fault并准确报 recovered revision/instance。测试 `daemon/r3_cleanup_failure_matrix_test.go` 四主测（真实 ServiceRegistry/Box/Scope component、reload、failed start、interrupt、recovery），含后续成功start不携带旧warning；Codex actual-component overlay三测 PASS；新四测 -race3 PASS; daemon -short PASS 69.493s。行仍 PARTIAL待复核其它 R3-failure 因子。

- 2026-12-19 R3-failure cleanup 复核 bbb893→21f66ea6：功能契约通过（原三反例+四永久回归），但 `applyServiceChange` 先 recordServiceChange 后 defer stamp RequestID/InstanceID 在生命周期锁外，报告并发读 DATA RACE。已修复：移除全部分支中11处提前record；single deferred finalizer 在 lifecycleAccess 仍持有时填 RequestID/InstanceID（currentInstanceID）+ recordServiceChange(Time) 后返回，再由既有 defer unlock；新增永久并发读探针 `TestCleanupReportPublicationIsImmutable`（-race3 PASS）、原Codex探针-race PASS、四主测-race3 PASS、daemon -short PASS 65.133s。待复核 R3-failure 其余因子。

- 2026-12-19 LIFE-01/R3-failure 最后重点：真实 daemon 启动失败×并发 Stop。新 `r3_start_stop_interaction_test.go::TestConcurrentStopInterruptsFailingComponentStartAndKeepsCleanupVisible`：真实 ServiceRegistry/Box/Scope 组件在 Initialize 注册 cleanup，在 Start stage gate 阻塞后将返回 start error；并发 CloseService 调用 interruptStart 先把 startInterrupted=true并cancel，再排队 lifecycleAccess。释放 gate→apply 按中断赢：Interrupted/nil error/空 ActiveRevision+InstanceID、cleanup exactly once、report candidate_start_interrupted含真实cleanup err、Stop返回nil、终态IDLE且flag消费、随后clean成功Started无旧warning。`-race -count=10` PASS 3.103s；daemon -short PASS 64.964s。结合既有 Scope逆序/初始化回滚/回调重入/取消/恢复失败及 cleanup 四测，待复核整行主机范围收口。

- 2026-12-19 RES-01/R2-shared 按会诊 af311eeb 补两个真实消费者组合：
  - `protocol/mieru/shared_underlay_reclaim_matrix_test.go::TestSharedUnderlayReclaimKeepsLongFlowAndReleasesLastHolder`：真实Mieru high-mux共享1条TCP underlay（short与long共享，retry直到确认），short退出后CloseIdleConnections长流echo成功且live TCP仍1；long关后active0，CloseIdleConnections释放underlay→liveConnections0；下一需求新underlay+echo成功。count5 PASS0.688s，-race2 PASS1.397s。
  - `transport/v2rayxhttp/h3_pool_trim_shared_matrix_test.go::TestH3TrimKeepsLongFlowOnTheSharedPoolAndReleasesLastHolder`（with_quic&&with_xhttp，真实HTTP/3 fixture，maxConnections=1）：long+short交错共享，short关后CloseIdleConnections → long echo成功、Opened1/Generation不变/Active1/Released0；nextShort复用同carrier，short关；long close后Idle1，CloseIdleConnections Released+1/Pooled0，下一需求Opened+1并echo。count5 PASS0.469s，-race2 PASS1.471s。
  - 加 Codex 已独立复跑可复用的 QUIC/H2/H3/Naive Cronet/WireGuard/MASQUE 压力/重连/代际证据（codex-r2-shared-quic-http.log、naive-native.log），待复核本行主机范围收口。

- 2026-12-19 NET-02/R2-tun 按会诊 406703f1 补两个真实 host 组合（e2e/tun_udp_trim_reset_matrix_test.go）：
  - `TestTUNUDPActiveIdleTrimMemoryAndResetNetwork`：真实 MemoryTun/go stack/Box Router/direct override→UDP echo；两源端口实际delegations=2；每40ms发active持续700ms（UDPTimeout180ms）→delegations仍2，idle片到期后再发idle使delegations3；真实 Network().TrimMemory后active同tuple echo成功且delegations不变3；stack.ResetNetwork()后active同tuple重建为delegations4并echo成功。count5与-race2 PASS（两测合并7.752s/4.361s）。
  - `TestTUNUDPOldGenerationLateReplyCannotReachNewGeneration`：真实延迟UDP peer故意扣旧回复450ms；旧stack/Box关闭不阻塞，在新MemoryTun同源端口/同目的五元组注入new2→仅new2真实echo；旧回复old1发出后新代frames无old1污染；后续new3继续成功。两测count5/race2通过。拟与既有TUN FIN/RST/closeall + Codex独立复跑6项（UDP自然timeout/映射重建、网络reset存量保护等）+sing-tun f2de NAT9项复用。待复核本行主机范围收口。

- 2026-12-19 剩余范围会诊734bf994后首个局部进展：新增 `experimental/libbox/r3_connection_close_reload_matrix_test.go::TestCommandClientCloseConnectionsDrainsLiveTrafficAndSameBoxAcceptsAgain`（with_clash_api, 真真实startSilentTailDaemon+真gRPC+NewCommandClient）：manager.RoutedConnection持有live tracked conn→client.CloseConnections() RPC完成→manager.ConnectionsLen0；同Box仍可跟踪新连接且新ID、instance仍运行。普通与-race PASS。注意此测只证注册表直路径，尚缺Codex要求的两项组合：持快照/挂起回调期间关闭、卡旧订阅回调reload新Reset快照后放行；不能当作R3-R4/R1-R4完成。

- 2026-12-19 R3-R4/R1-R4 新局部组合：`experimental/libbox/r3_connection_close_reload_matrix_test.go::TestCommandClientCloseConnectionsWhileSubscriberCallbackBlockedConverges`（with_clash_api，真startSilentTailDaemon+gRPC+CommandClient+Connections）：挂起首个WriteConnectionEvents回调；持有live tracked conn时调用CloseConnections RPC，RPC不被回调阻塞并返回nil；manager.ConnectionsLen0且Box仍running；再释放旧callback（先应用关闭前Active批再closed update）→Connections表最终Active0、Closed恰1且ID=oldID；同Box继续track新流新ID。与上条real CloseConnections live-registry测试两测-race3 PASS。仍待Codex要求另一子场景：卡旧订阅回调→真实reload+新Reset快照→放行旧批/终态不污染新订阅；及真实FFI/UI/device自然footprint。

- 2026-12-19 R3-R4/R1-R4 真实公开路径补全：`experimental/libbox/r3_connection_close_reload_matrix_test.go::TestBlockedOldSubscriptionAfterRealReloadCannotRollbackNewSnapshot`（with_clash_api真实StartedService/Box/gRPC/CommandClient/Connections）：旧订阅active批次卡在WriteConnectionEvents消费者内→真实StartOrReloadService产生新instance/新traffic manager→connect取得新Reset快照（InstanceId变，calls>=3）→放行旧回调，oldID不出现/新实例仍当前/同Box新manager跟踪新流成功。三测合计-race count3 PASS。仍缺LIFE-01/R3-device-network组合和真机/FFI/自然footprint；不宣称剩余整行完成。
