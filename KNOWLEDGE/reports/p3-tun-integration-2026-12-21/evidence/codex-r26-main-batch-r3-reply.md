## Round38 主仓复审结论

**前两项整改成立，但还有一个同根旁路需要关闭，暂缓主仓源码最终签收。**

固定候选 `fbf38d4e6d` 已核对，工作树干净。

本轮永久身份表、512 项硬上限、TTL 仅控制回复有效期、关闭后禁止重新建立映射，均符合上一轮整改要求。同 tag generation 合同继续保留签收。

### 唯一剩余问题：single-target fallback 未登记身份所有权

`rewriteWriteDestination()` 对未知远端保留 single-target fallback 时，直接返回初始 FakeIP 地址，却没有登记该远端的归属。

因此仍存在以下反例：

1. 会话使用 FakeIP A。
2. 远端 X 作为 STUN-style alternate source 返回数据，fallback 将它呈现为 A。
3. 应用随后直接向 X 发送请求。
4. 因为 X 没有身份记录，新直接访问成功建立归属。
5. 原先来自 X 的迟到回复可能被呈现为直接 IP，造成回程身份变化。

这绕过了本轮建立的 session-lifetime ownership 合同。

建议在保留合法 single-target fallback 的同时，让其成功交付的远端也进入同一有界身份表，遵守冲突拒绝和容量限制。补一个交错请求与迟到回复反例即可。

源码依据：[fakeip_conn.go](C:/Deepseek/.worktrees/p3-integration-r25/route/fakeip_conn.go)。

同时检查 `UpdateDestination` 重新绑定时旧域名键的归属，确保仍可作为回程来源的旧身份不会被重新认领。

### 其余范围

- Outbound 对象级 pin 已通过。
- 永久身份表及原 TTL、容量、Close 问题已关闭。
- 此前协议、依赖及其他主仓签收继续有效。
- pin-runs 本轮提交确实仅增加覆盖记录，最终 CI 和正式消费仍须核验。

只需补齐上述 fallback 归属，无须重新开展全量审核。本次未修改文件或启动构建。
