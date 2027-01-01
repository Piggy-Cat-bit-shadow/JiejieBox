# v0.1.74 iOS 会话级内存熔断、取消及资源清理

正式根仓 `3e0868e38c0d7d15572c78b4eb159a7083b5929e`，Apple `7b72a33b19604590d8830813a5e4e63489a19c81`，前一版 v0.1.73。本文记录 Apple 侧修复后的当前契约；[v0.1.73 内核水位、回收权限及历史缺陷](ios-memory-fuse-0173.md) 仍是 Go 机制和问题来源的证据入口。

## 1. 启动与升级：移除跨启动授权状态

旧版 `MemoryFuseProtectionStore.authorizeExtensionStart` 将 `protectionActive || manualRecoveryRequired` 作为启动阻断条件，只有未过期的一次性令牌可通过。实际反馈表明即使未证实达到硬熔断水位，普通连接也可能因上次启动、异常退出或停止遗留状态被拒绝。本版从 Apple 目标中删除保护 store、恢复 token 的授权、App recovery integration、通知 adapter、恢复 UI 与跨进程 reservation/lease；`ExtensionProfile.start()` 恢复正常无参数语义。系统 VPN、Widget、快捷方式、On Demand 无需额外恢复步骤。旧保护文件可留在磁盘但没有消费者参与启动判断。

`ExtensionStartOptions` 只将 `MemoryFuseOptionContract.legacyRecoveryOptionKey` 当作 transient-only 字段过滤，既不从旧快照读取授权也不持久化。删除 `scrubPersistedSnapshotIfEnabled` 强制预清理，避免有效显式配置因不相关旧文件读/解码/改写失败而启动失败。正常配置解析、保存和其他真实错误处理仍按原有路径。源：`Library/Network/ExtensionProfile.swift`、`ExtensionStartOptions.swift`、`Library/Shared/MemoryFuseOptionContract.swift`（均 Apple 固定 pin）。

## 2. 核心水位与会话身份

Go `service/oomkiller`、`experimental/libbox`、`common/resourceguard` 在两个正式 tag 之间无源码差异。iOS 仍自动绑定可选 reporter 到实际已发布 TUN generation，33/38/42/47 MiB、空载 30s、ordinary 10s、low-yield 60s、GC benefit floor 2 MiB、100ms 轻量采样和 GOGC100/GOMEMLIMIT40MiB 如前。有效读数 ≥47 MiB 获得不可逆的当前 Service 终态，撤销尚未执行的回收与诊断许可；更低读数无法撤回本次终态。非绑定 reporter/旧嵌入方的策略不变。

Apple `MemoryFuseTerminalGate` 每次 beginSession 递增身份，清空当前 generation、fused、startPublished、终态 footprint、pending cancel/stop 等状态。同一个 Provider 被系统复用也会获得独立新 session。非零 generation 的有效绑定在报告前完成，0 用于撤销；report 以 captured session + generation + footprint 判断并一次 claim，精确重试仅确认原事件。正常 stop 先赢则拒绝后来报告。启动期熔断不需要对尚未建立的隧道调用 cancel，必须阻止 markStartPublished 并走本次启动失败退出。已建立隧道则走 §4。

内存熔断 session 在独立 TUN failure session 之前进入，旧 reporter 捕获其 failureSession，通过 `beginStop(ifSessionIs:)` 操作对应 gate。启动/失败退出传入本次 CommandServer 和 session，不能用当前可变 reporter 替代旧任务身份。旧代无法关闭后继 gate 或重新发布成功。源：`Library/Shared/MemoryFusePolicy.swift`、`Library/Network/ExtensionProvider.swift`、`TunnelFailureTakeover.swift`。

## 3. Provider 启动与停止资源边界

`ProviderStartGate` 使用小锁保护 FIFO continuation 队列、busy 与 activeStops。startTunnel 通过 acquire 取得独占启动权，完整覆盖 startTunnelSerialized 的异步配置解析、共享 server/reporter/platform 初始化、core start、成功返回和 failed start unwind；完成或异常路径均 release，其他 start 不占用线程等待。

stopTunnel 不调用 acquire。入口先 beginStopCleanup 增加 activeStops，最外层 defer 调 endStopCleanup。包含 serviceLifecycleLock 超时路径、后续异步等待、server.close 与 Go Box/platform monitor 的清理；不能因提前释放 socket lock 或关闭超时，就认为旧 Box 已完全退役。最后一个 active stop 结束且没有 start 持有所有权后，FIFO 后继才可获得启动权，避免旧 Box 的 Close 回调操作后继的共享 ExtensionPlatformInterface。该门禁适用于共享的 ExtensionProvider 生命周期；硬熔断 reporter 和通知仍限 iOS。

## 4. 硬熔断取消与后继 fence

在 Go 同步 reporter 内只 claim 终态、记录日志、按 captured failureSession 停止旧 TUN gate 并提交异步工作。对于已建立隧道，设置 terminalCancellationPending；将 `claimQueuedCancel → cancelTunnelWithError → completeQueuedCancel` 提交串行队列。直接在同步 Go callback 调系统 cancel 可能遇到 stopTunnel 等待 Go 锁的循环阻塞，因此系统调用必须在 callback 之外。stop 完整清理后另调用 `completeStopCleanup`；beginSessionWhenReady 用异步 continuation 等待这两个条件，锁内没有跨 await 持有。

| 交错 | 最终结果 |
|---|---|
| 普通 stop 先标记，旧 cancel 尚未领取 | `stopBegan` 使领取失败；stop 完成后撤销 pending，后继可启动 |
| cancel 已领取，stop 先完成 | 后继等待已领取取消调用返回 |
| cancel 先返回，stop 尚未清理完成 | 后继等待 stop 清理 |
| 后继已开始，旧 cancel 闭包迟到 | session 与 pending 校验拒绝旧请求 |

`finishTerminalCancellation` 是纯门禁测试辅助入口，正式调用分别使用两个完成动作。普通 stop 不等待取消队列或 start gate，即使系统 stop 由 cancel 同步触发也不形成门禁循环。异步等待表示旧资源退役顺序所需的约束；本版无跨启动自动重连次数限制、延时或恢复凭据。

## 5. 系统通知

删除 App 自建的保护记录文件、通知 opt-in、跨进程去重账本及失败重试流程。SFI `ApplicationDelegate` 在 iOS 系统授权状态 `notDetermined` 时请求 alert/sound；既有系统权限选择优先。通知 delegate 仍可展示 banner，但 App 不再作为熔断通知的另一发布者。Packet Tunnel Extension 在已接受的终态中提交一次 best-effort 系统本地提示，使用会话及 UUID 标识；包含实际 `footprintBytes`（以 MiB 表示）与断开后的直接流量说明。提交错误只写日志，不会影响熔断或后继连接。通知提交也在同步 Go callback 之外，无启动授权副作用。

## 6. 版本审核、测试与设备边界

R18–R22 的独立复核逐步覆盖启动捕获身份、旧平台接口清理窗口、reload 超时后的旧 Box close、普通 stop 抢先导致迟到 cancel 等反例；R21 发现 stop 完成与 cancel 返回两件事被混成一项，R22 最终按 §4 四种顺序通过源码核对。新增 `MemoryFuseSessionPolicyTests.swift` 14 个定向用例以及 start-options 回归纳入现有 SwiftPM Policy 测试包。WSL Swift 6.4.2 `swift test --package-path Tests/HakoTunnelTakeover` 最终 **105 tests / 0 failures**（`v174-policy-tests-9.log`）；R22 中两个新增测试通过，但 50ms 等待只能覆盖实际调度到的顺序，结合源码审查才形成门禁结论。最终 Apple 实际 SDK 构建及 native-macos run `53167421631`、Verify `53167380886`、contract `53167380962`、binding `53167380969`、正式 release `53170894511` 均 success。源码审核 R22 针对 `dda172ba…` + Apple 7b72，R23/24 批准版本、真实 AAR 绑定与 proof-only 增量。

证据目录：本地 `.codex-collab/JJB-IOS-MEM-FUSE-20270101-证据`；`CODEX-HOTFIX-CODE-REVIEW-R18-LAST.md` 至 R24、`v174-policy-tests-9.log`，正式发布见[交接](../../docs/releases/RELEASE-0.1.74-HANDOFF.md)。旧版启动阻断已在正式源码移除；真实设备旧数据升级、普通连接/系统 VPN 自动重连、同一 Provider 的长期复用、锁屏通知与 iPhone 内存长期表现未取得设备验证，不能由宿主测试或上传回执外推。App Store Connect 仍 `not-checked`。

[版本页与跨仓统计](../releases/v0.1.74.md) · [发布事实](ci-release.md)
