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
| `metadata.json` | 调用方元数据 + `schemaVersion: 2` + `samplingPlan` + `samplingStats` |
| `timeline.jsonl` | 每次采样的窗口增量与内存快照，一行一条 |
| `events.jsonl` | 平台事件、close-all、reclaim、burst 边界 |
| `report.complete` | **完成标记**：只有最终 flush 与 metadata 都成功才写入 |
| `go.log`、`*.pb` | 可选日志与 profile（受保留策略与采样计划约束） |
| `report.complete.tmp` | 写入过程中的临时标记；**不是**完成证明 |

归档失败时草稿保留在 `power_draft/`；下次启动按完成标记归档或隔离为 `power_draft.incomplete-*` / `power_draft.unarchived-*`，最多保留 6 份。

## 3. timeline 的字段

沿用 v1 字段，新增：

- `memoryV2`：一次快照内的 `sampleId`、`readStartMS`、`skewMs`、`skewExceeded`；
  - `go`：15 项 Go 分类（objects/free/released/unused/stacks/osStacks/mcache×2/mspan×2/metadataOther/other/profilingBuckets/total/live）。**全部用指针表达**：缺失不写，测到 0 写 0；
  - `goStatus`：`ok` / `partial` / `unavailable`，`goUnsupported` 列出本构建缺失的 metric；
  - `process`：平台足迹（Darwin 为 `task_vm_info.phys_footprint`），`processStatus` 独立；
- `trackedActiveConnections`、`trackedConnectionsClosed`、`connectionGeneration`：traffic-control tracker 的活跃数与**窗口内**关闭数。`generation` 是实例身份；**跨代不相减**，reload 后首个样本只重建基线；
- `memoryBytes` / `goMemoryBytes` / `goHeapLiveBytes`：v1 兼容字段，**与 `memoryV2` 来自同一快照**。

**没有 `nativeBytes` 字段**。这不是遗漏：在 iOS 上没有任何已验证的方法能把 Darwin footprint 拆成 Go 与 native 两部分，派生一个数会被当成测量值。

## 4. events 的类型

| `t` | 含义 |
|---|---|
| `close-all-requested` / `close-all-traversal` | 显式关闭全部的两段；共享 `operationId`，带前后连接数、遍历耗时、`reclaimAccepted` |
| `reclaim` | 回收执行器完成的一次动作；`kind`/`stage`/`beforeBytes`/`afterBytes`/`gainBytes`/`lowYield`；`operationId` 非空表示某次操作请求了它 |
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
- Apple 控制面的"停止录制并保存"未实现；Go 侧 `StopPowerReport` 已可用；
- 真机上的采样开销与 Swift 读取兼容需单独验证。
