# RELEASE 0.1.63 交接记录

**发布时**：2026-12-15 20:08Z（2026-12-16 04:08 Asia/Shanghai）
**执行者**：DeepSeek Harness（DSH）会话内推进；发布运行由本会话触发
**依据**：[Release 构建指引](../RELEASE-WINDOWS.md) §1–§3
**范围**：内核（主仓）Release 与其中的 SFA APK；Satelite 与 TestFlight 是各自独立的发布面，见 §五。

## 一、内核（主仓）

| 项 | 值 |
|---|---|
| 版本 | `0.1.63`（`release/JIEJIE_VERSION`） |
| 分支 | `testing` |
| 正式 tag | `v0.1.63`，annotated `ba41142171b7641970f71828f31ad49aec2c7490` |
| **tag 剥离后的完整 SHA** | **`ef649d2e35351f9ab9c9df2f4b3eade875fa3431`** |
| Release URL | https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.63 |
| 公开状态 | 非 draft、非 prerelease，`published_at=2026-12-15T20:08:09Z` |
| `Kernel release` 运行 | **49630299194**（`head_sha=ef649d2e3`，成功；`freeze`→`stage`→`publish` 全绿） |
| 公开附件 | **11 项**：两个 SFA APK、`JiejieBox-version-metadata.json`、Windows x64 安装器、自签 IPA、Apple Libbox、四个 sing-box tarball、`SHA256SUMS`；**无 DMG** |
| Release 正文 | 字面值「略」，回读非空；`SHA256SUMS`（1,035 B）与逐资产 `digest` 一致 |
| 批准记录 | `release-approval/v0.1.63` annotated object `f6865806585b1c45bc2e4529468f4aa694d5c486` → `ef649d2e3`；证据 Verify `49623178398`、Release contract `49623178584`、macOS native `49623200244` |

第一次正式编排 `49627464471` 在选择 macOS runner 时自托管 Mac 恰好全部 offline，Apple 作业进入 GitHub hosted 队列；此时 `stage`/`publish` 尚未执行、没有写入 tag/Release。取消该次运行后，在自托管 runner 恢复在线时重跑 `49630299194`，全部作业成功。

## 二、SFA APK

| 项 | 值 |
|---|---|
| 包名 | `io.github.piggycatbitshadow.jiejiebox`（与原版 SFA `io.nekohasekai.sfa` 不同，可并装） |
| 版本 | `VERSION_NAME=0.1.63`、`VERSION_CODE=751`（客户端 `clients/android@5f5ffb3`） |
| 两个 ABI | `arm64-v8a`、`x86_64`，同一次 Kernel release 的 `SFA signed APKs` 作业成功 |
| AAR 来源 | producer 树 `22fc9ae3f`；ARM64 run `49602896318`、x86_64 run `49602916443`；客户端锁与父仓绑定一致 |
| 基线 | `clients/android` 的 `libbox.lock.properties`、`release/android-libbox-binding.json` 在 tag 树内固定上述 producer 与摘要 |

## 三、Apple

| 项 | 值 |
|---|---|
| Apple 客户端 | `clients/apple@a81301467058ff33317c03090b39a3467e5e3bed`（tag 树锁），与 `check-libbox-abi.sh` 的 `VERIFIED_APPLE_SHA` 一致 |
| Libbox / 自签 IPA | `jiejie-libbox-apple-0.1.63.tar.gz`、`jiejie-ios-selfsign-unsigned-0.1.63.ipa`，均由本次 `Kernel release` 的 Apple 作业产出 |
| 迁移验证 | macOS 无签名 DMG Xcode 构建 run `49612257828` success；Apple 单测套件 run `49614038141` success；iOS 构建验证 run `49622342608` success |
| TestFlight | `apple-testflight.yml` preflight `49636128815` success；upload `49637140751` success（`kernel_tag=v0.1.63`、`confirm_tag=v0.1.63`、`platform=both`，构建号 `202612152016`） |

## 四、本版修掉的迁移与发布阻断

1. **sing-ffi 迁移**：内核 libbox、Android、Apple、Satelite 全面从 gomobile/gobind 切到 `sing-ffi`；value types、批量连接查询/事件、async LocalDNS、TunOptions loopback、JudgeFlow fd 与配置恢复入口随之落地。**旧 gomobile 生成绑定的调用方必须随本版客户端升级**。
2. **Apple runtime overlay 与 SwiftPM**：`build_libbox` 改为直接构建并运行 pinned `sing-ffi`（避免 `go tool` 把 `$GOROOT/bin` 提到 PATH 前导致 overlay go shim 生效失败）；校验器支持 static-library xcframework 的 `.a` 布局；移除无效的强制 `-a` 重建。
3. **Apple 客户端编译/测试**：修复 fork Hako 文件的 Perception import、`HakoGroupView` 排版样式、`LogViewModel` 的 `super.init()`、`GlobalChecksModifier` 的 `onChangeCompat`、SFI 的 `@Perception.Bindable`；`HakoSubscriptionUsage` 测试包显式依赖 `swift-perception 2.0.12`；iOS/macOS 构建增加 `-skipMacroValidation`。
4. **门禁稳定性**：`verify-apple-signed-artifact.sh` 的 `printf | grep -q` 在真实大 IPA 上因 `pipefail` + SIGPIPE 误报无 `Payload/*.app`，改为 here-string 并新增 6000 项目录回归；`oomprofile` mirror/stdlib 差分测试通过停自动 GC 与显式 GC 两次消除 GC 周期时序抖动；Xcode 失败诊断过滤警告，避免 Swift 6 提示淹没真实编译错误。
5. **Release 编排**：修正 AAR 输入摘要变更后的双 ABI 重建与重绑定、Apple/Android 客户端 pin 与 pin-runs 覆盖证据；最终候选在 Verify、Release contract、native-macos 三项同 SHA 证据后审批并发布。

## 五、Satelite 与 TestFlight（各自验收，内核绿灯不代背书）

| 面 | 结果 | 证据 |
|---|---|---|
| Satelite | **已发布**：tag `v0.1.63`（annotated `0cb547f5b441067069a9ffae80a19b3c9105b8b9`）→ 客户端 `f316f164af87b26b6a8cfd337fd4b9f9a5a555bf`，`Release APK` `49636063993` success，`published_at=2026-12-15T20:27:55Z`，5 项附件；`app_version=0.1.63`、`versionCode=75`、`core_commit=ef649d2e3`、`signature_state=signed-by-user` | `gh release view v0.1.63 -R Piggy-Cat-bit-shadow/satelite-one --json assets`；`build-info.json` |
| TestFlight | **上传成功**：preflight `49636128815` success；upload `49637140751` success（`both`，构建号 `202612152016`），签名、导出与上传步骤全部成功 | `gh run view 49637140751 --json jobs` |
| TestFlight 待回读 | App Store Connect 处理完成、内部测试组可用；仅记录「已上传，处理中」，不写成「可安装」 | App Store Connect |

## 六、后续

1. **正文回填**：本版 Release 正文保持字面值「略」；`CHANGELOG.md`、`KNOWLEDGE/releases/v0.1.63.md`、`KNOWLEDGE/modules/ci-release.md` 与知识库入口在发布后提交补齐，不移动 tag、资产与消费锁。
2. **真机差额**：Apple 真机安装/运行、macOS native-TUN、Android VPNService/Doze、桌面真机行为未在本次验证；内容完整性仍为 `CONTENT-COMPLETE=NO`。
3. **分支清理**：Apple 临时修复分支 `fix/hako-perception-dep` 已并入 main 后可删除；`ffi/migration` 分支持续保留迁移记录。
