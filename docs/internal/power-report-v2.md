# 电量报告 v2：报告格式与采样契约

本文说明 `service/powerreport` 的 v2 报告**读什么、怎么读、什么不能读**。实现细节以源码为准，本文只记录跨版本需要保持的契约与已知边界。

## 1. 为什么有 v2

v1 的报告只有三个内存数字：进程 footprint、`/memory/classes/total`、`/gc/heap/live`。它们各自的问题：

- `classes/total` 是 Go **映射**总量（含已 released 未 unmap 的页），可以大于 footprint，所以 `footprint − total` 不是 native 内存，甚至可能为负；
- `heap/live` 是**上次 GC 标记**的活堆，之后的新分配不在里面，它既不是当前堆也不是上限；
- footprint 是整进程，与任何 Go 数字相减都会混入 native、页表和分配器行为。

v2 不试图给出一个"精确 native 值"。它把 **Go 自己的分类账**与**平台进程账**并排记录，并把"怎么读的"一起记下来，让分析者自己判断哪部分能归因、哪部分不能。

## 2. 文件布局

一次录制归档为 `power_reports/<UTC 时间>/`：

| 文件 | 内容 |
|---|---|
| `metadata.json` | 调用方元数据 + `schemaVersion: 2` + `samplingPlan` + `samplingStats` + 加性 `memoryDiagnostics` 身份块 |
| `timeline.jsonl` | 每次采样的窗口增量与内存快照，一行一条 |
| `events.jsonl` | 平台事件、close-all、reclaim、burst 边界 |
| `report.complete` | **完成标记**：只有最终 flush 与 metadata 都成功才写入 |
| `go.log`、`*.pb` | 可选日志与 profile（受保留策略与采样计划约束） |
| `report.complete.tmp` | 写入过程中的临时标记；**不是**完成证明 |

归档失败时草稿保留在 `power_draft/`；下次启动按完成标记归档或隔离为 `power_draft.incomplete-*` / `power_draft.unarchived-*`，最多保留 6 份。

Windows Desktop → boxdd 列表同时列出 `power_reports/` 和上述隔离草稿，读取、导出、标记已读、单删与全删均可达。隔离草稿或缺少 `report.complete` 的普通目录在预览和导出里额外带由真实完成标记派生的 `report.status.json`（`complete`、`hasCompletionMarker`、`inQuarantine`、`state`），不写回草稿，也不以目录名冒充完成证明；完整正常归档不增加该文件。超过 1 MiB 的文本预览只读首尾并夹一行 `_powerReportPreview` JSON 标记（`truncated`、`totalBytes`、`headBytes`、`tailStartByte`、`tailBytes`、`omittedBytes`），保持完整行且总长有界；正式导出始终读原始完整文件。

## 3. timeline 的字段

沿用 v1 字段，新增：

- `memoryV2`：一次快照内的 `sampleId`、`readStartMS`、`skewMs`、`skewExceeded`；
  - `sampleSeq`：本报告内全部真实内存读取（周期、Start、检查点、边沿观测）的全局递增序号，跨毫秒唯一；`sampleId` 同时带毫秒和该序号。旧报告没有该字段，不能补造；
  - `go`：15 项 Go 分类（objects/free/released/unused/stacks/osStacks/mcache×2/mspan×2/metadataOther/other/profilingBuckets/total/live），另加 6 个累计流量/GC 计数 `heapAllocBytes`、`heapFreeBytes`、`heapAllocObjects`、`heapFreeObjects`、`gcAutomaticCycles`、`gcForcedCycles`。**全部用指针表达**：缺失不写，测到 0 写 0；新增计数须在同一 process epoch 内差分，不是当前存活字节；
  - `goStatus`：`ok` / `partial` / `unavailable`，`goUnsupported` 列出本构建缺失的 metric；
  - `process`：`measurement` 明确平台语义、`totalBytes` 是平台进程总读数；Darwin 保留 `footprint`（`task_vm_info.phys_footprint`）；Windows 使用 `workingSetBytes`（同 `totalBytes`）、`privateCommitBytes`、可选 `handleCount`/`threadCount` 与 `processId`，不伪造 `footprint`。`processStatus` 独立，`processUnavailable` 写子读数缺失原因；Windows working set/private commit 不得称为 Apple footprint；`threadCount` 只在本次快照实际做了一次线程计数枚举时写入，枚举最多每 30 秒刷新一次（`diagWindowsThreadCountRefreshInterval`）。未刷新的快照**不写**该字段，`processStatus=partial`，并在 `processUnavailable["threadCount"]` 写明缓存年龄与刷新间隔，绝不把旧计数冒充当前读数；Go goroutine 数仍由 `go` 分类的 goroutines 单独表达；
- `trackedActiveConnections`、`trackedConnectionsClosed`、`connectionGeneration`：traffic-control tracker 的活跃数与**窗口内**关闭数。`generation` 是实例身份；**跨代不相减**，reload 后首个样本只重建基线；
- `memoryBytes` / `goMemoryBytes` / `goHeapLiveBytes`：v1 兼容字段，**与 `memoryV2` 来自同一快照**。
- `memoryDiagnostics` v1：`version`、`reportId`、`processEpoch`、`sampleSeq`、`mode`（regular/burst/close）、窗口起止单调毫秒/跨度、计划间隔、超额缺口 `gapMS`（只记正缺口，0 省略）和 `firstPeriodic`。首条周期行不是启动基线；旧档无此块。

## 3.1 内存诊断事件（同为 schema v2 的加性扩展）

`metadata.json.memoryDiagnostics` 给出 `version: 1`、每次录制唯一的 `reportId`、进程级的 `processEpoch` 与能力列表。它另带加性 `heapProfileStatus`：`source=runtime.MemProfile`、`samplingWindow=since-process-start`、`observedAt`、进程实际 `runtime.MemProfileRate` 的 `samplingRateBytes`（平均每样本字节数，0=启动时禁用）、`samplingEnabled`、`available`、`sampleRecords`（仅在已查询时出现；0是真实无记录，不省略成未知）、`validSamples`、`failureReason`（禁用/查询失败/观察时无采样记录）及 `externalProfileWriterConfigured`。该状态只在 recorder 开始/结束时读运行时并查询记录数，不改变采样率、不启用堆采样；`ProfileCallback` 是外部不透明写出器，“已配置”不等于 `heap.pb` 文件存在或有效，旧档无该状态即未知。D21-R2 另加 `continuationOf`（本段是被 Manager 在上一段达 draft 预算后继续的新 reportId，值为上一段 reportId）与 `continuationGapMs`（上一段 Close 完成到新 Recorder 创建的实测毫秒，仅 continuation 存在）；继续段的 `report-start.startClassification` 为 `mid-session-existing-instance`。`continuationOf` 是直接前驱指针，不保证前驱归档仍存在：运行中保留清理可能删了旧段，因此 reader（多包一起输入时）在每个结果加 `continuationChain`（`isContinuation/continuationOf/predecessorAvailable/truncated`）；前驱不在输入集合时 `truncated=true` 并在 `cannotAnswer` 明说 chain truncated，不把缺失前驱误称完整链（单包输入也无法证明前驱存在）。事件里的 `memoryDiagnostics` 信封含相同版本/身份，另有 `kind`、`checkpoint`、`source`、`generation`、`actionId`、`operationId`、观测序号（若调用者提供）、实际观测与记录时间/单调值/延迟 `freshnessMs`、`completeness`（complete/partial/unavailable）、`missing` 和可选 `payload`。**`observationSeq` 的域随生产者**：recorder 自产的 `first-known-idle` 外层 `observationSeq` 是触发它的周期行 `sampleSeq`（与它自己的 `memory.sampleSeq` 新快照号不同；指向触发行的 tracked=0 证据）；`oom.*` 生产者诊断的外层 `observationSeq` 是 oomkiller 的 poll 序号，不能与 recorder `sampleSeq` 比较。离线 reader 在 `observationEvents`/`producerDiagnostics` 输出该值及 `observationSeqNamespace`；有 `continuationOf` 的包在 `answers` 中明确这是 continuation segment，并说明段间空窗应以上一段 `report.complete` 时间戳与本段 report-start observedAt 比较。

- `memory-checkpoint`：`Recorder.Start` 在首次读快照后写一条 `checkpoint=report-start`，`memory` 是那份实际快照（`sampleSeq=1`），不是拿后续周期补造。`report-start.startClassification` 明确记录生产调用者启动时观察到的生命周期：`cold-service-start`（尚无live实例）、`mid-session-existing-instance`（实例已运行后中途启用）；直接调用方未提供时为 `unspecified`，recorder 不凭缺失实例猜冷启动。守护层在真实生命周期点写 `after-box-created`（Box 构造返回后首读，不是把读数倒填到构造瞬间）、`instance-start-begin`、`instance-started`、`service-ready`、`instance-closing`、`instance-closed`。名字和中英文义以 `source` 的实际调用点为准；`service-ready` 是 daemon 发布 started 状态时，不等于平台扩展所有网络握手。
- `memory-observation`：在真实边沿重新读内存，独立事件记录，不推进周期计时、不充当 scheduled sample。旧 `reclaim` 后原位 `after-reclaim`（带 actionID 和可得的当前 Box generation）；daemon 诊断队列 consumer 处理带固定 generation/actionID 的 `oom.reclaim` 时另写 `after-reclaim-action`，这是实际 worker 重读，二者各有真实观测时间/序号，不能拿任一替代 executor 的 credited 读数。close-all traversal 后有 `after-close-all-traversal`，`CloseAllConnections` 另写带捕获 `generation/operationId` 的 `close-all-settled`。首个周期样本发现 tracker 可用且 active=0 时，每代一次 `first-known-idle`，名字只声明首个已知空载而非证明全部内存已归零；旧档没有该点就是未知。**该点可以早于 `instance-started`/`service-ready`**：启动样例（4377d5e3 的 daemon 样例）实测 `first-known-idle` eventId=5/observedMonoMS=141 早于 `instance-started` eventId=6/286 与 `service-ready` eventId=7/320。读者必须按 eventId/observedMonoMS 把它和 readiness 比较，不能把它当作“启动最低点”或回收后的低位；只有周期行/边沿读数与 `service-ready` 的先后比较才是真实时序。
- `memory-diagnostic`：生产者提供的结构化事实（后续调度门、持有者与平台桥扩展示例）。payload 上限 16 KiB；超限只留下 `truncated/originalBytes` 并标 partial/missing=`payloadTruncated`，不无限增长。记录时间在观测之后时保留两者差值，不冒充新鲜读数。

以上为**加性**块；旧 v2 读者仍按原字段读取，缺新块一律 unknown。写诊断最多持有一个短 recorder 锁，不做 I/O、不等待平台桥、不触发 GC/回收或改变冷却/latch。关键事件设置 urgent，仅唤醒现有 worker 提前 flush；普通事件仍由现有 cadence/容量/Close 落盘。

`memory-diagnostic.kind` 为 `oom.offer` / `oom.gc-gate` / `oom.gc-run` / `oom.reclaim` / `oom.rebound`，`payload` 是 `service/oomkiller` 的冻结类型：真实准入尝试与未求值条件、GC 入口已读值/额度、每次回收的 `reclaim.steps[]`（每步 executed/reason/outcome/前后读数）、动作/回执/retest及 action-to-next-poll 回涨。外层 `generation` 由 `daemon.oomMemoryDiagnosticSink.generation` 写入固定捕获的 Box UUID；`actionId` 对 director 沿用原 planner ID，对其余真实动作在入口分配唯一 `reclaim-<kind>-i<timerID>-<seq>`，同一动作的 GC gate/run、reclaim steps、legacy reclaim 和 after-reclaim 类观测按它关联。payload 的数值 `generation`/`instanceId` 仍是 oomkiller 预算生命周期标识，不冒充 UUID。默认 nil 时不建 observer/不产生事件；sink 只在策略锁外调用。`EnqueueMemoryDiagnostic` 用读闸/有界512队列非阻塞入队，Close 取写闸后拒收。**全部** events 入口（direct diagnostic、checkpoint/observation、legacy reclaim、burst、平台事件）均经 `appendEventLocked` 硬上限8192，拒绝时增加 `recordsDropped`。满8192时，关键事件（`memory-checkpoint`/`memory-observation`/`memory-diagnostic`、`reclaim`、`close-all-requested`/`close-all-traversal`）会驱逐最旧的普通事件（平台噪声、burst 边界等）后入队并请求既有 worker 提前 flush；被驱逐的普通记录同样计入 `recordsDropped`，其 eventId 留下可见空洞。普通事件在满时不能驱逐任何记录，只被拒绝并计入 `recordsDropped`；若8192项全是关键事件，新关键事件也被拒绝并计数，数组长度永不越过8192。队列 drain 在 `diagnosticEventDrainLimit=eventCapacity-1` 停止并保留一个空位给配套 after-reclaim-action。drain、worker 的 `diagnosticBatchFlushDueLocked` 与 Close 续清循环共用这一阈值：只要仍有已接收队列项且 events 到8191就先 flush，再续 drain；最终 flush 失败才计 `diagnosticsOverflowDropped`。Close 在写 `report.complete` 前另验队列为空且 `samplingStats.pending==0`，否则不写完成标记并返回错误。`samplingStats` 报 accepted/drained/queueDropped/overflowDropped/pending，完成归档满足 accepted=drained+overflow 且 pending=0。observer 的 `DroppedPendingCount` 被 daemon sink 放入每个诊断 payload 的 `observerDroppedPending`；非零同时设外层 `missing=[observerPendingDropped]`/partial，不再只在内部快照可见（无后续可交付事件时仍只能从上游observer取，属残余边界）。
回涨：`source=director-retest` 沿用 receipt retest 序列基线；`source=action-end` 在动作完成时冻结 `{ActionID, afterBytes, generation, observation seq watermark}`。只有 `Measured=true` 且 `afterBytes>0` 的结束读数才可建立基线；结束缺测（`!Measured`）写立即 closed=`action-end-unmeasured`，measured 但基线为零写 closed=`action-end-invalid-baseline`，`deltaBytes=0` 且不计算增量，缺测完成也会覆盖旧 pending/活跃 watch 防止后续有效样本继续归因旧动作。冻结的 generation 与 watermark 通过原子读写（`currentMemoryDirectorDNSGeneration`/`advanceMemoryDirectorDNSGeneration`，poll 在 `t.access` 下递增、executor 在 `releaseAccess` 下读取）与 observationSeq 原子读一起发布。只有**严格大于 watermark** 且同一冻结代次的有效 poll 才能启动/推进，不使用处理时读取的当前代次或时间作因果依据；已分配但样本早于动作完成的序号、首次消费前换代均不会成 first-rise。换代拒绝写 closed=`generation-changed-before-observation`；待消费基线被新动作覆盖写 closed=`superseded-before-valid-sample`；活跃watch被新动作替换写 closed=`superseded-by-new-action`。`baseSource=executor-afterBytes`, `baseObservationSeq=0` 明示不是真实 poll 序号，因此 5 秒周期/burst 尚无样本也能记。**没有 NetworkExtension memory-director step 的 timer（如 Windows `memory_limit`）同样在每个已排序 poll 上推进 action-end watch**；这类 timer 的 `reclaim-<kind>-i<timerID>-<seq>` 在首次使用时从进程内共享序列分配独立 timerID，不因 `memoryDirectorInstanceID==0` 跨实例重号。通用动作尚无完整 owner 终态/异步归还逐项 join。

## 3.2 resourceSnapshot：真实持有者账面

每个成功的周期/窗口采样可带 `resourceSnapshot`（v1）：同 `reportId/processEpoch/sampleSeq` 绑定到同一内存样本，另有 `provider`、`generation`、`observedAt/observedMonoMs`/`capturedToSampleMs`、`completeness/missing`、`data`。Swift/平台读取不由 recorder worker 调用：配置 provider 时启动的 sampler goroutine（无timer/poll）必须先取得**进程级唯一**阻塞槽；前一个调用卡住时后续 recorder 的 sampler 只能等槽或随自己 done 退出，不会累积多个阻塞 provider 调用。worker 请求后最多等500ms，Close 的 done 立即唤醒且不 join；超时 `snapshotProviderTimeout`、槽忙/请求满 `snapshotProviderBusy`。sampler 只持 provider 回调与通道，不引用 Recorder/Box；迟到结果进入已丢弃 reply 后退出。daemon `MemoryResourceSnapshot` 读可选桥时使用 `oomkiller.Service.PacketFlowBridgeGeneration()` 的最新实际 receipt BridgeGeneration（无回执才用0表示未指定），把 expected 传给 A3 reader；释放service RLock并置空本地instance指针后读取，返回用不透明UUID复核。worker validator 改为读 `StartedService.diagnosticInstanceID` 原子指针，不取同步服务锁；失配写 `providerStaleGeneration` 并丢弃旧Data。数据超64 KiB只留 `truncated/originalBytes` 标partial。旧包/未提供 provider时字段缺席，不是零。

libbox/boxdd 的 `PowerReportOptions` 绑定 `StartedService.MemoryResourceSnapshot`；后者在 service 读锁内只采 Box 本地账，随后释放再读可选 PacketFlow。`data.box`（`Box.MemoryResourceDiagnostics`）包含（单位/可见范围各自保留，**不可加总**）：

- `Connection.CopyBufferStats`：真实 copy owner 数（active/attached/detached/unattributed、started/completed、峰值）及增长许可；`Attached/Detached/Unattributed/InUseEstimateBytes` 是按 `buf.BufferSize`/`buf.UDPBufferSize`/64 KiB 增长的**估算**，`EstimateBasis` 仍只描述这些估算。`ActualCapacityObserved` 是 opt-in 的实际容量标志：默认 false；**只有当前有效 Power Report 录制的采样回调**才会在 `Recorder()` 非空时对之后启动的 stream copy 调 `EnableCopyBufferObservation`。采样先捕获自己所属的 Recorder token，再由 `powerReportAccess` 临界区与当前 Recorder 逐个比较后在同一处 Enable/Disable：只有 token 仍等于当前活 Recorder 才授予；无 Recorder（停录/Close）撤销；不同的 live Recorder 是更新的录制代次，旧采样既不能启用也不能关闭它。录制状态监听器与 `Instance.Close` 用同一把锁撤销，因此停录/`Manager.Close`/继续失败后迟到采样不能重新开启；不取 Manager.access，不会等待阻塞的 worker。已借出缓冲仍按原 generation 最终 Release 结算。`ObservedCapacity`（当前网络 generation）和 `DrainingCapacity[]`（仍持有缓冲的旧 generation）给出 `Scope/ActiveCopies/CurrentRequestedBytes/CurrentBackingBytes/PeakRequestedBytes/PeakBackingBytes/GrantedRequestedBytes/GrantedBackingBytes/ReturnedRequestedBytes/ReturnedBackingBytes/AcquireCount/ReleaseCount/OutstandingBuffers`。requested 是传给 `buf.NewSize` 的请求大小，backing 是真实 `cap(data)`；只在 `Buffer.Release` 最终 CAS 成功时回调，writer 从 `WriteBuffer` 返回但未 Release 的缓冲仍计入 current，旧代晚归还只扣旧 generation 桶。覆盖仅限经 `ReadWaitOptions` 分配的 userspace stream read buffer（extended/wait/vectorised），不覆盖 `copyDirect`/splice、packet copy、cached first-payload、protocol/writer-private buffer 与 `sync.Pool` 留存：`KernelSpliceObserved/ProtocolQueuesObserved/PoolRetentionObserved/WriteBuffersIncluded` 仍 false，不能把 ObservedCapacity 当进程 RSS。`TrackedFlows=0` 而 detached>0 仍显示持有。
  当前固定 `sing@696f5d2` 在上述只读账之外新增默认 nil 的 `BufferObserver` 与 `NewSizeWithObserver`：仅对显式 opt-in 的 userspace stream read buffer 读取真实 `cap(data)`，只在最终 `Release` 的 refcount CAS 成功点回报 requested/backing；旧 API 默认无 observer。`Buffer.Cap()` 仍是逻辑容量、`RawCap()` 仍返回 `len(data)`，allocator 的 `[12]sync.Pool` 没有计数/命中/留存接口；未观察的 copy/packet/cached/writer-private 路径、池留存和 splice 仍保持 unknown，本候选没有把它们写为 0 或填成真实容量。
- `Connection.ConnectionDisposalStats`：`Pending/Queue/InFlight/Condemned/Syncing/Admitted/PriorityAdmitted/Backlog/AdmissionLimit/Shutdown/WorkerRunning/CloseReturnedTotal`，queue/condemned/in-flight oldest 仅在 `Known` 时可用；`CloseReturnedTotal` 仅证明 Close 调用返回，不是页归还。
- `CarrierLeases`：真实共享 carrier（`LazyOutbound` 展开）的手递租约账，只从既有辅助采样器对当前 outbound 集合走一遍，不建节点、不拨号、不驱逐。`Owners/Reporting/Unsupported` 是覆盖；`Dialing/Leased/OpenConns` 是 Reporting owner 自有计数之和（计数不是字节；有 Unsupported 时不是全量）。`Records[]` 每 owner 一条、覆盖 never-built/building/ready/retiring/closed 全状态，带 carrier `Reference`、`Expanded/Idle/IdleFor/EstimatedBytes/Unit`；`OpenConns=0, Leased=1` 是仍持有而非空闲，共享的两条流是同一 owner 的一条 record（`OpenConns=2`）。Records 上限 32 且先保留有租约/拨号/连接/非 never-built 的 owner，其余计入 `Omitted`；没有 `CarrierLeaseObserver` 的 outbound 计 `Unsupported`，不报零。scheduler 用的 `CarrierObservation` 只返回已发布展开，两者不混用。
- `DNS`：原 `Router.MemoryCacheStats` 与 `HistoryStats` 值，`CacheAvailable`/`HistoryAvailable`/`HistoryUnavailableReason`/`HistoryBusDropped` 分列；缓存不可用不是 0。历史与 policy/网络代关系未伪造。另列 `ReverseMapping{Available,Entries,Capacity}`：router 级地址反查 LRU 是独立于字节预算缓存的持有者，读取既有 `Len()` 不 purge、不查询；它没有字节账，不造字节值。`CacheBytesAreEstimated`/`HistoryBytesAreEstimated` 在各自可用时标明这些字节是 owner 账（响应/记录计费尺寸）而非 heap/RSS 实测。
- `TUN.Holders[]`：仅 provider-capable 的真实 inbound holder 各一条；`OwnerFound=false` 或 `Available=false` 时数字字段不可用，绝不冒称零；读 `TUNMemoryPassiveObservation`，不 reap 未完成 trim。`owner generation/directive/version`、读槽字节/已交接字节、slabs逻辑/映射字节、flow 数与高水/重建均为 pinned sing-tun 的逻辑账，不是 RSS。
- `XHTTPUpload`（Box 共享上传预算客户数 + 既有 `UploadBudgetSnapshot`，容量/在用/峰值/alloc 分列；`Queue` 为同一共享预算里各 packet-up stream 自己的 `PendingBytes/InFlightBytes/InFlightPosts/RetainedCapacity/AllocatedCapacity/SharedHeldBytes/HighWater/Accepted/Posted/Abandoned` 聚合，`Observed=true, Streams=0` 才是实测空，`Observed=false` 是预算缺失）与 `DatagramUpload`（`uploadbudget.Snapshot` Capacity/Used/Peak/Waiting/WaitingBytes/Granted/OverReleases，O(1) 读）；预算/charge 是逻辑额度，队列容量是数组容量，仍不是 quic-go 私有队列实际容量/RSS。
- `Catalog`（records/bytes/refs/created/released/store/closed）、`ResidencyOwners`（多少 owner 可问，不是对象数）、`ResidencyObjects`（按 owner 类型/单位的状态对象计数及未知）与 `DeferredInUse`；只读既有账本，不激活 Lazy。
- `data.packetFlow`：仅 Apple 可选 bridge 生产者存在时读 `ReadPacketFlowMemorySnapshot(0)`。`available=true` 才带 generation/policy generation/限制/`pendingPackets/pendingBytes`、`retainedPendingFrames/retainedPendingBytes`、`pendingArrayCapacityFrames/bytes`、`receiveBufferBytes`、回调与接受/应用次数；`pendingBytes`（逻辑待发）与 `retainedPendingBytes`（数组仍持有，含已发前缀）不可相加，容量不是 payload。`available=false/reason` 时不携数值；无该可选能力时 `capabilityNotPresent` 是“不适用”，不是零。Swift 实际 `queue.sync`/遍历仍存在，真机与高积压成本未验证。

`data.oom` 不由该回调采集；A1 的调度门/GC/逐层/回执/rebound 作为 §3.1 的 `memory-diagnostic` 事件单独归档，通过 actionId、generation、observationSeq、eventId 和时间消费。

**没有 `nativeBytes` 字段**。这不是遗漏：在 iOS 上没有任何已验证的方法能把 Darwin footprint 拆成 Go 与 native 两部分，派生一个数会被当成测量值。

## 4. events 的类型

| `t` | 含义 |
|---|---|
| `close-all-requested` / `close-all-traversal` | 显式关闭全部的两段；共享 `operationId`，带前后连接数、遍历耗时、`reclaimAccepted` |
| `reclaim` | 回收执行器完成的一次动作；`kind`/`stage`/`beforeBytes`/`afterBytes`/`gainBytes`/`lowYield`；`operationId` 非空表示某次操作请求了它。紧邻的 `memory-observation` 是同刻实际重读，不是第二份 credited gain |
| `memory-checkpoint` / `memory-observation` / `memory-diagnostic` | 见 §3.1；不以旧版最后 stage 推断其它层 |
| `burst-start` / `burst-end` | 高频采样窗口边界 |
| 既有平台事件 | screen/lock/network/pause/wake/break/service |

`reclaim` 与 close-all 的关系是"**最后一次非空 operationId**"：合并的请求只会留下最后命名的那一个，不能据此声称每个请求都执行了回收，也不能把 `reclaimAccepted` 当作完成。

## 5. 采样计划

- 常规：60 秒一条；
- burst：close-all 或 reclaim 后 5 秒 × 120 秒；单窗口串行，窗口内事件合并；结束后 5 分钟冷却；每小时最多 12 个窗口；
- burst 期间**不启动** CPU profile；已运行的 profile 会被截断并在 `samplingStats.burstProfileCut` 记录；D21-R4 起，已有压力带为 Critical 时也跳过本来会启动的 CPU profile（reason=`memory-pressure-critical`），不消耗 profile interval/候选槽；在 `pprof.StartCPUProfile` 前对申请后的压力变化再次复核。自动 draft-budget 封存也在写 profile bundle 前复核：Critical 时跳过六份 profile 并记录 `profilePayloadSkipped/profilePayloadSkipReason`，而显式 Close 的手动完整 bundle 保留；
- `samplingStats` 另外记录 `burstsStarted`、`burstsSuppressed`、`burstSamples`、`burstTriggers`、`recordsDropped`。
- `samplingStats` 另记录 `draftBudgetBytes`（每份草稿的封存阈值，默认 `32 MiB`；测试/调用可用 `Options.DraftBudgetBytes` 覆盖）、`draftBudgetReached`（本报告因达到阈值被封存，而不是调用者 Close）、`draftBytesAtSeal`（决定封存时观察到的草稿普通文件字节，早于最终 sample/metadata/profile 尾部）。
- D21-R4 的诊断准入：`Options.MemoryPressure func() MemoryPressure` 是可选回调，libbox `PowerReportOptions` 每次从 `StartedService` 的当前实例 context 里读现有 `oomkiller.Service.MemoryPressure()` 并映射为 Unknown/Normal/Warning/Critical（不是第二套压力状态机；reload 会重新解析当前实例；没有 live instance/service 为 Unknown，保持旧行为）。只有 **Critical** 抑制重采集：`profileSkips` 以 reason 为 key 计数被压力跳过的、本已通过 cadence/burst/候选数/间隔门的 CPU profile 机会（跳过后不占 interval 或候选槽，压力 Normal 后可再次启动）；`profilePayloadSkipped`/`profilePayloadSkipReason` 记录自动封存省略的六份 profile bundle（此刻 metadata 会重写以带上该事实）。显式 `Close()` 的手动完整 bundle 不受此抑制。`pprof.StartCPUProfile` 实际启动前和自动封存写 bundle 前会再次读取当前 band；压力升高、持续 Critical、burst 已结束、间隔已到等场景均由这些字段解释。timeline/events/最终 flush/完成标记逻辑不变，跳过 profile 不等于数据缺失，也不是假 complete。

## 6. 完整性契约

- flush 在**事件锁之外**写盘；失败时回滚到批前文件大小再整批重放，避免半行与重复；
- 回滚失败 = 录制损坏（`storageBroken`，单向）：即使后续 flush 成功，Close 也不写完成标记、不归档；
- 完成标记原子发布（先写 `.tmp` 再 rename）；
- 恢复只认正式标记：有标记→归档；无标记→隔离；两者都不可能时 Start 报错，不覆盖。
- **单次 draft 字节预算**：worker 在每次成功 flush 后统计当前 `power_draft/` 的普通文件字节；达到阈值即以同一个 Close 路径封存（最终 drain/sample+flush、metadata、`writeProfiles`/`writeLog`、完成标记、`finalizeDraft`），随后 `Manager` 以新的 `reportId` 启动继续段（`continuationOf` 指向上段、`continuationGapMs` 实测、startClassification 为 mid-session）。直接使用 `Recorder`（无 Manager）时达到阈值只封存并停止，不自动续段。封存 Close 任一既有完整性检查失败（flush/metadata/`storageBroken`/pending diagnostics）就不写完成标记、不归档，Manager 也不会启动看似成功的续段；草稿留给原恢复隔离流程，算作未保存而不是已保存。段间未观测空窗不由本段补造，读者用上一段 `report.complete` 时间戳与本段 report-start 的 observedAt 比较。Close 现在等待并发第一个 Close 的结果：第二个 Close 不会在归档前返回成功，且返回同一个 error。
- **预算触发边界（诚实上限）**：阈值在 flush 边界检查，所以一份封存的归档 = 阈值 + 触发它的最后一批（截至该次 flush 的 pending rows/events）+ Close 尾部（最后 sample、metadata、profile/log）的字节；它是“封存阈值”，不是对任意自定义采样/载荷的精确磁盘硬上限。默认配置下 D21-R2 的加速 24h/72h/7d 等价（无回调的纯续段）实测每段 archive 最大 33.9 MB（7天 burst+aux 8 段、最大 33,916,943 B、总 249.6 MB；72h burst+aux 4 段、最大 33.9 MB），全部低于 64 MiB。D21-R3 在 `PowerReportOptions` 注入封存后保留回调做低阈值实跑：4 MiB 预算、4.4 KiB aux、连续 20 次封存（>80 MiB 产出）期间每次 prune 后目录最大 64,680,002 B，Close 后 16 段/64,777,699 B、最大单段 4,406,669 B；旧段被删、最新仍在，1 条存活 continuation 指到已删前驱（reader chain truncated=1）。极端自定义配置（如 64 KiB 满额 auxiliary 载荷、极小 SampleInterval）可让单批 pending 超过阈值；这种超大最新报告仍受下面的保留保护，但该边界需按配置量化，不能把 32 MiB 叫作绝对硬上限。
- **保留清理与最新/活跃报告**：`PowerReportOptions` 把现有最新 power 报告路径作为 `keepPath` 传给 `pruneReports`；两个 OOM promote 入口（`PromoteOOMDraft`/`PromoteOOMDraftAt`）先快照目录、promote 后取刚创建的归档为 `keepPath`（不依赖 mtime，因为 OOM 归档名来自 draft mtime）。D21-R3 起，`Options.OnDraftBudgetSealed(reportPath)` 可选回调由 Manager 在**预算封存归档成功并已释放全部 Manager/Recorder 锁之后**调用（seal goroutine，不是 worker 热路径、不在持锁期间）；`reportPath` 是 `Close` 的 `finalizeDraftPath` 返回的**精确刚封存归档**（不是按 mtime 找最新）。libbox `PowerReportOptions` 注入该回调，调用同一个 `pruneReports(reportsPath, reportPath, now)`，因此持续运行中每段封存后旧续段会按 count 20 / age 30d / size 64 MiB 被清理：总目录在运行中保持 ≤ max(64 MiB, 最新 keep 自己)，多段不会无限累积。封存 Close 失败不调用此回调、不续段；显式 `Manager.Close` 赢了或先发生时不续段也不为该路径回调；回调 panic 被 recover 并记日志，不停止 recording；prune 失败按既有 best-effort 不影响 Manager。`pruneReports` 的 count/age/size 顺序不变，keepPath 永远不进 candidate（若仅剩允许一份 >64 MiB，目录超 64 MiB 但保留它）；其他报告类型（crash 已传当前 destPath；其余空 keepPath 的旧调用）行为不变。归档目录没有硬链接别名（boxdd 导出的 hardlink staging 只在临时目录，不进入 `power_reports`/`oom_reports`）；`reportPathSize` 的按文件计费未改。
- **R3 默认预算实时压缩 7d 等价**：`PowerReportOptions` 默认 32 MiB、4.4 KiB aux、采样压缩为 1 ms、flush 100 ms，连续 8 次封存（约 250 MiB 产出，等同于 R2 的 168h burst+aux 总量）。运行中每次 prune 后目录峰值 67,905,796 B/2 段（`reportRetentionMinAge=10s` 使刚生成旧段暂时不可删，属软边界，非无限累积）；Close 后 2 段/33,774,780 B、最大单段 33,731,771 B、seals=8。reader 读两份均 `reportState=complete`；保留下来的旧段 `continuationOf` 已被 prune → `continuationChain.truncated=true`，最新 Close 段的前驱存在 → `truncated=false`。非墙钟测试。

## 7. 已知边界

- 单次 draft 的默认 32 MiB 阈值与 64 MiB 保留的软上限见 §6：阈值在 flush 边界检查，极端大批/大载荷可让单段超过 64 MiB（保留保护仍保住最新/刚 promote 的一份），实测默认生产量级（4.4 KiB aux）全部 <34 MB。不要把它当任意配置下的绝对硬上限；精确各配置上界需按其 batch/载荷量化。
- 不输出 native 像素；`classes/total` 不能与 footprint 相减；
- 不记录 naive/Cronet 引擎驻留与代数；
- 不记录 UDP NAT 会话数（跨依赖仓，未接）；
- 持有者分项、调度门/GC 原因、反弹归因等扩展以对应实现的字段字典为准；没有接入的字段必须缺席并说明，不能用本页的身份/周期诊断代替；
- Apple 控制面的"停止录制并保存"未实现；Go 侧 `StopPowerReport` 已可用；
- 真机上的采样开销与 Swift 读取兼容需单独验证。

## 8. 设置开关语义（用户可见）

- 默认：普通构建（含 App Store、Debug）默认关；仅 iPhone 的 TestFlight 与自签（SELFSIGN）构建默认开（Apple 侧 `DiagnosticDefaults.powerReportEnabled`）。用户显式保存的开关值优先，不被构建默认覆盖。
- 关：不创建 Recorder，不起 recording worker、采样 timer 或 auxiliary sampler goroutine，不读 runtime/metrics 或进程内存，不写 power_draft，不产生 CPU/heap profile，也不向 oomkiller 安装 memory-diagnostics observer。每个实例仍保留最少的空转接线：DNS、连接、Touch、pause 事件只有一次 atomic nil 检查，`CloseAllConnections` 仍生成与 reclaim 共用的 operationId。运行中由开切到关：`Manager.Close()` 归档报告并卸载 oomkiller observer、清空 reclaim sink；由关切到开：`Manager.Start()` 重新装上，不需要重建 Box；draft 预算续段也会把 sink/observer 跟到新 recorder。
- 开：Recorder 每分钟采一次；close-all/reclaim 后 5 秒 × 120 秒 burst（每小时最多 12 窗口、5 分钟冷却）；非 burst、非 Critical 压力、距上次 CPU profile ≥2 分钟且候选/间隔门通过时，实际启动前复核后可起一次最长 10 秒的 pprof CPU profile（Critical 跳过并记 `profileSkips`，不占槽/间隔）；每次到期采样带一次 auxiliary resource snapshot（daemon 只读遍历 Box 持有者账，Apple 还可能经 queue.sync 读 PacketFlow，worker 最多等 500ms）；oomkiller 的 memory-diagnostics observer 在每个 director poll 构建 diagnostic offer 快照并 stage 一条诊断事件（有界 512 队列、8192 events 上限）。flush 每 15 分钟或由事件/容量触发；每次成功 flush 后遍历 power_draft 的普通文件统计字节（32MiB 封存判断）。Close 追加最终 sample、metadata、六个 pprof 快照（allocs/block/goroutine/heap/mutex/threadcreate）和已保存日志；**自动 32MiB 封存的 Close 在 Critical 时省略六份快照并记原因，显式 Close 仍写满六份**。开启还会给每连接加 traffic counter（dialer/wireguard/DNS 钩子 + bufio counter），并因 Power Report 是流量观察消费者而让 route fast-path 拒绝 bypass；关闭时这两处都是 nil/atomic 检查，不装 counter，不阻止 bypass。
- 重启：Apple 设置切换调用 `restartService()`，下次扩展启动读取偏好（tunnel 重启）；Windows Desktop 保存偏好后调用 service start，boxdd 的 `startServiceLocked` 在同一次 start 里 Close/Start manager，开关在原隧道生效，不需要手动重启。Go `StopPowerReport` 立即归档而 tunnel 继续运行。以上是当前源码契约；真机未验。
