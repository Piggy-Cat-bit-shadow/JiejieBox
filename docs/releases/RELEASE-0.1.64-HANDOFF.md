# RELEASE 0.1.64 交接记录

**发布时**：2026-12-16 11:30:25Z（19:30:25 Asia/Shanghai）
**执行者**：DeepSeek Harness（DSH）会话内推进；发布运行由本会话触发
**依据**：[Release 构建指引](../RELEASE-WINDOWS.md) §1–§5、[知识库刷新指引](../../KNOWLEDGE/REFRESH.md#正式发布必做)
**范围**：内核（主仓）Release、其中 SFA APK、Satelite APK、iOS/macOS TestFlight 与发布范围知识刷新。

## 一、内核（主仓）

| 项 | 值 |
|---|---|
| 版本 | `0.1.64`（`release/JIEJIE_VERSION`） |
| 分支 / 候选 | `testing`；`release-approval/v0.1.64` 指向 `5f545dc7f06db0684d2637cfcd7c65edf7976d73` |
| 正式 tag | `v0.1.64`，annotated `5dd9ee14f96f76eb8e5b4048942338ca01554a26` |
| **tag 剥离后的完整 SHA** | **`5f545dc7f06db0684d2637cfcd7c65edf7976d73`** |
| Release URL | https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.64 |
| 公开状态 | 非 draft、非 prerelease，`published_at=2026-12-16T11:30:25Z`，11 项附件、无 DMG |
| `Kernel release` 运行 | **`49782524991`**（`head_sha=5f545dc7f`，success；`freeze`→`stage`→`publish` 全绿） |
| 公开附件 | 4 个 sing-box tarball、Apple Libbox、iOS 自签 IPA、Windows x64 安装器、两个 SFA APK、version metadata、`SHA256SUMS`（1,035 B） |
| Release 正文 | 由用户委派 GPT 撰写并定稿；回读非空，与 `CHANGELOG.md` 的 v0.1.64 条目对应；知识库不复制、不改写该文案 |
| 批准记录 | `release-approval/v0.1.64` annotated object `ced78813d1cd7952be8b32c1785a74644ae52394` → `5f545dc7f`；证据 `verify.yml` `49777628103`、`release-contract-verify.yml` `49777634591`、`native-macos.yml` `49777641006` |

发布前置与证据链：

- 版本提交 `346e8d16f`；`release-prepare` 首轮因用户文档提交移动了 `testing` 而取消，随后在包含用户文档的候选上重跑；最终 `Release preparation` `49777648297` success。
- 最终 candidate 上另行手工取得同 SHA 的 `Verify` `49777628103`、`Release contract verification` `49777634591`、`native-macos` `49777641006`；批准 `49781885747` success 后派发正式 `Kernel release` `49782524991`。
- 发布前门禁：`check-knowledge-facts.py`、`check-release-pages.py`、`git diff --check` 在知识提交后通过；`check-pin-runs` 记录 C12（`735651d357`）的覆盖运行；AAR binding/ABI/consumer lock 本地全 PASS。

## 二、SFA APK 与 Android AAR

| 项 | 值 |
|---|---|
| 包名 | `io.github.piggycatbitshadow.jiejiebox`（与原版 SFA `io.nekohasekai.sfa` 不同，可并装） |
| 版本 | `VERSION_NAME=0.1.64`、`VERSION_CODE=752`（`clients/android@368b651032445216d7258f48e69d2cd132d9882a`） |
| 两个 ABI | `arm64-v8a`、`x86_64`，同一 `Kernel release` 的 `SFA signed APKs` 作业 success |
| AAR 来源 | producer 树 `c08c451f1f6ca11d3ffc6d1ac6f5cf6cc80b86c1`；ARM64 run `49770170442`、x86_64 run `49770178172`；客户端锁与父仓 binding 一致 |
| AAR 摘要 | ARM64 main `7ee2fedbf5abda8fcf31c9a3873f2c163655d228e055203fb61e644935a59658`（31,839,249 B）/ legacy `5e7456ad60ed44e14dbae33f2b7b2d732a1f41b2f7d82c27612e930181c9d2a7`（27,256,165 B）；x86_64 main `9fc846f42ffad01e0bf56c03f9dca7b54f766fdb5abfd0815d18d02ad3b558ad`（34,046,324 B）/ legacy `2d26294ff110f91728de4085ca0ee20962bb27aaca7929e157b7f761f9bb031b`（29,356,171 B） |
| 客户端变更 | `d34824b` 按核心 `InterfaceUpdateListener.Identity()` 建监听者注册表；`368b651` 发布 0.1.64/752 并锁定上列 AAR；`android-libbox-binding.py verify`、ABI verify、consumer lock 与客户端 Gradle compile/`InterfaceListenerRegistryTest`/`verifyLibboxProvenance` 均 PASS |

## 三、Apple

| 项 | 值 |
|---|---|
| Apple 客户端 | `clients/apple@b341b088e214d84232d605982c09bf453ce3fc3c`（`a813014` 之上仅 `HakoHomeView.swift` 恢复上传/下载/状态/连接卡片样式）；`scripts/ci/check-libbox-abi.sh --client-root` 通过 |
| 编译验证 | `client-apple.yml` run `49770283469` success（Libbox、macOS、iOS unsigned 构建，ABI probe；Apple 单测未跑）；该 run 在 release-prep 候选 `c08c451f1` 上执行，Apple pin 与最终 tag 相同 |
| Libbox / 自签 IPA | `jiejie-libbox-apple-0.1.64.tar.gz`、`jiejie-ios-selfsign-unsigned-0.1.64.ipa`，均由本次 `Kernel release` 的 Apple 作业产出；正式发布的 macOS app 作业按发布合同 skipped |
| TestFlight | preflight `49787678249` success；upload `49787870236` success（`kernel_tag=v0.1.64`、`confirm_tag=v0.1.64`、`platform=both`、构建号 `202612161141`，iOS 与 macOS 同一记录）；按 §16.1 仅上传层为 `IMPLEMENTED-VERIFIED`，**App Store Connect 处理完成与内部测试组可用性未回读** |

## 四、Satelite

| 项 | 值 |
|---|---|
| tag / 客户端 | tag `v0.1.64`（annotated `3e0bfa69ae68f556f86958689dbe43d52d1f4620`）→ 客户端提交 `a27e4cb09d84c4781fb4d5beba4ddb4bf5b97cb1` |
| 版本 / 内核 | `app_version=0.1.64`、`app_version_code=76`、`core_commit=5f545dc7f06db0684d2637cfcd7c65edf7976d73`、`signature_state=signed-by-user` |
| Release APK 运行 | `49787269649` success；`published_at=2026-12-16T11:51:33Z` |
| 公开 Release | https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.64；5 项附件（两个签名 APK、`SHA256SUMS.txt`、`build-info.json`、`apksigner-verify.txt`） |
| 回读 | `build-info.json` 的 `app_version=0.1.64`、`app_version_code=76`、`core_commit=5f545dc7f…`、`signature_state=signed-by-user`；两枚 APK 均 sha256 已由 Release 回读 |

## 五、知识库刷新与发布稿

- 新增 `KNOWLEDGE/releases/v0.1.64.md`、`KNOWLEDGE/modules/ci-release.md` 的 `v0.1.64 发布事实` 块，更新 `KNOWLEDGE/README.md`、`BASELINE.md`、`releases/README.md`、`INDEX.md`、`COMMIT-INDEX.md`、`ACCEPTANCE.md`、`INVARIANTS.md`（A23/A24）及 `modules/http-client-fallback.md`、`libbox-platform-contract.md`、`masque-connectip.md`、`data-path-optimization.md`、`child-repositories.md` 的 v0.1.64 增量；**未改写旧版本页、旧发布事实、旧 CHANGELOG 条目**。
- R157 Codex 审阅：知识库“有条件通过”（要求修正 ACCEPTANCE 目标、版本页 §6–§7 旧状态、收窄 HTTP 关闭/body 断言并记录 GetBody/H3 race 残余、修正 Apple Hako 描述），都已在本版知识提交 `4b8f3d79c` 之后的文档更新中落实；Codex 对知识库的最终签收以外部 R158 审批记录为准。
- **v0.1.64 更新日志由用户委派 GPT 撰写并定稿**；`CHANGELOG.md` 的 v0.1.64 条目与公开 Release 正文保持该版本，不被知识库或本流程改写。知识库版本页 §8 只链接该文案，不复制。
- 已知残余（与模块页/版本页 §7 一致）：`GetBody` 失败路径与 H3 race×H2→H1 的请求体释放；真机 Apple split-route/macOS native-TUN、Android VPNService/Doze、桌面/USBIP、MASQUE 互通、HTTP 真实网络并发关闭未验；TestFlight ASC 处理/内部测试组未回读；无新上游合并，`CONTENT-COMPLETE=NO`。

## 六、耗时与失败记录

- 版本提交（17:44 Asia/Shanghai 左右）到 TestFlight 上传成功（19:55:49）：约 **2 小时 12 分**；其中正式 `Kernel release` 19:09:00–19:30:30（约 21.5 分钟），Satelite 19:35–19:51（约 16 分钟），TestFlight upload 19:39–19:55（约 16.7 分钟）。
- 失败/取消：首个 `Release preparation` `49767275734` 因准备期间用户推进文档提交而取消；首个 `Release approval` `49777482534` 因同一原因取消后重新申请；二者都未生成 tag/Release；`Kernel release` 正式运行一次成功。
- 用户提醒：知识库只完善本版，之前审过的更新日志与历史内容不改；0.1.64 更新日志由用户委派 GPT 完成后不再改动。
