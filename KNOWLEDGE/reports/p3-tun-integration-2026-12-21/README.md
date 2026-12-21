# P3-TUN testing 候选知识归档（2026-12-21）

> **状态：候选快照，PARTIAL。** 固定坐标为 `testing` 候选
> **`fbf38d4e6dccd278c9aeadc85ea2daec8d97391c`**（2026-12-21，**未发布**）。
> `release/JIEJIE_VERSION` 仍为 `0.1.65`；下一版的 tag、附件、版本页、§43.3 发布事实均尚不存在。
> 本目录不替代 `modules/` 的机制正文；它保存本会话的 Debug 方法、逐轮台账化证据、口径与开放门禁。
> final SHA、最终 CI、Cronet 受控发布与整审回来后再更新页首和受影响结论，不改写已公开的旧版本事实。

## 阅读地图

| 你想查 | 打开 |
|---|---|
| 本会话如何 Debug、红绿与独立复核的规则、典型陷阱 | [01-session-debug-playbook.md](01-session-debug-playbook.md) |
| r24 `8e852` → `fbf38d4e6d` 改了什么（48 commits）、每个变化落在哪个模块、覆盖与负例 | [02-r24-to-fbf-delta-and-coverage.md](02-r24-to-fbf-delta-and-coverage.md) |
| OPEN-26 逐数据报目的地 guard 的完整演进、反例、bench、r37 FakeIP 永久 ownership 与 `393a0b1e` 仍余 single-target fallback 一项 | [03-packet-destination-guard.md](03-packet-destination-guard.md) |
| MASQUE/Naive/TrustTunnel/XHTTP/Mieru/Trojan/VMess/SS/SS2/WG/sing-quic 协议深审与依赖 pin | [04-protocol-audits-and-dependency-fixes.md](04-protocol-audits-and-dependency-fixes.md) |
| 证据等级、作者/复核如何测的、CI run 状态（非最终）、与哪些未验 | [05-verification-and-ci-evidence.md](05-verification-and-ci-evidence.md) |
| 最终 SHA 前还必须闭合什么：FakeIP fallback ownership、final 整审、CI、Cronet 五目标重建、AAR、发布回读 | [06-open-items-and-release-gates.md](06-open-items-and-release-gates.md) |
| 可入库的外部回执副本与来源清单 | [evidence/README.md](evidence/README.md) |

机制主落点见 [modules/README.md](../../modules/README.md)；当前暂定候选与 pin 见
[BASELINE.md](../../BASELINE.md)；待验收项见 [ACCEPTANCE.md](../../ACCEPTANCE.md) 与
[INVARIANTS.md](../../INVARIANTS.md)。

## 这一候选已经记录了什么

- **已落地并复核的源码批**：协议源码批 `de85f1c7` 与依赖源码批 `12fa1d34` 均获**源码批签收**（不是
  整审）；MASQUE `a67cf838`、Naive `c55a695`、TrustTunnel `a30758fb`、XHTTP `e884fe7e`、Trojan
  `846187ef`、sing-quic `616b6cc0` 等各自有复核记录。
- **逐数据报 guard**：类级别声明 + 逐候选准入 + 512 LRU/1 s TTL 代际 stamp + outbound 对象链 pin。
  FakeIP 初版 `a71ed32695`（主仓 `cf167c270b`）的 endpoint LRU 被 `9a0d21be` 两 HIGH 退回；r37
  `2b4ca0a3`/主仓 `daaa0f6e2e` 改为 session 生命周期**永久 ownership**（512 硬上限，满拒新
  endpoint；TTL 只限 active reply window，迟到回复拒绝；多目标无 fallback；Close 禁重建）。
  独立 focused PASS、作者 exact-final full route 471.023 s EXIT0。
- **当前不能关闭的项**：`393a0b1e`（candidate fbf）认可永久归属/512 硬上限/TTL/Close 及 generation
  对象契约，但仍要求 **single-target fallback 成功交付的 remote 也登记 ownership**（遵守冲突
  拒绝与容量；另查 UpdateDestination 旧 domain-key 归属）。只补此项，**最终整审尚未通过**；
  等待新 SHA、重审与 final。见报告 03/06。
- **候选 CI 只是过程证据**：0ae 在 2026-12-21 07:53:42 +08 的八条 `push` run 中，维护台账、
  upstream merge guard、Release contract、linux-netns-verify success；Verify/Android ARM64/
  Android libbox binding/Mobile contract in_progress。r25 `fbf38d4e6d` **只追加 pin-runs 记录**：
  Release contract run `50696549302` success（head 0ae，同 lock `708da3e4a41b`），offline
  check-pin-runs PASS 仅覆盖此 run；08:04:50 `gh run list --commit fbf` 返回 0 行、origin/testing
  时仍 0ae，**fbf 的 Verify/CI pending**。没有任何最终 CI/发布结论；报告 05 有原始 IDs 与口径。
- **Cronet**：f05d 为源码 PASS 但未发布/未消费，kernel pin 仍是 `42b76a07535c`/`01801c0821fb`。
  复用 DF04 原生产物的 run `50697353301` 被 `validateNativeRefreshEvidence` 拒绝（metadata-only
  不算 native refresh）；现行真实重建五目标 run **`50697913241`**（head f05d，08:04 in_progress）。
  完成后读回新 go 伪版本、更新 pin 并 consumer 重验才可写四层身份（报告 04/06）。
- **未验边界**：Apple/Android 真机、macOS native-TUN、物理网卡/移动切换、真实外网、官方服务端
  全矩阵、长时/恶意 peer/压力等未验；不得拿本机/WSL loopback 或单元测试替代。

## 证据与口径

- 真实台账（外部工作区，非仓库文件）：
  `C:\Deepseek\.codex-collab\JiejieBox-全仓上游吸收与正式消费-2026-12-17\执行状态与验收台账.md`
  （本报告固定读取至 2026-12-21 08:06 的工作副本 821360 B：`393a0b1e` 复交仍余 single-target
  fallback ownership；r37 `daaa0f6e2e`/`fbf38d4e6d` 已入候选；末尾 Round38/Cronet 观察仅作注释）。
- 依赖/source-lock 事实：本候选树的 `release/source-lock.json` 与 `go.mod`（13 go + 3 clients；
  后续版本号/Cronet pin 可能改变，final 要重算）。
- 外部回执：`C:\Deepseek\.tools\absorb-20261220\logs\`、`C:\Deepseek\logs\lane-main-routing-r26-guard\`、
  `C:\Deepseek\logs\lane-proto-*\`。库存副本与 SHA-256 见 [evidence/README.md](evidence/README.md)；
  未复制所有大日志时保留原路径、时间与读法。
- 证据标签统一使用 `VERIFIED_SOURCE`、`VERIFIED_GIT`、`VERIFIED_UNIT`、`VERIFIED_INTEGRATION`、
  `VERIFIED_INTEROP`、`VERIFIED_CI`、`VERIFIED_DEVICE`、`UNVERIFIED`、`BLOCKED_BY_ENVIRONMENT`。
  「作者/独立复核 PASS」是审计记录，不是新的证据级别；本知识提交没有重跑这些外部命令。
