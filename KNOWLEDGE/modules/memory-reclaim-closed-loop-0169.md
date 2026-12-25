# v0.1.69 内存回收闭环（内存 / OOMKiller，未发布候选）

> **范围固定点：`04831755a97ae0483d4ba6410d7a42cf9984bf1f`，2026-12-26。** 这是候选期专题知识，不是公开发布事实；v0.1.69 尚无 tag、最终 root、资产或下游回执。最终 root 还可能在 048 之后加入 release-prepare 的观察提交和 Android bind 提交，届时以正式 tag 树复核。比较起点为 `v0.1.68^{}` = `d684aa66b436b0537abc4add23edcf69c2b2e425`。
>
> **审阅状态（2026-12-26）：** 用户最终审核为**架构方向通过、工程实现有条件通过**：不改顶层架构，只做小范围收尾。8d 复审的 P0 诊断 gate 分配与 P1 普通机会证据问题已在当前候选修复：gate 只在其 `record` 为真时构造 details（`dde4f599c4`）；ordinary pending 保留/失效见 §2（`cc80cd1448`、`7650e9edcd`、`6d5e8671b3`）；26 MiB 评估线和 Armed DNS/TUN 权限见 §1A（`6bf29adc2e`）。**这不构成最终发布签收，也不证明设备内存收益或长期稳定**；复验证据为 `POLICY/RETURN.md`、`memory-verify/RETURN-delta7.md`、`REVIEW/adversarial-review-cc80/FINDINGS.md` 与后续 delta8（若已生成）。

## 0. 最终验收原则（读本页之前先看）

1. **决策权移交必须伴随结果责任移交。** Director 对普通分层回收不仅要“产出一个 Action”，还要对机会是否被有效处置、失败后是否换手段、收益不足是否升级、完成后是否继续、压力解除是否正确恢复负责。共用执行结果、统一 ActionID、区分无层执行与低收益是所需基础；不能把传统回收包成 Action 就称为移交。
2. **危机越权保留，事后归还控制权。** 危机路径可以不等 Director 复杂决策直接执行；完成后必须把资源变化、预算变化、未完成义务和下一步仍需处理的问题交还 Director，旧状态失效，由 Director 在新状态下重新接管。保留紧急权限不是豁免归还和重新评估；验收重点是这个边界，不是把危机改慢。
3. **子系统是资源管理第一责任人。** 子系统应避免不必要创建并承担正常生命周期释放，Resource Owner 提供可回收信息，MemoryDirector 做跨系统调度，ResourceGuard/其它机制负责全局增长限制，危机路径负责紧急保全，各管理机制对自身开销负责。中央系统处理局部无法独立解决的问题，不替局部持续善后；不能因为有了 Director 而忽略 owner 的创建/释放/记账义务。
4. **架构合理性与实际回收效果分开报告。** 架构合理性、权责一致性、实现完整性、运行效率、内存收益、长期稳定性分别验收。v0.1.69 的架构方向认可、P0/P1 的 source/host 修复证据、静态测试和实现“有条件通过”**不等于** v0.1.69 会明显降低内存；允许报告让后续定位更容易，不能拿它掩盖运行效果未验证。

## 1. 本版把什么权力交给 Director

**旧行为（v0.1.68）**：Network Extension 持续 Triggered 的 drop/shrink 机会由 `adaptiveTimer` 的 legacy ordinary 路径直接提交；Director 主要选择 DNS、Flow、TUN 等候选。**新行为（048）**：在 `policyModeNetworkExtension` 且 Director 已配置时，poll 把同一份 drop/shrink 证据转成 `ordinary-layered-reclaim` 候选，由 planner 在 Normal、Armed、Triggered 下选择；选中后仍进入唯一 `reclaimLoop`、同一 `reclaimClaim` 和唯一 `runIdleReclaimLocked` 分层实现。不是第二个 worker、队列或 GC 引擎。源码：[timer.go](../../service/oomkiller/timer.go)、[memory_director_ordinary.go](../../service/oomkiller/memory_director_ordinary.go)、[memory_director_wiring.go](../../service/oomkiller/memory_director_wiring.go)。提交锚点：`ed87c4e940`、`97c2282cbd`。

**仍然保留的旧路径**：`zeroIdle` 和 `quiet` 未转给 Director，仍按原 one-shot / 旧执行路径（生命线见 §1A）；非 Network Extension、未配置或未接线的实例仍走 legacy ordinary。危机、显式 post-close、共享 claim 争用仍先于普通回收；不能把“Director 接管 ordinary”写成全部回收已集中决策。`MemoryDirectorPermissionTable` 中 ordinary 是唯一允许 Normal 的 kind；DNS/TUN 为 Armed 起，其余破坏性 kind 仍 Critical。

**一次动作只有一份结果**：Director-selected ordinary 通过 `layeredReclaimResult` 复用执行器的同一 action ID、before/after、stage、低收益与 GC 结果；包装层不再测第二次 footprint。[memory_director_ordinary.go](../../service/oomkiller/memory_director_ordinary.go) 明确 `ProgressObserved = LayerRan && Measured && !LowYield`，`OwnerCalled = LayerRan`；实际未进入任何层时结果为 `no-layer` 且不调用 owner。`3ac835ce87` 修复了“过程自然下降但未执行任何层”被算作 progress、清掉退避或消耗危机的反例。无层/缺测/迟到回执不扣低收益额度、不增加 `creditedBytes`；`ActualReleasedBytes` 对 composite ordinary 恒为 0，之后的有效 footprint 差值仅是 L4 retest，不是 owner 字节信用。

### 1A. 用户最终裁决的 26 MiB 评估线与分层权限（048）

- **阈值不全局替换 23 MiB。** 仅 canonical iOS NE ladder（`policyMode==NetworkExtension && limitThresholds.resume==23 MiB`）把 ordinary drop/shrink **评估**线设为 **26 MiB**；24–25 MiB 不普通回收。`zeroIdle` 持续空载 10 秒的 one-shot 和 `quiet` 的 below-resume 路径保留 **23 MiB 生命周期例外**；quiet 仍不能在 zeroIdle 10 秒前抢走 episode。**30 MiB Armed、35 MiB 危急退出、40 MiB 危机触发、40 MiB GOMEMLIMIT、512 KiB 收益 floor、30 秒低收益冷却均不变**；50 MiB 项目预算不变。达到线仅代表具备评估资格，不是强制执行。锚点：`6bf29adc2e`、[policy.go](../../service/oomkiller/policy.go)、[timer.go](../../service/oomkiller/timer.go) 的 `belowOrdinaryOpportunity` / `zeroIdleOpportunityLocked` / `quietOpportunityLocked`。
- **评估/执行权限同一张表。** planner 与 executor 的 pre-effect/final 检查都使用 `memoryDirectorStatePermits` / `MemoryDirectorKindPermitted`。**DNS 缓存 trim 与 TUN 池 trim：Armed 或 sustained Triggered 可评估/执行**（Normal 29 MiB 不 offer、不调用 owner）；**Flow retire、carrier retire、network reset、runtime GC 仍 Critical-only**；**Normal 26–29 MiB 只有 ordinary**。Armed 不枚举 Flow；详细观测与 receipt settlement 也按该权限裁剪，不能因开权限重新全扫。
- **DNS Armed 许可到 owner。** `dns.Router.TrimMemoryCacheWithPermit` 接受 Armed/Critical（restore 仍要求 below-Critical），保留 policy/network generation、permit version、撤销和前代拒绝；只有回落到 **Normal（<30 MiB）** 才恢复已降低的 DNS 预算，Triggered→Armed **不 restore**。见 [memory_director_wiring.go](../../service/oomkiller/memory_director_wiring.go)、[dns/router.go](../../dns/router.go)、[adapter/cache_memory.go](../../adapter/cache_memory.go)。
- **TUN Armed 仅明确空闲，Critical 保持强动作。** Armed 的候选估计只算 **`ReadSlotBytes + SlabsCached*32KiB`**，明确排除 `HandedReadBytes`（已交给引擎、可能处于 burst 中的在用读缓冲）；原 Critical 路径仍保留含 handed 的完整逻辑估算。Armed 携带 Armed permit，**不设/不携带 `FreezeReadGrowth`**；Critical trim 才可冻结新读增长，离开 Triggered/停止/换代按 generation 释放。Triggered→Armed 时旧 Critical permit 在 executor pre-effect/final 的 level 与当前状态复核中拒绝，不得借用旧权限执行 freeze。owner safe-point、单 executor、撤销/代际和老窗封闭语义保留；**不新增 manager、executor 或压力状态机**。见 [memory_director_tun.go](../../service/oomkiller/memory_director_tun.go)、[memory_director.go](../../service/oomkiller/memory_director.go)。

## 2. 公平性、详细观测与供给原因

- **门槛分开。** Director gate 只读独立的 crisis cooldown，legacy idle low-yield 的 30 秒续期不再挡住 Director 的 DNS/TUN/Flow候选；危机完成后的安全冷却仍有效。Flow copy owner/disposal 未归还时只暂扣 Flow 候选，DNS/TUN 可在同一等待期继续；`CandidatesIncomplete` 防止 planner 把“本轮未采样”当成对象退出。显式 low-yield/exhausted 等 planner 拒绝仍有效，不得靠 pending 证据绕过。详见 [memory_director_wiring.go](../../service/oomkiller/memory_director_wiring.go) 的 gate/offer 分支和 [memory_director.go](../../service/oomkiller/memory_director.go) 的退役逻辑。
- **按需看详情。** `memoryDirectorDetailNeeds` 先只读便宜状态。Armed 只采 DNS/TUN（不枚举 Flow）；pending ordinary 不扫 DNS/Flow/TUN 全部账本，只保留所需的 DNS generation 检查；Normal 26–29MiB 只有 ordinary，不扫 owner 详情；Triggered 才按 receipt/pending/gate 采 Flow 等。`detailsSampled=false` 不输出“没有候选”，也不把未测当 0。`4d0fd0bba4`、`79db4ca36b`、`dd739a4be0`、`6bf29adc2e` 是这条链的主要修正。
- **能解释没有动作。** `MemoryDiagnosticOffer.Supplies[]` 按 provider 给出 wired/offered/observed/reason，并把未接线、owner 不可用、空账、观察无效、代际不匹配、无空闲容量、等待中的门等分开；这是加性诊断，不改变选择策略。普通/危急压力门槛、Flow 等待与未采样原因也可由 offer/gate 事件重建。参见 [memory_diagnostics.go](../../service/oomkiller/memory_diagnostics.go)。

### 2A. P1 普通机会证据：已修与明确边界（`cc80`、`7650`、`6d5e`）

- **保留未被消费的机会。** `directorOrdinaryOpportunityLocked` 先用同一个 helper 更新 legacy 观测基线，再把可接受的 drop/shrink 保留为 pending；gate 关闭/等待、queue/inflight busy 或独立 DNS/TUN/Flow 被选中时不再把机会丢掉。独立动作结束后由下一次有效 poll 继续判断；新 drop 替换旧 pending。显式 planner 拒绝（low-yield 冷却/耗尽、stale generation、shared-group 等）仍阻断并清除 pending，**不绕过原有低收益/失败手段**；`eligible-not-selected` 仅表示被更优独立候选排在前面，不得误清。
- **失效范围。** 有效回升（footprint ≥512 KiB 或连接/协程有意义上升）、`belowOrdinaryOpportunity`/低于 resume、`zeroIdleActive`、legacy idle cooldown、release interval 未到、crisis/pressure/postclose 进行中或 stop、generation/policy/budget 变化会清 pending。危机完成后的成对 crisis cooldown 可由 gate 继续约束；危机路径执行时需清既有 pending。own ordinary 排队/在飞时也不得将自己的 release 当成新 drop；`6d5e8671b3` 的 `TestDirectorOrdinaryOwnInFlightDropDoesNotRequeuePending` 固定“一个 ordinary pass 不会连锁成两个”。
- **只有选中才消费，不重复。** `ordinary-layered-reclaim` 被 planner 选中后即清 pending 并盖 `lastRelease`；未选中继续保留、成功 receipt 不再把同一 drop 重放。`7650e9edcd` 修复 `eligible-not-selected` 误清与排序丢失；delta7 在 cc80 上验证 12/12 opportunity tests（含 race）和真实 poll 红绿；`6d5e8671b3` 补自身动作反例。未新增 goroutine、队列或 manager，均为 O(1) 状态。
- **残余说明。** pending 没有墙钟 TTL，靠上述条件/身份/上升/重置失效，这是设计选择，未观察到错误重放；证据字段仍不向诊断暴露 pending 明细，属于可观测性边界而非本次阻断。旧复审报告中的“Director 执行前丢失 drop”已不再是当前候选行为。

## 3. DNS 量子与延迟增长

- **DNS trim 不再做几何细碎动作。** 旧实现沿 Triggered 带 `used/2` 几何半量，可在约 351 ms 做四次小回收。当前以 **512 KiB**（现有 `defaultIdleBenefitFloor`）为最小有效量子：超触发线时 `quantum=max(excess,512KiB)`；Triggered 带内取 `max(ceil(used/2),512KiB)`，小于一个量子的账本整数取走（整账本 ≤512 KiB 清空，否则降到 `used−512KiB`）。成功后仍可由新证据续步；**只有压力回落到 Normal（<30 MiB）才恢复 DNS 预算**，Triggered→Armed 不恢复。`16569a6168`、`ed87c4e940`、`6bf29adc2e` 及 `dd739a4be0` 为相关修正/归一。见 [memory_director_wiring.go](../../service/oomkiller/memory_director_wiring.go) 的 `memoryDirectorDNSCacheOffer` / `memoryDirectorDNSCacheCandidate` 与 [dns/cache_shrink.go](../../dns/cache_shrink.go)。
- **延迟需求经同一压力门恢复。** 被构建门在 Critical 合法延后的 provider / rule-set 更新，离开压力后使用有界短退避重试，仍过 BuildGate、保留旧版本，不等到最小 1 小时更新周期；URLTest 的 PostStart 首轮自动测速服从同一 Critical 门，只有手动或显式 force 可绕过；受压力延迟的出站扩容 trigger/sweep 共用一个阈值。见 [provider/remote/remote.go](../../provider/remote/remote.go)、[route/rule/rule_set_updater.go](../../route/rule/rule_set_updater.go)、[protocol/group/urltest.go](../../protocol/group/urltest.go)、[adapter/outbound/reclaim.go](../../adapter/outbound/reclaim.go)。锚点：`16e1debc70`、`2b66194f71`、[deferred_retry.go](../../common/resourceguard/deferred_retry.go)。

## 4. TUN 生命周期与高压读增长

- **终态可结算。** sing-tun 的 TUN memory-control 对已接受但引擎已退出的 trim 返回终态 `engine-exited`/`stack-closed` 回执；退出后的引擎拒绝新指令；发现 multi-queue 时撤销预启动 gate；回执历史只留最近 64 条。主仓适配器与 Director 消费这些终态，不再把已退出当等待中。见 [adapter/tun_memory_owner.go](../../adapter/tun_memory_owner.go) 与 [memory_director_tun.go](../../service/oomkiller/memory_director_tun.go)；依赖 `ce19ae3`。
- **trim 后不旧窗复涨。** 缩到 floor 时同一安全点清空旧 `readWindowFrames`/settle 状态，此后只由新到帧重新长窗；不再无新流量就重建槽位。见 `sing-tun@9b2d941`，主仓 pin 与回归见 [child-repositories.md](child-repositories.md)。
- **Armed 与 Critical 的权限分层（048）。** Armed 仅估算明确空闲 `ReadSlotBytes + SlabsCached*32KiB`，不含 `HandedReadBytes` 与在用缓冲；无 `FreezeReadGrowth`。即使 owner 在 Armed safe point 执行既有 release，也不得被描述成关闭在用流或丢弃已读包。Critical 仍用完整 logical estimate，并在同一指令携带 freeze；transition 后的旧 Critical permit 不得在 Armed 执行 freeze。TUN 的 limit/slots/slabs 始终是逻辑容量，`PagesReturnedKnown=false` 仍是 OS 页未知，不是 RSS 回收实测；压力期冻结读增长的吞吐取舍仍存在。

## 5. Flow、共享载体与引用图

- **只清可证明的旧记录。** failed-flow attempt 仅在完整候选快照确认该 one-shot flow 不再提供时剪除；候选门未开或 Flow 未采样的暂时缺席仍保留失败、退避与超时。共享载体的旧代 block：同 owner 有更新代、无同组活流且无未决归还时可清；有活 sibling/未决归还仍保留。缺少 owner 证据时最多保留两个既有 Flow 归还超时窗（共 60 秒），不把未见当成退出。见 [memory_director.go](../../service/oomkiller/memory_director.go) 的 attempt/carrier cleanup 段；锚点 `3be80e8a4a`、`82bbbf47a2`、`6992db4164`。
- **引用与关闭。** runtime `domain_resolver` 优先于静态配置；provider 出站和托管 HTTP client 的真实 DNS transport 纳入引用图，避免在用的 DNS 池被误判未引用后重建。`ConnectionManager.Close` 等 `waitForDisposals` 同时确认 disposal worker 已退出，不能先返回再改状态。见 [route/reference.go](../../route/reference.go)、[common/httpclient/manager.go](../../common/httpclient/manager.go)、[route/conn_reclaim.go](../../route/conn_reclaim.go)；锚点 `08ae079319`、`48df1bd818`。
- **真实复制容量只测一个可选缝。** sing `696f5d21c77e` 的 `BufferObserver` 默认 nil，只在显式 opt-in 的 userspace stream read buffer 于 `Buffer.Release` 最终成功归还时，回报 request 与真实 `cap(data)`，按网络 generation 分桶；writer 持有时不算归还，旧代晚归还不扣新代。观测只随当前有效 Power Report 开启，停录关闭新流资格但不破坏已借出缓冲的结算。**不覆盖** kernel splice/direct、packet copy、cached first payload、writer 私有缓冲和 `sync.Pool` 留存；这些仍 unknown。见 [adapter/memory_diagnostics.go](../../adapter/memory_diagnostics.go)、[route/memory_diagnostics.go](../../route/memory_diagnostics.go)、[route/copy_capacity.go](../../route/copy_capacity.go)；相关测试 `TestConnectionCopyCapacity*` 与 `TestConnectionCopyCapacityOldGenerationLateReleaseDoesNotDebitNew`。

## 6. 可复核边界与验证

- **证据等级。** 主仓和依赖的锚点是 `VERIFIED_SOURCE` / `VERIFIED_GIT`；host 回归为 `VERIFIED_UNIT` 记录。delta7（cc80）独立复验：gate 关闭分支 10 项 0 alloc/0 B、diagnostics-on golden 文本/顺序不变；真实 no-observer poll 仍有 **3 alloc/312 B**（planner 的 clone 与 Normal Stop reason 文本），不是全路径零分配。delta6 的 17/17 `TestDirectorOrdinary` 与 race 17/17 继续为早期证据；policy `RETURN.md` 记录 `go test ./service/oomkiller -count=1` exit 0（213.547s）、`go test ./dns -count=1` exit 0、定向 race exit 0 和 full policy tests。**没有 `VERIFIED_CI` 的最终候选结论，也没有设备证据**；delta8/最终候选验证应在其产出后追加为本页依据，不得把本页 host 范围当发布签收。
- **保留的边界。** `zeroIdle`/`quiet` 是 23 MiB 生命周期例外；未接线/非 NE 路径仍 legacy。没有 Go per-owner heap 或 Swift/Cronet 原生堆归因；DNS 字节是 owner ledger 估算，Flow retire 是对象回收，TUN 是逻辑容量，不能用 `creditedBytes` 相加当物理退页；carrier block 在无 owner 证据下有窗口上限，其他活跃 attempt/block 仍无全局硬上限。iPhone 真机上的压力、DNS Armed 许可、TUN Armed/Critical 切换、恢复代价与长时间 footprint 仍 `BLOCKED_DEVICE`（DEVICE-01）；26 MiB 是用户裁决的初始门槛，未见真机收益证明。
- **重跑入口。** 源码定向：`go test ./service/oomkiller ./dns ./adapter ./route ./common/httpclient ./common/resourceguard ./common/uploadbudget ./provider/remote ./protocol/group ./route/rule ./transport/v2rayxhttp -count=1`（按最终发布树和适用 tags）；高风险组另用 `-race`，不要把局部 host PASS 写成真机/最终 CI PASS。历史对照：[v0.1.68 专题](chain-and-memory-0168.md) 与 [Power Report 诊断专题](power-report-diagnostics-0169.md)。
