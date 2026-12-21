# 开放项与发布前门禁（2026-12-21 快照；候选 fbf38d4e6d）

> 不是发布检查单已完成版。固定候选 **`fbf38d4e6dccd278c9aeadc85ea2daec8d97391c`**（testing，
> 未发布）。`release/JIEJIE_VERSION` 仍 `0.1.65`，没有下一版 tag/Release、版本页或 §43.3 发布
> 事实块。以下各项在 final SHA 之前不可写成 PASS；本页不会预写结果。

## 1. 必须先关闭的源码/审查阻断

1. **FakeIP 生命周期：旧两 HIGH 已修，仍余 single-target fallback ownership 一项（`393a0b1e`，候选 fbf）**。
   完整文本见 [报告 03 §6](03-packet-destination-guard.md)。
   - 旧 `9a0d21be`（候选 0ae）曾退回：TTL/LRU 淘汰后旧 endpoint 可重认领、多目标 unknown 可回退
     initial endpoint。r37 `2b4ca0a3` → 主仓 `daaa0f6e2e` 已改为**session 生命周期永久 ownership**：
     512 硬上限（满则拒新 endpoint 不驱逐）、TTL 只限 active reply window（迟到回复拒绝，同 origin
     可续窗）、不同 origin/冲突永拒、移除 initial-endpoint fallback、Close 在锁内幂等清表且迟到读
     不能重建；独立 focused PASS（2.622 s/WSL race 8.154 s），exact-final full route 471.023 s EXIT0。
   - **唯一剩余（`393a0b1e`）**：合法 single-target fallback（仅 `hasNonOriginRequest=false`）
     成功交付的未知 remote 未登记 ownership。反例：FakeIP A 的 fallback 给 remote X 呈现 A→应用
     随后直接向 X 建立 direct 归属→X 的旧迟到回复可能呈现为 direct IP。必须把该 X 也登记到同一
     有界 ownership 表（遵守冲突拒绝与 512 容量），补交错请求/迟到回复反例；另须检查
     `UpdateDestination` 重绑定时旧 domain-key 归属，避免旧身份被重新认领。**只补此项，不需复全量；
     最终整审尚未通过**。
2. **主仓整审尚未通过**：`a60973bb`（b7fd）暂缓；`9a0d21be`（0ae）仅 generation 对象契约通过但
   两 HIGH 退回；r37 修复后 `393a0b1e`（fbf）认可永久身份表/512 硬上限/TTL/Close/无多目标 fallback
   与 generation，但仍退 single-target fallback ownership 一项。最终整专项终审也**没有**通过。
   不能把源码批 `de85f1c7`、依赖批 `12fa1d34` 的签收写成最终批准；之后的新 pin/修复不自动继承
   旧 PASS。
3. **候选 final SHA 未定**：lead 说最终可能还会加小 FakeIP 生命周期修复 + release version/Cronet
   pin。本文固定 `fbf38d4e6d`；final 后要重算 `git diff`、pin/source-lock 与本目录所有页首坐标，
   更新模块受影响段落。不要提前改历史发布日期或伪造 final 通过。

## 2. CI / 发布链路门禁

- **当前 r25 `fbf38d4e6d`（2026-12-21 08:04:50 +08 读数）**：`gh run list --commit fbf38d4e6d…`
  返回 **0 行**；同一时点 `git ls-remote origin refs/heads/testing` 仍指向 `0ae0895083…`。即 fbf
  当时只是 lead/本地 r25 目标，尚未有远端 run；**Verify/最终 CI pending**。
- **`fbf38d4e6d` 的 pin-run 记录（metadata only）**：`release/pin-runs.json` 的 `parent_runs`
  追加成功的 **Release contract verification run `50696549302`**（head `0ae0895083…`，push，
  success；lock digest 与当前 pin 集 `708da3e4a41b` 相同）。台账记录 offline `check-pin-runs.py`
  **PASS 只覆盖此 run**。这是一条真实的覆盖运行记录，**不是** fbf 的 Verify、也不等于最终 CI。
- **前一候选 0ae 的 07:53:42 快照**（仅作历史）：Maintenance ledger `50696549257` success；
  Upstream merge guard `50696549274` success；Release contract `50696549302` success；
  linux-netns-verify `50696549241` success；Verify `50696549239`、Android Core ARM64
  `50696549219`、Android libbox binding `50696549406`、Mobile contract `50696549297` 当时
  in_progress。**不是 final CI**；最终 SHA 必须重新读回。
- b7fd 记录中 Verify 失败只来自 `check-pin-runs` 无覆盖该 SHA 的运行；Android binding 失败是预期
  等待 final AAR；**不要移植到 final**，也不要为变绿放宽门禁。以 final SHA 实际 Verify、Android
  binding、check-pin-runs、docs ledger 为准。
- **Android AAR**：final SHA/版本号确定后需要双 ABI 重建 producer → 客户端 lock/rebind →
  `android-libbox-binding.py verify`（记录 ARM64/x86_64 producer run）；当前 `clients/android
  0e5cb6…` 只属于当前候选。**不要**拿旧 AAR/旧运行批准 final。
- **Cronet（当前仍不能写已更新）**：
  - f05d02f81684… 的 Go 侧修（naive padding negotiation）只获**源码 PASS**，尚未发布/消费；
    当前 kernel pin 仍 `42b76a07535c`/`01801c0821fb`（Round13 DF04 原生产物）。
  - 第一次只复用原生产物的 run `50697353301`（workflow_dispatch，head f05d，reuse 50623688057，
    profile jiejiebox，publish true）在 publish 被 **`validateNativeRefreshEvidence` 拒绝**：
    origin/go 有真实变化时不能靠 metadata-only 声明 native refresh。不能绕过完整性，旧的
    「只发 Go、不重建」评估因此作废。
  - 已 dispatch **真实重建五目标**的 run **`50697913241`**（`naive-build.yml --ref main -f
    profile=jiejiebox -f publish=true`，不 reuse；head f05d；2026-12-21 08:04 读为 in_progress）。
    待其完成，读回新的 go/build SHA 与伪版本、root/all pin、provenance，更新 root/test
    `go.mod`+source-lock，并重跑 Padding negotiation/consumer；之后才能写 Cronet 四层身份表
    （§28A.7A.2）。在此之前 native build 仍 DF04/50623688057、go 发布线 01801c0821fb、内核消费
    42b76a/01801c，**pin 未更新**。
- **release 前知识门禁**：`check-pin-runs.py` 要求 lock digest 与实际成功运行匹配；目前只有 fbf
  的 pin-run 记录与 offline check 覆盖 run 50696549302，final 的 Verify/check-pin-runs 仍需要
  重新同步/回读；不能手改 run 或 digest。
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
4. **README/BASELINE**：当前 README 顶部已标 `fbf38d4e6d` 暂定候选；final SHA 确定后更新该行/
   Baseline 选区/模块页首的坐标，并继续区分公开版 0.1.65 与 testing 当前消费。`BASELINE.md`
   第一段是暂定候选，不是正式发布身份；要不要推进广泛 Production Baseline 只在覆盖所有受影响
   模块后按 REFRESH 决定（本轮仅增量，未承诺全库移动）。最终 pin 表（可能 13+3 或更高）按 final lock 重抄。
5. **下游分发**：Satelite / TestFlight（iOS、macOS 分开）各用自己的 tag/构建/上传证据；只确认
   上传不等于 ASC 处理/内测组可读回；任何面缺证据写 `PARTIAL`，不能把内核发布成功当整轮完成。
   本次未验证任何下游面，本轮也不启动发布。

## 4. 平台/长期/外部未验（明确留白）

- Apple/Android 真机、macOS native-TUN、arm64、Doze、电池/锁屏、物理网卡与真实 TUN 多目标、移动/
  Wi-Fi 切换、外网/VPS 官方服务端全矩阵、长时间/弱网/丢包乱序/恶意 peer 压力、Cronet 新发布后的
  Naive Padding 生产消费、所有 P3-TUN 前期轮次（r1–r23）的逐模块正文回填：**未验/未覆盖**。
- 不能用 Windows/WSL loopback、单元测试、single-platform CI 或 0ae 快照的 4 个 success 分项替代这些。
- 更早 P3-TUN 轮次未做全量回填：本次只对 r24→fbf 记录深读（02）；不要宣称 `KNOWLEDGE_REFRESH =
  COMPLETE` 或移动 0.1.45 广泛生产基线。

## 5. 解除条件（给 lead 的最小 checklist）

- [ ] FakeIP single-target fallback ownership 登记 + 新 SHA + 独立复核 PASS + 主仓复交/最终整审通过；
- [ ] 若发布版本号/Cronet pin 变动：更新 root/test `go.mod`、source-lock、deps、pin-runs；重算 KB
      候选坐标；Cronet 五目标重建完成（run 50697913241）并消费重验（四层单列，pin 未更新前不能写通过）；
- [ ] final SHA 的 Verify（含 check-pin-runs）/ Android binding / maintenance / release contract /
      upstream guard 等全部按预期完成读回，不放宽门禁；pin-runs 的真实覆盖 run 与 final lock 同步；
- [ ] Android final 双 ABI 重建/rebind；final 版本占用与冻结；
- [ ] 实际 tag/Release 回读后：版本页 FILLED、版本索引行、§43.3、README/BASELINE 最终坐标、
      Satelite/TF 分面按实际状态（缺则 PARTIAL）；公共版仍诚实地为 0.1.65 直到新版本公开；
- [ ] 报告/模块中所有 open item 的 final 更新，不在未做前写 PASS。

## 6. 本快照已并入的最近变化（fbf 相对 0ae）

- `daaa0f6e2e`（r37）：FakeIP endpoint ownership 改为 session 生命周期永久/512 硬上限/TTL 只 reply
  window/无多目标 fallback/Close 禁重建；`393a0b1e` 认可两旧 HIGH 已成立，但留下 single-target
  fallback ownership 一项。full route 471.023 s EXIT0、focused/race 记录见报告 03。
- `fbf38d4e6d`：仅 `release/pin-runs.json` 追加 run 50696549302 成功覆盖记录（head 0ae/lock
  708da3e4a41b），不改 pin/source-lock 内容；offline check-pin-runs PASS 只覆盖该 run。
- Cronet：reuse-only run 50697353301 被 native refresh 完整性门禁拒绝；真实五目标重建
  `50697913241` active，未回读/未更新 pin。这些状态都已落入上文模块与报告 04/05，无 final 结论。

> **08:06 工作副本观察（未并入目标 fbf，不改本文坐标）**：外部台账末尾出现 Round38
> `4692d81bec51cc595eb8474543f11969a5ed0a43`（base fbf）的 candidate：single-target fallback 在交付前
> 先登记 remote→shown origin、满表拒新 fallback、UpdateDestination 保留旧 domain keys；focused
> PASS 2.586 s/race 7.867 s，exact-final full route 当时 running，未 cherry-pick。Cronet 重建
> `50697913241` 的 windows/darwin/android jobs 已被记录 completed、publish 仍进行中。两者都需
> lead/final 更新；本节不把它们写成 fbf 已包含或已通过。
