# P3-TUN testing 候选知识归档（2026-12-21）

> **状态：候选快照，PARTIAL。** 固定坐标为 `testing` 候选
> **`0ae08950830ec0a978758b6b6b98a02ac0cb49eb`**（2026-12-21，**未发布**）。
> `release/JIEJIE_VERSION` 仍为 `0.1.65`；下一版的 tag、附件、版本页、§43.3 发布事实均尚不存在。
> 本目录不替代 `modules/` 的机制正文；它保存本会话的 Debug 方法、逐轮台账化证据、口径与开放门禁。
> final SHA、最终 CI、Cronet 受控发布与整审回来后再更新页首和受影响结论，不改写已公开的旧版本事实。

## 阅读地图

| 你想查 | 打开 |
|---|---|
| 本会话如何 Debug、红绿与独立复核的规则、典型陷阱 | [01-session-debug-playbook.md](01-session-debug-playbook.md) |
| r24 `8e852` → `0ae0895083` 改了什么、每个变化落在哪个模块、覆盖与负例 | [02-r24-to-0ae-delta-and-coverage.md](02-r24-to-0ae-delta-and-coverage.md) |
| OPEN-26 逐数据报目的地 guard 的完整演进、反例、bench、2 个未决 FakeIP HIGH | [03-packet-destination-guard.md](03-packet-destination-guard.md) |
| MASQUE/Naive/TrustTunnel/XHTTP/Mieru/Trojan/VMess/SS/SS2/WG/sing-quic 协议深审与依赖 pin | [04-protocol-audits-and-dependency-fixes.md](04-protocol-audits-and-dependency-fixes.md) |
| 证据等级、作者/复核如何测的、CI run 状态（非最终）、与哪些未验 | [05-verification-and-ci-evidence.md](05-verification-and-ci-evidence.md) |
| 最终 SHA 前还必须闭合什么：FakeIP 生命周期、final 整审、CI、Cronet Go-only、AAR、发布回读 | [06-open-items-and-release-gates.md](06-open-items-and-release-gates.md) |
| 可入库的外部回执副本与来源清单 | [evidence/README.md](evidence/README.md) |

机制主落点见 [modules/README.md](../../modules/README.md)；当前暂定候选与 pin 见
[BASELINE.md](../../BASELINE.md)；待验收项见 [ACCEPTANCE.md](../../ACCEPTANCE.md) 与
[INVARIANTS.md](../../INVARIANTS.md)。

## 这一候选已经记录了什么

- **已落地并复核的源码批**：协议源码批 `de85f1c7` 与依赖源码批 `12fa1d34` 均获**源码批签收**（不是
  整审）；MASQUE `a67cf838`、Naive `c55a695`、TrustTunnel `a30758fb`、XHTTP `e884fe7e`、Trojan
  `846187ef`、sing-quic `616b6cc0` 等各自有复核记录。
- **逐数据报 guard**：类级别声明 + 逐候选准入 + 512 LRU/1 s TTL 代际 stamp + outbound 对象链 pin。
  `a71ed32695`（主仓 `cf167c270b`）已把 FakeIP 从「仅按 IP/session 初 origin」改为
  「实际 endpoint → 原始目的地」的 512 LRU/2 min idle TTL 映射，并得到 focused 独立复核 PASS。
- **当前不能关闭的高项**：复交 `9a0d21be` 对 generation 对象契约通过，但对候选 `0ae` 的 FakeIP
  **生命周期**仍给两个 HIGH（淘汰后可重认领；多目标 unknown 仍可回退 single-target）。等待
  `lane-main-routing-r22` 修复、新的 final SHA、独立复核与整审。见报告 03/06。
- **候选 CI 只是过程证据**：2026-12-21 07:53:42 +08:00 实读 0ae 的八条 `push` run，维护台账、
  upstream merge guard、release contract、linux-netns-verify 已 success；Verify、Android ARM64、
  Android libbox binding、Mobile contract 仍在 in_progress。**没有任何最终 CI/最终发布结论**；
  final SHA 会重跑，读回方法与原始 IDs 在报告 05。
- **Cronet**：f05d 为 Go-only 源码 PASS 但未发布/未消费，kernel pin 仍是 `42b76a07535c`/`01801c0821fb`；
  DF04 原生未重编。最终须受控 Go-only 发布 + pin + consumer 重验后写四层身份（报告 04/06）。
- **未验边界**：Apple/Android 真机、macOS native-TUN、物理网卡/移动切换、真实外网、官方服务端
  全矩阵、长时/恶意 peer/压力等未验；不得拿本机/WSL loopback 或单元测试替代。

## 证据与口径

- 真实台账（外部工作区，非仓库文件）：
  `C:\Deepseek\.codex-collab\JiejieBox-全仓上游吸收与正式消费-2026-12-17\执行状态与验收台账.md`
  （本报告固定读取至 2026-12-21 07:46 的末条 `9a0d21be` 退回）。
- 依赖/source-lock 事实：本候选树的 `release/source-lock.json` 与 `go.mod`（13 go + 3 clients；
  后续版本号/Cronet pin 可能改变，final 要重算）。
- 外部回执：`C:\Deepseek\.tools\absorb-20261220\logs\`、`C:\Deepseek\logs\lane-main-routing-r26-guard\`、
  `C:\Deepseek\logs\lane-proto-*\`。库存副本与 SHA-256 见 [evidence/README.md](evidence/README.md)；
  未复制所有大日志时保留原路径、时间与读法。
- 证据标签统一使用 `VERIFIED_SOURCE`、`VERIFIED_GIT`、`VERIFIED_UNIT`、`VERIFIED_INTEGRATION`、
  `VERIFIED_INTEROP`、`VERIFIED_CI`、`VERIFIED_DEVICE`、`UNVERIFIED`、`BLOCKED_BY_ENVIRONMENT`。
  「作者/独立复核 PASS」是审计记录，不是新的证据级别；本知识提交没有重跑这些外部命令。
