# M-03：DNS multiplexer 单查询超时 vs 共享连接退役（候选，待独立复验）

**任务：** `JJB-0.1.71-FUSION-20261226`　**验收键：** M-03 / DBG-06　**状态：** `READY_FOR_REVIEW`
**执行：** DSH 主窗口 `lead`　**本地候选：** JieJieBox `ccd7f6526616b86ca446b6f46f52b12017470fb9`（基于 M-07 候选 `a92881a27051ead0c6fa4514925bce6f58e6e625`；本地/远端未推 testing，等源码签收）

## 1. 先回答“机制是否真的执行”：两条 DNS 路径要分开

- **生产 dispatch 只有 serial 路径：** `dns/transport/multiplexer.go` 的 `dispatch` 末尾无条件 `go m.exchangeSingle(...)`；`exchangeAsync`（shared 连接实现）当前没有生产调用者。源码注释（`Currently unreachable`）与全仓 `rg`（`exchangeAsync(` 仅定义处）一致。fork 已删除 pipelining capability probe，不再在未告知 resolver 的情况下发送额外查询（见 serial_lifecycle tests `TestReuseProbeDoesNotLeakUnauthorisedQueries`、`TestStrictFamilyStrategyIsNotBypassedByProbe`）。
- **serial 生产路径的隔离是结构性的：** `ConnPoolOrdered` 同时最多一个 connection checkout 给一个 exchange；`exchangeSingle` 用 `context.AfterFunc` 中断自己的唯一 socket，超时后 invalidate 自己的连接；下一次查询 fresh dial。不存在同一 socket 上两个未决 query 的生产场景。原有 `TestMultiplexerTimeoutInvalidatesConn`、`TestMultiplexerSlowQueryDoesNotPoisonThePool`（及全量 serial 回归）继续 PASS。
- **仍有真实的共享连接 owner 问题需要修：**
  1. `queryMultiplexer.exchangeAsync` 虽当前无生产调用，但仍在同一构建/同一包里（非 build tag），`completeContextDone` 在 DeadlineExceeded 且 readEpoch 未增时 `Invalidate` 整个共享连接；`removeConn` 取消 sharedCtx 会让**所有 sibling**收到错误。上游 `1208f08ec354` 只换成 `Release(conn,!stalled)`；本 Fork `ConnPool.Release(conn,false)` 在 `sharedUsers>1` 时仍立刻 remove+Close，直接搬运会误杀活 sibling。这个潜在缺陷不能靠删掉测试/假装不存在处理。
  2. `ConnPoolSingle` 仍被生产 **QUIC DNS（DoQ/H3）** 使用（`dns/transport/quic/quic.go` 的 `connection`），多个 `Exchange` 共享一个 QUIC 连接（`sharedUsers` 计数）。旧 `Release` 在 `reuse=false` 或 `keepIdle=false` 时、即使 `sharedUsers>0` 也 remove+Close：当 `route` 的资源回收路径调用 `SetKeepIdleConnections(false)` 时，第一个完成的查询可能关闭仍在被 sibling 使用的 DoQ connection。**这是可达的生产语义缺陷**，已用旧候选反例复现（见 §3 keep-idle test）。
- 上游删除默认 idle timeout 的候选 `e996c9b79f6a` **不采纳**：保留 Fork 明确的 `keepIdle`/idle 策略；本次只修 lease/retirement 顺序，不删默认保活、不改变超时数值/产品语义。

## 2. 实现（dns/transport，2 个生产文件 + 1 个测试文件）

### `dns/transport/conn_pool.go`
- `connPoolState` 增加 `sharedRetiring bool` / `sharedRetireCause error`：表示“请求物理退役，但不得抢在仍有 lease 的持有者之前 Close”。
- 重构 `ConnPool.Release` 的 `ConnPoolSingle` 分支（行为仅在 shared 连接且 retire 时变化）：
  - 若 `!IsAlive(conn)`：保持原有立即 remove+Close（死连接不存在可保护的 sibling）。
  - 否则计算 `retire := !reuse || !keepIdle || sharedRetiring`（保留 `keepIdle` 策略本身）；记 `sharedRetiring` 和 cause；**只减一个 `sharedUsers` lease**；仅当 `sharedRetiring && sharedUsers==0 && sharedWaiters==0` 时 `removeConn` 并在锁外 `Close`/cancel sharedCtx。
  - 普通 `Release(conn,true)` 且 keepIdle 正常时只减 lease，不关闭空闲 shared conn（与旧一致；由 CloseIdle/Reset/Close 管理）。
  - `ConnPoolOrdered` 分支原逻辑未改（serial 生产路径不受影响）。
- 新内部方法 `retireSharedWhenIdle(conn,cause)`：只给当前 shared conn 记退役请求，不取消 sharedCtx、不关闭任何在途 sibling。
- 新内部方法 `resumeShared(conn)`：socket 有成功读进展后撤回退役请求。
- `removeConn` 重置上述两个新字段；generation Reset/Close 仍通过新 state/closeState 工作。

### `dns/transport/multiplexer.go`
- `completeContextDone`：DeadlineExceeded 且 `readEpoch` 未变时先 `retireSharedWhenIdle` 记请求，然后**统一** `Release(pending.conn,true)`（仅释放本查询一个 lease），再 callback 本查询 `DeadlineExceeded`；不再 `Invalidate` 整条 shared conn。非超时/cancel 与 upstream 相同仍走 Release true。
- `recvLoop`：成功 `readNext` 后 `readEpoch.Add(1)`，随后 `resumeShared(conn)` 撤回可能挂起的退役请求；已移除查询的迟到 reply 仍由 `complete` 的 `take` 丢弃，不串到新 query；剩余 holder 的后续 reply 继续正常带 transaction Id/question 校验。
- 只有最后一个 holder 的 Release 才真正物理 Close；若有 waiters 则等 waiters 收集/释放后再关，不会在持有时关闭。

## 3. 负控 / 正例结果（日志本地 `C:\Deepseek\.codex-collab\0.1.71-upstream-fusion-evidence\m03\`）

| 判据 | 候选 | 结果 |
| --- | --- | --- |
| 旧候选负控（红） | 基线 `a92881a270` 的旧 dns 代码 + 新 `m03_multiplexer_lease_test.go`：`go test -mod=readonly ./dns/transport -run TestM03 -count=1 -v -timeout 120s` | **exit1，4 FAIL / 1 PASS**（见 `NEGATIVE-CONTROL-baseline.log`）：`TestM03ShortTimeoutKeepsSlowSiblingAlive` sibling 被 timeout 的 DeadlineExceeded 污染；`LastHolder...` 首 timeout 即 Close 且仍有 1 holder；`LateReply...` 立即 Close；`SharedKeepIdleFalse...` 第一 release 就 Close 仍有 sibling lease。`TestM03CancelKeepsSiblingAndSocket` 正常取消正控在旧/新均 PASS |
| 修后 M-03（绿） | 候选 `ccd7f65266`，同上 | **exit0，5/5 PASS**（`FIXED-M03.log`）：短 deadline 只结束本 query，慢 sibling 后收到自己的 reply；sibling 保持期间 Close=0；最后 holder timeout 后 Close=1 且池/query table 清空、后续 query fresh dial 成功；迟到 reply 不污染、socket 可复用；取消保留 sibling；keepIdle=false 下第一次 release 不关闭共享 socket、最后 release 才关一次 |
| 全部 DNS transport 回归 | `go test -mod=readonly ./dns/transport/... -count=1 -timeout 300s`（GOMODCACHE=D:\Go\mod-cache） | **exit0**：dns/transport、dhcp、fakeip、group、hosts、local/systemconfig、quic 等全 PASS；`DNS-TRANSPORT-ALL.log` |
| 静态 | `go vet ./dns/transport/...`；`git diff --check` | exit0 / 无输出；`VET.log` |
| 生产入口事实 | `rg exchangeAsync(` 唯一命中定义；`dispatch` 只 `go m.exchangeSingle`；`ConnPoolSingle` 生产在 `dns/transport/quic/quic.go` | 已记录；没有把 unreachable 的 shared multiplexer 测试冒充生产活动路径。改动的共享池 lease 语义对活动 DoQ 路径适用，QUIC 全包回归 PASS |

**未验证/环境差额：** race 测试未跑（M-07 尝试已证实本机默认 `CGO_ENABLED=0` 且无 gcc：`-race requires cgo`）；不开 cgo 不做伪 PASS。没有真实外网 resolver/移动网络切换/设备功耗与真实 QUIC 服务器长稳；这些留在原键环境差额。未在 Linux/macOS 构建/运行（含 Darwin `local_darwin.go` 的 mdnsResponder 共享路径）；Windows 主机仅能编译其相关包（需 Darwin build）。未修改上游 `conn_pool` 名称/公共签名，仅为同包内部新方法及 state 字段。

## 4. 仍待独立复验的关键点

1. `Release(conn,true)` 对 `ConnPoolSingle` 的语义变化是否会影响 DoQ 的 `Reset`/`CloseIdle`/`Close` 时序；`sharedWaiters` 非零时的关路径是否正确。
2. 超时/迟到 reply 的 `resumeShared` 竞态（当前为原子 epoch 判定 + pool lock；如认为需要，可加 race/fake-clock 定向测试）。
3. serial 生产路径原本已有严格测试；shared 路径目前 dead（无法以真实生产查询重现旧 bug），但 DoQ keepIdle 负控是可达的旧缺陷，需要复验是否认可这一分层结论。
4. 本次没有推 root testing；等签收 M-03（以及 M-07）后一起推送并刷新消费锁定身份。
