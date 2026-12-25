# Memory report 本地只读检查器

`analyze_power_report.py` 用 Python 3 标准库在内存中读取 Power Report / OOM ZIP，不调用网络、不写原始包、不打印配置/节点/域名。它把旧 OOM 时间线（无 `memoryV2`/`monoMS`）与新 Power Report v2 分开解读，保留缺失为 `null`。

```powershell
python scripts/memdiag/analyze_power_report.py --out summary.json path/to/report.zip [...]
python scripts/memdiag/analyze_power_report.py --self-test --out summary.json path/to/report.zip
```

输出为 `jjb-mem-diag-recalc-v1` JSON，包含每个包的 SHA256、行数、有效内存样本数、原始字节峰值、Go 字段、最近动作及时间线邻接点、新报告的 close-all `operationId` 组和 memory checkpoint/observation 摘要；并给 `answers` / `cannotAnswer` 边界。它不替代人工判断：旧版 `stage` 仅是最后执行层；有归属的结论要有相应所有者/许可证据，不能用 Go 类相减、估算相加或缺失填零。

带新增 `memoryDiagnostics` 的报告还会输出 `memoryDiagnosticsMetadata`、`producerDiagnostics` 与 `diagnosticActionGroups`。前者只摘取冻结的 `oom.offer` / `oom.gc-gate` / `oom.gc-run` / `oom.reclaim` / `oom.rebound` 类型字段（回收逐层 `reclaim.steps`、GC 是否执行、结束/复测反弹基线、delta、关闭原因及 actionId）；`answers`/`cannotAnswer` 按实际存在的新字段动态区分，旧包仍保留旧版限制，不把“旧包读不到”误报成新包也不能读。`resourceSnapshots` 另带 `generation` 并保留 unavailable/missing 与 `ActualCapacityObserved=false` 等估计边界。

`diagnostics` 为可选加性块。没有该块的旧包照常读出已存在事实并明确不足以判断；新包无有效内存读数会以非零退出。采样计划中 `gapMS` 仅记正缺口，零省略不等于缺失。

测试：`--self-test` 内建零/空不当有效峰值、缺失连接不当零、错误 gain 或不一致历史被识别、重复 eventId 被计数、旧/新代分别解析。原始包只读；不要把含真实设备资料的未脱敏输出提交到仓库。
