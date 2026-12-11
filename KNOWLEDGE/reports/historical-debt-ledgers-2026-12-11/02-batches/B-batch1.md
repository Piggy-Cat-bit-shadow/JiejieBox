# B · 历史债务第一批 7 行实测核销（impl-b-evidence）

生成时间：2026-12-05 18:0x（Asia/Shanghai）　执行者：impl-b-evidence（B 批实现/核销）
输入：`audit\B-待处理队列.tsv`（7 行）、`audit\B-债务账本复算.md`、封包 `审核交付\JiejieBox-历史债务全面攻坚\2026-12-05-final`（**只读，未修改任何文件**）

---

## 0. 身份、口径与写入点

| 项 | 值 |
| --- | --- |
| 主 checkout | `C:\Deepseek\JiejieBox` @ `testing` `e63ffd175a` |
| 主 checkout 写操作 | **零**。`git status` 仍是开工时的 `M clients/android`、`M clients/desktop` 两个 gitlink，未 checkout/reset/commit/stash/清理 |
| 核销 worktree | `C:\Deepseek\.worktrees\b-evidence`，分支 `fix/b-evidence`，基线 `e63ffd175a`，终态 HEAD `1eeea9359a488c5f3c05cbb30c16e219db4e715f`，`git status` 干净 |
| worktree 内提交 | `3ccd7b96d` fix(daemon): 恢复报告补 Persistence（CT02）　`1eeea9359` test(route): NEW-F-01 三路径消费者 e2e |
| Go | `go1.27.4 windows/amd64`（`C:\Deepseek\.tools\go1.27.4\go\bin\go.exe`），`CGO_ENABLED=0`，`GOMODCACHE=D:\Go\mod-cache` |

**tag 口径（本批一个关键事实）**：`release/DEFAULT_BUILD_TAGS` 是 **Darwin profile**；Windows 对应 `release/DEFAULT_BUILD_TAGS_WINDOWS`（= Darwin 集 + `with_purego`）。
`experimental/libbox` 在 Windows 上用 Darwin 集**编译期就 setup failed**（`include → protocol/naive → cronet-go/all: build constraints exclude all Go files`），这是 profile/平台限制，不是包本身缺 tag。因此：

- 6 行用 `DEFAULT_BUILD_TAGS`（Darwin 集）在 Windows 上均编译并通过；
- CT07 用 `DEFAULT_BUILD_TAGS_WINDOWS`，并另跑一次**无 tag**（均 5/5 PASS）；Darwin 集的失败原始输出保留在 `b1-g13-obct-CT07.log` 第一段，作为"环境限制 vs 包需要"的区分证据。

**证据口径**：每条判定都要求 ①真实命令 ②cwd ③退出码 ④命中用例数（`-run` 命中的 `=== RUN` 条数）⑤完整未截断 stdout。**SKIP、未命中、编译失败一律不算通过**。本批 7 行**没有一行命中 0 个用例**（命中数见逐行小节与 TSV `matched_tests`）。

---

## 1. 结论摘要

| # | 组 / id | 判定 | 命中用例 | 一句话 |
| ---: | --- | --- | --- | --- |
| 1 | g10-fpv / NEW-F-01 | **CLOSED_BY_THIS_RUN** | 主仓 3/3（新增）+ 依赖 3/3 + 变异 3/3 FAIL | pin 确实含修复；但 acceptance 要求的**主仓 e2e 此前根本不存在**，本批补上并做了变异红证 |
| 2 | g13-obct / CT02 | **CLOSED_BY_THIS_RUN** | 4/4 + 新增 1 例；整包 100% | 绿日志 4/4 属实；但"恢复态 Persistence 非空"在候选上是**空串**，补了 RED→绿色产品修复 |
| 3 | g13-obct / CT03 | **CLOSED_BY_THIS_RUN** | 3/3 | 绿日志 3/3 属实；四消费面只测到 gRPC 读路径（Apple UI 需 macOS，未测） |
| 4 | g13-obct / CT07 | **CLOSED_BY_THIS_RUN** | 5/5（两种 tag 各一次） | 用例名账本只写了 4 个却断言 5 例；真实 gRPC 缺片注入未做 |
| 5 | g14-dp / DP10 | **CLOSED_BY_THIS_RUN** | 3/3 | 账本说的"组合单测缺口"其实已由被引用的那条用例覆盖 |
| 6 | g14-dp / DP11 | **CLOSED_BY_THIS_RUN** | 2/2 | 同上；§3.3(a) 的"无原始 stdout"缺口由本批日志补上 |
| 7 | g9-stqmh / MH03 | **CLOSED_BY_THIS_RUN** | 5/5（regex）+ 21/21（整包） | 文件级"写盘中途退出→重启不重发"由 `store_test.go:154/:107` 覆盖，均在绿 |

- **STILL_FAILING：0 行。EVIDENCE_MISMATCH：0 行（行级）。BLOCKED：0 行（行级）。**
- 但发现 **5 处账本/任务书字段级错误**（§3，其中 NEW-F-01 的两处会让"证据齐"读起来成立而其实不成立）。
- 7 行里 **7 行可立即核销**；其中 **2 行（CT03、CT07）各带一条本机不可达的实机子项**，建议账本拆成 `BLOCKED_BY_ENVIRONMENT` 子项记账，不要用它挡住 unit 层核销。
- 需要人工复核 1 处：CT02 的 `Persistence=saved` 取值是我按 `daemon/service_change.go` 字段定义落地的最小修复，daemon owner 应确认。

---

## 2. 逐行

### 2.1 g10-fpv / NEW-F-01 — WP-UDP-NAT-CANCEL

**要求（owners.tsv acceptance）**：入口 pin `udp_nat.go:435-441,1017-1023` 的 entry ctx cancel；断言**主仓 e2e**——出站 `ListenPacket` 阻塞在死节点时被 cancel（**关闭/驱逐/超时三路径各 1 例**），且 `go test -tags $tags -count=1 ./route/...` 绿。

**账本声称**：`IMPLEMENTED_VERIFICATION_OWED` / `VERIFIED_GIT` / audit_verdict「证据齐待核销」；复算 §7 写「依赖 pin 已含，只差复跑归档」。evidence_locs 引 `release/source-lock.json:31-34` 与 `D:\Go\mod-cache\…\sing-tun@v0.9.7-0.20261204093009-45ebbd2a6c2e\udp_nat.go` + `udp_nat_close_paths_test.go:89-127`。

**实测**

1. **依赖侧（修复真的在 pin 里）**：当前 pin 是 `499a8eb5a40f`（`release/source-lock.json:31-34` 正是 sing-tun 块，行号正确）。账本写的 `45ebbd2a6c2e` 是**旧 pin**（modcache 里仍在，`udp_nat.go` 与当前 pin 同为 30232 B）。为**实跑**而不是只读代码，我在 `C:\Deepseek\.tmp\b1-f01` 建了一个只 `require`+`replace` 到该 pin 的 scratch module，跑依赖自身三条 close-path 用例：
   `TestAnEvictedEntryCancelsTheDialItLaunched` / `TestAnExplicitCloseCancelsTheDialItLaunched` / `TestACapacityEvictionCancelsTheDialItLaunched` → **3/3 PASS，exit 0**（`b1-g10-fpv-NEW-F-01-dependency.log`）。
2. **主仓侧（关键发现）**：全仓检索后**没有任何主仓用例驱动 UDP NAT entry ctx cancel**。既有 NAT 用例是 `protocol/redirect/tproxy_test.go`、`protocol/redirect/tproxy_linux_test.go`（关闭后条目/套接字计数）与 `protocol/tun/flow_release_test.go`（流释放），都不测"阻塞中的出站 `ListenPacket` 被 entry 取消"。→ 账本的「证据齐」对 acceptance 的**主仓 e2e 那一半不成立**；「只差复跑」没有可复跑的用例。
3. **补主仓 e2e**（本批新增，产品代码未改）：`route/udp_nat_cancel_test.go`（`1eeea9359`，3 例，package route）。
   - 真实 `tun.NewUDPNat`（与 TProxy/TUN inbound 同一条构造路径），`Handler` 用 NAT 交给它的 entry ctx 调 outbound `ListenPacket`，后者**阻塞到 ctx.Done 才返回**（死节点形状）；
   - 每条路径都先等「创建已进入阻塞」（`dialer.enteredChan`）再 `assertStillBlocked`，**然后**才触发关闭——所以"根本没启动 dial"的假绿不会通过；
   - 三条路径：`nat.Close()`（服务拆除，TProxy 就是 `scope.Add(t.udpNat.Close)`）、`MaxSize=1` 容量驱逐、`Timeout=50ms` + `PurgeExpired()`；
   - 断言返回 `context.Canceled`。
   → **3/3 PASS，exit 0，0 SKIP**（`b1-g10-fpv-NEW-F-01.log`）。
4. **变异红证**（证明这套断言确实在量"pin 的修复"）：把 pin 拷贝到 `C:\Deepseek\.tmp\sing-tun-mutant`，**只**把 `newContext, newConn.cancelContext = context.WithCancel(ctx)` 改成 `newContext = ctx`，临时把 worktree `go.mod` 的 sing-tun replace 指向该副本，再跑同 3 例 → **3/3 FAIL**（每例 5s 后报 `left the outbound creation blocked…`），跑完立即还原 `go.mod`（`git status` 干净）。→ `b1-g10-fpv-NEW-F-01-mutation-red.log`。
5. **acceptance 命令整棵树**：`go test -tags <DEFAULT_BUILD_TAGS> -count=1 ./route/...` → **exit 0**，`route 457.953s`、`route/rule 4.848s`（`b1-g10-fpv-NEW-F-01-route-all.log`）。

**判定：`CLOSED_BY_THIS_RUN`** — 主仓 e2e 三路径在**当前候选**实测通过，且变异后失败，证明它测的是 pin 的 entry ctx cancel；acceptance 的 `./route/...` 整树绿。产品代码零改动。

**证据**：`log\b1-g10-fpv-NEW-F-01.log`、`…-route-all.log`、`…-dependency.log`、`…-mutation-red.log`；代码 `route/udp_nat_cancel_test.go:163 / :181 / :201` @`1eeea9359`。

---

### 2.2 g13-obct / CT02 — WP-CFG-TXN-PRODUCT

**要求**：`go test ./daemon -run 'TestASavedConfigurationIsReportedAsSaved|TestAConfigurationTheDiskRefusedIsReportedAsDegraded|TestALiveChangeThatTheDiskRefusedIsStillReportedAsAppliedAndDegraded|TestAServiceWithoutAStoreReportsNoPersistence' -count=1`；断言 saved/degraded/not_configured 三态在真实进程可见，**恢复态报告的 `Persistence` 非空（现空串，与 NEW-CT-01 同根）**。

**账本声称**：IMPL / VERIFIED_UNIT /「证据齐待核销」；复算 §3.3(b) 说证据其实已在包内 `07-原始日志\fix-c1a\green-full-verbose.log`。

**实测**

1. **封包绿日志逐用例核对（只读）**：`07-原始日志\fix-c1a\green-full-verbose.log`（sha256 `387151A80EF7FDA29B25B9D6455A8F1DAC0698176A22E3AAE0D8C1EAEE60AB67`，57836 B）中 4 例**各 RUN=1 / PASS=1**；该日志 **0 个 `--- FAIL`**、6 个 SKIP（`TestConfigtxCrashHelper`、`TestBoxCycleSettles`、`TestCatalogBoxHeapSample`、`TestWriteProductFixtureDocuments`、`TestMemoryReloadPeakSample`、`TestProductConfigurationRPCs`——**都不是本行用例**）。末尾 `ok daemon 91.488s`。→ 账本的说法属实。
   *任务书路径勘误*：任务书写 `06-取证\fix-c1a\green-full-verbose.log`，该路径**不存在**（`06-取证\fix-c1a` 只有 `impl.md`）；账本 §3.3(b) 写的 `07-原始日志\…` 才对。
2. **当前候选复跑 4 例** → **4/4 PASS**，exit 0。
3. **但 acceptance 的第二半在候选上是假的**：`daemon/started_service.go` 的 recovered 分支（现 HEAD `:778-788`）构造 `ServiceChangeReport` 时**不带 `Persistence`**；`daemon/service_change.go` 对该字段的定义是「store 对**当前运行**的配置做了什么」。我新增断言用例 `TestARecoveredConfigurationIsReportedAsSaved`（`config_persistence_test.go:68`）→ **RED**：
   `expected: "saved" actual: ""`（exit 1，`b1-g13-obct-CT02-red.log`）。
   这不是夹具陈旧：仓里**没有任何断言**覆盖恢复报告的 Persistence（既有的 `Persistence` 断言全部落在正常 start / 变更被拒 / live-apply 路径上；如果有一条是针对 recovered 报告的，这次修复必然把它变红——整包 90.3s 跑绿即是反证），而 acceptance 明写要它非空。
4. **根因最小修复**（`3ccd7b96d`）：recovered 分支补 `Persistence: persistenceSaved`——恢复的文档就是 store 返回的那一份，本身就是持久化文档、后续失败启动能回到它，符合字段定义；不删测试、不弱化断言。
5. **复跑**：5/5 PASS（4 个 acceptance 用例 + 新例）；**整包** `go test -tags <tags> -count=1 ./daemon` → **exit 0，90.346s，0 FAIL**（`b1-g13-obct-CT02-fullpkg-regression.log`）。

**判定：`CLOSED_BY_THIS_RUN`**（含产品修复 `3ccd7b96d`）。注意：**"只复跑就能核销"这个前提不成立**——4 例本来就绿，挡路的是那句"Persistence 非空"。

**证据**：`log\b1-g13-obct-CT02.log`、`…-CT02-red.log`、`…-CT02-fullpkg-regression.log`、`b1-greenlog-verify-CT02-CT03.log`；代码 `daemon/config_persistence_test.go:68`、`daemon/started_service.go:779-788` @`3ccd7b96d`。

---

### 2.3 g13-obct / CT03 — WP-CFG-TXN-PRODUCT

**要求**：`go test ./daemon -run 'TestAParseRejectionAfterAnUpdateIsNotARecovery|TestABuildFailureAfterAParseableCandidateRecoversToTheStoredDocument|TestARecoveryFromACorruptedStoreDoesNotClaimSuccess' -count=1`；断言三例绿，**且 gRPC/boxdd/libbox/Apple UI 四个消费面都读到恢复状态（日志/客户端截图）**。

**实测**

1. 封包绿日志：3 例**各 RUN=1 / PASS=1**，同属那份 0 FAIL 的日志（见 2.2 的 sha256 核对）。
2. 当前候选（HEAD `1eeea9359`，daemon 含 `3ccd7b96d` 但不触及本行路径）：**3/3 PASS，exit 0，0 SKIP**。
3. 四消费面：**gRPC 读路径有测试且随整包跑 PASS**（`daemon/product_config_rpcs_test.go:101`、`daemon/configuration_bridge_test.go:44` 都走 `GetLastConfigRecovery`；`daemon/started_service_config_rpc_test.go:23` 亦然）；`boxdd`/`libbox` 面本轮只有**源码核对**（`experimental/boxdd/server.go:252`、`experimental/libbox/command_client.go:1328` 在）；**Apple UI 截图需 macOS，本机不可达**。

**判定：`CLOSED_BY_THIS_RUN`（unit 断言）**。残留：四消费面里的 Apple UI 实机证据（以及 boxdd/libbox 的实机读数）本轮未产生，若账本要求该半，应单列 `BLOCKED_BY_ENVIRONMENT` 子项。

**证据**：`log\b1-g13-obct-CT03.log`、`b1-greenlog-verify-CT02-CT03.log`。

---

### 2.4 g13-obct / CT07 — WP-CONN-FRAGMENT

**要求**：`go test ./experimental/libbox -run 'TestAMultiPartSnapshotIsAppliedOnlyWhenComplete|TestAMissingSnapshotPartForcesAResync|TestAnIncrementInsideASnapshotForcesAResync|TestAnOldConsumerSeesFragmentsAsResetThenIncrements' -count=1`；断言**5 例绿**，并用真实 gRPC 连接注入 1 次缺片验证 resync（daemon+client 本地）。

**账本声称**：`FIXED_AND_VERIFIED` / `VERIFIED_UNIT`；复算 §3.3(a) 把 CT07 列入「用例名只在账本中间件里出现、封包无原始执行日志」的 8 条。

**实测**

1. 用例名核对：`experimental/libbox/connection_snapshot_fragment_test.go` 里 5 个函数都在（`:75 :104 :130 :160 :194`）。acceptance 只列 4 个名字却断言"5 例"——第 5 个 `TestAnInterruptedSnapshotIsNotABaseline` 只出现在 `seeds-all.tsv` 的 `evidence_cmd` 里。
2. tag：Darwin 集在 Windows 上 `[setup failed]`（`cronet-go/all` 的 build constraints），详见 §0；改用 `DEFAULT_BUILD_TAGS_WINDOWS` → **5/5 PASS，exit 0，0 SKIP**；**无 tag** 再跑一次 → **5/5 PASS，exit 0**。
3. 真实 gRPC 缺片注入：**未做**——需要本地 daemon 实例 + 客户端夹具，本机只有库没有运行中的 daemon，本轮不编造。

**判定：`CLOSED_BY_THIS_RUN` + 补证据（用例名 4→5）**。残留：真实 gRPC 注入属 `BLOCKED_BY_ENVIRONMENT` 子项（写清缺什么：本地 daemon 实例 + 可注入片序的 client 夹具）。

**证据**：`log\b1-g13-obct-CT07.log` —— 三段原始输出：**RUN A** Darwin profile 在 Windows 上 `[setup failed]`（exit 1，环境限制）、**RUN B** `DEFAULT_BUILD_TAGS_WINDOWS` 5/5 PASS（exit 0）、**RUN C** 无 tag 5/5 PASS（exit 0）。

---

### 2.5 g14-dp / DP10 — WP-DP-SHARED-CREATION

**要求**：`go test ./transport/v2rayquic -run 'TestAWaiterCancellationDoesNotTearDownTheSharedDial|TestCloseDiscardsALateOfferExactlyOnce|TestResetLetsANewGenerationDialWhileTheDiscardedOfferIsInFlight' -count=1`；断言三例绿**且补 stages/11 的组合单测**，证明取消 waiter 不关共享对象。

**实测**：**3/3 PASS，exit 0，0 SKIP**（Darwin 集在 Windows 上编译通过，`with_quic` 由 tag 提供）。
账本要的「组合单测」**已经存在**：`TestAWaiterCancellationDoesNotTearDownTheSharedDial` 就是 `transport/v2rayquic/client_shared_offer_test.go:177-252`——正是 evidence_locs 引的那一段；另两条在同一文件 `:224` 与 `client_shared_offer_reset_test.go:49`。因此 §3.3(a) 说的"全仓 grep 为空"已过时。

**判定：`CLOSED_BY_THIS_RUN`**。同时补上 §3.3(a) 指出的"无原始 stdout"缺口（本日志就是那次运行的原文）。

**证据**：`log\b1-g14-dp-DP10.log`。

---

### 2.6 g14-dp / DP11 — WP-DP-SHARED-CREATION

**要求**：`go test ./transport/v2rayxhttp -run 'TestXmuxCloseRacingDialsLeavesNoConnectionUnclosed|TestXmuxDoesNotOpenAConnectionAfterClose' -count=1`；断言两例绿 **+ 组合单测（创建/取消/关闭交错）覆盖 openUsage/retired 同锁**。

**实测**：**2/2 PASS，exit 0，0 SKIP**。组合单测即 `transport/v2rayxhttp/xmux_close_boundary_test.go:17-58`（就是跑的那两例，文件头自述是"dial 与 Close 竞态不得留下无法回收的池连接"）。

**判定：`CLOSED_BY_THIS_RUN`**，并补 §3.3(a) 的 raw stdout 缺口。

**证据**：`log\b1-g14-dp-DP11.log`。

---

### 2.7 g9-stqmh / MH03 — WP-FAKEIP-LEDGER

**要求**：`dns/transport/fakeip/store.go` 的 ledger/retirement 与 `store_reload_test.go`；断言 **reload 与退出写盘交错的文件级用例（写盘中途退出→重启不把旧地址当新）绿**，且 `go test -tags $tags -count=1 -run 'Reload|Overlap' ./dns/transport/fakeip` 绿。

**账本声称**：IMPL / VERIFIED_UNIT；notes 自述"缺口是「清空仍被使用的缓存文件」的文件级交错没有专门用例"。

**实测**

1. acceptance 正则：`-run 'Reload|Overlap'` → **5/5 PASS**（`TestAReloadOfAnExhaustedSmallPoolRefusesToStart`、`TestAnOverlapThatFillsTheNewPoolRefusesToStart`、`TestAnOverlapWithAFreeTailResumesPastIt`、`TestAnOverlapThatIsNotTheLastAddressResumesImmediately`、`TestAReloadWithoutACacheFileDoesNotReissueAddresses`），exit 0。
2. **整包**（把文件级断言也量到）：`go test -tags <tags> -count=1 -v ./dns/transport/fakeip` → **21/21 PASS，exit 0，0 SKIP**。其中：
   - `TestStoreRestartWithoutCloseSkipsIssuedAddresses`（`store_test.go:154`）：**不 Close 就丢弃 store**（= 进程退出/写盘未收尾），在同一 storage 上新建 store，断言**不得重发**旧地址 —— 正是 acceptance 的"写盘中途退出→重启不把旧地址当新"；
   - `TestStorePersistsCursorAheadOfIssuedAddresses`（`store_test.go:107`）：游标**先于**已发地址落盘（"写还在缓冲时"的情形），文件注释明确写了 pre-fix 行为。
   两条都 PASS。

**判定：`CLOSED_BY_THIS_RUN`**。账本 notes 里"没有专门用例"对 acceptance 写的那个场景**已不成立**；仍然成立的只有另一个场景（删除一个仍被活动客户端使用的 cache 文件），建议把账本缺口改写成那个场景。

**证据**：`log\b1-g9-stqmh-MH03.log`（两次运行完整输出）。

---

## 3. 汇总：能立即核销几行、仍需什么

### 3.1 能立即核销

**7 行全部可核销（`CLOSED_BY_THIS_RUN`）**，其中：

- **5 行纯复跑即绿**（CT03、CT07、DP10、DP11、MH03）——不需要改任何代码；
- **1 行需要产品修复才成立**（CT02：恢复报告 `Persistence` 空串，`3ccd7b96d`）；
- **1 行需要补主仓 e2e 才成立**（NEW-F-01：acceptance 要求的主仓三路径用例此前不存在，`1eeea9359` 补上并做了变异红证）。

### 3.2 仍需什么（不挡 unit 核销，但账本要诚实记账）

| 行 | 未测的那半句 acceptance | 缺什么 | 建议账本动作 |
| --- | --- | --- | --- |
| CT03 | gRPC/boxdd/libbox/**Apple UI** 四消费面实机读到恢复状态 | Apple UI 需 macOS 宿主 + 客户端；boxdd/libbox 需运行中的 daemon 实例 | unit 层判 FIXED；该半单列 `BLOCKED_BY_ENVIRONMENT`（gRPC 面已有测试覆盖并 PASS） |
| CT07 | 真实 gRPC 注入 1 次缺片验证 resync | 本地 daemon 实例 + 可注入片序的 client 夹具 | unit 层判 FIXED；该半单列 `BLOCKED_BY_ENVIRONMENT` |
| CT02 | —— | 仅需 daemon owner 复核 `Persistence=saved` 的取值语义 | 合入 `3ccd7b96d` 前确认；确认后判 FIXED |

### 3.3 账本 / 任务书字段订正清单（本批复算发现，全部有实测依据）

1. **NEW-F-01 · evidence_locs 缺主仓用例**：acceptance 要"主仓 e2e"，账本只引了 modcache 里的依赖文件 → 补 `route/udp_nat_cancel_test.go:163-215`（@`1eeea9359`）。
2. **NEW-F-01 · 依赖版本串陈旧**：`sing-tun@v0.9.7-0.20261204093009-45ebbd2a6c2e` 不是当前 pin；当前是 `v0.9.7-0.20261205010618-499a8eb5a40f`（`release/source-lock.json:31-34` 本身正确）。`evidence_cmd` 里的 `merge-base --is-ancestor 2105ebe 45ebbd2` 同理属于旧 pin。
3. **CT07 · acceptance 列 4 个用例名却断言 5 例**：第 5 个 `TestAnInterruptedSnapshotIsNotABaseline` 只在 `seeds-all.tsv` 的 `evidence_cmd` 里。
4. **MH03 · notes 的缺口描述过时**：写的是"文件级交错没有专门用例"，实测 `store_test.go:154/:107` 已覆盖 acceptance 说的场景；真正仍缺的是"删除仍被活动客户端使用的 cache 文件"。
5. **任务书路径勘误**：`06-取证\fix-c1a\green-full-verbose.log` 不存在；绿日志在 `07-原始日志\fix-c1a\`（账本 §3.3(b) 写对了）。

### 3.4 复跑入口

```powershell
$env:GOMODCACHE='D:\Go\mod-cache'; $env:CGO_ENABLED='0'
$go='C:\Deepseek\.tools\go1.27.4\go\bin\go.exe'; $wt='C:\Deepseek\.worktrees\b-evidence'
$tags=(Get-Content "$wt\release\DEFAULT_BUILD_TAGS" -Raw).Trim()          # Windows 上 libbox 用 DEFAULT_BUILD_TAGS_WINDOWS
cd $wt

# NEW-F-01
& $go test -tags $tags -count=1 -v -run 'TestClosingTheNATCancelTheOutboundCreationBlockedOnADeadNode|TestEvictingAnEntryCancelsTheOutboundCreationBlockedOnADeadNode|TestTheIdleTimeoutCancelsTheOutboundCreationBlockedOnADeadNode' ./route
& $go test -tags $tags -count=1 ./route/...

# CT02 / CT03
& $go test -tags $tags -count=1 -v -run 'TestASavedConfigurationIsReportedAsSaved|TestAConfigurationTheDiskRefusedIsReportedAsDegraded|TestALiveChangeThatTheDiskRefusedIsStillReportedAsAppliedAndDegraded|TestAServiceWithoutAStoreReportsNoPersistence|TestARecoveredConfigurationIsReportedAsSaved' ./daemon
& $go test -tags $tags -count=1 -v -run 'TestAParseRejectionAfterAnUpdateIsNotARecovery|TestABuildFailureAfterAParseableCandidateRecoversToTheStoredDocument|TestARecoveryFromACorruptedStoreDoesNotClaimSuccess' ./daemon

# CT07
$win=(Get-Content "$wt\release\DEFAULT_BUILD_TAGS_WINDOWS" -Raw).Trim()
& $go test -tags $win -count=1 -v -run 'TestAMultiPartSnapshotIsAppliedOnlyWhenComplete|TestAnInterruptedSnapshotIsNotABaseline|TestAMissingSnapshotPartForcesAResync|TestAnIncrementInsideASnapshotForcesAResync|TestAnOldConsumerSeesFragmentsAsResetThenIncrements' ./experimental/libbox

# DP10 / DP11
& $go test -tags $tags -count=1 -v -run 'TestAWaiterCancellationDoesNotTearDownTheSharedDial|TestCloseDiscardsALateOfferExactlyOnce|TestResetLetsANewGenerationDialWhileTheDiscardedOfferIsInFlight' ./transport/v2rayquic
& $go test -tags $tags -count=1 -v -run 'TestXmuxCloseRacingDialsLeavesNoConnectionUnclosed|TestXmuxDoesNotOpenAConnectionAfterClose' ./transport/v2rayxhttp

# MH03
& $go test -tags $tags -count=1 -v -run 'Reload|Overlap' ./dns/transport/fakeip
& $go test -tags $tags -count=1 -v ./dns/transport/fakeip
```

依赖侧（NEW-F-01 的 pin 证据）复跑：`cd C:\Deepseek\.tmp\b1-f01; go test -count=1 -v -run 'TestAnEvictedEntryCancelsTheDialItLaunched|TestAnExplicitCloseCancelsTheDialItLaunched|TestACapacityEvictionCancelsTheDialItLaunched' github.com/sagernet/sing-tun`（该目录是一个只 require+replace 到 pin 的 scratch module；`GOPROXY=off` 可离线跑）。

---

## 4. 边界与未做（明确列出，避免被读成"全平台已验"）

- **未在 `C:\Deepseek\JiejieBox` 做任何写操作**；两处 gitlink 保持开工时状态。全部改动只在 `C:\Deepseek\.worktrees\b-evidence`。
- **没有设备/客户端证据**：Apple UI、Android/desktop 客户端、真实 daemon+client 的 gRPC 注入均未跑（原因逐条写在 §3.2）。
- **跨平台**：本批全部 PASS 都是 **Windows/amd64 + CGO_ENABLED=0**。Linux/macOS/移动端未测；`CT07` 的 Darwin tag profile 在 Windows 上编译失败这一条**不能**外推成"Darwin 上不可用"。
- **依赖仓用例不在主仓依赖图中**：`go test github.com/sagernet/sing-tun` 只能在 scratch module 里跑，它证明的是**该 pin 的行为**，不是主仓 CI 的结果。
- **变异副本与 scratch 目录**（可删）：`C:\Deepseek\.tmp\sing-tun-mutant`（pin 的单行变异副本）、`C:\Deepseek\.tmp\b1-f01`（依赖用例 scratch module）、`C:\Deepseek\.tmp\b1\write-dispositions.py`（TSV 生成脚本，保证 11 列不被手写破坏）。
- 所有原始日志在 `audit\log\b1-*.log`，**完整未截断**；`b1-greenlog-verify-CT02-CT03.log` 是对**封包内**绿日志的只读核对（含 sha256），不是新跑。
