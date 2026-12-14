# 协议与能力矩阵

本页是 README「支持的能力」的展开：一行一个协议或能力，写清入站、出站、传输边界与**构建开关**。
某个下载包包含什么，由它的构建档位决定（见 [构建档位](BUILD-PROFILES.md)），不要按本表推断。

| 协议 / 能力 | 入站 | 出站 | 传输与边界 | 构建开关 |
| --- | --- | --- | --- | --- |
| VLESS（含 REALITY、加密） | ✓ | ✓ | TCP / XHTTP / gRPC；REALITY 握手超时与 ClientHello 预设衔接 | 默认档 |
| VMess / Trojan / Shadowsocks | ✓ | ✓ | TCP / WS / HTTP2；shadowsocks 入站按自身监听上报 detour | 默认档 |
| Hysteria2 / TUIC | — | ✓ | QUIC；ACK-only pacing、空闲超时与 `quic.IdleTimeoutError` 判据 | `with_quic` |
| AnyTLS | ✓ | ✓ | TLS；会话创建与复用分开计费 | `with_utls` |
| Mieru | ✓ | ✓ | TCP / UDP；underlay 附着与关闭协调 | 默认档 |
| Native Naive | ✓ | ✓ | HTTP/2 / HTTP/3；Chromium 154.0.8037.49 + NaiveProxy patch5 | `with_naive_outbound`（Android legacy 档**不含**） |
| TrustTunnel | ✓ | ✓ | HTTP/2 隧道；并发需求下的预算归还与物理尝试计数 | `with_trusttunnel` |
| MASQUE / CONNECT-IP | — | ✓ | HTTP/3 datagram | `with_quic` |
| WireGuard / AmneziaWG | — | ✓（endpoint） | UDP；WG/AWG 并发唤醒与批量读写 | `with_wireguard` / `with_awg` |
| OpenVPN / OpenConnect | — | ✓ | TCP / UDP | `with_openvpn` / `with_openconnect` |
| Tailscale | — | ✓（endpoint） | `net/udprelay` 监听 socket hook | `with_tailscale` |
| SSH / HTTP / SOCKS / DNS | ✓ | ✓ | TCP / UDP | 默认档 |

## 客户端与服务端的代表实现

客户端侧以 Windows 安装器 + 桌面 GUI、JiejieBox SFA、satelite-one、Apple 原生 TUN 为代表；服务端侧以
[JIEJIE-SERVER](JIEJIE-SERVER.md) 的 Linux CLI 部署为代表，两者共用同一份配置解析、路由与出站实现。

## 档位与边界

- **协议矩阵随档位变化**：`release/DEFAULT_BUILD_TAGS*` 是各档的标签来源，Windows 档额外含 `with_purego`；
  `DEFAULT_BUILD_TAGS` 名为默认实为 Darwin 档，不是 Windows 配方。
- **平台限制**：Android Root `auto_redirect` 只在 SFA 派生的客户端可用，`satelite-one` 不提供该开关；
  macOS 交付是命令行内核 + TestFlight，GUI 不随 Release 分发。
- **H3/H2 选择与回退**走共享预算（`common/httpclient`），短预算下会更早接入真实 H2。

字段级用法见[配置文档](configuration)与[扩展配置示例](FORK-CONFIGURATION.md)。
