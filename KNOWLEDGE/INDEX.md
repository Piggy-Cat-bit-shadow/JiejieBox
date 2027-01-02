# 知识索引：按任务查找文档（Knowledge index — route first, read narrowly）

## v0.1.75 Lite 正式档位

- [平台标签、能力边界、包体变化与验证](modules/lite-build-profile-0175.md) · [版本页](releases/v0.1.75.md) · [完整版低内存 A/B 试验](reports/low-memory-ab-20270102/README.md)。

## v0.1.74 iOS 会话级保护修复

- [当前会话保护与新旧资源隔离](modules/ios-memory-fuse-session-0174.md) · [版本页及跨仓统计](releases/v0.1.74.md) · [发布事实](modules/ci-release.md)。

## v0.1.73 内存熔断与跨仓工作

- [内存熔断机制、权限和回调终态](modules/ios-memory-fuse-0173.md) · [版本页与发布后启动缺陷](releases/v0.1.73.md) · [祖先与台账](../docs/fork/upstream-ancestry-2027-01-01.md)。

## v0.1.71–v0.1.72 版本入口

- [0.1.71 连接生命周期、依赖融合与全仓明细](releases/v0.1.71.md) · [0.1.72 平台能力与同步 FFI 对象释放](releases/v0.1.72.md) · [正式发布事实](modules/ci-release.md)。

## 2027-01-01 iOS/macOS R3：平台能力误报与同步 FFI 生命周期（v0.1.72 正式发布）

| 你想查 | 入口 |
| --- | --- |
| R1/R2/R3 数据口径、14,764/14,862 栈复算、四类 bridging 对象与真机边界 | [iOS/macOS 进程能力与 FFI 生命周期专题](reports/2027-01-01-ios-memory-ffi.md) |
| 三态能力声明、Router reached truth、Apple 接线/overlay 锚点与官方 beta.8 pin | [libbox 平台契约 2027-01-01 节](modules/libbox-platform-contract.md) |
| 环境阻塞与未验范围 | 专题“验证、反例与剩余边界”；真实 iPhone 长期/签名发布不是 Windows 或跨编译证据 |

## 2026-12-26 v0.1.70 正式发布入口（`0c4deb5a138c`）

- [本版变化与跨仓核验](releases/v0.1.70.md) · [发布事实与下游状态](modules/ci-release.md) · [版本索引](releases/README.md)
- [采样、紧急复测与 Power Report](modules/power-report-diagnostics-0170.md) · [回收水位与权限](modules/memory-reclaim-closed-loop-0169.md)

## 2026-12-26 v0.1.69 正式发布入口（`959b88c72ecb`）

- [本版变化、依赖与发布边界](releases/v0.1.69.md) · [发布事实与下游状态](modules/ci-release.md) · [正式发布索引](releases/README.md)
- [内存回收闭环](modules/memory-reclaim-closed-loop-0169.md)：Director ordinary 决策权/结果责任、P1 pending 证据、26 MiB 与 23 MiB 例外、Armed DNS/TUN 权限、实测触发授权、DNS 5s 冷却+512KiB 保留、TUN 生命周期/读增长与 sing BufferObserver。
- [Power Report 与内存诊断](modules/power-report-diagnostics-0169.md)：启动/动作/反弹事件、资源快照、预算续段、压力降级、残稿读取/导出与 iPhone TF/自签默认开启；P0 gate 0 分配、planner 残余成本及 4MiB 磁盘预算边界。
- 最终 runtime 为 Codex r8 签收的 `fb760e7be`（r10 签收发布接线 M）；`Kernel release` `51873321192` attempt 1 success，11 项附件/Release 已公开。iPhone TF 上传 `51876701617` success、durable receipt uploaded（build `202612260920`；ASC 未读），macOS TF 未执行，Satelite excluded；DEVICE-01/物理 RSS/长期稳定仍未验。

## 2026-12-25 v0.1.68 正式发布入口

- [本版变化与跨仓统计](releases/v0.1.68.md) · [发布事实与下游状态](modules/ci-release.md) · [正式发布索引](releases/README.md)
- [链式代理与内存管理](modules/chain-and-memory-0168.md) 覆盖 SOCKS5 UDP 关联、策略组选路、Provider 依赖重建、iOS 水位、危急反弹、TUN、PacketFlow 和桌面空闲整理。

## 2026-12-24 v0.1.67 历史发布入口（`da0687ff6ce7`）

> **当时的公开版是 v0.1.67（`published_at=2026-12-21T20:57:55Z`，11 项附件、无 DMG）**：annotated tag `v0.1.67` object `2e46bfe5dd7a9ebdce283ce511e588951111d6f8` → peeled `da0687ff6ce7c7f8354a716b40de57b593930471`；Kernel release run `50889276403` success；Satelite **严格排除**（`client_plan.satelite=excluded`）；TF upload `50898033074` success，build `202612212102`（仅上传层，ASC 处理/内部测试组未证实）。完整发布事实见 [ci-release.md](modules/ci-release.md) v0.1.67 节与 [v0.1.67 版本页](releases/v0.1.67.md)。

| 你的问题 | 去哪 |
|---|---|
| 现在如何发布内核、Satelite 与两种 TestFlight | [Release 构建指引](../docs/RELEASE-WINDOWS.md) §1–§5 · [GitHub TF（正式/候选）](../docs/TESTFLIGHT-GITHUB.md) · [正式来源 Mac 回退](../docs/TESTFLIGHT-MAC.md) |
| v0.1.67 发布了什么、证据与未验边界 | [ci-release v0.1.67 事实](modules/ci-release.md) · [v0.1.67 版本页](releases/v0.1.67.md) · [正式发布索引](releases/README.md) |
| v0.1.67 的发布改动和历史事故 | [Release 调查稿（历史）](../docs/RELEASE-PLAYBOOK.md) · [逐版交接](../docs/releases/RELEASE-0.1.67-HANDOFF.md) |
| 此前的模块级校准仍是哪棵树 | 下表 v0.1.66 历史入口、[BASELINE](BASELINE.md) 与 [child-repositories](modules/child-repositories.md)；v0.1.67 只补发布事实，不宣称全模块重审 |

## 2026-12-21 v0.1.66 正式发布入口（历史，`1d02244078`）

> **公开版 v0.1.66（2026-12-21T11:14:32Z）**：annotated tag `v0.1.66` object `fced0a9816ad40e7441543ff93926f5421da440b` → peeled `1d022440784ca5c19917b4c08907950f2a0dd052`；Kernel release run 50782264159 success；11 项附件。Satelite v0.1.66 已公开（run 50788976756 success；5 附件；app 0.1.66/code78；client 67c3b9e）；TestFlight preflight 50790918802 + upload 50791347628 success（iOS/macOS build 202612211133，仅上传层；ASC/测试组未确认）。发布事实见 [ci-release.md](modules/ci-release.md)；变化见 [releases/v0.1.66.md](releases/v0.1.66.md)；覆盖回填 [09 附录](reports/p3-tun-integration-2026-12-21/09-r1-r23-early-coverage-appendix.md)。


| 你的问题 | 去哪 |
|---|---|
| v0.1.66 发布范围、当前 pin、发布事实与版本页 | [BASELINE](BASELINE.md) 顶部暂定节 · [报告目录](reports/p3-tun-integration-2026-12-21/README.md) · [06 开放门禁](reports/p3-tun-integration-2026-12-21/06-open-items-and-release-gates.md) |
| 逐数据报目的地 guard、OPEN-26、FakeIP 回程、outbound 对象链 | [packet-destination-guard.md](modules/packet-destination-guard.md)（主落点） |
| 同一主题的 DNS / 路由 / 生命周期 / Provider 接点 | [dns-demand](modules/dns-demand.md) · [path-selection-validation](modules/path-selection-validation.md) · [core-lifecycle-runtime](modules/core-lifecycle-runtime.md) · [outbound-provider](modules/outbound-provider.md) 的 2026-12-21 节 |
| MASQUE 来源授权/route ownership、ADDRESS_REQUEST、Capsule 2xx、Windows 零长 UDP | [masque-connectip.md](modules/masque-connectip.md) 的 2026-12-21 节 |
| Naive HTTP/2 options、masquerade、Cronet f05d Go-only 未消费 | [naive-http-transport.md](modules/naive-http-transport.md) 的 2026-12-21 节 |
| TrustTunnel H3 reset/ErrWouldBlock、UDP payload 上限、头限制 | [trusttunnel-transport.md](modules/trusttunnel-transport.md) 的 2026-12-21 节 |
| XHTTP 过期读、上传轮换/确认、session 熵、零 padding | [xhttp-client-transport.md](modules/xhttp-client-transport.md) 的 2026-12-21 节 |
| Mieru 旧 UDP 默认禁用、`allow_insecure_legacy_udp`、`NewPacketUnderlay` 边界 | [mieru.md](modules/mieru.md) 顶部 + [安全合同](../docs/fork/mieru-udp-carrier-safety.zh.md) |
| Trojan 前缀 oracle、VMess/VLESS、SS/SS2、AWG trailers、TUIC 0-RTT | [classic-protocol-audits.md](modules/classic-protocol-audits.md) |
| Hysteria1/H2/TUIC fragment 字节/对象预算与 TTL | [receive-budget-and-memory-gate.md](modules/receive-budget-and-memory-gate.md) 的 2026-12-21 节 |
| 零长度 UDP datagram、waiter/batch 不绕 guard、XHTTP 池轮换 | [buffer-ownership.md](modules/buffer-ownership.md) 的 2026-12-21 节 |
| 历史 v0.1.70 pin、3 个新 fork、Cronet 四层 | [child-repositories.md](modules/child-repositories.md) 顶部 · [BASELINE](BASELINE.md) |
| 候选 CI/测试证据与未决，不冒充最终 CI | [05 验证与 CI 证据](reports/p3-tun-integration-2026-12-21/05-verification-and-ci-evidence.md) · [ci-release.md](modules/ci-release.md) 顶部 |
| 本会话 Debug 思路与方式、实时台账、逐轮 delta | [01 debug playbook](reports/p3-tun-integration-2026-12-21/01-session-debug-playbook.md) · [02 delta/coverage](reports/p3-tun-integration-2026-12-21/02-r24-to-605d24e-delta-and-coverage.md) · [04 协议/依赖](reports/p3-tun-integration-2026-12-21/04-protocol-audits-and-dependency-fixes.md) |
| 哪些是硬门禁/验收命令、哪些仍未验 | [INVARIANTS](INVARIANTS.md) 顶部 · [ACCEPTANCE](ACCEPTANCE.md) 顶部 · [COMMIT-INDEX](COMMIT-INDEX.md) 顶部 |

## 2026-12-07 接手入口（先读这两页，再决定要不要重做）

| 你的问题 | 去哪 |
|---|---|
| 哪些路已经走过、为什么走不通（AAR 不可复现、输入集白名单、fnmatch、`set -u` 陷阱、偶发门禁） | [2026-12-07 施工复盘：死路与陷阱](reports/2026-12-07-施工复盘-死路与陷阱.md) |
| 还差什么、为什么停、谁能解、最小恢复条件（含债务总账口径与 7 轮复核所处位置） | [2026-12-07 未完成与外部阻塞](reports/2026-12-07-未完成与外部阻塞.md) |
| SFA 兼容层迁移：构建入口、首个端到端构建证据、机制索引与阻塞 | [sfa-compatibility](reports/sfa-compatibility.md) |
| Android 0.1.60 运行验证与性能：x86_64 证据、M11 红绿、复验整改、同构建类型对照与 iOS 启发 | [2026-12-08 Android 报告](reports/2026-12-08-Android-0.1.60-运行验证与性能报告.md) |
| 哪些历史文档还能当当前事实读 | [历史文档分类 2026-12-09](ARCHIVE-CLASSIFICATION-2026-12-09.md)：KEEP / ABSORB / ARCHIVE / DELETE 逐类给路径与理由 |
| 2026-12-16 发布后 Apple 修复：iPhone 自签配置导入、Hako UI 审计修复与证据边界 | [Apple 自签与回环](modules/apple-selfsign-loopback.md) 的 2026-12-16 节 / [子仓库](modules/child-repositories.md) / [提交导航](COMMIT-INDEX.md) 的同日增量 |

## 第二阶段资源回收与生命周期协同（2026-12-20 最终交接归档）

| 你想查 | 入口 |
| --- | --- |
| 最终交接身份/候选/消费绑定/主机与设备边界 | [第二阶段归档入口](reports/reclaim-lifecycle-phase2-2026-12-20/README.md) |
| 11 组主机组合逐项证据与复跑入口 | [p2 组合矩阵](reports/reclaim-lifecycle-phase2-2026-12-20/03-phase2-pairwise-matrix.md) · [HIST/MAP 对账](reports/reclaim-lifecycle-phase2-2026-12-20/02-final-HIST-MAP-reconciliation.md) |
| 长期机制结论 | [资源准入](modules/resource-admission.md)、[Provider](modules/outbound-provider.md)、[MASQUE](modules/masque-connectip.md)、[核心生命周期](modules/core-lifecycle-runtime.md)、[libbox 契约](modules/libbox-platform-contract.md) 的 2026-12-20 补充 |

## 版本知识库入口（2026-12-12：逐版变化与证据）

版本页回答「这一版代码上变了什么」，与发布事实块（发布了什么）、模块知识（机制现状）分开。模板与流程见
[`releases/TEMPLATE.md`](releases/TEMPLATE.md) 与 [`REFRESH.md`](REFRESH.md) §28A。

| 你的问题 | 去哪 |
|---|---|
| 有哪些正式发布、每版的 tag 与剥离 SHA、上一版是谁 | [版本索引](releases/README.md) 的「正式发布索引」与「有 tag 但未有公开发布」 |
| 某个版本号到底发布过没有（含 `0.1.1`、`0.1.29`、`0.1.38`、`0.1.41` 这类空档） | [版本索引](releases/README.md) §3：每个空档都给当时的依据（提交正文、Release 运行、交接文档） |
| `v0.1.60` 相对 `v0.1.59` 变了什么、配置与默认值影响、依赖与客户端怎么动 | [v0.1.60 版本页](releases/v0.1.60.md) |
| `v0.1.64` 相对 `v0.1.63` 变了什么（HTTP 回退关闭、libbox 监听生命周期、TUN DNS / auto-redirect 诊断） | [v0.1.64 版本页](releases/v0.1.64.md) |
| 某一版发布了什么（附件、运行、Satelite、TestFlight 三面） | [`modules/ci-release.md`](modules/ci-release.md) 的 `v0.1.NN 发布事实` 块（各版链接见正式发布索引） |
| 执行正式发布时需要更新哪些知识 | [发布指引](../docs/RELEASE-WINDOWS.md) §5 与[本版刷新流程](REFRESH.md#正式发布必做) |
| 写一版新的版本页，或回填一个历史版本 | [`REFRESH.md`](REFRESH.md) §28A + [`releases/TEMPLATE.md`](releases/TEMPLATE.md) |
| 版本页与索引自身的一致性怎么查（可复跑） | `python scripts/ci/check-release-pages.py`（只读；覆盖与不覆盖什么见脚本 docstring） |


## 0.1.59 上游融合入口（发布身份 `42912dab3`，树 tip `574533d3`，2026-12-02）

先读 [BASELINE.md](BASELINE.md) 的「0.1.59 上游融合基线」一节与 [README.md](README.md) 顶部，那里写了本轮
**验证过什么**、**哪些是空白**。

| 你的问题 | 去哪 |
|---|---|
| 这一版的发布身份、pin 清单、覆盖缺口 | [BASELINE.md](BASELINE.md) 的 0.1.59 节 |
| 上游融合到底吸收了多少 | [README.md](README.md) 顶部：101 条有处置 / 11 行行为级吸收 / `CONTENT-COMPLETE = NO` |
| 合并为什么可信 | `scripts/ci/upstream-merge-guard.py` 的负控：历史事故合并 `012e63e95c` 被 REFUSED 12 闸 |
| 依赖仓状态（9 仓：4 个内容合并 / 1 个保持旧 pin / 1 个无需合并 / 2 个仅记录祖先 / 1 个生成线未重建） | README 顶部；`release/source-lock.json` 的 pin 表与 `release/pin-runs.json` 的 `relation` |
| 怎么再做一次不撒谎的刷新 | [REFRESH.md](REFRESH.md)（2026-12-02 更新） |
| 本轮补了哪些发布事实、还缺什么 | [2026-12-02 刷新报告](KNOWLEDGE_REFRESH_2026-12-02-0.1.59.md)（`KNOWLEDGE_REFRESH = INCOMPLETE`） |
| 验收规则与不变量 | [ACCEPTANCE.md](ACCEPTANCE.md)、[INVARIANTS.md](INVARIANTS.md)（正文主体仍为 0.1.46 范围） |

**注意**：`v0.1.47`–`v0.1.59` 现在各有 `modules/ci-release.md` 的一节 §43.3 发布事实块（13 个版本，2026-12-02 补齐），但都没有逐版模块正文。索引里 0.1.45 / 0.1.46 及更早的条目按各自固定目标有效，
但它们**不是当前状态**。

## 0.1.45 专题入口（固定源码 3032ca5）

先读 [项目全貌](PROJECT.md)、[架构边界](ARCHITECTURE.md)、[模块校准台账](MODULE_CALIBRATION_2026-11-13.md)，再按任务进入下表。

| 任务 / 关键路径 | 模块 |
| --- | --- |
| TrustTunnel H2/H3、`quic_fallback_to_h2`、3 秒尝试/30 秒冷却、网络代次、AWG 3.x/3.1、默认构建档位 | [协议扩展](modules/protocols-0145.md)、[构建](modules/ci-release.md) |
| XHTTP Box 共享上传预算、relay 增长、TUN/NAT 排队字节 | [XHTTP](modules/xhttp-client-transport.md)、[缓冲区所有权](modules/buffer-ownership.md)、[准入](modules/resource-admission.md) |
| 网络代次、跨代池、资源驻留、OOM 回收收益 | [生命周期](modules/core-lifecycle-runtime.md)、[电源](modules/power-mobile-lifecycle.md) |
| match_only、hidden、URLTest failover、domain_keyword | [路径选择](modules/path-selection-validation.md)、[规则与组](modules/rules-and-groups-0145.md) |
| Stage/Publish、configtx、Provider ApplyReport、恢复 | [Provider](modules/outbound-provider.md)、[规则与组](modules/rules-and-groups-0145.md) |
| DNS 请求预算与历史、诊断、客户端回执 | [DNS](modules/dns-demand.md)、[平台契约](modules/libbox-platform-contract.md) |
| fork pin、原生来源与客户端 gitlink | [子仓库](modules/child-repositories.md)、[构建](modules/ci-release.md) |



## 2026-11-11 归档：0.1.45 集成（最终）

`reports/0.1.45/` 汇总五个阶段的报告；目录名沿用交接指定，实际交付是 **0.1.45 RC**。最终 pin 以 `release/source-lock.json` 为准，阶段结论以 `INTEGRATION-LOG.md` 与各阶段报告为准。

| 任务 / 关键符号 | 直接入口 |
| --- | --- |
| 配置恢复入口、两端 `started` 预览、A/B/C 夹具、损坏存储 | [结果报告](reports/0.1.45/CONFIG-RECOVERY-AND-PREVIEW-2026-11-10.md) |
| 反例、负向对照、假绿排查与已修缺陷 | [定向自审](reports/0.1.45/DEBUG-SELF-REVIEW-2026-11-10.md) |
| 产品 A/B/C、独占窗口、Apple 运行期的环境与通过标准 | [验收交接](reports/0.1.45/HANDOFF-ACCEPTANCE.md) |
| 采样/判定工具的重建方式与原始数据位置 | [证据工具包](reports/0.1.45/EVIDENCE-KIT.md) |
| 双栈 DNS 来源、字面恢复与候选 provenance | [双栈报告](reports/0.1.45/DUAL-STACK-SOURCE-AND-RECOVERY-2026-11-10.md) |
| 资源治理、共享探测与 waiters | [资源报告](reports/0.1.45/RESOURCE-GOVERNANCE-WAITERS-2026-11-10.md) |
| H3→H2 回退、请求拒绝与 body 生命周期 | [H3/H2 收尾](reports/0.1.45/任务08_H3到H2回退_收尾报告.md) |
| 02 测速、DNS 与诊断交付 | [02 收尾](reports/0.1.45/02_测速DNS与诊断_交付收尾报告_2026-11-10.md) |
| Apple NE 命令目标、正文提交与回执归属 | [Apple NE 说明](reports/0.1.45/TASK10-APPLE-NE-README.md) / [裁定](reports/0.1.45/TASK10-APPLE-NE-VERDICT.md) / [交接](reports/0.1.45/TASK10-APPLE-NE-HANDOFF.md) |
| 本轮集成阶段报告、契约与清理记录 | `01_`…`06_` 报告、`05_CLIENT_RUNTIME_CONTRACT.md`、`FINAL_*.md`（仓库根） |

**证据等级**：报告记录的是各自轮次的检查结果；未在 0.1.45 RC 上重跑的项按报告内标注的 PASS/BLOCKED/NOT RUN 对待，不因归档而升级。

## v0.1.44 专题入口（Released delta）

| 任务 / 路径 / 关键符号 | 直接入口 |
| --- | --- |
| v0.1.44 公开来源、门禁与未覆盖范围 | [2026-11-08 专题刷新](CALIBRATION-2026-11-08.md) |
| Provider 图发布、空组、订阅下载引导环、同标签替换、拨号租约 | [出站 Provider](modules/outbound-provider.md) 与 [路径选择](modules/path-selection-validation.md) |
| Apple 接管等待、IPv4-mapped 回环、固定客户端来源 | [Apple 自签与回环](modules/apple-selfsign-loopback.md) 与 [子仓库](modules/child-repositories.md) |
| preparation、精确 SHA 门禁、契约检查误判、正式运行 | [CI 与发布](modules/ci-release.md) 与 [Release 指引](../docs/RELEASE-WINDOWS.md) |

## 2026-11-05 新增导航（New routes）

| 任务 / 路径 / 关键符号 | 直接入口 |
| --- | --- |
| 当前 Release、旧基线后的生产增量、历史材料状态 | [CALIBRATION-2026-11-05](CALIBRATION-2026-11-05.md) |
| OOM、resourceguard、Acquire、WithHeldPermit、observe/apply、traffic_class | [高成本创建准入](modules/resource-admission.md) |
| 自签、App Group、TMPDIR、command.sock、LoopbackAddress、10.7.0.1 | [Apple 自签与回环](modules/apple-selfsign-loopback.md) |
| MPTCP、tcp_multi_path、SetMultipathTCP、CVE-2026-98432、netx | [监听安全](modules/listener-security.md) |
| Cronet 31 模块、patch5、socketpair、WriteTo(nil)、dnsReplyFailures | [修复与消费记录](reports/release/cronet-patch5-linux-dns-2026-11-05.md) |
| XHTTP/Xray、Mieru/Mihomo/mita、规则内存、ns/op、MB/s、优化前后 | [性能对照专页](../docs/PERFORMANCE-COMPARISONS.md) |
| iOS 自签下载、本地回环打开方式与栈限制 | [用户指南](../docs/IOS-SELFSIGN-AND-LOOPBACK.md) |

下列旧校准入口仍保留各自日期与范围，不能替代上表的新目标章节。

## 2026-11-08 本轮工程导航（Other-project learning and integration）

专题入口：[other-project-learning-and-integration](reports/other-project-learning-and-integration/README.md)。

| 任务 / 关键词 / 符号 | 直接入口 |
| --- | --- |
| 本轮 55 项覆盖账、当前阶段、每项终态 | [MASTER_PLAN](reports/other-project-learning-and-integration/MASTER_PLAN.md) |
| 三类资源的现状调用图、锁序、创建→退役→关闭路径、作用域 | [ANALYSIS](reports/other-project-learning-and-integration/ANALYSIS.md) |
| 三种账（创建许可/排队字节/资源驻留）、owner、计费边界、`resourceGuard`、`memoryReclaim`、`residency` 合同 | [CONTRACTS](reports/other-project-learning-and-integration/CONTRACTS.md) |
| 参考项目/依赖 pin/客户端锁文件/闭源边界的来源核验 | [SOURCES](reports/other-project-learning-and-integration/SOURCES.md) |
| 本轮采纳/否决依据与删除条件 | [DECISIONS](reports/other-project-learning-and-integration/DECISIONS.md) |
| 命令、revision、环境、结果、证据等级 | [EVIDENCE](reports/other-project-learning-and-integration/EVIDENCE.md) |
| 02 完成内容、快速失败速率/本地拒绝分类、03 可直接使用的接口 | [stages/02](reports/other-project-learning-and-integration/stages/02.md) |
| QUIC 共享 offer 准入为何不实施（跨仓 hook 的成本与重开条件） | [探索报告](reports/other-project-learning-and-integration/explorations/quic-shared-offer-admission-2026-11-08.md) |
| Cronet 原生连接创建覆盖的边界与阻断 | [边界报告](reports/other-project-learning-and-integration/explorations/cronet-native-creation-coverage-2026-11-08.md) |
| 03 数据面字节预算：XHTTP 落地与其余积压点的重开条件 | [stages/03](reports/other-project-learning-and-integration/stages/03.md)、[字节预算报告](reports/other-project-learning-and-integration/explorations/data-plane-byte-budgets-2026-11-08.md) |
| 04 批 1：`residency` owner 盘点、XMUX 池库存与有界关闭诊断 | [stages/04](reports/other-project-learning-and-integration/stages/04.md)、[CONTRACTS](reports/other-project-learning-and-integration/CONTRACTS.md) §3.3 |
| 04 批 2–3：v2rayquic 共享 offer、惰性重构与并行关闭不采纳评估 | [stages/04](reports/other-project-learning-and-integration/stages/04.md)、[惰性重构](reports/other-project-learning-and-integration/explorations/lazy-heavy-runtime-2026-11-08.md)、[并行关闭](reports/other-project-learning-and-integration/explorations/endpoint-close-parallel-2026-11-08.md) |
| 05 P01：探测队列交互优先与后台老化 | [stages/05](reports/other-project-learning-and-integration/stages/05.md)、[CONTRACTS](reports/other-project-learning-and-integration/CONTRACTS.md) §3.5 |
| 06 F01 预置：domain_keyword 编译匹配与阈值回退 | [stages/06](reports/other-project-learning-and-integration/stages/06.md)、[CONTRACTS](reports/other-project-learning-and-integration/CONTRACTS.md) §3.6 |
| 07 C01：parse-only 配置分析入口 | [stages/07](reports/other-project-learning-and-integration/stages/07.md)、[CONTRACTS](reports/other-project-learning-and-integration/CONTRACTS.md) §3.7 |
| 01 完成内容与 02 可直接使用的接口/调用点 | [stages/01](reports/other-project-learning-and-integration/stages/01.md)、[HANDOFF](reports/other-project-learning-and-integration/HANDOFF.md) |
| 回收动作的报告反馈（`memoryReclaim`、低收益冷却、cache 条目数） | [power-mobile-lifecycle](modules/power-mobile-lifecycle.md) §4 “回收动作的报告反馈” |
| 高成本创建准入与既有 OOM 协作 | [resource-admission](modules/resource-admission.md) |

本轮报告与来源核验只描述 01–04 的实测范围，不是全仓认证，也不移动 `BASELINE.md`。

本索引用来查找资料：根据当前任务、关键词或源码路径，定位需要阅读的模块和章节。
具体的技术结论及其证据在对应模块中。

> 先查索引，再按需阅读相关章节。历史行号和结论可能过期，使用前应在目标版本核对；
> 本次知识校准的范围见校准记录。

## 入口文件，按加载级别（Entry points, by load level）

| 文件 | 何时阅读 | 原因 |
|---|---|---|
| `../AGENTS.md` | **ALWAYS** | 这里最常出错的三件事 |
| `README.md` | **ALWAYS** | 基线指针、状态标签、证据规则 |
| `INDEX.md`（本文件） | **ALWAYS** | 按任务查找相关文档 |
| `BASELINE.md` | **ALWAYS**，在信任任何模块之前 | 模块描述的 SHA，以及此后的增量 |
| `releases/README.md` | **TASK_MATCH（版本相关）** | 逐版索引、tag → 剥离 SHA、对比基线、版本页状态；要写或建议发布说明时先读它 |
| `modules/README.md` | TASK_MATCH | 任务 → 模块映射、fork 术语表、覆盖缺口 |
| `PROJECT.md` | TASK_MATCH | fork 是什么，刻意没有改动什么 |
| `reports/core/JiejieBox_工程架构与改造最终评估报告_2026-11-01.md` | HISTORY_ONLY | 工程架构、协议协作、历史改造与证据边界的综合评估；对应报告所列的源码与时间，不替代当前源码 |
| `ARCHITECTURE.md` | TASK_MATCH | 值得保留的十一个边界 |
| `PERFORMANCE-FACTORS.md` | TASK_MATCH（速度） | 实测出来的速度关键参数与因素：三条第一原理、客户端/服务端参数表、症状路由、测量规则、已否决结论（无地址/凭据） |
| `INVARIANTS.md` | **LOAD_BEARING_ONLY** | A1–A21 硬性不变量，以及它与约定的区别 |
| `ACCEPTANCE.md` | **VERIFICATION_ONLY** | 需求 → 证据 → 复检命令 |
| `COMMIT-INDEX.md` | **PROVENANCE_ONLY** | 某一行为背后的 SHA，按主题分组 |
| `REFRESH.md` | **REFRESH_ONLY** | 刷新协议；不是一种任务模式 |
| `CALIBRATION-2026-10-31.md` | **REFRESH_ONLY** | 当前增量、验证情况与继承下来的限制 |
| `CALIBRATION-2026-10-31-REVIEW.md` | **REFRESH_ONLY** | 同日全面清单、更正与未决发现 |
| `CALIBRATION-2026-10-29.md` | **REFRESH_ONLY** | 2026-10-29 校准及其证据 |
| `CALIBRATION-2026-10-28.md` | **REFRESH_ONLY** | 已完成的校准范围、证据与剩余验证限制 |
| `docs/archive/**` | **HISTORY_ONLY** | 我们怎么走到这里；绝不是当前事实 |
| `sing-box_v0.1.5-v0.1.10_网络链路与Action-Release优化总结.md` | **HISTORY_ONLY** | v0.1.5→v0.1.10 的工程叙事（链路路径 + Action/Release）；一份时点总结，不是模块 |

## 按任务查找（Route by task）

| 需要处理的问题 | 模块 | 精确章节 |
|---|---|---|
| 子仓库改造 / client gitlinks / 子仓库分支头 / 嵌套 dashboard / forked Go 模块 | `modules/child-repositories.md` | 固定源码、子仓库变更与刷新规则 |
| TUN、系统代理 / Mixed、嗅探的路径与优化边界 | `modules/data-path-optimization.md`、`modules/sniff.md` | 入口、嗅探与系统代理路径；嗅探所有权。刷新时另见 `REFRESH.md` §18A |
| 端点本地流量、`JudgeHostFlow`、`HostPort` | `modules/masque-connectip.md` | 贯穿 TUN 栈的端点本地流量 |
| Windows 构建与发布内核正式版 | [Release 构建指引](../docs/RELEASE-WINDOWS.md) | 冻结、统一编排、重跑与交接 |
| Mac 签名、归档并上传 TestFlight | [TF 构建指引](../docs/TESTFLIGHT-MAC.md) | 已发布内核版本、Libbox、签名和测试组 |
| 发布冻结、源码锁定、Apple 单运行器 | `modules/ci-release.md` | 发布冻结与 Apple 验收 |
| 出站 Provider、订阅、动态出站、`providers`、`use_all_providers`、组过滤 | [出站 Provider](modules/outbound-provider.md) | 配置、刷新、缓存与组集成 |
| 速度慢 / 吞吐上不去 / 判断瓶颈在哪一层 | `PERFORMANCE-FACTORS.md` | §1 基本判断 → §4 根据症状定位 → §5 测量方法 |
| XHTTP 上传慢 / 下载慢 / xmux 与连接数 | `PERFORMANCE-FACTORS.md` | §2 客户端参数（`xmux`）→ §3 服务端参数（h2 请求体缓冲） |
| `Scope` 资源清理、`scope.Add` 清理 | `modules/core-lifecycle-runtime.md` | §1 `adapter.Scope` —— 所有权原语 |
| Box 启动顺序 | `modules/core-lifecycle-runtime.md` | §2 → Start；在 `box.go` 中定位 `PreStart`、`Start`、`preStart` 与 `start` |
| Box 关闭顺序与资源清理 | `modules/core-lifecycle-runtime.md` | §2 → Close；在 `box.go` 中定位 `Close` 与 `close` |
| 网络 generation、重建租约、`runtimecoord` | `modules/core-lifecycle-runtime.md` | §3 一个 generation、基于身份的租约 |
| TCP 半关闭存活检测、观察能力限制与资源清理 | `modules/core-lifecycle-runtime.md` | 网络切换所有权；`route/conn_halfclose.go` |
| 监听器通配族、TUN 读取错误、SSH 会话退役、Linux namespace 持有者 | `modules/core-lifecycle-runtime.md` | 附加入口与生命周期边界 |
| `TrimMemory` 与 `ReleaseMemory` 之别 | `modules/core-lifecycle-runtime.md` | §3 `TrimMemory` 与 `ReleaseMemory` 不是一回事 |
| 空闲资源退役清单、`route/reference.go` | `modules/core-lifecycle-runtime.md` | §4 `route.ReferenceManager` |
| `TrimIdleResources` / `CloseIdleConnections` / `RetireSuspect` | `modules/core-lifecycle-runtime.md` | §4 这三个方法 |
| 启动期校验、`PhysicalPath`、`ControlPath` | `modules/path-selection-validation.md` | §1 三件并不相同的事 |
| `ControlPath` 的方向 | `modules/path-selection-validation.md` | §1 为什么 `ControlPath` 不是反向的 |
| 校验实际按什么顺序检查什么 | `modules/path-selection-validation.md` | §2 启动期校验 |
| `common/routeflow`、可证明的需求 | `modules/path-selection-validation.md` | §3 |
| selector/urltest 组、预览态与已提交态 | `modules/path-selection-validation.md` | §4 选择在提交之前只是预览 |
| 环、只读守卫 | `modules/path-selection-validation.md` | §6 环检测 |
| `RequiredNetworks` —— **不是**契约 | `modules/path-selection-validation.md` | §5 实现细节，**不是**契约 |
| 某个组上的 `fast_path` | `modules/fast-path-group-policy.md` | §4 三态语义 |
| 哪些出站类型可以携带 `fast_path` | `modules/fast-path-group-policy.md` | §5 |
| `fast_path: true` **不会**绕过什么 | `modules/fast-path-group-policy.md` | §6 |
| 嵌套组的优先级 | `modules/fast-path-group-policy.md` | §8 |
| 双栈 DNS、候选准入与网络切换所有权 | `modules/dns-demand.md`, `modules/core-lifecycle-runtime.md` | 基线之后新增的章节 |
| local/site/global 地址族能力与 IPv6 入口决策 | `modules/dns-demand.md`, `modules/libbox-platform-contract.md` | 双栈准入与入口相关章节 |
| 栈启动前后的 TUN 重置 | `modules/libbox-platform-contract.md` | 基线之后的 TUN 重置交接 |
| Naive 从 H3 回退到 H2 重试 | `modules/naive-http-transport.md` | 基线之后的回退 |
| VLESS 加密层与取消 | `modules/xhttp-client-transport.md` | VLESS 加密边界 |
| Mieru 配置、回退与生命周期 | `modules/mieru.md`, `modules/path-selection-validation.md` | 协议集成与失败边界 |
| AnyTLS 服务器地址偏好与错误归因 | `modules/path-selection-validation.md` | AnyTLS 服务器解析与失败归因 |
| ShadowTLS 预认证超时与握手目标清理 | `modules/core-lifecycle-runtime.md` | 协议所有权 |
| TLS 引擎选择、ECH 重试与 fork 固定版本 | `modules/build-pruning-release.md` | TLS 引擎与 ECH 重试 |
| Bridge L3 出站、OpenVPN/OpenConnect 注册与构建标签 | `modules/build-pruning-release.md` | 协议注册与构建门禁 |
| FakeIP 已知域名与分片 QUIC 嗅探 | `modules/sniff.md` | 基线之后的 FakeIP 章节 |
| DNS 路由器、代次、缓存提交 | `modules/dns-demand.md` | §2 缓存提交不变量 |
| FakeIP | `modules/dns-demand.md` | §3 |
| Fake-IP 流上嗅探名不得覆盖映射名（判据是 `FakeIP`，不是 `Domain`） | `modules/sniff.md` | 基线之后的小节 |
| Fake-IP 池耗尽策略（默认 refuse，wrap 为显式退出） | `modules/dns-demand.md` | 基线之后的小节 |
| gomobile 指针返回冻结与 Go ≥ 1.26 地板 | `modules/libbox-platform-contract.md` | 基线之后的小节 |
| 消费方需求 | `modules/dns-demand.md` | §4 |
| QNAME 级 NXDOMAIN 负缓存：什么时候可以放宽到名字层级、命中与 TTL 语义、容量、`disable_expire` | `modules/dns-demand.md` | “The QNAME-wide NXDOMAIN negative cache”一节 |
| DNS 泄漏 | `modules/dns-demand.md` | §5 DNS 泄漏与 DNS 的作用范围 |
| `adblock` DNS 动作 —— 用本地 NXDOMAIN 拦截广告域名 | `modules/dns-adblock-action.md` | §2 语法、§3 行为、§8 放置位置 |
| `systemd-resolved` goroutine 泄漏 | `modules/dns-demand.md` | §6 —— 已修复；称此处有问题的文档已过时 |
| 任何嗅探器、peek/read 所有权 | `modules/sniff.md` | §2 所有权 |
| 嗅探循环、分片 QUIC | `modules/sniff.md` | §3 两个循环 → Packet |
| 嗅探 → 路由元数据契约 | `modules/sniff.md` | §4 |
| 嗅探检测中**未**修复的薄弱点 | `modules/sniff.md` | §6 |
| MASQUE 数据面、capsule、会话 | `modules/masque-connectip.md` | §1 `transport/masque` |
| MASQUE 端点 | `modules/masque-connectip.md` | §2 `protocol/masque` |
| 两个 MASQUE 解析器 | `modules/masque-connectip.md` | §3 两者不可互换 |
| MASQUE MTU / PTB | `modules/masque-connectip.md` | §4 |
| 原生 Naive 入站 | `modules/naive-http-transport.md` | §2 服务端入站行为 |
| UoT v1/v2 | `modules/naive-http-transport.md` | §2 → UoT v1/v2 的目的地语义 |
| Naive 目标 ACL / SSRF | `modules/naive-http-transport.md` | §3 风险最高的区域 |
| `transport/http`、`common/httpclient` | `modules/naive-http-transport.md` | §4 |
| XHTTP 模式 | `modules/xhttp-client-transport.md` | §4 模式 |
| XHTTP 字段参考 | `modules/xhttp-client-transport.md` | §5 完整字段参考 |
| XMUX 复用、全有或全无的默认设定 | `modules/xhttp-client-transport.md` | §13.4 重要的全有或全无语义默认规则 |
| XHTTP fork 生命周期 / 裁剪 / 复用 | `modules/xhttp-client-transport.md` | §14 fork 特有的 XMUX 生命周期行为 |
| packet-up POST 节奏、高 RTT 吞吐、响应流水线 | `modules/xhttp-client-transport.md` | §12.3 POST 节奏，以及响应完成为何不做流水线化 |
| Direct Offload | `modules/data-path-optimization.md` | Part A |
| 流量类别 + 上传调度器 | `modules/data-path-optimization.md` | Part B |
| 拨号调速器（dial governor） | `modules/data-path-optimization.md` | Part C |
| 缓冲区规则、借用视图、批处理 | `modules/buffer-ownership.md` | §1 这些规则，以及每条被违反时会坏什么 |
| splice 建立交接与历史回退缺陷 | `modules/buffer-ownership.md` | §2 splice 路径 |
| MTU 数量（三个，不是一个） | `modules/mtu-and-geometry.md` | §1 |
| PTB | `modules/mtu-and-geometry.md` | §2 |
| `common/bufgeom` 几何计算 | `modules/mtu-and-geometry.md` | §4 |
| 低内存几何档位（geometry profile） | `modules/mtu-and-geometry.md` | §5 |
| 睡眠/唤醒/息屏/锁屏 | `modules/power-mobile-lifecycle.md` | §2 级别/边沿/快照词汇表 |
| 设备轴、`ReuseSuspect` | `modules/power-mobile-lifecycle.md` | §7 |
| 定时器普查 | `modules/power-mobile-lifecycle.md` | §6 |
| OOM 压力、分层回收、重置与停止/重载屏障 | `modules/power-mobile-lifecycle.md` | §4 OOM 回收协调 |
| Android 裁剪阶梯 | `modules/power-mobile-lifecycle.md` | §3 |
| libbox ABI、`SetupOptions` | `modules/libbox-platform-contract.md` | §1、§5 ABI 版本化 |
| CommandServer / CommandClient | `modules/libbox-platform-contract.md` | §4 |
| Apple 固定点及其缺口 | `modules/libbox-platform-contract.md` | §6 Apple 固定点 —— 以及那个缺口 |
| 两处刻意的上游接口破坏 | `modules/libbox-platform-contract.md` | §8 |
| 构建标签、裁剪、标签极性文件对 | `modules/build-pruning-release.md` | §2 带 `_stub` 孪生文件的标签极性文件对 |
| 发布档位 | `modules/build-pruning-release.md` | §3 |
| 固定依赖前缀规则 | `modules/build-pruning-release.md` | §5 是前缀问题，不是清单问题 |
| 生成器、`cmd/internal/*` | `modules/build-pruning-release.md` | §4 |
| CI 实际运行了什么 | `modules/ci-release.md` | §1 实际运行的内容 |
| **未接线的门禁 —— 系统性风险** | `modules/ci-release.md` | §2 |
| `verify-evidence/` 的陈旧问题 | `modules/ci-release.md` | §3 |
| 需要运行的复检命令 | `modules/ci-release.md` | §4 复检者必须真正运行的命令 |
| 发布溯源 | `modules/ci-release.md` | §5 发布溯源 |

## 按关键词/别名路由（Route by keyword / alias）

| 查询或别名 | 规范主题 | 位置 |
|---|---|---|
| direct, direct offload, L0, native bypass, fast path, fast_path, bypass | fast_path 有**两种**含义 —— 先确认是哪一种 | 组策略 → `modules/fast-path-group-policy.md` §2；按流转卸载 → `modules/data-path-optimization.md` Part A |
| sleep, screen off, lock, pause, wake, governor, reload window, device axis | 电源与移动端生命周期 | `modules/power-mobile-lifecycle.md` §2, §5 |
| epoch, generation, lease, rebuild, reuse band | 运行时协调 | `modules/core-lifecycle-runtime.md` §3 |
| trim, low memory, memory pressure, ReleaseMemory | 内存策略 | `modules/core-lifecycle-runtime.md` §3；Android 阶梯 `modules/power-mobile-lifecycle.md` §3 |
| zero-copy, splice, splice defect, buffer pool, batch | 缓冲区所有权 | `modules/buffer-ownership.md` §1–2 |
| FakeIP, cache commit, DNS leak, domain_resolver | DNS | `modules/dns-demand.md` §2–5 |
| nxdomain, negative cache, negative TTL, QNAME-wide verdict, `nxdomainCache` | NXDOMAIN 域名缓存 | `modules/dns-demand.md` “The QNAME-wide NXDOMAIN negative cache”；不变量 `INVARIANTS.md` A21 |
| adblock, ad blocking, advertising rule-set, NXDOMAIN verdict, negative caching of a blocked name, "why not reject" | adblock 动作 | `modules/dns-adblock-action.md` §1, §5, §7 |
| peek, read ownership, fragmented QUIC, unsniffable | 嗅探 | `modules/sniff.md` §2–3 |
| CONNECT-IP, capsule, DATAGRAM, PREF64, PTB | MASQUE | `modules/masque-connectip.md` |
| UoT, masquerade, padding, `server_limits`, SSRF | Naive | `modules/naive-http-transport.md` §2–3 |
| XMUX, stream-one, packet-up, splitHTTP, X-Padding, H2/H3 | XHTTP | `modules/xhttp-client-transport.md` |
| traffic_class, traffic_scheduler, backpressure, pacing | 数据路径 | `modules/data-path-optimization.md` Part B |
| tag stub, pruning, registry, DEFAULT_BUILD_TAGS | 构建 | `modules/build-pruning-release.md` §1–3 |
| schema, schema.json, option/schema.go, generated docs, stale generated artifact | 生成式 schema 链条及其复检契约 | `modules/build-pruning-release.md` §4；`modules/README.md` §Additional ownership and coverage limits（schema 行） |
| release authority, release contract, canonical asset list, asset allowlist, artifact provenance, exact-SHA provenance, checksum, read-back, draft-first, dry-run, pinned candidate, `Release-Prepared-Candidate`, `release-prepare-plan`, `overall_state`, `publish-args`, `expected-assets`, `verify-public-release`, single source of release truth | CI 与发布溯源 | `modules/ci-release.md` 顶部 E08 条与 §1, §5 |
| pipeline DAG, unwired gate, duplicate gate, gate ownership, which workflow runs what | CI 门禁所有权 | `modules/ci-release.md` §1–2 |
| SIGPIPE, pipefail, exit-code false negative in a gate | shell 门禁正确性 | **仅历史**：`reports/core/_ci_reaudit.md`；当前没有模块章节负责它 |
| Apple source authority, Android AAR provenance, Windows artifact provenance, Unix/macOS release authority | 各平台构建产物溯源 | `modules/ci-release.md` §5；`modules/libbox-platform-contract.md` §6–7 |
| Windows daemon, boxdd, Named Pipe, peer authentication, service install, worker, executable identity, signer trust, Authenticode, certificate validity, code-signing EKU, same-file check | Windows 守护进程信任边界 | `modules/windows-daemon-security.md` |
| unwired gate, stale evidence, VERIFIED_CI, SKIP | 证据纪律 | `modules/ci-release.md` §2–3；`README.md` §the four status labels |
| orphan, provenance, patch-id, upstream twin | Git 溯源 | `BASELINE.md` §the provenance test |
| tag scheme, annotated tag, release identity | 发布身份 | `BASELINE.md` §Fork release lineage; §The three traps this repository has already paid for |
| baseline, delta, "is the KB current?" | 基线 | `BASELINE.md` §post-baseline incremental reading |

## 按源码路径路由（Route by source path）

| 路径或符号 | 主要模块 | 章节 |
|---|---|---|
| `box.go` | `modules/core-lifecycle-runtime.md` | §2 启动/关闭顺序 |
| `adapter/lifecycle.go`、`adapter.Scope` | `modules/core-lifecycle-runtime.md` | §1 |
| `common/runtimecoord` | `modules/core-lifecycle-runtime.md` | §3 |
| `route/reference.go`、`ReferenceManager` | `modules/core-lifecycle-runtime.md` | §4 |
| `common/physicalpath`、`common/routeflow` | `modules/path-selection-validation.md` | §2–3 |
| `route/fast_path.go`、`option/fast_path.go` | `modules/fast-path-group-policy.md` | §2, §11 |
| `protocol/group/selector.go`、`protocol/group/urltest.go` | `modules/path-selection-validation.md` + `modules/fast-path-group-policy.md` | §4 / §9 |
| `common/trafficclass`、`common/trafficsched` | `modules/data-path-optimization.md` | Part B |
| `common/bufgeom` | `modules/mtu-and-geometry.md` §4 + `modules/buffer-ownership.md` §1.1 |
| `common/power` | `modules/power-mobile-lifecycle.md` | §1–2 |
| `internal/memmetrics` | `modules/power-mobile-lifecycle.md` | §4 |
| `dns/transport/group` | `modules/dns-demand.md` | §1, §4 |
| `dns/client_negative.go` —— QNAME 级 NXDOMAIN 判定 | `modules/dns-demand.md` | “The QNAME-wide NXDOMAIN negative cache” |
| `route/rule/rule_action.go` → `RuleActionAdblock`、`dns/router.go` → `walkDNSRules`、`constant/dns.go` → `DefaultDNSNegativeTTL` | `modules/dns-adblock-action.md` | §8 放置位置、§13 TTL 选择 |
| `transport/masque`、`protocol/masque` | `modules/masque-connectip.md` | §1–2 |
| `protocol/naive`、`transport/http`、`common/httpclient` | `modules/naive-http-transport.md` | §2, §4 |
| `transport/v2rayxhttp` | `modules/xhttp-client-transport.md` | §1–22 |
| `experimental/libbox`、`daemon/` | `modules/libbox-platform-contract.md` | §1, §4 |
| `cmd/internal/*`、`release/*` | `modules/build-pruning-release.md` | §4, §6 |
| `option/schema.go`、`docs/schema.json`、`schema/generate.go` —— 生成的 schema 产物 | `modules/build-pruning-release.md` §4（生成器） + `modules/README.md` §Additional ownership and coverage limits（schema 行） | §4 / schema 行 |
| `.github/workflows/*`、`scripts/ci/*` | `modules/ci-release.md` | §1–5 |
| `option/provider.go`、`provider/*`、`adapter/provider/*`、`protocol/group/provider_members.go` | [出站 Provider](modules/outbound-provider.md) | 所有权与验收 |
| `protocol/vless/encryption` | `modules/xhttp-client-transport.md` | VLESS 加密边界 |
| `experimental/boxdd/**` —— Windows 守护进程、服务、worker、命名管道 | `modules/windows-daemon-security.md` | §1（角色）、§4（握手）、§5（Authenticode）、§6（固定点） |
| `clients/{apple,android,desktop}` | 独立仓库；只记录核心侧 | `modules/libbox-platform-contract.md` §6–7 |

## 按不变量/验收路由（Route by invariant / acceptance）

| 问题 | 位置 |
|---|---|
| 这条规则是硬性不变量，还是一般约定？ | `INVARIANTS.md` §A 硬性不变量 vs §B 约定 vs §C 策略 vs §D 实现细节 |
| 哪条不变量负责 `Scope` 资源清理？ | `INVARIANTS.md` A1 |
| 哪条负责租约 / “一次只做一次恢复”？ | `INVARIANTS.md` A2 |
| 哪条负责缓冲区所有权？ | `INVARIANTS.md` A6, A7 |
| 哪条负责 NXDOMAIN 的名字级放宽？ | `INVARIANTS.md` A21 |
| 哪条负责发布复验？ | `INVARIANTS.md` A12；`ACCEPTANCE.md` §12 |
| 哪条负责失败即拒绝的发布验收？ | `INVARIANTS.md` A20 |
| 哪条负责标签 stub 规则？ | `INVARIANTS.md` A16 |
| 哪条负责上游/fork 所有权边界？ | `INVARIANTS.md` A15 |
| 我如何复检一个子系统？ | `ACCEPTANCE.md` —— 与模块对应的编号章节 |
| 已知不稳定 / 已知失败？ | `ACCEPTANCE.md` §Known-failing and known-flaky set |
| fork 的长期限制？ | `ACCEPTANCE.md` §The fork's own standing limits |

## 历史主题 → 当前事实（Historical topics → current truth）

归档报告是**线索，不是当前事实**（`REFRESH.md` §2）。某个主题已经有归档报告时，
先读模块；只有想理解当初怎么做出的决定，才再查阅归档。

| 历史主题 | 当前事实所在位置 |
|---|---|
| fast_path 组策略 | `modules/fast-path-group-policy.md` |
| L0 / direct 覆盖 | `modules/data-path-optimization.md` Part A |
| 物理路径 / 路由感知的能力校验 | `modules/path-selection-validation.md` §1–3 |
| DNS 对齐 / 消费方需求 | `modules/dns-demand.md` §4 |
| WireGuard 生命周期 / 普查探针 | `modules/core-lifecycle-runtime.md` §3；`COMMIT-INDEX.md` |
| Apple 源码权威 / 精确 SHA 解析 | `modules/libbox-platform-contract.md` §6 |
| Android 构建 / AAR 流水线 | `modules/libbox-platform-contract.md` §7；`modules/build-pruning-release.md` |
| Windows 运行时 / 能力门禁 | `modules/windows-daemon-security.md` §1, §5；历史位置 `modules/libbox-platform-contract.md` §8 |
| CI DAG / 重复门禁的移除 | `modules/ci-release.md` §1–2 |
| 发布产物信任边界 | `modules/ci-release.md` §5；`INVARIANTS.md` A12, A20 |
| 标签处理安全性 | `INVARIANTS.md` A16；`modules/ci-release.md` §5 |
| SIGPIPE / pipefail 假阴性修复 | `modules/ci-release.md` §5；`COMMIT-INDEX.md` §10 |
| 上游被吸收的变更 | `BASELINE.md` §the provenance test；`COMMIT-INDEX.md` 的溯源词汇表 |
| sing-tun 被吸收的修复 / fork 修复 | `modules/build-pruning-release.md` §5；`modules/mtu-and-geometry.md` |
| 发布允许清单 / 校验和 / 试运行 / 回读 | `modules/ci-release.md` §5；`ACCEPTANCE.md` §12 |
| Anywhere 第二轮研究、构建，以及 DNS/规则集/MASQUE/QUIC 所有权工作 | `reports/anywhere-round2/README.md`（归档）；当前行为仍由各模块负责 |

## 维护（Maintenance）

`modules/README.md` 提供任务到模块的总览，本文件进一步索引具体章节、别名、源码路径和符号。两者应保持各自职责。

新增或重命名模块章节时，请同步检查本索引中的章节名称和链接；刷新时还应按 `REFRESH.md` 检查模块结构、跨文件一致性和基线记录。

## 2026-11-10 归档：Apple NE / Libbox 接口（0.1.45 目录）

目录名 `0.1.45` 由交接指定；实际构建/发布版本是 `0.1.44`，归档时不存在 `0.1.45` 的构建记录。

| 任务 / 关键符号 | 直接入口 |
| --- | --- |
| 命令目标归属、`targetChanged`、本地正文边界 | [归档说明](reports/0.1.45/TASK10-APPLE-NE-README.md) |
| 正文一次提交、编辑器与刷新共用锁、回执四要素归属 | [裁定表](reports/0.1.45/TASK10-APPLE-NE-VERDICT.md) |
| NE 启动记录、内存候选恢复、接收端选中准入 | [裁定表](reports/0.1.45/TASK10-APPLE-NE-VERDICT.md) |
| Provider 发布边界、刷新策略、旧 daemon 能力缺口 | [复审判定](reports/0.1.45/TASK10-APPLE-NE-VERDICT.md) |
| 跨进程正文与 NE 会话代次两项未闭环限制 | [已知限制](reports/0.1.45/TASK10-APPLE-NE-README.md) |
