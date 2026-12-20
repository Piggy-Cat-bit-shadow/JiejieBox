# 按数据报目的地 guard（Packet destination guard，OPEN-26）

> **固定坐标**：`testing` 候选 **`0ae08950830ec0a978758b6b6b98a02ac0cb49eb`**（2026-12-21，未发布；
> 不是 tag/发布身份）。本模块只描述这一候选的源码与台账记录；最终 SHA、最终 CI 与整审尚未定稿。
> 当前候选已知的 FakeIP 回程生命周期问题见下文「当前未决」，不要把本节读成整专项通过。
> 报告与证据索引：[P3-TUN 报告目录](../reports/p3-tun-integration-2026-12-21/README.md)。

## 证据级别（Evidence level）

- **VERIFIED_SOURCE**：本知识提交只读核对了下列路径/符号与最终树；没有重新执行外部测试。
- **VERIFIED_UNIT / VERIFIED_INTEGRATION**：来自作者与独立复核写入外部台账
  `C:\Deepseek\.codex-collab\JiejieBox-全仓上游吸收与正式消费-2026-12-17\执行状态与验收台账.md`
  的红→绿用例、定向路由全包与 loopback 观测；知识提交没有重跑它们。
- 另：Codex/独立复核的 PASS 或 REJECT 结论只按其指定提交范围引用；每个后续修复都需新 SHA 重新复核。
- **UNVERIFIED / BLOCKED_BY_ENVIRONMENT**：真实物理网卡、移动切换、长期压力、真实外网与设备行为均未验。

## Scope

一些「packet session」在创建时只用一个地址做会话标识，之后**每个数据报**可以携带自己的目的地
（UoT v1/v2 的非 connect 形式、SOCKS5 UDP ASSOCIATE、TUN、UDP-over-QUIC 等）。只在
`NewPacketConnectionEx` 时按首包/请求头选一次 outbound 的旧路径，会让已认证会话的后续数据报
绕过首包目的地策略，访问 loopback、私网或其规则本应拒绝的目的地（OPEN-26-01）。

主落点是 `route/packet_destination_guard.go` 的 `packetDestinationGuard`；它不是新的路由协议，
也不是每包重选 outbound 的机制。该 guard 只做**固定 outbound 下的逐数据报许可/拒绝**：

- `adapter.InboundContext.UoTDatagramDestinations` 为真时，`route/route.go` 在 packet session 外层
  建立 guard；
- 每个读出的目的地都走完整规则求值；只有该目的地选出的**同一 outbound chain**（见下）才放行；
  规则选择不同 outbound 时拒绝，不静默切换到另一条腿；
- 放行时向下游返回**具体获准地址**（域名候选之一是规则真正考虑的地址），不让 outbound 在下游
  再解析成另一个未授权 IP；
- 回复路径不经过 guard 的许可判断；FakeIP 回程归属由 `route/fakeip_conn.go` 的
  `fakeIPNATPacketConn` 单独处理。

### 哪些入口声明「逐数据报目的地」

`cadf151d34` 及前序 `ade32e79af`（QUIC packet inbounds）在最终树覆盖：

- 直接声明：`protocol/socks/inbound.go`（UDP ASSOCIATE）、`protocol/mixed/inbound.go` 的 SOCKS 分支、
  `protocol/trojan/inbound.go`、`protocol/shadowsocks/{inbound,inbound_multi,inbound_relay}.go`、
  `protocol/snell/inbound.go`、`protocol/mieru/inbound.go`（仅 UDP associate）、
  `protocol/vmess/inbound.go`、`protocol/vless/inbound.go`、`protocol/hysteria{,2}/inbound.go`、
  `protocol/tuic/inbound.go`、`protocol/tun/inbound.go`、`protocol/redirect/tproxy.go`、
  `protocol/wireguard/endpoint.go`、`protocol/openvpn/endpoint.go`、`protocol/ikev2/endpoint.go`、
  `protocol/openconnect/endpoint.go`、`protocol/sstp/endpoint.go`、
  `protocol/tailscale/{endpoint,tailcat_inbound}.go`、`protocol/masque/endpoint.go`，以及
  `common/mux/router.go` 的 PacketAddr 分支；
- 固定目的地、没有逐数据报 destination 的路径不标（例如 HTTP CONNECT-UDP、TrustTunnel 固定 flow、
  Static Direct、Cloudflare、proxybridge、libbox redirect、DNS）；`protocol/redirect` 的
  HTTP/SOCKS 非 UDP 分支也不能因为邻近代码就标 true（核对记录见 `cadf151d34` 的 classwide AUDIT）。

**边界**：该表证明的是「哪些入口已接线」；TUN/TProxy/VPN endpoint 等多条路径只用静态/回归和
flag 断言核过，**没有**为每个入口做两目的地真实 route-shape 测试。`ade32e79af` 只是三协议范围
（Hysteria/Hysteria2/TUIC）的早期 scoped 合并，不能单独作为全局闭合证明；全局闭合看 `cadf151d34`。

## 当前设计（Current design）

### 1. 逐候选准入，而不是聚合匹配

`evaluateWithEvidence` / `dialCandidatePermitted` 使用生产
`Router.dialCandidatePermitted` 与 `checkSelectedAction` 的完整 outbound chain 检查。
对 DNS 候选逐个做「候选局部 metadata」检查（`Destination` 换成该候选、保留域名与 IP 版本、
清空 `DestAddrs`/`MatchAddrs`/`RouteRule`/`RouteOutbound` 等聚合字段），只有每个候选都获准才
接受；混合集合一律拒绝（保守的 all-or-nothing），全允许时取第一个。`MatchAddresses` 只作规则
匹配证据，**不是**拨号候选；拨号候选只取 `DestinationAddresses`，没有时由默认 DNS 供给候选。
这一形状来自 `ab65c849fb` 的两个反例（聚合 DNS 候选错误放行、`match_only` 被当拨号目标）和
`605f7410d9` 的整改，旧固定目标结论不覆盖这一节。

### 2. 会话 outbound 链按对象身份固定

`bindSessionOutbound` 记录 `sessionOutboundTag`、`sessionChainTags` 与
`sessionChainObjects []adapter.Outbound`。`compareSessionOutbound` 比较实际 outbound 对象链，
不只看 tag；同 tag 的 Provider 被 `ReplaceOwned` 换成新实例后，旧 packet session 的后续数据报
会被拒绝（不会把新目的地扩到旧链；已发出的包仍由旧对象完成；新会话用新对象）。
`633b8efd29` 起 `outboundTopologyStamp` 还纳入 session chain、`Selector.DialPathRevision`、
manager 当前 Outbound 指针与默认 outbound 等，令缓存随拓扑变化失效。Codex 复交 `9a0d21be`
对 generation 对象契约**通过**；对 cache 的 TTL 与 callback 边界仍保留已披露的 1 秒上限。

### 3. 有界、带代际的记忆

`packetDestinationGuard` 的许可/拒绝记忆共享一个 LRU：**512 条容量**、**1 s TTL**
（`packetDestinationGuardCacheCapacity` / `packetDestinationGuardCacheTTL`）。每条附带
`packetDestinationGuardStamp`：规则 slice 指针/长度/epoch、动作指纹、DNS 网络代次、DNS policy 代次
与 outbound topology stamp。规则重建、网络切换、DNS policy 代次变化或可观察拓扑变化立即失效；
payload 相关（sniffed）结论与瞬时 resolver 错误不缓存；一次求值中若代际变化两次则 fail-closed。
同一 slice 原位修改、没有回调的情况只能靠 1 s TTL 兜底（已披露，非强一致性）。

### 4. read waiter / batch copy 不得绕过

guard 只嵌入窄 `N.PacketConn`，不实现 read-waiter 或 batch 快路径。这样
`N.CopyPacket` / `N.CopyPacketWithCounters` 的批量读/等待路径最终回落到 guard 的 `ReadPacket`；
允许的目的地正常交付、禁止目的地丢弃（计数器为 0；`packet_destination_guard_copy_paths_test.go`）。
坏做法是给 guard 增加一个直接指向内层 `ReadPacket` 的 waiter——它会拿走许可证检查。

### 5. FakeIP 回程归属（当前未定）

旧的仅按 IP 的 `directDestinations` / session 级 origin observer 已被 `a71ed32695`（主仓 cherry-pick
`cf167c270b`）移除。现候选：

- guard 在 `ReadPacket` 成功后暴露**最近一次实际授权读的完整应用目的地**
  `LastReadOriginalDestination() (M.Socksaddr, bool)`；
- `fakeIPNATPacketConn` 建立 **`实际远端 endpoint (addr:port) → 应用原始目的地`** 的有界映射：
  容量 512、空闲 TTL 2 min、`Close` 清空（`fakeIPNATReturnMappingCapacity` / `TTL`）；
  FakeIP 与直连 IP 共享同一张表，冲突在出 outbound 前返回错误、不覆盖已登记身份；
  `UpdateDestination` 重新 key、冲突写 tombstone；覆盖 ReadPacket/ReadFrom/waiter/batch 与
  write 路径；
- 「只服务单目标、从未使用过非 origin 身份」的旧会话仍可使用 single-target fallback
  （`rewriteWriteDestination` 的 `!hasNonOriginRequest` 等条件）。多目标模式下的未知映射不得使用该
  fallback——这是待修的约束，见下。

**当前未决（2026-12-21 复交 `9a0d21be` 的 2 个 HIGH，未修）**：

1. `TTL`/LRU 淘汰旧 endpoint 后会删掉身份记录；随后同一底层 UDP session 可把该 endpoint 重新
   认领给另一 FakeIP/直连目标，旧目标的迟到响应会被误改写为新的原始目的地。需要在同一底层
   session 内保留 endpoint 身份不可重新认领约束；有界记录无法安全维护时，应拒绝新增 endpoint 或
   退役该会话/重建独立传输。
2. `rewriteWriteDestination` 在 `hasNonOriginRequest=true` 时仍可在未知/过期/已淘汰映射下按
   `c.destination.Addr`/`Port` 命中初始解析 endpoint，落回 single-target 映射；迟到响应因此可能
   被改写回初始 FakeIP。多目标模式的 unknown/expired/evicted 必须绝不使用 single-target fallback；
   `UpdateDestination` 同约束；`Close` 与迟到读交错后清空映射不得重建。

在此修复与重审完成前，**本模块的 FakeIP 回程机制不是可依赖的完成结论**；最终行为以 lead/final SHA
对应重审为准。常规 FakeIP → 固定授权 IP 的单目标 loopback 正例已通过，不能替代上述反例。

## Why it is designed this way

- 会话只创建一次 outbound，`net.PacketConn` 也没有可热切换既有连接的 outbound 接口。若规则对
  某数据报选出不同 outbound，直接「换腿」会破坏连接/池/回收所有权并能造成匿名重路由；拒绝并写
  明确 reason（`onReject` / `rejectErr`）比静默走旧腿安全。代价是混合规则集下过于保守。
- tag 可以在同一名字下被新实例替换；只比 tag 会让旧会话免费获得新实例的策略授权，所以用实际
  outbound 对象链身份并随拓扑失效缓存。
- 缓存必须有界且能老化：长命 UDP 会话的目的地数量由对端控制，不能随尝试过的目的无限涨；
  1 s TTL 是漏掉无回调原位变异的最后上限，不宣称实时一致。
- 一次授权的域名不能被下游重新解析：DNS 可能返回不同地址（DNS rebinding）；因此把规则真正
  考虑的**具体 IP** 交给 outbound，而不是把可再次解析的域名交下去。远端解析型 outbound 的语义
  与本地 pinned 地址不同，属于产品边界（报告与 review 均披露）。

## 验证（Verification）

由台账记录（本库未重跑）：

| 主张 | 证据级别与记录 |
|---|---|
| 逐候选准入、两次代际变化拒绝、`MatchAddresses` 不冒充拨号候选 | `ab65c849fb` 被独立复核 REJECT（3 HIGH）→ `605f7410d9` 修复；独立复核 PASS；三个 §18 反例永久进树 `packet_destination_guard_adversarial_test.go`；focused 2.339 s、WSL race 7.514 s；作者 route full 460.198 s PASS |
| 组合验证（FakeIP+replyNAT、同 tag provider 换代、waiter/batch copy、规则 stamp 性能） | `b33241fe5d` → 独立复核 PASS（t→633b）；Windows focused 2.330 s、WSL race 7.617 s；FakeIP 真双向 loopback、真实 Manager `ReplaceOwned` + 两 UDP 接收端 red→green |
| provider 换代对象链 | `a71ed32695`（主仓 `cf167c270b`）独立 focused PASS；真实 Manager Create/ReplaceOwned 两 UDP 接收端旧 1 新 0（旧候选 b7fd 旧 2）；全 route 471.394 s EXIT0、focused/race PASS；Codex 9a0d21be 对 generation 契约通过 |
| FakeIP endpoint 归属 | 同上：同 IP 不同端口、两 FakeIP 交错、同 endpoint alias、capacity 576、TTL、Close、waiter/batch、UpdateDestination、tombstone 等红绿；独立复核曾 PASS |
| FakeIP 生命周期 | **未通过**：9a0d21be 的 2 HIGH（淘汰后可重认领、多目标 unknown fallback）；fix pending |
| rule stamp 微基准（仅作者微基准，不是生产吞吐承诺） | 100/1000/5000 规则之前约 23.1 µs/224 µs/1.17 ms、之后约 222/226/230 ns；测试条件见 `packet_destination_guard_bench_test.go` 与报告 03；不能当全路由性能证明 |

**未验**：真实物理网卡、移动切换、真实外网、长时对抗压力、TUN/系统代理全入口真实多目标
路由、TUN/TProxy 等仅静态/回归的入口、真实远程设备。CI 最终结果未定；不要把局部 loopback 通过
升格为 `VERIFIED_DEVICE`。

## Known limitations / Follow-up

- FakeIP 生命周期的 2 个 HIGH 必须先关闭并重审（见上）；之后才可谈 final SHA。
- guard 只许可/拒绝，不进行逐数据报路由选择；需要不同 outbound 的多目标场景当前被拒绝。
- 远端解析型 outbound 得到的是本地 pinned 地址，不能将其解释为对任意远端域名解析结果的承诺。
- 无回调的原位规则变异仅由 1 s TTL 和规则 epoch 边界约束；缓存 512 共享两端，极端多端口
  会话会加速淘汰（正确性靠重算，不靠记忆）。
- 目前仅有 Windows/WSL 等主机 loopback 的读法；FakeIP 行为在物理 TUN/NAT 设备上未验。
- 最终 CI、最终整审、final SHA、Cronet/发布门禁均开放；见
  [报告 06](../reports/p3-tun-integration-2026-12-21/06-open-items-and-release-gates.md)。

## AI cautions

- 不要把规则匹配的**聚合**结果当许可；必须逐 dial candidate，用生产 `dialCandidatePermitted`。
  不要将 `MatchAddresses` 当拨号地址；不要把 all-or-nothing 改成「跳过被拒候选」。
- 不要只比较 outbound **tag**；同 tag 的 Provider 替换是另一个对象链，必须拒绝后续扩容。
- 不要给 guard 加直通内层 `ReadPacket` 的 read waiter/batch 快路径。
- 不要把缓存改成无界的 per-destination map，或把瞬时 DNS 失败/带 payload 的 sniff 决定缓存。
- 不要修 FakeIP 时重新引入**仅按 IP** 的归属表、session 初始 origin 观察器，或在多目标
  unknown/expired/evicted 时回退 single-target；淘汰不是遗忘身份后允许重新认领。
- 不要让域名在授权后再次解析；返回给 outbound 的必须是本次许可的具体地址。
- 不要把本模块的局部测试通过写成「所有平台/所有入口/长时压力已验证」。

## Provenance

| 提交 | 作用 |
|---|---|
| `ade32e79af` | Hysteria/Hysteria2/TUIC 三个 packet inbound 声明 `UoTDatagramDestinations`（scoped） |
| `cadf151d34` | classwide 声明：SOCKS/mixed、Trojan、Shadowsocks 三种、Snell、Mieru、VMess/VLESS、TUN/TProxy/VPN、mux 等 |
| `ab65c849fb` | 绑定 policy 地址、candidate 级评估基础、缓存/拓扑 stamp 首版（被随后的独立复审核 REJECT 部分） |
| `605f7410d9` | 逐候选准入 + stable flag；all-or-nothing；修正 MatchAddresses/dial 候选 |
| `b33241fe5d` | FakeIP+replyNAT、同 tag provider 换代、waiter/batch 正控、规则 stamp 性能（后成为 `633b8efd29`） |
| `633b8efd29` | 组合验证后的缓存 stamp/outboundTopologyStamp 定稿；r25 上合入 |
| `a71ed32695` → `cf167c270b` | 移除 IP-only directDestinations/session-origin observer；endpoint LRU + 对象链 pin |
| `b7fd403030`, `0ae0895083` | 台账/retirement 文档刷新；当前 r25 候选坐标（文档事实） |

独立复核/会诊记录均在外部 `.codex-collab` 台账与 `.tools/absorb-20261220/logs` 回执中，报告 03/05
给出路径与摘要。旧 `a60973bb` 的暂缓、`9a0d21be` 的两个 HIGH 都是真实状态，不是历史可忽略项。
