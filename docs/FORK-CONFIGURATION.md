# JiejieBox 扩展配置示例

以下字段和类型以本仓库当前分支为准；配置完整可用性还取决于构建标签、服务端参数和证书。当前 0.1.75 Lite 正式构建仅保留精简白名单；WireGuard/AWG、Tailscale、OpenVPN、OpenConnect、IKEv2、SSTP、USB/IP、DHCP DNS、ACME/CCM/OCM、Cloudflared 等下列历史字段不属于默认产物。升级前参考[当前能力](../KNOWLEDGE/modules/lite-build-profile-0175.md)。新协议入口见 [TrustTunnel 入站](configuration/inbound/trusttunnel.zh.md)、[TrustTunnel 出站](configuration/outbound/trusttunnel.zh.md)及 [WireGuard / AWG endpoint](configuration/endpoint/wireguard.zh.md#amneziawg-扩展)。

## TrustTunnel 入站与出站

入站 `network` 选择 H2/TCP、H3/UDP 的外层监听；出站 `quic` 选择 H3，出站 `network` 限制隧道内的 TCP/UDP 业务。两端均需 `with_trusttunnel`。TLS、身份和服务端地址按实际环境填写。以下为出站对象示例：

```json
{
  "type": "trusttunnel",
  "tag": "tt-out",
  "server": "proxy.example.com",
  "server_port": 443,
  "username": "user",
  "password": "replace-me",
  "quic": true,
  "quic_fallback_to_h2": true,
  "network": ["tcp", "udp"],
  "tls": {"enabled": true, "server_name": "proxy.example.com"}
}
```

H2/H3 服务器配置和 `health_check`、`idle_timeout`、`quic_congestion_control` 字段见上述专页。`quic_fallback_to_h2`（需 `quic: true`，默认关闭）让新会话在 H3 建立失败或超出独立预算后改用 H2，并在随后 30 秒内直接走 H2；冷却到期后由真实新需求再试一次 H3，换网清除该判断。回退只影响新会话，不迁移、不重放已建立的流量；服务端需在同一节点同时提供 QUIC 与 TCP/H2 入口。

## AmneziaWG endpoint

AWG 字段写在 `type: "wireguard"` endpoint 的根层，原有私钥、接口地址和 peers 仍须按 WireGuard 配置；没有独立的 `amneziawg` 类型。`with_awg` 为能力开关，缺失时设置 AWG 字段会报错。以下仅为应合并进 endpoint 的字段片段，数值应使用与服务端一致的参数：

```json
"jc": 4,
"jmin": 40,
"jmax": 80,
"s1": 16,
"s2": 16,
"s3": 16,
"s4": 16,
"h1": "1000000000-1000000010",
"h2": 2000000000,
"h3": 3000000000,
"h4": 4000000000,
"content_padding_addition": "0-16",
"random_trailers": true
```

`h1`–`h4`、padding 和时间/次数覆盖字段可写数字或 `"N-M"` 范围。CPS `i1`–`i5` 与声明式 `id`/`ip`/`ib` 的互斥关系、头保护密钥及所有字段见 [AWG 字段表](configuration/endpoint/wireguard.zh.md#amneziawg-扩展)。

## 规则匹配与策略组显示、探测

`resolve.match_only: true` 只把解析结果交给后续规则匹配，保留目标地址原本的拨号语义；具体规则动作见 [resolve 配置](configuration/route/rule_action.zh.md#match_only)。`resolve.route_only: true` 将已解析 IP 用于路由匹配与需要 IP 的实际出站；域名可传递的实际叶子仍接收原域名。策略组与回退按实际叶子判断。同时启用两字段时 `match_only` 优先。`selector`、`urltest`、`loadbalance` 的 `hidden: true` 只影响支持它的客户端列表展示，组仍可被路由和其他组引用。URLTest 的 `failover` 块启用稳定成员探测及故障扩大探测，省略它时仍按原有全成员探测运行；字段 `widen_after`、`settle_after`、`recover_after`、`tolerance` 见 [URLTest 字段页](configuration/outbound/urltest.zh.md#failover)。

按需要复制对应片段，合并到自己的配置。替换示例节点、UUID、密钥、密码、证书路径和文件地址；不要用示例覆盖已有列表。

## 出站 Provider

出站 Provider 已包含在 JiejieBox v0.1.43 及之后的正式版中；v0.1.44 补齐了链式代理的启动校验与热更新保护。
在根级 `providers` 声明来源，在 `selector` 或 `urltest` 引用。下面的内联示例无需订阅文件，使用前需把 SOCKS 地址换成自己的服务。

```json
{
  "providers": [
    {
      "type": "inline",
      "tag": "lab",
      "outbounds": [
        {"type": "socks", "tag": "hk", "server": "127.0.0.1", "server_port": 1080}
      ]
    }
  ],
  "outbounds": [
    {
      "type": "selector",
      "tag": "select",
      "outbounds": [],
      "providers": ["lab"],
      "include": "^lab/",
      "exclude": "expired"
    }
  ]
}
```

组看到的节点名是 `lab/hk`。组过滤器匹配这个完整标签，remote Provider 自己的过滤器匹配原始标签 `hk`。`use_all_providers: true` 可代替显式 Provider 列表。异步订阅尚未加载时，可以用静态成员提供兜底。若组只有订阅节点，先省略 `default`。

远程订阅、本地文件、缓存、健康检查与拨号覆盖字段见[出站 Provider 配置参考](configuration/provider/index.zh.md)。

### 远程订阅与链式代理

下面的完整片段让 `second-hop` 经由订阅中的节点连接其 SOCKS 服务端。把订阅 URL 和 SOCKS 服务端换成自己的地址；订阅里须有当前构建支持的出站节点。

```json
{
  "http_clients": [
    {"tag": "subscription-download", "engine": "go"}
  ],
  "providers": [
    {
      "type": "remote",
      "tag": "airport",
      "url": "https://example.com/subscription",
      "http_client": "subscription-download",
      "update_interval": "6h"
    }
  ],
  "outbounds": [
    {"type": "selector", "tag": "nodes", "outbounds": [], "providers": ["airport"]},
    {
      "type": "socks",
      "tag": "second-hop",
      "server": "second-hop.example.com",
      "server_port": 1080,
      "version": "5",
      "detour": "nodes"
    }
  ],
  "route": {"final": "second-hop"}
}
```

这里的具名 `http_client` 没有 `detour`，订阅下载不跟随 `route.final` 回到尚为空的 `nodes`。首次下载前，链会等待 Provider 发布节点，期间发起的连接会收到点名 Provider 的错误；下载成功后，组成员更新并校验整条链。若订阅域名使用的 DNS 服务器本身也经 `nodes` 出站，仍会形成下载引导环，需给解析路径安排独立出口。不要把 `second-hop` 写进该 Provider 节点的 `detour`，那会与 `second-hop.detour = nodes` 构成环并被拒绝。详见[下载与 DNS 路径](configuration/provider/index.zh.md#remote)以及[组更新语义](configuration/provider/index.zh.md#与策略组配合)。

## DNS 广告拦截

放在根配置的 `dns.rules`。

```json
{
  "dns": {
    "rules": [
      {
        "domain_suffix": [
          "ads.example"
        ],
        "action": "adblock"
      }
    ]
  }
}
```

命中后本地返回 NXDOMAIN + SOA，TTL 为 600 秒，不查询上游。

## 使用本地广告规则集

根配置同时定义规则集和 DNS 规则。

```json
{
  "dns": {
    "rules": [
      {
        "rule_set": "anti-ad",
        "action": "adblock"
      }
    ]
  },
  "route": {
    "rule_set": [
      {
        "type": "local",
        "tag": "anti-ad",
        "format": "binary",
        "path": "./anti-ad.srs"
      }
    ]
  }
}
```

将路径换成你的规则集文件。

## DNS 分组

放在根配置的 `dns`。

```json
{
  "dns": {
    "servers": [
      {
        "type": "udp",
        "tag": "dns-a",
        "server": "1.1.1.1"
      },
      {
        "type": "udp",
        "tag": "dns-b",
        "server": "8.8.8.8"
      },
      {
        "type": "group",
        "tag": "dns-group",
        "servers": [
          "dns-a",
          "dns-b"
        ],
        "mode": "fastest",
        "error_ttl": "2m",
        "win_ttl": "5m"
      }
    ],
    "final": "dns-group"
  }
}
```

`mode` 可选 `stable`、`fastest`、`parallel`；`win_ttl` 只用于 fastest，组需被规则或 final 引用。

## 上传限速与流量分类

`upload_rate` 写在 route 内；`traffic_class` 写在出站上。

```json
{
  "route": {
    "traffic_scheduler": {
      "upload_rate": "8 MiB/s"
    },
    "rules": [
      {
        "domain_suffix": [
          "api.example.com"
        ],
        "action": "route",
        "outbound": "interactive-out"
      }
    ],
    "final": "bulk-out"
  },
  "outbounds": [
    {
      "type": "direct",
      "tag": "interactive-out",
      "traffic_class": "interactive"
    },
    {
      "type": "direct",
      "tag": "bulk-out",
      "traffic_class": "bulk"
    }
  ]
}
```

分类可选 `default`、`interactive`、`realtime`、`bulk`。限速作用于受管理的用户态上传，不是下载限速。

## 负载均衡与故障重试

节点和代理组都放在 `outbounds`，由路由选择组。

```json
{
  "outbounds": [
    {
      "type": "socks",
      "tag": "node-a",
      "server": "127.0.0.1",
      "server_port": 1080,
      "version": "5"
    },
    {
      "type": "socks",
      "tag": "node-b",
      "server": "127.0.0.1",
      "server_port": 1081,
      "version": "5"
    },
    {
      "type": "loadbalance",
      "tag": "balanced",
      "outbounds": [
        "node-a",
        "node-b"
      ],
      "strategy": "round_robin",
      "url": "https://www.gstatic.com/generate_204",
      "expected_status": "204",
      "interval": "3m",
      "failover": true
    }
  ],
  "route": {
    "final": "balanced"
  }
}
```

将示例 SOCKS 节点替换为实际节点。`strategy` 还可选 `consistent_hashing` 或 `sticky_sessions`。

`failover` 默认关闭。开启后，普通组在符合切换条件的故障发生时最多尝试一次备用节点。嵌套组共享同一条流的重试额度。内层组用过备用机会仍失败时，外层可再整体替换一次该组，连同首次拨号最多三次尝试。增加嵌套层数不会继续增加次数。参见[嵌套组重试规则](../KNOWLEDGE/releases/v0.1.60.md)。

## URLTest 状态码限制

加入 `outbounds`；node-a / node-b 是已有节点。

```json
{
  "outbounds": [
    {
      "type": "urltest",
      "tag": "auto",
      "outbounds": [
        "node-a",
        "node-b"
      ],
      "url": "https://www.gstatic.com/generate_204",
      "expected_status": "204",
      "interval": "3m"
    }
  ]
}
```

`expected_status` 支持 Mihomo 风格的状态码表达式，例如 `204`、`200-299`、`200/204/301-399` 或 `200,204,301-399`；未设置时不限制 HTTP 响应码。`loadbalance` 的同名字段使用相同的写法。

## Fast Path 组策略

`fast_path` 写在 selector / urltest 上。

```json
{
  "outbounds": [
    {
      "type": "direct",
      "tag": "direct"
    },
    {
      "type": "selector",
      "tag": "direct-group",
      "outbounds": [
        "direct"
      ],
      "fast_path": false
    }
  ],
  "route": {
    "final": "direct-group"
  }
}
```

false 显式禁止；true 允许尝试但仍需逐流检查。实际隐式绕行需要 auto_redirect 等可执行 bypass 的入口，普通 TUN 不会因此绕行。

## 指定地址族策略

把 resolver 策略写在对应出站。

```json
{
  "dns": {
    "servers": [
      {
        "type": "udp",
        "tag": "dns-a",
        "server": "1.1.1.1"
      }
    ]
  },
  "outbounds": [
    {
      "type": "direct",
      "tag": "direct-v4",
      "domain_resolver": {
        "server": "dns-a",
        "strategy": "ipv4_only"
      }
    }
  ]
}
```

严格限制为 `ipv4_only` / `ipv6_only`；仅偏好使用 `prefer_ipv4` / `prefer_ipv6`。

## SOCKS 目标解析、预连接与复制调优

三个扩展都写在 SOCKS 出站对象内。

```json
{
  "dns": {
    "servers": [
      {
        "type": "udp",
        "tag": "dns-a",
        "server": "1.1.1.1"
      }
    ]
  },
  "outbounds": [
    {
      "type": "socks",
      "tag": "downstream",
      "server": "proxy.example.com",
      "server_port": 1080,
      "version": "5",
      "domain_resolver": "dns-a",
      "destination_dns_ownership": true,
      "tcp_preconnect": {
        "enabled": true,
        "min_idle": 2,
        "max_idle": 4,
        "idle_timeout": "20s"
      },
      "tcp_tuning": {
        "early_buffer_growth": true
      }
    }
  ]
}
```

domain_resolver 解析代理服务器；destination_dns_ownership 控制最终目标先由内核解析。预连接仅用于 SOCKS5 TCP CONNECT。

## XHTTP 与 XMUX

XHTTP 放在 VLESS 节点的 `transport`。

```json
{
  "outbounds": [
    {
      "type": "vless",
      "tag": "xhttp-out",
      "server": "proxy.example.com",
      "server_port": 443,
      "uuid": "00000000-0000-4000-8000-000000000000",
      "tls": {
        "enabled": true,
        "server_name": "proxy.example.com"
      },
      "transport": {
        "type": "xhttp",
        "host": "proxy.example.com",
        "path": "/xhttp",
        "mode": "packet-up",
        "x_padding_bytes": "100-1000",
        "sc_max_each_post_bytes": "1000000",
        "sc_min_posts_interval_ms": "30",
        "xmux": {
          "max_connections": "3",
          "h_max_request_times": "600-900",
          "h_max_reusable_secs": "1800-3000"
        }
      }
    }
  ]
}
```

需要 with_xhttp。模式可选 auto / packet-up / stream-up / stream-one；XMUX 设置任一字段后，其余未写范围按零 / 不限处理。

## XHTTP 会话布局与 padding

下面只替换节点的 `transport`，布局必须与服务端一致。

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
    "session_table": "Base62",
    "session_length": "16",
    "uplink_data_placement": "body",
    "uplink_http_method": "POST",
    "x_padding_bytes": "100-1000",
    "x_padding_obfs_mode": true,
    "x_padding_key": "x_padding",
    "x_padding_header": "X-Padding",
    "x_padding_placement": "queryInHeader",
    "x_padding_method": "repeat-x"
  }
}
```

这不是通用提速配置。不要把仅兼容接受的 server_max_header_bytes / sc_max_concurrent_posts 当作客户端生效参数。

## REALITY 混合密钥份额

`key_share` 放在节点的 `tls.reality`。

```json
{
  "outbounds": [
    {
      "type": "vless",
      "tag": "reality-out",
      "server": "proxy.example.com",
      "server_port": 443,
      "uuid": "00000000-0000-4000-8000-000000000000",
      "flow": "xtls-rprx-vision",
      "tls": {
        "enabled": true,
        "server_name": "example.com",
        "utls": {
          "enabled": true,
          "fingerprint": "chrome"
        },
        "reality": {
          "enabled": true,
          "public_key": "替换为服务端公钥",
          "short_id": "0123456789abcdef",
          "key_share": "hybrid"
        }
      }
    }
  ]
}
```

省略 key_share 沿用指纹；可选 classical / hybrid。公钥、short_id、SNI 和指纹须与服务端匹配。

## VLESS 加密

`encryption` 与 uuid、tls、transport 同级。

```json
{
  "outbounds": [
    {
      "type": "vless",
      "tag": "encrypted-vless",
      "server": "proxy.example.com",
      "server_port": 443,
      "uuid": "00000000-0000-4000-8000-000000000000",
      "encryption": "替换为服务端生成的完整客户端 encryption 参数串",
      "tls": {
        "enabled": true,
        "server_name": "proxy.example.com"
      }
    }
  ]
}
```

直接使用服务端生成的完整参数，不是布尔开关；空值或 none 关闭此层。

## Mieru TCP → UDP 回退

自 v0.1.66 起，Mieru 默认禁用旧版 UDP 传输，以隔离其 AEAD 密钥与 nonce 复用风险。v0.1.67 延续相同的配置规则。建议使用 TCP 传输，UDP 目标流量仍可通过 UDP over TCP（UoT）正常转发。

| 字段 | 位置 | 默认值 | 含义 |
| --- | --- | --- | --- |
| `transport` | Mieru 入站、出站 | `"tcp"` | 选择与 Mieru 对端通信的外层传输。`"udp"`、`"both"` 需要显式允许旧 UDP 协议。 |
| `allow_insecure_legacy_udp` | Mieru 入站、出站根层 | `false` | 布尔值。仅用于旧 UDP 协议的过渡兼容，两端使用 UDP 的配置均须显式开启。开启后会记录安全警告。 |
| `fallback.enabled` | Mieru 出站的 `fallback` 对象 | `false` | 允许新会话尝试另一种传输。启用 TCP/UDP 主备时必须显式允许旧 UDP 协议。 |
| `fallback.transport` | 同上 | 启用时必填 | 备用传输，须为与主传输不同的 `"tcp"` 或 `"udp"`。 |
| `fallback.server`、`fallback.server_port` | 同上 | 继承主端点 | 可指定备用服务器和端口。当主端点仅配置了 `server_ports` 时，须显式指定备用端口。 |

### 推荐配置与升级迁移

将旧配置的 Mieru 客户端和服务端均改为 TCP，并删除或关闭出站的 `fallback`。以下分别为应合并到已有 Mieru 出站、入站对象的字段片段，原服务器地址、账号、端口等配置保留。

出站：

```json
{
  "transport": "tcp",
  "allow_insecure_legacy_udp": false,
  "fallback": {
    "enabled": false
  }
}
```

入站：

```json
{
  "transport": "tcp",
  "allow_insecure_legacy_udp": false
}
```

两端均可省略 `allow_insecure_legacy_udp`，此时仍为 `false`。出站的 `fallback` 省略或关闭后，其备用传输不会被使用。升级后如果未开启兼容开关且旧配置仍选择 `"udp"`、`"both"`，或开启了包含 UDP 的回退，配置校验会报错并提示 `allow_insecure_legacy_udp`。

### 按需启用旧 UDP 兼容回退

**仅供确需兼容旧对端的临时迁移使用。开启 `allow_insecure_legacy_udp: true` 会重新启用存在已知密码学风险的旧 UDP 传输，新的安全 UDP 协议尚未完成。** 详见 [Mieru UDP 传输安全合同](fork/mieru-udp-carrier-safety.zh.md)。

已有 TCP 服务端（8443）需要保留，同时在服务端开放备用 UDP 端口（8444）。以下为客户端示例：

```json
{
  "outbounds": [
    {
      "type": "mieru",
      "tag": "mieru-out",
      "server": "proxy.example.com",
      "server_port": 8443,
      "username": "user",
      "password": "替换为密码",
      "transport": "tcp",
      "multiplexing": "middle",
      "handshake_mode": "standard",
      "allow_insecure_legacy_udp": true,
      "fallback": {
        "enabled": true,
        "transport": "udp",
        "server_port": 8444
      }
    }
  ]
}
```

服务端可在已有 TCP 入站之外增加以下 UDP 入站对象（账号和密码须与客户端相同，并允许 UDP 8444 到达该入站）。

```json
{
  "type": "mieru",
  "tag": "mieru-udp-in",
  "listen": "::",
  "listen_port": 8444,
  "transport": "udp",
  "allow_insecure_legacy_udp": true,
  "users": [
    {
      "name": "user",
      "password": "替换为密码"
    }
  ]
}
```

启用回退后主备共享凭据与协议参数，主传输与备用传输须各选择一种不同的传输。握手模式使用 `default` 或 `standard`。回退偏好只影响新会话。恢复正常 TCP 部署后，关闭旧 UDP 兼容开关并移除备用 UDP 入站。

[版本变更与源码依据](../KNOWLEDGE/releases/v0.1.66.md) · [Mieru 配置、回退与生命周期](../KNOWLEDGE/modules/mieru.md)

## Naive H3 回退与单引擎并发

这些字段都放在 Naive 出站内。

```json
{
  "outbounds": [
    {
      "type": "naive",
      "tag": "naive-out",
      "server": "proxy.example.com",
      "server_port": 443,
      "username": "user",
      "password": "替换为密码",
      "quic": true,
      "quic_fallback_to_h2": true,
      "insecure_concurrency": 2,
      "insecure_concurrency_single_engine": true,
      "tls": {
        "enabled": true,
        "server_name": "proxy.example.com"
      }
    }
  ]
}
```

回退要求 quic: true 与平台 Cronet 支持；并发数仅为示例，不代表越大越快。

## Naive 服务端资源限制

HTTP/2 参数在入站本层，连接限制在 `server_limits`。

```json
{
  "inbounds": [
    {
      "type": "naive",
      "tag": "naive-in",
      "listen": "::",
      "listen_port": 443,
      "network": "tcp",
      "users": [
        {
          "username": "user",
          "password": "替换为密码"
        }
      ],
      "stream_receive_window": "1 MiB",
      "connection_receive_window": "2 MiB",
      "max_concurrent_streams": 128,
      "idle_timeout": "1m",
      "server_limits": {
        "max_connections": 512,
        "max_connections_per_ip": 16,
        "header_timeout": "10s",
        "max_tracked_ips": 4096
      },
      "tls": {
        "enabled": true,
        "certificate_path": "./server.crt",
        "key_path": "./server.key",
        "handshake_timeout": "10s"
      }
    }
  ]
}
```

替换证书路径。总连接限制包含已认证连接，header_timeout 不用于已建立隧道。

## HTTP H2/H3 服务端与认证前限制

放在 HTTP 入站中，参数无需包进 http2 / http3 子对象。

```json
{
  "inbounds": [
    {
      "type": "http",
      "tag": "http-in",
      "listen": "::",
      "listen_port": 443,
      "version": [
        2,
        3
      ],
      "users": [
        {
          "username": "user",
          "password": "替换为密码"
        }
      ],
      "max_header_bytes": 65536,
      "stream_receive_window": "1 MiB",
      "connection_receive_window": "2 MiB",
      "max_concurrent_streams": 128,
      "bbr_profile": "standard",
      "unauthenticated_limits": {
        "enabled": true,
        "max_concurrent_per_ip": 8,
        "requests_per_second": 10,
        "burst": 20,
        "idle_timeout": "10s",
        "max_tracked_ips": 4096
      },
      "tls": {
        "enabled": true,
        "certificate_path": "./server.crt",
        "key_path": "./server.key"
      }
    }
  ]
}
```

需要相应 QUIC 构建及服务端端口。unauthenticated_limits 只限制认证前路径；bbr_profile 是服务端选项。

## MASQUE 内外两套 DNS

客户端写在 `endpoints`，类型为 `masque-client`。

```json
{
  "dns": {
    "servers": [
      {
        "type": "udp",
        "tag": "bootstrap",
        "server": "1.1.1.1"
      },
      {
        "type": "udp",
        "tag": "inner-dns",
        "server": "8.8.8.8"
      }
    ]
  },
  "endpoints": [
    {
      "type": "masque-client",
      "tag": "masque",
      "server": "proxy.example.com",
      "server_port": 443,
      "username": "user",
      "password": "替换为密码",
      "domain_resolver": "bootstrap",
      "inner_domain_resolver": "inner-dns",
      "version": 3,
      "disable_version_fallback": false,
      "mtu": 1280,
      "quic_congestion_control": "cubic",
      "tls": {
        "enabled": true,
        "server_name": "proxy.example.com"
      }
    }
  ]
}
```

Bootstrap 解析服务器，inner_domain_resolver 解析隧道内目标；示例的 inner-dns 仍按你的 DNS 路由访问，不会因名字自动变成隧道内 DNS。

## 共享 HTTP client 与规则集下载

先定义 `http_clients`，再由 `http_client` 引用。

```json
{
  "http_clients": [
    {
      "tag": "rule-downloader",
      "engine": "go",
      "version": 2,
      "disable_version_fallback": false,
      "stream_receive_window": "1 MiB",
      "connection_receive_window": "2 MiB"
    }
  ],
  "route": {
    "rule_set": [
      {
        "type": "remote",
        "tag": "remote-rules",
        "format": "binary",
        "url": "https://example.com/rules.srs",
        "http_client": "rule-downloader",
        "update_interval": "1d"
      }
    ]
  }
}
```

替换规则集 URL。只定义 client，不引用它，不会改变下载行为。

## 内存管理服务

放在根配置的 `services`，先确认客户端未自动注入同一服务。

```json
{
  "services": [
    {
      "type": "oom-killer",
      "tag": "memory-guard",
      "memory_limit": "128 MiB",
      "safety_margin": "8 MiB",
      "min_interval": "100ms",
      "max_interval": "10s"
    }
  ]
}
```

数值仅示范。Network Extension 使用平台安全策略；不要照抄为所有设备的预算。

## NXDOMAIN 自动负缓存

使用已有 DNS 缓存设置，没有单独的 NXDOMAIN 开关。

```json
{
  "dns": {
    "disable_cache": false,
    "disable_expire": false,
    "cache_capacity": 4096
  }
}
```

满足 SOA 与负 TTL 条件的 NXDOMAIN 自动跨查询类型复用；[详细行为](DNS-NXDOMAIN.md)。

更多参数见 [配置参考](configuration)、[NXDOMAIN 说明](DNS-NXDOMAIN.md) 和 [Fast Path / 内存设计](FAST-PATH-AND-MEMORY.md)。合并后使用目标内核执行 `sing-box check -c config.json`。
