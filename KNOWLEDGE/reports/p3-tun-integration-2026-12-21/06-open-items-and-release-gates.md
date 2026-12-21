# 开放项与发布前门禁（2026-12-21 快照；0.1.66 候选 605d24e228）

> 不是发布检查单已完成版。固定候选 **`605d24e22869da6e3a89a828444c6bc05b3a5bc2`**（testing，
> **未发布、未被声明占用**）。`release/JIEJIE_VERSION` 与 `release/source-lock.json` 的
> `release_version` 已是 **0.1.66**（ce497/fe13 候选准备，不是 tag/发布身份）；公开版仍是
> `v0.1.65`。没有 v0.1.66 tag、正式版本页、附件或 §43.3 发布事实块。以下各项 final 前不可写成
> PASS/已发布；DRAFT 版本页/公告只在本报告目录，正式发布后回读才转正。

## 1. 提前源码审状态（仍有效，但不是最终终审）

- **协议提前源码集中审** `de85f1c7`：source pass；**依赖提前源码集中审** `12fa1d34`：source pass；
  **主仓提前源码集中审** `79ebbed8`（candidate af9c）：**通过**（FakeIP r37/r38/r39
  ownership/flags 闭合、generation 契约）。
- **仍有效的依据**：之后 `b734d46587`（docs-only retirement TSV）、`a5d150719d`（Cronet Go-only
  pin 消费/契约测试）、`ce49712b06`（版本 bump）、`fe13fc2764`（source-lock release_version）
  没有改写被审运行时源码；因此三类提前源码审继续成立，但**都不等于最终整项目终审**。
- 历次退回已闭合（保留为负例）：`a60973bb` → `9a0d21be` 两 HIGH → r37 `daaa0f6e2e` → `393a0b1e`
  余 single-target fallback → r38 `2830b4f8ca` → r38 复核退回 flag 旁路 → r39 `af9c90269b`
  → `79ebbed8` 主仓提前源码审通过。

## 2. final candidate 还缺什么

1. **Android rebind（已完成，记录在案）**：a9f4fa63fb 绑定 ce49712b 双 producer——ARM64 run
   `50703653023`、x86_64 run `50703656794`（均 success）——到 client
   **af094c33ed02f446db8b1d7be785715f8cd78016**；`release/android-libbox-binding.json` 更新，
   build_inputs.digest `210f4f8d…`、lock digest `0f2f0c6bf03e`、lock_sha256 d1f6b079…；
   bind/verify 全链 PASS；240e 更新 BASELINE pin，9ea 观察 tip（`a9f4fa63fb`/`9ea5c7b7ca`/`240e574173`）。
   真机/设备行为仍未验。
2. **final CI / pin-runs**：09:16:32 读 605 的 `gh run list --commit` 6 条：Android Core ARM64
   `50706030526`、Maintenance `50706030544`、Release contract `50706030584`、Upstream merge guard
   `50706030557` **success**；Android libbox binding `50706030489`、Verify `50706030606`
   **in_progress**。`origin/testing=605d24e228…`。当前 lock digest **0f2f0c6bf03e** 的 offline
   `python scripts/ci/check-pin-runs.py --repo .` **PASS**：每条 pin 由 executed run **50705699834**
   覆盖（head b7ab0a2c05，Release contract success；`605d24e228` 记入 pin-runs）。fe13 的旧 run
   50704093524/旧 lock 983e9d8f… 不覆盖当前 lock。**final Verify/CI 回读仍 pending，不能写最终通过。**
3. **最终整项目 review**：三类提前源码审通过只是进入 final candidate 的条件；最终整项目
   review 尚未进行/通过、无 final SHA。
4. **冻结/发布事实**：0.1.66 仅是候选（版本已 bump，但仍未声明占用/未公开）。按 RELEASE-WINDOWS §1
   做远端 tag/`gh release list`/`release-approval/*` 占用核验后由 lead 冻结；再走实际 tag、附件、
   Kernel/Satelite/TestFlight 运行与回读。**当前没有 final SHA/正式版本页/发布事实**。

## 3. 已完成（本轮 final preparation 更新）

- **Cronet Go-only 成功并消费（a5d150719d）**：f05d 的 padding negotiation Go 修 + main
  `0419d737` 的显式 `go_only` 发布模式（独立复核 PASS）→ publish run **`50700096671` success**
  （go_only=true，reuse 50697913241，head 0419d，profile jiejiebox）。go head
  **`86ab484d435f`**（build 782738344ee5）；root canonical
  `v0.0.1-143.0.7499.109-2.0.20261221003209-86ab484d435f`，all
  `v0.0.0-20261221003209-86ab484d435f`。root/all replace 更新为 86ab；**29 native libs 未变**
  （五 42b76a07535c、余 24 956013155a1e），旧 go tip 01801c0821fb 归档，naiveproxy gitlink 未变，
  `release/cronet-provenance*.txt` 摘要仍有效。独立 consumer review PASS a5d；tagged naive tests
  PASS 2.564 s、root build/tidy/list/verify 记录 PASS。两次失败路径（reuse-only 50697353301、
  真重建 50697913241）保留为负例。
- **版本候选**：`ce49712b06` 把 `release/JIEJIE_VERSION`→0.1.66；`fe13fc2764` 把 source-lock
  `release_version`→0.1.66。**两者都不表示已占用或已发布**。
- **报告级 DRAFT**（不进入 `releases/README.md`/ci-release 发布事实）：
  `07-DRAFT-release-page-v0.1.66.md`（按 TEMPLATE 结构的 PARTIAL 草稿）与
  `08-DRAFT-release-notes-v0.1.66.md`（对外文案草稿）。公开后由发布执行人用真实 tag/附件/三面
  运行回读替换并转正。

## 4. 发布后才可定稿的知识/版本文件

1. **正式版本页与索引**：冻结时按 `KNOWLEDGE/releases/TEMPLATE.md` 在候选树外/草稿分支起草；
   当前 DRAFT 仅在报告目录，不是 `releases/v0.1.66.md`。公开后回读 tag（annotated→peeled）、
   候选/tag 是否同树、附件名称/数量、`SHA256SUMS`、发布时间，把页首换真实身份并核对最终 tag
   证据，才能进入正式 `releases/README.md` 索引并 FILLED。
2. **交接/日志**：`docs/releases/RELEASE-<version>-HANDOFF.md`；`CHANGELOG.md` 与 GitHub Release
   正文公开回读后才回填；`.github/RELEASE_NOTES.md` 按自动发布契约保持空。发布后只改知识/交接，
   不移动已发 tag。
3. **`modules/ci-release.md` §43.3**：只在公开后写——内核 tag→peeled SHA、附件/`SHA256SUMS`、
   Satelite tag/客户端 SHA/versionCode/双 ABI、TestFlight iOS/macOS 各自 §16.1、内核/Satelite/TF
   run IDs、外部回读命令。**当前没有改任何已发布事实。**
4. **README/BASELINE/INDEX/modules**：顶部当前标 fe13 / 0.1.66 暂定候选；final 后更新坐标与
   pin 表（按 final lock 重抄）。`BASELINE.md` 第一段是暂定候选不是正式发布身份；广泛
   Production Baseline 仍 0.1.45，不宣称全库刷新。
5. **下游**：Satelite / TestFlight（iOS、macOS 分开）各用自己的 tag/构建/上传证据；只确认上传
   不等于 ASC 处理/内测可回读；缺证据写 PARTIAL。本轮未启动发布。

## 5. 平台/长期/外部未验

- Apple/Android 真机、macOS native-TUN、arm64/Doze、电池/锁屏、物理网卡与真实 TUN 多目标、移动/
  Wi-Fi 切换、外网/VPS 官方服务端全矩阵、长时/弱网/丢包乱序/恶意 peer 压力、Cronet 新 pin 后
  Naive Padding 真实生产消费、更早 P3-TUN 轮次（r1–r23）的逐模块正文回填：**未验/未覆盖**。
- 不能用 Windows/WSL loopback、单元测试、单平台 CI 或历史快照替代这些。
- 更早 P3-TUN 轮次未做全量回填：本次只对 r24→fe13 记录深读（02）；不宣称 `KNOWLEDGE_REFRESH =
  COMPLETE`。

## 6. 解除条件（给 lead 的最小 checklist）

- [ ] Android producers 50703653023/50703656794 完成并回读 artifact → Android binding/rebind；
- [ ] final SHA 的 Verify（含 check-pin-runs）/Android binding/maintenance/release contract/
      upstream guard 等全部回读通过、与 final lock 同步；pin-runs 记录覆盖当前 lock；
- [ ] 最终整项目终审通过；0.1.66 的 tag/Release 占用核验与冻结；
- [ ] 实际 tag/Release 回读后：DRAFT 版本页/公告转正式、版本索引行、§43.3、README/BASELINE
      最终坐标、Satelite/TF 分面按实际（缺则 PARTIAL）；公共版仍 0.1.65 直到新版本公开；
- [ ] 报告/模块中所有 open item 的 final 更新，不在未做前写 PASS。

## 7. 本快照相对 af9c 的变化（fe13）

- `b734d46587`：docs-only retirement TSV 刷新（无运行时变化）。
- `a5d150719d`：Cronet Go-only pin 消费（root/all→86ab484d435f）与 contract tests 适配（保留
  29 native 校验；允许文档化 go-only root）；consumer 独立 review PASS、tagged naive tests 2.564 s。
- `ce49712b06`：`release/JIEJIE_VERSION`→0.1.66。
- `fe13fc2764`：`release/source-lock.json` `release_version`→0.1.66（ce497 初次 CI Maintenance
  因 release_version 仍 0.1.65 失败，fe13 修复）。
- 全部仅凭真实台账/源码/锁记录；**无 final SHA、无正式版本页/公告、无发布事实**。
