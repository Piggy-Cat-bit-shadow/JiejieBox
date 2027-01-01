# iOS/macOS 平台进程能力误报与同步 Go→Swift 回调临时对象滞留

**日期**：2027-01-01  
**适用范围**：JiejieBox v0.1.72 iOS/macOS 专项修复（本报告形成于候选阶段，现已进入[正式版本](../releases/v0.1.72.md)）；Windows 主机及 macOS runner 验证仍按本报告的限定范围。
**数据边界**：本文只给脱敏计数、字节、斜率、commit/pin 和可复现入口。原始 R1/R2/R3 压缩包、网络配置、节点信息、完整 trace/dSYM、设备与签名标识不进入仓库。

## 摘要

R3 的 iPhone 低干扰调查把慢增长拆成两个可分别处理的问题：

1. **无可用进程归属数据源的平台仍被当作支持**。普通非越狱 iOS 的 Extension 没有 `findConnectionOwner` 实现，但生成的 libbox 包装层仍声称支持；带远程 rule-set 进程条件的规则因此持续走到 Swift 抛 `Not implemented`，形成稳定错误循环。普通 macOS App Extension 也落到同一个抛出分支；有真实 RootHelper 实现的 macOS System Extension 必须保留。NeighborResolver 还存在 wrapper 返回成功、Swift 侧实际空操作的独立虚假成功。
2. **同步 Go→Swift `_dispatch` 的临时对象没有在调用边界排空**。即使平台支持真实存在，普通错误/NSError 的桥接对象也不应在回调线程上滞留。R3 定位到四类反复出现的 Foundation/Swift bridging 对象和 `_Input.fail` 的错误文本转换；官方 `sing-ffi` 已在 `v0.1.0-beta.8` 将两份同步模板的整个调用体包入局部 `autoreleasepool`。

能力修复与生命周期修复相互独立验证：能力修复能消除普通 iOS 上这一条无效调用，却不能用“调用数归零”证明错误生命周期已修好；FFI 修复保留原 NSError 触发、Go 返回错误/字节和 callback 释放语义，不通过改常量文本隐藏问题。

## R1、R2、R3：哪些数据能说明什么

- **R1 是启动期扩容**，不是慢性增长本身。初始内存上升必须与后来的平台期斜率分开；不能把 Go 正常启动扩容当作 native leak，也不能用 Go 累计 `alloc_space` 代替 native 在用字节。
- **R2 是约 46.167 分钟的低干扰平台期样本**。它同时记录 Darwin/malloc、Go runtime 与流量负载；反算约 **215.044 个错误周期/分钟**。R3 高负载约 **767.337 周期/分钟**，是 R2 的约 **3.568 倍**，所以不能直接比较两轮裸总量，应按周期/查询归一。
- R2 按周期与每次对象字节预测的增长约 **3.33272 MiB**，同口径实测 malloc `size_in_use` 增长 **3.493194 MiB**，量级一致度约 **95.4%**。这说明用 R3 的对象归因解释 R2 慢增长是站得住的，但不能声称 100% 的 RSS 都由这四个类型构成。
- **R3 是 288.374 秒的 Allocations 调用树追踪**。新增且仍存活 **14,862 行 / 1,362,016 B**；其中主错误路径 **14,764 行 / 1,347,328 B**，占新增存活字节 **98.92%**。旧存活侧为 19,637 行 / 2,217,056 B；总计 34,499 行 / 3,579,072 B。
- 主路径中每周期反复出现的四类对象各有 **3,688** 条计数（`StringStorage` 另有 2 个不同大小，类合计 3,690 / 177,408 B）：
  - `_DictionaryStorage<String, Any>`：3,688 × 192 = 708,096 B；
  - `Swift.__BridgingHashBuffer`：3,688 × 64 = 236,032 B；
  - `Swift.__StringStorage`：3,688 × 48 = 177,024 B；
  - `_SwiftDeferredNSDictionary<String, Any>`：3,688 × 48 = 177,024 B。
  四类合计 14,754 行 / 1,298,560 B，约 **352.104 B/周期**；余下含 12 个 4 KiB 池页等。调用树在 `runtime.asmcgocall` 下经过生成的 `_dispatch`、`findConnectionOwner` 抛错和 `_Input.fail`；9 条回调线程有累积。
- R3 Instruments 追踪模式自身带来显著匿名缓冲峰值（停止追踪后回落约 18.2 MiB），所以长期判断仍用低干扰 ledger；不能把 Instrument 临时 footprint 当产品泄漏，也不能因为工具开销大就否认 malloc 在用与对象栈的一致指纹。

R3 旧失败侧直接复用原始归档，本次没有为“再等一次旧版慢增长”而重跑旧设备。脱敏后的复算见仓库同级调查证据索引；原始资料不公开。

## CAP：能力声明必须反映真实数据源

### 触发条件与证据

R3 配置的 13 条静态规则本身没有进程键、没有 `find_process`，DNS 也未见进程条件；但它使用 5 个远程 binary rule-set，`route.rules` 中有 6 个 rule-set 引用。远程文档可在运行时携带 `process_name`/`process_path` 等条件，因此 Router 必须把 rule-set 引用按进程路径需求保守处理。只检查静态“明显没有 process 规则”会漏掉这种运行时来源。

原路径为：Router 的 `NeedFindProcess` 决策 → libbox 生成的 `PlatformInterface` 包装 → Apple `ExtensionPlatformInterface.findConnectionOwner` 在普通 App Extension 抛 `NSError("Not implemented")`。这不是核心规则写错，而是平台声明了一个实际不存在的实现；每次 flow 都无法成功，产生可重复错误与对象创建。

### 最小能力合同

- 增加可选 `adapter.PlatformProcessSearchCapability` 三态：`Platform`、`NativeFallback`、`Unsupported`，由平台显式声明连接归属与邻居查询各自可用的来源。未声明该可选接口的旧 embedder/旧绑定默认 `Platform`，保持历史行为，不强迫所有平台实现新方法。
- `CommandServer.SetPlatformProcessSearchCapability(ownerMode, neighborMode int32)` 为 additive API，另有三个 `int32` 能力常量。绑定客户端必须在新建 server 后、首次 start/apply 前声明；每个新 server 重新声明，reload 保留声明。旧客户端不调用 setter 时行为不变。
- 接收端按**完整 int32**验证模式值后才收窄到内部枚举；257、258、-255、-254 等非法值不能经 uint8 截断成合法的 `NativeFallback`/`Unsupported`，未知值维持保守的历史 `Platform` 语义。
- Router.Start 在安装 searcher/resolver 前消费声明：普通非越狱 iOS/tvOS 为 `Unsupported`，不安装平台 finder、不构造 Darwin native fallback；普通 macOS App Extension 的 owner 为 `NativeFallback`（Darwin native searcher 存在，但沙盒实际可用性仍需宿主证据）；有真实 RootHelper 的 macOS System Extension、越狱 iOS 的 platform owner 能力保留；Android 与未声明旧客户端默认 `Platform`。普通 macOS 的邻居 native resolver 为 `NativeFallback`；非 SystemExtension 的 Swift `startNeighborMonitor` 空实现不再被宣称成功。
- 进程规则语义仍是“缺失事实不能证明规则不适用”。未支持的本地流若确实走到进程需求，缺失的进程事实必须使 native bypass fail-closed，不能因为能力关闭就误以为没有规则。反过来，没有进程需求的普通本地 bypass 要保留。

### 修复过程中发现并关闭的边界

初版只在 Start 时按 `NeedFindProcess` 粘滞记录“不支持”，独立复核证明这有两个问题：Start 后远程 rule-set metadata 更新可让新进程条件在回调更新 level 前被规则走到，此时 live need 仍 false，guard 误给 bypass；已取得 truth 的 in-flight flow 在移除规则、live need 下降后也会翻成 proven。最终实现把 `reached` 进程事实固化进每流不可变 truth：本地流实际到达的进程需求若缺少 `ProcessInfo`，直接标记对应 unknown 字段；实时 `NeedFindProcess` 只保留给“未到达进程规则”的全局保守门。普通零进程规则 bypass、支持平台与旧 legacy 行为仍通过回归。没有把能力值当权限授予、没有按全局错误做负缓存，也没有扩大到通用 FFI/平台框架重构。

### 同族审计

| 入口/能力 | 结论 | 处理 |
| --- | --- | --- |
| 普通 iOS/tvOS `findConnectionOwner` | 已确认不可用却声明支持 | `Unsupported`，不安装平台/native searcher |
| 普通 macOS App Extension connection owner | 源码确认落同一 `Not implemented` 抛错路径 | 声明 `NativeFallback`，保留 macOS native searcher；真实沙盒需宿主测试 |
| macOS System Extension / 越狱 iOS owner | 有实际平台实现 | 保留 `Platform` |
| NeighborResolver Apple 普通模式 | wrapper 无条件 true，Swift 非 SystemExtension 空成功 | 显式 `Unsupported`/`NativeFallback`，补 Start/Close 与防绕过回归 |
| native neighbor fallback | 合法 Darwin 来源 | 保留，并断言随 scope 关闭 |
| NetworkInterfaces / WiFi / Notification | 真实实现或正常空值/暂态 | 排除，不把暂时空结果永久标 unsupported |
| Shell / Bridge / AutoRedirect | Swift 端已有明确 false/条件 true 的正确 guarded 负控 | 排除，不扩大协议/shell 审计 |

## FFI：同步回调边界的 autoreleasepool

### 已确认与验证边界

已确认的是生成器两份同步 `_dispatch` 模板没有显式局部 autoreleasepool，R3 真实错误路径在追踪停止时仍有上述 bridging 对象；R3 调用栈把抛错、`response.fail`、`localizedDescription` 和返回缓冲复制串在同一路径。不能仅凭“少一个 pool”就宣称它必然是唯一持有者，因此修复保留原 NSError 触发，检查对象释放与内存趋势，而不是把 `localizedDescription` 改成常量。

官方 `SagerNet/sing-ffi` 在精确 tag `v0.1.0-beta.8`（commit `e06048cbc71d865d811db1454bdba4ffa9aecb69`，tree `5f2dac8a49812c93db937f870ab9044e020b2d89`）已有提交“Fix autoreleased object accumulation in Swift callbacks”。它只改 `internal/bind/swift_reference.go`：两份模板的整个同步 `_dispatch` body 包入局部 `autoreleasepool`，覆盖方法 -1/-2 控制调用、callback invoke、`catch` 的 `response.fail(error)` 与错误文本序列化，以及返回字节向 `C.malloc` 缓冲的完整复制；pool 退出前结果已有独立 C 所有权的缓冲区。无 `await` 跨池，异步任务体未改；公开签名、C header、Go/Kotlin/C#/JNI 生成结果语义保留。官方 beta.8 的生成器源码与主线修复提交 `d98c46bf2567…` 相同，beta.8 与主线树只在 README 有差异，所以无需新建用户维护 fork；本地基于 beta.7 的 `18a64e78…` 最小候选保留作对照/后备证据。

### 消费与 pin

- JiejieBox `go.mod`/`go.sum` 将工具与间接依赖从 beta.7 升到官方 `v0.1.0-beta.8`，模块 sum `h1:bN/TDh7gG0dGpPyV4qVhSKGEkHY+gYvYNSnVFHjAxgk=`，GoModSum 保持 `h1:VBhmK+uGF8gCrDmiBNoyfKcP3GmRuXTOFsl8Coxumxk=`；只改三条版本/sum行，不新增依赖。
- `cmd/internal/build_libbox` 仍从 module `tool` 构建并运行锁定的 `sing-ffi`；构建出的 SwiftPM Libbox 才进入 Xcode/Apple consumer，不手改生成 `Bindings.swift`。beta.8 同时带来 target-specific bindings 变更（Apple target 条件、Android 按绑定差异分 AAR、cache stamp、per-dist overlay 等），所以它不是“只多一个 pool”的零风险补丁，必须由精确候选的 macOS/Android consumer CI 验证；若出现不能合理消费的变化，才回到 beta.7 最小 backport fork 路线。
- 独立生成验证中，beta.7→本地最小候选只改变 4 份 Swift `Bindings.swift`（Catalog macOS/iOS/iOS-simulator 与 DispatchProbe），其他 Header/Go/Kotlin/JNI/C# 文件字节相同；在官方 beta.8 上重新生成的单目标 Swift 与候选逐字节相同。官方模块本身没有 autoreleasepool 回归测试，本地候选测试用于判别，不冒充官方已发布测试。

## 消费接线与发布身份

Apple 客户端的 `ExtensionProvider.startTunnel` 在 `newCommandServer` 后、首次 `startTunnel0()` 前调用 setter，声明 source mode。CAP 接线 commit 为 Apple `8768ef0a…`；随后集成发现它插在 `newCommandServer` 与既有 PacketFlow 内存 overlay 的连续锚点之间，`apply-apple-packet-flow-memory-overlay.py` 会拒绝。Apple `7240742f…` 仅把同一声明块移动到 `tunFailureReporter` 注册之后（仍在首 start 前），没有修改 anchor 或改变语义；最终 Apple 候选 `4b5800e6…` 在其上只修正一个既有的 Swift 源码字符串断言，未改生产行为。完整 `prepare-apple-client.sh` 已验证 compatibility、packet-flow adapter、branding、links、updater、entitlements、App Group 全部通过且 HEAD 不变。生成的 `setPlatformProcessSearchCapability` 采用 Int32 参数与三个能力常量，macOS System Extension 的 platform 分支仍保留；Android/旧绑定默认兼容语义不变。

父仓集成候选 **`eb06b31613c0e4fb765f295461dc1f1872b4e030`**（tree `b0e1a072…`）保留 CAP 修复、官方 beta.8 pin、Apple gitlink `4b5800e6…`、知识文档及 BR-01 维护线元数据，并从一次生成结果消费 Apple 候选；后续 `418af8c7ea…` 仅修正/加强 Darwin 探针的峰检测与密集采样判别（dense 实验 run `53051362287`），`02c8dbc24b…` 记录判别和失败历史。Codex 首次正式审核发现的 CAP rule-set fast path 兼容性阻断由 **`52470150a126539099aa8b983323711a57fd2331`**（tree `b7d4f4dbe018287f5ecf5f5ed762fa1988925225`，parent `02c8dbc24b…`）修正并补生产回归/诊断预览一致性；该提交及其文档后续提交供精确复审和最终 CI。客户端 lock/ABI allowlist、`pin-runs.json` 的 ahead 观察与 gitlink 按实际候选同步；精确最终发布身份仍以仓库 `release/source-lock.json`、最终安全审核批准和公开 tag/资产/TestFlight receipt 为准，本报告不把自己写成已经发布的 v0.1.72。

## 验证、反例与剩余边界

已做的可复现验证包括：

- **CAP rule-set fast path 复核整改（Codex 首次正式审核唯一阻断）**：首次正式审核确认 Apple 能力声明/官方 beta.8/Darwin dense/最终 CI/pin coverage PASS，但发现只含 IP CIDR 的普通 rule-set 被错误当成 flow 已要求进程路径，从而错拒 native bypass。修复区分“预估查询需求”和“实际规则快照需求”：`upfrontProcessNeed` 只记录显式 `find_process`，静态规则需求只含直接 process 字段；Local/Remote 在同一读锁内复制 `rules+metadata`，RuleSetItem 对实际求值的快照把 path/package 需求记入 flow-local 的 sticky 状态，Router 每轮匹配后无论匹配与否都累计实际观察到的需求。诊断与预览也在求值后消费同一观察值：缺失进程事实时 continue/action 前报 Unknown，CIDR-only 快照不再因静态引用保守地误报 Unknown。新增真实 `RemoteRuleSet` 刷新/回调顺序的 `NewRouter → Initialize → Start → PreMatch` 回归：CIDR-only 恢复 bypass、更新加入进程条件在发布窗与稳态均拒绝、移除后新流恢复而并发旧流仍保持未证明；另有诊断/预览一致性与真实刷新重复运行验证。独立复核与最终修正候选 exact-SHA CI 见台账。此条不改变“FFI/Apple/Darwin 已通过”的既有结论。
- Windows Go 测试：语法/静态、真实 `Router.Start` 三态接线、late rule-set metadata、移除窗口 in-flight truth、防绕过、normalize 非法 int32、native neighbor Start/Close、route 全量 `go test ./route -count=1`（既有独立复核 473.340 s PASS；CAP rule-set 修正后最终全量 473.310 s PASS、adapter/rule 全量 PASS、新 snapshot 回归 repeat10 PASS）、`go vet`、Linux amd64/Darwin arm64 route 测试跨编译与既有 iOS/arm64 build。跨编译不是 Mac/iOS SDK 产物或运行验收。
- Windows Swift 6.3.3：生成源码 `-parse`；对声明式生成 C header 与 no-op pool shim 的 typecheck 通过（不是 Darwin/ObjC 链接或真实 drain）；真实生成的 DispatchProbe 在 Windows C stub harness 上验证 success 返回字节/NSError/普通 Swift error/cancel/deadline、128 次调用而复用 32 个 callback slots，证明 callback `method -1` 释放语义保持。该 shim 不做 ObjC drain，不能用于证明对象生命周期。
- 官方 beta.8 真实 Linux/WSL ABI 合同：tool pin、ffi.json 双 Android AAR+Apple SwiftPM、三平台 dry-run targets/tags/outputs PASS；`build_libbox` Go合同测试 PASS。
- **真实 macOS runner 的正式生成与消费验证（集成候选 eb06b316，attempt 1）**：Apple client run `53045894954` 全 jobs 成功，包括 `libbox`（实际运行 beta.8 tool 生成 SwiftPM/XCFramework 并证明 ABI/overlay/打包）、`ios` unsigned IPA、`ios-selfsign`、`macos` DMG 和 Apple unit suites；`client-apple` 的 `apple_client_sha` 固定为 `4b5800e6…`。Android ARM64 run `53045905667` 与 x86_64 run `53048666590` 成功产出各自 main 与 legacy 构建；Release contract verification run `53048671625` 成功。Verify run `53045900255`（verify + race checks）与 native-macos run `53045889396`（Darwin unit suite、Naive UoT、FFI 探针）成功，`release-artifacts.sh pin-evidence` 与 `check-pin-runs.py` strict 覆盖检查成功（Verify 覆盖 pin set `54bae2d99f23`）。后续 doc-only 0b0d 的 Apple client run `53049299991` 和 Android/contract exact-SHA runs 亦成功。这些是集成分支证据；最终 v0.1.72 tag/approval 以发布阶段读回为准。
- **真实 Darwin FFI 生命周期 A/B（官方 generator，真实 SwiftPM 编译运行）**：先在 run `53045889396` 以 warmup 30,000、测量 60,000 次 NSError / 60 batches 得 beta.8 `deinit_delta=60000/60000`、overall slopes −0.02996 blocks/call / −1.37184 B/call，beta.7 `deinit=0`、outer pool 后释放、overall +4.96142/call / +526.16583 B/call，预期 exit 2；官方 beta.8 Darwin-only `TestSwiftPackage` 的 async/await、取消与 callback 引用释放同时 PASS。探针保留原始 NSError 触发、原错误文本/返回字节和旧版反例，故不是“只把调用数降为零”的假绿。
- **峰采样误差的独立判别与最终 dense 实验**：在单次重复时（0b0d，唯一代码差异无关的文档提交）旧峰检测把下降沿的局部低点误记为完整周期峰，得到假性正 peak slope（0.0982 blocks/call）而失败；该失败 artifact 完整保留、没有删除或重跑追绿。审查确认 beta.8 的 deinit、overall slopes、worker 仍全部通过，只见约 ±1,024 blocks（约 50 KB）的周期峰相位波动。修正算法为“显著下降进入下降状态、确认重新上升才建立下一周期”，并修正逐批 missing 的累计口径；阈值未增加。**但只修正峰检测并没有让第二轮旧的每 1,000 调用分辨率样本自动通过**：按修正后的上升沿/谷检测重析该第二轮数据，peak blocks slope 为 **0.053895**，仍略高于 0.05（阈值未改，不能写成“修正算法后旧样本就全过”）。因此会诊另行预先固定**唯一 dense 判别实验**（warmup 30,000、测量 120,000、480 个 250-call 样本、阈值仍 0.05 blocks/call 与 16 B/call、预分配样本、测后统一输出）完成最终判别；在 run `53051362287` 得：beta.8 semantic 7/7 PASS；`TrackedBox` 当次回调内 `deinit=120000/120000`、worker 2,000/2,000；dense overall blocks slope +0.01594/call、size +0.76584 B/call；7 个完整周期峰 peaks slope +0.00593 blocks/call、+0.28466 B/call，6 个回落谷 troughs slope +0.00395、+0.23459，`curve_ok=1`；从 dense 派生每 1,000 调用的 120 点 coarse 曲线也通过（peak blocks slope 略负）。outer pool 排空前/后 malloc blocks 20,319→20,318、size 1,053,168→1,053,136 B，deinit 120,000 不变；exit 0。beta.7 同参数 semantic 7/7 但 deinit=0/120000（pool 后 150,000）、overall blocks +5.01386/call、size +528.70184 B/call、`curve_ok=0`、worker=0/2000；exit 2 为预期失败。没有使用主动 purge、提前排空 outer pool 或新增容差。
- 真实 iPhone 同配置 45–60 分钟、7 个 `_dispatch` 对象释放/malloc slope、iOS/macOS 真实签名安装和 TestFlight 处理不在本次 Windows 主机范围内，保持 `DEV-01/DEV-02 BLOCKED_BY_ENVIRONMENT`。本次可做的 Darwin host 对象生命周期、Apple 构建/单测、Android ARM64 消费与 Linux 验证实际通过；没有把 Windows 测试或一次构建当作真机长期验证。

**结论边界**：独立复核、真实 Darwin host 的旧反例/新修复判别、真实 macOS/Android 生成消费 CI 支持“普通 iOS 不再查询不存在的进程来源，同步错误回调的临时对象及时析构且无持续线性增长”的工程结论；未完成的真机长期对照必须保留 `DEV-01/DEV-02 BLOCKED_BY_ENVIRONMENT` 与恢复入口。只有最终经 Codex 审核的发布候选、真实 CI/资产/回执读回完成后，才可把 v0.1.72 及本文对应验证状态写成已发布事实。

## 可复现入口与固定来源

- 官方修复：`SagerNet/sing-ffi` `v0.1.0-beta.8` → `e06048cbc71d865d811db1454bdba4ffa9aecb69`；主线对照 `d98c46bf2567ca75f1876111a097887109a27ae7`。
- 本地最小对照候选：`18a64e78e6ce7556f721a2612ed13d6eb94285e9`（不进入正式消费，仅作生成/关闭语义判别证据）。
- 父仓 CAP 实现源码 commit（进入集成链）：`3657b5ab7b2975f92f02e0da682b943c4d81ffb9`；Apple CAP 接线：`7240742ff6e4d3e54d3f5b9a48b313794d013c9a`；Apple 最终候选 `4b5800e697e5533d1a89268632174f0a9667e3da`；集成候选链 `eb06b31613c0e4fb765f295461dc1f1872b4e030` → `418af8c7ea4d1c779c18e947e6e9fc2da60351b4`（v3 dense 探针）→ `02c8dbc24b62bdc276fc66c27c6e1daf47d7d5ef`（判别报告）→ `52470150a126539099aa8b983323711a57fd2331`（CAP rule-set 快照修复/生产回归/诊断预览一致性）。20 个 Go pin 与真实分支 tip 全部 identical，Apple 候选在 main 之前，见 `release/source-lock.json` 与 `release/pin-runs.json`；最终发布 tag/批准另行读回。
- 相关源码：`route/process_cache.go`、`route/router.go`、`route/process_search_capability_test.go`、`experimental/libbox/service.go`、`experimental/libbox/command_server.go`、`adapter/platform.go`、`scripts/ci/apply-apple-packet-flow-memory-overlay.py`。
- 证据索引（本地专项目录，不公开原始敏感包）：R3 对账、CAP/FFI 线报告与独立复核、集成日志、CI run/attempt 与最终归档读回；仓库内以本文与模块契约为稳定入口。
