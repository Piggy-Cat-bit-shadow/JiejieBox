# 技术债篮（Technical debt register）

**快照时点：2026-12-06**（主账最后一次回填）。本页把本机负债台账整理成可读的知识；
**原件已归档**在 [`reports/technical-debt-2026-12-06/`](../reports/technical-debt-2026-12-06/README.md)。它描述的是当时的树，
不是当前状态——当前验收目标见 [`README.md` § 开发入口](../README.md)。

**更全的台账全集**（2026-12-11 汇集，含 12-07 收尾总账、批次/窗口核销、历史缺件与裁决）：
[`reports/historical-debt-ledgers-2026-12-11/`](../reports/historical-debt-ledgers-2026-12-11/README.md)。
本页的 379/244 等数字是 12-06 及更早口径；12-07 最终总账按 `(group, id)` 去重为 253 行，两者不要直接相减。

## 账本口径

| 项 | 值 |
| --- | --- |
| 行数 | **379** = 377 唯一裸 id + 2 个十六进制 id |
| 需处理 | `needs_work ≠ NO` 共 **244**（DECIDE 73 / YES 85 / VERIFY 86） |
| “核销”定义 | 该行 `needs_work` 降为 `NO`，**且**原 acceptance 有本轮执行证据；是否新增 `FIXED_AND_VERIFIED` 另计 |
| 证据等级 | 用 §16 的唯一口径：`VERIFIED_UNIT` / `VERIFIED_INTEGRATION` / `VERIFIED_CI` / `VERIFIED_ARTIFACT` / `VERIFIED_SOURCE` / `BLOCKED_BY_ENVIRONMENT` |

**口径本身就是结论的一部分**：不同人对“核销”的理解不同，账本就会差出几十行。
因此本页先固定口径，再给数字。

## 当时的分布（2026-12-06 10:00 回填后）

```text
CONFIRMED_OPEN                   83
PARTIAL                          55
IMPLEMENTED_VERIFICATION_OWED    35
DESIGN_DECISION_REQUIRED         32
FIXED_AND_VERIFIED               17
BLOCKED_BY_ENVIRONMENT            9
EQUIVALENT_IMPLEMENTATION         8
UNVERIFIED                        6
NOT_APPLICABLE                    1
```

| 阻塞类型 | 条数 | 解除条件 |
| --- | --- | --- |
| 需环境 | 79 | 对应宿主上按 acceptance 复跑并归档（macOS TUN、Linux 特权/netns、Android 真机、官方旧对端、CI 宿主） |
| 需裁决 | 73 | 产品/发行/策略二选一，由对应 owner 出裁决记录 |
| 待前置 | 47 | 依赖升级或材料补齐 |
| 账本待修正 | 1 | `g5-apple/AP08` 的 status/needs_work 语义对齐 |

## 三条真实缺口（当时未清、本页不隐藏）

1. **quic-go 166 条未裁决提交**。12-02 的 427 条对账里，396 条能精确还原，
   但 **63 条文件级裁决只覆盖 230/396**，剩 166 条未裁决。这是新发现的真实缺口，
   不是一次能清的。
2. **11-18 首批 128 条终态 UNVERIFIED**。原件 MD+CSV 均缺、无逐条 id；恢复条件 =
   找到原件或总领授权按 11-19 URL 反查。“整批 UNVERIFIED”是材料缺失下的诚实终态。
3. **8 条日期推断**。11-19 的 28 条里有 8 条属“上游已关、pin 日期晚于关闭日”，
   **未逐 commit 定位修复**；在 TSV 的 `basis` 列已标注，不得当作逐条验证。

## 为什么要把它归档进知识库

这份账本的价值不在“还有多少条没修”，而在三件事：

- 它记下了**哪些“已修”其实只是“推断”**（日期推断 8 条、模型等价 8 条）；
- 它把**环境阻塞与真正没做分开**（需环境 79 vs 可本机推进 34），
  避免下一个人拿着“未完成”清单去重做已经做过的事；
- 它把**证据等级写进每一行**，让“核销”可被反查而不是只能信任。

## 怎么用它

- 要知道某个旧 id 当时是什么状态：查 [`债务-键清单.md`](../reports/technical-debt-2026-12-06/%E5%80%BA%E5%8A%A1-%E9%94%AE%E6%B8%85%E5%8D%95.md)（原 `.tsv` 的同一份数据，放在 `tsv` 代码块里；见该文件开头的说明）；
- 要知道某条“已关”靠什么：查 [`债务-关闭证据索引.md`](../reports/technical-debt-2026-12-06/%E5%80%BA%E5%8A%A1-%E5%85%B3%E9%97%AD%E8%AF%81%E6%8D%AE%E7%B4%A2%E5%BC%95.md)，里面逐条给命令、日志与提交；
- 要知道当时的完整叙事：读 [`B-主账与批次记录.md`](../reports/technical-debt-2026-12-06/B-%E4%B8%BB%E8%B4%A6%E4%B8%8E%E6%89%B9%E6%AC%A1%E8%AE%B0%E5%BD%95.md)。

**不要**把本页的数字当成当前债务规模：它是 2026-12-06 的快照，而且账本自己声明
“本表不预支部分通过”。

## Evidence level

- `VERIFIED_SOURCE`：上表的口径、计数与阻塞分类逐条读自原主账与回填回执。
- `VERIFIED_GIT`：快照引用的候选为 `e61e7dd26`（与 `origin/testing` 一致）与 `1836b1680`（`integ/2026-12-05`）。
- `UNVERIFIED`：本页不重新验证任一条账本结论；那需要回到当时的树按证据索引重跑。


## 当前状态（2026-12-12，施工窗口覆盖本页 12-06 口径）

本页记录的是 2026-12-06 的快照（379 行 / 244 需处理），**不是当前债务规模**。当前口径见
[FINAL-LEDGER-2026-12-12](../reports/historical-debt-ledgers-2026-12-11/06-recheck-2026-12-11/FINAL-LEDGER-2026-12-12.md)：

| 状态 | 176 条复核内 | 说明 |
| --- | ---: | --- |
| CLOSED | 101 | 含本轮新增 6 条（AP07、L06、NEW-G-02、D09、NEW-E-02、G08）；OB12 按 R5 结论仍 OPEN |
| WAIVED_NO_HOST | 20 | 六件套齐备，缺宿主/对端 |
| BLOCKED_BY_INTEGRATION | 23 | 共同根因（客户端缺 `underAppStore`）已修并进候选；逐条判定待构建证据 |
| VERIFY | 3 | PW08（Android 顺序日志）、MH03-AppleUI（macOS）、NEW-H-03（多网卡宿主） |
| OPEN | 7 | T02/T06/T08（需 re-pin 的时机问题）、AP01（待裁决）、C01（缺输入，PAUSED）、NEW-E-05（缺 disposition ledger） |
| DECIDE | 2 | A13 pin 真值源、C04 桌面范围 |
| DEFERRED_0.1.62 | 17 | 已裁决延后 |
| OTHER_WINDOW | 3 | E02/E03/E04 |

加 77 条 12-07 原已闭 = **179/253**。旧 110/108/25/96 与 95/20/23/5/11 等数字只作历史过程，不是当前入口。
