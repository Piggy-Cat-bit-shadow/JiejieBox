# 接收预算与内存门禁（Receive budget and the memory gate）

> 本文件补的是知识库**唯一整块无主的子系统**：`memorystudy`、`receivebudget`、`quicwindow`、
> `quicpolicy`、`cache_budget`、`conn_growth`、`resourceguard`。在这之前，`git grep` 在整个
> `KNOWLEDGE/` 里对这些标识符命中 **0**，而 0.1.59 上红过的 `base-construct-delta` 门禁正是它们的一部分。
>
> **证据级别**：本文件的每一节都注明它到哪一层。`VERIFIED_SOURCE` = 我读过该符号的实现与注释；
> `VERIFIED_CI` / `VERIFIED_UNIT` = 有具体 run / 用例；`UNKNOWN` = 我**没有**读，不得当结论用。
> 行号一律避免；引用写「路径 + 符号」，需要钉版本时写「截至 `<sha>`」。

## 2026-12-21 P3-TUN 依赖 fragment 容量（testing 候选 605d24e228；非发布）

固定证据：`release/source-lock.json` 的 `sing-quic` pin `616b6cc04f0a`
（`v0.7.2-0.20261220222508-616b6cc04f0a`）；主仓 `605d24e22869da6e3a89a828444c6bc05b3a5bc2` 消费。
以下容量是 **VERIFIED_SOURCE**（依赖审计/代码记录）与作者/独立复核 **VERIFIED_UNIT / VERIFIED_INTEGRATION**
（外部台账），本知识提交未重读依赖源码或重跑。它补的是接收内存预算，不是 `memorystudy` 新门禁。

- **Hysteria2 / TUIC（`aded273a`，之后由 pin 消费；后由 `616b6cc0` 扩展 H1）**：
  `udpDefragger` 无 wire 改动，显式加预算：每 session **256 KiB / 1024 fragments / 64 entries**；
  每个已认证 QUIC connection 跨其 udpConn **2 MiB / 4096 fragments / 512 entries**；TTL 10 s
  滑动 + active timer 主动清理；超额淘汰最早到期的 incomplete entry 并释放新/旧 fragment；
  `complete`/invalid/mismatch/overlimit/Close 准确释放 budget/message；合法乱序保留。
  TUIC 的 orphan pending：**session 255 fragments + 256 KiB、每 connection 2048 fragments + 1 MiB**，
  independent budget/TTL 10 s 主动清理、Close 全清；真实单 QUIC 连接 3000 个不同 session ID
  的 non-first 注入从「保留 3000」降到平台约 1024 frag/1,048,576 B，停止后定时清 0；随后合法
  tail→head 仍重组，close 后 late orphan 清空且不触 handler（测试记录）。
- **Hysteria1（`616b6cc0`，Round28 独立复核 PASS）**：此前 `newUDPDefragger` 只按访问清过期，
  无累计 bytes、无主动 TTL、发送端 fragment 数转 uint8 >255 可回绕。现在 H1 对齐显式预算
  （session 256 KiB/1024/64，connection 2 MiB/4096/512，TLS 10 s 主动过期，active max 65535）；
  H1 发送端已有 >255 片 guard（MTU<=0 或 data>MTU*255 报错；mtu 256 拒 256 片、mtu 257 允 255 片
  且 lastID=254）。红基线 72 个 incomplete 被保留 → 绿测试 budget/wire + 真 peer UDP echo；
  H1 的 full/race/vet/count3 与 H1/H2/TUIC 组合由复核记录 PASS。
- **未证/边界**：没有真实 H1 长时攻击压力；每个连接的空 UDP session 计数没有额外 hard cap
  （`udpConnMap` empty-session 无新增 cap）；TUIC pending+defrag 的峰值约 1+2 MiB 再加 object
  caps；`fragmentTotal<=1` 的既有 bypass 未改；不同平台/真实物理网卡/移动切换未验。
  不要把这些 per-session/per-conn 数值相加成全局内存承诺；它们与 TUN 队列预算、Go 堆 footprint
  是不同 owner。详见 [报告 04](../reports/p3-tun-integration-2026-12-21/04-protocol-audits-and-dependency-fixes.md)。

## Scope

这一块里有两件**必须分开**的事，混起来就会得出错误的全局内存承诺：

1. **背压（backpressure）**：让协议在应用不读的时候停止读网络，于是数据**根本没有被分配**，而不是
   "分配完再丢"。它约束的是 *未读的明文 payload 字节数*，**不是** RSS，也**不是**已分配容量。
2. **回归门禁（gate）**：`memorystudy` 在受控子进程里跑固定阶段，把观测到的驻留成本写进 ledger，
   再与"从观测推导出来的预算"比较。它回答的是"这一版是否比基线更差"，**不是**"这一版是否够省"。

把 1 的字节数相加、或把 2 的门禁绿灯，都**不能**得出"进程 footprint 有上界"的结论。

## 1. 背压：谁决定、谁消费

### 1.1 `common/receivebudget` —— 数值的所有者是 Box，不是协议

`Policy{UnreadPayloadBytes}` 由 **Box 在构造期**决定一次，协议从构造 context 里读
（`receivebudget.FromContext`）。`0` 表示禁用，与"没有装策略"等价 —— 也就是说**默认行为不变**。

`receivebudget.DefaultNetworkExtension()` 是 256 KiB，注释记录了它的来源：协议方在 loopback TCP、
32 KiB 段下测的推荐值（486–552 MB/s vs 无界 578–594 MB/s；16 MiB 未读积压占 1.0 MB 活堆而不是
17.8 MB）。**它是背压阈值，不是常驻内存承诺。**

- 证据：`VERIFIED_SOURCE`（`common/receivebudget/receivebudget.go` 的包注释与 `DefaultNetworkExtension`）
- 生产者：`box.withNetworkExtensionReceiveBudget` —— 只在 `networkExtensionBox(ctx)` 为真时安装，
  且**已安装的策略不被覆盖**（嵌入方是所有者，Box 只是消费者）。
- 消费方：mieru 出站。它**只在独占 stream underlay 上**执行这个预算；共享 underlay 的 reader 不得被
  单个慢会话停住（见 `protocol/mieru` 的 `applyReceiveBudget` 与 `n_quota_session_test.go`）。

### 1.2 关闭语义（0.1.59 收尾轮修的正是这里）

预算的严格性由协议保证：`tryReserveReceivePayload` 用 CAS 做**严格准入**（`cur+n > quota` 直接拒绝），
所以 gauge 永远不该超过 quota。但会话关闭与终态收尾之间有一个窗口：那段时间 reader 仍在读帧，
被拒的 payload 曾被**无条件记账并投递**，于是应用能在 Close 之后读到 `quota + 1 段`。

- 修法：`(*Session).refusesLatePayload()`（仅 stream 传输、且 `closeInitiated` 时）在**记账之前**丢弃，
  并在 `inputData` 的重新发布闸门处再判一次；**packet 传输保持只认 `recvClosed`**，因为它的收尾协商
  正是在等仍在重传的 payload 段（写成"统一丢弃"会把 `TestPacketWriteThenCloseUnderLoss` 打红）。
- 证据：`VERIFIED_UNIT` —— 依赖模块 `pkg/protocol` 的两条守护
  `TestDeliveryRefusesStreamPayloadAfterCloseInitiated` /
  `TestDeliveryKeepsDrainingPacketPayloadWhileClosing`，由 `scripts/ci/run-pinned-module-tests.sh` 在
  `verify.yml` 里执行（`--self-test` 提供"零用例命中"负控）；`VERIFIED_UNIT` 还有 `protocol/mieru` 的
  `TestReceiveQuotaCloseReleasesAParkedReader`（旧 pin 会越过配额，新 pin 12/12 通过）。

### 1.3 `common/quicpolicy` + `box_quicwindow` —— 只有 iOS Network Extension 有窗口策略

`networkExtensionQUICReceiveWindows(isIos, underNetworkExtension)` 是整个闸门，被单独拆出来是为了能在
非 iOS 主机上枚举它的四种取值：`C.IsIos` 是编译期常量，Windows 上永远走不到 true 分支。

**macOS extension 被显式排除**：它 `UnderNetworkExtension()==true` 但 `IsIos==false`，必须保持桌面窗口；
用 `GOOS=darwin` 当闸门会静默把它卷进来。

- 证据：`VERIFIED_SOURCE`（`box_quicwindow.go` 注释 + `common/quicpolicy/quicpolicy.go` 的
  `DefaultNetworkExtensionReceiveWindows` 与 `Initial*/Max*` 字段语义）
- **UNKNOWN**：`quicpolicy` 与 pinned quic-go 原型之间的实际生效路径没有在本轮复读。历史台账
  （C-4）记过"默认不生效、注释误导"，本轮只确认了"策略由 Box 安装、只有 iOS NE 才装"，**没有**证明
  每个 quic 构造点都读了它。要回答这一条必须逐构造点核对，属下一轮。

### 1.4 `dns/cache_budget.go` —— 缓存从"只按条数"变成"条数 + 字节"

两个内存缓存原来只按条数限（`cache_capacity` / `nxdomainCacheCapacity`）。条数不约束大小：A 记录约
370 B，TXT/签名答案 0.6–1.7 kB，同样 1024 条可能是 0.4 MiB 也可能是 1.7 MiB。

三条规则让记账精确（都写在文件注释里，且被 `dns` 包用例覆盖）：

1. **先 reserve 再拷贝**：`storeCache` 先为"即将拷贝的响应的估算驻留大小"记账，被拒就**完全不拷贝**；
   已缓存条目不受影响。
2. **一次记账、一次释放**：释放只走 freelru 的 `onEvict`（eviction / 替换 / `Remove` / `Purge` /
   `PurgeExpired` 都会触发）；freelru **不**把同键覆盖报给 `onEvict`，所以 store 路径显式先删旧条目。
3. **记账是"被存值的函数"**：`estimateDNSResponseBytes` 确定；缓存里的 `*dns.Msg` 存后不可变（所有读
   路径先拷贝再改 TTL），所以释放量等于记账量。共享底层**只计一次**（缓存副本与被拷贝响应共享 name
   字符串，而后者是暂时的）。

`refused` 非零是预算在工作；`excessReleases` 非零**是记账缺陷**，不是策略结果。

- 证据：`VERIFIED_SOURCE`（文件注释 + `cacheByteBudget` 的 `refused`/`excessReleases` 计数器语义），
  `VERIFIED_UNIT`（`dns` 包内 `effective_windows_test.go` / `n_precedence_test.go` 等用例在整包内跑）
- **UNKNOWN**：本轮没有单独跑 `dns` 整包，也没有核"被拒的条目会不会让热路径反复重解析"的量化影响。

### 1.5 `route/conn_growth_buffers.go` —— 增长预算按"方向"记账

`growthBuffersForDirection(source, destination)` 返回一个拷贝方向会持有的 grown buffer 数：向量化循环
每条读分配 `B.DefaultBatchSize` 个，写方持有整批直到写完，所以一个方向就是这个数；否则 1。

**必须先剥壳再探测**：`copyWithIncreateBuffer` 在决定是否向量化之前会剥掉 `ReadCounter`/`WriteCounter`/
`ReaderWithUpstream`/`WriterWithUpstream`。探测被包裹的对象会给引擎根本不读的那一层作答 ——
tracker 的计数连接和 sniff 的缓存连接就是这种壳；MD-005 记录的正是"探测说单缓冲、引擎实际向量化并持有 8 个"。

- 证据：`VERIFIED_SOURCE`（函数注释与实现）
- **UNKNOWN**：`common/resourceguard/{gate,growth,guard}.go`（约 63 KB）本轮**没有深读**。本文件只记录
  "增长预算的计数单位来自这里"这一条已核事实，不描述 `resourceguard` 的内部策略。

## 2. 门禁：`cmd/internal/memorystudy`

### 2.1 它是什么

`memorystudy` 在**每个用例自己的子进程**里跑固定阶段，把驻留成本记成 staged ledger，再由
`deriveBudget` **从本轮观测**推导预算（`budgetFactor = 1.25`）。它明确拒绝"从别的项目搬一个常数"：
注释写的是"768 KiB 是另一个内核、另一批节点、另一个 relay 的已发布数字，搬过来只会得到一个要么无意义
地通过、要么为不是回归的原因失败的门禁"。

契约版本：`memorystudy-budget/2`（带 provenance）与 `memorystudy-budget/1`（旧，仍可**被评估**并因此
**可能失败**，但不能通过 reference 路径认证候选 —— 它没有 provenance）。

### 2.2 它检查什么：`base-construct-delta`

预算文件里按规则名登记阈值，其中一条是 `base-construct-delta`（`budget.go` 的 `rule(...)` 注册处，
**截至 `bb0180c6c`**）。它量的是"构造期相对基线的增量"。

**0.1.59 上这条门禁是红的**：`memorystudy` 报 `observed 96816 > budget 25608`（`windows-boxdd-tests`
run `46804891061` @ `42912dab3`，重跑 `46823060509` @ `574533d3` 同样红）。根因不是增长而是**阶段漂移**：
`dd8c7e366` 把 `AttachCacheStores()` 提前到 `box.New`，分片 `freelru` 缓存在**构造期**就分配了。修复
`f046c261b`（移到 `preStart()`）在分支上，CI run `46842012998` 通过（`17 pass, 0 fail`，
`base-construct-delta observed 18336 ≤ 25608`）。**阈值未动**。

- 证据：`VERIFIED_CI`（上述三个 run）
- **边界**：`f046c261b` 不在 `v0.1.58` / `v0.1.59` 的产物内；下一次正式构建才包含。

### 2.3 它在哪跑

`windows-boxdd-tests.yml`：`go test -count=1 -timeout 15m ./cmd/internal/memorystudy`（用例自检）+
`go build ... ./cmd/internal/memorystudy` 后以 `memorystudy.exe -gate -runs 1` 跑真实门禁；该工作流的
path filter 含 `cmd/internal/memorystudy/**`。

- 证据：`VERIFIED_SOURCE`（工作流步骤），`VERIFIED_CI`（0.1.59 的红与 `f046c261b` 的绿）
- **已知漏检**：该工作流的 path filter **不含** `box.go` / `dns/**`（P1-2，未关闭）。也就是说，
  改 `box.go` 里那次构造期分配的工作方式**不会**触发这个门禁 —— 这正是 0.1.59 红门禁能被漏到发布提交
  上的机制之一。

## 3. 硬不变量（每条都写了"为什么"）

| 不变量 | 为什么它是硬的 | 违反会怎样 |
|---|---|---|
| 未读 payload 预算**不等于**内存上限 | 它数的是明文 payload，不含密文、padding、元数据与已分配容量 | 把它当 RSS 承诺 → 写进文档或发布说明 → 读者据此判断"内存有界" |
| `tryReserveReceivePayload` 严格准入（拒 `cur+n > quota`） | 否则"最坏 quota + 一段"就是实际上界 | 应用能读到超过预算的数据；`n_quota_session_test` 的 gauge 断言会红 |
| 关闭中的 stream 不重新发布新 payload；packet 仍收尾 | stream 保序、packet 不保序（对端 close 可超越重传段） | 统一丢弃 → `TestPacketWriteThenCloseUnderLoss` 红、流被截断 |
| 平台策略由 Box 决定一次，协议只读 | 协议若自己探构建环境，会给进程里每个 Box 同一个答案 | 桌面/服务器被迫接受 iOS 的预算，或 iOS 拿不到 |
| macOS extension 不得套 iOS 的 QUIC 窗口 | 它 `UnderNetworkExtension()==true` 但 `IsIos==false` | 用 `GOOS=darwin` 当闸门会静默收窄 macOS 窗口 |
| DNS 缓存"先 reserve 再拷贝、一次记账一次释放" | 否则被拒的响应仍占内存，或重复释放 | `excessReleases` 非零 = 记账缺陷 |
| 增长预算按"引擎实际持有的层"探测 | 引擎先剥 `*Counter`/`*WithUpstream` 壳再决定向量化 | MD-005：探测说 1、实际 8 |
| 门禁预算**从本轮观测推导**，不搬外部常数 | 外部常数会让门禁无意义或为错误原因失败 | 门禁失去判定力，且没人能审计阈值来源 |

## 4. AI 注意事项（每条都对应一次真实失效）

1. **不要把背压预算当内存承诺写进文档或提交信息。** 包注释第一句就是"这不是内存上限"。
2. **不要在 shared underlay 上启用接收预算。** 一个慢会话会把共享 reader 停住，堵住所有会话；
   mieru 在 `applyReceiveBudget` 里拒绝这么配，mux 层还会 panic。
3. **修关闭语义时不要"统一丢弃"。** stream 与 packet 的序不同：packet 的迟到 payload 是**要收的**。
4. **不要用 `GOOS=darwin` 判断"是否 iOS"。** 用平台接口（`networkExtensionBox` + `C.IsIos`）。
5. **不要为了绿灯调 `base-construct-delta` 的阈值。** 0.1.59 的红是**阶段漂移**，修的是分配时机
   （`preStart()`），阈值一个字节没动。
6. **不要因为门禁绿就说"内存有上界"。** 该门禁量的是"相对基线的增量"。
7. **不要用 `git describe` 判 provenance。** 本条与本模块无关但同一类错：见 `REFRESH.md` §43.1。

## 5. 验证与复跑

```bash
# 门禁自身与真实运行（CI 的形态）
go test -count=1 -timeout 15m ./cmd/internal/memorystudy
go run ./cmd/internal/memorystudy -gate -runs 1 \
  -budget <budget.toml> -reference <manifest.json>

# 接收预算的三层证据
bash scripts/ci/run-pinned-module-tests.sh --self-test
bash scripts/ci/run-pinned-module-tests.sh --module github.com/enfein/mieru/v3 \
  --package ./pkg/protocol --timeout 5m \
  --run '^(TestStreamUnderlayCloseClosesTheSocketWhileTheReaderIsBlocked|TestStreamUnderlayCloseCannotBeOutrunByARearmedDeadline|TestDeliveryRefusesStreamPayloadAfterCloseInitiated|TestDeliveryKeepsDrainingPacketPayloadWhileClosing)$'
go test -count=1 -tags <DEFAULT_BUILD_TAGS_OTHERS> ./protocol/mieru/
go test -count=1 -tags <DEFAULT_BUILD_TAGS_OTHERS> ./dns/ ./common/quicpolicy/ ./route/
```

证据级别：门禁红线与 `f046c261b` 的绿 = `VERIFIED_CI`；接收预算的关闭语义 = `VERIFIED_UNIT`；
策略安装/消费关系 = `VERIFIED_SOURCE`；`quicpolicy` 的逐构造点生效、`resourceguard` 内部 = **`UNKNOWN`**。

## 6. Known limitations / Follow-up

- **`windows-boxdd-tests` 的 path filter 不含 `box.go` / `dns/**`**（P1-2，未关闭）：改构造期分配不会
  触发门禁。这是能在发布提交上漏掉红门禁的直接机制，下一轮应补 filter 或改为按 affected 触发。
- **`f046c261b` 不在 0.1.58 / 0.1.59 产物内**：下一次正式构建才包含。
- **`common/resourceguard/**`（约 63 KB）与 `service/oomkiller` 的 post-close reclaim 内部未深读**：
  本轮只核了它们的对外位置与用途，不能据此回答"close-all 之后到底回收了什么"。
- **`quicpolicy` 是否每个 quic 构造点都生效未证**：需要逐构造点核对（`transport/quic` 与 pinned 原型）。
- **DNS 字节预算没有量化影响数据**：被拒条目导致的重解析成本没有测量。

## 7. 来源与变更

- 本文件由 0.1.59 收尾闭环轮新增（原知识库对上述标识符 grep 命中 0）。
- 依据的增量分类：`v0.1.46^{}..v0.1.59^{}` 共 1034 提交，其中 482 个命中任一 PRODUCTION 路径；
  MEMORY-BUDGET 组 32 文件 / +9096 / −203 / 51 提交，是本组唯一"整块无正文"的子系统。
- 变更提交（本仓）：`d7ffd9fbe`（mieru 接收配额修复 + pin 迁移）、`c749ddb14`（发布批准门禁）。
