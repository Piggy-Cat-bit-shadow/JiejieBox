---
icon: material/new-box
---

### 结构

```json
{
  "type": "mieru",
  "tag": "mieru-in",

  "listen": "::",
  "listen_port": 8964,
  "listen_port_ranges": ["8965-8999"],
  "transport": "both",
  "users": [
    {
      "name": "alice",
      "password": "password"
    }
  ],
  "mtu": 1400,
  "traffic_pattern": "",
  "user_hint_is_mandatory": false,
  "tcp_idle_timeout": "30m"
}
```

### 字段

#### listen

监听地址。默认：`127.0.0.1`。

#### listen_port

主监听端口。`listen_port` 与 `listen_port_ranges` 至少设置一个。

#### listen_port_ranges

额外监听的端口或范围，例如 `["8965-8999"]`。

每一项由 Mieru SDK 展开；每个端口按所选传输协议各创建一个 socket。任一端口
绑定失败会使整个 inbound 启动失败，不会留下半监听的服务器。

#### transport

底层传输协议：`tcp`、`udp` 或 `both`。默认：`tcp`。

大小写不敏感：既接受小写形式，也接受官方下游集成使用的 `TCP`、`UDP` 拼写。

`both` 会在每个配置的端口上同时提供 TCP 与 UDP，等价于用两个相同端口的
inbound（一个 `tcp`、一个 `udp`）；两种写法均受支持。

#### users

==必填==

用户列表。每项包含 `name`，以及 `password` 与 `hashed_password` 中恰好一个。

`hashed_password` 是 `mita` 保存的 64 位十六进制 SHA-256 形式，便于迁移既有
服务端配置时不再落盘明文。

重复用户名和空凭据会在启动时被拒绝。

#### mtu

Mieru UDP 传输使用的 L2 载荷大小。有效范围：`1280` 到 `1500`。默认：SDK
默认值（1280）。

#### traffic_pattern

由 `mieru export traffic-pattern` 或 `mita describe config` 生成的 base64
流量模式。设置后必须与客户端使用的模式一致。

#### user_hint_is_mandatory

要求客户端在认证前提供匹配已配置用户的用户名提示。默认：`false`。

#### tcp_idle_timeout

Go 时长字符串（`600s`、`15m`、`1h30m`）。服务端与客户端之间的 TCP 连接在双向
都没有读写字节达到该时长后关闭；共享该连接的会话一并关闭，UDP 传输不受影响。

最小值：`1m`。小于该值或不是合法 Go 时长时，inbound 在启动阶段失败，错误会点名
`tcp_idle_timeout`。

默认：空，即禁用超时。此时 SDK 会让空闲底层连接一直保留到客户端关闭或进程退出，
承载大量短会话的服务端会一直持有这些会话与缓冲。

这是 Mieru SDK 自身会话管理器的设置，不是 sing-box 的空闲策略：连接拆除由 SDK
负责。该值在构建 inbound 配置时校验（SDK 拒绝小于一分钟的值），因此拼写错误会在
该字段上报错，而不是在之后表现为一个永不过期的会话。

### 说明

Mieru 没有 TLS 层：协议自身的加密与流量模式就是传输层。不要在前面再套 TLS
inbound 并期望官方客户端互通。

本 inbound 会完整应用监听选项（`bind_interface`、`routing_mark`、
`reuse_addr`、`netns`、TCP keepalive / fast open / multipath、UDP fragment）：
Mieru 的 socket 通过 sing-box 的 listener 工厂创建，而不是 SDK 默认的
`net.ListenConfig`。
