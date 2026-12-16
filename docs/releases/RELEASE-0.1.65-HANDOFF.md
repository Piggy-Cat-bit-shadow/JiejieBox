# RELEASE 0.1.65 交接记录

**发布时**：2026-12-16 19:08:19Z（2026-12-17 03:08:19 Asia/Shanghai）
**执行者**：DeepSeek Harness（DSH）会话内推进；发布运行由本会话触发
**依据**：[Release 构建指引](../RELEASE-WINDOWS.md) §1–§5、[知识库刷新指引](../../KNOWLEDGE/REFRESH.md#正式发布必做)
**范围**：内核（主仓）Release、其中 SFA APK、Satelite APK、iOS/macOS TestFlight 与发布范围知识刷新。

## 一、内核（主仓）

| 项 | 值 |
|---|---|
| 版本 | `0.1.65`（`release/JIEJIE_VERSION`） |
| 分支 / 候选 | `testing`；`release-approval/v0.1.65` 指向 `569dcc2f187355c4b4672907f7267d04d65b7020` |
| 正式 tag | `v0.1.65`，annotated `7e1732791e8f7c649a5fbb6aeba5f8e4640b9856` |
| **tag 剥离后的完整 SHA** | **`569dcc2f187355c4b4672907f7267d04d65b7020`** |
| Release URL | https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.65 |
| 公开状态 | 非 draft、非 prerelease，`published_at=2026-12-16T19:08:19Z`，11 项附件、无 DMG |
| `Kernel release` 运行 | **`49871963508` attempt 2**（`head_sha=569dcc2f`，success；成功 job 复用，仅重试失败 job；`freeze`→`stage`→`publish` 全绿） |
| 公开附件 | 4 个 sing-box tarball、Apple Libbox、iOS 自签 IPA、Windows x64 安装器、两个 SFA APK、version metadata、`SHA256SUMS`（1,035 B） |
| Release 正文 | Codex 起草后由用户重写（UTC 日期 2026-12-16，4 仓 38 个新增提交口径，非空 1,797 字符已回读），并同步写入 `CHANGELOG.md`；两份同文，本窗口不再改动更新日志 |
| 批准记录 | `release-approval/v0.1.65` annotated object `3551c9ddb460e8acc253478667cc5a3267c287c4` → `569dcc2f`；`source_lock_blob=68e988cb8c99715496077ea8b2c273eee849ac8f`；review_source 记录 Codex `IOS-FI-20261216-06` 通过（turn `01a28016-9cb5-7cf2-8f1e-74dfb2a63f18`）与用户明确批准在 `IOS-FI-01`/`IOS-FI-04` 保持 `NEEDS_DEVICE` 边界下发布；证据 `verify.yml` `49861490304`、`release-contract-verify.yml` `49861490239`、`native-macos.yml` `49861545057` 均 success |

发布前置与证据链：

- 版本提交 `1a144579c321a62be1679b33284c979890f6417a`；`release-prepare.yml` run `49853511414` success，冻结依赖源提交 `e857183c41ddf43791599f697e574835a64fc2c0`（仅 source-lock release_version 0.1.64→0.1.65）；冻结候选 Verify `49855592162`、Release contract `49855604683` success。
- 双 ABI AAR 生产者：ARM64 run `49855689375`、x86_64 run `49855699262`；Android 客户端 `f58052134250a1d95ccdaf68be17254bf37f0083`；父仓绑定提交 `d2f7b2673b584af8c8236301586456d15db72158`（binding 全链 PASS、`Android libbox binding` `49860025571` success）；pin-runs 覆盖提交 `569dcc2f`（记录 `49860025794`/`49860025686`/`49860026019`/`49860025726`/`49860025571`，`check-pin-runs` PASS）。
- 最终候选另取得同 SHA 的 `Verify` `49861490304` attempt 2、`Release contract verification` `49861490239`、`native-macos` `49861545057`、`Android libbox binding` `49861490158`、`Upstream merge guard` `49861490303`、`Android Core ARM64` `49861490440` success；`Release approval` `49871543365` success（GitHub `release-approval` Environment 经用户明确授权处理）。
- `Kernel release` attempt 1 的 `verify / verify`（`TestLowGOMAXPROCSChurnCompletes`）与 `macos / macos-arm64`（`TestNATFirstDatagramFollowsTheAdmissionVerdict`）失败均为未改 Go 源码的时序/负载型失败；只在原运行重试失败 job，attempt 2 success。stage/publish 未在失败 attempt 执行；无 tag/Release 在批准前写入。

## 二、SFA APK 与 Android AAR

| 项 | 值 |
|---|---|
| 包名 | `io.github.piggycatbitshadow.jiejiebox`（与原版 SFA `io.nekohasekai.sfa` 不同，可并装） |
| 版本 | `VERSION_NAME=0.1.65`、`VERSION_CODE=753`（`clients/android@f58052134250a1d95ccdaf68be17254bf37f0083`） |
| 两个 ABI | `arm64-v8a`、`x86_64`，同一 `Kernel release` 的 `SFA signed APKs` 作业 success |
| AAR 来源 | producer 树 `e857183c41ddf43791599f697e574835a64fc2c0`；ARM64 run `49855689375`、x86_64 run `49855699262`；客户端锁与父仓 binding 一致 |
| AAR 摘要 | ARM64 main `618ed0de8a4f475543e64ad8fd33e61a9c7e571f94e23ff63ce394c65190ea3a`（31,839,245 B）/ legacy `20b0f88daabfc0d805798c907ab52e359eba1826731efcc9b6225eccad4ff8c1`（27,256,164 B）；x86_64 main `c8549150678e78369119f65ae716a4d5f6c2c409841cb661140175741a7b7e80`（34,046,325 B）/ legacy `32a893e8aa08da66b85ae3aecd4665344e32cf701e0188fa322ae1fb6b8c8cce`（29,356,173 B） |
| 绑定输入 | source digest `b462ab452c8e1511fd8be321159aec3fa3488e5877a3a7d406e6d78c8a4d6da0`（2897 文件）、含 NDK 复合 `28507353b1b0033da2bc68c0fde8106d33d86d7c37984634edb446c1e5441775`（2898 文件）；客户端锁 `lock_sha256=da8742b6cc7d1bf40fea6c931b3095f9c7e8cf27b0cc16d4b3c09b762fbf93d7` |
| 客户端变更 | `f580521` 仅发布版本 0.1.65/753 与 `libbox.lock.properties` 双 ABI 锁更新，无运行时代码变化；`android-libbox-binding.py verify`、rebind、consumer lock 与 ABI verify 全 PASS |

## 三、Apple

| 项 | 值 |
|---|---|
| Apple 客户端 | `clients/apple@7931887adec1e801a60a683a81c2e164f1cdf874`；包含 `2285d4f`/`05a423d`/`cf9453d`/`4a7dc8e`/`72bf368`/`9ed67b2` 与任务范围知识 `422af46`/`1ed649e`/`13fd0dc`/`7931887` |
| 修复验证 | 自签导入/Activity/Hako 门禁与负例、Swift 结构/解析、Hako iOS/macOS parse `56/0/0`、staging 7 项、`GroupActionStateTests` 5 项、Apple final builds runs `49848109705`（iOS selfsign）与 `49848118604`（macOS+单测；71 tests/5 skipped/0 failures）均通过 |
| Libbox / 自签 IPA | `jiejie-libbox-apple-0.1.65.tar.gz`（75,149,638 B，sha256 `2048608c…`）与 `jiejie-ios-selfsign-unsigned-0.1.65.ipa`（51,270,528 B，sha256 `c27365d81ffe720e57845222b715a00b8589fbec7fdbd925af37e788f0935e18`），均由本次 `Kernel release` Apple 作业产出并公开；本地 `verify-selfsign-ipa.py --version 0.1.65 --build 165` PASS（5 扩展、Library.framework、unsigned），与 `SHA256SUMS` 哈希一致 |
| TestFlight | preflight `49880830645` success（`signing capability: PASS`，Apple Development identities 1、profiles 26）；upload `49881149445` success（`kernel_tag=v0.1.65`、`confirm_tag=v0.1.65`、`platform=both`、`mode=upload`）；构建号 `202612161912`（iOS 与 macOS 同一 App Store Connect 上传记录）；按 §16.1 仅上传层为 `IMPLEMENTED-VERIFIED`，**ASC 处理完成与内部测试组可用性未回读** |
| 真机 | `IOS-FI-01`/`IOS-FI-04` 的真机重签安装、Files/iCloud 回调、系统“文件”打开 BPF、保存后重启加载保持 `NEEDS_DEVICE`；用户明确批准在该边界下发布，不写成真机 PASS |

## 四、Satelite

| 项 | 值 |
|---|---|
| tag / 客户端 | tag `v0.1.65`（annotated `388ce436e2ac382dcb268fd1eaef36a2ca77f580`）→ 客户端提交 `80cf7deb18069ceb3b9f785e15e6a79e443c792f` |
| 版本 / 内核 | `app_version=0.1.65`、`app_version_code=77`、`core_commit=569dcc2f187355c4b4672907f7267d04d65b7020`、`signature_state=signed-by-user` |
| Release APK 运行 | `49880813613` success；`published_at=2026-12-16T19:26:30Z` |
| 公开 Release | https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.65；5 项附件（arm64-v8a APK 32,159,331 B、x86_64 APK 34,379,210 B、`SHA256SUMS.txt`、`build-info.json`、`apksigner-verify.txt`） |
| 回读 | `build-info.json` 的 `app_version=0.1.65`、`app_version_code=77`、`core_commit=569dcc2f…`、`signature_state=signed-by-user`；`apksigner` 实测两 APK SIGNED（v2），`SHA256SUMS.txt` 与 Release 下载值一致 |

## 五、知识库刷新与发布稿

- 更新日志先由 Codex 起草，最终由用户重写为 4 仓 38 个新增提交口径并同步写入公开 Release 正文与根 `CHANGELOG.md`（UTC 日期 2026-12-16）；旧日志/旧版本页未改，本窗口未再改写更新日志。
- 版本页 `KNOWLEDGE/releases/v0.1.65.md`、`KNOWLEDGE/modules/ci-release.md` 的 `v0.1.65 发布事实` 块、`KNOWLEDGE/releases/README.md` 索引行、`KNOWLEDGE/README.md` 公开版/验收快照、`KNOWLEDGE/BASELINE.md` 的 0.1.65 入口、本交接均已更新；Apple 与父仓任务范围知识在此前已随修复/复审提交更新。
- 修复与发布输入由 Codex 多轮审核通过（`IOS-FI-20261216-06` 技术签收、`-07` 发布结果审核）；用户明确批准设备项范围与正式发布；文档提交前本地 `check-knowledge-facts.py`、`check-release-pages.py`、`git diff --check` 均 PASS。
- 发布结果：内核、SFA、Satelite 已公开，iOS/macOS TestFlight 双平台已上传，**待 App Store Connect 回读处理完成与内部测试组可用性**；真机项 `IOS-FI-01`/`IOS-FI-04` 保持 `NEEDS_DEVICE`（用户已批准该边界发布）；`IOS-FI-05` 暂不结案，等待上述 ASC 两项回读后归档。
