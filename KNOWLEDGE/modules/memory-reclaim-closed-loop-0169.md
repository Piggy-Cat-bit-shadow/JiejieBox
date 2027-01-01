# v0.1.69 内存回收闭环（内存 / OOMKiller）

## 0.1.74 当前会话修复

Go 水位、独立100ms sampler、回收/终态权限均不变。Apple 取消跨启动持久授权与恢复 token，当前会话结束后普通连接重新启用完整保护；旧 start/stop/cancel 按会话及资源生命周期隔离。见[当前会话机制](ios-memory-fuse-session-0174.md)，下方 0.1.73 记录保留历史语境。

## 0.1.73 后续策略

绑定有效 reporter 的 iOS NE 使用 33/38/42/47 MiB 水位、空载30s一次整理、普通10s间隔/60s低收益冷却/2MiB GC 门槛、独立100ms硬熔断检查。旧嵌入方与其他策略沿用原闭环。终态撤销资源许可，停止后续清理与诊断；Swift 持久启动授权的发布后缺陷与详细机制见[专项](ios-memory-fuse-0173.md)。下文固定 v0.1.69 行为。

## 后续正式版（0.1.70–0.1.72）

[0.1.70](../releases/v0.1.70.md) 把诊断开销与普通回收选择解耦：Apple 默认堆采样和常规检查退避，异常前历史及紧急复测见[诊断模块](power-report-diagnostics-0170.md)。[0.1.71](../releases/v0.1.71.md) 进一步处理重型端点准入、迟到创建、主动 Flow 退役节奏及 detour 拨号器销毁；M16 race RSS 和 M05 无节流突发尚未通过完整验证。[0.1.72](../releases/v0.1.72.md) 的[平台能力与同步 FFI 专项](../reports/2027-01-01-ios-memory-ffi.md) 消除无效进程查询的错误循环，并单独修复正常/异常回调的跨语言临时对象寿命；不能据此推定真机长期内存净收益。原 0.1.69 的策略签收范围仍按下文。

> **正式发布树：`v0.1.69` annotated `80d8d37b400297fea35cf8a34c52bad6a4c5c1a0` → `959b88c72ecbc365877634f12bf710e65a4db75d`，2026-12-26T01:16:19Z 公开。** 本页描述该 tag 树，运行时以 r8 签收的 `fb760e7bef6c57f1be7369a755c7eddb60481d6d` 为最后运行时代码锚点；之后到 M 的提交仅发布输入/证据接线，不算运行时变化。比较起点为 `v0.1.68^{}` = `d684aa66b436b0537abc4add23edcf69c2b2e425`。
>
> **审阅状态（2026-12-26）：** 用户最终审核为**架构方向通过、工程实现有条件通过**；r7 的实测授权/Armed DNS 阻断经 `dfad28dcf7`、`fb760e7bef` 修复，r8 在 `fb760e7be` 签收 runtime 与方案；r10 签收最终发布接线 M。P0/P1 与策略修复已在最终树，**不等于设备内存收益或长期稳定已证**。证据：`POLICY/RETURN.md`、`memory-verify/RETURN-delta7.md` 至 `RETURN-delta11.md`、`REVIEW/adversarial-review-cc80/FINDINGS.md`、Codex r8/r10 回执。

## 0. 最终验收原则

1. **决策权移交必须伴随结果责任移交。** Director 对普通分层回收不仅要“产出一个 Action”，还要对机会是否被有效处置、失败后是否换手段、收益不足是否升级、完成后是否继续、压力解除是否正确恢复负责。共用执行结果、统一 ActionID、区分无层执行与低收益是基础；不能把传统回收包成 Action 就称为移交。
2. **危机越权保留，事后归还控制权。** 危机路径可以不等 Director 复杂决策直接执行；完成后必须把资源变化、预算变化、未完成义务和下一步仍需处理的问题交还 Director，旧状态失效，由 Director 在新状态下重新接管。保留紧急权限不是豁免归还和重新评估；验收重点是接管/归还边界，不是把危机改慢。
3. **子系统是资源管理第一责任人。** 子系统应避免不必要创建并承担正常生命周期释放，Resource Owner 提供可回收信息，MemoryDirector 做跨系统调度，ResourceGuard/其它机制负责全局增长限制，危机路径负责紧急保全，各管理机制对自身开销负责。中央系统处理局部无法独立解决的问题，不替局部持续善后；不能因为有了 Director 而忽略 owner 的创建/释放/记账义务。
4. **架构合理性与实际回收效果分开报告。** 架构合理性、权责一致性、实现完整性、运行效率、内存收益、长期稳定性分别验收。v0.1.69 的架构方向认可、P0/P1 的 source/host 修复证据、静态测试和实现“有条件通过”**不等于** v0.1.69 会明显降低内存；允许报告让后续定位更容易，不能拿它掩盖运行效果未验证。

## 1. 本版把什么权力交给 Director

**旧行为（v0.1.68）**：Network Extension 持续 Triggered 的 drop/shrink 机会由 `adaptiveTimer` 的 legacy ordinary 路径直接提交；Director 主要选择 DNS、Flow、TUN 等候选。**新行为（v0.1.69）**：在 `policyModeNetworkExtension` 且 Director 已配置时，poll 把同一份 drop/shrink 证据转成 `ordinary-layered-reclaim` 候选，由 planner 在 Normal、Armed、Triggered 下选择；选中后仍进入唯一 `reclaimLoop`、同一 `reclaimClaim` 和唯一 `runIdleReclaimLocked` 分层实现。不是第二个 worker、队列或 GC 引擎。源码：[timer.go](../../service/oomkiller/timer.go)、[memory_director_ordinary.go](../../service/oomkiller/memory_director_ordinary.go)、[memory_director_wiring.go](../../service/oomkiller/memory_director_wiring.go)。提交锚点：`ed87c4e940`、`97c2282cbd`。

**仍然保留的旧路径**：`zeroIdle` 和 `quiet` 未转给 Director，仍按原 one-shot / 旧执行路径（生命线见 §1A）；非 Network Extension、未配置或未接线的实例仍走 legacy ordinary。危机、显式 post-close、共享 claim 争用仍先于普通回收；不能把“Director 接管 ordinary”写成全部回收已集中决策。`MemoryDirectorPermissionTable` 中 ordinary 是唯一允许 Normal 的 kind；DNS/TUN 为 Armed 起，其余破坏性 kind 仍 Critical。

**一次动作只有一份结果**：Director-selected ordinary 通过 `layeredReclaimResult` 复用执行器的同一 action ID、before/after、stage、低收益与 GC 结果；包装层不再测第二次 footprint。[memory_director_ordinary.go](../../service/oomkiller/memory_director_ordinary.go) 明确 `ProgressObserved = LayerRan && Measured && !LowYield`，`OwnerCalled = LayerRan`；实际未进入任何层时结果为 `no-layer` 且不调用 owner。`3ac835ce87` 修复了“过程自然下降但未执行任何层”被算作 progress、清掉退避或消耗危机的反例。无层/缺测/迟到回执不扣低收益额度、不增加 `creditedBytes`；`ActualReleasedBytes` 对 composite ordinary 恒为 0，之后的有效 footprint 差值仅是 L4 retest，不是 owner 字节信用。

### 1A. 最终阈值、预测授权与 Armed 权限

- **阈值不全局替换 23 MiB。** 仅 canonical iOS NE ladder（`policyMode==NetworkExtension && limitThresholds.resume==23 MiB`）把 ordinary drop/shrink **评估**线设为 **26 MiB**；24–25 MiB 不普通回收。`zeroIdle` 持续空载 10 秒的 one-shot 和 `quiet` 的 below-resume 路径保留 **23 MiB 生命周期例外**；quiet 仍不能在 zeroIdle 10 秒前抢走 episode。**30 MiB Armed、35 MiB 危急退出、40 MiB 危急触发、40 MiB GOMEMLIMIT、512 KiB 收益 floor、30 秒低收益冷却均不变**；50 MiB 项目预算不变。达到线仅代表具备评估资格，不是强制执行。锚点：`6bf29adc2e`、[policy.go](../../service/oomkiller/policy.go)、[timer.go](../../service/oomkiller/timer.go) 的 `belowOrdinaryOpportunity` / `zeroIdleOpportunityLocked` / `quietOpportunityLocked`。
- **预测只作预警/非破坏性保护，实测才授权破坏动作。** 增长率预测可把 effective warning/admission 升到 Triggered，但 `pressureAuthorizationStateLocked` 在实测触发债务未还时返回实测 band（如 38 MiB 仍是 Armed）。**38/39 MiB、缺测或系统压力通知不能授权网络重置或主动 Flow 退役**；这些破坏性动作首次授权须有新鲜有效样本 ≥40 MiB 的真实触发。实测触发后同一 episode 只执行一次危机，35 MiB 滞回保持（35/39 仍 Triggered），34 MiB 退出至 Armed；危机后 Director 可按已授权 Critical 权限重新接管 Flow/恢复。Armed 下在 38 MiB 仍可用安全 DNS/TUN 候选（TUN 无 freeze），不枚举/退役 Flow。Guard forecast 只做 warning/admission，Critical early idle-owner shed 一次性执行；不保留悬空 deferred cover；实测授权 crisis 的 cover `Finish(true/false)` 一次清账。锚点：`8a80f3c718`、`dfad28dcf7`、`fb760e7bef`；见 `memory_reclaim_rate_authorization_test.go` 与 `RETURN-delta10.md`/`RETURN-delta11.md`。
- **评估/执行权限同一张表。** planner 与 executor 的 pre-effect/final 检查都使用 `memoryDirectorStatePermits` / `MemoryDirectorKindPermitted`；TUN/Flow 等执行前与 owner 锁内又读取 `pressureAuthorizationStateLocked`，不会用 forecast 的 Triggered 借出 Critical 权限。**DNS 缓存 trim 与 TUN 池 trim：Armed 或 sustained Triggered 可评估/执行**（Normal 29 MiB 不 offer、不调用 owner）；**Flow retire、carrier retire、network reset、runtime GC 仍 Critical-only**；**Normal 26–29 MiB 只有 ordinary**。Armed 不枚举 Flow；详细观测与 receipt settlement 也按该权限裁剪。
- **DNS Armed 许可到 owner 且有界。** `dns.Router.TrimMemoryCacheWithPermit` 接受 Armed/Critical（restore 仍要求 below-Critical），保留 policy/network generation、permit version、撤销和前代拒绝；只有回落到 **Normal（<30 MiB）** 才恢复已降低的 DNS 预算，Triggered→Armed **不 restore**。Armed 的成功/部分释放续作仍受现有 **5 秒 SuccessCooldown** 约束，且至少保留 **512 KiB** 缓存：`UsedBytes<=512KiB` 不再出候选，target 不得低于 512 KiB，稳定 31 MiB 连缩到保留量即停（例如 4 次后 Limit 524,288 B、8 条、命中仍不打上游）；**Critical 保留即时正向续作至原目标**（可至 0），Normal 恢复配置容量、写入和命中。锚点：`0122fbe23e`、[memory_director.go](../../service/oomkiller/memory_director.go)、[memory_director_wiring.go](../../service/oomkiller/memory_director_wiring.go)、[memory_director_dns_armed_reserve_test.go](../../service/oomkiller/memory_director_dns_armed_reserve_test.go)。
- **TUN Armed 仅明确空闲，Critical 保持强动作。** Armed 的候选估计只算 **`ReadSlotBytes + SlabsCached*32KiB`**，明确排除 `HandedReadBytes`（已交给引擎、可能处于 burst 中的在用读缓冲）；原 Critical 路径仍保留含 handed 的完整逻辑估算。Armed 携带 Armed permit，**不设/不携带 `FreezeReadGrowth`**；Critical trim 才可冻结新读增长，离开 Triggered/停止/换代按 generation 释放。Triggered→Armed 时旧 Critical permit 在 executor pre-effect/final 的 level 与当前状态复核中拒绝，不得借用旧权限执行 freeze；TUN 的新 Armed permit 要等 `tunPermitReady` 后才能消费，避免拿旧冻结执行。owner safe-point、单 executor、撤销/代际和老窗封闭语义保留；**不新增 manager、executor 或压力状态机**。见 [memory_director_tun.go](../../service/oomkiller/memory_director_tun.go)、[memory_director.go](../../service/oomkiller/memory_director.go)。

## 2. 公平性、详细观测与供给原因

- **门槛分开。** Director gate 只读独立的 crisis cooldown，legacy idle low-yield 的 30 秒续期不再挡住 Director 的 DNS/TUN/Flow 候选；危机完成后的安全冷却仍有效。Flow copy owner/disposal 未归还时只暂扣 Flow 候选，DNS/TUN 可在同一等待期继续；`CandidatesIncomplete` 防止 planner 把“本轮未采样”当成对象退出。显式 low-yield/exhausted 等 planner 拒绝仍有效，不得靠 pending 证据绕过。详见 [memory_director_wiring.go](../../service/oomkiller/memory_director_wiring.go) 的 gate/offer 分支和 [memory_director.go](../../service/oomkiller/memory_director.go) 的退役逻辑。
- **按需看详情。** `memoryDirectorDetailNeeds` 先只读便宜状态并共用 poll 的 growth-rate predicate/interval 预测；真正的未授权 rate forecast 不是危机 edge，可做 Armed 安全 DNS/TUN 评估，但不枚举或退役 Flow，不花费用读取来授权破坏动作。Armed 只采 DNS/TUN；pending ordinary 不扫全部 owner，只保留所需 DNS generation 检查；Normal 26–29 MiB 只走 ordinary，不扫 owner 详情；只有 authorized Triggered 才采 Flow 等。`detailsSampled=false` 不输出“没有候选”，也不把未测当 0。`4d0fd0bba4`、`79db4ca36b`、`dd739a4be0`、`8a80f3c718`、`dfad28dcf7` 是这条链的修正。
- **能解释没有动作。** `MemoryDiagnosticOffer.Supplies[]` 按 provider 给出 wired/offered/observed/reason，并把未接线、owner 不可用、空账、观察无效、代际不匹配、无空闲容量、等待中的门等分开；这是加性诊断，不改变选择策略。普通/危急压力门槛、Flow 等待与未采样原因也可由 offer/gate 事件重建。参见 [memory_diagnostics.go](../../service/oomkiller/memory_diagnostics.go)。

### 2A. P1 普通机会证据：修复与边界（`cc80`、`7650`、`6d5e`）

- **保留未被消费的机会。** `directorOrdinaryOpportunityLocked` 先用同一个 helper 更新 legacy 观测基线，再把可接受的 drop/shrink 保留为 pending；gate 关闭/等待、queue/inflight busy 或独立 DNS/TUN/Flow 被选中时不再把机会丢掉。独立动作结束后由下一次有效 poll 继续判断；新 drop 替换旧 pending。显式 planner 拒绝（low-yield 冷却/耗尽、stale generation、shared-group 等）仍阻断并清除 pending，**不绕过原有低收益/失败手段**；`eligible-not-selected` 仅表示被更优独立候选排在前面，不得误清。
- **失效范围。** 有效回升（footprint ≥512 KiB 或连接/协程有意义上升）、`belowOrdinaryOpportunity`/低于 resume、`zeroIdleActive`、legacy idle cooldown、release interval 未到、crisis/pressure/postclose 进行中或 stop、generation/policy/budget 变化会清 pending。危机完成后的成对 crisis cooldown 由 gate 继续约束；危机路径执行时清既有 pending。own ordinary 排队/在飞时不以自己的 release 当新 drop；`6d5e8671b3` 的 `TestDirectorOrdinaryOwnInFlightDropDoesNotRequeuePending` 固定“一个 ordinary pass 不连锁成两个”。
- **只有选中才消费，不重复。** `ordinary-layered-reclaim` 被 planner 选中后即清 pending 并盖 `lastRelease`；未选中继续保留、成功 receipt 不再把同一 drop 重放。`7650e9edcd` 修复 `eligible-not-selected` 误清；delta7 在 cc80 上验证 12/12 opportunity tests（含 race）和真实 poll 红绿；`6d5e8671b3` 补自身动作反例；delta8 的 below-resume harness flake 于 b07a test-only 消噪，delta8/9/10/11 最终确认无功能回退。未新增 goroutine、队列或 manager，均为 O(1) 状态。
- **残余说明。** pending 没有墙钟 TTL，靠上述条件/身份/上升/重置失效，属设计选择；证据字段仍不向诊断暴露 pending 明细，属可观测性边界而非发布阻断。

## 3. DNS 量子与延迟增长

- **DNS trim 不再做几何细碎动作。** 旧实现沿 Triggered 带 `used/2` 几何半量，可在约 351 ms 做四次小回收。Armed 以 **512 KiB**（现有 `defaultIdleBenefitFloor`）为最小有效量子和最低保留容量：Used≤512 KiB 不出候选，target 不低于 512 KiB；超触发计算仍取 `max(ceil(used/2),512KiB)` 并夹到 reserve；Armed 续作受 5s SuccessCooldown，Critical 保留原来的即时续作/回收到 0 能力；Normal 才恢复完整预算。`16569a6168`、`ed87c4e940`、`6bf29adc2e`、`0122fbe23e`、`dd739a4be0` 为相关修正/归一。见 [memory_director_wiring.go](../../service/oomkiller/memory_director_wiring.go) 的 `memoryDirectorDNSCacheOfferAtLevel` / `memoryDirectorDNSCacheCandidate` 与 [dns/cache_shrink.go](../../dns/cache_shrink.go)。
- **延迟需求经同一压力门恢复。** 被构建门在 Critical 合法延后的 provider / rule-set 更新，离开压力后使用有界短退避重试，仍过 BuildGate、保留旧版本，不等到最小 1 小时更新周期；URLTest 的 PostStart 首轮自动测速服从同一 Critical 门，只有手动或显式 force 可绕过；受压力延迟的出站扩容 trigger/sweep 共用一个阈值。见 [provider/remote/remote.go](../../provider/remote/remote.go)、[route/rule/rule_set_updater.go](../../route/rule/rule_set_updater.go)、[protocol/group/urltest.go](../../protocol/group/urltest.go)、[adapter/outbound/reclaim.go](../../adapter/outbound/reclaim.go)。锚点：`16e1debc70`、`2b66194f71`、[deferred_retry.go](../../common/resourceguard/deferred_retry.go)。

## 4. TUN 生命周期与高压读增长

- **终态可结算。** sing-tun 的 TUN memory-control 对已接受但引擎已退出的 trim 返回终态 `engine-exited`/`stack-closed` 回执；退出后的引擎拒绝新指令；发现 multi-queue 时撤销预启动 gate；回执历史只留最近 64 条。主仓适配器与 Director 消费这些终态，不再把已退出当等待中。见 [adapter/tun_memory_owner.go](../../adapter/tun_memory_owner.go) 与 [memory_director_tun.go](../../service/oomkiller/memory_director_tun.go)；依赖 `ce19ae3`。
- **trim 后不旧窗复涨。** 缩到 floor 时同一安全点清空旧 `readWindowFrames`/settle 状态，此后只由新到帧重新长窗；不再无新流量就重建槽位。见 `sing-tun@9b2d941`，主仓 pin 与回归见 [child-repositories.md](child-repositories.md)。
- **Armed 与 Critical 的权限分层。** Armed 仅估算明确空闲 `ReadSlotBytes + SlabsCached*32KiB`，不含 `HandedReadBytes` 与在用缓冲；无 `FreezeReadGrowth`。即使 owner 在 Armed safe point 执行既有 release，也不得被描述成关闭在用流或丢弃已读包。Critical 仍用完整 logical estimate，并在同一指令携带 freeze；transition 后的旧 Critical permit 不得在 Armed 执行 freeze。TUN 的 limit/slots/slabs 始终是逻辑容量，`PagesReturnedKnown=false` 仍是 OS 页未知，不是 RSS 回收实测；压力期冻结读增长的吞吐取舍仍存在。

## 5. Flow、共享载体与引用图

- **Flow 退役节奏与 2 秒共享结算窗分开（15 秒校准，候选策略）。** `MemoryDirectorConfig.SettleWindow` 仍默认 2 秒，release-pending/page-pending 仍只开启原来那个所有 kind 共用的短结算窗，Normal 也仍即时清除它；不可把该默认或它的 `until` 改成 15 秒。新增的 `FlowRetireInterval`（默认 15 秒，`<=0` 归一为默认，正数可覆盖）只在 planner 实际应用了一次已接受的 `RetireFlow` 回执后起算：`Executed && ObjectRetired`，覆盖 copy owner 仍待归还的 release-pending 与 `WaitNone` 但 `ObjectRetired && !PagesReturnedKnown` 的 page-pending 两种形式；失败、抢占、取消、超时、低收益、重复/畸形/迟到或 stale 回执以及普通 observation 都不布防或续期。起算时间取回执的 `ReceivedAt`（接受时刻），仅无时间戳的旧/手写回执回退到应用它的 `obs.At`；时间只比较 `MemoryDirectorObs.At`，且 `obs.At >= acceptedAt+15s` 允许，早于则拒绝。共享 2 秒结算窗结束后，DNS、TUN、普通分层等非 Flow 候选可继续正常选取；仅 `RetireFlow` 候选被 `flow-retire-cadence` 明确排除（无可用候选时给出带截止时间的 Wait，而非假 Stop）。此 hold 独立于单一 `p.settle`，不被后续 DNS/TUN 结算覆盖，跨 Normal 下落/重入与无关 generation/policy/budget 变化保留，防借压力抖动绕过；Normal/Armed 仍由原权限表禁止 Flow。它只定义共享观察时钟上的最小间隔（15 秒），`WaitUntil` 是诊断，不是新增 timer/唤醒或“恰好 15.000 秒执行”的保证；轮询 2→4→8 秒阶梯、100ms 紧急响应、压力阈值、GC、授权/许可、Flow return/retest 门、退避和退场账本均不变。host 伪时钟回归覆盖两种接受回执、2 秒/14.999 秒/15 秒边界、延迟消费回执、重复/迟到/取消/失败/低收益/超时，以及提前完成 return+retest 或 return 超过 15 秒仍由原 return 门优先；这是策略校准，未作真机内存或干预次数实测。
- **只清可证明的旧记录。** failed-flow attempt 仅在完整候选快照确认该 one-shot flow 不再提供时剪除；候选门未开或 Flow 未采样的暂时缺席仍保留失败、退避与超时。共享载体的旧代 block：同 owner 有更新代、无同组活流且无未决归还时可清；有活 sibling/未决归还仍保留。缺少 owner 证据时最多保留两个既有 Flow 归还超时窗（共 60 秒），不把未见当成退出。见 [memory_director.go](../../service/oomkiller/memory_director.go) 的 attempt/carrier cleanup 段；锚点 `3be80e8a4a`、`82bbbf47a2`、`6992db4164`。
- **引用与关闭。** runtime `domain_resolver` 优先于静态配置；provider 出站和托管 HTTP client 的真实 DNS transport 纳入引用图，避免在用的 DNS 池被误判未引用后重建。`ConnectionManager.Close` 等 `waitForDisposals` 同时确认 disposal worker 已退出，不能先返回再改状态。见 [route/reference.go](../../route/reference.go)、[common/httpclient/manager.go](../../common/httpclient/manager.go)、[route/conn_reclaim.go](../../route/conn_reclaim.go)；锚点 `08ae079319`、`48df1bd818`。
- **真实复制容量只测一个可选缝。** sing `696f5d21c77e` 的 `BufferObserver` 默认 nil，只在显式 opt-in 的 userspace stream read buffer 于 `Buffer.Release` 最终成功归还时，回报 request 与真实 `cap(data)`，按网络 generation 分桶；writer 持有时不算归还，旧代晚归还不扣新代。观测只随当前有效 Power Report 开启，停录关闭新流资格但不破坏已借出缓冲的结算。**不覆盖** kernel splice/direct、packet copy、cached first payload、writer 私有缓冲和 `sync.Pool` 留存；这些仍 unknown。见 [adapter/memory_diagnostics.go](../../adapter/memory_diagnostics.go)、[route/memory_diagnostics.go](../../route/memory_diagnostics.go)、[route/copy_capacity.go](../../route/copy_capacity.go)；相关测试 `TestConnectionCopyCapacity*` 与 `TestConnectionCopyCapacityOldGenerationLateReleaseDoesNotDebitNew`。

## 6. 可复核边界与验证

- **证据等级。** 源码/依赖为 `VERIFIED_SOURCE` / `VERIFIED_GIT`；host 回归为 `VERIFIED_UNIT`。最终 `fb760e7b` 经 Codex r8 签收，`959b88c7` 由 r10 签收发布接线；`Kernel release` `51873321192` attempt 1 成功（2026-12-26），含 freeze、平台构建、stage 与 publish，已回读真实 tag/Release/附件。此前 delta7 的 gate off 分支 0 alloc/0 B、on 文本/顺序不变、no-observer poll 3 alloc/312B（planner clone/Stop reason）；delta10/11 验证实测授权/35 退出、Guard cover Finish、Armed DNS 5s+512KiB reserve；delta8 的旧 below-resume harness 噪声是 test-only 修复，不用它否定 P1 修复。完整对照见 `RETURN-delta8/9/10/11.md` 与 `RELEASE-GATE-r10-reply.md`。
- **保留的边界。** `zeroIdle`/`quiet` 是 23 MiB 生命周期例外；未接线/非 NE 路径仍 legacy。没有 Go per-owner heap 或 Swift/Cronet 原生堆归因；DNS 字节是 owner ledger 估算，Flow retire 是对象回收，TUN 是逻辑容量，不能用 `creditedBytes` 相加当物理退页；carrier block 在无 owner 证据下有窗口上限，其他活跃 attempt/block 仍无全局硬上限。iPhone 真机上的压力、DNS Armed 许可、TUN Armed/Critical 切换、恢复代价与长时间 footprint 仍 `BLOCKED_DEVICE`（DEVICE-01）；26 MiB 是用户裁决的初始门槛，未见真机收益证明；PowerReport Critical 只抑制 CPU profile/自动六 profile，不阻止周期采样，host 成本约 21µs/3.7KB/49 allocs（delta7）。
- **重跑入口。** 源码定向：`go test ./service/oomkiller ./dns ./adapter ./route ./common/httpclient ./common/resourceguard ./common/uploadbudget ./provider/remote ./protocol/group ./route/rule ./transport/v2rayxhttp -count=1`（最终 tag 与适用 tags）；高风险组另用 `-race`。历史对照：[v0.1.68 专题](chain-and-memory-0168.md) 与 [Power Report 诊断专题](power-report-diagnostics-0169.md)。
