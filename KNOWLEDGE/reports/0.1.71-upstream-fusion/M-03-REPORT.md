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

## 5. Codex R2 退回与整改（`28f7ac3f59`，取代 §3.1 的 R2/进度口径）

Codex `review:3`（请求 `31af06e4-344a-4860-8268-7eaa198f7e5b`，回执 `codex/M04-M07-M03-RECHECK-31af06e4/RECHECK.md`）确认 R1 两个取消出口已补上最后等待者收尾，但退回三项确定性池状态反例（`codex/M07-M03-CODEX-RECHECK-fb0a6b21/codex_m03_r2_test.go`，原 `dns-new-red.log` 三轮均失败）。整改提交 `28f7ac3f590f436a80f3eca22c9a8623574e5cbf`：

- **统一未交付出口：** 新增 `settleSharedIdleLocked(state)`，只在 `p.state==state && hasShared && sharedUsers==0 && sharedWaiters==0` 且（有硬/软退役请求或 `keepIdle=false`）时，在 `p.access` 内 `removeConn`，调用方在锁外 Close 一次。`Release`、`releaseSharedWaiterLocked`、`collectShared` 的所有未交付租约/取消/失败 collector 出口都经过它。失败旧 dial 的 starter 晚收取时能清掉当前已退役的空闲连接；`p.state != current` 不触碰新代状态；成功交接仍在同一临界区减 waiter、加 user。新到达/等待永不把旧连接续命，活性由最后现有 holder/waiter 离开触发。
- **硬/软退役分离：** `sharedRetireHard` 由 `Release(conn,false)` 设置，硬退役不可被任何超时/进度降级或撤销；`sharedRetireEpoch` 把超时软退役绑定到 multiplexer 的 accepted-read generation。`resumeShared` 只作为 generation-zero 兼容伙伴转调 `resumeSharedAt(conn,0)`；multiplexer 生产路径只用 `retireSharedWhenIdleAt`/`resumeSharedAt`。Close/Reset/Invalidate 移除后，迟到的 `Release`/`Invalidate` 对已关闭池或未跟踪连接为 no-op，不再第二次调用物理 Close，也不会复活旧连接。
- **接纳栅栏：** `acquireShared` 见到存活但 `sharedRetiring` 的连接时不接纳新租约、不增加 `sharedWaiters`，而在 `sharedWake` 上等待并响应 `ctx.Done`/`state.ctx.Done`；软退役被有效进度撤销或排空移除时，`signalSharedLocked` 广播唤醒。持续新到达不能延长 drain；取消不改变旧连接的 users/waiters。`keepIdle=false` 从 Release 的退役触发条件中移除，仅由统一结算在真正无人无 waiter 时关闭空闲连接；健康的活跃 DoQ 连接仍可并发共享。
- **进度接受边界：** `completeContextDone` 在 `queryAccess` 下同时移除 pending、检查 `readEpoch` 并记录软退役代次；`recvLoop` 改由 `acceptSharedResponse` 在同一 `queryAccess` 临界区内只接受 `message != nil`、当前仍 pending、`pending.conn==conn`、且 transaction ID 与 question 匹配的响应。接受时原子删除 pending、按当前 accepted-read generation `resumeSharedAt`、再递增 `readEpoch`；空包、迟到/已取消查询、未知 ID、错问题、错连接既不撤销退役、不递交给新查询，也不推进代次。旧的未验证 `complete(...)` 已删除。

### 5.1 独立对抗审阅发现并修复：16 位 wire ID 回绕（`436de5fb6a`）

独立子代理 `m03-r2-review` 审阅 `28f7ac3f59` 后指出：16 位 `queryId` 回绕后，已超时旧查询的极晚回复若与新查询同 ID、同 question，仍可能被 `acceptSharedResponse` 当成新查询答案并撤销软退役。该场景需要同一物理连接至少 65536 次分配，但属于 RECHECK “迟到及 ID 复用不得交给新查询”的要求缺口，已整改提交 `436de5fb6a944d1d18e3bc6253d0023f2b5ae164`：

- 每个 `multiplexConn` 拥有 `nextQueryID uint16` 与 `[1024]uint64`（65536 bit）永久 used-ID 位图；所有分配在 `queryAccess` 下由 `nextConnectionQueryIDLocked` 完成，同一物理连接的 serial 与共享查询都绝不复用已分配 wire ID (0…65535 最多各一次)。
- 共享 `register` 在分配耗尽返回 `errSharedQueryIDExhausted` 时还没有插入 pending；`exchangeAsync` 对旧连接 `Release(conn,false)` 硬退役，等待既有 holder 排空，然后只重试一次到新 connection（新对象有独立 ID 生命周期）。若有其他 holder，硬退役不可由 sibling 响应撤销，等待者不计数。串行路径 ID 耗尽同样 invalidate 旧 socket 并走已有的一次 fresh retry。
- 新物理连接可以重新从 ID 0 分配，但旧 recvLoop 的响应必须同时通过 `pending.conn` 同一指针检查；ID 重用跨连接不会串 query。独立审阅追查后确认共享路径该发现关闭，无其余阻断项。
- 该审阅发现的串行路径旧 ID 回绕也一并覆盖；`resumeShared` 残余的“可为 epoch0 软退役兼容入口”仅无生产调用，生产只用 generation-bound `resumeSharedAt` 记录为残余而非活动漏洞。

### 5.2 验证与证据（最终源码含上述两提交）

| 验证 | 命令/范围 | 结果（日志在 `m03/`） |
| --- | --- | --- |
| Codex 三反例修改后 | `go test -mod=readonly ./dns/transport -run TestM03R2 -count=1 -v`（适配名 `m03_r2_test.go`） | **exit0，3/3 PASS**：`FIXED-M03-R2-CODEX.log`；旧 833ba 原红见 `codex/.../dns-new-red.log` |
| 扩展状态机回归 | keepIdle=false 活跃共享、持续到达+取消+硬 drain、有效匹配才 resume、硬不可降级、Close/Reset/Invalidate 晚归还 close once | **exit0 全 PASS**：`FIXED-M03-R2-EXTENDED.log`、`FINAL3-M03-ALL.log` |
| ID 生命周期 | 65536 个分配全部唯一、下一次耗尽；耗尽后旧连接关闭一次且第二个查询注册在新连接 | **exit0 PASS**：`FINAL3-M03-ALL.log`；代码 `m03_r2_queryid_test.go` |
| 实际 DoQ 并发 | `./dns/transport/quic -run TestM03R2ActualDoQ`：真实 loopback QUIC listener、同一物理 connection 上两条重叠 DoQ exchange，一查询 deadline 到期后另一 sibling 仍收回复并可继续复用同一连接 | **exit0 PASS**；Windows count5 PASS `ACTUAL-DOQ-CONCURRENCY-COUNT5.log`；WSL race count3 PASS `ACTUAL-DOQ-CONCURRENCY-RACE.log`；`FINAL3-M03-ALL.log` |
| 串行 DNS / Darwin 源码兼容 | 串行专项测试 `TestTCPTransportSerial*`/`TestSerial*`/`TestConnPoolOrdered*`/`TestTCPTransportSequential*`/`TestR22Serial`；Darwin amd64 `go test -c` transport/local/quic | 串行全 PASS `FINAL3-SERIAL-ALL.log`；Darwin 三包交叉编译 exit0：`DARWIN-COMPILE-*.log`（仅编译，不记 Darwin 运行 PASS） |
| DNS 全包 / vet | Windows `go test -mod=readonly ./dns/transport/... -count=1 -timeout 300s`、`go vet ./dns/transport/...`；M03 重复 `-count=10` | 全部 exit0：`FINAL3-DNS-ALL.log`、`FINAL3-VET.log`、`FINAL2-M03-REPEAT10.log`（5000 trial 每轮 0 泄漏） |
| WSL Linux race | Go 1.27.4 WSL, `CGO_ENABLED=1`: `go test -mod=readonly -race ./dns/transport/... -count=1 -timeout 600s -v`；随后 `-race ./dns/transport -run TestM03 -count=3` | 均 **exit0**：`FINAL3-DNS-RACE.log`、`FINAL3-M03-RACE-COUNT3.log`；早期 `FINAL-DNS-RACE-R2.log`、`FINAL-M03-RACE-COUNT5.log` 也 exit0（均 WSL Linux，非 Windows） |

**仍不声称：** 真实外网/移动网络 DoQ 长稳、iOS/真实 Darwin 设备运行、整仓全测试/全平台 release 构建；上述实际 DoQ 为本地 loopback，对真实 resolver 的网络差额保留。当前 shared multiplexer `exchangeAsync` 仍是潜伏路径（生产 dispatch serial），修复的 `ConnPoolSingle` lease/retire/ID 生命周期同时覆盖实际 DoQ pool 消费者。等待 Codex 对新固定源码 `436de5fb6a` 的复审；未签收不推 root `testing`。

## 6. review:4 policy-blocked 回合留下的新探针与 R3 整改（`88961ed282`）

Codex review:4（请求 `c05acdfd-f04f-4442-916f-c12408ae5d67`，candidate 436de）回合前段完成检查并在隔离副本运行了额外探针，但最终 `task_complete.error.codex_error_info=cyber_policy`（content flagged for possible cybersecurity risk），`last_agent_message=null`、无正式 reply/RECHECK。**该回合不算拒绝，更不算签收。** 其隔离副本 `C:/Deepseek/.tmp/v171-recheck-c05acdfd/kernel/dns/transport/codex_dns_lifetime_test.go`、输出 `codex/M07-M03-RECHECK-c05acdfd/dns-lifetime.log` 留下五项失败；主窗口将其固化为 repo `dns/transport/m03_r3_lifetime_test.go`（改名 TestM03R3，不改断言）并整改 kernel `88961ed2828fac1603da4f61fac76770d4b5ca59`：

1. **旧 callback 在 ID 复用后误删新 query**（context/connection 两模式）：`completeContextDone/completeConnDone` 只看 16 位 ID；Reset 后新连接可复用同 ID，旧 AfterFunc 已经排队时会删除新 pending、把旧取消错误回调给新查询。生产 AfterFunc 现捕获**精确 pending 指针**，新 `completeContextDoneFor/completeConnDoneFor` 在 queryAccess 下检查 `pending==expected`；兼容入口 `completeContextDone(id,ctx)`/`completeConnDone(id,ctx)` 先校验 pending 所存 ctx 身份再委托。旧回调对已替换 pending 为 no-op；`TestM03R3OldCompletionAfterIDReuse` context/connection 两模式 PASS。
2. **共享进度接受无约束响应**：旧 `acceptSharedResponse` 沿用 serial 的“无 question 也接受”且只查 pending ID/conn，`Response=false`/无 question/Reset 后旧 conn 都被当进度。新增严格 `dnsResponseMatchesSharedQuery`：必须 `Response=true`、非空完整 question 列表逐项匹配、ID 一致；并调用 `ConnPool.isSharedCurrent(conn)` 确认仍是当前 state 的 shared（Reset/Close/Remove 后旧 conn 拒绝）。只有这些响应才删 pending、resume 软代次、推进 readEpoch。`TestM03R3SharedProgressRejectsUnboundResponses` no-question/not-reply/after-reset 三种 PASS。
3. **取消的 context 仍拿到已存在 idle shared lease**：`acquireShared` 在循环锁内先检查 `ctx.Err()`；`TestM03R3SharedLeaseAtCancellation` 返回 context.Canceled、不授予 lease。
4. **serial cancel 原始 Close 两次**：`exchangeSingle` 的 context AfterFunc 直接 `conn.Close()` 后又 pool invalidate→Close。`multiplexConn` 现实现 `Close` 包一层 `sync.Once + closeErr`，raw close 由连接对象只做一次；该修复同样覆盖 fresh conn 的 AfterFunc+defer 双关。`TestM03R3SerialCancelCloseCount` 期望 1，PASS。
5. **响应对象被原地改 ID**：回调交付改为浅拷贝 response 后恢复原 caller ID，不篡改 recv/message 对象；Codex 测试复用同一 response 做新 pending 接受因此通过，普通响应内容/ID 语义不变。

**R3 验证（`m03/`, `m07b/`，均 exit0）：** `R3-DNS-LIFETIME-FIXED.log`（全部 M03 含五项新回归）、`R3-DNS-ALL.log`（DNS 全包）、`R3-DNS-RACE.log`（WSL Linux Go1.27.4 CGO `-race ./dns/transport -run TestM03`）、`R3-DNS-FULL-RACE.log`（WSL `-race ./dns/transport/...` 全包）。新增 DNS 修复不改变 R2 DoQ/ID 测试：`R3-DNS-ALL.log` 内 `TestM03R2ActualDoQ...` 与 65536 ID 测试均 PASS。候选新源码 `88961ed282`，此前 436de 的 `refresh`/source pin在 root docs 中另记；等待以中性措辞重提 Codex review:5，未签收仍不推 testing。

## 7. 全新独立线程复验发现与 R4 整改（`4bd564fb2e`）

按用户要求新建独立 Codex 会话线程 `01a2b32b-8b7f-7831-a9fc-8d5d7a9848a0`（`codex exec --json`，全新上下文，不续接旧线程）对固定 88961 做发布前复核。线程运行 332.8s：根模块/WS/DNS 全包与 WSL race 等基线通过，但写出新的真实红例；其最终消息写入前仍被平台内容策略拦截（无正式回执，不算签收）。主窗口读取隔离副本 `C:/Deepseek/.tmp/fresh-r3-review/kernel/dns/transport/fresh_r3_review_test.go` 与 JSONL 工具日志，将三个 DNS 探针适配为 `dns/transport/m03_r3_fresh_test.go` 并整改 `4bd564fb2e0e51484a4d918f79f24e8b05837e87`：

1. **旧写失败按数字 ID 误删新查询**（`TestFreshOldWriteAfterReset`）：旧 `exchangeAsync` write 阻塞期间 `Reset`，旧 connCtx 回调已把旧 pending 删除并 callback 一次；新 conn 注册同 ID=0 的新 pending 后旧写返回 net.ErrClosed，旧路径 `m.take(queryId)` 只按 16 位数字 ID 删除新 pending、随后又回调旧 callback → 旧回调两次、新回调零、新 lease 仍占用。修：新增 `registerPending(...) (id,*pendingQuery,err)`，`exchangeAsync` 捕获该次注册指针；新增 `takeIf(queryId, expected)`，仅 `m.queries[id]==expected` 才删除并 stop 回调。旧写失败现在 `takeIf` 为 nil，不触碰新 pending、不二次回调；`register` 旧签名保留供兼容测试。
2. **拨号完成与取消同时就绪时取消者仍获 lease**（`TestFreshCanceledCollector`）：`select {case <-state.done: ... case <-ctx.Done():...}` 两 case 同时 ready 可随机选中 state.done；`collectShared` 授出 lease 后未再查 ctx。修：`acquireShared` 在 collect 成功返回后立刻检查 `ctx.Err()`，非 nil 则 `p.Release(conn,true)` 归还未使用 lease 并返回 ctx 错误；不把取消者计给外部。取消已发生在等待前的入口检查在 R3 已有。64 次受控时序用例现在始终 context.Canceled、不取得 lease。
3. **有序/串行 idle 连接预取消仍返回连接**（`TestFreshSerialIdleCanceled`）：`acquireOrdered` 取 idle 前未检查 ctx，已取消的 serial `Acquire` 拿到 idle conn err=nil。修：acquireOrdered 每轮 p.access 锁内先 `ctx.Err()`，取消直接返回 context.Canceled，不摘 idle/不拨号。
4. **适配测试与验证：** `m03_r3_fresh_test.go` 三探针只改名 TestM03Fresh*、不改断言。日志：`m03/R4-DNS-M03-ALL.log`（全部 M03 含 3 fresh，PASS；其中 64 轮取消 collector 全部通过）、`R4-DNS-ALL.log`（DNS 全包 PASS）、`R4-DNS-RACE.log`（WSL Go1.27.4 CGO `-race ./dns/transport -run TestM03` PASS）。R4 没有更改 M-07b/DoQ/ID 生命周期语义；原 DoQ/65536/扩展测试继续 PASS。固定新源码为 `JieJieBox@4bd564fb2e`，未推 root testing，等待第二个全新线程结果。

## 8. 第二全新线程正式退回与 R5 修复（`83ba4b53f1`）

第二全新线程 `01a2b335-064c-72e1-824f-206f255abff0`（codex exec 新会话，只读中性简报 `codex/R4-REVIEW-BRIEF.md`，不含旧策略/历史请求）成功返回正式裁定：**Publication declined for 4bd564；No remote refs may advance**。它确认 7 条规定命令全部通过，但源码审查指出两个阻断点。DNS 阻断：取消的首个 collector 已在 `collectShared` 中设置 `sharedClaimed`，调用方随后仅 Release lease，标记留 true；下一次调用得到 `created=false`，exchangeAsync 不启动 recvLoop，响应可无人读取。修 `83ba4b53f1babe16b49bad22b9be9da49477a511`：新增 `collectSharedContext(ctx,...)`；`acquireShared` 用带 ctx 版本；collect 在 `p.access` 锁内先查 `ctx.Err`，取消则只调用 `releaseSharedWaiterLocked`（尚未减 waiter、尚未改 claimed）并返回 ctx 错误；只有未取消才减 waiter/原子交接 created/user。移除 R4 事后 Release 方案。确定性测试 `TestM03R4CanceledFirstCollectorKeepsCreatedClaim`：先置共享已安装、sharedClaimed=false、1 个 waiter、ctx 已取消，collect 返回 Canceled 后 claimed 仍 false；下一 background collector 得到 `created=true`。x10 PASS (`m03/R5-DNS-CLAIM-TEST.log`)；`R5-DNS-ALL.log` DNS 全包、`R5-DNS-RACE.log` WSL race 均 exit0。源码仍为未签收候选；不得推 testing。
