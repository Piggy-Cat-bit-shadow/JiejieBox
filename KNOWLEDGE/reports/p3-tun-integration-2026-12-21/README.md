# P3-TUN testing 候选知识归档（2026-12-21）

> **状态：候选快照，PARTIAL；三类提前源码审通过，最终候选/整项目终审/发布未完成。** 固定坐标为
> `testing` 候选 **`fe13fc27644b8dceb62242ab73ad539ed4958f5f`**（**0.1.66 候选，未声明占用、未发布**）。
> `release/JIEJIE_VERSION` 与 `release/source-lock.json` 的 `release_version` 已是 **0.1.66**
> （ce497/fe13 候选准备），但**没有 v0.1.66 tag、正式版本页、附件或 §43.3 发布事实**；公开版仍是
> `v0.1.65`。本目录保存 Debug 方法、逐轮台账化证据、口径、final candidate 门禁与 DRAFT 草稿；
> final SHA/final CI/Android 重绑/发布回读后再更新页首和受影响结论，不改写已公开旧版本事实。

## 阅读地图

| 你想查 | 打开 |
|---|---|
| 本会话如何 Debug、红绿与独立复核的规则、典型陷阱 | [01-session-debug-playbook.md](01-session-debug-playbook.md) |
| r24 `8e852` → `fe13fc2764` 改了什么（54 commits）、每个变化落在哪个模块、覆盖与负例 | [02-r24-to-fe13-delta-and-coverage.md](02-r24-to-fe13-delta-and-coverage.md) |
| OPEN-26 逐数据报目的地 guard 的完整演进、反例、bench、r37–r39 FakeIP ownership/flags 闭合 | [03-packet-destination-guard.md](03-packet-destination-guard.md) |
| MASQUE/Naive/TrustTunnel/XHTTP/Mieru/Trojan/VMess/SS/SS2/WG/sing-quic 协议深审；Cronet Go-only 四层 | [04-protocol-audits-and-dependency-fixes.md](04-protocol-audits-and-dependency-fixes.md) |
| 证据等级、作者/复核记录速查、fe13 CI 快照、Android producer 状态、pin-runs 与不借用旧 CI 规则 | [05-verification-and-ci-evidence.md](05-verification-and-ci-evidence.md) |
| final candidate 还要闭合什么：Android producers/rebind、final CI/pin-runs、最终整项目 review、发布回读 | [06-open-items-and-release-gates.md](06-open-items-and-release-gates.md) |
| **DRAFT** 0.1.66 版本页（不进入正式索引，未发布） | [07-DRAFT-release-page-v0.1.66.md](07-DRAFT-release-page-v0.1.66.md) |
| **DRAFT** 0.1.66 对外公告/更新日志草稿（未发布） | [08-DRAFT-release-notes-v0.1.66.md](08-DRAFT-release-notes-v0.1.66.md) |
| 可入库的外部回执副本与来源清单 | [evidence/README.md](evidence/README.md) |

机制主落点见 [modules/README.md](../../modules/README.md)；当前暂定候选与 pin 见
[BASELINE.md](../../BASELINE.md)；待验收项见 [ACCEPTANCE.md](../../ACCEPTANCE.md) 与
[INVARIANTS.md](../../INVARIANTS.md)。

## 这一候选已经记录了什么

- **三类提前源码审仍有效（源码批，不是最终整项目终审）**：协议 `de85f1c7`、依赖 `12fa1d34`、
  主仓 **`79ebbed8`**（candidate af9c）。之后 `b734d46587`（docs-only retirement TSV）、
  `a5d150719d`（Cronet pin 消费/契约测试）、`ce49712b06`（版本 bump）、`fe13fc2764`
  （source-lock release_version）都没有改写被审的运行时源码，因此提前源码审结论保持；**最终
  整项目终审仍未进行**。
- **逐数据报 guard / FakeIP 已闭合**：`daaa0f6e2e` 永久 ownership/512 硬上限/TTL 只 reply
  window/无多目标 fallback/Close；`2830b4f8ca` single-target fallback 交付前登记 ownership/满表拒/
  UpdateDestination 保留旧 key；`af9c90269b` 在 shown non-origin identity / existing-entry
  刷新立即置 `hasNonOriginRequest`，关闭 fallback 旁路。r39 focused 2.707 s/WSL race 7.793 s、
  full route 471.860 s EXIT0、独立 PASS；`79ebbed8` 源码审通过。
- **Cronet Go-only 发布成功并已消费（a5d）**：main `0419d737` → build `782738344ee5` → go
  **86ab484d435f**；run `50700096671`（go_only=true，reuse `50697913241`）publish success。root
  canonical `v0.0.1-143.0.7499.109-2.0.20261221003209-86ab484d435f`，all
  `v0.0.0-20261221003209-86ab484d435f`。root/all replace 更新为 86ab；**29 个 native lib 未变**
  （五目标 42b76a07535c、其余 24 956013155a1e），不重编 Chromium/native；旧 go tip 01801c0821fb
  归档。独立 consumer review PASS a5d；tagged naive tests 2.564 s PASS，root build/tidy/list/verify
  pass。两次失败路径（reuse-only 与真重建）保留为负例。
- **版本候选**：`ce49712b06` 把 `release/JIEJIE_VERSION` 置 0.1.66；`fe13fc2764` 把
  source-lock `release_version` 置 0.1.66（修复 ce497 初次 CI 的 Maintenance mismatch）。0.1.66
  未被声明占用、未公开，无 tag/正式版本页/发布事实。
- **仍待**：Android producers（parent ce497：ARM64 run `50703653023`、x86_64 `50703656794`，08:56
  in_progress）及其 downstream binding/rebind；final CI/pin-runs verify（fe13 08:56:56 快照
  6 个 run：Upstream merge guard success，其余 Verify/Maintenance/Release contract/Android
  binding in_progress、Android Core ARM64 pending）；最终整项目 review；公开 tag/Release 回读。
- **未验边界**：Apple/Android 真机、macOS native-TUN、物理网卡/移动切换、真实外网、官方服务端
  全矩阵、长时/恶意 peer/压力等未验；不得拿本机/WSL loopback 或单元测试替代。

## 证据与口径

- 真实台账（外部工作区，非仓库文件）：
  `C:\Deepseek\.codex-collab\JiejieBox-全仓上游吸收与正式消费-2026-12-17\执行状态与验收台账.md`
  （本报告固定读取至 2026-12-21 08:56 的工作副本；末条为 Cronet Go-only 消费/版本 bump/fe13
  推送与早期 CI/Android producer 状态；之后仍会增长）。
- 依赖/source-lock 事实：fe13 候选树的 `release/source-lock.json`（release_version=0.1.66；
  13 go + 3 clients；Cronet root/all 86ab484d435f）与 `go.mod`；最终 final 要重读。
- 外部回执：`C:\Deepseek\.tools\absorb-20261220\logs\`、`C:\Deepseek\logs\lane-main-routing-r26-guard\`、
  `C:\Deepseek\logs\` 等；库存副本与 SHA-256 见 [evidence/README.md](evidence/README.md)。
- 证据标签统一使用 `VERIFIED_SOURCE`、`VERIFIED_GIT`、`VERIFIED_UNIT`、`VERIFIED_INTEGRATION`、
  `VERIFIED_INTEROP`、`VERIFIED_CI`、`VERIFIED_DEVICE`、`UNVERIFIED`、`BLOCKED_BY_ENVIRONMENT`。
  「作者/独立复核 PASS」是审计记录，不是新的证据级别；本知识提交没有重跑这些外部命令。
- **DRAFT 07/08 不是正式版本页/公告**：未进入 `releases/README.md` 正式索引、未写 ci-release
  发布事实；公开后由发布执行人替换为最终 tag 证据、回读附件/三面运行并 FILLED。
