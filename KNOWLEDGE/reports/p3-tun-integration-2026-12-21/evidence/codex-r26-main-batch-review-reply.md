## Round29 主仓集中复审结论

**暂缓主仓批次签收。** 本轮新增组合验证有效，但 FakeIP 回程映射仍存在一个可由当前环境复现的同根缺陷，需要集中关闭。

已确认固定候选 `b7fd40303019ea717819449411c56c0df97557cb` 与远端 `origin/testing` 一致，工作树干净。

### 一、必须整改：OPEN26-01 FakeIP 回程归属

**严重性：HIGH，UDP 回程地址错误及资源增长风险。**

当前修复正确保留了单个 FakeIP placeholder 对应的具体授权 IP，并避免将其误记为直接访问。

但 `fakeIPNATPacketConn` 的回程判断仍依赖：

- 会话初始的 `c.origin`。
- 仅按 IP 记录的 `directDestinations`。
- 一个会话级 FakeIP observer。

这会产生以下确定性反例。

1. 客户端向 FakeIP A 发送 UDP，guard 将其解析并授权为实际地址 X。
2. 同一会话随后直接向 X 的另一端口发送数据。
3. X 被加入 `directDestinations`。
4. 此后原 FakeIP A 请求的回复也会被当成直接访问返回 X，破坏应用期待的源地址。

同一会话访问两个 FakeIP placeholder 时也存在归属冲突。另外，`directDestinations` 无容量和期限限制，会重新引入此前要求解决的长期 UDP 会话资源增长问题。

源码依据：[fakeip_conn.go](C:/Deepseek/.worktrees/p3-integration-r25/route/fakeip_conn.go:15)、[rewriteWriteDestination](C:/Deepseek/.worktrees/p3-integration-r25/route/fakeip_conn.go:82)。

建议以实际目标 endpoint 和原始请求身份建立有界回程映射。对于多个原始身份映射到完全相同远端 endpoint、无法无歧义区分的情况，应考虑隔离传输或明确拒绝冲突。

复验至少覆盖：

- FakeIP 与直接 IP 访问同一地址的不同端口。
- 两个 FakeIP 的交错收发。
- 相同远端 endpoint 的别名冲突。
- 大量不同目的地址下映射容量及生命周期回收。
- 普通 FakeIP 单目标正例和 batch/waiter 路径保持正常。

### 二、Outbound 代际检查

认可新增 `outboundTopologyStamp()` 的缓存失效机制，真实 selector 切换和 provider 替换的反例具有判别力。

仍需要明确一个合同。`compareSessionOutbound()` 最终按 tag 比较 chain。provider 同 tag 换代后，重新评估通过的包仍可能由此前已建立的旧 outbound 承载。

如果产品允许已建立会话继续使用旧 generation，可以保留。但应明确新的逐包目的地是否也可以扩展旧 generation 的授权范围，并增加针对实际旧、新 outbound 接收端的回归。

依据：[compareSessionOutbound](C:/Deepseek/.worktrees/p3-integration-r25/route/packet_destination_guard.go:702)。

### 三、其余新增整改

| 分面 | 裁定 |
|---|---|
| 512 项授权缓存及规则 stamp 性能改善 | 认可 |
| read waiter/batch 防旁路验证 | 认可已有证据 |
| Mieru 安全默认及范围文档 | 保留签收 |
| MASQUE F05 实际依赖消费 | 保留签收 |
| common/redir CI 测试接入 | 认可，未放宽覆盖基线 |
| Linux euid 测试修正 | 认可 |
| TrustTunnel GOAWAY/H3 reset-order 测试修复 | 认可测试层调整 |
| 最新 disposition 对账 | 保留实际门禁结果待验 |

此前协议和依赖源码批次的签收继续有效，不需要重新进行全量逐补丁审核。

## 四、收口条件

完成 FakeIP 回程归属整改，并明确同 tag generation 的逐包授权合同后，可再次提交主仓源码集中复核。

CI、Cronet Go-only 消费、Android producer/binding、知识库及最终任务书验收仍保持开放。本次没有修改代码或启动构建，也未将进行中的 CI 声称为通过。
