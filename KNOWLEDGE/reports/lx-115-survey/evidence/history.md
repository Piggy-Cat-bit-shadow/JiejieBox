# 历史任务逐项复核

原始 ID 按各自文档命名空间保留。55 项来自 [MASTER_PLAN](../../other-project-learning-and-integration/MASTER_PLAN.md) §覆盖矩阵，原始状态是该历史窗口的取值。实际范围按 4d1fa5123c 重新定位。交叉链接是复验入口，只有明确列入复跑的测试有本轮运行证据。

状态采用 DONE-VERIFIED（限定证据所述分面）、OPEN（仍有工作）、DEFERRED（条件式重开）、UNKNOWN（原目标尚缺可验证结论）、SUPERSEDED（旧方案被替代）、IN-FLIGHT（有在途候选）、DUPLICATE（同一验收问题）。相似主题保留独立验收。

## 55 项覆盖矩阵

|ID|原目标与原状态|现状和本轮关联|当前源码入口|
|---|---|---|---|
|S01|参考项目、关联依赖、客户端锁文件与闭源边界的来源核验 · IMPLEMENTED_VERIFIED|DONE-VERIFIED · ARCH-07 锁与实际消费可对账，外部闭源身份仍隔离|go.mod|
|G01|唯一压力来源、资源观测、实际回收收益反馈与平台内存口径 · IMPLEMENTED_VERIFIED|OPEN · MEM-04 压力、回收回执和诊断分层，真机收益待测|service/oomkiller/memory_director.go · memory_director_apple_policy_test.go|
|G02|预算三类所有权、层级守恒、公平性与本地资源错误分类 · IMPLEMENTED_VERIFIED|OPEN · ARCH-06 创建和增长分账，拒绝保持本地归因|common/resourceguard/guard.go · guard_authority_revalidation_test.go|
|G03|TLS/AnyTLS 与 QUIC 真实共享创建、异步认证和 0-RTT 阶段准入 · IMPLEMENTED_VERIFIED（TLS/AnyTLS）；QUIC 子项见右|OPEN · ARCH-06 TLS/AnyTLS 许可可追踪，QUIC 共享创建仍需验证各调用者|common/resourceguard/held.go · held_lease_test.go|
|G04|Cronet 引擎初始化、原生连接创建和复用的真实覆盖 · BLOCKED_EXTERNAL|DEFERRED · ARCH-07 Go 引擎与原生创建分开，M-10 有原生构建时重开|protocol/naive/engine_lifecycle.go · engine_lifecycle_native_test.go|
|G05|Mieru Runtime、Mux 新 underlay 与重建路径的真实准入 · IMPLEMENTED_VERIFIED|OPEN · ARCH-06 已有 SDK 适配，M-06 需查失败归还|protocol/mieru/config.go · config_test.go|
|G06|快速失败的创建速率、退避、嵌套许可和请求类别继承 · IMPLEMENTED_VERIFIED|OPEN · ARCH-06 速率与退避存在，不能替代 XMUX 连接级门|common/resourceguard/rate.go · rate_destination_test.go|
|B01|XHTTP pending/in-flight/大 Write/共享数组容量的有界记账 · IMPLEMENTED_VERIFIED|OPEN · FIX-02 数组容量和上传字节分账，另见 Close 反例|transport/v2rayxhttp/packetup_alloc.go · packetup_alloc_ledger_test.go|
|B02|TUN、UDP 解析嗅探转发、控制队列与跨 Flow 聚合边界 · NOT_ADOPTED_WITH_EVIDENCE|IN-FLIGHT · ARCH-02 TUN 执行回执可定位，跨流聚合仍需 M-12|adapter/tun_memory_owner.go · tun_memory_owner_test.go|
|B03|relay 按需扩容共享预算、回落及压力联动 · NOT_ADOPTED_WITH_EVIDENCE|SUPERSEDED · MEM-05 旧按流增长已增加共享许可|route/conn_growth_buffers.go · conn_growth_buffers_test.go|
|B04|真实消费才返窗口额度、慢流反压与共享控制帧进展 · ALREADY_PRESENT_VERIFIED（XHTTP）|OPEN · FIX-02 直接读下载，库内窗口须另测|transport/v2rayxhttp/conn.go|
|B05|reF1nd 缓存首包 read waiter/batch 适配及完整包装链 · NOT_ADOPTED_WITH_EVIDENCE|DEFERRED · ARCH-02 缓存首包跨包装层，先证真实批量收益再开|common/badtls/read_wait.go|
|B06|传输抽象的半关闭、部分写、datagram 与所有权能力契约 · IMPLEMENTED_VERIFIED|OPEN · MEM-05 半关闭可观察，M-02 仍需验证共享层|route/conn_halfclose.go · conn_halfclose_contract_test.go|
|R01|跨节点跨代 active/idle/draining 驻留计费与真实终结 · IMPLEMENTED_VERIFIED|OPEN · ARCH-06 驻留有对象快照，未知库内资源仍独立|route/reference.go · reference_activity_test.go|
|R02|纯探测会话短驻留、业务升级与实际路径资源归属 · ALREADY_PRESENT_VERIFIED|OPEN · ARCH-05 业务活动与探测用途区分，真机待验|route/traffic_activity.go|
|R03|稳定节点描述符、重型协议惰性 Runtime 与可回收目录 · NOT_ADOPTED_WITH_EVIDENCE|OPEN · ARCH-05 已有 deferred 回收，整图拆分需实测收益|adapter/outbound/reclaim.go · reclaim_authority_test.go|
|R04|WG 惰性设备、完整 teardown/重建与驻留库存预算 · ALREADY_PRESENT_VERIFIED|OPEN · MEM-02 已有暂停和重建，冷构建准入未核销|transport/wireguard/endpoint.go · endpoint_association_test.go|
|R05|共享任务独立等待者、取消与晚到成功资源接纳/丢弃 · IMPLEMENTED_VERIFIED|OPEN · ARCH-06 等待者与共享 offer 分离，复验晚到成功|transport/v2rayquic/client.go · client_candidate_shape_test.go|
|R06|共享隧道内部 underlay 身份与首个业务流上下文隔离 · IMPLEMENTED_VERIFIED|OPEN · ARCH-06 代际和 per-flow 身份，SDK 内部仍缺证|transport/v2rayxhttp/generation.go · generation_loopback_test.go|
|R07|关闭 pending/阶段耗时/有预算堆栈 watchdog · IMPLEMENTED_VERIFIED|DONE-VERIFIED · ARCH-04 watchdog 只报告，不能替代清理|adapter/lifecycle.go · lifecycle_cleanup_isolation_test.go|
|R08|独立 endpoint 子 scope 有界并行关闭的收益与依赖验证 · NOT_ADOPTED_WITH_EVIDENCE|DEFERRED · ARCH-04 先证明依赖独立再并行，保留原有顺序|adapter/lifecycle_group.go · lifecycle_group_convergence_test.go|
|P01|全 Box 有界探测生产/队列/worker 与交互公平调度 · IMPLEMENTED_VERIFIED|OPEN · JJB-ARCH-11 有限生产者，按节点数重测峰值|common/urltest/measure.go · measure_contract_test.go|
|P02|选中/故障候选优先、分轮全覆盖、精确去重与新鲜度 · PENDING|OPEN · JJB-ARCH-11 有共享测量入口，验证去重键与分轮公平|common/urltest/measurement_share.go · measurement_share_test.go|
|P03|显式省电 failover/稳定槽位、退化确认与健康作用域 · PENDING|OPEN · JJB-ARCH-10 失败和探测策略需跨组健康回归|common/urltest/failover_policy.go · failover_policy_concurrency_test.go|
|P04|procfs 同 UID 合并、按需路径、多 owner 与缓存提交代次 · PENDING|UNKNOWN · JJB-ARCH-11 有平台查找入口，UID 合并代际未证|experimental/libbox/internal/procfs/procfs.go · procfs_test.go|
|D01|DNS 组请求预算、选举 token、输家取消与 survival 协调 · PENDING|OPEN · FIX-04 组策略与共享连接租约分立，复核输家退出|dns/transport/exchange_strategy.go|
|D02|DNS 共享查询 key、响应条件、旧结果与解析所有权保护 · PENDING|OPEN · FIX-04 M-03 已进 testing，跨请求缓存键另验|dns/transport/multiplexer.go · multiplexer_dialpath_test.go|
|F01|大 domain_keyword 编译自动机、小集合回退与规则语义 · PENDING|OPEN · JJB-ARCH-03 有编译匹配器，真实流量阈值待测|route/rule/domain_keyword_matcher.go · domain_keyword_matcher_test.go|
|F02|纯规则子结果的版本化缓存评估及正确 key · NOT_ADOPTED_WITH_EVIDENCE|DEFERRED · JJB-ARCH-03 先取命中率和 epoch 失效成本再决定|route/rule/domain_keyword_matcher.go · domain_keyword_matcher_test.go|
|F03|Provider/规则下载解析构建的瞬时预算、延期与旧结果 · PENDING|OPEN · JJB-ARCH-01 产物 staging 不能证明瞬时总预算|common/artifact/stage.go|
|F04|流式文件产物、兼容 manifest、mmap 租约与崩溃恢复 · PENDING|IN-FLIGHT · JJB-ARCH-01 M-09 需核映射引用和 cold/warm|common/srs/mmap.go · mmap_test.go|
|F05|应用侧预编译与扩展加载兼容协议的落地评估 · PENDING|UNKNOWN · JJB-ARCH-01 扩展兼容与客户端生产者未证|common/artifact/store.go · store_concurrency_test.go|
|C01|轻量 ConfigDocument/Analysis 与完整校验分层 · PENDING|DONE-VERIFIED · JJB-ARCH-00 解析与完整构造分层，保留原入口|experimental/libbox/analysis.go · analysis_bench_test.go|
|C02|复用 schema/registry/平台事实生成生效与能力报告 · PENDING|OPEN · JJB-ARCH-01 能力投影与实际生效配置需要对账|experimental/libbox/analysis.go · analysis_bench_test.go|
|C03|Provider 部分更新与提交状态 ApplyReport · PENDING|OPEN · JJB-ARCH-01 有变更计划与逐次回执，部分提交需验证|daemon/service_change.go · service_change_cancellation_test.go|
|C04|ChangePlan 按域执行、依赖闭包和多种 revision/epoch · PENDING|OPEN · JJB-ARCH-00 requestID、instanceID 与配置 revision 独立|daemon/started_service.go · started_service_apple_reload_identity_test.go|
|C05|常驻管理面、候选验证、last-good、恢复与依赖文件快照 · PENDING|OPEN · JJB-ARCH-00 旧配置恢复与外部文件一致性单独测试|daemon/config_recovery.go · config_recovery_business_test.go|
|C06|配置 Operations、模块依赖包和有限 IR 组织方式 · PENDING|OPEN · JJB-ARCH-01 现有提交边界，IR 重构须有明确消费者|common/configtx/commit.go|
|O01|基于真实 evaluator 的无副作用 DNS/Route Explain · PENDING|OPEN · JJB-ARCH-03 ExplainPath 投影，规则判定覆盖待证|experimental/libbox/diagnose.go · diagnose_connection_admission_test.go|
|O02|主动分阶段诊断、根因/no_ack/reused/findings 与有界队列 · PENDING|OPEN · JJB-ARCH-10 已有分阶段事实，端到端归因另验|adapter/diagnose_stage.go · diagnose_stage_test.go|
|O03|DNS 结构化事件、订阅门控与实际路径归因 · PENDING|OPEN · JJB-ARCH-05 有事件入口，订阅关闭与真实路径须复核|dns/events.go · events_dialpath_test.go|
|O04|有预算历史、top-K/分页/指标、敏感维度与能力发现 · PENDING|UNKNOWN · MEM-04 快照可定位，历史与分页成本需负载证据|daemon/connection_snapshot.go · connection_snapshot_test.go|
|O05|复用原生连接事件、reset/closed/掉事件重同步和兼容适配 · PENDING|OPEN · JJB-ARCH-02 实例标识可跟踪，丢事件重同步待实测|daemon/connection_event_envelope.go · connection_event_envelope_test.go|
|O06|UTF-8/typed-nil 错误桥接、错误链与 ABI 版本兼容 · PENDING|UNKNOWN · JJB-ARCH-12 ABI 兼容和错误链须实际客户端验证|experimental/libbox/command_server.go · command_server_apply_report_test.go|
|X01|QUIC 流式 detour 超长 datagram 与内核截断语义契约 · PENDING|OPEN · FIX-07 传递所有权与截断分别验证|transport/http/owned_datagram.go · owned_datagram_e2e_test.go|
|X02|QUIC 关闭真实中断底层读、deadline 和建连锁契约 · PENDING|OPEN · FIX-06 有代际 gate，仍需验证读阻塞中断|transport/http/client_h3.go · client_h3_admission_rate_test.go|
|X03|MTU 三种量、协议承载能力与现有多跳/路径图协调 · PENDING|OPEN · FIX-07 区分内层 MTU、外层包长和可用载荷|protocol/masque/client.go|
|X04|TrustTunnel/AWG3/REALITY/XHTTP/VLESS/路由器嗅探等剩余扩展逐项评估 · PENDING|SUPERSEDED · LXPORT-02 原无实现前提失效，按协议分别开放|transport/trusttunnel/client.go · client_borrow_window_test.go|
|X05|MITM/脚本/整栈重写与 Ghostlane 单 Go Runtime 经验的取舍 · PENDING|DEFERRED · ARCH-07 整栈方案等到有隔离成本与真实需求再评估|go.mod|
|M01|闲置维护 timer 合并、生命周期普查和回收反馈 · PENDING|OPEN · ARCH-05 有空闲触发器，检查定时器是否重复唤醒|box_idle_maintenance.go|
|M02|hotfix 退役条件、上游同步、平台 tag/schema/依赖来源锁 · PENDING|IN-FLIGHT · ARCH-08 PT-01 仍需语义后像和撤销负控|release/source-lock.json|
|M03|必要客户端/桥接/配置入口实际接通及发行档位验证 · PENDING|IN-FLIGHT · ARCH-07 生产 tag 与客户端消费按平台闭环|cmd/internal/build_libbox/tag_golden_test.go · tag_golden_test.go|
|V01|账本边界、输入放大、失败注入与测试检出能力 · PENDING|OPEN · FIX-02 现有期限正控通过，普通 Close 反例待修|transport/v2rayxhttp/conn.go|
|V02|跨机制状态交错、资源身份和整系统协调攻击 · PENDING|OPEN · FIX-03 跨代 reset/发布/取消仍需真实交错|transport/trusttunnel/client.go · client_borrow_window_test.go|
|V03|协议互通、性能/内存价值、真机证据与最终全项闭环 · PENDING|OPEN · FIX-07 仅主机定向测试，互通与设备指标待测|transport/masque/client.go · client_ready_test.go|

## 12 月内存回收原账

来源《JiejieBox-内存回收体系闭环完善-执行状态与验收台账》§3，保留原验收目标和主机/设备口径。

|ID|原目标|原记录|本轮处理|
|---|---|---|---|
|BASE-01|最新正式主线、工作树、依赖pin/gitlink/build tags、消费者|PARTIAL|DONE-VERIFIED · pins.md · 版本分层|
|INV-01|全部回收/预防/诊断机制清单|PASS_HOST|OPEN · route/reference.go · 供给盘点|
|LEG-01|L1 cache trim timer→network/router/cache owners|PASS_HOST|OPEN · route/network.go · trim 触发|
|LEG-02|L2 idle pool/connection owner trim outbounds/endpoints/DNS transports/HTTP clients|PASS_HOST|OPEN · common/httpclient/managed_transport.go · active body|
|LEG-03|L3 forced GC/scavenge与no-yield gate|PASS_HOST|OPEN · service/oomkiller/memory_director.go · 实测收益|
|LEG-04|crisis/ReleaseMemory/network reset/post-close|PASS_HOST|OPEN · service/oomkiller/ · crisis 分权|
|DIR-01|MemoryDirector candidate inventory/gate/no-candidate reason|PASS_HOST|OPEN · service/oomkiller/memory_director.go · 候选|
|DIR-02|DNS memory cache trim/restore|PASS_HOST|OPEN · dns/cache_budget.go · 预算|
|DIR-03|Flow retire/shared carrier/copy owner return|PASS_HOST|OPEN · service/oomkiller/memory_director_flow_return.go · 归还|
|DIR-04|MemoryDirector TUN candidate/permit/wiring|PASS_HOST|OPEN · service/oomkiller/memory_director_tun.go · TUN 许可|
|APPLE-01|Go↔Swift PacketFlow memory policy|PARTIAL|OPEN · adapter/packet_flow_memory_control.go · APPLE 待设备|
|TUN-01|sing-tun TUNMemoryDirective/engine/snapshot/receipt|PASS_HOST|IN-FLIGHT · adapter/tun_memory.go · M-12|
|OUT-01|adapter/outbound/reclaim.go deferred expansion reclaim|PASS_HOST|OPEN · adapter/outbound/reclaim.go · deferred|
|OWNER-01|outbound/endpoint/DNS transport/HTTP client owner状态与释放|PASS_HOST|OPEN · route/reference.go · owner census|
|OWNER-02|provider generation、ReferenceManager、resolver/certificate/endpoint引用图|PASS_HOST|OPEN · adapter/outbound/manager.go · 旧代|
|RES-01|ResourceGuard GrowthBudget/permit/ReclaimClaim|PASS_HOST|OPEN · common/resourceguard/growth.go · 许可归还|
|DIAG-01|OOM Recorder、heap dump、PowerReport区分|PASS_HOST|OPEN · daemon/power_report_wiring.go · 采样|
|INT-01|实际消费者与跨仓pin/ABI|PARTIAL|IN-FLIGHT · pins.md · M-01/M-04/M-07|
|DBG-01|§7对抗性与组合Debug|PARTIAL|IN-FLIGHT · adapter/lifecycle.go · 交错|
|PERF-01|回收效果与系统自身开销|PARTIAL|OPEN · service/oomkiller/memory_director.go · 设备指标|
|DOC-01|文档/注释/schema/操作说明|PASS_HOST|OPEN · KNOWLEDGE/modules/memory-reclaim-closed-loop-0169.md · 口径|
|DEVICE-01|最终真实iPhone/iOS NetworkExtension验收|BLOCKED_DEVICE|DEFERRED · adapter/packet_flow_memory_control.go · 真机|

## 启动与生命周期原账

[资源账](../../../../docs/fork/lifecycle-scope-resource-ledger.md) §1/5/6 与 [回归矩阵](../../../../docs/fork/lifecycle-scope-test-matrix.md) 的 P0-L01b 重名，分别处理。

|原号|原目标和状态|当前复核与关联|
|---|---|---|
|1 / P0-L01a|回调获取即登记，已修 53a3f97e8、f2c728d10|DONE-VERIFIED · protocol/tun/inbound.go:2016、2068，回调与引用释放分开。M-09 查重载。|
|P0-L01b / S01|规则引用对称，后续修复|DONE-VERIFIED · 同文件 1979、1998，每次 IncRef 对应一次 DecRef，重复规则集也要配对。|
|2 / 矩阵 P0-L01b|MASQUE 设备启动失败释放，已修 e3349044a|OPEN · protocol/masque/server.go，检查初始化后 listener 失败和 Close 重入。FIX-07。|
|3 / P0-L02|桥接全局索引回收，6019786ae 负控|OPEN · protocol/bridge/backend.go，复验分配失败和重复启动。|
|4|自动重定向 mark 归属，原判不适用|DEFERRED · protocol/tun/inbound.go 与 route/network.go，跨 Box 共享时重开。|
|5|停止的 cache timer，原判误报|OPEN · experimental/cachefile/cache.go:110、165，构造期与运行期 flush 分开查。SPEC 201。|
|6|Listener 构造期绑定，原判误报|DEFERRED · common/listener/listener.go，若 New 新增 bind 重新核验。|
|7|上下文注册，原已覆盖|OPEN · box.go:356、1139，进程级引用另验。MEM-07。|
|8|worker 与 timer 启动后归属，原已覆盖|OPEN · route/reference.go:298–305，验证首轮扫描失败和晚到 worker。FIX-05。|
|P0-L03 / S07|取消、晚登记、重复 Close，已修 ffdbfa334|DONE-VERIFIED · adapter/lifecycle.go:240、278、367，同步 drain 和在途 Start 分开，R6 定向复验。|
|P1-L05|聚合错误逐项筛查，已修 f2ea18240|DONE-VERIFIED · adapter/lifecycle.go:358、414 起，按子错误处理。回归含混合错误及 panic。|

## 其他架构原项

[收敛报告](../../convergence/ARCHITECTURE_CONVERGENCE_2026-10-17.md)、[v016 结案](../../../../docs/fork/v016-final-closure-ledger.md)、[阶段二原键](../../../../docs/fork/phase2-acceptance-reconciliation-20261220.md)。原报告已关闭的项目保留原证据，以下列出复验分面，未重放部分按 OPEN 处理。

|来源|原项|现场与处置|
|---|---|---|
|收敛|D1|一次捕获，200f3b217d3；common/dialer/admission.go，验证同一候选只读一次环境|
|收敛|D2|候选环境和 verdict 同步，200f3b217d3；route/candidate_admission.go，切换中重测|
|收敛|D3|拒绝仅 settled 的放行，200f3b217d3；route/network_environment.go，恢复前拒绝|
|收敛|D4|构造期 dial surface，f40ed4c6d92；common/physicalpath/dryrun.go 与真实拨号分离|
|收敛|D5|packet 入口，ecf8025f3b9；route/route.go，按 UDP 实际入口复查|
|收敛|D6|profile fail-closed，8889cedee33；common/dialer/admission.go，缺快照与未知能力分开|
|收敛|D7|PowerReport 统计，3ff16b8047f；daemon/power_report_wiring.go，区分采样关闭|
|收敛|D8|删除死字段，5999fe1804a；复查原 diff 与后继，避免以字段删除推断收益|
|收敛|D9|DNS 读 snapshot，68c7cf9229a；dns/router.go，核查跨代提交|
|收敛|D10|跨 outbound hop，c4f363fbe56、06fb3ebc46a；common/physicalpath/physicalpath.go，双层 detour|
|收敛|D11|failover 能力，831749d3ae0、06fb3ebc46a；common/physicalpath/status.go，保留未知路径|
|v016|PATH-01|物理顺序，common/physicalpath/physicalpath.go，双菱形反例|
|v016|PATH-02|控制顺序，box.go:1598，控制节点按选择解释|
|v016|WG-01|listen_port，transport/wireguard/listen_port_test.go，重绑守端口|
|v016|WG-02|nil dialer，transport/wireguard/endpoint.go，嵌入式构造错误|
|v016|MTU-01|实际帧开销，protocol/masque/client.go:141，复验 IPv6 和外层尺寸|
|v016|MERGE-01|上游吸收，按行为复核，关联 PT-01|
|v016|DEBUG-04|构建矩阵，cmd/internal/build_libbox/tag_golden_test.go，ABI 需实物|
|阶段二|HIST-01/02、MAP-01|以 173ab6e44f 对账，设备差额保留|
|阶段二|RES-01/R1、RES-02.measure|主机 PASS，iPhone 贡献待验|
|阶段二|FLOW-02/R2、FLOW-03、LIFE-01.readpool、NET-02.tun|owner 回执与读取池，M-01/M-12 需按新 pin 重验|
|阶段二|LIFE-01/R3、NET-01.interface-callback、CFG-01|启动失败、迟到事件、配置恢复，JJB-ARCH-00|
|阶段二|LIFE-01/R4、PLAT-01|libbox 订阅与跨桥归还，客户端设备待验|
|阶段二|DEP-01.consumer-chain、CI-01、ORG-01|原候选通过，当前核 pins.md，独立留存历史回执|
