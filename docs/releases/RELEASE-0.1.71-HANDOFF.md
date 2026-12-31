# RELEASE 0.1.71 交接记录

**已公开。** [正式版本页](../../KNOWLEDGE/releases/v0.1.71.md) · [发布事实、附件与正文摘要](../../KNOWLEDGE/modules/ci-release.md) · [更新日志](../../CHANGELOG.md)

这篇交接区分三件事：内核 `v0.1.71` 已公开发布，Satelite 以 `v0.1.71-r1` 恢复发布，iOS/macOS 的 TestFlight 上传已产生成功回执。它们都不等于完整兼容验收、真机验证或 App Store Connect 处理完成。

## 1. 内核正式发布

- [公开 Release v0.1.71](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.71) ID **`505294798`**，`isDraft=false`、`isPrerelease=false`。createdAt `2026-12-31T11:47:27Z`，publishedAt **`2026-12-31T11:48:09Z`**，target `testing`。
- 正式 annotated tag `v0.1.71` 对象 **`a4e5ee2d6ab7acbbe163b0a63469187382866bd3`** → 剥离提交 **`f434ca5fcc64a8498d889cedbd27cb9706102d91`**。这是本交接候选的基线。
- 审批 tag `release-approval/v0.1.71` 对象 **`ff5fc465c4041be94dcfc4997611b5877db992c4`** → `f434ca5f…`；[审批 run `52954396056`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52954396056) completed/success。
- [Verify run `52949261127`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52949261127) success；[ReleaseContract run `52949261174`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52949261174) success；[native-macos run `52949362151`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52949362151) `workflow_dispatch` success。
- [Kernel release run `52954576714`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52954576714) completed/success，freeze、stage、publish 成功。

### 11 项公开附件

以下为 Release API 返回的**完整**附件清单、字节数和 digest。11 项共 **476,490,812 B**，状态均为 `uploaded`。`SHA256SUMS` 自身 1,035 B，SHA-256 **`71f30ceea0b45041aaf21eec30fce8d74bb81f0de450dbbc7e3f7d2f69c710d6`**。

| 附件 | 字节 | SHA-256 |
|---|---:|---|
| `jiejie-ios-selfsign-unsigned-0.1.71.ipa` | 52,680,672 | `d5b7e9cf989fc6c4ebc6d375efd7d5d9655975c2f0cfb49146e829bddd99cd6e` |
| `jiejie-libbox-apple-0.1.71.tar.gz` | 78,000,431 | `f6efd5ffa9c2973810d634c3848463f9852896179d4b187eae17bcef5af77d45` |
| `jiejie-sing-box-android-arm64-v0.1.71.tar.gz` | 33,026,889 | `c3a22cc265dbc2f5f1459b17a2bbe459c9a743e0880d909b00fa3c0218ea3c63` |
| `jiejie-sing-box-linux-amd64-v0.1.71.tar.gz` | 31,650,730 | `dc598354ca263c2ba977e4bc6da68f23ad5fb29422fdd872efa4ae0e940b53c0` |
| `jiejie-sing-box-macos-arm64-v0.1.71.tar.gz` | 33,481,839 | `b4fb9a7be9b73145e82e706e00a57fa845a9b6cca285f5868934a8feeed6dd06` |
| `jiejie-sing-box-windows-amd64-v0.1.71.tar.gz` | 31,910,871 | `77a584f436ac50a6efedd255ee98cb3d85bde62042f9fcb9f4aea804a292043c` |
| `JiejieBox-0.1.71-arm64-v8a.apk` | 42,246,756 | `ad6b6fa3c4f4ccc48d649810433c0c31a29229186b7e9dfa97089fc474d270a0` |
| `JiejieBox-0.1.71-x86_64.apk` | 44,664,159 | `c6eac991fd9da3b527154284d33e5235b030495e75852f02680edfb85c0d4984` |
| `Jiejiebox-v0.1.71-windows-x64.exe` | 128,827,376 | `eb6bf996ee47ed680ef7d4f164987be37b7f8b8401525b5796be72d12548ad75` |
| `JiejieBox-version-metadata.json` | 54 | `5d6f105773460175aa66c84973e5e3d48570c950c665c49be02d63c96ab36db4` |
| `SHA256SUMS` | 1,035 | `71f30ceea0b45041aaf21eec30fce8d74bb81f0de450dbbc7e3f7d2f69c710d6` |

公开时正文 **13,061 UTF-8 bytes**，SHA-256 **`ae4867dfb508892b3f7633abdb5470656eb91cb3c2f0dfff359e7680d3ad036d`**。`release-notes.py --changelog CHANGELOG.md --version 0.1.71 --check` 对照已发布正文规范化比较通过（rc0）。

## 2. Satelite：原 tag 保留，恢复发布 `v0.1.71-r1`

- 原 `v0.1.71` annotated tag 对象 `39457f7501679a39e396106bb0a791d1babb3885` → `bf05736b9488de89164adac91d486223a85d7022` **仍保留，未移动或覆盖**。原 run `52959587609` 在生成任何产物前失败：workflow 固定 Go 1.27.4，而内核 `f434` 的 `go.mod` 声明 `toolchain go1.27.5` 并含 Go 1.27.5 才认识的 godebug 设置。
- 恢复修复提交 **`03db3894ba68f1622b9d8556f2707e7cd78e44bc`**（父 `bf05736b…`）将构建工具链固定为 Go 1.27.5，加入运行前实际版本断言和带 Go 版本的缓存键；只在严格验证的发布身份映射中接受 `v0.1.71-r1` → versionName 0.1.71 / versionCode 81 / core `f434`。恢复说明显式以最近成功的 `v0.1.70` 为基线，不把失败 tag 当基线。
- 恢复 tag `v0.1.71-r1` 对象 **`a0c638b39d9284b2bb67f846a6d367a8b1592559`** → **`03db3894ba68f1622b9d8556f2707e7cd78e44bc`**；[恢复 run `52966154146`](https://github.com/Piggy-Cat-bit-shadow/satelite-one/actions/runs/52966154146) completed/success。
- [Satelite Release v0.1.71-r1](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.71-r1) ID **`505352932`**，`isDraft=false`、`isPrerelease=false`，createdAt `2026-12-31T12:38:59Z`，publishedAt **`2026-12-31T12:45:47Z`**，target `main`。5 项附件共 **70,502,682 B**。

| Satelite 附件 | 字节 | SHA-256 |
|---|---:|---|
| `apksigner-verify.txt` | 2,844 | `3394627b1680feb43d5ce6f6ba163850d8a558b0977996ead2504dbefd0aba7d` |
| `build-info.json` | 1,154 | `8e47e2917ba1539f205bd2c73e9804d93c1cb24c06084d9619a79d934c88231e` |
| `satelite-one-0.1.71-arm64-v8a-signed-v0.1.71-r1.apk` | 34,088,903 | `d3b59bbe090ba908383378b651a1302aef6a2e311e33a901877c0ba3fd858b08` |
| `satelite-one-0.1.71-x86_64-signed-v0.1.71-r1.apk` | 36,409,548 | `8a41333df925e9221c71b4aa2e4a9e761314c09f1b4eb7e5bdef3f413185ecd5` |
| `SHA256SUMS.txt` | 233 | `58775dfda48d6a9b6a6daa763e8bfda73a5965c9fa3d48125babc72a6cd88dc1` |

发布元数据记录应用 `0.1.71` / versionCode `81` / app commit `03db3894…` / core `f434…` / signature_state `signed-by-user`。APK 经 APK Signature Scheme v2 签名，签名证书 SHA-256 **`dfebfb1d07cce60c7f64d277f985f9485823f32286388be40760d60409d8718d`**，与 `v0.1.70` 相同。原失败 run 和原 tag 的证据保留；恢复发布不推送名为 `v0.1.71` 的第二个资产集。

## 3. Android 绑定与验证边界

- 最终消费客户端 **`19c37dba2a844ffd539b580cd6627258196dff24`**（C，owner `main` 与候选分支读回一致）；其 V2 父提交 `75b71474689cea10c9d78cbaee92738ed8597a30`，正式版本 `0.1.71`。C 固定内核生产者 `fafa2144…` 官方双 ABI 0.1.71 产出的 AAR/provenance：ARM64 run `52941327102`、x86_64 run `52941333937`，均 attempt 1 success。
- [binding run `52949261166`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52949261166) success，preflight 为 `bound` 并重算 proof。`SELECTOR_PROOF_V2` digest **`8af446786b9811d2e8426211b8fb520de0be8e208864e44ea03037600c80211e`**。**proof artifact 有效，但证据没有写回/采纳到绑定，仓库中记录的 selector proof 仍为 stale**；不能把该 digest 当作已采纳状态。
- 匹配官方 AAR 后，Gradle 对 `play`、`other`、`otherLegacy` 三个 debug 变体完成 Kotlin 编译、JVM 单元测试与打包；`:app:verifyLibboxProvenance` 成功。三个变体各 266 项：**265 通过、0 失败、1 跳过**，合计 **795 通过、0 失败、3 跳过**，组装 **15 个 debug APK**。跳过的是各变体需要真实内核运行环境的 `RealKernelTrafficTest.realKernelTraffic`，不是通过。
- **以上仅是本地 Gradle 验证范围：debug 构建 + JVM 测试。** 这组本地结果没有执行 instrumentation、真实设备安装/VPNService 或内核运行，也不产生正式发布包；debug APK 和本地验证不能替代正式签名产物。
- **正式 SFA 发布作业：** [Kernel release run `52954576714` 的 `sfa / SFA signed APKs` job `163952627334`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52954576714/job/163952627334) completed/success（attempt 1，head `f434ca5f…`，2026-12-31T11:15:55Z–11:25:10Z）。该作业核验冻结生产者与锁定的 Android 客户端，完成**双 ABI 签名发布 APK 构建、APK 验证与更新器元数据生成、SFA APK payload/内部记录上传**，随后清理临时签名材料；这些步骤均 success。这是正式内核发布的 Android SFA 生产结果，独立于 Satelite 的 `v0.1.71-r1` 恢复发布；它不证明真机/instrumentation 行为，也不消除 selector proof 未采纳/stale 的限制。

## 4. Apple 客户端与 TestFlight 上传

- Apple pin **`a9b1533777c4ca11221e351ca6b1e37db3770fcf`**：清理后主线 `4a945d9f…` 与旧发布线 `b6781677…` 在共同祖先之后真实合并，保留生命周期、配置切换、本地订阅与 PacketFlow 旧代等双线修复。[Apple client run `52936648637`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52936648637) completed/success，构建与 Libbox ABI 验证通过。该 run 的 iOS unsigned/selfsign IPA、macOS unsigned DMG 是候选构建与 ABI 验证，不是正式发布签名；真机行为、原生 runtime/gates 及 macOS DMG 对外发布签名/公证未确认。
- [TestFlight upload run `52959509658`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/52959509658) `workflow_dispatch`，attempt **1**，completed/success；createdAt `2026-12-31T11:51:13Z`，updatedAt `2026-12-31T12:12:16Z`。authorize/verify source job 成功，candidate source job skipped，upload (both) job `163969051506` 成功，步骤 18/18；**iOS 与 macOS 的签名和上传均成功**。
- 正式来源：`version=0.1.71`，build number **`202612311150`**，kernel `f434…` / tag `v0.1.71`。Durable receipt branch `jjb-tf-receipt/v1/0.1.71-202612311150` head **`191e4fecb7e8cde0cfc3e0dc2c82c5dbc72ca781`**。
- iOS：`bundle_id=top.jiejie12131.jiejiebox`，`state=uploaded`，`uploaded_at=2026-12-31T12:04:55Z`，`upload_exit=0`。macOS：同 bundle id，`state=uploaded`，`uploaded_at=2026-12-31T12:11:38Z`，`upload_exit=0`。receipt `sign_outcome=success`，配合两平台 `state=uploaded`/`upload_exit=0`，记录两平台签名与上传成功；这不是前面候选 run 的 unsigned/selfsign 验证产物。
- receipt **`asc.state=not-checked`**，原因是工作流没有接 App Store Connect 状态读取 helper。`uploaded` 只说明签名与上传工具步骤成功；**ASC 是否处理完成、是否可加入测试组、审核/发布状态均未读回，macOS DMG 的对外发布签名/公证仍未独立确认**。

## 5. 必须保留的未验证边界

- **M16 不是全量通过。** 普通非 `-race` 五轮短对照 RSS 增长 712 KiB，并发清理用例通过；但 `-race` 压测 RSS 约 50 MiB → 约 238 MiB 的异常仍未解释。长期 soak、无界/长时驻留、全部生产超限驱逐与 sweep 竞争、Windows/真机/真实对端未验。短测不能保证长期物理内存稳定，也不能排除生产泄漏。
- **M05 的 1024 容量选择不是无节流稳定无损承诺。** 六次 CONNECT-IP 复核低速阶段全过，突发仅 2/6 完整通过；其余四次在收齐前失败，失败突发最多 512 包。失败突发在退役前退出，丢包后的清理/恢复未覆盖；现有计数也不足以把全部缺包归因到某一层。长期 soak、WAN 与设备性能仍留项。
- 独立限定 DBG-23 复核只覆盖列明的主机、构建配置与事项；**不能外推为完整 M01–M16、DBG、原生/设备/ABI 或全量兼容验收**。未执行项和外部验证保持未验证。
- **Android 正式 SFA 已签名双 ABI 发布构建/验证/上传成功；本地 Gradle 验证只有 debug/JVM**（795 通过、3 跳过），真实设备/instrumentation/内核运行仍未验证；**selector proof 证据尚未写回/采纳，仓库记录仍 stale**。Apple TestFlight 两平台签名与上传成功，但真机/原生 runtime/gates 及 macOS DMG 对外发布签名/公证未确认；ASC 处理状态为 `not-checked`。这些限制均不能由内核公开 Release、正式 SFA 构建成功、debug 单测或上传回执替代。
- 本交接是发布后文档候选，只核对已保存的公开 API、运行和 receipt 证据并运行文档门禁；没有重新执行真机、长时或 Apple/Android 发布构建，也没有修改 frozen tag、root `testing` 主工作树或远端。内核发布、Satelite 恢复发布、TestFlight 上传和知识覆盖是四项独立结论。
