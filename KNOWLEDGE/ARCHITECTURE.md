# 值得保留的架构边界（Architecture boundaries worth preserving）

## v0.1.70 采样与回收时序

Apple Libbox 的堆采样、NE 压力轮询、Power Report 资源快照分别按分配量、压力和事件触发。压力通知优先进入回收路径，诊断异步写入。见[采样与诊断机制](modules/power-report-diagnostics-0170.md)。

## v0.1.69：中央决策、实测授权、分层权限与只读诊断（`959b88c72ecb`）

[内存回收闭环](modules/memory-reclaim-closed-loop-0169.md)记录 v0.1.69 的边界：MemoryDirector 在已接线的 NE 路径选择 ordinary 分层回收，adaptiveTimer 仍提供采样、legacy/危机入口和唯一执行器；owner 许可、generation、receipt 与代次结算不因决策权转移而取消。sing-tun 管理 TUN 引擎安全点与读增长，sing 的 opt-in BufferObserver 只报告用户态 stream buffer 的最终归还；它们与 DNS 账、Flow 对象、进程 footprint 分层记账。[Power Report 与内存诊断](modules/power-report-diagnostics-0169.md)是只读观察者，不能触发回收或把逻辑量当 RSS。用户裁决的 26 MiB ordinary 线、23 MiB zeroIdle/quiet 例外、Armed 下 DNS/TUN 明确空闲权限、Flow/危机动作仍 Critical、TUN 仅 Critical 可 FreezeReadGrowth，以及 P1 的 pending 保留/失效规则见内存专题 §1A、§2A、§4。**增长率预测只作 early warning/admission，不授权网络重置或主动 Flow 退役；首次破坏动作须新鲜实测达到 40 MiB，已授权危机保留 35 MiB 退出线**；Guard forecast 不劫持 deferred cover。Armed DNS 保留 5s 冷却与 512KiB 服务能力。最终硬件/设备净收益、`zeroIdle`/quiet 旧路径、dormant kinds、原生归因与 host 残余成本仍保留为边界。历史 v0.1.68 边界见下节与 [链式代理与内存回收](modules/chain-and-memory-0168.md)。

用户 2026-12-26 最终审核的长期边界也必须保留：**决策权移交伴随结果责任**（机会处置、失败换手段、低收益升级、完成后继续、恢复压力）；**紧急越权执行后归还控制权**，交还资源变化、预算变化、未完成义务和下一步问题，旧状态失效后再由 Director 接管；**子系统是资源管理第一责任人**，避免不必要创建并承担正常生命周期释放，Director 只做跨系统调度，ResourceGuard 管全局增长，危机路径做紧急保全，各机制对自己的开销负责；**架构/权责、实现完整性、运行效率、内存收益、长期稳定分开报告**。最终候选已发布且 r8/r10 已签收，不等于设备内存收益已证明；DEVICE-01、物理退页和长期稳定仍待实测，iPhone TF 已上传但 ASC 处理/测试组未读回。

## v0.1.68 链路与内存调度

[链式代理与内存回收](modules/chain-and-memory-0168.md) 记录关联选路到关闭、订阅替换到旧对象退役的完整过程。内存调度由压力授权、候选选择、持有者执行及释放结果组成。Go TUN 与 Swift PacketFlow 分别控制各自的缓冲，普通 Box 按活动证据整理闲置对象。

## 历史快照：2026-11-13 全系统边界（0.1.45 固定源码 `3032ca5`）

> **版本范围说明（2026-12-09）：**本节是**历史快照**，描述 2026-11-13 时的系统边界（0.1.45 固定源码 `3032ca51…`）；它**不代表当前**。当前验收目标见 [`README.md` § 开发入口](README.md)。

一次真实请求从配置和已发布 Provider/规则版本进入，经过 DNS 和控制面选组，在 PhysicalPath 对应的协议 owner 上创建或复用连接，再由路由复制、TUN/UDP 队列和底层依赖传输。网络变化、设备休眠、压力回收和配置替换可能与这些步骤并发；最终状态由 daemon/libbox 返还给客户端。各层的主要边界如下：

1. **版本边界**：配置候选、规则/Provider 产物和持久化引用共同组成可恢复版本。Stage 文件不可被读者提前消费；Publish 和 commit 后旧版本由租约保护，最后读者退出才清理。参见 `common/artifact`、`common/configtx`、`daemon/config_recovery.go`。
2. **选择边界**：DNS group、双栈候选、match_only、selector/URLTest 的决定各有身份。hidden 只改变展示。诊断预览不得推进组状态或拨号。参见 `dns`、`route`、`protocol/group`。
3. **创建与复用边界**：创建许可在真实 TLS/QUIC/session/underlay 创建处计费，复用已有连接不重复计数；共享任务的等待者各自取消，最后无人需要才终止。协议仍拥有自身连接与认证状态。参见 `common/resourceguard` 与各 protocol owner。
4. **数据与内存边界**：XHTTP 逻辑上传字节、仍持有的数组容量及开场控制保留分别记账；relay 大缓冲按 copy 方向持牌；TUN/NAT 按真实排队字节归还。内存压力来源单一，回收收益是观测值，不等于全进程内存硬上限。参见 `box_upload_budget.go`、`route/conn.go`、`service/oomkiller` 和 pinned sing-tun。
5. **代次与驻留边界**：网络 epoch 推进后，新工作在协议入口与池借用处检查代次；旧资源可 drain，迟到结果须校验 owner/代次，释放后才结束驻留。session、connection、generation、stream、device 不合成一个数。参见 `common/runtimecoord`、`route/reference.go` 和各 transport pool。
6. **平台与来源边界**：libbox/daemon 的 request、revision、session/readback 要对应真实执行；Apple/Android/Desktop 独立源码与原生库由固定 pin 消费。构建通过不证明设备行为；历史性能台架与最终候选也不能混同。参见 `experimental/libbox`、`release/source-lock.json` 与 `KNOWLEDGE/modules/child-repositories.md`。

这些边界延续原有 Scope、PhysicalPath/ControlPath、governor 与 Go TUN 基础；TrustTunnel/AWG 和新配置能力进入同一运行链，却保留协议自己的资源 owner。具体维护反例在 [不变量](INVARIANTS.md) 与对应模块中。


出站 Provider 只负责发布节点。动态出站管理器拥有节点的启动、替换与移除，策略组消费已发布节点并独立维护选择或探测状态。配置、缓存与生命周期边界见[出站 Provider](modules/outbound-provider.md)。

## v0.1.39 新的跨层边界（Current cross-layer boundaries）

- 创建准入由进程压力所有者提供；TLS/AnyTLS 是消费者，一次逻辑拨号最多一份许可，不新增第二采样器或破坏性回收执行器。
- Apple 平台上报签名事实、安装本机路由；核心只对明确请求合并回环覆盖，数据面与路由必须消费同一地址集合。
- manifest、源码 pin、实际签名授权与二进制字节是四类证据，不能互相代替。

设计原因与来源分别在 [资源准入](modules/resource-admission.md)、[Apple 自签与回环](modules/apple-selfsign-loopback.md) 和 [当前增量](CALIBRATION-2026-11-05.md)。

本文列出 11 条需要维护的架构边界。每条边界都附有对应模块，说明设计原因、源码和验证范围。

## 1. 所有权：Scope 负责按注册逆序清理（Ownership: a Scope owns its registered reverse cleanups）

`Scope.Close` 按注册的相反顺序执行清理函数，也会清理 `Scope.Start` 注册的子 scope。
资源的关闭函数必须由合适的所有者负责，但资源也可能由其他所有者关闭，因此不能只凭缺少
一次直接的 `scope.Add` 就断定发生泄漏。

关闭后才注册的清理函数会**在注册它的 goroutine 中同步执行**；`Close` 不等待正在进行的
`Start`。如果清理函数 panic，本轮清理会中断；`Box.Close` 会捕获并记录错误，不会继续完成
被中断的清理。
→ `modules/core-lifecycle-runtime.md`

## 2. 网络代次与重建租约（Network generation and rebuild leases）

`common/runtimecoord` 使用单调递增的 epoch 标识网络变化。它用 `*RebindLease` 的身份保证
同一资源同时只有一个有效的恢复操作：旧租约被替换后，不能释放新租约。
`Stale()` 和 `Acknowledge()` 分别用于判断资源是否过期、确认资源已跟上当前 epoch。
发布新的 epoch 并不等于立即重建所有资源；过期资源会在需要时按相应策略退役。
→ `modules/core-lifecycle-runtime.md`

## 3. 选择提交之前只是预览（Selection is a preview until it is committed）

路由规则先选出出站入口；如果入口是代理组，再由组选择成员。组的选择属于控制面，
**组本身不是物理网络跳点**。不过有些组会包装返回的连接，以管理中断和生命周期
（`protocol/group/selector.go`、`urltest.go`），不能因此认为组从不包装连接。

运行时通过 `commit` 标志区分预览与正式选择：预览不能推进轮询游标。诊断结果也必须保持
物理跳点的实际顺序，不能把代理组当作一跳或反转跳点列表。
→ `modules/path-selection-validation.md`

## 4. 启动期校验只报告，不实际走路径（Start-time validation reports without exercising the path）

出站校验在依赖排序之后、启动出站之前运行；此时 Box 的其他初始化可能已经执行。
校验不会拨号、解析 DNS、改变组选择或消耗轮询槽位。遇到无法判断的叶子节点时，它会返回
`Unknown`，不会把只检查了一部分的路径报告为已验证。

`common/physicalpath/dryrun.go` 区分致命错误和能力警告。例如，detour 虽然存在却无法
满足使用方要求时，可能只产生警告，但相关流量在运行时仍会失败；缺失引用等致命问题不能
一概降级。具体分类见路径选择模块。

物理路径解析器不持有 dialer 或时钟，但这不能证明所有外围调用都没有副作用。已记录的例外
包括一条弃用日志和一次带缓存的 tag 到对象解析；它们不涉及网络解析或拨号。
→ `modules/path-selection-validation.md`

## 5. 平台事实是输入，由核心决定策略（Platform facts are inputs; the core decides policy）

客户端向核心报告操作系统提供的状态和事件，例如内存压力、屏幕状态、锁定状态与设备唤醒。
核心据此决定内存回收、事件合并和连接复用策略。

当前状态（level）、状态变化事件（edge）和快照是不同概念：重新读取状态可以校准当前值，
但不能因此凭空产生一次睡眠或唤醒事件。
→ `modules/power-mobile-lifecycle.md`

## 6. 嗅探元数据只用于规划，不改写目标地址（Sniff metadata informs planning; it does not rewrite the destination）

嗅探出的域名可用于 DNS 规划和选择拨号候选；嗅探本身不会改写 `Destination`，显式使用
已弃用的 `override_destination` 动作除外。FakeIP 反向映射是另一条路径：
`route/route.go` 会保存 `OriginDestination`，并将 `Destination` 替换为映射出的 FQDN。
不要把 FakeIP 映射和嗅探改写目的地址混为一谈。
→ `modules/sniff.md`

## 7. 缓冲区所有权是正确性约束（Buffer ownership is a correctness contract）

借用的 cursor 只能在所属调用期间使用；QUIC 的工作副本刻意不放入缓冲池。批量发送按
chunk 转移所有权：已接受的 chunk 已经交给下游，未接受的部分仍由调用方负责。

替换 context ID 的操作会**释放原始对象**，因此处理受影响的 chunk 时必须遵守对应的拒绝和
更新规则。这些边界有实际故障记录，例如被拒绝批次中的数据包曾被静默丢弃。
→ `modules/buffer-ownership.md`

## 8. 区分三个 MTU 相关量（Three MTU quantities）

外层链路 MTU、外层 QUIC 包大小和内层隧道 MTU 是不同的量。MASQUE 的初始 QUIC 包大小
受已知的 detour 容量限制；仅此证明不了后续包存在硬上限。TUIC 有一条单独的硬上限路径。
物理路径容量未知，不构成证明。
→ `modules/mtu-and-geometry.md`

## 9. 上传调度器需显式开启，未设置时不产生作用（The upload scheduler is opt-in and inert when unset）

`traffic_scheduler` 和 `traffic_class` 是本项目扩展的配置项。未配置速率时，调度器仍会
统计受管理的字节，但直接放行，不启动队列、锁或定时器。这个事实本身不能证明配置与其他
实现完全兼容，也不能证明端到端行为一致。

配置速率后，流量整形会持续生效，而不是等到发生竞争时才启动。
→ `modules/data-path-optimization.md`

## 10. Direct Offload 是语义等价，其数据面效果仅在 Linux 上（Direct Offload is semantic equivalence, and its data-plane effect is Linux-only）

只有拨号选项确实影响当前流时，它才应影响该流的绕行资格。新增 `DialerOptions` 字段时，
未分类的选项默认拒绝绕行，不能假定其安全。

获得绕行资格不等于实际绕行：当前只有 Linux `auto_redirect` 路径会执行这里的隐式绕行；
普通 TUN 协议栈不会执行该判定。
→ `modules/data-path-optimization.md`

## 11. 发布溯源是下载并重新校验，且范围有限（Release provenance is download-and-re-verify, and it is scoped）

历史发布流程会下载产品工作流针对指定提交生成的产物，重新校验产物字节、哈希和提交记录，
而不是重新构建。这个结论仅适用于当时审阅的工作流；每次发布都应重新核对当前流程和运行
证据。

工作流声明不代表任务已执行。`modules/windows-daemon-security.md` 记录的一次 Windows
守护进程 CI 运行，也不能单独证明完整的发布产物流程。
→ `modules/ci-release.md`

---

## 模块地图（The module map）

`modules/README.md` 把任务映射到该读的模块。只加载任务真正涉及的那几个模块。

## 两条长期约定（Two standing conventions）

以下是可以在说明理由后调整的维护约定：

1. **源码改动与相应测试一起提交。** 测试应覆盖实际产品路径和失败场景。历史上曾有无法失败的 goroutine 普查测试、直接调用产品不会调用的 `inbound.Close()` 的 TUN 测试，以及只检查成功路径的 splice 测试。
2. **优先验证行为，再考虑源码文本守卫。** 文本匹配可能因无关的代码改写而失效，也可能在行为改变后仍然通过。适用范围和例外见 `docs/UPSTREAM-SYNC.md:89-94`。
