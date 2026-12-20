# Mieru UDP 传输安全合同

状态：**默认安全隔离已完成；替代性的安全 UDP 协议尚未完成。**

旧版 Mieru UDP 传输对同一数据包的 metadata 和 payload 复用同一个 AEAD 密钥与 nonce。这会泄露 payload keystream，并使一次性认证密钥可被复用。在替代协议完成设计并通过验收之前，UDP 传输默认禁用；已验证的 TCP 传输保持可用。

## 默认行为

- `transport` 默认为 `tcp`。TCP 可承载 TCP 连接，也可通过 UoT 承载 UDP associate，不经过 Mieru 的 UDP 传输。
- Mieru UDP 传输在出站与入站均默认禁用。
- 出站配置 `transport: "udp"`、`transport: "both"`，或启用主传输/备用传输包含 UDP 的 fallback，会在构建客户端配置时被拒绝，早于套接字或 SDK 运行时的创建。
- 入站配置 `transport: "udp"`、`transport: "both"`，会在构建服务端配置时被拒绝，早于任何监听的创建。
- SDK 层受验证的入口是 `apis/client`、`apis/server` 与 `protocol.Mux`：新建的 `protocol.Mux` 不会创建或接受 packet underlay，也不会启动 UDP 监听，除非显式设置 SDK 的兼容开关。混合 endpoint 列表只使用 TCP；仅含 UDP endpoint 时会返回禁用错误。
- 这些检查同样覆盖客户端实际拨号/回退选择、运行中服务端新增 endpoint，以及接口或配置重载后的重建。重载或新建的默认对象不能进入旧 UDP 路径。

未显式 opt-in 却请求 UDP 时，配置会失败并返回包含 `allow_insecure_legacy_udp` 的错误。默认的 TCP 配置不需要新增字段。

## 适用范围边界：低层构造函数

默认禁用保证覆盖产品配置（`protocol/mieru`）以及 SDK 产品入口（`apis/client`、`apis/server` 和 `protocol.Mux`）。

`pkg/protocol` 还导出低层 underlay 构造函数，尤其是 `NewPacketUnderlay`。它是 `Mux` 调用的实现积木（受上述检查约束）；其注释也说明它只由代理客户端使用。它不是 SDK 客户端 API，没有作为支持的产品入口被文档化或测试，在本仓库中也没有直接消费者。**直接调用它会绕过 Mux 的 opt-in，创建使用旧共享 nonce 包路径的 UDP 套接字。** 不要用它提供默认安全的 UDP，也不要认为直接调用受本保证覆盖。受支持的嵌入应使用 `apis/client` / `apis/server`，或在文档化 opt-in 下使用 `protocol.Mux`；后续清理应把这个原始构造函数改为未导出，或在新的 SDK 版本中要求显式 opt-in 参数。

## 显式启用不安全的旧协议

仅为过渡兼容，可在相关的 **Mieru 出站和入站** 上同时设置 `allow_insecure_legacy_udp: true`：

```json
{
  "outbounds": [
    {
      "type": "mieru",
      "tag": "mieru-out",
      "server": "example.com",
      "server_port": 8964,
      "username": "alice",
      "password": "password",
      "transport": "tcp",
      "allow_insecure_legacy_udp": true,
      "fallback": {
        "enabled": true,
        "transport": "udp",
        "server_port": 8964
      }
    }
  ]
}
```

对应入站若监听 UDP（`transport: "udp"` 或 `"both"`），也需要设置 `"allow_insecure_legacy_udp": true`。主传输和备用传输仍必须使用不同的单一传输，且 fallback 不能与 `transport: "both"` 或 `handshake_mode: "no_wait"` 组合。

**打开该开关会重新启用仍有已知密码学风险的旧版 Mieru UDP 传输。** 它不是安全的 UDP 协议，不建议用于敏感流量。仅应在迁移期间与尚未升级的对端通信时使用；设置该字段会记录警告。若双端尚未都协商到 SDK 中尚在推进的 payload nonce 处理，旧共享 nonce 路径仍然存在。

在 SDK 层，同一个显式开关是 `apis/client.ClientConfig` 或 `apis/server.ServerConfig` 的 `AllowInsecureLegacyPacketNonce`，协议层调用方可使用 `Mux.SetAllowInsecureLegacyPacketNonce(true)`。默认值为 `false`。

## 范围与兼容性

- **已完成：** 针对客户端主动拨号、服务端接受 UDP、自动 fallback、配置/endpoint 重载的默认禁用隔离。
- **尚未完成：** 新的安全 UDP 协议。默认禁用没有修复旧协议的密码学缺陷，只是把旧协议排除在默认路径之外；不要把默认行为描述为“UDP 已安全”或“UDP 协议已修复”。
- TCP 保持兼容，是受支持的默认传输；wire format 与 TCP 行为没有变化。
- `allow_insecure_legacy_udp` 是内核配置字段。生成的 `docs/schema.json` 已为 Mieru 出站和入站选项对象包含该字段；[`option/mieru.go`](../../option/mieru.go) 中的选项注释描述相同合同。

配置与集成上下文见 [`SUPPORTED-PROTOCOLS.md`](../SUPPORTED-PROTOCOLS.md)、[`FORK-CONFIGURATION.md`](../FORK-CONFIGURATION.md) 与 [`mieru-integration.md`](mieru-integration.md)。
