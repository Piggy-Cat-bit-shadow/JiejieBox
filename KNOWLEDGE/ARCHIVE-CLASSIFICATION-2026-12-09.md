# 历史文档分类（Archive classification, 2026-12-09）

按 `REFRESH.md` §29 的四类给 `KNOWLEDGE/` 的历史文档归类。**规则优先于逐份判断**：按路径前缀归类，
同一条规则下的文件共享同一理由；拿不准时按 `REFRESH.md` 的规定归 `ARCHIVE`。

本次统计：**70 份 KEEP、12 份 ABSORB、107 份 ARCHIVE、0 份 DELETE**
（合计 189 份 `.md`，未归类 0 份）。

| 类别 | 范围与理由 | 文件数 |
|---|---|---|
| ABSORB | 依赖分叉审计结论已进 `child-repositories.md` | 4 |
| ABSORB | 分叉整合结论已进 `child-repositories.md`；只需保留决策与回滚要点 | 7 |
| ABSORB | 增量映射是方法产物，结论应并入 `REFRESH.md` 的合并规则 | 1 |
| ARCHIVE | 0.1.45 发布窗口的证据与交接 | 12 |
| ARCHIVE | Windows 共存与审计的现场记录 | 11 |
| ARCHIVE | 一次性故障复盘 | 1 |
| ARCHIVE | 一次性行号审计 | 1 |
| ARCHIVE | 兼容性记录，结论已进模块 | 1 |
| ARCHIVE | 协议升级窗口的收尾报告 | 1 |
| ARCHIVE | 历史刷新记录：留作「那次刷新做了什么」的证据 | 2 |
| ARCHIVE | 历次发布/暂停的现场记录 | 24 |
| ARCHIVE | 同上 | 4 |
| ARCHIVE | 同上，模块级快照 | 1 |
| ARCHIVE | 带日期的校准快照：当时有效，不是当前事实 | 8 |
| ARCHIVE | 当轮未完成项，已被后续轮次取代 | 1 |
| ARCHIVE | 早期版本的网络链路与 Action/Release 总结 | 1 |
| ARCHIVE | 架构收敛期的审计 | 4 |
| ARCHIVE | 核心审计与调试报告：结论已进模块，报告留作证据 | 24 |
| ARCHIVE | 调试与收尾报告：机制已进模块，报告留作失败与取舍证据 | 11 |
| KEEP | 0.1.60 的运行与性能实测，当前设备证据 | 1 |
| KEEP | pin 与校准窗口的当前记录，受门禁 | 1 |
| KEEP | 仍是当前矩阵与跨项目学习的主线；`MASTER_PLAN.md` 的 55 项矩阵受 `check-knowledge-facts.py` 门禁 | 28 |
| KEEP | 任务 → 文件索引 | 1 |
| KEEP | 刷新方法本身 | 1 |
| KEEP | 失败探索的负面清单，施工前必读 | 1 |
| KEEP | 开发层入口，受门禁 | 1 |
| KEEP | 性能因子 | 1 |
| KEEP | 报告索引，受门禁（每个目录必须登记一次） | 1 |
| KEEP | 提交索引 | 1 |
| KEEP | 架构总览 | 1 |
| KEEP | 模块正文，知识库主体 | 29 |
| KEEP | 硬性不变量清单 | 1 |
| KEEP | 项目概貌与结束坐标 | 1 |
| KEEP | 验收口径 | 1 |

## 为什么 DELETE 是 0

`DELETE` 的定义是"重复、过期，或已被完全取代、不再有任何证据价值的"。除了当场读过的四份以外，本轮没有
逐份打开全部历史报告，所以**不宣布任何一份可删**——把没读过的文档标成 DELETE，正是这份知识库一直在防的
那种"看起来干净"。四个候选（`reports/core/_boxdd_audit.md`、`_ci_reaudit.md`、`_root_test_audit.md`、
`_kb_delta_map.md`）是带提交号的一次性审计，体量与信息量都不小；`_kb_delta_map.md` 已归 `ABSORB`，
其余三份保持 `ARCHIVE`，等真有人读过再说。

## 这张表怎么用

- **KEEP**：可以当当前事实读；其中受门禁的（README/BASELINE/reports README/矩阵）改动后必须跑
  `scripts/ci/check-knowledge-facts.py`。
- **ABSORB**：结论应进正文；在吸收完成前，它仍是证据而不是事实。
- **ARCHIVE**：可以引用为"当时发生了什么"，**不得**当作当前行为。
- **DELETE**：本轮为空；将来若判定，先看是否有模块已完整吸收它的结论。
