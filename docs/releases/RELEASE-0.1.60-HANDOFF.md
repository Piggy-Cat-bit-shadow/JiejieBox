# RELEASE 0.1.60 交接记录

**发布时**：2026-12-10（Asia/Shanghai）  
**执行者**：DeepSeek Harness（DSH）会话内推进；发布运行由本会话触发  
**依据**：[Release 构建指引](../RELEASE-WINDOWS.md) §1–§3  
**范围**：内核（主仓）Release 与其中的 SFA APK；Satelite 与 TestFlight 是各自独立的发布面，见 §五。

## 一、内核（主仓）

| 项 | 值 |
|---|---|
| 版本 | `0.1.60`（`release/JIEJIE_VERSION`） |
| 分支 | `testing` |
| 正式 tag | `v0.1.60`，annotated `f57846e134f9d2b5a2338ec1f9bb50e490388ce6` |
| **tag 剥离后的完整 SHA** | **`a46a30cb83b475c001e4b480183012fe63e7053c`** |
| Release URL | https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.60 |
| 公开状态 | 非 draft、非 prerelease，`published_at=2026-12-09T19:39:21Z` |
| `Kernel release` 运行 | **48383782368**（attempt 1，`head_sha=a46a30cb8`，成功；19:15:50Z 开始，19:39:26Z 结束） |
| 公开附件 | 12 项：两个 SFA APK、`JiejieBox-version-metadata.json`、macOS DMG、Windows x64 安装器、自签 IPA、Apple Libbox、四个 sing-box tarball、`SHA256SUMS` |
| Release 正文 | 已补写并回读（非空，含本版更新说明与交接链接）；资产清单与正文编辑后未变化 |

发布提交同时包含 SFA 接入（`91a211966`）、Apple 多 runner 发布构建（`791a59286` + 回退 `44cd9bb23`）以及 SFA 验签兼容修复（`1cebee29c`、`b1e40830f`、`6a613332b`、`a46a30cb8`）。

## 二、SFA APK（本版核心新增）

| 项 | 值 |
|---|---|
| 包名 | `io.github.piggycatbitshadow.jiejiebox` |
| 原版 SFA 包名 | `io.nekohasekai.sfa`（不同包名，可并装） |
| 版本 | `0.1.60`，versionCode `748` |
| 两个 ABI | `arm64-v8a`、`x86_64` |
| 签名证书 | `CN=JiejieBox SFA Release, OU=Android, O=JiejieBox, C=CN` |
| 证书 SHA-256 | `8de14ce27d98212992709e8aef23aede089b3d53d3b0d2f077a3b7dbc70b16cf` |
| 发布密钥 | `C:\Users\Jie\.jiejiebox-sfa-signing\`（`jiejiebox-sfa-release.p12`、`password.txt`、`RECOVERY.txt`；长期保管） |
| 首次正式分发 | 是。此前该包名没有面向用户的 APK；本地验收 APK 为 `Measure Only` 测试证书，未用于发布 |
| 签名校验 | 两个 ABI 使用同一证书；`apksigner verify --print-certs` 实测；包名、versionName、versionCode 用 `aapt2 dump badging` 实测 |

公开资产：

| 资产 | SHA-256 |
|---|---|
| `JiejieBox-0.1.60-arm64-v8a.apk` | `7c8607ce9256febcad9cd612b73c473ff81f2f2148211fbf594783300fc1551b` |
| `JiejieBox-0.1.60-x86_64.apk` | `ade9e4c7f2e7168f733de7b6ab1cc5fb04b12f2da79eb9b7e053aa1b6da393ec` |
| `JiejieBox-version-metadata.json` | `c90d0ffd25570172509c6c43f34b8c06e40efb8e8bc2207b790b11c8cb82edb5` |

SFA 构建与验签：

- 独立验签运行 **48378713738**（`sfa-apk-release.yml`，`head_sha=a46a30cb8`）成功；
- 正式 `Kernel release` 内的 `sfa / SFA signed APKs` 作业成功（job `148589553921`），产物 `jiejiebox-sfa-apks-a46a30cb8...` 由 `stage` 下载并进入 `SHA256SUMS`；
- 两个 APK 均使用 `release/android-libbox-binding.json` 冻结的 ARM64/x86_64 生产者 AAR，包内 `libbox.so` 与 AAR 字节一致；
- 发布验签兼容 build-tools 37 的 `V2 Signer:` 输出，并优先使用 `ANDROID_HOME` 中安装的 build-tools。

## 三、macOS 原生 TUN DMG

| 项 | 值 |
|---|---|
| 公开资产 | `jiejiebox-macos-arm64-0.1.60-unsigned.dmg` |
| SHA-256 | `7970a235f76a0f355252cf7c577bc72e4be57a89c07b4735cffee9482c986d60` |
| 大小 | 99,458,768 bytes |
| 结构 | UDIF（512 字节尾部 `koly`）已在发布侧核对 |
| 签名模式 | unsigned / 未公证（`CODE_SIGNING_ALLOWED=NO`、`APPLE_SIGNING_MODE=unsigned`） |
| Apple 客户端 pin | `28d68283b97b2205b607fe0d47625435fba0d634` |
| Apple Libbox 公开资产 | `jiejie-libbox-apple-0.1.60.tar.gz`，SHA-256 `3fc11cab27896df794431bac1cb3e7b14f84aaeab039b4bea18e42d40fd5ae34` |

macOS GUI 作业在自托管 Mac runner 上成功；镜像内容、挂载和签名只在产出它的 macOS runner 上验证，Linux 发布侧没有挂载或复签。Gatekeeper 对带隔离属性的副本会要求手动放行。

## 四、候选、门禁与批准

| 项 | 值 |
|---|---|
| 最终候选 | `a46a30cb83b475c001e4b480183012fe63e7053c` |
| `Release preparation` | **48378734986** 成功；`every pin is current`，无 pin 前移，候选即 `testing` head |
| `Verify` | **48378700494** 成功，`head_sha=a46a30cb8` |
| `Release contract verification` | **48378700736** 成功，`head_sha=a46a30cb8` |
| `Android libbox binding` | **48378700401** 成功，`head_sha=a46a30cb8` |
| SFA 独立验签 | **48378713738** 成功，`head_sha=a46a30cb8` |
| 新批准记录 | 标签 `release-approval/v0.1.60`，annotated `68f8c4b6f276a7353961600e869894c63e63a8ec`，指向候选 `a46a30cb8`，verdict `pass` |
| 旧批准 | 原 `release-approval/v0.1.60` 指向 `b444ab93a`（不含 SFA），已由维护者撤销后再审核 |
| 发布批准运行 | **48383512973** 成功；approval environment 已批准 |

发布提交的 `release/source-lock.json` 未被批准后改写；`v0.1.60` 标签与 Release 均指向同一棵候选树。

## 五、范围、未覆盖与已知遗留

1. **Satelite 0.1.60**：已在 `satelite-one` 发布，见 §八；证据以该仓 Release 与 `Release APK` 运行为准。
2. **TestFlight（iOS/macOS）**：已上传，见 §八；App Store Connect 处理完成与内部测试组确认仍待回读。
3. **macOS DMG**：unsigned / 未公证；没有 Developer ID 或公证产物。发布侧只核对名称、UDIF 结构、构建记录签名模式和哈希。
4. **上游维护账本**：`python scripts/ci/check-upstream-retirement.py` 在最终候选上仍失败：
   - `docs/fork/upstream-retirement-batch1.meta.json` 记录的 `upstream_tip` 是 `64417bc8e802`，当前 `upstream/testing` 是 `bbfdc9d5c06c`；
   - 203 条 batch-1 记录中有 157 条 upstream commit 已不在新 tip 的可达历史内（上游再次重写）；
   - 现有 `upstream-retirement-batch2.py --write` 只重生成 batch 2 账本，不重测 batch 1 pairs/meta；
   - 这是知识库维护项，不影响本版构建产物；需要单独重测 batch 1 并审阅差异后再复检。
5. **SFA 首次发布密钥**：已本地长期保管并配置为仓库 secrets；如丢失将无法为同一包名发布覆盖升级。

## 六、失败与已尝试处理

| 运行 | 失败作业/步骤 | 关键报错 | 处理 |
|---|---|---|---|
| [48361714615](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/48361714615)（SFA 首次试跑，dry run） | `sfa / SFA signed APKs` → `Verify the APKs` | `apksigner printed no Signer #1 SHA-256 digest` | 诊断分支确认 APK 实际已用新证书签名；定位为验签工具选择/输出格式问题 |
| [48372407471](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/48372407471) | `Build the signed release APKs` | Kotlin Gradle plugin `2.4.10` 无法解析 | 判定为瞬时依赖解析失败，重试 |
| [48375553325](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/48375553325) | `verify` → `the frozen pins are the ones an executed run built` | 拉取缺失提交时 `Error in the HTTP2 framing layer` | 判定为瞬时网络失败；重跑 |
| [48375580721](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/48375580721) | `the frozen pins still satisfy the repository's source gates` | `test/jiejie/reference: go mod tidy -diff failed`（依赖下载失败） | 判定为瞬时模块下载失败；重跑 |
| [48375604398](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/48375604398) | `Verify the APKs` | build-tools `37.0.0/apksigner` 输出 `V2 Signer: certificate SHA-256 digest:`，旧正则只认 `Signer #1` | 修正正则并加入回归用例；`a46a30cb8` 上 SFA 运行 48378713738 成功 |

修复过程中还发现：`verify-sfa-apks.py` 原先优先使用 PATH 中的 `apksigner`，而 runner 上 PATH 可能先命中包装脚本或较新 build-tools；现已改为优先使用 `ANDROID_HOME` 中安装的 build-tools，并补充了“fixture 工具优先于 runner SDK”的测试隔离。

## 七、耗时

- 会话开始准备：约 2026-12-10 00:59（Asia/Shanghai）。
- 正式发布运行：19:15:50Z–19:39:26Z（约 23m36s），其中 SFA 作业约 8 分钟。
- 整轮墙钟约 2h40m；包含 SFA 验签排障、多次瞬时网络失败重试，以及等待 Verify/Apple 作业。
- 旧发布批准/旧候选的失败运行和取消记录未计入本版产物。

## 八、Satelite 与 TestFlight（2026-12-10 补充）

### Satelite 0.1.60

| 项 | 值 |
|---|---|
| 客户端提交 | `b71a9987a85dab7c3913dedd43e86971706d668e`（`main`） |
| tag | `v0.1.60`，annotated `a27c3dcd933c1ad8136b888661a9166591c41267`，剥离后即上述客户端提交 |
| Release | https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.60 |
| `Release APK` 运行 | **48431663866**，`head_sha=b71a998`，success（23:33:55Z–00:00:12Z，约 26m17s） |
| 版本 | `versionName=0.1.60`、`versionCode=72`、`coreCommit=a46a30cb83b475c001e4b480183012fe63e7053c` |
| 公开附件 | 5 项：两个签名 APK、`SHA256SUMS.txt`、`build-info.json`、`apksigner-verify.txt` |
| 包名 / 签名 | `com.interstellar.proxy`；`signed-by-user`，证书 SHA-256 `dfebfb1d07cce60c7f64d277f985f9485823f32286388be40760d60409d8718d` |
| APK SHA-256 | arm64-v8a `6d33ce11d13f40fd893a3c31619fe77f02ac1691f01920ad5d86701130e067a4`；x86_64 `2ce6d4309d86c6ef55a2d8f1734a3bb76fdf715f46b5cb7ed50dd7a6ca6802b0` |

Satelite 的 `build-info.json` 记录 `app_version=0.1.60`、`app_version_code=72`、`core_commit=a46a30cb8`，`apksigner` 实测两个 ABI 均为 `SIGNED`。与原版 SFA 使用不同包名，互不覆盖。

### TestFlight 0.1.60（iOS + macOS）

| 项 | 值 |
|---|---|
| preflight 运行 | **48429107139**，success；Xcode 27.0 / SDK 27.0；Apple Distribution 身份 2 个、Apple Development 1 个、profile 26 个；`signing capability: PASS` |
| upload 运行 | **48429434808**，success（23:20:19Z–23:32:42Z，约 12m23s） |
| 入口 | `apple-testflight.yml`，`kernel_tag=v0.1.60`、`confirm_tag=v0.1.60`、`platform=both`、`mode=upload` |
| 构建号 | `202612092321`（iOS 与 macOS 同一个 App Store Connect 记录） |
| 源码 / Libbox | 父 SHA `a46a30cb8`；公开资产 `jiejie-libbox-apple-0.1.60.tar.gz`，校验后 Libbox 摘要 `c40b62b50e1681ef59f840b172119e82434fd223d645ee3a06d43873058ade71` |
| 工作流结果 | `TESTFLIGHT UPLOAD: PASS (iOS + macOS, one App Store Connect record)` |
| App Store Connect | **待回读**：上传成功只到第 1 层；处理完成和内部测试组可用需要在 App Store Connect 确认，当前记录为「已上传，处理中」 |

TF 工作流曾因 `CHANGELOG.md` 的版本节在 tag 树中晚于 tag 提交而无法启动；已改为在任何签名前校验**公开 Release 正文非空**（tag 树缺少该节只记录 note）。该修改提交为 `95ebd36f8`，不移动已冻结的 `v0.1.60` tag。

