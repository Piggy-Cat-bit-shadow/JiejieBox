# B 缺件 ③：12-02 的 427 条逐 commit 覆盖缺口 · 对账结果

日期：2026-12-05（B3 轮）
产物：`B-gap-1202-quicgo-396.tsv`（396 行逐 commit 表）

## 1. 427 的构成（复算成立）

22（sing）+ 396（quic-go）+ 1（sing-anytls）+ 8（cronet-go）= **427**。
683 = 101 + 22 + 107 + 5 + 396 + 1 + 2 + 0 + 8 + 41 亦成立（与包内 `ledger-batches\report.md:33` 一致）。

## 2. quic-go 396：分母被精确还原

包内原话是“`COORDINATES.md` 的 396 是 **behind 计数**，而 `quic-go-adjudication.tsv` 只有 63 行且是**文件级**，两者不是同一分母”。

本轮实测（本地 `C:\Deepseek\quic-go`，只读 git）：

```
61b6144fd83e  = 2026-11-28  Merge upstream v0.61.0-sing-box-mod.15
65dfae751cb1  = 2026-11-30  Fix Transport packet codec capabilities, receive sizing, and raw packet I/O
cab8c762d29d  = 2026-12-02  Merge upstream SagerNet/quic-go dev (65dfae751cb1) into sagernet
5dcec28705e3  = 2026-12-02  fix(build): drop the stale quic-package msgx stubs  ← 当前 pin

git merge-base --is-ancestor 65dfae751cb1 5dcec28705e3  → 0（已合入）
git rev-list --count 61b6144f..65dfae75  → 396   ← 与 396 逐字吻合
```

即：396 = `cab8c762` 这次合并从上游 dev 带入的提交数；当前 pin 已包含全部 396 条。**behind 计数不再悬空**，`B-gap-1202-quicgo-396.tsv` 给出逐 commit（sha/date/subject/改动文件数/命中的 63 文件级裁决单元）。

## 3. 关键发现：63 文件级裁决**不等于** 396 条的完整替代

逐 commit 与 63 个文件级裁决单元求交：

| 指标 | 数值 |
| --- | ---: |
| 396 条提交 | 396 |
| 至少改动 1 个被裁决文件的提交 | **230** |
| 未触及任何被裁决文件的提交 | **166（41.9%）** |

结论：`quic-go-adjudication.tsv` 的 63 个文件级行只能覆盖 230/396 条提交；**166 条提交改动的文件从未进入文件级裁决**。所以“63 文件级 = 396 的另一种分母”这一说法**不成立**——两者不是同一覆盖面的两种表示，而是“63 个文件被裁决、其余文件未裁决”。这是本轮对包内结论的**修正**（原报告只说“不是同一分母”，本轮给出比例与清单）。

处理建议（下一批 B4）：
1. 对 166 条未覆盖提交按文件聚类，产出“未裁决文件清单 + 每条提交的行为影响”；
2. 优先处理 **产品实际消费的文件**（`internal/ackhandler`、`http3`、`internal/quic`、`internal/wire` 等），纯测试/文档提交可批量标 N/A；
3. 逐条处置写入 `quic-go-adjudication.tsv` 的扩展列（`commit_sha`、`disposition`），不再另开表。

## 4. 其余三仓（22 / 1 / 8）

| 仓 | 条数 | 现状 | 本轮动作 |
| --- | ---: | --- | --- |
| sing | 22 | 无逐 commit 台账；包内未记 base/tip | 未生成；需先固定 base/tip（`mergereport\COORDINATES.md` 未随包交付） |
| sing-anytls | 1 | 无独立台账 | 单条可直接补，待 B4 |
| cronet-go | 8 | 无逐 commit 台账 | 同 sing |

诚实边界：本轮只还原了 quic-go 的 396；另 31 条（22+1+8）因包内没有记录比较区间，**无法在不猜 base/tip 的前提下生成可核对的表**。已试路径：`mergereport/`（16042 文件）全目录扫描、`batches.tsv`、`REMEDIATION.md:112`、`ledger-batches\report.md`；均未给出区间端点。解除条件：总领/原审计提供两端 SHA，或授权用“当前 pin 的 upstream merge-base ↔ 当时 upstream dev tip”近似（会引入区间误差，需标注）。
