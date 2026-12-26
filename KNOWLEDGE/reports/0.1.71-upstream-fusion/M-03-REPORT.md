# M-03：DNS multiplexer 单查询超时 vs 共享连接退役（独立复验退回 R1 已整改，待复审）

**任务：** `JJB-0.1.71-FUSION-20261226`　**验收键：** M-03 / DBG-06　**状态：** `READY_FOR_REVIEW`
**执行：** DSH 主窗口 `lead`　**本地候选：** JieJieBox `ccd7f6526616b86ca446b6f46f52b12017470fb9`（基于 M-07 候选 `a92881a27051ead0c6fa4514925bce6f58e6e625`；本地/远端未推 testing，等源码签收）

## 1. 先回答“机制是否真的执行”：两条 DNS 路径要分开

- **生产 dispatch 只有 serial 路径：** `dns/transport/multiplexer.go` 的 `dispatch` 末尾无条件 `go m.exchangeSingle(...)`；`exchangeAsync`（shared 连接实现）当前没有生产调用者。源码注释（`Currently unreachable`）与全仓 `rg`（`exchangeAsync(` 仅定义处）一致。fork 已删除 pipelining capability probe，不再在未告知 resolver 的情况下发送额外查询（见 serial_lifecycle tests `TestReuseProbeDoesNotLeakUnauthorisedQueries`、`TestStrictFamilyStrategyIsNotBypassedByProbe`）。
- **serial 生产路径的隔离是结构性的：** `ConnPoolOrdered` 同时最多一个 connection checkout 给一个 exchange；`exchangeSingle` 用 `context.AfterFunc` 中断自己的唯一 socket，超时后 invalidate 自己的连接；下一次查询 fresh dial。不存在同一 socket 上两个未决 query 的生产场景。原有 `TestMultiplexerTimeoutInvalidatesConn`、`TestMultiplexerSlowQueryDoesNotPoisonThePool`（及全量 serial 回归）继续 PASS。
- **仍有真实的共享连接 owner 问题需要修：**
  1. `queryMultiplexer.exchangeAsync` 虽当前无生产调用，但仍在同一构建/同一包里（非 build tag），`completeContextDone` 在 DeadlineExceeded 且 readEpoch 未增时 `Invalidate` 整个共享连接；`removeConn` 取消 sharedCtx 会让**所有 sibling**收到错误。上游 `1208f08ec354` 只换成 `Release(conn,!stalled)`；本 Fork `ConnPool.Release(conn,false)` 在 `sharedUsers>1` 时仍立刻 remove+Close，直接搬运会误杀活 sibling。这个潜在缺陷不能靠删掉测试/假装不存在处理。
  2. `ConnPoolSingle` 仍被生产 **QUIC DNS 的 DoQ 传输** 使用（`dns/transport/quic/quic.go` 的 `connection`；H3 使用 `http3.Transport`，不走这个 pool；Darwin mDNSResponder 另有共享用户但本机不可运行），多个 `Exchange` 在 DoQ 上共享一个 QUIC 连接（`sharedUsers` 计数）。旧 `Release` 在 `reuse=false` 或 `keepIdle=false` 时、即使 `sharedUsers>0` 也 remove+Close：当 `route` 的资源回收路径调用 `SetKeepIdleConnections(false)` 时，第一个完成的查询可能关闭仍在被 sibling 使用的 DoQ connection。**这是可达的生产语义缺陷**，已用旧候选反例复现（见 §3 keep-idle test）。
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

## 3.1 独立复验退回与整改（M03-R1 / R2 / 口径）

- **独立回执：** `returns/M03-INDEPENDENT-REVIEW/RETURN.md`：固定 `c4bf/ccd7` 上旧 DNS `a928` + 新测试 4 FAIL/1 PASS → 新 5/5 PASS，全量 transport/vet PASS；并确认 `ConnPoolSingle` DoQ keepIdle=false 早关是可达旧缺陷。同时发现阻断 **`M03-R1-WAITER-EXIT-RETIRE`**：最后一个 holder 退役时若还有 dial waiter（`sharedUsers=0, sharedWaiters>0, sharedRetiring=true`），`Release` 延后 Close；若该 waiter 从 `acquireShared` 的 `ctx.Done`/`current.ctx.Done` 支路只做 `sharedWaiters--` 后返回，则此后 users=0/waiters=0 仍 hasShared=true、tracked=1、closes=0。独立确定性状态机 exit1；真实 goroutine 调度 28/5000 次泄漏。**不签收。**
- **整改实现（R1）：** `conn_pool.go` 新增 `releaseSharedWaiterLocked(state)`：锁内减 waiter（若不大于0不误减），只在 `p.state==state && hasShared && sharedRetiring && sharedUsers==0 && sharedWaiters==0` 时取 conn/cause、`removeConn`，由调用方解锁后 `options.Close`；`acquireShared` 的 `case <-ctx.Done()` 与 `case <-current.ctx.Done()` 两条 waiter 离开路径都调用它，`current.ctx.Done` 仍保留 `closed` 分支语义。这样最后 holder 已返回、退役被 waiter 延后时，最后一个 waiter 离开也会完成唯一物理 Close 与池表清理。
- **R1 回归（主窗口，候选 ccd7 之后）：** 新增 `dns/transport/m03_waiter_retire_test.go`：独立复验的 5000 次真实 goroutine 调度反例（适配本包类型）现 `trials=5000 wCanceled=22 sErrors=0 leaked=0` PASS；确定性 helper 路径 `shouldRetire=true merged=false closes=1` PASS；原 M03 5/5 仍 PASS，合并 `go test ./dns/transport -run TestM03 -count=1` **7/7 PASS**（`m03/FIXED-M03-R1-ALL.log`）。
- **R2（非阻断，OPEN）：** `M03-R2-ACQUIRE-FENCE`：`acquireShared` 对 `hasShared` 的 existing 分支目前不检查 `sharedRetiring`；退役请求后、drain 前新 query 仍可加入同一 retiring socket，持续流量可推迟 Close。当前可达 DoQ keepIdle=false 最终完成仍会关；若将来切回 shared mux，需把 draining 与可接纳分离/新 query fresh dial。本轮不改产品语义，列独立决策/后续整改。
- **`M03-ACCEPT-PROGRESS-WINS`（待验收裁定）：** 候选规定任何成功 read 都 `resumeShared` 撤回 timeout 退役请求（迟到 reply 在最后 holder release 前到达则连接保留可复用）。此策略由 late test 固定，独立复验认为需验收人明确；在得到裁定前作为剩余口径（非阻断）保留，不宣称“最后 holder 超时必然物理退役”在所有迟到 reply 时序都成立。
- **`M03-DOQ-ONLY-SCOPE`：** 已按独立复验修正——此 pool 的活跃消费者是 DoQ；H3 不使用该 `ConnPoolSingle`。Darwin `local_darwin.go` 的共享路径在本机 Windows 不可运行，仅源码核对。

## 4. 仍待独立复验的关键点

1. `Release(conn,true)` 对 `ConnPoolSingle` 的语义变化是否会影响 DoQ 的 `Reset`/`CloseIdle`/`Close` 时序；`sharedWaiters` 非零时的关路径是否正确。
2. 超时/迟到 reply 的 `resumeShared` 竞态（当前为原子 epoch 判定 + pool lock；如认为需要，可加 race/fake-clock 定向测试）。
3. serial 生产路径原本已有严格测试；shared 路径目前 dead（无法以真实生产查询重现旧 bug），但 DoQ keepIdle 负控是可达的旧缺陷，需要复验是否认可这一分层结论。
4. 本次没有推 root testing；等签收 M-03（以及 M-07）后一起推送并刷新消费锁定身份。
