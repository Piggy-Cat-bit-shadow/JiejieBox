# DRAFT — v0.1.66（P3-TUN 综合修复候选；**未发布，不是正式版本页**）

> **SUPERSEDED**：v0.1.66 已于 2026-12-21T11:14:32Z 公开；正式版本页为 `KNOWLEDGE/releases/v0.1.66.md`，正式发布说明见仓库根 `RELEASE-NOTES-v0.1.66.md`。本文件仅保留发布前 DRAFT 历史，不要作为当前事实。

> **快照更新**：当前候选快照为 `596272a1acf77d46fab3a60690ce5eeeff640e08`（596 最终审候选，树内容 = 605d24e228 代码 + KNOWLEDGE 文档）；本页为 DRAFT，后续候选整改后需更新页首/差异。

> **DRAFT / PARTIAL。** 固定候选：`605d24e22869da6e3a89a828444c6bc05b3a5bc2`（2026-12-21）。
> `release/JIEJIE_VERSION` 与 `release/source-lock.json` 的 `release_version` 已是 `0.1.66`，但
> **v0.1.66 尚未被声明占用、未打 tag、未公开**，无附件/无发布事实。本文件不放入
> `KNOWLEDGE/releases/`、不进入 `releases/README.md` 正式索引，不修改 `ci-release.md` 的已发布
> 事实。若 final candidate 改变，整页重算并替换本 DRAFT；正式发布后用实际 tag/附件/三面运行回读
> 转成正式版本页（不得把草稿直接当发布说明）。

| 项 | 值 |
|---|---|
| 版本 | `0.1.66`（`release/JIEJIE_VERSION`，候选；未占用/未发布） |
| 本版 tag → 剥离提交 | **未发布：无 tag。** 候选 `605d24e22869da6e3a89a828444c6bc05b3a5bc2`；正式 tag/剥离 SHA 待公开回读 |
| 前一正式发布 | `v0.1.65` → `569dcc2f187355c4b4672907f7267d04d65b7020` |
| 比较范围 | 候选对比 `v0.1.65^{}..605d24e228`（非 tag）：**726 commits**、`git diff --shortstat` **1059 files / +63243 −54762**；final 候选改变后须重算 |
| 依赖清单 | 候选 `release/source-lock.json`（`release_version=0.1.66`）：**13 条 `go_modules` + 3 条 `clients` + `nested` 1**（`nested.pinned=null`）；逐条见 §4。与此前 v0.1.65 的 10 条 Go pin 相比：升级 8 条 + 新增 3 个 fork + Cronet root/all 更替；详情见 §4 |
| 发布事实 | **不存在 v0.1.66 发布事实块**（`modules/ci-release.md` 仍只有 v0.1.65 及更早）；本页不是发布证据 |
| 覆盖状态 | `DRAFT / PARTIAL`（缺 final SHA、最终 CI/pin-runs、Android producers/rebind、最终整项目 review、tag/附件/三面回读） |
| 取证环境 | 2026-12-21 +08，Windows amd64；候选 `605d24e228` 的源码/锁与外部台账；未做最终 CI 结论 |

**一句话（草稿）**：本版围绕 P3-TUN 传输/路由/内存生命周期修复，重点包括逐数据报目的地授权
（FakeIP 回程归属闭合）、MASQUE 来源授权与协议边界、TrustTunnel/XHTTP/Naive 的协议深审修复、
Mieru 旧 UDP 默认禁用及依赖 fork 的漏洞修复；Cronet 以受控 Go-only 发布消费，不重编 native。
具体用户可见变化与未验项以本页及模块为准，**发布前请复核**。

## 1. 模块变化（草稿；最终以发布冻结为准）

- **逐数据报目的地 guard / FakeIP 回程（核心安全修复）**：`route/packet_destination_guard.go`
  与 `route/fakeip_conn.go` 对 UoT/packet session 的每个目的地运行真实规则；同 session 仅允许同一
  outbound 对象链；FakeIP 维护 session 生命周期永久 ownership（512 硬上限，满拒新 endpoint；
  TTL 仅 active reply window），r38/r39 补 single-target fallback 交付前登记与 shown non-origin
  flag；r37/r38/r39 = `daaa0f6e2e`/`2830b4f8ca`/`af9c90269b`。用户影响：阻止会话跨策略/私网地址
  绕过与 FakeIP 归属误改写。见 [packet-destination-guard 模块](../../modules/packet-destination-guard.md)。
- **MASQUE**：`c3b670bde1` 来源授权/route ownership（默认只允许 assigned 源；ROUTE_ADVERTISEMENT
  需 `source_grants`）、`a67cf838d6` ADDRESS_REQUEST 唯一性、`792345132b` 握手/wildcard、
  `0ea82f0637` Capsule 普通 2xx 分离、F05 零长度 UDP 的 sing 通用修复（`c9c5041c`）等。见
  [masque-connectip 模块](../../modules/masque-connectip.md)。
- **Mieru**：旧 UDP carrier **默认禁用**；`transport: "udp"|"both"` 与含 UDP 的 fallback 默认
  被拒绝；仅出站与入站均显式 `allow_insecure_legacy_udp: true` 才启用（旧协议有已知 nonce 复用
  风险，不是安全 UDP）；见 [mieru 模块](../../modules/mieru.md) 与安全合同。
- **Naive / XHTTP / TrustTunnel**：Naive 修复 HTTP/2 options 进 live server 与 masquerade
  GET/HEAD；Cronet Go 侧 f05d 的 padding negotiation 已随 Go-only pin 消费。XHTTP 修复过期读、
  late body、上传轮换/确认、session 熵与零 padding。TrustTunnel 修复 H3 reset/ErrWouldBlock
  误判、UDP payload 上限与头限制。见各自模块。
- **经典协议/fork**：Trojan prefix oracle 修复（`846187ef`）、sing-vmess 短读/VMess AEAD 耗尽
  fail-stop（`0fd6b495`）、sing-shadowsocks replayFilter（`22b76cd`）、sing-shadowsocks2 四修
  （`0683bfcb`）、AWG3.1 trailer 分类（`20c14314`）、sing-quic TUIC 0-RTT/半关闭等（`616b6cc0`）。
  见 [classic-protocol-audits](../../modules/classic-protocol-audits.md)。
- **Cronet Go-only 发布**：f05d Go 修 + `0419d737` 的显式 go_only 发布模式 → go `86ab484d435f`
  （run `50700096671` success）已被 a5d 消费；**29 个 native lib 未变**，不重编 Chromium/native。
  详见 §4 与 [child-repositories](../../modules/child-repositories.md)。

### 本模块的负例 / 未消费项（草稿）

- 已修复但保留为负例的候选：`a71ed` 初版 endpoint LRU、`e5950cf` 把 ErrWouldBlock 当 reset、
  `16a306d7` test race、r38 `4692d81b` 的 flag 旁路等。**未进入本候选的候选/中间形状不得写进
  最终发布说明。**
- Cronet reuse-only `50697353301` 与真重建 `50697913241` 均失败（保留为日志）；真正进入本候选的
  是 go_only 模式及 86ab 根/all pin。没有重编 native，不宣称 native 内容更新。

## 2. 新增或变更的配置与默认值（草稿）

| 字段 | 默认 | 取值域 | 旧行为 → 新行为 | 是否影响既有配置 | 证据 |
|---|---|---|---|---|---|
| Mieru `allow_insecure_legacy_udp`（入站/出站） | `false` | bool；两端都要 true 才能启用旧 UDP | 旧默认允许 UDP carrier → 默认拒绝 `udp`/`both`/含 UDP fallback；显式 opt-in 才启用旧协议 | **启动失败**（旧 UDP 配置不写开关会被拒） | `c66cea2f34`/`772f7a1`/`a37347ec`；[安全合同](../../../docs/fork/mieru-udp-carrier-safety.zh.md) |
| MASQUE `source_grants`（server） | 空 | JSON `source_grants: {username: [prefix...]}`；须已认证、非重叠、含 assigned 源 | 旧 `ROUTE_ADVERTISEMENT` 可扩授权 → 默认仅本会话 assigned 源；site-to-site 必须显式本地 grant | **行为改变**（未配置 grant 的跨源广告不再产生权限） | `c3b670bde1`；[masque 模块](../../modules/masque-connectip.md) |

> 其余字段/默认值见对应模块；未在草稿中穷尽，冻结前须逐条复核 schema 与 docs。

## 3. 兼容边界与升级影响（草稿）

- **会让旧配置启动失败的**：仅 Mieru 旧 UDP carrier 配置未显式 `allow_insecure_legacy_udp: true`
  （两端都需满足）在默认下被拒；需迁移到 TCP 或显式危险 opt-in。证据见安全合同。
- **不写任何字段也会变的行为**：逐数据报 guard/FakeIP 归属规则收紧跨出站链/未授权目的地、
  重写回程；MASQUE 默认来源授权收紧；Mieru 旧 UDP 默认拒绝；部分协议安全修复（Trojan/VMess/
  SS/AWG/sing-quic）随 fork pin 生效。证据见各模块。
- **必须一起升级的**：内核、依赖 root/all pin（Cronet root/all 86ab；其他见 §4）与客户端/原生
  制品的兼容关系；Cronet 原生库未变但 go root/all 已变，最终 AAR/Android 绑定待 final 回读。
- **不受影响**：不启用 Mieru 旧 UDP、不依赖逐数据报跨出站或 MASQUE 跨源广告的既有配置；客户端/
  协议具体例外详见各模块的未验边界。**未做设备/真实外网最终验证。**

## 4. 依赖与跨仓工作（草稿，按 v0.1.65 → fe13 候选）

| 仓 | 旧 pin | 新 pin | 真实消费者 | 本版变化概述 | 证据 |
|---|---|---|---|---|---|
| `github.com/sagernet/sing` | `ba6f3196f2f8` | `c9c5041cf36b` | 主仓 socket/transport/route | 零长度 UDP waiter、waiter ownership/deadline | 候选 lock + `20cdf525`/`c9c5041c` |
| `github.com/sagernet/sing-tun` | `a5acba8dbb23` | `712e493bd4f2` | TUN | Round25 final TUN audit | `712e493bd4f2` |
| `github.com/sagernet/sing-quic` | `fc25c33986b6` | `616b6cc04f0a` | Hysteria2/TUIC 等 | 0RTT/半关闭/乱序/预算 H1/H2/TUIC | `1de6b458`→`aded273a`→`616b6cc0` |
| `github.com/sagernet/quic-go` | `5dcec28705e3` | `f3bd87da0d70` | QUIC | 0-RTT token/expiry 收口 | 候选 lock |
| `github.com/metacubex/utls` | `66ffa90de8c2` | `c6684e030883` | TLS/uTLS | HRR/LRU nil guard | 候选 lock |
| `github.com/sagernet/wireguard-go` | `6d7af26281a1` | `20c14314dacf` | WG/AWG | AWG3.1 trailer/hybrid 分类 | `20c14314` |
| `github.com/sagernet/sing-anytls` | `63e840ef247f` | `71fe2dcbcf16` | AnyTLS | idleExpiryState 原子 snapshot | 候选 lock |
| `github.com/sagernet/sing-shadowsocks` | 新增 | `22b76cd75792` | Shadowsocks 服务端 | replayFilter 认证后 check-add | `22b76cd` |
| `github.com/sagernet/sing-shadowsocks2` | 新增 | `0683bfcbab71` | SS2 出站 | 4 个出站协议修 | `0683bfc` |
| `github.com/sagernet/sing-vmess` | 新增 | `0fd6b4954fb2` | VMess/VLESS | Vision 短分片/VMess AEAD 修 | `0fd6b49` |
| `github.com/enfein/mieru/v3` | `5f60842f44d4` | `834596bf16f7` | Mieru | 默认禁 UDP + opt-in/cap gate | `834596b` |
| `github.com/sagernet/cronet-go` | `956013155a1e` | `86ab484d435f` | Cronet/Naive | Go-only 发布 root（main 0419d→go 86ab；native 不变） | run `50700096671`；a5d |
| `github.com/sagernet/cronet-go/all` | `956013155a1e` | `86ab484d435f` | Cronet | Go-only all aggregate | 同上 |
| `clients/apple` | `7931887adec1` | `c36c4cba59af` | Apple | P3-TUN 客户端候选（真机未验） | 候选 lock |
| `clients/android` | `f58052134250` | `af094c33ed02` | Android | ce497 双 producer AAR（50703653023/50703656794 success）rebind；binding/verify PASS | 候选 lock；a9f4fa |
| `clients/desktop` | `27b10746eced` | `55e2f960a625` | Desktop | DaemonScope/TraySelection 等；运行未验 | 候选 lock |

**跨仓条目**：Cronet Go-only 发布（main `0419d737` → go `86ab484d435f`，run `50700096671`
success）同时涉及 root/all 两个 Go pin 与原生 29 个未变 lib（五 42b76a + 24 956013）；a5d 适配
`cronet_contract_test.go` 并做 consumer 验证；其他原生/AWG/VMess 等的修复在对应 fork pin 中。
`nested` dashboard 在候选 source-lock `pinned=null`，从 Desktop 读回为 `3b6d4eea410b`（需 final
重新核对，不能由本草稿直接当最终）。

## 5. 客户端与发布面（全部未定）

| 面 | 本版身份（草稿） | 状态 | 证据 |
|---|---|---|---|
| 内核 | 无 tag；候选 fe13；未有附件 | **未发布 / DRAFT**，最终待冻结 | 无 Release 回读 |
| Satelite | 未发布，待处理 | 未开始 | 无 |
| iOS TestFlight | 未上传，待处理 | 未开始 | 无 |
| macOS TestFlight | 未上传，待处理 | 未开始 | 无 |
| Apple 客户端 | pin `c36c4cba59af…` | 候选，真机未验 | 候选 lock |
| Android 客户端 | pin `af094c33ed02f446db8b1d7be785715f8cd78016`；AAR producer ce497，run 50703653023/50703656794 success；lock digest 0f2f0c6bf03e | binding/verify PASS，真机未验 | 报告 05/06 |

**公开后才写** §43.3 发布事实块；本 DRAFT 无任何已发生发布事实。

## 6. 覆盖清单（草稿）

| 仓 / 目录 | 核过什么 | 结论 |
|---|---|---|
| 主仓 `route/`、`adapter/`、`dns/`、`option/`、`transport/`、`protocol/`、`common/` 等 | r24→fe13 增量（报告 02/04）+ 模块正文 | 有变化 → §1；详见模块/报告 |
| `github.com/sagernet/sing` 等 13 个 Go 模块 | v0.1.65→fe13 锁对比、fork 审阅记录 | 有变化 → §1/§4；未逐文件全仓重审 |
| `clients/apple` / `android` / `desktop` | 候选 pin；客户端真机/打包未验 | 有变化 → 候选（真机未验）；final 重绑待 |
| 更早 P3-TUN 轮次（v0.1.65..r24）与上游吸收 600+ commits | **r1–r23 已由报告 09 附录回填**（按代码族/模块/反例/修复/最终消费索引）；不是重跑物理验证 | 有变化 → 09；环境边界见 §7 |

### 受影响的知识页（草稿）

- [packet-destination-guard](../../modules/packet-destination-guard.md)、
  [masque-connectip](../../modules/masque-connectip.md)、[naive-http-transport](../../modules/naive-http-transport.md)、
  [trusttunnel-transport](../../modules/trusttunnel-transport.md)、[xhttp-client-transport](../../modules/xhttp-client-transport.md)、
  [mieru](../../modules/mieru.md)、[classic-protocol-audits](../../modules/classic-protocol-audits.md)、
  [buffer-ownership](../../modules/buffer-ownership.md)、[receive-budget-and-memory-gate](../../modules/receive-budget-and-memory-gate.md)、
  [dns-demand](../../modules/dns-demand.md)、[path-selection-validation](../../modules/path-selection-validation.md)、
  [core-lifecycle-runtime](../../modules/core-lifecycle-runtime.md)、[outbound-provider](../../modules/outbound-provider.md)、
  [child-repositories](../../modules/child-repositories.md)、[ci-release](../../modules/ci-release.md)。
- 证据/过程入口：[报告 01–06](README.md)、[INVARIANTS](../../INVARIANTS.md)、[ACCEPTANCE](../../ACCEPTANCE.md)。

## 7. 剩余不确定项（草稿）

| 项 | 缺什么 | 影响哪些结论 | 谁能补、怎么补 |
|---|---|---|---|
| 最终 candidate / tag | 未冻结；0.1.66 未声明占用/无 tag | 版本页所有 tag/附件/发布日期与 final SHA 字段 | lead 冻结后回读 tag |
| Android | producers run 在途，binding/rebind 未做 | Android 客户端 pin/AAR、发布面 | 完成 producer→binding→lock/rebind |
| 最终 CI / pin-runs | fe13 run 08:56 仅 upstream guard success，其余进行中；pin-runs 覆盖待 final | 最终 CI、pin-runs、发布准入 | final SHA 重跑/回读；不能借旧绿 |
| 最终整项目 review | 仅三类提前源码审通过 | 最终放行 | lead/最终 review |
| 设备/真实外网/长期 | 未验 | 所有用户可见运行时结论 | 另做专项，勿写成 PASS |
| 更早 P3-TUN 轮次 | 环境/物理边界与后续候选整改 | 不能把回填当重跑 | 见报告 09；仍不宣称广泛 Production 刷新 |
| 发布面 | Satelite/TF/附件/正文全无 | §5/§43.3 | 公开后回读 |

## 8. 对外稿素材（DRAFT，公开前需复核）

- 逐数据报目的地授权与 FakeIP 回程归属修复：UDP 会话不能再借首个目的地绕过后续每个目的地
  的路由策略；FakeIP 回程按实际 endpoint/原请求身份有界归属。
- MASQUE 来源授权收紧：新增/明确 `source_grants`，ROUTE_ADVERTISEMENT 不再单独授予跨源权限；
  修复 ADDRESS_REQUEST/握手/2xx 边界。
- Mieru 旧 UDP 默认禁用（需显式 `allow_insecure_legacy_udp` 才可启用，且仍不安全）；建议用 TCP。
- TrustTunnel/XHTTP/Naive 协议深审修复（H3 reset 误判、过期读、上传轮换、HTTP/2 options 等）。
- 经典协议与依赖 fork 安全修（Trojan prefix oracle、VMess/VLESS、Shadowsocks/SS2、AWG、
  sing-quic 预算/协议修复）。
- Cronet Go-only 发布（不重编原生库）与 0.1.66 候选；**待最终确认发布状态与附件后**再对外。

---

## 变更记录（DRAFT）

| 日期 | 动作 | 依据 |
|---|---|---|
| 2026-12-21 | 新建 DRAFT/PARTIAL 候选页 | 候选 `605d24e228`；三类提前源码审通过；Cronet Go-only 消费 a5d；版本/锁 0.1.66 候选；**未发布** |
| — | 待公开后升 `FILLED` | 正式 tag→peeled SHA、附件/数量、`SHA256SUMS`、发布运行/三面回读后由发布执行人替换 |

> 本文件仅为 DRAFT 工作稿；正式版本页在公开后写入 `KNOWLEDGE/releases/v0.1.66.md`，正式索引行
> 与 `ci-release.md` §43.3 也仅按实际发布事实补写。本文不是已发布声明。
