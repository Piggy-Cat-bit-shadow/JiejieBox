# 第二阶段：资源回收与生命周期协同（2026-12-20 最终交接归档）

**状态：** 当前环境内工程收尾及外部受阻交接已由 Codex 最终裁决通过（请求 `588d63f9…`，签收 `JiejieBox@3a6171edb79c`）。之后仅有普通文档订正 `5d7d1a6d4c…`；工程源码不变。真机/平台项保留原验收 ID 待环境接续，不宣称整任务全量设备通过。

## 从这里读

| 目的 | 文件 |
| --- | --- |
| 最终范围、固定候选、消费绑定、跑过什么、哪些没跑、接续人和恢复条件 | [01-final-handover.md](01-final-handover.md) |
| §8 原始验收键、HIST/MAP 对账、主机/真机适用边界 | [02-final-HIST-MAP-reconciliation.md](02-final-HIST-MAP-reconciliation.md) |
| R1–R4 及 §5 11 组主机组合逐项证据、反例、签收 SHA 与复跑入口 | [03-phase2-pairwise-matrix.md](03-phase2-pairwise-matrix.md) |
| 首轮发现：只作历史快照，不要当当前未修列表 | [04-first-round-findings-historical.md](04-first-round-findings-historical.md) |
| 只读原实时台账最后 201–238 轮的收尾摘录（不替代唯一实时台账） | [05-ledger-closing-rounds-201-238.md](05-ledger-closing-rounds-201-238.md) |

## 本次真正值得长期保留的结论

- **CloseAll→post-close reclaim 不是一次 GC 调用。** 连接表清空、晚归还资源、GC 可达边界、OOM killer accepted/executed 与 ResourceGuard 共享 claim 是不同事实；必须同时观测 operationID、permit/lease 取还、下一轮真实流量再入。主机晚归还/共享claim/同ID accepted→executed已证；iPhone 的 24–25 MB→30 MB 自然 footprint/归因仍待真机。
- **代际所有权与平台轴隔离。** Provider retired 代际/外部引用租约/sweep 重跑、共享 underlay 最后 holder、TUN UDP 新旧代隔离、CleanupFailures 归属与报告发布、p2ios 真实设备/网络两轴都应按所有权与代际断言，而不是看表面计数归零。
- **gRPC 发送失败是异步本地 verdict。** Send EOF/取消不得等待自己的 closeDone；接收循环独占最终 RPC 状态、OnFinish、standalone lease 一次结算，显式 Close 静默。Android/Apple 消费者必须保留 session 等异步终态，同时本地文件读取失败/主动取消独立结束、迟到 session 发布要有 guard、首条服务端错误不可被后续覆盖。详见 `KNOWLEDGE/modules/libbox-platform-contract.md` 的 2026-12-20 节。
- 长期机制结论已经写入 `KNOWLEDGE/modules/resource-admission.md`、`outbound-provider.md`、`masque-connectip.md`、`core-lifecycle-runtime.md`、`libbox-platform-contract.md` 的「第二阶段追加」。本目录只保留可追溯交接记录，不覆盖模块结论。

## 身份与归档指纹

- 最终交接签收候选：`3a6171edb79c02367c6f7df096ac4c96945f1e52`
- 最终 Android 消费绑定：`173ab6e44fb2d18180c10d1ead5d98ab883b3313`（已由 ae9fb91b 签收，不重建）
- 源码输入摘要：`68df5dd0b92e754beb540616888b42083468c174f32f27c924d3bf1797802340`
- 最终归档 ZIP SHA-256：`4e904f7f840b8961e0bb19949682e5bdedb0e7aa9422567ca4f1efb7eec9c192`
- 归档 ZIP（审核交付区）：`C:/Deepseek/审核交付/JiejieBox/全仓上游吸收与正式消费-2026-12-17/资源回收与生命周期协同-最终-20261220.zip`
- 主机证据原始日志：`C:/Deepseek/.tools/absorb-20261218/`；唯一实时台账仍以 `.codex-collab` 原路径为准。
- 本知识库包为精选记录副本；后续如发现与最终审核交付包不一致，以审核交付包和原台账为准。
