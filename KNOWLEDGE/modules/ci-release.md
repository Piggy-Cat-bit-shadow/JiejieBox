> **当前操作入口（2026-12-24）**：先用 [Release 构建指引](../../docs/RELEASE-WINDOWS.md) §1–§5 执行；两个 TestFlight 来源见 [GitHub TF 指引](../../docs/TESTFLIGHT-GITHUB.md)，正式来源的本机回退见 [TF 构建指引](../../docs/TESTFLIGHT-MAC.md)。本页的旧章节是历史证据，不能把其中当时的 job 名、手工顺序或失败状态当作今天流程。

## v0.1.75 Lite 发布事实（2027-01-02）

| 项 | 核对结果 |
|---|---|
| 最终决定 | 用户明确授权 **v0.1.75 Lite 永久保留**：精简标签是正式档位，不恢复 Full、不维护双档；版本 `v0.1.74` 已占用，经授权升为 `v0.1.75`，旧 Tag/Release 未动。内核先正式发布；独立 Satelite 仓未触发。用户随后要求启动 TestFlight，iOS/macOS 两平台最终上传成功，见本表 TestFlight 与失败恢复记录。 |
| 正式发布 | [v0.1.75 Lite](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.75)，Release ID `507418397`，`publishedAt=2027-01-02T08:57:08Z`，`name=v0.1.75 Lite`、`isDraft=false`、`isPrerelease=false`。annotated tag `v0.1.75` 对象 `9c4ffb2ba030b18a07e9e0585188ed908cf3b1b6` → **`7429a6d373001d038a947d876d5542e4b0181757`**，tree `006af6aa20a1f1878108ddd7030f2172a004a424`。 |
| 审批与候选 | 最终候选 `7429a6d373001d038a947d876d5542e4b0181757`，source-lock blob `1e9d378301937c965944195da97f6cf292b4ef3c`；`release-approval/v0.1.75` tag 对象 `533d67887ac8e5535afbaa2962b8e445361d2833`，run `53271806672` attempt1 success、verdict pass、reviewer `Piggy-Cat-bit-shadow`、`approved_at=2027-01-02T08:24:10Z`。依据本会话用户对永久 v0.1.75 Lite 正式发布的明确授权；未绕过受保护 environment。 |
| exact-SHA 门禁 | Verify `53268924964`、Release contract `53268969908`、Windows daemon tests `53269011043`、macOS native UoT `53268962286` 均 attempt1 success；pinned prepare `53271636130`：ready/problems空/strict coverage passed。Verify race最终通过（旧候选的移除协议测试夹具问题见回溯）。 |
| 内核生产 | `kernel-release` **`53271918210` attempt1 success**：freeze `2027-01-02T08:24:45Z–08:25:23Z`、stage `08:51:00Z–08:56:00Z`、publish `08:56:03Z–08:57:12Z`；正式公开时间 `08:57:08Z`。 |
| 正式附件 | 11项共 **384,946,646 B**：SFA双ABI签名APK（arm64 `0b6e35ef…620b` 34,502,852 B；x86_64 `affb6324…b376` 36,238,515 B）、Windows x64安装器 `5d077954…fce3` 120,468,528 B、Apple unsigned自签兼容IPA `af14a846…48f9`、Apple Libbox `e9d3500e…190d`、Android ARM64/Linux/macOS/Windows四个内核tar.gz、version metadata、`SHA256SUMS`。公开API digest与实际下载11/11大小/SHA256一致；`SHA256SUMS`10/10载荷行也一致。逐项见[交接](../../docs/releases/RELEASE-0.1.75-HANDOFF.md)。发布时正文UTF-8 1,972B、SHA256 `a8d3333b23411429408fb0a1d75a022b1eeff4a67c155f50ed03279150b52250`，与候选树`release-notes.py --version 0.1.75`输出逐字相同。 |
| 发布后正文修订 | 首次按实际跨仓、Lite 能力和包体/A/B 证据重写（UTF-8 7,178 B，SHA-256 `988522665424c3ba6af3033e7d5d1f2e12ce24e06c783b13f752a4cca19ac38f`）。随后引入 README 同款逐平台能力对照表，并补录 TestFlight 上传状态；当前正文 UTF-8 **6,721 B**，SHA-256 `be758fc81ffa559426994b92ffbbb22ebde0feef47ce4d784858468536eb0f9c`，由当前 [CHANGELOG](../../CHANGELOG.md) 提取；标题、正式 tag 与附件身份不变。 [Lite 机制](lite-build-profile-0175.md) |
| 代码与依赖身份 | source-lock：release_version0.1.75，20条Go pin、Apple/Desktop/Dashboard/Cronet/sing-ffi未变，仅 Android客户端→`5a2c5354857e8ccd835426d7949b7a314c05e51b`。root范围13提交/51文件 +942/−435；Android2提交/2文件 +12/−12；Apple0。业务逻辑、go.mod/go.sum未改；改的是永久标签/FFI/构建能力契约、真实预算/绑定、测试夹具与文档。 |
| Android 真实 AAR | producer内核 `1266fc11b195ef646400157755b7cb5eca199f3c`：ARM64 run `53258470196`、x86_64 run `53258533054` 均attempt1 success；四AAR/版本0.1.75，锁SHA256 `7e6656039ecd0a2f8ea3a2d0839a8bc96cb7df2a892a6244af0f9742ffb2d75e`。客户端ef6(0.1.75/763)→锁提交5a2；根绑定d1ff；真实selector proof run53261612736，最终树bound/proof valid/problems0。 |
| Windows 内存预算 | 旧Full标签预算被Lite正确拒绝；在干净 `605877f08d…` detached工作树以Go1.27.5+实际Windows Lite/purego捕获3重复×6规格参考，参考账本SHA256 `f282551c…333f0a`、manifest `db40b2dd…a4f8`，预算提交`01bafefd37…`。最终Windows run：17 pass/0 fail/0 skipped、234 records、candidate7429 dirty=false、baseline605 dirty=false。 |
| 能力/验收 | CLI/mobile标签白名单永久保留；Lite Linux本地构建53,182,624 B SHA256 `238a815848c021e0b2eb0e47fdf2758665e678cdb49e3f9be599af7ad051551b`（非发布附件）；适配能力smoke68/0、真实依赖图822包、真实AAR双ABI、原生Mac m2/m3成功。本地WSL缺`/proc/net/tls_stat`的kTLS子测试记环境阻塞；真机/长期网络/耗电未验。 |
| TestFlight（用户后续启动） | 正式 `source=release`、`kernel_tag=v0.1.75`、`platform=both`；预检 `53277689854` attempt1 success。最终成功上传 run **`53285463592` attempt1 success**（头 `c23c8e9329…`，authorize success、`TestFlight upload (both)` 实际 runner=`jiejie-mac-air-m1`，`2027-01-02T10:36:17Z–10:52:29Z`），显式新 build **`202701021827`**。durable `jjb-tf-receipt/v1/0.1.75-202701021827`：seq1 `8a016b20…`（10:37:55Z uploading intent）→ seq2 head **`771076da33404fcfd797a8d703eb8f532f035d72`**（recorded10:52:06Z，reason upload result success，identity SHA256 `ad4d19c5…`）。iOS `state=uploaded`、`uploaded_at=2027-01-02T10:45:16Z`；macOS `uploaded_at=10:51:51Z`，均 exit0/attempts1/bundle `top.jiejie12131.jiejiebox`。回执 `asc.state=not-checked`：只证明签名/导出/Apple transport 接受，不称 ASC processing/processed/internal-testing/测试者可用。 |
| TestFlight 失败与恢复 | ①新 build `202701021723`、run `53277947607` attempt1 failure（m3）；其独立账本 `jjb-tf-receipt/v1/0.1.75-202701021723` 只有 seq1 head `7841e032…` uploading intent（两平台 uploading），日志 blob 已不可读、无 post receipt。用户在 App Store Connect **确认没有该构建**；保留旧账本，不同号重传。②按恢复规则换新 build `202701021827`，run `53284566866` failure（m1）发生在签名前：下载公开 Apple Libbox 遇到 `unexpected EOF`，没有为该 build 建立 receipt；用户调整 Mac 网络后同新 build 续派 `53285463592` 成功。③失败原因/重试证据保存在本地 `evidence/tf-v0.1.75/`，完整经过见[交接](../../docs/releases/RELEASE-0.1.75-HANDOFF.md)与[回溯](../../docs/releases/RELEASE-0.1.75-RETROSPECTIVE.md)。 |
| 未运行/未验边界 | 独立 `satelite-one` APK发布 **NOT EXECUTED**。kernel-release的SFA APK属于内核Release附件，不是Satelite仓库产物。TestFlight 已上传但 App Store Connect processing、内部测试组分配/测试者可用 **NOT CHECKED**（无真实ASC readback）；真实设备/长时网络未验。 |

[版本页](../releases/v0.1.75.md) · [发布交接](../../docs/releases/RELEASE-0.1.75-HANDOFF.md) · [施工回溯](../../docs/releases/RELEASE-0.1.75-RETROSPECTIVE.md) · [公开更新日志](../../CHANGELOG.md)

## v0.1.74 发布事实（2027-01-01）

| 项 | 核对结果 |
|---|---|
| 正式发布 | [v0.1.74](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.74)，Release ID `506724973`，`publishedAt=2027-01-01T17:37:33Z`，`isDraft=false`、`isPrerelease=false`。annotated tag `v0.1.74` 对象 `aece5e2f9ede03cedadfe4cbcdc4a3329c565fae` → **`3e0868e38c0d7d15572c78b4eb159a7083b5929e`**，tree `c9288055adb9db90028add0168830f8657b7dfc1`。 |
| 审批与候选 | `release-approval/v0.1.74` tag 对象 `5e5d33fe4960cc089583d4233d0e83f32a23250c` → 最终候选，run `53170776757` attempt1 success，`approved_at=2027-01-01T17:08:23Z`，`verdict=pass`；`client_plan` satelite/ios_testflight/macos_testflight 均 `0.1.74`。Codex 最终签收 `CODE_REVIEW_APPROVED 3e0868e38c0d7d15572c78b4eb159a7083b5929e 7b72a33b19604590d8830813a5e4e63489a19c81`（R24，只读核对 proof-only 增量；R22 批准 Apple 代码修复，R23 批准绑定候选 `2699ec9c…`）。 |
| exact-SHA 门禁 | 最终 `3e0868e…` 上 Verify `53167380886` attempt1 success、Release contract `53167380962` success、Android libbox binding `53167380969` success、native macOS `53167421631` attempt1 success（m1 单测、m2 FFI probe，均自托管 `jiejie-apple`）。pinned release-prepare `53170601217` attempt1 success：`overall_state=ready`、`problems=[]`、`strict_pin_coverage=passed`。 |
| 内核生产 | `kernel-release` **`53170894511` attempt1 success**：freeze `17:08:52Z–17:09:31Z`、stage `17:30:22Z–17:36:27Z`、publish `17:36:29Z–17:37:37Z`。正式 Apple 构建在自托管 Mac：macOS m3、apple/libbox 与 ios-selfsign m2、apple/ios m1；内核公开后 Satelite 和 TestFlight 各自完成。 |
| 11 项附件 | 共 **476,853,314 B**：内核 SFA 双 ABI 签名 APK、Windows x64 安装器、version metadata、unsigned 自签兼容 IPA、Apple Libbox、Android ARM64/Linux amd64/macOS arm64/Windows amd64 核心包、`SHA256SUMS`。逐项大小与公开 API SHA-256 见[交接](../../docs/releases/RELEASE-0.1.74-HANDOFF.md)。下载 `SHA256SUMS`（1,035 B）实际 SHA-256 `2aef58c513c8a2e23bc16bbcf3b8b16e040df12baa9fd21b1dad24deb3f789f9` 与 API digest 一致，10/10 载荷摘要与公开 asset digest 一致。 |
| 发布时正文 | 公开正文 UTF-8 **1,491 B**、SHA-256 `f78c77477d01298a24196fd7a7f64d0ce8264b10f656910db634f96505ddcf4c`；仅去掉末尾换行后 **654 字符**，与候选树 `release-notes.py --version 0.1.74` 提取的已审 notes 一致。公开正文及 tag/资产 API 回读保留于证据目录 `r174-public-release-api.json`、`r174-kernel-tag-api.json`。 |
| 发布后正文修订 | 按两个正式 tag 和真实消费端点补齐 3 仓 11 提交（独立 Satelite 另 1），详述旧保护状态移除、当前会话熔断、启动/停止清理及异步取消顺序。修订正文 UTF-8 **5,916 B**，SHA-256 `8222ee203be1e85dd26fc318a740aaa667ec56c199b2b1e8d8c5ad4341b9a0e4`，由当前 [CHANGELOG](../../CHANGELOG.md) 提取；历史 tag/附件不变。 |
| 代码/依赖身份 | 正式 source-lock blob **`ca0c0a7caea1fed201a55c922b6fa99ee54370f5`**，release_version `0.1.74`：20 Go pin 与 v0.1.73 相同、sing-ffi beta.8与 Desktop/Dashboard/Cronet native 不变；Apple main/gitlink `7b72a33b…`、Android main/gitlink `8d7c4a43…`（0.1.74/762）。主仓正式 tag 范围 8 个提交、22 文件 +369/−96；Apple 1 个提交、20 文件 +762/−1,729；Android 2 个提交、仅版本和 AAR 锁 2 文件 +12/−12。 |
| Android/SFA | 真实双 ABI producer 在 kernel `a1a338159ce9`：ARM64 run `53162749785`、x86_64 run `53162767623` 均 attempt1 success。bind 验证 5 ZIP、4 AAR、生产记录摘要，生成客户端 lock-only `8d7c4a436c8c44b83ecd64ba7e281024c5728a61`（SHA-256 `b45d38cb…0781`）；binding run `53165925660` 在候选 `2699ec9c…` 重算双 profile 并生成 proof，`record-coverage --fetch-evidence` 通过，最终提交 `3e0868e…` 只携带该 proof。SFA 两签名 APK 是公开附件（ARM64 `b49b6825…7988`、x86_64 `ca0743f2…3356`）；不把构建/签名成功写成真机验收。 |
| Satelite | **已公开**：[v0.1.74](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.74)，Release ID `506745026`，`publishedAt=2027-01-01T18:00:04Z`，非 draft/非 prerelease，5 附件共 70,567,113 B。main `af8cde120673e67614973a01d4e55ab8e9081f70`，annotated tag 对象 `9ade0c6e1670cbc8992e672e3cec3bb5bf3a9e36`；`Release APK` run `53174665517` attempt1 success。`build-info.json`：version `0.1.74`/code `84`、app_commit `af8cde1…`、core_commit `3e0868e…`、signature_state `signed-by-user`。arm64 APK 34,122,387 B `88ddd8a6…352c4f`、x86_64 36,440,504 B `1021dccd…59181d`；两者与 `SHA256SUMS.txt`、API digest 一致，`apksigner-verify.txt` 两者均 `Verifies`、v2 true。 |
| TestFlight | 正式 Release 来源，platform=both，新 build **`202701020145`**；preflight `53174692124` attempt1 success（m1 自托管），upload **`53175103469` attempt1 success**（m2 自托管）。durable `jjb-tf-receipt/v1/0.1.74-202701020145` 最终提交 `1185d2b604bdf50d8ace370c28e685d3ce01c5a5`：ios `uploaded_at=2027-01-01T17:52:22Z`、macOS `17:58:36Z`，均 `uploaded`、`upload_exit=0`、attempts=1、bundle `top.jiejie12131.jiejiebox`。`asc.state=not-checked`：只称已上传，不称 Apple processing 完成或测试组可安装。 |
| 边界与未验 | 本机 Linux WSL Swift 测试 105 项 0 failures（针对纯 Foundation 策略/门禁），macOS native CI 通过；没有真实 iPhone NetworkExtension 真机行为或 ASC processing 回读结论。Linux/Windows 专有内核作业仍由对应平台的 CI 宿主执行；所有本次 macOS/Apple 作业均实际落到用户自托管 `jiejie-mac-air-m1/m2/m3`，不宣称为 Mac 构建非 macOS 专有包。`Maintenance ledger` 非 release-approval 硬门禁，历史 push 的生成索引问题未借本版发布状态冒称全绿。 |

[版本页](../releases/v0.1.74.md) · [发布交接](../../docs/releases/RELEASE-0.1.74-HANDOFF.md) · [公开更新日志](../../CHANGELOG.md)

## v0.1.73 发布事实（2027-01-01）

| 项 | 核对结果 |
|---|---|
| 正式发布 | [v0.1.73](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.73)，Release ID `506540948`，`publishedAt=2027-01-01T14:13:47Z`，`isDraft=false`、`isPrerelease=false`。annotated tag 对象 `89b8b9870ed53b0a80f1b0b6472a74302cf2bee3` → `4b06e6f173bc3d7e5c4864ed79894c707b5a61d5`，tree `d80ceceaf7dac42f0772d05fce326fbba18db43c`。 |
| 审批与构建 | `release-approval/v0.1.73` tag 对象 `9dcb1d91ac6ffef48d455138dbe3d21c164978e0` → 最终候选，run `53142482994` success，`approved_at=13:05:53Z`，client_plan satelite/ios_testflight/macos_testflight 均 `0.1.73`。为废弃 `419ce55e…` 先前误写的 `0eba7463…` 审批已明确退役；它从未对应公开资产。pinned release-prepare `53142279785` 为 `ready/problems=[]`；Verify `53139417779`、Release contract `53139417745`、native-macos `53139535030`、Android binding `53139417792` 均 attempt1 success。Kernel release `53142651295` attempt1 success：freeze、stage、publish 全绿。 |
| 11 项附件 | 共 **477,028,384 B**：内核 SFA 双 ABI 签名 APK、Windows x64 安装器、version metadata、unsigned 自签兼容 IPA、Apple Libbox、Android ARM64/Linux amd64/macOS arm64/Windows amd64 核心包、`SHA256SUMS`。逐项大小与 SHA-256 见[交接](../../docs/releases/RELEASE-0.1.73-HANDOFF.md)；下载的 `SHA256SUMS`（1035 B）10/10 与公开 asset digest 一致，自身 SHA-256 `cc660bf7fd803beb0cd3210b4d2fc11f416453f83d3c3e1bede2c85d6be9c9d0` 与 API digest 一致。 |
| 发布时正文 | 公开正文 UTF-8 **3335 B**、SHA-256 `86a704d740c891f8365bd751ec98474be665251806bbac47d100884fb4537361`；与候选树 `release-notes.py --version 0.1.73` 提取并去除首尾空白后的 1630 字符完全一致。 |
| 发布后正文修订 | 按实际 tag 与跨仓比较补充主仓/Apple/Android 375 个可达提交、祖先对齐与 iOS 内存策略、发布后启动缺陷。修订正文 UTF-8 **7,870 B**，SHA-256 `6ac206880b42282e60110141cb5222d916fcb01204f2fba1c0948a0027c44760`，从当前 [CHANGELOG](../../CHANGELOG.md) 提取；历史 tag 和附件身份沿用原值。 |
| 代码/依赖身份 | 正式 source-lock blob `f0a13cca34ece69850898a79bcb11f320966cb8c`，release_version `0.1.73`：20 Go pin 与 v0.1.72 相同、sing-ffi beta.8 不变；Apple main/gitlink `b081990e…`；Android main/gitlink `6de5533a…`（0.1.73/761），锁只更新了 Android libbox 依赖字段，版本提交再改 `version.properties`。 |
| Android/SFA | 双 ABI producer 在 kernel `419ce55e…`：ARM64 `53134943163`、x86_64 `53134956344` attempt1 success；bind 校验 5 ZIP、4 AAR、manifest/record/provenance 的真实字节与摘要。binding `53139417792` 成功复用由 `53138283222` 生成并采纳的 selector proof。内核 SFA 两个签名 APK 在公开附件中（ARM64 `de488f28…`、x86_64 `2d4f0cf6…`），本表不把签名/构建成功写成设备验收。 |
| Satelite | **已公开**：main `78f94a481ec4f0970100375efa3f2e91389a18e8`，annotated tag `v0.1.73` 对象 `52ad5d0aa13cfabd915ea5ad344e3a66243c76dc`，versionName `0.1.73`/versionCode `83`/coreCommit `4b06e6f1…`。`Release APK` run `53150320030` attempt1 success；[Satelite Release](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.73) 于 `14:33:22Z` 公开，5 附件。build-info `signature_state=signed-by-user`，arm64 APK SHA-256 `58126cd6…a2132`、x86_64 `240d55f3…77694` 与 `SHA256SUMS.txt` 一致；`apksigner-verify.txt` 对二者均 `Verifies`、v2=true。 |
| TestFlight | 正式 Release 来源，platform=both，新 build **`202701011430`**。preflight `53150366803` success、upload `53151278194` attempt1 success。durable `jjb-tf-receipt/v1/0.1.73-202701011430` 回读：ios `state=uploaded`、`uploaded_at=2027-01-01T14:35:35Z`；macos `uploaded`、`14:42:31Z`；二者 `upload_exit=0`、attempts=1、bundle `top.jiejie12131.jiejiebox`，`asc.state=not-checked`。仅称已上传，不称 processing/测试组可用。 |
| 已知边界与失败 | 发布后普通连接已出现持久保护记录阻断，根因及本版恢复入口见[熔断机制](ios-memory-fuse-0173.md)。真机 iOS NE 锁屏通知/长期行为与 Darwin 实际跨进程锁仍 `BLOCKED_BY_ENVIRONMENT`，不宣称设备全验。本版早期冻结失败于旧 Android producer；重建/版本/证明后最终成功。Apple iOS 作业各 47.6 分钟，主因 SwiftPM `resolving packages` 卡顿约 40/32 分钟，真实未签名编译约 3.9 分钟，不是新 Swift 编译回归。Maintenance ledger 生成索引仍未刷新，见[版本页](../releases/v0.1.73.md)与[发布交接](../../docs/releases/RELEASE-0.1.73-HANDOFF.md)。 |

[版本页](../releases/v0.1.73.md) · [发布交接](../../docs/releases/RELEASE-0.1.73-HANDOFF.md) · [公开更新日志](../../CHANGELOG.md)

## v0.1.72 发布事实（2027-01-01）

| 项 | 核对结果 |
|---|---|
| 正式发布 | [v0.1.72](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.72)，Release ID **`506137779`**，`publishedAt=2027-01-01T04:51:24Z`，`isDraft=false`、`isPrerelease=false`、target `testing`。annotated tag对象 **`946db7e9f52cceda710ab6bab166f0dd82f58da1`** → **`11d6651551bcd4554a140b91ee2008660f1638f6`**（tree `818004404a5b8ef0d1057686996619e76fdd87d0`）。 |
| 审批与构建 | `release-approval/v0.1.72` tag对象 **`b837a450de21746f14032b127fc56d2040c22475`** → J。旧eadd未使用审批tag `1428ea8a…`已归档`archive/release-approval-v0.1.72-eadd7b50-1428ea8a`后退役，不复用。候选Verify `53082504512`、Release contract `53082504564`、native-macos `53082510804` attempt4均success；release-prepare `53082516163` `overall_state=ready`；kernel-release `53085622125` attempt2 completed/success（attempt1 Apple runner Setup下载Action超时失败，保留历史），freeze/stage/publish成功。 |
| 11项附件 | 共 **476,520,182 B**：`JiejieBox-0.1.72-arm64-v8a.apk`、`JiejieBox-0.1.72-x86_64.apk`、`Jiejiebox-v0.1.72-windows-x64.exe`、`JiejieBox-version-metadata.json`、`jiejie-ios-selfsign-unsigned-0.1.72.ipa`、`jiejie-libbox-apple-0.1.72.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.72.tar.gz`、linux-amd64/macos-arm64/windows-amd64 tarballs、`SHA256SUMS`。逐项大小/SHA256见[发布交接](../../docs/releases/RELEASE-0.1.72-HANDOFF.md)；`SHA256SUMS`自身1035B、SHA256 `06897b08017640fb62789c89028da81ef0533b4b5364eb0fcb6c5069ad95076d`，本地内容与Release API digest一致。 |
| 正文 | 发布正文 **3354 UTF-8 bytes**，SHA256 `5e23663d71b1eebbc0ea17f0b8456ee5eff9f151b7d3911999cd647ac5e84ac7`；`release-notes.py --version 0.1.72`提取候选正文成功（标题行由发布器去除），公开正文非空且与版本说明一致。 |
| 代码/依赖身份 | J source-lock blob `f04bf25326db2de9160ef569ef6677bbf7f56c35`，release_version0.1.72：20 Go pins中仅sing-tun变`43645edd→ee382fbcf9`、19条同前；官方sing-ffi工具依赖beta.7→beta.8；Apple main/gitlink `4b5800e697e5533d1a89268632174f0a9667e3da`；Android客户端 `2606f3de3049c3754c4b70fe01f401f2489fb079`（0.1.72/760）绑定真实双ABI producer `e8b615a2179b`（ARM64 run53063887123、x86_64 run53063926738 attempt1）。 |
| Android/SFA | binding J成功、selector proof由`31f56e5ff1`重算并由J采纳。Kernel release的`SFA signed APKs`实际产出双ABI签名APK（ARM64 42,257,640B SHA256 `393043af…20b06`；x86_64 44,671,235B SHA256 `8225825b…dd9ee`），并在Release附件；签名验证/元数据发生在kernel-run作业，不等同真实Android设备/签名工具独立复核。 |
| Cap/FFI | 普通非越狱iOS/tvOS能力`Unsupported`不查询进程；同步sing-ffi beta8生命周期修复与dense A/B证据见[专项报告](../reports/2027-01-01-ios-memory-ffi.md)、[平台契约](libbox-platform-contract.md)。J native attempt4 deinit120000/120000、worker2000/2000、dense peaks+0.001572657 blocks/call、coarse pass；attempts1–3在生成器下载前因Mac runner代理证书错误失败，未执行探针。 |
| Satelite | **已公开**：main `9b9d24376d7eee700659057c23fb9deee85563a1`（app0.1.72/versionCode82/coreCommit J），annotated tag对象`b44452232ca62781faa383ec4bca12e25757f589`→`9b9d2437…`；Release ID`506151661`，2027-01-01T05:14:07Z公开、非draft/prerelease，5项附件。Release APK run`53091107949` attempt1 success；build-info `signed-by-user`、core J、code82；arm64 APK34,099,771B SHA256`fc6c8f97…a6cb`、x86_64 36,416,608B`65d27ca7…2ec7`与SHA256SUMS一致，apksigner v2 Verifies；不含真实设备/instrumentation结论。 |
| TestFlight | 正式Release来源preflight run`53091153852` success。build`202701010530` run`53091303615` attempt1 failure（签名/export/upload失败；durable `jjb-tf-receipt/v1/0.1.72-202701010530` head `c29f47e5…`停在seq1 uploading，保留历史）。恢复使用显式新build **`202701010600`** run **`53093067473`** attempt1 completed/success；durable `jjb-tf-receipt/v1/0.1.72-202701010600` head **`2d0d8411d0677c8c8c76e6b962be74b1388afbaf`**（父`b4fb7acf…`，seq2 finish）。iOS `uploaded_at=2027-01-01T05:27:09Z`，macOS `05:35:02Z`，均`state=uploaded`、`upload_exit=0`、bundle `top.jiejie12131.jiejiebox`、attempts1；`last_run.sign_outcome=success`，finalized_at `05:35:19Z`。**回执`asc.state=not-checked`；ASC processing/内部测试组/测试者可用未回读，不写processed或可安装。** 审计artifact post与authorization已产生；最终交接记录边界。 |
| 已知边界 | DEV-01/02真实iPhone长期/NE沙箱/最终签名ASC仍`BLOCKED_BY_ENVIRONMENT`，不宣称16/16；完整记录与失败恢复见[版本页](../releases/v0.1.72.md)、[交接](../../docs/releases/RELEASE-0.1.72-HANDOFF.md)。BR-01最终24仓25heads（cronet-go 2、其余各1），主仓heads为testing与合法TF receipt账本。 |

[版本页](../releases/v0.1.72.md) · [发布交接](../../docs/releases/RELEASE-0.1.72-HANDOFF.md) · [公开更新日志](../../CHANGELOG.md)

### 发布后正文修订

- v0.1.71 发布正文已按正式 tag 与跨仓消费重写，UTF-8 8,788 B，SHA-256 `633eb0c970787c465ef1a4c339943776362628a83dd2519c7bac6be144ac26b2`，见 [更新日志](../../CHANGELOG.md)；tag 与附件保持原身份。原发布说明仍在正式 tag 的 CHANGELOG 中。
- v0.1.72 发布正文已按正式 tag 与跨仓消费重写，UTF-8 4,287 B，SHA-256 `fee95f42abf12f4fe52ed2bd28e8dc975ac94df454fd9a15d9930f72fbfb88b4`，见 [更新日志](../../CHANGELOG.md)；tag 与附件保持原身份。原发布说明仍在正式 tag 的 CHANGELOG 中。

## v0.1.71 发布事实（2026-12-31）

| 项 | 核对结果 |
|---|---|
| 正式发布 | [v0.1.71](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.71) ID **`505294798`**，createdAt `2026-12-31T11:47:27Z`，publishedAt **`2026-12-31T11:48:09Z`**；`isDraft=false`、`isPrerelease=false`、target `testing`。annotated tag 对象 `a4e5ee2d6ab7acbbe163b0a63469187382866bd3` → **`f434ca5fcc64a8498d889cedbd27cb9706102d91`**。 |
| 审批与构建 | 审批 tag `release-approval/v0.1.71` 对象 `ff5fc465c4041be94dcfc4997611b5877db992c4` → `f434ca5f…`；[审批 run `52954396056`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52954396056) success。[Verify `52949261127`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52949261127)、[ReleaseContract `52949261174`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52949261174)、[native-macos `52949362151`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52949362151) success；[Kernel release `52954576714`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52954576714) completed/success，freeze/stage/publish 成功。 |
| 11 项附件 | 共 **476,490,812 B**，API 状态均 `uploaded`：内核包 Linux amd64、Windows amd64、macOS arm64、Android arm64 各一，Windows x64 安装器、Apple Libbox、自签 IPA、双 ABI APK、版本元数据、`SHA256SUMS`。完整附件名/字节数/SHA-256 见[发布交接](../../docs/releases/RELEASE-0.1.71-HANDOFF.md)。`SHA256SUMS` 自身 SHA-256 为 `71f30ceea0b45041aaf21eec30fce8d74bb81f0de450dbbc7e3f7d2f69c710d6`。 |
| 发布时正文 | **13,061 UTF-8 bytes**，SHA-256 **`ae4867dfb508892b3f7633abdb5470656eb91cb3c2f0dfff359e7680d3ad036d`**。`release-notes.py --changelog CHANGELOG.md --version 0.1.71 --check` 对照已发布正文（规范化比较）rc0。 |
| 覆盖状态 | 版本页 **FILLED（增量）**；逐仓消费清单、仓库反查及正式下游回执已补。设备与 M16/M05 验证边界见[版本页](../releases/v0.1.71.md)。 |
| Android 绑定与本地验证 | 最终消费 C **`19c37dba2a844ffd539b580cd6627258196dff24`**，V2 父 `75b71474689cea10c9d78cbaee92738ed8597a30`；固定内核生产者 `fafa2144…` 的 0.1.71 官方双 ABI AAR/provenance（ARM64 `52941327102`、x86_64 `52941333937`，attempt 1 success）。[binding run `52949261166`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52949261166) success，preflight `bound`；`SELECTOR_PROOF_V2` digest `8af446786b9811d2e8426211b8fb520de0be8e208864e44ea03037600c80211e`。**proof artifact 有效但证据未写回/采纳到绑定，仓库记录的 selector proof 仍 stale。** 本地 Gradle 对三个 debug 变体（play/other/otherLegacy）完成 Kotlin 编译、JVM 测试与打包，`:app:verifyLibboxProvenance` 成功；各 265 通过/0 失败/1 跳过，合计 **795 通过、0 失败、3 跳过**，15 个 debug APK；各 `RealKernelTrafficTest.realKernelTraffic` 被跳过，不计通过。**上述只是本地 debug/JVM 验证范围**，不含真实设备、instrumentation、内核运行，也不产生正式签名包。 |
| Android 正式 SFA 发布 | [Kernel release run `52954576714` 的 `sfa / SFA signed APKs` job `163952627334`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52954576714/job/163952627334) completed/success（attempt 1，head `f434…`，2026-12-31T11:15:55Z–11:25:10Z）。核验冻结生产者与锁定 Android 客户端、**构建双 ABI 签名发布 APK、验证 APK 并写更新器元数据、上传 SFA APK payload/内部记录、清理临时签名材料**全部 success。这是正式内核发布的 Android SFA 生产结果，独立于 Satelite 恢复发布；不证明真机/instrumentation/内核运行，selector proof 仍按上条未采纳/stale。 |
| Apple | pin **`a9b1533777c4ca11221e351ca6b1e37db3770fcf`** 合并旧发布线 `b6781677…` 与清理后主线 `4a945d9f…`。Windows Swift 语法解析、纯 Foundation XCTest 与 [Apple client run `52936648637`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52936648637) success；后者完成 iOS unsigned/selfsign IPA、macOS unsigned DMG 的 Xcode 构建与包内 Libbox sing-ffi ABI 验证。上述候选 run 的 unsigned/selfsign 产物不是正式发布签名；TestFlight 两平台签名与上传成功见下。真实设备/原生 runtime/完整 Apple native gates、macOS DMG 对外发布签名/公证未确认。 |
| Satelite | 原 annotated tag `v0.1.71` 对象 `39457f7501679a39e396106bb0a791d1babb3885` → `bf05736b9488de89164adac91d486223a85d7022` **保留**；原 run `52959587609` 在任何产物前失败，原因是固定 Go 1.27.4 无法解析内核 `f434` 的 Go 1.27.5 godebug 设置。修复 main **`03db3894ba68f1622b9d8556f2707e7cd78e44bc`** 用 Go 1.27.5、运行时版本断言和受限恢复 tag 映射；恢复 tag `v0.1.71-r1` 对象 **`a0c638b39d9284b2bb67f846a6d367a8b1592559`** → `03db3894…`，[恢复 run `52966154146`](https://github.com/Piggy-Cat-bit-shadow/satelite-one/actions/runs/52966154146) success。[公开 Release v0.1.71-r1](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.71-r1) ID **`505352932`**，2026-12-31T12:45:47Z，非 draft/prerelease，5 项附件共 70,502,682 B（arm64 APK `d3b59bbe…`、x86_64 `8a41333d…`）。`build-info.json`：app 0.1.71/code 81/app commit `03db3894…`/core `f434…`、`signed-by-user`；v2 签名证书 SHA-256 `dfebfb1d07cce60c7f64d277f985f9485823f32286388be40760d60409d8718d`，与 v0.1.70 相同。恢复说明以最近成功的 v0.1.70 为基线并解释原失败，不使用失败 tag 作基线。 |
| TestFlight | [上传 run `52959509658`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52959509658) workflow_dispatch，attempt 1，completed/success（11:51:13Z–12:12:16Z）；authorize/verify source 成功、candidate source skipped、upload both job `163969051506` 成功 18 步。build **`202612311150`**，kernel tag `v0.1.71` / SHA `f434…`；durable receipt branch `jjb-tf-receipt/v1/0.1.71-202612311150` head **`191e4fecb7e8cde0cfc3e0dc2c82c5dbc72ca781`**。iOS `uploaded_at=2026-12-31T12:04:55Z`，macOS `12:11:38Z`，两者 `state=uploaded`、`upload_exit=0`；receipt `sign_outcome=success`，记录 **iOS/macOS 两平台签名与上传成功**。**回执 `asc.state=not-checked`，没有读取 ASC；处理完成/TestFlight 可用/审核状态及 macOS DMG 对外发布签名/公证未确认。** |
| 已知限制 | **M16：** `-race` 压测 RSS 约 50→238 MiB 异常未解释，长期 soak/无界长时/全部驱逐竞争未验；**M05：** 六次突发仅 2/6 完整通过，失败后清理恢复未覆盖，1024 容量不代表无节流稳定无损。独立限定 DBG-23 不是完整 M01–M16/DBG 或全量验收。**Android 正式 SFA 作业 `163952627334` 已签名双 ABI 发布构建/验证/上传成功，但本地 Gradle 仅 debug/JVM，真机/instrumentation/内核运行未验，selector proof 未采纳/stale。Apple TestFlight 两平台签名上传成功，但真机/原生 gates、macOS DMG 对外发布签名/公证及 ASC/TestFlight 处理未确认。** `SKIP` 不计 `PASS`，不能宣称完整 27 项/DBG、设备/ABI 或全量兼容通过。 |

[版本页](../releases/v0.1.71.md) · [发布交接](../../docs/releases/RELEASE-0.1.71-HANDOFF.md) · [公开更新日志](../../CHANGELOG.md)

## v0.1.70 发布事实（2026-12-26）

| 项 | 核对结果 |
|---|---|
| 正式发布 | [v0.1.70](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.70) ID `498308663`，2026-12-26T10:50:49Z 公开。tag 对象 `a418ad9407f3664b84e26579b10508651565a309` → `0c4deb5a138c780146108c062b4039da3b068372`。 |
| 审批 | [发布准备](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/51933629993) 与 [审批](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/51933968403) 成功。审批对象 `63fbffc153979170b77fa2a4549f17f5a3baa137` 指向正式提交，发布锁 `f37e00c722cdb367463534ee914c31af09081a7a`。范围含同版 Satelite 与 iOS、macOS TestFlight。 |
| 构建 | Verify `51929653918`、Release contract `51929668149`、native-macos `51929664572` 成功。正式 [Kernel release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/51934179859) 的 stage 和 publish 成功。 |
| 11 项附件 | 4 个内核包（Linux amd64、Windows amd64、macOS arm64、Android arm64）、Windows x64 安装器、Apple Libbox、自签 IPA、双 ABI SFA APK、版本元数据、SHA256SUMS。共 472,737,574 B。专项记录已核对 11 个 API 摘要和 SHA256SUMS 的 10 条记录。SHA256SUMS 的 SHA-256 为 `fbed22995525f561a651f9845a72a51eec9d14020ce6fecfa9e2ba587fe86180`。 |
| 发布时正文 | 5,795 UTF-8 bytes，SHA-256 `c73c68e142650d04f6a20b6e7e8edc73694fd9a63bbd130fe9c15745683e03a0`，与正式 tag 的 CHANGELOG 本版节一致。 |
| 发布后修订 | 用户要求重写日志，公开正文与 [testing 的 CHANGELOG](../../CHANGELOG.md) 本版节同步。去除标题和首尾空行后为 5,979 UTF-8 bytes，SHA-256 `deb79d97b410e30d1090ee8e1d82872c3cc555208efc7d6b4a93cb64c7228c82`。 |
| Android | SFA 0.1.70/758，消费 `ed0a251201bb`，双 ABI 生产者 `fbcaa819efb4`。ARM64 `51925178913`、x86_64 `51925183790`，selector 验证 `51927044997`。 |
| Satelite | Satelite 独立仓 tag `v0.1.70` 指向 `1a985d12c1b8`，内核 `0c4deb5a138c`，版本号 79。构建 [51938014441](https://github.com/Piggy-Cat-bit-shadow/satelite-one/actions/runs/51938014441) completed/success；[公开 Release](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.70) ID `498334496` 于 2026-12-26T11:22:40Z 发布，5 项附件。API 返回的双签名 APK 摘要：arm64-v8a `e85972fa71b7e575081a6c3dec2a2e596f6ca1eba58c2540a9b2d1716cf52bd8`，x86_64 `490578218ab45d4becec3bd4603b90886714ce54a9cf35be9be3ee2bc6fb70f8`。收尾时完整 APK 本地重下载遇 EOF；不把残缺本地文件当作完整实算验证，依据为 Release API、构建成功及发布的 SHA256SUMS/build-info/apksigner 记录。 |
| TestFlight | iOS、macOS 预检 `51938036696` 成功，正式上传 [51938401254](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/51938401254) completed/success（attempt1），build `202612261905`。Durable receipt `jjb-tf-receipt/v1/0.1.70-202612261905` head `989627fc92588291f100e63325afe363a8a1cf9b`；iOS uploaded_at `2026-12-26T11:12:51Z`，macOS `2026-12-26T11:19:40Z`，两平台 upload_exit0、sign_outcome success。回执 `asc.state=not-checked`；ASC 处理和测试组可用性未读回。 |

[版本页](../releases/v0.1.70.md) · [采样与诊断机制](power-report-diagnostics-0170.md) · [交接](../../docs/releases/RELEASE-0.1.70-HANDOFF.md)

## v0.1.69 发布事实（Release facts）—— 内存回收闭环、诊断与报告生命周期

按 [`REFRESH.md`](../REFRESH.md) §43.3 记录；代码变化、兼容性与未验边界见 [`releases/v0.1.69.md`](../releases/v0.1.69.md)、[内存专题](memory-reclaim-closed-loop-0169.md) 与 [诊断专题](power-report-diagnostics-0169.md)。

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.69` annotated tag object `80d8d37b400297fea35cf8a34c52bad6a4c5c1a0` → **`959b88c72ecbc365877634f12bf710e65a4db75d`**。 [Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.69) ID `497906368`，createdAt `2026-12-26T01:15:37Z`、publishedAt **`2026-12-26T01:16:19Z`**，`isDraft=false`、`isPrerelease=false`。 |
| 附件（11 项，472,060,999 B） | `jiejie-sing-box-linux-amd64-v0.1.69.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.69.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.69.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.69.tar.gz`、`jiejie-libbox-apple-0.1.69.tar.gz`、`jiejie-ios-selfsign-unsigned-0.1.69.ipa`、`Jiejiebox-v0.1.69-windows-x64.exe`、`JiejieBox-0.1.69-arm64-v8a.apk`、`JiejieBox-0.1.69-x86_64.apk`、`JiejieBox-version-metadata.json`、`SHA256SUMS`；无 DMG、无 Satelite 资产。11 个资产已全量下载，API SHA-256 digest 全匹配，`SHA256SUMS` 10 条本地复核全过。 |
| SHA256SUMS | 存在，1,035 B，附件 digest `sha256:14e81b613292e4ac6d8ec3fa3db7433bef1035c65e0a00559592fe4043ef9b67`。自签 IPA `52,103,797 B`、`e31cfd3aa243ea10f208aad0881668d1342e18e7db01340082ceddf8e748ef96`；ZIP 901 entries、testzip None；Info 标识 `io.jiejiebox.app`、0.1.69、CFBundleVersion 169；unsigned、无 embedded.mobileprovision / CodeSignature，符合设计。 |
| 发布时正文 | GitHub API 正文 **13,547 UTF-8 bytes**、SHA-256 `272e3f493c20ffcfbec009b016aa00a325d365375598c4890b3e25711941a4d0`；与 `v0.1.69^{}:CHANGELOG.md` 的 v0.1.69 节经 `release-notes.py` 提取逐字节一致（Windows CRLF 规范化后）；API 非空已回读。 |
| 发布后修订 | 用户要求扩写本版日志。公开正文与 [testing 日志](../../CHANGELOG.md) 的 v0.1.69 节同步修订，正文 UTF-8 8922 bytes，SHA-256 `6e884e5eb38c37b9d594f110151f3e745f86de5635e31ac8e9598eb14c31d45f`。按去除标题和首尾空行后的正文校验。标记与附件沿用原发布身份。 |
| 有效审批 | `release-approval/v0.1.69` annotated object **`3a197326b262c53f5c0a429060a30fd312cbda50`** → candidate M `959b88c72ecbc365877634f12bf710e65a4db75d`；run **51873203139** 经 protected Environment 实际批准后 success，approved_at `2026-12-26T00:49:36Z`，reviewer `Piggy-Cat-bit-shadow`，`source_lock_blob=d4c9614fe903e0491b224f4dea1d86bfc265890e`，verdict pass，workflows `kernel-release.yml`+`apple-testflight.yml`；client_plan `ios_testflight=0.1.69`、`macos_testflight=0.1.69`、`satelite=excluded`。更早被否候选 I/K 的 approval 从未对应公开 tag/Release，只保留最终有效审批。 |
| 内核运行 | `Kernel release` **51873321192 attempt 1 completed/success**：freeze、windows、desktop、apple resolve/libbox/ios/ios-selfsign、linux、SFA signed APKs、macos arm64、android frozen、stage、publish 等全部必需 job success。最终 runtime 是 Codex r8 签收的 `fb760e7bef6c57f1be7369a755c7eddb60481d6d`；M 上的 Apple regression env scoping 经 r10 签收（见下）。 |
| Android/AAR | 客户端 `clients/android@f39c96c3d4f280a359c5627eb15601fbde0ab465` = `0.1.69/757`；相对 v0.1.68 含双 ABI 绑定更新 `801365de` 和版本更新 `f39c96c`。相对直接父提交仅改 `version.properties` CODE756→757、NAME0.1.68→0.1.69（SFA 首次 kernel run 的真实失败后修复；不是运行时源码变更）。双 ABI producer `fb760e7be`：ARM64 run `51849047710` attempt1，x86_64 run `51849077760` attempt1；最终 `release/android-libbox-binding.json` 绑定 consumer、lock_sha256 `7924c8e8…`、selector proof（candidate `34fdaef…`、K `0cf44f8…` 证据接线），build_inputs source 2973/`3149f21b…`、含版本 2974/`300420a7…`。公开两个 SFA APK：`JiejieBox-0.1.69-arm64-v8a.apk`、`JiejieBox-0.1.69-x86_64.apk`；真机 VPNService/Doze 未验。 |
| Apple / 自签 IPA | `clients/apple=e16ed4ed5a48959af049e1724661a5d66a0bb896`；Libbox 0.1.69 与 macOS arm64 CLI、无签名自签 IPA 由 Kernel release 产出并公开；真实 Apple CI 用 Xcode 编译/打包通过（非发布 `51869910018`、正式 `51873321192`），仍无真机行为结论。 |
| TestFlight | **iPhone `source=release` 已上传，Apple transport 接受**：preflight **51876497328 attempt1 success**（仅 probe，无 archive/upload；signing capability PASS；artifact `testflight-authorization-51876497328-1`）；upload **51876701617 attempt1 success**（head M，kernel/confirm tag v0.1.69，platform ios，build `202612260920`，Authorize 与 sign/export/upload 成功；post auth checked_at `2026-12-26T01:30:28Z` passed）。权威 durable ref **`refs/heads/jjb-tf-receipt/v1/0.1.69-202612260920`**：根 intent `346287a6665979ad00dc540946f830d35239bd23` → finish `f448511c2329396610029263fc6b63472397edf2`（seq2，receipt sha256 `8e523e938212b3354a96f988f3075f28eace9f70317a048f7043442783c9f3c9`）；identity sha `736e3a51cd806018f8bc188ac893136c6e4eeaa8b634acd6a6f861e8baab5f9a`，ios state=`uploaded`、bundle `top.jiejie12131.jiejiebox`、upload_exit=0、uploaded_at `2026-12-26T01:30:08Z`、attempts=1；last_run sign_outcome=success、finalized_at `2026-12-26T01:30:30Z`。**`asc.state=not-checked`（workflow 无 ASC API helper）：ASC processing/内部测试组未读回，不能写 processed 或测试者可用。** macOS TestFlight 本轮未执行（审批覆盖但未运行，不能写 success）。上传审计 artifacts `...post` id17884226582/8661B、`...authorization-51876701617-1` id17883347901/5120B 仅辅助，durable ref 为权威。 |
| Satelite | **excluded**（`client_plan.satelite=excluded`），不适用 tag/客户端 SHA/versionCode/APK/运行；未施工未发布。 |
| 覆盖 | 版本页 **FILLED**：正式内核/锁/审批/11 附件/正文、Android 消费、iPhone TestFlight preflight+upload 与 durable receipt 已回读；ASC 处理/内部测试组未读回（workflow 未接 ASC helper），macOS TestFlight 未执行。最终 tag/CI/上传通过不等于设备、物理退页、内存净收益或长期稳定证明。 |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.69' 'refs/tags/v0.1.69^{}'`；`gh release view v0.1.69 --json assets,publishedAt,isDraft,isPrerelease,body`；`git show 'v0.1.69^{}:release/source-lock.json'`；`gh run view 51873321192`/`51873203139`/`51876497328`/`51876701617`；审批 JSON 见本地 `approved-M-approval-tag.txt`。 |

- **范围与 runtime/发布输入边界：** `v0.1.68^{}..v0.1.69^{}` = 114 commits（first-parent 114、merge 0），218 files / +28,299 −1,121；13 Go pin + 3 clients + nested。r8 `fb760e7be` 之后只增加发布输入/证据接线：Android `f39c96c` 仅 version.properties，`J 34fdaef4a7` pin、`K 0cf44f8823` selector proof，root L/M 仅 `.github/workflows/client-apple.yml` 给 Apple regression tests 传 resolved `APPLE_CLIENT_SHA` 并在 signing suite 后 `unset APPLE_CLIENT_SHA APPLE_CLIENT_REF`，防污染 source-selection 临时仓；r9 退回归因该泄漏，r10 签收 M。不要把这些写成运行时行为变化。
- **运行工具/恢复合同：** tagged recovery 记录名为 `release-approval/recovery-v<version>` 并锚定受保护工作流 revision；`release.yml` 的 `staged_artifact_id` 复用已验证的 staged bundle；Apple TF 在 clean-tree 前只清嵌套子仓未跟踪残留、显式取 `refs/approval/v<version>` 供固定 tag 工具、gate 读远端批准 API；候选正文必须从 tag `CHANGELOG.md` 同源提取（本版发布时已读回一致，后续正文修订见上表）。最终 `check-libbox-abi.sh` 的 Apple/Android 白名单已含本次 pin；旧审批/失败尝试只留证不充当最终身份。

## v0.1.68 发布事实（2026-12-25）

| 项 | 核对结果 |
|---|---|
| 公开身份 | [v0.1.68](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.68) · Release ID `496912977`，2026-12-25T04:33:15Z，正式公开，非草稿、非预发布。tag 对象 `42c2a312231b248f4ec8e147d3ab2c0e9caa5b4b` → `d684aa66b436b0537abc4add23edcf69c2b2e425`。 |
| 候选审批 | `release-approval/v0.1.68` 对象 `1f9b67f690eb43de9b8195cdc645db02afdcd67e` 指向发布提交。Verify `51715174178`、Release contract `51715174223`、native-macos `51715190514`。 |
| 正式发布 | [Kernel release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/51719091907) 的 stage 成功，publish 读取公开版时遇到 404，整次运行失败。[恢复发布](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/51725009103) 成功，工具提交 `572329b73888`，发布代码仍为 `d684aa66`。 |
| 11 项附件 | Linux amd64、Windows amd64、macOS arm64、Android arm64 内核包，Windows x64 安装器，Apple Libbox、自签 IPA，SFA 双 ABI APK，版本元数据与 SHA256SUMS。无 DMG。SHA256SUMS 的 API digest 为 `sha256:f7f250ad96614bd7c1df88fb0e3f32db3c438f19446d8649341a51471d603e53`。 |
| 客户端 | SFA `0.1.68/756`，Android pin `319ec9bc`，双 ABI 生产者 `69a53b78`，绑定记录见 [版本页](../releases/v0.1.68.md)。Satelite 按审批 `client_plan.satelite=excluded` 排除。 |
| TestFlight | 审批计划为 iOS 和 macOS 同版。正式来源预检 `51726875768` 已取消，[预检 51727827185](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/51727827185) 成功；[首次上传运行 51728821892](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/51728821892) 为 **failure**（保留历史）。2027-01-01 KB复核补正：[iOS上传 51733569397](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/51733569397) success、[macOS上传 51735582310](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/51735582310) success；两平台日志确认正式来源`v0.1.68`、kernel `d684aa66b436…`、build `202612250540`，最终两平台`uploaded`/upload exit0；**ASC仍`not-checked`，处理/内部测试组可用性未回读**。 |
| 正文 | 正式发布时正文与 tag 树的 `CHANGELOG.md` 本版节一致，原文 1,753 字符。2026-12-25 按用户要求修订公开正文与 testing 日志，补链式代理、内存调度及实际提交统计。核对发布时原文用 `git show v0.1.68:CHANGELOG.md`，当前文案见 [更新日志](../../CHANGELOG.md)。 |

## 历史候选记录（2026-12-24；E04–E11 当时的状态）

- **发布状态与边界：** 最新公开正式版是 `v0.1.67`（`da0687ff6ce7`，2026-12-21T20:57:55Z，11 项附件、无 DMG，Satelite 严格 excluded；TF 仅上传层，ASC 处理未回读）。当前 `release/JIEJIE_VERSION`=`0.1.68` **尚未发布**；v0.1.68 发布正文节已加入本候选 `CHANGELOG.md`，`release-notes.py` 预览可提取（非空），但加入正文改变了候选 SHA，发布前仍须随最终候选重新冻结、重取同 SHA 证据/批准。不要预写发布事实或把它当成已上线。本地候选尚未推送/源码签收；本轮没有真实 GitHub Actions 或 ASC 成功证据。当前操作入口见 [RELEASE-WINDOWS](../../docs/RELEASE-WINDOWS.md)、[GitHub TF](../../docs/TESTFLIGHT-GITHUB.md) 与 [TF Mac 回退](../../docs/TESTFLIGHT-MAC.md)。
- **E04/E09（Q42、当前 run 恢复与 live evidence）：** Verify 前置是 `check-pin-runs.py --preflight`（仅新 pin 无完成覆盖是结构化 PENDING，实际编译/race/消费继续）。非 dry-run `kernel-release` 的 `freeze` 先核准入批准并按最新 attempt 决定是否复用；已有有效批准但 Verify/contract 最新失败/缺失/在途时，允许本 run 的 reusable child 留下真实 job/step/reference 证据恢复。**E04 严格 pin 覆盖在 `stage` 最前**：standalone 复用仍 `pin-evidence` + `check-pin-runs --at`，in-run Verify 按候选的 `PIN_COVERAGE_JOBS` 做同等全 job/step 核验；dry-run 也过该门。无批准的新候选不能靠 in-run 绕过，native-macos 没有 in-run producer（须最新成功）。后续更新的失败/取消/在途会撤销旧绿；不补 `release/pin-runs.json` 回填。详见 [RELEASE-WINDOWS §1/§3/A.4](../../docs/RELEASE-WINDOWS.md)。
- **E05/E06 Android binding：** `android-libbox-binding.py preflight` 分 `bound` / `stale/pending-production` / 结构错误；pending 不是 PASS，真正严格出口仍 `verify` 实际 producer 字节并通过 `--check-evidence`。确定性 `bind` 从真实双 ABI producer bundle **默认 preview、`--write` 才按 C（客户端 lock）→ B（根 binding/gitlink/source-lock）写并提交**，不 push、幂等、可从 Git 状态续作。**`bind --write` 强制两 ABI 各自的 GitHub run + artifacts 证据与实际 zip 字节**：需 `--fetch-evidence`（只读 gh api，下载 `actions/artifacts/<id>/zip` 到 `--artifact-zip-dir`）或分别传 `--arm64-receipt`/`--x86-receipt` 的 run 与 artifacts 文件并保存 zip；核对 run id/attempt/head SHA/workflow/completed+success、artifact name/id/expired/expires_at/size/API digest 与 workflow_run 身份，并校验 zip 的 sha256/size、成员安全性及逐文件字节与本地 manifest/provenance/AAR 相等。缺一即拒，且在写 C 之前。无 receipt/zip 的 offline preview 仍可看，但状态 `unverified-preview`（`preview_only=true`、`write_allowed=false`、exit 1），不能写 C/B。`selector_proof` 只能来自 binding workflow 的真实双 profile covers run（artifact `android-selector-proof-<sha>` + 日志 `SELECTOR_PROOF_V2`），由 `record-coverage --proof ... --fetch-evidence` 采纳；本地一致或未核 GitHub run 的 proof 不算覆盖。`rebind` 仍只算派生字段，不替代 `bind`。详见 [A.3](../../docs/RELEASE-WINDOWS.md#a3-android-aar绑定与确定性写入入口)。
- **E10 正文、共享 publisher 与恢复批准：** 新候选正文强制来自候选 `CHANGELOG.md` 恰好的一个版本节（`release-notes.py`），在 freeze、`release.yml` 解析后与 publisher 每次写入前校验，并在 draft/public 按 API 读回；`.github/RELEASE_NOTES.md` 不再读取。当前候选已含 **v0.1.68 非空节并通过提取预览**；若冻结前节缺失/重复/空白仍阻断。该正文提交改变候选 SHA，发布前须随最终候选冻结、重取同 SHA 证据/批准，不沿用旧 SHA 的批准。**只有 tagged recovery** 对历史 tag（登记 `v0.1.67`）可在自身 CHANGELOG 无版本节时，用 `scripts/ci/historical-release-notes/manifest.json` 绑定的公开正文回退（校验 version/tag、tag 剥离 SHA、`body_sha256`、公开来源）；新候选/未知 tag/错 SHA/摘要不符或候选模式冒用都拒绝。正常发布与 tagged recovery 共用 draft-first publisher；tagged recovery 要同一个 `release-approval` Environment 写出的**新** `release-recovery-approval/v<version>` 记录，绑定 tag、剥离 SHA、锁与 **`bundle_sha256`**，三步为 `release.yml dry_run=true` → `release-approval purpose=recovery` → dry_run=false。candidate 模式的共享 publisher 两次 evidence 检查带本次 kernel run/attempt（`RELEASE_RECOVERY_RUN/ATTEMPT`），tagged recovery 明确不带/拒绝该身份；旧 kernel 批准不改写也不得充当 recovery 授权。详见 [§3/A.4](../../docs/RELEASE-WINDOWS.md)。
- **E11 TestFlight 两来源与 durable receipt：** 正式 `source=release` 与独立 iOS-only `source=candidate` 均保留。非 `mode=verify` 先过无 secrets 的托管 `authorize`：验证来源（正式 `verify-release` 全合同/非空正文；候选字节/身份及最新 producer run）、`release-approval` 的 `apple-testflight.yml` scope 与 `client_plan` 平台版本、最新三 gate 证据，再读权威 receipt 账本。**权威是每个 build identity 一个 `refs/heads/jjb-tf-receipt/v1/<version>-<build_number>` commit 链**：每 snapshot 的 parent 是上一 commit，tree 有 `receipt.json`、message 为 JSON envelope；根 ref 原子 create-if-absent，之后只用 `force:false` fast-forward CAS，并发只有一个成功、其余重读重决策，不覆盖/不 force/不删除；校验完整 parent 链，最多 200，缺链/冲突/身份不符/篡改 fail closed。Actions `testflight-receipt-*` 仅是审计副本；**ASC 的 `import-asc` 也经同一 CAS 追加**，后续任一环境 prepare/fetch 读到 `processed`/`internal-testing` 就 skip；只有新 `build_number` 是新 identity/新分支。hosted 仅签名 Mac job 有 `contents:write`（仅 receipt store 用该 token），手动入口走同一链 prepare/finish，gh token 必须能读写这些分支。需要上传时先持久追加 `uploading` intent，上传后 finish 追加真实 `uploaded`/`upload-uncertain` 等结果；全部 done 就 skip 不占用 Mac。`preflight` 解锁钥匙串/签探针因此也需批准/最新证据；`mode=verify` 仅候选、无审批/secrets；upload 必须显式数字 `build_number`。`uploaded` 只表示 transport 接受，**不是 ASC processing/processed/internal-testing**；workflow 不做 ASC 查询，`asc.state=not-checked`，安全恢复只有真实 ASC readback（`import-asc`）或显式新 build number；既无 durable 账本也无有效旧 artifact 时无法证明从未上传，须 ASC 确认或新号。详见 [GitHub TF](../../docs/TESTFLIGHT-GITHUB.md)。
- **E08 固定候选、只读 pinned 审计与准备计划（本地候选，待源码签收）：** 正常首次 `release-prepare` 用 `dry_run=false, create_tag=false`，仍按依赖策略 resolve/check/apply/snapshot；只有 pin 实际变化且有写 `testing` 授权才提交并推送候选，commit 带成对 trailer `Release-Prepared-Candidate: v<version>` / `Release-Prepared-Lock: <release/source-lock.json blob id>`；无变化不造空提交，候选就是当前 `testing` HEAD。当前 `testing` HEAD 的版本与 lock blob 匹配该 trailer 时，无参重复 dispatch 自动进入只读 **pinned** 模式（即使传 `dry_run=false`）：不 resolve 后 apply/snapshot、不 build/vet、不 commit/push/tag，只核验固定 SHA 的 strict lock、已有 exact-SHA evidence 与只读 E04 coverage。没有 trailer 的旧候选或不在当前 HEAD 的候选必须显式 `candidate_sha=<40位小写>` 且 `dry_run=true`（从 `refs/heads/testing` 派发、为 `origin/testing` 祖先、detached HEAD 精确匹配）；它仍只做只读核验，不把旧 SHA 变成当前候选。pinned 的 upstream resolve/check 只写入 `upstream_observation`，不进入 apply/snapshot，不改固定 SHA/lock。计划在 run summary 与 `release-candidate-evidence` artifact 的 `release-prepare-plan.json`；`overall_state` 只有 `ready` / `pending-production` / `pending-verification` / `failed`（pending 可 exit 0 但不是 PASS，failed exit 1）：`ready` 仅表示 strict candidate validation、Verify/Release-contract 最新 exact-SHA evidence、strict pin coverage 均 passed，仍需 `native-macos` 与受保护批准，不能替代发布授权。正常 fresh 无变化且 `HEAD == origin/testing`、同 SHA Verify/Release-contract evidence 已 passed 时，可跳重复本地 `go build`/`go vet`/module-integrity；lock/ABI、strict coverage 与严格证据门照常，不回填 `release/pin-runs.json` 或旧绿。`create_tag=true` 仍 fail-closed，正式 tag 只由批准的 `kernel-release` publisher 创建。详见 [RELEASE-WINDOWS §1/§4/A.8](../../docs/RELEASE-WINDOWS.md)。
- **尚未具备的能力（不要冒充）：** E03 的跨 dispatch/跨产品 producer 产物复用仍未实现；normal `kernel-release` 仍实际运行各产品 producer（E09 只复用 exact-SHA Verify/contract）。E08 只固定 `release-prepare` 候选、让重复准备只读并复用准备阶段 exact-SHA evidence，不是复用发布产物、不替代后续 native-macos/审批。E08 仅有本地 fixture/静态/workflow 结构验证，未真实 dispatch；真机、物理 TUN、真实 TestFlight 处理/测试组仍未验证。当前代码是待源码签收的本地候选，不是发布授权或上线声明。

## v0.1.67 发布事实（Release facts）—— QUIC 接收流生命周期、SFA 应用内更新、SFA 订阅代理专项修复

按 `REFRESH.md` §43.3 记录。代码变化与未覆盖见 [`releases/v0.1.67.md`](../releases/v0.1.67.md)。**Satelite 严格排除**（用户与 Codex 裁定），本版不适用 Satelite tag/客户端/versionCode/双 ABI。

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.67`（annotated tag object `2e46bfe5dd7a9ebdce283ce511e588951111d6f8`）→ `da0687ff6ce7c7f8354a716b40de57b593930471` |
| 附件（11 项） | 4 个 sing-box tarball（linux-amd64、macos-arm64、windows-amd64、android-arm64）、`jiejie-libbox-apple-0.1.67.tar.gz`、`jiejie-ios-selfsign-unsigned-0.1.67.ipa`、`Jiejiebox-v0.1.67-windows-x64.exe`、`JiejieBox-0.1.67-arm64-v8a.apk`、`JiejieBox-0.1.67-x86_64.apk`、`JiejieBox-version-metadata.json`、`SHA256SUMS`；无 DMG，无 Satelite 资产。`published_at=2026-12-21T20:57:55Z`，`isDraft=false`、`isPrerelease=false` |
| SHA256SUMS | 存在（1035 B；Actions 已校验资产） |
| 正文 | GitHub Release 正文已写入 `CHANGELOG.md` v0.1.67 同源内容 1580 chars，回读非空；`CHANGELOG.md` commit `48d4e8da30ce4a0da48d2f88d4f7229de1c12f8d` |
| Satelite | **严格排除**（`client_plan.satelite=excluded`；未施工/未发布） |
| 审批 | `release-approval/v0.1.67` annotated object `f3b015b215d6ddb7099a8d4afaeab5c7702a2b55` → `da0687f`；Release approval run `50889087443` success；review_source `JJB-POST066-20261221 review:4 e931c12f…`；lead 按用户授权自批 Environment `29384319897` |
| 内核运行 | `Kernel release` `50889276403` **attempt 2 success**（attempt1 唯一失败 macos/macos-arm64 的 wireguard timing flake；仅 failed-job rerun 后 stage/publish success）；同候选 Verify `50872787256`、Release contract verification `50872787066`、native-macos `50883214673` attempt2、Android libbox binding `50872787242`、Android Core ARM64 `50872787055`、Upstream merge guard `50872787232` 均 success；release-prepare `50872827635` success |
| Android/AAR | producer 源 `87c0adf72325f7f88b0327fcdd4edbe0a9685582`；ARM64 `50868275739`、x86_64 `50868282406`；Android main `812936616844cca9c2a333e701a8600bedb52ba3`（0.1.67 / 755）；`android-libbox-binding.py verify` 全链 PASS（source_digest 6892455e…、digest 68ff1b7a…、lock_sha256 247fe11a…） |
| Apple | clients/apple `aaa52c0f6103f4e4ac01a84795fc414d2d877ed8`；Libbox 与 unsigned IPA 由本次 Kernel release Apple 作业产出并公开 |
| TestFlight | preflight `50897836811` success（`signing capability: PASS`）；upload `50898033074` **completed success**，platform both，kernel_tag `v0.1.67`，build `202612212102`，iOS uploaded `2026-12-21T21:09:11Z`、macOS uploaded `2026-12-21T21:15:55Z`。按 §16.1 **仅上传层 IMPLEMENTED-VERIFIED**；**ASC 处理完成与内部测试组可用性未回读**（已上传，处理中） |
| 指纹/锁 | `v0.1.67^{}:release/source-lock.json` 13 Go modules + 3 clients + nested；quic-go `0614fe229ad0446e237a7f1a8e472ad844f82f3a`、Android `812936616844…`、Apple `aaa52c0f6103…`、Desktop `15ba7327a661…`；lock 文件 sha256 f060f1c39088e0dc810a484dc02efb853028fbc39d0ca2dce618827a72f332d5；`git rev-list --count v0.1.66..v0.1.67` = 15，diff 39 files / +1349 −155 |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.67' 'refs/tags/v0.1.67^{}'`；`gh release view v0.1.67 --json assets,publishedAt,isDraft,isPrerelease,body`；`gh run view 50889276403 --json status,conclusion,attempt,jobs`；`gh run view 50898033074 --json status,conclusion` |
| 覆盖 | 版本页 `FILLED`（本版三线范围）：已含最终 Android 消费验证（S 反射/动态端口/HTTPS/换代、U 公开 APK 安装与更新/取消/重试）；未全模块重审。真实 Root/Shizuku、物理设备、TUN、ASC 处理等环境差额见[版本页 §3](../releases/v0.1.67.md)与交接 `docs/releases/RELEASE-0.1.67-HANDOFF.md` |

## v0.1.66 发布事实（Release facts）—— P3-TUN 全链深度修复与全端发布

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。
代码变化、兼容性与依赖见 [`releases/v0.1.66.md`](../releases/v0.1.66.md)、报告 02–09 与对应模块。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.66`（annotated tag object `fced0a9816ad40e7441543ff93926f5421da440b`）→ `1d022440784ca5c19917b4c08907950f2a0dd052`；直接父 `519a0501554845282e055091fcd280a8547a9f77` |
| 附件（11 项） | `jiejie-sing-box-linux-amd64-v0.1.66.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.66.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.66.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.66.tar.gz`、`jiejie-libbox-apple-0.1.66.tar.gz`、`jiejie-ios-selfsign-unsigned-0.1.66.ipa`、`Jiejiebox-v0.1.66-windows-x64.exe`、`JiejieBox-0.1.66-arm64-v8a.apk`、`JiejieBox-0.1.66-x86_64.apk`、`JiejieBox-version-metadata.json`、`SHA256SUMS`。**无 DMG**；`SHA256SUMS` 1,035 B（sha256 `e5fc9d565959827cdfc216e03af18e388f0d278ffaf72dd7b92b423d0a3f841d`）；Release `published_at=2026-12-21T11:14:32Z`，`isDraft=false`、`isPrerelease=false` |
| 正文 | 发布时 GitHub Release 正文为空（0 字符）；本知识提交整理 `CHANGELOG.md` v0.1.66 与根目录 `RELEASE-NOTES-v0.1.66.md`，供发布执行人回填 Release 正文；**正文回填尚未发生**，不写“已同文” |
| 发布审批 | `release-approval/v0.1.66` 由 Release approval run `50782033323` success 生成（旧 3dff approval tag 已删除/替换），指向 `1d022440…`；`final:10 2f0db665` 为 `WHOLE_TASK_APPROVED`（之前 63841103 退回五组已整改：分母、Dashboard、r1–r23 KB、F10、Q05） |
| 运行 | `Kernel release` run **50782264159** on 1d022 completed success（stage/publish success）；最终 1d022 主 CI：`Verify` 50772433606、`Android libbox binding` 50772433688、`macOS native UoT contract` 50772492382、`Maintenance ledger` 50772499145、`Release contract` 50772433623、`Upstream merge guard` 50772433518、`Android Core ARM64` 50772433661 均 success；pin-runs PASS 唯一覆盖 run 50770994041 at 3f322 同锁 `3b43c2d1eb3c`；Release approval `50782033323` success |
| 产品 gates | final 1d022：Desktop Windows build audit `50772446156`（unsigned-build/signed-test/install-lifecycle success，生成 128 MB NSIS 安装器并 PE 审计）；Windows desktop runtime `50775887226`/`50775938189`（service/secure-install/lifecycle/drivers/coexistence smoke success）；同 SHA Apple client `50778425650`（libbox/ios/ios-selfsign/macos）、macOS arm64 `50778431939` success。e17 同源 Apple `50766592820`/`50766599091` 只作历史；1d022 18:16 后新 dispatch 的其它 runs 不计入成功证据 |
| AAR/Android | producer `16035a53`，client `3bf73ae12466963ee3ece59fcaada5ac5781171b`（VERSION_NAME 0.1.66 / VERSION_CODE 754）；ARM64 run `50736503244`（main `7ba1c776…` 32,147,817 B / legacy `5bf82f61…` 27,557,636 B），x86_64 run `50736508155`（main `0f8e97a9…` 34,433,569 B / legacy `ac6e844b…` 29,664,625 B）；`lock_sha256=85a18761…`；`build_inputs` source_digest `db92af57…`（2931）、full `e74835e1…`（2932）；binding SHA256 `a356ff0f14c6ecf00629911322d69539ccd2e614a12e4c64ea33225b6a0ed235` 不变；ARM64 binding verify / x86 ABI 0 problems,0 notes |
| 指纹/锁 | `release/source-lock.json` SHA256 `4fc74ac16b913ec9b3122d79ab724a9df43e4b292bca3b87aae5de1d2a539263`；lock digest `3b43c2d1eb3c`；clients Apple `aaa52c0f6103`、Android `3bf73ae1…`、Desktop `15ba7327a661`、nested dashboard `1822cfc4f591…`；13 Go pin（sing-quic `e70ba9003b00`；Cronet root/all `86ab484d435f`）；`release/dependencies.json` SHA256 `cecd0e63…`；pin-runs SHA256 `dc7804d0…` |
| Satelite | tag `v0.1.66`（annotated object `6b87cffcba792963e0276502000a5c9c9ba5ccad`）→ 客户端 `67c3b9eebd68440786d213901420d86b13a48c14`；`app_version=0.1.66`、`app_version_code=78`、`app_commit=67c3b9ee…`、`core_commit=1d022440784c…`、`core_version_string=0.1.66`、`signature_state=signed-by-user`；`Release APK` run **50788976756** success（tag push）；公开 Release 5 项附件（arm64/x86_64 signed APK、`SHA256SUMS.txt`、`build-info.json`、`apksigner-verify.txt`），`published_at=2026-12-21T11:39:02Z`，非 draft/非 prerelease。APK sha256：arm64 `6352cf11…`、x86_64 `eb6bafa3…`；`SHA256SUMS.txt` `e509dca6…` |
| TestFlight | preflight run **50790918802** success；upload run **50791347628** completed/success；iOS 与 macOS 均上传成功，marketing version `0.1.66`、build **`202612211133`**；iOS upload=SFI `2026-12-21T11:41:25Z`、macOS upload=SFM `2026-12-21T11:48:11Z`。日志：Upload succeeded、signed archive verified。按 §16.1 **仅上传层 IMPLEMENTED-VERIFIED**；**Apple-side processing 与 TestFlight 内部测试组可用性未确认** |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.66' 'refs/tags/v0.1.66^{}'`；`gh release view v0.1.66 --json assets,publishedAt,isDraft,isPrerelease,body`；`gh run view 50782264159 --json status,conclusion,headSha,createdAt,updatedAt`；本页回读 GitHub API：11 assets、publishedAt 2026-12-21T11:14:32Z、body length 0 |

- **代码范围**：`v0.1.65^{}..v0.1.66^{}` = 761 commits（first-parent 399、merge 26），1142 files / +70867 −54891；`CODE` 不含上游合并以外的额外重写。重点：逐数据报目的地授权/FakeIP ownership、MASQUE、Mieru 旧 UDP 默认禁用、协议/依赖栈修复、TUN/生命周期、Cronet Go-only、客户端 0.1.66 迁移/绑定、发布门禁修复。
- **发布阻断→整改历史**：SFA 版本 0.1.65/753 与 kernel 0.1.66 不一致（旧 kernel-release 50748031571 取消）→Android 0.1.66/754；Apple 旧 c36 per-protocol VPN API skew →统一 VPN endpoint API aaa52c0f 与 macOS gate scripts；Desktop NSIS cross-spawn 引号错位/未生成安装包却标成功 → Desktop 15ba7327 直接 makensis + 传播 exit code；`git describe` 被审批 tag 干扰 →519a050155 只匹配正式版本 tag 并测试。最终 1d022 全 CI 及产品 gates、final:10 签收后发布成功。
- **测试/证据**：三类提前源码审（de85f1c7/12fa1d34/79ebbed8）与后续整改审核链（含 63841103 退回、多项最终复核）仅覆盖所列源码范围；r1–r23 早期研究/修复矩阵见报告 09（知识回填，不重跑验证）。F10 QUICHE fake-clock 为 scoped PASS（new 28/28、old 26/26；完整 GN/GTEST/Chromium 未跑、Windows Cronet 未重编、DF04 timing INCONCLUSIVE）。设备、物理网卡/TUN、移动/切换、外网/官方服务端全矩阵、长期/压力未验。
- **下游**：Satelite v0.1.66 已公开发布并回读（见上）；TestFlight preflight `50790918802` / upload `50791347628` success（iOS+macOS，build 202612211133）已回读，仅上传层；Apple-side processing 与内部测试组可用性未确认。版本页覆盖状态 `FILLED`（范围与缺口见其 §7）。
- **版本页/更新日志**：正式 [`releases/v0.1.66.md`](../releases/v0.1.66.md)、`CHANGELOG.md` v0.1.66 节与 `RELEASE-NOTES-v0.1.66.md` 已在本知识分支写入；GitHub Release 正文回填尚待发布执行人。旧版本发布事实不改。

## v0.1.65 发布事实（Release facts）—— iPhone 自签配置导入与 Hako UI 审计修复

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。
代码变化概述见 [`releases/v0.1.65.md`](../releases/v0.1.65.md)。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.65`（annotated `7e1732791e8f7c649a5fbb6aeba5f8e4640b9856`）→ `569dcc2f187355c4b4672907f7267d04d65b7020` |
| 附件（11 项） | `jiejie-sing-box-linux-amd64-v0.1.65.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.65.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.65.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.65.tar.gz`、`jiejie-libbox-apple-0.1.65.tar.gz`、`jiejie-ios-selfsign-unsigned-0.1.65.ipa`、`Jiejiebox-v0.1.65-windows-x64.exe`、`JiejieBox-0.1.65-arm64-v8a.apk`、`JiejieBox-0.1.65-x86_64.apk`、`JiejieBox-version-metadata.json`、`SHA256SUMS`。**无 DMG**；`SHA256SUMS` 1,035 B；`published_at=2026-12-16T19:08:19Z` |
| 正文 | 先由 Codex 按完成任务范围知识库起草；用户随后重写更新日志并同步写入 `CHANGELOG.md` 与公开 Release 正文（UTC 日期 2026-12-16，4 仓 38 个新增提交口径，正文 1,797 字符，非空已回读，两份同文）；旧日志与旧版本页未动，本窗口不再改动更新日志 |
| 发布审批 | `release-approval/v0.1.65`（annotated object `3551c9ddb460e8acc253478667cc5a3267c287c4`）→ 候选 `569dcc2f187355c4b4672907f7267d04d65b7020`；`source_lock_blob=68e988cb8c99715496077ea8b2c273eee849ac8f`；`verdict=pass`；reviewer `Piggy-Cat-bit-shadow`；review_source 记录 Codex `IOS-FI-20261216-06` 通过（turn `01a28016-9cb5-7cf2-8f1e-74dfb2a63f18`）与用户明确批准在 `IOS-FI-01`/`IOS-FI-04` 保持 `NEEDS_DEVICE` 边界下发布；证据：`verify.yml` `49861490304`、`release-contract-verify.yml` `49861490239`、`native-macos.yml` `49861545057`，均 `head_sha=569dcc2f` success |
| 运行 | 内核 `Kernel release` `49871963508` **attempt 2 success**（attempt 1 中 `verify/verify` 的 `TestLowGOMAXPROCSChurnCompletes` 与 `macos/macos-arm64` 的 `TestNATFirstDatagramFollowsTheAdmissionVerdict` 两个 Go 时序失败，仅对失败 job 重跑后通过；stage/publish success）；`Release preparation` `49853511414` success（冻结 `e857183c41ddf43791599f697e574835a64fc2c0`）；`Release approval` `49871543365` success；`Android libbox binding` `49860025571`（d2f7b2673b）与 `49861490158`（569dcc2f）、`Android Core ARM64` `49861490440`、`Upstream merge guard` `49861490303` 均 success；pin-runs 覆盖运行 `49860025794`（Maintenance）、`49860025686`、`49860026019`、`49860025726`、`49860025571`；Satelite `Release APK` `49880813613` success；TestFlight preflight `49880830645`、upload `49881149445` success |
| AAR | 双 ABI 来自 producer 树 `e857183c41ddf43791599f697e574835a64fc2c0`：ARM64 run `49855689375`（main `618ed0de` / 31,839,245 B、legacy `20b0f88d` / 27,256,164 B）、x86_64 run `49855699262`（main `c8549150` / 34,046,325 B、legacy `32a893e8` / 29,356,173 B）；客户端 `clients/android@f58052134250a1d95ccdaf68be17254bf37f0083` 的锁记录 0.1.65/753 与同组 run/摘要；binding `build_inputs` 源码 `b462ab452c8e`（2897 文件）、含 NDK 复合 `28507353b1b0`（2898 文件）；`rebind` 从树派生并与生产者记录一致 |
| 输入指纹 | `release/android-libbox-binding.json` 的 `consumer.lock_sha256=da8742b6cc7d1bf40fea6c931b3095f9c7e8cf27b0cc16d4b3c09b762fbf93d7`；`build_inputs.source_digest=b462ab452c8e1511fd8be321159aec3fa3488e5877a3a7d406e6d78c8a4d6da0`、`digest=28507353b1b0033da2bc68c0fde8106d33d86d7c37984634edb446c1e5441775` |
| Satelite | tag `v0.1.65`（annotated `388ce436e2ac382dcb268fd1eaef36a2ca77f580`）→ 客户端 `80cf7deb18069ceb3b9f785e15e6a79e443c792f`；`app_version=0.1.65`、`app_version_code=77`、`core_commit=569dcc2f187355c4b4672907f7267d04d65b7020`、`signature_state=signed-by-user`；公开 Release 5 项附件（arm64/x86_64 签名 APK、`SHA256SUMS.txt`、`build-info.json`、`apksigner-verify.txt`），`published_at=2026-12-16T19:26:30Z` |
| TestFlight | preflight `49880830645` success（`signing capability: PASS`，Apple Development identities 1、profiles 26）；upload `49881149445` success（`kernel_tag=v0.1.65`、`confirm_tag=v0.1.65`、`platform=both`、`mode=upload`）；构建号 `202612161912`（iOS 与 macOS 同一 App Store Connect 上传记录），iOS 上传完成 `2026-12-16T19:18:33Z`、macOS `2026-12-16T19:25:16Z`。按 §16.1 仅上传层记 `IMPLEMENTED-VERIFIED`；App Store Connect 处理完成与内部测试组可用**未回读** |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.65' 'refs/tags/v0.1.65^{}'`；`gh release view v0.1.65 --json assets,publishedAt,body`；`git cat-file -p refs/tags/release-approval/v0.1.65`；Satelite `gh release view v0.1.65 -R Piggy-Cat-bit-shadow/satelite-one --json assets` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion,headSha` |

- **代码范围**：`v0.1.64^{}` 到 tag 树的 26 个提交（第一父链 26、合并 0），25 文件 / +1072 −73；无上游合并，`CONTENT-COMPLETE=NO` 168 行口径不变；无新增/删除配置字段或默认值，10 个 Go 依赖 pin 与 v0.1.64 相同；Apple pin 从 `b341b088` 前移到 `7931887`（自签导入、Hako 接线/审计、三轮 Codex 复审修复与知识订正），Android pin 从 `368b6510` 前移到 `f580521`（0.1.65/753，仅发布锁与版本，无运行时代码变化），Desktop/dashboard 未动；Satelite 另 1 个发布提交（`80cf7deb`，0.1.65/77）。
- **本版机制变化**：iPhone Hako 文件导入改副本模式 + App 自有暂存/安全读取；Hako UI 接线与状态修复；三轮复审补齐测速连接代次、展开操作身份/确认回退、暂存退出/保存/换选清理；版本知识页与 AAR 锁更新。设备证据缺口见版本页 §7，用户已明确批准按 `NEEDS_DEVICE` 边界发布。
- **测试/证据**：最终候选 `Verify` `49861490304` attempt 2（首轮 race HTTP/3 用例时序失败后重试）、`Release contract` `49861490239`、`native-macos` `49861545057`、`Android libbox binding` `49861490158` 均 success；Apple final builds `49848109705`/`49848118604`（71 tests/5 skipped/0 failures，GroupActionStateTests 5/5，staging 7 checks）；公开自签 IPA `verify-selfsign-ipa.py` PASS。`Kernel release` attempt 1 的两个 Go 时序失败未改源码，仅在原运行重试失败 job 后通过。真机项 `IOS-FI-01`/`IOS-FI-04` 仍为 `NEEDS_DEVICE`；ASC 处理/测试组未回读。

## v0.1.64 发布事实（Release facts）—— HTTP 回退关闭、libbox 监听生命周期与 TUN DNS / auto-redirect 诊断

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。
代码变化概述见 [`releases/v0.1.64.md`](../releases/v0.1.64.md)。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.64`（annotated `5dd9ee14f96f76eb8e5b4048942338ca01554a26`）→ `5f545dc7f06db0684d2637cfcd7c65edf7976d73` |
| 附件（11 项） | `jiejie-sing-box-linux-amd64-v0.1.64.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.64.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.64.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.64.tar.gz`、`jiejie-libbox-apple-0.1.64.tar.gz`、`jiejie-ios-selfsign-unsigned-0.1.64.ipa`、`Jiejiebox-v0.1.64-windows-x64.exe`、`JiejieBox-0.1.64-arm64-v8a.apk`、`JiejieBox-0.1.64-x86_64.apk`、`JiejieBox-version-metadata.json`、`SHA256SUMS`。**无 DMG**；`SHA256SUMS` 1,035 B；`published_at=2026-12-16T11:30:25Z` |
| 正文 | 由用户委派 GPT 撰写并回填公开 Release/CHANGELOG（非空已回读）；本知识库不复制、不改写该对外文案 |
| 发布审批 | `release-approval/v0.1.64`（annotated object `ced78813d1cd7952be8b32c1785a74644ae52394`）→ 候选 `5f545dc7f06db0684d2637cfcd7c65edf7976d73`；证据：`verify.yml` `49777628103`、`release-contract-verify.yml` `49777634591`、`native-macos.yml` `49777641006`，均 `head_sha=5f545dc7f` success |
| 运行 | 内核 `49782524991`（`Kernel release`，success；`freeze`/`stage`/`publish` 全绿）；`Verify` `49777628103`、`Release contract verification` `49777634591`、`native-macos` `49777641006`、`Release preparation` `49777648297`、`Release approval` `49781885747` 均 success 且 `head_sha=5f545dc7f`；Android libbox binding `49773145816`、Android Core ARM64 `49773145643`、Upstream merge guard `49773145690` 在 `4c7a83abc` success；Maintenance ledger `49772359984` 在 `6380c92ee` success（同一 pin 集）；Satelite `Release APK` `49787269649` success；TestFlight preflight `49787678249`、upload `49787870236` success |
| AAR | 双 ABI 来自 producer 树 `c08c451f1f6ca11d3ffc6d1ac6f5cf6cc80b86c1`：ARM64 run `49770170442`（main `7ee2fedb` / 31,839,249 B、legacy `5e7456ad` / 27,256,165 B）、x86_64 run `49770178172`（main `9fc846f4` / 34,046,324 B、legacy `2d26294f` / 29,356,171 B）；客户端 `clients/android@368b651032445216d7258f48e69d2cd132d9882a` 的锁记录同一组 run、0.1.64/752 与摘要；binding `build_inputs` 源码 `5438b67d4371`、含 NDK `021507c162f5` |
| 输入指纹 | `release/android-libbox-binding.json` 的 `build_inputs`：源码 `5438b67d4371`、含客户端 NDK 的复合 `021507c162f5`；`rebind` 从树派生，与生产者记录一致 |
| Satelite | tag `v0.1.64`（annotated `3e0bfa69ae68f556f86958689dbe43d52d1f4620`）→ 客户端 `a27e4cb09d84c4781fb4d5beba4ddb4bf5b97cb1`；`app_version=0.1.64`、`app_version_code=76`、`core_commit=5f545dc7f06db0684d2637cfcd7c65edf7976d73`、`signature_state=signed-by-user`；Release 5 项附件（arm64/x86_64 APK、SHA256SUMS.txt、build-info.json、apksigner-verify.txt），`published_at=2026-12-16T11:51:33Z` |
| TestFlight | preflight `49787678249` success；upload `49787870236` success（`kernel_tag=v0.1.64`、`confirm_tag=v0.1.64`、`platform=both`、`mode=upload`）；构建号 `202612161141`（iOS 与 macOS 同一记录）。按 §16.1 仅上传层记 `IMPLEMENTED-VERIFIED`；App Store Connect 处理完成与内部测试组可用**未回读** |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.64' 'refs/tags/v0.1.64^{}'`；`gh release view v0.1.64 --json assets,publishedAt,body`；`git cat-file -p refs/tags/release-approval/v0.1.64`；`gh run view <id> --json jobs,conclusion,headSha` |

- **代码范围**：`v0.1.63^{}` 到 tag 树的 35 个提交（第一父链 35、合并 0），52 文件 / +3858 −771；无上游合并，`CONTENT-COMPLETE=NO` 168 行口径不变；无新增 / 删除配置字段或默认值，10 个 Go 依赖 pin 与 v0.1.63 相同；Apple pin 从 `a813014` 前移到 `b341b088`（仅 `HakoHomeView.swift`），Android pin 从 `5f5ffb3` 前移到 `368b651`（监听器 identity 注册 + 0.1.64/752 AAR 锁），Desktop/dashboard 未动。
- **本版机制变化**：HTTP/2 fallback 关闭闸门/非阻塞 Close/拨号器闸门/`closeOnceRequestBody` 恰好一次释放，H3→H2 choke 点释放未读 body；libbox 默认接口监听器 closed fence、`InterfaceUpdateListener.Identity()` 跨 FFI 稳定注册、一次性生命周期；TUN DNS server address 不再依赖 `auto_route`；desktop standalone 清理按 connecting lease；MASQUE user-aware writer 优先于匿名 waiter；`auto_redirect` 只增加诊断日志，override 合同未变；route-set descriptor 为纯测试（未改 ABI/生产）。
- **测试/证据**：本地 httpclient 全包+race、transport/masque、protocol/tun、experimental/libbox 全包+定向 race、无 `with_quic` 构建、Android `compileOtherDebugKotlin` / `InterfaceListenerRegistryTest` / `verifyLibboxProvenance` 全 PASS；Apple pin 编译/ABI run `49770283469`（macOS + iOS unsigned，ABI probe，单测未跑）success；真机 Apple split-route/native-TUN、Android VPNService/Doze、桌面/USBIP、MASQUE 互通、HTTP 真实网络并发关闭均未验证。独立复核 `verify-r156-batch` 对 R156 代码通过，保留 GetBody 失败路径与 H3 race×H2→H1 既有 body 残余。

## v0.1.63 发布事实（Release facts）—— sing-ffi 迁移、值类型/连接查询与全平台客户端

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。
代码变化概述见 [`releases/v0.1.63.md`](../releases/v0.1.63.md)。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.63`（annotated tag `ba41142171b7641970f71828f31ad49aec2c7490`）→ `ef649d2e35351f9ab9c9df2f4b3eade875fa3431` |
| 附件（11 项） | `jiejie-sing-box-linux-amd64-v0.1.63.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.63.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.63.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.63.tar.gz`、`jiejie-libbox-apple-0.1.63.tar.gz`、`jiejie-ios-selfsign-unsigned-0.1.63.ipa`、`Jiejiebox-v0.1.63-windows-x64.exe`、`JiejieBox-0.1.63-arm64-v8a.apk`、`JiejieBox-0.1.63-x86_64.apk`、`JiejieBox-version-metadata.json`、`SHA256SUMS`。**无 DMG**（macOS GUI 仍在公开合同之外；本版 `client-apple` 的 macOS 无签名 DMG 构建已经 CI 验证） |
| 正文 | 按 0.1.61 起的约定写**字面值「略」**，回读非空；tag、`SHA256SUMS`、签名与消费锁未移动 |
| 发布审批 | `release-approval/v0.1.63`（annotated object `f6865806585b1c45bc2e4529468f4aa694d5c486`）→ 候选 `ef649d2e3`；`review_source=owner explicit authorization 2026-12-16 via DSH: '能先申请发布吗，我把版本号给你批了，我要睡觉了'; final candidate includes sing-ffi migration, Apple macOS/iOS build validation, Apple unit suites, and the artifact-verifier SIGPIPE fix`；证据三条：`verify.yml` `49623178398`、`release-contract-verify.yml` `49623178584`、`native-macos.yml` `49623200244`，均 `head_sha=ef649d2e3` success |
| 运行 | 内核 `49630299194` success（freeze/verify/contract/linux/windows/desktop/macos/apple/sfa/android/stage/publish 全 success；Apple libbox、ios、ios-selfsign 与 macos 由自托管 Mac 完成）；首次编排 `49627464471` 在 macOS runner selector 时自托管 Mac 暂时 offline，Apple 作业进入 hosted 队列，未写 tag/Release 即取消后用在线 runner 重跑成功。`Verify` `49623178398`、`Release contract verification` `49623178584`、`native-macos` `49623200244`、`Release preparation` `49623216881`、`Android libbox binding` `49623178304`、`Upstream merge guard` `49623178532`、`Android Core ARM64` `49623178354` 均 success 且 `head_sha=ef649d2e3` |
| AAR | 双 ABI 来自同一 producer 树 `22fc9ae3f`：ARM64 run `49602896318`（main `ddb40f4f` / 31,796,900 B、legacy `629d004c` / 27,250,668 B）、x86_64 run `49602916443`（main `61f57e88` / 34,033,069 B、legacy `8a9c24fb` / 29,384,293 B）；客户端 `clients/android@5f5ffb3` 的锁记录同一组 run 与摘要 |
| 输入指纹 | 源码 `fd0c223878a4`（2897 文件）、含客户端 NDK 的复合 `7017b4a16c2d`（2898 文件）；`rebind` 从树派生，与生产者记录一致 |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.63' 'refs/tags/v0.1.63^{}'`；`gh release view v0.1.63 --json assets,publishedAt,body`；`git cat-file -p refs/tags/release-approval/v0.1.63`；Satelite `gh release view v0.1.63 -R Piggy-Cat-bit-shadow/satelite-one --json assets` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion,headSha` |

- **迁移**：内核 libbox 与 Android/Apple/Satelite 客户端从 gomobile/gobind 切到 `sing-ffi`（value types、Get/Query/Events、批量连接事件、async LocalDNS、TunOptions loopback、JudgeFlow fd、配置恢复）；AAR 输入变化后双 ABI 重建并重绑定；客户端版本 Android `0.1.63/751`、Apple `a813014`、Satelite `0.1.63/75`。旧 gomobile 生成绑定的调用方必须随客户端升级。
- **发布前修掉的真实阻断**：`build_libbox` 直接构建/运行 pinned `sing-ffi` 以让 Apple runtime-overlay go shim 生效；support static-library xcframework 的 overlay 标记校验；Windows 工具名后缀；Apple fork Hako Swift/Perception 编译、HakoSubscriptionUsage 测试依赖、SFI `@Perception.Bindable`、`xcodebuild -skipMacroValidation` 与错误诊断；IPA 验证脚本大目录 SIGPIPE 误报；`oomprofile` 差分测试 GC 周期抖动；Android AAR 双 ABI 重建绑定与 pin-runs 覆盖。
- **Satelite（已回读）**：tag `v0.1.63`（annotated object `0cb547f5b441067069a9ffae80a19b3c9105b8b9`）→ 客户端提交 `f316f164af87b26b6a8cfd337fd4b9f9a5a555bf`；`Release APK` `49636063993` success；`published_at=2026-12-15T20:27:55Z`，5 项附件（两个签名 APK、`SHA256SUMS.txt`、`build-info.json`、`apksigner-verify.txt`）；versionCode 75、versionName 0.1.63、coreCommit `ef649d2e3…`、`signature_state=signed-by-user`。
- **TestFlight（仅上传层已回读）**：preflight `49636128815` success；upload `49637140751` success（`kernel_tag=v0.1.63`、`confirm_tag=v0.1.63`、`platform=both`、构建号 `202612152016`）。按 §16.1 只把**上传这一层**记为 `IMPLEMENTED-VERIFIED`；**App Store Connect 处理完成与内部测试组可用未回读**，留在 `Known limitations`。
- **公开 Release 正文与消费锁**：v0.1.63 tag/11 项附件/正文「略」、Android 客户端锁与 Satelite 0.1.63 均保持已发布状态；后续文档提交不移动它们。

## v0.1.62 发布事实（Release facts）—— 上游真实合并、Vision ABI 修复、Android 0.1.62 绑定与 11 项附件

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。
代码变化概述见 [`releases/v0.1.62.md`](../releases/v0.1.62.md)。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.62`（annotated tag `b5ac6ad9f3e324a4691747b6dfafc7a7ca6dee89`）→ `5bed62ead7b067c2683f6426fbac159eb0879689` |
| 附件（11 项） | `jiejie-sing-box-linux-amd64-v0.1.62.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.62.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.62.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.62.tar.gz`、`jiejie-libbox-apple-0.1.62.tar.gz`、`jiejie-ios-selfsign-unsigned-0.1.62.ipa`、`Jiejiebox-v0.1.62-windows-x64.exe`、`JiejieBox-0.1.62-arm64-v8a.apk`、`JiejieBox-0.1.62-x86_64.apk`、`JiejieBox-version-metadata.json`、`SHA256SUMS`。**无 DMG**（macOS GUI 仍在公开合同之外） |
| 正文 | 按 0.1.61 起的约定写**字面值「略」**，回读非空；tag、`SHA256SUMS`、签名与消费锁未移动 |
| 发布审批 | `release-approval/v0.1.62`（annotated object `f7b750f9be37f5083361fa216931af8e90579f95`）→ 候选 `5bed62ead`；`review_source=owner explicit authorization 2026-12-15 via DSH; DSH auditgaps-20261215 REPORT; R151 pending; final candidate includes Vision sing-vmess ABI fix and rebuilt 0.1.62 AAR producers`；证据三条：`verify.yml` `49457654368`、`release-contract-verify.yml` `49457654485`、`native-macos.yml` `49457686326`，均 `head_sha=5bed62ead` success |
| 运行 | 内核 `49460511656` success（2026-12-15T04:07:37Z–04:28:06Z；freeze/verify/contract/linux/windows/desktop/macos/apple/sfa/android/stage/publish 全 success；ARM64 使用冻结生产者，构建 job skipped）；`Verify` `49457654368`、`Release contract verification` `49457654485`、`native-macos` `49457686326`、`Maintenance ledger` `49457681283`、`Android libbox binding` `49457654437`、`Android Core ARM64` `49457654434`、`Upstream merge guard` `49457654541` 均 success 且 `head_sha=5bed62ead` |
| AAR | 双 ABI 来自同一冻结树 `3a2032778`：ARM64 run `49454810365`（main `320a3743` / 32,693,847 B、legacy `2413b542` / 27,432,245 B）、x86_64 run `49454816059`（main `35680944` / 34,920,053 B、legacy `67a2e71d` / 29,513,382 B）；客户端 `clients/android@1a88b668b` 的锁记录同一组 run 与摘要 |
| 输入指纹 | 源码 `61b91ad5`（2888 文件）、含客户端 NDK 的复合 `6bac57d3`（2889 文件）；`rebind` 从树派生，与生产者记录一致 |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.62' 'refs/tags/v0.1.62^{}'`；`gh release view v0.1.62 --json assets,publishedAt,body`；`git cat-file -p refs/tags/release-approval/v0.1.62`；Satelite `gh api repos/Piggy-Cat-bit-shadow/satelite-one/releases/tags/v0.1.62` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion,headSha` |

- **上游与历史**：内核真实两父合并 `0117f784d19df9cc7e0358c90f2ed692139e0bee`（第一父 `91c458ca5`，第二父 `d1abdf6e6d`），`testing..upstream` 为 0；`CONTENT-COMPLETE=NO`（70 UNVERIFIED / 30 RE-LANDED-PARTIAL / 21 DEFERRED-PIN-CHAIN / 1 FORK-KEPT / 0 LOST），159 表与 168 行账本已按完整 SHA 对账。
- **发布前修掉的真实缺陷**：PR precheck/landing 的 `git commit-tree` 身份与冻结上游对象获取、push 事件误跑 landing prepare、KNOWLEDGE/BASELINE pin 表、ABI 验证 pin、pin-runs 覆盖链、Android 客户端 0.1.62/750 版本对齐，以及 macOS 构建暴露的 Vision/sing-vmess ABI 变化（`tlsRegistry` callback 的 `reflectPointer uintptr→unsafe.Pointer`、Vision 改 `unsafe.Add`）。
- **Satelite（已回读）**：tag `v0.1.62` → 客户端提交 `ba77b9192bdac4287ca248140492e6f7bc5a57ca`；`Release APK` `49463391571` success；`published_at=2026-12-15T04:55:03Z`，5 项附件（两个签名 APK、`SHA256SUMS.txt`、`build-info.json`、`apksigner-verify.txt`）；versionCode 74、versionName 0.1.62、coreCommit `5bed62ead…`。
- **TestFlight（仅上传层已回读）**：preflight `49463308788` success；upload `49463412312` success（`kernel_tag=v0.1.62`、`platform=both`、`mode=upload`）。按 §16.1 只把**上传这一层**记为 `IMPLEMENTED-VERIFIED`；**App Store Connect 处理完成与内部测试组可用未回读**，留在 `Known limitations`。
- **公开 Release 正文与消费锁**：v0.1.62 tag/11 项附件/正文「略」、Android 客户端锁与 Satelite 0.1.62 均保持已发布状态；后续文档提交不移动它们。

## v0.1.61 发布事实（Release facts）—— 两处只在正式构建暴露的缺陷、发布前原生门禁，与 11 项附件

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。
代码变化概述见 [`releases/v0.1.61.md`](../releases/v0.1.61.md)。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.61`（annotated tag `de8a292f20a9bab5b9b3660643c0b868ce0e6422`）→ `638a2d80e159afe73813382fe9cf409c82456612` |
| 附件（11 项） | `jiejie-sing-box-linux-amd64-v0.1.61.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.61.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.61.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.61.tar.gz`、`jiejie-libbox-apple-0.1.61.tar.gz`、`jiejie-ios-selfsign-unsigned-0.1.61.ipa`、`Jiejiebox-v0.1.61-windows-x64.exe`、`JiejieBox-0.1.61-arm64-v8a.apk`、`JiejieBox-0.1.61-x86_64.apk`、`JiejieBox-version-metadata.json`、`SHA256SUMS`。**无 DMG**（macOS GUI 仍在公开合同之外） |
| `SHA256SUMS` | 存在（1,035 B）；每个附件另有 GitHub 侧 `digest`（`sha256:…`），两者互为独立来源 |
| 正文 | 按 0.1.61 起的约定写**字面值「略」**（正文源文件为空），回读非空；tag、`SHA256SUMS`、签名与正式消费者检查一项未放宽 |
| 批准记录 | `release-approval/v0.1.61`（annotated，tagger `github-actions[bot]`）→ 候选 `638a2d80e`；`review_source=R80-FIX-3`；证据三条：`verify.yml` `49158404678`、`release-contract-verify.yml` `49158414739`、**`native-macos.yml` `49158424493`**（本版新增的第三条必需证据） |
| 运行 | 内核 `49161773841`（success；`freeze`/`stage`/`publish` 与 20 个构建与验证 job 全绿，ARM64 用冻结生产者、构建 job skipped）；`Verify` `49158404678`、`Release contract verification` `49158414739`、`Android libbox binding` `49158454160`、`Release approval` `49161629593` 均 success 且 `head_sha=638a2d80e`；Satelite `Release APK` `49164684131`（`head_sha=bc6efb47f`）；TestFlight `49164598431`（`mode=upload`，both） |
| AAR | 双 ABI 来自同一冻结树 `2bd2e104a`：ARM64 run `49155485438`（`libbox.aar` `27fa55dc` / 31,908,932 B、`libbox-legacy.aar` `c2a8e285` / 26,600,726 B）、x86_64 run `49155551179`（`cbc0b66a` / 34,114,493 B、`d3c2b8b8` / 28,678,929 B）；客户端 `clients/android@65d28a235` 的锁记录同一组 run 与摘要 |
| 输入指纹 | 源码 `93d3c142`（2827 文件）、含客户端 NDK 的复合 `d961d456`（2828 文件）；`rebind` 从树派生，与生产者记录一致 |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.61' 'refs/tags/v0.1.61^{}'`；`gh release view v0.1.61 --json assets,publishedAt,body`；`git cat-file -p refs/tags/release-approval/v0.1.61`；Satelite `gh api repos/Piggy-Cat-bit-shadow/satelite-one/releases/tags/v0.1.61` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion,headSha` |

- **本版修掉的两个发布阻断**（都只在正式构建暴露，均带红绿证）：Darwin 原生 UoT 写入契约（pin 内 sing `46da633` 改为原地前插并声明 `FrontHeadroom`，两处测试夹具用零头部 `buf.As` 触发 panic）；H2 GOAWAY 连接重选（`ReserveNewRequest` 只占槽，GOAWAY 可落在"预留后、派发前"，客户端在原始 `RoundTrip` 边界精确识别"未被接纳"并只重选一次，`GoAwayError` 不重试，严格模式同样允许同协议重选）。
- **发布前门禁补强**：新增 `native-macos.yml`（一个 macOS runner、只跑 `protocol/naive` 两个原生用例、`-count=3`，并校验每个用例恰好 3 次 `--- PASS:`），`release-approval.yml` 的必需证据 2 → 3，`release-approval.sh check` 与写入端同清单；`Verify` 的 HTTP 步骤已整包 `-race`，H2 回归自动进入推送门禁。
- **Satelite（已回读）**：tag `v0.1.61` → 客户端提交 `b71eccacded8e22179ca5d6935fa8cb1e0ecbb86`；`Release APK` `49167309585` success（build + publish），`published_at=2026-12-13T22:05:08Z`，5 项附件（两个签名 APK、`SHA256SUMS.txt`、`build-info.json`、`apksigner-verify.txt`）。`build-info.json` 实测：`app_version=0.1.61`、`app_version_code=73`、`core_commit=638a2d80e…`、`signature_state=signed-by-user`（`apksigner verify --print-certs`）、`core_aar_sha256=70ea695e…`。**第一次尝试（`49164684131`）失败**：0.1.61 的 libbox 给 `PlatformInterface` 新增 `underAppStore(): Boolean`，Satelite 两个 Service 未实现 → `:app:compileDebugKotlin` 失败；在 `PlatformInterfaceWrapper` 补一个默认实现（返回 `false`，Satelite 不经应用商店分发）后重打 tag 通过。
- **TestFlight（上传层已回读）**：`49164598431` success，`kernel_tag=v0.1.61`、`platform=both`、`mode=upload`，12 个步骤全 success（含 `sign, export and upload`）。按 §16.1 只把**上传这一层**记为 `IMPLEMENTED-VERIFIED`；**App Store Connect 处理完成与内部测试组可用未回读**，留在 `Known limitations`。

# CI、证据与发布（CI, evidence and release）

## v0.1.60 发布事实（Release facts）—— SFA 首次分发、macOS 原生 TUN 与 TestFlight 上传

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。
代码变化概述见 [`releases/v0.1.60.md`](../releases/v0.1.60.md)（本版是版本知识库的第一个样板）。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.60`（annotated tag `f57846e134f9d2b5a2338ec1f9bb50e490388ce6`）→ `a46a30cb83b475c001e4b480183012fe63e7053c` |
| 附件（12 项） | `jiejie-sing-box-linux-amd64-v0.1.60.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.60.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.60.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.60.tar.gz`、`jiejie-libbox-apple-0.1.60.tar.gz`、`jiejie-ios-selfsign-unsigned-0.1.60.ipa`、`jiejiebox-macos-arm64-0.1.60-unsigned.dmg`、`Jiejiebox-v0.1.60-windows-x64.exe`、`JiejieBox-0.1.60-arm64-v8a.apk`、`JiejieBox-0.1.60-x86_64.apk`、`JiejieBox-version-metadata.json`、`SHA256SUMS` |
| `SHA256SUMS` | 存在（1,143 B）；每个附件另有 GitHub 侧 `digest`（`sha256:…`），两者互为独立来源 |
| Satelite | tag `v0.1.60`（annotated `a27c3dcd933c1ad8136b888661a9166591c41267`）→ 客户端提交 `b71a9987a85dab7c3913dedd43e86971706d668e`；`versionName=0.1.60`、`versionCode=72`、`coreCommit=a46a30cb8…`；双 ABI `satelite-one-0.1.60-arm64-v8a-signed-v0.1.60.apk`、`-x86_64-signed-`；Release 5 项附件（两个 APK + `SHA256SUMS.txt` + `build-info.json` + `apksigner-verify.txt`）；包名 `com.interstellar.proxy`、`signed-by-user` |
| TestFlight | iOS 与 macOS **均已上传**：`apple-testflight.yml`，`kernel_tag=v0.1.60`、`platform=both`、`mode=upload`，构建号 `202612092321`（同一个 App Store Connect 记录），工作流自报 `TESTFLIGHT UPLOAD: PASS`。按 §16.1 只把**上传这一层**记为 `IMPLEMENTED-VERIFIED`（有 run ID）；**App Store Connect 处理完成与内部测试组可用未回读**，该项留在 `Known limitations` |
| 运行 | 内核 `48383782368`（success，19:15:50Z–19:39:26Z，22 个 job：19 success / 3 skipped）；`Verify` `48378700494`、`Release contract verification` `48378700736`、`Android libbox binding` `48378700401`、`SFA APK release` `48378713738`、`Release approval` `48383512973` 均 success 且 `head_sha=a46a30cb8`；Satelite `Release APK` `48431663866`（success，`head_sha=b71a9987a`）；TF 预检 `48429107139`、上传 `48429434808`（均 success，`head_sha=95ebd36f8`） |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.60' 'refs/tags/v0.1.60^{}'`；`gh release view v0.1.60 --json assets,publishedAt`；Satelite `gh api repos/Piggy-Cat-bit-shadow/satelite-one/releases/tags/v0.1.60` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion,headSha`；`gh api repos/Piggy-Cat-bit-shadow/JiejieBox/releases/tags/v0.1.60` 取每个资产的 `digest` |
| 本版要点 | 三个发布面第一次同时有产物：内核（含 macOS 原生 TUN 的 DMG 与 **SFA 首次正式分发**的两枚 APK）、Satelite、TestFlight（iOS+macOS）。发布跑在 `a46a30cb8`，TF 跑在 `95ebd36f8`（**tag 之后的 5 个提交**，只改工作流入口：改为校验**公开 Release 正文非空**而不是 tag 树里的 `CHANGELOG.md` 节；tag 未移动，见 `docs/releases/RELEASE-0.1.60-HANDOFF.md` §八） |

- **两个新身份**：SFA 的包名是 `io.github.piggycatbitshadow.jiejiebox`（与原版 `io.nekohasekai.sfa` 不同，可并装），
  versionCode `748`，两枚 APK 同证书（证书 SHA-256 `8de14ce2…`）；macOS DMG 是 `unsigned / 未公证`，
  `CODE_SIGNING_ALLOWED=NO`，发布侧只核对名称、UDIF 结构与哈希。
- **批准记录**：`release-approval/v0.1.60` = annotated `68f8c4b6f2…` → 候选 `a46a30cb8`，verdict `pass`；
  旧的 `release-approval/v0.1.60` 指向 `b444ab93a`（不含 SFA）已撤销重建。
- **已知遗留（不影响本版产物）**：`scripts/ci/check-upstream-retirement.py` 在最终候选上仍为红——batch-1 的
  `upstream_tip` 是 `64417bc8e802`，而 `upstream/testing` 已到 `bbfdc9d5c06c`，203 条 batch-1 记录中 157 条的
  upstream commit 不在新 tip 的可达历史内（上游再次重写）；这是知识库维护项，交接原文见 `RELEASE-0.1.60-HANDOFF.md` §五.4。

### 本版发布链路的关键变化（判读用）

| 变化 | 用户/发布者可观察的差别 | 证据 |
|---|---|---|
| 新增 `release/android-libbox-binding.json` | Android AAR 的**生产者（内核 run + build_inputs 摘要）**与**消费者（客户端提交 + `libbox.lock.properties`）**第一次被同一个文件冻结，并带 `scripts/ci/android-libbox-binding.py verify` 校验 | 新文件；`Android libbox binding` `48378700401` success |
| SFA 进入发布链 | `sfa-apk-release.yml` 独立验签 + `Kernel release` 内的 `sfa / SFA signed APKs` 作业；APK 由 `stage` 收进 `SHA256SUMS` | `48378713738`；job `148589553921` |
| TestFlight 入口从「tag 树 changelog」改为「公开 Release 正文」 | tag 树里的版本节晚于 tag 时，工作流不再拒绝启动；改的是入口校验，不是签名 | `95ebd36f8`（tag 之后 5 个提交） |
| macOS 原生 TUN 进入 Release 资产 | 多 runner 构建（`791a59286` + 回退 `44cd9bb23`），产出 unsigned DMG | 附件清单中的 `jiejiebox-macos-arm64-0.1.60-unsigned.dmg`（99,458,768 B） |

## v0.1.58 发布事实与 TestFlight 状态（Release facts and the TestFlight claim state）

本节按 `REFRESH.md` §43.3 的发布事实块格式记录，claim status 按 §16.1 判定：主落点是本模块末尾的
`Known limitations` / `Follow-up`，本节的表是它的镜像。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.58` → `2174d5bc6011c876d8b971cf2d4dfa6aa55b3e4a` |
| 附件（8 项） | `jiejie-sing-box-linux-amd64-v0.1.58.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.58.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.58.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.58.tar.gz`、`jiejie-libbox-apple-0.1.58.tar.gz`、`jiejie-ios-selfsign-unsigned-0.1.58.ipa`、`Jiejiebox-v0.1.58-windows-x64.exe`、`SHA256SUMS` |
| `SHA256SUMS` | 存在 |
| Satelite | tag `v0.1.58` → `e2e3fc3c86c7bcb09dac6ecd835d03e0e004b7bb`；`versionCode` `70`；双 ABI `satelite-one-0.1.58-arm64-v8a-signed-v0.1.58.apk` 与 `-x86_64-`；`build-info.json` 的 `core_commit` = 内核剥离 SHA，`signature_state` = `signed-by-user` |
| TestFlight | iOS `IMPLEMENTED-BLOCKED`；macOS 未开始（同一阻塞） |
| 运行 | 内核 `46745400858`（18/18 success，含 publish、attempt 1）；Satelite `46751157190`；TF 预检 `46756242325`（success） |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.58' 'refs/tags/v0.1.58^{}'`；`gh release view v0.1.58 --json assets`；`gh run view <id> --json jobs,conclusion` |

### 本版为发布链路修的四个工具缺陷（Four release-tooling defects）

| ID | 缺陷 | 证据 |
|---|---|---|
| T-1 | `scripts/publish-apple-beta.sh` 的私有仓 checkout 用 `>/dev/null` 吞掉报错，且 runner 没有该仓的 git 凭据 | 首次 TF 上传 4 秒静默失败 |
| T-2 | 脚本用 `gh auth status` 把关，而只有 `GH_TOKEN` 时 gh 报告未登录 | `FAIL: gh is not authenticated` |
| T-3 | `gh auth login --with-token` 在 `GH_TOKEN` 存在时拒绝执行 | 第三次运行的报错原文 |
| T-4 | `scripts/ci/build-ios-testflight.sh` 用 `xcodebuild … \| tail -120` 且无 `pipefail`，**同时丢掉退出码与真正的诊断行** | 修前只见 `Command CodeSign failed` 无原因；修后一次就露出 `errSecInternalComponent` |

### 本版新增或变更的门禁（Gates）

| 门禁 | covers | does-not-cover | evidence / re-check |
|---|---|---|---|
| `verify.yml` 的 race step | 根包（`-count=3`）与 `./dns/...`、libbox、provider/remote 的 `-race` 执行；D-14/D-15 的确定性 oracle | 非 race 构建、真实设备、未列出的包；`-count=3` 仍是采样 | `verify.yml` 的 race job 日志；`gh run view 46717383407 --json jobs` |
| `apple-testflight.yml` | 预检（身份/profile 计数）；归档/签名/上传，签名只在签名 Mac 上执行 | 不能解锁钥匙串、不能替代真实 TestFlight 验收；macOS 面未开始 | run `46756242325`（预检 success）、`46759984250`（CodeSign 失败）；`gh run view <id> --json jobs` |
| `scripts/ci/run-pinned-module-tests.sh` | 执行 pinned mieru 模块的 2 个协议用例，含负例自检 | 不覆盖其他依赖模块；只证明这两个用例在该 pin 上通过 | `verify.yml` 该 step 的日志；脚本 `--self-test` |

## v0.1.59 发布事实（Release facts）—— 上游祖先补齐与 TestFlight 入链

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.59`（注释 tag `490ee019bdd3b7e8ed8fed3b78f4cede7588c2cf`）→ `42912dab39acbd944642bbabfaaa5b4225353828` |
| 附件（8 项） | `Jiejiebox-v0.1.59-windows-x64.exe`、`jiejie-ios-selfsign-unsigned-0.1.59.ipa`、`jiejie-libbox-apple-0.1.59.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.59.tar.gz`、`jiejie-sing-box-linux-amd64-v0.1.59.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.59.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.59.tar.gz`、`SHA256SUMS` |
| `SHA256SUMS` | 存在（0.1.59 交接记录独立复核：7 行，不含自身） |
| Satelite | tag `v0.1.59`（轻量，即客户端提交 `933365e7f6e68a5368a50fb80187e2fbbe334307`）；`build-info.json`：`app_version=0.1.59`、`app_version_code=71`、`core_commit=42912dab3…`；双 ABI `satelite-one-0.1.59-arm64-v8a-signed-v0.1.59.apk`、`satelite-one-0.1.59-x86_64-signed-v0.1.59.apk`；Release 5 项附件含 `SHA256SUMS.txt`、`build-info.json`、`apksigner-verify.txt` |
| TestFlight | iOS `IMPLEMENTED-BLOCKED`：`apple-testflight.yml` 已在该剥离提交树内（引入提交 `44af7edea` 是祖先）；窗口内 `46812286358`、`46812460471` success、`46811648325` failure，但签名 Mac 的专用钥匙串一次性设置未完成，且没有回读 App Store Connect build——不升级为 `IMPLEMENTED-VERIFIED`；macOS 未开始（同一阻塞，窗口内无 macOS 运行） |
| 运行 | 内核 `46804914584`（cancelled）、`46805078382`（cancelled）、`46805748301`（success）；Satelite `46810215676`（success）；TF `46811471827`、`46812286358`、`46812460471`、`46843535526`、`46843651490`、`46846389502`（success），`46811648325`（failure） |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.59' 'refs/tags/v0.1.59^{}'`；`gh release view v0.1.59 --json assets`；Satelite `gh release view v0.1.59 -R Piggy-Cat-bit-shadow/satelite-one --json assets` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion` |
| 本版要点 | 上游祖先同步（`7347a794c` 把 `SagerNet/sing-box@testing` 的 `21ce047e1941` 记为祖先，behind 0，树不变；`CONTENT-COMPLETE = NO`，101 条有处置、行为级吸收 11 行），并让 `apple-testflight.yml` 随本版进入发布链路。发布后发现 `base-construct-delta` 内存预算门禁在本提交上为红（阶段漂移；修复 `f046c261b` 不在产物内）。 |

- 同 SHA 的 `Kernel release` `46804914584`、`46805078382` 与 `Verify` `46804891062` 结论为 `cancelled`；`Windows daemon tests` `46804891061` 为 `failure`；随后 `Kernel release` `46805748301` success 并建 tag（数据文件原文）。
- 发布后已知缺陷：`base-construct-delta` 内存预算门禁在发布提交上为红（观测 96 816 / 预算 25 608；根因是 `dd8c7e366` 把 DNS 缓存分配从 `service_start` 提前到 `construct` 的阶段漂移），修复 `f046c261b` 的本机复跑 exit 0，但**不在 0.1.59 产物内**，CI 侧仍受 path filter 限制。

## v0.1.57 发布事实（Release facts）—— 内存、连接回退与目标身份

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.57`（注释 tag `aea25318f765d87b945b920dea55fd72e7be6ab4`）→ `381179eefe3ea72d26c65c95f595061fbabe0900` |
| 附件（8 项） | `Jiejiebox-v0.1.57-windows-x64.exe`、`jiejie-ios-selfsign-unsigned-0.1.57.ipa`、`jiejie-libbox-apple-0.1.57.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.57.tar.gz`、`jiejie-sing-box-linux-amd64-v0.1.57.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.57.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.57.tar.gz`、`SHA256SUMS` |
| `SHA256SUMS` | 存在 |
| Satelite | tag `v0.1.57`（注释 tag `6119388d3a752c7efee01b0e0a0f1d731f6a22da`）→ 客户端提交 `ca19473e0d65e04bc9e3ee77ac2e1ff92060977f`；`versionCode=69`；双 ABI `satelite-one-0.1.57-arm64-v8a-signed-v0.1.57.apk`、`satelite-one-0.1.57-x86_64-signed-v0.1.57.apk`；5 项附件含 `build-info.json`、`apksigner-verify.txt`、`SHA256SUMS.txt` |
| TestFlight | iOS `IMPLEMENTED-NOT-RUN`（发布当时未执行，0.1.57 交接 §四.3；`apple-testflight.yml` 也不在该剥离提交树内）；macOS `IMPLEMENTED-NOT-RUN`。窗口内 19 次 TF 运行（7 success / 11 failure / 1 cancelled）属于 0.1.58 周期的 TF 搭建：首个 `46756242325` 在 0.1.58 节记为预检，不能当作 v0.1.57 的上传证据 |
| 运行 | 内核 `46285888690`（success）；Satelite `46289215820`（success）；TF `46756242325`、`46811471827`、`46812286358`、`46812460471`、`46843535526`、`46843651490`、`46846389502`（success），其余 12 次见下 |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.57' 'refs/tags/v0.1.57^{}'`；`gh release view v0.1.57 --json assets`；Satelite `gh release view v0.1.57 -R Piggy-Cat-bit-shadow/satelite-one --json assets` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion` |
| 本版要点 | 内存、连接回退与目标身份三条主线；发布前收口 `linux-kernel-verify`/`awg` 平台收窄、`Verify` 的 e2e D06 契约与 `-race` 栈增量断言三处红，Satelite 发布提交因过期基线被拒后 rebase 重推。 |

- 同 SHA 的 `Release preparation` `46283739765` 结论为 `failure`；随后 `46285556428` success（数据文件原文）。
- TF 窗口内非 success：`46756483848`、`46756733515`、`46756971371`、`46757386671`、`46757812171`、`46758665203`、`46758946064`、`46759696748`、`46759984250`、`46809987205`、`46811648325` 为 `failure`，`46758606651` 为 `cancelled`（数据文件原文）。

## v0.1.56 发布事实（Release facts）—— 内存与增长预算主线

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.56`（注释 tag `4c73f67a5f1413e6dd75161df9310659e3a3082e`）→ `b3c3606b767d4ce39d970b0c29d5067b6db533ab` |
| 附件（8 项） | `Jiejiebox-v0.1.56-windows-x64.exe`、`jiejie-ios-selfsign-unsigned-0.1.56.ipa`、`jiejie-libbox-apple-0.1.56.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.56.tar.gz`、`jiejie-sing-box-linux-amd64-v0.1.56.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.56.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.56.tar.gz`、`SHA256SUMS` |
| `SHA256SUMS` | 存在 |
| Satelite | tag `v0.1.56`（注释 tag `23dee5c0d85cc13b8632fb3ffe2ba10e63d727b3`）→ 客户端提交 `e0672e46111bb1b6dedf8ba2a5c0614f33e1606a`；`versionCode=68`；双 ABI `satelite-one-0.1.56-arm64-v8a-signed-v0.1.56.apk`、`satelite-one-0.1.56-x86_64-signed-v0.1.56.apk`；5 项附件含 `build-info.json`、`apksigner-verify.txt`、`SHA256SUMS.txt` |
| TestFlight | iOS `IMPLEMENTED-NOT-RUN`；macOS `IMPLEMENTED-NOT-RUN`。该剥离提交树内没有 `apple-testflight.yml`（引入提交 `44af7edea` 不是它的祖先），但人工入口 `scripts/publish-apple-beta.sh` / `scripts/release-apple.sh testflight` 与 `docs/TESTFLIGHT-MAC.md` 存在，故按 §43.2 不判 `DECLARED-NOT-IMPLEMENTED`；3 天窗口内无 TF 运行（`NO-TF-RUN-IN-WINDOW`） |
| 运行 | 内核 `46107204558`（cancelled）、`46108342068`（success）；Satelite `46119900157`（success）；TF 无（窗口内 0 次运行） |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.56' 'refs/tags/v0.1.56^{}'`；`gh release view v0.1.56 --json assets`；Satelite `gh release view v0.1.56 -R Piggy-Cat-bit-shadow/satelite-one --json assets` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion` |
| 本版要点 | 内存与增长预算主线：拷贝增长预算改为按“每个增长缓冲 1 单位”（向量化方向 8 单位），默认 256 单位第一次等于真实的 16 MiB 上限；同版含 iOS Go 运行时覆盖门禁、Provider 有界记录存储/原子发布、Catalog/Lazy 闲置回收、规则派生工件绑定与 WireGuard/AWG 链路保留等。 |

- 同 SHA 的 `Kernel release` `46107204558` 结论为 `cancelled`；`46108342068` success。交接记录另记 attempt 1 的 `publish` 因以 GitHub App 身份推送含 workflow 变更的 tag 时缺少 `workflows` 权限被拒，attempt 2 仅重跑 `publish` 并复用 attempt 1 的 bundle。

## v0.1.55 发布事实（Release facts）—— 连接代际与重载一致性

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.55`（注释 tag `8b8150532cee9946e7c464ab7f7248621f64dd44`）→ `70e9109e91660c8f04991d10f0ea66252aa85300` |
| 附件（8 项） | `Jiejiebox-v0.1.55-windows-x64.exe`、`jiejie-ios-selfsign-unsigned-0.1.55.ipa`、`jiejie-libbox-apple-0.1.55.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.55.tar.gz`、`jiejie-sing-box-linux-amd64-v0.1.55.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.55.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.55.tar.gz`、`SHA256SUMS` |
| `SHA256SUMS` | 存在 |
| Satelite | tag `v0.1.55`（注释 tag `423f6790d6e3980396818a3cbf43d58f7bb3950e`）→ 客户端提交 `79bc9696668c8de2fadd278013f86e94c7c76d74`；`versionCode=67`；双 ABI `satelite-one-0.1.55-arm64-v8a-signed-v0.1.55.apk`、`satelite-one-0.1.55-x86_64-signed-v0.1.55.apk`；5 项附件含 `build-info.json`、`apksigner-verify.txt`、`SHA256SUMS.txt` |
| TestFlight | iOS `IMPLEMENTED-NOT-RUN`；macOS `IMPLEMENTED-NOT-RUN`。该剥离提交树内没有 `apple-testflight.yml`（引入提交 `44af7edea` 不是它的祖先），但人工入口 `scripts/publish-apple-beta.sh` / `scripts/release-apple.sh testflight` 与 `docs/TESTFLIGHT-MAC.md` 存在，故按 §43.2 不判 `DECLARED-NOT-IMPLEMENTED`；3 天窗口内无 TF 运行（`NO-TF-RUN-IN-WINDOW`） |
| 运行 | 内核 `44760335832`（success）；Satelite `44777051726`（success）；TF 无（窗口内 0 次运行） |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.55' 'refs/tags/v0.1.55^{}'`；`gh release view v0.1.55 --json assets`；Satelite `gh release view v0.1.55 -R Piggy-Cat-bit-shadow/satelite-one --json assets` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion` |
| 本版要点 | 连接代际与重载一致性收口：补齐换网、证书重载、会话借用三条边界上“看起来已处理、实际还留着窗口”的路径与守卫，修复 AnyTLS 等相关缺陷；Windows 侧把 daemon 的 Go 工具链与 Go 1.27.4 升级纳入审计。 |

- `Kernel release` `44760335832` 运行级结论为 success，但 0.1.55 交接 §门禁证据记 attempt 1 的 `apple / macos`、`apple / ios-selfsign` 因 macOS runner 容量（排队 15 分钟未分配）被取消，attempt 2 的 `apple / ios-selfsign` 因 runner 到 artifact 服务的 `ECONNRESET` 失败，attempt 3 才通过——后一次绿不擦除前一次红。

## v0.1.54 发布事实（Release facts）—— 依赖安全与 fake-IP/传输代际

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.54`（注释 tag `d4b09d900d3c4a7f2f6ab634f5de422cac4d4d1c`）→ `894de2062dfa25b96367e974116c1ad287fadfee` |
| 附件（8 项） | `Jiejiebox-v0.1.54-windows-x64.exe`、`jiejie-ios-selfsign-unsigned-0.1.54.ipa`、`jiejie-libbox-apple-0.1.54.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.54.tar.gz`、`jiejie-sing-box-linux-amd64-v0.1.54.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.54.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.54.tar.gz`、`SHA256SUMS` |
| `SHA256SUMS` | 存在 |
| Satelite | tag `v0.1.54`（轻量，即客户端提交 `7382cf37bc44868ed1fd44d2c105b9c3e9d64dd4`）；`versionCode=66`；双 ABI `satelite-one-0.1.54-arm64-v8a-signed-v0.1.54.apk`、`satelite-one-0.1.54-x86_64-signed-v0.1.54.apk`；5 项附件含 `build-info.json`、`apksigner-verify.txt`、`SHA256SUMS.txt` |
| TestFlight | iOS `IMPLEMENTED-NOT-RUN`；macOS `IMPLEMENTED-NOT-RUN`。该剥离提交树内没有 `apple-testflight.yml`（引入提交 `44af7edea` 不是它的祖先），但人工入口 `scripts/publish-apple-beta.sh` / `scripts/release-apple.sh testflight` 与 `docs/TESTFLIGHT-MAC.md` 存在，故按 §43.2 不判 `DECLARED-NOT-IMPLEMENTED`；3 天窗口内无 TF 运行（`NO-TF-RUN-IN-WINDOW`） |
| 运行 | 内核 `44625107876`（success）；Satelite `44629749200`（success）；TF 无（窗口内 0 次运行） |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.54' 'refs/tags/v0.1.54^{}'`；`gh release view v0.1.54 --json assets`；Satelite `gh release view v0.1.54 -R Piggy-Cat-bit-shadow/satelite-one --json assets` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion` |
| 本版要点 | 依赖安全与 fake-IP/传输代际集中修复：关闭 `govulncheck` 报告的全部 13 个可达 CVE（固定 GODEBUG 保住 0.1.53 的 ClientHello），并修 fake-IP 地址代际、传输代际发布与回收、换网重连风暴等。 |

## v0.1.53 发布事实（Release facts）—— 控制通道可靠性与发布门禁

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.53`（注释 tag `794edda6622137995ac7f71fb9aeb789992900ee`）→ `bc7eab50fc63131ad7b28295965b43b8ef2cba01` |
| 附件（8 项） | `Jiejiebox-v0.1.53-windows-x64.exe`、`jiejie-ios-selfsign-unsigned-0.1.53.ipa`、`jiejie-libbox-apple-0.1.53.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.53.tar.gz`、`jiejie-sing-box-linux-amd64-v0.1.53.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.53.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.53.tar.gz`、`SHA256SUMS` |
| `SHA256SUMS` | 存在 |
| Satelite | tag `v0.1.53`（轻量，即客户端提交 `2b52cd2d48fd5df220bdf07747f7a8096afd46ce`）；`versionCode=65`；双 ABI `satelite-one-0.1.53-arm64-v8a-signed-v0.1.53.apk`、`satelite-one-0.1.53-x86_64-signed-v0.1.53.apk`；5 项附件含 `build-info.json`、`apksigner-verify.txt`、`SHA256SUMS.txt` |
| TestFlight | iOS `IMPLEMENTED-NOT-RUN`；macOS `IMPLEMENTED-NOT-RUN`。该剥离提交树内没有 `apple-testflight.yml`（引入提交 `44af7edea` 不是它的祖先），但人工入口 `scripts/publish-apple-beta.sh` / `scripts/release-apple.sh testflight` 与 `docs/TESTFLIGHT-MAC.md` 存在，故按 §43.2 不判 `DECLARED-NOT-IMPLEMENTED`；3 天窗口内无 TF 运行（`NO-TF-RUN-IN-WINDOW`） |
| 运行 | 内核 `44290513674`（success）；Satelite `44298848992`（success）；TF 无（窗口内 0 次运行） |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.53' 'refs/tags/v0.1.53^{}'`；`gh release view v0.1.53 --json assets`；Satelite `gh release view v0.1.53 -R Piggy-Cat-bit-shadow/satelite-one --json assets` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion` |
| 本版要点 | 控制通道可靠性与发布门禁收口：修掉“旧请求的迟到失败关掉新连接”“socket 接管误删活跃实例”“错误契约把不可达说成请求未送达”三条 P1/P2，并各配可在旧实现上失败的确定性测试。 |

## v0.1.52 发布事实（Release facts）—— Go 1.27.4 工具链迁移

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.52`（注释 tag `72c6a95ff14c7ed203086d016c045e8fd0b99178`）→ `e3aa2bb816dc60b9f1542586fc790a22c7e1ccec` |
| 附件（8 项） | `Jiejiebox-v0.1.52-windows-x64.exe`、`jiejie-ios-selfsign-unsigned-0.1.52.ipa`、`jiejie-libbox-apple-0.1.52.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.52.tar.gz`、`jiejie-sing-box-linux-amd64-v0.1.52.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.52.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.52.tar.gz`、`SHA256SUMS` |
| `SHA256SUMS` | 存在 |
| Satelite | tag `v0.1.52`（注释 tag `43b98f904692424ed3e50f7a0785a768e4e1a2bb`）→ 客户端提交 `44bb3616b5c6d0452f7d967ff9d16742ed58d91c`；`versionCode=64`；双 ABI `satelite-one-0.1.52-arm64-v8a-signed-v0.1.52.apk`、`satelite-one-0.1.52-x86_64-signed-v0.1.52.apk`；5 项附件含 `build-info.json`、`apksigner-verify.txt`、`SHA256SUMS.txt` |
| TestFlight | iOS `IMPLEMENTED-NOT-RUN`；macOS `IMPLEMENTED-NOT-RUN`。该剥离提交树内没有 `apple-testflight.yml`（引入提交 `44af7edea` 不是它的祖先），但人工入口 `scripts/publish-apple-beta.sh` / `scripts/release-apple.sh testflight` 与 `docs/TESTFLIGHT-MAC.md` 存在，故按 §43.2 不判 `DECLARED-NOT-IMPLEMENTED`；3 天窗口内无 TF 运行（`NO-TF-RUN-IN-WINDOW`） |
| 运行 | 内核 `43993298386`、`44000063046`（均 success）；Satelite `44000251150`、`44003695014`（均 success）；TF 无（窗口内 0 次运行） |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.52' 'refs/tags/v0.1.52^{}'`；`gh release view v0.1.52 --json assets`；Satelite `gh release view v0.1.52 -R Piggy-Cat-bit-shadow/satelite-one --json assets` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion` |
| 本版要点 | 官方 Go 1.27.4 工具链迁移：10 个 Go 依赖模块迁到 Go 1.27.4 并合入 B/C/D 三组已审核候选，收口 Go 1.27 对 HTTP/2、linkname、cgo 归档与移动端构建链的破坏点；`sing-tun` 前移到只增加测试的 `c0855e6`，版本升到 0.1.52 以避免复用旧 tag。 |

- 同 SHA 的 `Release preparation` `43998428364` 结论为 `cancelled`；随后 `43999122703` success（数据文件原文）。

## v0.1.51 发布事实（Release facts）—— TrustTunnel 断流与恢复收口

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.51`（注释 tag `ecd477631f0bb3a5a5db4107a6f7e3fb5617e33f`）→ `1bf3c91613daffa465da5c2fd6011efca39b222a` |
| 附件（8 项） | `Jiejiebox-v0.1.51-windows-x64.exe`、`jiejie-ios-selfsign-unsigned-0.1.51.ipa`、`jiejie-libbox-apple-0.1.51.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.51.tar.gz`、`jiejie-sing-box-linux-amd64-v0.1.51.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.51.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.51.tar.gz`、`SHA256SUMS` |
| `SHA256SUMS` | 存在 |
| Satelite | tag `v0.1.51`（注释 tag `70d056dc20167b0e09a2ccbf96c4b2ec48afe076`）→ 客户端提交 `17eb94cecaa45678a93210820a4ec1e2c5a8fb69`；`versionCode=63`；双 ABI `satelite-one-0.1.51-arm64-v8a-signed-v0.1.51.apk`、`satelite-one-0.1.51-x86_64-signed-v0.1.51.apk`；5 项附件含 `build-info.json`、`apksigner-verify.txt`、`SHA256SUMS.txt` |
| TestFlight | iOS `IMPLEMENTED-NOT-RUN`；macOS `IMPLEMENTED-NOT-RUN`。该剥离提交树内没有 `apple-testflight.yml`（引入提交 `44af7edea` 不是它的祖先），但人工入口 `scripts/publish-apple-beta.sh` / `scripts/release-apple.sh testflight` 与 `docs/TESTFLIGHT-MAC.md` 存在，故按 §43.2 不判 `DECLARED-NOT-IMPLEMENTED`；3 天窗口内无 TF 运行（`NO-TF-RUN-IN-WINDOW`） |
| 运行 | 内核 `43721350987`（success）；Satelite `43724418843`（success）；TF 无（窗口内 0 次运行） |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.51' 'refs/tags/v0.1.51^{}'`；`gh release view v0.1.51 --json assets`；Satelite `gh release view v0.1.51 -R Piggy-Cat-bit-shadow/satelite-one --json assets` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion` |
| 本版要点 | TrustTunnel P1 断流与恢复链路收口，并补 runtimecoord 代际确认、分组切换原子交接与 URLTest 终止态三类并发缺陷；同时把 Apple pin 对齐到 v0.1.50 build manifest 实际记录的 `2e5b71fa59809b17faff1e24ab2e56caee52612e`。 |

## v0.1.50 发布事实（Release facts）—— 网络兼容性与连接生命周期

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.50`（注释 tag `097d67a689be1d6b9a6199030052d4a2b7e8a43f`）→ `934a290d4477b7dd7fe630dc5021a0e2d7bc2601` |
| 附件（8 项） | `Jiejiebox-v0.1.50-windows-x64.exe`、`jiejie-ios-selfsign-unsigned-0.1.50.ipa`、`jiejie-libbox-apple-0.1.50.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.50.tar.gz`、`jiejie-sing-box-linux-amd64-v0.1.50.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.50.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.50.tar.gz`、`SHA256SUMS` |
| `SHA256SUMS` | 存在 |
| Satelite | tag `v0.1.50`（注释 tag `0a193a57c32eef49a5fe2b110943648fc6aba4e5`）→ 当前 Release 的客户端提交 `e795e6e445c16690b842a65232f5ec920b2ec223`；`versionCode=62`；双 ABI `satelite-one-0.1.50-arm64-v8a-signed-v0.1.50.apk`、`satelite-one-0.1.50-x86_64-signed-v0.1.50.apk`；5 项附件含 `build-info.json`、`apksigner-verify.txt`、`SHA256SUMS.txt` |
| TestFlight | iOS `IMPLEMENTED-NOT-RUN`；macOS `IMPLEMENTED-NOT-RUN`。该剥离提交树内没有 `apple-testflight.yml`（引入提交 `44af7edea` 不是它的祖先），但人工入口 `scripts/publish-apple-beta.sh` / `scripts/release-apple.sh testflight` 与 `docs/TESTFLIGHT-MAC.md` 存在，故按 §43.2 不判 `DECLARED-NOT-IMPLEMENTED`；3 天窗口内无 TF 运行（`NO-TF-RUN-IN-WINDOW`） |
| 运行 | 内核 `43633810003`（success）；Satelite `43687854620`（success）；TF 无（窗口内 0 次运行） |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.50' 'refs/tags/v0.1.50^{}'`；`gh release view v0.1.50 --json assets`；Satelite `gh release view v0.1.50 -R Piggy-Cat-bit-shadow/satelite-one --json assets` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion` |
| 本版要点 | 网络兼容性、连接生命周期、客户端稳定性与运行开销为主线，整合多项已审核上游修复；发布前准备生成冻结锁 `6735233ff` 并创建 tag。 |

- 同 SHA 的 `Windows desktop installer` `43632919426` 与 `Windows desktop runtime audit` `43633011727` 结论均为 `failure`（数据文件原文）。
- Satelite 0.1.50 有两组发布身份：0.1.50 交接记录首次发布为 `2026-11-14T20:38:46Z`、`versionCode=61`；本次回读的当前 Release 创建于 `2026-11-15T06:58:50Z`、tag 剥离到 `e795e6e445c16690b842a65232f5ec920b2ec223`、`versionCode=62`。本表只写当前回读值，首次发布保留在交接记录里。

## v0.1.49 发布事实（Release facts）—— Apple 客户端修复与发布整合

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.49`（注释 tag `b05164ad31a2493d62eafe5c43117f481847d14b`）→ `4e2b5d9f26db998c90290797f41439b1e41fcd89` |
| 附件（8 项） | `Jiejiebox-v0.1.49-windows-x64.exe`、`jiejie-ios-selfsign-unsigned-0.1.49.ipa`、`jiejie-libbox-apple-0.1.49.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.49.tar.gz`、`jiejie-sing-box-linux-amd64-v0.1.49.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.49.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.49.tar.gz`、`SHA256SUMS` |
| `SHA256SUMS` | 存在 |
| Satelite | tag `v0.1.49`（注释 tag `484d7cb6c833b0597cd3a16d37505e74d7cc6236`）→ 客户端提交 `3e27e14d871a7a019e1ca2c290b3307ba2939003`；`versionCode=60`；双 ABI `satelite-one-0.1.49-arm64-v8a-signed-v0.1.49.apk`、`satelite-one-0.1.49-x86_64-signed-v0.1.49.apk`；5 项附件含 `build-info.json`、`apksigner-verify.txt`、`SHA256SUMS.txt` |
| TestFlight | iOS `IMPLEMENTED-NOT-RUN`；macOS `IMPLEMENTED-NOT-RUN`。该剥离提交树内没有 `apple-testflight.yml`（引入提交 `44af7edea` 不是它的祖先），但人工入口 `scripts/publish-apple-beta.sh` / `scripts/release-apple.sh testflight` 与 `docs/TESTFLIGHT-MAC.md` 存在，故按 §43.2 不判 `DECLARED-NOT-IMPLEMENTED`；3 天窗口内无 TF 运行（`NO-TF-RUN-IN-WINDOW`） |
| 运行 | 内核 `43588752879`（success）；Satelite `43591411922`（success）；TF 无（窗口内 0 次运行） |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.49' 'refs/tags/v0.1.49^{}'`；`gh release view v0.1.49 --json assets`；Satelite `gh release view v0.1.49 -R Piggy-Cat-bit-shadow/satelite-one --json assets` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion` |
| 本版要点 | Apple 客户端修复与发布整合：恢复采用修复并通过双平台编译的 Apple UI（Apple `749509f214d97f43cbc66f903fd17b0b50eb6399`），承接 0.1.48 的跨层资源治理、AnyTLS 创建合并与 TUN 流观测；首次正式编排在 freeze 被版本文件 CRLF 阻断，改回 LF 后重跑。 |

## v0.1.48 发布事实（Release facts）—— 跨层资源治理与依赖分支整合

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.48`（注释 tag `a6844f3f1593b92318c4e97bd12be1a9e027bff9`）→ `5017b8864dca20eaa6bec203dd912d9f7cba0e14` |
| 附件（8 项） | `Jiejiebox-v0.1.48-windows-x64.exe`、`jiejie-ios-selfsign-unsigned-0.1.48.ipa`、`jiejie-libbox-apple-0.1.48.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.48.tar.gz`、`jiejie-sing-box-linux-amd64-v0.1.48.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.48.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.48.tar.gz`、`SHA256SUMS` |
| `SHA256SUMS` | 存在 |
| Satelite | tag `v0.1.48`（注释 tag `ea249eda05c7c724b54b92151352982a75ff1e93`）→ 客户端提交 `2b4f0ec40ba1eef28e27003dd18838697dbcff92`；`versionCode=59`；双 ABI `satelite-one-0.1.48-arm64-v8a-signed-v0.1.48.apk`、`satelite-one-0.1.48-x86_64-signed-v0.1.48.apk`；5 项附件含 `build-info.json`、`apksigner-verify.txt`、`SHA256SUMS.txt` |
| TestFlight | iOS `IMPLEMENTED-NOT-RUN`；macOS `IMPLEMENTED-NOT-RUN`。该剥离提交树内没有 `apple-testflight.yml`（引入提交 `44af7edea` 不是它的祖先），但人工入口 `scripts/publish-apple-beta.sh` / `scripts/release-apple.sh testflight` 与 `docs/TESTFLIGHT-MAC.md` 存在，故按 §43.2 不判 `DECLARED-NOT-IMPLEMENTED`；3 天窗口内无 TF 运行（`NO-TF-RUN-IN-WINDOW`） |
| 运行 | 内核 `43569490140`（success）；Satelite `43571517986`（success）；TF 无（窗口内 0 次运行） |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.48' 'refs/tags/v0.1.48^{}'`；`gh release view v0.1.48 --json assets`；Satelite `gh release view v0.1.48 -R Piggy-Cat-bit-shadow/satelite-one --json assets` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion` |
| 本版要点 | 跨层资源治理收口 + 依赖分支整合：把共享传输里最后几处“物理创建不经过预算”的入口补齐到既有 resourceguard，合入 AnyTLS 会话创建合并与 sing-tun 流观测，修 HTTP/MASQUE 入站拥塞控制不生效；三个依赖仓工作分支先合入各自主线，主仓再消费合并后的提交。 |

- 同 SHA 的 `Apple client` 运行 `43583341667` 结论为 `failure`（数据文件原文）；本版 `Kernel release` 为 `43569490140`（success）。

## v0.1.47 发布事实（Release facts）—— 崩溃修复与连接生命周期

按 `REFRESH.md` §43.3 记录；claim status 按 §16.1，主落点仍是本模块末尾的 `Known limitations`。

### 发布事实（Release facts）

| 字段 | 值 |
|---|---|
| 内核 tag → 剥离 SHA | `v0.1.47`（注释 tag `efc9f5edd71c3f8bda41882e5355ab5e54d81fd4`）→ `c50336676eb90e03792c81284c736c1a152ff684` |
| 附件（8 项） | `Jiejiebox-v0.1.47-windows-x64.exe`、`jiejie-ios-selfsign-unsigned-0.1.47.ipa`、`jiejie-libbox-apple-0.1.47.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.47.tar.gz`、`jiejie-sing-box-linux-amd64-v0.1.47.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.47.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.47.tar.gz`、`SHA256SUMS` |
| `SHA256SUMS` | 存在 |
| Satelite | tag `v0.1.47`（注释 tag `794a986ff6e0396a8cf2a02f8b4b174b7e462095`）→ 客户端提交 `c33cd66846f3e09e4fe4b483232c2281591b8bb6`；`versionCode=58`；双 ABI `satelite-one-0.1.47-arm64-v8a-signed-v0.1.47.apk`、`satelite-one-0.1.47-x86_64-signed-v0.1.47.apk`；5 项附件含 `build-info.json`、`apksigner-verify.txt`、`SHA256SUMS.txt` |
| TestFlight | iOS `IMPLEMENTED-NOT-RUN`；macOS `IMPLEMENTED-NOT-RUN`。该剥离提交树内没有 `apple-testflight.yml`（引入提交 `44af7edea` 不是它的祖先），但人工入口 `scripts/publish-apple-beta.sh` / `scripts/release-apple.sh testflight` 与 `docs/TESTFLIGHT-MAC.md` 存在，故按 §43.2 不判 `DECLARED-NOT-IMPLEMENTED`；3 天窗口内无 TF 运行（`NO-TF-RUN-IN-WINDOW`） |
| 运行 | 内核 `43519793788`（success）；Satelite `43526300534`（success）；TF 无（窗口内 0 次运行） |
| 回读方式 | `git ls-remote origin 'refs/tags/v0.1.47' 'refs/tags/v0.1.47^{}'`；`gh release view v0.1.47 --json assets`；Satelite `gh release view v0.1.47 -R Piggy-Cat-bit-shadow/satelite-one --json assets` 与 `build-info.json`；`gh run view <id> --json jobs,conclusion` |
| 本版要点 | 崩溃修复、协议连接生命周期、并发安全及移动端协议兼容性为重点的稳定性更新；发布提交 `c50336676` 修 half-close fixture 的初始化竞态，此前 macOS runner 容量取消与单测失败均未产出 tag。 |

## 0.1.46 正式发布与前置检查（Observed release and preflight）

固定目标 `c795bb5cbbcd9b6a4d2d2f18e854b629915335f5`。`VERIFIED_CI`：[Verify 43403457223](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/43403457223)、[Release contract 43403458276](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/43403458276)、[preparation 43403463500](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/43403463500) 与 [正式编排 43404981823](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/43404981823) 均成功；正式编排 attempt 1。公开内核 8 项附件与非空正文、Satelite 双 ABI 签名 APK 及 3 项元数据已回读，身份和摘要见 [0.1.46 交接](../../docs/releases/RELEASE-0.1.46-HANDOFF.md)。这些证据不代表 TestFlight 上传或真机验收。

发布前必须区分 Verify、独立 Maintenance ledger、平台编译/headless 冒烟各自覆盖。0.1.45 的 Apple 编译和 Native API 实例身份问题、0.1.46 的账本漂移和 DNS 选举测试同步问题，都应通过便宜检查或按改动范围选择的目标平台验证尽早暴露；具体执行表见 [Release 指引](../../docs/RELEASE-WINDOWS.md)。不要用每版无差别重跑全部平台预构建代替风险定位。

Apple `apple-release.json`、Libbox manifest 与消费者绑定 `run_attempt`。0.1.46 failed-only 重跑把 attempt 1 resolver 身份与 attempt 2 Libbox 混用，被校验拒绝；重跑前先查整个依赖链，无法保证身份同步就整轮重跑。禁止改元数据、放宽校验或自动假定旧成功产物可复用。runner 容量失败单独记排队时间，不能伪装成源码失败或声称已被预检消除。两轮最终成功运行约 28 分钟，不代表端到端任务只用了 28 分钟。

## 0.1.45 当前构建档位（2026-11-13 scoped delta）

固定源码目标：`3032ca5199dbd151be0b2cd006fba191b87cc1e8`。以下为本轮源码锚点与既有定向回归层级；设备、性能和发布结论另见验收索引。

release/DEFAULT_BUILD_TAGS（Darwin）、DEFAULT_BUILD_TAGS_WINDOWS、DEFAULT_BUILD_TAGS_OTHERS 当前均纳入 with_trusttunnel 与 with_awg；未启用 AWG 的构建对相关配置明确报错。Windows 的 Cronet 消费仍需要 with_purego。构建标签、root pin、嵌套 pin 与 source-lock 必须作为同一版本合同核对。


## v0.1.44 的已执行发布与阻塞（Observed release and gates）

`VERIFIED_CI`：[Release preparation 42391062041](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/42391062041) 在最终候选 `3b6ec64f7145a2add99656d47caaa4f22a1cc478` 上通过；[Verify 42391024793](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/42391024793) 和 [Release contract 42391024692](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/42391024692) 同 SHA 成功。[Kernel release 42391992312](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/42391992312) 的全部生产、Verify、race、stage、publish 作业成功。公开 [内核 v0.1.44 Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.44) 非 draft、非 prerelease，tag 剥离到该 SHA，8 项附件经 API 回读；自动发布时正文为空，后来按本版 `CHANGELOG.md` 补写，当前正文非空。独立的 [Satelite Release APK 42393794665](https://github.com/Piggy-Cat-bit-shadow/satelite-one/actions/runs/42393794665) 由客户端 tag push 触发，在客户端 `22ba907d62c23f09272117134a04e3bc96962520` 上完成双 ABI APK 构建、`signed-by-user` 校验和发布；[公开 Satelite v0.1.44](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.44) 的 5 项附件经 API 回读。附件元数据及工作流内部校验不等于本地重新下载逐字节验包，也不证明设备行为。

本版 preparation 首次尝试在自动前移 Apple gitlink 后被旧的 `VERIFIED_APPLE_SHA` 阻断；对新 Apple 源码运行 ABI 访问器探针并核对差异后，更新已验证 SHA，再重跑 preparation。一次新候选推送由 Actions `GITHUB_TOKEN` 发出，未自动生成 Verify/Release contract；对最终 SHA 手动派发门禁后重新运行 preparation。早期 Verify 的 `route/active_stall_teardown_test.go` 丢失非阻塞通道信号，修成容量 1 后在新 SHA 通过。首轮 Kernel release 的 contract 检查使用 `grep -v | grep -q`，在 `pipefail` 下因 SIGPIPE 偶发误报 workflow 未调用 `evidence`；`3b6ec64f7` 改为单进程 `awk` 检查，重新冻结并完整构建后发布。需要改源码或工具时不能复用旧 run 的构建资产；流程见 [Release 指引](../../docs/RELEASE-WINDOWS.md)。

## v0.1.42 与后续发布工具增量（Release workflow delta）

新发版由 `kernel-release.yml` 编排，冻结后并行启动各产者，Windows 安装器可先以候选身份构建，自签 IPA 与 Apple GUI 验证消费同次 Libbox。stage 按 run 内的 artifact ID 和摘要取包，publish 复核同一批字节后才晋升。旧 `release.yml` 用于有 tag 的恢复。v0.1.42 的运行与八个资产回读见[交接记录](../../docs/releases/RELEASE-0.1.42-HANDOFF.md)。

`ead08b043` 修正 preparation 暂存覆盖 gitlink 的问题，并输出 Satelite 后续交接。Satelite 从其仓库推送自身 tag 触发签名构建，须验收双 ABI 才完成整轮 Release。TF 在内核正式版验收后独立进行（这句记录 v0.1.42 时的流程：当时只有 `scripts/publish-apple-beta.sh` / `release-apple.sh testflight` 的人工流程；自动化入口 `apple-testflight.yml` 直到 `44af7edea` 才加入，当前 claim status 见 v0.1.59 事实块与 `Known limitations`）。执行步骤见 [Release 构建指引](../../docs/RELEASE-WINDOWS.md)。

## v0.1.39 的历史发布契约（Historical release contract）

正式 release.yml 已将 iOS 自签完整 IPA 纳入统一资产契约；公开 API 核对共 8 项。Windows 安装包仍为必需产物，Release 选择既有成功运行，缺少安装包不能靠命令行 core 替代。Mac DMG 虽有构建路径，不在该版正式附件内。
自签工作流手动 dispatch，名称有 experiment 不表示产物不被正式发布；复用 Libbox 前验证父 SHA/版本/hash。source-lock 核对实际 pseudo-version，flatten 依据同一附件契约，不维护第二份易过期的数量清单。
最终标签 fc7e40024 的 Verify、发布契约、各平台、Apple、自签、Windows installer/runtime audit 与 Release 运行已按 API 核对 success；具体链接及范围见 [v0.1.39 说明](../../docs/releases/v0.1.39.md) 与 [增量校准](../CALIBRATION-2026-11-05.md)。这不是独立设备验收。
以下旧门禁清单与缺失证据只适用于各自注明版本，不能据旧 pin 宣称当前发布尚未接入自签。

## v0.1.34 Apple 检查与证据（v0.1.34 Apple checks and evidence (2026-10-31)）

在 v0.1.34 固定目标上，父仓库中的 Apple gitlink、ABI 检查常量和冻结锁文件都指向 `044e6d5447eb`；
此前的候选版本已合入 Apple `main`。

Libbox 的构建和打包迁移到共享 composite action 后，`check-apple-source-selection.sh` 和
`test-apple-beta-publish.sh` 的断言也随之更新：工作流不再内联构建或打包命令；action 中各有
一份实现，工作流从两个位置调用它。`check-release-workflows.py` 会检查这一结构。结构检查
通过不能证明应用已在设备上运行。

在父级 `0067b03` 上，[Verify 40819594893](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/40819594893)
与 [iOS Apple 运行 40819615363](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/40819615363)
成功。后者使用 Apple `044e6d5`，构建了 Libbox 与 iOS，跳过了 macOS。另一次成功的
[macOS 运行 40776674407](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/40776674407)
用的是父级 `ed0f3dc`，而不是 `0067b03`，它的 iOS 任务被跳过。[Release 40824078971](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/40824078971)
在 `0067b03` 上成功。以上都是先前观测到的运行，本次刷新没有重新派发。

## 2026-10-29 目标下的发布冻结与 Apple 验收（Release freeze and Apple acceptance at the 2026-10-29 target）

`release/dependencies.json` 声明各依赖的来源仓库、分支和更新策略；实际使用的版本则记录在
Go replace 指令和客户端 gitlink 中。`scripts/ci/release-freeze.py` 负责解析分支头、比较固定
版本、应用符合条件的更新，生成并验证 `release/source-lock.json`。只有来源可比较时才能
更新 `update` 类依赖；分支缺失或发生分歧会导致检查失败。

29 个 Cronet 原生归档的策略是 `controlled`，不会由该流程自动更新。Desktop 内的 Dashboard
只作 `report`，因此需要按 Dashboard → Desktop → 内核的顺序修复。锁文件记录构建使用的
固定版本，不记录不断变化的分支头；验证覆盖根模块和 test 模块的 Go replace、Cronet 一致性
及客户端 gitlink。如果 Desktop 未检出，嵌套 Dashboard 检查会标记为 SKIPPED；版本号不一致
只产生备注，不使验证失败。

`.github/workflows/release-prepare.yml` 只能手动触发，并不自动发布。它解析并检查来源、应用
允许的更新、整理依赖、生成快照并执行门禁；只有内容发生变化时才提交和推送。打标签之前，
流程要求候选提交的精确 SHA 已有成功的验证证据。dry run 不会创建候选提交，不能当作候选
提交的验证证据。

Apple ABI pin 检查在候选提交之后执行，因为它读取 `HEAD`。准备实际发布前应重新检查工作流；
不能仅凭版本文件或 lock 文件判断发布已经完成。

`client-apple.yml` 只支持手动触发。输入 `apple_client_sha` 要求完整的 40 位小写 SHA；
如果它与仓库变量冲突，工作流会拒绝执行。没有覆盖值时，工作流在本次运行中解析一次 refs
文件指定的分支头，其结果可能与父仓库 gitlink 不同；正式发布需要选择冻结的版本。

同时构建 iOS 和 macOS 时，两者共用一次构建的 Libbox 产物。只构建 macOS 时，同一个 composite
action 会在 macOS 任务内构建 Libbox，省去额外的 macOS runner。此模式允许上游 Libbox 任务
被跳过，但不允许它失败后继续。两条路径最终都验证 manifest 并安装产物。结构检查不能证明
macOS 工作流已执行，更不能证明设备行为。

历史 `dbcfc1d` 目标上已有的 [Verify 运行 40765511913](https://github.com/Piggy-Cat-bit-shadow/sing-box/actions/runs/40765511913)
是取消，不是通过。刷新本身请用只改文档的 `[skip ci]` 提交；绝不要只为验证一次知识更新
去手动派发 Actions。

> **范围更正，2026-10-28：** 下面的 v0.1.9 工作流普查只属于历史，不是
> 当前树的清单。尤其 `.github/workflows/windows-boxdd-tests.yml`
> 声明了一个 Windows runner、受路径过滤的 push/PR，以及针对 boxdd 测试的手动派发。
> 这是 `VERIFIED_SOURCE`，不能证明任何一次具体运行执行过或通过。如果要依赖下文所述的其他门禁覆盖范围，
> 请先重新读当前工作流与运行记录。
>
> 当前树有 **19** 个工作流文件。五个不在普查中，也没有归属小节：
> `apple-tls-verify.yml`、`linux-dns-verify.yml`、`linux-masque-verify.yml`、
> `linux-netns-verify.yml`、`linux-platform-verify.yml`。它们只是已声明的源码，不能证明
> 运行过；声称 CI 已覆盖之前，请直接检查它们。

**更晚的运行证据：** GitHub Actions [Verify 40602193497](https://github.com/Piggy-Cat-bit-shadow/sing-box/actions/runs/40602193497)
与 [Android Core ARM64 40602193557](https://github.com/Piggy-Cat-bit-shadow/sing-box/actions/runs/40602193557)
都报告在 `1ff0af39110d4bd4044c817a0bf209ff01e21f7a` 处成功。对这些工作流与这个 SHA，
这些运行级结果是 `VERIFIED_CI`；但它们不能确立后续的 Cronet 固定值行为，
也不能确立单个测试覆盖、产物发布或设备行为。

**v0.1.31 运行证据：** [Verify 40605271219](https://github.com/Piggy-Cat-bit-shadow/sing-box/actions/runs/40605271219)
在 `cb71cf80d72` 上成功完成。race 任务的日志对所声明的 route、
dialer、scheduler、Mieru 与 adapter 包报告 `ok`；带标签的 `common/ktls` 单元包也报告
`ok`。这些都不证明真实的内核 splice，也不证明所有平台。[Apple client 40606786576](https://github.com/Piggy-Cat-bit-shadow/sing-box/actions/runs/40606786576)
报告成功，但 ABI 日志显示 **PARTIAL**：Swift 访问器探针因引用源文件缺失而被跳过；
运行解析出 Apple 源码 `3aedd7417488`，绑定与 gitlink 检查都报告通过。签名预检在未签名
模式下被跳过。成功的 [Release 40609827203](https://github.com/Piggy-Cat-bit-shadow/sing-box/actions/runs/40609827203)
报告，下载、验证与发布步骤对这个 SHA 都成功。以上是运行记录，不是对已下载资产字节或
设备行为的独立本地检查。

**范围：** `.github/workflows/*`、`scripts/ci/*`、`verify-evidence/*`、`release/*`，以及未来的
AI 可以或不可以声称“已验证”的内容。

**在修改工作流、门禁脚本、发布步骤时加载本模块，或**在引用任何
既有证据之前**加载它。**

**本模块中唯一最重要的一条规则：***CI 任务的声明不是这个任务已运行的证据，
单元测试不是互操作，静态审计不是设备行为，一个平台的 PASS 不是
全平台 PASS。* 下文每一行都按这个标准分级。

---

## 1. v0.1.9 处的历史工作流普查（Historical workflow census at v0.1.9）

**在 `v0.1.9` 基线上实测。普查中有四道自动门禁。** 本节早先的版本称
`verify.yml` 是“唯一的自动门禁”，并列出九个工作流；当时树里有十二个，
其中三个完全不在这份列表中。相信旧表格的读者会以为，一次动到发布工具链、移动端契约、
或 Windows 运行时审计的 `push` 没有被检查。

| 工作流 | push | PR | dispatch | `workflow_run` | 备注 |
|---|---|---|---|---|---|
| **`verify.yml`**（“Verify”） | `testing` | 全部 | 是 | — | **源码**门禁 |
| **`release-contract-verify.yml`**（“Release contract verification”） | `testing`、`release/**`、`fix/release-asset-contract` —— **受路径过滤** | 受路径过滤 | 是 | — | **发布工具链**门禁；见下文 |
| **`mobile-contract.yml`** | 是 | — | 是 | — | 移动端契约 |
| `android-core-arm64.yml` | `testing` —— **受 `paths:` 过滤** | — | 是 | — | Android ABI |
| `client-desktop-windows-runtime-audit.yml` | — | — | 是 | **是** | 在桌面产者之后运行，不在 push 时 |
| `client-apple.yml` | — | — | 是 | — | |
| `client-desktop-windows.yml` | — | — | 是 | — | |
| `client-macos.yml` | — | — | 是 | — | |
| `interop-xray.yml` | — | — | 是 | — | |
| `release.yml` | — | — | 是 | — | |
| `server-linux-amd64.yml` | — | — | 是 | — | |
| `windows-core-amd64.yml` | — | — | 是 | — | |

必需检查与分支保护配置**不在仓库中**；不要猜。仓库里*确实*有的，是可能贡献一项
检查的工作流集合，也就是上表。

### push 门禁受路径过滤，而过滤器就是契约（The push gate is path-filtered, and the filter is the contract）

`release-contract-verify.yml` 的 push 触发器只关注发布工具链相关路径。产品源码、文档和报告不在该检查的输入范围内；如果一次 push 没有涉及列出的路径，就不会触发这项检查。

路径列表通过 YAML anchor `&release_tooling_paths` 统一声明，再供 `pull_request:` 引用，避免 push 与 PR 的过滤范围不一致。`workflow_dispatch` 也需要保留：带 `[skip ci]` 的依赖同步不会触发 push 检查，冻结候选仍需要能够按需取得对应 SHA 的发布证据。

> **两个路径过滤器，两种不同的陷阱。** `android-core-arm64.yml` 与
> `release-contract-verify.yml` 都收窄了 push 触发器。因此新增一个顶层目录，
> 可能**静默丢掉**一次确实影响它的改动所触发的 Android ABI 验证或发布契约验证。
> 假设任一者已被检查之前，先看列表 —— 如果你添加了发布路径依赖的文件，
> 请在同一次改动中把它加进 `release_tooling_paths`。

### `verify.yml` —— 源码门禁，逐步（`verify.yml` — the source gate, step by step）

| 步骤 | 运行什么 | 证明 | 无法证明 |
|---|---|---|---|
| 发布门禁自检 | `scripts/ci/test-release-artifacts.sh` | 发布选择逻辑会拒绝坏证据 —— 针对一个 **mock `gh`** | 真实的 `gh`/API 也如此行为 |
| gofmt | `gofmt -l` 作用于 10 个目录 | 格式 | 任何语义 |
| gomobile 单一来源 | `test-gomobile-toolchain.sh` | 单一声明之外没有版本字面量 | 网络部分靠 `GOMOBILE_TOOLCHAIN_TEST_INSTALL=1` **可选加入**，此处未运行 |
| 嵌套模块完整性 | `check-go-module-integrity.sh --require-checked test` | `test` 模块解析到与根相同的 fork 固定值 | 运行时行为 |
| test 模块类型检查 | 在 `test/` 内运行 `go vet` | 嵌套模块能针对**本**树编译 | 测试通过 |
| 构建标签策略 + linkname | `go test -count=1 ./cmd/internal/...` | 标签组合与 `-checklinkname=0` 契约 | — |
| 固定上游假设 | `scripts/ci/verify-upstream-assumptions.sh` | 改变*含义*的上游修订变更 | — |
| **无标签构建** | `go build ./...` **以及 `go test -run '^$' ./...`** | 每个包在无标签下都能构建，且**每个测试二进制都能编译并链接** | **任何测试会 PASS** —— `-run '^$'` 运行零个测试 |
| 带标签构建 | `go build -tags … ./...` | 在服务器 profile 下可链接 | — |
| 构建矩阵 | 为 8 个包树交叉构建 linux/amd64、windows/amd64、freebsd/amd64、darwin/arm64 | 那些包按 GOOS 编译 | 什么都不运行 |
| cronet 来源 | `verify-cronet-provenance.sh apple` | `replace` 指令解析到 fork 归档的字节 | — |
| **race，fork 数据路径** | `go test -race … ./common/trafficclass/... ./common/trafficsched/... ./common/dialer/... ./protocol/direct/... ./protocol/mieru/... ./protocol/tun/... ./route/... ./adapter/...` | 该任务运行时指定树中的 race 检查 | **根包不在列表中**，`./protocol/masque` 也不在 |
| 配置接口的竞态检测 | `go test -race … ./option/...` | `option` 中的竞态 | — |

> **历史 v0.1.9 观察：** 根验收套件只被编译，当时声明的源码门禁并没有执行它。
> 当前 `verify.yml` 在 `cd test` 之后运行 `TestNetLogEventCount`：那属于独立的测试模块，
> 不是本仓库的主根包。把根验收覆盖归因于它之前，请先检查当前命令与
> 确切运行记录。历史本地命令见 §4。

发布路径只用显式选定运行的证据。不要说每个产物工作流都只能手动派发：
`android-core-arm64.yml` 也声明了到 `testing` 的受路径过滤 push，而它的注释把用于
产生发布证据的手动派发单独区分出来。请检查每个工作流当前的触发器与实际运行，
不要从一次合并推断执行。

---

## 2. 门禁接线 —— 什么在运行、什么被声明、什么仅仅是存在（Gate wiring — what runs, what is declared, and what is merely present）

**以下核对针对 `v0.1.9` 基线。** 旧版曾将十二个脚本列为没有运行入口，但其中四个在该基线上已有调用方。下表列出几项更正；工作流有可能继续变化，使用前应重新核对目标版本。

| 脚本 | 先前的说法 | 现在实测 |
|---|---|---|
| `verify-release-acceptance.sh` | “在一条注释中被提及，从未被调用” | 独立的自检由 `release-contract-verify.yml` 调用；`verify.yml` 当前在注释里提到这个检查器，而不是直接调用 |
| `verify-fork-handoff.sh` | “同上 —— 只有注释” | **被调用** —— `verify.yml` |
| `check-macos-app-name.sh` | “只有注释” | **被调用** —— `client-apple.yml` |
| `check-macos-client-config.sh` | “只有注释” | **仍然只有注释** —— `client-macos.yml:46` 是一条注释，且没有工作流或脚本调用它 |

### 旧列表所混淆的那一区分，以及它为何仍然重要（The distinction the old list collapsed, and which still matters）

`verify-release-acceptance.sh` 是一个容易误读的例子：它已被调用，但**不是发布路径上的门禁**。`release-contract-verify.yml:311` 中的步骤只是自检，验证严格验收检查器仍会拒绝 18 个 API 快照中的无效证据；发布路径本身没有调用该验收引擎。

因此有**三种不同状态**，把任意两种混为一谈都会得出错误答案：

```text
WIRED        something in a triggered workflow invokes it      -> a red run is possible
DECLARED     a workflow comments that it is a gate             -> a red run is NOT possible
PRESENT      the script exists and nothing references it       -> nothing happens at all
```

因此，`verify-release-acceptance.sh` **已接入自检，但验收引擎没有接入发布决策**。发布路径以 `release.yml` 和 `release-artifacts.sh` 为准（§5）。不要把工作流对门禁的文字声明当成发布时确实执行该检查的证据。

### 在此基线上仍确实未接线的（Still genuinely unwired at this baseline）

`check-satelite-one-core-pin.py`、`test-apple-links.py`、`verify-cronet-ios-archive.sh`、
`run-jiejie-suite.sh`。

`check-libbox-abi.sh` 不属于未调用脚本：`verify.yml` 运行 `--pin-only`，通过 Git 比较 gitlink 与 `VERIFIED_*_SHA` 常量；`client-apple.yml` 则针对已检出的客户端源码运行完整检查。后者通过该脚本调用 `apple-abi-provenance.sh`、`apple-abi-probe.sh` 和 `probe-accessors.py`。声明调用不等于某次运行实际执行或通过，还需核对日志。

**在 Windows 接口范围审计中被删除**（`refactor/windows-upstream-minimal-surface`）：
`ci/windows/Test-DaemonServiceRegister.ps1` 与 `ci/windows/Test-InstallerLegacyAdoption.ps1`
都处于 PRESENT 状态 —— 脚本存在，却没有任何东西引用 —— 因此被移除，而不是当成死代码
留着。同一趟还检查了
`clients/desktop/scripts/test-legacy-service-ownership.ps1` 与
`test-install-directory.ps1`，两个都**保留**：前者被 `verify-desktop-identity-consistency.py:348`
引用，后者是安装目录宏唯一的回归覆盖。两者也都没有被任何工作流调用，因此仍是 PRESENT，
需要接线，而不是删除。

**历史 v0.1.9 清单；当前工作流引用请重新复检：** 当时没有任何东西引用的测试标签 ——
`trafficresearch`（`common/trafficsched/adaptive_research_test.go`）、
`p2ios`（三个 `experimental/libbox` 文件）、`tlsfragment_integration`
（`common/tlsfragment/integration_test.go`，还受 `t.Skipf` 门控）、`force_stdio`（只被一个
本身已死的 `Makefile` 目标引用）。**在那次历史审查中，这些文件里的测试函数从未在任何
已声明配置中运行过。**

**一个已死的 `Makefile` 目标** —— `make test` 跑不通：第一条命令不带标签，而 `TAGS_TEST`
（用在两行上）**在仓库里任何地方都没有定义过**，展开后为空。

重新检查时，不要只提取简单的 `run:` 行：多行 shell 步骤中调用的脚本可能被漏掉，例如 `server-linux-amd64.yml:742` 处的 `check-reference-coverage.sh`。旧列表也早于 `release-contract-verify.yml`，不能用于判断该工作流中的调用。应逐项检查目标版本的工作流和调用链。

---

## 3. `verify-evidence/` —— 按其自己写下的规则已过期（`verify-evidence/` — stale by its own written rule）

`verify-evidence/README.md:5-8` 写明了这个目录的完整性规则：

> *"…A log whose header names a different `HEAD` than the branch tip is stale and must be regenerated
> rather than trusted."*

（中文：……头部所指的提交与分支顶端不同的日志已经过期，必须重新生成，
不能直接信任。）

**13 份日志都记录 `### HEAD: cfc77dc51ab7322e993b8ae0b94b96db59e48f47`。** 该提交比 `a267e99` 落后 101 个提交，比当前基线落后 1,214 个提交；它是严格祖先，没有发生分叉。

不仅源码版本较旧，相关门禁文件也发生了变化：`git diff --name-status cfc77dc5 HEAD -- scripts/ci .github/workflows release clients`
返回 **15 个修改 + 1 个新增**文件，包括 `check-libbox-abi.sh`、
`check-apple-source-selection.sh`、`test-apple-signing.sh`、`apple-client-source.sh`、
`release-artifacts.sh`、`apply-desktop-branding-overlay.py`（自这份记录以来已退役 —— 静态
品牌现在位于固定的 desktop fork 中，`inject-desktop-release-version.py` 取代了它）、`build-apple-libbox.sh`
**以及 `clients/apple` 本身**。因此这些证据描述的既是一棵更旧的树，**也**是
它所覆盖门禁的旧版本。

`README.md:53-59` 还记录：修复前的记录被**有意删除**，免得这个目录
读起来像当前结果与被取代结果的混合 —— 这意味着复检者看不到
失败，只看得到修复后的通过。而 `check-libbox-abi.log` 的结尾是
`PARTIAL: … the call sites were NOT verified by this run`，`gates.tsv` 却把这一行记为退出码 0
—— 一道跳过却报告成功的门禁，正是
`check-go-module-integrity.sh:165-167` 指出的失败模式。

> **证据级别：`cfc77dc5` 处的 `VERIFIED_ARTIFACT`，且已过期。它不是针对 `a267e99` 的证据。**
> 生产基线上**只**靠 `verify-evidence/` 的任何东西，在生产基线上都是 `UNVERIFIED`。

### 历史 v0.1.9 审查中缺失的证据（Evidence absent from the historical v0.1.9 review）

本表记录那次审查在当时树里发现的内容。它不是“后来的 GitHub Actions 运行或外部证据
不存在”的主张；按范围限定的运行记录见上文，受审目标的相关运行请自行检查。

| 主张 | 在何处被宣告 | 实际存在什么 |
|---|---|---|
| 对若干分支线触及的 30 个包的压力测试结果 | `KNOWLEDGE/reports/release/BRANCH_CONSOLIDATION_TO_TESTING_FINAL.md:452-458` | **什么都没有。** 第 451 行字面上就是 `<!--STRESS_RESULTS-->`，下一节从 `:453` 开始。这是任何根报告中唯一的 HTML 注释占位符。 |
| 任何包的 `-race` 结果 | 所有报告 | 哪里都没有；一致报告为未运行，而本应产生它们的 CI 步骤在树里不留记录。 |
| Apple 子模块可达性 | `KNOWLEDGE/reports/release/CORE_0.1.6_FINAL_CLOSURE_REPORT.md:132-138` | 需要一台带这个子模块、并且有网络的主机。 |
| 设备 / 模拟器 / iOS / Android 运行时运行 | 各 Apple 报告 | 没有。`KNOWLEDGE/reports/release/APPLE-PARENT-FINALIZE-REPORT.md:198-203` 把门禁层记录为 `SKIP`，把整体裁决记录为 **`PARTIAL`**，因为有一层被跳过，*"which is deliberately not reported as PASS"*（中文：这一层有意不报告为 PASS）。 |
| 实时 Xray / quic-go / masque-go 互操作 | `interop-xray.yml`、`server-linux-amd64.yml` | 仅工作流声明。`verify-evidence/` 中没有产物。QUICHE 实时互操作测试已被**删除**（`0a3993a8c`）。 |
| Windows PE / MSI / Authenticode / 驱动签名 / 服务生命周期 | 九个 `scripts/ci/windows/*.ps1`、`client-desktop-windows.yml` | 仅声明。`windows-core-amd64.yml` 在 **ubuntu-latest** 上运行且只检查符号；桌面工作流只能手动派发；树里没有归档任何 `.ps1` 输出。 |
| Docker 支撑的 fixture | `test/docker_test.go`、`test/openvpn_test.go` | 未运行 —— 没有 daemon。注意 `test/docker_test.go` **没有跳过守卫**。 |

### 仓库自己的发布裁决（The repository's own release verdict）

历史审查时，`docs/RELEASE-CERTIFICATE.md` 开头是：

```text
NOT READY FOR A STABLE MILESTONE
```

并列出那次审查缺失的数据面与 Apple 签名证据。不要把这些历史缺失主张推广到更晚的
发布；请针对确切的目标与平台取证。

**这份文档的第三条主张现在已过期，而它最有可能被重复。** 文档
记录 `dns/transport/local.(*DBusResolvedResolver).loopUpdateStatus` 中一处*已知、未修复的* goroutine
泄漏，并据此把 `test/` 模块的 box 级测试排除在 push CI 之外。
**泄漏已修复** —— 由 `6b495134c` 修复，这个提交添加了 `signalLoopStop`/`signalLoopDone`/`signalLoopOnce`、一个
停止通道 `select`、`RemoveSignal`，以及 `Close()` 中的一次**汇合（join）**
（`local_resolved_linux.go:60-62`、`:188-189`、`:221-223`、`:356`、`:367`）。见 `dns-demand.md` §6。

> **两个后果：** 不要再报告这个泄漏，也**不要采用那份文档提出的修复** ——
> 关闭 dbus 信号通道会导致 panic，因为 dbus 是发送方。它据此论证过的 CI 排除
> 可以重新考虑；那是 CI 决策，不是知识决策。

这也是本模块那条一般规则的好例证：**本仓库里的一份文档是带日期的主张，不是事实。**
它引用的路径（`:347-349`、`:216`）已经不再指向它所描述的代码。

---

## 4. 复检者必须实际运行的命令（The commands a re-checker must actually run）

下面的块记录一次历史 Windows 环境搭建与测试选择。这些路径与标签选择
不是可移植的默认值，更晚的工作流也已把 `protocol/mieru` 纳入 race 列表。复用之前，
请先确定当前的 Go 工具链、目标 profile 与工作流命令；本地 2026-10-28 的
pin-only 检查用的是 MSYS2 bash，记录在 `ACCEPTANCE.md` 中。

```powershell
# --- environment (Windows amd64) ---
$env:GOROOT='C:\src\_toolchain\goroot'; $env:GOPATH="$env:USERPROFILE\go"
$env:GOMODCACHE="$env:GOPATH\pkg\mod"; $env:GOTOOLCHAIN='local'; $env:CGO_ENABLED='0'
$env:PATH="C:\src\_toolchain\goroot\bin;C:\src\MinGit\cmd;$env:PATH"
Set-Location 'C:\src\kb-stage2'
$OTHERS = (Get-Content release\DEFAULT_BUILD_TAGS_OTHERS -Raw).Trim()
$ALL    = (Get-Content release\DEFAULT_BUILD_TAGS -Raw).Trim()

# 1. THE ROOT DESIGN-GUARANTEE SUITE. Correct tag set is OTHERS, not DEFAULT_BUILD_TAGS.
#    DEFAULT_BUILD_TAGS carries with_naive_outbound, whose cronet dependency cannot build here.
#    Measured at the release baseline: ok, 5.459 s, exit 0.
go test -count=1 -timeout 10m -tags "$OTHERS" .

# 2. Named contract tests only
go test -count=1 -tags "$OTHERS" -v -run 'TestFalseDenyMatrix|TestConsumerDemandContractIsProvableOnly|TestTheCrossKindGraphReadsPublishedAdapterFacts|TestDestinationDNSOwnershipIsVacuousForEveryLocalDialer' .

# 3. Lifecycle ordering + stress + goroutine census
go test -count=1 -tags "$OTHERS" -v -run 'TestTheReuseVerdict|TestTheSleepEdge|TestOneHundred|TestNoResurrectionAfterClose|TestTheBridgeUnderConcurrent' .

# 4. Subsystem suites that are green untagged (measured)
go test -count=1 ./common/sniff/... ./common/runtimecoord/... ./common/physicalpath/... ./adapter/... ./route/... ./dns/... ./experimental/libbox/... ./common/dialer/...

# 5. MASQUE + bufgeom NEED tags. Measured: 412 s, 1317 PASS / 0 FAIL / 0 SKIP, exit 0.
#    (bufgeom 0.09 s, transport/masque 8.0 s, protocol/masque 408 s — the last is dominated by
#     TestMasqueRestartCyclesDoNotLeakLoops at 240 s and TestMasqueLifecycleKeepsOneLoop at 150 s.)
go test -count=1 -timeout 15m -tags "$OTHERS" -v ./common/bufgeom/... ./transport/masque/... ./protocol/masque/...

# 6. The scheduler (slow: 106 s, dominated by four contention experiments)
go test -count=1 ./common/trafficsched/... ./common/trafficclass/...

# 7. Race — needs cgo; BLOCKED on a host without a C compiler
go test -race -count=1 -timeout 30m -tags "$ALL" ./common/trafficclass/... ./common/trafficsched/... ./common/dialer/... ./protocol/direct/... ./protocol/tun/... ./route/... ./adapter/... ./option/...

# 8. Gates — every *.sh needs bash, absent in a MinGit-only environment
bash scripts/ci/verify-upstream-assumptions.sh
bash scripts/ci/check-go-module-integrity.sh --require-checked test
bash scripts/ci/verify-cronet-provenance.sh apple
bash scripts/ci/check-apple-source-selection.sh
bash scripts/ci/check-libbox-abi.sh --pin-only  # wired in verify.yml; full gate in client-apple.yml
```

**本次审计实测，以便复检者知道“预期”是什么样：**

| 命令 | 结果 |
|---|---|
| `go build ./...` | **退出 0** |
| `go build -tags "$OTHERS" ./...` | **退出 0** |
| `go build -tags "$ALL" ./...` | **退出 1** —— cronet 构建约束，符合设计 |
| `go test -count=1 .` | **退出 1** —— 12 个标签缺失引起的失败 |
| `go test -count=1 -tags "$ALL" .` | **环境搭建失败** —— 测试二进制无法构建 |
| `go test -count=1 -tags "$OTHERS" .` | **退出 0**，`ok 5.459 s` |
| `go test -count=1 ./...`（无标签，168 个包） | **退出 1** —— 78 ok / 3 FAIL（`root`、`protocol/masque`、`common/tls`）/ 87 个无测试文件 |
| `go test -count=1 ./common/sniff/...` | **退出 0**，`ok 5.83 s`；文档记载的偶发失败**未**复现 |
| `go test -count=1 ./experimental/libbox/...` | **退出 0**，`ok 0.708 s`；verbose 模式 39 PASS / 0 FAIL / 0 SKIP |
| `go test -count=1 -tags "$OTHERS" -v ./common/bufgeom/... ./transport/masque/... ./protocol/masque/...` | **退出 0**，412 s，1317 PASS / 0 FAIL / 0 SKIP |
| `go test -count=1 ./common/trafficsched/... ./common/trafficclass/...` | **退出 0**，106.4 s / 0.03 s；51 个测试，0 跳过 |
| `go test -race …` | **BLOCKED** —— `go: -race requires cgo` |

**复发时需要调查的历史失败与偶发失败：** 先前的观测不能证明原因，也不能排除在其他
目标或主机上出现新的回归。

| 项目 | 历史观测 | 范围与后续 |
|---|---|---|
| `common/tls` `TestWindowsClient*TLS13` | 本地握手测试在这台 Windows 主机上以 `unexpected EOF` 失败；个别用例可复现 | 原因未知；不要从这次观测推断缺少 TLS 1.3 支持，也不要推断是远程网络故障 |
| `common/sniff` `TestAgentFFrameShape*`、`TestTheSniffCensusMovesForExactlyOneLeakedGoroutine` | **对负载敏感**；失败测试的名称每次运行都不同 | 在修复版与未改动基线上各自隔离运行均有 5/5 通过的记载。此处一次绿色运行**并不**证明非偶发性。 |
| `protocol/group` `TestRecheckSingleFlightCollapsesABurst` | 对负载敏感 | 在两棵树上连续 20 次隔离运行均干净 |
| `common/trafficsched` 在 `-count=10` 下 | 约 18 分钟的人为 sleep 会触到超时 | 每个单独的测试都通过 |
| `protocol/masque` `TestMasqueRestartCyclesDoNotLeakLoops` | **单独 330 s** —— 慢，但没有挂死 | 已实测 |
| `common/trafficsched` 墙钟时间 | 106.2 s 对 106.4 s 基线 | 已实测 |

**与主机相关的那一组复现不了。** 报告把 `common/windivert`、`common/tlsspoof` 与
`common/tls` 称作“3 个既有的环境性失败”。此处实测：`common/windivert` → **25 PASS /
0 SKIP / 0 FAIL**，`common/tlsspoof` → **9 PASS / 0 SKIP / 0 FAIL**，包括报告称为
`windivert: open SCM: Access is denied` 的每一个 `TestIntegration*`。应这样理解：
这条主张**与主机相关，与树无关** —— 它描述的是某台机器的 WinDivert/管理员
状态，换一台主机就不成立。

---

## 5. 发布来源（Release provenance）

### 资产列表的单一权威（The single authority for the asset list）

**`scripts/ci/release-artifacts.sh` 拥有规范的公开资产列表，而且只在一个函数里推导它。**
这条规则是 `v0.1.8` 发布缺陷换来的：

> **一个事实 = 一个所有者（ONE FACT = ONE OWNER）。** `public_asset_names()`（`release-artifacts.sh:1706`）遍历
> `TARGET_WORKFLOWS`，为每个目标输出 `tarball` 名称加两个非 tarball 产物。四个
> 子命令都消费它，没有谁重新推导：`expected-assets`（`:1723`）、`check-upload`
> （`:1830`）、`publish-args`（`:1754`）与 `verify-public-release`（`:1798`）。

**出了什么问题，因为这是要避免重复的失败模式。** `v0.1.8` 发布时只有**六**个
资产，契约却要求**七**个（缺 `Libbox.xcframework.tar.gz`）。原因
不是缺少检查 —— 而是**对一个事实有三个权威**：`check-upload` 从
`TARGET_WORKFLOWS` 推导列表，通过了；`release.yml` 的 `gh release create` 带着一份含六个
文件名的*硬编码字面量*，上传了六个；`release.yml` 的回读又带着*同样的六个字面量*，于是
六个对六个，工作流变绿。**自洽地错误。** 只统计数量的检查
发现不了这一点，所以回读**按名称**比较。

现在禁止这个工作流持有第二份副本：`check-release-workflows.py` 断言
发布步骤*从* `publish-args` *取*列表，而且其中**没有**任何字面资产文件名。
把字面量加回来就是回归到那个确切的缺陷，检查器会失败。

### `release.yml` —— 草案优先，以及为什么顺序就是安全属性（`release.yml` — draft-first, and why the order is the safety property）

只支持 `workflow_dispatch`，要求 `inputs.tag`；`dry_run` 默认 **false**。**十七个步骤**，
顺序如下，而这个顺序本身至关重要：

```text
 1 check out the tagged commit                    (the SHA is the identity)
 2 check out the release tooling at that revision
 3 bind the tooling identity to the released commit
 4 require exact-SHA source and tooling evidence
 5 upload the evidence record
 6 resolve and validate the tag                   check-tag
 7 resolve the release version                    release-version
 8 decide whether this run may publish            publish-flag: anything but true/false dies
 9 select the CI runs for this commit             plan: ONE successful run per product workflow,
                                                  for THIS exact SHA
10 download the verified artifacts                from the SELECTED runs, not a fresh query
11 stage the Windows desktop installer
12 verify the downloaded artifacts                per platform: binary + .sha256 + BUILD-INFO, a real
                                                  sha256sum -c, platform read from the file's own
                                                  header, recorded commit must match
13 flatten the release assets
14 confirm the upload set is exactly the public contract        check-upload
─── the irreversible half ───
15 create the release (draft) and upload the canonical asset set   --draft, assets from publish-args
16 verify the draft carries exactly the public contract             verify-public-release
17 publish the draft as the stable release                          gh release edit --draft=false
                                                                    then verify-public-release AGAIN
```

**`publish-args` 是全有或全无。** 它验证契约中的每个资产都在磁盘上，失败时
**什么都不打印**，因此部分列表永远到不了 `gh release create`。这是
有意的属性，不是实现细节：验证时逐步打印路径，会让发布
带着失败之前恰好检查过的那些东西被创建出来。

**草案优先正是有缺陷的发布没被公开的原因。** 发布先创建为
**草案**，契约**按名称**验证这个草案，只有这时才发布。因此
缺一个资产，会停在公众看不到的草案上。`v0.1.8` 是反例：它
不是草案优先，六资产缺陷在任何东西把它与契约比较之前就已经公开了。

> **因此，“产品 CI 生产/证明产物；发布下载并重新验证那些确切的
> 字节，而不是重新构建它们”这一主张，只是限定于 `plan` 所选择平台的源码级描述。
> 请检查每个产者的触发器与所选运行：Android 也有受路径过滤的
> testing-push 触发器，所以并非每个产者都只能手动派发。

**平台覆盖。** `release.yml` 设置 `RELEASE_EXTRA_PLATFORMS: true`，`release-artifacts.sh`
只接受字符串 `true`/`false`（其他任何值都会终止）。设置之后，**Windows 与 Android
产物确实在发布集合中**；Apple IPA/DMG 仍被排除。

### 本模块记录过的一个缺陷 —— 现已修复（A defect this module documented — now FIXED）

本节早先的修订描述过一个**活动缺陷**：发布树的允许列表按每个目标构建成四个名称，
从未为 Windows 与 Android 产者上传的额外文件扩展，因此只要
`RELEASE_EXTRA_PLATFORMS=true`（发布工作流自己就会设置它），`verify` 就会以
`unexpected file(s) in the release tree` 终止。

**这在 `v0.1.9` 基线上已修复。** 允许列表现在有一个 Apple 分支
（`release-artifacts.sh:1378`、`Libbox.xcframework.tar.gz SHA256SUMS-LIBBOX.txt manifest.json
BUILD-INFO-LIBBOX.txt`）与按目标的各行并列（`:1381`），`die` 移到了 `:1396`。同一文件里
另外两处过期陈述也一起更正：说 Windows/Android *"deliberately NOT here"*（中文：有意不在此处）
的头部注释现在记录了自己曾这样说（`:79`），打印*"both platforms"*（中文：两个平台）的
循环现在解释了为什么那是错的（`:1403`）。门禁自己的自检扩成了一份**六条目**的规范
`SHA256SUMS`（`test-release-artifacts.sh:1909-1930`），旧 fixture 只断言两行，根本捕获不到
这个缺陷。

**保留这条已修复缺陷的记录，便于识别同类问题：** 允许列表与构建上传的文件集合应当一致，但两者一致并不能证明它们覆盖了所有必需产物。

### 不在范围内的是什么（What is out of scope）

`scripts/ci/verify-release-acceptance.sh` 强制一套**默认的必需工作流集合**，即
`verify.yml`、`interop-xray.yml` 与 `server-linux-amd64.yml`。**`client-apple.yml` 不在这套
集合里。** `verify.yml` 现在跑 Apple ABI 门禁的 **pin-only** 一半，完整门禁在
`client-apple.yml` 中运行；两者都能捕获 gitlink/常量不一致，但发布验收本身在
结构上仍然注意不到 Apple 固定值漂移，因为**发布路径根本不调用**
这个引擎；发布路径的权威是 `release.yml` + `release-artifacts.sh`。

### Apple 源码权威 —— 在此基线上被反转（The Apple source authority — INVERTED at this baseline）

本模块早期曾将 `clients/apple` gitlink 描述为构建的唯一权威，并称 refs 文件不得记录 SHA。该描述对应旧模型，不适用于此处审阅的工作流。

`release/apple-client-refs.env:31,42-45` 和 `client-apple.yml:268` 说明了新的选择方式：构建开始时从 Apple 客户端仓库解析出一个确定的 SHA，再以该解析结果校验检出。父仓库中的 gitlink 仍用于本地默认检出，但已发布构建不再默认要求与它相等；设置 `APPLE_CLIENT_REQUIRE_GITLINK=1` 可恢复强制相等检查。

这一调整减少了双仓库手动同步：在旧模型中，每个客户端版本都要先推进父仓库 gitlink；新模型允许工作流在构建时解析客户端来源。具体发布仍需遵守当前冻结和精确 SHA 的要求。
**构建来源与 gitlink 的职责：**

| | 权威 | 如何使用 |
|---|---|---|
| **构建选择** | **客户端仓库顶端**，构建开始时解析为确切 SHA | 已发布的 Apple 产物实际由什么构建 |
| **Gitlink**（`clients/apple`） | 本地默认检出；**不是**构建权威 | 与已解析源码相等只是一条**备注**，不是失败 |
| `APPLE_CLIENT_REQUIRE_GITLINK=1` | 可选加入 | 恢复**硬性** gitlink 相等（`client-apple.yml:319`、`:455`） |

**实测的固定值。** `scripts/ci/check-libbox-abi.sh` 中的
`VERIFIED_APPLE_SHA="044e6d5447eb1285c950bd12cee10effab641f5a"`，与 `git ls-tree HEAD clients/apple` 是**同一个提交**。
这个值在 2026-10-27 之前是 `6e559a4`，之后在 v0.1.28 路径监视器金丝雀中是 `3aedd741`，
v0.1.34 Apple 集成中是 `044e6d5`；常量与 gitlink 一起移动。但 gitlink 已不再
*选择*构建，**这种一致性是比本模块早先声称的更弱的证据**
—— 它只说明两者被人为地一起移动，不能证明构建用了它。

### `check-apple-source-selection.sh` 已被重写并且确实已接线（`check-apple-source-selection.sh` was rewritten and IS wired）

早先的修订说这个脚本*"could not have caught [pin drift] **by design** — every one of
its checks is self-referential to the gitlink"*（中文：**按设计**无法捕获[固定值漂移] —— 它的每一项检查
都以 gitlink 自身为依据），而且**没有任何东西运行它**。这两半现在都错了：

* **工作流已调用该脚本** —— `client-apple.yml:265` 运行它（`./scripts/ci/check-apple-source-selection.sh`）。
* **脚本已重写**，现在会验证与旧说明相反的行为。单副本
  方案检查保留了下来（`:124-129`“refs 文件不记录 SHA”、`:209-210`“两个 SHA 都不得被硬编码”），
  因为这些检查仍能防止*重复*权威 —— 但它现在还断言**移动 gitlink 不会移动
  iOS 源码**，以及**丢弃 gitlink 不会改变已解析的
  源码**。这正是反转后的权威模型所依赖的属性。

**实测：** 审计时在本机运行了脚本，结果为 **72 通过、0 失败**，退出码 0。这些断言属于 `VERIFIED_UNIT`，但只能证明脚本检查到的关系，不能证明解析出的修订就是使用者实际期望的版本。

因此，不能再说 Apple 固定值完全没有验证器：源码选择器及其测试已有调用方。剩余的限制是，这些检查不能独立证明解析出的修订就是使用者预期的版本。

### refs 守卫：它读取的是调用方环境，而不是文件（The refs guard: it read the caller's environment, not the file）

`scripts/ci/apple-client-source.sh` 在 source refs 文件之后，**在环境里**测试
`MACOS_APPLE_SHA` / `MACOS_APPLE_BRANCH`，判断这个文件是否被改回了
双来源模型。它分不清文件里的赋值与调用方的赋值，而调用方合法地
同时带着这两个名称：

```text
apple-client-source.sh resolve   emits MACOS_APPLE_SHA / MACOS_APPLE_BRANCH as historical aliases
                                 (:547-548, so an eval'ing caller survives `set -u`)
release-apple.sh                 exports them on to the builders                (:181)
```

于是 `resolve -> export -> assert-shared-source` 拒绝了 `resolve` 片刻之前刚打印的值，
把责任推给一个并不含这一行的 refs 文件。**`release-apple.sh testflight` 在它自己的输出上死锁**
—— 这是真实的发布阻塞，不是文档缺陷。`ece0fb9d2` 把那个测试换成
`refs_declares_platform_source()`：一个在 source **之前**先问**文件**的文本测试，因此
原始意图（“每个子命令都必须拒绝双来源的 refs 文件”）保留了，而答案不再
取决于谁调用它。refs 文件仍然不得声明按平台的来源；`export
NAME=` 这种写法也被拒绝。

证据：守卫的文本是 `VERIFIED_SOURCE`（`:88-105`）；行为是 `VERIFIED_UNIT` ——
守卫直接用十个用例进行了检验（三个是修复前守卫错误拒绝的、四个是它必须保留的拒绝、
三个是失败即拒绝/注释的近似命中），另有三个旧守卫对照用例
复现那次死锁。十三个全部通过。已发布的脚本本身需要 `bash`，审计主机上没有，因此
端到端运行 `apple-client-source.sh` 是 `BLOCKED_BY_ENVIRONMENT`。

---

## 6. 构建 profile（概要 —— 完整细节见 `build-pruning-release.md`）（Build profiles (summary — full detail in `build-pruning-release.md`)）

| profile | 内容 |
|---|---|
| `DEFAULT_BUILD_TAGS` | **Darwin** profile。包含 `with_naive_outbound`；当前 Windows Cronet 文件还要求 `with_purego`。 |
| `DEFAULT_BUILD_TAGS_OTHERS` | 同上**减去** `with_naive_outbound`。**这是通用/服务器集合。** |
| `DEFAULT_BUILD_TAGS_WINDOWS` | `DEFAULT_BUILD_TAGS` 加上 `with_purego` |

`verify.yml:337-338` 在树内声明 `DEFAULT_BUILD_TAGS` *"deliberately NOT used here: it
carries with_naive_outbound, and no Linux product links cronet."*（中文：有意不在此处使用：它
带 with_naive_outbound，而没有任何 Linux 产品链接 cronet。）这些名字有误导性，仓库
自己也知道。历史
`KNOWLEDGE/reports/release/CORE_0.1.6_FINAL_CLOSURE_REPORT.md` 中记录的 Windows 环境搭建失败，是对那个环境与
修订的证据，不能当作“当前 Cronet 缺少所有非 Apple 目标”的主张。当前固定 fork 的平台标签
与 Windows purego 测试的范围，见 `build-pruning-release.md`。

**两个 profile 只差一个条目。** 实测，逐字：

```text
DEFAULT_BUILD_TAGS        with_quic,with_dhcp,with_wireguard,with_utls,with_acme,with_clash_api,
                          with_tailscale,with_ccm,with_ocm,with_cloudflared,with_naive_outbound,
                          with_usbip,with_openvpn,with_openconnect,with_xhttp,badlinkname
DEFAULT_BUILD_TAGS_OTHERS … the same list with with_naive_outbound removed
```

> **历史校准发现（本次文档已修正）：`docs/BUILD-PROFILES.md` 曾说客户端 profile“添加了 `with_utls`”，当时该说法错误。**
> `with_utls` 在**两个**文件里都有。`with_naive_outbound` 是唯一的差异。相信
> 那句话的读者会把一次标签改动的作用范围定错。

---

## 7. AI 注意事项（AI cautions）

1. **不要把一项声明变成 `VERIFIED_CI`。** 引用确切的运行、SHA 与观测到的结果；
   上面链接的更晚运行是按范围限定的证据，不能证明每个工作流或产物。
2. **不要为生产基线引用 `verify-evidence/`。** 它自己的 README 就取消了它的资格。
3. **不要从仅编译的 CI 或另一个被过滤的根测试推断根 `box_*_test.go` 套件运行过。**
   请检查当前命令与它的运行记录。
4. **选择平台的实际标签 profile。** `DEFAULT_BUILD_TAGS_OTHERS` 省略 Naive；
   `DEFAULT_BUILD_TAGS_WINDOWS` 包含它并添加 `with_purego`。依赖与原生库
   是否可用，仍是独立的构建/运行前提。
5. **不要从无标签运行推断功能覆盖。** 部分 MASQUE 测试要求 `with_quic`；
   根包检查使用相应的 profile。请诊断实际失败，不要假设
   是回归或标签问题。
6. **不要把 `SKIP` 当作通过。** 本 fork 的跳过措辞（“NOT a pass”）是有意的。
7. **不要把一个平台的 PASS 当作全平台 PASS。**
8. **不要把 Apple ABI 状况描述为“一道坏掉的门禁”。** 见 §5。
9. **不要把 `release.yml` 描述为覆盖所有平台。** 它覆盖的是 plan 步骤所选择的内容，
   在 4–5 次手动派发之后。
10. **不要假设存在的脚本就是会运行的门禁。** 请先检查可达性。
11. **在实际目标与环境上调查复发的失败。** 历史偶发失败是
    背景，不能证明“新失败无害或原因相同”。
12. **不要在未检查 `android-core-arm64.yml` 的路径过滤器时就添加顶层目录。**
13. **不要静默删除 `<!--STRESS_RESULTS-->` 式的占位符。** 未填充的占位符是一条
    “这项证据从未被产生”的记录；那是信息。
14. **不要把本 fork 的 `docs/changelog.md` 呈现为本 fork 的变更日志。** 它是上游的。
15. **不要只读一份账本（ledger）的正文而不读它的横幅。** `docs/fork/v016-final-closure-ledger.md`
    在 `:465` 带有一节声明 *"HY2 ChromeParrot is BLOCKED on the pinned quic-go fork"*（中文：HY2 ChromeParrot 在固定的
    quic-go fork 上被 BLOCKED），而它自己的头部在 `:4-13` 恰好撤回了这一说法，声明
    `Config.InitialPacketSizeCeiling` 是在 ChromeParrot 覆盖**之后**应用的，因此一个被证实的 1232
    会在实际发送时生效，并指向 `protocol/hysteria2/hard_ceiling_wire_test.go`。如果只读这一小节，容易把已关闭的问题当成未解决。阅读这份台账时，应结合头部的更新说明理解正文中的历史记录。

## Known limitations

- **v0.1.63 外部差额**：Apple 真机与 macOS native-TUN 设备行为、Android VPNService/Doze、桌面真机、官方服务端互通未验证；TestFlight preflight `49636128815` / upload `49637140751`（build `202612152016`）只证明上传层，App Store Connect 处理完成与内部测试组可用性未回读；168 行内容完整性仍为 `CONTENT-COMPLETE=NO`，本版无新上游合并。
- **v0.1.62 客户端上游同步（发布后）**：Android/Apple/Desktop/dashboard fork `main` 已分别与上游真实合并（第二父 `8a3823d24` / `e2bc06de85` / `452d4c231` / `3a163ae`），behind 均 0；但为保持 0.1.62 的 gomobile Libbox ABI，客户端侧上游 `sing-ffi`/FFI value-type/连接查询与 Apple FII 迁移（`220fd57`、`82a31d9`、`39ba103`、`8a3823d` 的连接部分、`ca5794d`、`fa74d0e`、`e2bc06d`）没有吸收，未来内核升级到新 FFI ABI 后需要重新吸收。Android 客户端本地 `compileOtherDebugKotlin`、183 个单测和 AAR provenance gate 通过；Apple 仅完成 Swift 语法解析与仓库 Python 门禁，Xcode 构建/链接和真机测试未运行（本机 Windows，无 Xcode）。
- **v0.1.62 TestFlight**：preflight `49463308788` success、upload `49463412312` success，只证明上传层；App Store Connect 处理完成与内部测试组可用性仍未回读，由已有 ASC 权限的人接续。
- **v0.1.62 内容完整性**：168 行处置账本仍为 `CONTENT-COMPLETE=NO`（70 UNVERIFIED / 30 RE-LANDED-PARTIAL / 21 DEFERRED-PIN-CHAIN / 1 FORK-KEPT），历史合并已真实完成；真机安装、真实 IKEv2/Tailscale/DNS/ACME 对端接受保留为外部差额，按原 ID/宿主/接续人跟踪，不统一作为下一版前置。
- **TestFlight 上传**：v0.1.58 当时记为 `IMPLEMENTED-BLOCKED`（下方保留当时的阻塞证据）；**v0.1.60 已把上传打通**
  （预检 `48429107139`、上传 `48429434808`，构建号 `202612092321`）。
  当前状态按面拆开写，不再用一条状态覆盖两版：
  - 上传这一层：`IMPLEMENTED-VERIFIED`（有 run ID 与工作流自报的 PASS）。
  - **App Store Connect 处理完成与内部测试组可用：未回读**——上升为「已上传、处理中」，不能写成「已可安装」。
    所需动作：在 App Store Connect 里确认该构建号的处理状态与测试组可见性，并把结论写回本节。
  - 历史（v0.1.58，`IMPLEMENTED-BLOCKED`）：`apple-testflight.yml` 已实现，并在 0.1.58 上跑通预检
    （Xcode 27.0、iOS/macOS 27.0 SDK、2 个 Apple Distribution 身份、11 张 Store profile 由工作流每次运行临时安装）。
  归档在 CodeSign 失败：`FileProviderExtension.appex: errSecInternalComponent`——自托管 runner 会话下，
  签名 Mac 的**登录钥匙串处于锁定状态**，codesign 取不到私钥。
  - **所需环境/凭证**：在 runner 会话中解锁该钥匙串（需登录口令，应进受保护 secret），或建一个专用签名
    钥匙串并把口令放进受保护 secret 后由工作流解锁。
  - **下一步**：配置后以 `mode=upload`、`platform=ios|macos|both` 重跑同一 tag。
  - **证据**：run `46759984250` 的 `sign, export and upload` 步骤：`errSecInternalComponent` /
    `Command CodeSign failed`。更早的 run `46759696748` 在 `install the App Store profiles for this run`
    步骤因 profile 目标目录不存在而失败（`No such file or directory`），该次未进入签名，**不是** CodeSign
    证据；此后工作流在安装步骤加了 `mkdir -p`（`apple-testflight.yml` 的 install 步骤），该目录问题已修。
- **Satelite 与内核的版本一致性由人工保证**：`coreCommit` 是发版前手填的内核剥离 SHA，没有门禁校验它等于
  对应 tag 的剥离 SHA；本轮靠回读 `build-info.json` 才发现一致。
- **macOS DMG 的包内版本串不是 `0.1.60`（v0.1.60 的历史发布身份缺陷，已确认）**：**正式构建日志**
  （job `148595783446`，属 run `48383782368`）直接读出 `CFBundleShortVersionString=1.15.0-alpha.13`、
  `CFBundleVersion=10`。源码侧同证：`scripts/ci/build-macos-dmg.sh` **不传** `MARKETING_VERSION` /
  `CURRENT_PROJECT_VERSION`（`git grep` 在该脚本里无命中），只检查 `CFBundleShortVersionString`/`CFBundleVersion`
  **存在**；而 Apple 客户端工程的 8 个构建配置里 `MARKETING_VERSION = "1.15.0-alpha.13"`、
  `CURRENT_PROJECT_VERSION = 10`。所以 `jiejiebox-macos-arm64-0.1.60-unsigned.dmg` 的文件名是发布号、
  **包内 app 的版本串是上游基线号**。对照组：`build-ios-ipa.sh`、`build-ios-testflight.sh`、
  `build-macos-testflight.sh` 都显式传 `MARKETING_VERSION`，`scripts/experiment/build-ios-selfsign-ipa.sh`
  还留着"当初没传、产物版本是错的"的注释——同一类缺陷。
  下一步：在构建脚本里传入版本后**重发**；已发布的 0.1.60 按历史缺陷记录，不改写产物描述。

## Follow-up

- D-15 的缓存发布目前只有根包 provider 用例作为 oracle（`-count=3` 抽样），缺一条确定性用例。
- `Router.AttachCacheStores` 是导出 API，必须晚于 `adapter.CacheFile` 注册调用；过早调用会永久锁到 memory
  cache。godoc 尚未写这条顺序约束（见 `INVARIANTS.md` A22）。
- **`path:line → symbol → commit` 复核表（本轮刷新状态：`REFRESH = INCOMPLETE`）**：§40 第 13 条要求覆盖本次
  刷新涉及模块的每一处 `path:line`。完整复核表已产出：`reports/LINE-REFERENCE-AUDIT-2026-12-02.md` 覆盖
  本轮的 5 个知识文件，共 **146** 处引用，**98** 处解析到符号、**48** 处未解析（未解析 ≠ 引用错误，只等于
  本轮没有证明它对）。因此本条按 `REFRESH.md` §40 记为 `INCOMPLETE`，不能当作 `COMPLETE`。
  下一条动作：把 48 处未解析项逐条解决（符号化/带提交化）后再改为 `COMPLETE`；下表保留被修改行的锚点。

  | path:line | symbol | commit |
  |---|---|---|
  | `transport/masque/session.go:496` | `(*session).writePackets` 的 `s.ownedDatagrams != nil` 分支 | `1a7b3ebe5d` |
  | `transport/http/client_h3.go:690` | `(*http3RequestDatagramStream).SendDatagramOwned` | `1a7b3ebe5d` |
  | `KNOWLEDGE/ACCEPTANCE.md:339` | 8.5 的 `splicePipe2`（原 pin 结论 + 降级注记） | `7f0e59429c` |
  | `KNOWLEDGE/modules/buffer-ownership.md:33/107/161` | pin `1729220c46c4` 的降级注记 | 外部 pin `4f6e9634fb36` |
  | `KNOWLEDGE/modules/masque-connectip.md:113` | M1 的 owned 分支与稳定符号 | `7f0e59429c` |
