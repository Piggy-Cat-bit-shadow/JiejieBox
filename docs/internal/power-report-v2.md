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

## 3. timeline 的字段

沿用 v1 字段，新增：

- `memoryV2`：一次快照内的 `sampleId`、`readStartMS`、`skewMs`、`skewExceeded`；
  - `sampleSeq`：本报告内全部真实内存读取（周期、Start、检查点、边沿观测）的全局递增序号，跨毫秒唯一；`sampleId` 同时带毫秒和该序号。旧报告没有该字段，不能补造；
  - `go`：15 项 Go 分类（objects/free/released/unused/stacks/osStacks/mcache×2/mspan×2/metadataOther/other/profilingBuckets/total/live），另加 6 个累计流量/GC 计数 `heapAllocBytes`、`heapFreeBytes`、`heapAllocObjects`、`heapFreeObjects`、`gcAutomaticCycles`、`gcForcedCycles`。**全部用指针表达**：缺失不写，测到 0 写 0；新增计数须在同一 process epoch 内差分，不是当前存活字节；
  - `goStatus`：`ok` / `partial` / `unavailable`，`goUnsupported` 列出本构建缺失的 metric；
  - `process`：`measurement` 明确平台语义、`totalBytes` 是平台进程总读数；Darwin 保留 `footprint`（`task_vm_info.phys_footprint`）；Windows 使用 `workingSetBytes`（同 `totalBytes`）、`privateCommitBytes`、可选 `handleCount`/`threadCount` 与 `processId`，不伪造 `footprint`。`processStatus` 独立，`processUnavailable` 写子读数缺失原因；Windows working set/private commit 不得称为 Apple footprint；
- `trackedActiveConnections`、`trackedConnectionsClosed`、`connectionGeneration`：traffic-control tracker 的活跃数与**窗口内**关闭数。`generation` 是实例身份；**跨代不相减**，reload 后首个样本只重建基线；
- `memoryBytes` / `goMemoryBytes` / `goHeapLiveBytes`：v1 兼容字段，**与 `memoryV2` 来自同一快照**。
- `memoryDiagnostics` v1：`version`、`reportId`、`processEpoch`、`sampleSeq`、`mode`（regular/burst/close）、窗口起止单调毫秒/跨度、计划间隔、超额缺口 `gapMS`（只记正缺口，0 省略）和 `firstPeriodic`。首条周期行不是启动基线；旧档无此块。

## 3.1 内存诊断事件（同为 schema v2 的加性扩展）

`metadata.json.memoryDiagnostics` 给出 `version: 1`、每次录制唯一的 `reportId`、进程级的 `processEpoch` 与能力列表。事件里的 `memoryDiagnostics` 信封含相同版本/身份，另有 `kind`、`checkpoint`、`source`、`generation`、`actionId`、`operationId`、观测序号（若调用者提供）、实际观测与记录时间/单调值/延迟 `freshnessMs`、`completeness`（complete/partial/unavailable）、`missing` 和可选 `payload`。

- `memory-checkpoint`：`Recorder.Start` 在首次读快照后写一条 `checkpoint=report-start`，`memory` 是那份实际快照（`sampleSeq=1`），不是拿后续周期补造。守护层在真实生命周期点写 `after-box-created`（Box 构造返回后首读，不是把读数倒填到构造瞬间）、`instance-start-begin`、`instance-started`、`service-ready`、`instance-closing`、`instance-closed`。名字和中英文义以 `source` 的实际调用点为准；`service-ready` 是 daemon 发布 started 状态时，不等于平台扩展所有网络握手。
- `memory-observation`：在真实边沿重新读内存，独立事件记录，不推进周期计时、不充当 scheduled sample。现有 `reclaim` 事件后紧邻一条 `after-reclaim`，close-all traversal 后紧邻 `after-close-all-traversal`；`CloseAllConnections` 还写带捕获 `generation/operationId` 的 `close-all-settled`。它们仍是观测，不表示异步回收已完成或已获收益。
- `memory-diagnostic`：生产者提供的结构化事实（后续调度门、持有者与平台桥扩展示例）。payload 上限 16 KiB；超限只留下 `truncated/originalBytes` 并标 partial/missing=`payloadTruncated`，不无限增长。记录时间在观测之后时保留两者差值，不冒充新鲜读数。

以上为**加性**块；旧 v2 读者仍按原字段读取，缺新块一律 unknown。写诊断最多持有一个短 recorder 锁，不做 I/O、不等待平台桥、不触发 GC/回收或改变冷却/latch。关键事件设置 urgent，仅唤醒现有 worker 提前 flush；普通事件仍由现有 cadence/容量/Close 落盘。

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
- burst 期间**不启动** CPU profile；已运行的 profile 会被截断并在 `samplingStats.burstProfileCut` 记录；
- `samplingStats` 另外记录 `burstsStarted`、`burstsSuppressed`、`burstSamples`、`burstTriggers`、`recordsDropped`。

## 6. 完整性契约

- flush 在**事件锁之外**写盘；失败时回滚到批前文件大小再整批重放，避免半行与重复；
- 回滚失败 = 录制损坏（`storageBroken`，单向）：即使后续 flush 成功，Close 也不写完成标记、不归档；
- 完成标记原子发布（先写 `.tmp` 再 rename）；
- 恢复只认正式标记：有标记→归档；无标记→隔离；两者都不可能时 Start 报错，不覆盖。

## 7. 已知边界

- 不输出 native 像素；`classes/total` 不能与 footprint 相减；
- 不记录 naive/Cronet 引擎驻留与代数；
- 不记录 UDP NAT 会话数（跨依赖仓，未接）；
- 持有者分项、调度门/GC 原因、反弹归因等扩展以对应实现的字段字典为准；没有接入的字段必须缺席并说明，不能用本页的身份/周期诊断代替；
- Apple 控制面的"停止录制并保存"未实现；Go 侧 `StopPowerReport` 已可用；
- 真机上的采样开销与 Swift 读取兼容需单独验证。
