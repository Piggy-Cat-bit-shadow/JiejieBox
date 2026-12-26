# CODE 文件事件 3

[提交目录](commits.md) · [主报告](../JiejieBox-LX-1.15全量修复与架构演进三方对照调查台账.md)

记录第一父差异。符号优先列变动函数或测试，其次列新增调用线索，至多五项。多父提交另查侧线合入点。仅保留任务文档主版本。

|序号/提交|LX 路径|动作/行数|符号/依赖|末态/后继/同补丁|JJB 对照|
|---|---|---|---|---|---|
|1637 0e281b104|common/dialer/default.go|M +3/−3|NewDefault|改 eff903cb0 ≈f5bd99fde|同路径|
|1639 810351fd0|adapter/inbound.go|M +0/−1||改 5a39cd6ce ≈f5bd99fde|同路径|
|1639 810351fd0|protocol/tailscale/endpoint.go|M +2/−1|NewPacketConnectionEx|改 d667b3cac ≈f5bd99fde|FIX-08 同路径|
|1639 810351fd0|route/conn.go|M +0/−3|NewPacketConnection|改 e1144d856 ≈f5bd99fde|MEM-05 同路径|
|1640 1d29ca925|transport/wireguard/endpoint.go|M +1/−17|DialContext,ListenPacket,upLocked,BindUpdate,updateNetworkPause|离 d667b3cac|ARCH-01/FIX-01 同路径|
|1640 1d29ca925|transport/wireguard/port.go|M +0/−3|WritePackets|离 d667b3cac ≈f5bd99fde|ARCH-01/FIX-01 同路径|
|1641 3861f71a3|protocol/openvpn/server.go|M +14/−44|NewServerEndpoint,readLoop,DetachReturn,JudgeFlowWithUser,NewDNSPacketWithUser…|改 10b0c6df0 ≈f5bd99fde|同路径|
|1641 3861f71a3|transport/openvpn/device.go|M +3/−5|writeOutbound,processInboundBuffers|离 10b0c6df0 ≈f5bd99fde|未定位|
|1641 3861f71a3|transport/openvpn/device_stack.go|M +3/−34|newStackDevice,updateAddresses,WriteInboundBuffersWithUser,writeBuffers|离 10b0c6df0 ≈f5bd99fde|未定位|
|1641 3861f71a3|transport/openvpn/device_system.go|M +2/−6|blockIPv6Enabled,WriteInboundBuffersWithUser,writeBuffers|离 10b0c6df0 ≈f5bd99fde|未定位|
|1641 3861f71a3|transport/openvpn/device_system_stack.go|M +6/−10|UpdateConfiguration,WriteInboundBuffersWithUser,writeBuffers|离 10b0c6df0 ≈f5bd99fde|未定位|
|1645 5bc58e5eb|protocol/cloudflare/inbound.go|M +1/−1||改 a9ed5b201 ≈f5bd99fde|同路径|
|1650 0504d723e|option/rule_action.go|M +3/−3|MarshalJSON|改 adbfaf7bd ≈f5bd99fde|同路径|
|1652 0a2101b86|common/httpclient/apple_transport_darwin.go|M +3/−16|newAppleTransport,newAppleSessionConfig,RoundTrip|改 9a8935de4 ≈f5bd99fde|ARCH-06 同路径|
|1652 0a2101b86|common/httpclient/client.go|M +3/−5|newTransport|改 1b36abd16 ≈f5bd99fde|ARCH-06 同路径|
|1652 0a2101b86|common/httpclient/helpers.go|M +3/−20|mustGetBody|改 d718b0c41 ≈f5bd99fde|ARCH-06 同路径|
|1652 0a2101b86|common/httpclient/http1_transport.go|M +2/−4|newHTTP1Transport|改 1b36abd16 ≈f5bd99fde|ARCH-06 同路径|
|1652 0a2101b86|common/httpclient/http2_fallback_transport.go|M +2/−18|newHTTP2FallbackTransport,isH2Fallback,markH2Fallback,roundTrip|离 d718b0c41 ≈f5bd99fde|ARCH-06 同路径|
|1652 0a2101b86|common/httpclient/http3_transport.go|M +9/−52|newHTTP3RoundTripper,roundTripHTTP3,roundTripHTTP3Race,Close,h2FallbackRoundTrip…|改 2c8be1ce8 ≈f5bd99fde|ARCH-06 同路径|
|1654 f6a4c4785|cmd/sing-box/cmd_check.go|M +1/−1|init|同 a9ed5b201 ≈f5bd99fde|同路径|
|1654 f6a4c4785|cmd/sing-box/cmd_format.go|M +1/−1|init|同 a9ed5b201 ≈f5bd99fde|同路径|
|1654 f6a4c4785|cmd/sing-box/cmd_merge.go|M +1/−1|init|改 a9ed5b201 ≈f5bd99fde|同路径|
|1654 f6a4c4785|cmd/sing-box/cmd_run.go|M +20/−17|readConfigAt,readConfig,readConfigAndMerge,mergeOptionsList,create…|改 a9ed5b201 ≈f5bd99fde|同路径|
|1654 f6a4c4785|cmd/sing-box/cmd_tools.go|M +1/−1|init|改 a9ed5b201 ≈f5bd99fde|同路径|
|1654 f6a4c4785|daemon/deprecated.go|D +0/−29|ReportDeprecated,Get|离 a9ed5b201 ≈f5bd99fde|MEM-07 daemon/started_service.go|
|1654 f6a4c4785|daemon/instance.go|M +1/−2|newInstance|改 eedc6826f ≈f5bd99fde|MEM-07 同路径|
|1654 f6a4c4785|daemon/started_service.go|M +1/−5|GetDeprecatedWarnings|改 eff903cb0 ≈f5bd99fde|MEM-07 同路径|
|1654 f6a4c4785|experimental/deprecated/manager.go|M +37/−0|Report,ContextWithCollector,ReportDeprecated,Take|同 a9ed5b201 ≈f5bd99fde|同路径|
|1656 b77db732d|option/acme.go|M +5/−5||同 1cf53eb4b ≈1cf53eb4b|同路径|
|1656 b77db732d|option/hysteria.go|M +1/−1||同 1cf53eb4b ≈1cf53eb4b|同路径|
|1656 b77db732d|option/hysteria2.go|M +9/−9||同 1cf53eb4b ≈1cf53eb4b|同路径|
|1656 b77db732d|option/openvpn.go|M +20/−20||改 d667b3cac ≈1cf53eb4b|同路径|
|1656 b77db732d|option/route.go|M +1/−1||改 1cf53eb4b ≈1cf53eb4b|同路径|
|1656 b77db732d|option/ssh.go|M +1/−1||同 1cf53eb4b ≈1cf53eb4b|同路径|
|1656 b77db732d|option/tailscale.go|M +1/−1||改 d667b3cac ≈1cf53eb4b|FIX-08 同路径|
|1656 b77db732d|option/tls.go|M +48/−48|ReplaceInboundTLSOptions|改 9a8935de4 ≈1cf53eb4b|同路径|
|1656 b77db732d|option/types.go|M +17/−0|UnmarshalJSONContext,DescribeSchema|同 1cf53eb4b ≈1cf53eb4b|同路径|
|1656 b77db732d|option/wireguard.go|M +7/−7||改 d667b3cac ≈1cf53eb4b|ARCH-01/FIX-01 同路径|
|1657 eedc6826f|adapter/platform.go|M +17/−0|UsePlatformAutoRedirect,CreateAutoRedirect,Close,UpdateRouteAddressSet|改 eff903cb0 ≈071056b98|同路径|
|1657 eedc6826f|common/srs/binary.go|M +4/−4|readDefaultRule,writeDefaultRule|改 35a4b1842 ≈071056b98|同路径|
|1657 eedc6826f|common/srs/ip_cidr.go|M +41/−2|readPrefix,ReadPrefix,writePrefix,WritePrefix,WriteRouteAddressSet…|同 071056b98 ≈071056b98|同路径|
|1657 eedc6826f|daemon/instance.go|M +1/−1|newInstance|改 c050da825 ≈071056b98|MEM-07 同路径|
|1657 eedc6826f|experimental/boxdd/platform_linux.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|同 071056b98 ≈071056b98|同路径|
|1657 eedc6826f|experimental/boxdd/platform_windows.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 835a7d843 ≈071056b98|同路径|
|1657 eedc6826f|experimental/libbox/config.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 f084c7b87 ≈071056b98|MEM-07 同路径|
|1657 eedc6826f|experimental/libbox/platform.go|M +14/−0|UsePlatformAutoRedirect,CreateAutoRedirect,JudgeFlow,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 eff903cb0 ≈071056b98|MEM-07 同路径|
|1657 eedc6826f|experimental/libbox/redirect.go|A +121/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 72446e1f4 ≈071056b98|MEM-07 同路径|
|1657 eedc6826f|experimental/libbox/redirect_linux.go|A +153/−0|NewAutoRedirectService,Close,UpdateRouteAddressSet,JudgeFlow,NewConnectionEx…|改 094b806e9 ≈071056b98|MEM-07 同路径|
|1657 eedc6826f|experimental/libbox/redirect_stub.go|A +9/−0|NewAutoRedirectService|改 3e605f6f3 ≈071056b98|MEM-07 同路径|
|1657 eedc6826f|experimental/libbox/service.go|M +74/−0|Close,UsePlatformAutoRedirect,CreateAutoRedirect,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 eff903cb0 ≈071056b98|MEM-07 同路径|
|1657 eedc6826f|option/tun.go|M +1/−0||改 e1144d856 ≈071056b98|同路径|
|1657 eedc6826f|protocol/tun/inbound.go|M +112/−80|RegisterInbound,NewInbound,Start,routeAddressSetPrefixes,JudgeFlow…|改 e1144d856 ≈071056b98|ARCH-02 同路径|
|1657 eedc6826f|protocol/tun/redirect_platform_linux.go|A +96/−0|newPlatformAutoRedirect,Start,routeAddressSetFileDescriptor,UpdateRouteAddressSet,Close|改 aee002dfb ≈071056b98|ARCH-02 同路径|
|1657 eedc6826f|protocol/tun/redirect_platform_other.go|A +12/−0|newPlatformAutoRedirect|同 071056b98 ≈071056b98|ARCH-02 同路径|
|1658 40958d644|protocol/anytls/client_metadata.go|D +0/−64|sessionClientOf,rewriteClientMetadata|离 0797627d7 ≈0797627d7|未定位|
|1658 40958d644|protocol/anytls/inbound.go|M +11/−9|NewInbound|同 a9ed5b201 ≈0797627d7|同路径|
|1658 40958d644|protocol/anytls/outbound.go|M +15/−38|NewOutbound,Start,createProxy,DialContext|改 34717e4d8 ≈0797627d7|同路径|
|1659 35a4b1842|common/ipset/set.go|A +149/−0|FromIPSet,FromRanges,Ranges4,Ranges6,Contains…|改 63e18b4da ≈9018ba8aa|同路径|
|1659 35a4b1842|common/srs/binary.go|M +86/−46|Read,Write,readRule,writeRule,readDefaultRule…|改 6fd308120 ≈9018ba8aa|同路径|
|1659 35a4b1842|common/srs/ip_set.go|M +63/−38|readIPSet,readIPSetAddr,writeIPSet,writeIPSetAddr|同 9018ba8aa ≈9018ba8aa|同路径|
|1659 35a4b1842|common/srs/mmap.go|A +403/−0|writeMatcher,writeAdGuardMatcher,writeIPSet,WriteMmap,size…|同 9018ba8aa ≈9018ba8aa|同路径|
|1659 35a4b1842|common/srs/mmap_stub.go|A +13/−0|mmapFile|同 9018ba8aa ≈9018ba8aa|同路径|
|1659 35a4b1842|common/srs/mmap_unix.go|A +20/−0|mmapFile|同 9018ba8aa ≈9018ba8aa|同路径|
|1659 35a4b1842|option/rule_set.go|M +3/−4||改 71f8737c7 ≈9018ba8aa|同路径|
|1659 35a4b1842|route/rule/rule_item_cidr.go|M +4/−3|NewIPCIDRItem,NewRawIPCIDRItem|改 6fd308120 ≈9018ba8aa|JJB-ARCH-03 同路径|
|1659 35a4b1842|route/rule/rule_set.go|M +1/−1|extractIPSetFromRule|改 f4c34447c ≈9018ba8aa|JJB-ARCH-03 同路径|
|1659 35a4b1842|route/rule/rule_set_local.go|M +1/−2|reloadFile|改 63e18b4da ≈9018ba8aa|JJB-ARCH-03 同路径|
|1659 35a4b1842|route/rule/rule_set_mmap_ios.go|A +44/−0|mmapRuleSet,writeAndMmapRuleSet|改 63e18b4da ≈9018ba8aa|JJB-ARCH-03 同路径|
|1659 35a4b1842|route/rule/rule_set_mmap_stub.go|A +14/−0|mmapRuleSet|改 63e18b4da ≈9018ba8aa|JJB-ARCH-03 同路径|
|1659 35a4b1842|route/rule/rule_set_remote.go|M +1/−1|loadBytes|改 63e18b4da ≈9018ba8aa|JJB-ARCH-03 同路径|
|1660 e8bce4810|adapter/experimental.go|M +1/−0|Flush|同 d4906b8c5 ≈d4906b8c5|同路径|
|1660 e8bce4810|dns/transport/fakeip/store.go|M +1/−4|Create|改 6f6f9ec64 ≈d4906b8c5|FIX-04 同路径|
|1660 e8bce4810|experimental/cachefile/cache.go|M +74/−54|New,Start,startCacheCleanup,start,resetDB|改 6f6f9ec64 ≈d4906b8c5|JJB-ARCH-07 同路径|
|1660 e8bce4810|experimental/cachefile/dns_cache.go|M +44/−91|StoreDNS,LoadDNSCache,queueDNSCacheSave,flushPendingDNSCache,flushPendingDNSCacheWith…|改 6f6f9ec64 ≈d4906b8c5|JJB-ARCH-07 同路径|
|1660 e8bce4810|experimental/cachefile/fakeip.go|M +87/−66|FakeIPMetadata,deleteFakeIPRange,queueFakeIP,putFakeIP,FakeIPLoad…|改 6f6f9ec64 ≈d4906b8c5|JJB-ARCH-07 同路径|
|1660 e8bce4810|experimental/cachefile/pending.go|A +152/−0|newPendingWrites,enqueueLocked,loopFlush,Flush,writePending…|改 6f6f9ec64 ≈d4906b8c5|JJB-ARCH-07 同路径|
|1660 e8bce4810|experimental/cachefile/rdrc.go|M +30/−68|RDRCTimeout,LoadRDRC,queueRDRC|同 d4906b8c5 ≈d4906b8c5|JJB-ARCH-07 同路径|
|1660 e8bce4810|option/experimental.go|M +16/−8|import|改 d4906b8c5 ≈d4906b8c5|同路径|
|1660 e8bce4810|service/oomkiller/service.go|M +1/−1|startTimer|改 e1144d856 ≈d4906b8c5|同路径|
|1660 e8bce4810|service/oomkiller/timer.go|M +12/−3|newAdaptiveTimer,poll,belowTrigger,releaseMemory|改 e1144d856 ≈d4906b8c5|同路径|
|1660 e8bce4810|service/oomkiller/timer_darwin.go|M +1/−4|releaseMemory|同 d4906b8c5 ≈d4906b8c5|未定位|
|1661 34717e4d8|protocol/anytls/outbound.go|M +13/−1|RegisterOutbound,MultiplexEnabled,InterfaceUpdated,CloseIdleConnections|改 d667b3cac ≈cd7b85f4f|同路径|
|1662 d667b3cac|adapter/endpoint.go|M +6/−0|OnDemand,SetKeepIdleConnections|同 8d035c948 ≈8d035c948|同路径|
|1662 d667b3cac|common/urltest/urltest.go|M +2/−0|URLTest|改 8d035c948 ≈8d035c948|同路径|
|1662 d667b3cac|option/openconnect.go|M +1/−0||同 8d035c948 ≈8d035c948|同路径|
|1662 d667b3cac|option/openvpn.go|M +1/−0||改 e61b468d7 ≈8d035c948|同路径|
|1662 d667b3cac|option/tailscale.go|M +1/−0||改 bd358c670 ≈8d035c948|FIX-08 同路径|
|1662 d667b3cac|option/wireguard.go|M +1/−0||改 1cf53eb4b ≈8d035c948|ARCH-01/FIX-01 同路径|
|1662 d667b3cac|protocol/anytls/outbound.go|M +5/−1|InterfaceUpdated,SetKeepIdleConnections|同 0797627d7 ≈8d035c948|同路径|
|1662 d667b3cac|protocol/openconnect/client.go|M +58/−4|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 10b0c6df0 ≈8d035c948|同路径|
|1662 d667b3cac|protocol/openvpn/client.go|M +58/−4|NewClientEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 10b0c6df0 ≈8d035c948|同路径|
|1662 d667b3cac|protocol/tailscale/endpoint.go|M +150/−0|NewEndpoint,postStart,watchState,InterfaceUpdated,OnDemand…|改 10b0c6df0 ≈8d035c948|FIX-08 同路径|
|1662 d667b3cac|protocol/tailscale/port.go|M +1/−0|WritePackets|改 10b0c6df0 ≈8d035c948|FIX-08 同路径|
|1662 d667b3cac|protocol/wireguard/endpoint.go|M +11/−0|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections|改 10b0c6df0 ≈8d035c948|ARCH-01/FIX-01 同路径|
|1662 d667b3cac|route/reference.go|M +62/−8|NewReferenceManager,Start,update,applyKeepIdle|改 93f20e012 ≈8d035c948|ARCH-05 同路径|
|1662 d667b3cac|transport/wireguard/endpoint.go|M +67/−18|Start,DialContext,ListenPacket,SetIdle,resume…|离 10b0c6df0 ≈8d035c948|ARCH-01/FIX-01 同路径|
|1662 d667b3cac|transport/wireguard/port.go|M +2/−1|PortMTU|离 102b4f6ee ≈8d035c948|ARCH-01/FIX-01 同路径|
|1663 eff903cb0|adapter/platform.go|M +5/−5||改 071056b98 ≈e4ae5cc64|同路径|
|1663 eff903cb0|common/dialer/default.go|M +2/−2|dialAttribution|改 e1144d856 ≈e4ae5cc64|同路径|
|1663 eff903cb0|common/process/searcher_darwin_shared.go|M +33/−22|find,parseDarwinConnectionEntry|同 e4ae5cc64 ≈e4ae5cc64|同路径|
|1663 eff903cb0|common/process/searcher_linux.go|M +2/−2|FindProcessInfo|改 3578b7cb6 ≈e4ae5cc64|同路径|
|1663 eff903cb0|common/process/searcher_windows.go|M +35/−4|Close,getServiceDLLPath|改 5f9ad75fb ≈e4ae5cc64|同路径|
|1663 eff903cb0|daemon/started_service.go|M +4/−2|buildConnectionProto|改 e6c0a9b72 ≈e4ae5cc64|MEM-07 同路径|
|1663 eff903cb0|experimental/clashapi/connections.go|M +4/−4|MarshalJSON|同 e4ae5cc64 ≈e4ae5cc64|同路径|
|1663 eff903cb0|experimental/libbox/connection_owner_darwin.go|M +5/−2|FindConnectionOwner|改 f084c7b87 ≈e4ae5cc64|MEM-07 同路径|
|1663 eff903cb0|experimental/libbox/oom_report.go|M +4/−4|buildOOMConnection|改 bdce23450 ≈e4ae5cc64|MEM-07 同路径|
|1663 eff903cb0|experimental/libbox/platform.go|M +9/−0|SetProcessPaths,ProcessPaths|改 bb07e234d ≈e4ae5cc64|MEM-07 同路径|
|1663 eff903cb0|experimental/libbox/service.go|M +8/−4|FindConnectionOwner|改 bb07e234d ≈e4ae5cc64|MEM-07 同路径|
|1663 eff903cb0|route/process_cache.go|M +7/−6|searchProcessInfo|改 f4c34447c ≈e4ae5cc64|JJB-ARCH-03 同路径|
|1663 eff903cb0|route/rule/rule_item_package_name.go|M +2/−2|NewPackageNameItem|同 e4ae5cc64 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|1663 eff903cb0|route/rule/rule_item_package_name_regex.go|M +2/−2|NewPackageNameRegexItem|同 e4ae5cc64 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|1663 eff903cb0|route/rule/rule_item_process_name.go|M +5/−2|NewProcessItem|改 94d6bf110 ≈1607b7c69|JJB-ARCH-03 同路径|
|1663 eff903cb0|route/rule/rule_item_process_path.go|M +3/−6|Match|改 94d6bf110 ≈1607b7c69|JJB-ARCH-03 同路径|
|1663 eff903cb0|route/rule/rule_item_process_path_regex.go|M +3/−2|NewProcessPathRegexItem|同 e4ae5cc64 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|1663 eff903cb0|service/powerreport/record.go|M +1/−1||同 e4ae5cc64 ≈e4ae5cc64|同路径|
|1663 eff903cb0|service/resolved/resolve1.go|M +6/−6|createMetadata,log,logRequest|同 e4ae5cc64 ≈e4ae5cc64|同路径|
|1664 3578b7cb6|common/process/searcher_linux.go|M +20/−15|FindProcessInfo,resolveSocketByNetlink,findProcessPath,findProcessPaths,buildProcessPaths|改 f4c34447c ≈c896a3dfa|同路径|
|1665 93f20e012|route/reference.go|M +0/−5|update|改 b639afdff ≈9e81e3361|ARCH-05 同路径|
|1666 e1144d856|adapter/network.go|M +1/−0|ReleaseMemory|改 72446e1f4 ≈ab0e167c1|同路径|
|1666 e1144d856|common/dialer/default.go|M +15/−12|NewDefault|改 1561c2b10 ≈ab0e167c1|同路径|
|1666 e1144d856|common/listener/listener_udp.go|M +1/−0|DialContext|改 7c361319f ≈1f18ded09|同路径|
|1666 e1144d856|common/listener/socket_buffer_bsd.go|A +20/−0|import,OnceValue,SysctlUint32,sbreserve|同 ab0e167c1 ≈ab0e167c1|同路径|
|1666 e1144d856|common/listener/socket_buffer_other.go|A +11/−0|UDPSocketBufferSize|同 ab0e167c1 ≈ab0e167c1|同路径|
|1666 e1144d856|constant/network.go|M +2/−0||同 ab0e167c1 ≈ab0e167c1|同路径|
|1666 e1144d856|experimental/deprecated/constants.go|M +10/−0||改 adbfaf7bd ≈ab0e167c1|同路径|
|1666 e1144d856|experimental/libbox/setup.go|M +1/−1|ReloadSetupOptions|改 835a7d843 ≈ab0e167c1|MEM-07 同路径|
|1666 e1144d856|option/tun.go|M +3/−1||改 461c9dc6a ≈ab0e167c1|同路径|
|1666 e1144d856|protocol/tun/inbound.go|M +27/−3|NewInbound,Start|改 36001cc46 ≈ab0e167c1|ARCH-02 同路径|
|1666 e1144d856|route/conn.go|M +121/−27|CloseAll,NewConnection,NewPacketConnection,packetConnectionCopy,Attach…|改 5a39cd6ce ≈ab0e167c1|MEM-05 同路径|
|1666 e1144d856|route/network.go|M +10/−0|FlushSystemDNSCache,ReleaseMemory|改 72446e1f4 ≈ab0e167c1|JJB-ARCH-03 同路径|
|1666 e1144d856|route/splice.go|A +321/−0|unwrapSpliceTarget,spliceClose,spliceConnection,unwrapSpliceSource,takeCached…|同 ab0e167c1 ≈ab0e167c1|JJB-ARCH-03 同路径|
|1666 e1144d856|service/oomkiller/promote.go|M +3/−3|PromoteDraft,draftNotable,promoteDirectory|同 ab0e167c1 ≈ab0e167c1|同路径|
|1666 e1144d856|service/oomkiller/recorder.go|M +1/−1|WriteReport|改 4a631e3a1 ≈ab0e167c1|同路径|
|1666 e1144d856|service/oomkiller/service.go|M +13/−3|NewService,MemoryPressure,startTimer|改 10b0c6df0 ≈ab0e167c1|同路径|
|1666 e1144d856|service/oomkiller/timer.go|M +101/−13|buildTimerConfig,newAdaptiveTimer,poll,resetDue,releaseIdleMemory…|改 d4906b8c5 ≈ab0e167c1|同路径|
|1667 10b0c6df0|include/openconnect_stub.go|M +0/−3||同 ea1d4fbac ≈ea1d4fbac|同路径|
|1667 10b0c6df0|include/openvpn_stub.go|M +0/−6||同 ea1d4fbac ≈ea1d4fbac|同路径|
|1667 10b0c6df0|protocol/openconnect/client.go|M +12/−10|NewEndpoint,Start|改 102b4f6ee ≈ea1d4fbac|同路径|
|1667 10b0c6df0|protocol/openvpn/client.go|M +12/−10|NewClientEndpoint,Start|改 102b4f6ee ≈ea1d4fbac|同路径|
|1667 10b0c6df0|protocol/openvpn/server.go|M +12/−9|NewServerEndpoint,validateServerTopology,Start|改 102b4f6ee ≈ea1d4fbac|同路径|
|1667 10b0c6df0|protocol/tailscale/certificate.go|M +1/−1||改 ea1d4fbac ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/certificate_provider.go|M +1/−1||改 fbeff8d3b ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/dns_transport.go|M +1/−1||改 bb07e234d ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/endpoint.go|M +35/−139|NewEndpoint,Start,postStart,DialContext,listenPacketWithAddress…|改 bd358c670 ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/hostinfo_tvos.go|M +1/−1||离 ea1d4fbac ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/ping.go|M +1/−1||改 ea1d4fbac ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/port.go|M +1/−1||改 102b4f6ee ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/status.go|M +1/−1||改 ea1d4fbac ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/taildrop.go|M +1/−1||改 ec51bb57a ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/taildrop_send.go|M +1/−1||改 ec51bb57a ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tailssh/recording.go|M +1/−1||离 1f436009a ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tailssh/server.go|M +1/−1||改 1f436009a ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tailssh/server_helper_unix.go|M +1/−1||改 1f436009a ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tailssh/server_helper_windows.go|M +1/−1||改 1f436009a ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tailssh/session.go|M +1/−1||改 561728142 ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tailssh/session_android.go|M +1/−1||改 8762d1760 ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tailssh/session_ios.go|M +1/−1||同 ea1d4fbac ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tailssh/session_platform.go|M +1/−1||改 561728142 ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tailssh/session_unix.go|M +1/−1||改 8762d1760 ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tailssh/session_windows.go|M +1/−1||改 561728142 ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tailssh/switch_user_linux.go|M +1/−1||同 ea1d4fbac ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tailssh/switch_user_other.go|M +1/−1||同 ea1d4fbac ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tailssh/user.go|M +1/−1||改 1f436009a ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tailssh/user_android.go|M +1/−1||改 8762d1760 ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tailssh/user_unix.go|M +1/−1||改 8762d1760 ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tailssh/user_windows.go|M +1/−1||改 8762d1760 ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tun_device_unix.go|M +1/−1||离 ec51bb57a ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/tailscale/tun_device_windows.go|M +1/−1||离 ec51bb57a ≈ea1d4fbac|FIX-08 同路径|
|1667 10b0c6df0|protocol/wireguard/endpoint.go|M +5/−1|NewEndpoint,Start|改 248cbc9fa ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|1667 10b0c6df0|service/derp/service.go|M +1/−1||改 bd358c670 ≈ea1d4fbac|同路径|
|1667 10b0c6df0|service/oomkiller/service.go|M +8/−0|NewService,MemoryPressure|改 d4906b8c5 ≈ea1d4fbac|同路径|
|1667 10b0c6df0|transport/openconnect/device.go|M +31/−17|NewDevice,newStack|离 102b4f6ee ≈ea1d4fbac|未定位|
|1667 10b0c6df0|transport/openconnect/device_stack.go|M +44/−269|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 102b4f6ee ≈ea1d4fbac|未定位|
|1667 10b0c6df0|transport/openconnect/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 ea1d4fbac ≈ea1d4fbac|未定位|
|1667 10b0c6df0|transport/openconnect/device_system.go|M +21/−36|newSystemDevice,startLocked,writePacket,interfaceDialer,DialContext|离 102b4f6ee ≈ea1d4fbac|未定位|
|1667 10b0c6df0|transport/openconnect/device_system_stack.go|M +6/−8|newSystemDevice,newStackDevice,Close|离 102b4f6ee ≈ea1d4fbac|未定位|
|1667 10b0c6df0|transport/openvpn/device.go|M +31/−17|NewDevice,newStack|离 102b4f6ee ≈ea1d4fbac|未定位|
|1667 10b0c6df0|transport/openvpn/device_stack.go|M +41/−266|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 102b4f6ee ≈ea1d4fbac|未定位|
|1667 10b0c6df0|transport/openvpn/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 ea1d4fbac ≈ea1d4fbac|未定位|
|1667 10b0c6df0|transport/openvpn/device_system.go|M +21/−39|newSystemDevice,startLocked,UpdateConfiguration,writePacket,interfaceDialer…|离 102b4f6ee ≈ea1d4fbac|未定位|
|1667 10b0c6df0|transport/openvpn/device_system_stack.go|M +6/−8|newSystemDevice,newStackDevice,Close|离 102b4f6ee ≈ea1d4fbac|未定位|
|1667 10b0c6df0|transport/wireguard/device.go|M +26/−5|NewDevice,newStack,deviceAddresses|离 ee76c985c ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|1667 10b0c6df0|transport/wireguard/device_stack.go|M +58/−239|DialContext,bindAddress,SetDevice,File,Read…|离 ee76c985c ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|1667 10b0c6df0|transport/wireguard/device_stack_gonet.go|D +0/−74|DialTCPWithBind|离 ea1d4fbac ≈ea1d4fbac|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1667 10b0c6df0|transport/wireguard/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 ea1d4fbac ≈ea1d4fbac|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1667 10b0c6df0|transport/wireguard/device_system.go|M +5/−19|Start|离 ee76c985c ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|1667 10b0c6df0|transport/wireguard/device_system_stack.go|M +68/−192|newSystemStackDevice,Write,Close,writeStack,isLocalDestination…|离 ee76c985c ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|1667 10b0c6df0|transport/wireguard/endpoint.go|M +17/−11|NewEndpoint,Initialize,Close|离 fdba2a507 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|1668 bd358c670|cmd/sing-box/cmd_generate_tailcat.go|A +42/−0|init,generateTailcatKey|同 0dc59c075 ≈0dc59c075|同路径|
|1668 bd358c670|constant/proxy.go|M +3/−0|ProxyDisplayName|改 102b4f6ee ≈0dc59c075|同路径|
|1668 bd358c670|include/registry.go|M +2/−0|InboundRegistry,OutboundRegistry|改 102b4f6ee ≈0dc59c075|同路径|
|1668 bd358c670|include/tailscale.go|M +10/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 0dc59c075 ≈0dc59c075|FIX-08 同路径|
|1668 bd358c670|include/tailscale_stub.go|M +14/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 0dc59c075 ≈0dc59c075|FIX-08 同路径|
|1668 bd358c670|option/tailcat.go|A +74/−0|MarshalJSON,UnmarshalJSON,DescribeSchema|改 0dc59c075 ≈0dc59c075|同路径|
|1668 bd358c670|option/tailscale.go|M +2/−0||改 1cf53eb4b ≈0dc59c075|FIX-08 同路径|
|1668 bd358c670|protocol/tailscale/endpoint.go|M +13/−135|Start,start,listenPacket,postStart|改 fdba2a507 ≈0dc59c075|FIX-08 同路径|
|1668 bd358c670|protocol/tailscale/system_binding.go|A +149/−0|newSystemBinding,hooks,watch|离 0dc59c075 ≈0dc59c075|FIX-08 同路径|
|1668 bd358c670|protocol/tailscale/tailcat_derp.go|A +171/−0|newTailcatDERP,start,resolve,fetchMap,staleOr…|改 be0456e75 ≈0dc59c075|FIX-08 同路径|
|1668 bd358c670|protocol/tailscale/tailcat_disco.go|A +101/−0|isTailcatMeowPacket,isTailcatMeowedPacket,encodeTailcatMeowPing,encodeTailcatMeowed,parseTailcatMeowPing…|离 0dc59c075 ≈0dc59c075|FIX-08 同路径|
|1668 bd358c670|protocol/tailscale/tailcat_inbound.go|A +251/−0|RegisterTailcatInbound,NewTailcatInbound,PublicKey,UserPublicKeys,References…|改 a9ed5b201 ≈0dc59c075|FIX-08 同路径|
|1668 bd358c670|protocol/tailscale/tailcat_key.go|A +74/−0|NewTailcatPrivateKey,TailcatPublicKey,TailcatDiscoPrivateKey,DecodeTailcatKey,EncodeTailcatKey…|改 0dc59c075 ≈0dc59c075|FIX-08 同路径|
|1668 bd358c670|protocol/tailscale/tailcat_node.go|A +639/−0|newTailcatNode,buildFilter,start,close,selfNode…|改 ec51bb57a ≈0dc59c075|FIX-08 同路径|
|1668 bd358c670|protocol/tailscale/tailcat_outbound.go|A +438/−0|RegisterTailcatOutbound,NewTailcatOutbound,Start,closeNodeLocked,acquire…|改 cabe4b238 ≈0dc59c075|FIX-08 同路径|
|1668 bd358c670|service/derp/service.go|M +40/−0|NewService,Start|改 8b1baf3f0 ≈0dc59c075|同路径|
|1669 5f9ad75fb|common/process/searcher_windows.go|M +1/−1|Close|改 f4c34447c ≈0b0b9e884|同路径|
|1670 71f8737c7|option/rule.go|M +2/−2||改 6fd308120 ≈66019b502|同路径|
|1670 71f8737c7|option/rule_dns.go|M +2/−2||改 6fd308120 ≈66019b502|同路径|
|1670 71f8737c7|option/rule_set.go|M +2/−2||改 6fd308120 ≈66019b502|同路径|
|1670 71f8737c7|schema/generator.go|M +33/−14|Describe,FlattenStruct,taggedFieldNode|改 6fd308120 ≈66019b502|同路径|
|1670 71f8737c7|schema/schema.go|M +33/−0|DurationNode,IPAddressNode,IPPrefixNode,IPAddressOrPrefixNode|同 66019b502 ≈66019b502|同路径|
|1671 32946849e|common/sniff/dns.go|M +65/−19|StreamDomainNameQuery,DomainNameQuery,verifyDNSQueryHeader|同 55167590a ≈55167590a|同路径|
|1672 36001cc46|protocol/tun/inbound.go|M +3/−0|routeAddressSetPrefixes|改 72446e1f4 ≈18faa1fe5|ARCH-02 同路径|
|1673 2c8be1ce8|common/badhttp/badhttp.go|A +36/−0|ReadRequest,URLSetPath,ParseBasicAuth,SourceAddress,ForwardedSource|改 736f6d227 ≈736f6d227|同路径|
|1673 2c8be1ce8|common/httpclient/http3_transport.go|M +20/−15|newHTTP3RoundTripper,markH3Broken,NewQUICConfig|改 d718b0c41 ≈736f6d227|ARCH-06 同路径|
|1673 2c8be1ce8|common/sniff/http.go|M +2/−2|ReadRequest,NewReader|同 736f6d227 ≈736f6d227|同路径|
|1673 2c8be1ce8|dns/transport/https.go|M +2/−2|NewHTTPS|改 1b36abd16 ≈736f6d227|FIX-04 同路径|
|1673 2c8be1ce8|dns/transport/quic/http3.go|M +2/−2|NewHTTP3|改 d06e4fada ≈736f6d227|FIX-04 同路径|
|1673 2c8be1ce8|include/quic.go|M +1/−0||改 102b4f6ee ≈736f6d227|同路径|
|1673 2c8be1ce8|option/http.go|M +54/−17|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext,unmarshalHTTPClientVersionOptions,unmarshalHTTPVersionOptions…|改 4a0bcf0bb ≈736f6d227|同路径|
|1673 2c8be1ce8|option/simple.go|M +85/−3|Versions,MarshalJSON,UnmarshalJSONContext,DescribeSchema|改 d84a67ca5 ≈736f6d227|同路径|
|1673 2c8be1ce8|protocol/http/inbound.go|M +84/−23|NewInbound,Start,startHTTP3,NewConnection,newUserConnection…|改 102b4f6ee ≈736f6d227|FIX-06 同路径|
|1673 2c8be1ce8|protocol/http/outbound.go|M +101/−17|RegisterOutbound,NewOutbound,MultiplexEnabled,InterfaceUpdated,Start|改 102b4f6ee ≈736f6d227|FIX-06 同路径|
|1673 2c8be1ce8|protocol/http/quic/inbound_init.go|A +111/−0|init,SendDatagram,Close|离 102b4f6ee ≈736f6d227|FIX-06 transport/http/forward.go|
|1673 2c8be1ce8|protocol/hysteria2/realm.go|M +2/−2|NewRealmService|改 8b1baf3f0 ≈736f6d227|同路径|
|1673 2c8be1ce8|protocol/mixed/inbound.go|M +27/−25|NewInbound,Start,newConnection|同 a9ed5b201 ≈736f6d227|同路径|
|1673 2c8be1ce8|protocol/naive/inbound.go|M +3/−3|ServeHTTP|改 8b1baf3f0 ≈736f6d227|同路径|
|1673 2c8be1ce8|service/ssmapi/api.go|M +2/−2|Route|同 736f6d227 ≈736f6d227|同路径|
|1673 2c8be1ce8|transport/http/capsule.go|A +402/−0|readVarint,decodeVarint,varintLen,putVarint,readDatagramCapsule…|改 102b4f6ee ≈736f6d227|FIX-06 同路径|
|1673 2c8be1ce8|transport/http/client.go|A +403/−0|NewClient,ResolveVersion,MultiplexEnabled,http3Available,markHTTP3Broken…|改 102b4f6ee ≈736f6d227|FIX-06 同路径|
|1673 2c8be1ce8|transport/http/client_h2.go|A +127/−0|acquireHTTP2,connectHTTP2,roundTripHTTP2,connectAndClose|改 102b4f6ee ≈736f6d227|FIX-06 同路径|
|1673 2c8be1ce8|transport/http/client_h3.go|A +331/−0|init,newHTTP3Client,acquire,openStream,DialContext…|改 102b4f6ee ≈736f6d227|FIX-06 同路径|
|1673 2c8be1ce8|transport/http/connect_udp.go|A +178/−0|parseConnectUDPTarget,connectUDPURL,requestIsConnectUDP,serveConnectUDP,connectUDPHTTP1…|改 102b4f6ee ≈736f6d227|FIX-06 同路径|
|1673 2c8be1ce8|transport/http/extended_connect.go|A +14/−0|init|离 fc9063b44 ≈736f6d227|FIX-06 transport/http/client.go|
|1673 2c8be1ce8|transport/http/forward.go|A +250/−0|closed,readResponse,closeErr,openUpstream,serveForward…|改 102b4f6ee ≈736f6d227|FIX-06 同路径|
|1673 2c8be1ce8|transport/http/header.go|A +82/−0|〔略〕|同 736f6d227 ≈736f6d227|FIX-06 同路径|
|1673 2c8be1ce8|transport/http/reader.go|A +65/−0|NewReader,setLimit,cachedConn,Read|同 736f6d227 ≈736f6d227|FIX-06 同路径|
|1673 2c8be1ce8|transport/http/server.go|A +124/−0|NewServer,ServeConnection,HTTP3Handler,finishConnection|改 102b4f6ee ≈736f6d227|FIX-06 同路径|
|1673 2c8be1ce8|transport/http/server_conn.go|A +173/−0|serve,serveRequest,serveConnect,reject,rejectAndClose…|改 102b4f6ee ≈736f6d227|FIX-06 同路径|
|1673 2c8be1ce8|transport/http/server_h2.go|A +277/−0|isHTTP2Preface,ConnectionState,serveHTTP2,ServeHTTP,serveConnect…|改 102b4f6ee ≈736f6d227|FIX-06 同路径|
|1673 2c8be1ce8|transport/http/stream_conn.go|A +108/−0|Read,Write,wrapError,CloseWrite,Close…|离 d718b0c41 ≈736f6d227|FIX-06 同路径|
|1673 2c8be1ce8|transport/v2raygrpclite/server.go|M +2/−2|ServeHTTP|改 8b1baf3f0 ≈736f6d227|同路径|
|1673 2c8be1ce8|transport/v2rayhttp/client.go|M +2/−2|NewClient|改 7c8ff8b72 ≈736f6d227|同路径|
|1673 2c8be1ce8|transport/v2rayhttp/server.go|M +2/−2|ServeHTTP|改 d718b0c41 ≈736f6d227|同路径|
|1673 2c8be1ce8|transport/v2rayhttpupgrade/client.go|M +2/−2|NewClient|改 736f6d227 ≈736f6d227|同路径|
|1673 2c8be1ce8|transport/v2rayhttpupgrade/server.go|M +2/−2|ServeHTTP|同 736f6d227 ≈736f6d227|同路径|
|1673 2c8be1ce8|transport/v2raywebsocket/client.go|M +2/−2|NewClient|改 9ec0aff35 ≈736f6d227|同路径|
|1673 2c8be1ce8|transport/v2raywebsocket/server.go|M +2/−2|ServeHTTP|同 736f6d227 ≈736f6d227|同路径|
|1674 102b4f6ee|constant/proxy.go|M +6/−0|ProxyDisplayName|改 08eeb394d ≈93ac25d89|同路径|
|1674 102b4f6ee|include/quic.go|M +0/−1||同 8bd6f31c8 ≈93ac25d89|同路径|
|1674 102b4f6ee|include/registry.go|M +2/−0|EndpointRegistry|改 08eeb394d ≈93ac25d89|同路径|
|1674 102b4f6ee|option/masque.go|A +121/−0|ResolvedVersion,MarshalJSON,UnmarshalJSONContext,DescribeSchema,Versions|改 fed20f07d ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1674 102b4f6ee|protocol/http/inbound.go|M +3/−23|NewInbound,Start|同 a9ed5b201 ≈93ac25d89|FIX-06 同路径|
|1674 102b4f6ee|protocol/http/outbound.go|M +2/−55|NewOutbound|改 d718b0c41 ≈93ac25d89|FIX-06 同路径|
|1674 102b4f6ee|protocol/http/quic/inbound_init.go|D +0/−111|init,SendDatagram,Close|离 736f6d227 ≈93ac25d89|FIX-06 transport/http/forward.go|
|1674 102b4f6ee|protocol/masque/client.go|A +374/−0|NewClientEndpoint,Start,UpdateConfiguration,WriteInboundBuffers,InterfaceUpdated…|改 fdba2a507 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1674 102b4f6ee|protocol/masque/endpoint.go|A +122/−0|RegisterEndpoint,newDeviceOptions,newConnection,newPacketConnection,newDNSPacket…|改 ee76c985c ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1674 102b4f6ee|protocol/masque/server.go|A +325/−0|NewServerEndpoint,resolve,Start,NewConnection,WriteInboundBuffers…|改 ee76c985c ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1674 102b4f6ee|protocol/openconnect/client.go|M +14/−11|NewEndpoint,handleTunnelConfiguration,Start|改 fdba2a507 ≈93ac25d89|同路径|
|1674 102b4f6ee|protocol/openvpn/client.go|M +18/−11|NewClientEndpoint,handleTunnelConfiguration,Start|改 fdba2a507 ≈93ac25d89|同路径|
|1674 102b4f6ee|protocol/openvpn/server.go|M +14/−12|NewServerEndpoint,Start,writeRouteMisses|改 ee76c985c ≈93ac25d89|同路径|
|1674 102b4f6ee|protocol/tailscale/port.go|M +1/−1|WritePackets|改 248cbc9fa ≈93ac25d89|FIX-08 同路径|
|1674 102b4f6ee|transport/device/device.go|A +194/−0|New,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|改 ee76c985c ≈93ac25d89|同路径|
|1674 102b4f6ee|transport/device/stack.go|A +148/−0|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|改 ee76c985c ≈93ac25d89|同路径|
|1674 102b4f6ee|transport/device/system.go|A +398/−0|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|改 ee76c985c ≈93ac25d89|同路径|
|1674 102b4f6ee|transport/device/system_stack.go|A +116/−0|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|改 ee76c985c ≈93ac25d89|同路径|
|1674 102b4f6ee|transport/http/capsule.go|M +39/−26|readVarint,ReadVarint,decodeVarint,DecodeVarint,varintLen…|改 ee76c985c ≈93ac25d89|FIX-06 同路径|
|1674 102b4f6ee|transport/http/client.go|M +99/−72|NewClientWithTLS,NewClient,ResetConnections,connect,buildRequestHeader…|改 fc9063b44 ≈93ac25d89|FIX-06 同路径|
|1674 102b4f6ee|transport/http/client_h2.go|M +1/−10|connectHTTP2,roundTripHTTP2|改 fc9063b44 ≈93ac25d89|FIX-06 同路径|
|1674 102b4f6ee|transport/http/client_h3.go|M +13/−19|newHTTP3Client,openStream,DialContext,ListenPacket,OpenTunnel…|改 d718b0c41 ≈93ac25d89|FIX-06 同路径|
|1674 102b4f6ee|transport/http/connect_udp.go|M +3/−78|parseConnectUDPTarget,connectUDPURL,serveConnectUDP,connectUDPHTTP1,connectUDPHTTP2…|改 d718b0c41 ≈93ac25d89|FIX-06 同路径|
|1674 102b4f6ee|transport/http/forward.go|M +2/−2|serveForward|改 e91c39730 ≈93ac25d89|FIX-06 同路径|
|1674 102b4f6ee|transport/http/server.go|M +33/−3|NewServer,ServeConnection,HTTP3Handler,ConfigureTLS,ListenHTTP3|改 70e7d6ad8 ≈93ac25d89|FIX-06 同路径|
|1674 102b4f6ee|transport/http/server_conn.go|M +28/−21|serveRequest,serveConnect,reject,rejectAndClose,writeReject|改 70e7d6ad8 ≈93ac25d89|FIX-06 同路径|
|1674 102b4f6ee|transport/http/server_h2.go|M +28/−17|ServeHTTP|改 be0456e75 ≈93ac25d89|FIX-06 同路径|
|1674 102b4f6ee|transport/http/server_h3.go|A +109/−0|init,SendDatagram,Close|改 06b0c8e9d ≈93ac25d89|FIX-06 同路径|
|1674 102b4f6ee|transport/http/tunnel_client.go|A +170/−0|OpenTunnel,openTunnel,openTunnelHTTP1AndClose,openTunnelHTTP1,openTunnelHTTP2…|改 fc9063b44 ≈93ac25d89|FIX-06 同路径|
|1674 102b4f6ee|transport/http/tunnel_server.go|A +160/−0|authenticate,upgradeTunnelHandler,Request,Source,Accept…|改 d718b0c41 ≈93ac25d89|FIX-06 同路径|
|1674 102b4f6ee|transport/masque/capsule.go|A +166/−0|Contains,parseAddresses,parseVersion,parseRoutes,appendAddress…|改 93ac25d89 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1674 102b4f6ee|transport/masque/client.go|A +478/−0|NewClient,Start,Close,notifyStateLocked,loop…|改 ee76c985c ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1674 102b4f6ee|transport/masque/icmp.go|A +59/−0|packetAddresses,isControlProtocol,decrementHopLimit,buildICMPError|同 93ac25d89 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1674 102b4f6ee|transport/masque/pool.go|A +63/−0|newAddressPool,usable,allocate,release|改 e61b468d7 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1674 102b4f6ee|transport/masque/server.go|A +432/−0|NewServer,NewTunnelRequest,releaseSession,lookup,Contains…|改 ee76c985c ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1674 102b4f6ee|transport/masque/session.go|A +250/−0|newSession,run,loopDatagram,loopSend,loopCapsule…|改 ee76c985c ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1674 102b4f6ee|transport/masque/template.go|A +237/−0|ParseTemplate,Expand,Match,parseTarget|同 93ac25d89 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|1674 102b4f6ee|transport/openconnect/configuration.go|A +42/−0|import,const|改 ee76c985c ≈93ac25d89|同路径|
|1674 102b4f6ee|transport/openconnect/device.go|D +0/−220|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离 ea1d4fbac ≈93ac25d89|未定位|
|1674 102b4f6ee|transport/openconnect/device_stack.go|D +0/−147|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离 ea1d4fbac ≈93ac25d89|未定位|
|1674 102b4f6ee|transport/openconnect/device_system.go|D +0/−379|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 ea1d4fbac ≈93ac25d89|未定位|
|1674 102b4f6ee|transport/openconnect/device_system_stack.go|D +0/−116|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 ea1d4fbac ≈93ac25d89|未定位|
|1674 102b4f6ee|transport/openvpn/configuration.go|A +37/−0|const|改 ee76c985c ≈93ac25d89|同路径|
|1674 102b4f6ee|transport/openvpn/device.go|D +0/−228|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离 f5bd99fde ≈93ac25d89|未定位|
|1674 102b4f6ee|transport/openvpn/device_stack.go|D +0/−156|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离 f5bd99fde ≈93ac25d89|未定位|
|1674 102b4f6ee|transport/openvpn/device_system.go|D +0/−400|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 f5bd99fde ≈93ac25d89|未定位|
|1674 102b4f6ee|transport/openvpn/device_system_stack.go|D +0/−117|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 f5bd99fde ≈93ac25d89|未定位|
|1674 102b4f6ee|transport/wireguard/port.go|M +1/−1|WritePackets|离 248cbc9fa ≈93ac25d89|ARCH-01/FIX-01 同路径|
|1675 9a8935de4|common/httpclient/apple_transport_darwin.go|M +73/−40|verifyApplePinnedPublicKeySHA256,splitApplePinnedHashes,box_apple_http_verify_public_key_sha256,verifyApplePinnedCertificate,box_apple_http_verify_pinned_certificate…|改 d84a67ca5 ≈d1979042c|ARCH-06 同路径|
|1675 9a8935de4|common/httpclient/apple_transport_darwin.h|M +7/−3||同 d1979042c ≈d1979042c|ARCH-06 同路径|
|1675 9a8935de4|common/tls/apple_client_platform.go|M +2/−2|ClientHandshake|同 d1979042c ≈d1979042c|LXPORT-04 同路径|
|1675 9a8935de4|common/tls/reality_server.go|M +1/−0|NewRealityServer|改 d1979042c ≈d1979042c|LXPORT-04 同路径|
|1675 9a8935de4|common/tls/std_client.go|M +18/−15|newSTDClient,verifyConnection,VerifyPublicKeySHA256,VerifyPinnedCertificate|改 5a39cd6ce ≈d1979042c|LXPORT-04 同路径|
|1675 9a8935de4|common/tls/std_server.go|M +9/−8|NewSTDServer|改 fbeff8d3b ≈d1979042c|LXPORT-04 同路径|
|1675 9a8935de4|common/tls/system_client.go|M +2/−2|ValidateSystemTLSOptions|改 5a39cd6ce ≈d1979042c|LXPORT-04 同路径|
|1675 9a8935de4|common/tls/system_client_engine.go|M +4/−1|clone,newSystemTLSConfig|改 d1979042c ≈d1979042c|LXPORT-04 同路径|
|1675 9a8935de4|common/tls/utls_client.go|M +3/−3|newUTLSClient|改 1b36abd16 ≈d1979042c|LXPORT-04 同路径|
|1675 9a8935de4|common/tls/windows_client.go|M +2/−2|ClientHandshake|改 d1979042c ≈d1979042c|LXPORT-04 同路径|
|1675 9a8935de4|option/tls.go|M +2/−0||改 5a39cd6ce ≈d1979042c|同路径|
|1676 fc9063b44|transport/http/client.go|M +1/−0|New|改 d718b0c41 ≈fdbdb5cad|FIX-06 同路径|
|1676 fc9063b44|transport/http/client_h2.go|M +5/−10|acquireHTTP2,roundTripHTTP2|改 d718b0c41 ≈fdbdb5cad|FIX-06 同路径|
|1676 fc9063b44|transport/http/client_h2_legacy.go|A +34/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip|离 7c8ff8b72 ≈fdbdb5cad|FIX-06 同路径|
|1676 fc9063b44|transport/http/client_h2_wrap.go|A +47/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip,http2RoundTrip…|离 d718b0c41 ≈fdbdb5cad|FIX-06 同路径|
|1676 fc9063b44|transport/http/extended_connect.go|D +0/−14|init|离 736f6d227 ≈fdbdb5cad|FIX-06 transport/http/client.go|
|1676 fc9063b44|transport/http/extended_connect_legacy.go|A +18/−0|init|改 a7aa70b7c ≈fdbdb5cad|FIX-06 同路径|
|1676 fc9063b44|transport/http/extended_connect_wrap_badlinkname.go|A +17/−0|init|改 a7aa70b7c ≈fdbdb5cad|FIX-06 transport/http/client.go|
|1676 fc9063b44|transport/http/extended_connect_wrap_stub.go|A +5/−0||离 a7aa70b7c ≈fdbdb5cad|FIX-06 transport/http/client.go|
|1676 fc9063b44|transport/http/tunnel_client.go|M +4/−1|openTunnel|改 d718b0c41 ≈fdbdb5cad|FIX-06 同路径|
|1678 72446e1f4|adapter/network.go|M +2/−0|RegisterBridgeInterface,BridgeInterfaces|改 bb07e234d ≈3b5ae7770|同路径|
|1678 72446e1f4|experimental/libbox/redirect.go|M +3/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 461c9dc6a ≈3b5ae7770|MEM-07 同路径|
|1678 72446e1f4|protocol/bridge/backend_linux.go|M +49/−99|newBackend,Start,start,startPlatform,batchReadLoop…|改 806b8336f ≈3b5ae7770|同路径|
|1678 72446e1f4|protocol/bridge/netfilter_linux.go|M +149/−21|cleanupBridgeIptablesTable,setupBridgeFamily,removeBridgeFamily,bridgeFamilyRoute,bridgeFamilyRules…|改 806b8336f ≈3b5ae7770|同路径|
|1678 72446e1f4|protocol/bridge/service_linux.go|M +23/−66|start,syncEgressFamilyLocked,Close|改 806b8336f ≈3b5ae7770|同路径|
|1678 72446e1f4|protocol/tun/inbound.go|M +1/−0|Start|改 54ce02ac8 ≈3b5ae7770|ARCH-02 同路径|
|1678 72446e1f4|route/network.go|M +16/−0|AutoRedirectOutputMark,RegisterBridgeInterface,BridgeInterfaces|改 54ce02ac8 ≈3b5ae7770|JJB-ARCH-03 同路径|
|1679 6fd308120|cmd/internal/tun_bench/main.go|D +0/−284|main,main0,runTests,testOnce,Write|离 83780b4a1 ≈83780b4a1|未定位|
|1679 6fd308120|cmd/sing-box/cmd_geoip_export.go|M +9/−2|geoipExport|改 06b0c8e9d ≈83780b4a1|同路径|
|1679 6fd308120|common/srs/binary.go|M +9/−15|readDefaultRule,writeRuleItemUint16,writeRuleItemCIDR|改 be0456e75 ≈83780b4a1|同路径|
|1679 6fd308120|option/rule.go|M +2/−2||改 bb07e234d ≈83780b4a1|同路径|
|1679 6fd308120|option/rule_dns.go|M +2/−2||改 bb07e234d ≈83780b4a1|同路径|
|1679 6fd308120|option/rule_set.go|M +2/−2||改 9018ba8aa ≈83780b4a1|同路径|
|1679 6fd308120|route/rule/rule_item_cidr.go|M +12/−19|NewIPCIDRItem|同 9018ba8aa ≈83780b4a1|JJB-ARCH-03 同路径|
|1679 6fd308120|schema/generator.go|M +8/−13|FlattenStruct,taggedFieldNode|同 66019b502 ≈83780b4a1|同路径|
|1680 bb07e234d|adapter/dns.go|M +6/−0|ServerAddresses,SearchDomains|改 731fba609 ≈012bf35a2|同路径|
|1680 bb07e234d|adapter/network.go|M +6/−5|NormalizeWIFIBSSID|改 54ce02ac8 ≈012bf35a2|同路径|
|1680 bb07e234d|dns/transport/dhcp/dhcp.go|M +41/−6|RegisterTransport,Reset,ServerAddresses,SearchDomains,exchangeCold…|改 b639afdff ≈012bf35a2|FIX-04 同路径|
|1680 bb07e234d|dns/transport/local/local.go|M +18/−0|useSystemResolver,ServerAddresses,SearchDomains|改 ee7ab3656 ≈012bf35a2|FIX-04 同路径|
|1680 bb07e234d|dns/transport/local/local_resolved.go|M +2/−0|ServerAddresses|改 b639afdff ≈012bf35a2|FIX-04 同路径|
|1680 bb07e234d|dns/transport/local/local_resolved_linux.go|M +14/−4|Environment,ServerAddresses,createResolvedServerSet|改 b639afdff ≈012bf35a2|FIX-04 同路径|
|1680 bb07e234d|experimental/libbox/dns.go|M +30/−0|PreferredDomain,ServerAddresses,SearchDomains|改 b639afdff ≈012bf35a2|MEM-07 同路径|
|1680 bb07e234d|experimental/libbox/platform.go|M +5/−4||改 3e605f6f3 ≈012bf35a2|MEM-07 同路径|
|1680 bb07e234d|experimental/libbox/service.go|M +3/−2|NetworkInterfaces|改 3e605f6f3 ≈012bf35a2|MEM-07 同路径|
|1680 bb07e234d|option/rule.go|M +2/−0||改 adbfaf7bd ≈012bf35a2|同路径|
|1680 bb07e234d|option/rule_dns.go|M +2/−0||改 14a433383 ≈012bf35a2|同路径|
|1680 bb07e234d|protocol/openconnect/dns_transport.go|M +22/−0|Start,updateConfiguration,Reset,ServerAddresses,SearchDomains…|改 3c548b035 ≈012bf35a2|同路径|
|1680 bb07e234d|protocol/openvpn/dns_transport.go|M +24/−0|Start,updateResolvers,failResolverUpdate,Raw,ServerAddresses…|改 3c548b035 ≈012bf35a2|同路径|
|1680 bb07e234d|protocol/tailscale/dns_transport.go|M +29/−0|Start,updateDNSServers,Raw,ServerAddresses,SearchDomains…|改 1b36abd16 ≈012bf35a2|FIX-08 同路径|
|1680 bb07e234d|route/rule/rule_default.go|M +10/−0|NewDefaultRule|改 14a433383 ≈012bf35a2|JJB-ARCH-03 同路径|
|1680 bb07e234d|route/rule/rule_dns.go|M +10/−0|NewDefaultDNSRule|改 14a433383 ≈012bf35a2|JJB-ARCH-03 同路径|
|1680 bb07e234d|route/rule/rule_item_dns_search_domain.go|A +72/−0|NewDNSSearchDomainItem,Start,Match,String|同 012bf35a2 ≈012bf35a2|JJB-ARCH-03 同路径|
|1680 bb07e234d|route/rule/rule_item_dns_server_address.go|A +78/−0|NewDNSServerAddressItem,Start,Match,String|同 012bf35a2 ≈012bf35a2|JJB-ARCH-03 同路径|
|1680 bb07e234d|service/resolved/transport.go|M +42/−0|Environment,ServerAddresses,SearchDomains|改 ee7ab3656 ≈012bf35a2|同路径|
|1681 fdba2a507|protocol/masque/client.go|M +3/−1|OnDemand|改 ee76c985c ≈42566a5bf|ARCH-03/FIX-07 同路径|
|1681 fdba2a507|protocol/openconnect/client.go|M +3/−1|OnDemand|改 ee76c985c ≈42566a5bf|同路径|
|1681 fdba2a507|protocol/openvpn/client.go|M +3/−1|OnDemand|改 ee76c985c ≈42566a5bf|同路径|
|1681 fdba2a507|protocol/tailscale/endpoint.go|M +9/−3|SetKeepIdleConnections,awaitRunning|改 b0d783214 ≈42566a5bf|FIX-08 同路径|
|1681 fdba2a507|transport/wireguard/endpoint.go|M +1/−1|SetIdle|离 ee76c985c ≈42566a5bf|ARCH-01/FIX-01 同路径|
|1683 ee76c985c|protocol/bridge/backend_darwin.go|M +15/−23|WritePackets,batchReadLoop|改 e4a8e1969 ≈79039a22f|同路径|
|1683 ee76c985c|protocol/masque/client.go|M +5/−1|WriteInboundBuffers,FrontHeadroom,WritePackets|改 248cbc9fa ≈79039a22f|ARCH-03/FIX-07 同路径|
|1683 ee76c985c|protocol/masque/endpoint.go|M +14/−14|newDeviceOptions|改 54ce02ac8 ≈79039a22f|ARCH-03/FIX-07 同路径|
|1683 ee76c985c|protocol/masque/server.go|M +15/−1|NewServerEndpoint,WriteInboundBuffers,FrontHeadroom,NewOutboundQueue,WritePackets|改 248cbc9fa ≈79039a22f|ARCH-03/FIX-07 同路径|
|1683 ee76c985c|protocol/openconnect/client.go|M +15/−14|NewEndpoint|改 248cbc9fa ≈79039a22f|同路径|
|1683 ee76c985c|protocol/openvpn/client.go|M +19/−15|NewClientEndpoint,buildClientDataChannelOptions|改 248cbc9fa ≈79039a22f|同路径|
|1683 ee76c985c|protocol/openvpn/server.go|M +40/−30|NewServerEndpoint,Start,buildServerOptions,buildStaticKeyServerOptions,WritePackets…|改 248cbc9fa ≈79039a22f|同路径|
|1683 ee76c985c|transport/device/device.go|M +38/−28|newStack,processInboundBuffers,DetachReturn,ReturnPath,FrontHeadroom|改 248cbc9fa ≈79039a22f|同路径|
|1683 ee76c985c|transport/device/stack.go|M +15/−5|PortMTU,NewOutboundQueue|改 248cbc9fa ≈79039a22f|同路径|
|1683 ee76c985c|transport/device/system.go|M +32/−25|newSystemDevice,readLoop,readLoopLinux,blockIPv6Enabled,FrontHeadroom|改 248cbc9fa ≈79039a22f|同路径|
|1683 ee76c985c|transport/device/system_stack.go|M +5/−0|packetDestination,NewOutboundQueue|改 dee4b6633 ≈79039a22f|同路径|
|1683 ee76c985c|transport/http/capsule.go|M +31/−0|WriteDatagramCapsule,WriteDatagramCapsules|改 d718b0c41 ≈79039a22f|FIX-06 同路径|
|1683 ee76c985c|transport/masque/client.go|M +12/−11|connect,WritePacketBuffers,handlePacket,handlePacketTooBig|改 dee4b6633 ≈79039a22f|ARCH-03/FIX-07 同路径|
|1683 ee76c985c|transport/masque/server.go|M +62/−18|NewTunnelRequest,releaseSession,lookup,route,RouteOutbound…|改 dee4b6633 ≈79039a22f|ARCH-03/FIX-07 同路径|
|1683 ee76c985c|transport/masque/session.go|M +54/−77|newSession,run,loopDatagram,loopSend,readDatagramCapsule…|改 fed20f07d ≈79039a22f|ARCH-03/FIX-07 同路径|
|1683 ee76c985c|transport/openconnect/configuration.go|M +1/−6||同 93ac25d89 ≈79039a22f|同路径|
|1683 ee76c985c|transport/openvpn/configuration.go|M +1/−4||同 93ac25d89 ≈79039a22f|同路径|
|1683 ee76c985c|transport/wireguard/device.go|M +1/−1|SetDevice|离 248cbc9fa ≈79039a22f|ARCH-01/FIX-01 同路径|
|1683 ee76c985c|transport/wireguard/device_peer_router.go|A +122/−0|newPeerRouter,setPeers,route,writeUnrouted,close…|离 79039a22f ≈79039a22f|ARCH-01/FIX-01 同路径|
|1683 ee76c985c|transport/wireguard/device_stack.go|M +15/−10|newStackDevice,Inet6Address,SetDevice,File,Write…|离 248cbc9fa ≈79039a22f|ARCH-01/FIX-01 同路径|
|1683 ee76c985c|transport/wireguard/device_system.go|M +1/−1|Inet6Address,SetDevice|离 248cbc9fa ≈79039a22f|ARCH-01/FIX-01 同路径|
|1683 ee76c985c|transport/wireguard/device_system_stack.go|M +13/−35|newSystemStackDevice,SetDevice,Write,isLocalDestination,inputPackets|离 ea1d4fbac ≈79039a22f|ARCH-01/FIX-01 同路径|
|1683 ee76c985c|transport/wireguard/endpoint.go|M +16/−13|NewEndpoint,Start|离 a141bd301 ≈79039a22f|ARCH-01/FIX-01 同路径|
|1684 be0456e75|common/srs/binary.go|M +9/−2|writeRule,writeDefaultRule,writeLogicalRule|改 06b0c8e9d ≈367438220|同路径|
|1684 be0456e75|protocol/tailscale/tailcat_derp.go|M +12/−2|resolve|改 ec51bb57a ≈367438220|FIX-08 同路径|
|1684 be0456e75|transport/http/server_h2.go|M +2/−2|serveForward|改 d718b0c41 ≈367438220|FIX-06 同路径|
|1686 248cbc9fa|common/kernelports/pool.go|A +47/−0|ranges,PortSelectorRanges,ExpandSelectorRanges,Contains,ReleaseSelector|同 dbc7a42e7 ≈dbc7a42e7|同路径|
|1686 248cbc9fa|common/kernelports/pool_darwin.go|A +17/−0|ephemeralRange|同 dbc7a42e7 ≈dbc7a42e7|同路径|
|1686 248cbc9fa|common/kernelports/pool_linux.go|A +29/−0|ephemeralRange|同 dbc7a42e7 ≈dbc7a42e7|同路径|
|1686 248cbc9fa|common/kernelports/pool_unix.go|A +87/−0|New,Acquire,ReserveSelector,Close|同 dbc7a42e7 ≈dbc7a42e7|同路径|
|1686 248cbc9fa|common/kernelports/pool_unix_other.go|A +7/−0|ephemeralRange|同 dbc7a42e7 ≈dbc7a42e7|同路径|
|1686 248cbc9fa|common/kernelports/pool_windows.go|A +121/−0|New,Acquire,ReserveSelector,Close|同 dbc7a42e7 ≈dbc7a42e7|同路径|
|1686 248cbc9fa|protocol/bridge/backend_windows.go|M +99/−31|start,egressLabel,acquireReservations,selectorRanges,PortSelectorRanges…|同 dbc7a42e7 ≈dbc7a42e7|同路径|
|1686 248cbc9fa|protocol/bridge/outbound.go|M +2/−5|PortMTU,PortSelectorRange,UpstreamPort|同 dbc7a42e7 ≈dbc7a42e7|同路径|
|1686 248cbc9fa|protocol/bridge/reservation_windows.go|D +0/−73|acquirePortReservation,Close|离 dbc7a42e7 ≈dbc7a42e7|未定位|
|1686 248cbc9fa|protocol/masque/client.go|M +4/−0|PortMTU,UpstreamPort|改 dee4b6633 ≈dbc7a42e7|ARCH-03/FIX-07 同路径|
|1686 248cbc9fa|protocol/masque/server.go|M +4/−0|PortMTU,UpstreamPort|改 dee4b6633 ≈dbc7a42e7|ARCH-03/FIX-07 同路径|
|1686 248cbc9fa|protocol/openconnect/client.go|M +4/−0|PortMTU,UpstreamPort|改 54ce02ac8 ≈dbc7a42e7|同路径|
|1686 248cbc9fa|protocol/openvpn/client.go|M +4/−0|PortMTU,UpstreamPort|改 54ce02ac8 ≈dbc7a42e7|同路径|
|1686 248cbc9fa|protocol/openvpn/server.go|M +4/−0|PortMTU,UpstreamPort|改 54ce02ac8 ≈dbc7a42e7|同路径|
|1686 248cbc9fa|protocol/tailscale/port.go|M +7/−0|PortMTU,UpstreamPort|改 54ce02ac8 ≈dbc7a42e7|FIX-08 同路径|
|1686 248cbc9fa|protocol/wireguard/endpoint.go|M +4/−0|PortMTU,UpstreamPort|改 54ce02ac8 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|1686 248cbc9fa|route/route.go|M +1/−1|preMatchFlow|改 54ce02ac8 ≈dbc7a42e7|JJB-ARCH-03 同路径|
|1686 248cbc9fa|transport/device/device.go|M +1/−0|UpstreamPort|改 dee4b6633 ≈dbc7a42e7|同路径|
|1686 248cbc9fa|transport/device/stack.go|M +4/−0|PortMTU,UpstreamPort|改 dee4b6633 ≈dbc7a42e7|同路径|
|1686 248cbc9fa|transport/device/system.go|M +29/−5|Start,PortMTU,UpstreamPort|改 9b3f43a08 ≈dbc7a42e7|同路径|
|1686 248cbc9fa|transport/wireguard/device.go|M +1/−0|UpstreamPort|离 ea1d4fbac ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|1686 248cbc9fa|transport/wireguard/device_stack.go|M +4/−0|Inet6Address,UpstreamPort|离 3c9f5d88d ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|1686 248cbc9fa|transport/wireguard/device_system.go|M +22/−0|SetDevice,UpstreamPort,Start,Close|离 ec51bb57a ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|1686 248cbc9fa|transport/wireguard/port.go|M +4/−0|PortMTU,UpstreamPort|离 f5bd99fde ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|1687 ee7ab3656|dns/transport/dhcp/dhcp_shared.go|M +5/−19|newNameExchanger,nameList,avoidDNS|同 4dac486d5 ≈4dac486d5|FIX-04 同路径|
|1687 ee7ab3656|dns/transport/exchange_strategy.go|M +7/−0|restoreOriginalQuestion,ValidateQuestionName|改 3c548b035 ≈4dac486d5|FIX-04 同路径|
|1687 ee7ab3656|dns/transport/local/local.go|M +1/−1|ExchangeAsync|改 b639afdff ≈4dac486d5|FIX-04 同路径|
|1687 ee7ab3656|dns/transport/local/local_shared.go|M +11/−24|serverSetFor,exchangeAsync,newNameExchanger|同 4dac486d5 ≈4dac486d5|FIX-04 同路径|
|1687 ee7ab3656|dns/transport/local/systemconfig/config.go|M +2/−46|Equal,ServerOffset,NameList,avoidDNS|同 4dac486d5 ≈4dac486d5|FIX-04 同路径|
|1687 ee7ab3656|dns/transport/local/systemconfig/source_resolv.go|M +0/−6|Close,readResolvConfig|同 4dac486d5 ≈4dac486d5|FIX-04 同路径|
|1687 ee7ab3656|dns/transport/local/systemconfig/source_windows.go|M +0/−1|Close|同 4dac486d5 ≈4dac486d5|FIX-04 同路径|
|1687 ee7ab3656|option/resolved.go|M +0/−1||同 4dac486d5 ≈4dac486d5|同路径|
|1687 ee7ab3656|service/resolved/service.go|M +0/−53|onNetworkUpdate,nameList,avoidDNS|同 4dac486d5 ≈4dac486d5|同路径|
|1687 ee7ab3656|service/resolved/transport.go|M +9/−32|NewTransport,ExchangeAsync,newNameExchanger|同 012bf35a2 ≈4dac486d5|同路径|
|1688 dee4b6633|protocol/masque/client.go|M +10/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 54ce02ac8 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|1688 dee4b6633|protocol/masque/server.go|M +6/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 54ce02ac8 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|1688 dee4b6633|transport/device/device.go|M +1/−0|WaitWriteInboundBuffers|改 e4a8e1969 ≈a33e0f51c|同路径|
|1688 dee4b6633|transport/device/stack.go|M +8/−0|WriteInboundBuffers,WaitWriteInboundBuffers,writeBuffers,waitWriteBuffers|改 c1f099533 ≈a33e0f51c|同路径|
|1688 dee4b6633|transport/device/system_stack.go|M +12/−4|UpdateConfiguration,writeBuffers,WaitWriteInboundBuffers|改 9b3f43a08 ≈a33e0f51c|同路径|
|1688 dee4b6633|transport/masque/client.go|M +2/−1|handlePacket|改 d718b0c41 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|1688 dee4b6633|transport/masque/server.go|M +2/−1|handlePacket|改 e61b468d7 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|1692 54ce02ac8|adapter/host.go|A +92/−0|JudgeHostFlow,flowNetworkName,NewFlowLogger,AttachFlow,CountForward…|改 01a66594d ≈3c5858f69|同路径|
|1692 54ce02ac8|adapter/network.go|M +2/−0|RegisterHostPort,HostPort|改 14a433383 ≈3c5858f69|同路径|
|1692 54ce02ac8|adapter/router.go|M +2/−10|flowNetworkName|改 f4c34447c ≈3c5858f69|同路径|
|1692 54ce02ac8|protocol/masque/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 fed20f07d ≈3c5858f69|ARCH-03/FIX-07 同路径|
|1692 54ce02ac8|protocol/masque/endpoint.go|M +9/−4|RegisterEndpoint,newDNSPacket,judgeFlow|改 e61b468d7 ≈3c5858f69|ARCH-03/FIX-07 同路径|
|1692 54ce02ac8|protocol/masque/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 e61b468d7 ≈3c5858f69|ARCH-03/FIX-07 同路径|
|1692 54ce02ac8|protocol/openconnect/client.go|M +3/−1|NewEndpoint,DetachReturn|改 6969d8e2d ≈3c5858f69|同路径|
|1692 54ce02ac8|protocol/openconnect/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenConnectFlow,judgeFlow|同 3c5858f69 ≈3c5858f69|同路径|
|1692 54ce02ac8|protocol/openvpn/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 6969d8e2d ≈3c5858f69|同路径|
|1692 54ce02ac8|protocol/openvpn/endpoint.go|M +9/−4|RegisterEndpoint,loopbackAddressFor,judgeFlow|改 e61b468d7 ≈3c5858f69|同路径|
|1692 54ce02ac8|protocol/openvpn/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 e61b468d7 ≈3c5858f69|同路径|
|1692 54ce02ac8|protocol/tailscale/port.go|M +4/−1|JudgeFlow|改 8d035c948 ≈3c5858f69|FIX-08 同路径|
|1692 54ce02ac8|protocol/tun/inbound.go|M +3/−0|Start|改 b2d6217a4 ≈3c5858f69|ARCH-02 同路径|
|1692 54ce02ac8|protocol/wireguard/endpoint.go|M +8/−1|NewEndpoint,JudgeFlow|改 e0f0b6615 ≈3c5858f69|ARCH-01/FIX-01 同路径|
|1692 54ce02ac8|route/flow_tracker.go|M +0/−58|newFlowLogger,AttachFlow,CountForward,CountReverse,FlowEstablished…|同 3c5858f69 ≈3c5858f69|JJB-ARCH-03 同路径|
|1692 54ce02ac8|route/network.go|M +12/−0|AutoRedirectOutputMark,RegisterHostPort,HostPort|改 14a433383 ≈3c5858f69|JJB-ARCH-03 同路径|
|1692 54ce02ac8|route/route.go|M +1/−1|preMatchFlow|改 d718b0c41 ≈3c5858f69|JJB-ARCH-03 同路径|
|1693 c1f099533|transport/device/stack.go|M +36/−20|UpdateConfiguration,waitWriteBuffers,DialContext,ListenPacket,bindAddress…|改 e4a8e1969 ≈8021ee671|同路径|
|1694 aee002dfb|protocol/tun/redirect_platform_linux.go|M +1/−1|Close|改 4b604616a ≈afdcc3c70|ARCH-02 同路径|
|1696 094b806e9|experimental/libbox/redirect_linux.go|M +3/−0|NewConnectionEx,NewDNSPacket|改 3e605f6f3 ≈a359c6f2b|MEM-07 同路径|
|1697 d718b0c41|common/httpclient/helpers.go|M +8/−12|requestReplayable,cloneRequestForRetry,mustGetBody|同 a9ed5b201 ≈b4311f4d3|ARCH-06 同路径|
|1697 d718b0c41|common/httpclient/http2_fallback_transport.go|M +5/−1|RoundTrip|离 1b36abd16 ≈b4311f4d3|ARCH-06 同路径|
|1697 d718b0c41|common/httpclient/http3_transport.go|M +40/−21|newHTTP3FallbackTransport,roundTripHTTP3,roundTripHTTP3Race|改 d06e4fada ≈b4311f4d3|ARCH-06 同路径|
|1697 d718b0c41|protocol/http/outbound.go|M +12/−1|RegisterOutbound,InterfaceUpdated,SetKeepIdleConnections,CloseIdleConnections|改 d84a67ca5 ≈b4311f4d3|FIX-06 同路径|
|1697 d718b0c41|route/route.go|M +3/−4|routePacketConnection|改 5a39cd6ce ≈b4311f4d3|JJB-ARCH-03 同路径|
|1697 d718b0c41|transport/http/capsule.go|M +25/−23|Unwrap,newHTTP3PacketConn,ReadPacket,SetDeadline,SetWriteDeadline…|同 736f6d227 ≈b4311f4d3|FIX-06 同路径|
|1697 d718b0c41|transport/http/client.go|M +60/−31|NewClientWithTLS,NewClient,DialContext,ResetConnections,SetKeepIdleConnections…|改 7c8ff8b72 ≈b4311f4d3|FIX-06 同路径|
|1697 d718b0c41|transport/http/client_h2.go|M +85/−22|acquireHTTP2,dialHTTP2,releaseHTTP2,connectHTTP2,roundTripHTTP2…|改 7c8ff8b72 ≈b4311f4d3|FIX-06 同路径|
|1697 d718b0c41|transport/http/client_h2_wrap.go|M +25/−14|reserveNewRequest,http2RoundTrip,http2TransportInit,netHTTPClientConnRoundTrip,transportHTTP2NewClientConn|离 1f0b51c6e ≈b4311f4d3|FIX-06 同路径|
|1697 d718b0c41|transport/http/client_h3.go|M +162/−60|newHTTP3Client,acquire,dialConn,openStream,release…|改 06b0c8e9d ≈b4311f4d3|FIX-06 同路径|
|1697 d718b0c41|transport/http/connect_udp.go|M +2/−2|serveConnectUDP|改 736f6d227 ≈b4311f4d3|FIX-06 同路径|
|1697 d718b0c41|transport/http/server_h2.go|M +2/−2|serveConnect|改 44e37685d ≈b4311f4d3|FIX-06 同路径|
|1697 d718b0c41|transport/http/stream_conn.go|M +5/−1|CloseWrite|离 7c8ff8b72 ≈b4311f4d3|FIX-06 同路径|
|1697 d718b0c41|transport/http/tunnel_client.go|M +14/−8|OpenTunnel,openTunnel,openTunnelHTTP1,openTunnelHTTP2|改 7c8ff8b72 ≈b4311f4d3|FIX-06 同路径|
|1697 d718b0c41|transport/http/tunnel_server.go|M +2/−2|Accept|改 93ac25d89 ≈b4311f4d3|FIX-06 同路径|
|1697 d718b0c41|transport/masque/client.go|M +2/−5|connect,Suspend,Resume|改 fed20f07d ≈b4311f4d3|ARCH-03/FIX-07 同路径|
|1697 d718b0c41|transport/v2rayhttp/conn.go|M +49/−11|NeedAdditionalReadDeadline,Close,Write,WriteBuffer|改 7c8ff8b72 ≈b4311f4d3|同路径|
|1697 d718b0c41|transport/v2rayhttp/server.go|M +2/−2|ServeHTTP|改 8b1baf3f0 ≈b4311f4d3|同路径|
|1698 63e18b4da|common/ipset/set.go|M +3/−0|Ranges6|同 9018ba8aa ≈f77dc9511|同路径|
|1698 63e18b4da|route/router.go|M +9/−1|Start|改 f4c34447c ≈f77dc9511|JJB-ARCH-03 同路径|
|1698 63e18b4da|route/rule/rule_set_local.go|M +5/−1|reloadFile|同 9018ba8aa ≈f77dc9511|JJB-ARCH-03 同路径|
|1698 63e18b4da|route/rule/rule_set_mmap_ios.go|M +13/−17|mmapRuleSet,writeAndMmapRuleSet|同 9018ba8aa ≈f77dc9511|JJB-ARCH-03 同路径|
|1698 63e18b4da|route/rule/rule_set_mmap_stub.go|M +2/−2|mmapRuleSet|同 9018ba8aa ≈f77dc9511|JJB-ARCH-03 同路径|
|1698 63e18b4da|route/rule/rule_set_remote.go|M +5/−1|loadBytes|改 9018ba8aa ≈f77dc9511|JJB-ARCH-03 同路径|
|1699 b639afdff|dns/transport/dhcp/dhcp.go|M +2/−9|Reset|改 7da052b31 ≈9a23309c8|FIX-04 同路径|
|1699 b639afdff|dns/transport/local/local.go|M +11/−1|useSystemResolver,ServerAddresses|同 012bf35a2 ≈9a23309c8|FIX-04 同路径|
|1699 b639afdff|dns/transport/local/local_resolved.go|M +1/−0|SearchDomains|同 012bf35a2 ≈9a23309c8|FIX-04 同路径|
|1699 b639afdff|dns/transport/local/local_resolved_linux.go|M +12/−3|ServerAddresses,SearchDomains,createResolvedServerSet|同 012bf35a2 ≈9a23309c8|FIX-04 同路径|
|1699 b639afdff|experimental/libbox/dns.go|M +11/−2|SearchDomains,Environment,normalizeSearchDomains|改 5edb6a7b8 ≈9a23309c8|MEM-07 同路径|
|1699 b639afdff|route/reference.go|M +6/−0|NewReferenceManager|改 b0d783214 ≈9a23309c8|ARCH-05 同路径|
|1699 b639afdff|route/reference_rule.go|M +36/−0|collectRuleReferences,collectDNSRuleReferences,appendRuleTransports,appendDNSRuleTransports|改 9a23309c8 ≈9a23309c8|ARCH-05 同路径|
|1700 b0d783214|protocol/tailscale/endpoint.go|M +12/−6|OnDemand,requestResume,suspendLocked,awaitRunning|改 e6c0a9b72 ≈b12821dcb|FIX-08 同路径|
|1700 b0d783214|route/reference.go|M +4/−0|applyKeepIdle|改 8d035c948 ≈b12821dcb|ARCH-05 同路径|
|1702 3c9f5d88d|transport/wireguard/device_stack.go|M +0/−2|DialContext|离 ec51bb57a ≈9289671ca|ARCH-01/FIX-01 同路径|
|1703 70e7d6ad8|transport/http/server.go|M +1/−1|ServeConnection|同 736f6d227 ≈978dd58b1|FIX-06 同路径|
|1703 70e7d6ad8|transport/http/server_conn.go|M +15/−10|reject,rejectAndClose,writeReject|同 736f6d227 ≈978dd58b1|FIX-06 同路径|
|1704 b2d6217a4|protocol/tun/inbound.go|M +1/−1|NewInbound|改 461c9dc6a ≈dcd73f7a8|ARCH-02 同路径|
|1706 7c361319f|common/listener/listener_udp.go|M +0/−15|ListenUDPWithConfig,DialContext|改 2404a9d01 ≈e19fce5d7|同路径|
|1708 06b0c8e9d|cmd/sing-box/cmd_geoip_export.go|M +1/−2|geoipExport|同 83780b4a1 ≈4890364d6|同路径|
|1708 06b0c8e9d|common/srs/binary.go|M +2/−2|readDefaultRule|同 071056b98 ≈4890364d6|同路径|
|1708 06b0c8e9d|transport/http/client_h3.go|M +1/−2|SendDatagram|改 d06e4fada ≈4890364d6|FIX-06 同路径|
|1708 06b0c8e9d|transport/http/server_h3.go|M +1/−2|SendDatagram|改 d06e4fada ≈4890364d6|FIX-06 同路径|
|1710 44e37685d|transport/http/server_h2.go|M +4/−3|serveConnect|改 4b584dc88 ≈69a243837|FIX-06 同路径|
|1711 ec51bb57a|protocol/tailscale/tailcat_derp.go|M +2/−2|newTailcatDERP|改 0dc59c075 ≈92ea9a04f|FIX-08 同路径|
|1711 ec51bb57a|protocol/tailscale/tailcat_node.go|M +4/−4|start,userName,onDERPRecv,onMeow,loopMeow|改 0dc59c075 ≈92ea9a04f|FIX-08 同路径|
|1711 ec51bb57a|protocol/tailscale/taildrop.go|M +4/−3|IsSelfUntagged,PeerCaps,HasCapability,Self,CapMap…|改 ea1d4fbac ≈92ea9a04f|FIX-08 同路径|
|1711 ec51bb57a|protocol/tailscale/taildrop_send.go|M +6/−4|SendTaildropFile,taildropTargets|改 ea1d4fbac ≈92ea9a04f|FIX-08 同路径|
|1711 ec51bb57a|protocol/tailscale/tun_device_unix.go|M +37/−28|File,Read|离 ea1d4fbac ≈92ea9a04f|FIX-08 同路径|
|1711 ec51bb57a|protocol/tailscale/tun_device_windows.go|M +2/−2|File,Read|离 ea1d4fbac ≈92ea9a04f|FIX-08 同路径|
|1711 ec51bb57a|transport/wireguard/client_bind.go|M +33/−18|Open,receive,Send,BatchSize|离 92ea9a04f ≈92ea9a04f|ARCH-01/FIX-01 同路径|
|1711 ec51bb57a|transport/wireguard/device_stack.go|M +1/−1|File,Read|离 ea1d4fbac ≈92ea9a04f|ARCH-01/FIX-01 同路径|
|1711 ec51bb57a|transport/wireguard/device_system.go|M +28/−9|File,Read|离 9b3f43a08 ≈92ea9a04f|ARCH-01/FIX-01 同路径|
|1712 1f436009a|protocol/tailscale/tailssh/accept_env.go|A +86/−0|acceptClientEnv,isDangerousEnvVar,forbiddenEnvKey,matchAcceptEnvPattern|离 485c2f531 ≈485c2f531|FIX-08 同路径|
|1712 1f436009a|protocol/tailscale/tailssh/conn.go|A +437/−0|Error,evaluatePolicy,matchPrincipals,mapLocalUser,isRootUser…|改 485c2f531 ≈485c2f531|FIX-08 同路径|
|1712 1f436009a|protocol/tailscale/tailssh/recording.go|M +27/−33|Unwrap,recorders,newConnID,startNewRecording,notifyControl…|离 ea1d4fbac ≈485c2f531|FIX-08 同路径|
|1712 1f436009a|protocol/tailscale/tailssh/server.go|M +269/−370|New,Start,Close,newConn,serverConfig…|改 13fe6bf2e ≈db1e94d08|FIX-08 同路径|
|1712 1f436009a|protocol/tailscale/tailssh/server_helper_unix.go|M +30/−6|userSocketDirectories,Close,newAgentListener,chownUserSocket,privilegedPortRestricted|改 561728142 ≈485c2f531|FIX-08 同路径|
|1712 1f436009a|protocol/tailscale/tailssh/server_helper_windows.go|M +8/−0|newAgentListener,chownUserSocket,privilegedPortRestricted|改 ea1d4fbac ≈485c2f531|FIX-08 同路径|
|1712 1f436009a|protocol/tailscale/tailssh/shell_unix.go|M +13/−3|Close|改 561728142 ≈485c2f531|FIX-08 同路径|
|1712 1f436009a|protocol/tailscale/tailssh/user.go|M +3/−3|resolveLocalUser,lookupUser|改 8762d1760 ≈db1e94d08|FIX-08 同路径|
|1713 461c9dc6a|experimental/libbox/redirect.go|M +0/−3|encodeAutoRedirectOptions,decodeAutoRedirectOptions|同 071056b98 ≈0c6b29bb9|MEM-07 同路径|
|1713 461c9dc6a|option/tun.go|M +0/−1||同 071056b98 ≈0c6b29bb9|同路径|
|1713 461c9dc6a|protocol/tun/inbound.go|M +0/−1|NewInbound|改 4b604616a ≈0c6b29bb9|ARCH-02 同路径|
|1714 4b604616a|protocol/tun/inbound.go|M +107/−24|Start,updateRouteAddressSet,allow,storeRouteAddressSet,JudgeFlow|改 68dc1b052 ≈52613a075|ARCH-02 同路径|
|1714 4b604616a|protocol/tun/redirect_platform_linux.go|M +8/−1|Start|改 071056b98 ≈52613a075|ARCH-02 同路径|
|1715 68dc1b052|protocol/tun/inbound.go|M +6/−2|NewInbound|改 c49bcca6f ≈d988b676a|ARCH-02 同路径|
|1716 adbfaf7bd|experimental/deprecated/constants.go|M +9/−0||改 977ca22da ≈28b84435e|同路径|
|1716 adbfaf7bd|option/rule.go|M +6/−6|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext|改 14a433383 ≈28b84435e|同路径|
|1716 adbfaf7bd|option/rule_action.go|M +14/−13|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext,DescribeSchema|改 5a39cd6ce ≈28b84435e|同路径|
|1716 adbfaf7bd|option/rule_nested.go|M +2/−2|hasAnyJSONKey|改 5a39cd6ce ≈28b84435e|同路径|
|1717 7da052b31|dns/transport/dhcp/dhcp.go|M +132/−24|Start,Reset,close,lifecycleContext,ExchangeAsync…|同 012bf35a2 ≈5ab7863ae|FIX-04 同路径|
|1718 77325424e|protocol/direct/outbound.go|M +1/−5|NewOutbound|改 9bbd4cb5d ≈9bbd4cb5d|同路径|
|1719 3e605f6f3|experimental/libbox/platform.go|M +1/−1|JudgeFlowFileDescriptor|改 f084c7b87 ≈ff432d51f|MEM-07 同路径|
|1719 3e605f6f3|experimental/libbox/redirect_linux.go|M +350/−11|CreateAutoRedirect,Close,UpdateRouteAddressSet,JudgeFlowFileDescriptor,RedirectListenerFileDescriptor…|改 071056b98 ≈ff432d51f|MEM-07 同路径|
|1719 3e605f6f3|experimental/libbox/redirect_stub.go|M +9/−1|CreateAutoRedirect|同 071056b98 ≈ff432d51f|MEM-07 同路径|
|1719 3e605f6f3|experimental/libbox/service.go|M +0/−70|UsePlatformAutoRedirect,CreateAutoRedirect,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor,JudgeFlow…|改 f084c7b87 ≈ff432d51f|MEM-07 同路径|
|1720 6f6f9ec64|adapter/fakeip.go|M +1/−6||同 feb96698f ≈feb96698f|同路径|
|1720 6f6f9ec64|dns/transport/fakeip/memory.go|M +50/−9|FakeIPSaveMetadata,FakeIPStore,FakeIPStoreAsync|同 feb96698f ≈feb96698f|FIX-04 同路径|
|1720 6f6f9ec64|dns/transport/fakeip/store.go|M +86/−16|NewStore,Close,Create,createNew,Reset|改 d4906b8c5 ≈feb96698f|FIX-04 同路径|
|1720 6f6f9ec64|experimental/cachefile/cache.go|M +32/−14|New,start,resetDB|改 d4906b8c5 ≈feb96698f|JJB-ARCH-07 同路径|
|1720 6f6f9ec64|experimental/cachefile/dns_cache.go|M +5/−1|queueDNSCache|同 d4906b8c5 ≈feb96698f|JJB-ARCH-07 同路径|
|1720 6f6f9ec64|experimental/cachefile/fakeip.go|M +176/−110|loadFakeIP,FakeIPMetadata,putFakeIPMetadata,deleteFakeIPRange,FakeIPStoreAsync…|同 d4906b8c5 ≈feb96698f|JJB-ARCH-07 同路径|
|1720 6f6f9ec64|experimental/cachefile/pending.go|M +26/−27|Flush,writePending|改 ac7720fcd ≈feb96698f|JJB-ARCH-07 同路径|
|1721 d06e4fada|common/httpclient/http3_transport.go|M +1/−1|newHTTP3RoundTripper|改 6d7278f68 ≈65a820c80|ARCH-06 同路径|
|1721 d06e4fada|common/tls/ech_quic.go|M +9/−8|fetchSTDConfig,Dial,DialEarly,CreateTransport,CreatePacketTransport|同 65a820c80 ≈65a820c80|LXPORT-04 common/tls/utls_client.go|
|1721 d06e4fada|dns/transport/quic/http3.go|M +1/−1|newTransport|改 736f6d227 ≈65a820c80|FIX-04 同路径|
|1721 d06e4fada|dns/transport/quic/quic.go|M +1/−0|Exchange|同 65a820c80 ≈65a820c80|FIX-04 同路径|
|1721 d06e4fada|protocol/naive/quic/inbound_init.go|M +1/−1|init|同 65a820c80 ≈65a820c80|同路径|
|1721 d06e4fada|transport/http/client_h3.go|M +1/−1|dialConn|改 fed20f07d ≈65a820c80|FIX-06 同路径|
|1721 d06e4fada|transport/http/server_h3.go|M +1/−1|init|改 93ac25d89 ≈65a820c80|FIX-06 同路径|
|1721 d06e4fada|transport/v2rayquic/client.go|M +1/−1|offerNew|同 65a820c80 ≈65a820c80|同路径|
|1721 d06e4fada|transport/v2rayquic/server.go|M +1/−1|Serve|同 65a820c80 ≈65a820c80|同路径|
|1727 1f0b51c6e|transport/http/client_h2_wrap.go|M +7/−7|reserveNewRequest,roundTrip,transportFromH1Transport|离 7c8ff8b72 ≈acfbc91cf|FIX-06 同路径|
|1728 e6c0a9b72|adapter/tailscale.go|M +1/−0|Reauthenticate|改 561728142 ≈4db4ea92d|FIX-08 同路径|
|1728 e6c0a9b72|cmd/sing-box/cmd_api_tailscale_reauthenticate.go|A +76/−0|init,runAPITailscaleReauthenticate|同 4db4ea92d ≈4db4ea92d|FIX-08 同路径|
|1728 e6c0a9b72|daemon/started_service.go|M +25/−1|TailscaleLogout,TailscaleReauthenticate|改 08eeb394d ≈4db4ea92d|MEM-07 同路径|
|1728 e6c0a9b72|daemon/started_service.pb.go|M +453/−403|GetEndpointTag,Reset,String,ProtoMessage,ProtoReflect…|改 08eeb394d ≈4db4ea92d|MEM-07 同路径|
|1728 e6c0a9b72|daemon/started_service_grpc.pb.go|M +39/−0|TailscaleLogout,TailscaleReauthenticate,_StartedService_TailscaleLogout_Handler,_StartedService_TailscaleReauthenticate_Handler|改 08eeb394d ≈4db4ea92d|MEM-07 同路径|
|1728 e6c0a9b72|experimental/libbox/command_client.go|M +12/−0|TailscaleLogout,TailscaleReauthenticate|改 08eeb394d ≈4db4ea92d|MEM-07 同路径|
|1728 e6c0a9b72|protocol/tailscale/endpoint.go|M +30/−20|watchState,Logout,Reauthenticate|改 e4a8e1969 ≈4db4ea92d|FIX-08 同路径|
|1729 2404a9d01|common/listener/listener_udp.go|M +1/−0|ListenUDP|同 ab0e167c1 ≈1f18ded09|同路径|
|1730 c49bcca6f|protocol/tun/inbound.go|M +6/−93|Start,allow,storeRouteAddressSet,JudgeFlow|改 977ca22da ≈d3248cc8c|ARCH-02 同路径|
|1731 806b8336f|protocol/bridge/backend_linux.go|M +1/−1|start|同 3b5ae7770 ≈c2f8209dc|同路径|
|1731 806b8336f|protocol/bridge/netfilter_linux.go|M +71/−51|bridgeUseIptables,setupBridgeNetfilter,cleanupBridgeNetfilter,iptablesPath,iptablesCommand…|同 3b5ae7770 ≈c2f8209dc|同路径|
|1731 806b8336f|protocol/bridge/service_linux.go|M +1/−1|start|同 3b5ae7770 ≈c2f8209dc|同路径|
|1732 7c8ff8b72|transport/http/client.go|M +21/−33|NewClient,ResolveVersion,DialContext,closeHTTP2Locked,ResetConnections…|改 fed20f07d ≈35232d2e1|FIX-06 同路径|
|1732 7c8ff8b72|transport/http/client_h2.go|M +45/−110|acquireHTTP2,dialHTTP2,releaseHTTP2,connectHTTP2,roundTripHTTP2…|改 1b36abd16 ≈35232d2e1|FIX-06 同路径|
|1732 7c8ff8b72|transport/http/client_h2_legacy.go|D +0/−34|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip|离 fdbdb5cad ≈35232d2e1|FIX-06 同路径|
|1732 7c8ff8b72|transport/http/client_h2_wrap.go|D +0/−58|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip,http2TransportInit…|离 fdbdb5cad ≈35232d2e1|FIX-06 同路径|
|1732 7c8ff8b72|transport/http/stream_conn.go|D +0/−112|Read,Write,wrapError,CloseWrite,Close…|离 736f6d227 ≈35232d2e1|FIX-06 同路径|
|1732 7c8ff8b72|transport/http/tunnel_client.go|M +6/−5|openTunnel,openTunnelHTTP1,openTunnelHTTP2|改 fed20f07d ≈35232d2e1|FIX-06 同路径|
|1732 7c8ff8b72|transport/http2client/client.go|A +225/−0|NewClient,Acquire,dialSession,release,SetKeepIdleConnections…|改 1b36abd16 ≈35232d2e1|同路径|
|1732 7c8ff8b72|transport/http2client/client_conn_legacy.go|A +30/−0|newClientConn,reserveNewRequest,roundTrip|离 1b36abd16 ≈35232d2e1|同路径|
|1732 7c8ff8b72|transport/http2client/client_conn_wrap.go|A +54/−0|newClientConn,reserveNewRequest,roundTrip,http2TransportInit,transportFromH1Transport…|离 1b36abd16 ≈35232d2e1|同路径|
|1732 7c8ff8b72|transport/http2client/conn.go|A +126/−0|setup,Read,Write,wrapError,CloseWrite…|改 a7aa70b7c ≈35232d2e1|同路径|
|1732 7c8ff8b72|transport/v2raygrpclite/client.go|M +23/−98|NewClient,MultiplexEnabled,SetKeepIdleConnections,CloseIdleConnections,Close|改 1b36abd16 ≈35232d2e1|同路径|
|1732 7c8ff8b72|transport/v2raygrpclite/conn.go|M +3/−60|newGunConn,newLateGunConn,setup,Read,FrontHeadroom|改 a7aa70b7c ≈35232d2e1|同路径|
|1732 7c8ff8b72|transport/v2rayhttp/client.go|M +27/−68|NewClient,dialHTTP,dialHTTP2|改 1b36abd16 ≈35232d2e1|同路径|
|1732 7c8ff8b72|transport/v2rayhttp/conn.go|M +3/−54|Upstream,NewHTTPConn,NewLateHTTPConn,Setup,Write|改 b4311f4d3 ≈35232d2e1|同路径|
|1732 7c8ff8b72|transport/v2rayhttp/force_close.go|D +0/−29|ResetTransport|离 35232d2e1 ≈35232d2e1|同路径|
|1732 7c8ff8b72|transport/v2rayhttp/force_close_go127.go|D +0/−55|closeHTTP2Connections,transportInit,transportFromH1Transport,clientConnClose|离 35232d2e1 ≈35232d2e1|同路径|
|1732 7c8ff8b72|transport/v2rayhttp/force_close_go127_stub.go|D +0/−9|closeHTTP2Connections|离 35232d2e1 ≈35232d2e1|同路径|
|1732 7c8ff8b72|transport/v2rayhttp/force_close_legacy.go|D +0/−31|closeHTTP2Connections,transportConnPool|离 35232d2e1 ≈35232d2e1|同路径|
|1732 7c8ff8b72|transport/v2rayhttp/pool.go|D +0/−13|CloseIdleConnections|离 35232d2e1 ≈35232d2e1|同路径|
|1733 f4c34447c|adapter/router.go|M +2/−1||同 3c5858f69 ≈b636f4b79|同路径|
|1733 f4c34447c|common/process/searcher.go|M +11/−3|FindProcessInfo|同 b636f4b79 ≈b636f4b79|同路径|
|1733 f4c34447c|common/process/searcher_darwin.go|M +1/−1|Close,FindProcessInfo|同 b636f4b79 ≈b636f4b79|同路径|
|1733 f4c34447c|common/process/searcher_linux.go|M +223/−87|NewSearcher,hasCrossUserProcessAccess,Close,FindProcessInfo,resolveSocketByNetlink…|同 e4ae5cc64 ≈b636f4b79|同路径|
|1733 f4c34447c|common/process/searcher_windows.go|M +4/−1|Close,FindProcessInfo|同 e4ae5cc64 ≈b636f4b79|同路径|
|1733 f4c34447c|route/platform_searcher.go|M +1/−1|newPlatformSearcher,FindProcessInfo|同 b636f4b79 ≈b636f4b79|JJB-ARCH-03 同路径|
|1733 f4c34447c|route/process_cache.go|M +10/−4|findProcessInfoCached,searchProcessInfo|同 e4ae5cc64 ≈b636f4b79|JJB-ARCH-03 同路径|
|1733 f4c34447c|route/router.go|M +69/−51|Start,AppendTracker,findProcessLevel,updateRuleSetNeedFindProcess,updateRuleSetFindProcessLevel|改 e8de54f0a ≈b636f4b79|JJB-ARCH-03 同路径|
|1733 f4c34447c|route/rule/rule_set.go|M +8/−3|HasHeadlessRule,isProcessHeadlessRule,isProcessOwnerHeadlessRule,isProcessPathHeadlessRule,isNonIPCIDRHeadlessRule|同 9018ba8aa ≈b636f4b79|JJB-ARCH-03 同路径|
|1733 f4c34447c|route/rule_conds.go|M +12/−4|hasDNSRule,isProcessRule,isProcessOwnerRule,isProcessDNSRule,isProcessPathRule…|同 b636f4b79 ≈b636f4b79|JJB-ARCH-03 同路径|
|1734 fed20f07d|option/masque.go|M +13/−9||改 e61b468d7 ≈1e4e09266|ARCH-03/FIX-07 同路径|
|1734 fed20f07d|protocol/masque/client.go|M +10/−6|NewClientEndpoint|改 e61b468d7 ≈1e4e09266|ARCH-03/FIX-07 同路径|
|1734 fed20f07d|transport/http/client.go|M +4/−5|ListenPacket|改 b01f1c21d ≈1e4e09266|FIX-06 同路径|
|1734 fed20f07d|transport/http/client_h3.go|M +1/−1|DialContext,OpenTunnel|改 b01f1c21d ≈1e4e09266|FIX-06 同路径|
|1734 fed20f07d|transport/http/tunnel_client.go|M +42/−20|OpenTunnel,NewClientTunnelRequest,openTunnel,openTunnelHTTP1AndClose,openTunnelHTTP1…|改 a7aa70b7c ≈1e4e09266|FIX-06 同路径|
|1734 fed20f07d|transport/masque/client.go|M +63/−35|NewClient,loop,connect,WritePacketBuffers,handleAddressAssign…|改 54991f3af ≈1e4e09266|ARCH-03/FIX-07 同路径|
|1734 fed20f07d|transport/masque/session.go|M +39/−25|loopCapsule,writeCapsule,writePackets|改 4bdf60735 ≈1e4e09266|ARCH-03/FIX-07 同路径|
|1735 566cd9856|protocol/shadowsocks/inbound.go|M +4/−0|newConnection,newPacketConnection|同 a9ed5b201 ≈6af46f778|同路径|
|1736 fbeff8d3b|adapter/certificate/manager.go|M +23/−1|Start,Create,Resolve|同 4f4244285 ≈4f4244285|同路径|
|1736 fbeff8d3b|adapter/certificate_provider.go|M +1/−0|Resolve|同 4f4244285 ≈4f4244285|同路径|
|1736 fbeff8d3b|box.go|M +18/−19|New,start|改 a9ed5b201 ≈4f4244285|JJB-ARCH-00 同路径|
|1736 fbeff8d3b|common/tls/std_server.go|M +23/−103|Start,Close,GetCertificate,GetACMENextProtos,getACMENextProtos…|改 8b9dbbf92 ≈4f4244285|LXPORT-04 同路径|
|1736 fbeff8d3b|protocol/tailscale/certificate_provider.go|M +32/−30|NewCertificateProvider,References|改 ea1d4fbac ≈4f4244285|FIX-08 同路径|
|1737 3c548b035|dns/transport/exchange_strategy.go|M +62/−0|ExchangeSync,complete,ExchangeWithSearchDomains,exchangeResolvers|同 4dac486d5 ≈3e0df81dd|FIX-04 同路径|
|1737 3c548b035|protocol/openconnect/dns_transport.go|M +14/−92|PreferredDomain,exchangeWithSearchDomains,restoreOpenConnectDNSQuestion,exchangeOnce,selectResolvers…|同 012bf35a2 ≈3e0df81dd|同路径|
|1737 3c548b035|protocol/openvpn/dns_transport.go|M +11/−79|PreferredDomain,exchangeWithSearchDomains,exchangeOnce,selectResolvers,openVPNResolverExchangers…|改 1b36abd16 ≈3e0df81dd|同路径|
|1738 08eeb394d|adapter/ikev2.go|A +37/−0|import,const,IKEv2Status,StatusUpdated|离 6969d8e2d ≈a236f2c5b|未定位|
|1738 08eeb394d|cmd/sing-box/cmd_api_ikev2.go|A +105/−0|init,runAPIIKEv2Status,writeIKEv2StatusBlock|离 6969d8e2d ≈a236f2c5b|未定位|
|1738 08eeb394d|constant/dns.go|M +1/−0||改 45cae7209 ≈a236f2c5b|同路径|
|1738 08eeb394d|constant/proxy.go|M +6/−0|ProxyDisplayName|改 6969d8e2d ≈a236f2c5b|同路径|
|1738 08eeb394d|daemon/started_service.go|M +50/−0|CancelOpenVPNChallenge,SubscribeIKEv2Status,ikev2TunnelInfoToProto|改 835a7d843 ≈a236f2c5b|MEM-07 同路径|
|1738 08eeb394d|daemon/started_service.pb.go|M +384/−119|GetChallengeID,Reset,String,ProtoMessage,ProtoReflect…|改 983fa7b8c ≈a236f2c5b|MEM-07 同路径|
|1738 08eeb394d|daemon/started_service_grpc.pb.go|M +43/−1|CancelOpenVPNChallenge,SubscribeIKEv2Status,_StartedService_CancelOpenVPNChallenge_Handler,_StartedService_SubscribeIKEv2Status_Handler|改 6969d8e2d ≈a236f2c5b|MEM-07 同路径|
|1738 08eeb394d|experimental/libbox/command_client.go|M +15/−0|SubscribeOpenVPNStatus,SubscribeIKEv2Status|改 f084c7b87 ≈a236f2c5b|MEM-07 同路径|
|1738 08eeb394d|experimental/libbox/command_types_ikev2.go|A +84/−0|Endpoints,IPv4,IPv6,DNS,ikev2EndpointStatusFromGRPC|离 f084c7b87 ≈a236f2c5b|MEM-07 experimental/libbox/command_server.go|
|1738 08eeb394d|include/ikev2.go|A +17/−0|registerIKEv2Endpoints,registerIKEv2DNSTransport|同 a236f2c5b ≈a236f2c5b|同路径|
|1738 08eeb394d|include/ikev2_stub.go|A +30/−0|registerIKEv2Endpoints,registerIKEv2DNSTransport|同 a236f2c5b ≈a236f2c5b|同路径|
|1738 08eeb394d|include/registry.go|M +2/−0|EndpointRegistry,DNSTransportRegistry|改 45cae7209 ≈a236f2c5b|同路径|
|1738 08eeb394d|option/ikev2.go|A +97/−0|import|改 e61b468d7 ≈a236f2c5b|同路径|
|1738 08eeb394d|protocol/ikev2/client.go|A +579/−0|NewClientEndpoint,buildClientOptions,buildClientEAPTLSOptions,handleTunnelConfiguration,buildRouteSet…|改 9b3f43a08 ≈a236f2c5b|同路径|
|1738 08eeb394d|protocol/ikev2/dns_transport.go|A +210/−0|RegisterDNSTransport,NewDNSTransport,Start,updateConfiguration,References…|同 a236f2c5b ≈a236f2c5b|同路径|
|1738 08eeb394d|protocol/ikev2/endpoint.go|A +198/−0|RegisterEndpoint,newConnection,newPacketConnection,newDNSPacket,judgeFlow…|改 e61b468d7 ≈a236f2c5b|同路径|
|1738 08eeb394d|protocol/ikev2/server.go|A +433/−0|NewServerEndpoint,buildServerOptions,Start,listen,listenUDP…|改 e61b468d7 ≈a236f2c5b|同路径|
|1738 08eeb394d|protocol/ikev2/status.go|A +50/−0|IKEv2Status,StatusUpdated|改 6969d8e2d ≈a236f2c5b|同路径|
|1739 9ca6b89cf|experimental/boxdd/cmd_run_windows.go|M +18/−8|Execute|同 b20b700fa ≈b20b700fa|同路径|
|1741 b01f1c21d|transport/http/client.go|M +1/−0|NewClientWithTLS|改 1b36abd16 ≈e2fee832d|FIX-06 同路径|
|1741 b01f1c21d|transport/http/client_h3.go|M +10/−2|newHTTP3Client,acquire|改 8f5a5bdaa ≈e2fee832d|FIX-06 同路径|
|1742 4b584dc88|transport/http/server_h2.go|M +10/−10|isHTTP2Preface,serveHTTP2,serveConnect,serveForward|改 e91c39730 ≈64643f6e3|FIX-06 同路径|
|1742 4b584dc88|transport/http/server_h2_scheme.go|A +113/−0|encodeProxyScheme,newHTTP2ProxyConn,Read,takeHTTP2Scheme|离 df08e6791 ≈64643f6e3|FIX-06 同路径|
|1743 1b36abd16|common/httpclient/client.go|M +13/−32|NewTransport|改 d84a67ca5 ≈5fec816f2|ARCH-06 同路径|
|1743 1b36abd16|common/httpclient/http1_transport.go|M +2/−10|newHTTP1Transport,RoundTrip,CloseIdleConnections|同 a9ed5b201 ≈5fec816f2|ARCH-06 同路径|
|1743 1b36abd16|common/httpclient/http2_config.go|M +21/−28|CloneHTTP2Transport,NewHTTP2Config,ConfigureHTTP2Transport,NewHTTP2Transport|改 a7aa70b7c ≈5fec816f2|ARCH-06 同路径|
|1743 1b36abd16|common/httpclient/http2_fallback_transport.go|D +0/−86|newHTTP2FallbackTransport,isH2Fallback,markH2Fallback,RoundTrip,CloseIdleConnections…|离 f5bd99fde ≈5fec816f2|ARCH-06 同路径|
|1743 1b36abd16|common/httpclient/http2_transport.go|M +81/−17|newHTTP2Transport,isH2Fallback,markH2Fallback,Close,RoundTrip|改 a7aa70b7c ≈5fec816f2|ARCH-06 同路径|
|1743 1b36abd16|common/tls/reality_client.go|M +24/−11|ClientHandshake,realityClientFallback|改 5a39cd6ce ≈5fec816f2|LXPORT-04 同路径|
|1743 1b36abd16|common/tls/utls_client.go|M +1/−2|NextProtos|改 5a39cd6ce ≈5fec816f2|LXPORT-04 同路径|
|1743 1b36abd16|dns/transport/https.go|M +1/−2|NewHTTPS|改 736f6d227 ≈5fec816f2|FIX-04 同路径|
|1743 1b36abd16|dns/transport/https_transport.go|M +28/−39|NewHTTPSTransportWrapper,RoundTrip|同 5fec816f2 ≈5fec816f2|FIX-04 同路径|
|1743 1b36abd16|protocol/openvpn/dns_transport.go|M +1/−2|createResolver|改 012bf35a2 ≈5fec816f2|同路径|
|1743 1b36abd16|protocol/tailscale/dns_transport.go|M +1/−2|createResolver|改 ea1d4fbac ≈5fec816f2|FIX-08 同路径|
|1743 1b36abd16|transport/http/client.go|M +5/−8|NewClientWithTLS,NewClient|改 151aba445 ≈5fec816f2|FIX-06 同路径|
|1743 1b36abd16|transport/http/client_h2.go|M +1/−3|dialHTTP2|改 a7aa70b7c ≈5fec816f2|FIX-06 同路径|
|1743 1b36abd16|transport/http2client/client.go|M +47/−22|NewClient,NewTunnelClient,Acquire,dialSession,RoundTrip…|改 a7aa70b7c ≈5fec816f2|同路径|
|1743 1b36abd16|transport/http2client/client_conn_legacy.go|M +18/−11|newClientConn,newTunnelTransport,reserveNewRequest,roundTrip,Reserve|离 a7aa70b7c ≈5fec816f2|同路径|
|1743 1b36abd16|transport/http2client/client_conn_wrap.go|M +7/−28|newClientConn,reserveNewRequest,roundTrip,newTunnelTransport,http2TransportInit|离 a7aa70b7c ≈5fec816f2|同路径|
|1743 1b36abd16|transport/v2raygrpc/client.go|M +1/−2|NewClient|改 5fec816f2 ≈5fec816f2|同路径|
|1743 1b36abd16|transport/v2raygrpclite/client.go|M +6/−9|NewClient|改 a7aa70b7c ≈5fec816f2|同路径|
|1743 1b36abd16|transport/v2rayhttp/client.go|M +6/−10|NewClient|改 a7aa70b7c ≈5fec816f2|同路径|
|1744 8b1baf3f0|common/badhttp/server.go|A +29/−0|ConfigureHTTP2|改 dbff0eafc ≈fad3f6651|同路径|
|1744 8b1baf3f0|protocol/hysteria2/realm.go|M +11/−11|NewRealmService,Start|改 dbff0eafc ≈fad3f6651|同路径|
|1744 8b1baf3f0|protocol/naive/inbound.go|M +6/−8|Start|改 899d999a5 ≈fad3f6651|同路径|
|1744 8b1baf3f0|service/api/server.go|M +7/−8|Start|改 dbff0eafc ≈fad3f6651|同路径|
|1744 8b1baf3f0|service/api/web_bridge.go|M +3/−4|prepareHeaders,writeTrailerFrame|同 fad3f6651 ≈fad3f6651|同路径|
|1744 8b1baf3f0|service/api/web_bridge_websocket.go|M +1/−2|writeTrailerFrame|改 94bd31257 ≈fad3f6651|同路径|
|1744 8b1baf3f0|service/derp/service.go|M +7/−9|Start|改 dbff0eafc ≈fad3f6651|同路径|
|1744 8b1baf3f0|service/ssmapi/server.go|M +2/−2|Start|同 fad3f6651 ≈fad3f6651|同路径|
|1744 8b1baf3f0|transport/v2raygrpc/server.go|M +2/−3|NewServer|改 fad3f6651 ≈fad3f6651|同路径|
|1744 8b1baf3f0|transport/v2raygrpclite/server.go|M +5/−16|NewServer,Network|改 dbff0eafc ≈fad3f6651|同路径|
|1744 8b1baf3f0|transport/v2rayhttp/server.go|M +11/−24|NewServer,Serve|改 dbff0eafc ≈fad3f6651|同路径|
|1747 f084c7b87|cmd/internal/merge_apple_xcframework/main.go|D +0/−172|init,main,merge|离 a9ed5b201 ≈ce1e4a5f7|未定位|
|1747 f084c7b87|experimental/libbox/build_info.go|M +2/−3|ReadAndroidVPNType|改 f4ff2cdc3 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/command_client.go|M +38/−31|handleLogStream,handleStatusStream,handleGroupStream,handleClashModeStream,handleConnectionsStream…|改 5edb6a7b8 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/command_server.go|M +4/−4|Close,StartOrReloadService|改 835a7d843 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/command_types.go|M +122/−205|GetItems,Iterator,NewConnections,ApplyEvents,evictClosedConnections…|改 a8de60314 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/command_types_ikev2.go|M +19/−38|Endpoints,IPv4,IPv6,DNS,ikev2EndpointStatusFromGRPC|离 6969d8e2d ≈ce1e4a5f7|MEM-07 experimental/libbox/command_server.go|
|1747 f084c7b87|experimental/libbox/command_types_nq.go|M +4/−4|networkQualityProgressFromGRPC|同 a9ed5b201 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/command_types_openconnect.go|M +51/−98|Endpoints,IPv4,IPv6,DNS,Fields…|离 5edb6a7b8 ≈ce1e4a5f7|MEM-07 experimental/libbox/command_server.go|
|1747 f084c7b87|experimental/libbox/command_types_openvpn.go|M +25/−42|Endpoints,IPv4,IPv6,DNS,openVPNStatusUpdateFromGRPC…|离 6969d8e2d ≈ce1e4a5f7|MEM-07 experimental/libbox/command_server.go|
|1747 f084c7b87|experimental/libbox/command_types_stun.go|M +4/−4|stunTestProgressFromGRPC|同 a9ed5b201 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/command_types_taildrop.go|M +11/−25|Files,Receiving,taildropInboxFromGRPC|改 5edb6a7b8 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/command_types_tailscale.go|M +28/−59|Endpoints,UserGroups,Peers,TailscaleIPs,SSHHostKeys…|改 a9ed5b201 ≈ce1e4a5f7|FIX-08 同路径|
|1747 f084c7b87|experimental/libbox/command_types_tailscale_ping.go|M +3/−3|tailscalePingResultFromGRPC|同 a9ed5b201 ≈ce1e4a5f7|FIX-08 同路径|
|1747 f084c7b87|experimental/libbox/command_types_tailscale_ssh.go|M +1/−1||改 0c977d1d8 ≈ce1e4a5f7|FIX-08 同路径|
|1747 f084c7b87|experimental/libbox/command_types_usbip.go|M +16/−24|IsoPacketCount,GetIsoPacket,usbURBRequestFromGRPC|改 5edb6a7b8 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/command_types_usbip_local.go|M +1/−11|Interfaces|同 a9ed5b201 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/command_types_usbip_local_darwin.go|M +31/−35|ListDevices,Attach,detachMissing,onURBRequest,OnReady…|改 5edb6a7b8 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/command_types_usbip_local_stub.go|M +3/−3|NewUSBLocalProvider,ListDevices,Attach|改 835a7d843 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/command_types_usbip_status.go|M +16/−43|Servers,Devices,Interfaces,usbipServerStatusUpdateFromGRPC,usbipServerStatusFromGRPC…|改 983fa7b8c ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/config.go|M +7/−7|MyInterfaces,GenerateConfigSchema,FormatConfig|改 a9ed5b201 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/connection_owner_darwin.go|M +1/−1|FindConnectionOwner|改 f4ff2cdc3 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/deprecated.go|M +3/−23|Impending,Message,MessageWithLink|同 a9ed5b201 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/fdroid.go|M +6/−12|CheckFDroidUpdate,PingFDroidMirrors,PingFDroidMirror|改 5edb6a7b8 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/fdroid_mirrors.go|M +2/−8|GetFDroidMirrors|改 f4ff2cdc3 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/http.go|M +4/−4|errorString,GetContent|同 a9ed5b201 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/iterator.go|D +0/−63|newIterator,newPtrIterator,Len,HasNext,Next…|离 a9ed5b201 ≈ce1e4a5f7|MEM-07 experimental/libbox/command_server.go|
|1747 f084c7b87|experimental/libbox/native_shell_session.go|M +10/−10|OpenNativeShellSession|改 a9ed5b201 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/native_shell_session_stub.go|M +4/−4|OpenNativeShellSession|同 a9ed5b201 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/neighbor.go|M +0/−5||同 a9ed5b201 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/neighbor_darwin.go|M +6/−6|SubscribeNeighborTable,loop,ReadBootpdLeases|同 a9ed5b201 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/neighbor_linux.go|M +3/−3|SubscribeNeighborTable,loop|同 a9ed5b201 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/neighbor_unix.go|M +4/−21|tableToIterator,tableToEntries,HasNext,Next|同 a9ed5b201 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/networkquality.go|M +2/−2|Start|同 a9ed5b201 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/panic.go|D +0/−12|wrapString|离 a9ed5b201 ≈ce1e4a5f7|MEM-07 experimental/libbox/command_server.go|
|1747 f084c7b87|experimental/libbox/platform.go|M +14/−59|SetGroups,Groups,SetProcessPaths,ProcessPaths,SetAndroidPackageNames…|改 f4ff2cdc3 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/profile_import.go|M +13/−33|Append,Encode,EncodeProfiles,Decode,DecodeProfiles…|改 f4ff2cdc3 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/service.go|M +15/−21|UsePlatformNetworkInterfaces,NetworkInterfaces,FindConnectionOwner,OpenShellSession,LookupUser…|改 f4ff2cdc3 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/signal_handler_darwin.go|M +1/−1|forceGoSIGTRAPHandler|同 a9ed5b201 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/stun.go|M +2/−2|Start|同 a9ed5b201 ≈ce1e4a5f7|MEM-07 同路径|
|1747 f084c7b87|experimental/libbox/tun.go|M +48/−69|Address,Prefix,Mask,String,mapRoutePrefix…|改 f4ff2cdc3 ≈ce1e4a5f7|MEM-07 同路径|
|1748 899d999a5|protocol/naive/inbound.go|M +5/−1|Start|改 dbff0eafc ≈88f2d680c|同路径|
|1750 5edb6a7b8|experimental/libbox/command_client.go|M +26/−29|AddCommand,NewStandaloneCommandClient,NewCommandClient,connect,SubscribeOpenConnectStatus…|改 835a7d843 ≈1cf19ba38|MEM-07 同路径|
|1750 5edb6a7b8|experimental/libbox/command_client_remote.go|M +1/−1|newRemoteConnection,NewRemoteCommandClient|改 f4ff2cdc3 ≈1cf19ba38|MEM-07 同路径|
|1750 5edb6a7b8|experimental/libbox/command_types_openconnect.go|M +42/−43|NewOpenConnectFormValues,Add,NewOpenConnectBrowserResult,AddCookie,AddHeader…|离 6969d8e2d ≈1cf19ba38|MEM-07 experimental/libbox/command_server.go|
|1750 5edb6a7b8|experimental/libbox/command_types_taildrop.go|M +6/−16|taildropInboxFromGRPC,NewTaildropSendOptions,AddFile|改 0c977d1d8 ≈1cf19ba38|MEM-07 同路径|
|1750 5edb6a7b8|experimental/libbox/command_types_usbip.go|M +24/−37|NewUSBDeviceDescriptor,AddInterface,toProto,NewUSBURBResponse,AddIsoPacket…|改 0c977d1d8 ≈1cf19ba38|MEM-07 同路径|
|1750 5edb6a7b8|experimental/libbox/command_types_usbip_local_darwin.go|M +26/−22|close,sendResponse,usbLocalDeviceInfoFromUSBIP,usbDeviceDescriptorFromLocalInfo,usbIPRequestFromLocalProvider…|改 835a7d843 ≈1cf19ba38|MEM-07 同路径|
|1750 5edb6a7b8|experimental/libbox/dns.go|M +42/−79|Exchange,ExchangeAsync,OnCancel,Success,RawSuccess…|同 a9ed5b201 ≈1cf19ba38|MEM-07 同路径|
|1750 5edb6a7b8|experimental/libbox/fdroid.go|M +16/−22|CheckFDroidUpdate,PingFDroidMirrors|改 f4ff2cdc3 ≈1cf19ba38|MEM-07 同路径|
|1752 9c6b14237|experimental/locale/locale.go|M +27/−39|FromContext,selectLocale,Set,match|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_ar.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_bg.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_bn.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_ca.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_cs.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_da.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_de.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_el.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_es.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_es_419.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_fa.go|M +21/−23|init|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_fi.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_fr.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_fr_CA.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_gu.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_he.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_hi.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_hr.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_hu.go|A +24/−0|A,s,a|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_id.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_it.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_ja.go|A +24/−0||改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_kk.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_kn.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_ko.go|A +24/−0|s은,s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_lt.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_ml.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_mr.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_ms.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_nb.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_nl.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_or.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_pa.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_pl.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_pt_BR.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_pt_PT.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_ro.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_ru.go|M +21/−23|init|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_sk.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_sl.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_sv.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_ta.go|A +24/−0||改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_te.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_th.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_tr.go|A +24/−0|konumuna|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_uk.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_ur.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_vi.go|A +24/−0|s|改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_zh_CN.go|D +0/−28|init|离 a9ed5b201 ≈bd08b6903|未定位|
|1752 9c6b14237|experimental/locale/locale_zh_HK.go|A +24/−0||改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_zh_Hans.go|A +26/−0||改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_zh_Hant.go|A +24/−0||改 6969d8e2d ≈bd08b6903|同路径|
|1752 9c6b14237|experimental/locale/locale_zh_TW.go|D +0/−26|init|离 a9ed5b201 ≈bd08b6903|未定位|
|1753 977ca22da|cmd/internal/format_docs/main.go|D +0/−117|main,processFile|离 a9ed5b201 ≈f2784a440|未定位|
|1753 977ca22da|common/tls/client.go|M +2/−2|NewClientWithOptions|改 5a39cd6ce ≈f2784a440|LXPORT-04 同路径|
|1753 977ca22da|common/tls/server.go|M +2/−2|NewServerWithOptions|同 a9ed5b201 ≈f2784a440|LXPORT-04 同路径|
|1753 977ca22da|experimental/deprecated/constants.go|M +10/−10||改 5a39cd6ce ≈f2784a440|同路径|
|1753 977ca22da|option/dns.go|M +2/−2||改 a9ed5b201 ≈f2784a440|同路径|
|1753 977ca22da|option/inbound.go|M +1/−1|UnmarshalJSONContext|同 a9ed5b201 ≈f2784a440|同路径|
|1753 977ca22da|protocol/tun/inbound.go|M +1/−1|NewInbound|改 e4a8e1969 ≈f2784a440|ARCH-02 同路径|
|1754 983fa7b8c|adapter/usbip.go|M +6/−1|SubscribeDevices|同 a9ed5b201 ≈3d7d70e76|同路径|
|1754 983fa7b8c|daemon/started_service.pb.go|M +11/−2|GetDevices,GetReadOnly|改 c050da825 ≈3d7d70e76|MEM-07 同路径|
|1754 983fa7b8c|daemon/started_service_usbip.go|M +10/−16|SubscribeUSBIPServerStatus|同 a9ed5b201 ≈3d7d70e76|MEM-07 同路径|
|1754 983fa7b8c|experimental/libbox/command_types_usbip_status.go|M +2/−0|usbipServerStatusFromGRPC|同 a9ed5b201 ≈3d7d70e76|MEM-07 同路径|
|1754 983fa7b8c|service/usbip/server.go|M +1/−1|RemoveDevice,SubscribeDevices|同 a9ed5b201 ≈3d7d70e76|同路径|
|1755 8f5a5bdaa|transport/http/client_h3.go|M +26/−8|acquire,openRequestStream,connect|改 444ba939d ≈a3324067e|FIX-06 同路径|
|1756 e91c39730|transport/http/forward.go|M +11/−1|serveForward|改 c18162fd5 ≈a41900777|FIX-06 同路径|
|1756 e91c39730|transport/http/server_h2.go|M +1/−0|newUpstreamConn|改 c18162fd5 ≈a41900777|FIX-06 同路径|
|1757 a141bd301|transport/wireguard/endpoint.go|M +15/−18|Start,SetIdle,resume,Lookup,onPauseUpdated…|离 0c977d1d8 ≈043353652|ARCH-01/FIX-01 同路径|
|1758 9b3f43a08|protocol/ikev2/client.go|M +1/−0|handleTunnelConfiguration|改 e61b468d7 ≈76b2bf1af|同路径|
|1758 9b3f43a08|transport/device/system.go|M +38/−21|newSystemDevice,startLocked,UpdateConfiguration,writePacket,DialContext…|改 561892a3b ≈76b2bf1af|同路径|
|1758 9b3f43a08|transport/device/system_stack.go|M +10/−12|SetPacketWriter|改 e4a8e1969 ≈76b2bf1af|同路径|
|1758 9b3f43a08|transport/wireguard/device_system.go|M +4/−5|Start|离 a9ed5b201 ≈76b2bf1af|ARCH-01/FIX-01 同路径|
|1759 561892a3b|transport/device/system.go|M +1/−1|UpdateConfiguration|改 e4a8e1969 ≈c2a5797b7|同路径|
|1760 444ba939d|transport/http/client_h3.go|M +9/−19|openRequestStream,connect|改 0c977d1d8 ≈6780fd65c|FIX-06 同路径|
|1761 e61b468d7|option/ikev2.go|M +1/−2||改 a9ed5b201 ≈1d88c4072|同路径|
|1761 e61b468d7|option/masque.go|M +1/−2||改 d84a67ca5 ≈1d88c4072|ARCH-03/FIX-07 同路径|
|1761 e61b468d7|option/openvpn.go|M +1/−2||同 a9ed5b201 ≈1d88c4072|同路径|
|1761 e61b468d7|option/vpn.go|A +56/−0|BuildVPNAddressPools|同 a9ed5b201 ≈1d88c4072|同路径|
|1761 e61b468d7|protocol/ikev2/client.go|M +4/−4|DetachReturn,writePacketBuffers|改 a9ed5b201 ≈1d88c4072|同路径|
|1761 e61b468d7|protocol/ikev2/endpoint.go|M +14/−11|newConnection,newPacketConnection,newDNSPacket,judgeFlow|同 a9ed5b201 ≈1d88c4072|同路径|
|1761 e61b468d7|protocol/ikev2/server.go|M +27/−23|buildServerOptions,DetachReturn,writePacketBuffersByDestination|改 a9ed5b201 ≈1d88c4072|同路径|
|1761 e61b468d7|protocol/masque/client.go|M +4/−4|DetachReturn,writePacketBuffers|改 d84a67ca5 ≈1d88c4072|ARCH-03/FIX-07 同路径|
|1761 e61b468d7|protocol/masque/endpoint.go|M +14/−11|newDeviceOptions,newConnection,newPacketConnection,newDNSPacket,judgeFlow|同 a9ed5b201 ≈1d88c4072|ARCH-03/FIX-07 同路径|
|1761 e61b468d7|protocol/masque/server.go|M +24/−17|NewServerEndpoint,DetachReturn,writePacketBuffers|改 a9ed5b201 ≈1d88c4072|ARCH-03/FIX-07 同路径|
|1761 e61b468d7|protocol/openvpn/endpoint.go|M +1/−2|packetSourceAddress,authenticatorFromUsers|改 a9ed5b201 ≈1d88c4072|同路径|
|1761 e61b468d7|protocol/openvpn/server.go|M +8/−3|buildServerTLSOptions,applyServerPushOptions|改 a9ed5b201 ≈1d88c4072|同路径|
|1761 e61b468d7|transport/masque/pool.go|M +66/−23|newAddressPool,usable,allocate|同 a9ed5b201 ≈1d88c4072|ARCH-03/FIX-07 同路径|
|1761 e61b468d7|transport/masque/server.go|M +39/−17|NewServer,NewTunnelRequest,lookup,Contains,AuthenticatedUsername…|改 a953f221b ≈1d88c4072|ARCH-03/FIX-07 同路径|
|1762 835a7d843|daemon/started_service.go|M +7/−7|NewStartedService,StartOrReloadService,SetError,SetGroupExpand|改 c050da825 ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/boxdd/authenticode_windows.go|D +0/−131|authenticodeSigner,verifiedSignerCertificate,validateCodeSigningCertificate,validateUntrustedSelfSignedCertificate|离 a9ed5b201 ≈02ddc1a49|同路径|
|1762 835a7d843|experimental/boxdd/cmd_worker_windows.go|M +12/−11|prepareWorkerParent,connectDaemon|同 a9ed5b201 ≈02ddc1a49|同路径|
|1762 835a7d843|experimental/boxdd/insecure_mode_linux.go|D +0/−32|registerSecurityPolicy,insecureModeAvailable,insecureModePlatformName,insecureModeEnabled|离 a9ed5b201 ≈02ddc1a49|未定位|
|1762 835a7d843|experimental/boxdd/insecure_mode_path_linux.go|D +0/−9|normalizeRestrictedPath|离 a9ed5b201 ≈02ddc1a49|未定位|
|1762 835a7d843|experimental/boxdd/insecure_mode_path_windows.go|D +0/−12|normalizeRestrictedPath|离 a9ed5b201 ≈02ddc1a49|未定位|
|1762 835a7d843|experimental/boxdd/insecure_mode_supported.go|M +9/−194|insecureFeatureError,registerSecurityPolicy,insecureModeAvailable,CheckFeature,BasePath…|改 8bffcf02b ≈02ddc1a49|同路径|
|1762 835a7d843|experimental/boxdd/insecure_mode_windows.go|D +0/−32|registerSecurityPolicy,insecureModeAvailable,insecureModePlatformName,insecureModeEnabled|离 a9ed5b201 ≈02ddc1a49|未定位|
|1762 835a7d843|experimental/boxdd/peer_windows.go|M +14/−50|serverHandshake,initializeServerIdentity,processParentIsApplication,processParentID,openLockedExecutable…|同 a9ed5b201 ≈02ddc1a49|同路径|
|1762 835a7d843|experimental/boxdd/platform_windows.go|M +12/−530|Initialize,UsePlatformAutoDetectInterfaceControl,AutoDetectInterfaceControl,UsePlatformInterface,OpenInterface…|同 a9ed5b201 ≈02ddc1a49|同路径|
|1762 835a7d843|experimental/boxdd/security_windows.go|M +7/−6|secureWindowsInstallation|同 a9ed5b201 ≈02ddc1a49|同路径|
|1762 835a7d843|experimental/boxdd/update_executable.go|D +0/−77|validateNSISExecutable|离 a9ed5b201 ≈02ddc1a49|未定位|
|1762 835a7d843|experimental/boxdd/update_windows.go|M +3/−257|waitUpdateInstaller,windowsExecutableIdentity,windowsVersionString,launchUpdateInstaller,createUpdateInstallerProcess|同 a9ed5b201 ≈02ddc1a49|同路径|
|1762 835a7d843|〔略〕|D +0/−376|〔略〕|离 a9ed5b201 ≈02ddc1a49|未定位|
|1762 835a7d843|experimental/desktop/authenticode_windows.go|A +169/−0|AuthenticodeSigner,verifiedSignerCertificate,validateCodeSigningCertificate,validateUntrustedSelfSignedCertificate,OpenLockedExecutable…|同 a9ed5b201 ≈02ddc1a49|同路径|
|1762 835a7d843|experimental/desktop/platform_windows.go|A +559/−0|NewWindowsPlatform,Initialize,UsePlatformAutoDetectInterfaceControl,AutoDetectInterfaceControl,UsePlatformInterface…|同 a9ed5b201 ≈02ddc1a49|同路径|
|1762 835a7d843|experimental/desktop/security.go|A +210/−0|RegisterSecurityPolicy,CheckFeature,BasePath,TempPath,checkPath…|改 8bffcf02b ≈02ddc1a49|同路径|
|1762 835a7d843|experimental/desktop/security_linux.go|A +11/−0|normalizeRestrictedPath|同 a9ed5b201 ≈02ddc1a49|同路径|
|1762 835a7d843|experimental/desktop/security_windows.go|A +14/−0|normalizeRestrictedPath|同 a9ed5b201 ≈02ddc1a49|同路径|
|1762 835a7d843|experimental/desktop/update_executable_windows.go|A +77/−0|validateNSISExecutable|同 a9ed5b201 ≈02ddc1a49|同路径|
|1762 835a7d843|experimental/desktop/update_windows.go|A +319/−0|InstallUpdate,InstallOwnerUpdate,windowsExecutableIdentity,windowsVersionString,launchUpdateInstaller…|改 4a631e3a1 ≈02ddc1a49|同路径|
|1762 835a7d843|〔略〕|A +377/−0|〔略〕|改 a9ed5b201 ≈02ddc1a49|同路径|
|1762 835a7d843|experimental/libbox/command_client.go|M +15/−14|dialTarget,handleConnectionsStream,StartSTUNTest,subscribeStatus,SubscribeTailscaleStatus…|改 d08ce9cbf ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/command_client_desktop.go|A +167/−0|desktopClient,callDesktopWithResult,StartOrReloadService,SubscribeServiceStatus,SubscribeNotifications…|改 4a631e3a1 ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/command_client_reports.go|A +166/−0|reportSettingsFromProto,toProto,GetReportSettings,SetReportSettings,ListReports…|改 a9ed5b201 ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/command_reports_windows.go|A +289/−0|openReports,openReport,reportLookupError,report,forEachReport…|改 4a631e3a1 ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/command_server.go|M +46/−63|newCommandServer,NewCommandServer,Start,serve,Upstream…|改 f4ff2cdc3 ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/command_server_windows.go|A +268/−0|NewWindowsCommandServer,Start,SessionChanged,Close,saveState…|改 4a631e3a1 ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/command_settings_windows.go|A +169/−0|insecureModeEnabled,GetSecuritySettings,SetInsecureModeEnabled,GetWorkingDirectory,DestroyWorkingDirectory…|改 4a631e3a1 ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/command_socket_unix.go|A +14/−0|dialCommandSocket|同 a9ed5b201 ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/command_socket_windows.go|A +18/−0|dialCommandSocket|同 a9ed5b201 ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/command_types_usbip_local_darwin.go|M +0/−52|sendResponse,usbLocalDeviceInfoFromUSBIP,usbDeviceDescriptorFromLocalInfo|同 a9ed5b201 ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/command_types_usbip_local_native.go|A +57/−0|usbLocalDeviceInfoFromUSBIP,usbDeviceDescriptorFromLocalInfo|同 a9ed5b201 ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/command_types_usbip_local_stub.go|M +1/−1||同 a9ed5b201 ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/command_types_usbip_local_windows.go|A +143/−0|NewUSBLocalProvider,request,ListDevices,Attach,Detach…|改 4bdaae33a ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/command_usbip_windows.go|A +219/−0|Submit,AbortEndpoint,close,localUSBDescriptor,request…|改 4bdaae33a ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/internal/desktop/service.pb.go|A +999/−0|Enum,String,Descriptor,Type,Number…|改 4a631e3a1 ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/internal/desktop/service_grpc.pb.go|A +665/−0|NewDesktopClient,StartOrReloadService,GetWorkingDirectory,DestroyWorkingDirectory,GetSecuritySettings…|改 4a631e3a1 ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/log.go|M +18/−13|CreateZipArchive,writeZipArchive|改 0c977d1d8 ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/setup.go|M +7/−3|applySetupOptions,ReloadSetupOptions,applyOOMOptions|改 f4ff2cdc3 ≈02ddc1a49|MEM-07 同路径|
|1762 835a7d843|experimental/libbox/update_windows.go|A +39/−0|InstallUpdate|同 a9ed5b201 ≈02ddc1a49|MEM-07 同路径|
|1763 a8de60314|experimental/libbox/command_connections.go|A +217/−0|NewConnections,ApplyEvents,Get,Query,compareDate…|改 a9ed5b201 ≈276c81fc9|MEM-07 同路径|
|1763 a8de60314|experimental/libbox/command_types.go|M +0/−158|NewConnections,ApplyEvents,evictClosedConnections,FilterState,SortByDate…|改 f4ff2cdc3 ≈276c81fc9|MEM-07 同路径|
|1764 d08ce9cbf|experimental/libbox/command_client.go|M +28/−6|handleLogStream,watchDefaultLogLevel|改 c050da825 ≈cec24f173|MEM-07 同路径|
|1765 4a631e3a1|experimental/desktop/update_windows.go|M +18/−3|RemoveStagedUpdate,installUpdate,InstallUpdate,InstallOwnerUpdate|同 a9ed5b201 ≈14d9325d5|同路径|
|1765 4a631e3a1|experimental/libbox/command_client_desktop.go|M +36/−0|callDesktopWithResult,GetServiceOwnership,ClaimService,TakeOverService|改 f4ff2cdc3 ≈14d9325d5|MEM-07 同路径|
|1765 4a631e3a1|experimental/libbox/command_peer_windows.go|A +162/−0|AuthType,ClientHandshake,ServerHandshake,Info,Clone…|同 a9ed5b201 ≈14d9325d5|MEM-07 同路径|
|1765 4a631e3a1|experimental/libbox/command_reports_windows.go|M +6/−5|openReport,ReadReport|改 a9ed5b201 ≈14d9325d5|MEM-07 同路径|
|1765 4a631e3a1|experimental/libbox/command_server_windows.go|M +342/−47|NewWindowsCommandServer,Start,restoreOwnerSession,SessionChanged,Close…|改 8bffcf02b ≈14d9325d5|MEM-07 同路径|
|1765 4a631e3a1|experimental/libbox/command_settings_windows.go|M +15/−3|SetInsecureModeEnabled,DestroyWorkingDirectory,defaultWindowsReportSettings|改 a9ed5b201 ≈14d9325d5|MEM-07 同路径|
|1765 4a631e3a1|experimental/libbox/internal/desktop/service.pb.go|M +226/−109|Enum,String,Descriptor,Type,Number…|改 a9ed5b201 ≈14d9325d5|MEM-07 同路径|
|1765 4a631e3a1|experimental/libbox/internal/desktop/service_grpc.pb.go|M +117/−0|NewDesktopClient,GetDaemonInfo,ClaimService,TakeOverService,InstallUpdate…|同 a9ed5b201 ≈14d9325d5|MEM-07 同路径|
|1765 4a631e3a1|service/oomkiller/recorder.go|M +28/−0|Close,Relocate|同 a9ed5b201 ≈14d9325d5|同路径|
|1766 1c91ee0f1|cmd/internal/update_windows_version/main.go|A +50/−0|init,main|同 a9ed5b201 ≈8738ec7b7|同路径|
|1767 c18162fd5|transport/http/forward.go|M +1/−11|serveForward|改 736f6d227 ≈9061d5b80|FIX-06 同路径|
|1767 c18162fd5|transport/http/server_h2.go|M +0/−1|newUpstreamConn|改 df08e6791 ≈9061d5b80|FIX-06 同路径|
|1768 df08e6791|transport/http/server_h2.go|M +7/−17|serveHTTP2,serveConnect|改 a9ed5b201 ≈8abf32a1c|FIX-06 同路径|
|1768 df08e6791|transport/http/server_h2_scheme.go|D +0/−113|encodeProxyScheme,newHTTP2ProxyConn,Read,takeHTTP2Scheme|离 a9ed5b201 ≈8abf32a1c|FIX-06 同路径|
|1769 dbff0eafc|common/badhttp/server.go|M +2/−21|ConfigureHTTP2|同 a9ed5b201 ≈0fef74b06|同路径|
|1769 dbff0eafc|protocol/hysteria2/realm.go|M +1/−1|NewRealmService|同 a9ed5b201 ≈0fef74b06|同路径|
|1769 dbff0eafc|protocol/naive/inbound.go|M +1/−1|Start|改 a9ed5b201 ≈0fef74b06|同路径|
|1769 dbff0eafc|service/api/server.go|M +1/−1|Start|改 a9ed5b201 ≈0fef74b06|同路径|
|1769 dbff0eafc|service/derp/service.go|M +1/−1|Start|改 a9ed5b201 ≈0fef74b06|同路径|
|1769 dbff0eafc|transport/v2raygrpclite/server.go|M +1/−1|NewServer|改 a7aa70b7c ≈0fef74b06|同路径|
|1769 dbff0eafc|transport/v2rayhttp/server.go|M +1/−1|NewServer|改 a9ed5b201 ≈0fef74b06|同路径|
|1770 151aba445|transport/http/client.go|M +0/−1|NewClientWithTLS|改 a7aa70b7c ≈7d01f64f3|FIX-06 同路径|
|1771 c050da825|daemon/attached_service.go|M +1/−0|NewAttachedService|同 a9ed5b201 ≈9902f4bff|MEM-07 同路径|
|1771 c050da825|daemon/instance.go|M +1/−0|newInstance|改 a9ed5b201 ≈9902f4bff|MEM-07 同路径|
|1771 c050da825|daemon/started_service.go|M +142/−120|NewStartedService,resetLogs,updateDefaultLogLevel,interruptStart,waitForStarted…|改 6969d8e2d ≈9902f4bff|MEM-07 同路径|
|1771 c050da825|daemon/started_service.pb.go|M +173/−161|GetReset_,GetDefaultLevel,file_daemon_started_service_proto_init|改 6969d8e2d ≈9902f4bff|MEM-07 同路径|
|1771 c050da825|experimental/libbox/command_client.go|M +5/−28|handleLogStream,watchDefaultLogLevel,handleConnectionsStream|改 4bdaae33a ≈9902f4bff|MEM-07 同路径|
|1772 8bffcf02b|experimental/boxdd/insecure_mode_stub.go|M +1/−0||同 a9ed5b201 ≈f3e2ffeed|同路径|
|1772 8bffcf02b|experimental/boxdd/insecure_mode_supported.go|M +4/−1|RegisterSecurityPolicy,SetDirectories|同 a9ed5b201 ≈f3e2ffeed|同路径|
|1772 8bffcf02b|experimental/boxdd/server.go|M +2/−0|configureWorkingDirectoryLocked|改 f4ff2cdc3 ≈f3e2ffeed|同路径|
|1772 8bffcf02b|experimental/desktop/security.go|M +90/−76|RegisterSecurityPolicy,SetDirectories,directories,CheckFeature,BasePath…|同 a9ed5b201 ≈f3e2ffeed|同路径|
|1772 8bffcf02b|experimental/libbox/command_server_windows.go|M +46/−27|NewWindowsCommandServer,configureOwnerLocked,prepareWindowsUserDirectory,authorizeStream,authorizeAndPrepare|改 0c977d1d8 ≈f3e2ffeed|MEM-07 同路径|
|1773 4bdaae33a|experimental/libbox/command_client.go|M +21/−12|Disconnect,getClientForCall,ProvideUSBDevices|改 f4ff2cdc3 ≈5182597eb|MEM-07 同路径|
|1773 4bdaae33a|experimental/libbox/command_types_usbip_local_windows.go|M +88/−33|open,NewUSBLocalProvider,request,Attach,Close|同 a9ed5b201 ≈5182597eb|MEM-07 同路径|
|1773 4bdaae33a|experimental/libbox/command_usbip_windows.go|M +172/−57|AbortEndpoint,close,localUSBDescriptor,request,dynamicUSBIPServer…|同 a9ed5b201 ≈5182597eb|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/boxdd/application_service.go|M +1/−1|EncodeProfile|同 a9ed5b201 ≈c331b7e37|同路径|
|1774 f4ff2cdc3|experimental/boxdd/cmd_run.go|M +1/−1|prepareWorkingDirectory|同 a9ed5b201 ≈c331b7e37|同路径|
|1774 f4ff2cdc3|experimental/boxdd/server.go|M +2/−2|configureWorkingDirectoryLocked,startServiceLocked|改 a9ed5b201 ≈c331b7e37|同路径|
|1774 f4ff2cdc3|experimental/libbox/bridge_service_darwin.go|M +1/−4|NewBridgeService|同 a9ed5b201 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/bridge_service_linux.go|M +1/−4|NewBridgeService|同 a9ed5b201 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/bridge_stub.go|M +1/−1|NewBridgeService|同 a9ed5b201 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/build_info.go|M +3/−3|ReadAndroidVPNType|同 a9ed5b201 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/command_client.go|M +19/−16|ClearLogs,GetSystemProxyStatus,SubscribeIKEv2Status,SubmitOpenVPNChallengeResponse,StartTailscalePing…|改 0c977d1d8 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/command_client_desktop.go|M +2/−4|SubscribeServiceStatus,SubscribeNotifications|改 6969d8e2d ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/command_client_remote.go|M +3/−6|newRemoteConnection,NewRemoteCommandClient,NewStandaloneRemoteCommandClient|同 a9ed5b201 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/command_server.go|M +2/−2|StartOrReloadService|改 a9ed5b201 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/command_types.go|M +0/−10|connectionFromGRPC,systemProxyStatusFromGRPC|改 0c977d1d8 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/connection_owner_android.go|M +5/−5|FindConnectionOwner|同 a9ed5b201 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/connection_owner_darwin.go|M +6/−6|FindConnectionOwner|同 a9ed5b201 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/fdroid.go|M +38/−36|CheckFDroidUpdate,newFDroidRequest,checkFDroidAPI,checkFDroidV2,checkFDroidV1|同 a9ed5b201 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/fdroid_mirrors.go|M +2/−0||改 a9ed5b201 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/platform.go|M +6/−10|NewWIFIState|改 a9ed5b201 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/profile_import.go|M +37/−37|Encode,EncodeErrorMessage,DecodeErrorMessage,EncodeProfileContentRequest,DecodeProfileContentRequest…|同 a9ed5b201 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/remote_profile.go|M +4/−4|ParseRemoteProfileImportLink|同 a9ed5b201 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/service.go|M +6/−10|OpenInterface,UsePlatformWIFIMonitor,UsePlatformNotification,CheckPlatformShell,UsePlatformBridge|改 a9ed5b201 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/setup.go|M +3/−3|applySetupOptions,ReloadSetupOptions,applyOOMOptions,Setup|改 a9ed5b201 ≈c331b7e37|MEM-07 同路径|
|1774 f4ff2cdc3|experimental/libbox/tun.go|M +58/−115|mapRoutePrefix,GetInet4Address,GetInet6Address,GetDNSMode,GetDNSServerAddress…|同 a9ed5b201 ≈c331b7e37|MEM-07 同路径|
|1775 a953f221b|transport/masque/server.go|M +10/−2|AuthenticatedUsername|改 a9ed5b201 ≈a4baf7361|ARCH-03/FIX-07 同路径|
|1776 0c977d1d8|experimental/libbox/command_client.go|M +91/−128|StartNetworkQualityTest,StartSTUNTest,subscribeStatus,receiveStream,StartTailscalePing…|改 6969d8e2d ≈7c0ea2163|MEM-07 同路径|
|1776 0c977d1d8|experimental/libbox/command_server_windows.go|M +27/−0|prepareWindowsUserDirectory,migrateWindowsLegacyFiles|改 a9ed5b201 ≈7c0ea2163|MEM-07 同路径|
|1776 0c977d1d8|experimental/libbox/command_types.go|M +1/−3|Do|改 a9ed5b201 ≈7c0ea2163|MEM-07 同路径|
|1776 0c977d1d8|experimental/libbox/command_types_taildrop.go|M +1/−3|FinishFile|改 a9ed5b201 ≈7c0ea2163|MEM-07 同路径|
|1776 0c977d1d8|experimental/libbox/command_types_tailscale_ssh.go|M +3/−21|SendResize,Close|同 a9ed5b201 ≈7c0ea2163|FIX-08 同路径|
|1776 0c977d1d8|experimental/libbox/command_types_usbip.go|M +1/−14|toProto,SendURBResponse,Close|同 a9ed5b201 ≈7c0ea2163|MEM-07 同路径|
|1776 0c977d1d8|experimental/libbox/log.go|M +3/−1|archiveCrashReport|改 a9ed5b201 ≈7c0ea2163|MEM-07 同路径|
|1776 0c977d1d8|transport/http/client_h3.go|M +7/−2|openStream|改 d84a67ca5 ≈7c0ea2163|FIX-06 同路径|
|1776 0c977d1d8|transport/wireguard/endpoint.go|M +2/−1|resume,resumeLocked|离 a9ed5b201 ≈7c0ea2163|ARCH-01/FIX-01 同路径|
|1777 5a39cd6ce|adapter/inbound.go|M +1/−2||改 731fba609 ≈7382be7ba|同路径|
|1777 5a39cd6ce|common/tls/client.go|M +35/−15|parseTLSSpoofOptions,parseClientHelloOptions,applyTLSSpoof,wrapConn|改 a9ed5b201 ≈7382be7ba|LXPORT-04 同路径|
|1777 5a39cd6ce|common/tls/reality_client.go|M +5/−1|Client,ClientHandshake|改 a9ed5b201 ≈7382be7ba|LXPORT-04 同路径|
|1777 5a39cd6ce|common/tls/std_client.go|M +20/−44|STDConfig,Client,newSTDClient|改 a9ed5b201 ≈7382be7ba|LXPORT-04 同路径|
|1777 5a39cd6ce|common/tls/system_client.go|M +1/−1|ValidateSystemTLSOptions|同 a9ed5b201 ≈7382be7ba|LXPORT-04 同路径|
|1777 5a39cd6ce|common/tls/utls_client.go|M +22/−47|STDConfig,SetSessionIDGenerator,newUTLSClient|改 a9ed5b201 ≈7382be7ba|LXPORT-04 同路径|
|1777 5a39cd6ce|common/tlsfragment/conn.go|M +68/−131|NewConn,Write,writeClientHello,writeSegments,writeRecords|改 a9ed5b201 ≈7382be7ba|LXPORT-04 同路径|
|1777 5a39cd6ce|common/tlsfragment/disorder.go|A +65/−0|writeDisorder,writeWithLowTTL|同 a9ed5b201 ≈7382be7ba|LXPORT-04 同路径|
|1777 5a39cd6ce|common/tlsfragment/wait_linux.go|M +20/−0|writeAndWaitAck,waitForSend|同 a9ed5b201 ≈7382be7ba|LXPORT-04 同路径|
|1777 5a39cd6ce|common/tlsfragment/wait_send_stub.go|A +7/−0|waitForSend|同 a9ed5b201 ≈7382be7ba|LXPORT-04 同路径|
|1777 5a39cd6ce|constant/tls.go|M +6/−0|const|改 a9ed5b201 ≈7382be7ba|同路径|
|1777 5a39cd6ce|experimental/deprecated/constants.go|M +10/−0||改 4a0bcf0bb ≈7382be7ba|同路径|
|1777 5a39cd6ce|option/rule_action.go|M +27/−7|UnmarshalJSONContext|改 986559c54 ≈7382be7ba|同路径|
|1777 5a39cd6ce|option/rule_nested.go|M +2/−2|inspectRouteRuleAction|同 a9ed5b201 ≈7382be7ba|同路径|
|1777 5a39cd6ce|option/tls.go|M +75/−4|ReplaceInboundTLSOptions,UnmarshalJSONContext,DescribeSchema,mergeRecordFragment|改 a9ed5b201 ≈7382be7ba|同路径|
|1777 5a39cd6ce|protocol/naive/outbound.go|M +1/−1|NewOutbound|改 4a0bcf0bb ≈7382be7ba|同路径|
|1777 5a39cd6ce|route/conn.go|M +12/−4|NewConnection|改 a9ed5b201 ≈7382be7ba|MEM-05 同路径|
|1777 5a39cd6ce|route/route.go|M +2/−5||改 731fba609 ≈7382be7ba|JJB-ARCH-03 同路径|
|1777 5a39cd6ce|route/rule/rule_action.go|M +4/−9|newRuleActionRouteOptions,Descriptions|改 986559c54 ≈7382be7ba|JJB-ARCH-03 同路径|
|1779 14a433383|adapter/network.go|M +1/−0|GatewayMACAddresses|改 1561c2b10 ≈af6578382|同路径|
|1779 14a433383|option/rule.go|M +1/−0||改 986559c54 ≈af6578382|同路径|
|1779 14a433383|option/rule_dns.go|M +1/−0||改 986559c54 ≈af6578382|同路径|
|1779 14a433383|route/network.go|M +1/−0||改 1561c2b10 ≈af6578382|JJB-ARCH-03 同路径|
|1779 14a433383|route/network_environment.go|M +10/−6|NetworkEnvironment,GatewayMACAddresses,updateNetworkEnvironment|同 a9ed5b201 ≈af6578382|JJB-ARCH-03 同路径|
|1779 14a433383|route/network_environment_darwin.go|M +5/−0|systemNeighborHardwareAddresses|同 a9ed5b201 ≈af6578382|JJB-ARCH-03 同路径|
|1779 14a433383|route/network_environment_macos.go|A +51/−0|systemGatewayMACAddress|同 a9ed5b201 ≈af6578382|JJB-ARCH-03 同路径|
|1779 14a433383|route/network_environment_macos_stub.go|A +12/−0|systemGatewayMACAddress|同 a9ed5b201 ≈af6578382|JJB-ARCH-03 同路径|
|1779 14a433383|route/rule/rule_default.go|M +5/−0|NewDefaultRule|改 a9ed5b201 ≈af6578382|JJB-ARCH-03 同路径|
|1779 14a433383|route/rule/rule_dns.go|M +5/−0|NewDefaultDNSRule|同 a9ed5b201 ≈af6578382|JJB-ARCH-03 同路径|
|1779 14a433383|route/rule/rule_item_gateway_mac_address.go|A +37/−0|NewGatewayMACAddressItem,Match,String|同 a9ed5b201 ≈af6578382|JJB-ARCH-03 同路径|
|1779 14a433383|route/rule/rule_item_source_mac_address.go|M +9/−6|newMACAddressMap|同 a9ed5b201 ≈af6578382|JJB-ARCH-03 同路径|
|1780 1561c2b10|adapter/network.go|M +2/−0|SourceAddresses|同 a9ed5b201 ≈1800cc11a|同路径|
|1780 1561c2b10|common/dialer/default.go|M +100/−68|NewDefault,DialContext,localAddress,dialerFor,DialParallelNetwork…|改 a9ed5b201 ≈1800cc11a|同路径|
|1780 1561c2b10|common/dialer/default_parallel_interface.go|M +1/−1|dialInterface|同 a9ed5b201 ≈1800cc11a|同路径|
|1780 1561c2b10|common/dialer/tfo.go|M +10/−18|DialSlowContext,newSlowOpenConn,Write|同 a9ed5b201 ≈1800cc11a|同路径|
|1780 1561c2b10|common/sourceaddr/address.go|A +110/−0|Update,snapshot,Lookup,preferOver|同 a9ed5b201 ≈1800cc11a|同路径|
|1780 1561c2b10|common/sourceaddr/address_darwin.go|A +93/−0|unixIoctlPtr,systemAddresses,readAddress|同 a9ed5b201 ≈1800cc11a|同路径|
|1780 1561c2b10|common/sourceaddr/address_linux.go|A +59/−0|systemAddresses|同 a9ed5b201 ≈1800cc11a|同路径|
|1780 1561c2b10|common/sourceaddr/address_other.go|A +9/−0|systemAddresses|同 a9ed5b201 ≈1800cc11a|同路径|
|1780 1561c2b10|common/sourceaddr/address_windows.go|A +37/−0|systemAddresses|同 a9ed5b201 ≈1800cc11a|同路径|
|1780 1561c2b10|common/sourceaddr/interface.go|A +15/−0|interfaceAddresses|同 a9ed5b201 ≈1800cc11a|同路径|
|1780 1561c2b10|option/outbound.go|M +42/−2|MarshalText,UnmarshalText,DescribeSchema|改 a9ed5b201 ≈1800cc11a|同路径|
|1780 1561c2b10|route/network.go|M +11/−0|Start,InterfaceFinder,SourceAddresses|改 a9ed5b201 ≈1800cc11a|JJB-ARCH-03 同路径|
|1781 e4a8e1969|protocol/bridge/backend_darwin.go|M +5/−3|Start,start|同 a9ed5b201 ≈98228c11a|同路径|
|1781 e4a8e1969|protocol/tailscale/endpoint.go|M +4/−7|start|改 a9ed5b201 ≈98228c11a|FIX-08 同路径|
|1781 e4a8e1969|protocol/tun/inbound.go|M +7/−1|Start|改 a9ed5b201 ≈98228c11a|ARCH-02 同路径|
|1781 e4a8e1969|transport/device/device.go|M +2/−0|IsLocalAddress|改 a9ed5b201 ≈98228c11a|同路径|
|1781 e4a8e1969|transport/device/stack.go|M +12/−1|newStackDevice,Start,IsLocalAddress|改 a9ed5b201 ≈98228c11a|同路径|
|1781 e4a8e1969|transport/device/system.go|M +40/−34|startLocked,buildTunOptions,UpdateConfiguration,stopLocked,Close…|改 a9ed5b201 ≈98228c11a|同路径|
|1781 e4a8e1969|transport/device/system_stack.go|M +8/−0|UpdateConfiguration,IsLocalAddress,PathMTU|改 a9ed5b201 ≈98228c11a|同路径|
|1781 e4a8e1969|transport/device/tun.go|M +13/−4|OpenTun|同 a9ed5b201 ≈98228c11a|同路径|
|1782 6969d8e2d|adapter/ikev2.go|D +0/−37||离 a9ed5b201 ≈35336d802|未定位|
|1782 6969d8e2d|adapter/openconnect.go|D +0/−101||离 a9ed5b201 ≈35336d802|未定位|
|1782 6969d8e2d|adapter/openvpn.go|D +0/−57||离 a9ed5b201 ≈35336d802|未定位|
|1782 6969d8e2d|adapter/vpn.go|A +154/−0|State,SetAddresses|改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|cmd/sing-box/cmd_api_ikev2.go|D +0/−105|init,runAPIIKEv2Status,writeIKEv2StatusBlock|离 a9ed5b201 ≈35336d802|未定位|
|1782 6969d8e2d|cmd/sing-box/cmd_api_openconnect.go|D +0/−63|init,subscribeOpenConnectStatus,recvOpenConnectStatus,openConnectChallengeSummary|离 a9ed5b201 ≈35336d802|未定位|
|1782 6969d8e2d|cmd/sing-box/cmd_api_openconnect_auth.go|D +0/−297|init,runAPIOpenConnectAuth,openConnectAuthLoop,handleOpenConnectChallenge,watchOpenConnectChallenge…|离 a9ed5b201 ≈35336d802|未定位|
|1782 6969d8e2d|cmd/sing-box/cmd_api_openconnect_auth_browser.go|D +0/−290|deriveOpenConnectBrowserMode,submitOpenConnectBrowser,collectOpenConnectBrowserResult,resolve,parseOpenConnectCallbackTarget…|离 a9ed5b201 ≈35336d802|未定位|
|1782 6969d8e2d|cmd/sing-box/cmd_api_openconnect_cancel.go|D +0/−59|init,runAPIOpenConnectCancel|离 a9ed5b201 ≈35336d802|未定位|
|1782 6969d8e2d|cmd/sing-box/cmd_api_openconnect_openvpn.go|D +0/−331|resolveVPNEndpoint,newVPNStatusWatcher,run,current,newInteractiveInput…|离 a9ed5b201 ≈35336d802|未定位|
|1782 6969d8e2d|cmd/sing-box/cmd_api_openconnect_status.go|D +0/−93|init,runAPIOpenConnectStatus,writeOpenConnectStatusBlock|离 a9ed5b201 ≈35336d802|未定位|
|1782 6969d8e2d|cmd/sing-box/cmd_api_openvpn.go|D +0/−62|init,subscribeOpenVPNStatus,recvOpenVPNStatus,openVPNChallengeSummary|离 a9ed5b201 ≈35336d802|未定位|
|1782 6969d8e2d|cmd/sing-box/cmd_api_openvpn_auth.go|D +0/−355|init,runAPIOpenVPNAuth,openVPNAuthLoop,handleOpenVPNChallenge,watchOpenVPNChallenge…|离 a9ed5b201 ≈35336d802|未定位|
|1782 6969d8e2d|cmd/sing-box/cmd_api_openvpn_cancel.go|D +0/−61|init,runAPIOpenVPNCancel|离 a9ed5b201 ≈35336d802|未定位|
|1782 6969d8e2d|cmd/sing-box/cmd_api_openvpn_status.go|D +0/−99|init,runAPIOpenVPNStatus,writeOpenVPNStatusBlock|离 a9ed5b201 ≈35336d802|未定位|
|1782 6969d8e2d|cmd/sing-box/cmd_api_vpn.go|A +155/−0|init,newVPNCommand,run,recvVPNStatus|改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|cmd/sing-box/cmd_api_vpn_auth.go|A +243/−0|run,current,watchChallenge,authenticate,handleChallenge…|改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|cmd/sing-box/cmd_api_vpn_auth_browser.go|A +238/−0|collectBrowserResult,resolve,parseVPNCallbackTarget,runVPNCallbackListener,promptVPNBrowserCookies…|改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|cmd/sing-box/cmd_api_vpn_auth_input.go|A +186/−0|readInteractiveInput,readTerminalLine,read,promptText,promptConfirm…|同 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|cmd/sing-box/cmd_api_vpn_status.go|A +85/−0|writeStatus,formatAuthDeadline|改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|constant/proxy.go|M +5/−5|ProxyDisplayName|改 45cae7209 ≈35336d802|同路径|
|1782 6969d8e2d|constant/vpn.go|A +19/−0|const|改 45cae7209 ≈35336d802|同路径|
|1782 6969d8e2d|daemon/started_service.go|M +1/−365|NewSTUNTestResult,resolveEndpoint,subscribeEndpointStatus,GetTailscaleCertificate,SubscribeOpenConnectStatus…|改 a9ed5b201 ≈35336d802|MEM-07 同路径|
|1782 6969d8e2d|daemon/started_service.pb.go|M +1338/−856|GetChallenge,GetForm,isOpenConnectAuthChallenge_Challenge,Reset,String…|改 a9ed5b201 ≈35336d802|MEM-07 同路径|
|1782 6969d8e2d|daemon/started_service_grpc.pb.go|M +110/−32|SubscribeOpenConnectStatus,SubmitOpenConnectAuthResponse,CancelOpenConnectAuthChallenge,SubmitOpenVPNChallengeResponse,CancelOpenVPNChallenge…|改 a9ed5b201 ≈35336d802|MEM-07 同路径|
|1782 6969d8e2d|daemon/started_service_vpn.go|A +217/−0|SubscribeVPNStatus,subscribeVPNStatus,vpnEndpointStatusToProto,VPNBrowserStorageID,vpnAuthFormToProto…|改 a9ed5b201 ≈35336d802|MEM-07 同路径|
|1782 6969d8e2d|daemon/started_service_vpn_legacy.go|A +142/−0|SubscribeOpenConnectStatus,legacyOpenConnectStatus,SubmitOpenConnectAuthResponse,CancelOpenConnectAuthChallenge,SubscribeOpenVPNStatus…|改 a9ed5b201 ≈35336d802|MEM-07 同路径|
|1782 6969d8e2d|daemon/vpnclient/client.go|A +46/−0|New,Subscribe,Submit,Cancel|同 a9ed5b201 ≈35336d802|MEM-07 同路径|
|1782 6969d8e2d|daemon/vpnclient/legacy.go|A +235/−0|Subscribe,receive,Recv,Submit,Cancel…|同 a9ed5b201 ≈35336d802|MEM-07 同路径|
|1782 6969d8e2d|experimental/libbox/command_client.go|M +65/−117|api,connect,Disconnect,getClientForCall,GetStartedAt…|改 a9ed5b201 ≈35336d802|MEM-07 同路径|
|1782 6969d8e2d|experimental/libbox/command_client_desktop.go|M +2/−3|subscribeStatus|同 a9ed5b201 ≈35336d802|MEM-07 同路径|
|1782 6969d8e2d|experimental/libbox/command_types_ikev2.go|D +0/−65|ikev2EndpointStatusFromGRPC|离 a9ed5b201 ≈35336d802|MEM-07 experimental/libbox/command_server.go|
|1782 6969d8e2d|experimental/libbox/command_types_openconnect.go|D +0/−213|openConnectFormResponseToProto,toProto,openConnectStatusUpdateFromGRPC,openConnectEndpointStatusFromGRPC|离 a9ed5b201 ≈35336d802|MEM-07 experimental/libbox/command_server.go|
|1782 6969d8e2d|experimental/libbox/command_types_openvpn.go|D +0/−102|openVPNStatusUpdateFromGRPC,openVPNEndpointStatusFromGRPC|离 a9ed5b201 ≈35336d802|MEM-07 experimental/libbox/command_server.go|
|1782 6969d8e2d|experimental/libbox/command_types_vpn.go|A +297/−0|callVPN,SubmitVPNFormResponse,SubmitVPNBrowserResponse,CancelVPNAuthChallenge,vpnEndpointStatusFromGRPC…|改 a9ed5b201 ≈35336d802|MEM-07 同路径|
|1782 6969d8e2d|experimental/locale/locale.go|M +20/−0|VPNStateText,VPNFieldLabel|改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_ar.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_bg.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_bn.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_ca.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_cs.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_da.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_de.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_el.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_es.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_es_419.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_fa.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_fi.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_fr.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_fr_CA.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_gu.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_he.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_hi.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_hr.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_hu.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_id.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_it.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_ja.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_kk.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_kn.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_ko.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_lt.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_ml.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_mr.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_ms.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_nb.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_nl.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_or.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_pa.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_pl.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_pt_BR.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_pt_PT.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_ro.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_ru.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_sk.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_sl.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_sv.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_ta.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_te.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_th.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_tr.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_uk.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_ur.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_vi.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_zh_HK.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_zh_Hans.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|experimental/locale/locale_zh_Hant.go|M +3/−0||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|protocol/ikev2/status.go|M +12/−26|IKEv2Status,VPNStatus|同 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|protocol/openconnect/client.go|M +3/−13|handleTunnelConfiguration|改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|protocol/openconnect/status.go|M +33/−42|OpenConnectStatus,VPNStatus,StatusUpdated,CompleteAuthChallenge,authChallengeError|同 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|protocol/openvpn/client.go|M +1/−1||改 a9ed5b201 ≈35336d802|同路径|
|1782 6969d8e2d|protocol/openvpn/status.go|M +64/−38|OpenVPNStatus,VPNStatus,authForm,StatusUpdated,CompleteChallenge…|同 a9ed5b201 ≈35336d802|同路径|
|1783 45cae7209|constant/dns.go|M +1/−0||改 a9ed5b201 ≈702e76541|同路径|
|1783 45cae7209|constant/proxy.go|M +6/−0|ProxyDisplayName|改 a9ed5b201 ≈702e76541|同路径|
|1783 45cae7209|constant/vpn.go|M +1/−0||改 a9ed5b201 ≈702e76541|同路径|
|1783 45cae7209|include/registry.go|M +2/−0|EndpointRegistry,DNSTransportRegistry|改 a9ed5b201 ≈702e76541|同路径|
|1783 45cae7209|include/sstp.go|A +17/−0|registerSSTPEndpoints,registerSSTPDNSTransport|同 a9ed5b201 ≈702e76541|同路径|
|1783 45cae7209|include/sstp_stub.go|A +30/−0|registerSSTPEndpoints,registerSSTPDNSTransport|同 a9ed5b201 ≈702e76541|同路径|
|1783 45cae7209|option/sstp.go|A +67/−0|import|改 a9ed5b201 ≈702e76541|同路径|
|1783 45cae7209|protocol/sstp/client.go|A +304/−0|NewClientEndpoint,Start,configureTunnel,InterfaceUpdated,OnDemand…|改 a9ed5b201 ≈702e76541|同路径|
|1783 45cae7209|protocol/sstp/dns_transport.go|A +234/−0|RegisterDNSTransport,NewDNSTransport,Start,References,Reset…|同 a9ed5b201 ≈702e76541|同路径|
|1783 45cae7209|protocol/sstp/endpoint.go|A +295/−0|RegisterEndpoint,newEndpointBase,initializeDevice,startReading,PortAddresses…|改 a9ed5b201 ≈702e76541|同路径|
|1783 45cae7209|protocol/sstp/server.go|A +167/−0|NewServerEndpoint,Start,inboundContext,outboundDialer,PreMatchFlow…|同 a9ed5b201 ≈702e76541|同路径|
|1783 45cae7209|protocol/sstp/status.go|A +36/−0|VPNStatus,StatusUpdated|同 a9ed5b201 ≈702e76541|同路径|
|1783 45cae7209|protocol/sstp/tls.go|A +65/−0|clientEAPTLS,serverClientCAs|同 a9ed5b201 ≈702e76541|同路径|
|1785 b2c2ab03d|cmd/internal/app_store_connect/main.go|M +1/−55|main,submitAppStoreVersion,publishAppStore|同 a9ed5b201 ≈71a36dc30|同路径|
|1787 dde6227f1|dns/transport/multiplexer.go|M +2/−5|completeContextDone|改 a9ed5b201 ≈1208f08ec|FIX-04 同路径|
|1788 731fba609|adapter/dns.go|M +0/−1||改 a9ed5b201 ≈2d6273d73|同路径|
|1788 731fba609|adapter/inbound.go|M +33/−39|DNSResponseAddresses,AppendDNSRecordAddresses|改 cabe4b238 ≈2d6273d73|同路径|
|1788 731fba609|common/sniff/quic.go|M +1/−1|QUICClientHello|同 a9ed5b201 ≈2d6273d73|同路径|
|1788 731fba609|common/sniff/tls.go|M +1/−4|TLSClientHello|同 a9ed5b201 ≈2d6273d73|同路径|
|1788 731fba609|dns/router.go|M +15/−90|NewRouter,prepareExchange,recordReverseMapping,echPublicName,ClearCache…|改 a9ed5b201 ≈2d6273d73|JJB-ARCH-05 同路径|
|1788 731fba609|route/route.go|M +0/−2|prepareMatchMetadata|改 986559c54 ≈2d6273d73|JJB-ARCH-03 同路径|
|1790 a7aa70b7c|common/httpclient/http2_config.go|M +1/−1|NewHTTP2Config,newHTTP2Config|同 a9ed5b201 ≈b70597736|ARCH-06 同路径|
|1790 a7aa70b7c|common/httpclient/http2_transport.go|M +1/−1|newHTTP2Transport|改 d84a67ca5 ≈b70597736|ARCH-06 同路径|
|1790 a7aa70b7c|transport/http/client.go|M +15/−25|NewClient,DialContext,proxyStatusError,statusError|改 d84a67ca5 ≈b70597736|FIX-06 同路径|
|1790 a7aa70b7c|transport/http/client_h2.go|M +48/−53|initHTTP2,dialHTTP2,connectHTTP2,roundTripHTTP2,openHTTP2…|改 d84a67ca5 ≈b70597736|FIX-06 同路径|
|1790 a7aa70b7c|transport/http/extended_connect_legacy.go|M +0/−2||同 a9ed5b201 ≈b70597736|FIX-06 同路径|
|1790 a7aa70b7c|transport/http/extended_connect_wrap_badlinkname.go|M +0/−2||同 a9ed5b201 ≈b70597736|FIX-06 transport/http/client.go|
|1790 a7aa70b7c|transport/http/extended_connect_wrap_stub.go|D +0/−5||离 a9ed5b201 ≈b70597736|FIX-06 transport/http/client.go|
|1790 a7aa70b7c|transport/http/tunnel_client.go|M +24/−40|openTunnel,openTunnelHTTP1,openTunnelHTTP2|改 a9ed5b201 ≈b70597736|FIX-06 同路径|
|1790 a7aa70b7c|transport/http2client/client.go|M +113/−168|NewClient,NewDialFunc,NewTunnelClient,Acquire,Open…|改 d84a67ca5 ≈b70597736|同路径|
|1790 a7aa70b7c|transport/http2client/client_conn.go|A +204/−0|newClientConn,isClosed,waitSettings,state,openStream…|改 d84a67ca5 ≈b70597736|未定位|
|1790 a7aa70b7c|transport/http2client/client_conn_legacy.go|D +0/−37|newTunnelTransport,Reserve|离 a9ed5b201 ≈b70597736|同路径|
|1790 a7aa70b7c|transport/http2client/client_conn_wrap.go|D +0/−33|newTunnelTransport,transportFromH1Transport,transportHTTP2NewClientConn|离 a9ed5b201 ≈b70597736|同路径|
|1790 a7aa70b7c|transport/http2client/conn.go|M +199/−74|setup,WaitResponse,responseTimeout,Read,finishResponse…|改 a9ed5b201 ≈b70597736|同路径|
|1790 a7aa70b7c|transport/http2client/headers.go|A +121/−0|Error,NewHeader,writeHeaders,receiveHeaders|同 a9ed5b201 ≈b70597736|未定位|
|1790 a7aa70b7c|transport/http2client/read.go|A +251/−0|readLoop,receive,receiveData,applySetting,enqueue…|改 a9ed5b201 ≈b70597736|未定位|
|1790 a7aa70b7c|transport/http2client/write.go|A +146/−0|queueControl,hasWritableStream,writeLoop,queueAck,finishWrite…|同 a9ed5b201 ≈b70597736|未定位|
|1790 a7aa70b7c|transport/v2raygrpclite/client.go|M +16/−25|NewClient|改 a9ed5b201 ≈b70597736|同路径|
|1790 a7aa70b7c|transport/v2raygrpclite/conn.go|M +21/−75|newGunConn,read,Write,WriteBuffer,FrontHeadroom…|同 a9ed5b201 ≈b70597736|同路径|
|1790 a7aa70b7c|transport/v2raygrpclite/server.go|M +4/−1|ServeHTTP|改 a9ed5b201 ≈b70597736|同路径|
|1790 a7aa70b7c|transport/v2rayhttp/client.go|M +75/−102|NewClient,DialContext,dialHTTP,dialHTTP2,MultiplexEnabled…|改 a9ed5b201 ≈b70597736|同路径|
|1791 6d7278f68|common/httpclient/http3_transport.go|M +2/−0|roundTripHTTP3Race|改 d84a67ca5 ≈20d5ed2ca|ARCH-06 同路径|
|1792 4a0bcf0bb|experimental/deprecated/constants.go|M +10/−0||改 a9ed5b201 ≈e2e2a245b|同路径|
|1792 4a0bcf0bb|option/http.go|M +8/−4||改 d84a67ca5 ≈e2e2a245b|同路径|
|1792 4a0bcf0bb|option/naive.go|M +12/−9||同 a9ed5b201 ≈e2e2a245b|同路径|
|1792 4a0bcf0bb|protocol/naive/outbound.go|M +27/−18|NewOutbound|同 a9ed5b201 ≈e2e2a245b|同路径|
|1793 d84a67ca5|common/httpclient/apple_transport_darwin.go|M +3/−0|newAppleSessionConfig|同 a9ed5b201 ≈ccff3057e|ARCH-06 同路径|
|1793 d84a67ca5|common/httpclient/client.go|M +34/−20|NewTransport,newTransport|改 a9ed5b201 ≈ccff3057e|ARCH-06 同路径|
|1793 d84a67ca5|common/httpclient/http2_transport.go|M +16/−15|newHTTP2Transport,isH2Fallback,markH2Fallback,RoundTrip|同 a9ed5b201 ≈ccff3057e|ARCH-06 同路径|
|1793 d84a67ca5|common/httpclient/http3_transport.go|M +12/−16|newHTTP3FallbackTransport,Close,h3Broken,clearH3Broken,markH3Broken|同 a9ed5b201 ≈ccff3057e|ARCH-06 同路径|
|1793 d84a67ca5|common/httpclient/http3_transport_stub.go|M +1/−1|newHTTP3FallbackTransport|同 a9ed5b201 ≈ccff3057e|ARCH-06 同路径|
|1793 d84a67ca5|common/httpclient/managed_transport.go|M +49/−30|Close,getEpoch,expired,rebuild,acquireEpoch…|同 a9ed5b201 ≈ccff3057e|ARCH-06 同路径|
|1793 d84a67ca5|option/http.go|M +29/−27|MarshalJSON,UnmarshalJSONContext,unmarshalHTTPVersionOptions,unmarshalVersionOptions,httpVersionsVariant…|同 a9ed5b201 ≈ccff3057e|同路径|
|1793 d84a67ca5|option/masque.go|M +3/−4|ResolvedVersion,UnmarshalJSONContext|改 a9ed5b201 ≈ccff3057e|ARCH-03/FIX-07 同路径|
|1793 d84a67ca5|option/simple.go|M +3/−4|UnmarshalJSONContext|同 a9ed5b201 ≈ccff3057e|同路径|
|1793 d84a67ca5|protocol/http/outbound.go|M +10/−8|NewOutbound|同 a9ed5b201 ≈ccff3057e|FIX-06 同路径|
|1793 d84a67ca5|protocol/masque/client.go|M +9/−8|NewClientEndpoint|改 a9ed5b201 ≈ccff3057e|ARCH-03/FIX-07 同路径|
|1793 d84a67ca5|transport/http/client.go|M +16/−15|NewClient|改 a9ed5b201 ≈ccff3057e|FIX-06 同路径|
|1793 d84a67ca5|transport/http/client_h2.go|M +8/−7|initHTTP2|改 a9ed5b201 ≈ccff3057e|FIX-06 同路径|
|1793 d84a67ca5|transport/http/client_h3.go|M +64/−36|init,newHTTP3Client,acquire,dialConn,retire…|改 a9ed5b201 ≈ccff3057e|FIX-06 同路径|
|1793 d84a67ca5|transport/http2client/client.go|M +6/−5||改 a9ed5b201 ≈ccff3057e|同路径|
|1793 d84a67ca5|transport/http2client/client_conn.go|M +9/−0|state,openStream|同 a9ed5b201 ≈ccff3057e|未定位|
|1795 986559c54|common/sniff/bittorrent.go|M +1/−8|UTP|同 a9ed5b201 ≈41c6b9cfc|同路径|
|1795 986559c54|common/sniff/stun.go|M +7/−6|Is,Uint16,ParseBindingRequest|改 a9ed5b201 ≈41c6b9cfc|同路径|
|1795 986559c54|common/sniff/tailscale.go|A +36/−0|TailscaleDisco,unwrapTailscalePeerRelay|同 a9ed5b201 ≈41c6b9cfc|FIX-08 protocol/tailscale/endpoint.go|
|1795 986559c54|common/sniff/wireguard.go|A +52/−0|WireGuard,isWireGuardHandshake|同 a9ed5b201 ≈41c6b9cfc|ARCH-01/FIX-01 同路径|
|1795 986559c54|constant/protocol.go|M +18/−15||改 a9ed5b201 ≈41c6b9cfc|同路径|
|1795 986559c54|option/rule.go|M +1/−1||改 a9ed5b201 ≈41c6b9cfc|同路径|
|1795 986559c54|option/rule_action.go|M +1/−1|UnmarshalJSONContext|改 cabe4b238 ≈41c6b9cfc|同路径|
|1795 986559c54|option/rule_dns.go|M +1/−1||同 a9ed5b201 ≈41c6b9cfc|同路径|
|1795 986559c54|route/route.go|M +2/−0||改 cabe4b238 ≈41c6b9cfc|JJB-ARCH-03 同路径|
|1795 986559c54|route/rule/rule_action.go|M +4/−0|build|改 cabe4b238 ≈41c6b9cfc|JJB-ARCH-03 同路径|
|1796 cabe4b238|adapter/inbound.go|M +1/−0||改 a9ed5b201 ≈b990a4df0|同路径|
|1796 cabe4b238|adapter/outbound.go|M +5/−0|IPOnly|改 a9ed5b201 ≈b990a4df0|同路径|
|1796 cabe4b238|option/rule_action.go|M +1/−0||改 a9ed5b201 ≈b990a4df0|同路径|
|1796 cabe4b238|protocol/socks/outbound.go|M +5/−1|RegisterOutbound,NewOutbound,IPOnly|改 a9ed5b201 ≈b990a4df0|同路径|
|1796 cabe4b238|protocol/tailscale/tailcat_outbound.go|M +5/−1|InterfaceUpdated,IPOnly|改 a9ed5b201 ≈b990a4df0|FIX-08 同路径|
|1796 cabe4b238|protocol/vless/outbound.go|M +5/−0|RegisterOutbound,NewOutbound,IPOnly|改 a9ed5b201 ≈b990a4df0|同路径|
|1796 cabe4b238|protocol/vmess/outbound.go|M +5/−0|RegisterOutbound,Start,IPOnly|同 a9ed5b201 ≈b990a4df0|同路径|
|1796 cabe4b238|route/route.go|M +22/−7|routeConnection,resolveOutbound,outboundRequiresIP,routePacketConnection,PreMatch…|改 a9ed5b201 ≈b990a4df0|JJB-ARCH-03 同路径|
|1796 cabe4b238|route/rule/rule_action.go|M +5/−0|NewRuleAction,String|改 a9ed5b201 ≈b990a4df0|JJB-ARCH-03 同路径|
|1797 a9ed5b201|adapter/dns.go|M +0/−1||同 5a7162f03 ≈2d6273d73|同路径|
|1797 a9ed5b201|adapter/ikev2.go|D +0/−37||离 a236f2c5b ≈35336d802|未定位|
|1797 a9ed5b201|adapter/inbound.go|M +35/−41|DNSResponseAddresses,AppendDNSRecordAddresses|同 f5bd99fde|同路径|
|1797 a9ed5b201|adapter/network.go|M +3/−0|SourceAddresses,GatewayMACAddresses|同 ab0e167c1|同路径|
|1797 a9ed5b201|adapter/openconnect.go|D +0/−101||离 35336d802 ≈35336d802|未定位|
|1797 a9ed5b201|adapter/openvpn.go|D +0/−57||离 35336d802 ≈35336d802|未定位|
|1797 a9ed5b201|adapter/outbound.go|M +5/−0|IPOnly|改 b990a4df0 ≈b990a4df0|同路径|
|1797 a9ed5b201|adapter/usbip.go|M +6/−1|SubscribeDevices|同 3d7d70e76 ≈3d7d70e76|同路径|
|1797 a9ed5b201|adapter/vpn.go|A +154/−0|State,SetAddresses|改 35336d802 ≈35336d802|同路径|
|1797 a9ed5b201|box.go|M +1/−1|preStart|改 cb803d007 ≈3adaf962a|JJB-ARCH-00 同路径|
|1797 a9ed5b201|box_lx.go|M +1/−1|recordFragmentSet|改 e62853dbb|未定位|
|1797 a9ed5b201|cmd/internal/app_store_connect/main.go|M +1/−55|main,submitAppStoreVersion,publishAppStore|同 71a36dc30 ≈71a36dc30|同路径|
|1797 a9ed5b201|cmd/internal/format_docs/main.go|D +0/−117|main,processFile|离 f2784a440 ≈f2784a440|未定位|
|1797 a9ed5b201|cmd/internal/merge_apple_xcframework/main.go|D +0/−172|init,main,merge|离 ce1e4a5f7 ≈ce1e4a5f7|未定位|
|1797 a9ed5b201|cmd/internal/update_windows_version/main.go|A +50/−0|init,main|同 8738ec7b7 ≈8738ec7b7|同路径|
|1797 a9ed5b201|cmd/sing-box/cmd_api_ikev2.go|D +0/−105|init,runAPIIKEv2Status,writeIKEv2StatusBlock|离 a236f2c5b ≈35336d802|未定位|
|1797 a9ed5b201|cmd/sing-box/cmd_api_openconnect.go|D +0/−63|init,subscribeOpenConnectStatus,recvOpenConnectStatus,openConnectChallengeSummary|离 35336d802 ≈35336d802|未定位|
|1797 a9ed5b201|cmd/sing-box/cmd_api_openconnect_auth.go|D +0/−297|init,runAPIOpenConnectAuth,openConnectAuthLoop,handleOpenConnectChallenge,watchOpenConnectChallenge…|离 35336d802 ≈35336d802|未定位|
|1797 a9ed5b201|cmd/sing-box/cmd_api_openconnect_auth_browser.go|D +0/−290|deriveOpenConnectBrowserMode,submitOpenConnectBrowser,collectOpenConnectBrowserResult,resolve,parseOpenConnectCallbackTarget…|离 35336d802 ≈35336d802|未定位|
|1797 a9ed5b201|cmd/sing-box/cmd_api_openconnect_cancel.go|D +0/−59|init,runAPIOpenConnectCancel|离 35336d802 ≈35336d802|未定位|
|1797 a9ed5b201|cmd/sing-box/cmd_api_openconnect_openvpn.go|D +0/−331|resolveVPNEndpoint,newVPNStatusWatcher,run,current,newInteractiveInput…|离 35336d802 ≈35336d802|未定位|
|1797 a9ed5b201|cmd/sing-box/cmd_api_openconnect_status.go|D +0/−93|init,runAPIOpenConnectStatus,writeOpenConnectStatusBlock|离 35336d802 ≈35336d802|未定位|
|1797 a9ed5b201|cmd/sing-box/cmd_api_openvpn.go|D +0/−62|init,subscribeOpenVPNStatus,recvOpenVPNStatus,openVPNChallengeSummary|离 35336d802 ≈35336d802|未定位|
|1797 a9ed5b201|cmd/sing-box/cmd_api_openvpn_auth.go|D +0/−355|init,runAPIOpenVPNAuth,openVPNAuthLoop,handleOpenVPNChallenge,watchOpenVPNChallenge…|离 35336d802 ≈35336d802|未定位|
|1797 a9ed5b201|cmd/sing-box/cmd_api_openvpn_cancel.go|D +0/−61|init,runAPIOpenVPNCancel|离 35336d802 ≈35336d802|未定位|
|1797 a9ed5b201|cmd/sing-box/cmd_api_openvpn_status.go|D +0/−99|init,runAPIOpenVPNStatus,writeOpenVPNStatusBlock|离 35336d802 ≈35336d802|未定位|
|1797 a9ed5b201|cmd/sing-box/cmd_api_vpn.go|A +155/−0|init,newVPNCommand,run,recvVPNStatus|改 35336d802 ≈35336d802|同路径|
|1797 a9ed5b201|cmd/sing-box/cmd_api_vpn_auth.go|A +243/−0|run,current,watchChallenge,authenticate,handleChallenge…|改 35336d802 ≈35336d802|同路径|
|1797 a9ed5b201|cmd/sing-box/cmd_api_vpn_auth_browser.go|A +238/−0|collectBrowserResult,resolve,parseVPNCallbackTarget,runVPNCallbackListener,promptVPNBrowserCookies…|改 35336d802 ≈35336d802|同路径|
|1797 a9ed5b201|cmd/sing-box/cmd_api_vpn_auth_input.go|A +186/−0|readInteractiveInput,readTerminalLine,read,promptText,promptConfirm…|同 35336d802 ≈35336d802|同路径|
|1797 a9ed5b201|cmd/sing-box/cmd_api_vpn_status.go|A +85/−0|writeStatus,formatAuthDeadline|改 35336d802 ≈35336d802|同路径|
|1797 a9ed5b201|cmd/sing-box/cmd_check.go|M +1/−1|init|同 f5bd99fde ≈f5bd99fde|同路径|
|1797 a9ed5b201|cmd/sing-box/cmd_format.go|M +1/−1|init|同 f5bd99fde ≈f5bd99fde|同路径|
|1797 a9ed5b201|cmd/sing-box/cmd_merge.go|M +1/−1|init|改 f5bd99fde ≈f5bd99fde|同路径|
|1797 a9ed5b201|cmd/sing-box/cmd_run.go|M +20/−17|readConfigAt,readConfig,readConfigAndMerge,mergeOptionsList,create…|改 f5bd99fde ≈f5bd99fde|同路径|
|1797 a9ed5b201|cmd/sing-box/cmd_tools.go|M +1/−1|init|改 f5bd99fde ≈f5bd99fde|同路径|
|1797 a9ed5b201|common/badhttp/server.go|M +2/−21|ConfigureHTTP2|同 fad3f6651 ≈0fef74b06|同路径|
|1797 a9ed5b201|common/dialer/default.go|M +101/−69|NewDefault,DialContext,localAddress,dialerFor,DialParallelNetwork…|改 f5bd99fde|同路径|
|1797 a9ed5b201|common/dialer/default_parallel_interface.go|M +1/−1|dialInterface|同 1800cc11a ≈1800cc11a|同路径|
|1797 a9ed5b201|common/dialer/tfo.go|M +10/−18|DialSlowContext,newSlowOpenConn,Write|同 1800cc11a ≈1800cc11a|同路径|
|1797 a9ed5b201|common/httpclient/apple_transport_darwin.go|M +6/−16|newAppleTransport,newAppleSessionConfig,RoundTrip|同 f5bd99fde|ARCH-06 同路径|
|1797 a9ed5b201|common/httpclient/client.go|M +37/−25|NewTransport,newTransport|改 f5bd99fde|ARCH-06 同路径|
|1797 a9ed5b201|common/httpclient/helpers.go|M +3/−19|cloneRequestForRetry|同 f5bd99fde|ARCH-06 同路径|
|1797 a9ed5b201|common/httpclient/http1_transport.go|M +2/−4|newHTTP1Transport|同 f5bd99fde ≈f5bd99fde|ARCH-06 同路径|
|1797 a9ed5b201|common/httpclient/http2_config.go|M +1/−1|NewHTTP2Config,newHTTP2Config|同 5fec816f2 ≈b70597736|ARCH-06 同路径|
|1797 a9ed5b201|common/httpclient/http2_transport.go|M +17/−22|newHTTP2Transport,isH2Fallback,markH2Fallback,RoundTrip|同 5fec816f2|ARCH-06 同路径|
|1797 a9ed5b201|common/httpclient/http3_transport.go|M +20/−58|newHTTP3RoundTripper,newHTTP3FallbackTransport,roundTripHTTP3Race,Close,h3Broken…|同 f5bd99fde|ARCH-06 同路径|
|1797 a9ed5b201|common/httpclient/http3_transport_stub.go|M +1/−1|newHTTP3FallbackTransport|同 ccff3057e ≈ccff3057e|ARCH-06 同路径|
|1797 a9ed5b201|common/httpclient/managed_transport.go|M +49/−30|Close,getEpoch,expired,rebuild,acquireEpoch…|同 ccff3057e ≈ccff3057e|ARCH-06 同路径|
|1797 a9ed5b201|common/sniff/bittorrent.go|M +4/−0|UTP|同 41c6b9cfc|同路径|
|1797 a9ed5b201|common/sniff/quic.go|M +1/−1|QUICClientHello|同 5a7162f03 ≈2d6273d73|同路径|
|1797 a9ed5b201|common/sniff/stun.go|M +7/−6|Is,Uint16,ParseBindingRequest|改 41c6b9cfc ≈41c6b9cfc|同路径|
|1797 a9ed5b201|common/sniff/tailscale.go|A +36/−0|TailscaleDisco,unwrapTailscalePeerRelay|同 41c6b9cfc ≈41c6b9cfc|FIX-08 protocol/tailscale/endpoint.go|
|1797 a9ed5b201|common/sniff/tailscale_lx.go|D +0/−32|TailscaleDisco|离 |FIX-08 protocol/tailscale/endpoint.go|
|1797 a9ed5b201|common/sniff/tls.go|M +1/−4|TLSClientHello|同 5a7162f03 ≈2d6273d73|同路径|
|1797 a9ed5b201|common/sniff/wireguard.go|A +52/−0|WireGuard,isWireGuardHandshake|同 41c6b9cfc ≈41c6b9cfc|ARCH-01/FIX-01 同路径|
|1797 a9ed5b201|common/sniff/wireguard_lx.go|M +21/−47|WireGuard,WireGuardLx|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1797 a9ed5b201|common/sourceaddr/address.go|A +110/−0|Update,snapshot,Lookup,preferOver|同 1800cc11a ≈1800cc11a|同路径|
|1797 a9ed5b201|common/sourceaddr/address_darwin.go|A +93/−0|unixIoctlPtr,systemAddresses,readAddress|同 1800cc11a ≈1800cc11a|同路径|
|1797 a9ed5b201|common/sourceaddr/address_linux.go|A +59/−0|systemAddresses|同 1800cc11a ≈1800cc11a|同路径|
|1797 a9ed5b201|common/sourceaddr/address_other.go|A +9/−0|systemAddresses|同 1800cc11a ≈1800cc11a|同路径|
|1797 a9ed5b201|common/sourceaddr/address_windows.go|A +37/−0|systemAddresses|同 1800cc11a ≈1800cc11a|同路径|
|1797 a9ed5b201|common/sourceaddr/interface.go|A +15/−0|interfaceAddresses|同 1800cc11a ≈1800cc11a|同路径|
|1797 a9ed5b201|common/tls/client.go|M +37/−17|parseTLSSpoofOptions,parseClientHelloOptions,applyTLSSpoof,wrapConn,NewClientWithOptions|改 f2784a440|LXPORT-04 同路径|
|1797 a9ed5b201|common/tls/client_hello_lx.go|A +51/−0|wrapConnLx,sniffGuardNodeLx,newFragmentConnLx|同 |LXPORT-04 common/tls/utls_client.go|
|1797 a9ed5b201|common/tls/mkcert.go|M +6/−1|GenerateCertificate|同  ≈3adaf962a|LXPORT-04 同路径|
|1797 a9ed5b201|common/tls/reality_client.go|M +0/−7|prepareClientHello|改 f455ee096|LXPORT-04 同路径|
|1797 a9ed5b201|common/tls/server.go|M +2/−2|NewServerWithOptions|同 f2784a440 ≈f2784a440|LXPORT-04 同路径|
|1797 a9ed5b201|common/tls/sniff_guard_lx.go|M +5/−4|sniffGuardConnLx,sniffGuardShapeLx|改 d50f09e9e|LXPORT-04 common/tls/utls_client.go|
|1797 a9ed5b201|common/tls/sniff_guard_utls_lx.go|M +10/−1|wrapClientConn|同 |LXPORT-04 go.mod|
|1797 a9ed5b201|common/tls/std_client.go|M +22/−47|STDConfig,Client,newSTDClient|改 d1979042c|LXPORT-04 同路径|
|1797 a9ed5b201|common/tls/system_client.go|M +1/−1|ValidateSystemTLSOptions|同 d1979042c|LXPORT-04 同路径|
|1797 a9ed5b201|common/tls/utls_client.go|M +24/−59|STDConfig,wrapClientConn,SetSessionIDGenerator,newUTLSClient|改 d1979042c|LXPORT-04 同路径|
|1797 a9ed5b201|common/tlsfragment/conn.go|M +68/−131|NewConn,Write,writeClientHello,writeSegments,writeRecords|同 7382be7ba|LXPORT-04 同路径|
|1797 a9ed5b201|common/tlsfragment/disorder.go|A +65/−0|writeDisorder,writeWithLowTTL|同 7382be7ba ≈7382be7ba|LXPORT-04 同路径|
|1797 a9ed5b201|common/tlsfragment/wait_linux.go|M +20/−0|writeAndWaitAck,waitForSend|同 7382be7ba ≈7382be7ba|LXPORT-04 同路径|
|1797 a9ed5b201|common/tlsfragment/wait_send_stub.go|A +7/−0|waitForSend|同 7382be7ba ≈7382be7ba|LXPORT-04 同路径|
|1797 a9ed5b201|constant/dns.go|M +1/−0||改 a236f2c5b ≈702e76541|同路径|
|1797 a9ed5b201|constant/protocol.go|M +21/−20|IKEv1|同 41c6b9cfc|同路径|
|1797 a9ed5b201|constant/proxy.go|M +11/−5|ProxyDisplayName|改 92ff9f1c0|同路径|
|1797 a9ed5b201|constant/tls.go|M +6/−0|const|同 7382be7ba ≈7382be7ba|同路径|
|1797 a9ed5b201|constant/vpn.go|A +20/−0|const|改 35336d802|同路径|
|1797 a9ed5b201|daemon/attached_service.go|M +1/−0|NewAttachedService|同 9902f4bff ≈9902f4bff|MEM-07 同路径|
|1797 a9ed5b201|daemon/deprecated.go|D +0/−29|ReportDeprecated,Get|离 f5bd99fde ≈f5bd99fde|MEM-07 daemon/started_service.go|
|1797 a9ed5b201|daemon/instance.go|M +2/−2|newInstance|改 f5bd99fde|MEM-07 同路径|
|1797 a9ed5b201|daemon/started_service.go|M +148/−494|NewStartedService,resetLogs,updateDefaultLogLevel,interruptStart,waitForStarted…|改 365fea571|MEM-07 同路径|
|1797 a9ed5b201|daemon/started_service.pb.go|M +1690/−1187|GetReset_,GetDefaultLevel,GetDevices,GetReadOnly,GetChallenge…|改 cb803d007|MEM-07 同路径|
|1797 a9ed5b201|daemon/started_service_grpc.pb.go|M +110/−32|SubscribeOpenConnectStatus,SubmitOpenConnectAuthResponse,CancelOpenConnectAuthChallenge,SubmitOpenVPNChallengeResponse,CancelOpenVPNChallenge…|改 cb803d007|MEM-07 同路径|
|1797 a9ed5b201|daemon/started_service_usbip.go|M +43/−57|send,ProvideUSBDevices,SubscribeUSBIPServerStatus,usbSharedDevicesToProto,addUSBDevice…|同 3d7d70e76|MEM-07 同路径|
|1797 a9ed5b201|daemon/started_service_vpn.go|A +217/−0|SubscribeVPNStatus,subscribeVPNStatus,vpnEndpointStatusToProto,VPNBrowserStorageID,vpnAuthFormToProto…|改 35336d802 ≈35336d802|MEM-07 同路径|
|1797 a9ed5b201|daemon/started_service_vpn_legacy.go|A +142/−0|SubscribeOpenConnectStatus,legacyOpenConnectStatus,SubmitOpenConnectAuthResponse,CancelOpenConnectAuthChallenge,SubscribeOpenVPNStatus…|改 35336d802 ≈35336d802|MEM-07 同路径|
|1797 a9ed5b201|daemon/vpnclient/client.go|A +46/−0|New,Subscribe,Submit,Cancel|同 35336d802 ≈35336d802|MEM-07 同路径|
|1797 a9ed5b201|daemon/vpnclient/legacy.go|A +235/−0|Subscribe,receive,Recv,Submit,Cancel…|同 35336d802 ≈35336d802|MEM-07 同路径|
|1797 a9ed5b201|debug_http.go|M +2/−2|startDebugHTTPServer|同  ≈3adaf962a|同路径|
|1797 a9ed5b201|dns/router.go|M +15/−90|NewRouter,prepareExchange,recordReverseMapping,echPublicName,ClearCache…|改 cb803d007 ≈2d6273d73|JJB-ARCH-05 同路径|
|1797 a9ed5b201|dns/transport/local/local_darwin.go|M +132/−40|reset,exchangeAsync,exchangeSingle,dial,writeConnectionRequest…|同  ≈3adaf962a|FIX-04 同路径|
|1797 a9ed5b201|dns/transport/multiplexer.go|M +2/−5|completeContextDone|改 d649db13f ≈1208f08ec|FIX-04 同路径|
|1797 a9ed5b201|experimental/boxdd/application_service.go|M +1/−1|EncodeProfile|同 c331b7e37 ≈c331b7e37|同路径|
|1797 a9ed5b201|experimental/boxdd/authenticode_windows.go|D +0/−131|authenticodeSigner,verifiedSignerCertificate,validateCodeSigningCertificate,validateUntrustedSelfSignedCertificate|离 02ddc1a49 ≈02ddc1a49|同路径|
|1797 a9ed5b201|experimental/boxdd/cmd_run.go|M +1/−1|prepareWorkingDirectory|同 c331b7e37 ≈c331b7e37|同路径|
|1797 a9ed5b201|experimental/boxdd/cmd_worker_windows.go|M +12/−11|prepareWorkerParent,connectDaemon|同 02ddc1a49 ≈02ddc1a49|同路径|
|1797 a9ed5b201|experimental/boxdd/insecure_mode_linux.go|D +0/−32|registerSecurityPolicy,insecureModeAvailable,insecureModePlatformName,insecureModeEnabled|离 02ddc1a49 ≈02ddc1a49|未定位|
|1797 a9ed5b201|experimental/boxdd/insecure_mode_path_linux.go|D +0/−9|normalizeRestrictedPath|离 02ddc1a49 ≈02ddc1a49|未定位|
|1797 a9ed5b201|experimental/boxdd/insecure_mode_path_windows.go|D +0/−12|normalizeRestrictedPath|离 02ddc1a49 ≈02ddc1a49|未定位|
|1797 a9ed5b201|experimental/boxdd/insecure_mode_stub.go|M +1/−0||同 f3e2ffeed ≈f3e2ffeed|同路径|
|1797 a9ed5b201|experimental/boxdd/insecure_mode_supported.go|M +11/−193|insecureFeatureError,CheckFeature,BasePath,TempPath,checkPath…|同 02ddc1a49|同路径|
|1797 a9ed5b201|experimental/boxdd/insecure_mode_windows.go|D +0/−32|registerSecurityPolicy,insecureModeAvailable,insecureModePlatformName,insecureModeEnabled|离 02ddc1a49 ≈02ddc1a49|未定位|
|1797 a9ed5b201|experimental/boxdd/peer_windows.go|M +14/−50|serverHandshake,initializeServerIdentity,processParentIsApplication,processParentID,openLockedExecutable…|同 02ddc1a49 ≈02ddc1a49|同路径|
|1797 a9ed5b201|experimental/boxdd/platform_windows.go|M +12/−530|Initialize,UsePlatformAutoDetectInterfaceControl,AutoDetectInterfaceControl,UsePlatformInterface,OpenInterface…|同 071056b98 ≈02ddc1a49|同路径|
|1797 a9ed5b201|experimental/boxdd/security_windows.go|M +7/−6|secureWindowsInstallation|同 02ddc1a49 ≈02ddc1a49|同路径|
|1797 a9ed5b201|experimental/boxdd/server.go|M +4/−2|configureWorkingDirectoryLocked,startServiceLocked|改 f3e2ffeed|同路径|
|1797 a9ed5b201|experimental/boxdd/update_executable.go|D +0/−77|validateNSISExecutable|离 02ddc1a49 ≈02ddc1a49|未定位|
|1797 a9ed5b201|experimental/boxdd/update_windows.go|M +3/−257|waitUpdateInstaller,windowsExecutableIdentity,windowsVersionString,launchUpdateInstaller,createUpdateInstallerProcess|同 02ddc1a49 ≈02ddc1a49|同路径|
|1797 a9ed5b201|〔略〕|D +0/−376|〔略〕|离 02ddc1a49 ≈02ddc1a49|未定位|
|1797 a9ed5b201|experimental/deprecated/constants.go|M +30/−10||改 8bd6f31c8|同路径|
|1797 a9ed5b201|experimental/deprecated/manager.go|M +37/−0|Report,ContextWithCollector,ReportDeprecated,Take|同 f5bd99fde ≈f5bd99fde|同路径|
|1797 a9ed5b201|experimental/desktop/authenticode_windows.go|A +169/−0|AuthenticodeSigner,verifiedSignerCertificate,validateCodeSigningCertificate,validateUntrustedSelfSignedCertificate,OpenLockedExecutable…|同 02ddc1a49 ≈02ddc1a49|同路径|
|1797 a9ed5b201|experimental/desktop/platform_windows.go|A +559/−0|NewWindowsPlatform,Initialize,UsePlatformAutoDetectInterfaceControl,AutoDetectInterfaceControl,UsePlatformInterface…|同 02ddc1a49 ≈02ddc1a49|同路径|
|1797 a9ed5b201|experimental/desktop/security.go|A +224/−0|RegisterSecurityPolicy,SetDirectories,directories,CheckFeature,BasePath…|同 02ddc1a49|同路径|
|1797 a9ed5b201|experimental/desktop/security_linux.go|A +11/−0|normalizeRestrictedPath|同 02ddc1a49 ≈02ddc1a49|同路径|
|1797 a9ed5b201|experimental/desktop/security_windows.go|A +14/−0|normalizeRestrictedPath|同 02ddc1a49 ≈02ddc1a49|同路径|
|1797 a9ed5b201|experimental/desktop/update_executable_windows.go|A +77/−0|validateNSISExecutable|同 02ddc1a49 ≈02ddc1a49|同路径|
|1797 a9ed5b201|experimental/desktop/update_windows.go|A +334/−0|RemoveStagedUpdate,InstallUpdate,installUpdate,InstallOwnerUpdate,windowsExecutableIdentity…|同 02ddc1a49|同路径|
|1797 a9ed5b201|〔略〕|A +377/−0|〔略〕|改 02ddc1a49 ≈02ddc1a49|同路径|
|1797 a9ed5b201|experimental/libbox/bridge_service_darwin.go|M +1/−4|NewBridgeService|同 c331b7e37 ≈c331b7e37|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/bridge_service_linux.go|M +1/−4|NewBridgeService|同 c331b7e37 ≈c331b7e37|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/bridge_stub.go|M +1/−1|NewBridgeService|同 c331b7e37 ≈c331b7e37|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/build_info.go|M +4/−5|ReadAndroidVPNType|同 ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_client.go|M +253/−326|api,AddCommand,NewStandaloneCommandClient,NewCommandClient,dialTarget…|改 cb803d007|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_client_chain_lx.go|M +13/−21|Positions,GetChainStatus,GetOutboundConfig,chainStateFromGRPC|同 |MEM-07 experimental/libbox/command_server.go|
|1797 a9ed5b201|experimental/libbox/command_client_command_lx.go|M +111/−192|Answers,Outbound,GroupPath,Attempts,handleDNSStream…|改 95fb8c1f3|MEM-07 experimental/libbox/command_server.go|
|1797 a9ed5b201|experimental/libbox/command_client_desktop.go|A +200/−0|desktopClient,callDesktopWithResult,GetServiceOwnership,ClaimService,TakeOverService…|同 02ddc1a49|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_client_remote.go|M +3/−6|newRemoteConnection,NewRemoteCommandClient,NewStandaloneRemoteCommandClient|同 1cf19ba38|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_client_reports.go|A +166/−0|reportSettingsFromProto,toProto,GetReportSettings,SetReportSettings,ListReports…|改 02ddc1a49 ≈02ddc1a49|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_client_stun_lx.go|M +1/−1|deliverSTUNTestStagesEvent|同 |MEM-07 experimental/libbox/command_server.go|
|1797 a9ed5b201|experimental/libbox/command_client_tailscale_lx.go|M +3/−3|GetTailscaleStatus|同 |FIX-08 protocol/tailscale/endpoint.go|
|1797 a9ed5b201|experimental/libbox/command_client_wireguard_lx.go|M +3/−3|GetWireGuardStatus|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1797 a9ed5b201|experimental/libbox/command_connections.go|A +217/−0|NewConnections,ApplyEvents,Get,Query,compareDate…|改 58286100c ≈276c81fc9|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_peer_windows.go|A +162/−0|AuthType,ClientHandshake,ServerHandshake,Info,Clone…|同 14d9325d5 ≈14d9325d5|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_reports_windows.go|A +290/−0|openReports,openReport,reportLookupError,report,forEachReport…|改 02ddc1a49|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_server.go|M +59/−72|newCommandServer,NewCommandServer,Start,serve,Close…|改 1b7aebf73|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_server_windows.go|A +609/−0|NewWindowsCommandServer,Start,restoreOwnerSession,SessionChanged,Close…|改 02ddc1a49|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_settings_windows.go|A +181/−0|insecureModeEnabled,GetSecuritySettings,SetInsecureModeEnabled,GetWorkingDirectory,DestroyWorkingDirectory…|改 02ddc1a49|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_socket_unix.go|A +14/−0|dialCommandSocket|同 02ddc1a49 ≈02ddc1a49|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_socket_windows.go|A +18/−0|dialCommandSocket|同 02ddc1a49 ≈02ddc1a49|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_types.go|M +105/−394|GetItems,Iterator,NewConnections,ApplyEvents,evictClosedConnections…|改 365fea571|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_types_conntest_lx.go|M +77/−141|toGRPC,Key,Value,ID,Parent…|同 |MEM-07 experimental/libbox/command_server.go|
|1797 a9ed5b201|experimental/libbox/command_types_ikev2.go|D +0/−84|Endpoints,IPv4,IPv6,DNS,ikev2EndpointStatusFromGRPC|离 a236f2c5b|MEM-07 experimental/libbox/command_server.go|
|1797 a9ed5b201|experimental/libbox/command_types_nq.go|M +4/−4|networkQualityProgressFromGRPC|同 ce1e4a5f7 ≈ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_types_openconnect.go|D +0/−261|Endpoints,IPv4,IPv6,DNS,Fields…|离 ce1e4a5f7|MEM-07 experimental/libbox/command_server.go|
|1797 a9ed5b201|experimental/libbox/command_types_openvpn.go|D +0/−119|Endpoints,IPv4,IPv6,DNS,openVPNStatusUpdateFromGRPC…|离 ce1e4a5f7|MEM-07 experimental/libbox/command_server.go|
|1797 a9ed5b201|experimental/libbox/command_types_stun.go|M +4/−4|stunTestProgressFromGRPC|同 ce1e4a5f7 ≈ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_types_stun_lx.go|M +4/−4|OnProgress,OnStage,OnResult|同 |MEM-07 experimental/libbox/command_server.go|
|1797 a9ed5b201|experimental/libbox/command_types_taildrop.go|M +18/−44|Files,Receiving,taildropInboxFromGRPC,NewTaildropSendOptions,AddFile…|改 ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_types_tailscale.go|M +32/−73|Endpoints,UserGroups,Health,Peers,TailscaleIPs…|同 ce1e4a5f7|FIX-08 同路径|
|1797 a9ed5b201|experimental/libbox/command_types_tailscale_ping.go|M +3/−3|tailscalePingResultFromGRPC|同 ce1e4a5f7 ≈ce1e4a5f7|FIX-08 同路径|
|1797 a9ed5b201|experimental/libbox/command_types_tailscale_ssh.go|M +4/−22|SendResize,Close|同 ce1e4a5f7|FIX-08 同路径|
|1797 a9ed5b201|experimental/libbox/command_types_usbip.go|M +41/−75|NewUSBDeviceDescriptor,AddInterface,toProto,IsoPacketCount,GetIsoPacket…|同 ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_types_usbip_local.go|M +1/−11|Interfaces|同 ce1e4a5f7 ≈ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_types_usbip_local_darwin.go|M +45/−97|ListDevices,Attach,detachMissing,onURBRequest,OnReady…|同 ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_types_usbip_local_native.go|A +57/−0|usbLocalDeviceInfoFromUSBIP,usbDeviceDescriptorFromLocalInfo|同 02ddc1a49 ≈02ddc1a49|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_types_usbip_local_stub.go|M +4/−4|NewUSBLocalProvider,ListDevices,Attach|同 ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_types_usbip_local_windows.go|A +198/−0|NewUSBLocalProvider,open,request,ListDevices,Attach…|同 02ddc1a49|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_types_usbip_status.go|M +18/−43|Servers,Devices,Interfaces,usbipServerStatusUpdateFromGRPC,usbipServerStatusFromGRPC…|同 ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_types_vpn.go|A +297/−0|callVPN,SubmitVPNFormResponse,SubmitVPNBrowserResponse,CancelVPNAuthChallenge,vpnEndpointStatusFromGRPC…|改 35336d802 ≈35336d802|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/command_types_wireguard_lx.go|M +10/−20|Peers,wireGuardEndpointStatusFromGRPC,peerStatusesFromGRPC|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1797 a9ed5b201|experimental/libbox/command_usbip_windows.go|A +334/−0|Submit,AbortEndpoint,close,localUSBDescriptor,dynamicUSBIPServer…|同 02ddc1a49|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/config.go|M +8/−8|MyInterfaces,GenerateConfigSchema,FormatConfig|同 071056b98|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/connection_owner_android.go|M +5/−5|FindConnectionOwner|同 c331b7e37 ≈c331b7e37|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/connection_owner_darwin.go|M +7/−7|FindConnectionOwner|同 e4ae5cc64|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/deprecated.go|M +3/−23|Impending,Message,MessageWithLink|同 ce1e4a5f7 ≈ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/dns.go|M +42/−81|Exchange,ExchangeAsync,OnCancel,Success,RawSuccess…|同 012bf35a2|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/fdroid.go|M +56/−66|CheckFDroidUpdate,PingFDroidMirrors,PingFDroidMirror,newFDroidRequest,checkFDroidAPI…|同 ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/fdroid_mirrors.go|M +4/−8|GetFDroidMirrors|改 91fa5e071|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/http.go|M +4/−4|errorString,GetContent|同 ce1e4a5f7 ≈ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/internal/desktop/service.pb.go|A +1116/−0|Enum,String,Descriptor,Type,Number…|改 02ddc1a49|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/internal/desktop/service_grpc.pb.go|A +782/−0|NewDesktopClient,GetDaemonInfo,ClaimService,TakeOverService,StartOrReloadService…|同 02ddc1a49|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/iterator.go|D +0/−63|newIterator,newPtrIterator,Len,HasNext,Next…|离 ce1e4a5f7 ≈ce1e4a5f7|MEM-07 experimental/libbox/command_server.go|
|1797 a9ed5b201|experimental/libbox/log.go|M +21/−14|archiveCrashReport,CreateZipArchive,writeZipArchive|改 02ddc1a49|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/native_shell_session.go|M +10/−10|OpenNativeShellSession|改 561728142 ≈ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/native_shell_session_stub.go|M +4/−4|OpenNativeShellSession|同 ce1e4a5f7 ≈ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/neighbor.go|M +0/−5||同 ce1e4a5f7 ≈ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/neighbor_darwin.go|M +6/−6|SubscribeNeighborTable,loop,ReadBootpdLeases|同 ce1e4a5f7 ≈ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/neighbor_linux.go|M +3/−3|SubscribeNeighborTable,loop|同 ce1e4a5f7 ≈ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/neighbor_unix.go|M +4/−21|tableToIterator,tableToEntries,HasNext,Next|同 ce1e4a5f7 ≈ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/networkquality.go|M +2/−2|Start|同 ce1e4a5f7 ≈ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/panic.go|D +0/−12|wrapString|离 ce1e4a5f7 ≈ce1e4a5f7|MEM-07 experimental/libbox/command_server.go|
|1797 a9ed5b201|experimental/libbox/platform.go|M +19/−68|SetGroups,Groups,SetProcessPaths,ProcessPaths,SetAndroidPackageNames…|改 071056b98|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/platform_retain_lx.go|M +5/−28|detach,platformTunOptionsLx,detachExchangeContextLx|改 bd250e3de|MEM-07 experimental/libbox/command_server.go|
|1797 a9ed5b201|experimental/libbox/profile_import.go|M +50/−70|Encode,EncodeErrorMessage,DecodeErrorMessage,Append,EncodeProfiles…|同 ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/remote_profile.go|M +4/−4|ParseRemoteProfileImportLink|同 c331b7e37 ≈c331b7e37|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/ruleset_inspect_lx.go|M +4/−5|InspectRuleSet|同 |MEM-07 experimental/libbox/command_server.go|
|1797 a9ed5b201|experimental/libbox/service.go|M +21/−31|OpenInterface,UsePlatformNetworkInterfaces,NetworkInterfaces,UsePlatformWIFIMonitor,FindConnectionOwner…|改 bd250e3de|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/setup.go|M +10/−6|applySetupOptions,ReloadSetupOptions,applyOOMOptions,Setup|改 ab0e167c1|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/signal_handler_darwin.go|M +1/−1|forceGoSIGTRAPHandler|同 ce1e4a5f7 ≈ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/stun.go|M +2/−2|Start|同 ce1e4a5f7 ≈ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/tun.go|M +72/−150|Address,Prefix,Mask,String,mapRoutePrefix…|同 ce1e4a5f7|MEM-07 同路径|
|1797 a9ed5b201|experimental/libbox/update_windows.go|A +39/−0|InstallUpdate|同 02ddc1a49 ≈02ddc1a49|MEM-07 同路径|
|1797 a9ed5b201|experimental/locale/locale.go|M +47/−39|FromContext,selectLocale,Set,match,VPNStateText…|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_ar.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_bg.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_bn.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_ca.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_cs.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_da.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_de.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_el.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_es.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_es_419.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_fa.go|M +24/−23|init|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_fi.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_fr.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_fr_CA.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_gu.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_he.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_hi.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_hr.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_hu.go|A +27/−0|A,s,a|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_id.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_it.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_ja.go|A +27/−0||改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_kk.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_kn.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_ko.go|A +27/−0|s은,s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_lt.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_ml.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_mr.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_ms.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_nb.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_nl.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_or.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_pa.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_pl.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_pt_BR.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_pt_PT.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_ro.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_ru.go|M +24/−23|init|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_sk.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_sl.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_sv.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_ta.go|A +27/−0||改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_te.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_th.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_tr.go|A +27/−0|konumuna|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_uk.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_ur.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_vi.go|A +27/−0|s|改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_zh_CN.go|D +0/−28|init|离 bd08b6903 ≈bd08b6903|未定位|
|1797 a9ed5b201|experimental/locale/locale_zh_HK.go|A +27/−0||改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_zh_Hans.go|A +29/−0||改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_zh_Hant.go|A +27/−0||改 bd08b6903|同路径|
|1797 a9ed5b201|experimental/locale/locale_zh_TW.go|D +0/−26|init|离 bd08b6903 ≈bd08b6903|未定位|
|1797 a9ed5b201|include/ccm.go|D +0/−12|registerCCMService|离  ≈3adaf962a|同路径|
|1797 a9ed5b201|include/ccm_stub.go|D +0/−20|registerCCMService|离  ≈3adaf962a|同路径|
|1797 a9ed5b201|include/ccm_stub_darwin.go|D +0/−20|registerCCMService|离  ≈3adaf962a|同路径|
|1797 a9ed5b201|include/ocm.go|D +0/−12|registerOCMService|离  ≈3adaf962a|同路径|
|1797 a9ed5b201|include/ocm_stub.go|D +0/−20|registerOCMService|离  ≈3adaf962a|同路径|
|1797 a9ed5b201|include/registry.go|M +12/−2|EndpointRegistry,DNSTransportRegistry,ServiceRegistry,registerStubForRemovedOutbounds,registerStubForRemovedServices|改 0dc59c075|同路径|
|1797 a9ed5b201|include/sstp.go|A +17/−0|registerSSTPEndpoints,registerSSTPDNSTransport|同 702e76541 ≈702e76541|同路径|
|1797 a9ed5b201|include/sstp_stub.go|A +30/−0|registerSSTPEndpoints,registerSSTPDNSTransport|同 702e76541 ≈702e76541|同路径|
|1797 a9ed5b201|option/ccm.go|D +0/−20||离  ≈3adaf962a|同路径|
|1797 a9ed5b201|option/dns.go|M +2/−2||同 f2784a440 ≈f2784a440|同路径|
|1797 a9ed5b201|option/http.go|M +37/−31|MarshalJSON,UnmarshalJSONContext,unmarshalHTTPVersionOptions,unmarshalVersionOptions,httpVersionsVariant…|同 736f6d227|同路径|
|1797 a9ed5b201|option/ikev2.go|M +1/−2||改 a236f2c5b ≈1d88c4072|同路径|
|1797 a9ed5b201|option/inbound.go|M +1/−1|UnmarshalJSONContext|同 f2784a440 ≈f2784a440|同路径|
|1797 a9ed5b201|option/masque.go|M +4/−6|ResolvedVersion,UnmarshalJSONContext|改 f8ca49cb7|ARCH-03/FIX-07 同路径|
|1797 a9ed5b201|option/naive.go|M +12/−9||同 e2e2a245b ≈e2e2a245b|同路径|
|1797 a9ed5b201|option/ocm.go|D +0/−20||离  ≈3adaf962a|同路径|
|1797 a9ed5b201|option/openvpn.go|M +1/−2||同 1cf53eb4b ≈1d88c4072|同路径|
|1797 a9ed5b201|option/outbound.go|M +42/−2|MarshalText,UnmarshalText,DescribeSchema|改 1800cc11a ≈1800cc11a|同路径|
|1797 a9ed5b201|option/rule.go|M +2/−1||改 66019b502|同路径|
|1797 a9ed5b201|option/rule_action.go|M +29/−8|UnmarshalJSONContext|改 f5bd99fde|同路径|
|1797 a9ed5b201|option/rule_dns.go|M +2/−1||同 66019b502|同路径|
|1797 a9ed5b201|option/rule_nested.go|M +2/−2|inspectRouteRuleAction|同 28b84435e ≈7382be7ba|同路径|
|1797 a9ed5b201|option/service.go|M +8/−1|UnmarshalJSONContext,DescribeSchema|同  ≈3adaf962a|同路径|
|1797 a9ed5b201|option/simple.go|M +3/−4|UnmarshalJSONContext|同 736f6d227 ≈ccff3057e|同路径|
|1797 a9ed5b201|option/sstp.go|A +67/−0|import|改 702e76541 ≈702e76541|同路径|
|1797 a9ed5b201|option/tls.go|M +77/−4|ReplaceInboundTLSOptions,UnmarshalJSONContext,DescribeSchema,mergeRecordFragment|同 1cf53eb4b|同路径|
|1797 a9ed5b201|option/tls_lx.go|M +34/−8|RecordFragmentEnabled,FragmentChosenLx,RecordFragmentChosenLx,MarshalJSON|改 11bc6e901|未定位|
|1797 a9ed5b201|option/vpn.go|A +56/−0|BuildVPNAddressPools|同 1d88c4072 ≈1d88c4072|同路径|
|1797 a9ed5b201|protocol/anytls/inbound.go|M +1/−0|NewConnectionEx|同 0797627d7 ≈3adaf962a|同路径|
|1797 a9ed5b201|protocol/bridge/backend_darwin.go|M +5/−3|Start,start|同 79039a22f ≈98228c11a|同路径|
|1797 a9ed5b201|protocol/cloudflare/inbound.go|M +1/−1||改 f5bd99fde ≈f5bd99fde|同路径|
|1797 a9ed5b201|protocol/http/inbound.go|M +4/−2|NewInbound,newUserConnection,streamUserPacketConnection|同 736f6d227|FIX-06 同路径|
|1797 a9ed5b201|protocol/http/outbound.go|M +10/−8|NewOutbound|同 736f6d227 ≈ccff3057e|FIX-06 同路径|
|1797 a9ed5b201|protocol/hysteria2/realm.go|M +1/−1|NewRealmService|同 736f6d227 ≈0fef74b06|同路径|
|1797 a9ed5b201|protocol/ikev2/client.go|M +5/−4|handleTunnelConfiguration,DetachReturn,writePacketBuffers|改 ed61bae68|同路径|
|1797 a9ed5b201|protocol/ikev2/endpoint.go|M +14/−11|newConnection,newPacketConnection,newDNSPacket,judgeFlow|同 a236f2c5b ≈1d88c4072|同路径|
|1797 a9ed5b201|protocol/ikev2/server.go|M +27/−23|buildServerOptions,DetachReturn,writePacketBuffersByDestination|改 a236f2c5b ≈1d88c4072|同路径|
|1797 a9ed5b201|protocol/ikev2/status.go|M +12/−26|IKEv2Status,VPNStatus|同 a236f2c5b ≈35336d802|同路径|
|1797 a9ed5b201|protocol/masque/client.go|M +13/−12|NewClientEndpoint,DetachReturn,writePacketBuffers|改 f2751f14e|ARCH-03/FIX-07 同路径|
|1797 a9ed5b201|protocol/masque/endpoint.go|M +14/−11|newDeviceOptions,newConnection,newPacketConnection,newDNSPacket,judgeFlow|同 93ac25d89 ≈1d88c4072|ARCH-03/FIX-07 同路径|
|1797 a9ed5b201|protocol/masque/legacy_options_lx.go|M +16/−9|resolveLegacyOptions,warnUnsupportedTLSOptions|离 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|1797 a9ed5b201|protocol/masque/server.go|M +24/−17|NewServerEndpoint,DetachReturn,writePacketBuffers|改 93ac25d89 ≈1d88c4072|ARCH-03/FIX-07 同路径|
|1797 a9ed5b201|protocol/mixed/inbound.go|M +2/−2|newUserConnection,streamUserPacketConnection|同 736f6d227 ≈3adaf962a|同路径|
|1797 a9ed5b201|protocol/naive/inbound.go|M +6/−2|Start|改 736f6d227|同路径|
|1797 a9ed5b201|protocol/naive/outbound.go|M +28/−19|NewOutbound|同 7382be7ba|同路径|
|1797 a9ed5b201|protocol/openconnect/client.go|M +3/−13|handleTunnelConfiguration|改 ed61bae68 ≈35336d802|同路径|
|1797 a9ed5b201|protocol/openconnect/status.go|M +33/−42|OpenConnectStatus,VPNStatus,StatusUpdated,CompleteAuthChallenge,authChallengeError|同 35336d802 ≈35336d802|同路径|
|1797 a9ed5b201|protocol/openvpn/client.go|M +5/−5|DetachReturn,writePacketBuffers|改 ed61bae68|同路径|
|1797 a9ed5b201|protocol/openvpn/endpoint.go|M +15/−13|newConnection,newPacketConnection,newDNSPacket,loopbackAddressFor,judgeFlow…|同 3c5858f69|同路径|
|1797 a9ed5b201|protocol/openvpn/server.go|M +12/−7|buildServerTLSOptions,applyServerPushOptions,DetachReturn,writeRouteMisses|改 f5bd99fde|同路径|
|1797 a9ed5b201|protocol/openvpn/status.go|M +64/−38|OpenVPNStatus,VPNStatus,authForm,StatusUpdated,CompleteChallenge…|同 35336d802 ≈35336d802|同路径|
|1797 a9ed5b201|protocol/shadowsocks/inbound.go|M +2/−1|Start,NewPacket|同 6af46f778 ≈3adaf962a|同路径|
|1797 a9ed5b201|protocol/shadowsocks/inbound_multi.go|M +2/−1|UpdateUsers,NewPacket|同  ≈3adaf962a|同路径|
|1797 a9ed5b201|protocol/shadowsocks/inbound_relay.go|M +2/−1|Start,NewPacket|同  ≈3adaf962a|同路径|
|1797 a9ed5b201|protocol/shadowtls/inbound.go|M +1/−0|NewConnectionEx|改 38cab3be5 ≈3adaf962a|同路径|
|1797 a9ed5b201|protocol/socks/inbound.go|M +2/−2|newUserConnection,streamUserPacketConnection|同  ≈3adaf962a|同路径|
|1797 a9ed5b201|protocol/socks/outbound.go|M +5/−1|RegisterOutbound,NewOutbound,IPOnly|改 87992e40f ≈b990a4df0|同路径|
|1797 a9ed5b201|protocol/sstp/client.go|A +304/−0|NewClientEndpoint,Start,configureTunnel,InterfaceUpdated,OnDemand…|改 ed61bae68 ≈702e76541|同路径|
|1797 a9ed5b201|protocol/sstp/dns_transport.go|A +234/−0|RegisterDNSTransport,NewDNSTransport,Start,References,Reset…|同 702e76541 ≈702e76541|同路径|
|1797 a9ed5b201|protocol/sstp/endpoint.go|A +295/−0|RegisterEndpoint,newEndpointBase,initializeDevice,startReading,PortAddresses…|改 702e76541 ≈702e76541|同路径|
|1797 a9ed5b201|protocol/sstp/server.go|A +167/−0|NewServerEndpoint,Start,inboundContext,outboundDialer,PreMatchFlow…|同 702e76541 ≈702e76541|同路径|
|1797 a9ed5b201|protocol/sstp/status.go|A +36/−0|VPNStatus,StatusUpdated|同 702e76541 ≈702e76541|同路径|
|1797 a9ed5b201|protocol/sstp/tls.go|A +65/−0|clientEAPTLS,serverClientCAs|同 702e76541 ≈702e76541|同路径|
|1797 a9ed5b201|protocol/tailscale/endpoint.go|M +9/−7|NewEndpoint,start,NewPacketConnectionEx|改 3c376d02f|FIX-08 同路径|
|1797 a9ed5b201|protocol/tailscale/tailcat_inbound.go|M +2/−0|NewPacketConnectionEx|改 0dc59c075|FIX-08 同路径|
|1797 a9ed5b201|protocol/tailscale/tailcat_outbound.go|M +5/−1|InterfaceUpdated,IPOnly|改 0dc59c075 ≈b990a4df0|FIX-08 同路径|
|1797 a9ed5b201|protocol/tun/inbound.go|M +8/−2|NewInbound,Start|同 071056b98|ARCH-02 同路径|
|1797 a9ed5b201|protocol/vless/outbound.go|M +5/−0|RegisterOutbound,NewOutbound,IPOnly|改 3848dcb57 ≈b990a4df0|同路径|
|1797 a9ed5b201|protocol/vmess/outbound.go|M +5/−0|RegisterOutbound,Start,IPOnly|同 b990a4df0 ≈b990a4df0|同路径|
|1797 a9ed5b201|route/conn.go|M +12/−4|NewConnection|改 f5bd99fde ≈7382be7ba|MEM-05 同路径|
|1797 a9ed5b201|route/fast_fail_lx.go|M +5/−1|fastFailRouteLx|改 01d5cfa9d|JJB-ARCH-03 route/route.go|
|1797 a9ed5b201|route/group_resolve_lx.go|M +2/−2|resolveOutboundLx|同 |JJB-ARCH-03 route/route.go|
|1797 a9ed5b201|route/network.go|M +12/−0|Start,InterfaceFinder,SourceAddresses|同 ab0e167c1|JJB-ARCH-03 同路径|
|1797 a9ed5b201|route/network_environment.go|M +10/−6|NetworkEnvironment,GatewayMACAddresses,updateNetworkEnvironment|同 af6578382 ≈af6578382|JJB-ARCH-03 同路径|
|1797 a9ed5b201|route/network_environment_darwin.go|M +5/−0|systemNeighborHardwareAddresses|同 af6578382 ≈af6578382|JJB-ARCH-03 同路径|
|1797 a9ed5b201|route/network_environment_macos.go|A +51/−0|systemGatewayMACAddress|同 af6578382 ≈af6578382|JJB-ARCH-03 同路径|
|1797 a9ed5b201|route/network_environment_macos_stub.go|A +12/−0|systemGatewayMACAddress|同 af6578382 ≈af6578382|JJB-ARCH-03 同路径|
|1797 a9ed5b201|route/route.go|M +30/−19|routeConnection,resolveOutbound,outboundRequiresIP,routePacketConnection,PreMatch…|改 cb803d007|JJB-ARCH-03 同路径|
|1797 a9ed5b201|route/rule/rule_action.go|M +13/−13|newRuleActionRouteOptions,NewRuleAction,Descriptions,build,String|改 7382be7ba|JJB-ARCH-03 同路径|
|1797 a9ed5b201|route/rule/rule_default.go|M +5/−0|NewDefaultRule|改 012bf35a2 ≈af6578382|JJB-ARCH-03 同路径|
|1797 a9ed5b201|route/rule/rule_dns.go|M +5/−0|NewDefaultDNSRule|同 012bf35a2 ≈af6578382|JJB-ARCH-03 同路径|
|1797 a9ed5b201|route/rule/rule_item_gateway_mac_address.go|A +37/−0|NewGatewayMACAddressItem,Match,String|同 af6578382 ≈af6578382|JJB-ARCH-03 同路径|
|1797 a9ed5b201|route/rule/rule_item_source_mac_address.go|M +9/−6|newMACAddressMap|同 af6578382 ≈af6578382|JJB-ARCH-03 同路径|
|1797 a9ed5b201|service/api/server.go|M +1/−1|Start|改 fad3f6651 ≈0fef74b06|同路径|
|1797 a9ed5b201|〔略〕|D +0/−141|〔略〕|离  ≈3adaf962a|同路径|
|1797 a9ed5b201|〔略〕|D +0/−117|〔略〕|离  ≈3adaf962a|同路径|
|1797 a9ed5b201|〔略〕|D +0/−27|〔略〕|离  ≈3adaf962a|同路径|
|1797 a9ed5b201|service/ccm/service.go|D +0/−599|RegisterService,writeJSONError,isHopByHopHeader,parseInt64Header,extractWeeklyCycleHint…|离 |同路径|
|1797 a9ed5b201|service/ccm/service_usage.go|D +0/−709|getPricing,calculateCost,roundCost,normalizeCombinations,addUsageToCombinations…|离  ≈3adaf962a|同路径|
|1797 a9ed5b201|service/ccm/service_user.go|D +0/−29|UpdateUsers,Authenticate|离  ≈3adaf962a|同路径|
|1797 a9ed5b201|service/derp/service.go|M +1/−1|Start|改 ea1d4fbac ≈0fef74b06|同路径|
|1797 a9ed5b201|〔略〕|D +0/−175|〔略〕|离  ≈3adaf962a|同路径|
|1797 a9ed5b201|〔略〕|D +0/−27|〔略〕|离  ≈3adaf962a|同路径|
|1797 a9ed5b201|〔略〕|D +0/−27|〔略〕|离  ≈3adaf962a|同路径|
|1797 a9ed5b201|service/ocm/service.go|D +0/−712|RegisterService,writeJSONError,isHopByHopHeader,normalizeRateLimitIdentifier,parseInt64Header…|离 |同路径|
|1797 a9ed5b201|service/ocm/service_usage.go|D +0/−1202|UnmarshalJSON,modelFamiliesForTier,findPricingInFamilies,hasPremiumPricingInFamilies,normalizeServiceTier…|离  ≈3adaf962a|同路径|
|1797 a9ed5b201|service/ocm/service_user.go|D +0/−29|UpdateUsers,Authenticate|离  ≈3adaf962a|同路径|
|1797 a9ed5b201|service/ocm/service_websocket.go|D +0/−285|Close,buildUpstreamWebSocketURL,isForwardableResponseHeader,isForwardableWebSocketRequestHeader,handleWebSocket…|离  ≈3adaf962a|同路径|
|1797 a9ed5b201|service/oomkiller/recorder.go|M +28/−0|Close,Relocate|同 ab0e167c1 ≈14d9325d5|同路径|
|1797 a9ed5b201|service/usbip/server.go|M +1/−1|RemoveDevice,SubscribeDevices|同 3d7d70e76 ≈3d7d70e76|同路径|
|1797 a9ed5b201|transport/device/device.go|M +2/−0|IsLocalAddress|改 93ac25d89 ≈98228c11a|同路径|
|1797 a9ed5b201|transport/device/stack.go|M +12/−1|newStackDevice,Start,IsLocalAddress|改 93ac25d89 ≈98228c11a|同路径|
|1797 a9ed5b201|transport/device/system.go|M +77/−54|newSystemDevice,startLocked,buildTunOptions,UpdateConfiguration,stopLocked…|改 93ac25d89|同路径|
|1797 a9ed5b201|transport/device/system_stack.go|M +18/−12|SetPacketWriter,UpdateConfiguration,IsLocalAddress,PathMTU|改 93ac25d89|同路径|
|1797 a9ed5b201|transport/device/tun.go|A +35/−0|OpenTun|同 98228c11a|同路径|
|1797 a9ed5b201|transport/http/client.go|M +30/−40|NewClientWithTLS,NewClient,DialContext,proxyStatusError,statusError|改 54991f3af|FIX-06 同路径|
|1797 a9ed5b201|transport/http/client_h2.go|M +49/−53|initHTTP2,dialHTTP2,connectHTTP2,roundTripHTTP2,openHTTP2…|改 55a24ee72|FIX-06 同路径|
|1797 a9ed5b201|transport/http/client_h3.go|M +88/−47|init,newHTTP3Client,acquire,dialConn,retire…|改 da66c1586|FIX-06 同路径|
|1797 a9ed5b201|transport/http/extended_connect_legacy.go|M +0/−2||同 fdbdb5cad ≈b70597736|FIX-06 同路径|
|1797 a9ed5b201|transport/http/extended_connect_wrap_badlinkname.go|M +0/−2||同 fdbdb5cad ≈b70597736|FIX-06 transport/http/client.go|
|1797 a9ed5b201|transport/http/extended_connect_wrap_stub.go|D +0/−5||离 fdbdb5cad ≈b70597736|FIX-06 transport/http/client.go|
|1797 a9ed5b201|transport/http/server_h2.go|M +7/−17|serveHTTP2,serveConnect|改 736f6d227 ≈8abf32a1c|FIX-06 同路径|
|1797 a9ed5b201|transport/http/server_h2_scheme.go|D +0/−113|encodeProxyScheme,newHTTP2ProxyConn,Read,takeHTTP2Scheme|离 64643f6e3 ≈8abf32a1c|FIX-06 同路径|
|1797 a9ed5b201|transport/http/tunnel_client.go|M +24/−40|openTunnel,openTunnelHTTP1,openTunnelHTTP2|改 54991f3af ≈b70597736|FIX-06 同路径|
|1797 a9ed5b201|transport/http2client/client.go|M +114/−168|NewClient,NewDialFunc,NewTunnelClient,Acquire,Open…|改 55a24ee72|同路径|
|1797 a9ed5b201|transport/http2client/client_conn.go|A +213/−0|newClientConn,isClosed,waitSettings,state,openStream…|同 b70597736|未定位|
|1797 a9ed5b201|transport/http2client/client_conn_legacy.go|D +0/−37|newTunnelTransport,Reserve|离 35232d2e1 ≈b70597736|同路径|
|1797 a9ed5b201|transport/http2client/client_conn_wrap.go|D +0/−33|newTunnelTransport,transportFromH1Transport,transportHTTP2NewClientConn|离 35232d2e1 ≈b70597736|同路径|
|1797 a9ed5b201|transport/http2client/conn.go|M +199/−74|setup,WaitResponse,responseTimeout,Read,finishResponse…|改 35232d2e1 ≈b70597736|同路径|
|1797 a9ed5b201|transport/http2client/headers.go|A +121/−0|Error,NewHeader,writeHeaders,receiveHeaders|同 b70597736 ≈b70597736|未定位|
|1797 a9ed5b201|transport/http2client/read.go|A +251/−0|readLoop,receive,receiveData,applySetting,enqueue…|改 b70597736 ≈b70597736|未定位|
|1797 a9ed5b201|transport/http2client/write.go|A +146/−0|queueControl,hasWritableStream,writeLoop,queueAck,finishWrite…|同 b70597736 ≈b70597736|未定位|
|1797 a9ed5b201|transport/masque/pool.go|M +66/−23|newAddressPool,usable,allocate|同 93ac25d89 ≈1d88c4072|ARCH-03/FIX-07 同路径|
|1797 a9ed5b201|transport/masque/server.go|M +47/−17|NewServer,NewTunnelRequest,lookup,Contains,AuthenticatedUsername…|改 93ac25d89|ARCH-03/FIX-07 同路径|
|1797 a9ed5b201|transport/v2raygrpclite/client.go|M +16/−28|NewClient|改 35232d2e1|同路径|
|1797 a9ed5b201|transport/v2raygrpclite/conn.go|M +21/−75|newGunConn,read,Write,WriteBuffer,FrontHeadroom…|同 35232d2e1 ≈b70597736|同路径|
|1797 a9ed5b201|transport/v2raygrpclite/server.go|M +5/−2|NewServer,ServeHTTP|改 736f6d227|同路径|
|1797 a9ed5b201|transport/v2rayhttp/client.go|M +75/−102|NewClient,DialContext,dialHTTP,dialHTTP2,MultiplexEnabled…|改 736f6d227 ≈b70597736|同路径|
|1797 a9ed5b201|transport/v2rayhttp/server.go|M +1/−1|NewServer|改 736f6d227 ≈0fef74b06|同路径|
|1797 a9ed5b201|transport/wireguard/device_system.go|M +4/−5|Start|离 ea1d4fbac ≈76b2bf1af|ARCH-01/FIX-01 同路径|
|1797 a9ed5b201|transport/wireguard/endpoint.go|M +30/−25|Initialize,Rebuild,Start,SetIdle,resume…|离 f5bd99fde|ARCH-01/FIX-01 同路径|
|1797 a9ed5b201|transport/wireguard/endpoint_lazy_lx.go|M +1/−1|initializeLazy|离 81eb81139|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1797 a9ed5b201|transport/wireguard/endpoint_suspended_lx.go|M +1/−1|Load|离 81eb81139|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|1798 61884abf1|transport/v2rayxhttp/client.go|M +3/−4|NewClient|改 4b803aebf ≈d45fb576b|FIX-02 同路径|
|1798 61884abf1|transport/v2rayxhttp/headers.go|M +26/−1|chromeHeaders,configuredHeaders,applyDefaultHeaders|同 4b803aebf ≈d45fb576b|FIX-02 transport/v2rayxhttp/conn.go|
|1799 4b803aebf|transport/v2rayxhttp/client.go|M +3/−4|NewClient|改 d45fb576b ≈d45fb576b|FIX-02 同路径|
|1799 4b803aebf|transport/v2rayxhttp/headers.go|M +26/−1|chromeHeaders,configuredHeaders,applyDefaultHeaders|同 d45fb576b ≈d45fb576b|FIX-02 transport/v2rayxhttp/conn.go|
|1800 3c376d02f|protocol/tailscale/endpoint.go|M +0/−3|NewEndpoint,NewConnectionEx|改 f5bd99fde|FIX-08 同路径|
|1800 3c376d02f|protocol/tailscale/inbound_udp_timeout_lx.go|D +0/−46|udpTimeoutLx,withUDPTimeoutLx|离 |FIX-08 protocol/tailscale/endpoint.go|
|1802 f3b1e328b|adapter/outbound/sniff_guard_lx.go|M +24/−0|IPOnly,newSniffGuardOutbound|同 |未定位|
|1803 d45fb576b|transport/v2rayxhttp/client.go|M +3/−4|NewClient|改 3a27e4f12 ≈4b803aebf|FIX-02 同路径|
|1803 d45fb576b|transport/v2rayxhttp/headers.go|M +26/−1|chromeHeaders,configuredHeaders,applyDefaultHeaders|同  ≈4b803aebf|FIX-02 transport/v2rayxhttp/conn.go|
|1806 55b356c89|protocol/masque/fast_fail_lx.go|A +42/−0|FastFailAddressesLx,fastFailAddressesLx|改 917673437|ARCH-03/FIX-07 transport/masque/client.go|
|1806 55b356c89|transport/masque/client_lx.go|M +8/−0|openTunnelLx,StaticAddressesLx|改 def726d1e ≈def726d1e|ARCH-03/FIX-07 transport/masque/client.go|
|1809 917673437|protocol/masque/fast_fail_lx.go|M +6/−1|FastFailAddressesLx|改 def726d1e|ARCH-03/FIX-07 transport/masque/client.go|
|1811 def726d1e|protocol/masque/fast_fail_lx.go|A +47/−0|FastFailAddressesLx,fastFailAddressesLx|改 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|1811 def726d1e|transport/masque/client_lx.go|M +8/−0|openTunnelLx,StaticAddressesLx|改 272dff826 ≈55b356c89|ARCH-03/FIX-07 transport/masque/client.go|
|1817 cb803d007|box.go|M +2/−0|New|改 58286100c ≈58286100c|JJB-ARCH-00 同路径|
|1817 cb803d007|cmd/sing-box/cmd_api_connection_refused_lx.go|A +62/−0|init|改 365fea571|未定位|
|1817 cb803d007|common/refusal/store.go|A +229/−0|keyOf,NewStore,Record,isLocal,Changes|同 58286100c ≈58286100c|未定位|
|1817 cb803d007|daemon/started_service.pb.go|M +467/−152|GetJson,Reset,String,ProtoMessage,ProtoReflect…|改 365fea571|MEM-07 同路径|
|1817 cb803d007|daemon/started_service_command_lx_stub.go|M +4/−0|SubscribeDNSQueries,SubscribeRefused|改 365fea571|MEM-07 daemon/started_service.go|
|1817 cb803d007|daemon/started_service_grpc.pb.go|M +46/−0|ClearDNSCache,SubscribeRefused,_StartedService_ClearDNSCache_Handler,_StartedService_SubscribeRefused_Handler|改 365fea571|MEM-07 同路径|
|1817 cb803d007|daemon/started_service_refused_lx.go|A +107/−0|SubscribeRefused,refusedUpdate,refusedEntryToProto|改 365fea571|MEM-07 daemon/started_service.go|
|1817 cb803d007|dns/refusal_lx.go|A +50/−0|recordRefusalLx|同 58286100c ≈58286100c|JJB-ARCH-05 dns/router.go|
|1817 cb803d007|dns/router.go|M +3/−0|matchDNS,walkDNSRules,sweepArmedDNSRules|改 58286100c ≈58286100c|JJB-ARCH-05 同路径|
|1817 cb803d007|dns/rule_hits_stub_lx.go|M +2/−0|ruleMatched,recordRefusalLx|同 58286100c ≈58286100c|JJB-ARCH-05 dns/router.go|
|1817 cb803d007|experimental/libbox/command.go|M +3/−0||改 365fea571|MEM-07 同路径|
|1817 cb803d007|experimental/libbox/command_client.go|M +5/−0|dispatchCommands|改 365fea571|MEM-07 同路径|
|1817 cb803d007|experimental/libbox/command_refused_lx.go|A +131/−0|Entries,Removed,SetRefusedHandler,handleRefusedStream,refusedUpdateFromGRPC|改 365fea571|MEM-07 experimental/libbox/command_server.go|
|1817 cb803d007|route/refusal_lx.go|A +76/−0|ruleMatchedLx,preMatchRefusedLx,recordRefusalLx|改 58286100c ≈58286100c|JJB-ARCH-03 route/route.go|
|1817 cb803d007|route/route.go|M +1/−1|ruleMatchedLx|改 58286100c ≈58286100c|JJB-ARCH-03 同路径|
|1817 cb803d007|route/rule_hits_lx.go|M +2/−0|countPreMatchHit|改 58286100c ≈58286100c|JJB-ARCH-03 route/route.go|
|1817 cb803d007|route/rule_hits_stub_lx.go|M +2/−0|initRuleHits,ruleMatchedLx|改 01a66594d|JJB-ARCH-03 route/route.go|
|1818 365fea571|cmd/sing-box/cmd_api_connection_refused_lx.go|M +19/−11|SubscribeConnections,GetRefusedIncluded,New,GetEvents,GetConnection…|同 58286100c|未定位|
|1818 365fea571|daemon/started_service.go|M +6/−2|SubscribeConnections|改 58286100c ≈58286100c|MEM-07 同路径|
|1818 365fea571|daemon/started_service.pb.go|M +326/−510|GetCurrentMode,GetInterval,GetIncludeRefused,GetClosedAt,GetReset_…|改 58286100c|MEM-07 同路径|
|1818 365fea571|daemon/started_service_command_lx_stub.go|M +11/−4|SubscribeDNSQueries,SubscribeRefused,GetURLViaOutbound,newRefusedEventsLx,included…|同 58286100c|MEM-07 daemon/started_service.go|
|1818 365fea571|daemon/started_service_grpc.pb.go|M +0/−46|ClearDNSCache,SubscribeRefused,_StartedService_ClearDNSCache_Handler,_StartedService_SubscribeRefused_Handler|改 3229038f6|MEM-07 同路径|
|1818 365fea571|daemon/started_service_refused_lx.go|M +56/−59|SubscribeRefused,newRefusedEventsLx,refusedUpdate,included,next…|同 58286100c|MEM-07 daemon/started_service.go|
|1818 365fea571|experimental/libbox/command.go|M +0/−3||同 |MEM-07 同路径|
|1818 365fea571|experimental/libbox/command_client.go|M +3/−6|dispatchCommands,handleConnectionsStream|改 58286100c|MEM-07 同路径|
|1818 365fea571|experimental/libbox/command_refused_lx.go|M +36/−123|Entries,Removed,SetRefusedHandler,handleRefusedStream,connectionRefusalFromGRPC…|改 58286100c|MEM-07 experimental/libbox/command_server.go|
|1818 365fea571|experimental/libbox/command_types.go|M +26/−5|ApplyEvents,filterState,connectionFromGRPC,connectionEventsFromGRPC|改 58286100c|MEM-07 同路径|
|1820 01a66594d|adapter/host.go|M +7/−1|JudgeHostFlow|同 58286100c ≈58286100c|同路径|
|1820 01a66594d|adapter/host_ingress_lx.go|A +65/−0|judgeHostIngressLx|同 58286100c ≈58286100c|未定位|
|1820 01a66594d|route/host_ingress_lx.go|A +257/−0|JudgeHostIngressLx,hostIngressAcceptLx,hostIngressRejectLx,hostIngressDeliverLx,hostIngressTargetLx…|同 58286100c ≈58286100c|JJB-ARCH-03 route/route.go|
|1820 01a66594d|route/rule/rule_unknown_lx.go|A +178/−0|matchOfLx,invertLx,MatchBlindLx,matchBlindLx,matchInnerBlindLx…|改 58286100c|JJB-ARCH-03 route/route.go|
|1820 01a66594d|route/rule_hits_stub_lx.go|M +2/−0|countPreMatchHit,recordRefusalLx|同 58286100c|JJB-ARCH-03 route/route.go|
|1825 58286100c|adapter/host.go|M +7/−1|JudgeHostFlow|同 3c5858f69 ≈01a66594d|同路径|
|1825 58286100c|adapter/host_ingress_lx.go|A +65/−0|judgeHostIngressLx|同  ≈01a66594d|未定位|
|1825 58286100c|box.go|M +2/−0|New|改 4f4244285 ≈cb803d007|JJB-ARCH-00 同路径|
|1825 58286100c|cmd/sing-box/cmd_api_connection_refused_lx.go|A +70/−0|init|同 |未定位|
|1825 58286100c|common/refusal/store.go|A +229/−0|keyOf,NewStore,Record,isLocal,Changes|同  ≈cb803d007|未定位|
|1825 58286100c|daemon/started_service.go|M +6/−2|SubscribeConnections|改 f5bd99fde ≈365fea571|MEM-07 同路径|
|1825 58286100c|daemon/started_service.pb.go|M +396/−265|GetCurrentMode,GetInterval,GetIncludeRefused,GetClosedAt,GetReset_…|改 3229038f6|MEM-07 同路径|
|1825 58286100c|daemon/started_service_command_lx_stub.go|M +11/−0|GetURLViaOutbound,newRefusedEventsLx,included,next|同 |MEM-07 daemon/started_service.go|
|1825 58286100c|daemon/started_service_refused_lx.go|A +104/−0|newRefusedEventsLx,included,next,refusedID,refusedToProto|同 |MEM-07 daemon/started_service.go|
|1825 58286100c|dns/refusal_lx.go|A +50/−0|recordRefusalLx|同  ≈cb803d007|JJB-ARCH-05 dns/router.go|
|1825 58286100c|dns/router.go|M +3/−0|matchDNS,walkDNSRules,sweepArmedDNSRules|改 5a7162f03 ≈cb803d007|JJB-ARCH-05 同路径|
|1825 58286100c|dns/rule_hits_stub_lx.go|M +2/−0|ruleMatched,recordRefusalLx|同  ≈cb803d007|JJB-ARCH-05 dns/router.go|
|1825 58286100c|experimental/libbox/command_client.go|M +3/−1|handleConnectionsStream|改 3229038f6|MEM-07 同路径|
|1825 58286100c|experimental/libbox/command_connections.go|M +14/−1|ApplyEvents,Query|改 773d96778|MEM-07 同路径|
|1825 58286100c|experimental/libbox/command_refused_lx.go|A +44/−0|connectionRefusalFromGRPC,RefusedIncluded|同 |MEM-07 experimental/libbox/command_server.go|
|1825 58286100c|experimental/libbox/command_types.go|M +4/−0|connectionFromGRPC|同 ce1e4a5f7|MEM-07 同路径|
|1825 58286100c|route/host_ingress_lx.go|A +257/−0|JudgeHostIngressLx,hostIngressAcceptLx,hostIngressRejectLx,hostIngressDeliverLx,hostIngressTargetLx…|同  ≈01a66594d|JJB-ARCH-03 route/route.go|
|1825 58286100c|route/refusal_lx.go|A +76/−0|ruleMatchedLx,preMatchRefusedLx,recordRefusalLx|改 4c49b0ad0 ≈cb803d007|JJB-ARCH-03 route/route.go|
|1825 58286100c|route/route.go|M +1/−1|ruleMatchedLx|改 e8de54f0a ≈cb803d007|JJB-ARCH-03 同路径|
|1825 58286100c|route/rule/rule_unknown_lx.go|A +178/−0|matchOfLx,invertLx,MatchBlindLx,matchBlindLx,matchInnerBlindLx…|同 |JJB-ARCH-03 route/route.go|
|1825 58286100c|route/rule_hits_lx.go|M +2/−0|countPreMatchHit|改 90ced2d38 ≈cb803d007|JJB-ARCH-03 route/route.go|
|1825 58286100c|route/rule_hits_stub_lx.go|M +4/−0|initRuleHits,ruleMatchedLx,recordRefusalLx|同 |JJB-ARCH-03 route/route.go|
|1827 f2751f14e|option/lx.go|M +3/−1||改 8bd6f31c8|未定位|
|1827 f2751f14e|protocol/masque/client.go|M +13/−0|NewClientEndpoint,Start,WaitWriteInboundBuffers,OnDemand,NewDNSPacket…|改 da66c1586|ARCH-03/FIX-07 同路径|
|1827 f2751f14e|protocol/masque/conntest_client_lx.go|M +9/−7|waitReadyTracedLx|同 |ARCH-03/FIX-07 transport/masque/client.go|
|1827 f2751f14e|protocol/masque/idle_lx.go|A +338/−0|newIdleLx,start,close,active,isPending…|改 7d3a8f561|ARCH-03/FIX-07 transport/masque/client.go|
|1827 f2751f14e|transport/masque/client_idle_lx.go|A +53/−0|ResumeLx,WaitSessionLx|同 |ARCH-03/FIX-07 transport/masque/client.go|
|1828 a0bbe8439|protocol/masque/dials_destination_lx.go|M +6/−0|DialsDestinationLx|改 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|1829 54991f3af|transport/http/client.go|M +1/−0||改 1e348f63d|FIX-06 同路径|
|1829 54991f3af|transport/http/tunnel_client.go|M +1/−0|openTunnel|改 1e348f63d|FIX-06 同路径|
|1829 54991f3af|transport/http/tunnel_version_lx.go|A +52/−0|store,TunnelVersionLx|改 f6fa67011|FIX-06 transport/http/client.go|
|1829 54991f3af|transport/masque/client.go|M +1/−1|connect|改 6fb10d9b1|ARCH-03/FIX-07 同路径|
|1829 54991f3af|transport/masque/client_conntest_lx.go|M +32/−11|opened,tunnelOpenedLx,tunnelLineLx,TunnelInfoLx|改 da66c1586|ARCH-03/FIX-07 transport/masque/client.go|
|1834 7d3a8f561|protocol/masque/idle_lx.go|M +11/−6|flush,dropQueueLocked|改 1c5aaa76e|ARCH-03/FIX-07 transport/masque/client.go|
|1836 8246715b8|common/lxsniffguard/node.go|M +6/−3|settleLocked|同 ac4176a2e ≈31926a169|未定位|
|1838 ac4176a2e|common/lxsniffguard/node.go|M +6/−3|settleLocked|同 47f9f5865 ≈31926a169|未定位|
|1839 e8de54f0a|route/route.go|M +17/−1|routePacketConnection,PreMatch|同 47f9f5865 ≈47f9f5865|JJB-ARCH-03 同路径|
|1839 e8de54f0a|route/router.go|M +2/−0||改 47f9f5865 ≈408bd57f0|JJB-ARCH-03 同路径|
|1839 e8de54f0a|route/udp_refusal_lx.go|A +166/−0|newUDPRefusalKeyLx,valid,add,clean,removeNearest…|同 47f9f5865 ≈47f9f5865|MEM-08 route/route.go|
|1840 47f9f5865|common/lxsniffguard/node.go|M +6/−3|settleLocked|同 31926a169 ≈31926a169|未定位|
|1840 47f9f5865|route/route.go|M +17/−1|routePacketConnection,PreMatch|同 408bd57f0 ≈e8de54f0a|JJB-ARCH-03 同路径|
|1840 47f9f5865|route/router.go|M +2/−0||改 408bd57f0 ≈408bd57f0|JJB-ARCH-03 同路径|
|1840 47f9f5865|route/udp_refusal_lx.go|A +166/−0|newUDPRefusalKeyLx,valid,add,clean,removeNearest…|同 408bd57f0 ≈e8de54f0a|MEM-08 route/route.go|
|1841 2deb1ce1d|option/masque_client_lx.go|A +59/−0|ParseMASQUEPrivateKey,ParseMASQUEPublicKey|改 e62853dbb|ARCH-03/FIX-07 transport/masque/client.go|
|1841 2deb1ce1d|protocol/masque/outbound.go|M +2/−28|NewOutbound,parsePrefixes,parseECPrivateKey,parseECPublicKey|离 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|1842 f8ca49cb7|option/masque.go|M +1/−0||改 93ac25d89|ARCH-03/FIX-07 同路径|
|1843 e62853dbb|box_lx.go|M +35/−4|applyLXOptions,expandMASQUEProfiles|改 8bd6f31c8|未定位|
|1843 e62853dbb|option/lx_changes.go|M +6/−1||改 e8824e729|未定位|
|1843 e62853dbb|option/masque_client_lx.go|M +166/−0|ExpandLXProfile,issueWARPClientCertificate|改 aa4e0add7|ARCH-03/FIX-07 transport/masque/client.go|
|1846 aa4e0add7|option/masque_client_lx.go|M +14/−0|ExpandLXProfile|改 e8824e729|ARCH-03/FIX-07 transport/masque/client.go|
|1849 f5bd99fde|adapter/inbound.go|M +0/−1||改 5a7162f03 ≈810351fd0|同路径|
|1849 f5bd99fde|cmd/sing-box/cmd_check.go|M +1/−1|init|同  ≈a9ed5b201|同路径|
|1849 f5bd99fde|cmd/sing-box/cmd_format.go|M +1/−1|init|同  ≈a9ed5b201|同路径|
|1849 f5bd99fde|cmd/sing-box/cmd_merge.go|M +1/−1|init|改 8b9dbbf92 ≈a9ed5b201|同路径|
|1849 f5bd99fde|cmd/sing-box/cmd_run.go|M +20/−17|readConfigAt,readConfig,readConfigAndMerge,mergeOptionsList,create…|改 f78d3958c ≈a9ed5b201|同路径|
|1849 f5bd99fde|cmd/sing-box/cmd_tools.go|M +1/−1|init|改 57f6814cb ≈a9ed5b201|同路径|
|1849 f5bd99fde|common/dialer/default.go|M +3/−3|NewDefault|改 e4ae5cc64 ≈0e281b104|同路径|
|1849 f5bd99fde|common/httpclient/apple_transport_darwin.go|M +3/−16|newAppleTransport,newAppleSessionConfig,RoundTrip|改 d1979042c ≈0a2101b86|ARCH-06 同路径|
|1849 f5bd99fde|common/httpclient/client.go|M +3/−5|newTransport|改 5fec816f2 ≈0a2101b86|ARCH-06 同路径|
|1849 f5bd99fde|common/httpclient/helpers.go|M +3/−20|mustGetBody|改 b4311f4d3 ≈0a2101b86|ARCH-06 同路径|
|1849 f5bd99fde|common/httpclient/http1_transport.go|M +2/−4|newHTTP1Transport|改 5fec816f2 ≈a9ed5b201|ARCH-06 同路径|
|1849 f5bd99fde|common/httpclient/http2_fallback_transport.go|M +2/−18|newHTTP2FallbackTransport,isH2Fallback,markH2Fallback,roundTrip|离 b4311f4d3 ≈0a2101b86|ARCH-06 同路径|
|1849 f5bd99fde|common/httpclient/http3_transport.go|M +9/−52|newHTTP3RoundTripper,roundTripHTTP3,roundTripHTTP3Race,Close,h2FallbackRoundTrip…|改 736f6d227 ≈0a2101b86|ARCH-06 同路径|
|1849 f5bd99fde|daemon/deprecated.go|D +0/−29|ReportDeprecated,Get|离  ≈a9ed5b201|MEM-07 daemon/started_service.go|
|1849 f5bd99fde|daemon/instance.go|M +1/−2|newInstance|改 6b10b9b3e ≈f6a4c4785|MEM-07 同路径|
|1849 f5bd99fde|daemon/started_service.go|M +1/−5|GetDeprecatedWarnings|改 3229038f6 ≈f6a4c4785|MEM-07 同路径|
|1849 f5bd99fde|experimental/deprecated/manager.go|M +37/−0|Report,ContextWithCollector,ReportDeprecated,Take|同  ≈a9ed5b201|同路径|
|1849 f5bd99fde|option/rule_action.go|M +3/−3|MarshalJSON|改 28b84435e ≈0504d723e|同路径|
|1849 f5bd99fde|protocol/cloudflare/inbound.go|M +1/−1||改 38cab3be5 ≈a9ed5b201|同路径|
|1849 f5bd99fde|protocol/openvpn/server.go|M +14/−44|NewServerEndpoint,readLoop,DetachReturn,JudgeFlowWithUser,NewDNSPacketWithUser…|改 ea1d4fbac ≈3861f71a3|同路径|
|1849 f5bd99fde|protocol/tailscale/endpoint.go|M +2/−1|NewPacketConnectionEx|改 8d035c948 ≈810351fd0|FIX-08 同路径|
|1849 f5bd99fde|route/conn.go|M +0/−3|NewPacketConnection|改 ab0e167c1 ≈810351fd0|MEM-05 同路径|
|1849 f5bd99fde|transport/openvpn/device.go|M +3/−5|writeOutbound,processInboundBuffers|离 ea1d4fbac ≈3861f71a3|未定位|
|1849 f5bd99fde|transport/openvpn/device_stack.go|M +3/−34|newStackDevice,updateAddresses,WriteInboundBuffersWithUser,writeBuffers|离 ea1d4fbac ≈3861f71a3|未定位|
|1849 f5bd99fde|transport/openvpn/device_system.go|M +2/−6|blockIPv6Enabled,WriteInboundBuffersWithUser,writeBuffers|离 ea1d4fbac ≈3861f71a3|未定位|
|1849 f5bd99fde|transport/openvpn/device_system_stack.go|M +6/−10|UpdateConfiguration,WriteInboundBuffersWithUser,writeBuffers|离 ea1d4fbac ≈3861f71a3|未定位|
|1849 f5bd99fde|transport/wireguard/endpoint.go|M +2/−30|Teardown,DialContext,ListenPacket,upLocked,Resume…|离 d75d014dc|ARCH-01/FIX-01 同路径|
|1849 f5bd99fde|transport/wireguard/port.go|M +0/−3|WritePackets|离 8d035c948 ≈1d29ca925|ARCH-01/FIX-01 同路径|
|1861 31926a169|common/lxsniffguard/node.go|M +6/−3|settleLocked|同  ≈47f9f5865|未定位|
|1867 408bd57f0|route/route.go|M +17/−1|routePacketConnection,PreMatch|改 5a7162f03|JJB-ARCH-03 同路径|
|1867 408bd57f0|route/router.go|M +2/−0||改 01d5cfa9d ≈47f9f5865|JJB-ARCH-03 同路径|
|1867 408bd57f0|route/udp_refusal_lx.go|A +166/−0|newUDPRefusalKeyLx,valid,add,clean,removeNearest…|改 |MEM-08 route/route.go|
|1873 e8824e729|option/lx_changes.go|M +2/−2||改 28b32d01f|未定位|
|1873 e8824e729|option/masque_client_lx.go|M +6/−6|ExpandLXProfile|改 604c109ee|ARCH-03/FIX-07 transport/masque/client.go|
|1874 604c109ee|option/masque_client_lx.go|M +4/−2||改 cd13204fc|ARCH-03/FIX-07 transport/masque/client.go|
|1875 cd13204fc|option/masque_client_lx.go|M +5/−1|ExpandLXProfile|改 8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|1887 fc57dde4a|log/observable.go|M +3/−4|output|同 ec0005089 ≈ec0005089|同路径|
|1887 fc57dde4a|log/platform_entry_lx.go|A +98/−0|GluedMessage,get,writePlatform|改 c11d90ee2 ≈ec0005089|未定位|
|1888 3229038f6|cmd/sing-box/cmd_api_logs.go|M +2/−1|runAPILogs|改 11f2630ea ≈1c9549419|同路径|
|1888 3229038f6|daemon/log_line_lx.go|A +68/−0|WriteLogEntry,newLogLine,build|改 c11d90ee2 ≈1c9549419|MEM-07 daemon/started_service.go|
|1888 3229038f6|daemon/log_ring.go|M +5/−8|push,array|改 11f2630ea ≈1c9549419|MEM-07 同路径|
|1888 3229038f6|daemon/started_service.go|M +20/−20|NewStartedService,SubscribeServiceStatus,SubscribeLog,mustEmbedUnimplementedStartedServiceServer,writeLogLine…|改 9613fa9ac ≈1c9549419|MEM-07 同路径|
|1888 3229038f6|daemon/started_service.pb.go|M +952/−863|GetDefaultLevel,Reset,String,ProtoMessage,ProtoReflect…|改 c11d90ee2|MEM-07 同路径|
|1888 3229038f6|daemon/started_service_grpc.pb.go|M +7/−7|SubscribeServiceStatus,SubscribeLog|改 9613fa9ac ≈1c9549419|MEM-07 同路径|
|1888 3229038f6|experimental/libbox/command_client.go|M +9/−5|callManagedWithResult,handleLogStream|改 c11d90ee2|MEM-07 同路径|
|1888 3229038f6|experimental/libbox/command_client_log_lx.go|A +21/−0|logRequest,newLogEntry|改 c11d90ee2|MEM-07 experimental/libbox/command_server.go|
|1891 11f2630ea|cmd/sing-box/cmd_api_logs.go|M +2/−2|runAPILogs|改 9613fa9ac ≈22c838a16|同路径|
|1891 11f2630ea|daemon/log_ring.go|M +4/−4|push,array|改 9613fa9ac ≈22c838a16|MEM-07 同路径|
|1892 c11d90ee2|daemon/log_line_lx.go|M +8/−5|WriteLogEntry,build|改 9613fa9ac ≈485d52ce9|MEM-07 daemon/started_service.go|
|1892 c11d90ee2|daemon/started_service.pb.go|M +12/−3|GetConnectionStartUnixMilli,GetSinceStartMilli|改 9613fa9ac|MEM-07 同路径|
|1892 c11d90ee2|experimental/libbox/command_client.go|M +1/−0||改 9613fa9ac ≈485d52ce9|MEM-07 同路径|
|1892 c11d90ee2|experimental/libbox/command_client_log_lx.go|M +1/−0|newLogEntry|改 9613fa9ac ≈485d52ce9|MEM-07 experimental/libbox/command_server.go|
|1892 c11d90ee2|log/platform_entry_lx.go|M +6/−2|writePlatform|改 9613fa9ac ≈485d52ce9|未定位|
|1894 9613fa9ac|cmd/sing-box/cmd_api_logs.go|M +4/−4|runAPILogs|同 1c9549419|同路径|
|1894 9613fa9ac|cmd/sing-box/cmd_api_logs_lx.go|A +28/−0|apiLogLine|同 |未定位|
|1894 9613fa9ac|daemon/log_line_lx.go|M +17/−51|newLogLine,newLogEntry,build,buildLogMessage|同 1c9549419|MEM-07 daemon/started_service.go|
|1894 9613fa9ac|daemon/log_ring.go|M +8/−5|push,array|同 1c9549419|MEM-07 同路径|
|1894 9613fa9ac|daemon/started_service.go|M +13/−13|NewStartedService,SubscribeServiceStatus,SubscribeLog,mustEmbedUnimplementedStartedServiceServer,writeLogLine…|改 1c9549419|MEM-07 同路径|
|1894 9613fa9ac|daemon/started_service.pb.go|M +858/−909|GetDefaultLevel,Reset,String,ProtoMessage,ProtoReflect…|改 1c9549419|MEM-07 同路径|
|1894 9613fa9ac|daemon/started_service_grpc.pb.go|M +7/−7|SubscribeServiceStatus,SubscribeLog|改 1c9549419|MEM-07 同路径|
|1894 9613fa9ac|experimental/libbox/command_client.go|M +3/−4|callManagedWithResult|改 1c9549419|MEM-07 同路径|
|1894 9613fa9ac|experimental/libbox/command_client_log_lx.go|M +1/−5|logRequest|同 1c9549419|MEM-07 experimental/libbox/command_server.go|
|1894 9613fa9ac|log/platform_entry_lx.go|M +26/−48|get,writePlatform|同 ec0005089|未定位|
|1897 c2e20a959|protocol/group/urltest_base_domain_lx.go|A +102/−0|stickyBaseDomain,stickyASCII,stickyHostName,stickyIPLiteral|改 868851936|JJB-ARCH-03 protocol/group/selector.go|
|1898 92ff9f1c0|constant/proxy.go|M +10/−6|list|改 c5c871a2a ≈b5325588d|同路径|
|1898 92ff9f1c0|option/group.go|M +3/−2||改 c5c871a2a ≈b5325588d|同路径|
|1899 d14f5adcd|protocol/group/urltest_balance_lx.go|M +55/−24|newBalancer,pickKeyed,writeSlots,defaultStickyHash,checkStickyHash…|改 868851936|JJB-ARCH-03 protocol/group/selector.go|
|1899 d14f5adcd|protocol/group/urltest_rr_shift_lx.go|M +249/−76|label,fnvAddr,stickyHashOf,add,rrTarget…|改 868851936|JJB-ARCH-03 protocol/group/selector.go|
|1899 d14f5adcd|protocol/group/urltest_rr_status_lx.go|M +3/−1|rrHealState|同 c5c871a2a ≈b5325588d|JJB-ARCH-03 protocol/group/selector.go|
|1901 868851936|protocol/group/urltest_balance_lx.go|M +7/−4|pickKeyed|改 c5c871a2a|JJB-ARCH-03 protocol/group/selector.go|
|1901 868851936|protocol/group/urltest_base_domain_lx.go|M +3/−0|stickyBaseDomain|同 c5c871a2a|JJB-ARCH-03 protocol/group/selector.go|
|1901 868851936|protocol/group/urltest_rr_shift_lx.go|M +56/−18|rrKeyOf,setBase,dropBase,entry,shiftOf…|改 c5c871a2a|JJB-ARCH-03 protocol/group/selector.go|
|1904 c5c871a2a|constant/proxy.go|M +10/−6|list|改 f7cd97430 ≈b5325588d|同路径|
|1904 c5c871a2a|option/group.go|M +3/−2||改 f7cd97430 ≈b5325588d|同路径|
|1904 c5c871a2a|protocol/group/urltest_balance_lx.go|M +61/−27|newBalancer,pickKeyed,writeSlots,defaultStickyHash,checkStickyHash…|同 f7cd97430 ≈b5325588d|JJB-ARCH-03 protocol/group/selector.go|
|1904 c5c871a2a|protocol/group/urltest_base_domain_lx.go|A +105/−0|stickyBaseDomain,stickyASCII,stickyHostName,stickyIPLiteral|同 f7cd97430 ≈b5325588d|JJB-ARCH-03 protocol/group/selector.go|
|1904 c5c871a2a|protocol/group/urltest_rr_shift_lx.go|M +293/−82|label,fnvAddr,stickyHashOf,add,rrTarget…|改 f7cd97430 ≈b5325588d|JJB-ARCH-03 protocol/group/selector.go|
|1904 c5c871a2a|protocol/group/urltest_rr_status_lx.go|M +3/−1|rrHealState|同 f7cd97430 ≈b5325588d|JJB-ARCH-03 protocol/group/selector.go|
|1905 f7cd97430|constant/proxy.go|M +10/−6|list|改 b5325588d ≈b5325588d|同路径|
|1905 f7cd97430|option/group.go|M +3/−2||改 b5325588d ≈b5325588d|同路径|
|1905 f7cd97430|protocol/group/urltest_balance_lx.go|M +61/−27|newBalancer,pickKeyed,writeSlots,defaultStickyHash,checkStickyHash…|同 b5325588d ≈b5325588d|JJB-ARCH-03 protocol/group/selector.go|
|1905 f7cd97430|protocol/group/urltest_base_domain_lx.go|A +105/−0|stickyBaseDomain,stickyASCII,stickyHostName,stickyIPLiteral|同 b5325588d ≈b5325588d|JJB-ARCH-03 protocol/group/selector.go|
|1905 f7cd97430|protocol/group/urltest_rr_shift_lx.go|M +293/−82|label,fnvAddr,stickyHashOf,add,rrTarget…|改 b5325588d ≈b5325588d|JJB-ARCH-03 protocol/group/selector.go|
|1905 f7cd97430|protocol/group/urltest_rr_status_lx.go|M +3/−1|rrHealState|同 b5325588d ≈b5325588d|JJB-ARCH-03 protocol/group/selector.go|
|1907 ec0005089|log/observable.go|M +3/−4|output|同  ≈fc57dde4a|同路径|
|1907 ec0005089|log/platform_entry_lx.go|A +98/−0|GluedMessage,get,writePlatform|改 485d52ce9 ≈fc57dde4a|未定位|
|1908 1c9549419|cmd/sing-box/cmd_api_logs.go|M +2/−1|runAPILogs|改 22c838a16 ≈3229038f6|同路径|
|1908 1c9549419|daemon/log_line_lx.go|A +68/−0|WriteLogEntry,newLogLine,build|改 485d52ce9 ≈3229038f6|MEM-07 daemon/started_service.go|
|1908 1c9549419|daemon/log_ring.go|M +5/−8|push,array|改 22c838a16 ≈3229038f6|MEM-07 同路径|
|1908 1c9549419|daemon/started_service.go|M +20/−20|NewStartedService,SubscribeServiceStatus,SubscribeLog,mustEmbedUnimplementedStartedServiceServer,writeLogLine…|改 8ea32ec20 ≈3229038f6|MEM-07 同路径|
|1908 1c9549419|daemon/started_service.pb.go|M +896/−807|GetReset_,Reset,String,ProtoMessage,ProtoReflect…|改 485d52ce9|MEM-07 同路径|
|1908 1c9549419|daemon/started_service_grpc.pb.go|M +7/−7|SubscribeServiceStatus,SubscribeLog|改 f6fa67011 ≈3229038f6|MEM-07 同路径|
|1908 1c9549419|experimental/libbox/command_client.go|M +9/−5|callManagedWithResult,handleLogStream|改 485d52ce9|MEM-07 同路径|
|1908 1c9549419|experimental/libbox/command_client_log_lx.go|A +21/−0|logRequest,newLogEntry|改 485d52ce9|MEM-07 experimental/libbox/command_server.go|
|1911 22c838a16|cmd/sing-box/cmd_api_logs.go|M +2/−2|runAPILogs|改  ≈11f2630ea|同路径|
|1911 22c838a16|daemon/log_ring.go|M +4/−4|push,array|改  ≈11f2630ea|MEM-07 同路径|
|1912 485d52ce9|daemon/log_line_lx.go|M +8/−5|WriteLogEntry,build|改  ≈c11d90ee2|MEM-07 daemon/started_service.go|
|1912 485d52ce9|daemon/started_service.pb.go|M +12/−3|GetConnectionStartUnixMilli,GetSinceStartMilli|改 f6fa67011|MEM-07 同路径|
|1912 485d52ce9|experimental/libbox/command_client.go|M +1/−0||改 4db4ea92d ≈c11d90ee2|MEM-07 同路径|
|1912 485d52ce9|experimental/libbox/command_client_log_lx.go|M +1/−0|newLogEntry|改  ≈c11d90ee2|MEM-07 experimental/libbox/command_server.go|
|1912 485d52ce9|log/platform_entry_lx.go|M +6/−2|writePlatform|改  ≈c11d90ee2|未定位|
|1915 b5325588d|constant/proxy.go|M +10/−6|list|改 8bd6f31c8 ≈f7cd97430|同路径|
|1915 b5325588d|option/group.go|M +3/−2||改 2b87eddb1 ≈f7cd97430|同路径|
|1915 b5325588d|protocol/group/urltest_balance_lx.go|M +61/−27|newBalancer,pickKeyed,writeSlots,defaultStickyHash,checkStickyHash…|改  ≈f7cd97430|JJB-ARCH-03 protocol/group/selector.go|
|1915 b5325588d|protocol/group/urltest_base_domain_lx.go|A +105/−0|stickyBaseDomain,stickyASCII,stickyHostName,stickyIPLiteral|同  ≈f7cd97430|JJB-ARCH-03 protocol/group/selector.go|
|1915 b5325588d|protocol/group/urltest_rr_shift_lx.go|M +293/−82|label,fnvAddr,stickyHashOf,add,rrTarget…|改 847ce4da2 ≈f7cd97430|JJB-ARCH-03 protocol/group/selector.go|
|1915 b5325588d|protocol/group/urltest_rr_status_lx.go|M +3/−1|rrHealState|同  ≈f7cd97430|JJB-ARCH-03 protocol/group/selector.go|
|1916 b6b4c0010|lx-test/urltest-sticky/run-scenario.sh|A +88/−0||同 aca846519 ≈aca846519|未定位|
|1916 b6b4c0010|lx-test/urltest-sticky/stand.sh|A +58/−0||同 aca846519 ≈aca846519|未定位|
|1917 aca846519|lx-test/urltest-sticky/run-scenario.sh|A +88/−0||同  ≈b6b4c0010|未定位|
|1917 aca846519|lx-test/urltest-sticky/stand.sh|A +58/−0||同  ≈b6b4c0010|未定位|
|1925 ecf8f51c1|experimental/clashapi/proxies.go|M +1/−1|getProxyDelay|改 ed7ad91bb ≈155b2008c|同路径|
|1925 ecf8f51c1|experimental/clashapi/server.go|M +3/−0|NewServer|改 ed7ad91bb ≈155b2008c|同路径|
|1927 37e6b3e63|daemon/started_service_command_lx.go|M +17/−3|URLTestOutbound,probeContext|改 e2284e8e1 ≈abfa270cb|MEM-07 daemon/started_service.go|
|1929 e2284e8e1|daemon/started_service_command_lx.go|M +13/−4|GetURLViaOutbound|改 416fe277c ≈6893fb803|MEM-07 daemon/started_service.go|
|1930 ed7ad91bb|experimental/clashapi/proxies.go|M +1/−1|getProxyDelay|同 416fe277c ≈fa6a1b98f|同路径|
|1930 ed7ad91bb|experimental/clashapi/server.go|M +1/−1|NewServer|改 416fe277c ≈fa6a1b98f|同路径|
|1931 416fe277c|daemon/started_service_command_lx.go|M +30/−7|URLTestOutbound,probeContext,GetURLViaOutbound|改 abfa270cb ≈995b41f5f|MEM-07 daemon/started_service.go|
|1931 416fe277c|experimental/clashapi/proxies.go|M +1/−1|getProxyDelay|同 155b2008c ≈995b41f5f|同路径|
|1931 416fe277c|experimental/clashapi/server.go|M +3/−0|NewServer|改 155b2008c ≈995b41f5f|同路径|
|1933 155b2008c|experimental/clashapi/proxies.go|M +1/−1|getProxyDelay|改 fa6a1b98f ≈ecf8f51c1|同路径|
|1933 155b2008c|experimental/clashapi/server.go|M +3/−0|NewServer|改 fa6a1b98f ≈ecf8f51c1|同路径|
|1935 abfa270cb|daemon/started_service_command_lx.go|M +17/−3|URLTestOutbound,probeContext|改 6893fb803 ≈37e6b3e63|MEM-07 daemon/started_service.go|
|1940 6893fb803|daemon/started_service_command_lx.go|M +13/−4|GetURLViaOutbound|改 26cce7f12 ≈e2284e8e1|MEM-07 daemon/started_service.go|
|1942 fa6a1b98f|experimental/clashapi/proxies.go|M +1/−1|getProxyDelay|同 26cce7f12 ≈ed7ad91bb|同路径|
|1942 fa6a1b98f|experimental/clashapi/server.go|M +1/−1|NewServer|改 26cce7f12 ≈ed7ad91bb|同路径|
|1944 26cce7f12|daemon/started_service_command_lx.go|M +30/−7|URLTestOutbound,probeContext,GetURLViaOutbound|改 995b41f5f ≈995b41f5f|MEM-07 daemon/started_service.go|
|1944 26cce7f12|experimental/clashapi/proxies.go|M +1/−1|getProxyDelay|同 995b41f5f ≈995b41f5f|同路径|
|1944 26cce7f12|experimental/clashapi/server.go|M +3/−0|NewServer|改 995b41f5f ≈995b41f5f|同路径|
|1954 995b41f5f|daemon/started_service_command_lx.go|M +30/−7|URLTestOutbound,probeContext,GetURLViaOutbound|改 75e931e05 ≈26cce7f12|MEM-07 daemon/started_service.go|
|1954 995b41f5f|experimental/clashapi/proxies.go|M +1/−1|getProxyDelay|同  ≈26cce7f12|同路径|
|1954 995b41f5f|experimental/clashapi/server.go|M +3/−0|NewServer|改 94bd31257 ≈26cce7f12|同路径|
|1958 8bd6f31c8|box_lx.go|M +1/−4|copyAlignable|改 7522d773e|未定位|
|1958 8bd6f31c8|box_lx_sniff_guard.go|M +0/−18|sniffGuardNodeInfo|同 |未定位|
|1958 8bd6f31c8|common/lxmtu/graph.go|M +2/−7|capacityOf,carriesIPv6,tunnelFields,setTunnelMTU|改 3bf2aaf2d|未定位|
|1958 8bd6f31c8|common/lxmtu/map.go|M +1/−1|mapPadding|离 2d369bfa7|未定位|
|1958 8bd6f31c8|common/lxmtu/table.go|M +3/−14|IPUDP,TunnelDefaultMTU,TunnelOverhead,QUICClamp,MASQUEOuterInitialPacketSize|改 7b7e87b7f|未定位|
|1958 8bd6f31c8|constant/proxy.go|M +0/−3|ProxyDisplayName|改 025f15f9c|同路径|
|1958 8bd6f31c8|experimental/deprecated/constants.go|M +6/−23|MessageWithLink|改 ab0e167c1|同路径|
|1958 8bd6f31c8|include/quic.go|M +0/−2|registerQUICOutbounds|同 736f6d227|同路径|
|1958 8bd6f31c8|include/quic_stub.go|M +0/−4|registerQUICOutbounds|同 7f7f00575|同路径|
|1958 8bd6f31c8|option/lx.go|M +3/−6|own|改 1e348f63d|未定位|
|1958 8bd6f31c8|option/masque_client_lx.go|M +4/−4|issueWARPClientCertificate,ParseMASQUEPrivateKey|改 1e348f63d|ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|option/masque_lx.go|D +0/−91||离 491823408 ≈d83f565da|ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|protocol/masque/connect_bound_lx.go|D +0/−35|boundConnectExchangeLx|离 |ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|protocol/masque/conntest_lx.go|D +0/−81|traceTunnelReusedLx,beginQUICLx,beginAuthLx,endAuthLx|离  ≈d83f565da|ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|protocol/masque/device_lx.go|D +0/−144|newTunnelDevice,writeOutbound,Read,Write,Close…|离 |ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|protocol/masque/dials_destination_lx.go|M +4/−9|DialsDestinationLx|同 |ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|protocol/masque/fast_fail_lx.go|M +1/−1||同 |ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|protocol/masque/legacy_options_lx.go|D +0/−146|resolveLegacyOptions,warnUnsupportedTLSOptions|离 |ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|protocol/masque/outbound.go|D +0/−1234|RegisterOutbound,markActivity,resolveVHTTP,NewOutbound,buildH2TLSClient…|离 f2d50f7d3|ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|protocol/masque/outer_packet_size_lx.go|D +0/−25|outerInitialPacketSize|离  ≈d83f565da|ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|transport/masque/client_h2.go|D +0/−522|ConnectTunnelH2,sendConnect,readLoop,writeData,setErr…|离 7ded41111 ≈d83f565da|ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|transport/masque/connectip/capsule.go|D +0/−262|len,parseAddressAssignCapsule,append,parseAddressRequestCapsule,parseAddress…|离  ≈d83f565da|ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|transport/masque/connectip/checksum.go|D +0/−27|calculateIPv4Checksum|离  ≈d83f565da|ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|transport/masque/connectip/connectip.go|D +0/−521|Error,Is,icmpAdvertisedMTU,NewProxiedConn,AdvertiseRoute…|离 7ded41111|ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|transport/masque/connectip/icmp.go|D +0/−80|composeICMPTooLargePacket|离  ≈d83f565da|ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|transport/masque/connectip/iprange.go|D +0/−72|rangeToPrefixes,findLargestPrefix,lastIPInPrefix,isAligned|离  ≈d83f565da|ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|transport/masque/masque.go|D +0/−149|ConnectTunnelH3,dialCONNECTIP,readResponse|离  ≈d83f565da|ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|transport/masque/profile.go|D +0/−171|ProfileCloudflare,ProfileStandard,ParseProfile,PrepareTLSConfig,verifyPinnedCert…|离  ≈d83f565da|ARCH-03/FIX-07 transport/masque/client.go|
|1958 8bd6f31c8|transport/masque/request.go|D +0/−58|buildConnectIPRequest,advertiseDefaultRoute|离  ≈d83f565da|ARCH-03/FIX-07 transport/masque/client.go|
|1964 da66c1586|protocol/masque/client.go|M +3/−2|UpdateConfiguration|改 1e348f63d|ARCH-03/FIX-07 同路径|
|1964 da66c1586|protocol/masque/client_mtu_lx.go|A +30/−0|TunnelOpenedLx,deviceMTULx|改 1e348f63d|ARCH-03/FIX-07 transport/masque/client.go|
|1964 da66c1586|transport/http/client_h3.go|M +3/−2|acquire,dialConn|改 1c5aaa76e|FIX-06 同路径|
|1964 da66c1586|transport/http/client_h3_requests_lx.go|A +23/−0|takeRequestLx|同 |FIX-06 transport/http/client.go|
|1964 da66c1586|transport/masque/client_conntest_lx.go|M +6/−2|opened|改 f6fa67011|ARCH-03/FIX-07 transport/masque/client.go|
|1964 da66c1586|transport/masque/client_mtu_lx.go|A +28/−0|TunnelMTULx|改 3bf2aaf2d|ARCH-03/FIX-07 transport/masque/client.go|
|1966 6fb10d9b1|transport/http/version_reset_lx.go|A +18/−0|ForgetVersionFailuresLx|离 6b0f8cb2a|FIX-06 transport/http/client.go|
|1966 6fb10d9b1|transport/masque/client.go|M +1/−0|RestartSession|改 6b0f8cb2a|ARCH-03/FIX-07 同路径|
|1968 57f6814cb|adapter/endpoint/manager_stage_lx.go|A +14/−0|StartEndpointStage|同 15d7c1299 ≈15d7c1299|未定位|
|1968 57f6814cb|adapter/endpoint_ready_lx.go|A +12/−0|WaitEndpointReady|改 15d7c1299 ≈15d7c1299|未定位|
|1968 57f6814cb|box_lx_tools_endpoint.go|A +91/−0|StartToolsEndpoint,startToolsEndpoint,toolsEndpointChain|改 15d7c1299 ≈15d7c1299|未定位|
|1968 57f6814cb|cmd/sing-box/cmd_tools.go|M +5/−0|createPreStartedClient|同 15d7c1299 ≈15d7c1299|同路径|
|1968 57f6814cb|protocol/masque/tools_ready_lx.go|A +28/−0|WaitEndpointReady|改 7d46d1726|ARCH-03/FIX-07 transport/masque/client.go|
|1969 e03a604f2|protocol/ikev2/tools_ready_lx.go|A +25/−0|WaitEndpointReady|改 7d46d1726|未定位|
|1969 e03a604f2|protocol/openconnect/tools_ready_lx.go|A +46/−0|WaitEndpointReady|改 8db5bb62c|未定位|
|1969 e03a604f2|protocol/openvpn/tools_ready_lx.go|A +46/−0|WaitEndpointReady|改 8db5bb62c|未定位|
|1969 e03a604f2|protocol/sstp/tools_ready_lx.go|A +25/−0|WaitEndpointReady|改 7d46d1726|未定位|
|1971 6b0f8cb2a|transport/http/version_reset_lx.go|D +0/−18|ForgetVersionFailuresLx|离 |FIX-06 transport/http/client.go|
|1971 6b0f8cb2a|transport/masque/client.go|M +1/−2|RestartSession|改 03f4e1662|ARCH-03/FIX-07 同路径|
|1973 1e348f63d|option/endpoint.go|M +6/−0|UnmarshalJSONContext|改 eb8bbce6f|同路径|
|1973 1e348f63d|option/lx.go|M +15/−3|lxWGDefaults,ResolveLX,resolveLXValues|改 eb8bbce6f|未定位|
|1973 1e348f63d|option/masque_client_lx.go|M +4/−1|ExpandLXProfile|改 7b7e87b7f|ARCH-03/FIX-07 transport/masque/client.go|
|1973 1e348f63d|option/masque_path_probe_lx.go|A +163/−0|UnmarshalJSON,restoreMASQUEPathProbe,MarshalJSON,DescribeSchema,checkMASQUEPathProbeTargets…|离 eb8bbce6f|ARCH-03/FIX-07 transport/masque/client.go|
|1973 1e348f63d|protocol/masque/client.go|M +17/−1|NewClientEndpoint,Start,WaitWriteInboundBuffers,FrontHeadroom|改 d8f0dccb9|ARCH-03/FIX-07 同路径|
|1973 1e348f63d|protocol/masque/client_mtu_lx.go|M +1/−0|TunnelOpenedLx|改 03f4e1662|ARCH-03/FIX-07 transport/masque/client.go|
|1973 1e348f63d|protocol/masque/path_probe_lx.go|A +499/−0|newPathProbeLx,opened,reset,close,cancelLocked…|离 eb8bbce6f|ARCH-03/FIX-07 transport/masque/client.go|
|1973 1e348f63d|transport/http/avoid_http3_lx.go|A +21/−0|AvoidHTTP3Lx,AllowHTTP3Lx|离 eb8bbce6f|FIX-06 transport/http/client.go|
|1973 1e348f63d|transport/http/client.go|M +1/−0||改 eb8bbce6f|FIX-06 同路径|
|1973 1e348f63d|transport/http/tunnel_client.go|M +1/−1|OpenTunnel|改 eb8bbce6f|FIX-06 同路径|
|1973 1e348f63d|transport/masque/client_path_probe_lx.go|A +131/−0|ProbeSessionLx,ReopenHTTP2Lx,AllowHTTP3Lx,Context,Addresses…|离 eb8bbce6f|ARCH-03/FIX-07 transport/masque/client.go|
|1978 87992e40f|protocol/socks/outbound.go|M +7/−1|NewOutbound|改 e6c2753f3 ≈e677989e3|同路径|
|1978 87992e40f|protocol/socks/outbound_network_lx.go|A +27/−0|lxOutboundNetworks|改 f03b9831d ≈e677989e3|未定位|
|1979 f03b9831d|protocol/socks/outbound_network_lx.go|M +14/−6|lxOutboundNetworks|同 e677989e3 ≈288a901b1|未定位|
|1983 3bf2aaf2d|common/lxmtu/graph.go|M +3/−2|capacityOf,tunnelCapacity|改 7b7e87b7f|未定位|
|1983 3bf2aaf2d|common/lxmtu/masque_h3.go|A +26/−0|limitMASQUE|改 03f4e1662|ARCH-03/FIX-07 transport/masque/client.go|
|1983 3bf2aaf2d|transport/masque/client_mtu_lx.go|M +6/−2|tunnel|改 03f4e1662|ARCH-03/FIX-07 transport/masque/client.go|
|1986 e6c2753f3|common/dialer/fast_fail_lx.go|A +10/−0|BindInterfaceLx|同 6c9f9500d ≈6c9f9500d|未定位|
|1986 e6c2753f3|protocol/direct/fast_fail_lx.go|A +20/−0|FastFailInterfaceLx|同 6c9f9500d ≈6c9f9500d|未定位|
|1986 e6c2753f3|protocol/socks/fast_fail_lx.go|A +26/−0|FastFailSOCKS4Lx,FastFailNetworksLx|改 c5c56a35c|未定位|
|1986 e6c2753f3|protocol/socks/outbound.go|M +2/−0|NewOutbound|改 6c9f9500d ≈6c9f9500d|同路径|
|1986 e6c2753f3|protocol/tailscale/fast_fail_lx.go|A +27/−0|FastFailRoutesLx|改 6c9f9500d ≈6c9f9500d|FIX-08 protocol/tailscale/endpoint.go|
|1987 01d5cfa9d|option/lx_fast_fail.go|M +365/−42|UnmarshalJSON,unmarshal,lxProbeAddress,lxStringList,lxSortedKeys…|同 6c9f9500d ≈6c9f9500d|未定位|
|1987 01d5cfa9d|route/fast_fail_auto_lx.go|A +183/−0|fastFailNetworkLx,fastFailGlobalIPv6Lx,String,fastFailNeedsScopeLx,fastFailHasScopeLx…|同 6c9f9500d ≈6c9f9500d|JJB-ARCH-03 route/route.go|
|1987 01d5cfa9d|route/fast_fail_lx.go|M +72/−25|fastFailDestinationLx,fastFailJudgeNodeLx,fastFailJudgeLx,fastFailAutoLx,fastFailStepLx|同 6c9f9500d ≈6c9f9500d|JJB-ARCH-03 route/route.go|
|1987 01d5cfa9d|route/fast_fail_probe_lx.go|A +426/−0|newFastFailProbesLx,eligible,markLocked,aged,judge…|改 a7b382c29|JJB-ARCH-03 route/route.go|
|1987 01d5cfa9d|route/router.go|M +4/−0|Initialize|改 6c9f9500d ≈6c9f9500d|JJB-ARCH-03 同路径|
|1988 a7b382c29|route/fast_fail_probe_lx.go|M +19/−3|markLocked,judge,run|改 12b86a260|JJB-ARCH-03 route/route.go|
|1990 12b86a260|route/fast_fail_probe_lx.go|M +86/−30|markLocked,dueLocked,judge,needs,traffic…|改 6c9f9500d|JJB-ARCH-03 route/route.go|
|1991 c5c56a35c|protocol/socks/fast_fail_lx.go|M +5/−2|FastFailSOCKS4Lx|同 6c9f9500d|未定位|
|1993 6c9f9500d|common/dialer/fast_fail_lx.go|A +10/−0|BindInterfaceLx|同  ≈e6c2753f3|未定位|
|1993 6c9f9500d|option/lx_fast_fail.go|M +365/−42|UnmarshalJSON,unmarshal,lxProbeAddress,lxStringList,lxSortedKeys…|同  ≈01d5cfa9d|未定位|
|1993 6c9f9500d|protocol/direct/fast_fail_lx.go|A +20/−0|FastFailInterfaceLx|同  ≈e6c2753f3|未定位|
|1993 6c9f9500d|protocol/socks/fast_fail_lx.go|A +29/−0|FastFailSOCKS4Lx,FastFailNetworksLx|同 |未定位|
|1993 6c9f9500d|protocol/socks/outbound.go|M +2/−0|NewOutbound|同 e677989e3 ≈e6c2753f3|同路径|
|1993 6c9f9500d|protocol/tailscale/fast_fail_lx.go|A +27/−0|FastFailRoutesLx|改 b7cc4b827 ≈e6c2753f3|FIX-08 protocol/tailscale/endpoint.go|
|1993 6c9f9500d|route/fast_fail_auto_lx.go|A +183/−0|fastFailNetworkLx,fastFailGlobalIPv6Lx,String,fastFailNeedsScopeLx,fastFailHasScopeLx…|同  ≈01d5cfa9d|JJB-ARCH-03 route/route.go|
|1993 6c9f9500d|route/fast_fail_lx.go|M +72/−25|fastFailDestinationLx,fastFailJudgeNodeLx,fastFailJudgeLx,fastFailAutoLx,fastFailStepLx|同  ≈01d5cfa9d|JJB-ARCH-03 route/route.go|
|1993 6c9f9500d|route/fast_fail_probe_lx.go|A +498/−0|newFastFailProbesLx,eligible,markLocked,dueLocked,aged…|改 7e359054c|JJB-ARCH-03 route/route.go|
|1993 6c9f9500d|route/router.go|M +4/−0|Initialize|改 7193b8a23 ≈01d5cfa9d|JJB-ARCH-03 同路径|
|1997 03f4e1662|common/lxmtu/masque_h3.go|M +18/−3||改 6c44ed98d|ARCH-03/FIX-07 transport/masque/client.go|
|1997 03f4e1662|protocol/masque/client_mtu_lx.go|M +1/−1||改 eb8bbce6f|ARCH-03/FIX-07 transport/masque/client.go|
|1997 03f4e1662|transport/masque/client.go|M +3/−0|WritePacketBuffers|改 e7517e853|ARCH-03/FIX-07 同路径|
|1997 03f4e1662|transport/masque/client_mtu_lx.go|M +20/−6|TunnelMTULx,refuseTooBigLx|改 6c44ed98d|ARCH-03/FIX-07 transport/masque/client.go|
|1999 6c44ed98d|common/lxmtu/masque_h3.go|M +3/−16||同 |ARCH-03/FIX-07 transport/masque/client.go|
|1999 6c44ed98d|transport/masque/client_mtu_lx.go|M +2/−3|size|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2010 7b7e87b7f|common/lxmtu/graph.go|M +3/−0|tunnelFields|改 ee183d97d|未定位|
|2010 7b7e87b7f|common/lxmtu/table.go|M +2/−1|in|改 ee183d97d|未定位|
|2010 7b7e87b7f|option/masque_client_lx.go|M +12/−0|ExpandLXProfile|改 eb8bbce6f|ARCH-03/FIX-07 transport/masque/client.go|
|2012 0a258a39b|lxd/service_linux.go|M +7/−5|printRecipe|改 3b33f6a3f|未定位|
|2012 0a258a39b|scripts-lx/openwrt/lxd-openwrt-setup-ru.sh|M +11/−7||改 3c23201e2|未定位|
|2012 0a258a39b|scripts-lx/openwrt/lxd-openwrt-setup.sh|M +11/−7||改 3c23201e2|未定位|
|2023 15d7c1299|adapter/endpoint/manager_stage_lx.go|A +14/−0|StartEndpointStage|同  ≈57f6814cb|未定位|
|2023 15d7c1299|adapter/endpoint_ready_lx.go|A +12/−0|WaitEndpointReady|改 7d46d1726 ≈57f6814cb|未定位|
|2023 15d7c1299|box_lx_tools_endpoint.go|A +91/−0|StartToolsEndpoint,startToolsEndpoint,toolsEndpointChain|改 744fa75f6 ≈57f6814cb|未定位|
|2023 15d7c1299|cmd/sing-box/cmd_tools.go|M +5/−0|createPreStartedClient|同  ≈57f6814cb|同路径|
|2024 8db5bb62c|protocol/openconnect/tools_ready_lx.go|A +43/−0|WaitEndpointReady|改 7d46d1726|未定位|
|2024 8db5bb62c|protocol/openvpn/tools_ready_lx.go|A +43/−0|WaitEndpointReady|改 7d46d1726|未定位|
|2032 e677989e3|protocol/socks/outbound.go|M +7/−1|NewOutbound|改 b990a4df0 ≈87992e40f|同路径|
|2032 e677989e3|protocol/socks/outbound_network_lx.go|A +27/−0|lxOutboundNetworks|改 288a901b1 ≈87992e40f|未定位|
|2033 288a901b1|protocol/socks/outbound_network_lx.go|M +14/−6|lxOutboundNetworks|同  ≈f03b9831d|未定位|
|2048 d8f0dccb9|protocol/masque/client.go|M +9/−5|NewClientEndpoint|改 eb8bbce6f|ARCH-03/FIX-07 同路径|
|2048 d8f0dccb9|protocol/masque/path_probe_size_lx.go|A +58/−0|pathProbeSizesLx|离 eb8bbce6f|ARCH-03/FIX-07 transport/masque/client.go|
|2053 3c23201e2|scripts-lx/openwrt/lxd-openwrt-setup-ru.sh|M +4/−6||改 58d902988 ≈6b69bbf83|未定位|
|2053 3c23201e2|scripts-lx/openwrt/lxd-openwrt-setup.sh|M +4/−6||改 58d902988 ≈6b69bbf83|未定位|
|2062 3848dcb57|protocol/vless/outbound.go|M +3/−1|DialContext,ListenPacket|同 b990a4df0 ≈7f7f00575|同路径|
|2063 d47e8494b|internal/winmutex/mutex_windows.go|D +0/−73|WithLock|离 042129386 ≈042129386|未定位|
|2063 d47e8494b|scripts-lx/openwrt/extra.sh|D +0/−26||离 042129386 ≈042129386|未定位|
|2063 d47e8494b|scripts-lx/openwrt/he.sh|D +0/−5||离 042129386 ≈042129386|未定位|
|2063 d47e8494b|scripts-lx/openwrt/listen.sh|D +0/−11||离 042129386 ≈042129386|未定位|
|2063 d47e8494b|scripts-lx/openwrt/sr.sh|D +0/−6||离 042129386 ≈042129386|未定位|
|2063 d47e8494b|scripts-lx/openwrt/sum.sh|D +0/−22||离 042129386 ≈042129386|未定位|
|2077 e7517e853|transport/masque/client.go|M +8/−4|loop,Resume,RestartSession|改 272dff826|ARCH-03/FIX-07 同路径|
|2077 e7517e853|transport/masque/client_restart_lx.go|A +49/−0|holdReconnectLx,lockAfterResetLx|改 55e0b329e|ARCH-03/FIX-07 transport/masque/client.go|
|2080 ac7720fcd|experimental/cachefile/pending.go|M +3/−0|Flush|改 b7f2fa1b6|JJB-ARCH-07 同路径|
|2080 ac7720fcd|experimental/cachefile/release_lx.go|M +12/−0|isReleased,dropPendingIfReleased|同 |JJB-ARCH-07 experimental/cachefile/cache.go|
|2081 bd250e3de|experimental/libbox/monitor.go|M +8/−2|updateDefaultInterface|同 812bd929d ≈812bd929d|MEM-07 同路径|
|2081 bd250e3de|experimental/libbox/platform_retain_lx.go|M +11/−0|detach,networkManagerLx,setNetworkManagerLx|同 812bd929d ≈812bd929d|MEM-07 experimental/libbox/command_server.go|
|2081 bd250e3de|experimental/libbox/service.go|M +1/−1|setNetworkManagerLx|同 071056b98 ≈812bd929d|MEM-07 同路径|
|2082 bdce23450|experimental/libbox/oom_report.go|M +18/−4|OOMRecorderOptions,acceptOOMDraft,acceptOOMDraftInto,PromoteOOMDraft|改 e4ae5cc64 ≈c641e4f0f|MEM-07 同路径|
|2082 bdce23450|experimental/libbox/power_report.go|M +2/−0|PowerReportOptions|同 c641e4f0f ≈c641e4f0f|MEM-07 同路径|
|2083 1b7aebf73|experimental/libbox/command_server.go|M +6/−6|SetError,NeedWIFIState,RecordScreenState,ResetNetwork|改 ce1e4a5f7 ≈1e104e6ca|MEM-07 同路径|
|2087 23fa52b7a|adapter/chain_lx.go|M +9/−0|itself,position,ChainHopRoute|改 f455ee096 ≈f3421e524|未定位|
|2087 23fa52b7a|common/trafficcontrol/tracker_lx.go|M +49/−32|displayChainPicksLx,detourChainPicksLx,nextDetourLx|同 f3421e524 ≈f3421e524|未定位|
|2087 23fa52b7a|protocol/chain/hop.go|M +28/−8|doResolve,passes,ChainHopRoute,wrapError|同 f3421e524 ≈f3421e524|未定位|
|2088 f06caca43|protocol/chain/chain.go|M +18/−5|loadDisabled,SetPositionEnabled,togglePosition|改 bab064d38 ≈576ab7723|未定位|
|2089 d1a880022|common/sniff/openvpn_lx.go|M +4/−4|time,behind|同 26b6727f5 ≈26b6727f5|未定位|
|2093 d50f09e9e|common/dialer/carrier_lx.go|M +2/−2|recordCarrierLx,withoutSniffGuardLx,WithoutSniffGuardLx|同 f8f45108d ≈f8f45108d|未定位|
|2093 d50f09e9e|common/dialer/conntest_lx.go|M +1/−1|resolverNameLx|同 f8f45108d ≈f8f45108d|未定位|
|2093 d50f09e9e|common/tls/sniff_guard_lx.go|M +3/−19|sniffGuardNodeOf,sniffGuardPath,sniffGuardShapeLx|同 f8f45108d ≈f8f45108d|LXPORT-04 common/tls/utls_client.go|
|2094 bab064d38|protocol/chain/chain.go|M +4/−4|DialContext,ListenPacket|改 f455ee096 ≈b43a24cb2|未定位|
|2095 f455ee096|adapter/chain_lx.go|M +20/−18|ContextWithChainDirect|同 f3421e524 ≈416efcd26|未定位|
|2095 f455ee096|common/tls/reality_client.go|M +1/−1|prepareClientHello|改 5db37f58c ≈416efcd26|LXPORT-04 同路径|
|2095 f455ee096|daemon/started_service_chain_lx.go|M +3/−3|tag|同 416efcd26 ≈416efcd26|MEM-07 daemon/started_service.go|
|2095 f455ee096|include/lx_chain.go|M +1/−1||同 416efcd26 ≈416efcd26|未定位|
|2095 f455ee096|include/lx_chain_stub.go|M +3/−2|upstream|同 416efcd26 ≈416efcd26|未定位|
|2095 f455ee096|option/chain_lx.go|M +14/−11|UnmarshalJSON|同 416efcd26 ≈416efcd26|未定位|
|2095 f455ee096|protocol/chain/chain.go|M +10/−10|NewPacketConnection,resolvedLeafTag|同 576ab7723 ≈416efcd26|未定位|
|2095 f455ee096|protocol/chain/rewrite.go|M +2/−2|mapToOptions|改 28b32d01f ≈416efcd26|未定位|
|2097 f01f133bf|dns/transport/group/group.go|M +7/−2|Start|同 1373463ab ≈1373463ab|FIX-04 同路径|
|2098 7f29bcbf8|protocol/impair/model.go|M +4/−2|commitStream|同 02b813a1a ≈02b813a1a|未定位|
|2098 7f29bcbf8|protocol/impair/stream.go|M +37/−22|flush,readLoop,Read|同 02b813a1a ≈02b813a1a|未定位|
|2099 2ed825b14|route/reachability_lx.go|M +3/−3|SelectionRefs|同 815688763|ARCH-05 route/reference.go|
|2101 7e359054c|route/fast_fail_probe_lx.go|M +29/−7|newFastFailProbesLx,eligible,run,probe,fastFailHandshakeLx…|同 |JJB-ARCH-03 route/route.go|
|2102 eca772d69|protocol/ikev2/fast_fail_lx.go|A +33/−0|FastFailAddressesLx,fastFailSessionLx|同 |未定位|
|2102 eca772d69|protocol/sstp/fast_fail_lx.go|A +38/−0|FastFailAddressesLx,fastFailSessionLx|同 |未定位|
|2104 55a24ee72|transport/http/client_h2.go|M +3/−2|initHTTP2,connectHTTP2|改 531918268|FIX-06 同路径|
|2104 55a24ee72|transport/http/handshake_lx.go|M +3/−1|there|改 1c5aaa76e|FIX-06 transport/http/client.go|
|2104 55a24ee72|transport/http2client/client.go|M +2/−1|Open|同 35232d2e1|同路径|
|2104 55a24ee72|transport/http2client/settings_lx.go|A +15/−0|waitSettingsLx|同 |未定位|
|2105 7193b8a23|route/dns.go|M +8/−29|hijackDNSPacket,HijackDNSPacket|同 c8a10a441 ≈c8a10a441|JJB-ARCH-03 同路径|
|2105 7193b8a23|route/router.go|M +0/−9|NewRouter|同 f77dc9511 ≈c8a10a441|JJB-ARCH-03 同路径|
|2107 924cde62b|common/tlsfragment/conn_lx.go|M +3/−2|writeAndWaitAckLx|同 018438272 ≈018438272|LXPORT-04 同路径|
|2110 348168066|transport/v2rayxhttp/packetup.go|M +95/−25|releaseWhenIdle,Write,uploadLoop,post,nextPostDelay…|改 7bd70c7d1 ≈4eee8c8a6|FIX-02 transport/v2rayxhttp/conn.go|
|2111 7bd70c7d1|transport/v2rayxhttp/packetup.go|M +8/−2|newPacketConn|改 b9bc36c7f ≈f14ed680a|FIX-02 transport/v2rayxhttp/conn.go|
|2112 3a27e4f12|transport/v2rayxhttp/client.go|M +0/−1|DialContext|改 b20532b31 ≈414689842|FIX-02 同路径|
|2112 3a27e4f12|transport/v2rayxhttp/conntest_lx.go|M +1/−0|newDetachedClient|同 414689842 ≈414689842|FIX-02 transport/v2rayxhttp/conn.go|
|2112 3a27e4f12|transport/v2rayxhttp/xmux.go|M +15/−4|acquireContext,acquire,acquireLocked|改 4f06f42cd ≈414689842|FIX-02 同路径|
|2113 b9bc36c7f|transport/v2rayxhttp/conn.go|M +16/−0|setupReader,Read|改 ca6c6e3b7 ≈b4e52a2df|FIX-02 同路径|
|2113 b9bc36c7f|transport/v2rayxhttp/packetup.go|M +8/−0|setupReader,Read|改 ca6c6e3b7 ≈b4e52a2df|FIX-02 transport/v2rayxhttp/conn.go|
|2114 4f06f42cd|transport/v2rayxhttp/xmux.go|M +58/−18|noteBreakerTrip,resetBackoff,Close,openLocked,backoffSignal…|改 b20532b31 ≈47121357e|FIX-02 同路径|
|2115 dacdb92cf|transport/v2ray/registry.go|M +5/−32|lookupClientTransport,init|同 2c29684c3 ≈2c29684c3|同路径|
|2115 dacdb92cf|transport/v2ray/transport.go|M +20/−6|NewClientTransport|同 2c29684c3 ≈2c29684c3|同路径|
|2116 ca6c6e3b7|transport/v2rayxhttp/conn.go|M +29/−220|dialStreamUp,stop,outboundErr,newStreamConn,setupReader…|改 b20532b31 ≈3bf45e6b9|FIX-02 同路径|
|2116 ca6c6e3b7|transport/v2rayxhttp/late_reader.go|A +83/−0|init,setupReader,closeReader,Read|改 de7d7db07 ≈3bf45e6b9|FIX-02 transport/v2rayxhttp/conn.go|
|2116 ca6c6e3b7|transport/v2rayxhttp/packetup.go|M +8/−68|newPacketConn,setupReader,Read,abort,drain|改 b20532b31 ≈3bf45e6b9|FIX-02 transport/v2rayxhttp/conn.go|
|2117 b20532b31|transport/v2rayxhttp/client.go|M +19/−28|NewClient,dialMode,Close,baseURL,newRequest|改 7a4f7df11 ≈b662775e3|FIX-02 同路径|
|2117 b20532b31|transport/v2rayxhttp/conn.go|M +5/−22|abortRaise,dialStreamOne,dialStreamUp,dialPacketUp|改 846dd8371 ≈b662775e3|FIX-02 同路径|
|2117 b20532b31|transport/v2rayxhttp/packetup.go|M +1/−5|post|改 258a6d620 ≈b662775e3|FIX-02 transport/v2rayxhttp/conn.go|
|2117 b20532b31|transport/v2rayxhttp/xmux.go|M +6/−12|acquireContext,get|改 846dd8371 ≈b662775e3|FIX-02 同路径|
|2118 7a4f7df11|transport/v2rayxhttp/client.go|M +12/−11|NewClient|改 846dd8371 ≈3d6599f84|FIX-02 同路径|
|2118 7a4f7df11|transport/v2rayxhttp/meta.go|M +6/−3|normalizeMeta|同 3d6599f84 ≈3d6599f84|FIX-02 同路径|
|2119 846dd8371|option/v2ray_xhttp.go|M +6/−8|NoGRPCHeader|同 4313b16ff ≈4313b16ff|同路径|
|2119 846dd8371|transport/v2rayxhttp/client.go|M +7/−7|NewClient|改 f085786d2 ≈4313b16ff|FIX-02 同路径|
|2119 846dd8371|transport/v2rayxhttp/conn.go|M +6/−8|transportContext,dialStreamUp,dialPacketUp|改 dbf9fa1ff ≈4313b16ff|FIX-02 同路径|
|2119 846dd8371|transport/v2rayxhttp/xmux.go|M +1/−1|getOpenUsage|改 dbf9fa1ff ≈4313b16ff|FIX-02 同路径|
|2121 258a6d620|transport/v2rayxhttp/packetup.go|M +137/−18|newPacketConn,releaseWhenIdle,setupReader,readLoop,nextPostDelay…|改 dbf9fa1ff ≈441810cea|FIX-02 transport/v2rayxhttp/conn.go|
|2122 8698061af|transport/wireguard/device_awg.go|M +8/−14|awgIpcLines|改 d75d014dc ≈55d2f6d01|ARCH-01/FIX-01 同路径|
|2122 8698061af|transport/wireguard/masque_awg.go|M +7/−28|masqueI1,masqueI1I2|同 55d2f6d01 ≈55d2f6d01|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2122 8698061af|transport/wireguard/quic_initial_awg.go|M +0/−15|pickTotalLen,masqueQUICInitialCPS|同 55d2f6d01 ≈55d2f6d01|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2123 d75d014dc|option/wireguard_awg.go|M +21/−0|Spec,SpecMax|改 e0e2d26c2 ≈2a0926a94|ARCH-01/FIX-01 同路径|
|2123 d75d014dc|transport/wireguard/device_awg.go|M +82/−15|awgIpcLines,awgHeaderProtectionKeyHex,validateJunk,validateSizes,awgSizeWarnings…|改 b7cc4b827|ARCH-01/FIX-01 同路径|
|2123 d75d014dc|transport/wireguard/device_stub_awg.go|M +7/−1|awgIpcLines,awgDecoyFunc,warnAWGSizes|改 b7cc4b827 ≈2a0926a94|ARCH-01/FIX-01 同路径|
|2123 d75d014dc|transport/wireguard/endpoint.go|M +1/−0|NewEndpoint|离 1205d67e3 ≈2a0926a94|ARCH-01/FIX-01 同路径|
|2126 b7f2fa1b6|experimental/cachefile/lost_database_lx.go|A +20/−0|dropPendingWithoutDatabase|同 |JJB-ARCH-07 experimental/cachefile/cache.go|
|2126 b7f2fa1b6|experimental/cachefile/pending.go|M +3/−0|Flush|同 d4906b8c5|JJB-ARCH-07 同路径|
|2128 11bc6e901|option/tls_lx.go|M +6/−6|sniff_guard,method|改 3d63fcd41|未定位|
|2129 f085786d2|transport/v2rayxhttp/client.go|M +2/−2|NewClient|同 414689842 ≈7c7fe3448|FIX-02 同路径|
|2129 f085786d2|transport/v2rayxhttp/sniff_guard_lx.go|M +32/−0|sniffGuardRequestContext,newSniffGuardTLSDialer,DialTLSContext|同 7c7fe3448 ≈7c7fe3448|FIX-02 transport/v2rayxhttp/conn.go|
|2130 27b497110|lxd/apply.go|M +27/−12|announceFatal,resourceReferenced,referencesResource|同 01c9a4f44 ≈01c9a4f44|未定位|
|2131 158710647|cmd/sing-box/cmd_lxd_lx.go|M +2/−4|clientConnection,printServiceSummary|改 7a5944396 ≈a220592a3|未定位|
|2131 158710647|lxd/localclient.go|M +11/−0|NewLocalClient,LocalAddress|同 a220592a3 ≈a220592a3|未定位|
|2132 31f34f24b|lxd/daemon.go|M +1/−0|Run|改 ae07e67ee ≈e0cb7efc0|未定位|
|2132 31f34f24b|lxd/scm_windows.go|M +9/−6|stopAndWait,start,waitState|同 e0cb7efc0 ≈e0cb7efc0|未定位|
|2132 31f34f24b|lxd/svcrun_other.go|M +6/−0|RunService,exitDaemon|同 e0cb7efc0 ≈e0cb7efc0|未定位|
|2132 31f34f24b|lxd/svcrun_windows.go|M +81/−19|RunService,exitDaemon,Execute,stop|同 e0cb7efc0 ≈e0cb7efc0|未定位|
|2133 bb98e26ee|lxd/service_darwin.go|M +28/−3|userScope,launchdUserID,InstallServiceCopy,uninstall|改 399e6265e ≈6511e6efa|未定位|
|2133 bb98e26ee|lxd/service_hooks_other.go|M +12/−1|PrepareServiceHome,checkUserScope|同 6511e6efa ≈6511e6efa|未定位|
|2134 a08e8c12f|lxd/tlsca.go|M +33/−21|generateIdentity,loadOrCreateServerIdentity|改 133d2fec8 ≈a60ea031d|未定位|
|2135 ae07e67ee|lxd/clients.go|M +58/−0|enroll,remove,openStream,cutRevokedLocked,isTrusted…|同 d5b540d34 ≈d5b540d34|未定位|
|2135 ae07e67ee|lxd/daemon.go|M +13/−3|Run|改 692f6f3fe ≈d5b540d34|未定位|
|2136 692f6f3fe|lxd/daemon.go|M +16/−2|shutdown|改 4ec7bb8eb ≈215695e9c|未定位|
|2137 3b33f6a3f|lxd/service_linux.go|M +3/−25|printRecipe,shellArg|改 bacf32521|未定位|
|2137 3b33f6a3f|lxd/service_recipe.go|A +42/−0|daemonHomeRecipe,shellArg|同 50dc45675 ≈50dc45675|未定位|
|2138 0260fb79f|lxd/admin.go|M +6/−1|handleEnroll|改 aeb650344 ≈c0c49bf35|未定位|
|2139 499dd2b72|lxd/resources.go|M +4/−24|pathOf|同 25965cba7 ≈25965cba7|未定位|
|2140 aeb650344|lxd/admin.go|M +5/−4|handleHostInterfaces,handleStatus|同 c0c49bf35 ≈35d4cfea1|未定位|
|2141 4fc35993b|lxd/hostinfo.go|M +10/−3|Interfaces,buildInterfacesLocked|同 76c5fc82a ≈76c5fc82a|未定位|
|2143 58d902988|scripts-lx/openwrt/lxd-openwrt-setup-ru.sh|M +1/−1||改 bacf32521|未定位|
|2143 58d902988|scripts-lx/openwrt/lxd-openwrt-setup.sh|M +1/−1||改 bacf32521|未定位|
|2144 ad6f3b67f|lxd/clientinfo.go|M +2/−1|invalidate|同 75218977a ≈75218977a|未定位|
|2145 133d2fec8|lxd/tlsca.go|M +45/−13|generateIdentity,loadOrCreateServerIdentity,keyOfAnotherCert|同 a60ea031d ≈a05c1dbeb|未定位|
|2147 399e6265e|lxd/service_darwin.go|M +19/−7|newServiceEnv,launchctlLoad,buildPlist|改 64b90354e ≈820886c7f|未定位|
|2148 bacf32521|lxd/close_deadline.go|M +7/−0|templates,exit,budget|改 64b90354e ≈017b10ac6|未定位|
|2148 bacf32521|lxd/service_linux.go|M +3/−1||同 50dc45675 ≈017b10ac6|未定位|
|2148 bacf32521|scripts-lx/openwrt/lxd-openwrt-setup-ru.sh|M +4/−3||改 6b69bbf83 ≈017b10ac6|未定位|
|2148 bacf32521|scripts-lx/openwrt/lxd-openwrt-setup.sh|M +4/−3||改 6b69bbf83 ≈017b10ac6|未定位|
|2149 31effd5ee|lxd/update.go|M +96/−12|packedWithUPX,extractBinary,writeFileFrom,createBinary,makeExecutable…|改 7a5944396 ≈8819cf58d|未定位|
|2149 31effd5ee|lxd/update_lowspace.go|M +59/−21|runLowSpaceUpdate,createStageDir,removeStageLeftovers,finishLowSpaceUpdate,gzipFile…|同 8819cf58d ≈8819cf58d|未定位|
|2150 7a5944396|cmd/sing-box/cmd_lxd_lx.go|M +6/−6|LXD_STATE_DIR,UpdateStateDir,Flags,Changed|改 31512df3f ≈b2e8b55b4|未定位|
|2150 7a5944396|lxd/update.go|M +49/−0|runUpdate,Update,UpdateStateDir,checkUpdateStateDir|改 31512df3f ≈b2e8b55b4|未定位|
|2151 31512df3f|cmd/sing-box/cmd_lxd_lx.go|M +4/−1|init|改 7ee2c850f ≈cddf0b5a0|未定位|
|2151 31512df3f|lxd/update.go|M +112/−33|refreshInstallMarker,latestReleaseTag,sameLine,lineName,lineReleaseTag…|改 7ee2c850f ≈cddf0b5a0|未定位|
|2152 0713de918|lxd/hooks.go|M +30/−7|record,configured,hookStubBefore20261222,renderHookStub|改 4ec7bb8eb ≈9ff87acb7|未定位|
|2153 4ec7bb8eb|lxd/commands.go|M +172/−36|validateCommands,newCommandRunner,checkOutcomeDir,commandsUnavailable,checkOutcomeFolders…|改 8dd1620c9 ≈df91395b7|未定位|
|2153 4ec7bb8eb|lxd/commands_process_darwin.go|A +20/−0|processStamp|同 df91395b7 ≈df91395b7|未定位|
|2153 4ec7bb8eb|lxd/commands_process_linux.go|A +30/−0|processStamp|同 df91395b7 ≈df91395b7|未定位|
|2153 4ec7bb8eb|lxd/commands_process_other.go|A +6/−0|processStamp|同 df91395b7 ≈df91395b7|未定位|
|2153 4ec7bb8eb|lxd/commands_unix.go|M +64/−7|spawnDetached,systemdScope|同 df91395b7 ≈df91395b7|未定位|
|2153 4ec7bb8eb|lxd/commands_windows.go|M +5/−2|spawnDetached,processStamp|同 df91395b7 ≈df91395b7|未定位|
|2153 4ec7bb8eb|lxd/daemon.go|M +1/−0|Run|改 0ae2b66ea ≈df91395b7|未定位|
|2153 4ec7bb8eb|lxd/hooks.go|M +18/−8|newHookRunner,hookLogDir,logTrusted,fire|同 9ff87acb7 ≈df91395b7|未定位|
|2153 4ec7bb8eb|lxd/hooks_unix.go|M +6/−2|file,output,OpenFile|同 df91395b7 ≈df91395b7|未定位|
|2153 4ec7bb8eb|lxd/pathgate.go|M +6/−0||同 df91395b7 ≈df91395b7|未定位|
|2154 0ae2b66ea|common/lxtailscale/lxtailscale.go|A +28/−0|SetCheckStateDirectory,CheckStateDirectory|同 a87f468c9 ≈a87f468c9|FIX-08 protocol/tailscale/endpoint.go|
|2154 0ae2b66ea|lxd/daemon.go|M +3/−0|Run|同 e0cb7efc0 ≈a87f468c9|未定位|
|2154 0ae2b66ea|lxd/tailscale_path.go|M +51/−2|checkTaildropFolder,foreignStateDir,foreignStateDirMissing,prepareNodeDirs|同 a87f468c9 ≈a87f468c9|FIX-08 protocol/tailscale/endpoint.go|
|2154 0ae2b66ea|protocol/tailscale/start_failure_lx.go|M +10/−1|startStageLx|改 b7cc4b827 ≈a87f468c9|FIX-08 protocol/tailscale/endpoint.go|
|2155 dd9bb553f|lxd/corelog.go|M +0/−12|coreLogPath,coreLogOutput|同 2e1e8a369 ≈2e1e8a369|未定位|
|2155 dd9bb553f|lxd/trustdir.go|M +0/−7|statFile,errTrust|同 2e1e8a369 ≈2e1e8a369|未定位|
|2157 7ee2c850f|cmd/sing-box/cmd_lxd_lx.go|M +4/−3|init|改 1d146fb2d ≈2f026613b|未定位|
|2157 7ee2c850f|lxd/update.go|M +37/−55|refreshInstallMarker,lineName,lineReleaseTag,lineReleaseOnPage,fetchText…|改 1d146fb2d ≈2f026613b|未定位|
|2158 1d146fb2d|cmd/sing-box/cmd_lxd_lx.go|M +4/−3||改 a220592a3 ≈77f5cb80e|未定位|
|2158 1d146fb2d|lxd/daemonconfig.go|M +4/−0|〔略〕|同 77f5cb80e ≈77f5cb80e|未定位|
|2158 1d146fb2d|lxd/update.go|M +37/−14|waitForCore,probeClient,coreProbe,UpdateStateDir,isDirectory…|同 8819cf58d ≈77f5cb80e|未定位|
|2160 64b90354e|lxd/close_deadline.go|M +5/−4|procd,launchd,exit,budget|同 017b10ac6 ≈082d3a434|未定位|
|2160 64b90354e|lxd/service_darwin.go|M +1/−1|newServiceEnv|同 6511e6efa ≈082d3a434|未定位|
|2162 2b87eddb1|option/group.go|M +1/−1||改 38cab3be5 ≈6cab9314b|同路径|
|2163 99894e209|protocol/group/urltest_complaint_lx.go|M +11/−12|complainAll|同 048738da1 ≈048738da1|JJB-ARCH-03 protocol/group/selector.go|
|2163 99894e209|protocol/group/urltest_hold_lx.go|M +3/−3|holdCheck|改 7d46d1726 ≈048738da1|JJB-ARCH-03 protocol/group/selector.go|
|2163 99894e209|protocol/group/urltest_hooks_lx.go|M +5/−1|startLx,afterTestLx|改 847ce4da2 ≈048738da1|JJB-ARCH-03 protocol/group/selector.go|
|2163 99894e209|protocol/group/urltest_ordered_lx.go|M +3/−1|settle|同 048738da1 ≈048738da1|JJB-ARCH-03 protocol/group/selector.go|
|2163 99894e209|protocol/group/urltest_penalty_lx.go|M +1/−1|leaveBad|改 75b715838 ≈048738da1|JJB-ARCH-03 protocol/group/selector.go|
|2163 99894e209|protocol/group/urltest_policy_lx.go|M +4/−3|mode|同 048738da1 ≈048738da1|JJB-ARCH-03 protocol/group/selector.go|
|2163 99894e209|protocol/group/urltest_rr_heal_lx.go|M +8/−1|rrHasCandidate|改 847ce4da2 ≈048738da1|JJB-ARCH-03 protocol/group/selector.go|
|2163 99894e209|protocol/group/urltest_rr_run_lx.go|M +8/−4|leafAnswered,rrBatchBegin|改 7d46d1726 ≈048738da1|JJB-ARCH-03 protocol/group/selector.go|
|2163 99894e209|protocol/group/urltest_runs_lx.go|M +111/−35|answers,withRunSignalsLx,runSignalsLx,runContext,runLx…|改 a932cb2f0 ≈048738da1|JJB-ARCH-03 protocol/group/selector.go|
|2163 99894e209|protocol/group/urltest_urgent_lx.go|M +8/−3|wait|改 75b715838 ≈048738da1|JJB-ARCH-03 protocol/group/selector.go|
|2164 847ce4da2|protocol/group/urltest_hooks_lx.go|M +3/−2|probeGatedLx|改 7d46d1726 ≈0f79036d5|JJB-ARCH-03 protocol/group/selector.go|
|2164 847ce4da2|protocol/group/urltest_rr_heal_lx.go|M +1/−1||改 a932cb2f0 ≈0f79036d5|JJB-ARCH-03 protocol/group/selector.go|
|2164 847ce4da2|protocol/group/urltest_rr_queue_lx.go|M +1/−1||同 0f79036d5 ≈0f79036d5|JJB-ARCH-03 protocol/group/selector.go|
|2164 847ce4da2|protocol/group/urltest_rr_shift_lx.go|M +1/−1||同 0f79036d5 ≈0f79036d5|JJB-ARCH-03 protocol/group/selector.go|
|2164 847ce4da2|protocol/group/urltest_rr_track_lx.go|M +2/−2||同 0f79036d5 ≈0f79036d5|JJB-ARCH-03 protocol/group/selector.go|
|2165 75b715838|protocol/group/urltest_penalty_lx.go|M +6/−34|penalize|同 048738da1 ≈1e132dbde|JJB-ARCH-03 protocol/group/selector.go|
|2165 75b715838|protocol/group/urltest_urgent_lx.go|M +21/−8|state,leaveSelected,reselectLost|改 4e1e6e3e7 ≈1e132dbde|JJB-ARCH-03 protocol/group/selector.go|
|2166 a932cb2f0|protocol/group/urltest_rr_heal_lx.go|M +2/−13|rrProbeNode|同 048738da1 ≈70322a19e|JJB-ARCH-03 protocol/group/selector.go|
|2166 a932cb2f0|protocol/group/urltest_runs_lx.go|M +19/−13|goRequestLx,probeOnceLx|改 4e1e6e3e7 ≈70322a19e|JJB-ARCH-03 protocol/group/selector.go|
|2167 00f6957ff|protocol/group/urltest_rr_firstbyte_lx.go|M +12/−5|set,await,wrote|同 933e12395 ≈933e12395|JJB-ARCH-03 protocol/group/selector.go|
|2167 00f6957ff|protocol/group/urltest_rr_udp_lx.go|M +1/−5|sent|同 933e12395 ≈933e12395|JJB-ARCH-03 protocol/group/selector.go|
|2169 4e1e6e3e7|protocol/group/urltest_runs_lx.go|M +12/−3|runLx,end,noteSignals|改 7d46d1726 ≈d8b3f2c2c|JJB-ARCH-03 protocol/group/selector.go|
|2169 4e1e6e3e7|protocol/group/urltest_urgent_lx.go|M +1/−3|networkChangedLx|改 7d46d1726 ≈d8b3f2c2c|JJB-ARCH-03 protocol/group/selector.go|
|2170 9419bace3|service/oomkiller/runtime_limit_lx.go|M +7/−4|nextStateRuntimeLimit,resetDueRuntimeLimit|同 5d9a9b595 ≈5d9a9b595|未定位|
|2171 75e931e05|daemon/probe_transport_lx.go|A +65/−0|newProbeTransport|同 e6a55c597 ≈e6a55c597|MEM-07 daemon/started_service.go|
|2171 75e931e05|daemon/started_service_command_lx.go|M +6/−40|GetURLViaOutbound|改 95fb8c1f3 ≈e6a55c597|MEM-07 daemon/started_service.go|
|2171 75e931e05|daemon/started_service_conntest_lx.go|M +8/−28|waitRouteClosed,runHTTP|改 c59985e6a ≈e6a55c597|MEM-07 daemon/started_service.go|
|2172 c59985e6a|daemon/started_service_conntest_lx.go|M +9/−5|StartConnectionTest,observe|改 90ced2d38 ≈1d689f959|MEM-07 daemon/started_service.go|
|2172 c59985e6a|daemon/started_service_stun_lx.go|M +10/−8|startSTUNTestLx|改 eb2b99ce0 ≈1d689f959|MEM-07 daemon/started_service.go|
|2172 c59985e6a|daemon/stream_stall_lx.go|A +68/−0|Send,stalled,runGuardedStream|改 112da52a9 ≈1d689f959|MEM-07 daemon/started_service.go|
|2173 eb2b99ce0|common/lxtrace/probe_inbound_lx.go|A +19/−0|IsProbeInbound|同 6de675a78 ≈6de675a78|未定位|
|2173 eb2b99ce0|common/trafficcontrol/rule_traffic_lx.go|M +9/−1|RuleTrafficLx|同 6de675a78 ≈6de675a78|未定位|
|2173 eb2b99ce0|daemon/conntest_lx.go|M +1/−1||改 6b10b9b3e ≈6de675a78|MEM-07 daemon/started_service.go|
|2173 eb2b99ce0|daemon/started_service_nq_lx.go|M +1/−1||改 112da52a9 ≈6de675a78|MEM-07 daemon/started_service.go|
|2173 eb2b99ce0|daemon/started_service_stun_lx.go|M +1/−1||同 1d689f959 ≈6de675a78|MEM-07 daemon/started_service.go|
|2174 90ced2d38|common/lxtrace/findings_lx.go|M +7/−9|findIPRulesNotEvaluated,selectedRuleIndex|同 6b9189606 ≈6b9189606|未定位|
|2174 90ced2d38|common/lxtrace/findings_stub.go|M +0/−1||同 6b9189606 ≈6b9189606|未定位|
|2174 90ced2d38|common/lxtrace/trace_lx.go|M +75/−8|rootCause,String,action,RuleMatched,AttrRefusedRule…|改 6b9189606 ≈6b9189606|未定位|
|2174 90ced2d38|common/lxtrace/trace_stub.go|M +4/−0|Routed,RuleMatched,AttrRefusedRule|同 6b9189606 ≈6b9189606|未定位|
|2174 90ced2d38|daemon/started_service_conntest_lx.go|M +4/−7|recordRouteError,connectionTestTUNs,connectionTestRouteRules|改 6b10b9b3e ≈6b9189606|MEM-07 daemon/started_service.go|
|2174 90ced2d38|route/rule_hits_lx.go|M +10/−2|initRuleHits|同 6b9189606 ≈6b9189606|JJB-ARCH-03 route/route.go|
|2175 6b10b9b3e|daemon/conntest_config_lx.go|A +79/−0|conntestOptionsLx,multiplexedLx|同 c74cc1e67 ≈c74cc1e67|MEM-07 daemon/started_service.go|
|2175 6b10b9b3e|daemon/conntest_lx.go|M +2/−39|resolveNode,multiplexed,synthesizeAfterDial|改 6de675a78 ≈c74cc1e67|MEM-07 daemon/started_service.go|
|2175 6b10b9b3e|daemon/instance.go|M +2/−0||改 071056b98 ≈c74cc1e67|MEM-07 同路径|
|2175 6b10b9b3e|daemon/instance_command_lx_stub.go|M +3/−0|captureRunningConfig|同 c74cc1e67 ≈c74cc1e67|MEM-07 daemon/started_service.go|
|2175 6b10b9b3e|daemon/started_service_conntest_lx.go|M +3/−10|findingState|改 e6a55c597 ≈c74cc1e67|MEM-07 daemon/started_service.go|
|2176 b2177a7f3|common/dnstrack/manager.go|M +1/−1||同 58dc57d99 ≈58dc57d99|未定位|
|2177 51c2a0653|cmd/sing-box/cmd_api_peers_lx.go|M +14/−7|runAPIPeers,wireGuardEndpointTags|同 f7f5f3666 ≈f7f5f3666|未定位|
|2177 51c2a0653|cmd/sing-box/cmd_api_tailscale_peers_lx.go|M +1/−0|Flags,StringVar|同 f7f5f3666 ≈f7f5f3666|FIX-08 protocol/tailscale/endpoint.go|
|2178 95fb8c1f3|cmd/sing-box/cmd_api_group_pool_lx.go|M +3/−3|runAPIGroupPool|同 9e33a3e73 ≈9e33a3e73|未定位|
|2178 95fb8c1f3|daemon/started_service_actual_lx.go|M +1/−1|group|同 9e33a3e73 ≈9e33a3e73|MEM-07 daemon/started_service.go|
|2178 95fb8c1f3|daemon/started_service_command_lx.go|M +4/−4|GetOutbounds|同 e6a55c597 ≈9e33a3e73|MEM-07 daemon/started_service.go|
|2178 95fb8c1f3|experimental/libbox/command_client_command_lx.go|M +6/−6|GetPool|同 9e33a3e73|MEM-07 experimental/libbox/command_server.go|
|2179 773d96778|experimental/libbox/command_connections.go|M +14/−0|ApplyEvents,Query|改 276c81fc9|MEM-07 同路径|
|2181 8ea32ec20|daemon/started_service.go|M +8/−2|SubscribeStatus|改 112da52a9 ≈e0dee8a67|MEM-07 同路径|
|2181 8ea32ec20|daemon/status_traffic_lx.go|A +27/−0|readStatusTrafficLx,trafficManagerLx|同 e0dee8a67 ≈e0dee8a67|MEM-07 daemon/started_service.go|
|2183 112da52a9|daemon/started_service.go|M +5/−0|StartNetworkQualityTest|改 e4ae5cc64 ≈1427c942b|MEM-07 同路径|
|2183 112da52a9|daemon/started_service_nq_lx.go|M +12/−0|guardNetworkQualityTestLx|同 6de675a78 ≈1427c942b|MEM-07 daemon/started_service.go|
|2183 112da52a9|daemon/started_service_nq_lx_stub.go|M +4/−0|guardNetworkQualityTestLx|同 1427c942b ≈1427c942b|MEM-07 daemon/started_service.go|
|2183 112da52a9|daemon/stream_stall_lx.go|M +7/−2|Lock,Unlock|同 1d689f959 ≈1427c942b|MEM-07 daemon/started_service.go|
|2185 e0f0b6615|protocol/wireguard/endpoint.go|M +9/−9|NewEndpoint,SuspendIfIdle,TeardownIfSlept|改 253d4ac62 ≈5d9f4bdf1|ARCH-01/FIX-01 同路径|
|2185 e0f0b6615|protocol/wireguard/endpoint_lazy_lx.go|M +24/−14|budgetRegister,fallAsleepLocked,TeardownForBudget|改 b7cc4b827 ≈5d9f4bdf1|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2185 e0f0b6615|protocol/wireguard/endpoint_toggle_lx.go|M +4/−5|SetEnabled|改 b7cc4b827 ≈5d9f4bdf1|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2186 1205d67e3|transport/wireguard/endpoint.go|M +6/−0|Teardown|离 81eb81139|ARCH-01/FIX-01 同路径|
|2187 744fa75f6|box_lx_tools_endpoint.go|M +15/−11|startToolsEndpoint,toolsEndpointChain|改 94c9cdf34 ≈f9e4d2012|未定位|
|2190 5c1778b0a|transport/wireguard/endpoint_quiesce_lx.go|M +1/−2||离 b7cc4b827|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2192 1a7092ed7|transport/trusttunnel/client.go|M +60/−16|openStream,roundTrip,probeStale,check,silentFor…|改 119ab7b0d ≈7ca56b977|FIX-03 同路径|
|2192 1a7092ed7|transport/trusttunnel/errors.go|M +7/−0|isStreamClosed,isStreamReset|同 7ca56b977 ≈7ca56b977|FIX-03 同路径|
|2192 1a7092ed7|transport/trusttunnel/errors_quic.go|M +7/−0|quicStreamClosedError,isQUICStreamReset|同 7ca56b977 ≈7ca56b977|FIX-03 同路径|
|2192 1a7092ed7|transport/trusttunnel/errors_quic_stub.go|M +4/−0|quicStreamClosedError,isQUICStreamReset|同 7ca56b977 ≈7ca56b977|FIX-03 同路径|
|2193 119ab7b0d|transport/trusttunnel/client.go|M +102/−27|NewClient,Check,drop,retryable,liveSession…|改 74d3b04d3 ≈c26b4e511|FIX-03 同路径|
|2194 78ed00a64|transport/trusttunnel/service_udp.go|M +32/−0|dispatch,idlestLocked,markActivity,WritePacket|改 639b54ffb ≈fefc5e5ea|FIX-03 同路径|
|2196 7b8f01966|transport/trusttunnel/auth.go|M +26/−5|BasicAuthorization,update|同 82a3500e8 ≈82a3500e8|FIX-03 同路径|
|2196 7b8f01966|transport/trusttunnel/service.go|M +1/−1|ServeHTTP|改 639b54ffb ≈82a3500e8|FIX-03 同路径|
|2197 74d3b04d3|protocol/trusttunnel/outbound.go|M +1/−0|NewOutbound|同 6fab042ce ≈6fab042ce|FIX-03 同路径|
|2197 74d3b04d3|transport/trusttunnel/client.go|M +9/−0|NewClient|改 726a9bc64 ≈6fab042ce|FIX-03 同路径|
|2197 74d3b04d3|transport/trusttunnel/client_http2.go|M +1/−4|connectHTTP2|同 6fab042ce ≈6fab042ce|FIX-03 同路径|
|2198 726a9bc64|protocol/trusttunnel/inbound.go|M +1/−4|Start|同 6ba2fe67d ≈6ba2fe67d|FIX-03 同路径|
|2198 726a9bc64|transport/trusttunnel/client.go|M +1/−1|NewClient|改 639b54ffb ≈6ba2fe67d|FIX-03 同路径|
|2198 726a9bc64|transport/trusttunnel/client_quic.go|M +2/−1|half|改 23f340f90 ≈6ba2fe67d|FIX-03 同路径|
|2198 726a9bc64|transport/trusttunnel/client_quic_stub.go|M +2/−1|half|同 6ba2fe67d ≈6ba2fe67d|FIX-03 同路径|
|2200 241bca639|protocol/vless/encryption/client.go|M +0/−4|Init,IsFullRandomXorMode|同 ba68cfdfe ≈ba68cfdfe|同路径|
|2200 241bca639|protocol/vless/encryption/common.go|M +0/−9|Upstream,IsEncryptionLayer|同 ba68cfdfe ≈ba68cfdfe|同路径|
|2200 241bca639|protocol/vless/encryption/xor.go|M +0/−4|Upstream,IsEncryptionLayer|同 ba68cfdfe ≈ba68cfdfe|同路径|
|2201 5db37f58c|common/tls/reality_client.go|M +15/−14|prepareClientHello|改 3d63fcd41|LXPORT-04 同路径|
|2202 3d63fcd41|common/tls/reality_client.go|M +2/−2|prepareClientHello|同 5fec816f2 ≈405afab8d|LXPORT-04 同路径|
|2202 3d63fcd41|option/tls_lx.go|M +6/−5|sniff_guard,method|同 405afab8d|未定位|
|2203 639b54ffb|transport/trusttunnel/client.go|M +23/−7|drop,openStream,probeStale,getSession,getSessionAgain…|同 7ca56b977 ≈693e8c7b7|FIX-03 同路径|
|2203 639b54ffb|transport/trusttunnel/service.go|M +1/−1|serveHTTP2|改 b0fdbe95d ≈693e8c7b7|FIX-03 同路径|
|2203 639b54ffb|transport/trusttunnel/service_quic.go|M +1/−1|ServeQUIC|同 693e8c7b7 ≈693e8c7b7|FIX-03 同路径|
|2203 639b54ffb|transport/trusttunnel/service_udp.go|M +55/−22|contextWithUDPFlows,newUDPFlowTable,add,remove,serveUDP…|同 fefc5e5ea ≈693e8c7b7|FIX-03 同路径|
|2207 b0fdbe95d|transport/trusttunnel/service.go|M +1/−1|ServeHTTP|同 82a3500e8 ≈9e5aa186e|FIX-03 同路径|
|2208 23f340f90|transport/trusttunnel/client_quic.go|M +30/−2|roundTrip,Write,close|同 6ba2fe67d ≈8ae6f5e00|FIX-03 同路径|
|2214 025f15f9c|constant/proxy.go|M +0/−31||改 0dc59c075 ≈91dd1c682|同路径|
|2214 025f15f9c|constant/urltest_lx.go|A +36/−0|list,const,mode,fails,decoder|同 91dd1c682 ≈91dd1c682|未定位|
|2215 135d6a1b0|experimental/libbox/report.go|M +0/−88|chownReport,pruneReports,reportDirSize|改 5529ea58e ≈0cb5f16b9|MEM-07 同路径|
|2215 135d6a1b0|experimental/libbox/report_prune_lx.go|A +96/−0|pruneReports,reportDirSize|同 0cb5f16b9 ≈0cb5f16b9|MEM-07 experimental/libbox/command_server.go|
|2216 3d03e63dc|dns/client_log.go|M +0/−141|emitQueryEvent,emitFailedQuery,processInfoFromContext,answersFromMessage|同 07737595b ≈07737595b|JJB-ARCH-05 同路径|
|2216 3d03e63dc|dns/client_log_lx.go|A +155/−0|emitQueryEvent,emitFailedQuery,processInfoFromContext,answersFromMessage|同 07737595b ≈07737595b|JJB-ARCH-05 dns/router.go|
|2217 81eb81139|transport/wireguard/endpoint.go|M +0/−152|Initialize,Teardown,Rebuild,TornDown,Close…|离 3d46aa2e2|ARCH-01/FIX-01 同路径|
|2217 81eb81139|transport/wireguard/endpoint_lazy_lx.go|M +58/−0|Inet4Address,Teardown,Rebuild,TornDown|离 b7cc4b827|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2217 81eb81139|transport/wireguard/endpoint_suspended_lx.go|M +93/−0|wakeLx,Suspend,Resume,ActiveTCPFlows,TransferTotals|离 7fd778960|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2218 253d4ac62|protocol/wireguard/endpoint.go|M +0/−235|Start,stampActivity,IdleSince,SuspendIfIdle,SleepSince…|改 8d035c948|ARCH-01/FIX-01 同路径|
|2218 253d4ac62|protocol/wireguard/endpoint_idle_lx.go|A +242/−0|stampActivity,IdleSince,SuspendIfIdle,SleepSince,TeardownIfSlept…|改 b7cc4b827|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2219 3d46aa2e2|transport/wireguard/endpoint.go|M +1/−32|NewEndpoint|离 7fd778960 ≈600a457c0|ARCH-01/FIX-01 同路径|
|2219 3d46aa2e2|transport/wireguard/endpoint_awg_mtu_lx.go|A +44/−0|awgMTU|改 ee183d97d ≈600a457c0|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2220 2d369bfa7|common/lxmtu/map.go|D +0/−192|AlignMap,alignMapTunnel,mapPadding,mapCarriesIPv6,prefixIs6…|离 2c57714e9|未定位|
|2220 2d369bfa7|common/lxmtu/mode.go|M +0/−16|String,ChainReason|改 7522d773e ≈2c57714e9|未定位|
|2222 7fd778960|transport/wireguard/endpoint.go|M +0/−19|SetResumeErrHookForTest,BindUpdate,RebindIfSessionStale|离 eed15eaa5|ARCH-01/FIX-01 同路径|
|2222 7fd778960|transport/wireguard/endpoint_suspended_lx.go|M +19/−0|TransferTotals,SetResumeErrHookForTest,RebindIfSessionStale|离 da5350fd2|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2223 da5350fd2|transport/wireguard/endpoint_suspended_lx.go|M +9/−7|wakeLx|离 b7cc4b827|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2228 8dd1620c9|lxd/commands.go|M +29/−13|view,exitCode|同 df91395b7 ≈59006682a|未定位|
|2230 dbf9fa1ff|transport/v2rayxhttp/conn.go|M +3/−1|dialPacketUp|同 b4e52a2df ≈7e7b9f9d6|FIX-02 同路径|
|2230 dbf9fa1ff|transport/v2rayxhttp/packetup.go|M +73/−141|newPacketConn,releaseWhenIdle,readLoop,nextPostDelay,Close…|改 de7d7db07 ≈7e7b9f9d6|FIX-02 transport/v2rayxhttp/conn.go|
|2230 dbf9fa1ff|transport/v2rayxhttp/xmux.go|M +9/−0|roundTrip,dead|同 414689842 ≈7e7b9f9d6|FIX-02 同路径|
|2231 de7d7db07|transport/v2rayxhttp/late_reader.go|M +9/−5|setupReader|同 3bf45e6b9 ≈6fab8be33|FIX-02 transport/v2rayxhttp/conn.go|
|2231 de7d7db07|transport/v2rayxhttp/packetup.go|M +0/−9|releaseWhenIdle,setupReader|同 4eee8c8a6 ≈6fab8be33|FIX-02 transport/v2rayxhttp/conn.go|
|2235 eb8bbce6f|option/endpoint.go|M +0/−6|UnmarshalJSONContext|改 7562c17e6|同路径|
|2235 eb8bbce6f|option/lx.go|M +3/−15|lxWGDefaults,ResolveLX,resolveLXValues|改 8ae61fc6b|未定位|
|2235 eb8bbce6f|option/masque_client_lx.go|M +1/−4|ExpandLXProfile|改 777cc8436|ARCH-03/FIX-07 transport/masque/client.go|
|2235 eb8bbce6f|option/masque_path_probe_lx.go|D +0/−163|UnmarshalJSON,restoreMASQUEPathProbe,MarshalJSON,DescribeSchema,checkMASQUEPathProbeTargets…|离 |ARCH-03/FIX-07 transport/masque/client.go|
|2235 eb8bbce6f|protocol/masque/client.go|M +1/−21|NewClientEndpoint,Start,WaitWriteInboundBuffers,FrontHeadroom|改 272dff826|ARCH-03/FIX-07 同路径|
|2235 eb8bbce6f|protocol/masque/client_mtu_lx.go|M +0/−1|TunnelOpenedLx|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2235 eb8bbce6f|protocol/masque/path_probe_lx.go|D +0/−499|newPathProbeLx,opened,reset,close,cancelLocked…|离 |ARCH-03/FIX-07 transport/masque/client.go|
|2235 eb8bbce6f|protocol/masque/path_probe_size_lx.go|D +0/−58|pathProbeSizesLx|离 |ARCH-03/FIX-07 transport/masque/client.go|
|2235 eb8bbce6f|transport/http/avoid_http3_lx.go|D +0/−21|AvoidHTTP3Lx,AllowHTTP3Lx|离 |FIX-06 transport/http/client.go|
|2235 eb8bbce6f|transport/http/client.go|M +0/−1||改 531918268|FIX-06 同路径|
|2235 eb8bbce6f|transport/http/tunnel_client.go|M +1/−1|OpenTunnel|改 55e0b329e|FIX-06 同路径|
|2235 eb8bbce6f|transport/masque/client_path_probe_lx.go|D +0/−131|ProbeSessionLx,ReopenHTTP2Lx,AllowHTTP3Lx,Context,Addresses…|离 |ARCH-03/FIX-07 transport/masque/client.go|
|2236 272dff826|common/lxmss/lxmss.go|A +100/−0|LowerIPv6,lowerOptions|同 474519739 ≈474519739|未定位|
|2236 272dff826|protocol/masque/client.go|M +2/−0|NewClientEndpoint|改 1c5aaa76e|ARCH-03/FIX-07 同路径|
|2236 272dff826|protocol/masque/path_width_lx.go|A +117/−0|newPathWidthLx,DialContext,Upstream,updateLocked,widened…|改 c67de2509|ARCH-03/FIX-07 transport/masque/client.go|
|2236 272dff826|transport/masque/client.go|M +1/−0|WritePacketBuffers|改 f6fa67011|ARCH-03/FIX-07 同路径|
|2236 272dff826|transport/masque/client_lx.go|M +6/−0|IPv6|改 bbbe40b79|ARCH-03/FIX-07 transport/masque/client.go|
|2236 272dff826|transport/masque/client_mss_lx.go|A +19/−0|limitMSSLx|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2240 c67de2509|protocol/masque/path_width_lx.go|M +6/−6|updateLocked|改 a387c9c6e|ARCH-03/FIX-07 transport/masque/client.go|
|2245 8ae61fc6b|option/lx.go|M +12/−1|lxWGDefaults,resolveLXValues|同 |未定位|
|2246 bbbe40b79|protocol/masque/client_lx.go|M +6/−2|MASQUEOrZero|改 6af683c90|ARCH-03/FIX-07 transport/masque/client.go|
|2246 bbbe40b79|transport/masque/client_datagram_queue_lx.go|A +71/−0|loopDatagramLx,fill,ReceiveDatagram|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2246 bbbe40b79|transport/masque/client_lx.go|M +4/−0||改 f6fa67011|ARCH-03/FIX-07 transport/masque/client.go|
|2247 4bdf60735|transport/masque/session.go|M +1/−1|run|同 93ac25d89|ARCH-03/FIX-07 同路径|
|2254 7d46d1726|adapter/endpoint_ready_lx.go|M +13/−0|instead,EndpointNotReady|同 70c151d91 ≈70c151d91|未定位|
|2254 7d46d1726|protocol/group/urltest.go|M +1/−1|test|改 43fe56a8f|JJB-ARCH-03 同路径|
|2254 7d46d1726|protocol/group/urltest_hold_lx.go|M +1/−0|holdCheck|同 048738da1 ≈70c151d91|JJB-ARCH-03 protocol/group/selector.go|
|2254 7d46d1726|protocol/group/urltest_hooks_lx.go|M +4/−2|testNodes|同 048738da1 ≈70c151d91|JJB-ARCH-03 protocol/group/selector.go|
|2254 7d46d1726|protocol/group/urltest_recheck_lx.go|A +479/−0|due,withRecheckGroupLx,withRecheckRunLx,recheckRunLx,probeRefusedLx…|改 098dc73d1|JJB-ARCH-03 protocol/group/selector.go|
|2254 7d46d1726|protocol/group/urltest_rr_run_lx.go|M +11/−2|withProbeFailed,probeFailedLx,probeFailedMemberLx|改 43fe56a8f|JJB-ARCH-03 protocol/group/selector.go|
|2254 7d46d1726|protocol/group/urltest_runs_lx.go|M +5/−2|runLx,goRequestLx|改 43fe56a8f|JJB-ARCH-03 protocol/group/selector.go|
|2254 7d46d1726|protocol/group/urltest_urgent_lx.go|M +1/−0|networkChangedLx|改 098dc73d1|JJB-ARCH-03 protocol/group/selector.go|
|2254 7d46d1726|protocol/ikev2/tools_ready_lx.go|M +12/−0|WaitEndpointReady,EndpointNotReady|改 ed61bae68|未定位|
|2254 7d46d1726|protocol/masque/tools_ready_lx.go|M +9/−0|WaitEndpointReady,EndpointNotReady|改 1c5aaa76e|ARCH-03/FIX-07 transport/masque/client.go|
|2254 7d46d1726|protocol/openconnect/tools_ready_lx.go|M +15/−0|WaitEndpointReady,EndpointNotReady|改 ed61bae68|未定位|
|2254 7d46d1726|protocol/openvpn/tools_ready_lx.go|M +15/−0|WaitEndpointReady,EndpointNotReady|改 ed61bae68|未定位|
|2254 7d46d1726|protocol/sstp/tools_ready_lx.go|M +12/−0|WaitEndpointReady,EndpointNotReady|改 ed61bae68|未定位|
|2255 43fe56a8f|protocol/group/urltest.go|M +3/−1|URLTestOutbounds,urlTestOutbounds|改 098dc73d1|JJB-ARCH-03 同路径|
|2255 43fe56a8f|protocol/group/urltest_rr_run_lx.go|M +1/−0|probeFailedLx|同 048738da1|JJB-ARCH-03 protocol/group/selector.go|
|2255 43fe56a8f|protocol/group/urltest_runs_lx.go|M +51/−0|probeOnceLx,withFailedTimesLx,noteFailedLx,keepNewerLx|改 098dc73d1|JJB-ARCH-03 protocol/group/selector.go|
|2256 098dc73d1|common/urltest/history_lx.go|M +20/−0|RestoreURLTestHistoryLx,UpdateURLTestHistoryKeepNewerLx|同 70c151d91 ≈70c151d91|未定位|
|2256 098dc73d1|protocol/group/urltest.go|M +1/−1|urlTestOutbounds|改 38cab3be5|JJB-ARCH-03 同路径|
|2256 098dc73d1|protocol/group/urltest_recheck_lx.go|M +21/−4|recheckFailed,signalLocked,clear,runRecheck,recheckRun|同 70c151d91|JJB-ARCH-03 protocol/group/selector.go|
|2256 098dc73d1|protocol/group/urltest_runs_lx.go|M +15/−14|noteSignals,knownSignals,noteFailedLx,keepNewerLx,updateHistoryLx|同 048738da1|JJB-ARCH-03 protocol/group/selector.go|
|2256 098dc73d1|protocol/group/urltest_urgent_lx.go|M +1/−1|networkChangedLx|同 048738da1|JJB-ARCH-03 protocol/group/selector.go|
|2257 f6fa67011|adapter/masque_status_lx.go|A +34/−0|EndpointStateDown,MASQUEStatus|改 d55776ad7|ARCH-03/FIX-07 transport/masque/client.go|
|2257 f6fa67011|cmd/sing-box/cmd_api_masque_lx.go|A +89/−0|init,runAPIMasque,masqueEndpointTags,formatMasqueError|改 ac7f29276|ARCH-03/FIX-07 transport/masque/client.go|
|2257 f6fa67011|daemon/started_service.pb.go|M +311/−137|GetPeers,Reset,String,ProtoMessage,ProtoReflect…|改 ac7f29276|MEM-07 同路径|
|2257 f6fa67011|daemon/started_service_grpc.pb.go|M +45/−2|ClearDNSCache,GetMasqueStatus,_StartedService_ClearDNSCache_Handler,_StartedService_GetMasqueStatus_Handler|改 4db4ea92d|MEM-07 同路径|
|2257 f6fa67011|daemon/started_service_masque_lx.go|A +55/−0|GetMasqueStatus,unixOrZeroLx|改 ac7f29276|ARCH-03/FIX-07 transport/masque/client.go|
|2257 f6fa67011|daemon/started_service_masque_lx_stub.go|A +15/−0|GetMasqueStatus|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2257 f6fa67011|experimental/libbox/command_client_masque_lx.go|A +54/−0|GetMasqueStatus|改 ac7f29276|ARCH-03/FIX-07 transport/masque/client.go|
|2257 f6fa67011|protocol/masque/status_lx.go|A +10/−0|MASQUEStatus|改 c0c22373b|ARCH-03/FIX-07 transport/masque/client.go|
|2257 f6fa67011|transport/http/tunnel_version_lx.go|M +17/−4|HTTP3FailureLx,TunnelVersionLx|同 |FIX-06 transport/http/client.go|
|2257 f6fa67011|transport/masque/client.go|M +2/−0|loop|改 2dbdd1381|ARCH-03/FIX-07 同路径|
|2257 f6fa67011|transport/masque/client_conntest_lx.go|M +3/−0|tunnelOpenedLx|改 1c5aaa76e|ARCH-03/FIX-07 transport/masque/client.go|
|2257 f6fa67011|transport/masque/client_lx.go|M +8/−0|openGuardedLx|改 1c5aaa76e|ARCH-03/FIX-07 transport/masque/client.go|
|2257 f6fa67011|transport/masque/client_status_lx.go|A +96/−0|attemptFailed,http3Failed,openFailedLx,StatusLx,stateLocked|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2259 1c5aaa76e|protocol/masque/client.go|M +1/−1|Start|改 c0c22373b|ARCH-03/FIX-07 同路径|
|2259 1c5aaa76e|protocol/masque/idle_lx.go|M +18/−6|order,waitReadyLx,waitBegin,waitEnd|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2259 1c5aaa76e|protocol/masque/ready_wait_lx.go|A +66/−0|postStartLx,waitReadyLx,waitUpLx|改 2dbdd1381|ARCH-03/FIX-07 transport/masque/client.go|
|2259 1c5aaa76e|protocol/masque/tools_ready_lx.go|M +8/−6|WaitEndpointReady|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2259 1c5aaa76e|transport/http/client_h3.go|M +1/−0|openStream|改 5d6aefde7|FIX-06 同路径|
|2259 1c5aaa76e|transport/http/handshake_lx.go|M +33/−0|handshakeContextH3Lx,WithHTTP3FallbackTimeoutLx,http3FallbackTimeoutLx|改 d482acfef|FIX-06 transport/http/client.go|
|2259 1c5aaa76e|transport/masque/client_conntest_lx.go|M +1/−0||改 2dbdd1381|ARCH-03/FIX-07 transport/masque/client.go|
|2259 1c5aaa76e|transport/masque/client_lx.go|M +1/−0|WithHTTP3FallbackTimeoutLx|改 55e0b329e|ARCH-03/FIX-07 transport/masque/client.go|
|2259 1c5aaa76e|transport/masque/client_ready_lx.go|A +78/−0|MarkStartedLx,UpLx,WaitUpLx|改 2dbdd1381|ARCH-03/FIX-07 transport/masque/client.go|
|2261 2dbdd1381|protocol/masque/ready_wait_lx.go|M +1/−1||同 |ARCH-03/FIX-07 transport/masque/client.go|
|2261 2dbdd1381|transport/masque/client.go|M +1/−1|loop|改 531918268|ARCH-03/FIX-07 同路径|
|2261 2dbdd1381|transport/masque/client_conntest_lx.go|M +3/−0||同 |ARCH-03/FIX-07 transport/masque/client.go|
|2261 2dbdd1381|transport/masque/client_ready_lx.go|M +13/−2|MarkStartedLx,attemptEndedLx,UpLx,WaitUpLx|改 55e0b329e|ARCH-03/FIX-07 transport/masque/client.go|
|2262 ed61bae68|common/lxready/wait.go|A +120/−0|Held,WindowOf,Ready,Wait|同 378d4b2ac ≈378d4b2ac|未定位|
|2262 ed61bae68|protocol/ikev2/client.go|M +3/−0|SetKeepIdleConnections|改 a236f2c5b|同路径|
|2262 ed61bae68|protocol/ikev2/ready_wait_lx.go|A +31/−0|waitUpLx|同 |未定位|
|2262 ed61bae68|protocol/ikev2/tools_ready_lx.go|M +6/−5|WaitEndpointReady|同 |未定位|
|2262 ed61bae68|protocol/openconnect/client.go|M +3/−0|SetKeepIdleConnections|改 8d035c948|同路径|
|2262 ed61bae68|protocol/openconnect/ready_wait_lx.go|A +30/−0|waitUpLx|同 378d4b2ac|未定位|
|2262 ed61bae68|protocol/openconnect/tools_ready_lx.go|M +6/−5|WaitEndpointReady|同 70c151d91|未定位|
|2262 ed61bae68|protocol/openvpn/client.go|M +3/−0|SetKeepIdleConnections|改 8d035c948|同路径|
|2262 ed61bae68|protocol/openvpn/ready_wait_lx.go|A +30/−0|waitUpLx|同 378d4b2ac|未定位|
|2262 ed61bae68|protocol/openvpn/tools_ready_lx.go|M +6/−5|WaitEndpointReady|同 70c151d91|未定位|
|2262 ed61bae68|protocol/sstp/client.go|M +3/−0|SetKeepIdleConnections|同 702e76541|同路径|
|2262 ed61bae68|protocol/sstp/ready_wait_lx.go|A +31/−0|waitUpLx|同 |未定位|
|2262 ed61bae68|protocol/sstp/tools_ready_lx.go|M +6/−5|WaitEndpointReady|同 |未定位|
|2265 ee183d97d|common/lxmtu/graph.go|M +1/−1|tunnelFields|改 7522d773e ≈db0d3d351|未定位|
|2265 ee183d97d|common/lxmtu/table.go|M +11/−3|IsQUICType,TunnelDefaultMTU|同 db0d3d351 ≈db0d3d351|未定位|
|2265 ee183d97d|transport/wireguard/endpoint_awg_mtu_lx.go|M +6/−2|awgMTU|改 b7cc4b827 ≈db0d3d351|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2266 7522d773e|box_lx.go|M +16/−9|expandLXDetour,alignPathMTU,mtuAlignChanges|改 fee36a19a ≈b84217b82|未定位|
|2266 7522d773e|common/lxmtu/graph.go|M +15/−7|Validate,Align,alignOf,alignQUIC|改 da8bed2b4 ≈b84217b82|未定位|
|2266 7522d773e|common/lxmtu/mode.go|M +17/−3|FieldChanged,String|改 5a2174f39 ≈b84217b82|未定位|
|2266 7522d773e|common/lxmtu/parrot.go|A +127/−0|ChromeParrotPacketSize,chromeParrotOptions,alignChromeParrot,chromeParrotWarnings,quicReason…|改 da8bed2b4 ≈b84217b82|未定位|
|2268 da8bed2b4|common/lxmtu/graph.go|M +16/−7|alignOf,alignQUIC|改 b7cc4b827 ≈200ff5197|未定位|
|2268 da8bed2b4|common/lxmtu/obfs.go|A +80/−0|obfsOf,String,quicSizeCeiling,frameWarning|同 200ff5197|未定位|
|2268 da8bed2b4|common/lxmtu/parrot.go|M +10/−7|chromeParrotOptions,alignChromeParrot,chromeParrotWarnings,quicReason|改 5a2174f39 ≈200ff5197|未定位|
|2270 5a2174f39|common/lxmtu/mode.go|M +4/−1|String|同 2c57714e9 ≈d22cc4f74|未定位|
|2270 5a2174f39|common/lxmtu/parrot.go|M +17/−7|chromeParrotOptions,alignChromeParrot,chromeParrotWarnings,chromeParrotWarning|同 b84217b82 ≈d22cc4f74|未定位|
|2273 5d6aefde7|transport/http/client_h3.go|M +4/−1|openStream|改 1172f8899|FIX-06 同路径|
|2273 5d6aefde7|transport/http/client_h3_connect_wait_lx.go|A +42/−0|connectContextLx,silentConnLx|改 1172f8899|FIX-06 transport/http/client.go|
|2274 d482acfef|transport/http/handshake_lx.go|M +4/−3|handshakeContextLx|改 1172f8899|FIX-06 transport/http/client.go|
|2276 1172f8899|transport/http/client_h3.go|M +6/−4|openRequestStream,openStream|改 55e0b329e|FIX-06 同路径|
|2276 1172f8899|transport/http/client_h3_connect_wait_lx.go|M +41/−14|limitTunnelAnswerLx,connectContextLx,retireLateLx,silentConnLx,lateAnswerLx…|改 55e0b329e|FIX-06 transport/http/client.go|
|2276 1172f8899|transport/http/handshake_lx.go|M +3/−2|handshakeContextLx|同 |FIX-06 transport/http/client.go|
|2279 55e0b329e|transport/http/client_h3.go|M +2/−1|openStream|改 531918268|FIX-06 同路径|
|2279 55e0b329e|transport/http/client_h3_connect_wait_lx.go|M +21/−5|limitTunnelAnswerLx,lateAnswerLx|同 |FIX-06 transport/http/client.go|
|2279 55e0b329e|transport/http/tunnel_client.go|M +4/−1|OpenTunnel|改 531918268|FIX-06 同路径|
|2279 55e0b329e|transport/http/tunnel_race_lx.go|A +193/−0|WithTunnelRaceLx,tunnelRaceLx,racesHTTP3Lx,skipsHTTP3Lx,dropTunnelLegLx…|改 c30a0866d|FIX-06 transport/http/client.go|
|2279 55e0b329e|transport/masque/client_lx.go|M +23/−1|openGuardedLx,guardLowerLx|改 c30a0866d|ARCH-03/FIX-07 transport/masque/client.go|
|2279 55e0b329e|transport/masque/client_ready_lx.go|M +1/−1|it|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2279 55e0b329e|transport/masque/client_restart_lx.go|M +28/−2|openingLx,holdReconnectLx|改 c30a0866d|ARCH-03/FIX-07 transport/masque/client.go|
|2281 c30a0866d|transport/http/tunnel_race_lx.go|M +24/−3|openTunnelRaceLx,markHTTP3BrokenLx|改 531918268|FIX-06 transport/http/client.go|
|2281 c30a0866d|transport/masque/client_lx.go|M +15/−4|openGuardedLx,withdrawCancelledLx|改 db8972c44|ARCH-03/FIX-07 transport/masque/client.go|
|2281 c30a0866d|transport/masque/client_restart_lx.go|M +22/−10|openingLx,holdReconnectLx|改 deca46491|ARCH-03/FIX-07 transport/masque/client.go|
|2284 777cc8436|option/masque_client_lx.go|M +11/−1|ExpandLXProfile|改 531918268|ARCH-03/FIX-07 transport/masque/client.go|
|2284 777cc8436|option/masque_handshake_detour_lx.go|A +25/−0|checkHandshakeDetour|改 b7cc4b827|ARCH-03/FIX-07 transport/masque/client.go|
|2285 28b32d01f|option/lx_changes.go|M +2/−1|changed|同 |未定位|
|2285 28b32d01f|protocol/chain/left_out.go|A +22/−0|keepsOwnDetour,leftOutChange|同 |未定位|
|2285 28b32d01f|protocol/chain/rewrite.go|M +10/−5|run,checkConflicts|改 b7cc4b827|未定位|
|2286 fee36a19a|box_lx.go|M +3/−0|applyLXOptions|改 b7cc4b827|未定位|
|2286 fee36a19a|box_lx_handshake_detour.go|A +90/−0|checkHandshakeDetours,dialPath,dialsThrough|改 b7cc4b827|未定位|
|2287 db8972c44|transport/masque/client_around_open_lx.go|A +46/−0|openAroundLx,cancelInterruptedLx|改 f3f56e9ae|ARCH-03/FIX-07 transport/masque/client.go|
|2287 db8972c44|transport/masque/client_lx.go|M +10/−0|openTunnelLx|改 ca12169e0|ARCH-03/FIX-07 transport/masque/client.go|
|2288 d55776ad7|adapter/handshake_detour_lx.go|A +10/−0|directly,HandshakeDetour|同 |未定位|
|2288 d55776ad7|adapter/masque_status_lx.go|M +3/−0|through|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2288 d55776ad7|protocol/masque/handshake_detour_conn_lx.go|A +316/−0|newMovableConnLx,isClosedLx,carry,loopUpward,closeCarrier…|改 70ab759fe|ARCH-03/FIX-07 transport/masque/client.go|
|2288 d55776ad7|protocol/masque/handshake_detour_lx.go|A +406/−0|newHandshakeDetourLx,around,status,open,openError…|改 e0a34e353|ARCH-03/FIX-07 transport/masque/client.go|
|2288 d55776ad7|protocol/masque/handshake_detour_packet_lx.go|A +140/−0|innerPortLx,encodeUDP4Lx,decodeUDP4Lx,newPathQuestionLx,isAnswer…|改 db83aa1bb|ARCH-03/FIX-07 transport/masque/client.go|
|2289 c0c22373b|protocol/masque/client.go|M +14/−1|NewClientEndpoint|改 e0a34e353|ARCH-03/FIX-07 同路径|
|2289 c0c22373b|protocol/masque/status_lx.go|M +13/−2|HandshakeDetour|改 99fec58d5|ARCH-03/FIX-07 transport/masque/client.go|
|2290 ac7f29276|cmd/sing-box/cmd_api_masque_lx.go|M +2/−2|runAPIMasque|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2290 ac7f29276|daemon/started_service.pb.go|M +15/−4|GetHttp3ErrorUnix,GetHandshakeDetour|改 4db4ea92d|MEM-07 同路径|
|2290 ac7f29276|daemon/started_service_masque_lx.go|M +1/−0|GetMasqueStatus|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2290 ac7f29276|experimental/libbox/command_client_masque_lx.go|M +5/−0|GetMasqueStatus|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2291 94c9cdf34|box_lx_tools_endpoint.go|M +3/−0|toolsEndpointChain|同 f9e4d2012|未定位|
|2293 99fec58d5|protocol/masque/status_lx.go|M +12/−0|HandshakeDetour,References|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2294 70ab759fe|protocol/masque/handshake_detour_conn_lx.go|M +9/−3|loopUpward,closeCarrier|改 8e134277e|ARCH-03/FIX-07 transport/masque/client.go|
|2295 f3f56e9ae|transport/masque/client_around_open_lx.go|M +6/−1|cancelInterruptedLx|改 8ff1b6cea|ARCH-03/FIX-07 transport/masque/client.go|
|2296 e0a34e353|common/lxdatagram/truncate.go|M +7/−0|Dialer,UnguardedDialer|改 dc1322ed0|未定位|
|2296 e0a34e353|protocol/masque/client.go|M +2/−2|NewClientEndpoint|改 7b426ffe8|ARCH-03/FIX-07 同路径|
|2296 e0a34e353|protocol/masque/handshake_detour_lx.go|M +11/−0|newHandshakeDetourLx,quicDialerLx|改 8e134277e|ARCH-03/FIX-07 transport/masque/client.go|
|2298 8e134277e|protocol/masque/handshake_detour_conn_lx.go|M +21/−10|newMovableConnLx,Write|改 a387c9c6e|ARCH-03/FIX-07 transport/masque/client.go|
|2298 8e134277e|protocol/masque/handshake_detour_lx.go|M +1/−1|openCarrier|改 a387c9c6e|ARCH-03/FIX-07 transport/masque/client.go|
|2301 a387c9c6e|protocol/masque/handshake_detour_conn_lx.go|M +41/−12|push,pump,countDirect,readLine,settle…|改 c8d77cf0d|ARCH-03/FIX-07 transport/masque/client.go|
|2301 a387c9c6e|protocol/masque/handshake_detour_lx.go|M +58/−30|begin,ended,directLarge,newHandshakeDetourLx,DialContext…|改 dc1322ed0|ARCH-03/FIX-07 transport/masque/client.go|
|2301 a387c9c6e|protocol/masque/path_width_lx.go|M +2/−1|widened|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2302 dc1322ed0|common/lxdatagram/truncate.go|M +1/−1|Dialer|改 531918268|未定位|
|2302 dc1322ed0|protocol/masque/handshake_detour_lx.go|M +1/−1|resolve|改 af3556bf0|ARCH-03/FIX-07 transport/masque/client.go|
|2304 c8d77cf0d|protocol/masque/handshake_detour_conn_lx.go|M +4/−0|closeCarrier|改 7b426ffe8|ARCH-03/FIX-07 transport/masque/client.go|
|2305 8ff1b6cea|transport/masque/client_around_open_lx.go|M +4/−3|pause|改 ca12169e0|ARCH-03/FIX-07 transport/masque/client.go|
|2306 af3556bf0|protocol/masque/handshake_detour_lx.go|M +2/−2|ask|改 7b426ffe8|ARCH-03/FIX-07 transport/masque/client.go|
|2307 ca12169e0|transport/masque/client_around_open_lx.go|M +13/−0|openAroundLx|改 6af683c90|ARCH-03/FIX-07 transport/masque/client.go|
|2307 ca12169e0|transport/masque/client_lx.go|M +4/−3||改 531918268|ARCH-03/FIX-07 transport/masque/client.go|
|2308 7b426ffe8|protocol/masque/client.go|M +1/−0|FrontHeadroom|改 531918268|ARCH-03/FIX-07 同路径|
|2308 7b426ffe8|protocol/masque/handshake_detour_conn_lx.go|M +44/−19|newMovableConnLx,countDirect,readLine,Read,passes|改 db83aa1bb|ARCH-03/FIX-07 transport/masque/client.go|
|2308 7b426ffe8|protocol/masque/handshake_detour_lx.go|M +107/−9|remembered,remember,networkChanged,newHandshakeDetourLx,open…|改 531918268|ARCH-03/FIX-07 transport/masque/client.go|
|2314 531918268|common/lxdatagram/passed.go|A +38/−0|ContextWithDialed,setDialed,HandshakePassed|同 |未定位|
|2314 531918268|common/lxdatagram/truncate.go|M +1/−0|DialContext|同 |未定位|
|2314 531918268|lx-test/warprefusal/alert.go|A +145/−0|ListenAlert,sendAlert,alertRecord,expandLabel|同 80afa1748|未定位|
|2314 531918268|option/masque_client_lx.go|M +5/−1|ExpandLXProfile|改 b7cc4b827|ARCH-03/FIX-07 transport/masque/client.go|
|2314 531918268|protocol/masque/client.go|M +1/−0|NewClientEndpoint|改 6af683c90|ARCH-03/FIX-07 同路径|
|2314 531918268|protocol/masque/handshake_detour_lx.go|M +1/−0|openCarrier|改 6af683c90|ARCH-03/FIX-07 transport/masque/client.go|
|2314 531918268|transport/http/client.go|M +1/−0||改 736f6d227|FIX-06 同路径|
|2314 531918268|transport/http/client_h2.go|M +1/−1|dialHTTP2|同 736f6d227|FIX-06 同路径|
|2314 531918268|transport/http/client_h3.go|M +1/−1|openStream|改 00bd4edff|FIX-06 同路径|
|2314 531918268|transport/http/tunnel_client.go|M +2/−1|openTunnel|同 93ac25d89|FIX-06 同路径|
|2314 531918268|transport/http/tunnel_race_lx.go|M +20/−1|openTunnelRaceLx|改 00bd4edff|FIX-06 transport/http/client.go|
|2314 531918268|transport/http/warp_refusal_h3_lx.go|A +40/−0|init|改 00bd4edff|FIX-06 transport/http/client.go|
|2314 531918268|transport/http/warp_refusal_lx.go|A +134/−0|Unwrap,answeredStatusLx,tlsHandshakeFailedLx,SetWARPLx,RefusalLx…|改 00bd4edff|FIX-06 transport/http/client.go|
|2314 531918268|transport/masque/client.go|M +1/−1|loop|改 93ac25d89|ARCH-03/FIX-07 同路径|
|2314 531918268|transport/masque/client_lx.go|M +19/−5|connectLx,openGuardedLx,guardLowerLx,withdrawCancelledLx,withdrawAttemptLx|改 6af683c90|ARCH-03/FIX-07 transport/masque/client.go|
|2317 00bd4edff|transport/http/client_h3.go|M +1/−1|dialConn|改 736f6d227|FIX-06 同路径|
|2317 00bd4edff|transport/http/tunnel_race_lx.go|M +1/−1|openTunnelRaceLx|同 |FIX-06 transport/http/client.go|
|2317 00bd4edff|transport/http/warp_refusal_h3_lx.go|M +16/−8|Is|同 |FIX-06 transport/http/client.go|
|2317 00bd4edff|transport/http/warp_refusal_lx.go|M +25/−5|answeredStatusLx,Unwrap,dialFailedLx,withoutRefusalLx,tlsHandshakeFailedLx…|同 |FIX-06 transport/http/client.go|
|2318 6af683c90|protocol/masque/client.go|M +1/−1|NewClientEndpoint|改 93ac25d89|ARCH-03/FIX-07 同路径|
|2318 6af683c90|protocol/masque/client_lx.go|M +3/−1|itself,FromContext,Node|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2318 6af683c90|protocol/masque/handshake_detour_lx.go|M +31/−6|directLarge,newHandshakeDetourLx,dialCarried,guardCarrier,resolve…|改 8d559ce10|ARCH-03/FIX-07 transport/masque/client.go|
|2318 6af683c90|transport/masque/client_around_open_lx.go|M +1/−3|openAroundLx|改 deca46491|ARCH-03/FIX-07 transport/masque/client.go|
|2318 6af683c90|transport/masque/client_lx.go|M +5/−3|openGuardedLx,openUnderGuardLx|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2319 8d559ce10|common/lxsniffguard/attempt.go|M +2/−0||同 |未定位|
|2319 8d559ce10|common/lxsniffguard/series.go|A +98/−0|DialSeries,settleSeries|改 56c530727|未定位|
|2319 8d559ce10|protocol/masque/handshake_detour_lx.go|M +7/−6|dialCarried|改 b7cc4b827|ARCH-03/FIX-07 transport/masque/client.go|
|2320 94d6bf110|route/rule/rule_item_process_name.go|M +10/−2|NewProcessItem,Match,processMatchKey|改 e4ae5cc64 ≈2d6273d73|JJB-ARCH-03 同路径|
|2320 94d6bf110|route/rule/rule_item_process_path.go|M +2/−2|NewProcessPathItem,Match|改 e4ae5cc64 ≈2d6273d73|JJB-ARCH-03 同路径|
|2321 9ec0aff35|transport/v2raywebsocket/client.go|M +7/−0|NewClient|改 736f6d227 ≈2d6273d73|同路径|
|2322 d8a5d6c13|protocol/tailscale/tailssh/subprocess_unix.go|M +22/−3|StartPtyProcess|改 561728142|FIX-08 同路径|
|2323 13fe6bf2e|protocol/tailscale/tailssh/server.go|M +0/−3|handleSession|改 561728142|FIX-08 同路径|
|2324 561728142|adapter/tailscale.go|M +1/−0|StderrFD|改 4db4ea92d ≈2d6273d73|FIX-08 同路径|
|2324 561728142|experimental/libbox/native_shell_session.go|M +7/−0|MasterFD,StderrFD|改 ce1e4a5f7 ≈2d6273d73|MEM-07 同路径|
|2324 561728142|experimental/libbox/ssh_shell.go|M +2/−0|StderrFD|同 b7cc4b827 ≈2d6273d73|MEM-07 同路径|
|2324 561728142|protocol/tailscale/tailssh/server.go|M +7/−0|pumpSession|改 8762d1760|FIX-08 同路径|
|2324 561728142|protocol/tailscale/tailssh/server_helper_unix.go|M +1/−1|platformEnvironment|改 8762d1760|FIX-08 同路径|
|2324 561728142|protocol/tailscale/tailssh/session.go|M +2/−0|Stderr|改 ea1d4fbac ≈2d6273d73|FIX-08 同路径|
|2324 561728142|protocol/tailscale/tailssh/session_platform.go|M +18/−0|OpenSession,Write,Stderr|改 ea1d4fbac ≈2d6273d73|FIX-08 同路径|
|2324 561728142|protocol/tailscale/tailssh/session_windows.go|M +38/−18|Write,Stderr,openPipeSession,Close|改 ea1d4fbac ≈2d6273d73|FIX-08 同路径|
|2324 561728142|protocol/tailscale/tailssh/shell_unix.go|M +10/−1|OpenPtyShell,OpenSocketpairShell,MasterFD,Stderr,Close|改 485c2f531 ≈2d6273d73|FIX-08 同路径|
|2324 561728142|protocol/tailscale/tailssh/subprocess_unix.go|M +13/−6|StartPtyProcess,StartSocketpairProcess|同 b7cc4b827|FIX-08 同路径|
|2325 9909dc961|protocol/naive/inbound_conn.go|M +1/−1|writerMTU|改 83a841806|同路径|
|2326 83a841806|protocol/naive/inbound_conn.go|M +21/−39|readWithPadding|同 b7cc4b827|同路径|
|2327 91fa5e071|experimental/libbox/fdroid_mirrors.go|M +12/−12||改 ce1e4a5f7 ≈2d6273d73|MEM-07 同路径|
|2328 7543bfbbc|common/networkquality/networkquality.go|M +32/−14|collectProbeRound,runProbe|改 4242bcfc7|同路径|
|2329 4242bcfc7|common/networkquality/networkquality.go|M +21/−37|measureParallel,measureDirection|同 b7cc4b827|同路径|
|2330 98d6c0053|dns/transport/fakeip/fakeip.go|M +5/−1|Reset|同 b7cc4b827 ≈2d6273d73|FIX-04 同路径|
|2331 5a7162f03|adapter/dns.go|M +0/−1||改 012bf35a2 ≈2d6273d73|同路径|
|2331 5a7162f03|adapter/inbound.go|M +33/−39|DNSResponseAddresses,AppendDNSRecordAddresses|改 7382be7ba ≈2d6273d73|同路径|
|2331 5a7162f03|common/sniff/quic.go|M +1/−1|QUICClientHello|同 2d6273d73 ≈2d6273d73|同路径|
|2331 5a7162f03|common/sniff/tls.go|M +1/−4|TLSClientHello|同 2d6273d73 ≈2d6273d73|同路径|
|2331 5a7162f03|dns/router.go|M +15/−90|NewRouter,prepareExchange,recordReverseMapping,echPublicName,ClearCache…|改 2d6273d73 ≈2d6273d73|JJB-ARCH-05 同路径|
|2331 5a7162f03|route/route.go|M +0/−2|prepareMatchMetadata|改 dbc7a42e7 ≈2d6273d73|JJB-ARCH-03 同路径|
|2332 8762d1760|protocol/tailscale/tailssh/server.go|M +1/−1|connInfoFromContext|改 ea1d4fbac|FIX-08 同路径|
|2332 8762d1760|protocol/tailscale/tailssh/server_helper_unix.go|M +21/−1|systemHostKeyPath,newAgentListener|改 ea1d4fbac|FIX-08 同路径|
|2332 8762d1760|protocol/tailscale/tailssh/session_android.go|M +16/−10|selectShellBackend|改 ea1d4fbac ≈2d6273d73|FIX-08 同路径|
|2332 8762d1760|protocol/tailscale/tailssh/session_direct.go|A +36/−0|selectShellBackend,OpenSession,Close|改 ea1d4fbac ≈2d6273d73|FIX-08 protocol/tailscale/endpoint.go|
|2332 8762d1760|protocol/tailscale/tailssh/session_unix.go|M +0/−28|selectShellBackend,CheckServerSupport,OpenSession,Close|改 ea1d4fbac ≈2d6273d73|FIX-08 同路径|
|2332 8762d1760|protocol/tailscale/tailssh/user.go|M +4/−2|resolveLocalUser|改 ea1d4fbac ≈2d6273d73|FIX-08 同路径|
|2332 8762d1760|protocol/tailscale/tailssh/user_android.go|M +25/−2|resolveLocalUserNative|改 ea1d4fbac ≈2d6273d73|FIX-08 同路径|
|2332 8762d1760|protocol/tailscale/tailssh/user_unix.go|M +2/−1|resolveLocalUserNative|改 ea1d4fbac ≈2d6273d73|FIX-08 同路径|
|2332 8762d1760|protocol/tailscale/tailssh/user_windows.go|M +2/−1|resolveLocalUserNative|改 ea1d4fbac ≈2d6273d73|FIX-08 同路径|
|2333 d649db13f|dns/extension_edns0_tcp_keepalive.go|A +49/−0|SetTCPKeepalive,StripTCPKeepalive|同 b7cc4b827 ≈2d6273d73|JJB-ARCH-05 dns/router.go|
|2333 d649db13f|dns/transport/multiplexer.go|M +3/−2|readSingle,writePooled|改 e996c9b79|FIX-04 同路径|
|2333 d649db13f|dns/transport/tcp.go|M +2/−42|readMessage,writeMessage,setEDNS0TCPKeepalive,stripEDNS0TCPKeepalive|改 ba7ac658b|FIX-04 同路径|
|2333 d649db13f|protocol/dns/handle.go|M +8/−4|NewDNSConnection,writeStreamResponse|同 b7cc4b827 ≈2d6273d73|JJB-ARCH-05 同路径|
|2334 e996c9b79|dns/transport/multiplexer.go|M +1/−8|dialConn|改 1208f08ec|FIX-04 同路径|
|2336 8b9dbbf92|cmd/sing-box/cmd_merge.go|M +3/−0|mergeTLSInboundOptions|同 b7cc4b827 ≈2d6273d73|同路径|
|2336 8b9dbbf92|common/tls/std_server.go|M +8/−5|NewSTDServer|改 d1979042c ≈2d6273d73|LXPORT-04 同路径|
|2337 eed15eaa5|transport/wireguard/endpoint.go|M +1/−1|Start|离 8d035c948 ≈2d6273d73|ARCH-01/FIX-01 同路径|
|2339 ba7ac658b|dns/transport/tcp.go|M +2/−2|writeMessage|同 b7cc4b827|FIX-04 同路径|
|2344 94bd31257|experimental/clashapi/server.go|M +17/−1|NewServer,Start,webSocketOrigin|改 38cab3be5 ≈2d6273d73|同路径|
|2344 94bd31257|option/api.go|M +1/−1||同 b7cc4b827 ≈2d6273d73|同路径|
|2344 94bd31257|service/api/web_bridge_websocket.go|M +1/−1|serveWebSocket|改 fad3f6651 ≈2d6273d73|同路径|
|2345 c2ccfd7e6|service/ssmapi/cache.go|M +10/−19|decodeCache,encodeCache,typedAtomicInt64Map,typedMap|同 b7cc4b827 ≈2d6273d73|同路径|
|2345 c2ccfd7e6|service/ssmapi/user.go|M +21/−16|NewUserManager,List,Add,Update,Delete|同 b7cc4b827 ≈2d6273d73|同路径|
|2349 1cf53eb4b|option/acme.go|M +5/−5||同  ≈b77db732d|同路径|
|2349 1cf53eb4b|option/hysteria.go|M +1/−1||同  ≈b77db732d|同路径|
|2349 1cf53eb4b|option/hysteria2.go|M +9/−9||同  ≈b77db732d|同路径|
|2349 1cf53eb4b|option/openvpn.go|M +20/−20||改 8d035c948 ≈b77db732d|同路径|
|2349 1cf53eb4b|option/route.go|M +1/−1||改 38cab3be5 ≈b77db732d|同路径|
|2349 1cf53eb4b|option/ssh.go|M +1/−1||同  ≈b77db732d|同路径|
|2349 1cf53eb4b|option/tailscale.go|M +1/−1||改 8d035c948 ≈b77db732d|FIX-08 同路径|
|2349 1cf53eb4b|option/tls.go|M +48/−48|ReplaceInboundTLSOptions|改 d1979042c ≈b77db732d|同路径|
|2349 1cf53eb4b|option/types.go|M +17/−0|UnmarshalJSONContext,DescribeSchema|同  ≈b77db732d|同路径|
|2349 1cf53eb4b|option/wireguard.go|M +7/−7||改 8d035c948 ≈b77db732d|ARCH-01/FIX-01 同路径|
|2350 071056b98|adapter/platform.go|M +17/−0|UsePlatformAutoRedirect,CreateAutoRedirect,Close,UpdateRouteAddressSet|改 e4ae5cc64 ≈eedc6826f|同路径|
|2350 071056b98|common/srs/binary.go|M +4/−4|readDefaultRule,writeDefaultRule|改 9018ba8aa ≈eedc6826f|同路径|
|2350 071056b98|common/srs/ip_cidr.go|M +41/−2|readPrefix,ReadPrefix,writePrefix,WritePrefix,WriteRouteAddressSet…|同  ≈eedc6826f|同路径|
|2350 071056b98|daemon/instance.go|M +1/−1|newInstance|改 9902f4bff ≈eedc6826f|MEM-07 同路径|
|2350 071056b98|experimental/boxdd/platform_linux.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|同  ≈eedc6826f|同路径|
|2350 071056b98|experimental/boxdd/platform_windows.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 02ddc1a49 ≈eedc6826f|同路径|
|2350 071056b98|experimental/libbox/config.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 ce1e4a5f7 ≈eedc6826f|MEM-07 同路径|
|2350 071056b98|experimental/libbox/platform.go|M +14/−0|UsePlatformAutoRedirect,CreateAutoRedirect,JudgeFlow,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 e4ae5cc64 ≈eedc6826f|MEM-07 同路径|
|2350 071056b98|experimental/libbox/redirect.go|A +121/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 3b5ae7770 ≈eedc6826f|MEM-07 同路径|
|2350 071056b98|experimental/libbox/redirect_linux.go|A +153/−0|NewAutoRedirectService,Close,UpdateRouteAddressSet,JudgeFlow,NewConnectionEx…|改 a359c6f2b ≈eedc6826f|MEM-07 同路径|
|2350 071056b98|experimental/libbox/redirect_stub.go|A +9/−0|NewAutoRedirectService|改 ff432d51f ≈eedc6826f|MEM-07 同路径|
|2350 071056b98|experimental/libbox/service.go|M +74/−0|Close,UsePlatformAutoRedirect,CreateAutoRedirect,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 e4ae5cc64 ≈eedc6826f|MEM-07 同路径|
|2350 071056b98|option/tun.go|M +1/−0||改 ab0e167c1 ≈eedc6826f|同路径|
|2350 071056b98|protocol/tun/inbound.go|M +112/−80|RegisterInbound,NewInbound,Start,routeAddressSetPrefixes,JudgeFlow…|改 ab0e167c1 ≈eedc6826f|ARCH-02 同路径|
|2350 071056b98|protocol/tun/redirect_platform_linux.go|A +96/−0|newPlatformAutoRedirect,Start,routeAddressSetFileDescriptor,UpdateRouteAddressSet,Close|改 afdcc3c70 ≈eedc6826f|ARCH-02 同路径|
|2350 071056b98|protocol/tun/redirect_platform_other.go|A +12/−0|newPlatformAutoRedirect|同  ≈eedc6826f|ARCH-02 同路径|
|2351 0797627d7|protocol/anytls/client_metadata.go|D +0/−64|sessionClientOf,rewriteClientMetadata|离  ≈40958d644|未定位|
|2351 0797627d7|protocol/anytls/inbound.go|M +11/−9|NewInbound|同  ≈40958d644|同路径|
|2351 0797627d7|protocol/anytls/outbound.go|M +15/−38|NewOutbound,Start,createProxy,DialContext|改 cd7b85f4f ≈40958d644|同路径|
|2352 9018ba8aa|common/ipset/set.go|A +149/−0|FromIPSet,FromRanges,Ranges4,Ranges6,Contains…|改 f77dc9511 ≈35a4b1842|同路径|
|2352 9018ba8aa|common/srs/binary.go|M +86/−46|Read,Write,readRule,writeRule,readDefaultRule…|改 83780b4a1 ≈35a4b1842|同路径|
|2352 9018ba8aa|common/srs/ip_set.go|M +63/−38|readIPSet,readIPSetAddr,writeIPSet,writeIPSetAddr|同  ≈35a4b1842|同路径|
|2352 9018ba8aa|common/srs/mmap.go|A +403/−0|writeMatcher,writeAdGuardMatcher,writeIPSet,WriteMmap,size…|同  ≈35a4b1842|同路径|
|2352 9018ba8aa|common/srs/mmap_stub.go|A +13/−0|mmapFile|同  ≈35a4b1842|同路径|
|2352 9018ba8aa|common/srs/mmap_unix.go|A +20/−0|mmapFile|同  ≈35a4b1842|同路径|
|2352 9018ba8aa|option/rule_set.go|M +3/−4||改 66019b502 ≈35a4b1842|同路径|
|2352 9018ba8aa|route/rule/rule_item_cidr.go|M +4/−3|NewIPCIDRItem,NewRawIPCIDRItem|改 83780b4a1 ≈35a4b1842|JJB-ARCH-03 同路径|
|2352 9018ba8aa|route/rule/rule_set.go|M +1/−1|extractIPSetFromRule|改 b636f4b79 ≈35a4b1842|JJB-ARCH-03 同路径|
|2352 9018ba8aa|route/rule/rule_set_local.go|M +1/−2|reloadFile|改 f77dc9511 ≈35a4b1842|JJB-ARCH-03 同路径|
|2352 9018ba8aa|route/rule/rule_set_mmap_ios.go|A +44/−0|mmapRuleSet,writeAndMmapRuleSet|改 f77dc9511 ≈35a4b1842|JJB-ARCH-03 同路径|
|2352 9018ba8aa|route/rule/rule_set_mmap_stub.go|A +14/−0|mmapRuleSet|改 f77dc9511 ≈35a4b1842|JJB-ARCH-03 同路径|
|2352 9018ba8aa|route/rule/rule_set_remote.go|M +1/−1|loadBytes|改 f77dc9511 ≈35a4b1842|JJB-ARCH-03 同路径|
|2353 d4906b8c5|adapter/experimental.go|M +1/−0|Flush|同  ≈e8bce4810|同路径|
|2353 d4906b8c5|dns/transport/fakeip/store.go|M +1/−4|Create|改 feb96698f ≈e8bce4810|FIX-04 同路径|
|2353 d4906b8c5|experimental/cachefile/cache.go|M +74/−54|New,Start,startCacheCleanup,start,resetDB|改 feb96698f ≈e8bce4810|JJB-ARCH-07 同路径|
|2353 d4906b8c5|experimental/cachefile/dns_cache.go|M +44/−91|StoreDNS,LoadDNSCache,queueDNSCacheSave,flushPendingDNSCache,flushPendingDNSCacheWith…|改 feb96698f ≈e8bce4810|JJB-ARCH-07 同路径|
|2353 d4906b8c5|experimental/cachefile/fakeip.go|M +87/−66|FakeIPMetadata,deleteFakeIPRange,queueFakeIP,putFakeIP,FakeIPLoad…|改 feb96698f ≈e8bce4810|JJB-ARCH-07 同路径|
|2353 d4906b8c5|experimental/cachefile/pending.go|A +152/−0|newPendingWrites,enqueueLocked,loopFlush,Flush,writePending…|改 feb96698f ≈e8bce4810|JJB-ARCH-07 同路径|
|2353 d4906b8c5|experimental/cachefile/rdrc.go|M +30/−68|RDRCTimeout,LoadRDRC,queueRDRC|同  ≈e8bce4810|JJB-ARCH-07 同路径|
|2353 d4906b8c5|option/experimental.go|M +16/−8|import|改 38cab3be5 ≈e8bce4810|同路径|
|2353 d4906b8c5|service/oomkiller/service.go|M +1/−1|startTimer|改 ab0e167c1 ≈e8bce4810|同路径|
|2353 d4906b8c5|service/oomkiller/timer.go|M +12/−3|newAdaptiveTimer,poll,belowTrigger,releaseMemory|改 ab0e167c1 ≈e8bce4810|同路径|
|2353 d4906b8c5|service/oomkiller/timer_darwin.go|M +1/−4|releaseMemory|同  ≈e8bce4810|未定位|
|2354 cd7b85f4f|protocol/anytls/outbound.go|M +13/−1|RegisterOutbound,MultiplexEnabled,InterfaceUpdated,CloseIdleConnections|改 8d035c948 ≈34717e4d8|同路径|
|2355 8d035c948|adapter/endpoint.go|M +6/−0|OnDemand,SetKeepIdleConnections|同  ≈d667b3cac|同路径|
|2355 8d035c948|common/urltest/urltest.go|M +2/−0|URLTest|改  ≈d667b3cac|同路径|
|2355 8d035c948|option/openconnect.go|M +1/−0||同  ≈d667b3cac|同路径|
|2355 8d035c948|option/openvpn.go|M +1/−0||改 1d88c4072 ≈d667b3cac|同路径|
|2355 8d035c948|option/tailscale.go|M +1/−0||改 0dc59c075 ≈d667b3cac|FIX-08 同路径|
|2355 8d035c948|option/wireguard.go|M +1/−0||改 7562c17e6 ≈d667b3cac|ARCH-01/FIX-01 同路径|
|2355 8d035c948|protocol/anytls/outbound.go|M +5/−1|InterfaceUpdated,SetKeepIdleConnections|同  ≈d667b3cac|同路径|
|2355 8d035c948|protocol/openconnect/client.go|M +58/−4|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 ea1d4fbac ≈d667b3cac|同路径|
|2355 8d035c948|protocol/openvpn/client.go|M +58/−4|NewClientEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 ea1d4fbac ≈d667b3cac|同路径|
|2355 8d035c948|protocol/tailscale/endpoint.go|M +150/−0|NewEndpoint,postStart,watchState,InterfaceUpdated,OnDemand…|改 ea1d4fbac ≈d667b3cac|FIX-08 同路径|
|2355 8d035c948|protocol/tailscale/port.go|M +1/−0|WritePackets|改 ea1d4fbac ≈d667b3cac|FIX-08 同路径|
|2355 8d035c948|protocol/wireguard/endpoint.go|M +11/−0|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections|改 ea1d4fbac ≈d667b3cac|ARCH-01/FIX-01 同路径|
|2355 8d035c948|route/reference.go|M +62/−8|NewReferenceManager,Start,update,applyKeepIdle|改 9e81e3361 ≈d667b3cac|ARCH-05 同路径|
|2355 8d035c948|transport/wireguard/endpoint.go|M +67/−18|Start,DialContext,ListenPacket,SetIdle,resume…|离 ea1d4fbac ≈d667b3cac|ARCH-01/FIX-01 同路径|
|2355 8d035c948|transport/wireguard/port.go|M +2/−1|PortMTU|离 93ac25d89 ≈d667b3cac|ARCH-01/FIX-01 同路径|
|2356 e4ae5cc64|adapter/platform.go|M +5/−5||改 cb190ae4e ≈eff903cb0|同路径|
|2356 e4ae5cc64|common/dialer/default.go|M +2/−2|dialAttribution|改 ab0e167c1 ≈eff903cb0|同路径|
|2356 e4ae5cc64|common/process/searcher_darwin_shared.go|M +33/−22|find,parseDarwinConnectionEntry|同  ≈eff903cb0|同路径|
|2356 e4ae5cc64|common/process/searcher_linux.go|M +2/−2|FindProcessInfo|改 c896a3dfa ≈eff903cb0|同路径|
|2356 e4ae5cc64|common/process/searcher_windows.go|M +35/−4|Close,getServiceDLLPath|改 0b0b9e884 ≈eff903cb0|同路径|
|2356 e4ae5cc64|daemon/started_service.go|M +4/−2|buildConnectionProto|改 4db4ea92d ≈eff903cb0|MEM-07 同路径|
|2356 e4ae5cc64|experimental/clashapi/connections.go|M +4/−4|MarshalJSON|同  ≈eff903cb0|同路径|
|2356 e4ae5cc64|experimental/libbox/connection_owner_darwin.go|M +5/−2|FindConnectionOwner|改 ce1e4a5f7 ≈eff903cb0|MEM-07 同路径|
|2356 e4ae5cc64|experimental/libbox/oom_report.go|M +4/−4|buildOOMConnection|改 5529ea58e ≈eff903cb0|MEM-07 同路径|
|2356 e4ae5cc64|experimental/libbox/platform.go|M +9/−0|SetProcessPaths,ProcessPaths|改 012bf35a2 ≈eff903cb0|MEM-07 同路径|
|2356 e4ae5cc64|experimental/libbox/service.go|M +8/−4|FindConnectionOwner|改 012bf35a2 ≈eff903cb0|MEM-07 同路径|
|2356 e4ae5cc64|route/process_cache.go|M +7/−6|searchProcessInfo|改 b636f4b79 ≈eff903cb0|JJB-ARCH-03 同路径|
|2356 e4ae5cc64|route/rule/rule_item_package_name.go|M +2/−2|NewPackageNameItem|同  ≈eff903cb0|JJB-ARCH-03 同路径|
|2356 e4ae5cc64|route/rule/rule_item_package_name_regex.go|M +2/−2|NewPackageNameRegexItem|同  ≈eff903cb0|JJB-ARCH-03 同路径|
|2356 e4ae5cc64|route/rule/rule_item_process_name.go|M +5/−2|NewProcessItem|同 b7cc4b827|JJB-ARCH-03 同路径|
|2356 e4ae5cc64|route/rule/rule_item_process_path.go|M +5/−6|Match|同 b7cc4b827|JJB-ARCH-03 同路径|
|2356 e4ae5cc64|route/rule/rule_item_process_path_regex.go|M +3/−2|NewProcessPathRegexItem|同  ≈eff903cb0|JJB-ARCH-03 同路径|
|2356 e4ae5cc64|service/powerreport/record.go|M +1/−1||同  ≈eff903cb0|同路径|
|2356 e4ae5cc64|service/resolved/resolve1.go|M +6/−6|createMetadata,log,logRequest|同  ≈eff903cb0|同路径|
|2357 c896a3dfa|common/process/searcher_linux.go|M +20/−15|FindProcessInfo,resolveSocketByNetlink,findProcessPath,findProcessPaths,buildProcessPaths|改 b636f4b79 ≈3578b7cb6|同路径|
|2358 9e81e3361|route/reference.go|M +0/−5|update|改 9a23309c8 ≈93f20e012|ARCH-05 同路径|
|2359 ab0e167c1|adapter/network.go|M +1/−0|ReleaseMemory|改 3b5ae7770 ≈e1144d856|同路径|
|2359 ab0e167c1|common/dialer/default.go|M +15/−12|NewDefault|改 1800cc11a ≈e1144d856|同路径|
|2359 ab0e167c1|common/listener/listener_udp.go|M +1/−0|DialContext|改 e19fce5d7 ≈1f18ded09|同路径|
|2359 ab0e167c1|common/listener/socket_buffer_bsd.go|A +20/−0|import,OnceValue,SysctlUint32,sbreserve|同  ≈e1144d856|同路径|
|2359 ab0e167c1|common/listener/socket_buffer_other.go|A +11/−0|UDPSocketBufferSize|同  ≈e1144d856|同路径|
|2359 ab0e167c1|constant/network.go|M +2/−0||同  ≈e1144d856|同路径|
|2359 ab0e167c1|experimental/deprecated/constants.go|M +10/−0||改 28b84435e ≈e1144d856|同路径|
|2359 ab0e167c1|experimental/libbox/setup.go|M +1/−1|ReloadSetupOptions|改 02ddc1a49 ≈e1144d856|MEM-07 同路径|
|2359 ab0e167c1|option/tun.go|M +3/−1||改 0c6b29bb9 ≈e1144d856|同路径|
|2359 ab0e167c1|protocol/tun/inbound.go|M +27/−3|NewInbound,Start|改 18faa1fe5 ≈e1144d856|ARCH-02 同路径|
|2359 ab0e167c1|route/conn.go|M +121/−27|CloseAll,NewConnection,NewPacketConnection,packetConnectionCopy,Attach…|改 7382be7ba ≈e1144d856|MEM-05 同路径|
|2359 ab0e167c1|route/network.go|M +10/−0|FlushSystemDNSCache,ReleaseMemory|改 3b5ae7770 ≈e1144d856|JJB-ARCH-03 同路径|
|2359 ab0e167c1|route/splice.go|A +321/−0|unwrapSpliceTarget,spliceClose,spliceConnection,unwrapSpliceSource,takeCached…|同  ≈e1144d856|JJB-ARCH-03 同路径|
|2359 ab0e167c1|service/oomkiller/promote.go|M +3/−3|PromoteDraft,draftNotable,promoteDirectory|同  ≈e1144d856|同路径|
|2359 ab0e167c1|service/oomkiller/recorder.go|M +1/−1|WriteReport|改 14d9325d5 ≈e1144d856|同路径|
|2359 ab0e167c1|service/oomkiller/service.go|M +13/−3|NewService,MemoryPressure,startTimer|改 ea1d4fbac ≈e1144d856|同路径|
|2359 ab0e167c1|service/oomkiller/timer.go|M +101/−13|buildTimerConfig,newAdaptiveTimer,poll,resetDue,releaseIdleMemory…|改  ≈e1144d856|同路径|
|2360 ea1d4fbac|include/openconnect_stub.go|M +0/−3||同  ≈10b0c6df0|同路径|
|2360 ea1d4fbac|include/openvpn_stub.go|M +0/−6||同  ≈10b0c6df0|同路径|
|2360 ea1d4fbac|protocol/openconnect/client.go|M +12/−10|NewEndpoint,Start|改 93ac25d89 ≈10b0c6df0|同路径|
|2360 ea1d4fbac|protocol/openvpn/client.go|M +12/−10|NewClientEndpoint,Start|改 93ac25d89 ≈10b0c6df0|同路径|
|2360 ea1d4fbac|protocol/openvpn/server.go|M +12/−9|NewServerEndpoint,validateServerTopology,Start|改 93ac25d89 ≈10b0c6df0|同路径|
|2360 ea1d4fbac|protocol/tailscale/certificate.go|M +1/−1||改 916921c7f ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/certificate_provider.go|M +1/−1||改 4f4244285 ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/dns_transport.go|M +1/−1||改 012bf35a2 ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/endpoint.go|M +35/−139|NewEndpoint,Start,postStart,DialContext,listenPacketWithAddress…|改 0dc59c075 ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/hostinfo_tvos.go|M +1/−1||离 916921c7f ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/ping.go|M +1/−1||改 916921c7f ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/port.go|M +1/−1||改 93ac25d89 ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/status.go|M +1/−1||改 916921c7f ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/taildrop.go|M +1/−1||改 92ea9a04f ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/taildrop_send.go|M +1/−1||改 92ea9a04f ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tailssh/recording.go|M +1/−1||离 485c2f531 ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tailssh/server.go|M +1/−1||改 485c2f531 ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tailssh/server_helper_unix.go|M +1/−1||改 485c2f531 ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tailssh/server_helper_windows.go|M +1/−1||改 485c2f531 ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tailssh/session.go|M +1/−1||改 d47385bdf ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tailssh/session_android.go|M +1/−1||同 b7cc4b827 ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tailssh/session_direct.go|M +1/−1||同 b7cc4b827|FIX-08 protocol/tailscale/endpoint.go|
|2360 ea1d4fbac|protocol/tailscale/tailssh/session_ios.go|M +1/−1||同  ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tailssh/session_platform.go|M +1/−1||改 d47385bdf ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tailssh/session_unix.go|M +1/−1||同 b7cc4b827 ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tailssh/session_windows.go|M +1/−1||改 d47385bdf ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tailssh/switch_user_linux.go|M +1/−1||同  ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tailssh/switch_user_other.go|M +1/−1||同  ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tailssh/user.go|M +1/−1||改 485c2f531 ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tailssh/user_android.go|M +1/−1||同 b7cc4b827 ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tailssh/user_unix.go|M +1/−1||改 916921c7f ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tailssh/user_windows.go|M +1/−1||同 b7cc4b827 ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tun_device_unix.go|M +1/−1||离 92ea9a04f ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/tailscale/tun_device_windows.go|M +1/−1||离 92ea9a04f ≈10b0c6df0|FIX-08 同路径|
|2360 ea1d4fbac|protocol/wireguard/endpoint.go|M +5/−1|NewEndpoint,Start|改 dbc7a42e7 ≈10b0c6df0|ARCH-01/FIX-01 同路径|
|2360 ea1d4fbac|service/derp/service.go|M +1/−1||改 0dc59c075 ≈10b0c6df0|同路径|
|2360 ea1d4fbac|service/oomkiller/service.go|M +8/−0|NewService,MemoryPressure|改  ≈10b0c6df0|同路径|
|2360 ea1d4fbac|transport/openconnect/device.go|M +31/−17|NewDevice,newStack|离 93ac25d89 ≈10b0c6df0|未定位|
|2360 ea1d4fbac|transport/openconnect/device_stack.go|M +44/−269|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 93ac25d89 ≈10b0c6df0|未定位|
|2360 ea1d4fbac|transport/openconnect/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离  ≈10b0c6df0|未定位|
|2360 ea1d4fbac|transport/openconnect/device_system.go|M +21/−36|newSystemDevice,startLocked,writePacket,interfaceDialer,DialContext|离 93ac25d89 ≈10b0c6df0|未定位|
|2360 ea1d4fbac|transport/openconnect/device_system_stack.go|M +6/−8|newSystemDevice,newStackDevice,Close|离 93ac25d89 ≈10b0c6df0|未定位|
|2360 ea1d4fbac|transport/openvpn/device.go|M +31/−17|NewDevice,newStack|离 93ac25d89 ≈10b0c6df0|未定位|
|2360 ea1d4fbac|transport/openvpn/device_stack.go|M +41/−266|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 93ac25d89 ≈10b0c6df0|未定位|
|2360 ea1d4fbac|transport/openvpn/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离  ≈10b0c6df0|未定位|
|2360 ea1d4fbac|transport/openvpn/device_system.go|M +21/−39|newSystemDevice,startLocked,UpdateConfiguration,writePacket,interfaceDialer…|离 93ac25d89 ≈10b0c6df0|未定位|
|2360 ea1d4fbac|transport/openvpn/device_system_stack.go|M +6/−8|newSystemDevice,newStackDevice,Close|离 93ac25d89 ≈10b0c6df0|未定位|
|2360 ea1d4fbac|transport/wireguard/device.go|M +26/−5|NewDevice,newStack,deviceAddresses|离 79039a22f ≈10b0c6df0|ARCH-01/FIX-01 同路径|
|2360 ea1d4fbac|transport/wireguard/device_stack.go|M +58/−239|DialContext,bindAddress,SetDevice,File,Read…|离 79039a22f ≈10b0c6df0|ARCH-01/FIX-01 同路径|
|2360 ea1d4fbac|transport/wireguard/device_stack_gonet.go|D +0/−74|DialTCPWithBind|离  ≈10b0c6df0|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2360 ea1d4fbac|transport/wireguard/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离  ≈10b0c6df0|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2360 ea1d4fbac|transport/wireguard/device_system.go|M +5/−19|Start|离 79039a22f ≈10b0c6df0|ARCH-01/FIX-01 同路径|
|2360 ea1d4fbac|transport/wireguard/device_system_stack.go|M +68/−192|newSystemStackDevice,Write,Close,writeStack,isLocalDestination…|离 79039a22f ≈10b0c6df0|ARCH-01/FIX-01 同路径|
|2360 ea1d4fbac|transport/wireguard/endpoint.go|M +17/−11|NewEndpoint,Initialize,Close|离 42566a5bf ≈10b0c6df0|ARCH-01/FIX-01 同路径|
|2361 0dc59c075|cmd/sing-box/cmd_generate_tailcat.go|A +42/−0|init,generateTailcatKey|同  ≈bd358c670|同路径|
|2361 0dc59c075|constant/proxy.go|M +3/−0|ProxyDisplayName|改 93ac25d89 ≈bd358c670|同路径|
|2361 0dc59c075|include/registry.go|M +2/−0|InboundRegistry,OutboundRegistry|改 93ac25d89 ≈bd358c670|同路径|
|2361 0dc59c075|include/tailscale.go|M +10/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同  ≈bd358c670|FIX-08 同路径|
|2361 0dc59c075|include/tailscale_stub.go|M +14/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同  ≈bd358c670|FIX-08 同路径|
|2361 0dc59c075|option/tailcat.go|A +74/−0|MarshalJSON,UnmarshalJSON,DescribeSchema|改 bc8634055 ≈bd358c670|同路径|
|2361 0dc59c075|option/tailscale.go|M +2/−0||改 916921c7f ≈bd358c670|FIX-08 同路径|
|2361 0dc59c075|protocol/tailscale/endpoint.go|M +13/−135|Start,start,listenPacket,postStart|改 42566a5bf ≈bd358c670|FIX-08 同路径|
|2361 0dc59c075|protocol/tailscale/system_binding.go|A +149/−0|newSystemBinding,hooks,watch|离 916921c7f ≈bd358c670|FIX-08 同路径|
|2361 0dc59c075|protocol/tailscale/tailcat_derp.go|A +171/−0|newTailcatDERP,start,resolve,fetchMap,staleOr…|改 367438220 ≈bd358c670|FIX-08 同路径|
|2361 0dc59c075|protocol/tailscale/tailcat_disco.go|A +101/−0|isTailcatMeowPacket,isTailcatMeowedPacket,encodeTailcatMeowPing,encodeTailcatMeowed,parseTailcatMeowPing…|离 916921c7f ≈bd358c670|FIX-08 同路径|
|2361 0dc59c075|protocol/tailscale/tailcat_inbound.go|A +251/−0|RegisterTailcatInbound,NewTailcatInbound,PublicKey,UserPublicKeys,References…|改 916921c7f ≈bd358c670|FIX-08 同路径|
|2361 0dc59c075|protocol/tailscale/tailcat_key.go|A +74/−0|NewTailcatPrivateKey,TailcatPublicKey,TailcatDiscoPrivateKey,DecodeTailcatKey,EncodeTailcatKey…|改 916921c7f ≈bd358c670|FIX-08 同路径|
|2361 0dc59c075|protocol/tailscale/tailcat_node.go|A +639/−0|newTailcatNode,buildFilter,start,close,selfNode…|改 92ea9a04f ≈bd358c670|FIX-08 同路径|
|2361 0dc59c075|protocol/tailscale/tailcat_outbound.go|A +438/−0|RegisterTailcatOutbound,NewTailcatOutbound,Start,closeNodeLocked,acquire…|改 b990a4df0 ≈bd358c670|FIX-08 同路径|
|2361 0dc59c075|service/derp/service.go|M +40/−0|NewService,Start|改 fad3f6651 ≈bd358c670|同路径|
|2362 0b0b9e884|common/process/searcher_windows.go|M +1/−1|Close|改 b636f4b79 ≈5f9ad75fb|同路径|
|2363 66019b502|option/rule.go|M +2/−2||改 83780b4a1 ≈71f8737c7|同路径|
|2363 66019b502|option/rule_dns.go|M +2/−2||改 83780b4a1 ≈71f8737c7|同路径|
|2363 66019b502|option/rule_set.go|M +2/−2||改 83780b4a1 ≈71f8737c7|同路径|
|2363 66019b502|schema/generator.go|M +33/−14|Describe,FlattenStruct,taggedFieldNode|改 83780b4a1 ≈71f8737c7|同路径|
|2363 66019b502|schema/schema.go|M +33/−0|DurationNode,IPAddressNode,IPPrefixNode,IPAddressOrPrefixNode|同  ≈71f8737c7|同路径|
|2364 55167590a|common/sniff/dns.go|M +65/−19|StreamDomainNameQuery,DomainNameQuery,verifyDNSQueryHeader|同  ≈32946849e|同路径|
|2365 18faa1fe5|protocol/tun/inbound.go|M +3/−0|routeAddressSetPrefixes|改 3b5ae7770 ≈36001cc46|ARCH-02 同路径|
|2366 736f6d227|common/badhttp/badhttp.go|A +36/−0|ReadRequest,URLSetPath,ParseBasicAuth,SourceAddress,ForwardedSource|改 0f829e32f ≈2c8be1ce8|同路径|
|2366 736f6d227|common/httpclient/http3_transport.go|M +20/−15|newHTTP3RoundTripper,markH3Broken,NewQUICConfig|改 b4311f4d3 ≈2c8be1ce8|ARCH-06 同路径|
|2366 736f6d227|common/sniff/http.go|M +2/−2|ReadRequest,NewReader|同  ≈2c8be1ce8|同路径|
|2366 736f6d227|dns/transport/https.go|M +2/−2|NewHTTPS|改 5fec816f2 ≈2c8be1ce8|FIX-04 同路径|
|2366 736f6d227|dns/transport/quic/http3.go|M +2/−2|NewHTTP3|改 65a820c80 ≈2c8be1ce8|FIX-04 同路径|
|2366 736f6d227|include/quic.go|M +1/−0||改 93ac25d89 ≈2c8be1ce8|同路径|
|2366 736f6d227|option/http.go|M +54/−17|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext,unmarshalHTTPClientVersionOptions,unmarshalHTTPVersionOptions…|改 e2e2a245b ≈2c8be1ce8|同路径|
|2366 736f6d227|option/simple.go|M +85/−3|Versions,MarshalJSON,UnmarshalJSONContext,DescribeSchema|改 ccff3057e ≈2c8be1ce8|同路径|
|2366 736f6d227|protocol/http/inbound.go|M +84/−23|NewInbound,Start,startHTTP3,NewConnection,newUserConnection…|改 93ac25d89 ≈2c8be1ce8|FIX-06 同路径|
|2366 736f6d227|protocol/http/outbound.go|M +101/−17|RegisterOutbound,NewOutbound,MultiplexEnabled,InterfaceUpdated,Start|改 93ac25d89 ≈2c8be1ce8|FIX-06 同路径|
|2366 736f6d227|protocol/http/quic/inbound_init.go|A +111/−0|init,SendDatagram,Close|离 93ac25d89 ≈2c8be1ce8|FIX-06 transport/http/forward.go|
|2366 736f6d227|protocol/hysteria2/realm.go|M +2/−2|NewRealmService|改 fad3f6651 ≈2c8be1ce8|同路径|
|2366 736f6d227|protocol/mixed/inbound.go|M +27/−25|NewInbound,Start,newConnection|同  ≈2c8be1ce8|同路径|
|2366 736f6d227|protocol/naive/inbound.go|M +3/−3|ServeHTTP|改 fad3f6651 ≈2c8be1ce8|同路径|
|2366 736f6d227|service/ssmapi/api.go|M +2/−2|Route|同  ≈2c8be1ce8|同路径|
|2366 736f6d227|transport/http/capsule.go|A +402/−0|readVarint,decodeVarint,varintLen,putVarint,readDatagramCapsule…|改 93ac25d89 ≈2c8be1ce8|FIX-06 同路径|
|2366 736f6d227|transport/http/client.go|A +403/−0|NewClient,ResolveVersion,MultiplexEnabled,http3Available,markHTTP3Broken…|改 93ac25d89 ≈2c8be1ce8|FIX-06 同路径|
|2366 736f6d227|transport/http/client_h2.go|A +127/−0|acquireHTTP2,connectHTTP2,roundTripHTTP2,connectAndClose|改 93ac25d89 ≈2c8be1ce8|FIX-06 同路径|
|2366 736f6d227|transport/http/client_h3.go|A +331/−0|init,newHTTP3Client,acquire,openStream,DialContext…|改 93ac25d89 ≈2c8be1ce8|FIX-06 同路径|
|2366 736f6d227|transport/http/connect_udp.go|A +178/−0|parseConnectUDPTarget,connectUDPURL,requestIsConnectUDP,serveConnectUDP,connectUDPHTTP1…|改 93ac25d89 ≈2c8be1ce8|FIX-06 同路径|
|2366 736f6d227|transport/http/extended_connect.go|A +14/−0|init|离 fdbdb5cad ≈2c8be1ce8|FIX-06 transport/http/client.go|
|2366 736f6d227|transport/http/forward.go|A +250/−0|closed,readResponse,closeErr,openUpstream,serveForward…|改 93ac25d89 ≈2c8be1ce8|FIX-06 同路径|
|2366 736f6d227|transport/http/header.go|A +82/−0|〔略〕|同  ≈2c8be1ce8|FIX-06 同路径|
|2366 736f6d227|transport/http/reader.go|A +65/−0|NewReader,setLimit,cachedConn,Read|同  ≈2c8be1ce8|FIX-06 同路径|
|2366 736f6d227|transport/http/server.go|A +124/−0|NewServer,ServeConnection,HTTP3Handler,finishConnection|改 93ac25d89 ≈2c8be1ce8|FIX-06 同路径|
|2366 736f6d227|transport/http/server_conn.go|A +173/−0|serve,serveRequest,serveConnect,reject,rejectAndClose…|改 93ac25d89 ≈2c8be1ce8|FIX-06 同路径|
|2366 736f6d227|transport/http/server_h2.go|A +277/−0|isHTTP2Preface,ConnectionState,serveHTTP2,ServeHTTP,serveConnect…|改 93ac25d89 ≈2c8be1ce8|FIX-06 同路径|
|2366 736f6d227|transport/http/stream_conn.go|A +108/−0|Read,Write,wrapError,CloseWrite,Close…|离 b4311f4d3 ≈2c8be1ce8|FIX-06 同路径|
|2366 736f6d227|transport/v2raygrpclite/server.go|M +2/−2|ServeHTTP|改 fad3f6651 ≈2c8be1ce8|同路径|
|2366 736f6d227|transport/v2rayhttp/client.go|M +2/−2|NewClient|改 35232d2e1 ≈2c8be1ce8|同路径|
|2366 736f6d227|transport/v2rayhttp/server.go|M +2/−2|ServeHTTP|改 b4311f4d3 ≈2c8be1ce8|同路径|
|2366 736f6d227|transport/v2rayhttpupgrade/client.go|M +2/−2|NewClient|改 0f829e32f ≈2c8be1ce8|同路径|
|2366 736f6d227|transport/v2rayhttpupgrade/server.go|M +2/−2|ServeHTTP|同  ≈2c8be1ce8|同路径|
|2366 736f6d227|transport/v2raywebsocket/client.go|M +2/−2|NewClient|改 0f829e32f ≈2c8be1ce8|同路径|
|2366 736f6d227|transport/v2raywebsocket/server.go|M +2/−2|ServeHTTP|同  ≈2c8be1ce8|同路径|
|2367 93ac25d89|constant/proxy.go|M +6/−0|ProxyDisplayName|改 a236f2c5b ≈102b4f6ee|同路径|
|2367 93ac25d89|include/quic.go|M +0/−1||同 7f7f00575 ≈102b4f6ee|同路径|
|2367 93ac25d89|include/registry.go|M +2/−0|EndpointRegistry|改 a236f2c5b ≈102b4f6ee|同路径|
|2367 93ac25d89|option/masque.go|A +121/−0|ResolvedVersion,MarshalJSON,UnmarshalJSONContext,DescribeSchema,Versions|改 1e4e09266 ≈102b4f6ee|ARCH-03/FIX-07 同路径|
|2367 93ac25d89|protocol/http/inbound.go|M +3/−23|NewInbound,Start|同  ≈102b4f6ee|FIX-06 同路径|
|2367 93ac25d89|protocol/http/outbound.go|M +2/−55|NewOutbound|改 b4311f4d3 ≈102b4f6ee|FIX-06 同路径|
|2367 93ac25d89|protocol/http/quic/inbound_init.go|D +0/−111|init,SendDatagram,Close|离  ≈102b4f6ee|FIX-06 transport/http/forward.go|
|2367 93ac25d89|protocol/masque/client.go|A +374/−0|NewClientEndpoint,Start,UpdateConfiguration,WriteInboundBuffers,InterfaceUpdated…|改 42566a5bf ≈102b4f6ee|ARCH-03/FIX-07 同路径|
|2367 93ac25d89|protocol/masque/endpoint.go|A +122/−0|RegisterEndpoint,newDeviceOptions,newConnection,newPacketConnection,newDNSPacket…|改 79039a22f ≈102b4f6ee|ARCH-03/FIX-07 同路径|
|2367 93ac25d89|protocol/masque/server.go|A +325/−0|NewServerEndpoint,resolve,Start,NewConnection,WriteInboundBuffers…|改 79039a22f ≈102b4f6ee|ARCH-03/FIX-07 同路径|
|2367 93ac25d89|protocol/openconnect/client.go|M +14/−11|NewEndpoint,handleTunnelConfiguration,Start|改 42566a5bf ≈102b4f6ee|同路径|
|2367 93ac25d89|protocol/openvpn/client.go|M +18/−11|NewClientEndpoint,handleTunnelConfiguration,Start|改 42566a5bf ≈102b4f6ee|同路径|
|2367 93ac25d89|protocol/openvpn/server.go|M +14/−12|NewServerEndpoint,Start,writeRouteMisses|改 79039a22f ≈102b4f6ee|同路径|
|2367 93ac25d89|protocol/tailscale/port.go|M +1/−1|WritePackets|改 dbc7a42e7 ≈102b4f6ee|FIX-08 同路径|
|2367 93ac25d89|transport/device/device.go|A +194/−0|New,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|改 79039a22f ≈102b4f6ee|同路径|
|2367 93ac25d89|transport/device/stack.go|A +148/−0|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|改 79039a22f ≈102b4f6ee|同路径|
|2367 93ac25d89|transport/device/system.go|A +398/−0|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|改 79039a22f ≈102b4f6ee|同路径|
|2367 93ac25d89|transport/device/system_stack.go|A +116/−0|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|改 79039a22f ≈102b4f6ee|同路径|
|2367 93ac25d89|transport/http/capsule.go|M +39/−26|readVarint,ReadVarint,decodeVarint,DecodeVarint,varintLen…|改 79039a22f ≈102b4f6ee|FIX-06 同路径|
|2367 93ac25d89|transport/http/client.go|M +99/−72|NewClientWithTLS,NewClient,ResetConnections,connect,buildRequestHeader…|改 fdbdb5cad ≈102b4f6ee|FIX-06 同路径|
|2367 93ac25d89|transport/http/client_h2.go|M +1/−10|connectHTTP2,roundTripHTTP2|改 fdbdb5cad ≈102b4f6ee|FIX-06 同路径|
|2367 93ac25d89|transport/http/client_h3.go|M +13/−19|newHTTP3Client,openStream,DialContext,ListenPacket,OpenTunnel…|改 b4311f4d3 ≈102b4f6ee|FIX-06 同路径|
|2367 93ac25d89|transport/http/connect_udp.go|M +3/−78|parseConnectUDPTarget,connectUDPURL,serveConnectUDP,connectUDPHTTP1,connectUDPHTTP2…|改 b4311f4d3 ≈102b4f6ee|FIX-06 同路径|
|2367 93ac25d89|transport/http/forward.go|M +2/−2|serveForward|改 a41900777 ≈102b4f6ee|FIX-06 同路径|
|2367 93ac25d89|transport/http/server.go|M +33/−3|NewServer,ServeConnection,HTTP3Handler,ConfigureTLS,ListenHTTP3|改 978dd58b1 ≈102b4f6ee|FIX-06 同路径|
|2367 93ac25d89|transport/http/server_conn.go|M +28/−21|serveRequest,serveConnect,reject,rejectAndClose,writeReject|改 978dd58b1 ≈102b4f6ee|FIX-06 同路径|
|2367 93ac25d89|transport/http/server_h2.go|M +28/−17|ServeHTTP|改 367438220 ≈102b4f6ee|FIX-06 同路径|
|2367 93ac25d89|transport/http/server_h3.go|A +109/−0|init,SendDatagram,Close|改 4890364d6 ≈102b4f6ee|FIX-06 同路径|
|2367 93ac25d89|transport/http/tunnel_client.go|A +170/−0|OpenTunnel,openTunnel,openTunnelHTTP1AndClose,openTunnelHTTP1,openTunnelHTTP2…|改 fdbdb5cad ≈102b4f6ee|FIX-06 同路径|
|2367 93ac25d89|transport/http/tunnel_server.go|A +160/−0|authenticate,upgradeTunnelHandler,Request,Source,Accept…|改 b4311f4d3 ≈102b4f6ee|FIX-06 同路径|
|2367 93ac25d89|transport/masque/capsule.go|A +166/−0|Contains,parseAddresses,parseVersion,parseRoutes,appendAddress…|改 a5e8a9d92 ≈102b4f6ee|ARCH-03/FIX-07 同路径|
|2367 93ac25d89|transport/masque/client.go|A +478/−0|NewClient,Start,Close,notifyStateLocked,loop…|改 79039a22f ≈102b4f6ee|ARCH-03/FIX-07 同路径|
|2367 93ac25d89|transport/masque/icmp.go|A +59/−0|packetAddresses,isControlProtocol,decrementHopLimit,buildICMPError|同  ≈102b4f6ee|ARCH-03/FIX-07 同路径|
|2367 93ac25d89|transport/masque/pool.go|A +63/−0|newAddressPool,usable,allocate,release|改 1d88c4072 ≈102b4f6ee|ARCH-03/FIX-07 同路径|
|2367 93ac25d89|transport/masque/server.go|A +432/−0|NewServer,NewTunnelRequest,releaseSession,lookup,Contains…|改 79039a22f ≈102b4f6ee|ARCH-03/FIX-07 同路径|
|2367 93ac25d89|transport/masque/session.go|A +250/−0|newSession,run,loopDatagram,loopSend,loopCapsule…|改 79039a22f ≈102b4f6ee|ARCH-03/FIX-07 同路径|
|2367 93ac25d89|transport/masque/template.go|A +237/−0|ParseTemplate,Expand,Match,parseTarget|同  ≈102b4f6ee|ARCH-03/FIX-07 同路径|
|2367 93ac25d89|transport/openconnect/configuration.go|A +42/−0|import,const|改 79039a22f ≈102b4f6ee|同路径|
|2367 93ac25d89|transport/openconnect/device.go|D +0/−220|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离  ≈102b4f6ee|未定位|
|2367 93ac25d89|transport/openconnect/device_stack.go|D +0/−147|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离  ≈102b4f6ee|未定位|
|2367 93ac25d89|transport/openconnect/device_system.go|D +0/−379|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离  ≈102b4f6ee|未定位|
|2367 93ac25d89|transport/openconnect/device_system_stack.go|D +0/−116|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离  ≈102b4f6ee|未定位|
|2367 93ac25d89|transport/openvpn/configuration.go|A +37/−0|const|改 79039a22f ≈102b4f6ee|同路径|
|2367 93ac25d89|transport/openvpn/device.go|D +0/−228|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离  ≈102b4f6ee|未定位|
|2367 93ac25d89|transport/openvpn/device_stack.go|D +0/−156|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离  ≈102b4f6ee|未定位|
|2367 93ac25d89|transport/openvpn/device_system.go|D +0/−400|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离  ≈102b4f6ee|未定位|
|2367 93ac25d89|transport/openvpn/device_system_stack.go|D +0/−117|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离  ≈102b4f6ee|未定位|
|2367 93ac25d89|transport/wireguard/port.go|M +1/−1|WritePackets|离 dbc7a42e7 ≈102b4f6ee|ARCH-01/FIX-01 同路径|
|2368 d1979042c|common/httpclient/apple_transport_darwin.go|M +73/−40|verifyApplePinnedPublicKeySHA256,splitApplePinnedHashes,box_apple_http_verify_public_key_sha256,verifyApplePinnedCertificate,box_apple_http_verify_pinned_certificate…|改 ccff3057e ≈9a8935de4|ARCH-06 同路径|
|2368 d1979042c|common/httpclient/apple_transport_darwin.h|M +7/−3||同  ≈9a8935de4|ARCH-06 同路径|
|2368 d1979042c|common/tls/apple_client_platform.go|M +2/−2|ClientHandshake|同  ≈9a8935de4|LXPORT-04 同路径|
|2368 d1979042c|common/tls/reality_server.go|M +1/−0|NewRealityServer|改  ≈9a8935de4|LXPORT-04 同路径|
|2368 d1979042c|common/tls/std_client.go|M +18/−15|newSTDClient,verifyConnection,VerifyPublicKeySHA256,VerifyPinnedCertificate|改 7382be7ba ≈9a8935de4|LXPORT-04 同路径|
|2368 d1979042c|common/tls/std_server.go|M +9/−8|NewSTDServer|改 4f4244285 ≈9a8935de4|LXPORT-04 同路径|
|2368 d1979042c|common/tls/system_client.go|M +2/−2|ValidateSystemTLSOptions|改 7382be7ba ≈9a8935de4|LXPORT-04 同路径|
|2368 d1979042c|common/tls/system_client_engine.go|M +4/−1|clone,newSystemTLSConfig|改 0f829e32f ≈9a8935de4|LXPORT-04 同路径|
|2368 d1979042c|common/tls/utls_client.go|M +3/−3|newUTLSClient|改 5fec816f2 ≈9a8935de4|LXPORT-04 同路径|
|2368 d1979042c|common/tls/windows_client.go|M +2/−2|ClientHandshake|改 b3a595725 ≈9a8935de4|LXPORT-04 同路径|
|2368 d1979042c|option/tls.go|M +2/−0||改 7382be7ba ≈9a8935de4|同路径|
|2369 fdbdb5cad|transport/http/client.go|M +1/−0|New|改 b4311f4d3 ≈fc9063b44|FIX-06 同路径|
|2369 fdbdb5cad|transport/http/client_h2.go|M +5/−10|acquireHTTP2,roundTripHTTP2|改 b4311f4d3 ≈fc9063b44|FIX-06 同路径|
|2369 fdbdb5cad|transport/http/client_h2_legacy.go|A +34/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip|离 35232d2e1 ≈fc9063b44|FIX-06 同路径|
|2369 fdbdb5cad|transport/http/client_h2_wrap.go|A +47/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip,http2RoundTrip…|离 b4311f4d3 ≈fc9063b44|FIX-06 同路径|
|2369 fdbdb5cad|transport/http/extended_connect.go|D +0/−14|init|离  ≈fc9063b44|FIX-06 transport/http/client.go|
|2369 fdbdb5cad|transport/http/extended_connect_legacy.go|A +18/−0|init|改 b70597736 ≈fc9063b44|FIX-06 同路径|
|2369 fdbdb5cad|transport/http/extended_connect_wrap_badlinkname.go|A +17/−0|init|改 b70597736 ≈fc9063b44|FIX-06 transport/http/client.go|
|2369 fdbdb5cad|transport/http/extended_connect_wrap_stub.go|A +5/−0||离 b70597736 ≈fc9063b44|FIX-06 transport/http/client.go|
|2369 fdbdb5cad|transport/http/tunnel_client.go|M +4/−1|openTunnel|改 b4311f4d3 ≈fc9063b44|FIX-06 同路径|
|2371 3b5ae7770|adapter/network.go|M +2/−0|RegisterBridgeInterface,BridgeInterfaces|改 012bf35a2 ≈72446e1f4|同路径|
|2371 3b5ae7770|experimental/libbox/redirect.go|M +3/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 0c6b29bb9 ≈72446e1f4|MEM-07 同路径|
|2371 3b5ae7770|protocol/bridge/backend_linux.go|M +49/−99|newBackend,Start,start,startPlatform,batchReadLoop…|改 c2f8209dc ≈72446e1f4|同路径|
|2371 3b5ae7770|protocol/bridge/netfilter_linux.go|M +149/−21|cleanupBridgeIptablesTable,setupBridgeFamily,removeBridgeFamily,bridgeFamilyRoute,bridgeFamilyRules…|改 c2f8209dc ≈72446e1f4|同路径|
|2371 3b5ae7770|protocol/bridge/service_linux.go|M +23/−66|start,syncEgressFamilyLocked,Close|改 c2f8209dc ≈72446e1f4|同路径|
|2371 3b5ae7770|protocol/tun/inbound.go|M +1/−0|Start|改 3c5858f69 ≈72446e1f4|ARCH-02 同路径|
|2371 3b5ae7770|route/network.go|M +16/−0|AutoRedirectOutputMark,RegisterBridgeInterface,BridgeInterfaces|改 3c5858f69 ≈72446e1f4|JJB-ARCH-03 同路径|
|2372 83780b4a1|cmd/internal/tun_bench/main.go|D +0/−284|main,main0,runTests,testOnce,Write|离  ≈6fd308120|未定位|
|2372 83780b4a1|cmd/sing-box/cmd_geoip_export.go|M +9/−2|geoipExport|改 4890364d6 ≈6fd308120|同路径|
|2372 83780b4a1|common/srs/binary.go|M +9/−15|readDefaultRule,writeRuleItemUint16,writeRuleItemCIDR|改 367438220 ≈6fd308120|同路径|
|2372 83780b4a1|option/rule.go|M +2/−2||改 012bf35a2 ≈6fd308120|同路径|
|2372 83780b4a1|option/rule_dns.go|M +2/−2||改 012bf35a2 ≈6fd308120|同路径|
|2372 83780b4a1|option/rule_set.go|M +2/−2||改 38cab3be5 ≈6fd308120|同路径|
|2372 83780b4a1|route/rule/rule_item_cidr.go|M +12/−19|NewIPCIDRItem|同  ≈6fd308120|JJB-ARCH-03 同路径|
|2372 83780b4a1|schema/generator.go|M +8/−13|FlattenStruct,taggedFieldNode|同  ≈6fd308120|同路径|
|2373 012bf35a2|adapter/dns.go|M +6/−0|ServerAddresses,SearchDomains|改 2d6273d73 ≈bb07e234d|同路径|
|2373 012bf35a2|adapter/network.go|M +6/−5|NormalizeWIFIBSSID|改 3c5858f69 ≈bb07e234d|同路径|
|2373 012bf35a2|dns/transport/dhcp/dhcp.go|M +41/−6|RegisterTransport,Reset,ServerAddresses,SearchDomains,exchangeCold…|改 9a23309c8 ≈bb07e234d|FIX-04 同路径|
|2373 012bf35a2|dns/transport/local/local.go|M +18/−0|useSystemResolver,ServerAddresses,SearchDomains|改 4dac486d5 ≈bb07e234d|FIX-04 同路径|
|2373 012bf35a2|dns/transport/local/local_resolved.go|M +2/−0|ServerAddresses|改 9a23309c8 ≈bb07e234d|FIX-04 同路径|
|2373 012bf35a2|dns/transport/local/local_resolved_linux.go|M +14/−4|Environment,ServerAddresses,createResolvedServerSet|改 9a23309c8 ≈bb07e234d|FIX-04 同路径|
|2373 012bf35a2|experimental/libbox/dns.go|M +30/−0|PreferredDomain,ServerAddresses,SearchDomains|改 9a23309c8 ≈bb07e234d|MEM-07 同路径|
|2373 012bf35a2|experimental/libbox/platform.go|M +5/−4||改 ff432d51f ≈bb07e234d|MEM-07 同路径|
|2373 012bf35a2|experimental/libbox/service.go|M +3/−2|NetworkInterfaces|改 ff432d51f ≈bb07e234d|MEM-07 同路径|
|2373 012bf35a2|option/rule.go|M +2/−0||改 28b84435e ≈bb07e234d|同路径|
|2373 012bf35a2|option/rule_dns.go|M +2/−0||改 af6578382 ≈bb07e234d|同路径|
|2373 012bf35a2|protocol/openconnect/dns_transport.go|M +22/−0|Start,updateConfiguration,Reset,ServerAddresses,SearchDomains…|改 3e0df81dd ≈bb07e234d|同路径|
|2373 012bf35a2|protocol/openvpn/dns_transport.go|M +24/−0|Start,updateResolvers,failResolverUpdate,Raw,ServerAddresses…|改 3e0df81dd ≈bb07e234d|同路径|
|2373 012bf35a2|protocol/tailscale/dns_transport.go|M +29/−0|Start,updateDNSServers,Raw,ServerAddresses,SearchDomains…|改 5fec816f2 ≈bb07e234d|FIX-08 同路径|
|2373 012bf35a2|route/rule/rule_default.go|M +10/−0|NewDefaultRule|改 af6578382 ≈bb07e234d|JJB-ARCH-03 同路径|
|2373 012bf35a2|route/rule/rule_dns.go|M +10/−0|NewDefaultDNSRule|改 af6578382 ≈bb07e234d|JJB-ARCH-03 同路径|
|2373 012bf35a2|route/rule/rule_item_dns_search_domain.go|A +72/−0|NewDNSSearchDomainItem,Start,Match,String|同  ≈bb07e234d|JJB-ARCH-03 同路径|
|2373 012bf35a2|route/rule/rule_item_dns_server_address.go|A +78/−0|NewDNSServerAddressItem,Start,Match,String|同  ≈bb07e234d|JJB-ARCH-03 同路径|
|2373 012bf35a2|service/resolved/transport.go|M +42/−0|Environment,ServerAddresses,SearchDomains|改 4dac486d5 ≈bb07e234d|同路径|
|2374 42566a5bf|protocol/masque/client.go|M +3/−1|OnDemand|改 79039a22f ≈fdba2a507|ARCH-03/FIX-07 同路径|
|2374 42566a5bf|protocol/openconnect/client.go|M +3/−1|OnDemand|改 79039a22f ≈fdba2a507|同路径|
|2374 42566a5bf|protocol/openvpn/client.go|M +3/−1|OnDemand|改 79039a22f ≈fdba2a507|同路径|
|2374 42566a5bf|protocol/tailscale/endpoint.go|M +9/−3|SetKeepIdleConnections,awaitRunning|改 b12821dcb ≈fdba2a507|FIX-08 同路径|
|2374 42566a5bf|transport/wireguard/endpoint.go|M +1/−1|SetIdle|离 79039a22f ≈fdba2a507|ARCH-01/FIX-01 同路径|
|2376 79039a22f|protocol/bridge/backend_darwin.go|M +15/−23|WritePackets,batchReadLoop|改 98228c11a ≈ee76c985c|同路径|
|2376 79039a22f|protocol/masque/client.go|M +5/−1|WriteInboundBuffers,FrontHeadroom,WritePackets|改 dbc7a42e7 ≈ee76c985c|ARCH-03/FIX-07 同路径|
|2376 79039a22f|protocol/masque/endpoint.go|M +14/−14|newDeviceOptions|改 3c5858f69 ≈ee76c985c|ARCH-03/FIX-07 同路径|
|2376 79039a22f|protocol/masque/server.go|M +15/−1|NewServerEndpoint,WriteInboundBuffers,FrontHeadroom,NewOutboundQueue,WritePackets|改 dbc7a42e7 ≈ee76c985c|ARCH-03/FIX-07 同路径|
|2376 79039a22f|protocol/openconnect/client.go|M +15/−14|NewEndpoint|改 dbc7a42e7 ≈ee76c985c|同路径|
|2376 79039a22f|protocol/openvpn/client.go|M +19/−15|NewClientEndpoint,buildClientDataChannelOptions|改 dbc7a42e7 ≈ee76c985c|同路径|
|2376 79039a22f|protocol/openvpn/server.go|M +40/−30|NewServerEndpoint,Start,buildServerOptions,buildStaticKeyServerOptions,WritePackets…|改 dbc7a42e7 ≈ee76c985c|同路径|
|2376 79039a22f|transport/device/device.go|M +38/−28|newStack,processInboundBuffers,DetachReturn,ReturnPath,FrontHeadroom|改 dbc7a42e7 ≈ee76c985c|同路径|
|2376 79039a22f|transport/device/stack.go|M +15/−5|PortMTU,NewOutboundQueue|改 dbc7a42e7 ≈ee76c985c|同路径|
|2376 79039a22f|transport/device/system.go|M +32/−25|newSystemDevice,readLoop,readLoopLinux,blockIPv6Enabled,FrontHeadroom|改 dbc7a42e7 ≈ee76c985c|同路径|
|2376 79039a22f|transport/device/system_stack.go|M +5/−0|packetDestination,NewOutboundQueue|改 a33e0f51c ≈ee76c985c|同路径|
|2376 79039a22f|transport/http/capsule.go|M +31/−0|WriteDatagramCapsule,WriteDatagramCapsules|改 b4311f4d3 ≈ee76c985c|FIX-06 同路径|
|2376 79039a22f|transport/masque/client.go|M +12/−11|connect,WritePacketBuffers,handlePacket,handlePacketTooBig|改 a33e0f51c ≈ee76c985c|ARCH-03/FIX-07 同路径|
|2376 79039a22f|transport/masque/server.go|M +62/−18|NewTunnelRequest,releaseSession,lookup,route,RouteOutbound…|改 a33e0f51c ≈ee76c985c|ARCH-03/FIX-07 同路径|
|2376 79039a22f|transport/masque/session.go|M +54/−77|newSession,run,loopDatagram,loopSend,readDatagramCapsule…|改 1e4e09266 ≈ee76c985c|ARCH-03/FIX-07 同路径|
|2376 79039a22f|transport/openconnect/configuration.go|M +1/−6||同  ≈ee76c985c|同路径|
|2376 79039a22f|transport/openvpn/configuration.go|M +1/−4||同  ≈ee76c985c|同路径|
|2376 79039a22f|transport/wireguard/device.go|M +1/−1|SetDevice|离 dbc7a42e7 ≈ee76c985c|ARCH-01/FIX-01 同路径|
|2376 79039a22f|transport/wireguard/device_peer_router.go|A +122/−0|newPeerRouter,setPeers,route,writeUnrouted,close…|离 916921c7f ≈ee76c985c|ARCH-01/FIX-01 同路径|
|2376 79039a22f|transport/wireguard/device_stack.go|M +15/−10|newStackDevice,Inet6Address,SetDevice,File,Write…|离 dbc7a42e7 ≈ee76c985c|ARCH-01/FIX-01 同路径|
|2376 79039a22f|transport/wireguard/device_system.go|M +1/−1|Inet6Address,SetDevice|离 dbc7a42e7 ≈ee76c985c|ARCH-01/FIX-01 同路径|
|2376 79039a22f|transport/wireguard/device_system_stack.go|M +13/−35|newSystemStackDevice,SetDevice,Write,isLocalDestination,inputPackets|离 916921c7f ≈ee76c985c|ARCH-01/FIX-01 同路径|
|2376 79039a22f|transport/wireguard/endpoint.go|M +16/−13|NewEndpoint,Start|离 043353652 ≈ee76c985c|ARCH-01/FIX-01 同路径|
|2377 367438220|common/srs/binary.go|M +9/−2|writeRule,writeDefaultRule,writeLogicalRule|改 4890364d6 ≈be0456e75|同路径|
|2377 367438220|protocol/tailscale/tailcat_derp.go|M +12/−2|resolve|改 92ea9a04f ≈be0456e75|FIX-08 同路径|
|2377 367438220|transport/http/server_h2.go|M +2/−2|serveForward|改 b4311f4d3 ≈be0456e75|FIX-06 同路径|
|2379 dbc7a42e7|common/kernelports/pool.go|A +47/−0|ranges,PortSelectorRanges,ExpandSelectorRanges,Contains,ReleaseSelector|同  ≈248cbc9fa|同路径|
|2379 dbc7a42e7|common/kernelports/pool_darwin.go|A +17/−0|ephemeralRange|同  ≈248cbc9fa|同路径|
|2379 dbc7a42e7|common/kernelports/pool_linux.go|A +29/−0|ephemeralRange|同  ≈248cbc9fa|同路径|
|2379 dbc7a42e7|common/kernelports/pool_unix.go|A +87/−0|New,Acquire,ReserveSelector,Close|同  ≈248cbc9fa|同路径|
|2379 dbc7a42e7|common/kernelports/pool_unix_other.go|A +7/−0|ephemeralRange|同  ≈248cbc9fa|同路径|
|2379 dbc7a42e7|common/kernelports/pool_windows.go|A +121/−0|New,Acquire,ReserveSelector,Close|同  ≈248cbc9fa|同路径|
|2379 dbc7a42e7|protocol/bridge/backend_windows.go|M +99/−31|start,egressLabel,acquireReservations,selectorRanges,PortSelectorRanges…|同  ≈248cbc9fa|同路径|
|2379 dbc7a42e7|protocol/bridge/outbound.go|M +2/−5|PortMTU,PortSelectorRange,UpstreamPort|同  ≈248cbc9fa|同路径|
|2379 dbc7a42e7|protocol/bridge/reservation_windows.go|D +0/−73|acquirePortReservation,Close|离  ≈248cbc9fa|未定位|
|2379 dbc7a42e7|protocol/masque/client.go|M +4/−0|PortMTU,UpstreamPort|改 a33e0f51c ≈248cbc9fa|ARCH-03/FIX-07 同路径|
|2379 dbc7a42e7|protocol/masque/server.go|M +4/−0|PortMTU,UpstreamPort|改 a33e0f51c ≈248cbc9fa|ARCH-03/FIX-07 同路径|
|2379 dbc7a42e7|protocol/openconnect/client.go|M +4/−0|PortMTU,UpstreamPort|改 3c5858f69 ≈248cbc9fa|同路径|
|2379 dbc7a42e7|protocol/openvpn/client.go|M +4/−0|PortMTU,UpstreamPort|改 3c5858f69 ≈248cbc9fa|同路径|
|2379 dbc7a42e7|protocol/openvpn/server.go|M +4/−0|PortMTU,UpstreamPort|改 3c5858f69 ≈248cbc9fa|同路径|
|2379 dbc7a42e7|protocol/tailscale/port.go|M +7/−0|PortMTU,UpstreamPort|改 3c5858f69 ≈248cbc9fa|FIX-08 同路径|
|2379 dbc7a42e7|protocol/wireguard/endpoint.go|M +4/−0|PortMTU,UpstreamPort|改 3c5858f69 ≈248cbc9fa|ARCH-01/FIX-01 同路径|
|2379 dbc7a42e7|route/route.go|M +1/−1|preMatchFlow|改 3c5858f69 ≈248cbc9fa|JJB-ARCH-03 同路径|
|2379 dbc7a42e7|transport/device/device.go|M +1/−0|UpstreamPort|改 a33e0f51c ≈248cbc9fa|同路径|
|2379 dbc7a42e7|transport/device/stack.go|M +4/−0|PortMTU,UpstreamPort|改 a33e0f51c ≈248cbc9fa|同路径|
|2379 dbc7a42e7|transport/device/system.go|M +29/−5|Start,PortMTU,UpstreamPort|改 76b2bf1af ≈248cbc9fa|同路径|
|2379 dbc7a42e7|transport/wireguard/device.go|M +1/−0|UpstreamPort|离 916921c7f ≈248cbc9fa|ARCH-01/FIX-01 同路径|
|2379 dbc7a42e7|transport/wireguard/device_stack.go|M +4/−0|Inet6Address,UpstreamPort|离 9289671ca ≈248cbc9fa|ARCH-01/FIX-01 同路径|
|2379 dbc7a42e7|transport/wireguard/device_system.go|M +22/−0|SetDevice,UpstreamPort,Start,Close|离 92ea9a04f ≈248cbc9fa|ARCH-01/FIX-01 同路径|
|2379 dbc7a42e7|transport/wireguard/port.go|M +4/−0|PortMTU,UpstreamPort|离 916921c7f ≈248cbc9fa|ARCH-01/FIX-01 同路径|
|2380 4dac486d5|dns/transport/dhcp/dhcp_shared.go|M +5/−19|newNameExchanger,nameList,avoidDNS|同  ≈ee7ab3656|FIX-04 同路径|
|2380 4dac486d5|dns/transport/exchange_strategy.go|M +7/−0|restoreOriginalQuestion,ValidateQuestionName|改 3e0df81dd ≈ee7ab3656|FIX-04 同路径|
|2380 4dac486d5|dns/transport/local/local.go|M +1/−1|ExchangeAsync|改 9a23309c8 ≈ee7ab3656|FIX-04 同路径|
|2380 4dac486d5|dns/transport/local/local_shared.go|M +11/−24|serverSetFor,exchangeAsync,newNameExchanger|同  ≈ee7ab3656|FIX-04 同路径|
|2380 4dac486d5|dns/transport/local/systemconfig/config.go|M +2/−46|Equal,ServerOffset,NameList,avoidDNS|同  ≈ee7ab3656|FIX-04 同路径|
|2380 4dac486d5|dns/transport/local/systemconfig/source_resolv.go|M +0/−6|Close,readResolvConfig|同  ≈ee7ab3656|FIX-04 同路径|
|2380 4dac486d5|dns/transport/local/systemconfig/source_windows.go|M +0/−1|Close|同  ≈ee7ab3656|FIX-04 同路径|
|2380 4dac486d5|option/resolved.go|M +0/−1||同  ≈ee7ab3656|同路径|
|2380 4dac486d5|service/resolved/service.go|M +0/−53|onNetworkUpdate,nameList,avoidDNS|同  ≈ee7ab3656|同路径|
|2380 4dac486d5|service/resolved/transport.go|M +9/−32|NewTransport,ExchangeAsync,newNameExchanger|同  ≈ee7ab3656|同路径|
|2381 a33e0f51c|protocol/masque/client.go|M +10/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 3c5858f69 ≈dee4b6633|ARCH-03/FIX-07 同路径|
|2381 a33e0f51c|protocol/masque/server.go|M +6/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 3c5858f69 ≈dee4b6633|ARCH-03/FIX-07 同路径|
|2381 a33e0f51c|transport/device/device.go|M +1/−0|WaitWriteInboundBuffers|改 98228c11a ≈dee4b6633|同路径|
|2381 a33e0f51c|transport/device/stack.go|M +8/−0|WriteInboundBuffers,WaitWriteInboundBuffers,writeBuffers,waitWriteBuffers|改 8021ee671 ≈dee4b6633|同路径|
|2381 a33e0f51c|transport/device/system_stack.go|M +12/−4|UpdateConfiguration,writeBuffers,WaitWriteInboundBuffers|改 76b2bf1af ≈dee4b6633|同路径|
|2381 a33e0f51c|transport/masque/client.go|M +2/−1|handlePacket|改 b4311f4d3 ≈dee4b6633|ARCH-03/FIX-07 同路径|
|2381 a33e0f51c|transport/masque/server.go|M +2/−1|handlePacket|改 1d88c4072 ≈dee4b6633|ARCH-03/FIX-07 同路径|
|2385 3c5858f69|adapter/host.go|A +92/−0|JudgeHostFlow,flowNetworkName,NewFlowLogger,AttachFlow,CountForward…|改  ≈54ce02ac8|同路径|
|2385 3c5858f69|adapter/network.go|M +2/−0|RegisterHostPort,HostPort|改 af6578382 ≈54ce02ac8|同路径|
|2385 3c5858f69|adapter/router.go|M +2/−10|flowNetworkName|改 b636f4b79 ≈54ce02ac8|同路径|
|2385 3c5858f69|protocol/masque/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 1e4e09266 ≈54ce02ac8|ARCH-03/FIX-07 同路径|
|2385 3c5858f69|protocol/masque/endpoint.go|M +9/−4|RegisterEndpoint,newDNSPacket,judgeFlow|改 1d88c4072 ≈54ce02ac8|ARCH-03/FIX-07 同路径|
|2385 3c5858f69|protocol/masque/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 1d88c4072 ≈54ce02ac8|ARCH-03/FIX-07 同路径|
|2385 3c5858f69|protocol/openconnect/client.go|M +3/−1|NewEndpoint,DetachReturn|改 35336d802 ≈54ce02ac8|同路径|
|2385 3c5858f69|protocol/openconnect/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenConnectFlow,judgeFlow|同  ≈54ce02ac8|同路径|
|2385 3c5858f69|protocol/openvpn/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 35336d802 ≈54ce02ac8|同路径|
|2385 3c5858f69|protocol/openvpn/endpoint.go|M +9/−4|RegisterEndpoint,loopbackAddressFor,judgeFlow|改 1d88c4072 ≈54ce02ac8|同路径|
|2385 3c5858f69|protocol/openvpn/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 1d88c4072 ≈54ce02ac8|同路径|
|2385 3c5858f69|protocol/tailscale/port.go|M +4/−1|JudgeFlow|改 916921c7f ≈54ce02ac8|FIX-08 同路径|
|2385 3c5858f69|protocol/tun/inbound.go|M +3/−0|Start|改 dcd73f7a8 ≈54ce02ac8|ARCH-02 同路径|
|2385 3c5858f69|protocol/wireguard/endpoint.go|M +8/−1|NewEndpoint,JudgeFlow|改 916921c7f ≈54ce02ac8|ARCH-01/FIX-01 同路径|
|2385 3c5858f69|route/flow_tracker.go|M +0/−58|newFlowLogger,AttachFlow,CountForward,CountReverse,FlowEstablished…|同  ≈54ce02ac8|JJB-ARCH-03 同路径|
|2385 3c5858f69|route/network.go|M +12/−0|AutoRedirectOutputMark,RegisterHostPort,HostPort|改 af6578382 ≈54ce02ac8|JJB-ARCH-03 同路径|
|2385 3c5858f69|route/route.go|M +1/−1|preMatchFlow|改 b4311f4d3 ≈54ce02ac8|JJB-ARCH-03 同路径|
|2386 8021ee671|transport/device/stack.go|M +36/−20|UpdateConfiguration,waitWriteBuffers,DialContext,ListenPacket,bindAddress…|改 98228c11a ≈c1f099533|同路径|
|2387 afdcc3c70|protocol/tun/redirect_platform_linux.go|M +1/−1|Close|改 52613a075 ≈aee002dfb|ARCH-02 同路径|
|2389 a359c6f2b|experimental/libbox/redirect_linux.go|M +3/−0|NewConnectionEx,NewDNSPacket|改 ff432d51f ≈094b806e9|MEM-07 同路径|
|2390 b4311f4d3|common/httpclient/helpers.go|M +8/−12|requestReplayable,cloneRequestForRetry,mustGetBody|同  ≈d718b0c41|ARCH-06 同路径|
|2390 b4311f4d3|common/httpclient/http2_fallback_transport.go|M +5/−1|RoundTrip|离 5fec816f2 ≈d718b0c41|ARCH-06 同路径|
|2390 b4311f4d3|common/httpclient/http3_transport.go|M +40/−21|newHTTP3FallbackTransport,roundTripHTTP3,roundTripHTTP3Race|改 65a820c80 ≈d718b0c41|ARCH-06 同路径|
|2390 b4311f4d3|protocol/http/outbound.go|M +12/−1|RegisterOutbound,InterfaceUpdated,SetKeepIdleConnections,CloseIdleConnections|改 ccff3057e ≈d718b0c41|FIX-06 同路径|
|2390 b4311f4d3|route/route.go|M +3/−4|routePacketConnection|改 7382be7ba ≈d718b0c41|JJB-ARCH-03 同路径|
|2390 b4311f4d3|transport/http/capsule.go|M +25/−23|Unwrap,newHTTP3PacketConn,ReadPacket,SetDeadline,SetWriteDeadline…|同  ≈d718b0c41|FIX-06 同路径|
|2390 b4311f4d3|transport/http/client.go|M +60/−31|NewClientWithTLS,NewClient,DialContext,ResetConnections,SetKeepIdleConnections…|改 35232d2e1 ≈d718b0c41|FIX-06 同路径|
|2390 b4311f4d3|transport/http/client_h2.go|M +85/−22|acquireHTTP2,dialHTTP2,releaseHTTP2,connectHTTP2,roundTripHTTP2…|改 35232d2e1 ≈d718b0c41|FIX-06 同路径|
|2390 b4311f4d3|transport/http/client_h2_wrap.go|M +25/−14|reserveNewRequest,http2RoundTrip,http2TransportInit,netHTTPClientConnRoundTrip,transportHTTP2NewClientConn|离 acfbc91cf ≈d718b0c41|FIX-06 同路径|
|2390 b4311f4d3|transport/http/client_h3.go|M +162/−60|newHTTP3Client,acquire,dialConn,openStream,release…|改 4890364d6 ≈d718b0c41|FIX-06 同路径|
|2390 b4311f4d3|transport/http/connect_udp.go|M +2/−2|serveConnectUDP|改 69cd4bdcb ≈d718b0c41|FIX-06 同路径|
|2390 b4311f4d3|transport/http/server_h2.go|M +2/−2|serveConnect|改 69a243837 ≈d718b0c41|FIX-06 同路径|
|2390 b4311f4d3|transport/http/stream_conn.go|M +5/−1|CloseWrite|离 35232d2e1 ≈d718b0c41|FIX-06 同路径|
|2390 b4311f4d3|transport/http/tunnel_client.go|M +14/−8|OpenTunnel,openTunnel,openTunnelHTTP1,openTunnelHTTP2|改 35232d2e1 ≈d718b0c41|FIX-06 同路径|
|2390 b4311f4d3|transport/http/tunnel_server.go|M +2/−2|Accept|改 69cd4bdcb ≈d718b0c41|FIX-06 同路径|
|2390 b4311f4d3|transport/masque/client.go|M +2/−5|connect,Suspend,Resume|改 1e4e09266 ≈d718b0c41|ARCH-03/FIX-07 同路径|
|2390 b4311f4d3|transport/v2rayhttp/conn.go|M +49/−11|NeedAdditionalReadDeadline,Close,Write,WriteBuffer|改 35232d2e1 ≈d718b0c41|同路径|
|2390 b4311f4d3|transport/v2rayhttp/server.go|M +2/−2|ServeHTTP|改 fad3f6651 ≈d718b0c41|同路径|
|2391 f77dc9511|common/ipset/set.go|M +3/−0|Ranges6|同  ≈63e18b4da|同路径|
|2391 f77dc9511|route/router.go|M +9/−1|Start|改 b636f4b79 ≈63e18b4da|JJB-ARCH-03 同路径|
|2391 f77dc9511|route/rule/rule_set_local.go|M +5/−1|reloadFile|同  ≈63e18b4da|JJB-ARCH-03 同路径|
|2391 f77dc9511|route/rule/rule_set_mmap_ios.go|M +13/−17|mmapRuleSet,writeAndMmapRuleSet|同  ≈63e18b4da|JJB-ARCH-03 同路径|
|2391 f77dc9511|route/rule/rule_set_mmap_stub.go|M +2/−2|mmapRuleSet|同  ≈63e18b4da|JJB-ARCH-03 同路径|
|2391 f77dc9511|route/rule/rule_set_remote.go|M +5/−1|loadBytes|改 38cab3be5 ≈63e18b4da|JJB-ARCH-03 同路径|
|2392 9a23309c8|dns/transport/dhcp/dhcp.go|M +2/−9|Reset|改 5ab7863ae ≈b639afdff|FIX-04 同路径|
|2392 9a23309c8|dns/transport/local/local.go|M +11/−1|useSystemResolver,ServerAddresses|同  ≈b639afdff|FIX-04 同路径|
|2392 9a23309c8|dns/transport/local/local_resolved.go|M +1/−0|SearchDomains|同  ≈b639afdff|FIX-04 同路径|
|2392 9a23309c8|dns/transport/local/local_resolved_linux.go|M +12/−3|ServerAddresses,SearchDomains,createResolvedServerSet|同  ≈b639afdff|FIX-04 同路径|
|2392 9a23309c8|experimental/libbox/dns.go|M +11/−2|SearchDomains,Environment,normalizeSearchDomains|改 1cf19ba38 ≈b639afdff|MEM-07 同路径|
|2392 9a23309c8|route/reference.go|M +6/−0|NewReferenceManager|改 b12821dcb ≈b639afdff|ARCH-05 同路径|
|2392 9a23309c8|route/reference_rule.go|M +36/−0|collectRuleReferences,collectDNSRuleReferences,appendRuleTransports,appendDNSRuleTransports|改 38cab3be5 ≈b639afdff|ARCH-05 同路径|
|2393 b12821dcb|protocol/tailscale/endpoint.go|M +12/−6|OnDemand,requestResume,suspendLocked,awaitRunning|改 4db4ea92d ≈b0d783214|FIX-08 同路径|
|2393 b12821dcb|route/reference.go|M +4/−0|applyKeepIdle|改 38cab3be5 ≈b0d783214|ARCH-05 同路径|
|2395 9289671ca|transport/wireguard/device_stack.go|M +0/−2|DialContext|离 92ea9a04f ≈3c9f5d88d|ARCH-01/FIX-01 同路径|
|2396 978dd58b1|transport/http/server.go|M +1/−1|ServeConnection|同  ≈70e7d6ad8|FIX-06 同路径|
|2396 978dd58b1|transport/http/server_conn.go|M +15/−10|reject,rejectAndClose,writeReject|同  ≈70e7d6ad8|FIX-06 同路径|
|2397 dcd73f7a8|protocol/tun/inbound.go|M +1/−1|NewInbound|改 0c6b29bb9 ≈b2d6217a4|ARCH-02 同路径|
|2399 e19fce5d7|common/listener/listener_udp.go|M +0/−15|ListenUDPWithConfig,DialContext|改 1f18ded09 ≈7c361319f|同路径|
|2401 4890364d6|cmd/sing-box/cmd_geoip_export.go|M +1/−2|geoipExport|同  ≈06b0c8e9d|同路径|
|2401 4890364d6|common/srs/binary.go|M +2/−2|readDefaultRule|同  ≈06b0c8e9d|同路径|
|2401 4890364d6|transport/http/client_h3.go|M +1/−2|SendDatagram|改 65a820c80 ≈06b0c8e9d|FIX-06 同路径|
|2401 4890364d6|transport/http/server_h3.go|M +1/−2|SendDatagram|改 65a820c80 ≈06b0c8e9d|FIX-06 同路径|
|2403 69a243837|transport/http/server_h2.go|M +4/−3|serveConnect|改 64643f6e3 ≈44e37685d|FIX-06 同路径|
|2404 92ea9a04f|protocol/tailscale/tailcat_derp.go|M +2/−2|newTailcatDERP|改 916921c7f ≈ec51bb57a|FIX-08 同路径|
|2404 92ea9a04f|protocol/tailscale/tailcat_node.go|M +4/−4|start,userName,onDERPRecv,onMeow,loopMeow|改 916921c7f ≈ec51bb57a|FIX-08 同路径|
|2404 92ea9a04f|protocol/tailscale/taildrop.go|M +4/−3|IsSelfUntagged,PeerCaps,HasCapability,Self,CapMap…|改 916921c7f ≈ec51bb57a|FIX-08 同路径|
|2404 92ea9a04f|protocol/tailscale/taildrop_send.go|M +6/−4|SendTaildropFile,taildropTargets|改 916921c7f ≈ec51bb57a|FIX-08 同路径|
|2404 92ea9a04f|protocol/tailscale/tun_device_unix.go|M +37/−28|File,Read|离 916921c7f ≈ec51bb57a|FIX-08 同路径|
|2404 92ea9a04f|protocol/tailscale/tun_device_windows.go|M +2/−2|File,Read|离 916921c7f ≈ec51bb57a|FIX-08 同路径|
|2404 92ea9a04f|transport/wireguard/client_bind.go|M +33/−18|Open,receive,Send,BatchSize|离 916921c7f ≈ec51bb57a|ARCH-01/FIX-01 同路径|
|2404 92ea9a04f|transport/wireguard/device_stack.go|M +1/−1|File,Read|离 916921c7f ≈ec51bb57a|ARCH-01/FIX-01 同路径|
|2404 92ea9a04f|transport/wireguard/device_system.go|M +28/−9|File,Read|离 76b2bf1af ≈ec51bb57a|ARCH-01/FIX-01 同路径|
|2405 485c2f531|protocol/tailscale/tailssh/accept_env.go|A +86/−0|acceptClientEnv,isDangerousEnvVar,forbiddenEnvKey,matchAcceptEnvPattern|离 916921c7f ≈1f436009a|FIX-08 同路径|
|2405 485c2f531|protocol/tailscale/tailssh/conn.go|A +437/−0|Error,evaluatePolicy,matchPrincipals,mapLocalUser,isRootUser…|改 d47385bdf ≈1f436009a|FIX-08 同路径|
|2405 485c2f531|protocol/tailscale/tailssh/recording.go|M +27/−33|Unwrap,recorders,newConnID,startNewRecording,notifyControl…|离 916921c7f ≈1f436009a|FIX-08 同路径|
|2405 485c2f531|protocol/tailscale/tailssh/server.go|M +269/−370|New,Start,Close,newConn,serverConfig…|改 d47385bdf|FIX-08 同路径|
|2405 485c2f531|protocol/tailscale/tailssh/server_helper_unix.go|M +30/−6|userSocketDirectories,Close,newAgentListener,chownUserSocket,privilegedPortRestricted|改 916921c7f ≈1f436009a|FIX-08 同路径|
|2405 485c2f531|protocol/tailscale/tailssh/server_helper_windows.go|M +8/−0|newAgentListener,chownUserSocket,privilegedPortRestricted|改 916921c7f ≈1f436009a|FIX-08 同路径|
|2405 485c2f531|protocol/tailscale/tailssh/shell_unix.go|M +13/−3|Close|改 d47385bdf ≈1f436009a|FIX-08 同路径|
|2405 485c2f531|protocol/tailscale/tailssh/user.go|M +4/−6|resolveLocalUser,lookupUser|改 916921c7f|FIX-08 同路径|
|2406 0c6b29bb9|experimental/libbox/redirect.go|M +0/−3|encodeAutoRedirectOptions,decodeAutoRedirectOptions|同  ≈461c9dc6a|MEM-07 同路径|
|2406 0c6b29bb9|option/tun.go|M +0/−1||同  ≈461c9dc6a|同路径|
|2406 0c6b29bb9|protocol/tun/inbound.go|M +0/−1|NewInbound|改 52613a075 ≈461c9dc6a|ARCH-02 同路径|
|2407 52613a075|protocol/tun/inbound.go|M +107/−24|Start,updateRouteAddressSet,allow,storeRouteAddressSet,JudgeFlow|改 d988b676a ≈4b604616a|ARCH-02 同路径|
|2407 52613a075|protocol/tun/redirect_platform_linux.go|M +8/−1|Start|改 cb190ae4e ≈4b604616a|ARCH-02 同路径|
|2408 d988b676a|protocol/tun/inbound.go|M +6/−2|NewInbound|改 d3248cc8c ≈68dc1b052|ARCH-02 同路径|
|2409 28b84435e|experimental/deprecated/constants.go|M +9/−0||改 f2784a440 ≈adbfaf7bd|同路径|
|2409 28b84435e|option/rule.go|M +6/−6|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext|改 af6578382 ≈adbfaf7bd|同路径|
|2409 28b84435e|option/rule_action.go|M +14/−13|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext,DescribeSchema|改 7382be7ba ≈adbfaf7bd|同路径|
|2409 28b84435e|option/rule_nested.go|M +2/−2|hasAnyJSONKey|改 7382be7ba ≈adbfaf7bd|同路径|
|2410 5ab7863ae|dns/transport/dhcp/dhcp.go|M +132/−24|Start,Reset,close,lifecycleContext,ExchangeAsync…|同  ≈7da052b31|FIX-04 同路径|
|2411 9bbd4cb5d|protocol/direct/outbound.go|M +1/−5|NewOutbound|改 38cab3be5 ≈77325424e|同路径|
|2412 ff432d51f|experimental/libbox/platform.go|M +1/−1|JudgeFlowFileDescriptor|改 ce1e4a5f7 ≈3e605f6f3|MEM-07 同路径|
|2412 ff432d51f|experimental/libbox/redirect_linux.go|M +350/−11|CreateAutoRedirect,Close,UpdateRouteAddressSet,JudgeFlowFileDescriptor,RedirectListenerFileDescriptor…|改 cb190ae4e ≈3e605f6f3|MEM-07 同路径|
|2412 ff432d51f|experimental/libbox/redirect_stub.go|M +9/−1|CreateAutoRedirect|同  ≈3e605f6f3|MEM-07 同路径|
|2412 ff432d51f|experimental/libbox/service.go|M +0/−70|UsePlatformAutoRedirect,CreateAutoRedirect,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor,JudgeFlow…|改 ce1e4a5f7 ≈3e605f6f3|MEM-07 同路径|
|2413 feb96698f|adapter/fakeip.go|M +1/−6||同  ≈6f6f9ec64|同路径|
|2413 feb96698f|dns/transport/fakeip/memory.go|M +50/−9|FakeIPSaveMetadata,FakeIPStore,FakeIPStoreAsync|同  ≈6f6f9ec64|FIX-04 同路径|
|2413 feb96698f|dns/transport/fakeip/store.go|M +86/−16|NewStore,Close,Create,createNew,Reset|改  ≈6f6f9ec64|FIX-04 同路径|
|2413 feb96698f|experimental/cachefile/cache.go|M +32/−14|New,start,resetDB|改  ≈6f6f9ec64|JJB-ARCH-07 同路径|
|2413 feb96698f|experimental/cachefile/dns_cache.go|M +5/−1|queueDNSCache|同  ≈6f6f9ec64|JJB-ARCH-07 同路径|
|2413 feb96698f|experimental/cachefile/fakeip.go|M +176/−110|loadFakeIP,FakeIPMetadata,putFakeIPMetadata,deleteFakeIPRange,FakeIPStoreAsync…|同  ≈6f6f9ec64|JJB-ARCH-07 同路径|
|2413 feb96698f|experimental/cachefile/pending.go|M +26/−27|Flush,writePending|改  ≈6f6f9ec64|JJB-ARCH-07 同路径|
|2414 65a820c80|common/httpclient/http3_transport.go|M +1/−1|newHTTP3RoundTripper|改 20d5ed2ca ≈d06e4fada|ARCH-06 同路径|
|2414 65a820c80|common/tls/ech_quic.go|M +9/−8|fetchSTDConfig,Dial,DialEarly,CreateTransport,CreatePacketTransport|同  ≈d06e4fada|LXPORT-04 common/tls/utls_client.go|
|2414 65a820c80|dns/transport/quic/http3.go|M +1/−1|newTransport|改 0f829e32f ≈d06e4fada|FIX-04 同路径|
|2414 65a820c80|dns/transport/quic/quic.go|M +1/−0|Exchange|同  ≈d06e4fada|FIX-04 同路径|
|2414 65a820c80|protocol/naive/quic/inbound_init.go|M +1/−1|init|同  ≈d06e4fada|同路径|
|2414 65a820c80|transport/http/client_h3.go|M +1/−1|dialConn|改 1e4e09266 ≈d06e4fada|FIX-06 同路径|
|2414 65a820c80|transport/http/server_h3.go|M +1/−1|init|改 69cd4bdcb ≈d06e4fada|FIX-06 同路径|
|2414 65a820c80|transport/v2rayquic/client.go|M +1/−1|offerNew|同  ≈d06e4fada|同路径|
|2414 65a820c80|transport/v2rayquic/server.go|M +1/−1|Serve|同  ≈d06e4fada|同路径|
|2418 acfbc91cf|transport/http/client_h2_wrap.go|M +7/−7|reserveNewRequest,roundTrip,transportFromH1Transport|离 35232d2e1 ≈1f0b51c6e|FIX-06 同路径|
|2419 4db4ea92d|adapter/tailscale.go|M +1/−0|Reauthenticate|改 b7cc4b827 ≈e6c0a9b72|FIX-08 同路径|
|2419 4db4ea92d|cmd/sing-box/cmd_api_tailscale_reauthenticate.go|A +76/−0|init,runAPITailscaleReauthenticate|同  ≈e6c0a9b72|FIX-08 同路径|
|2419 4db4ea92d|daemon/started_service.go|M +25/−1|TailscaleLogout,TailscaleReauthenticate|改 a236f2c5b ≈e6c0a9b72|MEM-07 同路径|
|2419 4db4ea92d|daemon/started_service.pb.go|M +453/−403|GetEndpointTag,Reset,String,ProtoMessage,ProtoReflect…|改 a236f2c5b ≈e6c0a9b72|MEM-07 同路径|
|2419 4db4ea92d|daemon/started_service_grpc.pb.go|M +39/−0|TailscaleLogout,TailscaleReauthenticate,_StartedService_TailscaleLogout_Handler,_StartedService_TailscaleReauthenticate_Handler|改 a236f2c5b ≈e6c0a9b72|MEM-07 同路径|
|2419 4db4ea92d|experimental/libbox/command_client.go|M +12/−0|TailscaleLogout,TailscaleReauthenticate|改 a236f2c5b ≈e6c0a9b72|MEM-07 同路径|
|2419 4db4ea92d|protocol/tailscale/endpoint.go|M +30/−20|watchState,Logout,Reauthenticate|改 98228c11a ≈e6c0a9b72|FIX-08 同路径|
|2420 1f18ded09|common/listener/listener_udp.go|M +1/−0|ListenUDP|同  ≈ab0e167c1|同路径|
|2421 d3248cc8c|protocol/tun/inbound.go|M +6/−93|Start,allow,storeRouteAddressSet,JudgeFlow|改 f2784a440 ≈c49bcca6f|ARCH-02 同路径|
|2422 c2f8209dc|protocol/bridge/backend_linux.go|M +1/−1|start|同  ≈806b8336f|同路径|
|2422 c2f8209dc|protocol/bridge/netfilter_linux.go|M +71/−51|bridgeUseIptables,setupBridgeNetfilter,cleanupBridgeNetfilter,iptablesPath,iptablesCommand…|同  ≈806b8336f|同路径|
|2422 c2f8209dc|protocol/bridge/service_linux.go|M +1/−1|start|同  ≈806b8336f|同路径|
|2423 35232d2e1|transport/http/client.go|M +21/−33|NewClient,ResolveVersion,DialContext,closeHTTP2Locked,ResetConnections…|改 1e4e09266 ≈7c8ff8b72|FIX-06 同路径|
|2423 35232d2e1|transport/http/client_h2.go|M +45/−110|acquireHTTP2,dialHTTP2,releaseHTTP2,connectHTTP2,roundTripHTTP2…|改 5fec816f2 ≈7c8ff8b72|FIX-06 同路径|
|2423 35232d2e1|transport/http/client_h2_legacy.go|D +0/−34|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip|离  ≈7c8ff8b72|FIX-06 同路径|
|2423 35232d2e1|transport/http/client_h2_wrap.go|D +0/−58|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip,http2TransportInit…|离  ≈7c8ff8b72|FIX-06 同路径|
|2423 35232d2e1|transport/http/stream_conn.go|D +0/−112|Read,Write,wrapError,CloseWrite,Close…|离  ≈7c8ff8b72|FIX-06 同路径|
|2423 35232d2e1|transport/http/tunnel_client.go|M +6/−5|openTunnel,openTunnelHTTP1,openTunnelHTTP2|改 1e4e09266 ≈7c8ff8b72|FIX-06 同路径|
|2423 35232d2e1|transport/http2client/client.go|A +225/−0|NewClient,Acquire,dialSession,release,SetKeepIdleConnections…|改 5fec816f2 ≈7c8ff8b72|同路径|
|2423 35232d2e1|transport/http2client/client_conn_legacy.go|A +30/−0|newClientConn,reserveNewRequest,roundTrip|离 5fec816f2 ≈7c8ff8b72|同路径|
|2423 35232d2e1|transport/http2client/client_conn_wrap.go|A +54/−0|newClientConn,reserveNewRequest,roundTrip,http2TransportInit,transportFromH1Transport…|离 5fec816f2 ≈7c8ff8b72|同路径|
|2423 35232d2e1|transport/http2client/conn.go|A +126/−0|setup,Read,Write,wrapError,CloseWrite…|改 b70597736 ≈7c8ff8b72|同路径|
|2423 35232d2e1|transport/v2raygrpclite/client.go|M +23/−98|NewClient,MultiplexEnabled,SetKeepIdleConnections,CloseIdleConnections,Close|改 5fec816f2 ≈7c8ff8b72|同路径|
|2423 35232d2e1|transport/v2raygrpclite/conn.go|M +3/−60|newGunConn,newLateGunConn,setup,Read,FrontHeadroom|改 b70597736 ≈7c8ff8b72|同路径|
|2423 35232d2e1|transport/v2rayhttp/client.go|M +27/−68|NewClient,dialHTTP,dialHTTP2|改 5fec816f2 ≈7c8ff8b72|同路径|
|2423 35232d2e1|transport/v2rayhttp/conn.go|M +3/−54|Upstream,NewHTTPConn,NewLateHTTPConn,Setup,Write|改 69cd4bdcb ≈7c8ff8b72|同路径|
|2423 35232d2e1|transport/v2rayhttp/force_close.go|D +0/−29|ResetTransport|离  ≈7c8ff8b72|同路径|
|2423 35232d2e1|transport/v2rayhttp/force_close_go127.go|D +0/−55|closeHTTP2Connections,transportInit,transportFromH1Transport,clientConnClose|离  ≈7c8ff8b72|同路径|
|2423 35232d2e1|transport/v2rayhttp/force_close_go127_stub.go|D +0/−9|closeHTTP2Connections|离  ≈7c8ff8b72|同路径|
|2423 35232d2e1|transport/v2rayhttp/force_close_legacy.go|D +0/−31|closeHTTP2Connections,transportConnPool|离  ≈7c8ff8b72|同路径|
|2423 35232d2e1|transport/v2rayhttp/pool.go|D +0/−13|CloseIdleConnections|离  ≈7c8ff8b72|同路径|
|2424 b636f4b79|adapter/router.go|M +2/−1||同  ≈f4c34447c|同路径|
|2424 b636f4b79|common/process/searcher.go|M +11/−3|FindProcessInfo|同  ≈f4c34447c|同路径|
|2424 b636f4b79|common/process/searcher_darwin.go|M +1/−1|Close,FindProcessInfo|同  ≈f4c34447c|同路径|
|2424 b636f4b79|common/process/searcher_linux.go|M +223/−87|NewSearcher,hasCrossUserProcessAccess,Close,FindProcessInfo,resolveSocketByNetlink…|同  ≈f4c34447c|同路径|
|2424 b636f4b79|common/process/searcher_windows.go|M +4/−1|Close,FindProcessInfo|同  ≈f4c34447c|同路径|
|2424 b636f4b79|route/platform_searcher.go|M +1/−1|newPlatformSearcher,FindProcessInfo|同  ≈f4c34447c|JJB-ARCH-03 同路径|
|2424 b636f4b79|route/process_cache.go|M +10/−4|findProcessInfoCached,searchProcessInfo|同  ≈f4c34447c|JJB-ARCH-03 同路径|
|2424 b636f4b79|route/router.go|M +69/−51|Start,AppendTracker,findProcessLevel,updateRuleSetNeedFindProcess,updateRuleSetFindProcessLevel|改 c8a10a441 ≈f4c34447c|JJB-ARCH-03 同路径|
|2424 b636f4b79|route/rule/rule_set.go|M +8/−3|HasHeadlessRule,isProcessHeadlessRule,isProcessOwnerHeadlessRule,isProcessPathHeadlessRule,isNonIPCIDRHeadlessRule|同  ≈f4c34447c|JJB-ARCH-03 同路径|
|2424 b636f4b79|route/rule_conds.go|M +12/−4|hasDNSRule,isProcessRule,isProcessOwnerRule,isProcessDNSRule,isProcessPathRule…|同  ≈f4c34447c|JJB-ARCH-03 同路径|
|2425 1e4e09266|option/masque.go|M +13/−9||改 1d88c4072 ≈fed20f07d|ARCH-03/FIX-07 同路径|
|2425 1e4e09266|protocol/masque/client.go|M +10/−6|NewClientEndpoint|改 1d88c4072 ≈fed20f07d|ARCH-03/FIX-07 同路径|
|2425 1e4e09266|transport/http/client.go|M +4/−5|ListenPacket|改 e2fee832d ≈fed20f07d|FIX-06 同路径|
|2425 1e4e09266|transport/http/client_h3.go|M +1/−1|DialContext,OpenTunnel|改 e2fee832d ≈fed20f07d|FIX-06 同路径|
|2425 1e4e09266|transport/http/tunnel_client.go|M +42/−20|OpenTunnel,NewClientTunnelRequest,openTunnel,openTunnelHTTP1AndClose,openTunnelHTTP1…|改 b70597736 ≈fed20f07d|FIX-06 同路径|
|2425 1e4e09266|transport/masque/client.go|M +63/−35|NewClient,loop,connect,WritePacketBuffers,handleAddressAssign…|改 deca46491 ≈fed20f07d|ARCH-03/FIX-07 同路径|
|2425 1e4e09266|transport/masque/session.go|M +39/−25|loopCapsule,writeCapsule,writePackets|改  ≈fed20f07d|ARCH-03/FIX-07 同路径|
|2426 6af46f778|protocol/shadowsocks/inbound.go|M +4/−0|newConnection,newPacketConnection|同  ≈566cd9856|同路径|
|2427 4f4244285|adapter/certificate/manager.go|M +23/−1|Start,Create,Resolve|同  ≈fbeff8d3b|同路径|
|2427 4f4244285|adapter/certificate_provider.go|M +1/−0|Resolve|同  ≈fbeff8d3b|同路径|
|2427 4f4244285|box.go|M +18/−19|New,start|改 f78d3958c ≈fbeff8d3b|JJB-ARCH-00 同路径|
|2427 4f4244285|common/tls/std_server.go|M +23/−103|Start,Close,GetCertificate,GetACMENextProtos,getACMENextProtos…|改 c29237bd4 ≈fbeff8d3b|LXPORT-04 同路径|
|2427 4f4244285|protocol/tailscale/certificate_provider.go|M +32/−30|NewCertificateProvider,References|改 916921c7f ≈fbeff8d3b|FIX-08 同路径|
|2428 3e0df81dd|dns/transport/exchange_strategy.go|M +62/−0|ExchangeSync,complete,ExchangeWithSearchDomains,exchangeResolvers|同  ≈3c548b035|FIX-04 同路径|
|2428 3e0df81dd|protocol/openconnect/dns_transport.go|M +14/−92|PreferredDomain,exchangeWithSearchDomains,restoreOpenConnectDNSQuestion,exchangeOnce,selectResolvers…|同  ≈3c548b035|同路径|
|2428 3e0df81dd|protocol/openvpn/dns_transport.go|M +11/−79|PreferredDomain,exchangeWithSearchDomains,exchangeOnce,selectResolvers,openVPNResolverExchangers…|改 5fec816f2 ≈3c548b035|同路径|
|2429 a236f2c5b|adapter/ikev2.go|A +37/−0|import,const,IKEv2Status,StatusUpdated|离 35336d802 ≈08eeb394d|未定位|
|2429 a236f2c5b|cmd/sing-box/cmd_api_ikev2.go|A +105/−0|init,runAPIIKEv2Status,writeIKEv2StatusBlock|离 35336d802 ≈08eeb394d|未定位|
|2429 a236f2c5b|constant/dns.go|M +1/−0||改 702e76541 ≈08eeb394d|同路径|
|2429 a236f2c5b|constant/proxy.go|M +6/−0|ProxyDisplayName|改 35336d802 ≈08eeb394d|同路径|
|2429 a236f2c5b|daemon/started_service.go|M +50/−0|CancelOpenVPNChallenge,SubscribeIKEv2Status,ikev2TunnelInfoToProto|改 02ddc1a49 ≈08eeb394d|MEM-07 同路径|
|2429 a236f2c5b|daemon/started_service.pb.go|M +384/−119|GetChallengeID,Reset,String,ProtoMessage,ProtoReflect…|改 3d7d70e76 ≈08eeb394d|MEM-07 同路径|
|2429 a236f2c5b|daemon/started_service_grpc.pb.go|M +43/−1|CancelOpenVPNChallenge,SubscribeIKEv2Status,_StartedService_CancelOpenVPNChallenge_Handler,_StartedService_SubscribeIKEv2Status_Handler|改 35336d802 ≈08eeb394d|MEM-07 同路径|
|2429 a236f2c5b|experimental/libbox/command_client.go|M +15/−0|SubscribeOpenVPNStatus,SubscribeIKEv2Status|改 ce1e4a5f7 ≈08eeb394d|MEM-07 同路径|
|2429 a236f2c5b|experimental/libbox/command_types_ikev2.go|A +84/−0|Endpoints,IPv4,IPv6,DNS,ikev2EndpointStatusFromGRPC|离 ce1e4a5f7 ≈08eeb394d|MEM-07 experimental/libbox/command_server.go|
|2429 a236f2c5b|include/ikev2.go|A +17/−0|registerIKEv2Endpoints,registerIKEv2DNSTransport|同  ≈08eeb394d|同路径|
|2429 a236f2c5b|include/ikev2_stub.go|A +30/−0|registerIKEv2Endpoints,registerIKEv2DNSTransport|同  ≈08eeb394d|同路径|
|2429 a236f2c5b|include/registry.go|M +2/−0|EndpointRegistry,DNSTransportRegistry|改 702e76541 ≈08eeb394d|同路径|
|2429 a236f2c5b|option/ikev2.go|A +97/−0|import|改 1d88c4072 ≈08eeb394d|同路径|
|2429 a236f2c5b|protocol/ikev2/client.go|A +579/−0|NewClientEndpoint,buildClientOptions,buildClientEAPTLSOptions,handleTunnelConfiguration,buildRouteSet…|改 76b2bf1af ≈08eeb394d|同路径|
|2429 a236f2c5b|protocol/ikev2/dns_transport.go|A +210/−0|RegisterDNSTransport,NewDNSTransport,Start,updateConfiguration,References…|同  ≈08eeb394d|同路径|
|2429 a236f2c5b|protocol/ikev2/endpoint.go|A +198/−0|RegisterEndpoint,newConnection,newPacketConnection,newDNSPacket,judgeFlow…|改 1d88c4072 ≈08eeb394d|同路径|
|2429 a236f2c5b|protocol/ikev2/server.go|A +433/−0|NewServerEndpoint,buildServerOptions,Start,listen,listenUDP…|改 1d88c4072 ≈08eeb394d|同路径|
|2429 a236f2c5b|protocol/ikev2/status.go|A +50/−0|IKEv2Status,StatusUpdated|改 35336d802 ≈08eeb394d|同路径|
|2430 b20b700fa|experimental/boxdd/cmd_run_windows.go|M +18/−8|Execute|同  ≈9ca6b89cf|同路径|
|2432 e2fee832d|transport/http/client.go|M +1/−0|NewClientWithTLS|改 5fec816f2 ≈b01f1c21d|FIX-06 同路径|
|2432 e2fee832d|transport/http/client_h3.go|M +10/−2|newHTTP3Client,acquire|改 a3324067e ≈b01f1c21d|FIX-06 同路径|
|2433 64643f6e3|transport/http/server_h2.go|M +10/−10|isHTTP2Preface,serveHTTP2,serveConnect,serveForward|改 a41900777 ≈4b584dc88|FIX-06 同路径|
|2433 64643f6e3|transport/http/server_h2_scheme.go|A +113/−0|encodeProxyScheme,newHTTP2ProxyConn,Read,takeHTTP2Scheme|离 8abf32a1c ≈4b584dc88|FIX-06 同路径|
|2434 5fec816f2|common/httpclient/client.go|M +13/−32|NewTransport|改 ccff3057e ≈1b36abd16|ARCH-06 同路径|
|2434 5fec816f2|common/httpclient/http1_transport.go|M +2/−10|newHTTP1Transport,RoundTrip,CloseIdleConnections|同  ≈1b36abd16|ARCH-06 同路径|
|2434 5fec816f2|common/httpclient/http2_config.go|M +21/−28|CloneHTTP2Transport,NewHTTP2Config,ConfigureHTTP2Transport,NewHTTP2Transport|改 b70597736 ≈1b36abd16|ARCH-06 同路径|
|2434 5fec816f2|common/httpclient/http2_fallback_transport.go|D +0/−86|newHTTP2FallbackTransport,isH2Fallback,markH2Fallback,RoundTrip,CloseIdleConnections…|离  ≈1b36abd16|ARCH-06 同路径|
|2434 5fec816f2|common/httpclient/http2_transport.go|M +81/−17|newHTTP2Transport,isH2Fallback,markH2Fallback,Close,RoundTrip|改 b70597736 ≈1b36abd16|ARCH-06 同路径|
|2434 5fec816f2|common/tls/reality_client.go|M +24/−11|ClientHandshake,realityClientFallback|改 7382be7ba ≈1b36abd16|LXPORT-04 同路径|
|2434 5fec816f2|common/tls/utls_client.go|M +1/−2|NextProtos|改 7382be7ba ≈1b36abd16|LXPORT-04 同路径|
|2434 5fec816f2|dns/transport/https.go|M +1/−2|NewHTTPS|改 0f829e32f ≈1b36abd16|FIX-04 同路径|
|2434 5fec816f2|dns/transport/https_transport.go|M +28/−39|NewHTTPSTransportWrapper,RoundTrip|同  ≈1b36abd16|FIX-04 同路径|
|2434 5fec816f2|protocol/openvpn/dns_transport.go|M +1/−2|createResolver|改 0f829e32f ≈1b36abd16|同路径|
|2434 5fec816f2|protocol/tailscale/dns_transport.go|M +1/−2|createResolver|改 916921c7f ≈1b36abd16|FIX-08 同路径|
|2434 5fec816f2|transport/http/client.go|M +5/−8|NewClientWithTLS,NewClient|改 7d01f64f3 ≈1b36abd16|FIX-06 同路径|
|2434 5fec816f2|transport/http/client_h2.go|M +1/−3|dialHTTP2|改 b70597736 ≈1b36abd16|FIX-06 同路径|
|2434 5fec816f2|transport/http2client/client.go|M +47/−22|NewClient,NewTunnelClient,Acquire,dialSession,RoundTrip…|改 b70597736 ≈1b36abd16|同路径|
|2434 5fec816f2|transport/http2client/client_conn_legacy.go|M +18/−11|newClientConn,newTunnelTransport,reserveNewRequest,roundTrip,Reserve|离 b70597736 ≈1b36abd16|同路径|
|2434 5fec816f2|transport/http2client/client_conn_wrap.go|M +7/−28|newClientConn,reserveNewRequest,roundTrip,newTunnelTransport,http2TransportInit|离 b70597736 ≈1b36abd16|同路径|
|2434 5fec816f2|transport/v2raygrpc/client.go|M +1/−2|NewClient|改 0f829e32f ≈1b36abd16|同路径|
|2434 5fec816f2|transport/v2raygrpclite/client.go|M +6/−9|NewClient|改 b70597736 ≈1b36abd16|同路径|
|2434 5fec816f2|transport/v2rayhttp/client.go|M +6/−10|NewClient|改 b70597736 ≈1b36abd16|同路径|
|2435 fad3f6651|common/badhttp/server.go|A +29/−0|ConfigureHTTP2|改 0fef74b06 ≈8b1baf3f0|同路径|
|2435 fad3f6651|protocol/hysteria2/realm.go|M +11/−11|NewRealmService,Start|改 0fef74b06 ≈8b1baf3f0|同路径|
|2435 fad3f6651|protocol/naive/inbound.go|M +6/−8|Start|改 88f2d680c ≈8b1baf3f0|同路径|
|2435 fad3f6651|service/api/server.go|M +7/−8|Start|改 0fef74b06 ≈8b1baf3f0|同路径|
|2435 fad3f6651|service/api/web_bridge.go|M +3/−4|prepareHeaders,writeTrailerFrame|同  ≈8b1baf3f0|同路径|
|2435 fad3f6651|service/api/web_bridge_websocket.go|M +1/−2|writeTrailerFrame|同 b7cc4b827 ≈8b1baf3f0|同路径|
|2435 fad3f6651|service/derp/service.go|M +7/−9|Start|改 0fef74b06 ≈8b1baf3f0|同路径|
|2435 fad3f6651|service/ssmapi/server.go|M +2/−2|Start|同  ≈8b1baf3f0|同路径|
|2435 fad3f6651|transport/v2raygrpc/server.go|M +2/−3|NewServer|改 69cd4bdcb ≈8b1baf3f0|同路径|
|2435 fad3f6651|transport/v2raygrpclite/server.go|M +5/−16|NewServer,Network|改 0fef74b06 ≈8b1baf3f0|同路径|
|2435 fad3f6651|transport/v2rayhttp/server.go|M +11/−24|NewServer,Serve|改 0fef74b06 ≈8b1baf3f0|同路径|
|2437 ce1e4a5f7|cmd/internal/merge_apple_xcframework/main.go|D +0/−172|init,main,merge|离  ≈a9ed5b201|未定位|
|2437 ce1e4a5f7|experimental/libbox/build_info.go|M +2/−3|ReadAndroidVPNType|改 c331b7e37 ≈f084c7b87|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/command_client.go|M +38/−31|handleLogStream,handleStatusStream,handleGroupStream,handleClashModeStream,handleConnectionsStream…|改 1cf19ba38 ≈f084c7b87|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/command_server.go|M +4/−4|Close,StartOrReloadService|改 02ddc1a49 ≈f084c7b87|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/command_types.go|M +122/−205|GetItems,Iterator,NewConnections,ApplyEvents,evictClosedConnections…|改 276c81fc9 ≈f084c7b87|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/command_types_ikev2.go|M +19/−38|Endpoints,IPv4,IPv6,DNS,ikev2EndpointStatusFromGRPC|离 35336d802 ≈f084c7b87|MEM-07 experimental/libbox/command_server.go|
|2437 ce1e4a5f7|experimental/libbox/command_types_nq.go|M +4/−4|networkQualityProgressFromGRPC|同  ≈a9ed5b201|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/command_types_openconnect.go|M +51/−98|Endpoints,IPv4,IPv6,DNS,Fields…|离 1cf19ba38 ≈f084c7b87|MEM-07 experimental/libbox/command_server.go|
|2437 ce1e4a5f7|experimental/libbox/command_types_openvpn.go|M +25/−42|Endpoints,IPv4,IPv6,DNS,openVPNStatusUpdateFromGRPC…|离 35336d802 ≈f084c7b87|MEM-07 experimental/libbox/command_server.go|
|2437 ce1e4a5f7|experimental/libbox/command_types_stun.go|M +4/−4|stunTestProgressFromGRPC|同  ≈a9ed5b201|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/command_types_taildrop.go|M +11/−25|Files,Receiving,taildropInboxFromGRPC|改 1cf19ba38 ≈f084c7b87|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/command_types_tailscale.go|M +28/−59|Endpoints,UserGroups,Peers,TailscaleIPs,SSHHostKeys…|改  ≈f084c7b87|FIX-08 同路径|
|2437 ce1e4a5f7|experimental/libbox/command_types_tailscale_ping.go|M +3/−3|tailscalePingResultFromGRPC|同  ≈a9ed5b201|FIX-08 同路径|
|2437 ce1e4a5f7|experimental/libbox/command_types_tailscale_ssh.go|M +1/−1||改 7c0ea2163 ≈f084c7b87|FIX-08 同路径|
|2437 ce1e4a5f7|experimental/libbox/command_types_usbip.go|M +16/−24|IsoPacketCount,GetIsoPacket,usbURBRequestFromGRPC|改 1cf19ba38 ≈f084c7b87|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/command_types_usbip_local.go|M +1/−11|Interfaces|同  ≈a9ed5b201|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/command_types_usbip_local_darwin.go|M +31/−35|ListDevices,Attach,detachMissing,onURBRequest,OnReady…|改 1cf19ba38 ≈f084c7b87|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/command_types_usbip_local_stub.go|M +3/−3|NewUSBLocalProvider,ListDevices,Attach|改 02ddc1a49 ≈f084c7b87|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/command_types_usbip_status.go|M +16/−43|Servers,Devices,Interfaces,usbipServerStatusUpdateFromGRPC,usbipServerStatusFromGRPC…|改 3d7d70e76 ≈f084c7b87|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/config.go|M +7/−7|MyInterfaces,GenerateConfigSchema,FormatConfig|改  ≈f084c7b87|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/connection_owner_darwin.go|M +1/−1|FindConnectionOwner|改 c331b7e37 ≈f084c7b87|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/deprecated.go|M +3/−23|Impending,Message,MessageWithLink|同  ≈a9ed5b201|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/fdroid.go|M +6/−12|CheckFDroidUpdate,PingFDroidMirrors,PingFDroidMirror|改 1cf19ba38 ≈f084c7b87|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/fdroid_mirrors.go|M +2/−8|GetFDroidMirrors|改 c331b7e37 ≈f084c7b87|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/http.go|M +4/−4|errorString,GetContent|同  ≈a9ed5b201|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/iterator.go|D +0/−63|newIterator,newPtrIterator,Len,HasNext,Next…|离  ≈a9ed5b201|MEM-07 experimental/libbox/command_server.go|
|2437 ce1e4a5f7|experimental/libbox/native_shell_session.go|M +10/−10|OpenNativeShellSession|同 b7cc4b827 ≈a9ed5b201|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/native_shell_session_stub.go|M +4/−4|OpenNativeShellSession|同  ≈a9ed5b201|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/neighbor.go|M +0/−5||同  ≈a9ed5b201|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/neighbor_darwin.go|M +6/−6|SubscribeNeighborTable,loop,ReadBootpdLeases|同  ≈a9ed5b201|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/neighbor_linux.go|M +3/−3|SubscribeNeighborTable,loop|同  ≈a9ed5b201|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/neighbor_unix.go|M +4/−21|tableToIterator,tableToEntries,HasNext,Next|同  ≈a9ed5b201|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/networkquality.go|M +2/−2|Start|同  ≈a9ed5b201|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/panic.go|D +0/−12|wrapString|离  ≈a9ed5b201|MEM-07 experimental/libbox/command_server.go|
|2437 ce1e4a5f7|experimental/libbox/platform.go|M +14/−59|SetGroups,Groups,SetProcessPaths,ProcessPaths,SetAndroidPackageNames…|改 c331b7e37 ≈f084c7b87|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/profile_import.go|M +13/−33|Append,Encode,EncodeProfiles,Decode,DecodeProfiles…|改 c331b7e37 ≈f084c7b87|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/service.go|M +15/−21|UsePlatformNetworkInterfaces,NetworkInterfaces,FindConnectionOwner,OpenShellSession,LookupUser…|改 c331b7e37 ≈f084c7b87|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/signal_handler_darwin.go|M +1/−1|forceGoSIGTRAPHandler|同  ≈a9ed5b201|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/stun.go|M +2/−2|Start|同  ≈a9ed5b201|MEM-07 同路径|
|2437 ce1e4a5f7|experimental/libbox/tun.go|M +48/−69|Address,Prefix,Mask,String,mapRoutePrefix…|改 c331b7e37 ≈f084c7b87|MEM-07 同路径|
|2438 88f2d680c|protocol/naive/inbound.go|M +5/−1|Start|改 0fef74b06 ≈899d999a5|同路径|
|2440 1cf19ba38|experimental/libbox/command_client.go|M +26/−29|AddCommand,NewStandaloneCommandClient,NewCommandClient,connect,SubscribeOpenConnectStatus…|改 02ddc1a49 ≈5edb6a7b8|MEM-07 同路径|
|2440 1cf19ba38|experimental/libbox/command_client_remote.go|M +1/−1|newRemoteConnection,NewRemoteCommandClient|改 c331b7e37 ≈5edb6a7b8|MEM-07 同路径|
|2440 1cf19ba38|experimental/libbox/command_types_openconnect.go|M +42/−43|NewOpenConnectFormValues,Add,NewOpenConnectBrowserResult,AddCookie,AddHeader…|离 35336d802 ≈5edb6a7b8|MEM-07 experimental/libbox/command_server.go|
|2440 1cf19ba38|experimental/libbox/command_types_taildrop.go|M +6/−16|taildropInboxFromGRPC,NewTaildropSendOptions,AddFile|改 7c0ea2163 ≈5edb6a7b8|MEM-07 同路径|
|2440 1cf19ba38|experimental/libbox/command_types_usbip.go|M +24/−37|NewUSBDeviceDescriptor,AddInterface,toProto,NewUSBURBResponse,AddIsoPacket…|改 7c0ea2163 ≈5edb6a7b8|MEM-07 同路径|
|2440 1cf19ba38|experimental/libbox/command_types_usbip_local_darwin.go|M +26/−22|close,sendResponse,usbLocalDeviceInfoFromUSBIP,usbDeviceDescriptorFromLocalInfo,usbIPRequestFromLocalProvider…|改 02ddc1a49 ≈5edb6a7b8|MEM-07 同路径|
|2440 1cf19ba38|experimental/libbox/dns.go|M +42/−79|Exchange,ExchangeAsync,OnCancel,Success,RawSuccess…|同  ≈5edb6a7b8|MEM-07 同路径|
|2440 1cf19ba38|experimental/libbox/fdroid.go|M +16/−22|CheckFDroidUpdate,PingFDroidMirrors|改 c331b7e37 ≈5edb6a7b8|MEM-07 同路径|
|2442 bd08b6903|experimental/locale/locale.go|M +27/−39|FromContext,selectLocale,Set,match|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_ar.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_bg.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_bn.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_ca.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_cs.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_da.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_de.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_el.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_es.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_es_419.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_fa.go|M +21/−23|init|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_fi.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_fr.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_fr_CA.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_gu.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_he.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_hi.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_hr.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_hu.go|A +24/−0|A,s,a|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_id.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_it.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_ja.go|A +24/−0||改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_kk.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_kn.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_ko.go|A +24/−0|s은,s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_lt.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_ml.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_mr.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_ms.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_nb.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_nl.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_or.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_pa.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_pl.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_pt_BR.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_pt_PT.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_ro.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_ru.go|M +21/−23|init|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_sk.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_sl.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_sv.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_ta.go|A +24/−0||改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_te.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_th.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_tr.go|A +24/−0|konumuna|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_uk.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_ur.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_vi.go|A +24/−0|s|改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_zh_CN.go|D +0/−28|init|离  ≈a9ed5b201|未定位|
|2442 bd08b6903|experimental/locale/locale_zh_HK.go|A +24/−0||改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_zh_Hans.go|A +26/−0||改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_zh_Hant.go|A +24/−0||改 35336d802 ≈9c6b14237|同路径|
|2442 bd08b6903|experimental/locale/locale_zh_TW.go|D +0/−26|init|离  ≈a9ed5b201|未定位|
|2443 f2784a440|cmd/internal/format_docs/main.go|D +0/−117|main,processFile|离  ≈a9ed5b201|未定位|
|2443 f2784a440|common/tls/client.go|M +2/−2|NewClientWithOptions|改 7382be7ba ≈977ca22da|LXPORT-04 同路径|
|2443 f2784a440|common/tls/server.go|M +2/−2|NewServerWithOptions|同  ≈a9ed5b201|LXPORT-04 同路径|
|2443 f2784a440|experimental/deprecated/constants.go|M +10/−10||改 7382be7ba ≈977ca22da|同路径|
|2443 f2784a440|option/dns.go|M +2/−2||改  ≈a9ed5b201|同路径|
|2443 f2784a440|option/inbound.go|M +1/−1|UnmarshalJSONContext|同  ≈a9ed5b201|同路径|
|2443 f2784a440|protocol/tun/inbound.go|M +1/−1|NewInbound|改 98228c11a ≈977ca22da|ARCH-02 同路径|
|2444 3d7d70e76|adapter/usbip.go|M +6/−1|SubscribeDevices|同  ≈a9ed5b201|同路径|
|2444 3d7d70e76|daemon/started_service.pb.go|M +11/−2|GetDevices,GetReadOnly|改 9902f4bff ≈983fa7b8c|MEM-07 同路径|
|2444 3d7d70e76|daemon/started_service_usbip.go|M +10/−16|SubscribeUSBIPServerStatus|同  ≈983fa7b8c|MEM-07 同路径|
|2444 3d7d70e76|experimental/libbox/command_types_usbip_status.go|M +2/−0|usbipServerStatusFromGRPC|同  ≈983fa7b8c|MEM-07 同路径|
|2444 3d7d70e76|service/usbip/server.go|M +1/−1|RemoveDevice,SubscribeDevices|同  ≈a9ed5b201|同路径|
|2445 a3324067e|transport/http/client_h3.go|M +26/−8|acquire,openRequestStream,connect|改 6780fd65c ≈8f5a5bdaa|FIX-06 同路径|
|2446 a41900777|transport/http/forward.go|M +11/−1|serveForward|改 9061d5b80 ≈e91c39730|FIX-06 同路径|
|2446 a41900777|transport/http/server_h2.go|M +1/−0|newUpstreamConn|改 9061d5b80 ≈e91c39730|FIX-06 同路径|
|2447 043353652|transport/wireguard/endpoint.go|M +15/−18|Start,SetIdle,resume,Lookup,onPauseUpdated…|离 7c0ea2163 ≈a141bd301|ARCH-01/FIX-01 同路径|
|2448 76b2bf1af|protocol/ikev2/client.go|M +1/−0|handleTunnelConfiguration|改 1d88c4072 ≈9b3f43a08|同路径|
|2448 76b2bf1af|transport/device/system.go|M +38/−21|newSystemDevice,startLocked,UpdateConfiguration,writePacket,DialContext…|改 c2a5797b7 ≈9b3f43a08|同路径|
|2448 76b2bf1af|transport/device/system_stack.go|M +10/−12|SetPacketWriter|改 98228c11a ≈9b3f43a08|同路径|
|2448 76b2bf1af|transport/wireguard/device_system.go|M +4/−5|Start|离 916921c7f ≈a9ed5b201|ARCH-01/FIX-01 同路径|
|2449 c2a5797b7|transport/device/system.go|M +1/−1|UpdateConfiguration|改 98228c11a ≈561892a3b|同路径|
|2450 6780fd65c|transport/http/client_h3.go|M +9/−19|openRequestStream,connect|改 7c0ea2163 ≈444ba939d|FIX-06 同路径|
|2451 1d88c4072|option/ikev2.go|M +1/−2||改 bc8634055 ≈a9ed5b201|同路径|
|2451 1d88c4072|option/masque.go|M +1/−2||改 ccff3057e ≈e61b468d7|ARCH-03/FIX-07 同路径|
|2451 1d88c4072|option/openvpn.go|M +1/−2||同  ≈a9ed5b201|同路径|
|2451 1d88c4072|option/vpn.go|A +56/−0|BuildVPNAddressPools|同  ≈a9ed5b201|同路径|
|2451 1d88c4072|protocol/ikev2/client.go|M +4/−4|DetachReturn,writePacketBuffers|改 916921c7f ≈e61b468d7|同路径|
|2451 1d88c4072|protocol/ikev2/endpoint.go|M +14/−11|newConnection,newPacketConnection,newDNSPacket,judgeFlow|同  ≈a9ed5b201|同路径|
|2451 1d88c4072|protocol/ikev2/server.go|M +27/−23|buildServerOptions,DetachReturn,writePacketBuffersByDestination|改 916921c7f ≈a9ed5b201|同路径|
|2451 1d88c4072|protocol/masque/client.go|M +4/−4|DetachReturn,writePacketBuffers|改 ccff3057e ≈e61b468d7|ARCH-03/FIX-07 同路径|
|2451 1d88c4072|protocol/masque/endpoint.go|M +14/−11|newDeviceOptions,newConnection,newPacketConnection,newDNSPacket,judgeFlow|同  ≈a9ed5b201|ARCH-03/FIX-07 同路径|
|2451 1d88c4072|protocol/masque/server.go|M +24/−17|NewServerEndpoint,DetachReturn,writePacketBuffers|改 916921c7f ≈a9ed5b201|ARCH-03/FIX-07 同路径|
|2451 1d88c4072|protocol/openvpn/endpoint.go|M +1/−2|packetSourceAddress,authenticatorFromUsers|改  ≈e61b468d7|同路径|
|2451 1d88c4072|protocol/openvpn/server.go|M +8/−3|buildServerTLSOptions,applyServerPushOptions|改 916921c7f ≈e61b468d7|同路径|
|2451 1d88c4072|transport/masque/pool.go|M +66/−23|newAddressPool,usable,allocate|同  ≈a9ed5b201|ARCH-03/FIX-07 同路径|
|2451 1d88c4072|transport/masque/server.go|M +39/−17|NewServer,NewTunnelRequest,lookup,Contains,AuthenticatedUsername…|改 a4baf7361 ≈e61b468d7|ARCH-03/FIX-07 同路径|
|2452 02ddc1a49|daemon/started_service.go|M +7/−7|NewStartedService,StartOrReloadService,SetError,SetGroupExpand|改 9902f4bff ≈835a7d843|MEM-07 同路径|
|2452 02ddc1a49|experimental/boxdd/authenticode_windows.go|D +0/−131|authenticodeSigner,verifiedSignerCertificate,validateCodeSigningCertificate,validateUntrustedSelfSignedCertificate|离  ≈a9ed5b201|同路径|
|2452 02ddc1a49|experimental/boxdd/cmd_worker_windows.go|M +12/−11|prepareWorkerParent,connectDaemon|同  ≈a9ed5b201|同路径|
|2452 02ddc1a49|experimental/boxdd/insecure_mode_linux.go|D +0/−32|registerSecurityPolicy,insecureModeAvailable,insecureModePlatformName,insecureModeEnabled|离  ≈a9ed5b201|未定位|
|2452 02ddc1a49|experimental/boxdd/insecure_mode_path_linux.go|D +0/−9|normalizeRestrictedPath|离  ≈a9ed5b201|未定位|
|2452 02ddc1a49|experimental/boxdd/insecure_mode_path_windows.go|D +0/−12|normalizeRestrictedPath|离  ≈a9ed5b201|未定位|
|2452 02ddc1a49|experimental/boxdd/insecure_mode_supported.go|M +9/−194|insecureFeatureError,registerSecurityPolicy,insecureModeAvailable,CheckFeature,BasePath…|改 f3e2ffeed ≈835a7d843|同路径|
|2452 02ddc1a49|experimental/boxdd/insecure_mode_windows.go|D +0/−32|registerSecurityPolicy,insecureModeAvailable,insecureModePlatformName,insecureModeEnabled|离  ≈a9ed5b201|未定位|
|2452 02ddc1a49|experimental/boxdd/peer_windows.go|M +14/−50|serverHandshake,initializeServerIdentity,processParentIsApplication,processParentID,openLockedExecutable…|同  ≈a9ed5b201|同路径|
|2452 02ddc1a49|experimental/boxdd/platform_windows.go|M +12/−530|Initialize,UsePlatformAutoDetectInterfaceControl,AutoDetectInterfaceControl,UsePlatformInterface,OpenInterface…|同  ≈a9ed5b201|同路径|
|2452 02ddc1a49|experimental/boxdd/security_windows.go|M +7/−6|secureWindowsInstallation|同  ≈a9ed5b201|同路径|
|2452 02ddc1a49|experimental/boxdd/update_executable.go|D +0/−77|validateNSISExecutable|离  ≈a9ed5b201|未定位|
|2452 02ddc1a49|experimental/boxdd/update_windows.go|M +3/−257|waitUpdateInstaller,windowsExecutableIdentity,windowsVersionString,launchUpdateInstaller,createUpdateInstallerProcess|同  ≈a9ed5b201|同路径|
|2452 02ddc1a49|〔略〕|D +0/−376|〔略〕|离  ≈a9ed5b201|未定位|
|2452 02ddc1a49|experimental/desktop/authenticode_windows.go|A +169/−0|AuthenticodeSigner,verifiedSignerCertificate,validateCodeSigningCertificate,validateUntrustedSelfSignedCertificate,OpenLockedExecutable…|同  ≈a9ed5b201|同路径|
|2452 02ddc1a49|experimental/desktop/platform_windows.go|A +559/−0|NewWindowsPlatform,Initialize,UsePlatformAutoDetectInterfaceControl,AutoDetectInterfaceControl,UsePlatformInterface…|同  ≈a9ed5b201|同路径|
|2452 02ddc1a49|experimental/desktop/security.go|A +210/−0|RegisterSecurityPolicy,CheckFeature,BasePath,TempPath,checkPath…|改 f3e2ffeed ≈835a7d843|同路径|
|2452 02ddc1a49|experimental/desktop/security_linux.go|A +11/−0|normalizeRestrictedPath|同  ≈a9ed5b201|同路径|
|2452 02ddc1a49|experimental/desktop/security_windows.go|A +14/−0|normalizeRestrictedPath|同  ≈a9ed5b201|同路径|
|2452 02ddc1a49|experimental/desktop/update_executable_windows.go|A +77/−0|validateNSISExecutable|同  ≈a9ed5b201|同路径|
|2452 02ddc1a49|experimental/desktop/update_windows.go|A +319/−0|InstallUpdate,InstallOwnerUpdate,windowsExecutableIdentity,windowsVersionString,launchUpdateInstaller…|改 14d9325d5 ≈835a7d843|同路径|
|2452 02ddc1a49|〔略〕|A +377/−0|〔略〕|改 916921c7f ≈a9ed5b201|同路径|
|2452 02ddc1a49|experimental/libbox/command_client.go|M +15/−14|dialTarget,handleConnectionsStream,StartSTUNTest,subscribeStatus,SubscribeTailscaleStatus…|改 cec24f173 ≈835a7d843|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/command_client_desktop.go|A +167/−0|desktopClient,callDesktopWithResult,StartOrReloadService,SubscribeServiceStatus,SubscribeNotifications…|改 14d9325d5 ≈835a7d843|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/command_client_reports.go|A +166/−0|reportSettingsFromProto,toProto,GetReportSettings,SetReportSettings,ListReports…|改 5529ea58e ≈a9ed5b201|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/command_reports_windows.go|A +289/−0|openReports,openReport,reportLookupError,report,forEachReport…|改 14d9325d5 ≈835a7d843|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/command_server.go|M +46/−63|newCommandServer,NewCommandServer,Start,serve,Upstream…|改 c331b7e37 ≈835a7d843|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/command_server_windows.go|A +268/−0|NewWindowsCommandServer,Start,SessionChanged,Close,saveState…|改 14d9325d5 ≈835a7d843|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/command_settings_windows.go|A +169/−0|insecureModeEnabled,GetSecuritySettings,SetInsecureModeEnabled,GetWorkingDirectory,DestroyWorkingDirectory…|改 14d9325d5 ≈835a7d843|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/command_socket_unix.go|A +14/−0|dialCommandSocket|同  ≈a9ed5b201|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/command_socket_windows.go|A +18/−0|dialCommandSocket|同  ≈a9ed5b201|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/command_types_usbip_local_darwin.go|M +0/−52|sendResponse,usbLocalDeviceInfoFromUSBIP,usbDeviceDescriptorFromLocalInfo|同  ≈835a7d843|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/command_types_usbip_local_native.go|A +57/−0|usbLocalDeviceInfoFromUSBIP,usbDeviceDescriptorFromLocalInfo|同  ≈a9ed5b201|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/command_types_usbip_local_stub.go|M +1/−1||同  ≈835a7d843|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/command_types_usbip_local_windows.go|A +143/−0|NewUSBLocalProvider,request,ListDevices,Attach,Detach…|改 5182597eb ≈835a7d843|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/command_usbip_windows.go|A +219/−0|Submit,AbortEndpoint,close,localUSBDescriptor,request…|改 5182597eb ≈835a7d843|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/internal/desktop/service.pb.go|A +999/−0|Enum,String,Descriptor,Type,Number…|改 14d9325d5 ≈835a7d843|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/internal/desktop/service_grpc.pb.go|A +665/−0|NewDesktopClient,StartOrReloadService,GetWorkingDirectory,DestroyWorkingDirectory,GetSecuritySettings…|改 14d9325d5 ≈835a7d843|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/log.go|M +18/−13|CreateZipArchive,writeZipArchive|改 7c0ea2163 ≈835a7d843|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/setup.go|M +7/−3|applySetupOptions,ReloadSetupOptions,applyOOMOptions|改 c331b7e37 ≈835a7d843|MEM-07 同路径|
|2452 02ddc1a49|experimental/libbox/update_windows.go|A +39/−0|InstallUpdate|同  ≈a9ed5b201|MEM-07 同路径|
|2453 276c81fc9|experimental/libbox/command_connections.go|A +217/−0|NewConnections,ApplyEvents,Get,Query,compareDate…|改 deb301cd7 ≈a9ed5b201|MEM-07 同路径|
|2453 276c81fc9|experimental/libbox/command_types.go|M +0/−158|NewConnections,ApplyEvents,evictClosedConnections,FilterState,SortByDate…|改 c331b7e37 ≈a8de60314|MEM-07 同路径|
|2454 cec24f173|experimental/libbox/command_client.go|M +28/−6|handleLogStream,watchDefaultLogLevel|改 9902f4bff ≈d08ce9cbf|MEM-07 同路径|
|2455 14d9325d5|experimental/desktop/update_windows.go|M +18/−3|RemoveStagedUpdate,installUpdate,InstallUpdate,InstallOwnerUpdate|同  ≈4a631e3a1|同路径|
|2455 14d9325d5|experimental/libbox/command_client_desktop.go|M +36/−0|callDesktopWithResult,GetServiceOwnership,ClaimService,TakeOverService|改 c331b7e37 ≈4a631e3a1|MEM-07 同路径|
|2455 14d9325d5|experimental/libbox/command_peer_windows.go|A +162/−0|AuthType,ClientHandshake,ServerHandshake,Info,Clone…|同  ≈a9ed5b201|MEM-07 同路径|
|2455 14d9325d5|experimental/libbox/command_reports_windows.go|M +6/−5|openReport,ReadReport|改 5529ea58e ≈4a631e3a1|MEM-07 同路径|
|2455 14d9325d5|experimental/libbox/command_server_windows.go|M +342/−47|NewWindowsCommandServer,Start,restoreOwnerSession,SessionChanged,Close…|改 f3e2ffeed ≈4a631e3a1|MEM-07 同路径|
|2455 14d9325d5|experimental/libbox/command_settings_windows.go|M +15/−3|SetInsecureModeEnabled,DestroyWorkingDirectory,defaultWindowsReportSettings|改 916921c7f ≈4a631e3a1|MEM-07 同路径|
|2455 14d9325d5|experimental/libbox/internal/desktop/service.pb.go|M +226/−109|Enum,String,Descriptor,Type,Number…|改 5529ea58e ≈4a631e3a1|MEM-07 同路径|
|2455 14d9325d5|experimental/libbox/internal/desktop/service_grpc.pb.go|M +117/−0|NewDesktopClient,GetDaemonInfo,ClaimService,TakeOverService,InstallUpdate…|同  ≈4a631e3a1|MEM-07 同路径|
|2455 14d9325d5|service/oomkiller/recorder.go|M +28/−0|Close,Relocate|同  ≈a9ed5b201|同路径|
|2456 8738ec7b7|cmd/internal/update_windows_version/main.go|A +50/−0|init,main|同  ≈a9ed5b201|同路径|
|2457 9061d5b80|transport/http/forward.go|M +1/−11|serveForward|改 69cd4bdcb ≈c18162fd5|FIX-06 同路径|
|2457 9061d5b80|transport/http/server_h2.go|M +0/−1|newUpstreamConn|改 8abf32a1c ≈c18162fd5|FIX-06 同路径|
|2458 8abf32a1c|transport/http/server_h2.go|M +7/−17|serveHTTP2,serveConnect|改 69cd4bdcb ≈a9ed5b201|FIX-06 同路径|
|2458 8abf32a1c|transport/http/server_h2_scheme.go|D +0/−113|encodeProxyScheme,newHTTP2ProxyConn,Read,takeHTTP2Scheme|离  ≈a9ed5b201|FIX-06 同路径|
|2459 0fef74b06|common/badhttp/server.go|M +2/−21|ConfigureHTTP2|同  ≈a9ed5b201|同路径|
|2459 0fef74b06|protocol/hysteria2/realm.go|M +1/−1|NewRealmService|同  ≈a9ed5b201|同路径|
|2459 0fef74b06|protocol/naive/inbound.go|M +1/−1|Start|改 69cd4bdcb ≈dbff0eafc|同路径|
|2459 0fef74b06|service/api/server.go|M +1/−1|Start|改 38cab3be5 ≈a9ed5b201|同路径|
|2459 0fef74b06|service/derp/service.go|M +1/−1|Start|改 0f829e32f ≈a9ed5b201|同路径|
|2459 0fef74b06|transport/v2raygrpclite/server.go|M +1/−1|NewServer|改 b70597736 ≈dbff0eafc|同路径|
|2459 0fef74b06|transport/v2rayhttp/server.go|M +1/−1|NewServer|改 69cd4bdcb ≈a9ed5b201|同路径|
|2460 7d01f64f3|transport/http/client.go|M +0/−1|NewClientWithTLS|改 b70597736 ≈151aba445|FIX-06 同路径|
|2461 9902f4bff|daemon/attached_service.go|M +1/−0|NewAttachedService|同  ≈a9ed5b201|MEM-07 同路径|
|2461 9902f4bff|daemon/instance.go|M +1/−0|newInstance|改 f78d3958c ≈c050da825|MEM-07 同路径|
|2461 9902f4bff|daemon/started_service.go|M +142/−120|NewStartedService,resetLogs,updateDefaultLogLevel,interruptStart,waitForStarted…|改 35336d802 ≈c050da825|MEM-07 同路径|
|2461 9902f4bff|daemon/started_service.pb.go|M +173/−161|GetReset_,GetDefaultLevel,file_daemon_started_service_proto_init|改 35336d802 ≈c050da825|MEM-07 同路径|
|2461 9902f4bff|experimental/libbox/command_client.go|M +5/−28|handleLogStream,watchDefaultLogLevel,handleConnectionsStream|改 5182597eb ≈c050da825|MEM-07 同路径|
|2462 f3e2ffeed|experimental/boxdd/insecure_mode_stub.go|M +1/−0||同  ≈a9ed5b201|同路径|
|2462 f3e2ffeed|experimental/boxdd/insecure_mode_supported.go|M +4/−1|RegisterSecurityPolicy,SetDirectories|同  ≈8bffcf02b|同路径|
|2462 f3e2ffeed|experimental/boxdd/server.go|M +2/−0|configureWorkingDirectoryLocked|改 c331b7e37 ≈8bffcf02b|同路径|
|2462 f3e2ffeed|experimental/desktop/security.go|M +90/−76|RegisterSecurityPolicy,SetDirectories,directories,CheckFeature,BasePath…|同  ≈8bffcf02b|同路径|
|2462 f3e2ffeed|experimental/libbox/command_server_windows.go|M +46/−27|NewWindowsCommandServer,configureOwnerLocked,prepareWindowsUserDirectory,authorizeStream,authorizeAndPrepare|改 7c0ea2163 ≈8bffcf02b|MEM-07 同路径|
|2463 5182597eb|experimental/libbox/command_client.go|M +21/−12|Disconnect,getClientForCall,ProvideUSBDevices|改 c331b7e37 ≈4bdaae33a|MEM-07 同路径|
|2463 5182597eb|experimental/libbox/command_types_usbip_local_windows.go|M +88/−33|open,NewUSBLocalProvider,request,Attach,Close|同  ≈4bdaae33a|MEM-07 同路径|
|2463 5182597eb|experimental/libbox/command_usbip_windows.go|M +172/−57|AbortEndpoint,close,localUSBDescriptor,request,dynamicUSBIPServer…|同  ≈4bdaae33a|MEM-07 同路径|
|2464 c331b7e37|experimental/boxdd/application_service.go|M +1/−1|EncodeProfile|同  ≈a9ed5b201|同路径|
|2464 c331b7e37|experimental/boxdd/cmd_run.go|M +1/−1|prepareWorkingDirectory|同  ≈a9ed5b201|同路径|
|2464 c331b7e37|experimental/boxdd/server.go|M +2/−2|configureWorkingDirectoryLocked,startServiceLocked|改 5529ea58e ≈f4ff2cdc3|同路径|
|2464 c331b7e37|experimental/libbox/bridge_service_darwin.go|M +1/−4|NewBridgeService|同  ≈a9ed5b201|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/bridge_service_linux.go|M +1/−4|NewBridgeService|同  ≈a9ed5b201|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/bridge_stub.go|M +1/−1|NewBridgeService|同  ≈a9ed5b201|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/build_info.go|M +3/−3|ReadAndroidVPNType|同  ≈f4ff2cdc3|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/command_client.go|M +19/−16|ClearLogs,GetSystemProxyStatus,SubscribeIKEv2Status,SubmitOpenVPNChallengeResponse,StartTailscalePing…|改 7c0ea2163 ≈f4ff2cdc3|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/command_client_desktop.go|M +2/−4|SubscribeServiceStatus,SubscribeNotifications|改 35336d802 ≈f4ff2cdc3|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/command_client_remote.go|M +3/−6|newRemoteConnection,NewRemoteCommandClient,NewStandaloneRemoteCommandClient|同  ≈f4ff2cdc3|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/command_server.go|M +2/−2|StartOrReloadService|改 5529ea58e ≈f4ff2cdc3|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/command_types.go|M +0/−10|connectionFromGRPC,systemProxyStatusFromGRPC|改 7c0ea2163 ≈f4ff2cdc3|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/connection_owner_android.go|M +5/−5|FindConnectionOwner|同  ≈a9ed5b201|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/connection_owner_darwin.go|M +6/−6|FindConnectionOwner|同  ≈f4ff2cdc3|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/fdroid.go|M +38/−36|CheckFDroidUpdate,newFDroidRequest,checkFDroidAPI,checkFDroidV2,checkFDroidV1|同  ≈f4ff2cdc3|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/fdroid_mirrors.go|M +2/−0||同 b7cc4b827 ≈f4ff2cdc3|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/platform.go|M +6/−10|NewWIFIState|改 cb190ae4e ≈f4ff2cdc3|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/profile_import.go|M +37/−37|Encode,EncodeErrorMessage,DecodeErrorMessage,EncodeProfileContentRequest,DecodeProfileContentRequest…|同  ≈f4ff2cdc3|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/remote_profile.go|M +4/−4|ParseRemoteProfileImportLink|同  ≈a9ed5b201|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/service.go|M +6/−10|OpenInterface,UsePlatformWIFIMonitor,UsePlatformNotification,CheckPlatformShell,UsePlatformBridge|改 812bd929d ≈f4ff2cdc3|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/setup.go|M +3/−3|applySetupOptions,ReloadSetupOptions,applyOOMOptions,Setup|改 5529ea58e ≈f4ff2cdc3|MEM-07 同路径|
|2464 c331b7e37|experimental/libbox/tun.go|M +58/−115|mapRoutePrefix,GetInet4Address,GetInet6Address,GetDNSMode,GetDNSServerAddress…|同  ≈f4ff2cdc3|MEM-07 同路径|
|2465 a4baf7361|transport/masque/server.go|M +10/−2|AuthenticatedUsername|改 a5e8a9d92 ≈a953f221b|ARCH-03/FIX-07 同路径|
|2466 7c0ea2163|experimental/libbox/command_client.go|M +91/−128|StartNetworkQualityTest,StartSTUNTest,subscribeStatus,receiveStream,StartTailscalePing…|改 35336d802 ≈0c977d1d8|MEM-07 同路径|
|2466 7c0ea2163|experimental/libbox/command_server_windows.go|M +27/−0|prepareWindowsUserDirectory,migrateWindowsLegacyFiles|改 5529ea58e ≈0c977d1d8|MEM-07 同路径|
|2466 7c0ea2163|experimental/libbox/command_types.go|M +1/−3|Do|改  ≈0c977d1d8|MEM-07 同路径|
|2466 7c0ea2163|experimental/libbox/command_types_taildrop.go|M +1/−3|FinishFile|改 a4135950e ≈0c977d1d8|MEM-07 同路径|
|2466 7c0ea2163|experimental/libbox/command_types_tailscale_ssh.go|M +3/−21|SendResize,Close|同  ≈0c977d1d8|FIX-08 同路径|
|2466 7c0ea2163|experimental/libbox/command_types_usbip.go|M +1/−14|toProto,SendURBResponse,Close|同  ≈0c977d1d8|MEM-07 同路径|
|2466 7c0ea2163|experimental/libbox/log.go|M +3/−1|archiveCrashReport|改 5529ea58e ≈0c977d1d8|MEM-07 同路径|
|2466 7c0ea2163|transport/http/client_h3.go|M +7/−2|openStream|改 ccff3057e ≈0c977d1d8|FIX-06 同路径|
|2466 7c0ea2163|transport/wireguard/endpoint.go|M +2/−1|resume,resumeLocked|离 916921c7f ≈0c977d1d8|ARCH-01/FIX-01 同路径|
|2467 7382be7ba|adapter/inbound.go|M +1/−2||改 b990a4df0 ≈5a39cd6ce|同路径|
|2467 7382be7ba|common/tls/client.go|M +35/−15|parseTLSSpoofOptions,parseClientHelloOptions,applyTLSSpoof,wrapConn|改 0f829e32f ≈5a39cd6ce|LXPORT-04 同路径|
|2467 7382be7ba|common/tls/reality_client.go|M +5/−1|Client,ClientHandshake|改 416efcd26 ≈5a39cd6ce|LXPORT-04 同路径|
|2467 7382be7ba|common/tls/std_client.go|M +20/−44|STDConfig,Client,newSTDClient|改 0f829e32f ≈5a39cd6ce|LXPORT-04 同路径|
|2467 7382be7ba|common/tls/system_client.go|M +1/−1|ValidateSystemTLSOptions|同  ≈5a39cd6ce|LXPORT-04 同路径|
|2467 7382be7ba|common/tls/utls_client.go|M +22/−47|STDConfig,SetSessionIDGenerator,newUTLSClient|改 0f829e32f ≈5a39cd6ce|LXPORT-04 同路径|
|2467 7382be7ba|common/tlsfragment/conn.go|M +68/−131|NewConn,Write,writeClientHello,writeSegments,writeRecords|改  ≈5a39cd6ce|LXPORT-04 同路径|
|2467 7382be7ba|common/tlsfragment/disorder.go|A +65/−0|writeDisorder,writeWithLowTTL|同  ≈a9ed5b201|LXPORT-04 同路径|
|2467 7382be7ba|common/tlsfragment/wait_linux.go|M +20/−0|writeAndWaitAck,waitForSend|同  ≈a9ed5b201|LXPORT-04 同路径|
|2467 7382be7ba|common/tlsfragment/wait_send_stub.go|A +7/−0|waitForSend|同  ≈a9ed5b201|LXPORT-04 同路径|
|2467 7382be7ba|constant/tls.go|M +6/−0|const|改  ≈a9ed5b201|同路径|
|2467 7382be7ba|experimental/deprecated/constants.go|M +10/−0||改 e2e2a245b ≈5a39cd6ce|同路径|
|2467 7382be7ba|option/rule_action.go|M +27/−7|UnmarshalJSONContext|改 41c6b9cfc ≈5a39cd6ce|同路径|
|2467 7382be7ba|option/rule_nested.go|M +2/−2|inspectRouteRuleAction|同  ≈a9ed5b201|同路径|
|2467 7382be7ba|option/tls.go|M +75/−4|ReplaceInboundTLSOptions,UnmarshalJSONContext,DescribeSchema,mergeRecordFragment|改  ≈5a39cd6ce|同路径|
|2467 7382be7ba|protocol/naive/outbound.go|M +1/−1|NewOutbound|改 e2e2a245b ≈5a39cd6ce|同路径|
|2467 7382be7ba|route/conn.go|M +12/−4|NewConnection|改 69cd4bdcb ≈a9ed5b201|MEM-05 同路径|
|2467 7382be7ba|route/route.go|M +2/−5||改 41c6b9cfc ≈5a39cd6ce|JJB-ARCH-03 同路径|
|2467 7382be7ba|route/rule/rule_action.go|M +4/−9|newRuleActionRouteOptions,Descriptions|改 41c6b9cfc ≈5a39cd6ce|JJB-ARCH-03 同路径|
|2469 af6578382|adapter/network.go|M +1/−0|GatewayMACAddresses|改 1800cc11a ≈14a433383|同路径|
|2469 af6578382|option/rule.go|M +1/−0||改 41c6b9cfc ≈14a433383|同路径|
|2469 af6578382|option/rule_dns.go|M +1/−0||改 41c6b9cfc ≈14a433383|同路径|
|2469 af6578382|route/network.go|M +1/−0||改 1800cc11a ≈14a433383|JJB-ARCH-03 同路径|
|2469 af6578382|route/network_environment.go|M +10/−6|NetworkEnvironment,GatewayMACAddresses,updateNetworkEnvironment|同  ≈a9ed5b201|JJB-ARCH-03 同路径|
|2469 af6578382|route/network_environment_darwin.go|M +5/−0|systemNeighborHardwareAddresses|同  ≈a9ed5b201|JJB-ARCH-03 同路径|
|2469 af6578382|route/network_environment_macos.go|A +51/−0|systemGatewayMACAddress|同  ≈a9ed5b201|JJB-ARCH-03 同路径|
|2469 af6578382|route/network_environment_macos_stub.go|A +12/−0|systemGatewayMACAddress|同  ≈a9ed5b201|JJB-ARCH-03 同路径|
|2469 af6578382|route/rule/rule_default.go|M +5/−0|NewDefaultRule|改 38cab3be5 ≈a9ed5b201|JJB-ARCH-03 同路径|
|2469 af6578382|route/rule/rule_dns.go|M +5/−0|NewDefaultDNSRule|同  ≈a9ed5b201|JJB-ARCH-03 同路径|
|2469 af6578382|route/rule/rule_item_gateway_mac_address.go|A +37/−0|NewGatewayMACAddressItem,Match,String|同  ≈a9ed5b201|JJB-ARCH-03 同路径|
|2469 af6578382|route/rule/rule_item_source_mac_address.go|M +9/−6|newMACAddressMap|同  ≈a9ed5b201|JJB-ARCH-03 同路径|
|2470 1800cc11a|adapter/network.go|M +2/−0|SourceAddresses|同  ≈1561c2b10|同路径|
|2470 1800cc11a|common/dialer/default.go|M +100/−68|NewDefault,DialContext,localAddress,dialerFor,DialParallelNetwork…|改 916921c7f ≈1561c2b10|同路径|
|2470 1800cc11a|common/dialer/default_parallel_interface.go|M +1/−1|dialInterface|同  ≈a9ed5b201|同路径|
|2470 1800cc11a|common/dialer/tfo.go|M +10/−18|DialSlowContext,newSlowOpenConn,Write|同  ≈a9ed5b201|同路径|
|2470 1800cc11a|common/sourceaddr/address.go|A +110/−0|Update,snapshot,Lookup,preferOver|同  ≈a9ed5b201|同路径|
|2470 1800cc11a|common/sourceaddr/address_darwin.go|A +93/−0|unixIoctlPtr,systemAddresses,readAddress|同  ≈a9ed5b201|同路径|
|2470 1800cc11a|common/sourceaddr/address_linux.go|A +59/−0|systemAddresses|同  ≈a9ed5b201|同路径|
|2470 1800cc11a|common/sourceaddr/address_other.go|A +9/−0|systemAddresses|同  ≈a9ed5b201|同路径|
|2470 1800cc11a|common/sourceaddr/address_windows.go|A +37/−0|systemAddresses|同  ≈a9ed5b201|同路径|
|2470 1800cc11a|common/sourceaddr/interface.go|A +15/−0|interfaceAddresses|同  ≈a9ed5b201|同路径|
|2470 1800cc11a|option/outbound.go|M +42/−2|MarshalText,UnmarshalText,DescribeSchema|改 38cab3be5 ≈a9ed5b201|同路径|
|2470 1800cc11a|route/network.go|M +11/−0|Start,InterfaceFinder,SourceAddresses|改  ≈1561c2b10|JJB-ARCH-03 同路径|
|2471 98228c11a|protocol/bridge/backend_darwin.go|M +5/−3|Start,start|同  ≈a9ed5b201|同路径|
|2471 98228c11a|protocol/tailscale/endpoint.go|M +4/−7|start|改 916921c7f ≈e4a8e1969|FIX-08 同路径|
|2471 98228c11a|protocol/tun/inbound.go|M +7/−1|Start|改  ≈e4a8e1969|ARCH-02 同路径|
|2471 98228c11a|transport/device/device.go|M +2/−0|IsLocalAddress|改 916921c7f ≈a9ed5b201|同路径|
|2471 98228c11a|transport/device/stack.go|M +12/−1|newStackDevice,Start,IsLocalAddress|改 916921c7f ≈a9ed5b201|同路径|
|2471 98228c11a|transport/device/system.go|M +40/−34|startLocked,buildTunOptions,UpdateConfiguration,stopLocked,Close…|改 916921c7f ≈e4a8e1969|同路径|
|2471 98228c11a|transport/device/system_stack.go|M +8/−0|UpdateConfiguration,IsLocalAddress,PathMTU|改 916921c7f ≈e4a8e1969|同路径|
|2471 98228c11a|transport/device/tun.go|M +13/−4|OpenTun|同  ≈e4a8e1969|同路径|
|2472 35336d802|adapter/ikev2.go|D +0/−37||离  ≈a9ed5b201|未定位|
|2472 35336d802|adapter/openconnect.go|D +0/−101||离  ≈a9ed5b201|未定位|
|2472 35336d802|adapter/openvpn.go|D +0/−57||离  ≈a9ed5b201|未定位|
|2472 35336d802|adapter/vpn.go|A +154/−0|State,SetAddresses|改 744473e94 ≈a9ed5b201|同路径|
|2472 35336d802|cmd/sing-box/cmd_api_ikev2.go|D +0/−105|init,runAPIIKEv2Status,writeIKEv2StatusBlock|离  ≈a9ed5b201|未定位|
|2472 35336d802|cmd/sing-box/cmd_api_openconnect.go|D +0/−63|init,subscribeOpenConnectStatus,recvOpenConnectStatus,openConnectChallengeSummary|离  ≈a9ed5b201|未定位|
|2472 35336d802|cmd/sing-box/cmd_api_openconnect_auth.go|D +0/−297|init,runAPIOpenConnectAuth,openConnectAuthLoop,handleOpenConnectChallenge,watchOpenConnectChallenge…|离  ≈a9ed5b201|未定位|
|2472 35336d802|cmd/sing-box/cmd_api_openconnect_auth_browser.go|D +0/−290|deriveOpenConnectBrowserMode,submitOpenConnectBrowser,collectOpenConnectBrowserResult,resolve,parseOpenConnectCallbackTarget…|离  ≈a9ed5b201|未定位|
|2472 35336d802|cmd/sing-box/cmd_api_openconnect_cancel.go|D +0/−59|init,runAPIOpenConnectCancel|离  ≈a9ed5b201|未定位|
|2472 35336d802|cmd/sing-box/cmd_api_openconnect_openvpn.go|D +0/−331|resolveVPNEndpoint,newVPNStatusWatcher,run,current,newInteractiveInput…|离  ≈a9ed5b201|未定位|
|2472 35336d802|cmd/sing-box/cmd_api_openconnect_status.go|D +0/−93|init,runAPIOpenConnectStatus,writeOpenConnectStatusBlock|离  ≈a9ed5b201|未定位|
|2472 35336d802|cmd/sing-box/cmd_api_openvpn.go|D +0/−62|init,subscribeOpenVPNStatus,recvOpenVPNStatus,openVPNChallengeSummary|离  ≈a9ed5b201|未定位|
|2472 35336d802|cmd/sing-box/cmd_api_openvpn_auth.go|D +0/−355|init,runAPIOpenVPNAuth,openVPNAuthLoop,handleOpenVPNChallenge,watchOpenVPNChallenge…|离  ≈a9ed5b201|未定位|
|2472 35336d802|cmd/sing-box/cmd_api_openvpn_cancel.go|D +0/−61|init,runAPIOpenVPNCancel|离  ≈a9ed5b201|未定位|
|2472 35336d802|cmd/sing-box/cmd_api_openvpn_status.go|D +0/−99|init,runAPIOpenVPNStatus,writeOpenVPNStatusBlock|离  ≈a9ed5b201|未定位|
|2472 35336d802|cmd/sing-box/cmd_api_vpn.go|A +155/−0|init,newVPNCommand,run,recvVPNStatus|改 744473e94 ≈a9ed5b201|同路径|
|2472 35336d802|cmd/sing-box/cmd_api_vpn_auth.go|A +243/−0|run,current,watchChallenge,authenticate,handleChallenge…|改 744473e94 ≈a9ed5b201|同路径|
|2472 35336d802|cmd/sing-box/cmd_api_vpn_auth_browser.go|A +238/−0|collectBrowserResult,resolve,parseVPNCallbackTarget,runVPNCallbackListener,promptVPNBrowserCookies…|改 c6d0ea443 ≈a9ed5b201|同路径|
|2472 35336d802|cmd/sing-box/cmd_api_vpn_auth_input.go|A +186/−0|readInteractiveInput,readTerminalLine,read,promptText,promptConfirm…|同  ≈a9ed5b201|同路径|
|2472 35336d802|cmd/sing-box/cmd_api_vpn_status.go|A +85/−0|writeStatus,formatAuthDeadline|改 744473e94 ≈a9ed5b201|同路径|
|2472 35336d802|constant/proxy.go|M +5/−5|ProxyDisplayName|改 702e76541 ≈6969d8e2d|同路径|
|2472 35336d802|constant/vpn.go|A +19/−0|const|改 702e76541 ≈6969d8e2d|同路径|
|2472 35336d802|daemon/started_service.go|M +1/−365|NewSTUNTestResult,resolveEndpoint,subscribeEndpointStatus,GetTailscaleCertificate,SubscribeOpenConnectStatus…|改 5529ea58e ≈6969d8e2d|MEM-07 同路径|
|2472 35336d802|daemon/started_service.pb.go|M +1338/−856|GetChallenge,GetForm,isOpenConnectAuthChallenge_Challenge,Reset,String…|改 744473e94 ≈6969d8e2d|MEM-07 同路径|
|2472 35336d802|daemon/started_service_grpc.pb.go|M +110/−32|SubscribeOpenConnectStatus,SubmitOpenConnectAuthResponse,CancelOpenConnectAuthChallenge,SubmitOpenVPNChallengeResponse,CancelOpenVPNChallenge…|改 744473e94 ≈6969d8e2d|MEM-07 同路径|
|2472 35336d802|daemon/started_service_vpn.go|A +217/−0|SubscribeVPNStatus,subscribeVPNStatus,vpnEndpointStatusToProto,VPNBrowserStorageID,vpnAuthFormToProto…|改 744473e94 ≈a9ed5b201|MEM-07 同路径|
|2472 35336d802|daemon/started_service_vpn_legacy.go|A +142/−0|SubscribeOpenConnectStatus,legacyOpenConnectStatus,SubmitOpenConnectAuthResponse,CancelOpenConnectAuthChallenge,SubscribeOpenVPNStatus…|改 744473e94 ≈a9ed5b201|MEM-07 同路径|
|2472 35336d802|daemon/vpnclient/client.go|A +46/−0|New,Subscribe,Submit,Cancel|同  ≈a9ed5b201|MEM-07 同路径|
|2472 35336d802|daemon/vpnclient/legacy.go|A +235/−0|Subscribe,receive,Recv,Submit,Cancel…|同  ≈a9ed5b201|MEM-07 同路径|
|2472 35336d802|experimental/libbox/command_client.go|M +65/−117|api,connect,Disconnect,getClientForCall,GetStartedAt…|改 a4135950e ≈6969d8e2d|MEM-07 同路径|
|2472 35336d802|experimental/libbox/command_client_desktop.go|M +2/−3|subscribeStatus|同  ≈6969d8e2d|MEM-07 同路径|
|2472 35336d802|experimental/libbox/command_types_ikev2.go|D +0/−65|ikev2EndpointStatusFromGRPC|离  ≈6969d8e2d|MEM-07 experimental/libbox/command_server.go|
|2472 35336d802|experimental/libbox/command_types_openconnect.go|D +0/−213|openConnectFormResponseToProto,toProto,openConnectStatusUpdateFromGRPC,openConnectEndpointStatusFromGRPC|离  ≈6969d8e2d|MEM-07 experimental/libbox/command_server.go|
|2472 35336d802|experimental/libbox/command_types_openvpn.go|D +0/−102|openVPNStatusUpdateFromGRPC,openVPNEndpointStatusFromGRPC|离  ≈6969d8e2d|MEM-07 experimental/libbox/command_server.go|
|2472 35336d802|experimental/libbox/command_types_vpn.go|A +297/−0|callVPN,SubmitVPNFormResponse,SubmitVPNBrowserResponse,CancelVPNAuthChallenge,vpnEndpointStatusFromGRPC…|改 744473e94 ≈a9ed5b201|MEM-07 同路径|
|2472 35336d802|experimental/locale/locale.go|M +20/−0|VPNStateText,VPNFieldLabel|改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_ar.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_bg.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_bn.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_ca.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_cs.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_da.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_de.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_el.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_es.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_es_419.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_fa.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_fi.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_fr.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_fr_CA.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_gu.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_he.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_hi.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_hr.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_hu.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_id.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_it.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_ja.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_kk.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_kn.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_ko.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_lt.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_ml.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_mr.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_ms.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_nb.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_nl.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_or.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_pa.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_pl.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_pt_BR.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_pt_PT.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_ro.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_ru.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_sk.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_sl.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_sv.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_ta.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_te.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_th.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_tr.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_uk.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_ur.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_vi.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_zh_HK.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_zh_Hans.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|experimental/locale/locale_zh_Hant.go|M +3/−0||改 744473e94 ≈6969d8e2d|同路径|
|2472 35336d802|protocol/ikev2/status.go|M +12/−26|IKEv2Status,VPNStatus|同  ≈a9ed5b201|同路径|
|2472 35336d802|protocol/openconnect/client.go|M +3/−13|handleTunnelConfiguration|改 916921c7f ≈a9ed5b201|同路径|
|2472 35336d802|protocol/openconnect/status.go|M +33/−42|OpenConnectStatus,VPNStatus,StatusUpdated,CompleteAuthChallenge,authChallengeError|同  ≈a9ed5b201|同路径|
|2472 35336d802|protocol/openvpn/client.go|M +1/−1||改 916921c7f ≈6969d8e2d|同路径|
|2472 35336d802|protocol/openvpn/status.go|M +64/−38|OpenVPNStatus,VPNStatus,authForm,StatusUpdated,CompleteChallenge…|同  ≈a9ed5b201|同路径|
|2473 702e76541|constant/dns.go|M +1/−0||改 744473e94 ≈a9ed5b201|同路径|
|2473 702e76541|constant/proxy.go|M +6/−0|ProxyDisplayName|改 744473e94 ≈45cae7209|同路径|
|2473 702e76541|constant/vpn.go|M +1/−0||改 744473e94 ≈45cae7209|同路径|
|2473 702e76541|include/registry.go|M +2/−0|EndpointRegistry,DNSTransportRegistry|改 744473e94 ≈45cae7209|同路径|
|2473 702e76541|include/sstp.go|A +17/−0|registerSSTPEndpoints,registerSSTPDNSTransport|同  ≈a9ed5b201|同路径|
|2473 702e76541|include/sstp_stub.go|A +30/−0|registerSSTPEndpoints,registerSSTPDNSTransport|同  ≈a9ed5b201|同路径|
|2473 702e76541|option/sstp.go|A +67/−0|import|改 bc8634055 ≈a9ed5b201|同路径|
|2473 702e76541|protocol/sstp/client.go|A +304/−0|NewClientEndpoint,Start,configureTunnel,InterfaceUpdated,OnDemand…|改  ≈a9ed5b201|同路径|
|2473 702e76541|protocol/sstp/dns_transport.go|A +234/−0|RegisterDNSTransport,NewDNSTransport,Start,References,Reset…|同  ≈a9ed5b201|同路径|
|2473 702e76541|protocol/sstp/endpoint.go|A +295/−0|RegisterEndpoint,newEndpointBase,initializeDevice,startReading,PortAddresses…|改 916921c7f ≈a9ed5b201|同路径|
|2473 702e76541|protocol/sstp/server.go|A +167/−0|NewServerEndpoint,Start,inboundContext,outboundDialer,PreMatchFlow…|同  ≈a9ed5b201|同路径|
|2473 702e76541|protocol/sstp/status.go|A +36/−0|VPNStatus,StatusUpdated|同  ≈a9ed5b201|同路径|
|2473 702e76541|protocol/sstp/tls.go|A +65/−0|clientEAPTLS,serverClientCAs|同  ≈a9ed5b201|同路径|
|2475 71a36dc30|cmd/internal/app_store_connect/main.go|M +1/−55|main,submitAppStoreVersion,publishAppStore|同  ≈a9ed5b201|同路径|
|2477 1208f08ec|dns/transport/multiplexer.go|M +2/−5|completeContextDone|同 b7cc4b827 ≈a9ed5b201|FIX-04 同路径|
|2479 b70597736|common/httpclient/http2_config.go|M +1/−1|NewHTTP2Config,newHTTP2Config|同  ≈a9ed5b201|ARCH-06 同路径|
|2479 b70597736|common/httpclient/http2_transport.go|M +1/−1|newHTTP2Transport|改 ccff3057e ≈a7aa70b7c|ARCH-06 同路径|
|2479 b70597736|transport/http/client.go|M +15/−25|NewClient,DialContext,proxyStatusError,statusError|改 ccff3057e ≈a7aa70b7c|FIX-06 同路径|
|2479 b70597736|transport/http/client_h2.go|M +48/−53|initHTTP2,dialHTTP2,connectHTTP2,roundTripHTTP2,openHTTP2…|改 ccff3057e ≈a7aa70b7c|FIX-06 同路径|
|2479 b70597736|transport/http/extended_connect_legacy.go|M +0/−2||同  ≈a9ed5b201|FIX-06 同路径|
|2479 b70597736|transport/http/extended_connect_wrap_badlinkname.go|M +0/−2||同  ≈a9ed5b201|FIX-06 transport/http/client.go|
|2479 b70597736|transport/http/extended_connect_wrap_stub.go|D +0/−5||离  ≈a9ed5b201|FIX-06 transport/http/client.go|
|2479 b70597736|transport/http/tunnel_client.go|M +24/−40|openTunnel,openTunnelHTTP1,openTunnelHTTP2|改  ≈a9ed5b201|FIX-06 同路径|
|2479 b70597736|transport/http2client/client.go|M +113/−168|NewClient,NewDialFunc,NewTunnelClient,Acquire,Open…|改 ccff3057e ≈a7aa70b7c|同路径|
|2479 b70597736|transport/http2client/client_conn.go|A +204/−0|newClientConn,isClosed,waitSettings,state,openStream…|改 ccff3057e ≈a7aa70b7c|未定位|
|2479 b70597736|transport/http2client/client_conn_legacy.go|D +0/−37|newTunnelTransport,Reserve|离  ≈a9ed5b201|同路径|
|2479 b70597736|transport/http2client/client_conn_wrap.go|D +0/−33|newTunnelTransport,transportFromH1Transport,transportHTTP2NewClientConn|离  ≈a9ed5b201|同路径|
|2479 b70597736|transport/http2client/conn.go|M +199/−74|setup,WaitResponse,responseTimeout,Read,finishResponse…|改 69cd4bdcb ≈a9ed5b201|同路径|
|2479 b70597736|transport/http2client/headers.go|A +121/−0|Error,NewHeader,writeHeaders,receiveHeaders|同  ≈a9ed5b201|未定位|
|2479 b70597736|transport/http2client/read.go|A +251/−0|readLoop,receive,receiveData,applySetting,enqueue…|改 69cd4bdcb ≈a9ed5b201|未定位|
|2479 b70597736|transport/http2client/write.go|A +146/−0|queueControl,hasWritableStream,writeLoop,queueAck,finishWrite…|同  ≈a9ed5b201|未定位|
|2479 b70597736|transport/v2raygrpclite/client.go|M +16/−25|NewClient|改 0f829e32f ≈a7aa70b7c|同路径|
|2479 b70597736|transport/v2raygrpclite/conn.go|M +21/−75|newGunConn,read,Write,WriteBuffer,FrontHeadroom…|同  ≈a9ed5b201|同路径|
|2479 b70597736|transport/v2raygrpclite/server.go|M +4/−1|ServeHTTP|改 69cd4bdcb ≈a7aa70b7c|同路径|
|2479 b70597736|transport/v2rayhttp/client.go|M +75/−102|NewClient,DialContext,dialHTTP,dialHTTP2,MultiplexEnabled…|改 0f829e32f ≈a9ed5b201|同路径|
|2480 20d5ed2ca|common/httpclient/http3_transport.go|M +2/−0|roundTripHTTP3Race|改 ccff3057e ≈6d7278f68|ARCH-06 同路径|
|2481 e2e2a245b|experimental/deprecated/constants.go|M +10/−0||改 b5fa3376b ≈4a0bcf0bb|同路径|
|2481 e2e2a245b|option/http.go|M +8/−4||改 ccff3057e ≈4a0bcf0bb|同路径|
|2481 e2e2a245b|option/naive.go|M +12/−9||同  ≈a9ed5b201|同路径|
|2481 e2e2a245b|protocol/naive/outbound.go|M +27/−18|NewOutbound|同  ≈4a0bcf0bb|同路径|
|2482 ccff3057e|common/httpclient/apple_transport_darwin.go|M +3/−0|newAppleSessionConfig|同  ≈d84a67ca5|ARCH-06 同路径|
|2482 ccff3057e|common/httpclient/client.go|M +34/−20|NewTransport,newTransport|改 38cab3be5 ≈d84a67ca5|ARCH-06 同路径|
|2482 ccff3057e|common/httpclient/http2_transport.go|M +16/−15|newHTTP2Transport,isH2Fallback,markH2Fallback,RoundTrip|同  ≈d84a67ca5|ARCH-06 同路径|
|2482 ccff3057e|common/httpclient/http3_transport.go|M +12/−16|newHTTP3FallbackTransport,Close,h3Broken,clearH3Broken,markH3Broken|同  ≈d84a67ca5|ARCH-06 同路径|
|2482 ccff3057e|common/httpclient/http3_transport_stub.go|M +1/−1|newHTTP3FallbackTransport|同  ≈a9ed5b201|ARCH-06 同路径|
|2482 ccff3057e|common/httpclient/managed_transport.go|M +49/−30|Close,getEpoch,expired,rebuild,acquireEpoch…|同  ≈a9ed5b201|ARCH-06 同路径|
|2482 ccff3057e|option/http.go|M +29/−27|MarshalJSON,UnmarshalJSONContext,unmarshalHTTPVersionOptions,unmarshalVersionOptions,httpVersionsVariant…|同  ≈d84a67ca5|同路径|
|2482 ccff3057e|option/masque.go|M +3/−4|ResolvedVersion,UnmarshalJSONContext|改 a5e8a9d92 ≈d84a67ca5|ARCH-03/FIX-07 同路径|
|2482 ccff3057e|option/simple.go|M +3/−4|UnmarshalJSONContext|同  ≈a9ed5b201|同路径|
|2482 ccff3057e|protocol/http/outbound.go|M +10/−8|NewOutbound|同  ≈a9ed5b201|FIX-06 同路径|
|2482 ccff3057e|protocol/masque/client.go|M +9/−8|NewClientEndpoint|改 0f829e32f ≈d84a67ca5|ARCH-03/FIX-07 同路径|
|2482 ccff3057e|transport/http/client.go|M +16/−15|NewClient|改 0f829e32f ≈d84a67ca5|FIX-06 同路径|
|2482 ccff3057e|transport/http/client_h2.go|M +8/−7|initHTTP2|改  ≈d84a67ca5|FIX-06 同路径|
|2482 ccff3057e|transport/http/client_h3.go|M +64/−36|init,newHTTP3Client,acquire,dialConn,retire…|改 69cd4bdcb ≈d84a67ca5|FIX-06 同路径|
|2482 ccff3057e|transport/http2client/client.go|M +6/−5||改  ≈d84a67ca5|同路径|
