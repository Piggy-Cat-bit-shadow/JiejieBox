
> **历史快照声明（2026-12-20 首审后）**：本文是 2026-12-19 第一轮发现，不再代表当前状态；文中“仍未修/未覆盖”保留为当时事实。后续修复、最终候选与签收范围见 `docs/fork/phase2-pairwise-matrix-20261219.md`、`docs/fork/phase2-acceptance-reconciliation-20261220.md` 和唯一实时台账。正式首审退回的 Taildrop 发送重入死锁及本轮整改见台账 233 轮以后；HIST/MAP/ORG 缺项另在该 reconciliation 中逐键登记。
# 第二阶段 · 资源回收与生命周期协同首轮发现与回归（2026-12-19）

基线：第一阶段最终 `d163ceec2966d4d4b0abdc4b426d75bb5f8f4b80`；当前已落主线见 `git log` / 台账 109–116 轮（首轮最终工程 head `8e169f4170…` 与后续 pin-runs/workflow 文档）。

本文件只记已在源码、探针或 CI 证实的事实；完整证据与命令见 `C:\Deepseek\.codex-collab\JiejieBox-全仓上游吸收与正式消费-2026-12-17\执行状态与验收台账.md` 与 `C:\Deepseek\.tools\absorb-20261218\`。

## 1. 用户报告与主要假设（尚未真机证实）

用户报告：同一配置、最新正式版，全部连接关闭并内存回收后静置约 24–25 MB → 约 30 MB。

第一轮测得：旧 `memorystudy -gate -runs 3` 在 d163 仍 **17 pass / 0 fail / 0 skip（234 records）**；但该门禁没有采集“真实 Box 保持运行、CloseAll 后静置”的阶段，不能回答用户场景。

最高优先级假设（overlay 反例已证、真机未证）：

- CloseAll 的显式回收入口只在 **iOS NetworkExtension** 且真实启用了 oomkiller 时被 timer 接受：`service/oomkiller/timer.go` `requestPostCloseReclaimForOperation` 对 `policyModeNetworkExtension` 以外的模式直接返回 false。Windows 主机真实 Box + memory_limit + OOM enabled 探针：`PostCloseReclaimRequests()` 到达 2，但 `accepted=false`、0 条 post-close action。
- 现有 production witness `daemon/started_service_reclaim_production_test.go` 只断言 `PostCloseReclaimRequests()==1`，这个计数在策略拒绝前就自增，不能证明实际接收/执行。
- `runPostCloseReclaimLocked` 在约 100ms 宽限后只做一次 L1/L2/L3（含一次 FreeOSMemory）；socket 关闭返回不代表所有异步拷贝 goroutine 已经退出。overlay 中在宽限时仍被延迟 goroutine 持有的 8 MiB graph 未被 GC 回收，之后低收益进入 30s cooldown，普通 idle 门不会再触发一次 GC，HeapAlloc 停在约 +8.95 MiB。需真实流量/设备 profile 验证这个时序是否就是 30MB 的差额。
- 另已确认的并发问题：`TestCloseAllConnectionsReachesTheRealBoxesReclaimPolicy` 的“生产见证”不能替代 accepted 证据；应修测试/诊断，让 accepted/executed 都可测。

## 2. 已证实并修复（带回归测试）

| 编号 | 缺陷 | 入口/修复 | 回归 |
|---|---|---|---|
| R1-opid | crisis/pressure 取代 pending post-close 时只重 arm flag，`submitPostCloseLocked` 已清空 operationID，后续 post-close action 记录空 | `service/oomkiller/timer.go` `enqueueReclaimLocked` 从 pending.operationID 恢复 | `TestPostCloseReclaimCrisisSupersessionKeepsOperationID` |
| R2-wakeup | deferred reclaim 在 sweep 进行中丢请求；snapshot 不含 sweep 期间 publish，之后不再自动重跑（budget=2→expanded=3） | `adapter/outbound/reclaim.go` 新增 rerun/rerunCause，sweep 完自动合并重跑一次 | `TestADeferredReclaimRequestDuringSweepIsNotLost` |
| R4-standalone | 第一阶段 merge 丢失 upstream `standaloneCalls` 引用计数（4bdaae33a9）；concurrent unary 完成提前关闭共享连接，流以 client connection is closing 结束 | `experimental/libbox/command_client.go` 恢复计数，getClientForCallWithLease 加一，release 最后持有者且 epoch 相符才关；GetAPIVersion/callVPN 改带 lease；删 getClientForCall wrapper | `TestStandaloneSharedConnectionSurvivesACompletedSiblingCall` |
| R3-reconcile | iOS `ReconcileLockState(true)`/`ReconcileScreenState(false)` 只调 Box.DevicePause，不 rememberDeviceLevel；reload 的 restoreDeviceLevel 错误 DeviceWake | `experimental/libbox/command_server.go` 暂停方向同步 rememberDeviceLevel(true)；拒绝的 unlock-on 方向不改 mirror | p2ios `TestADevicePauseEstablishedByAReconcileReadSurvivesAReload`（overlay iOS 常量 + tags p2ios 全包 PASS） |
| R3-status | interrupted start 返回 nil,nil 不重置 ServiceStatus；打断它的第二次 invalid/cancel apply 预检退出后状态永久 STARTING，WaitStartedInstance 到 deadline | `daemon/started_service.go` interrupted branch 在 serviceAccess 下 updateStatus(IDLE) | `TestAnInterruptedStartDoesNotLeaveServiceStarting` |
| R4-log | 合并丢失 upstream c050da8254 的 `Log.DefaultLevel` 消费半边，当前 daemon DEBUG 默认级别不到 handler | `handleLogStream` 处理 `logMessage.DefaultLevel`，保留旧 GetDefaultLogLevel watcher | `TestCommandClientConsumesDefaultLogLevelFromLogMessage` |
| R4-reset | 合并丢失 SubscribeConnections Unimplemented 时投递 Reset，旧 snapshot 永留 | `handleConnectionsStream` / `consumeConnectionsStream` 发 `ConnectionEvents{Reset:true}` | `TestUnimplementedConnectionsDeliversReset` |
| R3-close | PlatformEvents.Close 第二并发调用见 closed 立即返回，不等首个的 inFlight.Wait | `common/runtimecoord/platform_events.go` 增 closeDone 栅栏 | `TestAConcurrentCloseWaitsForTheFirstClosersInFlightDrain` |

## 3. 已证实、仍未修的高优先项

1. **R2 retired provider 旧代无界累积**：`adapter/outbound/manager.go` `ReplaceOwned` 每次 append retired；`CompletePublication` 只在 `users==0 && !externalReferenceLocked` 时释放。静态 outbound 直接 references provider tag 时 externalReferenceLocked 永真：4 轮 ReplaceOwned 留 3 个 old generations，`closed=0`。这是确定的长期内存增长风险（探针 `r2\provider-retired.log`）。需要明确持有者/缓存引用图后安全修复，不能盲删。
2. **R1 生产见证只查 request count**：应把 accepted/executed 分开，并为非 NE 平台明确表达策略拒绝；不要将 `PostCloseReclaimRequests()` 当 actual reclaim。
3. **R4 `OnProgress` 回调内 `session.Close()` 死锁**：终态 OnResult/OnError 已在 upstream 修复，但非终态 OnProgress 仍在 receive goroutine 内同步调用 handler，Close 等 closeDone 永不返回（overlay 复现）。需要明确 Close 可重入/非阻塞契约并补测试。
4. **R4 Disconnect 不 bump connectionGeneration**：owner-initiated disconnect 后旧 status stream 仍报 `Disconnected("... context canceled")`；与 reportDisconnected 的“只当前连接”注释冲突，但现有 stream-session 测试可能依赖 Disconnect 报错，需统一契约后修复。
5. **R2 引用图丢失**：fork 单值 `adapter.Referrer.References()` 与 upstream 两值 `References()` 不一致；多次合入丢 dynamic `domainResolvers` / cloudflare dnsReferences / CertificateProvider 引用，未引用 outbound 的 resolver 被 staticTransports 永久 keep，可能阻止 reset/回收。需安全迁移。
6. **on-demand endpoint 重发**：`route/reference.go applyKeepIdle` 明确注释未采纳 upstream b0d7832145 的“keep=false 且 OnDemandEndpoint 时仍 SetKeepIdleConnections(false)”hunk；可 fake endpoint 验证。
7. **R1 timing 假设**（见 §1）：需真机/真实流量日志或 profile；不可在真机前宣称修复用户 30MB。
8. **PlatformEvents.Close / libbox.Close** 同族重复调用语义；本轮修了 PlatformEvents.Close 等待，libbox.Close 的并发语义仍可核。
9. **R2 小项**：hysteria2 inbound static transport 重复块（dedup 后无害）；route/conn.go tls_fragment error path 漏 `deleteURLTestHistory`。

## 4. 可重跑入口

- `go test ./service/oomkiller ./adapter/outbound ./daemon ./experimental/libbox ./common/runtimecoord`
- p2ios：`go test -overlay C:\Deepseek\.tools\absorb-20261218\p2ios-current-overlay.json -tags p2ios ./experimental/libbox`
- `go build ./...`；`python scripts/ci/maintenance-loop-census.py --check`
- 旧 memorystudy gate：`C:\Deepseek\.tools\absorb-20261218\memorystudy-p2.exe -gate -runs 3 -budget cmd\internal\memorystudy\testdata\budget.json`（Windows 构建，tag 需按 `DEFAULT_BUILD_TAGS_OTHERS,with_purego`）
- 探针：`C:\Deepseek\.tools\absorb-20261218\r1-probe-*.log`、`r2\lostwakeup.log`/`provider-retired.log`、`probes\r3_findings.txt`、`r4_probe_test.go`。
