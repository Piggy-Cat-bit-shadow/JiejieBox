# JiejieBox

JiejieBox 是基于 [sing-box](https://github.com/SagerNet/sing-box) 开发的跨平台代理内核，扩展了代理传输、订阅分组、DNS 分流和设备隧道。各协议共用解析、双栈拨号和路径判断，运行时统一协调建连、换网、休眠与回收。开发重点是复用已有连接和缓冲区，减少重复查询与内存拷贝，并分别控制并发峰值和移动端空闲时的常驻内存。

[下载](#客户端与命令行内核) · [配置](#使用与配置) · [订阅与测速](#订阅与测速) · [iOS 本地回环](#ios-本地回环) · [更新日志](CHANGELOG.md) · [上游对照](FORK_REPOSITORIES.md)

AI 与维护者请先读 [AGENTS.md](AGENTS.md) 和[知识库入口](KNOWLEDGE/README.md)，再按[索引](KNOWLEDGE/INDEX.md)定位模块。

## 支持的协议与传输

桌面和移动端可以通过 TUN 接管流量，也可以用 Mixed 端口为指定应用提供系统代理。在 Linux 上部署入站服务时，先按[服务端指南](docs/JIEJIE-SERVER.md)核对监听、证书和构建选项。

| 协议 | 角色与适用场景 |
| --- | --- |
| VLESS、VMess、Trojan、Shadowsocks | 支持入站和出站。VLESS 可配 REALITY、Vision 和应用层加密。[XHTTP](KNOWLEDGE/modules/xhttp-client-transport.md) 是客户端传输，支持 HTTP/1.1、H2、H3。 |
| [Mieru](KNOWLEDGE/modules/mieru.md) | 入站和出站支持 TCP、UDP。出站可为新会话启用 TCP → UDP 回退，服务端需开放对应端口。 |
| [Native Naive](KNOWLEDGE/modules/naive-http-transport.md) | Linux 服务端可用 TCP 提供 H2、UDP 提供 H3，未通过认证的请求可交给伪装站点。Cronet 出站可选 H3 建连失败后回退 H2，Linux 服务端档和 Android legacy 档不含该出站。 |
| [TrustTunnel](KNOWLEDGE/modules/trusttunnel-transport.md) | H2/H3 双向角色，隧道内承载 TCP、UDP。同一节点有两种入口时，出站可为新会话开启 H3 → H2 回退，已建立的流不会重放。 |
| [AnyTLS](docs/configuration/inbound/anytls.md)、Hysteria2、TUIC | 均支持入站和出站。AnyTLS 入站可把未通过认证的流量交给指定后端。后两者使用 QUIC。 |
| [WireGuard、AmneziaWG](KNOWLEDGE/modules/protocols-0145.md)、[MASQUE](KNOWLEDGE/modules/masque-connectip.md)、IKEv2 | 按 endpoint 配置。AmneziaWG 复用 WireGuard 设备和路由，MASQUE 支持 CONNECT-IP，IKEv2 可配套使用隧道 DNS。 |

## 协议如何共用一条网络路径

以手机上的链式代理为例，节点地址可能需要在本地解析，目标域名则要交给下一跳。JiejieBox 沿代理链找到真正建立连接的出口，在那里选择地址族、绑定接口并计算封装后可用的包长。协议负责自己的握手和会话，内核负责协调实际拨号、连接复用与换网后的清理。[路径选择与校验](KNOWLEDGE/modules/path-selection-validation.md) · [嵌套 MTU](KNOWLEDGE/modules/mtu-and-geometry.md)

### XHTTP、REALITY 与 VLESS

XHTTP 客户端支持 `auto`、`packet-up`、`stream-up` 和 `stream-one`。在 `packet-up` 下，连续的小块写入可以合并成一次 POST。高延迟链路上，可将 `sc_max_inflight_posts` 从默认的 1 调高到 2–8，让 H2/H3 在等待上一批响应时发送下一批。HTTP/1.1 始终串行。

XMUX 可分别限制连接数、每条连接的请求次数和复用时长。多个上传流共用字节预算，换网时由内核协调旧连接退出。REALITY 的 `key_share` 可选择传统或混合密钥份额，VLESS 的 `encryption` 则控制应用层加密，两项都需要与服务端配置匹配。

[XHTTP 与 XMUX 示例](docs/FORK-CONFIGURATION.md#xhttp-与-xmux) · [会话布局与填充](docs/FORK-CONFIGURATION.md#xhttp-会话布局与-padding) · [REALITY](docs/FORK-CONFIGURATION.md#reality-混合密钥份额) · [VLESS 加密](docs/FORK-CONFIGURATION.md#vless-加密) · [上传调度实现](KNOWLEDGE/modules/xhttp-client-transport.md)

### Mieru 与双栈拨号

Mieru SDK 管理协议和会话，底层 TCP、UDP 套接字接入内核的 DNS、双栈拨号与路由。比如节点同时提供两种传输时，出站可配置 TCP 为主、UDP 为备用。符合回退条件的故障会改变新会话的选择，冷却后由实际请求试探恢复。切换 Wi-Fi 后，上一张网络上的失败记录不会继续决定新连接的传输。

[Mieru 回退配置](docs/FORK-CONFIGURATION.md#mieru-tcp--udp-回退) · [会话与底层连接](KNOWLEDGE/modules/mieru.md)

### Naive、TrustTunnel 与 HTTP 回退

- **Native Naive** 的 Cronet 出站把服务器解析和拨号交给内核。开启 H3 回退后，符合条件的建连故障可由独立的 H2 引擎承接。Linux 入站可分别限制认证前资源和并发连接。[出站设置](docs/FORK-CONFIGURATION.md#naive-h3-回退与单引擎并发) · [服务端限制](docs/FORK-CONFIGURATION.md#naive-服务端资源限制) · [实现](KNOWLEDGE/modules/naive-http-transport.md)
- **TrustTunnel** 将外层传输和隧道内业务分开。例如外层用 H2，隧道里仍可传 UDP。出站同时开启 `quic` 和 `quic_fallback_to_h2` 时，H3 建连失败或超过预算可改走 H2。应用结束发送后仍可继续接收响应。[入站和出站示例](docs/FORK-CONFIGURATION.md#trusttunnel-入站与出站) · [会话管理](KNOWLEDGE/modules/trusttunnel-transport.md)
- **共享 HTTP 客户端**可用于订阅与规则集下载。收到 GOAWAY 后，旧连接停止接收新请求，已接受的流继续完成。只有满足重试条件的请求才会重新选择连接。本地排队超时和证书验证失败也不会被简单归为 H3 路径故障。[HTTP 客户端配置](docs/FORK-CONFIGURATION.md#共享-http-client-与规则集下载) · [回退条件](KNOWLEDGE/modules/http-client-fallback.md)

### MASQUE、WireGuard 与 AmneziaWG

**MASQUE** 支持 CONNECT-IP 和 CONNECT-UDP。`masque-client` 可用 `domain_resolver` 解析隧道服务器，再用 `inner_domain_resolver` 解析目标域名。这样即使隧道尚未建立，也能先找到服务器。内层 DNS 查询是否经过隧道仍取决于 DNS 路由。多个会话发送数据报时共享上传预算。[双 DNS 示例](docs/FORK-CONFIGURATION.md#masque-内外两套-dns) · [数据报与端点](KNOWLEDGE/modules/masque-connectip.md)

**AmneziaWG** 在 WireGuard endpoint 上扩展握手、填充和保活参数，复用已有设备、对端和路由。换网后重新绑定接口，用户态设备在空闲和内存紧张时可释放占用较大的组件，出现新流量再恢复。[AWG 字段表](docs/configuration/endpoint/wireguard.zh.md#amneziawg-扩展) · [协议实现](KNOWLEDGE/modules/protocols-0145.md)

## 内核如何演进

**0.1–0.1.6 · 从协议到实际出口。** [首版](KNOWLEDGE/releases/v0.1.md)交付 Native Naive、MASQUE 和 Go TUN。上传调度、逐流负载均衡、DNS 与双栈随后开始共享网络状态，切网和低功耗决定何时复用连接。[0.1.6](KNOWLEDGE/releases/v0.1.6.md) 加入 XHTTP 和 REALITY 混合密钥支持。为判断握手最终从哪里发出、嵌套隧道能装下多大的包，内核开始沿代理链追踪实际拨号点，形成后续路径校验和 MTU 计算的基础。

**0.1.8–0.1.42 · 把路径判断用到设备上。** 直连快路由组授权，候选按流筛选。[Mieru 与双栈探测](KNOWLEDGE/releases/v0.1.21.md)让传输回退和地址选择考虑本机网络。首版默认已有 Go 路径，[0.1.3](KNOWLEDGE/releases/v0.1.3.md) 的默认构建已去掉 `with_gvisor`。[0.1.25](KNOWLEDGE/releases/v0.1.25.md) 统一使用 sing-tun 自研 TCP/IP 栈并弃用 `stack`，模块图仍保留 gVisor 间接依赖。随后修复[换网](KNOWLEDGE/releases/v0.1.28.md)、唤醒和[接口复位](KNOWLEDGE/releases/v0.1.31.md)，引入[高成本建连准入](KNOWLEDGE/releases/v0.1.39.md)，用[源码锁](KNOWLEDGE/releases/v0.1.34.md)固定跨端依赖。

**0.1.43–0.1.58 · 让配置和连接同步更新。** [Provider](KNOWLEDGE/releases/v0.1.43.md) 把订阅节点带进策略组，[拨号租约](KNOWLEDGE/releases/v0.1.44.md)让节点替换时正在建立的连接仍能使用旧节点。[0.1.45](KNOWLEDGE/releases/v0.1.45.md) 将 TrustTunnel 和 AmneziaWG 接入共享路径，DNS、双栈候选、规则、测速与诊断能解释同一次选择，客户端按请求接收配置更新结果。后续补上 [H3 回退](KNOWLEDGE/releases/v0.1.46.md)、连接代次和[内存预算](KNOWLEDGE/releases/v0.1.56.md)，限制同时创建的会话数，旧资源排空后再回收。

**0.1.59–0.1.60 · 跨仓调整数据路径。** [0.1.59](KNOWLEDGE/releases/v0.1.59.md) 补齐上游历史并兼容时长配置。[0.1.60](KNOWLEDGE/releases/v0.1.60.md) 在已有 XHTTP 共享预算上开放 H2/H3 可选并发上传，为 MASQUE 数据报新增共享预算。HTTP 收到 GOAWAY 后退役旧连接并按条件重选，嵌套 QUIC 限制包长，TUN 减少空闲缓冲，FakeIP 池耗尽默认返回失败。SFA 同期进入正式分发。

**0.1.61–0.1.63 · 上游能力与客户端接口。** [0.1.61](KNOWLEDGE/releases/v0.1.61.md) 修正 H2 重选、UoT 写入和 FakeIP 持久化。[0.1.62](KNOWLEDGE/releases/v0.1.62.md) 让 IKEv2、按认证用户分配 VPN 地址和 MASQUE 静态地址等能力实际可用。[0.1.63](KNOWLEDGE/releases/v0.1.63.md) 将 libbox、Android、Apple 和 Satelite 迁到 sing-ffi，统一连接查询、批量事件与异步本地 DNS。

## 使用与配置

[配置参考](docs/configuration)覆盖 sing-box 1.15.0 的相关字段与迁移说明。旧配置请核对[迁移指南](docs/migration.md)，本项目增加的选项见[扩展配置与示例](docs/FORK-CONFIGURATION.md)。可用字段还取决于平台与编译标签。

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

## DNS 与 FakeIP

- **多上游与双栈。** DNS 分组可以优先沿用稳定成员、选择响应最快的成员或并行查询。相同查询可共享结果，较快返回的地址族先参与拨号，另一族随后加入。Tailscale 等端点也能回收私有解析器的空闲连接。[DNS 分组](docs/FORK-CONFIGURATION.md#dns-分组) · [请求共享](KNOWLEDGE/modules/dns-demand.md) · [端点回收](protocol/tailscale/dns_transport.go)
- **本地广告拦截。** `dns.rules` 的 `adblock` 动作可以匹配域名或本地规则集，命中后直接返回带 SOA 的 NXDOMAIN，不向上游查询。对于上游确认不存在的域名，负缓存还可减少 A、AAAA 之间的重复查询。[本地规则集](docs/FORK-CONFIGURATION.md#使用本地广告规则集) · [拦截实现](KNOWLEDGE/modules/dns-adblock-action.md) · [负缓存条件](docs/DNS-NXDOMAIN.md)
- **FakeIP 地址保护。** 应用可能在服务重启或地址池变更后继续使用旧地址。内核保留退役地址记录，避免把旧地址当普通 IP 直连。地址池耗尽时默认拒绝新分配，显式选择 `wrap` 才会循环复用，此时仍持有旧地址的应用可能连到其他域名。[地址池与耗尽策略](docs/configuration/dns/server/fakeip.zh.md#exhaustion) · [映射与持久化](KNOWLEDGE/releases/v0.1.61.md)

## 订阅与测速

### 订阅更新时保留可用节点

出站 Provider 支持远程订阅、本地文件和内联节点。比如从两份订阅里筛出香港节点，交给同一个自动选择组，再用 `hidden` 在支持的客户端里隐藏辅助组。隐藏后仍能被路由和其他策略组引用。

刷新时只替换发生变化的节点。订阅仅调整排序或格式时，已有连接继续使用原对象。如果酒店 Wi-Fi 把订阅下载重定向到登录页，解析失败后仍保留上一次有效节点。首次加载前可用静态节点兜底。

[Provider 配置](docs/configuration/provider/index.zh.md) · [远程订阅与链式代理](docs/FORK-CONFIGURATION.md#远程订阅与链式代理) · [节点替换与拨号租约](KNOWLEDGE/modules/outbound-provider.md)

### 测速与负载均衡怎么选

| 使用场景 | 设置与效果 |
| --- | --- |
| 节点很多，希望减少后台探测 | URLTest 默认测全组。启用 `failover` 后平时探测稳定成员，连续失败再扩大范围。相同的测量任务可共享结果。 |
| 测速网址应该返回 204，却经常被跳转到登录页 | 给 URLTest 或 loadbalance 设置 `"expected_status": "204"`，避免把 200 登录页当成测速成功。省略时不限制响应码。 |
| 多个节点共同承担连接 | `loadbalance` 按流选择成员，支持轮询、一致性哈希和粘性会话。可选的故障重试默认关闭，开启后每条流最多尝试一次备用节点。 |

[URLTest 探测策略](docs/configuration/outbound/urltest.zh.md#failover) · [状态码示例](docs/FORK-CONFIGURATION.md#urltest-状态码限制) · [负载均衡](docs/FORK-CONFIGURATION.md#负载均衡与故障重试) · [策略组实现](KNOWLEDGE/modules/rules-and-groups-0145.md)

### 上传限速与流量分类

云盘备份和网页请求共用一条上行链路时，可用 `route.traffic_scheduler.upload_rate` 设置总上传速率，再给不同出站设置 `traffic_class`。例如把总速率设为 `8 MiB/s`，把备份标为 `bulk`，网页请求标为 `interactive`，让调度器区分批量传输和交互流量。限速只覆盖受管理的用户态上传，下载流量不受影响。[完整示例](docs/FORK-CONFIGURATION.md#上传限速与流量分类) · [调度与转发](KNOWLEDGE/modules/data-path-optimization.md)

## 转发与内存

**转发零拷贝。** Mixed 入口把握手时已读的首包交给后续转发。符合条件的 Linux TCP 路径可以使用 splice，支持缓冲区移交的数据报路径直接转交已有载荷。其他路径保留常规复制。[转发路径](KNOWLEDGE/modules/data-path-optimization.md) · [缓冲区所有权](KNOWLEDGE/modules/buffer-ownership.md)

**并发峰值。** 优先复用连接，只有实际新建昂贵会话时才申请额度。双向转发缓冲按预算增长，TUN、NAT 和协议队列按字节限制积压，避免少量大包占满内存。[创建准入](KNOWLEDGE/modules/resource-admission.md) · [接收预算](KNOWLEDGE/modules/receive-budget-and-memory-gate.md)

**大规则集更新。** 无本地缓存时，二进制规则集可边下载边读取，限制解压工作量并校验数据是否完整。新规则通过校验后才替换旧规则，避免一次中断的下载影响正在使用的分流策略。[规则集下载](docs/FORK-CONFIGURATION.md#共享-http-client-与规则集下载) · [规则更新](KNOWLEDGE/modules/rules-and-groups-0145.md) · [性能测量条件](docs/PERFORMANCE-COMPARISONS.md)

## 移动端内存与低功耗

**控制常驻内存。** 低内存档位收紧缓冲预算，TUN 读缓冲按需分配，DNS 缓存同时限制记录数和字节数。压力上升时先清理可再生缓存，再回收空闲连接和可重建的隧道组件。Apple Network Extension 使用平台预算，配置内存管理服务前应确认客户端是否已经注入该服务。[内存管理配置](docs/FORK-CONFIGURATION.md#内存管理服务) · [平台与内存压力](KNOWLEDGE/modules/power-mobile-lifecycle.md)

**从 Wi-Fi 切到蜂窝网络。** 默认接口变化后，旧接口上的 UDP 流会及时关闭，避免应用持续向失效路径重发。新请求重新判断双栈能力，旧网络迟到的解析或测速结果不能覆盖当前判断。仍能完成传输的连接按状态排空。[换网处理](KNOWLEDGE/releases/v0.1.28.md) · [连接生命周期](KNOWLEDGE/modules/core-lifecycle-runtime.md)

**熄屏与唤醒。** 熄屏时保留可复用的连接，进入休眠后推迟 DNS 后台刷新和仪表板下载。设备唤醒时分批恢复任务，减少多个协议同时重连带来的瞬时负载。[电源状态与任务调度](KNOWLEDGE/modules/power-mobile-lifecycle.md)

## 配置恢复与连接诊断

配套客户端可以通过 libbox 分析配置、预览规则和查询运行状态。具体入口取决于客户端版本。

| 遇到的问题 | 可以检查什么 |
| --- | --- |
| 更新配置后无法启动 | 应用前检查节点引用、编译能力和需要重启的配置项。启用配置恢复后可回到最近一次成功应用的版本。 |
| 同一域名在两张网络上走了不同出口 | 先用只读预览查看 DNS 和路由命中规则，再查 DNS 历史中的实际应答端点。 |
| 规则命中了预期节点，连接仍然失败 | 主动诊断会沿真实路由发起连接，分别展示解析、拨号和协议握手进度，帮助定位失败阶段。 |
| 切换节点后界面状态没有跟上 | 切组、应用和重载都有对应的请求标识。客户端可以核对操作回执，断线后重新获取连接快照，再接收批量事件。 |

[客户端接口与诊断](KNOWLEDGE/modules/libbox-platform-contract.md) · [配置生命周期](KNOWLEDGE/modules/core-lifecycle-runtime.md) · [DNS 查询历史](KNOWLEDGE/modules/dns-demand.md)

## iOS 本地回环

使用 SideStore 续签时，JiejieBox 的 TUN 可以把签名工具发往指定地址的请求送回本机。已有真机反馈通过这条路径完成了续签，无需临时切换到另一个本地 VPN。

1. 在 iPhone 或 iPad 上打开 JiejieBox，进入 **更多 → 连接行为 → 配置覆盖 → 本地签名回环**。
2. 打开默认关闭的开关，等待隧道重载。客户端会为 `10.7.0.1` 添加本地回环地址和主机路由。若服务尚未启动，设置会在下次启动时生效。
3. 使用双栈 TUN 时，可在 SideStore 的 **Developer Options → Connection Config** 中开启 **Accept IPv6 Config**，然后到 **My Apps** 刷新签名。

开关只修改运行时配置，订阅文件和原有 `loopback_address` 都会保留。自签仍需有效的签名和隧道权限。不同工具和系统版本的兼容性可能不同，遇到连接错误可按下方指南排查。

[自签、续签与排障](docs/IOS-SELFSIGN-AND-LOOPBACK.md#打开本地签名回环) · [TUN 回环字段](docs/configuration/inbound/tun.zh.md#loopback_address) · [Apple 客户端与隧道实现](KNOWLEDGE/modules/apple-selfsign-loopback.md)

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

## 开发与维护

自行构建时先核对[平台构建档位](docs/BUILD-PROFILES.md)与[源码锁](release/source-lock.json)。集成 Android 或 Apple 客户端时，libbox 和调用端需使用配套的 sing-ffi 绑定。旧版 gomobile 绑定迁移见[接口变更说明](KNOWLEDGE/releases/v0.1.63.md)。

[主仓与依赖的上游对照](FORK_REPOSITORIES.md) · [架构与网络路径](docs/ARCHITECTURE-AND-NETWORK-PATH.md) · [版本知识页](KNOWLEDGE/releases/README.md) · [发布指引](docs/RELEASE-WINDOWS.md) · [问题反馈](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/issues)
