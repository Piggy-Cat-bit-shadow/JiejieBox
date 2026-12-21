# Round26–28 协议深审与依赖修复（证据报告）

> 固定坐标：`testing` 候选 **`605d24e22869da6e3a89a828444c6bc05b3a5bc2`**（0.1.66 候选，未发布）。
> 主文在各协议模块：MASQUE / Naive / TrustTunnel / XHTTP / Mieru /
> classic-protocol-audits / receive-budget-and-memory-gate。这里的矩阵是证据与边界；不是最终整审。
> 结果来自外部台账及作者/独立复核日志（**VERIFIED_UNIT / VERIFIED_INTEGRATION**），本知识提交未重跑。

## 0. 批次状态（不要混为一谈）

- **协议提前集中审（源码批）**：`de85f1c7-076f-4182-b3bf-717759757931`（candidate `a37347ecd8`，
  之后所有修复需重审）**源码批通过**，非最终整审。仍需组合验证/最终生产门禁。
- **依赖提前集中审（源码批）**：`12fa1d34-3a4d-4d31-9f76-3e547a20cd68`（candidate `8689831e6f`，
  H1 616b6cc0 后）**源码批通过**；不覆盖之后新增 pin 的最终消费/CI。
- **主仓提前集中审**：`a60973bb`（b7fd）暂缓；`9a0d21be`（0ae）generation 通过但 FakeIP 生命周期
  2 HIGH 退回；r37 `daaa0f6e2e` 永久 ownership 后 `393a0b1e`（fbf）仍余 single-target fallback
  ownership 一项；r38 `2830b4f8ca` 交付前登记 ownership、r39 `af9c90269b` 关闭 flag 旁路后，
  **`79ebbed8`（candidate af9c）主仓提前源码审通过**。与协议 `de85f1c7`、依赖 `12fa1d34`
  一起 **三类提前源码审均通过**；它们在性质上仍是**源码批，不是最终整项目终审**。无 final SHA。
- **三类提前源码审仍有效**：a5d/ce497/fe13 只做 Cronet pin 消费、版本 bump 与 source-lock
  元数据，没有改写被审运行时源码。**Cronet Go-only 已成功并消费**：f05d source PASS；
  reuse-only `50697353301` 与真实五目标重建 `50697913241` 均被 native refresh 门禁拒绝；
  显式 go_only 模式（cronet-go main `0419d737`，独立复核 PASS）的 run **`50700096671` publish
  success**（go_only=true，reuse 50697913241），go head **86ab484d435f**（build 782738344ee5）；
  root/all pin 已由 **a5d150719d** 消费为 86ab，29 native lib 不变（五 42b76a07535c、余 24
  956013155a1e），旧 go tip 01801c0821fb 归档；独立 consumer review PASS a5d。见 §3/§8。
- 本报告中的「独立复核 PASS」只对指定 commit 有效。每个退回后重做的新 SHA 不再继承旧 PASS。

## 1. 一览

| 协议/依赖 | 主修 commit / 最终 pin | 已确认修（摘要） | 独立复核 / 仍开放 |
|---|---|---|---|
| MASQUE | `20cdf525→79234513→72e826bf→c3b670bd→a67cf838→0ea82f06` | wildcard/握手、Capsule 2xx 分离、route/source 授权、ADDRESS_REQUEST 复用、Windows 零长 UDP（依赖+wrapper） | 各阶段独立 PASS；F04 默认 deny 设计只有授权范围；真实外网/物理 TUN/恶意 peer 未验 |
| Naive | `c55a695565`（main）；Cronet `f05d02f81684`→go_only `0419d737`→go `86ab484d435f`（已消费） | HTTP2 选项进 live TLS h2/h2c；masquerade GET/HEAD；Cronet padding negotiation/go_only 发布模式 | main/独立复核 PASS；Cronet run 50700096671 success，root/all pin 86ab；native 仍 42b/956；a5d consumer 测试 PASS 2.564 s；未最终发布 |
| TrustTunnel | `991e22cb`、`320cb682`、`e5950cf`、`a30758fb` 最终；`a6b475ff`/`acb934e4` test-only | H3 reset ctx/时序；只把 *quic.StreamError 当 reset；UDP payload cap；头限制/空闲/拒绝语义 | `a30758fb` 独立 PASS；官方 H3 client halfclose EOF 5s 超时未闭；真实外网未验 |
| XHTTP | `9bd765b8→16a306d7→e884fe7e` 最终 | 过期读/迟到 body、session UUID crypto、上传轮换归属、awaitRaise 优先级、零 padding | `e884fe7e` 独立 PASS；官方 Xray 12 环境 24 次 0 fail；O1 stream-one/up 兼容取舍未决；无真实 CDN/REALITY/丢包乱序 |
| Mieru | main `c66cea2f`/`a772f7a1`；SDK `834596bf16f7` | F1 nonce HIGH→默认禁用旧 UDP、TCP 保留；F2 RTO、F3 Karn 采样；仅显式 opt-in + capability gate | SDK 默认安全/文档 scope 复核 PASS；**安全 UDP 未完成**；低层 NewPacketUnderlay 绕过；ARQ 上游重构/其他旧风险未闭 |
| 经典/WG | Trojan `846187ef`；`sing-vmess 0fd6b495`；`sing-shadowsocks 22b76cd`；`sing-shadowsocks2 0683bfcb`；`wireguard-go 20c14314` | Trojan prefix oracle；Vision 短分段/大读；VMess AEAD nonce 耗尽；SS replay；SS2 4 修；AWG trailer 分类 | 最终 fork 复核 PASS；物理 UDP/外 AWG/官方 peer/全规范未验；中间失败版本保留负例 |
| sing-quic | `1de6b458→aded273a→616b6cc04f0a` | 7 协议修（0RTT/半关闭/乱序 pending/Gecko/Brutal）；H2/TUIC→H1 fragment 预算/TTL；sender >255 guard | 各阶段独立 PASS；无真实 H1 长时攻击；empty udp session 无 hard cap；真实互操作有限 |

## 2. MASQUE（`transport/masque`、`protocol/masque`、`transport/http`）

- **F01** wildcard 编码（%2A→*）、**F03** Capsule-Protocol 无/假 0/非布尔/List 统一 absent（RFC9297
  §3.4）、**F02** H2/H3 Capsule 2xx 排除 204/205/206、**F06** ADDRESS_REQUEST ID 每 session 唯一
  非零（上限 65536）与握手兼容；见 `79234513`、`a67cf838`、`0ea82f06`。
- **F04 来源授权**：`20cdf525` 初修被 Codex `3bca6eb3` 认为仍阻断（客户端广告不等于任何源许可，
  assigned/其他会话/server/reserved/pool 源默认拒，site-to-site 只由 server 本地
  `source_grants[identity]` 授权；owner/return 判据一致；IPv4-mapped 需 Unmap 或拒绝）。
  `c3b670bd` 完整实现：`option.BuildMASQUESourceGrants`（`option/vpn.go`/`option/masque.go`）、
  `SourceGrants map[string][]netip.Prefix` JSON `source_grants`（EN/ZH docs）、
  `allowsIngressSource`/`OwnerForSource` 最新有效 owner 一致、撤广告/重广告/退休/重连清理；
  独立复核 `a67cf838` PASS（只该提交）。**残余**：运维者显式 grant `0/0` 是策略，不是默认允许；
  真 harness native+Capsule v4/v6 source/return/owner 与真实 endpoint `PreferredAddress` 有记录；
  真实外网/VPS/物理 TUN/切换/新 fuzz 未验；广告任意未使用公网前缀仍按显式 grant 策略。
- **F05 Windows 零长度 UDP**：`20cdf525` 主仓临时 wrapper → sing 通用修 `c9c5041c`（见
  [buffer 模块](../../modules/buffer-ownership.md)）→ `01e4f534` / `6a89bc12` 删除 wrapper 并重跑
  真实 reference。旧 masque-go/connect-ip-go 的 native DATAGRAM 与 Capsule 零长测试在
  Windows amd64 loopback 都通过（作者/独立复核）；**不**证明真实 Windows 系统代理/TUN 路径。
- 证据边界：700 轮 address/450 route oracle、截断/非最小 varint、真实 H3 混合 native/Capsule、
  双会话源伪造等由作者/复核记录 PASS；完整 transport/masque/http/protocol/route/race 日志在台账。
  未证：真实外网/VPS/物理 TUN/切换/丢包乱序/新 fuzz、PREF64 draft06、任一 URI 模板、H1、bench 只有
  micro；`e5950cf` 已把 H2/H3 的 header 上限从旧 1 MiB 统一到 65536（测试有 24×60 KiB 接受 /
  66 KiB 拒绝；H3 过大只影响该流，连接继续），该上限与 idle 边界见下文 §4。详见
  [MASQUE 模块](../../modules/masque-connectip.md)。

## 3. NaiveProxy 与 Cronet Go-only

- `c55a695565…`（Go1.27.4 + x/net）：`Protocols.SetHTTP2(true)` 的 built-in h2 绕过
  `h2c.NewHandler` 的 `http2Server()` → 加 `http2.ConfigureServer` 同时覆盖 TLS h2/h2c；HTTP2Options
  生效（MAX_CONCURRENT_STREAMS 7、INITIAL/MAX 65536/4194304，未设置仍 250/1048576/1048576）；
  masquerade 配置下普通 GET/HEAD 200，不走 early 404。独立复核 PASS + 定向/全 naive/tags/race/vet。
- Cronet `f05d02f81684c3cd970c9deeb5f75f5ad47f4301`：仅 `naive_conn.go` + Go tests，无 include/C++/
  native/ABI 变更；HTTP/2 CONNECT 响应里没有 Padding 头时不应用/等 padding 帧；真实 Chromium
  引擎 + 真 TLS H2 plain WELCOME 与带 Padding 正控由复核记录 PASS。独立复核指出 `paddingDisabled`
  只在 `Handshake` 设置，直接 `DialEarly` 不调用 Handshake 仍旧行为；生产 `prepareNaiveTunnel`/
  `DialContext` 都先 Handshake，该边界成立。第一次只复用 DF04 原生产物的 run `50697353301`
  被 publish 的 `validateNativeRefreshEvidence` 拒绝；真实重建五目标 run `50697913241`
  （head f05d，publish true）也失败——`android_amd64` native bytes 与 origin/go 相同，重建同样
  过不了通用门禁。之后 cronet-go 增加显式 `go_only` 模式（默认 strict 不变，`--go-only` 默认
  false；workflow `go_only` default false 且要求 profile jiejiebox/publish true/reuse_run_id；
  核对五 native bytes/SHA==git blob origin/go、保留全部 29 旧 lib 版本/文件、不 overlay），
  独立复核 net-r23 PASS，main 推到 `0419d737`（f05d→0419）。run **`50700096671`**
  （head 0419d，reuse 50697913241，go_only=true）**publish success**，go head
  **86ab484d435f**（build `782738344ee5`）。**a5d150719d 已消费**：root/all replace→86ab，
  source-lock/deps/pin-runs/gosum 更新；29 native lib replace pins 与 native module_shas 未变；
  旧 go tip `01801c0821fb` 归档为 `archive/go-previous-01801c0821fb`；独立 consumer review PASS
  a5d，tagged naive tests `go test -tags with_naive_outbound,with_purego ./protocol/naive` 记录
  PASS 2.564 s、root build/tidy/list/verify 记录 PASS。仍不是最终生产发布；真机/真实网络未验。
- **P3-FX/quic-admit / Q05 整改（140b637105 快照）**：真实 TUIC/Hysteria2 `trafficclass` 等待者
  在共享 offer 中丢失 caller context/取消阻塞的问题由 sing-quic **e70ba9003b00** 修
  （newOfferContext values/共享 offer client ctx/waiter cancel；Round41 独立复核 PASS；
  c67d5c4d03 消费到 root/test）。主仓协议闸：`dfc0484963`（fb20 主仓移植）改 context-aware
  one-token gate 让 waiter 自身 ctx 可结束；`140b637105`（d55 移植）修复 acquire 与
  handoff 之间的已取消 caller/已关闭检查。Q05 原测试 e60→`81ccb17a5d`，共享耦合/饱和测试
  `f0531a746b` 均进入当前树；Q05 current candidate prod 12.264 s/count3 36.496 s/race16.467 s
  PASS。test/主仓源码改动不写最终通过；后续候选仍待 final。
- 未修/未证：padding-type-request 被 Go 服务端忽略（既有）；client padding 字母表/fingerprint；
  畸形 CONNECT authority 判 valid；H2 response-only halfclose；`0(nil)` 旧观察；官方 Naive/Caddy
  binary、H3 runtime、fuzz soak。不要用这组单测/loopback 宣称全 Naive parity。

## 4. TrustTunnel

- **H3 reset/半关闭时序**：`991e22cb` 初修，`e5950cf` 重新设计（保留 `context.Cause` 的
  `*quic.StreamError` 与 `ErrStreamClosed` 区分、`SetReceiveFinalSizeCallback`/raw state peek）。
  独立复核 `e5950cf` REJECT：正常 Write 持锁时 `TryWriteAll(nil)` 返回 `quic.ErrWouldBlock`，被误判
  peer reset 并取消健康 ctx。`a30758fb` 最终只把 `*quic.StreamError` 当 reset；
  `isQUICStreamResetError` 统一用于 `isPeerResetLocked`/`sendStreamDone`/`receiveTerminal`，竞争
  最多 40×1 ms 重试后继续/peek，`ErrStreamClosed`/nil/其他不当 reset；真 reset 立即取消。
  测试覆盖 reset 早到回调迟到、本端 FIN 后 peer reset、A reset 后 sibling B 4KiB 与同连接新
  CONNECT、普通 FIN+8MiB streaming Write 中 ErrWouldBlock 不误取消（真实 H3，旧红→新绿）。
  独立复核 `a30758fb` PASS；未闭的是 unread request body reset + handler 不读时取消延迟。
- **F2 UDP payload cap**：`MaxClientPayloadSize(appName)=65434-2*len(appName)`；大于报本地
  `errFrameTooLarge`，服务端 decoder 保持宽容有界；`appName` bytes（空/é/é*127/非法 UTF-8/255/
  >255 拒绝，WriteTo/WritePacket 边界）测试。官方 v1.3.1 Linux binary 9 B appName：65000/65416
  echo；65417 丢弃随后 100 回包失败→修后本地拒 65417，下一 100 仍回包；大 payload 中继不再失步。
- **C 面**：`_udp2` 容量/回收（3 streams cap2，third reject，关首流可重试）；H2 SETTINGS header
  65536/H3 MaxHeaderBytes 65536（24×60KiB 接受、66KiB 拒绝；H3 过大仅流/连接继续）；H3 默认
  `MaxIdleTimeout` 600 s 且 client 无 keepalive，静默活跃流会失去 carrier，H2 在活跃流清 deadline
  （测试把 serverIdleTimeout 缩为 500 ms）；活跃收发两者保持。403/404/405 未知非重试、407 显式
  认证；`_udp2` 一 PacketConn 一 stream 的差异列产品限制，未改。
- 互操作：真实官方 endpoint H2/H3 `_check200`/TCP 64KiB echo/4 并发/UDP 4096/半关闭/错密码 407
  大多 PASS，**唯一未过**是官方 C++ client H3 halfclose 后等响应 EOF 5s 超时（上游 FIXME；不能
  证明 Rust server 根因）；`fuzz20s` 记录 542266/228363 execs 等；ICMP/HTTP1.1/403-405 归因、
  真实外网未验。主文见 [trusttunnel-transport](../../modules/trusttunnel-transport.md)。

## 5. XHTTP

- 提交：`9bd765b80f`（首批四修）→`16a306d7dd`（会诊整改）→`e884fe7e0b`（仅测试 race）。
  最终生产代码与 16a 相同，但只有 e884 复核 PASS 覆盖测试竞争修正。
- ① deadline generation + late body：过期不可逆 teardown 本地关闭且只释放一次，旧 timer 回调不误杀
  新期限；三模式测试 + 24 轮 setupReader/setPast 竞争。② session UUIDv4 crypto/rand/自定义
  无偏采样；重复字符 `session_table` 拒绝。③ packet-up 上传轮换：CAS 预留、按实际 exchange
  `noteSuccess`、drain 期间 refcount、取消无 lease、ack 丢失不盲重发、session 序保持。
  ④ `awaitRaise` 上传拒绝优先于 adopted/created，GET 早 200 后迟到 403/400 双方收到且只释放一次。
  ⑤ `x_padding_bytes max=0` 归一到 100–1000（Xray 默认）；0-0 显式保持。
- 证据：官方 Xray v26.9.30 b26a91d 的 TLS H1/H2/H3×四模式 12 环境 24 次 0 fail/0 mismatch；
  packet-up xmux rotate hMaxReq5 40 pingpong 2 次 0 fail；作者 full 30.318/race 32.438 等；独立
  复核 e884 focused PASS，race generation count10 等。边界：未证真实丢包/乱序/REALITY 重跑/CDN/
  物理 NIC 切换/长期/恶意 server/移动。O1（stream-one/up 上传 adopt 才 raise vs 真 Xray GET 立即
  200）严格修会失败现有测试，**保留待产品裁决**，不算已修。主文见
  [xhttp-client-transport](../../modules/xhttp-client-transport.md)。

## 6. Mieru（安全默认）

- **F1 HIGH**：SDK UDP metadata 用随机 nonce 后 payload 又用同 key/nonce → 同 32 B keystream 与
  Poly1305 one-time key 重用；wire 捕获验证 `C_meta XOR C_payload == P_meta XOR P_payload`；完整
  forgery PoC 未做但 HIGH 成立。Codex `560afaf9` 裁定：**默认禁用旧 UDP carrier、保留已验证 TCP**，
  旧 UDP 仅显式 opt-in +风险告知；新安全 UDP 以后独立验证。内核 `c66cea2f`/`a772f7a1`+SDK
  `834596bf`：`allow_insecure_legacy_udp` 默认 false；`transport: udp/both` 和包含 UDP 的 fallback
  构建/运行时拒绝；只有出站与入站均显式 true（SDK `AllowInsecureLegacyPacketNonce`）才启用；
  日志 `INSECURE`；热更新/自动 fallback 不重新启用坏路径；F1 默认隔离**不是**安全 UDP 修复。
- **F2/F3（中）**：RTO math 的纳秒截断→统一 `packetTxTimeout`（`c0d2884`）；RTT 采样加 Karn
  （仅 `txCount==1` 采样），由独立复核 PASS。上游 4ebaaae 合并丢失 44524e3 的 ARQ 重构后果
  （R1）未回滚，旧 ACK/window/wrap/replay 等 R2–R6 部分仍未修/未做利用；本轮只宣布默认禁用
  后旧 UDP 不再在默认发布路径上，不宣称 ARQ/协议安全已完成。
- 范围：`docs/fork/mieru-udp-carrier-safety{,.zh}.md`（d0fb4c51 补齐 Scope boundary）说明
  `NewPacketUnderlay` 绕过默认门控；`rebuild` 参数/配置/默认路径由 `option/mieru.go`/
  `protocol/mieru/config.go` 校验。证据：SDK 默认安全/文档复核 PASS；内核临时 modfile 红绿；只有
  loopback/单测，无真实 mita 外部互通。主文见 [mieru](../../modules/mieru.md)。

## 7. 经典协议、Shadowsocks、VMess/VLESS、AWG、sing-quic

- **Trojan**：不再用已配置 key 前缀试探；`hasPossibleKeyPrefix` 仅按公开 lowercase hex 字符集。
  最终 `846187ef` 复核 PASS；`6aac1fd`/`332b0398` 是已证 prefix oracle 的负例。
- **`sing-vmess` 0fd6b495**：Vision 短分片/大读 EOF、VMess AEAD/legacy 短读、AEAD nonce 65537
  耗尽 `ErrAEADNonceExhausted`（65536 次后下一条拒、不回绕）；旧 `b3efd954`/`8aead6fb` 被退回。
  旧 peer 边界断流是接受的安全代价；真实官方 Xray 全矩阵未重跑（旧审计只 loopback/temp modfile）。
- **`sing-shadowsocks` 22b76cd**：replayFilter check-add 移到完整认证后，避免未认证 salt 污染；
  `sing-shadowsocks2` 0683bfcb（独立出站包）：ShadowStream 明文拷贝、shadowio 写锁、
  2022 lastRemoteSeen 首会话、readResponse 头释放；`05ce48a9` 审计树含 local replace 不可发布，
  发布 `0683bfcb` 9 文件与审阅树 byte-identical。两者不能互相替代。上游 dev `46f0d2` 保留 tag。
- **`wireguard-go` 20c14314**：AWG3.1 random_trailers/hybrid 握手长度分类；先 unmask 全候选再
  按 MAC1 选 classical/hybrid，transport 只 unmask 16 B；真实 Device channelBind e2e 5/5 绿、
  `isHybrid=true`/hybrid wire；bad classical MAC1 拒；Windows/WSL/full/race/vet PASS。残余：UAPI
  两次 atomic 切换瞬态单包丢；无物理 UDP/外部 AWG/1000x 压力；大 unmask CPU 只记待优化。
- **sing-quic `1de6b458`**：TUIC 0-RTT 等待 HandshakeComplete 再开认证流；三协议 CloseWrite
  与 `serverConn.CloseWrite`；TUIC 乱序 fragment pending（session 255）首地址到回灌；Gecko
  2048 读缓冲；Brutal cwnd 按官方 maxDatagramSize 下限、CanSend `<=`；独立 PASS。`aded273a`
  补 H2/TUIC fragment 容量、`616b6cc0` 扩 H1；详见
  [receive-budget-and-memory-gate](../../modules/receive-budget-and-memory-gate.md)。未闭：Realm
  STUN 失败不重试、TUIC 预认证 fanout、`fragmentTotal<=1` bypass、无 `udpConnMap` empty-session
  hard cap、真实 H1 攻击压力；无外部 H1 真实互操作全矩阵。

## 8. 依赖/最终门禁与未验

- 13 条 go pin / 16 条总 pin 见 [child-repositories](../../modules/child-repositories.md)。
  新 fork `sing-shadowsocks`、`sing-shadowsocks2`、`sing-vmess` 需按 pin 消费；`sing-shadowsocks2`
  的 dev 对齐 `0683bfcb`（`f035e82641` metadata）；`fbf38d4e6d` 只把 Release contract run
  `50696549302`（head 0ae，同 lock）记入 `pin-runs` parent_runs，offline check-pin-runs PASS
  只覆盖该 run；fbf 的 Verify/最终 CI 未定（报告 05）。
- **Cronet 四层（fe13 候选已消费 Go-only）**：源码 f05d + main `0419d737`（go_only 模式）→
  go 发布线 `86ab484d435f`（run 50700096671 success，root canonical
  `v0.0.1-143.0.7499.109-2.0.20261221003209-86ab484d435f` / all `v0.0.0-20261221003209-86ab484d435f`）
  → 内核消费 root/all `86ab484d435f`（a5d；root require 记 build `782738344ee5`）。原生构建仍
  DF04/Round13 run 50623688057：五目标 42b76a07535c、其余 24 956013155a1e（29 个 module_shas
  不变）；旧 go tip 归档。完整四层表见 [child-repositories](../../modules/child-repositories.md)。
- 平台/真实环境、长时间/攻击压力、外部官方 peer 全矩阵、物理 NIC/TUN、移动/Doze/真机：均
  `UNVERIFIED`；**三类提前源码审仍有效**但无最终整项目终审、无正式版本页/发布事实；当前文档
  仅候选知识（0.1.66 版本页/公告仅 DRAFT），final SHA 之后需再更新。
