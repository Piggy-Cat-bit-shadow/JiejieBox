# B · 历史债务专项 · 主账与批次记录（累积）

> 本文件只追加、不覆盖历史。执行人：owner-b-debt（B 专项唯一负责人）。
> 基线封包：`C:\Deepseek\审核交付\JiejieBox-历史债务全面攻坚\2026-12-05-final\`（ZIP SHA256 `9daf56f3…152421`，只读，未修改）。
> 候选：`1836b168073427418bcba4f83bf538cba9784064`（`integ/2026-12-05`）。主 checkout `testing` 与各他人 worktree 只读。
> 时间统一 UTC+08:00。

## 0. 账本口径

- 379 行 = 377 唯一裸 id + 2 个十六进制 id；`needs_work≠NO` 为 **244**（DECIDE 73 / YES 85 / VERIFY 86）。
- “核销”= 该行 `needs_work` 降为 NO，且原 acceptance 有本轮执行证据；状态是否新增 `FIXED_AND_VERIFIED` 另计。
- 证据等级：`VERIFIED_UNIT` / `VERIFIED_INTEGRATION` / `VERIFIED_CI` / `VERIFIED_ARTIFACT` / `VERIFIED_SOURCE` / `BLOCKED_BY_ENVIRONMENT`。
- B 的活队列文件：`B-总账-20261205-2110.tsv`（246 行 = 244 基线 + 2 新增；11 列）。

## 1. 轮次索引

| 轮 | 时间 | 范围 | 产物 | 结果 |
| --- | --- | --- | --- | --- |
| B1 | 12-05 17:0x–18:0x | 证据齐待核销（route/daemon/QUIC/XHTTP/fakeip） | `B-batch1.md` / `B-batch1-dispositions.tsv`（7 行）+ `log/b1-*` | 6 行实现/复跑 + CT03/CT07/MH03 留缺口 |
| B2 | 12-05 18:0x–18:3x | route/DNS 4 行 | `B-batch2.md` / `B-batch2-dispositions.tsv`（4 行）+ `log/b2-*` | DS02/RT07/RT08 闭；RT09 留联合缺口 |
| B3 | 12-05 20:45–21:20 | 独立复验 11 行 + 4 行子项拆分 + 账本订正 + 六类缺件 + B5 派活 | `B-batch3-dispositions.tsv`、`B-子项-四入口.tsv`、`B-batch3-独立复验.md`、`B-账本delta-第2轮.md`、`B-gap-*`、`B-总账-20261205-2110.tsv` | 核销 11；余额 244→234 |

## 2. B3 本轮汇报（严格格式）

**本轮核销 11**：`g10-fpv/NEW-F-01`、`g13-obct/CT02`、`g11-dsrt/RT07`、`g11-dsrt/RT08`、`g11-dsrt/DS02`、`g14-dp/DP10`、`g14-dp/DP11`、`g14-dp/DP08`、`g12-rspw/PW09`、`g13-obct/NEW-OB-03`、`g8-s/S05`。
（状态转换 +5：NEW-F-01/CT02/RT07/RT08/NEW-OB-03 转 FIXED；DS02/DP10/DP11/DP08/PW09 原已 FIXED 仅 VERIFY→NO；S05 为 EQUIVALENT 仅 needs_work→NO。全部在干净树复跑，exit 0、SKIP=0；NEW-OB-03 在独立树 `b-verify4@279d95677` 复验。见 `B-batch3-独立复验.md`。）

**仍可推进 M = 34**：
- 本机实现 30：`g11-dsrt/NEW-DS-02-R1` + B5 的 29 条（`可立即修` 原 31 条，本轮已闭 NEW-OB-03/S05）。下一条动作：B5 已向 `impl-b-evidence` 派 4 行（OB03、L12、NEW-PV-02、S05 复核）、向 `impl-b-route` 派 4 行（DS10、NEW-RT-01、NEW-L-01、M09），均从 1836b1680 新建 worktree，要求原始日志+提交 SHA，到货后我另树复验；剩余 22 条按 `g3-dm/M11`、`g11-dsrt/RT03`、`g4-llx/LX14`、`g13-obct/NEW-OB-01` 顺序续派。
- 子项 4（父行仍 VERIFY）：`CT03:boxdd`、`CT03:libbox`、`CT07:grpc-injection`、`RT09:route-settle-joint`、`MH03:live-cache-delete`（impl-b-subentry 进行中，20:48 回报已开工，ETA 今晚 24:00 前；到货后我另树复验）。下一条动作：收到提交 SHA 后建 `b-verify-sub` 独立树，按原 acceptance 逐条复跑。

**等待裁决或环境 K = 200**：
- 需环境 79：Apple 23、Linux 特权/netns、Android 真机、官方旧对端、CI 宿主等；已试路径=本机无 macOS/Android/Xcode/root；解除=对应宿主上按 acceptance 复跑并归档（示例：`g5-apple/A08` 需 macOS TUN、`g7-eg/E10` 需平台吞吐宿主、`g2-p/P12/P13` 需 paced loss 环境）。
- 需裁决 73：产品/发行/策略二选一（示例：`g5-apple/AP08` tvos 发布范围、`g11-dsrt/DS08` penalty 目的隔离、`g4-llx/L07` 代际语义统一）；已试=源码核对+包内裁决草案；解除=对应 owner 给出裁决记录（二选一/范围），本机随后补测。
- 待前置 47：依赖/材料缺失（示例：`g7-eg/E02`/`NEW-G-03` 退役批、`g2-p/P05` Mieru SDK 窗口、`g10-fpv/F07` Go 1.27 退役）；已试=源码/依赖仓核对；解除=前置依赖升级或材料补齐。
- 账本待修正 1：`g5-apple/AP08`（status/needs_work 语义对齐，本轮已并入 §4 订正清单）。

**余额 244→234 的原因**：核销 11 行（−11）+ 新增 `NEW-DS-02-R1` 残余边界行（+1）；另新增 `NEW-DS-02` 主行为已闭环行（needs_work=NO，不占余额）。四行 CT03/CT07/RT09/MH03 按 Codex `B-EVID-01` 保持 VERIFY + 子项，不计入核销。

## 3. B3 产物索引

| 文件 | 内容 |
| --- | --- |
| `B-总账-20261205-2110.tsv` | 246 行活账，11 列：_group/id/原状态/现状态/acceptance/evidence/本轮动作/owner/阻塞类型/解除条件/复核人 |
| `B-batch3-dispositions.tsv` | 9 行核销：命令、exit、RUN/PASS/FAIL/SKIP、日志、注记 |
| `B-子项-四入口.tsv` | 11 个子项：5 CLOSED / 5 IN_PROGRESS / 1 BLOCKED_BY_ENVIRONMENT |
| `B-batch3-独立复验.md` | 独立树身份、命令表、证据纪律、未复验面 |
| `B-账本delta-第2轮.md` | 余额推导、9 行状态、2 新增行、子项、10 处证据订正、计数更正 |
| `B-gap-1111-31map.tsv` | 11-11 终审 31 条逐条锚点（16 映射既有行 + 15 条 `B-1111-*` 锚点记录） |
| `B-gap-1119-28.tsv` | 11-19 第二批 28 条未核验项：上游 state/关闭日/our pin/代码锚点/处置/依据/下一动作 |
| `B-gap-retire-059-082.tsv` | 退役批 059/082：HOLD 复核 + 上游 dev 404 证据 + 解除条件 |
| `B-gap-1202-quicgo-396.tsv` | 12-02 quic-go 396 条逐 commit 表（含 63 文件级裁决覆盖标记） |
| `B-gap-1202-reconcile.md` | 427 对账：396 精确还原（61b6144f..65dfae75=396）；63 文件级只覆盖 230/396，166 条未裁决 |
| `B-gap-1118-决定.md` | 11-18 首批 128：接受整批 UNVERIFIED，写明恢复条件 |
| `log/b3-*.log` + `log/b3-runs.meta.tsv` | 本轮全部原始输出/命令/cwd/exit/时间 |
| `log/b3-R14-NEWOB03-*.log`、`log/b3-R15-S05-*.log`、`log/b3-R15b-S05-dialer-full.log` | B3b 两条补充：NEW-OB-03（grep/gofmt/libbox 整包）与 S05（regex 0 命中反证 + 整包 633/633） |
| `C:\Deepseek\.worktrees\b-batch3` @`279d95677`（fix/b-batch4-small） | NEW-OB-03 实现提交；`b-verify4` 为同 SHA 独立复验树 |

## 4. 本轮账本订正（详见 `B-账本delta-第2轮.md` §5）

PV10 `:60→:25`；H16 `:128→:121`；LX03 越界（文件 58 行）；D07 `:63→:92`；H03 两路径本仓从未存在→`protocol/tun/inbound.go:47-51`；C05 实为未 pin 的 `sing-box-dashboard` 仓；NEW-CT-01 符号 `serviceConfigFileName` 零命中→`config_recovery.go:79 persistRunningConfig`；CT07 验收补第 5 例；DP10/DP11/DS02/PW09 evidence_level 升 `VERIFIED_UNIT`。

## 5. 六类历史缺件（本轮处置）

| # | 缺件 | 本轮结果 | 文件 |
| --- | --- | --- | --- |
| 1 | 11-18 首批 128 | **终态决定**：整批 UNVERIFIED（原件 MD+CSV 均缺、无逐条 id）；恢复条件=找到原件或总领授权按 11-19 URL 反查 | `B-gap-1118-决定.md` |
| 2 | 11-19 第二批 28 未核验 | **逐条补全**：28 条全部取到上游 state（13 open / 15 closed），并给出 our pin（quic-go 5dcec287、sing-tun 499a8eb、mieru 68aa038 等）、代码锚点与处置（`pin_contains_fix` 3、`upstream_closed_pin_after_close` 8、open 跟踪 5、平台阻塞 4、参考实现 4、N/A 4） | `B-gap-1119-28.tsv` |
| 3 | 12-02 的 427 | **quic-go 396 精确还原**并出逐 commit 表；发现 63 文件级裁决只覆盖 230/396，**166 条未裁决**（修正原“同一分母”说法）；sing 22/anytls 1/cronet 8 因无区间端点未生成 | `B-gap-1202-*` |
| 4 | 11-11 的 16 缺锚点 | **31 条逐条表**：16 条映射到既有 seeds 行（12 条按 ID token + 4 条语义映射），15 条建 `B-1111-*` 锚点（含 B7/F-04/F-07/F-08/S3-1 等已修项）；3 条 DEFERRED（F-01/F-14/F-15）以锚点跟踪、不重复入队 | `B-gap-1111-31map.tsv` |
| 5 | 退役 HOLD 059/082 | **HOLD 复核成立**：两文件在 1836b1680 树内；SagerNet/sing-box `dev`（2026-12-04 pushed）两路径 GitHub contents **404** ⇒ 上游仍无等价实现；解除条件保持 | `B-gap-retire-059-082.tsv` |
| 6 | 116→328 未对应项 | 前轮已补（34 条 N/A 逐条）；本轮未改 | `mapping-116-328.md`（封包内） |

## 6. 风险与诚实边界

1. 本轮核销依赖“候选 1836b1680 的产品代码”；11 行中 NEW-F-01/CT02 含产品修复+新测试，RT07/RT08/DS02 为新测试文件，DP10/DP11/DP08/PW09 为既有测试，NEW-OB-03 为注释修复（`b-verify4` 独立树复验），S05 为整包等价性复跑。未重跑 9 行 mutation 与 route/daemon 整包全树，引用前轮日志（候选差异已按包核对）。
2. 四行子项仍在实现者手中；**未到货前不得把父行转 NO**。Apple UI 面在 Windows 上不可测，属环境阻塞终态，不是“已通过”。
3. 11-19 的 28 条中，8 条是“上游已关、pin 日期晚于关闭日”的**日期推断**，未逐 commit 定位修复；已在该 TSV `basis` 列明确标注，不得当作逐条验证。
4. 12-02 的 166 条未裁决提交是**新发现的真实缺口**，不是本轮能清的；已入 B4 计划。
5. 11-18 的“整批 UNVERIFIED”是材料缺失下的诚实终态；若总领要求逐条，必须先给恢复条件。

## 7. 下一批派活计划（B4/B5，按可执行性）

| 批 | 内容 | 执行者 | 验收 |
| --- | --- | --- | --- |
| B4a | 四行子项到货复验（boxdd/libbox/gRPC 缺片/route-settle 联合/活缓存删除） | owner-b-debt 在 `b-verify-sub` | 原 acceptance 逐条 + 独立日志；Apple UI 单列环境阻塞 |
| B4b | 12-02 quic-go 166 条未裁决提交聚类（按文件/消费面） | owner-b-debt（只读 git + 表） | 产出 `unadjudicated` 清单与优先级，不改依赖 |
| B5 | 29 条 `可立即修`（本轮已闭 NEW-OB-03/S05）：已派 8 行（impl-b-evidence：OB03、L12、NEW-PV-02、S05 复核；impl-b-route：DS10、NEW-RT-01、NEW-L-01、M09）；其余先 M11/LX14/NEW-OB-01/DP09、NEW-PV-01/NEW-DP-01/NEW-H-02，再 L02/L13/LX12/E03/NEW-E-04/NEW-G-01/02 | 实现者（2 个 worktree）+ 独立复验 | 每批源码+原始日志+复验；不许 SKIP 当 PASS |
| B6 | 79 条需环境：按宿主/CI 分类，能派 CI 的只读 workflow 走 `gh workflow run` | owner-b-debt + CI | 只读/测试类 workflow，不触发发布 |
| B7 | 73 条需裁决：按 owner 汇总成裁决清单（每项二选一+影响） | owner-b-debt 起草，总领/产品裁 | 裁决记录 + 后续补测 |

> 累积记录完毕。下一轮从 B4a（等 impl-b-subentry 提交）与 B5 第一批开始。

## 2026-12-06 10:00 · W2 回执后的总账回填（快照 → 实测）

- 新总账：udit/B-总账-20261206.tsv（246 行，与 B-总账-20261205-2110.tsv 同键同序，仅改被点名的 12 行；旧文件保留为历史）。
- 候选身份：e61e7dd2679bda76b12dbbe7380bad35833aef2a（与 origin/testing 一致）。
- 本轮改动（全部有原入口日志，见 债务八窗口接续/W2-回传/logs/）：
  | 键 | 改前 | 改后 | 依据 |
  | --- | --- | --- | --- |
  | g13-obct/OB03 | PARTIAL/YES | FIXED_AND_VERIFIED/YES | dns 10/10 + libbox 3/3；dns/preview.go 已有 cache 五字段 |
  | g13-obct/CT07 | FIXED_AND_VERIFIED/VERIFY（子项拆分） | FIXED_AND_VERIFIED/NO（子项全闭） | 真实 daemon+client gRPC 缺片注入 1/1 |
  | g13-obct/CT03 | IMPLIED…/VERIFY | 3/4 面已闭；apple-ui 需宿主 | daemon 3/3 + boxdd 1/1 + libbox 1/1 |
  | g13-obct/CT04 | 阻塞可本机实施 | 记录 crash-pending 已绿、开机修复+上报由 **W2-B1** 施工 | 1/1 复跑 |
  | g13-obct/CT08、NEW-OB-01 | 阻塞需环境 | **本机可做（W2-B2）**，CI 门需推送 | 整包 0 Benchmark + CI 无预算门 |
  | g13-obct/OB01、OB02、OB05、OB06、OB07 | 阻塞需环境 | **需裁决+需客户端实现** | 两客户端仓 grep connectionTest 均 0 命中 |
  | g13-obct/OB10 | 阻塞需环境 | **需客户端实现** | 客户端 grep NeedsResync 0 命中 |
  | g13-obct/OB01 | acceptance 用例名 TestPreviewRoute | 改成 
oute/route_preview_test.go 里真实存在的四个用例名 | unc TestPreviewRoute 全仓 0 命中 |
- 分布（改后，按现状态首段）：CONFIRMED_OPEN 83、PARTIAL 55、IMPLEMENTED_VERIFICATION_OWED 35、DESIGN_DECISION_REQUIRED 32、FIXED_AND_VERIFIED 17、BLOCKED_BY_ENVIRONMENT 9、EQUIVALENT_IMPLEMENTATION 8、UNVERIFIED 6、NOT_APPLICABLE 1。
- 未回填的：其余 5 个组（W1/W3/W4/W6/W7 名下）等各自整编报告与 W5 独立复验后再改；本表不预支部分通过。

## 2026-12-06 10:20 · W5 独立复验（第一波）回执

- 身份：HEAD `e61e7dd26` == `origin/testing`；运行前后 `git status --porcelain` 空；`go.sum` 未变（显式 `-mod=readonly` + 置空 `GOFLAGS`）。
- 8 条原入口独立复跑：**exit 0，RUN 24 / PASS 24 / FAIL 0 / SKIP 0**，与 W2 声称逐条一致（4/4、3/3、1/1、1/1、1/1、1/1、10/10、3/3）⇒ **一致 8/8**。
- 静态三项：`func TestPreviewRoute` 0 命中（W2 的用例名更正成立）；libbox `func Benchmark` 0 命中（CT08 现状成立）；生产 `.Recover(` 仅失败启动回退路径（“开机不 Recover” 成立）。
- 结论：**上节 10:00 的 12 行回填获得独立复验支持**——`OB03` / `CT07` 的核销与 `CT03` 的 3/4 面判定成立；`CT04` / `CT08` / `NEW-OB-01` 仍等实现批次（W2-B1 / W2-B2）。
- 报告：`债务八窗口接续/W5-回传/W5-复验报告-第一波.md`；日志同目录 `logs/`。
