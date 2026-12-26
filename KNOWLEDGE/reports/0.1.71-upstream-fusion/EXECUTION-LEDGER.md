# JiejieBox v0.1.71 全仓库债务清理与选择性上游融合 — 唯一实时执行台账

> **唯一任务 ID：** `JJB-0.1.71-FUSION-20261226`　**更新时间：** 2026-12-26T23:59:53+08:00　**唯一写入者：** DSH 主窗口 `lead`（`session-2823d6aa-0249-4710-afbb-4343cb7bdc1b`）
> 配套任务书：`C:\Deepseek\.codex-collab\JiejieBox-0.1.71-全仓库债务清理与选择性上游融合施工计划书.md` 及配套 Debug 计划书（同目录）。本台账是两份计划共享的唯一状态账；**子代理只写自己的证据目录，不写本台账**。

## 1. 任务身份、绑定与 Goal 回显

| 项 | 值 |
| --- | --- |
| 统一任务 ID | `JJB-0.1.71-FUSION-20261226` |
| 目标版本 | `v0.1.71`（当前基线 `release/JIEJIE_VERSION=0.1.70`，尚未升版） |
| 主执行窗口 | DSH 主窗口 `session-2823d6aa-0249-4710-afbb-4343cb7bdc1b` |
| 唯一任务级 Goal | `goal-72c37449-cd94-48f1-821b-59f06dfe7f12`；revision `1`；phase `active`；roundsStarted `0`；maxGoalRounds `256`（2026-12-26T23:59:53+08:00 读回） |
| Codex 技术领航/独立审核绑定 | 桥接 `C:/Deepseek/.tools/dsh-codex-relay/codex-bridge.py`；本会话已核对并登记 -> `01a2b25c-26c8-73f1-94fc-8478b91a2518`（由本轮审计线程核实，绑定备份 bindings.json.bak-before-jjb-0.1.71）。已接受请求：无。 |
| 正式施工基线 | 开工冻结源码基线 `1e91214a8190e060f733dd72f92796438f132351`（审计提交）；live `origin/testing@cf47e89a87811558fdea73046019a5e147cf12c6`（截至读回，仅新增 docs 台账/清理/M-07 证据提交，源码与 source-lock 树未变）。集成工作树 `C:/Deepseek/.worktrees/v171-integration` 本地分支 `v171/integration` 现含 M-07（a928）+ M-03（ccd7）代码候选，**未推 testing**，等源码签收；未 force push。 |
| 唯一状态账 | 本文件（工作树 `KNOWLEDGE/reports/0.1.71-upstream-fusion/EXECUTION-LEDGER.md`，由主窗口提交/推送） |
| 本地证据根 | `C:\Deepseek\.codex-collab\0.1.71-upstream-fusion-evidence\`（脚本、快照、日志、派工单、回传） |
| 原始审计材料（只读） | 提交 `1e91214a8190e060f733dd72f92796438f132351` 的 `KNOWLEDGE/reports/JiejieBox-全仓库债务清理与选择性上游融合审计报告.md` 与 `full-audit-2026-12-26-evidence/`（本地只读克隆 `C:\Deepseek\.tmp\jjb-audit\kernel\`）；已读 census/cross-verification/source-lock/host-test 与报告核心条款。 |

### 1.1 验收分母与计划文本差异（必须保留）

- 施工计划 §0.2 第 6 步与 §4.1 写“**30 个主验收键**”，但两份计划的验收矩阵、DBG 映射和全文唯一可枚举的主验收键只有 **27 个**：`BR-01, BR-02, UP-01, HD-01, PT-01, M-01…M-16（16 个）, WIN-01, INT-01, REL-01, REL-02, REL-03, KB-01`。本台账按 27 个可枚举键完整初始化，**不虚增 3 个无名键**。另有 `DBG-01…DBG-24` 共 24 个 Debug 验收键，与主键映射；主键 + DBG 键 = 51 个追踪行。**Codex 请求 329e6671 已裁定：原“30”是数量笔误（27+24=51），不补造三键，`PLAN-COUNT-001` RESOLVED。**
- `REL-01～REL-03` 在原文是范围写法的 3 个键；`DBG-23` 是独立复验键；`DBG-24` 覆盖 `REL-01..03/KB-01`。完整分母不等于审计视图数量（509/253/180/431 不得相加）。

## 2. 开工现场：实时 refs、工作树与消费（不是历史结论）

**快照：** 开工 `snapshots/live-refs-20261226-220643.json`；清理最新 `snapshots/live-refs-20261226-224017.json`、`snapshots/worktree-audit.json`、`snapshots/branch-classification.json`（实时 own-origin `ls-remote` 与本地 `for-each-ref`/`worktree list`/`status`）。自有远端 21 仓，实时 **27 个 heads**；JiejieBox `testing` 由审计时 `ba52d037600a` 前进到 `1e91214a8190e060f733dd72f92796438f132351`（审计 docs 提交）再到本窗口 docs 台账 `cf47e89a87811558fdea73046019a5e147cf12c6`，源码树/锁未变。其余 20 个自有远端 head 与审计冻结一致，未发现新增/删除/移动 own-origin 分支。全部 21 仓实时 heads 已落盘，外部 23 仓无自有 origin 分支（沿用审计冻结上游坐标，仅作消费/上游复核，不做分支删除对象）。下表为**清理后**的本地主克隆/分支数/注册 worktree 现状。

| 自有仓 | 实时 origin heads（前 12 位） | 本地主克隆 HEAD（branch） | 本地分支数 | 注册 worktree | 主克隆 dirty 行 |
| --- | --- | --- | --- | --- | --- |
| JiejieBox | `jjb-tf-receipt/v1/0.1.70-202612261905@989627fc9258, testing@b47a56de5fa5` | `f8edfbe50d27` (testing) | 33 | 27 | 2 |
| cronet-go | `go@2b465c6aa954, main@3fc684b5354b` | `650e9d70f514` (main) | 9 | 2 | 0 |
| JiejieBoxFlutter | `main@e8292ca847e5` | `a3dc00ac4aca` (main) | 1 | 1 | 0 |
| mieru | `main@834596bf16f7` | `5f60842f44d4` (l05) | 6 | 4 | 0 |
| naiveproxy | `cronet-go-dev-v154-patch5@fd822b95363c` | `0ca66a007655` (cronet-go-dev-v154-patch5) | 1 | 1 | 0 |
| quic-go | `sagernet@0614fe229ad0` | `61b6144fd83e` (sagernet) | 2 | 3 | 0 |
| satelite-one | `main@1a985d12c1b8` | `1a985d12c1b8` (main) | 1 | 2 | 0 |
| sing | `chain/session-association@c6bc970f27b0, dev@c9c5041cf36b, mem-reclaim/sing@696f5d21c77e` | `ba6f3196f2f8` (dev) | 5 | 3 | 0 |
| sing-anytls | `main@71fe2dcbcf16` | `63e840ef247f` (main) | 2 | 2 | 0 |
| sing-box-dashboard | `main@1822cfc4f591` | `63a68d8cb2a7` (main) | 1 | 1 | 0 |
| sing-box-drover | `main@0ebf3793b8c3, testing@9ae305304cdc` | `0ebf3793b8c3` (main) | 1 | 1 | 0 |
| sing-box-for-android | `main@ed0a251201bb` | `860f717414d4` (main) | 4 | 1 | 0 |
| sing-box-for-apple | `main@3cd7d43744ca` | `3cb43097f084` (mac-gui-lifecycle-rebase) | 3 | 1 | 0 |
| sing-box-for-desktop | `main@15ba7327a661` | `7b682595fa98` (main) | 1 | 1 | 0 |
| sing-quic | `main@e70ba9003b00` | `b1bdd25bdc71` (main) | 3 | 3 | 0 |
| sing-shadowsocks | `dev@22b76cd75792` | `22b76cd75792` (r26-audit-fix) | 2 | 1 | 0 |
| sing-shadowsocks2 | `dev@0683bfcbab71` | `` () | 0 | 0 | 0 |
| sing-tun | `dev@6a832a205f7d, mem-reclaim/sing-tun@9b2d94171635` | `23065a929505` (dev) | 6 | 4 | 1 |
| sing-vmess | `dev@0fd6b4954fb2` | `0fd6b4954fb2` (r26-audit-fix) | 2 | 1 | 0 |
| utls | `main@c6684e030883` | `66ffa90de8c2` (main) | 1 | 1 | 0 |
| wireguard-go | `awg3-inject@20c14314dacf` | `7e0ef173eeba` (awg3-inject) | 1 | 1 | 0 |

- **缺失/特殊本地克隆：** `sing-shadowsocks2` 无 `C:\Deepseek\sing-shadowsocks2`（审计使用 `.tmp/jjb-audit/repos/sing-shadowsocks2` 读对象，非用户工作树；无本地 heads）；`sing-shadowsocks`、`sing-vmess` 的主克隆在 `C:\Deepseek\forks\`。`forks/mieru`、`forks/sing-quic`、`sing-box` 是审计列明的旧副本（另见旧克隆 4 行），未混入主克隆 worktree 计数。
- **主克隆异常（审计已记录）：** `C:\Deepseek\JiejieBox` 主工作树停在 `f8edfbe50d27`（behind 1592），其 `.git/config` `core.worktree=/mnt/c/Deepseek/.worktrees/ffi-kernel-migration` 是失效 WSL 路径；`git -C` 若不设 `GIT_WORK_TREE` 会失败。此为主克隆本地配置缺陷，不修改历史、不当作源码缺陷；本轮只读快照通过 `--git-dir/--work-tree` 与链接工作树读取。修复前不覆盖旧工作树。
- **实时消费 pin（基线源码锁，未变）：** `release/source-lock.json` blob `f37e00c722cdb367463534ee914c31af09081a7a`；13 Go 模块/3 clients/nested Dashboard/29 native module 映射；审计 source-lock 副本与本基线一致（见审计 source-lock-0.1.70.json）。本里程碑不把开发主线消费视为发布；v0.1.71 尚未构造候选。
- **清理后保留的 dirty 工作树（全部保全，不删除；9 个）：** JiejieBox 主克隆 2 子模块指针、`chain-session`（1 untracked probe）、`chain-socks`（3 untracked probe）、`mem-reclaim-adversarial`（3 untracked probe）、`mem03-tf-entry/build/old-ctx-debug`（7 dirty）、`mem04-flakediag`（1 modified test）、外部 `C:/Users/Jie/.codex/worktrees/jjb068docs/JiejieBox`（README 1 modified）、`C:/Users/Jie/.codex/worktrees/kd61/JiejieBox`（4 modified）、`sing-tun` 主克隆（`?? stack_go_reassembly_order_test.go`）。其余保留 worktree `status --porcelain` 为清洁。详见 `registers/worktrees-live.tsv`。
- **分支 / worktree 清理已执行（保守批次，详见 `BRANCH-CLEANUP-REPORT.md`）：** 注册 worktree 166→61（移除 102 个仅 clean+safe 内容，prune 3 个失效 prunable 元数据）；本地 heads 377→85（成功删除 296 个本地引用，事后恢复 4 个本地正式主线名到 live SHA，净减 292）。**已删 296/296 逐条对真实 live mainline 重证 PASS，0 失败**：167 个为 live mainline 祖先 + 129 个补丁等价。远端未删任何分支（27→27 heads，唯一变化 JiejieBox testing docs 提交）。431 条审计分支行逐行处置见 `registers/audit-branch-disposition.tsv`。剩余 85 个本地 heads：20 主线名 / 49 独有提交待逐提交评估 / 15 已合入但 checkout 在保留 worktree / 1 旧上游历史待审；因此 BR-01 仍为 IN_PROGRESS，不能把安全清理子集冒充全量分支处置完成。

## 3. 主验收矩阵（27 个可枚举主键；状态为实时）

| 主键 | 目标 / 入口 | 可观察通过条件与关键反例 | DBG | Owner | 状态 | 候选 / 证据 | 下一动作 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| BR-01 | 全仓分支/worktree 清理与保全 | 先保全后删除；431 审计分支记录 + 当前 refs 均有处置；删除前后 refs、独有提交、worktree 清单可回读 | DBG-01 | lead | IN_PROGRESS | `b47a56de5fa599b610fff74409f53f62c0b84c65`; BRANCH-CLEANUP-REPORT.md；102 个 clean+safe worktree 移除、296 个本地分支删除并 296/296 对真实 live mainline 重证 PASS（167 ancestor + 129 patch-equiv）；431/431 审计分支行 disposition；snapshots/live-refs.json、worktree-audit.json、branch-classification.json；cleanup/VERIFY-DELETED-BRANCHES.json | IN_PROGRESS 继续：49 个独有本地分支逐提交判 S/A/B/X；36 个外部/主克隆 worktree 归属协调；旧克隆 4 行待归档；不得把安全清理子集冒充全量完成 |
| BR-02 | 受保护引用与最终仓库干净状态 | main/test/consume/generated/receipt/AWG 引用保留；每仓 git status 无意外输出；所有修改推送正式主线 | DBG-01 | lead | IN_PROGRESS | `b47a56de5fa599b610fff74409f53f62c0b84c65`; cleanup/PROTECTED-REFS-CHECK.json：远端 27→27 heads 未被清理删除，唯一变化为 JiejieBox testing 的 docs-only 台账提交 b47a56de；本地 20 个主线名均存在，其中 14 个仍落后 live（无缺失）；回执与 431 行登记 | 最终验收前复跑全部自有仓 git status --short/远端 refs 回读、确认所有修改推送；现在不提前签收 |
| UP-01 | 509 当前上游事件逐项复核与选择性处置 | 每一 current SHA 有分类、当前覆盖、行为和处置；不能只按标题/patch-id 核销；实施项有正反例 | DBG-02 | lead + triage | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN：register 已建立；pending triage |
| HD-01 | 253 历史债务原始键复核 | 253 唯一原始键一个不少；最终状态差集可重算；未验证/设备差额如实保留 | DBG-03 | lead + triage | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN：register 已建立；pending 重核 |
| PT-01 | 180 Fork 补丁退休候选复核 | 150 pairs + 30 specs 保留/退休需有后像、后继依赖与行为证据；不得批量删补丁 | DBG-04 | lead + triage | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN：register 已建立；pending 复核 |
| M-01 | sing-tun FIN/drain/linger/RST 与资源 owner | FIN 后已收尾字节不丢、最终退场、memory permits/arena/slab/flow owner 释放、Close/Reclaim 竞态与平台 poller 不回归 | DBG-07 | unassigned | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| M-02 | sing relay + JiejieBox 多协议 half-close | 双向 data 后 half-close、尾流准确、活流不误杀、goroutine/tracker 归零、Windows TLS/SSH 单独验证 | DBG-08 | unassigned | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| M-03 | DNS multiplexer query lease 与共享连接退役 | 单 query timeout 不误杀慢 sibling；最后 holder 退役；迟到 reply 不串新代；query table/socket/goroutine/pool entry 归零；保留 idle 语义 | DBG-06 | unassigned | READY_FOR_REVIEW | `JieJieBox@436de5fb6a944d1d18e3bc6253d0023f2b5ae164 (M-03 R2 28f7ac3f59 + same-connection ID lifetime 436de5fb6a; local branch v171/integration; not pushed testing)`; M-03-REPORT.md §1-§5; independent m03-verify base direction and R1 return. Codex review:3 31af06e4 confirmed R1 waiter exits and returned three deterministic R2 cases. Fixed 28f7ac3f59: settleSharedIdleLocked at every no-lease exit; hard Release(false) vs soft timeout generation; sharedWake waiters uncounted/cancellable prevent new arrivals extending retired conn; keepIdle=false only idle retention; acceptSharedResponse validates nonnil+same conn+still pending+ID/question under queryAccess shared boundary with timeout removal/retire; only accepted same-generation response resumes soft; Close/Reset/Invalidate late returns no-op and close once. Adversarial review found 16-bit ID wrap; 436de5fb6a gives each multiplexConn a permanent 65536-bit used-ID lifetime for serial+shared, exhaustion hard-retire+retry fresh, cross-connection isolation by pending.conn. Tests: FINAL3-M03-ALL.log includes Codex 3 red->green, extended state machine, 65536 unique/exhaustion, actual loopback DoQ concurrent sibling timeout+reuse; FINAL3-DNS-ALL.log, FINAL3-SERIAL-ALL.log, FINAL3-VET.log; WSL Linux race FINAL3-DNS-RACE.log + FINAL3-M03-RACE-COUNT3.log; Darwin cross-compile transport/local/quic PASS. No root testing push. | Submit R2 + ID lifetime fix to Codex review:4; upon signoff and explicit authorization push kernel candidate branch/testing per bounds, then update pins. Residual real-network DoQ/Darwin runtime is environment limit not claimed PASS. |
| M-04 | bound UDP batch 零长度 datagram 与 buffer ownership | 零长度 datagram 真到达；partial delivered mask 准确；每 buffer 只释放一次；失败/关闭后释放 | DBG-09 | unassigned | M04_SIGNED__SING_DEV_AND_MEM_RECLAIM_PUSHED | `sing@05b87adf9973869eb3260a78ce39f642ab5d1426 + kernel M-04 increment bd5f4aa671d16bda894089d72ce254955b0ba42b (signed in Codex review:3); integration candidate now JieJieBox@436de5fb6a944d1d18e3bc6253d0023f2b5ae164`; M-04-REPORT.md §1-§4；独立 m04-verify PASS（受限）：fixed sing 05b87adf 6 PASS / old 696f5 6 FAIL，252 种 mask、真实 creator/UOT legacy/CopyPacketWithCounters、8并发 scratch、gets=puts/live=0、SOCKS 51/31、trafficsched 51/20、route8、pin sum/verify 全 PASS；10 native batch SKIP 不计 PASS。Codex review:3 31af06e4 RECHECK 已签收 sing 05b87adf + kernel bd5f4aa 的 M-04 增量；WSL Linux 真实 UDP loopback + 原生 sendmmsg race 三轮通过混合空/全空/超长 EMSGSIZE partial mask/关闭后发送，M04-POSIX-NATIVE 补记 Linux WSL 通过。主窗口按授权 pre-read dev=c9c5041/mem-reclaim/sing=696f5d2，normal fast-forward 两 push rc0，post-read 两 refs 均 05b87adf9973869eb3260a78ce39f642ab5d1426；receipt m04/PUSH-RECEIPT.md，kernel d4b17c1e7c 更新 pin-runs sing tip/pin=05b87adf9973 relation=identical observed_at=2026-12-26。未授权/未推 kernel testing、sing-vmess dev 或 Actions。M04-PROD-PATH-TESTS、M04-POSIX-NATIVE 其他平台差额仍 OPEN。 | 保持 M-04 签收与 sing 两引用实推事实；M04-PROD-PATH-TESTS 吸收真实 creator/UOT 长期回归，M04-POSIX-NATIVE 继续 NetBSD/Darwin/真机差额；root kernel testing 仅随整批签收授权推进 |
| M-05 | QUIC H3 datagram receive queue 容量与所有权 | 测 active stream × queue depth、burst、丢包、peak/Close retained bytes；容量有数据支持；owned send/receive 不混淆 | DBG-10 | unassigned | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| M-06 | Mieru DialContext / handshake / generation 核销候选 | 核对当前消费 pin 已覆盖 handshake 失败 Close、地址校验、generation sibling 保护；Stop/Dial 回归后核销 | DBG-11 | unassigned | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| M-07 | sing-vmess MuxConnWrapper EOF/Close/sibling | 判定 wrapper 对 underlay 的 Close 权限；独占 Close 一次；共享流 EOF 不关闭健康 sibling；重复 Close/EOF 与计数归零 | DBG-05 | unassigned | READY_FOR_REVIEW | `JieJieBox@436de5fb6a944d1d18e3bc6253d0023f2b5ae164 (kernel includes WebSocket R2 30afe33b22, M07b pin 27fb9827c7, M03 R2; sing-vmess@2a72617bfd39ad984b9d892ea5454bc5cd8e8222)`; M-07-REPORT.md §5-§8; independent m07-verify accepted original StatusEnd scope. Codex review:3 31af06e4 returned M07-WSCLOSE 99f on three new probes; R2 fixed in 30afe33b22 with abortClose, deadline-failure raw abort, unified close ownership; original Codex R2 cases pass count3, tagged full regression+vet PASS and WSL Linux race PASS (m07b/FINAL-WS-*). M-07b fixed in sing-vmess 2a72617bfd39 (terminal read errors finishRead once-close+latch; remote closed not EOF; timeout retryable) with root pin 27fb9827c7; old 35c 7FAIL/1PASS -> new 8/8 PASS, root consumer, Vision 7/7 noSKIP, mod verify/tidy PASS. Existing sing-vmess dev remains 0fd6b4954fb2; no dev/testing push yet. | Push docs/candidate branch with new source tip and submit Codex review:4 for M-07-WSCLOSE R2 + M-07b (with M-03 R2) on fixed candidate 436de5fb6a; only after explicit signoff/authorization advance sing-vmess dev or kernel testing and update pin-runs observations. |
| M-08 | Go 1.27.5 / Apple runtime overlay lane | 独立工具链提交；runtime source/overlay marker/ABI 一致；分配热点有基准/Profile；区分 live heap、idle/released、physical footprint | DBG-12 | unassigned | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| M-09 | IPSet/ruleset invalid addr、mmap、reload、cold/warm | invalid addr 正确；mmap/文件/映射/解析缓冲/旧代引用最终释放；cold/warm 峰值与长期驻留；不破坏 persisted compiled artifact | DBG-13 | unassigned | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| M-10 | Cronet / naiveproxy Go-only 与 native provenance | Go-only 与 native 生产链分开；五平台生成、29 native module SHA/provenance；未授权重建模块字节不变 | DBG-14 | unassigned | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| M-11 | AnyTLS deadline / sibling / Idle/Retire | 控制帧写 deadline 不残留、不永久阻塞；sibling 不误关闭；Idle/Retire 的 generation/lease 语义；取消路径完整 | DBG-15 | unassigned | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| M-12 | TUN memory/poller/GSO/flow map | readRetry wheel/事件驱动、device timer owner、GSO/offload 与真帧一致、pending trim 终态、flow/NAT owner 释放 | DBG-16 | unassigned | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| M-13 | TLS/route DNS sniff 正确性与 buffer Release | 正常/非 DNS/截断/分片/QUIC fragments；成功失败 buffer 归还；不引入 TLS out-of-order segmentation 新功能 | DBG-17 | unassigned | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| M-14 | Apple FFI / daemon / generation / 旧代引用 | callback 执行时 Stop、旧 instance 不强引用、generation identity、standalone lease/sibling、PacketFlow/NE 生命周期；设备差额单列 | DBG-18 | unassigned | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| M-15 | MASQUE/H3/H2 handshake budget/deadline/fallback/generation/Close | setup timer 属正确 generation；fallback 产品语义；Close 不等待永不结束 stream；保留 queue ownership/abort | DBG-19 | unassigned | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| M-16 | 全局 owner/实例/资源 20–50 轮回收 | 20–50 轮 reload→close→failed start→retry→quiet；activity/callback/lease/native handle 最终归零；无旧实例强引用；不靠强制 GC | DBG-20 | unassigned | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| WIN-01 | Windows IPv6 privileged ReadICMP 专项 | 复现 3/3 根因；核对 WSARecvMsg 控制/负载 buffer/截断/长度；短/最大/超缓冲/ancillary 边界；保留管理员权限测试，不跳过规避 | DBG-21 | unassigned | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| INT-01 | 跨仓集成/根与 test go.mod/客户端/build tag/ABI/source-lock | 真实消费链一致；Linux/Windows/macOS/iOS/Android 平台证据或环境差额；不把单测/编译当运行证据 | DBG-22 | lead + integration | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| REL-01 | Kernel draft-first 发布 | 冻结候选身份一致，资产同次冻结，draft→upload→verify→publish→API 回读；不能以旧 run 代替 | DBG-24 | lead + release | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN：目标 v0.1.71，当前基线仍 0.1.70 |
| REL-02 | Satelite 同版双 ABI 发布 | 同版 tag/内核 SHA、双 ABI 签名 APK、build-info/apksigner/SHA256SUMS、Release API 回读 | DBG-24 | lead + release | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| REL-03 | TestFlight iOS + macOS 正式上传 | 本轮审批/source=release/preflight/upload/tag/build/attempt 一致，durable receipt 链；ASC 未读回=not-checked | DBG-24 | lead + release | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |
| KB-01 | 发布范围知识刷新 CHANGELOG/知识库/索引 | ci-release、releases/v0.1.71、版本索引、CHANGELOG、受影响模块与 baseline/child；不预写未发生发布事实；release 与知识刷新分开 | DBG-24 | lead + knowledge | OPEN | `1e91214a8190e060f733dd72f92796438f132351`; 待取证 | OPEN |

### 3.1 Debug 验收矩阵（DBG-01…DBG-24，映射主键）

| DBG 键 | 对应主键 | 必须提交的证据 | 状态 | 当前说明 |
| --- | --- | --- | --- | --- |
| DBG-01 | BR-01/BR-02 | refs 前后对照、worktree 清单、独有提交处置、删除回执、受保护 refs 正常 | IN_PROGRESS | 已执行保守清理并留存前后 refs/worktree、逐条删除证明与 431 行映射；独有提交/外部树/旧克隆剩余，未签收最终 PASS |
| DBG-02 | UP-01 | 509 项逐项来源、patch-id、行为差异和处置复核 | OPEN | 待主验收键证据 |
| DBG-03 | HD-01 | 253 原始 ID 与最终状态差集；无漏项、重复、虚假关闭 | OPEN | 待主验收键证据 |
| DBG-04 | PT-01 | 180 项补丁退休/保留理由和后像证据 | OPEN | 待主验收键证据 |
| DBG-05 | M-07 | EOF、Close、sibling、重复关闭和资源归零 | READY_FOR_REVIEW | M-07 original StatusEnd scope independent m07-verify PASS. Codex review:3 returned WSCLOSE 99f; R2 fixed 30afe33b22 (abortClose partial-frame abort, deadline failure raw close before wait, peer/local single Close ownership), R2 red->green, tagged full/vet PASS, WSL Linux race PASS. M-07b fixed sing-vmess 2a72617 + root pin 27fb; old 7FAIL/1PASS -> new 8/8 PASS + full/vet/root consumer/Vision7/7 noSKIP/mod checks PASS. New fixed candidate 436de5fb6a awaiting review:4; no dev/testing push. |
| DBG-06 | M-03 | query lease、shared sibling、timeout、迟到 reply、physical close | READY_FOR_REVIEW | M-03 base old DNS 4FAIL/1PASS -> new 5/5; R1 waiter 5000 trial no leak; Codex R2 3 deterministic gaps fixed 28f7ac3f59; independent adversarial ID-wrap finding fixed 436de5fb6a (never reuse wire ID on same physical conn; exhaustion rotates). Full DNS suite/vet PASS, actual loopback DoQ concurrency+one timeout+sibling recovery+reuse PASS, serial suite PASS, WSL Linux race full DNS + M03 x3 PASS, Darwin amd64 compile PASS. Shared mux dispatch still latent; ConnPoolSingle is active DoQ path. Pending Codex review:4. |
| DBG-07 | M-01 | FIN drain、RST、reclaim、尾字节和 owner 归零 | OPEN | 待主验收键证据 |
| DBG-08 | M-02 | relay、wrapper、half-close、SSH/Schannel 和 live peer | OPEN | 待主验收键证据 |
| DBG-09 | M-04 | zero datagram、partial mask、buffer ownership | INDEPENDENT_PASS_LIMITED__CODEX_SIGNED_M04__SING_REFS_PUSHED | m04-verify PASS(受限)且 Codex review:3 已源码签收：sing 05b87adf + kernel bd5f4aa M04 增量；仅授权并已执行 sing dev/mem-reclaim fast-forward，post-read identical。WSL Linux native sendmmsg race 3轮补记 PASS；Windows raw UDP native SKIP 不计 PASS；M04-PROD-PATH-TESTS、M04-POSIX-NATIVE 仍 OPEN。kernel testing 未推。 |
| DBG-10 | M-05 | queue depth、burst、丢包、retained bytes | OPEN | 待主验收键证据 |
| DBG-11 | M-06 | Mieru 当前覆盖和 Stop/Dial 负控 | OPEN | 待主验收键证据 |
| DBG-12 | M-08 | Go 1.27.5、overlay、ABI、fingerprint、heap/footprint 区分 | OPEN | 待主验收键证据 |
| DBG-13 | M-09 | IPSet invalid addr、mmap、reload、cold/warm | OPEN | 待主验收键证据 |
| DBG-14 | M-10 | Cronet Go/native、五平台、29 module provenance | OPEN | 待主验收键证据 |
| DBG-15 | M-11 | AnyTLS deadline、sibling、Idle/Retire | OPEN | 待主验收键证据 |
| DBG-16 | M-12 | TUN poller、memory permits、GSO、flow owner | OPEN | 待主验收键证据 |
| DBG-17 | M-13 | DNS sniff、非 DNS、分片、buffer Release | OPEN | 待主验收键证据 |
| DBG-18 | M-14 | FFI callback、NE lifecycle、generation、旧代引用 | OPEN | 待主验收键证据 |
| DBG-19 | M-15 | MASQUE deadline、fallback、timer generation、Close | OPEN | 待主验收键证据 |
| DBG-20 | M-16 | 20--50 轮 reload/close 后全局 owner 和 native resource | OPEN | 待主验收键证据 |
| DBG-21 | WIN-01 | Windows IPv6 ReadICMP 三次失败的根因和修复/环境结论 | OPEN | 待主验收键证据 |
| DBG-22 | INT-01 | root/dependency/client/build tag/ABI/source-lock 消费链 | OPEN | 待主验收键证据 |
| DBG-23 | DBG-01～DBG-22 | 独立上下文全局复核、完整 diff、原反例重跑、退回整改 | OPEN | 待主验收键证据 |
| DBG-24 | REL-01～REL-03/KB-01 | Kernel/Satelite/TF/知识库发布证据逐面回读 | OPEN | 待主验收键证据 |

### 3.2 新发现子键（不改变原 27 主键分母）

| 新发现键 | 映射主键 | 状态 | 证据 | 下一动作 |
| --- | --- | --- | --- | --- |
| `M-07b` | M-07 | READY_FOR_REVIEW（已整改） | 独立 m07-verify §7.1 旧行为：非 StatusEnd 异常 EOF/OptionError 不close/latch、StatusEnd+OptionError 当纯EOF。新 sing-vmess `2a72617bfd39`：finishRead 对 terminal read failure once-Close+latch same readErr；readFailure只对非timeout收尾；StatusEnd/Keep+OptionError→remote closed(net.ErrClosed)，正常StatusEnd仍EOF；timeout可重试。旧35c 7FAIL/1PASS→新8/8 PASS；全包/vet、root consumer M07b8/8+M07 3/3、Vision7/7无SKIP、mod verify/tidy PASS。kernel `27fb9827c7` pin bump；现最终固定源码 `436de5fb6a`。证据 `m07b/M07B-*.log` | 随 M-07-WSCLOSE R2 提交 Codex review:4；未签收不推主线 |
| `M04-PROD-PATH-TESTS` | M-04 | OPEN（非阻断测试缺口） | `returns/M04-INDEPENDENT-REVIEW/RETURN.md`：候选自测只直构私有 wrapper+fake inner；独立 overlay 探针覆盖真实 bind/server creator、UOT legacy/CopyPacketWithCounters、inner Cap>0/gets==puts 全 PASS | 吸收精简独立探针进 sing 长期回归；不冒充 native batch |
| `M04-POSIX-NATIVE` | M-04 / INT-01 | OPEN（环境差额） | m04-verify：Linux/NetBSD sendmmsg、Darwin sendmsg_x/sendto 仅交叉编译成功未真机执行；Windows raw UDP creator=false（原平台限制）；10 个 native batch 子项 SKIP 不记 PASS | Linux/NetBSD/Darwin runner 复跑 M04 native mask/所有权/失败用例；关闭前不宣称全平台 native PASS |
| `M-07-WSCLOSE` | M-07 | READY_FOR_REVIEW（R2 已整改） | Codex review:3 退回 99f 三项：半帧后追加 Close、deadline 设置失败无界、对端 Close 后仍写/双应答。kernel `30afe33b22`：abortClose 使未确认帧边界直接终止；期限失败先 closeRaw 再等锁且只发一帧有权 Close；closed/closeSent/allowCloseReply/rawCloseOnce 统一终态。原 Codex R2 三红复现后转绿；`FINAL-WS-R2-COUNT3.log`、`FINAL-WS-TAGGED-FULL.log`、`FINAL-WS-VET-TAGGED.log`、WSL `FINAL-WS-WSL-RACE.log` 全 PASS | 随 M-07b/M-03 R2 新固定源码 `436de5fb6a` 提交 Codex review:4；未签收不推 sing-vmess dev/kernel testing |
| `M03-R1-WAITER-EXIT-RETIRE` | M-03 | READY_FOR_REVIEW（已并入 R2 整改） | Codex review:3 确认两取消出口已补最后等待者收尾；R2 进一步统一 `settleSharedIdleLocked` 覆盖失败 collector；`28f7ac3f59`。`FINAL3-M03-ALL.log`、`FINAL3-M03-RACE-COUNT3.log` PASS | 连同 R2/ACCEPT 整改一起由 Codex review:4 复审 |
| `M03-R2-ACQUIRE-FENCE` | M-03 | READY_FOR_REVIEW（已整改） | `28f7ac3f59`：sharedRetiring（硬或未撤销软）拒绝新租约，等待不计数、可取消、sharedWake 广播；collectShared 亦拒绝交接并结算；keepIdle=false 只表示空闲保留，活跃健康连接继续共享。旧 3 红转绿；持续到达/取消/keepIdle/晚归还扩展回归 `FINAL3-M03-ALL.log` PASS | Codex review:4 复核 |
| `M03-ACCEPT-PROGRESS-WINS` | M-03 | READY_FOR_REVIEW（已改为受限接受） | `28f7ac3f59`：仅非空、同连接、仍 pending、ID+question 匹配的既有 sibling 响应，在 queryAccess 下与 timeout 删除/退役判定串行，并按 accepted-read generation 撤销软超时；空/迟到/未知ID/错问题/错连接不撤销不递交不推进。硬退役/Close/Reset 优先；`TestM03R2SoftRetirementRequiresMatchingPendingResponse` 等 PASS | Codex review:4 复核 |
| `M03-QUERYID-WRAP` | M-03 | READY_FOR_REVIEW（对抗审阅发现并整改） | 同连接 16 位 query ID 回绕可能把极晚旧答交给同 ID+同 question 的新查询。`436de5fb6a`：每 multiplexConn 65536-bit used-ID 位图，serial/shared 分配永不复用已用 ID；共享耗尽硬退役旧连接并 fresh retry 一次，串行耗尽 invalidate+fresh一次；跨新连接由 pending.conn 同一指针隔离。65536 唯一/耗尽/新连接测试 PASS，独立审阅确认关闭 | 随 M-03 R2 送 Codex review:4 |
| `PLAN-COUNT-001` | 计划文本分母 | RESOLVED | Codex RECHECK 329e6671 §PLAN-COUNT-001：原“30”是笔误；主键27 + DBG24 = 51，不补造三键 | 台账按 27+24 保持，无需动作 |

## 4. 原始 ID / 上游事件 / 历史债务 / 补丁退休寄存器

| 寄存器 | 行数 | 入口 | 初始状态 |
| --- | --- | --- | --- |
| 上游事件统一台账（含 history-only） | 793（其中 membership=current **509**，history-only 另列） | `registers/upstream-events.tsv` | 全部 `PENDING_TRIAGE / OPEN`；审计分类/覆盖仅为初判，非最终决策 |
| 历史债务原始业务键 | **253**（唯一） | `registers/historical-debt.tsv` | 全部 `PENDING_TRIAGE / OPEN`；旧 CLOSED/OPEN 不自动继承 |
| Fork 补丁退休候选 | **180**（150 pair + 30 spec） | `registers/retirement-candidates.tsv` | 全部 `PENDING_TRIAGE / OPEN`；不批量删补丁 |
| 当前分支（remote-live + local） | 112 | `registers/branches-live.tsv` | 见分类；不盲删独有 |
| 注册 worktree | 61 | `registers/worktrees-live.tsv` | 见分类；脏树保全 |
| 431 条审计分支逐行处置 | 431 | `registers/audit-branch-disposition.tsv` | 154+129 已删并重证；其余受保护/保留/旧克隆；无遗漏 |

寄存器字段：原始 ID、仓库、SHA/patch-id、审计初判（分类/覆盖/建议）、decision、owner、candidate、evidence、status、next_action。主窗口唯一更新；子代理只回传各自证据。`per-file-evidence.tsv.gz` 仅按具体路径/函数查阅，不整表灌入。

## 5. 执行日志（本轮）

- 2026-12-26T23:59:53+08:00 开工：`get_goal` 返回 null -> `create_goal` 建唯一任务级 Goal（含任务书/Debug 文件/完整验收/唯一台账/清理/发布/结案）并读回 `id/revision/phase/roundsStarted/maxGoalRounds`；修正本会话桥接绑定（备份 `bindings.json.bak-before-jjb-0.1.71`）并 `binding` 读回 `01a2b25c-26c8-73f1-94fc-8478b91a2518`。
- 2026-12-26T23:59:53+08:00 完整读取两份计划书及本地通用/骨架/编写指南/桥接使用说明；读取审计 census/cross-verification/source-lock/host-test 及各仓阶段核心表；确认现场 `origin/testing = 1e91214a8190e060f733dd72f92796438f132351`、基线 source-lock 同审计（f37e00…）。
- 2026-12-26T23:59:53+08:00 创建隔离集成工作树 `C:\Deepseek\.worktrees\v171-integration`（branch `v171/integration`，基于 `origin/testing`），用其写下唯一台账；提交 `b47a56de5fa599b610fff74409f53f62c0b84c65` docs-only，已 `push origin HEAD:testing`（[skip ci]，源码/锁树未变）。
- 2026-12-26T23:59:53+08:00 落盘 live-refs/worktree-audit/branch-classification 与上游/历史/补丁/分支/worktree 寄存器；第一次提交 `b47a56de5f` 为开工台账。
- 2026-12-26T23:59:53+08:00 **保守清理执行：** 逐 worktree 当前 status + live-mainline 祖先/补丁等价判定，白名单只删除 clean+safe 的 `.worktrees` 项并归档删除前后 refs；`cleanup/20261226-221940/receipt.json` 记 97 个 worktree OK/293 分支 OK/5 个 submodule 拒绝；复核无脏后 `--force --force` 移除 5 个 clean+safe 子模块 worktree（`forced-submodule-worktrees.json`）；`prune-receipt.json` 清理 3 个早已不存在路径的登记；第二份 `cleanup/20261226-223835/receipt.json` 删除 3 个已解除 checkout 的本地分支。共移除 102 worktree、296 分支引用，恢复 4 个被错误命中的本地主线名（指向 live）。
- 2026-12-26T23:59:53+08:00 **独立于删除脚本重证：** `scripts/verify_cleanup.py` 对 296 个已删 SHA 对真实 live own-origin mainline 判断：167 ancestor + 129 patch-equiv，296/296 PASS、0 fail（`cleanup/VERIFY-DELETED-BRANCHES.json`）。`cleanup/PROTECTED-REFS-CHECK.json` 证实 27→27 live heads，唯一变化为 docs-only JiejieBox testing 提交。`scripts/audit_branch_disposition.py` 将 431/431 审计分支行（427 主克隆 + 4 旧克隆）映射到 disposition 并断言唯一；`BRANCH-CLEANUP-REPORT.md` 记录剩余项。
- 2026-12-26T23:59:53+08:00 **M-07 候选完成：** sing-vmess fork 候选 `35c50919dc4a53b706fc5d019fd47f33d7a89f72`（远端候选分支 `v171/m07-eof`）；原负控 3/3 FAIL → 修后 3/3 PASS + 全包 PASS + root 消费者 `transport/sip003` 回归 PASS（默认/with_quic）+ 真实 `transport/v2rayquic` 共享 stream 3/3 PASS + Vision tripwire 无 SKIP PASS + go mod verify/tidy diff PASS；kernel 候选 `a92881a27051ead0c6fa4514925bce6f58e6e625`（远端候选分支 `v171/m07`，未推 testing）更新 root/test replace、go.sum、source-lock、pin-runs/dependencies 笔记和 Vision tripwire replacement identity。证据 `M-07-REPORT.md`、`m07/`。race 因 CGO_ENABLED=0 无 gcc 未跑。独立子代理 `m07-verify` 在途；Codex 请求 `JJB-0.1.71-FUSION-20261226:M07:review:1` / `329e6671-43da-4f65-a735-035bc9e61579` 已 queued（thread resume warning，尚待回执）。
- 2026-12-26T23:59:53+08:00 **M-03 候选完成：** root DNS `dns/transport/conn_pool.go` + `multiplexer.go` 的 shared lease/retire 修复已提交 `ccd7f6526616b86ca446b6f46f52b12017470fb9`（本地 `v171/integration`，基于 a928，未推）；旧 dns 基线新 M03 tests 4 FAIL/1 PASS 负控 → 修后 M03 5/5 PASS + `./dns/transport/...` 全包 PASS + `go vet ./dns/transport/...` PASS；如实分层：生产 `dispatch` 只走 serial（原 shared multiplexer bug 是 latent/unreachable），但 `ConnPoolSingle` 的 keepIdle=false/release 早关是 DoQ 可达旧缺陷，已负控并修复。证据 `M-03-REPORT.md`、`m03/`；M-03/M-01/M-02 独立复验待派。
- 2026-12-26T23:59:53+08:00 **M-07 独立复验：** 新上下文 `m07-verify` 回传 `returns/M07-INDEPENDENT-REVIEW/RETURN.md`：固定对 sing-vmess@35c5091 + kernel@a92881a **PASS/签收**；复跑旧 0/3、上游一行 1/3、新 3/3、root tags 各包、Vision 7/7 无 SKIP、真实 v2raywebsocket 本地 e2e、独立对抗 probes、hash 身份全部 PASS。发现非阻断新键 `M-07b`（异常 EOF/OptionError 旧行为）并纠正：v2ray-plugin QUIC mode `mux=0` 不经过 wrapper（已改 M-07-REPORT）。
- 2026-12-26T23:59:53+08:00 **M-04 候选完成：** sing 修复 `05b87adf9973869eb3260a78ce39f642ab5d1426`（fork 候选分支 `v171/m04-zero-datagram`，基于实际消费 pin 696f5d21c77e）；旧 `bind_batch.go` 过滤/提前 Release 空 datagram 并伪造 delivered：旧候选 6/6 FAIL → 新候选 6/6 PASS；sing `common/bufio` 全包 + vet PASS；kernel pin bump `bd5f4aa671d16bda894089d72ce254955b0ba42b`（本地 v171/integration）更新 go.mod/test/go.sum/source-lock/pin-runs/dependencies，root 消费新 pin 的 sing/common/bufio M04+Round21+R26 全 PASS、root `./route -run 'Batch|UDP|Packet'` PASS、module identity/verify/tidy diff PASS。Windows 无 syscall batch writer，native Linux/macOS 真零长度发送仍未跑（不记 PASS）。证据 `M-04-REPORT.md`、`m04/`；独立复验待派。
- 2026-12-26T23:59:53+08:00 **M-04 独立复验回传（已读回）：** `returns/M04-INDEPENDENT-REVIEW/RETURN.md` **PASS（受限）**、无阻断正确性问题。固定 sing@05b87adf + kernel@bd5f4aa；独立旧/新反例：旧错误实得空包 true、旧 UOT mixed/all-empty 丢帧；候选自带新旧差分 6/0、真实 creator 两分支、252 种 mask、bare error/空 batch、真实 UOT legacy/CopyPacketWithCounters、8 并发共享 scratch、10/10 Cap>0/gets=puts/live=0、SOCKS 51/31、root trafficsched 51/20、route 选中8项、pin sum身份验证全 PASS。**未计PASS：** 10 个 native batch 子项 SKIP；Linux/NetBSD/Darwin native syscall未执行；Windows raw UDP creator=false属原平台限制；iOS交叉编译因cgo外链失败、race未跑。新增非阻断键 `M04-PROD-PATH-TESTS`（吸收真实creator/UOT探针为长期回归）、`M04-POSIX-NATIVE`（真实POSIX runner关闭）。状态 `INDEPENDENT_PASS_PENDING_CODEX`，未推 sing dev/testing。
- 2026-12-26T23:59:53+08:00 **Codex review:2 失败原因与 review:3 重提：** 查询 relay DB/Codex rollout 发现请求 fb0a6b21 的 turn 在 395712ms 后 task_complete error=`usage_limit_exceeded`（无 reply/无签收）；用户用重置卡恢复额度。已用新 key `JJB-0.1.71-FUSION-20261226:M07-WSCLOSE-M03R1:review:3`、id `31af06e4-344a-4860-8268-7eaa198f7e5b`、同固定候选 833ba、材料 `codex/REQUEST-WSCLOSE-R1-RETRY.md` 重新提交（含 M-04 独立 PASS 受限摘要、请求裁定 M-04 签收授权及 M03 R2/progress-wins）。**失败请求不算拒绝也不算签收。**
- 2026-12-26T23:59:53+08:00 **M-07b 异常 EOF/OptionError 已整改（新候选）：** sing-vmess `2a72617bfd39ad984b9d892ea5454bc5cd8e8222`（branch v171/m07-eof 已推，dev仍0fd6）+ kernel `27fb9827c7968d1fa8c93c7db2a8eed50f181dab`（本地 v171/integration；root/test replace→v0.2.9-0.20261226153124-2a72617bfd39、go.sum、source-lock、pin-runs/dependencies note、Vision tripwire/注释；require不变）。MuxConnWrapper 增加 finishRead/readFailure/readErr：EOF、截断 header/payload长度、异常协议status、OptionError（含StatusEnd+OptionError，返回 remote closed/net.ErrClosed 不再是plain EOF）都只关闭一次并锁存同一结果；读超时仍可重试不关闭。负控旧35c **7 FAIL/1 PASS**→新 **8/8 PASS**（`m07b/M07B-NEGATIVE-35c.log`, `M07B-FIXED.log`），sing全包+vet PASS，root消费 M07b8/8+M07 3/3、Vision 7/7无SKIP、modverify/tidy PASS（`M07B-*` logs）。M-07b 状态 READY_FOR_REVIEW；**注意 Codex review:3 仍固定 833ba（不含 27fb9827c7），M07b 需随后提交新SHA复审**。
- 2026-12-26T23:59:53+08:00 **Codex 复审 329e6671 回执：M-07 退回（尚未签收）**——`codex/M07-CODEX-RECHECK-329e6671/RECHECK.md`。确认方向正确、pin/Vision/独立race正例；阻断1 `M-07-WSCLOSE`：`WebsocketConn.Close` 的 close header/payload 两次写可与普通 Write 穿插，真实 WebsocketConn+net.Pipe 两反例重复三次 6/6红；阻断2 观察字段：`pin-runs` 不得预写 dev=候选 identical，实际 dev 仍 0fd6。裁定 `PLAN-COUNT-001`=笔误(27+24=51)；M-07b 异常 EOF/OptionError 另开；**不授权推 dev/testing 或触发 Actions**。
- 2026-12-26T23:59:53+08:00 **M-07-WSCLOSE 整改：** 复现 Codex 两红（`m07b/NEGATIVE-CODEX-RED.log`）；kernel `99f395f6ed48343336b6fbd729618f4f2d8173cc`：Writer 增 `writeAccess`/`closed`，`WriteMessage`/`WriteBuffer`/`WriteRaw`(control pong/close) 同步；WebsocketConn 增 closeOnce/closeErr，Close 先 closed+SetWriteDeadline(now) 有界中断在途写→获锁→重置 deadline→在锁内写完整 close frame→raw.Close→Join 首错。复跑原两红 `-count=5` 全PASS、新增 `TestM07WebsocketCloseRejectsWritesAndReleasesBuffer`/`...InterruptsBlockedWrite` `-count=3` 全PASS；`./transport/v2raywebsocket ./transport/sip003 ./protocol/shadowsocks/...` + Windows tags 全包 PASS，vet PASS（`m07b/FIXED-WS-CLOSE.log`、`WS-SYNC-TESTS.log`、`WS-TAGGED-FULL.log`、`VET-WS-DNS.log`）。`pin-runs` sing-vmess 观察已改回真实 dev tip=0fd6/relation=ahead。需以新固定 SHA 再送 Codex。
- 2026-12-26T23:59:53+08:00 **独立 M-03 退回复审 + R1 整改：** `returns/M03-INDEPENDENT-REVIEW/RETURN.md` 基础负控/正控认可（旧4FAIL→新5/5PASS）但退回阻断 `M03-R1-WAITER-EXIT-RETIRE`：retiring+users0+waiters>0 后 waiter ctx.Done 只减计数导致 hasShared=true/tracked=1/closes=0；确定性红、真实调度28/5000泄漏。kernel `d5695f0aee` 新增 `releaseSharedWaiterLocked`，在 `acquireShared` 两 waiter 离开 arm 统一 `removeConn`+锁外 Close；新 `m03_waiter_retire_test.go` 5000 trials `leaked=0`/wCanceled=22 PASS + helper PASS，原 M03 7/7 PASS，`./dns/transport/...`全包+vet PASS（`m03/FIXED-M03-R1-ALL.log`、`FIXED-M03-R1-SCHEDULED.log`、`DNS-TRANSPORT-ALL-R1.log`、`VET-R1.log`）。R2/ACCEPT-PROGRESS-WINS 仍 OPEN 待裁定；报告已纠正 DoQ-only（H3 不走该 pool）。

- 2026-12-26T23:59:53+08:00 **Codex review:3 `31af06e4-344a-4860-8268-7eaa198f7e5b` 已 completed（candidate 833ba）：** 回执 `codex/M04-M07-M03-RECHECK-31af06e4/RECHECK.md`。**M-04 源码签收**（sing05b87adf + kernel M-04 增量 bd5f4aa），仅授权 sing `dev` 与 `mem-reclaim/sing` 普通快进并限目标 `05b87adf9973869eb3260a78ce39f642ab5d1426`；**M-07-WSCLOSE 退回**（99f 半帧追加 Close、期限失败卡锁、对端 Close 后仍写/双应答三组）；**M-03 R1/R2 退回**（失败 collector 漏结算、硬退役仍接纳新租约、progress 无条件撤退役）；不授权 sing-vmess dev/kernel testing/Actions。原请求不签收整个内核候选。
- 2026-12-26T23:59:53+08:00 **M-04 授权推送已执行并回读：** 先 `ls-remote` 核对 dev=c9c5041、mem-reclaim/sing=696f5d2 与授权起点一致；两条 normal fast-forward push rc0；再 `ls-remote` 两条均 `05b87adf9973869eb3260a78ce39f642ab5d1426`。回执 `m04/PUSH-RECEIPT.md`；kernel `d4b17c1e7c` 更新 `release/pin-runs.json` sing `tip/pin=05b87adf9973, relation=identical, observed_at=2026-12-26`；未推其他引用、未 force、未触发 Actions。M04-POSIX-NATIVE 补记 Codex WSL Linux native sendmmsg race 三轮通过；Windows SKIP 不计 PASS，Darwin/真机仍待。
- 2026-12-26T23:59:53+08:00 **M-07-WSCLOSE R2（`30afe33b22`）：** Writer abortClose 令半帧/失败写后无法证明边界时直接 raw 终止，不追加 Close；Close 首次 deadline 失败先 raw close 打破阻塞再等锁，第二 deadline 失败走 abort 不收尾握手；closed/closeSent/allowCloseReply/rawCloseOnce 统一本地/对端 Close 所有权（最多一帧 Close、终态后拒写、raw once、首错缓存）。Codex `codex_ws_r2_test.go` 三红适配后 PASS；`FINAL-WS-R2-COUNT3.log`、`FINAL-WS-TAGGED-FULL.log`（DEFAULT_BUILD_TAGS_WINDOWS 含 with_quic）、`FINAL-WS-VET-TAGGED.log`、WSL Linux race `FINAL-WS-WSL-RACE.log` 全 exit0。旧自测中断预期改新保守 abort 合同。未签收，未推 dev/testing。
- 2026-12-26T23:59:53+08:00 **M-03 R2（`28f7ac3f59`）：** 统一 `settleSharedIdleLocked` 结算 Release/取消 waiter/失败 collector 等所有未交付出口；硬 `Release(false)` vs 软 timeout 退役分离，硬不可降级/撤销；`sharedWake` 无计数可取消等待阻止新到达续命；`keepIdle=false` 仅空闲保留，健康活跃并发共享保留。`queryAccess` 串行 timeout 删除/退役判定与响应接受；只接受非空、同连接、仍 pending、ID+question 匹配的既有 sibling；接受时才按 generation `resumeSharedAt` 并递增 epoch，空/迟到/未知/错问题/错连接不撤销不递交。Close/Reset/Invalidate 后迟到 Release/Invalidate no-op，物理 Close 一次。Codex 原三红转绿。
- 2026-12-26T23:59:53+08:00 **M-03 独立对抗审阅（m03-r2-review）发现并关闭 ID 回绕缺口（`436de5fb6a`）：** 同物理连接 16 位 ID 回绕后极晚旧答可命合同 ID+同问题新查询。每个 multiplexConn 增 1024 字 used-ID 位图 + cursor，serial/shared 分配均永不复用已用 ID；共享耗尽先硬退役旧连接、排空后 fresh retry 一次；串行耗尽 invalidate + 既有 fresh retry 一次；跨连接由 `pending.conn` 同指针隔离。独立审阅追查确认 Finding1 关闭、无其余阻断。实际 loopback DoQ 并发/超时 sibling/复用测试、串行专项、65536唯一/耗尽测试、Windows DNS全包+vet、WSL Linux `-race` 全 DNS 与 M03 x3、Darwin transport/local/quic 交叉编译全 PASS；日志 `m03/FINAL3-*`, `ACTUAL-DOQ-*`, `DARWIN-COMPILE-*`。来源明确记为本轮自查新发现键 `M03-QUERYID-WRAP`。

## 6. 当前批次、在途、下一步

- **当前批次 todo（同时用 `todo_write`）：** (1) 开工/安全清理/431对账 完成；(2) M-04 已 Codex 签收、sing dev/mem-reclaim 实推并回读；(3) M-07-WSCLOSE R2 + M-07b + M-03 R2/ID生命周期均已本地整改并候选链提交，待新固定候选 Codex review:4；(4) 签收前不推 sing-vmess dev / root testing；(5) 后续 509/253/180 triage、M-01/M-02 等尚未开工。
- **在途 subagent/后台作业：** m03-r2-review 已完成两轮对抗审阅，发现 ID wrap 并复核关闭；无其他在途。
- **已接受 Codex 请求：** ① M07:review:1 `329e6671` completed，M-07 退回；② review:2 `fb0a6b21` failed=`usage_limit_exceeded` 无 reply；③ review:3 `31af06e4-344a-4860-8268-7eaa198f7e5b`（key `JJB-0.1.71-FUSION-20261226:M07-WSCLOSE-M03R1:review:3`，candidate 833ba）**completed**：M-04 签收仅授权 sing 两引用快进（已执行），M-07-WSCLOSE/M-03 R1/R2 退回，回执 `codex/M04-M07-M03-RECHECK-31af06e4/RECHECK.md`。下一新键 `review:4` 将在 push 新候选后提交。
- **下一步（可立即执行第一条）：** ① 审阅并提交本轮报告/台账 docs，推 `origin/v171/m07` 新 HEAD；以固定源码候选 `JieJieBox@436de5fb6a`（含 M-07-WSCLOSE `30afe`、M-07b pin `27fb`、M-03 R2 `28f7` + ID `436de`）提交 Codex `review:4`，附回执逐项地址、证据日志和请求签收/授权边界；② 签收前继续本地安全任务：M04-PROD-PATH-TESTS 吸收真实 creator/UOT 探针、启动 M-01/M-02 负控设计、继续 UP/HD/PT triage 和 BR-01 剩余独有分支；③ 收到新签收授权后才推 sing-vmess dev / kernel testing，并回读 pin-runs 真实 observation；④ 未全分母满足前保持 Goal active。

## 7. 未验证/环境差额（初始）

- 真机 iPhone/macOS/Android OEM/Windows TUN 权限、ASC 处理、GitHub 发布、原生 Cronet 构建尚未开始；不得以静态审计、编译或旧成功 run 记为 PASS。
- 本机当前宿主为 Windows；Linux/macOS/Apple/Android 交叉编译、race 与设备验证后续按平台/权限如实登记 ENV 差额。
- 原始审计报告未完成全部 253 历史用例复跑与所有第三方传递依赖行为；本台账不继承任何“整体 PASS”。

> 台账由生成脚本 `C:\Deepseek\.codex-collab\0.1.71-upstream-fusion-evidence\scripts\build_registers_and_ledger.py` 计算事实部分并允许 `state/acceptance-status.json` 覆盖状态；每轮/每批只由 lead 追加/更新，不另建第二份互相矛盾的状态账。
