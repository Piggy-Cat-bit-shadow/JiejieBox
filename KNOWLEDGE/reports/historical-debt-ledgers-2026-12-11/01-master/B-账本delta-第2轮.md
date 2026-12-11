# B 账本 delta · 第 2 轮（B3，2026-12-05 21:10）

基线：`C:\Deepseek\审核交付\JiejieBox-历史债务全面攻坚\2026-12-05-final\05-账本\seeds-all.tsv`（379 行 / 377 唯一裸 id / 244 行 `needs_work≠NO`）。
封包**未修改**（ZIP SHA256 仍为 `9daf56f3d746bff7bad27b3c65c47c03f5f96deeb0dab05eae868ac185152421`）。
本轮 delta 以本文 + `B-总账-20261205-2110.tsv`（246 行 = 244 基线 + 2 新增）+ `B-batch3-dispositions.tsv` + `B-子项-四入口.tsv` 交付，供下一版账本合并。

## 1. 余额推导（244 → 234）

| 项 | 数量 | 明细 |
| --- | ---: | --- |
| 基线 `needs_work≠NO` | **244** | 73 DECIDE / 85 YES / 86 VERIFY |
| 本轮核销（`needs_work` → NO） | **−11** | NEW-F-01、CT02、RT07、RT08、DS02、DP10、DP11、DP08、PW09、NEW-OB-03、S05 |
| 新增待处理行 | **+1** | `NEW-DS-02-R1`（C-P1-DS02 §6(d)(e) 的两处未测边界，静态发现、无用例） |
| **本轮末余额** | **234** | 244 − 11 + 1 |

**为什么不是 233**：Codex 第 1 轮已判定 `244−11=233` 的算式不成立——CT03/CT07/RT09/MH03 的原 acceptance 还有未覆盖入口，本轮按 B-EVID-01 改为“整行保留 VERIFY + 可追踪子项”，四行仍在 234 内。另 `DP08`/`PW09` 是第 1 轮清单之外的 2 条，`NEW-OB-03`/`S05` 是本轮 B3b 新做的 2 条，均按原 acceptance（或订正后的等价口径）复跑通过（见 `B-batch3-独立复验.md`）。

**`FIXED_AND_VERIFIED` 计数口径**：本轮状态转换只有 **+5**（NEW-F-01、CT02、RT07、RT08、NEW-OB-03 转 `FIXED_AND_VERIFIED`）；DS02、DP10、DP11、DP08、PW09 基线状态**本来就是** `FIXED_AND_VERIFIED`，S05 是 `EQUIVALENT_IMPLEMENTATION`（只改 needs_work），均不新增 FIXED 计数。这落实了 Codex `B-LEDGER-02`（“FIXED 增加 11 是实际账本错误，至多 +7”）。

## 2. 十一行核销（逐行）

| 行 | 原状态 | 现状态 | 本轮证据（exit/计数） |
| --- | --- | --- | --- |
| g10-fpv/NEW-F-01 | IMPL/VERIFY | **FIXED/NO** | b3-R1：`./route` 3/3 PASS，exit 0；前轮变异 3/3 FAIL |
| g13-obct/CT02 | IMPL/VERIFY | **FIXED/NO** | b3-R2：5/5 PASS（daemon 8/8 含 CT03），exit 0 |
| g11-dsrt/RT07 | IMPL/VERIFY | **FIXED/NO** | b3-R5：1/1 PASS；前轮 no-op 变异 FAIL |
| g11-dsrt/RT08 | IMPL/VERIFY | **FIXED/NO** | b3-R6：1/1 PASS，两包 exit 0 |
| g11-dsrt/DS02 | FIXED/VERIFY | FIXED/**NO** | b3-R5：2/2 PASS |
| g14-dp/DP10 | FIXED/VERIFY | FIXED/**NO** | b3-R3：3/3 PASS |
| g14-dp/DP11 | FIXED/VERIFY | FIXED/**NO** | b3-R4：2/2 PASS |
| g14-dp/DP08 | IMPL/VERIFY | **FIXED/NO** | b3-R11b：`test` 模块 TestMASQUESelfToSelf/HTTP2 PASS（2/2 含子测试） |
| g12-rspw/PW09 | FIXED/VERIFY | FIXED/**NO** | b3-R12 daemon 3/3 + b3-R13 libbox 6/6 |
| g13-obct/NEW-OB-03 | CONFIRMED_OPEN/YES | **FIXED/NO** | b3-R14：grep 0 命中、gofmt 0 文件、libbox 整包 exit 0（82.6s）；实现 `279d95677`，复验树 `b-verify4` 同 SHA |
| g8-s/S05 | EQUIV/VERIFY | EQUIV/**NO** | b3-R15b：生产 tfo.Dialer 构造点仅 default.go:288-289，整包 ./common/dialer 633/633 PASS、0 FAIL/0 SKIP |

## 3. 两处新增行

### 3.1 `g11-dsrt/NEW-DS-02`（`needs_work=NO`，独立计账）

旧审 P1 `DS-02`（嵌套 failover 的备用“决定性结果”决定外层回收；准入超时终止外层改选）此前**在 379 行账本里没有行**，本轮按 `C-P1-DS02-现状核验.md` §7 的建议入账：`work_pkg=WP-GRP-DECISIVE-ALTERNATE`、`owner=route`、状态 `FIXED_AND_VERIFIED`、`needs_work=NO`。证据：三个提交 `a33aad142`/`eb5ce96c6`/`41b4c62ef` + 5 条用例 + 两条 overlay 反证；本轮 b3-R10 独立复跑 6/6 PASS。
**注意**：这是**旧审 P1 DS-02**，不是 `328:DS02`（URLTest 双栈拨号，`g11-dsrt/DS02`）。两者同名不同物，账本必须用 `P1:` 前缀或 `NEW-DS-02` 键区分；`06-取证\impl-ds02\` 建议改名 `impl-p1-ds02-admission`。

### 3.2 `g11-dsrt/NEW-DS-02-R1`（`needs_work=VERIFY`，余额 +1）

C-P1-DS02 §6 的两处未测边界（静态、无用例）：(a) 准入“标记面”只覆盖 H3 缝，其它创建缝的裸 `DeadlineExceeded` 仍按可重试处理；(b) `loadbalance_failover.go:1084` 的 `!failoverExhausted(err)` 守卫在“第一跳已是 marker、本层备用才返回决定性失败”时会丢掉决定性错误身份（不会多拨，只影响 `FailureFactsOf`/错误分类）。
验收：补两条用例——裸 `DeadlineExceeded` 的负向对照；三层 marker-over-marker + 决定性备用，断言 `FailureFactsOf` 仍为 `Target`。`work_pkg=WP-GRP-DECISIVE-RESIDUAL`。

## 4. 四行子项拆分（Codex `B-EVID-01` 落实）

| 父行 | 子项 | 状态 |
| --- | --- | --- |
| g13-obct/CT03 | `CT03:unit` / `CT03:grpc` | CLOSED（3/3；gRPC 读路径前轮 PASS） |
| g13-obct/CT03 | `CT03:boxdd` / `CT03:libbox` | IN_PROGRESS（impl-b-subentry） |
| g13-obct/CT03 | `CT03:apple-ui` | BLOCKED_BY_ENVIRONMENT（需 macOS/Xcode/真机） |
| g13-obct/CT07 | `CT07:unit` | CLOSED（5/5） |
| g13-obct/CT07 | `CT07:grpc-injection` | IN_PROGRESS（真实 daemon+client 缺片注入） |
| g11-dsrt/RT09 | `RT09:unit` | CLOSED（1/1） |
| g11-dsrt/RT09 | `RT09:route-settle-joint` | IN_PROGRESS（真实 settle→listener→同一 endpoint） |
| g9-stqmh/MH03 | `MH03:reload-overlap` | CLOSED（5/5，前轮整包 21/21） |
| g9-stqmh/MH03 | `MH03:live-cache-delete` | IN_PROGRESS（活动客户端删除缓存文件） |

四行 `needs_work` 保持 VERIFY；只有“所有子项闭合（Apple UI 面为环境阻塞终态）”才允许整行转 NO。

## 5. 账本证据订正（本轮实测，下一版账本合并）

| 行 | 现文 | 实测（1836b1680） | 订正 |
| --- | --- | --- | --- |
| g10-fpv/PV10 | `daemon/provider_refresh_rpc.go:60` | 文件无 :60；入口函数 `RefreshRemoteProviders` 在 **:25** | 改为 `:25` |
| g15-h/H16 | `option/format_roundtrip_test.go:128` | 文件 119 行；目标用例 `TestDirectRuleActionIsRejected` 在 **:121** | 改为 `:121`（并复核实指用例） |
| g4-llx/LX03 | `transport/v2raygrpclite/service_name.go:70` | 文件 **58** 行 | 按符号重定位，删越界行号 |
| g3-dm/D07 | `protocol/socks/guard.go:63` | `SyscallConn()` 在 **:92**（另有 :72/:74/:93 相关） | 改为 `:92` |
| g15-h/H03 | `transport/openvpn/device_system.go:108`、`transport/openconnect/device_system.go:108` | 两路径在本仓**从未存在**；真实修复在 `protocol/tun/inbound.go:47-51`（`ipRoute2TableIndex`），用例 `protocol/tun/inbound_route_test.go:16` | 删除不存在路径，改真实落点 |
| g6-cam/C05 | `src/views/ProfileViews.module.css`、`stylelint.config.js` | 在独立仓 `C:\Deepseek\sing-box-dashboard`，**不在** `release/source-lock.json` 的 15 仓 pin 集 | 标注“未 pin 工作副本”，可追溯性弱 |
| g13-obct/NEW-CT-01 | 符号 `serviceConfigFileName` | `daemon/` **0 命中**；真实路径为 `daemon/config_recovery.go:79 persistRunningConfig` + `daemon/started_service.go:680,711,822` | 改符号/行号 |
| g13-obct/CT07 | 验收列 4 例 | 实际断言 5 例（第 5 例 `TestAnInterruptedSnapshotIsNotABaseline` 只在 seeds `evidence_cmd`） | 验收列补第 5 例；Windows 需 `DEFAULT_BUILD_TAGS_WINDOWS` |
| g14-dp/DP10、DP11 | `evidence_level=VERIFIED_SOURCE` | 本轮有原始 stdout | 升 `VERIFIED_UNIT` |
| g11-dsrt/DS02 | — | 本轮原始 stdout | 升 `VERIFIED_UNIT` |
| g12-rspw/PW09 | — | 本轮原始 stdout | 升 `VERIFIED_UNIT` |
| g14-dp/DP08 | — | 本轮原始 stdout（Windows HTTP2） | 保持 `VERIFIED_INTEGRATION`，补日志路径；Linux 面单列环境阻塞 |
| g8-s/S05 | `go test -run TestDualStack ./common/dialer` | 当前树**没有任何** `TestDualStack*` 函数，该 regex **0 命中**（exit 0 是空跑） | 验收命令订正为整包 `go test -tags $others -count=1 ./common/dialer`（本轮 633/633 PASS）；见 `log/b3-R15-S05-dualstack.log` 与 `-dialer-full.log` |

## 6. 计数更正（`B-LEDGER-02` 与文档口径）

1. `FIXED_AND_VERIFIED` 本轮 +5（NEW-F-01、CT02、RT07、RT08、NEW-OB-03）；不是 +11，也不是“全部核销都 +FIXED”。S05 只改 `needs_work`，状态保持 EQUIVALENT。
2. 基线 4 行（DS02、CT07、DP10、DP11）旧状态已是 `FIXED_AND_VERIFIED`；本轮对它们是 `VERIFY` 核销，不产生新 FIXED。
3. `NEW-DS-02` 为新增行独立计账；`NEW-DS-02-R1` 是新增待处理行，余额 +1。
4. 账本表外行仍为 49 条（46 NEW-* + G11 + 2 个十六进制 id），`330+49=379` 不变。

## 7. 本轮未做（明确边界）

1. 未修改封包与主 checkout；未 push；未改 Apple 仓库与发行脚本。
2. 未重跑 11 行中 9 行的 mutation（引用前轮原始日志）；未重跑整包 `./route/...`、`./daemon`（前轮同候选产品代码日志保留）。NEW-OB-03 的复验用了独立树 `b-verify4`；S05 是无代码改动的整包复跑。
3. 四行子项未闭（impl-b-subentry 进行中）；Apple UI 面为环境阻塞终态，需 macOS 宿主。
4. 11-11 的 31 条锚点表、11-19 的 28 条上游状态、12-02 的 396 条逐 commit 表见 `B-gap-*.tsv/md`；11-18 首批 128 的处置决定见 `B-gap-1118-决定.md`。
