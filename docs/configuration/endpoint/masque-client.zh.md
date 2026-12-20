# MASQUE 客户端

!!! question "自 sing-box 1.15.0 起"

`masque-client` endpoint 是一个基于 HTTP 的 IP 代理（[RFC 9484](https://datatracker.ietf.org/doc/html/rfc9484)，CONNECT-IP）客户端。

## 结构

```json
{
  "type": "masque-client",
  "tag": "masque-client",

  "server": "127.0.0.1",
  "server_port": 443,
  "username": "",
  "password": "",
  "path": "",
  "headers": {},
  "version": 0,
  "disable_version_fallback": false,
  "tls": {},
  "advertise_routes": [],
  "system": false,
  "name": "",
  "mtu": 1280,
  "on_demand": false,

  ... // HTTP2 字段 / QUIC 字段
  ... // UDP NAT 字段
  ... // 拨号字段
}
```

!!! note ""

    当内容只有一项时，可以忽略 JSON 数组 [] 标签

## 字段

### server

==必填==

服务器地址。

### server_port

==必填==

服务器端口。

### username

Basic 认证用户名。

### password

Basic 认证密码。

### path

IP 代理资源的 URI 模板路径，可以包含 `target` 和 `ipproto` 变量。

默认使用 `/.well-known/masque/ip/{target}/{ipproto}/`。

### headers

HTTP 请求的额外标头。

### version

HTTP 版本。

可用值：`1`、`2`、`3`。

默认使用 `3`。

当为 `2` 时，[QUIC 字段](#quic-字段) 替换为 [HTTP2 字段](#http2-字段)。

### disable_version_fallback

禁用自动回退到更低的 HTTP 版本。

### tls

TLS 配置，参阅 [TLS](/zh/configuration/shared/tls/#出站)。

HTTP/3 需要 TLS。

### advertise_routes

向服务器声明的 IP 前缀列表。

只有当服务器的本地 `source_grants` 配置向该已认证用户授权这些前缀时，服务器才会把发往这些前缀的流量路由到此 endpoint，并在此作为入站流量处理。客户端声明本身不授予路由或源地址权限。

### system

使用系统接口。

需要特权且不能与已有系统接口冲突。

如果禁用，sing-box 将使用内部网络栈。

### name

系统接口的自定义接口名称。

默认使用自动生成的 `masque` 接口名称。

### mtu

隧道 MTU。

默认使用 `1280`。

### on_demand

允许该 endpoint 在需要时断开连接。

## 服务器下发的 DNS 与 PREF64

`masque-client` endpoint 接受 draft-06 的 `DNS_ASSIGN` 与 `PREF64` 响应胶囊。

`DNS_ASSIGN` 配置认领的域名通过服务器声明的解析器在隧道内解析。认领的域名没有可用解析器时会直接失败，不会回退到主机解析器。

服务器下发的 DoH 由以下两种形态之一承载，取决于服务器声明的 `alpn` 与当前隧道：

- **同连接 DoH**：服务器声明 `h3`，且隧道本身为 HTTP/3 并属于同一 origin。请求合并到隧道的连接上（draft-06 §3.5）。
- **经隧道的 HTTP/2**：服务器声明 `h2`，且解析器地址被通告路由以 TCP 覆盖。请求是隧道内到该地址的普通 HTTPS 连接，并按 assignment 的认证域名校验服务器证书。

同连接形态优先；当隧道从 HTTP/3 回退到 HTTP/2，或 DoH origin 与隧道 origin 不同时，使用 HTTP/2 形态。其余情况保持 fail closed，且绝不转交其他解析器：既未声明 `h3` 也未声明 `h2`（例如仅 DoT/DoQ）、声明 `h2` 但没有地址或没有 TCP 路由、以及在非 HTTP/3 隧道上声明同连接 DoH 且没有地址。

`PREF64` 前缀**仅记录**：endpoint 暴露前缀状态供诊断与 API 使用，但不做 DNS64/NAT64 合成，不会把 `A` 应答转换为 `AAAA`，也不会用该前缀合成地址。需要 NAT64 的网络必须由其 DNS 解析器完成转换，而不是由本 endpoint 完成。

## HTTP2 字段

当 `version` 为 `2` 时。

参阅 [HTTP2 字段](/zh/configuration/shared/http2/)。

## QUIC 字段

当 `version` 为 `3`（默认）时。

参阅 [QUIC 字段](/zh/configuration/shared/quic/)。

## UDP NAT 字段

参阅 [UDP NAT 字段](/zh/configuration/shared/udp-nat/)。

## 拨号字段

参阅 [拨号字段](/zh/configuration/shared/dial/)。
