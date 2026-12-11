# 历史债务台账归档（本机全集，2026-12-11 汇集）

## 这是什么

本目录把散落在这台机器上的历史债务台账收进知识库，供下一轮写「历史债务处理报告」时直接取用。它是**原件归档**：不重写结论、不合并冲突、不重新裁决；每一份都保持 2026-12-05～12-07 债务专项当时的写法，新增的只有本页索引与 [`MANIFEST.md`](MANIFEST.md)。

**它描述的是 2026-12-05～12-07 的台账状态，不是当前树。** 当前验收目标仍看 [知识库入口](../../README.md)；口径与当时分布的总说明见 [技术债模块](../../modules/technical-debt.md)；更早的四文件快照在 [`technical-debt-2026-12-06/`](../technical-debt-2026-12-06/README.md)。不要把这里的行数当成今天的债务规模。

> **12-11 复核已更新**：本目录的 `01`–`05` 是 2026-12-07 的原始台账；2026-12-11 的逐条复核在
> [`06-recheck-2026-12-11/README-recheck.md`](06-recheck-2026-12-11/README-recheck.md)。
> 复核结论是关闭 **77** / 开放 **176**（与 12-07 相同）：没有新增关闭或重开；`S05`/`RS04` 判据待回填，`MH03` 只完成一半验收；
> 四天开发没有把债务降下来，原因见复核页。**写报告请从复核页开始。**

## 先读什么

| 顺序 | 读什么 | 为什么 |
| --- | --- | --- |
| 0 | [`06-recheck-2026-12-11/README-recheck.md`](06-recheck-2026-12-11/README-recheck.md) | **12-11 复核**：关闭 77 / 开放 176、三件改变、16 行复核事实、22 行关闭行重跑清单 |
| 1 | [`01-master/B-债务-主账与批次记录.md`](01-master/B-债务-主账与批次记录.md) | 口径（什么叫“核销”）、B1–B3 余额推导、六类历史缺件、风险与诚实边界 |
| 2 | [`01-master/B-债务-全量核销报告-20261206.md`](01-master/B-债务-全量核销报告-20261206.md) | 12-06 全量核销的结果与 41 行状态变更的类型 |
| 3 | [`01-master/B-总账-20261207k.md`](01-master/B-总账-20261207k.md) | **最终 253 行总账**（12-07 03:18）；11 列：组/键/原状态/现状态/验收/证据/本轮动作/owner/阻塞/解除条件/复核人 |
| 4 | [`01-master/债务-关闭证据索引.md`](01-master/债务-关闭证据索引.md) | 每条关闭记录指向的命令、日志与提交；要复核某一行时从这里进 |
| 5 | [`02-batches/W4-owner-scope-ledger.md`](02-batches/W4-owner-scope-ledger.md) | 按 owner 切分：`kernel`=主仓、`deps`=依赖仓、`client`=客户端、`release`=发行 |
| 6 | [`03-gaps/`](03-gaps/) 与 [`04-decisions/`](04-decisions/) | 还没清掉的真实缺口，以及哪些是裁决、哪些已延后 |

`05-source-ledgers/` 是主账引用的逐仓/上游来源账；只有在需要回到“这一行最初从哪来”时才读。

## 最终总账（2026-12-07 03:18 基线）的数字

> 以下数字是 12-07 基线。12-11 复核后仍为 **关闭 77 / 开放 176**；逐行判定见 [`06-recheck-2026-12-11/`](06-recheck-2026-12-11/README-recheck.md)。

253 行、253 个唯一 `(group, id)` 键。按“已闭环/未闭环”分：

| 分类 | 行数 | 明细 |
| --- | --- | --- |
| 已闭环 | **77** | `FIXED_AND_VERIFIED` 52、`NOT_APPLICABLE` 13、`SUPERSEDED` 7、`EQUIVALENT_IMPLEMENTATION` 5 |
| **仍需处理** | **176** | 见下表 |

| 阻塞类型 | 行数 | 含义 |
| --- | --- | --- |
| 需宿主 | 75 | 真机/签名/设备/特权宿主；每行写明缺什么宿主 |
| 可本机实施 | 64 | 仍可在本机改代码/补测试的行 |
| 已裁决延后 | 16 | 已有裁决，等下一次 pin bump 或下一版本 |
| 需裁决 | 7 | 产品/架构二选一，尚未签 |
| 需裁决 + 需客户端实现 | 5 | 客户端入口缺失，先要产品裁决 |
| 需客户端实现 | 3 | 客户端仓需要新增入口 |
| 需前置 | 3 | 依赖/材料/生成物缺失 |
| 未分类 | 3 | 12-07 收尾新行，尚无阻塞归类 |

按 owner：`protocol` 91、`daemon` 24、`apple` 24、`lifecycle` 21、`route` 20、`release` 18、`runtime` 15、`client` 13、`kernel` 12、`deps` 7、`ci` 4、`adapter` 2、`httpclient` 1、`route/tun` 1。

按组（组是专项工作流，不是仓库）：`g7-eg` 28、`g13-obct` 25、`g5-apple` 24、`g4-llx` 20、`g11-dsrt` 19、`g10-fpv` 18、`g12-rspw` 16、`g6-cam` 16、`g9-stqmh` 15、`g1-tu` 14、`g14-dp` 14、`g2-p` 13、`g3-dm` 13、`g8-s` 13、`g15-h` 3、`fix-ledger-2` 1、`NEW-2026-12-06` 1。

> 行数随时点变化：12-05 基线写作 **379 行**，12-06 核销版是 **248 行**，12-07 收尾总账是 **253 行**。本目录以 253 行为最新；旧数字见对应文件，不能直接相减。

## 目录结构

```text
historical-debt-ledgers-2026-12-11/
├── README.md                 本页
├── MANIFEST.md               62 份归档的字节数、行数与 sha256
├── 01-master/                主账：11 份
├── 02-batches/               批次与窗口：26 份
├── 03-gaps/                  六类历史缺件：6 份
├── 04-decisions/             裁决：4 份
├── 05-source-ledgers/        主仓 docs/ 中已被主账引用的来源账：10 份
└── 06-recheck-2026-12-11/    12-11 复核：5 份
```

| 组 | 内容 |
| --- | --- |
| [`01-master/`](01-master/) | 253 行总账、253 键清单、逐条关闭证据索引、主账叙事、全量核销报告、账本复算、两轮 delta、12-05 待处理队列、两条新增/回执 |
| [`02-batches/`](02-batches/) | B1–B5 批次记录与逐行处置（batch dispositions）、W1–W7 六个窗口的逐行核销表与收尾批次、W4 的 owner 切分/全量分类/行级结论/行级台账 |
| [`03-gaps/`](03-gaps/) | 11-18 首批 128 的终态决定、11-19 第二批 28 的逐条补全、12-02 quic-go 396 条逐 commit 表与 427 对账、11-11 的 31 条锚点、退役 HOLD 059/082 |
| [`04-decisions/`](04-decisions/) | 已裁决/已延后记录、36 行待决清单、裁决事实包（md + 逐行表） |
| [`05-source-ledgers/`](05-source-ledgers/) | `docs/fork/sing-tun-107-ledger.md`、`upstream-53-ledger.md`、退役批（ledger/batch2/unmarked）、`docs/final-audit/ISSUE-LEDGER.md`、`docs/audits/protocol-upstream-sync/UPSTREAM_LEDGER.md`、`debt-decisions-2026-12.md`、`lifecycle-scope-resource-ledger.md` |
| [`06-recheck-2026-12-11/`](06-recheck-2026-12-11/) | 12-11 复核：253 行带复核列的台账、逐行增量、关闭行重放、Codex 审核意见 |

## 仓库范围

主账覆盖主仓 **JiejieBox** 与知识库 17 仓范围中的依赖/客户端：

`sing`、`sing-tun`、`sing-quic`、`quic-go`、`utls`、`wireguard-go`、`sing-anytls`、`mieru`、`cronet-go`、`naiveproxy`、`sing-box-for-android`、`sing-box-for-apple`、`sing-box-for-desktop`、`sing-box-dashboard`、`satelite-one`、`JiejieBoxFlutter`。

**怎么定位某一行属于哪个仓**：总账没有仓库列，每行的 `evidence` 列给出实际路径/仓标记（例如 `sing-tun@v0.9.7-...`、`android@337641b:...`、`desktop@cbd27f73d7:...`、`JiejieBox/protocol/...`）。不要按组名猜仓库：组是专项工作流，同一组可以横跨多仓。

依赖仓的专项来源账集中在 `05-source-ledgers/`：`sing-tun-107-ledger.md` 是 sing-tun 的 107 行账，`B-gap-1202-quicgo-396` 是 quic-go 的 396 条逐 commit 表，`UPSTREAM_LEDGER.md` 是协议/上游同步账，`ISSUE-LEDGER.md` 是最终审计问题账。其余仓由总账逐行覆盖。

## 三条真实缺口（台账自己没藏）

1. **quic-go 166 条未裁决提交**：12-02 的 427 条对账里，396 条能精确还原，但 63 条文件级裁决只覆盖 230/396，剩 166 条未逐条裁决 → [`03-gaps/B-gap-1202-reconcile.md`](03-gaps/B-gap-1202-reconcile.md) 与 [`B-gap-1202-quicgo-396.md`](03-gaps/B-gap-1202-quicgo-396.md)。
2. **11-18 首批 128 条终态 UNVERIFIED**：原件 MD+CSV 均缺、无逐条 id；恢复条件 = 找到原件或按 11-19 URL 反查 → [`03-gaps/B-gap-1118-决定.md`](03-gaps/B-gap-1118-决定.md)。
3. **8 条日期推断关闭**：上游已关、pin 日期晚于关闭日，未逐 commit 定位修复；在 11-19 表的 `basis` 列已标注，不能当作逐条验证 → [`03-gaps/B-gap-1119-28.md`](03-gaps/B-gap-1119-28.md)。

## 来源、形态与转换

- **本机来源根**：`C:\Deepseek\.codex-collab\JiejieBox-三项工作统筹-2026-12-05\`（`audit\` 与 `债务八窗口接续\`）。`审核交付\` 下的 ZIP、工作树和 `W*-回传\debt\` 里的 323 份执行日志是这些台账的原始证据，**未重复收录**；要复核时按关闭证据索引里的命令回原路径取或重跑。
- **仓内来源**：`05-source-ledgers/` 的 10 份取自 `Piggy-Cat-bit-shadow/JiejieBox@8968e989c4ae795b0cf992c80fcb47252f54165a` 的 `docs/`，按原样复制；它们内部的相对链接仍按 `docs/` 原位置解析，若在 GitHub 上点不动，回到 `docs/` 的同一路径。
- **形态**：`.md` 原样复制；`.tsv` 转成 `.md`，把表格原文放进 `tsv` 代码块，只加标题和出处行，**表格内容未改**。原因：`KNOWLEDGE/` 必须保持纯 markdown——AAR 输入选择按扩展名过滤，`KNOWLEDGE/` 下出现 `.tsv` 会改变 0.1.60 的 AAR 摘要（见提交 `c5f4a693`）。
- **未收录**：执行日志、Codex 会话记录、ZIP/SHA256 包、一次性运行输出；以及 `docs/fork/upstream-retirement-unmarked.tsv`（3,789 行 / 1.25 MB 的生成表），它已在仓内 `docs/fork/`，需要时直接读原路径。

## 维护规则

- 本目录是**历史快照**，不随当前开发刷新；新一期台账另建日期目录，用 delta 指向旧件，不改这里。
- 归档件保持原样；发现原件有错，在下一期目录写订正记录并链接本目录对应文件，不在这里改字。
- 只允许 `.md`（原因见上）；不要把 `.tsv`/`.csv`/`.py` 放进 `KNOWLEDGE/`。
- `06-recheck-2026-12-11/` 是当前判定；`01`–`05` 的 12-07 状态只作历史基线，引用时写明时点。

---

汇集时间：2026-12-11。台账最后回填：2026-12-07 03:18（UTC+08:00）。核验快照：`testing@8968e989c4ae795b0cf992c80fcb47252f54165a`。
