# JiejieBox 更新日志

按 GitHub 正式发布时间倒序排列，日期采用 UTC。每版与上一公开正式版比较。主仓统计包含合并带入的历史，Go 依赖统计覆盖[项目跟踪的仓库](FORK_REPOSITORIES.md)，各模块按实际消费版本比较，同仓新增提交取并集，Cronet 包括根模块、聚合包和原生库。客户端与内嵌 Dashboard 分列，均统计新端独有提交。

[当前配置](docs/FORK-CONFIGURATION.md) · [版本索引与未发布标签](KNOWLEDGE/releases/README.md) · [早期详细记录](docs/archive/2026-10-dev-cycle/CHANGELOG-DETAIL-2026-11-01.md)

## [v0.1.63](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.63) — 2026-12-15

> 主仓 39 个提交 · Go 依赖无 pin 变化 · Android 53 · Apple 50 · Desktop 8 · Dashboard 5

### libbox 与客户端升级

- 内核与 Android、Apple、Satelite 一起从 gomobile/gobind 迁到 `sing-ffi`。代理配置格式保持不变。自行集成 libbox 的应用需要重新生成绑定并同步更新调用代码，旧绑定不能直接搭配新库。
- 连接管理改用 `Get`、`Query`、`Events` 分别获取单条、查询列表和订阅批量事件。LocalDNS 改为异步调用，TUN 选项和配置恢复接口改用新的值类型契约。

### 平台交付

- SFA 同步更新两个 ABI 的绑定。Apple 通过 SwiftPM 引入 Libbox，保留自签与本地回环配置。iOS 和 macOS 已上传 TestFlight，测试组可用性尚未确认。
- 桌面端内嵌 Dashboard 的分组页显示完整出站名，可从组标题或折叠网格展开和收起成员。
- [Satelite 同版 APK](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.63) 已独立发布，提供 arm64-v8a 和 x86_64。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.63) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.63/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.63/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.63.md)

## [v0.1.62](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.62) — 2026-12-15

> 主仓 244 个提交 · Go 依赖 4 仓，新增侧共 134 个独有提交 · Android 4

### VPN、认证与路由

- 新增 IKEv2 endpoint 及 DNS 支持，自行构建需开启 `with_ikev2`。认证用户信息可随入站转交和流量判断传递，IKEv2、OpenVPN、MASQUE 可按用户分配地址池和路由。
- MASQUE 可配置静态地址、协议选项、H2 CONNECT 与 Capsule。WireGuard 改进网络恢复后的重试，MPTCP 拨号覆盖双栈路径。

### 传输与客户端

- 修复 VLESS Vision 与新版 sing-vmess 的回调接口不兼容问题，并接入双向 splice 修订。同步调整 HTTP/2、gRPC-lite 和 SOCKS5 UDP 中继。
- Darwin 更新本地 DNS 处理，libbox 补充多语言日志。Android 配套更新内核绑定，集成时应使用同版库。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.62) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.62/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.62/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.62) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.62.md)

## [v0.1.61](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.61) — 2026-12-13

> 主仓 588 个提交 · Go 依赖 4 仓，新增侧共 302 个独有提交 · Android 32 · Apple 3

### 连接与转发

- 修复 HTTP/2 预留请求槽后、实际发送前收到 GOAWAY 的竞态，符合重试条件的请求会重新选择连接。Darwin 原生 UDP over TCP 写包时为协议头预留空间。
- TUN 分别判断 IPv4 和 IPv6 路由范围，只配置 IPv4 包含规则时不会连带排除 IPv6。

### FakeIP 与分发

- 持久化失败会报告错误并保留重试，旧批次不能覆盖较新的映射。重启后重新加载已提交记录，降低地址复用时解析到错误目标的风险。
- macOS 图形客户端移至 TestFlight，正式附件保留 arm64 命令行包，取消 GUI DMG。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.61) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.61/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.61/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.61) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.61.md)

## [v0.1.60](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.60) — 2026-12-09

> 主仓 706 个提交 · Go 依赖 9 仓，新增侧共 635 个独有提交 · Android 33 · Apple 26 · Desktop 5

### 上传与隧道

- XHTTP packet-up 新增 `sc_max_inflight_posts`，默认 1。H2/H3 可配置重叠 POST，HTTP/1.1 始终串行。上传失败会取消相关请求，避免重复发送。
- MASQUE 数据报新增实例级共享上传预算。CONNECT-UDP 在目标套接字就绪后才返回成功，客户端也会检查服务端明确给出的 Capsule 协商结果。
- H3 收到 GOAWAY 后停止分配新流，已接受的流可以跑完。只有尚未写出数据且无法再开流时，才换连接重试一次 CONNECT。等待本地建连额度超时不再被判为网络故障。

### QUIC 与协议修复

- 嵌套 QUIC 将外层路径已确认的容量作为包长上限，Hysteria v1 也使用这项信息。TrustTunnel 可以结束发送后继续接收响应。
- 修正 REALITY 伪装记录长度限制和 TUIC 凭证热更新时的间歇认证失败。Naive 启用回退后，主引擎启动失败也可由独立 H2 引擎承接。

### DNS 与 TUN

- FakeIP 地址池耗尽时默认解析失败，防止旧地址被重新分配给其他域名。确需循环复用时显式设置 `exhaustion: "wrap"`。数字形式的 `fallback_delay` 开始提示弃用，建议改写为时长字符串。
- TUN 空闲读任务减少长期持有的缓冲区，macOS 客户端接入原生 TUN。

### 客户端交付

- 首次在主发布页提供 SFA 的 arm64-v8a 和 x86_64 APK，可与原版 SFA 并装。本版另有 macOS GUI DMG。iOS 与 macOS 已上传 TestFlight，处理结果以测试平台为准。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.60) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.60/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.60/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.60) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.60.md)

## [v0.1.59](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.59) — 2026-12-02

> 主仓 149 个提交 · Go 依赖无 pin 变化

### 配置兼容

- `fallback_delay` 开始接受文档中的时长字符串，例如 `"300ms"`。已有的数字写法仍可读取，本版尚未对其发出弃用提示。

### DNS 与隧道

- 换网时保留仍有效的 DHCP 服务器，libbox 上报实际生效的 DNS 模式。TUN 在路由判断前处理来自链路本地地址的 DNS 请求。
- REALITY 回退遵守握手超时。WireGuard 不再给每条隧道内 TCP 连接强制设置 15 秒保活，恢复平台或出站设定。

### Apple 分发

- 签名与 TestFlight 上传纳入发布流程。本轮 iOS 流程受阻，macOS 尚未开始，未确认测试组可用。上游历史的补齐没有带来同等数量的新功能。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.59) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.59/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.59/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.59) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.59.md)

## [v0.1.58](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.58) — 2026-12-01

> 主仓 51 个提交 · Go 依赖 3 仓，新增侧共 15 个独有提交

### DNS 启动与服务停止

- 在组件开始解析前准备好 DNS 缓存和网络管理器，避免启动后的首批请求跳过缓存。
- 路由和协议关闭时等待已取消的任务退出。Naive 引擎的创建和关闭也按生命周期协调，原生引擎按需启动，减少连续重载时旧资源仍被占用的问题。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.58) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.58/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.58/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.58) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.58.md)

## [v0.1.57](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.57) — 2026-11-29

> 主仓 270 个提交 · Go 依赖 4 仓，新增侧共 19 个独有提交

### 路由与 FakeIP

- 批量处理路由决策时丢弃被较新结果取代的操作。连接退出前提前开放重连窗口，减少短时间内重新建连时的等待。
- FakeIP 候选使用各自的域名和实际决策标签参与选择，避免多个候选互相覆盖。

### HTTP/3 与 TLS

- 调整 H3 探测的时间预算与失败归属，区分调用方取消和路径故障。TLS 分片与握手资源随请求结束释放。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.57) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.57/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.57/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.57) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.57.md)

## [v0.1.56](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.56) — 2026-11-28

> 主仓 198 个提交 · Go 依赖 5 仓，新增侧共 70 个独有提交 · Apple 2 · Desktop 3 · Dashboard 2

### 内存回收与隧道恢复

- 按实际扩容的缓冲区计算内存开销，双向复制同时增长时也受总预算限制。用户态 AmneziaWG 可释放空闲的重型组件，保留的流再次使用时按需重建。

### 测速显示

- URLTest 将失败的探测明确显示为超时，避免沿用上次成功的延迟值。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.56) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.56/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.56/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.56) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.56.md)

## [v0.1.55](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.55) — 2026-11-20

> 主仓 52 个提交 · Go 依赖 1 仓，新增侧共 3 个独有提交 · Apple 1 · Desktop 1

### 连接复用与证书更新

- TrustTunnel 借出会话时同步登记活跃流，避免被空闲清理误关。AnyTLS 复用前检查网络代次，切网或唤醒后绕开失效会话。
- 证书重载时协调新旧配置切换，并统一两条构建路径的 ClientHello 行为，减少更新前后握手结果不一致的问题。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.55) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.55/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.55/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.55) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.55.md)

## [v0.1.54](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.54) — 2026-11-19

> 主仓 70 个提交 · Go 依赖 1 仓，新增侧共 2 个独有提交

### FakeIP 地址安全

- 缩小地址池时检查整个已分配区间，拒绝与客户端仍持有的旧地址冲突的配置。即使移除 FakeIP 服务器，旧地址也能继续被识别。

### 构建与兼容

- 更新受安全问题影响的依赖，将 Go 模块最低版本提高到 1.26.0。继续保留既有 TLS ClientHello 的默认密钥份额行为。

### 连接池与订阅

- 已关闭的 HTTP 客户端不再重建传输。Naive 回收空闲资源时保留活跃隧道。订阅节点被替换或删除后，新节点不会继承旧测速结果。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.54) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.54/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.54/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.54) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.54.md)

## [v0.1.53](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.53) — 2026-11-18

> 主仓 29 个提交 · Go 依赖无 pin 变化

### iOS 稳定性

- 修复 v0.1.52 升级 Go 后内存采样记录布局不匹配的问题。iOS 隧道扩展收到内存压力通知时可能崩溃，建议使用上一版的用户优先更新。

### 客户端控制

- 加强 libbox 控制通道在断开和取消时的处理，减少客户端等待已经失效的操作。
- 命令套接字增加互斥保护，旧客户端退出时只清理自己的连接。

### 订阅刷新

- 换网导致请求在到达服务器前被拒绝时，远程 Provider 会重试。手动刷新与定时任务冲突时，等待时间按调用方的超时设置计算。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.53) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.53/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.53/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.53) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.53.md)

## [v0.1.52](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.52) — 2026-11-17

> 主仓 19 个提交 · Go 依赖 8 仓，新增侧共 27 个独有提交

### 自行构建与传输兼容

- 官方构建使用 Go 1.27.4。自行编译请同步工具链与发布标签，三个预设档位沿用 `http2legacy`，避免 HTTP/2 包装层与新版标准库不兼容。
- 更新 Cronet 绑定与聚合包。使用本版的 iOS 集成建议升级到 v0.1.53，修复内存压力下的扩展崩溃。
- 关闭 `badlinkname` 的自定义构建不提供 extended CONNECT。依赖该功能的部署请核对构建标签。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.52) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.52/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.52/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.52) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.52.md)

## [v0.1.51](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.51) — 2026-11-15

> 主仓 21 个提交 · Go 依赖无 pin 变化 · Apple 1

### TrustTunnel 断流恢复

- 为 CONNECT 建立设置等待上限。H3 连接仍显示存活却不再响应时，将其从连接池退役，允许开启回退的出站尝试 H2。
- 区分证书或名称不匹配与一般 QUIC 连接故障，避免把可恢复的断流记成身份验证失败。旧网络的失败记录不再影响新网络。

### 切换节点

- 实际选择发生变化时，策略组可取消仍在建连的旧请求。已经建立的连接继续遵循原有中断策略。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.51) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.51/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.51/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.51.md)

## [v0.1.50](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.50) — 2026-11-14

> 主仓 89 个提交 · Go 依赖 4 仓，新增侧共 8 个独有提交 · Apple 27 · Desktop 1 · Dashboard 1

### 日志默认值

- 未指定日志级别时使用 `info`。若需继续查看调试细节，请显式设置 `log.level`。本轮记录的上游审阅历史没有整体替换当前实现。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.50) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.50/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.50/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.50.md)

## [v0.1.49](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.49) — 2026-11-14

> 主仓 6 个提交 · Go 依赖 1 仓，新增侧共 3 个独有提交 · Apple 2

### Apple 远程配置

- Apple 客户端补全远程配置更新报告。更新后可同时查看两部分结果，避免界面只显示一半信息。内核协议和路由行为保持不变。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.49) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.49/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.49/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.49.md)

## [v0.1.48](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.48) — 2026-11-14

> 主仓 56 个提交 · Go 依赖 2 仓，新增侧共 7 个独有提交

### 并发建连与 QUIC

- HTTP/3 握手、XHTTP 的 H3 连接池和 QUIC 传输在创建真实连接时统一申请额度。AnyTLS 首批并发流也受相同限制，已有会话仍可复用。
- 统一多条 QUIC 路径的拥塞控制选择，减少相同设置在不同传输中产生的行为差异。
- HTTP 和 MASQUE 入站开始应用 `quic_congestion_control`。它与 `bbr_profile` 同时设置会导致加载失败，升级前请只保留一项。
- DNS 查询也受并发额度约束。本地排队造成的失败不会直接记为代理节点故障。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.48) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.48/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.48/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.48.md)

## [v0.1.47](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.47) — 2026-11-13

> 主仓 24 个提交 · Go 依赖无 pin 变化

### 移动端协议支持

- 移动端共享构建补齐 `with_trusttunnel` 和 `with_awg`，修复 Apple Libbox 加载相关配置时报协议未编入的问题。使用这两种配置的移动端集成请更新配套库。

### 握手与探测

- TrustTunnel 和 Naive 双传输入站分别为 TCP、QUIC 选择 ALPN。修复 URLTest 并发发布结果时可能重复关闭通道的问题，NXDOMAIN 也不再作为异常错误记录。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.47) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.47/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.47/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.47.md)

## [v0.1.46](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.46) — 2026-11-13

> 主仓 14 个提交 · Go 依赖无 pin 变化

### TrustTunnel 回退

- 使用 `quic: true` 的出站新增 `quic_fallback_to_h2`，默认关闭。同一节点需同时提供 H3 和 H2。启用后，H3 建连失败或超时可改走 H2。
- 冷却期间新会话直接用 H2，到期后由新请求重试 H3。换网会清除判断，已建立的流不会迁移或重放。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.46) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.46/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.46/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.46.md)

## [v0.1.45](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.45) — 2026-11-13

> 主仓 818 个提交 · Go 依赖 8 仓，新增侧共 152 个独有提交 · Android 7 · Apple 45 · Desktop 13 · Dashboard 11

### 新协议与传输

- TrustTunnel 入站和出站支持 H2 或 H3，可在隧道内承载 TCP、UDP。入站 `network` 选择外层监听，出站 `quic` 选择 H3。本版选择 H3 后不会自动切到 H2。
- 在现有 WireGuard endpoint 上配置 AmneziaWG 3.x/3.1，继续共用设备、peer 和路由。自编译分别需要 `with_trusttunnel`、`with_awg`。移动端 Libbox 要使用补齐这两个标签的 v0.1.47 或后续版本。
- Naive 回退到 H2 时改用关闭 QUIC 的独立引擎。Hysteria2、TUIC 首次建立会话时可让两种地址族竞争，分别记录结果。

### DNS、规则与策略组

- 双栈候选按地址族交错进入拨号队列，过期网络的结果不再更新当前偏好。DNS 查询历史可查看实际应答端点并按需清空。
- 路由动作 `resolve` 新增 `match_only`，可先用 IP 规则判断去向，再把原域名交给代理。大批 `domain_keyword` 预先编译，远程规则集通过校验后再切换。
- `selector`、`urltest` 和 `loadbalance` 可用 `hidden` 隐藏辅助组，路由引用仍然有效。URLTest 可开启 `failover`，平时只测稳定成员，失败后扩大探测范围。默认仍测全组，相同测量可共享结果。

### 并发与内存

- 多个 XHTTP packet-up 流共用同一内核实例的上传字节预算。TUN 和 UDP 队列也按字节限额，双向转发缓冲扩容前都要检查可用空间。
- 新建 QUIC 连接或 AnyTLS 会话时才计入创建额度。等待同一会话的请求可以共享一次建连，单个等待者取消不会中断其他请求。

### 配置、诊断与客户端

- 配置更新会保存最近一次成功应用的内容，失败时可恢复。应用、重载和选择节点各自带请求标识，客户端能区分当前操作的回执与迟到的旧结果。
- 主动诊断按实际路由目标拨号，展示 DNS 决策和协议握手进度。Android、Apple、桌面端和内嵌 Dashboard 同步更新，集成时请配套升级。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.45) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.45/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.45/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.45.md)

## [v0.1.44](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.44) — 2026-11-07

> 主仓 17 个提交 · Go 依赖无 pin 变化 · Apple 1

### 订阅更新与链式代理

- 仅含 Provider 节点的组可以作为 `detour`。订阅未加载时按等待处理，避免启动检查误判代理链断裂。
- 同名节点更新时，正在拨号的请求持有旧节点租约，新请求使用替换后的节点。TUN 本地回环也能识别 IPv4 映射地址。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.44) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.44/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.44/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.44.md)

## [v0.1.43](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.43) — 2026-11-07

> 主仓 8 个提交 · Go 依赖无 pin 变化

### 外部订阅

- 新增顶层 `providers`，可从远程订阅、本地文件或内联配置导入节点。选择组和 URLTest 可指定来源或使用 `use_all_providers`，再用 `include`、`exclude` 筛选成员。
- 订阅尚未下载时可保留静态节点兜底，更新订阅无需逐个改写组成员。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.43) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.43/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.43/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.43.md)

## [v0.1.42](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.42) — 2026-11-07

> 主仓 18 个提交 · Go 依赖无 pin 变化 · Apple 17

### Apple 配置与版本识别

- Apple 客户端更新配置切换、隧道设置及命令失败提示。Libbox 版本串改由冻结源码确定，方便排查客户端与内核是否配套。本版没有改动内核 Go 代码。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.42) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.42/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.42/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.42.md)

## [v0.1.39](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.39) — 2026-11-05

> 主仓 157 个提交 · Go 依赖 2 仓，新增侧共 63 个独有提交 · Apple 17

### iOS 安装与本地回环

- 正式附件首次提供未签名 IPA。自签环境可通过本地回环和主机路由把流量交回隧道，安装前需自行完成签名。

### 并发建连

- 新 TLS 握手和 AnyTLS 会话按进程内存压力限制并发创建。大量请求同时到达时，优先使用已有会话，减少短时内存峰值。

### 连接与诊断

- 设备地址变化时中断旧 UDP 套接字，DNS 冷启动建连移出收包路径。Apple 容器目录过深时，控制通道可以改用更短的临时路径。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.39) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.39/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.39/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.39.md)

## [v0.1.37](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.37) — 2026-11-02

> 主仓 44 个提交 · Go 依赖 2 仓，新增侧共 9 个独有提交

### Linux 默认值

- Linux TCP 监听默认关闭 MPTCP。依赖多路径监听的部署需要显式开启 `tcp_multi_path`，管理和调试入口使用普通 TCP。

### 协议修复

- Naive 服务端收到无效的 H2/H3 CONNECT 时返回 400。XHTTP stream-up 的上传被拒绝后立即报告失败，避免下载端一直等待。
- 修复 VLESS Vision 切换直写后的连接关闭问题。Mieru 写入不再附带意外的读取期限，改善写完较久才读响应的应用。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.37) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.37/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.37/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.37.md)

## [v0.1.36](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.36) — 2026-11-01

> 主仓 2 个提交 · Go 依赖无 pin 变化

### Apple 打包

- 冻结版本后即可并行准备 Apple 归档，macOS 可跟随同一轮构建提前打包。此调整不改变内核或配置，也不代表测试组已经收到版本。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.36) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.36/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.36/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.36.md)

## [v0.1.35](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.35) — 2026-10-31

> 主仓 72 个提交 · Go 依赖无 pin 变化 · Apple 2 · Desktop 1 · Dashboard 1

### 客户端源码入口

- 客户端的源码链接改指 JiejieBox 仓库，便于核对所用分支和提交问题。内核 Go 代码保持不变。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.35) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.35/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.35/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.35.md)

## [v0.1.34](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.34) — 2026-10-29

> 主仓 41 个提交 · Go 依赖 1 仓，新增侧共 6 个独有提交 · Android 29 · Apple 17 · Desktop 2 · Dashboard 2

### 构建与客户端配套

- 打标签前冻结 Go 依赖、客户端和桌面端内嵌的 Dashboard 版本。重新构建同一版本时可以从源码锁找到对应组合，避免客户端分支继续前移导致版本混用。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.34) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.34/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.34.md)

## [v0.1.33](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.33) — 2026-10-28

> 主仓 1 个提交 · Go 依赖无 pin 变化

### 版本标识

- 仅更新发布版本号。内核、依赖和客户端源码沿用 v0.1.32，无需调整配置。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.33) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.33/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.33.md)

## [v0.1.32](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.32) — 2026-10-28

> 主仓 95 个提交 · Go 依赖 1 仓，新增侧共 3 个独有提交 · Apple 1

### 隧道本机地址

- 发往 endpoint 自身隧道地址的流量改由本地 TUN 栈应答。例如访问 WireGuard 隧道内的本机 DNS 地址时，无需操作系统另行持有该地址。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.32) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.32/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.32.md)

## [v0.1.31](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.31) — 2026-10-28

> 主仓 15 个提交 · Go 依赖 4 仓，新增侧共 4 个独有提交

### TUN 与 kTLS

- TUN 启动后每次接口更新都触发复位，修复复位过程中错过唤醒、长时间没有流量的问题。
- kTLS 读取末尾同时遇到数据和错误时，先交付已读字节，再报告错误，避免文件尾部被截断。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.31) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.31/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.31.md)

## [v0.1.30](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.30) — 2026-10-27

> 主仓 27 个提交 · Go 依赖无 pin 变化 · Android 1

### 双栈选择与 macOS

- 并行拨号依据配置偏好和实际可用地址排序，先将 IPv4 映射地址还原为 IPv4。UDP 与 TCP 使用一致的地址族偏好。
- macOS 从睡眠恢复后复位网络状态，重新确定可用接口。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.30) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.30/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.30.md)

## [v0.1.28](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.28) — 2026-10-27

> 主仓 5 个提交 · Go 依赖无 pin 变化 · Apple 1

### Wi-Fi 与蜂窝网络交接

- 先发布新的默认接口，再通知各组件恢复。跨接口切换时立即关闭旧数据报流，避免继续向已经失效的路径发包。
- 只有下行响应才会续期这类流，应用反复重发也不会让失效映射一直存活。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.28) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.28/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.28.md)

## [v0.1.27](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.27) — 2026-10-25

> 主仓 3 个提交 · Go 依赖无 pin 变化

### 双栈探测

- 域名只有 A 或只有 AAAA 记录时，另一族的空答案按正常结果处理。有效地址仍参与拨号，日志不再反复报错。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.27) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.27/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.27.md)

## [v0.1.26](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.26) — 2026-10-25

> 主仓 2 个提交 · Go 依赖 2 仓，新增侧共 4 个独有提交 · Apple 1

### 默认仪表板

- 恢复 JiejieBox 构建的 Dashboard 下载地址。沿用默认仪表板设置时会获取项目配套的前端。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.26) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.26/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.26.md)

## [v0.1.25](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.25) — 2026-10-25

> 主仓 253 个提交 · Go 依赖 6 仓，新增侧共 328 个独有提交 · Desktop 13

### 旧配置迁移

- 规则动作不再接受 `action: "direct"`。请改用 `route` 动作并指定 direct 类型的出站标签。重复的出站标签也会被拒绝。
- TUN 的 `stack` 已弃用，旧值会触发提示，建议删除。默认数据面使用 sing-tun 自研 TCP/IP 栈，不能再靠该字段切回旧栈。

### TUN 与协议

- Forward NAT 补齐 UDP 映射和 IP 分片处理，修复已接收 TCP 连接滞留在流表的问题。Windows 和 Linux 同步修正接口路由。
- MASQUE 以 endpoint 形式提供客户端和服务端配置。新增 tailcat 入站、出站和生成命令，HTTP 出站重做请求复用与错误处理。

### 规则与内存

- 路由和 DNS 规则可以按 `dns_server_address`、`dns_search_domain` 判断当前网络。命中缓存的答案也执行 DNS 地址过滤。
- 并行拨号按解析顺序错开尝试。重载后重新判断内存压力，关闭不再被引用的出站和 DNS 服务器的空闲连接。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.25) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.25/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.25.md)

## [v0.1.24](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.24) — 2026-10-22

> 主仓 19 个提交 · Go 依赖无 pin 变化

### TCP 半关闭

- 对端消失后回收残留的半关闭连接。无法直接观察底层状态时采用有上限的等待，直连路径也会检查连接是否仍然存活。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.24) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.24/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.24.md)

## [v0.1.23](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.23) — 2026-10-21

> 主仓 7 个提交 · Go 依赖无 pin 变化

### ShadowTLS 入站

- 限制认证前可读取的数据量并清理超时的握手目标连接，避免慢连接或中途退出的请求长期占用服务端资源。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.23) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.23/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.23.md)

## [v0.1.22](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.22) — 2026-10-20

> 主仓 85 个提交 · Go 依赖 2 仓，新增侧共 6 个独有提交 · Apple 5

### 启动检查与隧道

- 部分运行环境能力不足改为启动警告，配置结构错误仍会阻止启动。升级后请查看警告确认所选路径可用。
- Naive 出站可选择在 H3 建连失败时改用 H2，默认关闭。MASQUE 补充四层 CONNECT-UDP 支持。

### macOS 订阅

- 配套 macOS 客户端在当前选中的配置上显示订阅剩余额度。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.22) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.22/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.22.md)

## [v0.1.21](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.21) — 2026-10-19

> 主仓 116 个提交 · Go 依赖 4 仓，新增侧共 10 个独有提交 · 首次引入 Mieru，无旧端可比 · Apple 1

### Mieru 与双栈

- 新增 Mieru 入站和出站，支持 TCP、UDP 底层传输。出站可配置主备传输及冷却时间，切换偏好只影响新会话。
- 应用可见的 IPv6 能力改由本机网络状态判断，Apple 客户端同步传递网络信息，避免在单栈环境继续返回不可达候选。

### 数据报

- Hysteria2 和 TUIC 发送数据报时可直接移交已有载荷缓冲，减少发送前复制。

### 规则集

- 远程规则集在读取过程中检查校验和，能识别末尾被截断的下载，避免启用不完整的规则。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.21) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.21/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.21.md)

## [v0.1.20](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.20) — 2026-10-17

> 主仓 36 个提交 · Go 依赖无 pin 变化 · Apple 6 · Desktop 1

### 逐流拨号与客户端

- 每条流在开始时固定候选筛选策略，未连接的 UDP 发送也应用地址族限制。取消建连后，迟到的结果不会再作为成功连接交付。
- macOS 应用和 Windows 客户端统一使用 JiejieBox 名称。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.20) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.20/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.20.md)

## [v0.1.19](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.19) — 2026-10-17

> 主仓 12 个提交 · Go 依赖无 pin 变化

### 设备休眠

- 暂停期间推迟 DNS 乐观刷新和 Dashboard 下载，减少后台任务唤醒设备。恢复后再处理待执行的工作。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.19) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.19/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.19.md)

## [v0.1.18](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.18) — 2026-10-17

> 主仓 54 个提交 · Go 依赖无 pin 变化

### 双栈与路由报告

- 直连快路也遵守地址族限制，已经排除的候选不会在后续步骤被重新加入。拨号或探测失败时，路由报告标出实际失败目标。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.18) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.18/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.18.md)

## [v0.1.17](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.17) — 2026-10-17

> 主仓 26 个提交 · Go 依赖无 pin 变化 · Desktop 13

### FakeIP 与桌面升级

- 把退役的 FakeIP 地址段记录到磁盘。更换地址池并重启服务后，客户端缓存中的旧地址仍能被识别，避免误当成普通目标直连。
- Windows 安装器沿用旧版数据目录，升级后继续读取已有配置。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.17) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.17/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.17.md)

## [v0.1.16](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.16) — 2026-10-16

> 主仓 118 个提交 · Go 依赖 1 仓，新增侧共 2 个独有提交 · Desktop 17 · Dashboard 1

### 双栈与 DNS

- 当系统明确只有链路本地 IPv6 地址、没有可用公网路径时，跳过无效的公网 IPv6 尝试。DNS 新增 `adblock` 动作，可在解析阶段拦截匹配域名。

### XHTTP

- packet-up 合并连续的小块上传，减少频繁发出小请求的开销。

### TUN 与 Naive

- 修复 IPv6-only 环境下系统栈停止接受连接的问题。Windows 对可恢复的读取错误继续收包。
- Naive 结束发送后可以继续读取响应，避免半关闭意外中断整条连接。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.16) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.16/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.16.md)

## [v0.1.10](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.10) — 2026-10-14

> 主仓 17 个提交 · Go 依赖无 pin 变化

### 直连与 Windows

- 修复 direct 藏在未配置 `fast_path` 的透明选择组后就失去快路的问题。显式设置的组策略仍然生效。
- Windows 后台服务补充处理 WinTrust 返回的时间错误码，避免同类证书时间问题在不同系统上产生不同结果。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.10) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.10/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.10.md)

## [v0.1.9](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.9) — 2026-10-14

> 主仓 4 个提交 · Go 依赖无 pin 变化

### 发布与下载

- 打包和发布共用一份附件清单，先在草稿中检查产物再公开，减少缺包或混入旧包的情况。运行时行为沿用上一版。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.9) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.9/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.9.md)

## [v0.1.8](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.8) — 2026-10-14

> 主仓 177 个提交 · Go 依赖 1 仓，新增侧共 30 个独有提交 · Apple 11 · Desktop 2 · Dashboard 4

### 直连与桌面服务

- `selector` 和 `urltest` 可用 `fast_path` 控制直连快路。同一个 direct 出站通过不同组时，可以分别允许或禁止绕过常规转发。
- Windows 后台服务调整证书有效期错误处理，减少因时间校验导致的启动失败。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.8) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.8/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.8.md)

## [v0.1.6](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.6) — 2026-10-12

> 主仓 602 个提交 · Go 依赖 5 仓，新增侧共 45 个独有提交 · Android 2 · Apple 201

### XHTTP、REALITY 与 VLESS

- 加入 XHTTP 客户端传输，可选 `packet-up`、`stream-up`、`stream-one` 或 `auto`，覆盖 HTTP/1.1、H2 和 H3。本版不提供 XHTTP 入站。
- REALITY 支持 X25519MLKEM768 混合密钥份额，首包分片设置也能作用于握手。VLESS 增加应用层加密与 Vision 适配，启用前需核对对端参数。

### 链式代理与 DNS

- 启动时可沿代理链检查最终拨号出口，按嵌套封装开销计算可用 MTU。HTTP CONNECT 可把目标域名交给下游解析，避免本地抢先选定地址。
- DNS 新增 `group`，可优先沿用可用成员、选择最快响应或并行查询。负载均衡可显式启用故障切换，每条流最多更换一次成员。

### 升级与下载

- 启动前请检查负载均衡标签是否重复、传输依赖是否齐全。WireGuard 指定监听端口却无法绑定时会报告错误。
- 新增 Android arm64 内核包。Windows 安装器沿用 v0.1.5 内核，需要本版传输功能时请选 v0.1.6 的 Windows 命令行包。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.6) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.6/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.6.md)

## [v0.1.5](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.5) — 2026-10-07

> 主仓 21 个提交 · Go 依赖无 pin 变化 · Apple 4

### 移动端耗电

- 区分活跃、静默、深度空闲与唤醒阶段。熄屏时保留仍可复用的连接池，恢复时分批启动后台工作，减少集中重连。

### Windows 下载

- 新增 Windows amd64 命令行压缩包，解压后可直接使用内核。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.5) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.5/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.5.md)

## [v0.1.4](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.4) — 2026-10-07

> 主仓 33 个提交 · Go 依赖 1 仓，新增侧共 1 个独有提交 · Apple 7

### 网络切换

- 默认路径变化时让旧连接逐步排空，网络中断时加快回收。设备暂停期间推迟通知，恢复后分批处理，减少同时重连。
- 同步 Forward NAT 的转发调整，使地址转换与接口变化按同一生命周期处理。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.4) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.4/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.4.md)

## [v0.1.3](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.3) — 2026-10-06

> 主仓 406 个提交 · Go 依赖 3 仓，新增侧共 20 个独有提交 · Apple 68

### 上传与负载均衡

- 在 `route.traffic_scheduler.upload_rate` 设置总上传速率，让多条连接共享出口带宽。`loadbalance` 出站按流选成员，已建立的流继续使用原节点。

### DNS 与设备网络

- 解析和双栈拨号按网络代次记录结果，换网前返回的旧答案不会继续主导新连接。默认构建移除 `with_gvisor`，模块图仍保留间接依赖。
- 出站可用 `traffic_class` 区分交互与批量流量。URLTest 将历史显示与当前健康状态分开，避免把旧延迟当成本次可用的依据。
- DNS 可以先交付较快返回的地址族，另一族随后加入竞争。确认域名不存在时，不同查询类型可以共用这条否定答案。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.3) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.3/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.3.md)

## [v0.1](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1) — 2026-09-30

> 首次发布

### 首次交付

- 提供 Linux amd64 和 macOS arm64 命令行包及 SHA256SUMS 校验文件。

### 协议与网络

- Native Naive 服务端进入正式构建。MASQUE 的 CONNECT-IP 路径支持接收 DNS 分配和 PREF64 前缀，供隧道内解析与 IPv6 网络使用。
- TUN 默认采用 sing-tun 的 Go 数据路径。默认构建仍含 `with_gvisor`，模块图也保留 gVisor 间接依赖。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.md)
