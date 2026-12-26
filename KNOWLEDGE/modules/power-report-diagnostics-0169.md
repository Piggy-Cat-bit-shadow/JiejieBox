# v0.1.69 Power Report 与内存诊断

> **正式发布树：`v0.1.69` → `959b88c72ecbc365877634f12bf710e65a4db75d`，2026-12-26T01:16:19Z 公开。** 本页描述该 tag 的源码行为、host 证据与发布时边界；最终 `source-lock` blob `d4c9614fe903e0491b224f4dea1d86bfc265890e`，运行时由 Codex r8 签收 `fb760e7bef6c57f1be7369a755c7eddb60481d6d`，之后到 M 仅发布输入/证据接线（非运行时变化）。发布事实见 [ci-release.md](ci-release.md)。
>
> **审阅状态（2026-12-26）：** 用户最终审核为**架构方向通过、工程实现有条件通过**；8d 复审的 P0（诊断关闭后 gate details 仍格式化）已由 `dde4f599c4` 修复并在 delta7 独立复验：gate 在 `attempt==nil` 只做 predicate，各分支 **0 alloc/0 B**；diagnostics-on 条件文本/顺序不变。P1 与阈值/授权最后由 `cc80cd1448`、`7650e9edcd`、`6d5e8671b3`、`0122fbe23e`、`dfad28dcf7`、`fb760e7bef` 等收敛。**P0 修复不等于全路径零分配或零成本**：no-observer poll 仍有 planner 的 3 alloc/312 B；4 MiB 是磁盘预算不是 RSS。诊断/报告只读，架构与 host 证据不能证明设备内存收益或长期稳定。

## 1. 从 v0.1.68 的报告到本版加性诊断

v0.1.68 已有 Power Report v2、OOM timeline 和初步 MemoryDirector 记录；v0.1.69 在同一 schema v2 中加入加性 `memoryDiagnostics`、`resourceSnapshot`、启动/动作/复测事件，并把报告容量、出错和离线读取合同补齐。旧报告缺这些块仍是 unknown，不把 0 或空补进去。内部合同见 [power-report-v2.md](../../docs/internal/power-report-v2.md)，只读分析器见 [scripts/memdiag/README.md](../../scripts/memdiag/README.md)。

### 启动、动作和复测

- **启动/生命周期有真实时点。** Recorder 首次读内存写 `memory-checkpoint`（`checkpoint=report-start`，`sampleSeq=1`），带调用者实际看到的 `startClassification`：`cold-service-start` 或 `mid-session-existing-instance`（未提供为 `unspecified`）；daemon 在 Box 构造返回后、实例启动始末、service ready、关闭与归档前写相应检查点。`first-known-idle` 只表示首次看到 tracker 可用且 active=0，**不是启动最低点**，可早于 `service-ready`；旧报告没有该点即未知。锚点 `94f4f7c3d7`、`3c8381ce26`、`691a33cb05`。
- **一次回收一条身份链。** `oom.offer`、`oom.gc-gate`、`oom.gc-run`、`oom.reclaim`、`oom.rebound` 以及 legacy 动作、after-reclaim 观测由 action ID 关联；Director 沿用 planner ID，其他真实动作分配独立 ID。每层 `reclaim.steps[]` 区分 executed/reason/outcome/前后 footprint，`gc-run` 区分实际执行；受支持的内存压力门、未求值条件、拒绝、超时、迟到旧代、动作结束 `rebound` 都有字段。旧报告仅最后 stage，不能据此声称所有层都运行。`observationSeq` 的域是生产者：recorder 的 `first-known-idle` 指触发周期行，`oom.*` 指 oomkiller poll，二者不可互比。锚点 `8cd01fad7d`、`94f4f7c3d7`、`80bdede019`、`4377d5e3bb`。
- **Windows 也接入真实动作，但不伪造读数。** Windows `memory_limit` 路径的普通动作也获得 action ID 和 action-end rebound watch；线程计数最多每 30 秒枚举一次，未刷新样本不写 `threadCount`，标 `processStatus=partial` 并在 `processUnavailable.threadCount` 给出年龄，Go goroutine 数仍独立。锚点 `691a33cb05`、`94f4f7c3d7`。

## 2. 可看到的持有者账本

`resourceSnapshot` 是采样回调的只读附加块；同 `reportId/processEpoch/sampleSeq` 绑定，缺能力写 unavailable/missing，旧包字段缺失不读作 0。`runtime.MemProfile` 可用性字段记录真实 `MemProfileRate`、是否启用/可用、观察时间和失败原因；配置了 writer 不等于 `heap.pb` 有效，本版不更改采样率。主要账本：

| 账本 | 能回答 | 不能冒充 |
|---|---|---|
| `Connection.CopyBufferStats` | active/attached/detached/unattributed copy owner、估算字节与 GrowthBudget 许可；`ActualCapacityObserved` 为 opt-in 实测 | 未开观测时为估算；实测仅 userspace stream read buffer 的成功最终 Release，不覆盖 splice、packet、writer-private、pool 留存 |
| `Connection.ConnectionDisposalStats` | pending/queue/inflight/condemned/worker 状态与关闭返回计数 | `Close` 返回不是页归还；只有计数/队列，不是每对象 heap |
| `CarrierLeases` | 最多 32 条真实 LazyOutbound carrier 租约，含未构建/拨号/就绪/退役/关闭，保留优先租约并计 `Omitted` | 计数不是字节；unsupported 不算 0，不因诊断创建节点、拨号或驱逐 |
| `DNS` / `ReverseMapping` | 缓存/历史的 owner ledger 与是否估算、地址反查 LRU 条目数 | 历史/缓存字节非 RSS；反查无字节账，不造字节值 |
| `TUN.Holders[]` | 真实 inbound provider 的 generation/version/读槽/交接字节/slabs/流数与冻结位 | sing-tun 逻辑容量，不是 OS 物理页；缺 owner 不报 0 |
| `XHTTPUpload` / `DatagramUpload` | 共享上传预算与各 packet-up 队列的逻辑占用/容量/计数 | 预算/charge 与数组容量不是 quic-go 私有队列或 RSS |
| `data.packetFlow` | Apple 可选 bridge 的保留队列、容量、后台读取/应用计数 | snapshot 可用不代表 bridge 实际生效，不等于设备 footprint |
| Windows process | workingSet、privateCommit、句柄、线程、PID 与状态 | working set 不能叫 Apple `phys_footprint`；partial 不冒称实测 |

**没有 `nativeBytes`，也没有 Go per-owner heap 或 Swift/Cronet 原生堆归因。** DNS ledger、TUN 逻辑页、GrowthBudget units、copy requested/backing 不能相加成进程 RSS。`data.oom` 不从这个回调读，仍是独立事件流。源码：[adapter/memory_diagnostics.go](../../adapter/memory_diagnostics.go)、[route/memory_diagnostics.go](../../route/memory_diagnostics.go)、[daemon/memory_resource_snapshot.go](../../daemon/memory_resource_snapshot.go)、[service/powerreport/memory.go](../../service/powerreport/memory.go)、[service/powerreport/diagnostics.go](../../service/powerreport/diagnostics.go)。主要提交：`22356540e7`、`574ed1e69f`、`4c81b05029`、`5e1dbe657c`、`fe8714f594`、`74194f193b`。

## 3. 容量、开关与诊断自身成本

- **草稿有预算并能续段。** 单份草稿普通文件字节达到默认 32 MiB 阈值时，走正常 Close 路径封存；成功后 Manager 开新 `reportId`，写入 `continuationOf` / `continuationGapMs`，不是改写旧段。[service/powerreport/recorder.go](../../service/powerreport/recorder.go)、[service/powerreport/manager.go](../../service/powerreport/manager.go)。每次成功封存后由 libbox 在数量 20、年龄 30 天、目录软上限 64 MiB 的既有策略下清理旧段，并始终保留刚归档的段（`experimental/libbox/power_report.go`、`report.go`）。64 MiB 是软预算，不是任意配置硬上限；封存失败不写完成标记、不续段；并发 Close 等同一结果。离线 reader 对前驱缺失的 continuationChain 标 `truncated=true` 并说明不等于完整血缘。锚点 `e5d545e94f`、`320f975f95`、`01b89ef50f`。
- **危急压力不加重型报告。** `PowerReportOptions` 读现有 `oomkiller.Service.MemoryPressure()`，不是第二套压力状态机。`Critical` 时尚未开始的 CPU profile 机会被跳过且不占 interval/候选槽，`pprof.StartCPUProfile` 前再次读压力；自动预算续段的六份 profile 也可跳过并记录 `profilePayloadSkipped/profilePayloadSkipReason`，manual `Close()` 保留完整 bundle，压力恢复后才恢复自动采集。锚点 `eda3071ebb`、`01b89ef50f`；[experimental/libbox/power_report.go](../../experimental/libbox/power_report.go)。
- **关闭要卸下活绑定，重开要重接；gate details 只在真正 record 时构造。** Manager 启停诊断时在锁外同步安装/卸载 `oomkiller` observer 和 reclaim sink；关闭后不再提供诊断数据，重启/续段重绑当前 recorder。`dde4f599c4` 把 `memoryDirectorGateEvaluateLocked` 的所有 condition/detail 参数构造移入 `if record` 分支（Go 会先求值闭包实参），保留原 predicate 顺序、短路和 diagnostics-on 文本；`TestMemoryDirectorGateWithoutDiagnosticsDoesNotAllocate` / benchmark 覆盖 nil-attempt 各 gate 分支 **0 alloc/0 B**，diagnostics-on golden 文本/顺序用例与 delta7 的旧/新 JSON 逐字 diff（11 条）均一致。**不能推广成“诊断关闭全路径零分配”**：delta7 的 no-observer 真实 poll 为 **3 alloc/312 B**（约 169 B 在 planner `clonePrivate` 复制 attempts，124 B 在 Normal Stop 的 `fmt.Sprintf` 原因），仍在 planner 而非 gate；observer 已装但 nil sink / discard 的探针更高（约 22 alloc/2,704 B、23 alloc/2,865 B），这些是已披露 host 成本，不证明 device 零成本。见 [memory_diagnostics_wiring.go](../../service/oomkiller/memory_diagnostics_wiring.go)、[memory_director.go](../../service/oomkiller/memory_director.go)、`memory-verify/RETURN-delta7.md`。
- **事件环形/队列有界。** events 所有入口共享 8192 硬上限，关键事件满时可驱逐最旧普通事件并计 `recordsDropped`；普通事件不能驱逐；队列 512，drain 保留一个槽给配套 after-reclaim；Close 需队列清空且 pending=0 才签完成标记。溢出、队列丢、observer 丢分别计数并标 partial/missing，不标成完整零缺口。锚点 `de1b9b9057`、`80bdede019`、`01b89ef50f`、`4377d5e3bb`。
- **OOM 危机 reset 不再同步全堆转储。** 自动 crisis-reset 只记 `heapDumpSkip`（`crisis-reset-sync-dump-disabled`）和既有 reset/snapshot，不再在唯一回收执行器里 STW `WriteHeapDump`；用户手动 `WriteReport` 仍可做完整 dump。每次成功 dump 使用独立 `heap.dump` 名称并记录字节/耗时/结果/淘汰，保留最近 2 份且合计 ≤56 MiB，新 dump 不淘汰；失败不覆盖旧成功文件。自动 pressure/reset snapshot 改为轻量 goroutine/runtime 信息并受报告已有字节的 4 MiB 预算，手动仍含六类 profile、连接/配置副本；周期采样计划不变。锚点 `ab4f8c2820`、`d59d6e0cb5`。[experimental/libbox/oom_report.go](../../experimental/libbox/oom_report.go)、[service/oomkiller/recorder.go](../../service/oomkiller/recorder.go)。
- **4 MiB 只是磁盘预算，不是瞬时分配/RSS 上限。** delta7 重跑 light snapshot（host、GC-off、TotalAlloc）约 **369 B/goroutine**（8000 goroutines 约 3.06 MB 增量；与 A1-DIAG 同量级），而 budget 约束的是 `snapshot-*` 落盘字节；goroutine profile 的瞬时分配、metadata/log 均不在这 4 MiB 内，更不是 device RSS/STW/Jetsam。详见 `memory-verify/RETURN-delta7.md` §D、`A1-DIAG/RETURN-runtime-cost.md`。

## 4. 读取、预览、导出与不完整草稿

- **窗口两套查看器一致。** Windows boxdd 与 Apple 普通/Hako 查看器的大文本预览保留头部与完整尾行，带 `_powerReportPreview` 的 `truncated/totalBytes/headBytes/tailStartByte/tailBytes/omittedBytes`，不再从 UTF-8 多字节中间截断；正式导出仍读原始完整数据。见 [experimental/boxdd/power_report.go](../../experimental/boxdd/power_report.go)、[experimental/boxdd/report.go](../../experimental/boxdd/report.go)、[experimental/libbox/power_report.go](../../experimental/libbox/power_report.go)；Apple 侧见 `clients/apple@e16ed4e`。
- **隔离残稿要可见且诚实。** 无 `report.complete` 且 `report.status.json` 明确 `complete=false,hasCompletionMarker=false` 的隔离草稿，在普通/Hako 的列表、预览、导出、删除入口可见，标非完整；导出只在临时目录生成带真实状态文件的副本，不改源目录、不补完成标记，只有 Power Report 写此状态，OOM/Crash 不写。[experimental/boxdd/power_report.go](../../experimental/boxdd/power_report.go)、Apple `Library/Shared/PowerReportArchive.swift`（pin `e16ed4e`）。完成标记仍只由真实 Close 成功签发。
- **离线读取器区分残稿和损坏。** 只有上述显式隔离残稿才按每个 JSONL 的可信前缀读取，输出状态/有效行/最后有效位置/gaps，缺失一个 JSONL 时保留另一个文件前缀并标明缺失，两个都缺仍拒绝；正常报告或没有明确残稿状态的包仍对半行、重复 eventId、倒退、身份冲突和缺成员严格失败。多包输入加 `continuationChain`，单包或前驱已清理时明确 `truncated`。见 [scripts/memdiag/analyze_power_report.py](../../scripts/memdiag/analyze_power_report.py)、[memdiag README](../../scripts/memdiag/README.md)；锚点 `15cd5c824b`、`b419b0de5b`、`2f47705490`、`78c452dc37`、`3f6efa7c36`。

## 5. 默认值、策略与平台边界

**iPhone TestFlight 与自签 IPA** 的 Power Report 默认从关闭改为开启（Apple `Library/Shared/DiagnosticDefaults.swift`，`#if TESTFLIGHT || SELFSIGN`），使全新安装可直接采到首次启动；普通/App Store/Debug 仍默认 false，所有已保存的显式选择（包括 false）优先且不被覆盖。OOMKiller/Recorder 的既有开关是另一项，不能混同。默认值改在 Apple 客户端 pin `e16ed4ed5a48`，不是 Go `SetupOptions` 字段改名；周期采样、内存水位、强制 GC 规则和 `MemProfileRate` 均未因该默认值改变。源提交 Apple `7743bd2`；另见 [apple-selfsign-loopback.md](apple-selfsign-loopback.md) 与 [child-repositories.md](child-repositories.md)。

**策略归属：** 26 MiB ordinary 评估线、zeroIdle/quiet 的 23 MiB 例外、30 MiB Armed 下允许 DNS/TUN 明确空闲候选、关键 `FreezeReadGrowth` 仅 Critical 等实现边界详见 [内存回收专题](memory-reclaim-closed-loop-0169.md) §1A/§4。它们是用户最终裁决的本版策略，不是只读诊断调整；仍不改变 Power Report 的 OOM/诊断默认之外的用户配置默认。

**未验边界（DEVICE-01）**：以上是本地 Windows/Go host 测试、Swift shim 或静态验证能覆盖的范围；最终 M 的 Apple CI `51869910018` 与正式 release `51873321192` 已在真实 macOS runner 用 Xcode 成功编译/打包 Libbox、iOS、unsigned selfsign，但没有真机运行证据，未证明 iPhone NetworkExtension 的 PacketFlow 真正 apply/freeze/cap/drain/resume、Jetsam/footprint、24/72/7 日墙钟、真实断电/ENOSPC/短写、OS 物理退页或长期功耗。Power Report 开启后的采样/aux/Swift 队列成本仍需真机测量；host 成本数字不是设备功耗。v0.1.69 的 Android 双 ABI 绑定与公开 SFA APK 已有最终发布证据，见 [child-repositories.md](child-repositories.md) 与 [ci-release.md](ci-release.md)；这不替代真机 VPNService/Doze 等设备验证。验收应把架构/权责、实现完整性、运行效率、内存收益与长期稳定分开；诊断能帮助定位不等于回收有净收益。
