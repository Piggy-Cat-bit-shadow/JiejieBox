# 链式代理与内存回收（v0.1.68）

本页以 `d684aa66b436b0537abc4add23edcf69c2b2e425` 为准。版本变化与发布状态见 [v0.1.68](../releases/v0.1.68.md)。两项改造都涉及资源的使用期限。链式拨号要保留仍在使用的旧节点，内存回收要等持有者确认资源已归还。

> **后续变化（未发布候选）：** v0.1.69 在 `04831755a9` 的回收决策权、26 MiB/Armed 策略、DNS 量子、TUN 生命周期、Flow/carrier、copy capacity 与报告诊断变化见 [内存回收闭环](memory-reclaim-closed-loop-0169.md) 和 [Power Report 与内存诊断](power-report-diagnostics-0169.md)。本页继续固定描述 v0.1.68，不替换其历史证据，也不把候选写成已发布。

## 一次 SOCKS5 UDP 关联如何选路

SOCKS5 的 UDP ASSOCIATE 用 TCP 建立控制连接，随后另行拨号到 UDP 中继。若两次穿过负载均衡组时分别选出不同成员，控制连接即使正常，数据报也可能无法往返。

- [association.go](../../common/dialer/association.go) 在最外层建立 `AssociationScope`。嵌套关联继承该范围。每层组只做一次选择，保留出站对象及其租约。同名节点更新后仍能区分新旧对象。并发等待者可单独取消等待。普通独立拨号仍按各自策略选择。
- [策略组回归](../../protocol/group/association_scope_test.go) 覆盖 selector、URLTest、loadbalance。选中成员只支持 TCP 时，UDP 阶段明确失败。切组若实际中断已建连接，整个建立过程失效，已拨出的连接关闭。若原连接保留，沿原成员完成。依赖 sing 的 `d6155e6`、`c6bc970` 把范围延续到关联关闭并保留中断原因。
- [中继地址](../../protocol/socks/udp_associate_relay.go) 处理服务器返回的 BND.ADDR。域名沿上游拨号器的 detour、解析器和双栈策略处理。未指定地址沿用配置中的服务器地址与返回端口。明确给出的地址照用。
- [数据报目标](../../protocol/socks/owned_packet_conn.go) 在声明本地解析归属时逐包处理。首目标复用建连选出的地址，后续域名分别解析，失败的包不交给对端解析。写入、批量和编码路径共用这个约束。回包按完整地址与端口归属；同一端点有不同原始目标时保留数值地址。映射表有界，淘汰只影响名称还原。
- [路由交接](../../route/packet_original_destination.go) 保留规则实际批准的地址和应用原始目标。前者决定发往哪里，后者用于回包还原。拒绝写入时归还缓冲区。覆盖 [SOCKS 报文](../../protocol/socks/chain_audit_wire_test.go)、[UoT](../../protocol/socks/chain_audit_uot_test.go) 和 [FakeIP 回包](../../route/fakeip_guard_attribution_e2e_test.go)。

## 订阅部分生效后如何恢复

[节点更新](../../adapter/provider/update.go) 按依赖顺序处理。发布对象的代次与配置记录分开。节点配置相同但它依赖的对象换代时，仍需重新构造。三跳链中间节点重建失败时，旧节点及其上游引用继续有效。下次应用同一文档也会重试，成功后向下游传播。节点发布与策略组接收分别结算，旧对象在组更新完成并释放引用后回收。

[远程 Provider](../../provider/remote/remote.go) 将未完整应用的状态保留到下次刷新。此时忽略旧 ETag，无条件获取最新正文。服务端回滚、仍返回旧标记或异常返回 304 时，均不能把未完成的更新结算为成功。重启后只有能证明正文与校验标记配对时才继续条件请求。并发刷新会得到正在更新的错误。详见 [三跳重建](../../adapter/provider/dependent_generation_test.go)、[条件请求](../../provider/remote/dependency_refresh_test.go) 和 [重启恢复](../../provider/remote/restart_recovery_test.go)。

## 内存压力、回收与复测

- [压力策略](../../service/oomkiller/policy.go) 将 iOS Network Extension 的进程水位与 Go 软限制分开。23 MiB 为常规整理门槛，30 MiB 预警，40 MiB 触发危急处理。危急状态在 35 MiB 仍保持，低于 35 MiB 撤销尚未执行的重置。40 → 31 → 29 MiB 依次为危急、预警、正常。50 MiB 为项目预算，40 MiB 为 Go 软限制。其他平台的显式内存上限不套用这组常量。
- [预算授权](../../common/resourceguard/authority.go) 与 [回收决策](../../service/oomkiller/memory_director.go) 分开。前者管理建连、缓冲增长等准入，后者根据实际可回收对象、成本、共享关系和历史结果选择动作。预警允许轻量整理，活跃流退役、运行时强制回收等要求危急权限。每次只提交一个动作，持有者在执行边界重新检查许可。停止或换代时撤销尚未认领的许可，已认领的工作按结果结算。
- [调度接线](../../service/oomkiller/memory_director_wiring.go) 只接受危急处理完成后发起的有效采样。较触发基线或上一次有效采样增加至少 512 KiB 才能提前重新评估。等待释放间隔或执行器时保留证据。实际尝试、决策超时或离开危急状态后按对应规则消费或清除。低收益对象不会凭同一份证据不断重试。对活跃流的下一次退役需等上次关闭结算及后续有效采样。
- [DNS 缓存](../../dns/cache_shrink.go) 缩减与恢复都受许可控制。单个运行中的 Go TUN 引擎通过 [TUN 接口](../../protocol/tun/memory_control.go) 限制读池扩张并在安全点缩减闲置容量。超时不等于独占操作已经完成。等待回执可让出执行器，迟到结果不能覆盖新实例。
- [Apple 策略](../../service/oomkiller/memory_director_apple_policy.go) 单独管理 Swift PacketFlow 的待入核队列。预警 1,024 包 / 4 MiB，危急 64 包 / 256 KiB，持续压力下仍保留读取进展。恢复用更新版本解除限额，停止时退役实例。Swift 队列与 Go TUN 读池分别核算。
- [普通 Box 空闲整理](../../box_idle_maintenance.go) 每分钟查看连接活动，只有新证据才遍历。零收益退避 10、20、40、60 分钟，实际释放后重置。已有自动管理服务、iOS 和 Android 不安装此定时器。此路径仅整理可释放的空闲对象，不强制 GC、不重置网络。iOS 持续空连接的 10 秒判定在 [timer.go](../../service/oomkiller/timer.go)，两种触发条件分开。

## 复核入口与边界

- [空闲时序](../../service/oomkiller/zero_idle_test.go)、[危急退出](../../service/oomkiller/crisis_exit_policy_test.go)、[快速反弹](../../service/oomkiller/memory_director_rebound_latch_test.go)、[流回收](../../service/oomkiller/memory_director_flow_return_test.go)、[普通 Box](../../box_idle_maintenance_test.go) 分别覆盖不同路径。
- 主仓可按包复查 `go test ./protocol/socks ./protocol/group ./adapter/provider ./provider/remote ./service/oomkiller`。路由与 Box 分别用 `go test ./route -run TestFakeIPReturnMapping` 和 `go test . -run TestRealBoxAutomaticIdleMaintenance`。在相应发布树、依赖与构建档位下执行。
- 专项记录覆盖源码、宿主回归和构建。逻辑容量变化、Go 堆释放与设备进程占用分开观察。iPhone 长时间高压、恢复代价、真实蜂窝切换和外部订阅环境仍需实机验证。
