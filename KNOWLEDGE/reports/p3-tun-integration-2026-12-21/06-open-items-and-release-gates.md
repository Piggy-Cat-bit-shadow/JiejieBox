# 开放项与发布前门禁（2026-12-21 快照；候选 0ae）

> 不是发布检查单已完成版。固定候选 **`0ae08950830ec0a978758b6b6b98a02ac0cb49eb`**（testing，
> 未发布）。`release/JIEJIE_VERSION` 仍 `0.1.65`，没有下一版 tag/Release、版本页或 §43.3 发布
> 事实块。以下各项在 final SHA 之前不可写成 PASS；本页不会预写结果。

## 1. 必须先关闭的源码/审查阻断

1. **FakeIP 生命周期两个 HIGH（`9a0d21be`，候选 0ae）**——完整文本见 [报告 03 §6](03-packet-destination-guard.md)：
   - LRU/TTL 淘汰旧 endpoint 身份后，同底层 UDP session 可被另一 FakeIP/直连重新认领；旧 A 的迟到
     响应误写为 B。需在 session 内使 endpoint 身份不可再认领；有界记录不能安全维护时应拒绝新增
     endpoint 或退役会话/重建独立传输。
   - 多目标 `hasNonOriginRequest=true` 时 unknown/expired/evicted 映射仍可回落到初始解析
     endpoint 的 single-target，迟到 reply 被改回初始 FakeIP。多目标绝不能用该 fallback；
     `UpdateDestination` 同约束；Close 与迟到读交错清表后不得重建。
   - 修复后需新 SHA、独立 focused/full 重验（FakeIP vs direct 同 IP 不同端口、两 FakeIP 交错、
     endpoint alias、容量/TTL/Close、waiter/batch、UpdateDestination 等）并回主仓整审。
2. **主仓整审尚未通过**：第一次主仓提前集中审 `a60973bb`（b7fd）暂缓；复交 `9a0d21be`（0ae）
   只让 generation 对象契约通过，整体因 FakeIP 生命周期仍退回。最终整专项终审也**没有**进行/通过。
   不能把源码批 `de85f1c7`、依赖批 `12fa1d34` 的签收写成最终批准；它们之后如有新 pin/修复，旧 PASS
   不自动继承。
3. **候选 final SHA 未定**：lead 说未来可能还有小 FakeIP 生命周期修复 + release version/Cronet
   pin 变化。本文固定 0ae；final 后要重算 `git diff`、pin/source-lock 与本目录所有页首坐标，
   更新模块受影响段落。不要提前改历史发布日期。

## 2. CI / 发布链路门禁

- 2026-12-21 07:53:42 +08:00 的 0ae `push` run 快照（[报告 05 §2](05-verification-and-ci-evidence.md)）：
  Maintenance ledger `50696549257` success；Upstream merge guard `50696549274` success；Release
  contract `50696549302` success；linux-netns-verify `50696549241` success；**Verify
  `50696549239`、Android Core ARM64 `50696549219`、Android libbox binding `50696549406`、Mobile
  contract `50696549297` 仍 in_progress**。这不是 final CI；final SHA 需新 run 回读。
- b7fd 记录中 Verify 的失败只来自 `check-pin-runs` 无覆盖该 SHA 的运行（其他作业分项如 ledger/
  kernel-verify/upstream guard pass），Android binding 失败是预期等待 final AAR；**不要移植到
  final**，也不要为了变绿放宽这些门禁。以 final SHA 的实际 Verify、Android binding、
  check-pin-runs 与 docs ledger 状态为准。
- **Android AAR**：final SHA/版本号确定后需要双 ABI 重建 producer → 客户端 lock/rebind →
  `android-libbox-binding.py verify`（记录 ARM64/x86_64 producer run）；当前 `clients/android
  0e5cb6…` 只属于当前候选。**不要**拿旧 AAR/旧运行批准 final。
- **Cronet Go-only**：f05d02f81684… 的 Go 侧修（naive padding negotiation）只获源码 PASS，尚未
  发布/消费；当前 kernel pin 仍 `42b76a07535c`/`01801c0821fb`（Round13 DF04 原生产物），原生不改/不重编。
  待整审冻结后允许复用 DF04 五产物做**一次受控 Go-only 发布**，读回新的 go HEAD/root/all/lib 版本与
  provenance，更新 root/test pin 与 source-lock，重跑 Padding negotiation/consumer，才能重新写
  Cronet 四层身份表（§28A.7A.2）。在这之前不能写「Cronet 已更新」。
- **release 前知识门禁**：`check-pin-runs.py` 要求 lock digest 与实际成功运行匹配；候选目前不满足
  或未回读，final 的 CI/pin-runs 必须重新同步；不能手改库里的 run 或 digest 伪造通过。
- **Version 占用/冻结**：`release/JIEJIE_VERSION` 仍 0.1.65；不能把 `v0.1.66` 当假定名。按
  `docs/RELEASE-WINDOWS.md` §1 同时以远端 tag、`gh release list`（含草稿/预发布）与
  `release-approval/*` 检查占用；目标号由 lead 冻结。

## 3. 发布后才可定稿的知识/版本文件

1. **版本页与索引**：冻结时按 `KNOWLEDGE/releases/TEMPLATE.md` 在**候选树外/草稿分支**起草下一版
   `KNOWLEDGE/releases/<实际版本>.md`，页首写候选 SHA，状态只能 PARTIAL，发布身份待回读；草稿不
   进入正式 `releases/README.md` 索引。公开后回读 tag（annotated→peeled）、候选/tag 树是否同树、
   附件名称/数量、`SHA256SUMS`、发布时间，再把页首换真实发布身份并对齐候选证据；页完成才 FILLED。
   更新 `releases/README.md` 公共版/上一版关系与覆盖统计。当前**没有**新版本页，因为版本还没有。
2. **交接**：`docs/releases/RELEASE-<version>-HANDOFF.md` 与候选/最终任务记录；`CHANGELOG.md` 与
   GitHub Release 正文要在公开回读后按实际内容回填（`.github/RELEASE_NOTES.md` 按自动发布契约
   保持空）；不要用「略」。发布后只改知识/交接文档，不移动已发 tag。
3. **`modules/ci-release.md` §43.3 发布事实块**：公开后写——内核 tag→peeled SHA、附件清单/数量、
   `SHA256SUMS` 是否存在/大小、Satelite tag/客户端 SHA/versionCode/双 ABI 名称、TestFlight iOS 与
   macOS **各自** §16.1 状态和阻塞/环境、内核/Satelite/TF run ID、外部回读命令。当前只有候选说明
   与报告指向，**不能填**任何未发生的 `v0.1.66` 事实。
4. **README/BASELINE**：当前 README 顶部已标 0ae 暂定候选；final SHA 确定后更新该行/Baseline
   选区/模块页首的坐标，并继续区分公开版 0.1.65 与 testing 当前消费。`BASELINE.md` 第一段是
   暂定候选，不是正式发布身份；要不要推进广泛 Production Baseline 只在覆盖所有受影响模块后按
   REFRESH 决定（本轮仅增量，未承诺全库移动）。最终 pin 表（可能 13+3 或更高）按 final lock 重抄。
5. **下游分发**：Satelite / TestFlight（iOS、macOS 分开）各用自己的 tag/构建/上传证据；只确认
   上传不等于 ASC 处理/内测组可读回；任何面缺证据写 `PARTIAL`，不能把内核发布成功当整轮完成。
   本次未验证任何下游面，本轮也不启动发布。

## 4. 平台/长期/外部未验（明确留白）

- Apple/Android 真机、macOS native-TUN、arm64、Doze、电池/锁屏、物理网卡与真实 TUN 多目标、移动/
  Wi-Fi 切换、外网/VPS 官方服务端全矩阵、长时间/弱网/丢包乱序/恶意 peer 压力、Cronet 新发布后的
  Naive Padding 生产消费、所有 P3-TUN 前期轮次（r1–r23）的逐模块正文回填：**未验/未覆盖**。
- 不能用 Windows/WSL loopback、单元测试、single-platform CI 或当前 4 个 CI success 分项替代这些。
- 更早 P3-TUN 轮次未做全量回填：本次只对 r24→0ae 记录深读（02）；不要宣称 `KNOWLEDGE_REFRESH =
  COMPLETE` 或移动 0.1.45 广泛生产基线。

## 5. 解除条件（给 lead 的最小 checklist）

- [ ] FakeIP 生命周期两 HIGH 修复 + 新 SHA + 独立复核 PASS + 主仓复交/最终整审通过；
- [ ] 若发布版本号/Cronet pin 变动：更新 root/test `go.mod`、source-lock、deps、pin-runs；重算 KB
      候选坐标；Cronet 完成受控 Go-only 发布与消费重验（四层单列）；
- [ ] final SHA 的 Verify（含 check-pin-runs）/ Android binding / maintenance / release contract /
      upstream guard 等全部按预期完成读回，不放宽门禁；
- [ ] Android final 双 ABI 重建/rebind；final 版本占用与冻结；
- [ ] 实际 tag/Release 回读后：版本页 FILLED、版本索引行、§43.3、README/BASELINE 最终坐标、
      Satelite/TF 分面按实际状态（缺则 PARTIAL）；公共版仍诚实地为 0.1.65 直到新版本公开；
- [ ] 报告/模块中所有 open item 的 final 更新，不在未做前写 PASS。

## 6. 固定点后台账观察（**未并入 0ae / 不改变本页判定**）

外部台账在 2026-12-21 07:54 的后续条目记录：

- **Round37 FakeIP 生命周期候选** `2b4ca0a34deb88580363f43cc9c6811c26999810`（base 0ae，报告
  `VALIDATION-ROUND37.md`）：归属表改为 session 生命周期永久、不再 LRU 淘汰、满 512 拒绝新
  endpoint、TTL 只管 active reply window、删掉 initial-endpoint fallback；独立 focused PASS
  （2.622 s / WSL race 8.154 s），但 exact-final full route 日志仍 running，未被 cherry-pick
  到 0ae。这只是待 final 的线索，不是本页 0ae 的已修复事实。
- **Cronet Go-only**：台账记录已将 cronet-go main 推到 f05d、取消自动 build 50697332903 并
  dispatch `50697353301`（workflow_dispatch，head f05d，reuse 50623688057，profile jiejiebox，
  publish true），截至该条 **in_progress**；没有新 go 发布/pin/consumer 回读，因此本页关于
  「未发布/未消费」的 0ae 状态仍成立。最终以 lead 的新 pin 与回读为准。
- 这两项都在本知识提交固定候选之后；final 化时需更新坐标/各模块的事实（不要保留过期的
  「待修/未发布」措辞，也不要把它们提前写成通过）。
