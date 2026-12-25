# Memory report 本地只读检查器

`analyze_power_report.py` 用 Python 3 标准库在内存中读取 Power Report / OOM ZIP，不调用网络、不写原始包、不打印配置/节点/域名。它把旧 OOM 时间线（无 `memoryV2`/`monoMS`）与新 Power Report v2 分开解读，保留缺失为 `null`。

```powershell
python scripts/memdiag/analyze_power_report.py --out summary.json path/to/report.zip [...]
python scripts/memdiag/analyze_power_report.py --self-test --out summary.json path/to/report.zip
```

输出为 `jjb-mem-diag-recalc-v1` JSON，包含每个包的 SHA256、行数、有效内存样本数、原始字节峰值、Go 字段、最近动作及时间线邻接点、新报告的 close-all `operationId` 组和 memory checkpoint/observation 摘要；并给 `answers` / `cannotAnswer` 边界。它不替代人工判断：旧版 `stage` 仅是最后执行层；有归属的结论要有相应所有者/许可证据，不能用 Go 类相减、估算相加或缺失填零。

带新增 `memoryDiagnostics` 的报告还会输出 `memoryDiagnosticsMetadata`、`producerDiagnostics` 与 `diagnosticActionGroups`。前者只摘取冻结的 `oom.offer` / `oom.gc-gate` / `oom.gc-run` / `oom.reclaim` / `oom.rebound` 类型字段（回收逐层 `reclaim.steps`、GC 是否执行、结束/复测反弹基线、delta、关闭原因及 actionId）；`answers`/`cannotAnswer` 按实际存在的新字段动态区分，旧包仍保留旧版限制，不把“旧包读不到”误报成新包也不能读。`observationEvents` 输出外层 `observationSeq` 与 `observationSeqNamespace`：`first-known-idle` 为 `recorder.sampleSeq`（指向触发周期行），`oom.*` 为 `oomkiller.poll`，两域不可互比；`memory.sampleSeq` 仍是该观察自己那份新快照的序号。`memoryDiagnosticsMetadata.heapProfileStatus` 给出运行时实际 `runtime.MemProfileRate`、是否启用/可用、查询到的 `sampleRecords`、`validSamples` 与失败理由；外部 `ProfileCallback` 已配置只代表配置，不证明 profile 文件存在/有效。`resourceSnapshots` 另带 `generation` 并保留 unavailable/missing；`copyBuffer` 的 `ActualCapacityObserved` 从 sing 可选 observer 读真实 `ObservedCapacity`/`DrainingCapacity`（requested 对 backing，current/peak/granted/returned），`KernelSpliceObserved/PoolRetentionObserved/WriteBuffersIncluded` 仍为 false 且不冒充 RSS。旧包的 false/0 仍只表示当时的未观测边界。

**预算续段**：`memoryDiagnosticsMetadata.continuationOf` / `continuationGapMs` 标识一段 draft 预算封存后的续段，`samplingStats.draftBudgetReached` / `draftBytesAtSeal` 记录该段因预算封存；`report.complete` 仍只由普通 Close 的完整性检查签发。一次分析传入多个包时每个结果带 `continuationChain`（`isContinuation` / `continuationOf` / `predecessorAvailable` / `truncated`）。若 `continuationOf` 指向的 reportId 不在提供的包集合里（运行中保留清理/prune 删了旧段，或只是未提供），`truncated=true` 并在 `cannotAnswer` 明说 continuation chain is truncated；不能把最新一段说成完整续链。单包输入也无法证明前驱存在，同样标为 truncated。

**残稿与损坏的区分**：正常归档（有 `report.complete`）或没有明确残稿状态的普通包仍严格解析，JSONL 不完整、重复 `eventId`、事件顺序倒退或 `memoryDiagnostics` 的 `reportId`/`processEpoch`/`sampleSeq` 身份冲突会非零退出。只有**无 `report.complete` 且 `report.status.json` 明确 `complete=false,hasCompletionMarker=false`** 的隔离残稿才按可信前缀解析：输出 `reportState`、`reportStatus`、`integrity.explicitIncompleteDraft/trustedPrefixOnly`、逐文件 `valid/invalidLine/lastValidLine/trustedPrefixBytes/gaps`，只保留首个残缺记录之前完整的 JSONL 行（不把残缺行补全）。时间线为空但启动事件仍在时可读出事件前缀且 `validMemoryRows=0`；`answers`/`cannotAnswer` 明示不能声称完整或把缺失当零。旧 OOM/旧 Power Report 仍走各自旧规则。

**早期停止的缺文件残稿**：只有无 `report.complete` 且 `report.status.json` 明确 `complete=false,hasCompletionMarker=false` 的隔离残稿，才允许缺失其中一个（且仅一个）JSONL 成员——首次紧急刷盘后可能已有启动 `events.jsonl` 而 `timeline.jsonl` 尚未创建，或只有时间线。缺失成员在 `integrity.missingJsonl` 列出、对应 audit 带 `missing=true` 和 `gaps`，`cannotAnswer` 明说其记录未知而非零；**已有的另一个 JSONL 仍按可信前缀读出**（缺时间线时 `eventRows>0`、`validMemoryRows=0`；缺事件时保留时间线前缀）。两个 JSONL 同时缺失的“残稿”仍非零退出（单文件缺失合同，不允许空包）；正常归档、无明确残稿状态的包，或带 `report.complete` 的包缺少任一 JSONL 仍严格非零退出；正常包损坏（半行、重复 eventId、倒退、身份冲突）也不因该规则放宽。

`diagnostics` 为可选加性块。没有该块的旧包照常读出已存在事实并明确不足以判断；新包无有效内存读数会以非零退出。采样计划中 `gapMS` 仅记正缺口，零省略不等于缺失。

测试：`--self-test` 内建零/空不当有效峰值、缺失连接不当零、错误 gain 或不一致历史被识别、重复 eventId 被计数、旧/新代分别解析。原始包只读；不要把含真实设备资料的未脱敏输出提交到仓库。
