# 验收索引（Acceptance index）

## v0.1.70 专项核验（`0c4deb5a138c`）

[版本页](releases/v0.1.70.md)记录最终修复和发布范围。[采样与诊断机制](modules/power-report-diagnostics-0170.md)列出独立进程探针、紧急复测、异常前历史、队列溢出与关闭测试。正式 Verify `51929653918` 成功。设备内存净收益、发热和续航仍待实测。

## v0.1.69 正式发布验收（`959b88c72ecb`，2026-12-26）

[版本页](releases/v0.1.69.md) 固定 tag `v0.1.69` object `80d8d37b400297fea35cf8a34c52bad6a4c5c1a0` → peeled `959b88c72ecbc365877634f12bf710e65a4db75d`，2026-12-26T01:16:19Z 公开、11 项附件（472,060,999 B）、Satelite excluded；`Kernel release` `51873321192` attempt 1 的必需 jobs 成功，真实 `release-approval/v0.1.69` 对象 `3a197326b262c53f5c0a429060a30fd312cbda50` 由 run `51873203139` 产生并绑定 M。最终 runtime 经 Codex r8 签收 `fb760e7bef6c57f1be7369a755c7eddb60481d6d`，M 的发布接线经 r10 签收。发布事实见 [ci-release.md](modules/ci-release.md)。

- **host/源码验收（固定 `fb760e7b` / `959b88c7`）：** delta6 的 no-layer 17/17 host PASS 与同一归档 18 事件；delta7 的 gate off 分支 0 alloc/0 B、on 文本/顺序一致、pending 12/12+race；delta8 的 below-resume flake 定位于 host goroutine/quiet 噪声并由 b07a test-only 消噪（非产品回退）；delta10/11 的实测授权（38 forecast 不授权 reset/Flow，40 实测至多一次，35 保持/34 退出）、Guard cover 只读一次及 `Finish` 清账、Armed DNS 5s 冷却/512KiB 保留均 PASS；Codex r8 在 `fb760e7b` 签收，r10 签收 M。26 MiB ordinary、23 MiB zeroIdle/quiet 例外，Armed DNS/TUN，Armed TUN 只 idle 不 freeze，旧 Critical permit 不入 Armed；`eligible-not-selected`/own in-flight 等 P1 规则保留。
- **运行成本/边界：** P0 gate 已修但有残余——no-observer 真实 poll 约 3 alloc/312 B 在 planner，observer-on 约 22 alloc/2.7KB，PowerReport sample ~21µs/3.7KB/49 alloc，Critical 只抑制 CPU profile/自动六 profile 而不阻止周期采样；light snapshot host GC-off ~369B/goroutine TotalAlloc（4MiB 是磁盘预算非 RSS）。早期 22 键台账的 16 `PASS_HOST`/5 `PARTIAL`/1 `BLOCKED_DEVICE` 不透支到本版全项；最终 release CI/审批与公开回读为 `VERIFIED_CI`，不是设备验收。
- **下游/未验：** Satelite excluded；iPhone TestFlight source=release preflight `51876497328` attempt1 success（仅 probe）、upload `51876701617` attempt1 success（build `202612260920`，authorize 与 sign/export/upload 成功）；durable receipt `f448511c…` 最终 `ios.state=uploaded`、upload_exit=0、uploaded_at `2026-12-26T01:30:08Z`，**已上传，Apple transport 接受；ASC processing/内部测试组 `asc.state=not-checked`，不能写 processed/测试者可用**；macOS TestFlight 本轮未执行（审批覆盖但未运行）。`DEVICE-01` 仍 `BLOCKED_DEVICE`：最终 M 的 Apple CI 已在真实 macOS runner 用 Xcode 成功编译/打包（非发布 `51869910018`、正式 `51873321192`），但没有真机运行证据，未证明物理退页、原生堆归因、长期稳定或内存净收益。

**验收分栏（用户 2026-12-26 最终意见）：** 架构与权责设计方向通过；工程实现“有条件通过”，发布前要求已按最终候选闭合；运行效率只部分证明，内存收益与长期稳定仍待真机运行数据。不得用架构升级、静态/host 证据或统一 ActionID 替代设备内存效果证明；验收分别回答 Director 对机会处置/失败换手段/低收益升级/完成后继续/压力恢复的责任，以及危机执行后归还控制、资源预算变化、未完成义务与下一步问题的边界。

## v0.1.68 专项核验（d684aa66）

[版本页](releases/v0.1.68.md) 记录发布树及跨仓核验。[机制页](modules/chain-and-memory-0168.md) 列出关联选路、订阅恢复、内存水位和低收益退避的回归入口。原专项的宿主测试和 Apple 构建记录可用于相应路径，iPhone 长时间运行、跨平台设备与真实订阅未在本次文档更新中重验。TestFlight 状态见 [发布事实](modules/ci-release.md)。

## 2026-12-21 v0.1.66 正式发布验收（`1d02244078`）

> **公开版 v0.1.66**：tag object `fced0a9816ad40e7441543ff93926f5421da440b` → peeled `1d022440784ca5c19917b4c08907950f2a0dd052`，发布 `2026-12-21T11:14:32Z`，11 项附件；Kernel release run 50782264159 success；final:10 签收、最终 CI/产品 gates/Android/Cronet 发布事实见 [ci-release.md](modules/ci-release.md) 与报告 05/06。Satelite v0.1.66 已公开发布并回读（tag 6b87cff…→client 67c3b9e…；Release run 50788976756 success；5 附件；app 0.1.66/code78；published 2026-12-21T11:39:02Z）；TestFlight preflight 50790918802 + upload 50791347628 success（iOS/macOS build 202612211133，仅上传层；Apple-side processing/内部测试组未确认）。下表保留候选/专题的证据命令与边界，不是整专项全部已验的声明。

目标：`1d022440784ca5c19917b4c08907950f2a0dd052`（v0.1.66 公开 peeled）；下表“台账记录”是作者/独立复核写入
`C:\Deepseek\.codex-collab\JiejieBox-全仓上游吸收与正式消费-2026-12-17\执行状态与验收台账.md`
的 **VERIFIED_UNIT / VERIFIED_INTEGRATION** 事实（仅其所列 SHA/环境），本知识提交**未**重跑；
未给出的平台/长时/设备一律是未验。完整证据路径与限制见
[报告 05](reports/p3-tun-integration-2026-12-21/05-verification-and-ci-evidence.md)。

| 范围 | 复验入口（示例/实际日志见报告 05） | 台账记录的结果 / 边界 |
|---|---|---|
| 逐数据报 guard 反例 | `go test ./route -run 'TestR33Guard' -count=1`；文件 `route/packet_destination_guard_adversarial_test.go` | `ab65c849` 被 3 HIGH 红 → `605f7410` 复绿；§18 三个反例永久进树；focused/race 记录 PASS |
| FakeIP 归属/生成对象链 | `go test ./route -run 'TestPacketDestinationGuardGenerationPinnedToOldOutboundReceiver|TestFakeIPNATReturnMapBoundedOwnershipTTLAndClose|TestFakeIPNATOwnershipCannotBeReclaimedAfterTTLOrCapacity|TestFakeIPNATMultiTargetNeverFallsBackToOriginForUnknownOrExpiredEndpoint|TestFakeIPNATSingleTargetFallbackRegistersOwnershipBeforeDelivery|TestFakeIPNATFullTableRefusesUntrackedSingleTargetFallback|TestFakeIPNATClosePreventsLateReadFromRebuildingAttribution|TestFakeIPNATUpdateDestinationRekeysOriginAndRejectsEndpointAlias|TestR39FallbackIdentityUploadMustDisableFallback|TestPacketDestinationGuardFakeIPReplyNATBidirectional' -count=1` | r37 `daaa0f6e2e` 永久 ownership 后：r38 `2830b4f8ca`（交付前登记 remote→shown-origin/满表拒 fallback/UpdateDestination 保留旧 key）→ 被 reviewer 找到 `hasNonOriginRequest` 未设 flag 的旁路（REJECT）→ r39 `422f4327`→主仓 `af9c90269b` 闭合；focused 2.707 s/race 7.793 s、full route 471.860 s EXIT0；**主仓提前源码审 79ebbed8（af9c）通过**，仍非最终整项目终审 |
| 授权缓存/性能 | `go test ./route -run 'PacketDestinationGuard.*(Memo|Reason|Receiver|Review)'`（以最终树实际测试名为准）+ `bench` 文件 | 512 LRU/1 s TTL/代际；作者微基准约 222–230 ns/包；不是生产吞吐或真实 NAT 压测 |
| 路由全包与定向回归 | 最终树 `go test ./route` 全包；报告 05 记录 a71ed 471.394 s / r37 471.023 s / r39 af9c 471.860 s EXIT0，focused 2.622→2.707 s/race 7.533→7.793→8.154 s | 仅作者/复核日志、Windows/WSL loopback；final CI 未定 |
| 三类提前源码审 | `79ebbed8`（主仓 candidate af9c）、`de85f1c7`（protocol）、`12fa1d34`（deps） | **均通过且对 605d24e228 仍有效**（后续 a5d/ce497/fe13/8769/a9f4fa/b7ab/9ea5/240/605 仅 Cronet pin、版本/source-lock、Android rebind、pin-run/文档元数据，无源码修复改写）；非最终整项目终审；仍待 final CI 回读、最终整项目 review |
| Cronet Go-only 消费 | `a5d150719d`；`go test -tags with_naive_outbound,with_purego ./protocol/naive`（台账记 2.564 s）；root build/tidy/list/verify | 发布 run `50700096671` success（go_only=true；main 0419d737→build 782738344ee5→go 86ab484d435f）；root/all pin 86ab；29 native lib 仍五 42b76a07535c + 24 956013155a1e；旧 go tip 归档；独立 consumer review PASS；真实网络/真机未验 |
| MASQUE 来源/协议 | `transport/masque`、`transport/http`、`option` 的定向测试与 reference loopback（报告 04） | `c3b670b`/`a67cf838`/`79234513` 修复 PASS（独立复核）；F05 zero-length 由 `c9c5041c`/`6a89bc12` 记录 PASS；真实外网/物理 TUN 未验 |
| Naive / XHTTP | `protocol/naive`、`transport/v2rayxhttp` 定向/race；XHTTP 官方 Xray 12 环境/24 次 | `c55a695` 与 XHTTP `e884fe7e` PASS；Xray 0 fail/0 mismatch 记录；Cronet f05d Go-only 已消费（见上）；真实 CDN/REALITY/长期未验 |
| TrustTunnel | `transport/trusttunnel` 定向/官方 endpoint loopback（报告 04） | `a30758fb` 最终 PASS；官方 H3 halfclose 等响应 EOF 5 s 超时未闭；真实外网/长时未验 |
| 协议/依赖审计 | Trojan 846187、sing-vmess 0fd6b495、sing-shadowsocks 22b76cd、SS2 0683bfc、WG 20c14314、sing-quic 616b6cc0 的 fork 测试 | 各自复核记录 PASS；H1/H2/TUIC fragment 容量/TTL 复核 PASS；H1 长时攻击/真实 H1 互通未验 |
| 零长度 UDP / 缓冲区 | sing c9c5041 通用 waiter；`route` CopyPacket/waiter/batch；`buffered` 相关测试（报告 04/05） | Windows/WSL loopback 记录 PASS；取消临时 wrapper 独立复核 PASS；无 Darwin/BSD/设备证据 |
| Mieru 安全默认 | 默认/显式 opt-in、TCP E2E、mixed/hot update 拒绝；`protocol/mieru`、`option/mieru.go` | 独立复核 PASS；仅产品入口/Mux 保证，`NewPacketUnderlay` 绕过；新安全 UDP 未完成 |
| Android rebind | `a9f4fa63fb`、`240e574173`、`9ea5c7b7ca`；`android-libbox-binding.py verify` | ce497 双 producer：ARM64 run 50703653023 main AAR sha256 `5d33d3ba…`、legacy `72edff55…`；x86_64 run 50703656794 main `ba215141…`、legacy `2bf380af…`；consumer client pin **af094c33ed02f446db8b1d7be785715f8cd78016**、lock_sha256 d1f6b079…；build_inputs.digest 210f4f8d…；binding/verify PASS。真实设备行为未验 |
| pin-runs 覆盖 | `python scripts/ci/check-pin-runs.py --repo .`；`release/pin-runs.json` | **PASS**：当前 lock digest `0f2f0c6bf03e` 每条 pin 由 executed run `50705699834` 覆盖（head b7ab0a2c05，Release contract verification success）；fe13 的 run 50704093524 为前一个 lock。最终 CI Verify 仍 pending |
| CI（**不作最终**） | `gh run list --commit 605d24e228` 09:16:32 实读 | 6 条：Maintenance ledger 50706030544 success、Release contract 50706030584 success、Upstream guard 50706030557 success、Android Core ARM64 50706030526 success；Android libbox binding 50706030489、Verify 50706030606 in_progress。final CI 未完成，仍非最终通过 |
| 发布页/发布事实 | 仅 actual tag/Release 回读后写 | 当前 `release/JIEJIE_VERSION=0.1.66` / source-lock `release_version=0.1.66`（未公开候选）；无 v0.1.66 tag、无正式版本页、无新发布事实块；说明性 DRAFT 仅在本报告目录 |

**明确未验**：Apple/Android 真机、macOS native-TUN、arm64/Doze、真实外网/官方服务端全矩阵、
物理网卡/移动切换、长时压力/真实丢包乱序、恶意 server、TUN 真实多目标路由、平台设备行为；
`SKIP` 不等于 `PASS`。**结论边界**：上述局部记录不是 `VERIFIED_CI` 或 `VERIFIED_DEVICE`，最终
结论只能由 lead 的 final SHA + 重审 + 真实 CI/发布证据另行更新。

## 2026-12-16 v0.1.65 正式发布验收（发布范围）

目标：`v0.1.65` tag 剥离提交 `569dcc2f187355c4b4672907f7267d04d65b7020`（tag annotated `7e1732791e8f7c649a5fbb6aeba5f8e4640b9856`）；
Apple `7931887`、Android `f580521`（0.1.65/753）、Satelite `80cf7deb`（0.1.65/77）。本节聚焦发布结果，代码变化见
[`releases/v0.1.65.md`](releases/v0.1.65.md)，发布身份见 [`modules/ci-release.md`](modules/ci-release.md) `v0.1.65 发布事实`。

| 面 | 证据/结果 | 边界 |
| --- | --- | --- |
| 内核 Release | `Kernel release` `49871963508` attempt 2 success；`v0.1.65` 非 draft/prerelease，11 项附件、无 DMG、`SHA256SUMS` 1,035 B，正文非空，`published_at=2026-12-16T19:08:19Z` | 不把设备行为写成通过 |
| 发布批准 | `release-approval/v0.1.65`（`3551c9dd…`）→ `569dcc2f`；证据 Verify `49861490304`（attempt 2）、Release contract `49861490239`、native-macos `49861545057`；Codex `IOS-FI-20261216-06` 技术签收，用户明确批准 | 真机项单独列边界 |
| Android/AAR | ARM64 producer `49855689375`、x86_64 `49855699262`；binding/client lock 全链 PASS；SFA APK 两个 ABI 在 Release 中公开 | 真机 VPNService/Doze 未验 |
| Satelite | `Release APK` `49880813613` success；tag `v0.1.65`→`80cf7deb`；公开 Release 5 项附件，`signature_state=signed-by-user` | 真机安装未验 |
| TestFlight | preflight `49880830645`、upload `49881149445` success；构建号 `202612161912`（iOS/macOS） | ASC 处理完成与内部测试组可用性未回读；仍只记上传层 |
| 真机与文件提供方 | `IOS-FI-01`/`IOS-FI-04` 的重签安装、Files/iCloud 回调、系统“文件”打开 BPF、保存后重启加载 | `NEEDS_DEVICE`；用户已明确批准按此边界发布，不写成真机 PASS |

发布后文档提交前本地检查：`check-knowledge-facts.py`、`check-release-pages.py`、`git diff --check`（结果记入交接与任务台账）。

## 2026-12-16 Apple 自签导入与 Hako UI 审计（发布后修复，任务范围）

目标为 Apple pin `7931887adec1e801a60a683a81c2e164f1cdf874`（代码 `4a7dc8e`/`72bf368`/`9ed67b2`，任务范围
Apple `KNOWLEDGE` 索引/订正 `422af46`、`1ed649e`、`13fd0dc`、`7931887`）；当前父仓消费 pin 与锁见 `release/source-lock.json` 与
`KNOWLEDGE/BASELINE.md`。本节只是任务范围复验入口，不改变 `v0.1.64` 的正式发布验收。

| 范围 | 复验命令或检查 | 结果/边界 |
| --- | --- | --- |
| iPhone 自签配置导入门禁 | Apple 仓 `python scripts/dev/check_apple_profile_import.py` 与 `test_check_apple_profile_import.py` | 6 项 PASS + 正例/6 负例按设计；静态/负例 |
| Hako 活动页接线门禁 | `check_apple_hako_activity.py` 与负例 | PASS + 正例/3 负例按设计；静态 |
| 全面 Hako UI 审计门禁 | `check_apple_hako_ui_repairs.py` 与负例 | 15 项 PASS + 正例/27 负例按设计；静态 |
| 换选/保存时序定向反例 | Host `test_imported_file_staging.swift` | 7 checks PASS，含保存已取得 A、换选 B 随后完成时 A 仍可读；宿主 |
| Codex 复审定向回归 | `GroupActionStateTests`（HakoSubscriptionUsage CoreTests）与宿主 Swift smoke | 旧测速/重连、三次展开失败归属、双失败确认回退、流快照覆盖/确认（5 项）；宿主 smoke PASS；Apple 单测 CI 重跑后回读 |
| 既有 UI 边界与解析 | Apple 仓 `audit_apple_ui_boundary.py --only ...`、`check_swift_structure.py`、`check_hako_macos_parse.py` | 选定边界检查 PASS、结构平衡、iOS/macOS parse `56/0/0`；不是 Swift 类型检查 |
| 宿主 Swift 暂存检查 | Apple 仓 `swiftc` 运行 `scripts/dev/test_imported_file_staging.swift` | 6 项 PASS（Swift 6.3.3/Windows，仅暂存逻辑） |
| CI 编译与自签 IPA | 父仓 `client-apple.yml` 的 iOS selfsign / macOS+单测运行；结果与产物读回记入本专项台账 | 未在本节前写成 PASS；以台账实际 run 与制品契约回读为准 |
| 真机/文件提供方/系统打开 | 重签安装、Files/iCloud 回调、系统“文件”打开 BPF、保存后重启加载 | `NEEDS_DEVICE`；`IOS-FI-01`/`IOS-FI-04` 外部缺口 |

当时本地宿主没有 Apple 设备、Xcode 或签名身份（最终 v0.1.69 的真实 macOS CI 编译/打包另见顶部；本地检查仍不得替代）；静态门禁、结构解析和宿主 Swift 检查不得提升为
真机或 Swift 类型检查结果。

## 0.1.64 定向复检（Scoped acceptance）

目标：`v0.1.64` tag 剥离提交 `5f545dc7f06db0684d2637cfcd7c65edf7976d73`；代码及候选树
`c08c451f1` / `6380c92eeb` / `4c7a83abc`，文档审阅提交 `f488a8936`。本节是复验入口；单元/竞态验证见
发布事实块，设备与互通未验。

| 范围 | 定向复验命令或检查 |
| --- | --- |
| HTTP 回退关闭与 body 所有权 | `go test -tags "$(cat release/DEFAULT_BUILD_TAGS_OTHERS)" -run 'TestHTTP2Fallback\|TestTheFallbackChokePoint\|TestClosingTheTransport\|TestACordoned' ./common/httpclient/` |
| libbox 监听器 fence/身份/one-shot 与 TUN DNS | `go test -tags "$(cat release/DEFAULT_BUILD_TAGS_OTHERS)" -run 'TestMonitorRegistration\|TestClosedMonitorRegistration\|TestAClosedMonitor\|TestPlatformMonitor\|TestTunOptions' ./experimental/libbox/` |
| auto_redirect 决策 | `go test -tags "$(cat release/DEFAULT_BUILD_TAGS_OTHERS)" -run 'TestAutoRedirectDecision\|TestEffectiveOptions' ./daemon/` |
| MASQUE 用户维度与本地 ICMP | `go test -tags "$(cat release/DEFAULT_BUILD_TAGS_OTHERS)" -run 'TestWriteInboundBuffersWithUser\|TestServerLocalICMP' ./transport/masque/` |
| route-set 描述符契约 | `go test -tags "$(cat release/DEFAULT_BUILD_TAGS_OTHERS)" -run 'TestRouteAddressSetDescriptorContract' ./protocol/tun/` |
| Android 客户端注册表 | 在 `clients/android@368b65103244` 上运行纯 JVM 测试 `InterfaceListenerRegistryTest`（本轮本地 Gradle 编译/测试通过） |
| 发布门禁 | `python scripts/ci/check-knowledge-facts.py`；`python scripts/ci/check-release-pages.py`；`git diff --check`；结果与未执行项写入交接 |

未执行/未验证项：真机 Apple split-route/macOS native-TUN、Android VPNService/Doze、桌面/USBIP、
MASQUE 互通、HTTP 真实网络并发关闭；`GetBody` 失败路径与 H3 race×H2→H1 body 释放见
`modules/http-client-fallback.md` 0.1.64 节，不写成已关闭。

## 0.1.46 定向复检（Scoped acceptance）

目标 `c795bb5cbbcd9b6a4d2d2f18e854b629915335f5`；证据与范围见 [专题刷新](CALIBRATION-0.1.46.md)。

| 范围 | 复检与判定 |
| --- | --- |
| TrustTunnel 回退 | `go test -tags with_quic ./option ./protocol/trusttunnel ./transport/trusttunnel`；覆盖真实 relay 黑洞、H2 载荷、按需 H3 恢复、TLS 拒绝与代次竞态；无 QUIC 的运行不能替代 |
| DNS 选举同步复发 | `go test -run '^TestFastestWinExpiryTriggersReelection$' -count=1000 -cpu=1,2,8,32 -failfast -timeout=90s ./dns/transport/group`；确认收集器结束再触发过期重选 |
| 发布前账本 | 完整历史下 `python scripts/ci/check-upstream-retirement.py` 和 `python scripts/ci/check-knowledge-facts.py`，不以 Verify 成功代替独立账本 |
| 发布与重跑身份 | 最终 SHA 门禁、preparation、正式 run；Apple resolver/Libbox/消费者 attempt 一致；内核与 Satelite 分别回读，见 Release 指引 |

## 0.1.45 专题验收入口（固定源码 3032ca5）

下表是对应源码的定向复查入口，属于源码/单元/本机 loopback 层级；原始历史运行与最终候选运行必须分别看 [刷新报告](KNOWLEDGE_REFRESH_2026-11-13.md) 和归档包，不能把测试存在当作本次已运行。

| 范围 | 定向命令或检查 |
| --- | --- |
| TrustTunnel、AWG 与 WG | `go test -tags 'with_trusttunnel,with_awg,with_wireguard,with_quic' ./protocol/trusttunnel/... ./transport/trusttunnel/... ./protocol/wireguard/... ./transport/wireguard/...` |
| XHTTP、创建与驻留 | `go test -tags 'with_xhttp,with_quic' ./transport/v2rayxhttp/... ./transport/v2rayhttp/... ./common/resourceguard/... ./adapter/...` |
| DNS、规则、URLTest、Provider | `go test ./dns/... ./route/rule/... ./common/urltest/... ./adapter/provider/... ./common/artifact/... ./common/configtx/...` |
| 配置与诊断 | `go test ./daemon/... ./experimental/libbox/...`；需用目标平台构建档位复验门禁 |
| 依赖和发布合同 | `python scripts/ci/release-freeze.py verify`；对照当前 `release/source-lock.json`、`go.mod` 与客户端 gitlink；命令以脚本现有 CLI 为准 |

v0.1.44 的已发布 CI 只证明当时的发布目标。本轮 25/25 代码完整性复核只覆盖指定 25 项；原审核中保留的 19 项和设备/性能层级不因此升级为已验证。报告中的 WG/AWG 并发与协议性能数字是特定 WSL2 本机台架结果，不直接代表公网或设备收益。


## 出站 Provider

初始目标见 [BASELINE.md](BASELINE.md) 的 2026-11-07 专题 SHA；v0.1.44 的发布目标和证据见下方。以下本地命令来自该专题及后续修复的复验记录，证据范围为相应源码与测试，并不自动覆盖所有平台。

| 验收范围 | 复验命令 |
| --- | --- |
| 配置、订阅解析、缓存、更新及组成员 | `go test -count=1 -tags "$windows_tags" ./adapter/provider/... ./provider/... ./protocol/group ./option ./experimental/cachefile` |
| Box 和 Clash API 集成 | `go test -count=1 -tags "$windows_tags" -run Provider .` |
| 出站图动态校验（Replace / 组成员发布 / Remove） | `go test -count=1 -tags "$windows_tags" ./adapter/outbound/... ./adapter/provider/... ./protocol/group/...` |
| 纯 Provider 组作为根与 detour、异步发布、A→B 替换、刷新拒绝、下载引导环 | `go test -count=1 -tags "$windows_tags" -run 'Provider' .` |
| 启动期 pending 语义（试运行） | `go test -count=1 -tags "$windows_tags" ./common/physicalpath/...` |
| race（需要 cgo；Windows 用 mingw gcc，Swift clang 不支持 race 需要的 `-mthreads`） | `CGO_ENABLED=1 CC=<mingw-gcc> go test -count=1 -race -tags "$windows_tags" ./common/physicalpath/... ./adapter/outbound/... ./adapter/provider/... ./protocol/group/...` |
| 同标签替换窗口、失败轮次保留、urltest/多 Provider/关闭、直接与 DNS 引用保留 | `go test -count=1 -tags "$windows_tags" -run 'TestSameTag|TestConcurrentDials|TestURLTestSameTag|TestMultiProviderSameTag|TestCloseWithARetired|TestFailedPublication|TestRetiredObject' ./adapter/provider/... ./adapter/outbound/...` |
| 取得成员到拨号交接的租约（单/多用户、连续替换、ListenPacket、并行拨号） | `go test -count=1 -tags "$windows_tags" -run 'TestDialHoldingTheOldSelection|TestMultipleDialUsers|TestRepeatedReplacementClosesOnlyUnused|TestListenPacketHolding|TestParallelDialHolding' ./adapter/provider/...` |
| 租约的判断/计数临界区、移除标签快路径、Remove 在租约中延后关闭、selector 重试与拒绝 | `go test -count=1 -run 'TestAcquireOutbound|TestRemoveDefersClose' ./adapter/outbound`；`go test -count=1 -run 'TestSelectorRetriesAfterALeaseRejection|TestSelectorRefusesAfterRepeatedLeaseRejections' ./protocol/group` |
| DNS 下载引导环、use_all 诊断、过滤空组、fast_path、静态 detour、Provider 成员能力、原配置端到端 | `go test -count=1 -tags "$windows_tags" -run 'TestProviderDownloadDNS|TestUseAllProviders|TestProviderGroupFilters|TestFastPathOnProviderOnly|TestStaticDetourToARemoteProviderNode|TestProviderTCPOnly|TestProviderChainEndToEnd' .` |
| 生成 schema 与跟踪文件一致 | `go test -count=1 -tags "$server_tags" -run TestTrackedSchemaMatchesTheGenerator ./cmd/sing-box` |
| 根级示例可加载 | 用 `$server_tags` 构建 `./cmd/sing-box`，对配置参考和扩展示例中的完整根级 JSON 运行 `sing-box check -c <file>` |

`windows_tags` 和 `server_tags` 分别读取 `release/DEFAULT_BUILD_TAGS_WINDOWS` 与 `release/DEFAULT_BUILD_TAGS_OTHERS`。不带 `-race` 的结果只覆盖列出的测试和示例加载，不代表线上下载或设备行为。

DNS 解析形成的下载引导环已在后续修复中纳入检查。仍有限制：Provider 成员发布时不重跑 TCP/UDP 能力试运行，Clash `/providers/proxies` 仍是桩；见[出站 Provider 模块](modules/outbound-provider.md)。

## v0.1.44 发布验收（Release acceptance）

| 需求 | 证据与边界 |
| --- | --- |
| 最终候选门禁 | `VERIFIED_CI`：[Verify 42391024793](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/42391024793)、[Release contract 42391024692](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/42391024692) 和 [preparation 42391062041](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/42391062041) 均成功，`head_sha` 为 `3b6ec64f7145a2add99656d47caaa4f22a1cc478`。 |
| 正式构建、race、stage、publish | `VERIFIED_CI`：[Kernel release 42391992312](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/42391992312) 全部必需作业成功；公开 tag 剥离到同一 SHA。 |
| 公开附件与说明 | `VERIFIED_CI` 加 API 回读：8 项附件、非 draft、非 prerelease；自动发布时正文为空，发布后已补写，回读为 1,518 字符。工作流内部验证摘要，未在本机下载复算字节。 |
| iOS 隧道接管、本地回环在设备上运行 | `NEEDS_DEVICE`：构建和源码测试不能证明签名后真机 NE route/reload 或 SideStore 续签。 |
| Satelite Android APK | `VERIFIED_CI`：[Release APK 42393794665](https://github.com/Piggy-Cat-bit-shadow/satelite-one/actions/runs/42393794665) 为客户端 `v0.1.44` tag push，构建与 publish 成功；日志 `signed-by-user`、双 ABI bundle OK；公开 [Release](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.44) 5 项附件经 API 回读。没有本机重新下载复算或设备安装证据。 |

## v0.1.39 增量验收（Historical delta acceptance）

| 需求 | 层级与已有依据 | 复查 / 环境 |
| --- | --- | --- |
| 单许可、类别、取消和状态版本 | VERIFIED_SOURCE；源码与回归测试已核对 | 见 resource-admission 模块；本地 Go，race 需可用工具链 |
| iOS 回环覆盖与读取接口 | VERIFIED_SOURCE；daemon/libbox/tun 测试位置 | `go test ./daemon ./experimental/libbox ./protocol/tun -run 'Loopback|DeviceLayout|TemporaryDirectory|Bindable'` |
| IPv4-mapped 回环地址分族（配置→有效 TUN 选项→libbox getter） | VERIFIED_UNIT：修复前有效 IPv4 列表为空、不可复现通过；修复后两段测试通过 | `go test -count=1 ./protocol/tun ./experimental/libbox -run 'TestConfiguredIPv4MappedLoopbackAddress|TestConfiguredMappedLoopbackReachesTheCorrectGetter'` |
| AnyTLS 无 guard 放大与有 guard 并发上限 | VERIFIED_UNIT：修复前 2 ms 竞态在 CPU 负载下实际 180/183/199；确定性 barrier 版本在同样负载下 30 次 `-race` 通过 | `go test -count=1 -race -run 'TestSessionBurstWithoutGuardReproducesTheAmplification|TestSessionBurstWithGuardBoundsConcurrentCreation' ./protocol/anytls/` |
| 深路径确实可 bind | 既有 Darwin CI 与测试记录，非本次新测 | Darwin 真 bind，Windows 路径算术不能替代 |
| 默认 TCP / 显式 MPTCP | VERIFIED_SOURCE；Linux getsockopt 测试 | `go test ./common/listener ./common/netx -run 'MPTCP|Multipath' -v`，区分 SKIP |
| Cronet Linux 匿名 socketpair 修复 | API 核对旧红、新 purego/cgo 绿的运行；当前消费源码含修复 | [证据与 SHA](reports/release/cronet-patch5-linux-dns-2026-11-05.md) |
| 最终标签的发布与公开资产 | VERIFIED_CI（运行结论）；API资产元数据，不是本次字节复验 | [校准记录](CALIBRATION-2026-11-05.md)，Verify attempt2 与 Release 链接 |
| SideStore、NE route/reload、不同重签环境 | 既有部分用户反馈；完整场景 NEEDS_DEVICE | 按 [用户指南](../docs/IOS-SELFSIGN-AND-LOOPBACK.md) 在对应设备验收 |
| 历史性能 | 已归档对应主机、SDK、负载条件；本轮未新测 | [性能专页](../docs/PERFORMANCE-COMPARISONS.md)，不提升到当前设备结果 |

旧条目的 PASS/SKIP 仍保留其日期与提交，不能因本表新增就追认全部历史项目通过。

## 2026-10-29 增量证据（delta evidence）

| 需求 | 所述目标上的证据 | 限制 / 复检 |
|---|---|---|
| 端点本地裁决与回退 | `adapter/host_test.go`；本地 `go test ./adapter` 通过 | 只是单元级裁决；`go test ./adapter -run TestJudgeHostFlow -count=1` |
| 冻结的 pin 与代码树一致 | 本地 `release-freeze.py verify --lock release/source-lock.json` 通过 | Desktop 的嵌套 dashboard 因缺少检出而被 SKIPPED；版本不一致只作备注 |
| 冻结行为 | `scripts/ci/test-release-freeze.py`：本地 35 项通过 | fixture 使用录制下来的来源；没有执行在线发布 |
| 发布/Apple 工作流结构 | `scripts/ci/check-release-workflows.py`：本地 159 项通过 | 只是结构检查，不是执行或产物证据 |
| Apple 输入冲突规则 | `scripts/ci/test-apple-client-input.sh`：本地 13 项通过 | 不构建 Apple 应用 |
| 客户端 ABI gitlink | `check-libbox-abi.sh --pin-only` 在 `0067b03` 处本地通过，覆盖 Apple `044e6d5` 与 Android `c7837107` | 只比对 pin；完整扫描是另一项 CI 结果 |
| Apple 客户端构建 | [macOS run 40776674407](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/40776674407) 在父仓库 `ed0f3dc` 处成功；[iOS run 40819615363](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/40819615363) 在父仓库 `0067b03` 处成功，Apple 为 `044e6d5` | 每次运行都跳过了另一平台的作业；不是设备证据 |
| 历史目标 CI | `dbcfc1d` 处的 Verify run 40765511913 已取消 | 对该 SHA 不构成通过 |
| Apple beta fixture 套件 | 本地 Windows 运行：99 项通过，2 项因 `ditto` 不可用而失败 | 安装/复制断言 BLOCKED_BY_ENVIRONMENT；需在 macOS 上重跑 |
| v0.1.34 目标 CI | [Verify 40819594893](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/40819594893) 在 `0067b03` 处成功 | 运行级 CI 证据；不是设备行为 |

验收条目应写明需求、已有证据、证据级别和复查方法。缺少可复查的证据时，应标记为
`UNVERIFIED`，不能只因为源码中声明了检查就认定它已经通过。

## 如何阅读本文件（How to read this file）

以下记录使用 Windows 上本地缓存的 Go 1.26.10 工具链，目标为包含 `cb71cf80d72` 的较新分支状态。各项结果及其适用范围如下：

- `./adapter` 的 `TestScopeClose` 测试、
  `./protocol/tun` 的三个当前 FakeIP 范围 L0 测试，以及 `./experimental/cachefile` 的 `TestFakeIPSaveMetadataReportsAFailedFlush` 都通过。
  这些单元测试既证明不了已退役范围的 L0 防护，也证明不了物理设备上的行为。

- 使用相同工具链时，`go test -tags p2ios ./experimental/libbox -run TestPlatformMonitor -count=1` 借助测试替身，通过了监控顺序和刷新期间关闭的测试。

- `./common/trafficsched` 有三个聚焦测试也在 Go 1.26.10 下通过，分别针对惰性默认值、优先级下限和被拒绝数据包的所有权；
  它们是单元证据，不是吞吐基准。

- `./protocol/tun` 的 `TestInFlightCallbackUnderCloseIsOrdered` 也在 Go 1.26.10 下通过；该测试没有运行 Linux 自动重定向会话，
  也不能证明关闭时会等待每个规则集观察者退出。

- 同一分支状态下，`scripts/ci/check-libbox-abi.sh --pin-only` 在 MSYS2 bash 下通过：Android 和 Apple 的 gitlink 与脚本期望的修订一致。
  它没有跑完整的 ABI 或客户端调用点扫描，输出里 gomobile pin 报为 unknown。

- `TestTrackedSchemaMatchesTheGenerator` 在 Go 1.26.10 与 `DEFAULT_BUILD_TAGS_OTHERS` 下本地通过；该测试比较本代码树中受版本管理的 schema 与生成器输出。

- Go 1.26.10、MSYS2 bash 加 `GOPROXY=off` 下，`check-go-module-integrity.sh --require-checked test` 对全部三个发现的模块通过。
  它检查了 tidy/只读模块图和根包/测试 fork 替换的一致性（含 31 条 Cronet 路径）；没有运行 `--verify`，也没有验证原生产物的完整性。

- `./route` 的三个数据包目的地守卫测试在 Go 1.26.10 下通过，分别针对 memo 增长、键规范化和无匹配行为。增长测试直接插入键，不能视为攻击测试。

- 两个具名的可复用 owner 能力测试，加上针对真实 HTTP 管理器的退役遍历测试，也在 Go 1.26.10 下本地通过；它们并没有枚举所有可能的 owner。

- `./protocol/mieru` 选定的回退选项、冷却/探测、启动回滚和过期代次测试在 Go 1.26.10 下通过；这证明不了与外部 Mieru 的互操作。

- `./protocol/tailscale` 的 `TestTailnetDomainsMatch` 和三个具名的系统绑定 getter 清理测试在 Go 1.26.10 下带 `with_tailscale` 通过，
  用的是本地测试 fixture，不是 tailnet。

- `./route` 的三个 failover-shim 测试在 Go 1.26.10 下通过，分别针对并行能力转发、普通叶子拨号和数据包路径边界。

- 匹配 `^TestQUICSniffContext` 的 `./common/sniff` 测试在 Go 1.26.10 下通过；旧的 `TestQUICOwnership` 过滤没匹配到任何测试，已在下方更正。

- `./service/oomkiller`、`./common/listener`、`./transport/device` 与 `./protocol/ssh` 的未过滤包测试在 Windows、Go 1.26.10 下通过。
  它们没跑仅限 Linux 的 namespace 或通配符冲突测试、Darwin 压力集成测试，也没用真实 TUN 设备。

- 设备分类器里显式列出的 Windows errno 覆盖范围，比它注释所暗示的更窄；见 `modules/core-lifecycle-runtime.md`。

- 在该主机上，聚焦的 HTTP/SSH 嗅探分片、半关闭生命周期和 XMUX 默认/退役测试也通过；它们证明不了真实设备上的恢复，也证明不了对端互操作。

基线后检查于 2026-10-28 在目标 `011f3fdcd99` 上本地运行（单元测试，不是设备或 CI 证据）：

| 需求 | 测试 | 结果 |
|---|---|---|
| TUN 启动/重置交接与启动后更新 | `go test ./protocol/tun -run TestInterfaceUpdated -count=1` | PASS |
| 双栈 family 空应答的日志记录 | `go test ./dns -run 'TestFamilyProbeEmptyAnswerIsNotAnError\|TestUnquietEmptyAnswerStillLogsAnError' -count=1` | PASS |
| 已知 FakeIP 域 / 分片嗅探 | `go test ./route -run 'TestPacketSniffKnownFakeIPDomainDecision\|TestKnownFakeIPDestinationStopsFragmentedSniffOnFirstDatagram' -count=1` | PASS |
| family 查找的代次与稳定转换所有权 | `go test ./dns ./common/dialer -run 'TestLookupFamiliesDoesNotMixGenerations\|TestDialEpochPredicate\|TestDialPrefersTheAtomicSnapshotWhenOffered' -count=1` | PASS |
| 快速路径默认值与显式 false | `go test ./route -run 'TestFastPathUnsetAndTrueAreIndistinguishable\|TestFastPathFalseOnlySuppressesTheIntrinsicShape\|TestDirectFastPathSurvivesTransparentSelectorWithNoPolicy\|TestDirectFastPathSelectorExplicitFalseSuppressesTheAttempt' -count=1` | PASS |

上面的竖线转义是 Markdown 表格转义；在 shell 正则里请用普通的 `|`。

同一台 Windows 主机、同一个目标上，以下包的未过滤包测试通过：`./dns`、
`./dns/transport/...`、`./route/rule/...`、`./common/dialer`、`./common/physicalpath`、
`./protocol/tun`、`./common/sniff`、`./common/bufgeom`、`./common/runtimecoord`、`./common/power`、
`./protocol/masque`、`./transport/masque`、`./transport/http`、`./protocol/vless/...` 与
`./protocol/anytls`。`./protocol/snell` 报告没有测试文件。这些本地包结果证明不了互操作，
也证明不了其他操作系统上的行为。

分支推进到 `cb71cf80d72`、更新 `cronet-go/all` pin 之后，未过滤的
`go test ./protocol/group ./common/httpclient ./protocol/tuic -count=1` 也通过。这没有测到 Cronet 原生客户端。

`DEFAULT_BUILD_TAGS_OTHERS` 下，根包测试 `TestADNSTransportDetourMustCarryTheQuery` 与
`TestAnHTTPClientDetourMustCarryTheConfiguredTransports` 在较新分支状态下通过。Mieru
的失败分类和回滚测试也在本地通过；它们证明不了互操作。
较新分支状态下，未过滤的 `go test ./transport/v2rayxhttp -count=1` 也在本地通过，包括不用额外构建标签就能跑的 packet-up 测试。
同一分支状态下 `go test ./option ./adapter/outbound ./common/trafficclass -count=1`
通过；这是本地单元证据，不是平台或部署认证。
三个根包 `TestBoxClose*` 测试（重复/并发关闭与错误保留）在 `DEFAULT_BUILD_TAGS_OTHERS` 下通过；
这次没开 race，证明不了每一种 panic 或并发交错。
四个选定的 `./route` 测试（通知合并、确认离线恢复、短间隔、跨接口交接）也在本地通过；
它们不能替代真实设备切换测试。
`./route` 的三个电源上报 Fast Path 拒绝/排序/上下文测试也在本地通过。
两个应用层 AAAA 抑制/缓存测试和两个 TUN 仅 IPv4 选项归约测试在本地通过；确认的只是这些测试路径，
不是设备上的运行时地址重配。
选定的 `./protocol/shadowtls` 首记录超时、监听器清理和握手目标清理测试在本地通过；这不是与外部回退服务器互操作的证据。
Tailscale、OpenVPN 与 OpenConnect 的端点自有解析器退役测试在 `with_tailscale` 下本地通过；
它们覆盖的是目标池遍历，不是真实网络切换。
选定的 `common/srs` 截断、校验和与解压预算测试，以及 `route/rule` 远程流测试，在本地通过；它们证明不了对每一个在线服务器的行为。
`TestCommandServerCloseClosesTheBox` 在这台 Windows 主机上带 `p2ios` 与其他平台构建 profile 通过；
该测试不是移动设备生命周期运行的证据。

`go test -tags with_quic ./transport/masque -run 'TestWriteBatchChunksABurstAboveTheQueueCapacity|TestWriteBatchFallsBackOnlyForTheRefusedTail' -count=1 -v`
通过了这两个具名测试。未加标签的运行不会选中其中任何一个，所以上文未加标签的包结果不能当块所有权的证据。
带标签的 HTTP/3 默认值测试 `TestHTTP3MigrationEnabledByDefaultForClient`、
`TestMASQUEH3PathManagerDefaultsToEnabled` 以及 `TestParseBBRProfileUnsetKeepsTheLibraryDefault`
也在本地通过；它们证明不了真实网络上的迁移。
Naive 的 `TestH3Fallback` 各用例在 `with_naive_outbound,with_purego` 下通过，用一个临时 modfile
把干净的本地 Cronet 检出替换到 pin 的 `c9c0e6ec8845`。这是针对本地源码的单元证据，
证明不了已测试下载的模块、原生 ABI 或在线对端。同一本地替换设置下，未过滤的 Naive 包套件也通过。

在这台 Windows 主机上，未过滤的 `go test ./route -count=1` 在 570 秒后**失败**：
`TestTeardown_OneSidedCompletionNeverRunsOnClose` 等待对端接收请求，120 秒后超时。
随后单独跑这个测试，0.01 秒就通过。套件失败不算通过，它的成因也没有被单独重跑确立。

在 Windows 10 Enterprise LTSC 2021 build 19044、Go 1.25.5 上，范围更广的
`go test -tags with_utls ./common/tls -count=1` **失败**：`TestWindowsClientHandshakeTLS13`、
`TestWindowsClientRoundtripTLS13` 与 `TestWindowsClientTLS13PostHandshakeConcurrentWrite`
返回 `tls handshake: read handshake: unexpected EOF`；一次过滤重跑复现了全部三个失败。
成因尚未确立。同一主机上，过滤后的 uTLS 指纹/ECH 与首飞变换测试通过。两项结果都证明不了其他 Windows 版本上的行为。

* 先确定当前工具链，再从仓库根目录运行根包命令；`modules/ci-release.md` §4 里的设置是历史示例，不是可移植的要求。
* `$OTHERS` = `release/DEFAULT_BUILD_TAGS_OTHERS` 的内容。**大多数命令需要它**，缺了它根包测试会失败。
* `BLOCKED_BY_ENVIRONMENT` 表示某项检查在所述主机或运行中不可用；它不是通过，也不意味着别的环境跑不了它。
* 下面的历史行并不因为声明了工作流就成为 `VERIFIED_CI`。单独核对的发布运行及其确切 SHA 见 Windows daemon 模块。
* 除非某行指明了更新的目标或运行，它的测试结果都是历史的 v0.1.9 证据；为复检列出的命令，并不证明它在这次校准期间被执行过。

## 下面每条命令里的句点都至关重要（The `.` in every command below is load-bearing）

有好几行都用 `go test -count=1 -tags "$OTHERS" -run <TestName> .` 复检。末尾的 `.` 是**根包**，
而这些命令按**测试函数名**过滤，不按文件。仓库整理（repository-tidy）过程绝不能忽略两个后果：

1. **重命名根包 `*_test.go` 文件对这里的每条命令都不可见**——它不动任何函数名。
   重命名是安全的，`.github/`、`Makefile` 或 `scripts/` 里也都没引用任何根包测试文件名，所以不会破坏什么。
2. **移动一个文件就不是了。** 把测试迁到子包，会让它的 `-run` 过滤器悄悄指向一个不含该测试的包：
   命令仍可能以 0 退出，但没有运行目标测试。因此迁移测试时必须同步更新命令，并确认确实选中了预期用例。

历史上的卫生审计查过 **28 个根包测试文件**。它们的测试名和包归属是那个修订上命令的一部分；
用这些数字之前，请重新盘点当前代码树：

* **9 个是 `package box`（内部包），原则上无法移动。** 它们碰到只有根包才可用的标识符：
  `&Box{ctx:, scope:, statusView:, statusResolver:}` 这类基于未导出字段的复合字面量，还有
  `newStatusSurface`、`releasePowerGovernor`、`applyPauseEvent`、`lifecycle{}`、`deviceAxis`、
  `reconcileScreenState`、`reconcileLockState`、`ensureURLTestServices`。没有任何导出构造器会产生这些形态，
  所以这些测试根本不存在外部形式——改 package 子句同样做不到。
* **19 个是 `package box_test`，挡路的是机械性障碍，不是语义性障碍。** 这十九个都调用同一个只有根包可用的 fixture
  `newBoxFromConfig`（`box_cross_kind_cycle_test.go:91`）。函数体只用导出 API，所以这个辅助函数可以搬——
  但每一种方案（按目的地各复制一份、抽一个共享的测试支持包，或把十九个一起移动）都是改动测试**内容**，
  超出卫生审计的范围。宿主文件的影响面最大，真要移动必须最后移。

一次干净的 `go vet -tags "$OTHERS" .` 就能证明第二组不碰任何根包内部：Go 会把 `box`
与 `box_test` 当作同一目录下的两个包编译，并禁止外部包命名未导出标识符。已验证，退出码 0；
十九个文件也都不含 `reflect`、`unsafe` 或 `go:linkname`。

**覆盖范围说明，2026-10-28：** `verify.yml` 在 `cd test` 之后运行 `TestNetLogEventCount`，
所以那是独立测试模块的根包，不是主模块的根包。主模块未加标签的 `go test -run '^$' ./...` 只做编译，
它列出的 race 包也不含主根包。所链接的 Verify 运行有自己的 SHA；在把具体测试覆盖归到
该运行或更晚的修订之前，请先看清它的作业和命令。

---

## 1. 核心生命周期与运行时协调（Core lifecycle and runtime coordination）

| # | 需求 | 证据 | 级别 | 复检 | 环境 |
|---|---|---|---|---|---|
| 1.1 | 注册到正在关闭的 Scope 上的清理函数，会在注册它的 goroutine 上同步执行，绝不会被丢弃 | `adapter/lifecycle.go:112-138`；`adapter/lifecycle*_test.go` | VERIFIED_UNIT + VERIFIED_SOURCE | `go test -count=1 ./adapter/...` | Go |
| 1.2 | `Scope.Close` 不等正在进行的 `Start`，也不并入迟到的清理错误 | `adapter/lifecycle_close_boundary_test.go`（4 个具名测试） | VERIFIED_UNIT | `go test -count=1 -run 'TestScopeClose' ./adapter/` | Go |
| 1.3 | 网络代次单调递增；被取代的租约不能完成操作，也不能释放较新的租约 | `common/runtimecoord/coordinator.go:80-104`, `:282-310`；`coordinator_test.go`, `lease_test.go` | VERIFIED_UNIT | `go test -count=1 ./common/runtimecoord/...` | Go |
| 1.4 | 退役遍历覆盖全部四个池（outbound、endpoint、DNS 传输、HTTP 客户端管理器） | `route/reference.go:440-494`；`route/reference_coverage_stress_test.go` | VERIFIED_UNIT | `go test -count=1 ./route/...` | Go |
| 1.5 | XHTTP 客户端保留 `ReuseSuspect` 能力，HTTP 管理器也仍然可达 | `route/reusable_owner_inventory_test.go` 断言的是具名 owner，不是全局计数 | VERIFIED_UNIT（只有已命名用例的本地结果） | `go test -count=1 -run 'TestTheReusableOwnersTheWalkIsDocumentedToReachKeepTheirCapabilities\|TestTheWalkReachesTheRealHTTPClientManager' ./route/` | Go |
| 1.6 | 启动/关闭顺序（`EstablishInitialNetworkEnvironment` 最后；governor 先于 scope） | `box.go:1166-1168`, `:1210-1224`；`box_close_test.go` | VERIFIED_SOURCE + VERIFIED_UNIT | `go test -count=1 -tags "$OTHERS" -run TestClose .` | Go + 构建标签 |
| 1.7 | 100 次休眠/唤醒循环和 100 次网络切换都不泄漏 goroutine；`Close` 之后不会复活 | `box_lifecycle_stress_test.go` | VERIFIED_UNIT（未启用 `-race`） | `go test -count=1 -tags "$OTHERS" -v -run 'TestOneHundred\|TestNoResurrectionAfterClose' .` | Go + 构建标签 |
| 1.8 | adapter 与 route 通过 race 检查 | [Verify 40605271219](https://github.com/Piggy-Cat-bit-shadow/sing-box/actions/runs/40605271219) 的 race 作业在 `cb71cf80d72` 处记录 `ok` | 针对这些包和已测试交错的 VERIFIED_CI；Windows 本地 race 运行受阻 | `go test -race -count=1 ./adapter/... ./route/...`，在 Linux/macOS 上运行 | cgo |

## 2. 路径选择与启动期校验（Path selection and start-time validation）

| # | 需求 | 证据 | 级别 | 复检 | 环境 |
|---|---|---|---|---|---|
| 2.1 | 校验不发起拨号、不做解析、不改变选择、不消耗轮换 | `manager.go:235-237`；`manager_physicalpath_test.go:357-373` 断言 committed == 0 **并且** previewed == 0；`TestBuildNeverCallsADialingMethod` | VERIFIED_UNIT（+ 变异对照） | `go test -count=1 ./common/physicalpath/... ./adapter/outbound/...` | Go |
| 2.2 | `Hops` 是数据包顺序（离设备最近者在前），`ControlPath` 是下行顺序，不是反转 | `physicalpath.go:564-600`；`physicalpath_test.go:462-482` | VERIFIED_UNIT | `go test -count=1 -run TestControlPathIsShorterThanThePhysicalPath ./common/physicalpath/` | Go |
| 2.3 | 架在**真实**组之上时，控制组永远不会是物理跳 | `route/physicalpath_route_test.go` | VERIFIED_UNIT | `go test -count=1 -run TestControlGroupIsNotAPhysicalHop ./route/` | Go |
| 2.4 | 校验器不过度拒绝：11 个配置各自被接受，且各有一个被拒绝的孪生配置 | `box_static_validation_false_deny_test.go`（`TestFalseDenyMatrix`） | VERIFIED_UNIT | `go test -count=1 -tags "$OTHERS" -v -run TestFalseDenyMatrix .` | Go + 构建标签 |
| 2.5 | 消费者需求只能是可证明的；默认解析器是一条图边 | `box_static_validation_true_final_test.go` | VERIFIED_UNIT | `go test -count=1 -tags "$OTHERS" -v -run 'TestConsumerDemandContractIsProvableOnly\|TestTheDefaultDomainResolverIsAGraphEdge' .` | Go + 构建标签 |
| 2.6 | 跨类型环（outbound ↔ DNS 传输）在启动时被拒绝 | `box_cross_kind_cycle_test.go`；`box_static_validation_final_wire_test.go` | VERIFIED_UNIT | `go test -count=1 -tags "$OTHERS" -v -run TestCrossKind .` | Go + 构建标签 |
| 2.7 | `common/routeflow` 的需求语义 | **包内没有测试文件**；仅有 `common/routeflow/reach.go` | VERIFIED_SOURCE | `go test -count=1 ./common/routeflow/` → 报告 `[no test files]` | Go |
| 2.8 | 跨类型图**整体**上的健全性 | CK1–CK7 从未运行；只封闭了具名的缺口 | **UNKNOWN** | — | — |
| 2.9 | `PathNode.RequiredNetworks` 的语义 | **生产里只写**：2 个写入方、0 个生产读取方、5 个测试读取方 | VERIFIED_SOURCE — **FOLLOW-UP，不是契约** | `git grep -n RequiredNetworks` | git |

## 3. 嗅探（Sniff）

| # | 需求 | 证据 | 级别 | 复检 | 环境 |
|---|---|---|---|---|---|
| 3.1 | QUIC 包/数据报边界、合并包、畸形首部、`Length < 4` | 真实测试 + 两个 fuzz 目标 | VERIFIED_UNIT | `go test -count=1 ./common/sniff/...` | Go |
| 3.2 | 被保留的 QUIC 分片绝不会与调用方的数据报互为别名 | `TestQUICSniffContextOwnershipEndToEnd`, `TestQUICSniffContextFragmentsDoNotAliasTheDatagram` | VERIFIED_UNIT（针对这些测试的本地结果） | `go test -count=1 -run '^TestQUICSniffContext' ./common/sniff/` | Go |
| 3.3 | TLS 与 HTTP 门禁只在已测试的解析器边界内拒绝 | `sniff_gate_internal_test.go`, `http_gate_internal_test.go`；超过 500 个前缀 | VERIFIED_UNIT（针对所选用例） | `go test -count=1 -run 'Test(TLSFirstRecordGate\|TLSClientHelloGate\|HTTPGate)' ./common/sniff/` | Go |
| 3.4 | WireGuard 会被嗅探；uTP 的歧义是结构性的，刻意不收窄 | `TestSniffWireGuardUTPAmbiguityIsStructural` | VERIFIED_UNIT | `go test -count=1 -run TestSniffWireGuard ./common/sniff/` | Go |
| 3.5 | 分片 QUIC 的轮次上限为 64，放弃时会释放缓冲区 | `route/route.go:1211-1217`, `:1340-1347` | **仅 VERIFIED_SOURCE** — 无测试、无可复现测量 | 在 `route/*_test.go` 中 grep `maxSniffRounds` → 无结果 | — |
| 3.6 | 嗅探 goroutine 普查 | 在某次审计运行中为绿色；记录为**对负载敏感，且失败测试名会漂移** | VERIFIED_UNIT（单次运行）— **证明不了它不抖动** | 在负载下运行 `go test -count=5 ./common/sniff/...` | Go |
| 3.7 | QUIC 单帧 `ClientFirefox` 误报 | 已测量并记录；修复不在范围内 | VERIFIED_UNIT（证明其存在） | `quic_ownership_test.go:271-280` | Go |

## 4. DNS

| # | 需求 | 证据 | 级别 | 复检 | 环境 |
|---|---|---|---|---|---|
| 4.1 | settled 起点查询产生的带时间戳应答可以投递，但代次已变时不得提交；unsettled 起点的结果不会作为稳定结果投递 | `dns/client.go`；`dns/cross_generation_answer_contract_test.go` | VERIFIED_UNIT | `go test -count=1 ./dns/...` | Go |
| 4.2 | FakeIP 服务器无法应答目的地查找 | `8fad3e9b`；DNS 需求测试 | VERIFIED_UNIT | `go test -count=1 -run FakeIP ./dns/...` | Go |
| 4.3 | DNS 规则求值、缓存、反向映射与 FakeIP 代次 | `go test ./dns/...` 通过 | VERIFIED_UNIT | `go test -count=1 ./dns/...` | Go |
| 4.4 | `systemd-resolved` 的 goroutine 泄漏已修复 | **它确实已修复**，修复提交为 `6b495134c`（`signalLoopStop`/`signalLoopDone`/`signalLoopOnce`、stop-channel `select`，以及在 `Close` 中的**汇合**）—— `docs/RELEASE-CERTIFICATE.md:70-85` 已**过时** | VERIFIED_SOURCE；执行侧为 `BLOCKED_BY_ENVIRONMENT` | `git log -S'signalLoopStop' e4b7e692..a267e99`；然后需要 Linux + systemd-resolved | Linux |
| 4.5 | 多平台 DNS 环境矩阵 | 从未运行 | **UNVERIFIED** | — | 多平台 |
| 4.6 | 只有真实、单问题、应答段为空、SOA 负缓存 TTL 非零的 `NXDOMAIN` 才泛化到 QNAME；NODATA、错误 rcode、超时和以 CNAME 终结的应答都不会；`rewrite_ttl` 不能把“头部 0 / MINIMUM 为正”的权威值提升成可用值（权威值在重写前读取） | `dns/client_negative.go`（`authoritativeNegativeTTLFor`, `storeNXDomain`）；`dns/client.go:1120-1124`, `:2062`；`TestNXDomain_NoDataIsNotNameWide`, `...CNAMEChainIsNotWidenedToQNAME`, `...ZeroSOATTLIsNotPromotedByNameWide`, `...ErrorRcodesAreNotCached`, `...WideningGateReadsTheAuthoritativeNegativeTTL` | `VERIFIED_UNIT`：2026-12-04 `go test -count=1 -run TestNXDomain ./dns/` 得 28 PASS / 0 FAIL | `go test -count=1 -run 'TestNXDomain_(NoData\|CNAME\|ZeroSOA\|Error\|WideningGate)' ./dns/` | Go |
| 4.7 | 负缓存命中会针对当前问题重建，并报告剩余 TTL；键按传输、ECS 子网与环境做命名空间隔离；容量为 `min(cache_capacity, 2048)` | `dns/client_negative.go`（`loadNXDomain`, `nxdomainResponseFor`, `nxdomainCacheForCapacity`）；`TestNXDomain_AnsweredForEachTypeSeparately`, `...ReportsRemainingTTLNotOriginal`, `...DifferentTransportDoesNotShare`, `...ECSSubnetNamespaceIsSeparate`, `...EnvironmentNamespaceIsSeparate` | VERIFIED_SOURCE；测试存在，**未重跑** | `go test -count=1 -run 'TestNXDomain_(AnsweredForEachType\|ReportsRemainingTTL\|DifferentTransport\|ECSSubnet\|Environment)' ./dns/` | Go |

## 5. MASQUE / CONNECT-IP

| # | 需求 | 证据 | 级别 | 复检 | 环境 |
|---|---|---|---|---|---|
| 5.1 | Capsule 解析/序列化、地址与路由类型、跨协议重叠 | `transport/masque` 的 capsule 测试 | VERIFIED_UNIT | `go test -count=1 -timeout 8m -tags "$OTHERS" ./transport/masque/...` | Go + 构建标签 |
| 5.2 | 每个批块在所有权上是原子的；已接受的前缀不会被重放；替换会拒绝其所属的块 | `batch_chunk_test.go`, `batch_order_test.go` | VERIFIED_UNIT（就所有权而言），不是恰好一次传输 | 同上 | Go + 构建标签 |
| 5.3 | 会话/流拆除与关闭边界 | `shutdown_test.go`, `close_boundary*.go`, `scope_ownership_test.go` | VERIFIED_UNIT | 同上 | Go + 构建标签 |
| 5.4 | PTB 与三个 MTU 量值 | 五个 MTU 测试文件 | VERIFIED_UNIT | 同上 | Go + 构建标签 |
| 5.5 | 针对独立实现的 CONNECT-IP 互操作 | `test/jiejie/reference/connect_ip_go_interop_test.go`——本次校准没有跑这个参考套件；Verify 在独立模块里跑的是另一项选定测试 | **此处 UNVERIFIED** | `bash scripts/ci/run-jiejie-suite.sh` | bash + 网络 |
| 5.6 | macOS / H3 设备行为 | 从未运行 | **UNVERIFIED** | — | 设备 |
| 5.7 | 该包自身的测试套件 | 历史带标签结果；较新目标上本地未加标签的整包测试通过 | 对应各次运行为 VERIFIED_UNIT；未加标签不覆盖受标签门控的用例 | `go test -count=1 -timeout 8m -tags "$OTHERS" ./protocol/masque/...` | Go + 构建标签 |

## 6. 原生 Naive 与 HTTP 传输（Native Naive and HTTP transport）

| # | 需求 | 证据 | 级别 | 复检 | 环境 |
|---|---|---|---|---|---|
| 6.1 | 写入契约：短写不会被静默截断；帧计数器只在整个帧完成后推进 | `audit_write_contract_test.go` | VERIFIED_UNIT | `go test -count=1 -tags "$OTHERS" ./protocol/naive/...` | Go + 构建标签 |
| 6.2 | 填充是协商的，前 8 帧，0..255 从不做钳制 | `padding_test.go`, `padding_segmentation_test.go`, `padding_zero_frame_test.go`, `fuzz_padding_test.go` | VERIFIED_UNIT | 同上 | Go + 构建标签 |
| 6.3 | 会话目标 ACL 重新绑定的示例 | `TestJiejieTargetACLRebindingCannotBypass` | 针对其用例的历史测试证据，证明不了每个 outbound 或每条数据报路径 | `cd test; go test -count=1 -run TestJiejieTargetACL ./jiejie/` | 独立测试模块 + 网络 |
| 6.4 | UoT 目的地守卫会检查新的目的地键，在没有规则匹配时放行 | `route/packet_destination_guard.go` 与守卫测试 | VERIFIED_SOURCE + 选定的本地单元测试；决策会被缓存，域名地址不会被守卫固定 | `go test ./route -run TestPacketDestinationGuard -count=1` | Go |
| 6.5 | 这个守卫不会破坏服务器内部后端 | `TestJiejieTargetACLDoesNotBreakMasqueradeBackend` | VERIFIED_UNIT | 同上 | Go |
| 6.6 | 与官方 NaiveProxy 客户端及 Caddy 的互操作 | `test/` 中存在互操作套件；Verify 在该模块中跑的是另一项选定测试 | **此处 UNVERIFIED** — 本次校准没有跑这个参考套件 | `bash scripts/ci/run-jiejie-suite.sh`（约 20 分钟） | bash + 参考实现二进制 |
| 6.7 | 真实网络 STUN、独立 IPv6 UDP 源、Caddy 性能对比 | 记录为未完成 | **UNVERIFIED** | — | 网络 |
| 6.8 | `host's own public address` 位于拒绝集合中 | 记录为**未完成**——该地址被刻意不予猜测 | **UNVERIFIED / FOLLOW-UP** | 在该主机上确认 | 该主机 |

## 7. 数据路径：卸载、流量类别、调度器（Data path: offload, traffic class, scheduler）

| # | 需求 | 证据 | 级别 | 复检 | 环境 |
|---|---|---|---|---|---|
| 7.1 | 每个 `DialerOptions` 字段都被分类；未分类的字段会拒绝旁路 | `TestEveryDialerOptionIsClassified`（反射，双向） | VERIFIED_UNIT | `go test -count=1 ./common/dialer/...` | Go |
| 7.2 | `ActionBypass` 不被任何 TUN 栈响应；旁路上绝不会创建 tracker | `protocol/tun/native_bypass_*_test.go` | VERIFIED_UNIT（行为轨迹） | `go test -count=1 ./protocol/tun/...` | Go |
| 7.3 | 携带 `Port` 的旁路会变成 `ActionFlow` | `TestBypassWithAPortBecomesAFlow` | VERIFIED_UNIT | 同上 | Go |
| 7.4 | 旁路决策**以测试形式**断言 0 次分配 | `route/direct_offload_bench_test.go`, `route/bypass_capability_cost_test.go` | VERIFIED_UNIT | `go test -count=1 -run Bypass ./route/` | Go |
| 7.5 | 调度器整形聚合流量，不允许超速，并在状态转换时释放 | `common/trafficsched` 门禁测试（11 个） | VERIFIED_UNIT | `go test -count=1 ./common/trafficsched/...` | Go |
| 7.6 | 研究性控制器无法进入生产 | 若接入生产，测试会失败 | VERIFIED_UNIT | 同上 | Go |
| 7.7 | 对已声明数据路径包的 race 检查 | [Verify 40605271219](https://github.com/Piggy-Cat-bit-shadow/sing-box/actions/runs/40605271219) 的 race 作业在 `cb71cf80d72` 处成功 | 对已声明包与已测试交错的 VERIFIED_CI；并非普遍无竞态 | 检查 `verify.yml` 与运行日志 | cgo |
| 7.8 | 真实链路上的整形吞吐与 AI 通路的 p95 结论 | 历史测量记录于 `doc.go`；该 harness 是手动工具 | **此处 UNVERIFIED** | 在真实链路上运行 `go run ./common/trafficsched/harness` | 两台主机 |

## 8. 缓冲区所有权与内存（Buffer ownership and memory）

| # | 需求 | 证据 | 级别 | 复检 | 环境 |
|---|---|---|---|---|---|
| 8.1 | 几何缓冲区可精确池化，且 `Advance`/`Prepend` 从不重新分配 | `geometry_test.go` | VERIFIED_UNIT | `go test -count=1 ./common/bufgeom/...` | Go |
| 8.2 | 分配上限 | 仅在 **`!race`** 构建中断言 | VERIFIED_UNIT（`!race`）；`race` 那一半需要 cgo | 同上 | Go |
| 8.3 | 批处理能力在计数器包装后依然保留 | 3 个测试，带真实的红色对照 | VERIFIED_UNIT | `go test -count=1 -run PacketBatch ./route/` | Go |
| 8.4 | 内核 splice 确实到达 `unix.Splice()` | sing fork 声明了 `linux-splice-proof`；本次校准没有查到匹配的运行 | 对该 pin 与环境为 **UNVERIFIED** | 检查针对精确 pin 版本的运行 | Linux |
| 8.5 | `Pipe2` 设置失败时不会接管 splice，以便调用方回退 | `common/bufio/splice_linux.go` 的 `splicePipe2`；`splice_actual_linux_test.go`（原结论基于 pin `1729220c46c4`；当前 pin 为 `4f6e9634fb36`，未在新 pin 上重新验证） | **UNVERIFIED（当前 pin）**；旧 pin 的 `VERIFIED_SOURCE` 仅作注记（本次刷新没有跑 Linux 侧） | 运行所 pin 的 sing Linux splice 测试 | Linux |
| 8.6 | kTLS 缓冲数据与排队读取错误 | [Verify 40605271219](https://github.com/Piggy-Cat-bit-shadow/sing-box/actions/runs/40605271219) 对带标签的 `./common/ktls` 报告 `ok` | 单元包为 VERIFIED_CI；未证明真实内核 splice 或在线 KeyUpdate | 在受支持的 Linux Go 上运行 `go test -tags badlinkname ./common/ktls` | Linux |
| 8.7 | 零拷贝级别 3–5 | **从 sing-box 结构上不可观察** | **按构造即 UNKNOWN** | — | — |

## 9. 电源与移动端生命周期（Power and mobile lifecycle）

| # | 需求 | 证据 | 级别 | 复检 | 环境 |
|---|---|---|---|---|---|
| 9.1 | 复用裁决在级别被释放**之前**发布 | `box_lifecycle_ordering_test.go`，带防止空通过的检查 | VERIFIED_UNIT | `go test -count=1 -tags "$OTHERS" -v -run TestTheReuseVerdict .` | Go + 构建标签 |
| 9.2 | 休眠边沿在级别被暂停**之前**记录 | 同一文件，`probingAxis` | VERIFIED_UNIT | `-run TestTheSleepEdge` | Go + 构建标签 |
| 9.3 | 复用档位来自策略，未知休眠时长采用严格裁决 | `common/power` + `box` 测试 | VERIFIED_UNIT | `-run 'TestReuseBandsAreThePolicy\|TestTheBridgeUsesThePolicyBandsAndNothingElse'` | Go + 构建标签 |
| 9.4 | 可疑状态下不触发连接池排空或空闲资源清理 | `route.TestTheSuspectBandDrainsNothing` | VERIFIED_UNIT | `go test -count=1 -run TestTheSuspectBandDrainsNothing ./route/` | Go |
| 9.5 | 裁剪阶梯映射每个级别，未知级别被忽略 | `common/runtimecoord/platform_events.go:152-220` | VERIFIED_SOURCE + VERIFIED_UNIT | `go test -count=1 ./common/runtimecoord/...` | Go |
| 9.6 | 真实设备上的 Apple 设备轴 | 一次 **iPhone 17 Pro Max / iOS 26.4.2** 运行：锁屏 13 分 13 秒 → 1 个边界 → `13m13.492448s` | **VERIFIED_DEVICE**（仅对该设备） | — | 该设备 |
| 9.7 | iPad、macOS、其他操作系统构建 | `NOT_RUN` / `SIGNING_OUT_OF_SCOPE` | **UNVERIFIED** | — | — |
| 9.8 | 真实 TUN、真实 NetworkExtension、网络切换 | 本次 Windows 校准没有做设备执行；请查针对具体目标和环境的证据 | **此处 UNVERIFIED** | `docs/fork/real-tun-validation.md` §1–§7 | 相关平台与设备 |

## 10. MTU 与几何（MTU and geometry）

| # | 需求 | 证据 | 级别 | 复检 | 环境 |
|---|---|---|---|---|---|
| 10.1 | 三个 MTU 量值分别计算并分别受限 | MASQUE + WireGuard + `common/bufgeom` 源码 | VERIFIED_SOURCE + VERIFIED_UNIT | `go test -count=1 ./common/bufgeom/...` 以及 MASQUE 套件 | Go + 构建标签 |
| 10.2 | 已知 detour 容量时，MASQUE 初始 QUIC 包大小会被钳制 | `protocol/masque/client.go`；`outer_quic_mtu_test.go` | VERIFIED_SOURCE；测试证据限于已测用例 | 带标签的 MASQUE 套件 | Go + 构建标签；证明不了后续数据包存在硬上限 |
| 10.3 | 开启 ChromeParrot 时，hysteria2 实际发送仍遵守硬上限 | `protocol/hysteria2/hard_ceiling_wire_test.go`；`docs/fork/v016-final-closure-ledger.md:4-13` 处的撤回横幅 | VERIFIED_UNIT | `go test -count=1 -run HardCeiling ./protocol/hysteria2/` | Go |
| 10.4 | 低内存（16 KiB）几何由产品所用的同一来源选择 | `cmd/internal/appletags -mobile-only`；为空时 `verify.yml:252-258` 会失败 | VERIFIED_SOURCE | `go run ./cmd/internal/appletags -mobile-only` | Go |

## 11. libbox 与平台契约（libbox and platform contract）

| # | 需求 | 证据 | 级别 | 复检 | 环境 |
|---|---|---|---|---|---|
| 11.1 | 导出的 libbox 接口与 `SetupOptions` 契约 | `experimental/libbox/*`；包测试通过 | VERIFIED_UNIT + VERIFIED_SOURCE | `go test -count=1 ./experimental/libbox/...` | Go |
| 11.2 | 平台级别的分类由核心负责，客户端只上报 | `common/runtimecoord/platform_events.go:152-220`；`experimental/libbox/platform_events.go` | VERIFIED_SOURCE | 读这两处 | — |
| 11.3 | ABI 版本有提供方，也有消费方 | `daemon/started_service.go:39` `APIVersion = 4`；`experimental/libbox/command_client.go:760` | VERIFIED_SOURCE | `git grep -n APIVersion` | git |
| 11.4 | Apple 客户端是 iOS 与 macOS 的同一份源码 | 两个作业中的 `assert-shared-source`；选择脚本的本地 fixture 在 MSYS2 与内置 Python 下通过 72 项检查 | VERIFIED_SOURCE + 本地 fixture 结果；不是发布产物检查 | `bash scripts/ci/check-apple-source-selection.sh` | bash + Python + git |
| 11.5 | Apple gitlink 与其 ABI 契约 pin 一致 | `verify.yml` 中声明了 `check-libbox-abi.sh --pin-only`；本地 pin-only 检查对 `044e6d5447eb` 通过 | VERIFIED_SOURCE + 本地脚本结果；不是完整 ABI 扫描，也不是发布产物证明 | `bash scripts/ci/check-libbox-abi.sh --pin-only` | git + bash |
| 11.5b | 恢复双源 Apple pin 的 refs 文件会被拒绝，而且这个拒绝不取决于调用方的环境 | `apple-client-source.sh:110-133` 在 source 之前先 grep **文件**；`resolve`（`:547-548`）与 `release-apple.sh:181` 合法地导出同名变量，修复前的环境测试把它误当成文件声明 | VERIFIED_SOURCE + VERIFIED_UNIT（`ece0fb9d2`） | 检查 `refs_declares_platform_source`（`:121`）及它在 `. "$refs_file"` 之前的调用 | sed |
| 11.6 | 当前 pin 版本上的 ABI 调用点兼容性 | Android 本地静态探针：309 个文件，零违规；[Apple run 40606786576](https://github.com/Piggy-Cat-bit-shadow/sing-box/actions/runs/40606786576) 报告 PARTIAL，Swift 探针因文件缺失被跳过 | 只有 Android 静态扫描；本地 Swift 零退出并不完整，因为 Windows 会把符号链接物化成文本，且有一个目标缺失 | `python3 scripts/ci/probe-accessors.py --contract docs/fork/libbox-abi-contract.tsv --lang swift --root clients/apple` | Python + 有效的客户端检出 |
| 11.7 | Android AAR 的来源与架构 | 工作流声明了按路径过滤的测试推送与 dispatch；run 40602193557 在 `1ff0af39110` 处成功 | **VERIFIED_CI**（针对该次运行）；后续产物内容未经独立核对 | `android-core-arm64.yml` 以及 `modules/ci-release.md` 中链接的运行 | CI |

## 12. 构建、CI 与发布（Build, CI and release）

| # | 需求 | 证据 | 级别 | 复检 | 环境 |
|---|---|---|---|---|---|
| 12.1 | 未加标签的 `go build ./...` | 本次审计中运行过 | **VERIFIED_UNIT** | `go build ./...` | Go |
| 12.2 | 服务器 profile 能构建 | 本次审计中运行过 | **VERIFIED_UNIT** | `go build -tags "$OTHERS" ./...` | Go |
| 12.3 | 目标专用 profile 与依赖约束 | 历史 Windows 失败；当前 Windows profile 加了 `with_purego`，且精确 pin 的本地 Cronet 源码通过了选定的 purego 单元测试 | 历史失败证明不了当前 Windows 产物的状态 | 检查当前 profile 与 pin 的源码 | 目标专用工具链 |
| 12.4 | 根包设计保证套件**在正确标签下**通过 | 本次审计中运行过：`ok 5.459s` | **VERIFIED_UNIT** | `go test -count=1 -tags "$OTHERS" .` | Go + 构建标签 |
| 12.5 | Verify 所声明的主根包测试覆盖 | 未加标签的仅编译命令跑零个测试；`TestNetLogEventCount` 在 `cd test` 之后、在独立模块中运行 | 声明的 VERIFIED_SOURCE；证明不了主根包套件运行过 | 检查 `.github/workflows/verify.yml` 与确切的运行 | — |
| 12.6 | 标签组合与 `-checklinkname=0` 契约 | CI 步骤 `:168` | VERIFIED_UNIT | `go test -count=1 ./cmd/internal/...` | Go |
| 12.7 | 上游固定版本假设检查 | [Verify 40605271219](https://github.com/Piggy-Cat-bit-shadow/sing-box/actions/runs/40605271219) 报告该步骤在 `cb71cf80d72` 处成功 | 对该次运行为 VERIFIED_CI；证明不了后续 pin | `bash scripts/ci/verify-upstream-assumptions.sh` | bash + 网络 |
| 12.8 | 必需的根包/测试 fork 替换一致 | 本地离线完整性脚本检查了全部三个模块图与 36 条根包/测试替换条目 | 本地脚本 PASS；不是归档字节校验 | `bash scripts/ci/check-go-module-integrity.sh --require-checked test` | Go + bash |
| 12.9 | 发布是对选定产物重新校验，而不是重新构建 | [Release 40609827203](https://github.com/Piggy-Cat-bit-shadow/sing-box/actions/runs/40609827203) 报告下载、校验与发布步骤在 `cb71cf80d72` 处成功 | 对该次运行为 VERIFIED_CI；无独立的本地资产字节校验 | 阅读工作流与运行记录 | — |
| 12.10 | 发布验收拒绝劣质证据 | `release-contract-verify.yml` 声明了针对 mock `gh` 的自测；发布路径使用其独立的产物/证据门禁 | 声明的 VERIFIED_SOURCE，证明不了当前运行 | `bash scripts/ci/verify-release-acceptance-test.sh` | bash |
| 12.11 | `verify-evidence/` 描述发布代码树 | **它并没有**——全部 13 份日志都指向 `cfc77dc5`，落后 `a267e99` 101 个提交、落后当前基线 1,214 个提交，且此后有 15 个被覆盖文件发生变化 | **STALE — 不构成证据** | `head -3 verify-evidence/*.log` | git |
| 12.12 | §7.4 的压测结果 | 一个**空的 `<!--STRESS_RESULTS-->` 占位符** | **EVIDENCE ABSENT（证据缺失）** | — | — |
| 12.13 | Windows 安装器 / 服务 / 签名门禁 | 存在九个 `.ps1` 门禁；没有归档输出 | **UNVERIFIED（仅声明）** | `client-desktop-windows.yml`（dispatch） | Windows + 管理员权限 |
| 12.14 | Docker 支撑的 fixture | 未运行；`test/docker_test.go` **没有跳过守卫** | **BLOCKED_BY_ENVIRONMENT** | `docker info && go test ./test/...` | Docker |
| 12.15 | Xray 参考互操作 | 仅 dispatch；QUICHE 在线互操作测试已被**删除** | **UNVERIFIED（仅声明）** | dispatch `interop-xray.yml` | Linux + 网络 |

---

## 已知失败与已知不稳定集合（Known-failing and known-flaky set）

这些是历史观察，证明不了当前的失败出于同一原因。归类某个失败之前，请先复现并比较当前的目标与环境。

| 条目 | 历史观察 | 范围与后续 |
|---|---|---|
| `common/tls` `TestWindowsClient*TLS13` | 本次刷新期间，Windows 10 build 19044 上本地测试服务器握手以 `unexpected EOF` 失败 | 成因未确立；见上文的当前结果 |
| `common/sniff` `TestAgentFFrameShape*`、`TestTheSniffCensusMovesForExactlyOneLeakedGoroutine` | **对负载敏感；失败测试名每次运行都可能不同** | 在修复版与基线上单独运行均 5/5 通过 |
| `protocol/group` `TestRecheckSingleFlightCollapsesABurst` | 对负载敏感 | 在两棵代码树上连续 20 次单独运行均干净 |
| `common/trafficsched` 在 `-count=10` 下 | 约 18 分钟的刻意休眠会触发超时 | 每个测试单独跑都通过 |
| `protocol/masque` `TestMasqueRestartCyclesDoNotLeakLoops` | **单独运行 330 秒**——慢，但没有挂起 | 已测量 |
| 未加标签的根包 | 12 个失败，都是缺标签引起的 | 使用 `$OTHERS` |
| 未加标签的 `protocol/masque` | 历史缺少标签失败 | 未过滤的整包测试在 2026-10-28 目标上通过；需分别核对所需特性与标签 |
| `common/windivert`、`common/tlsspoof` | 报告称其为“3 pre-existing environmental failures”（中文：3 个先前存在的环境性失败） | **它们在此处通过**（25 PASS / 9 PASS，0 FAIL）——这个说法是主机特定的，不是代码树特定的 |

---

## 本 fork 自身长期存在的限制（The fork's own standing limits）

这些验收缺口不靠测试关闭；它们是已经记录的限制。

* 设备与特权数据面行为需要针对具体构建和平台的证据；本次 Windows 本地刷新没有实际运行真实 TUN、Linux kTLS 或 Apple NetworkExtension。
* Apple 产物相关结论需要与确切目标相匹配的工作流运行和产物溯源。
* 历史上有一条 Linux `cronet-go/lib/linux_amd64` 的 `-race` 链接失败，记录在它先前的 pin 上。
  所引用的 Linux profile 省略了 `with_naive_outbound`；这证明不了所有构建或当前 Cronet pin 都不受影响。请复检所选 profile、修订和工具链。
* **`systemd-resolved` 的 goroutine 泄漏已修复**（`6b495134c`）。`docs/RELEASE-CERTIFICATE.md:70-85`
  仍说它没修；该文档已经过时。历史上排除 box 级测试，理由就是这次泄漏；
  当前 Verify 在那个独立模块里只跑一项选定测试，不是完整的 box 级套件。任何覆盖范围的变更都是 CI 的决定，不是知识库的决定。
* 历史上的 `Pipe2` 误交接缺陷已在 pin 的 `sing` 源码里修复；另有一个独立的通用活动流停滞，仍是设计限制，见 `modules/core-lifecycle-runtime.md`。
* Apple pin 在 `verify.yml` 中有一个已声明的 `--pin-only` 校验器；完整客户端检查的环境和工作流都不一样。
  声明不等于运行结果。
* **`RequiredNetworks` 是只写的。**
