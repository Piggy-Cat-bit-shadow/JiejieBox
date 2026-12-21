# 开放项与发布前门禁（2026-12-21 快照；候选 af9c90269b）

> 不是发布检查单已完成版。固定候选 **`af9c90269bc548e37152741528dd997fbd7ffe60`**（testing，
> 未发布；lead 的当前候选，**不是 final SHA**）。`release/JIEJIE_VERSION` 仍 `0.1.65`；下一版目标
> `0.1.66` 尚未 bump，没有下一版 tag/Release、版本页或 §43.3 发布事实块。当前仍缺 final
> candidate 固定和最终整项目终审；各项在 final 前不可写成 PASS/已发布，本页不预写结果。

## 1. 提前源码审状态（全部通过，但仍非最终终审）

- **协议提前源码集中审** `de85f1c7`：source pass（之后新增修复仍按其范围复核，不自动继承）。
- **依赖提前源码集中审** `12fa1d34`：source pass（不自动覆盖之后的新 Cronet pin）。
- **主仓提前源码集中审** `79ebbed8`（candidate `af9c90269b`）：**通过**。认可 FakeIP fallback
  ownership 交付前登记/满 cap 拒绝/UpdateDestination 旧 domain ownership/alternate-port 禁
  fallback/existing non-origin 刷新 flag；前轮身份重认领旁路关闭、无继续阻断同根回归；永久
  ownership/512 硬上限/保守拒绝与 generation 对象契约继续签收。**允许进入最终候选整合与正式
  消费验证**，不是最终整项目终审批准。
- 历次退回均已闭合：`a60973bb`（b7fd）暂缓 → `9a0d21be`（0ae）两 FakeIP 生命周期 HIGH →
  r37 `2b4ca0a3`/主仓 `daaa0f6e2e` 永久 ownership → `393a0b1e`（fbf）余 single-target fallback
  ownership → r38 `4692d81b`/主仓 `2830b4f8ca` 交付前登记/满表拒/UpdateDestination 旧 key →
  r38 复核退回 `hasNonOriginRequest` flag 旁路 → r39 `422f4327`/主仓 `af9c90269b` 闭合 →
  `79ebbed8` 主仓源码审通过。不要再把这些已闭合项写成当前阻断，也不要把 79ebbed8 写成终审。

## 2. final candidate 仍必须完成

1. **Cronet 新 go pin**：source f05d（padding negotiation）只获 source PASS；reuse-only run
   `50697353301` 和真重建五目标 run `50697913241` 都被 `validateNativeRefreshEvidence` 拒绝
   （metadata-only；重建后 `android_amd64` bytes 仍与 origin/go 相同）。cronet-go 已新增显式
   `go_only` 发布模式（main `0419d737`，独立复核 PASS；默认 strict 不变；`--go-only` 默认 false；
   workflow `go_only` default false 且要求 profile jiejiebox/publish true/reuse_run_id；核对五
   native bytes/SHA==git blob origin/go、保留全部 29 旧 lib 版本/文件、不 overlay）。
   dispatch **run `50700096671`**（head 0419d，reuse 50697913241，go_only=true，publish）2026-12-21
   08:30 读为 **in_progress**；go 发布线仍 `01801c0821fb`，kernel pin 仍 `42b76a07535c`/
   `01801c0821fb`，**pin 未更新**。待 publish 完成，回读新 root/all/lib 伪版本/SHA/provenance，
   更新 root/test `go.mod`+source-lock、重跑 Padding negotiation/consumer，并用实际回读重写四层
   Cronet 身份（§28A.7A.2）；在此前不能写「Cronet 已更新」。
2. **版本 bump 与冻结**：目标为下一未占用 **`0.1.66`**（`release/JIEJIE_VERSION` 仍 0.1.65，尚未
   bump）；按 `docs/RELEASE-WINDOWS.md` §1 同时以远端 tag、`gh release list`（含草稿/预发布）与
   `release/approval` 检查占用后由 lead 冻结。不能先写发布身份。当前**没有**正式下一版本页；
   可选草稿也尚未创建（发布页须在候选树外/明确 DRAFT/PARTIAL，不进入正式索引）。
3. **Android producers/rebind**：final SHA/版本后重新构建双 ABI AAR producer → 客户端
   lock/rebind → `android-libbox-binding.py verify`，记录 ARM64/x86_64 run；当前 clients/android
   `0e5cb6ba01ee…` 只是候选，不可拿旧锁/旧 AAR 批 final。
4. **final CI / pin-runs verify**：af9c 在 2026-12-21 08:29:59 +08 `gh run list --commit` 返回
   **0 行**，同时 `origin/testing` 仍 `0ae0895083…`（当时未见 run）。fbf `fbf38d4e6d` 只追加了
   pin-runs 的 Release contract run `50696549302` success（head 0ae、同 lock `708da3e4a41b`；
   offline `check-pin-runs` 记录 PASS 只覆盖此 run）——**不是 af9c/final 的 Verify**。
   0ae 的 07:53 八条 run 是历史快照（4 success/4 in_progress）。final 必须重新 push/运行并回读
   Verify（含 check-pin-runs）/Android binding/maintenance/release contract/upstream guard 等，
   与 final lock 同步；不能借用旧 SHA 绿或放宽门禁。
5. **最终整项目终审**：三类提前源码审全部通过后，仍需按任务书/用户额外指令/最终候选进行最终
   整项目 review；当前未进行/未通过、无 final SHA。

## 3. 发布后才可定稿的知识/版本文件

1. **版本页与索引**：冻结时按 `KNOWLEDGE/releases/TEMPLATE.md` 在候选树外/草稿分支起草；页首候选
   SHA、状态只能 `PARTIAL`、标 DRAFT/发布身份待回读；草稿不进入正式 `releases/README.md` 索引。
   公开后回读 tag（annotated→peeled）、候选/tag 是否同树、附件名称/数量、`SHA256SUMS`、发布时间，
   把页首换真实身份并**对最终 tag 的证据**核对（候选与发布树不同需查清差异）；页面才可 `FILLED`。
   更新 `releases/README.md` 公共版/上一版关系与覆盖统计。当前**没有**新版本页（也未写草稿）。
2. **交接**：`docs/releases/RELEASE-<version>-HANDOFF.md` 与候选/最终任务记录；`CHANGELOG.md`/GitHub
   Release 正文需公开后按实际内容回填（`.github/RELEASE_NOTES.md` 按契约保持空），不要「略」；
   发布后只改知识/交接，不移动已发 tag。
3. **`modules/ci-release.md` §43.3 发布事实块**：仅在公开后写——内核 tag→peeled SHA、附件清单/
   数量、`SHA256SUMS`、Satelite tag/客户端 SHA/versionCode/双 ABI、TestFlight iOS/macOS 各自
   §16.1 状态与阻塞/环境、内核/Satelite/TF run IDs、外部回读。**当前没有改任何已发布事实**。
4. **README/BASELINE/INDEX/modules**：当前顶部标 `af9c90269b` 暂定候选；final 后更新该行/基线
   第一段/各模块与报告页首。`BASELINE.md` 首段是暂定候选不是正式发布身份；广泛 Production
   Baseline 仍 0.1.45，不宣称全库刷新完成。最终 pin 表（可能 13+3 或更高）按 final lock 重抄。
5. **下游分发**：Satelite / TestFlight（iOS、macOS 分开）各自证据；只确认上传≠ASC 处理/内测
   可回读；缺证据写 `PARTIAL`。本次未验证任何下游面，也未启动发布。

## 4. 平台/长期/外部未验（明确留白）

- Apple/Android 真机、macOS native-TUN、arm64/Doze、电池/锁屏、物理网卡与真实 TUN 多目标、移动/
  Wi-Fi 切换、外网/VPS 官方服务端全矩阵、长时间/弱网/丢包乱序/恶意 peer 压力、Cronet 新 pin 后
  Naive Padding 生产消费、更早 P3-TUN 轮次（r1–r23）的逐模块正文回填：**未验/未覆盖**。
- 不能用 Windows/WSL loopback、单元测试、single-platform CI 或 0ae 的历史快照替代这些。
- 更早 P3-TUN 轮次未做全量回填：本次只对 r24→af9c 记录深读（02）；不宣称 `KNOWLEDGE_REFRESH =
  COMPLETE`。

## 5. 解除条件（给 lead 的最小 checklist）

- [ ] Cronet go_only publish run `50700096671` 完成并读回新的 root/all/lib 伪版本与 provenance；
      更新 root/test `go.mod`、source-lock、deps、pin-runs 并 consumer 重验；四层 Cronet 身份按实际重写；
- [ ] 版本 bump 到下一未占用 `0.1.66` 并冻结 final candidate（version 占用三命令核对）；
- [ ] final SHA 的 Verify（含 check-pin-runs）/Android binding/maintenance/release contract/
      upstream guard 等全部回读通过、与 final lock 同步；
- [ ] Android final 双 ABI 生产/rebind；最终整项目终审通过；
- [ ] 实际 tag/Release 回读后：版本页 FILLED、版本索引行、§43.3、README/BASELINE 最终坐标、
      Satelite/TF 分面按实际（缺则 PARTIAL）；公共版仍 0.1.65 直到新版本公开；
- [ ] 报告/模块中所有 open item 的 final 更新，不在未做前写 PASS。

## 6. 本快照相对 fbf 的变化（af9c）

- r38 `4692d81b` → 主仓 `2830b4f8ca`：single-target fallback 交付前登记 ownership / 满 512 拒
  untracked fallback / UpdateDestination 保留旧 domain-key 并加具体 endpoint。
- r38 被 reviewer 找到 `hasNonOriginRequest` flag 旁路（existing-entry 同 original refresh /
  fallback reservation）→ r39 `422f4327` → 主仓 `af9c90269b`：两路径 `original != origin` 立即置
  `hasNonOriginRequest`；永久回归 `TestR39FallbackIdentityUploadMustDisableFallback`。r39
  focused 2.707 s/WSL race 7.793 s、full route 471.860 s EXIT0、独立复核 PASS。
- **主仓提前集中审 `79ebbed8`（candidate af9c）通过**：与协议 `de85f1c7`、依赖 `12fa1d34` 一起
  三类提前源码审通过；仍待上文 final candidate 五项，不是发布/最终终审结论。
- Cronet：go_only 模式 `0419d737` 独立 PASS 并 dispatch `50700096671`；08:30 in_progress，pin 未改。
- 更晚的台账观察若再有记录（如新的 fix candidate），只作下一轮 final 更新的输入，不改变本页
  `af9c` 固定坐标与上述未定结论。
