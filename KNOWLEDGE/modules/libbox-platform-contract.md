# libbox 与平台契约（libbox and the platform contract）

## v0.1.74 reporter 与会话契约

Go 可选 reporter/FFI 接口及 generation 语义不变。Apple 的 start/stop、终态异步 cancel 与通知与当前 session 绑定；旧 cancel 必须撤销或返回并完成 stop 清理后后继才可进入。旧恢复 token 只作兼容过滤，无授权消费者。见[当前会话机制](ios-memory-fuse-session-0174.md)。

## v0.1.73 可选 iOS 内存熔断接口

[机制页](ios-memory-fuse-0173.md)记录 reporter capability、实际发布 generation、Apply 保留/撤销、终态回调与同代确认的契约。Apple 和 Android 须消费该版匹配的 libbox，旧无 reporter embedder 仍使用旧策略。Apple Libbox 默认 startup policy 从 0.1.70 的 512KiB 采样改为关闭（iOS/macOS 共用）。持久启动授权造成的真实缺陷独立记录于机制页。

## 2027-01-01 iOS/macOS R3 平台进程查询与同步 FFI 生命周期（v0.1.72 候选）

- **能力声明不能把不可用实现当可用。** 可选 `adapter.PlatformProcessSearchCapability` 以 `Platform` / `NativeFallback` / `Unsupported` 三态分别声明 connection-owner 与 neighbor resolver；未实现该可选接口的旧 embedder/旧绑定默认保持历史 `Platform`。`CommandServer.SetPlatformProcessSearchCapability(ownerMode, neighborMode int32)` 是 additive API，并暴露三个 int32 常量；客户端在新建 CommandServer 后、首次 start/apply 前声明，reload 保留、重建 server 重新声明。接收端必须先按完整 int32 验证模式值，再收窄到内部枚举，不能让 257/258 这类值被 uint8 截断为合法模式。
- **普通非越狱 iOS/tvOS 不安装也不调用进程查询。** owner 与 neighbor 均为 `Unsupported`：不装平台 finder、不构造 Darwin native fallback/searcher、不逐流抛 `Not implemented`。macOS System Extension 与越狱 iOS 的真实 platform owner 保留；普通 macOS App Extension 声明 owner `NativeFallback`（Darwin native searcher 是源码存在的合法回退，沙盒是否允许实际查询仍需该环境验证）；普通 macOS 的邻居 native resolver 也保留，非 SystemExtension 的 Swift 空成功 monitor 不再被宣称可用。
- **缺失派生物不能证明规则不适用。** 本地流若实际走到进程需求而 `ProcessInfo` 缺失，`processTruthFor` 直接按 `reached` 的 path/package 位返回 unknown，该 truth 是该 flow 的不可变值，不在之后重读 live need。`NeedFindProcess` 只对未到达进程规则（`reached==none`）作全局保守门；这关闭了远程 rule-set 发布后、回调更新 level 前的 fail-open 窗口，也关闭移除规则后 in-flight truth 翻成 proven 的窗口。**规则集的进程需求不能按配置引用静态算作 Path**：`upfrontProcessNeed` 只含显式 `find_process`；Local/Remote 在同一读锁内复制 `rules+metadata`，RuleSetItem 仅对实际求值的快照把 path/package 需求写入 flow-local 的 sticky `InboundContext` 观察位（`ResetRuleCache` 不清除），Router 每轮 Match 后无论 true/false 都累计到 `reached`。诊断 `diagnoseWalk` 与只读预览同样在 Match 后检查该观察需求，不足即报 Unknown，不因 rule-set 引用静态保守而误报，也不把缺失事实后的非匹配误报为后续 rule 的决定。所以只含 IP CIDR 的普通 rule-set 恢复 native bypass；发布加入进程条件与移除进程条件的真实 RemoteRuleSet/回调窗口仍 fail-closed，旧流保持原未证明状态。未知第三方 `RuleSet` 实现回退旧的保守 Path。无进程需求的本地 bypass、支持平台、旧 legacy 与明确失败/取消/关闭语义保留；不支持平台即使有进程需求也不转而构造 platform/native 查询。
- **NeighborResolver 空成功同族修复。** Apple 普通模式的 wrapper 以前返回成功但其 Swift monitor 是空操作；现在声明真实的 `Unsupported` 或 `NativeFallback`，native fallback 随 scope Close，platform Start/Close 配对并有回归。NetworkInterfaces/WiFi/Notification 的真实实现或正常暂态，以及 Shell/Bridge/AutoRedirect 的正确 guarded 负控经审计排除，不扩大为通用平台框架重构。
- **Apple 接线顺序。** `ExtensionProvider.startTunnel` 在 `newCommandServer` 成功、reporter 注册之后和首次 `startTunnel0()` 前声明模式。setter 必须放在 reporter 注册之后，以保持父仓 `apply-apple-packet-flow-memory-overlay.py` 的连续锚点；先前把它放在 `newCommandServer do/catch` 与 reporter 注释之间的候选会让 overlay 拒绝，已由仅移动代码的后续 commit 修正。
- **同步 FFI 调用边界。** 消费官方 `sing-ffi v0.1.0-beta.8`（tag commit `e06048cbc71d865d811db1454bdba4ffa9aecb69`）：两份同步 `_dispatch` 模板把 -1/-2 控制调用、callback invoke、`catch` 的 `response.fail(error)` 与返回字节向 C malloc buffer 的完整复制都包入局部 `autoreleasepool`；pool 内无 await，异步任务体与公开签名/返回所有权不变。beta.8 还含 target-specific bindings 变更，因此必须核 Apple 多 target 与 Android main/legacy 产物，不把它当作仅加 pool 的零风险升级。生成 SwiftPM Libbox 只通过 `cmd/internal/build_libbox`/锁定 tool，不手改生成 `Bindings.swift`。
- **验证边界。** Go route 全量、定向对抗/回归、libbox setter/非法 int32、vet、跨编译与 Linux/WSL ABI dry-run合同均已通过；Windows Swift parse/typecheck-shim 与 stub运行只证明语法/类型/语义。真实自托管 macOS runner 已用官方 beta.7/beta.8 generator 编译运行 SwiftPM DispatchProbe：最终预定 **warmup 30,000 / 测量 120,000 / 480 dense samples** 实验（run `53051362287`，阈值仍 0.05 blocks/call 与 16B/call）中，beta.8 semantic 7/7、`deinit_delta=120000/120000`、worker 2,000/2,000、dense overall slopes +0.01594 blocks/call 与 +0.76584 B/call、7 个峰与 6 个谷的斜率均低于阈值、dense/coarse `curve_ok=1`，outer pool 前后 malloc 约 20.3k blocks / 1.053MB 基本不变；beta.7 同参数 semantic 通过但 deinit=0、blocks slope +5.01386/call、size +528.70B/call，为预期失败。此前60k/60与一次重复试验的通过/失败 artifact 均保留；重复失败中确有把下降沿反弹计入峰值的测试算法缺陷，但**修正算法后重析第二轮旧 1,000-call 样本的 peak blocks slope 0.053895 仍略超 0.05**，并非旧样本一修就过，最终由预先固定的 dense 实验判别通过；未增加容差或提前排空 pool。官方 beta.8 Darwin-only `TestSwiftPackage` 的 async/取消/引用释放通过。真实 Apple Libbox/ABI probe、iOS unsigned/selfsign、macOS DMG、unit suites、Android ARM64+x86_64 main/legacy、release-contract、Verify/race、native-macos 已在集成候选 exact-SHA runs 成功得到证据；CAP rule-set fast path 回归修正 commit `52470150a126539099aa8b983323711a57fd2331` 补了生产回归、诊断/预览一致性与独立复核，最终全量 route `473.310s` PASS、adapter/rule 全量 PASS、vet/跨编译 PASS，修正候选 exact-SHA CI/Codex 复审另记台账。真实 iPhone 长期对照、普通 macOS App Extension/System Extension 的 NE 沙箱行为和最终签名/发布处理仍须由相应用例/环境单独签收；不能把源码、跨编译或 Windows no-op pool harness 写成真机 PASS。详细数据、脱敏反例与发布边界见 [2027-01-01 iOS/macOS 专项报告](../reports/2027-01-01-ios-memory-ffi.md)。

## v0.1.70 Apple 启动策略与诊断

Apple Libbox 默认 `memprofilerate=524288,adaptivestackstart=0`。Power Report 开关与运行时堆采样分开。见[实际启动探针和诊断机制](power-report-diagnostics-0170.md)。

## v0.1.69 正式诊断接口口径（`959b88c72ecb`）

本版报告/诊断字段是 schema v2 的加性扩展，不把旧报告缺失字段补成 0；`SetupOptions` 字段列表未变。Power Report 默认值变化在 Apple 客户端 `clients/apple@e16ed4e`（仅 iPhone TestFlight/自签默认 true，已保存选择优先），不是 Go 层改默认。新增的 `oom.*`、`memoryDiagnostics`、`resourceSnapshot`、`PowerReportOptions.MemoryPressure`、OOM snapshot/dump 预算与残稿状态详见 [Power Report 与内存诊断](power-report-diagnostics-0169.md)；P0/P1 修复与 host 残余成本已按最终 `v0.1.69` 记录，host 证据不等于设备收益。最终发布 tag 为 `v0.1.69` → `959b88c72ecb`，发布事实见 [ci-release](ci-release.md)。

## 0.1.64 平台契约增量（sing-ffi 后）

固定证据提交：主仓 `591fa1f32`、`49c41b62c`、`5635a64d2`、`a028b82f1`、`c587befc4`、`54fe4594a`；
客户端 `clients/android@d34824b`。下方 0.1.45 及更早的 gomobile/旧 ABI 描述仍只适用于其固定目标；
本节只落本版增量，不重审全篇。

### 默认接口监听器：迟到回调闸门、跨 FFI 注册身份与一次性生命周期

- **关闭栅栏覆盖共享状态。** `platformDefaultInterfaceMonitor.UpdateNetworkPath` 与
  `UpdateDefaultInterface` 在 `defaultInterfaceAccess` 下检查 `closed` 后才更新共享
  `powerreport.Recorder`（NetworkPath/NetworkType）、`lastNetworkPath`、`defaultInterface`
  与 `isExpensive`/`isConstrained`。关闭后的迟到回调不能覆盖当前监视器状态，也不能与
  `NetworkInterfaces()` 读写竞态（`591fa1f32`）。测试：
  `TestAClosedMonitorCannotOverwriteThePowerReportNetworkPath`、
  `TestPlatformMonitorFlagsRaceFreeWithNetworkInterfaces`。
- **注册身份跨 FFI 包装稳定。** sing-ffi 每次 Go→宿主调用生成新包装，
  `StartDefaultInterfaceMonitor` 与匹配的 `CloseDefaultInterfaceMonitor` 不再共享对象身份。
  `InterfaceUpdateListener` 新增 `Identity() int64`；`interfaceUpdateListenerRegistration`
  用 `atomic.Int64` 为每次有效 `Start` 分配进程内唯一值，匹配 `Close` 时传回同一冻结注册对象
  （`49c41b62c`、`54fe4594a`）。平台必须按 `Identity()` 建索引，不得按包装对象身份；旧客户端与
  新内核不满足这一 ABI/平台契约。Android 客户端 `clients/android@d34824b` 已按 core identity
  建 `InterfaceListenerRegistry`，以租约保护发布，并分别释放已存/临时 wrapper 一次。v0.1.64
  发布的 Android 客户端为 `0.1.64/752`（最终 pin 与 AAR 生产者以 `v0.1.64^{}` 回读为准）。
- **一次性生命周期。** `Start()` 对已关闭或已启动的监视器返回错误（关闭后同一实例不可重开）；
  `Close` 在从未 `Start` 时仍产生非 nil 注册对象以保持旧调用形状；关闭后
  `UpdateNetworkPath`/`UpdateDefaultInterface` 被拒绝（`54fe4594a`）。测试：
  `monitor_identity_test.go` 的注册身份、one-shot 与迟到回调用例。
- **边界：** Go 单测与 Android 纯 JVM 测试只证明这些源码路径；真实 Android/Apple 网络切换、
  VPNService 与监视器生命周期未验证。

### TUN DNS server address 不再依赖 auto_route

`experimental/libbox/tun.go` 的 `newTunOptions` 以后只要有效
`tunOptions.DNSMode != tun.DNSModeDisabled` 就调用 `options.DNSServerAddress()` 填充
`TunOptions.DNSServerAddress`，不再要求 `AutoRoute`（`591fa1f32`）。因此 Apple split-route
（`auto_route: false`）显式设置非 disabled `dns_mode` 时，客户端能拿到 `NEDNSSettings` 所需服务器；
`auto_route: false` 且默认/显式 disabled 仍返回空；`auto_route: true` 默认行为不变。测试：
`experimental/libbox/tun_dns_address_test.go`。所有 libbox 宿主适用，收益主要在 Apple
split-route；真机未验。

### auto_redirect 决策诊断与平台 override 合同

- **有效值合同未变。** 有平台 override 时 `applyTUNOverrides` 仍执行
  `tunInboundOptions.AutoRedirect = overrideOptions.AutoRedirect && tunInboundOptions.AutoRoute`；
  无 override 时 profile TUN 字段即生效值；`auto_redirect=true` 而 `auto_route=false` 的 profile
  会被 TUN 构造拒绝。v0.1.64 只把该决策做成可观察诊断：
  - `daemon/instance.go` 的 `tunAutoRedirectDecision`/`message()`、
    `parseEffectiveOptionsWithAutoRedirect` 返回解析期决策；无 override 也记录 profile 值。
  - `daemon/started_service.go` 的 `applyServiceChange` 以 Info 写出
    `auto_redirect decision: effective=.../invalid.../ignored...`（`a028b82f1`、`c587befc4`）。
  - `protocol/tun/inbound.go` 的 `Start` 在 auto-redirect 成功启动后以 Info 写出
    `auto_redirect started (platform-root|process-internal)`（`a028b82f1`）。
- 测试：`daemon/instance_override_test.go` 的决策矩阵、无 override/`auto_route=false` 与
  真实 JSON profile 用例。
- **不要把日志写成机制开关或启动成功证明**：`decision.message()` 是解析期决策文案；真正启动
  mode 由 TUN 的 `auto_redirect started (...)` 另行记录。`docs/fork/maintenance-loop-census.md`
  的 ticker 行号变更只是文档维护。

### desktop standalone 清理只释放本次调用的连接

`CommandClient.desktopClient` 改为返回 `commandCallLease`（经 `getClientForCallWithLease`）；
`callDesktopWithResult` 与 Windows `NewUSBLocalProvider`（创建失败路径与后台 goroutine）在
`standalone` 模式下改为 `releaseStandaloneConnection(lease)`，不再无条件 `closeConnection()`
（`5635a64d2`）。这补齐 v0.1.53 `callWithResult` 的同类缺口：旧的一次性 desktop/USBIP 调用返回时
不能关闭期间新建的当前连接。回归：`TestAFinishedDesktopCallCannotCloseANewerConnection`
（`experimental/libbox/command_desktop_cleanup_test.go`）。未在桌面真机/USBIP 设备验证。

### 平台自动重定向 route-set 描述符契约（纯测试，不改生产/ABI）

`protocol/tun/route_address_set_contract_test.go` 的 `TestRouteAddressSetDescriptorContract`
（`54fe4594a`）钉住 `Inbound.storeRouteAddressSets`/`routeAddressSetPrefixes` 到
`srs.WriteRouteAddressSet` → pipe → `srs.ReadRouteAddressSet` 的 Go 生产/消费接口：无 include
规则、显式空 IP 集（发送 `0.0.0.0/32` + `::/128` 哨兵）、仅 IPv4、仅 IPv6、双栈 include/exclude
五态。描述符跨 Android AIDL/Java 抵达 root 侧 Go 进程由
`AutoRedirectHandler.RouteAddressSetFileDescriptor` 承载；本版只添加测试，没有改生产代码、
route-set 判定或 ABI。测试通过不能写成 Android root 设备验证。

### 仅测试的 FFI 边界守卫（不改生产代码）

`591fa1f32` 另新增 `experimental/libbox/dns_platform_transport_test.go`（LocalDNS `Exchange`/
A/AAAA/取消与恢复）与 `experimental/libbox/redirect_linux_fd_test.go`（Linux build tag；
JudgeFlow fd 并发乱序 verdict、Close 幂等并释放等待者、拒绝超大帧）。它们固定现有 LocalDNS 平台
传输与 JudgeFlow fd 协议边界，不改变运行时行为或 ABI，未在设备上运行。

## 0.1.45 控制面到客户端的完整链路

配置入口先经 `experimental/libbox/analysis.go` 的轻量分析及 `daemon/service_change.go` 的内容级 ChangePlan；Provider 逐项更新与 configtx 的引用提交在各自 owner 上完成。`route/route_preview.go`、`dns/preview.go` 提供只读解释，主动诊断通过 `experimental/libbox/diagnose_connection.go` 走实际规则和拨号阶段，不能把预览结果当作实际网络成功。

DNS 历史与事件由 dns owner 产生，libbox/daemon 负责分页和有界序列化；连接事件通过单次扇出分给订阅者，订阅丢事件后用分片快照恢复。切组与 reload 使用请求标识、revision、实例和 tunnel session 做归属，再由 readback 对齐界面显示与实际选择。旧客户端或旧 native binary 是否能消费新绑定，必须看对应 gitlink、生成 ABI 及目标平台构建，不从 Go 包单测推断。

诊断 emitter 默认队列 64、保留 128 条、32 KiB 历史字节预算；DNS 历史同时按条数、字节和 TTL 限制。报告截断与 dropped 是可观察状态，不能静默展示为完整证据。

## 0.1.45 分析、诊断与请求身份（2026-11-13 scoped delta）

固定源码目标：`3032ca5199dbd151be0b2cd006fba191b87cc1e8`。以下为本轮源码锚点与既有定向回归层级；设备、性能和发布结论另见验收索引。

experimental/libbox/analysis.go 提供配置轻量分析，diagnose_connection.go 接真实路由步骤；daemon/service_change.go 生成内容级变更计划。切组、重载与连接事件携带请求/revision/session 边界，客户端通过 readback/快照对齐实际状态。保留 StringBox/错误链和 ABI 配套消费要求。


## v0.1.42 平台范围（Historical platform delta）

v0.1.42 把 Apple gitlink 与复验过的 ABI pin 前移到 `0c7b10be`。Provider 专题目标沿用该 pin，并把 Provider 选项注册接入 Libbox 的配置解码。构建结果和证据范围见[专题刷新](../CALIBRATION-2026-11-07.md)。

## v0.1.39：回环接口、自签与短 socket（Historical platform delta）

新增 TUN loopback getters 与 OverrideOptions.loopbackAddress，经 daemon 在内存中合并首个 TUN，Apple iOS 客户端为同一列表加 host routes。command server/client 共同使用有预算的 Unix socket 路径解析，始终考虑系统 temp，不能以改目录代替 Darwin bind 证明。
Apple pin 为 ab575dace8190a48a9d7cf666ef009f803e6ca62；完整跨仓契约和使用限制见 [apple-selfsign-loopback](apple-selfsign-loopback.md)。当前来源和 CI 见 [增量校准](../CALIBRATION-2026-11-05.md)，下面旧 Apple pin 与 ABI 结论只适用于其快照。
本轮文档没有改变 ABI；描述的是此前已发布实现。

## Apple 来源与单运行器差异（Apple source and single-runner delta (updated 2026-10-31)）

在当前源码目标中，Apple 的 gitlink 和 ABI 检查常量都指向
`044e6d5447eb1285c950bd12cee10effab641f5a`；Android 对应
`c7837107dc0126fb704fdf08cf203e10b30c8a22`。在父仓库 `0067b03` 上，本地运行的
`check-libbox-abi.sh --pin-only` 检查通过，但它只比较固定版本，不是完整 ABI 扫描，也没有
扫描 Swift 调用点。

当时的两个本地客户端检出都早于父仓库记录的 gitlink，且未被重置。Windows 的符号链接检出
方式以及未初始化的 Desktop 子模块也限制了本地检查。源码选择、dispatch SHA、单 runner 模式
和发布冻结要求见 `ci-release.md` 的 2026-10-29 小节；下文 v0.1.31 的观察只适用于该版本。

## 基线后 TUN 重置交接（Post-baseline TUN reset handoff (testing, 2026-10-28)）

**VERIFIED_SOURCE，审阅版本 `011f3fdcd99173acd3e80483b50cb76b07bf6ff4`。**
`protocol/tun/inbound.go` 使用 `InterfaceUpdated`、`stackDidStart`、`consumePendingReset`
和 `resetNetwork` 协调网络更新与协议栈启动。

协议栈启动前收到更新时，代码会设置 pending 标志；启动过程在保存协议栈后再次检查，并通过
原子操作取走待处理标志，避免启动与更新交错时漏掉重置。多次启动前更新可以合并；启动后，
每次被接受的更新分别触发重置，启动期间积累的待处理重置也会单独执行。已关闭的 inbound
不会重置。回归用例见 `protocol/tun/reset_before_start_test.go`；测试文件存在不等于已运行。

启动后的行为包含 `1ff0af39110`，该提交晚于 `v0.1.30`，但已进入后来的 v0.1.31 标签。
这一提交关系不能证明真实设备上的网络切换行为。

### IPv6 入口地址族决策（IPv6 entry presentment）

`route/network_family_entry.go` 在 box 级别只发布一次入口地址族决策，TUN 打开接口之前读取该决策（`protocol/tun/entry_ipv6.go`）。网络变化可以改变后续拨号时的 capability，但不会改写已打开的 TUN 地址；要改变入口决策，需要重启 box。

前置检查旨在确认所有已配置的 TUN 都能执行 IPv6 抑制。如果最终归约仍拒绝，inbound 会保留 IPv6 并记录不一致，不会回滚共享决策。`route/network.go` 中较旧的注释提到后续纠正写入，但应以当前 store 与 inbound 实现为准。本结论是针对审阅版本的 `VERIFIED_SOURCE`，没有经过真机网络切换验证。

### TUN DNS 劫持与快速路径顺序（TUN DNS hijack and fast-path ordering）

`protocol/tun/inbound.go` 配置显式或推导出的 DNS 劫持地址，并单独跟踪 53 端口劫持模式。
`JudgeFlow` 先检查 DNS 劫持，再看直连绕过或路由排除；
UDP 与 TCP 得到的动作并不相同，所以请保留确切的分支。
`dns_hijack_configuration_test.go` 与 `direct_fast_path_dns_test.go` 覆盖了配置与
顺序。本地 TUN 包测试套件在 Windows 上通过，但它不是真机泄漏测试。

### 命令服务器关闭（Command-server shutdown）

`experimental/libbox/command_server.go` 现在会在关掉 `StartedService` 的订阅者与管理器之前，先从
`CommandServer.Close` 调用 `CloseService`。因此，即使某个嵌入方在关闭服务器前没
单独发起 close-service RPC，它仍然会请求 Box 关闭。该方法
丢掉了 `CloseService` 的错误，所以它的空返回值并不是 Box 清理成功的证据。
参见带 `p2ios` 标签的 `TestCommandServerCloseClosesTheBox`；这里不暗示任何设备级结果。

### 平台默认接口监视器顺序（Platform default-interface monitor ordering）

在审阅版本中，如果管理器支持 `RefreshInterfaces`，`experimental/libbox/monitor.go` 会先
刷新接口列表，再发布默认接口和 pause 状态变化。默认接口没有变化时，它会在接口可用的情况下
调用 `UpdateNetworkEnvironment`，以便观察网关等环境变化；不支持拆分接口的旧实现则调用
`UpdateInterfaces`。

刷新可能耗时。为避免刷新期间监视器已关闭、刷新完成后仍写入默认接口，代码会在刷新后持有
默认接口锁并再次检查 closed 标志。`monitor_ordering_test.go` 和
`monitor_close_fence_test.go` 用测试替身验证这些边界，并不证明真实 Android 或 Apple 设备
上的网络切换。

**范围：** `experimental/libbox/*`、`daemon/*`、`include/*`（限于其中定义的客户端接口）、
`cmd/internal/{mobilebuildtags,applebuildtags,appletags}`、`release/apple-client-refs.env`，以及
Apple/Android 产物固定值（pin）。

**本模块主要记录契约中核心侧的部分。** 客户端是独立的 Git
子模块，能不能用取决于检出状态。2026-10-31 的校准中，父级
固定值是 Apple `044e6d5447eb` 与 Android `c7837107dc01`；本地客户端工作树没有重置，可能
停在别的修订（观测到 Apple `aeccc754`、Android `9d15717a`）。Desktop 未初始化。
本地 Windows Git 对 Apple 设了 `core.symlinks=false`，因此链接条目物化成文本文件，
不会作为真实链接被跟随。下文关于客户端源码的发现，都限定在这些修订与这次
检出上。

**在修改以下内容时加载本模块：** 任何导出的 libbox 符号、`SetupOptions`、CommandServer API、
ABI 版本、平台事实（platform-facts）API，或 Apple/Android 固定值。

---

## 1. 不存在 `libbox.go`（There is no `libbox.go`）

gomobile 接口分布在 `experimental/libbox/` 的 110 个 `.go` 文件中，其中 90 个不是测试文件。`experimental/libbox/internal/**` 下另有 18 个文件，涉及 `oomprofile`、`runtimeinfo`（包括 `linkname.go` / `goroutine_badlinkname.go`）和 `procfs`。这些文件是内部构建输入，不属于导出的 ABI；统计 gomobile 构建范围时仍需将其计入。

### 顶层入口（Top-level entry points）

| 符号 | 锚点 |
|---|---|
| `Setup(*SetupOptions) error` | `setup.go:162` |
| `ReloadSetupOptions` | `setup.go:90` |
| `SetLocale` | `setup.go:171` |
| `Version()`, `GoVersion()` | `setup.go:178`, `:182` |
| `FormatBytes` / `FormatMemoryBytes` / `FormatDuration` / `FormatBitrate` / `FormatNATMapping` / `FormatNATFiltering` / `FormatFQDN` / `ProxyDisplayType` | `setup.go:186-252` |
| `CheckConfig(string) error` | `config.go:51` |
| `GenerateConfigSchema()`, `FormatConfig`, `HasTunInbound` | `config.go:259`, `:267`, `:282` |
| `AvailablePort(int32)`, `RandomHex(int32)` | `service.go:447`, `:467` |
| `ReadAndroidVPNType` | `build_info.go:32`, 仅 Android |

### `SetupOptions` —— 平台握手（`SetupOptions` — the platform handshake）

`setup.go:49-66` 定义了 **16 个字段**，类型包括字符串、整数和布尔值。字段类型本身不能证明跨版本 ABI 稳定；修改时仍需核对生成绑定和客户端调用：

`BasePath`、`WorkingPath`、`TempPath`、`FixAndroidStack`、`CommandServerListenPort`、
`CommandServerSecret`、`LogMaxLines`、`Debug`、`CrashReportSource`、`AppVersion`、
`AppMarketingVersion`、`OomKillerEnabled`、`OomKillerDisabled`、`OomMemoryLimit`、
`PowerReportEnabled`、`PlatformMetadata`。

**客户端使用这些配置时需要注意：**

* **`CommandServerListenPort` 是 `int32`，被收窄为 `uint16` 且没有范围检查**（`setup.go:80`）。
  大于 65535 的值会静默回绕。
* **`CommandServerSecret` 为空表示不做认证。**
* **不是有效 JSON 的 `PlatformMetadata` 会被静默丢弃为 `nil`**（`setup.go:95-99`）。
* **`ReloadSetupOptions`（`:90`）只覆盖 16 个字段中的 5 个。** 启动之后请用它 —— 绝不要再次调用
  `Setup`。

导出的绑定范围较大：`gomobile_surface_test.go:348 TestGomobileMethodResultSurface` 数出
**452 个绑定声明，其中 23 个带指针结果** —— 这是一笔已登记的债务，因为 gomobile 打包结果帧里的
Go 指针正是 `bulkBarrierPreWrite` 崩溃（§8）。

---

## 2. 策略边界：核心决策，平台上报（The policy boundary: the core decides, the platform reports）

**这一点成立，而且由分类逻辑所在的位置来强制。**

| 关注点 | 归属方 | 锚点 |
|---|---|---|
| 上报一次平台观测 | **平台**，经由 `experimental/libbox/platform_events.go` —— 一个**薄转发器（thin forwarder）**：`MemoryTrim(level int32)` `:251`、`SetAppForeground(bool)` `:260`、`SetScreenOn(bool)` `:278`、`ReportDeviceWake()` `:286`、`Close()` `:294` | `:220` 构建 `boxPlatformTarget`；`:211 NewPlatformEvents` 路由进 `runtimecoord.PlatformEvents` |
| 判定某个级别**意味着什么** | **核心** —— `TrimLevel` 常量与 `TrimLevel.Action()` | `common/runtimecoord/platform_events.go:152-220` |
| 合并窗口 | **核心** —— `trimCoalesceWindow = time.Second`（`:223`）、`releaseCoalesceWindow = adapter.RecoveryWindow`（`:231`） | 如上所引 |
| 设备状态机 | **核心** —— `common/power.Governor` | `power-mobile-lifecycle.md` |

**如果让客户端发送“你应该 trim”，策略就会搬进三个客户端代码库。** 所以反过来：客户端发送
操作系统给出的数字，由核心分类。这就是契约。

### Android trim 阶梯（由核心拥有）（The Android trim ladder (core-owned)）

`common/runtimecoord/platform_events.go:152-179`；动作映射为 `TrimAction`，位于 `:184-191`
（`TrimIgnore` = 0、`TrimProgressive` = 1、`TrimRelease` = 2）。

| 常量 | 数值 | 动作 |
|---|---|---|
| `TrimLevelUnspecified` | 0 | **`TrimIgnore`** —— *"the zero value: no trim was reported. It is **not** Android's level 0."*（`:155-156`）（中文：零值：未上报任何 trim。它**不是** Android 的级别 0。） |
| `TrimRunningModerate` | 5 | **`TrimIgnore`** —— 建议性（`:158-159`, `:212-213`） |
| `TrimRunningLow` | 10 | `TrimProgressive`（`:160-161`） |
| `TrimRunningCritical` | 15 | **`TrimRelease`** —— *"the documented meaning is that a currently-running process will be killed if memory is not released. That is the only Android fact that justifies the reset-shaped pass"*（`:162-164`, `:148-151`）（中文：其文档化含义是，如果不释放内存，当前正在运行的进程将被杀死。这是唯一能支持执行重置式释放的 Android 状态。） |
| `TrimUIHidden` | 20 | **`TrimIgnore`**（`:165-170`） |
| `TrimBackground` | 40 | `TrimProgressive`（`:171-172`） |
| `TrimModerate` | 60 | `TrimProgressive`（`:173-174`） |
| `TrimComplete` | 80 | `TrimProgressive` —— *"A reset here would shed the transports of a process that is already going away"*（`:175-178`）（中文：此时重置会丢弃正在退出的进程所持有的传输资源。） |
| 其他任何值 | — | **`TrimIgnore`**（`:211-215` 处的 `default:`） |

**Progressive = 10、40、60、80。Release = 15。Ignore = 0、5、20 以及所有未知值。**

这些数字是 Android 自己的 `ComponentCallbacks2` 取值原样带过来的（`:131-136`）——
核心对它们做映射，而不重新编号。由
`experimental/libbox/platform_events_test.go:344-352` 固定。

**为什么未知级别被忽略**（`:193-201`，引文）：*"Trimming is not free: it drops a DNS or HTTP
pool the next request then has to rebuild, so a trim issued for a level whose meaning we do not know is
a cost paid for a guess. Ignoring it is the safe direction — the consequence is only that a genuinely
tight process keeps its pools until the next level we do understand, while the alternative would make
every future platform level a silent behavioural change."*（中文：内存清理并非没有代价：丢弃 DNS 或 HTTP 连接池后，下一个请求必须重新创建它。因此，
对含义未知的级别执行清理只是为猜测付出代价。忽略未知级别更安全：内存紧张时，进程会暂时保留连接池，
直到收到已知的压力级别；否则，未来每新增一种平台级别都可能悄然改变行为。）

**为什么 `TrimUIHidden` 不是内存信号**（`:165-170`）：*"This is a LIFECYCLE fact, not a memory
reading, and it is deliberately NOT mapped to a trim… the trim callback is not a reliable delivery
channel for it."*（中文：这是一个生命周期事实，不是一次内存读数，且有意地不映射到 trim……trim 回调并不能可靠地传递这一状态。）在客户端侧于 `experimental/libbox/platform_events.go:246-250` 重复：
*"Do not map `TRIM_MEMORY_UI_HIDDEN` to a lifecycle fact here."*（中文：不要在这里把它
映射为生命周期事实。）

**合并：** `trimCoalesceWindow = time.Second`（`:223`）、`releaseCoalesceWindow =
adapter.RecoveryWindow = **90 s**`（`:231`、`adapter/runtime.go:153`）。一个**不同的**级别会立即生效
—— *"an escalation is a new fact"*（`:222`）（中文：压力级别升高时，需要按新状态处理）。trim 回调必须在**主线程之外**
上报（`experimental/libbox/platform_events.go:239-244`）。

### 三个结构性证明：决策者是核心而非平台（Three structural proofs that the core, not the platform, decides）

不是注释 —— 是产物：

1. **Android 的 sink 在物理上回不了话。** 每个 `PlatformEvents` 方法都不返回任何内容
   （`experimental/libbox/platform_events.go:234-282`），文件头（`:11-17`）给出了原因：
   `string`/`[]byte` 结果会把 Go 指针放进打包的 cgo 结果帧。**让平台来做分类的设计，
   就需要返回值。** 由
   `platform_events_test.go:106 TestPlatformEventsAreScalarAtTheBoundary` 固定，并由
   `gomobile_surface_test.go:348` 穷举检验。
2. **`writes == stats.Pauses + stats.Wakes`** —— `platform_events_action_ownership_test.go:28`、
   `:108-110`：目标**按每个*已发布的动作*恰好写入一次**设备级镜像，绝不
   按每个事实写入；而一个**延迟的** wake 既不会到达管理器，也不会到达镜像（`:74-80`）。
3. **sink 不能修饰一次测量** —— `platform_events_test.go:66-99` 解析源码并
   **禁止**它导入 `adapter` 或调用 `ContextWithProbeOrigin` / `MeasurementContext` /
   `WithValue` / `WithCancel` / `WithTimeout`。

### 边界不成立之处 —— 范围限制（Where the boundary does NOT hold — the scope limit）

`PlatformInterface`（`experimental/libbox/platform.go:5-35`）还带着几项**判断**：它们由平台写，
核心直接消费，不再重新推导——`isExpensive` / `isConstrained`（`:123`）、
`NetworkInterface.Type` / `Metered`（`:141`、`:145`），以及能力声明
（`UnderNetworkExtension`、`IncludeAllNetworks`、`UsePlatformShell`、
`UsePlatformBridge :31`、`UsePlatformAutoRedirect :33`）。

在受审目标上，`UseProcFS` 已不是 `PlatformInterface` 的方法。包装器把
所有权查找委托给 `PlatformInterface.FindConnectionOwner`；Android 另外暴露了一个独立的 libbox
`FindConnectionOwner` 实现，由 procfs 支持（`connection_owner_android.go`）。不要以为
删掉旧的包装器分支就等于删掉了 Android 助手，也不要以为每个客户端都会调用它。

> **准确的说法：生命周期与内存分类，以及它们换来的动作，都归核心；
> 平台拥有网络成本/类型分类和它自己的能力。** 把“平台只上报事实”当成 `PlatformInterface` 的
> 全局不变量，是错的。

平台的两项判断要**经核对（reconciled）**，不是直接信任：
`handover_coalescing_test.go:234`（一个计量来源必须与 `UpdateDefaultInterface` 一致）与
`:276`（仅计量变化不得声称一个网络 generation）。

**核心侧还承认*客户端侧*存在双驱动，这里引用并标记为 `UNVERIFIED`：**
`experimental/libbox/platform_events.go:272-277` 记下 Android 也会从
`ACTION_DEVICE_IDLE_MODE_CHANGED` 驱动 `Pause`/`Wake`，并说明混用两者*"would let a Doze wake lift a pause the
screen fact still asserts, with neither path knowing."*（中文：Doze 唤醒可能解除屏幕状态仍要求保持的暂停，而两条路径都无法察觉这一冲突。）在 Android 客户端修订 `9d15717a85c5` 上，
`BoxService.kt` 接收 `ACTION_DEVICE_IDLE_MODE_CHANGED`，把 `isDeviceIdleMode` 入队，再在消费者里调用
`commandServer.pause()` 或 `.wake()`。这确认了那条具体的客户端源码
路径；它本身并不确立所报告的设备级竞态，也不覆盖所有客户端配置。

---

## 3. 级别、边沿与快照 —— 四套词汇（Level, edge and snapshot — four vocabularies）

| 词汇 | 级别 | 边沿 | 快照 / 核对 |
|---|---|---|---|
| `common/power.Governor` | `DevicePaused` `:471`、`NetworkPaused` `:659` | `DeviceWake` `:490`、`SleepStarted` `:525`、`Resumed` `:563`、`NetworkWake` `:671` | `State` `:53`、`Policy` `:168`、`ReuseBoundary` `:141` |
| `pause.Manager` | 其级别 getter | 其边沿回调 | — |
| `box_lifecycle.go`（Apple 映射） | `screenState(on)` `:173-179`、`lockState(locked)` `:193-199` | `slept()` `:94-101`、`resumed()` `:141`、`woke()` `:156-163` | `reconcileScreenState` / `reconcileLockState` `:228-252` —— **仅级别** |
| `runtimecoord/platform_events.go` | trim 阶梯 | 屏幕/前台边沿 | 事件快照 |

**为什么核对 API 只能处理级别：** 读一次当前状态不是一次转换。如果一次重读
就发布一个边沿，那么每次轮询都会像一次新转换。由
`box_lifecycle_ordering_test.go` 以及 `645d96b4` / `60681f27` 固定。

**为什么显示器点亮不是解锁：** `box_lifecycle.go:23-36`、`:173-199` —— 显示器点亮
只发布一个恢复*边沿*；只有**解锁**才释放该级别。

---

## 4. `CommandServer` / `CommandClient` —— 客户端使用的词汇（`CommandServer` / `CommandClient` — the vocabularies a client speaks）

| 侧 | 锚点 |
|---|---|
| `CommandServerHandler` | `command_server.go:54` |
| `NewCommandServer(handler, platformInterface)` | `:80` |
| gRPC 认证拦截器 | `:129`, `:147` |
| `Start` / `Close` | `:165`, `:210` |
| `StartOrReloadService(configContent, *OverrideOptions)` / `CloseService` | `:232`, `:251` |

**生命周期与控制（平台到核心的接口）：**

| 调用 | 锚点 | 类别 |
|---|---|---|
| `Pause()` | `:422` | 边沿 |
| `Wake()` / `WakeNow()` | `:502`, `:555` | 边沿 |
| `RecordScreenState(on bool)` | `:583` | 边沿 |
| `RecordLockState(locked bool)` | `:612` | 边沿 |
| `ReconcileScreenState` / `ReconcileLockState` | `:643`, `:663` | **快照（级别）** |
| `ResetNetwork` | `:678` | 动作 |
| `UpdateWIFIState` | `:686` | 事实 |
| `rememberDeviceLevel` / `restoreDeviceLevel` | `:310`, `:368` | 内部级别记账 |
| `NeedWIFIState` / `NeedFindProcess` | `:263`, `:271` | 能力查询 |

`platformHandler` 实现 `ServiceStop` / `ServiceReload` / `SystemProxyStatus` /
`SetSystemProxyEnabled` / `TriggerNativeCrash` / `WriteDebugMessage` / `ConnectSSHAgent`
（`:694-727`）。

**客户端侧：** `CommandClient`（`command_client.go:25`）、`NewCommandClient`（`:92`）、
`NewStandaloneCommandClient`（`:83`）、`SetXPCDialer`（`:79`）、`Connect`（`:260`）、
`ConnectWithFD`（`:264`）、`Disconnect`（`:343`）；流 `handleLogStream`（`:435`）、
`handleStatusStream`（`:467`）、`handleGroupStream`（`:488`）、`handleClashModeStream`（`:505`）、
`handleConnectionsStream`（`:547`）、`handleOutboundsStream`（`:569`）；动作 `SelectOutbound`
（`:586`）、`URLTest`（`:599`）、`SetClashMode`（`:611`）、`CloseConnection`（`:623`）、
`CloseConnections`（`:635`）、`GetSystemProxyStatus`（`:675`）、`TriggerGoCrash`（`:697`）、
`TriggerNativeCrash`（`:709`）、`TriggerOOMReport`（`:721`）、`GetStartedAt`（`:750`）、
`StartNetworkQualityTest`（`:783`）、`StartSTUNTest`（`:859`），外加针对
Tailscale（`:976-1180`）、USBIP（`:989`、`:1298`）、OpenConnect（`:1002`）、OpenVPN（`:1058`）、
Taildrop（`:1354`、`:1367`、`:1441`、`:1543`、`:1556`）的按端点订阅。

**`daemon`：** `StartedService`（`started_service.go:48`）、`ServiceOptions`（`:89`）、
`NewStartedService`（`:105`）、`StartOrReloadService`（`:324`）、`CloseService`（`:422`）；
`Instance`（`instance.go:26`）、`attachInstance`（`:155`）；`ManagedService`（`managed_service.go:17`）；
`NewServer`（`server.go:16`）；`NewAttachedService`（`attached_service.go:11`）。

---

## 5. ABI 版本管理（ABI versioning）

| 元素 | 锚点 |
|---|---|
| 常量 | **`daemon/started_service.go:39` — `const APIVersion = 4`** |
| 提供方 | `StartedService.GetVersion`（`:208-213`、`:211` 的 `ApiVersion: APIVersion`） |
| 协议字段 | `daemon/started_service.pb.go:297`（`ApiVersion int32`）、`GetApiVersion()` `:339` |
| 消费方 | `experimental/libbox/command_client.go:760 GetAPIVersion()` → `version.ApiVersion`（`:766`） |

`daemon/started_service.pb.go`、`managed_service.pb.go` 及其 `_grpc.pb.go` 是**已入库的
生成代码**；`cmd/internal/protogen` 负责重新生成（`Makefile:57 proto`）。**`protogen` 会去执行一个
`Makefile` 从未安装的 `protoc`**，所以 `make proto` 需要 `PATH` 上另有一个 `protoc`。

### ABI 接口随构建标签变化（The ABI surface varies with the build tag set）

`include/registry.go` 对每项能力都是标签极性的（见 `build-pruning-release.md` §2），所以**哪些
libbox 符号存在，取决于标签集合**。这也是为什么有三个没有
`main.go` 的 `cmd/internal` 包 —— `applebuildtags`、`mobilebuildtags` —— 外加 `appletags`，后者是它们之上的
打印器。

**Apple 几何标签**只由一条命令选出：`go run ./cmd/internal/appletags
-mobile-only`（`appletags/main.go:33`），低内存 CI 门禁在它返回空时**直接失败，不回退**
（`verify.yml:380-389`）。文档注释说明了它为什么存在：低内存门禁
与内存基准此前读 `DEFAULT_BUILD_TAGS_OTHERS`，而它*"does not match what
libbox builds"*（中文：与 libbox 构建的内容不匹配），于是那些检查*"were testing a configuration no Apple binary ships"*
（中文：测试的配置并未用于任何发布的 Apple 二进制）。

**仅移动端（mobile-only）**标签绝不能进共享集合：`-tags` 对每个目标都生效，所以放进去的
移动端专用标签会在混合构建里到达 macOS。`applebuildtags/tags.go:63` 与
`mobilebuildtags/tags.go:42` 都这么说，而该标签通过 gomobile 的 `-tags-not-macos` 传递。

---

## 6. Apple 固定版本 —— 及其缺口（The Apple pin — and the gap）

### 每次构建一个已解析来源，以及独立的 gitlink 检查（One resolved source per build, and a separate gitlink check）

在 `cb71cf80d72` 处，`release/apple-client-refs.env` 默认取 Apple 客户端仓库 `main` 的顶端；
`APPLE_CLIENT_REF` 或 `APPLE_CLIENT_SHA` 可以覆盖它。`client-apple.yml` 在其 `resolve-apple-source` 任务里解析出一个
确切 SHA，再把结果传给下游任务。这是构建侧的选择；父级的 `clients/apple` gitlink 只是本地检出默认值，
不是默认的构建权威。`assert-shared-source` 要求 iOS 与 macOS 一致，会报告 gitlink 不匹配，
并且只在 `APPLE_CLIENT_REQUIRE_GITLINK=1` 时把这个不匹配当成致命错误。每个任务各自
重新解析移动分支，就会破坏这个单一 SHA 边界。

gitlink 对另一项检查仍然有意义：`verify.yml` 运行 `check-libbox-abi.sh --pin-only`，
把两个客户端 gitlink 与脚本里的 `VERIFIED_*_SHA` 常量比较。完整检查声明在
`client-apple.yml` 中，既含调用点扫描，也含 gitlink 检查。gitlink 与常量匹配**并不证明**
独立解析出的 Apple 来源是同一个提交；请检查解析出的构建 SHA 和实际运行，尤其当分支已经移动时。
本主机只跑了 pin-only 检查，没有跑完整的客户端 ABI 扫描或设备构建。

在固定的客户端修订上本地直扫 `probe-accessors.py`，返回 309 个 Kotlin 文件与
423 个 Swift/Objective-C 文件，报告零违规、各三个接口方法。Windows 上的 Apple 检出把受跟踪的
符号链接物化成文本；`SubscriptionQuotaCaption`
的 `SubscriptionInfo.swift` 链接指向一个缺失目标。所以，名义上的 Swift 扫描即使退出码为零，
也绝不能提升为完整的 Swift 调用点扫描。Android 的结果是一次静态扫描，不是
编译过的客户端、不是 ABI 兼容性证明，也不是设备测试。

v0.1.31 的 [Apple 工作流运行](https://github.com/Piggy-Cat-bit-shadow/sing-box/actions/runs/40606786576)
解析出 `3aedd7417488`，ABI 步骤报告 **PARTIAL**：绑定检查与 gitlink 检查
通过，Swift 访问器探针却因为引用的源文件缺失而跳过。该步骤
成功退出，并不是客户端调用点扫描通过的证据。签名预检在未签名模式下也被跳过；
这不是一次物理设备验证。

源码选择检查器已经接进 Apple 工作流。独立的
`verify-release-acceptance.sh` 检查器没有被发布路径调用；实际的发布门禁、源码选择历史
与各自不同的证据，见 `ci-release.md` §5。`load_refs` 在读 source 引用文件之前，
会先检查该文件里的各平台声明；把调用方环境当成
该文件的声明，此前曾破坏发布辅助脚本（`ece0fb9d2`）。

### Apple 侧确实已接线的部分（What IS wired for Apple）

打包/安装有效性（`apple-libbox-artifact.sh validate`/`install`、`client-apple.yml:483-486`、
`:845-848`）、签名环境（`check-apple-signing-environment.sh` `:335`、`:502`、`:803`）、
品牌化、macOS 命名与源码选择。**签名断言除非
`APPLE_SIGNING_MODE=development` 否则跳过**，而 `runtime_validation: NOT EXECUTED` 会被无条件写入
（`:588`）。

---

## 7. Android 平台（Android）

`android-core-arm64.yml` 构建 AAR，并在 CI 里断言：来源 `commit=` == `GITHUB_SHA`
（`:275-279`）；`jni/arm64-v8a/libbox.so` 存在、**> 1 MB**，`file` 报告 aarch64（`:292-307`）；
`go version -m` 显示没有 gVisor（读不出来就软失败成一条 NOTE，`:308-321`）；NDK 与 gomobile
固定值**推导得到，绝不复制**（`:167-171`、`:209-242`）；解析出的标签被断言
（`:127-138`）。它由对 `testing` 的 `push` 触发，**还带路径过滤** —— 所以一个新的顶层目录
可能悄悄让 Android ABI 验证失效。

`StringBox` 迁移正是 Android 子模块指向**fork** 而不是上游的原因：
`.gitmodules` 说明 ABI 迁移改了生成的 Java 签名，所以客户端调用
点必须跟着核心一起动，而且*"the upstream repository is not writable from here"*（中文：上游仓库从这里
不可写）。没有它，一次干净的检出会拿旧 ABI 去调重建后的 libbox 并编译失败。
构建通过 `cmd/internal/mobilebuildtags` 传入 `-checklinkname=0`（见
`build-pruning-release.md` §2）。

## 8. 历史对比中的两处接口变更（Two interface changes in the historical comparison）

| 接口 | 在 `e4b7e692` | 在 `a267e99` | 提交 | 原因 |
|---|---|---|---|---|
| `DeprecatedNote.Message()` / `MessageWithLink()` | `string` | `*StringBox` | `eef6bafff` | 一个裸 `string` 会把 Go 指针放进 gomobile 打包结果帧 → `fatal error: bulkBarrierPreWrite: unaligned arguments`，不可恢复。记录在 `docs/fork/libbox-abi-contract.tsv`。 |
| `adapter.NewAdapterWithDialerOptions` | `(…)` | `(…, serverIsDomain ...bool)` | `ff0040079` | 服务器域名这一事实必须到达 adapter |

**不要假设上游的 libbox 能即插即用。** 这张表对后续
修订并不穷尽：`UseProcFS` 后来从 `PlatformInterface` 里移除，同时保留了一个独立的 Android
助手。部分出站能力是可选接口（`ConnectionCopyTuner`、
`CopyBufferGrowthTuner`、`BypassableOutbound`）；这并不确立每个 API 的兼容性。

---

## 9. 核心保证 / 客户端义务（Core guarantees / client obligations）

```text
Core guarantees
  - The core classifies platform levels and owns all lifecycle policy. A client reports the
    number its OS gave it; the core decides what it means.
  - A scope-owned resource is torn down by the Scope; a cleanup registered after close runs on
    the registering goroutine.
  - `APIVersion` (currently 4) is served on GetVersion and must be checked by the client.
  - Trim (progressive) never resets the network, dials, wakes suspended work or kills active
    flows. Release (critical) does reset it.
  - A reuse verdict is published before the device level is released.

Client must provide
  - SetupOptions: BasePath, WorkingPath, TempPath, CommandServerListenPort,
    CommandServerSecret, AppVersion, and the platform flags it actually supports.
  - Platform facts, at the granularity the OS gives them: memory trim level, screen on/off,
    lock state, device wake, network change.
  - A pause/resume edge when it observes one — never a level read presented as an edge.

Client must NOT reinterpret
  - A raw trim level's meaning: do not send "please trim"; send the level.
  - A display-on as an unlock.
  - A snapshot read as an edge (`ReconcileScreenState` is not `RecordScreenState`).
  - `libbox.DeprecatedNote.Message()` as a `string`: it returns `*StringBox` so gomobile's
    packed result frame stays aligned.
  - The Apple gitlink as the source used by every build: the workflow resolves and records
    its Apple source separately; the gitlink is also checked against the ABI contract constant.
  - The build-tag set as fixed: which libbox symbols exist depends on it.

Version / ABI coordination
  - `APIVersion = 4` (daemon/started_service.go:39), served by StartedService.GetVersion and
    read by command_client.go:760. A client that does not check it can call a surface that
    does not exist.
  - The Apple geometry tag is read from ONE source: `go run ./cmd/internal/appletags
    -mobile-only`. It must never be hardcoded.
  - The tag-polar registry means the ABI surface is a function of the tag set; a client built
    against one profile is not interchangeable with another.

External repositories
  - clients/apple   Piggy-Cat-bit-shadow/sing-box-for-apple   (build source is resolved separately)
  - clients/android Piggy-Cat-bit-shadow/sing-box-for-android (fork-located because the ABI
                    migration moves the generated Java signatures)
  - clients/desktop Piggy-Cat-bit-shadow/sing-box-for-desktop       (the fork's)
  Checkout status varies; see the scope note and record the actual submodule revision.
```

---

## 10. 证据（Evidence）

| 保证 | 级别 | 复检 |
|---|---|---|
| 导出接口与 `SetupOptions` | VERIFIED_SOURCE + VERIFIED_UNIT | `go test -count=1 ./experimental/libbox/...`（实测：ok，20.3 s） |
| 核心拥有 trim 分类与合并 | VERIFIED_SOURCE | `common/runtimecoord/platform_events.go:152-231` |
| trim 阶梯完整且未知级别被忽略 | VERIFIED_SOURCE + VERIFIED_UNIT | `go test -count=1 ./common/runtimecoord/...` |
| `APIVersion = 4` 由提供方暴露并由调用方使用 | VERIFIED_SOURCE | `git grep -n APIVersion` |
| Apple 客户端对 iOS 与 macOS 是同一来源 | 源码与本地 fixture 检查；在本次校准中，该选择脚本在 MSYS2 下用随附的 Python 通过了 72 项检查 | `bash scripts/ci/check-apple-source-selection.sh`；检查实际工作流运行 |
| 客户端 gitlink 与 ABI 契约常量匹配 | 本地 pin-only 脚本通过；Verify 声明同一门禁。这并不证明解析出的 Apple 构建 SHA 等于该 gitlink | `./scripts/ci/check-libbox-abi.sh --pin-only`；检查 Apple 工作流解析出的源码 |
| refs 文件不能静默恢复双来源固定 | VERIFIED_SOURCE + VERIFIED_UNIT | `sed -n '88,105p' scripts/ci/apple-client-source.sh`；断言它 grep 的是**文件**而非环境 —— `ece0fb9d2` |
| 固定修订处的 ABI 调用点兼容性 | Android 静态探针本地通过；Swift 名义扫描因符号链接物化/缺失目标而不完整，且确切目标的 CI ABI 结果为 PARTIAL | 对每个客户端运行 `probe-accessors.py`；完整门禁需要 `gobind` 与有效检出 |
| Android AAR 来源与架构 | **UNVERIFIED（仅声明）** | `android-core-arm64.yml` |
| 任一平台上的设备行为 | **UNVERIFIED** —— 无真机设备行为证据；最终 v0.1.69 已有真实 macOS CI Xcode 编译/打包（非发布 `51869910018`、正式 `51873321192`） | — |

---

## 11. AI 注意事项（AI cautions）

1. **不要去找 `libbox.go`。** 接口分布在 110 个 `.go` 文件中（90 个不是测试文件）。
2. **不要把级别分类移进客户端。** 核心拥有 trim 阶梯、合并
   窗口以及边沿/级别区分。
3. **不要把未知的 trim 级别默认为渐进动作。** 未知即忽略。
4. **不要把 `RecordScreenState` 与 `ReconcileScreenState` 合并。** 一个是边沿，一个是级别，
   合并它们会重置生命周期锚点。
5. **不要把显示器点亮当作解锁。**
6. **不要把 `DeprecatedNote.Message()` 改回 `string`。** 它返回 `*StringBox`，好让
   gomobile 打包结果帧保持对齐；另一种选择是不可恢复的致命错误。
7. **不要认为上游的 libbox 在这里可以即插即用替换。**
8. **不要硬编码 Apple 几何标签。** 从 `cmd/internal/appletags -mobile-only` 读取它。
9. **不要把仅移动端标签放进共享 Apple 集合。** 在混合构建中 `-tags` 会到达 macOS。
10. **不要把 Apple 来源选择与 gitlink ABI 检查混淆。** 工作流每次构建冻结
    一次解析出的来源；独立的 gitlink/常量检查并不选择该来源。
11. **不要声称 Apple ABI 在固定修订处已验证。** 它并没有。
12. **不要把 ABI 门禁说成未接线。** Verify 声明了它的 pin-only 一半，而 Apple 工作流
    声明了完整检查；在声称覆盖前请检查实际运行与解析出的来源。
13. **不要假设 `make proto` 可用。** `protogen` 需要一个 `Makefile` 从未安装的 `protoc`。
14. **把客户端侧主张限定到已检出的客户端 SHA 与实际检查过的文件。** 仅凭
    父项目 gitlink 并不证明客户端构建或设备行为。
15. **不要忘记 `include/*` 零测试文件。** 注册表与已移除类型的占位注册是
    无守卫的；那里的改动只能被一次构建捕获。
16. **如果你移动了 Apple 固定值，常量必须随之移动。** `clients/apple` 的 gitlink 是
    记录的检出，而 `scripts/ci/check-libbox-abi.sh` 中的 `VERIFIED_APPLE_SHA` 是交叉校验。
    `verify.yml` 现在运行 `--pin-only` 并在两者分歧时失败；`client-apple.yml` 运行完整
    门禁。该门禁告诉你它们不一致，而不告诉你意图是哪个修订：请重新推导
    依据，而不是继承上一份，并对新修订运行第 4 层
    （`probe-accessors.py`，或在 macOS 主机上运行 `check-libbox-abi.sh --client-root <checkout>`）。
    v0.1.28 的移动就是现成例子：`6e559a4` -> `3aedd741` 改变了配额标题、配置
    标题与路径监视器，没有 ABI 调用点，而常量不得不被重新推导以与之匹配。

## 基线之后的 gomobile 指针返回与工具链地板（Post-baseline delta, 2026-12-08）

**一句话**：23 条指针返回（`string`/`[]byte` 结果）全部**冻结**，安全性依赖构建工具链 ≥ Go 1.26，Android 生产者已加断言。

- 清单是 `experimental/libbox/gomobile_surface_test.go` 的 `gomobileResultDebt`：每条带"不迁移的理由 + 调用点"，
  tripwire 双向校验（新增即红、登记项消失也红）。当前 `490 bound declarations, 23 pointer-bearing`。
- 冻结的技术依据：这些形状的打包帧含 Go 指针，`cmd/cgo` 的对齐修复（CL 692935）在 Go 1.26 落地；本仓构建工具链是
  go1.27.4，因此**已发布构建不含该风险**。冻结成立的前提是工具链不降级，所以 `.github/workflows/android-core-arm64.yml`
  增加了一步 `go env GOVERSION` 断言，低于 1.26 直接失败。
- 迁移时机只有两个：新增接口；或某个接口因别的需求本来就要改签名。**不做按调用者的批量迁移**（那需要两端客户端同步发版）。
- 已更正的一条前提：`GoroutineDump` 不是死 API——Apple 客户端的 `Library/Shared/HangWatchdog.swift` 在调用它取 Go 栈 dump。
  按"无调用者"删掉会拆掉 watchdog 的唯一证据来源（提交 `bb3a1196a`）。

**AI 注意事项**：不要以"没人调用"为由删除 `gomobileResultDebt` 里的条目——先 `git grep` 两个客户端仓；
不要在没有客户端改版计划时批量迁移返回值形状。

## 第二阶段追加（2026-12-20，最终主机范围签收 173ab6e44f）

- **gRPC 发送失败是异步的本地写入结论。** grpc-go 的最终 RPC 状态只通过 `Recv`/接收循环获得；`WriteChunk`/`FinishFile` 的 Send 返回 EOF/取消不得等待自身 `closeDone`（同一接收 goroutine 的进度回调会自死锁，外部 goroutine 也可能在终止状态未结算前抢先报错）。Go 端 `21223968…` 让失败立即返回 `os.ErrClosed`，由接收循环独占最终 RPC 状态/`OnFinish`/standalone lease 一次结算，显式 Close 保持静默。
- **跨语言消费者：** Android `f4ff71da…` 以 `TaildropSendPump` 在发送失败后保留 session 等异步 `OnFinish`，本地文件读取失败/主动取消独立结束；Apple `7c378ba3…`/`2dd59581…` 同样区分 read failure 与 send failure，并修补 cancel/terminal 先到时的迟到 session 发布竞态：已取消关闭迟到 session，已 finished 不登记 active，首条服务端错误不可被后续不同错误覆盖。
- **验证入口：** Go `TestTaildropSend*` 四测与全包 `go test -race -tags with_clash_api ./experimental/libbox`；Android `TaildropSendTerminalTest` JVM 三测（独立Kotlin compiler+JUnit，完整Gradle仍受基线生成绑定缺口）；Apple `swift test --package-path Tests/HakoScreenState`（52 tests）与 `Tests/TaildropSendManager`（3 tests）。最终 Android消费 `173ab6e44f` digest68df… producer runs50519888581/50519922547，绑定Codex ae9fb91b已签。
- **设备差额：** 实际 Swift/Kotlin FFI 绑定运行、UI/native 引用释放和自然生命周期未证，不用 Go/gRPC 测试冒充。
