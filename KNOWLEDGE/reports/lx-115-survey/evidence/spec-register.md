# SPEC 全量演进路由

统计分叉点后的任务目录及终点仍存在的任务，包括前期建立而本次继承的 SPEC。目录全名是唯一键，编号重用不合并。终点存在 SPEC 的目录附固定链接，消失项沿本地 SHA 验后继（常见于改号）。代码事件是同提交含 Go 变更的次数，仅作检索。

状态提取取 SPEC 状态字段首字符，保留 LX 原状态含义，缺省为 ?。建议是后续判读路由，详细行为以主报告和专项复验为准。涉及敏感主题仅保留目录编号与计数。

|任务目录|终点/SPEC 状态|触及提交 / 含代码|末次触及|本轮裁决或路由|
|---|---|---:|---|---|
|[001-FORK_BOOTSTRAP](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/001-FORK_BOOTSTRAP/SPEC.md)|C|4 / 0|615e3bc43|ARCH-07/08 · 同行为判读|
|[002-XHTTP_CLIENT_TRANSPORT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/002-XHTTP_CLIENT_TRANSPORT/SPEC.md)|C|19 / 2|ba2897d8d|FIX-02 · 同行为判读|
|[003-AWG2_CLIENT_ENDPOINT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/003-AWG2_CLIENT_ENDPOINT/SPEC.md)|C|15 / 0|91c4a706a|ARCH-01/FIX-01 · 同行为判读|
|[004-BUILD_CI_RELEASE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/004-BUILD_CI_RELEASE/SPEC.md)|C|50 / 3|9ab698d23|ARCH-07/08 · 同行为判读|
|005（主题略）|C|8 / 0|129d0133b|敏感内容或产品扩张，跳过详细研究|
|[006-LINUX_MUSL_STATIC_ROUTER_BUILDS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/006-LINUX_MUSL_STATIC_ROUTER_BUILDS/SPEC.md)|C|4 / 0|615e3bc43|ARCH-07/08 · 同行为判读|
|007（主题略）|C|9 / 1|a94e84990|敏感内容或产品扩张，跳过详细研究|
|008（主题略）|C|10 / 2|2a0926a94|敏感内容或产品扩张，跳过详细研究|
|009（主题略）|C|10 / 0|129d0133b|敏感内容或产品扩张，跳过详细研究|
|[010-WG_ENDPOINT_GRO_SPLIT_BRAIN](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md)|D|7 / 0|a94e84990|ARCH-01/FIX-01 · 同行为判读|
|[011-XHTTP_STREAM_ONE_DOWNLINK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/011-XHTTP_STREAM_ONE_DOWNLINK/SPEC.md)|C|6 / 0|ba2897d8d|FIX-02 · 同行为判读|
|[012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS/SPEC.md)|C|5 / 0|615e3bc43|MEM-05 · 同行为判读|
|013（主题略）|C|4 / 0|615e3bc43|敏感内容或产品扩张，跳过详细研究|
|[014-CLASH_API_TO_COMMANDCLIENT_MIGRATION](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md)|C|6 / 0|615e3bc43|JJB-ARCH-12 · 同行为判读|
|[015-COMMAND_PROTOCOL_RPC_EXTENSIONS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md)|C|17 / 4|615e3bc43|JJB-ARCH-12 · 同行为判读|
|[016-CONNECTIONS_MAP_MUTEX](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/016-CONNECTIONS_MAP_MUTEX/SPEC.md)|C|6 / 1|773d96778|JJB-ARCH-03 · 同行为判读|
|[017-CONNECTION_DETOUR_CHAIN](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/017-CONNECTION_DETOUR_CHAIN/SPEC.md)|C|5 / 0|615e3bc43|JJB-ARCH-03 · 同行为判读|
|[018-DNS_QUERY_STREAM](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/018-DNS_QUERY_STREAM/SPEC.md)|C|8 / 0|13bfe66ff|FIX-04 · 同行为判读|
|[019-URLTEST](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/019-URLTEST/SPEC.md)|I|78 / 17|41e9c7cc0|ARCH-05 · 同行为判读|
|019-URLTEST_MODE_STICKY|已迁移/消失|13 / 2|82c4194a0|历史目录，追踪后继；ARCH-05 · 同行为判读|
|[020-MULTI_WG_IDLE_BUFFER_HEAT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)|D|59 / 26|3adc95969|ARCH-01/FIX-01 · 同行为判读|
|[021-MASQUE_CONNECT_IP_OUTBOUND](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md)|D|29 / 10|41e9c7cc0|ARCH-03/FIX-07 · 同行为判读|
|[022-LX_DEEP_AUDIT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/022-LX_DEEP_AUDIT/SPEC.md)|C|4 / 0|615e3bc43|ARCH-07/08 · 同行为判读|
|[023-MUSL_TOOLCHAIN_MIRROR](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/023-MUSL_TOOLCHAIN_MIRROR/SPEC.md)|C|4 / 0|615e3bc43|ARCH-07/08 · 同行为判读|
|[024-RUNTIME_LOOP_GUARD](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/024-RUNTIME_LOOP_GUARD/SPEC.md)|W|5 / 0|615e3bc43|JJB-ARCH-10 · 同行为判读|
|[025-AWG_TRANSPORT_PADDING_OVERRUN](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md)|C|8 / 0|129d0133b|ARCH-01/FIX-01 · 同行为判读|
|[026-AWG_MAGIC_VS_RESERVED_CLEAR](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md)|C|20 / 7|41e9c7cc0|ARCH-01/FIX-01 · 同行为判读|
|[027-UTLS_OVER_QUIC](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/027-UTLS_OVER_QUIC/SPEC.md)|C|4 / 0|615e3bc43|LXPORT-04 · 同行为判读|
|[028-NESTED_TUNNEL_UDP_FRAGMENT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md)|C|17 / 2|a94e84990|尚无对应生产消费者证据，条件式重开|
|[029-ENDPOINT_DETOUR_START_ORDER](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/029-ENDPOINT_DETOUR_START_ORDER/SPEC.md)|C|6 / 0|39d527ecb|ARCH-01/FIX-01；JJB-ARCH-00/FIX-05 · 同行为判读|
|[030-FAST_BOX_SHUTDOWN](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md)|C|24 / 4|6b8811706|JJB-ARCH-00/FIX-05 · 同行为判读|
|031（主题略）|C|6 / 0|a94e84990|敏感内容或产品扩张，跳过详细研究|
|032（主题略）|D|12 / 0|808eaafd3|敏感内容或产品扩张，跳过详细研究|
|[033-DNS_GROUP_SERVER](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/033-DNS_GROUP_SERVER/SPEC.md)|C|7 / 2|1373463ab|FIX-04 · 同行为判读|
|[035-DNS_GROUP_OBSERVABILITY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/035-DNS_GROUP_OBSERVABILITY/SPEC.md)|C|6 / 1|615e3bc43|FIX-04 · 同行为判读|
|[037-RUNNING_CONFIG_RPC](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/037-RUNNING_CONFIG_RPC/SPEC.md)|C|7 / 2|615e3bc43|JJB-ARCH-12 · 同行为判读|
|[038-GOMOBILE_STRING_RETURN_FRAME_KILL](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.md)|C|5 / 0|615e3bc43|MEM-07 · 同行为判读|
|[039-REPORT_ARCHIVE_ROTATION](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/039-REPORT_ARCHIVE_ROTATION/SPEC.md)|C|11 / 0|13bfe66ff|JJB-ARCH-12 · 同行为判读|
|[040-SINGTUN_ACCEPTLOOP_SELFHEAL](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md)|D|9 / 1|615e3bc43|ARCH-02/MEM-06 · 同行为判读|
|[041-WG_HANDSHAKE_GIVEUP_REBIND](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md)|D|24 / 4|41e9c7cc0|ARCH-01/FIX-01 · 同行为判读|
|[042-XHTTP_STREAM_GRPC_CONTENT_TYPE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/042-XHTTP_STREAM_GRPC_CONTENT_TYPE/SPEC.md)|C|6 / 0|ba2897d8d|FIX-02 · 同行为判读|
|[043-XHTTP_STREAM_ONE_PATH_PREFIX](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/043-XHTTP_STREAM_ONE_PATH_PREFIX/SPEC.md)|D|4 / 0|615e3bc43|FIX-02 · 同行为判读|
|[044-ANDROID_AAR_GO124_QUIC_DEAD](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.md)|D|4 / 0|615e3bc43|ARCH-07/08 · 同行为判读|
|045（主题略）|C|10 / 3|615e3bc43|敏感内容或产品扩张，跳过详细研究|
|[046-DNS_HIJACK_PACKET_LOOP_STALL](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.md)|D|12 / 2|b14259cca|FIX-04 · 同行为判读|
|[047-EARLY_RPC_NIL_ROUTER_CRASH](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md)|C|9 / 1|1e104e6ca|JJB-ARCH-00/FIX-05 · 同行为判读|
|[048-GVISOR_HANDSHAKE_NIL_CRASH](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.md)|C|7 / 0|615e3bc43|ARCH-02/MEM-06 · 同行为判读|
|[049-GO_TOOLCHAIN_PIN_FILE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.md)|C|13 / 2|2f20e1d79|ARCH-07/08 · 同行为判读|
|[050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md)|D|10 / 2|b4e52a2df|JJB-ARCH-00/FIX-05 · 同行为判读|
|[051-UPSTREAM_MERGES](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/051-UPSTREAM_MERGES/SPEC.md)|O|38 / 8|41e9c7cc0|ARCH-07/08 · 同行为判读|
|051-UPSTREAM_MERGE_235|已迁移/消失|2 / 1|82c4194a0|历史目录，追踪后继；ARCH-07/08 · 同行为判读|
|[052-NETSTACK_CONNECT_DEADLINE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/052-NETSTACK_CONNECT_DEADLINE/SPEC.md)|C|13 / 1|39d527ecb|ARCH-01/FIX-01 · 同行为判读|
|053（主题略）|I|15 / 3|c561f295e|敏感内容或产品扩张，跳过详细研究|
|054-URLTEST_PENALTY_FAILOVER|已迁移/消失|12 / 4|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|[055-LXD_DAEMON_SKELETON](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/055-LXD_DAEMON_SKELETON/SPEC.md)|C|4 / 0|615e3bc43|JJB-ARCH-12 · 同行为判读|
|[056-LXD_APPLY_ROLLBACK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/056-LXD_APPLY_ROLLBACK/SPEC.md)|C|6 / 0|35d4cfea1|JJB-ARCH-00/FIX-05 · 同行为判读|
|[057-LXD_MTLS_SERVICE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/057-LXD_MTLS_SERVICE/SPEC.md)|D|28 / 6|820886c7f|JJB-ARCH-12 · 同行为判读|
|[058-GET_URL_VIA_OUTBOUND](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/058-GET_URL_VIA_OUTBOUND/SPEC.md)|D|20 / 6|e6a55c597|JJB-ARCH-12 · 同行为判读|
|[059-XHTTP_XMUX](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/059-XHTTP_XMUX/SPEC.md)|D|6 / 2|414689842|交付预占与退役配合；见 FIX-02|
|060（主题略）|C|30 / 7|405afab8d|敏感内容或产品扩张，跳过详细研究|
|[061-XHTTP_DIAL_DOWNLOAD_DEADLOCK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.md)|D|6 / 0|ba2897d8d|FIX-02 · 同行为判读|
|[062-MASQUE_CONFIG_SCHEMA](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/062-MASQUE_CONFIG_SCHEMA/SPEC.md)|C|18 / 4|41e9c7cc0|ARCH-03/FIX-07 · 同行为判读|
|062-MASQUE_CONFIG_SCHEMA_MIGRATION|已迁移/消失|2 / 1|82c4194a0|历史目录，追踪后继；ARCH-03/FIX-07 · 同行为判读|
|[063-LXD_RESOURCE_STORE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/063-LXD_RESOURCE_STORE/SPEC.md)|C|15 / 4|1a1a78344|JJB-ARCH-12 · 同行为判读|
|[064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md)|D|8 / 2|615e3bc43|JJB-ARCH-03 · 同行为判读|
|[065-LXD_OBSERVABILITY_PLANE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/065-LXD_OBSERVABILITY_PLANE/SPEC.md)|C|8 / 3|41e9c7cc0|JJB-ARCH-12 · 同行为判读|
|066（主题略）|D|6 / 2|75218977a|敏感内容或产品扩张，跳过详细研究|
|[067-LXD_BUILD_TAG_SPLIT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/067-LXD_BUILD_TAG_SPLIT/SPEC.md)|C|6 / 0|615e3bc43|ARCH-07/08 · 同行为判读|
|[068-LXD_HOST_TELEMETRY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/068-LXD_HOST_TELEMETRY/SPEC.md)|D|8 / 0|76c5fc82a|JJB-ARCH-12 · 同行为判读|
|[069-WG_V6_BIND_FAIL_KILLS_V4](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/069-WG_V6_BIND_FAIL_KILLS_V4/SPEC.md)|D|7 / 0|2f9294d22|ARCH-01/FIX-01 · 同行为判读|
|[070-WG_START_CLOSE_RACE_CRASH](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/070-WG_START_CLOSE_RACE_CRASH/SPEC.md)|C|9 / 1|de8ae73cd|ARCH-01/FIX-01 · 同行为判读|
|[071-WG_BIND_DIAL_PAUSE_DEADLOCK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.md)|C|11 / 1|de8ae73cd|ARCH-01/FIX-01 · 同行为判读|
|[072-WG_DETOUR_LIFECYCLE_FREEZE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md)|D|11 / 0|4a1c70266|ARCH-01/FIX-01 · 同行为判读|
|[073-CHAIN](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/073-CHAIN/SPEC.md)|D|22 / 3|4d3ca8c26|JJB-ARCH-03 · 同行为判读|
|073-CHAIN_OUTBOUND|已迁移/消失|6 / 3|82c4194a0|历史目录，追踪后继；JJB-ARCH-03 · 同行为判读|
|[074-MASQUE_VHTTP_AUTO](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/074-MASQUE_VHTTP_AUTO/SPEC.md)|D|14 / 5|41e9c7cc0|ARCH-03/FIX-07 · 同行为判读|
|075-CHAIN_POSITION_TOGGLE|已迁移/消失|5 / 3|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|[076-XHTTP_XMUX_BREAKER](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/076-XHTTP_XMUX_BREAKER/SPEC.md)|D|6 / 2|47121357e|仅空池退避已证；满池扩建另决策|
|[077-XHTTP_DIAL_CTX_CONTRACT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md)|D|6 / 0|ba2897d8d|FIX-02 · 同行为判读|
|078（主题略）|D|8 / 1|f23a02ce6|敏感内容或产品扩张，跳过详细研究|
|079（主题略）|D|11 / 3|f23a02ce6|敏感内容或产品扩张，跳过详细研究|
|080（主题略）|D|8 / 0|129d0133b|敏感内容或产品扩张，跳过详细研究|
|081（主题略）|C|5 / 0|a94e84990|敏感内容或产品扩张，跳过详细研究|
|[082-H2_STREAM_ERROR_TYPE_LEAK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.md)|D|6 / 1|615e3bc43|FIX-02 · 同行为判读|
|083（主题略）|D|8 / 1|615e3bc43|敏感内容或产品扩张，跳过详细研究|
|083（主题略）|已迁移/消失|2 / 1|82c4194a0|敏感内容或产品扩张，跳过详细研究|
|[084-INTERRUPT_GROUP_ABBA_DEADLOCK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md)|D|9 / 3|615e3bc43|JJB-ARCH-03 · 同行为判读|
|[085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.md)|C|11 / 0|615e3bc43|FIX-06 · 同行为判读|
|[086-UTLS_FORK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/086-UTLS_FORK/SPEC.md)|O|11 / 1|615e3bc43|LXPORT-04 · 同行为判读|
|086-UTLS_FORK_FIREFOX148|已迁移/消失|2 / 1|82c4194a0|历史目录，追踪后继；LXPORT-04 · 同行为判读|
|087-UTLS_SAFARI_26_3|已迁移/消失|2 / 1|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|088（主题略）|D|8 / 1|615e3bc43|敏感内容或产品扩张，跳过详细研究|
|089-REALITY_KEY_SHARE_OPTION|已迁移/消失|2 / 1|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|090（主题略）|C|5 / 0|615e3bc43|敏感内容或产品扩张，跳过详细研究|
|[091-CONFIG_VALIDATION_TUIC_MASQUE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.md)|C|6 / 0|615e3bc43|ARCH-03/FIX-07 · 同行为判读|
|[092-INIT_ERROR_NAMES_TAG](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/092-INIT_ERROR_NAMES_TAG/SPEC.md)|C|5 / 0|615e3bc43|JJB-ARCH-00/FIX-05 · 同行为判读|
|093（主题略）|D|5 / 0|615e3bc43|敏感内容或产品扩张，跳过详细研究|
|[094-XHTTP_LOCAL_CLOSE_NOT_FAILURE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md)|D|10 / 5|7e7b9f9d6|FIX-02 · 同行为判读|
|095-UPSTREAM_SYNC_1_14_1_PLUS_34|已迁移/消失|2 / 1|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|[096-NAIVE_ENGINE_POOL](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/096-NAIVE_ENGINE_POOL/SPEC.md)|W|6 / 2|615e3bc43|FIX-06 · 同行为判读|
|[097-LAZY_WG_DEVICE_BUILD](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/097-LAZY_WG_DEVICE_BUILD/SPEC.md)|D|22 / 6|87186eb8d|ARCH-05 · 同行为判读|
|[098-LX_ROOT_CONFIG_BLOCK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/098-LX_ROOT_CONFIG_BLOCK/SPEC.md)|D|23 / 9|b52164283|ARCH-07/08 · 同行为判读|
|[099-GETURL_NAIVE_NIL_REMOTEADDR_PANIC](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/099-GETURL_NAIVE_NIL_REMOTEADDR_PANIC/SPEC.md)|D|6 / 1|615e3bc43|FIX-06 · 同行为判读|
|[100-LXD_ROOT_OWNED_BINARY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/100-LXD_ROOT_OWNED_BINARY/SPEC.md)|D|14 / 4|820886c7f|JJB-ARCH-12 · 同行为判读|
|[101-WG_HANDSHAKE_GSO_RETRY_LOG_NOISE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/101-WG_HANDSHAKE_GSO_RETRY_LOG_NOISE/SPEC.md)|?|12 / 2|39d527ecb|ARCH-01/FIX-01 · 同行为判读|
|102-UPSTREAM_SYNC_1_14_2|已迁移/消失|4 / 2|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|[103-LXD_WINDOWS_SERVICE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/103-LXD_WINDOWS_SERVICE/SPEC.md)|D|9 / 1|3fd4cce2a|JJB-ARCH-12 · 同行为判读|
|[104-XHTTP_HTTP_VERSION_PARITY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/104-XHTTP_HTTP_VERSION_PARITY/SPEC.md)|D|9 / 1|ba2897d8d|FIX-02 · 同行为判读|
|[105-VISION_OVER_VLESS_ENCRYPTION](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/105-VISION_OVER_VLESS_ENCRYPTION/SPEC.md)|D|6 / 1|615e3bc43|LXPORT-04 · 同行为判读|
|[106-WG_ENDPOINT_TOGGLE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/106-WG_ENDPOINT_TOGGLE/SPEC.md)|D|20 / 7|dbbe83e9d|ARCH-01/FIX-01 · 同行为判读|
|[107-MASQUE_UPSTREAM_1_15_COMPARISON](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md)|C|4 / 0|615e3bc43|ARCH-03/FIX-07 · 同行为判读|
|[108-MASQUE_UNBOUNDED_WAITS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/108-MASQUE_UNBOUNDED_WAITS/SPEC.md)|D|11 / 2|615e3bc43|ARCH-03/FIX-07 · 同行为判读|
|109-UPSTREAM_SYNC_1_14_2_PLUS_15|已迁移/消失|4 / 2|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|[110-MASQUE_ON_UPSTREAM_TRANSPORT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md)|I|88 / 16|740a69aa5|ARCH-03/FIX-07 · 同行为判读|
|[111-TAILSCALE_CONTROL_NOISE_443](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/111-TAILSCALE_CONTROL_NOISE_443/SPEC.md)|C|7 / 0|00b6dc587|FIX-08 · 同行为判读|
|[112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM/SPEC.md)|D|6 / 0|00b6dc587|FIX-08 · 同行为判读|
|[113-TAILSCALE_ALWAYS_DERP_REBIND_LEAK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/113-TAILSCALE_ALWAYS_DERP_REBIND_LEAK/SPEC.md)|W|9 / 1|00b6dc587|FIX-08 · 同行为判读|
|[114-WG_PEER_STATUS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/114-WG_PEER_STATUS/SPEC.md)|D|19 / 6|13bfe66ff|ARCH-01/FIX-01 · 同行为判读|
|[115-TAILSCALE_PEER_PATH_STATUS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/115-TAILSCALE_PEER_PATH_STATUS/SPEC.md)|D|16 / 4|f7f5f3666|FIX-08 · 同行为判读|
|116-URLTEST_FAILOVER_MODE|已迁移/消失|6 / 2|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|117-UPSTREAM_SYNC_SCOPED_LIFECYCLE|已迁移/消失|4 / 2|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|118-UTLS_CHROME_155|已迁移/消失|4 / 2|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|[119-XHTTP_PATH_QUERY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/119-XHTTP_PATH_QUERY/SPEC.md)|D|6 / 1|615e3bc43|FIX-02 · 同行为判读|
|[120-MTU_ALIGN](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/120-MTU_ALIGN/SPEC.md)|D|32 / 4|840f8443c|ARCH-03/FIX-07 · 同行为判读|
|120-PATH_MTU_ALIGN|已迁移/消失|7 / 4|82c4194a0|历史目录，追踪后继；ARCH-03/FIX-07 · 同行为判读|
|[121-MASQUE_AUTO_MEMORY_TTL](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/121-MASQUE_AUTO_MEMORY_TTL/SPEC.md)|D|9 / 2|615e3bc43|ARCH-03/FIX-07 · 同行为判读|
|122-UTLS_RELEASE_HANDSHAKE_STATE|已迁移/消失|4 / 2|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|123-UTLS_RANDOMIZED_CONSISTENT|已迁移/消失|4 / 2|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|[124-LXD_DEFAULT_EXEC_DIR_CREATE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/124-LXD_DEFAULT_EXEC_DIR_CREATE/SPEC.md)|D|6 / 1|615e3bc43|JJB-ARCH-12 · 同行为判读|
|125-URLTEST_TICK_SKIP|已迁移/消失|6 / 3|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|126-URLTEST_FAILOVER_DEGRADATION|已迁移/消失|6 / 2|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|[127-LXD_INFO_PLATFORM](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/127-LXD_INFO_PLATFORM/SPEC.md)|D|8 / 3|615e3bc43|JJB-ARCH-12 · 同行为判读|
|[128-LXD_COMMANDS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/128-LXD_COMMANDS/SPEC.md)|D|12 / 3|59006682a|JJB-ARCH-12 · 同行为判读|
|[129-LXD_UPDATE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/129-LXD_UPDATE/SPEC.md)|D|34 / 7|77f5cb80e|JJB-ARCH-12 · 同行为判读|
|[130-WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/130-WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC/SPEC.md)|D|12 / 4|615e3bc43|JJB-ARCH-12 · 同行为判读|
|131-MASQUE_DROP_LEGACY_NETWORK|已迁移/消失|2 / 1|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|[132-LXD_SELFCHECK_SERVICE_PLATFORMS_ONLY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/132-LXD_SELFCHECK_SERVICE_PLATFORMS_ONLY/SPEC.md)|D|6 / 1|615e3bc43|JJB-ARCH-12 · 同行为判读|
|[133-TRUSTTUNNEL_OUTBOUND](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/133-TRUSTTUNNEL_OUTBOUND/SPEC.md)|D|29 / 3|770fcc164|FIX-03 · 同行为判读|
|[134-TRUSTTUNNEL_INBOUND](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/134-TRUSTTUNNEL_INBOUND/SPEC.md)|D|17 / 3|9e5aa186e|FIX-03 · 同行为判读|
|[135-LXD_HOOKS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/135-LXD_HOOKS/SPEC.md)|D|20 / 1|c847492f7|JJB-ARCH-12 · 同行为判读|
|[136-REFERENCE_MANAGER_START_MUX_LOCK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.md)|D|12 / 3|615e3bc43|已实现不同执行边界；启动章|
|[137-MASQUE_DRAINH3_LEAK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/137-MASQUE_DRAINH3_LEAK/SPEC.md)|D|7 / 1|615e3bc43|ARCH-03/FIX-07 · 同行为判读|
|138-URLTEST_RR_SKIP_DEAD_SLOT|已迁移/消失|37 / 5|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|[139-CONNECTION_TEST](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/139-CONNECTION_TEST/SPEC.md)|D|67 / 18|a2f003a40|JJB-ARCH-12 · 同行为判读|
|140-UPSTREAM_SYNC_1_14_4|已迁移/消失|7 / 3|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|[141-XHTTP_PACKET_UP_PIPELINE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/141-XHTTP_PACKET_UP_PIPELINE/SPEC.md)|D|23 / 10|69ab2160a|两组并发和关闭差额已复现；见 FIX-02|
|[142-XHTTP_CLIENT_AUDIT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/142-XHTTP_CLIENT_AUDIT/SPEC.md)|D|9 / 4|615e3bc43|FIX-02 · 同行为判读|
|[143-DNS_GROUP_HOSTS_OVERLAY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/143-DNS_GROUP_HOSTS_OVERLAY/SPEC.md)|D|6 / 1|615e3bc43|FIX-04 · 同行为判读|
|144-MTU_ALIGN_STREAM_BOUNDARY|已迁移/消失|7 / 4|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|145-WG_PEER_SESSION_STATUS|已迁移/消失|4 / 2|82c4194a0|历史目录，追踪后继；尚无对应生产消费者证据，条件式重开|
|[146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.md)|D|8 / 1|615e3bc43|ARCH-03/FIX-07 · 同行为判读|
|[147-CACHEFILE_RELEASE_TAKEOVER](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/147-CACHEFILE_RELEASE_TAKEOVER/SPEC.md)|D|16 / 4|7f0184d2e|JJB-ARCH-07 · 同行为判读|
|[148-OOM_KILLER_RUNTIME_MEMORY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/148-OOM_KILLER_RUNTIME_MEMORY/SPEC.md)|D|14 / 5|5d9a9b595|MEM-04 · 同行为判读|
|[149-TAILSCALE_LOGIN_TOGGLE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.md)|D|12 / 2|7845a64a4|FIX-08 · 同行为判读|
|[150-QUIC_DETOUR_OVERSIZE_DATAGRAM](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md)|D|24 / 3|b52164283|ARCH-03/FIX-07 · 同行为判读|
|151（主题略）|已迁移/消失|5 / 4|4802351f7|敏感内容或产品扩张，跳过详细研究|
|[152-TUNNEL_SESSION_INTERNAL_UNDERLAY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.md)|D|13 / 2|2f9294d22|ARCH-03/FIX-07 · 同行为判读|
|153（主题略）|C|11 / 4|a94e84990|敏感内容或产品扩张，跳过详细研究|
|154-UPSTREAM_SYNC_1_14_4_PLUS_9|已迁移/消失|4 / 2|82c4194a0|历史目录，追踪后继；ARCH-07/08 · 同行为判读|
|[155-UPSTREAM_MIGRATION_1_15](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.md)|I|52 / 13|41e9c7cc0|版本线完整索引，整体迁移分期|
|156（主题略）|D|12 / 3|fe1d9662b|敏感内容或产品扩张，跳过详细研究|
|[157-DNS_MULTIPLEXER_WRITE_LOCK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.md)|C|24 / 5|615e3bc43|LX 补丁退场，JJB M-03 方向覆盖|
|157-HTTP_CONNECT_OUTAGE_LEAK|已迁移/消失|2 / 0|833dfaf43|历史目录，追踪后继；LX 补丁退场，JJB M-03 方向覆盖|
|158-HTTP_CONNECT_OUTAGE_LEAK|已迁移/消失|2 / 1|2466d6cc8|历史目录，追踪后继；ARCH-01/FIX-01 · 同行为判读|
|[158-WG_QUEUED_PACKET_BUFFERS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/158-WG_QUEUED_PACKET_BUFFERS/SPEC.md)|?|30 / 4|39d527ecb|ARCH-01/FIX-01 · 同行为判读|
|[159-LXD_RESOURCE_REPLACE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/159-LXD_RESOURCE_REPLACE/SPEC.md)|I|13 / 5|615e3bc43|JJB-ARCH-12 · 同行为判读|
|160-WG_BUFFER_SETTINGS|已迁移/消失|2 / 0|1f01a934f|历史目录，追踪后继；ARCH-01/FIX-01 · 同行为判读|
|[160-WG_DIRECT_SEND_COST](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/160-WG_DIRECT_SEND_COST/SPEC.md)|I|21 / 4|39d527ecb|ARCH-01/FIX-01 · 同行为判读|
|[161-HTTP_CONNECT_OUTAGE_LEAK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md)|I|42 / 9|55a24ee72|FIX-06 · 同行为判读|
|[162-HTTP_FORWARD_CLIENT_GONE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/162-HTTP_FORWARD_CLIENT_GONE/SPEC.md)|I|14 / 2|144a7a983|FIX-06 · 同行为判读|
|163（主题略）|I|13 / 4|018438272|敏感内容或产品扩张，跳过详细研究|
|[164-IMPAIR_OUTBOUND](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/164-IMPAIR_OUTBOUND/SPEC.md)|I|44 / 9|02b813a1a|尚无对应生产消费者证据，条件式重开|
|165-CHAIN_DETOUR_REWRITE|已迁移/消失|28 / 14|82c4194a0|历史目录，追踪后继；JJB-ARCH-03 · 同行为判读|
|166-UPSTREAM_SYNC_1_14_4_PLUS_146|已迁移/消失|14 / 4|82c4194a0|历史目录，追踪后继；ARCH-07/08 · 同行为判读|
|[167-RULE_MATCH_COUNTERS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/167-RULE_MATCH_COUNTERS/SPEC.md)|I|26 / 3|1970250ad|JJB-ARCH-10 · 同行为判读|
|168-URLTEST_MODE_POLICIES|已迁移/消失|12 / 1|9d0d2fb1c|历史目录，追踪后继；ARCH-05 · 同行为判读|
|169-UPSTREAM_SYNC_1_14_6_PLUS_6|已迁移/消失|6 / 0|f88fd4121|历史目录，追踪后继；ARCH-07/08 · 同行为判读|
|[170-STUN_NAT_TYPE_RTO_CAP](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/170-STUN_NAT_TYPE_RTO_CAP/SPEC.md)|I|9 / 2|615e3bc43|JJB-ARCH-10 · 同行为判读|
|171-UPSTREAM_SYNC_1_14_7|已迁移/消失|8 / 0|f88fd4121|历史目录，追踪后继；ARCH-07/08 · 同行为判读|
|[172-CLEAR_DNS_CACHE_RPC](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/172-CLEAR_DNS_CACHE_RPC/SPEC.md)|I|11 / 1|615e3bc43|FIX-04 · 同行为判读|
|[173-AUTO_REDIRECT_RP_FILTER_RESTORE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md)|I|18 / 3|52a969e2c|平台限定，检查 M-12 的 Linux owner|
|[174-RULE_SET_INSPECT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/174-RULE_SET_INSPECT/SPEC.md)|I|13 / 1|615e3bc43|JJB-ARCH-12 · 同行为判读|
|[175-TAILSCALE_STATE_RECOVERY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/175-TAILSCALE_STATE_RECOVERY/SPEC.md)|I|14 / 2|00b6dc587|设备配置恢复，先证当前入口和数据保全|
|[176-LXD_TAILSCALE_STATE_GC](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/176-LXD_TAILSCALE_STATE_GC/SPEC.md)|I|33 / 8|615e3bc43|平台文件维护，以现有客户端消费为条件|
|[177-DNS_UDP_QUERY_RETRANSMIT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/177-DNS_UDP_QUERY_RETRANSMIT/SPEC.md)|I|15 / 2|615e3bc43|待协调 M-03 之后的 UDP 重试策略|
|[178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.md)|I|23 / 2|00b6dc587|LX 已撤旧 gVisor 补丁；JJB 当前后端独立验|
|[179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.md)|I|15 / 2|00b6dc587|已定位 UDP 超时消费者；设备补证|
|[180-LXD_DAEMON_JSON_SECTIONS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/180-LXD_DAEMON_JSON_SECTIONS/SPEC.md)|I|28 / 3|3dfe98ee2|JJB-ARCH-12 · 同行为判读|
|[181-LXD_TAILDROP_FILE_OWNER](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.md)|I|32 / 4|00b6dc587|FIX-08 · 同行为判读|
|[182-LXD_CORE_CLOSE_DEADLINE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/182-LXD_CORE_CLOSE_DEADLINE/SPEC.md)|I|24 / 3|082d3a434|JJB-ARCH-00/FIX-05 · 同行为判读|
|182-LXD_FOREIGN_DIRS|已迁移/消失|5 / 0|6cde14efd|历史目录，追踪后继；JJB-ARCH-00/FIX-05 · 同行为判读|
|[183-LXD_FOREIGN_DIRS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/183-LXD_FOREIGN_DIRS/SPEC.md)|I|20 / 4|3dfe98ee2|JJB-ARCH-12 · 同行为判读|
|[184-CORE_RESTART_RETAINS_INSTANCE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/184-CORE_RESTART_RETAINS_INSTANCE/SPEC.md)|I|18 / 1|de2917c98|logger 修复已吸收，桥接生命周期 M-14/M-16|
|[185-OPENVPN_INLINE_PEM_CR](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/185-OPENVPN_INLINE_PEM_CR/SPEC.md)|I|6 / 2|615e3bc43|尚无对应生产消费者证据，条件式重开|
|[186-TCP_HALF_CLOSE_IDLE_TIMEOUT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/SPEC.md)|I|34 / 1|615e3bc43|与 M-02 语义重叠；保留活流|
|[187-FAST_FAIL](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/187-FAST_FAIL/SPEC.md)|I|49 / 2|71fd21a82|ARCH-05 · 同行为判读|
|188（主题略）|I|14 / 1|615e3bc43|敏感内容或产品扩张，跳过详细研究|
|188（主题略）|已迁移/消失|2 / 0|9fee370d1|敏感内容或产品扩张，跳过详细研究|
|[189-REFUSED_CONNECTIONS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/189-REFUSED_CONNECTIONS/SPEC.md)|I|7 / 3|947f24671|JJB-ARCH-03 · 同行为判读|
|[190-UPSTREAM_1_14_10_REVERTS_WATCH](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/190-UPSTREAM_1_14_10_REVERTS_WATCH/SPEC.md)|O|6 / 0|b52164283|ARCH-07/08 · 同行为判读|
|191（主题略）|I|5 / 3|615e3bc43|敏感内容或产品扩张，跳过详细研究|
|[192-PLATFORM_LOG_ENTRY](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/192-PLATFORM_LOG_ENTRY/SPEC.md)|I|21 / 2|615e3bc43|JJB-ARCH-12 · 同行为判读|
|[193-QUIC_CLIENT_DATAGRAM_ORDER](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.md)|I|11 / 2|41e9c7cc0|精确 module proxy 源已核实，差额见主报告 §8|
|[194-CLASH_API_DELAY_CORE_CONTEXT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/194-CLASH_API_DELAY_CORE_CONTEXT/SPEC.md)|I|9 / 2|615e3bc43|R6 两个回归通过|
|[195-WG_WARP_SESSION_REFUSAL](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/195-WG_WARP_SESSION_REFUSAL/SPEC.md)|I|25 / 8|3adc95969|ARCH-01/FIX-01 · 同行为判读|
|[196-MASQUE_H3_MTU_LIMIT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/196-MASQUE_H3_MTU_LIMIT/SPEC.md)|I|19 / 1|35dee156f|MTU 三层分别计费，M-15|
|[197-MASQUE_PATH_PROBE](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/197-MASQUE_PATH_PROBE/SPEC.md)|I|32 / 0|b5478cff2|后续替代路径宽度探测，M-15|
|[198-TOOLS_ENDPOINT_START](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/198-TOOLS_ENDPOINT_START/SPEC.md)|I|15 / 6|f9e4d2012|定位工具入口和 endpoint owner，待验|
|[199-MASQUE_RESTART_VERSION_MARKS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/199-MASQUE_RESTART_VERSION_MARKS/SPEC.md)|I|6 / 1|3121fe889|JJB 依旧存在顺序差额，待 M-15 验证|
|[200-SOCKS4_UDP_NETWORK](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/200-SOCKS4_UDP_NETWORK/SPEC.md)|I|10 / 0|615e3bc43|宣告能力与运行能力分离，定向验证|
|[201-CACHEFILE_LOST_DATABASE_FLUSH_LOOP](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/201-CACHEFILE_LOST_DATABASE_FLUSH_LOOP/SPEC.md)|I|2 / 0|e5ccab9b7|区分临时失败和永久失效，保留映射回执|
|[202-STATUS_TRAFFIC_AFTER_RESTART](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/202-STATUS_TRAFFIC_AFTER_RESTART/SPEC.md)|I|4 / 0|e1c0f93a2|R6 三轮负流量反例|
|[203-MASQUE_STATUS](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/203-MASQUE_STATUS/SPEC.md)|I|4 / 1|2a0d65f59|新增状态展示，排除|
|[204-MASQUE_HANDSHAKE_DETOUR](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/204-MASQUE_HANDSHAKE_DETOUR/SPEC.md)|S|56 / 17|4f7934930|ARCH-03/FIX-07 · 同行为判读|
|[205-GO_STACK_ZERO_WINDOW_PROBES](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/205-GO_STACK_ZERO_WINDOW_PROBES/SPEC.md)|I|5 / 1|41e9c7cc0|零窗口持续驻留，M-01 协调|
|[206-LXD_DEPRECATED_NO_EXIT](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/206-LXD_DEPRECATED_NO_EXIT/SPEC.md)|I|1 / 1|13cb052cb|LX 自有守护入口，按 JJB 消费再决定|
|[208-LXD_WINDOWS_DATA_OWNER](https://github.com/Leadaxe/sing-box-lx/blob/8a65ac003/SPECS/TASKS/208-LXD_WINDOWS_DATA_OWNER/SPEC.md)|I|1 / 1|3fd4cce2a|LX 独立 daemon 平台入口，外部消费未证|
|209（主题略）|I|2 / 2|1eedf331d|敏感内容或产品扩张，跳过详细研究|
