# RELEASE 0.1.73 交接记录（内核、Satelite、iOS/macOS TestFlight 已上传）

## 标识与正式公开结果

- 内核候选 `4b06e6f173bc3d7e5c4864ed79894c707b5a61d5`；`release/JIEJIE_VERSION=0.1.73`。
- 审批：`release-approval/v0.1.73` annotated tag `9dcb1d91ac6ffef48d455138dbe3d21c164978e0` → 候选；`verdict=pass`、`approved_at=2027-01-01T13:05:53Z`；run `53142482994` success。记录 `client_plan` satelite/ios_testflight/macos_testflight 均 `0.1.73`。此前为废弃候选 `419ce55e…` 误写的 `0eba7463…` 记录已明确删除（其审计 JSON 保留在证据目录），不属于本版批准。
- exact-SHA 门禁：Verify `53139417779` attempt1 success；Release contract `53139417745` success；native-macos `53139535030` success；Android libbox binding `53139417792` success（复用已采纳 proof）。pinned release-prepare `53142279785`：`ready`、`problems=[]`。
- Codex 最后批准：`CODEX-CODE-REVIEW-R17-LAST.md`，`CODE_REVIEW_APPROVED 4b06e6f173bc3d7e5c4864ed79894c707b5a61d5 b081990eb08f934eb90b5fc0e0c6bcfc340fd7b4`。审查 R1–R17 的阻断、整改与证据留在 `.codex-collab/JJB-IOS-MEM-FUSE-20270101-证据`。
- Kernel release run `53142651295` attempt1 success（freeze、stage、publish 全绿）。公开 tag `v0.1.73` tag object `89b8b9870ed53b0a80f1b0b6472a74302cf2bee3` → peeled `4b06e6f173bc3d7e5c4864ed79894c707b5a61d5`。
- 公开 Release：https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.73 ，ID `RE_kwDOUnlduc4eMTOU`，`isDraft=false`、`isPrerelease=false`、`publishedAt=2027-01-01T14:13:47Z`。发布时正文与候选树 `release-notes.py` 提取的已审正文逐字符相同（strip 后 1630 字符）。发布后正文与逐仓统计见[版本页](../../KNOWLEDGE/releases/v0.1.73.md)及[发布事实](../../KNOWLEDGE/modules/ci-release.md)。

## 附件与校验和（2027-01-01T14:13Z 公开 API 回读）

共 11 项，10 个载荷 + `SHA256SUMS`。下载的 `SHA256SUMS` 每项均与公开 Release asset digest 一致（10/10），其自身 SHA-256 与 API digest 一致 `cc660bf7fd803beb0cd3210b4d2fc11f416453f83d3c3e1bede2c85d6be9c9d0`。

| 附件 | 字节 / SHA-256 |
|---|---|
| `JiejieBox-0.1.73-arm64-v8a.apk` | 42,279,988 / `de488f2841f23e8942a52f568a4431722e4287f770aa13e614f4a6d412002a04` |
| `JiejieBox-0.1.73-x86_64.apk` | 44,694,875 / `2d4f0cf6c564d993094038b299545ef7229527f250a478ad17ee6c6894791766` |
| `Jiejiebox-v0.1.73-windows-x64.exe` | 128,973,016 / `7e5bda070e612a628176db4094124ade644ddc6e2a25b49457b23680a221b093` |
| `JiejieBox-version-metadata.json` | 54 / `d3698934ded38109eebf83553eb539131c6d25c678a3922de408bb7e672dc0b1` |
| `jiejie-ios-selfsign-unsigned-0.1.73.ipa` | 52,894,283 / `0732a746a613a6b61e2c38579104c41335434386d16f28a0c505ca43077759ad` |
| `jiejie-libbox-apple-0.1.73.tar.gz` | 78,058,987 / `b0e73beca4aacc29197dd6be780965e2cac6be09c60d3580edba6bd45b9c1555` |
| `jiejie-sing-box-android-arm64-v0.1.73.tar.gz` | 33,025,696 / `15d4adc3e3756af6b740a9af1046fcc20752fde6f357895b6c66bc0cee306ec9` |
| `jiejie-sing-box-linux-amd64-v0.1.73.tar.gz` | 31,666,753 / `64a219fb05642f2b82742c2ecdf808110279df1c3617b88ddc603b2bab53fbd5` |
| `jiejie-sing-box-macos-arm64-v0.1.73.tar.gz` | 33,500,770 / `6cd96ecc715e980c93719b5c4ec73a0edb5144b05ed8f6d64b82086f063b10d8` |
| `jiejie-sing-box-windows-amd64-v0.1.73.tar.gz` | 31,932,927 / `fb4a292b874c9ec5d0245b16b8688ba31c7d394f7164dfc9789ef6812b503076` |

## 源码、iOS 与 Android 绑定

- Apple `main`=`b081990eb08f934eb90b5fc0e0c6bcfc340fd7b4`，已合入主线并删除全部 fuse 临时/rescue 分支。实现固定 iOS 回收水位 33/38/42/47 MiB、空载 30s one-shot、普通最小10s、低收益冷却60s、GC 可回收2MiB、100ms采样、不可逆47MiB主动断开/通知。Go 堆采样默认关闭也在 CHANGELOG 披露。
- Go 本地验证：最终相关 Windows `go test ./service/oomkiller -count=1` 189.208s PASS；`-tags badlinkname` 最终完整包 184.734s PASS、两项 bad-cleanup 定向各10次 PASS；WSL Go1.27.5 `-race` 定向 PASS。真实 Windows无iOS SDK、Darwin实际 cross-process flock/真机锁屏通知仍为 `BLOCKED_BY_ENVIRONMENT`，未宣称PASS。macOS native CI已通过 Darwin tags 单测、Naive UoT、FFI lifetime probe。
- Android 真实双 ABI AAR producer 在 kernel `419ce55e8d…`：ARM64 run `53134943163`、x86_64 run `53134956344`，均 attempt1 success。bind 通过 `--fetch-evidence` 校验 5 个 artifact ZIP、4 个 AAR、manifest/BUILD-RECORD/provenance 的真实字节与摘要。
- Android consumer `main` 最终 `6de5533adfacb6b0d62bdb7ec9d766be1274d36b`：在远端最新 main `867103ce…` 上重放 lock-only 提交 `a7026afa…`，再加版本提交 `6de5533a…`，仅将 `version.properties` 从 `0.1.72/760` 改为 `0.1.73/761`。根 binding 记录 producer `419ce55e…` 与 consumer `6de5533a…`；最终 source-lock blob `f0a13cca34ece69850898a79bcb11f320966cb8c`，lock SHA256 `588d403a4238b71b8a64696a51d4b8d49c09f761f2e35e47d631269e06451362`。
- selector proof 由 binding run `53138283222` 在候选 `bd1328c5…` 真实生成，`record-coverage --fetch-evidence` 验证并采纳；最终 `4b06e6f1…` binding run 成功复用。proof 与 build_inputs source digest `bd7654aec6847966320d7a25d1ae4460a1bc134bef0215900108279b18f34e8d` 对应，后续版本元数据不改变 AAR 输入。

## 独立发布面

- **Satelite**：main/tag 提交 `78f94a481ec4f0970100375efa3f2e91389a18e8`，annotated tag `v0.1.73` object `52ad5d0aa13cfabd915ea5ad344e3a66243c76dc`。versionName `0.1.73`、versionCode `83`、coreCommit=`4b06e6f1…`。`Release APK` run `53150320030` attempt1 success；公开 https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.73 非 draft/非 prerelease，`publishedAt=2027-01-01T14:33:22Z`，5 项附件：arm64-v8a 签名 APK 34,122,375B `58126cd6580e9bfc11b88067e7a68342c301c3695295182381a4b6afaf8a2132`；x86_64 签名 APK 36,440,508B `240d55f3a560334e8f23c9cbe84f8920eb09a75bc0da1934897352173cc77694`；`SHA256SUMS.txt`、`build-info.json`、`apksigner-verify.txt`。已下载三份校验材料：build-info 标明 `app_commit=78f94a4…`、`core_commit=4b06e6f1…`、version/code=0.1.73/83、signature_state=`signed-by-user`；apksigner 对两个 APK 均 `Verifies`，v2 签名 true。
- **TestFlight，正式 Release 来源，platform=both**：preflight run `53150366803` attempt1 success（签名能力通过）；upload run `53151278194` attempt1 success，显式新 build_number `202701011430`、version `0.1.73`、kernel_tag `v0.1.73`、kernel_sha `4b06e6f1…`。durable receipt `refs/heads/jjb-tf-receipt/v1/0.1.73-202701011430` 最新回读 `updated_at=2027-01-01T14:42:31Z`：`ios.state=uploaded`（`uploaded_at=14:35:35Z`, `upload_exit=0`, attempt1）；`macos.state=uploaded`（`uploaded_at=14:42:31Z`, `upload_exit=0`, attempt1）；bundle id 均 `top.jiejie12131.jiejiebox`。`asc.state=not-checked`，workflow 没有 ASC API 读回，不宣称 Apple processing 完成或已进测试组。

## 失败、恢复与耗时（保留事实）

- 早期曾对 `419ce55e…` 写入审批并启动 kernel run `53134799694`；freeze 在 Android 绑定 verify 失败（旧 producer 0.1.72/旧AAR inputs）。未创建正式 tag/Release。重建双 ABI、将根绑定到 `46a1d0c5…` 后，SFA 硬门禁发现 Android client version.properties 还是0.1.72；补 `6de5533a…` 版本提交得到 `bd1328c5…`。随后按指引采纳真实 selector proof 得最终 `4b06e6f1…`，旧审批记录明确退役，未改写正式历史 tag/Release。
- Darwin 首轮 native 真实发现我方两个新增回归测试的确定性缺陷并已修复：bad-cleanup 测试未固定入口 readUsage（Darwin runner 本身≥47MiB 会提前合法熔断），补40MiB夹具；DNS stop 测试只等 authority.Stopped 而抢在 gate.Revoke 前放行 owner，改为等真实 gate.Current 撤销且 authority 停止（与既有 Flow 测试一致）。二者均只改测试。后续 `46a1` 的 FFI probe一次内存曲线噪声失败，最终 `4b06` native 已全绿。
- 最终 kernel run `53142651295`：13:06:24Z触发，freeze 0.8min，stage 4.6min（14:07:27→14:12:06），publish 1.7min（14:12:06→14:13:47）。大多数 producer 在13:21前完成。Apple iOS两作业各47.6min是主要尾项：日志显示未签名 iOS build 步骤44.4min中，`resolving packages` 13:21:55→14:02:16占40.3min，实际 `building SFI`→`BUILD SUCCEEDED` 14:02:16→14:06:09仅约3.9min；前后同类 v0.1.72 build步骤6.3min。ios-selfsign checkout/submodules12.3min，build32.2min同样在开始即报 `resolving packages` 且长时间无输出。因此长尾主要是两台自托管 Mac（jiejie-mac-air-m2/m3）SwiftPM依赖解析异常慢，不是新Swift编译回归；具体网络/缓存根因未进一步确定。

## 未验边界与后续

- 真机行为、iOS NetworkExtension锁屏通知、Darwin实际跨进程flock/DUProcess提交等仍须目标设备/签名环境验证；不把自签IPA或CI成功当实机验证。
- TestFlight 仅权威回执 `uploaded`，ASC处理状态没有API回读；需人工在 App Store Connect 确认后续 processing/内部测试组可用性。Satelite公开资产签名验证已回读。
- 发布后知识刷新已随本交接完成：更新正式基线 pin/身份、`ci-release.md` 发布事实、`releases/v0.1.73.md`、版本索引、入口目标及发布事实链接；`check-knowledge-facts.py` 与 `check-release-pages.py` 均 PASS。已公开 tag/资产保持原样。工作区维护性检查 `Maintenance ledger` 在本候选 push 上仍失败，涉及 `scripts/ci/upstream-retirement-batch2.py --write` 的生成索引刷新；不属于 release-approval 三项硬门禁，也未在发布前冒称全绿。


## 发布后补记

普通连接可能被遗留持久保护记录拒绝启动，不应仅凭相同的提示推断实际 footprint 曾达到47MiB。根因、允许的恢复入口与后续修复方向见[内存熔断机制 §6](../../KNOWLEDGE/modules/ios-memory-fuse-0173.md#6-已知缺陷发布后普通启动被持久保护状态阻断)。正式 tag 和附件保持原值。
