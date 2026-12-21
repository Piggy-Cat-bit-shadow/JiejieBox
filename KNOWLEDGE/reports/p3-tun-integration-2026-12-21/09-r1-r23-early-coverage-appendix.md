# 附录 09：P3-TUN r1–r23 早期修复与覆盖回填（补 02/06 的覆盖缺口）

> **v0.1.66 已正式发布（2026-12-21T11:14:32Z）**：annotated tag `v0.1.66` object `fced0a9816ad40e7441543ff93926f5421da440b` → peeled `1d022440784ca5c19917b4c08907950f2a0dd052`；Kernel release run **50782264159** success；GitHub Release 非 draft/非 prerelease，**11 项附件**。正式版本页见 [releases/v0.1.66.md](../../releases/v0.1.66.md)，发布事实见 [ci-release.md](../../modules/ci-release.md)。Satelite v0.1.66 已公开发布并回读（run 50788976756 success；Release 2026-12-21T11:39:02Z；5 附件；app 0.1.66/code78；client 67c3b9e）；TestFlight preflight 50790918802 + upload 50791347628 completed/success（iOS 与 macOS 均已上传，build 202612211133；SFI 11:41:25Z/SFM 11:48:11Z）；仅上传层已验，Apple-side processing/TestFlight 内部测试组未确认；以下 140b/596 段是发布前历史过程，以本公开事实为准。

> **140b 快照**：本附录已随 KB 分支 rebase 到 `140b637105f867f8227f31b8080a891b99d71ace` 整改快照（596 后 Dashboard/F10/Q05/P3-FX 整改）；早期覆盖结论保持不变，最终 candidate/CI 仍待重新固定。

> **覆盖对象**：P3-TUN 的 Round24 深审之前的 r1–r23 轮次（2026-12-19～12-20，含首轮独立研究、
> Codex source-review 1–5、带编号的 F/T/Q/C/M/TUN 分面、Android 重绑和 Cronet/Naive 原生工作）。
> 本附录的口径是**知识回填**：把已存在的报告、台账和结论归并成可查矩阵，**不是**本知识提交重跑
> 了历史测试，也不是把历史修复再次称为「物理已验证」。逐项证据等级见下表。台账早期段用主题
> 标题而非连续 r 编号记录，故本页按代码族/模块索引；不把题名式标题硬映射成不存在的轮号。
>
> 目标快照：`596272a1acf77d46fab3a60690ce5eeeff640e08`（**596 最终候选；其树内容 = 605 代码树 +
> KNOWLEDGE 文档**，仍在未发布候选阶段；后续若出现 Dashboard/F10/Q05 整改的新候选，本附录的
> 早期覆盖结论保持适用，只需在页首改候选坐标）。最终 CI/绑定等当前事实见 05/06 与 append 段落。

## 1. 来源索引（复用原始报告，不复制海量正文）

| 来源 | 位置/标识 | 本附录如何使用 |
|---|---|---|
| 唯一实时台账「第三专项」段（早期轮次） | `C:\Deepseek\.codex-collab\JiejieBox-全仓上游吸收与正式消费-2026-12-17\执行状态与验收台账.md` 约 1685–2513 行；之后 Round24 起为另一段 | 为每个代码族取根因、修复、红绿、未证边界与 run/commit 指针；本页不是其逐字副本 |
| r23 覆盖缺口复审 | `C:\Deepseek\.tools\absorb-20261220\codex-r23-gap-review.txt` | 提取 r21–r23 的 Buffer/协议/数据面/主仓「范围驱动」复审主题和第 10 节未证清单 |
| Codex 深度裁决 | `C:\Deepseek\.tools\absorb-20261220\codex-depth-adjudication-round9.txt` | F/T/Q/C/M/TUN 各分面的「已确认—仅本地—须再复核」边界；禁止外推为整专项通过 |
| 最终验收要求总清单 | `C:\Deepseek\.tools\absorb-20261220\FINAL-REQUIREMENTS-20261221.md` | 用户要求的八维、状态链、模块覆盖矩阵与 §F 知识归档要求；本页按此结构落表 |
| 交付分母/状态快照（历史） | `C:\Deepseek\.tools\absorb-20261220\p3-denominator.json` | 用作初始叶键索引（143 项）；它是 2026-12-20 的状态快照，后续最终逐键结算以 lead 的最终台账为准，本页不把它冒充 596 的最终分母 |
| 外部日志/审核原件 | `C:\Deepseek\logs\lane-*`（sing/tun/f03/f04/f05/f08/f09f10/mieru/q02/q03/q04/t03/trusttunnel/ui-review/integration-review 等）；`C:\Deepseek\.tools\absorb-20261220\codex-*` | 本页只保留路径/标识，不整篇搬运；需要复核时按对应 lane 与台账标题回查 |

**交付口径**：`已回填` = 该 rows 的早期行为、根因/反例、修复提交/消费 pin 与未证边界已在本页与
对应模块有索引；`已消费` = 该修复进入后续主仓源锁/pin 的链条；`已复核` = 有作者红绿或独立
review 的台账记录（仅所引 SHA）；`UNVERIFIED/环境` = 未在本机做物理验证。**没有任何历史
环境项因本知识回填而被改称 PASS。**

## 2. 逐仓 / 逐模块覆盖矩阵（r1–r23 早期范围 → 605/596 最终快照的消费链）

| 仓 / 模块（早期键） | r1–r23 深审覆盖与代表根因 → 修复 | 反例 / 独立复核与不变量 | 最终消费证据与当前边界 |
|---|---|---|---|
| **sing**（F01；Round9/21–23 三支 Buffer/Network/Control） | 「复制/批量/流控/资源」三支：Write/WriteString short error、ReadFrom n、WriteRune UTF8、Release CAS、bufio 批量 PTB 逐包 delivered/mask/fallback 释放、pipe 流式 ack/deadline/varbin 极值、UDP NAT headroom 短写漏释放；SOCKS/HTTP idle prune/refill、认证 ctx/timeouts、SOCKS4 失败帧/IPv6、BindContext、XFF/hop-by-hop、UDP Assoc 泄漏；control 空组/`Uot >65535` 短 buffer 三入口 drain、malformed server conn、domain panic、Cache CloneTo/Clear、IPv6 zone、Linux OOB 短 cmsg、DialParallel/Serial、uot/ntp。r23 复审又抓 buf 短写漏放 `udpnat p.data` 与 control single-address fastpath 并二次红绿。早期修复含 `c11a010d`/`439ae1e`/`ce901ea` → r23 pin `0b4022f6` | 原 `Codex source-review1` 保留部分边界；独立 `lane-review-sing-r23` 三支 PASS；后续 retest 记录在台账；未审/未证：全局真实设备、长期压力、部分 control 平台路径 | 当前主仓 source-lock `sing c9c5041cf36b`（高于 r23 的 pin，修复血脉包含在前）；主仓「受影响包 PASS」是消费记录不是设备证明；见 [buffer-ownership](../../modules/buffer-ownership.md)、[path-selection-validation](../../modules/path-selection-validation.md) 与 04 |
| **sing-tun / TUN**（F02；TUN-A01–A10、B01–B08） | **A01–A10**：TUN 设备关闭/重开、read pool/generation、MTU、UserHandler DNS 身份、flush/handoff 等 10 项（`d31d8d154d5`，母修与回归，10 FAIL→10 PASS）。**B01–B08**：Linux/Windows/Darwin UpdateOptions 事务回滚与同值重试保留所有权；UDP 声明长度截断和短头安全；System/Mixed/GVisor 启动/关闭锁与可重入；AutoRedirect fallback 的 live DNS backend；Darwin AF_ROUTE 持久 socket/退避/Close join；Linux implicit/owned policy route 回滚（`a8ccf1d`、`5656365`、`af024a1`、`d4ee024a9f61`） | WSL 真 userns/netns 红绿：B02 外部同 priority/table 保留、B04 强制 fallback IPv6 DNS、Linux owned on-link policy route 恢复；独立 source-review5 `a57b1286` PASS；B08 及真特权网卡/长期压力明确未证 | 早期最终 pin `d4ee024a9f61` → 后续 `712e493bd4f2` 被当前 596 源锁消费（`sing-tun`）；受影响 `transport/tun,adapter,device,libbox` 测试见台账；真设备边界保持见 [core-lifecycle-runtime](../../modules/core-lifecycle-runtime.md)、[packet-destination-guard](../../modules/packet-destination-guard.md) |
| **quic-go**（F03） | 数据报/半关闭/FIN/RESET/STOP_SENDING/回收、流控窗口、丢包重排、GOAWAY 旧流、UDP 批量所有权；代表提交 `448d0890`（wire/owned/datagram 批次）、`e8638301`（`releaseUnconsumedFramesLocked`/RESET 降级释放、terminal err 修复）、`f77466c5`（pooled frame 早丢弃泄漏修复后复核抓 double-PutBack→gap-limit 提前，随机排序/截断 parser attacks） | `lane-f03` 红绿、独立 node/race、源码复核；明确未证：CancelRead/RESET 后 frameSorter 依赖 GC、Session 0RTT、真实设备丢包 | 当前主仓 pin `f3bd87da0d70`（在 r23 系列之上）；主仓 QUIC/h3 受影响包消费记录见 04；见 [masque-connectip](../../modules/masque-connectip.md)、[buffer-ownership](../../modules/buffer-ownership.md) |
| **sing-quic**（F04） | QUIC Options 一致性/三协议共享包尺寸 ceiling；关闭后 queued datagram/defrag/readDeadline timer 回落、>255 fragment uint8 wrap、writePackets(nil) error；0-RTT/半关闭/旧 owner 清理/分片预算。早期 `d7e6ee9c`、`a3d8bd34`，后 `616b6cc0`（最终 pin） | 作者 full/race/vet + `lane-review-net-r23` 独立 PASS；真实 UDP 长时/设备/跨 NAT 未证 | 596 主仓 pin `616b6cc04f0a`；协议相关主仓包在最终候选前多次受影响回归（05/04） |
| **uTLS**（F08） | TLS1.2 完整握手/恢复/显式二次 Handshake fastpath（`caba6d12`）；TLS1.3/HRR/ECH/Reality 握手记录与 ALPS；SessionCache LRU 驱逐活会话修正（`c6684e03`）；`03a9c84e` Reality 记录边界/容量。报告记录 HRR cookie 假设被证伪、仅 test 的发现，不做「已修 bug」 | 独立复核接受；raw ClientHello/Reality/QUIC TLS targeted/full/race 记录；未证：ECH+HRR+PSK、真实 Chrome 与平台网络 | 596 主仓 pin `c6684e030883`；见 [tls-handshake](../../modules/classic-protocol-audits.md) 相关段与 04 |
| **wireguard-go**（F05） | Bind.Open/Close/Update 回滚、lease/ErrRebindRequired 单 owner；AWG3 头/填充/解包、sticky-src 并发（`520bd60b`）、`36fe54da` 阻塞 TUN Read 前取布局导致首批 AWG 包 drop（read 后取当前 layout）、ReadBatch(n>0,err) 丢包/负 n panic（`6908cf07`） | 真 loopback 两 peer/batch128/交错/短尾/IPv6、压力 parked writer；WSL 注入红绿与独立 review；B08 同族未闭与真实 GSO/设备保留边界 | 596 主仓 pin `20c14314dacf`；受影响 `transport/wireguard`/protocol 回归见 04/05 |
| **Mieru**（F07/M01–M05） | `d99cd7ad` Close/publish gate、pending reservation/rejected transports；`e0d4ec59` shared mode resolver/fallback alias；`c2312f21` 单飞 primary early recovery probe；`864f8f17` PacketUnderlay Close 顺序/迟到失败不误杀 sibling；`576fa80c` Deadline join 边界；`77a082f` int32 ARQ seq wrap/窗口；`c03c500` TrafficPattern MaxLen、Store afterStart。M03/M04/M05 对应根因与红绿见台账 | 真实 UDP close/共享 underlay 红绿；独立 review PASS；未闭：新安全 UDP（Round26+后才修）/全 ARQ 长期、真实设备/对端 mita 未证 | 596 主仓 pin `834596bf16f7`（在早期 pin 后继续升级）；见 [mieru](../../modules/mieru.md) 与 04；不要把早期 M04/ M05 记录当当前新安全 UDP 完成 |
| **AnyTLS**（F06） | SessionPool 创建合并/复用/淘汰、StreamMap ABA 与 2^32 回绕边界；`41c2692a` CloseWrite after peer FIN；`f4dbfa2` shared creator ctx/write deadline/session ID 不复用/16MiB padding cap 等；PASS 接受边界 | `lane-anytls-audit` 报告与复核；未证：2^32 极端关闭、每次 UpdatePadding 重获 16MiB、handshakeAccess 非 deadline-aware | 596 主仓 pin `71fe2dcbcf16`；见 04 与 classic-protocol-audits |
| **TrustTunnel**（T01–T04） | T01/T04 真实 loopback H3/H2 CONNECT/echo/502/407/旧 H2 stream 恢复；T02 `8508fe0→312c90a5→c47a7dd5`：trial promotion 只接受 200/_check200；未定级 trial CONNECT 失败按代 cooldown，防每 demand 重试；T03 `bb3d7e88` 纯测试 health_check 全链、fresh≈15s/stale≈3s/recent15s、pending/unanswered、并发慢 CONNECT、silent H3 fallback 等 | 真实 loopback/scripted H2/H3、独立复核；官方 H3 client half-close EOF 5s 与真实外网未证（Round26+ 仍保持该边界） | 早期 SDK/主仓 pin 见 04；当前 596 代码下的 TrustTunnel 契约/未证保持见 [trusttunnel-transport](../../modules/trusttunnel-transport.md)、04/06 |
| **MASQUE / Q01–Q05** | Q01 `9b4a603→9dc253ee` setup deadline token、初始写取消/SetWriteDeadline、迟到配置补偿；Q02 `6d870b76→9ded0341` outer1200/inner1280 真实 DATAGRAM TooLarge typed geometry failure→当前精确 conn H3 backoff→下一 demand H2；Q03 `eb0009ba` `carrierSessionLocked` revoked/suspended generation 拒绝与迟到 ICMP/PTB 释放；Q04 `e6415587/b04a3768/77d43804` address withdraw/readiness 顺序、retired owner 注册竞态；Q05 `fa989a54` H3/H2 跨代长流测试仅 p3-q04-core 未进最终树（其等效覆盖/后续审计边界由 lead 最终处理，本附录不当作 final PASS） | Q01–Q04 真实 H3 loopback/race/独立复核记录；Q05 标记「不在 final tree 的测试」；真实 TUN/外网/切网未证 | 当前 596 源锁 pin 与 [masque-connectip](../../modules/masque-connectip.md)、04/06；禁止把 Q05 旧实验写成本候选通过证据 |
| **主仓 DNS/FakeIP/RuleSet**（Round22–23） | DNS 负缓存绕 checker、Reset dialPath、Store.Close cursor、tail 旧刷新覆盖串行 socket response.Id/question 污染、FakeIP 耗尽 cursor 回绕别名、AcquireFresh stale 跨 Reset、LocalRuleSet close 后 reload、watcher 并发、Store.Start 吞 reset/retire 错、conn+err、TXT/MX type 等 **12 fix**；对应永久反例/红绿见 `lane-main-dns...` / `codex-r23-gap-review.txt` | r23 复审补同类与攻击；之后 r24+ 又做 DNS 深审（7115f2db 等，见 04 与 Round24 台账）；最终 596 的 [dns-demand](../../modules/dns-demand.md)、[packet-destination-guard](../../modules/packet-destination-guard.md) 记录其延续与闭合。**本页不为未逐条重列的两条提交杜撰 SHA** | 主仓源锁/最终候选消费；12 fix 的逐条 SHA/日志按台账 r23 段回查。此组早期修复不是 final 整审通过 |
| **主仓 route/dialer/http/策略/XHTTP**（r22–r23） | 7 fix：H2 fallback/直连 H2 失败 body 泄漏、route sniff 取消 16KiB buffer、XHTTP CloseWrite、跨 host redirect 重注凭据、packet handoff 不重试 replacement、stream-up 上传 fail 不取消下载等；机制契约见 [path-selection-validation](../../modules/path-selection-validation.md)、[xhttp-client-transport](../../modules/xhttp-client-transport.md)、04 | 受影响测试、race/攻击和随后 Round24+ XHTTP 增补；真实 CDN/长期/丢包乱序未证 | 596 源锁消费；XHTTP 后续 e884fe7e 等 pass 已在 04；不把早期修复当当前全部 |
| **主仓传统协议/跨机制**（r22–r23） | 12 组协议修复：SSH streams/count/ctx/channel 半关闭、VLESS tripwire/错误路径 carrier、VMess/Trojan 泄漏、SS SIP003 生命周期、OpenConnect JudgeFlow nil panic、SSTP serverIsDomain 同根、IKEv2/Naive/Tailscale/TrustTunnel domain、OpenVPN domain UDP metadata、主仓 SOCKS pool lifecycle；3 跨机制：cachefile cache_id DeleteBucket、Origin CA rollback last-good、TLS ResourceGuard 直握手/retry 准入；真实五机制与 3 秒攻击记录 | 台账记录为作者/独立复核范围；后续 r24–39 又有专门深审（04）；没有物理设备/全外网。未证项：TFO deadline、networkStrategy 无锁、XHTTP padding/entropy、URLTest迟到、ARQ wrap、WG Bind.Send lock 等（原样保留为边界） | 最终 596 的 [classic-protocol-audits](../../modules/classic-protocol-audits.md)、[outbound-provider](../../modules/outbound-provider.md)、04/06；本页不重抄所有 12 组的 commit，只给台账索引 |
| **Android / Apple / Desktop / Dashboard**（C01–C06） | C01 `41ddb646`：direct RPC snapshotPart 分片完整性、libbox snapshot.complete 空 events 提前返回、sequence gap resync；Android C02 编译/状态修复 `d4a3e4f6`、`2f210366`、GroupSelectionLedger（旧 pending/applied、generation/requestId）；Apple C03 `c36c4cba` shared ConnectionListState 权威空表/代际；Dashboard C04 `3b6d4eea`：resync budget、startedAt Box identity、applied overlay、scope/selection；Desktop C05 `26a6eb2a`→`55e2f960` DaemonScope/GetStartedAt/TraySelection | Android JVM 16/16 与编译，Apple 64 tests，Dashboard 140 tests，Desktop 93 tests/tsc/build；真机/Gradle consumer/Electron E2E 未证（环境边界） | 596 最终源锁：Apple `c36c4cba59af`、Desktop `55e2f960a625`、dashboard `3b6d4eea410b`、Android **`af094c33ed02`**（a9f4fa rebind 到 ce497 producer；旧 r1–r23 d4a3 pin 已被替换但状态修血脉传入）；见 04、05、06 |
| **Cronet / NaiveProxy（F09/F10）** | F09：`1965ba8e` trackedNaiveConn/lifecycleMu/dialEarly Close 等生命周期、`614ab612` native `Destroy()` 返回判定/参数范围、F10 窗口 top-up/clamp 独立公式与反例（`5214979c`）；`493...`/`672...` 等旧受检生成见台账；F09/F10 当时明确 native 旧 DLL/新源码非同代。后来的最终收口是 r24–r29 Go-only：main `0419d737`→go `86ab484d435f`、run 50700096671 success、root/all pin 86ab、29 native libs 不变、a5d consumer PASS | 早期独立 review 结果与失败 native 重建故事（50697353301 metadata-only 拒绝、50697913241 android_amd64 bytes 相同）保留为负例；最终 native/Cronet 四层见 [child-repositories](../../modules/child-repositories.md)、04、05；**不能把早期 native DLL 当最终产物** | 596 当前消费 Cronet root/all 86ab (a5d)；最终 Cronet 四层与成功 run 见 04；正确历史口径：r1–r23 提出/发现了 F09/F10 问题，最终消费/验证在后续轮次，不是早期直接发布 |

**环境边界（不是文档缺口）**：真机/真 Android/Apple 设备、macOS native-TUN、物理网卡/移动切换、
真实外网或第三方 peer 全矩阵、长时/恶意 peer/压力、平台原生特权数据面等仍为 UNVERIFIED /
BLOCKED_BY_ENVIRONMENT；台账的 local/WSL/loopback/替身/受控 DLL 不可升级为设备证据。这些边界
在附录和 06 都单列，未被「已回填」掩盖。

## 3. 关键反例/根因 → 修复 → 最终消费索引（最常被问的条目）

| 反例/根因（可复述） | 代码族 | 修复提交 / 早期消费 | 后续最终消费或当前状态 |
|---|---|---|---|
| `udpnat p.data` 短写漏释放 / control single-address fastpath 逃逸（r23 初审漏） | sing | r23 二次红绿修（台账 r23 段；pin `0b4022f6`） | 596 当前 pin `c9c5041cf36b` 包含进展；模块 buffer-ownership/path 已记不变量 |
| TUN UpdateOptions 失败后同值重试跳过未安装规则/路由，回滚误删并发 route | sing-tun | `af024a1`→`d4ee024a9f61`；Linux/Windows/Darwin 事务 undo；WSL 真内核 | 596 pin `712e493bd4f2`；模块 TUN/core-lifecycle 记录合同与未证 |
| B05 UDP 声明长度忽略/短头越界；B02 owner tag 与外部同 priority rule 被清 | sing-tun | `896cc03`/`6f36836`；`a8ccf1d` 等；WSL userns 真内核红绿 | 同上；不把 WSL 当物理网卡 |
| AWG 首批包在阻塞 read 前取旧 layout 被丢；sticky-src 并发 race | wireguard-go | `36fe54da`、`520bd60b`、`6908cf07` | 596 pin `20c14314dacf`；04 最终重审仍保留 B08/真实 GSO 环境边界 |
| quic-go 早丢弃 pooled frame 泄漏/二次 PutBack；RESET 降级释放/终态错误 | quic-go | `f77466c5`、`e8638301`、`448d0890` | 596 pin `f3bd87da0d70`；04 |
| Mieru primary 恢复不可达（secondary cooldown 时 primary 已恢复却不再拨）、PacketUnderlay Close 顺序 | Mieru | `c2312f21`、`864f8f17`、`77a082f` 等 | 596 pin `834596bf16f7`；04/mieru |
| Q02 outer1200/inner1280 几何 TooLarge 只格式化错误、下轮 H3 不可用且不 fallback | MASQUE/Q02 | `6d870b76`、`9ded0341` | 596 pin/04；后续 Q05 测试缺口由 lead 最终处理，不冒充已验 |
| Q04 地址撤回时 Ready 仍 true/旧 owner 注册迟到 | MASQUE/Q04 | `b04a3768`、`77d43804`、`9b50bce` 等 | 596 pin/04 |
| TUN-A / Android generation 旧回调/旧选择回执污染新代 | sing-tun/Android | A01–A10；`d4a3e4f6` GroupSelectionLedger；`2f210366` | 596 Android `af094c33`（Android rebind）+04/05 |
| FakeIP 耗尽 cursor 回绕别名 / stale AcquireFresh 跨 Reset | 主仓 DNS/FakeIP | r23 12-fix 区间（台账索引，不杜撰条目 SHA） | r24–r39 guard 最终闭合见 03、04；596 源锁 |
| F09 提前 activeConnections.Done 释放 / dialEarly 与 Close 竞态；F10 top-up 窗口未覆盖 | Cronet/Naive | `1965ba8e`、`614ab612`、`5214979c` 等（当时未生产消费） | 最终 Go-only 86ab 消费；早期 native 层不等于最终；见 04/05 和 child-repositories |

## 4. 已有正式模块合同（不是新裁决）与回填落点

- 逐数据报目的地/FakeIP 归属：[packet-destination-guard](../../modules/packet-destination-guard.md)、[INVARIANTS](../../INVARIANTS.md)。
- TUN 生命周期/close/update/rollback：[core-lifecycle-runtime](../../modules/core-lifecycle-runtime.md)、[path-selection-validation](../../modules/path-selection-validation.md)。
- DNS/规则/策略/FakeIP 生命周期与 generation：[dns-demand](../../modules/dns-demand.md)、[outbound-provider](../../modules/outbound-provider.md)、[receive-budget-and-memory-gate](../../modules/receive-budget-and-memory-gate.md)。
- 协议与 transport：[masque-connectip](../../modules/masque-connectip.md)、[trusttunnel-transport](../../modules/trusttunnel-transport.md)、[naive-http-transport](../../modules/naive-http-transport.md)、[xhttp-client-transport](../../modules/xhttp-client-transport.md)、[mieru](../../modules/mieru.md)、[classic-protocol-audits](../../modules/classic-protocol-audits.md)。
- 依赖/四层消费：[child-repositories](../../modules/child-repositories.md)、[ci-release](../../modules/ci-release.md)。

本附录不是规范变更，不另立新不变量；新增的是**可查的早期来源覆盖索引**，避免读者把 r24–r39
的详细正文误当成整个 P3-TUN 的完整历史。原台账/报告仍为外部工作证据；本知识提交只验证
自身的格式/引用，不重跑历史测试。

## 5. 覆盖自查结论

- r1–r23 的**研究主题、修复批次、独立复核/红绿、反例根因、最终消费链**已按代码族回填到本
  附录；`02`/`06`/`07` 中原「更早轮次未逐模块回填」的覆盖缺口文字改为引用本附录。
- 仍明确保留的缺口是**环境/物理验证边界**、`Q05` 旧测试不在 final tree 等**证据边界**，以及
  lead 最终台账逐键对账/后续候选整改（不是本附录能代替的）；这些不写成 PASS。
- 最终 596 快照的 CI/绑定/最终审状态以 `05`/`06` 的当前段为准；候选若再变动，只改顶部坐标与
  最终段 append，本附录作为固定来源覆盖表不需要重做历史重跑。
