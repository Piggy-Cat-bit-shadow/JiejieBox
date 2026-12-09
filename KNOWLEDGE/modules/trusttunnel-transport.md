# TrustTunnel 传输（transport/trusttunnel）

会话代际与流槽位生命周期：截断/丢响应后的归还、排空的可观察性。

## Scope

TrustTunnel 是自定义传输：客户端与服务端之间维持会话（session），每个 CONNECT 占用一条流（stream）槽位。
这一模块要回答两个问题：

1. **半途失败的流，槽位由谁归还、归还几次**（F12 截断上传 / F10 大 body 丢响应）；
2. **会话代际退休时，"排空"是可观察的过程，还是只看到最终归零**（H3-08）。

## 结构（当前设计）

| 文件 | 作用 |
| --- | --- |
| `client.go`（82.6 KB） | 主体：会话建立、流槽位计数（`session.streams`）、`drainIfUnused`、`noteRetired`、`rawStream` 的 `wrapError` 字段 |
| `client_http2.go` / `client_quic.go` | 两条载体的客户端侧；HTTP/2 装 `baderror.WrapH2` 作为 `wrapError` |
| `service*.go` | 服务端侧（HTTP/2、QUIC、UDP 与其限额） |
| `errors.go` / `failure_facts.go` | 错误分类与失败事实记录 |
| `wire.go` | 线格式 |

## 硬性不变量

1. **流槽位恰好归还一次。** 建立时 `streams.Add(1)`，销毁路径 `streams.Add(-1)`；读取或写入半途失败时，
   归还必须发生在**调用方关闭**的那条路径上——不是"失败即归还"，也不是"归还两次"。
   槽位漏归还的表现是：连接对象看起来已关，会话却永远等不到 `drainIfUnused`。
2. **退休是「摘除复用 → 排空 → 关闭」三步，不是「没在用流才退休」。**
   `detachLocked`（`client.go:844`）在持锁时**立即**把 `c.session` 置空、置 `retiring = true`、
   并界 `noteRetired()` 记账——**不等待**任何流。之后的新 CONNECT 已找不到它；已建立的流继续跑，
   每条流关闭都调 `drainIfUnused()`，直到最后一条归还时 `streams.Load() == 0` 才由 `drainOnce` 关闭会话。
   所以：摘除（不再接新活）发生在第一时间，关闭发生在最后一条流之后；H3-08 观察到的正数
   `Draining` 就是**带活流的退休态**，不是「还没开始退休」。受伤流不因退休而被切：已建立的连接跑完才收。
3. **排空必须可观察。** 只断言"最终 `Draining == 0`"会把"从未排水"也判成通过；必须观察到 `Draining > 0`
   的中间状态。
4. **错误必须经过生产的包装函数。** `rawStream` 的 `wrapError` 字段（`client.go`）在生产里是 `baderror.WrapH2`（HTTP/2 路径），
   它不是"包一层"那么简单，而是**选择性**改写（见下）。

## 生产包装的真实行为（实测）

`baderror.WrapH2`：

| 输入 | 结果 |
| --- | --- |
| 不含下列标记的原始错误（如流重置） | **原样返回** |
| `io.ErrUnexpectedEOF` | 变成 `io.EOF` |
| `stream error:` / `connection error:` / `http2: server sent GOAWAY` | 一个保留 cause 的包装类型（`baderror` 内部，位于 sing 模块，不在本仓）（`baderror` 内部，位于 sing 模块，不在本仓） |

因此"错误被包装"这句话对前者**不成立**；用恒等夹具（`wrapError: func(err error) error { return err }`）
写的用例，只能证明槽位归还，证明不了调用方看到的是什么。

## 已验证的判别方式

| 不变量 | 用例 | 判别力 |
| --- | --- | --- |
| 截断上传后槽位归还 | `TestATruncatedUploadSurfacesAndReturnsItsSlot` | 去掉 `streams.Add(-1)` → 红 |
| 丢响应后槽位归还 | `TestALostResponseSurfacesAndReturnsItsSlot` | 同上 |
| 调用方看到的是生产包装结果 | `TestTheProductionWrapperIsWhatTheCallerSees` | 两个子用例分别钉住"原样透传"与"`ErrUnexpectedEOF` → `EOF`" |
| 排空过程可观察 | `TestGenerationsDrainUnderConcurrentDemands` | 去掉 `noteRetired` → h2/h3 两行都红；去掉 `drainIfUnused` → 也红 |

## 已知限制与记录点（不要写成"已关闭"）

- **"wrapped error"只对第 3 类成立。** 验收声明若写"错误被包装"，必须限定为"经 `baderror.WrapH2` 处理"，
  而不是"一定包了一层"。
- **`Draining` 是计数器而非布尔。** 断言 `> 0` 与断言 `== 0` 覆盖不同阶段；只留后者等于没测排空。

## 被证伪的写法（AI 易犯）

| 写法 | 为什么错 |
| --- | --- |
| 只断言最终 `Draining == 0` | 从未排水也满足，假绿（本轮实际发生过） |
| 用恒等 `wrapError` 夹具断言"错误被包装" | 夹具恒等时"包装"这一半根本没被覆盖，本轮实际发生过 |
| 把 `streams.Load() > 0` 当作"还有人在用"之外的含义 | 它是槽位数；`> 0` 同时可能表示归还未发生（泄漏），两种含义必须靠用例区分 |
| 认为 `io.ErrUnexpectedEOF` 会原样到达调用方 | 生产包装把它改写成 `io.EOF` |

## 验证

```bash
go test -tags "with_trusttunnel,with_quic" ./transport/trusttunnel/
```

`with_quic` 必带，否则 QUIC 载体相关用例被编译排除。

## Provenance

- `a982d3e20`（H3-08：运行中采样 `observedDraining`；同时含 fakeip 修正与 Cordone 用例改造）
- `375800c5f`（F12/F10：新增生产包装用例，钉住 `baderror.WrapH2` 的选择性行为）

## Follow-up

- D4（窗口到期并发探测是否单飞）不在本包：它属 Naive/Cronet 的 native 路径，需带 native 的宿主取证。
- 若将来把 `wrapError` 换成别的包装，`TestTheProductionWrapperIsWhatTheCallerSees` 必须同步改，否则它会
  继续"通过"一个已不存在的映射。

## Evidence level

- `VERIFIED_SOURCE`：会话与流槽位、`detachLocked` → `drainIfUnused` 的退休路径、包装函数起点，逐段读过。
- `VERIFIED_UNIT`：H3-08 与 `TestGenerationsDrainUnderConcurrentDemands`。
- `UNVERIFIED`：真实跨海 QUIC 失效下的退休时序；本模块不声称线上复现。
