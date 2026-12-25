# v0.1.69 内存回收闭环（内存 / OOMKiller，未发布候选）

> **范围固定点：`a5b15be0b556551c4ae524d8d4acb26ca0f5fabc`，2026-12-26。** 这是候选期专题知识，不是公开发布事实；v0.1.69 尚无 tag、最终 root、资产或下游回执。最终 root 还可能在 a5 之后加入 release-prepare 的观察提交和 Android bind 提交，届时以正式 tag 树复核。比较起点为 `v0.1.68^{}` = `d684aa66b436b0537abc4add23edcf69c2b2e425`。
>
> **审阅状态（2026-12-26）：** 用户最终审核意见为**架构方向通过、工程实现有条件通过**：不改顶层架构，只小范围收尾 P0/P1。r6 曾签收源码 `3ac835ce8759465fa5ece60c8aad8bfd0b6cd15b`；其后用户复审 8d 新发现两项未关闭问题：**P0——诊断关闭后仍有字符串格式化；P1——普通机会证据可能在 Director 执行前被基线消耗**。下列行为是 a5 源码现状，不等于两问题已修复、候选已最终批准或内存收益已证明。

## 0. 最终验收原则（读本页之前先看）

1. **决策权移交必须伴随结果责任移交。** Director 对普通分层回收不仅要“产出一个 Action”，还要对机会是否被有效处置、失败后是否换手段、收益不足是否升级、完成后是否继续、压力解除是否正确恢复负责。共用执行结果、统一 ActionID、区分无层执行与低收益是所需基础；不能把传统回收包成 Action 就称为移交。a5 的反馈/回退/恢复是否完整仍须逐项核实，P1 是已暴露的缺口。
2. **危机越权保留，事后归还控制权。** 危机路径可以不等 Director 复杂决策直接执行；完成后必须把资源变化、预算变化、未完成义务和下一步仍需处理的问题交还 Director，旧状态失效，由 Director 在新状态下重新接管。保留紧急权限不是豁免归还和重新评估；验收重点是这个边界，不是把危机改慢。
3. **子系统是资源管理第一责任人。** 子系统应避免不必要创建并承担正常生命周期释放，Resource Owner 提供可回收信息，MemoryDirector 做跨系统调度，ResourceGuard/其它机制负责全局增长限制，危机路径负责紧急保全，各管理机制对自身开销负责。中央系统处理局部无法独立解决的问题，不替局部持续善后；不能因为有了 Director 而忽略 owner 的创建/释放/记账义务。
4. **架构合理性与实际回收效果分开报告。** 架构合理性、权责一致性、实现完整性、运行效率、内存收益、长期稳定性分别验收。v0.1.69 的架构方向认可、静态/host 证据和实现“有条件通过”**不等于** v0.1.69 会明显降低内存，也不覆盖尚未关闭的 P0/P1；允许报告让后续定位更容易，不能拿它掩盖运行效果未验证。

## 1. 本版把什么权力交给 Director

**旧行为（v0.1.68）**：Network Extension 持续 Triggered 的 drop/shrink 机会由 `adaptiveTimer` 的 legacy ordinary 路径直接提交；Director 主要选择 DNS、Flow、TUN 等候选。**新行为（a5）**：在 `policyModeNetworkExtension` 且 Director 已配置时，poll 把同一份 drop/shrink 证据转成 `ordinary-layered-reclaim` 候选，由 planner 在 Normal、Armed、Triggered 下选择；选中后仍进入唯一 `reclaimLoop`、同一 `reclaimClaim` 和唯一 `runIdleReclaimLocked` 分层实现。不是第二个 worker、队列或 GC 引擎。源码：[timer.go](../../service/oomkiller/timer.go)、[memory_director_ordinary.go](../../service/oomkiller/memory_director_ordinary.go)、[memory_director_wiring.go](../../service/oomkiller/memory_director_wiring.go)。提交锚点：`ed87c4e940`、`97c2282cbd`。

**仍然保留的旧路径**：`zeroIdle` 和 `quiet` 未转给 Director，仍按原 one-shot / 旧执行路径；非 Network Extension、未配置或未接线的实例仍走 legacy ordinary。危机、显式 post-close、共享 claim 争用仍先于普通回收；不能把“Director 接管 ordinary”写成全部回收已集中决策。`MemoryDirectorPermissionTable` 中 ordinary 是唯一允许 Normal 的 kind，其余多数仍受 Armed/Critical 门槛约束。

**一次动作只有一份结果**：Director-selected ordinary 通过 `layeredReclaimResult` 复用执行器的同一 action ID、before/after、stage、低收益与 GC 结果；包装层不再测第二次 footprint。[memory_director_ordinary.go](../../service/oomkiller/memory_director_ordinary.go) 明确 `ProgressObserved = LayerRan && Measured && !LowYield`，`OwnerCalled = LayerRan`；实际未进入任何层时结果为 `no-layer` 且不调用 owner。`3ac835ce87` 修复了“过程自然下降但未执行任何层”被算作 progress、清掉退避或消耗危机的反例。无层/缺测/迟到回执不扣低收益额度、不增加 `creditedBytes`；`ActualReleasedBytes` 对 composite ordinary 恒为 0，之后的有效 footprint 差值仅是 L4 retest，不是 owner 字节信用。

## 2. 公平性、详细观测与供给原因

- **门槛分开。** Director gate 只读独立的 crisis cooldown，legacy idle low-yield 的 30 秒续期不再挡住 Director 的 DNS/TUN/Flow 候选；危机完成后的安全冷却仍有效。Flow copy owner/disposal 未归还时只暂扣 Flow 候选，DNS/TUN 可在同一等待期继续；`CandidatesIncomplete` 防止 planner 把“本轮未采样”当成对象退出。详见 [memory_director_wiring.go](../../service/oomkiller/memory_director_wiring.go) 的 gate/offer 分支和 [memory_director.go](../../service/oomkiller/memory_director.go) 的退役逻辑。
- **按需看详情。** `memoryDirectorDetailNeeds` 先只读便宜状态；首轮 DNS baseline、回执结算、离开 Triggered 的未完成 restore/freeze、pending 动作和可能开候选门的 Triggered 才读取 DNS/Flow/TUN 详细数据。Armed/Warning 空轮不再每 100 ms 全量枚举 Flow；`detailsSampled=false` 不输出“没有候选”。`4d0fd0bba4`、`79db4ca36b`、`dd739a4be0` 是这条链的主要修正。
- **能解释没有动作。** `MemoryDiagnosticOffer.Supplies[]` 按 provider 给出 wired/offered/observed/reason，并把未接线、owner 不可用、空账、观察无效、代际不匹配、无空闲容量、等待中的门等分开；这是加性诊断，不改变选择策略。普通/危急压力门槛、Flow 等待与未采样原因也可由 offer/gate 事件重建。参见 [memory_diagnostics.go](../../service/oomkiller/memory_diagnostics.go)。

**P1 待修：** 用户新审指出普通机会证据可能在 Director 真正执行前被基线推进消耗。上述 a5 接线和 host 测试不足以宣称此竞态已经关闭；修复提交、回归和是否改变冷却/重测口径均由后续复核回填。按结果责任原则，修复后还要验证 Director 能处置该机会并继续后续升级/恢复，而不只是防止一次计数丢失。

## 3. DNS 量子与延迟增长

- **DNS trim 不再做几何细碎动作。** 旧实现沿 Triggered 带 `used/2` 几何半量，可在约 351 ms 做四次小回收。a5 以 **512 KiB**（现有 `defaultIdleBenefitFloor`）为最小有效量子：超触发线时 `quantum=max(excess,512KiB)`；Triggered 带内取 `max(ceil(used/2),512KiB)`，小于一个量子的账本整数取走（整账本 ≤512 KiB 清空，否则降到 `used−512KiB`）。成功后仍可由新证据续步，离开 Triggered 仍恢复 owner 预算；`16569a6168`、`ed87c4e940` 后由 `dd739a4be0` 归一 low-yield/结果口径。见 [memory_director_wiring.go](../../service/oomkiller/memory_director_wiring.go) 的 `memoryDirectorDNSCacheOffer` / `memoryDirectorDNSCacheCandidate` 与 [dns/cache_shrink.go](../../dns/cache_shrink.go)。
- **延迟需求经同一压力门恢复。** 被构建门在 Critical 合法延后的 provider / rule-set 更新，离开压力后使用有界短退避重试，仍过 BuildGate、保留旧版本，不等到最小 1 小时更新周期；URLTest 的 PostStart 首轮自动测速服从同一 Critical 门，只有手动或显式 force 可绕过；受压力延迟的出站扩容 trigger/sweep 共用一个阈值。见 [provider/remote/remote.go](../../provider/remote/remote.go)、[route/rule/rule_set_updater.go](../../route/rule/rule_set_updater.go)、[protocol/group/urltest.go](../../protocol/group/urltest.go)、[adapter/outbound/reclaim.go](../../adapter/outbound/reclaim.go)。锚点：`16e1debc70`、`2b66194f71`、[deferred_retry.go](../../common/resourceguard/deferred_retry.go)。

## 4. TUN 生命周期与高压读增长

- **终态可结算。** sing-tun 的 TUN memory-control 对已接受但引擎已退出的 trim 返回终态 `engine-exited`/`stack-closed` 回执；退出后的引擎拒绝新指令；发现 multi-queue 时撤销预启动 gate；回执历史只留最近 64 条。主仓适配器与 Director 消费这些终态，不再把已退出当等待中。见 [adapter/tun_memory_owner.go](../../adapter/tun_memory_owner.go) 与 [memory_director_tun.go](../../service/oomkiller/memory_director_tun.go)；依赖 `ce19ae3`。
- **trim 后不旧窗复涨。** 缩到 floor 时同一安全点清空旧 `readWindowFrames`/settle 状态，此后只由新到帧重新长窗；不再无新流量就重建槽位。见 `sing-tun@9b2d941`，主仓 pin 与回归见 [child-repositories.md](child-repositories.md)。
- **Critical trim 同指令冻结增长。** 高压的 TUN trim 携带 `FreezeReadGrowth`，只冻结新的读增长，不关闭已读包和活跃流；离开 Triggered、停止或旧代退休才按 generation 解冻，旧代解除不能影响新代。**边界**：这会牺牲压力期读吞吐；TUN 的 limit/slots/slabs 是逻辑容量，`PagesReturnedKnown=false` 仍是 OS 页未知，不是 RSS 回收实测。

## 5. Flow、共享载体与引用图

- **只清可证明的旧记录。** failed-flow attempt 仅在完整候选快照确认该 one-shot flow 不再提供时剪除；候选门未开或 Flow 未采样的暂时缺席仍保留失败、退避与超时。共享载体的旧代 block：同 owner 有更新代、无同组活流且无未决归还时可清；有活 sibling/未决归还仍保留。缺少 owner 证据时最多保留两个既有 Flow 归还超时窗（共 60 秒），不把未见当成退出。见 [memory_director.go](../../service/oomkiller/memory_director.go) 的 attempt/carrier cleanup 段；锚点 `3be80e8a4a`、`82bbbf47a2`、`6992db4164`。
- **引用与关闭。** runtime `domain_resolver` 优先于静态配置；provider 出站和托管 HTTP client 的真实 DNS transport 纳入引用图，避免在用的 DNS 池被误判未引用后重建。`ConnectionManager.Close` 等 `waitForDisposals` 同时确认 disposal worker 已退出，不能先返回再改状态。见 [route/reference.go](../../route/reference.go)、[common/httpclient/manager.go](../../common/httpclient/manager.go)、[route/conn_reclaim.go](../../route/conn_reclaim.go)；锚点 `08ae079319`、`48df1bd818`。
- **真实复制容量只测一个可选缝。** sing `696f5d21c77e` 的 `BufferObserver` 默认 nil，只在显式 opt-in 的 userspace stream read buffer 于 `Buffer.Release` 最终成功归还时，回报 request 与真实 `cap(data)`，按网络 generation 分桶；writer 持有时不算归还，旧代晚归还不扣新代。观测只随当前有效 Power Report 开启，停录关闭新流资格但不破坏已借出缓冲的结算。**不覆盖** kernel splice/direct、packet copy、cached first payload、writer 私有缓冲和 `sync.Pool` 留存；这些仍 unknown。见 [adapter/memory_diagnostics.go](../../adapter/memory_diagnostics.go)、[route/memory_diagnostics.go](../../route/memory_diagnostics.go)、[route/copy_capacity.go](../../route/copy_capacity.go)；相关测试 `TestConnectionCopyCapacity*` 与 `TestConnectionCopyCapacityOldGenerationLateReleaseDoesNotDebitNew`。

## 6. 可复核边界与验证

- **证据等级。** 主仓和依赖的锚点是 `VERIFIED_SOURCE` / `VERIFIED_GIT`；上文 host 回归来自 `VERIFIED_UNIT` 记录（r6 已复验 no-layer 反例，delta6 运行 `go test ./service/oomkiller -run '^TestDirectorOrdinary' -count=1 -v` 17/17 PASS，`-race` 17/17 无 DATA RACE；不称重跑整包）。没有 `VERIFIED_CI` 的最终候选结论，也没有设备证据。
- **保留的边界。** `zeroIdle`/`quiet` 与未接线/非 NE 路径仍 legacy；没有 Go per-owner heap 或 Swift/Cronet 原生堆归因；DNS 字节是 owner ledger 估算，Flow retire 是对象回收，TUN 是逻辑容量，不能用 `creditedBytes` 相加当物理退页；carrier block 在无 owner 证据下有窗口上限，其他活跃 attempt/block 仍无全局硬上限。iPhone 真机上的压力、TUN gate、恢复代价与长时间 footprint 仍 `BLOCKED_DEVICE`（DEVICE-01）。
- **重跑入口。** 源码定向：`go test ./service/oomkiller ./adapter ./route ./common/httpclient ./common/resourceguard ./common/uploadbudget ./provider/remote ./protocol/group ./route/rule ./transport/v2rayxhttp -count=1`（按最终发布树和适用 tags）；高风险组另用 `-race`，不要把局部 host PASS 写成真机/最终 CI PASS。历史对照：[v0.1.68 专题](chain-and-memory-0168.md) 与 [Power Report 诊断专题](power-report-diagnostics-0169.md)。
