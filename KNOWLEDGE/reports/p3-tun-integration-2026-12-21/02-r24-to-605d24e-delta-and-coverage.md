# r24 → 605 改动范围与知识覆盖表（candidate delta）

> 范围：`8e852e4c3f2a15f211174e1004a89433d9f49165`（r24）→
> `605d24e22869da6e3a89a828444c6bc05b3a5bc2`（2026-12-21 `testing` 候选，**0.1.66 候选，未发布**）。
> 这是**增量覆盖**，不是全库生产基线移动。所有结果为固定提交范围的源码/台账事实，本知识提交未重跑。

## 1. 数量与分界

| 项 | r24 → 605 |
|---|---|
| commits | **60**（52 非 merge + 8 merge） |
| files | **163**；`+11713 / −841` |
| `_test.go` 变更 | 69 个文件 |
| 新增文件 | 53 个（其中主要守卫/协议测试与 FakeIP 归属测试） |
| 前一段 r24 → b7fd | 43 commits / 152 files / +10395 −713（b7fd 为台账口径基准） |
| b7fd → 0ae | `cf167c270b`（FakeIP endpoint 归属 + outbound generation pin）、`f035e82641`（SS2 dev 元数据）、`0ae0895083`（retirement 文档刷新） |
| 0ae → fbf | `daaa0f6e2e`（r37 FakeIP session-lifetime ownership：route/fakeip_conn.go + test）、`fbf38d4e6d`（release/pin-runs 仅增覆盖 run 50696549302；metadata） |
| fbf → af9c | `2830b4f8ca`（r38 fallback ownership：reserve before delivery / 满表拒 / UpdateDestination 保留旧 key）、`af9c90269b`（r39 shown non-origin identity 禁 fallback 的 flag 闭合；后续 fe13 只含 Cronet pin/版本元数据） |
| af9c → fe13 | `b734d46587`（docs-only retirement TSV）、`a5d150719d`（Cronet Go-only root/all 86ab 消费 + contract tests）、`ce49712b06`（版本 0.1.66）、`fe13fc2764`（source-lock release_version 0.1.66）；**无运行时源码修复改写提前源码审** |
| fe13 → 605 | `8769e1633d`（pin-runs 记 run 50704093524/fe13）、`a9f4fa63fb`（Android rebind→client af094c33；双 producer 50703653023/50703656794 success）、`b7ab0a2c05`（census 1行）、`9ea5c7b7ca`（观察 rebind tip）、`240e574173`（BASELINE Android pin）、`605d24e228`（pin-runs 记 run 50705699834/head b7ab）；无运行时源码修复 |

**更早的 P3-TUN 轮次并不都在这 60 个提交里**：`v0.1.65..605d24e228` 共有 **726 个提交 / 1059 个文件**
（含上游融合与前期轮次）。r24→605 的逐模块深读在本报告与 03/04 正文；**r1–r23（Round24 之前）
已由 [09 附录：r1–r23 早期覆盖回填](09-r1-r23-early-coverage-appendix.md) 完成**——逐代码族列
修复/独立复核/反例根因/最终消费证据，并对来源台账、Codex r23 复审、深度裁决与日志给出索引。
该回填是**已有证据的知识归并**，不重跑历史测试、不把环境边界改为 PASS；不宣称广泛 Production
Baseline（0.1.45）移动。报告 06 的环境边界保持；最终整项目 review 与后续候选整改仍需 lead 处理。

## 2. 逐子系统覆盖

| 变化区（最终树路径） | 核心提交 | 知识落点 / 证据 |
|---|---|---|
| `route/packet_destination_guard.go`、`route/route.go`、`route/router.go`、`route/fakeip_conn.go`、`packet_destination_guard_fallback_flag_test.go`、`adapter/{inbound,dns}.go`、`dns/router.go`、`option/{masque,vpn,v2ray_xhttp,mieru}.go` | `ade32e79`→`cadf151d`→`ab65c849`→`605f7410`→`b33241fe`→`633b8efd`→`a71ed326`→`cf167c27`→`daaa0f6e2e`→`2830b4f8ca`→`af9c90269b` | [packet-destination-guard 模块](../../modules/packet-destination-guard.md)、[报告 03](03-packet-destination-guard.md)；DNS/path/core/outbound-provider 各加 2026-12-21 节 |
| `transport/masque`（12）、`protocol/masque`（4）、`transport/http`（7）、`docs/configuration/endpoint/masque-*`（4） | `20cdf525`、`79234513`、`72e826bf`、`c3b670bd`、`a67cf838`、`0ea82f06` | [MASQUE 模块](../../modules/masque-connectip.md) 2026-12-21 节；wrapper 清理见 buffer；报告 04 |
| `protocol/naive/inbound.go`、Two tests 与 cronet_contract_test.go | `c55a6955`、`a5d150719d` | [Naive 模块](../../modules/naive-http-transport.md)；Cronet f05d→go_only 模式 0419d737 已消费到 86ab 见 04/06 |
| `transport/trusttunnel`（23）、`protocol/trusttunnel/outbound.go` | `991e22cb`、`320cb682`、`e5950cf0`、`a30758fb` 及 test-only `a6b475ff`、`acb934e4` | [TrustTunnel 模块](../../modules/trusttunnel-transport.md)；报告 04 |
| `transport/v2rayxhttp`（11）、`option/v2ray_xhttp.go` | `9bd765b8`、`16a306d7`、`e884fe7e` | [XHTTP 模块](../../modules/xhttp-client-transport.md)；报告 04 |
| `protocol/mieru`（6）、`option/mieru.go`、安全合同 docs | `c66cea2f`、`a772f7a1`、`a37347ec`、`d0fb4c51`；SDK `834596bf` | [Mieru 模块](../../modules/mieru.md) 顶部；报告 04 |
| `protocol/{trojan,hysteria,hysteria2,tuic,shadowsocks,snell,vmess,vless,wireguard,tailscale,ikev2,openconnect,openvpn,sstp,socks,mixed,tun,redirect}`、`common/mux/router.go` | 声明类：`ade32e79`、`cadf151d`、`616b6cc0`；协议类：`332b0398`→`846187ef`、`1de6b458`→`aded273a`→`616b6cc0` | [classic-protocol-audits 模块](../../modules/classic-protocol-audits.md)；H1/H2/TUIC 预算见 [receive-budget](../../modules/receive-budget-and-memory-gate.md) |
| 依赖 fork 消费与 pin | `b98dd96d`（vmess/ss/ss2 与 Round26 pins）、`3cc2887c`（sing-quic aded、SS2 dev）、`8689831e`（H1 616b6）、`f035e826`（SS2 dev 元数据） | [child-repositories](../../modules/child-repositories.md) 顶部 pin 表、`BASELINE.md` 暂定入口、`release/source-lock.json` |
| 测试与 CI | `04368758`（redir pure-logic）、`eb2b915e`（process euid）、`a6b475ff`（GOAWAY）、`acb934e4`（H3 reset-order）；`common/dialer` 删除 wrapper `01e4f534`/`6a89bc12` | 报告 [05](05-verification-and-ci-evidence.md)；`ci-release.md` 顶部仅候选提示，无 v0.1.66 事实 |
| 文档/元数据 | `b7fd4030`、`0ae08950`、`f035e826`、docs/fork retirement/upstream-disposition | 只作为记录，不新造发布身份；本目录 01/05 |

### 2.1 pin 变化（r24 → 605，source-lock）

- 升级 5 个：`sing` e7217e0→**c9c5041cf36b**、`sing-quic` a3d8bd3→**616b6cc04f0a**、
  `quic-go` e863830→**f3bd87da0d70**、`wireguard-go` 520bd60→**20c14314dacf**、
  `mieru` 9259d24→**834596bf16f7**。
- 新增 3 个 fork `replace`：`sing-shadowsocks` **22b76cd75792**、`sing-shadowsocks2`
  **0683bfcbab71**、`sing-vmess` **0fd6b4954fb2**；`go_modules` 10 → **13**。
- r24 起点未变、后续 Cronet/Android 另列：`sing-tun 712e493`、`utls c6684e0`、`sing-anytls 71fe2dc`、`cronet-go 42b76a0`、
  `cronet-go/all 01801c0`、clients apple `c36c4cba59af…`/android `0e5cb6ba01ee…`（后续改 af094；见 af9c→fe13/fe13→605）/desktop
  `55e2f960a625…`；nested dashboard `3b6d4eea410b…`（来源 README/baseline，不是 lock 的 pinned）。
- 完整 16 条（13 Go + 3 client）见 [child-repositories](../../modules/child-repositories.md)
  顶部与 [BASELINE](../../BASELINE.md) 暂定入口；最终 final 的锁须重抄，不能把候选 pin 写成发布日期证明。
- 0ae → fbf **没有改 pin**：`daaa0f6e2e` 仅改 `route/fakeip_conn.go` + 测试；`fbf38d4e6d` 仅
  `release/pin-runs.json` 追加 Release contract run `50696549302` 成功记录（head 0ae、同 lock）。
  这是覆盖 run 的 metadata，不等于 Verify 已在新 SHA 上通过。
- fbf → af9c 亦**没有改 pin**：`2830b4f8ca`/`af9c90269b` 仅 `route/fakeip_conn.go` + tests
  （fallback ownership/flag 闭合）；仍待 Cronet 新 go pin 与版本 bump。
- af9c → fe13：**Cronet root/all 由 42b76a07535c/01801c0821fb → 86ab484d435f**（a5d 消费 Go-only
  run 50700096671，success；native 29 个仍 42b76a/956013 不变）；版本 0.1.65→0.1.66
  （ce497/fe13）。其余 11 条 Go pin 与 3 个 client/嵌套 dashboard 未变；`release_version=0.1.66`。
- fe13 → 605：**Android client `0e5cb6ba01ee…` → `af094c33ed02f446db8b1d7be785715f8cd78016`**
  （a9f4fa63fb Android rebind：ce497 双 producer run 50703653023/50703656794 success，
  binding/verify PASS）；其他 Go/client pin 未变；pin-runs 记 run 50705699834 覆盖当前 lock
  digest `0f2f0c6bf03e`（offline check-pin-runs PASS）。

## 3. 用户可见/可诊断的变化（写版本页时的素材，非发布页）

- **安全/行为**：Mieru 旧 UDP 默认禁用（显式 opt-in 仍带 HIGH 风险）；MASQUE 源地址默认按会话
  assigned 收紧，`source_grants` 为显式 site-to-site 授权；逐数据报 guard 拒绝跨出站链的目的地；
  Trojan prefix oracle 修复；VMess AEAD 耗尽 fail-stop；SS replay filter 时序；AWG hybrid 握手
  长度分类；TUIC 0-RTT/半关闭/乱序；H3 reset 不再误杀健康流；XHTTP 过期读/上传轮换修复；
  Windows/POSIX 零长度 UDP 交付；Naive HTTP2 options/masquerade。
- **仅测试/诊断**：euid、GOAWAY wrapper、H3 reset-order、redir workflow；不是用户可见行为。
- **已进入候选但未发布**：Cronet Go-only 修复/发布模式（f05d→0419d737，go 86ab484d435f）已由
  a5d 消费；`0.1.66` 只是版本候选（无 tag/正式版本页/发布事实）。
- 以上足以作为**下一版版本页 §6 的素材**，但版本号与发布身份尚未冻结：不得直接写进
  `KNOWLEDGE/releases/v0.1.66.md` 或正式索引；等 lead 的版本占用检查与 final SHA。

## 4. 已核、无用户可见变化 / 不纳入本轮

- `docs/fork` 的 disposition/retirement 重测与 TSV（`b7fd4030`、`0ae08950`）是台账/文档计数，不改运行行为。
- `release/dependencies.json`/`pin-runs.json` 的 SS2 `dev` 元数据 `f035e826` 只是分支名/观察记录，
  不改 pin/SHA（`go.mod`、`source-lock` 不动）。
- `docs/schema.json`、Mieru configuration docs 已随新增 option 更新（见 `docs/FORK-CONFIGURATION.md`、
  `SUPPORTED-PROTOCOLS.md`、根 README）；这些用户文档是此前 r25 已存在的修改，不要再造第二份。
- 不纳入 r24→fe13：更早 P3-TUN 客户端/平台轮次、上游吸收的 600+ commits；Cronet 的 reuse-only
  `50697353301` 与真实五目标重建 `50697913241` 均被 native refresh 门禁拒绝（负例保留），
  显式 go-only publish run `50700096671` 已 success 并被 a5d 消费；详见 04/06。

## 5. 负例与覆盖约束（写版本页 §6 时保留）

- 失败/被取代的修法：`6aac1fd`/`332b0398`（Trojan prefix oracle）、`e5950cf0`（WouldBlock 误判
  reset）、`9bd765b8` 未含会诊后的 deadline/entropy/归属项、`16a306d7` 仅 test race 由 `e884fe7e`
  修正、`a71ed326`/`0ae` FakeIP 初版 endpoint LRU 被 `9a0d21be` 两 HIGH 退回（r37 已修）、
  r38 `4692d81b` 的 fallback reservation 被复核退回 flag 旁路（r39 `af9c90269b` 修后
  `79ebbed8` 主仓提前审通过）、Mieru `9259d249` 默认仍开 UDP 且 F1 HIGH。
- 负控：allowed 目的地的正控、旧行为合法路径、真实 receiver 计数（旧 gen 1 vs 新 gen 0）、
  FakeIP+replyNAT 双向循环；不是只「删掉失败测试」。
- 本轮未覆盖：没有真实外网/物理网卡/移动切换/真机/长时压力；无最终 CI、无最终整审、无正式
  版本页/发布回填；不要在没有新证据的旧模块章节写「本轮通过」。
