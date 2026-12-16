# JiejieBox

JiejieBox 是基于 [sing-box](https://github.com/SagerNet/sing-box) 开发的跨平台代理内核，扩展了代理传输、订阅分组、DNS 分流和设备隧道。各协议共用解析、双栈拨号和路径判断，运行时统一协调建连、换网、休眠与回收。开发重点是复用已有连接和缓冲区，减少重复查询与内存拷贝，并分别控制并发峰值和移动端空闲时的常驻内存。

[下载](#客户端与命令行内核) · [配置](#使用与配置) · [更新日志](CHANGELOG.md) · [上游对照](FORK_REPOSITORIES.md)
AI 与维护者请先读 [AGENTS.md](AGENTS.md) 和[知识库入口](KNOWLEDGE/README.md)，再按[索引](KNOWLEDGE/INDEX.md)定位模块。

## 支持的协议与传输

| 协议 | 角色与适用场景 |
| --- | --- |
| VLESS、VMess、Trojan、Shadowsocks | 支持入站和出站。VLESS 可配 REALITY、Vision 和应用层加密。[XHTTP](KNOWLEDGE/modules/xhttp-client-transport.md) 是客户端传输，支持 HTTP/1.1、H2、H3。 |
| [Mieru](KNOWLEDGE/modules/mieru.md) | 入站和出站支持 TCP、UDP。出站可为新会话启用 TCP → UDP 回退，服务端需开放对应端口。 |
| [Native Naive](KNOWLEDGE/modules/naive-http-transport.md) | Linux 服务端可用 TCP 提供 H2、UDP 提供 H3，未通过认证的请求可交给伪装站点。Cronet 出站可选 H3 建连失败后回退 H2，Linux 服务端档和 Android legacy 档不含该出站。 |
| [TrustTunnel](KNOWLEDGE/modules/trusttunnel-transport.md) | H2/H3 双向角色，隧道内承载 TCP、UDP。同一节点有两种入口时，出站可为新会话开启 H3 → H2 回退，已建立的流不会重放。 |
| [AnyTLS](docs/configuration/inbound/anytls.md)、Hysteria2、TUIC | 均支持入站和出站。AnyTLS 入站可把未通过认证的流量交给指定后端。后两者使用 QUIC。 |
| [WireGuard、AmneziaWG](KNOWLEDGE/modules/protocols-0145.md)、[MASQUE](KNOWLEDGE/modules/masque-connectip.md)、IKEv2 | 按 endpoint 配置。AmneziaWG 复用 WireGuard 设备和路由，MASQUE 支持 CONNECT-IP，IKEv2 可配套使用隧道 DNS。 |

协议的深度融合体现在每次建连和切网上。Mieru SDK 管理协议与会话，内核沿路由找到实际出口，用共享 DNS 和双栈拨号建立底层 socket。XHTTP 自行安排上传批次和 XMUX 复用，连接池交给运行时协调。手机从 Wi-Fi 切到蜂窝网络时，新请求会重新判断可用路径，旧连接按状态排空或关闭。参见[路径模型](KNOWLEDGE/modules/path-selection-validation.md)和[运行时生命周期](KNOWLEDGE/modules/core-lifecycle-runtime.md)。

其他协议及平台限制见[协议矩阵](docs/SUPPORTED-PROTOCOLS.md)、[构建档位](docs/BUILD-PROFILES.md)和[协议配置](docs/configuration)。

## 内核如何演进

**0.1–0.1.6 · 从协议到实际出口。** [首版](KNOWLEDGE/releases/v0.1.md)交付 Native Naive、MASQUE 和 Go TUN。上传调度、逐流负载均衡、DNS 与双栈随后开始共享网络状态，切网和低功耗决定何时复用连接。[0.1.6](KNOWLEDGE/releases/v0.1.6.md) 加入 XHTTP 和 REALITY 混合密钥支持。为判断握手最终从哪里发出、嵌套隧道能装下多大的包，内核开始沿代理链追踪实际拨号点，形成后续路径校验和 MTU 计算的基础。

**0.1.8–0.1.42 · 把路径判断用到设备上。** 直连快路由组授权，候选按流筛选。[Mieru 与双栈探测](KNOWLEDGE/releases/v0.1.21.md)让传输回退和地址选择考虑本机网络。首版默认已有 Go 路径，[0.1.3](KNOWLEDGE/releases/v0.1.3.md) 的默认构建已去掉 `with_gvisor`。[0.1.25](KNOWLEDGE/releases/v0.1.25.md) 统一使用 sing-tun 自研 TCP/IP 栈并弃用 `stack`，模块图仍保留 gVisor 间接依赖。随后修复[换网](KNOWLEDGE/releases/v0.1.28.md)、唤醒和[接口复位](KNOWLEDGE/releases/v0.1.31.md)，引入[高成本建连准入](KNOWLEDGE/releases/v0.1.39.md)，用[源码锁](KNOWLEDGE/releases/v0.1.34.md)固定跨端依赖。

**0.1.43–0.1.58 · 让配置和连接同步更新。** [Provider](KNOWLEDGE/releases/v0.1.43.md) 把订阅节点带进策略组，[拨号租约](KNOWLEDGE/releases/v0.1.44.md)让节点替换时正在建立的连接仍能使用旧节点。[0.1.45](KNOWLEDGE/releases/v0.1.45.md) 将 TrustTunnel 和 AmneziaWG 接入共享路径，DNS、双栈候选、规则、测速与诊断能解释同一次选择，客户端按请求接收配置更新结果。后续补上 [H3 回退](KNOWLEDGE/releases/v0.1.46.md)、连接代次和[内存预算](KNOWLEDGE/releases/v0.1.56.md)，限制同时创建的会话数，旧资源排空后再回收。

**0.1.59–0.1.60 · 跨仓调整数据路径。** [0.1.59](KNOWLEDGE/releases/v0.1.59.md) 补齐上游历史并兼容时长配置。[0.1.60](KNOWLEDGE/releases/v0.1.60.md) 在已有 XHTTP 共享预算上开放 H2/H3 可选并发上传，为 MASQUE 数据报新增共享预算。HTTP 收到 GOAWAY 后退役旧连接并按条件重选，嵌套 QUIC 限制包长，TUN 减少空闲缓冲，FakeIP 池耗尽默认返回失败。SFA 同期进入正式分发。

**0.1.61–0.1.63 · 上游能力与客户端接口。** [0.1.61](KNOWLEDGE/releases/v0.1.61.md) 修正 H2 重选、UoT 写入和 FakeIP 持久化。[0.1.62](KNOWLEDGE/releases/v0.1.62.md) 让 IKEv2、按认证用户分配 VPN 地址和 MASQUE 静态地址等能力实际可用。[0.1.63](KNOWLEDGE/releases/v0.1.63.md) 将 libbox、Android、Apple 和 Satelite 迁到 sing-ffi，统一连接查询、批量事件与异步本地 DNS。

## 使用与配置

[配置参考](docs/configuration)覆盖 sing-box 1.15.0 的相关字段与迁移说明。旧配置请核对[迁移指南](docs/migration.md)，本项目增加的选项见[扩展配置与示例](docs/FORK-CONFIGURATION.md)。可用字段还取决于平台与编译标签。

- **路由与 DNS 规则**可用 `dns_server_address`、`dns_search_domain` 区分公司和家庭网络。`resolve.match_only` 允许按解析出的 IP 分流，代理仍能收到原域名。大组 `domain_keyword` 预先编译，减少逐项匹配。[路由规则](docs/configuration/route/rule.zh.md) · [DNS 规则](docs/configuration/dns/rule.zh.md) · [动作](docs/configuration/route/rule_action.zh.md#match_only) · [规则实现](KNOWLEDGE/modules/rules-and-groups-0145.md)
- **订阅与分组**可从远程、本地文件或内联 Provider 导入节点。例如只把订阅中的香港节点加入自动组，更新失败时保留可用成员。`hidden` 让支持该字段的客户端隐藏辅助组，链式代理仍可引用它。[Provider 配置](docs/configuration/provider/index.zh.md) · [动态更新](KNOWLEDGE/modules/outbound-provider.md)
- **测速与负载均衡**可在节点稳定时少测，连续失败再扩大探测范围。多个组测量相同目标时可共享结果。负载均衡按流分配连接，上传调度可限制总速率，直连快路按组授权。[URLTest](docs/configuration/outbound/urltest.zh.md#failover) · [负载均衡示例](docs/FORK-CONFIGURATION.md#负载均衡与故障重试) · [组策略](KNOWLEDGE/modules/fast-path-group-policy.md)
- **DNS 与双栈**支持稳定优先、最快响应或并行查询，相同请求可共享解析。支持广告拦截和 NXDOMAIN 负缓存。双栈拨号按本机能力筛选候选，Tailscale 等端点可回收私有 DNS 解析器的空闲连接。[DNS 配置](docs/FORK-CONFIGURATION.md#dns-分组) · [共享查询](KNOWLEDGE/modules/dns-demand.md) · [拦截规则](KNOWLEDGE/modules/dns-adblock-action.md) · [端点回收](protocol/tailscale/dns_transport.go)
- **配置与诊断**先分析更新范围，支持恢复最近成功的配置。规则预览解释匹配结果，主动诊断沿实际路径检查解析、拨号和握手。客户端可按请求核对回执，断线后重新查询连接快照。[客户端接口](KNOWLEDGE/modules/libbox-platform-contract.md) · [配置生命周期](KNOWLEDGE/modules/core-lifecycle-runtime.md)

## 转发与内存

**转发零拷贝。** Mixed 入口把握手时已读的首包交给后续转发。符合条件的 Linux TCP 路径可以使用 splice，支持缓冲区移交的数据报路径直接转交已有载荷。其他路径保留常规复制。[转发路径](KNOWLEDGE/modules/data-path-optimization.md) · [缓冲区所有权](KNOWLEDGE/modules/buffer-ownership.md)

**并发峰值。** 优先复用连接，只有实际新建昂贵会话时才申请额度。双向转发缓冲按预算增长，TUN、NAT 和协议队列按字节限制积压，避免少量大包占满内存。[创建准入](KNOWLEDGE/modules/resource-admission.md) · [接收预算](KNOWLEDGE/modules/receive-budget-and-memory-gate.md)

**移动端常驻内存。** 低内存档位收紧缓冲预算，TUN 读缓冲按需分配。熄屏时减少后台工作，压力升高时分层回收空闲连接与可重建的隧道组件，唤醒后按需恢复。[移动端生命周期](KNOWLEDGE/modules/power-mobile-lifecycle.md) · [测量条件](docs/PERFORMANCE-COMPARISONS.md)

## 客户端与命令行内核

| 平台 | 下载与选择 |
| --- | --- |
| Windows x64 | [安装器与 amd64 命令行包](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/latest) |
| Android | [SFA](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/latest) 与 [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/latest) 均提供 arm64-v8a、x86_64 APK。仅 SFA 提供 Root `auto_redirect` 开关。 |
| macOS 命令行 | [Apple 芯片 arm64](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/latest) |
| macOS 图形客户端 | 通过 [TestFlight](https://testflight.apple.com/) 受邀安装，可用性以测试组为准。 |
| iPhone / iPad | 受邀使用 TestFlight，或下载[未签名 IPA](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/latest)，参阅[自签、续签与本地回环](docs/IOS-SELFSIGN-AND-LOOPBACK.md)。 |
| Linux amd64 | [服务端命令行包](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/latest) · [部署指南](docs/JIEJIE-SERVER.md) |
| 开发集成 | [Android arm64 内核包与 Apple Libbox](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/latest) · [构建档位](docs/BUILD-PROFILES.md) |

[主仓与依赖的上游对照](FORK_REPOSITORIES.md) · [架构与网络路径](docs/ARCHITECTURE-AND-NETWORK-PATH.md) · [版本知识页](KNOWLEDGE/releases/README.md) · [发布指引](docs/RELEASE-WINDOWS.md) · [问题反馈](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/issues)
