# v0.1.73 iOS 内存熔断、回收权限与 Apple 通知

固定正式目标：内核 `4b06e6f173bc3d7e5c4864ed79894c707b5a61d5` / Apple `b081990eb08f934eb90b5fc0e0c6bcfc340fd7b4`。**后续：** v0.1.74 正式源码已移除跨启动启动阻断、恢复凭据及通知账本，并完善会话与清理隔离。当前机制见 [v0.1.74 会话级修复](ios-memory-fuse-session-0174.md)，真实设备升级与重连仍待实测。

本篇补充 [0.1.69 回收闭环](memory-reclaim-closed-loop-0169.md)、[0.1.70 采样与诊断](power-report-diagnostics-0170.md) 和 [FFI 平台契约](libbox-platform-contract.md)。发布后普通启动阻断是本版的已知缺陷，见 §6。

## 1. 策略与生效范围

| 操作 | 条件及行为 |
|---|---|
| 空载整理 | 33 MiB 且持续零连接 30 秒；每段满足条件的空载只执行一次，旧 legacy quiet 不绕过或消费 one-shot |
| Ordinary / Armed | 38 MiB；仍由回收机会、实际信号、预算与候选评估共同授权。普通间隔 10s、低收益冷却 60s、普通 GC benefit floor 2 MiB |
| Triggered | 42 MiB 有效读数触发压力回收，依据结果逐步加强；低于 38 MiB 退出。通知与实测的提交权限仍遵循原有治理 |
| Terminal | 有效进程 physical footprint ≥47 MiB；在所有压力状态可立即 claim，仅一次，读数无效时不触发 |
| 采样 | 独立 100ms 轻量 sampler，无完整 poll/Director/diagnostics。原 2/4/8s full poll 与 100ms urgent repoll 保持 |

GOGC100、GOMEMLIMIT40MiB、主动 Flow 退役15s 沿用。启用条件为 NE 策略、可选 reporter 存在且绑定已发布非零 generation、实际 capability 为 true。旧 embedder/非 iOS/无 reporter 继续使用既有水位与节奏。用户 JSON 无新增字段。

[实现](../../service/oomkiller/memory_fuse.go) 的 `iosMemoryFusePolicySnapshot` 用原子不可变快照同时提供水位、GC 门槛、ordinary interval、Director cooldown。队列或执行器中尚有旧策略工作时延后普通 policy transition；实时 terminal fence 不依赖该普通策略发布。定时器和采样 token 避免退役 timer 的迟到回调再次 claim。

## 2. 硬终态与资源所有权

`claimIOSMemoryFuseWithToken` 在 timer access 锁下核对 generation/capability、取样有效性、token、终态；置 `memoryFuseClaimed+reclaimStopped`，停止两个 timer，清除 cadence/pending/ordinary/post-close 状态。丢弃待执行请求时归还对应 token，撤销 Authority、DNS、Flow、TUN gate/permit 并取消 Guard delayed/deferred critical coverage。Authority 的 `StopWithoutSnapshot` 避免复制未被消费的 map 快照，停止语义与版本变更规则保留。释放锁后关闭执行器 stop 信号，并调用已捕获的 reporter/generation；不以等待尚未退出的执行器为终止前提。

回收路径通过终态 fence 拦住后续 idle、Director、crisis、pressure、badlinkname 清理、GC 与自动 reset diagnostics。有效的 footprint recheck 也能立即熔断；已经进入的 hook/读写正常完成、归还已有所有权，剩余动作不继续启动。记录中只有真实执行的 GC/cleanup 才计入 outcome。参见 [timer](../../service/oomkiller/timer.go)、[Guard](../../common/resourceguard/guard.go)、[Authority](../../common/resourceguard/authority.go)、[diagnostics](../../service/oomkiller/memory_diagnostics_wiring.go)。

## 3. Go / Swift 会话与上报

可选 reporter 由 [adapter](../../adapter/ios_memory_fuse.go)、[libbox service](../../experimental/libbox/service.go)、[CommandServer](../../experimental/libbox/command_server.go) 和 FFI 声明接线。区分 reporter capability、当前发布 generation 与 terminal event，只有真正发布/停止边界才改变绑定。Apply 本身不预先阻断当前有效隧道的 terminal callback；保留旧服务的失败 Apply 恢复旧绑定。若同步上报未得到准确确认，保留同一事件等待同代重绑，旧 generation / 原 footprint 的确认不得当作新会话的请求。

Apple 的 MemoryFuseTerminalGate 在当前 session 与 expected generation 上原子 claim。若已建立隧道，请求 cancelTunnelWithError；若启动还未发布，start success publication 被 terminal gate 阻止。TUN failure 路径同时进入停止，拒绝迟到回调。引用源固定于上述 Apple pin：`Library/Network/ExtensionProvider.swift`、`Library/Shared/MemoryFusePolicy.swift`、`Library/Network/ExtensionStartOptions.swift`、`Library/Shared/MemoryFuseOptionContract.swift`。

## 4. 持久保护、故障记录与通知（0.1.73 历史行为）

- 启动前 `authorizeExtensionStart` 读取保护记录：普通启动需要未受阻的状态；恢复路径以当前一次性 token 授权。首次启动设置 protectionActive，由确认的 userInitiated normal stop 清除。恢复 token 不允许从旧快照重新放行，兼容清理/写回时过滤 token。
- 终止原因（session、generation、footprint）尝试在 cancel 前持久化至 App Group，同一 session 的精确原因可以替换先前未确认异常退出。终止记录本地锁与文件锁获取共用 50ms 预算，实际同步文件读写不计入该预算。若失败，cancel 和 beginStop 之后在队列执行有限重试；仍失败则保留保护状态。
- App/Extension 使用共享 notice ledger、session 级预留及跨进程 lease 确保提交顺序；平台通知 completion 决定成功或失败后的 rollback，跨线程释放使用对应租约。两方同时 reconcile、通知权限拒绝、提交失败、同 session 原因升级各有宿主回归。通知需要用户 opt-in 与系统权限；通知设置不决定 Go 熔断是否执行。保护与通知状态记录使用允许首次解锁后访问的文件保护级别。
- 界面入口为 Hako More 的故障 banner/Memory Fuse Recovery 页面；明确恢复按钮产生一次性恢复请求。本版实际交付的策略有 §6 中覆盖范围过广的启动缺陷。

## 5. 诊断开销与验证

Apple Libbox 默认链接 `memprofilerate=off,adaptivestackstart=off`（实际数值均 0），共享 XCFramework 同时影响 macOS；显式 opt-in 可设 `JJ_APPLE_STARTUP_POLICY=memprofilerate=524288,adaptivestackstart=off`。生效于进程启动并非 Box/Power Report 开关。原 Power Report 与 OOM runtime 计数继续有效，heap/allocs 未采样或空结果应按 unavailable/无有效归属解读。证据 [startup policy](../../cmd/internal/build_shared/startup_policy.go)、[独立启动 probe](../../cmd/internal/build_shared/startup_policy_probe_test.go)。

最终 Windows oomkiller 全包 189.208s，通过；badlinkname 全包 184.734s，通过；针对 bad-cleanup、DNS/Flow/TUN 生命周期的定向、WSL race 与真实 Darwin native CI `53139535030` 有记录。历史 Darwin 失败修复分别固定测试入口 footprint（runner 较大占用可正常触发熔断）和等待真实 DNS gate revoke（不能只等 Authority.Stopped）。两处都是测试修正。Apple 纯 Foundation host 与 Swift parse/typecheck、正式签名/打包验证不能替代真实 iPhone/NE 锁屏、跨进程 flock 或设备实测。详细审核 R1–R17 与 root/Apple pin、最终核验日志在本地 `.codex-collab/JJB-IOS-MEM-FUSE-20270101-证据`，发布运行与资产见[交接](../../docs/releases/RELEASE-0.1.73-HANDOFF.md)。

## 6. 已知缺陷：发布后普通启动被持久保护状态阻断

发布后用户反馈，普通首页连接提示 Failed to start service / JiejieBox stopped the VPN tunnel，要求手动重连。独立只读复核定位到正式 Apple pin 内的 `ExtensionProvider.startTunnel` → `authorizeExtensionStart(explicitOptions:)`。旧记录 `protectionActive || manualRecoveryRequired` 存在且普通入口没有未过期恢复 token 时，启动直接抛 terminalError。真实达到 47 MiB 只是其中一种情形；异常退出、系统停止、启动失败遗留，以及保护记录不可读/不可写等也可能阻止启动。强制预清理旧启动快照的 `scrubPersistedSnapshotIfEnabled` 若抛错，同样可能阻止带完整显式配置的启动。Widget / On Demand / 系统 VPN / 快捷指令等未传 token 的入口同受影响。当前版可走 App 的 Recovery 页面，但不能将此问题归咎于 Go 的 47 MiB 采样；应分别保留已发生的启动缺陷和未确认的真实内存读数。

独立审阅建议将保护限定于当前会话，移除跨启动授权阻断与重复恢复入口；每次正常连接/同一 Provider 再启动仍应得到新 session 和新的 reporter/generation。用户要求不新增预防性自动重连退避。方案仅为发布后的后续修复方向，本版未实施；证据为本地 `CODEX-HOTFIX-PLAN-REQUEST.md` 与 `CODEX-HOTFIX-PLAN-REPLY.md`，不外推为已交付行为。

[版本页与跨仓统计](../releases/v0.1.73.md) · [发布事实](ci-release.md)
