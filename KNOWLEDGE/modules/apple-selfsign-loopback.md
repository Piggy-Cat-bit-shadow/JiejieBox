# Apple 自签、命令通道与本地回环（Apple self-signing, command channel and loopback）

## v0.1.70 Apple 客户端（`b6781677`）

自签与 TestFlight 的报告开关沿用上一版。Apple Libbox 启用默认堆采样，客户端后台暂停本地状态订阅。见[采样与诊断机制](power-report-diagnostics-0170.md)和[本版交付](../releases/v0.1.70.md)。

## 2026-12-26 v0.1.69 正式发布：Power Report 默认开启与隔离残稿（pin `e16ed4e`）

Apple `e16ed4ed5a48959af049e1724661a5d66a0bb896` 是正式 v0.1.69 的发布 pin。`Library/Shared/DiagnosticDefaults.swift` 在 `TESTFLIGHT` 或 `SELFSIGN` 编译的 iPhone 分发中把 Power Report 默认设为 true，使首次启动即可能落盘；普通/App Store/Debug 仍默认 false，已存的显式 false 或 true 保持优先，OOMKiller/Recorder 开关是另一项。[Power Report 专题](power-report-diagnostics-0169.md) 记录同 pin 的预览保头尾、隔离草稿列表/导出、Power-only 状态副本、PacketFlow 旧代围栏和按有效预算低水位停止读取。v0.1.69 Release 的 Apple libbox 与 `jiejie-ios-selfsign-unsigned-0.1.69.ipa` 已公开且资产回读通过；最终 M 的 Apple CI `51869910018` 与正式 release `51873321192` 在真实 macOS runner 上以 Xcode 成功完成 Libbox、iOS 与 unsigned selfsign 编译/打包（发布前本地只有 host/Swift shim 与静态证据），仍无真机行为结果。正式 iOS TestFlight 已上传（build 202612260920，Apple transport 接受），`asc.state=not-checked`，ASC 处理/测试组未读回，macOS TF 未执行。[子仓库消费](child-repositories.md)。

## 2026-12-16 发布后：iPhone 自签配置导入与 Hako UI 审计修复（Apple pin `7931887`）

Apple `main@7931887adec1e801a60a683a81c2e164f1cdf874`（父仓当前消费 pin）在
`b341b088` 之上包含修复、复审修复和任务范围知识更新。**源码目标**：`2285d4f`
（`fix(ios): use copy-mode picker for profile import`）、`05a423d`（`fix(ios-hako): restore dropped UI wiring`）、
`cf9453d`（`fix(ios-hako): repair audited UI state and action wiring`）、`4a7dc8e`
（`fix(ios-hako): isolate group actions and clean staged imports`）、`72bf368`
（`fix(ios-hako): restore confirmed expansion and defer staged cleanup during save`）、`9ed67b2`
（`fix(ios-hako): gate create during staging and defer replaced-file cleanup`）；
`422af46`/`1ed649e`/`13fd0dc`/`7931887` 只更新 Apple `KNOWLEDGE/` 的任务范围证据索引与复审订正，不改变运行行为。

- **iPhone 自签配置文件导入（`2285d4f`）。** 用户报告自签安装后在文件选择器点选文件无可见响应。
  源码显示 Hako 两个配置入口曾使用 SwiftUI `.fileImporter`，其底层
  `UIDocumentPickerViewController` 以 `asCopy: false` 打开原文件；**与用户报告吻合、尚待真机验证的假设**
  是自签重签包无法完成该打开原文件选择/回调（本机无 iPhone，不能把该机制写成已证事实）。
  已实施修复改为 `UIDocumentPickerViewController(... asCopy: true)`
  （`ApplicationLibrary/Views/Abstract/CopyDocumentPicker.swift`），单选、显式 delegate、取消不报错
  并可重新打开。JSON 选中后先复制到 App 自有 `tmp/ProfileImports/<UUID>/<原文件名>` 的沙盒副本
  （`Library/Shared/ImportedFileStaging.swift`）再交给编辑器；BPF 通过 `readDataWithRequiredAccess`
  读取。`Library/Shared/URL+SecurityScopedAccess.swift` 对 App 自有容器/tmp/App Group 直接读取，
  对外部 URL 保留所需 security-scoped access 与平衡的 stop；`NewProfileViewModel` 读取后仍先
  `checkConfig` 再写入，失败提示且不留下半成品；手动新建选完 JSON 后退出编辑器，或异步暂存
  在退出后才完成，都会清理对应暂存副本（`HakoNewProfileView`，`4a7dc8e`）。**边界**：未改文档类型注册、
  `LSSupportsOpeningDocumentsInPlace`、Share Extension、签名权限、Bundle ID 或 App Group；
  iPad/macOS 的 `NewProfileView`/`NewProfileMenuView` 仍使用原有 `.fileImporter`，扫码、订阅、
  远程配置和手动输入保持。
- **修复后的 Hako UI 接线（`05a423d`）。** 恢复 `HakoConnectionListView` 的
  `ConnectionDataModel.observe()` `.task`，连接页不再永久显示加载；`HakoPhoneRootView` 记录并注入
  `pendingSettingsPage`，Client Settings 的 Manage Servers 能进入 Remote Control。
- **全面 Hako UI 审计修复（`cf9453d`）。** 六个只读审计覆盖后修复：远程配置导入的确认 sheet、
  Remote Control 模式的 Home 分支、iOS 15–25 配置中心添加/批量更新、Home Cards 关闭后刷新、
  系统代理卡片门禁与冷启动重载、Logs To File 导出和搜索清除、终端加载/空会话/主题、Ghostty
  “Always Show Symbol Bar”、Taildrop 单弹窗与失败队列、On Demand 规则移动/删除/校验、Activity 与
  Proxies 断连清空和乐观状态回滚、搜索状态与测速引用计数、Hang 报告标识、只读 USB/IP 页脚等。
  共享层修改（Taildrop、GroupListViewModel、ConnectionListViewModel、SelectionOrdering、
  ExtensionEnvironments）已在 Apple 审计 reviewed list 记录原因；没有把 Hako 符号带入 iPad/macOS 页面。
- **Codex 复审修复（`4a7dc8e`）。** 测速状态改为按连接代次隔离（旧任务迟到完成不能清掉重连后新测速），
  展开请求按操作身份判断失败归属（快速展开/折叠/展开时旧失败不能清掉第三次操作），并补
  `GroupActionStateTests` 到 macOS CI 运行的 HakoSubscriptionUsage CoreTests；暂存副本增加退出/迟到清理。
  **兼容说明**：共享 `GroupListViewModel`/`ConnectionListViewModel`/`SelectionOrdering`/
  `ExtensionEnvironments`/`TaildropView` 的运行时行为变化影响共享组件消费者（含 iPad/macOS 使用处），
  但不改 JSON 字段/默认值、ABI 或持久化格式，旧配置兼容。
- **第二轮 Codex 复审修复（`72bf368`）。** 最新展开请求失败时恢复服务端最后确认值（双失败
  「展开→折叠均失败」回到确认状态），流快照更新确认值并保留不同待处理操作覆盖；保存进行中退出编辑页时
  清理任务等待 `viewModel.isSaving` 变为 false，避免删除与保存的异步读取争用同一 JSON 副本；
  Hako 门禁扩到 25 个负例，`GroupActionStateTests` 共 5 项。
- **第三轮 Codex 复审修复（`9ed67b2`）。** 换选文件暂存期间禁用「创建」，保存进行中换选完成时旧副本
  延迟到保存结束后清理，新增宿主 staging 反例「保存已取得 A、换选 B 随后完成」（7 checks）；Hako 门禁
  扩到 15 项/27 个负例。
- **证据与边界。** Apple 证据索引见其任务范围知识更新及本专项台账：profile-import 门禁 6 项 PASS、
  负例 6 项；activity 门禁与负例 3 项；Hako UI repair 门禁 15 项 PASS、负例 27 项；selected
  `audit_apple_ui_boundary.py` 检查和 Hako iOS/macOS parse `56/0/0` 通过；Host Swift 6.3.3 的
  `test_imported_file_staging.swift` PASS 7；新增 `GroupActionStateTests` 覆盖测速旧代次、
  展开操作身份、双失败确认回退与流快照覆盖/确认。
  **尚不是真机或真机编译证据**：本机无 iPhone/iPad/Apple 工具链，真机重签安装、Files/iCloud 提供方回调、
  系统“文件”打开 BPF、保存后重启加载仍为 `NEEDS_DEVICE`/`IOS-FI-01`/`IOS-FI-04`；CI 编译结果与产物
  以本专项台账记录为准（不以静态门禁代替）。

## 0.1.45 客户端消费定位（固定源码 3032ca5）

当前父仓 `git ls-tree HEAD clients/apple` 为 `9330d9018c95231ac9b5d8abb6244dcc33c95830`；窗口 03 的更新候选 `15a4ab6e` 属于另一分支，不能在未合并时写作当前 pin。内核的新配置/请求合同要另核 App 与 NE 的实际调用及 ABI 常量；本文下方 v0.1.44 设备边界是历史固定消费记录，不自动证明 0.1.45 真机。


## v0.1.44 发布增量（Released delta, 2026-11-08）

父仓 `3b6ec64f7145a2add99656d47caaa4f22a1cc478` 固定 Apple `e3283104c984d60cdf2a0250b47b7fc446e71ba6`、sing-tun `8f65451175c085a055a552898758f8594f988239`。内核 `8c1e804ea` 在 TUN 边界对配置中的 IPv4-mapped 回环地址执行 `Unmap` 后按真实地址族拆分，避免开关关闭时原样保留的 `::ffff:10.7.0.1` 被误放进 IPv6 列表；`protocol/tun/loopback_family_test.go` 和 `experimental/libbox/tun_loopback_config_test.go` 覆盖有效选项与 Libbox getter。Apple `e3283104` 将等待 `setTunnelNetworkSettings` 的最多三秒移出 `serviceLifecycleLock`，新启动重置成功标志，停止或后续启动通过 generation 使旧等待失效；reload 保留当前 TUN，不重复检查。正式 [Kernel release 42391992312](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/42391992312) 的 Libbox、iOS、macOS 和自签 IPA 构建成功。以上为源码、测试与 CI 构建证据，不是真机 NE route/reload、SideStore 或签名后运行证明。

## 范围与修订（Scope and revisions）

以下原始专题的源码目标为父仓 `v0.1.39` / `fc7e400243d46a451b2dffbe68cb5a3147c66289`；Apple gitlink `ab575dace8190a48a9d7cf666ef009f803e6ca62`；sing-tun pin `8f65451175c085a055a552898758f8594f988239`。2026-11-05 独立观察的 Apple `main` 和 sing-tun `dev` 与当时 pin 相同；观察值不是永久的分支承诺。Android、Desktop 与嵌套 dashboard 不因该次功能发生移动。当前发布消费值见上方 v0.1.44 增量。

## 三条不同契约（Three distinct contracts）

1. **签名与共享容器**：Info.plist 的 App Group 是声明，实际签名和 provisioning profile 是授权。`FilePath.swift` 发现候选并用系统容器 API 确认访问；无共享容器时的私有目录退化只能保证相关进程自己的存储，不会自动产生跨进程 IPC。
2. **命令 socket**：`resolveCommandSocketPathIn` 由服务端与客户端共同使用，基于真实目录预算选路径。Darwin `sun_path` 104 字节，路径最多 103 字节；候选包括 base、系统临时目录与其父目录、调用方 temp 与其父目录。文件名按剩余空间缩短，不能假设调用者传入的 temp 就是系统 TMPDIR。
3. **本地回环**：客户端开关经 start options 到 `daemon.OverrideOptions.LoopbackAddress`，内存中合并至第一个 TUN；同一列表向 libbox getters 与 NE host route 输出。TUN 反射和路由两端缺一不可。

## 当前回环行为（Current loopback behaviour）

入口为“更多 → 连接行为 → 配置覆盖 → 本地签名回环”，英文 `Local Signing Loopback`；默认 false，注入 `10.7.0.1`。iPad 设置布局不同，使用相同 preference。关闭时无新增覆盖，用户自己的回环地址不被删除；开关不改订阅文件。

`daemon.applyTUNOverrides` 只处理首个 TUN；开关打开时 `mergeLoopbackAddresses` 对“用户地址 + 注入地址”做 Unmap/WithZone、去重并保留顺序。开关关闭时该 merge 保持配置原样（包括用户写下的 IPv4-mapped 拼写），家庭拆分在 TUN 边界完成：`protocol/tun.SplitLoopbackAddresses` 先 Unmap/去 zone，再按 `Is4` 分到 IPv4/IPv6 有效列表。这样 `::ffff:10.7.0.1` 不会进入 IPv6 列表，libbox getter 也不会把 IPv4 字符串交给 Apple 的 IPv6 路由构建器；sing-tun 的 `isLoopbackDestination` 同样先 Unmap 目的地，因此有效列表与匹配谓词使用同一族。普通 IPv4/IPv6、用户原有顺序保持不变。Apple `ExtensionProvider.localSigningLoopbackAddress` 是客户端常量；`#if os(iOS)` 限制注入和 NE 路由，macOS 不因同一平台接口被额外加入路由。

数据面由 sing-tun 默认 `go` 栈的 hairpin 处理 TCP/UDP/ICMPv4/v6。**其他显式栈没有完整的同等反射**，主仓 `loopbackStackWarning` 给出 iOS 警告。地址交换保持相关校验和性质，不需要盲目新增 checksum 改写；邻接地址不应被捕获。

## 来源与重要演进（Provenance and evolution）

| 变更 | 来源 / 提交 | 需要记住的原因 |
| --- | --- | --- |
| 回环覆盖与桥接口 | `3aef9b341`，Apple feature + sing-tun | `CORE-CLIENT-COORDINATED`：UI、ABI、NE route、数据面需要同时到位 |
| 地址规范化与 iOS 路由隔离 | `4730e819b`，sing-tun `2bc6adb`，Apple `36f36e7` | 不能只在配置端 Unmap；也不能给 macOS 偷加路由 |
| 无共享容器启动容错 | Apple 自签系列；父仓 `67926c70b` 等 | 没有 `.ips` 时初始闪退根因属于高置信分析，不是崩溃栈证明 |
| 深路径 socket 三轮修复 | `1f8cbba58`、`a840a016f`、`62a78be5a` | 从换目录改为按真实字节预算选择；系统临时目录必须始终候选 |
| Apple 最终集成与授权组发现 | 父仓 `ff72ea120`、`d05cffe8b`、`90246a280` | 实验分支不再是产品来源；最终 pin 包含 upstream、自签和回环 |

参考 Hako 的行为与测试目标是研究来源，不能把它的全部栈覆盖或源码贡献直接当成本项目实现。本 fork 默认 go hairpin 是已有机制上的扩展。

## 构建、发布与证据（Build, release and evidence）

`client-apple.yml` 提供同提交 Libbox，消费者先验证版本、父 SHA 与库 hash；自签工作流名仍有 `experiment`，但正式 `release.yml` 已消费其完整 IPA 作为公开资产。不能仅凭工作流名字判断产品是否正式发布。

v0.1.39 API 核对：公开、非 prerelease，包含 `jiejie-ios-selfsign-unsigned-0.1.39.ipa`。macOS GUI 可以构建，**DMG 没有进入该版 8 项正式附件**。TestFlight 是独立签名／上传入口。

本次重新读取固定 Apple 源码中的 `FilePath.swift`、`ExtensionProvider.swift`、`HakoProfileOverrideView.swift`，以及固定 sing-tun 的 loopback 测试；证据是 `VERIFIED_SOURCE`。用户真机反馈限定在 [既有调查报告](../reports/ios-selfsign-compat-2026-11-04.md)，不能推广成任意工具都能自签成功。

复查：

```sh
go test ./daemon -run Loopback -count=1
go test ./experimental/libbox -run 'Loopback|DeviceLayout|TemporaryDirectory|Bindable|FallbackName' -count=1
go test ./protocol/tun -run Loopback -count=1
# Darwin：实际 socket bind 测试；Windows 不能替代
go test ./experimental/libbox -run 'TestDarwin' -count=1 -v
```

## AI 注意事项与设备边界（AI cautions and device boundary）

- 不用缩短后的硬编码目录替代平台预算；目录长度按字节，测试注入真实 TMPDIR，不通过测试机目录形状猜设备行为。
- 不把 `containerURL != nil` 之外的 plist 字符串当权限；主应用与扩展要实际访问同一容器。
- 不把界面能打开、VPN 图标亮起或网站可访问分别当作 IPC、TUN 或代理出口已验证。
- 不在普通内存 trim 或平台 snapshot 回调中注入额外路由策略；回环是显式运行时覆盖。
- SideStore 刷新全流程、iPad UI、真实 NE route/reload 与不同签名方式需要分别设备验收。

用户指南：[自签与回环](../../docs/IOS-SELFSIGN-AND-LOOPBACK.md)。早期实现报告中的“未合并／未发布”已被 v0.1.39 的固定源码与公开附件取代，仅保留其写作时语境。
