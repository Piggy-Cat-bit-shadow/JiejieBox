# JiejieBox 更新日志

按正式版本倒序记录改动。每版先概述目的，再保留协议、配置、修复与当时的验证细节；历史实验只适用于标注的提交、平台和测试条件。当前配置用法见[扩展配置示例](docs/FORK-CONFIGURATION.md)。

[正式发布与下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases) · [原始详细日志归档](docs/archive/2026-10-dev-cycle/CHANGELOG-DETAIL-2026-11-01.md) · [工程架构与改造评估](KNOWLEDGE/reports/core/JiejieBox_工程架构与改造最终评估报告_2026-11-01.md)

## [v0.1.63](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.63) — 2026-12-15

### 概览

本版完成 libbox FFI 架构迁移：内核与 Android/Apple/Satelite 客户端从 gomobile/gobind 切换到 `sing-ffi`，采用值类型、Get/Query/Events 连接查询与批量事件、async LocalDNS，并保留 JiejieBox 身份、underAppStore/自签配置和既有发布链。本版不包含新的上游合并，168 行内容完整性仍按 `CONTENT-COMPLETE=NO` 记录。

### 用户可见变化

- **libbox / FFI**：`experimental/libbox` 改用 `sing-ffi` tool（`v0.1.0-beta.5`）生成绑定；libbox 值类型、`TunOptions`（含 fork loopback 字段）、Get/Query/Events、批量连接事件、async LocalDNS、JudgeFlow fd 协议和 `ConfigureConfigRecovery` 随迁移进入内核。旧 gomobile 生成绑定的调用方必须随本版客户端升级。
- **Android**：客户端迁移到 sing-ffi value-type/连接查询 API，版本 `0.1.63`/`751`；双 ABI AAR 在 producer 树 `22fc9ae3f` 重建并重新绑定客户端锁。
- **Apple**：客户端迁移到 sing-ffi SwiftPM `Frameworks/Libbox`；修复 fork Hako 文件在上游 Swift/Perception 版本下的编译与测试问题（Perception import、Hako 测试依赖、SFI `@Perception.Bindable` 等）；macOS 与 iOS 编译、Apple 单测、Libbox runtime-overlay 校验和自签 IPA/unsigned DMG 打包均已验证。
- **Satelite**：客户端构建链迁移到 sing-ffi；本版 `0.1.63/75`，`coreCommit` 固定 `ef649d2e3`，双 ABI 签名 APK 已发布。
- **构建与发布链**：修复 Apple runtime-overlay go shim 调用、static-library xcframework 校验、Xcode macro 信任、Swift 错误诊断、IPA 验证脚本大目录 SIGPIPE 误报和 `oomprofile` 差分测试 GC 周期抖动；完成内核、Android AAR、Apple Libbox/自签 IPA、Satelite 与 TestFlight 上传的整轮发布。

### 升级与配置

- Android/SFA 安装包升级到 `0.1.63`（versionCode 751），与内核版本一致；Apple 客户端继续通过 TestFlight 分发，公开 Release 提供 Libbox、自签 IPA 与 macOS/Windows/Linux/Android 内核包，无 DMG。
- 配置文件格式未因 FFI 迁移改变；Go 模块 pin 与上一版相同，客户端 pin 随迁移更新，未消费新上游合并。

### 下载与版本详情

主仓发布有 **11 项附件**：Linux amd64、Windows amd64、macOS arm64、Android ARM64 内核包，Apple Libbox 与未签名 iOS IPA，Windows x64 安装器，`arm64-v8a` / `x86_64` 两枚 SFA APK，`JiejieBox-version-metadata.json` 与 `SHA256SUMS`。Satelite 在[独立发布页](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.63)发布（versionCode 75）；iOS/macOS 已上传 TestFlight（构建号 `202612152016`），App Store Connect 处理完成与内部测试组可用性尚未回读。公开 Release 正文按约定保持字面值「略」；完整变更、依赖和证据见[版本知识页](KNOWLEDGE/releases/v0.1.63.md)与[发布交接](docs/releases/RELEASE-0.1.63-HANDOFF.md)。

## [v0.1.62](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.62) — 2026-12-15

### 概览

本版把 2026-12-13 的上游融合与协议适配收进正式发布：内核真实合并 `SagerNet/sing-box testing@d1abdf6e6d`（祖先已纳入，内容完整性仍按账本 `CONTENT-COMPLETE=NO` 记录），并修复了一个只在正式构建暴露的 VLESS Vision/sing-vmess ABI 契约（`unsafe.Pointer`→`unsafe.Add` 桥接）。IKEv2、认证用户路由与每用户 VPN 地址池、WireGuard 恢复、MASQUE 选项、52 语言、USB/IP 等能力随本版进入公开内核与 Android 客户端。

### 用户可见变化

- **VLESS Vision**：适配 `sing-vmess` 44cfe56398 的 `tlsRegistry` 回调指针语义（`unsafe.Pointer` / `unsafe.Add`），修复正式 macOS 构建暴露的 Vision ABI 测试；同时消费双向 splice 修订。
- **IKEv2**：加入 endpoint 与 DNS 支持（`sing-ikev2`、`with_ikev2` 标签与配置/CLI/libbox 入口）。
- **VPN 用户与路由**：认证用户维度传入 JudgeFlow 和入站 detour；IKEv2/OpenVPN/MASQUE 支持每用户 VPN 地址池与认证路由。MASQUE 增加静态地址、协议选项、HTTP/2 CONNECT 模式和 Capsule 选项；本地 ICMP Packet Too Big 回注保留会话用户。
- **WireGuard**：恢复失败时可重试且不被旧生命周期事件卡死；系统 VPN 接口保留名称并在重配后恢复。
- **网络与 DNS**：MPTCP 同时作用于两个地址族；Tailscale/Tailcat 传播入站 UDP 超时并保留默认值；Darwin 本地 DNS 取消/旧系统语义修正；HTTP/2 代理方案转发、gRPC-lite 空消息读取、SOCKS5 UDP 中继地址与 HTTP 连接清理修正。
- **USB/IP、本地化与日志**：USB/IP 适配取消/静态服务器状态；加入 52 语言本地化集合；libbox 默认日志级别在服务启动后再读取。
- **Android/SFA**：SFA 版本推进到 0.1.62（versionCode 750），libbox 锁与双 ABI AAR 指向在 Vision 修复后重建的生产者；移动端共享标签固定 `http2legacy`。
- **系统集成**：systemd-resolved 缓存刷新权限规则随 systemd 服务修正。

### 升级与配置

- 启用 IKEv2 的配置使用新协议入口；已有 OpenVPN/OpenConnect、WireGuard、MASQUE 配置维持原字段并新增支持的可选项。
- 升级到本版 Android/SFA 安装包时，客户端与内核版本均为 0.1.62；公开内核与 Satelite 保持各自独立渠道。
- macOS 图形客户端仍通过 TestFlight 分发；本版公开 Release 无 DMG，继续提供 macOS arm64 命令行包。

### 下载与版本详情

主仓发布有 **11 项附件**：Linux amd64、Windows amd64、macOS arm64、Android ARM64 内核包，Apple Libbox 与未签名 iOS IPA，Windows x64 安装器，`arm64-v8a` / `x86_64` 两枚 SFA APK，`JiejieBox-version-metadata.json` 和 `SHA256SUMS`。Satelite 在[独立发布页](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.62)发布; iOS/macOS 已上传 TestFlight，App Store Connect 处理完成与内部测试组可用性尚未回读。公开 Release 正文按 0.1.61 起的约定保持字面值「略」；完整变更、依赖和证据见[版本知识页](KNOWLEDGE/releases/v0.1.62.md)。

## [v0.1.61](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.61) — 2026-12-14

### 概览

HTTP/2 隧道在连接退役时可以重选连接，Fake-IP 写盘失败的处理也有修正。使用 macOS 图形客户端的用户请留意本版的分发方式。

### 用户可见变化

- **HTTP 隧道**：HTTP/2 连接在请求发出前被对端退役时，客户端可换一条连接再试一次。允许从 HTTP/3 回退到 HTTP/2 时，探测会为后续连接留出时间。
- **Fake-IP**：启用持久缓存时，写入失败会报告错误，待写记录可重试。已成功保存的映射可以在重启后重新读取。
- **TUN 路由**：IPv4 和 IPv6 各按自己的地址集匹配。只配置 IPv4 包含规则时，IPv6 流量不再仅因此被排除。

### 升级与配置

- 启用 `disable_version_fallback` 的 HTTP/2 隧道可在同协议内重选连接，仍禁止降级到 HTTP/1。
- 使用 TUN 地址集且同时承载 IPv4 和 IPv6 时，请分别检查两种地址族的规则。
- 从 v0.1.60 的 macOS DMG 升级时，本版图形客户端请查 TestFlight。Release 仍提供 macOS arm64 命令行包。

### 下载与版本详情

主仓发布有 11 项附件，含 `arm64-v8a` 和 `x86_64` 两种 SFA APK，无 DMG。Satelite 已在[独立渠道](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.61)发布。iOS 和 macOS 已上传 TestFlight，处理和测试组可用性尚未回读，见[版本知识页](KNOWLEDGE/releases/v0.1.61.md)。

## [v0.1.60](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.60) — 2026-12-10

### 概览

本版首次提供 JiejieBox 的 Android SFA 安装包和 macOS 图形客户端 DMG，同时更改了 Fake-IP 地址池耗尽时的默认行为。

### 用户可见变化

- **Android**：JiejieBox 的 SFA 客户端与原版 SFA 使用不同的应用包名，可以同时安装。
- **macOS**：Apple 芯片版 DMG 提供原生 TUN 隧道。首次连接前需按安装说明设置随包附带的本地服务。
- **XHTTP**：使用 HTTP/2 或 HTTP/3 的 `packet-up` 可以启用并行上传请求。默认仍为串行，HTTP/1.1 始终串行。

### 升级与配置

- **使用 Fake-IP 的用户**：地址池用尽时，默认拒绝本次 DNS 查询。旧版会复用已有地址，仍持有旧解析结果的客户端可能因此连到错误主机。确实依赖旧行为时，可在对应 Fake-IP DNS 服务器中显式设置 `"exhaustion": "wrap"`。

### 下载与版本详情

主仓发布有 12 项附件，含 `arm64-v8a` 和 `x86_64` 两种 SFA APK，以及未签名、未公证的 macOS DMG。Satelite 从[独立发布页](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.60)获取，iOS 和 macOS 已上传 TestFlight，可用性以测试渠道为准。DMG 安装与包内版本标识见[发布交接](docs/releases/RELEASE-0.1.60-HANDOFF.md)，完整变更见[版本知识页](KNOWLEDGE/releases/v0.1.60.md)。

## [v0.1.59](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.59) — 2026-12-02

### 概览

本版让现有配置可以用带单位的时长设置双栈回退等待。

### 用户可见变化

- 双栈拨号的 `fallback_delay` 可以写成 `"200ms"`。
- 切换网络时，DHCP 会更换连接并保留仍然有效的服务器。

### 升级与配置

旧写法的数字仍按纳秒解析。新写法可显式带单位，例如 `"200ms"`。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.59) 有 8 项附件。本版的 iOS TestFlight 发布遇到签名阻塞，macOS TestFlight 尚未开始。详见[版本知识页](KNOWLEDGE/releases/v0.1.59.md)。

## [v0.1.58](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.58) — 2026-12-02

### 概览

本版调整了 Naive 的启动与关闭，并收紧 AmneziaWG 伪装字段的校验。

### 用户可见变化

- Native Naive 原生引擎按需启动，空闲时可释放。
- DNS 和网络管理器在组件开始查询之前就绪。

### 升级与配置

AmneziaWG 的 `id`、`ip`、`ib` 此前可写入但不会生效，本版会拒绝这些字段。升级前请从配置中移除。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.58) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.58.md)。

## [v0.1.57](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.57) — 2026-11-30

### 概览

本版修正切网后的规则选择、HTTP/3 探测和 TLS 分片关闭。

### 用户可见变化

- 重新判定规则时，上一轮尚未完成的决定不会压住本轮决策。
- HTTP/3 单次失败对后续探测的影响更短，TLS 分片也能在关闭后结束等待。

### 升级与配置

没有新增配置字段或默认值变化。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.57) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.57.md)。

## [v0.1.56](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.56) — 2026-11-28

### 概览

本版让 URLTest 能显示下载或测速的失败结果。

### 用户可见变化

- URLTest 超时会显示为 Timeout，便于区分此前尚未测速的节点。
- AmneziaWG 的空闲重型资源可按需求回收。

### 升级与配置

没有新增配置字段或字段级默认值变化。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.56) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.56.md)。

## [v0.1.55](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.55) — 2026-11-21

### 概览

本版修正了连接复用、证书热重载和各平台构建的 TLS 握手差异。

### 用户可见变化

- 换网或休眠后，TrustTunnel 和 AnyTLS 不会继续借用已失效路径上的旧会话。
- 并发证书重载时，较早开始的读取结果不会把已更新的信任集换回去。
- Apple、Android 和 Windows 后台服务的默认 TLS 握手与命令行构建对齐。

### 升级与配置

配置字段无需迁移。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.55) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.55.md)。

## [v0.1.54](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.54) — 2026-11-20

### 概览

本版更新了 Go 安全修复，并处理了缩小 Fake-IP 地址池后旧地址仍被客户端使用的情况。

### 用户可见变化

- 缩容或重载后，仍被客户端使用的 Fake-IP 地址受到保护，不会因切到新一轮映射而被误发给另一个域名。
- 从内存压力中恢复后，等待中的流量可以继续。

### 升级与配置

没有配置字段、默认值或校验改动。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.54) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.54.md)。

## [v0.1.53](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.53) — 2026-11-18

### 概览

本版修复 0.1.52 引入的 iOS 网络扩展崩溃。

### 用户可见变化

- iOS 网络扩展处理内存压力时，修正了可能使进程崩溃的读取。
- 手动刷新 Provider 时，短暂忙碌不再被固定的等待上限提前截断。

### 升级与配置

本版没有配置字段变化。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.53) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.53.md)。

## [v0.1.52](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.52) — 2026-11-17

### 概览

本版迁移到 Go 1.27.4，并处理了工具链变化带来的 HTTP 兼容问题。

### 用户可见变化

- 伪装站遇到 CONNECT 请求时，修复了返回空 502 的场景。
- 自行构建时，如果当前档位无法提供 HTTP/2 扩展 CONNECT，会明确报告不可用。

### 升级与配置

自建二进制以本版声明的 Go 工具链和构建标签为准，见版本知识页。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.52) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.52.md)。

## [v0.1.51](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.51) — 2026-11-15

### 概览

本版处理 TrustTunnel 在 HTTP/3 路径静默后新连接卡住的问题。

### 用户可见变化

- 可回退的 TrustTunnel 请求在原 HTTP/3 路径静默后可以尝试 HTTP/2。
- 切网或切换分组时，可以取消仍在旧路径拨号的请求。

### 升级与配置

没有新增或删除配置字段，默认值保持不变。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.51) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.51.md)。

## [v0.1.50](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.50) — 2026-11-15

### 概览

本版把默认日志级别改为 `info`，并让配置检查显示日志级别错误和启动警告。

### 用户可见变化

- `sing-box check` 会校验日志级别并输出构造警告。
- Naive 未设置拥塞控制时采用 CUBIC 的提示以警告级别显示。

### 升级与配置

未指定 `log.level` 的配置从本版起使用 `info`。如果依赖原先的详细日志，请显式设置 `trace`。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.50) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.50.md)。

## [v0.1.49](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.49) — 2026-11-14

### 概览

本版更新了 Apple 客户端的订阅更新结果显示。

### 用户可见变化

- 远程更新订阅后，Apple 客户端会显示原先缺失的另一部分结果。
- 本版内核的协议、路由、DNS 和 TUN 行为与上一版一致。

### 升级与配置

内核配置无需因本版发布整合而调整。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.49) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.49.md)。

## [v0.1.48](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.48) — 2026-11-14

### 概览

本版统一了多处 QUIC 的默认拥塞控制，并限制了连接和查询的并发创建。

### 用户可见变化

- 未设置拥塞控制的相关 QUIC 路径统一显式采用 CUBIC。
- 本机处理不过来时，一些失败不再被记为远端节点失效。

### 升级与配置

HTTP 和 MASQUE 入站设置 `quic_congestion_control` 时，请确认没有同时设置 `bbr_profile`，同时填写会导致配置加载失败。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.48) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.48.md)。

## [v0.1.47](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.47) — 2026-11-14

### 概览

本版补齐 Apple 移动端库的 TrustTunnel 和 AmneziaWG 支持。

### 用户可见变化

- 使用本版 Apple Libbox 时，可以加载先前被构建档位拒绝的 TrustTunnel 和 AmneziaWG 配置。
- 正常的 DNS 域名不存在结果（NXDOMAIN）降为调试日志。

### 升级与配置

自行集成 Libbox 时，请确认相应构建包含 `with_trusttunnel` 与 `with_awg`。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.47) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.47.md)。

## [v0.1.46](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.46) — 2026-11-13

### 概览

TrustTunnel 可以选择在 HTTP/3 无法建立时改走同一节点的 HTTP/2。

### 用户可见变化

- 启用回退后，符合条件的 QUIC 建连失败会转向 HTTP/2。证书、主机名等校验失败仍直接报告。

### 升级与配置

这是可选功能。在需要的 TrustTunnel 配置中显式启用 `quic_fallback_to_h2`。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.46) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.46.md)。

## [v0.1.45](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.45) — 2026-11-13

### 概览

本版引入 TrustTunnel 和 AmneziaWG，并扩展了路由、策略组和 DNS 诊断能力。

### 用户可见变化

- TrustTunnel 支持用 HTTP/2 或 HTTP/3 承载隧道。
- AmneziaWG 通过 WireGuard endpoint 配置。
- 策略组支持 `hidden`，`resolve` 支持 `match_only`。

### 升级与配置

使用新协议时，按版本知识页核对配置和构建档位。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.45) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.45.md)。

## [v0.1.44](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.44) — 2026-11-08

### 概览

本版修复链式代理引用纯 Provider 策略组时可能无法启动的问题。

### 用户可见变化

- 把纯 Provider 组用作 `detour` 时，订阅尚未拉取不再被误判成配置断链。
- TUN 的本地回环判断能按 IPv4 映射地址的实际地址族处理。

### 升级与配置

已经用 Provider 组做链式代理的用户可保留对应 `detour` 配置。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.44) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.44.md)。

## [v0.1.43](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.43) — 2026-11-07

### 概览

本版提供出站 Provider，可以把订阅节点直接加入策略组。

### 用户可见变化

- Provider 支持远程订阅、本地文件和内联配置。
- `selector` 与 URLTest 可以按条件引用 Provider，更新节点无需手动复制配置或重启内核。

### 升级与配置

要使用这项功能，在根级 `providers` 声明节点来源，再在策略组内选择相应 Provider。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.43) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.43.md)。

## [v0.1.42](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.42) — 2026-11-07

### 概览

本版更新了 Apple 客户端交付方式，内核与 v0.1.39 同源。

### 用户可见变化

- 自签 IPA 与其他 Apple 产物采用同一次构建的 Libbox。

### 升级与配置

从 v0.1.39 升级无需因本版发布编排迁移内核配置。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.42) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.42.md)。

## [v0.1.39](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.39) — 2026-11-05

### 概览

本版首次把可自行签名安装的 iOS IPA 放入正式发布。

### 用户可见变化

- 自签版补齐了本地回环通信。
- 内存紧张时，新的共享 TLS 握手和 AnyTLS 会话会受并发限制。

### 升级与配置

需要自签安装时，从本版 Release 获取未签名 IPA，并按[自签指南](docs/IOS-SELFSIGN-AND-LOOPBACK.md)操作。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.39) 有 8 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.39.md)。

## [v0.1.37](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.37) — 2026-11-02

### 概览

本版更改了 Linux 的 MPTCP 监听默认值，并修复多种协议在失败或关闭时的行为。

### 用户可见变化

- XHTTP `stream-up` 上传被服务端拒绝后，会及时返回失败。
- Mieru 长时间单向上传不再被原先的读超时打断。

### 升级与配置

Linux 监听默认关闭 MPTCP。有意使用它的监听器需显式设置 `tcp_multi_path`。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.37) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.37.md)。

## [v0.1.36](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.36) — 2026-11-01

### 概览

本版调整了 Apple 测试版的构建时序和 Release 正文的生成方式。

### 用户可见变化

- 本版没有内核、配置或客户端源码变化。

### 升级与配置

内核配置无需迁移。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.36) 有 7 项附件。TestFlight 的实际分发状态见版本页。详见[版本知识页](KNOWLEDGE/releases/v0.1.36.md)。

## [v0.1.35](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.35) — 2026-11-01

### 概览

本版更新了各客户端的「源代码」入口，并整理了项目文档。

### 用户可见变化

- Apple、Android 和桌面客户端的「源代码」链接改指 JiejieBox 内核仓库。
- 仓库加入更新日志，并补齐 DNS、配置和性能设计说明。

### 升级与配置

本版没有内核 Go 源码改动。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.35) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.35.md)。

## [v0.1.34](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.34) — 2026-10-29

### 概览

本版更新了客户端与依赖，并固定订阅请求使用的 User-Agent。

### 用户可见变化

- 相关订阅请求使用 `sing-box/1.15.0` 作为 User-Agent。
- 同一轮更新了 Apple、Android 和桌面客户端。

### 升级与配置

如果订阅服务端按 User-Agent 返回不同内容，请确认新标识仍能取得预期配置。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.34) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.34.md)。

## [v0.1.33](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.33) — 2026-10-28

### 概览

本版更新了发布版本标识。

### 用户可见变化

- 从 tag 树看，内核源码、依赖及客户端与 v0.1.32 相同。

### 升级与配置

没有配置变更。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.33) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.33.md)。

## [v0.1.32](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.32) — 2026-10-28

### 概览

本版修正了访问端点自身隧道地址时的流量归属。

### 用户可见变化

- 对支持接入本地 TUN 栈的端点，访问其隧道地址时由本地栈应答并计入流量。
- OpenVPN 和 OpenConnect 端点继续沿用原处理方式。

### 升级与配置

端点已有的 `system: true` 保持原处理方式。省略 `system` 或设为 `false` 时，本版可由本地 TUN 栈处理对应端点的本地流量。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.32) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.32.md)。

## [v0.1.31](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.31) — 2026-10-28

### 概览

本版修正了 TUN 切网复位和 kTLS 关闭时的数据处理。

### 用户可见变化

- 接口变化触发 TUN 复位时，交接不会漏掉唤醒。
- 修复 kTLS 关闭通知附近的数据尾部丢失。

### 升级与配置

QUIC 可设置 `initial_packet_size_ceiling` 来限制初始包大小。TUIC 出站算出路径上限时会自动应用该限制并关闭路径 MTU 探测。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.31) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.31.md)。

## [v0.1.30](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.30) — 2026-10-28

### 概览

本版修正了双栈地址选择，以及 macOS 唤醒后可能继续借用失效连接的问题。

### 用户可见变化

- 并行拨号按 IPv4 映射地址的实际地址族应用偏好，报文路径也采用同一偏好。
- macOS 合盖后在原网络唤醒时，可以触发连接池复位。

### 升级与配置

本版没有新增配置字段。Naive 出站的 schema 已对齐运行时一直使用的 `username` 和 `password` 小写键名。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.30) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.30.md)。

## [v0.1.28](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.28) — 2026-10-27

### 概览

本版改善 Wi-Fi 与蜂窝网络之间切换时的连接恢复。

### 用户可见变化

- 默认接口切换时，旧连接会按实际中断情况回收。
- UDP 流只有收到对端数据才会刷新存活，避免只有发包的旧流一直占用连接。

### 升级与配置

本版没有新增字段或默认值变化，切网恢复逻辑随升级生效。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.28) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.28.md)。

## [v0.1.27](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.27) — 2026-10-26

### 概览

本版减少双栈探测中只有一个地址族有结果时的错误日志。

### 用户可见变化

- 域名有 A 或 AAAA 其中一种记录时，另一族没有答案不会在这条探测路径上制造错误级日志。

### 升级与配置

配置无需因这项日志变化而调整。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.27) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.27.md)。

## [v0.1.26](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.26) — 2026-10-25

### 概览

本版将默认仪表板改回 JiejieBox 的构建。

### 用户可见变化

- 未指定仪表板下载地址时，使用项目自己的面板归档。

### 升级与配置

如需继续使用自定义仪表板，请保留显式设置的 `download_url`。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.26) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.26.md)。

## [v0.1.25](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.25) — 2026-10-25

### 概览

本版更换 TUN 栈、扩展协议，并移除一项旧规则动作。

### 用户可见变化

- TUN 改用 sing-tun 的 Go TCP/IP 栈，移除 gVisor 依赖。
- 新增 MASQUE 端点及 tailcat 入站和出站。

### 升级与配置

旧规则中的 `action: "direct"` 会在本版报错。升级前请检查并按配置文档修改这些规则。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.25) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.25.md)。

## [v0.1.24](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.24) — 2026-10-22

### 概览

本版让已半关闭且对端消失的连接可以被回收。

### 用户可见变化

- 一端结束发送后，仍存活的方向可以继续传输。对端消失时，半关闭的连接会释放。

### 升级与配置

本版没有新增配置。半关闭流的回收规则随升级生效。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.24) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.24.md)。

## [v0.1.23](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.23) — 2026-10-21

### 概览

本版收紧 ShadowTLS 入口的认证前读取，并修正握手失败后的清理。

### 用户可见变化

- 慢速连接在认证前不能无限占用读取资源。
- 握手目标连接超时会报告故障，握手遗留的连接会被清理。

### 升级与配置

本版没有新增配置。认证前读取限制随升级生效。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.23) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.23.md)。

## [v0.1.22](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.22) — 2026-10-21

### 概览

本版调整启动校验，并让 Naive 可以选择从 HTTP/3 回退到 HTTP/2。

### 用户可见变化

- 部分能力缺口在启动时会给出警告，结构性配置错误仍会阻止启动。
- macOS 可以在选中的配置上查看订阅配额。

### 升级与配置

需要 Naive 的 HTTP/3 回退时请使用本版的可选配置，具体字段见版本页。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.22) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.22.md)。

## [v0.1.21](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.21) — 2026-10-20

### 概览

本版引入 Mieru，并让客户端按本机网络实际情况报告 IPv6 可用性。

### 用户可见变化

- Mieru 支持客户端和服务端，以及可选的 TCP/UDP 传输回退。
- 本机 IPv6 状态可以传递给 Apple 客户端。

### 升级与配置

需要 Mieru 时，按本版文档为相应入站或出站添加配置。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.21) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.21.md)。

## [v0.1.20](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.20) — 2026-10-18

### 概览

本版统一客户端品牌，并修正了部分流没有应用候选准入策略的问题。

### 用户可见变化

- 未连接的报文流也会应用候选准入策略，取消后的连接设置不会迟到启动。
- macOS 应用和 Windows 客户端使用 JiejieBox 名称。

### 升级与配置

本版没有新增配置。候选准入策略自动用于相应流量。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.20) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.20.md)。

## [v0.1.19](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.19) — 2026-10-17

### 概览

本版减少设备睡眠期间的后台唤醒。

### 用户可见变化

- 设备睡眠时，DNS 乐观刷新和仪表板下载不会触发唤醒。

### 升级与配置

本版没有新增配置。睡眠期间暂停后台刷新的行为随升级生效。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.19) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.19.md)。

## [v0.1.18](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.18) — 2026-10-17

### 概览

本版修正双栈策略被部分解析路径绕过的问题。

### 用户可见变化

- 严格地址族策略在解析和绕过路径上都生效。
- 拨号与嗅探失败报告会给出对应流和目的地。

### 升级与配置

没有新增配置字段，已有严格地址族设置会按修正后的规则应用。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.18) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.18.md)。

## [v0.1.17](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.17) — 2026-10-17

### 概览

本版让重启后还能识别已退役的 Fake-IP 地址，并修正 Windows 安装路径。

### 用户可见变化

- 刚重启或换过地址段时，旧客户端持有的 Fake-IP 地址可以被识别，避免误当普通 IP 转发。
- Windows 安装器可以沿用上一版的数据目录。

### 升级与配置

Windows 覆盖安装可继续使用原有数据目录。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.17) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.17.md)。

## [v0.1.16](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.16) — 2026-10-17

### 概览

本版新增 DNS 广告拦截动作，并调整双栈拨号和 XHTTP 上传。

### 用户可见变化

- DNS 规则的 `adblock` 就地返回 NXDOMAIN，不发出上游查询。
- 缺少可用全局 IPv6 的 Windows 主机可跳过已确认不可用的全局 IPv6 尝试。
- XHTTP 会把排队写入合为一批上传。

### 升级与配置

使用 XHTTP 时请检查 `sc_max_each_post_bytes` 和 `h_keep_alive_period`。前者用于限制单批大小，后者设为 `0` 时采用默认间隔。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.16) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.16.md)。

## [v0.1.10](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.10) — 2026-10-15

### 概览

本版修正了纯选择组中的直连快路以及 Windows 后台服务启动。

### 用户可见变化

- 纯选择组最终选到真正的 `direct` 叶子时，可以继续使用直连快路。
- WinTrust 的证书时间类错误不会单独让后台服务拒绝启动内核。

### 升级与配置

依赖 `fast_path: false` 禁用快路的用户需检查纯选择组配置。本版在上述直连形态下不再以它作为否决条件。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.10) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.10.md)。

## [v0.1.9](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.9) — 2026-10-14

### 概览

本版修正了发布附件漏传仍能公开的问题。

### 用户可见变化

- 本版没有用户可见的内核行为变化。

### 升级与配置

内核配置无需迁移。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.9) 有 7 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.9.md)。

## [v0.1.8](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.8) — 2026-10-14

### 概览

本版按策略组授权直连快路，并修复 Windows 自签证书过期后的启动问题。

### 用户可见变化

- 同一个直连节点经不同策略组可以使用不同的快路设置。
- Windows 自签证书过期不再单独阻止后台服务启动内核。

### 升级与配置

`fast_path` 按纯选择组配置，可用于 `selector` 和 `urltest`。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.8) 有 6 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.8.md)。

## [v0.1.6](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.6) — 2026-10-12

### 概览

本版新增 XHTTP 客户端、REALITY 混合密钥份额和 DNS 分组。

### 用户可见变化

- XHTTP 客户端支持 `packet-up`、`stream-up`、`stream-one` 和 `auto`。
- REALITY 可以配置 `X25519MLKEM768`，DNS 分组可选择稳定、最快或并行策略。

### 升级与配置

XHTTP 本版只提供客户端传输。需要 v0.1.6 内核的 Windows 用户请留意，本版桌面安装器内仍是 v0.1.5 的核心。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.6) 有 9 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.6.md)。

## [v0.1.5](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.5) — 2026-10-07

### 概览

本版调整了设备休眠与解锁时的资源回收和任务恢复。

### 用户可见变化

- 关闭屏幕后不会立即清空连接池。
- 解锁后优先恢复业务，再分批恢复健康检查、统计和订阅刷新。

### 升级与配置

无需为休眠行为修改配置。现有记录没有真机耗电对照。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.5) 有 4 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.5.md)。

## [v0.1.4](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.4) — 2026-10-07

### 概览

本版改善 Wi-Fi 与蜂窝切换时旧连接的回收方式。

### 用户可见变化

- 轻微变化时，旧连接可以先排空。持续中断时再分批回收和重连。
- 设备已暂停且离线时，网络变化处理推迟到唤醒。

### 升级与配置

本版没有新增配置项。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.4) 有 3 项附件。详见[版本知识页](KNOWLEDGE/releases/v0.1.4.md)。

## [v0.1.3](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.3) — 2026-10-07

### 概览

本版新增上行流量限速和按流选节点的负载均衡。

### 用户可见变化

- 设置上行速率后，多条流共用同一上行预算。
- 双栈 DNS 可以先用先返回的地址，稍后返回的地址仍能参加拨号。

### 升级与配置

通过 `route.traffic_scheduler.upload_rate` 启用上行限速。新能力只能在本项目支持的构建中使用。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.3) 有 3 项附件。内核下载面为 Linux amd64 和 macOS arm64。详见[版本知识页](KNOWLEDGE/releases/v0.1.3.md)。

## [v0.1](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1) — 2026-09-30

### 概览

这是 JiejieBox 的首个公开版本。

### 用户可见变化

- Native Naive 服务端和 MASQUE CONNECT-IP 已包含在本版。
- TUN 默认走 sing-tun 的 Go 栈。

### 升级与配置

首个公开版没有上一正式版本可供比较。

### 下载与版本详情

[本版 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1) 有 3 项附件。提供 Linux amd64、macOS arm64 内核包和 `SHA256SUMS`。详见[版本知识页](KNOWLEDGE/releases/v0.1.md)。
