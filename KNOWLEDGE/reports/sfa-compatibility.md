# SFA 兼容层迁移：构建入口、机制索引与现状态（2026-12-07）

> 专项：SFA 继承 JiejieBox 兼容机制（`C:/Deepseek/.codex-collab/SFA兼容层迁移-2026-12-07/`）。
> 本页是可复用的时点记录：**官方线现在能真实构建并核对打包字节了**，以及三路机制索引的第一批已证事实。
> 每条都绑源码位置或 run id；没有绑定证据的判断不写。

## 1. 关键进展：官方线第一次端到端构建成功

`sing-box-for-android` 的 `main` 原本**没有任何 workflow**（APK 构建只存在于未合入的 `ci/android-apk`，且其锁还停在 0.1.59 时代的内核 `c2f8cbb0`）。已把该构建门移植到 `main`（提交 `88e39e8f16c6d554b40c3ee74f5ef1934813bc61`）。

| 项 | 值 |
| --- | --- |
| run | `47852536786`（SFA 仓，`workflow_dispatch`，`main` @ `88e39e8f1`）→ **completed/success** |
| 内核生产者 | commit `113d92880ff8a9f7856f42d744feb8209a2a27b6` / run `47765991293` attempt 1 |
| 步骤 | 下载三件内核制品 → 校验 lock/manifest/provenance/AAR 字节 → `:app:assembleDebug` → 检查 APK 内 `lib/arm64-v8a/libbox.so` → 上传 |
| 打包的 provenance | `commit=113d92880…`、`version=0.1.59-113d92880`、`android-main` 含 `with_naive_outbound`、`android-legacy` 不含 |
| 锁一致性 | `coreCommit=113d92880…`、`libboxSha256=b41fd4c3…`、`libboxLegacySha256=38536d21…`，运行内逐字节核对通过 |
| 变体 | `play` / `other`（android-main）/ `otherLegacy`（android-legacy）均构建成功 |
| native 断言 | 6 个 APK 均确认含 `lib/arm64-v8a/libbox.so` |
| 产物 | APK bundle artifact sha256 `bef48b9e291bcc81d0c876c0d42934516508355b006c9419ddb48fa1affe9e41` |
| 样例摘要 | `other` universal `f5d149003ce12ec877dc27fa18ae6879b70689730dc48b324c42053c84910351`；`otherLegacy` legacy-android-5 见 run 内 `apk-sha256.txt` |

**这是 M15 的「真实构建 + 实际字节核对」证据**，覆盖官方线与父仓冻结配对的消费关系。**设备安装、首启、真实流量仍是 `NOT_RUN`**（本机无设备，见 §4）。

## 2. 构建入口的前提（别人接手必读）

- workflow 用 `gh run download` 从 **另一个仓**（JiejieBox）拉内核制品，因此需要 `KERNEL_GH_TOKEN`（或 `GH_TOKEN`）——**经典 PAT，`repo` 即可**；默认 `GITHUB_TOKEN` 作用域仅本仓，读不到别的仓的 Actions 制品。本机已把仓库 secret `KERNEL_GH_TOKEN` 配上（2026-12-07，撤销：`gh secret delete KERNEL_GH_TOKEN -R Piggy-Cat-bit-shadow/sing-box-for-android`）。
- 本仓库**没有** JDK/SDK/Gradle：本地无法编译 Kotlin。`C:\AndroidSdk` 为空、`ANDROID_HOME` 未设、无 `javac`。只有 `D:\Android\ADB.exe`（独立 adb）可做设备探针。所以**构建一律走这条 CI**，不要在本地空转。

## 3. 三路机制索引 · 第一批已证事实

索引维度：Satelite（`933365e7`，成熟兼容来源）→ JiejieBox 冻结内核（`113d92880`）→ 官方 SFA `dev`（`c9ca21f8`，共同祖先 `a9e27320`）。目标仓 = SFA `main` `88e39e8f1`。

| 机制 | Satelite（历史来源） | SFA `main` 现状 | 处置 |
| --- | --- | --- | --- |
| 平台事实聚合 | `bg/PlatformFacts.kt:54 object PlatformFacts` | **不存在**；只有 `DefaultNetworkMonitor.kt:9`（并已被 `BoxService.kt:190/343/382`、`LocalResolver.kt:27/70`、`PlatformInterfaceWrapper.kt:138/142` 使用） | 待迁移（M01）：先建立事实聚合**而不替换** `DefaultNetworkMonitor`，保持现有默认网络语义 |
| URL Test 结果对（delay + time） | `core/UrlTestResult.kt:19 data class UrlTestResult(delay, completedAt)`，`CoreGroup.kt:76/113/137` 以 `results: Map<String, UrlTestResult>` 合并运行态 | 只读延迟（任务书 §5.4 E 事实） | 待迁移（M10）：先做纯判定函数 + 现有 UI 只读延迟不变 |
| 内核生命周期封装 | `BoxService.kt:884 internal class CoreLifecycle` | 无对应封装 | 待评估（M03）：SFA 用自身 `BoxService` 生命周期，需先做故障注入反例再决定是否需要 |
| OOM 策略默认 | — | `Settings.kt:118 oomKillerDisabled … { true }`，`Application.kt:134` 投给内核，`OOMReportListScreen.kt:88/350` 可改 | 已符合 M02 的「默认 report-only」；**只有授权路径可触发 Kill Connections**，UI 现已是开关 |
| Root Auto Redirect 接口 | — | `judgeFlow(byte[] firstPacket)`：`IAutoRedirectHandler.aidl:6`、`PlatformInterfaceWrapper.kt:398`、`RootServer.kt:245` | 与冻结 AAR 一致；官方 `dev` 的 `6d1f9ad` 改 FD 版，属 D03 裁决项，**不要单方面升级** |
| 配置重载身份 | — | `ReloadIdentity` 仅 `MainActivity.kt:474` 一个调用点 | M09 待贯通：其余入口仍走 void 或旧回执 |
| Provider 刷新 | — | 冻结 AAR 有刷新 API，SFA 主应用**未找到显式调用** | M11 待接线；先确认内核已有自动刷新与 Profile 更新的关系，避免重复触发 |

## 4. 阻塞与开放项（按谁能解）

| 项 | 现状 | 最小恢复条件 |
| --- | --- | --- |
| 设备侧验收（首启、VPN/Proxy/Root、真实流量、Legacy API 21） | `NOT_RUN`：`adb devices` 为空，本机无授权设备 | 一台 arm64 授权机 + 可选 Root/Shizuku 宿主 |
| 本地 Kotlin 编译 | 不可能：无 JDK/SDK/Gradle | 装 JDK 17 + Android SDK（或全部走 CI） |
| D03：Root FD 接口升级 | 冻结 AAR 是 byte[]；官方 dev 是 FD | 需要产品/接口裁决 + 内核侧配套，不属本专项单方面可改 |
| D01/D02：Provider 独立入口、x86_64 发行、发布切换 | 未决 | 产品裁决 |

## 5. 负向结论（已查，暂不做）

- **不要用「本地编译」当验证手段**：本机工具链缺失，任何「本地跑通」的说法都无法成立；构建证据只能来自这条 CI。
- **不要把 `ci/android-apk` 分支当基线**：它的锁停在旧内核，且分支落后于 `main` 5 个提交；构建门已移植到 `main`，分支本身只在退役/归档时处理。
- **不要为兼容而整套移植 Satelite UI/数据库/生成器**（任务书 §2 明确超范围）；只迁平台事实、结果对、生命周期这类可独立成立的行为。
