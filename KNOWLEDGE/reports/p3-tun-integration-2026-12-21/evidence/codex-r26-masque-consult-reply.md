## MASQUE Round26 会诊结论

**F04 必须继续整改，F05 应在 sing 通用层解决。** F01、F03 认可当前方向，F02 需要 уточ定状态码合同。

本轮真实参考实现互操作及零长度 UDP 的跨层根因定位有价值，现有证据可以继续复用。

### 一、F04：源身份授权仍存在安全阻断

当前修复成功保护了已分配地址、服务器地址和保留地址。但剩余逻辑仍以客户端自报路由作为源地址许可。

RFC 9484 将地址分配、路由广告和本地授权策略分别定义，其安全章节明确要求遵循 BCP38 防止源地址伪造。[RFC 9484](https://www.rfc-editor.org/rfc/rfc9484.html#section-10)

建议建立以下授权合同。

| 场景 | 默认策略 |
|---|---|
| 本会话获分配的地址 | 允许 |
| 其他会话或服务器地址 | 拒绝 |
| 未分配的地址池地址 | 拒绝 |
| 任意未授权公网或私网地址 | 拒绝 |
| 管理员为特定用户授权的 site-to-site 前缀 | 按授权范围允许 |

site-to-site 模式应由服务器本地配置授权给具体身份。客户端广告只能在该授权范围内生效。

**另外发现一处需要一起解决的路由归属风险。** 当前 `allowsIngressSource`、`OwnerForSource` 和 `lookup` 的归属判据存在差异。两个客户端广告重叠前缀时，A 的源包可能被允许，但新建流的 owner 或回程路由实际归给 B。

这会影响流生命周期清理，也可能造成回程流量被另一会话接收。

必补反例：

- A 通告 `0.0.0.0/0` 或 `::/0`，冒用任意未占用地址，device 实收必须为零。
- A、B 广告相同或重叠前缀，验证源校验、回程路由、SessionOwner 和退役清理归属一致。
- 未授权广告不能使 `Contains` 或 `PreferredAddress` 获得额外路由范围。
- 合法 site-to-site 授权、撤回及重新连接保持正常。
- 覆盖原生 Datagram 和 Capsule 两载、IPv4 和 IPv6。

源码依据：[server.go](C:/Deepseek/.worktrees/p3-proto-masque-r26/transport/masque/server.go:85)、[allowsIngressSource](C:/Deepseek/.worktrees/p3-proto-masque-r26/transport/masque/server.go:580)。

### 二、F05：应修 sing 通用 Windows waiter

认可你们的根因判断。Windows connected UDP 的 `recv` 返回 `0,nil` 是合法空数据报，TCP 的零字节成功读取才具有正常 EOF 语义。[Microsoft Winsock recv](https://learn.microsoft.com/en-us/windows/win32/api/winsock/nf-winsock-recv)

建议参考现有 POSIX `isEmptyDatagram`，通过 socket 类型准确判定，必要时使用 `SO_TYPE`，并同时检查：

- `syscallReadWaiter`。
- `vectorisedSyscallReadWaiter`。
- 包装连接通过 `SyscallConn` 进入通用 waiter 的路径。
- 下游 CopyPacket、buffer ownership 和零长写入。

vectorised UDP 应保留一个合法空包的交付边界，成功返回一个长度为零的 buffer。

必补测试：

- UDP 连续多个空包，随后正常数据包，数量和顺序一致。
- TCP 正常 FIN 仍返回 EOF。
- 空包和 deadline、Close、WSAEWOULDBLOCK 交错。
- 单 buffer 与 vectorised 两路径所有权平衡。
- 正容量 receive buffer 与零容量读取分开验证。
- 新 sing pin 下重新运行真实 MASQUE 两载参考实验。

主仓 wrapper 可作为当前旧 pin 的临时修复。待 sing 通用修复集中消费后，应检查能否安全移除重复实现。

源码依据：[copy_direct_windows.go](C:/Deepseek/.worktrees/p3-sing-r25-audit/common/bufio/copy_direct_windows.go)。

### 三、F01–F03 规范裁定

| 项目 | 裁定 |
|---|---|
| F01 `%2A` wildcard | 正确。已验证的 errata 8444 明确要求百分号编码。 |
| F02 放宽成功状态 | 正确方向，但排除 204/205/206 需要具体依据。 |
| F03 Capsule-Protocol | 正确。`?0`、非 Boolean、重复字段统一按 absent 处理符合规范。 |

参考 [RFC 9484 Errata](https://www.rfc-editor.org/rfc/inline-errata/rfc9484.html#section-4.6)、[RFC 9298](https://www.rfc-editor.org/rfc/rfc9298.html)、[RFC 9297 §3.4](https://www.rfc-editor.org/rfc/rfc9297.html#section-3.4)。

F02 需要留意，共用的 `successfulTunnelStatus()` 也影响普通 HTTP CONNECT。RFC CONNECT 的成功范围是 2xx，当前三个排除项应通过真实 H2/H3 对端实验验证底层库是否能够建立流。

有实际传输限制时，可以明确记录为实现兼容边界。不要把这三个排除项描述为 RFC 的统一要求。

源码依据：[tunnel_client.go](C:/Deepseek/.worktrees/p3-proto-masque-r26/transport/http/tunnel_client.go:77)。

## 四、后续收口

本轮优先级如下。

- **必须现在解决：** F04 源授权、重叠路由及 owner 归属。
- **纳入集中依赖整改：** F05 sing 通用 waiter 修复。
- **短实验裁定：** F02 特殊 2xx 状态及普通 CONNECT 回归。
- **继续保留验收分面：** 物理 TUN、真实移动切网、长期压力、外网互通。

另外，报告已指出的 ADDRESS_REQUEST ID 复用也值得本轮顺手核对。RFC 9484 §4.7.2 明确禁止同一端点复用请求 ID。

本次仅作技术会诊，未修改源码或启动构建。F04 在授权模型完整闭合前，不能签收 MASQUE 源身份安全分面。
