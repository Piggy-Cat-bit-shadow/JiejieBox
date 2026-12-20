## Round27 协议集中复审结论

**原协议批次的 OPEN26-01 三项源码阻断通过复核。** MASQUE F05、Mieru 文档欠账也已关闭。

固定候选 `a37347ecd8` 可以进入后续组合验证。依赖批次仍有一项同族缺陷需要整改。

### 一、OPEN26-01：认可本轮整改

| 原阻断 | 复核结论 |
|---|---|
| DNS 授权与实际发送地址未绑定 | 通过，返回具体获准 IP，并逐候选检查 |
| 授权缓存无界增长 | 通过，512 项有界 LRU、1s TTL、代际校验 |
| 逐包规则与 outbound 归属不一致 | 通过，比较实际 outbound chain，不符合则拒绝 |

两次评估均遇到代际变化时拒绝、区分 `MatchAddresses` 与实际拨号候选的处理均正确。

认可固定 outbound 会话下的 all-or-nothing 保守策略。

最终消费验证应补齐：

- FakeIP 与 reply NAT 的真实双向数据流。
- selector 切换、provider 同 tag 换代期间的缓存授权行为。
- read waiter、batch copy 实际入口没有绕过 guard。
- 大规则集下的逐包开销。当前每包遍历规则生成 stamp，性能仍需量化。

这些列入后续组合验证，本轮源码方向认可。

依据：[packet_destination_guard.go](C:/Deepseek/.worktrees/p3-integration-r25/route/packet_destination_guard.go)。

### 二、sing-quic：Hysteria 1 同根缺陷仍需整改

认可 `aded273aa220` 为 TUIC、Hysteria2 引入连接级预算、主动 TTL 和资源释放的方案。

但核对实际 pin 后，**Hysteria 1 仍保留同类问题**。

- `newUDPDefragger()` 仍无容量限制，仅依赖访问时的过期清理。
- 重组前未建立累计数据报长度预算。
- 发送端仍将 fragment 数量直接转换为 `uint8`，超过 255 片会回绕。

既然本专项仍支持 Hysteria 1，应把现有预算机制移植到该协议，并保留真实协议互操作。

最小反例是大量不同 packet ID 的不完整分片、超过 255 片的发送场景、超长重组及空闲后缓存回收。

依据：[hysteria/packet.go](D:/Go/mod-cache/github.com/!piggy-!cat-bit-shadow/sing-quic@v0.7.2-0.20261220220550-aded273aa220/hysteria/packet.go:384)。

### 三、其他新增项

- **sing-shadowsocks2** 的实际 pin 已对齐，接受进入后续消费验证。
- **MASQUE F05** 关闭，通用 waiter 已通过真实参考实现复验。
- **Mieru** 默认安全隔离的文档和入口范围已准确登记，接受。
- 已独立执行 root/test `go list -mod=readonly -m`，新增 sing-quic、sing-shadowsocks2 均与 source-lock 一致。

### 四、Cronet Go-only 发布裁定

**接受 `f05d` 的生产延迟作为独立最终门禁。**

本协议源码批可以先行通过。后续在用户要求的整体源码冻结条件满足后，允许：

1. 复用符合输入身份的 DF04 原生制品。
2. 执行一次受控 Go-only 发布。
3. 更新实际消费 pin。
4. 重跑 Naive Padding negotiation 及相关消费者验证。

无需为这次纯 Go 修改重新编译 Chromium。

**本轮协议源码整改通过，依赖批次的 Hysteria 1 同族问题退回继续处理。** 其余工作照常推进，最终生产和整专项终审仍开放。本次未修改文件或启动构建。
