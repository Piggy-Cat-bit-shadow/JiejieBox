# P3-TUN testing 候选知识归档（2026-12-21）

> **状态：候选快照，PARTIAL；三类提前源码审通过，最终候选/整项目终审/发布未完成。** 固定坐标为
> `testing` 候选 **`af9c90269bc548e37152741528dd997fbd7ffe60`**（2026-12-21，**未发布**）。
> `release/JIEJIE_VERSION` 仍为 `0.1.65`（下一版目标 `0.1.66`，尚未 bump）；下一版的 tag、附件、
> 版本页、§43.3 发布事实均尚不存在。本目录不替代 `modules/` 的机制正文；它保存本会话的 Debug
> 方法、逐轮台账化证据、口径与开放门禁。final SHA/final CI/Cronet 新 pin/Android 重绑/发布回读后
> 再更新页首和受影响结论，不改写已公开的旧版本事实。

## 阅读地图

| 你想查 | 打开 |
|---|---|
| 本会话如何 Debug、红绿与独立复核的规则、典型陷阱 | [01-session-debug-playbook.md](01-session-debug-playbook.md) |
| r24 `8e852` → `af9c90269b` 改了什么（50 commits）、每个变化落在哪个模块、覆盖与负例 | [02-r24-to-af9c-delta-and-coverage.md](02-r24-to-af9c-delta-and-coverage.md) |
| OPEN-26 逐数据报目的地 guard 的完整演进、反例、bench、r37–r39 FakeIP ownership/flags 闭合 | [03-packet-destination-guard.md](03-packet-destination-guard.md) |
| MASQUE/Naive/TrustTunnel/XHTTP/Mieru/Trojan/VMess/SS/SS2/WG/sing-quic 协议深审与依赖 pin | [04-protocol-audits-and-dependency-fixes.md](04-protocol-audits-and-dependency-fixes.md) |
| 证据等级、作者/复核如何测的、CI 查询快照、pin-runs 与不借用旧 CI 规则 | [05-verification-and-ci-evidence.md](05-verification-and-ci-evidence.md) |
| final candidate 还要闭合什么：Cronet 新 go pin、版本 0.1.66、Android producers/rebind、final CI/pin-runs | [06-open-items-and-release-gates.md](06-open-items-and-release-gates.md) |
| 可入库的外部回执副本与来源清单 | [evidence/README.md](evidence/README.md) |

机制主落点见 [modules/README.md](../../modules/README.md)；当前暂定候选与 pin 见
[BASELINE.md](../../BASELINE.md)；待验收项见 [ACCEPTANCE.md](../../ACCEPTANCE.md) 与
[INVARIANTS.md](../../INVARIANTS.md)。

## 这一候选已经记录了什么

- **三类提前源码审全部通过（源码批，不是最终整项目终审）**：协议 `de85f1c7`（source pass）、
  依赖 `12fa1d34`（source pass）、主仓 **`79ebbed8`**（candidate af9c，source pass）。主仓审认可：
  FakeIP fallback ownership 交付前登记/满 cap 拒绝/UpdateDestination 旧 domain ownership/
  alternate-port 禁用 fallback/existing non-origin 刷新 flag 均已源码确认，前轮身份重认领旁路
  关闭、无继续阻断同根回归；永久 ownership/512 硬上限/保守拒绝保留。允许进入最终候选整合与
  正式消费验证。
- **逐数据报 guard 定稿（af9c）**：类级别声明 + 逐候选准入 + 512 LRU/1 s TTL 代际 stamp +
  outbound 对象链 pin。FakeIP 累计四段：`a71ed`/cf167 初版 endpoint LRU 被 `9a0d21be` 两 HIGH
  退回 → r37 `daaa0f6e2e` 永久 ownership/512 硬上限/TTL 仅 active reply window/无多目标
  fallback/Close 禁重建 → r38 `2830b4f8ca` single-target fallback **交付前**登记 ownership、
  满表拒/UpdateDestination 旧 key；其 flag 旁路被复核退回 → r39 `af9c90269b` shown
  non-origin identity/existing-entry refresh 置 `hasNonOriginRequest`，关闭剩余 fallback 旁路。
  r39 focused 2.707 s/WSL race 7.793 s、full route 471.860 s EXIT0；独立复核 PASS。
- **仍待 final candidate**：Cronet 新 go pin（source f05d→go_only 模式 `0419d737` 复核 PASS；
  publish run `50700096671` 08:30 仍 in_progress；当前 go 发布线/内核 pin 尚未更新），版本号升至
  下一未占用 `0.1.66`、Android producers/双 ABI rebind、final CI/pin-runs verify、最终整项目
  review。**没有最终 CI、final SHA、正式版本页或发布事实。**
- **候选 CI 只是过程证据**：0ae 07:53:42 的 8 条 run 中 4 success/4 in_progress（历史）；fbf
  08:04:50、af9c 08:29:59 的 `gh run list --commit` 均返回 0 行，`origin/testing` 当时仍 0ae。
  `fbf38d4e6d` 只追加了 pin-runs 的 Release contract run `50696549302` success（head 0ae、同
  lock `708da3e4a41b`）；offline check-pin-runs PASS 仅覆盖该 run。af9c 的最终 Verify/CI 未回读。
- **未验边界**：Apple/Android 真机、macOS native-TUN、物理网卡/移动切换、真实外网、官方服务端
  全矩阵、长时/恶意 peer/压力等未验；不得拿本机/WSL loopback 或单元测试替代。

## 证据与口径

- 真实台账（外部工作区，非仓库文件）：
  `C:\Deepseek\.codex-collab\JiejieBox-全仓上游吸收与正式消费-2026-12-17\执行状态与验收台账.md`
  （本报告固定读取至 2026-12-21 08:22 的 825384 B 工作副本，末条 `79ebbed8` 主仓提前审通过）。
- 依赖/source-lock 事实：本候选树的 `release/source-lock.json` 与 `go.mod`（13 go + 3 clients；
  仍是 fbf 的覆盖 run 记录；Cronet 新 pin/版本号可能改变，final 要重算）。
- 外部回执：`C:\Deepseek\.tools\absorb-20261220\logs\`、`C:\Deepseek\logs\lane-main-routing-r26-guard\`、
  `C:\Deepseek\logs\lane-proto-*\`。库存副本与 SHA-256 见 [evidence/README.md](evidence/README.md)；
  未复制所有大日志处保留原路径、时间与读法。
- 证据标签统一使用 `VERIFIED_SOURCE`、`VERIFIED_GIT`、`VERIFIED_UNIT`、`VERIFIED_INTEGRATION`、
  `VERIFIED_INTEROP`、`VERIFIED_CI`、`VERIFIED_DEVICE`、`UNVERIFIED`、`BLOCKED_BY_ENVIRONMENT`。
  「作者/独立复核 PASS」是审计记录，不是新的证据级别；本知识提交没有重跑这些外部命令。
