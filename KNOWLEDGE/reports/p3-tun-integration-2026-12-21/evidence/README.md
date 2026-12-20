# 证据指针与存档（P3-TUN 候选 0ae）

> 本目录保存的是**外部工作证据的库存副本/节选**，不是本知识库重新执行所得。它们证明「在所引
> SHA/时间/主机上有这样的记录」，不证明 final 候选/发布。台账原文与大量日志在仓库外并会继续增长；
> 下表的 SHA-256 只对应本目录此刻的副本。
> 文本 `.md` 副本为入库统一了 LF 行尾（未改语义）；台账节选另去掉了原始行尾空白。原始来源仍以
> 上面的外部路径为准，`SHA256SUMS` 计算的是入库副本，不是原始文件的字节哈希。

## 已复制入库（SHA-256 见 `SHA256SUMS`）

| 文件 | 原始来源 | 内容 |
|---|---|---|
| `codex-r26-protocol-batch-r2-reply.md` | `C:\Deepseek\.tools\absorb-20261220\logs\` | Codex 对协议源码批复交 `de85f1c7` 的回复（源码批通过；非最终整审） |
| `codex-r26-dependency-batch-r2-reply.md` | 同上 | Codex 对依赖源码批复交 `12fa1d34` 的回复（源码批通过） |
| `codex-r26-main-batch-review-reply.md` | 同上 | 主仓提前集中审 `a60973bb` 的退回（FakeIP 回程/generation） |
| `codex-r26-main-batch-r2-reply.md` | 同上 | 复交 `9a0d21be` 的回复（generation 过、FakeIP 生命周期 2 HIGH） |
| `codex-r26-masque-consult-reply.md` | 同上 | MASQUE F04/F05 会诊回执 |
| `codex-r26-xhttp-consult-reply.md` | 同上 | XHTTP 会诊回执 |
| `guard-AUDIT.md` | `C:\Deepseek\logs\lane-main-routing-r26-guard\AUDIT.md` | 逐数据报 guard 修复与独立复核摘要（Round33–36） |
| `guard-VALIDATION-ROUND35.md` | 同目录 `VALIDATION-ROUND35.md` | 组合验证（FakeIP+replyNAT、同 tag 换代、waiter/batch、规则 stamp） |
| `guard-VALIDATION-ROUND36.md` | 同目录 `VALIDATION-ROUND36.md` | FakeIP endpoint 归属 + generation 对象 pin 的复核/红绿 |
| `ledger-excerpt-round26-to-37.md` | 外部 `执行状态与验收台账.md` 的节选 | Round26 至 2026-12-21 07:5x 工作副本的未改正文节选（含 9a0d21be 退回和随后观察到的 Round37/Cronet 条目）；原文总长仍在增长 |
| `r25-ci-50688169819.log` | `.tools\absorb-20261220\logs\` | 前序候选 r25 的一份 CI 日志（过程证据，**非** final 0ae 的 CI） |

`guard-AUDIT.md` 等的原目录另有 `evidence\r35-*.log`、`evidence\r36-*.log` 共 60+ 文件与
`VALIDATION-ROUND37.md`（后续未并入 0ae 的候选，不在本归档固定点）；大日志/逐条运行原文件不
全部复制，保留外部路径、run ID、时间与摘要在报告 05 中。

## 台账快照与哈希

- 原始台账（外部，2026-12-21 编辑时读取）：
  `C:\Deepseek\.codex-collab\JiejieBox-全仓上游吸收与正式消费-2026-12-17\执行状态与验收台账.md`
  —— 含 Round26 至末条（9a0d21be 退回等）共约 816 KB；其文件哈希随时间变化，不能把某个哈希
  当永久身份。本目录节选复制的是我们读取时的正文（未改文字），附原始文件读取时 SHA-256/大小在
  节选页首；如节选页首与 `SHA256SUMS` 不同，以 `SHA256SUMS` 为准（该文件对应本目录副本）。
- `evidence/` 内的副本不是知识模块的正式引用目标；模块里的机制/证据状态以本报告和外部台账为准。
  重新核验时应重新读原台帐/原始回执，不把本副本当作 final 证据。

## 原始来源（未全部复制）

- Codex 回执与 prompt：`C:\Deepseek\.tools\absorb-20261220\logs\codex-r26-*` 与
  `C:\Deepseek\.tools\absorb-20261220\codex-r26-*.txt`（本轮另有 `main-batch-rereview` prompt）。
- guard：`C:\Deepseek\logs\lane-main-routing-r26-guard\`（`AUDIT.md`、`VALIDATION-ROUND35.md`、
  `VALIDATION-ROUND36.md`、`VALIDATION-ROUND37.md` 与 `evidence\r35-*`/`r36-*` 日志）。
- 各协议 lane：`C:\Deepseek\logs\lane-proto-*\`、`lane-f04\`、`lane-ci-r25-fail\`、`lane-mieru-r26-docs\`。
- 机器可读：`release/source-lock.json`、`release/pin-runs.json`、`release/dependencies.json`（仓库内 0ae 树）。
- CI 实读（本知识提交 2026-12-21 07:53:42 +08）：`gh run list --commit 0ae0895083…` 返回的
  8 个 run：50696549239 (Verify, in_progress)、50696549257 (Maintenance ledger, success)、
  50696549274 (Upstream merge guard, success)、50696549219 (Android Core ARM64, in_progress)、
  50696549406 (Android libbox binding, in_progress)、50696549302 (Release contract verification,
  success)、50696549241 (linux-netns-verify, success)、50696549297 (Mobile contract verification,
  in_progress)。final 需重新读回，不引用此快照为最终。

## 使用规则

- `mtime`/读取时间只在「某时点快照」意义上引用；最终文档必须重算 SHA/锁/pin。
- 不得从副本推断最终通过；不得把作者/独立复核 PASS 升格为 `VERIFIED_CI` 或 `VERIFIED_DEVICE`。
- 如果复制文件与来源不同，以原始外部来源为准并在 commit 说明里记差异；不要把本目录当唯一真相。
