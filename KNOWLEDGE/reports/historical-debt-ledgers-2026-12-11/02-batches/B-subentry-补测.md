# B-subentry 补测（Codex 第 1 轮 B-EVID-01 四条原验收入口）

- 基线与分支：`1836b168073427418bcba4f83bf538cba9784064` → 分支 `fix/b-subentry`，HEAD = `28753799b`（4 个提交，未 push、未 merge、未改主 checkout / `integ-1205` / 依赖仓）。
- 工作树：`C:\Deepseek\.worktrees\b-sub`（从正式候选建，工作区干净）。
- 环境：Windows/amd64；`C:\Deepseek\.tools\go1.27.4\go\bin\go.exe`（go1.27.4）；`GOMODCACHE=D:\Go\mod-cache`；`CGO_ENABLED=0`。
- tag：`$tags = release/DEFAULT_BUILD_TAGS_OTHERS`（route/masque/fakeip/boxdd/daemon 用）；`$win = release/DEFAULT_BUILD_TAGS_WINDOWS`（libbox 用；含 `with_clash_api`、`with_quic`、`with_purego`）。
- 改动规模：6 个文件、846 行新增、0 行删除；**没有修改任何既有断言、没有删除测试、没有为了过关加 `t.Skip`**。
- 判定口径：`CLOSED_BY_THIS_WORK` = 原验收入口已用真实生产链跑通并有红/绿/变异证据；`NEEDS_HOST` = 本机不可达，已给出最小验收动作。

## 0. 结论总表

| 组 / id | 原验收入口缺口 | 本轮判定 | 提交 |
| --- | --- | --- | --- |
| g11-dsrt / RT09 | 从真实 route settle 经 listener 到**同一个** MASQUE endpoint | **CLOSED_BY_THIS_WORK** | `ef0ea5a94` |
| g13-obct / CT07 | 真实 daemon+client gRPC 上注入一次**快照缺片**并触发 resync | **CLOSED_BY_THIS_WORK** | `96ae14c9c` |
| g13-obct / CT03（libbox 面） | 失败回滚后 libbox 消费面读到恢复信息 | **CLOSED_BY_THIS_WORK** | `28753799b` |
| g13-obct / CT03（boxdd 面） | 失败回滚后 boxdd 侧读取恢复信息的 RPC | **CLOSED_BY_THIS_WORK** | `28753799b` |
| g13-obct / CT03（Apple UI 面） | macOS GUI 显示同一次恢复 | **NEEDS_HOST**（需 macOS 宿主 + 已签名客户端） | — |
| g9-stqmh / MH03 | 删除仍被活动客户端使用的 cache 文件 | **CLOSED_BY_THIS_WORK** | `a84461577` |

原始日志全部在 `...\audit\log\bs-*.log`（完整、未截断）。缺口存在性证明见 `bs-gap-proof.log`：
在基线 `1836b1680` 上 `git grep` 六个新用例名/新诊断均为空（exit=1）；
`protocol/masque` 下唯一的 `HTTP3Verdict` 命中是旧用例直接读**私有** `httpClient`，端点本身没有该诊断面。

---

## 1. g11-dsrt / RT09 — 真实 route settle → listener → 同一个 MASQUE endpoint

### 1.1 缺口（本轮开工前）

账本 acceptance 要「从真实 route settle 经 listener 到同一个 MASQUE endpoint」。两半各自绿、但没有联合：

- `protocol/masque/generation_recovery_test.go` 自己调 `InterfaceUpdated`（不经过 route）；
- `route.TestPlatformInterfaceMetadataMissStillSettlesTheTransition` 的 listener 是 stub（不接真实 endpoint）。

所以「listener 相位不执行 / 不发布代 / 不调 endpoint」的树上，旧目标仍然绿。**这不是推测**：用 `-overlay` 复现 DS09 早期 return 后，旧目标 `TestANetworkGenerationClearsTheEndpointHTTP3Verdict` PASS，新联合用例 FAIL（见 1.4）。

### 1.2 真实入口（file:line）

| 环节 | 位置 |
| --- | --- |
| 平台接口事件 | `route/network.go:2015 notifyInterfaceUpdate` |
| 更新体 | `route/network.go:2096 updateInterface`（含 DS09 的 metadata-miss 收敛分支） |
| 一次性 settle | `route/network.go:1738 performTransitionLocked` → `:1748` → `:1750 commitTransition` |
| listener 相位 | `route/network.go:1786 notifyNetworkChangeListeners` → `:1829 listener.InterfaceUpdated(phaseContext)` |
| 代发布 | `route/network.go:1446 r.runtimeCoordinator.Advance(claimed)`（`beginTransition`，先发布后 listener） |
| endpoint listener | `protocol/masque/client.go:712 InterfaceUpdated` → `:714 generation.NetworkChanged` |
| 代门 | `protocol/masque/client.go:375 runtimecoord.NewGenerationGate(...)` |
| 动作 | `protocol/masque/client.go:723 resetForNetworkChange` → `transport/masque/client.go:576 RestartSession` → `transport/http/client.go:857 ResetConnections` → `:545 resetHTTP3Verdict` + `networkEpoch.Add(1)` |

用例：`route/network_masque_endpoint_join_test.go:91`
`TestAPlatformHandoverSettlesTheSameMASQUEEndpoint`

- 复用 route 既有 `newPlatformSettleHarness`（`route/network_platform_transition_settle_test.go:159`），把 `settleSignalOutbound` 换成真实 `masque.ClientEndpoint`，并把 `manager.runtimeCoordinator` 与 endpoint 设为**同一个** `runtimecoord.Coordinator`；
- endpoint 由生产构造器 `masque.NewClientEndpoint` 建（coordinator 经 `service.FromContext` 注入，与生产一致）；
- 认证/失败路径是真实的：`StartStateInitialize` + `StartStatePostStart` 启动会话循环 → `transport/http OpenTunnel` 对 `127.0.0.1:443` 失败 → `markHTTP3Broken`（不是直接写字段）；
- 事件是真实平台 handover（metadata-miss 形态：先 claim、后才发现平台列表不描述新接口，正是 DS09 路径）。

新增只读诊断面：`protocol/masque/client.go:1224 ClientEndpoint.HTTP3Verdict()`
理由：清判决发生在 endpoint 自己的 HTTP client 里，触发者是 route listener 相位，而 route 层只持有 endpoint；没有这个只读观测就只能直调内部。它不参与任何决策，语义与 `transport/http/client.go:821 HTTP3Verdict` 相同。

### 1.3 断言

1. 一次 route settle：`NetworkTransitionStable()==true`、`NetworkResetGeneration()==1`、`router.ResetNetwork` 恰好 1 次；
2. **同一个** endpoint：`BrokenUntil.IsZero()`、`Backoff==0`、`NetworkEpoch == 起始值+1`；
3. 同代重复通知（不再 `Advance` 的第二次 `InterfaceUpdated`）不再 `+1`。

### 1.4 红证 / 绿证 / 变异对照

| 证据 | 命令要点 | 结果 | 日志 |
| --- | --- | --- | --- |
| 绿（连跑 5 次） | `go test -tags $tags -count=5 -v -run TestAPlatformHandoverSettlesTheSameMASQUEEndpoint ./route` | 5/5 PASS，exit 0 | `bs-rt09-green-count5.log` |
| **缺口红证**：DS09 回归（metadata-miss 处 `return`） | 旧目标 `./protocol/masque -run TestANetworkGenerationClearsTheEndpointHTTP3Verdict` | **PASS**（旧目标看不见 route） | `bs-rt09-oldtarget-under-ds09.log` |
| 同上 | 新联合用例 | **FAIL**：10s 内 listener 相位从未到达 endpoint | `bs-rt09-join-under-ds09-red.log` |
| 变异：`ResetConnections` 保留 epoch 但不清判决 | `-overlay .../http-no-verdict-reset.go` | **FAIL**：verdict 仍 armed | `bs-rt09-join-no-verdict-red.log` |
| 变异：`InterfaceUpdated` 绕过 generation gate | `-overlay .../masque-bypass-gate.go` | **FAIL**：重复通知后 epoch 2 ≠ 1 | `bs-rt09-join-bypass-gate-red.log` |
| 变异：`beginTransition` 不 `Advance`（只 claim 不发布代） | `-overlay .../network-no-advance.go` | **FAIL**：endpoint 从未复位 | `bs-rt09-join-no-advance-red.log` |
| 回归 | `go test -tags $tags -count=1 -v ./protocol/masque/... ./route/...` | **1214 PASS / 0 FAIL / 7 SKIP**，exit 0 | `bs-rt09-regression-masque-route.log` |

### 1.5 那 7 个 SKIP 探针是什么（与 RT09 无关）

`./protocol/masque/... ./route/...` 的 7 个 SKIP 全部是**既有的采样/成本探针**，靠环境变量 opt-in，不是 `requireHTTP3Client`，也不属于 RT09：

| 探针 | skip 条件 |
| --- | --- |
| `TestEndpointPhaseCost`、`TestEndpointScaleCost`（`protocol/masque/cost_phase_test.go`） | `JJB_COST!=1` |
| `TestRetirementReleaseNextUseCost`（`protocol/masque/release_cost_test.go`） | `JJB_W4_COST!=1` |
| `TestDeviceCapabilityProbe`、`TestDeviceTransitionProbe`（`route/device_capability_probe_test.go`） | `DSH_DEVICE_PROBE==""` |
| `TestBuildPressureSample`（`route/rule/build_pressure_sample_test.go`） | `SING_BOX_PERF_CORPUS==""` |
| `TestRuleSetScaleCensusLarge`（`route/rule/rule_set_scale_census_test.go`） | scale census 环境变量为空 |

本轮 RT09 目标用例在这 7 个之外，`-run` 命中 1/1、SKIP=0。`requireHTTP3Client` 型 SKIP 只存在于 masque 既有 H3 集成测试；本联合用例按同一约定在**无 `with_quic` profile** 下会 skip（`requireJoinHTTP3Client`，`route/network_masque_endpoint_join_test.go:58`），但验收命令使用含 `with_quic` 的 `DEFAULT_BUILD_TAGS_OTHERS`，实测 0 SKIP。没有用它绕过任何断言。

### 1.6 仍需宿主 / 真实对端点

- 本用例断言的是「route settle 使同一个 endpoint 的会话重启被请求且 HTTP/3 判决被清」，**没有**真实 MASQUE 服务端来观察「第二条隧道在 QUIC 上真的建立」。真实重连需要 MASQUE 对端（设备/对端条件），与本行 unit 层入口分开记账。

---

## 2. g13-obct / CT07 — 真实 daemon+client 的快照缺片注入

### 2.1 缺口

原有 5 条 fragment 用例用的是 `fragmentScriptDaemon`（手写 `ConnectionEvents` 的脚本服务）：
它们证明分片状态机，但**产品里没有任何东西真正生成这些分片**（没有 Box、没有 trafficcontrol.Manager、没有真实快照编码器）。"真实 gRPC 缺片注入"这一入口未做。

### 2.2 真实入口（file:line）

| 环节 | 位置 |
| --- | --- |
| in-process 生产链夹具 | `experimental/libbox/connection_silent_tail_test.go:115 startSilentTailDaemon`（真 Box + 真 `daemon.StartedService` + 真 `trafficcontrol.Manager`） |
| 真实 gRPC server | `experimental/libbox/bridge_compat_test.go:39 bridgeTestServer`（loopback TCP + `grpc.NewServer`） |
| 真实快照生成/分片 | `daemon/started_service.go:1596 buildInitialConnectionState`、`:1609 sendConnectionSnapshot`、`daemon/connection_snapshot.go:19 snapshotFragmentBudget=1<<20`、`:23 chunkConnectionEvents` |
| 真实客户端 | `experimental/libbox/command_client.go:723 handleConnectionsStream` → `consumeConnectionsStream`；`experimental/libbox/connection_snapshot.go` 组装 |
| 注入点 | 新测试在 `SubscribeConnections` 外包一层，只丢**第 1 次订阅**的 part 2（`Send` 返回 nil 但不转发） |

用例：`experimental/libbox/connection_snapshot_live_loss_test.go:125`
`TestARealSnapshotLosingOnePartResyncsOverRealGRPC`

### 2.3 断言

真实交换记录（每次运行都打印）：`records=700 parts=3 dropped=1 subscriptions=2 batches=1`。

- 快照确实被切成多片（`parts > 1`），否则注入的"缺片"没有意义；
- 第 1 次订阅**没有**把半截 baseline 交给消费者；
- 客户端经真实 gRPC 开了第 2 次订阅（resync），表收敛到 manager 保留的 700 条 closed 记录；
- 交付批次是**一个**逻辑 Reset，`Resynced==true`、`Dropped==0`；
- `connections.NeedsResync()==false`（修复完成而不是"仍需要"）。

### 2.4 红证 / 绿证 / 变异对照

| 证据 | 命令要点 | 结果 | 日志 |
| --- | --- | --- | --- |
| 绿（连跑 3 次） | `go test -tags $win -count=3 -v -run TestARealSnapshotLosingOnePartResyncsOverRealGRPC ./experimental/libbox` | 3/3 PASS，exit 0 | `bs-ct07-green.log` |
| 变异：组装器接受缺片（去掉 part 连续性检查） | `-overlay .../snapshot-accept-gap.go` | **FAIL**：从未开第 2 次订阅 | `bs-ct07-mut-accept-gap-red.log` |
| 变异：缺片时不再 resubscribe（`return false`） | `-overlay .../client-no-resubscribe.go` | **FAIL**：从未开第 2 次订阅 | `bs-ct07-mut-no-resubscribe-red.log` |
| 变异：修复批次不置 `Resynced` | `-overlay .../client-no-resynced-marker.go` | **FAIL**：Resynced 断言红 | `bs-ct07-mut-no-resynced-red.log` |
| 回归（原 acceptance 5 例 + 新例） | `-run 'TestAMultiPartSnapshot...|TestAnInterrupted...|TestAMissing...|TestAnIncrement...|TestAnOldConsumer...|TestARealSnapshot...'` | **6/6 PASS**，exit 0 | `bs-ct07-acceptance.log` |
| 回归（连接/快照/订阅相关子集） | `-run 'Snapshot|Resync|Connection|Subscription'` | **56 PASS / 0 FAIL / 0 SKIP** | `bs-ct07-related-regression.log` |

### 2.5 仍需宿主 / 边界

- 这是 **in-process daemon service + 真实 gRPC loopback + 真实 client**（任务书允许 "in-process server/client 或 experimental/libbox 的 RPC 测试基座"）。没有另起一个独立 daemon 进程；如需进程外复跑，最小动作是把同一 wrapper 挂到 `boxdd run --listen` 的 `StartedService` 前面。
- 文件带 `//go:build with_clash_api`（与既有全链路测试同因：Box 只在 Clash API 配置下装 traffic manager）；验收使用 `DEFAULT_BUILD_TAGS_WINDOWS`，0 SKIP。

---

## 3. g13-obct / CT03 — 恢复后的四消费面（gRPC / boxdd / libbox / Apple UI）

### 3.1 缺口

原 acceptance 要"gRPC/boxdd/libbox/Apple UI 四个消费面都读到恢复状态"。已有：daemon 单测 + gRPC 读路径。
缺：boxdd 与 libbox 的**同一故障回滚后的恢复信息消费**。旧证据只到源码核对；`configuration_bridge_test.go` 用 stub 返回手写 `"null"`，`TestProductConfigurationRPCs` 只断言 fresh daemon 为 null、从不制造恢复。

### 3.2 真实入口（file:line）

| 面 | 入口 |
| --- | --- |
| 恢复事件本体 | `daemon/config_recovery.go:196 recordConfigRecovery`、`:36 ConfigRecoveryInfo`、`:47 LastConfigRecovery` |
| gRPC RPC | `daemon/started_service.go:2012 GetLastConfigRecovery`（`daemon/started_service.proto:39`） |
| libbox 消费 | `experimental/libbox/command_client.go:1328 CommandClient.GetLastConfigRecovery` |
| boxdd 启动路径 | `experimental/boxdd/server.go:262 ConfigureConfigRecovery` → `:289 StartOrReloadService` → `:290 LastConfigRecovery`（产品日志） |
| boxdd 注册的 RPC | `experimental/boxdd/server.go:95 daemon.RegisterStartedServiceServer(d.server, d.startedService)` |

用例：

- `experimental/libbox/config_recovery_consumption_test.go:84`
  `TestLibboxReadsTheRecoveryOfARealFailedStart`
- `experimental/boxdd/config_recovery_consumption_test.go:64`
  `TestBoxddServesTheRecoveryOfItsOwnStartPath`

两者都走同一个真实故障序列：好文档成功启动并提交为 last-good → 下一个文档能 parse 但在建 Box 时失败 → 回滚到 stored 文档并记录 recovery。**不是**直接写 `lastConfigRecovery` 字段。

### 3.3 断言

- 失败前同一个消费入口读到 JSON 字面量 `"null"`（消费者必须能区分"没恢复"）；
- 失败后读到非 null 的 `daemon.ConfigRecoveryInfo`：`FailedRevision` / `ActiveRevision` 与同一事件 `LastServiceChange()` 的 `Plan.TargetRevision` / `ActiveRevision` 一致，`Error` 非空、`Time` 非零；
- boxdd 侧额外断言产品启动路径自己观测到了恢复（`LastConfigRecovery() != nil`、`Status==Recovered`），且 RPC 读到的是**同一事件**；
- boxdd 运行日志出现产品原文：`configuration recovered after a failed start: ... running revision ... instead of ...`。

### 3.4 红证 / 绿证 / 变异对照

| 证据 | 命令要点 | 结果 | 日志 |
| --- | --- | --- | --- |
| 绿（libbox） | `go test -tags $win -count=1 -v -run TestLibboxReadsTheRecoveryOfARealFailedStart ./experimental/libbox` | 1/1 PASS | `bs-ct03-libbox-green.log` |
| 绿（boxdd） | `go test -tags $tags -count=1 -v -run TestBoxddServesTheRecoveryOfItsOwnStartPath ./experimental/boxdd` | 1/1 PASS | `bs-ct03-boxdd-green.log` |
| 变异：`recordConfigRecovery` 变 no-op（恢复发生但无人记录） | 同一 `-overlay` 跑两例 | libbox **FAIL**（返回 null）、boxdd **FAIL**（启动路径未记录） | `bs-ct03-libbox-mut-red.log`、`bs-ct03-boxdd-mut-red.log` |
| 回归（boxdd 整包） | `go test -tags $tags -count=1 ./experimental/boxdd` | ok（exit 0） | `bs-ct03-boxdd-package.log` |
| 回归（libbox：新例 + 既有两个 configuration bridge 用例） | `-run 'TestLibboxReads...|TestCommandClientCarriesConfigurationDocuments|TestCommandClientTreatsAnOldKernelAsUnavailable'` | 3/3 PASS | `bs-ct03-libbox-bridge.log` |
| 回归（daemon recovery 套件） | `go test -tags $tags -count=1 ./daemon -run 'Recovery|Recover'` | ok，19.2s（exit 0） | `bs-ct03-daemon-recovery.log` |

### 3.5 Apple UI 面（NEEDS_HOST）

本机（Windows）不可做，**未做，不判 PASS**。最小验收动作（需 macOS 宿主 + 已签名客户端）：

1. 用同一序列制造一次恢复（好配置启动 → 失败配置提交触发回滚）；
2. 打开 GUI 的配置/状态页，确认显示恢复事件：失败 revision、当前运行 revision、失败原因；
3. 在同一页确认"未恢复"状态（新启动、无恢复）与"恢复"状态可区分；
4. 截图 + 记录 `GetLastConfigRecovery` 返回的同一 JSON（本文件 3.3 已把该 JSON 的字段和值断言死，Swift 层解析的就是它）。

---

## 4. g9-stqmh / MH03 — 删除仍被活动客户端使用的 cache 文件

### 4.1 缺口

账本 notes 原文是「清空仍被使用的缓存文件」的文件级交错没有专门用例；上一轮已证明 `store_test.go:154/:107` 覆盖了"写盘中途退出→重启不把旧地址当新"，但**没有**覆盖"文件本身被删除时客户端还持有地址"（mihomo#3313 形态）。

### 4.2 真实入口（file:line）

| 环节 | 位置 |
| --- | --- |
| store 启动（读 metadata → 记 retirement → `FakeIPReset` → `resumeAfterLedger`） | `dns/transport/fakeip/store.go:112 Start`、`:128-190`、`:319 resumeAfterLedger` |
| store 关闭（写 cursor） | `dns/transport/fakeip/store.go:231 Close` |
| 真实存储 | `experimental/cachefile`（真实 bbolt 文件，不是 stub） |
| reset 清空映射 | `experimental/cachefile/fakeip.go FakeIPReset`（删 `bucketFakeIP`/domain 桶，保留 `bucketFakeIPRetired`） |
| 活读路径 | 同文件 `FakeIPLoad`（pending map + 磁盘） |

用例：`dns/transport/fakeip/store_live_cache_deletion_test.go:86` / `:140`

1. `TestADeletedCacheFileWhileTheStoreIsLiveIsABoundedFailure` —— 文件在 store 打开期间被删（活动客户端持有地址）。
2. `TestADeletedCacheFileBetweenGenerationsDoesNotReissueAHeldAddress` —— 两代之间清空文件（reload/清缓存），下一代在**新文件**上启动。

### 4.3 断言

- 不崩溃：两例都不 panic；
- 有界错误：Windows 上删除被 OS 拒绝（sharing violation，写进日志 `deleting the open cache file reported: ... being used by another process`），store 继续可读可分配、`Close` 仍成功；POSIX 分支（unlink 后句柄继续服务）代码同样保留断言；
- **不把旧地址当新地址**：新代 `Create` 不得重发 held 地址（实测会重发 `198.18.0.2` 的变异见 4.4）；`Lookup(held)` 若命中只能是**旧**域名，绝不可是新域名；
- 归属证据仍在：`ledger.Issued(held)==true`，`RetiredAddresses()` 覆盖 held，route 因此可拒绝而不是把旧地址当普通字面量去拨。

### 4.4 红证 / 绿证 / 变异对照

| 证据 | 命令要点 | 结果 | 日志 |
| --- | --- | --- | --- |
| 绿 | `go test -tags $tags -count=1 -v -run 'TestADeletedCacheFile' ./dns/transport/fakeip` | 2/2 PASS | `bs-mh03-green.log`（含 Windows 删除被拒原文） |
| 变异：`CacheFile.FakeIPLoad` 不再服务 pending（未 flush）映射 | `-overlay .../cachefile-no-pending-read.go` | **FAIL**：活映射丢失 | `bs-mh03-mut-live-read-red.log` |
| 变异：`resumeAfterLedger` 忽略 ledger | `-overlay .../fakeip-ignore-ledger.go` | **FAIL**：重发 `198.18.0.2`（held） | `bs-mh03-mut-ignore-ledger-red.log` |
| 回归（acceptance 正则） | `-run 'Reload|Overlap|DeletedCacheFile'` | **7/7 PASS** | `bs-mh03-acceptance-regex.log` |
| 回归（整包，含子测试） | `go test -tags $tags -count=1 -v ./dns/transport/fakeip` | **23 PASS / 0 FAIL / 0 SKIP** | `bs-mh03-whole-package.log` |
| 回归（真实存储包） | `go test -tags $tags -count=1 ./experimental/cachefile` | ok，2.6s | `bs-mh03-cachefile-regression.log` |

### 4.5 仍需宿主 / 保持的边界

- **跨进程 + 文件已删除 + 无 cache file** 时仍没有任何磁盘证据（ledger 随进程消亡）。这是 `Store.recordRetiredRanges` 已写明的边界，本项不声称关闭它；本项关闭的是「同一进程内 reload/清空文件 + 活客户端持有地址」。
- POSIX 删除成功分支在 Windows 上无法执行（本机走的是"删除被拒"分支）；代码保留了两个分支的断言，Linux/macOS 复跑同一命令即可覆盖另一分支。

---

## 5. 提交与复跑

```text
28753799b test(obct): read a real failed start's recovery from the libbox and boxdd consumers (g13-obct/CT03)
96ae14c9c test(libbox): lose one part of a real daemon snapshot over real gRPC (g13-obct/CT07)
a84461577 test(fakeip): pin a cache file deleted while a live client holds an address (g9-stqmh/MH03)
ef0ea5a94 test(route): join a real interface settle to the same MASQUE endpoint (g11-dsrt/RT09)
```

```powershell
cd C:\Deepseek\.worktrees\b-sub
$env:GOMODCACHE='D:\Go\mod-cache'; $env:CGO_ENABLED='0'
$go='C:\Deepseek\.tools\go1.27.4\go\bin\go.exe'
$tags=(Get-Content release\DEFAULT_BUILD_TAGS_OTHERS -Raw).Trim()
$win=(Get-Content release\DEFAULT_BUILD_TAGS_WINDOWS -Raw).Trim()

# RT09
& $go test -tags $tags -count=1 -v -run 'TestAPlatformHandoverSettlesTheSameMASQUEEndpoint' ./route
& $go test -tags $tags -count=1 -v ./protocol/masque/... ./route/...

# MH03
& $go test -tags $tags -count=1 -v -run 'TestADeletedCacheFile' ./dns/transport/fakeip
& $go test -tags $tags -count=1 -v ./dns/transport/fakeip

# CT07
& $go test -tags $win -count=1 -v -run 'TestARealSnapshotLosingOnePartResyncsOverRealGRPC' ./experimental/libbox

# CT03
& $go test -tags $win -count=1 -v -run 'TestLibboxReadsTheRecoveryOfARealFailedStart' ./experimental/libbox
& $go test -tags $tags -count=1 -v -run 'TestBoxddServesTheRecoveryOfItsOwnStartPath' ./experimental/boxdd
```

变异/回归的 overlay 与变异副本都放在工作树之外：`C:\Deepseek\.evidence-b-subentry\{rt09,mh03,ct07,ct03}\`；提交后的树里没有任何 `*mutant*`/overlay 文件（`git status` 干净）。

## 6. 原始日志索引

| 日志 | 内容 |
| --- | --- |
| `bs-gap-proof.log` | 基线上六个新入口/诊断的 `git grep`（exit 1） |
| `bs-rt09-green-count5.log` | RT09 目标连跑 5 次绿 |
| `bs-rt09-oldtarget-under-ds09.log` | DS09 回归下旧目标仍绿（原入口盲区） |
| `bs-rt09-join-under-ds09-red.log` | DS09 回归下新联合用例红 |
| `bs-rt09-join-no-verdict-red.log` / `-no-advance-red.log` / `-bypass-gate-red.log` | 三个变异红 |
| `bs-rt09-regression-masque-route.log` | masque+route 全量 1214 PASS/0 FAIL/7 SKIP |
| `bs-mh03-green.log` / `-mut-live-read-red.log` / `-mut-ignore-ledger-red.log` | MH03 绿 + 两变异红 |
| `bs-mh03-acceptance-regex.log` / `-whole-package.log` / `-cachefile-regression.log` | MH03 回归 |
| `bs-ct07-green.log` / `-mut-accept-gap-red.log` / `-mut-no-resubscribe-red.log` / `-mut-no-resynced-red.log` | CT07 绿 + 三变异红 |
| `bs-ct07-acceptance.log` / `-related-regression.log` | CT07 回归（6/6，56 PASS） |
| `bs-ct03-libbox-green.log` / `bs-ct03-boxdd-green.log` | CT03 两消费面绿 |
| `bs-ct03-libbox-mut-red.log` / `bs-ct03-boxdd-mut-red.log` | CT03 变异红 |
| `bs-ct03-boxdd-package.log` / `bs-ct03-libbox-bridge.log` / `bs-ct03-daemon-recovery.log` | CT03 回归 |
| `bs-final-acceptance.log` | 4 项在**已提交的 HEAD**（`28753799b`）上各跑一次目标用例：5 条命令全部 `exit=0`、目标用例全 PASS、0 SKIP |
