# DNS（域名系统）

## 2026-12-21 P3-TUN 候选的 DNS 授权与 FakeIP 回程（testing 候选 605d24e228；非发布）

固定证据：`605d24e22869da6e3a89a828444c6bc05b3a5bc2`。本节机制与逐数据报目的地 guard 强相关，
主落点是 [packet-destination-guard](packet-destination-guard.md)；下列为 **VERIFIED_SOURCE**，
作者/独立复核的红绿/loopback 属 **VERIFIED_UNIT / VERIFIED_INTEGRATION**（外部台账，未重跑）。

- **授权地址与实际发送地址绑定**：`route/packet_destination_guard.go` 对规则解析得到的每个候选
  做 `dialCandidatePermitted`（候选局部 metadata、实际 outbound chain），只把获准的**具体 IP**
  交下游；原域名不会在授权后被 outbound 再次解析（DNS rebinding 反例见台账）。`MatchAddresses`
  仅作规则匹配证据、不作拨号候选，缺 `DestinationAddresses` 时由默认 DNS 供给候选。
  `dns/router.go` 新增/暴露 policy 代次（`DNSPolicyGeneration`），guard 的 512 LRU/1 s TTL 缓存
  以 DNS 网络代次、policy 代次等 stamp 失效；瞬时 resolver 错误不缓存；求值中代际变化两次
  fail-closed。**边界**：远端解析型 outbound 拿到本地 pinned IP 的产品边界已在报告 03 披露，
  不是对任意远端解析结果的承诺。
- **FakeIP 回程归属（r37 永久 ownership；r38/r39 fallback 闭合）**：`route/fakeip_conn.go` 的
  `fakeIPNATPacketConn` 用 `实际远端 endpoint(addr:port) → 原始应用目的地(FakeIP 或直连 IP)`
  表：**512 硬上限、session 生命周期内永久不淘汰**；满后拒绝新 endpoint，`expiresAt` 只限
  active reply window（迟到回复拒绝，同原始身份可续窗）；`Close` 在锁内幂等清空并禁重建，
  `UpdateDestination` 重 key/tombstone；waiter/batch 与 Write 路径也翻译回写目的。guard 暴露
  `LastReadOriginalDestination` 供其按每次已授权读归属，不再用 session 初始 origin/仅按 IP 表。
  `9a0d21be` 的两 HIGH（淘汰后重认领、多目标 unknown fallback）已由 r37 `2b4ca0a3`/主仓
  `daaa0f6e2e` 修复。`393a0b1e` 最后一项由 r38 `2830b4f8ca`（**交付前**把 remote→shown-origin
  登记同一 ownership 表、满表拒 fallback、`UpdateDestination` 保留旧 domain-key + 具体 endpoint）
  与 r39 `605d24e228`（shown non-origin identity/reused existing-entry refresh 立即置
  `hasNonOriginRequest`，不再回退 single-target）闭合；主仓提前源码审 `79ebbed8`（candidate
  af9c）通过。详见 guard 模块 §5；仍不是最终整项目终审/最终 CI。
- **未验**：真实 FakeIP/TUN 物理设备、移动切换、长期攻击/压力、DNS 响应 TTL 变更与无回调原位
  规则突变（只有 1 s TTL 上限）之外的行为；以上不能用 loopback 红绿替代。完整未决见报告 06。

## 0.1.45 查询共享与历史（2026-11-13 scoped delta）

固定源码目标：`3032ca5199dbd151be0b2cd006fba191b87cc1e8`。以下为本轮源码锚点与既有定向回归层级；设备、性能和发布结论另见验收索引。

DNS 组有总请求预算、选举 token 与输家取消；共享查询键包含问题、transport、ECS、环境与超时边界，响应仍由各 caller 检查。dns/history.go 对条数、估算字节及 TTL 设界，读取有分页和输出预算。源码：dns/client.go、dns/transport/group/group.go、dns/history.go。


## v0.1.39：异步建连与消息所有权（Current DNS delta）

`dns/transport/multiplexer.go:dispatch` 将串行池 exchangeSingle 移到调用方 goroutine 之外，避免冷 TCP/TLS 建连阻塞 TUN 收包；池仍约束同一连接的查询使用。TCP/UDP/HTTPS/H3 和 libbox DNS 的打包使用 message.Copy，不用浅复制共享可变消息。
依据 `8360bb2a9`、`bbaff7bc3` 和当前测试（async_dispatch、async_dispatch_leak），属于 `UPSTREAM-ABSORBED` 的适配修复，不是新增另一套 DNS 权威。Naive 依赖侧的匿名 socketpair 回复另见 [Cronet 记录](../reports/release/cronet-patch5-linux-dns-2026-11-05.md)。
下文旧快照中的缓存与代次不变量继续按其源码锚点核对，不把 goroutine 调度改动泛化成解除所有 DNS 并发限制。

## 基线之后的地址族探测日志（Post-baseline family-probe logging, testing, 2026-10-28）

**VERIFIED_SOURCE，审阅版本 `011f3fdcd99173acd3e80483b50cb76b07bf6ff4`。**
`dns/router.go` 使用 `QuietEmptyFamilyResult` 将特定地址族探测的空结果记为 debug 日志，而非
查询错误；其他未启用 quiet 行为的情况仍按原有方式处理。正反用例见
`dns/empty_family_log_test.go`。这是日志行为，不代表所有双栈恢复或设备场景都经过验证；
使用前请核对目标版本的源码和测试。

### 双栈查询与候选所有权（Dual-stack lookup and candidate ownership）

`dns/router_dual_stack.go` 的 `LookupFamilies` 复用 `Router.Lookup`，继续执行原有的
路由、传输、缓存和响应检查。严格指定 IPv4 或 IPv6 的策略只查询选定的地址族；其他策略
可以在某个地址族的查询完成时先发布该结果。

`common/dialer` 为每条流保存不可变的 `admissionPolicy`，其中结合了配置策略、本地能力
快照及其所有权 epoch。能力未知本身不会导致某个地址族被拒绝。候选调度器错开连接尝试，
遇到快速失败时提前推进，并关闭落败连接，包括晚到的成功连接（`dual_stack_scheduler.go`）。
创建 socket 成功并不等于 QUIC 握手完成。

相关测试包括 `dns/cross_generation_family_test.go`、
`common/dialer/admission_policy_test.go` 和 `common/dialer/dual_stack_scheduler_test.go`。
这些是目标版本的 `VERIFIED_SOURCE` 观察；具体网络上的行为需要单独验证。

本地地址族检查只约束本机实际拨出的 socket，包括连接代理服务器的 socket；它不约束交由远程
代理解析或连接的目标。能力快照已过期、正处于网络切换中或缺少信息时，不能仅凭该快照硬性
拒绝候选地址；但显式配置的严格地址族策略仍可独立排除候选。

代码优先读取包含地址族、generation 和稳定性的组合快照；回退到多个独立 getter 时，读数
可能来自不同时间点。批量检查对候选列表只评估一次所有权，见 `network_observation.go` 和
`family_capability.go`。

`common/netcap` 将目标地址分为 local、site、global 或 unknown，并结合观察到的接口和
出站信息判断能力。不能只因为全局 IPv6 出站不可用，就拒绝 site 或 local 地址；证据不足时
采用 fail-open，即不凭未知状态直接拒绝。IPv4-mapped IPv6 地址会在分类前转换为 IPv4。

这是地址分类和能力观察模型，不是实际连通性探测；`global` 也不代表目标一定在公网。
校准时，未加过滤的 `./common/netcap` 单元测试在 Windows、Go 1.26.10 下通过。

调度器还会按 generation 维护地址族健康状态，这比硬性能力检查更宽松：符合条件的路径失败，
或另一地址族的连接尝试耗时足够长却最终落败，都可能让两种地址族的首个候选在下一次竞速时
同时启动。记录在 15 秒后过期，或者在对应地址族成功时清除；记录表有容量限制。

这个机制不会把整个地址族加入黑名单，也不证明 QUIC 握手成功。实现与测试见
`dual_stack_scheduler.go`。

当 Box 已确定 TUN 入口只呈现 IPv4 时，`dns/entry_ipv6.go` 会在规则、缓存、FakeIP 和
上游查询之前拦截应用侧 TUN AAAA 查询，并返回无记录的 NOERROR 响应。这个处理不作用于
拨号器的 `Lookup` 或远程端点转发的 DNS：本地入口没有 IPv6，不代表远程代理也没有。
入口呈现与每次拨号的地址族准入是两套独立机制，见 `dns/entry_ipv6_test.go` 和
`libbox-platform-contract.md` 的 TUN 入口说明。

IPv4-mapped IPv6 目的地必须按 IPv4 分类：TUN 会在 DNS、FakeIP 与 route-set 比较之前
把它规范化（`protocol/tun/inbound.go`），准入检查的则是解映射后的地址族（`common/dialer/admission.go`）。
参见 `protocol/tun/mapped_address_test.go` 与 `common/dialer/dual_stack_mapped_asis_test.go`；
本地 TUN 与拨号器测试套件在本次刷新中通过。

### 由端点拥有的私有解析器（Private resolvers owned by endpoints）

Tailscale、OpenVPN 和 OpenConnect 的 DNS 传输可能持有私有解析器，它们不是全局 DNS
管理器中的条目。`CloseIdleConnections` 会在读锁下取得解析器引用，释放锁后再调用其空闲
连接清理；`Reset` 则单独转发重置。实现见三个 `protocol/*/dns_transport.go`。

如果只遍历全局传输，或要求解析器实现更宽泛的 `IdleConnectionKeeper` 接口，可能遗漏这些
私有连接池。上述结论为 `011f3fdcd99` 的 `VERIFIED_SOURCE`，不是设备或外部网络测试。

对 Tailscale 来说，`tailnetDomains`（位于 `protocol/tailscale/dns_transport.go`）在同一份
快照中规范化主机、搜索域与路由后缀。匹配且无解析器的本地后缀优先于转发后缀；
否则转发后缀按最长优先检查。单标签搜索展开是有条件的：必须找到一个已知主机
或转发路由，不能只凭任一本地后缀。端点与 DNS 传输在各自的优选域决策里都用这个模型。
使用平台接口时，`protocol/tailscale/system_binding.go` 从网络管理器提供 Tailscale 的
默认路由钩子，并注册对共享接口 getter 的清理。
带标签的域测试与 getter 清理测试在本地通过；
它们不能确立真实的 tailnet DNS 或设备交接。

**范围（Scope）：** `dns/router.go`、`dns/client.go`、`dns/transport_manager.go`、`dns/transport/*`（包括
`fakeip` 与 fork 创建的 `group`）、面向 DNS 的路由动作，以及
`adapter/fakeip_issuance.go`。

**来源（Provenance）：** 有 94 个 fork 提交触及 `dns/`。fork 创建的包是 **`dns/transport/group`**
（stable / fastest / parallel 传输组，`5b0a33c`）。**不要把上游 DNS 行为归因于 fork**：
上游会变基 `testing`，这个范围内 343 个 `世界` 署名的提交中，328 个是重写前的孤儿提交，
内容已经存在于基线里（见 `BASELINE.md` §provenance）。
判定某次具体改动靠 **blob 比较**（`e4b7e692` 与 `a267e99`），
不看作者名。

**在改动以下内容时加载本模块（Load this module when changing）：** DNS 路由、缓存或代次、FakeIP、
`domain_resolver`、解析器所有权、DNS 泄漏，或跨网络切换的 DNS 行为。

---

## 1. 路由器（The router）

`dns.Router`（`dns/router.go`，`0067b03` 时 2,753 行）。`Start(stage, scope)` 在 `:252`。

**规则求值是带挂起的显式遍历（walk with suspension）**，不是递归匹配：

| 元素 | 锚点 |
|---|---|
| 遍历（the walk） | `walkDNSRules` `:709` |
| 带规则交换（exchange with rules） | `exchangeWithRules` `:923` |
| 挂起后恢复（resume after suspension） | `resumeExchangeWithRules` `:933` |
| 处理已启动的规则（sweep armed rules） | `sweepArmedDNSRules` `:965` |
| 完成待处理交换（finish a pending exchange） | `finishPendingExchange` `:1063` |
| 异步 `evaluate` 动作 | `launchDNSEvaluate` `:637`、`dnsEvaluatedFuture` `:571` |

`evaluate` 动作可能需要先完成自己的 DNS 交换，外层查询才能继续。显式遍历允许外层查询暂时挂起并在结果就绪后恢复，无须重新执行已经触发的规则。将 `evaluate` 改为同步执行可能造成死锁或规则集重入，因此实现使用 `Future` 协调。

**传统/响应匹配模式（Legacy / response-matching mode）** 是独立的，启动时先做校验：
`resolveLegacyDNSMode` `:2412`、`dnsRuleModeRequirements` `:2426`、
`validateLegacyDNSModeDisabledRules` `:2507`、`validateEvaluateFakeIPRules` `:2570`。
这些只在启动时运行。

---

## 2. 代次与缓存提交不变量（Generations and the cache-commit invariant）

### 一句话说明该不变量（The invariant, in one sentence）

> **返回结果和写入状态要分别判断。** 在稳定网络上开始的查询，即使在切换后才完成，
> 仍可能返回反映切换前状态的结果；但不能把该结果写入新代次或已变更策略下的缓存。
> 网络切换尚未稳定时开始的查询，不能作为稳定结果返回。
> 参见 `responseDeliverable` 与 `stateMutationAllowed`（位于 `dns/client.go`）。

### 机制（The machinery）

| 关注点 | 锚点 |
|---|---|
| DNS 环境代次（the DNS environment generation） | `dns/router.go` — `dnsGeneration` `:1397`、`dnsGenerationLocked` `:1408`、`observeDNSEnvironment` `:1418`、`observeDNSEnvironmentLocked` `:1449` |
| 环境的身份（the environment's identity） | `dns/router.go` — `environmentHashEntry` `:1547`、`dnsEnvironmentFingerprintOnly` `:1585`、`dnsEnvironmentDescriptionFor` `:1627`、`dnsEnvironmentFingerprintNow` `:1665` |
| 反向映射（FakeIP→domain） | `dns/router.go` — `reverseMappingAnswersFrom` `:1685`、`recordReverseMappingFrom` `:1741`、`commitReverseMappingAnswers` `:1780` —— **提交会做代次检查**；`LookupReverseMapping` `:2288` 在读取前重新观察环境。旧的 `reverseMappingGenerationCurrent` 谓词已不存在；不要引用它 |
| 策略 epoch（the policy epoch） | `dns/router.go` — `policyStoreGuard` `:2231`、`policyEpoch` `:2259` |
| 缓存键（cache keys） | `dns/client.go` — `dnsCacheKey` `:230`、`dnsExchangeKey` `:237`、`rdrcNamespace(transportTag, environment)` `:260`、`newCacheKey` `:280` |
| 检查（the checks） | `dns/client.go` — `captureGeneration` `:305`、`policyStillCurrent` `:327`、`generationStillCurrent` `:338`、`responseDeliverable` `:381`、`stateMutationAllowed` `:403` |
| 切换状态（the transition state） | `dns/client.go` — `errNetworkTransitioning` `:425`、`networkTransitionStable` `:454` |
| 提交（the commit） | `dns/client.go` — `finishCacheKey` `:485`、`transportEnvironment` `:524`、`commitCacheState` `:1009` |
| 重置（reset） | `dns/router.go` — `ClearCache` `:2186`、`ResetNetwork` `:2309`；客户端级清除是 `dns/client.go:1287` |

**守卫失效的风险：** 旧 Wi-Fi 网络的解析结果可能被缓存，并在切换到蜂窝网络后继续使用。
代码允许已经在稳定网络上开始的查询返回结果，但不意味着可以把它写入新网络环境的缓存。

### 哪些子系统使用协调器 epoch（Which subsystems use the coordinator epoch, and which do not）

早期总结曾将网络 epoch 描述为覆盖所有状态的全局计数器；实际情况需要按子系统区分。

| 子系统 | 与 epoch 的关系 | 证据 |
|---|---|---|
| DNS 缓存与反向映射 | **是** —— 除了协调器的代次外，还有**自己的**代次（`dnsGeneration`） | `dns/router.go:1397-1449` |
| 仅 DNS 的环境变化 | **是，而且即使没有网络接口变化，它也会获得自己的代次** | `ffec0df1` |
| 策略存储 | **是** —— 独立的 `policyEpoch` | `dns/router.go:2259` |
| `runtimecoord.Coordinator.Epoch` | 拨号门禁与退役遍历读取的共享计数器 | `common/runtimecoord/coordinator.go` |
| `TrimMemory` | **不推进 generation** | `1331e8567` |
| `ReleaseMemory` | **会推进** | 同上 |

`common/runtimecoord/coordinator.go:72-79` 指出，两个计数器描述的是同一次切换 ——
它们是同一次切换的两个视图。这个 epoch 只供接入协调器的子系统共享，
不能作为所有网络状态的唯一依据。

---

## 覆盖整个 QNAME 的 NXDOMAIN 负缓存（The QNAME-wide NXDOMAIN negative cache, `dns/client_negative.go`）

RFC 2308 指出 `NXDOMAIN` 是关于**名字**的陈述，而精确缓存以完整问题（包括 Qtype）为键。
没有这个缓存时，不存在的名称可能按 A、AAAA、HTTPS、SVCB 等记录类型分别查询上游；如果前面有过滤解析器，也会分别执行规则匹配。`nxdomainCache` 按名称记录判定，后续其他类型的查询可在本地回答。
它和精确的 `dnsCacheKey` 缓存是分开的，也**不是** `adblock` 动作的存储
（`dns-adblock-action.md` §7）。

### 什么情况可以扩大为名字级判定（What may widen to the name）

`storeNXDomain`（`dns/client_negative.go:139`）在把类型特定答案扩大为名字级判定
这一点上，重新检查每个条件；`commitCacheState`（`dns/client.go:1009`）只对 `RcodeNameError`
调用它：

* **仅限 `NXDOMAIN`。** NODATA（空回答的 `NOERROR`）、`SERVFAIL`、`REFUSED`、`FORMERR`、
  超时与传输错误永不扩大；
  上游瞬时故障不得变成所有记录类型的持续中断。
* **仅限单个问题。** 多问题报文没有可记录的单一名字。
* **仅限空回答区段。** 经由 `CNAME` 得到的终止性 `NXDOMAIN` 描述的是别名目标，不是 QNAME；
  扩大它，会把针对已存在别名的 CNAME 查询回答成 `NXDOMAIN`。
* **可用的 SOA。** `min(SOA TTL, SOA MINIMUM)` 必须非零（`extractNegativeTTL`
  `dns/client.go:812`）。权威负 TTL 在 `applyResponseOptions` 规范化报文**之前**读取
  （`authoritativeNegativeTTLFor`，`dns/client_negative.go:143-156`；调用点
  `dns/client.go:1120-1124` 与 `:2062`），因此重写不能把权威的零值提升为可用值。
  这个次序由 `TestNXDomain_WideningGateReadsTheAuthoritativeNegativeTTL` 固定，
  见下文“已关闭的边界”。

### 键、命中与过期语义（Key, hit and expiry semantics）

* 键丢掉 Qtype，但保留精确缓存的命名空间：规范小写 FQDN、QCLASS、传输标签、
  客户端子网与 DNS 环境（`nxdomainCacheKey` `dns/client_negative.go:63`、`nxdomainKeyFrom` `:124`）。
  两个传输、两个 ECS 子网或两个网络 generation 永不共享同一判定。
* 命中**针对当前问题重建**：ID、名字、QTYPE 与 QCLASS 都来自请求；
  只复用 `NXDOMAIN` 判定与它的 SOA（`loadNXDomain` `:205`、`nxdomainResponseFor` `:254`）。
  存储的报文会被复制并重新设置问题，
  不是重放。
* 报告的 TTL 是 SOA 负 TTL 的**剩余值**，不是入库时的值（`:240-245`）。
  失效条目在读取时移除，查询转去上游。
  对负判定没有乐观服务（optimistic serving）。
* 查询顺序是先精确缓存，再名字缓存，最后上游（`dns/client.go:834`、`:862`）：
  有效的正向精确答案总是胜过名字级判定。

### 边界与配置（Bounds and configuration）

* 容量是 `min(dns.cache_capacity, 2048)`（`nxdomainCacheCapacity` `dns/client_negative.go:89`、
  `nxdomainCacheForCapacity` `:94`）：名字缓存不超出配置的 DNS 缓存预算，
  不在预算之外额外加一份。
* `disable_cache: true` 同时禁用两个缓存（`initializeNXDomainCache` `:103`）。
* 设置 `disable_expire: true` 时，名字级判定与精确缓存一样不会过期；
  命中时报告 TTL 0，不凭空编造一个值（`:187-189`、`:216-224`）。
* `Router.ClearCache` 会清除它（`dns/router.go:2186`；客户端清理见 `dns/client.go:1287`），
  `TrimExpiredCaches` 会移除失效判定（`dns/client.go:1268`）。
  键中的环境字段与受守卫的提交一起，防止判定跨代次混用。
* 这些判定**不会被持久化**，即使精确缓存用了磁盘后端也一样
  （`TestNXDomain_WorksWithPersistentBackend`）。

### 与 adblock 的关系（Relationship to `adblock`）

`adblock` DNS 动作返回本地的 `NXDOMAIN` + SOA，有意**不**写 `nxdomainCache`：
运维者的规则不能证明上游服务器说过这个名字不存在。两者的响应格式相同，状态彼此独立。
参见 `dns-adblock-action.md` §7。

### 证据（Evidence）

级别为 `VERIFIED_SOURCE`，位于 `0067b03`。`dns/client_negative_test.go` 含 23 个 `TestNXDomain_*` 用例，
覆盖按名字复用、按类型回答、大小写折叠、NODATA/错误/CNAME/零 SOA 的拒绝、剩余 TTL、
传输/ECS/环境隔离、`disable_cache`/`disable_expire`、清除、持久化后端，以及
“正向精确答案获胜”。复检命令：`go test -count=1 -run TestNXDomain ./dns/`。
**在 2026-10-31 的评审中未执行**（评审主机上没有 Go 工具链）：
所以这里的状态是 `BLOCKED_BY_ENVIRONMENT`，不是通过。
由这份契约引出的三条告诫是 §8 的第 13–15 项。

**已关闭的边界：`rewrite_ttl` 与零 SOA 头部 TTL（2026-12-04 复验）。** 守卫的设计意图是不让 TTL 重写把原本为零的权威负 TTL 提升为名字级缓存判定。历史实现先由 `applyResponseOptions` 通过 `normalizeTTL` 重写报文，再由 `commitCacheState` 调用 `storeNXDomain`，所以 `extractNegativeTTL` 读到的是 `min(rewritten header TTL, SOA MINIMUM)`；该顺序已经修正：权威值在重写**之前**捕获（`authoritativeNegativeTTLFor`，`dns/client_negative.go:143-156`；调用点 `dns/client.go:1120-1124`、`:2062`），`storeNXDomain` 以它作为扩大条件（`dns/client_negative.go:171-223`）。

回归用例 `TestNXDomain_WideningGateReadsTheAuthoritativeNegativeTTL` 覆盖四个情形：`header=0, MINIMUM=120, rewrite_ttl=30` 现在向上游查询两次、不发生名字级扩大；MINIMUM=0、无重写、权威 TTL 为正三个对照保持原行为（权威为正时仍扩大，并仍按 rewritten 生命周期计）。2026-12-04 在本机执行 `go test -count=1 -run TestNXDomain -v ./dns/`：28 PASS / 0 FAIL（4.9 s）。这是单元级证据，不是设备或真实上游证据。

---

## 3. FakeIP 虚拟地址（FakeIP）

| 元素 | 锚点 |
|---|---|
| 存储（the store） | `dns/transport/fakeip/store.go` — `Store` `:28`、`Start` `:98`、`recordRetired` `:170`、`Create` `:293`、`Lookup` `:358`、`Reset` `:362` |
| 发放台账（fork 新增，the issuance ledger） | `adapter/fakeip_issuance.go` — `FakeIPIssuanceLedger` `:111`、`Advance` `:158`、`RecordSeed` `:179`、`RecordIssued` `:193`、`Issued` `:212`、`IssuedInterval` `:219`、`Clear` `:240`；在 `route/route.go:1180` 消费（`issuedFakeIPAddress`，定义在 `:1236`），对 nil 台账返回 `(false, zero)` |
| NAT 重写（the NAT rewrite） | `route/fakeip_conn.go:15` `fakeIPNATPacketConn`、`:32` `rewriteReadDestination` |
| 传输管理器（the transport manager） | `dns/transport_manager.go` — `TransportManager` `:18`、`Start` `:43`、`startTransports` `:102`、`Default` `:169`、`FakeIP` `:175`、`Create` `:181`、`isDefaultCandidate` `:269` |

**规则：** FakeIP 服务器**不得回答目的地查询**，而 `domain_resolver` 可能指向这样的服务器。
这一点已由 `8fad3e9b` 修复。映射后的 FakeIP 地址是合成占位符，路由器会恢复它对应的域名。
TUN 的 route-set 守卫对**当前存储范围**直接放行（falls through）；它的范围比路由器的
发放检查与退役范围检查更窄（`data-path-optimization.md` §A.5）。

当前的 `route/route.go` 会拒绝位于已配置的当前 FakeIP 范围内、但它的存储里没有映射的地址。
范围之外，它会拒绝被本进程发放台账覆盖的地址，或被退役范围覆盖的地址 ——
后者靠安装级的发放历史支撑；退役范围是更粗粒度的跨进程记录，
不能证明每个单独地址都发放过。除此之外，地址不会仅仅因为
形似占位符就被拒绝。确切的所有权与持久化边界见
`adapter/fakeip_issuance.go` 与 `route/route.go`。

`experimental/cachefile/fakeip.go` 会返回元数据刷写错误；`dns/transport/fakeip/store.go`
收到这个错误后不会推进自己的预留。Round 2 oracle 里旧的“无条件成功”结论属于历史；
`TestFakeIPSaveMetadataReportsAFailedFlush` 覆盖了失败路径。
这条元数据保证不应推广到每个缓存写入 API。
`experimental/cachefile/pending.go` 内部的 `flush()` 在写入前替换待处理批次；
失败时返回错误，但不会重新排队这个批次。公开的 `Flush()` 丢弃错误，属于尽力而为。
FakeIP 元数据则专门传播这个错误，好让它的存储避免推进预留；
这不代表每个待处理的缓存写入都已持久化或被重试。

---

## 4. 消费者需求（Consumer demand）

`dns/transport/requirement.go` 为每种 DNS 类型给出传输需求（transport requirement），
结构与 HTTP 客户端相同（`common/httpclient/transport_requirement.go`）：

```text
udp  ⇒  AllOf{udp}  +  Conditional{tcp}
```

**为什么 TCP 是 `Conditional` 而不是 `AllOf`：** 只有 UDP 响应被截断时才需要 TCP 重试。如果把 UDP 和 TCP 都列为必需能力，就会拒绝原本可用的配置。

这些需求通过 `dns/transport/capability.go` 报告；按类型的断言在
`dns/transport/{tcp,tls,udp,https}.go` 与 `dns/transport/quic/{quic,http3}.go`。断言在启动时
检查接口，**不拨出任何连接**。当前的启动校验里，detour 已存在但缺少所需能力只是警告；
detour 缺失仍然是致命的。受影响的运行时流程仍可能失败。
分类说明见 `modules/path-selection-validation.md`。

可证明需求（provable-demand）模型本身在 `common/routeflow/reach.go` ——
UNKNOWN 透明策略、`route.final` 残余量，以及为什么有意排除 ICMP，见
`path-selection-validation.md` §3。

**`dns/transport/group`** 由 fork 创建：`stable`、`fastest` 与 `parallel` 传输组（`5b0a33c`）。
它在已配置的传输**之间**做选择，不改变传输本身是什么。

对所考察的目标，没有未过期失败记录的成员称为可用成员。stable 会持续使用选中的可用成员；
parallel 向所有可用成员并发查询；fastest 保留当前有效的获胜成员，没有赢家时按代次发起选举。
如果所有成员都有未过期的失败记录，各模式都只选失败记录最少的成员尝试一次，避免向全部成员并发请求。

失败和胜利记录按成员限制数量，并在访问时惰性过期。传输失败和 SERVFAIL 计为失败；
NXDOMAIN 和空 NOERROR 则是有效答案。调用方取消或组关闭不计为成员失败。缓存只接收传输组最终返回的答案。
实现和测试见 `group.go`、`fan.go` 及所有权、选举测试。本次刷新中本地 `./dns/transport/...` 测试通过，
但这不能证明与外部 DNS 服务的互操作性。

---

## 5. DNS 泄漏以及 fork 中 DNS 的触达范围（DNS leaks and the reach of DNS in the fork）

每一个防止 DNS 逸出预期路径的机制，以及各自的作用：

| 机制 | 它防止什么 | 锚点 |
|---|---|---|
| 按传输的 **detour** 能力检查 | 当已存在的 detour 无法承载查询时在启动阶段发出警告；但不会让这条运行时路径变得可用 | `dns/transport/capability.go` |
| **bootstrap 与隧道内**解析器分离（MASQUE） | 通过一条尚不存在的隧道解析服务器自己的主机名，或把隧道内名字泄漏到外部 | `masque-connectip.md` §3 |
| `action_resolve` 写入 `metadata.DestinationAddresses` | 域名目标绕过基于 IP 的拒绝规则 —— **这就是为什么 `resolve` 是必需而非可选的** | `naive-http-transport.md` §3 |
| **数据包目的地守卫**（packet destination guard） | UoT 的非 Connect 会话把后续数据报发到会话级检查从未见过的地方 | `route/packet_destination_guard.go`；`naive-http-transport.md` §3 |
| TUN DNS 劫持的次序 | 已配置的 DNS 查询在 DNS 路径能够处理它之前就被绕过 | `protocol/tun/inbound.go`（`dnsHijackByPort`、`judgeFlow`）；参见 `libbox-platform-contract.md` |
| FakeIP 不能作为目的地解析器 | 占位地址被当作真实答案 | 上文 §3 |
| 缓存提交上的环境代次 | 网络变化后陈旧答案被记录为当前答案 | 上文 §2 |

**`route/resolve_uot_sentinel_test.go`** 固定了 UoT 哨兵契约。注意路径：
这个文件在 `route/`，不在仓库根目录。

`dns_server_address` 与 `dns_search_domain` 规则项是从上游吸收的（`a2df2cdc1` 家族）——
不是 fork 的工作。

独立的 `service/resolved` 传输不再沿用原来的 `TransportLink.nameList`/`ndots` 路径展开查询名。
在 `cb71cf80d72` 上，它选择一个链路、校验原始问题名，再用这个报文做顺序尝试。
不要把这次移除推广到上文 Tailscale 那种不同的短名/搜索域匹配；
两者是不同的路径。
这是源码层面的发现，不是对运行中 systemd resolver 的测试。

DHCP DNS 是另一条路径：`dns/transport/dhcp/dhcp_shared.go` 校验问题，用服务器提供的搜索后缀
展开单标签名字，再尝试原名；多标签名字按原样保留。
`dns/transport/local/systemconfig` 移除了原先通用的 `NameList` / `ndots` 展开。
不要把 resolved 服务的行为照搬到 DHCP，也不要假设每个短名解析器都用同一策略。
现有 DNS 传输测试在本地通过，但不是运行中的 DHCP 网络。

---

## 6. systemd-resolved goroutine 泄漏 —— 已修复；声称未修复的文档已过期（The `systemd-resolved` goroutine leak — fixed, and the document that says otherwise is stale）

**`docs/RELEASE-CERTIFICATE.md:70-85` 与 `verify.yml:403-418` 都把这个泄漏记为未修复。
这些记录已经过期。** `git log -S'signalLoopStop' e4b7e692..a267e99` 恰好返回一个提交 ——
**`6b495134c`**，"fix(protocol,dns): early-data ownership, SOCKS identity, and network-scoped DNS
cache"（2026-10-09），属于 fork 侧，是发布基线的祖先。

修复内容可以在 `a267e99` 上验证：

| 元素 | 锚点 |
|---|---|
| `signalLoopStop chan struct{}` / `signalLoopDone chan struct{}` / `signalLoopOnce sync.Once` | `dns/transport/local/local_resolved_linux.go:60-62` |
| 在 `Start` 中分配 | `:188-189` |
| `Close` 关闭停止通道一次，并**等待**循环结束 | `:221-223`（`close`，然后 `<-t.signalLoopDone`） |
| 循环自行发出退出信号 | `:356`（`defer close(t.signalLoopDone)`） |
| 循环对停止通道做 `select`，并用 `RemoveSignal` 注销 | `:367`、`:362` |

在更晚的测试目标上，`Close` 仍然等待信号循环结束，但 `postUpdateStatus` 还会启动异步更新工作。
只等循环结束，不能证明每个异步更新都已完成；要验证具体的生命周期断言，
请检查更新锁、取消与已关闭检查。

**历史问题的影响范围：** 安装了 `systemd-resolved` 的 Linux 环境。相关实现位于
`*_linux.go`，非 Linux 平台使用带 `//go:build !linux` 的 `local_resolved_stub.go`。
首次在 Linux runner 运行 `test/` 模块时，该模块的 `TestMain` 暴露了这一问题，导致运行失败。

> **后续维护注意：**
>
> 1. **不要把历史上的信号循环泄漏重新报告为未修复。** 早先的 CI 排除是一次性决定；
>    当前的 Verify 会为某个选定测试进入独立的 `test/` 模块，但不代表会运行完整的
>    盒子级测试套件。请检查当前工作流以确认确切范围。
> 2. **不要采用那份文档提出的修复方案。** 关闭 dbus *signal* 通道在这里会**panic**，
>    因为 dbus 是发送方。已采用的修复方式是使用独立停止通道，并等待循环退出（join）。
>    后续修改应保留这套停止和等待机制。

**证据级别：** `VERIFIED_SOURCE`（这些符号在发布基线上存在，引入修复的提交也已确认）。
**执行层面为 `BLOCKED_BY_ENVIRONMENT`** ——
这条路径需要带 `systemd-resolved` 的 Linux。

---

## 7. 证据（Evidence）

| 保证 | 级别 | 复检 |
|---|---|---|
| DNS 规则遍历、缓存、反向映射与 FakeIP 代次 | `VERIFIED_UNIT` | `go test -count=1 ./dns/...` |
| DNS 传输的需求模型 | `VERIFIED_UNIT` | `go test -count=1 ./dns/transport/...` |
| FakeIP 不能回答目的地查询 | `VERIFIED_UNIT` | `go test -count=1 -run FakeIP ./dns/...` |
| 覆盖整个 QNAME 的 NXDOMAIN 负缓存（含 `rewrite_ttl` 与零头部 TTL 的读取次序） | `VERIFIED_UNIT`：2026-12-04 执行 `-run TestNXDomain` 得 28 PASS / 0 FAIL；`TestNXDomain_WideningGateReadsTheAuthoritativeNegativeTTL` 固定 `header=0` 不被重写提升 | `go test -count=1 -run TestNXDomain ./dns/` |
| 启动时由路由证明的 DNS 需求 | `VERIFIED_UNIT`（需要 tags） | `go test -count=1 -tags "$(cat release/DEFAULT_BUILD_TAGS_OTHERS)" -v -run 'TestADNSTransportDetourMustCarryTheQuery\|TestTheDefaultDomainResolverIsAGraphEdge' .` |
| 解析器权威一致性检查 | `VERIFIED_UNIT`（需要 tags） | `-run TestResolverAuthorityParity .` |
| `systemd-resolved` goroutine 泄漏 | **它确实已修复**，由 `6b495134c` 修复 | `git log -S'signalLoopStop' e4b7e692..a267e99`；符号见 `local_resolved_linux.go:60-62`、`:221-223`、`:356`、`:367` |
| 多平台 DNS 环境矩阵 | 本次校准未运行 | **此处为 `UNVERIFIED`** |
| 真实设备上的 DNS 与 FakeIP | 本次 Windows 刷新未实际使用真实 TUN | **此处为 `UNVERIFIED`**；请查证具体构建的设备证据 |
| 无竞态 | `-race` 需要 cgo | **`BLOCKED_BY_ENVIRONMENT`** |

2026-10-28 校准中测得：`go test -count=1 ./dns/...` → **all ok**（`dns` 9.5 s、`dns/transport` 6.4 s、
`dns/transport/fakeip` 8.7 s、`dns/transport/group` 0.7 s、`dns/transport/hosts` 0.4 s、
`dns/transport/quic` 0.4 s）。2026-10-31 的评审没有重新运行它们（没有 Go 工具链）。

---

## 8. AI 注意事项（AI cautions）

1. **不要让 DNS 规则遍历变成同步。** 挂起是为了让 `evaluate` 动作能运行自己的交换，
   然后恢复外层交换。
2. **不要在代次或策略已经变更时提交响应。**
   保留对“在稳定网络上开始的查询”能否返回结果的独立判断；
   切换待定期间开始的查询，不能作为稳定结果返回。
3. **不要移除反向映射的代次检查。** 在旧代次下提交的 FakeIP→domain 映射，
   对已被重新分配的地址来说是错误的域名。
4. **不要把网络代次描述为全局统一计数器。** DNS 在协调器代次之外有自己的代次，
   策略存储也有自己的代次。
5. **不要让 `TrimMemory` 推进 generation**，也不要让 `ReleaseMemory` 停止推进 generation。
6. **不要让 FakeIP 服务器回答目的地查询**，
   也不要让 `domain_resolver` 指向这样的服务器。
7. **不要要求 DNS 传输同时具备 UDP 与 TCP。** TCP 这条腿是 `Conditional`，
   因为重试只在截断时触发。
8. **不要把 `systemd-resolved` 泄漏重新报告为未修复**，
   也**不要采用那份文档提出的修复方案** —— 关闭 dbus *signal* 通道在这里会 panic，因为 dbus 是发送方。
   已交付的修复是单独一个停止通道加一次等待（join）。
9. **不要把上游 DNS 行为归因于 fork。** 比较 `e4b7e692` 与 `a267e99` 处的 blob。
10. **不要为 MASQUE 相关的 DNS 模型引用 `assigned_dns_*` 测试文件** ——
    `e93e297aa` 用不可变快照替换了这个模型，并删除了这些文件。
11. **不要让 DNS 查询绕过 DNS 劫持**以触发 Direct Offload 快速路径；
    劫持的次序正是 DNS 过滤得以继续工作的原因。
12. **不要把连接上“设置了 Domain”当作“是嗅探器设置的”** ——
    FakeIP 反向映射也会设置它。
13. **不要把 NODATA、错误 rcode、超时或 CNAME 终止的答案扩大到 QNAME。**
    `storeNXDomain` 中的资格守卫是名字级缓存的正确性边界，
    而不是优化细节。
14. **不要重放已存储的 NXDOMAIN 报文或其原始 TTL。** 针对当前请求重建 ID/问题
    并报告剩余有效期；重放会回答成不同的 QTYPE。
15. **不要把权威负 TTL 的读取移回 `applyResponseOptions` 之后。**
    `header=0 / MINIMUM>0 / rewrite_ttl>0` 这一情形已由
    `TestNXDomain_WideningGateReadsTheAuthoritativeNegativeTTL` 覆盖：读取必须在重写前，
    否则零值会被重写提升成名字级判定。
    也不要把传输/ECS/环境从名字缓存键中去掉：
    那会把一个限定范围内的判定变成跨命名空间的判定。

## 基线之后的 Fake-IP 耗尽策略（Post-baseline delta, 2026-12-08）

**一句话**：池子耗尽后，默认**拒绝**新分配（`refuse`），`wrap`（回绕并重绑最旧地址）是显式退出口。

### 为什么默认是拒绝

回绕不是无害的：`Lookup` 对回绕后的地址返回**最新的**域名，仍持有旧答案的客户端会被静默路由到另一个目的地，
没有任何错误。跨代路径本来就选择拒绝（`store.go` 的 `skipProtected` 无安全地址即报错，三条用例守着），
`docs/fork/debt-decisions-2026-12.md §A-3` 对同类问题也定了"拒绝"。所以同一个语义延伸到**同代耗尽**。

### 形状（The shape）

| 取值 | 行为 |
| --- | --- |
| `refuse`（默认） | 分配返回错误、不写映射、`Lookup` 不变；IPv4/IPv6 各自带范围与原因 |
| `wrap`（显式） | 越过最后地址回绕，重绑最旧地址；行为与历史一致 |

- 判据是**游标是否倒退或停滞**（候选地址数值**小于等于**上一个），即"这一圈已经走完"；不建逐地址 map（默认 `/15` 不付 16384 项的开销）。
  用严格小于（`<`）会漏掉**只有一个地址的池**：`/30` 只剩一个可用地址、`/126` 同理，此时候选与上一个**相等**，严格小于判不出"一圈走完"，于是回绕把同一个地址重绑给第二个名字——正是 `refuse` 要防的那种静默错路由。
- 只有在本代没有继承发行（`protected` 为空）时才由该策略裁断；有继承发行时走原有 `skipProtected` 路径并保留其专属报错。
- 一个不是显式 `wrap` 的取值（例如拼写错误）按 `refuse` 处理；transport 层仍会直接拒绝未知拼写。
- 相关：`option.FakeIPDNSServerOptions.Exhaustion`、`dns/transport/fakeip` 的 `ExhaustionPolicy`/`WithExhaustionPolicy`。

### 证据（Evidence）

- `TestTheRefusePolicyFailsInsteadOfRebinding`、`TestTheWrapPolicyRebindsTheOldestAddress`、
  `TestTheRefusePolicyDoesNotAffectAPoolWithAFreeTail`、`TestAnUnknownExhaustionPolicyIsRejectedAtConstruction`
  （`store_exhaustion_policy_test.go`）；两条走游标的旧用例改为显式选 `wrap`。
- 去掉守卫时 refuse 用例红（"An error is expected but got nil"）；文档 `docs/configuration/dns/server/fakeip.md`
  与 `.zh.md` 写明新默认；`docs/schema.json` 已重生成。
- **单地址池**：`TestASingleAddressPoolRefusesInsteadOfRebinding` 覆盖 IPv4 `/30` 与真实 IPv6 `/126`
  两行（`store_exhaustion_default_test.go`）。把 `store.go` 的 `<= 0` 改回 `< 0`，**两行都会红**——
  这正是 2026-12-09 独立复核发现的漏网：早先只有 `/30` 那行红，`/126` 那一行因为写在 v4 槽位里，
  实际走的是 IPv4 分支，测不到 v6 的前缀形状。
- 提交：`956f24021`；随 producer `956f24021` 进发布链。

### AI 注意事项（AI cautions）

- 不要为了"让每个名字都能解析"而悄悄恢复回绕：那是把静默错路由换成"少一次失败"。
- 不要把"默认 `/15` 很大"当作理由忽略小池：用户配置的池可以小到 `/29`。
