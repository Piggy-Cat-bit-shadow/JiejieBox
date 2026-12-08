---
icon: material/new-box
---

!!! question "自 sing-box 1.12.0 起"

# Fake IP

### 结构

```json
{
  "dns": {
    "servers": [
      {
        "type": "fakeip",
        "tag": "",

        "inet4_range": "198.18.0.0/15",
        "inet6_range": "fc00::/18"
      }
    ]
  }
}
```

### 字段

#### inet4_range

FakeIP 的 IPv4 地址范围。

#### inet6_range

FakeIP 的 IPv6 地址范围。

#### exhaustion

当池中可分配的地址已全部发出、又有新域名要分配时的行为。

| 取值 | 行为 |
| --- | --- |
| `refuse`（默认） | 让这次查询失败，而不是重新绑定一个客户端可能仍持有的地址。 |
| `wrap` | 越过最后一个地址、回绕并重新绑定最旧的地址；每个名字都能解析，代价是仍持有该地址的客户端会被路由到最新的名字。 |

默认是 `refuse`，与跨代地址已选定的语义一致（见 `docs/fork/debt-decisions-2026-12.md`）：
耗尽的池不应再发出一个客户端可能仍持有的地址。若部署要求每个名字都能解析、并接受「仍持有该地址的客户端被路由到最新的名字」，
可显式配置 `"exhaustion": "wrap"` 回到旧行为。
