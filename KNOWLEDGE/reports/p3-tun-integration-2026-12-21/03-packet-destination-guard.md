# OPEN-26：逐数据报目的地 guard 的演进与未决（证据报告）

> 固定坐标：`testing` 候选 **`605d24e22869da6e3a89a828444c6bc05b3a5bc2`**（0.1.66 候选，未发布）。
> 主文：[packet-destination-guard](../../modules/packet-destination-guard.md)。本页保存演进、反例、
> 独立复核记录、bench 原始量级与 r37–r39 ownership/flags 闭合。**三类提前源码审均已通过，仍不是
> 最终整项目终审/发布。**

## 1. 问题与范围

- **OPEN-26-01**：UDP-over-TCP/packet session 只在创建时按请求头/首包授权一次；UoT v1/v2 非
  connect 形式、SOCKS5 UDP ASSOCIATE、TUIC/Hysteria2/Hysteria、VMess/VLESS、Shadowsocks、TUN 等
  的后续数据报可换目的地。旧路由只按首包目的地固定 outbound，后续目的地可绕过 ACL 访问
  10/8、loopback 或其他本应拒绝的地址（`sing-quic` 的 P05 等仅修了依赖内部状态，不等主仓保护）。
- **正常行为目标**：每个数据报都要运行主仓真实规则求值并只允许 session 同一 outbound chain；
  不把「一个域名/首包地址」作为整条 UDP association 的永久授权。当前设计是 fixed-outbound
  许可/拒绝，**不是**逐数据报换 outbound 的路由器。

## 2. 提交链与复核波折（每一关都用新 SHA）

| 阶段 | 提交（主仓/分支） | 关键事实 / 复核判定 |
|---|---|---|
| 初始三协议 | `ade32e79af83`（base 8e852） | Hysteria/Hysteria2/TUIC 三 inbound 设 `UoTDatagramDestinations=true`；作者 route loopback/race PASS；独立复核发现 SOCKS5 UDP ASSOCIATE、Trojan、SS、VMess/VLESS、Snell、Mieru 等仍缺声明 → **classwide 未闭** |
| 类级声明 | `cadf151d34d9` | `adapter/inbound.go` 注释、`common/mux/router.go`、所有 packet ingress（SOCKS/mixed、Trojan、SS base/multi/relay、Snell、Mieru UDP associate、VMess/VLESS、TUN、TProxy、WG/OpenVPN/IKEv2/OpenConnect/SSTP/Tailscale/Tailcat/MASQUE）声明；固定 flow（HTTP CONNECT-UDP、TrustTunnel、Static Direct、Cloudflare、proxybridge、libbox redirect、DNS 等）不标。独立复核 PASS（仍有「多数入口静态/回归、未做每入口真实 route-shape」的边界） |
| policy 首修 | `ab65c849fba2` | 解析结果具体 IP/pinned、缓存 512/1s/代际、outbound chain（tag）比较、规则 walk 复用、DNS policy generation；作者红绿 PASS |
| 独立退回 #1 | `ab65c849fb` 复核 **REJECT（3 HIGH）** | ① DNS 多候选只聚合遍历，并非逐候选：`[198.51.100.7,203.0.113.10]` 下第二候选 allowed→首个 forbidden 被放行；② 两次代次变化仍可达稳定；③ `MatchAddresses`（`match_only`）被误作 dial target，实际拨号 `203.0.113.10` 却授权 `.7`。非阻断：1s TTL 无回调、remote-resolving pin、FakeIP/readwaiter 未 E2E、per-packet O(rules) 未量化 |
| 逐候选整改 | `605f7410d93c` | 逐 `dialCandidatePermitted`（候选局部 metadata、实际 `checkSelectedAction` 完整 chain）；混合集合 all-or-nothing；显式 stable flag（首次变更重试一次，两次变化 fail-closed）；拨号候选只取 `DestinationAddresses`（无则默认 DNS），`MatchAddresses` 仅证据；三反例永久入树 `packet_destination_guard_adversarial_test.go`；独立 focused PASS（2.339 s、WSL race 7.514 s），作者 route full 460.198 s EXIT0 |
| 组合验证 | `b33241fe5deaf` | 追加 FakeIP+replyNAT、selector/provider 同 tag、read waiter/batch copy、规则 stamp 性能四项组合，发现 2 个真 bug（见 §4/§5）；作者 focused 2.497 s/race 7.992 s/full route 460.406 s PASS；独立复核 PASS，残余 observer 仅同 `c.origin` 单 placeholder、其它 flow-aware mutable 只 Selector revision、同 slice in-place TTL1s |
| 入选 r25 | `633b8efd29`（a6b475 之后） | 组合修入主仓：FakeIP origin observer、`outboundTopologyStamp`（chain 对象、Selector.DialPathRevision、manager Outbound/默认指针）、waiter/batch 正控、rule stamp cache；独立复核 PASS 后合入 |
| 整审退回 #2 | `a60973bb`（candidate b7fd403030） **暂缓** | **FakeIP 回程归属 HIGH**：observer/仅 IP 的 `directDestinations` 仍按 session 初 `c.origin`；向 FakeIP A 解析授权 X 后，同 session 直连 X 另一端口会污染 X 的 direct 记录，A 的回复被误当直连返回 X；同 session 两 FakeIP 交错/冲突、directDestinations 无 cap/TTL 重新无界。**generation 合同**：仅按 tag 比较 chain 时，provider 同 tag 换代后重评估通过仍可能走旧 outbound；若允许旧 gen 需明文，新逐包扩容旧 gen 需真实回归。其余认可 |
| FakeIP endpoint 重写 | `a71ed32695e1` → 主仓 cherry-pick `cf167c270b`（parent b7fd） | 移除 IP-only `directDestinations`/session-origin observer；guard `LastReadOriginalDestination` 的**完整 application endpoint**；`fakeIPNATPacketConn` 有界 LRU `实际 remote addr:port → original request Socksaddr`，512 cap/2 min idle TTL/Close clear；同 endpoint（两 FakeIP 或 direct）冲突在 outbound 前 error，不覆盖；UpdateDestination 重 key、冲突 tombstone；ReadPacket/ReadFrom/Waiter/batch 与 write 均 translate；legacy single-target 只用于从未用过非 origin 的会话。generation 改为实际 outbound chain **对象指针 pin**。作者 exact-final full route 471.394 s EXIT0、focused 2.630 s/race 7.533 s；独立 focused 复核 PASS |
| 整审复交 | `9a0d21be`（candidate `0ae0895083`） | **generation 对象契约 PASS**；FakeIP endpoint 映射解决同 IP 不同端口；仍 **2 HIGH**（见 §6）。只聚焦 FakeIP 生命周期，不重复其他已签收项；回 `lane-main-routing-r22`。 |
| r37 FakeIP ownership | `2b4ca0a34deb88580363f43cc9c6811c26999810`（base 0ae）→ 主仓 cherry-pick **`daaa0f6e2efdd086633b0bdc9c214383c242d982`**（parent 0ae） | ownership 改为 session 生命周期**永久**（无 TTL/LRU 删除）；512 硬上限，满拒新 endpoint；TTL 只限 active reply window，同 origin 可续窗、不同 origin/冲突永拒；删掉 destination==initial endpoint fallback；Close 锁内幂等清表/迟到读不得重建/迟到写拒。红 `a71ed` 全部失败→绿；独立 focused PASS（2.622 s、WSL race 8.154 s）；exact-final full route **471.023 s EXIT0** |
| 整审复交 #3 | `393a0b1e-4132-4510-a636-cf3c560b5923`（candidate `fbf38d4e6d`） | 认可永久身份表/512 硬上限/TTL 仅 reply window/无多目标 fallback/Close、generation 继续签收；**唯一剩余**：single-target fallback 成功交付 remote 未登记 ownership（见 §6）；只补此项，最终整审仍未通过 |
| 覆盖 run 记录 | `fbf38d4e6d`（pin-runs metadata only） | 追加 Release contract verification run `50696549302` success（head 0ae、同 lock `708da3e4a41b`）；offline check-pin-runs PASS 只覆盖该 run；Verify/CI 待回读 |
| r38 fallback ownership | `4692d81bec51cc595eb8474543f11969a5ed0a43`（base fbf，Round38）→ 主仓 **`2830b4f8ca`** | single-target fallback 交付前登记 `remote→shown-origin` ownership；满 512 拒未登记 fallback；UpdateDestination 保留旧 domain-key 并加具体 endpoint；`UpdateDestination` 反例与 focused 2.586/race 7.867 PASS。**独立复核退回**：fallback reservation / existing-entry refresh 未置 `hasNonOriginRequest`，alternate-port 身份仍可继续 fallback（`TestR39FallbackIdentityUploadMustDisableFallback` 红） |
| r39 flag 闭合 | `422f4327`（Round39）→ 主仓 **`af9c90269b`** | existing-entry 同 original refresh `original != origin` 立即置 `hasNonOriginRequest`；fallback reservation 的 shown original 非 origin 时同样置位；剩余旁路闭合。focused 2.707 s/WSL race 7.793 s、exact-final full route **471.860 s EXIT0**；独立复核 PASS |
| 主仓提前源码审 | `79ebbed8-fe6f-4aee-a62e-69bf2e74a299`（candidate `af9c90269b`） | **通过**：认可 fallback 交付前 ownership/满 cap 拒/UpdateDestination 旧域名 ownership/alternate-port 禁 fallback/existing non-origin 刷新 flag，前轮身份重认领旁路关闭、无继续阻断同根回归。与协议 `de85f1c7`、依赖 `12fa1d34` 一起**三类提前源码审均通过**；仍不是最终整项目终审 |

> 表中「独立 PASS」只是复核记录，不是整专项终审。`a60973bb`/`9a0d21be`/r38 flag 退回都是实际历史。

## 3. 当前实现要点（读源码位置）

- `route/packet_destination_guard.go`：`packetDestinationGuard`、`packetDestinationGuardStamp`、
  `packetDestinationGuardEntry`、`bindSessionOutbound`、`packetGuardRuleStamp`、
  `outboundTopologyStamp`、`cacheLookup`/`cacheStore`、`authorize`、`childMetadata`、
  `evaluateWithEvidence`、`dialCandidatePermitted`、`checkSelectedAction`、`compareSessionOutbound`、
  `walkPacketDestinationRules`、`guardSniffPacket`、`checkPacketDestination`（route.go 挂接）。
- `route/route.go`：当 `metadata.UoTDatagramDestinations` 为真，`newPacketDestinationGuard` 包装
  `N.PacketConn`；若有 FakeIP 外层 NAT，安装 `setReadOriginalDestinationObserver(packetGuard.LastReadOriginalDestination)`。
- 常量：`packetDestinationGuardCacheCapacity=512`、`packetDestinationGuardCacheTTL=1s`。这些是
  实现边界，不是协议承诺；评估缓存共享 allow/reject，超限按 LRU 淘汰。
- 只有获准的具体 `M.Socksaddr`（DNS 候选中的 IP）返回 outbound；`cacheable=false` 用于嗅探 payload
  相关决定与瞬时 DNS 错误；`transient resolver errors never cached`；两次代会 fail-closed。
- `route/fakeip_conn.go`：`fakeIPNATPacketConn`、`fakeIPNATReturnMapping`（`remote`/`original`/
  `expiresAt`/`conflicted`）、永久 `returnMappings`（r37 后为 map、不再有 `returnOrder` LRU 列表）、
  `closed`、`hasNonOriginRequest`、`recordReturnMapping`、`rewriteReadDestination`/
  `processReadDestination`/`rewriteWriteDestination`、`UpdateDestination`、waiter/batch adapters。
  `fakeIPNATReturnMappingCapacity=512`；`TTL=2m` 仅 active reply window，过期不删 ownership。
- 旧 `directDestinations`/session origin 的删除与对象指针 pin 均在 `a71ed326`（即 `cf167c270b`）；
  初版 endpoint LRU/prune 的模型已被 r37 `daaa0f6e2e` 的永久 ownership 取代（见 §6）。

## 4. 组合验证带来的两个新 bug（b332/633b）

1. **FakeIP+replyNAT 真双向**：guard pin 了具体 IP，而 `fakeIPNATPacketConn` 记 `directAccess` 时
   看的是旧 session 初 origin；回复源 127.0.0.1 而非 FakeIP 198.18.0.5。`b332` 先用 guard 的
   `LastReadFakeIPOrigin` 观察器，对 guard-pinned FakeIP read 跳过 directAccess，outbound 仍发
   具体 pinned IP；真实生产 `routePacketConnection`+TUN/FakeIP metadata+既有 store+真实 loopback
   UDP echo 红→绿。**随后** `a60973bb` 又证明这仍不足（见 §2/§6），需完整 endpoint 归属。
2. **同 tag Provider 换代仍被缓存放行**：给 `outboundTopologyStamp` 加 session chain 对象指针、
   `Selector.DialPathRevision`、manager.Outbound(tag) 指针身份、当前默认指针；真实 manager
   `ReplaceOwned` 同 tag 替换 + DNS 变红→绿，fixed chain mismatch 拒。
3. **read waiter/batch 正控**：unguarded CopyPacket 可绕过；guard 下 `CopyPacket`/
   `CopyPacketWithCounters` 的 ReadPacket waiter/batch 实测 counters=0、allowed 交付、forbidden
   drop（`packet_destination_guard_copy_paths_test.go`）；没有发现进一步绕过 bug，但该路径需要
   永远保持回归。
4. **规则 stamp 性能**：原每包 O(rules) 实测大开销；按 epoch+slice ptr/len TTL=1s cache，
   callbacks/Reset 推进 epoch，新 slice 立即失效，同 slice 原位修改仍只在 1s 内。数字见 §5。

## 5. 资源与性能记录（作者微基准，非生产吞吐承诺）

| 规则数 | before median | after median | 说明 |
|---|---|---|---|
| 100 | 23,114 ns / 4,040 B / 303 alloc | 222 ns / 64 B / 4 alloc | 约 104× |
| 1,000 | 224,294 ns / 40 KB / 3,003 alloc | 226 ns / 64 B / 4 alloc | 约 994× |
| 5,000 | 1.17 ms / 200 KB / 15,003 alloc | 230 ns / 64 B / 4 alloc | 约 5,107× |

来源：Round35 台账记录（`packet_destination_guard_bench_test.go` 与
`C:\Deepseek\logs\lane-main-routing-r26-guard\evidence\r35-bench-before-a373-final.log` /
`r35-bench-after-final.log`）。这是作者基准机，**未**经本知识提交重跑；不证明真实大规则集/真实
NAT 吞吐、丢包或内存 peak，不能当生产 SLA。版本页若写性能只能写这篇条件与量级，不写保证。

## 6. 当前状态（闭合的负例保留；最终门禁仍开放）

### 6.1 已修的旧 HIGH（保留为负例）

`9a0d21be` 对 `0ae0895083` 曾退回两个 HIGH：① TTL/LRU 删除旧 endpoint 身份后可被另一
FakeIP/直连重新认领，旧 A 迟到回复误写为 B；② 多目标 `hasNonOriginRequest=true` 的未知/
过期映射仍可按初始解析 endpoint 回退 single-target，迟到 reply 被改为初始 FakeIP。
r37 `2b4ca0a3`/主仓 `daaa0f6e2e` 已改为永久 ownership、满 512 拒绝新 endpoint 不驱逐、TTL 只
限 active reply window、同 origin 可续窗、不同 origin/冲突永拒、移除 initial endpoint fallback、
`Close` 后禁重建；`393a0b1e` 确认这两项成立。

### 6.2 r38/r39 闭合（保留被退回的中间形状）

`393a0b1e` 对 fbf 的唯一剩余是：`rewriteWriteDestination` 对未知 remote 走 single-target
fallback 时直接返回初始 FakeIP，未把 remote 归属登记进表。反例：FakeIP A；remote X 以
STUN-style alternate source 出现→fallback 呈现 A；应用随后直接向 X 成功建立 direct 归属；
原 X 迟到回复可能呈现为 direct IP。

r38 `4692d81b`（主仓 `2830b4f8ca`）已要求 fallback **交付前**登记 `remote→shown-origin`，
满 512 拒 untracked fallback，`UpdateDestination` 保留旧 domain-key 归属并加具体 endpoint；
但独立复核指出 existing-entry 同 original refresh 及 fallback reservation 未及时置
`hasNonOriginRequest`（alternate-port 仍能 fallback），`TestR39FallbackIdentityUploadMustDisableFallback`
红 → r39 `422f4327`（主仓 `af9c90269b`）在 `original != origin` 的两条路径都立即置位，旁路闭合。
r39 focused 2.707 s/WSL race 7.793 s、full route **471.860 s EXIT0**；独立复核 PASS。
**`79ebbed8` 主仓提前源码审通过**，并继续保留 generation 对象契约的签收。

### 6.3 仍不是最终

三提前源码审（main 79ebbed8 on af9c、protocol de85f1c7、deps 12fa1d34）均通过；
a5d 已消费 Cronet Go-only（run 50700096671 success；root/all 86ab484d435f；native 不变），
ce497/fe13 将版本/锁准备为 0.1.66 候选（未声明占用/未公开）。仍待 Android producers/rebind、
final CI/pin-runs verify、最终整项目 review 与发布回读；**no final SHA/发布**。

**其余非阻断边界**（已经复核披露）：
- 1s TTL 覆盖无回调同 slice 原位规则变异；仅 Selector 有 `DialPathRevision`，其它 mutable flow-aware
  可能依赖 TTL；fixed-outbound 不 live reroute（混合候选 all-or-nothing 保守）；remote-resolving
  outbound 用本地 pinned IP 的语义变化；
- 仅 Windows/WSL loopback 的测试范围，无真实外网/物理 TUN/长时攻击压力；
- `a71ed`/`cf167` 471.394 s、r37 `daaa` 471.023 s、r39 `af9c` 471.860 s EXIT0 与独立
  focused/race PASS 属作者/复核记录；候选 fe13 的 **最终 CI 未定**、最终整项目终审未进行。

## 7. 复跑入口与证据文件

- 主要测试：`route/packet_destination_guard_adversarial_test.go`、
  `route/packet_destination_guard_review_test.go`、`..._memo_test.go`、`..._reason_test.go`、
  `..._receiver_test.go`、`..._fakeip_e2e_test.go`、`..._generation_test.go`、
  `..._topology_test.go`、`..._copy_paths_test.go`、`..._bench_test.go`、
  `route/fakeip_return_attribution_test.go`、`route/fakeip_guard_attribution_e2e_test.go`、
  `route/open26_*_destination_test.go`（SOCKS/UDP、Trojan、Shadowsocks、QUIC/QUIC packet）。
- 外部复核/日志：`C:\Deepseek\logs\lane-main-routing-r26-guard\AUDIT.md`（最新版）、
  `VALIDATION-ROUND35.md`、`VALIDATION-ROUND36.md`、`VALIDATION-ROUND37.md`、`VALIDATION-ROUND38.md`、
  `VALIDATION-ROUND39.md` 及 `evidence\r35-*`/`r36-*`/`r37-*`/`r39-*`；Codex 回执
  `codex-r26-main-batch-review-reply.md`、`codex-r26-main-batch-r2-reply.md`、
  `codex-r26-main-batch-r3-reply.md`、`codex-r26-main-batch-r4-reply.md`。报告 [05](05-verification-and-ci-evidence.md) 与
  [evidence/README.md](evidence/README.md) 记录库存副本/摘要。
- 复跑：`go test ./route -count=1`（全包，耗时较长，约 460–471 s 记录）；定向
  `-run 'TestR33Guard|TestPacketDestinationGuardGenerationPinnedToOldOutboundReceiver|TestFakeIPNAT...'`；
  `-race` 的短测如台账；**最终状态只认 final SHA 的新跑/CI 回读**。

> 本页已纳入 r37/r38/r39 与 `79ebbed8` 提前主仓源码审；之后仅 Cronet pin/版本元数据。最终整
> 项目终审、最终 CI/Final SHA 仍开放。
