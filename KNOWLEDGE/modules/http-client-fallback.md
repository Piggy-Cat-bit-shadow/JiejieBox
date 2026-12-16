# HTTP 客户端回退（HTTP client fallback）

`common/httpclient`：H3→H2→HTTP/1.1 的选择与回退、Cordone、`Close` 之后不得再开 TCP 腿。

## 0.1.64 增量：关闭闸门与恰好一次 body 释放（2026-12-16）

固定证据：主仓 `a028b82f1`、`c587befc4`、`54fe4594a`。下方 0.1.45 及以前关于 `!sent`
bounded race 的记录只适用于其固定目标；本节记录 v0.1.64 新增的关闭/所有权边界，不重写旧段。

- **H3→H2 choke 点释放未读 body**：`http3_transport.go` 的 `h2FallbackRoundTrip` 在
  `closed` 分支调用 `closeRequestBody(request)`，覆盖此前“调用方检查后 Close 落到 choke 点”
  窗口内未被任何 transport 读取的请求体（`a028b82f1`）。
- **HTTP/2 fallback 停止接单**：`http2FallbackTransport.Close` 只置原子 `closed` 并关闭空闲连接，
  不持锁等待 TCP/TLS；`roundTrip` 在入口、H1 fallback 分支和降级入口重新检查关闭；新增
  `closeAwareDialer` 拒绝关闭后的新拨号（`54fe4594a`）。
- **未交接 body 恰好一次 Close**：`closeOnceRequestBody` 让 fallback 自身错误路径与
  `http2.Transport` 的错误路径对底层 body 至多一次释放；关闭/降级/重建路径不再出现双重 Close
  （`54fe4594a`）。测试：
  `TestHTTP2FallbackClosedTransportDoesNotDialAndReleasesBody`、
  `TestHTTP2FallbackDoesNotDowngradeAfterClose`。
- **证据级别**：本地 `go test -tags "$(cat release/DEFAULT_BUILD_TAGS_OTHERS)" ./common/httpclient/`
  与 `-race`、无 `with_quic` 构建均通过；没有真实网络并发关闭/Cordone 设备验证。**未闭合边界**
  （独立复验已记录，不写成已修复）：H3 `RoundTrip` 的非 HTTPS/HTTP1 早退分支仍直接进入 fallback；
  H2 子 transport 的“检查后到分发”极窄窗口仍在；`cloneRequestForRetry` 的 `GetBody` 失败路径
  未释放原始 body；H3 race 的 H2→H1 降级存在既有 body 遗漏。这些属于回归项而非 v0.1.64 宣称的
  关闭屏障已覆盖范围。

## Scope

`common/httpclient` 是 HTTP 系 outbound 共用的客户端构造层：它按配置在 HTTP/1.1、HTTP/2、HTTP/3 之间选择，
并在 HTTP/3 不可用时回退。这一模块要回答的问题是：**回退过程中每一条 TCP 腿是谁开的、什么时候必须不再开**。

`transport/http`、`protocol/naive` 与 trusttunnel 都从这里拿 transport；因此这里的关闭语义一旦漏一条路径，
会在多个协议上同时表现为"关掉之后还在建连"。

## 结构（当前设计）

| 文件 | 作用 |
| --- | --- |
| `client.go` | 对外入口 `NewTransport` 与内部 `newTransport`：按选项选择具体 transport |
| `http3_transport.go` | `http3FallbackTransport`（H3 主体，含 fallback 分支）、`errTransportClosed` |
| `http2_fallback_transport.go` | `http2FallbackTransport` 与 `errHTTP2Fallback`；HTTP/1.1 兜底与按 authority 的标记 |
| `http1_transport.go` / `http2_transport.go` | 单协议 transport |
| `managed_transport.go` / `manager.go` | 生命周期与复用 |
| `transport_capability.go` / `transport_requirement.go` | 能力与需求判定（决定是否允许 H3） |
| `h3_backoff.go` / `h3_identity.go` / `h3_graceful*.go` / `http3_request_rejected.go` | 退避、身份、优雅关闭与"对端明确未处理"的判定 |

## 硬性不变量

1. **`Close` 之后不得再开任何新腿。** 这条要在**每条**路径上成立，而不只在入口：
   早退分支（非 HTTPS / 只允许 HTTP1）、Cordone body、retry 入口、以及最后收紧的 choke 点。
   任何一处漏掉，都会出现"日志说关了、连接还在建"。
2. **槽位/连接句柄恰好释放一次。** 与 F12/F10 同一类不变量：失败路径不得让连接对象看起来已关而实际仍在。
3. **`Close` 要连带关掉 fallback。** `http2FallbackTransport` 由 `http3FallbackTransport` 持有，
   `Close()` 通过 `io.Closer` 一并关闭，否则 H3 关了、H1 还在。
4. **H1 标记是有时限的。** `http2_fallback_transport.go` 的 `h2FallbackRetryInterval`（10 分钟）决定
   "某 authority 曾被判定为 HTTP/1.1-only"的记住时长；`isH2Fallback` 到期即删，同时把 map 限界。
   没有这一条，一次坏节点会让该 authority 永远走 H1。

## 已验证的判别方式

| 不变量 | 用例 | 去掉守卫会怎样 |
| --- | --- | --- |
| 关闭后不花 TCP 腿 | `TestClosingTheTransportDoesNotSpendATCPLeg`（生产装置：双服务端 + UDP 黑洞 + 2s 回退延迟） | 红 |
| Cordone 之后不再拨号 | `TestACordonedAuthorityDoesNotDialAfterClose`（直接调 `roundTripHTTP3`，不经 `RoundTrip`） | 红 |
| choke 点单独成立 | `TestTheFallbackChokePointRefusesAfterClose` | 红 |
| H1 标记到期 | `TestHTTP2FallbackMarkingExpires` | 红（标记永不过期） |
| authority 隔离 | `TestHTTP2FallbackAuthorityIsolation` | 红（一个坏节点污染别处） |

## 已知限制与记录点（不要写成"已关闭"）

- **`!sent` 窄窗口是"已记录的 bounded race"。** 请求尚未写出时关闭与之竞争，存在一个有界窗口；
  源码注释里标明 `KNOWN, RECORDED BOUNDED RACE`。措辞只能是"已记录"，不能写"已修复"。
- **Cordone 用例是"双层行为用例"。** 只去掉 choke 守卫仍会通过（调用方守卫兜住），只去掉调用方守卫也通过
  （choke 兜住），**两层都去掉才红**。任何"去掉 choke 守卫该用例就会红"的说法都是错的。
- **早退分支的守卫靠检查 + `closeRequestBody`**；它的用例与 choke 用例覆盖不同的入口，不能相互替代。

## 被证伪的写法（AI 易犯）

| 写法 | 为什么错 |
| --- | --- |
| 只在 `RoundTrip` 入口判 `closed` | 内部还有 early branch、fallback、retry 三个入口，测试直接调用内层函数即可绕过 |
| 在 cordone 路径只关 body、不判 `closed` | Cordone body 本身就是一条新腿 |
| 把"关闭后不再建连"写成"关闭后不再返回成功" | 前者是不变量，后者只是症状；后者可通过时前者仍可能被违反 |
| 用 `RoundTrip` 写 cordone 用例 | 会先被入口守卫挡住，测不到 cordone 路径本身（本会话曾因此得到假绿） |

## 验证

```bash
go test -tags "with_quic,with_trusttunnel" ./common/httpclient/
```

`with_quic` 是必须的：不带它，H3 相关用例会被编译排除，看起来"全绿"其实没跑。这一点在门禁上也补过
（`verify.yml` 的 with_quic 步骤加入 `./common/httpclient`）。

## Provenance

- `d37dfe427`（R1-02 第二轮：关闭后拒绝每条 H2 腿，并连带关闭 fallback）
- `871e363d7`（第三轮：补早退分支、Cordone body、retry 入口；删掉两条证明不了东西的用例）
- `a982d3e20`（Cordone 用例改为直调内层、choke 用例补上；同时含 fakeip 修正）
- `4f3f5ac62`（把 `./common/httpclient` 纳入 `with_quic` 门禁）

## Follow-up

- 若将来引入"关闭后可重启"的语义，需要重新定义 `errTransportClosed` 的边界，并同步 `!sent` 窗口的记录。
- D4（窗口到期并发探测是否单飞）不在此模块：它属 Naive/Cronet 的 native 路径，待带 native 的宿主取证。

## Evidence level

- `VERIFIED_SOURCE`：回退判别、关闭语义与池化缓存处理逐段读过源码并标了行号。
- `VERIFIED_UNIT`：H3-08、U10、F12·F10 的夹具（见下表"取消即失败"列），本地 `go test` 实跑。
- `INFERRED`：`!sent` 与取消之间的 **bounded race** ——已记录、未关闭，不当作已修复。
- `UNVERIFIED`：真实网络下的竞态序列与 Cordone 两层行为的实测。
