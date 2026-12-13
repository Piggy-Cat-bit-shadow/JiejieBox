# RELEASE 0.1.61 交接记录

**发布时**：2026-12-13 21:08Z（2026-12-14 05:08 Asia/Shanghai）
**执行者**：DeepSeek Harness（DSH）会话内推进；发布运行由本会话触发
**依据**：[Release 构建指引](../RELEASE-WINDOWS.md) §1–§3
**范围**：内核（主仓）Release 与其中的 SFA APK；Satelite 与 TestFlight 是各自独立的发布面，见 §五。

## 一、内核（主仓）

| 项 | 值 |
|---|---|
| 版本 | `0.1.61`（`release/JIEJIE_VERSION`） |
| 分支 | `testing` |
| 正式 tag | `v0.1.61`，annotated `de8a292f20a9bab5b9b3660643c0b868ce0e6422` |
| **tag 剥离后的完整 SHA** | **`638a2d80e159afe73813382fe9cf409c82456612`** |
| Release URL | https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.61 |
| 公开状态 | 非 draft、非 prerelease，`published_at=2026-12-13T21:08:31Z` |
| `Kernel release` 运行 | **49161773841**（`head_sha=638a2d80e`，成功；`freeze`→`stage`→`publish` 全绿） |
| 公开附件 | **11 项**：两个 SFA APK、`JiejieBox-version-metadata.json`、Windows x64 安装器、自签 IPA、Apple Libbox、四个 sing-box tarball、`SHA256SUMS`；**无 DMG** |
| Release 正文 | 字面值「略」（0.1.61 起的约定例外），回读非空；`SHA256SUMS`（1,035 B）与逐资产 `digest` 一致 |
| 批准记录 | `release-approval/v0.1.61` → `638a2d80e`，`review_source=R80-FIX-3`，证据三条（Verify `49158404678`、Release contract `49158414739`、**macOS native `49158424493`**） |

## 二、SFA APK

| 项 | 值 |
|---|---|
| 包名 | `io.github.piggycatbitshadow.jiejiebox`（与原版 SFA `io.nekohasekai.sfa` 不同，可并装） |
| 版本 | `VERSION_NAME=0.1.61`、`VERSION_CODE=749`（客户端 `clients/android@65d28a235`） |
| 两个 ABI | `arm64-v8a`、`x86_64`，同一生产者树 `2bd2e104a` |
| 签名证书 SHA-256 | `8de14ce27d98212992709e8aef23aede089b3d53d3b0d2f077a3b7dbc70b16cf`（与 0.1.60 同一身份） |
| 本次失败与修复 | 第一次正式运行（`49123177928`）即因客户端版本仍为 `0.1.60` 被 `sfa-apk-release.yml` 拒绝；本版把客户端版本与内核版本绑定为同一事实后重跑通过 |

## 三、Apple

| 项 | 值 |
|---|---|
| Apple 客户端 | `clients/apple@b56aaf78fecd`（tag 树锁），与 `check-libbox-abi.sh` 的 `VERIFIED_APPLE_SHA` 一致 |
| Libbox / 自签 IPA | `jiejie-libbox-apple-0.1.61.tar.gz`、`jiejie-ios-selfsign-unsigned-0.1.61.ipa`，均由本次 `Kernel release` 的 Apple 作业产出 |
| TestFlight | 同 tag 已派发 `Apple TestFlight` run `49164598431`（`mode=upload`、`platform=both`）；构建号与处理状态见 §五 |

## 四、本版修掉的两个发布阻断与门禁补强

1. **Darwin 原生 UoT 写入契约**：pin 内 sing `46da633` 把 UoT 写包改为原地前插并声明 `N.FrontHeadroom`；两处测试夹具用零头部 `buf.As` 触发 `panic: buffer overflow: capacity 19,start 0, need 19`。夹具改为按 writer 分配；新增不依赖原生库的回归 `TestAFixtureBufferCarriesTheWriterHeadroom`。
2. **H2 GOAWAY 连接重选**：`ReserveNewRequest` 只占槽，GOAWAY 可落在"预留后、派发前"，客户端直接调 `ClientConn.RoundTrip` 没有重新选池。现在在**原始 `RoundTrip` 错误边界**以精确 sentinel 识别"未被接纳"，退役该连接并在同一预算内只重选一次；对端 `GoAwayError`（可伪造诊断文本）一律不重试；退役连接由 `Close`/`ResetConnections`/空闲清扫管理；严格模式同样允许同协议重选、拒绝换协议。
3. **门禁补强**：新增 `native-macos.yml` 并纳入发布审批必需证据（2 → 3），`release-approval.sh check` 与写入端同清单；`native-macos.yml` 校验两个用例各 `--- PASS:` 恰好 3 次，零命中或 SKIP 都失败。`Verify` 的 HTTP 步骤已整包 `-race`，H2 回归自动进入推送门禁。

## 五、Satelite 与 TestFlight（各自验收，内核绿灯不代背书）

| 面 | 结果 | 证据 |
|---|---|---|
| Satelite | **已发布**：tag `v0.1.61` → 客户端 `b71eccacded8`，`Release APK` `49167309585` success（build + publish），`published_at=2026-12-13T22:05:08Z`，5 项附件；`app_version=0.1.61`、`versionCode=73`、`core_commit=638a2d80e`、`signature_state=signed-by-user` | `gh release view v0.1.61 -R Piggy-Cat-bit-shadow/satelite-one --json assets`；`build-info.json` |
| Satelite 第一次尝试 | **失败并已修复**：`49164684131` 在 `:app:compileDebugKotlin` 失败——0.1.61 的 libbox 给 `PlatformInterface` 新增 `underAppStore(): Boolean`，两个 Service 未实现。在 `PlatformInterfaceWrapper` 补默认实现（返回 `false`，Satelite 不经应用商店分发）后，tag 移到 `b71ecca` 重跑通过 | 失败 run 与修复提交 |
| TestFlight | **上传成功**：`49164598431` success（`kernel_tag=v0.1.61`、`confirm_tag=v0.1.61`、`both`、`upload`），12 个步骤全 success（含 `sign, export and upload`） | `gh run view 49164598431 --json jobs` |
| TestFlight 待回读 | App Store Connect 处理完成、内部测试组可用（与 0.1.60 相同的证据边界） | App Store Connect |

## 六、后续

1. **正文回填**：本版 Release 正文为「略」；`CHANGELOG.md` 的用户向全量重写在后续专项，回填时只改文字，不动 tag、资产与签名。
2. **知识库**：本版版本页 `KNOWLEDGE/releases/v0.1.61.md` 与 `modules/ci-release.md §v0.1.61` 已入树；`release/source-lock.json` 在 tag 之后随 `testing` 前进属正常。
3. **分支清理**：`source/phase2` 与本版 tag 同 SHA，发布读回后已登记退役；`docs/local-061` 工作树待文档定稿后退役。
4. **下一轮**：上游端点已漂移到 `56e7e695`（打包/文档），以新端点对账；本版未纳入。
