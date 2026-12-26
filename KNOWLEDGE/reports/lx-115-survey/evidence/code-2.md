# CODE 文件事件 2

[提交目录](commits.md) · [主报告](../JiejieBox-LX-1.15全量修复与架构演进三方对照调查台账.md)

记录第一父差异。符号优先列变动函数或测试，其次列新增调用线索，至多五项。多父提交另查侧线合入点。仅保留任务文档主版本。

|序号/提交|LX 路径|动作/行数|符号/依赖|末态/后继/同补丁|JJB 对照|
|---|---|---|---|---|---|
|736 d9fc75468|protocol/chain/rewrite.go|M +28/−108|run,validatePositions,checkNoRings,checkConflicts,placesConflict…|改 0366fde23|未定位|
|737 0366fde23|box_lx.go|M +23/−6|copyAlignable,warnChainGroups|改 afb5959ce|未定位|
|737 0366fde23|box_lx_detour.go|M +1/−0||改 afb5959ce|未定位|
|737 0366fde23|option/lx_changes.go|M +1/−1||改 afb5959ce|未定位|
|737 0366fde23|protocol/chain/rewrite.go|M +11/−4|checkConflicts|改 afb5959ce|未定位|
|737 0366fde23|protocol/group/urltest_hooks_lx.go|M +2/−2|pickLx|改 afb5959ce|JJB-ARCH-03 protocol/group/selector.go|
|738 afb5959ce|adapter/carrier_lx.go|M +4/−3|RecordCarrier|同 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|adapter/chain_lx.go|M +52/−96|ContextWithChainHop,ContextWithoutChainHop,ContextWithChainDirect,ResolveChainLeaf|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|adapter/endpoint/manager.go|M +1/−8|NewManager,Create|同 6c1b8b3bc ≈6c1b8b3bc|同路径|
|738 afb5959ce|adapter/endpoint/manager_chain_lx.go|D +0/−23|OptionsOf|离 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|adapter/outbound/manager.go|M +0/−20|NewManager,Outbound,Create|改 6c1b8b3bc ≈19b3bd497|同路径|
|738 afb5959ce|adapter/outbound/manager_chain_lx.go|D +0/−63|OptionsOf,AddInternal,RemoveInternal|离 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|box_lx.go|M +211/−11|applyLXOptions,checkDetourExcept,detourNodes,recordFragmentSet,expandLXDetour…|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|box_lx_detour.go|A +143/−0|recordIgnoredUnderDetour,withoutIgnoredUnderDetour,withoutIgnoredDialFields|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|common/lxmtu/graph.go|M +29/−2|Validate,capacityOf,alignOf,alignQUIC|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|common/lxmtu/mode.go|M +7/−0|it,field|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|common/tls/client.go|M +2/−2|parseTLSSpoofOptions,NewClientWithOptions|改 6c1b8b3bc ≈569da02eb|LXPORT-04 同路径|
|738 afb5959ce|common/tls/ktls.go|M +3/−0|ClientHandshake|同 6c1b8b3bc ≈6c1b8b3bc|LXPORT-04 同路径|
|738 afb5959ce|common/tls/lx_detour_lx.go|A +237/−0|lxDetourDecide,lxDetourDecideContext,strippedNode,applied,ReaderReplaceable…|同 6c1b8b3bc ≈6c1b8b3bc|LXPORT-04 common/tls/utls_client.go|
|738 afb5959ce|common/tls/sniff_guard_lx.go|M +35/−3|withoutSniffGuardLx,lxDetourStripConn,sniffGuardShapeLx,sniffGuardConnLx,sniffGuardShapedLx|改 6c1b8b3bc ≈6c1b8b3bc|LXPORT-04 common/tls/utls_client.go|
|738 afb5959ce|common/tls/sniff_guard_utls_lx.go|M +1/−1||改 6c1b8b3bc ≈6c1b8b3bc|LXPORT-04 go.mod|
|738 afb5959ce|constant/chain_lx.go|M +5/−0|chain|同 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|daemon/started_service.pb.go|M +249/−386|GetContent,Reset,String,ProtoMessage,ProtoReflect…|改 6c1b8b3bc ≈19b3bd497|MEM-07 同路径|
|738 afb5959ce|daemon/started_service_chain_lx.go|M +26/−79|GetChains,GetChainStatus,GetChainCloneConfig,chainController,chainOutbound…|改 6c1b8b3bc ≈6c1b8b3bc|MEM-07 daemon/started_service.go|
|738 afb5959ce|daemon/started_service_chain_lx_stub.go|M +3/−8|GetChains,GetChainStatus,SetChainPositionEnabled,GetChainCloneConfig|同 6c1b8b3bc ≈6c1b8b3bc|MEM-07 daemon/started_service.go|
|738 afb5959ce|daemon/started_service_config_lx.go|A +130/−0|effectiveConfig,GetEffectiveConfig,GetOutboundConfig,outboundConfigJSON,findConfigNode|改 6c1b8b3bc ≈6c1b8b3bc|MEM-07 daemon/started_service.go|
|738 afb5959ce|daemon/started_service_config_lx_stub.go|A +20/−0|GetEffectiveConfig,GetOutboundConfig|同 6c1b8b3bc ≈6c1b8b3bc|MEM-07 daemon/started_service.go|
|738 afb5959ce|daemon/started_service_grpc.pb.go|M +80/−41|GetURLViaOutbound,GetChains,GetEffectiveConfig,SetChainPositionEnabled,GetOutboundConfig…|改 6c1b8b3bc ≈19b3bd497|MEM-07 同路径|
|738 afb5959ce|experimental/clashapi/proxies.go|M +1/−1|proxyInfo|改 6c1b8b3bc ≈6c1b8b3bc|同路径|
|738 afb5959ce|experimental/libbox/command_client_chain_lx.go|M +50/−106|Stripped,Positions,GetChains,GetChainStatus,SetChainPositionEnabled…|改 6c1b8b3bc ≈6c1b8b3bc|MEM-07 experimental/libbox/command_server.go|
|738 afb5959ce|option/chain_lx.go|M +65/−17|StripEvasionEnabled,UnmarshalJSON,DescribeSchema,RegisterLXChainRewrite,RewriteLXChains|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|option/lx.go|M +38/−79|UnmarshalJSON,MarshalJSON,DescribeSchema,validateLXMTUAlignMode,ResolveLX…|改 6c1b8b3bc|未定位|
|738 afb5959ce|option/lx_changes.go|A +114/−0|ApplyLXConfigChanges,NewLXEffectiveConfig,Content,Changes|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|option/lx_detour.go|A +391/−0|field,lxDetourStripCatalog,Any,Excepted,UnmarshalJSON…|同 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|protocol/chain/chain.go|M +109/−440|NewOutbound,hopTag,start,resolve,preload…|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|protocol/chain/clone.go|D +0/−338|Type,Tag,Network,Dependencies,touch…|离 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|protocol/chain/conntest_lx.go|M +1/−1|stages|同 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|protocol/chain/hop.go|M +136/−116|newHop,NewHop,Start,Type,Tag…|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|protocol/chain/mtu.go|D +0/−93|applyMTU,capacityBelow,leafCapacity|离 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|protocol/chain/rewrite.go|A +568/−0|HopTag,Rewrite,add,chainOptions,run…|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|protocol/chain/transform.go|D +0/−322|buildStripSet,stripCatalogKeys,describe,buildCloneOptions,leafOptionsMap…|离 6c1b8b3bc ≈6c1b8b3bc|未定位|
|738 afb5959ce|protocol/group/selector.go|M +5/−5|SelectOutbound,DialContext|改 6c1b8b3bc|JJB-ARCH-03 同路径|
|738 afb5959ce|protocol/group/urltest_hooks_lx.go|M +4/−4|pickLx|改 6c1b8b3bc|JJB-ARCH-03 protocol/group/selector.go|
|738 afb5959ce|protocol/group/urltest_penalty_lx.go|M +3/−3|penaltyFailoverDial|改 6c1b8b3bc ≈cfa6f0454|JJB-ARCH-03 protocol/group/selector.go|
|738 afb5959ce|protocol/group/urltest_rr_heal_lx.go|M +2/−2|rrHealRetry|改 6c1b8b3bc ≈cfa6f0454|JJB-ARCH-03 protocol/group/selector.go|
|738 afb5959ce|route/network.go|M +0/−14|ResetNetwork|改 6c1b8b3bc ≈6c1b8b3bc|JJB-ARCH-03 同路径|
|738 afb5959ce|route/reachability_lx.go|M +1/−12|walkReachable,suspendIdleEndpoints|改 6c1b8b3bc|ARCH-05 route/reference.go|
|742 6c1b8b3bc|adapter/actual_outbound_lx.go|A +101/−0|Pick,Load,Picked,RecordPickLx,WithoutActualOutboundLx|同  ≈86cf40bc3|未定位|
|742 6c1b8b3bc|adapter/carrier_lx.go|M +4/−3|RecordCarrier|同  ≈afb5959ce|未定位|
|742 6c1b8b3bc|adapter/chain_lx.go|M +52/−96|ContextWithChainHop,ContextWithoutChainHop,ContextWithChainDirect,ResolveChainLeaf|改 23fa52b7a ≈afb5959ce|未定位|
|742 6c1b8b3bc|adapter/dials_destination_lx.go|A +44/−0|Error,Unwrap,IsDestinationRefusedLx|同 |未定位|
|742 6c1b8b3bc|adapter/dns.go|M +1/−0||改 b62a84483 ≈1831b0e29|同路径|
|742 6c1b8b3bc|adapter/endpoint/manager.go|M +1/−8|NewManager,Create|同  ≈afb5959ce|同路径|
|742 6c1b8b3bc|adapter/endpoint/manager_chain_lx.go|D +0/−23|OptionsOf|离  ≈afb5959ce|未定位|
|742 6c1b8b3bc|adapter/inbound.go|M +3/−0||改 2d568e091 ≈faf57cca4|同路径|
|742 6c1b8b3bc|adapter/outbound/manager.go|M +62/−86|NewManager,Initialize,Start,startOutbounds,sortOutbounds…|改 38cab3be5|同路径|
|742 6c1b8b3bc|adapter/outbound/manager_chain_lx.go|D +0/−63|OptionsOf,AddInternal,RemoveInternal|离  ≈afb5959ce|未定位|
|742 6c1b8b3bc|adapter/outbound/sniff_guard_lx.go|M +18/−0|DialsDestinationLx,newSniffGuardOutbound|改 f3b1e328b ≈0f8798aa6|未定位|
|742 6c1b8b3bc|box.go|M +32/−22|New|改 6f3a8743d ≈1831b0e29|JJB-ARCH-00 同路径|
|742 6c1b8b3bc|box_lx.go|M +211/−11|applyLXOptions,checkDetourExcept,detourNodes,recordFragmentSet,expandLXDetour…|改 9de745a76 ≈afb5959ce|未定位|
|742 6c1b8b3bc|box_lx_detour.go|A +143/−0|recordIgnoredUnderDetour,withoutIgnoredUnderDetour,withoutIgnoredDialFields|改 b7cc4b827 ≈afb5959ce|未定位|
|742 6c1b8b3bc|cmd/sing-box/cmd_api_group_pool_lx.go|A +74/−0|init,runAPIGroupPool,formatPoolFrozen|改 95fb8c1f3|未定位|
|742 6c1b8b3bc|cmd/sing-box/cmd_api_impair_lx.go|A +119/−0|init,readImpairArgument,runAPIImpair|同 |未定位|
|742 6c1b8b3bc|cmd/sing-box/cmd_lxd_lx.go|M +45/−8|init|改 2d45eef05 ≈a3ffdaa16|未定位|
|742 6c1b8b3bc|common/dialer/conntest_lx.go|M +2/−1|resolverNameLx|改 d50f09e9e ≈86cf40bc3|未定位|
|742 6c1b8b3bc|common/dialer/default.go|M +54/−23|NewDefault,DialContext,isLinkScoped,DialParallelInterface,DialParallelNetwork…|改 dce3924c3 ≈1831b0e29|同路径|
|742 6c1b8b3bc|common/dialer/resolve.go|M +42/−42|NewResolveDialer,Upstream,DialParallelInterface,DialContext,DialParallelNetwork…|改 cb61eae75 ≈1831b0e29|同路径|
|742 6c1b8b3bc|common/lxdatagram/batch.go|A +41/−0|BatchReads|同  ≈ff50cf20d|未定位|
|742 6c1b8b3bc|common/lxdatagram/batch_linux.go|A +60/−0|batchReads,Read,Upstream|改 c00f82054 ≈ff50cf20d|未定位|
|742 6c1b8b3bc|common/lxdatagram/batch_other.go|A +9/−0|batchReads|同  ≈ff50cf20d|未定位|
|742 6c1b8b3bc|common/lxmtu/graph.go|M +29/−2|Validate,capacityOf,alignOf,alignQUIC|改 4d8f5124f ≈afb5959ce|未定位|
|742 6c1b8b3bc|common/lxmtu/mode.go|M +7/−0|it,field|改 2d369bfa7 ≈afb5959ce|未定位|
|742 6c1b8b3bc|common/tls/client.go|M +25/−14|parseTLSSpoofOptions,NewClientWithOptions,ListenPacket,dialContext|改 4286dc615|LXPORT-04 同路径|
|742 6c1b8b3bc|common/tls/ech.go|M +109/−56|parseECHClientConfig,parseECHKeys,ClientHandshake,fetchAndHandshake,handshakeConfig…|改 c29237bd4 ≈1831b0e29|LXPORT-04 同路径|
|742 6c1b8b3bc|common/tls/ktls.go|M +3/−0|ClientHandshake|同  ≈afb5959ce|LXPORT-04 同路径|
|742 6c1b8b3bc|common/tls/lx_detour_lx.go|A +237/−0|lxDetourDecide,lxDetourDecideContext,strippedNode,applied,ReaderReplaceable…|同  ≈afb5959ce|LXPORT-04 common/tls/utls_client.go|
|742 6c1b8b3bc|common/tls/sniff_guard_lx.go|M +35/−3|withoutSniffGuardLx,lxDetourStripConn,sniffGuardShapeLx,sniffGuardConnLx,sniffGuardShapedLx|改 a9ed5b201 ≈afb5959ce|LXPORT-04 common/tls/utls_client.go|
|742 6c1b8b3bc|common/tls/sniff_guard_utls_lx.go|M +1/−1||改 a9ed5b201 ≈afb5959ce|LXPORT-04 go.mod|
|742 6c1b8b3bc|common/tls/utls_client.go|M +11/−1|ConnectionState,HandshakeContext|改 b47e01092 ≈1831b0e29|LXPORT-04 同路径|
|742 6c1b8b3bc|common/tlsfragment/conn.go|M +2/−1|Write|改 002490ff4 ≈803c73849|LXPORT-04 同路径|
|742 6c1b8b3bc|common/tlsfragment/conn_lx.go|A +72/−0|init,writeAndWaitAckLx,Close|改 474f5c2f3 ≈803c73849|LXPORT-04 同路径|
|742 6c1b8b3bc|common/trafficcontrol/tracker.go|M +5/−3|newTrackerMetadata|同  ≈faf57cca4|同路径|
|742 6c1b8b3bc|common/trafficcontrol/tracker_lx.go|M +99/−9|SetOutboundManagerLx,displayChainPicksLx,displayChainLx,detourChainPicksLx,detourChainLx…|改 23fa52b7a ≈86cf40bc3|未定位|
|742 6c1b8b3bc|common/urltest/history_lx.go|A +41/−0|DeleteURLTestHistoryNotAfterLx,RestoreURLTestHistoryLx|改 098dc73d1|未定位|
|742 6c1b8b3bc|common/urltest/measure_lx.go|A +25/−0|WithMeasureLx,IsMeasureLx|同  ≈d93e70439|未定位|
|742 6c1b8b3bc|common/urltest/urltest.go|M +11/−0|StoreURLTestHistory,UpdateURLTestHistory,urlTest|同 512c8cf9b|同路径|
|742 6c1b8b3bc|constant/chain_lx.go|M +5/−0|chain|同  ≈afb5959ce|未定位|
|742 6c1b8b3bc|constant/impair_lx.go|A +5/−0||同  ≈87fcebf7d|未定位|
|742 6c1b8b3bc|daemon/started_service.go|M +11/−0|buildInitialConnectionState,applyConnectionEvent,buildTrafficUpdates|改 dce3924c3 ≈faf57cca4|MEM-07 同路径|
|742 6c1b8b3bc|daemon/started_service.pb.go|M +592/−410|GetGroupTag,GetDelay,GetQuarantined,GetConnections,GetConfirmedFailures…|改 5fb636750|MEM-07 同路径|
|742 6c1b8b3bc|daemon/started_service_actual_lx.go|A +50/−0|refreshActualLx,sentActualLx|改 95fb8c1f3|MEM-07 daemon/started_service.go|
|742 6c1b8b3bc|daemon/started_service_chain_lx.go|M +26/−79|GetChains,GetChainStatus,GetChainCloneConfig,chainController,chainOutbound…|改 f455ee096 ≈afb5959ce|MEM-07 daemon/started_service.go|
|742 6c1b8b3bc|daemon/started_service_chain_lx_stub.go|M +3/−8|GetChains,GetChainStatus,SetChainPositionEnabled,GetChainCloneConfig|同  ≈afb5959ce|MEM-07 daemon/started_service.go|
|742 6c1b8b3bc|daemon/started_service_command_lx.go|M +19/−3|GetPool|改 5fb636750 ≈4f152445a|MEM-07 daemon/started_service.go|
|742 6c1b8b3bc|daemon/started_service_config_lx.go|A +130/−0|effectiveConfig,GetEffectiveConfig,GetOutboundConfig,outboundConfigJSON,findConfigNode|改 1c0c76d75 ≈afb5959ce|MEM-07 daemon/started_service.go|
|742 6c1b8b3bc|daemon/started_service_config_lx_stub.go|A +20/−0|GetEffectiveConfig,GetOutboundConfig|同  ≈afb5959ce|MEM-07 daemon/started_service.go|
|742 6c1b8b3bc|daemon/started_service_grpc.pb.go|M +201/−41|GetURLViaOutbound,GetChains,GetEffectiveConfig,SetChainPositionEnabled,GetOutboundConfig…|改 81ca3d63c|MEM-07 同路径|
|742 6c1b8b3bc|daemon/started_service_impair_lx.go|A +82/−0|impairOutbound,impairStatus,SetImpair,ScheduleImpair,GetImpairStatus|同 |MEM-07 daemon/started_service.go|
|742 6c1b8b3bc|daemon/started_service_impair_lx_stub.go|A +23/−0|SetImpair,ScheduleImpair,GetImpairStatus|同  ≈e9000c491|MEM-07 daemon/started_service.go|
|742 6c1b8b3bc|dns/client.go|M +4/−20|beginExchange,questionCache,applyResponseOptions,backgroundRefreshDNS|改 a92ac5c13 ≈1831b0e29|JJB-ARCH-05 同路径|
|742 6c1b8b3bc|dns/router.go|M +29/−21|buildRules,prepareExchange,recordReverseMapping,Exchange,ExchangeAsync…|改 1e0d2e201 ≈1831b0e29|JJB-ARCH-05 同路径|
|742 6c1b8b3bc|dns/transport/fakeip/store_lx.go|M +6/−6|LxStateOf,lxNoteCreate|同  ≈1831b0e29|FIX-04 dns/transport/multiplexer.go|
|742 6c1b8b3bc|dns/transport/local/local_resolved_linux.go|M +17/−8|checkResolved,equal,createResolvedServerSet,shouldUpdateResolvedServerSet|改 b62a84483 ≈1831b0e29|FIX-04 同路径|
|742 6c1b8b3bc|dns/transport/quic/http3.go|M +16/−5|NewHTTP3,newTransport|改 d2467461b ≈1831b0e29|FIX-04 同路径|
|742 6c1b8b3bc|dns/transport_adapter.go|M +2/−2|Dependencies,References|改 38cab3be5 ≈1831b0e29|FIX-04 同路径|
|742 6c1b8b3bc|experimental/cachefile/release_lx.go|M +11/−33|isReleased,startFlushLoop,Release|改 ac7720fcd|JJB-ARCH-07 experimental/cachefile/cache.go|
|742 6c1b8b3bc|experimental/clashapi/proxies.go|M +1/−1|proxyInfo|改 ecf8f51c1 ≈afb5959ce|同路径|
|742 6c1b8b3bc|experimental/libbox/command_client_chain_lx.go|M +50/−106|Stripped,Positions,GetChains,GetChainStatus,SetChainPositionEnabled…|改 a9ed5b201 ≈afb5959ce|MEM-07 experimental/libbox/command_server.go|
|742 6c1b8b3bc|experimental/libbox/command_client_command_lx.go|M +53/−10|Slots,GetPoolState|改 5fb636750 ≈4f152445a|MEM-07 experimental/libbox/command_server.go|
|742 6c1b8b3bc|include/lx_impair.go|A +13/−0|registerImpairOutbound|同  ≈87fcebf7d|未定位|
|742 6c1b8b3bc|include/lx_impair_stub.go|A +22/−0|registerImpairOutbound|同  ≈87fcebf7d|未定位|
|742 6c1b8b3bc|include/registry.go|M +3/−0|OutboundRegistry|改 bddbd4c94 ≈87fcebf7d|同路径|
|742 6c1b8b3bc|lxd/update.go|M +102/−42|runUpdate,checkNewBinary,waitHealthy,isNoRoom,loopbackAdminAddress…|改 281723d3a ≈a3ffdaa16|未定位|
|742 6c1b8b3bc|lxd/update_lowspace.go|A +380/−0|serviceStopStart,stageRoot,stageRoom,runLowSpaceUpdate,finishLowSpaceUpdate…|改 eb03b47ee ≈a3ffdaa16|未定位|
|742 6c1b8b3bc|lxd/update_unix.go|M +33/−0|runCombined,memAvailable,parseMemAvailable,replaceProcess|同  ≈a3ffdaa16|未定位|
|742 6c1b8b3bc|lxd/update_windows.go|M +8/−0|runCombined,memAvailable,replaceProcess|同  ≈a3ffdaa16|未定位|
|742 6c1b8b3bc|option/chain_lx.go|M +65/−17|StripEvasionEnabled,UnmarshalJSON,DescribeSchema,RegisterLXChainRewrite,RewriteLXChains|改 f455ee096 ≈afb5959ce|未定位|
|742 6c1b8b3bc|option/impair_lx.go|A +229/−0|impairOffOr,MarshalJSON,UnmarshalJSON,DescribeSchema,impairOffSchema|同 |未定位|
|742 6c1b8b3bc|option/lx.go|M +46/−80|UnmarshalJSON,MarshalJSON,DescribeSchema,validateLXMTUAlignMode,ResolveLX…|改 2986ea388|未定位|
|742 6c1b8b3bc|option/lx_changes.go|A +114/−0|ApplyLXConfigChanges,NewLXEffectiveConfig,Content,Changes|改 e62853dbb ≈afb5959ce|未定位|
|742 6c1b8b3bc|option/lx_detour.go|A +391/−0|field,lxDetourStripCatalog,Any,Excepted,UnmarshalJSON…|同  ≈afb5959ce|未定位|
|742 6c1b8b3bc|protocol/chain/chain.go|M +109/−440|NewOutbound,hopTag,start,resolve,preload…|改 f06caca43 ≈afb5959ce|未定位|
|742 6c1b8b3bc|protocol/chain/clone.go|D +0/−338|Type,Tag,Network,Dependencies,touch…|离  ≈afb5959ce|未定位|
|742 6c1b8b3bc|protocol/chain/conntest_lx.go|M +1/−1|stages|同  ≈afb5959ce|未定位|
|742 6c1b8b3bc|protocol/chain/hop.go|M +136/−116|newHop,NewHop,Start,Type,Tag…|改 23fa52b7a ≈afb5959ce|未定位|
|742 6c1b8b3bc|protocol/chain/mtu.go|D +0/−93|applyMTU,capacityBelow,leafCapacity|离  ≈afb5959ce|未定位|
|742 6c1b8b3bc|protocol/chain/rewrite.go|A +568/−0|HopTag,Rewrite,add,chainOptions,run…|改 f455ee096 ≈afb5959ce|未定位|
|742 6c1b8b3bc|protocol/chain/transform.go|D +0/−322|buildStripSet,stripCatalogKeys,describe,buildCloneOptions,leafOptionsMap…|离  ≈afb5959ce|未定位|
|742 6c1b8b3bc|protocol/dns/stream_write_lock_lx.go|D +0/−30|NewSerialWriteConn,Write,Upstream|离  ≈1831b0e29|JJB-ARCH-05 dns/router.go|
|742 6c1b8b3bc|protocol/group/conntest_lx.go|M +31/−7|traceGroup,balancedPicked,balancedRetrying,balancedRetried,penaltyResetOnDial…|改 7929087ae|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/reachability_lx.go|A +22/−0|invalidateReachability|同 |ARCH-05 route/reference.go|
|742 6c1b8b3bc|protocol/group/selector.go|M +9/−10|AttachConnection,References,SelectOutbound,DialContext|改 59d7b2e52|JJB-ARCH-03 同路径|
|742 6c1b8b3bc|protocol/group/site_on_open_lx.go|A +46/−0|siteOnOpenLx|改 c227f1e86 ≈075250943|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest.go|M +123/−551|NewURLTest,Start,All,Pool,Mode…|改 e58fda600|JJB-ARCH-03 同路径|
|742 6c1b8b3bc|protocol/group/urltest_balance_lx.go|M +210/−55|newBalancer,pick,pickKeyed,usable,liveSlot…|改 592f734e6|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_failover_lx.go|M +4/−2|failoverCheck,slowerBy|离 7929087ae|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_hooks_lx.go|A +280/−0|initLx,startLx,selectedNowLx,pickLx,dialStartLx…|改 7929087ae|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_penalty_lx.go|M +45/−28|isPathDeadDialError,penaltySiteOnOpen,pathDead,pickForDialNode,moveSelection…|改 6a2f43614|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_pool_lx.go|A +390/−0|rrStart,Pool,Mode,selectBalanced,poolSize…|改 7929087ae|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_rr_errors_lx.go|A +119/−0|rrLocalError,rrActiveRefusal,rrSilence,rrErrnoIn,rrTextIn|改 7a11c20dd ≈1acc12a38|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_rr_fill_lx.go|A +109/−0|onProbeAliveLx,rrFillOnAlive,rrPoolReserve,rrProbeLifted|改 c227f1e86|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_rr_firstbyte_lx.go|A +497/−0|rrClock,rrWatchConn,rrWatch,rrNewWatch,rrDirectLeaf…|改 592f734e6|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_rr_heal_lx.go|A +1456/−0|missed,liveHistory,pause,pausing,pausingLocked…|改 592f734e6|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_rr_queue_lx.go|A +283/−0|rrQueueOf,acquire,ask,withdraw,release…|改 592f734e6|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_rr_run_lx.go|A +318/−0|rrRunBegin,rrRunAnswered,rrRunEnd,rrRunGotAnswer,rrRunManual…|改 592f734e6|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_rr_shift_lx.go|A +880/−0|label,fnvString,fnvBytes,fnvAddr,stickyHashOf…|改 592f734e6|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_rr_status_lx.go|A +70/−0|PoolHeal,rrHealState,rrSlotStates|改 592f734e6|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_rr_track_lx.go|A +822/−0|rrHorizon,rrUnwatched,rrMarkDial,rrInnerDial,rrTime…|改 592f734e6|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_rr_udp_lx.go|A +239/−0|rrHealListen,rrWatchPacket,rrWatchPacketFor,newRRFirstPacketConn,received…|改 592f734e6|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_rr_unverified_lx.go|A +106/−0|mark,unmark,clear,marked,rrMarkUnverified…|同 |JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_selected_lx.go|M +6/−14|Load,Store,path|改 c227f1e86 ≈1831b0e29|JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/group/urltest_tick_lx.go|M +9/−6|testNodesTick|同 |JJB-ARCH-03 protocol/group/selector.go|
|742 6c1b8b3bc|protocol/http/destination_refused_lx.go|A +43/−0|lxDestinationRefused|同 |FIX-06 transport/http/forward.go|
|742 6c1b8b3bc|protocol/impair/control.go|A +233/−0|ImpairSet,ImpairSchedule,ImpairStatus,status,lineStatus…|同 |未定位|
|742 6c1b8b3bc|protocol/impair/model.go|A +856/−0|newLine,values,expSample,setStall,apply…|改 7f29bcbf8|未定位|
|742 6c1b8b3bc|protocol/impair/option.go|A +654/−0|defaultParams,neutralLine,hasLink,varyOff,applyLink…|同 |未定位|
|742 6c1b8b3bc|protocol/impair/outbound.go|A +209/−0|RegisterOutbound,New,Start,describe,connInfoOf…|改 b7cc4b827|未定位|
|742 6c1b8b3bc|protocol/impair/packet.go|A +278/−0|newPacketCore,readLoop,deliverIn,sendOut,writeLoop…|同 |未定位|
|742 6c1b8b3bc|protocol/impair/pump.go|A +205/−0|getPkt,putPkt,newPump,less,push…|同 |未定位|
|742 6c1b8b3bc|protocol/impair/shaper.go|A +294/−0|newResetError,newShaper,realClock,register,unregister…|同 |未定位|
|742 6c1b8b3bc|protocol/impair/stream.go|A +502/−0|push,front,pop,signal,newStreamConn…|改 7f29bcbf8|未定位|
|742 6c1b8b3bc|protocol/impair/units.go|A +110/−0|parseRate,parseDuration,parsePercent,parseQueue|同  ≈87fcebf7d|未定位|
|742 6c1b8b3bc|protocol/masque/dials_destination_lx.go|A +15/−0|DialsDestinationLx|改 e58fda600 ≈2986ea388|ARCH-03/FIX-07 transport/masque/client.go|
|742 6c1b8b3bc|protocol/naive/outbound.go|M +97/−25|RegisterOutbound,NewOutbound,DialContext,InterfaceUpdated,SetKeepIdleConnections…|改 5a39cd6ce ≈1831b0e29|同路径|
|742 6c1b8b3bc|protocol/shadowtls/outbound.go|M +15/−4|NewOutbound|同 |同路径|
|742 6c1b8b3bc|protocol/socks/destination_refused_lx.go|A +67/−0|lxDestinationRefused,lxDestinationRefusedTag,lxSocksDestinationCode,lxReplyCode|同 |未定位|
|742 6c1b8b3bc|protocol/socks/outbound.go|M +5/−3|NewOutbound,DialContext|改 67e6c92cd|同路径|
|742 6c1b8b3bc|protocol/tailscale/endpoint.go|M +4/−4|NewEndpoint,References,HandlePeerDNSQuery|改 512c8cf9b ≈1831b0e29|FIX-08 同路径|
|742 6c1b8b3bc|protocol/trojan/outbound.go|M +0/−5|NewOutbound|同  ≈1831b0e29|同路径|
|742 6c1b8b3bc|protocol/vless/outbound.go|M +0/−5|NewOutbound|改 cabe4b238 ≈1831b0e29|同路径|
|742 6c1b8b3bc|route/conn.go|M +95/−67|NewConnection,NewPacketConnection,deleteURLTestHistory,finishConnectionCopy,connectionCopy…|改 839fefed2|MEM-05 同路径|
|742 6c1b8b3bc|route/conn_halfclose_lx.go|A +64/−0|lxClientFinished,lxNextWriter|同  ≈d93e70439|MEM-05 route/conn_halfclose.go|
|742 6c1b8b3bc|route/conntest_lx.go|M +11/−0|resolveSelectorsLx,deleteURLTestHistoryLx|改 0e2e1f1e5 ≈1831b0e29|MEM-05 route/conn_halfclose.go|
|742 6c1b8b3bc|route/dns.go|M +5/−14|NewDNSConnection,IsClosedOrCanceled,Close|改 7193b8a23 ≈1831b0e29|JJB-ARCH-03 同路径|
|742 6c1b8b3bc|route/group_resolve_lx.go|M +10/−0|resolveOutboundLx,actualOutboundLx|改 a9ed5b201 ≈86cf40bc3|JJB-ARCH-03 route/route.go|
|742 6c1b8b3bc|route/network.go|M +0/−14|ResetNetwork|改 839fefed2 ≈afb5959ce|JJB-ARCH-03 同路径|
|742 6c1b8b3bc|route/reachability_lx.go|M +0/−11|suspendIdleEndpoints|改 2ed825b14 ≈19b3bd497|ARCH-05 route/reference.go|
|742 6c1b8b3bc|route/route.go|M +2/−6|routeConnection,routePacketConnection|改 eac78b8f9|JJB-ARCH-03 同路径|
|742 6c1b8b3bc|service/oomkiller/runtime_limit_lx.go|M +16/−1|nextStateRuntimeLimit,resetDueRuntimeLimit|改 9419bace3 ≈1831b0e29|未定位|
|742 6c1b8b3bc|service/resolved/service.go|M +1/−11|NewConnection|同 ac42c28a4 ≈1831b0e29|同路径|
|742 6c1b8b3bc|transport/v2rayhttpupgrade/client.go|M +16/−2|NewClient,DialContext|改 d2467461b ≈1831b0e29|同路径|
|742 6c1b8b3bc|transport/wireguard/client_bind.go|M +14/−44|NewClientBind,connect,receive,Send,SetReservedForEndpoint…|离 f6cc046fa ≈1831b0e29|ARCH-01/FIX-01 同路径|
|742 6c1b8b3bc|transport/wireguard/device_stack_coalesce_stub_lx.go|A +12/−0|NewCoalescingWriter,Write|离 c2b9ebd5d|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|742 6c1b8b3bc|transport/wireguard/endpoint.go|M +20/−33|Teardown,Rebuild,Start,DialContext,ListenPacket…|离 512c8cf9b|ARCH-01/FIX-01 同路径|
|742 6c1b8b3bc|transport/wireguard/endpoint_close_lx.go|M +10/−4|moment,Lock,Unlock,Close|离 b7cc4b827 ≈c27c61b77|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|742 6c1b8b3bc|transport/wireguard/endpoint_snapshot_lx.go|A +113/−0|dialTunDevice,listenTunDevice,loadAllowedIPs,loadReturnDevice,loadPortAddresses…|离 b7cc4b827|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|742 6c1b8b3bc|transport/wireguard/port.go|M +6/−4|PortAddresses,WritePackets,AttachReturn|离 512c8cf9b|ARCH-01/FIX-01 同路径|
|742 6c1b8b3bc|transport/wireguard/tuning_lx.go|M +7/−1|tuneStandardBind|离 c2b9ebd5d ≈8ba7a22ee|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|743 89d75780a|option/acme.go|M +5/−5||同 1368245f2 ≈1cf53eb4b|同路径|
|743 89d75780a|option/hysteria.go|M +1/−1||同 1368245f2 ≈1cf53eb4b|同路径|
|743 89d75780a|option/hysteria2.go|M +9/−9||同 1368245f2 ≈1cf53eb4b|同路径|
|743 89d75780a|option/openvpn.go|M +20/−20||改 512c8cf9b ≈1cf53eb4b|同路径|
|743 89d75780a|option/route.go|M +1/−1||改 1368245f2 ≈1cf53eb4b|同路径|
|743 89d75780a|option/ssh.go|M +1/−1||同 1368245f2 ≈1cf53eb4b|同路径|
|743 89d75780a|option/tailscale.go|M +1/−1||改 512c8cf9b ≈1cf53eb4b|FIX-08 同路径|
|743 89d75780a|option/tls.go|M +48/−48|ReplaceInboundTLSOptions|改 b47e01092 ≈1cf53eb4b|同路径|
|743 89d75780a|option/types.go|M +17/−0|UnmarshalJSONContext,DescribeSchema|同 1368245f2 ≈1cf53eb4b|同路径|
|743 89d75780a|option/wireguard.go|M +7/−7||改 512c8cf9b ≈1cf53eb4b|ARCH-01/FIX-01 同路径|
|744 8a1da2acd|adapter/platform.go|M +17/−0|UsePlatformAutoRedirect,CreateAutoRedirect,Close,UpdateRouteAddressSet|改 dce3924c3 ≈071056b98|同路径|
|744 8a1da2acd|common/srs/binary.go|M +4/−4|readDefaultRule,writeDefaultRule|改 54e70efc5 ≈071056b98|同路径|
|744 8a1da2acd|common/srs/ip_cidr.go|M +41/−2|readPrefix,ReadPrefix,writePrefix,WritePrefix,WriteRouteAddressSet…|同 f2a06f9e4 ≈071056b98|同路径|
|744 8a1da2acd|daemon/instance.go|M +1/−1|newInstance|改 4391fe167 ≈071056b98|MEM-07 同路径|
|744 8a1da2acd|experimental/boxdd/platform_linux.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 f2a06f9e4 ≈071056b98|同路径|
|744 8a1da2acd|experimental/boxdd/platform_windows.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 f2a06f9e4 ≈071056b98|同路径|
|744 8a1da2acd|experimental/libbox/config.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 4391fe167 ≈071056b98|MEM-07 同路径|
|744 8a1da2acd|experimental/libbox/platform.go|M +14/−0|UsePlatformAutoRedirect,CreateAutoRedirect,JudgeFlow,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 dce3924c3 ≈071056b98|MEM-07 同路径|
|744 8a1da2acd|experimental/libbox/redirect.go|A +121/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 84bb48615 ≈071056b98|MEM-07 同路径|
|744 8a1da2acd|experimental/libbox/redirect_linux.go|A +153/−0|NewAutoRedirectService,Close,UpdateRouteAddressSet,JudgeFlow,NewConnectionEx…|改 e0699dd83 ≈071056b98|MEM-07 同路径|
|744 8a1da2acd|experimental/libbox/redirect_stub.go|A +9/−0|NewAutoRedirectService|改 f2a06f9e4 ≈071056b98|MEM-07 同路径|
|744 8a1da2acd|experimental/libbox/service.go|M +74/−0|Close,UsePlatformAutoRedirect,CreateAutoRedirect,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 dce3924c3 ≈071056b98|MEM-07 同路径|
|744 8a1da2acd|option/tun.go|M +1/−0||改 839fefed2 ≈071056b98|同路径|
|744 8a1da2acd|protocol/tun/inbound.go|M +112/−88|RegisterInbound,NewInbound,Start,routeAddressSetPrefixes,JudgeFlow…|改 839fefed2|ARCH-02 同路径|
|744 8a1da2acd|protocol/tun/redirect_platform_linux.go|A +96/−0|newPlatformAutoRedirect,Start,routeAddressSetFileDescriptor,UpdateRouteAddressSet,Close|改 0490646cd ≈071056b98|ARCH-02 同路径|
|744 8a1da2acd|protocol/tun/redirect_platform_other.go|A +12/−0|newPlatformAutoRedirect|同 f2a06f9e4 ≈071056b98|ARCH-02 同路径|
|745 3cb86e6e0|protocol/anytls/client_metadata.go|D +0/−64|sessionClientOf,rewriteClientMetadata|离 805ae8e05 ≈0797627d7|未定位|
|745 3cb86e6e0|protocol/anytls/inbound.go|M +11/−9|NewInbound|改 805ae8e05 ≈0797627d7|同路径|
|745 3cb86e6e0|protocol/anytls/outbound.go|M +15/−38|NewOutbound,Start,createProxy,DialContext|改 67fc1daef ≈0797627d7|同路径|
|746 54e70efc5|common/ipset/set.go|A +149/−0|FromIPSet,FromRanges,Ranges4,Ranges6,Contains…|改 a6efc86ae ≈9018ba8aa|同路径|
|746 54e70efc5|common/srs/binary.go|M +86/−46|Read,Write,readRule,writeRule,readDefaultRule…|改 5d57fee00 ≈9018ba8aa|同路径|
|746 54e70efc5|common/srs/ip_set.go|M +63/−38|readIPSet,readIPSetAddr,writeIPSet,writeIPSetAddr|同 726fda60f ≈9018ba8aa|同路径|
|746 54e70efc5|common/srs/mmap.go|A +403/−0|writeMatcher,writeAdGuardMatcher,writeIPSet,WriteMmap,size…|同 726fda60f ≈9018ba8aa|同路径|
|746 54e70efc5|common/srs/mmap_stub.go|A +13/−0|mmapFile|同 726fda60f ≈9018ba8aa|同路径|
|746 54e70efc5|common/srs/mmap_unix.go|A +20/−0|mmapFile|同 726fda60f ≈9018ba8aa|同路径|
|746 54e70efc5|option/rule_set.go|M +3/−4||改 0792e2135 ≈9018ba8aa|同路径|
|746 54e70efc5|route/rule/rule_item_cidr.go|M +4/−3|NewIPCIDRItem,NewRawIPCIDRItem|改 5d57fee00 ≈9018ba8aa|JJB-ARCH-03 同路径|
|746 54e70efc5|route/rule/rule_set.go|M +1/−1|extractIPSetFromRule|改 726fda60f ≈9018ba8aa|JJB-ARCH-03 同路径|
|746 54e70efc5|route/rule/rule_set_local.go|M +1/−2|reloadFile|改 a6efc86ae ≈9018ba8aa|JJB-ARCH-03 同路径|
|746 54e70efc5|route/rule/rule_set_mmap_ios.go|A +44/−0|mmapRuleSet,writeAndMmapRuleSet|改 a6efc86ae ≈9018ba8aa|JJB-ARCH-03 同路径|
|746 54e70efc5|route/rule/rule_set_mmap_stub.go|A +14/−0|mmapRuleSet|改 a6efc86ae ≈9018ba8aa|JJB-ARCH-03 同路径|
|746 54e70efc5|route/rule/rule_set_remote.go|M +1/−1|loadBytes|改 a6efc86ae ≈9018ba8aa|JJB-ARCH-03 同路径|
|747 e13830aa0|adapter/experimental.go|M +1/−0|Flush|同 9448fbcf2 ≈d4906b8c5|同路径|
|747 e13830aa0|dns/transport/fakeip/store.go|M +1/−4|Create|改 e58fda600 ≈d4906b8c5|FIX-04 同路径|
|747 e13830aa0|experimental/cachefile/cache.go|M +74/−54|New,Start,startCacheCleanup,start,resetDB|改 e58fda600 ≈d4906b8c5|JJB-ARCH-07 同路径|
|747 e13830aa0|experimental/cachefile/dns_cache.go|M +44/−91|StoreDNS,LoadDNSCache,queueDNSCacheSave,flushPendingDNSCache,flushPendingDNSCacheWith…|改 9448fbcf2 ≈d4906b8c5|JJB-ARCH-07 同路径|
|747 e13830aa0|experimental/cachefile/fakeip.go|M +87/−66|FakeIPMetadata,deleteFakeIPRange,queueFakeIP,putFakeIP,FakeIPLoad…|改 555014645 ≈d4906b8c5|JJB-ARCH-07 同路径|
|747 e13830aa0|experimental/cachefile/pending.go|A +152/−0|newPendingWrites,enqueueLocked,loopFlush,Flush,writePending…|改 8a2dd9300 ≈d4906b8c5|JJB-ARCH-07 同路径|
|747 e13830aa0|experimental/cachefile/rdrc.go|M +30/−68|RDRCTimeout,LoadRDRC,queueRDRC|同 e58fda600 ≈d4906b8c5|JJB-ARCH-07 同路径|
|747 e13830aa0|option/experimental.go|M +16/−8|import|改 9448fbcf2 ≈d4906b8c5|同路径|
|747 e13830aa0|service/oomkiller/service.go|M +1/−1|startTimer|改 839fefed2 ≈d4906b8c5|同路径|
|747 e13830aa0|service/oomkiller/timer.go|M +12/−3|newAdaptiveTimer,poll,belowTrigger,releaseMemory|改 839fefed2 ≈d4906b8c5|同路径|
|747 e13830aa0|service/oomkiller/timer_darwin.go|M +1/−4|releaseMemory|同 9448fbcf2 ≈d4906b8c5|未定位|
|748 67fc1daef|protocol/anytls/outbound.go|M +13/−1|RegisterOutbound,MultiplexEnabled,InterfaceUpdated,CloseIdleConnections|改 512c8cf9b ≈cd7b85f4f|同路径|
|749 512c8cf9b|adapter/endpoint.go|M +6/−0|OnDemand,SetKeepIdleConnections|同 e58fda600 ≈8d035c948|同路径|
|749 512c8cf9b|common/urltest/urltest.go|M +2/−0|URLTest|改 f9f50220b ≈8d035c948|同路径|
|749 512c8cf9b|option/openconnect.go|M +1/−0||同 f9f50220b ≈8d035c948|同路径|
|749 512c8cf9b|option/openvpn.go|M +1/−0||改 1368245f2 ≈8d035c948|同路径|
|749 512c8cf9b|option/tailscale.go|M +1/−0||改 bddbd4c94 ≈8d035c948|FIX-08 同路径|
|749 512c8cf9b|option/wireguard.go|M +1/−0||改 1368245f2 ≈8d035c948|ARCH-01/FIX-01 同路径|
|749 512c8cf9b|protocol/anytls/outbound.go|M +5/−1|InterfaceUpdated,SetKeepIdleConnections|同 805ae8e05 ≈8d035c948|同路径|
|749 512c8cf9b|protocol/openconnect/client.go|M +58/−4|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 d319942c0 ≈8d035c948|同路径|
|749 512c8cf9b|protocol/openvpn/client.go|M +58/−4|NewClientEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 d319942c0 ≈8d035c948|同路径|
|749 512c8cf9b|protocol/tailscale/endpoint.go|M +150/−0|NewEndpoint,postStart,watchState,InterfaceUpdated,OnDemand…|改 d319942c0 ≈8d035c948|FIX-08 同路径|
|749 512c8cf9b|protocol/tailscale/port.go|M +1/−0|WritePackets|改 d319942c0 ≈8d035c948|FIX-08 同路径|
|749 512c8cf9b|protocol/wireguard/endpoint.go|M +11/−0|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections|改 d319942c0 ≈8d035c948|ARCH-01/FIX-01 同路径|
|749 512c8cf9b|route/reference.go|M +62/−8|NewReferenceManager,Start,update,applyKeepIdle|改 398538b9e ≈8d035c948|ARCH-05 同路径|
|749 512c8cf9b|transport/wireguard/endpoint.go|M +65/−14|Start,DialContext,ListenPacket,SetIdle,resume…|离 d319942c0 ≈ce4f96db8|ARCH-01/FIX-01 同路径|
|749 512c8cf9b|transport/wireguard/port.go|M +2/−1|PortMTU|离 77a05b927 ≈8d035c948|ARCH-01/FIX-01 同路径|
|750 dce3924c3|adapter/platform.go|M +5/−5||改 f2a06f9e4 ≈e4ae5cc64|同路径|
|750 dce3924c3|common/dialer/default.go|M +2/−2|dialAttribution|改 839fefed2 ≈e4ae5cc64|同路径|
|750 dce3924c3|common/process/searcher_darwin_shared.go|M +33/−22|find,parseDarwinConnectionEntry|同 b49b5a589 ≈e4ae5cc64|同路径|
|750 dce3924c3|common/process/searcher_linux.go|M +2/−2|FindProcessInfo|改 5335d4d98 ≈e4ae5cc64|同路径|
|750 dce3924c3|common/process/searcher_windows.go|M +35/−4|Close,getServiceDLLPath|改 fbc22500c ≈e4ae5cc64|同路径|
|750 dce3924c3|daemon/started_service.go|M +4/−2|buildConnectionProto|改 4391fe167 ≈e4ae5cc64|MEM-07 同路径|
|750 dce3924c3|experimental/clashapi/connections.go|M +4/−4|MarshalJSON|同 b49b5a589 ≈e4ae5cc64|同路径|
|750 dce3924c3|experimental/libbox/connection_owner_darwin.go|M +5/−2|FindConnectionOwner|改 b49b5a589 ≈e4ae5cc64|MEM-07 同路径|
|750 dce3924c3|experimental/libbox/oom_report.go|M +4/−4|buildOOMConnection|改 b49b5a589 ≈e4ae5cc64|MEM-07 同路径|
|750 dce3924c3|experimental/libbox/platform.go|M +9/−0|SetProcessPaths,ProcessPaths|改 b62a84483 ≈e4ae5cc64|MEM-07 同路径|
|750 dce3924c3|experimental/libbox/service.go|M +8/−4|FindConnectionOwner|改 b62a84483 ≈e4ae5cc64|MEM-07 同路径|
|750 dce3924c3|route/process_cache.go|M +7/−6|searchProcessInfo|改 e58fda600 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|750 dce3924c3|route/rule/rule_item_package_name.go|M +2/−2|NewPackageNameItem|同 b49b5a589 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|750 dce3924c3|route/rule/rule_item_package_name_regex.go|M +2/−2|NewPackageNameRegexItem|同 b49b5a589 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|750 dce3924c3|route/rule/rule_item_process_name.go|M +5/−2|NewProcessItem|改 b49b5a589 ≈eff903cb0|JJB-ARCH-03 同路径|
|750 dce3924c3|route/rule/rule_item_process_path.go|M +3/−6|Match|改 b49b5a589 ≈eff903cb0|JJB-ARCH-03 同路径|
|750 dce3924c3|route/rule/rule_item_process_path_regex.go|M +3/−2|NewProcessPathRegexItem|同 b49b5a589 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|750 dce3924c3|service/powerreport/record.go|M +1/−1||同 b49b5a589 ≈e4ae5cc64|同路径|
|750 dce3924c3|service/resolved/resolve1.go|M +6/−6|createMetadata,log,logRequest|改 a92ac5c13 ≈e4ae5cc64|同路径|
|751 5335d4d98|common/process/searcher_linux.go|M +20/−15|FindProcessInfo,resolveSocketByNetlink,findProcessPath,findProcessPaths,buildProcessPaths|改 b49b5a589 ≈c896a3dfa|同路径|
|752 398538b9e|route/reference.go|M +0/−5|update|改 197e73054 ≈9e81e3361|ARCH-05 同路径|
|753 839fefed2|adapter/network.go|M +1/−0|ReleaseMemory|改 84bb48615 ≈ab0e167c1|同路径|
|753 839fefed2|common/dialer/default.go|M +15/−12|NewDefault|改 3f5816f6e ≈ab0e167c1|同路径|
|753 839fefed2|common/listener/listener_udp.go|M +1/−0|DialContext|改 bce809172 ≈1f18ded09|同路径|
|753 839fefed2|common/listener/socket_buffer_bsd.go|A +20/−0|import,OnceValue,SysctlUint32,sbreserve|同 cfcc6f226 ≈ab0e167c1|同路径|
|753 839fefed2|common/listener/socket_buffer_other.go|A +11/−0|UDPSocketBufferSize|同 cfcc6f226 ≈ab0e167c1|同路径|
|753 839fefed2|constant/network.go|M +4/−1|const|改 3fdfb55d1 ≈6d4100a29|同路径|
|753 839fefed2|experimental/deprecated/constants.go|M +10/−0||改 b77aa8c97 ≈ab0e167c1|同路径|
|753 839fefed2|experimental/libbox/setup.go|M +1/−1|ReloadSetupOptions|改 cfcc6f226 ≈ab0e167c1|MEM-07 同路径|
|753 839fefed2|option/tun.go|M +3/−1||改 f2a06f9e4 ≈ab0e167c1|同路径|
|753 839fefed2|protocol/tun/inbound.go|M +27/−3|NewInbound,Start|改 bddbd4c94 ≈ab0e167c1|ARCH-02 同路径|
|753 839fefed2|route/conn.go|M +121/−27|CloseAll,NewConnection,NewPacketConnection,packetConnectionCopy,Attach…|改 2d568e091 ≈ab0e167c1|MEM-05 同路径|
|753 839fefed2|route/network.go|M +10/−0|FlushSystemDNSCache,ReleaseMemory|改 84bb48615 ≈ab0e167c1|JJB-ARCH-03 同路径|
|753 839fefed2|route/splice.go|A +321/−0|unwrapSpliceTarget,spliceClose,spliceConnection,unwrapSpliceSource,takeCached…|同 cfcc6f226 ≈ab0e167c1|JJB-ARCH-03 同路径|
|753 839fefed2|service/oomkiller/promote.go|M +3/−3|PromoteDraft,draftNotable,promoteDirectory|同 cfcc6f226 ≈ab0e167c1|同路径|
|753 839fefed2|service/oomkiller/recorder.go|M +1/−1|WriteReport|改 cfcc6f226 ≈ab0e167c1|同路径|
|753 839fefed2|service/oomkiller/service.go|M +13/−3|NewService,MemoryPressure,startTimer|改 d319942c0 ≈ab0e167c1|同路径|
|753 839fefed2|service/oomkiller/timer.go|M +101/−13|buildTimerConfig,newAdaptiveTimer,poll,resetDue,releaseIdleMemory…|改 e58fda600 ≈ab0e167c1|同路径|
|754 d319942c0|include/openconnect_stub.go|M +0/−3||同 f19d29f65 ≈ea1d4fbac|同路径|
|754 d319942c0|include/openvpn_stub.go|M +0/−6||同 f19d29f65 ≈ea1d4fbac|同路径|
|754 d319942c0|protocol/openconnect/client.go|M +12/−10|NewEndpoint,Start|改 77a05b927 ≈ea1d4fbac|同路径|
|754 d319942c0|protocol/openvpn/client.go|M +12/−10|NewClientEndpoint,Start|改 77a05b927 ≈ea1d4fbac|同路径|
|754 d319942c0|protocol/openvpn/server.go|M +12/−9|NewServerEndpoint,validateServerTopology,Start|改 77a05b927 ≈ea1d4fbac|同路径|
|754 d319942c0|protocol/tailscale/certificate.go|M +1/−1||改 f19d29f65 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/certificate_provider.go|M +1/−1||改 e58fda600 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/dns_transport.go|M +1/−1||改 b62a84483 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/endpoint.go|M +32/−139|NewEndpoint,Start,postStart,DialContext,listenPacketWithAddress…|改 bddbd4c94 ≈383b046cb|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/hostinfo_tvos.go|M +1/−1||离 f19d29f65 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/ping.go|M +1/−1||改 77a6cc696 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/port.go|M +1/−1||改 bddbd4c94 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/status.go|M +1/−1||改 77a6cc696 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/taildrop.go|M +1/−1||改 f6cc046fa ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/taildrop_send.go|M +1/−1||改 f6cc046fa ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tailssh/recording.go|M +1/−1||离 3e6a65787 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tailssh/server.go|M +1/−1||改 3e6a65787 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tailssh/server_helper_unix.go|M +1/−1||改 3e6a65787 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tailssh/server_helper_windows.go|M +1/−1||改 3e6a65787 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tailssh/session.go|M +1/−1||改 f19d29f65 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tailssh/session_android.go|M +1/−1||改 f19d29f65 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tailssh/session_ios.go|M +1/−1||同 f19d29f65 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tailssh/session_platform.go|M +1/−1||改 f19d29f65 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tailssh/session_unix.go|M +1/−1||改 f19d29f65 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tailssh/session_windows.go|M +1/−1||改 f19d29f65 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tailssh/switch_user_linux.go|M +1/−1||同 f19d29f65 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tailssh/switch_user_other.go|M +1/−1||同 f19d29f65 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tailssh/user.go|M +1/−1||改 3e6a65787 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tailssh/user_android.go|M +1/−1||改 f19d29f65 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tailssh/user_unix.go|M +1/−1||改 f19d29f65 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tailssh/user_windows.go|M +1/−1||改 f19d29f65 ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tun_device_unix.go|M +1/−1||离 f6cc046fa ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/tailscale/tun_device_windows.go|M +1/−1||离 f6cc046fa ≈ea1d4fbac|FIX-08 同路径|
|754 d319942c0|protocol/wireguard/endpoint.go|M +5/−1|NewEndpoint,Start|改 bddbd4c94 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|754 d319942c0|service/derp/service.go|M +1/−1||改 bddbd4c94 ≈ea1d4fbac|同路径|
|754 d319942c0|service/oomkiller/service.go|M +8/−0|NewService,MemoryPressure|改 9448fbcf2 ≈ea1d4fbac|同路径|
|754 d319942c0|transport/openconnect/device.go|M +31/−17|NewDevice,newStack|离 77a05b927 ≈383b046cb|未定位|
|754 d319942c0|transport/openconnect/device_stack.go|M +44/−269|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 77a05b927 ≈ea1d4fbac|未定位|
|754 d319942c0|transport/openconnect/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 f19d29f65 ≈ea1d4fbac|未定位|
|754 d319942c0|transport/openconnect/device_system_stack.go|M +1/−7|newSystemStackDevice|离 77a05b927 ≈383b046cb|未定位|
|754 d319942c0|transport/openvpn/device.go|M +31/−17|NewDevice,newStack|离 77a05b927 ≈383b046cb|未定位|
|754 d319942c0|transport/openvpn/device_stack.go|M +41/−266|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 77a05b927 ≈ea1d4fbac|未定位|
|754 d319942c0|transport/openvpn/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 f19d29f65 ≈ea1d4fbac|未定位|
|754 d319942c0|transport/openvpn/device_system_stack.go|M +1/−7|newSystemStackDevice|离 77a05b927 ≈383b046cb|未定位|
|754 d319942c0|transport/wireguard/device.go|M +26/−5|NewDevice,newStack,deviceAddresses|离 e3a18e5c7 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|754 d319942c0|transport/wireguard/device_stack.go|M +58/−239|DialContext,bindAddress,SetDevice,File,Read…|离 e3a18e5c7 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|754 d319942c0|transport/wireguard/device_stack_gonet.go|D +0/−74|DialTCPWithBind|离 f19d29f65 ≈ea1d4fbac|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|754 d319942c0|transport/wireguard/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 f19d29f65 ≈ea1d4fbac|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|754 d319942c0|transport/wireguard/device_system.go|M +1/−16|newSystemDevice|离 e3a18e5c7 ≈383b046cb|ARCH-01/FIX-01 同路径|
|754 d319942c0|transport/wireguard/device_system_stack.go|M +68/−192|newSystemStackDevice,Write,Close,writeStack,isLocalDestination…|离 e3a18e5c7 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|754 d319942c0|transport/wireguard/endpoint.go|M +17/−11|NewEndpoint,Initialize,Close|离 ea1942add ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|755 bddbd4c94|adapter/router.go|M +4/−8|JudgeFlow|改 9b479c68d ≈3adaf962a|同路径|
|755 bddbd4c94|cmd/sing-box/cmd_generate_tailcat.go|A +42/−0|init,generateTailcatKey|同 9355cdcad ≈0dc59c075|同路径|
|755 bddbd4c94|constant/proxy.go|M +3/−0|ProxyDisplayName|改 77a05b927 ≈0dc59c075|同路径|
|755 bddbd4c94|include/registry.go|M +2/−0|InboundRegistry,OutboundRegistry|改 77a05b927 ≈0dc59c075|同路径|
|755 bddbd4c94|include/tailscale.go|M +10/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 9355cdcad ≈0dc59c075|FIX-08 同路径|
|755 bddbd4c94|include/tailscale_stub.go|M +14/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 9355cdcad ≈0dc59c075|FIX-08 同路径|
|755 bddbd4c94|option/tailcat.go|A +74/−0|MarshalJSON,UnmarshalJSON,DescribeSchema|改 9355cdcad ≈0dc59c075|同路径|
|755 bddbd4c94|option/tailscale.go|M +2/−0||改 1368245f2 ≈0dc59c075|FIX-08 同路径|
|755 bddbd4c94|protocol/openconnect/endpoint.go|M +1/−1|judgeOpenConnectFlow|改 9b479c68d ≈3adaf962a|同路径|
|755 bddbd4c94|protocol/openvpn/endpoint.go|M +1/−1|judgeOpenVPNFlow|改 9b479c68d ≈4b95aeefe|同路径|
|755 bddbd4c94|protocol/tailscale/endpoint.go|M +13/−135|Start,start,listenPacket,postStart|改 ea1942add ≈0dc59c075|FIX-08 同路径|
|755 bddbd4c94|protocol/tailscale/port.go|M +1/−1|JudgeFlow|改 77a05b927 ≈3adaf962a|FIX-08 同路径|
|755 bddbd4c94|protocol/tailscale/system_binding.go|A +149/−0|newSystemBinding,hooks,watch|离 9355cdcad ≈0dc59c075|FIX-08 同路径|
|755 bddbd4c94|protocol/tailscale/tailcat_derp.go|A +171/−0|newTailcatDERP,start,resolve,fetchMap,staleOr…|改 d04ad1b50 ≈0dc59c075|FIX-08 同路径|
|755 bddbd4c94|protocol/tailscale/tailcat_disco.go|A +101/−0|isTailcatMeowPacket,isTailcatMeowedPacket,encodeTailcatMeowPing,encodeTailcatMeowed,parseTailcatMeowPing…|离 9355cdcad ≈0dc59c075|FIX-08 同路径|
|755 bddbd4c94|protocol/tailscale/tailcat_inbound.go|A +249/−0|RegisterTailcatInbound,NewTailcatInbound,PublicKey,UserPublicKeys,References…|改 e58fda600 ≈4b95aeefe|FIX-08 同路径|
|755 bddbd4c94|protocol/tailscale/tailcat_key.go|A +74/−0|NewTailcatPrivateKey,TailcatPublicKey,TailcatDiscoPrivateKey,DecodeTailcatKey,EncodeTailcatKey…|改 9355cdcad ≈0dc59c075|FIX-08 同路径|
|755 bddbd4c94|protocol/tailscale/tailcat_node.go|A +639/−0|newTailcatNode,buildFilter,start,close,selfNode…|改 f6cc046fa ≈0dc59c075|FIX-08 同路径|
|755 bddbd4c94|protocol/tailscale/tailcat_outbound.go|A +438/−0|RegisterTailcatOutbound,NewTailcatOutbound,Start,closeNodeLocked,acquire…|改 9355cdcad ≈0dc59c075|FIX-08 同路径|
|755 bddbd4c94|protocol/tun/inbound.go|M +1/−1|JudgeFlow|改 077fb504c ≈c07264ab1|ARCH-02 同路径|
|755 bddbd4c94|protocol/wireguard/endpoint.go|M +1/−1|JudgeFlow|改 eac78b8f9 ≈3adaf962a|ARCH-01/FIX-01 同路径|
|755 bddbd4c94|service/derp/service.go|M +40/−0|NewService,Start|改 e58fda600 ≈0dc59c075|同路径|
|757 fbc22500c|common/process/searcher_windows.go|M +1/−1|Close|改 b49b5a589 ≈0b0b9e884|同路径|
|758 0792e2135|option/rule.go|M +2/−2||改 5d57fee00 ≈66019b502|同路径|
|758 0792e2135|option/rule_dns.go|M +2/−2||改 5d57fee00 ≈66019b502|同路径|
|758 0792e2135|option/rule_set.go|M +2/−2||改 5d57fee00 ≈66019b502|同路径|
|758 0792e2135|schema/generator.go|M +33/−14|Describe,FlattenStruct,taggedFieldNode|改 5d57fee00 ≈66019b502|同路径|
|758 0792e2135|schema/schema.go|M +33/−0|DurationNode,IPAddressNode,IPPrefixNode,IPAddressOrPrefixNode|同 3574b41fa ≈66019b502|同路径|
|759 62230c9f9|common/sniff/dns.go|M +65/−19|StreamDomainNameQuery,DomainNameQuery,verifyDNSQueryHeader|同 375840ae6 ≈55167590a|同路径|
|760 077fb504c|protocol/tun/inbound.go|M +3/−0|routeAddressSetPrefixes|改 84bb48615 ≈18faa1fe5|ARCH-02 同路径|
|761 d2467461b|common/badhttp/badhttp.go|A +36/−0|ReadRequest,URLSetPath,ParseBasicAuth,SourceAddress,ForwardedSource|改 a7a422513 ≈736f6d227|同路径|
|761 d2467461b|common/httpclient/http3_transport.go|M +20/−15|newHTTP3RoundTripper,markH3Broken,NewQUICConfig|改 ea7b6f2f3 ≈736f6d227|ARCH-06 同路径|
|761 d2467461b|common/sniff/http.go|M +2/−2|ReadRequest,NewReader|同 a7a422513 ≈736f6d227|同路径|
|761 d2467461b|dns/transport/https.go|M +2/−2|NewHTTPS|改 a7a422513 ≈736f6d227|FIX-04 同路径|
|761 d2467461b|dns/transport/quic/http3.go|M +2/−2|NewHTTP3|改 a7a422513 ≈736f6d227|FIX-04 同路径|
|761 d2467461b|include/quic.go|M +1/−0||改 77a05b927 ≈736f6d227|同路径|
|761 d2467461b|option/http.go|M +54/−17|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext,unmarshalHTTPClientVersionOptions,unmarshalHTTPVersionOptions…|改 a7a422513 ≈736f6d227|同路径|
|761 d2467461b|option/simple.go|M +85/−3|Versions,MarshalJSON,UnmarshalJSONContext,DescribeSchema|改 a7a422513 ≈736f6d227|同路径|
|761 d2467461b|protocol/http/inbound.go|M +80/−22|NewInbound,Start,startHTTP3,NewConnection|改 77a05b927|FIX-06 同路径|
|761 d2467461b|protocol/http/outbound.go|M +101/−18|RegisterOutbound,NewOutbound,MultiplexEnabled,InterfaceUpdated,Start|改 77a05b927|FIX-06 同路径|
|761 d2467461b|protocol/http/quic/inbound_init.go|A +111/−0|init,SendDatagram,Close|离 77a05b927 ≈736f6d227|FIX-06 transport/http/forward.go|
|761 d2467461b|protocol/hysteria2/realm.go|M +2/−2|NewRealmService|改 a7a422513 ≈736f6d227|同路径|
|761 d2467461b|protocol/mixed/inbound.go|M +28/−27|NewInbound,Start,newConnection|改 5c03f548d|同路径|
|761 d2467461b|protocol/naive/inbound.go|M +3/−3|ServeHTTP|改 a7a422513 ≈736f6d227|同路径|
|761 d2467461b|service/ssmapi/api.go|M +2/−2|Route|同 a7a422513 ≈736f6d227|同路径|
|761 d2467461b|transport/http/capsule.go|A +402/−0|readVarint,decodeVarint,varintLen,putVarint,readDatagramCapsule…|改 77a05b927 ≈736f6d227|FIX-06 同路径|
|761 d2467461b|transport/http/client.go|A +403/−0|NewClient,ResolveVersion,MultiplexEnabled,http3Available,markHTTP3Broken…|改 77a05b927 ≈736f6d227|FIX-06 同路径|
|761 d2467461b|transport/http/client_h2.go|A +127/−0|acquireHTTP2,connectHTTP2,roundTripHTTP2,connectAndClose|改 77a05b927 ≈736f6d227|FIX-06 同路径|
|761 d2467461b|transport/http/client_h3.go|A +331/−0|init,newHTTP3Client,acquire,openStream,DialContext…|改 77a05b927 ≈736f6d227|FIX-06 同路径|
|761 d2467461b|transport/http/connect_udp.go|A +178/−0|parseConnectUDPTarget,connectUDPURL,requestIsConnectUDP,serveConnectUDP,connectUDPHTTP1…|改 77a05b927 ≈736f6d227|FIX-06 同路径|
|761 d2467461b|transport/http/extended_connect.go|A +14/−0|init|离 baef0da9c ≈736f6d227|FIX-06 transport/http/client.go|
|761 d2467461b|transport/http/forward.go|A +250/−0|closed,readResponse,closeErr,openUpstream,serveForward…|改 77a05b927 ≈736f6d227|FIX-06 同路径|
|761 d2467461b|transport/http/header.go|A +82/−0|〔略〕|同 a7a422513 ≈736f6d227|FIX-06 同路径|
|761 d2467461b|transport/http/reader.go|A +65/−0|NewReader,setLimit,cachedConn,Read|同 a7a422513 ≈736f6d227|FIX-06 同路径|
|761 d2467461b|transport/http/server.go|A +124/−0|NewServer,ServeConnection,HTTP3Handler,finishConnection|改 77a05b927 ≈736f6d227|FIX-06 同路径|
|761 d2467461b|transport/http/server_conn.go|A +173/−0|serve,serveRequest,serveConnect,reject,rejectAndClose…|改 77a05b927 ≈736f6d227|FIX-06 同路径|
|761 d2467461b|transport/http/server_h2.go|A +277/−0|isHTTP2Preface,ConnectionState,serveHTTP2,ServeHTTP,serveConnect…|改 77a05b927 ≈736f6d227|FIX-06 同路径|
|761 d2467461b|transport/http/stream_conn.go|A +108/−0|Read,Write,wrapError,CloseWrite,Close…|离 ea7b6f2f3 ≈736f6d227|FIX-06 同路径|
|761 d2467461b|transport/v2raygrpclite/server.go|M +2/−2|ServeHTTP|改 a7a422513 ≈736f6d227|同路径|
|761 d2467461b|transport/v2rayhttp/client.go|M +2/−2|NewClient|改 a7a422513 ≈736f6d227|同路径|
|761 d2467461b|transport/v2rayhttp/server.go|M +2/−2|ServeHTTP|改 ea7b6f2f3 ≈736f6d227|同路径|
|761 d2467461b|transport/v2rayhttpupgrade/client.go|M +2/−2|NewClient|改 a7a422513 ≈736f6d227|同路径|
|761 d2467461b|transport/v2rayhttpupgrade/server.go|M +2/−2|ServeHTTP|同 a7a422513 ≈736f6d227|同路径|
|761 d2467461b|transport/v2raywebsocket/client.go|M +2/−2|NewClient|改 e58fda600 ≈736f6d227|同路径|
|761 d2467461b|transport/v2raywebsocket/server.go|M +2/−2|ServeHTTP|同 a7a422513 ≈736f6d227|同路径|
|762 555014645|experimental/cachefile/fakeip.go|M +6/−5|FakeIPStoreAsync,queueFakeIP,FakeIPLoadDomain|改 8a2dd9300|JJB-ARCH-07 同路径|
|763 77a05b927|constant/proxy.go|M +6/−0|ProxyDisplayName|改 2986ea388 ≈93ac25d89|同路径|
|763 77a05b927|include/quic.go|M +0/−1||同 2986ea388 ≈93ac25d89|同路径|
|763 77a05b927|include/registry.go|M +2/−0|EndpointRegistry|改 2986ea388 ≈93ac25d89|同路径|
|763 77a05b927|option/masque.go|A +121/−0|ResolvedVersion,MarshalJSON,UnmarshalJSONContext,DescribeSchema,Versions|改 d1990e920 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|763 77a05b927|protocol/http/inbound.go|M +3/−23|NewInbound,Start|改 5c03f548d ≈93ac25d89|FIX-06 同路径|
|763 77a05b927|protocol/http/outbound.go|M +2/−55|NewOutbound|改 ea7b6f2f3 ≈93ac25d89|FIX-06 同路径|
|763 77a05b927|protocol/http/quic/inbound_init.go|D +0/−111|init,SendDatagram,Close|离 a7a422513 ≈93ac25d89|FIX-06 transport/http/forward.go|
|763 77a05b927|protocol/masque/client.go|A +374/−0|NewClientEndpoint,Start,UpdateConfiguration,WriteInboundBuffers,InterfaceUpdated…|改 ea1942add ≈93ac25d89|ARCH-03/FIX-07 同路径|
|763 77a05b927|protocol/masque/endpoint.go|A +122/−0|RegisterEndpoint,newDeviceOptions,newConnection,newPacketConnection,newDNSPacket…|改 e3a18e5c7 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|763 77a05b927|protocol/masque/server.go|A +325/−0|NewServerEndpoint,resolve,Start,NewConnection,WriteInboundBuffers…|改 e3a18e5c7 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|763 77a05b927|protocol/openconnect/client.go|M +14/−11|NewEndpoint,handleTunnelConfiguration,Start|改 ea1942add ≈93ac25d89|同路径|
|763 77a05b927|protocol/openvpn/client.go|M +18/−11|NewClientEndpoint,handleTunnelConfiguration,Start|改 ea1942add ≈93ac25d89|同路径|
|763 77a05b927|protocol/openvpn/server.go|M +14/−12|NewServerEndpoint,Start,writeRouteMisses|改 e3a18e5c7 ≈93ac25d89|同路径|
|763 77a05b927|protocol/tailscale/port.go|M +1/−1|WritePackets|改 eac78b8f9 ≈93ac25d89|FIX-08 同路径|
|763 77a05b927|transport/device/device.go|A +194/−0|New,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|改 e3a18e5c7 ≈93ac25d89|同路径|
|763 77a05b927|transport/device/stack.go|A +148/−0|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|改 e3a18e5c7 ≈93ac25d89|同路径|
|763 77a05b927|transport/device/system.go|A +398/−0|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|改 e3a18e5c7 ≈93ac25d89|同路径|
|763 77a05b927|transport/device/system_stack.go|A +116/−0|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|改 e3a18e5c7 ≈93ac25d89|同路径|
|763 77a05b927|transport/http/capsule.go|M +39/−26|readVarint,ReadVarint,decodeVarint,DecodeVarint,varintLen…|改 e3a18e5c7 ≈93ac25d89|FIX-06 同路径|
|763 77a05b927|transport/http/client.go|M +99/−72|NewClientWithTLS,NewClient,ResetConnections,connect,buildRequestHeader…|改 baef0da9c ≈93ac25d89|FIX-06 同路径|
|763 77a05b927|transport/http/client_h2.go|M +1/−10|connectHTTP2,roundTripHTTP2|改 baef0da9c ≈93ac25d89|FIX-06 同路径|
|763 77a05b927|transport/http/client_h3.go|M +13/−19|newHTTP3Client,openStream,DialContext,ListenPacket,OpenTunnel…|改 ea7b6f2f3 ≈93ac25d89|FIX-06 同路径|
|763 77a05b927|transport/http/connect_udp.go|M +3/−78|parseConnectUDPTarget,connectUDPURL,serveConnectUDP,connectUDPHTTP1,connectUDPHTTP2…|改 ea7b6f2f3 ≈93ac25d89|FIX-06 同路径|
|763 77a05b927|transport/http/forward.go|M +2/−2|serveForward|改 7ea64e642 ≈93ac25d89|FIX-06 同路径|
|763 77a05b927|transport/http/server.go|M +33/−3|NewServer,ServeConnection,HTTP3Handler,ConfigureTLS,ListenHTTP3|改 00701ce4d ≈93ac25d89|FIX-06 同路径|
|763 77a05b927|transport/http/server_conn.go|M +28/−21|serveRequest,serveConnect,reject,rejectAndClose,writeReject|改 00701ce4d ≈93ac25d89|FIX-06 同路径|
|763 77a05b927|transport/http/server_h2.go|M +28/−17|ServeHTTP|改 d04ad1b50 ≈93ac25d89|FIX-06 同路径|
|763 77a05b927|transport/http/server_h3.go|A +109/−0|init,SendDatagram,Close|改 a92ac5c13 ≈93ac25d89|FIX-06 同路径|
|763 77a05b927|transport/http/tunnel_client.go|A +170/−0|OpenTunnel,openTunnel,openTunnelHTTP1AndClose,openTunnelHTTP1,openTunnelHTTP2…|改 baef0da9c ≈93ac25d89|FIX-06 同路径|
|763 77a05b927|transport/http/tunnel_server.go|A +160/−0|authenticate,upgradeTunnelHandler,Request,Source,Accept…|改 ea7b6f2f3 ≈93ac25d89|FIX-06 同路径|
|763 77a05b927|transport/masque/capsule.go|A +166/−0|Contains,parseAddresses,parseVersion,parseRoutes,appendAddress…|改 d1990e920 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|763 77a05b927|transport/masque/client.go|A +478/−0|NewClient,Start,Close,notifyStateLocked,loop…|改 e3a18e5c7 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|763 77a05b927|transport/masque/icmp.go|A +59/−0|packetAddresses,isControlProtocol,decrementHopLimit,buildICMPError|同 d1990e920 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|763 77a05b927|transport/masque/pool.go|A +63/−0|newAddressPool,usable,allocate,release|改 d1990e920 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|763 77a05b927|transport/masque/server.go|A +432/−0|NewServer,NewTunnelRequest,releaseSession,lookup,Contains…|改 e3a18e5c7 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|763 77a05b927|transport/masque/session.go|A +250/−0|newSession,run,loopDatagram,loopSend,loopCapsule…|改 e3a18e5c7 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|763 77a05b927|transport/masque/template.go|A +237/−0|ParseTemplate,Expand,Match,parseTarget|同 d1990e920 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|763 77a05b927|transport/openconnect/configuration.go|A +42/−0|import,const|改 e3a18e5c7 ≈93ac25d89|同路径|
|763 77a05b927|transport/openconnect/device.go|D +0/−220|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离 f19d29f65 ≈93ac25d89|未定位|
|763 77a05b927|transport/openconnect/device_stack.go|D +0/−147|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离 f19d29f65 ≈93ac25d89|未定位|
|763 77a05b927|transport/openconnect/device_system.go|D +0/−379|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 d1990e920 ≈93ac25d89|未定位|
|763 77a05b927|transport/openconnect/device_system_stack.go|D +0/−116|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 f19d29f65 ≈93ac25d89|未定位|
|763 77a05b927|transport/openvpn/configuration.go|A +37/−0|const|改 e3a18e5c7 ≈93ac25d89|同路径|
|763 77a05b927|transport/openvpn/device.go|D +0/−228|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离 f19d29f65 ≈93ac25d89|未定位|
|763 77a05b927|transport/openvpn/device_stack.go|D +0/−156|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离 f19d29f65 ≈93ac25d89|未定位|
|763 77a05b927|transport/openvpn/device_system.go|D +0/−400|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 d1990e920 ≈93ac25d89|未定位|
|763 77a05b927|transport/openvpn/device_system_stack.go|D +0/−117|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 f19d29f65 ≈93ac25d89|未定位|
|763 77a05b927|transport/wireguard/port.go|M +1/−1|WritePackets|离 eac78b8f9 ≈93ac25d89|ARCH-01/FIX-01 同路径|
|764 b47e01092|common/httpclient/apple_transport_darwin.go|M +73/−40|verifyApplePinnedPublicKeySHA256,splitApplePinnedHashes,box_apple_http_verify_public_key_sha256,verifyApplePinnedCertificate,box_apple_http_verify_pinned_certificate…|改 ece76e0cb ≈d1979042c|ARCH-06 同路径|
|764 b47e01092|common/httpclient/apple_transport_darwin.h|M +7/−3||同 ece76e0cb ≈d1979042c|ARCH-06 同路径|
|764 b47e01092|common/tls/apple_client_platform.go|M +2/−2|ClientHandshake|同 ece76e0cb ≈d1979042c|LXPORT-04 同路径|
|764 b47e01092|common/tls/std_client.go|M +18/−15|newSTDClient,verifyConnection,VerifyPublicKeySHA256,VerifyPinnedCertificate|改 ece76e0cb ≈d1979042c|LXPORT-04 同路径|
|764 b47e01092|common/tls/std_server.go|M +6/−5|NewSTDServer|改 e58fda600|LXPORT-04 同路径|
|764 b47e01092|common/tls/system_client.go|M +2/−2|ValidateSystemTLSOptions|改 ece76e0cb ≈d1979042c|LXPORT-04 同路径|
|764 b47e01092|common/tls/system_client_engine.go|M +4/−1|clone,newSystemTLSConfig|改 ece76e0cb ≈d1979042c|LXPORT-04 同路径|
|764 b47e01092|common/tls/utls_client.go|M +3/−3|newUTLSClient|改 a92ac5c13 ≈d1979042c|LXPORT-04 同路径|
|764 b47e01092|common/tls/windows_client.go|M +2/−2|ClientHandshake|改 ece76e0cb ≈d1979042c|LXPORT-04 同路径|
|764 b47e01092|option/tls.go|M +2/−0||改 1368245f2 ≈d1979042c|同路径|
|765 baef0da9c|transport/http/client.go|M +1/−0|New|改 ea7b6f2f3 ≈fdbdb5cad|FIX-06 同路径|
|765 baef0da9c|transport/http/client_h2.go|M +5/−10|acquireHTTP2,roundTripHTTP2|改 ea7b6f2f3 ≈fdbdb5cad|FIX-06 同路径|
|765 baef0da9c|transport/http/client_h2_legacy.go|A +34/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip|离 e3ecbd189 ≈fdbdb5cad|FIX-06 同路径|
|765 baef0da9c|transport/http/client_h2_wrap.go|A +47/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip,http2RoundTrip…|离 ea7b6f2f3 ≈fdbdb5cad|FIX-06 同路径|
|765 baef0da9c|transport/http/extended_connect.go|D +0/−14|init|离 a7a422513 ≈fdbdb5cad|FIX-06 transport/http/client.go|
|765 baef0da9c|transport/http/extended_connect_legacy.go|A +18/−0|init|改 e3ecbd189 ≈fdbdb5cad|FIX-06 同路径|
|765 baef0da9c|transport/http/extended_connect_wrap_badlinkname.go|A +17/−0|init|改 e3ecbd189 ≈fdbdb5cad|FIX-06 transport/http/client.go|
|765 baef0da9c|transport/http/extended_connect_wrap_stub.go|A +5/−0||离 e3ecbd189 ≈fdbdb5cad|FIX-06 transport/http/client.go|
|765 baef0da9c|transport/http/tunnel_client.go|M +4/−1|openTunnel|改 ea7b6f2f3 ≈fdbdb5cad|FIX-06 同路径|
|765 baef0da9c|transport/v2rayhttp/force_close_go127.go|M +1/−1||离 e58fda600 ≈bc74b2031|同路径|
|765 baef0da9c|transport/v2rayhttp/force_close_go127_stub.go|M +1/−1||离 e3ecbd189 ≈bc74b2031|同路径|
|765 baef0da9c|transport/v2rayhttp/force_close_legacy.go|M +1/−1||离 e3ecbd189 ≈bc74b2031|同路径|
|767 84bb48615|adapter/network.go|M +2/−0|RegisterBridgeInterface,BridgeInterfaces|改 b62a84483 ≈3b5ae7770|同路径|
|767 84bb48615|experimental/libbox/redirect.go|M +3/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 f2a06f9e4 ≈3b5ae7770|MEM-07 同路径|
|767 84bb48615|protocol/bridge/backend_linux.go|M +49/−99|newBackend,Start,start,startPlatform,batchReadLoop…|改 d6ec862af ≈3b5ae7770|同路径|
|767 84bb48615|protocol/bridge/netfilter_linux.go|M +149/−21|cleanupBridgeIptablesTable,setupBridgeFamily,removeBridgeFamily,bridgeFamilyRoute,bridgeFamilyRules…|改 e58fda600 ≈3b5ae7770|同路径|
|767 84bb48615|protocol/bridge/service_linux.go|M +23/−66|start,syncEgressFamilyLocked,Close|改 d6ec862af ≈3b5ae7770|同路径|
|767 84bb48615|protocol/tun/inbound.go|M +1/−0|Start|改 9b479c68d ≈3b5ae7770|ARCH-02 同路径|
|767 84bb48615|route/network.go|M +16/−0|AutoRedirectOutputMark,RegisterBridgeInterface,BridgeInterfaces|改 9b479c68d ≈3b5ae7770|JJB-ARCH-03 同路径|
|768 5d57fee00|cmd/internal/tun_bench/main.go|D +0/−284|main,main0,runTests,testOnce,Write|离 7f20e104e ≈83780b4a1|未定位|
|768 5d57fee00|cmd/sing-box/cmd_geoip_export.go|M +9/−2|geoipExport|改 a92ac5c13 ≈83780b4a1|同路径|
|768 5d57fee00|common/srs/binary.go|M +9/−15|readDefaultRule,writeRuleItemUint16,writeRuleItemCIDR|改 d04ad1b50 ≈83780b4a1|同路径|
|768 5d57fee00|option/rule.go|M +2/−2||改 b62a84483 ≈83780b4a1|同路径|
|768 5d57fee00|option/rule_dns.go|M +2/−2||改 b62a84483 ≈83780b4a1|同路径|
|768 5d57fee00|option/rule_set.go|M +2/−2||改 726fda60f ≈83780b4a1|同路径|
|768 5d57fee00|route/rule/rule_item_cidr.go|M +12/−19|NewIPCIDRItem|同 726fda60f ≈83780b4a1|JJB-ARCH-03 同路径|
|768 5d57fee00|schema/generator.go|M +8/−13|FlattenStruct,taggedFieldNode|改 a92ac5c13 ≈83780b4a1|同路径|
|769 b62a84483|adapter/dns.go|M +6/−0|ServerAddresses,SearchDomains|改 b9ac3c830 ≈012bf35a2|同路径|
|769 b62a84483|adapter/network.go|M +6/−5|NormalizeWIFIBSSID|改 9b479c68d ≈012bf35a2|同路径|
|769 b62a84483|dns/transport/dhcp/dhcp.go|M +41/−6|RegisterTransport,Reset,ServerAddresses,SearchDomains,exchangeCold…|改 197e73054 ≈012bf35a2|FIX-04 同路径|
|769 b62a84483|dns/transport/local/local.go|M +18/−0|useSystemResolver,ServerAddresses,SearchDomains|改 ac42c28a4 ≈012bf35a2|FIX-04 同路径|
|769 b62a84483|dns/transport/local/local_resolved.go|M +2/−0|ServerAddresses|改 197e73054 ≈012bf35a2|FIX-04 同路径|
|769 b62a84483|dns/transport/local/local_resolved_linux.go|M +14/−4|Environment,ServerAddresses,createResolvedServerSet|改 197e73054 ≈012bf35a2|FIX-04 同路径|
|769 b62a84483|experimental/libbox/dns.go|M +30/−0|PreferredDomain,ServerAddresses,SearchDomains|改 197e73054 ≈012bf35a2|MEM-07 同路径|
|769 b62a84483|experimental/libbox/platform.go|M +5/−4||改 f2a06f9e4 ≈012bf35a2|MEM-07 同路径|
|769 b62a84483|experimental/libbox/service.go|M +3/−2|NetworkInterfaces|改 f2a06f9e4 ≈012bf35a2|MEM-07 同路径|
|769 b62a84483|option/rule.go|M +2/−0||改 2d568e091 ≈012bf35a2|同路径|
|769 b62a84483|option/rule_dns.go|M +2/−0||改 3574b41fa ≈012bf35a2|同路径|
|769 b62a84483|protocol/openconnect/dns_transport.go|M +22/−0|Start,updateConfiguration,Reset,ServerAddresses,SearchDomains…|改 e58fda600 ≈012bf35a2|同路径|
|769 b62a84483|protocol/openvpn/dns_transport.go|M +24/−0|Start,updateResolvers,failResolverUpdate,Raw,ServerAddresses…|改 e58fda600 ≈012bf35a2|同路径|
|769 b62a84483|protocol/tailscale/dns_transport.go|M +29/−0|Start,updateDNSServers,Raw,ServerAddresses,SearchDomains…|改 e58fda600 ≈012bf35a2|FIX-08 同路径|
|769 b62a84483|route/rule/rule_default.go|M +10/−0|NewDefaultRule|改 b9ac3c830 ≈012bf35a2|JJB-ARCH-03 同路径|
|769 b62a84483|route/rule/rule_dns.go|M +10/−0|NewDefaultDNSRule|改 b9ac3c830 ≈012bf35a2|JJB-ARCH-03 同路径|
|769 b62a84483|route/rule/rule_item_dns_search_domain.go|A +72/−0|NewDNSSearchDomainItem,Start,Match,String|同 b9ac3c830 ≈012bf35a2|JJB-ARCH-03 同路径|
|769 b62a84483|route/rule/rule_item_dns_server_address.go|A +78/−0|NewDNSServerAddressItem,Start,Match,String|同 b9ac3c830 ≈012bf35a2|JJB-ARCH-03 同路径|
|769 b62a84483|service/resolved/transport.go|M +42/−0|Environment,ServerAddresses,SearchDomains|改 ac42c28a4 ≈012bf35a2|同路径|
|770 ea1942add|protocol/masque/client.go|M +3/−1|OnDemand|改 e3a18e5c7 ≈42566a5bf|ARCH-03/FIX-07 同路径|
|770 ea1942add|protocol/openconnect/client.go|M +3/−1|OnDemand|改 e3a18e5c7 ≈42566a5bf|同路径|
|770 ea1942add|protocol/openvpn/client.go|M +3/−1|OnDemand|改 e3a18e5c7 ≈42566a5bf|同路径|
|770 ea1942add|protocol/tailscale/endpoint.go|M +9/−3|SetKeepIdleConnections,awaitRunning|改 bbac44789 ≈42566a5bf|FIX-08 同路径|
|770 ea1942add|transport/wireguard/endpoint.go|M +1/−1|SetIdle|离 e3a18e5c7 ≈42566a5bf|ARCH-01/FIX-01 同路径|
|772 e3a18e5c7|protocol/bridge/backend_darwin.go|M +15/−23|WritePackets,batchReadLoop|改 8c7872fb2 ≈79039a22f|同路径|
|772 e3a18e5c7|protocol/masque/client.go|M +5/−1|WriteInboundBuffers,FrontHeadroom,WritePackets|改 eac78b8f9 ≈79039a22f|ARCH-03/FIX-07 同路径|
|772 e3a18e5c7|protocol/masque/endpoint.go|M +14/−14|newDeviceOptions|改 9b479c68d ≈79039a22f|ARCH-03/FIX-07 同路径|
|772 e3a18e5c7|protocol/masque/server.go|M +15/−1|NewServerEndpoint,WriteInboundBuffers,FrontHeadroom,NewOutboundQueue,WritePackets|改 eac78b8f9 ≈79039a22f|ARCH-03/FIX-07 同路径|
|772 e3a18e5c7|protocol/openconnect/client.go|M +15/−14|NewEndpoint|改 eac78b8f9 ≈79039a22f|同路径|
|772 e3a18e5c7|protocol/openvpn/client.go|M +19/−15|NewClientEndpoint,buildClientDataChannelOptions|改 eac78b8f9 ≈79039a22f|同路径|
|772 e3a18e5c7|protocol/openvpn/server.go|M +40/−30|NewServerEndpoint,Start,buildServerOptions,buildStaticKeyServerOptions,WritePackets…|改 eac78b8f9 ≈79039a22f|同路径|
|772 e3a18e5c7|transport/device/device.go|M +38/−28|newStack,processInboundBuffers,DetachReturn,ReturnPath,FrontHeadroom|改 eac78b8f9 ≈79039a22f|同路径|
|772 e3a18e5c7|transport/device/stack.go|M +15/−5|PortMTU,NewOutboundQueue|改 eac78b8f9 ≈79039a22f|同路径|
|772 e3a18e5c7|transport/device/system.go|M +32/−25|newSystemDevice,readLoop,readLoopLinux,blockIPv6Enabled,FrontHeadroom|改 eac78b8f9 ≈79039a22f|同路径|
|772 e3a18e5c7|transport/device/system_stack.go|M +5/−0|packetDestination,NewOutboundQueue|改 de44d4a82 ≈79039a22f|同路径|
|772 e3a18e5c7|transport/http/capsule.go|M +31/−0|WriteDatagramCapsule,WriteDatagramCapsules|改 ea7b6f2f3 ≈79039a22f|FIX-06 同路径|
|772 e3a18e5c7|transport/masque/client.go|M +12/−11|connect,WritePacketBuffers,handlePacket,handlePacketTooBig|改 de44d4a82 ≈79039a22f|ARCH-03/FIX-07 同路径|
|772 e3a18e5c7|transport/masque/server.go|M +62/−18|NewTunnelRequest,releaseSession,lookup,route,RouteOutbound…|改 de44d4a82 ≈79039a22f|ARCH-03/FIX-07 同路径|
|772 e3a18e5c7|transport/masque/session.go|M +54/−77|newSession,run,loopDatagram,loopSend,readDatagramCapsule…|改 e58fda600 ≈79039a22f|ARCH-03/FIX-07 同路径|
|772 e3a18e5c7|transport/openconnect/configuration.go|M +1/−6||同 d1990e920 ≈79039a22f|同路径|
|772 e3a18e5c7|transport/openvpn/configuration.go|M +1/−4||同 d1990e920 ≈79039a22f|同路径|
|772 e3a18e5c7|transport/wireguard/device.go|M +1/−1|SetDevice|离 eac78b8f9 ≈79039a22f|ARCH-01/FIX-01 同路径|
|772 e3a18e5c7|transport/wireguard/device_peer_router.go|A +122/−0|newPeerRouter,setPeers,route,writeUnrouted,close…|离 8c7872fb2 ≈79039a22f|ARCH-01/FIX-01 同路径|
|772 e3a18e5c7|transport/wireguard/device_stack.go|M +15/−10|newStackDevice,Inet6Address,SetDevice,File,Write…|离 eac78b8f9 ≈79039a22f|ARCH-01/FIX-01 同路径|
|772 e3a18e5c7|transport/wireguard/device_system.go|M +1/−1|Inet6Address,SetDevice|离 eac78b8f9 ≈79039a22f|ARCH-01/FIX-01 同路径|
|772 e3a18e5c7|transport/wireguard/device_system_stack.go|M +13/−35|newSystemStackDevice,SetDevice,Write,isLocalDestination,inputPackets|离 e58fda600 ≈79039a22f|ARCH-01/FIX-01 同路径|
|772 e3a18e5c7|transport/wireguard/endpoint.go|M +16/−13|NewEndpoint,Start|离 b77aa8c97 ≈79039a22f|ARCH-01/FIX-01 同路径|
|773 d04ad1b50|common/srs/binary.go|M +9/−2|writeRule,writeDefaultRule,writeLogicalRule|改 a92ac5c13 ≈367438220|同路径|
|773 d04ad1b50|protocol/tailscale/tailcat_derp.go|M +12/−2|resolve|改 f6cc046fa ≈367438220|FIX-08 同路径|
|773 d04ad1b50|transport/http/server_h2.go|M +2/−2|serveForward|改 ea7b6f2f3 ≈367438220|FIX-06 同路径|
|775 eac78b8f9|common/kernelports/pool.go|A +47/−0|ranges,PortSelectorRanges,ExpandSelectorRanges,Contains,ReleaseSelector|同 735084dca ≈dbc7a42e7|同路径|
|775 eac78b8f9|common/kernelports/pool_darwin.go|A +17/−0|ephemeralRange|同 735084dca ≈dbc7a42e7|同路径|
|775 eac78b8f9|common/kernelports/pool_linux.go|A +29/−0|ephemeralRange|同 735084dca ≈dbc7a42e7|同路径|
|775 eac78b8f9|common/kernelports/pool_unix.go|A +87/−0|New,Acquire,ReserveSelector,Close|同 735084dca ≈dbc7a42e7|同路径|
|775 eac78b8f9|common/kernelports/pool_unix_other.go|A +7/−0|ephemeralRange|同 735084dca ≈dbc7a42e7|同路径|
|775 eac78b8f9|common/kernelports/pool_windows.go|A +121/−0|New,Acquire,ReserveSelector,Close|同 735084dca ≈dbc7a42e7|同路径|
|775 eac78b8f9|protocol/bridge/backend_windows.go|M +99/−31|start,egressLabel,acquireReservations,selectorRanges,PortSelectorRanges…|同 735084dca ≈dbc7a42e7|同路径|
|775 eac78b8f9|protocol/bridge/outbound.go|M +2/−5|PortMTU,PortSelectorRange,UpstreamPort|同 735084dca ≈dbc7a42e7|同路径|
|775 eac78b8f9|protocol/bridge/reservation_windows.go|D +0/−73|acquirePortReservation,Close|离 735084dca ≈dbc7a42e7|未定位|
|775 eac78b8f9|protocol/masque/client.go|M +4/−0|PortMTU,UpstreamPort|改 de44d4a82 ≈dbc7a42e7|ARCH-03/FIX-07 同路径|
|775 eac78b8f9|protocol/masque/server.go|M +4/−0|PortMTU,UpstreamPort|改 de44d4a82 ≈dbc7a42e7|ARCH-03/FIX-07 同路径|
|775 eac78b8f9|protocol/openconnect/client.go|M +4/−0|PortMTU,UpstreamPort|改 9b479c68d ≈dbc7a42e7|同路径|
|775 eac78b8f9|protocol/openvpn/client.go|M +4/−0|PortMTU,UpstreamPort|改 9b479c68d ≈dbc7a42e7|同路径|
|775 eac78b8f9|protocol/openvpn/server.go|M +4/−0|PortMTU,UpstreamPort|改 9b479c68d ≈dbc7a42e7|同路径|
|775 eac78b8f9|protocol/tailscale/port.go|M +7/−0|PortMTU,UpstreamPort|改 9b479c68d ≈dbc7a42e7|FIX-08 同路径|
|775 eac78b8f9|protocol/wireguard/endpoint.go|M +4/−0|PortMTU,UpstreamPort|改 9b479c68d ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|775 eac78b8f9|route/route.go|M +1/−1|preMatchFlow|改 9b479c68d ≈dbc7a42e7|JJB-ARCH-03 同路径|
|775 eac78b8f9|transport/device/device.go|M +1/−0|UpstreamPort|改 de44d4a82 ≈dbc7a42e7|同路径|
|775 eac78b8f9|transport/device/stack.go|M +4/−0|PortMTU,UpstreamPort|改 de44d4a82 ≈dbc7a42e7|同路径|
|775 eac78b8f9|transport/device/system.go|M +29/−5|Start,PortMTU,UpstreamPort|改 e58fda600 ≈dbc7a42e7|同路径|
|775 eac78b8f9|transport/wireguard/device.go|M +1/−0|UpstreamPort|离 f19d29f65 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|775 eac78b8f9|transport/wireguard/device_stack.go|M +4/−0|Inet6Address,UpstreamPort|离 80d467420 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|775 eac78b8f9|transport/wireguard/device_system.go|M +22/−0|SetDevice,UpstreamPort,Start,Close|离 f6cc046fa ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|775 eac78b8f9|transport/wireguard/port.go|M +4/−0|PortMTU,UpstreamPort|离 f9f50220b ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|776 ac42c28a4|dns/transport/dhcp/dhcp_shared.go|M +5/−19|newNameExchanger,nameList,avoidDNS|同 930884ccb ≈4dac486d5|FIX-04 同路径|
|776 ac42c28a4|dns/transport/exchange_strategy.go|M +7/−0|restoreOriginalQuestion,ValidateQuestionName|改 930884ccb ≈4dac486d5|FIX-04 同路径|
|776 ac42c28a4|dns/transport/local/local.go|M +1/−1|ExchangeAsync|改 197e73054 ≈4dac486d5|FIX-04 同路径|
|776 ac42c28a4|dns/transport/local/local_shared.go|M +11/−24|serverSetFor,exchangeAsync,newNameExchanger|同 930884ccb ≈4dac486d5|FIX-04 同路径|
|776 ac42c28a4|dns/transport/local/systemconfig/config.go|M +2/−46|Equal,ServerOffset,NameList,avoidDNS|同 e58fda600 ≈4dac486d5|FIX-04 同路径|
|776 ac42c28a4|dns/transport/local/systemconfig/source_resolv.go|M +0/−6|Close,readResolvConfig|同 e58fda600 ≈4dac486d5|FIX-04 同路径|
|776 ac42c28a4|dns/transport/local/systemconfig/source_windows.go|M +0/−1|Close|同 e58fda600 ≈4dac486d5|FIX-04 同路径|
|776 ac42c28a4|option/resolved.go|M +0/−1||改 a92ac5c13 ≈4dac486d5|同路径|
|776 ac42c28a4|service/resolved/service.go|M +0/−53|onNetworkUpdate,nameList,avoidDNS|同 930884ccb ≈4dac486d5|同路径|
|776 ac42c28a4|service/resolved/transport.go|M +9/−32|NewTransport,ExchangeAsync,newNameExchanger|同 b9ac3c830 ≈4dac486d5|同路径|
|777 de44d4a82|protocol/masque/client.go|M +10/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 9b479c68d ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|777 de44d4a82|protocol/masque/server.go|M +6/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 9b479c68d ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|777 de44d4a82|transport/device/device.go|M +1/−0|WaitWriteInboundBuffers|改 d1990e920 ≈a33e0f51c|同路径|
|777 de44d4a82|transport/device/stack.go|M +8/−0|WriteInboundBuffers,WaitWriteInboundBuffers,writeBuffers,waitWriteBuffers|改 28b1e68eb ≈a33e0f51c|同路径|
|777 de44d4a82|transport/device/system_stack.go|M +12/−4|UpdateConfiguration,writeBuffers,WaitWriteInboundBuffers|改 d1990e920 ≈a33e0f51c|同路径|
|777 de44d4a82|transport/masque/client.go|M +2/−1|handlePacket|改 ea7b6f2f3 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|777 de44d4a82|transport/masque/server.go|M +2/−1|handlePacket|改 d1990e920 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|778 e0699dd83|experimental/libbox/redirect_linux.go|M +11/−3|NewAutoRedirectService,UpdateRouteAddressSet|改 2b7409cb6 ≈57dbe9c51|MEM-07 同路径|
|784 9b479c68d|adapter/host.go|A +92/−0|JudgeHostFlow,flowNetworkName,NewFlowLogger,AttachFlow,CountForward…|改 459c5b6a0 ≈3c5858f69|同路径|
|784 9b479c68d|adapter/network.go|M +2/−0|RegisterHostPort,HostPort|改 cfcc6f226 ≈3c5858f69|同路径|
|784 9b479c68d|adapter/router.go|M +2/−10|flowNetworkName|改 9355cdcad ≈3c5858f69|同路径|
|784 9b479c68d|protocol/masque/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 d1990e920 ≈3c5858f69|ARCH-03/FIX-07 同路径|
|784 9b479c68d|protocol/masque/endpoint.go|M +9/−4|RegisterEndpoint,newDNSPacket,judgeFlow|改 d1990e920 ≈3c5858f69|ARCH-03/FIX-07 同路径|
|784 9b479c68d|protocol/masque/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 d1990e920 ≈3c5858f69|ARCH-03/FIX-07 同路径|
|784 9b479c68d|protocol/openconnect/client.go|M +3/−1|NewEndpoint,DetachReturn|改 e58fda600 ≈3c5858f69|同路径|
|784 9b479c68d|protocol/openconnect/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenConnectFlow,judgeFlow|同 9355cdcad ≈3c5858f69|同路径|
|784 9b479c68d|protocol/openvpn/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 e58fda600 ≈55b0591c3|同路径|
|784 9b479c68d|protocol/openvpn/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenVPNFlow,judgeFlow|改 9355cdcad ≈55b0591c3|同路径|
|784 9b479c68d|protocol/openvpn/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 e58fda600 ≈55b0591c3|同路径|
|784 9b479c68d|protocol/tailscale/port.go|M +4/−1|JudgeFlow|改 f9f50220b ≈3c5858f69|FIX-08 同路径|
|784 9b479c68d|protocol/tun/inbound.go|M +3/−0|Start|改 2b7409cb6 ≈3c5858f69|ARCH-02 同路径|
|784 9b479c68d|protocol/wireguard/endpoint.go|M +8/−1|NewEndpoint,JudgeFlow|改 e58fda600 ≈3c5858f69|ARCH-01/FIX-01 同路径|
|784 9b479c68d|route/flow_tracker.go|M +0/−58|newFlowLogger,AttachFlow,CountForward,CountReverse,FlowEstablished…|同 e58fda600 ≈3c5858f69|JJB-ARCH-03 同路径|
|784 9b479c68d|route/network.go|M +12/−0|AutoRedirectOutputMark,RegisterHostPort,HostPort|改 7359b0432 ≈3c5858f69|JJB-ARCH-03 同路径|
|784 9b479c68d|route/route.go|M +1/−1|preMatchFlow|改 2d568e091 ≈3c5858f69|JJB-ARCH-03 同路径|
|785 28b1e68eb|transport/device/stack.go|M +36/−20|UpdateConfiguration,waitWriteBuffers,DialContext,ListenPacket,bindAddress…|改 d1990e920 ≈8021ee671|同路径|
|786 0490646cd|protocol/tun/redirect_platform_linux.go|M +1/−1|Close|改 f2a06f9e4 ≈afdcc3c70|ARCH-02 同路径|
|788 2d568e091|adapter/inbound.go|M +1/−0||改 8dc761484 ≈dcb897b1e|同路径|
|788 2d568e091|option/rule.go|M +2/−2|unmarshalDefaultRuleContext,unmarshalLogicalRuleContext|改 3574b41fa ≈b7cc4b827|同路径|
|788 2d568e091|option/rule_action.go|M +5/−1|UnmarshalJSON|改 e58fda600 ≈dcb897b1e|同路径|
|788 2d568e091|route/conn.go|M +25/−0|NewConnection|改 002490ff4 ≈dcb897b1e|MEM-05 同路径|
|788 2d568e091|route/route.go|M +12/−0|PreMatch|改 ea7b6f2f3 ≈dcb897b1e|JJB-ARCH-03 同路径|
|788 2d568e091|route/rule/rule_action.go|M +8/−0|newRuleActionRouteOptions,NewRuleAction,Descriptions|改 cb61eae75 ≈dcb897b1e|JJB-ARCH-03 同路径|
|789 2b7409cb6|experimental/libbox/redirect_linux.go|M +3/−0|NewConnectionEx,NewDNSPacket|改 f2a06f9e4 ≈a359c6f2b|MEM-07 同路径|
|789 2b7409cb6|protocol/tun/inbound.go|M +4/−0|JudgeFlow,NewDNSPacket|改 cab6b0c37|ARCH-02 同路径|
|790 ea7b6f2f3|common/httpclient/helpers.go|M +7/−12|requestReplayable,cloneRequestForRetry,mustGetBody|改 e58fda600 ≈98e847506|ARCH-06 同路径|
|790 ea7b6f2f3|common/httpclient/http2_fallback_transport.go|M +5/−1|roundTrip|离 e58fda600 ≈b4311f4d3|ARCH-06 同路径|
|790 ea7b6f2f3|common/httpclient/http3_transport.go|M +40/−21|newHTTP3FallbackTransport,roundTripHTTP3,roundTripHTTP3Race|改 e58fda600 ≈98e847506|ARCH-06 同路径|
|790 ea7b6f2f3|protocol/http/outbound.go|M +12/−1|RegisterOutbound,InterfaceUpdated,SetKeepIdleConnections,CloseIdleConnections|改 e58fda600 ≈b4311f4d3|FIX-06 同路径|
|790 ea7b6f2f3|route/route.go|M +3/−4|routePacketConnection|改 e58fda600 ≈b4311f4d3|JJB-ARCH-03 同路径|
|790 ea7b6f2f3|transport/http/capsule.go|M +25/−23|Unwrap,newHTTP3PacketConn,ReadPacket,SetDeadline,SetWriteDeadline…|同 e58fda600 ≈b4311f4d3|FIX-06 同路径|
|790 ea7b6f2f3|transport/http/client.go|M +60/−31|NewClientWithTLS,NewClient,DialContext,ResetConnections,SetKeepIdleConnections…|改 e58fda600 ≈b4311f4d3|FIX-06 同路径|
|790 ea7b6f2f3|transport/http/client_h2.go|M +85/−22|acquireHTTP2,dialHTTP2,releaseHTTP2,connectHTTP2,roundTripHTTP2…|改 484a6220b ≈b4311f4d3|FIX-06 同路径|
|790 ea7b6f2f3|transport/http/client_h2_wrap.go|M +25/−14|reserveNewRequest,http2RoundTrip,http2TransportInit,netHTTPClientConnRoundTrip,transportHTTP2NewClientConn|离 e58fda600 ≈b4311f4d3|FIX-06 同路径|
|790 ea7b6f2f3|transport/http/client_h3.go|M +162/−60|newHTTP3Client,acquire,dialConn,openStream,release…|改 484a6220b ≈b4311f4d3|FIX-06 同路径|
|790 ea7b6f2f3|transport/http/connect_udp.go|M +2/−2|serveConnectUDP|改 e58fda600 ≈b4311f4d3|FIX-06 同路径|
|790 ea7b6f2f3|transport/http/server_h2.go|M +2/−2|serveConnect|改 e58fda600 ≈b4311f4d3|FIX-06 同路径|
|790 ea7b6f2f3|transport/http/stream_conn.go|M +5/−1|CloseWrite|离 e58fda600 ≈b4311f4d3|FIX-06 同路径|
|790 ea7b6f2f3|transport/http/tunnel_client.go|M +14/−8|OpenTunnel,openTunnel,openTunnelHTTP1,openTunnelHTTP2|改 484a6220b ≈b4311f4d3|FIX-06 同路径|
|790 ea7b6f2f3|transport/http/tunnel_server.go|M +2/−2|Accept|改 e58fda600 ≈b4311f4d3|FIX-06 同路径|
|790 ea7b6f2f3|transport/masque/client.go|M +2/−5|connect,Suspend,Resume|改 e58fda600 ≈b4311f4d3|ARCH-03/FIX-07 同路径|
|790 ea7b6f2f3|transport/v2rayhttp/conn.go|M +49/−11|NeedAdditionalReadDeadline,Close,Write,WriteBuffer|改 e58fda600 ≈b4311f4d3|同路径|
|790 ea7b6f2f3|transport/v2rayhttp/server.go|M +2/−2|ServeHTTP|改 e58fda600 ≈b4311f4d3|同路径|
|791 002490ff4|common/tlsfragment/conn.go|M +1/−1|NewConn|改 e58fda600 ≈e58fda600|LXPORT-04 同路径|
|791 002490ff4|route/conn.go|M +53/−33|NewConnection,finishConnectionCopy,kickWriteHandshake,close,Write…|改 e58fda600 ≈e58fda600|MEM-05 同路径|
|792 cab6b0c37|protocol/tun/inbound.go|M +7/−7|JudgeFlow|改 75d3aed79|ARCH-02 同路径|
|793 8a2dd9300|experimental/cachefile/fakeip.go|M +17/−14|FakeIPMetadata,queueFakeIPMetadata,deleteFakeIPRange,FakeIPStoreAsync|改 e58fda600|JJB-ARCH-07 同路径|
|793 8a2dd9300|experimental/cachefile/pending.go|M +15/−6|loopFlush,flush,Flush|改 e58fda600|JJB-ARCH-07 同路径|
|794 a6efc86ae|common/ipset/set.go|M +3/−0|Ranges6|同 e58fda600 ≈f77dc9511|同路径|
|794 a6efc86ae|route/router.go|M +9/−1|Start|改 e58fda600 ≈f77dc9511|JJB-ARCH-03 同路径|
|794 a6efc86ae|route/rule/rule_set_local.go|M +5/−1|reloadFile|改 e58fda600 ≈f77dc9511|JJB-ARCH-03 同路径|
|794 a6efc86ae|route/rule/rule_set_mmap_ios.go|M +13/−17|mmapRuleSet,writeAndMmapRuleSet|同 e58fda600 ≈f77dc9511|JJB-ARCH-03 同路径|
|794 a6efc86ae|route/rule/rule_set_mmap_stub.go|M +2/−2|mmapRuleSet|同 e58fda600 ≈f77dc9511|JJB-ARCH-03 同路径|
|794 a6efc86ae|route/rule/rule_set_remote.go|M +5/−1|loadBytes|改 e58fda600 ≈f77dc9511|JJB-ARCH-03 同路径|
|795 197e73054|dns/transport/dhcp/dhcp.go|M +2/−9|Reset|改 e58fda600 ≈9a23309c8|FIX-04 同路径|
|795 197e73054|dns/transport/local/local.go|M +11/−1|useSystemResolver,ServerAddresses|同 e58fda600 ≈9a23309c8|FIX-04 同路径|
|795 197e73054|dns/transport/local/local_resolved.go|M +1/−0|SearchDomains|同 e58fda600 ≈9a23309c8|FIX-04 同路径|
|795 197e73054|dns/transport/local/local_resolved_linux.go|M +12/−3|ServerAddresses,SearchDomains,createResolvedServerSet|同 e58fda600 ≈9a23309c8|FIX-04 同路径|
|795 197e73054|experimental/libbox/dns.go|M +11/−2|SearchDomains,Environment,normalizeSearchDomains|改 e58fda600 ≈9a23309c8|MEM-07 同路径|
|795 197e73054|route/reference.go|M +6/−0|NewReferenceManager|改 bbac44789 ≈9a23309c8|ARCH-05 同路径|
|795 197e73054|route/reference_rule.go|M +36/−0|collectRuleReferences,collectDNSRuleReferences,appendRuleTransports,appendDNSRuleTransports|改 e58fda600 ≈9a23309c8|ARCH-05 同路径|
|796 bbac44789|protocol/tailscale/endpoint.go|M +12/−6|OnDemand,requestResume,suspendLocked,awaitRunning|改 e58fda600 ≈b12821dcb|FIX-08 同路径|
|796 bbac44789|route/reference.go|M +4/−0|applyKeepIdle|改 e58fda600 ≈b12821dcb|ARCH-05 同路径|
|798 80d467420|transport/wireguard/device_stack.go|M +0/−2|DialContext|离 e58fda600 ≈9289671ca|ARCH-01/FIX-01 同路径|
|799 00701ce4d|transport/http/server.go|M +1/−1|ServeConnection|同 e58fda600 ≈978dd58b1|FIX-06 同路径|
|799 00701ce4d|transport/http/server_conn.go|M +15/−10|reject,rejectAndClose,writeReject|同 e58fda600 ≈978dd58b1|FIX-06 同路径|
|800 484a6220b|transport/http/client_h2.go|M +5/−0|connectHTTP2,isExtendedConnectNotSupported|改 e58fda600|FIX-06 同路径|
|800 484a6220b|transport/http/client_h3.go|M +5/−0|openRequestStream,openStream|改 e58fda600|FIX-06 同路径|
|800 484a6220b|transport/http/tunnel_client.go|M +3/−0|openTunnel|改 e58fda600|FIX-06 同路径|
|801 75d3aed79|protocol/tun/inbound.go|M +3/−0|NewInbound|改 6397e20e9|ARCH-02 同路径|
|802 6397e20e9|protocol/tun/inbound.go|M +1/−1|NewInbound|改 576af7c82 ≈dcd73f7a8|ARCH-02 同路径|
|803 576af7c82|protocol/tun/inbound.go|M +27/−7|NewInbound,Start,updateRouteAddressSet,storeRouteAddressSet|改 e58fda600|ARCH-02 同路径|
|805 bce809172|common/listener/listener_udp.go|M +0/−15|ListenUDPWithConfig,DialContext|改 e58fda600 ≈e19fce5d7|同路径|
|806 e58fda600|adapter/endpoint.go|M +1/−0|IsEndpoint|同 f9f50220b ≈1831b0e29|同路径|
|806 e58fda600|adapter/endpoint/adapter.go|M +3/−0|Dependencies,IsEndpoint|改 38cab3be5 ≈1831b0e29|同路径|
|806 e58fda600|adapter/fakeip.go|M +1/−0|FakeIPReserve|改 a86977b1d|同路径|
|806 e58fda600|adapter/outbound.go|M +1/−1|References|改 cabe4b238 ≈1831b0e29|同路径|
|806 e58fda600|common/badtls/read_wait.go|M +1/−1|WaitReadBuffer|同  ≈1831b0e29|同路径|
|806 e58fda600|common/certificate/store_darwin.go|M +4/−1|newAppleAnchors|同  ≈1831b0e29|同路径|
|806 e58fda600|common/dialer/default_parallel_interface.go|M +41/−11|dialParallelInterface,dialParallelInterfaceFastFallback,dialInterface,DialContext,ListenPacket|改 cb61eae75 ≈1831b0e29|同路径|
|806 e58fda600|common/dialer/default_parallel_network.go|D +0/−103|DialSerialNetwork,DialParallelNetwork,DialContext,ListenSerialNetworkPacket|离 |同路径|
|806 e58fda600|common/dialer/dialer.go|M +5/−8|NewDNSQueryOptions,domainResolveQueryOptions|改 cb61eae75 ≈1831b0e29|同路径|
|806 e58fda600|common/httpclient/client.go|M +6/−0|NewTransport|改 2f30a5213 ≈1831b0e29|ARCH-06 同路径|
|806 e58fda600|common/httpclient/helpers.go|M +10/−29|dialTLS,requestReplayable,cloneRequestForRetry,mustGetBody,requestAuthority…|改 dee9d168e|ARCH-06 同路径|
|806 e58fda600|common/httpclient/http2_fallback_transport.go|M +5/−1|roundTrip|离 dee9d168e ≈b4311f4d3|ARCH-06 同路径|
|806 e58fda600|common/httpclient/http3_transport.go|M +49/−31|newHTTP3RoundTripper,newHTTP3FallbackTransport,roundTripHTTP3,roundTripHTTP3Race|改 a7a422513|ARCH-06 同路径|
|806 e58fda600|common/httpclient/managed_transport.go|M +1/−0||改 d84a67ca5 ≈1831b0e29|ARCH-06 同路径|
|806 e58fda600|common/httpclient/manager.go|M +10/−4|close,References|同  ≈1831b0e29|ARCH-06 同路径|
|806 e58fda600|common/ipset/set.go|M +3/−0|Ranges6|同 726fda60f ≈f77dc9511|同路径|
|806 e58fda600|common/ktls/ktls.go|M +6/−0|HandleSyscallReadError|同  ≈1831b0e29|同路径|
|806 e58fda600|common/ktls/ktls_read_wait.go|M +7/−1|WaitReadBuffer|同  ≈1831b0e29|同路径|
|806 e58fda600|common/listener/listener.go|M +22/−8|Start,Close,followBindInterface|同  ≈1831b0e29|同路径|
|806 e58fda600|common/listener/listener_udp.go|M +1/−16|ListenUDPWithConfig,DialContext,loopUDPOut|改 66c4fe968|同路径|
|806 e58fda600|common/sniff/quic.go|M +2/−1|ParseSocksaddrHostPort,Contains|改 08d57c150 ≈1831b0e29|同路径|
|806 e58fda600|common/sniff/tls.go|M +4/−1|TLSClientHello|改 08d57c150 ≈1831b0e29|同路径|
|806 e58fda600|common/stun/stun.go|M +13/−11|parseMappedAddress,roundTrip,Run,detectNATMapping|改 26a7dd7d3 ≈1831b0e29|同路径|
|806 e58fda600|common/tls/acme.go|M +15/−18|GetCertificate,startACME,GetACMENextProtos|同  ≈1831b0e29|LXPORT-04 同路径|
|806 e58fda600|common/tls/acme_stub.go|M +2/−4|startACME|同  ≈1831b0e29|LXPORT-04 同路径|
|806 e58fda600|common/tls/ech_quic.go|M +2/−5|createHTTP3Transport|改 9b82cd444 ≈1831b0e29|LXPORT-04 common/tls/utls_client.go|
|806 e58fda600|common/tls/std_server.go|M +19/−61|NextProtos,SetNextProtos,SetHandshakeTimeout,hasACMEALPN,Start…|改 581e45ebc ≈101165978|LXPORT-04 同路径|
|806 e58fda600|common/tlsfragment/conn.go|M +1/−1|NewConn|改 b954b3563 ≈002490ff4|LXPORT-04 同路径|
|806 e58fda600|dns/client_truncate.go|M +4/−3|TruncateDNSMessage|同  ≈1831b0e29|JJB-ARCH-05 同路径|
|806 e58fda600|dns/transport/dhcp/dhcp.go|M +20/−37|Reset,SearchDomains,Exchange,fetch,updateServersLocked…|改 b9ac3c830|FIX-04 同路径|
|806 e58fda600|dns/transport/fakeip/fakeip.go|M +4/−1|NewTransport|改 98d6c0053 ≈1831b0e29|FIX-04 同路径|
|806 e58fda600|dns/transport/fakeip/memory.go|M +4/−0|FakeIPSaveMetadata,FakeIPReserve|改 a86977b1d|FIX-04 同路径|
|806 e58fda600|dns/transport/fakeip/store.go|M +100/−68|NewStore,newAddressPool,broadcastAddress,nextAddress,next…|改 9448fbcf2|FIX-04 同路径|
|806 e58fda600|dns/transport/local/local.go|M +33/−5|NewTransport,PreferredDomain,useSystemResolver,ServerAddresses,ExchangeAsync|同 b9ac3c830|FIX-04 同路径|
|806 e58fda600|dns/transport/local/local_darwin.go|M +14/−5|reset,exchangeAsync,appendResponderHeader,buildQueryRequest|改 a92ac5c13 ≈1831b0e29|FIX-04 同路径|
|806 e58fda600|dns/transport/local/local_resolved.go|M +1/−0|SearchDomains|同 b9ac3c830 ≈9a23309c8|FIX-04 同路径|
|806 e58fda600|dns/transport/local/local_resolved_linux.go|M +12/−3|ServerAddresses,SearchDomains,createResolvedServerSet|同 b9ac3c830 ≈9a23309c8|FIX-04 同路径|
|806 e58fda600|dns/transport/local/systemconfig/config.go|M +5/−1|defaultSearch|同 930884ccb ≈1831b0e29|FIX-04 同路径|
|806 e58fda600|dns/transport/local/systemconfig/source_darwin.go|D +0/−105|NewSource,Configuration,Reset,Close,defaultInterfaceIndex…|离 |FIX-04 同路径|
|806 e58fda600|dns/transport/local/systemconfig/source_resolv.go|M +1/−1||同 930884ccb ≈1831b0e29|FIX-04 同路径|
|806 e58fda600|dns/transport/local/systemconfig/source_windows.go|M +4/−1|Configuration|同 930884ccb ≈1831b0e29|FIX-04 同路径|
|806 e58fda600|dns/transport/mdns/mdns.go|M +34/−36|Exchange,exchangeTarget,fetchInterfaces|同  ≈1831b0e29|FIX-04 同路径|
|806 e58fda600|dns/transport/multiplexer.go|M +1/−4|exchangeAsync|改 c9bad11f3 ≈1831b0e29|FIX-04 同路径|
|806 e58fda600|dns/transport/quic/quic.go|M +7/−1|NewQUIC,Exchange|改 a92ac5c13 ≈1831b0e29|FIX-04 同路径|
|806 e58fda600|dns/transport/tcp.go|M +3/−3|ReadMessage,WriteMessage|改 c9bad11f3 ≈1831b0e29|FIX-04 同路径|
|806 e58fda600|dns/transport_manager.go|M +50/−55|NewTransportManager,Initialize,Start,startTransports,sortTransports|同  ≈1831b0e29|FIX-04 同路径|
|806 e58fda600|experimental/cachefile/cache.go|M +44/−21|Start,start,view,batch,update…|改 a92ac5c13|JJB-ARCH-07 同路径|
|806 e58fda600|experimental/cachefile/fakeip.go|M +66/−5|FakeIPMetadata,FakeIPReserve,queueFakeIPMetadata,putFakeIPMetadata,deleteFakeIPRange…|改 9448fbcf2|JJB-ARCH-07 同路径|
|806 e58fda600|experimental/cachefile/pending.go|M +21/−12|newPendingWrites,loopFlush,flush,Flush,writePending|改 9448fbcf2|JJB-ARCH-07 同路径|
|806 e58fda600|experimental/cachefile/rdrc.go|M +7/−7|RDRCTimeout,LoadRDRC,queueRDRC|同 9448fbcf2|JJB-ARCH-07 同路径|
|806 e58fda600|experimental/clashapi/cache.go|M +6/−3|cacheRouter|同  ≈1831b0e29|同路径|
|806 e58fda600|experimental/clashapi/dns.go|M +1/−1|queryDNS|同  ≈1831b0e29|同路径|
|806 e58fda600|experimental/libbox/dns.go|M +11/−2|SearchDomains,Environment,normalizeSearchDomains|改 b9ac3c830 ≈9a23309c8|MEM-07 同路径|
|806 e58fda600|experimental/libbox/monitor.go|M +3/−68|updateDefaultInterface,updateDNSServers,readDNSServers|改 f47828596 ≈1831b0e29|MEM-07 同路径|
|806 e58fda600|option/rule_action.go|M +2/−2||改 cb61eae75 ≈1831b0e29|同路径|
|806 e58fda600|protocol/bridge/netfilter_linux.go|M +20/−13|enableBridgeForwarding|改 d6ec862af ≈1831b0e29|同路径|
|806 e58fda600|protocol/cloudflare/inbound.go|M +21/−21|NewInbound,routeContext,DialContext,ListenPacket,RouteICMPFlow…|改 5bc58e5eb ≈1831b0e29|同路径|
|806 e58fda600|protocol/cloudflare/resolver.go|M +28/−4|newRouterResolver,LookupSRV,LookupTXT|同  ≈1831b0e29|同路径|
|806 e58fda600|protocol/direct/outbound.go|M +13/−13|NewOutbound,WritePackets,DialParallel,DialParallelNetwork,ListenSerialNetworkPacket|改 cb61eae75 ≈1831b0e29|同路径|
|806 e58fda600|protocol/dns/handle.go|M +48/−32|HandleStreamDNSRequest,NewDNSConnection,writeStreamResponse,NewDNSPacketConnection,newDNSPacketConnection|改 d649db13f ≈1831b0e29|JJB-ARCH-05 同路径|
|806 e58fda600|protocol/dns/outbound.go|M +4/−13|ListenPacket|改 67e6c92cd ≈1831b0e29|JJB-ARCH-05 同路径|
|806 e58fda600|protocol/group/urltest.go|M +1/−1|performSelectionUpdate|改 96e3ad129|JJB-ARCH-03 同路径|
|806 e58fda600|protocol/http/outbound.go|M +12/−1|RegisterOutbound,InterfaceUpdated,SetKeepIdleConnections,CloseIdleConnections|改 67e6c92cd ≈b4311f4d3|FIX-06 同路径|
|806 e58fda600|protocol/masque/dials_destination_lx.go|D +0/−15|DialsDestinationLx|改 2986ea388|ARCH-03/FIX-07 transport/masque/client.go|
|806 e58fda600|protocol/openconnect/client.go|M +4/−4|readLoop|改 93f5075d0 ≈1831b0e29|同路径|
|806 e58fda600|protocol/openconnect/dns_transport.go|M +4/−0|updateConfiguration,References|改 b9ac3c830 ≈1831b0e29|同路径|
|806 e58fda600|protocol/openvpn/client.go|M +4/−4|readLoop|改 f9f50220b ≈1831b0e29|同路径|
|806 e58fda600|protocol/openvpn/dns_transport.go|M +4/−0|createResolver,References|改 b9ac3c830 ≈1831b0e29|同路径|
|806 e58fda600|protocol/openvpn/server.go|M +4/−2|readLoop|改 f19d29f65 ≈1831b0e29|同路径|
|806 e58fda600|protocol/redirect/tproxy.go|M +41/−13|preparePacketConnection,cachedConn,listenPacket,WritePacket,close|改 66c4fe968 ≈1831b0e29|同路径|
|806 e58fda600|protocol/shadowsocks/inbound_multi.go|M +31/−50|newMultiInbound,SetTracker,userName,NewPacket,newConnection|改 1a4d6eb14 ≈1831b0e29|同路径|
|806 e58fda600|protocol/shadowtls/inbound.go|M +2/−2|NewConnectionEx,References|改 1a4d6eb14 ≈1831b0e29|同路径|
|806 e58fda600|protocol/tailscale/certificate_provider.go|M +8/−1|RegisterCertificateProvider,NewCertificateProvider,References|改 77a6cc696 ≈1831b0e29|FIX-08 同路径|
|806 e58fda600|protocol/tailscale/dns_transport.go|M +34/−4|Start,References,exchangeOnce,lookupHosts,lookupViaHost|改 f19d29f65 ≈1831b0e29|FIX-08 同路径|
|806 e58fda600|protocol/tailscale/endpoint.go|M +12/−6|OnDemand,requestResume,suspendLocked,awaitRunning|改 77a6cc696 ≈b12821dcb|FIX-08 同路径|
|806 e58fda600|protocol/tailscale/tailcat_inbound.go|M +22/−21|UserPublicKeys,References,Start,InterfaceUpdated,rewriteDestination…|改 9355cdcad|FIX-08 同路径|
|806 e58fda600|protocol/tor/outbound.go|M +28/−17|Start,configure,start,recvLoop|同  ≈1831b0e29|同路径|
|806 e58fda600|protocol/trojan/inbound.go|M +2/−2|NewConnectionEx,References|改 38cab3be5 ≈1831b0e29|同路径|
|806 e58fda600|protocol/tun/inbound.go|M +56/−19|NewInbound,Start,updateRouteAddressSet,storeRouteAddressSet,JudgeFlow…|改 8dc761484|ARCH-02 同路径|
|806 e58fda600|protocol/vless/inbound.go|M +2/−2|NewConnectionEx,References|改 38cab3be5 ≈1831b0e29|同路径|
|806 e58fda600|protocol/wireguard/endpoint.go|M +3/−3|DetachReturn,NewConnectionEx,NewPacketConnectionEx|改 f9f50220b ≈1831b0e29|ARCH-01/FIX-01 同路径|
|806 e58fda600|route/conn.go|M +53/−33|NewConnection,finishConnectionCopy,kickWriteHandshake,close,Write…|改 0e2e1f1e5 ≈002490ff4|MEM-05 同路径|
|806 e58fda600|route/flow_tracker.go|M +5/−0|Close,FlowEstablished|同 459c5b6a0 ≈1831b0e29|JJB-ARCH-03 同路径|
|806 e58fda600|route/network_environment_linux.go|M +1/−7|systemGateways|同  ≈1831b0e29|JJB-ARCH-03 同路径|
|806 e58fda600|route/process_cache.go|M +1/−1|findProcessInfoCached|改 b49b5a589 ≈1831b0e29|JJB-ARCH-03 同路径|
|806 e58fda600|route/reference.go|M +65/−41|NewReferenceManager,appendDomainResolver,domainResolverServer,update,applyKeepIdle|改 f9f50220b|ARCH-05 同路径|
|806 e58fda600|route/reference_lx.go|M +2/−1|countSelectionRefs|同 |ARCH-05 route/reference.go|
|806 e58fda600|route/reference_rule.go|M +61/−1|evaluateDNSRule,collectRulePreferredBy,collectDNSRulePreferredBy,collectRuleReferences,collectDNSRuleReferences…|改 96cc1e4d9|ARCH-05 同路径|
|806 e58fda600|route/route.go|M +3/−4|routePacketConnection|改 1e0d2e201 ≈b4311f4d3|JJB-ARCH-03 同路径|
|806 e58fda600|route/router.go|M +83/−38|NewRouter,Initialize,ValidateRuleActions,Start,AppendTracker…|改 1e0d2e201|JJB-ARCH-03 同路径|
|806 e58fda600|route/rule/rule_abstract.go|M +2/−8|matchInner|同  ≈1831b0e29|JJB-ARCH-03 同路径|
|806 e58fda600|route/rule/rule_item_rule_set.go|M +11/−4|NewRuleSetItem|同  ≈1831b0e29|JJB-ARCH-03 同路径|
|806 e58fda600|route/rule/rule_set_local.go|M +5/−1|reloadFile|改 581e45ebc ≈f77dc9511|JJB-ARCH-03 同路径|
|806 e58fda600|route/rule/rule_set_mmap_ios.go|M +13/−17|mmapRuleSet,writeAndMmapRuleSet|同 726fda60f ≈f77dc9511|JJB-ARCH-03 同路径|
|806 e58fda600|route/rule/rule_set_mmap_stub.go|M +2/−2|mmapRuleSet|同 726fda60f ≈f77dc9511|JJB-ARCH-03 同路径|
|806 e58fda600|route/rule/rule_set_remote.go|M +5/−1|loadBytes|改 726fda60f ≈f77dc9511|JJB-ARCH-03 同路径|
|806 e58fda600|service/ccm/service.go|M +3/−3|handleResponseWithTracking,References|离 e3e8f542c ≈1831b0e29|同路径|
|806 e58fda600|service/derp/service.go|M +32/−12|startMeshWithHost,loopSTUNPacket,References|改 a92ac5c13 ≈1831b0e29|同路径|
|806 e58fda600|service/ocm/service.go|M +3/−3|startWebSocketShutdown,References|离 e3e8f542c ≈1831b0e29|同路径|
|806 e58fda600|service/oomkiller/timer.go|M +29/−10|poll,resetDue,nextState,logDetails,nextPressureState|改 b53fc8f73 ≈d31a43ff3|同路径|
|806 e58fda600|service/powerreport/sysstats_darwin.go|M +3/−1|readClocks|同  ≈1831b0e29|同路径|
|806 e58fda600|service/usbip/client.go|M +3/−3|Start,References|改 38cab3be5 ≈1831b0e29|同路径|
|806 e58fda600|transport/device/system.go|M +33/−10|startLocked,UpdateConfiguration,writeBuffers,writePacket|改 d1990e920|同路径|
|806 e58fda600|transport/http/capsule.go|M +25/−23|Unwrap,newHTTP3PacketConn,ReadPacket,SetDeadline,SetWriteDeadline…|同 a7a422513 ≈b4311f4d3|FIX-06 同路径|
|806 e58fda600|transport/http/client.go|M +60/−31|NewClientWithTLS,NewClient,DialContext,ResetConnections,SetKeepIdleConnections…|改 a7a422513 ≈b4311f4d3|FIX-06 同路径|
|806 e58fda600|transport/http/client_h2.go|M +90/−22|acquireHTTP2,dialHTTP2,releaseHTTP2,connectHTTP2,roundTripHTTP2…|改 a7a422513|FIX-06 同路径|
|806 e58fda600|transport/http/client_h2_wrap.go|M +25/−14|reserveNewRequest,http2RoundTrip,http2TransportInit,netHTTPClientConnRoundTrip,transportHTTP2NewClientConn|离 e3ecbd189 ≈b4311f4d3|FIX-06 同路径|
|806 e58fda600|transport/http/client_h3.go|M +167/−60|newHTTP3Client,acquire,dialConn,openStream,release…|改 a92ac5c13|FIX-06 同路径|
|806 e58fda600|transport/http/connect_udp.go|M +2/−2|serveConnectUDP|改 a7a422513 ≈b4311f4d3|FIX-06 同路径|
|806 e58fda600|transport/http/server.go|M +1/−1|ServeConnection|同 a7a422513 ≈978dd58b1|FIX-06 同路径|
|806 e58fda600|transport/http/server_conn.go|M +15/−10|reject,rejectAndClose,writeReject|同 a7a422513 ≈978dd58b1|FIX-06 同路径|
|806 e58fda600|transport/http/server_h2.go|M +2/−2|serveConnect|改 bc83649e7 ≈b4311f4d3|FIX-06 同路径|
|806 e58fda600|transport/http/stream_conn.go|M +5/−1|CloseWrite|离 a7a422513 ≈b4311f4d3|FIX-06 同路径|
|806 e58fda600|transport/http/tunnel_client.go|M +17/−8|OpenTunnel,openTunnel,openTunnelHTTP1AndClose,openTunnelHTTP1,openTunnelHTTP2|改 d1990e920|FIX-06 同路径|
|806 e58fda600|transport/http/tunnel_server.go|M +2/−2|Accept|改 d1990e920 ≈b4311f4d3|FIX-06 同路径|
|806 e58fda600|transport/masque/client.go|M +2/−5|connect,Suspend,Resume|改 d1990e920 ≈b4311f4d3|ARCH-03/FIX-07 同路径|
|806 e58fda600|transport/masque/session.go|M +5/−4|newSession|改 d1990e920|ARCH-03/FIX-07 同路径|
|806 e58fda600|transport/v2raygrpclite/conn.go|M +24/−13|newLateGunConn,FrontHeadroom|改 61c433762 ≈1831b0e29|同路径|
|806 e58fda600|transport/v2rayhttp/conn.go|M +69/−21|NewLateHTTPConn,Write,NeedAdditionalReadDeadline,Close,WriteBuffer|改 dee9d168e|同路径|
|806 e58fda600|transport/v2rayhttp/force_close_go127.go|M +1/−1||离 e3ecbd189 ≈1831b0e29|同路径|
|806 e58fda600|transport/v2rayhttp/server.go|M +2/−2|ServeHTTP|改 a7a422513 ≈b4311f4d3|同路径|
|806 e58fda600|transport/v2raywebsocket/client.go|M +11/−13|DialContext,upgrade|改 a7a422513 ≈1831b0e29|同路径|
|806 e58fda600|transport/v2raywebsocket/conn.go|M +31/−17|Close,Read,writeRequest,WriteBuffer,Upstream…|改 a92ac5c13 ≈1831b0e29|同路径|
|806 e58fda600|transport/v2raywebsocket/writer.go|M +3/−1|WriteBuffer|同  ≈1831b0e29|同路径|
|806 e58fda600|transport/wireguard/device_stack.go|M +0/−2|DialContext|离 f6cc046fa ≈9289671ca|ARCH-01/FIX-01 同路径|
|806 e58fda600|transport/wireguard/device_system_stack.go|M +1/−1|isLocalDestination|离 f19d29f65 ≈1831b0e29|ARCH-01/FIX-01 同路径|
|807 96e3ad129|protocol/group/urltest.go|M +1/−1|performSelectionUpdate|改 7929087ae|JJB-ARCH-03 同路径|
|808 2986ea388|constant/proxy.go|M +3/−0|ProxyDisplayName|改 53eb0cf5a|同路径|
|808 2986ea388|include/masque_removed_lx.go|D +0/−35|UnmarshalJSON,DescribeSchema,registerStubForRemovedMASQUEOutbound|离 |ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|include/quic.go|M +2/−0|registerQUICOutbounds|改 a7a422513|同路径|
|808 2986ea388|include/quic_stub.go|M +4/−0|registerQUICOutbounds|改 8bd6f31c8|同路径|
|808 2986ea388|include/registry.go|M +0/−1|OutboundRegistry|改 9355cdcad|同路径|
|808 2986ea388|option/lx.go|M +7/−9|resolveLXValues|改 c2b9ebd5d|未定位|
|808 2986ea388|option/masque_client_lx.go|A +40/−0|key,import,band,const|改 a14fccf20|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|option/masque_lx.go|M +87/−36|MASQUE,tunnel,deprecation,version,object…|离 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|protocol/masque/conntest_client_lx.go|A +51/−0|waitReadyTracedLx|改 f2751f14e|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|protocol/masque/conntest_lx.go|M +61/−31|waitReadyTracedLx,traceTunnelReusedLx,beginQUICLx,beginAuthLx,endAuthLx|离 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|protocol/masque/device_lx.go|A +145/−0|newTunnelDevice,writeOutbound,Read,Write,Close…|离 73feb6bdb|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|protocol/masque/dials_destination_lx.go|A +15/−0|DialsDestinationLx|改 a0bbe8439 ≈6c1b8b3bc|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|protocol/masque/legacy_options_lx.go|A +120/−0|resolveLegacyOptions,warnUnsupportedTLSOptions|离 9233ff46a|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|protocol/masque/outbound.go|A +1240/−0|RegisterOutbound,markActivity,resolveVHTTP,NewOutbound,buildH2TLSClient…|离 c2b9ebd5d|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|protocol/masque/outer_packet_size_lx.go|A +25/−0|outerInitialPacketSize|离 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|transport/masque/client_h2.go|A +522/−0|ConnectTunnelH2,sendConnect,readLoop,writeData,setErr…|离 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|transport/masque/connectip/capsule.go|A +262/−0|len,parseAddressAssignCapsule,append,parseAddressRequestCapsule,parseAddress…|离 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|transport/masque/connectip/checksum.go|A +27/−0|calculateIPv4Checksum|离 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|transport/masque/connectip/connectip.go|A +521/−0|Error,Is,icmpAdvertisedMTU,NewProxiedConn,AdvertiseRoute…|离 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|transport/masque/connectip/icmp.go|A +80/−0|composeICMPTooLargePacket|离 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|transport/masque/connectip/iprange.go|A +72/−0|rangeToPrefixes,findLargestPrefix,lastIPInPrefix,isAligned|离 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|transport/masque/masque.go|A +149/−0|ConnectTunnelH3,dialCONNECTIP,readResponse|离 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|transport/masque/profile.go|A +171/−0|ProfileCloudflare,ProfileStandard,ParseProfile,PrepareTLSConfig,verifyPinnedCert…|离 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|808 2986ea388|transport/masque/request.go|A +58/−0|buildConnectIPRequest,advertiseDefaultRoute|离 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|809 4d8f5124f|box_lx_sniff_guard.go|M +18/−0|sniffGuardNodeInfo|改 da1fd5502|未定位|
|809 4d8f5124f|common/lxmtu/graph.go|M +7/−2|capacityOf,carriesIPv6,tunnelFields,setTunnelMTU|改 8bd6f31c8|未定位|
|809 4d8f5124f|common/lxmtu/map.go|M +1/−1|mapPadding|离 8bd6f31c8|未定位|
|809 4d8f5124f|common/lxmtu/table.go|M +3/−3|IPUDP,TunnelDefaultMTU,TunnelOverhead|改 8bd6f31c8|未定位|
|811 73feb6bdb|protocol/masque/device_lx.go|M +20/−2|Write,DialContext,Close|离 c2b9ebd5d|ARCH-03/FIX-07 transport/masque/client.go|
|812 b53fc8f73|service/oomkiller/timer.go|M +2/−0|resetDue|同 9448fbcf2|同路径|
|813 9de745a76|box_lx.go|M +5/−1|copyAlignable|改 b77aa8c97|未定位|
|821 a92ac5c13|cmd/internal/app_store_connect/main.go|M +10/−10|publishTestflight,cancelAppStore,submitAppStoreVersion|改 c2b9ebd5d ≈7612c507e|同路径|
|821 a92ac5c13|cmd/sing-box/cmd_api_tailscale_ssh_windows.go|M +1/−2|executeSSH|同 c2b9ebd5d ≈bc74b2031|FIX-08 同路径|
|821 a92ac5c13|cmd/sing-box/cmd_geoip_export.go|M +1/−2|geoipExport|同 c2b9ebd5d ≈4890364d6|同路径|
|821 a92ac5c13|common/srs/binary.go|M +4/−4|readDefaultRule|同 c2b9ebd5d ≈7612c507e|同路径|
|821 a92ac5c13|common/tls/utls_client.go|M +1/−2|ConnectionState|改 c2b9ebd5d ≈bc74b2031|LXPORT-04 同路径|
|821 a92ac5c13|dns/client.go|M +2/−4|exchangeToTransport,exchangeToTransportAsync|改 c2b9ebd5d ≈bc74b2031|JJB-ARCH-05 同路径|
|821 a92ac5c13|dns/transport/local/local_darwin.go|M +1/−2|systemExchangeAsync|改 c2b9ebd5d ≈bc74b2031|FIX-04 同路径|
|821 a92ac5c13|dns/transport/quic/quic.go|M +2/−4|isQUICRetryError|改 c2b9ebd5d ≈bc74b2031|FIX-04 同路径|
|821 a92ac5c13|experimental/cachefile/cache.go|M +1/−2|batch|改 c2b9ebd5d ≈bc74b2031|JJB-ARCH-07 同路径|
|821 a92ac5c13|option/resolved.go|M +1/−2|UnmarshalJSONContext|同 c2b9ebd5d ≈bc74b2031|同路径|
|821 a92ac5c13|option/rule_nested.go|M +1/−2|appendJSONFieldNames|改 c2b9ebd5d ≈bc74b2031|同路径|
|821 a92ac5c13|schema/generator.go|M +1/−2|FlattenStruct|同 c2b9ebd5d ≈bc74b2031|同路径|
|821 a92ac5c13|service/derp/service.go|M +1/−1|NewService|改 c2b9ebd5d ≈bc74b2031|同路径|
|821 a92ac5c13|service/resolved/resolve1.go|M +1/−2|wrapError|同 c2b9ebd5d ≈bc74b2031|同路径|
|821 a92ac5c13|transport/http/client_h3.go|M +1/−2|SendDatagram|改 c2b9ebd5d ≈4890364d6|FIX-06 同路径|
|821 a92ac5c13|transport/http/server_h3.go|M +1/−2|SendDatagram|改 c2b9ebd5d ≈4890364d6|FIX-06 同路径|
|821 a92ac5c13|transport/v2raywebsocket/conn.go|M +1/−2|wrapWsError|改 c2b9ebd5d ≈bc74b2031|同路径|
|823 9c13ba110|service/oomkiller/badcleanup.go|M +10/−2|Clear|同 c2b9ebd5d ≈169c60e4a|同路径|
|823 9c13ba110|service/oomkiller/badcleanup_jsonv2.go|A +23/−0|badCleanup|同 c2b9ebd5d ≈169c60e4a|未定位|
|824 7cca54037|cmd/sing-box/generate_completions.go|M +1/−1||同 c2b9ebd5d ≈169c60e4a|同路径|
|824 7cca54037|cmd/sing-box/main.go|M +1/−1||同 c2b9ebd5d ≈169c60e4a|同路径|
|825 bc83649e7|transport/http/server_h2.go|M +4/−3|serveConnect|改 c2b9ebd5d ≈69a243837|FIX-06 同路径|
|826 f6cc046fa|protocol/tailscale/tailcat_derp.go|M +2/−2|newTailcatDERP|改 c2b9ebd5d ≈92ea9a04f|FIX-08 同路径|
|826 f6cc046fa|protocol/tailscale/tailcat_node.go|M +4/−4|start,userName,onDERPRecv,onMeow,loopMeow|改 c2b9ebd5d ≈92ea9a04f|FIX-08 同路径|
|826 f6cc046fa|protocol/tailscale/taildrop.go|M +4/−3|IsSelfUntagged,PeerCaps,HasCapability,Self,CapMap…|改 c2b9ebd5d ≈92ea9a04f|FIX-08 同路径|
|826 f6cc046fa|protocol/tailscale/taildrop_send.go|M +6/−4|SendTaildropFile,taildropTargets|改 c2b9ebd5d ≈92ea9a04f|FIX-08 同路径|
|826 f6cc046fa|protocol/tailscale/tun_device_unix.go|M +37/−28|File,Read|离 c2b9ebd5d ≈92ea9a04f|FIX-08 同路径|
|826 f6cc046fa|protocol/tailscale/tun_device_windows.go|M +2/−2|File,Read|离 c2b9ebd5d ≈92ea9a04f|FIX-08 同路径|
|826 f6cc046fa|transport/wireguard/client_bind.go|M +33/−18|Open,receive,Send,BatchSize|离 c2b9ebd5d ≈92ea9a04f|ARCH-01/FIX-01 同路径|
|826 f6cc046fa|transport/wireguard/device_stack.go|M +1/−1|File,Read|离 c2b9ebd5d ≈92ea9a04f|ARCH-01/FIX-01 同路径|
|826 f6cc046fa|transport/wireguard/device_system.go|M +28/−9|File,Read|离 c2b9ebd5d ≈92ea9a04f|ARCH-01/FIX-01 同路径|
|827 3e6a65787|protocol/tailscale/tailssh/accept_env.go|A +86/−0|acceptClientEnv,isDangerousEnvVar,forbiddenEnvKey,matchAcceptEnvPattern|离 c2b9ebd5d ≈485c2f531|FIX-08 同路径|
|827 3e6a65787|protocol/tailscale/tailssh/conn.go|A +437/−0|Error,evaluatePolicy,matchPrincipals,mapLocalUser,isRootUser…|改 c2b9ebd5d ≈485c2f531|FIX-08 同路径|
|827 3e6a65787|protocol/tailscale/tailssh/recording.go|M +27/−33|Unwrap,recorders,newConnID,startNewRecording,notifyControl…|离 c2b9ebd5d ≈485c2f531|FIX-08 同路径|
|827 3e6a65787|protocol/tailscale/tailssh/server.go|M +269/−370|New,Start,Close,newConn,serverConfig…|改 c2b9ebd5d ≈1f436009a|FIX-08 同路径|
|827 3e6a65787|protocol/tailscale/tailssh/server_helper_unix.go|M +30/−6|userSocketDirectories,Close,newAgentListener,chownUserSocket,privilegedPortRestricted|改 c2b9ebd5d ≈485c2f531|FIX-08 同路径|
|827 3e6a65787|protocol/tailscale/tailssh/server_helper_windows.go|M +8/−0|newAgentListener,chownUserSocket,privilegedPortRestricted|改 c2b9ebd5d ≈485c2f531|FIX-08 同路径|
|827 3e6a65787|protocol/tailscale/tailssh/shell_unix.go|M +13/−3|Close|改 c2b9ebd5d ≈485c2f531|FIX-08 同路径|
|827 3e6a65787|protocol/tailscale/tailssh/user.go|M +3/−3|resolveLocalUser,lookupUser|改 c2b9ebd5d ≈1f436009a|FIX-08 同路径|
|828 c2b9ebd5d|cmd/internal/app_store_connect/main.go|M +10/−10|publishTestflight,cancelAppStore,submitAppStoreVersion|改 7612c507e ≈7612c507e|同路径|
|828 c2b9ebd5d|cmd/sing-box/cmd_api_tailscale_ssh_windows.go|M +1/−2|executeSSH|同 7612c507e ≈bc74b2031|FIX-08 同路径|
|828 c2b9ebd5d|cmd/sing-box/cmd_geoip_export.go|M +1/−2|geoipExport|同 7f20e104e ≈4890364d6|同路径|
|828 c2b9ebd5d|cmd/sing-box/generate_completions.go|M +1/−1||同 b3724b5b6 ≈169c60e4a|同路径|
|828 c2b9ebd5d|cmd/sing-box/main.go|M +1/−1||同 b3724b5b6 ≈169c60e4a|同路径|
|828 c2b9ebd5d|common/srs/binary.go|M +4/−4|readDefaultRule|同 f2a06f9e4 ≈7612c507e|同路径|
|828 c2b9ebd5d|common/tls/utls_client.go|M +1/−2|ConnectionState|改 ac752224f ≈bc74b2031|LXPORT-04 同路径|
|828 c2b9ebd5d|dns/client.go|M +2/−4|exchangeToTransport,exchangeToTransportAsync|同 7612c507e ≈bc74b2031|JJB-ARCH-05 同路径|
|828 c2b9ebd5d|dns/transport/local/local_darwin.go|M +1/−2|systemExchangeAsync|改 7612c507e ≈bc74b2031|FIX-04 同路径|
|828 c2b9ebd5d|dns/transport/quic/quic.go|M +2/−4|isQUICRetryError|改 7612c507e ≈bc74b2031|FIX-04 同路径|
|828 c2b9ebd5d|experimental/cachefile/cache.go|M +1/−2|batch|改 9448fbcf2 ≈bc74b2031|JJB-ARCH-07 同路径|
|828 c2b9ebd5d|option/lx.go|M +33/−8|resolveLXValues,canonicalLXWG|改 b77aa8c97|未定位|
|828 c2b9ebd5d|option/resolved.go|M +1/−2|UnmarshalJSONContext|同 930884ccb ≈bc74b2031|同路径|
|828 c2b9ebd5d|option/rule_nested.go|M +1/−2|appendJSONFieldNames|改 7612c507e ≈bc74b2031|同路径|
|828 c2b9ebd5d|protocol/masque/device_lx.go|M +14/−16|newTunnelDevice,Close,File,Flush,MTU…|离 a5ab1a9b4|ARCH-03/FIX-07 transport/masque/client.go|
|828 c2b9ebd5d|protocol/masque/outbound.go|M +1/−1||离 9233ff46a|ARCH-03/FIX-07 transport/masque/client.go|
|828 c2b9ebd5d|protocol/tailscale/tailcat_derp.go|M +2/−2|newTailcatDERP|改 9355cdcad ≈92ea9a04f|FIX-08 同路径|
|828 c2b9ebd5d|protocol/tailscale/tailcat_node.go|M +4/−4|start,userName,onDERPRecv,onMeow,loopMeow|改 9355cdcad ≈92ea9a04f|FIX-08 同路径|
|828 c2b9ebd5d|protocol/tailscale/taildrop.go|M +4/−3|IsSelfUntagged,PeerCaps,HasCapability,Self,CapMap…|改 9ceabd283 ≈92ea9a04f|FIX-08 同路径|
|828 c2b9ebd5d|protocol/tailscale/taildrop_send.go|M +6/−4|SendTaildropFile,taildropTargets|改 f19d29f65 ≈92ea9a04f|FIX-08 同路径|
|828 c2b9ebd5d|protocol/tailscale/tailssh/accept_env.go|A +86/−0|acceptClientEnv,isDangerousEnvVar,forbiddenEnvKey,matchAcceptEnvPattern|离 32a6b0337 ≈485c2f531|FIX-08 同路径|
|828 c2b9ebd5d|protocol/tailscale/tailssh/conn.go|A +437/−0|Error,evaluatePolicy,matchPrincipals,mapLocalUser,isRootUser…|改 32a6b0337 ≈485c2f531|FIX-08 同路径|
|828 c2b9ebd5d|protocol/tailscale/tailssh/recording.go|M +27/−33|Unwrap,recorders,newConnID,startNewRecording,notifyControl…|离 f19d29f65 ≈485c2f531|FIX-08 同路径|
|828 c2b9ebd5d|protocol/tailscale/tailssh/server.go|M +269/−370|New,Start,Close,newConn,serverConfig…|改 f19d29f65 ≈1f436009a|FIX-08 同路径|
|828 c2b9ebd5d|protocol/tailscale/tailssh/server_helper_unix.go|M +30/−6|userSocketDirectories,Close,newAgentListener,chownUserSocket,privilegedPortRestricted|改 f19d29f65 ≈485c2f531|FIX-08 同路径|
|828 c2b9ebd5d|protocol/tailscale/tailssh/server_helper_windows.go|M +8/−0|newAgentListener,chownUserSocket,privilegedPortRestricted|改 f19d29f65 ≈485c2f531|FIX-08 同路径|
|828 c2b9ebd5d|protocol/tailscale/tailssh/shell_unix.go|M +13/−3|Close|改 32a6b0337 ≈485c2f531|FIX-08 同路径|
|828 c2b9ebd5d|protocol/tailscale/tailssh/user.go|M +3/−3|resolveLocalUser,lookupUser|改 f19d29f65 ≈1f436009a|FIX-08 同路径|
|828 c2b9ebd5d|protocol/tailscale/tun_device_unix.go|M +37/−28|File,Read|离 f19d29f65 ≈92ea9a04f|FIX-08 同路径|
|828 c2b9ebd5d|protocol/tailscale/tun_device_windows.go|M +2/−2|File,Read|离 f19d29f65 ≈92ea9a04f|FIX-08 同路径|
|828 c2b9ebd5d|schema/generator.go|M +1/−2|FlattenStruct|同 3574b41fa ≈bc74b2031|同路径|
|828 c2b9ebd5d|service/derp/service.go|M +1/−1|NewService|改 f19d29f65 ≈bc74b2031|同路径|
|828 c2b9ebd5d|service/oomkiller/badcleanup.go|M +10/−2|Clear|同 99f20dda8 ≈169c60e4a|同路径|
|828 c2b9ebd5d|service/oomkiller/badcleanup_jsonv2.go|A +23/−0|badCleanup|同 99f20dda8 ≈169c60e4a|未定位|
|828 c2b9ebd5d|service/resolved/resolve1.go|M +1/−2|wrapError|同 b49b5a589 ≈bc74b2031|同路径|
|828 c2b9ebd5d|transport/http/client_h3.go|M +1/−2|SendDatagram|改 a7a422513 ≈4890364d6|FIX-06 同路径|
|828 c2b9ebd5d|transport/http/server_h2.go|M +4/−3|serveConnect|改 7ea64e642 ≈69a243837|FIX-06 同路径|
|828 c2b9ebd5d|transport/http/server_h3.go|M +1/−2|SendDatagram|改 d1990e920 ≈4890364d6|FIX-06 同路径|
|828 c2b9ebd5d|transport/v2raywebsocket/conn.go|M +1/−2|wrapWsError|改 7612c507e ≈bc74b2031|同路径|
|828 c2b9ebd5d|transport/wireguard/client_bind.go|M +31/−42|NewClientBind,hasReserved,Open,receive,Send…|离 399cff702|ARCH-01/FIX-01 同路径|
|828 c2b9ebd5d|transport/wireguard/device_stack.go|M +1/−1|File,Read|离 f19d29f65 ≈92ea9a04f|ARCH-01/FIX-01 同路径|
|828 c2b9ebd5d|transport/wireguard/device_stack_coalesce_stub_lx.go|M +1/−1|NewCoalescingWriter|离 b7cc4b827|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|828 c2b9ebd5d|transport/wireguard/device_system.go|M +28/−9|File,Read|离 f19d29f65 ≈92ea9a04f|ARCH-01/FIX-01 同路径|
|828 c2b9ebd5d|transport/wireguard/endpoint_lazy_lx.go|M +1/−1|Read|离 a9ed5b201|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|828 c2b9ebd5d|transport/wireguard/tuning_lx.go|M +13/−5|connectStandardBind|离 b77aa8c97|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|829 b77aa8c97|box_lx.go|M +5/−0|applyLXOptions|改 a9ed5b201|未定位|
|829 b77aa8c97|experimental/deprecated/constants.go|M +12/−0|size,read_datagram_count|改 cfcc6f226|同路径|
|829 b77aa8c97|option/lx.go|M +5/−3|resolveLXValues|改 b21ad4407|未定位|
|829 b77aa8c97|transport/wireguard/endpoint.go|M +0/−4|Start|离 f9f50220b|ARCH-01/FIX-01 同路径|
|829 b77aa8c97|transport/wireguard/tuning_lx.go|M +0/−16|lxTuning,tuneStandardBind|离 b7cc4b827|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|831 7ea64e642|transport/http/forward.go|M +11/−0|serveForward|改 a7a422513|FIX-06 同路径|
|831 7ea64e642|transport/http/forward_watch_lx.go|A +123/−0|newForwardWatch,start,loop,clientGone,stop…|同 |FIX-06 transport/http/client.go|
|831 7ea64e642|transport/http/server_h2.go|M +1/−0|newUpstreamConn|改 a7a422513|FIX-06 同路径|
|835 5b2f91a2f|experimental/libbox/command_client_impair_lx.go|A +66/−0|SetImpair,ScheduleImpair,GetImpairStatus|同 f680c3857 ≈f680c3857|MEM-07 experimental/libbox/command_server.go|
|837 f680c3857|experimental/libbox/command_client_impair_lx.go|A +66/−0|SetImpair,ScheduleImpair,GetImpairStatus|同  ≈5b2f91a2f|MEM-07 experimental/libbox/command_server.go|
|839 4391fe167|daemon/instance.go|M +4/−0|registerPowerReport,Context|改 20f43baec ≈9a65820a1|MEM-07 同路径|
|839 4391fe167|daemon/started_service.go|M +33/−0|Instance,WaitStartedInstance|改 20f43baec ≈20f43baec|MEM-07 同路径|
|839 4391fe167|experimental/libbox/command_server.go|M +92/−0|UpdateWIFIState,NewHTTPClient,dialContext,closeWithError,wrapError…|改 20f43baec ≈9a65820a1|MEM-07 同路径|
|839 4391fe167|experimental/libbox/config.go|M +5/−0|parseConfig,ParseConfig|改 20f43baec ≈9a65820a1|MEM-07 同路径|
|839 4391fe167|experimental/libbox/http.go|M +4/−0|PinnedSHA256|改 20f43baec ≈9a65820a1|MEM-07 同路径|
|840 93f5075d0|protocol/openconnect/client.go|M +26/−4|NewEndpoint,buildClientOptions,Start|改 20f43baec ≈20f43baec|同路径|
|843 20f43baec|daemon/instance.go|M +4/−0|registerPowerReport,Context|改 f2a06f9e4 ≈9a65820a1|MEM-07 同路径|
|843 20f43baec|daemon/started_service.go|M +33/−0|Instance,WaitStartedInstance|改 008a4f10a ≈4391fe167|MEM-07 同路径|
|843 20f43baec|experimental/libbox/command_server.go|M +92/−0|UpdateWIFIState,NewHTTPClient,dialContext,closeWithError,wrapError…|改 9a65820a1 ≈9a65820a1|MEM-07 同路径|
|843 20f43baec|experimental/libbox/config.go|M +5/−0|parseConfig,ParseConfig|改 fcbaded12 ≈9a65820a1|MEM-07 同路径|
|843 20f43baec|experimental/libbox/http.go|M +4/−0|PinnedSHA256|改 9a65820a1 ≈9a65820a1|MEM-07 同路径|
|843 20f43baec|protocol/openconnect/client.go|M +26/−4|NewEndpoint,buildClientOptions,Start|改 f9f50220b ≈93f5075d0|同路径|
|847 37e4e7e4e|common/lxtrace/trace_lx.go|M +22/−2|End,Unawaited,RouteRecorded,rootCause|改 6b410d044|未定位|
|847 37e4e7e4e|common/lxtrace/trace_stub.go|M +2/−0|Attr,Unawaited|改 82c4194a0 ≈82c4194a0|未定位|
|847 37e4e7e4e|transport/v2rayxhttp/conntest_lx.go|M +6/−2|response|改 82c4194a0 ≈82c4194a0|FIX-02 transport/v2rayxhttp/conn.go|
|848 592f734e6|protocol/group/urltest_balance_lx.go|M +1/−1|newBalancer|改 53eb0cf5a|JJB-ARCH-03 protocol/group/selector.go|
|848 592f734e6|protocol/group/urltest_rr_firstbyte_lx.go|M +29/−1|rrClock,rrNow,wrote|改 82c4194a0 ≈82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|848 592f734e6|protocol/group/urltest_rr_heal_lx.go|M +17/−17|epoch,counts,rrHealRetry,rrOpenFailed,rrProbeTimeout…|改 6a2f43614|JJB-ARCH-03 protocol/group/selector.go|
|848 592f734e6|protocol/group/urltest_rr_queue_lx.go|M +4/−4|probe,wait,rrSelfProbe|改 82c4194a0 ≈82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|848 592f734e6|protocol/group/urltest_rr_run_lx.go|M +1/−0|rrBatchBegin|改 c227f1e86|JJB-ARCH-03 protocol/group/selector.go|
|848 592f734e6|protocol/group/urltest_rr_shift_lx.go|M +3/−3|rrFirstByte,rrSilentClose,rrSilent|改 82c4194a0 ≈82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|848 592f734e6|protocol/group/urltest_rr_status_lx.go|M +1/−1|PoolHeal|改 82c4194a0 ≈82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|848 592f734e6|protocol/group/urltest_rr_track_lx.go|M +4/−4|rrOnPick,rrPoolLook,rrRunAnswer,rrInspect|改 82c4194a0 ≈82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|848 592f734e6|protocol/group/urltest_rr_udp_lx.go|M +1/−2|sent|改 82c4194a0 ≈82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|849 fcbaded12|experimental/libbox/config.go|M +5/−0|FormatConfig|改 82c4194a0 ≈82c4194a0|MEM-07 同路径|
|852 0c9b9e082|dns/rule_hits_lx.go|A +42/−0|initRuleHits,ruleMatched,RuleHits|改 2ffc7c220|JJB-ARCH-05 dns/router.go|
|852 0c9b9e082|dns/rule_hits_stub_lx.go|A +20/−0|initRuleHits,ruleMatched,RuleHits|改 2ffc7c220|JJB-ARCH-05 dns/router.go|
|852 0c9b9e082|route/rule_hits_lx.go|A +63/−0|initRuleHits,countRuleHit,countPreMatchHit,RuleHits|改 2ffc7c220|JJB-ARCH-03 route/route.go|
|852 0c9b9e082|route/rule_hits_stub_lx.go|A +20/−0|initRuleHits,countRuleHit,countPreMatchHit,RuleHits|改 2ffc7c220|JJB-ARCH-03 route/route.go|
|853 1e0d2e201|dns/router.go|M +5/−2|NewRouter,matchDNS,logRuleMatch|改 8dc761484|JJB-ARCH-05 同路径|
|853 1e0d2e201|route/route.go|M +8/−1|routePacketConnection,PreMatch|改 8dc761484|JJB-ARCH-03 同路径|
|853 1e0d2e201|route/router.go|M +2/−0|Initialize|改 581e45ebc ≈82c4194a0|JJB-ARCH-03 同路径|
|854 5fb636750|daemon/started_service.pb.go|M +29/−7|isConnectionTestProgress_Event,GetIsDNS,GetIndex,GetMatchCount|改 479ebbce0|MEM-07 同路径|
|854 5fb636750|daemon/started_service_command_lx.go|M +39/−10|GetRules,ruleHitsOf,hitAt|改 479ebbce0|MEM-07 daemon/started_service.go|
|854 5fb636750|experimental/libbox/command_client_command_lx.go|M +8/−0|GetRules|改 479ebbce0|MEM-07 experimental/libbox/command_server.go|
|860 479ebbce0|cmd/sing-box/cmd_api_connection_test_lx.go|M +6/−0|formatResult|同 82c4194a0 ≈82c4194a0|未定位|
|860 479ebbce0|daemon/response_headers_lx.go|A +62/−0|responseHeaderPairs,newHeaderBudget,take|改 a056c511a|MEM-07 daemon/started_service.go|
|860 479ebbce0|daemon/started_service.pb.go|M +479/−339|GetHeaders,GetError,GetResponseHeaders,GetHeadersTruncated,GetRedirects…|改 2bda63606|MEM-07 同路径|
|860 479ebbce0|daemon/started_service_command_lx.go|M +67/−13|GetURLViaOutbound|改 2bda63606|MEM-07 daemon/started_service.go|
|860 479ebbce0|daemon/started_service_conntest_lx.go|M +5/−0|runHTTP|改 02721d388|MEM-07 daemon/started_service.go|
|860 479ebbce0|experimental/libbox/command_client_command_lx.go|M +100/−6|Add,Key,Value,Link,Status…|改 a056c511a|MEM-07 experimental/libbox/command_server.go|
|860 479ebbce0|experimental/libbox/command_types_conntest_lx.go|M +30/−18|ElapsedMs,Headers,HeadersTruncated,connectionTestResultFromGRPC|改 82c4194a0 ≈82c4194a0|MEM-07 experimental/libbox/command_server.go|
|861 a056c511a|daemon/response_headers_lx.go|M +9/−9|responseHeaderPairs,newHeaderBudget|同 82c4194a0|MEM-07 daemon/started_service.go|
|861 a056c511a|experimental/libbox/command_client_command_lx.go|M +26/−22|getURLResultFromGRPC,GetURLViaOutbound|改 2bda63606|MEM-07 experimental/libbox/command_server.go|
|863 2ffc7c220|common/trafficcontrol/rule_traffic_lx.go|A +63/−0|add,RuleTrafficLx|改 82c4194a0 ≈82c4194a0|未定位|
|863 2ffc7c220|common/trafficcontrol/rule_traffic_stub_lx.go|A +10/−0|add|同 82c4194a0 ≈82c4194a0|未定位|
|863 2ffc7c220|dns/rule_hits_lx.go|M +11/−2|ruleMatched,countFinalHit|同 82c4194a0|JJB-ARCH-05 dns/router.go|
|863 2ffc7c220|dns/rule_hits_stub_lx.go|M +2/−0|ruleMatched,countFinalHit|改 82c4194a0|JJB-ARCH-05 dns/router.go|
|863 2ffc7c220|protocol/tun/queue_router_lx.go|A +23/−0|queueRouterLx,PreMatch|同 82c4194a0 ≈82c4194a0|ARCH-02 protocol/tun/inbound.go|
|863 2ffc7c220|protocol/tun/queue_router_stub_lx.go|A +11/−0|queueRouterLx|同 82c4194a0 ≈82c4194a0|ARCH-02 protocol/tun/inbound.go|
|863 2ffc7c220|route/rule_hits_lx.go|M +32/−11|countRuleHit,countPreMatchHit|改 82c4194a0|JJB-ARCH-03 route/route.go|
|863 2ffc7c220|route/rule_hits_stub_lx.go|M +2/−1|initRuleHits,countPreMatchHit|改 82c4194a0|JJB-ARCH-03 route/route.go|
|864 8dc761484|adapter/inbound.go|M +2/−0||改 cb61eae75 ≈82c4194a0|同路径|
|864 8dc761484|common/trafficcontrol/manager.go|M +2/−0|leave|同 82c4194a0 ≈82c4194a0|同路径|
|864 8dc761484|dns/router.go|M +2/−0|matchDNS,walkDNSRules|改 952641bbb|JJB-ARCH-05 同路径|
|864 8dc761484|protocol/tun/inbound.go|M +8/−2|FlushSystemDNSCache,judgeFlowLx,JudgeFlow|改 85a3914d5|ARCH-02 同路径|
|864 8dc761484|route/route.go|M +4/−2|routeConnection,routePacketConnection,PreMatch|改 08d57c150|JJB-ARCH-03 同路径|
|865 2bda63606|daemon/started_service.pb.go|M +26/−5|GetMatchCount,GetUpload,GetDownload|改 008a4f10a|MEM-07 同路径|
|865 2bda63606|daemon/started_service_command_lx.go|M +51/−2|GetRules,ruleHitsOf,bytesAt|改 008a4f10a|MEM-07 daemon/started_service.go|
|865 2bda63606|experimental/libbox/command_client_command_lx.go|M +8/−0|GetRules|改 c21545f43|MEM-07 experimental/libbox/command_server.go|
|871 1c0c76d75|daemon/conntest_lx.go|M +2/−1||改 5cb7c335a|MEM-07 daemon/started_service.go|
|871 1c0c76d75|daemon/started_service_config_lx.go|M +8/−9|outboundConfigJSON,findConfigNode|同 82c4194a0 ≈82c4194a0|MEM-07 daemon/started_service.go|
|874 7929087ae|protocol/group/conntest_lx.go|M +2/−8|penaltyResetOnDial|改 53eb0cf5a|JJB-ARCH-03 protocol/group/selector.go|
|874 7929087ae|protocol/group/urltest.go|M +1/−1|CheckOutbounds|改 53eb0cf5a|JJB-ARCH-03 同路径|
|874 7929087ae|protocol/group/urltest_failover_lx.go|M +1/−4|failoverSelect|离 53eb0cf5a|JJB-ARCH-03 protocol/group/selector.go|
|874 7929087ae|protocol/group/urltest_hooks_lx.go|M +13/−54|initLx,startLx,selectedNowLx,dialStartLx,dialedLx…|改 53eb0cf5a|JJB-ARCH-03 protocol/group/selector.go|
|874 7929087ae|protocol/group/urltest_policy_lx.go|A +262/−0|pol,newModePolicy,mode,scheduledRun,forcedRun…|改 53eb0cf5a|JJB-ARCH-03 protocol/group/selector.go|
|874 7929087ae|protocol/group/urltest_pool_lx.go|M +1/−8|Pool|改 6a2f43614|JJB-ARCH-03 protocol/group/selector.go|
|875 53eb0cf5a|constant/proxy.go|M +6/−3|fails|改 82c4194a0 ≈82c4194a0|同路径|
|875 53eb0cf5a|option/group.go|M +2/−2|false,fastest|改 82c4194a0 ≈82c4194a0|同路径|
|875 53eb0cf5a|option/urltest_tolerance_lx.go|A +64/−0|Milliseconds,Hold,MarshalJSON,UnmarshalJSON|改 4ad9f1ff0|未定位|
|875 53eb0cf5a|protocol/group/conntest_lx.go|M +2/−2|penaltyResetOnDial,deleteHistoryOnDialError|改 6a2f43614|JJB-ARCH-03 protocol/group/selector.go|
|875 53eb0cf5a|protocol/group/urltest.go|M +5/−5|NewURLTest,DialContext,ListenPacket|改 70d985782|JJB-ARCH-03 同路径|
|875 53eb0cf5a|protocol/group/urltest_balance_lx.go|M +23/−18|isFailoverMode,warnFailoverTolerance,urltestMode|改 82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|875 53eb0cf5a|protocol/group/urltest_complaint_lx.go|A +87/−0|claim,complain|改 70d985782|JJB-ARCH-03 protocol/group/selector.go|
|875 53eb0cf5a|protocol/group/urltest_failover_lx.go|D +0/−216|failoverHeld,failoverCheck,failoverDegraded,slowerBy,probeNow…|离 82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|875 53eb0cf5a|protocol/group/urltest_hold_lx.go|A +122/−0|holdHeld,holdCheck,probeNow,holdSelect,selectForUpdate|改 c227f1e86|JJB-ARCH-03 protocol/group/selector.go|
|875 53eb0cf5a|protocol/group/urltest_hooks_lx.go|M +34/−12|initLx,startLx,pickLx,dialStartLx|改 70d985782|JJB-ARCH-03 protocol/group/selector.go|
|875 53eb0cf5a|protocol/group/urltest_ordered_lx.go|A +273/−0|mode,current,alive,scheduledRun,forcedRun…|改 78345baba|JJB-ARCH-03 protocol/group/selector.go|
|875 53eb0cf5a|protocol/group/urltest_policy_lx.go|M +34/−8|newModePolicy,mode,dialed,dialFailed,complaintRun|改 008a4f10a|JJB-ARCH-03 protocol/group/selector.go|
|876 70d985782|protocol/group/urltest.go|M +8/−2|InterfaceUpdated,loopCheck,test|改 59d7b2e52|JJB-ARCH-03 同路径|
|876 70d985782|protocol/group/urltest_complaint_lx.go|M +2/−6|complain|改 c227f1e86|JJB-ARCH-03 protocol/group/selector.go|
|876 70d985782|protocol/group/urltest_hooks_lx.go|M +1/−0||改 0e2e1f1e5|JJB-ARCH-03 protocol/group/selector.go|
|876 70d985782|protocol/group/urltest_runs_lx.go|A +195/−0|runLx,runGated,testGroupMemberLx|改 0e2e1f1e5|JJB-ARCH-03 protocol/group/selector.go|
|877 008a4f10a|daemon/started_service.go|M +4/−0|readGroups|改 02721d388|MEM-07 同路径|
|877 008a4f10a|daemon/started_service.pb.go|M +21/−8|GetMode,GetSelectedUdp|改 ca6e0c939|MEM-07 同路径|
|877 008a4f10a|daemon/started_service_command_lx.go|M +5/−12|URLTestOutbound|改 c21545f43|MEM-07 daemon/started_service.go|
|877 008a4f10a|experimental/libbox/command_types.go|M +10/−6|outboundGroupIteratorFromGRPC|改 f6b37d803|MEM-07 同路径|
|877 008a4f10a|protocol/group/urltest_policy_lx.go|M +14/−0|newModePolicy,SelectedUDPLx|改 78345baba|JJB-ARCH-03 protocol/group/selector.go|
|878 78345baba|protocol/group/urltest_ordered_lx.go|M +4/−0|dialFailed|改 0e2e1f1e5|JJB-ARCH-03 protocol/group/selector.go|
|878 78345baba|protocol/group/urltest_policy_lx.go|M +4/−0|erasesOnDialError|改 0e2e1f1e5|JJB-ARCH-03 protocol/group/selector.go|
|879 0e2e1f1e5|adapter/udp_unsupported_lx.go|A +9/−0|type,New|离 c7d211276|未定位|
|879 0e2e1f1e5|protocol/group/urltest_hooks_lx.go|M +1/−1|dialStartLx|改 c7d211276|JJB-ARCH-03 protocol/group/selector.go|
|879 0e2e1f1e5|protocol/group/urltest_ordered_lx.go|M +14/−50|alive,forcedRun,erasesOnDialError,below|改 c7d211276|JJB-ARCH-03 protocol/group/selector.go|
|879 0e2e1f1e5|protocol/group/urltest_policy_lx.go|M +2/−2|listenFailed,scheduledRun|改 c227f1e86|JJB-ARCH-03 protocol/group/selector.go|
|879 0e2e1f1e5|protocol/group/urltest_runs_lx.go|M +33/−15|testGroupMemberLx,withSingleRequestLx,singleRequestLx|改 c227f1e86|JJB-ARCH-03 protocol/group/selector.go|
|879 0e2e1f1e5|route/conn.go|M +2/−2|NewPacketConnection|改 c7d211276|MEM-05 同路径|
|879 0e2e1f1e5|route/conntest_lx.go|M +13/−0|deleteURLTestHistoryLx,logOpenErrorLx|改 c7d211276|MEM-05 route/conn_halfclose.go|
|881 c7d211276|adapter/udp_unsupported_lx.go|D +0/−9||离 |未定位|
|881 c7d211276|protocol/group/urltest_hooks_lx.go|M +4/−2|pickLx|改 c227f1e86|JJB-ARCH-03 protocol/group/selector.go|
|881 c7d211276|protocol/group/urltest_ordered_lx.go|M +314/−64|complaintRun,run,headProbing,settle,erasesOnDialError…|改 54c4156e8|JJB-ARCH-03 protocol/group/selector.go|
|881 c7d211276|route/conn.go|M +2/−2|NewPacketConnection|改 cb61eae75|MEM-05 同路径|
|881 c7d211276|route/conntest_lx.go|M +0/−13|deleteURLTestHistoryLx,logOpenErrorLx|改 c227f1e86|MEM-05 route/conn_halfclose.go|
|882 54c4156e8|protocol/group/urltest_ordered_lx.go|M +15/−6|dialFailed|改 6a2f43614|JJB-ARCH-03 protocol/group/selector.go|
|884 4ad9f1ff0|option/urltest_tolerance_lx.go|M +14/−2|UnmarshalJSON,DescribeSchema|同 82c4194a0|未定位|
|889 99f20dda8|service/oomkiller/badcleanup.go|M +10/−2|Clear|同 169c60e4a ≈169c60e4a|同路径|
|889 99f20dda8|service/oomkiller/badcleanup_jsonv2.go|A +23/−0|badCleanup|同 169c60e4a ≈169c60e4a|未定位|
|890 b3724b5b6|cmd/sing-box/generate_completions.go|M +1/−1||同 169c60e4a ≈169c60e4a|同路径|
|890 b3724b5b6|cmd/sing-box/main.go|M +1/−1||同 169c60e4a ≈169c60e4a|同路径|
|895 89d4eea09|experimental/libbox/internal/oomprofile/oomprofile.go|M +4/−14|InUseBytes,InUseObjects,inUseObjects,writeHeapProto|同 169c60e4a ≈9a65820a1|MEM-07 同路径|
|895 89d4eea09|experimental/libbox/internal/oomprofile/record_go126.go|A +17/−0|allocBytes,inUseBytes|同 169c60e4a ≈9a65820a1|MEM-07 experimental/libbox/command_server.go|
|895 89d4eea09|experimental/libbox/internal/oomprofile/record_go127.go|A +17/−0|allocBytes,inUseBytes|同 169c60e4a ≈9a65820a1|MEM-07 experimental/libbox/command_server.go|
|896 593b9b2e6|common/badtls/raw_conn.go|M +1/−1|HandlePostHandshakeMessage,WriteRecordLocked|同 169c60e4a ≈9a65820a1|同路径|
|896 593b9b2e6|common/badtls/registry.go|M +2/−2|stdTLSHandlePostHandshakeMessage,stdWriteRecordLocked|同 169c60e4a ≈9a65820a1|同路径|
|896 593b9b2e6|common/badtls/registry_utls.go|M +1/−1|utlsHandlePostHandshakeMessage,utlsWriteRecordLocked|同 169c60e4a ≈9a65820a1|LXPORT-04 同路径|
|896 593b9b2e6|common/ktls/ktls_linux.go|M +2/−2|readKernelRecord,writeKernelRecord|同 169c60e4a ≈9a65820a1|同路径|
|896 593b9b2e6|common/ktls/ktls_write.go|M +1/−1|Write,writeRecordLocked|同 169c60e4a ≈9a65820a1|同路径|
|897 5c03f548d|protocol/http/inbound.go|M +1/−2|NewConnection|改 169c60e4a ≈169c60e4a|FIX-06 同路径|
|897 5c03f548d|protocol/mixed/inbound.go|M +2/−3|newConnection|改 169c60e4a ≈169c60e4a|同路径|
|899 59d7b2e52|protocol/group/selector.go|M +5/−3|NewSelector|改 169c60e4a ≈9a65820a1|JJB-ARCH-03 同路径|
|899 59d7b2e52|protocol/group/urltest.go|M +5/−3|NewURLTest|改 169c60e4a ≈9a65820a1|JJB-ARCH-03 同路径|
|902 c9bad11f3|dns/transport/conn_pool.go|M +28/−7|Release,removeConn,acquireShared,collectShared|改 169c60e4a ≈169c60e4a|FIX-04 同路径|
|902 c9bad11f3|dns/transport/multiplexer.go|M +73/−38|Error,Unwrap,newQueryMultiplexer,Exchange,dispatch…|改 169c60e4a ≈169c60e4a|FIX-04 同路径|
|902 c9bad11f3|dns/transport/tcp.go|M +1/−0|NewTCPRaw|改 169c60e4a ≈169c60e4a|FIX-04 同路径|
|902 c9bad11f3|dns/transport/tls.go|M +1/−0|NewTLSRaw|改 169c60e4a ≈169c60e4a|FIX-04 同路径|
|903 952641bbb|dns/router.go|M +6/−0|Exchange,ExchangeAsync|改 169c60e4a ≈9a65820a1|JJB-ARCH-05 同路径|
|904 7359b0432|route/network.go|M +72/−7|Start,notifyInterfaceUpdate,notifyBindInterfaceUpdate,bindInterfaceChanged,bindInterfaceNetworks|改 169c60e4a ≈169c60e4a|JJB-ARCH-03 同路径|
|904 7359b0432|route/network_environment.go|M +6/−1|updateNetworkEnvironment|改 169c60e4a ≈169c60e4a|JJB-ARCH-03 同路径|
|905 169c60e4a|cmd/sing-box/generate_completions.go|M +1/−1||同  ≈b3724b5b6|同路径|
|905 169c60e4a|cmd/sing-box/main.go|M +1/−1||同  ≈b3724b5b6|同路径|
|905 169c60e4a|common/badtls/raw_conn.go|M +1/−1|HandlePostHandshakeMessage,WriteRecordLocked|同 9a65820a1 ≈9a65820a1|同路径|
|905 169c60e4a|common/badtls/registry.go|M +2/−2|stdTLSHandlePostHandshakeMessage,stdWriteRecordLocked|同 9a65820a1 ≈9a65820a1|同路径|
|905 169c60e4a|common/badtls/registry_utls.go|M +1/−1|utlsHandlePostHandshakeMessage,utlsWriteRecordLocked|同 9a65820a1 ≈9a65820a1|LXPORT-04 同路径|
|905 169c60e4a|common/ktls/ktls_linux.go|M +2/−2|readKernelRecord,writeKernelRecord|同 9a65820a1 ≈9a65820a1|同路径|
|905 169c60e4a|common/ktls/ktls_write.go|M +1/−1|Write,writeRecordLocked|同 9a65820a1 ≈9a65820a1|同路径|
|905 169c60e4a|dns/router.go|M +6/−0|Exchange,ExchangeAsync|改 82c4194a0 ≈9a65820a1|JJB-ARCH-05 同路径|
|905 169c60e4a|dns/transport/conn_pool.go|M +28/−7|Release,removeConn,acquireShared,collectShared|改 6a12d5af2 ≈c9bad11f3|FIX-04 同路径|
|905 169c60e4a|dns/transport/multiplexer.go|M +73/−38|Error,Unwrap,newQueryMultiplexer,Exchange,dispatch…|改 6a12d5af2 ≈c9bad11f3|FIX-04 同路径|
|905 169c60e4a|dns/transport/tcp.go|M +1/−0|NewTCPRaw|改 6a12d5af2 ≈c9bad11f3|FIX-04 同路径|
|905 169c60e4a|dns/transport/tls.go|M +1/−0|NewTLSRaw|改 6a12d5af2 ≈c9bad11f3|FIX-04 同路径|
|905 169c60e4a|experimental/libbox/internal/oomprofile/oomprofile.go|M +4/−14|InUseBytes,InUseObjects,inUseObjects,writeHeapProto|同 9a65820a1 ≈9a65820a1|MEM-07 同路径|
|905 169c60e4a|experimental/libbox/internal/oomprofile/record_go126.go|A +17/−0|allocBytes,inUseBytes|同 9a65820a1 ≈9a65820a1|MEM-07 experimental/libbox/command_server.go|
|905 169c60e4a|experimental/libbox/internal/oomprofile/record_go127.go|A +17/−0|allocBytes,inUseBytes|同 9a65820a1 ≈9a65820a1|MEM-07 experimental/libbox/command_server.go|
|905 169c60e4a|protocol/group/selector.go|M +5/−3|NewSelector|改 9a65820a1 ≈9a65820a1|JJB-ARCH-03 同路径|
|905 169c60e4a|protocol/group/urltest.go|M +5/−3|NewURLTest|改 c227f1e86 ≈9a65820a1|JJB-ARCH-03 同路径|
|905 169c60e4a|protocol/http/inbound.go|M +1/−2|NewConnection|改 a7a422513 ≈5c03f548d|FIX-06 同路径|
|905 169c60e4a|protocol/mixed/inbound.go|M +2/−3|newConnection|改 a7a422513 ≈5c03f548d|同路径|
|905 169c60e4a|route/network.go|M +72/−7|Start,notifyInterfaceUpdate,notifyBindInterfaceUpdate,bindInterfaceChanged,bindInterfaceNetworks|改 3f5816f6e ≈7359b0432|JJB-ARCH-03 同路径|
|905 169c60e4a|route/network_environment.go|M +6/−1|updateNetworkEnvironment|改 3f5816f6e ≈7359b0432|JJB-ARCH-03 同路径|
|905 169c60e4a|service/oomkiller/badcleanup.go|M +10/−2|Clear|同  ≈99f20dda8|同路径|
|905 169c60e4a|service/oomkiller/badcleanup_jsonv2.go|A +23/−0|badCleanup|同  ≈99f20dda8|未定位|
|914 ca6e0c939|daemon/started_service.pb.go|M +254/−214|GetNatTypeSupported,GetStage,GetRouted,GetRootCause,GetStagesTruncated|改 81ca3d63c|MEM-07 同路径|
|915 02721d388|daemon/packet_pipe_lx.go|A +241/−0|close,newPacketPipeEnd,read,send,setReadDeadline…|同 82c4194a0 ≈82c4194a0|MEM-07 daemon/started_service.go|
|915 02721d388|daemon/started_service.go|M +6/−0|StartSTUNTest|改 6b410d044|MEM-07 同路径|
|915 02721d388|daemon/started_service_conntest_lx.go|M +14/−5|recordRouteError,beginRefusedRoute|改 6b410d044|MEM-07 daemon/started_service.go|
|915 02721d388|daemon/started_service_stun_lx.go|A +301/−0|startSTUNTestLx,stunServerAddress,run,waitRoute,waitRouteClosed…|改 02a8fe23b|MEM-07 daemon/started_service.go|
|915 02721d388|daemon/started_service_stun_lx_stub.go|A +12/−0|startSTUNTestLx|同 82c4194a0 ≈82c4194a0|MEM-07 daemon/started_service.go|
|916 736b4fd58|experimental/libbox/command_client_stun_lx.go|A +94/−0|StartSTUNTestWithStages,deliverSTUNTestStagesEvent|改 02a8fe23b|MEM-07 experimental/libbox/command_server.go|
|916 736b4fd58|experimental/libbox/command_types_stun_lx.go|A +34/−0|router,stages,OnProgress,OnStage,OnResult…|改 02a8fe23b|MEM-07 experimental/libbox/command_server.go|
|917 6aea3e492|cmd/sing-box/cmd_api_stun.go|M +3/−0|runAPISTUN|同 82c4194a0 ≈82c4194a0|同路径|
|917 6aea3e492|cmd/sing-box/cmd_api_stun_lx.go|A +45/−0|writeSTUNStageLx|同 82c4194a0 ≈82c4194a0|未定位|
|917 6aea3e492|cmd/sing-box/cmd_api_stun_lx_stub.go|A +9/−0|writeSTUNStageLx|同 82c4194a0 ≈82c4194a0|未定位|
|918 6a2f43614|protocol/group/conntest_lx.go|M +9/−6|mode,traceGroup,balancedPicked,balancedRetrying|改 c227f1e86|JJB-ARCH-03 protocol/group/selector.go|
|918 6a2f43614|protocol/group/urltest_ordered_lx.go|M +2/−2|singleSelection,dialFailed|改 c227f1e86|JJB-ARCH-03 protocol/group/selector.go|
|918 6a2f43614|protocol/group/urltest_penalty_lx.go|M +2/−2|selectPenaltyAware,penaltyFailoverDial|改 c227f1e86|JJB-ARCH-03 protocol/group/selector.go|
|918 6a2f43614|protocol/group/urltest_pool_lx.go|M +1/−1|selectBalanced|同 82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|918 6a2f43614|protocol/group/urltest_rr_heal_lx.go|M +1/−1|rrHealRetry|改 82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|920 02a8fe23b|daemon/started_service_stun_lx.go|M +13/−2|run|改 82c4194a0|MEM-07 daemon/started_service.go|
|920 02a8fe23b|experimental/libbox/command_client_stun_lx.go|M +3/−5|deliverSTUNTestStagesEvent|改 82c4194a0|MEM-07 experimental/libbox/command_server.go|
|920 02a8fe23b|experimental/libbox/command_types_stun_lx.go|M +8/−1|test|改 82c4194a0|MEM-07 experimental/libbox/command_server.go|
|925 26a7dd7d3|common/stun/rto_lx.go|A +23/−0|clampRTOLx|同 82c4194a0 ≈82c4194a0|未定位|
|925 26a7dd7d3|common/stun/stun.go|M +9/−4|Run,detectNATMapping|同 82c4194a0 ≈82c4194a0|同路径|
|931 a1a2bff52|lxd/daemon.go|M +2/−0|Run|改 2d45eef05|未定位|
|931 a1a2bff52|lxd/nofile.go|A +8/−0|daemon|同 82c4194a0 ≈82c4194a0|未定位|
|931 a1a2bff52|lxd/nofile_linux.go|A +97/−0|raiseServiceNofile,raiseNofile|同 82c4194a0 ≈82c4194a0|未定位|
|931 a1a2bff52|lxd/nofile_stub.go|A +7/−0|raiseServiceNofile|同 82c4194a0 ≈82c4194a0|未定位|
|931 a1a2bff52|lxd/service_linux.go|M +8/−2|systemdUnit|改 82c4194a0 ≈82c4194a0|未定位|
|933 6b410d044|common/lxtrace/trace_lx.go|M +22/−4|OutboundsOf,unfoldSelectors,UnfoldSelectors|改 5cb7c335a|未定位|
|933 6b410d044|daemon/started_service.go|M +7/−0|StartNetworkQualityTest|改 f6b37d803|MEM-07 同路径|
|933 6b410d044|daemon/started_service_conntest_lx.go|M +17/−2|detourType|改 5cb7c335a|MEM-07 daemon/started_service.go|
|933 6b410d044|daemon/started_service_nq_lx.go|A +244/−0|networkQualityDialerLx,DialContext,ListenPacket,QueryOptions,closeAll…|改 82c4194a0 ≈82c4194a0|MEM-07 daemon/started_service.go|
|933 6b410d044|daemon/started_service_nq_lx_stub.go|A +17/−0|networkQualityDialerLx|改 82c4194a0 ≈82c4194a0|MEM-07 daemon/started_service.go|
|935 f7429f398|experimental/libbox/tun.go|M +1/−1|GetInet6Address|改 7be691602 ≈9a65820a1|MEM-07 同路径|
|936 85a3914d5|protocol/tun/inbound.go|M +5/−32|NewInbound,JudgeFlow,isDNSHijackDestination,NewConnectionEx,NewPacketConnectionEx…|改 7be691602 ≈7be691602|ARCH-02 同路径|
|937 3f5816f6e|common/dialer/default.go|M +6/−6|NewDefault|改 cb61eae75|同路径|
|937 3f5816f6e|route/network.go|M +19/−41|Start,UpdateInterfaces,notifyInterfaceUpdate,notifyBindInterfaceUpdate,bindInterfaceChanged…|改 7be691602 ≈7be691602|JJB-ARCH-03 同路径|
|937 3f5816f6e|route/network_environment.go|M +1/−6|updateNetworkEnvironment|改 7be691602 ≈7be691602|JJB-ARCH-03 同路径|
|938 cb61eae75|adapter/inbound.go|M +2/−4||改 7be691602 ≈7be691602|同路径|
|938 cb61eae75|common/dialer/default.go|M +11/−23|DialContext,isLinkScoped,DialParallelNetwork,ListenPacket,ICMPControl…|改 7be691602|同路径|
|938 cb61eae75|common/dialer/default_parallel_interface.go|M +6/−6|dialParallelInterface,dialParallelInterfaceFastFallback,ListenPacket,serialInterfaceControl|改 7be691602 ≈9a65820a1|同路径|
|938 cb61eae75|common/dialer/dialer.go|M +2/−2|domainResolveQueryOptions|改 7be691602 ≈9a65820a1|同路径|
|938 cb61eae75|common/dialer/resolve.go|M +6/−9|Upstream,DialContext,DialParallelNetwork,ListenSerialNetworkPacket|改 7be691602 ≈9a65820a1|同路径|
|938 cb61eae75|option/rule_action.go|M +29/−2|MarshalJSON,UnmarshalJSON,DescribeSchema|改 7be691602 ≈7be691602|同路径|
|938 cb61eae75|protocol/direct/outbound.go|M +5/−5|DialParallel,DialParallelNetwork,ListenSerialNetworkPacket|改 3fdfb55d1|同路径|
|938 cb61eae75|route/conn.go|M +3/−3|NewConnection,NewPacketConnection|改 7be691602 ≈7be691602|MEM-05 同路径|
|938 cb61eae75|route/rule/rule_action.go|M +0/−8|Descriptions|改 7be691602 ≈7be691602|JJB-ARCH-03 同路径|
|939 6a12d5af2|dns/transport/conn_pool.go|M +74/−56|newConnPoolState,Release,releaseSlot,retireShared,removeConn…|改 7be691602|FIX-04 同路径|
|939 6a12d5af2|dns/transport/multiplexer.go|M +187/−78|monotonicNow,refreshDeadline,updateKeepalive,isAlive,Error…|改 7be691602 ≈7be691602|FIX-04 同路径|
|939 6a12d5af2|dns/transport/tcp.go|M +70/−14|NewTCPRaw,setConnDeadline,readMessage,ReadMessage,writeMessage…|改 7be691602 ≈7be691602|FIX-04 同路径|
|939 6a12d5af2|dns/transport/tls.go|M +1/−7|NewTLSRaw|同 7be691602 ≈7be691602|FIX-04 同路径|
|940 67e6c92cd|protocol/dns/outbound.go|M +21/−2|ListenPacket,NewConnection|同 7be691602 ≈9a65820a1|JJB-ARCH-05 同路径|
|940 67e6c92cd|protocol/http/outbound.go|M +6/−7|NewOutbound|改 7be691602 ≈7be691602|FIX-06 同路径|
|940 67e6c92cd|protocol/socks/outbound.go|M +1/−3|NewOutbound|改 7be691602 ≈9a65820a1|同路径|
|941 4286dc615|common/tls/client.go|M +7/−2|dialContext|改 7be691602 ≈9a65820a1|LXPORT-04 同路径|
|941 4286dc615|common/tls/reality_client.go|M +19/−10|newRealityClient,ClientHandshake,realityClientFallback|改 7be691602|LXPORT-04 同路径|
|941 4286dc615|transport/v2raygrpc/client.go|M +1/−0|NewClient|改 7be691602 ≈9a65820a1|同路径|
|941 4286dc615|〔略〕|M +14/−10|Info,ClientHandshake|同 7be691602 ≈9a65820a1|同路径|
|942 3fdfb55d1|constant/network.go|M +0/−2||改 7be691602 ≈7be691602|同路径|
|942 3fdfb55d1|protocol/direct/outbound.go|M +1/−1|NewOutbound|改 7be691602|同路径|
|951 ac752224f|common/tls/utls_client.go|M +20/−8|HandshakeContext|改 7be691602 ≈9a65820a1|LXPORT-04 同路径|
|953 7be691602|adapter/inbound.go|M +2/−4||改 82c4194a0 ≈cb61eae75|同路径|
|953 7be691602|common/dialer/default.go|M +17/−29|NewDefault,DialContext,isLinkScoped,DialParallelNetwork,ListenPacket…|改 b49b5a589|同路径|
|953 7be691602|common/dialer/default_parallel_interface.go|M +6/−6|dialParallelInterface,dialParallelInterfaceFastFallback,ListenPacket,serialInterfaceControl|改 9a65820a1 ≈9a65820a1|同路径|
|953 7be691602|common/dialer/dialer.go|M +2/−2|domainResolveQueryOptions|改 9a65820a1 ≈9a65820a1|同路径|
|953 7be691602|common/dialer/resolve.go|M +6/−9|Upstream,DialContext,DialParallelNetwork,ListenSerialNetworkPacket|同 9a65820a1 ≈9a65820a1|同路径|
|953 7be691602|common/tls/client.go|M +7/−2|dialContext|改 9a65820a1 ≈9a65820a1|LXPORT-04 同路径|
|953 7be691602|common/tls/reality_client.go|M +19/−10|newRealityClient,ClientHandshake,realityHelloCarriesHybridShare,realityClientFallback|改 9a65820a1 ≈9a65820a1|LXPORT-04 同路径|
|953 7be691602|common/tls/utls_client.go|M +20/−8|HandshakeContext|改 ece76e0cb ≈9a65820a1|LXPORT-04 同路径|
|953 7be691602|constant/network.go|M +0/−2||改 cfcc6f226 ≈3fdfb55d1|同路径|
|953 7be691602|dns/transport/conn_pool.go|M +76/−57|newConnPoolState,Release,releaseSlot,retireShared,removeConn…|同 9a65820a1|FIX-04 同路径|
|953 7be691602|dns/transport/conntest_lx.go|M +4/−3|installedLx,releaseProbeOwnedLx|同 82c4194a0 ≈82c4194a0|FIX-04 dns/transport/multiplexer.go|
|953 7be691602|dns/transport/multiplexer.go|M +187/−78|monotonicNow,refreshDeadline,updateKeepalive,isAlive,Error…|改 9a65820a1 ≈6a12d5af2|FIX-04 同路径|
|953 7be691602|dns/transport/tcp.go|M +70/−14|NewTCPRaw,setConnDeadline,readMessage,ReadMessage,writeMessage…|改 9a65820a1 ≈6a12d5af2|FIX-04 同路径|
|953 7be691602|dns/transport/tls.go|M +1/−7|NewTLSRaw|同 9a65820a1 ≈6a12d5af2|FIX-04 同路径|
|953 7be691602|experimental/libbox/tun.go|M +1/−1|GetInet6Address|改 9a65820a1 ≈9a65820a1|MEM-07 同路径|
|953 7be691602|option/rule_action.go|M +29/−2|MarshalJSON,UnmarshalJSON,DescribeSchema|改 c04cd3a61 ≈cb61eae75|同路径|
|953 7be691602|protocol/direct/outbound.go|M +6/−6|NewOutbound,DialParallel,DialParallelNetwork,ListenSerialNetworkPacket|改 ca477df3f|同路径|
|953 7be691602|protocol/dns/outbound.go|M +21/−2|ListenPacket,NewConnection|同 9a65820a1 ≈9a65820a1|JJB-ARCH-05 同路径|
|953 7be691602|protocol/http/outbound.go|M +6/−7|NewOutbound|改 01fec038c ≈67e6c92cd|FIX-06 同路径|
|953 7be691602|protocol/socks/outbound.go|M +1/−3|NewOutbound|改 01fec038c ≈9a65820a1|同路径|
|953 7be691602|protocol/tun/inbound.go|M +5/−32|NewInbound,judgeFlowLx,isDNSHijackDestination,NewConnectionEx,NewPacketConnectionEx…|改 82c4194a0 ≈85a3914d5|ARCH-02 同路径|
|953 7be691602|route/conn.go|M +3/−3|NewConnection,NewPacketConnection|改 cfcc6f226 ≈cb61eae75|MEM-05 同路径|
|953 7be691602|route/network.go|M +19/−41|Start,UpdateInterfaces,notifyInterfaceUpdate,notifyBindInterfaceUpdate,bindInterfaceChanged…|改 cfcc6f226 ≈3f5816f6e|JJB-ARCH-03 同路径|
|953 7be691602|route/network_environment.go|M +1/−6|updateNetworkEnvironment|改 14a433383 ≈3f5816f6e|JJB-ARCH-03 同路径|
|953 7be691602|route/rule/rule_action.go|M +0/−8|Descriptions|改 9a65820a1 ≈cb61eae75|JJB-ARCH-03 同路径|
|953 7be691602|transport/v2raygrpc/client.go|M +1/−0|NewClient|改 9a65820a1 ≈9a65820a1|同路径|
|953 7be691602|〔略〕|M +14/−10|Info,ClientHandshake|同 9a65820a1 ≈9a65820a1|同路径|
|956 01fec038c|common/lxhandshake/handshake.go|A +143/−0|Error,Timeout,Temporary,Unwrap,Err…|同 82c4194a0 ≈82c4194a0|未定位|
|956 01fec038c|protocol/http/handshake_lx.go|A +79/−0|DialContext,dialHTTPWithHandshakeTimeoutLx|离 |FIX-06 transport/http/forward.go|
|956 01fec038c|protocol/http/outbound.go|M +6/−1|NewOutbound,DialContext|改 a7a422513|FIX-06 同路径|
|956 01fec038c|protocol/socks/outbound.go|M +10/−0|NewOutbound,DialContext,ListenPacket|改 82c4194a0 ≈82c4194a0|同路径|
|968 81ca3d63c|cmd/sing-box/cmd_api_dns_lx.go|A +36/−0|init|同 82c4194a0 ≈82c4194a0|未定位|
|968 81ca3d63c|daemon/started_service.pb.go|M +70/−67||改 f6b37d803|MEM-07 同路径|
|968 81ca3d63c|daemon/started_service_dnscache_lx.go|A +35/−0|ClearDNSCache|同 82c4194a0 ≈82c4194a0|MEM-07 daemon/started_service.go|
|968 81ca3d63c|daemon/started_service_dnscache_lx_stub.go|A +16/−0|ClearDNSCache|同 82c4194a0 ≈82c4194a0|MEM-07 daemon/started_service.go|
|968 81ca3d63c|daemon/started_service_grpc.pb.go|M +43/−0|GetImpairStatus,ClearDNSCache,_StartedService_GetImpairStatus_Handler,_StartedService_ClearDNSCache_Handler|改 c21545f43|MEM-07 同路径|
|968 81ca3d63c|experimental/libbox/command_client_dnscache_lx.go|A +23/−0|ClearDNSCache|同 82c4194a0 ≈82c4194a0|MEM-07 experimental/libbox/command_server.go|
|976 6eb24f99a|lxd/initsystem.go|M +11/−0|readPid1Comm|同 82c4194a0 ≈82c4194a0|未定位|
|985 c06f8052c|common/srs/inspect_domain_lx.go|A +305/−0|lxDomainSet,lxAdGuardSet,bit,countZeros,selectOne…|改 82c4194a0 ≈82c4194a0|未定位|
|985 c06f8052c|common/srs/inspect_lx.go|A +405/−0|InspectFile,Inspect,rule,logicalRule,lxCut…|改 82c4194a0 ≈82c4194a0|未定位|
|985 c06f8052c|experimental/libbox/ruleset_inspect_lx.go|A +17/−0|InspectRuleSet|改 82c4194a0 ≈82c4194a0|MEM-07 experimental/libbox/command_server.go|
|990 5cb7c335a|common/lxtrace/trace_lx.go|M +32/−1|New,emitLoop,Flush,emit|改 db9b641cb ≈db9b641cb|未定位|
|990 5cb7c335a|daemon/conntest_lx.go|M +4/−0||改 db9b641cb ≈db9b641cb|MEM-07 daemon/started_service.go|
|990 5cb7c335a|daemon/started_service_conntest_lx.go|M +5/−0|run|改 db9b641cb ≈db9b641cb|MEM-07 daemon/started_service.go|
|992 db9b641cb|common/lxtrace/trace_lx.go|M +32/−1|New,emitLoop,Flush,emit|改 82c4194a0 ≈5cb7c335a|未定位|
|992 db9b641cb|daemon/conntest_lx.go|M +4/−0||改 82c4194a0 ≈5cb7c335a|MEM-07 daemon/started_service.go|
|992 db9b641cb|daemon/started_service_conntest_lx.go|M +5/−0|run|改 82c4194a0 ≈5cb7c335a|MEM-07 daemon/started_service.go|
|994 399cff702|transport/wireguard/client_bind.go|M +13/−1|SetMark,SendVerbatim,send,Send|离 82c4194a0 ≈82c4194a0|ARCH-01/FIX-01 同路径|
|999 c227f1e86|protocol/group/conntest_lx.go|M +8/−16|mode,balancedPicked,balancedRetried,penaltyResetOnDial|同 82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|999 c227f1e86|protocol/group/site_on_open_lx.go|M +1/−1||同 82c4194a0 ≈82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|999 c227f1e86|protocol/group/urltest.go|M +8/−8|PerformUpdateCheck,DialContext,test|改 82c4194a0|JJB-ARCH-03 同路径|
|999 c227f1e86|protocol/group/urltest_complaint_lx.go|M +19/−4|claim,complainAll,complain|改 82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|999 c227f1e86|protocol/group/urltest_hold_lx.go|M +48/−46|holdHeld,holdCheck|改 82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|999 c227f1e86|protocol/group/urltest_hooks_lx.go|M +34/−28|selectedNowLx,dialStartLx,dialedLx,dialFailedLx,afterTestLx…|改 5587e8bca|JJB-ARCH-03 protocol/group/selector.go|
|999 c227f1e86|protocol/group/urltest_ordered_lx.go|M +2/−2|afterFullRun,complaintRun|改 82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|999 c227f1e86|protocol/group/urltest_penalty_lx.go|M +345/−234|isPathDeadDialError,value,penaltySiteOnOpen,penaltyAt,pathDead…|改 5587e8bca|JJB-ARCH-03 protocol/group/selector.go|
|999 c227f1e86|protocol/group/urltest_policy_lx.go|M +54/−60|SelectedUDPLx,complaintRun,forcedRun,afterFullRun|改 82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|999 c227f1e86|protocol/group/urltest_rr_fill_lx.go|M +5/−4|onProbeAliveLx|改 747f73a93|JJB-ARCH-03 protocol/group/selector.go|
|999 c227f1e86|protocol/group/urltest_rr_run_lx.go|M +7/−5|rrBatchBegin,probeHook|改 747f73a93|JJB-ARCH-03 protocol/group/selector.go|
|999 c227f1e86|protocol/group/urltest_runs_lx.go|M +36/−13|runGated,testGroupMemberLx,goRequestLx|改 5587e8bca|JJB-ARCH-03 protocol/group/selector.go|
|999 c227f1e86|protocol/group/urltest_selected_lx.go|M +2/−2|setSelectedUDPLx|改 82c4194a0 ≈82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|999 c227f1e86|protocol/group/urltest_status_lx.go|A +104/−0|fastestLx,KeepsSelectionOnOpenErrorLx,PenaltiesLx,ToleranceLx,IntervalLx…|改 5587e8bca|JJB-ARCH-03 protocol/group/selector.go|
|999 c227f1e86|protocol/group/urltest_urgent_lx.go|A +474/−0|urgentIndex,orderS1,freshAnswers,fullRun,urgentBegin…|改 82c4194a0 ≈82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|999 c227f1e86|route/conntest_lx.go|M +15/−1|resolveSelectorsLx|同 82c4194a0 ≈82c4194a0|MEM-05 route/conn_halfclose.go|
|1000 f6b37d803|daemon/group_status_lx.go|A +30/−0|fillURLTestStatusLx|改 c21545f43|MEM-07 daemon/started_service.go|
|1000 f6b37d803|daemon/started_service.go|M +8/−0|readGroups|改 c21545f43|MEM-07 同路径|
|1000 f6b37d803|daemon/started_service.pb.go|M +95/−6|GetSelectedUdp,GetTolerance,GetHold,GetIntervalSeconds,GetCheckRunning…|改 77a6cc696|MEM-07 同路径|
|1000 f6b37d803|experimental/libbox/command_types.go|M +22/−1|outboundGroupIteratorFromGRPC|改 c21545f43|MEM-07 同路径|
|1005 77a6cc696|adapter/idle_suspend_lx.go|M +3/−0|it|改 82c4194a0 ≈82c4194a0|未定位|
|1005 77a6cc696|daemon/started_service.pb.go|M +3/−2|failed|改 c21545f43|MEM-07 同路径|
|1005 77a6cc696|protocol/tailscale/certificate_provider.go|M +10/−1|Start|改 82c4194a0 ≈82c4194a0|FIX-08 同路径|
|1005 77a6cc696|protocol/tailscale/endpoint.go|M +14/−2|References,startStage,DialContext|改 82c4194a0 ≈82c4194a0|FIX-08 同路径|
|1005 77a6cc696|protocol/tailscale/ping.go|M +5/−0|StartTailscalePing|改 82c4194a0 ≈82c4194a0|FIX-08 同路径|
|1005 77a6cc696|protocol/tailscale/start_failure_lx.go|A +178/−0|startStageLx,failStartLx,notReadyLx,failedStatusLx,subscribeFailedStatusLx…|改 2efe89e36|FIX-08 protocol/tailscale/endpoint.go|
|1005 77a6cc696|protocol/tailscale/status.go|M +5/−0|Load,subscribeFailedStatusLx|改 82c4194a0 ≈82c4194a0|FIX-08 同路径|
|1005 77a6cc696|protocol/tailscale/status_lx.go|M +3/−0|Load,failedStatusLx|改 82c4194a0 ≈82c4194a0|FIX-08 protocol/tailscale/endpoint.go|
|1005 77a6cc696|protocol/tailscale/toggle_lx.go|M +2/−0|Enabled|改 82c4194a0 ≈82c4194a0|FIX-08 protocol/tailscale/endpoint.go|
|1006 13f63a6cc|lxd/admin.go|M +5/−0|adminHandler|改 bb6f53aeb|未定位|
|1006 13f63a6cc|lxd/tailscale_state.go|A +296/−0|tailscaleStateRoot,handleTailscaleStateList,handleTailscaleStateDelete,tailscaleStatePath,checkTailscaleStateRoot…|改 2d45eef05|FIX-08 protocol/tailscale/endpoint.go|
|1009 2efe89e36|protocol/tailscale/start_failure_lx.go|M +19/−28|setAsideCorruptStateLx,stateFileParseErrorLx,stateFileSealedLx,removeOlderCorruptStatesLx|改 f31f6f36c|FIX-08 protocol/tailscale/endpoint.go|
|1011 f31f6f36c|protocol/tailscale/start_failure_lx.go|M +33/−0|removeOlderCorruptStatesLx,stateFileParseErrorLx,stateFileSealedLx|改 82c4194a0|FIX-08 protocol/tailscale/endpoint.go|
|1013 5587e8bca|protocol/group/urltest_hooks_lx.go|M +1/−0|urlTestLx|改 82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|1013 5587e8bca|protocol/group/urltest_penalty_lx.go|M +11/−1|penaltyOf,penaltyBookAdd,penaltyResetAll|改 c21545f43|JJB-ARCH-03 protocol/group/selector.go|
|1013 5587e8bca|protocol/group/urltest_runs_lx.go|M +26/−1|notifyRunStateLx,runLx,runGated|改 c21545f43|JJB-ARCH-03 protocol/group/selector.go|
|1013 5587e8bca|protocol/group/urltest_status_lx.go|M +6/−6|IntervalLx,RunStateLx|改 af2b25dca|JJB-ARCH-03 protocol/group/selector.go|
|1014 2d45eef05|cmd/sing-box/cmd_lxd_lx.go|M +4/−3|lxdDaemonOptions|改 3156349e7|未定位|
|1014 2d45eef05|lxd/apply.go|M +3/−0|cleaned|改 3156349e7|未定位|
|1014 2d45eef05|lxd/daemon.go|M +3/−0|Run|改 3156349e7|未定位|
|1014 2d45eef05|lxd/daemonconfig.go|M +7/−0|state|改 3156349e7|未定位|
|1014 2d45eef05|lxd/tailscale_state.go|M +153/−36|tailscaleStateRoot,tailscaleStateRoots,cleanTailscaleStateRoots,handleTailscaleStateList,listTailscaleStateRoot…|改 3156349e7|FIX-08 protocol/tailscale/endpoint.go|
|1014 2d45eef05|lxd/tailscale_state_other.go|A +11/−0|trustedSymlink|同 82c4194a0 ≈82c4194a0|FIX-08 protocol/tailscale/endpoint.go|
|1014 2d45eef05|lxd/tailscale_state_unix.go|A +15/−0|trustedSymlink|同 82c4194a0 ≈82c4194a0|FIX-08 protocol/tailscale/endpoint.go|
|1020 3156349e7|cmd/sing-box/cmd_lxd_lx.go|M +3/−4|lxdDaemonOptions|改 bb6f53aeb|未定位|
|1020 3156349e7|lxd/apply.go|M +0/−3||改 b0448809b|未定位|
|1020 3156349e7|lxd/daemon.go|M +0/−3|Run|改 b0448809b|未定位|
|1020 3156349e7|lxd/daemonconfig.go|M +0/−7||改 bb6f53aeb|未定位|
|1020 3156349e7|lxd/tailscale_state.go|M +25/−86|tailscaleStateRoots,tailscaleStateRoot,cleanTailscaleStateRoots,handleTailscaleStateList,listTailscaleStateRoot|改 b0448809b|FIX-08 protocol/tailscale/endpoint.go|
|1021 c21545f43|daemon/group_status_lx.go|M +1/−1|GetGroup|同 82c4194a0|MEM-07 daemon/started_service.go|
|1021 c21545f43|daemon/started_service.go|M +1/−1|SubscribeGroups|改 82c4194a0|MEM-07 同路径|
|1021 c21545f43|daemon/started_service.pb.go|M +301/−222|GetLastCheckTime,GetItemsTotal,GetPoolSize,GetGroupTag,Reset…|改 3a05f6298|MEM-07 同路径|
|1021 c21545f43|daemon/started_service_command_lx.go|M +86/−3|hitAt,GetGroups,readGroupListLx,fillGroupCountsLx,leanGroupItemsLx…|改 82c4194a0|MEM-07 daemon/started_service.go|
|1021 c21545f43|daemon/started_service_command_lx_stub.go|M +10/−0|GetGroups,GetGroup,readGroupListLx|改 82c4194a0 ≈82c4194a0|MEM-07 daemon/started_service.go|
|1021 c21545f43|daemon/started_service_grpc.pb.go|M +45/−0|GetGroups,GetGroup,_StartedService_GetGroups_Handler,_StartedService_GetGroup_Handler|改 82c4194a0|MEM-07 同路径|
|1021 c21545f43|experimental/libbox/command_client_command_lx.go|M +14/−0|GetGroups,GetGroup|改 82c4194a0|MEM-07 experimental/libbox/command_server.go|
|1021 c21545f43|experimental/libbox/command_types.go|M +9/−2|outboundGroupIteratorFromGRPC|改 82c4194a0|MEM-07 同路径|
|1021 c21545f43|protocol/group/urltest_penalty_lx.go|M +1/−11|penaltyOf,penaltyBookAdd,penaltyResetAll|改 82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|1021 c21545f43|protocol/group/urltest_runs_lx.go|M +0/−13|notifyRunStateLx,runLx,runGated|改 af2b25dca|JJB-ARCH-03 protocol/group/selector.go|
|1023 b0448809b|lxd/apply.go|M +24/−5|Apply,startCore,Rollback|改 bb6f53aeb|未定位|
|1023 b0448809b|lxd/daemon.go|M +16/−5|Run,bootstrap|改 bb6f53aeb|未定位|
|1023 b0448809b|lxd/tailscale_path.go|A +447/−0|Error,tailscaleNodeName,tailscaleCoreConfig,expandConfigPath,validStateSegment…|改 ea20f75a6|FIX-08 protocol/tailscale/endpoint.go|
|1023 b0448809b|lxd/tailscale_state.go|M +26/−54|checkTailscaleStateRoot,tailscaleStateNodes,tailscaleStateUses,tailscaleStateUsesOf|改 bb6f53aeb|FIX-08 protocol/tailscale/endpoint.go|
|1024 3a05f6298|daemon/started_service.pb.go|M +3/−3|empty|改 af2b25dca|MEM-07 同路径|
|1025 094ae1ed3|cmd/sing-box/cmd_api_group_show.go|M +1/−1|runAPIGroupShow|同 82c4194a0 ≈82c4194a0|同路径|
|1025 094ae1ed3|cmd/sing-box/cmd_api_group_show_lx.go|A +25/−0|fetchGroupsForShowLx|同 82c4194a0 ≈82c4194a0|未定位|
|1027 bb6f53aeb|cmd/sing-box/cmd_lxd_lx.go|M +4/−3|lxdDaemonOptions|改 77c2c625b|未定位|
|1027 bb6f53aeb|lxd/admin.go|M +5/−2|adminHandler|改 82c4194a0|未定位|
|1027 bb6f53aeb|lxd/apply.go|M +7/−0|setActive|改 82c4194a0|未定位|
|1027 bb6f53aeb|lxd/daemon.go|M +12/−0|Run,shutdown|改 77c2c625b|未定位|
|1027 bb6f53aeb|lxd/daemonconfig.go|M +9/−0|LoadDaemonConfig|改 77c2c625b|未定位|
|1027 bb6f53aeb|lxd/tailscale_gc.go|A +457/−0|tailscaleStateRetention,newTailscaleGC,path,now,save…|改 ea20f75a6|FIX-08 protocol/tailscale/endpoint.go|
|1027 bb6f53aeb|lxd/tailscale_state.go|M +81/−6|handleTailscaleStateList,handleTailscaleStateDelete,handleTailscaleStateDeleteByTag,removeTailscaleState|改 82c4194a0|FIX-08 protocol/tailscale/endpoint.go|
|1029 ea20f75a6|lxd/tailscale_gc.go|M +15/−6|tailscaleGCPass,runTailscaleGC,tailscaleGCTick|改 77c2c625b|FIX-08 protocol/tailscale/endpoint.go|
|1029 ea20f75a6|lxd/tailscale_path.go|M +68/−91|tailscaleCoreConfig,findTailscaleEndpoints,parseTailscaleEndpoint,applyTextEdits,blankJSONComments|改 e175baff3|FIX-08 protocol/tailscale/endpoint.go|
|1031 e175baff3|lxd/tailscale_path.go|M +16/−13|findTailscaleEndpoints,parseTailscaleEndpoint,expectDelim,blankJSONComments|改 82c4194a0|FIX-08 protocol/tailscale/endpoint.go|
|1033 77c2c625b|cmd/sing-box/cmd_lxd_lx.go|M +1/−0|lxdDaemonOptions|改 281723d3a|未定位|
|1033 77c2c625b|lxd/daemon.go|M +4/−1|Run|改 82c4194a0|未定位|
|1033 77c2c625b|lxd/daemonconfig.go|M +8/−0|LoadDaemonConfig|改 82c4194a0|未定位|
|1033 77c2c625b|lxd/tailscale_gc.go|M +12/−3|tailscaleStateRetention,newTailscaleGC,tailscaleGCPass|改 82c4194a0|FIX-08 protocol/tailscale/endpoint.go|
|1033 77c2c625b|lxd/tailscale_taildrop.go|A +223/−0|DeleteTaildropFile,tailscaleTaildropInboxes,tailscaleTaildropPass,removeTaildropFile,openTaildropInbox|改 82c4194a0 ≈82c4194a0|FIX-08 protocol/tailscale/endpoint.go|
|1036 9ceabd283|experimental/boxdd/insecure_mode_supported.go|M +33/−0|OpenFile,OpenRoot|改 474f5c2f3 ≈9a65820a1|同路径|
|1036 9ceabd283|protocol/tailscale/taildrop.go|M +76/−30|newTaildropManager,readDirectory,start,deleteExpired,putFile…|改 474f5c2f3 ≈9a65820a1|FIX-08 同路径|
|1037 36a1609f8|cmd/sing-box/cmd_run_userns_linux.go|M +3/−0|runInUserNamespaceIfNeeded|同 474f5c2f3 ≈9a65820a1|同路径|
|1038 b954b3563|common/tlsfragment/conn.go|M +128/−82|NewConn,writeClientHello,ReaderReplaceable|改 474f5c2f3|LXPORT-04 同路径|
|1038 b954b3563|common/tlsfragment/index.go|M +14/−1|IndexTLSServerName,indexTLSServerNameFromExtensions,isDummyChangeCipherSpec|同 474f5c2f3 ≈9a65820a1|LXPORT-04 同路径|
|1042 581e45ebc|common/certificate/store.go|M +14/−9|NewStore|同 474f5c2f3 ≈9a65820a1|同路径|
|1042 581e45ebc|common/tls/std_server.go|M +15/−3|NewSTDServer|改 b56c82600|LXPORT-04 同路径|
|1042 581e45ebc|route/router.go|M +1/−1|Start|改 474f5c2f3 ≈9a65820a1|JJB-ARCH-03 同路径|
|1042 581e45ebc|route/rule/rule_set_local.go|M +16/−26|NewLocalRuleSet,String,reloadFile,updateOnce,UnregisterCallback|改 474f5c2f3 ≈9a65820a1|JJB-ARCH-03 同路径|
|1042 581e45ebc|route/rule/rule_set_updater.go|M +67/−14|NewRuleSetUpdater,startWatcher|同 474f5c2f3 ≈9a65820a1|JJB-ARCH-03 同路径|
|1043 66c4fe968|common/listener/listener_udp.go|M +19/−1|loopUDPIn,loopUDPInBatch|改 474f5c2f3 ≈474f5c2f3|同路径|
|1043 66c4fe968|protocol/redirect/tproxy.go|M +76/−0|WritePacket,CreatePacketBatchWriter,WritePacketBatch,cachedConnLocked,cachedConn…|同 474f5c2f3 ≈9a65820a1|同路径|
|1048 74c1391da|daemon/client.go|M +1/−0|NewRemoteClient|同 474f5c2f3 ≈9a65820a1|MEM-07 同路径|
|1048 74c1391da|experimental/libbox/command_client_remote.go|M +1/−0|newRemoteConnection|改 474f5c2f3 ≈9a65820a1|MEM-07 同路径|
|1049 e001d60a5|experimental/clashapi/server_resources.go|M +7/−7|downloadZIP,zipIsInSingleDirectory|同 474f5c2f3 ≈9a65820a1|同路径|
|1050 b56c82600|common/tls/reality_server.go|M +7/−1|NewRealityServer|改 474f5c2f3 ≈474f5c2f3|LXPORT-04 同路径|
|1050 b56c82600|common/tls/std_server.go|M +15/−1|SetHandshakeTimeout,startWatcher,NewSTDServer|改 474f5c2f3|LXPORT-04 同路径|
|1051 08d57c150|common/sniff/quic.go|M +17/−13|QUICClientHello|改 474f5c2f3 ≈9a65820a1|同路径|
|1051 08d57c150|common/sniff/tls.go|M +1/−1|TLSClientHello|改 474f5c2f3 ≈9a65820a1|同路径|
|1051 08d57c150|route/route.go|M +12/−6|actionSniff|改 474f5c2f3 ≈474f5c2f3|JJB-ARCH-03 同路径|
|1053 474f5c2f3|cmd/sing-box/cmd_run_userns_linux.go|M +3/−0|runInUserNamespaceIfNeeded|同 9a65820a1 ≈9a65820a1|同路径|
|1053 474f5c2f3|common/certificate/store.go|M +14/−9|NewStore|同 9a65820a1 ≈9a65820a1|同路径|
|1053 474f5c2f3|common/listener/listener_udp.go|M +19/−1|loopUDPIn,loopUDPInBatch|改 cfcc6f226 ≈66c4fe968|同路径|
|1053 474f5c2f3|common/sniff/quic.go|M +17/−13|QUICClientHello|改 9a65820a1 ≈9a65820a1|同路径|
|1053 474f5c2f3|common/sniff/tls.go|M +1/−1|TLSClientHello|改 9a65820a1 ≈9a65820a1|同路径|
|1053 474f5c2f3|common/tls/reality_server.go|M +7/−1|NewRealityServer|改 ece76e0cb ≈b56c82600|LXPORT-04 同路径|
|1053 474f5c2f3|common/tls/std_server.go|M +30/−4|SetHandshakeTimeout,startWatcher,NewSTDServer|改 ece76e0cb|LXPORT-04 同路径|
|1053 474f5c2f3|common/tlsfragment/conn.go|M +129/−83|NewConn,writeClientHello,ReaderReplaceable|改 9a65820a1|LXPORT-04 同路径|
|1053 474f5c2f3|common/tlsfragment/conn_lx.go|M +4/−3||改 82c4194a0 ≈82c4194a0|LXPORT-04 同路径|
|1053 474f5c2f3|common/tlsfragment/index.go|M +14/−1|IndexTLSServerName,indexTLSServerNameFromExtensions,isDummyChangeCipherSpec|同 9a65820a1 ≈9a65820a1|LXPORT-04 同路径|
|1053 474f5c2f3|daemon/client.go|M +1/−0|NewRemoteClient|同 9a65820a1 ≈9a65820a1|MEM-07 同路径|
|1053 474f5c2f3|experimental/boxdd/insecure_mode_supported.go|M +33/−0|OpenFile,OpenRoot|改 9a65820a1 ≈9a65820a1|同路径|
|1053 474f5c2f3|experimental/clashapi/server_resources.go|M +7/−7|downloadZIP,zipIsInSingleDirectory|同 9a65820a1 ≈9a65820a1|同路径|
|1053 474f5c2f3|experimental/libbox/command_client_remote.go|M +1/−0|newRemoteConnection|改 9a65820a1 ≈9a65820a1|MEM-07 同路径|
|1053 474f5c2f3|protocol/redirect/tproxy.go|M +76/−0|WritePacket,CreatePacketBatchWriter,WritePacketBatch,cachedConnLocked,cachedConn…|同 9a65820a1 ≈9a65820a1|同路径|
|1053 474f5c2f3|protocol/tailscale/taildrop.go|M +76/−30|newTaildropManager,readDirectory,start,deleteExpired,putFile…|改 f19d29f65 ≈9a65820a1|FIX-08 同路径|
|1053 474f5c2f3|route/route.go|M +12/−6|actionSniff|改 82c4194a0 ≈08d57c150|JJB-ARCH-03 同路径|
|1053 474f5c2f3|route/router.go|M +1/−1|Start|改 82c4194a0 ≈9a65820a1|JJB-ARCH-03 同路径|
|1053 474f5c2f3|route/rule/rule_set_local.go|M +16/−26|NewLocalRuleSet,String,reloadFile,updateOnce,UnregisterCallback|改 726fda60f ≈9a65820a1|JJB-ARCH-03 同路径|
|1053 474f5c2f3|route/rule/rule_set_updater.go|M +67/−14|NewRuleSetUpdater,startWatcher|同 9a65820a1 ≈9a65820a1|JJB-ARCH-03 同路径|
|1054 2981d9a0e|lxd/resource_replace.go|M +14/−4|liveRuleSets|改 82c4194a0 ≈82c4194a0|未定位|
|1054 2981d9a0e|route/rule/rule_set_local_lx.go|A +13/−0|ReloadsOnChangeLx|同 82c4194a0 ≈82c4194a0|JJB-ARCH-03 route/route.go|
|1058 aae89352e|dns/transport/udp.go|M +3/−2|CloseIdleConnections,Exchange|同 82c4194a0 ≈82c4194a0|FIX-04 同路径|
|1058 aae89352e|dns/transport/udp_retransmit_lx.go|A +107/−0|exchangeLx,exchangeAsyncLx|改 82c4194a0 ≈82c4194a0|FIX-04 dns/transport/multiplexer.go|
|1061 d0b904ddc|common/tls/utls_release_lx.go|M +18/−36|HandshakeContext,lxApplyALPN|同 82c4194a0 ≈82c4194a0|LXPORT-04 同路径|
|1065 9233ff46a|protocol/masque/legacy_options_lx.go|M +3/−0|warnUnsupportedTLSOptions|离 035048431|ARCH-03/FIX-07 transport/masque/client.go|
|1065 9233ff46a|protocol/masque/outbound.go|M +8/−0|buildH2TLSClient|离 474b2cb82|ARCH-03/FIX-07 transport/masque/client.go|
|1067 035048431|protocol/masque/legacy_options_lx.go|M +20/−8|resolveLegacyOptions,warnUnsupportedTLSOptions|离 474b2cb82|ARCH-03/FIX-07 transport/masque/client.go|
|1069 474b2cb82|protocol/masque/legacy_options_lx.go|M +4/−0|warnUnsupportedTLSOptions|离 82c4194a0|ARCH-03/FIX-07 transport/masque/client.go|
|1069 474b2cb82|protocol/masque/outbound.go|M +4/−2|buildH2TLSClient|离 82c4194a0|ARCH-03/FIX-07 transport/masque/client.go|
|1072 af2b25dca|daemon/started_service.pb.go|M +3/−2||改 82c4194a0|MEM-07 同路径|
|1072 af2b25dca|protocol/group/urltest_runs_lx.go|M +1/−1||改 82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|1072 af2b25dca|protocol/group/urltest_status_lx.go|M +10/−3|IntervalLx,RunStateLx|同 82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|1075 747f73a93|protocol/group/urltest_rr_fill_lx.go|M +17/−8|onProbeAliveLx,rrFillOnAlive|同 82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|1075 747f73a93|protocol/group/urltest_rr_run_lx.go|M +30/−6|answer,leafAnswered|改 82c4194a0|JJB-ARCH-03 protocol/group/selector.go|
|1077 281723d3a|cmd/sing-box/cmd_lxd_lx.go|M +21/−5|runServiceAction,firstFreeLoopbackAddr,prepareServiceConfig|改 82c4194a0|未定位|
|1077 281723d3a|cmd/sing-box/cmd_version_lx.go|M +1/−1|versionExtraLx|同 82c4194a0 ≈82c4194a0|未定位|
|1077 281723d3a|lxd/launchctl.go|A +38/−0|parseLaunchctlPrint|同 82c4194a0 ≈82c4194a0|未定位|
|1077 281723d3a|lxd/service_darwin.go|M +0/−29|launchdState,parseLaunchctlPrint|改 82c4194a0 ≈82c4194a0|未定位|
|1077 281723d3a|lxd/update.go|M +147/−11|serviceCommands,serviceRunning,launchdTarget,shellQuoteArg,refreshInstallMarker…|改 82c4194a0 ≈82c4194a0|未定位|
|1077 281723d3a|lxd/update_launchd_darwin.go|A +42/−0|launchdProgram,ServiceUpdateCommand|同 82c4194a0 ≈82c4194a0|未定位|
|1077 281723d3a|lxd/update_launchd_other.go|A +16/−0|launchdProgram,ServiceUpdateCommand|同 82c4194a0 ≈82c4194a0|未定位|
|1080 82c4194a0|adapter/idle_suspend_lx.go|M +3/−0|it|同  ≈77a6cc696|未定位|
|1080 82c4194a0|adapter/inbound.go|M +2/−0||改 9a65820a1 ≈8dc761484|同路径|
|1080 82c4194a0|cmd/sing-box/cmd_api_connection_test_lx.go|M +6/−0|formatResult|同  ≈479ebbce0|未定位|
|1080 82c4194a0|cmd/sing-box/cmd_api_dns_lx.go|A +36/−0|init|同  ≈81ca3d63c|未定位|
|1080 82c4194a0|cmd/sing-box/cmd_api_group_show.go|M +1/−1|runAPIGroupShow|同  ≈094ae1ed3|同路径|
|1080 82c4194a0|cmd/sing-box/cmd_api_group_show_lx.go|A +25/−0|fetchGroupsForShowLx|同  ≈094ae1ed3|未定位|
|1080 82c4194a0|cmd/sing-box/cmd_api_stun.go|M +3/−0|runAPISTUN|同  ≈6aea3e492|同路径|
|1080 82c4194a0|cmd/sing-box/cmd_api_stun_lx.go|A +45/−0|writeSTUNStageLx|同  ≈6aea3e492|未定位|
|1080 82c4194a0|cmd/sing-box/cmd_api_stun_lx_stub.go|A +9/−0|writeSTUNStageLx|同  ≈6aea3e492|未定位|
|1080 82c4194a0|cmd/sing-box/cmd_lxd_lx.go|M +26/−8|lxdDaemonOptions,runServiceAction,firstFreeLoopbackAddr,prepareServiceConfig|改 5d062185b|未定位|
|1080 82c4194a0|cmd/sing-box/cmd_version_lx.go|M +1/−1|versionExtraLx|同  ≈281723d3a|未定位|
|1080 82c4194a0|common/lxhandshake/handshake.go|A +143/−0|Error,Timeout,Temporary,Unwrap,Err…|同  ≈01fec038c|未定位|
|1080 82c4194a0|common/lxtrace/trace_lx.go|M +76/−7|New,emitLoop,Flush,emit,End…|改 90ced2d38|未定位|
|1080 82c4194a0|common/lxtrace/trace_stub.go|M +2/−0|Attr,Unawaited|改 90ced2d38 ≈37e4e7e4e|未定位|
|1080 82c4194a0|common/srs/inspect_domain_lx.go|A +305/−0|lxDomainSet,lxAdGuardSet,bit,countZeros,selectOne…|改 c9fb84d56 ≈c06f8052c|未定位|
|1080 82c4194a0|common/srs/inspect_lx.go|A +405/−0|InspectFile,Inspect,rule,logicalRule,lxCut…|改 c9fb84d56 ≈c06f8052c|未定位|
|1080 82c4194a0|common/stun/rto_lx.go|A +23/−0|clampRTOLx|同  ≈26a7dd7d3|未定位|
|1080 82c4194a0|common/stun/stun.go|M +9/−4|Run,detectNATMapping|同  ≈26a7dd7d3|同路径|
|1080 82c4194a0|common/tls/utls_release_lx.go|M +18/−36|HandshakeContext,lxApplyALPN|同  ≈d0b904ddc|LXPORT-04 同路径|
|1080 82c4194a0|common/tlsfragment/conn_lx.go|M +4/−3||改 924cde62b ≈474f5c2f3|LXPORT-04 同路径|
|1080 82c4194a0|common/trafficcontrol/manager.go|M +2/−0|leave|同  ≈8dc761484|同路径|
|1080 82c4194a0|common/trafficcontrol/rule_traffic_lx.go|A +63/−0|add,RuleTrafficLx|改 eb2b99ce0 ≈2ffc7c220|未定位|
|1080 82c4194a0|common/trafficcontrol/rule_traffic_stub_lx.go|A +10/−0|add|同  ≈2ffc7c220|未定位|
|1080 82c4194a0|constant/proxy.go|M +6/−3|fails|改 9355cdcad ≈53eb0cf5a|同路径|
|1080 82c4194a0|daemon/conntest_lx.go|M +6/−1||改 eb2b99ce0|MEM-07 daemon/started_service.go|
|1080 82c4194a0|daemon/group_status_lx.go|A +30/−0|fillURLTestStatusLx|同 |MEM-07 daemon/started_service.go|
|1080 82c4194a0|daemon/packet_pipe_lx.go|A +241/−0|close,newPacketPipeEnd,read,send,setReadDeadline…|同  ≈02721d388|MEM-07 daemon/started_service.go|
|1080 82c4194a0|daemon/response_headers_lx.go|A +62/−0|responseHeaderPairs,newHeaderBudget,take|同 |MEM-07 daemon/started_service.go|
|1080 82c4194a0|daemon/started_service.go|M +26/−1|SubscribeGroups,readGroups,StartNetworkQualityTest,StartSTUNTest|改 b49b5a589|MEM-07 同路径|
|1080 82c4194a0|daemon/started_service.pb.go|M +830/−421|GetMode,GetSelectedUdp,GetTolerance,GetHold,GetIntervalSeconds…|改 7bb2a8068|MEM-07 同路径|
|1080 82c4194a0|daemon/started_service_command_lx.go|M +247/−39|URLTestOutbound,GetURLViaOutbound,GetRules,ruleHitsOf,bytesAt…|改 37e6b3e63|MEM-07 daemon/started_service.go|
|1080 82c4194a0|daemon/started_service_command_lx_stub.go|M +10/−0|GetGroups,GetGroup,readGroupListLx|改 cb803d007 ≈c21545f43|MEM-07 daemon/started_service.go|
|1080 82c4194a0|daemon/started_service_config_lx.go|M +8/−9|outboundConfigJSON,findConfigNode|同  ≈1c0c76d75|MEM-07 daemon/started_service.go|
|1080 82c4194a0|daemon/started_service_conntest_lx.go|M +41/−7|run,detourType,recordRouteError,beginRefusedRoute,runHTTP|改 75e931e05|MEM-07 daemon/started_service.go|
|1080 82c4194a0|daemon/started_service_dnscache_lx.go|A +35/−0|ClearDNSCache|同  ≈81ca3d63c|MEM-07 daemon/started_service.go|
|1080 82c4194a0|daemon/started_service_dnscache_lx_stub.go|A +16/−0|ClearDNSCache|同  ≈81ca3d63c|MEM-07 daemon/started_service.go|
|1080 82c4194a0|daemon/started_service_grpc.pb.go|M +88/−0|GetGroups,GetGroup,GetImpairStatus,ClearDNSCache,_StartedService_GetGroups_Handler…|改 7bb2a8068|MEM-07 同路径|
|1080 82c4194a0|daemon/started_service_nq_lx.go|A +244/−0|networkQualityDialerLx,DialContext,ListenPacket,QueryOptions,closeAll…|改 eb2b99ce0 ≈6b410d044|MEM-07 daemon/started_service.go|
|1080 82c4194a0|daemon/started_service_nq_lx_stub.go|A +17/−0|networkQualityDialerLx|改 112da52a9 ≈6b410d044|MEM-07 daemon/started_service.go|
|1080 82c4194a0|daemon/started_service_stun_lx.go|A +312/−0|startSTUNTestLx,stunServerAddress,run,waitRoute,waitRouteClosed…|改 c59985e6a|MEM-07 daemon/started_service.go|
|1080 82c4194a0|daemon/started_service_stun_lx_stub.go|A +12/−0|startSTUNTestLx|同  ≈02721d388|MEM-07 daemon/started_service.go|
|1080 82c4194a0|dns/router.go|M +7/−2|NewRouter,matchDNS,logRuleMatch,walkDNSRules|改 9a65820a1|JJB-ARCH-05 同路径|
|1080 82c4194a0|dns/rule_hits_lx.go|A +51/−0|initRuleHits,ruleMatched,countFinalHit,RuleHits|同 |JJB-ARCH-05 dns/router.go|
|1080 82c4194a0|dns/rule_hits_stub_lx.go|A +22/−0|initRuleHits,ruleMatched,countFinalHit,RuleHits|改 cb803d007|JJB-ARCH-05 dns/router.go|
|1080 82c4194a0|dns/transport/conntest_lx.go|M +4/−3|installedLx,releaseProbeOwnedLx|同  ≈7be691602|FIX-04 dns/transport/multiplexer.go|
|1080 82c4194a0|dns/transport/udp.go|M +3/−2|CloseIdleConnections,Exchange|同  ≈aae89352e|FIX-04 同路径|
|1080 82c4194a0|dns/transport/udp_retransmit_lx.go|A +107/−0|exchangeLx,exchangeAsyncLx|改 22f0a8c5b ≈aae89352e|FIX-04 dns/transport/multiplexer.go|
|1080 82c4194a0|experimental/libbox/command_client_command_lx.go|M +142/−14|GetRules,GetGroups,GetGroup,Add,Key…|改 a9ed5b201|MEM-07 experimental/libbox/command_server.go|
|1080 82c4194a0|experimental/libbox/command_client_dnscache_lx.go|A +23/−0|ClearDNSCache|同  ≈81ca3d63c|MEM-07 experimental/libbox/command_server.go|
|1080 82c4194a0|experimental/libbox/command_client_stun_lx.go|A +92/−0|StartSTUNTestWithStages,deliverSTUNTestStagesEvent|改 a9ed5b201|MEM-07 experimental/libbox/command_server.go|
|1080 82c4194a0|experimental/libbox/command_types.go|M +38/−6|outboundGroupIteratorFromGRPC|改 f084c7b87|MEM-07 同路径|
|1080 82c4194a0|experimental/libbox/command_types_conntest_lx.go|M +30/−18|ElapsedMs,Headers,HeadersTruncated,connectionTestResultFromGRPC|改 a9ed5b201 ≈479ebbce0|MEM-07 experimental/libbox/command_server.go|
|1080 82c4194a0|experimental/libbox/command_types_stun_lx.go|A +41/−0|test,router,stages,OnProgress,OnStage…|改 a9ed5b201|MEM-07 experimental/libbox/command_server.go|
|1080 82c4194a0|experimental/libbox/config.go|M +5/−0|FormatConfig|改 f2a06f9e4 ≈fcbaded12|MEM-07 同路径|
|1080 82c4194a0|experimental/libbox/ruleset_inspect_lx.go|A +17/−0|InspectRuleSet|改 a9ed5b201 ≈c06f8052c|MEM-07 experimental/libbox/command_server.go|
|1080 82c4194a0|lxd/admin.go|M +8/−0|adminHandler|改 ac5d3d3ee|未定位|
|1080 82c4194a0|lxd/apply.go|M +31/−5|setActive,Apply,startCore,Rollback|改 ac5d3d3ee|未定位|
|1080 82c4194a0|lxd/daemon.go|M +33/−5|Run,shutdown,bootstrap|改 5d062185b|未定位|
|1080 82c4194a0|lxd/daemonconfig.go|M +17/−0|LoadDaemonConfig|改 ac5d3d3ee|未定位|
|1080 82c4194a0|lxd/initsystem.go|M +11/−0|readPid1Comm|同  ≈6eb24f99a|未定位|
|1080 82c4194a0|lxd/launchctl.go|A +38/−0|parseLaunchctlPrint|同  ≈281723d3a|未定位|
|1080 82c4194a0|lxd/nofile.go|A +8/−0|daemon|同  ≈a1a2bff52|未定位|
|1080 82c4194a0|lxd/nofile_linux.go|A +97/−0|raiseServiceNofile,raiseNofile|同  ≈a1a2bff52|未定位|
|1080 82c4194a0|lxd/nofile_stub.go|A +7/−0|raiseServiceNofile|同  ≈a1a2bff52|未定位|
|1080 82c4194a0|lxd/resource_replace.go|M +14/−4|liveRuleSets|改 4b68e2fc4 ≈2981d9a0e|未定位|
|1080 82c4194a0|lxd/service_darwin.go|M +0/−29|launchdState,parseLaunchctlPrint|改 bb98e26ee ≈281723d3a|未定位|
|1080 82c4194a0|lxd/service_linux.go|M +8/−2|systemdUnit|改 c4bfec554 ≈a1a2bff52|未定位|
|1080 82c4194a0|lxd/tailscale_gc.go|A +475/−0|tailscaleStateRetention,newTailscaleGC,path,now,save…|改 ac5d3d3ee|FIX-08 protocol/tailscale/endpoint.go|
|1080 82c4194a0|lxd/tailscale_path.go|A +427/−0|Error,tailscaleNodeName,tailscaleCoreConfig,expandConfigPath,validStateSegment…|改 ac5d3d3ee|FIX-08 protocol/tailscale/endpoint.go|
|1080 82c4194a0|lxd/tailscale_state.go|A +399/−0|tailscaleStateRoot,handleTailscaleStateList,handleTailscaleStateDelete,handleTailscaleStateDeleteByTag,removeTailscaleState…|改 ac5d3d3ee|FIX-08 protocol/tailscale/endpoint.go|
|1080 82c4194a0|lxd/tailscale_state_other.go|A +11/−0|trustedSymlink|同  ≈2d45eef05|FIX-08 protocol/tailscale/endpoint.go|
|1080 82c4194a0|lxd/tailscale_state_unix.go|A +15/−0|trustedSymlink|同  ≈2d45eef05|FIX-08 protocol/tailscale/endpoint.go|
|1080 82c4194a0|lxd/tailscale_taildrop.go|A +223/−0|DeleteTaildropFile,tailscaleTaildropInboxes,tailscaleTaildropPass,removeTaildropFile,openTaildropInbox|改 ac5d3d3ee ≈77c2c625b|FIX-08 protocol/tailscale/endpoint.go|
|1080 82c4194a0|lxd/update.go|M +147/−11|serviceCommands,serviceRunning,launchdTarget,shellQuoteArg,refreshInstallMarker…|改 eb03b47ee ≈281723d3a|未定位|
|1080 82c4194a0|lxd/update_launchd_darwin.go|A +42/−0|launchdProgram,ServiceUpdateCommand|同  ≈281723d3a|未定位|
|1080 82c4194a0|lxd/update_launchd_other.go|A +16/−0|launchdProgram,ServiceUpdateCommand|同  ≈281723d3a|未定位|
|1080 82c4194a0|option/group.go|M +2/−2|false,fastest|改 92ff9f1c0 ≈53eb0cf5a|同路径|
|1080 82c4194a0|option/urltest_tolerance_lx.go|A +76/−0|Milliseconds,Hold,MarshalJSON,UnmarshalJSON,DescribeSchema|同 |未定位|
|1080 82c4194a0|protocol/group/conntest_lx.go|M +20/−31|traceGroup,balancedPicked,balancedRetrying,balancedRetried,penaltyResetOnDial…|同 |JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/site_on_open_lx.go|M +1/−1||同  ≈c227f1e86|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest.go|M +21/−15|NewURLTest,CheckOutbounds,PerformUpdateCheck,InterfaceUpdated,DialContext…|改 9a65820a1|JJB-ARCH-03 同路径|
|1080 82c4194a0|protocol/group/urltest_balance_lx.go|M +24/−19|isFailoverMode,warnFailoverTolerance,urltestMode,newBalancer|改 d14f5adcd|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_complaint_lx.go|A +98/−0|claim,complain,complainAll|改 99894e209|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_failover_lx.go|D +0/−219|failoverHeld,failoverCheck,failoverDegraded,slowerBy,probeNow…|离 |JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_hold_lx.go|A +124/−0|holdHeld,holdCheck,probeNow,holdSelect,selectForUpdate|改 99894e209|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_hooks_lx.go|M +82/−91|initLx,startLx,pickLx,dialStartLx,dialedLx…|改 99894e209|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_ordered_lx.go|A +500/−0|mode,current,alive,scheduledRun,forcedRun…|改 99894e209|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_penalty_lx.go|M +346/−235|isPathDeadDialError,value,penaltySiteOnOpen,penaltyAt,pathDead…|改 99894e209|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_policy_lx.go|A +300/−0|pol,newModePolicy,SelectedUDPLx,mode,scheduledRun…|改 99894e209|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_pool_lx.go|M +2/−9|Pool,selectBalanced|同 |JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_rr_fill_lx.go|M +20/−10|onProbeAliveLx,rrFillOnAlive|同 |JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_rr_firstbyte_lx.go|M +29/−1|rrClock,rrNow,wrote|改 00f6957ff ≈592f734e6|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_rr_heal_lx.go|M +18/−18|epoch,counts,rrHealRetry,rrOpenFailed,rrProbeTimeout…|改 99894e209|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_rr_queue_lx.go|M +4/−4|probe,wait,rrSelfProbe|改 847ce4da2 ≈592f734e6|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_rr_run_lx.go|M +37/−10|answer,leafAnswered,rrBatchBegin,probeHook|改 99894e209|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_rr_shift_lx.go|M +3/−3|rrFirstByte,rrSilentClose,rrSilent|改 d14f5adcd ≈592f734e6|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_rr_status_lx.go|M +1/−1|PoolHeal|改 d14f5adcd ≈592f734e6|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_rr_track_lx.go|M +4/−4|rrOnPick,rrPoolLook,rrRunAnswer,rrInspect|改 847ce4da2 ≈592f734e6|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_rr_udp_lx.go|M +1/−2|sent|改 00f6957ff ≈592f734e6|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_runs_lx.go|A +248/−0|runLx,runGated,testGroupMemberLx,goRequestLx,withSingleRequestLx…|改 99894e209|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_selected_lx.go|M +2/−2|setSelectedUDPLx|改 1990d2142 ≈c227f1e86|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_status_lx.go|A +111/−0|fastestLx,KeepsSelectionOnOpenErrorLx,PenaltiesLx,ToleranceLx,IntervalLx…|同 |JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/group/urltest_urgent_lx.go|A +474/−0|urgentIndex,orderS1,freshAnswers,fullRun,urgentBegin…|改 1990d2142 ≈c227f1e86|JJB-ARCH-03 protocol/group/selector.go|
|1080 82c4194a0|protocol/masque/legacy_options_lx.go|M +26/−7|resolveLegacyOptions,warnUnsupportedTLSOptions|离 a9ed5b201|ARCH-03/FIX-07 transport/masque/client.go|
|1080 82c4194a0|protocol/masque/outbound.go|M +10/−0|buildH2TLSClient|离 7a94f6eca|ARCH-03/FIX-07 transport/masque/client.go|
|1080 82c4194a0|protocol/socks/outbound.go|M +10/−0|NewOutbound,DialContext,ListenPacket|改 9a65820a1 ≈01fec038c|同路径|
|1080 82c4194a0|protocol/tailscale/certificate_provider.go|M +10/−1|Start|改 f19d29f65 ≈77a6cc696|FIX-08 同路径|
|1080 82c4194a0|protocol/tailscale/endpoint.go|M +14/−2|References,startStage,DialContext|改 f9f50220b ≈77a6cc696|FIX-08 同路径|
|1080 82c4194a0|protocol/tailscale/ping.go|M +5/−0|StartTailscalePing|改 f19d29f65 ≈77a6cc696|FIX-08 同路径|
|1080 82c4194a0|protocol/tailscale/start_failure_lx.go|A +202/−0|startStageLx,failStartLx,notReadyLx,failedStatusLx,subscribeFailedStatusLx…|改 c9fb84d56|FIX-08 protocol/tailscale/endpoint.go|
|1080 82c4194a0|protocol/tailscale/status.go|M +5/−0|Load,subscribeFailedStatusLx|改 f19d29f65 ≈77a6cc696|FIX-08 同路径|
|1080 82c4194a0|protocol/tailscale/status_lx.go|M +3/−0|Load,failedStatusLx|改 b7cc4b827 ≈77a6cc696|FIX-08 protocol/tailscale/endpoint.go|
|1080 82c4194a0|protocol/tailscale/toggle_lx.go|M +2/−0|Enabled|改 b7cc4b827 ≈77a6cc696|FIX-08 protocol/tailscale/endpoint.go|
|1080 82c4194a0|protocol/tun/inbound.go|M +8/−2|FlushSystemDNSCache,judgeFlowLx,JudgeFlow|改 f2a06f9e4|ARCH-02 同路径|
|1080 82c4194a0|protocol/tun/queue_router_lx.go|A +23/−0|queueRouterLx,PreMatch|同  ≈2ffc7c220|ARCH-02 protocol/tun/inbound.go|
|1080 82c4194a0|protocol/tun/queue_router_stub_lx.go|A +11/−0|queueRouterLx|同  ≈2ffc7c220|ARCH-02 protocol/tun/inbound.go|
|1080 82c4194a0|route/conntest_lx.go|M +15/−1|resolveSelectorsLx|同  ≈c227f1e86|MEM-05 route/conn_halfclose.go|
|1080 82c4194a0|route/route.go|M +10/−1|routeConnection,routePacketConnection,PreMatch|改 735084dca|JJB-ARCH-03 同路径|
|1080 82c4194a0|route/router.go|M +2/−0|Initialize|改 8f00f065c ≈1e0d2e201|JJB-ARCH-03 同路径|
|1080 82c4194a0|route/rule/rule_set_local_lx.go|A +13/−0|ReloadsOnChangeLx|同  ≈2981d9a0e|JJB-ARCH-03 route/route.go|
|1080 82c4194a0|route/rule_hits_lx.go|A +84/−0|initRuleHits,countRuleHit,countPreMatchHit,RuleHits|改 cb803d007|JJB-ARCH-03 route/route.go|
|1080 82c4194a0|route/rule_hits_stub_lx.go|A +21/−0|initRuleHits,countRuleHit,countPreMatchHit,RuleHits|改 cb803d007|JJB-ARCH-03 route/route.go|
|1080 82c4194a0|transport/v2rayxhttp/conntest_lx.go|M +6/−2|response|改 3a27e4f12 ≈37e4e7e4e|FIX-02 transport/v2rayxhttp/conn.go|
|1080 82c4194a0|transport/wireguard/client_bind.go|M +13/−1|SetMark,SendVerbatim,send,Send|离 8c612153d ≈399cff702|ARCH-01/FIX-01 同路径|
|1081 1368245f2|option/acme.go|M +5/−5||同 9855469ef ≈1cf53eb4b|同路径|
|1081 1368245f2|option/hysteria.go|M +1/−1||同 9855469ef ≈1cf53eb4b|同路径|
|1081 1368245f2|option/hysteria2.go|M +9/−9||同 9855469ef ≈1cf53eb4b|同路径|
|1081 1368245f2|option/openvpn.go|M +20/−20||改 f9f50220b ≈1cf53eb4b|同路径|
|1081 1368245f2|option/route.go|M +1/−1||改 9855469ef ≈1cf53eb4b|同路径|
|1081 1368245f2|option/ssh.go|M +1/−1||同 9855469ef ≈1cf53eb4b|同路径|
|1081 1368245f2|option/tailscale.go|M +1/−1||改 f9f50220b ≈1cf53eb4b|FIX-08 同路径|
|1081 1368245f2|option/tls.go|M +48/−48|ReplaceInboundTLSOptions|改 ece76e0cb ≈1cf53eb4b|同路径|
|1081 1368245f2|option/types.go|M +17/−0|UnmarshalJSONContext,DescribeSchema|同 9855469ef ≈1cf53eb4b|同路径|
|1081 1368245f2|option/wireguard.go|M +7/−7||改 f9f50220b ≈1cf53eb4b|ARCH-01/FIX-01 同路径|
|1082 f2a06f9e4|adapter/platform.go|M +17/−0|UsePlatformAutoRedirect,CreateAutoRedirect,Close,UpdateRouteAddressSet|改 b49b5a589 ≈071056b98|同路径|
|1082 f2a06f9e4|common/srs/binary.go|M +4/−4|readDefaultRule,writeDefaultRule|改 726fda60f ≈071056b98|同路径|
|1082 f2a06f9e4|common/srs/ip_cidr.go|M +41/−2|readPrefix,ReadPrefix,writePrefix,WritePrefix,WriteRouteAddressSet…|同 dbf234751 ≈071056b98|同路径|
|1082 f2a06f9e4|daemon/instance.go|M +1/−1|newInstance|改 9a65820a1 ≈071056b98|MEM-07 同路径|
|1082 f2a06f9e4|experimental/boxdd/platform_linux.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 62d6fd375 ≈071056b98|同路径|
|1082 f2a06f9e4|experimental/boxdd/platform_windows.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 62d6fd375 ≈071056b98|同路径|
|1082 f2a06f9e4|experimental/libbox/config.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 9a65820a1 ≈071056b98|MEM-07 同路径|
|1082 f2a06f9e4|experimental/libbox/platform.go|M +14/−0|UsePlatformAutoRedirect,CreateAutoRedirect,JudgeFlow,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 b49b5a589 ≈071056b98|MEM-07 同路径|
|1082 f2a06f9e4|experimental/libbox/redirect.go|A +121/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 d6ec862af ≈071056b98|MEM-07 同路径|
|1082 f2a06f9e4|experimental/libbox/redirect_linux.go|A +153/−0|NewAutoRedirectService,Close,UpdateRouteAddressSet,JudgeFlow,NewConnectionEx…|改 cc5a67656 ≈071056b98|MEM-07 同路径|
|1082 f2a06f9e4|experimental/libbox/redirect_stub.go|A +9/−0|NewAutoRedirectService|改 df4ac3f06 ≈071056b98|MEM-07 同路径|
|1082 f2a06f9e4|experimental/libbox/service.go|M +74/−0|Close,UsePlatformAutoRedirect,CreateAutoRedirect,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 b49b5a589 ≈071056b98|MEM-07 同路径|
|1082 f2a06f9e4|option/tun.go|M +1/−0||改 cfcc6f226 ≈071056b98|同路径|
|1082 f2a06f9e4|protocol/tun/inbound.go|M +112/−80|RegisterInbound,NewInbound,Start,routeAddressSetPrefixes,JudgeFlow…|改 cfcc6f226 ≈071056b98|ARCH-02 同路径|
|1082 f2a06f9e4|protocol/tun/redirect_platform_linux.go|A +96/−0|newPlatformAutoRedirect,Start,routeAddressSetFileDescriptor,UpdateRouteAddressSet,Close|改 afc2c1805 ≈071056b98|ARCH-02 同路径|
|1082 f2a06f9e4|protocol/tun/redirect_platform_other.go|A +12/−0|newPlatformAutoRedirect|同 dbf234751 ≈071056b98|ARCH-02 同路径|
|1083 805ae8e05|protocol/anytls/client_metadata.go|D +0/−64|sessionClientOf,rewriteClientMetadata|离 aefe83afe ≈0797627d7|未定位|
|1083 805ae8e05|protocol/anytls/inbound.go|M +11/−9|NewInbound|改 aefe83afe ≈0797627d7|同路径|
|1083 805ae8e05|protocol/anytls/outbound.go|M +15/−38|NewOutbound,Start,createProxy,DialContext|改 d10e1cbe0 ≈0797627d7|同路径|
|1084 726fda60f|common/ipset/set.go|A +149/−0|FromIPSet,FromRanges,Ranges4,Ranges6,Contains…|改 8f00f065c ≈9018ba8aa|同路径|
|1084 726fda60f|common/srs/binary.go|M +86/−46|Read,Write,readRule,writeRule,readDefaultRule…|改 7f20e104e ≈9018ba8aa|同路径|
|1084 726fda60f|common/srs/ip_set.go|M +63/−38|readIPSet,readIPSetAddr,writeIPSet,writeIPSetAddr|同 24d668ffe ≈9018ba8aa|同路径|
|1084 726fda60f|common/srs/mmap.go|A +403/−0|writeMatcher,writeAdGuardMatcher,writeIPSet,WriteMmap,size…|同 24d668ffe ≈9018ba8aa|同路径|
|1084 726fda60f|common/srs/mmap_stub.go|A +13/−0|mmapFile|同 24d668ffe ≈9018ba8aa|同路径|
|1084 726fda60f|common/srs/mmap_unix.go|A +20/−0|mmapFile|同 24d668ffe ≈9018ba8aa|同路径|
|1084 726fda60f|option/rule_set.go|M +3/−4||改 3574b41fa ≈9018ba8aa|同路径|
|1084 726fda60f|route/rule/rule_item_cidr.go|M +4/−3|NewIPCIDRItem,NewRawIPCIDRItem|改 7f20e104e ≈9018ba8aa|JJB-ARCH-03 同路径|
|1084 726fda60f|route/rule/rule_set.go|M +1/−1|extractIPSetFromRule|改 24d668ffe ≈9018ba8aa|JJB-ARCH-03 同路径|
|1084 726fda60f|route/rule/rule_set_local.go|M +1/−2|reloadFile|改 8f00f065c ≈9018ba8aa|JJB-ARCH-03 同路径|
|1084 726fda60f|route/rule/rule_set_mmap_ios.go|A +44/−0|mmapRuleSet,writeAndMmapRuleSet|改 8f00f065c ≈9018ba8aa|JJB-ARCH-03 同路径|
|1084 726fda60f|route/rule/rule_set_mmap_stub.go|A +14/−0|mmapRuleSet|改 8f00f065c ≈9018ba8aa|JJB-ARCH-03 同路径|
|1084 726fda60f|route/rule/rule_set_remote.go|M +1/−1|loadBytes|改 8f00f065c ≈9018ba8aa|JJB-ARCH-03 同路径|
|1085 9448fbcf2|adapter/experimental.go|M +1/−0|Flush|同 9ef262e76 ≈d4906b8c5|同路径|
|1085 9448fbcf2|dns/transport/fakeip/store.go|M +1/−4|Create|改 a86977b1d ≈d4906b8c5|FIX-04 同路径|
|1085 9448fbcf2|experimental/cachefile/cache.go|M +74/−54|New,Start,startCacheCleanup,start,resetDB|改 7612c507e ≈d4906b8c5|JJB-ARCH-07 同路径|
|1085 9448fbcf2|experimental/cachefile/dns_cache.go|M +44/−91|StoreDNS,LoadDNSCache,queueDNSCacheSave,flushPendingDNSCache,flushPendingDNSCacheWith…|改 a86977b1d ≈d4906b8c5|JJB-ARCH-07 同路径|
|1085 9448fbcf2|experimental/cachefile/fakeip.go|M +87/−66|FakeIPMetadata,deleteFakeIPRange,queueFakeIP,putFakeIP,FakeIPLoad…|改 a86977b1d ≈d4906b8c5|JJB-ARCH-07 同路径|
|1085 9448fbcf2|experimental/cachefile/pending.go|A +152/−0|newPendingWrites,enqueueLocked,loopFlush,Flush,writePending…|改 a86977b1d ≈d4906b8c5|JJB-ARCH-07 同路径|
|1085 9448fbcf2|experimental/cachefile/rdrc.go|M +30/−68|RDRCTimeout,LoadRDRC,queueRDRC|同 9ef262e76 ≈d4906b8c5|JJB-ARCH-07 同路径|
|1085 9448fbcf2|option/experimental.go|M +16/−8|import|改 9ef262e76 ≈d4906b8c5|同路径|
|1085 9448fbcf2|service/oomkiller/service.go|M +1/−1|startTimer|改 cfcc6f226 ≈d4906b8c5|同路径|
|1085 9448fbcf2|service/oomkiller/timer.go|M +12/−3|newAdaptiveTimer,poll,belowTrigger,releaseMemory|改 cfcc6f226 ≈d4906b8c5|同路径|
|1085 9448fbcf2|service/oomkiller/timer_darwin.go|M +1/−4|releaseMemory|同 9ef262e76 ≈d4906b8c5|未定位|
|1086 d10e1cbe0|protocol/anytls/outbound.go|M +13/−1|RegisterOutbound,MultiplexEnabled,InterfaceUpdated,CloseIdleConnections|改 f9f50220b ≈cd7b85f4f|同路径|
|1087 f9f50220b|adapter/endpoint.go|M +6/−0|OnDemand,SetKeepIdleConnections|同 ce4f96db8 ≈8d035c948|同路径|
|1087 f9f50220b|common/urltest/urltest.go|M +2/−0|URLTest|改 ce4f96db8 ≈8d035c948|同路径|
|1087 f9f50220b|option/openconnect.go|M +1/−0||同 ce4f96db8 ≈8d035c948|同路径|
|1087 f9f50220b|option/openvpn.go|M +1/−0||改 9855469ef ≈8d035c948|同路径|
|1087 f9f50220b|option/tailscale.go|M +1/−0||改 9355cdcad ≈8d035c948|FIX-08 同路径|
|1087 f9f50220b|option/wireguard.go|M +1/−0||改 9855469ef ≈8d035c948|ARCH-01/FIX-01 同路径|
|1087 f9f50220b|protocol/anytls/outbound.go|M +5/−1|InterfaceUpdated,SetKeepIdleConnections|同 aefe83afe ≈8d035c948|同路径|
|1087 f9f50220b|protocol/openconnect/client.go|M +58/−4|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 f19d29f65 ≈8d035c948|同路径|
|1087 f9f50220b|protocol/openvpn/client.go|M +58/−4|NewClientEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 f19d29f65 ≈8d035c948|同路径|
|1087 f9f50220b|protocol/tailscale/endpoint.go|M +150/−0|NewEndpoint,postStart,watchState,InterfaceUpdated,OnDemand…|改 f19d29f65 ≈8d035c948|FIX-08 同路径|
|1087 f9f50220b|protocol/tailscale/port.go|M +1/−0|WritePackets|改 f19d29f65 ≈8d035c948|FIX-08 同路径|
|1087 f9f50220b|protocol/wireguard/endpoint.go|M +11/−0|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections|改 f19d29f65 ≈8d035c948|ARCH-01/FIX-01 同路径|
|1087 f9f50220b|route/reference.go|M +62/−8|NewReferenceManager,Start,update,applyKeepIdle|改 29d7376d8 ≈8d035c948|ARCH-05 同路径|
|1087 f9f50220b|transport/wireguard/endpoint.go|M +65/−14|Start,DialContext,ListenPacket,SetIdle,resume…|离 f19d29f65 ≈ce4f96db8|ARCH-01/FIX-01 同路径|
|1087 f9f50220b|transport/wireguard/port.go|M +2/−1|PortMTU|离 d1990e920 ≈8d035c948|ARCH-01/FIX-01 同路径|
|1088 b49b5a589|adapter/platform.go|M +5/−5||改 62d6fd375 ≈e4ae5cc64|同路径|
|1088 b49b5a589|common/dialer/default.go|M +2/−2|dialAttribution|改 cfcc6f226 ≈e4ae5cc64|同路径|
|1088 b49b5a589|common/process/searcher_darwin_shared.go|M +33/−22|find,parseDarwinConnectionEntry|同 1607b7c69 ≈e4ae5cc64|同路径|
|1088 b49b5a589|common/process/searcher_linux.go|M +2/−2|FindProcessInfo|改 5b8f8b7ec ≈e4ae5cc64|同路径|
|1088 b49b5a589|common/process/searcher_windows.go|M +35/−4|Close,getServiceDLLPath|改 77b8e27a7 ≈e4ae5cc64|同路径|
|1088 b49b5a589|daemon/started_service.go|M +4/−2|buildConnectionProto|改 7bb2a8068 ≈e4ae5cc64|MEM-07 同路径|
|1088 b49b5a589|experimental/clashapi/connections.go|M +4/−4|MarshalJSON|同 1607b7c69 ≈e4ae5cc64|同路径|
|1088 b49b5a589|experimental/libbox/connection_owner_darwin.go|M +5/−2|FindConnectionOwner|改 1607b7c69 ≈e4ae5cc64|MEM-07 同路径|
|1088 b49b5a589|experimental/libbox/oom_report.go|M +4/−4|buildOOMConnection|改 f47828596 ≈e4ae5cc64|MEM-07 同路径|
|1088 b49b5a589|experimental/libbox/platform.go|M +9/−0|SetProcessPaths,ProcessPaths|改 b9ac3c830 ≈e4ae5cc64|MEM-07 同路径|
|1088 b49b5a589|experimental/libbox/service.go|M +8/−4|FindConnectionOwner|改 b9ac3c830 ≈e4ae5cc64|MEM-07 同路径|
|1088 b49b5a589|route/process_cache.go|M +7/−6|searchProcessInfo|改 1607b7c69 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|1088 b49b5a589|route/rule/rule_item_package_name.go|M +2/−2|NewPackageNameItem|同 1607b7c69 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|1088 b49b5a589|route/rule/rule_item_package_name_regex.go|M +2/−2|NewPackageNameRegexItem|同 1607b7c69 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|1088 b49b5a589|route/rule/rule_item_process_name.go|M +5/−2|NewProcessItem|改 1607b7c69 ≈eff903cb0|JJB-ARCH-03 同路径|
|1088 b49b5a589|route/rule/rule_item_process_path.go|M +3/−6|Match|改 1607b7c69 ≈eff903cb0|JJB-ARCH-03 同路径|
|1088 b49b5a589|route/rule/rule_item_process_path_regex.go|M +3/−2|NewProcessPathRegexItem|同 1607b7c69 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|1088 b49b5a589|service/powerreport/record.go|M +1/−1||同 1607b7c69 ≈e4ae5cc64|同路径|
|1088 b49b5a589|service/resolved/resolve1.go|M +6/−6|createMetadata,log,logRequest|改 7612c507e ≈e4ae5cc64|同路径|
|1089 5b8f8b7ec|common/process/searcher_linux.go|M +20/−15|FindProcessInfo,resolveSocketByNetlink,findProcessPath,findProcessPaths,buildProcessPaths|改 1607b7c69 ≈c896a3dfa|同路径|
|1090 29d7376d8|route/reference.go|M +0/−5|update|改 96cc1e4d9 ≈9e81e3361|ARCH-05 同路径|
|1091 cfcc6f226|adapter/network.go|M +1/−0|ReleaseMemory|改 d6ec862af ≈ab0e167c1|同路径|
|1091 cfcc6f226|common/dialer/default.go|M +15/−12|NewDefault|改 9a65820a1 ≈ab0e167c1|同路径|
|1091 cfcc6f226|common/listener/listener_udp.go|M +1/−0|DialContext|改 a6245c284 ≈1f18ded09|同路径|
|1091 cfcc6f226|common/listener/socket_buffer_bsd.go|A +20/−0|import,OnceValue,SysctlUint32,sbreserve|同 e6800b7c8 ≈ab0e167c1|同路径|
|1091 cfcc6f226|common/listener/socket_buffer_other.go|A +11/−0|UDPSocketBufferSize|同 e6800b7c8 ≈ab0e167c1|同路径|
|1091 cfcc6f226|constant/network.go|M +2/−0||同 9a65820a1 ≈ab0e167c1|同路径|
|1091 cfcc6f226|experimental/deprecated/constants.go|M +10/−0||改 c04cd3a61 ≈ab0e167c1|同路径|
|1091 cfcc6f226|experimental/libbox/setup.go|M +1/−1|ReloadSetupOptions|改 e6800b7c8 ≈ab0e167c1|MEM-07 同路径|
|1091 cfcc6f226|option/tun.go|M +3/−1||改 8ca3ffc4f ≈ab0e167c1|同路径|
|1091 cfcc6f226|protocol/tun/inbound.go|M +27/−3|NewInbound,Start|改 9355cdcad ≈ab0e167c1|ARCH-02 同路径|
|1091 cfcc6f226|route/conn.go|M +121/−27|CloseAll,NewConnection,NewPacketConnection,packetConnectionCopy,Attach…|改 9a65820a1 ≈ab0e167c1|MEM-05 同路径|
|1091 cfcc6f226|route/network.go|M +10/−0|FlushSystemDNSCache,ReleaseMemory|改 d6ec862af ≈ab0e167c1|JJB-ARCH-03 同路径|
|1091 cfcc6f226|route/splice.go|A +321/−0|unwrapSpliceTarget,spliceClose,spliceConnection,unwrapSpliceSource,takeCached…|同 e6800b7c8 ≈ab0e167c1|JJB-ARCH-03 同路径|
|1091 cfcc6f226|service/oomkiller/promote.go|M +3/−3|PromoteDraft,draftNotable,promoteDirectory|同 e6800b7c8 ≈ab0e167c1|同路径|
|1091 cfcc6f226|service/oomkiller/recorder.go|M +1/−1|WriteReport|改 e6800b7c8 ≈ab0e167c1|同路径|
|1091 cfcc6f226|service/oomkiller/service.go|M +13/−3|NewService,MemoryPressure,startTimer|改 f19d29f65 ≈ab0e167c1|同路径|
|1091 cfcc6f226|service/oomkiller/timer.go|M +101/−13|buildTimerConfig,newAdaptiveTimer,poll,resetDue,releaseIdleMemory…|改 9ef262e76 ≈ab0e167c1|同路径|
|1092 f19d29f65|include/openconnect_stub.go|M +0/−3||同 383b046cb ≈ea1d4fbac|同路径|
|1092 f19d29f65|include/openvpn_stub.go|M +0/−6||同 383b046cb ≈ea1d4fbac|同路径|
|1092 f19d29f65|protocol/openconnect/client.go|M +12/−10|NewEndpoint,Start|改 d1990e920 ≈ea1d4fbac|同路径|
|1092 f19d29f65|protocol/openvpn/client.go|M +12/−10|NewClientEndpoint,Start|改 d1990e920 ≈ea1d4fbac|同路径|
|1092 f19d29f65|protocol/openvpn/server.go|M +12/−9|NewServerEndpoint,validateServerTopology,Start|改 d1990e920 ≈ea1d4fbac|同路径|
|1092 f19d29f65|protocol/tailscale/certificate.go|M +1/−1||改 383b046cb ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/certificate_provider.go|M +1/−1||改 383b046cb ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/dns_transport.go|M +1/−1||改 b9ac3c830 ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/endpoint.go|M +32/−139|NewEndpoint,Start,postStart,DialContext,listenPacketWithAddress…|改 9355cdcad ≈383b046cb|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/hostinfo_tvos.go|M +1/−1||离 383b046cb ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/ping.go|M +1/−1||改 383b046cb ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/port.go|M +1/−1||改 9355cdcad ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/status.go|M +1/−1||改 383b046cb ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/taildrop.go|M +1/−1||改 8c612153d ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/taildrop_send.go|M +1/−1||改 8c612153d ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tailssh/recording.go|M +1/−1||离 32a6b0337 ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tailssh/server.go|M +1/−1||改 32a6b0337 ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tailssh/server_helper_unix.go|M +1/−1||改 32a6b0337 ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tailssh/server_helper_windows.go|M +1/−1||改 32a6b0337 ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tailssh/session.go|M +1/−1||改 383b046cb ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tailssh/session_android.go|M +1/−1||改 383b046cb ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tailssh/session_ios.go|M +1/−1||同 383b046cb ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tailssh/session_platform.go|M +1/−1||改 383b046cb ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tailssh/session_unix.go|M +1/−1||改 383b046cb ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tailssh/session_windows.go|M +1/−1||改 383b046cb ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tailssh/switch_user_linux.go|M +1/−1||同 383b046cb ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tailssh/switch_user_other.go|M +1/−1||同 383b046cb ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tailssh/user.go|M +1/−1||改 32a6b0337 ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tailssh/user_android.go|M +1/−1||改 383b046cb ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tailssh/user_unix.go|M +1/−1||改 383b046cb ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tailssh/user_windows.go|M +1/−1||改 383b046cb ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tun_device_unix.go|M +1/−1||离 8c612153d ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/tailscale/tun_device_windows.go|M +1/−1||离 8c612153d ≈ea1d4fbac|FIX-08 同路径|
|1092 f19d29f65|protocol/wireguard/endpoint.go|M +5/−1|NewEndpoint,Start|改 9355cdcad ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|1092 f19d29f65|service/derp/service.go|M +1/−1||改 9355cdcad ≈ea1d4fbac|同路径|
|1092 f19d29f65|service/oomkiller/service.go|M +8/−0|NewService,MemoryPressure|改 9ef262e76 ≈ea1d4fbac|同路径|
|1092 f19d29f65|transport/openconnect/device.go|M +31/−17|NewDevice,newStack|离 d1990e920 ≈383b046cb|未定位|
|1092 f19d29f65|transport/openconnect/device_stack.go|M +44/−269|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 d1990e920 ≈ea1d4fbac|未定位|
|1092 f19d29f65|transport/openconnect/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 383b046cb ≈ea1d4fbac|未定位|
|1092 f19d29f65|transport/openconnect/device_system_stack.go|M +1/−7|newSystemStackDevice|离 d1990e920 ≈383b046cb|未定位|
|1092 f19d29f65|transport/openvpn/device.go|M +31/−17|NewDevice,newStack|离 d1990e920 ≈383b046cb|未定位|
|1092 f19d29f65|transport/openvpn/device_stack.go|M +41/−266|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 d1990e920 ≈ea1d4fbac|未定位|
|1092 f19d29f65|transport/openvpn/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 383b046cb ≈ea1d4fbac|未定位|
|1092 f19d29f65|transport/openvpn/device_system_stack.go|M +1/−7|newSystemStackDevice|离 d1990e920 ≈383b046cb|未定位|
|1092 f19d29f65|transport/wireguard/device.go|M +26/−5|NewDevice,newStack,deviceAddresses|离 8c7872fb2 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|1092 f19d29f65|transport/wireguard/device_stack.go|M +58/−239|DialContext,bindAddress,SetDevice,File,Read…|离 8c7872fb2 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|1092 f19d29f65|transport/wireguard/device_stack_gonet.go|D +0/−74|DialTCPWithBind|离 383b046cb ≈ea1d4fbac|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1092 f19d29f65|transport/wireguard/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 383b046cb ≈ea1d4fbac|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1092 f19d29f65|transport/wireguard/device_system.go|M +1/−16|newSystemDevice|离 8c7872fb2 ≈383b046cb|ARCH-01/FIX-01 同路径|
|1092 f19d29f65|transport/wireguard/device_system_stack.go|M +68/−192|newSystemStackDevice,Write,Close,writeStack,isLocalDestination…|离 8c7872fb2 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|1092 f19d29f65|transport/wireguard/endpoint.go|M +17/−11|NewEndpoint,Initialize,Close|离 e483d3077 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|1093 9355cdcad|adapter/router.go|M +4/−8|JudgeFlow|改 459c5b6a0 ≈3adaf962a|同路径|
|1093 9355cdcad|cmd/sing-box/cmd_generate_tailcat.go|A +42/−0|init,generateTailcatKey|同 4b95aeefe ≈0dc59c075|同路径|
|1093 9355cdcad|constant/proxy.go|M +3/−0|ProxyDisplayName|改 d1990e920 ≈0dc59c075|同路径|
|1093 9355cdcad|include/registry.go|M +2/−0|InboundRegistry,OutboundRegistry|改 d1990e920 ≈0dc59c075|同路径|
|1093 9355cdcad|include/tailscale.go|M +10/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 4b95aeefe ≈0dc59c075|FIX-08 同路径|
|1093 9355cdcad|include/tailscale_stub.go|M +14/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 4b95aeefe ≈0dc59c075|FIX-08 同路径|
|1093 9355cdcad|option/tailcat.go|A +74/−0|MarshalJSON,UnmarshalJSON,DescribeSchema|改 4b95aeefe ≈0dc59c075|同路径|
|1093 9355cdcad|option/tailscale.go|M +2/−0||改 9855469ef ≈0dc59c075|FIX-08 同路径|
|1093 9355cdcad|protocol/openconnect/endpoint.go|M +1/−1|judgeOpenConnectFlow|改 459c5b6a0 ≈3adaf962a|同路径|
|1093 9355cdcad|protocol/openvpn/endpoint.go|M +1/−1|judgeOpenVPNFlow|改 459c5b6a0 ≈4b95aeefe|同路径|
|1093 9355cdcad|protocol/tailscale/endpoint.go|M +13/−135|Start,start,listenPacket,postStart|改 e483d3077 ≈0dc59c075|FIX-08 同路径|
|1093 9355cdcad|protocol/tailscale/port.go|M +1/−1|JudgeFlow|改 d1990e920 ≈3adaf962a|FIX-08 同路径|
|1093 9355cdcad|protocol/tailscale/system_binding.go|A +149/−0|newSystemBinding,hooks,watch|离 4b95aeefe ≈0dc59c075|FIX-08 同路径|
|1093 9355cdcad|protocol/tailscale/tailcat_derp.go|A +171/−0|newTailcatDERP,start,resolve,fetchMap,staleOr…|改 9431f6737 ≈0dc59c075|FIX-08 同路径|
|1093 9355cdcad|protocol/tailscale/tailcat_disco.go|A +101/−0|isTailcatMeowPacket,isTailcatMeowedPacket,encodeTailcatMeowPing,encodeTailcatMeowed,parseTailcatMeowPing…|离 4b95aeefe ≈0dc59c075|FIX-08 同路径|
|1093 9355cdcad|protocol/tailscale/tailcat_inbound.go|A +249/−0|RegisterTailcatInbound,NewTailcatInbound,PublicKey,UserPublicKeys,References…|改 9d6a6aef8 ≈4b95aeefe|FIX-08 同路径|
|1093 9355cdcad|protocol/tailscale/tailcat_key.go|A +74/−0|NewTailcatPrivateKey,TailcatPublicKey,TailcatDiscoPrivateKey,DecodeTailcatKey,EncodeTailcatKey…|改 4b95aeefe ≈0dc59c075|FIX-08 同路径|
|1093 9355cdcad|protocol/tailscale/tailcat_node.go|A +639/−0|newTailcatNode,buildFilter,start,close,selfNode…|改 8c612153d ≈0dc59c075|FIX-08 同路径|
|1093 9355cdcad|protocol/tailscale/tailcat_outbound.go|A +438/−0|RegisterTailcatOutbound,NewTailcatOutbound,Start,closeNodeLocked,acquire…|改 a5ab1a9b4 ≈0dc59c075|FIX-08 同路径|
|1093 9355cdcad|protocol/tun/inbound.go|M +1/−1|JudgeFlow|改 13beeead3 ≈c07264ab1|ARCH-02 同路径|
|1093 9355cdcad|protocol/wireguard/endpoint.go|M +1/−1|JudgeFlow|改 735084dca ≈3adaf962a|ARCH-01/FIX-01 同路径|
|1093 9355cdcad|service/derp/service.go|M +40/−0|NewService,Start|改 7612c507e ≈0dc59c075|同路径|
|1094 77b8e27a7|common/process/searcher_windows.go|M +1/−1|Close|改 1607b7c69 ≈0b0b9e884|同路径|
|1095 3574b41fa|option/rule.go|M +2/−2||改 7f20e104e ≈66019b502|同路径|
|1095 3574b41fa|option/rule_dns.go|M +2/−2||改 7f20e104e ≈66019b502|同路径|
|1095 3574b41fa|option/rule_set.go|M +2/−2||改 7f20e104e ≈66019b502|同路径|
|1095 3574b41fa|schema/generator.go|M +33/−14|Describe,FlattenStruct,taggedFieldNode|改 7f20e104e ≈66019b502|同路径|
|1095 3574b41fa|schema/schema.go|M +33/−0|DurationNode,IPAddressNode,IPPrefixNode,IPAddressOrPrefixNode|同 b68a76f7d ≈66019b502|同路径|
|1096 375840ae6|common/sniff/dns.go|M +65/−19|StreamDomainNameQuery,DomainNameQuery,verifyDNSQueryHeader|同 36afe6fc7 ≈55167590a|同路径|
|1097 13beeead3|protocol/tun/inbound.go|M +3/−0|routeAddressSetPrefixes|改 d6ec862af ≈18faa1fe5|ARCH-02 同路径|
|1098 a7a422513|common/badhttp/badhttp.go|A +36/−0|ReadRequest,URLSetPath,ParseBasicAuth,SourceAddress,ForwardedSource|改 a392041f7 ≈736f6d227|同路径|
|1098 a7a422513|common/httpclient/http3_transport.go|M +20/−15|newHTTP3RoundTripper,markH3Broken,NewQUICConfig|改 dee9d168e ≈736f6d227|ARCH-06 同路径|
|1098 a7a422513|common/sniff/http.go|M +2/−2|ReadRequest,NewReader|同 a392041f7 ≈736f6d227|同路径|
|1098 a7a422513|dns/transport/https.go|M +2/−2|NewHTTPS|改 a392041f7 ≈736f6d227|FIX-04 同路径|
|1098 a7a422513|dns/transport/quic/http3.go|M +2/−2|NewHTTP3|改 9b82cd444 ≈736f6d227|FIX-04 同路径|
|1098 a7a422513|include/quic.go|M +1/−0||改 d1990e920 ≈736f6d227|同路径|
|1098 a7a422513|option/http.go|M +54/−17|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext,unmarshalHTTPClientVersionOptions,unmarshalHTTPVersionOptions…|改 a392041f7 ≈736f6d227|同路径|
|1098 a7a422513|option/simple.go|M +85/−3|Versions,MarshalJSON,UnmarshalJSONContext,DescribeSchema|改 a392041f7 ≈736f6d227|同路径|
|1098 a7a422513|protocol/http/inbound.go|M +80/−21|NewInbound,Start,startHTTP3,NewConnection|改 d1990e920 ≈a392041f7|FIX-06 同路径|
|1098 a7a422513|protocol/http/outbound.go|M +101/−17|RegisterOutbound,NewOutbound,MultiplexEnabled,InterfaceUpdated,Start|改 d1990e920 ≈736f6d227|FIX-06 同路径|
|1098 a7a422513|protocol/http/quic/inbound_init.go|A +111/−0|init,SendDatagram,Close|离 d1990e920 ≈736f6d227|FIX-06 transport/http/forward.go|
|1098 a7a422513|protocol/hysteria2/realm.go|M +2/−2|NewRealmService|改 a392041f7 ≈736f6d227|同路径|
|1098 a7a422513|protocol/mixed/inbound.go|M +27/−25|NewInbound,Start,newConnection|改 a392041f7 ≈736f6d227|同路径|
|1098 a7a422513|protocol/naive/inbound.go|M +3/−3|ServeHTTP|改 a392041f7 ≈736f6d227|同路径|
|1098 a7a422513|service/ssmapi/api.go|M +2/−2|Route|同 a392041f7 ≈736f6d227|同路径|
|1098 a7a422513|transport/http/capsule.go|A +402/−0|readVarint,decodeVarint,varintLen,putVarint,readDatagramCapsule…|改 d1990e920 ≈736f6d227|FIX-06 同路径|
|1098 a7a422513|transport/http/client.go|A +403/−0|NewClient,ResolveVersion,MultiplexEnabled,http3Available,markHTTP3Broken…|改 d1990e920 ≈736f6d227|FIX-06 同路径|
|1098 a7a422513|transport/http/client_h2.go|A +127/−0|acquireHTTP2,connectHTTP2,roundTripHTTP2,connectAndClose|改 d1990e920 ≈736f6d227|FIX-06 同路径|
|1098 a7a422513|transport/http/client_h3.go|A +331/−0|init,newHTTP3Client,acquire,openStream,DialContext…|改 d1990e920 ≈736f6d227|FIX-06 同路径|
|1098 a7a422513|transport/http/connect_udp.go|A +178/−0|parseConnectUDPTarget,connectUDPURL,requestIsConnectUDP,serveConnectUDP,connectUDPHTTP1…|改 d1990e920 ≈736f6d227|FIX-06 同路径|
|1098 a7a422513|transport/http/extended_connect.go|A +14/−0|init|离 e3ecbd189 ≈736f6d227|FIX-06 transport/http/client.go|
|1098 a7a422513|transport/http/forward.go|A +250/−0|closed,readResponse,closeErr,openUpstream,serveForward…|改 d1990e920 ≈736f6d227|FIX-06 同路径|
|1098 a7a422513|transport/http/header.go|A +82/−0|〔略〕|同 a392041f7 ≈736f6d227|FIX-06 同路径|
|1098 a7a422513|transport/http/reader.go|A +65/−0|NewReader,setLimit,cachedConn,Read|同 a392041f7 ≈736f6d227|FIX-06 同路径|
|1098 a7a422513|transport/http/server.go|A +124/−0|NewServer,ServeConnection,HTTP3Handler,finishConnection|改 d1990e920 ≈736f6d227|FIX-06 同路径|
|1098 a7a422513|transport/http/server_conn.go|A +173/−0|serve,serveRequest,serveConnect,reject,rejectAndClose…|改 d1990e920 ≈736f6d227|FIX-06 同路径|
|1098 a7a422513|transport/http/server_h2.go|A +277/−0|isHTTP2Preface,ConnectionState,serveHTTP2,ServeHTTP,serveConnect…|改 d1990e920 ≈736f6d227|FIX-06 同路径|
|1098 a7a422513|transport/http/stream_conn.go|A +108/−0|Read,Write,wrapError,CloseWrite,Close…|离 dee9d168e ≈736f6d227|FIX-06 同路径|
|1098 a7a422513|transport/v2raygrpclite/server.go|M +2/−2|ServeHTTP|改 a392041f7 ≈736f6d227|同路径|
|1098 a7a422513|transport/v2rayhttp/client.go|M +2/−2|NewClient|改 61c433762 ≈736f6d227|同路径|
|1098 a7a422513|transport/v2rayhttp/server.go|M +2/−2|ServeHTTP|改 dee9d168e ≈736f6d227|同路径|
|1098 a7a422513|transport/v2rayhttpupgrade/client.go|M +2/−2|NewClient|改 a392041f7 ≈736f6d227|同路径|
|1098 a7a422513|transport/v2rayhttpupgrade/server.go|M +2/−2|ServeHTTP|同 a392041f7 ≈736f6d227|同路径|
|1098 a7a422513|transport/v2raywebsocket/client.go|M +2/−2|NewClient|改 a392041f7 ≈736f6d227|同路径|
|1098 a7a422513|transport/v2raywebsocket/server.go|M +2/−2|ServeHTTP|同 a392041f7 ≈736f6d227|同路径|
|1099 d1990e920|constant/proxy.go|M +6/−0|ProxyDisplayName|改 4b95aeefe ≈93ac25d89|同路径|
|1099 d1990e920|include/quic.go|M +0/−1||同 a392041f7 ≈93ac25d89|同路径|
|1099 d1990e920|include/registry.go|M +2/−0|EndpointRegistry|改 4b95aeefe ≈93ac25d89|同路径|
|1099 d1990e920|option/masque.go|A +121/−0|ResolvedVersion,MarshalJSON,UnmarshalJSONContext,DescribeSchema,Versions|改 0b2ee2b4f ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1099 d1990e920|protocol/http/inbound.go|M +3/−23|NewInbound,Start|改 a392041f7 ≈93ac25d89|FIX-06 同路径|
|1099 d1990e920|protocol/http/outbound.go|M +2/−55|NewOutbound|改 dee9d168e ≈93ac25d89|FIX-06 同路径|
|1099 d1990e920|protocol/http/quic/inbound_init.go|D +0/−111|init,SendDatagram,Close|离 a392041f7 ≈93ac25d89|FIX-06 transport/http/forward.go|
|1099 d1990e920|protocol/masque/client.go|A +374/−0|NewClientEndpoint,Start,UpdateConfiguration,WriteInboundBuffers,InterfaceUpdated…|改 e483d3077 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1099 d1990e920|protocol/masque/endpoint.go|A +122/−0|RegisterEndpoint,newDeviceOptions,newConnection,newPacketConnection,newDNSPacket…|改 8c7872fb2 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1099 d1990e920|protocol/masque/server.go|A +325/−0|NewServerEndpoint,resolve,Start,NewConnection,WriteInboundBuffers…|改 8c7872fb2 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1099 d1990e920|protocol/openconnect/client.go|M +14/−11|NewEndpoint,handleTunnelConfiguration,Start|改 e483d3077 ≈93ac25d89|同路径|
|1099 d1990e920|protocol/openvpn/client.go|M +18/−11|NewClientEndpoint,handleTunnelConfiguration,Start|改 e483d3077 ≈93ac25d89|同路径|
|1099 d1990e920|protocol/openvpn/server.go|M +14/−12|NewServerEndpoint,Start,writeRouteMisses|改 8c7872fb2 ≈93ac25d89|同路径|
|1099 d1990e920|protocol/tailscale/port.go|M +1/−1|WritePackets|改 735084dca ≈93ac25d89|FIX-08 同路径|
|1099 d1990e920|transport/device/device.go|A +194/−0|New,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|改 8c7872fb2 ≈93ac25d89|同路径|
|1099 d1990e920|transport/device/stack.go|A +148/−0|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|改 8c7872fb2 ≈93ac25d89|同路径|
|1099 d1990e920|transport/device/system.go|A +398/−0|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|改 8c7872fb2 ≈93ac25d89|同路径|
|1099 d1990e920|transport/device/system_stack.go|A +116/−0|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|改 8c7872fb2 ≈93ac25d89|同路径|
|1099 d1990e920|transport/http/capsule.go|M +39/−26|readVarint,ReadVarint,decodeVarint,DecodeVarint,varintLen…|改 8c7872fb2 ≈93ac25d89|FIX-06 同路径|
|1099 d1990e920|transport/http/client.go|M +99/−72|NewClientWithTLS,NewClient,ResetConnections,connect,buildRequestHeader…|改 e3ecbd189 ≈93ac25d89|FIX-06 同路径|
|1099 d1990e920|transport/http/client_h2.go|M +1/−10|connectHTTP2,roundTripHTTP2|改 e3ecbd189 ≈93ac25d89|FIX-06 同路径|
|1099 d1990e920|transport/http/client_h3.go|M +13/−19|newHTTP3Client,openStream,DialContext,ListenPacket,OpenTunnel…|改 dee9d168e ≈93ac25d89|FIX-06 同路径|
|1099 d1990e920|transport/http/connect_udp.go|M +3/−78|parseConnectUDPTarget,connectUDPURL,serveConnectUDP,connectUDPHTTP1,connectUDPHTTP2…|改 dee9d168e ≈93ac25d89|FIX-06 同路径|
|1099 d1990e920|transport/http/forward.go|M +2/−2|serveForward|改 a392041f7 ≈93ac25d89|FIX-06 同路径|
|1099 d1990e920|transport/http/server.go|M +33/−3|NewServer,ServeConnection,HTTP3Handler,ConfigureTLS,ListenHTTP3|改 ccdb1f678 ≈93ac25d89|FIX-06 同路径|
|1099 d1990e920|transport/http/server_conn.go|M +28/−21|serveRequest,serveConnect,reject,rejectAndClose,writeReject|改 ccdb1f678 ≈93ac25d89|FIX-06 同路径|
|1099 d1990e920|transport/http/server_h2.go|M +28/−17|ServeHTTP|改 9431f6737 ≈93ac25d89|FIX-06 同路径|
|1099 d1990e920|transport/http/server_h3.go|A +109/−0|init,SendDatagram,Close|改 7612c507e ≈93ac25d89|FIX-06 同路径|
|1099 d1990e920|transport/http/tunnel_client.go|A +170/−0|OpenTunnel,openTunnel,openTunnelHTTP1AndClose,openTunnelHTTP1,openTunnelHTTP2…|改 e3ecbd189 ≈93ac25d89|FIX-06 同路径|
|1099 d1990e920|transport/http/tunnel_server.go|A +160/−0|authenticate,upgradeTunnelHandler,Request,Source,Accept…|改 dee9d168e ≈93ac25d89|FIX-06 同路径|
|1099 d1990e920|transport/masque/capsule.go|A +166/−0|Contains,parseAddresses,parseVersion,parseRoutes,appendAddress…|改 0b2ee2b4f ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1099 d1990e920|transport/masque/client.go|A +478/−0|NewClient,Start,Close,notifyStateLocked,loop…|改 8c7872fb2 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1099 d1990e920|transport/masque/icmp.go|A +59/−0|packetAddresses,isControlProtocol,decrementHopLimit,buildICMPError|同 0b2ee2b4f ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1099 d1990e920|transport/masque/pool.go|A +63/−0|newAddressPool,usable,allocate,release|改 0b2ee2b4f ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1099 d1990e920|transport/masque/server.go|A +432/−0|NewServer,NewTunnelRequest,releaseSession,lookup,Contains…|改 8c7872fb2 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1099 d1990e920|transport/masque/session.go|A +250/−0|newSession,run,loopDatagram,loopSend,loopCapsule…|改 8c7872fb2 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1099 d1990e920|transport/masque/template.go|A +237/−0|ParseTemplate,Expand,Match,parseTarget|同 0b2ee2b4f ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1099 d1990e920|transport/openconnect/configuration.go|A +42/−0|import,const|改 8c7872fb2 ≈93ac25d89|同路径|
|1099 d1990e920|transport/openconnect/device.go|D +0/−220|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离 383b046cb ≈93ac25d89|未定位|
|1099 d1990e920|transport/openconnect/device_stack.go|D +0/−147|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离 383b046cb ≈93ac25d89|未定位|
|1099 d1990e920|transport/openconnect/device_system.go|D +0/−379|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 0b2ee2b4f ≈93ac25d89|未定位|
|1099 d1990e920|transport/openconnect/device_system_stack.go|D +0/−116|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 383b046cb ≈93ac25d89|未定位|
|1099 d1990e920|transport/openvpn/configuration.go|A +37/−0|const|改 8c7872fb2 ≈93ac25d89|同路径|
|1099 d1990e920|transport/openvpn/device.go|D +0/−228|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离 383b046cb ≈93ac25d89|未定位|
|1099 d1990e920|transport/openvpn/device_stack.go|D +0/−156|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离 383b046cb ≈93ac25d89|未定位|
|1099 d1990e920|transport/openvpn/device_system.go|D +0/−400|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 0b2ee2b4f ≈93ac25d89|未定位|
|1099 d1990e920|transport/openvpn/device_system_stack.go|D +0/−117|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 383b046cb ≈93ac25d89|未定位|
|1099 d1990e920|transport/wireguard/port.go|M +1/−1|WritePackets|离 735084dca ≈93ac25d89|ARCH-01/FIX-01 同路径|
|1100 ece76e0cb|common/httpclient/apple_transport_darwin.go|M +73/−40|verifyApplePinnedPublicKeySHA256,splitApplePinnedHashes,box_apple_http_verify_public_key_sha256,verifyApplePinnedCertificate,box_apple_http_verify_pinned_certificate…|改 74dfc6182 ≈d1979042c|ARCH-06 同路径|
|1100 ece76e0cb|common/httpclient/apple_transport_darwin.h|M +7/−3||同 74dfc6182 ≈d1979042c|ARCH-06 同路径|
|1100 ece76e0cb|common/tls/apple_client_platform.go|M +2/−2|ClientHandshake|同 74dfc6182 ≈d1979042c|LXPORT-04 同路径|
|1100 ece76e0cb|common/tls/reality_server.go|M +1/−0|NewRealityServer|改 9a65820a1 ≈d1979042c|LXPORT-04 同路径|
|1100 ece76e0cb|common/tls/std_client.go|M +18/−15|newSTDClient,verifyConnection,VerifyPublicKeySHA256,VerifyPinnedCertificate|改 74dfc6182 ≈d1979042c|LXPORT-04 同路径|
|1100 ece76e0cb|common/tls/std_server.go|M +9/−8|NewSTDServer|改 9a65820a1 ≈d1979042c|LXPORT-04 同路径|
|1100 ece76e0cb|common/tls/system_client.go|M +2/−2|ValidateSystemTLSOptions|改 74dfc6182 ≈d1979042c|LXPORT-04 同路径|
|1100 ece76e0cb|common/tls/system_client_engine.go|M +4/−1|clone,newSystemTLSConfig|改 74dfc6182 ≈d1979042c|LXPORT-04 同路径|
|1100 ece76e0cb|common/tls/utls_client.go|M +3/−3|newUTLSClient|改 7612c507e ≈d1979042c|LXPORT-04 同路径|
|1100 ece76e0cb|common/tls/windows_client.go|M +2/−2|ClientHandshake|改 74dfc6182 ≈d1979042c|LXPORT-04 同路径|
|1100 ece76e0cb|option/tls.go|M +2/−0||改 94be29729 ≈d1979042c|同路径|
|1101 e3ecbd189|transport/http/client.go|M +1/−0|New|改 dee9d168e ≈fdbdb5cad|FIX-06 同路径|
|1101 e3ecbd189|transport/http/client_h2.go|M +5/−10|acquireHTTP2,roundTripHTTP2|改 dee9d168e ≈fdbdb5cad|FIX-06 同路径|
|1101 e3ecbd189|transport/http/client_h2_legacy.go|A +34/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip|离 52822cc2e ≈fdbdb5cad|FIX-06 同路径|
|1101 e3ecbd189|transport/http/client_h2_wrap.go|A +47/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip,http2RoundTrip…|离 dee9d168e ≈fdbdb5cad|FIX-06 同路径|
|1101 e3ecbd189|transport/http/extended_connect.go|D +0/−14|init|离 a392041f7 ≈fdbdb5cad|FIX-06 transport/http/client.go|
|1101 e3ecbd189|transport/http/extended_connect_legacy.go|A +18/−0|init|改 52822cc2e ≈fdbdb5cad|FIX-06 同路径|
|1101 e3ecbd189|transport/http/extended_connect_wrap_badlinkname.go|A +17/−0|init|改 52822cc2e ≈fdbdb5cad|FIX-06 transport/http/client.go|
|1101 e3ecbd189|transport/http/extended_connect_wrap_stub.go|A +5/−0||离 52822cc2e ≈fdbdb5cad|FIX-06 transport/http/client.go|
|1101 e3ecbd189|transport/http/tunnel_client.go|M +4/−1|openTunnel|改 dee9d168e ≈fdbdb5cad|FIX-06 同路径|
|1101 e3ecbd189|transport/v2rayhttp/force_close_go127.go|M +1/−1||离 5e867275e ≈bc74b2031|同路径|
|1101 e3ecbd189|transport/v2rayhttp/force_close_go127_stub.go|M +1/−1||离 5e867275e ≈bc74b2031|同路径|
|1101 e3ecbd189|transport/v2rayhttp/force_close_legacy.go|M +1/−1||离 5e867275e ≈bc74b2031|同路径|
|1103 d6ec862af|adapter/network.go|M +2/−0|RegisterBridgeInterface,BridgeInterfaces|改 b9ac3c830 ≈3b5ae7770|同路径|
|1103 d6ec862af|experimental/libbox/redirect.go|M +3/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 8ca3ffc4f ≈3b5ae7770|MEM-07 同路径|
|1103 d6ec862af|protocol/bridge/backend_linux.go|M +49/−99|newBackend,Start,start,startPlatform,batchReadLoop…|改 a63b3009c ≈3b5ae7770|同路径|
|1103 d6ec862af|protocol/bridge/netfilter_linux.go|M +149/−21|cleanupBridgeIptablesTable,setupBridgeFamily,removeBridgeFamily,bridgeFamilyRoute,bridgeFamilyRules…|改 a63b3009c ≈3b5ae7770|同路径|
|1103 d6ec862af|protocol/bridge/service_linux.go|M +23/−66|start,syncEgressFamilyLocked,Close|改 a63b3009c ≈3b5ae7770|同路径|
|1103 d6ec862af|protocol/tun/inbound.go|M +1/−0|Start|改 459c5b6a0 ≈3b5ae7770|ARCH-02 同路径|
|1103 d6ec862af|route/network.go|M +16/−0|AutoRedirectOutputMark,RegisterBridgeInterface,BridgeInterfaces|改 459c5b6a0 ≈3b5ae7770|JJB-ARCH-03 同路径|
|1104 7f20e104e|cmd/internal/tun_bench/main.go|D +0/−284|main,main0,runTests,testOnce,Write|离 3a350c2d9 ≈83780b4a1|未定位|
|1104 7f20e104e|cmd/sing-box/cmd_geoip_export.go|M +9/−2|geoipExport|改 7612c507e ≈83780b4a1|同路径|
|1104 7f20e104e|common/srs/binary.go|M +9/−15|readDefaultRule,writeRuleItemUint16,writeRuleItemCIDR|改 9431f6737 ≈83780b4a1|同路径|
|1104 7f20e104e|option/rule.go|M +2/−2||改 b9ac3c830 ≈83780b4a1|同路径|
|1104 7f20e104e|option/rule_dns.go|M +2/−2||改 b9ac3c830 ≈83780b4a1|同路径|
|1104 7f20e104e|option/rule_set.go|M +2/−2||改 24d668ffe ≈83780b4a1|同路径|
|1104 7f20e104e|route/rule/rule_item_cidr.go|M +12/−19|NewIPCIDRItem|同 24d668ffe ≈83780b4a1|JJB-ARCH-03 同路径|
|1104 7f20e104e|schema/generator.go|M +8/−13|FlattenStruct,taggedFieldNode|改 7612c507e ≈83780b4a1|同路径|
|1105 b9ac3c830|adapter/dns.go|M +6/−0|ServerAddresses,SearchDomains|改 662c4f7b9 ≈012bf35a2|同路径|
|1105 b9ac3c830|adapter/network.go|M +6/−5|NormalizeWIFIBSSID|改 459c5b6a0 ≈012bf35a2|同路径|
|1105 b9ac3c830|dns/transport/dhcp/dhcp.go|M +41/−6|RegisterTransport,Reset,ServerAddresses,SearchDomains,exchangeCold…|改 96cc1e4d9 ≈012bf35a2|FIX-04 同路径|
|1105 b9ac3c830|dns/transport/local/local.go|M +18/−0|useSystemResolver,ServerAddresses,SearchDomains|改 930884ccb ≈012bf35a2|FIX-04 同路径|
|1105 b9ac3c830|dns/transport/local/local_resolved.go|M +2/−0|ServerAddresses|改 96cc1e4d9 ≈012bf35a2|FIX-04 同路径|
|1105 b9ac3c830|dns/transport/local/local_resolved_linux.go|M +14/−4|Environment,ServerAddresses,createResolvedServerSet|改 96cc1e4d9 ≈012bf35a2|FIX-04 同路径|
|1105 b9ac3c830|experimental/libbox/dns.go|M +30/−0|PreferredDomain,ServerAddresses,SearchDomains|改 96cc1e4d9 ≈012bf35a2|MEM-07 同路径|
|1105 b9ac3c830|experimental/libbox/platform.go|M +5/−4||改 df4ac3f06 ≈012bf35a2|MEM-07 同路径|
|1105 b9ac3c830|experimental/libbox/service.go|M +3/−2|NetworkInterfaces|改 df4ac3f06 ≈012bf35a2|MEM-07 同路径|
|1105 b9ac3c830|option/rule.go|M +2/−0||改 c04cd3a61 ≈012bf35a2|同路径|
|1105 b9ac3c830|option/rule_dns.go|M +2/−0||改 b68a76f7d ≈012bf35a2|同路径|
|1105 b9ac3c830|protocol/openconnect/dns_transport.go|M +22/−0|Start,updateConfiguration,Reset,ServerAddresses,SearchDomains…|改 662c4f7b9 ≈012bf35a2|同路径|
|1105 b9ac3c830|protocol/openvpn/dns_transport.go|M +24/−0|Start,updateResolvers,failResolverUpdate,Raw,ServerAddresses…|改 662c4f7b9 ≈012bf35a2|同路径|
|1105 b9ac3c830|protocol/tailscale/dns_transport.go|M +29/−0|Start,updateDNSServers,Raw,ServerAddresses,SearchDomains…|改 383b046cb ≈012bf35a2|FIX-08 同路径|
|1105 b9ac3c830|route/rule/rule_default.go|M +10/−0|NewDefaultRule|改 662c4f7b9 ≈012bf35a2|JJB-ARCH-03 同路径|
|1105 b9ac3c830|route/rule/rule_dns.go|M +10/−0|NewDefaultDNSRule|改 662c4f7b9 ≈012bf35a2|JJB-ARCH-03 同路径|
|1105 b9ac3c830|route/rule/rule_item_dns_search_domain.go|A +72/−0|NewDNSSearchDomainItem,Start,Match,String|同 662c4f7b9 ≈012bf35a2|JJB-ARCH-03 同路径|
|1105 b9ac3c830|route/rule/rule_item_dns_server_address.go|A +78/−0|NewDNSServerAddressItem,Start,Match,String|同 662c4f7b9 ≈012bf35a2|JJB-ARCH-03 同路径|
|1105 b9ac3c830|service/resolved/transport.go|M +42/−0|Environment,ServerAddresses,SearchDomains|改 930884ccb ≈012bf35a2|同路径|
|1106 e483d3077|protocol/masque/client.go|M +3/−1|OnDemand|改 8c7872fb2 ≈42566a5bf|ARCH-03/FIX-07 同路径|
|1106 e483d3077|protocol/openconnect/client.go|M +3/−1|OnDemand|改 8c7872fb2 ≈42566a5bf|同路径|
|1106 e483d3077|protocol/openvpn/client.go|M +3/−1|OnDemand|改 8c7872fb2 ≈42566a5bf|同路径|
|1106 e483d3077|protocol/tailscale/endpoint.go|M +9/−3|SetKeepIdleConnections,awaitRunning|改 3ca1f90ae ≈42566a5bf|FIX-08 同路径|
|1106 e483d3077|transport/wireguard/endpoint.go|M +1/−1|SetIdle|离 8c7872fb2 ≈42566a5bf|ARCH-01/FIX-01 同路径|
|1108 8c7872fb2|protocol/bridge/backend_darwin.go|M +15/−23|WritePackets,batchReadLoop|改 5b83e79ed ≈79039a22f|同路径|
|1108 8c7872fb2|protocol/masque/client.go|M +5/−1|WriteInboundBuffers,FrontHeadroom,WritePackets|改 735084dca ≈79039a22f|ARCH-03/FIX-07 同路径|
|1108 8c7872fb2|protocol/masque/endpoint.go|M +14/−14|newDeviceOptions|改 459c5b6a0 ≈79039a22f|ARCH-03/FIX-07 同路径|
|1108 8c7872fb2|protocol/masque/server.go|M +15/−1|NewServerEndpoint,WriteInboundBuffers,FrontHeadroom,NewOutboundQueue,WritePackets|改 735084dca ≈79039a22f|ARCH-03/FIX-07 同路径|
|1108 8c7872fb2|protocol/openconnect/client.go|M +15/−14|NewEndpoint|改 735084dca ≈79039a22f|同路径|
|1108 8c7872fb2|protocol/openvpn/client.go|M +19/−15|NewClientEndpoint,buildClientDataChannelOptions|改 735084dca ≈79039a22f|同路径|
|1108 8c7872fb2|protocol/openvpn/server.go|M +40/−30|NewServerEndpoint,Start,buildServerOptions,buildStaticKeyServerOptions,WritePackets…|改 735084dca ≈79039a22f|同路径|
|1108 8c7872fb2|transport/device/device.go|M +38/−28|newStack,processInboundBuffers,DetachReturn,ReturnPath,FrontHeadroom|改 735084dca ≈79039a22f|同路径|
|1108 8c7872fb2|transport/device/stack.go|M +15/−5|PortMTU,NewOutboundQueue|改 735084dca ≈79039a22f|同路径|
|1108 8c7872fb2|transport/device/system.go|M +32/−25|newSystemDevice,readLoop,readLoopLinux,blockIPv6Enabled,FrontHeadroom|改 735084dca ≈79039a22f|同路径|
|1108 8c7872fb2|transport/device/system_stack.go|M +5/−0|packetDestination,NewOutboundQueue|改 d6400ca38 ≈79039a22f|同路径|
|1108 8c7872fb2|transport/http/capsule.go|M +31/−0|WriteDatagramCapsule,WriteDatagramCapsules|改 dee9d168e ≈79039a22f|FIX-06 同路径|
|1108 8c7872fb2|transport/masque/client.go|M +12/−11|connect,WritePacketBuffers,handlePacket,handlePacketTooBig|改 d6400ca38 ≈79039a22f|ARCH-03/FIX-07 同路径|
|1108 8c7872fb2|transport/masque/server.go|M +62/−18|NewTunnelRequest,releaseSession,lookup,route,RouteOutbound…|改 d6400ca38 ≈79039a22f|ARCH-03/FIX-07 同路径|
|1108 8c7872fb2|transport/masque/session.go|M +54/−77|newSession,run,loopDatagram,loopSend,readDatagramCapsule…|改 0b2ee2b4f ≈79039a22f|ARCH-03/FIX-07 同路径|
|1108 8c7872fb2|transport/openconnect/configuration.go|M +1/−6||同 0b2ee2b4f ≈79039a22f|同路径|
|1108 8c7872fb2|transport/openvpn/configuration.go|M +1/−4||同 0b2ee2b4f ≈79039a22f|同路径|
|1108 8c7872fb2|transport/wireguard/device.go|M +1/−1|SetDevice|离 735084dca ≈79039a22f|ARCH-01/FIX-01 同路径|
|1108 8c7872fb2|transport/wireguard/device_peer_router.go|A +122/−0|newPeerRouter,setPeers,route,writeUnrouted,close…|离 5b83e79ed ≈79039a22f|ARCH-01/FIX-01 同路径|
|1108 8c7872fb2|transport/wireguard/device_stack.go|M +15/−10|newStackDevice,Inet6Address,SetDevice,File,Write…|离 735084dca ≈79039a22f|ARCH-01/FIX-01 同路径|
|1108 8c7872fb2|transport/wireguard/device_system.go|M +1/−1|Inet6Address,SetDevice|离 735084dca ≈79039a22f|ARCH-01/FIX-01 同路径|
|1108 8c7872fb2|transport/wireguard/device_system_stack.go|M +13/−35|newSystemStackDevice,SetDevice,Write,isLocalDestination,inputPackets|离 383b046cb ≈79039a22f|ARCH-01/FIX-01 同路径|
|1108 8c7872fb2|transport/wireguard/endpoint.go|M +16/−13|NewEndpoint,Start|离 9f0a5d63d ≈79039a22f|ARCH-01/FIX-01 同路径|
|1109 9431f6737|common/srs/binary.go|M +9/−2|writeRule,writeDefaultRule,writeLogicalRule|改 7612c507e ≈367438220|同路径|
|1109 9431f6737|protocol/tailscale/tailcat_derp.go|M +12/−2|resolve|改 8c612153d ≈367438220|FIX-08 同路径|
|1109 9431f6737|transport/http/server_h2.go|M +2/−2|serveForward|改 dee9d168e ≈367438220|FIX-06 同路径|
|1111 735084dca|common/kernelports/pool.go|A +47/−0|ranges,PortSelectorRanges,ExpandSelectorRanges,Contains,ReleaseSelector|同 902c3ddfd ≈dbc7a42e7|同路径|
|1111 735084dca|common/kernelports/pool_darwin.go|A +17/−0|ephemeralRange|同 902c3ddfd ≈dbc7a42e7|同路径|
|1111 735084dca|common/kernelports/pool_linux.go|A +29/−0|ephemeralRange|同 902c3ddfd ≈dbc7a42e7|同路径|
|1111 735084dca|common/kernelports/pool_unix.go|A +87/−0|New,Acquire,ReserveSelector,Close|同 902c3ddfd ≈dbc7a42e7|同路径|
|1111 735084dca|common/kernelports/pool_unix_other.go|A +7/−0|ephemeralRange|同 902c3ddfd ≈dbc7a42e7|同路径|
|1111 735084dca|common/kernelports/pool_windows.go|A +121/−0|New,Acquire,ReserveSelector,Close|同 902c3ddfd ≈dbc7a42e7|同路径|
|1111 735084dca|protocol/bridge/backend_windows.go|M +99/−31|start,egressLabel,acquireReservations,selectorRanges,PortSelectorRanges…|同 902c3ddfd ≈dbc7a42e7|同路径|
|1111 735084dca|protocol/bridge/outbound.go|M +2/−5|PortMTU,PortSelectorRange,UpstreamPort|同 902c3ddfd ≈dbc7a42e7|同路径|
|1111 735084dca|protocol/bridge/reservation_windows.go|D +0/−73|acquirePortReservation,Close|离 902c3ddfd ≈dbc7a42e7|未定位|
|1111 735084dca|protocol/masque/client.go|M +4/−0|PortMTU,UpstreamPort|改 d6400ca38 ≈dbc7a42e7|ARCH-03/FIX-07 同路径|
|1111 735084dca|protocol/masque/server.go|M +4/−0|PortMTU,UpstreamPort|改 d6400ca38 ≈dbc7a42e7|ARCH-03/FIX-07 同路径|
|1111 735084dca|protocol/openconnect/client.go|M +4/−0|PortMTU,UpstreamPort|改 459c5b6a0 ≈dbc7a42e7|同路径|
|1111 735084dca|protocol/openvpn/client.go|M +4/−0|PortMTU,UpstreamPort|改 459c5b6a0 ≈dbc7a42e7|同路径|
|1111 735084dca|protocol/openvpn/server.go|M +4/−0|PortMTU,UpstreamPort|改 459c5b6a0 ≈dbc7a42e7|同路径|
|1111 735084dca|protocol/tailscale/port.go|M +7/−0|PortMTU,UpstreamPort|改 459c5b6a0 ≈dbc7a42e7|FIX-08 同路径|
|1111 735084dca|protocol/wireguard/endpoint.go|M +4/−0|PortMTU,UpstreamPort|改 459c5b6a0 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|1111 735084dca|route/route.go|M +1/−1|preMatchFlow|改 459c5b6a0 ≈dbc7a42e7|JJB-ARCH-03 同路径|
|1111 735084dca|transport/device/device.go|M +1/−0|UpstreamPort|改 d6400ca38 ≈dbc7a42e7|同路径|
|1111 735084dca|transport/device/stack.go|M +4/−0|PortMTU,UpstreamPort|改 d6400ca38 ≈dbc7a42e7|同路径|
|1111 735084dca|transport/device/system.go|M +29/−5|Start,PortMTU,UpstreamPort|改 0b2ee2b4f ≈dbc7a42e7|同路径|
|1111 735084dca|transport/wireguard/device.go|M +1/−0|UpstreamPort|离 383b046cb ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|1111 735084dca|transport/wireguard/device_stack.go|M +4/−0|Inet6Address,UpstreamPort|离 c5bbcdfc3 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|1111 735084dca|transport/wireguard/device_system.go|M +22/−0|SetDevice,UpstreamPort,Start,Close|离 8c612153d ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|1111 735084dca|transport/wireguard/port.go|M +4/−0|PortMTU,UpstreamPort|离 ce4f96db8 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|1112 930884ccb|dns/transport/dhcp/dhcp_shared.go|M +5/−19|newNameExchanger,nameList,avoidDNS|同 47bcefd3f ≈4dac486d5|FIX-04 同路径|
|1112 930884ccb|dns/transport/exchange_strategy.go|M +7/−0|restoreOriginalQuestion,ValidateQuestionName|改 47bcefd3f ≈4dac486d5|FIX-04 同路径|
|1112 930884ccb|dns/transport/local/local.go|M +1/−1|ExchangeAsync|改 96cc1e4d9 ≈4dac486d5|FIX-04 同路径|
|1112 930884ccb|dns/transport/local/local_shared.go|M +11/−24|serverSetFor,exchangeAsync,newNameExchanger|同 47bcefd3f ≈4dac486d5|FIX-04 同路径|
|1112 930884ccb|dns/transport/local/systemconfig/config.go|M +2/−46|Equal,ServerOffset,NameList,avoidDNS|同 47bcefd3f ≈4dac486d5|FIX-04 同路径|
|1112 930884ccb|dns/transport/local/systemconfig/source_resolv.go|M +0/−6|Close,readResolvConfig|同 47bcefd3f ≈4dac486d5|FIX-04 同路径|
|1112 930884ccb|dns/transport/local/systemconfig/source_windows.go|M +0/−1|Close|同 47bcefd3f ≈4dac486d5|FIX-04 同路径|
|1112 930884ccb|option/resolved.go|M +0/−1||改 7612c507e ≈4dac486d5|同路径|
|1112 930884ccb|service/resolved/service.go|M +0/−53|onNetworkUpdate,nameList,avoidDNS|同 47bcefd3f ≈4dac486d5|同路径|
|1112 930884ccb|service/resolved/transport.go|M +9/−32|NewTransport,ExchangeAsync,newNameExchanger|同 662c4f7b9 ≈4dac486d5|同路径|
|1113 d6400ca38|protocol/masque/client.go|M +10/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 459c5b6a0 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|1113 d6400ca38|protocol/masque/server.go|M +6/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 459c5b6a0 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|1113 d6400ca38|transport/device/device.go|M +1/−0|WaitWriteInboundBuffers|改 0b2ee2b4f ≈a33e0f51c|同路径|
|1113 d6400ca38|transport/device/stack.go|M +8/−0|WriteInboundBuffers,WaitWriteInboundBuffers,writeBuffers,waitWriteBuffers|改 6b98c5f95 ≈a33e0f51c|同路径|
|1113 d6400ca38|transport/device/system_stack.go|M +12/−4|UpdateConfiguration,writeBuffers,WaitWriteInboundBuffers|改 0b2ee2b4f ≈a33e0f51c|同路径|
|1113 d6400ca38|transport/masque/client.go|M +2/−1|handlePacket|改 dee9d168e ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|1113 d6400ca38|transport/masque/server.go|M +2/−1|handlePacket|改 0b2ee2b4f ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|1118 459c5b6a0|adapter/host.go|A +92/−0|JudgeHostFlow,flowNetworkName,NewFlowLogger,AttachFlow,CountForward…|改 55b0591c3 ≈3c5858f69|同路径|
|1118 459c5b6a0|adapter/network.go|M +2/−0|RegisterHostPort,HostPort|改 e6800b7c8 ≈3c5858f69|同路径|
|1118 459c5b6a0|adapter/router.go|M +2/−10|flowNetworkName|改 4b95aeefe ≈3c5858f69|同路径|
|1118 459c5b6a0|protocol/masque/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 0b2ee2b4f ≈3c5858f69|ARCH-03/FIX-07 同路径|
|1118 459c5b6a0|protocol/masque/endpoint.go|M +9/−4|RegisterEndpoint,newDNSPacket,judgeFlow|改 0b2ee2b4f ≈3c5858f69|ARCH-03/FIX-07 同路径|
|1118 459c5b6a0|protocol/masque/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 0b2ee2b4f ≈3c5858f69|ARCH-03/FIX-07 同路径|
|1118 459c5b6a0|protocol/openconnect/client.go|M +3/−1|NewEndpoint,DetachReturn|改 9a65820a1 ≈3c5858f69|同路径|
|1118 459c5b6a0|protocol/openconnect/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenConnectFlow,judgeFlow|同 4b95aeefe ≈3c5858f69|同路径|
|1118 459c5b6a0|protocol/openvpn/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 ce4f96db8 ≈55b0591c3|同路径|
|1118 459c5b6a0|protocol/openvpn/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenVPNFlow,judgeFlow|改 4b95aeefe ≈55b0591c3|同路径|
|1118 459c5b6a0|protocol/openvpn/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 383b046cb ≈55b0591c3|同路径|
|1118 459c5b6a0|protocol/tailscale/port.go|M +4/−1|JudgeFlow|改 ce4f96db8 ≈3c5858f69|FIX-08 同路径|
|1118 459c5b6a0|protocol/tun/inbound.go|M +3/−0|Start|改 570ebdb22 ≈3c5858f69|ARCH-02 同路径|
|1118 459c5b6a0|protocol/wireguard/endpoint.go|M +8/−1|NewEndpoint,JudgeFlow|改 bf1757efc ≈3c5858f69|ARCH-01/FIX-01 同路径|
|1118 459c5b6a0|route/flow_tracker.go|M +0/−58|newFlowLogger,AttachFlow,CountForward,CountReverse,FlowEstablished…|同 55b0591c3 ≈3c5858f69|JJB-ARCH-03 同路径|
|1118 459c5b6a0|route/network.go|M +12/−0|AutoRedirectOutputMark,RegisterHostPort,HostPort|改 9a65820a1 ≈3c5858f69|JJB-ARCH-03 同路径|
|1118 459c5b6a0|route/route.go|M +1/−1|preMatchFlow|改 dee9d168e ≈3c5858f69|JJB-ARCH-03 同路径|
|1119 6b98c5f95|transport/device/stack.go|M +36/−20|UpdateConfiguration,waitWriteBuffers,DialContext,ListenPacket,bindAddress…|改 a5ab1a9b4 ≈8021ee671|同路径|
|1120 afc2c1805|protocol/tun/redirect_platform_linux.go|M +1/−1|Close|改 1392770fc ≈afdcc3c70|ARCH-02 同路径|
|1122 cc5a67656|experimental/libbox/redirect_linux.go|M +3/−0|NewConnectionEx,NewDNSPacket|改 df4ac3f06 ≈a359c6f2b|MEM-07 同路径|
|1123 dee9d168e|common/httpclient/helpers.go|M +7/−12|requestReplayable,cloneRequestForRetry,mustGetBody|改 98e847506 ≈98e847506|ARCH-06 同路径|
|1123 dee9d168e|common/httpclient/http2_fallback_transport.go|M +5/−1|roundTrip|离 98e847506 ≈b4311f4d3|ARCH-06 同路径|
|1123 dee9d168e|common/httpclient/http3_transport.go|M +40/−21|newHTTP3FallbackTransport,roundTripHTTP3,roundTripHTTP3Race|改 9b82cd444 ≈98e847506|ARCH-06 同路径|
|1123 dee9d168e|protocol/http/outbound.go|M +12/−1|RegisterOutbound,InterfaceUpdated,SetKeepIdleConnections,CloseIdleConnections|改 a392041f7 ≈b4311f4d3|FIX-06 同路径|
|1123 dee9d168e|route/route.go|M +3/−4|routePacketConnection|改 9a65820a1 ≈b4311f4d3|JJB-ARCH-03 同路径|
|1123 dee9d168e|transport/http/capsule.go|M +25/−23|Unwrap,newHTTP3PacketConn,ReadPacket,SetDeadline,SetWriteDeadline…|同 a392041f7 ≈b4311f4d3|FIX-06 同路径|
|1123 dee9d168e|transport/http/client.go|M +60/−31|NewClientWithTLS,NewClient,DialContext,ResetConnections,SetKeepIdleConnections…|改 a392041f7 ≈b4311f4d3|FIX-06 同路径|
|1123 dee9d168e|transport/http/client_h2.go|M +85/−22|acquireHTTP2,dialHTTP2,releaseHTTP2,connectHTTP2,roundTripHTTP2…|改 9a65820a1 ≈b4311f4d3|FIX-06 同路径|
|1123 dee9d168e|transport/http/client_h2_wrap.go|M +25/−14|reserveNewRequest,http2RoundTrip,http2TransportInit,netHTTPClientConnRoundTrip,transportHTTP2NewClientConn|离 4c94bf58c ≈b4311f4d3|FIX-06 同路径|
|1123 dee9d168e|transport/http/client_h3.go|M +162/−60|newHTTP3Client,acquire,dialConn,openStream,release…|改 7612c507e ≈b4311f4d3|FIX-06 同路径|
|1123 dee9d168e|transport/http/connect_udp.go|M +2/−2|serveConnectUDP|改 a392041f7 ≈b4311f4d3|FIX-06 同路径|
|1123 dee9d168e|transport/http/server_h2.go|M +2/−2|serveConnect|改 5e65f5a45 ≈b4311f4d3|FIX-06 同路径|
|1123 dee9d168e|transport/http/stream_conn.go|M +5/−1|CloseWrite|离 a392041f7 ≈b4311f4d3|FIX-06 同路径|
|1123 dee9d168e|transport/http/tunnel_client.go|M +14/−8|OpenTunnel,openTunnel,openTunnelHTTP1,openTunnelHTTP2|改 9a65820a1 ≈b4311f4d3|FIX-06 同路径|
|1123 dee9d168e|transport/http/tunnel_server.go|M +2/−2|Accept|改 0b2ee2b4f ≈b4311f4d3|FIX-06 同路径|
|1123 dee9d168e|transport/masque/client.go|M +2/−5|connect,Suspend,Resume|改 0b2ee2b4f ≈b4311f4d3|ARCH-03/FIX-07 同路径|
|1123 dee9d168e|transport/v2rayhttp/conn.go|M +49/−11|NeedAdditionalReadDeadline,Close,Write,WriteBuffer|改 98e847506 ≈b4311f4d3|同路径|
|1123 dee9d168e|transport/v2rayhttp/server.go|M +2/−2|ServeHTTP|改 a392041f7 ≈b4311f4d3|同路径|
|1124 8f00f065c|common/ipset/set.go|M +3/−0|Ranges6|同 24d668ffe ≈f77dc9511|同路径|
|1124 8f00f065c|route/router.go|M +9/−1|Start|改 9a65820a1 ≈f77dc9511|JJB-ARCH-03 同路径|
|1124 8f00f065c|route/rule/rule_set_local.go|M +5/−1|reloadFile|同 9a65820a1 ≈f77dc9511|JJB-ARCH-03 同路径|
|1124 8f00f065c|route/rule/rule_set_mmap_ios.go|M +13/−17|mmapRuleSet,writeAndMmapRuleSet|同 24d668ffe ≈f77dc9511|JJB-ARCH-03 同路径|
|1124 8f00f065c|route/rule/rule_set_mmap_stub.go|M +2/−2|mmapRuleSet|同 24d668ffe ≈f77dc9511|JJB-ARCH-03 同路径|
|1124 8f00f065c|route/rule/rule_set_remote.go|M +5/−1|loadBytes|改 24d668ffe ≈f77dc9511|JJB-ARCH-03 同路径|
|1125 96cc1e4d9|dns/transport/dhcp/dhcp.go|M +2/−9|Reset|改 b88c2f53a ≈9a23309c8|FIX-04 同路径|
|1125 96cc1e4d9|dns/transport/local/local.go|M +11/−1|useSystemResolver,ServerAddresses|同 662c4f7b9 ≈9a23309c8|FIX-04 同路径|
|1125 96cc1e4d9|dns/transport/local/local_resolved.go|M +1/−0|SearchDomains|同 662c4f7b9 ≈9a23309c8|FIX-04 同路径|
|1125 96cc1e4d9|dns/transport/local/local_resolved_linux.go|M +12/−3|ServerAddresses,SearchDomains,createResolvedServerSet|同 662c4f7b9 ≈9a23309c8|FIX-04 同路径|
|1125 96cc1e4d9|experimental/libbox/dns.go|M +11/−2|SearchDomains,Environment,normalizeSearchDomains|改 f47828596 ≈9a23309c8|MEM-07 同路径|
|1125 96cc1e4d9|route/reference.go|M +6/−0|NewReferenceManager|改 3ca1f90ae ≈9a23309c8|ARCH-05 同路径|
|1125 96cc1e4d9|route/reference_rule.go|M +36/−0|collectRuleReferences,collectDNSRuleReferences,appendRuleTransports,appendDNSRuleTransports|改 f1e070785 ≈9a23309c8|ARCH-05 同路径|
|1126 3ca1f90ae|protocol/tailscale/endpoint.go|M +12/−6|OnDemand,requestResume,suspendLocked,awaitRunning|改 7bb2a8068 ≈b12821dcb|FIX-08 同路径|
|1126 3ca1f90ae|route/reference.go|M +4/−0|applyKeepIdle|改 ce4f96db8 ≈b12821dcb|ARCH-05 同路径|
|1128 c5bbcdfc3|transport/wireguard/device_stack.go|M +0/−2|DialContext|离 8c612153d ≈9289671ca|ARCH-01/FIX-01 同路径|
|1129 ccdb1f678|transport/http/server.go|M +1/−1|ServeConnection|同 a392041f7 ≈978dd58b1|FIX-06 同路径|
|1129 ccdb1f678|transport/http/server_conn.go|M +15/−10|reject,rejectAndClose,writeReject|同 a392041f7 ≈978dd58b1|FIX-06 同路径|
|1130 570ebdb22|protocol/tun/inbound.go|M +1/−1|NewInbound|改 8ca3ffc4f ≈dcd73f7a8|ARCH-02 同路径|
|1132 a6245c284|common/listener/listener_udp.go|M +0/−15|ListenUDPWithConfig,DialContext|改 c8bac4aed ≈e19fce5d7|同路径|
|1134 7612c507e|cmd/internal/app_store_connect/main.go|M +10/−10|publishTestflight,cancelAppStore,submitAppStoreVersion|改 36e3f16fb ≈c2b9ebd5d|同路径|
|1134 7612c507e|cmd/sing-box/cmd_api_tailscale_ssh_windows.go|M +1/−2|executeSSH|同 36e3f16fb ≈bc74b2031|FIX-08 同路径|
|1134 7612c507e|cmd/sing-box/cmd_geoip_export.go|M +1/−2|geoipExport|同 3a350c2d9 ≈4890364d6|同路径|
|1134 7612c507e|common/srs/binary.go|M +4/−4|readDefaultRule|同 36e3f16fb ≈c2b9ebd5d|同路径|
|1134 7612c507e|common/tls/utls_client.go|M +1/−2|ConnectionState|改 9a65820a1 ≈bc74b2031|LXPORT-04 同路径|
|1134 7612c507e|dns/client.go|M +2/−4|exchangeToTransport,exchangeToTransportAsync|改 36e3f16fb ≈bc74b2031|JJB-ARCH-05 同路径|
|1134 7612c507e|dns/transport/local/local_darwin.go|M +1/−2|systemExchangeAsync|改 36e3f16fb ≈bc74b2031|FIX-04 同路径|
|1134 7612c507e|dns/transport/quic/quic.go|M +2/−4|isQUICRetryError|改 9b82cd444 ≈bc74b2031|FIX-04 同路径|
|1134 7612c507e|experimental/cachefile/cache.go|M +1/−2|batch|改 a86977b1d ≈bc74b2031|JJB-ARCH-07 同路径|
|1134 7612c507e|option/resolved.go|M +1/−2|UnmarshalJSONContext|同 36e3f16fb ≈bc74b2031|同路径|
|1134 7612c507e|option/rule_nested.go|M +1/−2|appendJSONFieldNames|改 c04cd3a61 ≈bc74b2031|同路径|
|1134 7612c507e|schema/generator.go|M +1/−2|FlattenStruct|同 36e3f16fb ≈bc74b2031|同路径|
|1134 7612c507e|service/derp/service.go|M +1/−1|NewService|改 36e3f16fb ≈bc74b2031|同路径|
|1134 7612c507e|service/resolved/resolve1.go|M +1/−2|wrapError|同 36e3f16fb ≈bc74b2031|同路径|
|1134 7612c507e|transport/http/client_h3.go|M +1/−2|SendDatagram|改 9b82cd444 ≈4890364d6|FIX-06 同路径|
|1134 7612c507e|transport/http/server_h3.go|M +1/−2|SendDatagram|改 9b82cd444 ≈4890364d6|FIX-06 同路径|
|1134 7612c507e|transport/v2raywebsocket/conn.go|M +1/−2|wrapWsError|改 36e3f16fb ≈bc74b2031|同路径|
|1136 5e65f5a45|transport/http/server_h2.go|M +4/−3|serveConnect|改 a392041f7 ≈69a243837|FIX-06 同路径|
|1137 8c612153d|protocol/tailscale/tailcat_derp.go|M +2/−2|newTailcatDERP|改 4b95aeefe ≈92ea9a04f|FIX-08 同路径|
|1137 8c612153d|protocol/tailscale/tailcat_node.go|M +4/−4|start,userName,onDERPRecv,onMeow,loopMeow|改 4b95aeefe ≈92ea9a04f|FIX-08 同路径|
|1137 8c612153d|protocol/tailscale/taildrop.go|M +4/−3|IsSelfUntagged,PeerCaps,HasCapability,Self,CapMap…|改 9a65820a1 ≈92ea9a04f|FIX-08 同路径|
|1137 8c612153d|protocol/tailscale/taildrop_send.go|M +6/−4|SendTaildropFile,taildropTargets|改 383b046cb ≈92ea9a04f|FIX-08 同路径|
|1137 8c612153d|protocol/tailscale/tun_device_unix.go|M +37/−28|File,Read|离 383b046cb ≈92ea9a04f|FIX-08 同路径|
|1137 8c612153d|protocol/tailscale/tun_device_windows.go|M +2/−2|File,Read|离 383b046cb ≈92ea9a04f|FIX-08 同路径|
|1137 8c612153d|transport/wireguard/client_bind.go|M +33/−18|Open,receive,Send,BatchSize|离 e4081db13 ≈92ea9a04f|ARCH-01/FIX-01 同路径|
|1137 8c612153d|transport/wireguard/device_stack.go|M +1/−1|File,Read|离 bf1757efc ≈92ea9a04f|ARCH-01/FIX-01 同路径|
|1137 8c612153d|transport/wireguard/device_system.go|M +28/−9|File,Read|离 383b046cb ≈92ea9a04f|ARCH-01/FIX-01 同路径|
|1138 32a6b0337|protocol/tailscale/tailssh/accept_env.go|A +86/−0|acceptClientEnv,isDangerousEnvVar,forbiddenEnvKey,matchAcceptEnvPattern|离 db1e94d08 ≈485c2f531|FIX-08 同路径|
|1138 32a6b0337|protocol/tailscale/tailssh/conn.go|A +437/−0|Error,evaluatePolicy,matchPrincipals,mapLocalUser,isRootUser…|改 db1e94d08 ≈485c2f531|FIX-08 同路径|
|1138 32a6b0337|protocol/tailscale/tailssh/recording.go|M +27/−33|Unwrap,recorders,newConnID,startNewRecording,notifyControl…|离 383b046cb ≈485c2f531|FIX-08 同路径|
|1138 32a6b0337|protocol/tailscale/tailssh/server.go|M +269/−370|New,Start,Close,newConn,serverConfig…|改 383b046cb ≈1f436009a|FIX-08 同路径|
|1138 32a6b0337|protocol/tailscale/tailssh/server_helper_unix.go|M +30/−6|userSocketDirectories,Close,newAgentListener,chownUserSocket,privilegedPortRestricted|改 383b046cb ≈485c2f531|FIX-08 同路径|
|1138 32a6b0337|protocol/tailscale/tailssh/server_helper_windows.go|M +8/−0|newAgentListener,chownUserSocket,privilegedPortRestricted|改 383b046cb ≈485c2f531|FIX-08 同路径|
|1138 32a6b0337|protocol/tailscale/tailssh/shell_unix.go|M +13/−3|Close|改 db1e94d08 ≈485c2f531|FIX-08 同路径|
|1138 32a6b0337|protocol/tailscale/tailssh/user.go|M +3/−3|resolveLocalUser,lookupUser|改 383b046cb ≈1f436009a|FIX-08 同路径|
|1139 8ca3ffc4f|experimental/libbox/redirect.go|M +0/−3|encodeAutoRedirectOptions,decodeAutoRedirectOptions|同 9a65820a1 ≈0c6b29bb9|MEM-07 同路径|
|1139 8ca3ffc4f|option/tun.go|M +0/−1||同 e9ebe3f98 ≈0c6b29bb9|同路径|
|1139 8ca3ffc4f|protocol/tun/inbound.go|M +0/−1|NewInbound|改 1392770fc ≈0c6b29bb9|ARCH-02 同路径|
|1140 1392770fc|protocol/tun/inbound.go|M +107/−24|Start,updateRouteAddressSet,allow,storeRouteAddressSet,JudgeFlow|改 3be8b5aee ≈52613a075|ARCH-02 同路径|
|1140 1392770fc|protocol/tun/redirect_platform_linux.go|M +8/−1|Start|改 9a65820a1 ≈52613a075|ARCH-02 同路径|
|1141 3be8b5aee|protocol/tun/inbound.go|M +6/−2|NewInbound|改 c02ac008e ≈d988b676a|ARCH-02 同路径|
|1142 c04cd3a61|experimental/deprecated/constants.go|M +9/−0||改 9a65820a1 ≈28b84435e|同路径|
|1142 c04cd3a61|option/rule.go|M +6/−6|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext|改 9a65820a1 ≈28b84435e|同路径|
|1142 c04cd3a61|option/rule_action.go|M +14/−13|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext,DescribeSchema|改 9a65820a1 ≈d165e8afa|同路径|
|1142 c04cd3a61|option/rule_nested.go|M +2/−2|hasAnyJSONKey|改 9a65820a1 ≈28b84435e|同路径|
|1143 b88c2f53a|dns/transport/dhcp/dhcp.go|M +132/−24|Start,Reset,close,lifecycleContext,ExchangeAsync…|同 9a65820a1 ≈5ab7863ae|FIX-04 同路径|
|1144 ca477df3f|protocol/direct/outbound.go|M +1/−5|NewOutbound|改 9a65820a1 ≈9bbd4cb5d|同路径|
|1145 df4ac3f06|experimental/libbox/platform.go|M +1/−1|JudgeFlowFileDescriptor|改 9a65820a1 ≈ff432d51f|MEM-07 同路径|
|1145 df4ac3f06|experimental/libbox/redirect_linux.go|M +350/−11|CreateAutoRedirect,Close,UpdateRouteAddressSet,JudgeFlowFileDescriptor,RedirectListenerFileDescriptor…|改 9a65820a1 ≈ff432d51f|MEM-07 同路径|
|1145 df4ac3f06|experimental/libbox/redirect_stub.go|M +9/−1|CreateAutoRedirect|同 9a65820a1 ≈ff432d51f|MEM-07 同路径|
|1145 df4ac3f06|experimental/libbox/service.go|M +0/−70|UsePlatformAutoRedirect,CreateAutoRedirect,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor,JudgeFlow…|改 9a65820a1 ≈ff432d51f|MEM-07 同路径|
|1146 a86977b1d|adapter/fakeip.go|M +1/−6||同 9a65820a1 ≈feb96698f|同路径|
|1146 a86977b1d|dns/transport/fakeip/memory.go|M +50/−9|FakeIPSaveMetadata,FakeIPStore,FakeIPStoreAsync|同 9a65820a1 ≈feb96698f|FIX-04 同路径|
|1146 a86977b1d|dns/transport/fakeip/store.go|M +86/−16|NewStore,Close,Create,createNew,Reset|改 9a65820a1 ≈feb96698f|FIX-04 同路径|
|1146 a86977b1d|experimental/cachefile/cache.go|M +32/−14|New,start,resetDB|改 9a65820a1 ≈feb96698f|JJB-ARCH-07 同路径|
|1146 a86977b1d|experimental/cachefile/dns_cache.go|M +5/−1|queueDNSCache|同 9a65820a1 ≈feb96698f|JJB-ARCH-07 同路径|
|1146 a86977b1d|experimental/cachefile/fakeip.go|M +176/−110|loadFakeIP,FakeIPMetadata,putFakeIPMetadata,deleteFakeIPRange,FakeIPStoreAsync…|同 9a65820a1 ≈feb96698f|JJB-ARCH-07 同路径|
|1146 a86977b1d|experimental/cachefile/pending.go|M +26/−27|Flush,writePending|改 9a65820a1 ≈feb96698f|JJB-ARCH-07 同路径|
|1147 9b82cd444|common/httpclient/http3_transport.go|M +1/−1|newHTTP3RoundTripper|改 9a65820a1 ≈98b1d2a8f|ARCH-06 同路径|
|1147 9b82cd444|common/tls/ech_quic.go|M +9/−8|fetchSTDConfig,Dial,DialEarly,CreateTransport,CreatePacketTransport|同 9a65820a1 ≈65a820c80|LXPORT-04 common/tls/utls_client.go|
|1147 9b82cd444|dns/transport/quic/http3.go|M +1/−1|newTransport|改 9a65820a1 ≈65a820c80|FIX-04 同路径|
|1147 9b82cd444|dns/transport/quic/quic.go|M +1/−0|Exchange|同 9a65820a1 ≈65a820c80|FIX-04 同路径|
|1147 9b82cd444|protocol/naive/quic/inbound_init.go|M +1/−1|init|同 9a65820a1 ≈65a820c80|同路径|
|1147 9b82cd444|transport/http/client_h3.go|M +1/−1|dialConn|改 9a65820a1 ≈65a820c80|FIX-06 同路径|
|1147 9b82cd444|transport/http/server_h3.go|M +1/−1|init|改 9a65820a1 ≈65a820c80|FIX-06 同路径|
|1147 9b82cd444|transport/v2rayquic/client.go|M +1/−1|offerNew|同 9a65820a1 ≈65a820c80|同路径|
|1147 9b82cd444|transport/v2rayquic/server.go|M +1/−1|Serve|同 9a65820a1 ≈65a820c80|同路径|
|1154 4c94bf58c|transport/http/client_h2_wrap.go|M +7/−7|reserveNewRequest,roundTrip,transportFromH1Transport|离 9a65820a1 ≈acfbc91cf|FIX-06 同路径|
|1155 7bb2a8068|adapter/tailscale.go|M +1/−0|Reauthenticate|改 9a65820a1 ≈4db4ea92d|FIX-08 同路径|
|1155 7bb2a8068|cmd/sing-box/cmd_api_tailscale_reauthenticate.go|A +76/−0|init,runAPITailscaleReauthenticate|同 9a65820a1 ≈4db4ea92d|FIX-08 同路径|
|1155 7bb2a8068|daemon/started_service.go|M +25/−1|TailscaleLogout,TailscaleReauthenticate|改 9a65820a1 ≈4db4ea92d|MEM-07 同路径|
|1155 7bb2a8068|daemon/started_service.pb.go|M +453/−403|GetEndpointTag,Reset,String,ProtoMessage,ProtoReflect…|改 9a65820a1 ≈4db4ea92d|MEM-07 同路径|
|1155 7bb2a8068|daemon/started_service_grpc.pb.go|M +39/−0|TailscaleLogout,TailscaleReauthenticate,_StartedService_TailscaleLogout_Handler,_StartedService_TailscaleReauthenticate_Handler|改 9a65820a1 ≈4db4ea92d|MEM-07 同路径|
|1155 7bb2a8068|experimental/libbox/command_client.go|M +12/−0|TailscaleLogout,TailscaleReauthenticate|改 9a65820a1 ≈4db4ea92d|MEM-07 同路径|
|1155 7bb2a8068|protocol/tailscale/endpoint.go|M +30/−20|watchState,Logout,Reauthenticate|改 9a65820a1 ≈4db4ea92d|FIX-08 同路径|
|1156 c8bac4aed|common/listener/listener_udp.go|M +1/−0|ListenUDP|同 9a65820a1 ≈1f18ded09|同路径|
|1157 c02ac008e|protocol/tun/inbound.go|M +6/−93|Start,allow,storeRouteAddressSet,JudgeFlow|改 e9ebe3f98 ≈d3248cc8c|ARCH-02 同路径|
|1158 e9ebe3f98|option/tun.go|M +1/−0||改 9a65820a1|同路径|
|1158 e9ebe3f98|protocol/tun/file_descriptor_linux.go|A +31/−0|openFileDescriptorTUN|离 9a65820a1 ≈9a65820a1|ARCH-02 同路径|
|1158 e9ebe3f98|protocol/tun/file_descriptor_other.go|A +12/−0|openFileDescriptorTUN|离 9a65820a1 ≈9a65820a1|ARCH-02 同路径|
|1158 e9ebe3f98|protocol/tun/inbound.go|M +31/−2|NewInbound,Start|改 9a65820a1|ARCH-02 同路径|
|1160 9a65820a1|adapter/fakeip.go|M +1/−6||同 936a7bcd2 ≈feb96698f|同路径|
|1160 9a65820a1|adapter/inbound.go|M +2/−5||改 dcd228151|同路径|
|1160 9a65820a1|adapter/tailscale.go|M +1/−0|Reauthenticate|改 81e59290b ≈4db4ea92d|FIX-08 同路径|
|1160 9a65820a1|cmd/sing-box/cmd_api_tailscale_reauthenticate.go|A +76/−0|init,runAPITailscaleReauthenticate|同 81e59290b ≈4db4ea92d|FIX-08 同路径|
|1160 9a65820a1|cmd/sing-box/cmd_run_userns_linux.go|M +3/−0|runInUserNamespaceIfNeeded|同  ≈474f5c2f3|同路径|
|1160 9a65820a1|common/badtls/raw_conn.go|M +1/−1|HandlePostHandshakeMessage,WriteRecordLocked|同  ≈169c60e4a|同路径|
|1160 9a65820a1|common/badtls/registry.go|M +2/−2|stdTLSHandlePostHandshakeMessage,stdWriteRecordLocked|同  ≈169c60e4a|同路径|
|1160 9a65820a1|common/badtls/registry_utls.go|M +1/−1|utlsHandlePostHandshakeMessage,utlsWriteRecordLocked|同  ≈169c60e4a|LXPORT-04 同路径|
|1160 9a65820a1|common/certificate/store.go|M +14/−9|NewStore|同  ≈474f5c2f3|同路径|
|1160 9a65820a1|common/dialer/default.go|M +17/−29|NewDefault,DialContext,isLinkScoped,DialParallelNetwork,ListenPacket…|改 36e3f16fb|同路径|
|1160 9a65820a1|common/dialer/default_parallel_interface.go|M +6/−6|dialParallelInterface,dialParallelInterfaceFastFallback,ListenPacket,serialInterfaceControl|改 1561c2b10 ≈7be691602|同路径|
|1160 9a65820a1|common/dialer/dialer.go|M +2/−2|domainResolveQueryOptions|改 38cab3be5 ≈7be691602|同路径|
|1160 9a65820a1|common/dialer/resolve.go|M +6/−9|Upstream,DialContext,DialParallelNetwork,ListenSerialNetworkPacket|同  ≈7be691602|同路径|
|1160 9a65820a1|common/httpclient/http3_transport.go|M +1/−1|newHTTP3RoundTripper|改 a392041f7 ≈98b1d2a8f|ARCH-06 同路径|
|1160 9a65820a1|common/ktls/ktls_linux.go|M +2/−2|readKernelRecord,writeKernelRecord|同  ≈169c60e4a|同路径|
|1160 9a65820a1|common/ktls/ktls_write.go|M +1/−1|Write,writeRecordLocked|同  ≈169c60e4a|同路径|
|1160 9a65820a1|common/listener/listener_udp.go|M +20/−1|ListenUDP,loopUDPIn,loopUDPInBatch|同 e6800b7c8|同路径|
|1160 9a65820a1|common/sniff/quic.go|M +17/−13|QUICClientHello|改 731fba609 ≈474f5c2f3|同路径|
|1160 9a65820a1|common/sniff/tls.go|M +1/−1|TLSClientHello|改 731fba609 ≈474f5c2f3|同路径|
|1160 9a65820a1|common/tls/client.go|M +7/−2|dialContext|改 977ca22da ≈7be691602|LXPORT-04 同路径|
|1160 9a65820a1|common/tls/ech_quic.go|M +9/−8|fetchSTDConfig,Dial,DialEarly,CreateTransport,CreatePacketTransport|同 98b1d2a8f ≈65a820c80|LXPORT-04 common/tls/utls_client.go|
|1160 9a65820a1|common/tls/reality_client.go|M +19/−10|newRealityClient,ClientHandshake,realityHelloCarriesHybridShare,realityClientFallback|改 94be29729 ≈7be691602|LXPORT-04 同路径|
|1160 9a65820a1|common/tls/reality_server.go|M +8/−1|NewRealityServer|同 74dfc6182|LXPORT-04 同路径|
|1160 9a65820a1|common/tls/std_server.go|M +30/−4|SetHandshakeTimeout,startWatcher,NewSTDServer|改 74dfc6182|LXPORT-04 同路径|
|1160 9a65820a1|common/tls/utls_client.go|M +20/−8|HandshakeContext|改 36e3f16fb ≈7be691602|LXPORT-04 同路径|
|1160 9a65820a1|common/tlsfragment/conn.go|M +130/−84|NewConn,writeClientHello,ReaderReplaceable|改 5a39cd6ce|LXPORT-04 同路径|
|1160 9a65820a1|common/tlsfragment/index.go|M +14/−1|IndexTLSServerName,indexTLSServerNameFromExtensions,isDummyChangeCipherSpec|同  ≈474f5c2f3|LXPORT-04 同路径|
|1160 9a65820a1|constant/network.go|M +1/−4||同 e6800b7c8|同路径|
|1160 9a65820a1|daemon/client.go|M +1/−0|NewRemoteClient|同  ≈474f5c2f3|MEM-07 同路径|
|1160 9a65820a1|daemon/instance.go|M +4/−0|registerPowerReport,Context|改 f47828596 ≈20f43baec|MEM-07 同路径|
|1160 9a65820a1|daemon/started_service.go|M +58/−1|TailscaleLogout,TailscaleReauthenticate,Instance,WaitStartedInstance|改 1607b7c69|MEM-07 同路径|
|1160 9a65820a1|daemon/started_service.pb.go|M +701/−651|GetEndpointTag,Reset,String,ProtoMessage,ProtoReflect…|改 81e59290b|MEM-07 同路径|
|1160 9a65820a1|daemon/started_service_grpc.pb.go|M +39/−0|TailscaleLogout,TailscaleReauthenticate,_StartedService_TailscaleLogout_Handler,_StartedService_TailscaleReauthenticate_Handler|改 81e59290b|MEM-07 同路径|
|1160 9a65820a1|dns/router.go|M +6/−0|Exchange,ExchangeAsync|改 731fba609 ≈169c60e4a|JJB-ARCH-05 同路径|
|1160 9a65820a1|dns/transport/conn_pool.go|M +72/−32|newConnPoolState,Release,releaseSlot,retireShared,removeConn…|同 |FIX-04 同路径|
|1160 9a65820a1|dns/transport/dhcp/dhcp.go|M +132/−24|Start,Reset,close,lifecycleContext,ExchangeAsync…|同 662c4f7b9 ≈5ab7863ae|FIX-04 同路径|
|1160 9a65820a1|dns/transport/fakeip/memory.go|M +50/−9|FakeIPSaveMetadata,FakeIPStore,FakeIPStoreAsync|同 936a7bcd2 ≈feb96698f|FIX-04 同路径|
|1160 9a65820a1|dns/transport/fakeip/store.go|M +86/−16|NewStore,Close,Create,createNew,Reset|同 9ef262e76 ≈feb96698f|FIX-04 同路径|
|1160 9a65820a1|dns/transport/multiplexer.go|M +155/−11|monotonicNow,refreshDeadline,updateKeepalive,isAlive,newQueryMultiplexer…|改 dde6227f1|FIX-04 同路径|
|1160 9a65820a1|dns/transport/quic/http3.go|M +1/−1|newTransport|改 a392041f7 ≈65a820c80|FIX-04 同路径|
|1160 9a65820a1|dns/transport/quic/quic.go|M +1/−0|Exchange|同 36e3f16fb ≈65a820c80|FIX-04 同路径|
|1160 9a65820a1|dns/transport/tcp.go|M +70/−13|NewTCPRaw,setConnDeadline,readMessage,ReadMessage,writeMessage…|改 d649db13f|FIX-04 同路径|
|1160 9a65820a1|dns/transport/tls.go|M +1/−6|NewTLSRaw|同 |FIX-04 同路径|
|1160 9a65820a1|experimental/boxdd/insecure_mode_supported.go|M +33/−0|OpenFile,OpenRoot|改 835a7d843 ≈474f5c2f3|同路径|
|1160 9a65820a1|experimental/cachefile/cache.go|M +32/−14|New,start,resetDB|同 36e3f16fb ≈feb96698f|JJB-ARCH-07 同路径|
|1160 9a65820a1|experimental/cachefile/dns_cache.go|M +5/−1|queueDNSCache|同 9ef262e76 ≈feb96698f|JJB-ARCH-07 同路径|
|1160 9a65820a1|experimental/cachefile/fakeip.go|M +179/−117|loadFakeIP,FakeIPMetadata,queueFakeIPMetadata,putFakeIPMetadata,deleteFakeIPRange…|同 9ef262e76|JJB-ARCH-07 同路径|
|1160 9a65820a1|experimental/cachefile/pending.go|M +32/−42|loopFlush,flush,writePending|改 9ef262e76|JJB-ARCH-07 同路径|
|1160 9a65820a1|experimental/clashapi/server_resources.go|M +7/−7|downloadZIP,zipIsInSingleDirectory|同  ≈474f5c2f3|同路径|
|1160 9a65820a1|experimental/deprecated/constants.go|M +9/−0||改 e6800b7c8 ≈28b84435e|同路径|
|1160 9a65820a1|experimental/libbox/command_client.go|M +12/−0|TailscaleLogout,TailscaleReauthenticate|改 81e59290b ≈4db4ea92d|MEM-07 同路径|
|1160 9a65820a1|experimental/libbox/command_client_remote.go|M +1/−0|newRemoteConnection|改 5edb6a7b8 ≈474f5c2f3|MEM-07 同路径|
|1160 9a65820a1|experimental/libbox/command_server.go|M +92/−0|UpdateWIFIState,NewHTTPClient,dialContext,closeWithError,wrapError…|改 f47828596 ≈20f43baec|MEM-07 同路径|
|1160 9a65820a1|experimental/libbox/config.go|M +5/−0|parseConfig,ParseConfig|改 62d6fd375 ≈20f43baec|MEM-07 同路径|
|1160 9a65820a1|experimental/libbox/http.go|M +4/−0|PinnedSHA256|改 f084c7b87 ≈20f43baec|MEM-07 同路径|
|1160 9a65820a1|experimental/libbox/internal/oomprofile/oomprofile.go|M +4/−14|InUseBytes,InUseObjects,inUseObjects,writeHeapProto|同  ≈169c60e4a|MEM-07 同路径|
|1160 9a65820a1|experimental/libbox/internal/oomprofile/record_go126.go|A +17/−0|allocBytes,inUseBytes|同  ≈169c60e4a|MEM-07 experimental/libbox/command_server.go|
|1160 9a65820a1|experimental/libbox/internal/oomprofile/record_go127.go|A +17/−0|allocBytes,inUseBytes|同  ≈169c60e4a|MEM-07 experimental/libbox/command_server.go|
|1160 9a65820a1|experimental/libbox/platform.go|M +1/−1|JudgeFlowFileDescriptor|改 62d6fd375 ≈ff432d51f|MEM-07 同路径|
|1160 9a65820a1|experimental/libbox/redirect.go|M +0/−3|encodeAutoRedirectOptions,decodeAutoRedirectOptions|同 dbf234751 ≈0c6b29bb9|MEM-07 同路径|
|1160 9a65820a1|experimental/libbox/redirect_linux.go|M +350/−19|CreateAutoRedirect,Close,UpdateRouteAddressSet,JudgeFlowFileDescriptor,RedirectListenerFileDescriptor…|改 dbf234751|MEM-07 同路径|
|1160 9a65820a1|experimental/libbox/redirect_stub.go|M +9/−1|CreateAutoRedirect|同 dbf234751 ≈ff432d51f|MEM-07 同路径|
|1160 9a65820a1|experimental/libbox/service.go|M +0/−70|UsePlatformAutoRedirect,CreateAutoRedirect,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor,JudgeFlow…|改 62d6fd375 ≈ff432d51f|MEM-07 同路径|
|1160 9a65820a1|experimental/libbox/tun.go|M +1/−1|GetInet6Address|改 f084c7b87 ≈7be691602|MEM-07 同路径|
|1160 9a65820a1|option/rule.go|M +8/−8|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext,unmarshalDefaultRuleContext,unmarshalLogicalRuleContext|改 b68a76f7d|同路径|
|1160 9a65820a1|option/rule_action.go|M +42/−18|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext,DescribeSchema|改 d165e8afa|同路径|
|1160 9a65820a1|option/rule_nested.go|M +2/−2|hasAnyJSONKey|改 36e3f16fb ≈28b84435e|同路径|
|1160 9a65820a1|option/tun.go|M +1/−1||改 dbf234751|同路径|
|1160 9a65820a1|protocol/direct/outbound.go|M +6/−10|NewOutbound,DialParallel,DialParallelNetwork,ListenSerialNetworkPacket|改 0f2f77278|同路径|
|1160 9a65820a1|protocol/dns/outbound.go|M +21/−2|ListenPacket,NewConnection|同  ≈7be691602|JJB-ARCH-05 同路径|
|1160 9a65820a1|protocol/group/selector.go|M +5/−3|NewSelector|改 38cab3be5 ≈169c60e4a|JJB-ARCH-03 同路径|
|1160 9a65820a1|protocol/group/urltest.go|M +5/−3|NewURLTest|改 1990d2142 ≈169c60e4a|JJB-ARCH-03 同路径|
|1160 9a65820a1|protocol/naive/quic/inbound_init.go|M +1/−1|init|同 98b1d2a8f ≈65a820c80|同路径|
|1160 9a65820a1|protocol/openconnect/client.go|M +27/−5|NewEndpoint,buildClientOptions,Start|改 ce4f96db8|同路径|
|1160 9a65820a1|protocol/redirect/tproxy.go|M +76/−0|WritePacket,CreatePacketBatchWriter,WritePacketBatch,cachedConnLocked,cachedConn…|同  ≈474f5c2f3|同路径|
|1160 9a65820a1|protocol/socks/outbound.go|M +1/−3|NewOutbound|改 d5b7200f0 ≈7be691602|同路径|
|1160 9a65820a1|protocol/tailscale/endpoint.go|M +30/−20|watchState,Logout,Reauthenticate|改 a5ab1a9b4 ≈4db4ea92d|FIX-08 同路径|
|1160 9a65820a1|protocol/tailscale/taildrop.go|M +76/−30|newTaildropManager,readDirectory,start,deleteExpired,putFile…|改 7403bad4c ≈474f5c2f3|FIX-08 同路径|
|1160 9a65820a1|protocol/tun/file_descriptor_linux.go|A +31/−0|openFileDescriptorTUN|离 a14fccf20 ≈e9ebe3f98|ARCH-02 同路径|
|1160 9a65820a1|protocol/tun/file_descriptor_other.go|A +12/−0|openFileDescriptorTUN|离 a14fccf20 ≈e9ebe3f98|ARCH-02 同路径|
|1160 9a65820a1|protocol/tun/inbound.go|M +66/−84|NewInbound,Start,storeRouteAddressSet,updateRouteAddressSet,judgeFlowLx…|改 62d6fd375|ARCH-02 同路径|
|1160 9a65820a1|protocol/tun/redirect_platform_linux.go|M +8/−1|Start|改 dbf234751 ≈52613a075|ARCH-02 同路径|
|1160 9a65820a1|route/conn.go|M +11/−56|NewConnection,NewPacketConnection,finishConnectionCopy,kickWriteHandshake,close…|改 e6800b7c8|MEM-05 同路径|
|1160 9a65820a1|route/network.go|M +50/−7|Start,UpdateInterfaces,notifyInterfaceUpdate,notifyBindInterfaceUpdate|改 e6800b7c8|JJB-ARCH-03 同路径|
|1160 9a65820a1|route/route.go|M +12/−18|PreMatch,actionSniff|改 902c3ddfd|JJB-ARCH-03 同路径|
|1160 9a65820a1|route/router.go|M +1/−1|Start|改 234bc5a4f ≈474f5c2f3|JJB-ARCH-03 同路径|
|1160 9a65820a1|route/rule/rule_action.go|M +0/−16|newRuleActionRouteOptions,NewRuleAction,Descriptions|改 cb73a0553|JJB-ARCH-03 同路径|
|1160 9a65820a1|route/rule/rule_set_local.go|M +16/−26|NewLocalRuleSet,String,reloadFile,updateOnce,UnregisterCallback|同 24d668ffe ≈474f5c2f3|JJB-ARCH-03 同路径|
|1160 9a65820a1|route/rule/rule_set_updater.go|M +67/−14|NewRuleSetUpdater,startWatcher|同  ≈474f5c2f3|JJB-ARCH-03 同路径|
|1160 9a65820a1|transport/http/client_h2.go|M +2/−3|connectHTTP2,isExtendedConnectNotSupported|改 a392041f7|FIX-06 同路径|
|1160 9a65820a1|transport/http/client_h2_wrap.go|M +7/−7|reserveNewRequest,roundTrip,transportFromH1Transport|离 52822cc2e ≈acfbc91cf|FIX-06 同路径|
|1160 9a65820a1|transport/http/client_h3.go|M +1/−6|dialConn,openRequestStream,openStream|改 821ba641e|FIX-06 同路径|
|1160 9a65820a1|transport/http/handshake_lx.go|A +25/−0|handshakeContextLx|改 821ba641e|FIX-06 transport/http/client.go|
|1160 9a65820a1|transport/http/server_h3.go|M +1/−1|init|改 0b2ee2b4f ≈65a820c80|FIX-06 同路径|
|1160 9a65820a1|transport/http/tunnel_client.go|M +1/−2|openTunnelHTTP1AndClose|改 0b2ee2b4f|FIX-06 同路径|
|1160 9a65820a1|transport/v2raygrpc/client.go|M +1/−0|NewClient|改 2f30a5213 ≈7be691602|同路径|
|1160 9a65820a1|〔略〕|M +14/−10|Info,ClientHandshake|同  ≈7be691602|同路径|
|1160 9a65820a1|transport/v2rayquic/client.go|M +1/−1|offerNew|同 98b1d2a8f ≈65a820c80|同路径|
|1160 9a65820a1|transport/v2rayquic/server.go|M +1/−1|Serve|同 98b1d2a8f ≈65a820c80|同路径|
|1161 c9fb84d56|common/srs/inspect_domain_lx.go|M +1/−0||同 |未定位|
|1161 c9fb84d56|common/srs/inspect_lx.go|M +40/−15|defaultRule,lxWalkIPSet,setPrefixList|同 |未定位|
|1161 c9fb84d56|protocol/tailscale/start_failure_lx.go|M +1/−1||改 0ae2b66ea|FIX-08 protocol/tailscale/endpoint.go|
|1161 c9fb84d56|transport/trusttunnel/client_quic.go|M +1/−1|connectQUICOnce|改 726a9bc64|FIX-03 同路径|
|1161 c9fb84d56|transport/trusttunnel/service_quic.go|M +1/−1|ServeQUIC|改 639b54ffb|FIX-03 同路径|
|1208 226baaa7b|cmd/internal/lx_docs_check/main.go|A +335/−0|main,report,specFiles,read,exists…|同 5a5aa3dc4 ≈5a5aa3dc4|未定位|
|1209 5a5aa3dc4|cmd/internal/lx_docs_check/main.go|A +335/−0|main,report,specFiles,read,exists…|同  ≈226baaa7b|未定位|
|1214 a5ab1a9b4|protocol/masque/device_lx.go|M +0/−17|Write,DialContext|离 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|1214 a5ab1a9b4|protocol/tailscale/connect_deadline_lx.go|A +20/−0|connectContextLx|离 b7cc4b827|FIX-08 protocol/tailscale/endpoint.go|
|1214 a5ab1a9b4|protocol/tailscale/endpoint.go|M +2/−2|DialContext|改 13aede483|FIX-08 同路径|
|1214 a5ab1a9b4|protocol/tailscale/tailcat_outbound.go|M +2/−0|DialContext|改 4b95aeefe|FIX-08 同路径|
|1214 a5ab1a9b4|transport/device/connect_deadline_lx.go|A +55/−0|ConnectContextLx|同 |未定位|
|1214 a5ab1a9b4|transport/device/stack.go|M +2/−0|DialContext|改 0b2ee2b4f|同路径|
|1214 a5ab1a9b4|transport/wireguard/connect_deadline_lx.go|M +5/−40|ConnectContextLx|离 b7cc4b827|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1218 13aede483|protocol/tailscale/close_netstack_lx.go|A +54/−0|closeServerLx,closeNetstackQueueLx|离 f0902dd63|FIX-08 protocol/tailscale/endpoint.go|
|1218 13aede483|protocol/tailscale/endpoint.go|M +1/−1|postStart|改 2631120a5|FIX-08 同路径|
|1220 2631120a5|protocol/tailscale/endpoint.go|M +1/−1|postStart|改 5c3fb11c9|FIX-08 同路径|
|1220 2631120a5|protocol/tailscale/inbound_udp_timeout_lx.go|A +35/−0|newInboundPacketConnectionLx|离 5c3fb11c9|FIX-08 protocol/tailscale/endpoint.go|
|1225 5c3fb11c9|protocol/tailscale/endpoint.go|M +3/−0|NewEndpoint,NewConnectionEx|改 7403bad4c|FIX-08 同路径|
|1225 5c3fb11c9|protocol/tailscale/inbound_udp_timeout_lx.go|A +46/−0|udpTimeoutLx,withUDPTimeoutLx|离 d5b7200f0|FIX-08 protocol/tailscale/endpoint.go|
|1231 9f0a5d63d|transport/wireguard/endpoint.go|M +2/−0|updateNetworkPause|离 eff271839|ARCH-01/FIX-01 同路径|
|1232 eff271839|transport/wireguard/endpoint.go|M +1/−1|updateNetworkPause|离 b49855c8c|ARCH-01/FIX-01 同路径|
|1232 eff271839|transport/wireguard/endpoint_quiesce_lx.go|M +11/−0|QuiesceForShutdown,quiescedLx|离 b49855c8c|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1235 9d6a6aef8|protocol/tailscale/tailcat_inbound.go|M +1/−0|NewConnectionEx|改 4b95aeefe|FIX-08 同路径|
|1235 9d6a6aef8|protocol/tailscale/tailcat_inbound_udp_timeout_lx.go|A +34/−0|withTailcatUDPTimeoutLx|离 b7cc4b827|FIX-08 protocol/tailscale/endpoint.go|
|1237 b49855c8c|transport/wireguard/endpoint.go|M +6/−0|applyPauseEvent|离 bf1757efc|ARCH-01/FIX-01 同路径|
|1237 b49855c8c|transport/wireguard/endpoint_quiesce_lx.go|M +6/−0|Store|离 5c1778b0a|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1240 5d062185b|cmd/sing-box/cmd_lxd_lx.go|M +39/−6|lxdMain,absDaemonPaths,enterStateDir,lxdServiceBody|改 b346e68c4 ≈b346e68c4|未定位|
|1240 5d062185b|lxd/daemon.go|M +2/−1|Run|改 b346e68c4 ≈b346e68c4|未定位|
|1243 b346e68c4|cmd/sing-box/cmd_lxd_lx.go|M +39/−6|lxdMain,absDaemonPaths,enterStateDir,lxdServiceBody|改 ac5d3d3ee ≈5d062185b|未定位|
|1243 b346e68c4|lxd/daemon.go|M +2/−1|Run|改 ac5d3d3ee ≈5d062185b|未定位|
|1251 f0902dd63|protocol/tailscale/close_netstack_lx.go|M +6/−2||离 d5b7200f0|FIX-08 protocol/tailscale/endpoint.go|
|1257 ac5d3d3ee|cmd/sing-box/cmd_lxd_lx.go|M +51/−20|lxdMain,absDaemonPaths,enterStateDir,enterCoreDir,lxdServiceBody…|改 ea89e5ba4 ≈24ca2e998|未定位|
|1257 ac5d3d3ee|lxd/admin.go|M +7/−3|handleConfig,handleInfo|改 ea89e5ba4 ≈ea89e5ba4|未定位|
|1257 ac5d3d3ee|lxd/apply.go|M +40/−0|setActive,writeConvertedConfig,setFatal,stopFrom|改 e2acb7896|未定位|
|1257 ac5d3d3ee|lxd/corelog.go|A +153/−0|newCoreLogRotator,follow,run,checkOnce,coreLogPath…|改 ea89e5ba4 ≈24ca2e998|未定位|
|1257 ac5d3d3ee|lxd/daemon.go|M +45/−8|Run|改 e2acb7896|未定位|
|1257 ac5d3d3ee|lxd/daemonconfig.go|M +433/−54|Converted,StateGCEnabled,UnmarshalJSON,MarshalJSON,nonZero…|改 e2acb7896|未定位|
|1257 ac5d3d3ee|lxd/dirs.go|A +255/−0|DefaultTaildropDir,resolveDaemonDir,PrepareDaemonDirs,checkDaemonDirs,mkdirPrivate…|改 e2acb7896|未定位|
|1257 ac5d3d3ee|lxd/dirs_other.go|A +15/−0|fileOwner,daemonUID|同 ea89e5ba4 ≈24ca2e998|未定位|
|1257 ac5d3d3ee|lxd/dirs_unix.go|A +22/−0|fileOwner,daemonUID|同 ea89e5ba4 ≈24ca2e998|未定位|
|1257 ac5d3d3ee|lxd/logrotate.go|M +27/−15|openAndRedirect,copyAndTruncate,rotateByCopy,shiftBackups|改 ea89e5ba4 ≈24ca2e998|未定位|
|1257 ac5d3d3ee|lxd/store.go|M +7/−1|writeAtomic|同 ea89e5ba4 ≈24ca2e998|未定位|
|1257 ac5d3d3ee|lxd/tailscale_gc.go|M +64/−8|newTailscaleGC,now,tailscaleStateInUse,openTailscaleStateZone,tailscaleGCPass…|改 ea89e5ba4 ≈24ca2e998|FIX-08 protocol/tailscale/endpoint.go|
|1257 ac5d3d3ee|lxd/tailscale_path.go|M +84/−39|tailscaleNodeName,tailscaleCoreConfig,tailscalePaths,tailscaleNodesOf,blankJSONComments|改 e2acb7896|FIX-08 protocol/tailscale/endpoint.go|
|1257 ac5d3d3ee|lxd/tailscale_state.go|M +9/−7|removeTailscaleState,tailscaleStateNodes|改 ea89e5ba4 ≈24ca2e998|FIX-08 protocol/tailscale/endpoint.go|
|1257 ac5d3d3ee|lxd/tailscale_taildrop.go|M +60/−25|DeleteTaildropFile,tailscaleTaildropInboxes,tailscaleTaildropPass,taildropRelative|改 ea89e5ba4 ≈24ca2e998|FIX-08 protocol/tailscale/endpoint.go|
|1260 e2acb7896|lxd/apply.go|M +2/−1|Apply|改 eb03b47ee|未定位|
|1260 e2acb7896|lxd/daemon.go|M +1/−1|bootstrap|改 eb03b47ee|未定位|
|1260 e2acb7896|lxd/daemonconfig.go|M +5/−4|MarshalJSON|改 ea89e5ba4|未定位|
|1260 e2acb7896|lxd/dirs.go|M +3/−0|PrepareDaemonDirs|改 ea89e5ba4|未定位|
|1260 e2acb7896|lxd/tailscale_path.go|M +32/−0|coreContent,startContent,prepareNodeDirs|改 ea89e5ba4|FIX-08 protocol/tailscale/endpoint.go|
|1262 eb03b47ee|lxd/apply.go|M +26/−0|setActive,writeConvertedConfigLater|改 ea89e5ba4|未定位|
|1262 eb03b47ee|lxd/daemon.go|M +1/−0|Run|改 ea89e5ba4|未定位|
|1262 eb03b47ee|lxd/update.go|M +11/−0|runUpdate|改 ea89e5ba4 ≈24ca2e998|未定位|
|1262 eb03b47ee|lxd/update_config.go|A +51/−0|saveDaemonConfigForUpdate|同 ea89e5ba4 ≈24ca2e998|未定位|
|1262 eb03b47ee|lxd/update_lowspace.go|M +12/−0|finishLowSpaceUpdate|改 ea89e5ba4 ≈24ca2e998|未定位|
|1265 ea89e5ba4|cmd/sing-box/cmd_lxd_lx.go|M +51/−20|lxdMain,absDaemonPaths,enterStateDir,enterCoreDir,lxdServiceBody…|改 24ca2e998 ≈24ca2e998|未定位|
|1265 ea89e5ba4|lxd/admin.go|M +7/−3|handleConfig,handleInfo|改 6f3a8743d ≈ac5d3d3ee|未定位|
|1265 ea89e5ba4|lxd/apply.go|M +68/−1|setActive,writeConvertedConfigLater,writeConvertedConfig,setFatal,Apply…|改 6f3a8743d|未定位|
|1265 ea89e5ba4|lxd/corelog.go|A +153/−0|newCoreLogRotator,follow,run,checkOnce,coreLogPath…|改 24ca2e998 ≈24ca2e998|未定位|
|1265 ea89e5ba4|lxd/daemon.go|M +47/−9|Run,bootstrap|改 6f3a8743d|未定位|
|1265 ea89e5ba4|lxd/daemonconfig.go|M +434/−54|Converted,StateGCEnabled,UnmarshalJSON,MarshalJSON,nonZero…|改 24ca2e998 ≈24ca2e998|未定位|
|1265 ea89e5ba4|lxd/dirs.go|A +258/−0|DefaultTaildropDir,resolveDaemonDir,PrepareDaemonDirs,checkDaemonDirs,mkdirPrivate…|改 24ca2e998 ≈24ca2e998|未定位|
|1265 ea89e5ba4|lxd/dirs_other.go|A +15/−0|fileOwner,daemonUID|同 24ca2e998 ≈24ca2e998|未定位|
|1265 ea89e5ba4|lxd/dirs_unix.go|A +22/−0|fileOwner,daemonUID|同 24ca2e998 ≈24ca2e998|未定位|
|1265 ea89e5ba4|lxd/logrotate.go|M +27/−15|openAndRedirect,copyAndTruncate,rotateByCopy,shiftBackups|改 24ca2e998 ≈24ca2e998|未定位|
|1265 ea89e5ba4|lxd/store.go|M +7/−1|writeAtomic|同 24ca2e998 ≈24ca2e998|未定位|
|1265 ea89e5ba4|lxd/tailscale_gc.go|M +64/−8|newTailscaleGC,now,tailscaleStateInUse,openTailscaleStateZone,tailscaleGCPass…|改 24ca2e998 ≈24ca2e998|FIX-08 protocol/tailscale/endpoint.go|
|1265 ea89e5ba4|lxd/tailscale_path.go|M +116/−39|tailscaleNodeName,tailscaleCoreConfig,tailscalePaths,tailscaleNodesOf,blankJSONComments…|改 24ca2e998 ≈24ca2e998|FIX-08 protocol/tailscale/endpoint.go|
|1265 ea89e5ba4|lxd/tailscale_state.go|M +9/−7|removeTailscaleState,tailscaleStateNodes|改 24ca2e998 ≈24ca2e998|FIX-08 protocol/tailscale/endpoint.go|
|1265 ea89e5ba4|lxd/tailscale_taildrop.go|M +60/−25|DeleteTaildropFile,tailscaleTaildropInboxes,tailscaleTaildropPass,taildropRelative|改 24ca2e998 ≈24ca2e998|FIX-08 protocol/tailscale/endpoint.go|
|1265 ea89e5ba4|lxd/update.go|M +11/−0|runUpdate|改 24ca2e998 ≈24ca2e998|未定位|
|1265 ea89e5ba4|lxd/update_config.go|A +51/−0|saveDaemonConfigForUpdate|同 24ca2e998 ≈24ca2e998|未定位|
|1265 ea89e5ba4|lxd/update_lowspace.go|M +12/−0|finishLowSpaceUpdate|改 24ca2e998 ≈24ca2e998|未定位|
|1277 6f3a8743d|box.go|M +1/−0|start|改 7a8369c7c ≈24ca2e998|JJB-ARCH-00 同路径|
|1277 6f3a8743d|box_close_observer_lx.go|A +43/−0|SetCloseObserver,closeNotObserved,observeCloseLx|同 7a8369c7c ≈24ca2e998|未定位|
|1277 6f3a8743d|common/lxclosewatch/reported.go|A +98/−0|Reported,trackArmed,trackStopped,trackFired,notifyReportedLocked|同 7a8369c7c ≈24ca2e998|未定位|
|1277 6f3a8743d|common/lxclosewatch/watchdog.go|M +5/−0|Start,Stop,fire|同 7a8369c7c ≈24ca2e998|未定位|
|1277 6f3a8743d|lxd/admin.go|M +8/−2|handleStatus|改 7a8369c7c ≈7a8369c7c|未定位|
|1277 6f3a8743d|lxd/apply.go|M +28/−9|Apply,startCore,referencesResource,rollbackAs,Rollback…|改 7a8369c7c ≈7a8369c7c|未定位|
|1277 6f3a8743d|lxd/close_deadline.go|A +333/−0|newCloseDeadline,install,during,begin,labelClose…|改 7a8369c7c ≈24ca2e998|未定位|
|1277 6f3a8743d|lxd/daemon.go|M +14/−3|Run,Unwrap,bootstrap|改 7a8369c7c ≈7a8369c7c|未定位|
|1277 6f3a8743d|lxd/store_close_timeout.go|A +46/−0|coreCloseTimeoutPath,SaveCoreCloseTimeout,LoadCoreCloseTimeout,ClearCoreCloseTimeout|同 7a8369c7c ≈24ca2e998|未定位|
|1278 c4bfec554|lxd/service_linux.go|M +2/−1||改 7a8369c7c ≈24ca2e998|未定位|
|1278 c4bfec554|scripts-lx/openwrt/lxd-openwrt-setup.sh|M +2/−1||改 7a8369c7c ≈24ca2e998|未定位|
|1280 7a8369c7c|box.go|M +1/−0|start|改 24ca2e998 ≈24ca2e998|JJB-ARCH-00 同路径|
|1280 7a8369c7c|box_close_observer_lx.go|A +43/−0|SetCloseObserver,closeNotObserved,observeCloseLx|同 24ca2e998 ≈24ca2e998|未定位|
|1280 7a8369c7c|common/lxclosewatch/reported.go|A +98/−0|Reported,trackArmed,trackStopped,trackFired,notifyReportedLocked|同 24ca2e998 ≈24ca2e998|未定位|
|1280 7a8369c7c|common/lxclosewatch/watchdog.go|M +5/−0|Start,Stop,fire|同 24ca2e998 ≈24ca2e998|未定位|
|1280 7a8369c7c|lxd/admin.go|M +8/−2|handleStatus|改 24ca2e998 ≈6f3a8743d|未定位|
|1280 7a8369c7c|lxd/apply.go|M +28/−9|Apply,startCore,referencesResource,rollbackAs,Rollback…|改 24ca2e998 ≈6f3a8743d|未定位|
|1280 7a8369c7c|lxd/close_deadline.go|A +333/−0|newCloseDeadline,install,during,begin,labelClose…|改 24ca2e998 ≈24ca2e998|未定位|
|1280 7a8369c7c|lxd/daemon.go|M +14/−3|Run,Unwrap,bootstrap|改 24ca2e998 ≈6f3a8743d|未定位|
|1280 7a8369c7c|lxd/service_linux.go|M +2/−1||改 24ca2e998 ≈24ca2e998|未定位|
|1280 7a8369c7c|lxd/store_close_timeout.go|A +46/−0|coreCloseTimeoutPath,SaveCoreCloseTimeout,LoadCoreCloseTimeout,ClearCoreCloseTimeout|同 24ca2e998 ≈24ca2e998|未定位|
|1280 7a8369c7c|scripts-lx/openwrt/lxd-openwrt-setup.sh|M +2/−1||改 24ca2e998 ≈24ca2e998|未定位|
|1295 24ca2e998|box.go|M +1/−0|start|改 89a10bd48 ≈7a8369c7c|JJB-ARCH-00 同路径|
|1295 24ca2e998|box_close_observer_lx.go|A +43/−0|SetCloseObserver,closeNotObserved,observeCloseLx|同  ≈7a8369c7c|未定位|
|1295 24ca2e998|cmd/sing-box/cmd_lxd_lx.go|M +51/−20|lxdMain,absDaemonPaths,enterStateDir,enterCoreDir,lxdServiceBody…|改 4b68e2fc4 ≈ea89e5ba4|未定位|
|1295 24ca2e998|common/lxclosewatch/reported.go|A +98/−0|Reported,trackArmed,trackStopped,trackFired,notifyReportedLocked|同  ≈7a8369c7c|未定位|
|1295 24ca2e998|common/lxclosewatch/watchdog.go|M +5/−0|Start,Stop,fire|同  ≈7a8369c7c|未定位|
|1295 24ca2e998|lxd/admin.go|M +15/−5|handleConfig,handleInfo,handleStatus|改 4b68e2fc4|未定位|
|1295 24ca2e998|lxd/apply.go|M +96/−10|setActive,writeConvertedConfigLater,writeConvertedConfig,setFatal,Apply…|改 0b7fa173f|未定位|
|1295 24ca2e998|lxd/close_deadline.go|A +333/−0|newCloseDeadline,install,during,begin,labelClose…|改 bacf32521 ≈7a8369c7c|未定位|
|1295 24ca2e998|lxd/corelog.go|A +153/−0|newCoreLogRotator,follow,run,checkOnce,coreLogPath…|改 4b68e2fc4 ≈ea89e5ba4|未定位|
|1295 24ca2e998|lxd/daemon.go|M +61/−12|Run,Unwrap,bootstrap|改 0b7fa173f|未定位|
|1295 24ca2e998|lxd/daemonconfig.go|M +434/−54|Converted,StateGCEnabled,UnmarshalJSON,MarshalJSON,nonZero…|改 0b7fa173f ≈ea89e5ba4|未定位|
|1295 24ca2e998|lxd/dirs.go|A +258/−0|DefaultTaildropDir,resolveDaemonDir,PrepareDaemonDirs,checkDaemonDirs,mkdirPrivate…|改 0b7fa173f ≈ea89e5ba4|未定位|
|1295 24ca2e998|lxd/dirs_other.go|A +15/−0|fileOwner,daemonUID|同  ≈ea89e5ba4|未定位|
|1295 24ca2e998|lxd/dirs_unix.go|A +22/−0|fileOwner,daemonUID|同  ≈ea89e5ba4|未定位|
|1295 24ca2e998|lxd/logrotate.go|M +27/−15|openAndRedirect,copyAndTruncate,rotateByCopy,shiftBackups|改 4b68e2fc4 ≈ea89e5ba4|未定位|
|1295 24ca2e998|lxd/service_linux.go|M +2/−1||改 e379e6e79 ≈7a8369c7c|未定位|
|1295 24ca2e998|lxd/store.go|M +7/−1|writeAtomic|同  ≈ea89e5ba4|未定位|
|1295 24ca2e998|lxd/store_close_timeout.go|A +46/−0|coreCloseTimeoutPath,SaveCoreCloseTimeout,LoadCoreCloseTimeout,ClearCoreCloseTimeout|同  ≈7a8369c7c|未定位|
|1295 24ca2e998|lxd/tailscale_gc.go|M +64/−8|newTailscaleGC,now,tailscaleStateInUse,openTailscaleStateZone,tailscaleGCPass…|改 0b7fa173f ≈ea89e5ba4|FIX-08 protocol/tailscale/endpoint.go|
|1295 24ca2e998|lxd/tailscale_path.go|M +116/−39|tailscaleNodeName,tailscaleCoreConfig,tailscalePaths,tailscaleNodesOf,blankJSONComments…|改 0b7fa173f ≈ea89e5ba4|FIX-08 protocol/tailscale/endpoint.go|
|1295 24ca2e998|lxd/tailscale_state.go|M +9/−7|removeTailscaleState,tailscaleStateNodes|改 4b68e2fc4 ≈ea89e5ba4|FIX-08 protocol/tailscale/endpoint.go|
|1295 24ca2e998|lxd/tailscale_taildrop.go|M +60/−25|DeleteTaildropFile,tailscaleTaildropInboxes,tailscaleTaildropPass,taildropRelative|改 0b7fa173f ≈ea89e5ba4|FIX-08 protocol/tailscale/endpoint.go|
|1295 24ca2e998|lxd/update.go|M +11/−0|runUpdate|改 9486f96af ≈ea89e5ba4|未定位|
|1295 24ca2e998|lxd/update_config.go|A +51/−0|saveDaemonConfigForUpdate|同  ≈ea89e5ba4|未定位|
|1295 24ca2e998|lxd/update_lowspace.go|M +12/−0|finishLowSpaceUpdate|改 9486f96af ≈ea89e5ba4|未定位|
|1295 24ca2e998|scripts-lx/openwrt/lxd-openwrt-setup.sh|M +2/−1||改 e379e6e79 ≈7a8369c7c|未定位|
|1303 bf1757efc|protocol/wireguard/endpoint.go|M +1/−1|SuspendIfIdle|改 f350f3a0f|ARCH-01/FIX-01 同路径|
|1303 bf1757efc|transport/wireguard/device_stack.go|M +2/−1|DialContext|离 1b03f465c|ARCH-01/FIX-01 同路径|
|1303 bf1757efc|transport/wireguard/device_stack_flows_lx.go|A +57/−0|track,CurrentEstablished,Close,Upstream|离 1b03f465c|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1303 bf1757efc|transport/wireguard/endpoint.go|M +4/−4|Resume|离 ce4f96db8|ARCH-01/FIX-01 同路径|
|1304 f4d1405f1|transport/wireguard/port_merge_lx.go|M +4/−3||离 b7cc4b827|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1305 821ba641e|transport/http/client_h3.go|M +2/−0|openStream|改 8cf1a3809|FIX-06 同路径|
|1305 821ba641e|transport/http/handshake_lx.go|M +6/−5|itself,one|改 8cf1a3809|FIX-06 transport/http/client.go|
|1307 7a11c20dd|protocol/group/urltest_rr_errors_lx.go|M +15/−12|New,String,line,ENONET,ECONNRESET…|改 1946f8caf|JJB-ARCH-03 protocol/group/selector.go|
|1308 1b03f465c|transport/wireguard/device_stack.go|M +4/−1|newStackDevice|离 383b046cb|ARCH-01/FIX-01 同路径|
|1308 1b03f465c|transport/wireguard/device_stack_flows_lx.go|M +37/−5|Upstream,wrapHandler,NewConnectionEx|离 b7cc4b827|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1309 8cf1a3809|transport/http/client_h3.go|M +2/−2|openStream|改 a392041f7|FIX-06 同路径|
|1309 8cf1a3809|transport/http/handshake_lx.go|M +15/−2|handshakeContextLx,handshakeContextH3Lx|改 da1fd5502|FIX-06 transport/http/client.go|
|1310 1946f8caf|protocol/group/urltest_rr_errors_lx.go|M +1/−1|rrActiveRefusal|同 |JJB-ARCH-03 protocol/group/selector.go|
|1311 7403bad4c|common/lxtaildrop/lxtaildrop.go|A +12/−0|receiver,daemon|同 a1b70b8fc ≈a1b70b8fc|未定位|
|1311 7403bad4c|protocol/tailscale/endpoint.go|M +5/−1|startStage|改 a1b70b8fc ≈a1b70b8fc|FIX-08 同路径|
|1311 7403bad4c|protocol/tailscale/taildrop.go|M +37/−0|newTaildropManager,readDirectory,putFile,partialFileNames,openFile|改 a1b70b8fc ≈a1b70b8fc|FIX-08 同路径|
|1312 6d9b72470|lxd/trustdir.go|A +391/−0|accepts,rootTrustRule,daemonTrustRule,Error,advice…|改 a5fa73084|未定位|
|1312 6d9b72470|lxd/trustdir_darwin.go|A +19/−0|fileSystemName|同 a1b70b8fc ≈a1b70b8fc|未定位|
|1312 6d9b72470|lxd/trustdir_linux.go|A +25/−0|fileSystemName|同 a1b70b8fc ≈a1b70b8fc|未定位|
|1312 6d9b72470|lxd/trustdir_otherunix.go|A +7/−0|fileSystemName|同 a1b70b8fc ≈a1b70b8fc|未定位|
|1312 6d9b72470|lxd/trustdir_unix.go|A +46/−0|trustLstat,trustStatOf,openDirectoryNoFollow,trustOwnersExist|改 4b68e2fc4|未定位|
|1312 6d9b72470|lxd/trustdir_windows.go|A +33/−0|trustLstat,trustStatOf,openDirectoryNoFollow,trustOwnersExist,fileSystemName|改 4b68e2fc4|未定位|
|1313 a5fa73084|lxd/trustdir.go|M +8/−2|walk|改 a3fd9fbc1|未定位|
|1314 0b7fa173f|lxd/apply.go|M +8/−1|Apply|改 4b68e2fc4|未定位|
|1314 0b7fa173f|lxd/daemon.go|M +9/−0|Run|改 4b68e2fc4|未定位|
|1314 0b7fa173f|lxd/daemonconfig.go|M +6/−1|UnmarshalJSON,MarshalJSON|改 a1b70b8fc ≈a1b70b8fc|未定位|
|1314 0b7fa173f|lxd/dirs.go|M +14/−20|PrepareDaemonDirs|改 4b68e2fc4|未定位|
|1314 0b7fa173f|lxd/rename_noreplace_darwin.go|A +10/−0|renameNoReplace|同 a1b70b8fc ≈a1b70b8fc|未定位|
|1314 0b7fa173f|lxd/rename_noreplace_linux.go|A +10/−0|renameNoReplace|同 a1b70b8fc ≈a1b70b8fc|未定位|
|1314 0b7fa173f|lxd/rename_noreplace_other.go|A +11/−0|renameNoReplace|同 a1b70b8fc ≈a1b70b8fc|未定位|
|1314 0b7fa173f|lxd/taildrop_dirs.go|A +318/−0|allOff,rootShaped,prepareTaildropRoot,taildropDirOverlap,resolveLinks…|改 e9cf66574|未定位|
|1314 0b7fa173f|lxd/taildrop_owner.go|A +184/−0|resolveTaildropOwner,lookupTaildropOwner,primaryTaildropGroup,parseID,lookupGroupID…|改 a1b70b8fc ≈a1b70b8fc|未定位|
|1314 0b7fa173f|lxd/taildrop_pass.go|A +63/−0|installTaildropOwner,taildropStartPass|同 a1b70b8fc ≈a1b70b8fc|未定位|
|1314 0b7fa173f|lxd/taildrop_pass_other.go|A +6/−0|shapeTaildropFolder|同 a1b70b8fc ≈a1b70b8fc|未定位|
|1314 0b7fa173f|lxd/taildrop_pass_unix.go|A +100/−0|shapeTaildropFolder,shapeTaildropFile|同 a1b70b8fc ≈a1b70b8fc|未定位|
|1314 0b7fa173f|lxd/tailscale_gc.go|M +3/−1|tailscaleGCPass|改 4b68e2fc4|FIX-08 protocol/tailscale/endpoint.go|
|1314 0b7fa173f|lxd/tailscale_path.go|M +180/−29|Error,tailscaleCoreConfig,rejectTaildropDirectory,set,setTrue…|改 4b68e2fc4|FIX-08 protocol/tailscale/endpoint.go|
|1314 0b7fa173f|lxd/tailscale_taildrop.go|M +8/−0|taildropRelative,tailscaleTaildropPass|改 e379e6e79|FIX-08 protocol/tailscale/endpoint.go|
|1317 4b68e2fc4|cmd/sing-box/cmd_lxd_lx.go|M +4/−4|absDaemonPaths,enterCoreDir|改 e379e6e79|未定位|
|1317 4b68e2fc4|lxd/admin.go|M +22/−7|adminHandler,handleApply,outcomeStatus,handleStart,handleRollback…|改 a1b70b8fc ≈a1b70b8fc|未定位|
|1317 4b68e2fc4|lxd/apply.go|M +18/−4|Apply,rollbackAs|改 a1b70b8fc|未定位|
|1317 4b68e2fc4|lxd/corelog.go|M +22/−26|follow,checkOnce,coreLogPath,coreLogOutput|改 a1b70b8fc ≈a1b70b8fc|未定位|
|1317 4b68e2fc4|lxd/corelog_trust.go|A +160/−0|findCoreLog,parseCoreLog,file,expandLogOutput,editCoreLog…|同 a1b70b8fc ≈a1b70b8fc|未定位|
|1317 4b68e2fc4|lxd/daemon.go|M +75/−7|Run,bootstrap,reloadFromFile|改 a3fd9fbc1|未定位|
|1317 4b68e2fc4|lxd/dirs.go|M +8/−8|PrepareDaemonDirs|改 e379e6e79|未定位|
|1317 4b68e2fc4|lxd/logrotate.go|M +50/−12|loop,openAndRedirect,rotateByCopy,copyAndTruncate|同 a1b70b8fc ≈a1b70b8fc|未定位|
|1317 4b68e2fc4|lxd/pathgate.go|A +377/−0|record,gateWarning,unavailable,list,Error…|改 a3fd9fbc1|未定位|
|1317 4b68e2fc4|lxd/resource_replace.go|M +2/−2|replaceReferenced,confirmReplacedResources|同 a1b70b8fc ≈a1b70b8fc|未定位|
|1317 4b68e2fc4|lxd/tailscale_gc.go|M +6/−2|tailscaleGCPass|同 a1b70b8fc|FIX-08 protocol/tailscale/endpoint.go|
|1317 4b68e2fc4|lxd/tailscale_path.go|M +12/−3|coreContent,coreContentFor,coreContentLogged,startContent,prepareNodeDirs|改 e379e6e79|FIX-08 protocol/tailscale/endpoint.go|
|1317 4b68e2fc4|lxd/tailscale_state.go|M +8/−0|handleTailscaleStateDelete,handleTailscaleStateDeleteByTag|同 a1b70b8fc ≈a1b70b8fc|FIX-08 protocol/tailscale/endpoint.go|
|1317 4b68e2fc4|lxd/trustdir_unix.go|M +3/−0|trustOwnersExist|同 a1b70b8fc|未定位|
|1317 4b68e2fc4|lxd/trustdir_windows.go|M +3/−0|fileSystemName|同 a1b70b8fc|未定位|
|1318 ee6a681a5|lxd/clientinfo.go|M +1/−1|existingFiles|改 a1b70b8fc ≈a1b70b8fc|未定位|
|1321 a3fd9fbc1|lxd/daemon.go|M +5/−16|TakeOverLog|改 e379e6e79|未定位|
|1321 a3fd9fbc1|lxd/pathgate.go|M +20/−0|recordQuiet,chooseDaemonLog|改 a1b70b8fc|未定位|
|1321 a3fd9fbc1|lxd/trustdir.go|M +7/−1|walk|改 a1b70b8fc|未定位|
|1323 e379e6e79|cmd/sing-box/cmd_lxd_lx.go|M +82/−30|lxdMain,prepareLxd,enterCoreDir|改 e9cf66574|未定位|
|1323 e379e6e79|lxd/daemon.go|M +46/−15|Run|改 e9cf66574|未定位|
|1323 e379e6e79|lxd/dirs.go|M +2/−2|CheckStateDir|同 a1b70b8fc|未定位|
|1323 e379e6e79|lxd/service_linux.go|M +4/−2|service|改 a1b70b8fc ≈a1b70b8fc|未定位|
|1323 e379e6e79|lxd/startwait.go|A +122/−0|WaitStart,waitStart,listenAll,listenWaiting,CheckStateDir|改 9486f96af|未定位|
|1323 e379e6e79|lxd/startwait_unix.go|A +13/−0|listenErrorWaits|同 a1b70b8fc ≈a1b70b8fc|未定位|
|1323 e379e6e79|lxd/startwait_windows.go|A +19/−0|listenErrorWaits|同 a1b70b8fc ≈a1b70b8fc|未定位|
|1323 e379e6e79|lxd/tailscale_path.go|M +17/−2|startContentLogged,checkTaildropFolder,prepareNodeDirs|改 a1b70b8fc|FIX-08 protocol/tailscale/endpoint.go|
|1323 e379e6e79|lxd/tailscale_taildrop.go|M +15/−1|tailscaleTaildropPass,openTaildropInbox,taildropFolderOff|同 a1b70b8fc|FIX-08 protocol/tailscale/endpoint.go|
|1323 e379e6e79|scripts-lx/openwrt/lxd-openwrt-setup.sh|M +2/−2||改 a1b70b8fc ≈a1b70b8fc|未定位|
|1324 e9cf66574|cmd/sing-box/cmd_lxd_lx.go|M +23/−10|lxdServiceBody|改 a1b70b8fc|未定位|
|1324 e9cf66574|lxd/daemon.go|M +14/−11|Run|改 a1b70b8fc|未定位|
|1324 e9cf66574|lxd/taildrop_dirs.go|M +10/−1|prepareTaildropRoot|改 a1b70b8fc|未定位|
|1326 9486f96af|lxd/execsafe.go|M +5/−0|unixSelfCheckEnv|同 a1b70b8fc ≈a1b70b8fc|未定位|
|1326 9486f96af|lxd/startwait.go|M +8/−0|waitStart|同 a1b70b8fc|未定位|
|1326 9486f96af|lxd/update.go|M +28/−0|waitHealthy,waitForCore,Update,hostUpdateEnv,probeAnswers|改 75e1185f4|未定位|
|1326 9486f96af|lxd/update_lowspace.go|M +1/−0|FinishLowSpaceUpdate|改 75e1185f4|未定位|
|1328 75e1185f4|lxd/update.go|M +0/−28|waitHealthy,waitForCore,Update,hostUpdateEnv,probeAnswers|改 31effd5ee|未定位|
|1328 75e1185f4|lxd/update_lowspace.go|M +0/−1|FinishLowSpaceUpdate|改 31effd5ee|未定位|
|1331 a1b70b8fc|cmd/sing-box/cmd_lxd_lx.go|M +99/−34|lxdMain,prepareLxd,absDaemonPaths,enterCoreDir|改 158710647|未定位|
|1331 a1b70b8fc|common/lxtaildrop/lxtaildrop.go|A +12/−0|receiver,daemon|同  ≈7403bad4c|未定位|
|1331 a1b70b8fc|lxd/admin.go|M +22/−7|adminHandler,handleApply,outcomeStatus,handleStart,handleRollback…|改 0260fb79f ≈4b68e2fc4|未定位|
|1331 a1b70b8fc|lxd/apply.go|M +26/−5|Apply,rollbackAs|改 27b497110|未定位|
|1331 a1b70b8fc|lxd/clientinfo.go|M +1/−1|existingFiles|改 ad6f3b67f ≈ee6a681a5|未定位|
|1331 a1b70b8fc|lxd/corelog.go|M +22/−26|follow,checkOnce,coreLogPath,coreLogOutput|改 dd9bb553f ≈4b68e2fc4|未定位|
|1331 a1b70b8fc|lxd/corelog_trust.go|A +160/−0|findCoreLog,parseCoreLog,file,expandLogOutput,editCoreLog…|同  ≈4b68e2fc4|未定位|
|1331 a1b70b8fc|lxd/daemon.go|M +122/−22|Run,bootstrap,reloadFromFile|改 e96efa74a|未定位|
|1331 a1b70b8fc|lxd/daemonconfig.go|M +6/−1|UnmarshalJSON,MarshalJSON|改 1d146fb2d ≈0b7fa173f|未定位|
|1331 a1b70b8fc|lxd/dirs.go|M +23/−29|PrepareDaemonDirs|同 |未定位|
|1331 a1b70b8fc|lxd/execsafe.go|M +5/−0|unixSelfCheckEnv|同  ≈9486f96af|未定位|
|1331 a1b70b8fc|lxd/logrotate.go|M +50/−12|loop,openAndRedirect,rotateByCopy,copyAndTruncate|同  ≈4b68e2fc4|未定位|
|1331 a1b70b8fc|lxd/pathgate.go|A +397/−0|record,gateWarning,unavailable,list,Error…|改 e96efa74a|未定位|
|1331 a1b70b8fc|lxd/rename_noreplace_darwin.go|A +10/−0|renameNoReplace|同  ≈0b7fa173f|未定位|
|1331 a1b70b8fc|lxd/rename_noreplace_linux.go|A +10/−0|renameNoReplace|同  ≈0b7fa173f|未定位|
|1331 a1b70b8fc|lxd/rename_noreplace_other.go|A +11/−0|renameNoReplace|同  ≈0b7fa173f|未定位|
|1331 a1b70b8fc|lxd/resource_replace.go|M +2/−2|replaceReferenced,confirmReplacedResources|同  ≈4b68e2fc4|未定位|
|1331 a1b70b8fc|lxd/service_linux.go|M +4/−2|service|改 0a258a39b ≈e379e6e79|未定位|
|1331 a1b70b8fc|lxd/startwait.go|A +130/−0|WaitStart,waitStart,listenAll,listenWaiting,CheckStateDir|同 |未定位|
|1331 a1b70b8fc|lxd/startwait_unix.go|A +13/−0|listenErrorWaits|同  ≈e379e6e79|未定位|
|1331 a1b70b8fc|lxd/startwait_windows.go|A +19/−0|listenErrorWaits|同  ≈e379e6e79|未定位|
|1331 a1b70b8fc|lxd/taildrop_dirs.go|A +327/−0|allOff,rootShaped,prepareTaildropRoot,taildropDirOverlap,resolveLinks…|改 e96efa74a|未定位|
|1331 a1b70b8fc|lxd/taildrop_owner.go|A +184/−0|resolveTaildropOwner,lookupTaildropOwner,primaryTaildropGroup,parseID,lookupGroupID…|改 e96efa74a ≈0b7fa173f|未定位|
|1331 a1b70b8fc|lxd/taildrop_pass.go|A +63/−0|installTaildropOwner,taildropStartPass|同  ≈0b7fa173f|未定位|
|1331 a1b70b8fc|lxd/taildrop_pass_other.go|A +6/−0|shapeTaildropFolder|同  ≈0b7fa173f|未定位|
|1331 a1b70b8fc|lxd/taildrop_pass_unix.go|A +100/−0|shapeTaildropFolder,shapeTaildropFile|同  ≈0b7fa173f|未定位|
|1331 a1b70b8fc|lxd/tailscale_gc.go|M +9/−3|tailscaleGCPass|同 |FIX-08 protocol/tailscale/endpoint.go|
|1331 a1b70b8fc|lxd/tailscale_path.go|M +205/−30|Error,tailscaleCoreConfig,rejectTaildropDirectory,set,setTrue…|改 0ae2b66ea|FIX-08 protocol/tailscale/endpoint.go|
|1331 a1b70b8fc|lxd/tailscale_state.go|M +8/−0|handleTailscaleStateDelete,handleTailscaleStateDeleteByTag|同  ≈4b68e2fc4|FIX-08 protocol/tailscale/endpoint.go|
|1331 a1b70b8fc|lxd/tailscale_taildrop.go|M +22/−0|taildropRelative,tailscaleTaildropPass,openTaildropInbox,taildropFolderOff|同 |FIX-08 protocol/tailscale/endpoint.go|
|1331 a1b70b8fc|lxd/trustdir.go|A +403/−0|accepts,rootTrustRule,daemonTrustRule,Error,advice…|改 dd9bb553f|未定位|
|1331 a1b70b8fc|lxd/trustdir_darwin.go|A +19/−0|fileSystemName|同  ≈6d9b72470|未定位|
|1331 a1b70b8fc|lxd/trustdir_linux.go|A +25/−0|fileSystemName|同  ≈6d9b72470|未定位|
|1331 a1b70b8fc|lxd/trustdir_otherunix.go|A +7/−0|fileSystemName|同  ≈6d9b72470|未定位|
|1331 a1b70b8fc|lxd/trustdir_unix.go|A +49/−0|trustLstat,trustStatOf,openDirectoryNoFollow,trustOwnersExist|同 |未定位|
|1331 a1b70b8fc|lxd/trustdir_windows.go|A +36/−0|trustLstat,trustStatOf,openDirectoryNoFollow,trustOwnersExist,fileSystemName|同 |未定位|
|1331 a1b70b8fc|protocol/tailscale/endpoint.go|M +5/−1|startStage|改 ce4f96db8 ≈7403bad4c|FIX-08 同路径|
|1331 a1b70b8fc|protocol/tailscale/taildrop.go|M +37/−0|newTaildropManager,readDirectory,putFile,partialFileNames,openFile|改 383b046cb ≈7403bad4c|FIX-08 同路径|
|1331 a1b70b8fc|scripts-lx/openwrt/lxd-openwrt-setup.sh|M +2/−2||改 0a258a39b ≈e379e6e79|未定位|
|1333 92d8e2a60|scripts-lx/openwrt/lxd-openwrt-setup-ru.sh|M +2/−1||改 659507ce5 ≈659507ce5|未定位|
|1334 659507ce5|scripts-lx/openwrt/lxd-openwrt-setup-ru.sh|M +2/−1||改 0a258a39b ≈92d8e2a60|未定位|
|1336 e96efa74a|lxd/daemon.go|M +1/−0|Run|改 2f4763024 ≈2f4763024|未定位|
|1336 e96efa74a|lxd/pathgate.go|M +48/−0|chooseDaemonLog,recordTaildrop,taildropGateProblem,recordText|改 2f4763024 ≈2f4763024|未定位|
|1336 e96efa74a|lxd/taildrop_dirs.go|M +4/−0|node|同 2f4763024 ≈2f4763024|未定位|
|1336 e96efa74a|lxd/taildrop_owner.go|M +3/−1|lookupTaildropOwner|同 2f4763024 ≈2f4763024|未定位|
|1338 2f4763024|lxd/daemon.go|M +1/−0|Run|改 31f34f24b ≈e96efa74a|未定位|
|1338 2f4763024|lxd/pathgate.go|M +48/−0|chooseDaemonLog,recordTaildrop,taildropGateProblem,recordText|改 4ec7bb8eb ≈e96efa74a|未定位|
|1338 2f4763024|lxd/taildrop_dirs.go|M +4/−0|node|同  ≈e96efa74a|未定位|
|1338 2f4763024|lxd/taildrop_owner.go|M +3/−1|lookupTaildropOwner|同  ≈e96efa74a|未定位|
|1339 22f0a8c5b|dns/transport/udp_retransmit_lx.go|M +29/−1|exchangeAsyncLx|同 457162515 ≈457162515|FIX-04 dns/transport/multiplexer.go|
|1341 457162515|dns/transport/udp_retransmit_lx.go|M +29/−1|exchangeAsyncLx|同  ≈22f0a8c5b|FIX-04 dns/transport/multiplexer.go|
|1343 62d6fd375|adapter/platform.go|M +1/−0|UnderAppStore|改 4ff7b16ad ≈806db354a|同路径|
|1343 62d6fd375|experimental/boxdd/platform_linux.go|M +4/−0|UnderNetworkExtension,UnderAppStore|改 4ff7b16ad ≈806db354a|同路径|
|1343 62d6fd375|experimental/boxdd/platform_windows.go|M +4/−0|UnderNetworkExtension,UnderAppStore|改 4ff7b16ad ≈806db354a|同路径|
|1343 62d6fd375|experimental/libbox/config.go|M +4/−0|UnderNetworkExtension,UnderAppStore|改 4ff7b16ad ≈806db354a|MEM-07 同路径|
|1343 62d6fd375|experimental/libbox/platform.go|M +1/−0|UnderAppStore|改 4ff7b16ad ≈806db354a|MEM-07 同路径|
|1343 62d6fd375|experimental/libbox/service.go|M +4/−0|UnderNetworkExtension,UnderAppStore|改 4ff7b16ad ≈806db354a|MEM-07 同路径|
|1343 62d6fd375|protocol/tun/inbound.go|M +3/−0|NewInbound|改 4ff7b16ad ≈806db354a|ARCH-02 同路径|
|1344 61c433762|transport/v2raygrpclite/client.go|M +4/−1|DialContext|改 4ff7b16ad ≈a72ab9265|同路径|
|1344 61c433762|transport/v2raygrpclite/conn.go|M +1/−0|Write|改 4ff7b16ad ≈a72ab9265|同路径|
|1344 61c433762|transport/v2rayhttp/client.go|M +4/−1|dialHTTP2|改 4ff7b16ad ≈a72ab9265|同路径|
|1347 4ff7b16ad|adapter/platform.go|M +1/−0|UnderAppStore|改 e784ce5a6 ≈806db354a|同路径|
|1347 4ff7b16ad|experimental/boxdd/platform_linux.go|M +4/−0|UnderNetworkExtension,UnderAppStore|改 e784ce5a6 ≈806db354a|同路径|
|1347 4ff7b16ad|experimental/boxdd/platform_windows.go|M +4/−0|UnderNetworkExtension,UnderAppStore|改 e784ce5a6 ≈806db354a|同路径|
|1347 4ff7b16ad|experimental/libbox/config.go|M +4/−0|UnderNetworkExtension,UnderAppStore|改 e784ce5a6 ≈806db354a|MEM-07 同路径|
|1347 4ff7b16ad|experimental/libbox/platform.go|M +1/−0|UnderAppStore|改 e784ce5a6 ≈806db354a|MEM-07 同路径|
|1347 4ff7b16ad|experimental/libbox/service.go|M +4/−0|UnderNetworkExtension,UnderAppStore|改 e784ce5a6 ≈806db354a|MEM-07 同路径|
|1347 4ff7b16ad|protocol/tun/inbound.go|M +3/−0|NewInbound|改 e784ce5a6 ≈806db354a|ARCH-02 同路径|
|1347 4ff7b16ad|transport/v2raygrpclite/client.go|M +4/−1|DialContext|改 e784ce5a6 ≈a72ab9265|同路径|
|1347 4ff7b16ad|transport/v2raygrpclite/conn.go|M +1/−0|Write|改 e784ce5a6 ≈a72ab9265|同路径|
|1347 4ff7b16ad|transport/v2rayhttp/client.go|M +4/−1|dialHTTP2|改 e784ce5a6 ≈a72ab9265|同路径|
|1351 7a94f6eca|protocol/masque/connect_bound_lx.go|A +35/−0|boundConnectExchangeLx|离 e0adbc4f7 ≈e0adbc4f7|ARCH-03/FIX-07 transport/masque/client.go|
|1351 7a94f6eca|protocol/masque/outbound.go|M +9/−2|connectH3Once|离 296a4c286|ARCH-03/FIX-07 transport/masque/client.go|
|1352 296a4c286|protocol/masque/outbound.go|M +4/−1|connectH2Once|离 e0adbc4f7|ARCH-03/FIX-07 transport/masque/client.go|
|1359 94be29729|common/tls/reality_client.go|M +14/−5|newRealityClient,prepareClientHello,Clone|改 d9ec8e68f ≈e0adbc4f7|LXPORT-04 同路径|
|1359 94be29729|common/tls/reality_client_version_lx.go|A +51/−0|parseRealityClientVersion,realityClientVersionError|同 d9ec8e68f ≈e0adbc4f7|LXPORT-04 common/tls/utls_client.go|
|1359 94be29729|option/tls.go|M +5/−0||改 d9ec8e68f ≈e0adbc4f7|同路径|
|1363 e784ce5a6|adapter/platform.go|M +1/−0|UnderAppStore|改 806db354a ≈806db354a|同路径|
|1363 e784ce5a6|experimental/boxdd/platform_linux.go|M +4/−0|UnderNetworkExtension,UnderAppStore|改 806db354a ≈806db354a|同路径|
|1363 e784ce5a6|experimental/boxdd/platform_windows.go|M +4/−0|UnderNetworkExtension,UnderAppStore|改 806db354a ≈806db354a|同路径|
|1363 e784ce5a6|experimental/libbox/config.go|M +4/−0|UnderNetworkExtension,UnderAppStore|改 806db354a ≈806db354a|MEM-07 同路径|
|1363 e784ce5a6|experimental/libbox/platform.go|M +1/−0|UnderAppStore|改 806db354a ≈806db354a|MEM-07 同路径|
|1363 e784ce5a6|experimental/libbox/service.go|M +4/−0|UnderNetworkExtension,UnderAppStore|改 806db354a ≈806db354a|MEM-07 同路径|
|1363 e784ce5a6|protocol/tun/inbound.go|M +3/−0|NewInbound|改 806db354a ≈806db354a|ARCH-02 同路径|
|1363 e784ce5a6|transport/v2raygrpclite/client.go|M +4/−1|DialContext|改 a72ab9265 ≈a72ab9265|同路径|
|1363 e784ce5a6|transport/v2raygrpclite/conn.go|M +1/−0|Write|改 a72ab9265 ≈a72ab9265|同路径|
|1363 e784ce5a6|transport/v2rayhttp/client.go|M +4/−1|dialHTTP2|改 a72ab9265 ≈a72ab9265|同路径|
|1365 d9ec8e68f|common/tls/reality_client.go|M +14/−5|newRealityClient,prepareClientHello,Clone|改 e0adbc4f7 ≈e0adbc4f7|LXPORT-04 同路径|
|1365 d9ec8e68f|common/tls/reality_client_version_lx.go|A +51/−0|parseRealityClientVersion,realityClientVersionError|同 e0adbc4f7 ≈e0adbc4f7|LXPORT-04 common/tls/utls_client.go|
|1365 d9ec8e68f|option/tls.go|M +5/−0||改 e0adbc4f7 ≈e0adbc4f7|同路径|
|1370 e0adbc4f7|common/tls/reality_client.go|M +14/−5|newRealityClient,prepareClientHello,Clone|改 2f30a5213 ≈d9ec8e68f|LXPORT-04 同路径|
|1370 e0adbc4f7|common/tls/reality_client_version_lx.go|A +51/−0|parseRealityClientVersion,realityClientVersionError|同  ≈d9ec8e68f|LXPORT-04 common/tls/utls_client.go|
|1370 e0adbc4f7|option/tls.go|M +5/−0||改 9855469ef ≈d9ec8e68f|同路径|
|1370 e0adbc4f7|protocol/masque/connect_bound_lx.go|A +35/−0|boundConnectExchangeLx|离 8bd6f31c8 ≈7a94f6eca|ARCH-03/FIX-07 transport/masque/client.go|
|1370 e0adbc4f7|protocol/masque/outbound.go|M +13/−3|connectH3Once,connectH2Once|离 2deb1ce1d|ARCH-03/FIX-07 transport/masque/client.go|
|1371 806db354a|adapter/platform.go|M +1/−0|UnderAppStore|改 dbf234751 ≈e784ce5a6|同路径|
|1371 806db354a|experimental/boxdd/platform_linux.go|M +4/−0|UnderNetworkExtension,UnderAppStore|同 dbf234751 ≈e784ce5a6|同路径|
|1371 806db354a|experimental/boxdd/platform_windows.go|M +4/−0|UnderNetworkExtension,UnderAppStore|改 dbf234751 ≈e784ce5a6|同路径|
|1371 806db354a|experimental/libbox/config.go|M +4/−0|UnderNetworkExtension,UnderAppStore|改 dbf234751 ≈e784ce5a6|MEM-07 同路径|
|1371 806db354a|experimental/libbox/platform.go|M +1/−0|UnderAppStore|改 dbf234751 ≈e784ce5a6|MEM-07 同路径|
|1371 806db354a|experimental/libbox/service.go|M +4/−0|UnderNetworkExtension,UnderAppStore|改 f47828596 ≈e784ce5a6|MEM-07 同路径|
|1371 806db354a|protocol/tun/inbound.go|M +3/−0|NewInbound|改 dbf234751 ≈e784ce5a6|ARCH-02 同路径|
|1372 a72ab9265|transport/v2raygrpclite/client.go|M +4/−1|DialContext|改 e2f0a399c ≈e784ce5a6|同路径|
|1372 a72ab9265|transport/v2raygrpclite/conn.go|M +1/−0|Write|改 ce80d4615 ≈e784ce5a6|同路径|
|1372 a72ab9265|transport/v2rayhttp/client.go|M +4/−1|dialHTTP2|改 a392041f7 ≈e784ce5a6|同路径|
|1374 f47828596|daemon/instance.go|M +6/−3|newInstance,Close|改 f5953c330 ≈59d8a9e28|MEM-07 同路径|
|1374 f47828596|daemon/instance_stdlogger_lx.go|A +35/−0|set,restore|离 f5953c330 ≈59d8a9e28|MEM-07 daemon/started_service.go|
|1374 f47828596|experimental/libbox/command_server.go|M +4/−1|StartOrReloadService|改 f5953c330 ≈59d8a9e28|MEM-07 同路径|
|1374 f47828596|experimental/libbox/dns.go|M +3/−1|Exchange|改 f5953c330 ≈59d8a9e28|MEM-07 同路径|
|1374 f47828596|experimental/libbox/monitor.go|M +10/−2|newInterfaceUpdateListenerProxy,StartDefaultInterfaceMonitor,detach,CloseDefaultInterfaceMonitor|改 f5953c330 ≈59d8a9e28|MEM-07 同路径|
|1374 f47828596|experimental/libbox/oom_report.go|M +1/−1|OOMRecorderOptions|改 f5953c330 ≈59d8a9e28|MEM-07 同路径|
|1374 f47828596|experimental/libbox/platform_retain_lx.go|A +117/−0|newInterfaceUpdateListenerProxy,UpdateDefaultInterface,UpdateNetworkPath,detach,platformTunOptionsLx…|改 f5953c330 ≈59d8a9e28|MEM-07 experimental/libbox/command_server.go|
|1374 f47828596|experimental/libbox/power_report.go|M +1/−2|PowerReportOptions|改 f5953c330 ≈59d8a9e28|MEM-07 同路径|
|1374 f47828596|experimental/libbox/service.go|M +1/−1|OpenInterface|改 f5953c330 ≈59d8a9e28|MEM-07 同路径|
|1375 f5953c330|daemon/instance.go|M +6/−3|newInstance,Close|改 0eed30b5a ≈59d8a9e28|MEM-07 同路径|
|1375 f5953c330|daemon/instance_stdlogger_lx.go|A +35/−0|set,restore|离 0eed30b5a ≈59d8a9e28|MEM-07 daemon/started_service.go|
|1375 f5953c330|experimental/libbox/command_server.go|M +4/−1|StartOrReloadService|改 0eed30b5a ≈59d8a9e28|MEM-07 同路径|
|1375 f5953c330|experimental/libbox/dns.go|M +3/−1|Exchange|改 0eed30b5a ≈59d8a9e28|MEM-07 同路径|
|1375 f5953c330|experimental/libbox/monitor.go|M +10/−2|newInterfaceUpdateListenerProxy,StartDefaultInterfaceMonitor,detach,CloseDefaultInterfaceMonitor|改 0eed30b5a ≈59d8a9e28|MEM-07 同路径|
|1375 f5953c330|experimental/libbox/oom_report.go|M +1/−1|OOMRecorderOptions|改 0eed30b5a ≈59d8a9e28|MEM-07 同路径|
|1375 f5953c330|experimental/libbox/platform_retain_lx.go|A +117/−0|newInterfaceUpdateListenerProxy,UpdateDefaultInterface,UpdateNetworkPath,detach,platformTunOptionsLx…|改 0eed30b5a ≈59d8a9e28|MEM-07 experimental/libbox/command_server.go|
|1375 f5953c330|experimental/libbox/power_report.go|M +1/−2|PowerReportOptions|改 0eed30b5a ≈59d8a9e28|MEM-07 同路径|
|1375 f5953c330|experimental/libbox/service.go|M +1/−1|OpenInterface|改 0eed30b5a ≈59d8a9e28|MEM-07 同路径|
|1376 0eed30b5a|daemon/instance.go|M +6/−3|newInstance,Close|改 59d8a9e28 ≈59d8a9e28|MEM-07 同路径|
|1376 0eed30b5a|daemon/instance_stdlogger_lx.go|A +35/−0|set,restore|离 59d8a9e28 ≈59d8a9e28|MEM-07 daemon/started_service.go|
|1376 0eed30b5a|experimental/libbox/command_server.go|M +4/−1|StartOrReloadService|改 59d8a9e28 ≈59d8a9e28|MEM-07 同路径|
|1376 0eed30b5a|experimental/libbox/dns.go|M +3/−1|Exchange|改 59d8a9e28 ≈59d8a9e28|MEM-07 同路径|
|1376 0eed30b5a|experimental/libbox/monitor.go|M +10/−2|newInterfaceUpdateListenerProxy,StartDefaultInterfaceMonitor,detach,CloseDefaultInterfaceMonitor|改 59d8a9e28 ≈59d8a9e28|MEM-07 同路径|
|1376 0eed30b5a|experimental/libbox/oom_report.go|M +1/−1|OOMRecorderOptions|改 59d8a9e28 ≈59d8a9e28|MEM-07 同路径|
|1376 0eed30b5a|experimental/libbox/platform_retain_lx.go|A +117/−0|newInterfaceUpdateListenerProxy,UpdateDefaultInterface,UpdateNetworkPath,detach,platformTunOptionsLx…|改 59d8a9e28 ≈59d8a9e28|MEM-07 experimental/libbox/command_server.go|
|1376 0eed30b5a|experimental/libbox/power_report.go|M +1/−2|PowerReportOptions|改 59d8a9e28 ≈59d8a9e28|MEM-07 同路径|
|1376 0eed30b5a|experimental/libbox/service.go|M +1/−1|OpenInterface|改 59d8a9e28 ≈59d8a9e28|MEM-07 同路径|
|1379 59d8a9e28|daemon/instance.go|M +6/−3|newInstance,Close|改 dbf234751 ≈0eed30b5a|MEM-07 同路径|
|1379 59d8a9e28|daemon/instance_stdlogger_lx.go|A +35/−0|set,restore|离 d5b7200f0 ≈0eed30b5a|MEM-07 daemon/started_service.go|
|1379 59d8a9e28|experimental/libbox/command_server.go|M +4/−1|StartOrReloadService|改 f084c7b87 ≈0eed30b5a|MEM-07 同路径|
|1379 59d8a9e28|experimental/libbox/dns.go|M +3/−1|Exchange|改 662c4f7b9 ≈0eed30b5a|MEM-07 同路径|
|1379 59d8a9e28|experimental/libbox/monitor.go|M +10/−2|newInterfaceUpdateListenerProxy,StartDefaultInterfaceMonitor,detach,CloseDefaultInterfaceMonitor|改 bd250e3de ≈0eed30b5a|MEM-07 同路径|
|1379 59d8a9e28|experimental/libbox/oom_report.go|M +1/−1|OOMRecorderOptions|改 1607b7c69 ≈0eed30b5a|MEM-07 同路径|
|1379 59d8a9e28|experimental/libbox/platform_retain_lx.go|A +117/−0|newInterfaceUpdateListenerProxy,UpdateDefaultInterface,UpdateNetworkPath,detach,platformTunOptionsLx…|改 d5b7200f0 ≈0eed30b5a|MEM-07 experimental/libbox/command_server.go|
|1379 59d8a9e28|experimental/libbox/power_report.go|M +1/−2|PowerReportOptions|改 d5b7200f0 ≈0eed30b5a|MEM-07 同路径|
|1379 59d8a9e28|experimental/libbox/service.go|M +1/−1|OpenInterface|改 dbf234751 ≈0eed30b5a|MEM-07 同路径|
|1386 fb0899246|transport/trusttunnel/client_http2.go|M +6/−2|newHTTP2Transport|改 7975dd0f5 ≈7975dd0f5|FIX-03 同路径|
|1395 f350f3a0f|protocol/wireguard/build_budget_lx.go|M +6/−0|lock|同 2f11bfb0c ≈2f11bfb0c|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1395 f350f3a0f|protocol/wireguard/endpoint.go|M +13/−0|Start|改 ce4f96db8 ≈2f11bfb0c|ARCH-01/FIX-01 同路径|
|1399 ce80d4615|transport/v2raygrpclite/conn.go|M +18/−20|read|改 e2f0a399c ≈bc74b2031|同路径|
|1400 5e867275e|transport/v2rayhttp/force_close_go127.go|M +1/−1||离 e2f0a399c ≈bc74b2031|同路径|
|1400 5e867275e|transport/v2rayhttp/force_close_go127_stub.go|M +1/−1||离 e2f0a399c ≈bc74b2031|同路径|
|1400 5e867275e|transport/v2rayhttp/force_close_legacy.go|M +1/−1||离 e2f0a399c ≈bc74b2031|同路径|
|1402 36e3f16fb|cmd/internal/app_store_connect/main.go|M +11/−11|publishTestflight,cancelAppStore,submitAppStoreVersion,publishAppStore|改 a14fccf20 ≈bc74b2031|同路径|
|1402 36e3f16fb|cmd/sing-box/cmd_api_tailscale_ssh_windows.go|M +1/−2|executeSSH|同 bc74b2031 ≈bc74b2031|FIX-08 同路径|
|1402 36e3f16fb|common/dialer/default.go|M +1/−1|NewDefault|改 1607b7c69 ≈bc74b2031|同路径|
|1402 36e3f16fb|common/srs/binary.go|M +2/−2|readDefaultRule|改 dbf234751 ≈bc74b2031|同路径|
|1402 36e3f16fb|common/tls/utls_client.go|M +1/−2|ConnectionState|改 74dfc6182 ≈bc74b2031|LXPORT-04 同路径|
|1402 36e3f16fb|dns/client.go|M +2/−4|exchangeToTransport,exchangeToTransportAsync|改 bc74b2031 ≈bc74b2031|JJB-ARCH-05 同路径|
|1402 36e3f16fb|dns/transport/local/local_darwin.go|M +1/−2|systemExchangeAsync|改 bc74b2031 ≈bc74b2031|FIX-04 同路径|
|1402 36e3f16fb|dns/transport/quic/quic.go|M +2/−4|isQUICRetryError|改 98b1d2a8f ≈bc74b2031|FIX-04 同路径|
|1402 36e3f16fb|experimental/cachefile/cache.go|M +1/−2|batch|改 9ef262e76 ≈bc74b2031|JJB-ARCH-07 同路径|
|1402 36e3f16fb|option/resolved.go|M +1/−2|UnmarshalJSONContext|改 47bcefd3f ≈bc74b2031|同路径|
|1402 36e3f16fb|option/rule_nested.go|M +1/−2|appendJSONFieldNames|改 d165e8afa ≈bc74b2031|同路径|
|1402 36e3f16fb|schema/generator.go|M +1/−2|FlattenStruct|改 b68a76f7d ≈bc74b2031|同路径|
|1402 36e3f16fb|service/derp/service.go|M +1/−1|NewService|改 383b046cb ≈bc74b2031|同路径|
|1402 36e3f16fb|service/resolved/resolve1.go|M +1/−2|wrapError|改 1607b7c69 ≈bc74b2031|同路径|
|1402 36e3f16fb|transport/v2raywebsocket/conn.go|M +1/−2|wrapWsError|改 bc74b2031 ≈bc74b2031|同路径|
|1404 9855469ef|option/acme.go|M +5/−5||同 b77db732d ≈1cf53eb4b|同路径|
|1404 9855469ef|option/hysteria.go|M +1/−1||同 b77db732d ≈1cf53eb4b|同路径|
|1404 9855469ef|option/hysteria2.go|M +9/−9||同 b77db732d ≈1cf53eb4b|同路径|
|1404 9855469ef|option/openvpn.go|M +20/−20||改 ce4f96db8 ≈1cf53eb4b|同路径|
|1404 9855469ef|option/route.go|M +1/−1||改 b77db732d ≈1cf53eb4b|同路径|
|1404 9855469ef|option/ssh.go|M +1/−1||同 b77db732d ≈1cf53eb4b|同路径|
|1404 9855469ef|option/tailscale.go|M +1/−1||改 ce4f96db8 ≈1cf53eb4b|FIX-08 同路径|
|1404 9855469ef|option/tls.go|M +48/−48|ReplaceInboundTLSOptions|改 74dfc6182 ≈1cf53eb4b|同路径|
|1404 9855469ef|option/types.go|M +17/−0|UnmarshalJSONContext,DescribeSchema|同 b77db732d ≈1cf53eb4b|同路径|
|1404 9855469ef|option/wireguard.go|M +7/−7||改 ce4f96db8 ≈1cf53eb4b|ARCH-01/FIX-01 同路径|
|1405 dbf234751|adapter/platform.go|M +17/−0|UsePlatformAutoRedirect,CreateAutoRedirect,Close,UpdateRouteAddressSet|改 1607b7c69 ≈071056b98|同路径|
|1405 dbf234751|common/srs/binary.go|M +4/−4|readDefaultRule,writeDefaultRule|改 24d668ffe ≈071056b98|同路径|
|1405 dbf234751|common/srs/ip_cidr.go|M +41/−2|readPrefix,ReadPrefix,writePrefix,WritePrefix,WriteRouteAddressSet…|同 eedc6826f ≈071056b98|同路径|
|1405 dbf234751|daemon/instance.go|M +1/−1|newInstance|改 402569b6f ≈071056b98|MEM-07 同路径|
|1405 dbf234751|experimental/boxdd/platform_linux.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|同 eedc6826f ≈071056b98|同路径|
|1405 dbf234751|experimental/boxdd/platform_windows.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 eedc6826f ≈071056b98|同路径|
|1405 dbf234751|experimental/libbox/config.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 eedc6826f ≈071056b98|MEM-07 同路径|
|1405 dbf234751|experimental/libbox/platform.go|M +14/−0|UsePlatformAutoRedirect,CreateAutoRedirect,JudgeFlow,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 1607b7c69 ≈071056b98|MEM-07 同路径|
|1405 dbf234751|experimental/libbox/redirect.go|A +121/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 a63b3009c ≈071056b98|MEM-07 同路径|
|1405 dbf234751|experimental/libbox/redirect_linux.go|A +153/−0|NewAutoRedirectService,Close,UpdateRouteAddressSet,JudgeFlow,NewConnectionEx…|改 a64291e56 ≈071056b98|MEM-07 同路径|
|1405 dbf234751|experimental/libbox/redirect_stub.go|A +9/−0|NewAutoRedirectService|改 1aff3367c ≈071056b98|MEM-07 同路径|
|1405 dbf234751|experimental/libbox/service.go|M +74/−0|Close,UsePlatformAutoRedirect,CreateAutoRedirect,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 1607b7c69 ≈071056b98|MEM-07 同路径|
|1405 dbf234751|option/tun.go|M +1/−0||改 e6800b7c8 ≈071056b98|同路径|
|1405 dbf234751|protocol/tun/inbound.go|M +112/−80|RegisterInbound,NewInbound,Start,routeAddressSetPrefixes,JudgeFlow…|改 e6800b7c8 ≈071056b98|ARCH-02 同路径|
|1405 dbf234751|protocol/tun/redirect_platform_linux.go|A +96/−0|newPlatformAutoRedirect,Start,routeAddressSetFileDescriptor,UpdateRouteAddressSet,Close|改 c26dec1c8 ≈071056b98|ARCH-02 同路径|
|1405 dbf234751|protocol/tun/redirect_platform_other.go|A +12/−0|newPlatformAutoRedirect|同 eedc6826f ≈071056b98|ARCH-02 同路径|
|1406 aefe83afe|protocol/anytls/client_metadata.go|D +0/−64|sessionClientOf,rewriteClientMetadata|离 40958d644 ≈0797627d7|未定位|
|1406 aefe83afe|protocol/anytls/inbound.go|M +11/−9|NewInbound|改 1a4d6eb14 ≈0797627d7|同路径|
|1406 aefe83afe|protocol/anytls/outbound.go|M +15/−38|NewOutbound,Start,createProxy,DialContext|改 71071ba7e ≈0797627d7|同路径|
|1407 24d668ffe|common/ipset/set.go|A +149/−0|FromIPSet,FromRanges,Ranges4,Ranges6,Contains…|改 234bc5a4f ≈9018ba8aa|同路径|
|1407 24d668ffe|common/srs/binary.go|M +86/−46|Read,Write,readRule,writeRule,readDefaultRule…|改 3a350c2d9 ≈9018ba8aa|同路径|
|1407 24d668ffe|common/srs/ip_set.go|M +63/−38|readIPSet,readIPSetAddr,writeIPSet,writeIPSetAddr|同 35a4b1842 ≈9018ba8aa|同路径|
|1407 24d668ffe|common/srs/mmap.go|A +403/−0|writeMatcher,writeAdGuardMatcher,writeIPSet,WriteMmap,size…|同 35a4b1842 ≈9018ba8aa|同路径|
|1407 24d668ffe|common/srs/mmap_stub.go|A +13/−0|mmapFile|同 35a4b1842 ≈9018ba8aa|同路径|
|1407 24d668ffe|common/srs/mmap_unix.go|A +20/−0|mmapFile|同 35a4b1842 ≈9018ba8aa|同路径|
|1407 24d668ffe|option/rule_set.go|M +3/−4||改 b68a76f7d ≈9018ba8aa|同路径|
|1407 24d668ffe|route/rule/rule_item_cidr.go|M +4/−3|NewIPCIDRItem,NewRawIPCIDRItem|改 3a350c2d9 ≈9018ba8aa|JJB-ARCH-03 同路径|
|1407 24d668ffe|route/rule/rule_set.go|M +1/−1|extractIPSetFromRule|改 5f61e4bfc ≈9018ba8aa|JJB-ARCH-03 同路径|
|1407 24d668ffe|route/rule/rule_set_local.go|M +1/−2|reloadFile|改 234bc5a4f ≈9018ba8aa|JJB-ARCH-03 同路径|
|1407 24d668ffe|route/rule/rule_set_mmap_ios.go|A +44/−0|mmapRuleSet,writeAndMmapRuleSet|改 234bc5a4f ≈9018ba8aa|JJB-ARCH-03 同路径|
|1407 24d668ffe|route/rule/rule_set_mmap_stub.go|A +14/−0|mmapRuleSet|改 234bc5a4f ≈9018ba8aa|JJB-ARCH-03 同路径|
|1407 24d668ffe|route/rule/rule_set_remote.go|M +1/−1|loadBytes|改 234bc5a4f ≈9018ba8aa|JJB-ARCH-03 同路径|
|1408 9ef262e76|adapter/experimental.go|M +1/−0|Flush|同 e8bce4810 ≈d4906b8c5|同路径|
|1408 9ef262e76|dns/transport/fakeip/store.go|M +1/−4|Create|改 936a7bcd2 ≈d4906b8c5|FIX-04 同路径|
|1408 9ef262e76|experimental/cachefile/cache.go|M +74/−54|New,Start,startCacheCleanup,start,resetDB|改 936a7bcd2 ≈d4906b8c5|JJB-ARCH-07 同路径|
|1408 9ef262e76|experimental/cachefile/dns_cache.go|M +44/−91|StoreDNS,LoadDNSCache,queueDNSCacheSave,flushPendingDNSCache,flushPendingDNSCacheWith…|改 936a7bcd2 ≈d4906b8c5|JJB-ARCH-07 同路径|
|1408 9ef262e76|experimental/cachefile/fakeip.go|M +87/−66|FakeIPMetadata,deleteFakeIPRange,queueFakeIP,putFakeIP,FakeIPLoad…|改 936a7bcd2 ≈d4906b8c5|JJB-ARCH-07 同路径|
|1408 9ef262e76|experimental/cachefile/pending.go|A +152/−0|newPendingWrites,enqueueLocked,loopFlush,Flush,writePending…|改 936a7bcd2 ≈d4906b8c5|JJB-ARCH-07 同路径|
|1408 9ef262e76|experimental/cachefile/rdrc.go|M +30/−68|RDRCTimeout,LoadRDRC,queueRDRC|同 e8bce4810 ≈d4906b8c5|JJB-ARCH-07 同路径|
|1408 9ef262e76|option/experimental.go|M +16/−8|import|改 e8bce4810 ≈d4906b8c5|同路径|
|1408 9ef262e76|service/oomkiller/service.go|M +1/−1|startTimer|改 e6800b7c8 ≈d4906b8c5|同路径|
|1408 9ef262e76|service/oomkiller/timer.go|M +12/−3|newAdaptiveTimer,poll,belowTrigger,releaseMemory|改 e6800b7c8 ≈d4906b8c5|同路径|
|1408 9ef262e76|service/oomkiller/timer_darwin.go|M +1/−4|releaseMemory|同 e8bce4810 ≈d4906b8c5|未定位|
|1409 71071ba7e|protocol/anytls/outbound.go|M +13/−1|RegisterOutbound,MultiplexEnabled,InterfaceUpdated,CloseIdleConnections|改 ce4f96db8 ≈cd7b85f4f|同路径|
|1410 ce4f96db8|adapter/endpoint.go|M +6/−0|OnDemand,SetKeepIdleConnections|同 d667b3cac ≈8d035c948|同路径|
|1410 ce4f96db8|common/urltest/urltest.go|M +2/−0|URLTest|改 d667b3cac ≈8d035c948|同路径|
|1410 ce4f96db8|option/openconnect.go|M +1/−0||同 d667b3cac ≈8d035c948|同路径|
|1410 ce4f96db8|option/openvpn.go|M +1/−0||改 b77db732d ≈8d035c948|同路径|
|1410 ce4f96db8|option/tailscale.go|M +1/−0||改 4b95aeefe ≈8d035c948|FIX-08 同路径|
|1410 ce4f96db8|option/wireguard.go|M +1/−0||改 b77db732d ≈8d035c948|ARCH-01/FIX-01 同路径|
|1410 ce4f96db8|protocol/anytls/outbound.go|M +5/−1|InterfaceUpdated,SetKeepIdleConnections|同 40958d644 ≈8d035c948|同路径|
|1410 ce4f96db8|protocol/openconnect/client.go|M +58/−4|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 383b046cb ≈8d035c948|同路径|
|1410 ce4f96db8|protocol/openvpn/client.go|M +58/−4|NewClientEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 383b046cb ≈8d035c948|同路径|
|1410 ce4f96db8|protocol/tailscale/endpoint.go|M +150/−0|NewEndpoint,postStart,watchState,InterfaceUpdated,OnDemand…|改 383b046cb ≈8d035c948|FIX-08 同路径|
|1410 ce4f96db8|protocol/tailscale/port.go|M +1/−0|WritePackets|改 383b046cb ≈8d035c948|FIX-08 同路径|
|1410 ce4f96db8|protocol/wireguard/endpoint.go|M +11/−0|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections|改 383b046cb ≈8d035c948|ARCH-01/FIX-01 同路径|
|1410 ce4f96db8|route/reference.go|M +62/−8|NewReferenceManager,Start,update,applyKeepIdle|改 14ca32744 ≈8d035c948|ARCH-05 同路径|
|1410 ce4f96db8|transport/wireguard/endpoint.go|M +65/−14|Start,DialContext,ListenPacket,SetIdle,resume…|离 383b046cb ≈f9f50220b|ARCH-01/FIX-01 同路径|
|1410 ce4f96db8|transport/wireguard/port.go|M +2/−1|PortMTU|离 0b2ee2b4f ≈8d035c948|ARCH-01/FIX-01 同路径|
|1411 1607b7c69|adapter/platform.go|M +5/−5||改 eedc6826f ≈e4ae5cc64|同路径|
|1411 1607b7c69|common/dialer/default.go|M +2/−2|dialAttribution|改 e6800b7c8 ≈e4ae5cc64|同路径|
|1411 1607b7c69|common/process/searcher_darwin_shared.go|M +33/−22|find,parseDarwinConnectionEntry|同 eff903cb0 ≈e4ae5cc64|同路径|
|1411 1607b7c69|common/process/searcher_linux.go|M +2/−2|FindProcessInfo|改 3bc029c77 ≈e4ae5cc64|同路径|
|1411 1607b7c69|common/process/searcher_windows.go|M +35/−4|Close,getServiceDLLPath|改 894bba041 ≈e4ae5cc64|同路径|
|1411 1607b7c69|daemon/started_service.go|M +4/−2|buildConnectionProto|改 81e59290b ≈e4ae5cc64|MEM-07 同路径|
|1411 1607b7c69|experimental/clashapi/connections.go|M +4/−4|MarshalJSON|同 eff903cb0 ≈e4ae5cc64|同路径|
|1411 1607b7c69|experimental/libbox/connection_owner_darwin.go|M +5/−2|FindConnectionOwner|改 eff903cb0 ≈e4ae5cc64|MEM-07 同路径|
|1411 1607b7c69|experimental/libbox/oom_report.go|M +4/−4|buildOOMConnection|改 d5b7200f0 ≈e4ae5cc64|MEM-07 同路径|
|1411 1607b7c69|experimental/libbox/platform.go|M +9/−0|SetProcessPaths,ProcessPaths|改 662c4f7b9 ≈e4ae5cc64|MEM-07 同路径|
|1411 1607b7c69|experimental/libbox/service.go|M +8/−4|FindConnectionOwner|改 662c4f7b9 ≈e4ae5cc64|MEM-07 同路径|
|1411 1607b7c69|route/process_cache.go|M +7/−6|searchProcessInfo|改 5f61e4bfc ≈e4ae5cc64|JJB-ARCH-03 同路径|
|1411 1607b7c69|route/rule/rule_item_package_name.go|M +2/−2|NewPackageNameItem|同 eff903cb0 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|1411 1607b7c69|route/rule/rule_item_package_name_regex.go|M +2/−2|NewPackageNameRegexItem|同 eff903cb0 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|1411 1607b7c69|route/rule/rule_item_process_name.go|M +5/−2|NewProcessItem|改 eff903cb0 ≈eff903cb0|JJB-ARCH-03 同路径|
|1411 1607b7c69|route/rule/rule_item_process_path.go|M +3/−6|Match|改 eff903cb0 ≈eff903cb0|JJB-ARCH-03 同路径|
|1411 1607b7c69|route/rule/rule_item_process_path_regex.go|M +3/−2|NewProcessPathRegexItem|同 eff903cb0 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|1411 1607b7c69|service/powerreport/record.go|M +1/−1||同 eff903cb0 ≈e4ae5cc64|同路径|
|1411 1607b7c69|service/resolved/resolve1.go|M +6/−6|createMetadata,log,logRequest|同 bc74b2031 ≈e4ae5cc64|同路径|
|1412 3bc029c77|common/process/searcher_linux.go|M +20/−15|FindProcessInfo,resolveSocketByNetlink,findProcessPath,findProcessPaths,buildProcessPaths|改 5f61e4bfc ≈c896a3dfa|同路径|
|1413 14ca32744|route/reference.go|M +0/−5|update|改 f1e070785 ≈9e81e3361|ARCH-05 同路径|
|1414 e6800b7c8|adapter/network.go|M +1/−0|ReleaseMemory|改 a63b3009c ≈ab0e167c1|同路径|
|1414 e6800b7c8|common/dialer/default.go|M +15/−12|NewDefault|改 a14fccf20 ≈ab0e167c1|同路径|
|1414 e6800b7c8|common/listener/listener_udp.go|M +1/−0|DialContext|改 7927c4551 ≈1f18ded09|同路径|
|1414 e6800b7c8|common/listener/socket_buffer_bsd.go|A +20/−0|import,OnceValue,SysctlUint32,sbreserve|同 e1144d856 ≈ab0e167c1|同路径|
|1414 e6800b7c8|common/listener/socket_buffer_other.go|A +11/−0|UDPSocketBufferSize|同 e1144d856 ≈ab0e167c1|同路径|
|1414 e6800b7c8|constant/network.go|M +2/−0||同 e1144d856 ≈ab0e167c1|同路径|
|1414 e6800b7c8|experimental/deprecated/constants.go|M +10/−0||改 d165e8afa ≈ab0e167c1|同路径|
|1414 e6800b7c8|experimental/libbox/setup.go|M +1/−1|ReloadSetupOptions|改 e1144d856 ≈ab0e167c1|MEM-07 同路径|
|1414 e6800b7c8|option/tun.go|M +3/−1||改 4efe756f7 ≈ab0e167c1|同路径|
|1414 e6800b7c8|protocol/tun/inbound.go|M +27/−3|NewInbound,Start|改 4b95aeefe ≈ab0e167c1|ARCH-02 同路径|
|1414 e6800b7c8|route/conn.go|M +121/−27|CloseAll,NewConnection,NewPacketConnection,packetConnectionCopy,Attach…|改 cd4ae8ed4 ≈ab0e167c1|MEM-05 同路径|
|1414 e6800b7c8|route/network.go|M +10/−0|FlushSystemDNSCache,ReleaseMemory|改 a63b3009c ≈ab0e167c1|JJB-ARCH-03 同路径|
|1414 e6800b7c8|route/splice.go|A +321/−0|unwrapSpliceTarget,spliceClose,spliceConnection,unwrapSpliceSource,takeCached…|同 e1144d856 ≈ab0e167c1|JJB-ARCH-03 同路径|
|1414 e6800b7c8|service/oomkiller/promote.go|M +3/−3|PromoteDraft,draftNotable,promoteDirectory|同 e1144d856 ≈ab0e167c1|同路径|
|1414 e6800b7c8|service/oomkiller/recorder.go|M +1/−1|WriteReport|改 e1144d856 ≈ab0e167c1|同路径|
|1414 e6800b7c8|service/oomkiller/service.go|M +13/−3|NewService,MemoryPressure,startTimer|改 383b046cb ≈ab0e167c1|同路径|
|1414 e6800b7c8|service/oomkiller/timer.go|M +101/−13|buildTimerConfig,newAdaptiveTimer,poll,resetDue,releaseIdleMemory…|改 e8bce4810 ≈ab0e167c1|同路径|
|1415 383b046cb|include/openconnect_stub.go|M +0/−3||同 10b0c6df0 ≈ea1d4fbac|同路径|
|1415 383b046cb|include/openvpn_stub.go|M +0/−6||同 10b0c6df0 ≈ea1d4fbac|同路径|
|1415 383b046cb|protocol/openconnect/client.go|M +12/−10|NewEndpoint,Start|改 0b2ee2b4f ≈ea1d4fbac|同路径|
|1415 383b046cb|protocol/openvpn/client.go|M +12/−10|NewClientEndpoint,Start|改 0b2ee2b4f ≈ea1d4fbac|同路径|
|1415 383b046cb|protocol/openvpn/server.go|M +12/−9|NewServerEndpoint,validateServerTopology,Start|改 0b2ee2b4f ≈ea1d4fbac|同路径|
|1415 383b046cb|protocol/tailscale/certificate.go|M +1/−1||改 10b0c6df0 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/certificate_provider.go|M +1/−1||改 89a10bd48 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/dns_transport.go|M +1/−1||改 662c4f7b9 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/endpoint.go|M +32/−139|NewEndpoint,Start,postStart,DialContext,listenPacketWithAddress…|改 4b95aeefe ≈f19d29f65|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/hostinfo_tvos.go|M +1/−1||离 10b0c6df0 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/ping.go|M +1/−1||改 10b0c6df0 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/port.go|M +1/−1||改 4b95aeefe ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/status.go|M +1/−1||改 10b0c6df0 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/taildrop.go|M +1/−1||改 e4081db13 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/taildrop_send.go|M +1/−1||改 e4081db13 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tailssh/recording.go|M +1/−1||离 db1e94d08 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tailssh/server.go|M +1/−1||改 db1e94d08 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tailssh/server_helper_unix.go|M +1/−1||改 db1e94d08 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tailssh/server_helper_windows.go|M +1/−1||改 db1e94d08 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tailssh/session.go|M +1/−1||改 10b0c6df0 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tailssh/session_android.go|M +1/−1||改 10b0c6df0 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tailssh/session_ios.go|M +1/−1||同 10b0c6df0 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tailssh/session_platform.go|M +1/−1||改 10b0c6df0 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tailssh/session_unix.go|M +1/−1||改 10b0c6df0 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tailssh/session_windows.go|M +1/−1||改 10b0c6df0 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tailssh/switch_user_linux.go|M +1/−1||同 10b0c6df0 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tailssh/switch_user_other.go|M +1/−1||同 10b0c6df0 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tailssh/user.go|M +1/−1||改 db1e94d08 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tailssh/user_android.go|M +1/−1||改 10b0c6df0 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tailssh/user_unix.go|M +1/−1||改 10b0c6df0 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tailssh/user_windows.go|M +1/−1||改 10b0c6df0 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tun_device_unix.go|M +1/−1||离 e4081db13 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/tailscale/tun_device_windows.go|M +1/−1||离 e4081db13 ≈ea1d4fbac|FIX-08 同路径|
|1415 383b046cb|protocol/wireguard/endpoint.go|M +5/−1|NewEndpoint,Start|改 4b95aeefe ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|1415 383b046cb|service/derp/service.go|M +1/−1||改 4b95aeefe ≈ea1d4fbac|同路径|
|1415 383b046cb|service/oomkiller/service.go|M +8/−0|NewService,MemoryPressure|改 e8bce4810 ≈ea1d4fbac|同路径|
|1415 383b046cb|transport/openconnect/device.go|M +31/−17|NewDevice,newStack|离 0b2ee2b4f ≈f19d29f65|未定位|
|1415 383b046cb|transport/openconnect/device_stack.go|M +44/−269|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 0b2ee2b4f ≈ea1d4fbac|未定位|
|1415 383b046cb|transport/openconnect/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 10b0c6df0 ≈ea1d4fbac|未定位|
|1415 383b046cb|transport/openconnect/device_system_stack.go|M +1/−7|newSystemStackDevice|离 0b2ee2b4f ≈f19d29f65|未定位|
|1415 383b046cb|transport/openvpn/device.go|M +31/−17|NewDevice,newStack|离 0b2ee2b4f ≈f19d29f65|未定位|
|1415 383b046cb|transport/openvpn/device_stack.go|M +41/−266|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 0b2ee2b4f ≈ea1d4fbac|未定位|
|1415 383b046cb|transport/openvpn/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 10b0c6df0 ≈ea1d4fbac|未定位|
|1415 383b046cb|transport/openvpn/device_system_stack.go|M +1/−7|newSystemStackDevice|离 0b2ee2b4f ≈f19d29f65|未定位|
|1415 383b046cb|transport/wireguard/device.go|M +26/−5|NewDevice,newStack,deviceAddresses|离 5b83e79ed ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|1415 383b046cb|transport/wireguard/device_stack.go|M +58/−239|DialContext,bindAddress,SetDevice,File,Read…|离 5b83e79ed ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|1415 383b046cb|transport/wireguard/device_stack_gonet.go|D +0/−74|DialTCPWithBind|离 10b0c6df0 ≈ea1d4fbac|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1415 383b046cb|transport/wireguard/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 10b0c6df0 ≈ea1d4fbac|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1415 383b046cb|transport/wireguard/device_system.go|M +1/−16|newSystemDevice|离 5b83e79ed ≈f19d29f65|ARCH-01/FIX-01 同路径|
|1415 383b046cb|transport/wireguard/device_system_stack.go|M +68/−192|newSystemStackDevice,Write,Close,writeStack,isLocalDestination…|离 5b83e79ed ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|1415 383b046cb|transport/wireguard/endpoint.go|M +17/−11|NewEndpoint,Initialize,Close|离 70c0e325e ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|1416 4b95aeefe|adapter/router.go|M +4/−8|JudgeFlow|改 55b0591c3 ≈3adaf962a|同路径|
|1416 4b95aeefe|cmd/sing-box/cmd_generate_tailcat.go|A +42/−0|init,generateTailcatKey|同 bd358c670 ≈0dc59c075|同路径|
|1416 4b95aeefe|constant/proxy.go|M +3/−0|ProxyDisplayName|改 0b2ee2b4f ≈0dc59c075|同路径|
|1416 4b95aeefe|include/registry.go|M +2/−0|InboundRegistry,OutboundRegistry|改 0b2ee2b4f ≈0dc59c075|同路径|
|1416 4b95aeefe|include/tailscale.go|M +10/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 bd358c670 ≈0dc59c075|FIX-08 同路径|
|1416 4b95aeefe|include/tailscale_stub.go|M +14/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 bd358c670 ≈0dc59c075|FIX-08 同路径|
|1416 4b95aeefe|option/tailcat.go|A +74/−0|MarshalJSON,UnmarshalJSON,DescribeSchema|改 bd358c670 ≈0dc59c075|同路径|
|1416 4b95aeefe|option/tailscale.go|M +2/−0||改 b77db732d ≈0dc59c075|FIX-08 同路径|
|1416 4b95aeefe|protocol/openconnect/endpoint.go|M +1/−1|judgeOpenConnectFlow|改 55b0591c3 ≈3adaf962a|同路径|
|1416 4b95aeefe|protocol/openvpn/endpoint.go|M +1/−1|judgeOpenVPNFlow|改 55b0591c3 ≈9355cdcad|同路径|
|1416 4b95aeefe|protocol/tailscale/endpoint.go|M +13/−135|Start,start,listenPacket,postStart|改 70c0e325e ≈0dc59c075|FIX-08 同路径|
|1416 4b95aeefe|protocol/tailscale/port.go|M +1/−1|JudgeFlow|改 0b2ee2b4f ≈3adaf962a|FIX-08 同路径|
|1416 4b95aeefe|protocol/tailscale/system_binding.go|A +149/−0|newSystemBinding,hooks,watch|离 bd358c670 ≈0dc59c075|FIX-08 同路径|
|1416 4b95aeefe|protocol/tailscale/tailcat_derp.go|A +171/−0|newTailcatDERP,start,resolve,fetchMap,staleOr…|改 df26ce6e5 ≈0dc59c075|FIX-08 同路径|
|1416 4b95aeefe|protocol/tailscale/tailcat_disco.go|A +101/−0|isTailcatMeowPacket,isTailcatMeowedPacket,encodeTailcatMeowPing,encodeTailcatMeowed,parseTailcatMeowPing…|离 bd358c670 ≈0dc59c075|FIX-08 同路径|
|1416 4b95aeefe|protocol/tailscale/tailcat_inbound.go|A +249/−0|RegisterTailcatInbound,NewTailcatInbound,PublicKey,UserPublicKeys,References…|改 bd358c670 ≈9355cdcad|FIX-08 同路径|
|1416 4b95aeefe|protocol/tailscale/tailcat_key.go|A +74/−0|NewTailcatPrivateKey,TailcatPublicKey,TailcatDiscoPrivateKey,DecodeTailcatKey,EncodeTailcatKey…|改 bd358c670 ≈0dc59c075|FIX-08 同路径|
|1416 4b95aeefe|protocol/tailscale/tailcat_node.go|A +639/−0|newTailcatNode,buildFilter,start,close,selfNode…|改 e4081db13 ≈0dc59c075|FIX-08 同路径|
|1416 4b95aeefe|protocol/tailscale/tailcat_outbound.go|A +438/−0|RegisterTailcatOutbound,NewTailcatOutbound,Start,closeNodeLocked,acquire…|改 bd358c670 ≈0dc59c075|FIX-08 同路径|
|1416 4b95aeefe|protocol/tun/inbound.go|M +1/−1|JudgeFlow|改 03d9fa968 ≈c07264ab1|ARCH-02 同路径|
|1416 4b95aeefe|protocol/wireguard/endpoint.go|M +1/−1|JudgeFlow|改 902c3ddfd ≈3adaf962a|ARCH-01/FIX-01 同路径|
|1416 4b95aeefe|service/derp/service.go|M +40/−0|NewService,Start|改 e3e8f542c ≈0dc59c075|同路径|
|1417 894bba041|common/process/searcher_windows.go|M +1/−1|Close|改 5f61e4bfc ≈0b0b9e884|同路径|
|1418 b68a76f7d|option/rule.go|M +2/−2||改 3a350c2d9 ≈66019b502|同路径|
|1418 b68a76f7d|option/rule_dns.go|M +2/−2||改 3a350c2d9 ≈66019b502|同路径|
|1418 b68a76f7d|option/rule_set.go|M +2/−2||改 3a350c2d9 ≈66019b502|同路径|
|1418 b68a76f7d|schema/generator.go|M +33/−14|Describe,FlattenStruct,taggedFieldNode|改 3a350c2d9 ≈66019b502|同路径|
|1418 b68a76f7d|schema/schema.go|M +33/−0|DurationNode,IPAddressNode,IPPrefixNode,IPAddressOrPrefixNode|同 71f8737c7 ≈66019b502|同路径|
|1419 36afe6fc7|common/sniff/dns.go|M +65/−19|StreamDomainNameQuery,DomainNameQuery,verifyDNSQueryHeader|同 32946849e ≈55167590a|同路径|
|1420 03d9fa968|protocol/tun/inbound.go|M +3/−0|routeAddressSetPrefixes|改 a63b3009c ≈18faa1fe5|ARCH-02 同路径|
|1421 a392041f7|common/badhttp/badhttp.go|A +36/−0|ReadRequest,URLSetPath,ParseBasicAuth,SourceAddress,ForwardedSource|改 2c8be1ce8 ≈736f6d227|同路径|
|1421 a392041f7|common/httpclient/http3_transport.go|M +20/−15|newHTTP3RoundTripper,markH3Broken,NewQUICConfig|改 98e847506 ≈736f6d227|ARCH-06 同路径|
|1421 a392041f7|common/sniff/http.go|M +2/−2|ReadRequest,NewReader|同 2c8be1ce8 ≈736f6d227|同路径|
|1421 a392041f7|dns/transport/https.go|M +2/−2|NewHTTPS|改 2f30a5213 ≈736f6d227|FIX-04 同路径|
|1421 a392041f7|dns/transport/quic/http3.go|M +2/−2|NewHTTP3|改 98b1d2a8f ≈736f6d227|FIX-04 同路径|
|1421 a392041f7|include/quic.go|M +1/−0||改 0b2ee2b4f ≈736f6d227|同路径|
|1421 a392041f7|option/http.go|M +54/−17|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext,unmarshalHTTPClientVersionOptions,unmarshalHTTPVersionOptions…|改 2c8be1ce8 ≈736f6d227|同路径|
|1421 a392041f7|option/simple.go|M +85/−3|Versions,MarshalJSON,UnmarshalJSONContext,DescribeSchema|改 2c8be1ce8 ≈736f6d227|同路径|
|1421 a392041f7|protocol/http/inbound.go|M +80/−21|NewInbound,Start,startHTTP3,NewConnection|改 0b2ee2b4f ≈a7a422513|FIX-06 同路径|
|1421 a392041f7|protocol/http/outbound.go|M +101/−17|RegisterOutbound,NewOutbound,MultiplexEnabled,InterfaceUpdated,Start|改 0b2ee2b4f ≈736f6d227|FIX-06 同路径|
|1421 a392041f7|protocol/http/quic/inbound_init.go|A +111/−0|init,SendDatagram,Close|离 0b2ee2b4f ≈736f6d227|FIX-06 transport/http/forward.go|
|1421 a392041f7|protocol/hysteria2/realm.go|M +2/−2|NewRealmService|改 e3e8f542c ≈736f6d227|同路径|
|1421 a392041f7|protocol/mixed/inbound.go|M +27/−25|NewInbound,Start,newConnection|改 1a4d6eb14 ≈736f6d227|同路径|
|1421 a392041f7|protocol/naive/inbound.go|M +3/−3|ServeHTTP|改 e3e8f542c ≈736f6d227|同路径|
|1421 a392041f7|service/ssmapi/api.go|M +2/−2|Route|同 2c8be1ce8 ≈736f6d227|同路径|
|1421 a392041f7|transport/http/capsule.go|A +402/−0|readVarint,decodeVarint,varintLen,putVarint,readDatagramCapsule…|改 0b2ee2b4f ≈736f6d227|FIX-06 同路径|
|1421 a392041f7|transport/http/client.go|A +403/−0|NewClient,ResolveVersion,MultiplexEnabled,http3Available,markHTTP3Broken…|改 0b2ee2b4f ≈736f6d227|FIX-06 同路径|
|1421 a392041f7|transport/http/client_h2.go|A +127/−0|acquireHTTP2,connectHTTP2,roundTripHTTP2,connectAndClose|改 0b2ee2b4f ≈736f6d227|FIX-06 同路径|
|1421 a392041f7|transport/http/client_h3.go|A +331/−0|init,newHTTP3Client,acquire,openStream,DialContext…|改 0b2ee2b4f ≈736f6d227|FIX-06 同路径|
|1421 a392041f7|transport/http/connect_udp.go|A +178/−0|parseConnectUDPTarget,connectUDPURL,requestIsConnectUDP,serveConnectUDP,connectUDPHTTP1…|改 0b2ee2b4f ≈736f6d227|FIX-06 同路径|
|1421 a392041f7|transport/http/extended_connect.go|A +14/−0|init|离 52822cc2e ≈736f6d227|FIX-06 transport/http/client.go|
|1421 a392041f7|transport/http/forward.go|A +250/−0|closed,readResponse,closeErr,openUpstream,serveForward…|改 0b2ee2b4f ≈736f6d227|FIX-06 同路径|
|1421 a392041f7|transport/http/header.go|A +82/−0|〔略〕|同 2c8be1ce8 ≈736f6d227|FIX-06 同路径|
|1421 a392041f7|transport/http/reader.go|A +65/−0|NewReader,setLimit,cachedConn,Read|同 2c8be1ce8 ≈736f6d227|FIX-06 同路径|
|1421 a392041f7|transport/http/server.go|A +124/−0|NewServer,ServeConnection,HTTP3Handler,finishConnection|改 0b2ee2b4f ≈736f6d227|FIX-06 同路径|
|1421 a392041f7|transport/http/server_conn.go|A +173/−0|serve,serveRequest,serveConnect,reject,rejectAndClose…|改 0b2ee2b4f ≈736f6d227|FIX-06 同路径|
|1421 a392041f7|transport/http/server_h2.go|A +277/−0|isHTTP2Preface,ConnectionState,serveHTTP2,ServeHTTP,serveConnect…|改 0b2ee2b4f ≈736f6d227|FIX-06 同路径|
|1421 a392041f7|transport/http/stream_conn.go|A +108/−0|Read,Write,wrapError,CloseWrite,Close…|离 98e847506 ≈736f6d227|FIX-06 同路径|
|1421 a392041f7|transport/v2raygrpclite/server.go|M +2/−2|ServeHTTP|改 e3e8f542c ≈736f6d227|同路径|
|1421 a392041f7|transport/v2rayhttp/client.go|M +2/−2|NewClient|改 e2f0a399c ≈736f6d227|同路径|
|1421 a392041f7|transport/v2rayhttp/server.go|M +2/−2|ServeHTTP|改 98e847506 ≈736f6d227|同路径|
|1421 a392041f7|transport/v2rayhttpupgrade/client.go|M +2/−2|NewClient|改 2c8be1ce8 ≈736f6d227|同路径|
|1421 a392041f7|transport/v2rayhttpupgrade/server.go|M +2/−2|ServeHTTP|同 2c8be1ce8 ≈736f6d227|同路径|
|1421 a392041f7|transport/v2raywebsocket/client.go|M +2/−2|NewClient|改 2c8be1ce8 ≈736f6d227|同路径|
|1421 a392041f7|transport/v2raywebsocket/server.go|M +2/−2|ServeHTTP|同 2c8be1ce8 ≈736f6d227|同路径|
|1422 0b2ee2b4f|constant/proxy.go|M +6/−0|ProxyDisplayName|改 ae97ff2fd ≈93ac25d89|同路径|
|1422 0b2ee2b4f|include/quic.go|M +0/−1||同 2c8be1ce8 ≈93ac25d89|同路径|
|1422 0b2ee2b4f|include/registry.go|M +2/−0|EndpointRegistry|改 ae97ff2fd ≈93ac25d89|同路径|
|1422 0b2ee2b4f|option/masque.go|A +121/−0|ResolvedVersion,MarshalJSON,UnmarshalJSONContext,DescribeSchema,Versions|改 c0a7b0242 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1422 0b2ee2b4f|protocol/http/inbound.go|M +3/−23|NewInbound,Start|改 1a4d6eb14 ≈93ac25d89|FIX-06 同路径|
|1422 0b2ee2b4f|protocol/http/outbound.go|M +2/−55|NewOutbound|改 98e847506 ≈93ac25d89|FIX-06 同路径|
|1422 0b2ee2b4f|protocol/http/quic/inbound_init.go|D +0/−111|init,SendDatagram,Close|离 2c8be1ce8 ≈93ac25d89|FIX-06 transport/http/forward.go|
|1422 0b2ee2b4f|protocol/masque/client.go|A +374/−0|NewClientEndpoint,Start,UpdateConfiguration,WriteInboundBuffers,InterfaceUpdated…|改 70c0e325e ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1422 0b2ee2b4f|protocol/masque/endpoint.go|A +122/−0|RegisterEndpoint,newDeviceOptions,newConnection,newPacketConnection,newDNSPacket…|改 5b83e79ed ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1422 0b2ee2b4f|protocol/masque/server.go|A +325/−0|NewServerEndpoint,resolve,Start,NewConnection,WriteInboundBuffers…|改 5b83e79ed ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1422 0b2ee2b4f|protocol/openconnect/client.go|M +14/−11|NewEndpoint,handleTunnelConfiguration,Start|改 70c0e325e ≈93ac25d89|同路径|
|1422 0b2ee2b4f|protocol/openvpn/client.go|M +18/−11|NewClientEndpoint,handleTunnelConfiguration,Start|改 70c0e325e ≈93ac25d89|同路径|
|1422 0b2ee2b4f|protocol/openvpn/server.go|M +14/−12|NewServerEndpoint,Start,writeRouteMisses|改 5b83e79ed ≈93ac25d89|同路径|
|1422 0b2ee2b4f|protocol/tailscale/port.go|M +1/−1|WritePackets|改 902c3ddfd ≈93ac25d89|FIX-08 同路径|
|1422 0b2ee2b4f|transport/device/device.go|A +194/−0|New,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|改 5b83e79ed ≈93ac25d89|同路径|
|1422 0b2ee2b4f|transport/device/stack.go|A +148/−0|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|改 5b83e79ed ≈93ac25d89|同路径|
|1422 0b2ee2b4f|transport/device/system.go|A +398/−0|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|改 5b83e79ed ≈93ac25d89|同路径|
|1422 0b2ee2b4f|transport/device/system_stack.go|A +116/−0|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|改 5b83e79ed ≈93ac25d89|同路径|
|1422 0b2ee2b4f|transport/http/capsule.go|M +39/−26|readVarint,ReadVarint,decodeVarint,DecodeVarint,varintLen…|改 5b83e79ed ≈93ac25d89|FIX-06 同路径|
|1422 0b2ee2b4f|transport/http/client.go|M +99/−72|NewClientWithTLS,NewClient,ResetConnections,connect,buildRequestHeader…|改 52822cc2e ≈93ac25d89|FIX-06 同路径|
|1422 0b2ee2b4f|transport/http/client_h2.go|M +1/−10|connectHTTP2,roundTripHTTP2|改 52822cc2e ≈93ac25d89|FIX-06 同路径|
|1422 0b2ee2b4f|transport/http/client_h3.go|M +13/−19|newHTTP3Client,openStream,DialContext,ListenPacket,OpenTunnel…|改 98e847506 ≈93ac25d89|FIX-06 同路径|
|1422 0b2ee2b4f|transport/http/connect_udp.go|M +3/−78|parseConnectUDPTarget,connectUDPURL,serveConnectUDP,connectUDPHTTP1,connectUDPHTTP2…|改 98e847506 ≈93ac25d89|FIX-06 同路径|
|1422 0b2ee2b4f|transport/http/forward.go|M +2/−2|serveForward|改 2c8be1ce8 ≈93ac25d89|FIX-06 同路径|
|1422 0b2ee2b4f|transport/http/server.go|M +33/−3|NewServer,ServeConnection,HTTP3Handler,ConfigureTLS,ListenHTTP3|改 02401a417 ≈93ac25d89|FIX-06 同路径|
|1422 0b2ee2b4f|transport/http/server_conn.go|M +28/−21|serveRequest,serveConnect,reject,rejectAndClose,writeReject|改 02401a417 ≈93ac25d89|FIX-06 同路径|
|1422 0b2ee2b4f|transport/http/server_h2.go|M +28/−17|ServeHTTP|改 df26ce6e5 ≈93ac25d89|FIX-06 同路径|
|1422 0b2ee2b4f|transport/http/server_h3.go|A +109/−0|init,SendDatagram,Close|改 4634b830c ≈93ac25d89|FIX-06 同路径|
|1422 0b2ee2b4f|transport/http/tunnel_client.go|A +170/−0|OpenTunnel,openTunnel,openTunnelHTTP1AndClose,openTunnelHTTP1,openTunnelHTTP2…|改 52822cc2e ≈93ac25d89|FIX-06 同路径|
|1422 0b2ee2b4f|transport/http/tunnel_server.go|A +160/−0|authenticate,upgradeTunnelHandler,Request,Source,Accept…|改 98e847506 ≈93ac25d89|FIX-06 同路径|
|1422 0b2ee2b4f|transport/masque/capsule.go|A +166/−0|Contains,parseAddresses,parseVersion,parseRoutes,appendAddress…|改 102b4f6ee ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1422 0b2ee2b4f|transport/masque/client.go|A +478/−0|NewClient,Start,Close,notifyStateLocked,loop…|改 5b83e79ed ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1422 0b2ee2b4f|transport/masque/icmp.go|A +59/−0|packetAddresses,isControlProtocol,decrementHopLimit,buildICMPError|同 102b4f6ee ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1422 0b2ee2b4f|transport/masque/pool.go|A +63/−0|newAddressPool,usable,allocate,release|改 102b4f6ee ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1422 0b2ee2b4f|transport/masque/server.go|A +432/−0|NewServer,NewTunnelRequest,releaseSession,lookup,Contains…|改 5b83e79ed ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1422 0b2ee2b4f|transport/masque/session.go|A +250/−0|newSession,run,loopDatagram,loopSend,loopCapsule…|改 5b83e79ed ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1422 0b2ee2b4f|transport/masque/template.go|A +237/−0|ParseTemplate,Expand,Match,parseTarget|同 102b4f6ee ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1422 0b2ee2b4f|transport/openconnect/configuration.go|A +42/−0|import,const|改 5b83e79ed ≈93ac25d89|同路径|
|1422 0b2ee2b4f|transport/openconnect/device.go|D +0/−220|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离 8468b5a28 ≈93ac25d89|未定位|
|1422 0b2ee2b4f|transport/openconnect/device_stack.go|D +0/−147|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离 10b0c6df0 ≈93ac25d89|未定位|
|1422 0b2ee2b4f|transport/openconnect/device_system.go|D +0/−379|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 8468b5a28 ≈93ac25d89|未定位|
|1422 0b2ee2b4f|transport/openconnect/device_system_stack.go|D +0/−116|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 8468b5a28 ≈93ac25d89|未定位|
|1422 0b2ee2b4f|transport/openvpn/configuration.go|A +37/−0|const|改 5b83e79ed ≈93ac25d89|同路径|
|1422 0b2ee2b4f|transport/openvpn/device.go|D +0/−228|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离 8468b5a28 ≈93ac25d89|未定位|
|1422 0b2ee2b4f|transport/openvpn/device_stack.go|D +0/−156|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离 c07264ab1 ≈93ac25d89|未定位|
|1422 0b2ee2b4f|transport/openvpn/device_system.go|D +0/−400|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 8468b5a28 ≈93ac25d89|未定位|
|1422 0b2ee2b4f|transport/openvpn/device_system_stack.go|D +0/−117|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 8468b5a28 ≈93ac25d89|未定位|
|1422 0b2ee2b4f|transport/wireguard/port.go|M +1/−1|WritePackets|离 902c3ddfd ≈93ac25d89|ARCH-01/FIX-01 同路径|
|1423 74dfc6182|common/httpclient/apple_transport_darwin.go|M +73/−40|verifyApplePinnedPublicKeySHA256,splitApplePinnedHashes,box_apple_http_verify_public_key_sha256,verifyApplePinnedCertificate,box_apple_http_verify_pinned_certificate…|改 0a2101b86 ≈d1979042c|ARCH-06 同路径|
|1423 74dfc6182|common/httpclient/apple_transport_darwin.h|M +7/−3||同 9a8935de4 ≈d1979042c|ARCH-06 同路径|
|1423 74dfc6182|common/tls/apple_client_platform.go|M +2/−2|ClientHandshake|同 9a8935de4 ≈d1979042c|LXPORT-04 同路径|
|1423 74dfc6182|common/tls/reality_server.go|M +1/−0|NewRealityServer|改 9a8935de4 ≈d1979042c|LXPORT-04 同路径|
|1423 74dfc6182|common/tls/std_client.go|M +18/−15|newSTDClient,verifyConnection,VerifyPublicKeySHA256,VerifyPinnedCertificate|改 9a8935de4 ≈d1979042c|LXPORT-04 同路径|
|1423 74dfc6182|common/tls/std_server.go|M +9/−8|NewSTDServer|改 89a10bd48 ≈d1979042c|LXPORT-04 同路径|
|1423 74dfc6182|common/tls/system_client.go|M +2/−2|ValidateSystemTLSOptions|改 9a8935de4 ≈d1979042c|LXPORT-04 同路径|
|1423 74dfc6182|common/tls/system_client_engine.go|M +4/−1|clone,newSystemTLSConfig|改 9a8935de4 ≈d1979042c|LXPORT-04 同路径|
|1423 74dfc6182|common/tls/utls_client.go|M +3/−3|newUTLSClient|改 2f30a5213 ≈d1979042c|LXPORT-04 同路径|
|1423 74dfc6182|common/tls/windows_client.go|M +2/−2|ClientHandshake|改 9a8935de4 ≈d1979042c|LXPORT-04 同路径|
|1423 74dfc6182|option/tls.go|M +2/−0||改 b77db732d ≈d1979042c|同路径|
|1424 52822cc2e|transport/http/client.go|M +1/−0|New|改 98e847506 ≈fdbdb5cad|FIX-06 同路径|
|1424 52822cc2e|transport/http/client_h2.go|M +5/−10|acquireHTTP2,roundTripHTTP2|改 98e847506 ≈fdbdb5cad|FIX-06 同路径|
|1424 52822cc2e|transport/http/client_h2_legacy.go|A +34/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip|离 e2f0a399c ≈fdbdb5cad|FIX-06 同路径|
|1424 52822cc2e|transport/http/client_h2_wrap.go|A +47/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip,http2RoundTrip…|离 98e847506 ≈fdbdb5cad|FIX-06 同路径|
|1424 52822cc2e|transport/http/extended_connect.go|D +0/−14|init|离 2c8be1ce8 ≈fdbdb5cad|FIX-06 transport/http/client.go|
|1424 52822cc2e|transport/http/extended_connect_legacy.go|A +18/−0|init|改 fc9063b44 ≈fdbdb5cad|FIX-06 同路径|
|1424 52822cc2e|transport/http/extended_connect_wrap_badlinkname.go|A +17/−0|init|改 fc9063b44 ≈fdbdb5cad|FIX-06 transport/http/client.go|
|1424 52822cc2e|transport/http/extended_connect_wrap_stub.go|A +5/−0||离 fc9063b44 ≈fdbdb5cad|FIX-06 transport/http/client.go|
|1424 52822cc2e|transport/http/tunnel_client.go|M +4/−1|openTunnel|改 98e847506 ≈fdbdb5cad|FIX-06 同路径|
|1426 a63b3009c|adapter/network.go|M +2/−0|RegisterBridgeInterface,BridgeInterfaces|改 662c4f7b9 ≈3b5ae7770|同路径|
|1426 a63b3009c|experimental/libbox/redirect.go|M +3/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 4efe756f7 ≈3b5ae7770|MEM-07 同路径|
|1426 a63b3009c|protocol/bridge/backend_linux.go|M +49/−99|newBackend,Start,start,startPlatform,batchReadLoop…|改 948dc58dd ≈3b5ae7770|同路径|
|1426 a63b3009c|protocol/bridge/netfilter_linux.go|M +149/−21|cleanupBridgeIptablesTable,setupBridgeFamily,removeBridgeFamily,bridgeFamilyRoute,bridgeFamilyRules…|改 948dc58dd ≈3b5ae7770|同路径|
|1426 a63b3009c|protocol/bridge/service_linux.go|M +23/−66|start,syncEgressFamilyLocked,Close|改 948dc58dd ≈3b5ae7770|同路径|
|1426 a63b3009c|protocol/tun/inbound.go|M +1/−0|Start|改 55b0591c3 ≈3b5ae7770|ARCH-02 同路径|
|1426 a63b3009c|route/network.go|M +16/−0|AutoRedirectOutputMark,RegisterBridgeInterface,BridgeInterfaces|改 55b0591c3 ≈3b5ae7770|JJB-ARCH-03 同路径|
|1427 3a350c2d9|cmd/internal/tun_bench/main.go|D +0/−284|main,main0,runTests,testOnce,Write|离 6fd308120 ≈83780b4a1|未定位|
|1427 3a350c2d9|cmd/sing-box/cmd_geoip_export.go|M +9/−2|geoipExport|改 4634b830c ≈83780b4a1|同路径|
|1427 3a350c2d9|common/srs/binary.go|M +9/−15|readDefaultRule,writeRuleItemUint16,writeRuleItemCIDR|改 df26ce6e5 ≈83780b4a1|同路径|
|1427 3a350c2d9|option/rule.go|M +2/−2||改 662c4f7b9 ≈83780b4a1|同路径|
|1427 3a350c2d9|option/rule_dns.go|M +2/−2||改 662c4f7b9 ≈83780b4a1|同路径|
|1427 3a350c2d9|option/rule_set.go|M +2/−2||改 35a4b1842 ≈83780b4a1|同路径|
|1427 3a350c2d9|route/rule/rule_item_cidr.go|M +12/−19|NewIPCIDRItem|同 35a4b1842 ≈83780b4a1|JJB-ARCH-03 同路径|
|1427 3a350c2d9|schema/generator.go|M +8/−13|FlattenStruct,taggedFieldNode|同 bc74b2031 ≈83780b4a1|同路径|
|1428 662c4f7b9|adapter/dns.go|M +6/−0|ServerAddresses,SearchDomains|改 bb07e234d ≈012bf35a2|同路径|
|1428 662c4f7b9|adapter/network.go|M +6/−5|NormalizeWIFIBSSID|改 55b0591c3 ≈012bf35a2|同路径|
|1428 662c4f7b9|dns/transport/dhcp/dhcp.go|M +41/−6|RegisterTransport,Reset,ServerAddresses,SearchDomains,exchangeCold…|改 f1e070785 ≈012bf35a2|FIX-04 同路径|
|1428 662c4f7b9|dns/transport/local/local.go|M +18/−0|useSystemResolver,ServerAddresses,SearchDomains|改 47bcefd3f ≈012bf35a2|FIX-04 同路径|
|1428 662c4f7b9|dns/transport/local/local_resolved.go|M +2/−0|ServerAddresses|改 f1e070785 ≈012bf35a2|FIX-04 同路径|
|1428 662c4f7b9|dns/transport/local/local_resolved_linux.go|M +14/−4|Environment,ServerAddresses,createResolvedServerSet|改 f1e070785 ≈012bf35a2|FIX-04 同路径|
|1428 662c4f7b9|experimental/libbox/dns.go|M +30/−0|PreferredDomain,ServerAddresses,SearchDomains|改 f1e070785 ≈012bf35a2|MEM-07 同路径|
|1428 662c4f7b9|experimental/libbox/platform.go|M +5/−4||改 1aff3367c ≈012bf35a2|MEM-07 同路径|
|1428 662c4f7b9|experimental/libbox/service.go|M +3/−2|NetworkInterfaces|改 1aff3367c ≈012bf35a2|MEM-07 同路径|
|1428 662c4f7b9|option/rule.go|M +2/−0||改 d165e8afa ≈012bf35a2|同路径|
|1428 662c4f7b9|option/rule_dns.go|M +2/−0||改 71f8737c7 ≈012bf35a2|同路径|
|1428 662c4f7b9|protocol/openconnect/dns_transport.go|M +22/−0|Start,updateConfiguration,Reset,ServerAddresses,SearchDomains…|改 f08597acf ≈012bf35a2|同路径|
|1428 662c4f7b9|protocol/openvpn/dns_transport.go|M +24/−0|Start,updateResolvers,failResolverUpdate,Raw,ServerAddresses…|改 f08597acf ≈012bf35a2|同路径|
|1428 662c4f7b9|protocol/tailscale/dns_transport.go|M +29/−0|Start,updateDNSServers,Raw,ServerAddresses,SearchDomains…|改 2f30a5213 ≈012bf35a2|FIX-08 同路径|
|1428 662c4f7b9|route/rule/rule_default.go|M +10/−0|NewDefaultRule|改 bb07e234d ≈012bf35a2|JJB-ARCH-03 同路径|
|1428 662c4f7b9|route/rule/rule_dns.go|M +10/−0|NewDefaultDNSRule|改 bb07e234d ≈012bf35a2|JJB-ARCH-03 同路径|
|1428 662c4f7b9|route/rule/rule_item_dns_search_domain.go|A +72/−0|NewDNSSearchDomainItem,Start,Match,String|同 bb07e234d ≈012bf35a2|JJB-ARCH-03 同路径|
|1428 662c4f7b9|route/rule/rule_item_dns_server_address.go|A +78/−0|NewDNSServerAddressItem,Start,Match,String|同 bb07e234d ≈012bf35a2|JJB-ARCH-03 同路径|
|1428 662c4f7b9|service/resolved/transport.go|M +42/−0|Environment,ServerAddresses,SearchDomains|改 47bcefd3f ≈012bf35a2|同路径|
|1429 70c0e325e|protocol/masque/client.go|M +3/−1|OnDemand|改 5b83e79ed ≈42566a5bf|ARCH-03/FIX-07 同路径|
|1429 70c0e325e|protocol/openconnect/client.go|M +3/−1|OnDemand|改 5b83e79ed ≈42566a5bf|同路径|
|1429 70c0e325e|protocol/openvpn/client.go|M +3/−1|OnDemand|改 5b83e79ed ≈42566a5bf|同路径|
|1429 70c0e325e|protocol/tailscale/endpoint.go|M +9/−3|SetKeepIdleConnections,awaitRunning|改 22b67df3d ≈42566a5bf|FIX-08 同路径|
|1429 70c0e325e|transport/wireguard/endpoint.go|M +1/−1|SetIdle|离 5b83e79ed ≈42566a5bf|ARCH-01/FIX-01 同路径|
|1431 5b83e79ed|protocol/bridge/backend_darwin.go|M +15/−23|WritePackets,batchReadLoop|改 ee76c985c ≈79039a22f|同路径|
|1431 5b83e79ed|protocol/masque/client.go|M +5/−1|WriteInboundBuffers,FrontHeadroom,WritePackets|改 902c3ddfd ≈79039a22f|ARCH-03/FIX-07 同路径|
|1431 5b83e79ed|protocol/masque/endpoint.go|M +14/−14|newDeviceOptions|改 55b0591c3 ≈79039a22f|ARCH-03/FIX-07 同路径|
|1431 5b83e79ed|protocol/masque/server.go|M +15/−1|NewServerEndpoint,WriteInboundBuffers,FrontHeadroom,NewOutboundQueue,WritePackets|改 902c3ddfd ≈79039a22f|ARCH-03/FIX-07 同路径|
|1431 5b83e79ed|protocol/openconnect/client.go|M +15/−14|NewEndpoint|改 902c3ddfd ≈79039a22f|同路径|
|1431 5b83e79ed|protocol/openvpn/client.go|M +19/−15|NewClientEndpoint,buildClientDataChannelOptions|改 902c3ddfd ≈79039a22f|同路径|
|1431 5b83e79ed|protocol/openvpn/server.go|M +40/−30|NewServerEndpoint,Start,buildServerOptions,buildStaticKeyServerOptions,WritePackets…|改 902c3ddfd ≈79039a22f|同路径|
|1431 5b83e79ed|transport/device/device.go|M +38/−28|newStack,processInboundBuffers,DetachReturn,ReturnPath,FrontHeadroom|改 902c3ddfd ≈79039a22f|同路径|
|1431 5b83e79ed|transport/device/stack.go|M +15/−5|PortMTU,NewOutboundQueue|改 902c3ddfd ≈79039a22f|同路径|
|1431 5b83e79ed|transport/device/system.go|M +32/−25|newSystemDevice,readLoop,readLoopLinux,blockIPv6Enabled,FrontHeadroom|改 902c3ddfd ≈79039a22f|同路径|
|1431 5b83e79ed|transport/device/system_stack.go|M +5/−0|packetDestination,NewOutboundQueue|改 9f644f9a0 ≈79039a22f|同路径|
|1431 5b83e79ed|transport/http/capsule.go|M +31/−0|WriteDatagramCapsule,WriteDatagramCapsules|改 98e847506 ≈79039a22f|FIX-06 同路径|
|1431 5b83e79ed|transport/masque/client.go|M +12/−11|connect,WritePacketBuffers,handlePacket,handlePacketTooBig|改 9f644f9a0 ≈79039a22f|ARCH-03/FIX-07 同路径|
|1431 5b83e79ed|transport/masque/server.go|M +62/−18|NewTunnelRequest,releaseSession,lookup,route,RouteOutbound…|改 9f644f9a0 ≈79039a22f|ARCH-03/FIX-07 同路径|
|1431 5b83e79ed|transport/masque/session.go|M +54/−77|newSession,run,loopDatagram,loopSend,readDatagramCapsule…|改 c0a7b0242 ≈79039a22f|ARCH-03/FIX-07 同路径|
|1431 5b83e79ed|transport/openconnect/configuration.go|M +1/−6||同 102b4f6ee ≈79039a22f|同路径|
|1431 5b83e79ed|transport/openvpn/configuration.go|M +1/−4||同 102b4f6ee ≈79039a22f|同路径|
|1431 5b83e79ed|transport/wireguard/device.go|M +1/−1|SetDevice|离 902c3ddfd ≈79039a22f|ARCH-01/FIX-01 同路径|
|1431 5b83e79ed|transport/wireguard/device_peer_router.go|A +122/−0|newPeerRouter,setPeers,route,writeUnrouted,close…|离 ee76c985c ≈79039a22f|ARCH-01/FIX-01 同路径|
|1431 5b83e79ed|transport/wireguard/device_stack.go|M +15/−10|newStackDevice,Inet6Address,SetDevice,File,Write…|离 902c3ddfd ≈79039a22f|ARCH-01/FIX-01 同路径|
|1431 5b83e79ed|transport/wireguard/device_system.go|M +1/−1|Inet6Address,SetDevice|离 902c3ddfd ≈79039a22f|ARCH-01/FIX-01 同路径|
|1431 5b83e79ed|transport/wireguard/device_system_stack.go|M +13/−35|newSystemStackDevice,SetDevice,Write,isLocalDestination,inputPackets|离 8468b5a28 ≈79039a22f|ARCH-01/FIX-01 同路径|
|1431 5b83e79ed|transport/wireguard/endpoint.go|M +16/−13|NewEndpoint,Start|离 4a332308a ≈79039a22f|ARCH-01/FIX-01 同路径|
|1432 df26ce6e5|common/srs/binary.go|M +9/−2|writeRule,writeDefaultRule,writeLogicalRule|改 4634b830c ≈367438220|同路径|
|1432 df26ce6e5|protocol/tailscale/tailcat_derp.go|M +12/−2|resolve|改 e4081db13 ≈367438220|FIX-08 同路径|
|1432 df26ce6e5|transport/http/server_h2.go|M +2/−2|serveForward|改 98e847506 ≈367438220|FIX-06 同路径|
|1434 902c3ddfd|common/kernelports/pool.go|A +47/−0|ranges,PortSelectorRanges,ExpandSelectorRanges,Contains,ReleaseSelector|同 248cbc9fa ≈dbc7a42e7|同路径|
|1434 902c3ddfd|common/kernelports/pool_darwin.go|A +17/−0|ephemeralRange|同 248cbc9fa ≈dbc7a42e7|同路径|
|1434 902c3ddfd|common/kernelports/pool_linux.go|A +29/−0|ephemeralRange|同 248cbc9fa ≈dbc7a42e7|同路径|
|1434 902c3ddfd|common/kernelports/pool_unix.go|A +87/−0|New,Acquire,ReserveSelector,Close|同 248cbc9fa ≈dbc7a42e7|同路径|
|1434 902c3ddfd|common/kernelports/pool_unix_other.go|A +7/−0|ephemeralRange|同 248cbc9fa ≈dbc7a42e7|同路径|
|1434 902c3ddfd|common/kernelports/pool_windows.go|A +121/−0|New,Acquire,ReserveSelector,Close|同 248cbc9fa ≈dbc7a42e7|同路径|
|1434 902c3ddfd|protocol/bridge/backend_windows.go|M +99/−31|start,egressLabel,acquireReservations,selectorRanges,PortSelectorRanges…|同 248cbc9fa ≈dbc7a42e7|同路径|
|1434 902c3ddfd|protocol/bridge/outbound.go|M +2/−5|PortMTU,PortSelectorRange,UpstreamPort|同 248cbc9fa ≈dbc7a42e7|同路径|
|1434 902c3ddfd|protocol/bridge/reservation_windows.go|D +0/−73|acquirePortReservation,Close|离 248cbc9fa ≈dbc7a42e7|未定位|
|1434 902c3ddfd|protocol/masque/client.go|M +4/−0|PortMTU,UpstreamPort|改 9f644f9a0 ≈dbc7a42e7|ARCH-03/FIX-07 同路径|
|1434 902c3ddfd|protocol/masque/server.go|M +4/−0|PortMTU,UpstreamPort|改 9f644f9a0 ≈dbc7a42e7|ARCH-03/FIX-07 同路径|
|1434 902c3ddfd|protocol/openconnect/client.go|M +4/−0|PortMTU,UpstreamPort|改 55b0591c3 ≈dbc7a42e7|同路径|
|1434 902c3ddfd|protocol/openvpn/client.go|M +4/−0|PortMTU,UpstreamPort|改 55b0591c3 ≈dbc7a42e7|同路径|
|1434 902c3ddfd|protocol/openvpn/server.go|M +4/−0|PortMTU,UpstreamPort|改 55b0591c3 ≈dbc7a42e7|同路径|
|1434 902c3ddfd|protocol/tailscale/port.go|M +7/−0|PortMTU,UpstreamPort|改 55b0591c3 ≈dbc7a42e7|FIX-08 同路径|
|1434 902c3ddfd|protocol/wireguard/endpoint.go|M +4/−0|PortMTU,UpstreamPort|改 55b0591c3 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|1434 902c3ddfd|route/route.go|M +1/−1|preMatchFlow|改 55b0591c3 ≈dbc7a42e7|JJB-ARCH-03 同路径|
|1434 902c3ddfd|transport/device/device.go|M +1/−0|UpstreamPort|改 9f644f9a0 ≈dbc7a42e7|同路径|
|1434 902c3ddfd|transport/device/stack.go|M +4/−0|PortMTU,UpstreamPort|改 9f644f9a0 ≈dbc7a42e7|同路径|
|1434 902c3ddfd|transport/device/system.go|M +29/−5|Start,PortMTU,UpstreamPort|改 102b4f6ee ≈dbc7a42e7|同路径|
|1434 902c3ddfd|transport/wireguard/device.go|M +1/−0|UpstreamPort|离 10b0c6df0 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|1434 902c3ddfd|transport/wireguard/device_stack.go|M +4/−0|Inet6Address,UpstreamPort|离 685c6f823 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|1434 902c3ddfd|transport/wireguard/device_system.go|M +22/−0|SetDevice,UpstreamPort,Start,Close|离 e4081db13 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|1434 902c3ddfd|transport/wireguard/port.go|M +4/−0|PortMTU,UpstreamPort|离 4a332308a ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|1435 47bcefd3f|dns/transport/dhcp/dhcp_shared.go|M +5/−19|newNameExchanger,nameList,avoidDNS|同 ee7ab3656 ≈4dac486d5|FIX-04 同路径|
|1435 47bcefd3f|dns/transport/exchange_strategy.go|M +7/−0|restoreOriginalQuestion,ValidateQuestionName|改 f08597acf ≈4dac486d5|FIX-04 同路径|
|1435 47bcefd3f|dns/transport/local/local.go|M +1/−1|ExchangeAsync|改 f1e070785 ≈4dac486d5|FIX-04 同路径|
|1435 47bcefd3f|dns/transport/local/local_shared.go|M +11/−24|serverSetFor,exchangeAsync,newNameExchanger|同 ee7ab3656 ≈4dac486d5|FIX-04 同路径|
|1435 47bcefd3f|dns/transport/local/systemconfig/config.go|M +2/−46|Equal,ServerOffset,NameList,avoidDNS|同 ee7ab3656 ≈4dac486d5|FIX-04 同路径|
|1435 47bcefd3f|dns/transport/local/systemconfig/source_resolv.go|M +0/−6|Close,readResolvConfig|同 ee7ab3656 ≈4dac486d5|FIX-04 同路径|
|1435 47bcefd3f|dns/transport/local/systemconfig/source_windows.go|M +0/−1|Close|同 ee7ab3656 ≈4dac486d5|FIX-04 同路径|
|1435 47bcefd3f|option/resolved.go|M +0/−1||同 bc74b2031 ≈4dac486d5|同路径|
|1435 47bcefd3f|service/resolved/service.go|M +0/−53|onNetworkUpdate,nameList,avoidDNS|同 ee7ab3656 ≈4dac486d5|同路径|
|1435 47bcefd3f|service/resolved/transport.go|M +9/−32|NewTransport,ExchangeAsync,newNameExchanger|同 bb07e234d ≈4dac486d5|同路径|
|1436 9f644f9a0|protocol/masque/client.go|M +10/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 55b0591c3 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|1436 9f644f9a0|protocol/masque/server.go|M +6/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 55b0591c3 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|1436 9f644f9a0|transport/device/device.go|M +1/−0|WaitWriteInboundBuffers|改 102b4f6ee ≈a33e0f51c|同路径|
|1436 9f644f9a0|transport/device/stack.go|M +8/−0|WriteInboundBuffers,WaitWriteInboundBuffers,writeBuffers,waitWriteBuffers|改 bcda2a66d ≈a33e0f51c|同路径|
|1436 9f644f9a0|transport/device/system_stack.go|M +12/−4|UpdateConfiguration,writeBuffers,WaitWriteInboundBuffers|改 102b4f6ee ≈a33e0f51c|同路径|
|1436 9f644f9a0|transport/masque/client.go|M +2/−1|handlePacket|改 98e847506 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|1436 9f644f9a0|transport/masque/server.go|M +2/−1|handlePacket|改 102b4f6ee ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|1441 55b0591c3|adapter/host.go|A +92/−0|JudgeHostFlow,flowNetworkName,NewFlowLogger,AttachFlow,CountForward…|改 54ce02ac8 ≈3c5858f69|同路径|
|1441 55b0591c3|adapter/network.go|M +2/−0|RegisterHostPort,HostPort|改 e1144d856 ≈3c5858f69|同路径|
|1441 55b0591c3|adapter/router.go|M +2/−10|flowNetworkName|改 5f61e4bfc ≈3c5858f69|同路径|
|1441 55b0591c3|protocol/masque/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 c0a7b0242 ≈3c5858f69|ARCH-03/FIX-07 同路径|
|1441 55b0591c3|protocol/masque/endpoint.go|M +9/−4|RegisterEndpoint,newDNSPacket,judgeFlow|改 102b4f6ee ≈3c5858f69|ARCH-03/FIX-07 同路径|
|1441 55b0591c3|protocol/masque/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 102b4f6ee ≈3c5858f69|ARCH-03/FIX-07 同路径|
|1441 55b0591c3|protocol/openconnect/client.go|M +3/−1|NewEndpoint,DetachReturn|改 d667b3cac ≈3c5858f69|同路径|
|1441 55b0591c3|protocol/openconnect/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenConnectFlow,judgeFlow|同 c07264ab1 ≈3c5858f69|同路径|
|1441 55b0591c3|protocol/openvpn/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 c07264ab1 ≈459c5b6a0|同路径|
|1441 55b0591c3|protocol/openvpn/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenVPNFlow,judgeFlow|改 323ce3f75 ≈459c5b6a0|同路径|
|1441 55b0591c3|protocol/openvpn/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 c07264ab1 ≈459c5b6a0|同路径|
|1441 55b0591c3|protocol/tailscale/port.go|M +4/−1|JudgeFlow|改 c07264ab1 ≈3c5858f69|FIX-08 同路径|
|1441 55b0591c3|protocol/tun/inbound.go|M +3/−0|Start|改 4738f938a ≈3c5858f69|ARCH-02 同路径|
|1441 55b0591c3|protocol/wireguard/endpoint.go|M +8/−1|NewEndpoint,JudgeFlow|改 2f11bfb0c ≈3c5858f69|ARCH-01/FIX-01 同路径|
|1441 55b0591c3|route/flow_tracker.go|M +0/−58|newFlowLogger,AttachFlow,CountForward,CountReverse,FlowEstablished…|同 54ce02ac8 ≈3c5858f69|JJB-ARCH-03 同路径|
|1441 55b0591c3|route/network.go|M +12/−0|AutoRedirectOutputMark,RegisterHostPort,HostPort|改 e1144d856 ≈3c5858f69|JJB-ARCH-03 同路径|
|1441 55b0591c3|route/route.go|M +1/−1|preMatchFlow|改 98e847506 ≈3c5858f69|JJB-ARCH-03 同路径|
|1442 bcda2a66d|transport/device/stack.go|M +36/−20|UpdateConfiguration,waitWriteBuffers,DialContext,ListenPacket,bindAddress…|改 102b4f6ee ≈8021ee671|同路径|
|1443 c26dec1c8|protocol/tun/redirect_platform_linux.go|M +1/−1|Close|改 da4910823 ≈afdcc3c70|ARCH-02 同路径|
|1445 a64291e56|experimental/libbox/redirect_linux.go|M +3/−0|NewConnectionEx,NewDNSPacket|改 1aff3367c ≈a359c6f2b|MEM-07 同路径|
|1446 98e847506|common/httpclient/helpers.go|M +7/−12|requestReplayable,cloneRequestForRetry,mustGetBody|改 0a2101b86 ≈dee9d168e|ARCH-06 同路径|
|1446 98e847506|common/httpclient/http2_fallback_transport.go|M +5/−1|roundTrip|离 2f30a5213 ≈b4311f4d3|ARCH-06 同路径|
|1446 98e847506|common/httpclient/http3_transport.go|M +40/−21|newHTTP3FallbackTransport,roundTripHTTP3,roundTripHTTP3Race|改 98b1d2a8f ≈dee9d168e|ARCH-06 同路径|
|1446 98e847506|protocol/http/outbound.go|M +12/−1|RegisterOutbound,InterfaceUpdated,SetKeepIdleConnections,CloseIdleConnections|改 2c8be1ce8 ≈b4311f4d3|FIX-06 同路径|
|1446 98e847506|route/route.go|M +3/−4|routePacketConnection|改 ce98f86de ≈b4311f4d3|JJB-ARCH-03 同路径|
|1446 98e847506|transport/http/capsule.go|M +25/−23|Unwrap,newHTTP3PacketConn,ReadPacket,SetDeadline,SetWriteDeadline…|同 2c8be1ce8 ≈b4311f4d3|FIX-06 同路径|
|1446 98e847506|transport/http/client.go|M +60/−31|NewClientWithTLS,NewClient,DialContext,ResetConnections,SetKeepIdleConnections…|改 e2f0a399c ≈b4311f4d3|FIX-06 同路径|
|1446 98e847506|transport/http/client_h2.go|M +85/−22|acquireHTTP2,dialHTTP2,releaseHTTP2,connectHTTP2,roundTripHTTP2…|改 e2f0a399c ≈b4311f4d3|FIX-06 同路径|
|1446 98e847506|transport/http/client_h2_wrap.go|M +25/−14|reserveNewRequest,http2RoundTrip,http2TransportInit,netHTTPClientConnRoundTrip,transportHTTP2NewClientConn|离 8bcc5d64d ≈b4311f4d3|FIX-06 同路径|
|1446 98e847506|transport/http/client_h3.go|M +162/−60|newHTTP3Client,acquire,dialConn,openStream,release…|改 4634b830c ≈b4311f4d3|FIX-06 同路径|
|1446 98e847506|transport/http/connect_udp.go|M +2/−2|serveConnectUDP|改 2c8be1ce8 ≈b4311f4d3|FIX-06 同路径|
|1446 98e847506|transport/http/server_h2.go|M +2/−2|serveConnect|改 b4b37c340 ≈b4311f4d3|FIX-06 同路径|
|1446 98e847506|transport/http/stream_conn.go|M +5/−1|CloseWrite|离 e2f0a399c ≈b4311f4d3|FIX-06 同路径|
|1446 98e847506|transport/http/tunnel_client.go|M +14/−8|OpenTunnel,openTunnel,openTunnelHTTP1,openTunnelHTTP2|改 e2f0a399c ≈b4311f4d3|FIX-06 同路径|
|1446 98e847506|transport/http/tunnel_server.go|M +2/−2|Accept|改 102b4f6ee ≈b4311f4d3|FIX-06 同路径|
|1446 98e847506|transport/masque/client.go|M +2/−5|connect,Suspend,Resume|改 c0a7b0242 ≈b4311f4d3|ARCH-03/FIX-07 同路径|
|1446 98e847506|transport/v2rayhttp/conn.go|M +49/−11|NeedAdditionalReadDeadline,Close,Write,WriteBuffer|改 e2f0a399c ≈b4311f4d3|同路径|
|1446 98e847506|transport/v2rayhttp/server.go|M +2/−2|ServeHTTP|改 e3e8f542c ≈b4311f4d3|同路径|
|1447 234bc5a4f|common/ipset/set.go|M +3/−0|Ranges6|同 35a4b1842 ≈f77dc9511|同路径|
|1447 234bc5a4f|route/router.go|M +9/−1|Start|改 5f61e4bfc ≈f77dc9511|JJB-ARCH-03 同路径|
|1447 234bc5a4f|route/rule/rule_set_local.go|M +5/−1|reloadFile|同 35a4b1842 ≈f77dc9511|JJB-ARCH-03 同路径|
|1447 234bc5a4f|route/rule/rule_set_mmap_ios.go|M +13/−17|mmapRuleSet,writeAndMmapRuleSet|同 35a4b1842 ≈f77dc9511|JJB-ARCH-03 同路径|
|1447 234bc5a4f|route/rule/rule_set_mmap_stub.go|M +2/−2|mmapRuleSet|同 35a4b1842 ≈f77dc9511|JJB-ARCH-03 同路径|
|1447 234bc5a4f|route/rule/rule_set_remote.go|M +5/−1|loadBytes|改 35a4b1842 ≈f77dc9511|JJB-ARCH-03 同路径|
|1448 f1e070785|dns/transport/dhcp/dhcp.go|M +2/−9|Reset|改 2356caa84 ≈9a23309c8|FIX-04 同路径|
|1448 f1e070785|dns/transport/local/local.go|M +11/−1|useSystemResolver,ServerAddresses|同 bb07e234d ≈9a23309c8|FIX-04 同路径|
|1448 f1e070785|dns/transport/local/local_resolved.go|M +1/−0|SearchDomains|同 bb07e234d ≈9a23309c8|FIX-04 同路径|
|1448 f1e070785|dns/transport/local/local_resolved_linux.go|M +12/−3|ServerAddresses,SearchDomains,createResolvedServerSet|同 bb07e234d ≈9a23309c8|FIX-04 同路径|
|1448 f1e070785|experimental/libbox/dns.go|M +11/−2|SearchDomains,Environment,normalizeSearchDomains|改 bb07e234d ≈9a23309c8|MEM-07 同路径|
|1448 f1e070785|route/reference.go|M +6/−0|NewReferenceManager|改 22b67df3d ≈9a23309c8|ARCH-05 同路径|
|1448 f1e070785|route/reference_rule.go|M +36/−0|collectRuleReferences,collectDNSRuleReferences,appendRuleTransports,appendDNSRuleTransports|改 b639afdff ≈9a23309c8|ARCH-05 同路径|
|1449 22b67df3d|protocol/tailscale/endpoint.go|M +12/−6|OnDemand,requestResume,suspendLocked,awaitRunning|改 81e59290b ≈b12821dcb|FIX-08 同路径|
|1449 22b67df3d|route/reference.go|M +4/−0|applyKeepIdle|改 d667b3cac ≈b12821dcb|ARCH-05 同路径|
|1451 685c6f823|transport/wireguard/device_stack.go|M +0/−2|DialContext|离 e4081db13 ≈9289671ca|ARCH-01/FIX-01 同路径|
|1452 02401a417|transport/http/server.go|M +1/−1|ServeConnection|同 2c8be1ce8 ≈978dd58b1|FIX-06 同路径|
|1452 02401a417|transport/http/server_conn.go|M +15/−10|reject,rejectAndClose,writeReject|同 2c8be1ce8 ≈978dd58b1|FIX-06 同路径|
|1453 4738f938a|protocol/tun/inbound.go|M +1/−1|NewInbound|改 4efe756f7 ≈dcd73f7a8|ARCH-02 同路径|
|1455 7927c4551|common/listener/listener_udp.go|M +0/−15|ListenUDPWithConfig,DialContext|改 6fbd5c6c1 ≈e19fce5d7|同路径|
|1457 4634b830c|cmd/sing-box/cmd_geoip_export.go|M +1/−2|geoipExport|同 6fd308120 ≈4890364d6|同路径|
|1457 4634b830c|common/srs/binary.go|M +2/−2|readDefaultRule|同 bc74b2031 ≈4890364d6|同路径|
|1457 4634b830c|transport/http/client_h3.go|M +1/−2|SendDatagram|改 98b1d2a8f ≈4890364d6|FIX-06 同路径|
|1457 4634b830c|transport/http/server_h3.go|M +1/−2|SendDatagram|改 98b1d2a8f ≈4890364d6|FIX-06 同路径|
|1459 b4b37c340|transport/http/server_h2.go|M +4/−3|serveConnect|改 b38d323d2 ≈69a243837|FIX-06 同路径|
|1460 e4081db13|protocol/tailscale/tailcat_derp.go|M +2/−2|newTailcatDERP|改 bd358c670 ≈92ea9a04f|FIX-08 同路径|
|1460 e4081db13|protocol/tailscale/tailcat_node.go|M +4/−4|start,userName,onDERPRecv,onMeow,loopMeow|改 bd358c670 ≈92ea9a04f|FIX-08 同路径|
|1460 e4081db13|protocol/tailscale/taildrop.go|M +4/−3|IsSelfUntagged,PeerCaps,HasCapability,Self,CapMap…|改 10b0c6df0 ≈92ea9a04f|FIX-08 同路径|
|1460 e4081db13|protocol/tailscale/taildrop_send.go|M +6/−4|SendTaildropFile,taildropTargets|改 10b0c6df0 ≈92ea9a04f|FIX-08 同路径|
|1460 e4081db13|protocol/tailscale/tun_device_unix.go|M +37/−28|File,Read|离 10b0c6df0 ≈92ea9a04f|FIX-08 同路径|
|1460 e4081db13|protocol/tailscale/tun_device_windows.go|M +2/−2|File,Read|离 10b0c6df0 ≈92ea9a04f|FIX-08 同路径|
|1460 e4081db13|transport/wireguard/client_bind.go|M +33/−18|Open,receive,Send,BatchSize|离 ec51bb57a ≈92ea9a04f|ARCH-01/FIX-01 同路径|
|1460 e4081db13|transport/wireguard/device_stack.go|M +1/−1|File,Read|离 10b0c6df0 ≈92ea9a04f|ARCH-01/FIX-01 同路径|
|1460 e4081db13|transport/wireguard/device_system.go|M +28/−9|File,Read|离 8468b5a28 ≈92ea9a04f|ARCH-01/FIX-01 同路径|
|1461 db1e94d08|protocol/tailscale/tailssh/accept_env.go|A +86/−0|acceptClientEnv,isDangerousEnvVar,forbiddenEnvKey,matchAcceptEnvPattern|离 1f436009a ≈485c2f531|FIX-08 同路径|
|1461 db1e94d08|protocol/tailscale/tailssh/conn.go|A +437/−0|Error,evaluatePolicy,matchPrincipals,mapLocalUser,isRootUser…|改 1f436009a ≈485c2f531|FIX-08 同路径|
|1461 db1e94d08|protocol/tailscale/tailssh/recording.go|M +27/−33|Unwrap,recorders,newConnID,startNewRecording,notifyControl…|离 10b0c6df0 ≈485c2f531|FIX-08 同路径|
|1461 db1e94d08|protocol/tailscale/tailssh/server.go|M +269/−370|New,Start,Close,newConn,serverConfig…|改 10b0c6df0 ≈1f436009a|FIX-08 同路径|
|1461 db1e94d08|protocol/tailscale/tailssh/server_helper_unix.go|M +30/−6|userSocketDirectories,Close,newAgentListener,chownUserSocket,privilegedPortRestricted|改 10b0c6df0 ≈485c2f531|FIX-08 同路径|
|1461 db1e94d08|protocol/tailscale/tailssh/server_helper_windows.go|M +8/−0|newAgentListener,chownUserSocket,privilegedPortRestricted|改 10b0c6df0 ≈485c2f531|FIX-08 同路径|
|1461 db1e94d08|protocol/tailscale/tailssh/shell_unix.go|M +13/−3|Close|改 1f436009a ≈485c2f531|FIX-08 同路径|
|1461 db1e94d08|protocol/tailscale/tailssh/user.go|M +3/−3|resolveLocalUser,lookupUser|改 10b0c6df0 ≈1f436009a|FIX-08 同路径|
|1462 4efe756f7|experimental/libbox/redirect.go|M +0/−3|encodeAutoRedirectOptions,decodeAutoRedirectOptions|同 eedc6826f ≈0c6b29bb9|MEM-07 同路径|
|1462 4efe756f7|option/tun.go|M +0/−1||同 a14fccf20 ≈0c6b29bb9|同路径|
|1462 4efe756f7|protocol/tun/inbound.go|M +0/−1|NewInbound|改 da4910823 ≈0c6b29bb9|ARCH-02 同路径|
|1463 da4910823|protocol/tun/inbound.go|M +107/−24|Start,updateRouteAddressSet,allow,storeRouteAddressSet,JudgeFlow|改 c7ab78d3f ≈52613a075|ARCH-02 同路径|
|1463 da4910823|protocol/tun/redirect_platform_linux.go|M +8/−1|Start|改 eedc6826f ≈52613a075|ARCH-02 同路径|
|1464 c7ab78d3f|protocol/tun/inbound.go|M +6/−2|NewInbound|改 384fa795c ≈d988b676a|ARCH-02 同路径|
|1465 d165e8afa|experimental/deprecated/constants.go|M +9/−0||改 e1144d856 ≈28b84435e|同路径|
|1465 d165e8afa|option/rule.go|M +6/−6|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext|改 3ba892aab ≈28b84435e|同路径|
|1465 d165e8afa|option/rule_action.go|M +14/−13|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext,DescribeSchema|改 3ba892aab ≈c04cd3a61|同路径|
|1465 d165e8afa|option/rule_nested.go|M +2/−2|hasAnyJSONKey|改 bc74b2031 ≈28b84435e|同路径|
|1466 2356caa84|dns/transport/dhcp/dhcp.go|M +132/−24|Start,Reset,close,lifecycleContext,ExchangeAsync…|同 bb07e234d ≈5ab7863ae|FIX-04 同路径|
|1467 0f2f77278|protocol/direct/outbound.go|M +1/−5|NewOutbound|改 77325424e ≈9bbd4cb5d|同路径|
|1468 1aff3367c|experimental/libbox/platform.go|M +1/−1|JudgeFlowFileDescriptor|改 eedc6826f ≈ff432d51f|MEM-07 同路径|
|1468 1aff3367c|experimental/libbox/redirect_linux.go|M +350/−11|CreateAutoRedirect,Close,UpdateRouteAddressSet,JudgeFlowFileDescriptor,RedirectListenerFileDescriptor…|改 eedc6826f ≈ff432d51f|MEM-07 同路径|
|1468 1aff3367c|experimental/libbox/redirect_stub.go|M +9/−1|CreateAutoRedirect|同 eedc6826f ≈ff432d51f|MEM-07 同路径|
|1468 1aff3367c|experimental/libbox/service.go|M +0/−70|UsePlatformAutoRedirect,CreateAutoRedirect,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor,JudgeFlow…|改 eedc6826f ≈ff432d51f|MEM-07 同路径|
|1469 936a7bcd2|adapter/fakeip.go|M +1/−6||同 6f6f9ec64 ≈feb96698f|同路径|
|1469 936a7bcd2|dns/transport/fakeip/memory.go|M +50/−9|FakeIPSaveMetadata,FakeIPStore,FakeIPStoreAsync|同 6f6f9ec64 ≈feb96698f|FIX-04 同路径|
|1469 936a7bcd2|dns/transport/fakeip/store.go|M +86/−16|NewStore,Close,Create,createNew,Reset|改 e8bce4810 ≈feb96698f|FIX-04 同路径|
|1469 936a7bcd2|experimental/cachefile/cache.go|M +32/−14|New,start,resetDB|改 bc74b2031 ≈feb96698f|JJB-ARCH-07 同路径|
|1469 936a7bcd2|experimental/cachefile/dns_cache.go|M +5/−1|queueDNSCache|同 e8bce4810 ≈feb96698f|JJB-ARCH-07 同路径|
|1469 936a7bcd2|experimental/cachefile/fakeip.go|M +176/−110|loadFakeIP,FakeIPMetadata,putFakeIPMetadata,deleteFakeIPRange,FakeIPStoreAsync…|同 e8bce4810 ≈feb96698f|JJB-ARCH-07 同路径|
|1469 936a7bcd2|experimental/cachefile/pending.go|M +26/−27|Flush,writePending|改 e8bce4810 ≈feb96698f|JJB-ARCH-07 同路径|
|1470 98b1d2a8f|common/httpclient/http3_transport.go|M +1/−1|newHTTP3RoundTripper|改 2f30a5213 ≈9a65820a1|ARCH-06 同路径|
|1470 98b1d2a8f|common/tls/ech_quic.go|M +9/−8|fetchSTDConfig,Dial,DialEarly,CreateTransport,CreatePacketTransport|同 d06e4fada ≈65a820c80|LXPORT-04 common/tls/utls_client.go|
|1470 98b1d2a8f|dns/transport/quic/http3.go|M +1/−1|newTransport|改 2c8be1ce8 ≈65a820c80|FIX-04 同路径|
|1470 98b1d2a8f|dns/transport/quic/quic.go|M +1/−0|Exchange|同 bc74b2031 ≈65a820c80|FIX-04 同路径|
|1470 98b1d2a8f|protocol/naive/quic/inbound_init.go|M +1/−1|init|同 d06e4fada ≈65a820c80|同路径|
|1470 98b1d2a8f|transport/http/client_h3.go|M +1/−1|dialConn|改 c0a7b0242 ≈65a820c80|FIX-06 同路径|
|1470 98b1d2a8f|transport/http/server_h3.go|M +1/−1|init|改 102b4f6ee ≈65a820c80|FIX-06 同路径|
|1470 98b1d2a8f|transport/v2rayquic/client.go|M +1/−1|offerNew|同 d06e4fada ≈65a820c80|同路径|
|1470 98b1d2a8f|transport/v2rayquic/server.go|M +1/−1|Serve|同 d06e4fada ≈65a820c80|同路径|
|1477 8bcc5d64d|transport/http/client_h2_wrap.go|M +7/−7|reserveNewRequest,roundTrip,transportFromH1Transport|离 e2f0a399c ≈acfbc91cf|FIX-06 同路径|
|1478 81e59290b|adapter/tailscale.go|M +1/−0|Reauthenticate|改 e6c0a9b72 ≈4db4ea92d|FIX-08 同路径|
|1478 81e59290b|cmd/sing-box/cmd_api_tailscale_reauthenticate.go|A +76/−0|init,runAPITailscaleReauthenticate|同 e6c0a9b72 ≈4db4ea92d|FIX-08 同路径|
|1478 81e59290b|daemon/started_service.go|M +25/−1|TailscaleLogout,TailscaleReauthenticate|改 ae97ff2fd ≈4db4ea92d|MEM-07 同路径|
|1478 81e59290b|daemon/started_service.pb.go|M +453/−403|GetEndpointTag,Reset,String,ProtoMessage,ProtoReflect…|改 ae97ff2fd ≈4db4ea92d|MEM-07 同路径|
|1478 81e59290b|daemon/started_service_grpc.pb.go|M +39/−0|TailscaleLogout,TailscaleReauthenticate,_StartedService_TailscaleLogout_Handler,_StartedService_TailscaleReauthenticate_Handler|改 ae97ff2fd ≈4db4ea92d|MEM-07 同路径|
|1478 81e59290b|experimental/libbox/command_client.go|M +12/−0|TailscaleLogout,TailscaleReauthenticate|改 ae97ff2fd ≈4db4ea92d|MEM-07 同路径|
|1478 81e59290b|protocol/tailscale/endpoint.go|M +30/−20|watchState,Logout,Reauthenticate|改 dcd228151 ≈4db4ea92d|FIX-08 同路径|
|1479 6fbd5c6c1|common/listener/listener_udp.go|M +1/−0|ListenUDP|同 e1144d856 ≈1f18ded09|同路径|
|1480 384fa795c|protocol/tun/inbound.go|M +6/−93|Start,allow,storeRouteAddressSet,JudgeFlow|改 a14fccf20 ≈d3248cc8c|ARCH-02 同路径|
|1481 948dc58dd|protocol/bridge/backend_linux.go|M +1/−1|start|同 a14fccf20 ≈c2f8209dc|同路径|
|1481 948dc58dd|protocol/bridge/netfilter_linux.go|M +71/−51|bridgeUseIptables,setupBridgeNetfilter,cleanupBridgeNetfilter,iptablesPath,iptablesCommand…|同 a14fccf20 ≈c2f8209dc|同路径|
|1481 948dc58dd|protocol/bridge/service_linux.go|M +1/−1|start|同 a14fccf20 ≈c2f8209dc|同路径|
|1482 e2f0a399c|transport/http/client.go|M +21/−33|NewClient,ResolveVersion,DialContext,closeHTTP2Locked,ResetConnections…|改 c0a7b0242 ≈35232d2e1|FIX-06 同路径|
|1482 e2f0a399c|transport/http/client_h2.go|M +45/−110|acquireHTTP2,dialHTTP2,releaseHTTP2,connectHTTP2,roundTripHTTP2…|改 2f30a5213 ≈35232d2e1|FIX-06 同路径|
|1482 e2f0a399c|transport/http/client_h2_legacy.go|D +0/−34|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip|离 a14fccf20 ≈35232d2e1|FIX-06 同路径|
|1482 e2f0a399c|transport/http/client_h2_wrap.go|D +0/−58|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip,http2TransportInit…|离 a14fccf20 ≈35232d2e1|FIX-06 同路径|
|1482 e2f0a399c|transport/http/stream_conn.go|D +0/−112|Read,Write,wrapError,CloseWrite,Close…|离 a14fccf20 ≈35232d2e1|FIX-06 同路径|
|1482 e2f0a399c|transport/http/tunnel_client.go|M +6/−5|openTunnel,openTunnelHTTP1,openTunnelHTTP2|改 c0a7b0242 ≈35232d2e1|FIX-06 同路径|
|1482 e2f0a399c|transport/http2client/client.go|A +225/−0|NewClient,Acquire,dialSession,release,SetKeepIdleConnections…|改 2f30a5213 ≈35232d2e1|同路径|
|1482 e2f0a399c|transport/http2client/client_conn_legacy.go|A +30/−0|newClientConn,reserveNewRequest,roundTrip|离 2f30a5213 ≈35232d2e1|同路径|
|1482 e2f0a399c|transport/http2client/client_conn_wrap.go|A +54/−0|newClientConn,reserveNewRequest,roundTrip,http2TransportInit,transportFromH1Transport…|离 2f30a5213 ≈35232d2e1|同路径|
|1482 e2f0a399c|transport/http2client/conn.go|A +126/−0|setup,Read,Write,wrapError,CloseWrite…|改 a14fccf20 ≈35232d2e1|同路径|
|1482 e2f0a399c|transport/v2raygrpclite/client.go|M +23/−98|NewClient,MultiplexEnabled,SetKeepIdleConnections,CloseIdleConnections,Close|改 2f30a5213 ≈35232d2e1|同路径|
|1482 e2f0a399c|transport/v2raygrpclite/conn.go|M +3/−60|newGunConn,newLateGunConn,setup,Read,FrontHeadroom|改 a14fccf20 ≈35232d2e1|同路径|
|1482 e2f0a399c|transport/v2rayhttp/client.go|M +27/−68|NewClient,dialHTTP,dialHTTP2|改 2f30a5213 ≈35232d2e1|同路径|
|1482 e2f0a399c|transport/v2rayhttp/conn.go|M +3/−54|Upstream,NewHTTPConn,NewLateHTTPConn,Setup,Write|改 a14fccf20 ≈35232d2e1|同路径|
|1482 e2f0a399c|transport/v2rayhttp/force_close.go|D +0/−29|ResetTransport|离 a14fccf20 ≈35232d2e1|同路径|
|1482 e2f0a399c|transport/v2rayhttp/force_close_go127.go|D +0/−55|closeHTTP2Connections,transportInit,transportFromH1Transport,clientConnClose|离 a14fccf20 ≈35232d2e1|同路径|
|1482 e2f0a399c|transport/v2rayhttp/force_close_go127_stub.go|D +0/−9|closeHTTP2Connections|离 a14fccf20 ≈35232d2e1|同路径|
|1482 e2f0a399c|transport/v2rayhttp/force_close_legacy.go|D +0/−31|closeHTTP2Connections,transportConnPool|离 a14fccf20 ≈35232d2e1|同路径|
|1482 e2f0a399c|transport/v2rayhttp/pool.go|D +0/−13|CloseIdleConnections|离 a14fccf20 ≈35232d2e1|同路径|
|1483 5f61e4bfc|adapter/router.go|M +2/−1||同 a14fccf20 ≈b636f4b79|同路径|
|1483 5f61e4bfc|common/process/searcher.go|M +11/−3|FindProcessInfo|同 a14fccf20 ≈b636f4b79|同路径|
|1483 5f61e4bfc|common/process/searcher_darwin.go|M +1/−1|Close,FindProcessInfo|同 a14fccf20 ≈b636f4b79|同路径|
|1483 5f61e4bfc|common/process/searcher_linux.go|M +223/−87|NewSearcher,hasCrossUserProcessAccess,Close,FindProcessInfo,resolveSocketByNetlink…|同 a14fccf20 ≈b636f4b79|同路径|
|1483 5f61e4bfc|common/process/searcher_windows.go|M +4/−1|Close,FindProcessInfo|同 a14fccf20 ≈b636f4b79|同路径|
|1483 5f61e4bfc|route/platform_searcher.go|M +1/−1|newPlatformSearcher,FindProcessInfo|同 a14fccf20 ≈b636f4b79|JJB-ARCH-03 同路径|
|1483 5f61e4bfc|route/process_cache.go|M +10/−4|findProcessInfoCached,searchProcessInfo|同 a14fccf20 ≈b636f4b79|JJB-ARCH-03 同路径|
|1483 5f61e4bfc|route/router.go|M +69/−51|Start,AppendTracker,findProcessLevel,updateRuleSetNeedFindProcess,updateRuleSetFindProcessLevel|改 a14fccf20 ≈b636f4b79|JJB-ARCH-03 同路径|
|1483 5f61e4bfc|route/rule/rule_set.go|M +8/−3|HasHeadlessRule,isProcessHeadlessRule,isProcessOwnerHeadlessRule,isProcessPathHeadlessRule,isNonIPCIDRHeadlessRule|同 a14fccf20 ≈b636f4b79|JJB-ARCH-03 同路径|
|1483 5f61e4bfc|route/rule_conds.go|M +12/−4|hasDNSRule,isProcessRule,isProcessOwnerRule,isProcessDNSRule,isProcessPathRule…|同 a14fccf20 ≈b636f4b79|JJB-ARCH-03 同路径|
|1485 c0a7b0242|option/masque.go|M +13/−9||改 a14fccf20 ≈1e4e09266|ARCH-03/FIX-07 同路径|
|1485 c0a7b0242|protocol/masque/client.go|M +10/−6|NewClientEndpoint|改 a14fccf20 ≈1e4e09266|ARCH-03/FIX-07 同路径|
|1485 c0a7b0242|transport/http/client.go|M +4/−5|ListenPacket|改 597cf4e12 ≈1e4e09266|FIX-06 同路径|
|1485 c0a7b0242|transport/http/client_h3.go|M +1/−1|DialContext,OpenTunnel|改 597cf4e12 ≈1e4e09266|FIX-06 同路径|
|1485 c0a7b0242|transport/http/tunnel_client.go|M +42/−20|OpenTunnel,NewClientTunnelRequest,openTunnel,openTunnelHTTP1AndClose,openTunnelHTTP1…|改 a14fccf20 ≈1e4e09266|FIX-06 同路径|
|1485 c0a7b0242|transport/masque/client.go|M +63/−35|NewClient,loop,connect,WritePacketBuffers,handleAddressAssign…|改 a14fccf20 ≈1e4e09266|ARCH-03/FIX-07 同路径|
|1485 c0a7b0242|transport/masque/session.go|M +39/−25|loopCapsule,writeCapsule,writePackets|改 a14fccf20 ≈1e4e09266|ARCH-03/FIX-07 同路径|
|1486 fba31e568|protocol/shadowsocks/inbound.go|M +4/−0|newConnection,newPacketConnection|改 a14fccf20 ≈6af46f778|同路径|
|1487 89a10bd48|adapter/certificate/manager.go|M +23/−1|Start,Create,Resolve|同 a14fccf20 ≈4f4244285|同路径|
|1487 89a10bd48|adapter/certificate_provider.go|M +1/−0|Resolve|同 a14fccf20 ≈4f4244285|同路径|
|1487 89a10bd48|box.go|M +18/−19|New,start|改 a14fccf20 ≈4f4244285|JJB-ARCH-00 同路径|
|1487 89a10bd48|common/tls/std_server.go|M +23/−103|Start,Close,GetCertificate,GetACMENextProtos,getACMENextProtos…|改 a14fccf20 ≈4f4244285|LXPORT-04 同路径|
|1487 89a10bd48|protocol/tailscale/certificate_provider.go|M +32/−30|NewCertificateProvider,References|改 a14fccf20 ≈4f4244285|FIX-08 同路径|
|1488 f08597acf|dns/transport/exchange_strategy.go|M +62/−0|ExchangeSync,complete,ExchangeWithSearchDomains,exchangeResolvers|同 a14fccf20 ≈3e0df81dd|FIX-04 同路径|
|1488 f08597acf|protocol/openconnect/dns_transport.go|M +14/−92|PreferredDomain,exchangeWithSearchDomains,restoreOpenConnectDNSQuestion,exchangeOnce,selectResolvers…|同 a14fccf20 ≈3e0df81dd|同路径|
|1488 f08597acf|protocol/openvpn/dns_transport.go|M +11/−79|PreferredDomain,exchangeWithSearchDomains,exchangeOnce,selectResolvers,openVPNResolverExchangers…|改 2f30a5213 ≈3e0df81dd|同路径|
|1489 ae97ff2fd|adapter/ikev2.go|A +37/−0|import,const,IKEv2Status,StatusUpdated|离 a14fccf20 ≈a236f2c5b|未定位|
|1489 ae97ff2fd|cmd/sing-box/cmd_api_ikev2.go|A +105/−0|init,runAPIIKEv2Status,writeIKEv2StatusBlock|离 a14fccf20 ≈a236f2c5b|未定位|
|1489 ae97ff2fd|constant/dns.go|M +1/−0||改 a14fccf20 ≈a236f2c5b|同路径|
|1489 ae97ff2fd|constant/proxy.go|M +6/−0|ProxyDisplayName|改 a14fccf20 ≈a236f2c5b|同路径|
|1489 ae97ff2fd|daemon/started_service.go|M +50/−0|CancelOpenVPNChallenge,SubscribeIKEv2Status,ikev2TunnelInfoToProto|改 a14fccf20 ≈a236f2c5b|MEM-07 同路径|
|1489 ae97ff2fd|daemon/started_service.pb.go|M +384/−119|GetChallengeID,Reset,String,ProtoMessage,ProtoReflect…|改 a14fccf20 ≈a236f2c5b|MEM-07 同路径|
|1489 ae97ff2fd|daemon/started_service_grpc.pb.go|M +43/−1|CancelOpenVPNChallenge,SubscribeIKEv2Status,_StartedService_CancelOpenVPNChallenge_Handler,_StartedService_SubscribeIKEv2Status_Handler|改 a14fccf20 ≈a236f2c5b|MEM-07 同路径|
|1489 ae97ff2fd|experimental/libbox/command_client.go|M +15/−0|SubscribeOpenVPNStatus,SubscribeIKEv2Status|改 a14fccf20 ≈a236f2c5b|MEM-07 同路径|
|1489 ae97ff2fd|experimental/libbox/command_types_ikev2.go|A +84/−0|Endpoints,IPv4,IPv6,DNS,ikev2EndpointStatusFromGRPC|离 a14fccf20 ≈a236f2c5b|MEM-07 experimental/libbox/command_server.go|
|1489 ae97ff2fd|include/ikev2.go|A +17/−0|registerIKEv2Endpoints,registerIKEv2DNSTransport|同 a14fccf20 ≈a236f2c5b|同路径|
|1489 ae97ff2fd|include/ikev2_stub.go|A +30/−0|registerIKEv2Endpoints,registerIKEv2DNSTransport|同 a14fccf20 ≈a236f2c5b|同路径|
|1489 ae97ff2fd|include/registry.go|M +2/−0|EndpointRegistry,DNSTransportRegistry|改 a14fccf20 ≈a236f2c5b|同路径|
|1489 ae97ff2fd|option/ikev2.go|A +97/−0|import|改 a14fccf20 ≈a236f2c5b|同路径|
|1489 ae97ff2fd|protocol/ikev2/client.go|A +579/−0|NewClientEndpoint,buildClientOptions,buildClientEAPTLSOptions,handleTunnelConfiguration,buildRouteSet…|改 a14fccf20 ≈a236f2c5b|同路径|
|1489 ae97ff2fd|protocol/ikev2/dns_transport.go|A +210/−0|RegisterDNSTransport,NewDNSTransport,Start,updateConfiguration,References…|同 a14fccf20 ≈a236f2c5b|同路径|
|1489 ae97ff2fd|protocol/ikev2/endpoint.go|A +198/−0|RegisterEndpoint,newConnection,newPacketConnection,newDNSPacket,judgeFlow…|改 a14fccf20 ≈a236f2c5b|同路径|
|1489 ae97ff2fd|protocol/ikev2/server.go|A +433/−0|NewServerEndpoint,buildServerOptions,Start,listen,listenUDP…|改 a14fccf20 ≈a236f2c5b|同路径|
|1489 ae97ff2fd|protocol/ikev2/status.go|A +50/−0|IKEv2Status,StatusUpdated|改 a14fccf20 ≈a236f2c5b|同路径|
|1491 f3f048172|experimental/boxdd/cmd_run_windows.go|M +18/−8|Execute|同 a14fccf20 ≈b20b700fa|同路径|
|1493 597cf4e12|transport/http/client.go|M +1/−0|NewClientWithTLS|改 2f30a5213 ≈e2fee832d|FIX-06 同路径|
|1493 597cf4e12|transport/http/client_h3.go|M +10/−2|newHTTP3Client,acquire|改 a14fccf20 ≈e2fee832d|FIX-06 同路径|
|1494 b38d323d2|transport/http/server_h2.go|M +10/−10|isHTTP2Preface,serveHTTP2,serveConnect,serveForward|改 a14fccf20 ≈64643f6e3|FIX-06 同路径|
|1494 b38d323d2|transport/http/server_h2_scheme.go|A +113/−0|encodeProxyScheme,newHTTP2ProxyConn,Read,takeHTTP2Scheme|离 a14fccf20 ≈64643f6e3|FIX-06 同路径|
|1495 2f30a5213|common/httpclient/client.go|M +13/−32|NewTransport,newTransport|改 a14fccf20 ≈a14fccf20|ARCH-06 同路径|
|1495 2f30a5213|common/httpclient/http1_transport.go|M +2/−10|newHTTP1Transport,RoundTrip,CloseIdleConnections|改 a14fccf20 ≈5fec816f2|ARCH-06 同路径|
|1495 2f30a5213|common/httpclient/http2_config.go|M +21/−28|CloneHTTP2Transport,NewHTTP2Config,ConfigureHTTP2Transport,NewHTTP2Transport|改 a14fccf20 ≈5fec816f2|ARCH-06 同路径|
|1495 2f30a5213|common/httpclient/http2_fallback_transport.go|D +0/−102|newHTTP2FallbackTransport,isH2Fallback,markH2Fallback,RoundTrip,roundTrip…|离 a14fccf20 ≈a14fccf20|ARCH-06 同路径|
|1495 2f30a5213|common/httpclient/http2_transport.go|M +87/−17|newHTTP2Transport,isH2Fallback,markH2Fallback,Close,RoundTrip|改 a14fccf20 ≈a14fccf20|ARCH-06 同路径|
|1495 2f30a5213|common/httpclient/http3_transport.go|M +3/−10|roundTripHTTP3,roundTripHTTP3Race,Close,h2FallbackRoundTrip|改 a14fccf20 ≈a14fccf20|ARCH-06 同路径|
|1495 2f30a5213|common/tls/reality_client.go|M +24/−11|ClientHandshake,realityClientFallback|改 a14fccf20 ≈5fec816f2|LXPORT-04 同路径|
|1495 2f30a5213|common/tls/utls_client.go|M +1/−2|NextProtos|改 a14fccf20 ≈5fec816f2|LXPORT-04 同路径|
|1495 2f30a5213|dns/transport/https.go|M +1/−2|NewHTTPS|改 a14fccf20 ≈5fec816f2|FIX-04 同路径|
|1495 2f30a5213|dns/transport/https_transport.go|M +28/−39|NewHTTPSTransportWrapper,RoundTrip|同 a14fccf20 ≈5fec816f2|FIX-04 同路径|
|1495 2f30a5213|protocol/openvpn/dns_transport.go|M +1/−2|createResolver|改 a14fccf20 ≈5fec816f2|同路径|
|1495 2f30a5213|protocol/tailscale/dns_transport.go|M +1/−2|createResolver|改 a14fccf20 ≈5fec816f2|FIX-08 同路径|
|1495 2f30a5213|transport/http/client.go|M +5/−8|NewClientWithTLS,NewClient|改 a14fccf20 ≈5fec816f2|FIX-06 同路径|
|1495 2f30a5213|transport/http/client_h2.go|M +1/−3|dialHTTP2|改 a14fccf20 ≈5fec816f2|FIX-06 同路径|
|1495 2f30a5213|transport/http2client/client.go|M +47/−22|NewClient,NewTunnelClient,Acquire,dialSession,RoundTrip…|改 a14fccf20 ≈5fec816f2|同路径|
|1495 2f30a5213|transport/http2client/client_conn_legacy.go|M +18/−11|newClientConn,newTunnelTransport,reserveNewRequest,roundTrip,Reserve|离 a14fccf20 ≈5fec816f2|同路径|
|1495 2f30a5213|transport/http2client/client_conn_wrap.go|M +7/−28|newClientConn,reserveNewRequest,roundTrip,newTunnelTransport,http2TransportInit|离 a14fccf20 ≈5fec816f2|同路径|
|1495 2f30a5213|transport/v2raygrpc/client.go|M +1/−2|NewClient|改 a14fccf20 ≈5fec816f2|同路径|
|1495 2f30a5213|transport/v2raygrpclite/client.go|M +6/−9|NewClient|改 a14fccf20 ≈5fec816f2|同路径|
|1495 2f30a5213|transport/v2rayhttp/client.go|M +6/−10|NewClient|改 a14fccf20 ≈5fec816f2|同路径|
|1496 e3e8f542c|common/badhttp/server.go|A +29/−0|ConfigureHTTP2|改 a14fccf20 ≈fad3f6651|同路径|
|1496 e3e8f542c|protocol/hysteria2/realm.go|M +11/−11|NewRealmService,Start|改 a14fccf20 ≈fad3f6651|同路径|
|1496 e3e8f542c|protocol/naive/inbound.go|M +6/−8|Start|改 a14fccf20 ≈fad3f6651|同路径|
|1496 e3e8f542c|service/api/server.go|M +7/−8|Start|改 a14fccf20 ≈fad3f6651|同路径|
|1496 e3e8f542c|service/api/web_bridge.go|M +3/−4|prepareHeaders,writeTrailerFrame|同 a14fccf20 ≈fad3f6651|同路径|
|1496 e3e8f542c|service/api/web_bridge_websocket.go|M +1/−2|writeTrailerFrame|改 a14fccf20 ≈fad3f6651|同路径|
|1496 e3e8f542c|service/ccm/service.go|M +2/−2|Start|离 a14fccf20 ≈a14fccf20|同路径|
|1496 e3e8f542c|service/derp/service.go|M +7/−9|Start|改 a14fccf20 ≈fad3f6651|同路径|
|1496 e3e8f542c|service/ocm/service.go|M +2/−2|Start|离 a14fccf20 ≈a14fccf20|同路径|
|1496 e3e8f542c|service/ssmapi/server.go|M +2/−2|Start|同 a14fccf20 ≈fad3f6651|同路径|
|1496 e3e8f542c|transport/v2raygrpc/server.go|M +2/−3|NewServer|改 a14fccf20 ≈fad3f6651|同路径|
|1496 e3e8f542c|transport/v2raygrpclite/server.go|M +5/−16|NewServer,Network|改 a14fccf20 ≈fad3f6651|同路径|
|1496 e3e8f542c|transport/v2rayhttp/server.go|M +11/−24|NewServer,Serve|改 a14fccf20 ≈fad3f6651|同路径|
|1499 a14fccf20|adapter/certificate/manager.go|M +23/−1|Start,Create,Resolve|同 fbeff8d3b ≈4f4244285|同路径|
|1499 a14fccf20|adapter/certificate_provider.go|M +1/−0|Resolve|同 fbeff8d3b ≈4f4244285|同路径|
|1499 a14fccf20|adapter/ikev2.go|A +37/−0|import,const,IKEv2Status,StatusUpdated|离 08eeb394d ≈a236f2c5b|未定位|
|1499 a14fccf20|adapter/router.go|M +2/−1||同 c07264ab1 ≈b636f4b79|同路径|
|1499 a14fccf20|box.go|M +19/−20|New,start|改 402569b6f|JJB-ARCH-00 同路径|
|1499 a14fccf20|cmd/internal/app_store_connect/main.go|M +1/−1|publishAppStore|改 bc74b2031|同路径|
|1499 a14fccf20|cmd/sing-box/cmd_api_ikev2.go|A +105/−0|init,runAPIIKEv2Status,writeIKEv2StatusBlock|离 08eeb394d ≈a236f2c5b|未定位|
|1499 a14fccf20|common/badhttp/server.go|A +29/−0|ConfigureHTTP2|改 8b1baf3f0 ≈fad3f6651|同路径|
|1499 a14fccf20|common/dialer/default.go|M +1/−1|NewDefault|改 bc74b2031 ≈bc74b2031|同路径|
|1499 a14fccf20|common/httpclient/client.go|M +13/−32|NewTransport,newTransport|改 0a2101b86 ≈2f30a5213|ARCH-06 同路径|
|1499 a14fccf20|common/httpclient/http1_transport.go|M +2/−10|newHTTP1Transport,RoundTrip,CloseIdleConnections|改 0a2101b86 ≈5fec816f2|ARCH-06 同路径|
|1499 a14fccf20|common/httpclient/http2_config.go|M +21/−28|CloneHTTP2Transport,NewHTTP2Config,ConfigureHTTP2Transport,NewHTTP2Transport|改 1b36abd16 ≈5fec816f2|ARCH-06 同路径|
|1499 a14fccf20|common/httpclient/http2_fallback_transport.go|D +0/−102|newHTTP2FallbackTransport,isH2Fallback,markH2Fallback,RoundTrip,roundTrip…|离 0a2101b86 ≈2f30a5213|ARCH-06 同路径|
|1499 a14fccf20|common/httpclient/http2_transport.go|M +87/−17|newHTTP2Transport,isH2Fallback,markH2Fallback,Close,RoundTrip|改 1b36abd16 ≈2f30a5213|ARCH-06 同路径|
|1499 a14fccf20|common/httpclient/http3_transport.go|M +3/−10|roundTripHTTP3,roundTripHTTP3Race,Close,h2FallbackRoundTrip|改 0a2101b86 ≈2f30a5213|ARCH-06 同路径|
|1499 a14fccf20|common/process/searcher.go|M +11/−3|FindProcessInfo|同 f4c34447c ≈b636f4b79|同路径|
|1499 a14fccf20|common/process/searcher_darwin.go|M +1/−1|Close,FindProcessInfo|同 f4c34447c ≈b636f4b79|同路径|
|1499 a14fccf20|common/process/searcher_linux.go|M +223/−87|NewSearcher,hasCrossUserProcessAccess,Close,FindProcessInfo,resolveSocketByNetlink…|同 eff903cb0 ≈b636f4b79|同路径|
|1499 a14fccf20|common/process/searcher_windows.go|M +4/−1|Close,FindProcessInfo|同 eff903cb0 ≈b636f4b79|同路径|
|1499 a14fccf20|common/tls/reality_client.go|M +24/−11|ClientHandshake,realityHelloCarriesHybridShare,realityClientFallback|改 1b36abd16 ≈5fec816f2|LXPORT-04 同路径|
|1499 a14fccf20|common/tls/std_server.go|M +23/−103|Start,Close,GetCertificate,GetACMENextProtos,getACMENextProtos…|改 9a8935de4 ≈4f4244285|LXPORT-04 同路径|
|1499 a14fccf20|common/tls/utls_client.go|M +1/−2|NextProtos|改 bc74b2031 ≈5fec816f2|LXPORT-04 同路径|
|1499 a14fccf20|constant/dns.go|M +1/−0||改 08eeb394d ≈a236f2c5b|同路径|
|1499 a14fccf20|constant/proxy.go|M +6/−0|ProxyDisplayName|改 bd358c670 ≈a236f2c5b|同路径|
|1499 a14fccf20|daemon/started_service.go|M +50/−0|CancelOpenVPNChallenge,SubscribeIKEv2Status,ikev2TunnelInfoToProto|改 f6a4c4785 ≈a236f2c5b|MEM-07 同路径|
|1499 a14fccf20|daemon/started_service.pb.go|M +636/−371|GetChallengeID,Reset,String,ProtoMessage,ProtoReflect…|改 e6c0a9b72|MEM-07 同路径|
|1499 a14fccf20|daemon/started_service_grpc.pb.go|M +45/−3|CancelOpenVPNChallenge,SubscribeIKEv2Status,GetOutbounds,TailscaleLogin,_StartedService_CancelOpenVPNChallenge_Handler…|改 e6c0a9b72|MEM-07 同路径|
|1499 a14fccf20|dns/transport/exchange_strategy.go|M +62/−0|ExchangeSync,complete,ExchangeWithSearchDomains,exchangeResolvers|同 ee7ab3656 ≈3e0df81dd|FIX-04 同路径|
|1499 a14fccf20|dns/transport/https.go|M +1/−2|NewHTTPS|改 2c8be1ce8 ≈5fec816f2|FIX-04 同路径|
|1499 a14fccf20|dns/transport/https_transport.go|M +28/−39|NewHTTPSTransportWrapper,RoundTrip|同 1b36abd16 ≈5fec816f2|FIX-04 同路径|
|1499 a14fccf20|experimental/boxdd/cmd_run_windows.go|M +18/−8|Execute|同 9ca6b89cf ≈b20b700fa|同路径|
|1499 a14fccf20|experimental/libbox/command_client.go|M +15/−0|SubscribeOpenVPNStatus,SubscribeIKEv2Status|改 e6c0a9b72 ≈a236f2c5b|MEM-07 同路径|
|1499 a14fccf20|experimental/libbox/command_types_ikev2.go|A +84/−0|Endpoints,IPv4,IPv6,DNS,ikev2EndpointStatusFromGRPC|离 08eeb394d ≈a236f2c5b|MEM-07 experimental/libbox/command_server.go|
|1499 a14fccf20|include/ikev2.go|A +17/−0|registerIKEv2Endpoints,registerIKEv2DNSTransport|同 08eeb394d ≈a236f2c5b|同路径|
|1499 a14fccf20|include/ikev2_stub.go|A +30/−0|registerIKEv2Endpoints,registerIKEv2DNSTransport|同 08eeb394d ≈a236f2c5b|同路径|
|1499 a14fccf20|include/registry.go|M +2/−0|EndpointRegistry,DNSTransportRegistry|改 ff7715f07 ≈a236f2c5b|同路径|
|1499 a14fccf20|option/ikev2.go|A +97/−0|import|改 08eeb394d ≈a236f2c5b|同路径|
|1499 a14fccf20|option/masque.go|M +13/−9||改 da1fd5502 ≈1e4e09266|ARCH-03/FIX-07 同路径|
|1499 a14fccf20|option/masque_client_lx.go|M +2/−11||改 da1fd5502|ARCH-03/FIX-07 transport/masque/client.go|
|1499 a14fccf20|option/tun.go|M +0/−1||同 eedc6826f|同路径|
|1499 a14fccf20|protocol/bridge/backend_linux.go|M +1/−1|start|同 72446e1f4 ≈c2f8209dc|同路径|
|1499 a14fccf20|protocol/bridge/netfilter_linux.go|M +71/−51|bridgeUseIptables,setupBridgeNetfilter,cleanupBridgeNetfilter,iptablesPath,iptablesCommand…|同 72446e1f4 ≈c2f8209dc|同路径|
|1499 a14fccf20|protocol/bridge/service_linux.go|M +1/−1|start|同 72446e1f4 ≈c2f8209dc|同路径|
|1499 a14fccf20|protocol/hysteria2/realm.go|M +11/−11|NewRealmService,Start|改 2c8be1ce8 ≈fad3f6651|同路径|
|1499 a14fccf20|protocol/ikev2/client.go|A +579/−0|NewClientEndpoint,buildClientOptions,buildClientEAPTLSOptions,handleTunnelConfiguration,buildRouteSet…|改 08eeb394d ≈a236f2c5b|同路径|
|1499 a14fccf20|protocol/ikev2/dns_transport.go|A +210/−0|RegisterDNSTransport,NewDNSTransport,Start,updateConfiguration,References…|同 08eeb394d ≈a236f2c5b|同路径|
|1499 a14fccf20|protocol/ikev2/endpoint.go|A +198/−0|RegisterEndpoint,newConnection,newPacketConnection,newDNSPacket,judgeFlow…|改 08eeb394d ≈a236f2c5b|同路径|
|1499 a14fccf20|protocol/ikev2/server.go|A +433/−0|NewServerEndpoint,buildServerOptions,Start,listen,listenUDP…|改 08eeb394d ≈a236f2c5b|同路径|
|1499 a14fccf20|protocol/ikev2/status.go|A +50/−0|IKEv2Status,StatusUpdated|改 08eeb394d ≈a236f2c5b|同路径|
|1499 a14fccf20|protocol/masque/client.go|M +13/−13|NewClientEndpoint|改 da1fd5502|ARCH-03/FIX-07 同路径|
|1499 a14fccf20|protocol/masque/warp_lx.go|M +29/−11|applyLXProfile,applyLXClientProfile|离 da1fd5502|ARCH-03/FIX-07 transport/masque/client.go|
|1499 a14fccf20|protocol/naive/inbound.go|M +6/−8|Start|改 2c8be1ce8 ≈fad3f6651|同路径|
|1499 a14fccf20|protocol/openconnect/dns_transport.go|M +14/−92|PreferredDomain,exchangeWithSearchDomains,restoreOpenConnectDNSQuestion,exchangeOnce,selectResolvers…|同 bb07e234d ≈3e0df81dd|同路径|
|1499 a14fccf20|protocol/openvpn/dns_transport.go|M +12/−81|createResolver,PreferredDomain,exchangeWithSearchDomains,exchangeOnce,selectResolvers…|改 bb07e234d|同路径|
|1499 a14fccf20|protocol/shadowsocks/inbound.go|M +4/−0|newConnection,newPacketConnection|改 1a4d6eb14 ≈6af46f778|同路径|
|1499 a14fccf20|protocol/tailscale/certificate_provider.go|M +39/−37|NewCertificateProvider,References|改 10b0c6df0|FIX-08 同路径|
|1499 a14fccf20|protocol/tailscale/dns_transport.go|M +1/−2|createResolver|改 10b0c6df0 ≈5fec816f2|FIX-08 同路径|
|1499 a14fccf20|protocol/tun/file_descriptor_linux.go|D +0/−31|openFileDescriptorTUN|离 |ARCH-02 同路径|
|1499 a14fccf20|protocol/tun/file_descriptor_other.go|D +0/−12|openFileDescriptorTUN|离 |ARCH-02 同路径|
|1499 a14fccf20|protocol/tun/inbound.go|M +2/−31|NewInbound,Start|改 c07264ab1|ARCH-02 同路径|
|1499 a14fccf20|route/platform_searcher.go|M +1/−1|newPlatformSearcher,FindProcessInfo|同 f4c34447c ≈b636f4b79|JJB-ARCH-03 同路径|
|1499 a14fccf20|route/process_cache.go|M +10/−4|findProcessInfoCached,searchProcessInfo|同 eff903cb0 ≈b636f4b79|JJB-ARCH-03 同路径|
|1499 a14fccf20|route/router.go|M +76/−59|Start,AppendTracker,findProcessLevel,updateRuleSetNeedFindProcess,updateRuleSetFindProcessLevel|改 ebf0cad3f|JJB-ARCH-03 同路径|
|1499 a14fccf20|route/rule/rule_set.go|M +8/−3|HasHeadlessRule,isProcessHeadlessRule,isProcessOwnerHeadlessRule,isProcessPathHeadlessRule,isNonIPCIDRHeadlessRule|同 35a4b1842 ≈b636f4b79|JJB-ARCH-03 同路径|
|1499 a14fccf20|route/rule_conds.go|M +12/−4|hasDNSRule,isProcessRule,isProcessOwnerRule,isProcessDNSRule,isProcessPathRule…|同 f4c34447c ≈b636f4b79|JJB-ARCH-03 同路径|
|1499 a14fccf20|service/api/server.go|M +7/−8|Start|改 8b1baf3f0 ≈fad3f6651|同路径|
|1499 a14fccf20|service/api/web_bridge.go|M +3/−4|prepareHeaders,writeTrailerFrame|同 8b1baf3f0 ≈fad3f6651|同路径|
|1499 a14fccf20|service/api/web_bridge_websocket.go|M +1/−2|writeTrailerFrame|改 8b1baf3f0 ≈fad3f6651|同路径|
|1499 a14fccf20|service/ccm/service.go|M +2/−2|Start|离 ff7715f07 ≈e3e8f542c|同路径|
|1499 a14fccf20|service/derp/service.go|M +7/−9|Start|改 bc74b2031 ≈fad3f6651|同路径|
|1499 a14fccf20|service/ocm/service.go|M +2/−2|Start|离 ff7715f07 ≈e3e8f542c|同路径|
|1499 a14fccf20|service/ssmapi/server.go|M +2/−2|Start|同 8b1baf3f0 ≈fad3f6651|同路径|
|1499 a14fccf20|transport/http/client.go|M +28/−43|NewClientWithTLS,NewClient,ResolveVersion,DialContext,closeHTTP2Locked…|改 da1fd5502|FIX-06 同路径|
|1499 a14fccf20|transport/http/client_h2.go|M +45/−112|acquireHTTP2,dialHTTP2,releaseHTTP2,connectHTTP2,roundTripHTTP2…|改 2c8be1ce8|FIX-06 同路径|
|1499 a14fccf20|transport/http/client_h2_legacy.go|D +0/−34|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip|离 fc9063b44 ≈35232d2e1|FIX-06 同路径|
|1499 a14fccf20|transport/http/client_h2_wrap.go|D +0/−58|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip,http2TransportInit…|离 fc9063b44 ≈35232d2e1|FIX-06 同路径|
|1499 a14fccf20|transport/http/client_h3.go|M +11/−3|newHTTP3Client,acquire,DialContext,OpenTunnel|改 da1fd5502|FIX-06 同路径|
|1499 a14fccf20|transport/http/server_h2.go|M +10/−10|isHTTP2Preface,serveHTTP2,serveConnect,serveForward|改 2c8be1ce8 ≈64643f6e3|FIX-06 同路径|
|1499 a14fccf20|transport/http/server_h2_scheme.go|A +113/−0|encodeProxyScheme,newHTTP2ProxyConn,Read,takeHTTP2Scheme|离 4b584dc88 ≈64643f6e3|FIX-06 同路径|
|1499 a14fccf20|transport/http/stream_conn.go|D +0/−112|Read,Write,wrapError,CloseWrite,Close…|离 2c8be1ce8 ≈35232d2e1|FIX-06 同路径|
|1499 a14fccf20|transport/http/tunnel_client.go|M +45/−22|OpenTunnel,NewClientTunnelRequest,openTunnel,openTunnelHTTP1AndClose,openTunnelHTTP1…|改 da1fd5502|FIX-06 同路径|
|1499 a14fccf20|transport/http/tunnel_lx.go|M +1/−1|openTunnelHTTP3|离 da1fd5502|FIX-06 transport/http/client.go|
|1499 a14fccf20|transport/http2client/client.go|A +250/−0|NewClient,NewTunnelClient,Acquire,dialSession,release…|改 7c8ff8b72|同路径|
|1499 a14fccf20|transport/http2client/client_conn_legacy.go|A +37/−0|newTunnelTransport,Reserve|离 7c8ff8b72|同路径|
|1499 a14fccf20|transport/http2client/client_conn_wrap.go|A +33/−0|newTunnelTransport,transportFromH1Transport,transportHTTP2NewClientConn|离 7c8ff8b72|同路径|
|1499 a14fccf20|transport/http2client/conn.go|A +126/−0|setup,Read,Write,wrapError,CloseWrite…|改 7c8ff8b72 ≈35232d2e1|同路径|
|1499 a14fccf20|transport/masque/client.go|M +66/−39|NewClient,loop,connect,WritePacketBuffers,handleAddressAssign…|改 102b4f6ee|ARCH-03/FIX-07 同路径|
|1499 a14fccf20|transport/masque/client_lx.go|M +6/−80|openTunnelLx,tunnelProtocol,requestOrApplyAddress,ignoreAddressAssign,prependContextID…|改 55b356c89|ARCH-03/FIX-07 transport/masque/client.go|
|1499 a14fccf20|transport/masque/session.go|M +39/−26|loopCapsule,writeCapsule,writePackets|改 102b4f6ee|ARCH-03/FIX-07 同路径|
|1499 a14fccf20|transport/v2raygrpc/client.go|M +1/−2|NewClient|改 1b36abd16 ≈5fec816f2|同路径|
|1499 a14fccf20|transport/v2raygrpc/server.go|M +2/−3|NewServer|改 8b1baf3f0 ≈fad3f6651|同路径|
|1499 a14fccf20|transport/v2raygrpc/stream.pb.go|M +6/−10|file_transport_v2raygrpc_stream_proto_rawDescGZIP|同 |同路径|
|1499 a14fccf20|transport/v2raygrpc/stream_grpc.pb.go|M +0/−1||改 68dc25007|同路径|
|1499 a14fccf20|transport/v2raygrpclite/client.go|M +24/−102|NewClient,MultiplexEnabled,SetKeepIdleConnections,CloseIdleConnections,Close|改 7c8ff8b72|同路径|
|1499 a14fccf20|transport/v2raygrpclite/conn.go|M +20/−79|newGunConn,newLateGunConn,setup,Read,FrontHeadroom|改 bc74b2031|同路径|
|1499 a14fccf20|transport/v2raygrpclite/server.go|M +5/−16|NewServer,Network|改 2c8be1ce8 ≈fad3f6651|同路径|
|1499 a14fccf20|transport/v2rayhttp/client.go|M +28/−73|NewClient,dialHTTP,dialHTTP2|改 2c8be1ce8|同路径|
|1499 a14fccf20|transport/v2rayhttp/conn.go|M +3/−54|Upstream,NewHTTPConn,NewLateHTTPConn,Setup,Write|改 d718b0c41 ≈35232d2e1|同路径|
|1499 a14fccf20|transport/v2rayhttp/force_close.go|D +0/−29|ResetTransport|离 7c8ff8b72 ≈35232d2e1|同路径|
|1499 a14fccf20|transport/v2rayhttp/force_close_go127.go|D +0/−55|closeHTTP2Connections,transportInit,transportFromH1Transport,clientConnClose|离 bc74b2031 ≈35232d2e1|同路径|
|1499 a14fccf20|transport/v2rayhttp/force_close_go127_stub.go|D +0/−9|closeHTTP2Connections|离 bc74b2031 ≈35232d2e1|同路径|
|1499 a14fccf20|transport/v2rayhttp/force_close_legacy.go|D +0/−31|closeHTTP2Connections,transportConnPool|离 bc74b2031 ≈35232d2e1|同路径|
|1499 a14fccf20|transport/v2rayhttp/pool.go|D +0/−13|CloseIdleConnections|离 7c8ff8b72 ≈35232d2e1|同路径|
|1499 a14fccf20|transport/v2rayhttp/server.go|M +11/−24|NewServer,Serve|改 2c8be1ce8 ≈fad3f6651|同路径|
|1504 ebf0cad3f|route/idle_suspend_stub_lx.go|M +23/−14|idleSuspendRequested|同 21b18b9e8 ≈21b18b9e8|JJB-ARCH-03 route/route.go|
|1504 ebf0cad3f|route/router.go|M +1/−1|Start|改 21b18b9e8 ≈21b18b9e8|JJB-ARCH-03 同路径|
|1506 4713e2792|protocol/openvpn/material_lx.go|A +16/−0|joinInlineMaterial|同 57f9ccdf8 ≈57f9ccdf8|未定位|
|1507 323ce3f75|protocol/openvpn/endpoint.go|M +3/−1|materialSource|改 9b969e06f ≈9b969e06f|同路径|
|1512 b21ad4407|option/lx.go|M +1/−1|DescribeSchema|改 092a1de5a ≈092a1de5a|未定位|
|1512 b21ad4407|protocol/wireguard/endpoint_lazy_lx.go|M +6/−1|idle|改 092a1de5a ≈092a1de5a|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1512 b21ad4407|protocol/wireguard/lazy_build_stub_lx.go|A +9/−0||同 092a1de5a ≈092a1de5a|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1512 b21ad4407|protocol/wireguard/lazy_build_tag_lx.go|A +7/−0|budget|同 092a1de5a ≈092a1de5a|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1514 5312fea76|route/conn_halfclose_idle_lx.go|A +168/−0|lxHalfCloseWatch,touch,lxHalfCloseArm,lxHalfCloseOf,expire…|同 8cbb4124d ≈933bc5595|MEM-05 route/conn_halfclose.go|
|1515 cd4ae8ed4|route/conn.go|M +2/−0|NewConnection,finishConnectionCopy|改 dcd228151 ≈933bc5595|MEM-05 同路径|
|1536 da1fd5502|box_lx_sniff_guard.go|M +4/−3|sniffGuardNodeInfo|改 8bd6f31c8|未定位|
|1536 da1fd5502|option/masque.go|M +2/−3||改 102b4f6ee|ARCH-03/FIX-07 同路径|
|1536 da1fd5502|option/masque_client_lx.go|D +0/−31||改 2deb1ce1d|ARCH-03/FIX-07 transport/masque/client.go|
|1536 da1fd5502|protocol/masque/client.go|M +3/−12|NewClientEndpoint|改 102b4f6ee|ARCH-03/FIX-07 同路径|
|1536 da1fd5502|protocol/masque/client_lx.go|A +20/−0|applyLXClientOptions|改 bbbe40b79|ARCH-03/FIX-07 transport/masque/client.go|
|1536 da1fd5502|protocol/masque/warp_keys_lx.go|D +0/−151|prepareLXProfile,issueWARPClientCertificate,warpPublicKeyPin|离 |ARCH-03/FIX-07 transport/masque/client.go|
|1536 da1fd5502|protocol/masque/warp_lx.go|D +0/−76|applyLXProfile,applyLXClientProfile|离 |ARCH-03/FIX-07 transport/masque/client.go|
|1536 da1fd5502|transport/http/client.go|M +0/−3|NewClient|改 2c8be1ce8|FIX-06 同路径|
|1536 da1fd5502|transport/http/client_h3.go|M +1/−1|newHTTP3Client|改 2c8be1ce8|FIX-06 同路径|
|1536 da1fd5502|transport/http/handshake_lx.go|M +3/−3|handshakeContextLx|改 55a24ee72|FIX-06 transport/http/client.go|
|1536 da1fd5502|transport/http/tunnel_client.go|M +2/−6|OpenTunnel,openTunnel,openTunnelHTTP2|改 102b4f6ee|FIX-06 同路径|
|1536 da1fd5502|transport/http/tunnel_lx.go|D +0/−78|openTunnelHTTP3,tunnelHeadersHTTP2|离 |FIX-06 transport/http/client.go|
|1539 1990d2142|protocol/group/urltest.go|M +2/−0|performSelectionUpdate|改 be825e366 ≈be825e366|JJB-ARCH-03 同路径|
|1539 1990d2142|protocol/group/urltest_selected_lx.go|M +31/−1|setSelectedUDPLx,logSwitchLx,memberStateLx|同 be825e366 ≈be825e366|JJB-ARCH-03 protocol/group/selector.go|
|1539 1990d2142|protocol/group/urltest_urgent_lx.go|M +1/−0|reselectLost|改 be825e366 ≈be825e366|JJB-ARCH-03 protocol/group/selector.go|
|1541 2f11bfb0c|protocol/wireguard/build_budget_lx.go|M +6/−0|lock|同  ≈f350f3a0f|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1541 2f11bfb0c|protocol/wireguard/endpoint.go|M +13/−0|Start|改 c07264ab1 ≈f350f3a0f|ARCH-01/FIX-01 同路径|
|1547 bc74b2031|cmd/internal/app_store_connect/main.go|M +11/−11|publishTestflight,cancelAppStore,submitAppStoreVersion,publishAppStore|改 b2c2ab03d ≈36e3f16fb|同路径|
|1547 bc74b2031|cmd/sing-box/cmd_api_tailscale_ssh_windows.go|M +1/−2|executeSSH|同  ≈36e3f16fb|FIX-08 同路径|
|1547 bc74b2031|common/dialer/default.go|M +1/−1|NewDefault|改 0e281b104 ≈a14fccf20|同路径|
|1547 bc74b2031|common/srs/binary.go|M +2/−2|readDefaultRule|改 eedc6826f ≈36e3f16fb|同路径|
|1547 bc74b2031|common/tls/utls_client.go|M +1/−2|ConnectionState|改 9a8935de4 ≈36e3f16fb|LXPORT-04 同路径|
|1547 bc74b2031|dns/client.go|M +2/−4|exchangeToTransport,exchangeToTransportAsync|同  ≈36e3f16fb|JJB-ARCH-05 同路径|
|1547 bc74b2031|dns/transport/local/local_darwin.go|M +1/−2|systemExchangeAsync|改 6e6b3e977 ≈36e3f16fb|FIX-04 同路径|
|1547 bc74b2031|dns/transport/quic/quic.go|M +2/−4|isQUICRetryError|改 d06e4fada ≈36e3f16fb|FIX-04 同路径|
|1547 bc74b2031|experimental/cachefile/cache.go|M +1/−2|batch|改 e8bce4810 ≈36e3f16fb|JJB-ARCH-07 同路径|
|1547 bc74b2031|option/resolved.go|M +1/−2|UnmarshalJSONContext|改 ee7ab3656 ≈36e3f16fb|同路径|
|1547 bc74b2031|option/rule_nested.go|M +1/−2|appendJSONFieldNames|改 adbfaf7bd ≈36e3f16fb|同路径|
|1547 bc74b2031|schema/generator.go|M +1/−2|FlattenStruct|改 71f8737c7 ≈36e3f16fb|同路径|
|1547 bc74b2031|service/derp/service.go|M +1/−1|NewService|改 10b0c6df0 ≈36e3f16fb|同路径|
|1547 bc74b2031|service/resolved/resolve1.go|M +1/−2|wrapError|改 eff903cb0 ≈36e3f16fb|同路径|
|1547 bc74b2031|transport/v2raygrpclite/conn.go|M +18/−20|read|改 7c8ff8b72 ≈ce80d4615|同路径|
|1547 bc74b2031|transport/v2rayhttp/force_close_go127.go|M +1/−1||离 7c8ff8b72 ≈5e867275e|同路径|
|1547 bc74b2031|transport/v2rayhttp/force_close_go127_stub.go|M +1/−1||离 7c8ff8b72 ≈5e867275e|同路径|
|1547 bc74b2031|transport/v2rayhttp/force_close_legacy.go|M +1/−1||离 7c8ff8b72 ≈5e867275e|同路径|
|1547 bc74b2031|transport/v2raywebsocket/conn.go|M +1/−2|wrapWsError|改 69cd4bdcb ≈36e3f16fb|同路径|
|1548 7975dd0f5|transport/trusttunnel/client_http2.go|M +6/−2|newHTTP2Transport|改 74d3b04d3 ≈fb0899246|FIX-03 同路径|
|1556 21b18b9e8|route/idle_suspend_stub_lx.go|M +23/−14|idleSuspendRequested|同  ≈ebf0cad3f|JJB-ARCH-03 route/route.go|
|1556 21b18b9e8|route/router.go|M +1/−1|Start|改 b1cdf8e04 ≈ebf0cad3f|JJB-ARCH-03 同路径|
|1557 57f9ccdf8|protocol/openvpn/material_lx.go|A +16/−0|joinInlineMaterial|同  ≈4713e2792|未定位|
|1558 9b969e06f|protocol/openvpn/endpoint.go|M +3/−1|materialSource|改 c07264ab1 ≈323ce3f75|同路径|
|1563 092a1de5a|option/lx.go|M +1/−1|DescribeSchema|改 3ba892aab ≈b21ad4407|未定位|
|1563 092a1de5a|protocol/wireguard/endpoint_lazy_lx.go|M +6/−1|idle|改 e0f0b6615 ≈b21ad4407|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1563 092a1de5a|protocol/wireguard/lazy_build_stub_lx.go|A +9/−0||同  ≈b21ad4407|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1563 092a1de5a|protocol/wireguard/lazy_build_tag_lx.go|A +7/−0|budget|同  ≈b21ad4407|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1565 b2dc806b0|common/tls/mkcert.go|M +6/−1|GenerateCertificate|同 3adaf962a ≈a9ed5b201|LXPORT-04 同路径|
|1569 ff7715f07|include/ccm.go|D +0/−12|registerCCMService|离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|include/ccm_stub.go|D +0/−20|registerCCMService|离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|include/ccm_stub_darwin.go|D +0/−20|registerCCMService|离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|include/ocm.go|D +0/−12|registerOCMService|离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|include/ocm_stub.go|D +0/−20|registerOCMService|离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|include/registry.go|M +10/−2|ServiceRegistry,registerStubForRemovedOutbounds,registerStubForRemovedServices|改 3adaf962a ≈3adaf962a|同路径|
|1569 ff7715f07|option/ccm.go|D +0/−20||离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|option/ocm.go|D +0/−20||离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|option/service.go|M +8/−1|UnmarshalJSONContext,DescribeSchema|同 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|〔略〕|D +0/−141|〔略〕|离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|〔略〕|D +0/−117|〔略〕|离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|〔略〕|D +0/−27|〔略〕|离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|service/ccm/service.go|D +0/−599|RegisterService,writeJSONError,isHopByHopHeader,parseInt64Header,extractWeeklyCycleHint…|离 3adaf962a ≈3adaf962a|同路径|
|1569 ff7715f07|service/ccm/service_usage.go|D +0/−709|getPricing,calculateCost,roundCost,normalizeCombinations,addUsageToCombinations…|离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|service/ccm/service_user.go|D +0/−29|UpdateUsers,Authenticate|离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|〔略〕|D +0/−175|〔略〕|离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|〔略〕|D +0/−27|〔略〕|离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|〔略〕|D +0/−27|〔略〕|离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|service/ocm/service.go|D +0/−712|RegisterService,writeJSONError,isHopByHopHeader,normalizeRateLimitIdentifier,parseInt64Header…|离 3adaf962a ≈3adaf962a|同路径|
|1569 ff7715f07|service/ocm/service_usage.go|D +0/−1202|UnmarshalJSON,modelFamiliesForTier,findPricingInFamilies,hasPremiumPricingInFamilies,normalizeServiceTier…|离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|service/ocm/service_user.go|D +0/−29|UpdateUsers,Authenticate|离 3adaf962a ≈a9ed5b201|同路径|
|1569 ff7715f07|service/ocm/service_websocket.go|D +0/−285|Close,buildUpstreamWebSocketURL,isForwardableResponseHeader,isForwardableWebSocketRequestHeader,handleWebSocket…|离 3adaf962a ≈a9ed5b201|同路径|
|1570 6e6b3e977|dns/transport/local/local_darwin.go|M +115/−37|reset,exchangeAsync,exchangeSingle,dial,writeConnectionRequest…|改 2467fc780|FIX-04 同路径|
|1571 2467fc780|dns/transport/local/local_darwin.go|M +17/−3|exchangeAsync,register,cancelQuery,releaseQuery,finish|同 3adaf962a|FIX-04 同路径|
|1572 75e0f0d20|daemon/started_service_usbip.go|M +33/−41|send,ProvideUSBDevices,usbSharedDevicesToProto,addUSBDevice,addDevice…|改 3adaf962a ≈3adaf962a|MEM-07 同路径|
|1576 402569b6f|box.go|M +1/−1|preStart|改 3adaf962a ≈a9ed5b201|JJB-ARCH-00 同路径|
|1576 402569b6f|daemon/instance.go|M +0/−1|newInstance|改 d5b7200f0|MEM-07 同路径|
|1576 402569b6f|debug_http.go|M +2/−2|startDebugHTTPServer|同 3adaf962a ≈a9ed5b201|同路径|
|1577 83a544a40|common/sniff/bittorrent.go|M +11/−0|UTP|改 3adaf962a ≈3adaf962a|同路径|
|1580 dcd228151|adapter/inbound.go|M +1/−0||改 3adaf962a ≈3adaf962a|同路径|
|1580 dcd228151|protocol/tailscale/endpoint.go|M +1/−0|NewPacketConnectionEx|改 3adaf962a ≈3adaf962a|FIX-08 同路径|
|1580 dcd228151|route/conn.go|M +3/−0|NewPacketConnection|改 3adaf962a ≈3adaf962a|MEM-05 同路径|
|1584 4a332308a|transport/wireguard/endpoint.go|M +59/−3|DialContext,ListenPacket,resume,upLocked,setResumeErrorLocked…|离 bd40865db|ARCH-01/FIX-01 同路径|
|1584 4a332308a|transport/wireguard/port.go|M +4/−0|WritePackets|离 bd40865db|ARCH-01/FIX-01 同路径|
|1585 8468b5a28|transport/device/tun.go|A +26/−0|OpenTun|改 3adaf962a ≈3adaf962a|同路径|
|1585 8468b5a28|transport/openconnect/device.go|M +1/−1|NewDevice|离 3adaf962a ≈3adaf962a|未定位|
|1585 8468b5a28|transport/openconnect/device_system.go|M +39/−21|newSystemDevice,startLocked,UpdateConfiguration,writePacket,DialContext…|离 472c4f6f1|未定位|
|1585 8468b5a28|transport/openconnect/device_system_stack.go|M +4/−8|newSystemDevice|离 3adaf962a ≈3adaf962a|未定位|
|1585 8468b5a28|transport/openvpn/device.go|M +1/−1|NewDevice|离 c07264ab1|未定位|
|1585 8468b5a28|transport/openvpn/device_system.go|M +39/−21|newSystemDevice,startLocked,UpdateConfiguration,writePacket,DialContext…|离 c02145b36|未定位|
|1585 8468b5a28|transport/openvpn/device_system_stack.go|M +4/−8|newSystemDevice|离 c07264ab1|未定位|
|1585 8468b5a28|transport/wireguard/device_system.go|M +4/−5|newSystemDevice,Start|离 3adaf962a ≈76b2bf1af|ARCH-01/FIX-01 同路径|
|1585 8468b5a28|transport/wireguard/device_system_stack.go|M +5/−1|newSystemStackDevice|离 c02145b36|ARCH-01/FIX-01 同路径|
|1587 472c4f6f1|transport/openconnect/device_system.go|M +0/−3|UpdateConfiguration|离 3adaf962a|未定位|
|1589 c02145b36|transport/openvpn/device_system.go|M +1/−1|UpdateConfiguration|离 c07264ab1|未定位|
|1589 c02145b36|transport/wireguard/device_system_stack.go|M +1/−5|newSystemStackDevice|离 10b0c6df0|ARCH-01/FIX-01 同路径|
|1590 bd40865db|transport/wireguard/endpoint.go|M +10/−48|DialContext,ListenPacket,resume,setResumeErrorLocked,BindUpdate…|离 3adaf962a|ARCH-01/FIX-01 同路径|
|1590 bd40865db|transport/wireguard/port.go|M +1/−2|WritePackets|离 3adaf962a|ARCH-01/FIX-01 同路径|
|1592 1a4d6eb14|protocol/anytls/inbound.go|M +1/−0|NewConnectionEx|改 3adaf962a ≈a9ed5b201|同路径|
|1592 1a4d6eb14|protocol/http/inbound.go|M +2/−2|newUserConnection,streamUserPacketConnection|改 3adaf962a ≈3adaf962a|FIX-06 同路径|
|1592 1a4d6eb14|protocol/mixed/inbound.go|M +2/−2|newUserConnection,streamUserPacketConnection|改 3adaf962a ≈a9ed5b201|同路径|
|1592 1a4d6eb14|protocol/shadowsocks/inbound.go|M +2/−1|Start,NewPacket|改 3adaf962a ≈a9ed5b201|同路径|
|1592 1a4d6eb14|protocol/shadowsocks/inbound_multi.go|M +2/−1|UpdateUsers,NewPacket|同 3adaf962a ≈a9ed5b201|同路径|
|1592 1a4d6eb14|protocol/shadowsocks/inbound_relay.go|M +2/−1|Start,NewPacket|同 3adaf962a ≈a9ed5b201|同路径|
|1592 1a4d6eb14|protocol/shadowtls/inbound.go|M +1/−0|NewConnectionEx|改 3adaf962a ≈a9ed5b201|同路径|
|1592 1a4d6eb14|protocol/socks/inbound.go|M +2/−2|newUserConnection,streamUserPacketConnection|同 3adaf962a ≈a9ed5b201|同路径|
|1593 c07264ab1|adapter/router.go|M +4/−8|JudgeFlow|改 3adaf962a ≈3adaf962a|同路径|
|1593 c07264ab1|protocol/openconnect/endpoint.go|M +1/−1|judgeOpenConnectFlow|改 3adaf962a ≈3adaf962a|同路径|
|1593 c07264ab1|protocol/openvpn/client.go|M +4/−4|DetachReturn,writePacketBuffers|改 3adaf962a ≈3adaf962a|同路径|
|1593 c07264ab1|protocol/openvpn/endpoint.go|M +14/−11|newConnection,newPacketConnection,newDNSPacket,loopbackAddressFor,judgeOpenVPNFlow…|改 3adaf962a ≈3adaf962a|同路径|
|1593 c07264ab1|protocol/openvpn/server.go|M +44/−14|NewServerEndpoint,readLoop,DetachReturn,JudgeFlowWithUser,NewDNSPacketWithUser…|改 3adaf962a ≈3adaf962a|同路径|
|1593 c07264ab1|protocol/tailscale/port.go|M +1/−1|JudgeFlow|改 3adaf962a ≈3adaf962a|FIX-08 同路径|
|1593 c07264ab1|protocol/tun/inbound.go|M +1/−1|JudgeFlow|改 3adaf962a ≈4b95aeefe|ARCH-02 同路径|
|1593 c07264ab1|protocol/wireguard/endpoint.go|M +1/−1|JudgeFlow|改 3adaf962a ≈3adaf962a|ARCH-01/FIX-01 同路径|
|1593 c07264ab1|transport/openvpn/device.go|M +5/−3|writeOutbound,processInboundBuffers|离 3adaf962a|未定位|
|1593 c07264ab1|transport/openvpn/device_stack.go|M +34/−3|newStackDevice,updateAddresses,WriteInboundBuffersWithUser,writeBuffers|离 3adaf962a ≈3adaf962a|未定位|
|1593 c07264ab1|transport/openvpn/device_system.go|M +6/−2|blockIPv6Enabled,writeBuffers,WriteInboundBuffersWithUser|离 3adaf962a|未定位|
|1593 c07264ab1|transport/openvpn/device_system_stack.go|M +10/−6|UpdateConfiguration,writeBuffers,WriteInboundBuffersWithUser|离 3adaf962a|未定位|
|1595 3adaf962a|adapter/inbound.go|M +1/−0||改 810351fd0 ≈dcd228151|同路径|
|1595 3adaf962a|adapter/router.go|M +4/−8|JudgeFlow|改 54ce02ac8 ≈c07264ab1|同路径|
|1595 3adaf962a|box.go|M +1/−1|preStart|改 fbeff8d3b ≈a9ed5b201|JJB-ARCH-00 同路径|
|1595 3adaf962a|common/sniff/bittorrent.go|M +11/−0|UTP|改 986559c54 ≈83a544a40|同路径|
|1595 3adaf962a|common/tls/mkcert.go|M +6/−1|GenerateCertificate|同 a9ed5b201 ≈a9ed5b201|LXPORT-04 同路径|
|1595 3adaf962a|daemon/started_service_usbip.go|M +33/−41|send,ProvideUSBDevices,usbSharedDevicesToProto,addUSBDevice,addDevice…|改 983fa7b8c ≈75e0f0d20|MEM-07 同路径|
|1595 3adaf962a|debug_http.go|M +2/−2|startDebugHTTPServer|同 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|dns/transport/local/local_darwin.go|M +132/−40|reset,exchangeAsync,exchangeSingle,dial,writeConnectionRequest…|同 a9ed5b201 ≈a9ed5b201|FIX-04 同路径|
|1595 3adaf962a|include/ccm.go|D +0/−12|registerCCMService|离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|include/ccm_stub.go|D +0/−20|registerCCMService|离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|include/ccm_stub_darwin.go|D +0/−20|registerCCMService|离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|include/ocm.go|D +0/−12|registerOCMService|离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|include/ocm_stub.go|D +0/−20|registerOCMService|离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|include/registry.go|M +10/−2|ServiceRegistry,registerStubForRemovedOutbounds,registerStubForRemovedServices|改 bd358c670 ≈ff7715f07|同路径|
|1595 3adaf962a|option/ccm.go|D +0/−20||离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|option/ocm.go|D +0/−20||离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|option/service.go|M +8/−1|UnmarshalJSONContext,DescribeSchema|同 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|protocol/anytls/inbound.go|M +1/−0|NewConnectionEx|改 40958d644 ≈a9ed5b201|同路径|
|1595 3adaf962a|protocol/http/inbound.go|M +2/−2|newUserConnection,streamUserPacketConnection|改 2c8be1ce8 ≈1a4d6eb14|FIX-06 同路径|
|1595 3adaf962a|protocol/mixed/inbound.go|M +2/−2|newUserConnection,streamUserPacketConnection|改 2c8be1ce8 ≈a9ed5b201|同路径|
|1595 3adaf962a|protocol/openconnect/endpoint.go|M +1/−1|judgeOpenConnectFlow|改 54ce02ac8 ≈c07264ab1|同路径|
|1595 3adaf962a|protocol/openvpn/client.go|M +4/−4|DetachReturn,writePacketBuffers|改 d667b3cac ≈c07264ab1|同路径|
|1595 3adaf962a|protocol/openvpn/endpoint.go|M +14/−11|newConnection,newPacketConnection,newDNSPacket,loopbackAddressFor,judgeOpenVPNFlow…|改 54ce02ac8 ≈c07264ab1|同路径|
|1595 3adaf962a|protocol/openvpn/server.go|M +44/−14|NewServerEndpoint,readLoop,DetachReturn,JudgeFlowWithUser,NewDNSPacketWithUser…|改 3861f71a3 ≈c07264ab1|同路径|
|1595 3adaf962a|protocol/shadowsocks/inbound.go|M +2/−1|Start,NewPacket|改 566cd9856 ≈a9ed5b201|同路径|
|1595 3adaf962a|protocol/shadowsocks/inbound_multi.go|M +2/−1|UpdateUsers,NewPacket|同 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|protocol/shadowsocks/inbound_relay.go|M +2/−1|Start,NewPacket|同 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|protocol/shadowtls/inbound.go|M +1/−0|NewConnectionEx|改 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|protocol/socks/inbound.go|M +2/−2|newUserConnection,streamUserPacketConnection|同 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|protocol/tailscale/endpoint.go|M +1/−0|NewPacketConnectionEx|改 d5b7200f0 ≈dcd228151|FIX-08 同路径|
|1595 3adaf962a|protocol/tailscale/port.go|M +1/−1|JudgeFlow|改 d667b3cac ≈c07264ab1|FIX-08 同路径|
|1595 3adaf962a|protocol/tun/inbound.go|M +1/−1|judgeFlowLx|改 eedc6826f|ARCH-02 同路径|
|1595 3adaf962a|protocol/wireguard/endpoint.go|M +1/−1|JudgeFlow|改 d667b3cac ≈c07264ab1|ARCH-01/FIX-01 同路径|
|1595 3adaf962a|route/conn.go|M +3/−0|NewPacketConnection|改 de4965ddb ≈dcd228151|MEM-05 同路径|
|1595 3adaf962a|〔略〕|D +0/−141|〔略〕|离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|〔略〕|D +0/−117|〔略〕|离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|〔略〕|D +0/−27|〔略〕|离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|service/ccm/service.go|D +0/−599|RegisterService,writeJSONError,isHopByHopHeader,parseInt64Header,extractWeeklyCycleHint…|离 a9ed5b201 ≈ff7715f07|同路径|
|1595 3adaf962a|service/ccm/service_usage.go|D +0/−709|getPricing,calculateCost,roundCost,normalizeCombinations,addUsageToCombinations…|离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|service/ccm/service_user.go|D +0/−29|UpdateUsers,Authenticate|离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|〔略〕|D +0/−175|〔略〕|离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|〔略〕|D +0/−27|〔略〕|离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|〔略〕|D +0/−27|〔略〕|离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|service/ocm/service.go|D +0/−712|RegisterService,writeJSONError,isHopByHopHeader,normalizeRateLimitIdentifier,parseInt64Header…|离 a9ed5b201 ≈ff7715f07|同路径|
|1595 3adaf962a|service/ocm/service_usage.go|D +0/−1202|UnmarshalJSON,modelFamiliesForTier,findPricingInFamilies,hasPremiumPricingInFamilies,normalizeServiceTier…|离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|service/ocm/service_user.go|D +0/−29|UpdateUsers,Authenticate|离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|service/ocm/service_websocket.go|D +0/−285|Close,buildUpstreamWebSocketURL,isForwardableResponseHeader,isForwardableWebSocketRequestHeader,handleWebSocket…|离 a9ed5b201 ≈a9ed5b201|同路径|
|1595 3adaf962a|transport/device/tun.go|A +26/−0|OpenTun|改 e4a8e1969 ≈8468b5a28|同路径|
|1595 3adaf962a|transport/openconnect/device.go|M +1/−1|NewDevice|离 10b0c6df0 ≈8468b5a28|未定位|
|1595 3adaf962a|transport/openconnect/device_system.go|M +36/−21|newSystemDevice,startLocked,writePacket,DialContext,interfaceDialer|离 10b0c6df0|未定位|
|1595 3adaf962a|transport/openconnect/device_system_stack.go|M +4/−8|newSystemDevice|离 10b0c6df0 ≈8468b5a28|未定位|
|1595 3adaf962a|transport/openvpn/device.go|M +6/−4|NewDevice,writeOutbound,processInboundBuffers|离 3861f71a3|未定位|
|1595 3adaf962a|transport/openvpn/device_stack.go|M +34/−3|newStackDevice,updateAddresses,WriteInboundBuffersWithUser,writeBuffers|离 3861f71a3 ≈c07264ab1|未定位|
|1595 3adaf962a|transport/openvpn/device_system.go|M +45/−23|newSystemDevice,startLocked,UpdateConfiguration,blockIPv6Enabled,writeBuffers…|离 3861f71a3|未定位|
|1595 3adaf962a|transport/openvpn/device_system_stack.go|M +14/−14|UpdateConfiguration,WriteInboundBuffersWithUser,writeBuffers|离 3861f71a3|未定位|
|1595 3adaf962a|transport/wireguard/device_system.go|M +4/−5|newSystemDevice,Start|离 10b0c6df0 ≈76b2bf1af|ARCH-01/FIX-01 同路径|
|1595 3adaf962a|transport/wireguard/endpoint.go|M +28/−3|Teardown,DialContext,ListenPacket,upLocked,Resume…|离 49ba949d8|ARCH-01/FIX-01 同路径|
|1595 3adaf962a|transport/wireguard/port.go|M +3/−0|WritePackets|离 1d29ca925|ARCH-01/FIX-01 同路径|
|1602 49ba949d8|transport/wireguard/endpoint.go|M +7/−1|Resume|离 1d29ca925|ARCH-01/FIX-01 同路径|
|1603 8cbb4124d|route/conn_halfclose_idle_lx.go|A +168/−0|lxHalfCloseWatch,touch,lxHalfCloseArm,lxHalfCloseOf,expire…|同 933bc5595 ≈933bc5595|MEM-05 route/conn_halfclose.go|
|1604 de4965ddb|route/conn.go|M +2/−0|NewConnection,finishConnectionCopy|改 933bc5595 ≈933bc5595|MEM-05 同路径|
|1611 933bc5595|route/conn.go|M +2/−0|NewConnection,finishConnectionCopy|改 810351fd0 ≈de4965ddb|MEM-05 同路径|
|1611 933bc5595|route/conn_halfclose_idle_lx.go|A +168/−0|lxHalfCloseWatch,touch,lxHalfCloseArm,lxHalfCloseOf,expire…|同  ≈8cbb4124d|MEM-05 route/conn_halfclose.go|
|1615 d5b7200f0|daemon/instance.go|M +2/−6|newInstance,Close|改 be825e366 ≈be825e366|MEM-07 同路径|
|1615 d5b7200f0|daemon/instance_stdlogger_lx.go|D +0/−35|set,restore|离 be825e366 ≈be825e366|MEM-07 daemon/started_service.go|
|1615 d5b7200f0|experimental/libbox/oom_report.go|M +1/−1|OOMRecorderOptions|改 be825e366 ≈be825e366|MEM-07 同路径|
|1615 d5b7200f0|experimental/libbox/platform_retain_lx.go|M +0/−15|releaseNetworkManagerLx,Trace,Debug,Info,Warn…|改 be825e366 ≈be825e366|MEM-07 experimental/libbox/command_server.go|
|1615 d5b7200f0|experimental/libbox/power_report.go|M +2/−1|PowerReportOptions|改 be825e366 ≈be825e366|MEM-07 同路径|
|1615 d5b7200f0|protocol/socks/outbound.go|M +0/−5|NewOutbound|改 be825e366 ≈be825e366|同路径|
|1615 d5b7200f0|protocol/socks/udp_associate_lx.go|D +0/−82|newRelayDialer,DialContext,Upstream,relayAddress|离 be825e366 ≈be825e366|未定位|
|1615 d5b7200f0|protocol/tailscale/close_netstack_lx.go|D +0/−58|closeServerLx,closeNetstackQueueLx|离 |FIX-08 protocol/tailscale/endpoint.go|
|1615 d5b7200f0|protocol/tailscale/endpoint.go|M +2/−2|postStart|改 810351fd0|FIX-08 同路径|
|1615 d5b7200f0|protocol/tailscale/inbound_udp_timeout_lx.go|D +0/−35|newInboundPacketConnectionLx|离 3c376d02f|FIX-08 protocol/tailscale/endpoint.go|
|1618 3ba892aab|option/lx.go|M +18/−1|ResolveLX|改 be825e366 ≈be825e366|未定位|
|1618 3ba892aab|option/lx_fast_fail.go|A +327/−0|UnmarshalJSON,MarshalJSON,DescribeSchema,Resolve,Enabled…|改 be825e366 ≈be825e366|未定位|
|1618 3ba892aab|option/rule.go|M +4/−0|UnmarshalJSONContext|改 bbf769df3|同路径|
|1618 3ba892aab|option/rule_action.go|M +3/−2|UnmarshalJSON|改 be825e366 ≈be825e366|同路径|
|1619 cb73a0553|route/rule/rule_action.go|M +2/−0|NewRuleAction|改 be825e366 ≈be825e366|JJB-ARCH-03 同路径|
|1620 81c260511|protocol/openconnect/fast_fail_lx.go|A +27/−0|FastFailAddressesLx|同 be825e366 ≈be825e366|未定位|
|1620 81c260511|protocol/openvpn/fast_fail_lx.go|A +37/−0|FastFailAddressesLx,fastFailSessionAddressesLx|同 be825e366 ≈be825e366|未定位|
|1620 81c260511|protocol/wireguard/fast_fail_lx.go|A +24/−0|FastFailAddressesLx,FastFailAllowedLx|改 be825e366 ≈be825e366|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1620 81c260511|transport/wireguard/fast_fail_lx.go|A +23/−0|AllowedContainsLx|离 be825e366 ≈be825e366|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1621 b1cdf8e04|route/fast_fail_lx.go|A +297/−0|fastFailFromContextLx,fastFailPacketVersionLx,fastFailDestinationLx,fastFailJudgeLx,fastFailOutboundLx…|改 be825e366 ≈be825e366|JJB-ARCH-03 route/route.go|
|1621 b1cdf8e04|route/router.go|M +4/−0|NewRouter|改 be825e366|JJB-ARCH-03 同路径|
|1622 ce98f86de|route/route.go|M +22/−2|PreMatch|改 be825e366 ≈be825e366|JJB-ARCH-03 同路径|
|1629 bbf769df3|option/rule.go|M +3/−1|UnmarshalJSONContext|改 be825e366|同路径|
|1636 be825e366|daemon/instance.go|M +2/−6|newInstance,Close|改 f6a4c4785 ≈d5b7200f0|MEM-07 同路径|
|1636 be825e366|daemon/instance_stdlogger_lx.go|D +0/−35|set,restore|离  ≈d5b7200f0|MEM-07 daemon/started_service.go|
|1636 be825e366|experimental/libbox/oom_report.go|M +1/−1|OOMRecorderOptions|改 eff903cb0 ≈d5b7200f0|MEM-07 同路径|
|1636 be825e366|experimental/libbox/platform_retain_lx.go|M +0/−15|releaseNetworkManagerLx,Trace,Debug,Info,Warn…|改 a9ed5b201 ≈d5b7200f0|MEM-07 experimental/libbox/command_server.go|
|1636 be825e366|experimental/libbox/power_report.go|M +2/−1|PowerReportOptions|改 bdce23450 ≈d5b7200f0|MEM-07 同路径|
|1636 be825e366|option/lx.go|M +18/−1|ResolveLX|改 f2751f14e ≈3ba892aab|未定位|
|1636 be825e366|option/lx_fast_fail.go|A +327/−0|UnmarshalJSON,MarshalJSON,DescribeSchema,Resolve,Enabled…|改 01d5cfa9d ≈3ba892aab|未定位|
|1636 be825e366|option/rule.go|M +6/−0|UnmarshalJSONContext|改 71f8737c7|同路径|
|1636 be825e366|option/rule_action.go|M +3/−2|UnmarshalJSONContext|改 0504d723e ≈3ba892aab|同路径|
|1636 be825e366|protocol/group/urltest.go|M +2/−0|performSelectionUpdate|改 7d46d1726 ≈1990d2142|JJB-ARCH-03 同路径|
|1636 be825e366|protocol/group/urltest_selected_lx.go|M +31/−1|setSelectedUDPLx,logSwitchLx,memberStateLx|同  ≈1990d2142|JJB-ARCH-03 protocol/group/selector.go|
|1636 be825e366|protocol/group/urltest_urgent_lx.go|M +1/−0|reselectLost|改 99894e209 ≈1990d2142|JJB-ARCH-03 protocol/group/selector.go|
|1636 be825e366|protocol/openconnect/fast_fail_lx.go|A +27/−0|FastFailAddressesLx|同  ≈81c260511|未定位|
|1636 be825e366|protocol/openvpn/fast_fail_lx.go|A +37/−0|FastFailAddressesLx,fastFailSessionAddressesLx|同  ≈81c260511|未定位|
|1636 be825e366|protocol/socks/outbound.go|M +0/−5|NewOutbound|改 cabe4b238 ≈d5b7200f0|同路径|
|1636 be825e366|protocol/socks/udp_associate_lx.go|D +0/−82|newRelayDialer,DialContext,Upstream,relayAddress|离  ≈d5b7200f0|未定位|
|1636 be825e366|protocol/wireguard/fast_fail_lx.go|A +24/−0|FastFailAddressesLx,FastFailAllowedLx|改 b7cc4b827 ≈81c260511|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1636 be825e366|route/fast_fail_lx.go|A +297/−0|fastFailFromContextLx,fastFailPacketVersionLx,fastFailDestinationLx,fastFailJudgeLx,fastFailOutboundLx…|改 a9ed5b201 ≈b1cdf8e04|JJB-ARCH-03 route/route.go|
|1636 be825e366|route/route.go|M +22/−2|PreMatch|改 248cbc9fa ≈ce98f86de|JJB-ARCH-03 同路径|
|1636 be825e366|route/router.go|M +3/−0|NewRouter|改 63e18b4da|JJB-ARCH-03 同路径|
|1636 be825e366|route/rule/rule_action.go|M +2/−0|NewRuleAction|改 5a39cd6ce ≈cb73a0553|JJB-ARCH-03 同路径|
|1636 be825e366|transport/wireguard/fast_fail_lx.go|A +23/−0|AllowedContainsLx|离 b7cc4b827 ≈81c260511|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
