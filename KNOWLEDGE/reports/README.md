# 历史报告：审计、验证与发布记录

## 当前阅读路线与状态更正（Current routes and supersession）

先看 [2026-11-05 增量校准](../CALIBRATION-2026-11-05.md) 的历史材料处置表；其中区分 KEEP、ABSORB 与被取代的阶段状态。

- **iOS/macOS R3 专项（2027-01-01，v0.1.72 正式版）**：[平台进程能力误报与同步 Go→Swift 回调临时对象滞留](2027-01-01-ios-memory-ffi.md)。R1/R2/R3 脱敏复算、CAP 三态与到达事实修复、官方 sing-ffi beta.8 的同步 `_dispatch` autoreleasepool、真实 macOS/Windows 验证和未完成真机边界；候选阶段形成的专项证据，现已进入正式版；源码、跨编译和 Windows shim 仍不构成真机 PASS。
- **产品功能**：[自签与本地回环指南](../../docs/IOS-SELFSIGN-AND-LOOPBACK.md)，当前设计归 Apple 模块。
- **资源治理**：[资源准入模块](../modules/resource-admission.md)，初次报告的“仅 AnyTLS”已扩展到共享 TLS，版本发布竞态已有后续修复。
- **Cronet**：[patch5、Linux DNS及正式消费](release/cronet-patch5-linux-dns-2026-11-05.md)，取代旧四平台重建和旧 publisher 阻塞状态。
- **数字与实现对照**：[性能专页](../../docs/PERFORMANCE-COMPARISONS.md)，按条件收录 XHTTP/Mieru、规则集、TUN、调度与 Naive 数据。
- **版本历史**：[v0.1.39详述](../../docs/releases/v0.1.39.md)、[v0.1.33补写](../../docs/releases/v0.1.33.md)；原始发布说明归档继续保留。
- **低内存构建专项（2027-01-02）**：[完整版内核 `with_low_memory` A/B 复测](low-memory-ab-20270102/README.md)。三个对照回合的桌面 WSL2 实测：保留移动低内存档、桌面维持标准档；高并发可见小幅内存收益，但 QUIC 单流有 CPU/吞吐代价信号，iOS NE 仍是推测。

下方报告原文不因索引更新而变为当前全量认证。

本目录保存项目在各个时间点形成的架构审计、专项验证、发布收尾和客户端调查报告。它们集中归档于此，方便按时间、审阅对象和主题追溯。

## 如何使用历史报告

> **报告记录的是当时检查过的事实，不能直接当作当前源码的结论。**

- 知识库描述的源码版本由 `BASELINE.md` 确定；当前知识的入口是 `INDEX.md` 和 `modules/`。报告不能覆盖源码或这些入口文档。
- 报告与源码不一致时，以源码为准，并记录差异及其原因。例如，`convergence/POST_REFACTOR_AUDIT_2026-10-17.md` 记录了后续审计发现的回归和对先前报告的更正。
- 新增报告不等于刷新知识库，也不会移动生产基线。
- 引用报告时使用其中标明的证据等级；未注明等级的内容，最多按 `VERIFIED_SOURCE` 对待。工作流声明不代表实际运行。后续独立核实的 CI 运行记录只适用于其对应提交和作业。
- `-race`、设备行为与跨平台验证的范围以各报告为准；因环境限制未运行的检查应记为 `BLOCKED_BY_ENVIRONMENT`，不能当作通过。

## 目录结构

| 目录 | 内容 |
|---|---|
| `low-memory-ab-20270102/` | **2027-01-02 专项实测归档（文本）**：完整版内核 `with_low_memory` 开关的 A/B 构建、同条件三轮数据、CPU/内存/分配/GC、负载后回落及 Codex 三轮审阅结论；仅适用于 `03cb27fe13` 的 WSL2 桌面回环，不含 iPhone 真机结果 |
| `0.1.45/` | 两个归档共用本目录，各自的时点不同：①五个阶段的 0.1.45 RC 归档（配置恢复/预览、双栈 DNS、资源治理、H3/H2、02 测速与 Apple NE 接口，2026-11-11；最终 pin 见 `release/source-lock.json`）；②Apple NE / Libbox 接口施工与复审归档（2026-11-10，命令目标归属、正文一次提交、回执归属、NE 启动记录与内存候选、Provider 发布边界与刷新策略），该归档的目录名由交接指定，其发布版本是 `v0.1.44`，与树内 `release/JIEJIE_VERSION` 的 0.1.45 不是同一时点 |
| `technical-debt-2026-12-06/` | 历史记录（未核验）：2026-12-05~06 债务专项的主账、全量核销报告、键清单与关闭证据索引；口径与当时分布见 [技术债模块](../modules/technical-debt.md) |
| `0.1.71-upstream-fusion/` | **本轮执行归档（非发布）**：v0.1.71 统一任务唯一实时执行台账、寄存器与分项报告存放处；验收状态以当前台账/源码为准，不表示整体完成或已发布 |
| `full-audit-2026-12-26-evidence/` | **原始审计证据（2026-12-26）**：本轮全仓库债务清理与选择性上游融合的只读快照与取证输入；历史证据不替代当前源码/运行验收 |
| `reclaim-lifecycle-phase2-2026-12-20/` | 历史记录（未核验）：前序 phase2 reclaim-lifecycle 的最终交接、HIST-MAP 对账与 closing-rounds 台账；作为历史证据归档登记，不代表当前源码或本次 P3-TUN 验收结论 |
| `p3-tun-integration-2026-12-21/` | **候选记录（PARTIAL，未发布）**：P3-TUN 本会话 Debug 方式、r24→605d24e228 delta/覆盖表、OPEN-26 逐数据报 guard、协议/依赖深审、Cronet Go-only pin 消费、Android rebind/pin-runs、CI 快照与 final candidate 门禁；固定 0.1.66 **最终候选** `605d24e228`，不是 final/发布结论；含明确标注的 **DRAFT** 版本页/公告（07/08，不进入正式索引）；机制主文见各模块与 `modules/packet-destination-guard.md` |
| `historical-debt-ledgers-2026-12-11/` | 历史记录（未核验）：本机历史债务台账全集归档——253 行总账、253 键清单、关闭证据索引、B1–B5 批次、W1–W7 窗口核销、六类历史缺件、裁决与逐仓来源账；**12-11 复核**（关闭 77 / 开放 176）见 [复核页](historical-debt-ledgers-2026-12-11/06-recheck-2026-12-11/README-recheck.md) |
| `convergence/` | 架构收敛、后续对抗审计及专项审计 |
| `core/` | 核心包、构建发布配置及知识库增量审计；以 `_` 开头的文件是工作笔记 |
| `release/` | 发布阶段、分支收敛、交接与收尾记录 |
| `windows-client/` | Windows 客户端安装、卸载、诊断和共存调查 |
| `anywhere-round2/` | Anywhere 第二轮研究及 DNS、规则集、MASQUE、QUIC 所有权相关记录 |
| `anywhere-round3/` | Anywhere 第三轮审计、实现和调试交接 |
| `tun-fast-path/` | TUN Fast Path 的价值评估与验收记录 |
| `fork-audit-2026-11-04/` | 依赖 fork 审计整改、十仓实测、iOS command socket 路径二次修复 |
| `fork-consolidation/` | QUIC-GO fork 迁移（预检、最终、回滚）、sing 17 提交上游融合与分支清理的阶段归档（2026-10-24～10-25） |
| `network-recovery/` | 网络更换后 transport 不再永久失效的专项修复记录（2026-11-09） |
| `protocol-upgrade/` | 协议升级与上游优化的最终收尾（2026-11-02） |
| `other-project-learning-and-integration/` | 本轮“其他项目的学习和缝合”工程：55 项覆盖账、三种账合同、来源核验、证据、阶段交接与未采纳探索（01–04 已完成，05 进行中，06 预置 F01） |
| `ios-selfsign-compat-2026-11-04.md` | 自签兼容全过程：样本分析、五次真机失败、三次 socket 修复、App Group 组名发现与最终打通；含经验与残余风险 |
| `LINE-REFERENCE-AUDIT-2026-12-02.md` | 行号引用复核表（`REFRESH.md` §40-13 的产物）：范围是本轮刷新触及的 5 个知识文件，146 处 `path:line` 中 98 处解析到符号、48 处未解析。**结论为 `INCOMPLETE`**——未解析不等于引用错误，只等于本轮没有证明它对 |

## 报告索引

- [JiejieBox 工程架构与改造最终评估报告（2026-11-01）](core/JiejieBox_工程架构与改造最终评估报告_2026-11-01.md)：综合整理共享核心、协议集成、依赖改造和发布演变；报告原文保留，历史测试和判断仅适用于各自标注的范围。
- [JiejieBox 全仓库债务清理与选择性上游融合审计报告（2026-12-26）](JiejieBox-全仓库债务清理与选择性上游融合审计报告.md)：v0.1.71 统一任务的原始审计输入与验收分母来源；执行进展、独立复核和剩余项以 [唯一实时执行台账](0.1.71-upstream-fusion/EXECUTION-LEDGER.md) 为准，不把审计建议当已关闭。
- [JiejieBox 完整版内核 `with_low_memory` A/B 复测（2027-01-02）](low-memory-ab-20270102/README.md)：同提交、同工具链、仅差该标签的完整内核三轮对照；结论为保留档位、桌面维持标准默认、移动继续保留，并明确 iOS NE 未实测。

已纳入版本控制的报告使用提交日期，后来归档的报告使用文件记载日期。表中“当时有效”指报告审阅时的状态，不表示今天仍然有效；后续改动可能已经取代其中的结论。已知替代关系会保留在索引中，使用时请对照当前模块和源码。“历史记录（未复核）”是本轮补登记的归档条目：只声明它在某个时点写成并已归档，没有对它重新做源码或运行复核——它既不是 `PASS`，也不因登记而成为当前结论。

### low-memory-ab-20270102/

| 报告 | 日期 | 内容 | 当时状态 |
|---|---|---|---|
| [`README.md`](low-memory-ab-20270102/README.md) | 2027-01-02 | 完整版内核 `with_low_memory` 开/关三轮 A/B：构建与依赖作用范围、桌面 WSL2 实测中位数/波动/差值与百分比、吞吐/CPU/分配/GC/回落、保留与默认档位建议、iOS NE 外推边界 | 固定 `03cb27fe13` 的桌面回环实测；文本报告，原始数据、脚本和二进制未入库；不移动知识基线 |

### convergence/

| 报告 | 日期 | 内容 | 当时状态 |
|---|---|---|---|
| `ARCHITECTURE_CONVERGENCE_2026-10-17.md` | 2026-10-17 | 11 个提交的架构收敛：构造期确定 dialer 能力、每次操作只观察一次网络、旁路与用户态行为一致、L3 生产对象图测试，以及 `NetworkManager` 增长上限。审计后**已更正**：D10/D11 描述最终设计，保留被取代方案供追溯 | 更正后当时有效 |
| `POST_REFACTOR_AUDIT_2026-10-17.md` | 2026-10-17 | 对抗审计：发现一处生产回归（outbound 响应仓库级能力接口，改变了 WireGuard bind），一处未覆盖目标路径的修复，以及一个仅靠直接设置字段验证的守卫 | 当时有效 |
| `POST_REFACTOR_AUDIT_ADDENDUM_2026-10-17.md` | 2026-10-17 | 汇总审计提出的覆盖缺口、fail-open / fail-closed 清单和 `common/runtimecoord` 边界结论 | 当时有效 |
| `RULE_SET_LIFECYCLE_AUDIT.md` | 2026-10-17 | 规则集生命周期专项审计：所有权、重载清理、updater/watcher/goroutine 退出和 GeoIP/GeoSite 可达性。当时未发现缺陷，新增七项调用链测试 | 当时有效 |

### core/

| 报告 | 日期 | 内容 | 当时状态 |
|---|---|---|---|
| `_root_test_audit.md` | 2026-10-14 | 根包测试整理审计，只读 | 历史记录 |
| `_boxdd_audit.md` | 2026-10-14 | `experimental/boxdd` 在 `8a008c5d02d2` 的审计 | 历史记录 |
| `_ci_reaudit.md` | 2026-10-14 | `ci-release` 在 `8a008c5d02d2` 的复审 | 历史记录 |
| `_kb_delta_map.md` | 2026-10-14 | 知识库增量 `a267e99e0 -> 5fc4f9366` | 已由后续基线取代 |
| `HAKO_SCALE_ARCHITECTURE_AUDIT_2026-10-17.md` | 2026-10-17 | `42222237d` 上的大配置成本：最高 100 万域名的规则集对象成本（稳定态 8.3 MiB、加载 42.5 MiB）、加载瞬态分解、冷节点普查（每个 2,035 B 且不创建线程）、出站静态与运行时及后台 worker 清单；据此让乐观 DNS 刷新和 dashboard 下载遵循 `common/power`。 | 当时有效 |
| `HAKO_SCALE_DEBUG_AUDIT_2026-10-17.md` | 2026-10-17 | `e092ecec7` 的对抗审计：两个休眠门控及 closed 等状态、拒绝后的在途注册、等待循环退出和工厂接线；将 DNS governor 提前到构造期解析；5 项变异、热路径 A/B 与 `-race` 的 `BLOCKED_BY_ENVIRONMENT`。 | 当时有效 |
| `NETWORK_CAPABILITY_TRANSITION_PHASE01_2026-10-18.md` | 2026-10-18 | 四阶段网络能力切换的第一阶段，目标 `f868a8fb4`：事件图、单一能力来源、generation 与稳定性语义、转换矩阵（含同接口路由变化不推进 generation）、逐流捕获、familyHealth、恢复与缓存边界、热路径基准。19 项变异中 2 项原先存活，新增测试后可被检出；记录 7 项发现，含一项 Darwin 中风险；未修改生产文件。 | 当时有效 |
| `CANDIDATE_ADMISSION_FLOW_LIFECYCLE_PHASE02_2026-10-18.md` | 2026-10-18 | 第二阶段，目标 `c449256be3`：逐流 `admissionPolicy` 与入口单次捕获、生命周期和拒绝规则、保留的五处阶段门控，以及两个互不比较的 generation 计数器。修复未连接数据包的域名分支未执行策略的问题；15 项变异中 11 项被检出、3 项等价、1 项初版无效后已修正；`admits` 基准为 11–22 ns、零分配，动态问题交至第四阶段。 | 当时有效 |
| `CANDIDATE_ADMISSION_FLOW_LIFECYCLE_PHASE03_DEBUG_2026-10-18.md` | 2026-10-18 | 第三阶段，目标 `4e86eae6df7`：在所有者接口处统计捕获次数，发现并修复串行分支重复捕获 `captureAdmissionPolicy()` 的问题；记录 §3 前提更正、epoch 变化与生命周期取消的关系、200 对 × 6 阶段一致性矩阵、4 项均被检出的新变异，以及已覆盖范围与交给第四阶段的五项风险。 | 当时有效 |
| `NETWORK_CAPABILITY_TRANSITION_PHASE04_FINAL_2026-10-18.md` | 2026-10-18 | 第四阶段及四阶段验收，目标 `d385f5dff17`：说明本环境可验证的确定性阶段和未运行的 `-race`、真实系统事件顺序、1,000 流压力测试；记录真实消费者的 IPv4-only→双栈→同 epoch 下能力变化、Settling、familyHealth 重定键、100 次切换的 goroutine 数量、23 节证据映射、作者修正的四项判断，以及一个已取消 late candidate 仍启动但无影响的未决项；最终验收列出五项不作保证的范围。 | 当时有效 |
| `NAIVEPROXY_DEEP_AUDIT_2026-10-20.md` | 2026-10-20 | `7e42ca38e` 的 Cronet 与 Naive 审计：原生 Chromium 为 154.0.8037.49；按 CONNECT 选择协议；不可达 UDP 上强制 H3 约 4 秒失败；记录空闲 Engine 成本、绕过 DNS 策略的 DoH bootstrap、与 Caddy forwardproxy 的 padding 对照和 Go 服务端 `KEEP` 结论。互操作及 WAN 为 `NOT_RUN`。 | 当时有效 |
| `NAIVEPROXY_PERFORMANCE_INTEGRATION_IMPLEMENTATION_2026-10-20.md` | 2026-10-20 | 实现轮次 `11c4c1b27`→`0ef38b8ff`：P1 完成 CONNECT 握手并映射 `FailureFacts`，修复 407 未被识别的问题；P3 加入默认关闭的逐 CONNECT H3→H2 回退；P9 增加零 padding 回归测试；P7 修正文档默认值；P2 为 `BLOCKED_BY_NATIVE_API`。CONNECT 握手的 loopback 成本为 +0.519 ms。 | 当时有效 |
| `NAIVEPROXY_PERFORMANCE_INTEGRATION_DEBUG_2026-10-20.md` | 2026-10-20 | 该轮对抗调试与验收：H1–H17 回退攻击矩阵（含逐 CONNECT 选择、探测超时、407、乱序、64 并发失败和网络切换）、`h3ProbeContext` 预算切分及 NetError 与 teardown 分类顺序修复、verdict 的 `-race` 测试。结论为 `READY_WITH_LIMITATIONS`，WAN、macOS 和 Alt-Svc 未验证。 | 当时有效 |
| `DUAL_STACK_CROSS_COMPONENT_ARCHITECTURE_AUDIT_2026-10-20.md` | 2026-10-20 | `b721b988f`（v0.1.21）双栈跨组件只读审计及远端增量测量：准入、调用图、状态所有权、DNS/FakeIP、候选调度、地址族健康、生命周期、29 个出站/端点和外部实现对照。记录 1 项 `CONFIRMED_BUG`（流式 hostname 路径丢失本地地址族拒绝原因，并由仓库外探针复现）、2 项 `HIGH_CONFIDENCE_RISK`（组未转发候选规划能力、恢复流 producer 未等待退出）、7 项 `ALREADY_FIXED`；当时在 MSYS2 mingw gcc 16.2.0 下运行 `-race` 并通过。 | 当时有效 |
| `DUAL_STACK_CROSS_COMPONENT_CLOSURE_2026-10-20.md` | 2026-10-20 | 收尾复核：DS-01 在审计基线不可复现且已正确；测量并保留 DS-02 串行拨号；通过三个解析器矩阵确认 DS-03 producer 已等待退出；修复 SSH 未加锁关闭，并记录 17 个 `InterfaceUpdated` 实现、DS-04 尝试次数和 DS-05 边界。 | 适用于当时交付版本 |
| `DS03_RECOVERY_PRODUCER_CLOSURE_2026-10-20.md` | 2026-10-20 | DS-03 专项收尾：literal 与 parallel-network 恢复链的所有权表，以及配合、慢速配合和忽略取消三类解析器下 `LookupFamilies` goroutine 的测量；结论为 `NO_PRODUCTION_CHANGE`，并说明契约边界。 | 适用于当时交付版本 |
| `STARTUP_VALIDATION_COMPAT_CONSTRUCTION.md` | 2026-10-20 | 启动校验兼容性：能力不足告警后继续启动，缺失成员、身份冲突及无法兑现的承诺仍拒绝启动；记录 17 个检查范围、触发场景、测试和限制。 | 适用于当时交付版本 |
| `STARTUP_VALIDATION_COMPAT_DEBUG.md` | 2026-10-21 | 启动校验改造的对抗调试：START/WARN/RUNTIME 攻击矩阵、仍为致命错误的场景、已修复的消息缺陷及运行时 / CI 限制。 | 适用于当时交付版本 |
| `NAIVEPROXY_PERFORMANCE_READONLY_AUDIT_2026-10-20.md` | 2026-10-20 | `5b46c36d3` 的原生端到端性能复审：Chromium 154 客户端与 Go 服务端在 loopback 各测 5 轮并校验载荷。H2 为 457.7 MiB/s、5.5 CPU·s/GiB；H3 为 158.2、17.0；内核直连为 868.7，裸 TCP 为 3285.7。每 32 MiB 有 523 次写入和 523 次 flush；单个 H2 session 服务六次 CONNECT；短请求 814 req/s，p50 1.02 ms。Engine 取 2 时为 665 MiB/s；冷 H3→H2 回退约 4 秒。发现 `TestNaiveSelfInsecureConcurrency` 仍使用旧 NetLog ID 249（固定版本为 267），因此尚未验证连接池隔离；另有历史数字过期的文档缺陷。服务端结论 `KEEP / STOP`。 | 当时有效 |
| `NAIVEPROXY_KEEP_STOP_CLOSEOUT_2026-10-20.md` | 2026-10-20 | `KEEP / STOP` 结论的收尾：保留项与停止项的边界 | 历史记录（未复核） |
| `SIX_PROTOCOL_UNIFICATION_EFFICIENCY_AUDIT_2026-10-20.md` | 2026-10-20 | 六协议统一架构与执行效率全面审计（Phase 1） | 历史记录（未复核） |
| `SIX_PROTOCOL_EFFICIENCY_IMPLEMENTATION_2026-10-20.md` | 2026-10-20 | 六协议效率改造的实现轮次 | 历史记录（未复核） |
| `SIX_PROTOCOL_EFFICIENCY_DEBUG_2026-10-20.md` | 2026-10-20 | 六协议效率改造的对抗调试与验收 | 历史记录（未复核） |
| `KERNEL_FULL_AUDIT_REPORT_20261028.md` | 2026-10-28 | 全内核与依赖组合的生产级审计报告（日期取自文件名） | 历史记录（未复核） |

### release/

| 报告 | 日期 | 内容 | 当时状态 |
|---|---|---|---|
| `APPLE-PARENT-FINALIZE-REPORT.md` | 2026-10-11 | Apple 父仓库收尾 | 历史记录 |
| `B_GIT_EVOLUTION_REPORT.md` | 2026-10-12 | Android fork 的 Git 演进与来源 | 历史记录 |
| `BRANCH_CONSOLIDATION_TO_TESTING_FINAL.md` | 2026-10-12 | 将分支收敛到 `testing` | 历史记录 |
| `CORE_0.1.6_FINAL_CLOSURE_REPORT.md` | 2026-10-12 | 0.1.6 集成收尾 | 历史记录 |
| `GROUP_CROSSKIND_BRIDGE_CLOSURE.md` | 2026-10-12 | 组回退、跨类型依赖与 bridge 收尾 | 历史记录 |
| `ROUTE_AWARE_OUTBOUND_CAPABILITY_VALIDATION_FINAL.md` | 2026-10-12 | 路由感知的出站能力校验 | 历史记录 |
| `CI_RELEASE_POST_GREEN_OPTIMIZATION_REPORT.md` | 2026-10-14 | CI 通过后的构建与发布优化 | 历史记录 |
| `PHASE1_INTEGRATION_REPORT.md` | 2026-10-16 | 第一阶段拓扑审计、合并与收尾 | 历史记录 |
| `PHASE1_INTEGRATION_REPORT_ADDENDUM.md` | 2026-10-16 | 最终提交、发布情况与 CI 限制 | 历史记录 |
| `PHASE2_MERGED_STATE_AUDIT.md` | 2026-10-16 | 第二阶段合并状态审计与回归 | 历史记录 |
| `PHASE3_COMBINATION_DEBUG.md` | 2026-10-16 | 第三阶段集成树组合调试 | 历史记录 |
| `PHASE4_ACTIONS_RELEASE_AUDIT.md` | 2026-10-16 | 第四阶段自 v0.1.10 起的 CI / Release 差异审计 | 历史记录 |
| `PHASE5_BISECT_BLOCKED.md` | 2026-10-16 | 发布身份约束导致安装器二分排查受阻 | 历史记录 |
| `PHASE5_GATE6_DIAGNOSIS.md` | 2026-10-16 | 通过对照实验将 gate 6 问题定位为产品回归 | 历史记录 |
| `PHASE5_RELEASE_HELD.md` | 2026-10-16 | 发布在发布前门禁处暂停 | 历史记录 |
| `PHASE5_V0.1.15_CORE_FIX_STATUS.md` | 2026-10-16 | v0.1.15 内核吞错修复已合入，门禁仍失败 | 历史记录 |
| `PHASE5_V0.1.15_HANDOFF.md` | 2026-10-16 | v0.1.15 交接 | 历史记录 |
| `PHASE5_V0.1.15_STATUS.md` | 2026-10-16 | v0.1.15 状态 | 历史记录 |
| `PHASE5_V0.1.15_UNINSTALL_VERDICT.md` | 2026-10-16 | 经测量确认卸载等待问题属于产品缺陷 | 历史记录 |
| `PHASE5_FINISH_ASSESSMENT.md` | 2026-10-17 | 发布收尾：gate 6 对比受到混杂因素影响，挂起现象真实存在 | 历史记录 |
| `V018_RELEASE_HANDOFF.md` | 2026-10-14 | v0.1.8 发布交接 | 历史记录 |
| `V0.1.16_BRANCH_CONSOLIDATION_RELEASE_CLOSEOUT.md` | 2026-10-17 | v0.1.16 分支收敛与发布收尾 | 历史记录 |
| `LX_BUG_ORACLE_ROUND2_ADDENDUM.md` | 2026-10-15 | LX bug-oracle round 2 addendum | 历史记录 |

### windows-client/

| 报告 | 日期 | 内容 | 当时状态 |
|---|---|---|---|
| `WINDOWS_AUDIT_STATUS.md` | 2026-10-16 | Windows 客户端审计及交接状态 | 历史记录 |
| `WINDOWS_AUDIT_P0_STATUS.md` | 2026-10-16 | P0-1 至 P0-4 状态，其中一项确认为真实缺陷 | 历史记录 |
| `WINDOWS_AUDIT_P04_STATUS.md` | 2026-10-16 | P0-4 加固已实现，但受更严格的补丁解析器阻塞 | 历史记录 |
| `WINDOWS_AUDIT_P04_COMPLETE.md` | 2026-10-16 | P0-4 已完成，并在生成的 NSIS 中验证 | 历史记录 |
| `WINDOWS_AUDIT_DIAGNOSTIC_CHANNEL.md` | 2026-10-16 | 卸载器未写入内容，文件大小不增长 | 历史记录 |
| `WINDOWS_AUDIT_CHANNEL_FIXED.md` | 2026-10-16 | 诊断通道已修复，但卸载器仍无输出 | 历史记录 |
| `WINDOWS_AUDIT_FIRST_UNINSTALL.md` | 2026-10-16 | 首次卸载跟踪：选项已传入、`customUnInit` 已调用，但没有写入 | 历史记录 |
| `WINDOWS_AUDIT_UNINSTALLER_PROVENANCE.md` | 2026-10-16 | 卸载器来源记录，假设尚未测试 | 历史记录 |
| `WINDOWS_COEXISTENCE_SUBSCRIPTION_DEBUG_REPORT.md` | 2026-10-15 | Windows 共存与订阅流量：定向调试 | 历史记录 |
| `WINDOWS_COEXISTENCE_SUBSCRIPTION_FINAL_REPORT.md` | 2026-10-15 | Windows 共存与订阅流量：交付报告 | 历史记录 |
| `WINDOWS_COEXISTENCE_FINAL_CLOSEOUT_REPORT.md` | 2026-10-15 | Windows 共存收尾 | 历史记录 |

### anywhere-round2/

| 报告 | 日期 | 内容 | 当时状态 |
|---|---|---|---|
| `README.md` | 2026-10-19 | 本轮索引、依赖 pin 和交付内容 | 当时有效 |
| `anywhere-second-round-research.md` | 2026-10-19 | 独立审计：DNS 缓存所有权、TUN→QUIC 数据路径、QUIC ACK/重传、队列与预算、大型规则集加载，以及 A/B/C/D 分级 | 历史记录（描述 `ccc2812e45d`） |
| `anywhere-round2-construction.md` | 2026-10-19 | 实现矩阵：A0/A1/B2–B8、提交、前后测量与回滚 | 适用于当时交付版本 |
| `anywhere-round2-debug-audit.md` | 2026-10-19 | Red→Green 证据、对抗与跨组件测试，以及 race / 平台限制 | 适用于当时交付版本 |
| `anywhere-round2-final-summary.md` | 2026-10-19 | 提交、依赖 pin、测量结果、CI 链接和剩余风险 | 适用于当时交付版本 |

### anywhere-round3/

| 报告 | 日期 | 内容 | 当时状态 |
|---|---|---|---|
| `README.md` | 2026-10-20 | 本轮索引：被实测否定的方案、值得实现的方向和未运行的检查 | 当时有效 |
| `anywhere-round3-independent-deep-audit.md` | 2026-10-20 | `5064f20a9` 上的独立审计：测量 TCP `PacketTemplate`、XHTTP gather 轮询、HY2/TUIC 批处理和 TUN 批次分组四个候选；记录两个被否定的前提、两个 A 级候选（`portReturn.ReturnPackets` 每次调用的分配、L4 CONNECT-UDP 缺少 owned DATAGRAM 路径）、两个确认缺陷（`equalFoldASCII` 大小写折叠基值、`domain_keyword` 未转小写）、`ForwardStage.Flush` 持锁阻塞入队的活性风险、七项自主发现、微基准记录与后续方案。 | 仅适用于 `5064f20a9`，**不代表后续 HEAD** |
| `anywhere-round3-construction.md` | 2026-10-20 | 实现记录：A3-1 `ReturnPackets`（2 → 0 次分配，以及针对修改前代码的 Red→Green 验证）、A3-2 L4 owned DATAGRAM 和真实 HTTP/3 端到端测试、关闭路径依赖图及其两个边界测量、P3，以及被否决的 batch-owned 方案与测量结果 | 适用于当时交付版本 |
| `anywhere-round3-debug-handoff.md` | 2026-10-20 | 独立对抗审计交接：改动、命令、危险边界、可疑路径、依赖版本、CI 链接和未决事项 | 适用于当时交付版本 |
| `anywhere-round3-close-liveness-final.md` | 2026-10-20 | 关闭活性反例尝试：禁用空闲超时的对端、单向断链、测量时间线、缺少本端 ACK 时入站流量无法持续的原因，以及已提交的机制测试 | 适用于当时交付版本 |
| `anywhere-round3-debug-report.md` | 2026-10-20 | 验收记录：关闭等待的实测边界、阻塞端口后排队的操作、L4 所有权矩阵复核及剩余风险的解除条件 | 适用于当时交付版本 |

### tun-fast-path/

| 报告 | 日期 | 内容 | 当时状态 |
|---|---|---|---|
| `README.md` | 2026-10-24 | 本轮索引：快照、文件、结论与限制 | 仅适用于 `32c37219c59` |
| `tun-fast-path-value-review.md` | 2026-10-24 | D0 价值评估、路径矩阵、`fast_path` 优先级和决策 | 仅适用于 `32c37219c59` |
| `tun-fast-path-adversarial-debug.md` | 2026-10-24 | 对抗验收、具体判定与发现记录 | 仅适用于 `32c37219c59` |

## 新增报告

1. 按主题放入相应目录，并在文件名中写明审计内容和日期：正式报告使用 `SUBJECT_YYYY-MM-DD.md`，工作笔记使用 `_subject.md`。
2. 在上表记录报告、日期、审阅版本、覆盖范围和已知替代关系；不要把历史报告标成对未来任意版本都有效。
3. 报告与模块结论冲突时，应修正模块或在报告中记录冲突，不要让两者无说明地并存；见 `AGENTS.md` 工作规则 1。
4. 新增报告不会移动 `BASELINE.md`，也不等同于知识刷新。

### p3-tun-integration-2026-12-21/

| 报告 | 日期 | 内容 | 当时状态 |
|---|---|---|---|
| `README.md` | 2026-12-21 | P3-TUN 最终候选知识归档入口：固定坐标 605d24e228（0.1.66 候选）、三类提前源码审仍有效、Cronet Go-only 已消费、Android rebind 完成/pin-runs PASS、仍待 final CI/整项目 review/发布 | 候选快照 PARTIAL |
| `01-session-debug-playbook.md` | 2026-12-21 | 本会话 Debug 方法：分层协议审计、红→绿、独立复核、组合验证、CI 分型、边界纪律 | 方法记录，不是通过声明 |
| `02-r24-to-605d24e-delta-and-coverage.md` | 2026-12-21 | r24 8e852→605 的 60 commits/163 files、逐仓落点、pin 变化（含 Cronet 86ab/版本 0.1.66/Android af094c33）、覆盖/负例/未覆盖边界 | 固定候选增量盘点 |
| `03-packet-destination-guard.md` | 2026-12-21 | OPEN-26 guard 提交链、各轮 REJECT/整改、组合验证、微基准、r37 永久 ownership + r38/r39 fallback ownership/flags 闭合与 79ebbed8 通过 | 候选；未最终终审、未定稿 |
| `04-protocol-audits-and-dependency-fixes.md` | 2026-12-21 | Round26–28 MASQUE/Naive/TrustTunnel/XHTTP/Mieru/经典/WG/sing-quic 深审与依赖修；Cronet Go-only 成功/消费与四层 | 源码批记录 + final candidate 门禁，非最终整审 |
| `05-verification-and-ci-evidence.md` | 2026-12-21 | 证据等级、复核速查、09:16 605 CI 快照（4 success/2 in_progress）、Android rebind/binding、offline check-pin-runs PASS 覆盖 run 50705699834 | 候选过程证据，不是最终 CI |
| `06-open-items-and-release-gates.md` | 2026-12-21 | 三类提前源码审仍有效；Cronet Go-only/0.1.66/Android rebind/pin-runs 已记录；仍待 final CI 回读、最终整项目 review、公开回读 | final candidate 门禁清单 |
| `07-DRAFT-release-page-v0.1.66.md` | 2026-12-21 | **DRAFT/PARTIAL** 0.1.66 版本页草稿（按 TEMPLATE 结构：最终候选 605d24e228、v0.1.65→605 范围、依赖/兼容草稿、未验项） | **未发布草稿**，不进入 releases 正式索引/ci-release 事实 |
| `08-DRAFT-release-notes-v0.1.66.md` | 2026-12-21 | **DRAFT/PARTIAL** 0.1.66 对外更新日志草稿素材（未发布，不可当 CHANGELOG/GitHub 正文） | **未发布草稿**，公开前需发布执行人复核 |
| `09-r1-r23-early-coverage-appendix.md` | 2026-12-21 | **r1–r23 早期覆盖回填附录**：逐仓/逐模块矩阵、根因/反例/修复提交/最终消费证据、来源台账与日志索引；环境边界保留，不是重跑验证 | 已完成知识回填（历史证据归并） |

### 0.1.45/

| 报告 | 日期 | 内容 | 当时状态 |
|---|---|---|---|
| `TASK10-APPLE-NE-README.md` | 2026-11-10 | 归档说明、双仓候选与分支、证据词汇、两项已知限制、本机复现命令、脱敏范围 | 仅适用于所引 SHA |
| `TASK10-APPLE-NE-HANDOFF.md` | 2026-11-10 | 按链路说明修了什么、最危险的六个交错、证据与未验证项 | 仅适用于所引 SHA |
| `TASK10-APPLE-NE-VERDICT.md` | 2026-11-10 | 攻击矩阵逐项裁定（证据层级/红→绿/SHA）、三轮累计 21 条发现、两项 `FAIL` 限制与放行结论 | 仅适用于所引 SHA |
| `02_测速DNS与诊断_交付收尾报告_2026-11-10.md` | 2026-11-10 | 02 测速、DNS 与诊断的交付收尾：范围、结论与未执行项 | 历史记录（未复核） |
| `CONFIG-RECOVERY-AND-PREVIEW-2026-11-10.md` | 2026-11-10 | 配置规则与恢复、两端预览语义与采样验收 | 历史记录（未复核） |
| `DEBUG-SELF-REVIEW-2026-11-10.md` | 2026-11-10 | 定向自审：反例、负向对照与证伪记录 | 历史记录（未复核） |
| `DUAL-STACK-SOURCE-AND-RECOVERY-2026-11-10.md` | 2026-11-10 | 双栈 DNS 来源、字面恢复重确认与验收归档 | 历史记录（未复核） |
| `RESOURCE-GOVERNANCE-WAITERS-2026-11-10.md` | 2026-11-10 | 资源治理最终报告：等待者、预算与生命周期结论 | 历史记录（未复核） |
| `任务08_H3到H2回退_收尾报告.md` | 2026-11-10 | 任务 08：H3→H2 回退的收尾报告 | 历史记录（未复核） |
| `EVIDENCE-KIT.md` | — | 证据工具包说明（不入库，按需重建） | 流程说明，非审计报告 |
| `HANDOFF-ACCEPTANCE.md` | — | 验收交接：三项外部条件的定义与当前状态 | 历史记录（未复核） |
| `2026-12-07-施工复盘-死路与陷阱.md` | 2026-12-07 | 一周施工复盘：AAR 不可复现、输入集白名单为何必然被打穿、fnmatch 与 Go embed 语义差异、`set -u` 陷阱、偶发门禁与执行效率 | 当前有效，供接手先读 |
| `2026-12-07-未完成与外部阻塞.md` | 2026-12-07 | 未完成项与外部阻塞：发行决策、宿主缺失、债务总账口径、7 轮复核位置与最小恢复条件 | 当前有效，供接手先读 |
| `sfa-compatibility.md` | 2026-12-07 | SFA 兼容层迁移：官方线首次端到端构建证据（run/产物/锁一致性）、构建入口前提、三路机制索引第一批、阻塞与负向结论 | 当前有效，M18 首批归档 |
| [`2026-12-08-Android-0.1.60-运行验证与性能报告.md`](2026-12-08-Android-0.1.60-运行验证与性能报告.md) | 2026-12-08 | Android 0.1.60：x86_64 打通与设备证据、M11 红绿闭环、内核弃用误报修复、独立复验 15 项与整改、同构建类型性能对照与对 iOS 的启发 | 当前有效，含开放项与授权需求 |


## 当前债务口径（2026-12-12，施工窗口）

上一节表格里 `historical-debt-ledgers-2026-12-11/` 的说明写的是 12-11 复核口径（77 已闭 / 176 待处理）。
**当前口径在 [FINAL-LEDGER-2026-12-12](historical-debt-ledgers-2026-12-11/06-recheck-2026-12-11/FINAL-LEDGER-2026-12-12.md)**：

- 176 条复核内：**101 CLOSED / 20 WAIVED_NO_HOST / 23 BLOCKED_BY_INTEGRATION / 3 VERIFY / 7 OPEN / 2 DECIDE / 17 DEFERRED_0.1.62 / 3 OTHER_WINDOW**
- 加 77 条 12-07 原已闭 = **178/253**
- 候选：内核 `1e6441801`，Apple 客户端 pin `b56aaf78`

该页同时记录：23 条 BLOCKED 的共同根因已修（客户端 `underAppStore` + 内核启动期拒绝 + TESTFLIGHT/SELFSIGN 编译条件 + pin 链），
以及每条为什么还不能写成 CLOSED；C01 为什么是 PAUSED；T02/T06/T08 为什么现在不能动；以及六条「已研究过的否定结论」，
避免下一个窗口重试已经排除过的方案。
