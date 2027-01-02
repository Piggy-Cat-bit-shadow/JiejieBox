# JiejieBox

> [最新正式发布](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/latest) · [下载与升级](#客户端与命令行内核) · [更新日志](CHANGELOG.md) · [版本知识页](KNOWLEDGE/releases/README.md)

JiejieBox 是基于 [sing-box](https://github.com/SagerNet/sing-box) 开发的跨平台代理内核，面向桌面、移动设备和 Linux 服务端。项目把协议实现、DNS、策略组、链式拨号、TUN 和客户端接入同一套运行时，让一条连接从选路、握手到换网、排空和关闭都有明确的生命周期。双栈网络下，内核结合解析进度、接口能力和近期建连结果安排 IPv4 与 IPv6 的尝试顺序。多协议共享解析、探测与连接资源，转发时尽量移交已有缓冲区，并分别控制突发建连的峰值和设备空闲时的常驻内存。

[平台与下载](#客户端与命令行内核) · [构建档位](#构建档位) · [协议一览](#支持的协议与传输) · [协议实现](#协议如何共用一条网络路径) · [使用与配置](#使用与配置) · [订阅与测速](#订阅与测速) · [iOS 自动回环](#ios-本地回环) · [更新日志](CHANGELOG.md)

[统一生命周期](#统一生命周期与逐流选路) · [双栈优选](#双栈优选与路径恢复) · [DNS 与分流](#dns-查询与域名恢复) · [开发历程](#内核如何演进) · [转发与内存](#转发与内存) · [移动端低功耗](#移动端内存与低功耗) · [连接诊断](#配置恢复与连接诊断) · [上游对照](FORK_REPOSITORIES.md) · [开发与维护](#开发与维护) · [致谢](#致谢) · [许可证](#许可证)

[代理链预检](#代理链预检与动态选路) · [流量接入](#流量接入与规则匹配) · [规则匹配](#规则匹配与规则集优化) · [测速与健康](#测速与节点健康管理) · [策略组与负载均衡](#策略组与逐流负载均衡) · [TUN 数据面](#tun-数据面与跨平台接管) · [资源预算](#资源预算按什么计算) · [内存回收](#内存回收与压力调度) · [内存诊断](#用-power-report-追踪内存变化) · [HTTP 回退](#http-版本回退与请求重试) · [隧道包长](#嵌套隧道与包长) · [规则集与订阅更新](#规则集与订阅更新) · [平台集成](#平台集成与后台服务)

## 客户端与命令行内核

| 平台 | 下载与选择 |
| --- | --- |
| Windows x64 | [安装器与 amd64 命令行包](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/latest) |
| Android | [SFA](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/latest) 与 [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/latest) 均提供 arm64-v8a、x86_64 APK。仅 SFA 提供 Root `auto_redirect` 开关。 |
| macOS 命令行 | [Apple 芯片 arm64](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/latest) |
| macOS 图形客户端 | [自行构建并通过 TestFlight 安装](#自行分发-testflight) |
| iPhone / iPad | 下载[未签名 IPA](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/latest)，按[自签指南](docs/IOS-SELFSIGN-AND-LOOPBACK.md)安装，或[自行分发 TestFlight](#自行分发-testflight)。可一键开启[本地回环](#ios-本地回环)，让开发工具和签名工具在代理连接期间访问本机。 |
| Linux amd64 | [服务端命令行包](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/latest) · [部署指南](docs/JIEJIE-SERVER.md) |
| 开发集成 | [Android arm64 内核包与 Apple Libbox](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/latest) · [构建档位](docs/BUILD-PROFILES.md) |

### 构建档位

> **从 0.1.75 起，Lite 精简档位成为后续唯一正式默认构建配置。** 保留协议源码、现有依赖和内核运行机制，以编译标签裁剪默认产物的能力。升级前请核对下面的变更。

以下以各平台 0.1.74 的实际构建为基线。**共同项适用于表中所有目标**，每个平台另列自身的增量与保留差异。

| 构建目标 | 本次移除 | 继续保留 |
| --- | --- | --- |
| **所有平台共同项** | WireGuard / AWG、Tailscale / Tailcat / DERP、OpenVPN、OpenConnect、IKEv2、SSTP、USB/IP、DHCP DNS transport | VLESS / REALITY / Vision / XHTTP、VMess、Trojan、Shadowsocks / 2022、AnyTLS、Mieru、Hysteria / Hysteria2、TUIC、TrustTunnel H2/H3、MASQUE、Native Naive 入站、Snell、ShadowTLS、HTTP / SOCKS、SSH、Tor；QUIC、uTLS、Clash API、DNS / FakeIP、TUN、分流、订阅、连接与内存治理 |
| Linux / 其他 CLI | 共同移除项 + **ACME、CCM、OCM、Cloudflare Tunnel** | 共同保留项；标准内存档 |
| macOS CLI | 共同移除项 + **ACME、CCM、OCM、Cloudflare Tunnel** | 共同保留项 + **Native Naive 出站**；标准内存档 |
| Windows CLI / Boxdd | 共同移除项 + **ACME、CCM、OCM、Cloudflare Tunnel** | 共同保留项 + **Native Naive 出站**；标准内存档，Boxdd 保留 WinDivert 等平台接入 |
| Android Main | 共同移除项 | 共同保留项 + **Native Naive 出站**；低内存档 |
| Android Legacy | 共同移除项 | 共同保留项；低内存档 |
| iOS / tvOS Libbox | 共同移除项 | 共同保留项 + **Native Naive 出站**；低内存档 |
| macOS Libbox | 共同移除项 | 共同保留项 + **Native Naive 出站**；标准内存档 |

ACME、CCM、OCM 和 Cloudflare Tunnel 此次从 CLI 档位裁剪，Android 与 Apple Libbox 的上一版公共档位原本未启用这些编译能力。移动端也随 Tailscale 一并移除了其专用裁剪标签。Linux / 其他 CLI 和 Android Legacy 在两版中均不含 Naive 出站，独立 Satelite 以实际发布版本为准。

引用已移除类型的旧配置会在初始化时提示 `not included in this build`。后文中这些协议的实现和字段说明属于历史版本及对应源码构建。

**实际发布包体合计从 476.85 MB 降至 384.95 MB，减少 19.3%。** Linux / Windows / macOS CLI 内核包分别减小 38.7% / 39.5% / 33.8%，SFA 两个 ABI 的 APK 分别减小 18.4% / 18.9%。

[各平台构建标签](docs/BUILD-PROFILES.md) · [Lite 能力、包体与验收记录](KNOWLEDGE/modules/lite-build-profile-0175.md) · [升级变化](CHANGELOG.md)

**Android 应用内更新。** SFA 在「设置 → 应用 → 应用版本」显示新版提示时，单击可打开更新窗口，长按可复制版本信息。旧版下载卡在 100% 时，可从[发布页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/latest)下载对应架构的 APK，直接覆盖安装。

从 0.1.67 起，关闭静默安装时由 Android 弹出安装确认，即使启用了 Xposed 模块也会遵循这一选择。若系统要求允许安装未知应用，授权后返回 SFA 即可继续。开启静默安装后，SFA 按所选的系统安装器、Root 或 Shizuku 检查授权。提交后若迟迟收不到安装结果，应用会提示用户确认上次安装的状态，避免重复提交。

### 自行分发 TestFlight

项目不提供 TestFlight 邀请。你可以用自己的 Apple Developer Program 账号和 Mac 构建客户端，上传到自己的 App Store Connect，再通过 TestFlight 安装到自己的设备。

<details>
<summary><strong>个人分发步骤</strong> · 准备签名、上传构建、添加自己为内部测试员</summary>

1. 在 Mac 上安装 Xcode 并登录开发者账号。按[标识符说明](docs/APPLE-DEVELOPMENT-SIGNING.md#step-2--identifiers)为主应用和扩展注册自己的 App ID、App Group 及所需权限。在 App Store Connect 创建与主应用 Bundle ID 匹配的 App 记录。
2. 选择带 Apple Libbox 的[正式版本](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases)，按 [Mac 构建指南](docs/TESTFLIGHT-MAC.md)检出对应标签。个人构建时可从[版本索引](KNOWLEDGE/releases/README.md)和对应版本页核对提交，无需向维护者索取交接记录。
3. 在仓库根目录执行以下命令，先把三个占位值换成自己团队的信息。只构建 Mac 版时将 `ios` 改成 `macos`，两个平台都需要时改成 `both`。

```bash
export APPLE_SIGNING_MODE=testflight
export APPLE_TEAM_ID="你的团队 ID"
export APPLE_BASE_BUNDLE_ID="你的基础 Bundle ID"
export APPLE_APP_GROUP_ID="你的 App Group ID"
./scripts/publish-apple-beta.sh --libbox-source release --platform ios
```

4. 等 Apple 处理完构建，在 App Store Connect 的 **TestFlight → 内部测试** 中创建测试组，添加对应构建和自己的测试账号，再在设备上用 TestFlight 接受邀请并安装。详见 [Apple 内部测试指南](https://developer.apple.com/help/app-store-connect/test-a-beta-version/add-internal-testers/)。

</details>

## 支持的协议与传输

桌面和移动端可以通过 TUN 接管流量，也可以用 Mixed 端口为指定应用提供系统代理。在 Linux 上部署入站服务时，先按[服务端指南](docs/JIEJIE-SERVER.md)核对监听、证书和构建选项。

| 协议 | 角色与适用场景 |
| --- | --- |
| VLESS、VMess、Trojan、Shadowsocks | 支持入站和出站。VLESS 出站支持 [VLESS Encryption 后量子混合加密、REALITY 与 Vision](#vlessreality-与-vision)。[XHTTP](KNOWLEDGE/modules/xhttp-client-transport.md) 是客户端传输，支持 HTTP/1.1、H2、H3。 |
| [Mieru](docs/fork/mieru-udp-carrier-safety.zh.md) | 入站和出站默认支持 TCP。旧 UDP 传输及包含 UDP 的 fallback 默认被拒绝，只有显式 `allow_insecure_legacy_udp` 才启用仍有已知密码学风险的旧协议；安全 UDP 协议尚未完成。 |
| [Native Naive](KNOWLEDGE/modules/naive-http-transport.md) | Linux 服务端可用 TCP 提供 H2、UDP 提供 H3，未通过认证的请求可交给伪装站点。Cronet 出站可选 H3 建连失败后回退 H2，Linux 服务端档和 Android legacy 档不含该出站。 |
| [TrustTunnel](KNOWLEDGE/modules/trusttunnel-transport.md) | H2/H3 双向角色，隧道内承载 TCP、UDP。同一节点有两种入口时，出站可为新会话开启 H3 → H2 回退，已建立的流不会重放。 |
| [AnyTLS](#anytls) | 入站和出站。支持按 ALPN 选择回退后端、合并并发建连、会话排空与协商式半关闭。 |
| [Hysteria2、TUIC](#hysteria2-与-tuic) | QUIC 入站和出站。双栈出站可让两个地址族竞争首个可用会话，嵌套代理时按底层路径限制包长。 |
| [MASQUE](KNOWLEDGE/modules/masque-connectip.md) | 支持 CONNECT-IP 客户端与服务端、H2/H3 和隧道内外 DNS，按 endpoint 配置。 |

## 统一生命周期与逐流选路

**从客户端注册网络监听，到内核启动服务，再到协议借出一条流，JiejieBox 都要回答同一组问题。** 谁负责释放资源？环境发生变化后，已有工作能否继续，新请求还能否复用它？旧任务完成时，结果是否仍然有效？调用关闭之后，还要等哪些工作结束？

这些问题贯穿整个运行过程。一条应用连接可能只持续几秒，承载它的 HTTP/2 会话可以服务许多连接，管理会话的出站又可能跨越多次切网。**流结束、会话停止复用、设备重建和服务退出各有自己的时机。** 内核统一管理组件之间的依赖、取消和网络状态，协议与平台负责判断各自的资源何时可以安全释放。

### 启动时先确定依赖和清理责任

`Box` 将启动分为 `Initialize`、`Start`、`PostStart` 和 `Started`。各组件只参加需要的阶段，每个阶段按自己的依赖顺序执行。

- **初始化时先检查配置。** 共享 HTTP 客户端先初始化，网络、DNS、连接管理、路由和出站等随后建立依赖关系。路由器此时只编译规则，启动校验失败时，规则还没有打开规则集文件或启动进程读取器。
- **运行时先准备承载流量的组件。** 出站先启动，随后是 DNS 传输、网络与连接管理、共享 HTTP 客户端和路由等。端点、证书提供者、入站和服务再陆续启动。规则在 `PostStart` 才开始工作。
- **返回前检查初始网络。** 网络管理器同步完成首次环境检查，已有观测或没有默认接口时也会作出相应判断。首条连接不必和一个尚未执行的初始化任务争用网络状态。

组件启动时，`adapter.Scope` 先为它建立子作用域并登记关闭方法，再调用启动逻辑。即使后续步骤失败，已经登记的资源也有明确的清理顺序。所有权还取决于资源从哪里来。例如测速历史存储由 `Box` 创建时随它关闭，由外部传入时则由外部管理。

[组件启动顺序与资源所有权](KNOWLEDGE/modules/core-lifecycle-runtime.md) · [架构与依赖关系](KNOWLEDGE/ARCHITECTURE.md)

### 运行时按实际引用保留资源

一个节点暂时没有业务流量，仍可能承担 DNS 解析、规则集下载或另一条代理链的底层拨号。`ReferenceManager` 从路由规则、DNS 规则、默认解析器等入口出发，继续追踪入站、服务、共享 HTTP 客户端、DNS 传输和出站之间的间接引用。按需启动的端点单独管理。

**是否需要保持可用、现在能否释放空闲连接，是两个独立判断。** 前者决定哪些组件仍被依赖，后者让实现了空闲清理接口的出站、端点、DNS 传输和 HTTP 连接池都能参与回收。后台下载使用的连接池也在这个范围内。

| 运行中发生的变化 | 内核和组件如何配合 |
| --- | --- |
| 设备暂停后收到探测请求 | 区分用户主动探测和自动测量，判断这次请求是否可以唤醒挂起的资源，避免后台定时任务抵消休眠效果 |
| 系统要求裁剪内存 | `TrimMemory` 清理可回收资源，保留当前网络代次。更彻底的 `ReleaseMemory` 会推进代次，后续借用需要重新确认资源状态 |
| 连接仍在，但路径可能已经失效 | 先通知能够识别可疑连接的组件停止相应复用，再清理空闲连接。仍在传输的流由协议根据实际链路状态处理 |
| 订阅更新 | 只调整排序时复用原对象。同名节点更换服务器时先准备新节点，已经取得拨号租约的请求可以完成交接，旧节点等使用者释放后再退出 |

[引用追踪与空闲回收](KNOWLEDGE/modules/core-lifecycle-runtime.md) · [设备暂停与恢复](KNOWLEDGE/modules/power-mobile-lifecycle.md) · [动态节点替换](KNOWLEDGE/modules/outbound-provider.md)

### 切网时让旧工作有序退出

假设手机从 Wi-Fi 切到蜂窝网络，随后又很快连上另一张 Wi-Fi。第一次恢复可能比第二次更晚完成。仅知道“正在重连”无法判断这次完成通知属于哪张网络。

1. **平台确认事件来自当前监听器。** libbox 为每次注册分配稳定身份。Android 即使通过不同的绑定对象注册和注销，也能找到同一次注册。监听器关闭后，迟到的回调不能再改写默认接口、计费和受限网络状态。
2. **运行时标记网络变化。** `runtimecoord` 在重置开始时推进网络代次。组件据此发现旧资源已经过期，完成当前环境的检查后再确认可用。切换期间取得的逐流结果也要结合网络是否稳定来判断。
3. **每次重建都有独立身份。** 同一资源的恢复请求可以合并。新一轮恢复接管后，上一轮持有的 `RebindLease` 即使迟到，也不能替新一轮确认成功或释放它的租约。
4. **协议在交付前再检查一次。** HTTP/2、gRPC-lite 和 XHTTP 在借用连接和交付结果时检查代次。旧连接停止接收新流，链路仍可用时允许已有流排空。Hysteria2 和 TUIC 的双栈竞速还按轮次和客户端实例清理落败或迟到的连接，避免误关新一轮的胜出者。

[网络切换与重建租约](KNOWLEDGE/modules/core-lifecycle-runtime.md) · [跨代连接管理](KNOWLEDGE/releases/v0.1.45.md) · [平台监听与回调](KNOWLEDGE/releases/v0.1.64.md)

### 关闭时分清取消、排空和释放

`Box` 关闭时先断开状态视图、注销暂停回调、关闭电源调度器，再由 `Scope` 按登记的逆序执行清理。这样，较晚启动的组件退出时，仍能使用较早建立的日志和运行时协调服务。

- **并发关闭只执行一轮清理。** 首个调用方负责清理已登记的资源，其他调用方等待这一轮结束。关闭已经开始后才登记的清理动作，由登记方当场执行。
- **取消请求和等待退出分开处理。** `Scope.Close` 不会无限等待所有仍在执行的 `Start`。启动过程中收到取消的组件在返回时会报告失败。对退出前必须结束的路由和协议任务，组件在发出取消后还会明确等待任务结束。
- **关闭后停止派生新工作。** 例如 HTTP/3 准备回退到 HTTP/2，或 HTTP/2 准备改用 HTTP/1.1 时，如果发现传输已关闭，就停止下一次尝试。关闭前已经进入拨号的操作仍可能完成。
- **按实际释放记录资源。** 连接池停止接收新流时，底层连接可能仍承载已有请求。内核分别记录停止复用、活动流排空和最终释放，按会话、连接、流或设备各自的单位统计，避免把正在退出的资源当成已经释放。

[关闭与等待](KNOWLEDGE/releases/v0.1.58.md) · [HTTP 回退与关闭](KNOWLEDGE/modules/http-client-fallback.md) · [资源驻留与释放](KNOWLEDGE/releases/v0.1.45.md)

### 一条流如何选路并交付

1. **先检查路径。** 启动时沿 `detour`、策略组和端点展开依赖，检查循环引用、所需网络类型与传输能力。远程订阅尚未返回时，能确定的结构错误立即报告，需要动态节点才能判断的部分留到节点就绪后再检查。[路径预检](KNOWLEDGE/modules/path-selection-validation.md)
2. **按流决定出口。** 嗅探出的域名可以参与规则匹配，原始目标仍保留。路由预览不会推进轮询游标，只有真正交付给该流的选择才会提交。因此查看一次诊断不会改变下一次负载均衡的结果。[逐流选择与提交](KNOWLEDGE/ARCHITECTURE.md)
3. **把策略落实到套接字。** 规则选中的可能是一个组，真正连接服务器的可能是多跳代理链最外层的节点。内核沿链检查谁解析目标、哪个接口出网、绑定和路由标记在哪里生效，以及每层封装还剩多少空间。[双栈与物理路径](KNOWLEDGE/reports/core/DUAL_STACK_CROSS_COMPONENT_ARCHITECTURE_AUDIT_2026-10-20.md)
4. **把结果交还给正确的节点。** 底层拨号器在错误被协议库转换成文本前记录故障来源。用户取消、本地排队、代理服务器不可达、目标站拒绝连接会影响不同的决策。测速与故障切换据此判断是否要换节点。[候选选择与故障归因](KNOWLEDGE/modules/path-selection-validation.md)

## 代理链预检与动态选路

一条连接可能先经过策略组，由组选择代理节点，再由另一个代理承载前一跳的连接。排查这类链路时需要分别看**选择了谁、实际拨了几跳、每一跳要承载哪种流量**。例如策略组选择了一个 QUIC 节点，即便应用发起的是 TCP 请求，该节点向服务器建立的外层连接仍需要 UDP。

| 时机 | 内核检查什么 | 对运行状态的影响 |
| --- | --- | --- |
| 加载配置 | 名称冲突、引用缺失、循环依赖，以及已知的传输能力冲突 | 结构错误在启动前暴露。能力检查区分明确无法兑现的要求和依赖运行时选择的风险 |
| 预览路径 | 展开逻辑组、当前候选和实际代理跳，检查中间节点能否承载下一段 | 不发起网络请求，也不消耗轮询组的下一次选择 |
| 订阅尚未就绪 | 分清等待动态成员的空组和指向不存在目标的引用 | 可以保留等待订阅的状态，避免把暂时没有节点误报为配置拼写错误 |
| 节点更新 | 先校验新成员及其引用，再替换当前集合 | 避免把半更新的链路交给新连接 |

[路径预检与能力校验](KNOWLEDGE/modules/path-selection-validation.md) · [动态节点来源](KNOWLEDGE/modules/outbound-provider.md)

## 双栈优选与路径恢复

手机连上 Wi-Fi 后，DNS 很快返回了 IPv6 地址，但连接一直没有响应。即使这个域名有多条 IPv6 记录，内核也能让稍后返回的 IPv4 地址尽早参与建连，无需逐个等完 IPv6 超时。切到蜂窝网络后，内核会重新判断两条路径。

### 从 DNS 应答到连接建立

| 阶段 | 内核如何选择 |
| --- | --- |
| 解析 | 在允许双栈并行解析的路径上，A 和 AAAA 分别交付。先到的可用地址可以开始拨号，另一族稍后加入同一轮竞争。 |
| 排序 | 先应用地址族限制与偏好，再交错安排两族候选。假如 IPv6 优先且两边都已返回，尝试顺序可以是 IPv6①、IPv4①、IPv6②、IPv4②。IPv4 映射地址按 IPv4 处理。 |
| 拨号 | 各候选错开启动。前一个地址立即失败时，后一个可以提前开始。连接成功后取消其余尝试，并关闭迟到的多余连接。 |
| 策略组 | 同一条流的并行候选共用一次成员选择。即使两族同时建连，负载均衡也不会因此把一次请求分给两个节点。 |

**短期记住不通的路径。** 如果某一族出现符合条件的网络故障，或连接长时间没有进展、最终输给另一族，下一轮可以让两族的首个候选同时起跑。这个判断最多保留 15 秒，对应地址族成功后提前解除。目标端口拒绝连接不会让整个地址族失去优先级。

**换网后重新判断。** 每轮解析和拨号都关联当时的网络环境。旧 Wi-Fi 的失败记录不会拖慢新网络的 IPv6，迟到的旧 DNS 结果也不能覆盖当前判断。接口信息过期或仍在切换时，内核会保留尚不能判定的候选，继续遵守用户明确指定的地址族限制。

### 本机、代理和隧道分别判断

- **本机只有 IPv4，也能通过代理访问 IPv6。** 例如手机通过 IPv4 连接代理服务器，再把目标域名交给远端解析。只要代理端支持 IPv6，手机缺少公网 IPv6 就不会阻止这条路径。本机访问局域网 IPv6 地址时也会单独判断可达范围。
- **TUN 只向应用呈现 IPv4 时**，应用侧的 AAAA 查询可直接收到成功但无记录的答复，仍可继续查询 A 记录。拨号器内部解析和远端 DNS 转发保留各自的地址族选择。
- **TCP 和 UDP 都会考虑地址族偏好。** UDP 建立本地套接字后仍可能收不到回包。Hysteria2 和 TUIC 可进一步让两族竞争首个 QUIC 会话，以实际握手结果选路。MPTCP 拨号也覆盖 IPv4 和 IPv6。

[地址族能力与短期健康记录](KNOWLEDGE/modules/dns-demand.md) · [候选交错与换网](KNOWLEDGE/releases/v0.1.45.md) · [策略组并行拨号](KNOWLEDGE/releases/v0.1.31.md) · [MPTCP](KNOWLEDGE/releases/v0.1.62.md)

## DNS 查询与域名恢复

**并发查询如何共享。** 多个应用同时访问同一域名时，内核会核对查询内容、DNS 传输、客户端子网、网络环境和超时条件。条件相符的请求可以合并，上游返回后，每个调用方仍会检查应答。DNS 分组在总时限内选出结果，并取消不再需要的查询。

**区分“没有 IPv6 地址”和“域名不存在”。** 前者仍允许继续查 IPv4。只有上游明确返回 NXDOMAIN、应答区为空且权威 SOA 给出了有效的负缓存时间等条件都满足时，内核才会把结论复用于同名的 A、AAAA、HTTPS 和 SVCB 查询。别名指向的目标不存在时，内核不会据此判定别名本身也不存在。负缓存过期后重新查询。

**从 FakeIP 找回目标。** 应用拿着虚拟地址发起连接时，内核先恢复对应域名。若已经取得所需域名，符合条件的 QUIC 流量可以省去等待剩余握手分片的时间。遇到多个候选时，TUN 预匹配与实际拨号分别核对候选自己的域名、地址族和路由选项，避免仅凭某个共享 IP 的反查记录改写目标。

[负缓存条件与过期规则](docs/DNS-NXDOMAIN.md) · [FakeIP 与分片嗅探](KNOWLEDGE/modules/sniff.md) · [候选与路由匹配](KNOWLEDGE/releases/v0.1.57.md)

### DNS 等待期间，TUN 还能继续收包吗

第一次向 TCP 或 TLS 上游查询时，连接池里可能还没有可用连接。内核把串行连接池的建连与查询交给异步任务，TUN 收包循环可以继续处理其他流量。连接池仍负责协调同一条连接上的请求。不同传输打包 DNS 消息时使用独立副本，避免一次查询改动另一个调用方还在读取的内容。

[DNS 查询调度与消息所有权](KNOWLEDGE/modules/dns-demand.md)

### 查询预算、缓存与本地拦截

- **分组查询共用截止时间。** 并发请求取得可用结果后取消剩余查询。重试和切换服务器都受本轮总预算限制，慢上游不会为每一次尝试重新取得完整的等待时间。
- **本地拦截和上游否定应答分开。** 广告拦截可以直接返回带 SOA 的 NXDOMAIN，客户端可以缓存该结果。请求无需离开设备，内核也不会把本地策略产生的结果写成上游的否定记录。
- **缓存命中仍需通过地址筛选。** 同一域名在不同规则下可能允许不同的应答地址。命中已有记录时仍应用当前筛选条件。缓存同时限制记录数和占用字节，避免少数大应答挤占全部空间。
- **按接口发现 DNS。** 指定接口的 DHCP 查询只在该接口上进行。系统解析服务报告的配置未变化时跳过重复写入，带接口作用域的链路本地 DNS 地址在进入通用路由前单独处理。

### FakeIP 地址池变更与持久化

缩小或移除地址池后，应用可能继续使用之前缓存的合成地址。内核仍会识别旧地址范围，有映射时恢复域名，缺失映射时拒绝连接，避免把合成地址当成真实公网目标拨出。持久化过程中，尚未提交的批次不能遮住已提交的有效映射。旧批次写入失败后重试，也不能覆盖后来建立的新映射。

[DNS 查询链路](KNOWLEDGE/modules/dns-demand.md) · [FakeIP 持久化](KNOWLEDGE/releases/v0.1.54.md) · [地址池与系统解析](KNOWLEDGE/releases/v0.1.61.md)

## 流量接入与规则匹配

| 入口 | 首包和回程如何处理 |
| --- | --- |
| Mixed | HTTP 与 SOCKS 的协议判断和后续握手共用读取缓冲，已经读到的业务数据继续交给下一层。显式代理请求不重复执行 TUN 的预匹配 |
| 系统栈 TUN | 本分支将 TCP NAT 空闲超时设为 2 小时。上游已有的 UDP 回包续期也会刷新会话，持续接收数据的单向流不会仅因没有上行而过期 |
| Linux 自动重定向 | 桥接流量需要处理 NAT 后的回程和 UDP 分片。退出时先停止引入新流量，再撤销相关规则 |
| WireGuard、Tailscale、MASQUE 用户态端点 | 本机访问端点所在协议栈的本地服务时，选择同地址族的栈内地址并保留目标端口。端点不支持该路径时走常规接入流程 |

**协议嗅探按需要读取。** HTTP 只在有限范围内查找头部，TLS 取得 ClientHello 后即可停止。QUIC 首包分片时，只有解析器明确要求更多数据才继续收包。无法设置有效的等待期限时结束探测，把已经读到的包交还转发路径。

**规则匹配按需要取信息。** 只有规则需要进程路径时才补查路径。Linux 对共享套接字考虑多个持有进程，Windows 的 TCP 查询尽量避免全表扫描。

[入口与数据路径](KNOWLEDGE/modules/data-path-optimization.md) · [嗅探](KNOWLEDGE/modules/sniff.md) · [规则与策略组](KNOWLEDGE/modules/rules-and-groups-0145.md)

## 规则匹配与规则集优化

### IP 条件从哪里取得地址

假设应用访问 `example.com`，希望用本地解析结果匹配 IP 网段，同时把域名留给远端代理解析。JiejieBox 的[仅匹配解析](docs/configuration/route/rule_action.zh.md#match_only)把匹配结果与拨号候选分开保存。目标网段和私有地址条件共用同一套取址顺序。需要同时准备实际 IP 出站候选时可使用 [`resolve.route_only`](docs/FORK-CONFIGURATION.md)，按最终代理叶子的能力保留域名或 IP 候选。

1. 目标已经是明确的 IP 时，以这个地址为准。后续为匹配而做的解析不能覆盖它。
2. 目标是域名且存在专供匹配的地址时，先检查这些地址。规则可以据此分流，原来的拨号目标仍是域名。
3. 没有专用地址时，检查正常拨号候选。后续普通解析发布新候选时会清除旧的匹配地址，避免下一条规则沿用过期结果。

[匹配地址来源与优先级](route/rule/rule_match_addresses.go)

### 大型域名关键词集合如何减少重复扫描

逐项搜索时，如果域名没有命中，通常要把所有关键词都试过一遍。JiejieBox 对符合条件的集合预先构建不可变的 Aho–Corasick 自动机。规则加载时建立索引，每次匹配只需顺序扫描域名，多个关键词可共享相同的前缀。

| 单个关键词集合 | 处理方式 |
| --- | --- |
| 少于 64 个关键词 | 保留逐项匹配，省去小集合建索引的成本 |
| 64 至 4096 个关键词 | 总字节数不超过 1 MiB、自动机节点数不超过 65536 时使用编译索引 |
| 超过任一上限 | 回到逐项匹配，保留完整关键词集合和原有匹配语义 |

这些上限约束索引构建成本，超限不会截掉规则。该优化针对域名关键词，域名后缀、正则表达式和 IP 网段各自使用对应的匹配逻辑。

[关键词匹配器](route/rule/domain_keyword_matcher.go) · [编译边界测试](route/rule/domain_keyword_limits_test.go)

### 规则文件换了，旧索引还能用吗

本地规则文件可以在原路径被覆盖，文件名和规则数量都可能保持不变。项目在复用预编译结果前核对实际解析内容的 SHA-256、大小和转换格式等信息。计算摘要与解析使用同一份输入，避免读取期间文件被替换，导致新内容错误地沿用旧索引。

大型规则集重新构建时，还要为正在使用的旧版本留出空间。内核在开始构建前检查资源压力，新版本完成校验后再发布，旧读者可以继续使用原来的数据。下载、替换和失败恢复见[规则集与订阅更新](#规则集与订阅更新)。

[派生缓存的内容校验](route/rule/rule_set_derived.go) · [文件替换场景](route/rule/rule_set_derived_identity_test.go) · [构建准入](KNOWLEDGE/modules/rules-and-groups-0145.md)

## TUN 数据面与跨平台接管

JiejieBox 在 [SagerNet/sing-tun](https://github.com/SagerNet/sing-tun/tree/587e0212a6ed4d386a37111e37b86a5af5195fe7) 的 Go 栈上，重点改动了**空闲连接的缓冲分配、突发流量的队列限额、回包的用户归属、异常监听恢复和本地回环**。主仓还负责协调 TUN 启动与切网，Apple 客户端则把设备接管和回环设置交给隧道扩展。

这里的分支差异以[主仓固定的 sing-tun 版本](https://github.com/Piggy-Cat-bit-shadow/sing-tun/tree/a5acba8dbb23722ce938ac71b6542fbd59479e94)与[该分支合入的上游版本](https://github.com/Piggy-Cat-bit-shadow/sing-tun/commit/207498fd17462c4cb80c9dd57142546d03c5cabf)为准。Go TCP/IP 栈、Forward NAT、UDP 映射与回包续期、分片重组、Linux 多队列和基础 splice 路径均有上游实现。

### 空闲连接等到可读再申请缓冲

上游 Go 栈的一条 TCP 读取路径会先准备接收缓冲，再挂起等待数据。许多连接同时空闲时，每个等待读取的任务都可能一直持有这块空间。

[JiejieBox 调整了分配时机](https://github.com/Piggy-Cat-bit-shadow/sing-tun/blob/a5acba8dbb23722ce938ac71b6542fbd59479e94/stack_go_conn.go)。没有数据时先等待可读，收到数据后再申请缓冲。这样减少了空闲连接长期持有的内存，代价是唤醒后需要再完成分配和数据交付。

设备侧也按真实需求分配。Go 栈依据一段时间内实际收到的帧数调整下一轮批读规模，按读缓冲最近一次使用的时间安排回收。Darwin 上的 Go 栈通常直接用 `kqueue` 和 `recvmsg_x` 收包，分支把 NativeTun 的批读写数组推迟到首次调用批量接口时创建，避免为没有走到的路径预留空间。

[Go 栈读缓冲管理](https://github.com/Piggy-Cat-bit-shadow/sing-tun/blob/a5acba8dbb23/stack_go_engine.go) · [Darwin 按需分配](https://github.com/Piggy-Cat-bit-shadow/sing-tun/blob/a5acba8dbb23/tun_darwin.go)

### UDP 与内存设备如何限制积压

[上游 UDP NAT](https://github.com/SagerNet/sing-tun/blob/9b1f375535b15a1bd2923d008a2e48a7c3084e36/udp_nat.go) 也有队列限制。JiejieBox 分支的具体做法是**在入队前把本包的有效载荷算进去，依次申请会话和整个 NAT 实例的额度**。如果第二步失败，立即退还第一步的额度。多个会话同时争用最后一点空间时，被拒绝的数据报不会留下占用。

| 分支默认额度 | 作用范围 | 如何归还 |
| --- | --- | --- |
| [256 KiB](https://github.com/Piggy-Cat-bit-shadow/sing-tun/blob/a5acba8dbb23/udp_nat.go) | 单个 UDP NAT 会话 | 数据报出队或会话清理时归还 |
| [8 MiB](https://github.com/Piggy-Cat-bit-shadow/sing-tun/blob/a5acba8dbb23/udp_nat.go) | 同一 NAT 实例的全部会话 | 同一份载荷同时占用两级额度，释放时分别归还 |
| [8 MiB](https://github.com/Piggy-Cat-bit-shadow/sing-tun/blob/a5acba8dbb23/tun_memory.go) | 单个 Memory TUN 设备的所有队列 | 批读、移交和队列关闭时按实际取走的字节归还 |

内存设备还记录每条连接正在等待发送的报文大小。释放空间后，按真正能放下的报文唤醒写入方。单帧已经超过设备总预算时，阻塞写会直接返回错误，避免等待一个永远无法满足的条件。

[缓冲区所有权与唤醒](KNOWLEDGE/modules/buffer-ownership.md) · [资源预算按什么计算](#资源预算按什么计算)

### 突发连接结束后怎样缩回流表

分支对 ForwardStage 流表采用高水位策略。峰值达到 1024 项后，如果清扫时存活项降到峰值的四分之一或更少，就用仍然有效的记录重建表，释放峰值留下的空间。[分支实现](https://github.com/Piggy-Cat-bit-shadow/sing-tun/blob/a5acba8dbb23/flow_dispatch.go)与[后续上游版本](https://github.com/SagerNet/sing-tun/blob/9b1f375535b15a1bd2923d008a2e48a7c3084e36/flow_dispatch.go)都处理了峰值后的内存滞留。

### 带用户身份的流如何安全返回

上游已经支持在内存 TUN 流中传递认证用户。当正向报文带有用户身份，反向 NAT 表却只能按地址和端口查找时，分支会进一步检查回包归属。

分支在进入流表前统一报文元数据和解析结果中的用户身份。如果端口 NAT 的反向查找无法可靠区分用户，就拒绝在这条路径上建立具名映射。带身份的回包也不能套用匿名表里的记录。这个限制只针对无法确认归属的路径，支持携带用户身份的写回接口仍可正常使用。

[上游用户身份传递](https://github.com/SagerNet/sing-tun/commit/d1d574ab66c4f85a14c24921bb0976764fd6c050) · [分支回程校验](https://github.com/Piggy-Cat-bit-shadow/sing-tun/commit/a5acba8dbb23722ce938ac71b6542fbd59479e94)

### 启动期间切网与系统栈监听恢复

- **主仓负责衔接启动和切网。** TUN 对象已发布、Go 栈分发器尚未建好时，接口更新先登记待复位状态。启动方和接口回调都检查交接结果，同一次待处理复位只执行一次。正常运行后，每次有效接口更新都单独触发复位。[复位交接](KNOWLEDGE/releases/v0.1.31.md)
- **sing-tun 分支负责系统栈监听恢复。** TCP 监听意外失败时先分类，再按需退避重绑。分支在绑定任何地址族之前保存监听参数，纯 IPv6 环境也能恢复。关闭与重绑并发时，已关闭的设备不会重新挂上监听器。[监听恢复实现](https://github.com/Piggy-Cat-bit-shadow/sing-tun/blob/a5acba8dbb23/stack_system.go)
- **客户端和 libbox 区分新旧隧道。** 重载后旧隧道可能才报告断开。libbox 按隧道代次核对故障报告，避免把旧实例的错误记到新连接上。[隧道上报与恢复](KNOWLEDGE/releases/v0.1.60.md)

### 从 TCP 回环扩展到 UDP 和 ICMP

[上游 Go 栈的回环入口](https://github.com/SagerNet/sing-tun/blob/9b1f375535b15a1bd2923d008a2e48a7c3084e36/stack_go_engine.go)处理 TCP。[本项目分支](https://github.com/Piggy-Cat-bit-shadow/sing-tun/blob/a5acba8dbb23/stack_go_engine.go)把同一套地址匹配和反射处理扩展到 UDP、ICMPv4 和 ICMPv6。iOS 客户端再将虚拟地址、TUN 回环列表和系统主机路由一起应用，用户打开开关即可使用，无需修改订阅。详见 [iOS 本地回环](#ios-本地回环)。

### 本项目接入的设备路径

Apple 隧道扩展优先使用 utun 文件描述符。两种探测都失败时，配套客户端通过本地数据报套接字对桥接 PacketFlow，保留报文边界和地址族。主仓在关闭自动路由且显式启用 DNS 时仍向平台提供服务器地址。Android SFA 则补充了自动重定向的决策和启动日志，便于核对应用开关、配置文件和实际启动结果。

[Apple 设备接管](KNOWLEDGE/releases/v0.1.60.md) · [分流 DNS 与 SFA 日志](KNOWLEDGE/releases/v0.1.64.md) · [平台配置](#使用与配置) · [直连卸载与转发边界](#哪些路径可以少复制一次)

## 协议如何共用一条网络路径

打开一个网页时，浏览器可能同时发起几十条请求。用 AnyTLS 时，这些请求可以共同等待一次 TLS 握手，再各自开流。换成 Hysteria2 或 TUIC，首批请求还要判断走 IPv4 还是 IPv6。如果外面再套一层 WireGuard，内核还要算出隧道里能放下多大的 QUIC 包。

JiejieBox 把这些决策放在实际发生的位置。**路由决定经过哪些节点，拨号器找到实际出口，协议决定如何复用会话。** 运行时把换网、休眠和内存压力通知到持有连接的组件，各协议按自己的传输特性处理。

| 共同机制 | 接入方式与使用效果 |
| --- | --- |
| [解析与实际拨号](KNOWLEDGE/modules/path-selection-validation.md) | AnyTLS、Mieru、VLESS、VMess、Trojan、Shadowsocks、SOCKS、HTTP 和 SSH 等通过内核拨号器连接服务器。Naive 将 Cronet 的原生套接字创建接回这条路径。节点域名的解析与最终目标的解析可以分开。 |
| [并发建连](KNOWLEDGE/modules/resource-admission.md) | AnyTLS、Mieru、Naive、TrustTunnel、Hysteria2 和 TUIC 在实际创建底层连接、引擎或会话时检查可用额度。已有会话上再开一条流，无需重复支付整次握手的资源成本。 |
| [换网与复用](KNOWLEDGE/modules/core-lifecycle-runtime.md) | AnyTLS、Hysteria2、TUIC、TrustTunnel、MASQUE，以及 VLESS、VMess、Trojan 的传输或复用层，会在拨号时核对网络是否已变化。即使切网通知尚未送达连接池，新请求也能识别旧路径。 |
| [链式代理与 MTU](KNOWLEDGE/modules/mtu-and-geometry.md) | Hysteria、Hysteria2、TUIC、MASQUE 和 WireGuard 可以沿 `detour` 查询下层容量。已知封装开销时，内层协议据此限制包长，避免握手首包就超过隧道容量。 |

[AnyTLS](#anytls) · [Native Naive](#native-naive-与-caddy-参考行为) · [Hysteria2 / TUIC](#hysteria2-与-tuic) · [XHTTP](#xhttp-与-xmux) · [VLESS / REALITY](#vlessreality-与-vision) · [Mieru](#mieru-与双栈拨号) · [TrustTunnel](#trusttunnel-与-http-回退) · [MASQUE](#masque-的两条数据路径) · [WireGuard / AWG](#wireguard-与-amneziawg) · [其他传输](#其他代理与传输) · [VPN 与组网](#vpn-与组网端点)

### HTTP 版本回退与请求重试

共享 HTTP 客户端在启用相应传输时可以从 HTTP/3 回退到 HTTP/2，再到 HTTP/1.1。它分别记录目标站点和网络路径上的失败，避免一个站点的兼容性问题影响全部请求。

- **只记录路径故障。** 本地资源不足导致请求未发出，或调用方提前取消，都不能据此判定目标不支持 HTTP/3。
- **降级有期限。** 对目标站点临时使用 HTTP/1.1 的标记有效期为 10 分钟。恢复探测只使用可重放的请求，同一路径限制并发探测，排队和重试都沿用调用方的截止时间。
- **重选连接有边界。** HTTP/2 连接收到 GOAWAY 时，如果请求只预留了流、尚未发出，可以在原预算内重新选择一次连接。已经发出的请求不能仅凭 GOAWAY 就认定服务端没有执行。
- **退出覆盖备用连接。** HTTP/3 连接进入排空状态后不再接收新请求。关闭客户端时连同下层回退传输一起关闭，等待中的请求也不能在关闭后另起连接。

[HTTP 客户端回退](KNOWLEDGE/modules/http-client-fallback.md) · [请求重选与恢复](KNOWLEDGE/releases/v0.1.61.md)

### TLS 握手与证书轮换

服务端对握手阶段单独计时，避免客户端只建立 TCP 连接就长期占用握手资源。客户端使用随机 uTLS 指纹时按连接生成握手参数，同时协调混合密钥交换与 ALPN。TLS 分片等待对端确认时也响应取消，切网或停止不必等到原超时结束。

证书文件重载与自动续期需要协调，避免两个更新同时替换正在使用的证书。校验证书时还要区分整张证书的指纹和公钥指纹，换发证书即使沿用原密钥，整张证书的指纹也会改变。

[握手与证书更新](KNOWLEDGE/releases/v0.1.57.md) · [TLS 资源释放](KNOWLEDGE/releases/v0.1.60.md)

### 嵌套隧道与包长

以通过 VPN 再建立 QUIC 连接为例，虚拟网卡允许的 IP 包长、扣除 IP 和 UDP 头后可用的载荷、外层隧道封装后的可用空间并不相同。内核逐层计算这些限制，给 Hysteria、Hysteria2、TUIC 等传输使用。QUIC Initial 数据报至少需要 1200 字节，路径不足时，单纯调小初始包长无法解决问题。

MASQUE 收到过大的内层包时，可通过 Packet Too Big 反馈可用包长。收到不支持的 Context ID 时只丢弃相应数据报，其他数据报可以继续传输。WireGuard 还要同时限制单个 peer 和整个设备的排队量，并根据可用 CPU 配额安排工作线程，避免单个繁忙对端占满设备队列。

[MTU 与封装开销](KNOWLEDGE/modules/mtu-and-geometry.md) · [协议资源限制](KNOWLEDGE/releases/v0.1.60.md)

### AnyTLS

**认证和站点回退。** 入站在 TLS 握手完成后，用固定时限收齐 32 字节认证前缀。合法前缀分成几次到达也能识别。若认证失败且配置了回退，后端会收到已读的开头字节和后续数据。认证通过的代理会话不会转给网站。

**并发、复用与休眠。** 一条 TLS 连接承载多条逻辑流，单条流失败时需要区分目标错误与会话故障，避免误关其他正在传输的流。 连接池为空时，并发首流共享一次会话创建，创建操作仍受发起者的截止时间约束。内存紧张时可清理空闲会话。设备从休眠恢复时，即使旧会话上还有流，也可以停止向它分配新请求，让现有流结束后再关闭。换网时，旧网络上仍在进行的创建也会被取消。

**减少帧复制。** 转发缓冲区头部留有足够空间时，AnyTLS 可以直接在原缓冲区写入帧头。多条流共用一条会话时，写入仍按会话排序，避免不同流的帧在底层连接上交错。

**解析与故障定位。** 本地解析策略为 `AsIS` 时，拨号器优先尝试代理服务器的 IPv4 地址。这个偏好只针对服务器名，显式策略优先，最终目标仍按自己的规则解析。TCP 和 UoT 拨号错误会附带出站标签、服务器名和底层原因。

**让响应读完。** 例如客户端上传完请求后关闭写方向，服务端这时才开始返回结果。双方都支持半关闭扩展时，AnyTLS 通过现有会话设置协商能力，首次 FIN 只结束一个方向，另一方向仍可传完响应。对端未声明支持时沿用旧版行为，关闭整条流。UDP 业务则通过 UoT 承载。

[服务器解析与错误归因](KNOWLEDGE/modules/path-selection-validation.md) · [并发与会话控制](KNOWLEDGE/modules/protocols-0145.md) · [半关闭与旧版兼容](KNOWLEDGE/releases/v0.1.60.md)

### Native Naive 与 Caddy 参考行为

**服务端以 Caddy + klzgrad/forwardproxy 为行为参考。** Linux 入站直接在 Go 内核中处理 CONNECT、认证和转发，无需额外运行 Caddy。项目把客户端能观察到的响应细节写进了对照测试。

| 场景 | 服务端行为 |
| --- | --- |
| 没带凭据或密码错误 | 未配置伪装站点时，认证失败返回 HTTP 407、`Basic realm="Caddy Secure Web Proxy"` 和空响应体，客户端可以区分凭据错误与连接中断。 |
| 浏览器访问同一个端口 | 配置 `masquerade` 后，普通网页请求与未通过认证的代理请求可由站点处理。代理凭据不会转交网站，只有认证成功的 CONNECT 才能进入代理路径。 |
| H2/H3 的 Padding | 成功响应携带 Padding 头，是否对数据分帧由请求头决定。启用时，两个方向各自只填充前 8 帧。普通 CONNECT 仍可按原始字节传输。 |
| HTTP/3 握手 | 对照 Caddy 的配置支持 QUIC v1/v2，默认不接受 0-RTT，保留 QUIC 库的路径管理。服务端可以单独限制认证前占用的连接与读取资源。 |

**Padding 和缓冲区。** HTTP/1 CONNECT 直接传输原始字节。H2/H3 启用填充时，先确定填充长度，再计算这一帧还能装多少数据。头尾空间足够时就地封装，遇到只有填充、没有载荷的帧会继续读取，避免把它误当成传输结束。

**UDP 有两层含义。** H3 使用 UDP 连接代理服务器。应用要通过 Naive 访问 UDP 目标时，入站还支持 UoT v1/v2，按认证后的 CONNECT 目标选择解码方式，并处理隧道内的地址与数据报边界。允许一条关联访问多个目的地时，服务端仍逐个数据报检查目标。

**客户端使用 Cronet。** 引擎按需启动，服务器解析、双栈拨号和实际套接字创建接入内核。只有 CONNECT 握手完成才交付连接。开启回退后，符合条件的 H3 建连故障可交给独立的 H2 引擎。冷却期间新连接直接走 H2，避免每次请求都先等待一次 QUIC 超时。

Go 与 Chromium 之间的异步读写也有独立的回收规则。发起取消后，仍由原生回调读取的首包缓冲区要等回调结束才能归还。内核负责接入的拨号与引擎生命周期，Chromium 内部仍维护自己的连接状态。

[Naive 机制与边界](docs/naive.md) · [服务端与 Cronet](KNOWLEDGE/modules/naive-http-transport.md) · [Caddy 对照与验证范围](KNOWLEDGE/reports/core/NAIVEPROXY_DEEP_AUDIT_2026-10-20.md)

### Hysteria2 与 TUIC

当节点域名同时有 A 和 AAAA 记录时，能解析出 IPv6 地址并不代表 IPv6 的 UDP 路径可用。两种协议都能在首个 QUIC 会话建立时让两个地址族竞争。首选路径一直没有响应时，另一族仍有机会完成握手。并发请求共享这轮尝试，换网后迟到的旧结果不能替换新会话。

在 WireGuard 等隧道内使用时，已知的下层容量会限制 QUIC 首包，避免后续探测又把包长抬高。发送 UDP 数据报时，支持缓冲区移交的路径把载荷直接交给发送端，减少一次复制。Hysteria2 还支持单独结束写方向，TUIC 则处理了凭据热更新与并发认证交错时的握手失败。

[双栈与首会话](KNOWLEDGE/releases/v0.1.45.md) · [包长与封装](KNOWLEDGE/modules/mtu-and-geometry.md) · [QUIC 与协议更新](KNOWLEDGE/releases/v0.1.60.md)

### XHTTP 与 XMUX

**一条代理连接如何映射到 HTTP 请求。** XHTTP 客户端支持 HTTP/1.1、H2 和 H3。遇到会缓冲整个请求体的反向代理，分批上传能让服务端逐批收到数据。采用流式上传时，中间节点需要及时转发尚未结束的请求体。

| 模式 | 上传与下载如何配对 |
| --- | --- |
| `packet-up` | 一条 GET 持续接收下行，多个上传请求通过会话标识和序号关联。 |
| `stream-up` | 一条流式请求持续上传，另开一条 GET 下载。上传被拒绝时，内核会把错误传给调用方并取消等待中的下载。 |
| `stream-one` | 同一请求的请求体上传、响应体下载，要求整条路径能双向流式转发。 |
| `auto` | 默认模式。启用 REALITY 时选择 `stream-one`，其余情况选择 `packet-up`。 |

**从首包到持续上传。** `packet-up` 的前两次写入跳过聚合等待，让握手和首包尽早发出。后续小块写入可以合并，H2/H3 还可在上一批响应返回前发送下一批。HTTP/1.1 始终串行。某次上传失败时会取消关联请求，避免重复提交已经送达的数据。

**多个出站共用上传预算。** 同一内核实例会一起计算各出站排队和发送中的数据量，同时跟踪有效载荷、缓冲区实际容量，以及扩容时新旧数组同时占用的内存。拨号与长连接分别管理超时，建连请求结束后，正在下载的流仍可继续。

**XMUX 何时更换连接。** 一条 `packet-up` 流可能发送数百个 POST，因此连接池分别计算借出次数和 HTTP 请求数。连接达到复用上限或网络发生变化后，池中旧连接停止接收新流，已有流可继续完成。同一连接连续三次开流失败会触发退役，重拨退避从 100 毫秒逐步增加到最多 3 秒。

本项目提供 XHTTP 客户端。与 Xray 对接时要注意，目前不支持用 `downloadSettings` 为下载方向单独指定另一套传输。

[上传调度实现](KNOWLEDGE/modules/xhttp-client-transport.md)

### VLESS、REALITY 与 Vision

**VLESS Encryption 后量子混合加密。** 出站先建立底层传输，再在这条连接上执行 `mlkem768x25519plus` 握手，结合 ML-KEM-768 和 X25519 协商会话密钥。REALITY 的密钥份额属于外层 TLS 握手，单独开启混合密钥份额不会自动启用 VLESS 加密。

**首次连接与重连。** 首次连接需要完成密钥交换。选择 `0rtt` 后，客户端可在后续连接中使用服务端签发的有效票据，票据缺失或过期时仍要完整握手。拨号取消或超时会中止等待中的加密握手。本项目只实现了客户端加密，部署时需要支持相应解密方式的服务端。

**从配置到握手。** TLS 首包分片可以作用于 REALITY 握手，配置的 ALPN 会写入实际发出的 ClientHello。显式要求 ECH 时，若所选 uTLS 指纹无法提供该能力，配置会被拒绝。REALITY 还修正了最大 TLS 记录的读取边界，避免证书记录过大时把已认证连接误送到伪装站点。

**从握手到转发。** Vision 需要直接访问底层 TLS 连接。配置时应将 Vision 与 XHTTP 分开选择，不能把 XHTTP 流当作 Vision 所需的原始 TLS 连接。转入直写后，连接包装仍要保留正确的关闭对象，并在条件允许时使用双向 splice。

[握手兼容](KNOWLEDGE/releases/v0.1.60.md) · [Vision 与转发](KNOWLEDGE/releases/v0.1.62.md)

### Mieru 与双栈拨号

Mieru SDK 管理协议和会话，已验证的 TCP 传输保持可用；旧 UDP 传输默认禁用，`transport: "udp"` / `"both"` 及包含 UDP 的 fallback 默认被拒绝，SDK 的 `apis/client` / `apis/server` / `protocol.Mux` 入口同样默认禁用（低层导出的 `NewPacketUnderlay` 直接调用绕过门控，不属于此保证）。只有显式设置 `allow_insecure_legacy_udp: true` 才会重新启用仍有已知密码学风险的旧 UDP 协议，且不能当作安全 UDP 使用；新的安全 UDP 协议尚未完成。详见 [Mieru UDP 传输安全合同](docs/fork/mieru-udp-carrier-safety.zh.md)。

Mieru SDK 的 TCP、UDP 套接字接入内核的 DNS、双栈拨号与路由。显式启用兼容开关后，节点同时提供两种传输时，出站可配置 TCP 为主、UDP 为备用。符合回退条件的故障会改变新会话的选择，冷却后由实际请求试探恢复。切换 Wi-Fi 后，上一张网络上的失败记录不会继续决定新连接的传输。

**SDK 与真实出口。** 显式启用旧 UDP 时，传输要求 SDK 预先获得服务器地址。内核通过 DNS 桥接满足这一步，实际建连时仍沿用接口绑定、路由标记和网络命名空间。会话挂接与底层连接关闭按顺序处理，避免新会话刚分配就落到已关闭的连接上。

**主备传输独立运行。** 显式启用 UDP 兼容回退后，TCP 和 UDP 分别持有自己的客户端和会话。拨号器记录原始错误类型，供回退、负载均衡和测速使用。调用方取消、本地额度不足和远端路径故障可以分别处理，不必从 SDK 返回的错误文字猜测节点是否失效。

[会话与底层连接](KNOWLEDGE/modules/mieru.md)

### TrustTunnel 与 HTTP 回退

TrustTunnel 将外层传输和隧道内业务分开。例如外层用 H2，隧道里仍可传 UDP。多个请求可以共同等待一次会话建立，其中一个请求取消时，其他等待者仍能继续。TCP 代理支持双向半关闭，发送结束后仍能读取剩余响应。

**识别静默断流。** QUIC 连接看似存活、实际却不再响应 CONNECT 时，内核会限制等待时间并停止复用该会话。若出站启用了 QUIC 和回退，新会话可以改用同节点的 H2 入口。冷却到期后由新请求试探 H3。证书拒绝、认证失败或目标拒绝不会触发这类传输回退，已有业务数据也不会被重放。

[回退条件](KNOWLEDGE/modules/protocols-0145.md) · [静默断流处理](KNOWLEDGE/releases/v0.1.51.md)

**共享 HTTP 客户端**可用于订阅与规则集下载。收到 GOAWAY 后，旧连接停止接收新请求，已接受的流继续完成。只有满足重试条件的请求才会重新选择连接。本地排队超时和证书验证失败也不会被简单归为 H3 路径故障。[回退条件](KNOWLEDGE/modules/http-client-fallback.md)

### MASQUE 的两条数据路径

**按连接代理。** HTTP 入站通过 H2/H3 承载 TCP CONNECT 或 CONNECT-UDP。CONNECT-UDP 会先建立目标套接字再返回成功，避免客户端看到成功响应后才发现目标解析或拨号失败。

**按 IP 建隧道。** CONNECT-IP endpoint 管理隧道地址、路由通告和 DNS_ASSIGN。收到的 PREF64 前缀只记录，不会自动开启 DNS64 或 NAT64。

**站点互联。** 默认只允许客户端使用当前会话分配的源地址。需要转发客户端背后的局域网流量时，服务端在 `source_grants` 中按认证用户名授权网段，客户端同时通告该网段。实际可用范围取两者的交集。[0.1.66 升级说明](RELEASE-NOTES-v0.1.66.md)

**内外两套解析。** MASQUE 在隧道建立前先解析服务器地址，建立后再解析目标。内层 DNS 查询是否经过隧道仍取决于 DNS 路由。

**减少数据报复制。** 发送端可在包头预留区写入 HTTP/3 数据报前缀，直接把缓冲区交给 QUIC 队列。批量提交只成功一部分时，调用方仅处理尚未交出的包。多个会话还共享上传字节预算，避免各自积压一整份队列。

[数据报与端点](KNOWLEDGE/modules/masque-connectip.md)

### WireGuard 与 AmneziaWG

以下为旧版及源码实现记录，Lite 默认档位已排除此协议。

AmneziaWG 3.x/3.1 直接扩展 `type: "wireguard"` 的 endpoint，客户端和 Linux 响应端复用同一套设备、对端和路由。支持握手头、填充、头部保护及保活区间。构建缺少 `with_awg` 时会拒绝 AWG 字段，避免误用普通 WireGuard 建连。

**并发发送与恢复。** 项目修复了多条上行流同时发送时，队列腾出空间却没有唤醒等待者的问题。换网后重新绑定接口，用户态设备在空闲和内存紧张时可释放占用较大的组件，出现新流量再恢复。[协议实现](KNOWLEDGE/modules/protocols-0145.md)

### 其他代理与传输

SOCKS5 可以预先完成代理认证，等目标确定后再发送 TCP CONNECT。UDP ASSOCIATE 和 UoT 使用各自的建连流程。Mixed、HTTP 和 SOCKS 入口会把识别协议时已经读到的业务数据交给转发层，避免首包被丢弃或重复发送。

Shadowsocks 入站会把监听器的 `detour` 信息交给后续路由。转发时还要按封装开销和缓冲区空间判断能否就地加密，避免把普通 TCP 的复制策略直接套到加密数据报上。

[首包与转发](KNOWLEDGE/modules/data-path-optimization.md) · [协议架构评估](KNOWLEDGE/reports/core/JiejieBox_工程架构与改造最终评估报告_2026-11-01.md) · [跨协议组件接入审计](KNOWLEDGE/reports/core/SIX_PROTOCOL_UNIFICATION_EFFICIENCY_AUDIT_2026-10-20.md)

| 协议或入口 | 接入和改造 |
| --- | --- |
| **VMess、Trojan、VLESS** | 通过 QUIC 传输时，建立 UDP 套接字、TLS 握手和底层连接受创建额度控制，复用现有连接开流时无需重新申请。网络更换后，旧拨号只能确认自己开始时的网络状态。[创建准入](KNOWLEDGE/releases/v0.1.48.md) · [换网处理](KNOWLEDGE/releases/v0.1.51.md) |
| **Shadowsocks 2022** | 可由 ShadowTLS v3 承载外层连接。AEAD 写入前检查缓冲区预留空间和下层写入 MTU，满足条件时原地封装，空间不足时走复制路径。[开发记录](CHANGELOG.md) |
| **Snell** | 流被截断时清理对应的服务端会话，隔离关闭后才到达的写入，避免旧请求的数据进入下一次复用。[会话修复](KNOWLEDGE/releases/v0.1.45.md) |
| **ShadowTLS** | 限制认证前读取量，握手目标超时后释放连接。将目标连接故障与普通探测分开处理，便于服务端排查握手失败。[入站处理](KNOWLEDGE/releases/v0.1.23.md) |
| **Hysteria v1** | 混淆层保留底层套接字的缓冲区设置能力。通过其他端点出网时也查询下层路径容量，避免嵌套 QUIC 包过大。[套接字与混淆](KNOWLEDGE/releases/v0.1.50.md) · [嵌套传输](KNOWLEDGE/releases/v0.1.60.md) |
| **HTTP/2、gRPC-lite、QUIC 传输** | H2 在预留请求后、实际发出前遇到 GOAWAY 时可按条件重选。gRPC-lite 能处理空消息。V2Ray QUIC 借出前剔除失效连接，尚未发送应用数据的开流失败可换连接再试一次。[传输复用](KNOWLEDGE/releases/v0.1.60.md) · [H2](KNOWLEDGE/releases/v0.1.61.md) · [gRPC-lite](KNOWLEDGE/releases/v0.1.62.md) |
| **SOCKS UDP 与 UoT** | UDP 关联检查数据报来源，避免接收其他主机发来的包。UoT 在写入前为协议头预留空间，异常退出时归还载荷缓冲。[UDP 处理](KNOWLEDGE/releases/v0.1.45.md) · [UoT 写入](KNOWLEDGE/releases/v0.1.61.md) |
| **SSH、Tor** | SSH 在接口更新时同步退役旧会话。Tor 连接本机 SOCKS 端口时保留回环路径，避免把本地交接当作外网拨号来绑定接口。[SSH 会话](KNOWLEDGE/releases/v0.1.22.md) · [拨号边界](KNOWLEDGE/reports/core/DUAL_STACK_CROSS_COMPONENT_ARCHITECTURE_AUDIT_2026-10-20.md) |
| **Direct、Redirect、TProxy、Mixed** | 各入口保留原始目标和必要的进程信息，再交给共享连接管理器。Linux 上符合条件的流还可以按实际套接字策略决定能否直接交给系统转发。[入口与直连](KNOWLEDGE/modules/data-path-optimization.md) |

### VPN 与组网端点

下列历史机制中，MASQUE 继续进入正式 Lite 构建，其余列出的 VPN 和组网协议均已移出默认档位。

- **WireGuard 与 AmneziaWG** 在接口变化时协调设备重绑定和会话恢复。系统 VPN 重配后保留接口名称，握手恢复失败时可再次尝试。隧道内 TCP 连接沿用平台或出站的保活设置，避免所有连接都固定每 15 秒唤醒一次。[保活策略](KNOWLEDGE/releases/v0.1.59.md) · [接口恢复](KNOWLEDGE/releases/v0.1.62.md)
- **Tailscale 与 tailcat** 共用组网传输，tailcat 提供入站和出站。恢复过程中再次收到空闲请求时，恢复完成后会重新判断是否暂停。入站 UDP 超时可传递给实际处理流量的组件。[按需休眠](KNOWLEDGE/releases/v0.1.59.md) · [UDP 超时](KNOWLEDGE/releases/v0.1.62.md)
- **OpenVPN 与 OpenConnect** 将发往隧道自身地址的流量交给端点本地处理。两者和 Tailscale 的私有 DNS 解析器也能释放空闲连接。OpenVPN 另有重协商和密钥交换互通修复。[端点本地流量](KNOWLEDGE/modules/core-lifecycle-runtime.md) · [私有解析器](KNOWLEDGE/modules/dns-demand.md) · [OpenVPN 互通](KNOWLEDGE/releases/v0.1.45.md)
- **IKEv2、OpenVPN 与 MASQUE** 可以按认证用户分配 VPN 地址池并匹配路由。用户身份随入站转交和流量判断传递。IKEv2 同时提供 endpoint 和 DNS 入口，适合需要按用户区分隧道地址与访问路径的部署。[认证与路由](KNOWLEDGE/releases/v0.1.62.md)

## 测速与节点健康管理

同一个节点，列表里显示 30 ms，自动选择组却仍然使用另一个节点，可能是因为两次测量访问的目标不同。JiejieBox 把**用户看到的延迟、策略组选路的依据、真实连接的失败反馈**分开处理。

### 统一延迟怎样测量

Clash API、客户端单节点测速和策略组自动检查共用测量实现。项目参考 Mihomo 的统一延迟做法，每次测量最多建立一条出站连接，在这条连接上依次尝试两次 HTTP HEAD 请求。

1. **第一次请求预热。** 先让代理链、TLS 和 HTTP 连接完成建立。预热失败时没有可供比较的第二次测量。
2. **第二次请求计时。** 正常情况下记录复用连接后这次请求的耗时。这个值适合比较已建链后的响应速度，首次打开网页还要承担建连成本。
3. **复用失败时区分原因。** 如果服务端在第一次响应后关掉连接，第二次请求可能失败。符合回退条件时，保留节点可用状态并报告整次尝试的耗时。调用方主动取消或截止时间已到时，不能把这次中断记成成功。

[统一延迟说明](docs/configuration/outbound/urltest.zh.md#统一延迟unified-delay) · [测量与回退实现](common/urltest/measure.go)

### 手动测速为什么不会改掉自动选路

| 记录 | 按什么区分 | 谁会用到 |
| --- | --- | --- |
| 显示延迟 | 每个节点最近一次成功的测量 | 节点列表与 Clash 代理条目，手动测速可以更新 |
| 健康记录 | 实际节点、测速 URL 和允许的响应状态集合 | 自动选择、候选过滤、延迟容差判断和是否跳过本轮重复检查 |
| 真实拨号反馈 | 当前请求的实际路径与失败位置 | 启用故障重试的负载均衡组据此判断能否换节点、是否应降低原节点优先级 |

例如两个组使用同一出口，分别检查网页和视频服务。视频检查失败会使对应的健康记录失效，网页组仍保留自己的依据。此时再手动测试第三个网址，即使列表显示更低的延迟，也不会替视频组证明服务已经恢复。

### 多组同时测速时如何控制开销

- **共享等价测量。** 多个组向同一实际节点发起条件相同的检查时，可以共用正在执行的测量。测速目标或允许的状态码不同，就不能只因节点同名而合并。
- **分别限制轮次与单次测量。** 同一个 Box 协调同时展开的测速轮次和实际在途的测量。轮内再限制工作任务和待处理队列，避免多个大组定时刷新时同时为所有成员建连。
- **前台优先，后台仍能推进。** 手动测速可以优先于后台排队任务。连续处理一批前台请求后，也会给已等待的后台任务机会。取消发生在排队或刚取得名额时，都要归还相应资源。

[测速调度](common/urltest/coordinator.go) · [测量共享](common/urltest/measurement_share.go) · [历史记录与任务边界](KNOWLEDGE/modules/rules-and-groups-0145.md)

## 策略组与逐流负载均衡

上游 sing-box 已提供 Selector 和 URLTest。JiejieBox 在这两类组上扩展了订阅成员管理和组级策略，并增加 LoadBalance 出站。选组时先看希望谁来决定下一条连接的出口。

| 组 | 谁决定出口 | 适合的场景 |
| --- | --- | --- |
| Selector 手动选择 | 用户或控制接口指定成员 | 固定地区、指定出口，或在多个自动组之间手动切换 |
| URLTest 自动选择 | 根据组自己的健康记录与延迟容差选出成员 | 平时维持一个稳定出口，在成员失效或持续落后时调整 |
| LoadBalance 负载均衡 | 从能承载当前网络的候选中，按分配策略为每条新流选择成员 | 让不同连接分担负载，或让相关请求尽量保持同一出口 |

例如把自动组和均衡组放进一个手动组，就可以在“固定使用当前优选节点”和“分散新连接”之间切换。支持隐藏分组的客户端可以只展示外层入口，内部组仍然参与选路和健康检查。

### URLTest 怎样减少探测和频繁切换

默认每轮检查全部成员。可选的稳定探测策略只改变每轮要测谁，继续使用原有测速调度器。稳定成员健康时，周期检查只测它。连续失败或缺失后扩大探测范围，让其他成员参与比较。

扩大探测之后有两种收敛方式。挑战节点需要连续多轮领先且差距超过容差，才会接替稳定成员。原成员如果连续恢复健康，也可以收窄探测范围。一次偶然的低延迟不会立刻改变长期探测对象。

### LoadBalance 如何分配新连接

| 策略 | 分配依据 | 例子 |
| --- | --- | --- |
| 轮询（默认） | 依次选择候选成员 | 大量连接集中访问同一网站时，新连接仍可分散到不同节点 |
| 一致性哈希 | 优先使用可注册域名，其次使用规范化后的目标 IP，缺少两者时再用首个解析地址 | `img.example.com` 和 `api.example.com` 都按 `example.com` 计算，DNS 在 A 与 AAAA 之间切换也能保持映射 |
| 粘性会话 | 记住来源与目标组合上次使用的节点 | 同一设备再次访问同一目标时优先沿用原出口，其他设备仍可分到不同节点 |

一致性哈希使用 Jump Consistent Hash，按完整成员列表计算位置。某个成员暂时不健康时，不会因为把全部健康节点重新编号而打乱无关目标的映射。粘性记录默认保留 10 分钟，最多 1000 条，超限优先淘汰旧记录。查找时判断过期，写入时顺便清扫，无需单独启动清理定时器。原成员已不可用时可以更新绑定。

**分配单位是一条流。** 同一次双栈拨号共用一次组选择，路由预览也不会推进轮询位置。连接建立后沿用选定的出口，单条下载不会跨多个节点拼接带宽。

### 节点能否参与、失败能否重试、是否需要降级

负载均衡可以只按分配策略运行，也可以先按健康记录筛选。启用健康检查后，如果首轮还没完成，或测速站点不可达导致全组都没有有效记录，本次选择会暂时放宽健康过滤，仍然检查成员能否承载所需的 TCP 或 UDP 流量。

实际拨号失败后，重试和降低成员优先级分别判断。已确认目标网站拒绝连接时，不把故障算在代理节点上。代理服务器自身的监听端口拒绝连接时，启用故障切换的组可以尝试另一成员，并记录原节点的故障。多层组会沿路径追踪实际拨号节点，共享同一条流的尝试次数，避免每层各自重试。

[策略组配置速查](#测速与负载均衡怎么选) · [稳定探测](common/urltest/failover_policy.go) · [负载均衡设计](docs/fork/load-balance.md) · [嵌套重试与故障归因](KNOWLEDGE/releases/v0.1.60.md)

## 规则集与订阅更新

### 规则文件如何替换

远程规则集边下载边计算摘要，先写入临时文件。新内容通过校验后才交给使用者。变更下载地址时，旧地址留下的缓存验证信息不能直接用于新来源，避免一次 HTTP 304 让新规则继续沿用旧文件。

对正在使用的规则文件，内核跟踪仍持有它的配置和读取者。重载期间新旧配置可以短暂共存，启动失败时仍能回到旧配置。对于内存映射的规则集，尤其是 iOS 扩展中的大文件，必须等最后一个使用者退出后才能释放旧映射。

[规则集缓存](KNOWLEDGE/releases/v0.1.25.md) · [更新与文件生命周期](KNOWLEDGE/releases/v0.1.56.md)

### 从订阅内容到可用节点

1. **识别输入。** Provider 可以读取 Clash / Mihomo YAML、明文或 Base64 编码的节点链接、sing-box JSON 和 SIP008。导入完整配置时提取节点，不递归加载其中的其他 Provider，也不会用订阅里的 DNS 替换当前解析策略。
2. **更新本地副本。** 远端可以通过 ETag 告知内容是否变化。写入新副本时先使用临时文件，再通过重命名替换。日志中的订阅地址去掉用户信息、查询串和片段，减少凭据泄露。
3. **同步策略组。** 同名节点更换服务器后，旧实例的测速结果不能直接证明新实例可用。组成员变化时重新核对当前选择，取消已退役成员的探测，迟到的结果不能写回新实例。
4. **按需复测。** 多个使用者可以共享同一轮测量。探测超时与历史成功分开记录，故障恢复时结合连续观测决定是否切回，避免短暂抖动造成频繁换线。

[Provider 格式与配置](docs/configuration/provider/index.zh.md) · [订阅生命周期](KNOWLEDGE/modules/outbound-provider.md) · [测速与选择](KNOWLEDGE/releases/v0.1.43.md)

### Android 远程配置如何选择订阅代理

SFA 导入远程配置、手动刷新和后台定时更新共用同一套下载逻辑。内核运行时，SFA 从当前生效的 HTTP 或 Mixed 入站读取监听地址、实际端口和认证信息。即使配置使用 `listen_port: 0`，也能找到内核分配的端口。订阅域名最终走哪个出口，由当前路由规则决定。

「设置 → 服务 → 允许不经订阅代理回退」默认开启。找不到可用入站或无法连接代理时，SFA 可以绕过该代理重试一次，Android VPN/TUN 路由仍然生效。关闭此项后，SFA 会直接报告失败。代理认证被拒、订阅服务器返回错误或用户取消更新时，都会结束本次请求。切换配置时，SFA 会重新读取入站和凭据。[订阅代理与回退条件](KNOWLEDGE/releases/v0.1.67.md)

## 内核如何演进

[逐版更新日志](CHANGELOG.md)记录具体配置和升级要求。下面按架构变化梳理各个阶段，追踪同一条连接如何从早期的协议转发，逐渐纳入跨设备、跨客户端的统一管理。

### 0.1–0.1.6　把入站、选路和真实拨号连起来

[首版](KNOWLEDGE/releases/v0.1.md)从 Linux 和 macOS 内核起步，交付 Native Naive 服务端、MASQUE/CONNECT-IP 和默认的 Go TUN 路径。很快遇到的共同问题是：同时上传、查 DNS 和切换网络时，哪条流该先走，哪些结果还可信？

[0.1.3](KNOWLEDGE/releases/v0.1.3.md) 把上传分类、逐流负载均衡和双栈候选带到同一条连接路径，DNS 缓存和地址族判断开始区分网络代次。[0.1.4](KNOWLEDGE/releases/v0.1.4.md) 区分默认路径变化和网络中断，旧流可以按状态排空。[0.1.5](KNOWLEDGE/releases/v0.1.5.md) 再把熄屏、休眠、后台探测与唤醒交给统一的电源状态机。

**[0.1.6](KNOWLEDGE/releases/v0.1.6.md) 确立了实际路径模型。** XHTTP、REALITY 混合密钥和 VLESS 加密接入后，一条规则选中的节点、负责解析目标的代理和最终创建套接字的出口可能各不相同。内核开始沿链检查传输要求、解析归属和嵌套 MTU，把 TUN 收包、嗅探、DNS 分组、双栈拨号、握手和恢复串起来。后来的策略组预检和连接诊断由此能沿真实路径解释问题。

### 0.1.8–0.1.24　让网络判断跟着设备变化

[0.1.8](KNOWLEDGE/releases/v0.1.8.md) 把直连快路的授权交给策略组，[0.1.10](KNOWLEDGE/releases/v0.1.10.md) 补上透明组后面的直连。[0.1.16](KNOWLEDGE/releases/v0.1.16.md) 到 [0.1.20](KNOWLEDGE/releases/v0.1.20.md) 又解决了三个容易混淆的问题：只有链路本地地址时能否访问公网 IPv6，应用缓存中的旧 FakeIP 还能否直接拨号，同一条流的候选策略会不会在建连途中改变。

[0.1.21](KNOWLEDGE/releases/v0.1.21.md) 将 Mieru 的 TCP/UDP 主备传输、SDK 解析和实际套接字接入内核，并用本机网络事实决定向应用呈现的 IPv6 能力。接下来的 [Naive 回退与启动检查](KNOWLEDGE/releases/v0.1.22.md)、[ShadowTLS 认证前限制](KNOWLEDGE/releases/v0.1.23.md)和[半关闭流回收](KNOWLEDGE/releases/v0.1.24.md)把配置错误、路径故障和正常的单向结束分开处理。

### 0.1.25–0.1.42　统一设备数据面与跨端交付

**[0.1.25](KNOWLEDGE/releases/v0.1.25.md) 把设备转发统一到 sing-tun 的 TCP/IP 栈。** 首版已默认走 Go 路径，0.1.3 的默认构建已去掉 `with_gvisor`。这一阶段弃用旧 `stack` 选择，模块图仍有 gVisor 间接依赖。同期接入上游 Forward NAT、UDP 映射和分片改动，扩展 MASQUE 端点与 tailcat，路由和 DNS 开始按服务器地址及搜索域识别网络。

接下来从设备侧修正[跨接口交接](KNOWLEDGE/releases/v0.1.28.md)、[macOS 唤醒和双栈偏好](KNOWLEDGE/releases/v0.1.30.md)、[TUN 复位与 kTLS 尾部交付](KNOWLEDGE/releases/v0.1.31.md)，并让[端点自己的隧道地址](KNOWLEDGE/releases/v0.1.32.md)能由本地网络栈处理。这样，切网后的数据包才会真正走到新接口。

[0.1.34](KNOWLEDGE/releases/v0.1.34.md) 引入发布源码锁，固定内核、依赖、客户端与内嵌仪表板的组合。[0.1.39](KNOWLEDGE/releases/v0.1.39.md) 交付 iOS 自签与本地回环，并将 TLS 握手和 AnyTLS 新会话纳入进程级建连限制。[0.1.42](KNOWLEDGE/releases/v0.1.42.md) 补齐 Apple 配置切换、隧道设置和版本识别。

### 0.1.43–0.1.45　让订阅、协议和客户端看到同一次选择

[0.1.43](KNOWLEDGE/releases/v0.1.43.md) 让外部 Provider 节点直接进入策略组。节点可以随订阅变化后，启动时还没有节点、拨号中途替换同名节点都成了正常情况。[0.1.44](KNOWLEDGE/releases/v0.1.44.md) 引入动态出站关系和拨号租约，给正在使用旧节点的请求留出交接时间。

**[0.1.45](KNOWLEDGE/releases/v0.1.45.md) 把动态配置与正在运行的连接统一起来。** 这轮整合沿三条路径同时推进。

- **选路与解释。** TrustTunnel 和 AmneziaWG 接入公共拨号与设备管理。DNS 历史、双栈候选、`resolve.match_only`、关键词匹配和主动诊断可以追踪同一个目标从解析到握手的过程。
- **策略与客户端。** 隐藏辅助组、共享测速和故障扩大探测减少列表干扰与重复任务。配置分析、最近可用版本恢复、重载和选组回执让客户端能够核对当前实际运行的配置。
- **资源与寿命。** 新建会话和复用连接分开计费。XHTTP 上传共享实例预算，TUN 与 UDP 队列按字节限额，转发缓冲扩容、对象驻留和内存回收开始分别记录。

### 0.1.46–0.1.58　把连接管理延伸到异常和退出路径

[TrustTunnel 回退](KNOWLEDGE/releases/v0.1.46.md)与[移动端构建补齐](KNOWLEDGE/releases/v0.1.47.md)后，[0.1.48](KNOWLEDGE/releases/v0.1.48.md) 将 H3、QUIC、AnyTLS 和 DNS 的实际创建或查询纳入限制，并将本地拥塞与远端故障分开。[0.1.51](KNOWLEDGE/releases/v0.1.51.md) 处理静默断流，切换节点时还可以取消尚未完成的旧拨号。

Go 工具链升级后，[0.1.53](KNOWLEDGE/releases/v0.1.53.md) 修复 iOS 内存压力回调中的崩溃。[0.1.54](KNOWLEDGE/releases/v0.1.54.md) 到 [0.1.56](KNOWLEDGE/releases/v0.1.56.md) 进一步保护旧 FakeIP、正在借出的会话和热更新证书，按实际扩容核算内存，并让 AWG 释放后能按需重建。[0.1.57](KNOWLEDGE/releases/v0.1.57.md) 和 [0.1.58](KNOWLEDGE/releases/v0.1.58.md) 则把启动与退出顺序补齐：解析前先发布缓存和网络状态，停止时等待相关任务退出，Naive 引擎按需启动。

### 0.1.59–0.1.60　跨仓重构上传、隧道与内存路径

[0.1.59](KNOWLEDGE/releases/v0.1.59.md) 在整理上游历史的同时修正 DHCP DNS、REALITY 超时、WireGuard 保活和 Tailscale 按需暂停。**[0.1.60](KNOWLEDGE/releases/v0.1.60.md) 的重点是让主仓和依赖对同一批数据采用一致的处理规则。**

- XHTTP 在已有共享上传预算上增加 H2/H3 可选重叠 POST。MASQUE 数据报在这一版新增独立的共享预算。HTTP/3 收到 GOAWAY 后停止分配新流，只在满足条件时重选连接。
- 下层隧道提供的容量限制传到 QUIC 首包。AnyTLS 与兼容对端协商半关闭，Mieru 可限制服务端空闲 TCP 连接，TUN 读任务改为有数据时再取缓冲。
- FakeIP 地址池耗尽默认拒绝新分配。内存压力下先清缓存，Android 默认不因一次严重内存通知重置网络。配置提交记录先落盘，隧道失败按代次上报。
- SFA 的两个 ABI 首次进入正式下载，macOS 原生 TUN 同期交付，Satelite 和 Apple 客户端配套更新。

### 0.1.61–0.1.63　上游功能落地与客户端接口迁移

[0.1.61](KNOWLEDGE/releases/v0.1.61.md) 处理 H2 请求派发前的 GOAWAY、UoT 写入空间、分地址族路由与 FakeIP 写盘重试。[0.1.62](KNOWLEDGE/releases/v0.1.62.md) 接入 IKEv2、按用户分配 VPN 地址与路由、MASQUE 静态地址和 H2 CONNECT，并适配 Vision 的依赖接口、系统 VPN 恢复与 Darwin 本地 DNS。

[0.1.63](KNOWLEDGE/releases/v0.1.63.md) 将 libbox、Android、Apple 和 Satelite 迁移到 sing-ffi。连接管理拆成单条获取、条件查询和批量事件订阅，本地 DNS 改用异步回调。代理配置可继续使用，嵌入 libbox 的应用需要同步更新绑定。

### 0.1.66　SSTP、分流规则与服务恢复

[0.1.66](KNOWLEDGE/releases/v0.1.66.md) 新增 SSTP 客户端和服务端。路由与 DNS 规则可用 `gateway_mac_address` 区分网关 IP 相同的网络。出站和订阅节点的 `inet4_bind_address`、`inet6_bind_address` 支持 CIDR 前缀。TLS ClientHello 可选 TCP 分段（`segment`）、TLS 记录分片（`record`）或乱序发送（`disorder`）。

同一 UDP 会话访问多个目标时，内核逐个数据报核对实际目的地和当前策略，回包按对应的 FakeIP 映射返回。配置重载失败后，客户端可区分新配置生效和恢复上次可用配置。Apple 设备锁屏期间，后台短暂唤醒会保留暂停状态。「关闭全部」只清理操作发起时的服务实例，待转发任务归还缓冲区后再回收内存。

升级前请检查 Mieru 传输和 MASQUE 站点授权。Mieru 默认拒绝旧版 UDP、`both` 及包含 UDP 的回退配置，建议两端改用 `"transport": "tcp"`。[配置迁移与兼容性](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.66)

### 0.1.67　HTTP/3 稳定性与 Android 更新

[0.1.67](KNOWLEDGE/releases/v0.1.67.md) 修复了 HTTP/3 响应读完后取消读取、随后再次读取可能引起的内核崩溃。正常结束的 QUIC 流再次读取时仍返回 EOF。对端重置流时，跨帧读取会遵守可靠传输边界，避免提前释放未读数据或重复归还流控额度。

SFA 修复了启用 Xposed 后下载完成却等不到安装确认的问题，并让[手动和定时订阅更新](#android-远程配置如何选择订阅代理)使用当前运行的代理入站。用户可在服务设置里关闭代理不可用时的回退。

### 0.1.68–0.1.70　从内存压力治理到按实际释放结果调度与诊断

[0.1.68](KNOWLEDGE/releases/v0.1.68.md) 让内核按同一份压力信息限制建连和缓冲扩容，再根据各组件能释放多少资源、重建要花多少代价安排回收。桌面与服务端也能在仍有连接运行时整理闲置资源。同一轮还修复了链式 SOCKS5 的 UDP 选路和订阅节点换代后的依赖重建。

[0.1.69](KNOWLEDGE/releases/v0.1.69.md) 把 iOS 的普通分层回收交给内存调度器。一次回收结束后，内核根据实际执行结果和新的读数决定下一步。Power Report 可以沿同一个动作编号追踪回收前后的变化，帮助定位内存为什么又涨了上来。

[0.1.70](KNOWLEDGE/releases/v0.1.70.md) 在 Apple Libbox 恢复低开销堆采样，将 iOS 常规压力检查与紧急复测分开。Power Report 增加异步诊断、异常前短时历史与归档缺口记录，使内存变化的调查可以覆盖回收之前和之后。

### 0.1.71–0.1.72　连接全生命周期收敛与跨语言资源管理

[0.1.71](KNOWLEDGE/releases/v0.1.71.md) 是一次跨仓集中融合。DNS 查询与连接租约、HTTP/2 和 HTTP/3 隧道、MASQUE、XHTTP、WireGuard 等按实际创建、使用、取消和退役状态治理，修复旧实例遗留及复用边界，并吸收 TUN TCP、隧道、协议依赖和客户端的兼容改进。新增 `resolve.route_only` 路由动作。

[0.1.72](KNOWLEDGE/releases/v0.1.72.md) 将 iOS/macOS 的实际平台能力、规则集快照和核心选路协调起来，消除无效进程查询；同步 Go→Swift 回调在单次调用结束时释放 Foundation 临时对象。MASQUE 服务端 UDP 队列独立扩容。详见[跨语言内存调查与验证](KNOWLEDGE/reports/2027-01-01-ios-memory-ffi.md)。

### 0.1.73–0.1.74　从分层回收到会话级内存保护

[0.1.73](KNOWLEDGE/releases/v0.1.73.md) 为 iOS 建立 33 / 38 / 42 / 47 MiB 四级内存水位，通过独立的 100 ms 轻量采样检查硬熔断条件。触发终态后撤销后续回收和诊断权限，减少接近系统内存上限时的额外开销。Apple Libbox 同期关闭默认连续堆采样。[内存熔断机制](KNOWLEDGE/modules/ios-memory-fuse-0173.md)

[0.1.74](KNOWLEDGE/releases/v0.1.74.md) 修复持久恢复记录阻断正常连接的问题。保护随每次 VPN 会话自动生效，熔断后无需手动解锁即可正常重连。启动、停止、旧资源清理和异步取消均按实际会话治理，确保迟到的旧回调不能误断新连接。[会话级保护与资源清理](KNOWLEDGE/modules/ios-memory-fuse-session-0174.md)

### 0.1.75　统一精简构建与平台内存档位

[0.1.75 Lite](KNOWLEDGE/releases/v0.1.75.md) 将精简编译白名单保留为正式默认档位，统一 CLI、Android 和 Apple Libbox 的构建能力及验证合同。各平台裁剪 VPN、组网及可选服务能力，继续保留常用代理、QUIC/HTTP 传输、DNS、TUN 与内存治理。具体移除与保留的能力见[平台构建对照](#构建档位)，iOS 会话级内存保护继续沿用原实现。

本轮基于裁剪前 0.1.74 完整内核的低内存 A/B 对照也支持维持桌面标准档、移动低内存档的既有选择。高并发负载中观察到局部内存峰值收益，TrustTunnel H3 单流则存在 CPU 和吞吐代价信号。[构建档位对照](#构建档位) · [低内存 A/B 实测](KNOWLEDGE/reports/low-memory-ab-20270102/README.md)

[完整更新日志](CHANGELOG.md) · [逐版证据与发布范围](KNOWLEDGE/releases/README.md) · [架构评估与历史实验](KNOWLEDGE/reports/core/JiejieBox_工程架构与改造最终评估报告_2026-11-01.md)

## 使用与配置

**[JiejieBox 扩展配置总览与完整示例](docs/FORK-CONFIGURATION.md)** · [当前字段参考](docs/configuration) · [旧配置迁移](docs/migration.md)

配置沿用 sing-box **1.15.0 开发线**。已合入的预发布标签可对照 [v1.15.0-alpha.18 配置快照](https://github.com/SagerNet/sing-box/tree/v1.15.0-alpha.18/docs/configuration)，此后又[分批接入上游变化](KNOWLEDGE/releases/v0.1.62.md)。当前分支未完整合入 `v1.15.0-beta.1`。未改动的字段按[上游配置文档](https://sing-box.sagernet.org/configuration/)使用，遇到版本差异以本仓文档和所用构建为准。

以下 JSON 只列需要合并的字段。示例中的标签、端口、证书和节点参数请换成实际值。合并后用对应平台的 `sing-box check -c config.json` 检查。

<details>
<summary><strong>QUIC 包长</strong> · 初始包大小与路径硬上限</summary>

以下为支持这些选项的 QUIC 配置片段。初始包长适用于 HTTP/3 入站、HTTP 出站、HTTP 客户端和 MASQUE 等使用相应选项的路径。

```json
{
  "initial_packet_size": 1200,
  "initial_packet_size_ceiling": 1300
}
```

- `initial_packet_size` 默认为 `0`，沿用库默认值。示例让连接从 1200 字节开始。
- `initial_packet_size_ceiling` 默认为 `0`，不额外指定上限。示例将上限设为 1300 字节。MASQUE 设置该硬上限时还会关闭路径 MTU 探测。
- 两项非零时均须在 `1200–65535` 范围内，越界会导致启动校验失败。示例用来说明两个值的区别，实际可用载荷还取决于[外层隧道开销](#嵌套隧道与包长)。

[配置边界及兼容性](KNOWLEDGE/releases/v0.1.60.md)

</details>

<details>
<summary><strong>XHTTP</strong> · 上传节奏、会话标识、请求头和填充</summary>

将以下 `transport` 合入出站。模式选择见[四种模式对照](#xhttp-与-xmux)。示例将会话标识和序号放入查询参数，服务端必须按相同布局读取。

```json
{
  "transport": {
    "type": "xhttp",
    "path": "/xhttp",
    "mode": "packet-up",
    "session_placement": "query",
    "session_key": "x_session",
    "seq_placement": "query",
    "seq_key": "x_seq",
    "uplink_data_placement": "body",
    "uplink_http_method": "POST",
    "sc_max_each_post_bytes": "1000000",
    "sc_min_posts_interval_ms": "30",
    "sc_max_inflight_posts": 2,
    "x_padding_bytes": "100-1000"
  }
}
```

| 用途 | 默认值与约束 |
| --- | --- |
| 分批上传 | 默认单次最多 1,000,000 字节，最小发送间隔 30 毫秒。`sc_max_inflight_posts` 默认 1，H2/H3 可设为 2–8。 |
| 会话与序号 | 两者默认放在 `path`，也可选 `query`、`header` 或 `cookie`。默认会话标识为带连字符的 UUID，自定义字符表与长度时成对设置 `session_table` 和 `session_length`。 |
| 上行数据 | 默认使用 `POST`，`uplink_data_placement` 默认 `auto`。只有 `packet-up` 支持把载荷放入 `header` 或 `cookie`，可配合 `uplink_data_key` 和 `uplink_chunk_size`。 |
| 填充 | `x_padding_bytes` 默认 `100-1000`。`x_padding_obfs_mode` 默认关闭。启用后可用 `x_padding_placement` 选择 `queryInHeader`、`query`、`header` 或 `cookie`，`x_padding_method` 支持 `repeat-x` 和 `tokenish`。 |
| 请求头 | 内核按识别到的 User-Agent 补齐相应请求头。流式模式默认发送 gRPC 内容类型，设置 `no_grpc_header: true` 前请确认反向代理不会缓冲请求体。 |

[复用示例](docs/FORK-CONFIGURATION.md#xhttp-与-xmux) · [会话与填充](docs/FORK-CONFIGURATION.md#xhttp-会话布局与-padding)

</details>

<details>
<summary><strong>XMUX</strong> · 连接池规模、复用次数、轮换与保活</summary>

以下是省略 `transport.xmux` 或传入空对象时采用的整组默认值。片段放在 XHTTP 的 `transport` 内。

```json
{
  "xmux": {
    "max_connections": "3",
    "h_max_request_times": "600-900",
    "h_max_reusable_secs": "1800-3000"
  }
}
```

**显式设置任一字段后，其余范围字段按零值处理。** 例如只写 `max_connections` 时，连接不再按上述默认的请求次数和时长轮换。希望保留这两项限制时请一并填写。

- `max_connections` 限制池内连接数，`max_concurrency` 限制单连接并发流数，两者不能同时设为正值。
- `c_max_reuse_times` 限制连接借出次数，`h_max_request_times` 统计 HTTP 请求，`h_max_reusable_secs` 限制可复用秒数。范围值在相应对象创建时抽取。
- `h_keep_alive_period` 是整数秒，控制 H2 读空闲探测。0 沿用默认值，负数关闭探测。

</details>

<details>
<summary><strong>VLESS Encryption、REALITY 与 Vision</strong> · 加密参数串、票据和传输组合</summary>

VLESS 出站的 `encryption` 与 `uuid` 同级，省略、空字符串或 `none` 均关闭应用层加密。请使用服务端生成的完整客户端参数串。以下尖括号内容为占位符。

```json
{
  "encryption": "mlkem768x25519plus.native.1rtt.<服务端提供的公钥>"
}
```

```text
mlkem768x25519plus.<native|xorpub|random>.<0rtt|1rtt>[.<padding>…].<key>[.<key>…]
```

| 参数段 | 选择与约束 |
| --- | --- |
| 外观 | `native` 保留原生外观，`xorpub` 对传递的公钥部分做异或处理，`random` 让数据呈随机字节外观。 |
| 握手 | `1rtt` 执行完整握手，`0rtt` 允许用有效票据恢复。自定义填充段只能用于 `1rtt`，且必须位于所有公钥之前。 |
| 公钥 | 至少一个，多个按服务端提供的顺序以点分隔。使用无填充的 Base64URL 编码，解码后为 32 字节的 X25519 或 1184 字节的 ML-KEM-768 公钥。 |

若还要指定 REALITY 的密钥份额，将以下字段合入已有 TLS 配置，保留服务端要求的公钥、short ID、SNI 和 uTLS 指纹。

```json
{"tls":{"enabled":true,"reality":{"enabled":true,"key_share":"hybrid"}}}
```

省略 `key_share` 沿用指纹，也可指定 `classical` 或 `hybrid`。`flow: "xtls-rprx-vision"` 需要直接访问 TLS 连接，不能与 XHTTP 等 V2Ray 传输叠加。

[REALITY](docs/FORK-CONFIGURATION.md#reality-混合密钥份额) · [VLESS](docs/FORK-CONFIGURATION.md#vless-加密)

</details>

<details>
<summary><strong>Native Naive、TrustTunnel 与 HTTP</strong> · 区分出站回退、入站监听和认证前限额</summary>

Naive 与 TrustTunnel 出站可为新会话启用 H3 → H2 回退。默认关闭，要求同一节点同时提供 QUIC 和 TCP/H2。

```json
{"quic":true,"quic_fallback_to_h2":true}
```

TrustTunnel 回退后冷却 30 秒，由新请求重试。认证或证书失败不触发降级。入站 `network` 选择外层监听。Naive 出站另有 `insecure_concurrency` 与 `insecure_concurrency_single_engine`，仅适用于带 Cronet 的档位。

Native Naive 入站可按来源限制连接并限制读头时间。

```json
{
  "max_concurrent_streams":128,
  "server_limits":{"max_connections":512,"max_connections_per_ip":16,"header_timeout":"10s"}
}
```

HTTP 入站另外用 `unauthenticated_limits` 限制认证前并发与请求速率。HTTP、MASQUE 入站的 `quic_congestion_control` 和 `bbr_profile` 不能同时指定。

[Naive 出站](docs/FORK-CONFIGURATION.md#naive-h3-回退与单引擎并发) · [服务端限制](docs/FORK-CONFIGURATION.md#naive-服务端资源限制) · [HTTP](docs/FORK-CONFIGURATION.md#http-h2h3-服务端与认证前限制) · [TrustTunnel](docs/FORK-CONFIGURATION.md#trusttunnel-入站与出站)

</details>

<details>
<summary><strong>AnyTLS 与 Mieru</strong> · 认证回退、传输切换和空闲回收</summary>

AnyTLS 入站必须启用 TLS。可以用 `fallback_for_alpn` 为不同的协商结果指定后端。若协商出 `h2`，后端需要能接收解密后的 HTTP/2 数据。配置了映射却没有匹配项时，连接会被拒绝。只有未协商 ALPN 时才使用默认 `fallback`。

```json
{"fallback":{"server":"127.0.0.1","server_port":8080},
 "fallback_for_alpn":{"h2":{"server":"127.0.0.1","server_port":8081}}}
```

AnyTLS 出站的 `idle_session_check_interval` 与 `idle_session_timeout` 默认均为 30 秒，`min_idle_session` 默认 0。

Mieru 的旧 UDP 传输及包含 UDP 的 fallback 默认被禁用；只有出站与入站都显式设置 `allow_insecure_legacy_udp: true` 才可启用，且这是仍有已知密码学风险的旧协议，详见 [Mieru UDP 传输安全合同](docs/fork/mieru-udp-carrier-safety.zh.md)。启用后，备用 UDP 端口必须由服务端开放。主备不能使用 `both` 或 `no_wait`，切换只影响新会话。

```json
{"transport":"tcp","server_port":8443,"allow_insecure_legacy_udp":true,"fallback":{"enabled":true,"transport":"udp","server_port":8444}}
```

Mieru 入站 `tcp_idle_timeout` 默认关闭，开启时至少 `1m`。

[AnyTLS 入站](docs/configuration/inbound/anytls.md#fallback) · [空闲会话](docs/configuration/outbound/anytls.zh.md) · [Mieru 传输安全合同](docs/fork/mieru-udp-carrier-safety.zh.md) · [Mieru 配置](docs/FORK-CONFIGURATION.md#mieru-tcp--udp-回退)

</details>

<details>
<summary><strong>MASQUE 与 AmneziaWG</strong> · 区分内外层 DNS、设备参数和 peer 保活</summary>

`masque-client` 端点分别引用两个已定义的 DNS 服务器。外层解析器应能在隧道建立前工作。

```json
{"domain_resolver":"bootstrap","inner_domain_resolver":"inner-dns","version":3,"disable_version_fallback":false}
```

旧版或对应源码构建中的 AWG 参数直接放在 WireGuard 端点，握手参数应与对端一致；当前正式 Lite 构建不接受这部分配置。

```json
{"jc":4,"jmin":40,"jmax":80}
```

`persistent_keepalive_interval` 放在单个 peer 内。普通构建使用固定秒数，区间值如 `"20-30"` 和 AWG 扩展需要 `with_awg`。

[MASQUE](docs/FORK-CONFIGURATION.md#masque-内外两套-dns) · [AWG](docs/configuration/endpoint/wireguard.zh.md#amneziawg-扩展)

</details>

<details>
<summary><strong>VPN 用户与认证路由</strong> · MASQUE 地址池与历史 VPN 配置</summary>

当前 Lite 支持 MASQUE，IKEv2/OpenVPN 配置仅保留作历史参考。

服务端的 `users[].address` 必须是所属地址池内的网络前缀。同一用户名不能配置冲突的范围。以下假设服务端地址池包含 `10.8.0.0/16`。

```json
{"users":[{"username":"team","password":"替换为密码","address":["10.8.1.0/24"]}]}
```

在 `route.rules` 中匹配认证身份。DNS 规则也支持 `auth_user`。

```json
{"auth_user":["team"],"action":"route","outbound":"office"}
```

IKEv2 需编入 `with_ikev2`。MASQUE 客户端另支持静态 `address`、`protocol` 和 `capsule_include_context_id`，应与对端协商方式匹配。

[端点字段](docs/configuration/endpoint) · [认证身份传递](KNOWLEDGE/releases/v0.1.62.md)

</details>

<details>
<summary><strong>双栈优选</strong> · 优先尝试 IPv4 或 IPv6，或严格限定地址族</summary>

将以下片段合入需要指定解析策略的出站。`dns-a` 要替换为已有 DNS 服务器的标签。以下示例优先尝试 IPv6，仍允许 IPv4 接替。

```json
{
  "domain_resolver": {
    "server": "dns-a",
    "strategy": "prefer_ipv6"
  }
}
```

| `strategy` | 对本次解析与拨号的影响 |
| --- | --- |
| `prefer_ipv4` / `prefer_ipv6` | 优先尝试指定地址族，另一族仍可参与。适合两种网络都可用、希望保留回退的情况。 |
| `ipv4_only` / `ipv6_only` | 只使用指定地址族。即使另一族能连通，也不会自动放宽限制。 |

不指定偏好时沿用出站自身的解析策略。代理节点的服务器地址和交给远端解析的目标可以使用不同策略。需要调整候选之间的等待时间时，`fallback_delay` 建议写为 `"300ms"` 等带单位的时长。它控制拨号间隔，与策略组切换节点的 `failover` 分别生效。

[地址族配置示例](docs/FORK-CONFIGURATION.md#指定地址族策略) · [双栈优选原理](#双栈优选与路径恢复)

</details>

<details>
<summary><strong>DNS 与 FakeIP</strong> · 多上游、广告拦截、负缓存与地址池保护</summary>

以下为 `dns` 内的片段，`dns-a`、`dns-b` 另行定义。

```json
{
  "servers":[
    {"type":"group","tag":"pool","servers":["dns-a","dns-b"],"mode":"fastest","win_ttl":"5m","error_ttl":"2m"},
    {"type":"fakeip","tag":"virtual","inet4_range":"198.18.0.0/15","exhaustion":"refuse"}
  ],
  "rules":[{"domain_suffix":["ads.example.org"],"action":"adblock"}]
}
```

- **多上游与双栈。** DNS 分组可以优先沿用稳定成员、选择响应最快的成员或并行查询。相同查询可共享结果，较快返回的地址族先参与拨号，另一族随后加入。搜索域候选返回 SERVFAIL 时仍可继续尝试，超时也不会被误存为域名不存在。[DNS 分组](docs/FORK-CONFIGURATION.md#dns-分组) · [请求共享](KNOWLEDGE/modules/dns-demand.md) · [搜索域与缓存](KNOWLEDGE/releases/v0.1.60.md)
- **本地广告拦截。** `dns.rules` 的 `adblock` 动作可以匹配域名或本地规则集，命中后直接返回带 SOA 的 NXDOMAIN，不向上游查询。对于上游确认不存在的域名，负缓存还可减少 A、AAAA 之间的重复查询。[本地规则集](docs/FORK-CONFIGURATION.md#使用本地广告规则集) · [拦截实现](KNOWLEDGE/modules/dns-adblock-action.md) · [负缓存条件](docs/DNS-NXDOMAIN.md)
- **FakeIP 地址保护。** 应用可能在服务重启或地址池变更后继续使用旧地址。内核保留退役地址记录，避免把旧地址当普通 IP 直连。地址池耗尽时默认拒绝新分配，显式选择 `wrap` 才会循环复用，此时仍持有旧地址的应用可能连到其他域名。[地址池与耗尽策略](docs/configuration/dns/server/fakeip.zh.md#exhaustion) · [映射与持久化](KNOWLEDGE/releases/v0.1.61.md)

动态 ECH 配置按查询名缓存，同名并发查询只发起一次。服务端返回的重试配置绑定到当前这次拨号，避免把一次连接中的协商结果误用到其他请求。[ECH、TTL 与 DNS 预览](KNOWLEDGE/releases/v0.1.60.md)

</details>

<details>
<summary><strong>路由与流量接入</strong> · 按 IP 匹配、保留域名、串联代理与控制直连快路</summary>

### 入口、嗅探与分流

**TUN 与系统代理。** TUN 先识别需要劫持的 DNS 请求，再判断路由地址集。IPv4 和 IPv6 分别匹配，避免只指定 IPv4 范围时连带排除 IPv6。使用系统代理时，Mixed 入站可在一个端口接收 HTTP 和 SOCKS 请求。[TUN 配置](docs/configuration/inbound/tun.zh.md) · [入口与转发路径](KNOWLEDGE/modules/data-path-optimization.md)

**识别协议和域名。** `sniff` 可从 HTTP 请求、TLS 握手和 QUIC 首包提取分流信息。握手跨包时，内核在时间和缓冲上限内等待更多数据，已读内容随后交回转发路径。[嗅探动作](docs/configuration/route/rule_action.zh.md#sniff) · [识别与路由](KNOWLEDGE/modules/sniff.md)

**按 IP 选路，保留原域名。** 例如先判断目标是否落在内网网段，命中则直连，其余交给远端代理。把下面的动作放在 IP 匹配规则之前，解析结果只用于判断，支持域名的代理仍能收到原始域名。

```json
{ "action": "resolve", "match_only": true }
```

路由和 DNS 规则还可以按 `dns_server_address`、`dns_search_domain` 区分公司与家庭网络。较大的 `domain_keyword` 集合会预先编译，减少每次查询逐项匹配的工作。[路由规则](docs/configuration/route/rule.zh.md) · [DNS 规则](docs/configuration/dns/rule.zh.md) · [match_only](docs/configuration/route/rule_action.zh.md#match_only) · [规则实现](KNOWLEDGE/modules/rules-and-groups-0145.md)

### 链式代理与直连快路

- **SOCKS 出站**可以分别指定代理服务器的解析器和最终目标的解析方式。`tcp_preconnect` 只用于 SOCKS5 TCP CONNECT，适合频繁建立短连接的场景。[SOCKS 出站示例](docs/FORK-CONFIGURATION.md#socks-目标解析预连接与复制调优) · [地址族策略](docs/FORK-CONFIGURATION.md#指定地址族策略)
- **直连快路**由 `selector` 或 `urltest` 上的 `fast_path` 控制。两个组可以引用同一个 direct 节点，一个允许快路，另一个保留常规转发。嵌套组从外向内取第一处显式设置，最终仍要检查绑定地址和路由标记等约束。[配置示例](docs/FORK-CONFIGURATION.md#fast-path-组策略) · [快路判定](KNOWLEDGE/modules/fast-path-group-policy.md)

将以下字段合入下游 SOCKS5 出站。`detour` 指向前一跳，`domain_resolver` 解析代理地址，`destination_dns_ownership` 开启后由本地解析目标并向代理交付 IP。

```json
{"detour":"first-hop","domain_resolver":"dns-a","destination_dns_ownership":true,
 "tcp_preconnect":{"enabled":true,"min_idle":2,"max_idle":4,"idle_timeout":"20s"}}
```

链路必须提供下一跳需要的传输能力。要保留域名给远端解析，请勿同时开启目标本地解析。

</details>

<details>
<summary><strong>订阅与测速</strong> · 筛选 Provider 节点、隐藏辅助组、按需测速与故障切换</summary>

### 订阅与测速

**首次启动与断网恢复**

远程订阅可以从上次缓存恢复，也可以在没有缓存时用 `initial_path` 指定的本地文件提供首批节点。`initial_path` 与缓存文件路径 `path` 互斥。没有可用节点时，依赖该订阅的组可以等待首次发布，期间的拨号错误会指出正在等待的 Provider。

如果默认出口本身就依赖这份订阅，首次下载应使用独立的 `http_client`，同时检查订阅域名的 DNS 路径。否则下载请求可能在取得节点前就需要用到这些节点。远程刷新间隔 `update_interval` 默认 24 小时，最短 1 小时。

**订阅更新时保留可用节点**

出站 Provider 支持远程订阅、本地文件和内联节点。比如从两份订阅里筛出香港节点，交给同一个自动选择组，再用 `hidden` 在支持的客户端里隐藏辅助组。隐藏后仍能被路由和其他策略组引用。

刷新时只替换发生变化的节点。订阅仅调整排序或格式时，已有连接继续使用原对象。如果酒店 Wi-Fi 把订阅下载重定向到登录页，解析失败后仍保留上一次有效节点。首次加载前可用静态节点兜底。

[Provider 配置](docs/configuration/provider/index.zh.md) · [远程订阅与链式代理](docs/FORK-CONFIGURATION.md#远程订阅与链式代理) · [节点替换与拨号租约](KNOWLEDGE/modules/outbound-provider.md)

```json
{
  "providers":[{"type":"remote","tag":"airport","url":"https://example.org/sub","update_interval":"6h"}],
  "outbounds":[{"type":"urltest","tag":"auto","outbounds":[],"providers":["airport"],
    "include":"香港|HK","exclude":"expired","hidden":true,"expected_status":"204",
    "failover":{"widen_after":2,"settle_after":3,"recover_after":2,"tolerance":50}}]
}
```

`use_all_providers` 可纳入全部来源。`hidden` 只适用于策略组。需要多节点分流时，可单独添加以下出站。

```json
{"type":"loadbalance","tag":"pool","outbounds":["a","b"],"strategy":"round_robin","failover":true}
```

### 测速与负载均衡怎么选

**两个组的 `failover` 类型不同。** URLTest 使用对象，省略时每轮探测全组，写成 `{}` 即启用稳定探测。上面的示例列出了默认阈值。

| URLTest 的 `failover` 子字段 | 默认值 | 生效条件 |
| --- | --- | --- |
| `widen_after` | 2 轮 | 稳定成员连续失败或缺失后扩大探测范围 |
| `settle_after` | 3 轮 | 挑战节点连续领先且每轮优势超过容差后接替稳定成员 |
| `recover_after` | 2 轮 | 扩大探测期间，稳定成员连续健康后收窄范围 |
| `tolerance` | 50 ms | 判断挑战节点领先幅度的阈值，位于 `failover` 对象内 |

**LoadBalance** 使用布尔值 `failover`，默认关闭。普通组开启后最多重试一个备用成员，嵌套组共享重试预算，包含首次拨号最多三次尝试。下面的片段使用一致性哈希，并让健康检查只接受 HTTP 204。

```json
{
  "type": "loadbalance",
  "tag": "site-pool",
  "outbounds": ["a", "b"],
  "strategy": "consistent_hashing",
  "url": "https://www.gstatic.com/generate_204",
  "expected_status": "204",
  "interval": "3m",
  "failover": true
}
```

- `strategy` 可选 `round_robin`（默认）、`consistent_hashing` 或 `sticky_sessions`。负载均衡组不按延迟排名，`tolerance` 不参与成员分配。
- 负载均衡组省略 `url` 时关闭主动健康筛选，启用后默认每 3 分钟检查一次。`failover` 单独控制真实拨号失败后的重试与故障记录。
- 两类组都支持 `expected_status`。留空时不限制 HTTP 状态码，也可以填写 `200-299` 或 `200/204/301-399`。若测速地址应返回 204，限定为 `204` 可以排除返回 200 的门户登录页。

[测速记录如何使用](#测速与节点健康管理) · [分组与分配算法](#策略组与逐流负载均衡) · [URLTest 探测策略](docs/configuration/outbound/urltest.zh.md#failover) · [状态码示例](docs/FORK-CONFIGURATION.md#urltest-状态码限制) · [负载均衡](docs/FORK-CONFIGURATION.md#负载均衡与故障重试) · [策略组实现](KNOWLEDGE/modules/rules-and-groups-0145.md)

</details>

<details>
<summary><strong>性能与资源管理</strong> · 上传调度、下载连接复用与内存压力</summary>

### 上传限速与流量分类

云盘备份和网页请求共用一条上行链路时，可用 `route.traffic_scheduler.upload_rate` 设置总上传速率，再给不同出站设置 `traffic_class`。例如把总速率设为 `8 MiB/s`，把备份标为 `bulk`，网页请求标为 `interactive`，让调度器区分批量传输和交互流量。限速只覆盖受管理的用户态上传，下载流量不受影响。[完整示例](docs/FORK-CONFIGURATION.md#上传限速与流量分类) · [调度与转发](KNOWLEDGE/modules/data-path-optimization.md)

```json
{
  "route":{"traffic_scheduler":{"upload_rate":"8 MiB/s"}},
  "outbounds":[{"type":"direct","tag":"backup","traffic_class":"bulk"}],
  "http_clients":[{"tag":"downloads","engine":"go","version":2}],
  "services":[{"type":"oom-killer","tag":"guard","memory_limit":"128 MiB","safety_margin":"8 MiB"}]
}
```

未指定上传速率时不建立整形队列。远程订阅和规则集可用 `http_client` 引用同一个下载客户端。`memory_limit` 与 `safety_margin` 是示例预算，不代表各平台的系统上限。内存服务可用 `min_interval`、`max_interval` 调整采样间隔，自动建连限额由运行时按压力调整。

[下载与窗口](docs/FORK-CONFIGURATION.md#共享-http-client-与规则集下载) · [内存管理](docs/FORK-CONFIGURATION.md#内存管理服务) · [并发准入](KNOWLEDGE/modules/resource-admission.md)

</details>

<details>
<summary><strong>平台与 TUN</strong> · Android Root、Linux 多队列及 iOS 本地回环</summary>

**Linux 多队列**沿用上游的 `multi_queue`，需要 Linux 原生 TUN 和默认 Go 栈。使用平台接口或传入现成的 `file_descriptor` 时不能开启多队列。现成文件描述符也不能与 `auto_redirect` 一起使用。

**Android 自动重定向**由 SFA 提供 Root 开关。应用提供覆盖值时以开关为准，启用还要求 `auto_route: true`。在 Info 日志中查找 `auto_redirect decision` 可核对覆盖前后的值，`auto_redirect started` 则说明重定向已经启动。

**手动分流与 DNS** 可以分开设置。以下片段合并到 TUN 入站。关闭自动路由时，省略 `dns_mode` 默认禁用 TUN DNS。显式启用后，libbox 仍会向平台提供 DNS 地址，Apple 扩展也可据此设置隧道 DNS。路由范围需自行安排。

```json
{
  "auto_route": false,
  "dns_mode": "native"
}
```

[TUN 字段说明](docs/configuration/inbound/tun.zh.md) · [分流与诊断变化](KNOWLEDGE/releases/v0.1.64.md)

**iPhone / iPad** 可在客户端开启[本地签名回环](#ios-本地回环)，无需编辑 JSON。客户端在启动或重载时将 `10.7.0.1` 合并到第一个 TUN 的 `loopback_address`，并为这个地址添加 iOS 主机路由。原有回环地址会保留。关闭开关后，客户端停止自动添加该地址，手动配置的地址仍然有效。

完整回环支持使用默认 Go 栈。无需添加已弃用的 `stack` 字段。旧配置若显式指定了 `system`、`mixed` 或 `gvisor`，请先核对[协议栈限制](docs/IOS-SELFSIGN-AND-LOOPBACK.md#当前兼容性与续签方式)。

[TUN 回环字段](docs/configuration/inbound/tun.zh.md#loopback_address) · [Apple 客户端与隧道实现](KNOWLEDGE/modules/apple-selfsign-loopback.md)

</details>

## 转发与内存

### 首包只交付一次，尾包也要读完

从 Mixed 端口读取 SOCKS 或 HTTP 握手时，应用的第一段数据可能已经到达。TUN 嗅探也可能先读到几个分片。JiejieBox 把这些已读字节连同连接一起交给下一层。无法保证读取期限的报文传输会停止继续探测，把已有首包交还转发路径，避免为识别协议一直等下去。

转发结束时，TCP 的发送方向和接收方向可以在不同时间结束。支持半关闭的路径会继续读取剩余响应。Linux kTLS 同一次读取既得到数据又遇到关闭通知或错误时，先交付数据，再报告结束。对端已经消失的半关闭连接则有界回收，避免长期占用套接字。

[首包与分片嗅探](KNOWLEDGE/modules/sniff.md) · [kTLS 尾部交付](KNOWLEDGE/modules/buffer-ownership.md) · [半关闭流回收](KNOWLEDGE/releases/v0.1.24.md)

### 哪些路径可以少复制一次

| 数据路径 | 处理方式 |
| --- | --- |
| Linux TCP 转发 | 两端连接和包装层都支持时使用 `splice`，让数据留在内核中移动。握手阶段缓存的首包仍需先交付，不能跨过加密、限速或必须观察载荷的处理步骤。 |
| AnyTLS、Naive、UoT | 有足够预留空间时直接写入帧头或填充。Naive 还要满足完整帧的长度限制，空间不足时改用合适的缓冲区。 |
| MASQUE、Hysteria2、TUIC | 支持移交的数据报由发送队列接管，调用方不再复制或提前释放。批量发送只接受一部分时，剩余数据包仍由原持有者处理。 |
| Shadowsocks | 在特定读取路径保留一次可复用缓冲区之间的复制。跨过池容量边界反而可能让每次读取都申请新数组。 |
| TUN 与 NAT | 单包回写可复用调用方提供的切片。批读、分片、队列取消和设备关闭都要归还各自占用的缓冲区与字节额度。 |

**直连卸载和零拷贝解决的是两个问题。** 前者检查路由结果、真实套接字选项、目标改写、FakeIP 和流量观察要求是否允许系统直接转发。后者优化仍由代理转发的数据。普通 TUN 命中 direct 不代表已经绕过用户态，Linux 的透明代理卸载也有独立的入口要求。

[直连卸载与转发](KNOWLEDGE/modules/data-path-optimization.md) · [缓冲区所有权](KNOWLEDGE/modules/buffer-ownership.md) · [包长与池容量](KNOWLEDGE/modules/mtu-and-geometry.md)

### 并发峰值从哪里来

一次订阅刷新可能同时保留新旧规则集，自动测速开始建立大量 TLS 会话，后台下载又在扩大转发缓冲。只限制连接数，管不到这些同时发生的分配。内核分别处理六个阶段。

| 阶段 | 限制与回收方式 |
| --- | --- |
| 创建 | `resourceguard` 使用已有的压力信息，限制高成本握手与会话创建。允许复用的请求优先走现有连接，交互流量有预留额度。连续快速失败时还会限制重试速率。 |
| 排队 | TUN、UDP NAT、XHTTP 和 MASQUE 分别按字节限制积压。TCP 能等待时向上游施加背压，UDP 超限按数据报处理。取消、出队和关闭都要归还额度。 |
| 扩容 | 双向转发按实际增长的缓冲区计费。没有扩容空间时继续用小缓冲传输。XHTTP 还区分有效载荷、底层数组容量和扩容时新旧数组重叠的峰值。 |
| 驻留 | 按连接、会话、流、设备和网络代次记录仍然存活的对象。停止接收新请求的旧连接，只要仍有流在使用，就仍计入占用。 |
| 构建与替换 | 大规则集可流式下载、校验和解析。根据压力限制新旧版本并存期间的构建工作，保留未变化的订阅节点，待新版本可用再切换。 |
| 回收 | 记录每轮清理的对象、前后内存占用与收益。短期内反复清理却收益很低时进入冷却，避免持续消耗 CPU。 |

### 资源预算按什么计算

一条下载连接可能同时用到协议接收窗口、转发缓冲和设备队列。应用暂停读取时，各层看到的积压不同，采取的措施也不同。

- **协议看未读数据。** 例如 Mieru 独占底层连接时，接收预算统计还没交给应用的明文有效载荷。这个数字不包含底层数组尚未使用的容量。
- **转发看实际持有的缓冲。** 上行和下行分别计算。普通复制可能只持有一个增长后的缓冲，批量读取则可能要等写入方交付整批才能归还。扩容前要把这一方向同时持有的缓冲都算进去。
- **设备看排队字节。** [UDP NAT 和内存型 TUN 的队列预算](#udp-与内存设备如何限制积压)分别约束会话、NAT 实例和设备。单会话的积压已经计入 NAT 总额，不能把这些上限相加当作进程内存上限。
- **进程还要看实际驻留。** 空队列仍可能保留数组，已停止接收新请求的连接也可能还在排空。判断回收效果时需要结合 Go 堆、原生引擎、系统套接字与平台报告的实际占用。

[接收与扩容预算](KNOWLEDGE/modules/receive-budget-and-memory-gate.md) · [创建准入](KNOWLEDGE/modules/resource-admission.md) · [排队、扩容与驻留](KNOWLEDGE/modules/buffer-ownership.md) · [规则集下载](docs/FORK-CONFIGURATION.md#共享-http-client-与规则集下载)

## 内存回收与压力调度

### 先限制增长，再决定释放什么

一条下载还在传输，其他连接已经结束。此时可以清理过期的 DNS 缓存、缩小闲置的 TUN 读池，或释放暂时用不到的出站实例。仍被下载占用的缓冲区和共享连接要保留。内核会检查实际引用，避免刚释放的解析器或连接池马上又被重建。

**增长与回收共用压力信息。** 内核通过 `resourceguard` 限制高成本建连、转发缓冲扩容和后台构建。iOS 隧道扩展中的 `MemoryDirector` 再按可释放容量、重建成本和共享关系选择回收动作。普通整理和定向回收共用执行器，紧急处理可以优先执行。

**按需创建与及时退役。** WireGuard 等重型端点将创建中对象纳入驻留预算，关闭时取消等待，旧实例不会在新一代启动后迟到发布。主动 Flow 退役由调度器按 15 秒间隔安排。HTTP 底层传输关闭时一并处理经 detour 创建的拨号器，降低反复重载的残留成本。

**按实际释放结果决定下一步。** 例如关闭一条流后，写入方可能还持有最后一块缓冲。内核会等实际归还再评估下一条流，等待期间仍可整理 DNS 和 TUN。若普通整理暂时排不上，符合条件的机会会留到下一轮。没有执行、读数缺失和实际收益很小分别处理，避免重复清理或错过真正可释放的资源。

[压力预算与回收机制](KNOWLEDGE/modules/chain-and-memory-0168.md#内存压力回收与复测) · [回收决策与复测](KNOWLEDGE/modules/memory-reclaim-closed-loop-0169.md)

### Apple 桥接对象及时释放

Apple 客户端声明实际可用的进程查询与邻居解析能力，普通非越狱 iPhone 不再反复发起无效进程查询。同步 Go→Swift 调用在局部 autorelease pool 内完成，及时析构 Foundation 临时对象，避免跨大量调用积累。规则集按同一快照处理能力需求和匹配结果。

[平台能力与 FFI 内存调查](KNOWLEDGE/reports/2027-01-01-ios-memory-ffi.md)

### 桌面与服务端的空闲整理

未启用自动内存管理服务的桌面和服务端实例每分钟检查一次连接活动。出现新流或连接数下降时才检查过期缓存和空闲资源池。即便还有长连接在运行，也能收回其他连接留下的闲置资源。

连续没有释放资源时，下次尝试依次推迟到 10、20、40 分钟，最长 60 分钟。确认有资源释放后恢复正常节奏。这条路径不主动拨号、不强制 GC，也保留 FakeIP 映射和在途 DNS 查询。已有自动管理服务的实例及 iOS、Android 使用各自的管理入口。

[空闲整理与低收益退避](KNOWLEDGE/modules/chain-and-memory-0168.md) · [内存管理服务配置](docs/FORK-CONFIGURATION.md#内存管理服务)

### 用 Power Report 追踪内存变化

内存回收后又涨了上来，可以按动作编号对照**回收前、执行结束、后续复测**三个时点，查看哪些步骤实际执行、为什么跳过某项操作，以及哪些连接、缓存或队列仍在占用资源。报告区分冷启动与中途开启，首次确认空载也有单独记录。

- **看资源明细。** 同一次采样可以查看 DNS 缓存、TUN 读池、共享会话、XHTTP 上传队列和用户态流式读缓冲。Windows 还可查看进程工作集、私有提交量、句柄和线程。各项容量和进程实际占用分开记录，缺测项标为未知。
- **低开销采样。** Apple Libbox 默认关闭连续 Go 堆采样，专项诊断仍可显式开启；运行时计数照常，常规压力检查按状态退避，紧急复测与异步诊断记录独立调度。诊断保留异常前短时历史，并标记归档缺口。
- **长时间记录。** 单份报告达到 32 MiB 后自动归档并续写。危急期间继续记录关键事件，暂停新的 CPU 性能采样。紧急网络重置后跳过同步全堆转储，完整转储仍可手动生成。
- **查看与导出。** iPhone TestFlight 和自签 IPA 默认开启 Power Report，设置中可以关闭，已保存的选择优先。Windows 与 Apple 查看器可以导出中断后留下的草稿，离线工具保留有效记录并标明缺口。

[Power Report 与内存诊断](KNOWLEDGE/modules/power-report-diagnostics-0169.md) · [采样与诊断调度](KNOWLEDGE/modules/power-report-diagnostics-0170.md) · [离线分析工具](scripts/memdiag/README.md)

## 移动端内存与低功耗

### 熄屏、锁定和休眠分别处理

客户端上报屏幕、锁定、前后台和网络状态，内核统一决定哪些任务可以运行。屏幕亮起不等于设备已经解锁，熄屏也不意味着现有隧道应该断开。对按需启停的隧道，实际载荷活动会延后暂停判断，让仍在传输的业务继续运行。

| 设备状态 | 内核动作 |
| --- | --- |
| 活跃 | 按需创建连接和隧道，复用已有会话。测速、解析和订阅刷新可共享相同工作。 |
| 熄屏或短暂静默 | 保留可用连接。后台任务按各自时机延后，避免因一次屏幕变化清空所有连接池。 |
| 深度休眠 | 推迟允许延后的 DNS 乐观刷新和仪表板下载。必要的超时、资源清理与内存监测仍有运行机会。 |
| 唤醒 | 按休眠时长判断哪些连接可继续使用，哪些需要停止复用，哪些空闲资源应当释放。按需求分批恢复，清理动作本身不主动拨号。 |

[电源状态机与定时器](KNOWLEDGE/modules/power-mobile-lifecycle.md) · [低功耗设计起点](KNOWLEDGE/releases/v0.1.5.md)

### 切网时避免所有连接一起重建

手机离开 Wi-Fi 后，应用可能持续向旧 UDP 映射重发。默认接口变化时，内核先发布新接口，再通知组件恢复。旧数据报流不会仅因应用不断上行重试就一直续期。新连接重新获取 DHCP DNS 和地址族能力，旧查询的迟到结果不能覆盖新网络。

旧连接集中排空后，拨号调速器会在短窗口内限制并发重建。等待中的请求在有空位、到期、取消或窗口结束时被唤醒，减少轮询。对于支持路径迁移的 QUIC 连接，运行时可以尝试验证新路径，避免无条件重做整次握手。

[换网交接](KNOWLEDGE/releases/v0.1.28.md) · [恢复与拨号调速](KNOWLEDGE/modules/data-path-optimization.md) · [QUIC 迁移](KNOWLEDGE/releases/v0.1.45.md)

### 降低常驻占用，保留正在使用的资源

- **移动端缓冲档位。** 启用低内存构建后，通用缓冲与 UDP 缓冲的基准尺寸分别从 32 KiB、16 KiB 降到 16 KiB、8 KiB。具体协议仍须为帧头、填充和最大包长留足空间。Go TUN 的空闲读任务等数据到达再申请缓冲。[缓冲区档位](KNOWLEDGE/modules/mtu-and-geometry.md) · [低内存开关 A/B 实测](KNOWLEDGE/reports/low-memory-ab-20270102/README.md) · [TUN 按需分配](KNOWLEDGE/releases/v0.1.60.md)
- **限制未读数据。** 对启用了接收预算的 Mieru 独占流，应用读取较慢时可以暂停继续积压。多个会话共享底层连接时，不能因为一条慢流堵住整个读取循环。iOS Network Extension 还有单独的 QUIC 接收窗口策略，macOS 扩展保留桌面策略。[接收预算与平台边界](KNOWLEDGE/modules/receive-budget-and-memory-gate.md)
- **Android 压力通知。** 收到 `RUNNING_CRITICAL` 时默认渐进回收，未获断连授权时保留现有连接。配置 `oom-killer` 前请确认客户端是否已自动注入该服务。[平台压力反馈](KNOWLEDGE/releases/v0.1.60.md) · [内存管理配置](docs/FORK-CONFIGURATION.md#内存管理服务)

### iOS 隧道扩展如何分级回收

以下为当前已绑定内存熔断 reporter 的 iOS Network Extension 策略，按进程实际物理内存判断。Go 运行时软限制仍为 40 MiB，旧嵌入方沿用原策略。达到回收水位后，还要检查实际可释放对象和执行权限。

| 进程占用与状态 | 内核如何处理 |
| --- | --- |
| 33 MiB 起，持续空载 30 秒 | 执行一次空载整理。短连接重新计时。 |
| 38 MiB 起，普通回收与预警 | 按实际释放机会评估普通分层回收，并对具备许可的 DNS 缓存、TUN 闲置读池定向治理。普通回收最小间隔 10 秒、低收益冷却 60 秒。 |
| 实测达到 42 MiB，危急 | 进入统一压力回收，按回收结果逐步加强，低于 38 MiB 后解除危急状态。 |
| 实测达到 47 MiB，硬熔断 | 从当前会话取得不可逆终态，立即撤销后续回收和诊断权限，并请求系统主动断开该 VPN 隧道。 |

**实时限额与独立硬熔断。** 100ms 轻量检查仅取进程占用并判断是否达到硬水位；原有 2/4/8 秒普通检查与紧急复测仍独立调度。普通回收以真实收益和权限为基础。硬熔断优先终止当前会话，正常重连由新会话自动接管保护，资源清理顺序与设备验证边界见[当前会话级熔断](KNOWLEDGE/modules/ios-memory-fuse-session-0174.md)。

**PacketFlow 回退路径**单独管理发往内核的队列。预警时的上限为 1,024 包、4 MiB，危急时收紧至 64 包、256 KiB。积压时暂缓读取，队列回落后继续收包，让已有连接的上行和确认包仍能通过。

[当前水位与熔断权限](KNOWLEDGE/modules/ios-memory-fuse-0173.md) · [回收闭环](KNOWLEDGE/modules/memory-reclaim-closed-loop-0169.md) · [快速反弹与 PacketFlow](KNOWLEDGE/modules/chain-and-memory-0168.md)

### 内存紧张时哪些工作可以等待

危急期间，内核可以推迟订阅和规则集更新，保留当前可用版本。压力解除后按短间隔重试，无需等到下一个定时更新周期。URLTest 启动后的首轮自动测速也会避开危急时段，手动测速仍可使用。

DNS 查询仍使用已有的并发限制。规则解析、嗅探、订阅和双栈探测可以继续使用这条路径，帮助连接恢复。

[后台更新与测速](KNOWLEDGE/modules/memory-reclaim-closed-loop-0169.md#3-dns-量子与延迟增长) · [DNS 查询预算](KNOWLEDGE/releases/v0.1.48.md)

## 平台集成与后台服务

| 平台 | 客户端与内核如何协作 |
| --- | --- |
| Windows | `jiejiebox-daemon` 在服务进程内托管内核，按用户会话管理工作进程。命名管道区分调用者，结合 Authenticode 校验程序身份。退出超时或异常终止时保留版本和运行栈等诊断线索 |
| iOS / iPadOS | 隧道扩展在可直接使用 utun 时走文件描述符路径，否则通过 PacketFlow 收发。自签时根据实际授权发现共享应用组，命令通道还要适配 Unix 套接字路径长度限制 |
| Android | 客户端把前后台、屏幕状态与系统内存压力分别传给内核。新安装的默认内存限制和升级时保留用户原有选择分开处理 |
| 跨端接口 | `sing-ffi` 将当前状态读取、按需查询和持续事件订阅分开。平台本地 DNS 通过异步回调返回，客户端无需为等待一次系统解析阻塞整个控制通道 |

[Windows 后台服务](KNOWLEDGE/modules/windows-daemon-security.md) · [Apple 签名与命令通道](KNOWLEDGE/modules/apple-selfsign-loopback.md) · [跨端接口约定](KNOWLEDGE/modules/libbox-platform-contract.md) · [客户端迁移](KNOWLEDGE/releases/v0.1.63.md)

## 配置恢复与连接诊断

配套客户端可以通过 libbox 分析配置、预览规则和查询运行状态。配置更新时，内核先保存提交记录，再原子替换正在使用的文档。遇到进程退出或断电时，恢复功能可以据此区分已生效配置和未完成的候选版本。具体入口取决于客户端版本。

| 遇到的问题 | 可以检查什么 |
| --- | --- |
| 更新配置后无法启动 | 应用前检查节点引用、编译能力和需要重启的配置项。启用配置恢复后可回到最近一次成功应用的版本。 |
| IPv6 能解析，网页却迟迟打不开 | 先看 AAAA 返回时间，再看拨号与协议握手。检查是否配置了仅限 IPv6，以及换网后是否仍在使用原来的 DNS 服务器。 |
| 订阅首次启动时没有节点 | 查看等待中的 Provider 名称，检查订阅下载和域名解析是否都依赖尚未填充的策略组。 |
| 同一域名在两张网络上走了不同出口 | 先用只读预览查看 DNS 和路由命中规则，再查实际应答端点、缓存是否命中、缓存年龄和 TTL。 |
| 规则命中了预期节点，连接仍然失败 | 主动诊断会沿真实路由发起连接，分别展示解析、拨号和协议握手进度，帮助定位失败阶段。 |
| 切换节点后界面状态没有跟上 | 切组、应用和重载都有对应的请求标识。客户端可以核对操作回执，断线后重新获取连接快照，再接收批量事件。 |
| VPN 显示已连接但没有流量 | 配套 Apple 客户端可报告隧道尚未接管流量的状态。libbox 按隧道代次接收失败报告，避免把旧隧道错误显示为本次启动失败。 |

DNS 历史记录同时限制保留条数、估算字节数和存活时间。客户端可以分页读取，每次返回也有大小限制。排查旧查询时，历史记录可能已过期或被淘汰，当前页面没有记录不能证明请求从未发生。

[配置事务与隧道上报](KNOWLEDGE/releases/v0.1.60.md) · [客户端接口与诊断](KNOWLEDGE/modules/libbox-platform-contract.md) · [配置生命周期](KNOWLEDGE/modules/core-lifecycle-runtime.md) · [DNS 查询历史](KNOWLEDGE/modules/dns-demand.md)

## iOS 本地回环

**让需要本机连接的工具和日常代理共用一条 VPN 隧道。** 如果一个工具需要借助 LocalDevVPN 或 StosVPN 把发往 `10.7.0.1` 的流量送回本机，JiejieBox 可以承担这部分工作。其他目的地址继续按原有规则分流，使用工具时可以保持代理在线。**无需往配置文件或订阅里写任何内容。**

### 开启一次，随隧道生效

在 iPhone 或 iPad 上进入 **更多 → 连接行为 → 配置覆盖**，打开 **本地签名回环**（默认关闭）。已连接时等隧道重载，未连接时在下次启动生效。此后每次启动或重载都会自动应用，换订阅也不用逐份修改。关闭并重载后，手动设置的回环地址仍然保留。

### 哪些工具可以用

| 场景 | 回环在其中做什么 | 还需要什么 |
| --- | --- | --- |
| WLOC 开发者模式虚拟定位 | 让 WLOC 通过本地隧道与设备通信，已有真机成功反馈 | 开发者模式和定位操作由系统与 WLOC 负责 |
| SideStore 安装后的应用刷新 | 续签期间保持设备本地连接，已有真机成功反馈 | 配对、签名和刷新由 SideStore 完成 |
| 其他开发、调试工具或自建服务 | 如果工具通过同一虚拟地址访问设备上的服务，可以用这条路径测试连通性 | 设备上要有对应的服务或协议处理程序，工具所需的配对和授权仍需完成，兼容性需逐项验证 |

### 一个包如何回到设备

假设本机工具连接 `10.7.0.1:端口`。iOS 根据 `10.7.0.1/32` 主机路由把包交给 TUN。默认 Go 栈匹配回环地址后，交换源、目的 IP，保留端口，再把包交回系统。这样，原先指向虚拟地址的连接就能到达原发送设备的相应端口。这个过程不经过远端代理，也不会自动创建监听服务或开放局域网端口。

- **按地址匹配。** 自动开关只加入这一个 IPv4 地址。发往 `10.7.0.2` 的包不会因为打开开关而回环。显式设置的其他回环地址仍独立匹配。
- **按协议处理。** 默认 Go 栈支持 TCP、UDP、ICMPv4 和 ICMPv6 回环。IPv6 回环需要匹配的 IPv6 地址。双栈隧道中的普通 IPv6 流量照常分流。其他栈的覆盖范围见[协议栈限制](docs/IOS-SELFSIGN-AND-LOOPBACK.md#当前兼容性与续签方式)。
- **区分客户端和网关。** iOS 开关只影响本机。另一个用法是在支持自动重定向的网关上为局域网设备提供回环，让匹配流量返回各自的来源设备，详见 [TUN 回环地址](docs/configuration/inbound/tun.zh.md#loopback_address)。

<details>
<summary>SideStore 续签示例与双栈排障</summary>

1. 确认 JiejieBox 已连接且回环开关生效。
2. 纯 IPv4 的 TUN 可直接进行下一步。使用 IPv4/IPv6 双栈时，在 SideStore 的 **Developer Options → Connection Config** 中启用 **Accept IPv6 Config**，可以保留 JiejieBox 的 IPv6。
3. 打开 SideStore 的 **My Apps**，点击应用右侧的剩余天数。刷新后检查有效期是否已经更新。

如果 SideStore 提示 `DeviceEndpointNotInitialized`，先确认隧道已完成重载，再检查双栈设置。已有真机反馈在开启 **Accept IPv6 Config** 后解决了这个问题。若当前 SideStore 版本没有该选项，或仍然无法刷新，可临时切换到 LocalDevVPN 完成续签。

</details>

[本机连接与工具兼容性](docs/IOS-SELFSIGN-AND-LOOPBACK.md) · [回环实现说明](docs/LOCAL_SIGNING_LOOPBACK_IMPLEMENTATION_REPORT.md) · [地址与路由审计](docs/LOCAL_SIGNING_LOOPBACK_DEBUG_REPORT.md)

## 开发与维护

本分支由 [Piggy-Cat-bit-shadow](https://github.com/Piggy-Cat-bit-shadow) 维护。感谢[项目贡献者](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/graphs/contributors)及各客户端、依赖库的维护者。提交问题时请附平台、内核版本、构建档位、脱敏配置和复现步骤。

AI 与维护者请先读 [AGENTS.md](AGENTS.md) 和[知识库入口](KNOWLEDGE/README.md)，再按[索引](KNOWLEDGE/INDEX.md)定位模块。

自行构建时先核对[平台构建档位](docs/BUILD-PROFILES.md)与[源码锁](release/source-lock.json)。集成 Android 或 Apple 客户端时，libbox 和调用端需使用配套的 sing-ffi 绑定。旧版 gomobile 绑定迁移见[接口变更说明](KNOWLEDGE/releases/v0.1.63.md)。

[主仓与依赖的上游对照](FORK_REPOSITORIES.md) · [架构与网络路径](docs/ARCHITECTURE-AND-NETWORK-PATH.md) · [版本知识页](KNOWLEDGE/releases/README.md) · [发布指引](docs/RELEASE-WINDOWS.md) · [问题反馈](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/issues)

[Android](https://github.com/Piggy-Cat-bit-shadow/sing-box-for-android) · [Apple](https://github.com/Piggy-Cat-bit-shadow/sing-box-for-apple) · [桌面端](https://github.com/Piggy-Cat-bit-shadow/sing-box-for-desktop) · [Dashboard](https://github.com/Piggy-Cat-bit-shadow/sing-box-dashboard) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one) · [TestFlight 构建](docs/TESTFLIGHT-MAC.md)

## 致谢

### 直接上游与基础库

感谢 [nekohasekai](https://github.com/nekohasekai)、[SagerNet](https://github.com/SagerNet) 和 [sing-box](https://github.com/SagerNet/sing-box) 的贡献者。JiejieBox 延续了上游的配置、路由、协议与平台接口。下表列出主要项目的来源，实际使用的分支与版本见 [Go 模块替换](go.mod)、[源码锁](release/source-lock.json)及[分支对照](FORK_REPOSITORIES.md)。

| 项目 | 关联部分 |
| --- | --- |
| [SagerNet/sing](https://github.com/SagerNet/sing)、[SagerNet/sing-tun](https://github.com/SagerNet/sing-tun)、[SagerNet/sing-ffi](https://github.com/SagerNet/sing-ffi) | 网络与缓冲抽象、虚拟网卡及跨语言绑定 |
| [SagerNet/sing-quic](https://github.com/SagerNet/sing-quic)、[SagerNet/quic-go](https://github.com/SagerNet/quic-go)、[quic-go/quic-go](https://github.com/quic-go/quic-go) | QUIC 协议接入、传输及 HTTP/3 实现的上游链路 |
| [MetaCubeX/utls](https://github.com/MetaCubeX/utls)、[refraction-networking/utls](https://github.com/refraction-networking/utls)、[SagerNet/sing-vmess](https://github.com/SagerNet/sing-vmess) | TLS 指纹与握手实现来源，以及 VMess、VLESS 和 Vision 支持 |
| [SagerNet/cronet-go](https://github.com/SagerNet/cronet-go)、[chromium/chromium](https://github.com/chromium/chromium) | Cronet 绑定与原生浏览器网络栈 |

### 实现与机制参考

以下研究分别用于比较行为、审查边界或设计接口。可从[研究来源档案](KNOWLEDGE/reports/other-project-learning-and-integration/SOURCES.md)和[专题索引](KNOWLEDGE/reports/other-project-learning-and-integration/MASTER_PLAN.md)追溯各项工作。

- [NodePassProject/Anywhere](https://github.com/NodePassProject/Anywhere) 的 Swift 数据路径为移动端资源与生命周期研究提供了对照。[ghostlane-project/ghostlane](https://github.com/ghostlane-project/ghostlane) 提供单 Go 运行时的设计案例。
- [reF1nd/sing-box](https://github.com/reF1nd/sing-box) 及其 [sing](https://github.com/reF1nd/sing)、[sing-tun](https://github.com/reF1nd/sing-tun) 分支，以及 [Leadaxe/sing-box-lx](https://github.com/Leadaxe/sing-box-lx) 和其 WireGuard/AWG、sing-tun、gVisor、uTLS 分支，提供了分支扩展与依赖协同的比较样本。
- 感谢 [MetaCubeX/Mihomo](https://github.com/MetaCubeX/mihomo) 及其贡献者。JiejieBox 的[统一延迟测速](common/urltest/measure.go)参考了 Mihomo 的预热、二次请求计时和复用失败回退机制。[负载均衡策略](protocol/group/loadbalance_strategy.go)与测速状态码表达式也参考了 Mihomo 的行为，项目默认采用轮询分配新连接。
- [XTLS/Xray-core](https://github.com/XTLS/Xray-core) 用于对照代理协议行为与传输兼容性。[pickrui/oixCloud-docs](https://github.com/pickrui/oixCloud-docs) 提供外部代理产品的公开说明。
- [caddyserver/caddy](https://github.com/caddyserver/caddy)、[klzgrad/forwardproxy](https://github.com/klzgrad/forwardproxy) 与 [klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy) 为 Native Naive 的 HTTP 服务端、认证、站点回退和客户端行为提供[对照依据](KNOWLEDGE/reports/core/NAIVEPROXY_DEEP_AUDIT_2026-10-20.md)。

### 协议参考实现

- VLESS Encryption 客户端经 [Leadaxe/sing-box-lx](https://github.com/Leadaxe/sing-box-lx) 从 [starifly/sing-box](https://github.com/starifly/sing-box) 适配而来，详见[实现署名](protocol/vless/encryption/client.go)。XHTTP 的模式选择与 XMUX 默认值参考 [Xray-core](https://github.com/XTLS/Xray-core)。
- [anytls/anytls-go](https://github.com/anytls/anytls-go)、[SagerNet/sing-anytls](https://github.com/SagerNet/sing-anytls) 与 [enfein/mieru](https://github.com/enfein/mieru) 提供协议实现和会话管理基础。[TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel)、[HyNetworks/hysteria](https://github.com/HyNetworks/hysteria) 与 [tuic-protocol/tuic](https://github.com/tuic-protocol/tuic) 提供隧道协议和互通参考。
- [WireGuard/wireguard-go](https://github.com/WireGuard/wireguard-go)、[amnezia-vpn/amneziawg-go](https://github.com/amnezia-vpn/amneziawg-go) 和 [tailscale/tailscale](https://github.com/tailscale/tailscale) 分别提供用户态隧道、扩展握手与组网实现参考。

### 客户端与界面

- 感谢 SagerNet 的 [SagerNet/sing-box-for-android](https://github.com/SagerNet/sing-box-for-android)、[SagerNet/sing-box-for-apple](https://github.com/SagerNet/sing-box-for-apple)、[SagerNet/sing-box-for-desktop](https://github.com/SagerNet/sing-box-for-desktop) 与 [SagerNet/sing-box-dashboard](https://github.com/SagerNet/sing-box-dashboard)。对应客户端及内嵌面板的分支关系见[仓库对照](FORK_REPOSITORIES.md)。
- [ProjectClash/Clash](https://github.com/ProjectClash/Clash) 与 Hako 历史线 [Clash-Legacy](https://github.com/ProjectClash/Clash-Legacy) 提供内核演进对照。[ProjectClash/Clash-Client](https://github.com/ProjectClash/Clash-Client)、[ProjectClash/Clash-Adapter](https://github.com/ProjectClash/Clash-Adapter) 用于研究客户端、适配层与内核的分工。
- 感谢 [huami1314](https://github.com/huami1314) 的 [FileImportFix](https://github.com/huami1314/FileImportFix)。JiejieBox 在修复 iOS 自签版配置文件导入问题时参考了该项目的思路，改用系统文件选择器将文件副本导入应用沙盒后读取。
- [Hako iOS 界面研究](docs/fork/HAKO-UI-PHASE2-REPORT.md)记录了页面导航和深层链接行为。其中涉及 [FlClash](https://github.com/concord-net/FlClash) 的 `flclash` 链接兼容性，现有记录不足以认定其为界面代码来源。

一路走来，许多项目和开发者都给过 JiejieBox 启发与帮助。若有项目或贡献者未能在此列出，我们深感抱歉，也欢迎通过 [Issues](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/issues) 提醒我们补上这份感谢。

## 许可证

Copyright (C) 2022 by nekohasekai <contact-sagernet@sekai.icu>

本项目采用 [GNU GPL v3.0 或更新版本](LICENSE)（`GPL-3.0-or-later`），不提供任何担保。未经事先同意，衍生作品不得使用原应用名称或暗示与其有关联。修改和再分发时请保留原作者版权声明，并遵守各第三方组件的许可及署名要求。
