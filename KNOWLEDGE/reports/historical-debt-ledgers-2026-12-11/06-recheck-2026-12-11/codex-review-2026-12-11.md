# Codex 独立审核 · 2026-12-11 债务台账复核

## 审核方式

- 审核者：Codex CLI（`gpt-6.2-sol`，high reasoning，`--sandbox read-only`，cwd `C:\Deepseek`）。
- 材料：`delta-2026-12-11.md`、`B-总账-20261211.tsv`（253 行）、`replay-closed-2026-12-11.md`；复核用浅克隆 `C:\Deepseek\.tmp\debt-recheck\repo`（HEAD `577b4f67`）与 `C:\Deepseek\sing-tun`。
- 过程：先做一轮全量扫描（确认 76/177 算术，并指出 S05 原台账已记录替代判据）；再对 6 个关键点做聚焦复核并给出结论。全量扫描阶段覆盖了 43 行“涉改未复核”的逐行 accept/basis，但未形成最终逐行判决；本页记录聚焦复核的可复算结论。
- 结论：**APPROVE-WITH-CORRECTIONS**。

## Codex 的 6 点核对

1. **TSV 算术**：253 行，关闭 76，开放 177；关闭四类 34/22/19/1，开放四类 2/15/43/117，与 `delta:20–31` 一致。
2. **MH03：部分（按现有证据）**。运行中删档和两代之间删档的用例通过；未给出 reload 与退出写盘交错、写盘中途退出后重启不重发旧地址的断言。`delta:37`
3. **S05**：TSV 最后两列只记录 `TestDualStack` 零命中，原台账「本轮动作」未核实。若已记录构造点及整包复跑，重开过重，建议**保持关闭并加判据备注**。`B-总账-20261211.tsv:221`
4. **T02/T06/T08：确认**。`ba4550bc359f` 仍用 `time.Sleep`，无 `stack_go_poller_*`，三个 transmit 钩子仍返回 `0/false/false`。`tun_read_error.go:18–24`、`stack_go_io_memory.go:215–224`
5. **G08**：`delta:49` 记载 1/13 过期，`cronet-go/go` 为 `956013155a1e → 3c63a22296c1`；Codex 的浅克隆未独立回读远端。
6. **NEW-E-05**：`delta:51` 记载 `d104cced` 仅接 `workflow_dispatch`，未接 PR/merge 门；浅克隆无法解析候选 `577b4f67`，触发器未独立核实。

## 本轮采纳

| Codex 意见 | 处理 |
| --- | --- |
| MH03 暂缓认定关闭，直到补齐写盘中断及重启断言 | **采纳**。MH03 维持 `IMPLEMENTED_VERIFICATION_OWED/VERIFY`；台账 `12-11复核` 写“已复核变化”，依据写明两个用例 PASS 但缺“写盘中断”半。 |
| S05：若替代判据已记录，撤销重开并同步重算 §1 | **采纳**。核对原台账 `本轮动作`：确已记录“`-run TestDualStack` 0 命中的账本缺陷已在 B3b 订正，现由构造点测试替代；整包 633 RUN/633 PASS”。S05 改为“维持关闭-判据待回填”。 |
| S05 同一口径适用 RS04 | **采纳**。RS04 的测量日志与真实 census 测试存在，缺的是 acceptance 路径/测试名；改为“维持关闭-判据待回填”。 |
| T02/T06/T08 确认 | 无修正。 |
| G08 / NEW-E-05 未独立核 | 保留我方 `git ls-remote` 与 workflow 文件证据；报告中注明 Codex 的浅克隆限制。 |

## 修正后的数字

- 关闭 **77** = 34 可沿用 + 22 证据需重跑 + 19 外部锚点 + 2 判据待回填。
- 开放 **176** = 16 已复核变化 + 43 涉改未复核 + 117 无近四日改动。
- 与 12-07 相比：关闭/开放均为 0 变化；没有新增关闭，也没有状态重开。

## 审核限制

- Codex 使用浅克隆，无法解析 `577b4f67` 及更早对象，故 G08/NEW-E-05 的远端事实以我方 `git ls-remote`/文件读取为准；Codex 未独立复跑。
- Codex 未重跑 MH03 的定向测试，只审了测试语义与我方 `replay` 记录中的 7 例 PASS。
- 本页是审核意见的整理，不替代原始 `codex-review-tight.log` 与 `codex-review.log`；两者保存在本机 `C:\Deepseek\.tmp\debt-recheck\`，未随知识库复制。
