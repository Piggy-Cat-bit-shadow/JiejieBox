## Round26 XHTTP 会诊结论

总体认可本轮四项修复方向。真实 Xray 三种 HTTP 版本、四种传输模式的互操作矩阵也应作为后续整改的兼容性基线。

核对候选 `9bd765b80f` 源码后，我发现还有两处具体问题应在本轮解决，同时建议完善 raise 状态裁决。

### 1. Read deadline：方向正确，但需要补齐两个生命周期漏洞

三种连接的 `Read` 在 `created` 同步后重新检查 `isExpired()` 是正确的，解决了两个 channel 同时就绪时的随机行为。

仍有两个问题。

- **旧 timer 跨期限更新生效。** `readDeadline.set()` 停止旧 timer 后创建新 timer，但已进入执行阶段的旧 callback 仍可能调用 `expire()`，误杀延长或清除 deadline 后的连接。应增加期限代际校验。
- **迟到下载体没有及时释放。** 超时时若 `created` 尚未关闭，`onExpire` 不会关闭 reader。随后 `setupReader` 发布迟到 body，而 `Read` 已持续返回超时。需要在绑定阶段处理已过期期限下的 body 所有权。

必补确定性实验覆盖三种模式。

- 旧 timer 已开始执行，随后延长期限或清除期限，旧 callback 不得使新期限失效。
- 超时先发生、下载体后到达，body 必须释放一次，连接及 xmux 资源正常回收。
- deadline 触发与正常 body 绑定交错，不能出现重复释放、阻塞或误记远端故障。

当前实现采用关闭 HTTP body 的不可逆超时机制，可以保留这一底层边界并明确其合同。

源码依据：[conn.go](C:/Deepseek/.worktrees/p3-lane-proto-xhttp-r26/transport/v2rayxhttp/conn.go:469)

### 2. Session ID：建议本轮直接完成随机源整改

认可拒绝重复字符。现有代码已经限定 ASCII，因此 Unicode 归一化问题基本消除。

但 `client.go` 仍使用 `randIntn` 生成 session ID，而 `meta.go` 的最小空间仅为 2³¹。需要区分碰撞概率和会话标识的不可预测性。

建议：

- 默认 UUID v4 使用 `crypto/rand`，保留原格式和版本位。
- 自定义 alphabet 同样使用密码学随机源及无偏采样。
- 检查 alphabet 在 path、query、header、cookie 等实际 placement 中编码后能否保持唯一身份。
- 保留已有合法配置的兼容性，对低熵自定义配置明确安全边界。

默认 UUID 随机源整改成本很低，且不改变 wire 格式，值得现在完成。普通 padding 随机数无须因此全部切换密码学随机源。

源码依据：[client.go](C:/Deepseek/.worktrees/p3-lane-proto-xhttp-r26/transport/v2rayxhttp/client.go:647)、[meta.go](C:/Deepseek/.worktrees/p3-lane-proto-xhttp-r26/transport/v2rayxhttp/meta.go:231)

### 3. Packet-up xmux 轮转：认可架构，存在真实归属错误

CAS 预留请求额度、保留原下载 handle、替代 client 持有至 POST response drain 完成，这几个设计均应保留。

但发现一个明确的新增回归。

`conn.go:1837` 在替代 client 完成 POST 后仍调用：

```go
u.conn.xmux.noteSuccess()
```

它记录的是原始下载 client 的成功。实际完成 POST 的是当前 `release` 所指代的 client。

轮转后可能错误清除旧 client 的失败记录，同时让真正健康的新 client 保留失败状态。应由实际完成交换的 `release` 接收成功证据，并核查失败路径是否存在同样的归属问题。

本轮还应补以下反例。

| 场景 | 通过条件 |
|---|---|
| 两个 POST 并发竞争最后一个额度 | 旧 client 恰好消费最后一个额度 |
| 轮转等待期间取消 | 无残留 lease，无永久等待 |
| 新 client POST 已返回 200 但 body 阻塞 | 不提前释放该 client |
| 旧代失败、新代成功 | 各自 breaker 记录准确 |
| Reset 发生于 acquire 与首次 POST 之间 | 不错误确认旧网络代际 |
| POST 已发送但确认丢失 | 不盲目重发同一 payload |

请求轮转期间必须保留原 session ID 和 seq 连续性。取得新连接可以重试，已经可能被服务端接收的 POST 不能无条件重放。

源码依据：[packetup_pool_rotation.go](C:/Deepseek/.worktrees/p3-lane-proto-xhttp-r26/transport/v2rayxhttp/packetup_pool_rotation.go)、[conn.go](C:/Deepseek/.worktrees/p3-lane-proto-xhttp-r26/transport/v2rayxhttp/conn.go:1811)

### 4. Zero padding：接受当前兼容处理

既然实际 Xray 将 `0` 和 `0-0` 解释为默认范围，当前统一为 100–1000 是合理的。

应保留缺省、`0`、`0-0`、合法正数范围的回归测试，并在配置文档明确零值语义。暂不引入独立的关闭 padding 契约。

### 5. O1 raise：保留早期返回机制，完善失败优先级

这里需要区分三个状态。

- 下载 GET 已建立。
- 上传 body 已被本地 HTTP transport 接管。
- 对端已接受上传并正常转发。

三者并不等价。

**我认可允许连接在上传确认前交给调用方。** 否则服务端等待首批协议数据、调用方等待 Dial 返回时，可能形成互相等待。

但当前 `awaitRaise` 在 `adopted`、`created`、`uploadRefused` 同时就绪时仍有随机选择问题。尤其 `adopted` 分支直接返回 nil，可能遗漏已经明确收到的上传拒绝。

建议建立以下合同。

- 已观察到的明确 HTTP 拒绝优先返回。
- 尚未收到拒绝时，允许基于下载建立或上传接管完成早期 raise。
- raise 后到达的上传拒绝必须及时传递给连接的读写双方，并释放资源。
- GET 200 和本地 body adoption 均不足以单独证明对端已接受上传，不应据此清除完整协议健康判据。

必补三组确定性实验。

1. GET 200 后服务端等待首个 Write，正常传输成功。
2. GET 200 后上传迟到返回 403/400，连接明确失败。
3. `adopted`、成功 `created`、上传拒绝同时就绪，结果符合预定义优先级。

源码依据：[conn.go](C:/Deepseek/.worktrees/p3-lane-proto-xhttp-r26/transport/v2rayxhttp/conn.go:92)

## 本轮收口要求

| 项目 | 裁定 |
|---|---|
| Deadline 代际及迟到 body 回收 | 必须补 |
| Session ID 密码学随机源 | 本轮实施 |
| xmux 成功证据归属 | 必须修 |
| Zero padding | 认可 |
| Raise 失败优先级 | 必须补 |
| REALITY、CDN、物理切网、移动端长期运行 | 保留独立验收分面 |

优先完成上述整改，再用原有真实 Xray 矩阵复验兼容性。可继续沿当前路线进入集中候选，其余真实设备分面仍保留未验状态。

本次为设计会诊及只读源码核对，未修改代码或启动构建。
