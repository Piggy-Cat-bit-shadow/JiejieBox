# 协议与能力矩阵

按[注册入口](../include/registry.go)和[构建档位](BUILD-PROFILES.md)区分角色。表中「默认」指常规注册，带标签的能力还取决于平台和构建配方。endpoint 在 `endpoints` 配置，不能直接放进 `outbounds`。

| 协议 | 角色 | 传输或配置要点 | 构建条件 |
| --- | --- | --- | --- |
| VLESS | 入站、出站 | REALITY、Vision、VLESS 加密，XHTTP 仅作客户端传输 | 默认，XHTTP 用 `with_xhttp` |
| VMess、Trojan、Shadowsocks | 入站、出站 | 按协议选择 TCP、UDP 或额外传输 | 默认 |
| Snell、ShadowTLS、AnyTLS | 入站、出站 | [AnyTLS 入站](configuration/inbound/anytls.md)可配置认证失败后的后端 | 默认 |
| Mieru | 入站、出站 | TCP、UDP，出站可给新会话配置主备传输 | 默认 |
| Naive | 入站、出站 | H2 走 TCP，H3 走 UDP。Cronet 出站可为新建连接选择 H3 → H2 回退 | 入站 H3 需 `with_quic`，出站需 `with_naive_outbound` |
| TrustTunnel | 入站、出站 | H2/H3 隧道承载 TCP、UDP。出站回退只作用于新会话 | `with_trusttunnel` |
| Hysteria、Hysteria2、TUIC | 入站、出站 | [QUIC 注册](../include/quic.go) | `with_quic` |
| HTTP、SOCKS、Direct | 入站、出站 | Mixed 入站可共用 HTTP 和 SOCKS 监听 | 默认 |
| SSH、Tor | 出站 | 按出站类型配置 | 默认 |
| TUN、Redirect、TProxy | 入站 | 虚拟接口或系统透明代理 | 受平台与权限限制 |
| MASQUE | 客户端、服务端 endpoint | `masque-client`、`masque-server`，支持 CONNECT-IP | [端点注册](../protocol/masque/endpoint.go)，H3 需 QUIC |
| WireGuard、AmneziaWG | endpoint | AWG 在 WireGuard 上扩展 | `with_wireguard`，AWG 另需 `with_awg` |
| Tailscale、tailcat | Tailscale endpoint，tailcat 入站和出站 | 共享 Tailscale 传输 | `with_tailscale` |
| OpenVPN、OpenConnect、IKEv2 | endpoint、DNS 传输 | OpenVPN 可分客户端与服务端 | 分别为 `with_openvpn`、`with_openconnect`、`with_ikev2` |

## 档位与边界

- Linux 服务端档与 Android legacy 档不包含 Cronet Naive 出站。Darwin、Windows 各有自己的构建配方，移动端另见[共享标签](../cmd/internal/mobilebuildtags/tags.go)。
- 使用 H3 → H2 回退时，先确认同一节点提供两种入口。Mieru 的 TCP → UDP 回退独立配置，已有会话不会随新偏好迁移。
- Android Root `auto_redirect` 开关由 SFA 提供。各平台下载见[客户端与命令行内核](../README.md#客户端与命令行内核)。

[入站](configuration/inbound) · [出站](configuration/outbound) · [端点](configuration/endpoint) · [DNS](configuration/dns) · [扩展配置](FORK-CONFIGURATION.md) · [Linux 部署](JIEJIE-SERVER.md)
