# v0.1.70 采样、回收与 Power Report

## 0.1.73 诊断策略变更

Apple Libbox 默认链接 `memprofilerate=off,adaptivestackstart=off`；0.1.70 的默认 512 KiB 堆采样已变为显式 opt-in，iOS/macOS 共用启动默认。运行时计数与报告不因此关闭；heap/allocs 未采样时不能推断对象归属。新增独立100ms熔断采样，保留 full poll 2/4/8s，终态抑制自动诊断任务。见[熔断机制](ios-memory-fuse-0173.md)；下方表格为 v0.1.70 历史行为。

## 0.1.71–0.1.72 后续证据

0.1.71 将 OOM Recorder 归档纳入保留策略并扩展协程泄漏分类。0.1.72 的内存调查利用脱敏 Power Report 区分启动扩容、进程错误循环及同步 callback 桥接对象滞留；后续宿主实验与真机未验边界见 [R3 专项报告](../reports/2027-01-01-ios-memory-ffi.md) 与[版本页](../releases/v0.1.72.md)。

以正式发布树 `0c4deb5a138c780146108c062b4039da3b068372` 为准。上一版的[回收权限与水位](memory-reclaim-closed-loop-0169.md)和[报告结构](power-report-diagnostics-0169.md)仍是基础。这里记录采样频率、紧急处理、历史记录和报告成本的变化。发布与跨仓范围见 [版本页](../releases/v0.1.70.md)。

## 1. 三种不同的采样

| 路径 | 本版行为 | 核对入口 |
|---|---|---|
| Apple Libbox 的 Go 堆采样 | 默认 `memprofilerate=524288,adaptivestackstart=0`。512 KiB 是按分配字节计算的平均采样间隔。启动后持续采样，可以在 `heap` 和 `allocs` 中查看分配来源。关闭报告不会关闭运行时采样。 | [启动参数](../../cmd/internal/build_shared/startup_policy.go) · [独立进程探针](../../cmd/internal/build_shared/startup_policy_probe_test.go) |
| iOS Network Extension 压力检查 | 平稳时从 2 秒逐步退避至 4、8 秒，显著增长或压力升级时缩短。紧急事件仍可在 100 毫秒后复测，后续回到 2 秒。其他策略使用原有最小、最大间隔。 | [定时器](../../service/oomkiller/timer.go) · [间隔回归](../../service/oomkiller/timer_cadence_test.go) |
| Power Report 资源快照 | 正常状态 60 秒，预警、未知或危急状态 30 秒。启动、压力变化、回收前和关键事件主动请求。复用时保留原始采集时间，`Reused` 和 `freshnessMs` 表示是否复用及数据年龄。 | [采集与缓存](../../service/powerreport/diagnostics.go) · [分级快照测试](../../service/powerreport/auxiliary_snapshot_tiered_test.go) |

堆采样可帮助定位 Go 分配，但统计小对象有误差。前期宿主对照中，首个样本触发的 Go profiling 元数据约 1.44 MB。该数值不能直接换算为设备进程占用，也不能用于推断 Swift 或 Cronet 分配。iPhone TestFlight 和自签 IPA 的 Power Report 默认开关沿用上一版，已保存的选择优先。

## 2. 紧急复测与异步写入

- 系统压力通知先进入内存管理路径。Darwin 回调和回收执行器只提交有界的诊断记录，磁盘写入、元数据读取和手动导出交给后续处理。压力事件密集时为重置记录保留位置。参见 [Darwin 回调](../../service/oomkiller/service_darwin.go)、[诊断队列](../../service/oomkiller/recorder_diagnostics.go)和[阻塞回归](../../service/oomkiller/recorder_diagnostics_async_test.go)。
- 通知携带当时的观察序号。只有在通知之后开始的检查才可消费待复测状态。旧检查返回时不能把已经安排的紧急复测推到更晚。危急完成、流归还、TUN 和普通回收的完成路径共用这项保护。多次通知保留最早期限。见 [紧急复测测试](../../service/oomkiller/urgent_poll_watermark_test.go)。
- 回收前请求快照时不等待平台返回。请求可以合并，当前可用的缓存明确标为复用；迟到的结果须核对实例身份。回收结束后按动作编号追踪新的读数。关闭报告时处理已接收的事件，避免记录器与回收服务互相等待。

## 3. 还原异常之前的变化

[近期记录](../../service/powerreport/diagnostics_ring.go)将周期采样与已生效的 OOM 检查送入同一预分配环。每个槽保存标量，64 × 136 B = 8,704 B。连同待写和在途批次，数据上限为 43,520 B。写入槽位不分配内存，触发时复制有界的样本切片，沿用现有批量写入流程。

- `diagnostics-recent.jsonl` 只写尚未提交且位于采集前 60 秒内的样本。窗口实际跨度取决于频率和容量。过期和已写出的记录不会再次写入。报告样本编号与 OOM 观察编号分开解释，不能跨来源判断缺失。
- 连续无候选或全部被拒的决策只有在状态、权限、候选、拒绝原因等一致时才合并。保留首末序号、时间、原始次数和占用范围。动作、回执、GC、反弹等事件先结束前一段。见 [聚合逻辑](../../service/oomkiller/memory_diagnostics_aggregation.go)。
- 入队前拒收、写入失败后回滚、事件数组溢出和关闭时丢失分别记账。重试时沿用正常写入的关键事件优先级，满载时仍可能丢失关键事件。封存统计保留丢失类型、次数、原始观察数、时间与序号范围。见 [Power Report 丢失测试](../../service/powerreport/diagnostics_loss_test.go) 和 [OOM 丢失测试](../../service/oomkiller/recorder_diagnostics_loss_test.go)。
- 报告仍使用 v2，新增字段可从原始归档读取。现有[离线分析器](../../scripts/memdiag/README.md)在本版没有改动。检查新增的短时记录和缺口时，直接核对归档中的 `diagnostics-recent.jsonl`、事件及封存统计。

## 4. 录制成本和平台行为

- 录制关闭后，现有连接和 WireGuard 的旧回调只检查录制状态，不继续读时钟、计数或写活动状态。生产接线由压力变化主动通知，只有没有推送能力的嵌入调用方保留 30 秒检查。快照数据可共享，JSONL 用 64 KiB 缓冲批写。见 [录制器](../../service/powerreport/recorder.go)、[接线](../../daemon/power_report_wiring.go)。
- 用户态流式读缓冲继续逐块记录借出、归还和峰值。每次最终归还减少三次原子更新，生成统计时以累计借出减去仍持有的量推导归还量。按网络代次分别结算。见 [容量计量](../../route/copy_capacity.go)。
- Apple 客户端 `b6781677` 暂停后台本地状态订阅，前台按普通 3 秒、实时流量 1 秒刷新。实时视图各自持有需求，最后一个视图离开后恢复普通节奏。这里的订阅指客户端与内核之间的状态更新。

## 5. 实验与适用范围

- 最终候选独立复验使用真实 NE 定时器与注入的 31 MiB 读数。32 秒内首次回收前保留五条观察，约在第 2、4、8、16、24 秒。触发后从磁盘读回全部五条，完整资源采集两次。旧采样与新通知交错的反例连续三次在 400 毫秒内取得第二个读数。见 [轮询历史测试](../../service/powerreport/diagnostics_ring_poll_test.go) 和 [紧急复测测试](../../service/oomkiller/urgent_poll_watermark_test.go)。
- 开发阶段的 65 秒宿主空闲对照中，正常推送模式记录一次定时唤醒、零次通知唤醒、一次辅助采集。记录开启时同期启动了自动 CPU profile。该实验只描述记录器的唤醒和分配，不能外推为设备整机功耗。见 [开关对照](../../service/powerreport/onoff_cost_audit_test.go) 与 [热路径基准](../../service/powerreport/overhead_bench_test.go)。
- 验收记录来自专项 `JJB-MEM-DIAG-04` 的 `release-v0.1.70-WIP.md` 和 `D/D-L/V0170-FINAL-REVIEW-r2-reply.md`。真机长时运行、发热、续航与实际内存净收益仍待验证。
