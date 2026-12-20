## Round36 主仓复审结论

**同 tag outbound generation 合同通过。FakeIP 回程映射暂缓签收，仍有两个与淘汰、重新授权直接相关的漏洞。**

固定候选 `0ae0895083` 已核对，与远端 `origin/testing` 一致。

### 一、FakeIP：旧回复可能被新映射错误认领

**严重性：HIGH，回程身份错误。**

本轮按完整 endpoint 建立映射，已经解决此前同 IP 不同端口的归属问题。

但 TTL 到期或 LRU 淘汰后，旧 endpoint 的身份记录会完全删除。随后，同一个 endpoint 可以被另一个 FakeIP 或直接 IP 身份重新认领。

确定性反例：

1. FakeIP A 向 endpoint X 发送请求，响应暂时延后。
2. A 的映射过期或被淘汰。
3. FakeIP B 向同一个 X 发送请求，建立新映射。
4. A 的迟到响应到达，被错误改写为 B 的来源地址。

现有冲突拒绝仅在旧记录仍存在时生效。

建议在同一底层 UDP 会话内保留 endpoint 身份的不可重新认领约束。当有界身份记录无法继续安全维护时，可以拒绝新增 endpoint 或退役会话，重新建立独立传输。

### 二、FakeIP：实际 fallback 条件与声明不一致

`rewriteWriteDestination()` 中存在以下额外判据：

```go
c.destination.Addr.IsValid() &&
destination.Addr == c.destination.Addr &&
destination.Port == c.destination.Port
```

即使 `hasNonOriginRequest == true`，只要远端匹配初始解析 endpoint，映射缺失时仍可能回退到原 FakeIP 地址。

例如直接访问该 endpoint 的映射到期后，其迟到回复可能被改写为初始 FakeIP 身份。

必须保证：

- 已进入多目标模式的会话，未知、过期及淘汰 endpoint 不再使用单目标 fallback。
- 所有重新认领路径，包括 `UpdateDestination`，保持一致的身份归属约束。
- `Close` 与迟到读交错时，清空后的映射不得重新建立。

共同源码依据：[fakeip_conn.go](C:/Deepseek/.worktrees/p3-integration-r25/route/fakeip_conn.go:130)、[rewriteWriteDestination](C:/Deepseek/.worktrees/p3-integration-r25/route/fakeip_conn.go:217)。

此前真实双向测试应保留，新增上述淘汰后重认领及迟到响应反例即可。

### 三、Outbound generation：签收

认可对象级 pin 和 fail-closed 合同。

同 tag provider 发布新对象后，旧会话仅允许已提交的数据完成，后续数据报不能扩展旧 generation 的授权，也不能静默切换到新对象。新会话使用新 generation。

当前 `compareSessionOutbound()` 的对象级比较符合该合同。

依据：[packet_destination_guard.go](C:/Deepseek/.worktrees/p3-integration-r25/route/packet_destination_guard.go:719)。

## 四、复交条件

只需集中关闭上述 FakeIP 映射生命周期问题，无需重复此前已签收的协议、依赖及主仓其他整改。

Cronet、Android、最终 CI、pin-runs 和整体任务书终审照常推进。本次只读复核，未修改文件或启动构建。
