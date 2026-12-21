# 开放项与发布前门禁（2026-12-21 快照；0.1.66 候选 596272a1ac）

> **v0.1.66 已正式发布（2026-12-21T11:14:32Z）**：annotated tag `v0.1.66` object `fced0a9816ad40e7441543ff93926f5421da440b` → peeled `1d022440784ca5c19917b4c08907950f2a0dd052`；Kernel release run **50782264159** success；GitHub Release 非 draft/非 prerelease，**11 项附件**。正式版本页见 [releases/v0.1.66.md](../../releases/v0.1.66.md)，发布事实见 [ci-release.md](../../modules/ci-release.md)。Satelite v0.1.66 已公开发布并回读（run 50788976756 success；Release 2026-12-21T11:39:02Z；5 附件；app 0.1.66/code78；client 67c3b9e）；TestFlight preflight 50790918802 + upload 50791347628 completed/success（iOS 与 macOS 均已上传，build 202612211133；SFI 11:41:25Z/SFM 11:48:11Z）；仅上传层已验，Apple-side processing/TestFlight 内部测试组未确认；以下 140b/596 段是发布前历史过程，以本公开事实为准。

> 不是发布检查单已完成版。**596 最终候选** **`596272a1acf77d46fab3a60690ce5eeeff640e08`**
> （其树内容 = `605d24e22869da6e3a89a828444c6bc05b3a5bc2` 代码树 + KNOWLEDGE 文档；testing，
> **未发布、未被声明占用**）。`release/JIEJIE_VERSION` 与 `release/source-lock.json` 的
> `release_version` 已是 **0.1.66**（ce497/fe13 候选准备，不是 tag/发布身份）；公开版仍是
> `v0.1.65`。没有 v0.1.66 tag、正式版本页、附件或 §43.3 发布事实块。以下各项 final 前不可写成
> PASS/已发布；DRAFT 版本页/公告只在本报告目录，正式发布后回读才转正。

## 0. 596 最终快照（2026-12-21 10:17 +08；后续候选可能再变）

- **最终 CI 已通过（596 固定）**：`Verify` run **50707024277** attempt 1 的 verify job 因取
  `github.com/pierrec/lz4/v4@v4.1.26` 时 Go proxy TLS timeout 失败（非代码/测试）；race job
  attempt 1 success；**attempt 2 只重跑失败 job → verify+race 都 success**。Android libbox
  binding manual run **50707045687 success**；Release contract **50707028253 success**；push
  Upstream guard **50706821888**、Maintenance ledger **50706821681**、Android Core ARM64
  **50706821675** success。此前 605 的 Android rebind、Cronet Go-only 86ab、pin-runs cover
  `50705699834` lock `0f2f0c6bf03e` 仍有效。
- **真正的 final review 已退回（不是通过，不是发布）**：提交 id `63841103-ec1b-4792-a14f-50c7435c5687`
  的最终整专项审核回复要求五组整改（最终覆盖分母、Dashboard 消费差额、r1–r23 KB 完整交付、
  F10/native 确定性验证、Q05 组合/准入证据）；其中 r1–r23 KB 的覆盖缺口由本目录 **09 附录**
  补全。候选随后可能因 Dashboard/F10/Q05 等整改而**再次变化**；本页固定为 596 快照，新候选
  固定后需更新页首/最终段，不把 596 的已过 CI 当作后续候选的 CI。**仍未授权发布/未发布。**
- 本轮仅完成 **KB 早轮覆盖回填 + 596 快照记录**；不修改共享树、不写正式版本页/ci-release 发布事实。

## 0.1 140b637105 整改快照（2026-12-21 10:55 +08；final candidate 仍待定）

> 596 的 CI 通过是历史固定点；当前 canonical worktree 为
> **`140b637105f867f8227f31b8080a891b99d71ace`**（本地/分支快照，远端仅推到旧 `29f992ee5e` 的
> 进度；**不是已发布/final pass**）。相对 596 的整改：
> `29f992ee5e`（root 消费 Desktop `959c23c0cc3b`、nested Dashboard `1822cfc4f591`）→
> `81ccb17a5d`（Q05 测试 e60 重整合）→ `dfc0484963`（主仓 fb20 waiter ctx 修复）→
> `f0531a746b`（850611 共享 Q05 admission saturation 测试）→ `c67d5c4d03`（sing-quic e70ba 消费）→
> `140b637105`（d55 cancel-handoff 后续）。候选/CI 将随整改再次变化，不沿用 596 CI。

- **Dashboard 正式消费链闭合**：Dashboard fork main `1822cfc4f591...`（workflow-only alignment）
  → Desktop `959c23c0cc3b0ee88c39022a27fdf210c0ed193b` → root `29f992ee5e...` → current；
  `release/source-lock.json` 的 nested dashboard `pinned=1822cfc4f591` 非 null。standalone
  Dashboard 本地 install/generate/lint/lint:css/140 tests/build PASS；remote Deploy run
  **50716818016 success** at exact `1822cfc4f591`（install/generate/tsc/vite/pages + hash
  match）。GitHub fork CI 自动 push/PR **未运行**；本地命令是独立记录，不声称远程 CI；Desktop
  embedded typecheck/86 tests/build PASS，Electron 真运行未验。
- **F10 真实 QUICHE fake-clock P0（scoped PASS）**：证据报告
  `C:\Deepseek\.tools\absorb-20261220\logs\lane-cronet-native\f10-quiche-fakeclock-REPORT.md`。
  未修改的真实 `quic_flow_controller.cc`（p3-naiveproxy 16297e7b + 5214979）由 WSL g++13
  直接编译为单 TU harness：new 28/28、old 26/26 检查通过；`nm` 确认真实符号，独立 reviewer
  data-r23 **PASS scoped**。覆盖跨倍数 top-up/clamp、单次更新 vs 绝对 offset、`s==L,x>L`
  的 floor contract 差异（Ensure 早退 0 frame；ordinary AddBytesConsumed 仍补窗）、fake-clock
  实际触发增长、RTT/slow 路径。**边界**：完整 GN/GTEST/Chromium build 与 Windows Cronet 未重编；
  DF04 八轮 anomaly 是 timing（INCONCLUSIVE，benign/not demonstrated defect），不写“每轮首帧必达
  49152”。F10 blocker 按此 scope 关闭，不是全平台 native 重验。
- **P3-FX/quic-admit 与 Q05**：真实 TUIC/Hysteria2 trafficclass 在共享 offer 丢失 caller
  context/取消等待 → sing-quic **e70ba9003b00**（Round41 独立 PASS，c67d 消费）；main TUIC/H2
  family gate fb20→`dfc0484963` waiter ctx 可取消，d55→`140b637105` 补 acquire/handoff 已取消
  caller 与 closed 检查；Q05 e60→`81ccb17a5d`、共享耦合/饱和 `f0531a746b` 进当前候选；Q05
  current candidate prod 12.264 s/count3 36.496 s/race 16.467 s PASS。**仍需独立最终复核/新 CI**。
- **仍需最终审**：63841103 退回的五组整改中 Dashboard/F10/Q05/r1–r23 KB 已有上述进展；最终
  分母/逐键对账与整体复核仍由 lead 完成。**无最终通过、无发布、无新版本页事实**。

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
  Naive Padding 真实生产消费：**未验（环境/物理边界）**。
- 不能用 Windows/WSL loopback、单元测试、单平台 CI 或历史快照替代这些。
- **早期覆盖回填已完成**：r1–r23（Round24 前）重要修复、独立研究、模块合同与逐仓/逐模块矩阵
  已见 [09 附录](09-r1-r23-early-coverage-appendix.md)，02 的覆盖分界同步更新。该回填是历史
  证据的知识归并（来源台账/报告/日志索引），不是重跑测试或改变环境边界；不宣称广泛
  Production Baseline 或物理验证已刷新。

## 6. 解除条件（给 lead 的最小 checklist）

- [x] Android producers 50703653023/50703656794 success → a9f4fa rebind → client af094c33；binding/verify PASS；
- [x] **596** 的 Verify 50707024277 attempt2 success、Android binding 50707045687 success、Release
      contract 50707028253 / Upstream guard 50706821888 / Maintenance 50706821681 / Android Core
      ARM64 50706821675 success；pin-runs 覆盖 run 50705699834。**后续候选变化须重跑/重读**；
- [ ] 最终整项目 review：63841103 最终回复**退回**（五组整改）；需完成 Dashboard/F10/Q05 等
      整改、重新固定候选并再审通过；0.1.66 的 tag/Release 占用核验与冻结；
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
