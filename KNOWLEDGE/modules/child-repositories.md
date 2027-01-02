# 子仓库与分叉依赖（Child repositories and forked dependencies）

## v0.1.75 Lite 正式消费

[实际跨仓复算](../releases/v0.1.75.md#7-两版实际消费与独立证据)：主仓13、Android2，共15。20个 Go pin、sing-ffi、29 Cronet 原生模块、Apple/Desktop/Dashboard/Windows gitlink 均无变化。源码依赖仍存在不代表默认构建启用；见[Lite 档位](lite-build-profile-0175.md)。

## v0.1.74 正式消费

[逐仓复算](../releases/v0.1.74.md#6-逐仓范围复算)：root 8（含前版文档回填、pin 与发布元数据）、Apple 1（当前会话级内存熔断修复）、Android 2（版本与正式 AAR lock），共11个新端提交。独立 Satelite 1。20 Go pin、官方 sing-ffi、Cronet native、Desktop/Dashboard/Windows gitlink 同前。

## v0.1.73 正式消费与祖先覆盖

[逐仓复算](../releases/v0.1.73.md#6-跨仓范围复算两个正式-tag-实际消费)记录三仓375个新增可达提交（320 个为仅祖先对齐、第一父链55）。20 Go pins、官方工具 sing-ffi、Cronet native、Desktop/Dashboard/Windows gitlink 保持上一版；正式 Apple 与 Android 消费前进。26 仓历史比较点与 656 条逐项处置登记见[祖先台账](../../docs/fork/upstream-ancestry-2027-01-01.md)，内容验收状态不因 Behind 0 而改变。

## v0.1.71–v0.1.72 正式消费与维护分支

[0.1.71 逐仓消费范围](../releases/v0.1.71.md) 与 [0.1.72 逐仓消费范围](../releases/v0.1.72.md) 覆盖新增 fork 的上一版实际上游 require、直接消费、3 客户端、Dashboard、Windows gitlink 和官方 sing-ffi。当前正式 pin 见 [BASELINE](../BASELINE.md)。

0.1.71 统一融合过的仓仍按各自声明的正式维护线管理；0.1.72 的分支收敛执行记录见[分支收敛归档](../reports/0.1.71-upstream-fusion/branch-convergence-r262)。cronet-go 源码 main 与生成 Go 绑定及原生产物的 go 分支职责不同，发布实际选择以 go.mod、source-lock 与嵌套原生 pin 为准。不要把源码线与生成线的提交差距直接当成待合并的上游代码。

## v0.1.70 正式消费（2026-12-26）

[发布锁与版本比较](../releases/v0.1.70.md) §4 记录 30 个主仓提交和 4 个客户端提交。Go 依赖、Cronet 原生模块、Desktop 与 Dashboard 锁定值均与 v0.1.69 相同。完整 pin 见[基线](../BASELINE.md)。

| 仓 | 本版 pin | 消费变化 |
|---|---|---|
| `clients/apple` | `b6781677cf1bbe6d03e5d3ad623b7a19f89e0159` | 此次唯一客户端提交调整本地状态订阅。堆采样默认值由主仓的 Apple Libbox 构建设置。 |
| `clients/android` | `ed0a251201bb6b56ab90c76e33f68118433d8071` | 先绑定 `7c62e7e5f5e1`，更新版本至 0.1.70/758，再绑定最终生产者 `fbcaa819efb4`。双 ABI 以[最终绑定](../../release/android-libbox-binding.json)为准。 |

## v0.1.69 正式消费（2026-12-26；`959b88c72ecb`）

**来源为正式 tag 的发布锁。** `v0.1.69^{}:release/source-lock.json`（blob `d4c9614fe903e0491b224f4dea1d86bfc265890e`）为 `release_version=0.1.69`：13 Go pin + 3 clients + nested `1822cfc4f591`，29 个 Cronet 原生模块仍为 `5cb02380d61d` / `956013155a1e`。相对 `v0.1.68^{}`，只有 **sing、sing-tun、clients/apple、clients/android** 四行前进；其余 Go 模块、Cronet root/all 与原生层、Desktop 与嵌套 Dashboard 同前。主仓比较范围 `d684aa66b436..959b88c72ecb` 为 **114 提交、218 文件 / +28,299 −1,121**（r8 runtime `fb760e7b` 后只有发布输入/接线）；子仓新增提交：sing 1、sing-tun 2、Apple 5、Android 2，合计 10 个。Apple 无真机结论，Android 真机 VPNService/Doze 未验。

| 仓 | v0.1.68 正式 pin → v0.1.69 发布 pin | 本版新增提交与实际消费 |
|---|---|---|
| `github.com/sagernet/sing` | `c6bc970f27b0` → `696f5d21c77e` | `696f5d2 feat(buf): observe real backing capacity and final Release`；7 文件 / +478 −17。默认 nil 的 `BufferObserver`、`NewSizeWithObserver` 与 `CopyWithIncreateBufferPermitObserved` 把 observer 带入 extended/wait/vectorised 的 userspace stream copy，只有最终 refcount Release 成功才通知 requested/真实 `cap(data)`；splice/direct、packet、cached/writer-private、allocator pool retention 不在覆盖内。[内存专题](memory-reclaim-closed-loop-0169.md) §5。 |
| `github.com/sagernet/sing-tun` | `6a832a205f7d` → `9b2d94171635` | `ce19ae3`：engine exit 的 pending trim 终态回执、退出后拒绝新指令、multi-queue 撤销预启动 gate、64 条回执上限；`9b2d941`：trim 后在同一安全点清旧 read-window，增长只由新帧启动，`FreezeReadGrowth`/ceiling 仍约束。[内存专题](memory-reclaim-closed-loop-0169.md) §4。 |
| `clients/apple` | `3cd7d43744ca` → `e16ed4ed5a48` | 5 提交：默认 iPhone TF/自签 Power Report 开启（显式保存值优先）；长文本预览保头尾并修 UTF-8 截断；隔离草稿在列表/预览/导出可读且不伪造完成；Power 导出 staging 跨模块且明确类型；retired PacketFlow generation 围栏与低水位读取门。[Power Report 专题](power-report-diagnostics-0169.md) §4–§5、[Apple 自签页](apple-selfsign-loopback.md)。 |
| `clients/android` | `319ec9bca2bd` → `f39c96c3d4f2` | 客户端 SFA `0.1.69/757`（`VERSION_CODE 756→757`、`VERSION_NAME 0.1.68→0.1.69`，直接父提交 `801365de` 已更新双 ABI 绑定，`f39c96c` 只调整版本。与上版相比 AAR 摘要已变，sing-ffi Kotlin 源码未变）。生产者内核 `fb760e7be`：ARM64 run `51849047710` attempt 1，x86_64 run `51849077760` attempt 1；最终 binding producer/consumer 已绑定（lock_sha256 `7924c8e8…`，build_inputs 3149…/2974 `300420a7…`），Android binding workflow 证据 run `51862700187` success；公开 SFA APK 双 ABI 随 v0.1.69 Release 回读。 |

**Android 消费链与发布输入边界：** `release/android-libbox-binding.json` 在最终 tag 上记录 ARM64 主/legacy `libbox.aar` 32,638,433 B / `15161164…`、`libbox-legacy.aar` 28,036,222 B / `1e0deec7…`；x86_64 `libbox.aar` 34,850,353 B / `a8939726…`、`libbox-legacy.aar` 30,159,796 B / `82d6a0fc…`。`34fdaef4a7` 的 pin/selector proof 与后续 `0cf44f8823` 的 selector-proof 记录只是发布输入/证据接线，不改变上述 runtime 或 AAR 字节；旧被否候选从未公开发布，只保留最终有效审批。**Android SFA 首次 kernel-run 因版本名/版本号仍为0.1.68/756被真实门禁拒绝**，`f39c96c` 机械修正版本属性后重跑成功；不要把它写成运行时源码变化。**Apple 5 提交在发布前本地只有 host/Swift shim/静态证据；最终 M 的 Apple CI 51869910018 与正式 release 51873321192 已在真实 macOS runner 用 Xcode 成功编译/打包，仍无真机结论。**

## v0.1.68 正式消费（2026-12-25）

[本版跨仓核验](../releases/v0.1.68.md) §5 记录两端 pin 和实际新增提交。[基线](../BASELINE.md) 列出全部锁定依赖。相对上一版，sing 与 sing-tun 更新，Cronet 的 root / all 及五个受控原生模块前移，Apple 与 Android 客户端更新。Desktop、Dashboard 不变。Cronet 原生模块按实际 replace 取值，五个模块只计一次生成提交。

## v0.1.66 发布 pin（2026-12-21 公开；source-lock 来自 tag `v0.1.66^{}`）

**这一节是当前候选事实**；`605d24e22869da6e3a89a828444c6bc05b3a5bc2` 的
`release/source-lock.json` 有 **13 条 `go_modules` + 3 条 `clients` = 16 条** pin（不是 v0.1.65
tag 的发布锁；最终 final SHA 的锁须再读回）。2026-12-21 随后的 r25 dashboard alignment
把 `clients/desktop` 改为 `959c23c0cc3b`、nested dashboard 改为 `1822cfc4f591` 并写入实际
`pinned`（root 消费作 `29f992ee5e78144b20184fd55303f6dfc25a0c27`）；最终公开 v0.1.66 的
Desktop 再经 `15ba7327a6613eb646ff8fbdf17a89bee9d26e26`（NSIS 修复），tag lock digest `3b43c2d1eb3c`。
机器可读权威仍是
`release/dependencies.json`（仓库/分支/策略）与 `release/source-lock.json`；分支头/策略的实际
状态见 `release/pin-runs.json`。下方「17 仓关系图（2026-12-09）」及更早 pin 段保留为历史。

| 模块 / 路径 | pin（140b637105 整改快照） | 说明（本轮变化/证据） |
|---|---|---|
| `github.com/sagernet/sing` | `c9c5041cf36b` | Round26 Windows/POSIX 零长 UDP waiter；当前 pin |
| `github.com/sagernet/sing-tun` | `712e493bd4f2` | Round25 final TUN audit 消费；与 r24 相同 |
| `github.com/sagernet/sing-quic` | `e70ba9003b00` | Round41 独立复核 PASS：`v0.7.2-0.20261221024453-e70ba9003b00`；newOfferContext values/共享 offer client ctx/TUIC-Hysteria waiter 修复，c67d 消费 |
| `github.com/sagernet/quic-go` | `f3bd87da0d70` | Round26 0-RTT token/expiry 收口；当前 pin |
| `github.com/metacubex/utls` | `c6684e030883` | Round23 独立复核 PASS；当前 pin |
| `github.com/sagernet/wireguard-go` | `20c14314dacf` | Round26 AWG3.1 random_trailers/hybrid；当前 pin |
| `github.com/sagernet/sing-anytls` | `71fe2dcbcf16` | Round25b idleExpiryState 原子 snapshot；当前 pin |
| `github.com/sagernet/sing-shadowsocks` | `22b76cd75792` | Round26 **新 fork**（dev）：replayFilter 认证后 check-add |
| `github.com/sagernet/sing-shadowsocks2` | `0683bfcbab71` | Round27 **新 fork**（dev；旧 upstream dev 46f0d2 已归档）：4 个出站协议修 |
| `github.com/sagernet/sing-vmess` | `0fd6b4954fb2` | Round26 **新 fork**（dev）：Vision/VMess AEAD 修；`0fd6b49` 为最终 PASS |
| `github.com/enfein/mieru/v3` | `834596bf16f7` | Round26 默认禁用旧 UDP + opt-in/capability gate；旧 `9259` 有 HIGH |
| `github.com/sagernet/cronet-go` | `86ab484d435f` | 2026-12-21 受控 Go-only 发布（run `50700096671` publish success，go_only=true；main 0419d737→build 782738344ee5→go 86ab484d435f）：root `v0.0.1-143.0.7499.109-2.0.20261221003209-86ab484d435f`；29 个 native lib 不变（五目标 42b76a07535c + 24 个 956013155a1e） |
| `github.com/sagernet/cronet-go/all` | `86ab484d435f` | Go-only aggregate `v0.0.0-20261221003209-86ab484d435f`，父 build 782738344ee5；root require 记录 782738344ee5，all/go.mod 指 root 782738344ee5 + 原 5/24 libs |
| `clients/apple` | `c36c4cba59af3de9f8b724ac3449854a79a5cdfc` | P3-TUN 候选；源复核已过，Xcode/真机未验 |
| `clients/android` | `af094c33ed02f446db8b1d7be785715f8cd78016` | 0.1.66候选最终AAR绑定：API/状态订阅、generation-fenced；a9f4fa63fb/9ea5c7b7ca 绑定 ce49712b 双 producer AAR（ARM64 run 50703653023 / x86_64 run 50703656794 success；lock digest 0f2f0c6bf03e）；rebind/verify PASS，真机未验 |
| `clients/desktop` | `15ba7327a6613eb646ff8fbdf17a89bee9d26e26` | 最终 v0.1.66：Dashboard nested 1822cfc4f591；NSIS 直接 makensis + 失败退出码传播；本地 build、Windows audit 50772446156 + runtime 50775887226/50775938189 success；Electron 真窗口未验 |

`nested`：`clients/desktop/dashboard` = `1822cfc4f5911b81861cf85c1504de882c919b0f`
（2026-12-21 r25 alignment 从 Desktop `959c23c0cc3b` 读回；source-lock 的 `nested[].pinned`
已记录这个实际 gitlink，不再是 `null`；Dashboard 提交为 workflow-only，对齐 standalone CI/deploy 的 shared shell pin `55e2f960`）。

**Dashboard 正式消费闭环**：Dashboard fork main `1822cfc4f5911b81861cf85c1504de882c919b0f`
（仅 workflow-only，对齐 shared shell pin）→ Desktop `959c23c0cc3b0ee88c39022a27fdf210c0ed193b`
→ root `29f992ee5e78144b20184fd55303f6dfc25a0c27` → 最终 Desktop `15ba7327a661`（NSIS 修）→
公开 v0.1.66 树 `1d02244078`；tag `release/source-lock.json` 的 `nested[].pinned=1822cfc4f591…`
（非 null）。Dashboard standalone 本地
install/generate/lint/lint:css/140 tests/build PASS；remote Deploy run **50716818016 success**
@ exact `1822cfc4f591`（覆盖 install/generate/tsc/vite/pages，产出 hash 匹配）。**GitHub fork CI
自动 push/PR 未运行**；上述本地 CI 命令为独立记录，不冒充 remote CI。Desktop embedded
generate/typecheck/86 tests/build PASS；Electron 真运行未验。

**当前候选的 pin 变化与注意**（相对 v0.1.65 发布池）：`sing`/`sing-quic`/`quic-go`/`wireguard-go`/
`mieru` 自 r24 起再升级（r24→fe13：sing e7217→c9c5041、sing-quic a3d8→616b6、quic-go e863→f3bd87、
wireguard-go 520bd→20c143、mieru 9259→834596）；新增 3 个 fork 模块 `sing-shadowsocks`、
`sing-shadowsocks2`、`sing-vmess`。`sing-tun`、`utls`、`sing-anytls`、Apple/Desktop gitlink
在 r24→605 未变；**Cronet root/all 改为 `86ab484d435f`，29 个 native lib 仍 42b76a07535c/956013155a1e**；
**Android client 经 a9f4fa Android rebind 改为 `af094c33ed02f446db8b1d7be785715f8cd78016`**。
`sing-shadowsocks2` 远端 `dev` 分支对齐审阅 SHA `0683bfcb`（旧 upstream `46f0d2` 用 tag 保留）；
`sing-shadowsocks`/`sing-vmess` 的修复也已 promoted 到各自 `dev`。分支/观察 tip 以 `release/pin-runs.json`
与最终读回为准；不要用历史 `r27-fix` 名追 pin。

**Cronet 四层身份（§28A.7A.2；605d24e228 最终候选）**：

| 层 | 身份 | 证据 |
|---|---|---|
| 源码 (fix) | f05d02f81684…（padding negotiation Go 修）+ **0419d737055f5eae21290f3023ad448dbaad056c**（cronet-go main，新增显式 `go_only` 发布模式） | 独立复核 net-r23 PASS；f05d/full go-only mode 变更范围见报告 04 |
| 原生构建 | **未变**：Round13/DF04 受控五目标 run `50623688057`；五目标 android_arm64/android_amd64/windows_amd64/darwin_arm64/ios_arm64 = `42b76a07535c`；其余 24 个 = `956013155a1e`；共 29 module_shas | `release/source-lock.json` 的 `cronet_native.module_shas`、`release/cronet-provenance*.txt`；重建 run `50697913241` 的 native bytes 与 origin/go 相同而不能作为新native |
| go 发布线 | run **`50700096671`** success（workflow_dispatch，head 0419d737，profile jiejiebox，publish true，reuse `50697913241`，go_only=true）；go head **86ab484d435f7a86a836c6e26d6444a2558eb643**：build `782738344ee5`（`Build from 0419d737`）→ aggregate `86ab484d435f`（`Generate all package`，00:32:09Z）。root canonical `v0.0.1-143.0.7499.109-2.0.20261221003209-86ab484d435f`；all `v0.0.0-20261221003209-86ab484d435f`；旧 go tip `01801c0821fb` 归档 `archive/go-previous-01801c0821fb` | `release/dependencies.json`、`release/pin-runs.json` observed go tip/main、`release/cronet-source-revisions.txt`（naiveproxy gitlink fd822… 未变） |
| 内核消费 | root/all replace = **`86ab484d435f`**（root require 记录 build commit `v0.0.1-...20261221002314-782738344ee5`，replace 指向 86ab；all/go.mod 指 root 782738344ee5 + 42b/956 libs）；`go.mod`/`test/go.mod`、go.sum、source-lock、deps、pin-runs 在 **a5d150719d** 更新；29 个 native lib replace pins 不变（五 42b76a07535c、其余 24 956013155a1e） | `a5d150719d`；`release/source-lock.json` go_modules cronet root/all 86ab484d435f + cronet_native module_shas；实际 tagged consumer `go test -tags with_naive_outbound,with_purego ./protocol/naive` 记录 PASS 2.564 s；root build/tidy/list/verify 记录 pass；独立 consumer review PASS a5d（tagged naive tests） |

`cronet_contract_test.go` 已适配：允许**文档化的 go-only root generation**，同时保留全部 29 个
native per-module 字节/版本校验。`release/cronet-provenance*.txt` 字节摘要仍有效、naiveproxy
gitlink `fd822b95363c084a17e3911b895faf2a9e4792eb` 未变。**a5d 是 pin 消费／契约测试，不是最终
CI/最终发布**；Android 已由 a9f4fa 绑定 af094c33（producer ARM64 50703653023 / x86_64
50703656794 success；lock digest 0f2f0c6bf03e）；pin-runs offline check PASS at lock digest
0f2f0c6bf03e, covering run 50705699834 (head b7ab0a2c05)。仍待 final CI 回读与最终整项目
review。两个失败路径（reuse-only `50697353301`、真重建 `50697913241`）保留在报告 04/06 作为负例。

### 发布期记录（v0.1.64/v0.1.65 历史；不用于当前 pin）

- **Apple**：0.1.63 的 `a813014` 之上 `b341b08` 只改 `HakoHomeView.swift`（恢复 iOS Hako 首页
  上传、下载、状态与连接卡片的 `DashboardCardView` 样式）；2026-12-16 发布后 `2285d4f` 修复 iPhone 自签 IPA
  配置导入（`HakoNewProfileMenuView`/`HakoNewProfileView` 改用 `UIDocumentPickerViewController(asCopy: true)`，
  暂存沙盒副本并按沙盒/外部 URL 分流读取），`05a423d` 恢复 `HakoConnectionListView` 的
  `ConnectionDataModel.observe()` `.task`（连接页不再永久加载）以及 `HakoPhoneRootView` 的
  `pendingSettingsPage` 路由环境，`cf9453d` 吸收全面 Hako UI 审计修复（远程导入呈现、远程控制首页、
  iOS 15–25 配置添加、Home 卡片刷新、代理门禁与冷启动重载、日志导出/搜索、终端加载与主题、
  Ghostty 符号栏、Taildrop 单弹窗、On Demand 移动/删除/校验、Activity/Proxies 断连与乐观状态回滚、
  Hang 报告元数据、只读 USB/IP 页脚），`4a7dc8e` 处理 Codex 复审（测速连接代次、展开操作身份、
  暂存退出/迟到清理与 GroupActionStateTests），`1ed649e` 同步 Apple 任务范围知识、把导入机制写为
  待真机验证假设并记录共享代理/连接模型兼容说明（无源码变化）；第二轮复审 `72bf368` 修复确认展开值
  双失败回退与保存/退出暂存清理时序，`13fd0dc` 同步知识（无源码变化）；第三轮复审 `9ed67b2` 让换选暂存
  期间禁用创建、保存进行中延迟清理旧副本并补宿主反例，`7931887` 同步知识（无源码变化）；静态门禁 15 项/27 负例、
  Swift 解析与宿主 staging 7 项通过，编译/真机证据以本专项台账为准。
- **Android**：`5f5ffb3` → `368b651`，核心修复是 `d34824b` 按 core `Identity()` 维护监听者
  注册表（租约保护发布、已存/临时 wrapper 各释放一次，纯 JVM 回归）；随后 0.1.64 版本提交
  `368b651` 将 `VERSION_NAME=0.1.64`/`VERSION_CODE=752` 与 AAR 锁绑定到内核 `c08c451f1`
  重建的双 ABI（ARM64 run `49770170442` / x86_64 run `49770178172`）。平台与新内核必须同版；
  旧客户端不能满足 `Identity()` ABI 契约。

## 17 仓关系图（2026-12-09）

这个项目的仓库不是一个平面清单：**内核消费 Go 依赖，客户端消费内核产物，`cronet-go` 消费 Chromium 源码**。
按消费方向读，比按字母序读有用。下表覆盖本项目的全部 17 个仓；组织里另有 4 个无关仓库（`address`、
`cloud-mail`、`mihomo-mrs-converter`、`sing-box-drover`）不在此列。

### A. 内核仓（1）

| 仓 | 角色 | 谁消费它 |
| --- | --- | --- |
| `JiejieBox` | 内核 fork（本仓）；`testing` 是开发线 | 四个客户端以 AAR / framework / 二进制消费 |

### B. 客户端仓（5，**两个 Android 客户端分开**）

| 仓 | 平台与角色 | 消费什么 |
| --- | --- | --- |
| `sing-box-for-android` | **Android 客户端（主线）**：正式 App，`main` 走锁定的内核 AAR | 内核 arm64 / x86_64 AAR |
| `satelite-one` | **Android 客户端（另一支）**：基于自定义内核的另一款 Android 客户端，与上者并列，**不是其分支** | 自定义内核构建 |
| `sing-box-for-apple` | iOS / macOS / tvOS 客户端（Swift） | 内核 framework，pin 由 `source-lock` 与 gitlink 双重约束 |
| `sing-box-for-desktop` | Windows 实验客户端 | 内核二进制；嵌套引用 dashboard |
| `JiejieBoxFlutter` | Flutter 五平台客户端（Windows 宿主） | 内核库 |

### C. 依赖与源码链（11）

| 仓 | 角色 | 关系 |
| --- | --- | --- |
| `naiveproxy` | Chromium / Cronet 源码支线，默认分支 `cronet-go-dev-v154-patch5` | **链条起点**：为 `cronet-go` 提供源码 |
| `cronet-go` | 定制 Cronet 的规范 fork；`main` = 源码，`go` = 已发布模块与原生库 | **中间层**：`naiveproxy` → 本仓 → 内核；它同时是内核 `go.mod` 的两个 replace 条目（`cronet-go`、`cronet-go/all`） |
| `sing` | 核心库 | 内核 `go.mod` replace |
| `sing-tun` | 透明代理与 TUN 库 | 同上 |
| `sing-quic` | quic-go 之上的 QUIC 封装 | 同上 |
| `quic-go` | QUIC 实现 fork | 同上 |
| `utls` | TLS 指纹库 fork | 同上 |
| `wireguard-go` | wireguard-go pin + AmneziaWG 3.x 移植（own 仓） | 同上 |
| `sing-anytls` | AnyTLS 协议库 | 同上 |
| `mieru` | mieru 协议库 | 同上 |
| `sing-box-dashboard` | Web 面板 | 被 `sing-box-for-desktop` 以嵌套 gitlink 固定 |

### D. 三条跨仓链

```text
Chromium/Cronet 源码：  naiveproxy ──► cronet-go ──► JiejieBox（内核的 HTTP 栈与 native 宿主）
Go 依赖：                sing / sing-tun / sing-quic / quic-go / utls / wireguard-go / sing-anytls / mieru
                                                              └──► JiejieBox 的 go.mod replace（10 个）
内核产物：              JiejieBox ──► sing-box-for-android（AAR，双 ABI）
                                ──► sing-box-for-apple（framework，gitlink pin）
                                ──► sing-box-for-desktop ──► sing-box-dashboard（嵌套 gitlink）
                                ──► JiejieBoxFlutter（五平台）
                                ──► satelite-one（另一支 Android 客户端，与上面那个并列）
```

**当前 pin 的权威来源**始终是 `release/source-lock.json` 与客户端各自锁文件；本页只给关系，不复述数字。
要查当前值，用上面的关系找仓，再用 `source-lock` 取 pin。

## 0.1.45 依赖融合（2026-11-13 scoped delta）

固定源码目标：`3032ca5199dbd151be0b2cd006fba191b87cc1e8`。以下为本轮源码锚点与既有定向回归层级；设备、性能和发布结论另见验收索引。

主仓 pin 消费 sing、sing-tun、sing-quic、quic-go、uTLS、wireguard-go、sing-anytls、Mieru、cronet-go 等 fork；sing-tun 与 Mieru 已迁到其默认分支提交。核对顺序为父仓 gitlink、嵌套 gitlink、Go replace、release/source-lock.json，再读子仓实现；不把移动分支头等同于固定消费。


## 当前 pin（2026-12-09 实测，优先于下面的 2026-11-13 清单）

**这一节是当前事实**；下面「历史（2026-11-13）依赖仓库清单——**已不是当前事实**」保留为历史，它的 pin 已经过期，不要据此追上游差异。
机器可读的权威仍是 `release/dependencies.json`（仓库/分支/策略）与 `release/source-lock.json`（pin）；
本节由前者摊平而来。

| 模块 / 路径 | 仓库 | 当前 pin（`release/source-lock.json`） |
|---|---|---|
| `github.com/sagernet/sing` | `Piggy-Cat-bit-shadow/sing` | `0f5cce423b37` |
| `github.com/sagernet/sing-tun` | `Piggy-Cat-bit-shadow/sing-tun` | `ba4550bc359f` |
| `github.com/sagernet/sing-quic` | `Piggy-Cat-bit-shadow/sing-quic` | `fc25c33986b6` |
| `github.com/sagernet/quic-go` | `Piggy-Cat-bit-shadow/quic-go` | `5dcec28705e3` |
| `github.com/metacubex/utls` | `Piggy-Cat-bit-shadow/utls` | `66ffa90de8c2` |
| `github.com/sagernet/wireguard-go` | `Piggy-Cat-bit-shadow/wireguard-go` | `6e9469b264c1` |
| `github.com/sagernet/sing-anytls` | `Piggy-Cat-bit-shadow/sing-anytls` | `63e840ef247f` |
| `github.com/enfein/mieru/v3` | `Piggy-Cat-bit-shadow/mieru` | `9b14c1f845b8` |
| `github.com/sagernet/cronet-go` | `Piggy-Cat-bit-shadow/cronet-go` | `956013155a1e` |
| `github.com/sagernet/cronet-go/all` | `Piggy-Cat-bit-shadow/cronet-go` | `956013155a1e` |
| `clients/apple` | `Piggy-Cat-bit-shadow/sing-box-for-apple` | `b56aaf78fecd551308b78bc6030560e3fe24f611` |
| `clients/android` | `Piggy-Cat-bit-shadow/sing-box-for-android` | `12ba0aef8cc3473ec52c139bd2cb8e148a02c20a（2026-12-12 刷新：此前该行仍记 860f7174，已落后 code pin 两代）` |
| `clients/desktop` | `Piggy-Cat-bit-shadow/sing-box-for-desktop` | `7b682595fa982d1393cba14fb2edf24bf04eda4b` |
| `clients/desktop:dashboard` | `Piggy-Cat-bit-shadow/sing-box-dashboard` | `63a68d8cb2a7e18494b4022c70bbef2e5753014e` |

- 客户端 pin 与 `clients/*` gitlink、`scripts/ci/check-libbox-abi.sh` 的 `VERIFIED_*_SHA` 必须同时移动，
  否则门禁会拿两个版本互比；
- Apple pin 现为 `b56aaf78f`（2026-12-12 前移：客户端补 underAppStore + 自签豁免）。这是**pin 事实**，不是平台验证。该 pin 上的 macOS 构建**已跑通**
  （run 48835784789，DMG 97 044 718 B，六个框架全部 arm64）；仍需宿主的是 SFM native-TUN 的设备行为与 iOS 真机；
- `cronet-go/lib/*` 的平台归档属 `controlled`：只在重建归档时移动，不随 `go.mod` 自动前移。

## 2026-11-13 依赖仓库清单（Current dependency repositories）

本节只更新**仓库名单与当前 pin**，不重写下面的历史节；完整刷新流程见 `KNOWLEDGE/REFRESH.md` §25A。
机器可读的事实仍是 `release/dependencies.json`（仓库/分支/策略）与 `release/source-lock.json`（pin）；
本节把它们摊平。表中 pin 已按当前 `testing` 的 `release/source-lock.json`、`go.mod` 与客户端 gitlink 核对；Go 依赖与客户端 pin 最初在整合分支 `427889cf24b` 记录，后已并入 `testing`。策略含义见 `release/dependencies.json`
（`update` = 发布准备可前移；`controlled` = 只能重建归档才能动；`report` = pin 在另一个仓库里）。

### Go 依赖（`go.mod` / `test/go.mod` 的 replace）

| 模块 | 仓库 | 分支 | 策略 | 当前 pin |
|---|---|---|---|---|
| `github.com/sagernet/sing` | `Piggy-Cat-bit-shadow/sing` | `dev` | update | `4abfaed41727` |
| `github.com/sagernet/sing-tun` | `Piggy-Cat-bit-shadow/sing-tun` | `dev` | update | `ab63d63ac306` |
| `github.com/sagernet/sing-quic` | `Piggy-Cat-bit-shadow/sing-quic` | `main` | update | `c1b074f1f868` |
| `github.com/sagernet/quic-go` | `Piggy-Cat-bit-shadow/quic-go` | `sagernet` | update | `158445cdda77` |
| `github.com/metacubex/utls` | `Piggy-Cat-bit-shadow/utls` | `main` | update | `e14b88879d80` |
| `github.com/sagernet/wireguard-go` | `Piggy-Cat-bit-shadow/wireguard-go` | `awg3-inject` | update | `7ece3d66d79d` |
| `github.com/sagernet/sing-anytls` | `Piggy-Cat-bit-shadow/sing-anytls` | `main` | update | `8473492a5afe` |
| `github.com/enfein/mieru/v3` | `Piggy-Cat-bit-shadow/mieru` | `main` | update | `b5934f7136b4` |
| `github.com/sagernet/cronet-go` | `Piggy-Cat-bit-shadow/cronet-go` | `main` | update | `362e63b14ce2` |
| `github.com/sagernet/cronet-go/all` | `Piggy-Cat-bit-shadow/cronet-go` | `main` | update | `7ce9c49b464a` |
| `cronet-go/lib/*`（29 个平台归档） | `Piggy-Cat-bit-shadow/cronet-go` | — | controlled | `362e63b14ce2`（与 root 同一个 native build commit；只随重建归档而移动） |

### 客户端与嵌套 gitlink

| 路径 | 仓库 | 分支 | 策略 | 当前 pin |
|---|---|---|---|---|
| `clients/apple` | `Piggy-Cat-bit-shadow/sing-box-for-apple` | `main` | update | `322100096fbf` |
| `clients/android` | `Piggy-Cat-bit-shadow/sing-box-for-android` | `main` | update | `9816e0068c82` |
| `clients/desktop` | `Piggy-Cat-bit-shadow/sing-box-for-desktop` | `main` | update | `a658231fcd97` |
| `clients/desktop:dashboard` | `Piggy-Cat-bit-shadow/sing-box-dashboard` | `main` | report | `d9fca1b1f226` |

### 2026-11-13 窗口 03：客户端 pin 已消费

前表最初记录**整合分支** `work/integration-2026-11-13`（pin 提交 `427889cf24b`）上的 pin，现已并入 `testing`；
取自 `git ls-tree` 与 `release/source-lock.json`，并由
`release-freeze.py verify --lock release/source-lock.json --strict` 与 `check-libbox-abi.sh --pin-only` 双重核对。

四个值对应本窗口五条整合分支里需要改 pin 的三条（android 的整合分支是 fast-forward，
最终提交与源分支相同）：

| 客户端 | 源分支（中间值） | 整合分支（当前 pin） |
|---|---|---|
| Apple | `15a4ab6e` | `3221000`（main `45253d2a` + 选择/回读） |
| Android | `9816e006` | `9816e006`（fast-forward，未变） |
| Desktop | `a4d77faf` | `a658231`（+ unconfirmed 修复 + 嵌套 dashboard pin） |
| Dashboard（嵌套） | `8039ed0d` | `d9fca1b`（main `d828b130` + 选择账本） |

`scripts/ci/check-libbox-abi.sh` 的 `VERIFIED_APPLE_SHA` 随 gitlink 一起移到了 `3221000`；
`VERIFIED_ANDROID_SHA` 早就是 `9816e006`。这些提交都是**已推送**的（`git submodule
update --init` 从 GitHub 克隆成功即是证据），不是本地提交。

旧 `3032ca5` 快照仍使用旧客户端 pin；不要将其固定目标的结论套用到当前 `testing`。

### 与下面历史节的关系

v0.1.44（2026-11-08）及更早的节保留原样作为历史证据，其中记录的 pin 不是当前 pin。

## v0.1.44 固定消费（Released pins, 2026-11-08）

父仓 `v0.1.44^{commit}` = `3b6ec64f7145a2add99656d47caaa4f22a1cc478`。`git ls-tree` 与 `release/source-lock.json` 核对的客户端 gitlink 为 Apple `e3283104c984d60cdf2a0250b47b7fc446e71ba6`、Android `c7837107dc0126fb704fdf08cf203e10b30c8a22`、Desktop `41722b030ea481523290d932a1d81177f8c13f32`；`release-freeze.py verify` 通过。Apple 从上一固定值 `0c7b10be` 前移到 `e3283104`，主要改动是 iOS 隧道接管等待从服务生命周期锁内移出，并为新会话重置接管标志。父仓的 Apple ABI 已验证 SHA 与此 pin 一致，正式运行构建了 Libbox、iOS、macOS 和自签 IPA。上述是固定源码与 CI 构建证据，不是 iPhone/iPad 上的 NE route/reload 验证。Satelite APK 在独立仓库通过自己的 `coreCommit` 和 tag 发布，不由父仓 `clients/android` gitlink 或内核 AAR 发布自动完成。本版另行回读其客户端 `v0.1.44` tag（`22ba907d62c23f09272117134a04e3bc96962520`）与 [公开 Release](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.44)；双 ABI 签名构建见 [Release APK 42393794665](https://github.com/Piggy-Cat-bit-shadow/satelite-one/actions/runs/42393794665)。

## 2026-11-07 观察（Historical observed revisions）

Provider 专题目标与 v0.1.42 发布目标的客户端 gitlink 和 `release/source-lock.json` 相同。Apple pin 已在 v0.1.42 前移到 `0c7b10be05811cdd3f31a48a7cbe49f061852084`。Android、Desktop、嵌套 Dashboard 仍沿用下方记录的 pin。四个跟踪分支的远端头与这些 pin 相符。Cronet 的源码分支头与内核绑定包发布 pin 属于不同来源，不能直接替换。详见[专题刷新](../CALIBRATION-2026-11-07.md)。

## v0.1.39 已消费状态（Historical consumed revisions）

当前父仓 pin：Apple ab575dace8190a48a9d7cf666ef009f803e6ca62，Android c7837107dc0126fb704fdf08cf203e10b30c8a22，Desktop 41722b030ea481523290d932a1d81177f8c13f32；Dashboard 0da341722a8a0046fa5f5b602a19f9b4e1efccc8。sing-tun 为 8f65451175c0；Cronet root/libs 362e63b14ce2、all 7ce9c49b464a。
本次独立观察 Apple main、sing-tun dev 与其 pin 相同，读取重要固定源码；cronet-go 的 main/go 两分支分别是源码与发布树。完整观察值与限制见 [增量校准](../CALIBRATION-2026-11-05.md)。下表保留的是 2026-10-31 固定值，不是 v0.1.39 pin 表。
不要从历史十仓 behind=0 推断运行时已经测试，也不要从已归档构建镜像取新的发布版本。

## 范围与如何阅读修订（Scope and how to read the revisions）

客户端仓库和 fork 的 Go 依赖都属于内核知识库的维护范围。本文以父仓库
`0067b03e377fbfbe5ecc7ae01d0deaf9e1e10f28` 为基准；下表记录的是该版本固定的源码，
不能据此推断后续子仓库变更或发布产物的内容。

2026-10-31 检查时，Apple、Android、Desktop、Dashboard 和 uTLS 的 `main` 分支头与表中
各自的 pin 一致。子仓库可以独立更新，即使父仓库没有新提交，刷新时也要检查其分支变化。
发现和核对方法见 `REFRESH.md` §25A。

查看父仓库某个历史版本的客户端固定值，可运行
`git ls-tree <parent-sha> clients/apple clients/android clients/desktop`。Go 依赖的实际固定值
看 `replace`，不能只看 `require`；Dashboard 的 gitlink 位于 Desktop 仓库内，而非父仓库。

| 来源 | 在 `cb71cf80d72` 的先前 pin | 当前父/所有者 pin | 使用方式 |
|---|---|---|---|
| [Apple](https://github.com/Piggy-Cat-bit-shadow/sing-box-for-apple) | `3aedd7417488e33a69fe2d46dc34539780d76157` | `044e6d5447eb1285c950bd12cee10effab641f5a` | 父仓库中的客户端 gitlink；手动 Apple 构建会自行解析源码一次 |
| [Android](https://github.com/Piggy-Cat-bit-shadow/sing-box-for-android) | `9d15717a85c5d995f4179457b48213b5c73b511d` | `c7837107dc0126fb704fdf08cf203e10b30c8a22` | 父仓库中的客户端 gitlink；产品分支现为 `main` |
| [Desktop](https://github.com/Piggy-Cat-bit-shadow/sing-box-for-desktop) | `eb2dbf8ba7de0bb4f37e524dada0f30c38417282` | `6d4ccf8c5cc6dd0749cfee7822f8de45eab4f40b` | 父仓库中的客户端 gitlink |
| [Dashboard](https://github.com/Piggy-Cat-bit-shadow/sing-box-dashboard) | `d452c24` | `5e9271e516e437b001dbb51c4258441490b82318` | Desktop 中的嵌套 gitlink；据报告，父仓库没有对其做冻结重写 |
| [sing-tun](https://github.com/Piggy-Cat-bit-shadow/sing-tun) | `147ab164c5ae` | `8b9a380087059f759441c404e26061be218dfa64` | 根与测试的 Go replace 指令 |
| [uTLS](https://github.com/Piggy-Cat-bit-shadow/utls) | `1bcb8e4d74d2` | `b63a2e9a7b1eeba03cb7e2db2b92b5bb027894fc` | 根与测试的 Go replace 指令 |

其余依赖见 `release/dependencies.json` 和 `release/source-lock.json`，包括 `sing`、
`sing-quic`、`quic-go`、Cronet 根模块及聚合模块，以及 29 个受控原生模块。manifest 记录
期望使用的分支和策略，lock 记录实际固定版本；两者都不能单独证明产物包含哪些字节。
Go 模块不一定是 Git 子模块。发布检查详见 `ci-release.md` 与 `build-pruning-release.md`。

## Apple：热点 MTU、订阅 body 与构建来源（Apple: hotspot MTU, subscription body and build source）

在 `16cf87b4`，`Library/Network/ExtensionPlatformInterface.swift` 只在启用自动路由时设置
TUN MTU：请求值不大于零时使用 1500；启用 `includeAllNetworks` 后，大于 1500 的值会被
限制到 1500，以适应热点转发。设置生效后，客户端会记录一份摘要。这是源码观察，并非真实
设备上的热点测试结果。

`Library/Network/HTTPClient.swift`、`RemoteProfileFetcher.swift` 和
`ApplicationLibrary/Views/Profile/NewProfileViewModel.swift` 使用 `sing-box/1.15.0` 作为
订阅内容导入和更新请求的 User-Agent。应用的其他请求与配额兼容性探测使用各自的身份；
修改时应核对调用点，不要把所有 User-Agent 一并替换。

手动 Apple 工作流解析出的提交可能不同于父仓库 gitlink。输入优先级和单 macOS runner
模式见 `ci-release.md`。上面描述的是 `16cf87b4`；当前 Apple 固定版本是 `044e6d5`。
验证符号链接时需要检查 POSIX 检出及目标 blob 的原始字节；Windows 将链接检出为文本文件，
不能据此证明链接有效。本轮没有执行真实设备上的热点测试。

### Apple 上游集成已纳入父仓库（Apple upstream integration — now consumed）

截至 2026-10-29，Apple 上游集成已合并：产品 `main`、父仓库 gitlink 和
`VERIFIED_APPLE_SHA` 均为 `044e6d5447eb1285c950bd12cee10effab641f5a`，候选分支
`sync/upstream-2026-10-28` 已删除。macOS 客户端已在 arm64 macOS runner 上按该 Apple
提交编译通过（run 40776674407）。

该次集成的源码差异涉及 21 个路径。`CommandXPC.swift` 将端点注册交给 `UserServiceClient`，
并在需要时请求更新 Wi-Fi 状态；`UserServiceXPC.swift` 在锁内替换连接、使旧连接失效，
失效回调只清除与其对应的连接。端点发布代码改用 `systemExtensionMachServiceName`，旧端点
注册表被移除。其他改动包括分享扩展、Tailscale 对端视图、更新授权，以及移除上游组件中重复
的启动告警。平台条件以固定版本的源码为准。

两个集成提交修正了 `Tests/SubscriptionQuotaCaption/Sources/Caption/` 的符号链接目标路径，并移除了链接目标 blob 中意外出现的 CRLF 字节。Git 树模式为 `120000`。验证时应在支持 POSIX 符号链接的检出中检查原始 blob 大小和目标字节；Windows 上将链接作为文本文件处理，不能证明链接能够解析。本轮已检查源码 diff。
[Run 40776674407](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/40776674407) 用一个不同的
父 SHA 为该 Apple SHA 构建了 macOS 目标；[run 40819615363](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/40819615363)
在 v0.1.34 父 SHA 上构建了 iOS 与 Libbox，macOS 则被跳过。两者都不证明设备行为。

## Android：服务顺序、配置应用与源码收敛（Android: service ordering, profile application and source convergence）

比较 `9d15717a..c7837107` 的源码树可见 43 个文件发生变化，其中包含合并的开发历史；
不能仅凭提交祖先关系判断作者身份。

`app/src/main/java/io/nekohasekai/sfa/bg/BoxService.kt` 在启动时重建服务模式，等待
`Application.application.setupLibbox()` 完成后再启动命令服务器，并丢弃未完成的电源报告
草稿，不把它转成正式报告。

`compose/screen/dashboard/DashboardViewModel.kt` 的 `applySelectedProfile` 在服务模式
未变时重新加载配置；模式变化时则停止服务，在有限轮次内等待 stopped 状态，再请求启动。
当前选中的远程配置发生变化时，也走这条路径。订阅内容请求使用
`HTTPClient.SUBSCRIPTION_USER_AGENT`（`sing-box/1.15.0`），不改变应用其他请求的身份。

固定版本中的 `version.properties` 记录 747 / `1.15.0-alpha.13` / `go1.26.10`；它们是
客户端元数据，不是父仓库的发布版本。该范围还包含自动重定向、应用列表和网络处理的变化，
修改相关路径时应查阅源码。本地只完成了 ABI pin 检查，没有构建 Android 应用或运行设备测试。

## Desktop 与嵌套的 Dashboard（Desktop and nested Dashboard）

Desktop `eb2dbf8..6d4ccf8` 修改了 `src/main/profiles.ts`、`src/shared/subscription.ts`、
订阅抓取测试和 `dashboard` gitlink。`remoteProfileRequest` 对订阅内容请求使用固定的
`sing-box/1.15.0` User-Agent；应用其他请求和配额探测仍使用各自的身份。

GitHub 对 Dashboard `d452c24..5e9271e` 的比较只列出了 `.github/workflows/ci.yml` 与
`.github/workflows/deploy.yml`，因此这次改动涉及部署工作流，不涉及内嵌 Web UI 的源码。
依赖更新顺序是 Dashboard → Desktop → 父仓库：父仓库的 lock 文件无法直接修改 Desktop 内部
的 gitlink。本地没有 Desktop 检出，本次依据远程比较和补丁核对，未执行 Electron 构建或测试。

## sing-tun 路由端口与 uTLS（sing-tun routed port and uTLS）

在 `8b9a3800`，sing-tun 的 `stack_go.go` 实现了 `RoutedPort`：读取配置的首个 IPv4/IPv6
地址，挂接或移除 dispatcher 的返回路径，并将数据包送入运行中的 Go 栈。`stack_go_engine.go`
在处理 loopback hairpin 之后、进入 UDP socket 路径之前调用 `ReturnParsed`。

该 fork 将上游的 routed port 能力接入已有返回机制，没有另建一套返回路径；回归测试见
`flow_dispatch_routed_port_test.go`，父仓库的 `JudgeHostFlow` 边界见 `masque-connectip.md`。
父仓库的 adapter 单元测试不能证明真实设备上的数据包送达，也不能覆盖子仓库协议栈的所有
并发时序。

uTLS `1bcb8e4d..b63a2e9a` 合入了 QUIC 握手构建错误的清理修复；启用 ECH 时，early-data
transcript 改为使用内层 ClientHello 的哈希；ECH ALPN 压缩只用于标准 ClientHello 顺序
（`outerExts == nil`）。子仓库中的回归测试是 `u_quic_build_error_test.go` 和
`u_ech_alpn_test.go`。本轮检查了源码 diff，没有重跑子仓库测试；这些证据不能证明与所有
服务器或平台都兼容。

## 证据与下次刷新（Evidence and next refresh）

本轮从父仓库已提交的源码树读取 gitlink，没有把较旧的本地 Apple/Android 检出当作固定版本；
抓取子仓库对象时也没有改动这些工作树。Desktop、Dashboard、sing-tun 和 uTLS 的对比使用了
GitHub API。

下次刷新时，应分别比较上次记录的 pin 和子仓库分支头。尚未被父仓库引用的改动要单独标注；
不能仅因为子仓库分支前进就推进父仓库基线。上一轮记录的平台和 ABI 限制仍然适用。一次检出、
`SKIPPED` 扫描、提交信息或历史测试报告，都不能当作当前构建或设备测试通过的证据。
