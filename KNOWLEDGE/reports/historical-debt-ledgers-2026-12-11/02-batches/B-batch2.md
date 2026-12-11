# B · 第二批（route/DNS 面 4 行）施工与核销

- 实现者：`impl-b-route`（子代理，独占 worktree）
- 日期：2026-12-05（Asia/Shanghai）
- 基线：主仓 `C:\Deepseek\JiejieBox` @ `testing` = `e63ffd175a5d35cd167003e120bfe253eda3355f`
- worktree：`C:\Deepseek\.worktrees\b-route`，分支 `fix/b-route`，HEAD `341f41a0c1f0a888cf80976af6c0f044a004b491`
- 工具链：Go `1.27.4 windows/amd64`，`CGO_ENABLED=0`，`GOMODCACHE=D:\Go\mod-cache`
- `$tags = (Get-Content release/DEFAULT_BUILD_TAGS_OTHERS -Raw).Trim()`（19 项，含 `with_quic`；与 go.mod toolchain 一致，未因 tag 降级或跳过任何用例）
- 主 checkout 写操作：**无**。施工前后 `git -C C:\Deepseek\JiejieBox status --short` 均为同样的 2 处他人未提交 gitlink（`M clients/android`、`M clients/desktop`），HEAD 未变。
- 产物：`audit\B-batch2-dispositions.tsv`、本文件、`audit\log\b2-g11-dsrt-*.log`（每行 `-v` 全量包回归原始输出 + `-evidence.log` 缺口/变异/聚焦证据）

## 0. 汇总（4/4 CLOSED_BY_THIS_WORK）

| # | _group | id | 旧 status | 本轮判定 | 提交 | 关键断言 |
| ---: | --- | --- | --- | --- | --- | --- |
| 2 | g11-dsrt | DS02 | FIXED（needs_work=VERIFY） | **CLOSED_BY_THIS_WORK** | `ca62afa30` | URLTest 一次选成员 + 候选表/策略原样到达 ParallelNetworkDialer，TCP 与 UDP 两路，且经 route 真正走的 `DialSerialNetwork` 派发 |
| 3 | g11-dsrt | RT07 | IMPLEMENTED_VERIFICATION_OWED | **CLOSED_BY_THIS_WORK** | `1df7c6fa7` | 降级达阈值 → `requestForcedRetest` → **一次真实强制轮**（测速成员即使证据仍新鲜也被测），窗口内第二次降级不再起轮 |
| 4 | g11-dsrt | RT08 | IMPLEMENTED_VERIFICATION_OWED | **CLOSED_BY_THIS_WORK** | `d5358cae4` | JSON 配置 → `option.GroupDNSServerOptions` → include 注册表 → manager Start → 3 条真实 UDP 查询由组选定的同一成员应答 |
| 5 | g11-dsrt | RT09 | IMPLEMENTED_VERIFICATION_OWED | **CLOSED_BY_THIS_WORK** | `341f41a0c` | 真实 coordinator 代际 → `InterfaceUpdated`（route listener 相位同形）→ 端点自身 HTTP 客户端的 H3 判决与退避阶梯被清、会话重建恰好 1 次；同代重复通知 0 次、新代再 1 次 |

改动文件（6 个，683 插入 / 1 删除）：

| 文件 | 性质 |
| --- | --- |
| `protocol/group/urltest_parallel_passthrough_test.go` | 新增用例（DS02） |
| `protocol/group/loadbalance_forced_retest_round_test.go` | 新增用例（RT07） |
| `include/dns_group_config_test.go` | 新增用例（RT08） |
| `protocol/masque/generation_recovery_test.go` | 新增用例（RT09） |
| `protocol/masque/constructor_integration_test.go` | 测试 helper 拆分（`buildTestEndpointIn`，原 `buildTestEndpoint` 语义不变） |
| `transport/http/client.go` | +36 行：`Client.HTTP3Verdict()` 诊断读取（RT09 跨层断言所需的最小观测面） |

**没有为交差改产品行为**：4 行里 3 行是纯补测（行为本已正确）；RT09 只加了一个**只读诊断访问器**，未改任何决策路径、未改任何默认值、未动锁序。

---

## 1. `g11-dsrt/DS02` — URLTest 组的并行转发（**注意：这不是旧审 P1 DS-02**）

### 1.1 入口与语义边界

| 项 | 值 |
| --- | --- |
| work_pkg | `WP-DS-GROUP-PARALLEL` |
| 产品入口 | `protocol/group/urltest.go:781 DialParallelNetwork`、`:806 ListenSerialNetworkPacket`、`:738 DialContext`（窄面） |
| route 真实调用点 | `common/dialer/default_parallel_network.go:15 DialSerialNetwork` / `:222 ListenSerialNetworkPacket`（`route.ConnectionManager` 走的正是这两个） |
| 语义 | 组**只选一次成员**，把**整份双栈候选表 + 策略 + 双 fallback 类型 + 延迟**原样交给该成员；组自身不得按候选逐个拨号，也不得回落到自己的窄面而把候选串行化 |

**与旧审 P1 的区分（关键，账本标签三方复用）**：本轮 4 行里的 `DS02` 是 **328:DS02 = URLTest 双栈拨号**（`urltest.go`）。
旧审的 P1 `DS-02` 是 **准入超时/嵌套 failover 决定性结果**（`protocol/group/loadbalance_failover.go:985-989`，`06-取证\impl-ds02\impl.md`），机制完全不同，本轮**未触碰**、也不需要触碰。两者的关系见 `B-债务账本复算.md` §6.1/§6.3。

### 1.2 缺口（实测，非推断）

在**未改动的** `e63ffd175` 上：

```text
git grep -n -E 'URLTest|urlTest' e63ffd175 -- \
  protocol/group/parallel_passthrough_test.go protocol/group/parallel_dispatch_test.go
-> exit 1（两个"并行转发/派发"文件都没有提到 URL-test 组）

git grep -n -E 'DialParallelNetwork|ListenSerialNetworkPacket' e63ffd175 -- 'protocol/group/*_test.go'
-> 命中全部落在 Selector（嵌套 + route 派发）与 LoadBalance（嵌套）；URLTest 一次都没有
```

即：`urltest.go:781/:806` 可以整段写错（转发错参数、或只能被直调而不能被 route 派发到），`protocol/group` 仍然全绿。这就是预算里 `parallel_passthrough_test.go:63 只测 Selector` 所指的缺口。

### 1.3 本轮用例（2 个顶层用例，同一文件）

`protocol/group/urltest_parallel_passthrough_test.go`

1. `TestURLTestForwardsTheCandidateListThroughNestedGroups`
   - 生产构造器 `NewURLTest` + `Start(StartStateStart)`（不跑 `PostStart`，因此没有 ticker 后台测速干扰计数）搭 `outer(URLTest) -> inner(URLTest) -> parallelLeaf`；
   - 断言：**一次** flow 只产生 **1 次** leaf 调用；`2001:db8::1 + 192.0.2.1` 全表与 `NetworkStrategyFallback` 指针跨两层组边界原样到达；UDP `ListenSerialNetworkPacket` 同样 1 次且回传成员解析出的地址。
2. `TestRouteSerialDialReachesTheURLTestGroupsParallelSurface`
   - 走 `dialer.DialSerialNetwork`（**route 真正执行的那一行**）与 `dialer.ListenSerialNetworkPacket`，不是直调 URLTest 方法；
   - 断言同上。直调会漏掉"组没有实现/没有转发 ParallelNetworkDialer 时 route 自动串行化"这一类缺陷 —— 这正是 `parallel_dispatch_test.go` 当初为 Selector 补的理由，本轮为 URLTest 补上。

### 1.4 假边界 / 敏感性

- 假：只有**叶子成员**（`parallelLeaf`，记录完整调用参数），即拨号边界。组本身、`Start`、`DialSerialNetwork` 派发、`interrupt`/`acquireMember` 全是生产代码。
- 变异（`-overlay` 把 `URLTest.DialParallelNetwork` 改成走窄面 `outbound.DialContext` / `ListenPacket`）：两个用例**同时 FAIL**，`leaf.calls = 0`（`b2-g11-dsrt-DS02-evidence.log`）。→ 用例不是空转。

### 1.5 回归

| 命令 | 退出码 | 命中 |
| --- | ---: | --- |
| `go test -tags "$tags" -count=1 -v ./protocol/group/` | **0** | **326 PASS / 0 FAIL**（`ok ... 10.577s`，`b2-g11-dsrt-DS02.log`） |
| `go vet -tags "$tags" ./protocol/group/` | **0** | 无输出 |
| `gofmt -l protocol/group` | **0** | 无文件 |

### 1.6 边界

- 用例只断言**转发语义**，不断言真实双栈并行拨号胜负（那属于 `common/dialer` 的调度器，已有独立用例）。测的是"组是不是把这份工作原样交出去"。
- 嵌套层数取 2（与 Selector 版同形）；更深的嵌套不再增加信息量。

---

## 2. `g11-dsrt/RT07` — 强制重测速的真实轮次

### 2.1 入口

| 项 | 值 |
| --- | --- |
| work_pkg | `WP-RT-FAILOVER-COVERAGE` |
| 链路 | `recordPenalty` 达 `loadBalancePenaltyThreshold(=3)` → `loadbalance_failover.go:1034-1037` → `:804 requestForcedRetest` → 阀门 `:811` → `:816 health.CheckOutbounds(g.ctx, true)` → `urltest.go:1239 CheckOutbounds` → `urlTest(caller, force=true)` → `runHealthRound` → `urlTestBatch.test(..., force=true)` |
| 语义 | 降级要向"自己的健康检查器"要**一轮真实的强制测量**；一个窗口内至多一轮（`loadBalanceForcedRetestInterval = 2min`，从上一轮**结束**起算） |

### 2.2 缺口（实测）

```text
git grep -n 'requestForcedRetest' e63ffd175 -- 'protocol/group/*_test.go'
-> exit 1（一条都没有）
git grep -n 'LoadBalanceRetestValve' e63ffd175 -- 'protocol/group/*_test.go'
-> 只有 TestLoadBalanceRetestValveThrottlesFromTheEndOfTheRun（阀门自身的 CAS/窗口）
```

缺口正是**账本 notes 自己写的那句**：`loadbalance_failover_test.go:1401-1402` 的注释说"阀门有测；另一条路——真实强制轮——需要 health checker 和时钟"。也就是 `recordPenalty → 轮次` 这一跳完全无断言：把 `requestForcedRetest()` 整段删掉，`protocol/group` 仍然全绿。

### 2.3 本轮用例

`protocol/group/loadbalance_forced_retest_round_test.go` · `TestADemotionStartsOneRealForcedHealthRound`

拓扑与断言：

- `LoadBalance` 由生产构造器 + `Start` 建立；`URL: http://127.0.0.1:<port>/generate_204` 使 `group.health` 真的装上 `URLTestGroup`（`loadbalance.go:709-760`）；
- 成员 `probeWitnessOutbound`：**拨号边界**的假件——flow 目的地址返回 `ENETUNREACH`（它 `Type()="stub"`，即代理型成员，该 errno 属于成员自己第一跳，才会被 `PenalizeMemberGlobally` 计入），探针目的地址（loopback）**真拨**本地 HTTP 204 服务器；
- 预置**新鲜**健康证据（1 分钟前，`Interval=10min` 且未调 `PostStart`，没有 ticker）：周期轮会因 `urltest.go:2328` 的 `!force && fresh -> skip` 而**跳过**该成员，所以此后观察到的任何测量**只能来自强制轮**；
- 3 条 flow 失败达阈值 → 断言 `penaltyCountOf == 3`（不是 1、不是 2，说明降级条件本身成立）；
- `Eventually` 等到探针拨号 ≥1 后**精确等于 1**：一次降级 = 一轮测量（该组只有 1 个成员，所以 1 轮 = 1 次探针）；同时 `flows == 3`（轮次没有被算成一次流拨号）；
- 生产写入路径生效：`LoadURLTestHistoryFor(tag, group.healthScope).Time` 晚于预置时间（说明这一轮**完成并发布**了，不只是拨了一下）；
- 第 4 条失败（窗口内）后 200ms，探针仍为 1：阀门在**轮次层面**真的合并了突发（与阀门单测互补：那边是 CAS，这边是可观测的轮次数）。

### 2.4 假边界 / 敏感性

- 假：只有成员拨号 + 本地 HTTP 服务器（上游/网络边界）。测量、freshness 门、history 写入、penalty 账本、阀门、`DialWithFailover` 全是生产代码。
- 变异（`-overlay` 删掉 goroutine 里的 `health.CheckOutbounds(g.ctx, true)`）：用例 FAIL `the forced health round never measured the demoted member`（5s barrier 超时，`b2-g11-dsrt-RT07-evidence.log`）。

### 2.5 回归

| 命令 | 退出码 | 命中 |
| --- | ---: | --- |
| `go test -tags "$tags" -count=1 -v ./protocol/group/` | **0** | **327 PASS / 0 FAIL**（`ok ... 10.954s`，`b2-g11-dsrt-RT07.log`） |
| `go vet -tags "$tags" ./protocol/group/` | **0** | 无输出 |
| `gofmt -l protocol/group` | **0** | 无文件 |

### 2.6 边界

- 只断言"轮次被真实触发 + 一轮 + 不重复"，不断言**这一轮的结果如何改变后续选择**：那属于 URLTest 组自己的收敛逻辑（`urltest.go` 侧已有大量用例，账本自己写明"URLTestGroup 侧的强制轮有大量测试"）。
- 用例串行使用真实回环 HTTP，单独跑 0.21s；不引入真实外网、不 sleep 猜时长（`Eventually` + 固定 200ms 反证窗口）。

---

## 3. `g11-dsrt/RT08` — DNS Group 从配置到运行

### 3.1 入口

| 项 | 值 |
| --- | --- |
| work_pkg | `WP-DNS-GROUP` |
| 注册 | `include/registry.go:157 dnsgroup.RegisterTransport(registry)` → `dns/transport/group/group.go:78 dns.RegisterTransport[option.GroupDNSServerOptions]` |
| 选项解码 | `option/dns.go:120-146 DNSServerOptions.UnmarshalJSONContext` → `registry.CreateOptions(type)` → `badjson.UnmarshallExcludedContext` |
| 启动 | `dns/transport_manager.go:43 Start`（依赖序）→ `dns/transport/group/group.go:157 NewTransport` → `Start` |
| 查询 | `group.go:675 Exchange` → `selectTarget`（`stable` 粘滞）→ `exchangeSingle` → 成员 `udp` transport；并写 `adapter.DialPath.RecordTransportMember(组, 成员)` |

### 3.2 缺口（实测）

```text
git grep -n -E 'DNSTransportRegistry|DNSTypeGroup|GroupDNSServerOptions' e63ffd175 -- 'include/*_test.go'
-> exit 1（include 包里没有任何 DNS 注册/选项相关测试）

git grep -n 'GroupDNSServerOptions' e63ffd175 -- '*_test.go'
-> 全部是 Go 结构体字面量（newGroupHarness / NewTransport / 手写 registry），没有一处从 JSON 解出来
```

即：`include` 的注册与 `option.GroupDNSServerOptions` 的选项工厂**可以互相漂移而无人发现**——用户配置里 `{"type":"group"}` 变成 "unknown transport type" 或解析出的字段与构造函数读的字段不一致，`dns/transport/group` 与 `include` 都会绿。这正是账本 notes 说的"类型已注册、`CreateOptions` 有单测；缺的是 JSON 配置→Start→一条真实查询"。

### 3.3 本轮用例

`include/dns_group_config_test.go` · `TestDNSGroupConfigurationReachesALiveQuery`

一条链路、四个断言组：

1. **配置解码**：用 `include.Context(ctx)`（生产装在 Box 上的注册表集合）`json.UnmarshalContext` 解析一份真实形态的文档（`type:group` + 两个 `type:udp` 成员 + `final`）。断言 `options.DNS.Servers[0].Type == "group"`、`Options` 确实是 `*option.GroupDNSServerOptions`、`Servers == [upstream-a, upstream-b]`、`Mode == "stable"`、`Final == "grouped"`。
2. **构造与启动**：`DNSTransportRegistry()`（include 的那个注册表）+ `dns.NewTransportManager` + 逐个 `Create` + `Start(Initialize)`/`Start(Start)`。断言 `manager.Default()` 的 tag 是 `grouped`、`Type()` 是 `group` —— 即 `final` 真的落在组上，而不是被 passthrough 到某个成员。
3. **真实查询**：3 条 UDP 查询打到两个**真实回环 UDP DNS 服务器**（各自固定 A 记录）。
   - 断言 3 条查询全部由**同一个成员**应答（stable 粘滞），且答案正是该成员的记录 —— 这就是"组做了选择并记住"的可观测形式；
   - 断言 `adapter.DialPath.Result().TransportGroup == "grouped"` 且 `TransportMember` 非空且 3 次一致 —— 生产诊断面（daemon 消费）自己记录了"哪个成员服务了这次查询"；
   - 断言 3 条查询合计**恰好 3 次**上游交换、另一成员 0 次 —— 没有 fan-out、没有重复查询。
4. 组选择之外还顺带钉住了两个后续易漂移点：组以 tag 解析成员（`Dependencies`/Start 依赖序）与 `mode` 字符串的默认/校验路径（`"stable"` 显式给值）。

### 3.4 假边界 / 敏感性

- 假：只有**DNS 上游**（两个 `mDNS.Server` 回环 UDP，记录收到次数并回固定 A）。JSON 解码、注册表、manager、组选择、udp transport、socket、dial-path 记录全是生产代码。
- 变异（`-overlay` 删掉 `include/registry.go` 的 `dnsgroup.RegisterTransport(registry)`）：用例 FAIL，报 `dns.servers[0]: unknown transport type: group`（`b2-g11-dsrt-RT08-evidence.log`）—— 证明测的正是 include 的注册，而不是组包自己 `RegisterTransport` 的单测。

### 3.5 回归

| 命令 | 退出码 | 命中 |
| --- | ---: | --- |
| `go test -tags "$tags" -count=1 -v ./dns/transport/group/... ./include/...` | **0** | **43 PASS / 0 FAIL / 0 SKIP**（`group ok 0.919s`、`include ok 0.121s`，`b2-g11-dsrt-RT08.log`） |
| `go vet -tags "$tags" ./include/` | **0** | 无输出 |
| `gofmt -l include` | **0** | 无文件 |

### 3.6 边界

- 只驱动 `stable` 模式的一条真实查询链；`fastest`/`parallel` 的模式语义已有 `dns/transport/group` 自己的用例（`election_test.go`/`fan_test.go`），不重复。
- `final` 之外的**规则引用**（`route.rule` 里 `action: resolve` + `server: grouped`）不在本行：那是规则层解析，已有 `dns/router` 用例；本行按 acceptance 只到 `dns.final`。
- 没有起完整 `Box`（`box.go`）；acceptance 只要求 `./dns/transport/group/... ./include/...`，且 `include.Context` 已经是 Box 安装的那套注册表。

---

## 4. `g11-dsrt/RT09` — MASQUE 端点代际恢复

### 4.1 入口与两条风险

| 项 | 值 |
| --- | --- |
| work_pkg | `WP-NET-EPOCH` |
| 入口 | `protocol/masque/client.go:712 InterfaceUpdated` → `:714 generation.NetworkChanged`（`common/runtimecoord/generation_gate.go:142`）→ `:722 resetForNetworkChange` → `:723 c.client.RestartSession()`（`transport/masque/client.go:576`）→ `c.httpClient.ResetConnections()`（`transport/http/client.go:821`）→ `resetHTTP3Verdict()`（`:545`，清 `http3Broken`/`http3Backoff`）+ `networkEpoch.Add(1)` |
| 风险 (a) | 判决复位只在 `transport/http` 与 `ManagedTransport` 层被验证，**隧道端点自身没有代际断言** |
| 风险 (b) | 该动作由 `route/network.go:1826 notifyNetworkChangeListeners` 触发，而 DS09 的提前 return 会让整个 listener 相位**不发生** —— 端点级测试若直调 `resetForNetworkChange` 或不经 coordinator，会在 DS09 未修的树上假绿 |

### 4.2 缺口（实测）

```text
git grep -n -E 'func \(c \*Client\) HTTP3Verdict' e63ffd175          -> exit 1
git grep -n -E 'TestANetworkGeneration|HTTP3Verdict\(\)' e63ffd175 -- protocol/masque -> exit 1
（注：宽松 grep 'HTTP3Verdict' 会命中未导出的 resetHTTP3Verdict，已用精确模式区分，见 evidence log）

已有的唯一端点代际用例 gate_routing_test.go:25 用的是 FAKE action（resets.Add(1)），
所以它证明"gate 会按代际合并通知"，不证明"真实动作 = 重建会话 + 清 H3 判决"。
```

### 4.3 本轮用例 + 组合论证

`protocol/masque/generation_recovery_test.go` · `TestANetworkGenerationClearsTheEndpointHTTP3Verdict`

- **真实端点**：`buildTestEndpointIn`（`newTestRegistryContext` + `service.ContextWith[*runtimecoord.Coordinator]`）建立真实 `ClientEndpoint`，`endpoint.generation != nil`（没有 coordinator 时 gate 为 nil，测试会先失败）；服务器是 `127.0.0.1:443`（无人监听），H3 尝试本地快速失败，不碰外网。
- **判决是怎么"先有"的**：不直接写字段，而是走**生产失败路径** `httpClient.OpenTunnel(ctx, "connect-ip", "/")` —— HTTP/3 尝试失败 → `openTunnel` 的 `ErrHTTP3Unavailable`/窗口过期分支 → `markHTTP3Broken`。随后断言 `HTTP3Verdict().BrokenUntil` 非零、`Backoff` 非零（这 3.00s 就是真实 H3 setup 窗口的代价），否则"清空"是空断言。
- **代际驱动与 route 同形**：`coordinator.Advance(1)` 先发布代际，再 `InterfaceUpdated`，且 context 用 `context.WithTimeout(context.WithoutCancel(base), 5s)` —— 正是 `notifyNetworkChangeListeners`（`route/network.go:1821-1830`）的形状。
- 断言：
  1. `BrokenUntil` 归零、`Backoff` 归零（"判决/阶梯不得活过它描述的那张网"）；
  2. `NetworkEpoch` 恰好 +1 —— 一次代际 = 一次 `RestartSession` = 一次 `ResetConnections`（真客户端的可观测计数替代 fake client 计数器：这里没有引入任何假 client，反而更强）；
  3. 同代重复通知：epoch 不变（重复的一次破坏性动作会关掉第一次刚建好的会话）；
  4. 新代（`Advance(2)`）：再 +1（恢复不是一次性）。
- **与 DS09 的组合**：settle 路径本身由 `route.TestPlatformInterfaceMetadataMissStillSettlesTheTransition`（3189bddd3 带入，已实测在 `./route/...` 全绿内）钉住"listener 相位每代恰好一次"；本用例钉住"该相位调用的真实动作正确"。二者缺一不可 —— 单独任一个都会在另一处的缺陷上保持绿。

### 4.4 产品侧唯一改动：`Client.HTTP3Verdict()`

`transport/http/client.go` +36 行，是一个**只读诊断访问器**：

```go
type HTTP3Verdict struct { BrokenUntil time.Time; Backoff time.Duration; NetworkEpoch uint64 }
func (c *Client) HTTP3Verdict() HTTP3Verdict
```

- 为什么必须加：`http3Broken`/`http3Backoff`/`networkEpoch` 全部未导出，`protocol/masque` 的测试**没有任何**现成观测面能跨层断言"判决被清"（`HTTP3ConnectionState()` 报的是"当前有没有活的 H3 连接"，与记忆判决无关）。本仓已有同类诊断面的先例（`MultiplexEnabled`、`ActiveLoops`、`ResidencyLedger`、`QueueSnapshot`）。
- 风险控制：只读；无锁（三个字段本来就是 atomic 读）；不参与任何决策；无 build tag 依赖（`with_quic` 与非 `with_quic` 都能编译，已实测 `go build ./transport/http/` 无 tag 通过）；`source_stub.go` 不需要改。
- 未做的事（刻意）：没有把 `client *masque.Client` 改成接口、没有引入 fake client、没有给 `restartSession` 加钩子。

### 4.5 假边界 / 敏感性

- 假：**没有假件**。端点、client、HTTP 客户端、coordinator、gate 全是生产对象；"失败"来自真实的回环端口关闭。
- 变异 1（`-overlay` 把 `resetForNetworkChange` 改成 no-op）：FAIL，`the HTTP/3 verdict outlived the network it described`。
- 变异 2（`-overlay` 让 `InterfaceUpdated` 绕过 gate 直调动作）：FAIL，`a second destructive pass for one generation...`（epoch 2 ≠ 1）。

### 4.6 回归

| 命令 | 退出码 | 命中 |
| --- | ---: | --- |
| `go test -tags "$tags" -count=1 -v ./protocol/masque/... ./route/...` | **0** | **1210 PASS / 0 FAIL / 7 SKIP**（`b2-g11-dsrt-RT09.log`；7 个 SKIP 均为既有的构建/环境 opt-in） |
| `go test -tags "$tags" -count=1 ./transport/http/` | **0** | `ok ... 77.231s`（`b2-g11-dsrt-RT09-transport-http.log`）—— 访问器与判决路径的宿主包全量回归 |
| `go vet -tags "$tags" ./protocol/masque/ ./transport/http/` | **0** | 无输出 |
| `gofmt -l protocol/masque transport/http` | **0** | 无文件 |
| `go build ./transport/http/`（无 tag） | **0** | 访问器不依赖 `with_quic` |

### 4.7 边界

- 用例断言的是"**会话重建被请求且判决被清**"，不是在真实 QUIC 服务器上看到第二条隧道起来（那需要真实 MASQUE 对端）。`RestartSession` 在无活跃会话时的全部可观测副作用就是 `ResetConnections`，而它正是清判决的那一步 —— 这条链上每一环都有实测，没有假设。
- 用例依赖 `with_quic`（`$tags` 已含）；若用无 `with_quic` 的 profile 跑，`requireHTTP3Client` 会 SKIP（既有约定：H3 客户端未编译进来时构造函数按设计拒绝）。本行证据是在含 `with_quic` 的 `DEFAULT_BUILD_TAGS_OTHERS` 下取得的，`SKIP=0`（RT08）与 `SKIP=7`（route 既有）都不含本用例。

---

## 5. 复跑清单（逐行可直接粘贴）

```powershell
$env:PATH = "C:\Deepseek\.tools\go1.27.4\go\bin;" + $env:PATH
$env:GOMODCACHE='D:\Go\mod-cache'; $env:CGO_ENABLED='0'
cd C:\Deepseek\.worktrees\b-route
$tags = (Get-Content release\DEFAULT_BUILD_TAGS_OTHERS -Raw).Trim()

# DS02 + RT07（同一包，同一命令）
go test -tags "$tags" -count=1 -v ./protocol/group/
go vet -tags "$tags" ./protocol/group/
gofmt -l protocol/group

# RT08
go test -tags "$tags" -count=1 -v ./dns/transport/group/... ./include/...
go vet -tags "$tags" ./include/
gofmt -l include

# RT09
go test -tags "$tags" -count=1 -v ./protocol/masque/... ./route/...
go test -tags "$tags" -count=1 ./transport/http/
go vet -tags "$tags" ./protocol/masque/ ./transport/http/
gofmt -l protocol/masque transport/http

# 缺口/变异证据（4 行各一份）
Get-Content "C:\Deepseek\.codex-collab\JiejieBox-三项工作统筹-2026-12-05\audit\log\b2-g11-dsrt-DS02-evidence.log"
Get-Content "C:\Deepseek\.codex-collab\JiejieBox-三项工作统筹-2026-12-05\audit\log\b2-g11-dsrt-RT07-evidence.log"
Get-Content "C:\Deepseek\.codex-collab\JiejieBox-三项工作统筹-2026-12-05\audit\log\b2-g11-dsrt-RT08-evidence.log"
Get-Content "C:\Deepseek\.codex-collab\JiejieBox-三项工作统筹-2026-12-05\audit\log\b2-g11-dsrt-RT09-evidence.log"
```

变异用的 overlay 与变异源文件保留在 worktree 之外：`C:\Deepseek\.evidence-b-route\{ds02-mutant,rt07-mutant,rt08-mutant,rt09-mutant,rt09-mutant2}\`（`overlay.json` + 变异副本），提交后的树里没有任何 `*_mutant*` 文件。

## 6. 提交清单（每行一个提交，分支 `fix/b-route`，base `e63ffd175`）

```text
341f41a0c fix(masque): expose and pin the endpoint H3 verdict across a generation (g11-dsrt/RT09)
d5358cae4 test(include): drive a DNS group from JSON config to a live query (g11-dsrt/RT08)
1df7c6fa7 test(group): pin the forced health round a demotion asks for (g11-dsrt/RT07)
ca62afa30 test(group): pin URLTest parallel-candidate forwarding (g11-dsrt/DS02)
```

每个提交消息都写明：锁定的断言、旧缺口（含在 `e63ffd175` 上的 grep 退出码）、改动、假边界、变异敏感性、复跑命令。

## 7. 诚实边界（本轮不做 / 不声称）

1. **只到本机单测/包级集成**：4 行都无真机、无外网对端、无 CI 云端运行。"PASS" 仅指上述命令在本机 `go1.27.4 windows/amd64` 上的真实退出码 0 与命中数。
2. **RT09 没有真实 MASQUE 服务端**：没有观察到"第二条隧道在 QUIC 上真的建立"，只观察到"重启被请求恰好一次 + 判决被清"。若需要真实重连证据，属设备/对端条件（`BLOCKED_BY_ENVIRONMENT` 级）。
3. **RT07 没有断言"这一轮的结果如何改变下一次选择"**：那是 URLTest 收敛语义，别处已有用例；本行只补账本点名的"ledger → 轮次"这一跳。
4. **DS02 与旧审 P1 `DS-02` 无交集**：本轮未改 `loadbalance_failover.go` 一行，也未复核 `impl-ds02` 的既有证据（那不在本批 4 行内）。
5. **账本改判不在本批**：本文件给出改判所需字段与证据路径；`seeds-all.tsv` / `owners.tsv` 的状态与 `needs_work` 由账本 owner 统一改，本批不动封包内文件。
6. **未提交/未推送**：按要求只做到 worktree 分支提交，未 push、未 merge、未改主 checkout；主仓 `git status` 与 HEAD 与开工前一致。
