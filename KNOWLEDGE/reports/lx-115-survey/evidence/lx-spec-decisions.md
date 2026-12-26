# LX 1.15 SPEC 行为及架构判断

本表以 [SPEC 全目录](spec-register.md) 为全集，按目录全名保留重复编号。对每个可研究目录给出问题/性质、判断及正文专题。问题摘要依据原 SPEC/HISTORY、此前差分和本轮同路径/后继核对；设计提案和已实现状态分开。判为待验证的项目需在冻结源上补齐行为证据，不能据本表直接宣布迁移完成。历史目录的同号不代表同一任务。敏感主题略。

|SPEC 原目录|LX 终态|触及/含代码|最后事件|性质|设计问题及变化|处理结论 / 重开边界|正文 §5|
|---|---|---|---|---|---|---|---|
|[001-FORK_BOOTSTRAP](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/001-FORK_BOOTSTRAP/SPEC.md)|C|4 / 0|615e3bc43|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|同步议题纳入原 U 账。具体标签和 ABI 据消费者验收|T16|
|[002-XHTTP_CLIENT_TRANSPORT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/002-XHTTP_CLIENT_TRANSPORT/SPEC.md)|C|19 / 2|ba2897d8d|新能力与修复|分叉时新增传输。JJB 已有本地演进，以 close、上传额度和池的行为跟进。|吸收行为差额，见 C11|T10|
|[003-AWG2_CLIENT_ENDPOINT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/003-AWG2_CLIENT_ENDPOINT/SPEC.md)|C|15 / 0|91c4a706a|新能力与修复|旧端点移植来源。后端已从旧库过渡。|保留 JJB 设备 owner，迁移用兼容层|T06|
|[004-BUILD_CI_RELEASE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/004-BUILD_CI_RELEASE/SPEC.md)|C|50 / 3|9ab698d23|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|同步议题纳入原 U 账。具体标签和 ABI 据消费者验收|T16|
|005（主题略）|C|8 / 0|129d0133b|略|略|敏感主题或排除功能，跳过|—|
|[006-LINUX_MUSL_STATIC_ROUTER_BUILDS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/006-LINUX_MUSL_STATIC_ROUTER_BUILDS/SPEC.md)|C|4 / 0|615e3bc43|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|同步议题纳入原 U 账。具体标签和 ABI 据消费者验收|T16|
|007（主题略）|C|9 / 1|a94e84990|略|略|敏感主题或排除功能，跳过|—|
|008（主题略）|C|10 / 2|2a0926a94|略|略|敏感主题或排除功能，跳过|—|
|009（主题略）|C|10 / 0|129d0133b|略|略|敏感主题或排除功能，跳过|—|
|[010-WG_ENDPOINT_GRO_SPLIT_BRAIN](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md)|D|7 / 0|a94e84990|正确性|多接收路径应使用一致的归还和队列语义，旧后端补丁随换库退役审查。|按新 pin 验收，不叠旧补丁|T06|
|[011-XHTTP_STREAM_ONE_DOWNLINK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/011-XHTTP_STREAM_ONE_DOWNLINK/SPEC.md)|C|6 / 0|ba2897d8d|正确性|一个 stream-one 下行交付入口，关注首读与关停同步。|并入迟到 reader 生命周期|T10|
|[012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS/SPEC.md)|C|5 / 0|615e3bc43|生命周期|单向终态后遗留流耗尽资源。|局部改造，保持仍有存活方向的流|T08|
|013（主题略）|C|4 / 0|615e3bc43|略|略|敏感主题或排除功能，跳过|—|
|[014-CLASH_API_TO_COMMANDCLIENT_MIGRATION](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md)|C|6 / 0|615e3bc43|架构迁移|从 Clash 管理入口过渡到 CommandClient/RPC，减少两套观测状态。|保留 JJB 现有 libbox。消费者兼容映射|T14|
|[015-COMMAND_PROTOCOL_RPC_EXTENSIONS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md)|C|17 / 4|615e3bc43|架构迁移|从 Clash 管理入口过渡到 CommandClient/RPC，减少两套观测状态。|保留 JJB 现有 libbox。消费者兼容映射|T14|
|[016-CONNECTIONS_MAP_MUTEX](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/016-CONNECTIONS_MAP_MUTEX/SPEC.md)|C|6 / 1|773d96778|并发正确性|连接汇总状态由同一执行者更新，避免并发无同步的批次。|先核冻结 accumulator 和客户端消费者|T14|
|[017-CONNECTION_DETOUR_CHAIN](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/017-CONNECTION_DETOUR_CHAIN/SPEC.md)|C|5 / 0|615e3bc43|架构/观测|上游路径展示只提供部分信息，LX 增加完整 detour 展示。|保留 PhysicalPath/ControlPath 双语义|T03|
|[018-DNS_QUERY_STREAM](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/018-DNS_QUERY_STREAM/SPEC.md)|C|8 / 0|13bfe66ff|正确性|DNS 使用流承载时区分单次查询和底层连接寿命。|归 M-03 共享连接、关闭验证|T05|
|[019-URLTEST](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/019-URLTEST/SPEC.md)|I|78 / 17|41e9c7cc0|架构/性能|候选选择、探测并发和业务流活动分开。|保留 JJB 测量合并。只借鉴有益行为|T04|
|019-URLTEST_MODE_STICKY|已迁移/消失|13 / 2|82c4194a0|架构/性能|候选选择、探测并发和业务流活动分开。|历史目录。保留 JJB 测量合并。只借鉴有益行为；仅有目录消失证据时保持后继未核|T04|
|[020-MULTI_WG_IDLE_BUFFER_HEAT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)|D|59 / 26|3adc95969|资源/架构|多设备无业务时仍占内存，idle 执行从独立扫描变成引用图的一部分。|组合现有引用和 owner 验证|T02|
|[021-MASQUE_CONNECT_IP_OUTBOUND](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md)|D|29 / 10|41e9c7cc0|架构迁移|旧 MASQUE outbound 演进至上游 endpoint。|按 110 后继，保留本地数据面消费|T09|
|[022-LX_DEEP_AUDIT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/022-LX_DEEP_AUDIT/SPEC.md)|C|4 / 0|615e3bc43|维护|全线审计作为发现问题入口。|保留索引，按实际修复事件收口|T16|
|[023-MUSL_TOOLCHAIN_MIRROR](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/023-MUSL_TOOLCHAIN_MIRROR/SPEC.md)|C|4 / 0|615e3bc43|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|同步议题纳入原 U 账。具体标签和 ABI 据消费者验收|T16|
|[024-RUNTIME_LOOP_GUARD](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/024-RUNTIME_LOOP_GUARD/SPEC.md)|W|5 / 0|615e3bc43|正确性|运行时路径递归需要明确终止，现有路径判定与真实流分层。|核 JJB 路径诊断，不引入第二套图；SPEC 明确延期/未实现，不计生产修复|T03|
|[025-AWG_TRANSPORT_PADDING_OVERRUN](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md)|C|8 / 0|129d0133b|正确性|旧传输尺寸与兼容性跟进。细节略。|按冻结 pin 做现有互通回归|T06|
|[026-AWG_MAGIC_VS_RESERVED_CLEAR](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md)|C|20 / 7|41e9c7cc0|正确性|旧传输尺寸与兼容性跟进。细节略。|按冻结 pin 做现有互通回归|T06|
|[027-UTLS_OVER_QUIC](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/027-UTLS_OVER_QUIC/SPEC.md)|C|4 / 0|615e3bc43|兼容及资源|兼容与握手完成后的资源归还需用实际消费版本核验。敏感实现略。|沿 LXPORT-04 分别核兼容与存活引用|T15|
|[028-NESTED_TUNNEL_UDP_FRAGMENT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md)|C|17 / 2|a94e84990|新能力|特定承载需求，现有同等消费者证据不足。|另议，先证消费|T09|
|[029-ENDPOINT_DETOUR_START_ORDER](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/029-ENDPOINT_DETOUR_START_ORDER/SPEC.md)|C|6 / 0|39d527ecb|生命周期|构造阶段解析 provider 过早，取决于声明顺序。|保留阶段化依赖图，做顺序独立验证|T01|
|[030-FAST_BOX_SHUTDOWN](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md)|C|24 / 4|6b8811706|生命周期|停止时 worker 与端点建连互相等待。|保留 Scope 逆序释放与 watchdog，核后台取消|T01|
|031（主题略）|C|6 / 0|a94e84990|略|略|敏感主题或排除功能，跳过|—|
|032（主题略）|D|12 / 0|808eaafd3|略|略|敏感主题或排除功能，跳过|—|
|[033-DNS_GROUP_SERVER](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/033-DNS_GROUP_SERVER/SPEC.md)|C|7 / 2|1373463ab|架构|增加组查询能力，查询策略应独立于传输 owner。|保留 JJB 分层，按实际配置需求适配|T05|
|[035-DNS_GROUP_OBSERVABILITY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/035-DNS_GROUP_OBSERVABILITY/SPEC.md)|C|6 / 1|615e3bc43|观测|请求级 trace 记录候选与结果，不让观测拥有连接。|比较 DNS 事件与跨实例订阅|T05|
|[037-RUNNING_CONFIG_RPC](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/037-RUNNING_CONFIG_RPC/SPEC.md)|C|7 / 2|615e3bc43|维护|运行配置通过管理入口读取。|保留配置事务与投影|T14|
|[038-GOMOBILE_STRING_RETURN_FRAME_KILL](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.md)|C|5 / 0|615e3bc43|正确性|移动类型桥接和结果寿命问题，需实际绑定验证。|冻结客户端 ABI 未全证，单列|T14|
|[039-REPORT_ARCHIVE_ROTATION](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/039-REPORT_ARCHIVE_ROTATION/SPEC.md)|C|11 / 0|13bfe66ff|资源|本地诊断档案随运行增长。|借鉴有界归档，不能抑制压力执行|T13|
|[040-SINGTUN_ACCEPTLOOP_SELFHEAL](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md)|D|9 / 1|615e3bc43|生命周期|accept loop 异常后恢复边界。|按 Go 栈与 M-12 当前 backend 验证|T07|
|[041-WG_HANDSHAKE_GIVEUP_REBIND](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md)|D|24 / 4|41e9c7cc0|生命周期|设备会话恢复与失败退出。|保留 JJB rebind generation|T06|
|[042-XHTTP_STREAM_GRPC_CONTENT_TYPE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/042-XHTTP_STREAM_GRPC_CONTENT_TYPE/SPEC.md)|C|6 / 0|ba2897d8d|兼容|旧 HTTP 流模式与请求边界兼容要求。|按旧配置/客户端用例核销，不推断移植|T10|
|[043-XHTTP_STREAM_ONE_PATH_PREFIX](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/043-XHTTP_STREAM_ONE_PATH_PREFIX/SPEC.md)|D|4 / 0|615e3bc43|兼容|旧 HTTP 流模式与请求边界兼容要求。|按旧配置/客户端用例核销，不推断移植|T10|
|[044-ANDROID_AAR_GO124_QUIC_DEAD](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.md)|D|4 / 0|615e3bc43|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|同步议题纳入原 U 账。具体标签和 ABI 据消费者验收|T16|
|045（主题略）|C|10 / 3|615e3bc43|略|略|敏感主题或排除功能，跳过|—|
|[046-DNS_HIJACK_PACKET_LOOP_STALL](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.md)|D|12 / 2|b14259cca|生命周期|接收循环不能被单次查询卡住。|M-03 结合实际读写 owner 验证|T05|
|[047-EARLY_RPC_NIL_ROUTER_CRASH](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md)|C|9 / 1|1e104e6ca|生命周期|启动前 RPC 与未建立的路由状态竞争。|保留 daemon 就绪门和本次实例身份|T14|
|[048-GVISOR_HANDSHAKE_NIL_CRASH](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.md)|C|7 / 0|615e3bc43|正确性|旧 gVisor 握手故障。|后端退出。核 Go 栈相同行为风险|T07|
|[049-GO_TOOLCHAIN_PIN_FILE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.md)|C|13 / 2|2f20e1d79|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|同步议题纳入原 U 账。具体标签和 ABI 据消费者验收|T16|
|[050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md)|D|10 / 2|b4e52a2df|生命周期|探测超出实例寿命会保留旧出站及配置。|保留 JJB 探测上下文、共享测量。R6 delay 正控|T04|
|[051-UPSTREAM_MERGES](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/051-UPSTREAM_MERGES/SPEC.md)|O|38 / 8|41e9c7cc0|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|同步议题纳入原 U 账。具体标签和 ABI 据消费者验收|T16|
|051-UPSTREAM_MERGE_235|已迁移/消失|2 / 1|82c4194a0|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|历史目录。同步议题纳入原 U 账。具体标签和 ABI 据消费者验收；仅有目录消失证据时保持后继未核|T16|
|[052-NETSTACK_CONNECT_DEADLINE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/052-NETSTACK_CONNECT_DEADLINE/SPEC.md)|C|13 / 1|39d527ecb|生命周期|连接等待边界影响启动与关停。|验证既有 ctx/deadline 与 Go 栈|T06|
|053（主题略）|I|15 / 3|c561f295e|略|略|敏感主题或排除功能，跳过|—|
|054-URLTEST_PENALTY_FAILOVER|已迁移/消失|12 / 4|82c4194a0|架构/性能|旧策略拆合、探测跳过和降级判据，旧目录不能只按编号合并。|历史目录。归 019/187。旧目录是否迁移需核后继；仅有目录消失证据时保持后继未核|T04|
|[055-LXD_DAEMON_SKELETON](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/055-LXD_DAEMON_SKELETON/SPEC.md)|C|4 / 0|615e3bc43|新能力|独立 daemon 进程入口。|JJB 已有 daemon。吸收共享生命周期，产品接口另议|T14|
|[056-LXD_APPLY_ROLLBACK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/056-LXD_APPLY_ROLLBACK/SPEC.md)|C|6 / 0|35d4cfea1|架构/正确性|坏配置不能导致宿主丢失 last-good。配置原子应用需保留结果。|保留 ConfigTx 与恢复，评估外部依赖一致性|T01|
|[057-LXD_MTLS_SERVICE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/057-LXD_MTLS_SERVICE/SPEC.md)|D|28 / 6|820886c7f|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|[058-GET_URL_VIA_OUTBOUND](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/058-GET_URL_VIA_OUTBOUND/SPEC.md)|D|20 / 6|e6a55c597|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|[059-XHTTP_XMUX](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/059-XHTTP_XMUX/SPEC.md)|D|6 / 2|414689842|并发正确性|同一共享客户端槽位须在交付时预占，退役和配置上限联动。|明确修复，前轮已有反例；前轮行为反例见 probes.md|T10|
|060（主题略）|C|30 / 7|405afab8d|略|略|敏感主题或排除功能，跳过|—|
|[061-XHTTP_DIAL_DOWNLOAD_DEADLOCK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.md)|D|6 / 0|ba2897d8d|生命周期|拨号等待与下载交付不能形成互等。|局部重构，验首读、取消和普通关停|T10|
|[062-MASQUE_CONFIG_SCHEMA](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/062-MASQUE_CONFIG_SCHEMA/SPEC.md)|C|18 / 4|41e9c7cc0|兼容|旧 MASQUE 配置转到 endpoint schema。|迁移层保留 JJB 客户端旧值|T09|
|062-MASQUE_CONFIG_SCHEMA_MIGRATION|已迁移/消失|2 / 1|82c4194a0|兼容|旧 MASQUE 配置转到 endpoint schema。|历史目录。迁移层保留 JJB 客户端旧值；仅有目录消失证据时保持后继未核|T09|
|[063-LXD_RESOURCE_STORE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/063-LXD_RESOURCE_STORE/SPEC.md)|C|15 / 4|1a1a78344|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|[064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md)|D|8 / 2|615e3bc43|正确性|切组选项的既有连接中断语义。LX 文档明确补丁随官方修复退场。|官方后继03335338a，保留 JJB 两轴 generation 并复验；前轮已核退场线索|T03|
|[065-LXD_OBSERVABILITY_PLANE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/065-LXD_OBSERVABILITY_PLANE/SPEC.md)|C|8 / 3|41e9c7cc0|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|066（主题略）|D|6 / 2|75218977a|略|略|敏感主题或排除功能，跳过|—|
|[067-LXD_BUILD_TAG_SPLIT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/067-LXD_BUILD_TAG_SPLIT/SPEC.md)|C|6 / 0|615e3bc43|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|同步议题纳入原 U 账。具体标签和 ABI 据消费者验收|T16|
|[068-LXD_HOST_TELEMETRY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/068-LXD_HOST_TELEMETRY/SPEC.md)|D|8 / 0|76c5fc82a|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|[069-WG_V6_BIND_FAIL_KILLS_V4](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/069-WG_V6_BIND_FAIL_KILLS_V4/SPEC.md)|D|7 / 0|2f9294d22|正确性|设备不同地址族应独立处理暂不可用状态。|对照网络能力 admission，按 pin 验收|T06|
|[070-WG_START_CLOSE_RACE_CRASH](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/070-WG_START_CLOSE_RACE_CRASH/SPEC.md)|C|9 / 1|de8ae73cd|生命周期|设备 Start/Close、暂停与 detour 的锁/取消交互。070/071 已被072统筹。|核同一 owner 的并发时序。保留 rebind lease|T06|
|[071-WG_BIND_DIAL_PAUSE_DEADLOCK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.md)|C|11 / 1|de8ae73cd|生命周期|设备 Start/Close、暂停与 detour 的锁/取消交互。070/071 已被072统筹。|核同一 owner 的并发时序。保留 rebind lease|T06|
|[072-WG_DETOUR_LIFECYCLE_FREEZE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md)|D|11 / 0|4a1c70266|生命周期|设备 Start/Close、暂停与 detour 的锁/取消交互。070/071 已被072统筹。|核同一 owner 的并发时序。保留 rebind lease|T06|
|[073-CHAIN](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/073-CHAIN/SPEC.md)|D|22 / 3|4d3ca8c26|架构/维护|链式逻辑及历史调整。控制选择与真实承载路径应独立。|保留 PhysicalPath，不直接搬旧配置|T03|
|073-CHAIN_OUTBOUND|已迁移/消失|6 / 3|82c4194a0|架构/维护|链式逻辑及历史调整。控制选择与真实承载路径应独立。|历史目录。保留 PhysicalPath，不直接搬旧配置；仅有目录消失证据时保持后继未核|T03|
|[074-MASQUE_VHTTP_AUTO](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/074-MASQUE_VHTTP_AUTO/SPEC.md)|D|14 / 5|41e9c7cc0|架构|H2/H3 能力选择引入共享连接和错误归因。|保持 JJB 严格失败与连接代次|T09|
|075-CHAIN_POSITION_TOGGLE|已迁移/消失|5 / 3|82c4194a0|架构/维护|链式逻辑及历史调整。控制选择与真实承载路径应独立。|历史目录。保留 PhysicalPath，不直接搬旧配置；仅有目录消失证据时保持后继未核|T03|
|[076-XHTTP_XMUX_BREAKER](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/076-XHTTP_XMUX_BREAKER/SPEC.md)|D|6 / 2|47121357e|正确性/资源|反复新建失败应退避且满池行为有界。|保留已有空池退避，满池扩建另验|T10|
|[077-XHTTP_DIAL_CTX_CONTRACT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md)|D|6 / 0|ba2897d8d|生命周期|拨号 ctx 与返回连接生命周期的契约，避免取消已交付业务。|结合 late reader 与 first-use 传递语义|T10|
|078（主题略）|D|8 / 1|f23a02ce6|略|略|敏感主题或排除功能，跳过|—|
|079（主题略）|D|11 / 3|f23a02ce6|略|略|敏感主题或排除功能，跳过|—|
|080（主题略）|D|8 / 0|129d0133b|略|略|敏感主题或排除功能，跳过|—|
|081（主题略）|C|5 / 0|a94e84990|略|略|敏感主题或排除功能，跳过|—|
|[082-H2_STREAM_ERROR_TYPE_LEAK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.md)|D|6 / 1|615e3bc43|正确性|读端终态和共享传输错误错误映射导致循环。|先核终态类型与 cleanup，兼顾 gRPC lite|T10|
|083（主题略）|D|8 / 1|615e3bc43|略|略|敏感主题或排除功能，跳过|—|
|083（主题略）|已迁移/消失|2 / 1|82c4194a0|略|略|敏感主题或排除功能，跳过|—|
|[084-INTERRUPT_GROUP_ABBA_DEADLOCK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md)|D|9 / 3|615e3bc43|并发修复|选择器中断调用需解除回调互锁，LX 文档明确补丁移除。|上游后继与 JJB Group 独立行为复验；前轮已核退场线索|T03|
|[085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.md)|C|11 / 0|615e3bc43|兼容|UDP relay 地址声明应匹配实际绑定。|归原审计458与现有 SOCKS 入口|T09|
|[086-UTLS_FORK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/086-UTLS_FORK/SPEC.md)|O|11 / 1|615e3bc43|兼容及资源|兼容与握手完成后的资源归还需用实际消费版本核验。敏感实现略。|沿 LXPORT-04 分别核兼容与存活引用|T15|
|086-UTLS_FORK_FIREFOX148|已迁移/消失|2 / 1|82c4194a0|兼容及资源|兼容与握手完成后的资源归还需用实际消费版本核验。敏感实现略。|历史目录。沿 LXPORT-04 分别核兼容与存活引用；仅有目录消失证据时保持后继未核|T15|
|087-UTLS_SAFARI_26_3|已迁移/消失|2 / 1|82c4194a0|兼容及资源|兼容与握手完成后的资源归还需用实际消费版本核验。敏感实现略。|历史目录。沿 LXPORT-04 分别核兼容与存活引用；仅有目录消失证据时保持后继未核|T15|
|088（主题略）|D|8 / 1|615e3bc43|略|略|敏感主题或排除功能，跳过|—|
|089（主题略）|已迁移/消失|2 / 1|82c4194a0|略|略|敏感主题或排除功能，跳过|—|
|090（主题略）|C|5 / 0|615e3bc43|略|略|敏感主题或排除功能，跳过|—|
|[091-CONFIG_VALIDATION_TUIC_MASQUE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.md)|C|6 / 0|615e3bc43|兼容|配置验证应区分结构错误与能力告警。|沿 JJB 启动分层验证|T09|
|[092-INIT_ERROR_NAMES_TAG](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/092-INIT_ERROR_NAMES_TAG/SPEC.md)|C|5 / 0|615e3bc43|观测|初始化失败应关联具体对象身份。|保留 Scope 命名与聚合错误|T01|
|093（主题略）|D|5 / 0|615e3bc43|略|略|敏感主题或排除功能，跳过|—|
|[094-XHTTP_LOCAL_CLOSE_NOT_FAILURE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md)|D|10 / 5|7e7b9f9d6|正确性|本地主动关闭应保持本地原因，不应误计共享池远端失败。|保留本地 failure 分类并验退避|T10|
|095-UPSTREAM_SYNC_1_14_1_PLUS_34|已迁移/消失|2 / 1|82c4194a0|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|历史目录。同步议题纳入原 U 账。具体标签和 ABI 据消费者验收；仅有目录消失证据时保持后继未核|T16|
|[096-NAIVE_ENGINE_POOL](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/096-NAIVE_ENGINE_POOL/SPEC.md)|W|6 / 2|615e3bc43|设计提案|SPEC 状态 W，LX 冻结 naive/outbound.go 与官方一致，池化尚无落地证据。|保留 JJB engineHolder/EngineLease，原生资源收益需实物；W，冻结路径同官方|T06|
|[097-LAZY_WG_DEVICE_BUILD](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/097-LAZY_WG_DEVICE_BUILD/SPEC.md)|D|22 / 6|87186eb8d|资源/架构|未使用节点的重型设备可延迟，建立中与已建立应共同算预算。|组合现有 owner/许可，保护提前就绪端点|T06|
|[098-LX_ROOT_CONFIG_BLOCK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/098-LX_ROOT_CONFIG_BLOCK/SPEC.md)|D|23 / 9|b52164283|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|同步议题纳入原 U 账。具体标签和 ABI 据消费者验收|T16|
|[099-GETURL_NAIVE_NIL_REMOTEADDR_PANIC](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/099-GETURL_NAIVE_NIL_REMOTEADDR_PANIC/SPEC.md)|D|6 / 1|615e3bc43|正确性|net.Conn 地址可能为空，观测层应容纳。|核工具和诊断消费，不改 engine 生命周期|T06|
|[100-LXD_ROOT_OWNED_BINARY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/100-LXD_ROOT_OWNED_BINARY/SPEC.md)|D|14 / 4|820886c7f|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|[101-WG_HANDSHAKE_GSO_RETRY_LOG_NOISE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/101-WG_HANDSHAKE_GSO_RETRY_LOG_NOISE/SPEC.md)|D/I（原 SPEC 两部分；旧后端退出）|12 / 2|39d527ecb|维护|旧后端重复日志补丁已随1.15后端退出。|旧项退休，保留当前诊断语义；前轮已核退场线索|T06|
|102-UPSTREAM_SYNC_1_14_2|已迁移/消失|4 / 2|82c4194a0|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|历史目录。同步议题纳入原 U 账。具体标签和 ABI 据消费者验收；仅有目录消失证据时保持后继未核|T16|
|[103-LXD_WINDOWS_SERVICE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/103-LXD_WINDOWS_SERVICE/SPEC.md)|D|9 / 1|3fd4cce2a|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|[104-XHTTP_HTTP_VERSION_PARITY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/104-XHTTP_HTTP_VERSION_PARITY/SPEC.md)|D|9 / 1|ba2897d8d|兼容|HTTP 版本之间配置与路径语义一致。|用实际 H1/H2/H3 消费核兼容|T10|
|[105-VISION_OVER_VLESS_ENCRYPTION](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/105-VISION_OVER_VLESS_ENCRYPTION/SPEC.md)|D|6 / 1|615e3bc43|兼容|既有能力互通参考，敏感实现略。|LXPORT-04 仅核已支持兼容|T15|
|[106-WG_ENDPOINT_TOGGLE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/106-WG_ENDPOINT_TOGGLE/SPEC.md)|D|20 / 7|dbbe83e9d|资源/架构|端点切换与空闲释放必须处理正在使用的对象。|保留 owner 局部撤权|T06|
|[107-MASQUE_UPSTREAM_1_15_COMPARISON](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md)|C|4 / 0|615e3bc43|架构/生命周期|比较原 MASQUE 与上游 HTTP transport，先修非预期等待，迁至 endpoint。|按原 U 账同步公共契约，保持自有 CONNECT-IP|T09|
|[108-MASQUE_UNBOUNDED_WAITS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/108-MASQUE_UNBOUNDED_WAITS/SPEC.md)|D|11 / 2|615e3bc43|架构/生命周期|比较原 MASQUE 与上游 HTTP transport，先修非预期等待，迁至 endpoint。|按原 U 账同步公共契约，保持自有 CONNECT-IP|T09|
|109-UPSTREAM_SYNC_1_14_2_PLUS_15|已迁移/消失|4 / 2|82c4194a0|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|历史目录。同步议题纳入原 U 账。具体标签和 ABI 据消费者验收；仅有目录消失证据时保持后继未核|T16|
|[110-MASQUE_ON_UPSTREAM_TRANSPORT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md)|I|88 / 16|740a69aa5|架构/生命周期|比较原 MASQUE 与上游 HTTP transport，先修非预期等待，迁至 endpoint。|按原 U 账同步公共契约，保持自有 CONNECT-IP|T09|
|[111-TAILSCALE_CONTROL_NOISE_443](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/111-TAILSCALE_CONTROL_NOISE_443/SPEC.md)|C|7 / 0|00b6dc587|观测|区分后台控制/会话状态与用户业务。|保留 JJB PowerReport 和连接身份|T06|
|[112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM/SPEC.md)|D|6 / 0|00b6dc587|资源/正确性|数据面缓冲与接口恢复导致额外资源持有。|沿 Tailscale 当前 pin 核计量、Close、重绑|T06|
|[113-TAILSCALE_ALWAYS_DERP_REBIND_LEAK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/113-TAILSCALE_ALWAYS_DERP_REBIND_LEAK/SPEC.md)|W|9 / 1|00b6dc587|资源/正确性|数据面缓冲与接口恢复导致额外资源持有。|沿 Tailscale 当前 pin 核计量、Close、重绑；SPEC 明确延期/未实现，不计生产修复|T06|
|[114-WG_PEER_STATUS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/114-WG_PEER_STATUS/SPEC.md)|D|19 / 6|13bfe66ff|观测|区分后台控制/会话状态与用户业务。|保留 JJB PowerReport 和连接身份|T06|
|[115-TAILSCALE_PEER_PATH_STATUS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/115-TAILSCALE_PEER_PATH_STATUS/SPEC.md)|D|16 / 4|f7f5f3666|观测|区分后台控制/会话状态与用户业务。|保留 JJB PowerReport 和连接身份|T06|
|116-URLTEST_FAILOVER_MODE|已迁移/消失|6 / 2|82c4194a0|架构/性能|旧策略拆合、探测跳过和降级判据，旧目录不能只按编号合并。|历史目录。归 019/187。旧目录是否迁移需核后继；仅有目录消失证据时保持后继未核|T04|
|117-UPSTREAM_SYNC_SCOPED_LIFECYCLE|已迁移/消失|4 / 2|82c4194a0|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|历史目录。同步议题纳入原 U 账。具体标签和 ABI 据消费者验收；仅有目录消失证据时保持后继未核|T16|
|118-UTLS_CHROME_155|已迁移/消失|4 / 2|82c4194a0|兼容及资源|兼容与握手完成后的资源归还需用实际消费版本核验。敏感实现略。|历史目录。沿 LXPORT-04 分别核兼容与存活引用；仅有目录消失证据时保持后继未核|T15|
|[119-XHTTP_PATH_QUERY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/119-XHTTP_PATH_QUERY/SPEC.md)|D|6 / 1|615e3bc43|兼容|HTTP 版本之间配置与路径语义一致。|用实际 H1/H2/H3 消费核兼容|T10|
|[120-MTU_ALIGN](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/120-MTU_ALIGN/SPEC.md)|D|32 / 4|840f8443c|几何/兼容|路径宽度、内层有效料和流边界不能混算。|按 C13 区分需求和数据面|T09|
|120-PATH_MTU_ALIGN|已迁移/消失|7 / 4|82c4194a0|几何/兼容|路径宽度、内层有效料和流边界不能混算。|历史目录。按 C13 区分需求和数据面；仅有目录消失证据时保持后继未核|T09|
|[121-MASQUE_AUTO_MEMORY_TTL](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/121-MASQUE_AUTO_MEMORY_TTL/SPEC.md)|D|9 / 2|615e3bc43|资源|H3/H2 候选状态有生命周期，回收后需重新测。|保留 JJB session/失败代次|T09|
|122-UTLS_RELEASE_HANDSHAKE_STATE|已迁移/消失|4 / 2|82c4194a0|兼容及资源|兼容与握手完成后的资源归还需用实际消费版本核验。敏感实现略。|历史目录。沿 LXPORT-04 分别核兼容与存活引用；仅有目录消失证据时保持后继未核|T15|
|123-UTLS_RANDOMIZED_CONSISTENT|已迁移/消失|4 / 2|82c4194a0|兼容及资源|兼容与握手完成后的资源归还需用实际消费版本核验。敏感实现略。|历史目录。沿 LXPORT-04 分别核兼容与存活引用；仅有目录消失证据时保持后继未核|T15|
|[124-LXD_DEFAULT_EXEC_DIR_CREATE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/124-LXD_DEFAULT_EXEC_DIR_CREATE/SPEC.md)|D|6 / 1|615e3bc43|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|125-URLTEST_TICK_SKIP|已迁移/消失|6 / 3|82c4194a0|架构/性能|旧策略拆合、探测跳过和降级判据，旧目录不能只按编号合并。|历史目录。归 019/187。旧目录是否迁移需核后继；仅有目录消失证据时保持后继未核|T04|
|126-URLTEST_FAILOVER_DEGRADATION|已迁移/消失|6 / 2|82c4194a0|架构/性能|旧策略拆合、探测跳过和降级判据，旧目录不能只按编号合并。|历史目录。归 019/187。旧目录是否迁移需核后继；仅有目录消失证据时保持后继未核|T04|
|[127-LXD_INFO_PLATFORM](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/127-LXD_INFO_PLATFORM/SPEC.md)|D|8 / 3|615e3bc43|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|[128-LXD_COMMANDS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/128-LXD_COMMANDS/SPEC.md)|D|12 / 3|59006682a|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|[129-LXD_UPDATE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/129-LXD_UPDATE/SPEC.md)|D|34 / 7|77f5cb80e|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|[130-WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/130-WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC/SPEC.md)|D|12 / 4|615e3bc43|平台正确性|Windows 通知的线程与回调生命周期。|按 Windows 消费方验证，不以主机其他平台代替|T14|
|131-MASQUE_DROP_LEGACY_NETWORK|已迁移/消失|2 / 1|82c4194a0|维护|旧 MASQUE 配置清理。|历史目录。与 062/110 对照兼容层；仅有目录消失证据时保持后继未核|T09|
|[132-LXD_SELFCHECK_SERVICE_PLATFORMS_ONLY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/132-LXD_SELFCHECK_SERVICE_PLATFORMS_ONLY/SPEC.md)|D|6 / 1|615e3bc43|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|[133-TRUSTTUNNEL_OUTBOUND](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/133-TRUSTTUNNEL_OUTBOUND/SPEC.md)|D|29 / 3|770fcc164|新能力与修复|旧移植来源，建立与复用分离，取消首个等待者不能摧毁其他消费者。|组合本地槽位与共享连接代次|T11|
|[134-TRUSTTUNNEL_INBOUND](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/134-TRUSTTUNNEL_INBOUND/SPEC.md)|D|17 / 3|9e5aa186e|资源/正确性|UDP 服务端关联和队列有界。|已有本地三类上限，核独立取消和归还|T11|
|[135-LXD_HOOKS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/135-LXD_HOOKS/SPEC.md)|D|20 / 1|c847492f7|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|[136-REFERENCE_MANAGER_START_MUX_LOCK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.md)|D|12 / 3|615e3bc43|生命周期|首次引用更新被 mux 锁阻塞。|保留同步保护判断，移动已证实的外部等待|T01|
|[137-MASQUE_DRAINH3_LEAK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/137-MASQUE_DRAINH3_LEAK/SPEC.md)|D|7 / 1|615e3bc43|生命周期|旧传输排空与关闭中断覆盖不全。|并入共享 H3 与 CONNECT 关闭行为|T09|
|138-URLTEST_RR_SKIP_DEAD_SLOT|已迁移/消失|37 / 5|82c4194a0|架构/性能|旧策略拆合、探测跳过和降级判据，旧目录不能只按编号合并。|历史目录。归 019/187。旧目录是否迁移需核后继；仅有目录消失证据时保持后继未核|T04|
|[139-CONNECTION_TEST](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/139-CONNECTION_TEST/SPEC.md)|D|67 / 18|a2f003a40|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|140-UPSTREAM_SYNC_1_14_4|已迁移/消失|7 / 3|82c4194a0|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|历史目录。同步议题纳入原 U 账。具体标签和 ABI 据消费者验收；仅有目录消失证据时保持后继未核|T16|
|[141-XHTTP_PACKET_UP_PIPELINE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/141-XHTTP_PACKET_UP_PIPELINE/SPEC.md)|D|23 / 10|69ab2160a|资源/正确性|上传 pipeline、下载 reader、末次归还的状态边界。|定向失败已证，安排动作；前轮行为反例见 probes.md|T10|
|[142-XHTTP_CLIENT_AUDIT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/142-XHTTP_CLIENT_AUDIT/SPEC.md)|D|9 / 4|615e3bc43|维护|已知传输审计缺口按具体后继整理。|归 059/076/141|T10|
|[143-DNS_GROUP_HOSTS_OVERLAY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/143-DNS_GROUP_HOSTS_OVERLAY/SPEC.md)|D|6 / 1|615e3bc43|兼容|组查询叠加本地 hosts 处理。|配置和 DNS 规则消费核对|T05|
|144-MTU_ALIGN_STREAM_BOUNDARY|已迁移/消失|7 / 4|82c4194a0|几何/兼容|路径宽度、内层有效料和流边界不能混算。|历史目录。按 C13 区分需求和数据面；仅有目录消失证据时保持后继未核|T09|
|145-WG_PEER_SESSION_STATUS|已迁移/消失|4 / 2|82c4194a0|观测|旧端点状态展示目录。|历史目录。以现有 114 及设备身份可观察性复验；仅有目录消失证据时保持后继未核|T06|
|[146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.md)|D|8 / 1|615e3bc43|生命周期|旧传输排空与关闭中断覆盖不全。|并入共享 H3 与 CONNECT 关闭行为|T09|
|[147-CACHEFILE_RELEASE_TAKEOVER](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/147-CACHEFILE_RELEASE_TAKEOVER/SPEC.md)|D|16 / 4|7f0184d2e|生命周期|缓存释放与同一文件后继接管。|保留 cache owner，归 201 的永久失效|T13|
|[148-OOM_KILLER_RUNTIME_MEMORY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/148-OOM_KILLER_RUNTIME_MEMORY/SPEC.md)|D|14 / 5|5d9a9b595|资源/架构|Go runtime 与整个宿主 RSS 尺度不同，回收决策需知道口径。|组合 JJB Director、宿主观测与 owner 字节账|T13|
|[149-TAILSCALE_LOGIN_TOGGLE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.md)|D|12 / 2|7845a64a4|生命周期|登录状态变化与设备资源寿命。|按已有端点生命周期复验，敏感材料略|T06|
|[150-QUIC_DETOUR_OVERSIZE_DATAGRAM](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md)|D|24 / 3|b52164283|几何/正确性|数据报的真实承载限制与流式传递区分。|保留 JJB MTU 三层与数据报所有权|T09|
|151（主题略）|已迁移/消失|5 / 4|4802351f7|略|略|敏感主题或排除功能，跳过|—|
|[152-TUNNEL_SESSION_INTERNAL_UNDERLAY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.md)|D|13 / 2|2f9294d22|架构|共享 tunnel 的使用者与 underlay owner 需要区分。|保留真实 carrier 的许可与租约|T09|
|153（主题略）|C|11 / 4|a94e84990|略|略|敏感主题或排除功能，跳过|—|
|154-UPSTREAM_SYNC_1_14_4_PLUS_9|已迁移/消失|4 / 2|82c4194a0|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|历史目录。同步议题纳入原 U 账。具体标签和 ABI 据消费者验收；仅有目录消失证据时保持后继未核|T16|
|[155-UPSTREAM_MIGRATION_1_15](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.md)|I|52 / 13|41e9c7cc0|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|同步议题纳入原 U 账。具体标签和 ABI 据消费者验收|T16|
|156（主题略）|D|12 / 3|fe1d9662b|略|略|敏感主题或排除功能，跳过|—|
|[157-DNS_MULTIPLEXER_WRITE_LOCK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.md)|C|24 / 5|615e3bc43|并发正确性|写串行补丁被上游接管。|JJB M-03 正控。补查询与连接独立退役；前轮已核退场线索|T05|
|157-HTTP_CONNECT_OUTAGE_LEAK|已迁移/消失|2 / 0|833dfaf43|生命周期|CONNECT 握手阶段的有限等候，与会话寿命分开。|历史目录。测试确认差额后修，期限归属不直接照搬；仅有目录消失证据时保持后继未核|T09|
|158-HTTP_CONNECT_OUTAGE_LEAK|已迁移/消失|2 / 1|2466d6cc8|生命周期|CONNECT 握手阶段的有限等候，与会话寿命分开。|历史目录。测试确认差额后修，期限归属不直接照搬；仅有目录消失证据时保持后继未核|T09|
|[158-WG_QUEUED_PACKET_BUFFERS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/158-WG_QUEUED_PACKET_BUFFERS/SPEC.md)|I/I（原 SPEC 两部分）|30 / 4|39d527ecb|资源|按实际包体分配，减少预留。旧 wireguard-go 代码在 LX 换库后退出。|JJB 当前已有小池，核批次、归还和平台|T06|
|[159-LXD_RESOURCE_REPLACE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/159-LXD_RESOURCE_REPLACE/SPEC.md)|I|13 / 5|615e3bc43|配置/生命周期|资源替换时需要保持旧消费者直到新产物提交。|保留 Artifact/ConfigTx/provider 发布与租约|T01|
|160-WG_BUFFER_SETTINGS|已迁移/消失|2 / 0|1f01a934f|资源|直接发送与实际分配成本，旧配置随换库退役。|历史目录。新后端与当前双池重复性验收；仅有目录消失证据时保持后继未核|T06|
|[160-WG_DIRECT_SEND_COST](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/160-WG_DIRECT_SEND_COST/SPEC.md)|I|21 / 4|39d527ecb|资源|直接发送与实际分配成本，旧配置随换库退役。|新后端与当前双池重复性验收|T06|
|[161-HTTP_CONNECT_OUTAGE_LEAK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md)|I|42 / 9|55a24ee72|生命周期|CONNECT 握手阶段的有限等候，与会话寿命分开。|测试确认差额后修，期限归属不直接照搬|T09|
|[162-HTTP_FORWARD_CLIENT_GONE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/162-HTTP_FORWARD_CLIENT_GONE/SPEC.md)|I|14 / 2|144a7a983|生命周期|客户端离开时转发响应应归还。|核两端生命周期与控制面分离|T09|
|163（主题略）|I|13 / 4|018438272|略|略|敏感主题或排除功能，跳过|—|
|[164-IMPAIR_OUTBOUND](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/164-IMPAIR_OUTBOUND/SPEC.md)|I|44 / 9|02b813a1a|新工具|特定故障注入工具，未证明生产消费。|测试工具价值另议，不作为生产迁移|T16|
|165-CHAIN_DETOUR_REWRITE|已迁移/消失|28 / 14|82c4194a0|架构/维护|链式逻辑及历史调整。控制选择与真实承载路径应独立。|历史目录。保留 PhysicalPath，不直接搬旧配置；仅有目录消失证据时保持后继未核|T03|
|166-UPSTREAM_SYNC_1_14_4_PLUS_146|已迁移/消失|14 / 4|82c4194a0|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|历史目录。同步议题纳入原 U 账。具体标签和 ABI 据消费者验收；仅有目录消失证据时保持后继未核|T16|
|[167-RULE_MATCH_COUNTERS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/167-RULE_MATCH_COUNTERS/SPEC.md)|I|26 / 3|1970250ad|观测|规则命中计数和健康事实分别归属。|保持 JJB 可观测性账，检查新增热点成本|T04|
|168-URLTEST_MODE_POLICIES|已迁移/消失|12 / 1|9d0d2fb1c|架构/性能|旧策略拆合、探测跳过和降级判据，旧目录不能只按编号合并。|历史目录。归 019/187。旧目录是否迁移需核后继；仅有目录消失证据时保持后继未核|T04|
|169-UPSTREAM_SYNC_1_14_6_PLUS_6|已迁移/消失|6 / 0|f88fd4121|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|历史目录。同步议题纳入原 U 账。具体标签和 ABI 据消费者验收；仅有目录消失证据时保持后继未核|T16|
|[170-STUN_NAT_TYPE_RTO_CAP](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/170-STUN_NAT_TYPE_RTO_CAP/SPEC.md)|I|9 / 2|615e3bc43|性能|暖网络测量可能使用过大初始等待。|局部对照 RTO 上界与真实计时|T04|
|171-UPSTREAM_SYNC_1_14_7|已迁移/消失|8 / 0|f88fd4121|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|历史目录。同步议题纳入原 U 账。具体标签和 ABI 据消费者验收；仅有目录消失证据时保持后继未核|T16|
|[172-CLEAR_DNS_CACHE_RPC](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/172-CLEAR_DNS_CACHE_RPC/SPEC.md)|I|11 / 1|615e3bc43|维护|清理 DNS cache RPC 的实际拥有者。|保留现有缓存与诊断权限|T05|
|[173-AUTO_REDIRECT_RP_FILTER_RESTORE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md)|I|18 / 3|52a969e2c|平台正确性|系统设置恢复结果需可观察。|M-12 平台 owner 实物核查|T07|
|[174-RULE_SET_INSPECT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/174-RULE_SET_INSPECT/SPEC.md)|I|13 / 1|615e3bc43|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|[175-TAILSCALE_STATE_RECOVERY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/175-TAILSCALE_STATE_RECOVERY/SPEC.md)|I|14 / 2|00b6dc587|生命周期/维护|设备状态恢复、旧数据清理与平台文件归属。|保留 JJB 状态 owner，外部 daemon 清理须证消费者|T06|
|[176-LXD_TAILSCALE_STATE_GC](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/176-LXD_TAILSCALE_STATE_GC/SPEC.md)|I|33 / 8|615e3bc43|生命周期/维护|设备状态恢复、旧数据清理与平台文件归属。|保留 JJB 状态 owner，外部 daemon 清理须证消费者|T06|
|[177-DNS_UDP_QUERY_RETRANSMIT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/177-DNS_UDP_QUERY_RETRANSMIT/SPEC.md)|I|15 / 2|615e3bc43|正确性|请求内有限重试与共享连接寿命分离。|以已合入 M-03 为基线再判断|T05|
|[178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.md)|I|23 / 2|00b6dc587|维护|旧 gVisor 队列挂起补丁退出。|当前 Go 栈独立复验；前轮已核退场线索|T06|
|[179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.md)|I|15 / 2|00b6dc587|生命周期|UDP 闲置下的流终止由后继机制接管。|JJB canceler 已定位，实物验证；前轮已核退场线索|T06|
|[180-LXD_DAEMON_JSON_SECTIONS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/180-LXD_DAEMON_JSON_SECTIONS/SPEC.md)|I|28 / 3|3dfe98ee2|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|[181-LXD_TAILDROP_FILE_OWNER](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.md)|I|32 / 4|00b6dc587|正确性|输出文件归属应随真实服务角色。|保留现有客户端和文件 owner，验平台|T14|
|[182-LXD_CORE_CLOSE_DEADLINE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/182-LXD_CORE_CLOSE_DEADLINE/SPEC.md)|I|24 / 3|082d3a434|生命周期|daemon 关停必须给出独立有界结果。|沿 R07 与 M-16 区分诊断和中断|T01|
|182-LXD_FOREIGN_DIRS|已迁移/消失|5 / 0|6cde14efd|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|历史目录。无消费证据的功能另议。保留跨代、配置及资源公共契约；仅有目录消失证据时保持后继未核|T14|
|[183-LXD_FOREIGN_DIRS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/183-LXD_FOREIGN_DIRS/SPEC.md)|I|20 / 4|3dfe98ee2|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|[184-CORE_RESTART_RETAINS_INSTANCE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/184-CORE_RESTART_RETAINS_INSTANCE/SPEC.md)|I|18 / 1|de2917c98|资源/生命周期|同进程反复启动旧 Box 驻留，logger 后继已在 JJB。|保留实例代次，查平台回调和全局引用|T12|
|[185-OPENVPN_INLINE_PEM_CR](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/185-OPENVPN_INLINE_PEM_CR/SPEC.md)|I|6 / 2|615e3bc43|兼容|内联配置材料的换行处理。|按已存在入口先验证，敏感材料略|T01|
|[186-TCP_HALF_CLOSE_IDLE_TIMEOUT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/SPEC.md)|I|34 / 1|615e3bc43|生命周期/资源|按仍存活方向的真实活动约束孤立半关闭。|并入 M-02，保持尾数据与存活流|T08|
|[187-FAST_FAIL](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/187-FAST_FAIL/SPEC.md)|I|49 / 2|71fd21a82|性能/架构|可观测失败与真实超时应分开，避免过多探测工作和无效唤醒。|保留独立的健康证据、测量合并|T04|
|188（主题略）|I|14 / 1|615e3bc43|略|略|敏感主题或排除功能，跳过|—|
|188（主题略）|已迁移/消失|2 / 0|9fee370d1|略|略|敏感主题或排除功能，跳过|—|
|[189-REFUSED_CONNECTIONS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/189-REFUSED_CONNECTIONS/SPEC.md)|I|7 / 3|947f24671|资源/正确性|临时拒绝记录要有生存期和容量边界。|比较是否有实际重复工作和旧代清除需求|T04|
|[190-UPSTREAM_1_14_10_REVERTS_WATCH](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/190-UPSTREAM_1_14_10_REVERTS_WATCH/SPEC.md)|O|6 / 0|b52164283|维护/架构|逐版本对齐锁、构建入口和补丁退休。保留各仓消费链。旧同步阶段归并至155，明确 scoped lifecycle 的旧历史仍用于复验。|同步议题纳入原 U 账。具体标签和 ABI 据消费者验收|T16|
|191（主题略）|I|5 / 3|615e3bc43|略|略|敏感主题或排除功能，跳过|—|
|[192-PLATFORM_LOG_ENTRY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/192-PLATFORM_LOG_ENTRY/SPEC.md)|I|21 / 2|615e3bc43|观测|平台日志来源和实例 identity 需清晰。|沿 daemon 订阅/诊断消费者|T14|
|[193-QUIC_CLIENT_DATAGRAM_ORDER](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.md)|I|11 / 2|41e9c7cc0|正确性/资源|多协议 UDP 接收回调的顺序与并发成本。|精确 sing-quic pin 对照，提出逐连接有界执行|T09|
|[194-CLASH_API_DELAY_CORE_CONTEXT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/194-CLASH_API_DELAY_CORE_CONTEXT/SPEC.md)|I|9 / 2|615e3bc43|生命周期|手工测量父上下文决定停止后是否保留实例。|R6 正控已通过，保留独立健康语义|T04|
|[195-WG_WARP_SESSION_REFUSAL](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/195-WG_WARP_SESSION_REFUSAL/SPEC.md)|I|25 / 8|3adc95969|生命周期|会话失败状态的恢复边界。敏感细节略。|保留当前网络 generation 和失败事实|T06|
|[196-MASQUE_H3_MTU_LIMIT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/196-MASQUE_H3_MTU_LIMIT/SPEC.md)|I|19 / 1|35dee156f|性能/正确性|实际会话路径宽度与配置容量分离，后继修正探测。|M-15 MTU 行为对照|T09|
|[197-MASQUE_PATH_PROBE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/197-MASQUE_PATH_PROBE/SPEC.md)|I|32 / 0|b5478cff2|性能/正确性|实际会话路径宽度与配置容量分离，后继修正探测。|M-15 MTU 行为对照|T09|
|[198-TOOLS_ENDPOINT_START](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/198-TOOLS_ENDPOINT_START/SPEC.md)|I|15 / 6|f9e4d2012|生命周期|工具消费者也要等待 endpoint 到可用阶段。|沿 CLI/daemon 的 readiness 核|T01|
|[199-MASQUE_RESTART_VERSION_MARKS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/199-MASQUE_RESTART_VERSION_MARKS/SPEC.md)|I|6 / 1|3121fe889|生命周期|重置旧连接和新一轮建连须有明确 generation 屏障。|保留本地数据面，补 reset 顺序差额|T09|
|[200-SOCKS4_UDP_NETWORK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/200-SOCKS4_UDP_NETWORK/SPEC.md)|I|10 / 0|615e3bc43|正确性|版本能力宣告应由实际支持的 network 决定。|现有 SOCKS 配置/运行一致性核验|T01|
|[201-CACHEFILE_LOST_DATABASE_FLUSH_LOOP](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/201-CACHEFILE_LOST_DATABASE_FLUSH_LOOP/SPEC.md)|I|2 / 0|e5ccab9b7|资源/生命周期|数据库永久失效后延迟写的消费 owner 已不存在。|先复现现有 resetDB 再补归还闭环|T13|
|[202-STATUS_TRAFFIC_AFTER_RESTART](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/202-STATUS_TRAFFIC_AFTER_RESTART/SPEC.md)|I|4 / 0|e1c0f93a2|正确性|跨实例累计计数差值产生负流量。|确定修复，前轮三轮反例；前轮行为反例见 probes.md|T12|
|[203-MASQUE_STATUS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/203-MASQUE_STATUS/SPEC.md)|I|4 / 1|2a0d65f59|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|[204-MASQUE_HANDSHAKE_DETOUR](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/204-MASQUE_HANDSHAKE_DETOUR/SPEC.md)|S|56 / 17|4f7934930|生命周期|临时连接和正式路径的建立与退役分别拥有。|只保留已支持接口的公共生命周期差额|T09|
|[205-GO_STACK_ZERO_WINDOW_PROBES](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/205-GO_STACK_ZERO_WINDOW_PROBES/SPEC.md)|I|5 / 1|41e9c7cc0|资源/生命周期|零窗口持续不响应使对象长驻。|M-01/12 按 Go 栈行为补验|T07|
|[206-LXD_DEPRECATED_NO_EXIT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/206-LXD_DEPRECATED_NO_EXIT/SPEC.md)|I|1 / 1|13cb052cb|兼容|LX 自有 daemon 对 deprecated 处理方式。|核 JJB CLI 破坏性错误/兼容告警|T14|
|[208-LXD_WINDOWS_DATA_OWNER](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/208-LXD_WINDOWS_DATA_OWNER/SPEC.md)|I|1 / 1|3fd4cce2a|产品/维护|LX daemon 专有功能、工具和平台管理。检查已有客户端消费，核心接口仅适配必要部分。|无消费证据的功能另议。保留跨代、配置及资源公共契约|T14|
|209（主题略）|I|2 / 2|1eedf331d|略|略|敏感主题或排除功能，跳过|—|
