# 证据指针与存档（P3-TUN 最终候选 605d24e228 / 0.1.66 候选）

> 本目录保存的是**外部工作证据的库存副本/节选**，不是本知识库重新执行所得。它们证明「在所引
> SHA/时间/主机上有这样的记录」，不证明 final 候选/发布。台账原文与大量日志在仓库外并会继续增长；
> 下表的 SHA-256 只对应本目录此刻的副本（见 `SHA256SUMS`）。
> 文本副本为入库统一了 LF 行尾（未改语义）；台账节选另去掉了原始行尾空白。原始来源仍以
> 外部路径为准，`SHA256SUMS` 计算的是入库副本，不是原始文件的字节哈希。

## 已复制入库（SHA-256 见 `SHA256SUMS`）

| 文件 | 原始来源 | 内容 |
|---|---|---|
| `codex-r26-protocol-batch-r2-reply.md` | `C:\Deepseek\.tools\absorb-20261220\logs\` | Codex 对协议源码批复交 `de85f1c7` 的回复（源码批通过；非最终整审） |
| `codex-r26-dependency-batch-r2-reply.md` | 同上 | Codex 对依赖源码批复交 `12fa1d34` 的回复（源码批通过） |
| `codex-r26-main-batch-review-reply.md` | 同上 | 主仓提前集中审 `a60973bb` 的退回（FakeIP 回程/generation） |
| `codex-r26-main-batch-r2-reply.md` | 同上 | 复交 `9a0d21be` 的回复（generation 过、FakeIP 生命周期 2 HIGH） |
| `codex-r26-main-batch-r3-reply.md` | 同上 | 复交 `393a0b1e`（candidate fbf）的回复：旧两 HIGH 成立，仍剩 single-target fallback ownership 一项 |
| `codex-r26-main-batch-r4-reply.md` | 同上 | 复交 `79ebbed8`（candidate af9c）的回复：**主仓提前源码审通过**（三类提前源码审全部通过） |
| `codex-r26-masque-consult-reply.md` | 同上 | MASQUE F04/F05 会诊回执 |
| `codex-r26-xhttp-consult-reply.md` | 同上 | XHTTP 会诊回执 |
| `guard-AUDIT.md` | `C:\Deepseek\logs\lane-main-routing-r26-guard\AUDIT.md` | 逐数据报 guard 修复与独立复核摘要（2026-12-21 08:21 最新版） |
| `guard-VALIDATION-ROUND35.md` | 同目录 `VALIDATION-ROUND35.md` | 组合验证（FakeIP+replyNAT、同 tag 换代、waiter/batch、规则 stamp） |
| `guard-VALIDATION-ROUND36.md` | 同目录 `VALIDATION-ROUND36.md` | FakeIP endpoint 归属初版 + generation 对象 pin 的复核/红绿 |
| `guard-VALIDATION-ROUND37.md` | 同目录 `VALIDATION-ROUND37.md` | FakeIP 永久 ownership/512 硬上限/TTL reply window/无多目标 fallback/Close（focused 2.622/race 8.154，full 471.023） |
| `guard-VALIDATION-ROUND38.md` | 同目录 `VALIDATION-ROUND38.md` | r38 `4692d81b` 的 fallback ownership（后被 flag 旁路退回） |
| `guard-VALIDATION-ROUND39.md` | 同目录 `VALIDATION-ROUND39.md` | r39 `422f4327` 的 `hasNonOriginRequest` 闭合与 full route 471.860 / 独立复核 PASS |
| `ledger-excerpt-round26-to-fe13.md` | 外部 `执行状态与验收台账.md` 的节选 | Round26 至 2026-12-21 08:56 工作副本（末条 fe13 版本/source-lock 0.1.66 与初轮 CI/Android producer 状态）的正文节选；页首记原文件 SHA-256/大小，未改语义（LF/行尾空白归一） |
| `r25-ci-50688169819.log` | `.tools\absorb-20261220\logs\` | 前序候选 r25 的一份 CI 日志（过程证据，**非** final af9c 的 CI） |
| `cronet-r26-publish-fail.log` | 同上 | reuse-only run `50697353301` 的 publish 失败日志（`validateNativeRefreshEvidence` 拒绝 metadata-only refresh） |
| `cronet-r26-publish-fail2.log` | 同上 | 真实重建五目标 run `50697913241` 的 publish 失败日志（android_amd64 bytes 与 origin/go 相同） |
| `cronet-consume-r25-cover-run-final-status.log` | 同上 | r25 `fbf38d4e6d` 的 pin-run metadata 状态摘要（parent `daaa0f6e2e`、仅改 `release/pin-runs.json`、parent_runs 311 新增 run 50696549302） |
| `cronet-consume-r29-cronet-final-status.log` | 同上 | a5d150719d 的 Cronet Go-only pin 消费摘要（root/all 86ab；LOCK_DIGEST 983e9d8f…） |
| `cronet-consume-r29-cronet-naive-tagged-tests.log` | 同上 | 实际 tagged consumer：`with_naive_outbound,with_purego` protocol/naive PASS 2.564 s（CGO=0） |
| `cronet-consume-r30-version-lock-final-status.log` | 同上 | fe13fc2764 最终版本锁候选摘要（仅 release/source-lock.json；LOCK_DIGEST 983e9d8f…） |
| `cronet-consume-r30-version-lock-source-lock.md` | 同上 | 0.1.66 source-lock 准备记录（Cronet root/all 86ab、release_version 0.1.66） |

原目录另有 `evidence\r35-*.log`、`r36-*.log`、`r37-*.log`、`r39-*` 与后续候选日志；大日志/逐条
运行原文件没有全部复制，保留外部路径、run ID、时间与摘要在报告 05 中。

## 台账快照与哈希

- 原始台账（外部，2026-12-21 08:56 读取）：
  `C:\Deepseek\.codex-collab\JiejieBox-全仓上游吸收与正式消费-2026-12-17\执行状态与验收台账.md`
  —— 读取时 **827,951 字节**（2998 行），末条为 fe13 版本/source-lock 0.1.66 与初轮 CI/Android producer 状态；
  其文件哈希随时间变化。本目录节选复制的是读取时正文（LF/行尾空白归一），附原始文件读取时
  SHA-256/大小在节选页首；如页首与 `SHA256SUMS` 不同，以 `SHA256SUMS` 为准。
- `evidence/` 副本不是知识模块的正式引用目标；机制/证据状态以报告和外部台账为准。重新核验时
  应重新读原台账/原始回执，不把本副本当作 final 证据。

## 原始来源（未全部复制）

- Codex 回执与 prompt：`C:\Deepseek\.tools\absorb-20261220\logs\codex-r26-*` 与
  `C:\Deepseek\.tools\absorb-20261220\codex-r26-*.txt`（含 `main-batch-r44` prompt）。
- guard：`C:\Deepseek\logs\lane-main-routing-r26-guard\`（`AUDIT.md`、`VALIDATION-ROUND35..39.md`
  与 `evidence\r35-*`/`r36-*`/`r37-*`/`r39-*` 日志）。
- 各协议 lane：`C:\Deepseek\logs\lane-proto-*\`、`lane-f04\`、`lane-ci-r25-fail\`、`lane-mieru-r26-docs\`。
- Cronet：`C:\Deepseek\.tools\absorb-20261220\logs\lane-cronet-gate\round27-goonly\`、
  `lane-review-net-r23\cronet-goonly-*.log`、`gh run view 50697913241/50700096671`。
- 机器可读：`release/source-lock.json`、`release/pin-runs.json`、`release/dependencies.json`、`release/cronet-source-revisions.txt`（仓库内 fe13 树）。
- CI 实读：
  - 2026-12-21 07:53:42 +08：`gh run list --commit 0ae0895083…` 返回 8 个 run：
    50696549239 Verify in_progress、50696549257 Maintenance ledger success、50696549274 Upstream
    merge guard success、50696549219 Android Core ARM64 in_progress、50696549406 Android libbox
    binding in_progress、50696549302 Release contract verification success、50696549241
    linux-netns-verify success、50696549297 Mobile contract verification in_progress。
  - 2026-12-21 08:04:50 +08：fbf 查询 0 行；2026-12-21 08:29:59 +08：af9c 查询 0 行；当时
    origin/testing 仍 0ae（历史）。
  - 2026-12-21 08:56:56 +08：`gh run list --commit fe13fc2764…` 返回 6 条 push run：Upstream
    merge guard 50704093439 success；Verify 50704093570、Maintenance ledger 50704093464、Release
    contract 50704093524、Android libbox binding 50704095750 in_progress；Android Core ARM64
    50704093555 pending。`origin/testing` 已是 fe13。Android producers 50703653023（ARM64）与
    50703656794（x86_64，parent ce497）in_progress。
  - `release/pin-runs.json` 已由 `fbf38d4e6d` 追加 parent_runs 的 run `50696549302`（head 0ae，
    同 lock `708da3e4a41b`，success）；offline `check-pin-runs` 记录 PASS 只覆盖此 run；fe13
    的 pin-runs verify 仍待 final。
  - Cronet：run `50700096671` **success**（head 0419d，go_only=true，reuse 50697913241）→ go
    `86ab484d435f`；a5d 已消费 root/all 86ab，native 29 库不变；旧 01801c0821fb 归档。
  - final 需重新读回，不引用这些过程快照为最终。

## 使用规则

- `mtime`/读取时间只在「某时点快照」意义上引用；最终文档必须重算 SHA/锁/pin。
- 不得从副本推断最终通过；不得把作者/独立复核 PASS 升格为 `VERIFIED_CI` 或 `VERIFIED_DEVICE`。
- 如果复制文件与来源不同，以原始外部来源为准并在 commit 说明里记差异；不要把本目录当唯一真相。
