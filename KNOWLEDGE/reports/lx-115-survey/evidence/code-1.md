# CODE 文件事件 1

[提交目录](commits.md) · [主报告](../JiejieBox-LX-1.15全量修复与架构演进三方对照调查台账.md)

记录第一父差异。符号优先列变动函数或测试，其次列新增调用线索，至多五项。多父提交另查侧线合入点。仅保留任务文档主版本。

|序号/提交|LX 路径|动作/行数|符号/依赖|末态/后继/同补丁|JJB 对照|
|---|---|---|---|---|---|
|2 347c3a341|option/acme.go|M +5/−5||同 d83f565da ≈1cf53eb4b|同路径|
|2 347c3a341|option/hysteria.go|M +1/−1||同 d83f565da ≈1cf53eb4b|同路径|
|2 347c3a341|option/hysteria2.go|M +9/−9||同 d83f565da ≈1cf53eb4b|同路径|
|2 347c3a341|option/openvpn.go|M +20/−20||改 ffb08ea1b ≈1cf53eb4b|同路径|
|2 347c3a341|option/route.go|M +1/−1||改 d83f565da ≈1cf53eb4b|同路径|
|2 347c3a341|option/ssh.go|M +1/−1||同 d83f565da ≈1cf53eb4b|同路径|
|2 347c3a341|option/tailscale.go|M +1/−1||改 ffb08ea1b ≈1cf53eb4b|FIX-08 同路径|
|2 347c3a341|option/tls.go|M +48/−48|ReplaceInboundTLSOptions|改 da47aa948 ≈1cf53eb4b|同路径|
|2 347c3a341|option/types.go|M +17/−0|UnmarshalJSONContext,DescribeSchema|同 d83f565da ≈1cf53eb4b|同路径|
|2 347c3a341|option/wireguard.go|M +7/−7||改 ffb08ea1b ≈1cf53eb4b|ARCH-01/FIX-01 同路径|
|3 b7eb47b30|adapter/platform.go|M +17/−0|UsePlatformAutoRedirect,CreateAutoRedirect,Close,UpdateRouteAddressSet|改 4a8a55376 ≈071056b98|同路径|
|3 b7eb47b30|common/srs/binary.go|M +4/−4|readDefaultRule,writeDefaultRule|改 658c85328 ≈071056b98|同路径|
|3 b7eb47b30|common/srs/ip_cidr.go|M +41/−2|readPrefix,ReadPrefix,writePrefix,WritePrefix,WriteRouteAddressSet…|同 d83f565da ≈071056b98|同路径|
|3 b7eb47b30|daemon/instance.go|M +1/−1|newInstance|改 d83f565da ≈071056b98|MEM-07 同路径|
|3 b7eb47b30|experimental/boxdd/platform_linux.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 d83f565da ≈071056b98|同路径|
|3 b7eb47b30|experimental/boxdd/platform_windows.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 d83f565da ≈071056b98|同路径|
|3 b7eb47b30|experimental/libbox/config.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 d83f565da ≈071056b98|MEM-07 同路径|
|3 b7eb47b30|experimental/libbox/platform.go|M +14/−0|UsePlatformAutoRedirect,CreateAutoRedirect,JudgeFlow,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 4a8a55376 ≈071056b98|MEM-07 同路径|
|3 b7eb47b30|experimental/libbox/redirect.go|A +121/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 32479aa1b ≈071056b98|MEM-07 同路径|
|3 b7eb47b30|experimental/libbox/redirect_linux.go|A +153/−0|NewAutoRedirectService,Close,UpdateRouteAddressSet,JudgeFlow,NewConnectionEx…|改 acc4693f7 ≈071056b98|MEM-07 同路径|
|3 b7eb47b30|experimental/libbox/redirect_stub.go|A +9/−0|NewAutoRedirectService|改 d83f565da ≈071056b98|MEM-07 同路径|
|3 b7eb47b30|experimental/libbox/service.go|M +74/−0|Close,UsePlatformAutoRedirect,CreateAutoRedirect,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 4a8a55376 ≈071056b98|MEM-07 同路径|
|3 b7eb47b30|option/tun.go|M +1/−0||改 2a32d0a5d ≈071056b98|同路径|
|3 b7eb47b30|protocol/tun/inbound.go|M +128/−95|RegisterInbound,NewInbound,Start,routeAddressSetPrefixes,JudgeFlow…|改 2a32d0a5d ≈ea106ba86|ARCH-02 同路径|
|3 b7eb47b30|protocol/tun/redirect_platform_linux.go|A +96/−0|newPlatformAutoRedirect,Start,routeAddressSetFileDescriptor,UpdateRouteAddressSet,Close|改 d83f565da ≈071056b98|ARCH-02 同路径|
|3 b7eb47b30|protocol/tun/redirect_platform_other.go|A +12/−0|newPlatformAutoRedirect|同 d83f565da ≈071056b98|ARCH-02 同路径|
|4 20fd7be5c|protocol/anytls/client_metadata.go|D +0/−64|sessionClientOf,rewriteClientMetadata|离 d83f565da ≈0797627d7|未定位|
|4 20fd7be5c|protocol/anytls/inbound.go|M +11/−9|NewInbound|改 d83f565da ≈0797627d7|同路径|
|4 20fd7be5c|protocol/anytls/outbound.go|M +15/−38|NewOutbound,Start,createProxy,DialContext|改 469f672e1 ≈0797627d7|同路径|
|5 658c85328|common/ipset/set.go|A +149/−0|FromIPSet,FromRanges,Ranges4,Ranges6,Contains…|改 d83f565da ≈9018ba8aa|同路径|
|5 658c85328|common/srs/binary.go|M +86/−46|Read,Write,readRule,writeRule,readDefaultRule…|改 4ddc0dafe ≈9018ba8aa|同路径|
|5 658c85328|common/srs/ip_set.go|M +63/−38|readIPSet,readIPSetAddr,writeIPSet,writeIPSetAddr|同 d83f565da ≈9018ba8aa|同路径|
|5 658c85328|common/srs/mmap.go|A +403/−0|writeMatcher,writeAdGuardMatcher,writeIPSet,WriteMmap,size…|同 d83f565da ≈9018ba8aa|同路径|
|5 658c85328|common/srs/mmap_stub.go|A +13/−0|mmapFile|同 d83f565da ≈9018ba8aa|同路径|
|5 658c85328|common/srs/mmap_unix.go|A +20/−0|mmapFile|同 d83f565da ≈9018ba8aa|同路径|
|5 658c85328|option/rule_set.go|M +3/−4||改 1ad040e34 ≈9018ba8aa|同路径|
|5 658c85328|route/rule/rule_item_cidr.go|M +4/−3|NewIPCIDRItem,NewRawIPCIDRItem|改 4ddc0dafe ≈9018ba8aa|JJB-ARCH-03 同路径|
|5 658c85328|route/rule/rule_set.go|M +1/−1|extractIPSetFromRule|改 d83f565da ≈9018ba8aa|JJB-ARCH-03 同路径|
|5 658c85328|route/rule/rule_set_local.go|M +1/−2|reloadFile|改 d83f565da ≈9018ba8aa|JJB-ARCH-03 同路径|
|5 658c85328|route/rule/rule_set_mmap_ios.go|A +44/−0|mmapRuleSet,writeAndMmapRuleSet|改 d83f565da ≈9018ba8aa|JJB-ARCH-03 同路径|
|5 658c85328|route/rule/rule_set_mmap_stub.go|A +14/−0|mmapRuleSet|改 d83f565da ≈9018ba8aa|JJB-ARCH-03 同路径|
|5 658c85328|route/rule/rule_set_remote.go|M +1/−1|loadBytes|改 d83f565da ≈9018ba8aa|JJB-ARCH-03 同路径|
|6 9cc635bef|adapter/experimental.go|M +1/−0|Flush|同 d83f565da ≈d4906b8c5|同路径|
|6 9cc635bef|constant/timeout.go|M +14/−15||改 d83f565da ≈1831b0e29|同路径|
|6 9cc635bef|dns/transport/fakeip/store.go|M +1/−4|Create|改 aab7dd7f8 ≈ce3073cd4|FIX-04 同路径|
|6 9cc635bef|experimental/cachefile/cache.go|M +74/−57|New,Start,startCacheCleanup,start,resetDB|改 d83f565da ≈ce3073cd4|JJB-ARCH-07 同路径|
|6 9cc635bef|experimental/cachefile/dns_cache.go|M +44/−91|StoreDNS,LoadDNSCache,queueDNSCacheSave,flushPendingDNSCache,flushPendingDNSCacheWith…|改 d83f565da ≈d4906b8c5|JJB-ARCH-07 同路径|
|6 9cc635bef|experimental/cachefile/fakeip.go|M +99/−89|FakeIPMetadata,putFakeIPMetadata,queueFakeIP,putFakeIP,FakeIPLoad…|改 aab7dd7f8 ≈ce3073cd4|JJB-ARCH-07 同路径|
|6 9cc635bef|experimental/cachefile/pending.go|A +152/−0|newPendingWrites,enqueueLocked,loopFlush,Flush,writePending…|改 d83f565da ≈ce3073cd4|JJB-ARCH-07 同路径|
|6 9cc635bef|experimental/cachefile/rdrc.go|M +29/−67|RDRCTimeout,LoadRDRC,queueRDRC|改 d83f565da ≈ce3073cd4|JJB-ARCH-07 同路径|
|6 9cc635bef|option/experimental.go|M +16/−8|import|改 d83f565da ≈d4906b8c5|同路径|
|6 9cc635bef|service/oomkiller/service.go|M +1/−1|startTimer|改 2a32d0a5d ≈d4906b8c5|同路径|
|6 9cc635bef|service/oomkiller/timer.go|M +12/−3|newAdaptiveTimer,poll,belowTrigger,releaseMemory|改 2a32d0a5d ≈d4906b8c5|同路径|
|6 9cc635bef|service/oomkiller/timer_darwin.go|M +1/−4|releaseMemory|同 d83f565da ≈d4906b8c5|未定位|
|7 469f672e1|protocol/anytls/outbound.go|M +13/−1|RegisterOutbound,MultiplexEnabled,InterfaceUpdated,CloseIdleConnections|改 ffb08ea1b ≈cd7b85f4f|同路径|
|8 ffb08ea1b|adapter/endpoint.go|M +6/−0|OnDemand,SetKeepIdleConnections|改 d83f565da ≈8d035c948|同路径|
|8 ffb08ea1b|common/urltest/urltest.go|M +2/−0|URLTest|改 d83f565da ≈8d035c948|同路径|
|8 ffb08ea1b|option/openconnect.go|M +1/−0||同 d83f565da ≈8d035c948|同路径|
|8 ffb08ea1b|option/openvpn.go|M +1/−0||改 d83f565da ≈8d035c948|同路径|
|8 ffb08ea1b|option/tailscale.go|M +1/−0||改 298e7af3e ≈8d035c948|FIX-08 同路径|
|8 ffb08ea1b|option/wireguard.go|M +1/−0||改 d83f565da ≈8d035c948|ARCH-01/FIX-01 同路径|
|8 ffb08ea1b|protocol/anytls/outbound.go|M +5/−1|InterfaceUpdated,SetKeepIdleConnections|改 d83f565da ≈8d035c948|同路径|
|8 ffb08ea1b|protocol/openconnect/client.go|M +58/−4|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 3c5862c6b ≈8d035c948|同路径|
|8 ffb08ea1b|protocol/openvpn/client.go|M +58/−4|NewClientEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 3c5862c6b ≈8d035c948|同路径|
|8 ffb08ea1b|protocol/tailscale/endpoint.go|M +150/−0|NewEndpoint,postStart,watchState,InterfaceUpdated,OnDemand…|改 3c5862c6b ≈8d035c948|FIX-08 同路径|
|8 ffb08ea1b|protocol/tailscale/port.go|M +1/−0|WritePackets|改 3c5862c6b ≈8d035c948|FIX-08 同路径|
|8 ffb08ea1b|protocol/wireguard/endpoint.go|M +11/−0|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections|改 3c5862c6b ≈8d035c948|ARCH-01/FIX-01 同路径|
|8 ffb08ea1b|route/reference.go|M +62/−8|NewReferenceManager,Start,update,applyKeepIdle|改 487a540f5 ≈8d035c948|ARCH-05 同路径|
|8 ffb08ea1b|transport/wireguard/endpoint.go|M +65/−14|Start,DialContext,ListenPacket,SetIdle,resume…|离 3c5862c6b ≈ce4f96db8|ARCH-01/FIX-01 同路径|
|8 ffb08ea1b|transport/wireguard/port.go|M +2/−1|PortMTU|离 3ddbc0450 ≈8d035c948|ARCH-01/FIX-01 同路径|
|9 4a8a55376|adapter/platform.go|M +5/−5||改 d83f565da ≈e4ae5cc64|同路径|
|9 4a8a55376|common/dialer/default.go|M +2/−2|dialAttribution|改 2a32d0a5d ≈e4ae5cc64|同路径|
|9 4a8a55376|common/process/searcher_darwin_shared.go|M +33/−22|find,parseDarwinConnectionEntry|同 d83f565da ≈e4ae5cc64|同路径|
|9 4a8a55376|common/process/searcher_linux.go|M +2/−2|FindProcessInfo|改 251319d79 ≈e4ae5cc64|同路径|
|9 4a8a55376|common/process/searcher_windows.go|M +35/−4|Close,getServiceDLLPath|改 c1e42f1b0 ≈e4ae5cc64|同路径|
|9 4a8a55376|daemon/started_service.go|M +4/−2|buildConnectionProto|改 d83f565da ≈e4ae5cc64|MEM-07 同路径|
|9 4a8a55376|experimental/clashapi/connections.go|M +4/−4|MarshalJSON|同 d83f565da ≈e4ae5cc64|同路径|
|9 4a8a55376|experimental/libbox/connection_owner_darwin.go|M +5/−2|FindConnectionOwner|改 d83f565da ≈e4ae5cc64|MEM-07 同路径|
|9 4a8a55376|experimental/libbox/oom_report.go|M +4/−4|buildOOMConnection|改 d83f565da ≈e4ae5cc64|MEM-07 同路径|
|9 4a8a55376|experimental/libbox/platform.go|M +9/−0|SetProcessPaths,ProcessPaths|改 b52cbde10 ≈e4ae5cc64|MEM-07 同路径|
|9 4a8a55376|experimental/libbox/service.go|M +8/−4|FindConnectionOwner|改 b52cbde10 ≈e4ae5cc64|MEM-07 同路径|
|9 4a8a55376|route/process_cache.go|M +7/−6|searchProcessInfo|改 d83f565da ≈e4ae5cc64|JJB-ARCH-03 同路径|
|9 4a8a55376|route/rule/rule_item_package_name.go|M +2/−2|NewPackageNameItem|同 d83f565da ≈e4ae5cc64|JJB-ARCH-03 同路径|
|9 4a8a55376|route/rule/rule_item_package_name_regex.go|M +2/−2|NewPackageNameRegexItem|同 d83f565da ≈e4ae5cc64|JJB-ARCH-03 同路径|
|9 4a8a55376|route/rule/rule_item_process_name.go|M +5/−2|NewProcessItem|改 d83f565da ≈eff903cb0|JJB-ARCH-03 同路径|
|9 4a8a55376|route/rule/rule_item_process_path.go|M +3/−6|Match|改 d83f565da ≈eff903cb0|JJB-ARCH-03 同路径|
|9 4a8a55376|route/rule/rule_item_process_path_regex.go|M +3/−2|NewProcessPathRegexItem|同 d83f565da ≈e4ae5cc64|JJB-ARCH-03 同路径|
|9 4a8a55376|service/powerreport/record.go|M +1/−1||同 d83f565da ≈e4ae5cc64|同路径|
|9 4a8a55376|service/resolved/resolve1.go|M +6/−6|createMetadata,log,logRequest|改 d83f565da ≈d83f565da|同路径|
|10 251319d79|common/process/searcher_linux.go|M +20/−15|FindProcessInfo,resolveSocketByNetlink,findProcessPath,findProcessPaths,buildProcessPaths|改 d83f565da ≈c896a3dfa|同路径|
|11 487a540f5|route/reference.go|M +0/−5|update|改 d83f565da ≈9e81e3361|ARCH-05 同路径|
|12 2a32d0a5d|adapter/network.go|M +1/−0|ReleaseMemory|改 32479aa1b ≈ab0e167c1|同路径|
|12 2a32d0a5d|common/dialer/default.go|M +15/−12|NewDefault|改 d83f565da ≈ab0e167c1|同路径|
|12 2a32d0a5d|common/listener/listener_udp.go|M +1/−0|DialContext|改 d83f565da ≈1f18ded09|同路径|
|12 2a32d0a5d|common/listener/socket_buffer_bsd.go|A +20/−0|import,OnceValue,SysctlUint32,sbreserve|同 d83f565da ≈ab0e167c1|同路径|
|12 2a32d0a5d|common/listener/socket_buffer_other.go|A +11/−0|UDPSocketBufferSize|同 d83f565da ≈ab0e167c1|同路径|
|12 2a32d0a5d|constant/network.go|M +2/−0||同 d83f565da ≈ab0e167c1|同路径|
|12 2a32d0a5d|experimental/deprecated/constants.go|M +10/−0||改 d83f565da ≈ab0e167c1|同路径|
|12 2a32d0a5d|experimental/libbox/setup.go|M +1/−1|ReloadSetupOptions|改 d83f565da ≈ab0e167c1|MEM-07 同路径|
|12 2a32d0a5d|option/tun.go|M +3/−1||改 d83f565da ≈ab0e167c1|同路径|
|12 2a32d0a5d|protocol/tun/inbound.go|M +27/−3|NewInbound,Start|改 298e7af3e ≈ab0e167c1|ARCH-02 同路径|
|12 2a32d0a5d|route/conn.go|M +123/−27|Start,CloseAll,NewConnection,NewPacketConnection,packetConnectionCopy…|改 d83f565da ≈6d4100a29|MEM-05 同路径|
|12 2a32d0a5d|route/network.go|M +10/−0|FlushSystemDNSCache,ReleaseMemory|改 32479aa1b ≈ab0e167c1|JJB-ARCH-03 同路径|
|12 2a32d0a5d|route/route.go|M +2/−3|routePacketConnection|改 bb2f9f454|JJB-ARCH-03 同路径|
|12 2a32d0a5d|route/splice.go|A +315/−0|unwrapSpliceTarget,spliceClose,spliceConnection,unwrapSpliceSource,takeCached…|改 d83f565da ≈d83f565da|JJB-ARCH-03 同路径|
|12 2a32d0a5d|service/oomkiller/promote.go|M +3/−3|PromoteDraft,draftNotable,promoteDirectory|同 d83f565da ≈ab0e167c1|同路径|
|12 2a32d0a5d|service/oomkiller/recorder.go|M +1/−1|WriteReport|改 d83f565da ≈ab0e167c1|同路径|
|12 2a32d0a5d|service/oomkiller/service.go|M +13/−3|NewService,MemoryPressure,startTimer|改 3c5862c6b ≈ab0e167c1|同路径|
|12 2a32d0a5d|service/oomkiller/timer.go|M +101/−13|buildTimerConfig,newAdaptiveTimer,poll,releaseIdleMemory,hasMeaningfulDrop…|改 d83f565da ≈ab0e167c1|同路径|
|13 3c5862c6b|include/openconnect_stub.go|M +0/−3||同 d83f565da ≈ea1d4fbac|同路径|
|13 3c5862c6b|include/openvpn_stub.go|M +0/−6||同 d83f565da ≈ea1d4fbac|同路径|
|13 3c5862c6b|protocol/openconnect/client.go|M +12/−10|NewEndpoint,Start|改 3ddbc0450 ≈ea1d4fbac|同路径|
|13 3c5862c6b|protocol/openvpn/client.go|M +12/−10|NewClientEndpoint,Start|改 3ddbc0450 ≈ea1d4fbac|同路径|
|13 3c5862c6b|protocol/openvpn/server.go|M +12/−9|NewServerEndpoint,validateServerTopology,Start|改 3ddbc0450 ≈ea1d4fbac|同路径|
|13 3c5862c6b|protocol/tailscale/certificate.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/certificate_provider.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/dns_transport.go|M +1/−1||改 b52cbde10 ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/endpoint.go|M +32/−139|NewEndpoint,Start,postStart,DialContext,listenPacketWithAddress…|改 298e7af3e ≈383b046cb|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/hostinfo_tvos.go|M +1/−1||离 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/ping.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/port.go|M +1/−1||改 298e7af3e ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/status.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/taildrop.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/taildrop_send.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tailssh/recording.go|M +1/−1||离 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tailssh/server.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tailssh/server_helper_unix.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tailssh/server_helper_windows.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tailssh/session.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tailssh/session_android.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tailssh/session_ios.go|M +1/−1||同 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tailssh/session_platform.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tailssh/session_unix.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tailssh/session_windows.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tailssh/switch_user_linux.go|M +1/−1||同 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tailssh/switch_user_other.go|M +1/−1||同 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tailssh/user.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tailssh/user_android.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tailssh/user_unix.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tailssh/user_windows.go|M +1/−1||改 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tun_device_unix.go|M +1/−1||离 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/tailscale/tun_device_windows.go|M +1/−1||离 d83f565da ≈ea1d4fbac|FIX-08 同路径|
|13 3c5862c6b|protocol/wireguard/endpoint.go|M +5/−1|NewEndpoint,Start|改 298e7af3e ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|13 3c5862c6b|service/derp/service.go|M +1/−1||改 298e7af3e ≈ea1d4fbac|同路径|
|13 3c5862c6b|service/oomkiller/service.go|M +8/−0|NewService,MemoryPressure|改 d83f565da ≈ea1d4fbac|同路径|
|13 3c5862c6b|transport/openconnect/device.go|M +31/−17|NewDevice,newStack|离 3ddbc0450 ≈383b046cb|未定位|
|13 3c5862c6b|transport/openconnect/device_stack.go|M +44/−269|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 3ddbc0450 ≈ea1d4fbac|未定位|
|13 3c5862c6b|transport/openconnect/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 d83f565da ≈ea1d4fbac|未定位|
|13 3c5862c6b|transport/openconnect/device_system_stack.go|M +1/−7|newSystemStackDevice|离 3ddbc0450 ≈383b046cb|未定位|
|13 3c5862c6b|transport/openvpn/device.go|M +31/−17|NewDevice,newStack|离 3ddbc0450 ≈383b046cb|未定位|
|13 3c5862c6b|transport/openvpn/device_stack.go|M +41/−266|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 3ddbc0450 ≈ea1d4fbac|未定位|
|13 3c5862c6b|transport/openvpn/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 d83f565da ≈ea1d4fbac|未定位|
|13 3c5862c6b|transport/openvpn/device_system_stack.go|M +1/−7|newSystemStackDevice|离 3ddbc0450 ≈383b046cb|未定位|
|13 3c5862c6b|transport/wireguard/device.go|M +26/−5|NewDevice,newStack,deviceAddresses|离 0b63da9a5 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|13 3c5862c6b|transport/wireguard/device_stack.go|M +58/−239|DialContext,bindAddress,SetDevice,File,Read…|离 0b63da9a5 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|13 3c5862c6b|transport/wireguard/device_stack_gonet.go|D +0/−79|DialTCPWithBind|离 d83f565da ≈f312124af|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|13 3c5862c6b|transport/wireguard/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 d83f565da ≈ea1d4fbac|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|13 3c5862c6b|transport/wireguard/device_system.go|M +1/−16|newSystemDevice|离 0b63da9a5 ≈383b046cb|ARCH-01/FIX-01 同路径|
|13 3c5862c6b|transport/wireguard/device_system_stack.go|M +68/−192|newSystemStackDevice,Write,Close,writeStack,isLocalDestination…|离 0b63da9a5 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|13 3c5862c6b|transport/wireguard/endpoint.go|M +17/−11|NewEndpoint,Initialize,Close|离 fa991c0a6 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|14 298e7af3e|adapter/router.go|M +4/−8|JudgeFlow|改 1a55e9ed2 ≈3adaf962a|同路径|
|14 298e7af3e|cmd/sing-box/cmd_generate_tailcat.go|A +42/−0|init,generateTailcatKey|同 d83f565da ≈0dc59c075|同路径|
|14 298e7af3e|constant/proxy.go|M +3/−0|ProxyDisplayName|改 3ddbc0450 ≈0dc59c075|同路径|
|14 298e7af3e|include/registry.go|M +2/−0|InboundRegistry,OutboundRegistry|改 3ddbc0450 ≈0dc59c075|同路径|
|14 298e7af3e|include/tailscale.go|M +10/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 d83f565da ≈0dc59c075|FIX-08 同路径|
|14 298e7af3e|include/tailscale_stub.go|M +14/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 d83f565da ≈0dc59c075|FIX-08 同路径|
|14 298e7af3e|option/tailcat.go|A +74/−0|MarshalJSON,UnmarshalJSON,DescribeSchema|改 d83f565da ≈0dc59c075|同路径|
|14 298e7af3e|option/tailscale.go|M +2/−0||改 d83f565da ≈0dc59c075|FIX-08 同路径|
|14 298e7af3e|protocol/openconnect/endpoint.go|M +1/−1|judgeOpenConnectFlow|改 1a55e9ed2 ≈3adaf962a|同路径|
|14 298e7af3e|protocol/openvpn/endpoint.go|M +1/−1|judgeOpenVPNFlow|改 1a55e9ed2 ≈4b95aeefe|同路径|
|14 298e7af3e|protocol/tailscale/endpoint.go|M +6/−113|Start,start,listenPacket|改 fa991c0a6|FIX-08 同路径|
|14 298e7af3e|protocol/tailscale/port.go|M +1/−1|JudgeFlow|改 3ddbc0450 ≈3adaf962a|FIX-08 同路径|
|14 298e7af3e|protocol/tailscale/system_binding.go|A +122/−0|newSystemBinding,hooks|离 d83f565da ≈d83f565da|FIX-08 同路径|
|14 298e7af3e|protocol/tailscale/tailcat_derp.go|A +171/−0|newTailcatDERP,start,resolve,fetchMap,staleOr…|改 ed6c781b2 ≈0dc59c075|FIX-08 同路径|
|14 298e7af3e|protocol/tailscale/tailcat_disco.go|A +101/−0|isTailcatMeowPacket,isTailcatMeowedPacket,encodeTailcatMeowPing,encodeTailcatMeowed,parseTailcatMeowPing…|离 d83f565da ≈0dc59c075|FIX-08 同路径|
|14 298e7af3e|protocol/tailscale/tailcat_inbound.go|A +247/−0|RegisterTailcatInbound,NewTailcatInbound,PublicKey,UserPublicKeys,References…|改 d83f565da ≈d83f565da|FIX-08 同路径|
|14 298e7af3e|protocol/tailscale/tailcat_key.go|A +74/−0|NewTailcatPrivateKey,TailcatPublicKey,TailcatDiscoPrivateKey,DecodeTailcatKey,EncodeTailcatKey…|改 d83f565da ≈0dc59c075|FIX-08 同路径|
|14 298e7af3e|protocol/tailscale/tailcat_node.go|A +632/−0|newTailcatNode,buildFilter,start,close,selfNode…|改 d83f565da ≈d83f565da|FIX-08 同路径|
|14 298e7af3e|protocol/tailscale/tailcat_outbound.go|A +437/−0|RegisterTailcatOutbound,NewTailcatOutbound,Start,closeNodeLocked,acquire…|改 d83f565da ≈d83f565da|FIX-08 同路径|
|14 298e7af3e|protocol/tun/inbound.go|M +1/−1|JudgeFlow|改 7350365e7 ≈c07264ab1|ARCH-02 同路径|
|14 298e7af3e|protocol/wireguard/endpoint.go|M +1/−1|JudgeFlow|改 bb2f9f454 ≈3adaf962a|ARCH-01/FIX-01 同路径|
|14 298e7af3e|service/derp/service.go|M +40/−0|NewService,Start|改 d83f565da ≈0dc59c075|同路径|
|16 c1e42f1b0|common/process/searcher_windows.go|M +1/−1|Close|改 d83f565da ≈0b0b9e884|同路径|
|17 1ad040e34|option/rule.go|M +2/−2||改 4ddc0dafe ≈66019b502|同路径|
|17 1ad040e34|option/rule_dns.go|M +2/−2||改 4ddc0dafe ≈66019b502|同路径|
|17 1ad040e34|option/rule_set.go|M +2/−2||改 4ddc0dafe ≈66019b502|同路径|
|17 1ad040e34|schema/generator.go|M +33/−14|Describe,FlattenStruct,taggedFieldNode|改 4ddc0dafe ≈66019b502|同路径|
|17 1ad040e34|schema/schema.go|M +33/−0|DurationNode,IPAddressNode,IPPrefixNode,IPAddressOrPrefixNode|同 d83f565da ≈66019b502|同路径|
|18 7af591859|common/sniff/dns.go|M +65/−19|StreamDomainNameQuery,DomainNameQuery,verifyDNSQueryHeader|同 d83f565da ≈55167590a|同路径|
|19 7350365e7|protocol/tun/inbound.go|M +3/−0|routeAddressSetPrefixes|改 32479aa1b ≈18faa1fe5|ARCH-02 同路径|
|20 c14e9c15f|common/badhttp/badhttp.go|A +36/−0|ReadRequest,URLSetPath,ParseBasicAuth,SourceAddress,ForwardedSource|改 d83f565da ≈736f6d227|同路径|
|20 c14e9c15f|common/httpclient/http3_transport.go|M +20/−15|newHTTP3RoundTripper,markH3Broken,NewQUICConfig|改 d83f565da ≈736f6d227|ARCH-06 同路径|
|20 c14e9c15f|common/sniff/http.go|M +2/−2|ReadRequest,NewReader|改 d83f565da ≈736f6d227|同路径|
|20 c14e9c15f|dns/transport/https.go|M +2/−2|NewHTTPS|改 d83f565da ≈736f6d227|FIX-04 同路径|
|20 c14e9c15f|dns/transport/quic/http3.go|M +2/−2|NewHTTP3|改 d83f565da ≈736f6d227|FIX-04 同路径|
|20 c14e9c15f|include/quic.go|M +1/−0||改 3ddbc0450 ≈736f6d227|同路径|
|20 c14e9c15f|option/http.go|M +54/−17|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext,unmarshalHTTPClientVersionOptions,unmarshalHTTPVersionOptions…|改 d83f565da ≈736f6d227|同路径|
|20 c14e9c15f|option/simple.go|M +85/−3|Versions,MarshalJSON,UnmarshalJSONContext,DescribeSchema|改 d83f565da ≈736f6d227|同路径|
|20 c14e9c15f|protocol/http/inbound.go|M +80/−19|NewInbound,Start,startHTTP3,NewConnection|改 3ddbc0450 ≈868bd4428|FIX-06 同路径|
|20 c14e9c15f|protocol/http/outbound.go|M +99/−16|RegisterOutbound,NewOutbound,MultiplexEnabled,InterfaceUpdated,Start|改 3ddbc0450 ≈f30cfe8db|FIX-06 同路径|
|20 c14e9c15f|protocol/http/quic/inbound_init.go|A +111/−0|init,SendDatagram,Close|离 3ddbc0450 ≈736f6d227|FIX-06 transport/http/forward.go|
|20 c14e9c15f|protocol/hysteria2/realm.go|M +2/−2|NewRealmService|改 d83f565da ≈736f6d227|同路径|
|20 c14e9c15f|protocol/mixed/inbound.go|M +31/−19|NewInbound,Start,newConnection|改 d83f565da ≈868bd4428|同路径|
|20 c14e9c15f|protocol/naive/inbound.go|M +3/−3|ServeHTTP|改 d83f565da ≈736f6d227|同路径|
|20 c14e9c15f|service/ssmapi/api.go|M +2/−2|Route|同 d83f565da ≈736f6d227|同路径|
|20 c14e9c15f|transport/http/capsule.go|A +402/−0|readVarint,decodeVarint,varintLen,putVarint,readDatagramCapsule…|改 3ddbc0450 ≈736f6d227|FIX-06 同路径|
|20 c14e9c15f|transport/http/client.go|A +403/−0|NewClient,ResolveVersion,MultiplexEnabled,http3Available,markHTTP3Broken…|改 3ddbc0450 ≈736f6d227|FIX-06 同路径|
|20 c14e9c15f|transport/http/client_h2.go|A +127/−0|acquireHTTP2,connectHTTP2,roundTripHTTP2,connectAndClose|改 3ddbc0450 ≈736f6d227|FIX-06 同路径|
|20 c14e9c15f|transport/http/client_h3.go|A +331/−0|init,newHTTP3Client,acquire,openStream,DialContext…|改 3ddbc0450 ≈736f6d227|FIX-06 同路径|
|20 c14e9c15f|transport/http/connect_udp.go|A +178/−0|parseConnectUDPTarget,connectUDPURL,requestIsConnectUDP,serveConnectUDP,connectUDPHTTP1…|改 3ddbc0450 ≈736f6d227|FIX-06 同路径|
|20 c14e9c15f|transport/http/extended_connect.go|A +14/−0|init|离 080ffba79 ≈736f6d227|FIX-06 transport/http/client.go|
|20 c14e9c15f|transport/http/forward.go|A +250/−0|closed,readResponse,closeErr,openUpstream,serveForward…|改 3ddbc0450 ≈736f6d227|FIX-06 同路径|
|20 c14e9c15f|transport/http/header.go|A +82/−0|〔略〕|同 d83f565da ≈736f6d227|FIX-06 同路径|
|20 c14e9c15f|transport/http/reader.go|A +65/−0|NewReader,setLimit,cachedConn,Read|同 d83f565da ≈736f6d227|FIX-06 同路径|
|20 c14e9c15f|transport/http/server.go|A +124/−0|NewServer,ServeConnection,HTTP3Handler,finishConnection|改 3ddbc0450 ≈736f6d227|FIX-06 同路径|
|20 c14e9c15f|transport/http/server_conn.go|A +173/−0|serve,serveRequest,serveConnect,reject,rejectAndClose…|改 3ddbc0450 ≈736f6d227|FIX-06 同路径|
|20 c14e9c15f|transport/http/server_h2.go|A +277/−0|isHTTP2Preface,ConnectionState,serveHTTP2,ServeHTTP,serveConnect…|改 3ddbc0450 ≈736f6d227|FIX-06 同路径|
|20 c14e9c15f|transport/http/stream_conn.go|A +108/−0|Read,Write,wrapError,CloseWrite,Close…|离 d83f565da ≈736f6d227|FIX-06 同路径|
|20 c14e9c15f|transport/v2raygrpclite/server.go|M +2/−2|ServeHTTP|改 d83f565da ≈736f6d227|同路径|
|20 c14e9c15f|transport/v2rayhttp/client.go|M +2/−2|NewClient|改 d83f565da ≈736f6d227|同路径|
|20 c14e9c15f|transport/v2rayhttp/server.go|M +2/−2|ServeHTTP|改 d83f565da ≈736f6d227|同路径|
|20 c14e9c15f|transport/v2rayhttpupgrade/client.go|M +2/−2|NewClient|改 d83f565da ≈736f6d227|同路径|
|20 c14e9c15f|transport/v2rayhttpupgrade/server.go|M +2/−2|ServeHTTP|同 d83f565da ≈736f6d227|同路径|
|20 c14e9c15f|transport/v2raywebsocket/client.go|M +2/−2|NewClient|改 d83f565da ≈736f6d227|同路径|
|20 c14e9c15f|transport/v2raywebsocket/server.go|M +2/−2|ServeHTTP|同 d83f565da ≈736f6d227|同路径|
|21 aab7dd7f8|adapter/fakeip.go|M +0/−1||改 d83f565da ≈6af55741a|同路径|
|21 aab7dd7f8|dns/transport/fakeip/memory.go|M +0/−3|FakeIPSaveMetadata,FakeIPSaveMetadataAsync|改 d83f565da ≈6af55741a|FIX-04 同路径|
|21 aab7dd7f8|dns/transport/fakeip/store.go|M +42/−24|broadcastAddress,nextAddress,Create|改 d83f565da ≈6af55741a|FIX-04 同路径|
|21 aab7dd7f8|experimental/cachefile/fakeip.go|M +12/−18|FakeIPMetadata,FakeIPSaveMetadataAsync,FakeIPStoreAsync,queueFakeIP,putFakeIP…|改 d83f565da ≈6af55741a|JJB-ARCH-07 同路径|
|22 3ddbc0450|constant/proxy.go|M +6/−0|ProxyDisplayName|改 d83f565da ≈93ac25d89|同路径|
|22 3ddbc0450|include/quic.go|M +0/−1||同 d83f565da ≈93ac25d89|同路径|
|22 3ddbc0450|include/registry.go|M +2/−0|EndpointRegistry|改 d83f565da ≈93ac25d89|同路径|
|22 3ddbc0450|option/masque.go|A +121/−0|ResolvedVersion,MarshalJSON,UnmarshalJSONContext,DescribeSchema,Versions|改 d83f565da ≈93ac25d89|ARCH-03/FIX-07 同路径|
|22 3ddbc0450|protocol/http/inbound.go|M +3/−23|NewInbound,Start|改 d83f565da ≈93ac25d89|FIX-06 同路径|
|22 3ddbc0450|protocol/http/outbound.go|M +2/−48|NewOutbound|改 d83f565da ≈3dde0fd05|FIX-06 同路径|
|22 3ddbc0450|protocol/http/quic/inbound_init.go|D +0/−111|init,SendDatagram,Close|离 7880f4cc8 ≈93ac25d89|FIX-06 transport/http/forward.go|
|22 3ddbc0450|protocol/masque/client.go|A +374/−0|NewClientEndpoint,Start,UpdateConfiguration,WriteInboundBuffers,InterfaceUpdated…|改 fa991c0a6 ≈3dde0fd05|ARCH-03/FIX-07 同路径|
|22 3ddbc0450|protocol/masque/endpoint.go|A +122/−0|RegisterEndpoint,newDeviceOptions,newConnection,newPacketConnection,newDNSPacket…|改 0b63da9a5 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|22 3ddbc0450|protocol/masque/server.go|A +325/−0|NewServerEndpoint,resolve,Start,NewConnection,WriteInboundBuffers…|改 0b63da9a5 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|22 3ddbc0450|protocol/openconnect/client.go|M +14/−11|NewEndpoint,handleTunnelConfiguration,Start|改 fa991c0a6 ≈93ac25d89|同路径|
|22 3ddbc0450|protocol/openvpn/client.go|M +18/−11|NewClientEndpoint,handleTunnelConfiguration,Start|改 fa991c0a6 ≈93ac25d89|同路径|
|22 3ddbc0450|protocol/openvpn/server.go|M +14/−12|NewServerEndpoint,Start,writeRouteMisses|改 0b63da9a5 ≈93ac25d89|同路径|
|22 3ddbc0450|protocol/tailscale/port.go|M +1/−1|WritePackets|改 bb2f9f454 ≈93ac25d89|FIX-08 同路径|
|22 3ddbc0450|transport/device/device.go|A +194/−0|New,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|改 0b63da9a5 ≈93ac25d89|同路径|
|22 3ddbc0450|transport/device/stack.go|A +148/−0|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|改 0b63da9a5 ≈93ac25d89|同路径|
|22 3ddbc0450|transport/device/system.go|A +375/−0|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|改 0b63da9a5 ≈17aa3ddf6|同路径|
|22 3ddbc0450|transport/device/system_stack.go|A +116/−0|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|改 0b63da9a5 ≈93ac25d89|同路径|
|22 3ddbc0450|transport/http/capsule.go|M +39/−26|readVarint,ReadVarint,decodeVarint,DecodeVarint,varintLen…|改 0b63da9a5 ≈93ac25d89|FIX-06 同路径|
|22 3ddbc0450|transport/http/client.go|M +92/−72|NewClientWithTLS,NewClient,ResetConnections,connect,buildRequestHeader…|改 080ffba79 ≈3dde0fd05|FIX-06 同路径|
|22 3ddbc0450|transport/http/client_h2.go|M +1/−10|connectHTTP2,roundTripHTTP2|改 080ffba79 ≈93ac25d89|FIX-06 同路径|
|22 3ddbc0450|transport/http/client_h3.go|M +13/−19|newHTTP3Client,openStream,DialContext,ListenPacket,OpenTunnel…|改 d83f565da ≈93ac25d89|FIX-06 同路径|
|22 3ddbc0450|transport/http/connect_udp.go|M +3/−78|parseConnectUDPTarget,connectUDPURL,serveConnectUDP,connectUDPHTTP1,connectUDPHTTP2…|改 d83f565da ≈93ac25d89|FIX-06 同路径|
|22 3ddbc0450|transport/http/forward.go|M +2/−2|serveForward|改 d83f565da ≈93ac25d89|FIX-06 同路径|
|22 3ddbc0450|transport/http/server.go|M +33/−3|NewServer,ServeConnection,HTTP3Handler,ConfigureTLS,ListenHTTP3|改 d83f565da ≈93ac25d89|FIX-06 同路径|
|22 3ddbc0450|transport/http/server_conn.go|M +28/−21|serveRequest,serveConnect,reject,rejectAndClose,writeReject|改 d83f565da ≈93ac25d89|FIX-06 同路径|
|22 3ddbc0450|transport/http/server_h2.go|M +28/−17|ServeHTTP|改 ed6c781b2 ≈93ac25d89|FIX-06 同路径|
|22 3ddbc0450|transport/http/server_h3.go|A +109/−0|init,SendDatagram,Close|改 d83f565da ≈93ac25d89|FIX-06 同路径|
|22 3ddbc0450|transport/http/tunnel_client.go|A +170/−0|OpenTunnel,openTunnel,openTunnelHTTP1AndClose,openTunnelHTTP1,openTunnelHTTP2…|改 080ffba79 ≈93ac25d89|FIX-06 同路径|
|22 3ddbc0450|transport/http/tunnel_server.go|A +160/−0|authenticate,upgradeTunnelHandler,Request,Source,Accept…|改 d83f565da ≈93ac25d89|FIX-06 同路径|
|22 3ddbc0450|transport/masque/capsule.go|A +166/−0|Contains,parseAddresses,parseVersion,parseRoutes,appendAddress…|改 d83f565da ≈93ac25d89|ARCH-03/FIX-07 同路径|
|22 3ddbc0450|transport/masque/client.go|A +478/−0|NewClient,Start,Close,notifyStateLocked,loop…|改 0b63da9a5 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|22 3ddbc0450|transport/masque/icmp.go|A +59/−0|packetAddresses,isControlProtocol,decrementHopLimit,buildICMPError|同 d83f565da ≈93ac25d89|ARCH-03/FIX-07 同路径|
|22 3ddbc0450|transport/masque/pool.go|A +63/−0|newAddressPool,usable,allocate,release|改 d83f565da ≈93ac25d89|ARCH-03/FIX-07 同路径|
|22 3ddbc0450|transport/masque/server.go|A +432/−0|NewServer,NewTunnelRequest,releaseSession,lookup,Contains…|改 0b63da9a5 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|22 3ddbc0450|transport/masque/session.go|A +249/−0|newSession,run,loopDatagram,loopSend,loopCapsule…|改 0b63da9a5 ≈17aa3ddf6|ARCH-03/FIX-07 同路径|
|22 3ddbc0450|transport/masque/template.go|A +237/−0|ParseTemplate,Expand,Match,parseTarget|同 d83f565da ≈93ac25d89|ARCH-03/FIX-07 同路径|
|22 3ddbc0450|transport/openconnect/configuration.go|A +42/−0|import,const|改 0b63da9a5 ≈93ac25d89|同路径|
|22 3ddbc0450|transport/openconnect/device.go|D +0/−220|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离 d83f565da ≈93ac25d89|未定位|
|22 3ddbc0450|transport/openconnect/device_stack.go|D +0/−147|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离 d83f565da ≈93ac25d89|未定位|
|22 3ddbc0450|transport/openconnect/device_system.go|D +0/−356|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 d83f565da ≈17aa3ddf6|未定位|
|22 3ddbc0450|transport/openconnect/device_system_stack.go|D +0/−116|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 d83f565da ≈93ac25d89|未定位|
|22 3ddbc0450|transport/openvpn/configuration.go|A +37/−0|const|改 0b63da9a5 ≈93ac25d89|同路径|
|22 3ddbc0450|transport/openvpn/device.go|D +0/−228|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离 d83f565da ≈93ac25d89|未定位|
|22 3ddbc0450|transport/openvpn/device_stack.go|D +0/−156|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离 d83f565da ≈93ac25d89|未定位|
|22 3ddbc0450|transport/openvpn/device_system.go|D +0/−377|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 d83f565da ≈17aa3ddf6|未定位|
|22 3ddbc0450|transport/openvpn/device_system_stack.go|D +0/−117|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 d83f565da ≈93ac25d89|未定位|
|22 3ddbc0450|transport/wireguard/port.go|M +1/−1|WritePackets|离 bb2f9f454 ≈93ac25d89|ARCH-01/FIX-01 同路径|
|23 da47aa948|common/httpclient/apple_transport_darwin.go|M +73/−40|verifyApplePinnedPublicKeySHA256,splitApplePinnedHashes,box_apple_http_verify_public_key_sha256,verifyApplePinnedCertificate,box_apple_http_verify_pinned_certificate…|改 d83f565da ≈d1979042c|ARCH-06 同路径|
|23 da47aa948|common/httpclient/apple_transport_darwin.h|M +7/−3||同 d83f565da ≈d1979042c|ARCH-06 同路径|
|23 da47aa948|common/tls/apple_client_platform.go|M +2/−2|ClientHandshake|同 d83f565da ≈d1979042c|LXPORT-04 同路径|
|23 da47aa948|common/tls/std_client.go|M +20/−14|newSTDClient,verifyConnection,VerifyPublicKeySHA256,VerifyPinnedCertificate|改 d83f565da ≈5935461bf|LXPORT-04 同路径|
|23 da47aa948|common/tls/std_server.go|M +8/−3|NewSTDServer|改 d83f565da ≈5935461bf|LXPORT-04 同路径|
|23 da47aa948|common/tls/system_client.go|M +2/−2|ValidateSystemTLSOptions|改 d83f565da ≈d1979042c|LXPORT-04 同路径|
|23 da47aa948|common/tls/system_client_engine.go|M +4/−1|clone,newSystemTLSConfig|改 d83f565da ≈d1979042c|LXPORT-04 同路径|
|23 da47aa948|common/tls/utls_client.go|M +3/−3|newUTLSClient|改 d83f565da ≈d1979042c|LXPORT-04 同路径|
|23 da47aa948|common/tls/windows_client.go|M +2/−2|ClientHandshake|改 d83f565da ≈d1979042c|LXPORT-04 同路径|
|23 da47aa948|option/tls.go|M +2/−0||改 d83f565da ≈d1979042c|同路径|
|24 080ffba79|transport/http/client.go|M +1/−0|New|改 d83f565da ≈fdbdb5cad|FIX-06 同路径|
|24 080ffba79|transport/http/client_h2.go|M +5/−10|acquireHTTP2,roundTripHTTP2|改 d83f565da ≈fdbdb5cad|FIX-06 同路径|
|24 080ffba79|transport/http/client_h2_legacy.go|A +34/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip|离 d83f565da ≈fdbdb5cad|FIX-06 同路径|
|24 080ffba79|transport/http/client_h2_wrap.go|A +47/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip,http2RoundTrip…|离 d83f565da ≈fdbdb5cad|FIX-06 同路径|
|24 080ffba79|transport/http/extended_connect.go|D +0/−14|init|离 7880f4cc8 ≈fdbdb5cad|FIX-06 transport/http/client.go|
|24 080ffba79|transport/http/extended_connect_legacy.go|A +18/−0|init|改 d83f565da ≈fdbdb5cad|FIX-06 同路径|
|24 080ffba79|transport/http/extended_connect_wrap_badlinkname.go|A +17/−0|init|改 d83f565da ≈fdbdb5cad|FIX-06 transport/http/client.go|
|24 080ffba79|transport/http/extended_connect_wrap_stub.go|A +5/−0||离 d83f565da ≈fdbdb5cad|FIX-06 transport/http/client.go|
|24 080ffba79|transport/http/tunnel_client.go|M +4/−1|openTunnel|改 d83f565da ≈fdbdb5cad|FIX-06 同路径|
|24 080ffba79|transport/v2rayhttp/force_close_go127.go|M +1/−1||离 d83f565da ≈bc74b2031|同路径|
|24 080ffba79|transport/v2rayhttp/force_close_go127_stub.go|M +1/−1||离 d83f565da ≈bc74b2031|同路径|
|24 080ffba79|transport/v2rayhttp/force_close_legacy.go|M +1/−1||离 d83f565da ≈bc74b2031|同路径|
|26 32479aa1b|adapter/network.go|M +2/−0|RegisterBridgeInterface,BridgeInterfaces|改 b52cbde10 ≈3b5ae7770|同路径|
|26 32479aa1b|experimental/libbox/redirect.go|M +3/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 d83f565da ≈3b5ae7770|MEM-07 同路径|
|26 32479aa1b|protocol/bridge/backend_linux.go|M +49/−99|newBackend,Start,start,startPlatform,batchReadLoop…|改 d83f565da ≈3b5ae7770|同路径|
|26 32479aa1b|protocol/bridge/netfilter_linux.go|M +149/−21|cleanupBridgeIptablesTable,setupBridgeFamily,removeBridgeFamily,bridgeFamilyRoute,bridgeFamilyRules…|改 d83f565da ≈3b5ae7770|同路径|
|26 32479aa1b|protocol/bridge/service_linux.go|M +23/−66|start,syncEgressFamilyLocked,Close|改 d83f565da ≈3b5ae7770|同路径|
|26 32479aa1b|protocol/tun/inbound.go|M +1/−0|Start|改 1a55e9ed2 ≈3b5ae7770|ARCH-02 同路径|
|26 32479aa1b|route/network.go|M +16/−0|AutoRedirectOutputMark,RegisterBridgeInterface,BridgeInterfaces|改 1a55e9ed2 ≈3b5ae7770|JJB-ARCH-03 同路径|
|27 4ddc0dafe|cmd/internal/tun_bench/main.go|D +0/−284|main,main0,runTests,testOnce,Write|离 d83f565da ≈83780b4a1|未定位|
|27 4ddc0dafe|cmd/sing-box/cmd_geoip_export.go|M +9/−2|geoipExport|改 d83f565da ≈83780b4a1|同路径|
|27 4ddc0dafe|common/srs/binary.go|M +9/−15|readDefaultRule,writeRuleItemUint16,writeRuleItemCIDR|改 ed6c781b2 ≈83780b4a1|同路径|
|27 4ddc0dafe|option/rule.go|M +2/−2||改 b52cbde10 ≈83780b4a1|同路径|
|27 4ddc0dafe|option/rule_dns.go|M +2/−2||改 b52cbde10 ≈83780b4a1|同路径|
|27 4ddc0dafe|option/rule_set.go|M +2/−2||改 d83f565da ≈83780b4a1|同路径|
|27 4ddc0dafe|route/rule/rule_item_cidr.go|M +12/−19|NewIPCIDRItem|同 d83f565da ≈83780b4a1|JJB-ARCH-03 同路径|
|27 4ddc0dafe|schema/generator.go|M +8/−13|FlattenStruct,taggedFieldNode|改 d83f565da ≈83780b4a1|同路径|
|28 b52cbde10|adapter/dns.go|M +6/−0|ServerAddresses,SearchDomains|改 d83f565da ≈012bf35a2|同路径|
|28 b52cbde10|adapter/network.go|M +6/−5|NormalizeWIFIBSSID|改 1a55e9ed2 ≈012bf35a2|同路径|
|28 b52cbde10|dns/transport/dhcp/dhcp.go|M +41/−6|RegisterTransport,Reset,ServerAddresses,SearchDomains,exchangeCold…|改 d83f565da ≈012bf35a2|FIX-04 同路径|
|28 b52cbde10|dns/transport/local/local.go|M +18/−0|PreferredDomain,ServerAddresses,SearchDomains|改 8cbae60e4 ≈012bf35a2|FIX-04 同路径|
|28 b52cbde10|dns/transport/local/local_resolved.go|M +2/−0|ServerAddresses|改 d83f565da ≈012bf35a2|FIX-04 同路径|
|28 b52cbde10|dns/transport/local/local_resolved_linux.go|M +14/−4|Environment,ServerAddresses,createResolvedServerSet|改 d83f565da ≈012bf35a2|FIX-04 同路径|
|28 b52cbde10|experimental/libbox/dns.go|M +30/−0|PreferredDomain,ServerAddresses,SearchDomains|改 d83f565da ≈012bf35a2|MEM-07 同路径|
|28 b52cbde10|experimental/libbox/platform.go|M +5/−4||改 d83f565da ≈012bf35a2|MEM-07 同路径|
|28 b52cbde10|experimental/libbox/service.go|M +3/−2|NetworkInterfaces|改 d83f565da ≈012bf35a2|MEM-07 同路径|
|28 b52cbde10|option/rule.go|M +2/−0||改 d83f565da ≈012bf35a2|同路径|
|28 b52cbde10|option/rule_dns.go|M +2/−0||改 d83f565da ≈012bf35a2|同路径|
|28 b52cbde10|protocol/openconnect/dns_transport.go|M +22/−0|Start,updateConfiguration,Reset,ServerAddresses,SearchDomains…|改 d83f565da ≈012bf35a2|同路径|
|28 b52cbde10|protocol/openvpn/dns_transport.go|M +24/−0|Start,updateResolvers,failResolverUpdate,Raw,ServerAddresses…|改 d83f565da ≈012bf35a2|同路径|
|28 b52cbde10|protocol/tailscale/dns_transport.go|M +29/−0|Start,updateDNSServers,Raw,ServerAddresses,SearchDomains…|改 d83f565da ≈012bf35a2|FIX-08 同路径|
|28 b52cbde10|route/rule/rule_default.go|M +10/−0|NewDefaultRule|改 d83f565da ≈012bf35a2|JJB-ARCH-03 同路径|
|28 b52cbde10|route/rule/rule_dns.go|M +10/−0|NewDefaultDNSRule|改 d83f565da ≈012bf35a2|JJB-ARCH-03 同路径|
|28 b52cbde10|route/rule/rule_item_dns_search_domain.go|A +72/−0|NewDNSSearchDomainItem,Start,Match,String|同 d83f565da ≈012bf35a2|JJB-ARCH-03 同路径|
|28 b52cbde10|route/rule/rule_item_dns_server_address.go|A +78/−0|NewDNSServerAddressItem,Start,Match,String|同 d83f565da ≈012bf35a2|JJB-ARCH-03 同路径|
|28 b52cbde10|service/resolved/transport.go|M +42/−0|Environment,ServerAddresses,SearchDomains|改 8cbae60e4 ≈012bf35a2|同路径|
|29 fa991c0a6|protocol/masque/client.go|M +3/−1|OnDemand|改 0b63da9a5 ≈42566a5bf|ARCH-03/FIX-07 同路径|
|29 fa991c0a6|protocol/openconnect/client.go|M +3/−1|OnDemand|改 0b63da9a5 ≈42566a5bf|同路径|
|29 fa991c0a6|protocol/openvpn/client.go|M +3/−1|OnDemand|改 0b63da9a5 ≈42566a5bf|同路径|
|29 fa991c0a6|protocol/tailscale/endpoint.go|M +9/−3|SetKeepIdleConnections,awaitRunning|改 d83f565da ≈42566a5bf|FIX-08 同路径|
|29 fa991c0a6|transport/wireguard/endpoint.go|M +1/−1|SetIdle|离 0b63da9a5 ≈42566a5bf|ARCH-01/FIX-01 同路径|
|31 0b63da9a5|protocol/bridge/backend_darwin.go|M +15/−23|WritePackets,batchReadLoop|改 d83f565da ≈79039a22f|同路径|
|31 0b63da9a5|protocol/masque/client.go|M +5/−1|WriteInboundBuffers,FrontHeadroom,WritePackets|改 bb2f9f454 ≈79039a22f|ARCH-03/FIX-07 同路径|
|31 0b63da9a5|protocol/masque/endpoint.go|M +14/−14|newDeviceOptions|改 1a55e9ed2 ≈79039a22f|ARCH-03/FIX-07 同路径|
|31 0b63da9a5|protocol/masque/server.go|M +15/−1|NewServerEndpoint,WriteInboundBuffers,FrontHeadroom,NewOutboundQueue,WritePackets|改 bb2f9f454 ≈79039a22f|ARCH-03/FIX-07 同路径|
|31 0b63da9a5|protocol/openconnect/client.go|M +15/−14|NewEndpoint|改 bb2f9f454 ≈79039a22f|同路径|
|31 0b63da9a5|protocol/openvpn/client.go|M +19/−15|NewClientEndpoint,buildClientDataChannelOptions|改 bb2f9f454 ≈79039a22f|同路径|
|31 0b63da9a5|protocol/openvpn/server.go|M +40/−30|NewServerEndpoint,Start,buildServerOptions,buildStaticKeyServerOptions,WritePackets…|改 bb2f9f454 ≈79039a22f|同路径|
|31 0b63da9a5|transport/device/device.go|M +38/−28|newStack,processInboundBuffers,DetachReturn,ReturnPath,FrontHeadroom|改 bb2f9f454 ≈79039a22f|同路径|
|31 0b63da9a5|transport/device/stack.go|M +15/−5|PortMTU,NewOutboundQueue|改 bb2f9f454 ≈79039a22f|同路径|
|31 0b63da9a5|transport/device/system.go|M +32/−25|newSystemDevice,readLoop,readLoopLinux,blockIPv6Enabled,FrontHeadroom|改 bb2f9f454 ≈79039a22f|同路径|
|31 0b63da9a5|transport/device/system_stack.go|M +5/−0|packetDestination,NewOutboundQueue|改 a9077d3f7 ≈79039a22f|同路径|
|31 0b63da9a5|transport/http/capsule.go|M +31/−0|WriteDatagramCapsule,WriteDatagramCapsules|改 d83f565da ≈79039a22f|FIX-06 同路径|
|31 0b63da9a5|transport/masque/client.go|M +12/−11|connect,WritePacketBuffers,handlePacket,handlePacketTooBig|改 a9077d3f7 ≈79039a22f|ARCH-03/FIX-07 同路径|
|31 0b63da9a5|transport/masque/server.go|M +62/−18|NewTunnelRequest,releaseSession,lookup,route,RouteOutbound…|改 a9077d3f7 ≈79039a22f|ARCH-03/FIX-07 同路径|
|31 0b63da9a5|transport/masque/session.go|M +53/−76|newSession,run,loopDatagram,loopSend,readDatagramCapsule…|改 d83f565da ≈65ac37e8f|ARCH-03/FIX-07 同路径|
|31 0b63da9a5|transport/openconnect/configuration.go|M +1/−6||同 d83f565da ≈79039a22f|同路径|
|31 0b63da9a5|transport/openvpn/configuration.go|M +1/−4||同 d83f565da ≈79039a22f|同路径|
|31 0b63da9a5|transport/wireguard/device.go|M +1/−1|SetDevice|离 bb2f9f454 ≈79039a22f|ARCH-01/FIX-01 同路径|
|31 0b63da9a5|transport/wireguard/device_peer_router.go|A +122/−0|newPeerRouter,setPeers,route,writeUnrouted,close…|离 d83f565da ≈79039a22f|ARCH-01/FIX-01 同路径|
|31 0b63da9a5|transport/wireguard/device_stack.go|M +15/−10|newStackDevice,Inet6Address,SetDevice,File,Write…|离 bb2f9f454 ≈79039a22f|ARCH-01/FIX-01 同路径|
|31 0b63da9a5|transport/wireguard/device_system.go|M +1/−1|Inet6Address,SetDevice|离 bb2f9f454 ≈79039a22f|ARCH-01/FIX-01 同路径|
|31 0b63da9a5|transport/wireguard/device_system_stack.go|M +13/−35|newSystemStackDevice,SetDevice,Write,isLocalDestination,inputPackets|离 d83f565da ≈79039a22f|ARCH-01/FIX-01 同路径|
|31 0b63da9a5|transport/wireguard/endpoint.go|M +16/−13|NewEndpoint,Start|离 d83f565da ≈79039a22f|ARCH-01/FIX-01 同路径|
|32 ed6c781b2|common/srs/binary.go|M +9/−2|writeRule,writeDefaultRule,writeLogicalRule|改 d83f565da ≈367438220|同路径|
|32 ed6c781b2|protocol/tailscale/tailcat_derp.go|M +12/−2|resolve|改 d83f565da ≈367438220|FIX-08 同路径|
|32 ed6c781b2|transport/http/server_h2.go|M +2/−2|serveForward|改 d83f565da ≈367438220|FIX-06 同路径|
|34 bb2f9f454|common/kernelports/pool.go|A +47/−0|ranges,PortSelectorRanges,ExpandSelectorRanges,Contains,ReleaseSelector|同 d83f565da ≈dbc7a42e7|同路径|
|34 bb2f9f454|common/kernelports/pool_darwin.go|A +17/−0|ephemeralRange|同 d83f565da ≈dbc7a42e7|同路径|
|34 bb2f9f454|common/kernelports/pool_linux.go|A +29/−0|ephemeralRange|同 d83f565da ≈dbc7a42e7|同路径|
|34 bb2f9f454|common/kernelports/pool_unix.go|A +87/−0|New,Acquire,ReserveSelector,Close|同 d83f565da ≈dbc7a42e7|同路径|
|34 bb2f9f454|common/kernelports/pool_unix_other.go|A +7/−0|ephemeralRange|同 d83f565da ≈dbc7a42e7|同路径|
|34 bb2f9f454|common/kernelports/pool_windows.go|A +121/−0|New,Acquire,ReserveSelector,Close|同 d83f565da ≈dbc7a42e7|同路径|
|34 bb2f9f454|protocol/bridge/backend_windows.go|M +99/−31|start,egressLabel,acquireReservations,selectorRanges,PortSelectorRanges…|同 d83f565da ≈dbc7a42e7|同路径|
|34 bb2f9f454|protocol/bridge/outbound.go|M +2/−5|PortMTU,PortSelectorRange,UpstreamPort|同 d83f565da ≈dbc7a42e7|同路径|
|34 bb2f9f454|protocol/bridge/reservation_windows.go|D +0/−73|acquirePortReservation,Close|离 d83f565da ≈dbc7a42e7|未定位|
|34 bb2f9f454|protocol/masque/client.go|M +4/−0|PortMTU,UpstreamPort|改 a9077d3f7 ≈dbc7a42e7|ARCH-03/FIX-07 同路径|
|34 bb2f9f454|protocol/masque/server.go|M +4/−0|PortMTU,UpstreamPort|改 a9077d3f7 ≈dbc7a42e7|ARCH-03/FIX-07 同路径|
|34 bb2f9f454|protocol/openconnect/client.go|M +4/−0|PortMTU,UpstreamPort|改 1a55e9ed2 ≈dbc7a42e7|同路径|
|34 bb2f9f454|protocol/openvpn/client.go|M +4/−0|PortMTU,UpstreamPort|改 1a55e9ed2 ≈dbc7a42e7|同路径|
|34 bb2f9f454|protocol/openvpn/server.go|M +4/−0|PortMTU,UpstreamPort|改 1a55e9ed2 ≈dbc7a42e7|同路径|
|34 bb2f9f454|protocol/tailscale/port.go|M +7/−0|PortMTU,UpstreamPort|改 1a55e9ed2 ≈dbc7a42e7|FIX-08 同路径|
|34 bb2f9f454|protocol/wireguard/endpoint.go|M +4/−0|PortMTU,UpstreamPort|改 1a55e9ed2 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|34 bb2f9f454|route/route.go|M +1/−1|preMatchFlow|改 1a55e9ed2 ≈dbc7a42e7|JJB-ARCH-03 同路径|
|34 bb2f9f454|transport/device/device.go|M +1/−0|UpstreamPort|改 a9077d3f7 ≈dbc7a42e7|同路径|
|34 bb2f9f454|transport/device/stack.go|M +4/−0|PortMTU,UpstreamPort|改 a9077d3f7 ≈dbc7a42e7|同路径|
|34 bb2f9f454|transport/device/system.go|M +29/−5|Start,PortMTU,UpstreamPort|改 d83f565da ≈dbc7a42e7|同路径|
|34 bb2f9f454|transport/wireguard/device.go|M +1/−0|UpstreamPort|离 d83f565da ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|34 bb2f9f454|transport/wireguard/device_stack.go|M +4/−0|Inet6Address,UpstreamPort|离 d83f565da ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|34 bb2f9f454|transport/wireguard/device_system.go|M +22/−0|SetDevice,UpstreamPort,Start,Close|离 d83f565da ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|34 bb2f9f454|transport/wireguard/port.go|M +4/−0|PortMTU,UpstreamPort|离 d83f565da ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|35 8cbae60e4|dns/transport/dhcp/dhcp_shared.go|M +5/−19|newNameExchanger,nameList,avoidDNS|同 d83f565da ≈4dac486d5|FIX-04 同路径|
|35 8cbae60e4|dns/transport/exchange_strategy.go|M +7/−0|restoreOriginalQuestion,ValidateQuestionName|改 d83f565da ≈4dac486d5|FIX-04 同路径|
|35 8cbae60e4|dns/transport/local/local.go|M +1/−1|ExchangeAsync|改 d83f565da ≈4dac486d5|FIX-04 同路径|
|35 8cbae60e4|dns/transport/local/local_shared.go|M +11/−24|serverSetFor,exchangeAsync,newNameExchanger|同 d83f565da ≈4dac486d5|FIX-04 同路径|
|35 8cbae60e4|dns/transport/local/systemconfig/config.go|M +2/−46|Equal,ServerOffset,NameList,avoidDNS|改 d83f565da ≈4dac486d5|FIX-04 同路径|
|35 8cbae60e4|dns/transport/local/systemconfig/source_darwin.go|M +0/−1|defaultInterfaceIndex|离 d83f565da ≈fc90d7224|FIX-04 同路径|
|35 8cbae60e4|dns/transport/local/systemconfig/source_resolv.go|M +0/−6|Close,readResolvConfig|改 d83f565da ≈4dac486d5|FIX-04 同路径|
|35 8cbae60e4|dns/transport/local/systemconfig/source_windows.go|M +0/−1|Close|改 d83f565da ≈4dac486d5|FIX-04 同路径|
|35 8cbae60e4|option/resolved.go|M +0/−1||改 d83f565da ≈4dac486d5|同路径|
|35 8cbae60e4|service/resolved/service.go|M +0/−53|onNetworkUpdate,nameList,avoidDNS|改 d83f565da ≈4dac486d5|同路径|
|35 8cbae60e4|service/resolved/transport.go|M +9/−32|NewTransport,ExchangeAsync,newNameExchanger|同 d83f565da ≈4dac486d5|同路径|
|36 a9077d3f7|protocol/masque/client.go|M +10/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 1a55e9ed2 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|36 a9077d3f7|protocol/masque/server.go|M +6/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 1a55e9ed2 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|36 a9077d3f7|transport/device/device.go|M +1/−0|WaitWriteInboundBuffers|改 d83f565da ≈a33e0f51c|同路径|
|36 a9077d3f7|transport/device/stack.go|M +8/−0|WriteInboundBuffers,WaitWriteInboundBuffers,writeBuffers,waitWriteBuffers|改 9f1cd1ef7 ≈a33e0f51c|同路径|
|36 a9077d3f7|transport/device/system_stack.go|M +12/−4|UpdateConfiguration,writeBuffers,WaitWriteInboundBuffers|改 d83f565da ≈a33e0f51c|同路径|
|36 a9077d3f7|transport/masque/client.go|M +2/−1|handlePacket|改 d83f565da ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|36 a9077d3f7|transport/masque/server.go|M +2/−1|handlePacket|改 d83f565da ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|37 acc4693f7|experimental/libbox/redirect_linux.go|M +11/−3|NewAutoRedirectService,UpdateRouteAddressSet|改 d83f565da ≈e0699dd83|MEM-07 同路径|
|41 4e49f2deb|common/dialer/default_parallel_network.go|M +17/−75|DialParallelNetwork,DialContext|离 d83f565da ≈58ddcd62b|同路径|
|44 1a55e9ed2|adapter/host.go|A +92/−0|JudgeHostFlow,flowNetworkName,NewFlowLogger,AttachFlow,CountForward…|改 d83f565da ≈3c5858f69|同路径|
|44 1a55e9ed2|adapter/network.go|M +2/−0|RegisterHostPort,HostPort|改 d83f565da ≈3c5858f69|同路径|
|44 1a55e9ed2|adapter/router.go|M +2/−10|flowNetworkName|改 d83f565da ≈3c5858f69|同路径|
|44 1a55e9ed2|protocol/masque/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 d83f565da ≈3c5858f69|ARCH-03/FIX-07 同路径|
|44 1a55e9ed2|protocol/masque/endpoint.go|M +9/−4|RegisterEndpoint,newDNSPacket,judgeFlow|改 d83f565da ≈3c5858f69|ARCH-03/FIX-07 同路径|
|44 1a55e9ed2|protocol/masque/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 d83f565da ≈3c5858f69|ARCH-03/FIX-07 同路径|
|44 1a55e9ed2|protocol/openconnect/client.go|M +3/−1|NewEndpoint,DetachReturn|改 d83f565da ≈3c5858f69|同路径|
|44 1a55e9ed2|protocol/openconnect/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenConnectFlow,judgeFlow|同 d83f565da ≈3c5858f69|同路径|
|44 1a55e9ed2|protocol/openvpn/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 d83f565da ≈55b0591c3|同路径|
|44 1a55e9ed2|protocol/openvpn/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenVPNFlow,judgeFlow|改 d83f565da ≈55b0591c3|同路径|
|44 1a55e9ed2|protocol/openvpn/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 d83f565da ≈55b0591c3|同路径|
|44 1a55e9ed2|protocol/tailscale/port.go|M +4/−1|JudgeFlow|改 d83f565da ≈3c5858f69|FIX-08 同路径|
|44 1a55e9ed2|protocol/tun/inbound.go|M +3/−0|Start|改 d83f565da ≈3c5858f69|ARCH-02 同路径|
|44 1a55e9ed2|protocol/wireguard/endpoint.go|M +8/−1|NewEndpoint,JudgeFlow|改 d83f565da ≈3c5858f69|ARCH-01/FIX-01 同路径|
|44 1a55e9ed2|route/flow_tracker.go|M +0/−58|newFlowLogger,AttachFlow,CountForward,CountReverse,FlowEstablished…|改 d83f565da ≈3c5858f69|JJB-ARCH-03 同路径|
|44 1a55e9ed2|route/network.go|M +12/−0|AutoRedirectOutputMark,RegisterHostPort,HostPort|改 d83f565da ≈3c5858f69|JJB-ARCH-03 同路径|
|44 1a55e9ed2|route/route.go|M +1/−1|preMatchFlow|改 d83f565da ≈3c5858f69|JJB-ARCH-03 同路径|
|45 9f1cd1ef7|transport/device/stack.go|M +36/−20|UpdateConfiguration,waitWriteBuffers,DialContext,ListenPacket,bindAddress…|改 d83f565da ≈8021ee671|同路径|
|46 d83f565da|adapter/dns.go|M +6/−0|ServerAddresses,SearchDomains|改 e90e0d07e ≈012bf35a2|同路径|
|46 d83f565da|adapter/endpoint.go|M +6/−0|OnDemand,SetKeepIdleConnections|改 729230af1 ≈8d035c948|同路径|
|46 d83f565da|adapter/experimental.go|M +1/−0|Flush|同 e8b8d1029 ≈d4906b8c5|同路径|
|46 d83f565da|adapter/fakeip.go|M +0/−1||改 b6dc339eb ≈6af55741a|同路径|
|46 d83f565da|adapter/host.go|A +92/−0|JudgeHostFlow,flowNetworkName,NewFlowLogger,AttachFlow,CountForward…|改 9feaa2315 ≈3c5858f69|同路径|
|46 d83f565da|adapter/network.go|M +11/−5|NormalizeWIFIBSSID|改 fdc0299d8|同路径|
|46 d83f565da|adapter/platform.go|M +22/−5|UsePlatformAutoRedirect,CreateAutoRedirect,Close,UpdateRouteAddressSet|改 39545f00a|同路径|
|46 d83f565da|adapter/router.go|M +6/−18|JudgeFlow|改 1ec54398d|同路径|
|46 d83f565da|cmd/internal/tun_bench/main.go|D +0/−284|main,main0,runTests,testOnce,Write|离 ed6c1689e ≈83780b4a1|未定位|
|46 d83f565da|cmd/sing-box/cmd_generate_tailcat.go|A +42/−0|init,generateTailcatKey|同 1ec54398d ≈0dc59c075|同路径|
|46 d83f565da|cmd/sing-box/cmd_geoip_export.go|M +9/−2|geoipExport|改 ed6c1689e ≈83780b4a1|同路径|
|46 d83f565da|common/badhttp/badhttp.go|A +36/−0|ReadRequest,URLSetPath,ParseBasicAuth,SourceAddress,ForwardedSource|改 7880f4cc8 ≈736f6d227|同路径|
|46 d83f565da|common/dialer/default.go|M +17/−14|NewDefault,dialAttribution|改 f98970010|同路径|
|46 d83f565da|common/dialer/default_parallel_network.go|M +17/−75|DialParallelNetwork,DialContext|离 2b974d181 ≈58ddcd62b|同路径|
|46 d83f565da|common/httpclient/apple_transport_darwin.go|M +73/−40|verifyApplePinnedPublicKeySHA256,splitApplePinnedHashes,box_apple_http_verify_public_key_sha256,verifyApplePinnedCertificate,box_apple_http_verify_pinned_certificate…|改 b8026930e ≈d1979042c|ARCH-06 同路径|
|46 d83f565da|common/httpclient/apple_transport_darwin.h|M +7/−3||同 b8026930e ≈d1979042c|ARCH-06 同路径|
|46 d83f565da|common/httpclient/http3_transport.go|M +20/−15|newHTTP3RoundTripper,markH3Broken,NewQUICConfig|改 7880f4cc8 ≈736f6d227|ARCH-06 同路径|
|46 d83f565da|common/ipset/set.go|A +149/−0|FromIPSet,FromRanges,Ranges4,Ranges6,Contains…|改 290f73792 ≈9018ba8aa|同路径|
|46 d83f565da|common/kernelports/pool.go|A +47/−0|ranges,PortSelectorRanges,ExpandSelectorRanges,Contains,ReleaseSelector|同 075fc22f2 ≈dbc7a42e7|同路径|
|46 d83f565da|common/kernelports/pool_darwin.go|A +17/−0|ephemeralRange|同 075fc22f2 ≈dbc7a42e7|同路径|
|46 d83f565da|common/kernelports/pool_linux.go|A +29/−0|ephemeralRange|同 075fc22f2 ≈dbc7a42e7|同路径|
|46 d83f565da|common/kernelports/pool_unix.go|A +87/−0|New,Acquire,ReserveSelector,Close|同 075fc22f2 ≈dbc7a42e7|同路径|
|46 d83f565da|common/kernelports/pool_unix_other.go|A +7/−0|ephemeralRange|同 075fc22f2 ≈dbc7a42e7|同路径|
|46 d83f565da|common/kernelports/pool_windows.go|A +121/−0|New,Acquire,ReserveSelector,Close|同 075fc22f2 ≈dbc7a42e7|同路径|
|46 d83f565da|common/listener/listener_udp.go|M +1/−0|DialContext|改 f98970010 ≈1f18ded09|同路径|
|46 d83f565da|common/listener/socket_buffer_bsd.go|A +20/−0|import,OnceValue,SysctlUint32,sbreserve|同 fdc0299d8 ≈ab0e167c1|同路径|
|46 d83f565da|common/listener/socket_buffer_other.go|A +11/−0|UDPSocketBufferSize|同 fdc0299d8 ≈ab0e167c1|同路径|
|46 d83f565da|common/lxmtu/graph.go|M +4/−4|capacityOf,carriesIPv6,tunnelFields,setTunnelMTU|改 19b3bd497|未定位|
|46 d83f565da|common/lxmtu/map.go|M +1/−1|mapPadding|离 4d8f5124f|未定位|
|46 d83f565da|common/lxmtu/table.go|M +3/−3|IPUDP,TunnelDefaultMTU,TunnelOverhead|改 4d8f5124f|未定位|
|46 d83f565da|common/lxtrace/trace_lx.go|M +4/−4|domainOrigin|改 37e4e7e4e|未定位|
|46 d83f565da|common/process/searcher_darwin_shared.go|M +33/−22|find,parseDarwinConnectionEntry|同 570212580 ≈e4ae5cc64|同路径|
|46 d83f565da|common/process/searcher_linux.go|M +21/−16|FindProcessInfo,resolveSocketByNetlink,findProcessPath,findProcessPaths,buildProcessPaths|改 f5e92e18b|同路径|
|46 d83f565da|common/process/searcher_windows.go|M +35/−4|Close,getServiceDLLPath|改 570212580|同路径|
|46 d83f565da|common/sniff/dns.go|M +65/−19|StreamDomainNameQuery,DomainNameQuery,verifyDNSQueryHeader|同 f15590247 ≈55167590a|同路径|
|46 d83f565da|common/sniff/http.go|M +2/−2|ReadRequest,NewReader|改 7880f4cc8 ≈736f6d227|同路径|
|46 d83f565da|common/srs/binary.go|M +95/−54|Read,Write,readRule,writeRule,readDefaultRule…|改 39545f00a|同路径|
|46 d83f565da|common/srs/ip_cidr.go|M +41/−2|readPrefix,ReadPrefix,writePrefix,WritePrefix,WriteRouteAddressSet…|同 39545f00a ≈071056b98|同路径|
|46 d83f565da|common/srs/ip_set.go|M +63/−38|readIPSet,readIPSetAddr,writeIPSet,writeIPSetAddr|同 290f73792 ≈9018ba8aa|同路径|
|46 d83f565da|common/srs/mmap.go|A +403/−0|writeMatcher,writeAdGuardMatcher,writeIPSet,WriteMmap,size…|同 290f73792 ≈9018ba8aa|同路径|
|46 d83f565da|common/srs/mmap_stub.go|A +13/−0|mmapFile|同 290f73792 ≈9018ba8aa|同路径|
|46 d83f565da|common/srs/mmap_unix.go|A +20/−0|mmapFile|同 290f73792 ≈9018ba8aa|同路径|
|46 d83f565da|common/tls/apple_client_platform.go|M +2/−2|ClientHandshake|同 b8026930e ≈d1979042c|LXPORT-04 同路径|
|46 d83f565da|common/tls/client.go|M +14/−0|DialedThroughDetour,ApplyDetourFragmentDefault|改 af9e2af9d|LXPORT-04 同路径|
|46 d83f565da|common/tls/std_client.go|M +20/−14|newSTDClient,verifyConnection,VerifyPublicKeySHA256,VerifyPinnedCertificate|改 b8026930e ≈5935461bf|LXPORT-04 同路径|
|46 d83f565da|common/tls/std_server.go|M +8/−3|NewSTDServer|改 b8026930e ≈5935461bf|LXPORT-04 同路径|
|46 d83f565da|common/tls/system_client.go|M +2/−2|ValidateSystemTLSOptions|改 b8026930e ≈d1979042c|LXPORT-04 同路径|
|46 d83f565da|common/tls/system_client_engine.go|M +4/−1|clone,newSystemTLSConfig|改 b8026930e ≈d1979042c|LXPORT-04 同路径|
|46 d83f565da|common/tls/utls_client.go|M +3/−3|newUTLSClient|改 b8026930e ≈d1979042c|LXPORT-04 同路径|
|46 d83f565da|common/tls/windows_client.go|M +2/−2|ClientHandshake|改 b8026930e ≈d1979042c|LXPORT-04 同路径|
|46 d83f565da|common/urltest/urltest.go|M +2/−0|URLTest|改 729230af1 ≈8d035c948|同路径|
|46 d83f565da|constant/network.go|M +2/−0||同 fdc0299d8 ≈ab0e167c1|同路径|
|46 d83f565da|constant/proxy.go|M +9/−3|ProxyDisplayName|改 1ec54398d|同路径|
|46 d83f565da|constant/timeout.go|M +14/−15||改 e8b8d1029 ≈1831b0e29|同路径|
|46 d83f565da|daemon/conntest_lx.go|M +5/−3|connectionTestMetadata|改 1c0c76d75|MEM-07 daemon/started_service.go|
|46 d83f565da|daemon/instance.go|M +1/−1|newInstance|改 39545f00a ≈071056b98|MEM-07 同路径|
|46 d83f565da|daemon/started_service.go|M +4/−2|buildConnectionProto|改 570212580 ≈e4ae5cc64|MEM-07 同路径|
|46 d83f565da|daemon/started_service_command_lx.go|M +11/−2|dnsQueryEventToProto,resolveOutboundChain,firstOrEmpty|改 4f152445a|MEM-07 daemon/started_service.go|
|46 d83f565da|dns/transport/dhcp/dhcp.go|M +41/−6|RegisterTransport,Reset,ServerAddresses,SearchDomains,exchangeCold…|改 e90e0d07e ≈012bf35a2|FIX-04 同路径|
|46 d83f565da|dns/transport/dhcp/dhcp_shared.go|M +5/−19|newNameExchanger,nameList,avoidDNS|同 75fb8f183 ≈4dac486d5|FIX-04 同路径|
|46 d83f565da|dns/transport/exchange_strategy.go|M +7/−0|restoreOriginalQuestion,ValidateQuestionName|改 75fb8f183 ≈4dac486d5|FIX-04 同路径|
|46 d83f565da|dns/transport/fakeip/memory.go|M +0/−3|FakeIPSaveMetadata,FakeIPSaveMetadataAsync|改 b6dc339eb ≈6af55741a|FIX-04 同路径|
|46 d83f565da|dns/transport/fakeip/store.go|M +42/−27|broadcastAddress,nextAddress,Create|改 e8b8d1029|FIX-04 同路径|
|46 d83f565da|dns/transport/https.go|M +2/−2|NewHTTPS|改 7880f4cc8 ≈736f6d227|FIX-04 同路径|
|46 d83f565da|dns/transport/local/local.go|M +19/−1|PreferredDomain,ServerAddresses,SearchDomains,ExchangeAsync|改 e90e0d07e|FIX-04 同路径|
|46 d83f565da|dns/transport/local/local_resolved.go|M +2/−0|ServerAddresses|改 e90e0d07e ≈012bf35a2|FIX-04 同路径|
|46 d83f565da|dns/transport/local/local_resolved_linux.go|M +14/−4|Environment,ServerAddresses,createResolvedServerSet|改 e90e0d07e ≈012bf35a2|FIX-04 同路径|
|46 d83f565da|dns/transport/local/local_shared.go|M +11/−24|serverSetFor,exchangeAsync,newNameExchanger|同 75fb8f183 ≈4dac486d5|FIX-04 同路径|
|46 d83f565da|dns/transport/local/systemconfig/config.go|M +2/−46|Equal,ServerOffset,NameList,avoidDNS|改 75fb8f183 ≈4dac486d5|FIX-04 同路径|
|46 d83f565da|dns/transport/local/systemconfig/source_darwin.go|M +0/−1|defaultInterfaceIndex|离 75fb8f183 ≈fc90d7224|FIX-04 同路径|
|46 d83f565da|dns/transport/local/systemconfig/source_resolv.go|M +0/−6|Close,readResolvConfig|改 75fb8f183 ≈4dac486d5|FIX-04 同路径|
|46 d83f565da|dns/transport/local/systemconfig/source_windows.go|M +0/−1|Close|改 75fb8f183 ≈4dac486d5|FIX-04 同路径|
|46 d83f565da|dns/transport/quic/http3.go|M +2/−2|NewHTTP3|改 7880f4cc8 ≈736f6d227|FIX-04 同路径|
|46 d83f565da|experimental/boxdd/platform_linux.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 39545f00a ≈071056b98|同路径|
|46 d83f565da|experimental/boxdd/platform_windows.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 39545f00a ≈071056b98|同路径|
|46 d83f565da|experimental/cachefile/cache.go|M +64/−59|New,Start,startCacheCleanup,start,resetDB|改 e8b8d1029|JJB-ARCH-07 同路径|
|46 d83f565da|experimental/cachefile/dns_cache.go|M +44/−91|StoreDNS,LoadDNSCache,queueDNSCacheSave,flushPendingDNSCache,flushPendingDNSCacheWith…|改 e8b8d1029 ≈d4906b8c5|JJB-ARCH-07 同路径|
|46 d83f565da|experimental/cachefile/fakeip.go|M +99/−97|FakeIPMetadata,FakeIPSaveMetadataAsync,putFakeIPMetadata,queueFakeIP,putFakeIP…|改 e8b8d1029|JJB-ARCH-07 同路径|
|46 d83f565da|experimental/cachefile/pending.go|A +152/−0|newPendingWrites,enqueueLocked,loopFlush,Flush,writePending…|改 e8b8d1029 ≈ce3073cd4|JJB-ARCH-07 同路径|
|46 d83f565da|experimental/cachefile/rdrc.go|M +29/−67|RDRCTimeout,LoadRDRC,queueRDRC|改 e8b8d1029 ≈ce3073cd4|JJB-ARCH-07 同路径|
|46 d83f565da|experimental/cachefile/release_lx.go|M +33/−52|isReleased,startFlushLoop,Release,flushPendingFakeIPMetadata,seedFakeIPMetadata…|改 eee84c384|JJB-ARCH-07 experimental/cachefile/cache.go|
|46 d83f565da|experimental/clashapi/connections.go|M +4/−4|MarshalJSON|同 570212580 ≈e4ae5cc64|同路径|
|46 d83f565da|experimental/deprecated/constants.go|M +10/−0||改 fdc0299d8 ≈ab0e167c1|同路径|
|46 d83f565da|experimental/libbox/config.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 39545f00a ≈071056b98|MEM-07 同路径|
|46 d83f565da|experimental/libbox/connection_owner_darwin.go|M +5/−2|FindConnectionOwner|改 570212580 ≈e4ae5cc64|MEM-07 同路径|
|46 d83f565da|experimental/libbox/dns.go|M +30/−0|PreferredDomain,ServerAddresses,SearchDomains|改 e90e0d07e ≈012bf35a2|MEM-07 同路径|
|46 d83f565da|experimental/libbox/oom_report.go|M +4/−4|buildOOMConnection|改 570212580 ≈e4ae5cc64|MEM-07 同路径|
|46 d83f565da|experimental/libbox/platform.go|M +28/−4|SetProcessPaths,ProcessPaths|改 39545f00a|MEM-07 同路径|
|46 d83f565da|experimental/libbox/redirect.go|A +124/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 39545f00a|MEM-07 同路径|
|46 d83f565da|experimental/libbox/redirect_linux.go|A +161/−0|NewAutoRedirectService,Close,UpdateRouteAddressSet,JudgeFlow,NewConnectionEx…|改 39545f00a|MEM-07 同路径|
|46 d83f565da|experimental/libbox/redirect_stub.go|A +9/−0|NewAutoRedirectService|改 39545f00a ≈071056b98|MEM-07 同路径|
|46 d83f565da|experimental/libbox/service.go|M +85/−6|NetworkInterfaces,FindConnectionOwner,Close,UsePlatformAutoRedirect,CreateAutoRedirect…|改 39545f00a|MEM-07 同路径|
|46 d83f565da|experimental/libbox/setup.go|M +1/−1|ReloadSetupOptions|改 fdc0299d8 ≈ab0e167c1|MEM-07 同路径|
|46 d83f565da|include/openconnect_stub.go|M +0/−3||同 c1cc12b3f ≈ea1d4fbac|同路径|
|46 d83f565da|include/openvpn_stub.go|M +0/−6||同 c1cc12b3f ≈ea1d4fbac|同路径|
|46 d83f565da|include/quic.go|M +0/−2|registerQUICOutbounds|同 7880f4cc8|同路径|
|46 d83f565da|include/quic_stub.go|M +0/−3|registerQUICOutbounds|同 2986ea388|同路径|
|46 d83f565da|include/registry.go|M +4/−0|InboundRegistry,OutboundRegistry,EndpointRegistry|改 d398d3891|同路径|
|46 d83f565da|include/tailscale.go|M +10/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 1ec54398d ≈0dc59c075|FIX-08 同路径|
|46 d83f565da|include/tailscale_stub.go|M +14/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 1ec54398d ≈0dc59c075|FIX-08 同路径|
|46 d83f565da|option/acme.go|M +5/−5||同 aac7dabaa ≈1cf53eb4b|同路径|
|46 d83f565da|option/experimental.go|M +16/−8|import|改 e8b8d1029 ≈d4906b8c5|同路径|
|46 d83f565da|option/http.go|M +54/−17|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext,unmarshalHTTPClientVersionOptions,unmarshalHTTPVersionOptions…|改 7880f4cc8 ≈736f6d227|同路径|
|46 d83f565da|option/hysteria.go|M +1/−1||同 aac7dabaa ≈1cf53eb4b|同路径|
|46 d83f565da|option/hysteria2.go|M +9/−9||同 aac7dabaa ≈1cf53eb4b|同路径|
|46 d83f565da|option/masque.go|A +121/−0|ResolvedVersion,MarshalJSON,UnmarshalJSONContext,DescribeSchema,Versions|改 2a32ab3db ≈93ac25d89|ARCH-03/FIX-07 同路径|
|46 d83f565da|option/masque_lx.go|D +0/−91||离 2a32ab3db ≈8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|46 d83f565da|option/openconnect.go|M +1/−0||同 729230af1 ≈8d035c948|同路径|
|46 d83f565da|option/openvpn.go|M +21/−20||改 aac7dabaa|同路径|
|46 d83f565da|option/resolved.go|M +0/−1||改 75fb8f183 ≈4dac486d5|同路径|
|46 d83f565da|option/route.go|M +1/−1||改 aac7dabaa ≈1cf53eb4b|同路径|
|46 d83f565da|option/rule.go|M +4/−2||改 3683a74fc|同路径|
|46 d83f565da|option/rule_dns.go|M +4/−2||改 3683a74fc|同路径|
|46 d83f565da|option/rule_set.go|M +5/−6||改 290f73792|同路径|
|46 d83f565da|option/simple.go|M +85/−3|Versions,MarshalJSON,UnmarshalJSONContext,DescribeSchema|改 7880f4cc8 ≈736f6d227|同路径|
|46 d83f565da|option/ssh.go|M +1/−1||同 aac7dabaa ≈1cf53eb4b|同路径|
|46 d83f565da|option/tailcat.go|A +74/−0|MarshalJSON,UnmarshalJSON,DescribeSchema|改 1ec54398d ≈0dc59c075|同路径|
|46 d83f565da|option/tailscale.go|M +4/−1||改 aac7dabaa|FIX-08 同路径|
|46 d83f565da|option/tls.go|M +50/−48|ReplaceInboundTLSOptions|改 aac7dabaa|同路径|
|46 d83f565da|option/tun.go|M +4/−1||改 39545f00a|同路径|
|46 d83f565da|option/types.go|M +17/−0|UnmarshalJSONContext,DescribeSchema|同 aac7dabaa ≈1cf53eb4b|同路径|
|46 d83f565da|option/wireguard.go|M +6/−5||改 aac7dabaa|ARCH-01/FIX-01 同路径|
|46 d83f565da|protocol/anytls/client_metadata.go|D +0/−64|sessionClientOf,rewriteClientMetadata|离 4234d4cc8 ≈0797627d7|未定位|
|46 d83f565da|protocol/anytls/inbound.go|M +11/−9|NewInbound|改 4234d4cc8 ≈0797627d7|同路径|
|46 d83f565da|protocol/anytls/outbound.go|M +32/−39|RegisterOutbound,NewOutbound,Start,createProxy,MultiplexEnabled…|改 4234d4cc8|同路径|
|46 d83f565da|protocol/bridge/backend_darwin.go|M +15/−23|WritePackets,batchReadLoop|改 471910941 ≈79039a22f|同路径|
|46 d83f565da|protocol/bridge/backend_linux.go|M +49/−99|newBackend,Start,start,startPlatform,batchReadLoop…|改 0b83b66c4 ≈3b5ae7770|同路径|
|46 d83f565da|protocol/bridge/backend_windows.go|M +99/−31|start,egressLabel,acquireReservations,selectorRanges,PortSelectorRanges…|同 075fc22f2 ≈dbc7a42e7|同路径|
|46 d83f565da|protocol/bridge/netfilter_linux.go|M +149/−21|cleanupBridgeIptablesTable,setupBridgeFamily,removeBridgeFamily,bridgeFamilyRoute,bridgeFamilyRules…|改 d7324e482 ≈3b5ae7770|同路径|
|46 d83f565da|protocol/bridge/outbound.go|M +2/−5|PortMTU,PortSelectorRange,UpstreamPort|同 075fc22f2 ≈dbc7a42e7|同路径|
|46 d83f565da|protocol/bridge/reservation_windows.go|D +0/−73|acquirePortReservation,Close|离 075fc22f2 ≈dbc7a42e7|未定位|
|46 d83f565da|protocol/bridge/service_linux.go|M +23/−66|start,syncEgressFamilyLocked,Close|改 d7324e482 ≈3b5ae7770|同路径|
|46 d83f565da|protocol/group/urltest_balance_lx.go|M +6/−3|stickyComponent|改 a7d2564ed|JJB-ARCH-03 protocol/group/selector.go|
|46 d83f565da|protocol/http/inbound.go|M +60/−19|NewInbound,Start,startHTTP3,NewConnection|改 7880f4cc8|FIX-06 同路径|
|46 d83f565da|protocol/http/outbound.go|M +55/−22|RegisterOutbound,NewOutbound,MultiplexEnabled,InterfaceUpdated,Start|改 7880f4cc8|FIX-06 同路径|
|46 d83f565da|protocol/hysteria2/realm.go|M +2/−2|NewRealmService|改 7880f4cc8 ≈736f6d227|同路径|
|46 d83f565da|protocol/masque/client.go|A +396/−0|NewClientEndpoint,Start,UpdateConfiguration,WriteInboundBuffers,WaitWriteInboundBuffers…|改 2a32ab3db|ARCH-03/FIX-07 同路径|
|46 d83f565da|protocol/masque/conntest_lx.go|D +0/−81|traceTunnelReusedLx,beginQUICLx,beginAuthLx,endAuthLx|离 e36f159df ≈8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|46 d83f565da|protocol/masque/endpoint.go|A +127/−0|RegisterEndpoint,newDeviceOptions,newConnection,newPacketConnection,newDNSPacket…|改 1b5ff60a4|ARCH-03/FIX-07 同路径|
|46 d83f565da|protocol/masque/legacy_options_lx.go|D +0/−119|resolveLegacyOptions,warnUnsupportedTLSOptions|离 af9e2af9d|ARCH-03/FIX-07 transport/masque/client.go|
|46 d83f565da|protocol/masque/outbound.go|D +0/−1168|RegisterOutbound,markActivity,resolveVHTTP,NewOutbound,buildH2TLSClient…|离 cb7540bf7|ARCH-03/FIX-07 transport/masque/client.go|
|46 d83f565da|protocol/masque/outer_packet_size_lx.go|D +0/−25|outerInitialPacketSize|离 2986ea388 ≈8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|46 d83f565da|protocol/masque/server.go|A +351/−0|NewServerEndpoint,resolve,Start,NewConnection,WriteInboundBuffers…|改 1b5ff60a4|ARCH-03/FIX-07 同路径|
|46 d83f565da|protocol/mixed/inbound.go|M +31/−19|NewInbound,Start,newConnection|改 7880f4cc8 ≈868bd4428|同路径|
|46 d83f565da|protocol/naive/inbound.go|M +3/−3|ServeHTTP|改 7880f4cc8 ≈736f6d227|同路径|
|46 d83f565da|protocol/openconnect/client.go|M +100/−32|NewEndpoint,handleTunnelConfiguration,Start,InterfaceUpdated,OnDemand…|改 729230af1|同路径|
|46 d83f565da|protocol/openconnect/dns_transport.go|M +22/−0|Start,updateConfiguration,Reset,ServerAddresses,SearchDomains…|改 e90e0d07e ≈012bf35a2|同路径|
|46 d83f565da|protocol/openconnect/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenConnectFlow,judgeFlow|同 1ec54398d|同路径|
|46 d83f565da|protocol/openvpn/client.go|M +107/−32|NewClientEndpoint,buildClientDataChannelOptions,handleTunnelConfiguration,Start,InterfaceUpdated…|改 729230af1|同路径|
|46 d83f565da|protocol/openvpn/dns_transport.go|M +24/−0|Start,updateResolvers,failResolverUpdate,Raw,ServerAddresses…|改 e90e0d07e ≈012bf35a2|同路径|
|46 d83f565da|protocol/openvpn/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenVPNFlow,judgeFlow|改 1ec54398d|同路径|
|46 d83f565da|protocol/openvpn/server.go|M +65/−44|NewServerEndpoint,validateServerTopology,Start,buildServerOptions,buildStaticKeyServerOptions…|改 c1cc12b3f|同路径|
|46 d83f565da|protocol/tailscale/certificate.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/certificate_provider.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/control_https_lx.go|M +1/−1||离 b7cc4b827|FIX-08 protocol/tailscale/endpoint.go|
|46 d83f565da|protocol/tailscale/dns_transport.go|M +30/−1|Start,updateDNSServers,Raw,ServerAddresses,SearchDomains…|改 c1cc12b3f|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/endpoint.go|M +195/−253|NewEndpoint,Start,start,listenPacket,postStart…|改 6a8ad0938|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/hostinfo_tvos.go|M +1/−1||离 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/ping.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/port.go|M +15/−4|PortMTU,UpstreamPort,JudgeFlow,WritePackets|改 729230af1|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/status.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/status_lx.go|M +1/−1||改 77a6cc696|FIX-08 protocol/tailscale/endpoint.go|
|46 d83f565da|protocol/tailscale/system_binding.go|A +122/−0|newSystemBinding,hooks|离 1ec54398d ≈298e7af3e|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailcat_derp.go|A +181/−0|newTailcatDERP,start,resolve,fetchMap,staleOr…|改 1ec54398d|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailcat_disco.go|A +101/−0|isTailcatMeowPacket,isTailcatMeowedPacket,encodeTailcatMeowPing,encodeTailcatMeowed,parseTailcatMeowPing…|离 1ec54398d ≈0dc59c075|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailcat_inbound.go|A +247/−0|RegisterTailcatInbound,NewTailcatInbound,PublicKey,UserPublicKeys,References…|改 1ec54398d ≈298e7af3e|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailcat_key.go|A +74/−0|NewTailcatPrivateKey,TailcatPublicKey,TailcatDiscoPrivateKey,DecodeTailcatKey,EncodeTailcatKey…|改 1ec54398d ≈0dc59c075|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailcat_node.go|A +632/−0|newTailcatNode,buildFilter,start,close,selfNode…|改 1ec54398d ≈298e7af3e|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailcat_outbound.go|A +437/−0|RegisterTailcatOutbound,NewTailcatOutbound,Start,closeNodeLocked,acquire…|改 1ec54398d ≈298e7af3e|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/taildrop.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/taildrop_send.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailssh/recording.go|M +1/−1||离 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailssh/server.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailssh/server_helper_unix.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailssh/server_helper_windows.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailssh/session.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailssh/session_android.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailssh/session_ios.go|M +1/−1||同 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailssh/session_platform.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailssh/session_unix.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailssh/session_windows.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailssh/switch_user_linux.go|M +1/−1||同 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailssh/switch_user_other.go|M +1/−1||同 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailssh/user.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailssh/user_android.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailssh/user_unix.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tailssh/user_windows.go|M +1/−1||改 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/toggle_lx.go|M +1/−1||改 77a6cc696|FIX-08 protocol/tailscale/endpoint.go|
|46 d83f565da|protocol/tailscale/tun_device_unix.go|M +1/−1||离 0b83b66c4 ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tailscale/tun_device_windows.go|M +1/−1||离 c1cc12b3f ≈ea1d4fbac|FIX-08 同路径|
|46 d83f565da|protocol/tun/inbound.go|M +163/−99|RegisterInbound,NewInbound,Start,routeAddressSetPrefixes,JudgeFlow…|改 39545f00a|ARCH-02 同路径|
|46 d83f565da|protocol/tun/redirect_platform_linux.go|A +96/−0|newPlatformAutoRedirect,Start,routeAddressSetFileDescriptor,UpdateRouteAddressSet,Close|改 39545f00a ≈071056b98|ARCH-02 同路径|
|46 d83f565da|protocol/tun/redirect_platform_other.go|A +12/−0|newPlatformAutoRedirect|同 39545f00a ≈071056b98|ARCH-02 同路径|
|46 d83f565da|protocol/wireguard/endpoint.go|M +33/−3|NewEndpoint,Start,InterfaceUpdated,OnDemand,SetKeepIdleConnections…|改 d467a89ef|ARCH-01/FIX-01 同路径|
|46 d83f565da|route/conn.go|M +123/−27|Start,CloseAll,NewConnection,NewPacketConnection,packetConnectionCopy…|改 d8de1e0ba ≈6d4100a29|MEM-05 同路径|
|46 d83f565da|route/flow_tracker.go|M +0/−58|newFlowLogger,AttachFlow,CountForward,CountReverse,FlowEstablished…|改 9feaa2315 ≈3c5858f69|JJB-ARCH-03 同路径|
|46 d83f565da|route/network.go|M +38/−0|AutoRedirectOutputMark,RegisterHostPort,HostPort,RegisterBridgeInterface,BridgeInterfaces…|改 fdc0299d8|JJB-ARCH-03 同路径|
|46 d83f565da|route/process_cache.go|M +7/−6|searchProcessInfo|改 570212580 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|46 d83f565da|route/reference.go|M +57/−8|NewReferenceManager,Start,update,applyKeepIdle|改 729230af1|ARCH-05 同路径|
|46 d83f565da|route/route.go|M +4/−5|routePacketConnection,preMatchFlow|改 878a861e3|JJB-ARCH-03 同路径|
|46 d83f565da|route/rule/rule_default.go|M +10/−0|NewDefaultRule|改 e90e0d07e ≈012bf35a2|JJB-ARCH-03 同路径|
|46 d83f565da|route/rule/rule_dns.go|M +10/−0|NewDefaultDNSRule|改 e90e0d07e ≈012bf35a2|JJB-ARCH-03 同路径|
|46 d83f565da|route/rule/rule_item_cidr.go|M +16/−22|NewIPCIDRItem,NewRawIPCIDRItem|同 290f73792|JJB-ARCH-03 同路径|
|46 d83f565da|route/rule/rule_item_dns_search_domain.go|A +72/−0|NewDNSSearchDomainItem,Start,Match,String|同 e90e0d07e ≈012bf35a2|JJB-ARCH-03 同路径|
|46 d83f565da|route/rule/rule_item_dns_server_address.go|A +78/−0|NewDNSServerAddressItem,Start,Match,String|同 e90e0d07e ≈012bf35a2|JJB-ARCH-03 同路径|
|46 d83f565da|route/rule/rule_item_package_name.go|M +2/−2|NewPackageNameItem|同 570212580 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|46 d83f565da|route/rule/rule_item_package_name_regex.go|M +2/−2|NewPackageNameRegexItem|同 570212580 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|46 d83f565da|route/rule/rule_item_process_name.go|M +5/−2|NewProcessItem|改 570212580 ≈eff903cb0|JJB-ARCH-03 同路径|
|46 d83f565da|route/rule/rule_item_process_path.go|M +3/−6|Match|改 570212580 ≈eff903cb0|JJB-ARCH-03 同路径|
|46 d83f565da|route/rule/rule_item_process_path_regex.go|M +3/−2|NewProcessPathRegexItem|同 570212580 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|46 d83f565da|route/rule/rule_set.go|M +1/−1|extractIPSetFromRule|改 290f73792 ≈9018ba8aa|JJB-ARCH-03 同路径|
|46 d83f565da|route/rule/rule_set_local.go|M +1/−2|reloadFile|改 290f73792 ≈9018ba8aa|JJB-ARCH-03 同路径|
|46 d83f565da|route/rule/rule_set_mmap_ios.go|A +44/−0|mmapRuleSet,writeAndMmapRuleSet|改 290f73792 ≈9018ba8aa|JJB-ARCH-03 同路径|
|46 d83f565da|route/rule/rule_set_mmap_stub.go|A +14/−0|mmapRuleSet|改 290f73792 ≈9018ba8aa|JJB-ARCH-03 同路径|
|46 d83f565da|route/rule/rule_set_remote.go|M +1/−1|loadBytes|改 290f73792 ≈9018ba8aa|JJB-ARCH-03 同路径|
|46 d83f565da|route/splice.go|A +315/−0|unwrapSpliceTarget,spliceClose,spliceConnection,unwrapSpliceSource,takeCached…|改 fdc0299d8 ≈2a32d0a5d|JJB-ARCH-03 同路径|
|46 d83f565da|schema/generator.go|M +26/−12|Describe,FlattenStruct,taggedFieldNode|改 3683a74fc|同路径|
|46 d83f565da|schema/schema.go|M +33/−0|DurationNode,IPAddressNode,IPPrefixNode,IPAddressOrPrefixNode|同 3683a74fc ≈66019b502|同路径|
|46 d83f565da|service/derp/service.go|M +41/−1|NewService,Start|改 c1cc12b3f|同路径|
|46 d83f565da|service/oomkiller/promote.go|M +3/−3|PromoteDraft,draftNotable,promoteDirectory|同 fdc0299d8 ≈ab0e167c1|同路径|
|46 d83f565da|service/oomkiller/recorder.go|M +1/−1|WriteReport|改 fdc0299d8 ≈ab0e167c1|同路径|
|46 d83f565da|service/oomkiller/service.go|M +21/−3|NewService,MemoryPressure,startTimer|同 e8b8d1029|同路径|
|46 d83f565da|service/oomkiller/timer.go|M +112/−15|buildTimerConfig,newAdaptiveTimer,poll,releaseIdleMemory,hasMeaningfulDrop…|改 e8b8d1029|同路径|
|46 d83f565da|service/oomkiller/timer_darwin.go|M +1/−4|releaseMemory|同 e8b8d1029 ≈d4906b8c5|未定位|
|46 d83f565da|service/powerreport/record.go|M +1/−1||同 570212580 ≈e4ae5cc64|同路径|
|46 d83f565da|service/resolved/resolve1.go|M +6/−6|createMetadata,log,logRequest|改 f5e92e18b ≈4a8a55376|同路径|
|46 d83f565da|service/resolved/service.go|M +0/−53|onNetworkUpdate,nameList,avoidDNS|改 75fb8f183 ≈4dac486d5|同路径|
|46 d83f565da|service/resolved/transport.go|M +51/−32|NewTransport,Environment,ServerAddresses,SearchDomains,ExchangeAsync…|同 e90e0d07e|同路径|
|46 d83f565da|service/ssmapi/api.go|M +2/−2|Route|同 7880f4cc8 ≈736f6d227|同路径|
|46 d83f565da|transport/device/device.go|A +206/−0|New,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|改 1b5ff60a4|同路径|
|46 d83f565da|transport/device/stack.go|A +186/−0|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,WaitWriteInboundBuffers…|改 1b5ff60a4|同路径|
|46 d83f565da|transport/device/system.go|A +406/−0|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|改 1b5ff60a4|同路径|
|46 d83f565da|transport/device/system_stack.go|A +129/−0|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|改 1b5ff60a4|同路径|
|46 d83f565da|transport/http/capsule.go|A +446/−0|ReadVarint,DecodeVarint,VarintLen,PutVarint,readDatagramCapsule…|改 7880f4cc8|FIX-06 同路径|
|46 d83f565da|transport/http/client.go|A +424/−0|NewClientWithTLS,NewClient,ResolveVersion,MultiplexEnabled,http3Available…|改 2a32ab3db|FIX-06 同路径|
|46 d83f565da|transport/http/client_h2.go|A +113/−0|acquireHTTP2,connectHTTP2,roundTripHTTP2,connectAndClose|改 7880f4cc8|FIX-06 同路径|
|46 d83f565da|transport/http/client_h2_legacy.go|A +34/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip|离 92934796c ≈fdbdb5cad|FIX-06 同路径|
|46 d83f565da|transport/http/client_h2_wrap.go|A +47/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip,http2RoundTrip…|离 92934796c ≈fdbdb5cad|FIX-06 同路径|
|46 d83f565da|transport/http/client_h3.go|A +325/−0|init,newHTTP3Client,acquire,openStream,DialContext…|改 2a32ab3db|FIX-06 同路径|
|46 d83f565da|transport/http/connect_udp.go|A +103/−0|parseConnectUDPTarget,connectUDPURL,requestIsConnectUDP,serveConnectUDP|改 7880f4cc8|FIX-06 同路径|
|46 d83f565da|transport/http/extended_connect_legacy.go|A +18/−0|init|改 92934796c ≈fdbdb5cad|FIX-06 同路径|
|46 d83f565da|transport/http/extended_connect_wrap_badlinkname.go|A +17/−0|init|改 92934796c ≈fdbdb5cad|FIX-06 transport/http/client.go|
|46 d83f565da|transport/http/extended_connect_wrap_stub.go|A +5/−0||离 92934796c ≈fdbdb5cad|FIX-06 transport/http/client.go|
|46 d83f565da|transport/http/forward.go|A +250/−0|closed,readResponse,closeErr,openUpstream,serveForward…|改 7880f4cc8|FIX-06 同路径|
|46 d83f565da|transport/http/header.go|A +82/−0|〔略〕|同 7880f4cc8 ≈736f6d227|FIX-06 同路径|
|46 d83f565da|transport/http/reader.go|A +65/−0|NewReader,setLimit,cachedConn,Read|同 7880f4cc8 ≈736f6d227|FIX-06 同路径|
|46 d83f565da|transport/http/server.go|A +154/−0|NewServer,ServeConnection,ConfigureTLS,ListenHTTP3,finishConnection|改 7880f4cc8|FIX-06 同路径|
|46 d83f565da|transport/http/server_conn.go|A +180/−0|serve,serveRequest,serveConnect,reject,rejectAndClose…|改 7880f4cc8|FIX-06 同路径|
|46 d83f565da|transport/http/server_h2.go|A +288/−0|isHTTP2Preface,ConnectionState,serveHTTP2,ServeHTTP,serveConnect…|改 7880f4cc8|FIX-06 同路径|
|46 d83f565da|transport/http/server_h3.go|A +109/−0|init,SendDatagram,Close|改 1b5ff60a4 ≈93ac25d89|FIX-06 同路径|
|46 d83f565da|transport/http/stream_conn.go|A +108/−0|Read,Write,wrapError,CloseWrite,Close…|离 7880f4cc8 ≈736f6d227|FIX-06 同路径|
|46 d83f565da|transport/http/tunnel_client.go|A +173/−0|OpenTunnel,openTunnel,openTunnelHTTP1AndClose,openTunnelHTTP1,openTunnelHTTP2…|改 2a32ab3db|FIX-06 同路径|
|46 d83f565da|transport/http/tunnel_server.go|A +160/−0|authenticate,upgradeTunnelHandler,Request,Source,Accept…|改 1b5ff60a4 ≈93ac25d89|FIX-06 同路径|
|46 d83f565da|transport/masque/capsule.go|A +166/−0|Contains,parseAddresses,parseVersion,parseRoutes,appendAddress…|改 1b5ff60a4 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|46 d83f565da|transport/masque/client.go|A +480/−0|NewClient,Start,Close,notifyStateLocked,loop…|改 2a32ab3db|ARCH-03/FIX-07 同路径|
|46 d83f565da|transport/masque/client_h2.go|D +0/−522|ConnectTunnelH2,sendConnect,readLoop,writeData,setErr…|离 2986ea388 ≈8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|46 d83f565da|transport/masque/connectip/capsule.go|D +0/−262|len,parseAddressAssignCapsule,append,parseAddressRequestCapsule,parseAddress…|离 2986ea388 ≈8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|46 d83f565da|transport/masque/connectip/checksum.go|D +0/−27|calculateIPv4Checksum|离 2986ea388 ≈8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|46 d83f565da|transport/masque/connectip/connectip.go|D +0/−493|Error,Is,icmpAdvertisedMTU,NewProxiedConn,AdvertiseRoute…|离 ff50cf20d|ARCH-03/FIX-07 transport/masque/client.go|
|46 d83f565da|transport/masque/connectip/icmp.go|D +0/−80|composeICMPTooLargePacket|离 2986ea388 ≈8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|46 d83f565da|transport/masque/connectip/iprange.go|D +0/−72|rangeToPrefixes,findLargestPrefix,lastIPInPrefix,isAligned|离 2986ea388 ≈8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|46 d83f565da|transport/masque/icmp.go|A +59/−0|packetAddresses,isControlProtocol,decrementHopLimit,buildICMPError|同 1b5ff60a4 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|46 d83f565da|transport/masque/masque.go|D +0/−149|ConnectTunnelH3,dialCONNECTIP,readResponse|离 2986ea388 ≈8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|46 d83f565da|transport/masque/pool.go|A +63/−0|newAddressPool,usable,allocate,release|改 1b5ff60a4 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|46 d83f565da|transport/masque/profile.go|D +0/−171|ProfileCloudflare,ProfileStandard,ParseProfile,PrepareTLSConfig,verifyPinnedCert…|离 2986ea388 ≈8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|46 d83f565da|transport/masque/request.go|D +0/−58|buildConnectIPRequest,advertiseDefaultRoute|离 2986ea388 ≈8bd6f31c8|ARCH-03/FIX-07 transport/masque/client.go|
|46 d83f565da|transport/masque/server.go|A +477/−0|NewServer,NewTunnelRequest,releaseSession,lookup,route…|改 1b5ff60a4|ARCH-03/FIX-07 同路径|
|46 d83f565da|transport/masque/session.go|A +226/−0|newSession,run,loopDatagram,loopCapsule,readDatagramCapsule…|改 accd36a10|ARCH-03/FIX-07 同路径|
|46 d83f565da|transport/masque/template.go|A +237/−0|ParseTemplate,Expand,Match,parseTarget|同 1b5ff60a4 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|46 d83f565da|transport/openconnect/configuration.go|A +37/−0|import|同 1b5ff60a4|同路径|
|46 d83f565da|transport/openconnect/device.go|D +0/−206|NewDevice,SetPacketWriter,writeOutbound,processInboundBuffers,AttachReturn…|离 c1cc12b3f|未定位|
|46 d83f565da|transport/openconnect/device_stack.go|D +0/−378|newStackDevice,Start,UpdateConfiguration,updateAddresses,WriteInboundBuffers…|离 c1cc12b3f|未定位|
|46 d83f565da|transport/openconnect/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 c1cc12b3f ≈ea1d4fbac|未定位|
|46 d83f565da|transport/openconnect/device_system.go|D +0/−356|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 1b5ff60a4 ≈17aa3ddf6|未定位|
|46 d83f565da|transport/openconnect/device_system_stack.go|D +0/−122|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 c1cc12b3f|未定位|
|46 d83f565da|transport/openvpn/configuration.go|A +34/−0||同 1b5ff60a4|同路径|
|46 d83f565da|transport/openvpn/device.go|D +0/−214|NewDevice,SetPacketWriter,writeOutbound,processInboundBuffers,AttachReturn…|离 c1cc12b3f|未定位|
|46 d83f565da|transport/openvpn/device_stack.go|D +0/−387|newStackDevice,Start,UpdateConfiguration,updateAddresses,WriteInboundBuffers…|离 c1cc12b3f|未定位|
|46 d83f565da|transport/openvpn/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 c1cc12b3f ≈ea1d4fbac|未定位|
|46 d83f565da|transport/openvpn/device_system.go|D +0/−377|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 1b5ff60a4 ≈17aa3ddf6|未定位|
|46 d83f565da|transport/openvpn/device_system_stack.go|D +0/−123|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 c1cc12b3f|未定位|
|46 d83f565da|transport/v2raygrpclite/server.go|M +2/−2|ServeHTTP|改 7880f4cc8 ≈736f6d227|同路径|
|46 d83f565da|transport/v2rayhttp/client.go|M +2/−2|NewClient|改 7880f4cc8 ≈736f6d227|同路径|
|46 d83f565da|transport/v2rayhttp/force_close_go127.go|M +1/−1||离 92934796c ≈bc74b2031|同路径|
|46 d83f565da|transport/v2rayhttp/force_close_go127_stub.go|M +1/−1||离 92934796c ≈bc74b2031|同路径|
|46 d83f565da|transport/v2rayhttp/force_close_legacy.go|M +1/−1||离 92934796c ≈bc74b2031|同路径|
|46 d83f565da|transport/v2rayhttp/server.go|M +2/−2|ServeHTTP|改 7880f4cc8 ≈736f6d227|同路径|
|46 d83f565da|transport/v2rayhttpupgrade/client.go|M +2/−2|NewClient|改 7880f4cc8 ≈736f6d227|同路径|
|46 d83f565da|transport/v2rayhttpupgrade/server.go|M +2/−2|ServeHTTP|同 7880f4cc8 ≈736f6d227|同路径|
|46 d83f565da|transport/v2raywebsocket/client.go|M +2/−2|NewClient|改 7880f4cc8 ≈736f6d227|同路径|
|46 d83f565da|transport/v2raywebsocket/server.go|M +2/−2|ServeHTTP|同 7880f4cc8 ≈736f6d227|同路径|
|46 d83f565da|transport/wireguard/connect_deadline_lx.go|M +4/−6|stack,schedule,blackhole,only|离 a5ab1a9b4|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|46 d83f565da|transport/wireguard/device.go|M +28/−6|NewDevice,newStack,deviceAddresses|离 c1cc12b3f|ARCH-01/FIX-01 同路径|
|46 d83f565da|transport/wireguard/device_peer_router.go|A +122/−0|newPeerRouter,setPeers,route,writeUnrouted,close…|离 471910941 ≈79039a22f|ARCH-01/FIX-01 同路径|
|46 d83f565da|transport/wireguard/device_stack.go|M +67/−246|DialContext,bindAddress,Inet6Address,SetDevice,UpstreamPort…|离 c1cc12b3f|ARCH-01/FIX-01 同路径|
|46 d83f565da|transport/wireguard/device_stack_gonet.go|D +0/−85|DialTCPWithBind|离 c1cc12b3f|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|46 d83f565da|transport/wireguard/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 c1cc12b3f ≈ea1d4fbac|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|46 d83f565da|transport/wireguard/device_system.go|M +24/−17|newSystemDevice,Inet6Address,SetDevice,UpstreamPort,Start…|离 0b83b66c4|ARCH-01/FIX-01 同路径|
|46 d83f565da|transport/wireguard/device_system_stack.go|M +50/−196|newSystemStackDevice,SetDevice,Write,Close,writeStack…|离 c1cc12b3f|ARCH-01/FIX-01 同路径|
|46 d83f565da|transport/wireguard/endpoint.go|M +138/−128|NewEndpoint,Initialize,Start,DialContext,ListenPacket…|离 d467a89ef|ARCH-01/FIX-01 同路径|
|46 d83f565da|transport/wireguard/endpoint_lazy_lx.go|M +12/−30|SetNewDeviceFnForTest,newLazyEndpoint,initializeLazy,ListenPacket,SetDevice…|离 c2b9ebd5d|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|46 d83f565da|transport/wireguard/endpoint_quiesce_lx.go|M +17/−21|PauseSeqForTest,QuiesceCountForTest|离 c27c61b77|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|46 d83f565da|transport/wireguard/peer_session_lx.go|M +1/−1|markSessionUp|离 c27c61b77|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|46 d83f565da|transport/wireguard/peer_status_lx.go|M +9/−7|orderPeerStatuses|离 c27c61b77|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|46 d83f565da|transport/wireguard/port.go|M +7/−2|PortMTU,UpstreamPort,WritePackets|离 729230af1|ARCH-01/FIX-01 同路径|
|47 d398d3891|include/masque_removed_lx.go|A +24/−0|registerStubForRemovedMASQUEOutbound|离 52e257f44|ARCH-03/FIX-07 transport/masque/client.go|
|47 d398d3891|include/registry.go|M +1/−0|OutboundRegistry|改 1ec54398d|同路径|
|48 2a32ab3db|option/masque.go|M +3/−2||改 1b5ff60a4|ARCH-03/FIX-07 同路径|
|48 2a32ab3db|option/masque_lx.go|A +29/−0|import,band,const|离 e36f159df|ARCH-03/FIX-07 transport/masque/client.go|
|48 2a32ab3db|protocol/masque/client.go|M +15/−10|NewClientEndpoint|改 cd8a9eec8|ARCH-03/FIX-07 同路径|
|48 2a32ab3db|protocol/masque/warp_lx.go|A +53/−0|applyLXProfile|离 accd36a10|ARCH-03/FIX-07 transport/masque/client.go|
|48 2a32ab3db|transport/http/client.go|M +3/−0|NewClient|改 7880f4cc8|FIX-06 同路径|
|48 2a32ab3db|transport/http/client_h3.go|M +1/−1|newHTTP3Client|改 7880f4cc8|FIX-06 同路径|
|48 2a32ab3db|transport/http/tunnel_client.go|M +2/−2|OpenTunnel,openTunnelHTTP2|改 20723b7c8|FIX-06 同路径|
|48 2a32ab3db|transport/http/tunnel_lx.go|A +70/−0|openTunnelHTTP3,tunnelHeadersHTTP2|离 20723b7c8|FIX-06 transport/http/client.go|
|48 2a32ab3db|transport/masque/client.go|M +8/−5|NewClient,loop,connect,WritePacketBuffers|改 accd36a10|ARCH-03/FIX-07 同路径|
|48 2a32ab3db|transport/masque/client_lx.go|A +62/−0|tunnelProtocol,requestOrApplyAddress,ignoreAddressAssign|改 accd36a10|ARCH-03/FIX-07 transport/masque/client.go|
|49 accd36a10|protocol/masque/warp_lx.go|M +1/−0|applyLXProfile|离 20723b7c8|ARCH-03/FIX-07 transport/masque/client.go|
|49 accd36a10|transport/masque/client.go|M +1/−0|connect|改 1b5ff60a4|ARCH-03/FIX-07 同路径|
|49 accd36a10|transport/masque/client_lx.go|M +25/−0|ignoreAddressAssign,prependContextID,readContextID|改 4802351f7|ARCH-03/FIX-07 transport/masque/client.go|
|49 accd36a10|transport/masque/session.go|M +3/−2|loopCapsule,writePackets|改 1b5ff60a4|ARCH-03/FIX-07 同路径|
|51 d467a89ef|protocol/wireguard/endpoint.go|M +8/−8|Start|改 729230af1|ARCH-01/FIX-01 同路径|
|51 d467a89ef|transport/wireguard/endpoint.go|M +3/−0|Rebuild|离 cb7540bf7|ARCH-01/FIX-01 同路径|
|58 52e257f44|include/masque_removed_lx.go|M +12/−1|UnmarshalJSON,DescribeSchema|离 2986ea388|ARCH-03/FIX-07 transport/masque/client.go|
|60 20723b7c8|protocol/masque/warp_lx.go|M +4/−0|applyLXProfile|离 a14fccf20|ARCH-03/FIX-07 transport/masque/client.go|
|60 20723b7c8|transport/http/tunnel_client.go|M +4/−0|openTunnel|改 1b5ff60a4|FIX-06 同路径|
|60 20723b7c8|transport/http/tunnel_lx.go|M +8/−0|IP,New|离 a14fccf20|FIX-06 transport/http/client.go|
|64 d85cc9bec|common/lxdatagram/decoy.go|M +3/−35|SniffDecoyFromContext,SniffDecoy,IsKernelSocket,IsKernelPacketConn|改 cb7540bf7|未定位|
|64 d85cc9bec|common/lxdatagram/kernel.go|A +82/−0|IsKernelSocket,IsKernelPacketConn,kernelUnder|改 cb7540bf7|未定位|
|64 d85cc9bec|common/lxdatagram/truncate.go|M +1/−7|TruncateReads,isKernelSocket|改 cb7540bf7|未定位|
|64 d85cc9bec|option/lx.go|M +12/−12|DescribeSchema,QUICSniffDecoyOrOff,AWGMasqueradeOrDirect,AWGMasqueradeOrAll,ResolveLX|改 cb7540bf7|未定位|
|64 d85cc9bec|transport/wireguard/handshake_burst_lx.go|M +7/−5|quic_sniff_decoy,socket|改 cb7540bf7|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|67 cb7540bf7|adapter/carrier_lx.go|A +70/−0|ContextWithCarrierRecord,RecordCarrier,ContextWithOutboundType,OutboundTypeFromContext|改 cd8a9eec8 ≈cd8a9eec8|未定位|
|67 cb7540bf7|adapter/chain_lx.go|M +1/−0|ContextWithoutChainHop|改 cd8a9eec8 ≈cd8a9eec8|未定位|
|67 cb7540bf7|adapter/outbound/registry.go|M +1/−0|CreateOutbound|改 cd8a9eec8 ≈cd8a9eec8|同路径|
|67 cb7540bf7|box_lx.go|M +32/−0|applyLXOptions,alignPathMTU,checkSniffDecoyDetourTypes|改 cd8a9eec8 ≈cd8a9eec8|未定位|
|67 cb7540bf7|common/dialer/carrier_lx.go|A +17/−0|recordCarrierLx|改 cd8a9eec8 ≈cd8a9eec8|未定位|
|67 cb7540bf7|common/dialer/detour.go|M +2/−0|DialContext,ListenPacket|改 cd8a9eec8 ≈cd8a9eec8|同路径|
|67 cb7540bf7|common/lxdatagram/decoy.go|M +243/−44|SniffDecoyFromContext,SniffDecoyApplies,SniffDecoyAppliesTo,AWGMasqueradeFromContext,WriteSniffDecoy…|改 cd8a9eec8|未定位|
|67 cb7540bf7|common/lxdatagram/kernel.go|M +3/−4|detour|改 cd8a9eec8|未定位|
|67 cb7540bf7|common/lxdatagram/truncate.go|M +83/−11|Dialer,judgePrevious,Close,Upstream,ReaderReplaceable…|改 cd8a9eec8|未定位|
|67 cb7540bf7|option/lx.go|M +195/−110|validateLXMTUAlignMode,UnmarshalJSON,validate,DescribeSchema,MarshalJSON…|改 cd8a9eec8|未定位|
|67 cb7540bf7|protocol/hysteria2/outbound.go|M +1/−1|NewOutbound|改 cd8a9eec8 ≈cd8a9eec8|同路径|
|67 cb7540bf7|protocol/masque/outbound.go|M +29/−12|NewOutbound,connectH3,connectH3Once,connectH3WithBudget|离 aafe09056|ARCH-03/FIX-07 transport/masque/client.go|
|67 cb7540bf7|protocol/trusttunnel/outbound.go|M +8/−6|NewOutbound|改 cd8a9eec8 ≈cd8a9eec8|FIX-03 同路径|
|67 cb7540bf7|protocol/trusttunnel/sniff_decoy_lx.go|A +37/−0|newSniffDecoyHook,Begin,Context,Dialed,Done|离 cd8a9eec8 ≈cd8a9eec8|FIX-03 transport/trusttunnel/client.go|
|67 cb7540bf7|protocol/tuic/outbound.go|M +1/−1|NewOutbound|改 cd8a9eec8 ≈cd8a9eec8|同路径|
|67 cb7540bf7|transport/trusttunnel/client.go|M +25/−1|NewClient|改 cd8a9eec8 ≈cd8a9eec8|FIX-03 同路径|
|67 cb7540bf7|transport/trusttunnel/client_quic.go|M +36/−5|connectQUIC,connectQUICOnce,close,beginQUICDial,Context…|改 cd8a9eec8 ≈cd8a9eec8|FIX-03 同路径|
|67 cb7540bf7|transport/v2rayxhttp/client.go|M +4/−1|NewClient|改 cd8a9eec8 ≈cd8a9eec8|FIX-02 同路径|
|67 cb7540bf7|transport/v2rayxhttp/http3.go|M +28/−17|http3PathMTUDiscovery,newHTTP3Transport|改 cd8a9eec8 ≈cd8a9eec8|FIX-02 同路径|
|67 cb7540bf7|transport/v2rayxhttp/http3_stub.go|M +2/−1|newHTTP3Transport|改 cd8a9eec8 ≈cd8a9eec8|FIX-02 同路径|
|67 cb7540bf7|transport/wireguard/client_bind.go|M +15/−12|connect,PathIsKernel,Path|离 cd8a9eec8 ≈cd8a9eec8|ARCH-01/FIX-01 同路径|
|67 cb7540bf7|transport/wireguard/endpoint.go|M +7/−7|Start|离 cd8a9eec8 ≈cd8a9eec8|ARCH-01/FIX-01 同路径|
|67 cb7540bf7|transport/wireguard/handshake_burst_lx.go|M +28/−40|newHandshakeBurstFilter|改 cd8a9eec8|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|69 cd8a9eec8|adapter/carrier_lx.go|A +70/−0|ContextWithCarrierRecord,RecordCarrier,ContextWithOutboundType,OutboundTypeFromContext|改 c2c0b5aff ≈cb7540bf7|未定位|
|69 cd8a9eec8|adapter/chain_lx.go|M +1/−0|ContextWithoutChainHop|改 c2c0b5aff ≈cb7540bf7|未定位|
|69 cd8a9eec8|adapter/outbound/registry.go|M +1/−0|CreateOutbound|改 9eea56364 ≈cb7540bf7|同路径|
|69 cd8a9eec8|box_lx.go|M +32/−0|applyLXOptions,alignPathMTU,checkSniffDecoyDetourTypes|改 c2c0b5aff ≈cb7540bf7|未定位|
|69 cd8a9eec8|common/dialer/carrier_lx.go|A +17/−0|recordCarrierLx|改 c2c0b5aff ≈cb7540bf7|未定位|
|69 cd8a9eec8|common/dialer/detour.go|M +2/−0|DialContext,ListenPacket|改 9eea56364 ≈cb7540bf7|同路径|
|69 cd8a9eec8|common/lxdatagram/decoy.go|M +242/−75|SniffDecoyFromContext,SniffDecoyApplies,SniffDecoy,SniffDecoyAppliesTo,WriteSniffDecoy…|改 c2c0b5aff|未定位|
|69 cd8a9eec8|common/lxdatagram/kernel.go|A +81/−0|IsKernelSocket,IsKernelPacketConn,kernelUnder|改 c2c0b5aff|未定位|
|69 cd8a9eec8|common/lxdatagram/truncate.go|M +84/−18|TruncateReads,isKernelSocket,Dialer,judgePrevious,Close…|改 c2c0b5aff|未定位|
|69 cd8a9eec8|option/lx.go|M +195/−110|validateLXMTUAlignMode,UnmarshalJSON,validate,DescribeSchema,MarshalJSON…|改 a7d2564ed|未定位|
|69 cd8a9eec8|protocol/hysteria2/outbound.go|M +1/−1|NewOutbound|改 9eea56364 ≈cb7540bf7|同路径|
|69 cd8a9eec8|protocol/masque/client.go|M +2/−0|NewClientEndpoint|改 1b5ff60a4|ARCH-03/FIX-07 同路径|
|69 cd8a9eec8|protocol/trusttunnel/outbound.go|M +8/−6|NewOutbound|改 c2c0b5aff ≈cb7540bf7|FIX-03 同路径|
|69 cd8a9eec8|protocol/trusttunnel/sniff_decoy_lx.go|A +37/−0|newSniffDecoyHook,Begin,Context,Dialed,Done|离 c2c0b5aff ≈cb7540bf7|FIX-03 transport/trusttunnel/client.go|
|69 cd8a9eec8|protocol/tuic/outbound.go|M +1/−1|NewOutbound|改 9eea56364 ≈cb7540bf7|同路径|
|69 cd8a9eec8|transport/trusttunnel/client.go|M +25/−1|NewClient|改 c2c0b5aff ≈cb7540bf7|FIX-03 同路径|
|69 cd8a9eec8|transport/trusttunnel/client_quic.go|M +36/−5|connectQUIC,connectQUICOnce,close,beginQUICDial,Context…|改 c2c0b5aff ≈cb7540bf7|FIX-03 同路径|
|69 cd8a9eec8|transport/v2rayxhttp/client.go|M +4/−1|NewClient|改 c2c0b5aff ≈cb7540bf7|FIX-02 同路径|
|69 cd8a9eec8|transport/v2rayxhttp/http3.go|M +28/−17|http3PathMTUDiscovery,newHTTP3Transport|改 c2c0b5aff ≈cb7540bf7|FIX-02 同路径|
|69 cd8a9eec8|transport/v2rayxhttp/http3_stub.go|M +2/−1|newHTTP3Transport|改 c2c0b5aff ≈cb7540bf7|FIX-02 同路径|
|69 cd8a9eec8|transport/wireguard/client_bind.go|M +15/−12|connect,PathIsKernel,Path|离 9eea56364 ≈cb7540bf7|ARCH-01/FIX-01 同路径|
|69 cd8a9eec8|transport/wireguard/endpoint.go|M +7/−7|Start|离 729230af1 ≈cb7540bf7|ARCH-01/FIX-01 同路径|
|69 cd8a9eec8|transport/wireguard/handshake_burst_lx.go|M +28/−38|newHandshakeBurstFilter|改 c2c0b5aff|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|70 ba66efcc8|common/interrupt/sing_packet_conn_lx.go|D +0/−44|NewSingPacketConn,Close,ReaderReplaceable,WriterReplaceable,Upstream|离 bd49f6dfa ≈bd49f6dfa|未定位|
|71 f5e92e18b|common/process/searcher_linux.go|M +1/−0|buildProcessPaths|改 570212580 ≈7536c99e8|同路径|
|71 f5e92e18b|service/resolved/resolve1.go|M +1/−1|createMetadata|改 570212580 ≈7536c99e8|同路径|
|75 878a861e3|protocol/dns/handle.go|M +0/−2|NewDNSPacketConnection|改 9f10c8c6f ≈7536c99e8|JJB-ARCH-05 同路径|
|75 878a861e3|route/route.go|M +4/−5|routeConnection,routePacketConnection|改 bb9fdd5cf|JJB-ARCH-03 同路径|
|77 7a9660846|dns/router.go|M +12/−2|recordReverseMapping|改 9f10c8c6f ≈7536c99e8|JJB-ARCH-05 同路径|
|79 bb9fdd5cf|route/route.go|M +2/−13|registerInterrupt|改 47e898a26|JJB-ARCH-03 同路径|
|80 47e898a26|route/route.go|M +2/−0|routeConnection,routePacketConnection|改 075fc22f2|JJB-ARCH-03 同路径|
|81 d8de1e0ba|route/conn.go|M +1/−1|NewPacketConnection|改 fdc0299d8 ≈7536c99e8|MEM-05 同路径|
|83 6a8ad0938|protocol/tailscale/endpoint.go|M +24/−2|start,postStart|改 729230af1 ≈7536c99e8|FIX-08 同路径|
|91 ddf3d10b1|common/dialer/resolve.go|M +20/−10|DialContext,ListenPacketWithDestination|改 9f10c8c6f ≈7536c99e8|同路径|
|91 ddf3d10b1|protocol/direct/outbound.go|M +23/−7|RegisterOutbound,NewOutbound,ListenPacket,ListenPacketWithDestination|改 f82c724b3|同路径|
|92 f82c724b3|protocol/direct/outbound.go|M +11/−5|ListenPacketWithDestination,ListenSerialNetworkPacket|改 586b48065|同路径|
|95 f98970010|common/dialer/default.go|M +7/−2|NewDefault|改 758708747|同路径|
|95 f98970010|common/listener/listener.go|M +11/−0|Close,bindInterfaceFunc|改 e3ca1835a|同路径|
|95 f98970010|common/listener/listener_tcp.go|M +1/−2|ListenTCP|改 e3ca1835a|同路径|
|95 f98970010|common/listener/listener_udp.go|M +3/−4|ListenUDPWithConfig,DialContext,ListenPacket|改 e3ca1835a|同路径|
|96 e3ca1835a|common/listener/listener.go|M +54/−0|Start,bindInterfaceFunc,followBindInterface|改 9f10c8c6f|同路径|
|96 e3ca1835a|common/listener/listener_tcp.go|M +10/−2|ListenTCP|同 9f10c8c6f|同路径|
|96 e3ca1835a|common/listener/listener_udp.go|M +7/−1|ListenUDP,ListenUDPWithConfig|改 fdc0299d8|同路径|
|97 586b48065|protocol/direct/outbound.go|M +6/−1|fetchMyAddresses|改 9f10c8c6f|同路径|
|98 758708747|common/dialer/default.go|M +25/−2|NewDefault,DialContext,isLinkScoped,DialParallelInterface|改 570212580|同路径|
|98 758708747|common/dialer/default_parallel_interface.go|M +26/−26|dialParallelInterface,dialParallelInterfaceFastFallback,dialInterface|改 9f10c8c6f ≈7536c99e8|同路径|
|100 0b83b66c4|protocol/bridge/backend_linux.go|M +1/−1|batchReadLoop|改 d7324e482 ≈7536c99e8|同路径|
|100 0b83b66c4|protocol/tailscale/tun_device_unix.go|M +0/−4|Read|离 c1cc12b3f ≈7536c99e8|FIX-08 同路径|
|100 0b83b66c4|transport/wireguard/device_system.go|M +0/−3|Read|离 c1cc12b3f ≈7536c99e8|ARCH-01/FIX-01 同路径|
|111 aac7dabaa|option/acme.go|M +5/−5||同 df93115b0 ≈1cf53eb4b|同路径|
|111 aac7dabaa|option/hysteria.go|M +1/−1||同 df93115b0 ≈1cf53eb4b|同路径|
|111 aac7dabaa|option/hysteria2.go|M +9/−9||同 df93115b0 ≈1cf53eb4b|同路径|
|111 aac7dabaa|option/openvpn.go|M +20/−20||改 729230af1 ≈1cf53eb4b|同路径|
|111 aac7dabaa|option/route.go|M +1/−1||改 df93115b0 ≈1cf53eb4b|同路径|
|111 aac7dabaa|option/ssh.go|M +1/−1||同 df93115b0 ≈1cf53eb4b|同路径|
|111 aac7dabaa|option/tailscale.go|M +1/−1||改 729230af1 ≈1cf53eb4b|FIX-08 同路径|
|111 aac7dabaa|option/tls.go|M +48/−48|ReplaceInboundTLSOptions|改 b8026930e ≈1cf53eb4b|同路径|
|111 aac7dabaa|option/types.go|M +17/−0|UnmarshalJSONContext,DescribeSchema|同 df93115b0 ≈1cf53eb4b|同路径|
|111 aac7dabaa|option/wireguard.go|M +7/−7||改 729230af1 ≈1cf53eb4b|ARCH-01/FIX-01 同路径|
|112 39545f00a|adapter/platform.go|M +17/−0|UsePlatformAutoRedirect,CreateAutoRedirect,Close,UpdateRouteAddressSet|改 570212580 ≈071056b98|同路径|
|112 39545f00a|common/srs/binary.go|M +4/−4|readDefaultRule,writeDefaultRule|改 290f73792 ≈071056b98|同路径|
|112 39545f00a|common/srs/ip_cidr.go|M +41/−2|readPrefix,ReadPrefix,writePrefix,WritePrefix,WriteRouteAddressSet…|同 f3bf0b59c ≈071056b98|同路径|
|112 39545f00a|daemon/instance.go|M +1/−1|newInstance|改 f3bf0b59c ≈071056b98|MEM-07 同路径|
|112 39545f00a|experimental/boxdd/platform_linux.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 f3bf0b59c ≈071056b98|同路径|
|112 39545f00a|experimental/boxdd/platform_windows.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 f3bf0b59c ≈071056b98|同路径|
|112 39545f00a|experimental/libbox/config.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 f3bf0b59c ≈071056b98|MEM-07 同路径|
|112 39545f00a|experimental/libbox/platform.go|M +14/−0|UsePlatformAutoRedirect,CreateAutoRedirect,JudgeFlow,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 570212580 ≈071056b98|MEM-07 同路径|
|112 39545f00a|experimental/libbox/redirect.go|A +121/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 d7324e482 ≈071056b98|MEM-07 同路径|
|112 39545f00a|experimental/libbox/redirect_linux.go|A +153/−0|NewAutoRedirectService,Close,UpdateRouteAddressSet,JudgeFlow,NewConnectionEx…|改 4c3635942 ≈071056b98|MEM-07 同路径|
|112 39545f00a|experimental/libbox/redirect_stub.go|A +9/−0|NewAutoRedirectService|改 f3bf0b59c ≈071056b98|MEM-07 同路径|
|112 39545f00a|experimental/libbox/service.go|M +74/−0|Close,UsePlatformAutoRedirect,CreateAutoRedirect,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 570212580 ≈071056b98|MEM-07 同路径|
|112 39545f00a|option/tun.go|M +1/−0||改 fdc0299d8 ≈071056b98|同路径|
|112 39545f00a|protocol/tun/inbound.go|M +128/−95|RegisterInbound,NewInbound,Start,routeAddressSetPrefixes,JudgeFlow…|改 fdc0299d8 ≈ea106ba86|ARCH-02 同路径|
|112 39545f00a|protocol/tun/redirect_platform_linux.go|A +96/−0|newPlatformAutoRedirect,Start,routeAddressSetFileDescriptor,UpdateRouteAddressSet,Close|改 a13dbe1f7 ≈071056b98|ARCH-02 同路径|
|112 39545f00a|protocol/tun/redirect_platform_other.go|A +12/−0|newPlatformAutoRedirect|同 f3bf0b59c ≈071056b98|ARCH-02 同路径|
|113 4234d4cc8|protocol/anytls/client_metadata.go|D +0/−64|sessionClientOf,rewriteClientMetadata|离 e6e78f75e ≈0797627d7|未定位|
|113 4234d4cc8|protocol/anytls/inbound.go|M +11/−9|NewInbound|改 e6e78f75e ≈0797627d7|同路径|
|113 4234d4cc8|protocol/anytls/outbound.go|M +15/−38|NewOutbound,Start,createProxy,DialContext|改 31aacbfb4 ≈0797627d7|同路径|
|114 290f73792|common/ipset/set.go|A +149/−0|FromIPSet,FromRanges,Ranges4,Ranges6,Contains…|改 b678b4e73 ≈9018ba8aa|同路径|
|114 290f73792|common/srs/binary.go|M +86/−46|Read,Write,readRule,writeRule,readDefaultRule…|改 ed6c1689e ≈9018ba8aa|同路径|
|114 290f73792|common/srs/ip_set.go|M +63/−38|readIPSet,readIPSetAddr,writeIPSet,writeIPSetAddr|同 b678b4e73 ≈9018ba8aa|同路径|
|114 290f73792|common/srs/mmap.go|A +403/−0|writeMatcher,writeAdGuardMatcher,writeIPSet,WriteMmap,size…|同 b678b4e73 ≈9018ba8aa|同路径|
|114 290f73792|common/srs/mmap_stub.go|A +13/−0|mmapFile|同 b678b4e73 ≈9018ba8aa|同路径|
|114 290f73792|common/srs/mmap_unix.go|A +20/−0|mmapFile|同 b678b4e73 ≈9018ba8aa|同路径|
|114 290f73792|option/rule_set.go|M +3/−4||改 3683a74fc ≈9018ba8aa|同路径|
|114 290f73792|route/rule/rule_item_cidr.go|M +4/−3|NewIPCIDRItem,NewRawIPCIDRItem|改 ed6c1689e ≈9018ba8aa|JJB-ARCH-03 同路径|
|114 290f73792|route/rule/rule_set.go|M +1/−1|extractIPSetFromRule|改 b678b4e73 ≈9018ba8aa|JJB-ARCH-03 同路径|
|114 290f73792|route/rule/rule_set_local.go|M +1/−2|reloadFile|改 b678b4e73 ≈9018ba8aa|JJB-ARCH-03 同路径|
|114 290f73792|route/rule/rule_set_mmap_ios.go|A +44/−0|mmapRuleSet,writeAndMmapRuleSet|改 b678b4e73 ≈9018ba8aa|JJB-ARCH-03 同路径|
|114 290f73792|route/rule/rule_set_mmap_stub.go|A +14/−0|mmapRuleSet|改 b678b4e73 ≈9018ba8aa|JJB-ARCH-03 同路径|
|114 290f73792|route/rule/rule_set_remote.go|M +1/−1|loadBytes|改 b678b4e73 ≈9018ba8aa|JJB-ARCH-03 同路径|
|115 e8b8d1029|adapter/experimental.go|M +1/−0|Flush|同 5a79bf7c9 ≈d4906b8c5|同路径|
|115 e8b8d1029|constant/timeout.go|M +14/−15||改 5a79bf7c9 ≈1831b0e29|同路径|
|115 e8b8d1029|dns/transport/fakeip/store.go|M +1/−4|Create|改 b6dc339eb ≈ce3073cd4|FIX-04 同路径|
|115 e8b8d1029|experimental/cachefile/cache.go|M +74/−57|New,Start,startCacheCleanup,start,resetDB|改 9eea56364 ≈ce3073cd4|JJB-ARCH-07 同路径|
|115 e8b8d1029|experimental/cachefile/dns_cache.go|M +44/−91|StoreDNS,LoadDNSCache,queueDNSCacheSave,flushPendingDNSCache,flushPendingDNSCacheWith…|改 5a79bf7c9 ≈d4906b8c5|JJB-ARCH-07 同路径|
|115 e8b8d1029|experimental/cachefile/fakeip.go|M +99/−89|FakeIPMetadata,putFakeIPMetadata,queueFakeIP,putFakeIP,FakeIPLoad…|改 b6dc339eb ≈ce3073cd4|JJB-ARCH-07 同路径|
|115 e8b8d1029|experimental/cachefile/pending.go|A +152/−0|newPendingWrites,enqueueLocked,loopFlush,Flush,writePending…|改 5a79bf7c9 ≈ce3073cd4|JJB-ARCH-07 同路径|
|115 e8b8d1029|experimental/cachefile/rdrc.go|M +29/−67|RDRCTimeout,LoadRDRC,queueRDRC|改 5a79bf7c9 ≈ce3073cd4|JJB-ARCH-07 同路径|
|115 e8b8d1029|option/experimental.go|M +16/−8|import|改 5a79bf7c9 ≈d4906b8c5|同路径|
|115 e8b8d1029|service/oomkiller/service.go|M +1/−1|startTimer|改 fdc0299d8 ≈d4906b8c5|同路径|
|115 e8b8d1029|service/oomkiller/timer.go|M +12/−3|newAdaptiveTimer,poll,belowTrigger,releaseMemory|改 fdc0299d8 ≈d4906b8c5|同路径|
|115 e8b8d1029|service/oomkiller/timer_darwin.go|M +1/−4|releaseMemory|同 5a79bf7c9 ≈d4906b8c5|未定位|
|116 31aacbfb4|protocol/anytls/outbound.go|M +13/−1|RegisterOutbound,MultiplexEnabled,InterfaceUpdated,CloseIdleConnections|改 729230af1 ≈cd7b85f4f|同路径|
|117 729230af1|adapter/endpoint.go|M +6/−0|OnDemand,SetKeepIdleConnections|改 805852a33 ≈8d035c948|同路径|
|117 729230af1|common/urltest/urltest.go|M +2/−0|URLTest|改 805852a33 ≈8d035c948|同路径|
|117 729230af1|option/openconnect.go|M +1/−0||同 805852a33 ≈8d035c948|同路径|
|117 729230af1|option/openvpn.go|M +1/−0||改 df93115b0 ≈8d035c948|同路径|
|117 729230af1|option/tailscale.go|M +1/−0||改 1ec54398d ≈8d035c948|FIX-08 同路径|
|117 729230af1|option/wireguard.go|M +1/−0||改 df93115b0 ≈8d035c948|ARCH-01/FIX-01 同路径|
|117 729230af1|protocol/anytls/outbound.go|M +5/−1|InterfaceUpdated,SetKeepIdleConnections|改 9eea56364 ≈8d035c948|同路径|
|117 729230af1|protocol/openconnect/client.go|M +58/−4|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 c1cc12b3f ≈8d035c948|同路径|
|117 729230af1|protocol/openvpn/client.go|M +58/−4|NewClientEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 c1cc12b3f ≈8d035c948|同路径|
|117 729230af1|protocol/tailscale/endpoint.go|M +150/−0|NewEndpoint,postStart,watchState,InterfaceUpdated,OnDemand…|改 c1cc12b3f ≈8d035c948|FIX-08 同路径|
|117 729230af1|protocol/tailscale/port.go|M +1/−0|WritePackets|改 c1cc12b3f ≈8d035c948|FIX-08 同路径|
|117 729230af1|protocol/wireguard/endpoint.go|M +11/−0|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections|改 c1cc12b3f ≈8d035c948|ARCH-01/FIX-01 同路径|
|117 729230af1|route/reference.go|M +62/−8|NewReferenceManager,Start,update,applyKeepIdle|改 a875fe93f ≈8d035c948|ARCH-05 同路径|
|117 729230af1|transport/wireguard/endpoint.go|M +65/−14|Start,DialContext,ListenPacket,SetIdle,resume…|离 c1cc12b3f ≈ce4f96db8|ARCH-01/FIX-01 同路径|
|117 729230af1|transport/wireguard/port.go|M +2/−1|PortMTU|离 1b5ff60a4 ≈8d035c948|ARCH-01/FIX-01 同路径|
|118 570212580|adapter/platform.go|M +5/−5||改 f3bf0b59c ≈e4ae5cc64|同路径|
|118 570212580|common/dialer/default.go|M +2/−2|dialAttribution|改 fdc0299d8 ≈e4ae5cc64|同路径|
|118 570212580|common/process/searcher_darwin_shared.go|M +33/−22|find,parseDarwinConnectionEntry|同 808543952 ≈e4ae5cc64|同路径|
|118 570212580|common/process/searcher_linux.go|M +2/−2|FindProcessInfo|改 d9e14409f ≈e4ae5cc64|同路径|
|118 570212580|common/process/searcher_windows.go|M +35/−4|Close,getServiceDLLPath|改 bc3345f04 ≈e4ae5cc64|同路径|
|118 570212580|daemon/started_service.go|M +4/−2|buildConnectionProto|改 808543952 ≈e4ae5cc64|MEM-07 同路径|
|118 570212580|experimental/clashapi/connections.go|M +4/−4|MarshalJSON|同 808543952 ≈e4ae5cc64|同路径|
|118 570212580|experimental/libbox/connection_owner_darwin.go|M +5/−2|FindConnectionOwner|改 808543952 ≈e4ae5cc64|MEM-07 同路径|
|118 570212580|experimental/libbox/oom_report.go|M +4/−4|buildOOMConnection|改 808543952 ≈e4ae5cc64|MEM-07 同路径|
|118 570212580|experimental/libbox/platform.go|M +9/−0|SetProcessPaths,ProcessPaths|改 e90e0d07e ≈e4ae5cc64|MEM-07 同路径|
|118 570212580|experimental/libbox/service.go|M +8/−4|FindConnectionOwner|改 e90e0d07e ≈e4ae5cc64|MEM-07 同路径|
|118 570212580|route/process_cache.go|M +7/−6|searchProcessInfo|改 808543952 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|118 570212580|route/rule/rule_item_package_name.go|M +2/−2|NewPackageNameItem|同 808543952 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|118 570212580|route/rule/rule_item_package_name_regex.go|M +2/−2|NewPackageNameRegexItem|同 808543952 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|118 570212580|route/rule/rule_item_process_name.go|M +5/−2|NewProcessItem|改 808543952 ≈eff903cb0|JJB-ARCH-03 同路径|
|118 570212580|route/rule/rule_item_process_path.go|M +3/−6|Match|改 808543952 ≈eff903cb0|JJB-ARCH-03 同路径|
|118 570212580|route/rule/rule_item_process_path_regex.go|M +3/−2|NewProcessPathRegexItem|同 808543952 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|118 570212580|service/powerreport/record.go|M +1/−1||同 808543952 ≈e4ae5cc64|同路径|
|118 570212580|service/resolved/resolve1.go|M +6/−6|createMetadata,log,logRequest|改 9f10c8c6f ≈e4ae5cc64|同路径|
|119 d9e14409f|common/process/searcher_linux.go|M +20/−15|FindProcessInfo,resolveSocketByNetlink,findProcessPath,findProcessPaths,buildProcessPaths|改 9f10c8c6f ≈c896a3dfa|同路径|
|120 a875fe93f|route/reference.go|M +0/−5|update|改 a7d2564ed ≈9e81e3361|ARCH-05 同路径|
|121 fdc0299d8|adapter/network.go|M +1/−0|ReleaseMemory|改 d7324e482 ≈ab0e167c1|同路径|
|121 fdc0299d8|common/dialer/default.go|M +15/−12|NewDefault|改 9f10c8c6f ≈ab0e167c1|同路径|
|121 fdc0299d8|common/listener/listener_udp.go|M +1/−0|DialContext|改 9f10c8c6f ≈1f18ded09|同路径|
|121 fdc0299d8|common/listener/socket_buffer_bsd.go|A +20/−0|import,OnceValue,SysctlUint32,sbreserve|同 eda056283 ≈ab0e167c1|同路径|
|121 fdc0299d8|common/listener/socket_buffer_other.go|A +11/−0|UDPSocketBufferSize|同 eda056283 ≈ab0e167c1|同路径|
|121 fdc0299d8|constant/network.go|M +2/−0||同 eda056283 ≈ab0e167c1|同路径|
|121 fdc0299d8|experimental/deprecated/constants.go|M +10/−0||改 2d6b038ce ≈ab0e167c1|同路径|
|121 fdc0299d8|experimental/libbox/setup.go|M +1/−1|ReloadSetupOptions|改 eda056283 ≈ab0e167c1|MEM-07 同路径|
|121 fdc0299d8|option/tun.go|M +3/−1||改 f3bf0b59c ≈ab0e167c1|同路径|
|121 fdc0299d8|protocol/tun/inbound.go|M +27/−3|NewInbound,Start|改 1ec54398d ≈ab0e167c1|ARCH-02 同路径|
|121 fdc0299d8|route/conn.go|M +123/−27|Start,CloseAll,NewConnection,NewPacketConnection,packetConnectionCopy…|改 9f10c8c6f ≈6d4100a29|MEM-05 同路径|
|121 fdc0299d8|route/network.go|M +10/−0|FlushSystemDNSCache,ReleaseMemory|改 d7324e482 ≈ab0e167c1|JJB-ARCH-03 同路径|
|121 fdc0299d8|route/splice.go|A +321/−0|unwrapSpliceTarget,spliceClose,spliceConnection,unwrapSpliceSource,takeCached…|同 9f10c8c6f ≈ab0e167c1|JJB-ARCH-03 同路径|
|121 fdc0299d8|service/oomkiller/promote.go|M +3/−3|PromoteDraft,draftNotable,promoteDirectory|同 eda056283 ≈ab0e167c1|同路径|
|121 fdc0299d8|service/oomkiller/recorder.go|M +1/−1|WriteReport|改 eda056283 ≈ab0e167c1|同路径|
|121 fdc0299d8|service/oomkiller/service.go|M +13/−3|NewService,MemoryPressure,startTimer|改 c1cc12b3f ≈ab0e167c1|同路径|
|121 fdc0299d8|service/oomkiller/timer.go|M +101/−13|buildTimerConfig,newAdaptiveTimer,poll,releaseIdleMemory,hasMeaningfulDrop…|改 5a79bf7c9 ≈ab0e167c1|同路径|
|122 c1cc12b3f|include/openconnect_stub.go|M +0/−3||同 bb3e3b132 ≈ea1d4fbac|同路径|
|122 c1cc12b3f|include/openvpn_stub.go|M +0/−6||同 bb3e3b132 ≈ea1d4fbac|同路径|
|122 c1cc12b3f|protocol/openconnect/client.go|M +12/−10|NewEndpoint,Start|改 1b5ff60a4 ≈ea1d4fbac|同路径|
|122 c1cc12b3f|protocol/openvpn/client.go|M +12/−10|NewClientEndpoint,Start|改 1b5ff60a4 ≈ea1d4fbac|同路径|
|122 c1cc12b3f|protocol/openvpn/server.go|M +12/−9|NewServerEndpoint,validateServerTopology,Start|改 1b5ff60a4 ≈ea1d4fbac|同路径|
|122 c1cc12b3f|protocol/tailscale/certificate.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/certificate_provider.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/dns_transport.go|M +1/−1||改 e90e0d07e ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/endpoint.go|M +32/−139|NewEndpoint,Start,postStart,DialContext,listenPacketWithAddress…|改 1ec54398d ≈383b046cb|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/hostinfo_tvos.go|M +1/−1||离 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/ping.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/port.go|M +1/−1||改 1ec54398d ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/status.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/taildrop.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/taildrop_send.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tailssh/recording.go|M +1/−1||离 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tailssh/server.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tailssh/server_helper_unix.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tailssh/server_helper_windows.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tailssh/session.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tailssh/session_android.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tailssh/session_ios.go|M +1/−1||同 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tailssh/session_platform.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tailssh/session_unix.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tailssh/session_windows.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tailssh/switch_user_linux.go|M +1/−1||同 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tailssh/switch_user_other.go|M +1/−1||同 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tailssh/user.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tailssh/user_android.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tailssh/user_unix.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tailssh/user_windows.go|M +1/−1||改 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tun_device_unix.go|M +1/−1||离 9f10c8c6f ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/tailscale/tun_device_windows.go|M +1/−1||离 bb3e3b132 ≈ea1d4fbac|FIX-08 同路径|
|122 c1cc12b3f|protocol/wireguard/endpoint.go|M +5/−1|NewEndpoint,Start|改 1ec54398d ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|122 c1cc12b3f|service/derp/service.go|M +1/−1||改 1ec54398d ≈ea1d4fbac|同路径|
|122 c1cc12b3f|service/oomkiller/service.go|M +8/−0|NewService,MemoryPressure|改 5a79bf7c9 ≈ea1d4fbac|同路径|
|122 c1cc12b3f|transport/openconnect/device.go|M +31/−17|NewDevice,newStack|离 1b5ff60a4 ≈383b046cb|未定位|
|122 c1cc12b3f|transport/openconnect/device_stack.go|M +44/−269|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 1b5ff60a4 ≈ea1d4fbac|未定位|
|122 c1cc12b3f|transport/openconnect/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 bb3e3b132 ≈ea1d4fbac|未定位|
|122 c1cc12b3f|transport/openconnect/device_system_stack.go|M +1/−7|newSystemStackDevice|离 1b5ff60a4 ≈383b046cb|未定位|
|122 c1cc12b3f|transport/openvpn/device.go|M +31/−17|NewDevice,newStack|离 1b5ff60a4 ≈383b046cb|未定位|
|122 c1cc12b3f|transport/openvpn/device_stack.go|M +41/−266|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 1b5ff60a4 ≈ea1d4fbac|未定位|
|122 c1cc12b3f|transport/openvpn/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 bb3e3b132 ≈ea1d4fbac|未定位|
|122 c1cc12b3f|transport/openvpn/device_system_stack.go|M +1/−7|newSystemStackDevice|离 1b5ff60a4 ≈383b046cb|未定位|
|122 c1cc12b3f|transport/wireguard/device.go|M +26/−5|NewDevice,newStack,deviceAddresses|离 471910941 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|122 c1cc12b3f|transport/wireguard/device_stack.go|M +58/−239|DialContext,bindAddress,SetDevice,File,Read…|离 471910941 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|122 c1cc12b3f|transport/wireguard/device_stack_gonet.go|D +0/−79|DialTCPWithBind|离 bb3e3b132 ≈f312124af|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|122 c1cc12b3f|transport/wireguard/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 bb3e3b132 ≈ea1d4fbac|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|122 c1cc12b3f|transport/wireguard/device_system.go|M +1/−16|newSystemDevice|离 471910941 ≈383b046cb|ARCH-01/FIX-01 同路径|
|122 c1cc12b3f|transport/wireguard/device_system_stack.go|M +68/−192|newSystemStackDevice,Write,Close,writeStack,isLocalDestination…|离 471910941 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|122 c1cc12b3f|transport/wireguard/endpoint.go|M +17/−11|NewEndpoint,Initialize,Close|离 307a9ba81 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|123 1ec54398d|adapter/router.go|M +4/−8|JudgeFlow|改 9feaa2315 ≈3adaf962a|同路径|
|123 1ec54398d|cmd/sing-box/cmd_generate_tailcat.go|A +42/−0|init,generateTailcatKey|同 bcb605417 ≈0dc59c075|同路径|
|123 1ec54398d|constant/proxy.go|M +3/−0|ProxyDisplayName|改 1b5ff60a4 ≈0dc59c075|同路径|
|123 1ec54398d|include/registry.go|M +2/−0|InboundRegistry,OutboundRegistry|改 1b5ff60a4 ≈0dc59c075|同路径|
|123 1ec54398d|include/tailscale.go|M +10/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 bcb605417 ≈0dc59c075|FIX-08 同路径|
|123 1ec54398d|include/tailscale_stub.go|M +14/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 bcb605417 ≈0dc59c075|FIX-08 同路径|
|123 1ec54398d|option/tailcat.go|A +74/−0|MarshalJSON,UnmarshalJSON,DescribeSchema|改 bcb605417 ≈0dc59c075|同路径|
|123 1ec54398d|option/tailscale.go|M +2/−0||改 df93115b0 ≈0dc59c075|FIX-08 同路径|
|123 1ec54398d|protocol/openconnect/endpoint.go|M +1/−1|judgeOpenConnectFlow|改 9feaa2315 ≈3adaf962a|同路径|
|123 1ec54398d|protocol/openvpn/endpoint.go|M +1/−1|judgeOpenVPNFlow|改 9feaa2315 ≈4b95aeefe|同路径|
|123 1ec54398d|protocol/tailscale/endpoint.go|M +13/−135|Start,start,listenPacket,postStart|改 307a9ba81 ≈0dc59c075|FIX-08 同路径|
|123 1ec54398d|protocol/tailscale/port.go|M +1/−1|JudgeFlow|改 1b5ff60a4 ≈3adaf962a|FIX-08 同路径|
|123 1ec54398d|protocol/tailscale/system_binding.go|A +149/−0|newSystemBinding,hooks,watch|离 9f10c8c6f ≈0dc59c075|FIX-08 同路径|
|123 1ec54398d|protocol/tailscale/tailcat_derp.go|A +171/−0|newTailcatDERP,start,resolve,fetchMap,staleOr…|改 3cd77ab49 ≈0dc59c075|FIX-08 同路径|
|123 1ec54398d|protocol/tailscale/tailcat_disco.go|A +101/−0|isTailcatMeowPacket,isTailcatMeowedPacket,encodeTailcatMeowPing,encodeTailcatMeowed,parseTailcatMeowPing…|离 bcb605417 ≈0dc59c075|FIX-08 同路径|
|123 1ec54398d|protocol/tailscale/tailcat_inbound.go|A +248/−0|RegisterTailcatInbound,NewTailcatInbound,PublicKey,UserPublicKeys,References…|改 9f10c8c6f ≈d9e9e216f|FIX-08 同路径|
|123 1ec54398d|protocol/tailscale/tailcat_key.go|A +74/−0|NewTailcatPrivateKey,TailcatPublicKey,TailcatDiscoPrivateKey,DecodeTailcatKey,EncodeTailcatKey…|改 bcb605417 ≈0dc59c075|FIX-08 同路径|
|123 1ec54398d|protocol/tailscale/tailcat_node.go|A +639/−0|newTailcatNode,buildFilter,start,close,selfNode…|改 9f10c8c6f ≈0dc59c075|FIX-08 同路径|
|123 1ec54398d|protocol/tailscale/tailcat_outbound.go|A +438/−0|RegisterTailcatOutbound,NewTailcatOutbound,Start,closeNodeLocked,acquire…|改 9f10c8c6f ≈0dc59c075|FIX-08 同路径|
|123 1ec54398d|protocol/tun/inbound.go|M +1/−1|JudgeFlow|改 0acfbb23a ≈c07264ab1|ARCH-02 同路径|
|123 1ec54398d|protocol/wireguard/endpoint.go|M +1/−1|JudgeFlow|改 075fc22f2 ≈3adaf962a|ARCH-01/FIX-01 同路径|
|123 1ec54398d|service/derp/service.go|M +40/−0|NewService,Start|改 bb3e3b132 ≈0dc59c075|同路径|
|125 bc3345f04|common/process/searcher_windows.go|M +1/−1|Close|改 808543952 ≈0b0b9e884|同路径|
|126 3683a74fc|option/rule.go|M +2/−2||改 ed6c1689e ≈66019b502|同路径|
|126 3683a74fc|option/rule_dns.go|M +2/−2||改 ed6c1689e ≈66019b502|同路径|
|126 3683a74fc|option/rule_set.go|M +2/−2||改 ed6c1689e ≈66019b502|同路径|
|126 3683a74fc|schema/generator.go|M +33/−14|Describe,FlattenStruct,taggedFieldNode|改 ed6c1689e ≈66019b502|同路径|
|126 3683a74fc|schema/schema.go|M +33/−0|DurationNode,IPAddressNode,IPPrefixNode,IPAddressOrPrefixNode|同 8c69b7b96 ≈66019b502|同路径|
|127 f15590247|common/sniff/dns.go|M +65/−19|StreamDomainNameQuery,DomainNameQuery,verifyDNSQueryHeader|同 6409f3e84 ≈55167590a|同路径|
|128 0acfbb23a|protocol/tun/inbound.go|M +3/−0|routeAddressSetPrefixes|改 d7324e482 ≈18faa1fe5|ARCH-02 同路径|
|129 7880f4cc8|common/badhttp/badhttp.go|A +36/−0|ReadRequest,URLSetPath,ParseBasicAuth,SourceAddress,ForwardedSource|改 f30cfe8db ≈736f6d227|同路径|
|129 7880f4cc8|common/httpclient/http3_transport.go|M +20/−15|newHTTP3RoundTripper,markH3Broken,NewQUICConfig|改 f30cfe8db ≈736f6d227|ARCH-06 同路径|
|129 7880f4cc8|common/sniff/http.go|M +2/−2|ReadRequest,NewReader|改 dfc220429 ≈736f6d227|同路径|
|129 7880f4cc8|dns/transport/https.go|M +2/−2|NewHTTPS|改 f30cfe8db ≈736f6d227|FIX-04 同路径|
|129 7880f4cc8|dns/transport/quic/http3.go|M +2/−2|NewHTTP3|改 f30cfe8db ≈736f6d227|FIX-04 同路径|
|129 7880f4cc8|include/quic.go|M +1/−0||改 1b5ff60a4 ≈736f6d227|同路径|
|129 7880f4cc8|option/http.go|M +54/−17|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext,unmarshalHTTPClientVersionOptions,unmarshalHTTPVersionOptions…|改 f30cfe8db ≈736f6d227|同路径|
|129 7880f4cc8|option/simple.go|M +85/−3|Versions,MarshalJSON,UnmarshalJSONContext,DescribeSchema|改 f30cfe8db ≈736f6d227|同路径|
|129 7880f4cc8|protocol/http/inbound.go|M +80/−19|NewInbound,Start,startHTTP3,NewConnection|改 1b5ff60a4 ≈868bd4428|FIX-06 同路径|
|129 7880f4cc8|protocol/http/outbound.go|M +99/−16|RegisterOutbound,NewOutbound,MultiplexEnabled,InterfaceUpdated,Start|改 1b5ff60a4 ≈f30cfe8db|FIX-06 同路径|
|129 7880f4cc8|protocol/http/quic/inbound_init.go|A +111/−0|init,SendDatagram,Close|离 1b5ff60a4 ≈736f6d227|FIX-06 transport/http/forward.go|
|129 7880f4cc8|protocol/hysteria2/realm.go|M +2/−2|NewRealmService|改 f30cfe8db ≈736f6d227|同路径|
|129 7880f4cc8|protocol/mixed/inbound.go|M +31/−19|NewInbound,Start,newConnection|改 f30cfe8db ≈868bd4428|同路径|
|129 7880f4cc8|protocol/naive/inbound.go|M +3/−3|ServeHTTP|改 f30cfe8db ≈736f6d227|同路径|
|129 7880f4cc8|service/ssmapi/api.go|M +2/−2|Route|同 f30cfe8db ≈736f6d227|同路径|
|129 7880f4cc8|transport/http/capsule.go|A +402/−0|readVarint,decodeVarint,varintLen,putVarint,readDatagramCapsule…|改 1b5ff60a4 ≈736f6d227|FIX-06 同路径|
|129 7880f4cc8|transport/http/client.go|A +403/−0|NewClient,ResolveVersion,MultiplexEnabled,http3Available,markHTTP3Broken…|改 1b5ff60a4 ≈736f6d227|FIX-06 同路径|
|129 7880f4cc8|transport/http/client_h2.go|A +127/−0|acquireHTTP2,connectHTTP2,roundTripHTTP2,connectAndClose|改 1b5ff60a4 ≈736f6d227|FIX-06 同路径|
|129 7880f4cc8|transport/http/client_h3.go|A +331/−0|init,newHTTP3Client,acquire,openStream,DialContext…|改 1b5ff60a4 ≈736f6d227|FIX-06 同路径|
|129 7880f4cc8|transport/http/connect_udp.go|A +178/−0|parseConnectUDPTarget,connectUDPURL,requestIsConnectUDP,serveConnectUDP,connectUDPHTTP1…|改 1b5ff60a4 ≈736f6d227|FIX-06 同路径|
|129 7880f4cc8|transport/http/extended_connect.go|A +14/−0|init|离 92934796c ≈736f6d227|FIX-06 transport/http/client.go|
|129 7880f4cc8|transport/http/forward.go|A +250/−0|closed,readResponse,closeErr,openUpstream,serveForward…|改 1b5ff60a4 ≈736f6d227|FIX-06 同路径|
|129 7880f4cc8|transport/http/header.go|A +82/−0|〔略〕|同 f30cfe8db ≈736f6d227|FIX-06 同路径|
|129 7880f4cc8|transport/http/reader.go|A +65/−0|NewReader,setLimit,cachedConn,Read|同 f30cfe8db ≈736f6d227|FIX-06 同路径|
|129 7880f4cc8|transport/http/server.go|A +124/−0|NewServer,ServeConnection,HTTP3Handler,finishConnection|改 1b5ff60a4 ≈736f6d227|FIX-06 同路径|
|129 7880f4cc8|transport/http/server_conn.go|A +173/−0|serve,serveRequest,serveConnect,reject,rejectAndClose…|改 1b5ff60a4 ≈736f6d227|FIX-06 同路径|
|129 7880f4cc8|transport/http/server_h2.go|A +277/−0|isHTTP2Preface,ConnectionState,serveHTTP2,ServeHTTP,serveConnect…|改 1b5ff60a4 ≈736f6d227|FIX-06 同路径|
|129 7880f4cc8|transport/http/stream_conn.go|A +108/−0|Read,Write,wrapError,CloseWrite,Close…|离 f30cfe8db ≈736f6d227|FIX-06 同路径|
|129 7880f4cc8|transport/v2raygrpclite/server.go|M +2/−2|ServeHTTP|改 f30cfe8db ≈736f6d227|同路径|
|129 7880f4cc8|transport/v2rayhttp/client.go|M +2/−2|NewClient|改 f30cfe8db ≈736f6d227|同路径|
|129 7880f4cc8|transport/v2rayhttp/server.go|M +2/−2|ServeHTTP|改 f30cfe8db ≈736f6d227|同路径|
|129 7880f4cc8|transport/v2rayhttpupgrade/client.go|M +2/−2|NewClient|改 f30cfe8db ≈736f6d227|同路径|
|129 7880f4cc8|transport/v2rayhttpupgrade/server.go|M +2/−2|ServeHTTP|同 f30cfe8db ≈736f6d227|同路径|
|129 7880f4cc8|transport/v2raywebsocket/client.go|M +2/−2|NewClient|改 f30cfe8db ≈736f6d227|同路径|
|129 7880f4cc8|transport/v2raywebsocket/server.go|M +2/−2|ServeHTTP|同 f30cfe8db ≈736f6d227|同路径|
|130 b6dc339eb|adapter/fakeip.go|M +0/−1||改 cf061a806 ≈6af55741a|同路径|
|130 b6dc339eb|dns/transport/fakeip/memory.go|M +0/−3|FakeIPSaveMetadata,FakeIPSaveMetadataAsync|改 cf061a806 ≈6af55741a|FIX-04 同路径|
|130 b6dc339eb|dns/transport/fakeip/store.go|M +42/−24|broadcastAddress,nextAddress,Create|改 5a79bf7c9 ≈6af55741a|FIX-04 同路径|
|130 b6dc339eb|experimental/cachefile/fakeip.go|M +12/−18|FakeIPMetadata,FakeIPSaveMetadataAsync,FakeIPStoreAsync,queueFakeIP,putFakeIP…|改 5a79bf7c9 ≈6af55741a|JJB-ARCH-07 同路径|
|131 1b5ff60a4|constant/proxy.go|M +6/−0|ProxyDisplayName|改 bcb605417 ≈93ac25d89|同路径|
|131 1b5ff60a4|include/quic.go|M +0/−1||同 f30cfe8db ≈93ac25d89|同路径|
|131 1b5ff60a4|include/registry.go|M +2/−0|EndpointRegistry|改 bcb605417 ≈93ac25d89|同路径|
|131 1b5ff60a4|option/masque.go|A +121/−0|ResolvedVersion,MarshalJSON,UnmarshalJSONContext,DescribeSchema,Versions|改 3dde0fd05 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|131 1b5ff60a4|protocol/http/inbound.go|M +3/−23|NewInbound,Start|改 f30cfe8db ≈93ac25d89|FIX-06 同路径|
|131 1b5ff60a4|protocol/http/outbound.go|M +2/−48|NewOutbound|改 9eea56364 ≈3dde0fd05|FIX-06 同路径|
|131 1b5ff60a4|protocol/http/quic/inbound_init.go|D +0/−111|init,SendDatagram,Close|离 f30cfe8db ≈93ac25d89|FIX-06 transport/http/forward.go|
|131 1b5ff60a4|protocol/masque/client.go|A +374/−0|NewClientEndpoint,Start,UpdateConfiguration,WriteInboundBuffers,InterfaceUpdated…|改 307a9ba81 ≈3dde0fd05|ARCH-03/FIX-07 同路径|
|131 1b5ff60a4|protocol/masque/endpoint.go|A +122/−0|RegisterEndpoint,newDeviceOptions,newConnection,newPacketConnection,newDNSPacket…|改 471910941 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|131 1b5ff60a4|protocol/masque/server.go|A +325/−0|NewServerEndpoint,resolve,Start,NewConnection,WriteInboundBuffers…|改 471910941 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|131 1b5ff60a4|protocol/openconnect/client.go|M +14/−11|NewEndpoint,handleTunnelConfiguration,Start|改 307a9ba81 ≈93ac25d89|同路径|
|131 1b5ff60a4|protocol/openvpn/client.go|M +18/−11|NewClientEndpoint,handleTunnelConfiguration,Start|改 307a9ba81 ≈93ac25d89|同路径|
|131 1b5ff60a4|protocol/openvpn/server.go|M +14/−12|NewServerEndpoint,Start,writeRouteMisses|改 471910941 ≈93ac25d89|同路径|
|131 1b5ff60a4|protocol/tailscale/port.go|M +1/−1|WritePackets|改 075fc22f2 ≈93ac25d89|FIX-08 同路径|
|131 1b5ff60a4|transport/device/device.go|A +194/−0|New,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|改 471910941 ≈93ac25d89|同路径|
|131 1b5ff60a4|transport/device/stack.go|A +148/−0|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|改 471910941 ≈93ac25d89|同路径|
|131 1b5ff60a4|transport/device/system.go|A +375/−0|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|改 471910941 ≈17aa3ddf6|同路径|
|131 1b5ff60a4|transport/device/system_stack.go|A +116/−0|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|改 471910941 ≈93ac25d89|同路径|
|131 1b5ff60a4|transport/http/capsule.go|M +39/−26|readVarint,ReadVarint,decodeVarint,DecodeVarint,varintLen…|改 471910941 ≈93ac25d89|FIX-06 同路径|
|131 1b5ff60a4|transport/http/client.go|M +92/−72|NewClientWithTLS,NewClient,ResetConnections,connect,buildRequestHeader…|改 92934796c ≈3dde0fd05|FIX-06 同路径|
|131 1b5ff60a4|transport/http/client_h2.go|M +1/−10|connectHTTP2,roundTripHTTP2|改 92934796c ≈93ac25d89|FIX-06 同路径|
|131 1b5ff60a4|transport/http/client_h3.go|M +13/−19|newHTTP3Client,openStream,DialContext,ListenPacket,OpenTunnel…|改 f30cfe8db ≈93ac25d89|FIX-06 同路径|
|131 1b5ff60a4|transport/http/connect_udp.go|M +3/−78|parseConnectUDPTarget,connectUDPURL,serveConnectUDP,connectUDPHTTP1,connectUDPHTTP2…|改 f30cfe8db ≈93ac25d89|FIX-06 同路径|
|131 1b5ff60a4|transport/http/forward.go|M +2/−2|serveForward|改 f30cfe8db ≈93ac25d89|FIX-06 同路径|
|131 1b5ff60a4|transport/http/server.go|M +33/−3|NewServer,ServeConnection,HTTP3Handler,ConfigureTLS,ListenHTTP3|改 f30cfe8db ≈93ac25d89|FIX-06 同路径|
|131 1b5ff60a4|transport/http/server_conn.go|M +28/−21|serveRequest,serveConnect,reject,rejectAndClose,writeReject|改 f30cfe8db ≈93ac25d89|FIX-06 同路径|
|131 1b5ff60a4|transport/http/server_h2.go|M +28/−17|ServeHTTP|改 3cd77ab49 ≈93ac25d89|FIX-06 同路径|
|131 1b5ff60a4|transport/http/server_h3.go|A +109/−0|init,SendDatagram,Close|改 3dde0fd05 ≈93ac25d89|FIX-06 同路径|
|131 1b5ff60a4|transport/http/tunnel_client.go|A +170/−0|OpenTunnel,openTunnel,openTunnelHTTP1AndClose,openTunnelHTTP1,openTunnelHTTP2…|改 92934796c ≈93ac25d89|FIX-06 同路径|
|131 1b5ff60a4|transport/http/tunnel_server.go|A +160/−0|authenticate,upgradeTunnelHandler,Request,Source,Accept…|改 3dde0fd05 ≈93ac25d89|FIX-06 同路径|
|131 1b5ff60a4|transport/masque/capsule.go|A +166/−0|Contains,parseAddresses,parseVersion,parseRoutes,appendAddress…|改 3dde0fd05 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|131 1b5ff60a4|transport/masque/client.go|A +478/−0|NewClient,Start,Close,notifyStateLocked,loop…|改 471910941 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|131 1b5ff60a4|transport/masque/icmp.go|A +59/−0|packetAddresses,isControlProtocol,decrementHopLimit,buildICMPError|同 3dde0fd05 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|131 1b5ff60a4|transport/masque/pool.go|A +63/−0|newAddressPool,usable,allocate,release|改 3dde0fd05 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|131 1b5ff60a4|transport/masque/server.go|A +432/−0|NewServer,NewTunnelRequest,releaseSession,lookup,Contains…|改 471910941 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|131 1b5ff60a4|transport/masque/session.go|A +249/−0|newSession,run,loopDatagram,loopSend,loopCapsule…|改 471910941 ≈17aa3ddf6|ARCH-03/FIX-07 同路径|
|131 1b5ff60a4|transport/masque/template.go|A +237/−0|ParseTemplate,Expand,Match,parseTarget|同 3dde0fd05 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|131 1b5ff60a4|transport/openconnect/configuration.go|A +42/−0|import,const|改 471910941 ≈93ac25d89|同路径|
|131 1b5ff60a4|transport/openconnect/device.go|D +0/−220|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离 bb3e3b132 ≈93ac25d89|未定位|
|131 1b5ff60a4|transport/openconnect/device_stack.go|D +0/−147|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离 bb3e3b132 ≈93ac25d89|未定位|
|131 1b5ff60a4|transport/openconnect/device_system.go|D +0/−356|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 3dde0fd05 ≈17aa3ddf6|未定位|
|131 1b5ff60a4|transport/openconnect/device_system_stack.go|D +0/−116|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 bb3e3b132 ≈93ac25d89|未定位|
|131 1b5ff60a4|transport/openvpn/configuration.go|A +37/−0|const|改 471910941 ≈93ac25d89|同路径|
|131 1b5ff60a4|transport/openvpn/device.go|D +0/−228|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离 bb3e3b132 ≈93ac25d89|未定位|
|131 1b5ff60a4|transport/openvpn/device_stack.go|D +0/−156|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离 bb3e3b132 ≈93ac25d89|未定位|
|131 1b5ff60a4|transport/openvpn/device_system.go|D +0/−377|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 3dde0fd05 ≈17aa3ddf6|未定位|
|131 1b5ff60a4|transport/openvpn/device_system_stack.go|D +0/−117|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 bb3e3b132 ≈93ac25d89|未定位|
|131 1b5ff60a4|transport/wireguard/port.go|M +1/−1|WritePackets|离 075fc22f2 ≈93ac25d89|ARCH-01/FIX-01 同路径|
|132 b8026930e|common/httpclient/apple_transport_darwin.go|M +73/−40|verifyApplePinnedPublicKeySHA256,splitApplePinnedHashes,box_apple_http_verify_public_key_sha256,verifyApplePinnedCertificate,box_apple_http_verify_pinned_certificate…|改 72815f8ab ≈d1979042c|ARCH-06 同路径|
|132 b8026930e|common/httpclient/apple_transport_darwin.h|M +7/−3||同 72815f8ab ≈d1979042c|ARCH-06 同路径|
|132 b8026930e|common/tls/apple_client_platform.go|M +2/−2|ClientHandshake|同 72815f8ab ≈d1979042c|LXPORT-04 同路径|
|132 b8026930e|common/tls/std_client.go|M +20/−14|newSTDClient,verifyConnection,VerifyPublicKeySHA256,VerifyPinnedCertificate|改 af9e2af9d ≈5935461bf|LXPORT-04 同路径|
|132 b8026930e|common/tls/std_server.go|M +8/−3|NewSTDServer|改 72815f8ab ≈5935461bf|LXPORT-04 同路径|
|132 b8026930e|common/tls/system_client.go|M +2/−2|ValidateSystemTLSOptions|改 af9e2af9d ≈d1979042c|LXPORT-04 同路径|
|132 b8026930e|common/tls/system_client_engine.go|M +4/−1|clone,newSystemTLSConfig|改 72815f8ab ≈d1979042c|LXPORT-04 同路径|
|132 b8026930e|common/tls/utls_client.go|M +3/−3|newUTLSClient|改 af9e2af9d ≈d1979042c|LXPORT-04 同路径|
|132 b8026930e|common/tls/windows_client.go|M +2/−2|ClientHandshake|改 72815f8ab ≈d1979042c|LXPORT-04 同路径|
|132 b8026930e|option/tls.go|M +2/−0||改 af9e2af9d ≈d1979042c|同路径|
|133 92934796c|transport/http/client.go|M +1/−0|New|改 f30cfe8db ≈fdbdb5cad|FIX-06 同路径|
|133 92934796c|transport/http/client_h2.go|M +5/−10|acquireHTTP2,roundTripHTTP2|改 f30cfe8db ≈fdbdb5cad|FIX-06 同路径|
|133 92934796c|transport/http/client_h2_legacy.go|A +34/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip|离 40f41693e ≈fdbdb5cad|FIX-06 同路径|
|133 92934796c|transport/http/client_h2_wrap.go|A +47/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip,http2RoundTrip…|离 40f41693e ≈fdbdb5cad|FIX-06 同路径|
|133 92934796c|transport/http/extended_connect.go|D +0/−14|init|离 f30cfe8db ≈fdbdb5cad|FIX-06 transport/http/client.go|
|133 92934796c|transport/http/extended_connect_legacy.go|A +18/−0|init|改 40f41693e ≈fdbdb5cad|FIX-06 同路径|
|133 92934796c|transport/http/extended_connect_wrap_badlinkname.go|A +17/−0|init|改 40f41693e ≈fdbdb5cad|FIX-06 transport/http/client.go|
|133 92934796c|transport/http/extended_connect_wrap_stub.go|A +5/−0||离 40f41693e ≈fdbdb5cad|FIX-06 transport/http/client.go|
|133 92934796c|transport/http/tunnel_client.go|M +4/−1|openTunnel|改 3dde0fd05 ≈fdbdb5cad|FIX-06 同路径|
|133 92934796c|transport/v2rayhttp/force_close_go127.go|M +1/−1||离 40f41693e ≈bc74b2031|同路径|
|133 92934796c|transport/v2rayhttp/force_close_go127_stub.go|M +1/−1||离 40f41693e ≈bc74b2031|同路径|
|133 92934796c|transport/v2rayhttp/force_close_legacy.go|M +1/−1||离 40f41693e ≈bc74b2031|同路径|
|135 d7324e482|adapter/network.go|M +2/−0|RegisterBridgeInterface,BridgeInterfaces|改 e90e0d07e ≈3b5ae7770|同路径|
|135 d7324e482|experimental/libbox/redirect.go|M +3/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 f3bf0b59c ≈3b5ae7770|MEM-07 同路径|
|135 d7324e482|protocol/bridge/backend_linux.go|M +49/−99|newBackend,Start,start,startPlatform,batchReadLoop…|改 9f10c8c6f ≈3b5ae7770|同路径|
|135 d7324e482|protocol/bridge/netfilter_linux.go|M +149/−21|cleanupBridgeIptablesTable,setupBridgeFamily,removeBridgeFamily,bridgeFamilyRoute,bridgeFamilyRules…|改 2a8116efc ≈3b5ae7770|同路径|
|135 d7324e482|protocol/bridge/service_linux.go|M +23/−66|start,syncEgressFamilyLocked,Close|改 2a8116efc ≈3b5ae7770|同路径|
|135 d7324e482|protocol/tun/inbound.go|M +1/−0|Start|改 9feaa2315 ≈3b5ae7770|ARCH-02 同路径|
|135 d7324e482|route/network.go|M +16/−0|AutoRedirectOutputMark,RegisterBridgeInterface,BridgeInterfaces|改 9feaa2315 ≈3b5ae7770|JJB-ARCH-03 同路径|
|136 ed6c1689e|cmd/internal/tun_bench/main.go|D +0/−284|main,main0,runTests,testOnce,Write|离 d93be091a ≈83780b4a1|未定位|
|136 ed6c1689e|cmd/sing-box/cmd_geoip_export.go|M +9/−2|geoipExport|改 d93be091a ≈83780b4a1|同路径|
|136 ed6c1689e|common/srs/binary.go|M +9/−15|readDefaultRule,writeRuleItemUint16,writeRuleItemCIDR|改 3cd77ab49 ≈83780b4a1|同路径|
|136 ed6c1689e|option/rule.go|M +2/−2||改 e90e0d07e ≈83780b4a1|同路径|
|136 ed6c1689e|option/rule_dns.go|M +2/−2||改 e90e0d07e ≈83780b4a1|同路径|
|136 ed6c1689e|option/rule_set.go|M +2/−2||改 b678b4e73 ≈83780b4a1|同路径|
|136 ed6c1689e|route/rule/rule_item_cidr.go|M +12/−19|NewIPCIDRItem|同 b678b4e73 ≈83780b4a1|JJB-ARCH-03 同路径|
|136 ed6c1689e|schema/generator.go|M +8/−13|FlattenStruct,taggedFieldNode|改 8c69b7b96 ≈83780b4a1|同路径|
|137 e90e0d07e|adapter/dns.go|M +6/−0|ServerAddresses,SearchDomains|改 f2816c258 ≈012bf35a2|同路径|
|137 e90e0d07e|adapter/network.go|M +6/−5|NormalizeWIFIBSSID|改 9feaa2315 ≈012bf35a2|同路径|
|137 e90e0d07e|dns/transport/dhcp/dhcp.go|M +41/−6|RegisterTransport,Reset,ServerAddresses,SearchDomains,exchangeCold…|改 d27f4b9f5 ≈012bf35a2|FIX-04 同路径|
|137 e90e0d07e|dns/transport/local/local.go|M +18/−0|PreferredDomain,ServerAddresses,SearchDomains|改 75fb8f183 ≈012bf35a2|FIX-04 同路径|
|137 e90e0d07e|dns/transport/local/local_resolved.go|M +2/−0|ServerAddresses|改 d27f4b9f5 ≈012bf35a2|FIX-04 同路径|
|137 e90e0d07e|dns/transport/local/local_resolved_linux.go|M +14/−4|Environment,ServerAddresses,createResolvedServerSet|改 d27f4b9f5 ≈012bf35a2|FIX-04 同路径|
|137 e90e0d07e|experimental/libbox/dns.go|M +30/−0|PreferredDomain,ServerAddresses,SearchDomains|改 d27f4b9f5 ≈012bf35a2|MEM-07 同路径|
|137 e90e0d07e|experimental/libbox/platform.go|M +5/−4||改 f3bf0b59c ≈012bf35a2|MEM-07 同路径|
|137 e90e0d07e|experimental/libbox/service.go|M +3/−2|NetworkInterfaces|改 f3bf0b59c ≈012bf35a2|MEM-07 同路径|
|137 e90e0d07e|option/rule.go|M +2/−0||改 8c69b7b96 ≈012bf35a2|同路径|
|137 e90e0d07e|option/rule_dns.go|M +2/−0||改 8c69b7b96 ≈012bf35a2|同路径|
|137 e90e0d07e|protocol/openconnect/dns_transport.go|M +22/−0|Start,updateConfiguration,Reset,ServerAddresses,SearchDomains…|改 d27f4b9f5 ≈012bf35a2|同路径|
|137 e90e0d07e|protocol/openvpn/dns_transport.go|M +24/−0|Start,updateResolvers,failResolverUpdate,Raw,ServerAddresses…|改 d27f4b9f5 ≈012bf35a2|同路径|
|137 e90e0d07e|protocol/tailscale/dns_transport.go|M +29/−0|Start,updateDNSServers,Raw,ServerAddresses,SearchDomains…|改 bb3e3b132 ≈012bf35a2|FIX-08 同路径|
|137 e90e0d07e|route/rule/rule_default.go|M +10/−0|NewDefaultRule|改 d27f4b9f5 ≈012bf35a2|JJB-ARCH-03 同路径|
|137 e90e0d07e|route/rule/rule_dns.go|M +10/−0|NewDefaultDNSRule|改 d27f4b9f5 ≈012bf35a2|JJB-ARCH-03 同路径|
|137 e90e0d07e|route/rule/rule_item_dns_search_domain.go|A +72/−0|NewDNSSearchDomainItem,Start,Match,String|同 d27f4b9f5 ≈012bf35a2|JJB-ARCH-03 同路径|
|137 e90e0d07e|route/rule/rule_item_dns_server_address.go|A +78/−0|NewDNSServerAddressItem,Start,Match,String|同 d27f4b9f5 ≈012bf35a2|JJB-ARCH-03 同路径|
|137 e90e0d07e|service/resolved/transport.go|M +42/−0|Environment,ServerAddresses,SearchDomains|改 75fb8f183 ≈012bf35a2|同路径|
|138 307a9ba81|protocol/masque/client.go|M +3/−1|OnDemand|改 471910941 ≈42566a5bf|ARCH-03/FIX-07 同路径|
|138 307a9ba81|protocol/openconnect/client.go|M +3/−1|OnDemand|改 471910941 ≈42566a5bf|同路径|
|138 307a9ba81|protocol/openvpn/client.go|M +3/−1|OnDemand|改 471910941 ≈42566a5bf|同路径|
|138 307a9ba81|protocol/tailscale/endpoint.go|M +9/−3|SetKeepIdleConnections,awaitRunning|改 9f10c8c6f ≈42566a5bf|FIX-08 同路径|
|138 307a9ba81|transport/wireguard/endpoint.go|M +1/−1|SetIdle|离 471910941 ≈42566a5bf|ARCH-01/FIX-01 同路径|
|140 471910941|protocol/bridge/backend_darwin.go|M +15/−23|WritePackets,batchReadLoop|改 2bebcb1d1 ≈79039a22f|同路径|
|140 471910941|protocol/masque/client.go|M +5/−1|WriteInboundBuffers,FrontHeadroom,WritePackets|改 075fc22f2 ≈79039a22f|ARCH-03/FIX-07 同路径|
|140 471910941|protocol/masque/endpoint.go|M +14/−14|newDeviceOptions|改 9feaa2315 ≈79039a22f|ARCH-03/FIX-07 同路径|
|140 471910941|protocol/masque/server.go|M +15/−1|NewServerEndpoint,WriteInboundBuffers,FrontHeadroom,NewOutboundQueue,WritePackets|改 075fc22f2 ≈79039a22f|ARCH-03/FIX-07 同路径|
|140 471910941|protocol/openconnect/client.go|M +15/−14|NewEndpoint|改 075fc22f2 ≈79039a22f|同路径|
|140 471910941|protocol/openvpn/client.go|M +19/−15|NewClientEndpoint,buildClientDataChannelOptions|改 075fc22f2 ≈79039a22f|同路径|
|140 471910941|protocol/openvpn/server.go|M +40/−30|NewServerEndpoint,Start,buildServerOptions,buildStaticKeyServerOptions,WritePackets…|改 075fc22f2 ≈79039a22f|同路径|
|140 471910941|transport/device/device.go|M +38/−28|newStack,processInboundBuffers,DetachReturn,ReturnPath,FrontHeadroom|改 075fc22f2 ≈79039a22f|同路径|
|140 471910941|transport/device/stack.go|M +15/−5|PortMTU,NewOutboundQueue|改 075fc22f2 ≈79039a22f|同路径|
|140 471910941|transport/device/system.go|M +32/−25|newSystemDevice,readLoop,readLoopLinux,blockIPv6Enabled,FrontHeadroom|改 075fc22f2 ≈79039a22f|同路径|
|140 471910941|transport/device/system_stack.go|M +5/−0|packetDestination,NewOutboundQueue|改 0c343d88b ≈79039a22f|同路径|
|140 471910941|transport/http/capsule.go|M +31/−0|WriteDatagramCapsule,WriteDatagramCapsules|改 f30cfe8db ≈79039a22f|FIX-06 同路径|
|140 471910941|transport/masque/client.go|M +12/−11|connect,WritePacketBuffers,handlePacket,handlePacketTooBig|改 0c343d88b ≈79039a22f|ARCH-03/FIX-07 同路径|
|140 471910941|transport/masque/server.go|M +62/−18|NewTunnelRequest,releaseSession,lookup,route,RouteOutbound…|改 0c343d88b ≈79039a22f|ARCH-03/FIX-07 同路径|
|140 471910941|transport/masque/session.go|M +53/−76|newSession,run,loopDatagram,loopSend,readDatagramCapsule…|改 3dde0fd05 ≈65ac37e8f|ARCH-03/FIX-07 同路径|
|140 471910941|transport/openconnect/configuration.go|M +1/−6||同 3dde0fd05 ≈79039a22f|同路径|
|140 471910941|transport/openvpn/configuration.go|M +1/−4||同 3dde0fd05 ≈79039a22f|同路径|
|140 471910941|transport/wireguard/device.go|M +1/−1|SetDevice|离 075fc22f2 ≈79039a22f|ARCH-01/FIX-01 同路径|
|140 471910941|transport/wireguard/device_peer_router.go|A +122/−0|newPeerRouter,setPeers,route,writeUnrouted,close…|离 2bebcb1d1 ≈79039a22f|ARCH-01/FIX-01 同路径|
|140 471910941|transport/wireguard/device_stack.go|M +15/−10|newStackDevice,Inet6Address,SetDevice,File,Write…|离 075fc22f2 ≈79039a22f|ARCH-01/FIX-01 同路径|
|140 471910941|transport/wireguard/device_system.go|M +1/−1|Inet6Address,SetDevice|离 075fc22f2 ≈79039a22f|ARCH-01/FIX-01 同路径|
|140 471910941|transport/wireguard/device_system_stack.go|M +13/−35|newSystemStackDevice,SetDevice,Write,isLocalDestination,inputPackets|离 bb3e3b132 ≈79039a22f|ARCH-01/FIX-01 同路径|
|140 471910941|transport/wireguard/endpoint.go|M +16/−13|NewEndpoint,Start|离 846d1cb71 ≈79039a22f|ARCH-01/FIX-01 同路径|
|141 3cd77ab49|common/srs/binary.go|M +9/−2|writeRule,writeDefaultRule,writeLogicalRule|改 f3bf0b59c ≈367438220|同路径|
|141 3cd77ab49|protocol/tailscale/tailcat_derp.go|M +12/−2|resolve|改 bcb605417 ≈367438220|FIX-08 同路径|
|141 3cd77ab49|transport/http/server_h2.go|M +2/−2|serveForward|改 f30cfe8db ≈367438220|FIX-06 同路径|
|143 075fc22f2|common/kernelports/pool.go|A +47/−0|ranges,PortSelectorRanges,ExpandSelectorRanges,Contains,ReleaseSelector|同 4464491bc ≈dbc7a42e7|同路径|
|143 075fc22f2|common/kernelports/pool_darwin.go|A +17/−0|ephemeralRange|同 4464491bc ≈dbc7a42e7|同路径|
|143 075fc22f2|common/kernelports/pool_linux.go|A +29/−0|ephemeralRange|同 4464491bc ≈dbc7a42e7|同路径|
|143 075fc22f2|common/kernelports/pool_unix.go|A +87/−0|New,Acquire,ReserveSelector,Close|同 4464491bc ≈dbc7a42e7|同路径|
|143 075fc22f2|common/kernelports/pool_unix_other.go|A +7/−0|ephemeralRange|同 4464491bc ≈dbc7a42e7|同路径|
|143 075fc22f2|common/kernelports/pool_windows.go|A +121/−0|New,Acquire,ReserveSelector,Close|同 4464491bc ≈dbc7a42e7|同路径|
|143 075fc22f2|protocol/bridge/backend_windows.go|M +99/−31|start,egressLabel,acquireReservations,selectorRanges,PortSelectorRanges…|同 4464491bc ≈dbc7a42e7|同路径|
|143 075fc22f2|protocol/bridge/outbound.go|M +2/−5|PortMTU,PortSelectorRange,UpstreamPort|同 4464491bc ≈dbc7a42e7|同路径|
|143 075fc22f2|protocol/bridge/reservation_windows.go|D +0/−73|acquirePortReservation,Close|离 4464491bc ≈dbc7a42e7|未定位|
|143 075fc22f2|protocol/masque/client.go|M +4/−0|PortMTU,UpstreamPort|改 0c343d88b ≈dbc7a42e7|ARCH-03/FIX-07 同路径|
|143 075fc22f2|protocol/masque/server.go|M +4/−0|PortMTU,UpstreamPort|改 0c343d88b ≈dbc7a42e7|ARCH-03/FIX-07 同路径|
|143 075fc22f2|protocol/openconnect/client.go|M +4/−0|PortMTU,UpstreamPort|改 9feaa2315 ≈dbc7a42e7|同路径|
|143 075fc22f2|protocol/openvpn/client.go|M +4/−0|PortMTU,UpstreamPort|改 9feaa2315 ≈dbc7a42e7|同路径|
|143 075fc22f2|protocol/openvpn/server.go|M +4/−0|PortMTU,UpstreamPort|改 9feaa2315 ≈dbc7a42e7|同路径|
|143 075fc22f2|protocol/tailscale/port.go|M +7/−0|PortMTU,UpstreamPort|改 9feaa2315 ≈dbc7a42e7|FIX-08 同路径|
|143 075fc22f2|protocol/wireguard/endpoint.go|M +4/−0|PortMTU,UpstreamPort|改 9feaa2315 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|143 075fc22f2|route/route.go|M +1/−1|preMatchFlow|改 9feaa2315 ≈dbc7a42e7|JJB-ARCH-03 同路径|
|143 075fc22f2|transport/device/device.go|M +1/−0|UpstreamPort|改 0c343d88b ≈dbc7a42e7|同路径|
|143 075fc22f2|transport/device/stack.go|M +4/−0|PortMTU,UpstreamPort|改 0c343d88b ≈dbc7a42e7|同路径|
|143 075fc22f2|transport/device/system.go|M +29/−5|Start,PortMTU,UpstreamPort|改 3dde0fd05 ≈dbc7a42e7|同路径|
|143 075fc22f2|transport/wireguard/device.go|M +1/−0|UpstreamPort|离 bb3e3b132 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|143 075fc22f2|transport/wireguard/device_stack.go|M +4/−0|Inet6Address,UpstreamPort|离 bb3e3b132 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|143 075fc22f2|transport/wireguard/device_system.go|M +22/−0|SetDevice,UpstreamPort,Start,Close|离 9f10c8c6f ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|143 075fc22f2|transport/wireguard/port.go|M +4/−0|PortMTU,UpstreamPort|离 805852a33 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|144 75fb8f183|dns/transport/dhcp/dhcp_shared.go|M +5/−19|newNameExchanger,nameList,avoidDNS|同 fd7fe60f4 ≈4dac486d5|FIX-04 同路径|
|144 75fb8f183|dns/transport/exchange_strategy.go|M +7/−0|restoreOriginalQuestion,ValidateQuestionName|改 fd7fe60f4 ≈4dac486d5|FIX-04 同路径|
|144 75fb8f183|dns/transport/local/local.go|M +1/−1|ExchangeAsync|改 d27f4b9f5 ≈4dac486d5|FIX-04 同路径|
|144 75fb8f183|dns/transport/local/local_shared.go|M +11/−24|serverSetFor,exchangeAsync,newNameExchanger|同 fd7fe60f4 ≈4dac486d5|FIX-04 同路径|
|144 75fb8f183|dns/transport/local/systemconfig/config.go|M +2/−46|Equal,ServerOffset,NameList,avoidDNS|改 fd7fe60f4 ≈4dac486d5|FIX-04 同路径|
|144 75fb8f183|dns/transport/local/systemconfig/source_darwin.go|M +0/−1|defaultInterfaceIndex|离 fd7fe60f4 ≈fc90d7224|FIX-04 同路径|
|144 75fb8f183|dns/transport/local/systemconfig/source_resolv.go|M +0/−6|Close,readResolvConfig|改 fd7fe60f4 ≈4dac486d5|FIX-04 同路径|
|144 75fb8f183|dns/transport/local/systemconfig/source_windows.go|M +0/−1|Close|改 fd7fe60f4 ≈4dac486d5|FIX-04 同路径|
|144 75fb8f183|option/resolved.go|M +0/−1||改 fd7fe60f4 ≈4dac486d5|同路径|
|144 75fb8f183|service/resolved/service.go|M +0/−53|onNetworkUpdate,nameList,avoidDNS|改 fd7fe60f4 ≈4dac486d5|同路径|
|144 75fb8f183|service/resolved/transport.go|M +9/−32|NewTransport,ExchangeAsync,newNameExchanger|同 d27f4b9f5 ≈4dac486d5|同路径|
|145 0c343d88b|protocol/masque/client.go|M +10/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 9feaa2315 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|145 0c343d88b|protocol/masque/server.go|M +6/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 9feaa2315 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|145 0c343d88b|transport/device/device.go|M +1/−0|WaitWriteInboundBuffers|改 3dde0fd05 ≈a33e0f51c|同路径|
|145 0c343d88b|transport/device/stack.go|M +8/−0|WriteInboundBuffers,WaitWriteInboundBuffers,writeBuffers,waitWriteBuffers|改 dd897389b ≈a33e0f51c|同路径|
|145 0c343d88b|transport/device/system_stack.go|M +12/−4|UpdateConfiguration,writeBuffers,WaitWriteInboundBuffers|改 3dde0fd05 ≈a33e0f51c|同路径|
|145 0c343d88b|transport/masque/client.go|M +2/−1|handlePacket|改 e36f159df ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|145 0c343d88b|transport/masque/server.go|M +2/−1|handlePacket|改 3dde0fd05 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|146 4c3635942|experimental/libbox/redirect_linux.go|M +11/−3|NewAutoRedirectService,UpdateRouteAddressSet|改 f3bf0b59c ≈e0699dd83|MEM-07 同路径|
|150 2b974d181|common/dialer/default_parallel_network.go|M +17/−75|DialParallelNetwork,DialContext|离 603c46d88 ≈58ddcd62b|同路径|
|153 9feaa2315|adapter/host.go|A +92/−0|JudgeHostFlow,flowNetworkName,NewFlowLogger,AttachFlow,CountForward…|改 7047f9b84 ≈3c5858f69|同路径|
|153 9feaa2315|adapter/network.go|M +2/−0|RegisterHostPort,HostPort|改 eda056283 ≈3c5858f69|同路径|
|153 9feaa2315|adapter/router.go|M +2/−10|flowNetworkName|改 bcb605417 ≈3c5858f69|同路径|
|153 9feaa2315|protocol/masque/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 e36f159df ≈3c5858f69|ARCH-03/FIX-07 同路径|
|153 9feaa2315|protocol/masque/endpoint.go|M +9/−4|RegisterEndpoint,newDNSPacket,judgeFlow|改 3dde0fd05 ≈3c5858f69|ARCH-03/FIX-07 同路径|
|153 9feaa2315|protocol/masque/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 3dde0fd05 ≈3c5858f69|ARCH-03/FIX-07 同路径|
|153 9feaa2315|protocol/openconnect/client.go|M +3/−1|NewEndpoint,DetachReturn|改 805852a33 ≈3c5858f69|同路径|
|153 9feaa2315|protocol/openconnect/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenConnectFlow,judgeFlow|同 bcb605417 ≈3c5858f69|同路径|
|153 9feaa2315|protocol/openvpn/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 805852a33 ≈55b0591c3|同路径|
|153 9feaa2315|protocol/openvpn/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenVPNFlow,judgeFlow|改 bcb605417 ≈55b0591c3|同路径|
|153 9feaa2315|protocol/openvpn/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 bb3e3b132 ≈55b0591c3|同路径|
|153 9feaa2315|protocol/tailscale/port.go|M +4/−1|JudgeFlow|改 805852a33 ≈3c5858f69|FIX-08 同路径|
|153 9feaa2315|protocol/tun/inbound.go|M +3/−0|Start|改 f3bf0b59c ≈3c5858f69|ARCH-02 同路径|
|153 9feaa2315|protocol/wireguard/endpoint.go|M +8/−1|NewEndpoint,JudgeFlow|改 846d1cb71 ≈3c5858f69|ARCH-01/FIX-01 同路径|
|153 9feaa2315|route/flow_tracker.go|M +0/−58|newFlowLogger,AttachFlow,CountForward,CountReverse,FlowEstablished…|改 7047f9b84 ≈3c5858f69|JJB-ARCH-03 同路径|
|153 9feaa2315|route/network.go|M +12/−0|AutoRedirectOutputMark,RegisterHostPort,HostPort|改 9eea56364 ≈3c5858f69|JJB-ARCH-03 同路径|
|153 9feaa2315|route/route.go|M +1/−1|preMatchFlow|改 9f10c8c6f ≈3c5858f69|JJB-ARCH-03 同路径|
|154 dd897389b|transport/device/stack.go|M +36/−20|UpdateConfiguration,waitWriteBuffers,DialContext,ListenPacket,bindAddress…|改 3dde0fd05 ≈8021ee671|同路径|
|155 a13dbe1f7|protocol/tun/redirect_platform_linux.go|M +1/−1|Close|改 9f10c8c6f ≈afdcc3c70|ARCH-02 同路径|
|156 9f10c8c6f|common/dialer/default.go|M +32/−4|NewDefault,DialContext,isLinkScoped,DialParallelInterface|改 7536c99e8 ≈7536c99e8|同路径|
|156 9f10c8c6f|common/dialer/default_parallel_interface.go|M +26/−26|dialParallelInterface,dialParallelInterfaceFastFallback,dialInterface|改 7536c99e8 ≈7536c99e8|同路径|
|156 9f10c8c6f|common/dialer/resolve.go|M +20/−10|DialContext,ListenPacketWithDestination|改 7536c99e8 ≈7536c99e8|同路径|
|156 9f10c8c6f|common/listener/listener.go|M +65/−0|Start,Close,bindInterfaceFunc,followBindInterface|改 7536c99e8 ≈7536c99e8|同路径|
|156 9f10c8c6f|common/listener/listener_tcp.go|M +10/−3|ListenTCP|同 7536c99e8 ≈7536c99e8|同路径|
|156 9f10c8c6f|common/listener/listener_udp.go|M +9/−4|ListenUDP,ListenUDPWithConfig,DialContext,ListenPacket|改 7536c99e8 ≈7536c99e8|同路径|
|156 9f10c8c6f|common/process/searcher_linux.go|M +1/−0|buildProcessPaths|改 7536c99e8 ≈7536c99e8|同路径|
|156 9f10c8c6f|dns/router.go|M +12/−2|recordReverseMapping|改 7536c99e8 ≈7536c99e8|JJB-ARCH-05 同路径|
|156 9f10c8c6f|protocol/bridge/backend_linux.go|M +1/−1|batchReadLoop|改 7536c99e8 ≈7536c99e8|同路径|
|156 9f10c8c6f|protocol/direct/outbound.go|M +36/−9|RegisterOutbound,NewOutbound,fetchMyAddresses,ListenPacket,ListenPacketWithDestination…|改 7536c99e8 ≈7536c99e8|同路径|
|156 9f10c8c6f|protocol/dns/handle.go|M +0/−2|NewDNSPacketConnection|改 7536c99e8 ≈7536c99e8|JJB-ARCH-05 同路径|
|156 9f10c8c6f|protocol/tailscale/endpoint.go|M +7/−0|start,postStart|改 7536c99e8|FIX-08 同路径|
|156 9f10c8c6f|protocol/tailscale/system_binding.go|M +32/−5|newSystemBinding,hooks,watch|离 bcb605417|FIX-08 同路径|
|156 9f10c8c6f|protocol/tailscale/tailcat_inbound.go|M +2/−1|Start|改 bcb605417|FIX-08 同路径|
|156 9f10c8c6f|protocol/tailscale/tailcat_node.go|M +10/−3|newTailcatNode,close|改 bcb605417|FIX-08 同路径|
|156 9f10c8c6f|protocol/tailscale/tailcat_outbound.go|M +2/−1|ensureLocked|改 bcb605417|FIX-08 同路径|
|156 9f10c8c6f|protocol/tailscale/tun_device_unix.go|M +0/−4|Read|离 7536c99e8 ≈7536c99e8|FIX-08 同路径|
|156 9f10c8c6f|protocol/tun/redirect_platform_linux.go|M +1/−1|Close|改 f3bf0b59c ≈afdcc3c70|ARCH-02 同路径|
|156 9f10c8c6f|route/conn.go|M +1/−1|NewPacketConnection|改 7536c99e8 ≈7536c99e8|MEM-05 同路径|
|156 9f10c8c6f|route/route.go|M +6/−15|routeConnection,registerInterrupt,routePacketConnection|改 7536c99e8|JJB-ARCH-03 同路径|
|156 9f10c8c6f|route/splice.go|M +6/−0|unwrapSpliceTarget|同 eda056283|JJB-ARCH-03 同路径|
|156 9f10c8c6f|service/resolved/resolve1.go|M +1/−1|createMetadata|改 7536c99e8|同路径|
|156 9f10c8c6f|transport/wireguard/device_system.go|M +0/−3|Read|离 7536c99e8 ≈7536c99e8|ARCH-01/FIX-01 同路径|
|158 a7d2564ed|adapter/idle_suspend_lx.go|M +0/−12||改 4a85f780a|未定位|
|158 a7d2564ed|box.go|M +1/−2|New|改 9eea56364|JJB-ARCH-00 同路径|
|158 a7d2564ed|option/lx.go|M +24/−0|ResolveLX,validateLXWGOnDemand|改 846d1cb71|未定位|
|158 a7d2564ed|protocol/group/reachability_lx.go|D +0/−23|invalidateReachability|改 6c1b8b3bc|ARCH-05 route/reference.go|
|158 a7d2564ed|protocol/group/selector.go|M +0/−1|SelectOutbound|改 45103315e|JJB-ARCH-03 同路径|
|158 a7d2564ed|protocol/group/urltest.go|M +3/−20|Start,performSelectionUpdate|改 5c2d80115|JJB-ARCH-03 同路径|
|158 a7d2564ed|protocol/group/urltest_balance_lx.go|M +0/−18|sortCandidatesByDelay,ActiveTags|改 86cf40bc3|JJB-ARCH-03 protocol/group/selector.go|
|158 a7d2564ed|protocol/group/urltest_penalty_lx.go|M +1/−1|moveSelection|改 5c2d80115|JJB-ARCH-03 protocol/group/selector.go|
|158 a7d2564ed|protocol/wireguard/endpoint_lazy_lx.go|M +4/−0|IdleState|改 846d1cb71|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|158 a7d2564ed|route/reachability_common_lx.go|M +0/−23|lxWG,InvalidateReachability|改 cb9611662|ARCH-05 route/reference.go|
|158 a7d2564ed|route/reachability_lx.go|M +27/−197|reachability,computeReachable,computeReachability,reachableSet,walkReachability…|改 cb9611662|ARCH-05 route/reference.go|
|158 a7d2564ed|route/reference.go|M +5/−0|update|改 805852a33|ARCH-05 同路径|
|158 a7d2564ed|route/reference_lx.go|A +111/−0|lxWGManagesEndpoints,selfSuspendingLx,publishLx,countSelectionRefs|改 e58fda600|ARCH-05 route/reference.go|
|158 a7d2564ed|route/router.go|M +12/−21|NewRouter|改 cb9611662|JJB-ARCH-03 同路径|
|159 846d1cb71|option/lx.go|M +0/−24|ResolveLX,validateLXWGOnDemand|改 e36f159df|未定位|
|159 846d1cb71|protocol/wireguard/endpoint.go|M +5/−2|NewEndpoint,OnDemand|改 805852a33|ARCH-01/FIX-01 同路径|
|159 846d1cb71|protocol/wireguard/endpoint_lazy_lx.go|M +0/−4|IdleState|改 cb9611662|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|159 846d1cb71|protocol/wireguard/endpoint_ondemand_lx.go|A +87/−0|setOnDemandKeepLx,wakeByTrafficLx,wakeLocked|改 b7cc4b827|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|159 846d1cb71|transport/wireguard/endpoint.go|M +5/−0|resume|离 9eea56364|ARCH-01/FIX-01 同路径|
|159 846d1cb71|transport/wireguard/endpoint_suspended_lx.go|M +20/−0|Suspended,SetWakeHookLx,wakeLx|离 a9ed5b201|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|160 e36f159df|common/lxdatagram/deadline.go|A +47/−0|ReadDeadlineDialer,DialContext,Upstream|同 |未定位|
|160 e36f159df|option/lx.go|M +9/−7|resolveLXValues|改 c2c0b5aff|未定位|
|160 e36f159df|option/masque_lx.go|M +11/−0|key|离 2986ea388|ARCH-03/FIX-07 transport/masque/client.go|
|160 e36f159df|protocol/masque/client.go|M +7/−3|NewClientEndpoint,DialContext|改 df8d8c364|ARCH-03/FIX-07 同路径|
|160 e36f159df|protocol/masque/conntest_lx.go|A +51/−0|waitReadyTracedLx|离 2986ea388|ARCH-03/FIX-07 transport/masque/client.go|
|160 e36f159df|protocol/masque/warp_keys_lx.go|A +151/−0|prepareLXProfile,issueWARPClientCertificate,warpPublicKeyPin|离 c041cb645|ARCH-03/FIX-07 transport/masque/client.go|
|160 e36f159df|transport/masque/client.go|M +2/−0|connect|改 4802351f7|ARCH-03/FIX-07 同路径|
|160 e36f159df|transport/masque/client_conntest_lx.go|A +37/−0|opened,TunnelInfoLx|改 54991f3af|ARCH-03/FIX-07 transport/masque/client.go|
|161 c041cb645|protocol/masque/warp_keys_lx.go|M +9/−0|prepareLXProfile|离 4802351f7|ARCH-03/FIX-07 transport/masque/client.go|
|162 df8d8c364|common/lxdatagram/fragment.go|A +50/−0|OwnedSocketDialer,DialContext,Upstream|同 |未定位|
|162 df8d8c364|protocol/masque/client.go|M +4/−0|NewClientEndpoint|改 4802351f7|ARCH-03/FIX-07 同路径|
|165 7536c99e8|common/dialer/default.go|M +32/−4|NewDefault,DialContext,isLinkScoped,DialParallelInterface|改 808543952 ≈9f10c8c6f|同路径|
|165 7536c99e8|common/dialer/default_parallel_interface.go|M +26/−26|dialParallelInterface,dialParallelInterfaceFastFallback,dialInterface|改 70e4310bf ≈9f10c8c6f|同路径|
|165 7536c99e8|common/dialer/resolve.go|M +20/−10|DialContext,ListenPacketWithDestination|改 70e4310bf ≈9f10c8c6f|同路径|
|165 7536c99e8|common/listener/listener.go|M +65/−0|Start,Close,bindInterfaceFunc,followBindInterface|改 ef3c5a4f0 ≈9f10c8c6f|同路径|
|165 7536c99e8|common/listener/listener_tcp.go|M +10/−3|ListenTCP|同  ≈9f10c8c6f|同路径|
|165 7536c99e8|common/listener/listener_udp.go|M +9/−4|ListenUDP,ListenUDPWithConfig,DialContext,ListenPacket|改 eda056283 ≈9f10c8c6f|同路径|
|165 7536c99e8|common/process/searcher_linux.go|M +1/−0|buildProcessPaths|改 808543952 ≈9f10c8c6f|同路径|
|165 7536c99e8|dns/router.go|M +12/−2|recordReverseMapping|改 61977994c ≈9f10c8c6f|JJB-ARCH-05 同路径|
|165 7536c99e8|protocol/bridge/backend_linux.go|M +1/−1|batchReadLoop|改 2a8116efc ≈9f10c8c6f|同路径|
|165 7536c99e8|protocol/direct/outbound.go|M +36/−9|RegisterOutbound,NewOutbound,fetchMyAddresses,ListenPacket,ListenPacketWithDestination…|改 9e27f3413 ≈9f10c8c6f|同路径|
|165 7536c99e8|protocol/dns/handle.go|M +0/−2|NewDNSPacketConnection|改 ee3e75783 ≈9f10c8c6f|JJB-ARCH-05 同路径|
|165 7536c99e8|protocol/tailscale/endpoint.go|M +24/−2|start,postStart|改 805852a33 ≈6a8ad0938|FIX-08 同路径|
|165 7536c99e8|protocol/tailscale/tun_device_unix.go|M +0/−4|Read|离 bb3e3b132 ≈9f10c8c6f|FIX-08 同路径|
|165 7536c99e8|route/conn.go|M +1/−1|NewPacketConnection|改 eda056283 ≈9f10c8c6f|MEM-05 同路径|
|165 7536c99e8|route/route.go|M +8/−18|routeConnection,registerInterrupt,routePacketConnection|改 5e613f94f|JJB-ARCH-03 同路径|
|165 7536c99e8|service/resolved/resolve1.go|M +1/−1|createMetadata|改 808543952 ≈f5e92e18b|同路径|
|165 7536c99e8|transport/wireguard/device_system.go|M +0/−3|Read|离 bb3e3b132 ≈9f10c8c6f|ARCH-01/FIX-01 同路径|
|166 bd49f6dfa|common/interrupt/sing_packet_conn_lx.go|D +0/−44|NewSingPacketConn,Close,ReaderReplaceable,WriterReplaceable,Upstream|离  ≈ba66efcc8|未定位|
|167 af9e2af9d|common/tls/client.go|M +7/−4|DialedThroughDetour|改 aafe09056|LXPORT-04 同路径|
|167 af9e2af9d|common/tls/std_client.go|M +1/−1|newSTDClient|改 9eea56364|LXPORT-04 同路径|
|167 af9e2af9d|common/tls/system_client.go|M +1/−1|ValidateSystemTLSOptions|改 4802351f7 ≈4802351f7|LXPORT-04 同路径|
|167 af9e2af9d|common/tls/utls_client.go|M +1/−1|newUTLSClient|改 9eea56364|LXPORT-04 同路径|
|167 af9e2af9d|option/tls.go|M +1/−1||改 4802351f7 ≈4802351f7|同路径|
|167 af9e2af9d|option/tls_lx.go|A +11/−0|RecordFragmentEnabled|改 4802351f7 ≈4802351f7|未定位|
|167 af9e2af9d|protocol/masque/legacy_options_lx.go|M +3/−2|resolveLegacyOptions,warnUnsupportedTLSOptions|离 2986ea388|ARCH-03/FIX-07 transport/masque/client.go|
|167 af9e2af9d|protocol/naive/outbound.go|M +1/−1|NewOutbound|改 4802351f7 ≈4802351f7|同路径|
|169 aafe09056|common/tls/client.go|M +6/−7|DialedThroughDetour|改 9eea56364|LXPORT-04 同路径|
|169 aafe09056|protocol/masque/outbound.go|M +1/−1|buildH2TLSClient|离 c2c0b5aff|ARCH-03/FIX-07 transport/masque/client.go|
|169 aafe09056|protocol/vless/outbound.go|M +1/−1|NewOutbound|改 9eea56364|同路径|
|172 c2c0b5aff|adapter/carrier_lx.go|M +29/−11|RecordCarrier,ContextWithOutboundType,ContextWithOutboundTag,OutboundTypeFromContext,OutboundTagFromContext…|改 4802351f7 ≈4802351f7|未定位|
|172 c2c0b5aff|adapter/chain_lx.go|M +1/−1|ContextWithoutChainHop|改 4802351f7 ≈4802351f7|未定位|
|172 c2c0b5aff|adapter/outbound/sniff_guard_lx.go|A +236/−0|wrapSniffGuardLx,DialContext,ListenPacket,Start,Close…|改 4802351f7|未定位|
|172 c2c0b5aff|box_lx.go|M +10/−30|applyLXOptions,alignPathMTU,checkSniffDecoyDetourTypes|改 4802351f7 ≈4802351f7|未定位|
|172 c2c0b5aff|box_lx_sniff_guard.go|A +288/−0|newSniffGuard,loadSniffGuardCache,checkSniffGuardTypes,sniffGuardNodeInfo,sniffGuardTLSNode…|改 4802351f7|未定位|
|172 c2c0b5aff|common/dialer/carrier_lx.go|M +22/−3|recordCarrierLx,withoutSniffGuardLx|改 4802351f7 ≈4802351f7|未定位|
|172 c2c0b5aff|common/dialer/conntest_lx.go|M +1/−0|resolverNameLx|改 4802351f7 ≈4802351f7|未定位|
|172 c2c0b5aff|common/lxdatagram/decoy.go|M +79/−229|SniffDecoyFromContext,WriteSniffDecoy,key,ClassifyPath,GuardPath…|改 b21c1c48b|未定位|
|172 c2c0b5aff|common/lxdatagram/delay.go|A +141/−0|isQUICInitial,NewInitialDelayConn,SecondInitial,Read,Write…|同 4802351f7 ≈4802351f7|未定位|
|172 c2c0b5aff|common/lxdatagram/kernel.go|M +4/−4|IsKernelPacketConn|同 4802351f7 ≈4802351f7|未定位|
|172 c2c0b5aff|common/lxdatagram/truncate.go|M +119/−35|Dialer,DialContext,sameContext,hopped,judgePrevious…|改 4802351f7 ≈4802351f7|未定位|
|172 c2c0b5aff|common/lxsniffguard/attempt.go|A +195/−0|contextWithAttempt,AttemptFromContext,Override,Decide,Late…|改 b21c1c48b|未定位|
|172 c2c0b5aff|common/lxsniffguard/guard.go|A +362/−0|String,parseProto,cacheKey,New,ContextWith…|改 b21c1c48b|未定位|
|172 c2c0b5aff|common/lxsniffguard/node.go|A +315/−0|Tag,Dial,newAttempt,settle,Begin…|改 b21c1c48b|未定位|
|172 c2c0b5aff|common/lxsniffguard/sni.go|A +35/−0|SNIMismatch,normalizeHost|同 4802351f7 ≈4802351f7|未定位|
|172 c2c0b5aff|common/tls/sniff_guard_lx.go|A +199/−0|sniffGuardNodeLx,sniffGuardNodeOf,sniffGuardPath,sniffGuardConnLx,sniffGuardShapedLx…|改 b21c1c48b|LXPORT-04 common/tls/utls_client.go|
|172 c2c0b5aff|common/tls/sniff_guard_utls_lx.go|A +14/−0|sniffGuardNodeLx|改 4802351f7 ≈4802351f7|LXPORT-04 go.mod|
|172 c2c0b5aff|experimental/cachefile/sniff_guard_lx.go|A +54/−0|LoadSniffGuard,StoreSniffGuard|改 b21c1c48b|JJB-ARCH-07 experimental/cachefile/cache.go|
|172 c2c0b5aff|option/lx.go|M +37/−191|validateLXMTUAlignMode,UnmarshalJSON,validate,DescribeSchema,MarshalJSON…|改 b21c1c48b|未定位|
|172 c2c0b5aff|option/lx_sniff_guard.go|A +455/−0|lxSniffGuardDefaultDetourTypes,UnmarshalJSON,DescribeSchema,parseLXSniffGuardOutboundTypes,validate…|改 96a880bfc|未定位|
|172 c2c0b5aff|protocol/masque/outbound.go|M +61/−31|NewOutbound,buildH2TLSClient,connectH3,connectH3Once,connectH2Once|离 ff50cf20d|ARCH-03/FIX-07 transport/masque/client.go|
|172 c2c0b5aff|protocol/trusttunnel/outbound.go|M +4/−10|NewOutbound|改 4802351f7 ≈4802351f7|FIX-03 同路径|
|172 c2c0b5aff|protocol/trusttunnel/sniff_decoy_lx.go|M +23/−17|newSniffDecoyHook,newSniffGuardHook,Begin,Dial,Handshake…|离 b21c1c48b|FIX-03 transport/trusttunnel/client.go|
|172 c2c0b5aff|transport/trusttunnel/client.go|M +11/−18|session,Dial,Handshake|改 4802351f7 ≈4802351f7|FIX-03 同路径|
|172 c2c0b5aff|transport/trusttunnel/client_http2.go|M +4/−2|connectHTTP2|改 4802351f7 ≈4802351f7|FIX-03 同路径|
|172 c2c0b5aff|transport/trusttunnel/client_quic.go|M +23/−33|connectQUIC,connectQUICOnce,close,beginQUICDial,Context…|改 4802351f7 ≈4802351f7|FIX-03 同路径|
|172 c2c0b5aff|transport/v2rayxhttp/client.go|M +4/−4|NewClient|改 4802351f7 ≈4802351f7|FIX-02 同路径|
|172 c2c0b5aff|transport/v2rayxhttp/conn.go|M +3/−3|dialStreamOne,dialPacketUp|改 4802351f7 ≈4802351f7|FIX-02 同路径|
|172 c2c0b5aff|transport/v2rayxhttp/http3.go|M +24/−17|http3PathMTUDiscovery,newHTTP3Transport|同 4802351f7 ≈4802351f7|FIX-02 同路径|
|172 c2c0b5aff|transport/v2rayxhttp/http3_stub.go|M +3/−2|newHTTP3Transport|同 4802351f7 ≈4802351f7|FIX-02 同路径|
|172 c2c0b5aff|transport/v2rayxhttp/sniff_guard_lx.go|A +21/−0|sniffGuardRequestContext|改 4802351f7 ≈4802351f7|FIX-02 transport/v2rayxhttp/conn.go|
|172 c2c0b5aff|transport/wireguard/handshake_burst_lx.go|M +36/−17|newHandshakeBurstFilter|改 4802351f7 ≈4802351f7|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|173 9eea56364|adapter/outbound/registry.go|M +4/−2|CreateOutbound|同 4802351f7 ≈4802351f7|同路径|
|173 9eea56364|box.go|M +1/−0|preStart|改 4802351f7 ≈4802351f7|JJB-ARCH-00 同路径|
|173 9eea56364|common/dialer/detour.go|M +2/−2|DialContext,ListenPacket|改 4802351f7 ≈4802351f7|同路径|
|173 9eea56364|common/tls/client.go|M +6/−63|applyTLSSpoof,NewDialerFromOptions,NewDialerFromClientOptions,DialedThroughDetour,applyDetourFragmentDefault…|改 4802351f7|LXPORT-04 同路径|
|173 9eea56364|common/tls/std_client.go|M +4/−1|STDConfig,Clone,newSTDClient|改 4802351f7|LXPORT-04 同路径|
|173 9eea56364|common/tls/utls_client.go|M +4/−1|STDConfig,Clone,newUTLSClient|改 39501357a|LXPORT-04 同路径|
|173 9eea56364|experimental/cachefile/cache.go|M +1/−0||改 4802351f7 ≈4802351f7|JJB-ARCH-07 同路径|
|173 9eea56364|protocol/anytls/outbound.go|M +1/−8|NewOutbound|改 4802351f7 ≈4802351f7|同路径|
|173 9eea56364|protocol/http/outbound.go|M +1/−8|NewOutbound|改 4802351f7|FIX-06 同路径|
|173 9eea56364|protocol/hysteria2/outbound.go|M +1/−1|NewOutbound|改 4802351f7 ≈4802351f7|同路径|
|173 9eea56364|protocol/shadowtls/outbound.go|M +1/−8|NewOutbound|改 4802351f7 ≈4802351f7|同路径|
|173 9eea56364|protocol/trojan/outbound.go|M +0/−2|NewOutbound|改 4802351f7 ≈4802351f7|同路径|
|173 9eea56364|protocol/tuic/outbound.go|M +1/−1|NewOutbound|改 4802351f7 ≈4802351f7|同路径|
|173 9eea56364|protocol/vless/outbound.go|M +0/−3|NewOutbound|改 4802351f7|同路径|
|173 9eea56364|protocol/vmess/outbound.go|M +1/−8|NewOutbound|改 4802351f7 ≈4802351f7|同路径|
|173 9eea56364|route/network.go|M +2/−0|ResetNetwork|改 4802351f7 ≈4802351f7|JJB-ARCH-03 同路径|
|173 9eea56364|transport/wireguard/client_bind.go|M +13/−11|connect,Path|离 4802351f7 ≈4802351f7|ARCH-01/FIX-01 同路径|
|173 9eea56364|transport/wireguard/endpoint.go|M +7/−7|Start|离 4802351f7 ≈4802351f7|ARCH-01/FIX-01 同路径|
|175 4cd72d95f|lx-test/sniffguard/stand.sh|A +168/−0||同 4802351f7 ≈4802351f7|未定位|
|176 b21c1c48b|common/lxdatagram/decoy.go|M +3/−4|GuardPath,GuardQUIC,Report|同 4802351f7|未定位|
|176 b21c1c48b|common/lxsniffguard/attempt.go|M +36/−19|Override,Decide,Late,Report|改 4802351f7|未定位|
|176 b21c1c48b|common/lxsniffguard/guard.go|M +35/−9|New,NetworkChanged,LoadCache,loadCache,deleteStale…|同 4802351f7|未定位|
|176 b21c1c48b|common/lxsniffguard/node.go|M +13/−32|settle,Peek,Report,settleLocked,pairCompleted|改 4802351f7|未定位|
|176 b21c1c48b|common/tls/sniff_guard_lx.go|M +12/−0|sniffGuardPath,withoutSniffGuardLx|改 4802351f7|LXPORT-04 common/tls/utls_client.go|
|176 b21c1c48b|experimental/cachefile/sniff_guard_lx.go|M +20/−2|StoreSniffGuard,DeleteSniffGuard|同 4802351f7|JJB-ARCH-07 experimental/cachefile/cache.go|
|176 b21c1c48b|option/lx.go|M +30/−0|UnmarshalJSON,DescribeSchema|改 4802351f7|未定位|
|176 b21c1c48b|protocol/trusttunnel/sniff_decoy_lx.go|D +0/−43|newSniffGuardHook,Dial,Handshake|离 4802351f7|FIX-03 transport/trusttunnel/client.go|
|176 b21c1c48b|protocol/trusttunnel/sniff_guard_lx.go|A +43/−0|newSniffGuardHook,Dial,Handshake|同 4802351f7 ≈4802351f7|FIX-03 transport/trusttunnel/client.go|
|177 d3c86f430|common/tls/ech.go|M +1/−1|fetchAndHandshake|改 4802351f7 ≈4802351f7|LXPORT-04 同路径|
|183 886468d63|protocol/chain/transform.go|M +39/−5|applyStrip,xhttpPaddingMinimum|离 4802351f7 ≈4802351f7|未定位|
|184 5c2d80115|protocol/group/urltest.go|M +9/−6|performSelectionUpdate|改 4802351f7|JJB-ARCH-03 同路径|
|184 5c2d80115|protocol/group/urltest_failover_lx.go|M +11/−8|failoverDegraded,failoverSelect|离 4802351f7 ≈4802351f7|JJB-ARCH-03 protocol/group/selector.go|
|184 5c2d80115|protocol/group/urltest_penalty_lx.go|M +8/−4|pickForDialNode,moveSelection|改 4802351f7 ≈4802351f7|JJB-ARCH-03 protocol/group/selector.go|
|186 dff0f16a4|dns/transport/group/group.go|M +15/−0|exchangeSingle,exchangeSurvival,callerCancelled|改 4802351f7 ≈4802351f7|FIX-04 同路径|
|190 96a880bfc|option/lx_sniff_guard.go|M +24/−8|lxSniffGuardIsAbsent,sniMismatchOnly,canonical,resolveLXSniffGuard|同 4802351f7|未定位|
|194 dfc220429|common/sniff/http.go|M +3/−1|HTTPHost|改 1d596afa1 ≈4802351f7|同路径|
|194 dfc220429|common/sniff/quic.go|M +4/−1|ParseSocksaddrHostPort|改 f2816c258|同路径|
|194 dfc220429|common/sniff/tls.go|M +3/−1|TLSClientHello|改 f2816c258|同路径|
|195 5e613f94f|route/route.go|M +0/−21|PreMatch,actionSniff|改 f2816c258|JJB-ARCH-03 同路径|
|195 5e613f94f|route/rule/rule_action.go|M +0/−2||改 1d596afa1 ≈4802351f7|JJB-ARCH-03 同路径|
|199 2d6b038ce|experimental/deprecated/constants.go|M +3/−3||改 1d596afa1 ≈4802351f7|同路径|
|201 6db3f1126|experimental/libbox/neighbor_linux.go|M +15/−14|SubscribeNeighborTable,loop|改 1d596afa1 ≈4802351f7|MEM-07 同路径|
|201 6db3f1126|route/neighbor_resolver_linux.go|M +24/−43|newNeighborResolver,LookupHostname,loadNeighborTable,subscribeNeighborUpdates|同 1d596afa1 ≈4802351f7|JJB-ARCH-03 同路径|
|201 6db3f1126|route/neighbor_table_linux.go|M +19/−0|ReadNeighborEntries,SubscribeNeighborTable|同 1d596afa1 ≈4802351f7|JJB-ARCH-03 同路径|
|202 61977994c|adapter/inbound.go|M +32/−27|DNSResponseAddresses,AppendDNSRecordAddresses|改 f2816c258|同路径|
|202 61977994c|dns/router.go|M +13/−14|recordReverseMapping|改 f2816c258|JJB-ARCH-05 同路径|
|203 f2816c258|adapter/dns.go|M +1/−0|LookupECHPublicName|改 1d596afa1 ≈4802351f7|同路径|
|203 f2816c258|adapter/inbound.go|M +7/−6||改 1d596afa1|同路径|
|203 f2816c258|common/sniff/quic.go|M +1/−1|ParseSocksaddrHostPort|改 1d596afa1|同路径|
|203 f2816c258|common/sniff/tls.go|M +1/−1|TLSClientHello|改 1d596afa1|同路径|
|203 f2816c258|dns/router.go|M +90/−17|NewRouter,prepareExchange,echPublicName,ClearCache,LookupReverseMapping…|改 1d596afa1|JJB-ARCH-05 同路径|
|203 f2816c258|route/route.go|M +3/−1|prepareMatchMetadata|改 1d596afa1|JJB-ARCH-03 同路径|
|205 2b45ea59b|protocol/ssh/outbound.go|M +13/−14|connect|改 1d596afa1 ≈4802351f7|同路径|
|208 39501357a|common/tls/reality_client.go|M +0/−17|ClientHandshake|改 2cd3e2f84|LXPORT-04 同路径|
|208 39501357a|common/tls/utls_client.go|M +2/−0|init|改 92724ee54|LXPORT-04 同路径|
|209 2cd3e2f84|common/tls/reality_client.go|M +0/−9|ClientHandshake|改 0a03261e7|LXPORT-04 同路径|
|211 92724ee54|common/tls/utls_client.go|M +0/−2|init|改 1d596afa1|LXPORT-04 同路径|
|212 0a03261e7|common/tls/reality_client.go|M +1/−1|ClientHandshake|改 25d6a21f7|LXPORT-04 同路径|
|213 25d6a21f7|common/tls/reality_client.go|M +18/−14|Client,ClientHandshake,Clone,VerifyPeerCertificate|改 08eaa2878|LXPORT-04 同路径|
|214 08eaa2878|common/tls/reality_client.go|M +3/−11|newRealityClient,ClientHandshake,realityClientFallback|改 1d596afa1|LXPORT-04 同路径|
|216 1d596afa1|adapter/dns.go|M +1/−0|LookupECHPublicName|改 4802351f7 ≈4802351f7|同路径|
|216 1d596afa1|adapter/inbound.go|M +39/−33|DNSResponseAddresses,AppendDNSRecordAddresses|改 4802351f7 ≈4802351f7|同路径|
|216 1d596afa1|common/sniff/http.go|M +3/−1|HTTPHost|改 4802351f7 ≈4802351f7|同路径|
|216 1d596afa1|common/sniff/quic.go|M +4/−1|ParseSocksaddrHostPort|改 4802351f7 ≈4802351f7|同路径|
|216 1d596afa1|common/sniff/tls.go|M +3/−1|TLSClientHello|改 4802351f7 ≈4802351f7|同路径|
|216 1d596afa1|common/tls/reality_client.go|M +23/−36|newRealityClient,ClientHandshake,prepareClientHello,realityClientFallback,Clone…|改 4802351f7 ≈4802351f7|LXPORT-04 同路径|
|216 1d596afa1|common/tls/utls_client.go|M +2/−2|init|改 4802351f7|LXPORT-04 同路径|
|216 1d596afa1|dns/router.go|M +90/−18|NewRouter,prepareExchange,echPublicName,ClearCache,LookupReverseMapping…|改 4802351f7 ≈4802351f7|JJB-ARCH-05 同路径|
|216 1d596afa1|experimental/deprecated/constants.go|M +3/−3||改 4802351f7 ≈4802351f7|同路径|
|216 1d596afa1|experimental/libbox/neighbor_linux.go|M +15/−14|SubscribeNeighborTable,loop|改 4802351f7 ≈4802351f7|MEM-07 同路径|
|216 1d596afa1|protocol/ssh/outbound.go|M +13/−14|connect|改 4802351f7 ≈4802351f7|同路径|
|216 1d596afa1|route/neighbor_resolver_linux.go|M +24/−43|newNeighborResolver,LookupHostname,loadNeighborTable,subscribeNeighborUpdates|同 4802351f7 ≈4802351f7|JJB-ARCH-03 同路径|
|216 1d596afa1|route/neighbor_table_linux.go|M +19/−0|ReadNeighborEntries,SubscribeNeighborTable|同 4802351f7 ≈4802351f7|JJB-ARCH-03 同路径|
|216 1d596afa1|route/route.go|M +3/−22|PreMatch,prepareMatchMetadata,actionSniff|改 4802351f7 ≈4802351f7|JJB-ARCH-03 同路径|
|216 1d596afa1|route/rule/rule_action.go|M +0/−2||改 4802351f7 ≈4802351f7|JJB-ARCH-03 同路径|
|216 1d596afa1|transport/wireguard/quic_clienthello_utls_awg.go|M +11/−4|buildBrowserClientHello|同 4802351f7 ≈4802351f7|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|218 4802351f7|adapter/carrier_lx.go|M +29/−11|RecordCarrier,ContextWithOutboundType,ContextWithOutboundTag,OutboundTypeFromContext,OutboundTagFromContext…|改 19b3bd497 ≈c2c0b5aff|未定位|
|218 4802351f7|adapter/chain_lx.go|M +1/−1|ContextWithoutChainHop|改 19b3bd497 ≈c2c0b5aff|未定位|
|218 4802351f7|adapter/dns.go|M +1/−0|LookupECHPublicName|改 d27f4b9f5 ≈1d596afa1|同路径|
|218 4802351f7|adapter/inbound.go|M +39/−33|DNSResponseAddresses,AppendDNSRecordAddresses|改 153a88bf2 ≈1d596afa1|同路径|
|218 4802351f7|adapter/outbound/registry.go|M +4/−2|CreateOutbound|同  ≈9eea56364|同路径|
|218 4802351f7|adapter/outbound/sniff_guard_lx.go|A +247/−0|wrapSniffGuardLx,DialContext,ListenPacket,Start,Close…|改 0f8798aa6|未定位|
|218 4802351f7|box.go|M +1/−0|preStart|改 9e0a6a393 ≈9eea56364|JJB-ARCH-00 同路径|
|218 4802351f7|box_lx.go|M +10/−30|applyLXOptions,alignPathMTU,checkSniffDecoyDetourTypes|改 19b3bd497 ≈c2c0b5aff|未定位|
|218 4802351f7|box_lx_sniff_guard.go|A +279/−0|newSniffGuard,loadSniffGuardCache,checkSniffGuardTypes,sniffGuardNodeInfo,sniffGuardTLSNode…|改 4d8f5124f|未定位|
|218 4802351f7|common/dialer/carrier_lx.go|M +22/−3|recordCarrierLx,withoutSniffGuardLx|改 d50f09e9e ≈c2c0b5aff|未定位|
|218 4802351f7|common/dialer/conntest_lx.go|M +1/−0|resolverNameLx|改 86cf40bc3 ≈c2c0b5aff|未定位|
|218 4802351f7|common/dialer/detour.go|M +2/−2|DialContext,ListenPacket|改 38cab3be5 ≈9eea56364|同路径|
|218 4802351f7|common/lxdatagram/decoy.go|M +78/−229|SniffDecoyFromContext,WriteSniffDecoy,key,ClassifyPath,GuardPath…|同 |未定位|
|218 4802351f7|common/lxdatagram/delay.go|A +141/−0|isQUICInitial,NewInitialDelayConn,SecondInitial,Read,Write…|同  ≈c2c0b5aff|未定位|
|218 4802351f7|common/lxdatagram/kernel.go|M +4/−4|IsKernelPacketConn|同  ≈c2c0b5aff|未定位|
|218 4802351f7|common/lxdatagram/truncate.go|M +119/−35|Dialer,DialContext,sameContext,hopped,judgePrevious…|改 e0a34e353 ≈c2c0b5aff|未定位|
|218 4802351f7|common/lxsniffguard/attempt.go|A +212/−0|contextWithAttempt,AttemptFromContext,Override,Decide,Report…|改 8d559ce10|未定位|
|218 4802351f7|common/lxsniffguard/guard.go|A +388/−0|String,parseProto,cacheKey,New,ContextWith…|同 |未定位|
|218 4802351f7|common/lxsniffguard/node.go|A +296/−0|Tag,Dial,newAttempt,settle,Begin…|改 8246715b8|未定位|
|218 4802351f7|common/lxsniffguard/sni.go|A +35/−0|SNIMismatch,normalizeHost|同  ≈c2c0b5aff|未定位|
|218 4802351f7|common/sniff/http.go|M +3/−1|HTTPHost|同 f30cfe8db ≈1d596afa1|同路径|
|218 4802351f7|common/sniff/quic.go|M +4/−1|ParseSocksaddrHostPort|改 d553a2943 ≈1d596afa1|同路径|
|218 4802351f7|common/sniff/tls.go|M +3/−1|TLSClientHello|改 d553a2943 ≈1d596afa1|同路径|
|218 4802351f7|common/tls/client.go|M +6/−75|applyTLSSpoof,NewDialerFromOptions,NewDialerFromClientOptions,DialedThroughDetour,ApplyDetourFragmentDefault…|改 961b56b17|LXPORT-04 同路径|
|218 4802351f7|common/tls/ech.go|M +1/−1|fetchAndHandshake|改 961b56b17 ≈d3c86f430|LXPORT-04 同路径|
|218 4802351f7|common/tls/reality_client.go|M +23/−36|newRealityClient,ClientHandshake,prepareClientHello,realityClientFallback,Clone…|改 961b56b17 ≈1d596afa1|LXPORT-04 同路径|
|218 4802351f7|common/tls/sniff_guard_lx.go|A +211/−0|sniffGuardNodeLx,sniffGuardNodeOf,sniffGuardPath,withoutSniffGuardLx,sniffGuardConnLx…|改 569da02eb|LXPORT-04 common/tls/utls_client.go|
|218 4802351f7|common/tls/sniff_guard_utls_lx.go|A +14/−0|sniffGuardNodeLx|改 569da02eb ≈c2c0b5aff|LXPORT-04 go.mod|
|218 4802351f7|common/tls/std_client.go|M +5/−2|STDConfig,Clone,newSTDClient|改 72815f8ab|LXPORT-04 同路径|
|218 4802351f7|common/tls/system_client.go|M +1/−1|ValidateSystemTLSOptions|改 72815f8ab ≈af9e2af9d|LXPORT-04 同路径|
|218 4802351f7|common/tls/utls_client.go|M +7/−4|STDConfig,Clone,newUTLSClient,init|改 72815f8ab|LXPORT-04 同路径|
|218 4802351f7|dns/router.go|M +90/−18|NewRouter,prepareExchange,echPublicName,ClearCache,LookupReverseMapping…|改 d553a2943 ≈1d596afa1|JJB-ARCH-05 同路径|
|218 4802351f7|dns/transport/group/group.go|M +15/−0|exchangeSingle,exchangeSurvival,callerCancelled|改 f01f133bf ≈dff0f16a4|FIX-04 同路径|
|218 4802351f7|experimental/cachefile/cache.go|M +1/−0||改 5a79bf7c9 ≈9eea56364|JJB-ARCH-07 同路径|
|218 4802351f7|experimental/cachefile/sniff_guard_lx.go|A +72/−0|LoadSniffGuard,StoreSniffGuard,DeleteSniffGuard|同 |JJB-ARCH-07 experimental/cachefile/cache.go|
|218 4802351f7|experimental/deprecated/constants.go|M +3/−3||改 eda056283 ≈1d596afa1|同路径|
|218 4802351f7|experimental/libbox/neighbor_linux.go|M +15/−14|SubscribeNeighborTable,loop|改 f084c7b87 ≈1d596afa1|MEM-07 同路径|
|218 4802351f7|lx-test/sniffguard/stand.sh|A +168/−0||同  ≈4cd72d95f|未定位|
|218 4802351f7|option/lx.go|M +67/−191|UnmarshalJSON,DescribeSchema,validateLXMTUAlignMode,validate,MarshalJSON…|改 cb9611662|未定位|
|218 4802351f7|option/lx_sniff_guard.go|A +471/−0|lxSniffGuardDefaultDetourTypes,UnmarshalJSON,DescribeSchema,parseLXSniffGuardOutboundTypes,validate…|同 |未定位|
|218 4802351f7|option/tls.go|M +1/−1||改 df93115b0 ≈af9e2af9d|同路径|
|218 4802351f7|option/tls_lx.go|A +11/−0|RecordFragmentEnabled|改 a9ed5b201 ≈af9e2af9d|未定位|
|218 4802351f7|protocol/anytls/outbound.go|M +1/−8|NewOutbound|改 e6e78f75e ≈9eea56364|同路径|
|218 4802351f7|protocol/chain/transform.go|M +39/−5|applyStrip,xhttpPaddingMinimum|离 19b3bd497 ≈886468d63|未定位|
|218 4802351f7|protocol/group/urltest.go|M +7/−4|performSelectionUpdate|改 faf57cca4|JJB-ARCH-03 同路径|
|218 4802351f7|protocol/group/urltest_failover_lx.go|M +11/−8|failoverDegraded,failoverSelect|离 9c82ca59e ≈5c2d80115|JJB-ARCH-03 protocol/group/selector.go|
|218 4802351f7|protocol/group/urltest_penalty_lx.go|M +8/−4|pickForDialNode,moveSelection|改 86cf40bc3 ≈5c2d80115|JJB-ARCH-03 protocol/group/selector.go|
|218 4802351f7|protocol/http/outbound.go|M +0/−2|NewOutbound|改 f30cfe8db|FIX-06 同路径|
|218 4802351f7|protocol/hysteria2/outbound.go|M +1/−1|NewOutbound|改 9d3a1825d ≈9eea56364|同路径|
|218 4802351f7|protocol/masque/client.go|M +6/−2|NewClientEndpoint|改 3dde0fd05|ARCH-03/FIX-07 同路径|
|218 4802351f7|protocol/masque/warp_keys_lx.go|M +0/−9|prepareLXProfile|离 da1fd5502|ARCH-03/FIX-07 transport/masque/client.go|
|218 4802351f7|protocol/naive/outbound.go|M +1/−1|NewOutbound|改 37fffa325 ≈af9e2af9d|同路径|
|218 4802351f7|protocol/shadowtls/outbound.go|M +1/−8|NewOutbound|改 961b56b17 ≈9eea56364|同路径|
|218 4802351f7|protocol/ssh/outbound.go|M +13/−14|connect|改 69cd4bdcb ≈1d596afa1|同路径|
|218 4802351f7|protocol/trojan/outbound.go|M +0/−2|NewOutbound|改 961b56b17 ≈9eea56364|同路径|
|218 4802351f7|protocol/trusttunnel/outbound.go|M +4/−10|NewOutbound|改 74d3b04d3 ≈c2c0b5aff|FIX-03 同路径|
|218 4802351f7|protocol/trusttunnel/sniff_decoy_lx.go|D +0/−37|newSniffDecoyHook,Begin,Context,Dialed,Done|离 |FIX-03 transport/trusttunnel/client.go|
|218 4802351f7|protocol/trusttunnel/sniff_guard_lx.go|A +43/−0|newSniffGuardHook,Dial,Handshake|同  ≈b21c1c48b|FIX-03 transport/trusttunnel/client.go|
|218 4802351f7|protocol/tuic/outbound.go|M +1/−1|NewOutbound|改 9d3a1825d ≈9eea56364|同路径|
|218 4802351f7|protocol/vless/outbound.go|M +0/−3|NewOutbound|改 961b56b17|同路径|
|218 4802351f7|protocol/vmess/outbound.go|M +1/−8|NewOutbound|改 961b56b17 ≈9eea56364|同路径|
|218 4802351f7|route/neighbor_resolver_linux.go|M +24/−43|newNeighborResolver,LookupHostname,loadNeighborTable,subscribeNeighborUpdates|同  ≈1d596afa1|JJB-ARCH-03 同路径|
|218 4802351f7|route/neighbor_table_linux.go|M +19/−0|ReadNeighborEntries,SubscribeNeighborTable|同  ≈1d596afa1|JJB-ARCH-03 同路径|
|218 4802351f7|route/network.go|M +2/−0|ResetNetwork|改 eda056283 ≈9eea56364|JJB-ARCH-03 同路径|
|218 4802351f7|route/route.go|M +3/−22|PreMatch,prepareMatchMetadata,actionSniff|改 4464491bc ≈1d596afa1|JJB-ARCH-03 同路径|
|218 4802351f7|route/rule/rule_action.go|M +0/−2||改 153a88bf2 ≈1d596afa1|JJB-ARCH-03 同路径|
|218 4802351f7|transport/masque/client.go|M +1/−1|loop|改 3dde0fd05|ARCH-03/FIX-07 同路径|
|218 4802351f7|transport/masque/client_lx.go|M +27/−0|openTunnelLx|改 a14fccf20|ARCH-03/FIX-07 transport/masque/client.go|
|218 4802351f7|transport/trusttunnel/client.go|M +11/−18|session,Dial,Handshake|改 1a7092ed7 ≈c2c0b5aff|FIX-03 同路径|
|218 4802351f7|transport/trusttunnel/client_http2.go|M +4/−2|connectHTTP2|改 fb0899246 ≈c2c0b5aff|FIX-03 同路径|
|218 4802351f7|transport/trusttunnel/client_quic.go|M +23/−33|connectQUIC,connectQUICOnce,close,beginQUICDial,Context…|改 c9fb84d56 ≈c2c0b5aff|FIX-03 同路径|
|218 4802351f7|transport/v2rayxhttp/client.go|M +4/−4|NewClient|改 61884abf1 ≈c2c0b5aff|FIX-02 同路径|
|218 4802351f7|transport/v2rayxhttp/conn.go|M +3/−3|dialStreamOne,dialPacketUp|改 b9bc36c7f ≈c2c0b5aff|FIX-02 同路径|
|218 4802351f7|transport/v2rayxhttp/http3.go|M +24/−17|http3PathMTUDiscovery,newHTTP3Transport|同  ≈c2c0b5aff|FIX-02 同路径|
|218 4802351f7|transport/v2rayxhttp/http3_stub.go|M +3/−2|newHTTP3Transport|同  ≈c2c0b5aff|FIX-02 同路径|
|218 4802351f7|transport/v2rayxhttp/sniff_guard_lx.go|A +21/−0|sniffGuardRequestContext|改 f085786d2 ≈c2c0b5aff|FIX-02 transport/v2rayxhttp/conn.go|
|218 4802351f7|transport/wireguard/client_bind.go|M +13/−11|connect,Path|离 6df127451 ≈9eea56364|ARCH-01/FIX-01 同路径|
|218 4802351f7|transport/wireguard/endpoint.go|M +7/−7|Start|离 805852a33 ≈9eea56364|ARCH-01/FIX-01 同路径|
|218 4802351f7|transport/wireguard/handshake_burst_lx.go|M +36/−17|newHandshakeBurstFilter|改 b7cc4b827 ≈c2c0b5aff|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|218 4802351f7|transport/wireguard/quic_clienthello_utls_awg.go|M +11/−4|buildBrowserClientHello|同  ≈1d596afa1|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|219 df93115b0|option/acme.go|M +5/−5||同 c64c892a6 ≈1cf53eb4b|同路径|
|219 df93115b0|option/hysteria.go|M +1/−1||同 c64c892a6 ≈1cf53eb4b|同路径|
|219 df93115b0|option/hysteria2.go|M +9/−9||同 c64c892a6 ≈1cf53eb4b|同路径|
|219 df93115b0|option/openvpn.go|M +20/−20||改 805852a33 ≈1cf53eb4b|同路径|
|219 df93115b0|option/route.go|M +1/−1||改 c64c892a6 ≈1cf53eb4b|同路径|
|219 df93115b0|option/ssh.go|M +1/−1||同 c64c892a6 ≈1cf53eb4b|同路径|
|219 df93115b0|option/tailscale.go|M +1/−1||改 805852a33 ≈1cf53eb4b|FIX-08 同路径|
|219 df93115b0|option/tls.go|M +48/−48|ReplaceInboundTLSOptions|改 72815f8ab ≈1cf53eb4b|同路径|
|219 df93115b0|option/types.go|M +17/−0|UnmarshalJSONContext,DescribeSchema|同 c64c892a6 ≈1cf53eb4b|同路径|
|219 df93115b0|option/wireguard.go|M +7/−7||改 805852a33 ≈1cf53eb4b|ARCH-01/FIX-01 同路径|
|220 f3bf0b59c|adapter/platform.go|M +17/−0|UsePlatformAutoRedirect,CreateAutoRedirect,Close,UpdateRouteAddressSet|改 808543952 ≈071056b98|同路径|
|220 f3bf0b59c|common/srs/binary.go|M +4/−4|readDefaultRule,writeDefaultRule|改 b678b4e73 ≈071056b98|同路径|
|220 f3bf0b59c|common/srs/ip_cidr.go|M +41/−2|readPrefix,ReadPrefix,writePrefix,WritePrefix,WriteRouteAddressSet…|同 ea106ba86 ≈071056b98|同路径|
|220 f3bf0b59c|daemon/instance.go|M +1/−1|newInstance|改 ea106ba86 ≈071056b98|MEM-07 同路径|
|220 f3bf0b59c|experimental/boxdd/platform_linux.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 ea106ba86 ≈071056b98|同路径|
|220 f3bf0b59c|experimental/boxdd/platform_windows.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 ea106ba86 ≈071056b98|同路径|
|220 f3bf0b59c|experimental/libbox/config.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 ea106ba86 ≈071056b98|MEM-07 同路径|
|220 f3bf0b59c|experimental/libbox/platform.go|M +14/−0|UsePlatformAutoRedirect,CreateAutoRedirect,JudgeFlow,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 808543952 ≈071056b98|MEM-07 同路径|
|220 f3bf0b59c|experimental/libbox/redirect.go|A +121/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 2a8116efc ≈071056b98|MEM-07 同路径|
|220 f3bf0b59c|experimental/libbox/redirect_linux.go|A +153/−0|NewAutoRedirectService,Close,UpdateRouteAddressSet,JudgeFlow,NewConnectionEx…|改 3e4242977 ≈071056b98|MEM-07 同路径|
|220 f3bf0b59c|experimental/libbox/redirect_stub.go|A +9/−0|NewAutoRedirectService|改 ea106ba86 ≈071056b98|MEM-07 同路径|
|220 f3bf0b59c|experimental/libbox/service.go|M +74/−0|Close,UsePlatformAutoRedirect,CreateAutoRedirect,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 808543952 ≈071056b98|MEM-07 同路径|
|220 f3bf0b59c|option/tun.go|M +1/−0||改 eda056283 ≈071056b98|同路径|
|220 f3bf0b59c|protocol/tun/inbound.go|M +128/−95|RegisterInbound,NewInbound,Start,routeAddressSetPrefixes,JudgeFlow…|改 eda056283 ≈ea106ba86|ARCH-02 同路径|
|220 f3bf0b59c|protocol/tun/redirect_platform_linux.go|A +96/−0|newPlatformAutoRedirect,Start,routeAddressSetFileDescriptor,UpdateRouteAddressSet,Close|改 fb54d9ea4 ≈071056b98|ARCH-02 同路径|
|220 f3bf0b59c|protocol/tun/redirect_platform_other.go|A +12/−0|newPlatformAutoRedirect|同 ea106ba86 ≈071056b98|ARCH-02 同路径|
|221 e6e78f75e|protocol/anytls/client_metadata.go|D +0/−64|sessionClientOf,rewriteClientMetadata|离 183ce816d ≈0797627d7|未定位|
|221 e6e78f75e|protocol/anytls/inbound.go|M +11/−9|NewInbound|改 183ce816d ≈0797627d7|同路径|
|221 e6e78f75e|protocol/anytls/outbound.go|M +15/−38|NewOutbound,Start,createProxy,DialContext|改 6eb171cba ≈0797627d7|同路径|
|222 b678b4e73|common/ipset/set.go|A +149/−0|FromIPSet,FromRanges,Ranges4,Ranges6,Contains…|改 f82277765 ≈9018ba8aa|同路径|
|222 b678b4e73|common/srs/binary.go|M +86/−46|Read,Write,readRule,writeRule,readDefaultRule…|改 d93be091a ≈9018ba8aa|同路径|
|222 b678b4e73|common/srs/ip_set.go|M +63/−38|readIPSet,readIPSetAddr,writeIPSet,writeIPSetAddr|同 f82277765 ≈9018ba8aa|同路径|
|222 b678b4e73|common/srs/mmap.go|A +403/−0|writeMatcher,writeAdGuardMatcher,writeIPSet,WriteMmap,size…|同 f82277765 ≈9018ba8aa|同路径|
|222 b678b4e73|common/srs/mmap_stub.go|A +13/−0|mmapFile|同 f82277765 ≈9018ba8aa|同路径|
|222 b678b4e73|common/srs/mmap_unix.go|A +20/−0|mmapFile|同 f82277765 ≈9018ba8aa|同路径|
|222 b678b4e73|option/rule_set.go|M +3/−4||改 8c69b7b96 ≈9018ba8aa|同路径|
|222 b678b4e73|route/rule/rule_item_cidr.go|M +4/−3|NewIPCIDRItem,NewRawIPCIDRItem|改 d93be091a ≈9018ba8aa|JJB-ARCH-03 同路径|
|222 b678b4e73|route/rule/rule_set.go|M +1/−1|extractIPSetFromRule|改 f82277765 ≈9018ba8aa|JJB-ARCH-03 同路径|
|222 b678b4e73|route/rule/rule_set_local.go|M +1/−2|reloadFile|改 f0fbf236f ≈9018ba8aa|JJB-ARCH-03 同路径|
|222 b678b4e73|route/rule/rule_set_mmap_ios.go|A +44/−0|mmapRuleSet,writeAndMmapRuleSet|改 f82277765 ≈9018ba8aa|JJB-ARCH-03 同路径|
|222 b678b4e73|route/rule/rule_set_mmap_stub.go|A +14/−0|mmapRuleSet|改 f82277765 ≈9018ba8aa|JJB-ARCH-03 同路径|
|222 b678b4e73|route/rule/rule_set_remote.go|M +1/−1|loadBytes|改 f0fbf236f ≈9018ba8aa|JJB-ARCH-03 同路径|
|223 5a79bf7c9|adapter/experimental.go|M +1/−0|Flush|同 ce3073cd4 ≈d4906b8c5|同路径|
|223 5a79bf7c9|constant/timeout.go|M +14/−15||改 ce3073cd4 ≈1831b0e29|同路径|
|223 5a79bf7c9|dns/transport/fakeip/store.go|M +1/−4|Create|改 cf061a806 ≈ce3073cd4|FIX-04 同路径|
|223 5a79bf7c9|experimental/cachefile/cache.go|M +74/−57|New,Start,startCacheCleanup,start,resetDB|改 ce3073cd4 ≈ce3073cd4|JJB-ARCH-07 同路径|
|223 5a79bf7c9|experimental/cachefile/dns_cache.go|M +44/−91|StoreDNS,LoadDNSCache,queueDNSCacheSave,flushPendingDNSCache,flushPendingDNSCacheWith…|改 ce3073cd4 ≈d4906b8c5|JJB-ARCH-07 同路径|
|223 5a79bf7c9|experimental/cachefile/fakeip.go|M +99/−89|FakeIPMetadata,putFakeIPMetadata,queueFakeIP,putFakeIP,FakeIPLoad…|改 cf061a806 ≈ce3073cd4|JJB-ARCH-07 同路径|
|223 5a79bf7c9|experimental/cachefile/pending.go|A +152/−0|newPendingWrites,enqueueLocked,loopFlush,Flush,writePending…|改 ce3073cd4 ≈ce3073cd4|JJB-ARCH-07 同路径|
|223 5a79bf7c9|experimental/cachefile/rdrc.go|M +29/−67|RDRCTimeout,LoadRDRC,queueRDRC|改 ce3073cd4 ≈ce3073cd4|JJB-ARCH-07 同路径|
|223 5a79bf7c9|option/experimental.go|M +16/−8|import|改 ce3073cd4 ≈d4906b8c5|同路径|
|223 5a79bf7c9|service/oomkiller/service.go|M +1/−1|startTimer|改 eda056283 ≈d4906b8c5|同路径|
|223 5a79bf7c9|service/oomkiller/timer.go|M +12/−3|newAdaptiveTimer,poll,belowTrigger,releaseMemory|改 eda056283 ≈d4906b8c5|同路径|
|223 5a79bf7c9|service/oomkiller/timer_darwin.go|M +1/−4|releaseMemory|同 ce3073cd4 ≈d4906b8c5|未定位|
|224 6eb171cba|protocol/anytls/outbound.go|M +13/−1|RegisterOutbound,MultiplexEnabled,InterfaceUpdated,CloseIdleConnections|改 805852a33 ≈cd7b85f4f|同路径|
|225 805852a33|adapter/endpoint.go|M +6/−0|OnDemand,SetKeepIdleConnections|改 ad02246f6 ≈8d035c948|同路径|
|225 805852a33|common/urltest/urltest.go|M +2/−0|URLTest|改 ad02246f6 ≈8d035c948|同路径|
|225 805852a33|option/openconnect.go|M +1/−0||同 ad02246f6 ≈8d035c948|同路径|
|225 805852a33|option/openvpn.go|M +1/−0||改 c64c892a6 ≈8d035c948|同路径|
|225 805852a33|option/tailscale.go|M +1/−0||改 bcb605417 ≈8d035c948|FIX-08 同路径|
|225 805852a33|option/wireguard.go|M +1/−0||改 c64c892a6 ≈8d035c948|ARCH-01/FIX-01 同路径|
|225 805852a33|protocol/anytls/outbound.go|M +5/−1|InterfaceUpdated,SetKeepIdleConnections|改 961b56b17 ≈8d035c948|同路径|
|225 805852a33|protocol/openconnect/client.go|M +58/−4|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 bb3e3b132 ≈8d035c948|同路径|
|225 805852a33|protocol/openvpn/client.go|M +58/−4|NewClientEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 bb3e3b132 ≈8d035c948|同路径|
|225 805852a33|protocol/tailscale/endpoint.go|M +150/−0|NewEndpoint,postStart,watchState,InterfaceUpdated,OnDemand…|改 bb3e3b132 ≈8d035c948|FIX-08 同路径|
|225 805852a33|protocol/tailscale/port.go|M +1/−0|WritePackets|改 bb3e3b132 ≈8d035c948|FIX-08 同路径|
|225 805852a33|protocol/wireguard/endpoint.go|M +11/−0|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections|改 bb3e3b132 ≈8d035c948|ARCH-01/FIX-01 同路径|
|225 805852a33|route/reference.go|M +62/−8|NewReferenceManager,Start,update,applyKeepIdle|改 4cad1bebd ≈8d035c948|ARCH-05 同路径|
|225 805852a33|transport/wireguard/endpoint.go|M +65/−14|Start,DialContext,ListenPacket,SetIdle,resume…|离 bb3e3b132 ≈ce4f96db8|ARCH-01/FIX-01 同路径|
|225 805852a33|transport/wireguard/port.go|M +2/−1|PortMTU|离 3dde0fd05 ≈8d035c948|ARCH-01/FIX-01 同路径|
|226 808543952|adapter/platform.go|M +5/−5||改 ea106ba86 ≈e4ae5cc64|同路径|
|226 808543952|common/dialer/default.go|M +2/−2|dialAttribution|改 eda056283 ≈e4ae5cc64|同路径|
|226 808543952|common/process/searcher_darwin_shared.go|M +33/−22|find,parseDarwinConnectionEntry|同 f81347794 ≈e4ae5cc64|同路径|
|226 808543952|common/process/searcher_linux.go|M +2/−2|FindProcessInfo|改 e8517132b ≈e4ae5cc64|同路径|
|226 808543952|common/process/searcher_windows.go|M +35/−4|Close,getServiceDLLPath|改 a1b393461 ≈e4ae5cc64|同路径|
|226 808543952|daemon/started_service.go|M +4/−2|buildConnectionProto|改 f81347794 ≈e4ae5cc64|MEM-07 同路径|
|226 808543952|experimental/clashapi/connections.go|M +4/−4|MarshalJSON|同 f81347794 ≈e4ae5cc64|同路径|
|226 808543952|experimental/libbox/connection_owner_darwin.go|M +5/−2|FindConnectionOwner|改 f81347794 ≈e4ae5cc64|MEM-07 同路径|
|226 808543952|experimental/libbox/oom_report.go|M +4/−4|buildOOMConnection|改 f81347794 ≈e4ae5cc64|MEM-07 同路径|
|226 808543952|experimental/libbox/platform.go|M +9/−0|SetProcessPaths,ProcessPaths|改 d27f4b9f5 ≈e4ae5cc64|MEM-07 同路径|
|226 808543952|experimental/libbox/service.go|M +8/−4|FindConnectionOwner|改 d27f4b9f5 ≈e4ae5cc64|MEM-07 同路径|
|226 808543952|route/process_cache.go|M +7/−6|searchProcessInfo|改 f81347794 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|226 808543952|route/rule/rule_item_package_name.go|M +2/−2|NewPackageNameItem|同 f81347794 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|226 808543952|route/rule/rule_item_package_name_regex.go|M +2/−2|NewPackageNameRegexItem|同 f81347794 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|226 808543952|route/rule/rule_item_process_name.go|M +5/−2|NewProcessItem|改 f81347794 ≈eff903cb0|JJB-ARCH-03 同路径|
|226 808543952|route/rule/rule_item_process_path.go|M +3/−6|Match|改 f81347794 ≈eff903cb0|JJB-ARCH-03 同路径|
|226 808543952|route/rule/rule_item_process_path_regex.go|M +3/−2|NewProcessPathRegexItem|同 f81347794 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|226 808543952|service/powerreport/record.go|M +1/−1||同 f81347794 ≈e4ae5cc64|同路径|
|226 808543952|service/resolved/resolve1.go|M +6/−6|createMetadata,log,logRequest|改 f81347794 ≈e4ae5cc64|同路径|
|227 e8517132b|common/process/searcher_linux.go|M +20/−15|FindProcessInfo,resolveSocketByNetlink,findProcessPath,findProcessPaths,buildProcessPaths|改 f81347794 ≈c896a3dfa|同路径|
|228 4cad1bebd|route/reference.go|M +0/−5|update|改 ad02246f6 ≈9e81e3361|ARCH-05 同路径|
|229 eda056283|adapter/network.go|M +1/−0|ReleaseMemory|改 2a8116efc ≈ab0e167c1|同路径|
|229 eda056283|common/dialer/default.go|M +15/−12|NewDefault|改 f81347794 ≈ab0e167c1|同路径|
|229 eda056283|common/listener/listener_udp.go|M +1/−0|DialContext|改 6d4100a29 ≈1f18ded09|同路径|
|229 eda056283|common/listener/socket_buffer_bsd.go|A +20/−0|import,OnceValue,SysctlUint32,sbreserve|同 6d4100a29 ≈ab0e167c1|同路径|
|229 eda056283|common/listener/socket_buffer_other.go|A +11/−0|UDPSocketBufferSize|同 6d4100a29 ≈ab0e167c1|同路径|
|229 eda056283|constant/network.go|M +2/−0||同 9e27f3413 ≈ab0e167c1|同路径|
|229 eda056283|experimental/deprecated/constants.go|M +10/−0||改 6d4100a29 ≈ab0e167c1|同路径|
|229 eda056283|experimental/libbox/setup.go|M +1/−1|ReloadSetupOptions|改 6d4100a29 ≈ab0e167c1|MEM-07 同路径|
|229 eda056283|option/tun.go|M +3/−1||改 ea106ba86 ≈ab0e167c1|同路径|
|229 eda056283|protocol/tun/inbound.go|M +27/−3|NewInbound,Start|改 bcb605417 ≈ab0e167c1|ARCH-02 同路径|
|229 eda056283|route/conn.go|M +123/−27|Start,CloseAll,NewConnection,NewPacketConnection,packetConnectionCopy…|改 6d4100a29 ≈6d4100a29|MEM-05 同路径|
|229 eda056283|route/network.go|M +10/−0|FlushSystemDNSCache,ReleaseMemory|改 2a8116efc ≈ab0e167c1|JJB-ARCH-03 同路径|
|229 eda056283|route/splice.go|A +321/−0|unwrapSpliceTarget,spliceClose,spliceConnection,unwrapSpliceSource,takeCached…|同 6d4100a29 ≈ab0e167c1|JJB-ARCH-03 同路径|
|229 eda056283|service/oomkiller/promote.go|M +3/−3|PromoteDraft,draftNotable,promoteDirectory|同 6d4100a29 ≈ab0e167c1|同路径|
|229 eda056283|service/oomkiller/recorder.go|M +1/−1|WriteReport|改 6d4100a29 ≈ab0e167c1|同路径|
|229 eda056283|service/oomkiller/service.go|M +13/−3|NewService,MemoryPressure,startTimer|改 bb3e3b132 ≈ab0e167c1|同路径|
|229 eda056283|service/oomkiller/timer.go|M +101/−13|buildTimerConfig,newAdaptiveTimer,poll,releaseIdleMemory,hasMeaningfulDrop…|改 ce3073cd4 ≈ab0e167c1|同路径|
|230 bb3e3b132|include/openconnect_stub.go|M +0/−3||同 f312124af ≈ea1d4fbac|同路径|
|230 bb3e3b132|include/openvpn_stub.go|M +0/−6||同 f312124af ≈ea1d4fbac|同路径|
|230 bb3e3b132|protocol/openconnect/client.go|M +12/−10|NewEndpoint,Start|改 3dde0fd05 ≈ea1d4fbac|同路径|
|230 bb3e3b132|protocol/openvpn/client.go|M +12/−10|NewClientEndpoint,Start|改 3dde0fd05 ≈ea1d4fbac|同路径|
|230 bb3e3b132|protocol/openvpn/server.go|M +12/−9|NewServerEndpoint,validateServerTopology,Start|改 3dde0fd05 ≈ea1d4fbac|同路径|
|230 bb3e3b132|protocol/tailscale/certificate.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/certificate_provider.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/dns_transport.go|M +1/−1||改 d27f4b9f5 ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/endpoint.go|M +32/−139|NewEndpoint,Start,postStart,DialContext,listenPacketWithAddress…|改 bcb605417 ≈383b046cb|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/hostinfo_tvos.go|M +1/−1||离 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/ping.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/port.go|M +1/−1||改 bcb605417 ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/status.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/taildrop.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/taildrop_send.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tailssh/recording.go|M +1/−1||离 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tailssh/server.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tailssh/server_helper_unix.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tailssh/server_helper_windows.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tailssh/session.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tailssh/session_android.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tailssh/session_ios.go|M +1/−1||同 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tailssh/session_platform.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tailssh/session_unix.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tailssh/session_windows.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tailssh/switch_user_linux.go|M +1/−1||同 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tailssh/switch_user_other.go|M +1/−1||同 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tailssh/user.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tailssh/user_android.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tailssh/user_unix.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tailssh/user_windows.go|M +1/−1||改 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tun_device_unix.go|M +1/−1||离 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/tailscale/tun_device_windows.go|M +1/−1||离 f312124af ≈ea1d4fbac|FIX-08 同路径|
|230 bb3e3b132|protocol/wireguard/endpoint.go|M +5/−1|NewEndpoint,Start|改 bcb605417 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|230 bb3e3b132|service/derp/service.go|M +1/−1||改 bcb605417 ≈ea1d4fbac|同路径|
|230 bb3e3b132|service/oomkiller/service.go|M +8/−0|NewService,MemoryPressure|改 ce3073cd4 ≈ea1d4fbac|同路径|
|230 bb3e3b132|transport/openconnect/device.go|M +31/−17|NewDevice,newStack|离 3dde0fd05 ≈383b046cb|未定位|
|230 bb3e3b132|transport/openconnect/device_stack.go|M +44/−269|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 3dde0fd05 ≈ea1d4fbac|未定位|
|230 bb3e3b132|transport/openconnect/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 f312124af ≈ea1d4fbac|未定位|
|230 bb3e3b132|transport/openconnect/device_system_stack.go|M +1/−7|newSystemStackDevice|离 3dde0fd05 ≈383b046cb|未定位|
|230 bb3e3b132|transport/openvpn/device.go|M +31/−17|NewDevice,newStack|离 3dde0fd05 ≈383b046cb|未定位|
|230 bb3e3b132|transport/openvpn/device_stack.go|M +41/−266|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 3dde0fd05 ≈ea1d4fbac|未定位|
|230 bb3e3b132|transport/openvpn/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 f312124af ≈ea1d4fbac|未定位|
|230 bb3e3b132|transport/openvpn/device_system_stack.go|M +1/−7|newSystemStackDevice|离 3dde0fd05 ≈383b046cb|未定位|
|230 bb3e3b132|transport/wireguard/device.go|M +26/−5|NewDevice,newStack,deviceAddresses|离 2bebcb1d1 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|230 bb3e3b132|transport/wireguard/device_stack.go|M +58/−239|DialContext,bindAddress,SetDevice,File,Read…|离 2bebcb1d1 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|230 bb3e3b132|transport/wireguard/device_stack_gonet.go|D +0/−79|DialTCPWithBind|离 f312124af ≈f312124af|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|230 bb3e3b132|transport/wireguard/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 f312124af ≈ea1d4fbac|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|230 bb3e3b132|transport/wireguard/device_system.go|M +1/−16|newSystemDevice|离 2bebcb1d1 ≈383b046cb|ARCH-01/FIX-01 同路径|
|230 bb3e3b132|transport/wireguard/device_system_stack.go|M +68/−192|newSystemStackDevice,Write,Close,writeStack,isLocalDestination…|离 2bebcb1d1 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|230 bb3e3b132|transport/wireguard/endpoint.go|M +17/−11|NewEndpoint,Initialize,Close|离 f388efb1c ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|231 bcb605417|adapter/router.go|M +4/−8|JudgeFlow|改 7047f9b84 ≈3adaf962a|同路径|
|231 bcb605417|cmd/sing-box/cmd_generate_tailcat.go|A +42/−0|init,generateTailcatKey|同 d9e9e216f ≈0dc59c075|同路径|
|231 bcb605417|constant/proxy.go|M +3/−0|ProxyDisplayName|改 3dde0fd05 ≈0dc59c075|同路径|
|231 bcb605417|include/registry.go|M +2/−0|InboundRegistry,OutboundRegistry|改 3dde0fd05 ≈0dc59c075|同路径|
|231 bcb605417|include/tailscale.go|M +10/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 d9e9e216f ≈0dc59c075|FIX-08 同路径|
|231 bcb605417|include/tailscale_stub.go|M +14/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 d9e9e216f ≈0dc59c075|FIX-08 同路径|
|231 bcb605417|option/tailcat.go|A +74/−0|MarshalJSON,UnmarshalJSON,DescribeSchema|改 d9e9e216f ≈0dc59c075|同路径|
|231 bcb605417|option/tailscale.go|M +2/−0||改 c64c892a6 ≈0dc59c075|FIX-08 同路径|
|231 bcb605417|protocol/openconnect/endpoint.go|M +1/−1|judgeOpenConnectFlow|改 7047f9b84 ≈3adaf962a|同路径|
|231 bcb605417|protocol/openvpn/endpoint.go|M +1/−1|judgeOpenVPNFlow|改 7047f9b84 ≈4b95aeefe|同路径|
|231 bcb605417|protocol/tailscale/endpoint.go|M +13/−135|Start,start,listenPacket,postStart|改 f388efb1c ≈0dc59c075|FIX-08 同路径|
|231 bcb605417|protocol/tailscale/port.go|M +1/−1|JudgeFlow|改 3dde0fd05 ≈3adaf962a|FIX-08 同路径|
|231 bcb605417|protocol/tailscale/system_binding.go|A +149/−0|newSystemBinding,hooks,watch|离 d9e9e216f ≈0dc59c075|FIX-08 同路径|
|231 bcb605417|protocol/tailscale/tailcat_derp.go|A +171/−0|newTailcatDERP,start,resolve,fetchMap,staleOr…|改 fa3defc03 ≈0dc59c075|FIX-08 同路径|
|231 bcb605417|protocol/tailscale/tailcat_disco.go|A +101/−0|isTailcatMeowPacket,isTailcatMeowedPacket,encodeTailcatMeowPing,encodeTailcatMeowed,parseTailcatMeowPing…|离 d9e9e216f ≈0dc59c075|FIX-08 同路径|
|231 bcb605417|protocol/tailscale/tailcat_inbound.go|A +248/−0|RegisterTailcatInbound,NewTailcatInbound,PublicKey,UserPublicKeys,References…|改 d9e9e216f ≈d9e9e216f|FIX-08 同路径|
|231 bcb605417|protocol/tailscale/tailcat_key.go|A +74/−0|NewTailcatPrivateKey,TailcatPublicKey,TailcatDiscoPrivateKey,DecodeTailcatKey,EncodeTailcatKey…|改 d9e9e216f ≈0dc59c075|FIX-08 同路径|
|231 bcb605417|protocol/tailscale/tailcat_node.go|A +639/−0|newTailcatNode,buildFilter,start,close,selfNode…|改 d9e9e216f ≈0dc59c075|FIX-08 同路径|
|231 bcb605417|protocol/tailscale/tailcat_outbound.go|A +438/−0|RegisterTailcatOutbound,NewTailcatOutbound,Start,closeNodeLocked,acquire…|改 d9e9e216f ≈0dc59c075|FIX-08 同路径|
|231 bcb605417|protocol/tun/inbound.go|M +1/−1|JudgeFlow|改 ee6aed872 ≈c07264ab1|ARCH-02 同路径|
|231 bcb605417|protocol/wireguard/endpoint.go|M +1/−1|JudgeFlow|改 4464491bc ≈3adaf962a|ARCH-01/FIX-01 同路径|
|231 bcb605417|service/derp/service.go|M +40/−0|NewService,Start|改 f312124af ≈0dc59c075|同路径|
|233 a1b393461|common/process/searcher_windows.go|M +1/−1|Close|改 f81347794 ≈0b0b9e884|同路径|
|234 8c69b7b96|option/rule.go|M +2/−2||改 d93be091a ≈66019b502|同路径|
|234 8c69b7b96|option/rule_dns.go|M +2/−2||改 d93be091a ≈66019b502|同路径|
|234 8c69b7b96|option/rule_set.go|M +2/−2||改 d93be091a ≈66019b502|同路径|
|234 8c69b7b96|schema/generator.go|M +33/−14|Describe,FlattenStruct,taggedFieldNode|改 d93be091a ≈66019b502|同路径|
|234 8c69b7b96|schema/schema.go|M +33/−0|DurationNode,IPAddressNode,IPPrefixNode,IPAddressOrPrefixNode|同 f3f754ddb ≈66019b502|同路径|
|235 6409f3e84|common/sniff/dns.go|M +65/−19|StreamDomainNameQuery,DomainNameQuery,verifyDNSQueryHeader|同 85180476a ≈55167590a|同路径|
|236 ee6aed872|protocol/tun/inbound.go|M +3/−0|routeAddressSetPrefixes|改 2a8116efc ≈18faa1fe5|ARCH-02 同路径|
|237 f30cfe8db|common/badhttp/badhttp.go|A +36/−0|ReadRequest,URLSetPath,ParseBasicAuth,SourceAddress,ForwardedSource|改 868bd4428 ≈736f6d227|同路径|
|237 f30cfe8db|common/httpclient/http3_transport.go|M +20/−15|newHTTP3RoundTripper,markH3Broken,NewQUICConfig|改 868bd4428 ≈736f6d227|ARCH-06 同路径|
|237 f30cfe8db|common/sniff/http.go|M +2/−2|ReadRequest,NewReader|同 868bd4428 ≈736f6d227|同路径|
|237 f30cfe8db|dns/transport/https.go|M +2/−2|NewHTTPS|改 961b56b17 ≈736f6d227|FIX-04 同路径|
|237 f30cfe8db|dns/transport/quic/http3.go|M +2/−2|NewHTTP3|改 868bd4428 ≈736f6d227|FIX-04 同路径|
|237 f30cfe8db|include/quic.go|M +1/−0||改 3dde0fd05 ≈736f6d227|同路径|
|237 f30cfe8db|option/http.go|M +54/−17|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext,unmarshalHTTPClientVersionOptions,unmarshalHTTPVersionOptions…|改 868bd4428 ≈736f6d227|同路径|
|237 f30cfe8db|option/simple.go|M +85/−3|Versions,MarshalJSON,UnmarshalJSONContext,DescribeSchema|改 868bd4428 ≈736f6d227|同路径|
|237 f30cfe8db|protocol/http/inbound.go|M +80/−19|NewInbound,Start,startHTTP3,NewConnection|改 3dde0fd05 ≈868bd4428|FIX-06 同路径|
|237 f30cfe8db|protocol/http/outbound.go|M +99/−16|RegisterOutbound,NewOutbound,MultiplexEnabled,InterfaceUpdated,Start|改 3dde0fd05 ≈7880f4cc8|FIX-06 同路径|
|237 f30cfe8db|protocol/http/quic/inbound_init.go|A +111/−0|init,SendDatagram,Close|离 3dde0fd05 ≈736f6d227|FIX-06 transport/http/forward.go|
|237 f30cfe8db|protocol/hysteria2/realm.go|M +2/−2|NewRealmService|改 868bd4428 ≈736f6d227|同路径|
|237 f30cfe8db|protocol/mixed/inbound.go|M +31/−19|NewInbound,Start,newConnection|改 868bd4428 ≈868bd4428|同路径|
|237 f30cfe8db|protocol/naive/inbound.go|M +3/−3|ServeHTTP|改 868bd4428 ≈736f6d227|同路径|
|237 f30cfe8db|service/ssmapi/api.go|M +2/−2|Route|同 868bd4428 ≈736f6d227|同路径|
|237 f30cfe8db|transport/http/capsule.go|A +402/−0|readVarint,decodeVarint,varintLen,putVarint,readDatagramCapsule…|改 3dde0fd05 ≈736f6d227|FIX-06 同路径|
|237 f30cfe8db|transport/http/client.go|A +403/−0|NewClient,ResolveVersion,MultiplexEnabled,http3Available,markHTTP3Broken…|改 3dde0fd05 ≈736f6d227|FIX-06 同路径|
|237 f30cfe8db|transport/http/client_h2.go|A +127/−0|acquireHTTP2,connectHTTP2,roundTripHTTP2,connectAndClose|改 3dde0fd05 ≈736f6d227|FIX-06 同路径|
|237 f30cfe8db|transport/http/client_h3.go|A +331/−0|init,newHTTP3Client,acquire,openStream,DialContext…|改 3dde0fd05 ≈736f6d227|FIX-06 同路径|
|237 f30cfe8db|transport/http/connect_udp.go|A +178/−0|parseConnectUDPTarget,connectUDPURL,requestIsConnectUDP,serveConnectUDP,connectUDPHTTP1…|改 3dde0fd05 ≈736f6d227|FIX-06 同路径|
|237 f30cfe8db|transport/http/extended_connect.go|A +14/−0|init|离 40f41693e ≈736f6d227|FIX-06 transport/http/client.go|
|237 f30cfe8db|transport/http/forward.go|A +250/−0|closed,readResponse,closeErr,openUpstream,serveForward…|改 3dde0fd05 ≈736f6d227|FIX-06 同路径|
|237 f30cfe8db|transport/http/header.go|A +82/−0|〔略〕|同 868bd4428 ≈736f6d227|FIX-06 同路径|
|237 f30cfe8db|transport/http/reader.go|A +65/−0|NewReader,setLimit,cachedConn,Read|同 868bd4428 ≈736f6d227|FIX-06 同路径|
|237 f30cfe8db|transport/http/server.go|A +124/−0|NewServer,ServeConnection,HTTP3Handler,finishConnection|改 3dde0fd05 ≈736f6d227|FIX-06 同路径|
|237 f30cfe8db|transport/http/server_conn.go|A +173/−0|serve,serveRequest,serveConnect,reject,rejectAndClose…|改 3dde0fd05 ≈736f6d227|FIX-06 同路径|
|237 f30cfe8db|transport/http/server_h2.go|A +277/−0|isHTTP2Preface,ConnectionState,serveHTTP2,ServeHTTP,serveConnect…|改 3dde0fd05 ≈736f6d227|FIX-06 同路径|
|237 f30cfe8db|transport/http/stream_conn.go|A +108/−0|Read,Write,wrapError,CloseWrite,Close…|离 868bd4428 ≈736f6d227|FIX-06 同路径|
|237 f30cfe8db|transport/v2raygrpclite/server.go|M +2/−2|ServeHTTP|改 868bd4428 ≈736f6d227|同路径|
|237 f30cfe8db|transport/v2rayhttp/client.go|M +2/−2|NewClient|改 868bd4428 ≈736f6d227|同路径|
|237 f30cfe8db|transport/v2rayhttp/server.go|M +2/−2|ServeHTTP|改 868bd4428 ≈736f6d227|同路径|
|237 f30cfe8db|transport/v2rayhttpupgrade/client.go|M +2/−2|NewClient|改 868bd4428 ≈736f6d227|同路径|
|237 f30cfe8db|transport/v2rayhttpupgrade/server.go|M +2/−2|ServeHTTP|同 868bd4428 ≈736f6d227|同路径|
|237 f30cfe8db|transport/v2raywebsocket/client.go|M +2/−2|NewClient|改 868bd4428 ≈736f6d227|同路径|
|237 f30cfe8db|transport/v2raywebsocket/server.go|M +2/−2|ServeHTTP|同 868bd4428 ≈736f6d227|同路径|
|238 cf061a806|adapter/fakeip.go|M +0/−1||改 6af55741a ≈6af55741a|同路径|
|238 cf061a806|dns/transport/fakeip/memory.go|M +0/−3|FakeIPSaveMetadata,FakeIPSaveMetadataAsync|改 6af55741a ≈6af55741a|FIX-04 同路径|
|238 cf061a806|dns/transport/fakeip/store.go|M +42/−24|broadcastAddress,nextAddress,Create|改 ce3073cd4 ≈6af55741a|FIX-04 同路径|
|238 cf061a806|experimental/cachefile/fakeip.go|M +12/−18|FakeIPMetadata,FakeIPSaveMetadataAsync,FakeIPStoreAsync,queueFakeIP,putFakeIP…|改 ce3073cd4 ≈6af55741a|JJB-ARCH-07 同路径|
|239 3dde0fd05|constant/proxy.go|M +6/−0|ProxyDisplayName|改 d9e9e216f ≈93ac25d89|同路径|
|239 3dde0fd05|include/quic.go|M +0/−1||同 868bd4428 ≈93ac25d89|同路径|
|239 3dde0fd05|include/registry.go|M +2/−0|EndpointRegistry|改 d9e9e216f ≈93ac25d89|同路径|
|239 3dde0fd05|option/masque.go|A +121/−0|ResolvedVersion,MarshalJSON,UnmarshalJSONContext,DescribeSchema,Versions|改 17aa3ddf6 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|239 3dde0fd05|protocol/http/inbound.go|M +3/−23|NewInbound,Start|改 868bd4428 ≈93ac25d89|FIX-06 同路径|
|239 3dde0fd05|protocol/http/outbound.go|M +2/−48|NewOutbound|改 961b56b17 ≈1b5ff60a4|FIX-06 同路径|
|239 3dde0fd05|protocol/http/quic/inbound_init.go|D +0/−111|init,SendDatagram,Close|离 868bd4428 ≈93ac25d89|FIX-06 transport/http/forward.go|
|239 3dde0fd05|protocol/masque/client.go|A +374/−0|NewClientEndpoint,Start,UpdateConfiguration,WriteInboundBuffers,InterfaceUpdated…|改 f388efb1c ≈1b5ff60a4|ARCH-03/FIX-07 同路径|
|239 3dde0fd05|protocol/masque/endpoint.go|A +122/−0|RegisterEndpoint,newDeviceOptions,newConnection,newPacketConnection,newDNSPacket…|改 2bebcb1d1 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|239 3dde0fd05|protocol/masque/server.go|A +325/−0|NewServerEndpoint,resolve,Start,NewConnection,WriteInboundBuffers…|改 2bebcb1d1 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|239 3dde0fd05|protocol/openconnect/client.go|M +14/−11|NewEndpoint,handleTunnelConfiguration,Start|改 f388efb1c ≈93ac25d89|同路径|
|239 3dde0fd05|protocol/openvpn/client.go|M +18/−11|NewClientEndpoint,handleTunnelConfiguration,Start|改 f388efb1c ≈93ac25d89|同路径|
|239 3dde0fd05|protocol/openvpn/server.go|M +14/−12|NewServerEndpoint,Start,writeRouteMisses|改 2bebcb1d1 ≈93ac25d89|同路径|
|239 3dde0fd05|protocol/tailscale/port.go|M +1/−1|WritePackets|改 4464491bc ≈93ac25d89|FIX-08 同路径|
|239 3dde0fd05|transport/device/device.go|A +194/−0|New,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|改 2bebcb1d1 ≈93ac25d89|同路径|
|239 3dde0fd05|transport/device/stack.go|A +148/−0|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|改 2bebcb1d1 ≈93ac25d89|同路径|
|239 3dde0fd05|transport/device/system.go|A +375/−0|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|改 2bebcb1d1 ≈17aa3ddf6|同路径|
|239 3dde0fd05|transport/device/system_stack.go|A +116/−0|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|改 2bebcb1d1 ≈93ac25d89|同路径|
|239 3dde0fd05|transport/http/capsule.go|M +39/−26|readVarint,ReadVarint,decodeVarint,DecodeVarint,varintLen…|改 2bebcb1d1 ≈93ac25d89|FIX-06 同路径|
|239 3dde0fd05|transport/http/client.go|M +92/−72|NewClientWithTLS,NewClient,ResetConnections,connect,buildRequestHeader…|改 40f41693e ≈1b5ff60a4|FIX-06 同路径|
|239 3dde0fd05|transport/http/client_h2.go|M +1/−10|connectHTTP2,roundTripHTTP2|改 40f41693e ≈93ac25d89|FIX-06 同路径|
|239 3dde0fd05|transport/http/client_h3.go|M +13/−19|newHTTP3Client,openStream,DialContext,ListenPacket,OpenTunnel…|改 868bd4428 ≈93ac25d89|FIX-06 同路径|
|239 3dde0fd05|transport/http/connect_udp.go|M +3/−78|parseConnectUDPTarget,connectUDPURL,serveConnectUDP,connectUDPHTTP1,connectUDPHTTP2…|改 868bd4428 ≈93ac25d89|FIX-06 同路径|
|239 3dde0fd05|transport/http/forward.go|M +2/−2|serveForward|改 868bd4428 ≈93ac25d89|FIX-06 同路径|
|239 3dde0fd05|transport/http/server.go|M +33/−3|NewServer,ServeConnection,HTTP3Handler,ConfigureTLS,ListenHTTP3|改 868bd4428 ≈93ac25d89|FIX-06 同路径|
|239 3dde0fd05|transport/http/server_conn.go|M +28/−21|serveRequest,serveConnect,reject,rejectAndClose,writeReject|改 868bd4428 ≈93ac25d89|FIX-06 同路径|
|239 3dde0fd05|transport/http/server_h2.go|M +28/−17|ServeHTTP|改 fa3defc03 ≈93ac25d89|FIX-06 同路径|
|239 3dde0fd05|transport/http/server_h3.go|A +109/−0|init,SendDatagram,Close|改 17aa3ddf6 ≈93ac25d89|FIX-06 同路径|
|239 3dde0fd05|transport/http/tunnel_client.go|A +170/−0|OpenTunnel,openTunnel,openTunnelHTTP1AndClose,openTunnelHTTP1,openTunnelHTTP2…|改 40f41693e ≈93ac25d89|FIX-06 同路径|
|239 3dde0fd05|transport/http/tunnel_server.go|A +160/−0|authenticate,upgradeTunnelHandler,Request,Source,Accept…|改 17aa3ddf6 ≈93ac25d89|FIX-06 同路径|
|239 3dde0fd05|transport/masque/capsule.go|A +166/−0|Contains,parseAddresses,parseVersion,parseRoutes,appendAddress…|改 17aa3ddf6 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|239 3dde0fd05|transport/masque/client.go|A +478/−0|NewClient,Start,Close,notifyStateLocked,loop…|改 2bebcb1d1 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|239 3dde0fd05|transport/masque/icmp.go|A +59/−0|packetAddresses,isControlProtocol,decrementHopLimit,buildICMPError|同 17aa3ddf6 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|239 3dde0fd05|transport/masque/pool.go|A +63/−0|newAddressPool,usable,allocate,release|改 17aa3ddf6 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|239 3dde0fd05|transport/masque/server.go|A +432/−0|NewServer,NewTunnelRequest,releaseSession,lookup,Contains…|改 2bebcb1d1 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|239 3dde0fd05|transport/masque/session.go|A +249/−0|newSession,run,loopDatagram,loopSend,loopCapsule…|改 2bebcb1d1 ≈17aa3ddf6|ARCH-03/FIX-07 同路径|
|239 3dde0fd05|transport/masque/template.go|A +237/−0|ParseTemplate,Expand,Match,parseTarget|同 17aa3ddf6 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|239 3dde0fd05|transport/openconnect/configuration.go|A +42/−0|import,const|改 2bebcb1d1 ≈93ac25d89|同路径|
|239 3dde0fd05|transport/openconnect/device.go|D +0/−220|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离 f312124af ≈93ac25d89|未定位|
|239 3dde0fd05|transport/openconnect/device_stack.go|D +0/−147|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离 f312124af ≈93ac25d89|未定位|
|239 3dde0fd05|transport/openconnect/device_system.go|D +0/−356|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 17aa3ddf6 ≈17aa3ddf6|未定位|
|239 3dde0fd05|transport/openconnect/device_system_stack.go|D +0/−116|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 f312124af ≈93ac25d89|未定位|
|239 3dde0fd05|transport/openvpn/configuration.go|A +37/−0|const|改 2bebcb1d1 ≈93ac25d89|同路径|
|239 3dde0fd05|transport/openvpn/device.go|D +0/−228|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离 f312124af ≈93ac25d89|未定位|
|239 3dde0fd05|transport/openvpn/device_stack.go|D +0/−156|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离 f312124af ≈93ac25d89|未定位|
|239 3dde0fd05|transport/openvpn/device_system.go|D +0/−377|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 17aa3ddf6 ≈17aa3ddf6|未定位|
|239 3dde0fd05|transport/openvpn/device_system_stack.go|D +0/−117|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 f312124af ≈93ac25d89|未定位|
|239 3dde0fd05|transport/wireguard/port.go|M +1/−1|WritePackets|离 4464491bc ≈93ac25d89|ARCH-01/FIX-01 同路径|
|240 72815f8ab|common/httpclient/apple_transport_darwin.go|M +73/−40|verifyApplePinnedPublicKeySHA256,splitApplePinnedHashes,box_apple_http_verify_public_key_sha256,verifyApplePinnedCertificate,box_apple_http_verify_pinned_certificate…|改 5935461bf ≈d1979042c|ARCH-06 同路径|
|240 72815f8ab|common/httpclient/apple_transport_darwin.h|M +7/−3||同 5935461bf ≈d1979042c|ARCH-06 同路径|
|240 72815f8ab|common/tls/apple_client_platform.go|M +2/−2|ClientHandshake|同 5935461bf ≈d1979042c|LXPORT-04 同路径|
|240 72815f8ab|common/tls/std_client.go|M +20/−14|newSTDClient,verifyConnection,VerifyPublicKeySHA256,VerifyPinnedCertificate|改 961b56b17 ≈5935461bf|LXPORT-04 同路径|
|240 72815f8ab|common/tls/std_server.go|M +8/−3|NewSTDServer|改 5935461bf ≈5935461bf|LXPORT-04 同路径|
|240 72815f8ab|common/tls/system_client.go|M +2/−2|ValidateSystemTLSOptions|改 5935461bf ≈d1979042c|LXPORT-04 同路径|
|240 72815f8ab|common/tls/system_client_engine.go|M +4/−1|clone,newSystemTLSConfig|改 5935461bf ≈d1979042c|LXPORT-04 同路径|
|240 72815f8ab|common/tls/utls_client.go|M +3/−3|newUTLSClient|改 961b56b17 ≈d1979042c|LXPORT-04 同路径|
|240 72815f8ab|common/tls/windows_client.go|M +2/−2|ClientHandshake|改 5935461bf ≈d1979042c|LXPORT-04 同路径|
|240 72815f8ab|option/tls.go|M +2/−0||改 c64c892a6 ≈d1979042c|同路径|
|241 40f41693e|transport/http/client.go|M +1/−0|New|改 868bd4428 ≈fdbdb5cad|FIX-06 同路径|
|241 40f41693e|transport/http/client_h2.go|M +5/−10|acquireHTTP2,roundTripHTTP2|改 868bd4428 ≈fdbdb5cad|FIX-06 同路径|
|241 40f41693e|transport/http/client_h2_legacy.go|A +34/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip|离 af69705ff ≈fdbdb5cad|FIX-06 同路径|
|241 40f41693e|transport/http/client_h2_wrap.go|A +47/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip,http2RoundTrip…|离 af69705ff ≈fdbdb5cad|FIX-06 同路径|
|241 40f41693e|transport/http/extended_connect.go|D +0/−14|init|离 868bd4428 ≈fdbdb5cad|FIX-06 transport/http/client.go|
|241 40f41693e|transport/http/extended_connect_legacy.go|A +18/−0|init|改 af69705ff ≈fdbdb5cad|FIX-06 同路径|
|241 40f41693e|transport/http/extended_connect_wrap_badlinkname.go|A +17/−0|init|改 af69705ff ≈fdbdb5cad|FIX-06 transport/http/client.go|
|241 40f41693e|transport/http/extended_connect_wrap_stub.go|A +5/−0||离 af69705ff ≈fdbdb5cad|FIX-06 transport/http/client.go|
|241 40f41693e|transport/http/tunnel_client.go|M +4/−1|openTunnel|改 17aa3ddf6 ≈fdbdb5cad|FIX-06 同路径|
|241 40f41693e|transport/v2rayhttp/force_close_go127.go|M +1/−1||离 af69705ff ≈bc74b2031|同路径|
|241 40f41693e|transport/v2rayhttp/force_close_go127_stub.go|M +1/−1||离 af69705ff ≈bc74b2031|同路径|
|241 40f41693e|transport/v2rayhttp/force_close_legacy.go|M +1/−1||离 af69705ff ≈bc74b2031|同路径|
|243 2a8116efc|adapter/network.go|M +2/−0|RegisterBridgeInterface,BridgeInterfaces|改 d27f4b9f5 ≈3b5ae7770|同路径|
|243 2a8116efc|experimental/libbox/redirect.go|M +3/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 ea106ba86 ≈3b5ae7770|MEM-07 同路径|
|243 2a8116efc|protocol/bridge/backend_linux.go|M +49/−99|newBackend,Start,start,startPlatform,batchReadLoop…|改 b72f5b80a ≈3b5ae7770|同路径|
|243 2a8116efc|protocol/bridge/netfilter_linux.go|M +149/−21|cleanupBridgeIptablesTable,setupBridgeFamily,removeBridgeFamily,bridgeFamilyRoute,bridgeFamilyRules…|改 b72f5b80a ≈3b5ae7770|同路径|
|243 2a8116efc|protocol/bridge/service_linux.go|M +23/−66|start,syncEgressFamilyLocked,Close|改 b72f5b80a ≈3b5ae7770|同路径|
|243 2a8116efc|protocol/tun/inbound.go|M +1/−0|Start|改 7047f9b84 ≈3b5ae7770|ARCH-02 同路径|
|243 2a8116efc|route/network.go|M +16/−0|AutoRedirectOutputMark,RegisterBridgeInterface,BridgeInterfaces|改 7047f9b84 ≈3b5ae7770|JJB-ARCH-03 同路径|
|244 d93be091a|cmd/internal/tun_bench/main.go|D +0/−284|main,main0,runTests,testOnce,Write|离 13a1721a3 ≈83780b4a1|未定位|
|244 d93be091a|cmd/sing-box/cmd_geoip_export.go|M +9/−2|geoipExport|改 13a1721a3 ≈83780b4a1|同路径|
|244 d93be091a|common/srs/binary.go|M +9/−15|readDefaultRule,writeRuleItemUint16,writeRuleItemCIDR|改 fa3defc03 ≈83780b4a1|同路径|
|244 d93be091a|option/rule.go|M +2/−2||改 d27f4b9f5 ≈83780b4a1|同路径|
|244 d93be091a|option/rule_dns.go|M +2/−2||改 d27f4b9f5 ≈83780b4a1|同路径|
|244 d93be091a|option/rule_set.go|M +2/−2||改 f82277765 ≈83780b4a1|同路径|
|244 d93be091a|route/rule/rule_item_cidr.go|M +12/−19|NewIPCIDRItem|同 f82277765 ≈83780b4a1|JJB-ARCH-03 同路径|
|244 d93be091a|schema/generator.go|M +8/−13|FlattenStruct,taggedFieldNode|改 f3f754ddb ≈83780b4a1|同路径|
|245 d27f4b9f5|adapter/dns.go|M +6/−0|ServerAddresses,SearchDomains|改 931cb8944 ≈012bf35a2|同路径|
|245 d27f4b9f5|adapter/network.go|M +6/−5|NormalizeWIFIBSSID|改 7047f9b84 ≈012bf35a2|同路径|
|245 d27f4b9f5|dns/transport/dhcp/dhcp.go|M +41/−6|RegisterTransport,Reset,ServerAddresses,SearchDomains,exchangeCold…|改 931cb8944 ≈012bf35a2|FIX-04 同路径|
|245 d27f4b9f5|dns/transport/local/local.go|M +18/−0|PreferredDomain,ServerAddresses,SearchDomains|改 fd7fe60f4 ≈012bf35a2|FIX-04 同路径|
|245 d27f4b9f5|dns/transport/local/local_resolved.go|M +2/−0|ServerAddresses|改 931cb8944 ≈012bf35a2|FIX-04 同路径|
|245 d27f4b9f5|dns/transport/local/local_resolved_linux.go|M +14/−4|Environment,ServerAddresses,createResolvedServerSet|改 e027a77e6 ≈012bf35a2|FIX-04 同路径|
|245 d27f4b9f5|experimental/libbox/dns.go|M +30/−0|PreferredDomain,ServerAddresses,SearchDomains|改 931cb8944 ≈012bf35a2|MEM-07 同路径|
|245 d27f4b9f5|experimental/libbox/platform.go|M +5/−4||改 ea106ba86 ≈012bf35a2|MEM-07 同路径|
|245 d27f4b9f5|experimental/libbox/service.go|M +3/−2|NetworkInterfaces|改 ea106ba86 ≈012bf35a2|MEM-07 同路径|
|245 d27f4b9f5|option/rule.go|M +2/−0||改 f3f754ddb ≈012bf35a2|同路径|
|245 d27f4b9f5|option/rule_dns.go|M +2/−0||改 f3f754ddb ≈012bf35a2|同路径|
|245 d27f4b9f5|protocol/openconnect/dns_transport.go|M +22/−0|Start,updateConfiguration,Reset,ServerAddresses,SearchDomains…|改 931cb8944 ≈012bf35a2|同路径|
|245 d27f4b9f5|protocol/openvpn/dns_transport.go|M +24/−0|Start,updateResolvers,failResolverUpdate,Raw,ServerAddresses…|改 931cb8944 ≈012bf35a2|同路径|
|245 d27f4b9f5|protocol/tailscale/dns_transport.go|M +29/−0|Start,updateDNSServers,Raw,ServerAddresses,SearchDomains…|改 f312124af ≈012bf35a2|FIX-08 同路径|
|245 d27f4b9f5|route/rule/rule_default.go|M +10/−0|NewDefaultRule|改 931cb8944 ≈012bf35a2|JJB-ARCH-03 同路径|
|245 d27f4b9f5|route/rule/rule_dns.go|M +10/−0|NewDefaultDNSRule|改 931cb8944 ≈012bf35a2|JJB-ARCH-03 同路径|
|245 d27f4b9f5|route/rule/rule_item_dns_search_domain.go|A +72/−0|NewDNSSearchDomainItem,Start,Match,String|同 931cb8944 ≈012bf35a2|JJB-ARCH-03 同路径|
|245 d27f4b9f5|route/rule/rule_item_dns_server_address.go|A +78/−0|NewDNSServerAddressItem,Start,Match,String|同 931cb8944 ≈012bf35a2|JJB-ARCH-03 同路径|
|245 d27f4b9f5|service/resolved/transport.go|M +42/−0|Environment,ServerAddresses,SearchDomains|改 fd7fe60f4 ≈012bf35a2|同路径|
|246 f388efb1c|protocol/masque/client.go|M +3/−1|OnDemand|改 2bebcb1d1 ≈42566a5bf|ARCH-03/FIX-07 同路径|
|246 f388efb1c|protocol/openconnect/client.go|M +3/−1|OnDemand|改 2bebcb1d1 ≈42566a5bf|同路径|
|246 f388efb1c|protocol/openvpn/client.go|M +3/−1|OnDemand|改 2bebcb1d1 ≈42566a5bf|同路径|
|246 f388efb1c|protocol/tailscale/endpoint.go|M +9/−3|SetKeepIdleConnections,awaitRunning|改 ad02246f6 ≈42566a5bf|FIX-08 同路径|
|246 f388efb1c|transport/wireguard/endpoint.go|M +1/−1|SetIdle|离 2bebcb1d1 ≈42566a5bf|ARCH-01/FIX-01 同路径|
|248 2bebcb1d1|protocol/bridge/backend_darwin.go|M +15/−23|WritePackets,batchReadLoop|改 65ac37e8f ≈79039a22f|同路径|
|248 2bebcb1d1|protocol/masque/client.go|M +5/−1|WriteInboundBuffers,FrontHeadroom,WritePackets|改 4464491bc ≈79039a22f|ARCH-03/FIX-07 同路径|
|248 2bebcb1d1|protocol/masque/endpoint.go|M +14/−14|newDeviceOptions|改 7047f9b84 ≈79039a22f|ARCH-03/FIX-07 同路径|
|248 2bebcb1d1|protocol/masque/server.go|M +15/−1|NewServerEndpoint,WriteInboundBuffers,FrontHeadroom,NewOutboundQueue,WritePackets|改 4464491bc ≈79039a22f|ARCH-03/FIX-07 同路径|
|248 2bebcb1d1|protocol/openconnect/client.go|M +15/−14|NewEndpoint|改 4464491bc ≈79039a22f|同路径|
|248 2bebcb1d1|protocol/openvpn/client.go|M +19/−15|NewClientEndpoint,buildClientDataChannelOptions|改 4464491bc ≈79039a22f|同路径|
|248 2bebcb1d1|protocol/openvpn/server.go|M +40/−30|NewServerEndpoint,Start,buildServerOptions,buildStaticKeyServerOptions,WritePackets…|改 4464491bc ≈79039a22f|同路径|
|248 2bebcb1d1|transport/device/device.go|M +38/−28|newStack,processInboundBuffers,DetachReturn,ReturnPath,FrontHeadroom|改 4464491bc ≈79039a22f|同路径|
|248 2bebcb1d1|transport/device/stack.go|M +15/−5|PortMTU,NewOutboundQueue|改 4464491bc ≈79039a22f|同路径|
|248 2bebcb1d1|transport/device/system.go|M +32/−25|newSystemDevice,readLoop,readLoopLinux,blockIPv6Enabled,FrontHeadroom|改 4464491bc ≈79039a22f|同路径|
|248 2bebcb1d1|transport/device/system_stack.go|M +5/−0|packetDestination,NewOutboundQueue|改 79181950c ≈79039a22f|同路径|
|248 2bebcb1d1|transport/http/capsule.go|M +31/−0|WriteDatagramCapsule,WriteDatagramCapsules|改 868bd4428 ≈79039a22f|FIX-06 同路径|
|248 2bebcb1d1|transport/masque/client.go|M +12/−11|connect,WritePacketBuffers,handlePacket,handlePacketTooBig|改 79181950c ≈79039a22f|ARCH-03/FIX-07 同路径|
|248 2bebcb1d1|transport/masque/server.go|M +62/−18|NewTunnelRequest,releaseSession,lookup,route,RouteOutbound…|改 79181950c ≈79039a22f|ARCH-03/FIX-07 同路径|
|248 2bebcb1d1|transport/masque/session.go|M +53/−76|newSession,run,loopDatagram,loopSend,readDatagramCapsule…|改 17aa3ddf6 ≈65ac37e8f|ARCH-03/FIX-07 同路径|
|248 2bebcb1d1|transport/openconnect/configuration.go|M +1/−6||同 17aa3ddf6 ≈79039a22f|同路径|
|248 2bebcb1d1|transport/openvpn/configuration.go|M +1/−4||同 17aa3ddf6 ≈79039a22f|同路径|
|248 2bebcb1d1|transport/wireguard/device.go|M +1/−1|SetDevice|离 4464491bc ≈79039a22f|ARCH-01/FIX-01 同路径|
|248 2bebcb1d1|transport/wireguard/device_peer_router.go|A +122/−0|newPeerRouter,setPeers,route,writeUnrouted,close…|离 65ac37e8f ≈79039a22f|ARCH-01/FIX-01 同路径|
|248 2bebcb1d1|transport/wireguard/device_stack.go|M +15/−10|newStackDevice,Inet6Address,SetDevice,File,Write…|离 4464491bc ≈79039a22f|ARCH-01/FIX-01 同路径|
|248 2bebcb1d1|transport/wireguard/device_system.go|M +1/−1|Inet6Address,SetDevice|离 4464491bc ≈79039a22f|ARCH-01/FIX-01 同路径|
|248 2bebcb1d1|transport/wireguard/device_system_stack.go|M +13/−35|newSystemStackDevice,SetDevice,Write,isLocalDestination,inputPackets|离 f312124af ≈79039a22f|ARCH-01/FIX-01 同路径|
|248 2bebcb1d1|transport/wireguard/endpoint.go|M +16/−13|NewEndpoint,Start|离 ad02246f6 ≈79039a22f|ARCH-01/FIX-01 同路径|
|249 fa3defc03|common/srs/binary.go|M +9/−2|writeRule,writeDefaultRule,writeLogicalRule|改 ea106ba86 ≈367438220|同路径|
|249 fa3defc03|protocol/tailscale/tailcat_derp.go|M +12/−2|resolve|改 d9e9e216f ≈367438220|FIX-08 同路径|
|249 fa3defc03|transport/http/server_h2.go|M +2/−2|serveForward|改 868bd4428 ≈367438220|FIX-06 同路径|
|251 4464491bc|common/kernelports/pool.go|A +47/−0|ranges,PortSelectorRanges,ExpandSelectorRanges,Contains,ReleaseSelector|同 69f828966 ≈dbc7a42e7|同路径|
|251 4464491bc|common/kernelports/pool_darwin.go|A +17/−0|ephemeralRange|同 69f828966 ≈dbc7a42e7|同路径|
|251 4464491bc|common/kernelports/pool_linux.go|A +29/−0|ephemeralRange|同 69f828966 ≈dbc7a42e7|同路径|
|251 4464491bc|common/kernelports/pool_unix.go|A +87/−0|New,Acquire,ReserveSelector,Close|同 69f828966 ≈dbc7a42e7|同路径|
|251 4464491bc|common/kernelports/pool_unix_other.go|A +7/−0|ephemeralRange|同 69f828966 ≈dbc7a42e7|同路径|
|251 4464491bc|common/kernelports/pool_windows.go|A +121/−0|New,Acquire,ReserveSelector,Close|同 69f828966 ≈dbc7a42e7|同路径|
|251 4464491bc|protocol/bridge/backend_windows.go|M +99/−31|start,egressLabel,acquireReservations,selectorRanges,PortSelectorRanges…|同 69f828966 ≈dbc7a42e7|同路径|
|251 4464491bc|protocol/bridge/outbound.go|M +2/−5|PortMTU,PortSelectorRange,UpstreamPort|同 69f828966 ≈dbc7a42e7|同路径|
|251 4464491bc|protocol/bridge/reservation_windows.go|D +0/−73|acquirePortReservation,Close|离 69f828966 ≈dbc7a42e7|未定位|
|251 4464491bc|protocol/masque/client.go|M +4/−0|PortMTU,UpstreamPort|改 79181950c ≈dbc7a42e7|ARCH-03/FIX-07 同路径|
|251 4464491bc|protocol/masque/server.go|M +4/−0|PortMTU,UpstreamPort|改 79181950c ≈dbc7a42e7|ARCH-03/FIX-07 同路径|
|251 4464491bc|protocol/openconnect/client.go|M +4/−0|PortMTU,UpstreamPort|改 7047f9b84 ≈dbc7a42e7|同路径|
|251 4464491bc|protocol/openvpn/client.go|M +4/−0|PortMTU,UpstreamPort|改 7047f9b84 ≈dbc7a42e7|同路径|
|251 4464491bc|protocol/openvpn/server.go|M +4/−0|PortMTU,UpstreamPort|改 7047f9b84 ≈dbc7a42e7|同路径|
|251 4464491bc|protocol/tailscale/port.go|M +7/−0|PortMTU,UpstreamPort|改 7047f9b84 ≈dbc7a42e7|FIX-08 同路径|
|251 4464491bc|protocol/wireguard/endpoint.go|M +4/−0|PortMTU,UpstreamPort|改 7047f9b84 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|251 4464491bc|route/route.go|M +1/−1|preMatchFlow|改 7047f9b84 ≈dbc7a42e7|JJB-ARCH-03 同路径|
|251 4464491bc|transport/device/device.go|M +1/−0|UpstreamPort|改 79181950c ≈dbc7a42e7|同路径|
|251 4464491bc|transport/device/stack.go|M +4/−0|PortMTU,UpstreamPort|改 79181950c ≈dbc7a42e7|同路径|
|251 4464491bc|transport/device/system.go|M +29/−5|Start,PortMTU,UpstreamPort|改 17aa3ddf6 ≈dbc7a42e7|同路径|
|251 4464491bc|transport/wireguard/device.go|M +1/−0|UpstreamPort|离 f312124af ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|251 4464491bc|transport/wireguard/device_stack.go|M +4/−0|Inet6Address,UpstreamPort|离 f312124af ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|251 4464491bc|transport/wireguard/device_system.go|M +22/−0|SetDevice,UpstreamPort,Start,Close|离 f312124af ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|251 4464491bc|transport/wireguard/port.go|M +4/−0|PortMTU,UpstreamPort|离 ad02246f6 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|252 fd7fe60f4|dns/transport/dhcp/dhcp_shared.go|M +5/−19|newNameExchanger,nameList,avoidDNS|同 fc90d7224 ≈4dac486d5|FIX-04 同路径|
|252 fd7fe60f4|dns/transport/exchange_strategy.go|M +7/−0|restoreOriginalQuestion,ValidateQuestionName|改 fc90d7224 ≈4dac486d5|FIX-04 同路径|
|252 fd7fe60f4|dns/transport/local/local.go|M +1/−1|ExchangeAsync|改 931cb8944 ≈4dac486d5|FIX-04 同路径|
|252 fd7fe60f4|dns/transport/local/local_shared.go|M +11/−24|serverSetFor,exchangeAsync,newNameExchanger|同 fc90d7224 ≈4dac486d5|FIX-04 同路径|
|252 fd7fe60f4|dns/transport/local/systemconfig/config.go|M +2/−46|Equal,ServerOffset,NameList,avoidDNS|改 fc90d7224 ≈4dac486d5|FIX-04 同路径|
|252 fd7fe60f4|dns/transport/local/systemconfig/source_darwin.go|M +0/−1|defaultInterfaceIndex|离 fc90d7224 ≈fc90d7224|FIX-04 同路径|
|252 fd7fe60f4|dns/transport/local/systemconfig/source_resolv.go|M +0/−6|Close,readResolvConfig|改 fc90d7224 ≈4dac486d5|FIX-04 同路径|
|252 fd7fe60f4|dns/transport/local/systemconfig/source_windows.go|M +0/−1|Close|改 fc90d7224 ≈4dac486d5|FIX-04 同路径|
|252 fd7fe60f4|option/resolved.go|M +0/−1||改 fc90d7224 ≈4dac486d5|同路径|
|252 fd7fe60f4|service/resolved/service.go|M +0/−53|onNetworkUpdate,nameList,avoidDNS|改 ee3e75783 ≈4dac486d5|同路径|
|252 fd7fe60f4|service/resolved/transport.go|M +9/−32|NewTransport,ExchangeAsync,newNameExchanger|同 931cb8944 ≈4dac486d5|同路径|
|253 79181950c|protocol/masque/client.go|M +10/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 7047f9b84 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|253 79181950c|protocol/masque/server.go|M +6/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 7047f9b84 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|253 79181950c|transport/device/device.go|M +1/−0|WaitWriteInboundBuffers|改 17aa3ddf6 ≈a33e0f51c|同路径|
|253 79181950c|transport/device/stack.go|M +8/−0|WriteInboundBuffers,WaitWriteInboundBuffers,writeBuffers,waitWriteBuffers|改 c5aa74237 ≈a33e0f51c|同路径|
|253 79181950c|transport/device/system_stack.go|M +12/−4|UpdateConfiguration,writeBuffers,WaitWriteInboundBuffers|改 17aa3ddf6 ≈a33e0f51c|同路径|
|253 79181950c|transport/masque/client.go|M +2/−1|handlePacket|改 17aa3ddf6 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|253 79181950c|transport/masque/server.go|M +2/−1|handlePacket|改 17aa3ddf6 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|254 3e4242977|experimental/libbox/redirect_linux.go|M +11/−3|NewAutoRedirectService,UpdateRouteAddressSet|改 ea106ba86 ≈e0699dd83|MEM-07 同路径|
|258 603c46d88|common/dialer/default_parallel_network.go|M +17/−75|DialParallelNetwork,DialContext|离 58ddcd62b ≈58ddcd62b|同路径|
|261 7047f9b84|adapter/host.go|A +92/−0|JudgeHostFlow,flowNetworkName,NewFlowLogger,AttachFlow,CountForward…|改 f8bb17cbd ≈3c5858f69|同路径|
|261 7047f9b84|adapter/network.go|M +2/−0|RegisterHostPort,HostPort|改 6d4100a29 ≈3c5858f69|同路径|
|261 7047f9b84|adapter/router.go|M +2/−10|flowNetworkName|改 d9e9e216f ≈3c5858f69|同路径|
|261 7047f9b84|protocol/masque/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 17aa3ddf6 ≈3c5858f69|ARCH-03/FIX-07 同路径|
|261 7047f9b84|protocol/masque/endpoint.go|M +9/−4|RegisterEndpoint,newDNSPacket,judgeFlow|改 17aa3ddf6 ≈3c5858f69|ARCH-03/FIX-07 同路径|
|261 7047f9b84|protocol/masque/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 17aa3ddf6 ≈3c5858f69|ARCH-03/FIX-07 同路径|
|261 7047f9b84|protocol/openconnect/client.go|M +3/−1|NewEndpoint,DetachReturn|改 ad02246f6 ≈3c5858f69|同路径|
|261 7047f9b84|protocol/openconnect/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenConnectFlow,judgeFlow|同 d9e9e216f ≈3c5858f69|同路径|
|261 7047f9b84|protocol/openvpn/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 ad02246f6 ≈55b0591c3|同路径|
|261 7047f9b84|protocol/openvpn/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenVPNFlow,judgeFlow|改 d9e9e216f ≈55b0591c3|同路径|
|261 7047f9b84|protocol/openvpn/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 f312124af ≈55b0591c3|同路径|
|261 7047f9b84|protocol/tailscale/port.go|M +4/−1|JudgeFlow|改 ad02246f6 ≈3c5858f69|FIX-08 同路径|
|261 7047f9b84|protocol/tun/inbound.go|M +3/−0|Start|改 ea106ba86 ≈3c5858f69|ARCH-02 同路径|
|261 7047f9b84|protocol/wireguard/endpoint.go|M +8/−1|NewEndpoint,JudgeFlow|改 ad02246f6 ≈3c5858f69|ARCH-01/FIX-01 同路径|
|261 7047f9b84|route/flow_tracker.go|M +0/−58|newFlowLogger,AttachFlow,CountForward,CountReverse,FlowEstablished…|改 f8bb17cbd ≈3c5858f69|JJB-ARCH-03 同路径|
|261 7047f9b84|route/network.go|M +12/−0|AutoRedirectOutputMark,RegisterHostPort,HostPort|改 6d4100a29 ≈3c5858f69|JJB-ARCH-03 同路径|
|261 7047f9b84|route/route.go|M +1/−1|preMatchFlow|改 69f828966 ≈3c5858f69|JJB-ARCH-03 同路径|
|262 c5aa74237|transport/device/stack.go|M +36/−20|UpdateConfiguration,waitWriteBuffers,DialContext,ListenPacket,bindAddress…|改 17aa3ddf6 ≈8021ee671|同路径|
|263 fb54d9ea4|protocol/tun/redirect_platform_linux.go|M +1/−1|Close|改 ea106ba86 ≈afdcc3c70|ARCH-02 同路径|
|274 4f7587c18|dns/transport/multiplexer.go|M +6/−0|exchangeAsync|改 f45b5a326 ≈c93fba322|FIX-04 同路径|
|276 ee3e75783|protocol/dns/handle.go|M +28/−0|HandleStreamDNSRequest,NewSerialWriteConn,Write,Upstream|改 ef5e749bd|JJB-ARCH-05 同路径|
|276 ee3e75783|protocol/dns/outbound.go|M +2/−1|ListenPacket|改 f45b5a326 ≈c93fba322|JJB-ARCH-05 同路径|
|276 ee3e75783|route/dns.go|M +2/−1|hijackDNSStream|改 f45b5a326 ≈c93fba322|JJB-ARCH-03 同路径|
|276 ee3e75783|service/resolved/service.go|M +2/−1|NewConnection|改 f45b5a326 ≈f45b5a326|同路径|
|279 ef5e749bd|protocol/dns/handle.go|M +0/−28|HandleStreamDNSRequest,NewSerialWriteConn,Write,Upstream|改 eacdf91f1|JJB-ARCH-05 同路径|
|279 ef5e749bd|protocol/dns/stream_write_lock_lx.go|A +30/−0|NewSerialWriteConn,Write,Upstream|离 f45b5a326 ≈c93fba322|JJB-ARCH-05 dns/router.go|
|285 f45b5a326|dns/transport/multiplexer.go|M +6/−0|exchangeAsync|改 c93fba322 ≈c93fba322|FIX-04 同路径|
|285 f45b5a326|protocol/dns/outbound.go|M +2/−1|ListenPacket|改 c93fba322 ≈c93fba322|JJB-ARCH-05 同路径|
|285 f45b5a326|protocol/dns/stream_write_lock_lx.go|A +30/−0|NewSerialWriteConn,Write,Upstream|离 c93fba322 ≈c93fba322|JJB-ARCH-05 dns/router.go|
|285 f45b5a326|route/dns.go|M +2/−1|hijackDNSStream|改 c93fba322 ≈c93fba322|JJB-ARCH-03 同路径|
|285 f45b5a326|service/resolved/service.go|M +2/−1|NewConnection|改 e027a77e6 ≈ee3e75783|同路径|
|286 b9d2bf459|transport/wireguard/port_merge_lx.go|A +25/−0|MergesWrites|离 c93fba322 ≈c93fba322|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|287 9e27f3413|constant/network.go|M +2/−0||改 567655d3f ≈567655d3f|同路径|
|287 9e27f3413|protocol/direct/outbound.go|M +1/−1|NewOutbound|改 567655d3f ≈c93fba322|同路径|
|288 961b56b17|common/httpclient/client.go|M +2/−0|NewTransport|改 567655d3f ≈c93fba322|ARCH-06 同路径|
|288 961b56b17|common/tls/client.go|M +7/−10|applyTLSSpoof,NewDialerFromOptions,NewClientWithOptions|改 567655d3f ≈c93fba322|LXPORT-04 同路径|
|288 961b56b17|common/tls/ech.go|M +16/−2|parseECHClientConfig,fetchAndHandshake,Clone|改 9d3a1825d|LXPORT-04 同路径|
|288 961b56b17|common/tls/reality_client.go|M +1/−1|newRealityClient|改 567655d3f ≈c93fba322|LXPORT-04 同路径|
|288 961b56b17|common/tls/std_client.go|M +3/−3|SetECHConfigList,newSTDClient|改 567655d3f ≈c93fba322|LXPORT-04 同路径|
|288 961b56b17|common/tls/utls_client.go|M +3/−3|HandshakeContext,newUTLSClient|改 567655d3f ≈c93fba322|LXPORT-04 同路径|
|288 961b56b17|common/tls/utls_stub.go|M +2/−2|newUTLSClient|同 567655d3f ≈c93fba322|LXPORT-04 同路径|
|288 961b56b17|dns/transport/https.go|M +8/−1|NewHTTPS|改 567655d3f ≈c93fba322|FIX-04 同路径|
|288 961b56b17|dns/transport/tls.go|M +8/−1|NewTLS|改 567655d3f ≈c93fba322|FIX-04 同路径|
|288 961b56b17|protocol/anytls/outbound.go|M +7/−1|NewOutbound|改 567655d3f ≈c93fba322|同路径|
|288 961b56b17|protocol/http/outbound.go|M +7/−1|NewOutbound|改 567655d3f ≈567655d3f|FIX-06 同路径|
|288 961b56b17|protocol/shadowtls/outbound.go|M +7/−1|NewOutbound|改 567655d3f ≈c93fba322|同路径|
|288 961b56b17|protocol/trojan/outbound.go|M +5/−4|NewOutbound|改 567655d3f ≈c93fba322|同路径|
|288 961b56b17|protocol/vless/outbound.go|M +5/−4|NewOutbound|改 567655d3f ≈c93fba322|同路径|
|288 961b56b17|protocol/vmess/outbound.go|M +7/−1|NewOutbound|改 567655d3f ≈c93fba322|同路径|
|289 9d3a1825d|common/tls/ech.go|M +14/−6|fetchAndHandshake,fetchLocked|改 567655d3f|LXPORT-04 同路径|
|289 9d3a1825d|common/tls/ech_quic.go|A +74/−0|fetchSTDConfig,Dial,DialEarly,CreateTransport,CreatePacketTransport…|改 567655d3f ≈c93fba322|LXPORT-04 common/tls/utls_client.go|
|289 9d3a1825d|dns/transport/quic/quic.go|M +8/−1|NewQUIC|改 567655d3f ≈c93fba322|FIX-04 同路径|
|289 9d3a1825d|protocol/hysteria/outbound.go|M +7/−1|NewOutbound|同 567655d3f ≈c93fba322|同路径|
|289 9d3a1825d|protocol/hysteria2/outbound.go|M +7/−1|NewOutbound|改 567655d3f ≈c93fba322|同路径|
|289 9d3a1825d|protocol/tuic/outbound.go|M +7/−1|NewOutbound|改 567655d3f ≈c93fba322|同路径|
|295 e027a77e6|dns/transport/local/local_resolved_linux.go|M +14/−14|NewResolvedResolver,match,loopUpdateStatus|改 567655d3f ≈c93fba322|FIX-04 同路径|
|295 e027a77e6|service/resolved/service.go|M +1/−5|Start|改 567655d3f ≈567655d3f|同路径|
|297 f0fbf236f|route/rule/rule_item_rule_set.go|M +22/−10|matchWithOuterGroups,prepareNestedMatch,mergeableRuleIn,mergeableRule,matchAnyHeadlessRule…|改 567655d3f ≈c93fba322|JJB-ARCH-03 同路径|
|297 f0fbf236f|route/rule/rule_set_local.go|M +11/−18|Name,reloadRules,DecRef,UnregisterCallback,mergeableRule…|改 567655d3f ≈c93fba322|JJB-ARCH-03 同路径|
|297 f0fbf236f|route/rule/rule_set_remote.go|M +17/−22|NewRemoteRuleSet,Name,StartContext,DecRef,loadBytes…|改 567655d3f ≈c93fba322|JJB-ARCH-03 同路径|
|298 567655d3f|common/httpclient/client.go|M +2/−0|NewTransport|改 c93fba322 ≈c93fba322|ARCH-06 同路径|
|298 567655d3f|common/tls/client.go|M +7/−10|applyTLSSpoof,NewDialerFromOptions,NewClientWithOptions|改 c93fba322 ≈c93fba322|LXPORT-04 同路径|
|298 567655d3f|common/tls/ech.go|M +29/−7|parseECHClientConfig,fetchAndHandshake,fetchLocked,Clone|改 c93fba322 ≈c93fba322|LXPORT-04 同路径|
|298 567655d3f|common/tls/ech_quic.go|A +74/−0|fetchSTDConfig,Dial,DialEarly,CreateTransport,CreatePacketTransport…|改 c93fba322 ≈c93fba322|LXPORT-04 common/tls/utls_client.go|
|298 567655d3f|common/tls/reality_client.go|M +1/−1|newRealityClient|改 c93fba322 ≈c93fba322|LXPORT-04 同路径|
|298 567655d3f|common/tls/std_client.go|M +3/−3|SetECHConfigList,newSTDClient|改 c93fba322 ≈c93fba322|LXPORT-04 同路径|
|298 567655d3f|common/tls/utls_client.go|M +3/−3|HandshakeContext,newUTLSClient|改 c93fba322 ≈c93fba322|LXPORT-04 同路径|
|298 567655d3f|common/tls/utls_stub.go|M +2/−2|newUTLSClient|同 c93fba322 ≈c93fba322|LXPORT-04 同路径|
|298 567655d3f|constant/network.go|M +2/−0||改 c93fba322 ≈9e27f3413|同路径|
|298 567655d3f|dns/transport/https.go|M +8/−1|NewHTTPS|改 c93fba322 ≈c93fba322|FIX-04 同路径|
|298 567655d3f|dns/transport/local/local_resolved_linux.go|M +14/−14|NewResolvedResolver,match,loopUpdateStatus|改 c93fba322 ≈c93fba322|FIX-04 同路径|
|298 567655d3f|dns/transport/quic/quic.go|M +8/−1|NewQUIC|改 c93fba322 ≈c93fba322|FIX-04 同路径|
|298 567655d3f|dns/transport/tls.go|M +8/−1|NewTLS|改 c93fba322 ≈c93fba322|FIX-04 同路径|
|298 567655d3f|protocol/anytls/outbound.go|M +7/−1|NewOutbound|改 c93fba322 ≈c93fba322|同路径|
|298 567655d3f|protocol/direct/outbound.go|M +1/−1|NewOutbound|改 c93fba322 ≈c93fba322|同路径|
|298 567655d3f|protocol/http/outbound.go|M +7/−1|NewOutbound|改 868bd4428 ≈961b56b17|FIX-06 同路径|
|298 567655d3f|protocol/hysteria/outbound.go|M +7/−1|NewOutbound|同 c93fba322 ≈c93fba322|同路径|
|298 567655d3f|protocol/hysteria2/outbound.go|M +7/−1|NewOutbound|同 c93fba322 ≈c93fba322|同路径|
|298 567655d3f|protocol/shadowtls/outbound.go|M +7/−1|NewOutbound|改 c93fba322 ≈c93fba322|同路径|
|298 567655d3f|protocol/trojan/outbound.go|M +5/−4|NewOutbound|改 c93fba322 ≈c93fba322|同路径|
|298 567655d3f|protocol/tuic/outbound.go|M +7/−1|NewOutbound|同 c93fba322 ≈c93fba322|同路径|
|298 567655d3f|protocol/vless/outbound.go|M +5/−4|NewOutbound|改 c93fba322 ≈c93fba322|同路径|
|298 567655d3f|protocol/vmess/outbound.go|M +7/−1|NewOutbound|改 c93fba322 ≈c93fba322|同路径|
|298 567655d3f|route/rule/rule_item_rule_set.go|M +22/−10|matchWithOuterGroups,prepareNestedMatch,mergeableRuleIn,mergeableRule,matchAnyHeadlessRule…|改 c93fba322 ≈c93fba322|JJB-ARCH-03 同路径|
|298 567655d3f|route/rule/rule_set_local.go|M +11/−18|Name,reloadRules,DecRef,UnregisterCallback,mergeableRule…|改 c93fba322 ≈c93fba322|JJB-ARCH-03 同路径|
|298 567655d3f|route/rule/rule_set_remote.go|M +17/−22|NewRemoteRuleSet,Name,StartContext,DecRef,loadBytes…|改 c93fba322 ≈c93fba322|JJB-ARCH-03 同路径|
|298 567655d3f|service/resolved/service.go|M +1/−5|Start|改 c93fba322 ≈e027a77e6|同路径|
|301 399eae9b1|lxd/admin.go|M +36/−9|handleResourceList,handleResourcePut|改 c93fba322 ≈c93fba322|未定位|
|301 399eae9b1|lxd/apply.go|M +25/−8|Apply,announceFatal,Rollback|改 c93fba322 ≈c93fba322|未定位|
|301 399eae9b1|lxd/daemon.go|M +8/−1|bootstrap|改 c93fba322 ≈c93fba322|未定位|
|301 399eae9b1|lxd/resource_check.go|A +54/−0|checkRuleSetContent|同 c93fba322 ≈c93fba322|未定位|
|301 399eae9b1|lxd/resource_replace.go|A +213/−0|localRuleSetTags,liveRuleSets,replaceReferenced,confirmReplacedResources,revertReplacedResources|改 c93fba322 ≈c93fba322|未定位|
|301 399eae9b1|lxd/resources.go|M +116/−0|Delete,previousPathOf,PutKeepingPrevious,RestorePrevious,DropPrevious…|改 c93fba322 ≈c93fba322|未定位|
|301 399eae9b1|lxd/statsource.go|M +14/−0|CoreStats,LiveRuleSet|同 c93fba322 ≈c93fba322|未定位|
|305 c93fba322|common/httpclient/client.go|M +2/−0|NewTransport|改 37fffa325 ≈567655d3f|ARCH-06 同路径|
|305 c93fba322|common/tls/client.go|M +7/−10|applyTLSSpoof,NewDialerFromOptions,NewClientWithOptions|改 0cdfc45e2 ≈567655d3f|LXPORT-04 同路径|
|305 c93fba322|common/tls/ech.go|M +29/−7|parseECHClientConfig,fetchAndHandshake,fetchLocked,Clone|改 0cdfc45e2 ≈567655d3f|LXPORT-04 同路径|
|305 c93fba322|common/tls/ech_quic.go|A +74/−0|fetchSTDConfig,Dial,DialEarly,CreateTransport,CreatePacketTransport…|改 0cdfc45e2 ≈567655d3f|LXPORT-04 common/tls/utls_client.go|
|305 c93fba322|common/tls/reality_client.go|M +1/−1|newRealityClient|改 4286dc615 ≈567655d3f|LXPORT-04 同路径|
|305 c93fba322|common/tls/std_client.go|M +3/−3|SetECHConfigList,newSTDClient|改 5935461bf ≈567655d3f|LXPORT-04 同路径|
|305 c93fba322|common/tls/utls_client.go|M +3/−3|HandshakeContext,newUTLSClient|改 5935461bf ≈567655d3f|LXPORT-04 同路径|
|305 c93fba322|common/tls/utls_stub.go|M +2/−2|newUTLSClient|同  ≈567655d3f|LXPORT-04 同路径|
|305 c93fba322|constant/network.go|M +4/−1|const|改 6d4100a29|同路径|
|305 c93fba322|dns/transport/https.go|M +8/−1|NewHTTPS|改 868bd4428 ≈567655d3f|FIX-04 同路径|
|305 c93fba322|dns/transport/local/local_resolved_linux.go|M +14/−14|NewResolvedResolver,match,loopUpdateStatus|改 931cb8944 ≈567655d3f|FIX-04 同路径|
|305 c93fba322|dns/transport/multiplexer.go|M +6/−0|exchangeAsync|改 3d071e6e4 ≈f45b5a326|FIX-04 同路径|
|305 c93fba322|dns/transport/quic/quic.go|M +8/−1|NewQUIC|改 0cdfc45e2 ≈567655d3f|FIX-04 同路径|
|305 c93fba322|dns/transport/tls.go|M +8/−1|NewTLS|改 c9bad11f3 ≈567655d3f|FIX-04 同路径|
|305 c93fba322|lxd/admin.go|M +36/−9|handleResourceList,handleResourcePut|改 13f63a6cc ≈399eae9b1|未定位|
|305 c93fba322|lxd/apply.go|M +25/−8|Apply,announceFatal,Rollback|改 825aafc2e ≈399eae9b1|未定位|
|305 c93fba322|lxd/daemon.go|M +8/−1|bootstrap|改 a1a2bff52 ≈399eae9b1|未定位|
|305 c93fba322|lxd/resource_check.go|A +54/−0|checkRuleSetContent|同  ≈399eae9b1|未定位|
|305 c93fba322|lxd/resource_replace.go|A +213/−0|localRuleSetTags,liveRuleSets,replaceReferenced,confirmReplacedResources,revertReplacedResources|改 2981d9a0e ≈399eae9b1|未定位|
|305 c93fba322|lxd/resources.go|M +116/−0|Delete,previousPathOf,PutKeepingPrevious,RestorePrevious,DropPrevious…|改 499dd2b72 ≈399eae9b1|未定位|
|305 c93fba322|lxd/statsource.go|M +14/−0|CoreStats,LiveRuleSet|同  ≈399eae9b1|未定位|
|305 c93fba322|protocol/anytls/outbound.go|M +7/−1|NewOutbound|同 183ce816d ≈567655d3f|同路径|
|305 c93fba322|protocol/direct/outbound.go|M +1/−1|NewOutbound|改 70e4310bf ≈567655d3f|同路径|
|305 c93fba322|protocol/dns/outbound.go|M +2/−1|ListenPacket|改 3d071e6e4 ≈f45b5a326|JJB-ARCH-05 同路径|
|305 c93fba322|protocol/dns/stream_write_lock_lx.go|A +30/−0|NewSerialWriteConn,Write,Upstream|离 eee84c384 ≈f45b5a326|JJB-ARCH-05 dns/router.go|
|305 c93fba322|protocol/hysteria/outbound.go|M +7/−1|NewOutbound|同  ≈567655d3f|同路径|
|305 c93fba322|protocol/hysteria2/outbound.go|M +7/−1|NewOutbound|同  ≈567655d3f|同路径|
|305 c93fba322|protocol/shadowtls/outbound.go|M +7/−1|NewOutbound|改 48a4a12c9 ≈567655d3f|同路径|
|305 c93fba322|protocol/trojan/outbound.go|M +5/−4|NewOutbound|改 ef408a1e1 ≈567655d3f|同路径|
|305 c93fba322|protocol/tuic/outbound.go|M +7/−1|NewOutbound|同  ≈567655d3f|同路径|
|305 c93fba322|protocol/vless/outbound.go|M +5/−4|NewOutbound|改 ef408a1e1 ≈567655d3f|同路径|
|305 c93fba322|protocol/vmess/outbound.go|M +7/−1|NewOutbound|改 cabe4b238 ≈567655d3f|同路径|
|305 c93fba322|route/dns.go|M +2/−1|hijackDNSStream|改 3d071e6e4 ≈f45b5a326|JJB-ARCH-03 同路径|
|305 c93fba322|route/rule/rule_item_rule_set.go|M +22/−10|matchWithOuterGroups,prepareNestedMatch,mergeableRuleIn,mergeableRule,matchAnyHeadlessRule…|改 c95deb2ee ≈567655d3f|JJB-ARCH-03 同路径|
|305 c93fba322|route/rule/rule_set_local.go|M +11/−18|Name,reloadRules,DecRef,UnregisterCallback,mergeableRule…|改 f82277765 ≈567655d3f|JJB-ARCH-03 同路径|
|305 c93fba322|route/rule/rule_set_remote.go|M +17/−22|NewRemoteRuleSet,Name,StartContext,DecRef,loadBytes…|改 f82277765 ≈567655d3f|JJB-ARCH-03 同路径|
|305 c93fba322|service/resolved/service.go|M +3/−6|Start,NewConnection|改 fc90d7224|同路径|
|305 c93fba322|transport/wireguard/port_merge_lx.go|A +25/−0|MergesWrites|离 f4d1405f1 ≈b9d2bf459|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|307 c64c892a6|option/acme.go|M +5/−5||同 89d75780a ≈1cf53eb4b|同路径|
|307 c64c892a6|option/hysteria.go|M +1/−1||同 89d75780a ≈1cf53eb4b|同路径|
|307 c64c892a6|option/hysteria2.go|M +9/−9||同 89d75780a ≈1cf53eb4b|同路径|
|307 c64c892a6|option/openvpn.go|M +20/−20||改 ad02246f6 ≈1cf53eb4b|同路径|
|307 c64c892a6|option/route.go|M +1/−1||改 89d75780a ≈1cf53eb4b|同路径|
|307 c64c892a6|option/ssh.go|M +1/−1||同 89d75780a ≈1cf53eb4b|同路径|
|307 c64c892a6|option/tailscale.go|M +1/−1||改 ad02246f6 ≈1cf53eb4b|FIX-08 同路径|
|307 c64c892a6|option/tls.go|M +48/−48|ReplaceInboundTLSOptions|改 5935461bf ≈1cf53eb4b|同路径|
|307 c64c892a6|option/types.go|M +17/−0|UnmarshalJSONContext,DescribeSchema|同 89d75780a ≈1cf53eb4b|同路径|
|307 c64c892a6|option/wireguard.go|M +7/−7||改 ad02246f6 ≈1cf53eb4b|ARCH-01/FIX-01 同路径|
|308 ea106ba86|adapter/platform.go|M +17/−0|UsePlatformAutoRedirect,CreateAutoRedirect,Close,UpdateRouteAddressSet|改 f81347794 ≈071056b98|同路径|
|308 ea106ba86|common/srs/binary.go|M +4/−4|readDefaultRule,writeDefaultRule|改 f82277765 ≈071056b98|同路径|
|308 ea106ba86|common/srs/ip_cidr.go|M +41/−2|readPrefix,ReadPrefix,writePrefix,WritePrefix,WriteRouteAddressSet…|同 8a1da2acd ≈071056b98|同路径|
|308 ea106ba86|daemon/instance.go|M +1/−1|newInstance|改 8a1da2acd ≈071056b98|MEM-07 同路径|
|308 ea106ba86|experimental/boxdd/platform_linux.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 8a1da2acd ≈071056b98|同路径|
|308 ea106ba86|experimental/boxdd/platform_windows.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 8a1da2acd ≈071056b98|同路径|
|308 ea106ba86|experimental/libbox/config.go|M +8/−0|CreateBridge,UsePlatformAutoRedirect,CreateAutoRedirect|改 8a1da2acd ≈071056b98|MEM-07 同路径|
|308 ea106ba86|experimental/libbox/platform.go|M +14/−0|UsePlatformAutoRedirect,CreateAutoRedirect,JudgeFlow,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 f81347794 ≈071056b98|MEM-07 同路径|
|308 ea106ba86|experimental/libbox/redirect.go|A +121/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 b72f5b80a ≈071056b98|MEM-07 同路径|
|308 ea106ba86|experimental/libbox/redirect_linux.go|A +153/−0|NewAutoRedirectService,Close,UpdateRouteAddressSet,JudgeFlow,NewConnectionEx…|改 57dbe9c51 ≈071056b98|MEM-07 同路径|
|308 ea106ba86|experimental/libbox/redirect_stub.go|A +9/−0|NewAutoRedirectService|改 8a1da2acd ≈071056b98|MEM-07 同路径|
|308 ea106ba86|experimental/libbox/service.go|M +74/−0|Close,UsePlatformAutoRedirect,CreateAutoRedirect,RedirectListenerFileDescriptor,RouteAddressSetFileDescriptor…|改 f81347794 ≈071056b98|MEM-07 同路径|
|308 ea106ba86|option/tun.go|M +1/−0||改 6d4100a29 ≈071056b98|同路径|
|308 ea106ba86|protocol/tun/inbound.go|M +128/−95|RegisterInbound,NewInbound,Start,routeAddressSetPrefixes,JudgeFlow…|改 6d4100a29 ≈f3bf0b59c|ARCH-02 同路径|
|308 ea106ba86|protocol/tun/redirect_platform_linux.go|A +96/−0|newPlatformAutoRedirect,Start,routeAddressSetFileDescriptor,UpdateRouteAddressSet,Close|改 582e23fc3 ≈071056b98|ARCH-02 同路径|
|308 ea106ba86|protocol/tun/redirect_platform_other.go|A +12/−0|newPlatformAutoRedirect|同 8a1da2acd ≈071056b98|ARCH-02 同路径|
|309 183ce816d|protocol/anytls/client_metadata.go|D +0/−64|sessionClientOf,rewriteClientMetadata|离 3cb86e6e0 ≈0797627d7|未定位|
|309 183ce816d|protocol/anytls/inbound.go|M +11/−9|NewInbound|改 3cb86e6e0 ≈0797627d7|同路径|
|309 183ce816d|protocol/anytls/outbound.go|M +15/−38|NewOutbound,Start,createProxy,DialContext|改 2c6129178 ≈0797627d7|同路径|
|310 f82277765|common/ipset/set.go|A +149/−0|FromIPSet,FromRanges,Ranges4,Ranges6,Contains…|改 54e70efc5 ≈9018ba8aa|同路径|
|310 f82277765|common/srs/binary.go|M +86/−46|Read,Write,readRule,writeRule,readDefaultRule…|改 13a1721a3 ≈9018ba8aa|同路径|
|310 f82277765|common/srs/ip_set.go|M +63/−38|readIPSet,readIPSetAddr,writeIPSet,writeIPSetAddr|同 54e70efc5 ≈9018ba8aa|同路径|
|310 f82277765|common/srs/mmap.go|A +403/−0|writeMatcher,writeAdGuardMatcher,writeIPSet,WriteMmap,size…|同 54e70efc5 ≈9018ba8aa|同路径|
|310 f82277765|common/srs/mmap_stub.go|A +13/−0|mmapFile|同 54e70efc5 ≈9018ba8aa|同路径|
|310 f82277765|common/srs/mmap_unix.go|A +20/−0|mmapFile|同 54e70efc5 ≈9018ba8aa|同路径|
|310 f82277765|option/rule_set.go|M +3/−4||改 f3f754ddb ≈9018ba8aa|同路径|
|310 f82277765|route/rule/rule_item_cidr.go|M +4/−3|NewIPCIDRItem,NewRawIPCIDRItem|改 13a1721a3 ≈9018ba8aa|JJB-ARCH-03 同路径|
|310 f82277765|route/rule/rule_set.go|M +1/−1|extractIPSetFromRule|改 54e70efc5 ≈9018ba8aa|JJB-ARCH-03 同路径|
|310 f82277765|route/rule/rule_set_local.go|M +1/−2|reloadFile|改 54e70efc5 ≈9018ba8aa|JJB-ARCH-03 同路径|
|310 f82277765|route/rule/rule_set_mmap_ios.go|A +44/−0|mmapRuleSet,writeAndMmapRuleSet|改 54e70efc5 ≈9018ba8aa|JJB-ARCH-03 同路径|
|310 f82277765|route/rule/rule_set_mmap_stub.go|A +14/−0|mmapRuleSet|改 54e70efc5 ≈9018ba8aa|JJB-ARCH-03 同路径|
|310 f82277765|route/rule/rule_set_remote.go|M +1/−1|loadBytes|改 54e70efc5 ≈9018ba8aa|JJB-ARCH-03 同路径|
|311 ce3073cd4|adapter/experimental.go|M +1/−0|Flush|同 e13830aa0 ≈d4906b8c5|同路径|
|311 ce3073cd4|constant/timeout.go|M +14/−15||改 e13e6ce67 ≈1831b0e29|同路径|
|311 ce3073cd4|dns/transport/fakeip/store.go|M +1/−4|Create|改 6af55741a ≈5a79bf7c9|FIX-04 同路径|
|311 ce3073cd4|experimental/cachefile/cache.go|M +74/−57|New,Start,startCacheCleanup,start,resetDB|改 e13e6ce67 ≈5a79bf7c9|JJB-ARCH-07 同路径|
|311 ce3073cd4|experimental/cachefile/dns_cache.go|M +44/−91|StoreDNS,LoadDNSCache,queueDNSCacheSave,flushPendingDNSCache,flushPendingDNSCacheWith…|改 e13830aa0 ≈d4906b8c5|JJB-ARCH-07 同路径|
|311 ce3073cd4|experimental/cachefile/fakeip.go|M +99/−89|FakeIPMetadata,putFakeIPMetadata,queueFakeIP,putFakeIP,FakeIPLoad…|改 6af55741a ≈5a79bf7c9|JJB-ARCH-07 同路径|
|311 ce3073cd4|experimental/cachefile/pending.go|A +152/−0|newPendingWrites,enqueueLocked,loopFlush,Flush,writePending…|改 e13830aa0 ≈5a79bf7c9|JJB-ARCH-07 同路径|
|311 ce3073cd4|experimental/cachefile/rdrc.go|M +29/−67|RDRCTimeout,LoadRDRC,queueRDRC|改 e13830aa0 ≈5a79bf7c9|JJB-ARCH-07 同路径|
|311 ce3073cd4|option/experimental.go|M +16/−8|import|改 e13830aa0 ≈d4906b8c5|同路径|
|311 ce3073cd4|service/oomkiller/service.go|M +1/−1|startTimer|改 6d4100a29 ≈d4906b8c5|同路径|
|311 ce3073cd4|service/oomkiller/timer.go|M +12/−3|newAdaptiveTimer,poll,belowTrigger,releaseMemory|改 6d4100a29 ≈d4906b8c5|同路径|
|311 ce3073cd4|service/oomkiller/timer_darwin.go|M +1/−4|releaseMemory|同 e13830aa0 ≈d4906b8c5|未定位|
|312 2c6129178|protocol/anytls/outbound.go|M +13/−1|RegisterOutbound,MultiplexEnabled,InterfaceUpdated,CloseIdleConnections|改 ad02246f6 ≈cd7b85f4f|同路径|
|313 ad02246f6|adapter/endpoint.go|M +6/−0|OnDemand,SetKeepIdleConnections|改 4913f787f ≈8d035c948|同路径|
|313 ad02246f6|common/urltest/urltest.go|M +2/−0|URLTest|改 6048daeee ≈8d035c948|同路径|
|313 ad02246f6|option/openconnect.go|M +1/−0||同 512c8cf9b ≈8d035c948|同路径|
|313 ad02246f6|option/openvpn.go|M +1/−0||改 89d75780a ≈8d035c948|同路径|
|313 ad02246f6|option/tailscale.go|M +1/−0||改 d9e9e216f ≈8d035c948|FIX-08 同路径|
|313 ad02246f6|option/wireguard.go|M +1/−0||改 89d75780a ≈8d035c948|ARCH-01/FIX-01 同路径|
|313 ad02246f6|protocol/anytls/outbound.go|M +5/−1|InterfaceUpdated,SetKeepIdleConnections|同 3cb86e6e0 ≈8d035c948|同路径|
|313 ad02246f6|protocol/openconnect/client.go|M +58/−4|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 f312124af ≈8d035c948|同路径|
|313 ad02246f6|protocol/openvpn/client.go|M +58/−4|NewClientEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections,waitReady…|改 f312124af ≈8d035c948|同路径|
|313 ad02246f6|protocol/tailscale/endpoint.go|M +150/−0|NewEndpoint,postStart,watchState,InterfaceUpdated,OnDemand…|改 f312124af ≈8d035c948|FIX-08 同路径|
|313 ad02246f6|protocol/tailscale/port.go|M +1/−0|WritePackets|改 f312124af ≈8d035c948|FIX-08 同路径|
|313 ad02246f6|protocol/wireguard/endpoint.go|M +11/−0|NewEndpoint,InterfaceUpdated,OnDemand,SetKeepIdleConnections|改 f312124af ≈8d035c948|ARCH-01/FIX-01 同路径|
|313 ad02246f6|route/reference.go|M +62/−8|NewReferenceManager,Start,update,applyKeepIdle|改 3cd732d7f ≈8d035c948|ARCH-05 同路径|
|313 ad02246f6|transport/wireguard/endpoint.go|M +65/−14|Start,DialContext,ListenPacket,SetIdle,resume…|离 f312124af ≈ce4f96db8|ARCH-01/FIX-01 同路径|
|313 ad02246f6|transport/wireguard/port.go|M +2/−1|PortMTU|离 17aa3ddf6 ≈8d035c948|ARCH-01/FIX-01 同路径|
|314 f81347794|adapter/platform.go|M +5/−5||改 8a1da2acd ≈e4ae5cc64|同路径|
|314 f81347794|common/dialer/default.go|M +2/−2|dialAttribution|改 6d4100a29 ≈e4ae5cc64|同路径|
|314 f81347794|common/process/searcher_darwin_shared.go|M +33/−22|find,parseDarwinConnectionEntry|同 dce3924c3 ≈e4ae5cc64|同路径|
|314 f81347794|common/process/searcher_linux.go|M +2/−2|FindProcessInfo|改 557ba8e22 ≈e4ae5cc64|同路径|
|314 f81347794|common/process/searcher_windows.go|M +35/−4|Close,getServiceDLLPath|改 a45a93af6 ≈e4ae5cc64|同路径|
|314 f81347794|daemon/started_service.go|M +4/−2|buildConnectionProto|改 faf57cca4 ≈e4ae5cc64|MEM-07 同路径|
|314 f81347794|experimental/clashapi/connections.go|M +4/−4|MarshalJSON|同 dce3924c3 ≈e4ae5cc64|同路径|
|314 f81347794|experimental/libbox/connection_owner_darwin.go|M +5/−2|FindConnectionOwner|改 dce3924c3 ≈e4ae5cc64|MEM-07 同路径|
|314 f81347794|experimental/libbox/oom_report.go|M +4/−4|buildOOMConnection|改 dce3924c3 ≈e4ae5cc64|MEM-07 同路径|
|314 f81347794|experimental/libbox/platform.go|M +9/−0|SetProcessPaths,ProcessPaths|改 931cb8944 ≈e4ae5cc64|MEM-07 同路径|
|314 f81347794|experimental/libbox/service.go|M +8/−4|FindConnectionOwner|改 931cb8944 ≈e4ae5cc64|MEM-07 同路径|
|314 f81347794|route/process_cache.go|M +7/−6|searchProcessInfo|改 adf73b68c ≈e4ae5cc64|JJB-ARCH-03 同路径|
|314 f81347794|route/rule/rule_item_package_name.go|M +2/−2|NewPackageNameItem|同 dce3924c3 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|314 f81347794|route/rule/rule_item_package_name_regex.go|M +2/−2|NewPackageNameRegexItem|同 dce3924c3 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|314 f81347794|route/rule/rule_item_process_name.go|M +5/−2|NewProcessItem|改 dce3924c3 ≈eff903cb0|JJB-ARCH-03 同路径|
|314 f81347794|route/rule/rule_item_process_path.go|M +3/−6|Match|改 dce3924c3 ≈eff903cb0|JJB-ARCH-03 同路径|
|314 f81347794|route/rule/rule_item_process_path_regex.go|M +3/−2|NewProcessPathRegexItem|同 dce3924c3 ≈e4ae5cc64|JJB-ARCH-03 同路径|
|314 f81347794|service/powerreport/record.go|M +1/−1||同 dce3924c3 ≈e4ae5cc64|同路径|
|314 f81347794|service/resolved/resolve1.go|M +6/−6|createMetadata,log,logRequest|改 dce3924c3 ≈e4ae5cc64|同路径|
|315 557ba8e22|common/process/searcher_linux.go|M +20/−15|FindProcessInfo,resolveSocketByNetlink,findProcessPath,findProcessPaths,buildProcessPaths|改 dce3924c3 ≈c896a3dfa|同路径|
|316 3cd732d7f|route/reference.go|M +0/−5|update|改 37fffa325 ≈9e81e3361|ARCH-05 同路径|
|317 6d4100a29|adapter/network.go|M +1/−0|ReleaseMemory|改 b72f5b80a ≈ab0e167c1|同路径|
|317 6d4100a29|common/dialer/default.go|M +15/−12|NewDefault|改 70e4310bf ≈ab0e167c1|同路径|
|317 6d4100a29|common/listener/listener_udp.go|M +1/−0|DialContext|改 ef3c5a4f0 ≈1f18ded09|同路径|
|317 6d4100a29|common/listener/socket_buffer_bsd.go|A +20/−0|import,OnceValue,SysctlUint32,sbreserve|同 839fefed2 ≈ab0e167c1|同路径|
|317 6d4100a29|common/listener/socket_buffer_other.go|A +11/−0|UDPSocketBufferSize|同 839fefed2 ≈ab0e167c1|同路径|
|317 6d4100a29|constant/network.go|M +4/−1|const|改 839fefed2 ≈839fefed2|同路径|
|317 6d4100a29|experimental/deprecated/constants.go|M +10/−0||改 839fefed2 ≈ab0e167c1|同路径|
|317 6d4100a29|experimental/libbox/setup.go|M +1/−1|ReloadSetupOptions|改 839fefed2 ≈ab0e167c1|MEM-07 同路径|
|317 6d4100a29|option/tun.go|M +3/−1||改 8a1da2acd ≈ab0e167c1|同路径|
|317 6d4100a29|protocol/tun/inbound.go|M +27/−3|NewInbound,Start|改 d9e9e216f ≈ab0e167c1|ARCH-02 同路径|
|317 6d4100a29|route/conn.go|M +123/−27|Start,CloseAll,NewConnection,NewPacketConnection,packetConnectionCopy…|改 153a88bf2 ≈eda056283|MEM-05 同路径|
|317 6d4100a29|route/network.go|M +10/−0|FlushSystemDNSCache,ReleaseMemory|改 b72f5b80a ≈ab0e167c1|JJB-ARCH-03 同路径|
|317 6d4100a29|route/splice.go|A +321/−0|unwrapSpliceTarget,spliceClose,spliceConnection,unwrapSpliceSource,takeCached…|同 839fefed2 ≈ab0e167c1|JJB-ARCH-03 同路径|
|317 6d4100a29|service/oomkiller/promote.go|M +3/−3|PromoteDraft,draftNotable,promoteDirectory|同 839fefed2 ≈ab0e167c1|同路径|
|317 6d4100a29|service/oomkiller/recorder.go|M +1/−1|WriteReport|改 839fefed2 ≈ab0e167c1|同路径|
|317 6d4100a29|service/oomkiller/service.go|M +13/−3|NewService,MemoryPressure,startTimer|改 f312124af ≈ab0e167c1|同路径|
|317 6d4100a29|service/oomkiller/timer.go|M +101/−13|buildTimerConfig,newAdaptiveTimer,poll,releaseIdleMemory,hasMeaningfulDrop…|改 d31a43ff3 ≈ab0e167c1|同路径|
|318 f312124af|include/openconnect_stub.go|M +0/−3||同 d319942c0 ≈ea1d4fbac|同路径|
|318 f312124af|include/openvpn_stub.go|M +0/−6||同 d319942c0 ≈ea1d4fbac|同路径|
|318 f312124af|protocol/openconnect/client.go|M +12/−10|NewEndpoint,Start|改 17aa3ddf6 ≈ea1d4fbac|同路径|
|318 f312124af|protocol/openvpn/client.go|M +12/−10|NewClientEndpoint,Start|改 17aa3ddf6 ≈ea1d4fbac|同路径|
|318 f312124af|protocol/openvpn/server.go|M +12/−9|NewServerEndpoint,validateServerTopology,Start|改 17aa3ddf6 ≈ea1d4fbac|同路径|
|318 f312124af|protocol/tailscale/certificate.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/certificate_provider.go|M +1/−1||改 37fffa325 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/dns_transport.go|M +1/−1||改 931cb8944 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/endpoint.go|M +32/−139|NewEndpoint,Start,postStart,DialContext,listenPacketWithAddress…|改 d9e9e216f ≈383b046cb|FIX-08 同路径|
|318 f312124af|protocol/tailscale/hostinfo_tvos.go|M +1/−1||离 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/ping.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/port.go|M +1/−1||改 d9e9e216f ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/status.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/taildrop.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/taildrop_send.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tailssh/recording.go|M +1/−1||离 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tailssh/server.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tailssh/server_helper_unix.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tailssh/server_helper_windows.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tailssh/session.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tailssh/session_android.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tailssh/session_ios.go|M +1/−1||同 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tailssh/session_platform.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tailssh/session_unix.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tailssh/session_windows.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tailssh/switch_user_linux.go|M +1/−1||同 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tailssh/switch_user_other.go|M +1/−1||同 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tailssh/user.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tailssh/user_android.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tailssh/user_unix.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tailssh/user_windows.go|M +1/−1||改 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tun_device_unix.go|M +1/−1||离 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/tailscale/tun_device_windows.go|M +1/−1||离 d319942c0 ≈ea1d4fbac|FIX-08 同路径|
|318 f312124af|protocol/wireguard/endpoint.go|M +5/−1|NewEndpoint,Start|改 d9e9e216f ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|318 f312124af|service/derp/service.go|M +1/−1||改 d9e9e216f ≈ea1d4fbac|同路径|
|318 f312124af|service/oomkiller/service.go|M +8/−0|NewService,MemoryPressure|改 e13830aa0 ≈ea1d4fbac|同路径|
|318 f312124af|transport/openconnect/device.go|M +31/−17|NewDevice,newStack|离 17aa3ddf6 ≈383b046cb|未定位|
|318 f312124af|transport/openconnect/device_stack.go|M +44/−269|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 17aa3ddf6 ≈ea1d4fbac|未定位|
|318 f312124af|transport/openconnect/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 d319942c0 ≈ea1d4fbac|未定位|
|318 f312124af|transport/openconnect/device_system_stack.go|M +1/−7|newSystemStackDevice|离 17aa3ddf6 ≈383b046cb|未定位|
|318 f312124af|transport/openvpn/device.go|M +31/−17|NewDevice,newStack|离 17aa3ddf6 ≈383b046cb|未定位|
|318 f312124af|transport/openvpn/device_stack.go|M +41/−266|newStackDevice,UpdateConfiguration,updateAddresses,WriteInboundBuffers,DialContext…|离 17aa3ddf6 ≈ea1d4fbac|未定位|
|318 f312124af|transport/openvpn/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 d319942c0 ≈ea1d4fbac|未定位|
|318 f312124af|transport/openvpn/device_system_stack.go|M +1/−7|newSystemStackDevice|离 17aa3ddf6 ≈383b046cb|未定位|
|318 f312124af|transport/wireguard/device.go|M +26/−5|NewDevice,newStack,deviceAddresses|离 65ac37e8f ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|318 f312124af|transport/wireguard/device_stack.go|M +58/−239|DialContext,bindAddress,SetDevice,File,Read…|离 65ac37e8f ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|318 f312124af|transport/wireguard/device_stack_gonet.go|D +0/−79|DialTCPWithBind|离 ce2448e1a ≈bb3e3b132|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|318 f312124af|transport/wireguard/device_stack_stub.go|D +0/−13|newStackDevice,newSystemStackDevice|离 d319942c0 ≈ea1d4fbac|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|318 f312124af|transport/wireguard/device_system.go|M +1/−16|newSystemDevice|离 65ac37e8f ≈383b046cb|ARCH-01/FIX-01 同路径|
|318 f312124af|transport/wireguard/device_system_stack.go|M +68/−192|newSystemStackDevice,Write,Close,writeStack,isLocalDestination…|离 65ac37e8f ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|318 f312124af|transport/wireguard/endpoint.go|M +17/−11|NewEndpoint,Initialize,Close|离 6367331c1 ≈ea1d4fbac|ARCH-01/FIX-01 同路径|
|319 d9e9e216f|adapter/router.go|M +4/−8|JudgeFlow|改 f8bb17cbd ≈3adaf962a|同路径|
|319 d9e9e216f|cmd/sing-box/cmd_generate_tailcat.go|A +42/−0|init,generateTailcatKey|同 bddbd4c94 ≈0dc59c075|同路径|
|319 d9e9e216f|constant/proxy.go|M +3/−0|ProxyDisplayName|改 17aa3ddf6 ≈0dc59c075|同路径|
|319 d9e9e216f|include/registry.go|M +2/−0|InboundRegistry,OutboundRegistry|改 17aa3ddf6 ≈0dc59c075|同路径|
|319 d9e9e216f|include/tailscale.go|M +10/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 bddbd4c94 ≈0dc59c075|FIX-08 同路径|
|319 d9e9e216f|include/tailscale_stub.go|M +14/−0|registerTailscaleEndpoint,registerTailcatInbound,registerTailcatOutbound|同 bddbd4c94 ≈0dc59c075|FIX-08 同路径|
|319 d9e9e216f|option/tailcat.go|A +74/−0|MarshalJSON,UnmarshalJSON,DescribeSchema|改 bddbd4c94 ≈0dc59c075|同路径|
|319 d9e9e216f|option/tailscale.go|M +2/−0||改 89d75780a ≈0dc59c075|FIX-08 同路径|
|319 d9e9e216f|protocol/openconnect/endpoint.go|M +1/−1|judgeOpenConnectFlow|改 f8bb17cbd ≈3adaf962a|同路径|
|319 d9e9e216f|protocol/openvpn/endpoint.go|M +1/−1|judgeOpenVPNFlow|改 f8bb17cbd ≈4b95aeefe|同路径|
|319 d9e9e216f|protocol/tailscale/endpoint.go|M +13/−135|Start,start,listenPacket,postStart|改 6367331c1 ≈0dc59c075|FIX-08 同路径|
|319 d9e9e216f|protocol/tailscale/port.go|M +1/−1|JudgeFlow|改 17aa3ddf6 ≈3adaf962a|FIX-08 同路径|
|319 d9e9e216f|protocol/tailscale/system_binding.go|A +149/−0|newSystemBinding,hooks,watch|离 bddbd4c94 ≈0dc59c075|FIX-08 同路径|
|319 d9e9e216f|protocol/tailscale/tailcat_derp.go|A +171/−0|newTailcatDERP,start,resolve,fetchMap,staleOr…|改 8e6079212 ≈0dc59c075|FIX-08 同路径|
|319 d9e9e216f|protocol/tailscale/tailcat_disco.go|A +101/−0|isTailcatMeowPacket,isTailcatMeowedPacket,encodeTailcatMeowPing,encodeTailcatMeowed,parseTailcatMeowPing…|离 bddbd4c94 ≈0dc59c075|FIX-08 同路径|
|319 d9e9e216f|protocol/tailscale/tailcat_inbound.go|A +248/−0|RegisterTailcatInbound,NewTailcatInbound,PublicKey,UserPublicKeys,References…|改 bddbd4c94 ≈bcb605417|FIX-08 同路径|
|319 d9e9e216f|protocol/tailscale/tailcat_key.go|A +74/−0|NewTailcatPrivateKey,TailcatPublicKey,TailcatDiscoPrivateKey,DecodeTailcatKey,EncodeTailcatKey…|改 bddbd4c94 ≈0dc59c075|FIX-08 同路径|
|319 d9e9e216f|protocol/tailscale/tailcat_node.go|A +639/−0|newTailcatNode,buildFilter,start,close,selfNode…|改 bddbd4c94 ≈0dc59c075|FIX-08 同路径|
|319 d9e9e216f|protocol/tailscale/tailcat_outbound.go|A +438/−0|RegisterTailcatOutbound,NewTailcatOutbound,Start,closeNodeLocked,acquire…|改 bddbd4c94 ≈0dc59c075|FIX-08 同路径|
|319 d9e9e216f|protocol/tun/inbound.go|M +1/−1|JudgeFlow|改 3af39a1a9 ≈c07264ab1|ARCH-02 同路径|
|319 d9e9e216f|protocol/wireguard/endpoint.go|M +1/−1|JudgeFlow|改 69f828966 ≈3adaf962a|ARCH-01/FIX-01 同路径|
|319 d9e9e216f|service/derp/service.go|M +40/−0|NewService,Start|改 0cdfc45e2 ≈0dc59c075|同路径|
|321 a45a93af6|common/process/searcher_windows.go|M +1/−1|Close|改 dce3924c3 ≈0b0b9e884|同路径|
|322 f3f754ddb|option/rule.go|M +2/−2||改 13a1721a3 ≈66019b502|同路径|
|322 f3f754ddb|option/rule_dns.go|M +2/−2||改 13a1721a3 ≈66019b502|同路径|
|322 f3f754ddb|option/rule_set.go|M +2/−2||改 13a1721a3 ≈66019b502|同路径|
|322 f3f754ddb|schema/generator.go|M +33/−14|Describe,FlattenStruct,taggedFieldNode|改 13a1721a3 ≈66019b502|同路径|
|322 f3f754ddb|schema/schema.go|M +33/−0|DurationNode,IPAddressNode,IPPrefixNode,IPAddressOrPrefixNode|同 0792e2135 ≈66019b502|同路径|
|323 85180476a|common/sniff/dns.go|M +65/−19|StreamDomainNameQuery,DomainNameQuery,verifyDNSQueryHeader|同 62230c9f9 ≈55167590a|同路径|
|324 3af39a1a9|protocol/tun/inbound.go|M +3/−0|routeAddressSetPrefixes|改 b72f5b80a ≈18faa1fe5|ARCH-02 同路径|
|325 868bd4428|common/badhttp/badhttp.go|A +36/−0|ReadRequest,URLSetPath,ParseBasicAuth,SourceAddress,ForwardedSource|改 d2467461b ≈736f6d227|同路径|
|325 868bd4428|common/httpclient/http3_transport.go|M +20/−15|newHTTP3RoundTripper,markH3Broken,NewQUICConfig|改 0cdfc45e2 ≈736f6d227|ARCH-06 同路径|
|325 868bd4428|common/sniff/http.go|M +2/−2|ReadRequest,NewReader|同 d2467461b ≈736f6d227|同路径|
|325 868bd4428|dns/transport/https.go|M +2/−2|NewHTTPS|改 d2467461b ≈736f6d227|FIX-04 同路径|
|325 868bd4428|dns/transport/quic/http3.go|M +2/−2|NewHTTP3|改 0cdfc45e2 ≈736f6d227|FIX-04 同路径|
|325 868bd4428|include/quic.go|M +1/−0||改 17aa3ddf6 ≈736f6d227|同路径|
|325 868bd4428|option/http.go|M +54/−17|MarshalJSON,UnmarshalJSON,UnmarshalJSONContext,unmarshalHTTPClientVersionOptions,unmarshalHTTPVersionOptions…|改 d2467461b ≈736f6d227|同路径|
|325 868bd4428|option/simple.go|M +85/−3|Versions,MarshalJSON,UnmarshalJSONContext,DescribeSchema|改 d2467461b ≈736f6d227|同路径|
|325 868bd4428|protocol/http/inbound.go|M +80/−19|NewInbound,Start,startHTTP3,NewConnection|改 17aa3ddf6 ≈f30cfe8db|FIX-06 同路径|
|325 868bd4428|protocol/http/outbound.go|M +101/−17|RegisterOutbound,NewOutbound,MultiplexEnabled,InterfaceUpdated,Start|改 17aa3ddf6 ≈736f6d227|FIX-06 同路径|
|325 868bd4428|protocol/http/quic/inbound_init.go|A +111/−0|init,SendDatagram,Close|离 17aa3ddf6 ≈736f6d227|FIX-06 transport/http/forward.go|
|325 868bd4428|protocol/hysteria2/realm.go|M +2/−2|NewRealmService|改 d2467461b ≈736f6d227|同路径|
|325 868bd4428|protocol/mixed/inbound.go|M +31/−19|NewInbound,Start,newConnection|改 5ac9b57f2 ≈f30cfe8db|同路径|
|325 868bd4428|protocol/naive/inbound.go|M +3/−3|ServeHTTP|改 d2467461b ≈736f6d227|同路径|
|325 868bd4428|service/ssmapi/api.go|M +2/−2|Route|同 d2467461b ≈736f6d227|同路径|
|325 868bd4428|transport/http/capsule.go|A +402/−0|readVarint,decodeVarint,varintLen,putVarint,readDatagramCapsule…|改 17aa3ddf6 ≈736f6d227|FIX-06 同路径|
|325 868bd4428|transport/http/client.go|A +403/−0|NewClient,ResolveVersion,MultiplexEnabled,http3Available,markHTTP3Broken…|改 17aa3ddf6 ≈736f6d227|FIX-06 同路径|
|325 868bd4428|transport/http/client_h2.go|A +127/−0|acquireHTTP2,connectHTTP2,roundTripHTTP2,connectAndClose|改 17aa3ddf6 ≈736f6d227|FIX-06 同路径|
|325 868bd4428|transport/http/client_h3.go|A +331/−0|init,newHTTP3Client,acquire,openStream,DialContext…|改 17aa3ddf6 ≈736f6d227|FIX-06 同路径|
|325 868bd4428|transport/http/connect_udp.go|A +178/−0|parseConnectUDPTarget,connectUDPURL,requestIsConnectUDP,serveConnectUDP,connectUDPHTTP1…|改 17aa3ddf6 ≈736f6d227|FIX-06 同路径|
|325 868bd4428|transport/http/extended_connect.go|A +14/−0|init|离 af69705ff ≈736f6d227|FIX-06 transport/http/client.go|
|325 868bd4428|transport/http/forward.go|A +250/−0|closed,readResponse,closeErr,openUpstream,serveForward…|改 17aa3ddf6 ≈736f6d227|FIX-06 同路径|
|325 868bd4428|transport/http/header.go|A +82/−0|〔略〕|同 d2467461b ≈736f6d227|FIX-06 同路径|
|325 868bd4428|transport/http/reader.go|A +65/−0|NewReader,setLimit,cachedConn,Read|同 d2467461b ≈736f6d227|FIX-06 同路径|
|325 868bd4428|transport/http/server.go|A +124/−0|NewServer,ServeConnection,HTTP3Handler,finishConnection|改 17aa3ddf6 ≈736f6d227|FIX-06 同路径|
|325 868bd4428|transport/http/server_conn.go|A +173/−0|serve,serveRequest,serveConnect,reject,rejectAndClose…|改 17aa3ddf6 ≈736f6d227|FIX-06 同路径|
|325 868bd4428|transport/http/server_h2.go|A +277/−0|isHTTP2Preface,ConnectionState,serveHTTP2,ServeHTTP,serveConnect…|改 17aa3ddf6 ≈736f6d227|FIX-06 同路径|
|325 868bd4428|transport/http/stream_conn.go|A +108/−0|Read,Write,wrapError,CloseWrite,Close…|离 d2467461b ≈736f6d227|FIX-06 同路径|
|325 868bd4428|transport/v2raygrpclite/server.go|M +2/−2|ServeHTTP|改 d2467461b ≈736f6d227|同路径|
|325 868bd4428|transport/v2rayhttp/client.go|M +2/−2|NewClient|改 d2467461b ≈736f6d227|同路径|
|325 868bd4428|transport/v2rayhttp/server.go|M +2/−2|ServeHTTP|改 d2467461b ≈736f6d227|同路径|
|325 868bd4428|transport/v2rayhttpupgrade/client.go|M +2/−2|NewClient|改 48a4a12c9 ≈736f6d227|同路径|
|325 868bd4428|transport/v2rayhttpupgrade/server.go|M +2/−2|ServeHTTP|同 d2467461b ≈736f6d227|同路径|
|325 868bd4428|transport/v2raywebsocket/client.go|M +2/−2|NewClient|改 27c872d81 ≈736f6d227|同路径|
|325 868bd4428|transport/v2raywebsocket/server.go|M +2/−2|ServeHTTP|同 d2467461b ≈736f6d227|同路径|
|326 6af55741a|adapter/fakeip.go|M +0/−1||改 e13e6ce67 ≈cf061a806|同路径|
|326 6af55741a|dns/transport/fakeip/memory.go|M +0/−3|FakeIPSaveMetadata,FakeIPSaveMetadataAsync|改 e13e6ce67 ≈cf061a806|FIX-04 同路径|
|326 6af55741a|dns/transport/fakeip/store.go|M +42/−24|broadcastAddress,nextAddress,Create|改 0964977b7 ≈cf061a806|FIX-04 同路径|
|326 6af55741a|experimental/cachefile/fakeip.go|M +12/−18|FakeIPMetadata,FakeIPSaveMetadataAsync,FakeIPStoreAsync,queueFakeIP,putFakeIP…|改 0964977b7 ≈cf061a806|JJB-ARCH-07 同路径|
|327 17aa3ddf6|constant/proxy.go|M +6/−0|ProxyDisplayName|改 bddbd4c94 ≈93ac25d89|同路径|
|327 17aa3ddf6|include/quic.go|M +0/−1||同 d2467461b ≈93ac25d89|同路径|
|327 17aa3ddf6|include/registry.go|M +2/−0|EndpointRegistry|改 b1faeb0bb ≈93ac25d89|同路径|
|327 17aa3ddf6|option/masque.go|A +121/−0|ResolvedVersion,MarshalJSON,UnmarshalJSONContext,DescribeSchema,Versions|改 77a05b927 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|327 17aa3ddf6|protocol/http/inbound.go|M +3/−23|NewInbound,Start|改 5ac9b57f2 ≈93ac25d89|FIX-06 同路径|
|327 17aa3ddf6|protocol/http/outbound.go|M +2/−55|NewOutbound|改 dcb897b1e ≈93ac25d89|FIX-06 同路径|
|327 17aa3ddf6|protocol/http/quic/inbound_init.go|D +0/−111|init,SendDatagram,Close|离 d2467461b ≈93ac25d89|FIX-06 transport/http/forward.go|
|327 17aa3ddf6|protocol/masque/client.go|A +374/−0|NewClientEndpoint,Start,UpdateConfiguration,WriteInboundBuffers,InterfaceUpdated…|改 6367331c1 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|327 17aa3ddf6|protocol/masque/endpoint.go|A +122/−0|RegisterEndpoint,newDeviceOptions,newConnection,newPacketConnection,newDNSPacket…|改 65ac37e8f ≈93ac25d89|ARCH-03/FIX-07 同路径|
|327 17aa3ddf6|protocol/masque/server.go|A +325/−0|NewServerEndpoint,resolve,Start,NewConnection,WriteInboundBuffers…|改 65ac37e8f ≈93ac25d89|ARCH-03/FIX-07 同路径|
|327 17aa3ddf6|protocol/openconnect/client.go|M +14/−11|NewEndpoint,handleTunnelConfiguration,Start|改 6367331c1 ≈93ac25d89|同路径|
|327 17aa3ddf6|protocol/openvpn/client.go|M +18/−11|NewClientEndpoint,handleTunnelConfiguration,Start|改 6367331c1 ≈93ac25d89|同路径|
|327 17aa3ddf6|protocol/openvpn/server.go|M +14/−12|NewServerEndpoint,Start,writeRouteMisses|改 65ac37e8f ≈93ac25d89|同路径|
|327 17aa3ddf6|protocol/tailscale/port.go|M +1/−1|WritePackets|改 69f828966 ≈93ac25d89|FIX-08 同路径|
|327 17aa3ddf6|transport/device/device.go|A +194/−0|New,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|改 65ac37e8f ≈93ac25d89|同路径|
|327 17aa3ddf6|transport/device/stack.go|A +148/−0|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|改 65ac37e8f ≈93ac25d89|同路径|
|327 17aa3ddf6|transport/device/system.go|A +375/−0|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|改 65ac37e8f ≈3dde0fd05|同路径|
|327 17aa3ddf6|transport/device/system_stack.go|A +116/−0|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|改 65ac37e8f ≈93ac25d89|同路径|
|327 17aa3ddf6|transport/http/capsule.go|M +39/−26|readVarint,ReadVarint,decodeVarint,DecodeVarint,varintLen…|改 65ac37e8f ≈93ac25d89|FIX-06 同路径|
|327 17aa3ddf6|transport/http/client.go|M +99/−72|NewClientWithTLS,NewClient,ResetConnections,connect,buildRequestHeader…|改 af69705ff ≈93ac25d89|FIX-06 同路径|
|327 17aa3ddf6|transport/http/client_h2.go|M +1/−10|connectHTTP2,roundTripHTTP2|改 af69705ff ≈93ac25d89|FIX-06 同路径|
|327 17aa3ddf6|transport/http/client_h3.go|M +13/−19|newHTTP3Client,openStream,DialContext,ListenPacket,OpenTunnel…|改 d2467461b ≈93ac25d89|FIX-06 同路径|
|327 17aa3ddf6|transport/http/connect_udp.go|M +3/−78|parseConnectUDPTarget,connectUDPURL,serveConnectUDP,connectUDPHTTP1,connectUDPHTTP2…|改 d2467461b ≈93ac25d89|FIX-06 同路径|
|327 17aa3ddf6|transport/http/forward.go|M +2/−2|serveForward|改 d2467461b ≈93ac25d89|FIX-06 同路径|
|327 17aa3ddf6|transport/http/server.go|M +33/−3|NewServer,ServeConnection,HTTP3Handler,ConfigureTLS,ListenHTTP3|改 d2467461b ≈93ac25d89|FIX-06 同路径|
|327 17aa3ddf6|transport/http/server_conn.go|M +28/−21|serveRequest,serveConnect,reject,rejectAndClose,writeReject|改 d2467461b ≈93ac25d89|FIX-06 同路径|
|327 17aa3ddf6|transport/http/server_h2.go|M +28/−17|ServeHTTP|改 8e6079212 ≈93ac25d89|FIX-06 同路径|
|327 17aa3ddf6|transport/http/server_h3.go|A +109/−0|init,SendDatagram,Close|改 77a05b927 ≈93ac25d89|FIX-06 同路径|
|327 17aa3ddf6|transport/http/tunnel_client.go|A +170/−0|OpenTunnel,openTunnel,openTunnelHTTP1AndClose,openTunnelHTTP1,openTunnelHTTP2…|改 af69705ff ≈93ac25d89|FIX-06 同路径|
|327 17aa3ddf6|transport/http/tunnel_server.go|A +160/−0|authenticate,upgradeTunnelHandler,Request,Source,Accept…|改 77a05b927 ≈93ac25d89|FIX-06 同路径|
|327 17aa3ddf6|transport/masque/capsule.go|A +166/−0|Contains,parseAddresses,parseVersion,parseRoutes,appendAddress…|改 77a05b927 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|327 17aa3ddf6|transport/masque/client.go|A +478/−0|NewClient,Start,Close,notifyStateLocked,loop…|改 65ac37e8f ≈93ac25d89|ARCH-03/FIX-07 同路径|
|327 17aa3ddf6|transport/masque/icmp.go|A +59/−0|packetAddresses,isControlProtocol,decrementHopLimit,buildICMPError|同 77a05b927 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|327 17aa3ddf6|transport/masque/pool.go|A +63/−0|newAddressPool,usable,allocate,release|改 77a05b927 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|327 17aa3ddf6|transport/masque/server.go|A +432/−0|NewServer,NewTunnelRequest,releaseSession,lookup,Contains…|改 65ac37e8f ≈93ac25d89|ARCH-03/FIX-07 同路径|
|327 17aa3ddf6|transport/masque/session.go|A +249/−0|newSession,run,loopDatagram,loopSend,loopCapsule…|改 65ac37e8f ≈3dde0fd05|ARCH-03/FIX-07 同路径|
|327 17aa3ddf6|transport/masque/template.go|A +237/−0|ParseTemplate,Expand,Match,parseTarget|同 77a05b927 ≈93ac25d89|ARCH-03/FIX-07 同路径|
|327 17aa3ddf6|transport/openconnect/configuration.go|A +42/−0|import,const|改 65ac37e8f ≈93ac25d89|同路径|
|327 17aa3ddf6|transport/openconnect/device.go|D +0/−220|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离 d319942c0 ≈93ac25d89|未定位|
|327 17aa3ddf6|transport/openconnect/device_stack.go|D +0/−147|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离 d319942c0 ≈93ac25d89|未定位|
|327 17aa3ddf6|transport/openconnect/device_system.go|D +0/−356|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 4913f787f ≈3dde0fd05|未定位|
|327 17aa3ddf6|transport/openconnect/device_system_stack.go|D +0/−116|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 d319942c0 ≈93ac25d89|未定位|
|327 17aa3ddf6|transport/openvpn/configuration.go|A +37/−0|const|改 65ac37e8f ≈93ac25d89|同路径|
|327 17aa3ddf6|transport/openvpn/device.go|D +0/−228|NewDevice,newStack,SetPacketWriter,writeOutbound,processInboundBuffers…|离 d319942c0 ≈93ac25d89|未定位|
|327 17aa3ddf6|transport/openvpn/device_stack.go|D +0/−156|newStackDevice,Start,UpdateConfiguration,WriteInboundBuffers,writeBuffers…|离 d319942c0 ≈93ac25d89|未定位|
|327 17aa3ddf6|transport/openvpn/device_system.go|D +0/−377|newSystemDevice,Start,startLocked,buildTunOptions,readLoop…|离 4913f787f ≈3dde0fd05|未定位|
|327 17aa3ddf6|transport/openvpn/device_system_stack.go|D +0/−117|newSystemStackDevice,SetPacketWriter,Start,UpdateConfiguration,WriteInboundBuffers…|离 d319942c0 ≈93ac25d89|未定位|
|327 17aa3ddf6|transport/wireguard/port.go|M +1/−1|WritePackets|离 69f828966 ≈93ac25d89|ARCH-01/FIX-01 同路径|
|328 5935461bf|common/httpclient/apple_transport_darwin.go|M +73/−40|verifyApplePinnedPublicKeySHA256,splitApplePinnedHashes,box_apple_http_verify_public_key_sha256,verifyApplePinnedCertificate,box_apple_http_verify_pinned_certificate…|改 b47e01092 ≈d1979042c|ARCH-06 同路径|
|328 5935461bf|common/httpclient/apple_transport_darwin.h|M +7/−3||同 b47e01092 ≈d1979042c|ARCH-06 同路径|
|328 5935461bf|common/tls/apple_client_platform.go|M +2/−2|ClientHandshake|同 b47e01092 ≈d1979042c|LXPORT-04 同路径|
|328 5935461bf|common/tls/std_client.go|M +20/−14|newSTDClient,verifyConnection,VerifyPublicKeySHA256,VerifyPinnedCertificate|改 f41c2e62c ≈72815f8ab|LXPORT-04 同路径|
|328 5935461bf|common/tls/std_server.go|M +8/−3|NewSTDServer|改 f41c2e62c ≈72815f8ab|LXPORT-04 同路径|
|328 5935461bf|common/tls/system_client.go|M +2/−2|ValidateSystemTLSOptions|改 b47e01092 ≈d1979042c|LXPORT-04 同路径|
|328 5935461bf|common/tls/system_client_engine.go|M +4/−1|clone,newSystemTLSConfig|改 b47e01092 ≈d1979042c|LXPORT-04 同路径|
|328 5935461bf|common/tls/utls_client.go|M +3/−3|newUTLSClient|改 0cdfc45e2 ≈d1979042c|LXPORT-04 同路径|
|328 5935461bf|common/tls/windows_client.go|M +2/−2|ClientHandshake|改 b47e01092 ≈d1979042c|LXPORT-04 同路径|
|328 5935461bf|option/tls.go|M +2/−0||改 89d75780a ≈d1979042c|同路径|
|329 af69705ff|transport/http/client.go|M +1/−0|New|改 dcb897b1e ≈fdbdb5cad|FIX-06 同路径|
|329 af69705ff|transport/http/client_h2.go|M +5/−10|acquireHTTP2,roundTripHTTP2|改 d2467461b ≈fdbdb5cad|FIX-06 同路径|
|329 af69705ff|transport/http/client_h2_legacy.go|A +34/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip|离 baef0da9c ≈fdbdb5cad|FIX-06 同路径|
|329 af69705ff|transport/http/client_h2_wrap.go|A +47/−0|newHTTP2ClientConn,isClosed,reserveNewRequest,roundTrip,http2RoundTrip…|离 baef0da9c ≈fdbdb5cad|FIX-06 同路径|
|329 af69705ff|transport/http/extended_connect.go|D +0/−14|init|离 d2467461b ≈fdbdb5cad|FIX-06 transport/http/client.go|
|329 af69705ff|transport/http/extended_connect_legacy.go|A +18/−0|init|改 baef0da9c ≈fdbdb5cad|FIX-06 同路径|
|329 af69705ff|transport/http/extended_connect_wrap_badlinkname.go|A +17/−0|init|改 baef0da9c ≈fdbdb5cad|FIX-06 transport/http/client.go|
|329 af69705ff|transport/http/extended_connect_wrap_stub.go|A +5/−0||离 baef0da9c ≈fdbdb5cad|FIX-06 transport/http/client.go|
|329 af69705ff|transport/http/tunnel_client.go|M +4/−1|openTunnel|改 77a05b927 ≈fdbdb5cad|FIX-06 同路径|
|329 af69705ff|transport/v2rayhttp/force_close_go127.go|M +1/−1||离 1bc8801ab ≈bc74b2031|同路径|
|329 af69705ff|transport/v2rayhttp/force_close_go127_stub.go|M +1/−1||离 baef0da9c ≈bc74b2031|同路径|
|329 af69705ff|transport/v2rayhttp/force_close_legacy.go|M +1/−1||离 baef0da9c ≈bc74b2031|同路径|
|331 b72f5b80a|adapter/network.go|M +2/−0|RegisterBridgeInterface,BridgeInterfaces|改 931cb8944 ≈3b5ae7770|同路径|
|331 b72f5b80a|experimental/libbox/redirect.go|M +3/−0|encodeAutoRedirectOptions,decodeAutoRedirectOptions|改 8a1da2acd ≈3b5ae7770|MEM-07 同路径|
|331 b72f5b80a|protocol/bridge/backend_linux.go|M +49/−99|newBackend,Start,start,startPlatform,batchReadLoop…|改 84bb48615 ≈3b5ae7770|同路径|
|331 b72f5b80a|protocol/bridge/netfilter_linux.go|M +149/−21|cleanupBridgeIptablesTable,setupBridgeFamily,removeBridgeFamily,bridgeFamilyRoute,bridgeFamilyRules…|改 b1daa1ce0 ≈3b5ae7770|同路径|
|331 b72f5b80a|protocol/bridge/service_linux.go|M +23/−66|start,syncEgressFamilyLocked,Close|改 84bb48615 ≈3b5ae7770|同路径|
|331 b72f5b80a|protocol/tun/inbound.go|M +1/−0|Start|改 f8bb17cbd ≈3b5ae7770|ARCH-02 同路径|
|331 b72f5b80a|route/network.go|M +16/−0|AutoRedirectOutputMark,RegisterBridgeInterface,BridgeInterfaces|改 f8bb17cbd ≈3b5ae7770|JJB-ARCH-03 同路径|
|332 13a1721a3|cmd/internal/tun_bench/main.go|D +0/−284|main,main0,runTests,testOnce,Write|离 5d57fee00 ≈83780b4a1|未定位|
|332 13a1721a3|cmd/sing-box/cmd_geoip_export.go|M +9/−2|geoipExport|改 5d57fee00 ≈83780b4a1|同路径|
|332 13a1721a3|common/srs/binary.go|M +9/−15|readDefaultRule,writeRuleItemUint16,writeRuleItemCIDR|改 8e6079212 ≈83780b4a1|同路径|
|332 13a1721a3|option/rule.go|M +2/−2||改 931cb8944 ≈83780b4a1|同路径|
|332 13a1721a3|option/rule_dns.go|M +2/−2||改 931cb8944 ≈83780b4a1|同路径|
|332 13a1721a3|option/rule_set.go|M +2/−2||改 54e70efc5 ≈83780b4a1|同路径|
|332 13a1721a3|route/rule/rule_item_cidr.go|M +12/−19|NewIPCIDRItem|同 54e70efc5 ≈83780b4a1|JJB-ARCH-03 同路径|
|332 13a1721a3|schema/generator.go|M +8/−13|FlattenStruct,taggedFieldNode|改 0792e2135 ≈83780b4a1|同路径|
|333 931cb8944|adapter/dns.go|M +6/−0|ServerAddresses,SearchDomains|改 d553a2943 ≈012bf35a2|同路径|
|333 931cb8944|adapter/network.go|M +6/−5|NormalizeWIFIBSSID|改 f8bb17cbd ≈012bf35a2|同路径|
|333 931cb8944|dns/transport/dhcp/dhcp.go|M +41/−6|RegisterTransport,Reset,ServerAddresses,SearchDomains,exchangeCold…|改 298d6b7e3 ≈012bf35a2|FIX-04 同路径|
|333 931cb8944|dns/transport/local/local.go|M +18/−0|PreferredDomain,ServerAddresses,SearchDomains|改 fc90d7224 ≈012bf35a2|FIX-04 同路径|
|333 931cb8944|dns/transport/local/local_resolved.go|M +2/−0|ServerAddresses|改 b62a84483 ≈012bf35a2|FIX-04 同路径|
|333 931cb8944|dns/transport/local/local_resolved_linux.go|M +14/−4|Environment,ServerAddresses,createResolvedServerSet|改 66502b620 ≈012bf35a2|FIX-04 同路径|
|333 931cb8944|experimental/libbox/dns.go|M +30/−0|PreferredDomain,ServerAddresses,SearchDomains|改 b62a84483 ≈012bf35a2|MEM-07 同路径|
|333 931cb8944|experimental/libbox/platform.go|M +5/−4||改 8a1da2acd ≈012bf35a2|MEM-07 同路径|
|333 931cb8944|experimental/libbox/service.go|M +3/−2|NetworkInterfaces|改 8a1da2acd ≈012bf35a2|MEM-07 同路径|
|333 931cb8944|option/rule.go|M +2/−0||改 153a88bf2 ≈012bf35a2|同路径|
|333 931cb8944|option/rule_dns.go|M +2/−0||改 0792e2135 ≈012bf35a2|同路径|
|333 931cb8944|protocol/openconnect/dns_transport.go|M +22/−0|Start,updateConfiguration,Reset,ServerAddresses,SearchDomains…|改 37fffa325 ≈012bf35a2|同路径|
|333 931cb8944|protocol/openvpn/dns_transport.go|M +24/−0|Start,updateResolvers,failResolverUpdate,Raw,ServerAddresses…|改 37fffa325 ≈012bf35a2|同路径|
|333 931cb8944|protocol/tailscale/dns_transport.go|M +29/−0|Start,updateDNSServers,Raw,ServerAddresses,SearchDomains…|改 37fffa325 ≈012bf35a2|FIX-08 同路径|
|333 931cb8944|route/rule/rule_default.go|M +10/−0|NewDefaultRule|改 b62a84483 ≈012bf35a2|JJB-ARCH-03 同路径|
|333 931cb8944|route/rule/rule_dns.go|M +10/−0|NewDefaultDNSRule|改 b62a84483 ≈012bf35a2|JJB-ARCH-03 同路径|
|333 931cb8944|route/rule/rule_item_dns_search_domain.go|A +72/−0|NewDNSSearchDomainItem,Start,Match,String|同 b62a84483 ≈012bf35a2|JJB-ARCH-03 同路径|
|333 931cb8944|route/rule/rule_item_dns_server_address.go|A +78/−0|NewDNSServerAddressItem,Start,Match,String|同 b62a84483 ≈012bf35a2|JJB-ARCH-03 同路径|
|333 931cb8944|service/resolved/transport.go|M +42/−0|Environment,ServerAddresses,SearchDomains|改 fc90d7224 ≈012bf35a2|同路径|
|334 6367331c1|protocol/masque/client.go|M +3/−1|OnDemand|改 65ac37e8f ≈42566a5bf|ARCH-03/FIX-07 同路径|
|334 6367331c1|protocol/openconnect/client.go|M +3/−1|OnDemand|改 65ac37e8f ≈42566a5bf|同路径|
|334 6367331c1|protocol/openvpn/client.go|M +3/−1|OnDemand|改 65ac37e8f ≈42566a5bf|同路径|
|334 6367331c1|protocol/tailscale/endpoint.go|M +9/−3|SetKeepIdleConnections,awaitRunning|改 37fffa325 ≈42566a5bf|FIX-08 同路径|
|334 6367331c1|transport/wireguard/endpoint.go|M +1/−1|SetIdle|离 65ac37e8f ≈42566a5bf|ARCH-01/FIX-01 同路径|
|336 65ac37e8f|protocol/bridge/backend_darwin.go|M +15/−23|WritePackets,batchReadLoop|改 e3a18e5c7 ≈79039a22f|同路径|
|336 65ac37e8f|protocol/masque/client.go|M +5/−1|WriteInboundBuffers,FrontHeadroom,WritePackets|改 69f828966 ≈79039a22f|ARCH-03/FIX-07 同路径|
|336 65ac37e8f|protocol/masque/endpoint.go|M +14/−14|newDeviceOptions|改 f8bb17cbd ≈79039a22f|ARCH-03/FIX-07 同路径|
|336 65ac37e8f|protocol/masque/server.go|M +15/−1|NewServerEndpoint,WriteInboundBuffers,FrontHeadroom,NewOutboundQueue,WritePackets|改 69f828966 ≈79039a22f|ARCH-03/FIX-07 同路径|
|336 65ac37e8f|protocol/openconnect/client.go|M +15/−14|NewEndpoint|改 69f828966 ≈79039a22f|同路径|
|336 65ac37e8f|protocol/openvpn/client.go|M +19/−15|NewClientEndpoint,buildClientDataChannelOptions|改 69f828966 ≈79039a22f|同路径|
|336 65ac37e8f|protocol/openvpn/server.go|M +40/−30|NewServerEndpoint,Start,buildServerOptions,buildStaticKeyServerOptions,WritePackets…|改 69f828966 ≈79039a22f|同路径|
|336 65ac37e8f|transport/device/device.go|M +38/−28|newStack,processInboundBuffers,DetachReturn,ReturnPath,FrontHeadroom|改 69f828966 ≈79039a22f|同路径|
|336 65ac37e8f|transport/device/stack.go|M +15/−5|PortMTU,NewOutboundQueue|改 69f828966 ≈79039a22f|同路径|
|336 65ac37e8f|transport/device/system.go|M +32/−25|newSystemDevice,readLoop,readLoopLinux,blockIPv6Enabled,FrontHeadroom|改 69f828966 ≈79039a22f|同路径|
|336 65ac37e8f|transport/device/system_stack.go|M +5/−0|packetDestination,NewOutboundQueue|改 2119d3ce8 ≈79039a22f|同路径|
|336 65ac37e8f|transport/http/capsule.go|M +31/−0|WriteDatagramCapsule,WriteDatagramCapsules|改 d2467461b ≈79039a22f|FIX-06 同路径|
|336 65ac37e8f|transport/masque/client.go|M +12/−11|connect,WritePacketBuffers,handlePacket,handlePacketTooBig|改 2119d3ce8 ≈79039a22f|ARCH-03/FIX-07 同路径|
|336 65ac37e8f|transport/masque/server.go|M +62/−18|NewTunnelRequest,releaseSession,lookup,route,RouteOutbound…|改 2119d3ce8 ≈79039a22f|ARCH-03/FIX-07 同路径|
|336 65ac37e8f|transport/masque/session.go|M +53/−76|newSession,run,loopDatagram,loopSend,readDatagramCapsule…|改 77a05b927 ≈2bebcb1d1|ARCH-03/FIX-07 同路径|
|336 65ac37e8f|transport/openconnect/configuration.go|M +1/−6||同 77a05b927 ≈79039a22f|同路径|
|336 65ac37e8f|transport/openvpn/configuration.go|M +1/−4||同 77a05b927 ≈79039a22f|同路径|
|336 65ac37e8f|transport/wireguard/device.go|M +1/−1|SetDevice|离 69f828966 ≈79039a22f|ARCH-01/FIX-01 同路径|
|336 65ac37e8f|transport/wireguard/device_peer_router.go|A +122/−0|newPeerRouter,setPeers,route,writeUnrouted,close…|离 e3a18e5c7 ≈79039a22f|ARCH-01/FIX-01 同路径|
|336 65ac37e8f|transport/wireguard/device_stack.go|M +15/−10|newStackDevice,Inet6Address,SetDevice,File,Write…|离 69f828966 ≈79039a22f|ARCH-01/FIX-01 同路径|
|336 65ac37e8f|transport/wireguard/device_system.go|M +1/−1|Inet6Address,SetDevice|离 69f828966 ≈79039a22f|ARCH-01/FIX-01 同路径|
|336 65ac37e8f|transport/wireguard/device_system_stack.go|M +13/−35|newSystemStackDevice,SetDevice,Write,isLocalDestination,inputPackets|离 4913f787f ≈79039a22f|ARCH-01/FIX-01 同路径|
|336 65ac37e8f|transport/wireguard/endpoint.go|M +16/−13|NewEndpoint,Start|离 d0c4b1716 ≈79039a22f|ARCH-01/FIX-01 同路径|
|337 8e6079212|common/srs/binary.go|M +9/−2|writeRule,writeDefaultRule,writeLogicalRule|改 8a1da2acd ≈367438220|同路径|
|337 8e6079212|protocol/tailscale/tailcat_derp.go|M +12/−2|resolve|改 bddbd4c94 ≈367438220|FIX-08 同路径|
|337 8e6079212|transport/http/server_h2.go|M +2/−2|serveForward|改 d2467461b ≈367438220|FIX-06 同路径|
|339 69f828966|common/kernelports/pool.go|A +47/−0|ranges,PortSelectorRanges,ExpandSelectorRanges,Contains,ReleaseSelector|同 eac78b8f9 ≈dbc7a42e7|同路径|
|339 69f828966|common/kernelports/pool_darwin.go|A +17/−0|ephemeralRange|同 eac78b8f9 ≈dbc7a42e7|同路径|
|339 69f828966|common/kernelports/pool_linux.go|A +29/−0|ephemeralRange|同 eac78b8f9 ≈dbc7a42e7|同路径|
|339 69f828966|common/kernelports/pool_unix.go|A +87/−0|New,Acquire,ReserveSelector,Close|同 eac78b8f9 ≈dbc7a42e7|同路径|
|339 69f828966|common/kernelports/pool_unix_other.go|A +7/−0|ephemeralRange|同 eac78b8f9 ≈dbc7a42e7|同路径|
|339 69f828966|common/kernelports/pool_windows.go|A +121/−0|New,Acquire,ReserveSelector,Close|同 eac78b8f9 ≈dbc7a42e7|同路径|
|339 69f828966|protocol/bridge/backend_windows.go|M +99/−31|start,egressLabel,acquireReservations,selectorRanges,PortSelectorRanges…|同 eac78b8f9 ≈dbc7a42e7|同路径|
|339 69f828966|protocol/bridge/outbound.go|M +2/−5|PortMTU,PortSelectorRange,UpstreamPort|同 eac78b8f9 ≈dbc7a42e7|同路径|
|339 69f828966|protocol/bridge/reservation_windows.go|D +0/−73|acquirePortReservation,Close|离 eac78b8f9 ≈dbc7a42e7|未定位|
|339 69f828966|protocol/masque/client.go|M +4/−0|PortMTU,UpstreamPort|改 2119d3ce8 ≈dbc7a42e7|ARCH-03/FIX-07 同路径|
|339 69f828966|protocol/masque/server.go|M +4/−0|PortMTU,UpstreamPort|改 2119d3ce8 ≈dbc7a42e7|ARCH-03/FIX-07 同路径|
|339 69f828966|protocol/openconnect/client.go|M +4/−0|PortMTU,UpstreamPort|改 f8bb17cbd ≈dbc7a42e7|同路径|
|339 69f828966|protocol/openvpn/client.go|M +4/−0|PortMTU,UpstreamPort|改 f8bb17cbd ≈dbc7a42e7|同路径|
|339 69f828966|protocol/openvpn/server.go|M +4/−0|PortMTU,UpstreamPort|改 f8bb17cbd ≈dbc7a42e7|同路径|
|339 69f828966|protocol/tailscale/port.go|M +7/−0|PortMTU,UpstreamPort|改 f8bb17cbd ≈dbc7a42e7|FIX-08 同路径|
|339 69f828966|protocol/wireguard/endpoint.go|M +4/−0|PortMTU,UpstreamPort|改 f8bb17cbd ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|339 69f828966|route/route.go|M +1/−1|preMatchFlow|改 f8bb17cbd ≈dbc7a42e7|JJB-ARCH-03 同路径|
|339 69f828966|transport/device/device.go|M +1/−0|UpstreamPort|改 2119d3ce8 ≈dbc7a42e7|同路径|
|339 69f828966|transport/device/stack.go|M +4/−0|PortMTU,UpstreamPort|改 2119d3ce8 ≈dbc7a42e7|同路径|
|339 69f828966|transport/device/system.go|M +29/−5|Start,PortMTU,UpstreamPort|改 77a05b927 ≈dbc7a42e7|同路径|
|339 69f828966|transport/wireguard/device.go|M +1/−0|UpstreamPort|离 d319942c0 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|339 69f828966|transport/wireguard/device_stack.go|M +4/−0|Inet6Address,UpstreamPort|离 3ad1df747 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|339 69f828966|transport/wireguard/device_system.go|M +22/−0|SetDevice,UpstreamPort,Start,Close|离 d319942c0 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|339 69f828966|transport/wireguard/port.go|M +4/−0|PortMTU,UpstreamPort|离 015d2ad08 ≈dbc7a42e7|ARCH-01/FIX-01 同路径|
|340 fc90d7224|dns/transport/dhcp/dhcp_shared.go|M +5/−19|newNameExchanger,nameList,avoidDNS|同 ac42c28a4 ≈4dac486d5|FIX-04 同路径|
|340 fc90d7224|dns/transport/exchange_strategy.go|M +7/−0|restoreOriginalQuestion,ValidateQuestionName|改 ac42c28a4 ≈4dac486d5|FIX-04 同路径|
|340 fc90d7224|dns/transport/local/local.go|M +1/−1|ExchangeAsync|改 66502b620 ≈4dac486d5|FIX-04 同路径|
|340 fc90d7224|dns/transport/local/local_shared.go|M +11/−24|serverSetFor,exchangeAsync,newNameExchanger|同 ac42c28a4 ≈4dac486d5|FIX-04 同路径|
|340 fc90d7224|dns/transport/local/systemconfig/config.go|M +2/−46|Equal,ServerOffset,NameList,avoidDNS|改 66502b620 ≈4dac486d5|FIX-04 同路径|
|340 fc90d7224|dns/transport/local/systemconfig/source_darwin.go|M +0/−1|defaultInterfaceIndex|离 66502b620 ≈fd7fe60f4|FIX-04 同路径|
|340 fc90d7224|dns/transport/local/systemconfig/source_resolv.go|M +0/−6|Close,readResolvConfig|改 66502b620 ≈4dac486d5|FIX-04 同路径|
|340 fc90d7224|dns/transport/local/systemconfig/source_windows.go|M +0/−1|Close|改 66502b620 ≈4dac486d5|FIX-04 同路径|
|340 fc90d7224|option/resolved.go|M +0/−1||改 ac42c28a4 ≈4dac486d5|同路径|
|340 fc90d7224|service/resolved/service.go|M +0/−53|onNetworkUpdate,nameList,avoidDNS|改 3d071e6e4 ≈4dac486d5|同路径|
|340 fc90d7224|service/resolved/transport.go|M +9/−32|NewTransport,ExchangeAsync,newNameExchanger|同 b62a84483 ≈4dac486d5|同路径|
|341 2119d3ce8|protocol/masque/client.go|M +10/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 f8bb17cbd ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|341 2119d3ce8|protocol/masque/server.go|M +6/−0|WriteInboundBuffers,WaitWriteInboundBuffers|改 f8bb17cbd ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|341 2119d3ce8|transport/device/device.go|M +1/−0|WaitWriteInboundBuffers|改 77a05b927 ≈a33e0f51c|同路径|
|341 2119d3ce8|transport/device/stack.go|M +8/−0|WriteInboundBuffers,WaitWriteInboundBuffers,writeBuffers,waitWriteBuffers|改 36f5a2794 ≈a33e0f51c|同路径|
|341 2119d3ce8|transport/device/system_stack.go|M +12/−4|UpdateConfiguration,writeBuffers,WaitWriteInboundBuffers|改 77a05b927 ≈a33e0f51c|同路径|
|341 2119d3ce8|transport/masque/client.go|M +2/−1|handlePacket|改 77a05b927 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|341 2119d3ce8|transport/masque/server.go|M +2/−1|handlePacket|改 77a05b927 ≈a33e0f51c|ARCH-03/FIX-07 同路径|
|342 57dbe9c51|experimental/libbox/redirect_linux.go|M +11/−3|NewAutoRedirectService,UpdateRouteAddressSet|改 4ad555d72 ≈e0699dd83|MEM-07 同路径|
|346 58ddcd62b|common/dialer/default_parallel_network.go|M +17/−75|DialParallelNetwork,DialContext|离 70e4310bf ≈603c46d88|同路径|
|349 f8bb17cbd|adapter/host.go|A +92/−0|JudgeHostFlow,flowNetworkName,NewFlowLogger,AttachFlow,CountForward…|改 9b479c68d ≈3c5858f69|同路径|
|349 f8bb17cbd|adapter/network.go|M +2/−0|RegisterHostPort,HostPort|改 839fefed2 ≈3c5858f69|同路径|
|349 f8bb17cbd|adapter/router.go|M +2/−10|flowNetworkName|改 bddbd4c94 ≈3c5858f69|同路径|
|349 f8bb17cbd|protocol/masque/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 dcb897b1e ≈3c5858f69|ARCH-03/FIX-07 同路径|
|349 f8bb17cbd|protocol/masque/endpoint.go|M +9/−4|RegisterEndpoint,newDNSPacket,judgeFlow|改 77a05b927 ≈3c5858f69|ARCH-03/FIX-07 同路径|
|349 f8bb17cbd|protocol/masque/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 77a05b927 ≈3c5858f69|ARCH-03/FIX-07 同路径|
|349 f8bb17cbd|protocol/openconnect/client.go|M +3/−1|NewEndpoint,DetachReturn|改 4913f787f ≈3c5858f69|同路径|
|349 f8bb17cbd|protocol/openconnect/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenConnectFlow,judgeFlow|同 bddbd4c94 ≈3c5858f69|同路径|
|349 f8bb17cbd|protocol/openvpn/client.go|M +3/−1|NewClientEndpoint,DetachReturn|改 4913f787f ≈55b0591c3|同路径|
|349 f8bb17cbd|protocol/openvpn/endpoint.go|M +10/−5|RegisterEndpoint,loopbackAddressFor,judgeOpenVPNFlow,judgeFlow|改 bddbd4c94 ≈55b0591c3|同路径|
|349 f8bb17cbd|protocol/openvpn/server.go|M +3/−1|NewServerEndpoint,DetachReturn|改 4913f787f ≈55b0591c3|同路径|
|349 f8bb17cbd|protocol/tailscale/port.go|M +4/−1|JudgeFlow|改 512c8cf9b ≈3c5858f69|FIX-08 同路径|
|349 f8bb17cbd|protocol/tun/inbound.go|M +3/−0|Start|改 4ad555d72 ≈3c5858f69|ARCH-02 同路径|
|349 f8bb17cbd|protocol/wireguard/endpoint.go|M +8/−1|NewEndpoint,JudgeFlow|改 4a85f780a ≈3c5858f69|ARCH-01/FIX-01 同路径|
|349 f8bb17cbd|route/flow_tracker.go|M +0/−58|newFlowLogger,AttachFlow,CountForward,CountReverse,FlowEstablished…|改 37fffa325 ≈3c5858f69|JJB-ARCH-03 同路径|
|349 f8bb17cbd|route/network.go|M +12/−0|AutoRedirectOutputMark,RegisterHostPort,HostPort|改 19b3bd497 ≈3c5858f69|JJB-ARCH-03 同路径|
|349 f8bb17cbd|route/route.go|M +1/−1|preMatchFlow|改 153a88bf2 ≈3c5858f69|JJB-ARCH-03 同路径|
|350 36f5a2794|transport/device/stack.go|M +36/−20|UpdateConfiguration,waitWriteBuffers,DialContext,ListenPacket,bindAddress…|改 77a05b927 ≈8021ee671|同路径|
|351 582e23fc3|protocol/tun/redirect_platform_linux.go|M +1/−1|Close|改 8a1da2acd ≈afdcc3c70|ARCH-02 同路径|
|353 153a88bf2|adapter/inbound.go|M +1/−0||改 dcb897b1e ≈2d568e091|同路径|
|353 153a88bf2|option/rule.go|M +2/−2|unmarshalDefaultRuleContext,unmarshalLogicalRuleContext|改 dcb897b1e ≈b7cc4b827|同路径|
|353 153a88bf2|option/rule_action.go|M +5/−1|UnmarshalJSON|改 dcb897b1e ≈2d568e091|同路径|
|353 153a88bf2|route/conn.go|M +25/−0|NewConnection|改 dcb897b1e ≈2d568e091|MEM-05 同路径|
|353 153a88bf2|route/route.go|M +12/−0|PreMatch|改 dcb897b1e ≈2d568e091|JJB-ARCH-03 同路径|
|353 153a88bf2|route/rule/rule_action.go|M +8/−0|newRuleActionRouteOptions,NewRuleAction,Descriptions|改 dcb897b1e ≈2d568e091|JJB-ARCH-03 同路径|
|354 4ad555d72|experimental/libbox/redirect_linux.go|M +3/−0|NewConnectionEx,NewDNSPacket|改 dcb897b1e ≈a359c6f2b|MEM-07 同路径|
|354 4ad555d72|protocol/tun/inbound.go|M +4/−0|JudgeFlow,NewDNSPacket|改 dcb897b1e ≈dcb897b1e|ARCH-02 同路径|
|356 dcb897b1e|adapter/inbound.go|M +1/−0||改 faf57cca4 ≈2d568e091|同路径|
|356 dcb897b1e|experimental/libbox/redirect_linux.go|M +3/−0|NewConnectionEx,NewDNSPacket|改 8a1da2acd ≈a359c6f2b|MEM-07 同路径|
|356 dcb897b1e|option/rule.go|M +2/−2|unmarshalDefaultRuleContext,unmarshalLogicalRuleContext|改 0792e2135 ≈b7cc4b827|同路径|
|356 dcb897b1e|option/rule_action.go|M +5/−1|UnmarshalJSON|改 70e4310bf ≈2d568e091|同路径|
|356 dcb897b1e|protocol/http/outbound.go|M +1/−2|NewOutbound|改 5c647424f|FIX-06 同路径|
|356 dcb897b1e|protocol/masque/client.go|M +1/−1|NewClientEndpoint|改 77a05b927|ARCH-03/FIX-07 同路径|
|356 dcb897b1e|protocol/tun/inbound.go|M +4/−0|JudgeFlow,NewDNSPacket|改 7dc9c39a2 ≈4ad555d72|ARCH-02 同路径|
|356 dcb897b1e|route/conn.go|M +25/−0|NewConnection|改 6048daeee ≈2d568e091|MEM-05 同路径|
|356 dcb897b1e|route/route.go|M +12/−0|PreMatch|改 faf57cca4 ≈2d568e091|JJB-ARCH-03 同路径|
|356 dcb897b1e|route/rule/rule_action.go|M +8/−0|newRuleActionRouteOptions,NewRuleAction,Descriptions|改 2d568e091 ≈2d568e091|JJB-ARCH-03 同路径|
|356 dcb897b1e|transport/http/client.go|M +14/−7|NewClientWithTLS|改 d2467461b|FIX-06 同路径|
|359 825aafc2e|lxd/apply.go|M +14/−3|announceFatal,resourceReferenced,referencesResource|改 84410400f ≈84410400f|未定位|
|362 84410400f|lxd/apply.go|M +14/−3|announceFatal,resourceReferenced,referencesResource|改 2d45eef05 ≈825aafc2e|未定位|
|367 cb9611662|option/lx.go|M +193/−43|DescribeSchema,UnmarshalJSON,MarshalJSON,lxWGDefaults,ResolveLX…|改 4a85f780a|未定位|
|367 cb9611662|protocol/wireguard/build_budget_lx.go|M +2/−2|reachability|改 30da904dd ≈30da904dd|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|367 cb9611662|protocol/wireguard/endpoint_lazy_lx.go|M +2/−2||改 30da904dd ≈30da904dd|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|367 cb9611662|route/idle_suspend_stub_lx.go|M +4/−3|startIdleSuspend|改 4a85f780a|JJB-ARCH-03 route/route.go|
|367 cb9611662|route/reachability_common_lx.go|M +2/−2|none,WGOrZero|改 30da904dd ≈30da904dd|ARCH-05 route/reference.go|
|367 cb9611662|route/reachability_lx.go|M +4/−4|computeReachability,startIdleSuspend|改 30da904dd|ARCH-05 route/reference.go|
|367 cb9611662|route/router.go|M +3/−3|NewRouter|改 4a85f780a|JJB-ARCH-03 同路径|
|368 d0c4b1716|transport/wireguard/endpoint.go|M +6/−0|Start|离 4a85f780a|ARCH-01/FIX-01 同路径|
|368 d0c4b1716|transport/wireguard/tuning_lx.go|A +51/−0|lxTuning,tuneStandardBind,connectStandardBind,tuneDevice|离 30da904dd ≈30da904dd|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|371 4a85f780a|adapter/idle_suspend_lx.go|M +2/−2|suspends,teardown|改 30da904dd ≈30da904dd|未定位|
|371 4a85f780a|option/lx.go|M +1/−1|DescribeSchema|改 30da904dd|未定位|
|371 4a85f780a|protocol/wireguard/endpoint.go|M +6/−6|Start,SuspendIfIdle|改 30da904dd ≈30da904dd|ARCH-01/FIX-01 同路径|
|371 4a85f780a|route/idle_suspend_stub_lx.go|M +7/−5|bufsArrs,gate|改 30da904dd|JJB-ARCH-03 route/route.go|
|371 4a85f780a|route/router.go|M +1/−1|Start|改 30da904dd|JJB-ARCH-03 同路径|
|371 4a85f780a|transport/wireguard/endpoint.go|M +1/−1|NewEndpoint|离 30da904dd|ARCH-01/FIX-01 同路径|
|375 30da904dd|adapter/idle_suspend_lx.go|M +2/−2|suspends,teardown|改 77a6cc696 ≈4a85f780a|未定位|
|375 30da904dd|option/lx.go|M +194/−44|DescribeSchema,UnmarshalJSON,MarshalJSON,lxWGDefaults,ResolveLX…|改 da9d94a3b|未定位|
|375 30da904dd|protocol/wireguard/build_budget_lx.go|M +2/−2|reachability|改 f350f3a0f ≈cb9611662|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|375 30da904dd|protocol/wireguard/endpoint.go|M +6/−6|Start,SuspendIfIdle|改 4913f787f ≈4a85f780a|ARCH-01/FIX-01 同路径|
|375 30da904dd|protocol/wireguard/endpoint_lazy_lx.go|M +2/−2||改 b21ad4407 ≈cb9611662|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|375 30da904dd|route/idle_suspend_stub_lx.go|M +9/−6|startIdleSuspend|改 ebf0cad3f|JJB-ARCH-03 route/route.go|
|375 30da904dd|route/reachability_common_lx.go|M +2/−2|none,WGOrZero|同  ≈cb9611662|ARCH-05 route/reference.go|
|375 30da904dd|route/reachability_lx.go|M +4/−4|reachableOutbounds,startIdleSuspend|改 19b3bd497|ARCH-05 route/reference.go|
|375 30da904dd|route/router.go|M +3/−3|NewRouter,Start|改 c95deb2ee|JJB-ARCH-03 同路径|
|375 30da904dd|transport/wireguard/endpoint.go|M +7/−1|Initialize,Start|离 c27c61b77|ARCH-01/FIX-01 同路径|
|375 30da904dd|transport/wireguard/tuning_lx.go|A +51/−0|lxTuning,tuneStandardBind,connectStandardBind,tuneDevice|离 8ba7a22ee ≈d0c4b1716|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|380 c27c61b77|transport/wireguard/endpoint.go|M +4/−0|device|离 015d2ad08|ARCH-01/FIX-01 同路径|
|380 c27c61b77|transport/wireguard/endpoint_close_lx.go|M +10/−4|moment,Lock,Unlock,Close|离 6c1b8b3bc ≈6c1b8b3bc|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|380 c27c61b77|transport/wireguard/endpoint_quiesce_lx.go|M +2/−2|QuiesceForShutdown|离 eff271839|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|380 c27c61b77|transport/wireguard/endpoint_snapshot_lx.go|A +125/−0|dialTunDevice,listenTunDevice,loadAllowedIPs,loadReturnDevice,loadPortAddresses…|离 6c1b8b3bc|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|380 c27c61b77|transport/wireguard/peer_session_lx.go|M +1/−1|markSessionUp|离 b7cc4b827|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|380 c27c61b77|transport/wireguard/peer_status_lx.go|M +3/−2|PeerStatuses|离 b7cc4b827|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|381 015d2ad08|transport/wireguard/endpoint.go|M +25/−39|Teardown,Rebuild,Start,DialContext,ListenPacket…|离 fe7d9661e|ARCH-01/FIX-01 同路径|
|381 015d2ad08|transport/wireguard/port.go|M +7/−5|PortAddresses,PortMTU,WritePackets,AttachReturn|离 6c1b8b3bc|ARCH-01/FIX-01 同路径|
|382 e4aa93a30|transport/wireguard/device_stack_close_lx.go|A +42/−0|dialTCPLx|离 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|383 3ad1df747|transport/wireguard/device_stack.go|M +1/−1|DialContext|离 d319942c0|ARCH-01/FIX-01 同路径|
|387 a3ffdaa16|cmd/sing-box/cmd_lxd_lx.go|M +45/−8|init|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|387 a3ffdaa16|lxd/update.go|M +102/−42|runUpdate,checkNewBinary,waitHealthy,isNoRoom,loopbackAdminAddress…|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|387 a3ffdaa16|lxd/update_lowspace.go|A +380/−0|serviceStopStart,stageRoot,stageRoom,runLowSpaceUpdate,finishLowSpaceUpdate…|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|387 a3ffdaa16|lxd/update_unix.go|M +33/−0|runCombined,memAvailable,parseMemAvailable,replaceProcess|同 6c1b8b3bc ≈6c1b8b3bc|未定位|
|387 a3ffdaa16|lxd/update_windows.go|M +8/−0|runCombined,memAvailable,replaceProcess|同 6c1b8b3bc ≈6c1b8b3bc|未定位|
|390 49a01c50f|protocol/http/handshake_lx.go|A +73/−0|DialContext,Close,Upstream,finishHTTPHandshakeLx|离 8a1ec3b96|FIX-06 transport/http/forward.go|
|391 5c647424f|protocol/http/outbound.go|M +6/−2|NewOutbound,DialContext|改 8a1ec3b96|FIX-06 同路径|
|393 8a1ec3b96|protocol/http/handshake_lx.go|M +41/−39|DialContext,Close,Upstream,finishHTTPHandshakeLx,dialHTTPWithHandshakeTimeoutLx|离 2466d6cc8|FIX-06 transport/http/forward.go|
|393 8a1ec3b96|protocol/http/outbound.go|M +5/−5|NewOutbound,DialContext|改 2466d6cc8|FIX-06 同路径|
|396 2466d6cc8|protocol/http/handshake_lx.go|M +1/−1|exchange|离 31466a232|FIX-06 transport/http/forward.go|
|396 2466d6cc8|protocol/http/outbound.go|M +4/−4|NewOutbound,DialContext|改 8571e2670|FIX-06 同路径|
|397 31466a232|protocol/http/handshake_lx.go|M +5/−1|DialContext|离 02801ae1c|FIX-06 transport/http/forward.go|
|398 8571e2670|protocol/http/outbound.go|M +4/−3|NewOutbound|改 02801ae1c|FIX-06 同路径|
|405 02801ae1c|protocol/http/handshake_lx.go|A +79/−0|DialContext,dialHTTPWithHandshakeTimeoutLx|离 b8f59854c|FIX-06 transport/http/forward.go|
|405 02801ae1c|protocol/http/outbound.go|M +6/−1|NewOutbound,DialContext|改 e8f697246|FIX-06 同路径|
|407 8ba7a22ee|transport/wireguard/tuning_lx.go|M +7/−1|tuneStandardBind|离 6c1b8b3bc ≈6c1b8b3bc|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|408 ff50cf20d|common/lxdatagram/batch.go|A +41/−0|BatchReads|同 6c1b8b3bc ≈6c1b8b3bc|未定位|
|408 ff50cf20d|common/lxdatagram/batch_linux.go|A +60/−0|batchReads,Read,Upstream|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|408 ff50cf20d|common/lxdatagram/batch_other.go|A +9/−0|batchReads|同 6c1b8b3bc ≈6c1b8b3bc|未定位|
|408 ff50cf20d|protocol/masque/outbound.go|M +26/−1|connectH3Once,pumpToTunnel,pumpFromTunnel|离 2986ea388|ARCH-03/FIX-07 transport/masque/client.go|
|408 ff50cf20d|transport/masque/connectip/connectip.go|M +43/−15|writeToStream,ReadQueuedPacket,readPacket,handleIncomingProxiedPacket,WritePacket…|离 2986ea388|ARCH-03/FIX-07 transport/masque/client.go|
|408 ff50cf20d|transport/wireguard/device_stack_coalesce_lx.go|A +71/−0|NewCoalescingWriter,Write|离 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|408 ff50cf20d|transport/wireguard/device_stack_coalesce_stub_lx.go|A +13/−0|NewCoalescingWriter,Write|离 6c1b8b3bc|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|414 86cf40bc3|adapter/actual_outbound_lx.go|A +101/−0|Pick,Load,Picked,RecordPickLx,WithoutActualOutboundLx|同 6c1b8b3bc ≈6c1b8b3bc|未定位|
|414 86cf40bc3|common/dialer/conntest_lx.go|M +2/−1|resolverNameLx|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|414 86cf40bc3|common/trafficcontrol/tracker_lx.go|M +99/−9|SetOutboundManagerLx,displayChainPicksLx,displayChainLx,detourChainPicksLx,detourChainLx…|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|414 86cf40bc3|common/urltest/history_lx.go|A +22/−0|DeleteURLTestHistoryNotAfterLx|改 62012bc0e|未定位|
|414 86cf40bc3|daemon/started_service_actual_lx.go|A +38/−0|refreshActualLx,sentActualLx|改 1e65d0bfa|MEM-07 daemon/started_service.go|
|414 86cf40bc3|protocol/group/conntest_lx.go|M +22/−2|traceGroup,balancedPicked,balancedRetrying,balancedRetried|改 9c82ca59e|JJB-ARCH-03 protocol/group/selector.go|
|414 86cf40bc3|protocol/group/urltest_balance_lx.go|M +57/−0|poolTags,slotsSnapshot,nextLiveSlot,replaceSlot|改 a0ab31414|JJB-ARCH-03 protocol/group/selector.go|
|414 86cf40bc3|protocol/group/urltest_penalty_lx.go|M +7/−3|round_robin,check|改 c8d291e28|JJB-ARCH-03 protocol/group/selector.go|
|414 86cf40bc3|protocol/group/urltest_rr_heal_lx.go|A +708/−0|beginCheck,endCheck,freeze,abortCheck,frozen…|改 a0ab31414|JJB-ARCH-03 protocol/group/selector.go|
|414 86cf40bc3|route/group_resolve_lx.go|M +10/−0|resolveOutboundLx,actualOutboundLx|改 6c1b8b3bc ≈6c1b8b3bc|JJB-ARCH-03 route/route.go|
|415 faf57cca4|adapter/inbound.go|M +3/−0||改 6c1b8b3bc ≈6c1b8b3bc|同路径|
|415 faf57cca4|common/trafficcontrol/tracker.go|M +5/−3|newTrackerMetadata|同 6c1b8b3bc ≈6c1b8b3bc|同路径|
|415 faf57cca4|daemon/started_service.go|M +11/−0|buildInitialConnectionState,applyConnectionEvent,buildTrafficUpdates|改 6c1b8b3bc ≈6c1b8b3bc|MEM-07 同路径|
|415 faf57cca4|protocol/group/urltest.go|M +13/−4|Start,PerformUpdateCheck,InterfaceUpdated,DialContext,ListenPacket|改 c82372e4d|JJB-ARCH-03 同路径|
|415 faf57cca4|route/route.go|M +2/−0|routeConnection,routePacketConnection|改 59069b337|JJB-ARCH-03 同路径|
|416 a0ab31414|protocol/group/urltest_balance_lx.go|M +41/−14|newBalancer,pickKeyed,pick,liveSlot,replaceSlot…|改 d93e70439|JJB-ARCH-03 protocol/group/selector.go|
|416 a0ab31414|protocol/group/urltest_rr_firstbyte_lx.go|A +276/−0|rrClock,rrWatchConn,rrWatch,rrDirectLeaf,newRRFirstByteConn…|改 0bc512d07|JJB-ARCH-03 protocol/group/selector.go|
|416 a0ab31414|protocol/group/urltest_rr_heal_lx.go|M +186/−21|rrInterrupting,endCheck,rrNetworkChanged,rrNetworkRun,rrWatchWake…|改 0bc512d07|JJB-ARCH-03 protocol/group/selector.go|
|416 a0ab31414|protocol/group/urltest_rr_shift_lx.go|A +875/−0|label,fnvString,fnvBytes,fnvAddr,stickyHashOf…|改 0bc512d07|JJB-ARCH-03 protocol/group/selector.go|
|417 c82372e4d|protocol/group/urltest.go|M +11/−6|CheckOutbounds,selectBalanced,DialContext,ListenPacket,performSelectionUpdate…|改 de50e24d4|JJB-ARCH-03 同路径|
|418 0bc512d07|protocol/group/urltest_rr_firstbyte_lx.go|M +47/−10|rrWatchConn,rrNewWatch,rrWatch,observe|改 d93e70439|JJB-ARCH-03 protocol/group/selector.go|
|418 0bc512d07|protocol/group/urltest_rr_heal_lx.go|M +119/−37|beginCheck,beginHangCheck,endHangCheck,rrWatchWake,rrHealRetry…|改 d93e70439|JJB-ARCH-03 protocol/group/selector.go|
|418 0bc512d07|protocol/group/urltest_rr_shift_lx.go|M +46/−6|rrCountConn,rrMarkByte,rrByteSince,rrSlotsChanged,rrResetMarks…|改 d93e70439|JJB-ARCH-03 protocol/group/selector.go|
|418 0bc512d07|protocol/group/urltest_rr_udp_lx.go|A +233/−0|rrHealListen,rrWatchPacket,rrWatchPacketFor,newRRFirstPacketConn,set…|改 d93e70439|JJB-ARCH-03 protocol/group/selector.go|
|419 de50e24d4|protocol/group/urltest.go|M +7/−3|ListenPacket|改 6048daeee|JJB-ARCH-03 同路径|
|420 d93e70439|common/urltest/measure_lx.go|A +25/−0|WithMeasureLx,IsMeasureLx|同 6c1b8b3bc ≈6c1b8b3bc|未定位|
|420 d93e70439|protocol/group/urltest_balance_lx.go|M +29/−3|pickKeyed,replaceSlot|改 f96d3b795|JJB-ARCH-03 protocol/group/selector.go|
|420 d93e70439|protocol/group/urltest_rr_firstbyte_lx.go|M +143/−33|rrWatchConn,rrWatch,rrNewWatch,rrDirectLeaf,set…|改 f96d3b795|JJB-ARCH-03 protocol/group/selector.go|
|420 d93e70439|protocol/group/urltest_rr_heal_lx.go|M +144/−144|beginHangCheck,hangReady,rrWatchWake,rrHealDial,rrHealRetry…|改 f96d3b795|JJB-ARCH-03 protocol/group/selector.go|
|420 d93e70439|protocol/group/urltest_rr_shift_lx.go|M +79/−139|label,rrKeyOf,rrShiftOn,rrQuarantineReplace,expectedShift…|改 f96d3b795|JJB-ARCH-03 protocol/group/selector.go|
|420 d93e70439|protocol/group/urltest_rr_track_lx.go|A +547/−0|rrUnwatched,rrTime,push,remove,newestBefore…|改 f96d3b795|JJB-ARCH-03 protocol/group/selector.go|
|420 d93e70439|protocol/group/urltest_rr_udp_lx.go|M +53/−14|rrHealListen,rrWatchPacket,rrWatchPacketFor,received,untrack…|改 f96d3b795|JJB-ARCH-03 protocol/group/selector.go|
|420 d93e70439|route/conn_halfclose_lx.go|A +64/−0|lxClientFinished,lxNextWriter|同 6c1b8b3bc ≈6c1b8b3bc|MEM-05 route/conn_halfclose.go|
|421 6048daeee|common/urltest/urltest.go|M +1/−0|urlTest|改 37fffa325|同路径|
|421 6048daeee|protocol/group/urltest.go|M +4/−4|Start,DialContext,ListenPacket|改 3a9644edd|JJB-ARCH-03 同路径|
|421 6048daeee|route/conn.go|M +1/−0|connectionCopy|改 70e4310bf|MEM-05 同路径|
|422 c8d291e28|protocol/group/urltest_penalty_lx.go|M +51/−9|isPathDeadDialError,penaltySiteOnOpen,pathDead,moveSelection,penaltyFailoverDial|改 fe6c2c9e7|JJB-ARCH-03 protocol/group/selector.go|
|422 c8d291e28|protocol/group/urltest_tick_lx.go|M +8/−5|testNodesTick|改 b8f59854c|JJB-ARCH-03 protocol/group/selector.go|
|424 8ec170786|common/lxhandshake/handshake.go|A +182/−0|Error,Timeout,Temporary,Unwrap,Err…|改 075250943|未定位|
|424 8ec170786|protocol/shadowtls/handshake_lx.go|A +29/−0|boundTLSHandshakeLx|离 790e53bb4|未定位|
|425 48a4a12c9|protocol/shadowtls/outbound.go|M +1/−0|NewOutbound|改 0cdfc45e2|同路径|
|425 48a4a12c9|protocol/socks/outbound.go|M +10/−0|NewOutbound,DialContext,ListenPacket|改 e487494cd|同路径|
|425 48a4a12c9|transport/v2rayhttpupgrade/client.go|M +5/−0|DialContext|改 031c13475|同路径|
|426 4f152445a|cmd/sing-box/cmd_api_group_pool_lx.go|A +76/−0|init,runAPIGroupPool,formatPoolFrozen|改 90c0ddd5f|未定位|
|426 4f152445a|daemon/started_service.pb.go|M +86/−11|GetGroupTag,GetDelay,GetQuarantined,GetConnections,GetConfirmedFailures…|改 90c0ddd5f|MEM-07 同路径|
|426 4f152445a|daemon/started_service_command_lx.go|M +19/−3|GetPool|改 6c1b8b3bc ≈6c1b8b3bc|MEM-07 daemon/started_service.go|
|426 4f152445a|experimental/libbox/command_client_command_lx.go|M +53/−10|Slots,GetPoolState|改 6c1b8b3bc ≈6c1b8b3bc|MEM-07 experimental/libbox/command_server.go|
|426 4f152445a|protocol/group/urltest_rr_status_lx.go|A +76/−0|PoolHeal,rrHealState,rrSlotStates|改 630d081a6|JJB-ARCH-03 protocol/group/selector.go|
|427 3a9644edd|protocol/group/urltest.go|M +5/−0|Pool|改 1e65d0bfa|JJB-ARCH-03 同路径|
|428 1e65d0bfa|daemon/started_service_actual_lx.go|M +19/−7|refreshActualLx|改 6c1b8b3bc|MEM-07 daemon/started_service.go|
|428 1e65d0bfa|protocol/group/urltest.go|M +1/−1||改 e487494cd|JJB-ARCH-03 同路径|
|430 f96d3b795|protocol/group/urltest_balance_lx.go|M +41/−14|pickKeyed,usable,liveSlot|改 fe6c2c9e7|JJB-ARCH-03 protocol/group/selector.go|
|430 f96d3b795|protocol/group/urltest_rr_firstbyte_lx.go|M +65/−35|rrWatch,rrNewWatch,Read,readBuffer,writeBuffer…|改 075250943|JJB-ARCH-03 protocol/group/selector.go|
|430 f96d3b795|protocol/group/urltest_rr_heal_lx.go|M +52/−10|rrHealRetry,rrHealCheck,rrHang,rrSiteOnOpen|改 fe6c2c9e7|JJB-ARCH-03 protocol/group/selector.go|
|430 f96d3b795|protocol/group/urltest_rr_shift_lx.go|M +36/−52|creditable,firstLiveFrom,rrCountConn,rrMarkByte,rrCountFail…|改 fe6c2c9e7|JJB-ARCH-03 protocol/group/selector.go|
|430 f96d3b795|protocol/group/urltest_rr_track_lx.go|M +166/−16|markProved,suspect,newestHung,kill,release…|改 fe6c2c9e7|JJB-ARCH-03 protocol/group/selector.go|
|430 f96d3b795|protocol/group/urltest_rr_udp_lx.go|M +10/−7|rrWatchPacket,Close|改 fe6c2c9e7|JJB-ARCH-03 protocol/group/selector.go|
|432 fe6c2c9e7|protocol/group/urltest_balance_lx.go|M +2/−1|newBalancer|改 075250943|JJB-ARCH-03 protocol/group/selector.go|
|432 fe6c2c9e7|protocol/group/urltest_penalty_lx.go|M +5/−4|check|改 075250943|JJB-ARCH-03 protocol/group/selector.go|
|432 fe6c2c9e7|protocol/group/urltest_rr_heal_lx.go|M +32/−18|rrHealRetry|改 075250943|JJB-ARCH-03 protocol/group/selector.go|
|432 fe6c2c9e7|protocol/group/urltest_rr_shift_lx.go|M +3/−3|failure|改 075250943|JJB-ARCH-03 protocol/group/selector.go|
|432 fe6c2c9e7|protocol/group/urltest_rr_track_lx.go|M +15/−15|failures,connection,node,started,due…|改 075250943|JJB-ARCH-03 protocol/group/selector.go|
|432 fe6c2c9e7|protocol/group/urltest_rr_udp_lx.go|M +6/−6|that,TCP|改 075250943|JJB-ARCH-03 protocol/group/selector.go|
|434 075250943|adapter/dials_destination_lx.go|A +16/−0|own,suspicion,endpoints,DialsDestinationLx|改 b8f59854c|未定位|
|434 075250943|common/lxhandshake/handshake.go|M +27/−9|Upstream,Guard|改 790e53bb4|未定位|
|434 075250943|protocol/group/site_on_open_lx.go|A +46/−0|siteOnOpenLx|改 6c1b8b3bc ≈6c1b8b3bc|JJB-ARCH-03 protocol/group/selector.go|
|434 075250943|protocol/group/urltest_balance_lx.go|M +30/−24|pickKeyed|改 b9a26646f|JJB-ARCH-03 protocol/group/selector.go|
|434 075250943|protocol/group/urltest_penalty_lx.go|M +3/−25|isPathDeadDialError|改 eee84c384|JJB-ARCH-03 protocol/group/selector.go|
|434 075250943|protocol/group/urltest_rr_firstbyte_lx.go|M +9/−1|rrNewWatch,wrote|改 e137c5666|JJB-ARCH-03 protocol/group/selector.go|
|434 075250943|protocol/group/urltest_rr_heal_lx.go|M +37/−30|rrHealRetry,rrHang|改 9b5718a68|JJB-ARCH-03 protocol/group/selector.go|
|434 075250943|protocol/group/urltest_rr_shift_lx.go|M +10/−5|rrFirstByte,rrSilentClose|改 9b5718a68|JJB-ARCH-03 protocol/group/selector.go|
|434 075250943|protocol/group/urltest_rr_track_lx.go|M +104/−35|claimVerdict,releaseVerdict,attention,newestHung,newestPacketWait…|改 9b5718a68|JJB-ARCH-03 protocol/group/selector.go|
|434 075250943|protocol/group/urltest_rr_udp_lx.go|M +1/−1|sent|改 1f960c2e9|JJB-ARCH-03 protocol/group/selector.go|
|434 075250943|protocol/masque/dials_destination_lx.go|A +15/−0|DialsDestinationLx|改 6c1b8b3bc ≈2986ea388|ARCH-03/FIX-07 transport/masque/client.go|
|435 031c13475|transport/v2rayhttpupgrade/client.go|M +4/−0|DialContext|改 27c872d81|同路径|
|450 9b5718a68|protocol/group/urltest_rr_heal_lx.go|M +205/−42|rrHealRetry,rrProbeNode,rrHealCheck,rrStrikeBracketed,rrHang…|改 e137c5666|JJB-ARCH-03 protocol/group/selector.go|
|450 9b5718a68|protocol/group/urltest_rr_shift_lx.go|M +3/−1|rrFirstByte|改 b9a26646f|JJB-ARCH-03 protocol/group/selector.go|
|450 9b5718a68|protocol/group/urltest_rr_track_lx.go|M +67/−0|rrPend,rrAskVerdict,rrVerdictProbe,rrSettleProbe,rrNetworkBack…|改 e137c5666|JJB-ARCH-03 protocol/group/selector.go|
|486 e137c5666|protocol/group/urltest_rr_firstbyte_lx.go|M +40/−1|wrote,WriteBuffer,LxClientFinished,waitEnded,siteSilent…|改 b9a26646f|JJB-ARCH-03 protocol/group/selector.go|
|486 e137c5666|protocol/group/urltest_rr_heal_lx.go|M +75/−14|hangReady,freeze,rrHealRetry,init,rrProbeTimeout…|改 b9a26646f|JJB-ARCH-03 protocol/group/selector.go|
|486 e137c5666|protocol/group/urltest_rr_track_lx.go|M +102/−6|markSilent,markProved,attention,rrOnPick,rrSettleProbe…|改 b9a26646f|JJB-ARCH-03 protocol/group/selector.go|
|487 b9a26646f|protocol/group/urltest_balance_lx.go|M +23/−3|pickKeyed,usable|改 2f9b99e8c|JJB-ARCH-03 protocol/group/selector.go|
|487 b9a26646f|protocol/group/urltest_rr_firstbyte_lx.go|M +6/−2|waitEnded|改 1f960c2e9|JJB-ARCH-03 protocol/group/selector.go|
|487 b9a26646f|protocol/group/urltest_rr_heal_lx.go|M +141/−71|endCheck,event,markEvent,freeze,rrNetworkRun…|改 b8f59854c|JJB-ARCH-03 protocol/group/selector.go|
|487 b9a26646f|protocol/group/urltest_rr_shift_lx.go|M +21/−7|creditable,inPool,rrShiftOn,settle,rrFirstByte|改 b8f59854c|JJB-ARCH-03 protocol/group/selector.go|
|487 b9a26646f|protocol/group/urltest_rr_track_lx.go|M +103/−33|markProved,suspect,kill,rrWire,rrOnPick…|改 b8f59854c|JJB-ARCH-03 protocol/group/selector.go|
|488 b8f59854c|adapter/dials_destination_lx.go|M +24/−0|Error,Unwrap,IsDestinationRefusedLx|改 2f9b99e8c|未定位|
|488 b8f59854c|protocol/group/urltest_rr_fill_lx.go|A +60/−0|onProbeAliveLx,rrFillOnAlive|改 1f960c2e9|JJB-ARCH-03 protocol/group/selector.go|
|488 b8f59854c|protocol/group/urltest_rr_heal_lx.go|M +19/−0|rrHealRetry|改 2f9b99e8c|JJB-ARCH-03 protocol/group/selector.go|
|488 b8f59854c|protocol/group/urltest_rr_shift_lx.go|M +11/−1|retryNoShift,settle|改 2f9b99e8c|JJB-ARCH-03 protocol/group/selector.go|
|488 b8f59854c|protocol/group/urltest_rr_track_lx.go|M +16/−10|rrOnPick,rrSettleProbe,rrClockJump|改 2f9b99e8c|JJB-ARCH-03 protocol/group/selector.go|
|488 b8f59854c|protocol/group/urltest_tick_lx.go|M +1/−1|testNodesTick|改 9c82ca59e|JJB-ARCH-03 protocol/group/selector.go|
|488 b8f59854c|protocol/http/destination_refused_lx.go|A +43/−0|lxDestinationRefused|改 2f9b99e8c|FIX-06 transport/http/forward.go|
|488 b8f59854c|protocol/http/handshake_lx.go|M +1/−1|dialHTTPWithHandshakeTimeoutLx|离 2f9b99e8c|FIX-06 transport/http/forward.go|
|488 b8f59854c|protocol/socks/destination_refused_lx.go|A +61/−0|lxDestinationRefused,lxSocksDestinationCode,lxReplyCode|改 2f9b99e8c|未定位|
|489 e487494cd|protocol/group/urltest.go|M +1/−1|testNodes|改 e8f697246|JJB-ARCH-03 同路径|
|489 e487494cd|protocol/socks/outbound.go|M +2/−2|DialContext|改 e8f697246|同路径|
|490 2f9b99e8c|adapter/dials_destination_lx.go|M +5/−1|server|同 6c1b8b3bc|未定位|
|490 2f9b99e8c|protocol/group/urltest_balance_lx.go|M +18/−12|pickKeyed|改 630d081a6|JJB-ARCH-03 protocol/group/selector.go|
|490 2f9b99e8c|protocol/group/urltest_rr_heal_lx.go|M +74/−15|rrHealRetry,rrHealCheck,rrHang,rrSuspectSlot,rrDestinationRefused|改 630d081a6|JJB-ARCH-03 protocol/group/selector.go|
|490 2f9b99e8c|protocol/group/urltest_rr_shift_lx.go|M +53/−10|creditedKey,rrCountFail,rrForget,rrCreditFailKey,rrNewFailure…|改 630d081a6|JJB-ARCH-03 protocol/group/selector.go|
|490 2f9b99e8c|protocol/group/urltest_rr_track_lx.go|M +9/−6|markSilent,untrack,attention,rrNetworkBack|改 630d081a6|JJB-ARCH-03 protocol/group/selector.go|
|490 2f9b99e8c|protocol/http/destination_refused_lx.go|M +2/−2|lxDestinationRefused|同 6c1b8b3bc|FIX-06 transport/http/forward.go|
|490 2f9b99e8c|protocol/http/handshake_lx.go|M +2/−2|DialContext,dialHTTPWithHandshakeTimeoutLx|离 790e53bb4|FIX-06 transport/http/forward.go|
|490 2f9b99e8c|protocol/socks/destination_refused_lx.go|M +9/−4|lxDestinationRefused,lxDestinationRefusedTag|改 87903d9d1|未定位|
|491 e8f697246|protocol/group/urltest.go|M +3/−3|test|改 1f960c2e9|JJB-ARCH-03 同路径|
|491 e8f697246|protocol/http/outbound.go|M +1/−1|DialContext|改 8a1ddcebd|FIX-06 同路径|
|491 e8f697246|protocol/socks/outbound.go|M +2/−2|DialContext|改 8a1ddcebd|同路径|
|498 630d081a6|protocol/group/urltest_balance_lx.go|M +5/−20|pickKeyed,usable|改 1f960c2e9|JJB-ARCH-03 protocol/group/selector.go|
|498 630d081a6|protocol/group/urltest_rr_heal_lx.go|M +32/−76|endCheck,event,epoch,markEvent,freeze…|改 1f960c2e9|JJB-ARCH-03 protocol/group/selector.go|
|498 630d081a6|protocol/group/urltest_rr_shift_lx.go|M +3/−8|rrFirstByte|改 1f960c2e9|JJB-ARCH-03 protocol/group/selector.go|
|498 630d081a6|protocol/group/urltest_rr_status_lx.go|M +3/−10|rrHealState|改 0fddeff77|JJB-ARCH-03 protocol/group/selector.go|
|498 630d081a6|protocol/group/urltest_rr_track_lx.go|M +46/−106|markProved,suspect,attention,takeAlive,rrOnPick…|改 1f960c2e9|JJB-ARCH-03 protocol/group/selector.go|
|499 1f960c2e9|protocol/group/urltest.go|M +1/−2|CheckOutbounds,performSelectionUpdate|改 8ab84cbef|JJB-ARCH-03 同路径|
|499 1f960c2e9|protocol/group/urltest_balance_lx.go|M +22/−15|newBalancer,pick,pickKeyed|改 176c18538|JJB-ARCH-03 protocol/group/selector.go|
|499 1f960c2e9|protocol/group/urltest_rr_fill_lx.go|M +5/−1|path,onRunAnswer|改 852e4eff7|JJB-ARCH-03 protocol/group/selector.go|
|499 1f960c2e9|protocol/group/urltest_rr_firstbyte_lx.go|M +61/−112|rrWatchConn,rrWatch,rrNewWatch,untrack,observe…|改 176c18538|JJB-ARCH-03 protocol/group/selector.go|
|499 1f960c2e9|protocol/group/urltest_rr_heal_lx.go|M +580/−1015|rrInterrupting,beginCheck,beginHangCheck,hangReady,checkReady…|改 8ab84cbef|JJB-ARCH-03 protocol/group/selector.go|
|499 1f960c2e9|protocol/group/urltest_rr_shift_lx.go|M +368/−438|rrKeyOf,shiftOf,marked,unmarkAll,answered…|改 8ab84cbef|JJB-ARCH-03 protocol/group/selector.go|
|499 1f960c2e9|protocol/group/urltest_rr_track_lx.go|M +341/−515|claimVerdict,releaseVerdict,rrHorizon,rrTime,rrHalf…|改 8ab84cbef|JJB-ARCH-03 protocol/group/selector.go|
|499 1f960c2e9|protocol/group/urltest_rr_udp_lx.go|M +22/−39|rrHealListen,rrWatchPacket,rrWatchPacketFor,received,WriteTo|改 176c18538|JJB-ARCH-03 protocol/group/selector.go|
|500 176c18538|protocol/group/urltest_balance_lx.go|M +11/−13|newBalancer,pick,pickKeyed,slotsSnapshot,nextLiveSlot…|改 0fddeff77|JJB-ARCH-03 protocol/group/selector.go|
|500 176c18538|protocol/group/urltest_rr_firstbyte_lx.go|M +3/−3|rrWatch|改 8ab84cbef|JJB-ARCH-03 protocol/group/selector.go|
|500 176c18538|protocol/group/urltest_rr_udp_lx.go|M +2/−2|untrack|改 ead629600|JJB-ARCH-03 protocol/group/selector.go|
|502 8ab84cbef|protocol/group/urltest.go|M +1/−1|InterfaceUpdated|改 335089d57|JJB-ARCH-03 同路径|
|502 8ab84cbef|protocol/group/urltest_rr_firstbyte_lx.go|M +37/−13|rrDirectLeaf,set,setUnless,settle,wrote…|改 0fddeff77|JJB-ARCH-03 protocol/group/selector.go|
|502 8ab84cbef|protocol/group/urltest_rr_heal_lx.go|M +69/−29|checkReady,endCheck,aborted,rrNetworkChanged,rrNetworkRun…|改 1acc12a38|JJB-ARCH-03 protocol/group/selector.go|
|502 8ab84cbef|protocol/group/urltest_rr_shift_lx.go|M +85/−69|inPool,rrShiftOn,rrShiftBack,drop,sign…|改 0fddeff77|JJB-ARCH-03 protocol/group/selector.go|
|502 8ab84cbef|protocol/group/urltest_rr_track_lx.go|M +44/−7|addProof,keyAnswered,keyAnsweredSince,rrInspect|改 1acc12a38|JJB-ARCH-03 protocol/group/selector.go|
|503 1acc12a38|protocol/group/urltest_rr_errors_lx.go|A +119/−0|rrLocalError,rrActiveRefusal,rrSilence,rrErrnoIn,rrTextIn|改 6c1b8b3bc ≈6c1b8b3bc|JJB-ARCH-03 protocol/group/selector.go|
|503 1acc12a38|protocol/group/urltest_rr_heal_lx.go|M +1/−2|rrOutcome|改 0fddeff77|JJB-ARCH-03 protocol/group/selector.go|
|503 1acc12a38|protocol/group/urltest_rr_track_lx.go|M +0/−25|rrInspect,rrSilence,rrLocalError|改 335089d57|JJB-ARCH-03 protocol/group/selector.go|
|504 0fddeff77|protocol/group/urltest_balance_lx.go|M +9/−43|newBalancer,pick,slotsSnapshot,nextLiveSlot,setSlots…|改 335089d57|JJB-ARCH-03 protocol/group/selector.go|
|504 0fddeff77|protocol/group/urltest_rr_firstbyte_lx.go|M +4/−4|heal,moment,MinInt64,Now|改 335089d57|JJB-ARCH-03 protocol/group/selector.go|
|504 0fddeff77|protocol/group/urltest_rr_heal_lx.go|M +7/−3|endCheck|改 94122a533|JJB-ARCH-03 protocol/group/selector.go|
|504 0fddeff77|protocol/group/urltest_rr_shift_lx.go|M +4/−2|fnvAddr|改 335089d57|JJB-ARCH-03 protocol/group/selector.go|
|504 0fddeff77|protocol/group/urltest_rr_status_lx.go|M +2/−1|rrHealState|改 6c1b8b3bc|JJB-ARCH-03 protocol/group/selector.go|
|505 94122a533|protocol/group/urltest_rr_heal_lx.go|M +2/−1|rrCandidateBatch|改 78eacdb71|JJB-ARCH-03 protocol/group/selector.go|
|509 78eacdb71|protocol/group/urltest_rr_heal_lx.go|M +6/−8|rrHealRetry|改 335089d57|JJB-ARCH-03 protocol/group/selector.go|
|516 87903d9d1|protocol/socks/destination_refused_lx.go|M +6/−5|lxSocksDestinationCode|同 6c1b8b3bc|未定位|
|517 335089d57|protocol/group/urltest.go|M +1/−1|poolSize|改 852e4eff7|JJB-ARCH-03 同路径|
|517 335089d57|protocol/group/urltest_balance_lx.go|M +31/−3|pickKeyed,replaceSlot,clearSlot|改 a1b216f88|JJB-ARCH-03 protocol/group/selector.go|
|517 335089d57|protocol/group/urltest_rr_firstbyte_lx.go|M +12/−4|WriteBuffer,clientFinished,LxClientFinished|改 ead629600|JJB-ARCH-03 protocol/group/selector.go|
|517 335089d57|protocol/group/urltest_rr_heal_lx.go|M +497/−113|pause,pausing,readyAt,extraOpen,beginRoundAt…|改 4004c21f2|JJB-ARCH-03 protocol/group/selector.go|
|517 335089d57|protocol/group/urltest_rr_queue_lx.go|A +258/−0|rrQueueOf,acquire,release,dispatch,inFlight…|改 4004c21f2|JJB-ARCH-03 protocol/group/selector.go|
|517 335089d57|protocol/group/urltest_rr_shift_lx.go|M +49/−4|rrCountFail,quarantineLocked,rrQuarantine,rrStruck,rrScheduledRun…|改 852e4eff7|JJB-ARCH-03 protocol/group/selector.go|
|517 335089d57|protocol/group/urltest_rr_track_lx.go|M +56/−16|rrUnwatched,rrMarkDial,rrInnerDial,rrTrackDial,rrOnPick…|改 4004c21f2|JJB-ARCH-03 protocol/group/selector.go|
|518 90c0ddd5f|cmd/sing-box/cmd_api_group_pool_lx.go|M +4/−6|runAPIGroupPool|改 6c1b8b3bc|未定位|
|518 90c0ddd5f|daemon/started_service.pb.go|M +3/−3|signal|改 e9000c491|MEM-07 同路径|
|520 852e4eff7|protocol/group/urltest.go|M +45/−30|poolSize,balancePool,balancePoolFirstLive|改 16cec25fc|JJB-ARCH-03 同路径|
|520 852e4eff7|protocol/group/urltest_rr_fill_lx.go|M +38/−1|rrFillOnAlive,rrPoolReserve,rrProbeLifted|改 e328009fc|JJB-ARCH-03 protocol/group/selector.go|
|520 852e4eff7|protocol/group/urltest_rr_shift_lx.go|M +10/−2|rrStruck,rrScheduledRun|改 16cec25fc|JJB-ARCH-03 protocol/group/selector.go|
|522 0f8798aa6|adapter/outbound/sniff_guard_lx.go|M +18/−0|DialsDestinationLx,newSniffGuardOutbound|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|526 4004c21f2|protocol/group/urltest_rr_heal_lx.go|M +31/−4|cancelled,take,void,rrHealCheck,rrStrike|改 5cd4128f8|JJB-ARCH-03 protocol/group/selector.go|
|526 4004c21f2|protocol/group/urltest_rr_queue_lx.go|M +12/−2|probe,wait|改 5cd4128f8|JJB-ARCH-03 protocol/group/selector.go|
|526 4004c21f2|protocol/group/urltest_rr_track_lx.go|M +1/−1|rrLifeProbe|改 87cb7c208|JJB-ARCH-03 protocol/group/selector.go|
|527 5cd4128f8|protocol/group/urltest_rr_heal_lx.go|M +4/−1|launch|改 f06c9cb5b|JJB-ARCH-03 protocol/group/selector.go|
|527 5cd4128f8|protocol/group/urltest_rr_queue_lx.go|M +8/−1|rrQueue,rrHealProbe|改 6a90c6807|JJB-ARCH-03 protocol/group/selector.go|
|528 6a90c6807|protocol/group/urltest_rr_queue_lx.go|M +3/−0|rrHealProbe|改 f06c9cb5b|JJB-ARCH-03 protocol/group/selector.go|
|529 f06c9cb5b|protocol/group/urltest_rr_heal_lx.go|M +41/−3|missed,liveHistory,rrLap,rrSlotName,rrLiveHistory…|改 a9d1f8244|JJB-ARCH-03 protocol/group/selector.go|
|529 f06c9cb5b|protocol/group/urltest_rr_queue_lx.go|M +12/−0|rrQueuedProbe,rrFlightProbe|改 9f234a0b7|JJB-ARCH-03 protocol/group/selector.go|
|530 a9d1f8244|protocol/group/urltest_rr_heal_lx.go|M +17/−8|rrHealCheck,rrStrike,rrRefill|改 ca9535926|JJB-ARCH-03 protocol/group/selector.go|
|531 ca9535926|protocol/group/urltest_rr_heal_lx.go|M +46/−7|endRoundAt,endIdle,release,rrStartCheck,settle…|改 16cec25fc|JJB-ARCH-03 protocol/group/selector.go|
|532 16cec25fc|protocol/group/urltest.go|M +2/−2|balancePoolFirstLive,balancePoolTolerant|改 a1b216f88|JJB-ARCH-03 同路径|
|532 16cec25fc|protocol/group/urltest_rr_heal_lx.go|M +18/−6|rrExtraRound,rrSlotToFill,rrSlotEmpty,rrHealCheck,rrStrike…|改 87cb7c208|JJB-ARCH-03 protocol/group/selector.go|
|532 16cec25fc|protocol/group/urltest_rr_shift_lx.go|M +15/−0|rrStruck,rrDropStruck|改 620ba03b9|JJB-ARCH-03 protocol/group/selector.go|
|533 87cb7c208|protocol/group/urltest_rr_heal_lx.go|M +4/−3|rrHealRetry|改 6263bacc4|JJB-ARCH-03 protocol/group/selector.go|
|533 87cb7c208|protocol/group/urltest_rr_track_lx.go|M +5/−1|rrTrackDial,rrDialStart|改 620ba03b9|JJB-ARCH-03 protocol/group/selector.go|
|534 6263bacc4|protocol/group/urltest_rr_heal_lx.go|M +10/−7|settle,launch,launchAll,startDecisive,partDone|改 6f046e9cf|JJB-ARCH-03 protocol/group/selector.go|
|536 9f234a0b7|protocol/group/urltest_rr_queue_lx.go|M +0/−7|dispatch,inFlight|改 551320f18|JJB-ARCH-03 protocol/group/selector.go|
|538 a1b216f88|protocol/group/urltest.go|M +1/−357|Start,All,Pool,Mode,CheckOutbounds…|改 9c82ca59e|JJB-ARCH-03 同路径|
|538 a1b216f88|protocol/group/urltest_balance_lx.go|M +3/−3|run,rebuild|改 3b42010e2|JJB-ARCH-03 protocol/group/selector.go|
|538 a1b216f88|protocol/group/urltest_pool_lx.go|A +316/−0|rrStart,Pool,Mode,selectBalanced,poolSize…|改 d54cca64c|JJB-ARCH-03 protocol/group/selector.go|
|539 6f046e9cf|protocol/group/urltest_rr_heal_lx.go|M +14/−10|rrSlotToFill,rrPoolOthers,drain,rrStrike|改 3b42010e2|JJB-ARCH-03 protocol/group/selector.go|
|540 3b42010e2|protocol/group/urltest_balance_lx.go|M +51/−59|poolTags,slotsSnapshot,replaceSlot,writeSlots,setSlots|改 e328009fc|JJB-ARCH-03 protocol/group/selector.go|
|540 3b42010e2|protocol/group/urltest_rr_heal_lx.go|M +11/−12|rrRefill,rrHasCandidate,rrTakeChecking,rrWriteSlot|改 620ba03b9|JJB-ARCH-03 protocol/group/selector.go|
|541 620ba03b9|protocol/group/urltest_rr_heal_lx.go|M +141/−137|liveHistory,checkReady,pausingLocked,readyAt,lifeHeld…|改 13c20b769|JJB-ARCH-03 protocol/group/selector.go|
|541 620ba03b9|protocol/group/urltest_rr_shift_lx.go|M +1/−1|rrFirstByte|改 13c20b769|JJB-ARCH-03 protocol/group/selector.go|
|541 620ba03b9|protocol/group/urltest_rr_track_lx.go|M +2/−2|rrOnPick,rrLifeProbe|改 13c20b769|JJB-ARCH-03 protocol/group/selector.go|
|542 13c20b769|protocol/group/urltest_rr_heal_lx.go|M +27/−40|abortCheck,counts,rrHealRetry,rrRetryTarget,rrOpenFailed…|改 551320f18|JJB-ARCH-03 protocol/group/selector.go|
|542 13c20b769|protocol/group/urltest_rr_shift_lx.go|M +3/−3|isQuarantined,rrFirstByte,rrSilentClose|改 6d368387c|JJB-ARCH-03 protocol/group/selector.go|
|542 13c20b769|protocol/group/urltest_rr_track_lx.go|M +1/−7|rrLifeProbe,rrRunAnswer,rrBeforeEvent|改 551320f18|JJB-ARCH-03 protocol/group/selector.go|
|543 551320f18|protocol/group/urltest_rr_heal_lx.go|M +1/−1|launch|改 6d368387c|JJB-ARCH-03 protocol/group/selector.go|
|543 551320f18|protocol/group/urltest_rr_queue_lx.go|M +18/−26|rrQueue,rrQueuedProbe,rrHealProbe,rrSelfProbe,rrFlightProbe|改 6320138f9|JJB-ARCH-03 protocol/group/selector.go|
|543 551320f18|protocol/group/urltest_rr_track_lx.go|M +1/−1|rrLifeProbe|改 6d368387c|JJB-ARCH-03 protocol/group/selector.go|
|544 6d368387c|protocol/group/urltest_rr_heal_lx.go|M +3/−5|rrStrike|改 6320138f9|JJB-ARCH-03 protocol/group/selector.go|
|544 6d368387c|protocol/group/urltest_rr_shift_lx.go|M +23/−33|quarantineLocked,rrQuarantine,rrStruck,rrDropStruck,rrSlotsChanged…|改 6320138f9|JJB-ARCH-03 protocol/group/selector.go|
|544 6d368387c|protocol/group/urltest_rr_track_lx.go|M +1/−3|rrLifeProbe,rrInspect|改 e328009fc|JJB-ARCH-03 protocol/group/selector.go|
|545 ead629600|protocol/group/urltest_rr_firstbyte_lx.go|M +36/−24|rrWatch,newRRFirstByteConn,hold,set,untrack…|改 6c1b8b3bc|JJB-ARCH-03 protocol/group/selector.go|
|545 ead629600|protocol/group/urltest_rr_udp_lx.go|M +6/−25|rrWatchPacketFor,set,sent,untrack|改 6c1b8b3bc|JJB-ARCH-03 protocol/group/selector.go|
|546 e328009fc|protocol/group/urltest_balance_lx.go|M +31/−29|pickKeyed|改 62012bc0e|JJB-ARCH-03 protocol/group/selector.go|
|546 e328009fc|protocol/group/urltest_rr_fill_lx.go|M +2/−2|rrRunAnswer|改 6320138f9|JJB-ARCH-03 protocol/group/selector.go|
|546 e328009fc|protocol/group/urltest_rr_track_lx.go|M +3/−7|rrDialStart,rrRunAnswer,rrClockLook|改 7c586851a|JJB-ARCH-03 protocol/group/selector.go|
|547 6320138f9|protocol/group/urltest_rr_fill_lx.go|M +2/−5|rrFillOnAlive|改 9c82ca59e|JJB-ARCH-03 protocol/group/selector.go|
|547 6320138f9|protocol/group/urltest_rr_heal_lx.go|M +16/−47|aborted,yield,rrRefill,rrSlotName|改 7c586851a|JJB-ARCH-03 protocol/group/selector.go|
|547 6320138f9|protocol/group/urltest_rr_queue_lx.go|M +7/−17|parts,it|改 1a7379415|JJB-ARCH-03 protocol/group/selector.go|
|547 6320138f9|protocol/group/urltest_rr_shift_lx.go|M +10/−30|K5,Q4,group,strings,on…|改 cab8e7c7c|JJB-ARCH-03 protocol/group/selector.go|
|549 7c586851a|protocol/group/urltest_rr_heal_lx.go|M +2/−2|rrStrike|改 c84c975a0|JJB-ARCH-03 protocol/group/selector.go|
|549 7c586851a|protocol/group/urltest_rr_track_lx.go|M +3/−1|rrLifeProbe,rrInspect|改 a8f41ba57|JJB-ARCH-03 protocol/group/selector.go|
|550 c84c975a0|protocol/group/urltest_rr_heal_lx.go|M +18/−13|pause,pausing,lifeHeld,endRound,probeAnswered…|改 1a7379415|JJB-ARCH-03 protocol/group/selector.go|
|551 9c82ca59e|protocol/group/conntest_lx.go|M +3/−2|penaltyResetOnDial|改 13614e70e|JJB-ARCH-03 protocol/group/selector.go|
|551 9c82ca59e|protocol/group/urltest.go|M +60/−217|NewURLTest,Start,All,References,DialContext…|改 831f88047|JJB-ARCH-03 同路径|
|551 9c82ca59e|protocol/group/urltest_failover_lx.go|M +1/−1|slowerBy|离 eee84c384|JJB-ARCH-03 protocol/group/selector.go|
|551 9c82ca59e|protocol/group/urltest_hooks_lx.go|A +269/−0|initLx,startLx,selectedNowLx,pickLx,dialStartLx…|改 62012bc0e|JJB-ARCH-03 protocol/group/selector.go|
|551 9c82ca59e|protocol/group/urltest_rr_fill_lx.go|M +1/−1|answered|改 d54cca64c|JJB-ARCH-03 protocol/group/selector.go|
|551 9c82ca59e|protocol/group/urltest_tick_lx.go|M +1/−1|testNodesTick|改 62012bc0e|JJB-ARCH-03 protocol/group/selector.go|
|552 1a7379415|protocol/group/urltest_rr_heal_lx.go|M +6/−2|granted,calls,enqueue,await|改 cab8e7c7c|JJB-ARCH-03 protocol/group/selector.go|
|552 1a7379415|protocol/group/urltest_rr_queue_lx.go|M +20/−2|rrQueueOf,enqueue,acquire,await|改 b4f9fb3ee|JJB-ARCH-03 protocol/group/selector.go|
|556 d54cca64c|protocol/group/urltest_pool_lx.go|M +32/−7|balancePool,balancePoolFirstLive,balancePoolTolerant,rebuildPool,rrSetRunSlots|改 62012bc0e|JJB-ARCH-03 protocol/group/selector.go|
|556 d54cca64c|protocol/group/urltest_rr_fill_lx.go|M +4/−2|end,it|改 62012bc0e|JJB-ARCH-03 protocol/group/selector.go|
|557 cab8e7c7c|protocol/group/urltest_rr_heal_lx.go|M +44/−26|probeAnswered,poll,grantExtra,polledAll,rrHealSearch…|改 b4f9fb3ee|JJB-ARCH-03 protocol/group/selector.go|
|557 cab8e7c7c|protocol/group/urltest_rr_shift_lx.go|M +1/−1|rrFirstByte|改 ccab767cf|JJB-ARCH-03 protocol/group/selector.go|
|560 803c73849|common/tlsfragment/conn.go|M +2/−1|Write|改 6c1b8b3bc ≈6c1b8b3bc|LXPORT-04 同路径|
|560 803c73849|common/tlsfragment/conn_lx.go|A +72/−0|init,writeAndWaitAckLx,Close|改 6c1b8b3bc ≈6c1b8b3bc|LXPORT-04 同路径|
|563 b4f9fb3ee|protocol/group/urltest_rr_heal_lx.go|M +47/−50|launch,launchAll,take,void,found…|改 a8f41ba57|JJB-ARCH-03 protocol/group/selector.go|
|563 b4f9fb3ee|protocol/group/urltest_rr_queue_lx.go|M +29/−29|rrQueueOf,enqueue,ask,await,withdraw…|改 6c1b8b3bc|JJB-ARCH-03 protocol/group/selector.go|
|564 a8f41ba57|protocol/group/urltest_rr_heal_lx.go|M +7/−11|rrStore,rrStartCheck,rrStartRound,rrExtraRound|改 5195c7a4d|JJB-ARCH-03 protocol/group/selector.go|
|564 a8f41ba57|protocol/group/urltest_rr_track_lx.go|M +2/−2|rrOnPick,rrLifeProbe|改 5195c7a4d|JJB-ARCH-03 protocol/group/selector.go|
|565 ccab767cf|protocol/group/urltest_rr_shift_lx.go|M +2/−2|rrCountFail|改 62012bc0e|JJB-ARCH-03 protocol/group/selector.go|
|569 18a8b124d|constant/impair_lx.go|A +5/−0||同 87fcebf7d ≈6c1b8b3bc|未定位|
|569 18a8b124d|option/impair_lx.go|A +63/−0|has,below,link|改 87fcebf7d ≈87fcebf7d|未定位|
|569 18a8b124d|protocol/impair/model.go|A +422/−0|newModel,expSample,firstUse,advance,resetTimes…|改 87fcebf7d ≈87fcebf7d|未定位|
|569 18a8b124d|protocol/impair/option.go|A +330/−0|defaultParams,hasLink,applyLink,ptrFloat,resolve…|改 87fcebf7d ≈87fcebf7d|未定位|
|569 18a8b124d|protocol/impair/outbound.go|A +153/−0|RegisterOutbound,New,Start,describe,formatRate…|改 87fcebf7d ≈87fcebf7d|未定位|
|569 18a8b124d|protocol/impair/packet.go|A +241/−0|newPacketCore,readLoop,deliverIn,writeOut,closedErr…|改 87fcebf7d ≈87fcebf7d|未定位|
|569 18a8b124d|protocol/impair/pump.go|A +205/−0|getPkt,putPkt,newPump,less,push…|改 87fcebf7d ≈87fcebf7d|未定位|
|569 18a8b124d|protocol/impair/shaper.go|A +231/−0|newShaper,realClock,register,unregister,resetAll…|改 87fcebf7d ≈87fcebf7d|未定位|
|569 18a8b124d|protocol/impair/stream.go|A +429/−0|push,front,pop,signal,newStreamConn…|改 d6be74416|未定位|
|569 18a8b124d|protocol/impair/units.go|A +110/−0|parseRate,parseDuration,parsePercent,parseQueue|同 87fcebf7d ≈6c1b8b3bc|未定位|
|570 ead554f2d|include/lx_impair.go|A +13/−0|registerImpairOutbound|同 87fcebf7d ≈6c1b8b3bc|未定位|
|570 ead554f2d|include/lx_impair_stub.go|A +22/−0|registerImpairOutbound|同 87fcebf7d ≈6c1b8b3bc|未定位|
|571 b1faeb0bb|include/registry.go|M +3/−0|OutboundRegistry|改 87fcebf7d ≈6c1b8b3bc|同路径|
|573 d6be74416|protocol/impair/stream.go|M +50/−3|newStreamConn,writeLoop,flush,Close|改 87fcebf7d|未定位|
|576 87fcebf7d|constant/impair_lx.go|A +5/−0||同 6c1b8b3bc ≈6c1b8b3bc|未定位|
|576 87fcebf7d|include/lx_impair.go|A +13/−0|registerImpairOutbound|同 6c1b8b3bc ≈6c1b8b3bc|未定位|
|576 87fcebf7d|include/lx_impair_stub.go|A +22/−0|registerImpairOutbound|同 6c1b8b3bc ≈6c1b8b3bc|未定位|
|576 87fcebf7d|include/registry.go|M +3/−0|OutboundRegistry|改 6c1b8b3bc ≈6c1b8b3bc|同路径|
|576 87fcebf7d|option/impair_lx.go|A +63/−0|has,below,link|改 da9d94a3b ≈18a8b124d|未定位|
|576 87fcebf7d|protocol/impair/model.go|A +422/−0|newModel,expSample,firstUse,advance,resetTimes…|改 ea83ddf3e ≈18a8b124d|未定位|
|576 87fcebf7d|protocol/impair/option.go|A +330/−0|defaultParams,hasLink,applyLink,ptrFloat,resolve…|改 c2ebcf2d0 ≈18a8b124d|未定位|
|576 87fcebf7d|protocol/impair/outbound.go|A +153/−0|RegisterOutbound,New,Start,describe,formatRate…|改 ea83ddf3e ≈18a8b124d|未定位|
|576 87fcebf7d|protocol/impair/packet.go|A +241/−0|newPacketCore,readLoop,deliverIn,writeOut,closedErr…|改 c8e5ba830 ≈18a8b124d|未定位|
|576 87fcebf7d|protocol/impair/pump.go|A +205/−0|getPkt,putPkt,newPump,less,push…|改 c8e5ba830 ≈18a8b124d|未定位|
|576 87fcebf7d|protocol/impair/shaper.go|A +231/−0|newShaper,realClock,register,unregister,resetAll…|改 ea83ddf3e ≈18a8b124d|未定位|
|576 87fcebf7d|protocol/impair/stream.go|A +476/−0|push,front,pop,signal,newStreamConn…|改 c2ebcf2d0|未定位|
|576 87fcebf7d|protocol/impair/units.go|A +110/−0|parseRate,parseDuration,parsePercent,parseQueue|同 6c1b8b3bc ≈6c1b8b3bc|未定位|
|578 c8e5ba830|protocol/impair/packet.go|M +34/−6|newPacketCore,deliverIn,writeOut,sendOut,writeLoop|改 da9d94a3b|未定位|
|578 c8e5ba830|protocol/impair/pump.go|M +3/−3|run|同 6c1b8b3bc|未定位|
|581 ea83ddf3e|protocol/impair/model.go|M +84/−21|note,expSample,firstUse,advance,resetTimes…|改 c2ebcf2d0|未定位|
|581 ea83ddf3e|protocol/impair/outbound.go|M +32/−17|New,Start,describe,describeLink|改 4f7a0274c|未定位|
|581 ea83ddf3e|protocol/impair/shaper.go|M +43/−15|handleReset,beforeDial,resetTimer,startEvents,eventLoop|改 c2ebcf2d0|未定位|
|586 c2ebcf2d0|protocol/impair/control.go|A +160/−0|ImpairSet,ImpairSchedule,ImpairStatus,status,linkStatus|改 da9d94a3b|未定位|
|586 c2ebcf2d0|protocol/impair/model.go|M +135/−36|newModel,expSample,firstUse,useLocked,applyEvent…|改 da9d94a3b|未定位|
|586 c2ebcf2d0|protocol/impair/option.go|M +53/−29|resolve,resolveSchedule,resolveEntry|改 da9d94a3b|未定位|
|586 c2ebcf2d0|protocol/impair/shaper.go|M +2/−3|newShaper,handleReset|改 4f7a0274c|未定位|
|586 c2ebcf2d0|protocol/impair/stream.go|M +32/−8|newStreamConn,Write,Read,closeCarrier|改 da9d94a3b|未定位|
|587 e9000c491|cmd/sing-box/cmd_api_impair_lx.go|A +113/−0|init,readImpairArgument,runAPIImpair|改 fea58b6e3|未定位|
|587 e9000c491|daemon/started_service.pb.go|M +329/−96|GetEndpointTag,Reset,String,ProtoMessage,ProtoReflect…|改 fea58b6e3|MEM-07 同路径|
|587 e9000c491|daemon/started_service_grpc.pb.go|M +121/−0|StartConnectionTest,SetImpair,ScheduleImpair,GetImpairStatus,_StartedService_StartConnectionTest_Handler…|改 19b3bd497|MEM-07 同路径|
|587 e9000c491|daemon/started_service_impair_lx.go|A +82/−0|impairOutbound,impairStatus,SetImpair,ScheduleImpair,GetImpairStatus|改 fea58b6e3|MEM-07 daemon/started_service.go|
|587 e9000c491|daemon/started_service_impair_lx_stub.go|A +23/−0|SetImpair,ScheduleImpair,GetImpairStatus|同 6c1b8b3bc ≈6c1b8b3bc|MEM-07 daemon/started_service.go|
|591 4f7a0274c|protocol/impair/outbound.go|M +23/−6|New,Start,ListenPacket|改 da9d94a3b|未定位|
|591 4f7a0274c|protocol/impair/shaper.go|M +19/−1|handleReset,beforeDial|改 da9d94a3b|未定位|
|595 62012bc0e|common/urltest/history_lx.go|M +20/−1|DeleteURLTestHistoryNotAfterLx,RestoreURLTestHistoryLx|改 6c1b8b3bc|未定位|
|595 62012bc0e|protocol/group/urltest_balance_lx.go|M +3/−0|flight|改 5195c7a4d|JJB-ARCH-03 protocol/group/selector.go|
|595 62012bc0e|protocol/group/urltest_hooks_lx.go|M +13/−4|probeGatedLx,urlTestLx,afterTestLx|改 831f88047|JJB-ARCH-03 protocol/group/selector.go|
|595 62012bc0e|protocol/group/urltest_pool_lx.go|M +32/−14|poolSize,balancePool,balancePoolFirstLive,rrWalkPool|改 4c10e841c|JJB-ARCH-03 protocol/group/selector.go|
|595 62012bc0e|protocol/group/urltest_rr_fill_lx.go|M +10/−5|onProbeAliveLx,rrPoolReserve|改 5195c7a4d|JJB-ARCH-03 protocol/group/selector.go|
|595 62012bc0e|protocol/group/urltest_rr_run_lx.go|A +227/−0|rrRunBegin,rrRunAnswered,rrRunEnd,rrRunGotAnswer,rrRunStrike…|改 4c10e841c|JJB-ARCH-03 protocol/group/selector.go|
|595 62012bc0e|protocol/group/urltest_rr_shift_lx.go|M +4/−18|quarantineLocked,rrDropStruck,rrStrikeOut|改 6c1b8b3bc|JJB-ARCH-03 protocol/group/selector.go|
|595 62012bc0e|protocol/group/urltest_tick_lx.go|M +1/−1|testNodesTick|同 6c1b8b3bc|JJB-ARCH-03 protocol/group/selector.go|
|597 4c10e841c|protocol/group/urltest_pool_lx.go|M +24/−0|balancePoolFirstLive,rrReprobePool|改 831f88047|JJB-ARCH-03 protocol/group/selector.go|
|597 4c10e841c|protocol/group/urltest_rr_run_lx.go|M +11/−5|probeHook,rrBatchEnd|改 831f88047|JJB-ARCH-03 protocol/group/selector.go|
|602 da9d94a3b|option/impair_lx.go|M +184/−27|impairOffOr,MarshalJSON,UnmarshalJSON,DescribeSchema|改 06e72bacd|未定位|
|602 da9d94a3b|option/lx.go|M +8/−1|ResolveLX|改 19b3bd497|未定位|
|602 da9d94a3b|protocol/impair/control.go|M +133/−60|ImpairSet,ImpairSchedule,ImpairStatus,status,linkStatus…|改 9ee61e900|未定位|
|602 da9d94a3b|protocol/impair/model.go|M +497/−247|newLine,values,expSample,setStall,apply…|改 9ee61e900|未定位|
|602 da9d94a3b|protocol/impair/option.go|M +392/−92|neutralLine,varyOff,applyLink,resolve,lookup…|改 06e72bacd|未定位|
|602 da9d94a3b|protocol/impair/outbound.go|M +40/−16|Start,connInfoOf,DialContext,ListenPacket|改 6c1b8b3bc|未定位|
|602 da9d94a3b|protocol/impair/packet.go|M +9/−7|newPacketCore,readLoop,writeTo,newPacketConn,ReadFrom…|改 9ee61e900|未定位|
|602 da9d94a3b|protocol/impair/shaper.go|M +16/−6|handleReset,beforeDial,close,wrapConn|改 9ee61e900|未定位|
|602 da9d94a3b|protocol/impair/stream.go|M +8/−6|signal,newStreamConn,Write,writeLoop,readLoop…|改 9ee61e900|未定位|
|603 fea58b6e3|cmd/sing-box/cmd_api_impair_lx.go|M +17/−11|ScheduleImpair,Flags,StringVar,round|同 6c1b8b3bc|未定位|
|603 fea58b6e3|daemon/started_service.pb.go|M +17/−6|GetStart,GetRepeat,GetOutboundTag|改 19b3bd497|MEM-07 同路径|
|603 fea58b6e3|daemon/started_service_impair_lx.go|M +2/−2|ScheduleImpair|同 6c1b8b3bc|MEM-07 daemon/started_service.go|
|606 831f88047|protocol/group/urltest.go|M +2/−2|URLTest,CheckOutbounds|改 48d8ff8e7|JJB-ARCH-03 同路径|
|606 831f88047|protocol/group/urltest_hooks_lx.go|M +3/−2|urlTestLx,afterTestLx|改 5195c7a4d|JJB-ARCH-03 protocol/group/selector.go|
|606 831f88047|protocol/group/urltest_pool_lx.go|M +1/−1|poolSize|改 5195c7a4d|JJB-ARCH-03 protocol/group/selector.go|
|606 831f88047|protocol/group/urltest_rr_run_lx.go|M +37/−8|rrRunBegin,rrRunEnd,rrRunGotAnswer,rrRunManual,probeHook…|改 5195c7a4d|JJB-ARCH-03 protocol/group/selector.go|
|610 5195c7a4d|protocol/group/urltest_balance_lx.go|M +4/−0|history|改 6c1b8b3bc|JJB-ARCH-03 protocol/group/selector.go|
|610 5195c7a4d|protocol/group/urltest_hooks_lx.go|M +1/−0|afterTestLx|改 48d8ff8e7|JJB-ARCH-03 protocol/group/selector.go|
|610 5195c7a4d|protocol/group/urltest_pool_lx.go|M +11/−4|balancePool,balancePoolFirstLive|改 6c1b8b3bc|JJB-ARCH-03 protocol/group/selector.go|
|610 5195c7a4d|protocol/group/urltest_rr_fill_lx.go|M +5/−1|onProbeAliveLx,rrFillOnAlive|改 6c1b8b3bc|JJB-ARCH-03 protocol/group/selector.go|
|610 5195c7a4d|protocol/group/urltest_rr_heal_lx.go|M +17/−11|rrStartRound,rrExtraRound,rrSlotToFill,rrPoolOthers,rrHealCheck…|改 cfa6f0454|JJB-ARCH-03 protocol/group/selector.go|
|610 5195c7a4d|protocol/group/urltest_rr_run_lx.go|M +7/−2|probeHook,rrBatchEnd|改 48d8ff8e7|JJB-ARCH-03 protocol/group/selector.go|
|610 5195c7a4d|protocol/group/urltest_rr_track_lx.go|M +3/−1|rrPoolLook|改 6c1b8b3bc|JJB-ARCH-03 protocol/group/selector.go|
|610 5195c7a4d|protocol/group/urltest_rr_unverified_lx.go|A +106/−0|mark,unmark,clear,marked,rrMarkUnverified…|改 48d8ff8e7|JJB-ARCH-03 protocol/group/selector.go|
|612 48d8ff8e7|protocol/group/urltest.go|M +1/−0|test|改 37fffa325|JJB-ARCH-03 同路径|
|612 48d8ff8e7|protocol/group/urltest_hooks_lx.go|M +1/−0|testNodes|改 eee84c384|JJB-ARCH-03 protocol/group/selector.go|
|612 48d8ff8e7|protocol/group/urltest_rr_run_lx.go|M +73/−22|rrDropStruck,rrBatchBegin,probeFailedHook,takeErased,probeHook…|改 7cb0ec319|JJB-ARCH-03 protocol/group/selector.go|
|612 48d8ff8e7|protocol/group/urltest_rr_unverified_lx.go|M +4/−4|marked|同 6c1b8b3bc|JJB-ARCH-03 protocol/group/selector.go|
|613 13614e70e|protocol/group/conntest_lx.go|M +8/−0|penaltyResetOnDial,deleteHistoryOnDialError|改 eee84c384|JJB-ARCH-03 protocol/group/selector.go|
|615 06e72bacd|option/impair_lx.go|M +22/−13|impairOffOr,UnmarshalJSON,DescribeSchema,impairOffSchema|同 6c1b8b3bc|未定位|
|615 06e72bacd|protocol/impair/option.go|M +2/−2|resolveEntry,resolveStall|同 6c1b8b3bc|未定位|
|622 9ee61e900|protocol/impair/control.go|M +1/−1||同 6c1b8b3bc|未定位|
|622 9ee61e900|protocol/impair/model.go|M +38/−16|setStall,apply,resetting,resetError,buildSublinks…|改 6c1b8b3bc|未定位|
|622 9ee61e900|protocol/impair/packet.go|M +5/−5|writeLoop,Close,reset|改 a187b9e0c|未定位|
|622 9ee61e900|protocol/impair/shaper.go|M +17/−9|newResetError,unregister,resetAll,beforeDial|同 6c1b8b3bc|未定位|
|622 9ee61e900|protocol/impair/stream.go|M +7/−7|newStreamConn,flush,Read,closeCarrier,reset|改 6c1b8b3bc|未定位|
|629 45103315e|protocol/group/selector.go|M +1/−2|SelectOutbound|改 37fffa325|JJB-ARCH-03 同路径|
|638 0cdfc45e2|common/httpclient/helpers.go|M +3/−17|dialTLS,requestAuthority,buildSTDTLSConfig,prepareTLSConfig|改 eee84c384 ≈1831b0e29|ARCH-06 同路径|
|638 0cdfc45e2|common/httpclient/http3_transport.go|M +9/−10|newHTTP3RoundTripper|改 eee84c384 ≈1831b0e29|ARCH-06 同路径|
|638 0cdfc45e2|common/tls/client.go|M +21/−10|ListenPacket,dialContext|改 eee84c384|LXPORT-04 同路径|
|638 0cdfc45e2|common/tls/ech.go|M +109/−56|parseECHClientConfig,parseECHKeys,ClientHandshake,fetchAndHandshake,handshakeConfig…|改 eee84c384|LXPORT-04 同路径|
|638 0cdfc45e2|common/tls/ech_quic.go|M +2/−5|createHTTP3Transport|改 eee84c384 ≈e58fda600|LXPORT-04 common/tls/utls_client.go|
|638 0cdfc45e2|common/tls/utls_client.go|M +11/−1|ConnectionState,HandshakeContext|改 eee84c384 ≈6c1b8b3bc|LXPORT-04 同路径|
|638 0cdfc45e2|dns/transport/quic/http3.go|M +16/−5|NewHTTP3,newTransport|改 eee84c384 ≈6c1b8b3bc|FIX-04 同路径|
|638 0cdfc45e2|dns/transport/quic/quic.go|M +7/−1|NewQUIC,Exchange|改 eee84c384 ≈e58fda600|FIX-04 同路径|
|638 0cdfc45e2|protocol/shadowtls/outbound.go|M +8/−3|NewOutbound|改 c7f675a68|同路径|
|638 0cdfc45e2|service/derp/service.go|M +29/−10|startMeshWithHost|改 37fffa325|同路径|
|639 d553a2943|adapter/dns.go|M +1/−0||改 eee84c384 ≈6c1b8b3bc|同路径|
|639 d553a2943|common/dialer/dialer.go|M +4/−2|NewDNSQueryOptions,domainResolveQueryOptions|改 70e4310bf|同路径|
|639 d553a2943|common/sniff/quic.go|M +2/−1|ParseSocksaddrHostPort,Contains|改 eee84c384 ≈e58fda600|同路径|
|639 d553a2943|common/sniff/tls.go|M +4/−1|TLSClientHello|改 eee84c384 ≈e58fda600|同路径|
|639 d553a2943|dns/router.go|M +22/−10|prepareExchange,recordReverseMapping,Exchange,ExchangeAsync,finishExchangeAsync|改 4d6bcb1a5|JJB-ARCH-05 同路径|
|639 d553a2943|experimental/clashapi/dns.go|M +1/−1|queryDNS|同 eee84c384 ≈e58fda600|同路径|
|640 f41c2e62c|common/tls/std_client.go|M +3/−0|verifyConnection|改 eee84c384 ≈1831b0e29|LXPORT-04 同路径|
|640 f41c2e62c|common/tls/std_server.go|M +4/−0|NewSTDServer|改 101165978|LXPORT-04 同路径|
|641 3b4ea5cc8|common/certificate/store_darwin.go|M +4/−1|newAppleAnchors|同 eee84c384 ≈e58fda600|同路径|
|642 70e4310bf|common/dialer/default.go|M +49/−22|NewDefault,DialContext,isLinkScoped,DialParallelInterface,DialParallelNetwork…|改 59069b337|同路径|
|642 70e4310bf|common/dialer/default_parallel_interface.go|M +40/−10|dialParallelInterface,dialParallelInterfaceFastFallback,dialInterface,DialContext,ListenPacket|改 59069b337|同路径|
|642 70e4310bf|common/dialer/default_parallel_network.go|M +2/−125|DialSerialNetwork,DialParallelNetwork,ListenSerialNetworkPacket|离 59069b337|同路径|
|642 70e4310bf|common/dialer/dialer.go|M +1/−6|domainResolveQueryOptions|改 eee84c384|同路径|
|642 70e4310bf|common/dialer/resolve.go|M +32/−43|NewResolveDialer,Upstream,DialParallelInterface,DialContext,DialParallelNetwork…|改 59069b337|同路径|
|642 70e4310bf|option/rule_action.go|M +2/−2||改 eee84c384 ≈e58fda600|同路径|
|642 70e4310bf|protocol/direct/outbound.go|M +10/−10|NewOutbound,DialParallel,DialParallelNetwork,ListenSerialNetworkPacket|改 59069b337|同路径|
|642 70e4310bf|route/conn.go|M +2/−13|NewPacketConnection|改 37fffa325|MEM-05 同路径|
|643 37fffa325|adapter/outbound.go|M +1/−1|References|改 eee84c384 ≈e58fda600|同路径|
|643 37fffa325|common/httpclient/client.go|M +6/−0|NewTransport|改 eee84c384 ≈e58fda600|ARCH-06 同路径|
|643 37fffa325|common/httpclient/managed_transport.go|M +1/−0||改 eee84c384 ≈e58fda600|ARCH-06 同路径|
|643 37fffa325|common/httpclient/manager.go|M +10/−4|close,References|同 eee84c384 ≈e58fda600|ARCH-06 同路径|
|643 37fffa325|common/urltest/urltest.go|M +10/−0|StoreURLTestHistory,UpdateURLTestHistory|改 eee84c384 ≈1831b0e29|同路径|
|643 37fffa325|dns/transport_adapter.go|M +2/−2|Dependencies,References|改 eee84c384 ≈6c1b8b3bc|FIX-04 同路径|
|643 37fffa325|protocol/cloudflare/inbound.go|M +15/−7|NewInbound,RouteICMPFlow,References|改 25a5e2952|同路径|
|643 37fffa325|protocol/group/selector.go|M +3/−3|AttachConnection,References|改 eee84c384 ≈1831b0e29|JJB-ARCH-03 同路径|
|643 37fffa325|protocol/group/urltest.go|M +77/−51|Selected,AttachConnection,References,CheckOutbounds,DialContext…|改 eee84c384|JJB-ARCH-03 同路径|
|643 37fffa325|protocol/naive/outbound.go|M +97/−25|RegisterOutbound,NewOutbound,DialContext,InterfaceUpdated,SetKeepIdleConnections…|改 eee84c384 ≈6c1b8b3bc|同路径|
|643 37fffa325|protocol/openconnect/dns_transport.go|M +4/−0|updateConfiguration,References|改 eee84c384 ≈e58fda600|同路径|
|643 37fffa325|protocol/openvpn/dns_transport.go|M +4/−0|createResolver,References|改 eee84c384 ≈e58fda600|同路径|
|643 37fffa325|protocol/shadowtls/inbound.go|M +2/−2|NewConnectionEx,References|改 eee84c384 ≈e58fda600|同路径|
|643 37fffa325|protocol/tailscale/certificate_provider.go|M +8/−1|RegisterCertificateProvider,NewCertificateProvider,References|改 eee84c384 ≈e58fda600|FIX-08 同路径|
|643 37fffa325|protocol/tailscale/dns_transport.go|M +4/−0|Start,References|改 241af4fac|FIX-08 同路径|
|643 37fffa325|protocol/tailscale/endpoint.go|M +3/−3|NewEndpoint,References|改 eacdf91f1|FIX-08 同路径|
|643 37fffa325|protocol/trojan/inbound.go|M +2/−2|NewConnectionEx,References|改 eee84c384 ≈e58fda600|同路径|
|643 37fffa325|protocol/vless/inbound.go|M +2/−2|NewConnectionEx,References|改 eee84c384 ≈e58fda600|同路径|
|643 37fffa325|route/conn.go|M +19/−9|Start,NewConnection,NewPacketConnection,deleteURLTestHistory|改 59069b337|MEM-05 同路径|
|643 37fffa325|route/flow_tracker.go|M +5/−0|Close,FlowEstablished|改 eee84c384 ≈e58fda600|JJB-ARCH-03 同路径|
|643 37fffa325|route/reference.go|M +55/−41|NewReferenceManager,appendDomainResolver,domainResolverServer,update|改 eee84c384 ≈1831b0e29|ARCH-05 同路径|
|643 37fffa325|route/reference_rule.go|M +25/−1|evaluateDNSRule,collectRulePreferredBy,collectDNSRulePreferredBy,collectRuleReferences,collectDNSRuleReferences|改 eee84c384 ≈1831b0e29|ARCH-05 同路径|
|643 37fffa325|service/ccm/service.go|M +3/−3|handleResponseWithTracking,References|离 eee84c384 ≈e58fda600|同路径|
|643 37fffa325|service/derp/service.go|M +3/−2|loopSTUNPacket,References|改 eee84c384|同路径|
|643 37fffa325|service/ocm/service.go|M +3/−3|startWebSocketShutdown,References|离 eee84c384 ≈e58fda600|同路径|
|643 37fffa325|service/usbip/client.go|M +3/−3|Start,References|改 eee84c384 ≈e58fda600|同路径|
|644 4913f787f|adapter/endpoint.go|M +1/−0|IsEndpoint|改 eee84c384 ≈e58fda600|同路径|
|644 4913f787f|adapter/endpoint/adapter.go|M +3/−0|Dependencies,IsEndpoint|改 eee84c384 ≈e58fda600|同路径|
|644 4913f787f|adapter/outbound/manager.go|M +32/−35|Start,startOutbounds,sortOutbounds|改 9e0a6a393|同路径|
|644 4913f787f|dns/transport_manager.go|M +22/−24|Start,startTransports,sortTransports|改 4d6bcb1a5|FIX-04 同路径|
|644 4913f787f|protocol/openconnect/client.go|M +4/−4|readLoop|改 eee84c384 ≈e58fda600|同路径|
|644 4913f787f|protocol/openvpn/client.go|M +4/−4|readLoop|改 eee84c384 ≈e58fda600|同路径|
|644 4913f787f|protocol/openvpn/server.go|M +4/−2|readLoop|改 eee84c384 ≈e58fda600|同路径|
|644 4913f787f|protocol/wireguard/endpoint.go|M +3/−3|DetachReturn,NewConnectionEx,NewPacketConnectionEx|改 eee84c384 ≈e58fda600|ARCH-01/FIX-01 同路径|
|644 4913f787f|transport/openconnect/device_system.go|M +32/−9|startLocked,UpdateConfiguration,writeBuffers,writePacket|离 eee84c384 ≈1831b0e29|未定位|
|644 4913f787f|transport/openvpn/device_system.go|M +32/−9|startLocked,UpdateConfiguration,writeBuffers,writePacket|离 eee84c384 ≈1831b0e29|未定位|
|644 4913f787f|transport/wireguard/device_system_stack.go|M +1/−1|writeStack|离 eee84c384 ≈e58fda600|ARCH-01/FIX-01 同路径|
|645 c95deb2ee|route/router.go|M +1/−1|Start|改 adf73b68c|JJB-ARCH-03 同路径|
|645 c95deb2ee|route/rule/rule_item_rule_set.go|M +11/−4|NewRuleSetItem|同 eee84c384 ≈e58fda600|JJB-ARCH-03 同路径|
|646 0964977b7|dns/transport/fakeip/fakeip.go|M +4/−1|NewTransport|改 eee84c384 ≈e58fda600|FIX-04 同路径|
|646 0964977b7|dns/transport/fakeip/store.go|M +13/−6|NewStore,Close,Lookup|改 e13e6ce67|FIX-04 同路径|
|646 0964977b7|experimental/cachefile/fakeip.go|M +4/−2|FakeIPStore|改 e13e6ce67|JJB-ARCH-07 同路径|
|646 0964977b7|experimental/clashapi/cache.go|M +6/−3|cacheRouter|同 eee84c384 ≈e58fda600|同路径|
|647 cb3b7a7c4|common/badtls/read_wait.go|M +1/−1|WaitReadBuffer|同 eee84c384 ≈e58fda600|同路径|
|647 cb3b7a7c4|common/ktls/ktls.go|M +6/−0|HandleSyscallReadError|同 eee84c384 ≈e58fda600|同路径|
|647 cb3b7a7c4|common/ktls/ktls_read_wait.go|M +7/−1|WaitReadBuffer|同 eee84c384 ≈e58fda600|同路径|
|649 ef3c5a4f0|common/listener/listener.go|M +22/−8|Start,Close,followBindInterface|同 eee84c384 ≈e58fda600|同路径|
|649 ef3c5a4f0|common/listener/listener_udp.go|M +1/−1|loopUDPOut|改 eee84c384 ≈1831b0e29|同路径|
|651 66502b620|dns/transport/local/local.go|M +22/−4|NewTransport,PreferredDomain,useSystemResolver,ExchangeAsync|改 eee84c384 ≈1831b0e29|FIX-04 同路径|
|651 66502b620|dns/transport/local/local_darwin.go|M +14/−5|reset,exchangeAsync,appendResponderHeader,buildQueryRequest|改 eee84c384 ≈e58fda600|FIX-04 同路径|
|651 66502b620|dns/transport/local/local_resolved_linux.go|M +17/−8|checkResolved,equal,createResolvedServerSet,shouldUpdateResolvedServerSet|改 eee84c384 ≈6c1b8b3bc|FIX-04 同路径|
|651 66502b620|dns/transport/local/systemconfig/config.go|M +5/−1|defaultSearch|改 eee84c384 ≈e58fda600|FIX-04 同路径|
|651 66502b620|dns/transport/local/systemconfig/source_darwin.go|D +0/−106|NewSource,Configuration,Reset,Close,defaultInterfaceIndex…|离 eee84c384 ≈1831b0e29|FIX-04 同路径|
|651 66502b620|dns/transport/local/systemconfig/source_resolv.go|M +1/−1||改 eee84c384 ≈e58fda600|FIX-04 同路径|
|651 66502b620|dns/transport/local/systemconfig/source_windows.go|M +4/−1|Configuration|改 eee84c384 ≈e58fda600|FIX-04 同路径|
|651 66502b620|experimental/libbox/monitor.go|M +3/−68|updateDefaultInterface,updateDNSServers,readDNSServers|改 eee84c384 ≈e58fda600|MEM-07 同路径|
|652 298d6b7e3|dns/transport/dhcp/dhcp.go|M +18/−28|Reset,Exchange,fetch,updateServersLocked,interfaceUpdated…|改 eee84c384 ≈1831b0e29|FIX-04 同路径|
|653 eacdf91f1|dns/client.go|M +4/−20|beginExchange,questionCache,applyResponseOptions,backgroundRefreshDNS|改 eee84c384 ≈6c1b8b3bc|JJB-ARCH-05 同路径|
|653 eacdf91f1|dns/client_truncate.go|M +4/−3|TruncateDNSMessage|同 eee84c384 ≈e58fda600|JJB-ARCH-05 同路径|
|653 eacdf91f1|protocol/dns/handle.go|M +5/−4|writeStreamResponse|改 3d071e6e4|JJB-ARCH-05 同路径|
|653 eacdf91f1|protocol/tailscale/endpoint.go|M +1/−1|HandlePeerDNSQuery|改 eee84c384|FIX-08 同路径|
|654 7dc9c39a2|protocol/tun/inbound.go|M +34/−11|NewInbound,JudgeFlow,isDNSHijackDestination,NewConnectionEx,NewPacketConnectionEx…|改 eee84c384 ≈1831b0e29|ARCH-02 同路径|
|658 1bc8801ab|transport/v2rayhttp/force_close_go127.go|M +1/−1||离 eee84c384 ≈e58fda600|同路径|
|659 b126cbe02|transport/v2raygrpclite/conn.go|M +24/−13|newLateGunConn,FrontHeadroom|改 eee84c384 ≈e58fda600|同路径|
|659 b126cbe02|transport/v2rayhttp/conn.go|M +21/−11|NewLateHTTPConn,Write|改 46acf6141|同路径|
|660 46acf6141|transport/v2rayhttp/conn.go|M +1/−1|Write|改 eee84c384|同路径|
|661 5ac9b57f2|protocol/http/inbound.go|M +4/−1|NewConnection|改 eee84c384 ≈1831b0e29|FIX-06 同路径|
|661 5ac9b57f2|protocol/mixed/inbound.go|M +16/−5|Start,newConnection|改 eee84c384 ≈1831b0e29|同路径|
|662 9d5f44236|transport/v2raywebsocket/conn.go|M +3/−7|Close,Read|改 19478a1bf|同路径|
|663 19478a1bf|transport/v2raywebsocket/conn.go|M +23/−2|WriteBuffer,Upstream,LazyHeadroom,FrontHeadroom,RearHeadroom…|改 27c872d81|同路径|
|663 19478a1bf|transport/v2raywebsocket/writer.go|M +3/−1|WriteBuffer|同 eee84c384 ≈e58fda600|同路径|
|664 27c872d81|transport/v2rayhttpupgrade/client.go|M +16/−2|NewClient,DialContext|改 eee84c384 ≈6c1b8b3bc|同路径|
|664 27c872d81|transport/v2raywebsocket/client.go|M +11/−13|DialContext,upgrade|改 eee84c384 ≈e58fda600|同路径|
|664 27c872d81|transport/v2raywebsocket/conn.go|M +5/−8|writeRequest|改 eee84c384|同路径|
|665 c7f675a68|protocol/shadowtls/outbound.go|M +7/−1|NewOutbound|同 eee84c384|同路径|
|666 8a1ddcebd|protocol/http/outbound.go|M +7/−6|NewOutbound|改 eee84c384 ≈1831b0e29|FIX-06 同路径|
|666 8a1ddcebd|protocol/socks/outbound.go|M +3/−1|NewOutbound|改 eee84c384|同路径|
|669 d31a43ff3|service/oomkiller/timer.go|M +29/−10|poll,resetDue,nextState,logDetails,nextPressureState|改 eee84c384 ≈e58fda600|同路径|
|670 ef408a1e1|protocol/trojan/outbound.go|M +3/−1|NewOutbound|同 eee84c384|同路径|
|670 ef408a1e1|protocol/vless/outbound.go|M +3/−1|NewOutbound|改 eee84c384|同路径|
|671 d17f68f62|common/stun/stun.go|M +13/−11|parseMappedAddress,roundTrip,Run,detectNATMapping|改 eee84c384 ≈e58fda600|同路径|
|672 101165978|common/tls/acme.go|M +15/−18|GetCertificate,startACME,GetACMENextProtos|同 eee84c384 ≈e58fda600|LXPORT-04 同路径|
|672 101165978|common/tls/acme_stub.go|M +2/−4|startACME|同 eee84c384 ≈e58fda600|LXPORT-04 同路径|
|672 101165978|common/tls/std_server.go|M +19/−61|NextProtos,SetNextProtos,SetHandshakeTimeout,hasACMEALPN,Start…|改 eee84c384 ≈e58fda600|LXPORT-04 同路径|
|673 b384461e8|protocol/shadowsocks/inbound_multi.go|M +31/−50|newMultiInbound,SetTracker,userName,NewPacket,newConnection|改 eee84c384 ≈e58fda600|同路径|
|674 25a5e2952|protocol/cloudflare/inbound.go|M +2/−4|NewInbound|改 0b70cbeb5|同路径|
|674 25a5e2952|protocol/cloudflare/resolver.go|M +28/−4|newRouterResolver,LookupSRV,LookupTXT|同 eee84c384 ≈e58fda600|同路径|
|675 0b70cbeb5|protocol/cloudflare/inbound.go|M +4/−10|routeContext,DialContext,ListenPacket|改 eee84c384|同路径|
|676 241af4fac|protocol/tailscale/dns_transport.go|M +30/−4|exchangeOnce,lookupHosts,lookupViaHost|改 eee84c384|FIX-08 同路径|
|677 0c4e55ab8|protocol/tor/outbound.go|M +27/−16|Start,configure,start,recvLoop|改 fe485b5d2|同路径|
|678 fe485b5d2|protocol/tor/outbound.go|M +1/−1|Start,WithoutCancel|同 eee84c384|同路径|
|679 6df127451|transport/wireguard/client_bind.go|M +10/−23|NewClientBind,connect,receive,Close,Send…|离 fe7d9661e|ARCH-01/FIX-01 同路径|
|680 fe7d9661e|transport/wireguard/client_bind.go|M +10/−23|NewClientBind,connect|离 eee84c384|ARCH-01/FIX-01 同路径|
|680 fe7d9661e|transport/wireguard/endpoint.go|M +3/−5|Start|离 eee84c384|ARCH-01/FIX-01 同路径|
|681 ce2448e1a|transport/wireguard/device_stack_gonet.go|M +0/−5|DialTCPWithBind|离 eee84c384 ≈1831b0e29|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|682 59069b337|common/dialer/default.go|M +6/−2|DialParallelNetwork,ListenSerialNetworkPacket|改 eee84c384|同路径|
|682 59069b337|common/dialer/default_parallel_interface.go|M +1/−1|dialParallelInterfaceFastFallback|改 eee84c384|同路径|
|682 59069b337|common/dialer/default_parallel_network.go|D +0/−38|DialSerialNetwork,ListenSerialNetworkPacket|离 eee84c384|同路径|
|682 59069b337|common/dialer/resolve.go|M +12/−1|DialParallelNetwork|改 eee84c384|同路径|
|682 59069b337|protocol/direct/outbound.go|M +3/−3|WritePackets,DialParallel,DialParallelNetwork|改 eee84c384|同路径|
|682 59069b337|route/conn.go|M +15/−6|NewConnection,NewPacketConnection|改 46af2314f|MEM-05 同路径|
|682 59069b337|route/route.go|M +0/−6||改 eee84c384 ≈1831b0e29|JJB-ARCH-03 同路径|
|683 46af2314f|route/conn.go|M +62/−41|NewConnection,deleteURLTestHistory,finishConnectionCopy,connectionCopy,kickWriteHandshake|改 eee84c384|MEM-05 同路径|
|686 43a6cf39f|route/network_environment_linux.go|M +1/−7|systemGateways|同 eee84c384 ≈e58fda600|JJB-ARCH-03 同路径|
|687 d90278cd5|route/rule/rule_abstract.go|M +2/−8|matchInner|同 eee84c384 ≈e58fda600|JJB-ARCH-03 同路径|
|688 adf73b68c|route/process_cache.go|M +1/−1|findProcessInfoCached|改 eee84c384 ≈e58fda600|JJB-ARCH-03 同路径|
|688 adf73b68c|route/router.go|M +48/−35|NewRouter,Initialize,Start,AppendTracker,updateRuleSetNeedFindProcess|改 9e0a6a393|JJB-ARCH-03 同路径|
|689 b3548ad89|protocol/redirect/tproxy.go|M +41/−13|preparePacketConnection,cachedConn,listenPacket,WritePacket,close|改 eee84c384 ≈e58fda600|同路径|
|690 e13e6ce67|adapter/fakeip.go|M +1/−1|FakeIPReserve|改 eee84c384 ≈1831b0e29|同路径|
|690 e13e6ce67|constant/timeout.go|M +14/−15||改 eee84c384 ≈1831b0e29|同路径|
|690 e13e6ce67|dns/transport/fakeip/memory.go|M +2/−1|FakeIPSaveMetadata,FakeIPSaveMetadataAsync,FakeIPReserve|改 eee84c384 ≈1831b0e29|FIX-04 同路径|
|690 e13e6ce67|dns/transport/fakeip/store.go|M +105/−62|newAddressPool,broadcastAddress,next,resetReservation,Start…|改 eee84c384|FIX-04 同路径|
|690 e13e6ce67|experimental/cachefile/cache.go|M +0/−3||改 ea36cc889|JJB-ARCH-07 同路径|
|690 e13e6ce67|experimental/cachefile/fakeip.go|M +65/−27|FakeIPMetadata,FakeIPReserve,FakeIPSaveMetadataAsync,putFakeIPMetadata,deleteFakeIPRange|改 eee84c384|JJB-ARCH-07 同路径|
|691 b64a231dc|dns/transport/mdns/mdns.go|M +34/−36|Exchange,exchangeTarget,fetchInterfaces|同 eee84c384 ≈e58fda600|FIX-04 同路径|
|692 3d071e6e4|dns/transport/multiplexer.go|M +4/−1|exchangeAsync|改 eee84c384|FIX-04 同路径|
|692 3d071e6e4|protocol/dns/handle.go|M +43/−28|HandleStreamDNSRequest,NewDNSConnection,writeStreamResponse,NewDNSPacketConnection,newDNSPacketConnection|改 eee84c384|JJB-ARCH-05 同路径|
|692 3d071e6e4|protocol/dns/outbound.go|M +4/−12|ListenPacket|改 eee84c384|JJB-ARCH-05 同路径|
|692 3d071e6e4|route/dns.go|M +4/−13|NewDNSConnection,IsClosedOrCanceled|改 88920c9fb|JJB-ARCH-03 同路径|
|692 3d071e6e4|service/resolved/service.go|M +1/−10|NewConnection|改 eee84c384|同路径|
|693 61c94949c|dns/transport/tcp.go|M +3/−3|ReadMessage,WriteMessage|改 eee84c384 ≈e58fda600|FIX-04 同路径|
|694 ea36cc889|experimental/cachefile/cache.go|M +35/−20|Start,start,database,view,batch…|改 eee84c384|JJB-ARCH-07 同路径|
|695 88920c9fb|route/dns.go|M +4/−3|hijackDNSStream|同 eee84c384|JJB-ARCH-03 同路径|
|696 9e0a6a393|adapter/outbound/manager.go|M +34/−35|NewManager,Initialize,Start|改 eee84c384|同路径|
|696 9e0a6a393|box.go|M +16/−9|New|改 4d6bcb1a5|JJB-ARCH-00 同路径|
|696 9e0a6a393|route/router.go|M +19/−1|Initialize,ValidateRuleActions|改 4d6bcb1a5|JJB-ARCH-03 同路径|
|697 4d6bcb1a5|box.go|M +16/−13|New|改 eee84c384|JJB-ARCH-00 同路径|
|697 4d6bcb1a5|dns/router.go|M +7/−11|buildRules,validateLegacyDNSModeDisabledRules,validateEvaluateFakeIPRules,validateRuleActionServers|改 eee84c384|JJB-ARCH-05 同路径|
|697 4d6bcb1a5|dns/transport_manager.go|M +31/−34|NewTransportManager,Initialize,Start,sortTransports|同 eee84c384|FIX-04 同路径|
|697 4d6bcb1a5|route/router.go|M +8/−1|Initialize,ValidateRuleActions|改 eee84c384|JJB-ARCH-03 同路径|
|698 5eaf5d89e|service/powerreport/sysstats_darwin.go|M +3/−1|readClocks|同 eee84c384 ≈e58fda600|同路径|
|700 b1daa1ce0|protocol/bridge/netfilter_linux.go|M +20/−13|enableBridgeForwarding|改 eee84c384 ≈e58fda600|同路径|
|702 eee84c384|adapter/dns.go|M +1/−0||改 1831b0e29 ≈6c1b8b3bc|同路径|
|702 eee84c384|adapter/endpoint.go|M +1/−0|IsEndpoint|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|adapter/endpoint/adapter.go|M +3/−0|Dependencies,IsEndpoint|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|adapter/fakeip.go|M +1/−1|FakeIPReserve|改 1831b0e29 ≈1831b0e29|同路径|
|702 eee84c384|adapter/outbound.go|M +1/−1|References|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|adapter/outbound/manager.go|M +62/−66|NewManager,Initialize,Start,startOutbounds,sortOutbounds|改 1831b0e29 ≈1831b0e29|同路径|
|702 eee84c384|box.go|M +32/−22|New|改 1831b0e29 ≈6c1b8b3bc|JJB-ARCH-00 同路径|
|702 eee84c384|common/badtls/read_wait.go|M +1/−1|WaitReadBuffer|同 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|common/certificate/store_darwin.go|M +4/−1|newAppleAnchors|同 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|common/dialer/default.go|M +54/−23|NewDefault,DialContext,isLinkScoped,DialParallelInterface,DialParallelNetwork…|改 1831b0e29 ≈6c1b8b3bc|同路径|
|702 eee84c384|common/dialer/default_parallel_interface.go|M +41/−11|dialParallelInterface,dialParallelInterfaceFastFallback,dialInterface,DialContext,ListenPacket|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|common/dialer/default_parallel_network.go|D +0/−161|DialSerialNetwork,DialParallelNetwork,ListenSerialNetworkPacket|离 1831b0e29 ≈1831b0e29|同路径|
|702 eee84c384|common/dialer/dialer.go|M +5/−8|NewDNSQueryOptions,domainResolveQueryOptions|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|common/dialer/resolve.go|M +42/−42|NewResolveDialer,Upstream,DialParallelInterface,DialContext,DialParallelNetwork…|改 1831b0e29 ≈6c1b8b3bc|同路径|
|702 eee84c384|common/httpclient/client.go|M +6/−0|NewTransport|改 1831b0e29 ≈e58fda600|ARCH-06 同路径|
|702 eee84c384|common/httpclient/helpers.go|M +3/−17|dialTLS,requestAuthority,buildSTDTLSConfig,prepareTLSConfig|改 1831b0e29 ≈1831b0e29|ARCH-06 同路径|
|702 eee84c384|common/httpclient/http3_transport.go|M +9/−10|newHTTP3RoundTripper|改 1831b0e29 ≈1831b0e29|ARCH-06 同路径|
|702 eee84c384|common/httpclient/managed_transport.go|M +1/−0||改 1831b0e29 ≈e58fda600|ARCH-06 同路径|
|702 eee84c384|common/httpclient/manager.go|M +10/−4|close,References|同 1831b0e29 ≈e58fda600|ARCH-06 同路径|
|702 eee84c384|common/ktls/ktls.go|M +6/−0|HandleSyscallReadError|同 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|common/ktls/ktls_read_wait.go|M +7/−1|WaitReadBuffer|同 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|common/listener/listener.go|M +22/−8|Start,Close,followBindInterface|同 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|common/listener/listener_udp.go|M +1/−1|loopUDPOut|改 1831b0e29 ≈1831b0e29|同路径|
|702 eee84c384|common/sniff/quic.go|M +2/−1|ParseSocksaddrHostPort,Contains|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|common/sniff/tls.go|M +4/−1|TLSClientHello|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|common/stun/stun.go|M +13/−11|parseMappedAddress,roundTrip,Run,detectNATMapping|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|common/tls/acme.go|M +15/−18|GetCertificate,startACME,GetACMENextProtos|同 1831b0e29 ≈e58fda600|LXPORT-04 同路径|
|702 eee84c384|common/tls/acme_stub.go|M +2/−4|startACME|同 1831b0e29 ≈e58fda600|LXPORT-04 同路径|
|702 eee84c384|common/tls/client.go|M +23/−12|ListenPacket,dialContext|改 1831b0e29 ≈1831b0e29|LXPORT-04 同路径|
|702 eee84c384|common/tls/ech.go|M +109/−56|parseECHClientConfig,parseECHKeys,ClientHandshake,fetchAndHandshake,handshakeConfig…|改 1831b0e29 ≈6c1b8b3bc|LXPORT-04 同路径|
|702 eee84c384|common/tls/ech_quic.go|M +2/−5|createHTTP3Transport|改 1831b0e29 ≈e58fda600|LXPORT-04 common/tls/utls_client.go|
|702 eee84c384|common/tls/std_client.go|M +3/−0|verifyConnection|改 1831b0e29 ≈1831b0e29|LXPORT-04 同路径|
|702 eee84c384|common/tls/std_server.go|M +23/−61|NextProtos,SetNextProtos,SetHandshakeTimeout,hasACMEALPN,Start…|改 1831b0e29 ≈1831b0e29|LXPORT-04 同路径|
|702 eee84c384|common/tls/utls_client.go|M +11/−1|ConnectionState,HandshakeContext|改 1831b0e29 ≈6c1b8b3bc|LXPORT-04 同路径|
|702 eee84c384|common/urltest/urltest.go|M +10/−0|StoreURLTestHistory,UpdateURLTestHistory|改 1831b0e29 ≈1831b0e29|同路径|
|702 eee84c384|constant/timeout.go|M +14/−15||改 1831b0e29 ≈1831b0e29|同路径|
|702 eee84c384|dns/client.go|M +4/−20|beginExchange,questionCache,applyResponseOptions,backgroundRefreshDNS|改 1831b0e29 ≈6c1b8b3bc|JJB-ARCH-05 同路径|
|702 eee84c384|dns/client_truncate.go|M +4/−3|TruncateDNSMessage|同 1831b0e29 ≈e58fda600|JJB-ARCH-05 同路径|
|702 eee84c384|dns/router.go|M +29/−21|buildRules,prepareExchange,recordReverseMapping,Exchange,ExchangeAsync…|改 1831b0e29 ≈6c1b8b3bc|JJB-ARCH-05 同路径|
|702 eee84c384|dns/transport/dhcp/dhcp.go|M +18/−28|Reset,Exchange,fetch,updateServersLocked,interfaceUpdated…|改 1831b0e29 ≈1831b0e29|FIX-04 同路径|
|702 eee84c384|dns/transport/fakeip/fakeip.go|M +4/−1|NewTransport|改 1831b0e29 ≈e58fda600|FIX-04 同路径|
|702 eee84c384|dns/transport/fakeip/memory.go|M +2/−1|FakeIPSaveMetadata,FakeIPSaveMetadataAsync,FakeIPReserve|改 1831b0e29 ≈1831b0e29|FIX-04 同路径|
|702 eee84c384|dns/transport/fakeip/store.go|M +112/−62|NewStore,newAddressPool,broadcastAddress,next,resetReservation…|改 1831b0e29 ≈1831b0e29|FIX-04 同路径|
|702 eee84c384|dns/transport/fakeip/store_lx.go|M +6/−6|LxStateOf,lxNoteCreate|同 1831b0e29 ≈6c1b8b3bc|FIX-04 dns/transport/multiplexer.go|
|702 eee84c384|dns/transport/local/local.go|M +22/−4|NewTransport,PreferredDomain,useSystemResolver,ExchangeAsync|改 1831b0e29 ≈1831b0e29|FIX-04 同路径|
|702 eee84c384|dns/transport/local/local_darwin.go|M +14/−5|reset,exchangeAsync,appendResponderHeader,buildQueryRequest|改 1831b0e29 ≈e58fda600|FIX-04 同路径|
|702 eee84c384|dns/transport/local/local_resolved_linux.go|M +17/−8|checkResolved,equal,createResolvedServerSet,shouldUpdateResolvedServerSet|改 1831b0e29 ≈6c1b8b3bc|FIX-04 同路径|
|702 eee84c384|dns/transport/local/systemconfig/config.go|M +5/−1|defaultSearch|改 1831b0e29 ≈e58fda600|FIX-04 同路径|
|702 eee84c384|dns/transport/local/systemconfig/source_darwin.go|D +0/−106|NewSource,Configuration,Reset,Close,defaultInterfaceIndex…|离 1831b0e29 ≈1831b0e29|FIX-04 同路径|
|702 eee84c384|dns/transport/local/systemconfig/source_resolv.go|M +1/−1||改 1831b0e29 ≈e58fda600|FIX-04 同路径|
|702 eee84c384|dns/transport/local/systemconfig/source_windows.go|M +4/−1|Configuration|改 1831b0e29 ≈e58fda600|FIX-04 同路径|
|702 eee84c384|dns/transport/mdns/mdns.go|M +34/−36|Exchange,exchangeTarget,fetchInterfaces|同 1831b0e29 ≈e58fda600|FIX-04 同路径|
|702 eee84c384|dns/transport/multiplexer.go|M +1/−4|exchangeAsync|改 1831b0e29 ≈e58fda600|FIX-04 同路径|
|702 eee84c384|dns/transport/quic/http3.go|M +16/−5|NewHTTP3,newTransport|改 1831b0e29 ≈6c1b8b3bc|FIX-04 同路径|
|702 eee84c384|dns/transport/quic/quic.go|M +7/−1|NewQUIC,Exchange|改 1831b0e29 ≈e58fda600|FIX-04 同路径|
|702 eee84c384|dns/transport/tcp.go|M +3/−3|ReadMessage,WriteMessage|改 1831b0e29 ≈e58fda600|FIX-04 同路径|
|702 eee84c384|dns/transport_adapter.go|M +2/−2|Dependencies,References|改 1831b0e29 ≈6c1b8b3bc|FIX-04 同路径|
|702 eee84c384|dns/transport_manager.go|M +50/−55|NewTransportManager,Initialize,Start,startTransports,sortTransports|同 1831b0e29 ≈e58fda600|FIX-04 同路径|
|702 eee84c384|experimental/cachefile/cache.go|M +31/−23|Start,start,view,batch,update…|改 1831b0e29 ≈1831b0e29|JJB-ARCH-07 同路径|
|702 eee84c384|experimental/cachefile/fakeip.go|M +69/−31|FakeIPMetadata,FakeIPReserve,FakeIPSaveMetadataAsync,putFakeIPMetadata,deleteFakeIPRange…|改 1831b0e29 ≈1831b0e29|JJB-ARCH-07 同路径|
|702 eee84c384|experimental/cachefile/release_lx.go|M +10/−51|isReleased,Release,flushPendingFakeIPMetadata,seedFakeIPMetadata,clearPendingFakeIPMetadata|改 1831b0e29 ≈1831b0e29|JJB-ARCH-07 experimental/cachefile/cache.go|
|702 eee84c384|experimental/clashapi/cache.go|M +6/−3|cacheRouter|同 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|experimental/clashapi/dns.go|M +1/−1|queryDNS|同 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|experimental/libbox/monitor.go|M +3/−68|updateDefaultInterface,updateDNSServers,readDNSServers|改 1831b0e29 ≈e58fda600|MEM-07 同路径|
|702 eee84c384|option/rule_action.go|M +2/−2||改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|protocol/bridge/netfilter_linux.go|M +20/−13|enableBridgeForwarding|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|protocol/cloudflare/inbound.go|M +21/−21|NewInbound,routeContext,DialContext,ListenPacket,RouteICMPFlow…|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|protocol/cloudflare/resolver.go|M +28/−4|newRouterResolver,LookupSRV,LookupTXT|同 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|protocol/direct/outbound.go|M +13/−13|NewOutbound,WritePackets,DialParallel,DialParallelNetwork,ListenSerialNetworkPacket|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|protocol/dns/handle.go|M +48/−32|HandleStreamDNSRequest,NewDNSConnection,writeStreamResponse,NewDNSPacketConnection,newDNSPacketConnection|改 1831b0e29 ≈e58fda600|JJB-ARCH-05 同路径|
|702 eee84c384|protocol/dns/outbound.go|M +4/−13|ListenPacket|改 1831b0e29 ≈e58fda600|JJB-ARCH-05 同路径|
|702 eee84c384|protocol/dns/stream_write_lock_lx.go|D +0/−30|NewSerialWriteConn,Write,Upstream|离 1831b0e29 ≈6c1b8b3bc|JJB-ARCH-05 dns/router.go|
|702 eee84c384|protocol/group/conntest_lx.go|M +8/−13|penaltyResetOnDial,deleteHistoryOnDialError|改 1831b0e29 ≈1831b0e29|JJB-ARCH-03 protocol/group/selector.go|
|702 eee84c384|protocol/group/selector.go|M +3/−3|AttachConnection,References|改 1831b0e29 ≈1831b0e29|JJB-ARCH-03 同路径|
|702 eee84c384|protocol/group/urltest.go|M +82/−55|Selected,AttachConnection,References,CheckOutbounds,DialContext…|改 7cb0ec319|JJB-ARCH-03 同路径|
|702 eee84c384|protocol/group/urltest_failover_lx.go|M +3/−1|failoverCheck|离 1831b0e29 ≈1831b0e29|JJB-ARCH-03 protocol/group/selector.go|
|702 eee84c384|protocol/group/urltest_hooks_lx.go|M +6/−8|listenFailedLx,afterTestLx|改 7cb0ec319|JJB-ARCH-03 protocol/group/selector.go|
|702 eee84c384|protocol/group/urltest_penalty_lx.go|M +5/−13|pickForDialNode|改 1831b0e29 ≈1831b0e29|JJB-ARCH-03 protocol/group/selector.go|
|702 eee84c384|protocol/group/urltest_selected_lx.go|M +6/−14|Load,Store,path|改 1831b0e29 ≈6c1b8b3bc|JJB-ARCH-03 protocol/group/selector.go|
|702 eee84c384|protocol/http/inbound.go|M +4/−1|NewConnection|改 1831b0e29 ≈1831b0e29|FIX-06 同路径|
|702 eee84c384|protocol/http/outbound.go|M +7/−6|NewOutbound|改 1831b0e29 ≈1831b0e29|FIX-06 同路径|
|702 eee84c384|protocol/mixed/inbound.go|M +16/−5|Start,newConnection|改 1831b0e29 ≈1831b0e29|同路径|
|702 eee84c384|protocol/naive/outbound.go|M +97/−25|RegisterOutbound,NewOutbound,DialContext,InterfaceUpdated,SetKeepIdleConnections…|改 1831b0e29 ≈6c1b8b3bc|同路径|
|702 eee84c384|protocol/openconnect/client.go|M +4/−4|readLoop|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|protocol/openconnect/dns_transport.go|M +4/−0|updateConfiguration,References|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|protocol/openvpn/client.go|M +4/−4|readLoop|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|protocol/openvpn/dns_transport.go|M +4/−0|createResolver,References|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|protocol/openvpn/server.go|M +4/−2|readLoop|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|protocol/redirect/tproxy.go|M +41/−13|preparePacketConnection,cachedConn,listenPacket,WritePacket,close|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|protocol/shadowsocks/inbound_multi.go|M +31/−50|newMultiInbound,SetTracker,userName,NewPacket,newConnection|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|protocol/shadowtls/inbound.go|M +2/−2|NewConnectionEx,References|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|protocol/shadowtls/outbound.go|M +16/−5|NewOutbound|改 1831b0e29 ≈1831b0e29|同路径|
|702 eee84c384|protocol/socks/outbound.go|M +3/−11|NewOutbound,DialContext,ListenPacket|改 1831b0e29 ≈1831b0e29|同路径|
|702 eee84c384|protocol/tailscale/certificate_provider.go|M +8/−1|RegisterCertificateProvider,NewCertificateProvider,References|改 1831b0e29 ≈e58fda600|FIX-08 同路径|
|702 eee84c384|protocol/tailscale/dns_transport.go|M +34/−4|Start,References,exchangeOnce,lookupHosts,lookupViaHost|改 1831b0e29 ≈e58fda600|FIX-08 同路径|
|702 eee84c384|protocol/tailscale/endpoint.go|M +4/−4|NewEndpoint,References,HandlePeerDNSQuery|改 1831b0e29 ≈6c1b8b3bc|FIX-08 同路径|
|702 eee84c384|protocol/tor/outbound.go|M +28/−17|Start,configure,start,recvLoop|同 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|protocol/trojan/inbound.go|M +2/−2|NewConnectionEx,References|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|protocol/trojan/outbound.go|M +0/−5|NewOutbound|同 1831b0e29 ≈6c1b8b3bc|同路径|
|702 eee84c384|protocol/tun/inbound.go|M +34/−11|NewInbound,JudgeFlow,isDNSHijackDestination,NewConnectionEx,NewPacketConnectionEx…|改 1831b0e29 ≈1831b0e29|ARCH-02 同路径|
|702 eee84c384|protocol/vless/inbound.go|M +2/−2|NewConnectionEx,References|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|protocol/vless/outbound.go|M +0/−5|NewOutbound|改 1831b0e29 ≈6c1b8b3bc|同路径|
|702 eee84c384|protocol/wireguard/endpoint.go|M +3/−3|DetachReturn,NewConnectionEx,NewPacketConnectionEx|改 1831b0e29 ≈e58fda600|ARCH-01/FIX-01 同路径|
|702 eee84c384|route/conn.go|M +96/−67|Start,NewConnection,NewPacketConnection,deleteURLTestHistory,finishConnectionCopy…|改 7cb0ec319|MEM-05 同路径|
|702 eee84c384|route/dns.go|M +5/−14|NewDNSConnection,IsClosedOrCanceled,Close|改 1831b0e29 ≈6c1b8b3bc|JJB-ARCH-03 同路径|
|702 eee84c384|route/flow_tracker.go|M +5/−0|Close,FlowEstablished|改 1831b0e29 ≈e58fda600|JJB-ARCH-03 同路径|
|702 eee84c384|route/network_environment_linux.go|M +1/−7|systemGateways|同 1831b0e29 ≈e58fda600|JJB-ARCH-03 同路径|
|702 eee84c384|route/process_cache.go|M +1/−1|findProcessInfoCached|改 1831b0e29 ≈e58fda600|JJB-ARCH-03 同路径|
|702 eee84c384|route/reference.go|M +55/−41|NewReferenceManager,appendDomainResolver,domainResolverServer,update|改 1831b0e29 ≈1831b0e29|ARCH-05 同路径|
|702 eee84c384|route/reference_rule.go|M +25/−1|evaluateDNSRule,collectRulePreferredBy,collectDNSRulePreferredBy,collectRuleReferences,collectDNSRuleReferences|改 1831b0e29 ≈1831b0e29|ARCH-05 同路径|
|702 eee84c384|route/route.go|M +0/−6||改 1831b0e29 ≈1831b0e29|JJB-ARCH-03 同路径|
|702 eee84c384|route/router.go|M +73/−37|NewRouter,Initialize,ValidateRuleActions,Start,AppendTracker…|改 1831b0e29 ≈1831b0e29|JJB-ARCH-03 同路径|
|702 eee84c384|route/rule/rule_abstract.go|M +2/−8|matchInner|同 1831b0e29 ≈e58fda600|JJB-ARCH-03 同路径|
|702 eee84c384|route/rule/rule_item_rule_set.go|M +11/−4|NewRuleSetItem|同 1831b0e29 ≈e58fda600|JJB-ARCH-03 同路径|
|702 eee84c384|service/ccm/service.go|M +3/−3|handleResponseWithTracking,References|离 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|service/derp/service.go|M +32/−12|startMeshWithHost,loopSTUNPacket,References|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|service/ocm/service.go|M +3/−3|startWebSocketShutdown,References|离 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|service/oomkiller/runtime_limit_lx.go|M +16/−1|nextStateRuntimeLimit,resetDueRuntimeLimit|改 1831b0e29 ≈6c1b8b3bc|未定位|
|702 eee84c384|service/oomkiller/timer.go|M +31/−10|poll,resetDue,nextState,logDetails,nextPressureState|改 1831b0e29 ≈1831b0e29|同路径|
|702 eee84c384|service/powerreport/sysstats_darwin.go|M +3/−1|readClocks|同 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|service/resolved/service.go|M +1/−11|NewConnection|改 1831b0e29 ≈6c1b8b3bc|同路径|
|702 eee84c384|service/usbip/client.go|M +3/−3|Start,References|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|transport/openconnect/device_system.go|M +32/−9|startLocked,UpdateConfiguration,writeBuffers,writePacket|离 1831b0e29 ≈1831b0e29|未定位|
|702 eee84c384|transport/openvpn/device_system.go|M +32/−9|startLocked,UpdateConfiguration,writeBuffers,writePacket|离 1831b0e29 ≈1831b0e29|未定位|
|702 eee84c384|transport/v2raygrpclite/conn.go|M +24/−13|newLateGunConn,FrontHeadroom|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|transport/v2rayhttp/conn.go|M +22/−12|NewLateHTTPConn,Write|改 1831b0e29 ≈1831b0e29|同路径|
|702 eee84c384|transport/v2rayhttp/force_close_go127.go|M +1/−1||离 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|transport/v2rayhttpupgrade/client.go|M +16/−2|NewClient,DialContext|改 1831b0e29 ≈6c1b8b3bc|同路径|
|702 eee84c384|transport/v2raywebsocket/client.go|M +11/−13|DialContext,upgrade|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|transport/v2raywebsocket/conn.go|M +31/−17|Close,Read,writeRequest,WriteBuffer,Upstream…|改 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|transport/v2raywebsocket/writer.go|M +3/−1|WriteBuffer|同 1831b0e29 ≈e58fda600|同路径|
|702 eee84c384|transport/wireguard/client_bind.go|M +14/−44|NewClientBind,connect,receive,Send,SetReservedForEndpoint…|离 1831b0e29 ≈6c1b8b3bc|ARCH-01/FIX-01 同路径|
|702 eee84c384|transport/wireguard/device_stack_gonet.go|M +0/−5|DialTCPWithBind|离 1831b0e29 ≈1831b0e29|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|702 eee84c384|transport/wireguard/device_system_stack.go|M +1/−1|writeStack|离 1831b0e29 ≈e58fda600|ARCH-01/FIX-01 同路径|
|702 eee84c384|transport/wireguard/endpoint.go|M +3/−5|Start|离 1831b0e29 ≈1831b0e29|ARCH-01/FIX-01 同路径|
|704 7cb0ec319|protocol/group/urltest.go|M +4/−1|CheckOutbounds,DialContext|改 1831b0e29|JJB-ARCH-03 同路径|
|704 7cb0ec319|protocol/group/urltest_hooks_lx.go|M +3/−2|afterTestLx|改 1831b0e29|JJB-ARCH-03 protocol/group/selector.go|
|704 7cb0ec319|protocol/group/urltest_rr_run_lx.go|M +1/−1||改 1831b0e29 ≈1831b0e29|JJB-ARCH-03 protocol/group/selector.go|
|704 7cb0ec319|route/conn.go|M +3/−3|NewConnection,NewPacketConnection|改 1831b0e29|MEM-05 同路径|
|704 7cb0ec319|route/conntest_lx.go|M +11/−0|resolveSelectorsLx,deleteURLTestHistoryLx|改 1831b0e29 ≈6c1b8b3bc|MEM-05 route/conn_halfclose.go|
|709 1831b0e29|adapter/dns.go|M +1/−0||改 6c1b8b3bc ≈6c1b8b3bc|同路径|
|709 1831b0e29|adapter/endpoint.go|M +1/−0|IsEndpoint|改 512c8cf9b ≈e58fda600|同路径|
|709 1831b0e29|adapter/endpoint/adapter.go|M +3/−0|Dependencies,IsEndpoint|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|adapter/fakeip.go|M +1/−1|FakeIPReserve|改 e58fda600 ≈eee84c384|同路径|
|709 1831b0e29|adapter/outbound.go|M +1/−1|References|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|adapter/outbound/manager.go|M +62/−66|NewManager,Initialize,Start,startOutbounds,sortOutbounds|改 19b3bd497 ≈eee84c384|同路径|
|709 1831b0e29|box.go|M +32/−22|New|改 6c1b8b3bc ≈6c1b8b3bc|JJB-ARCH-00 同路径|
|709 1831b0e29|common/badtls/read_wait.go|M +1/−1|WaitReadBuffer|同 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|common/certificate/store_darwin.go|M +4/−1|newAppleAnchors|同 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|common/dialer/default.go|M +54/−23|NewDefault,DialContext,isLinkScoped,DialParallelInterface,DialParallelNetwork…|改 6c1b8b3bc ≈6c1b8b3bc|同路径|
|709 1831b0e29|common/dialer/default_parallel_interface.go|M +41/−11|dialParallelInterface,dialParallelInterfaceFastFallback,dialInterface,DialContext,ListenPacket|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|common/dialer/default_parallel_network.go|D +0/−161|DialSerialNetwork,DialParallelNetwork,ListenSerialNetworkPacket|离 e58fda600 ≈eee84c384|同路径|
|709 1831b0e29|common/dialer/dialer.go|M +5/−8|NewDNSQueryOptions,domainResolveQueryOptions|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|common/dialer/resolve.go|M +42/−42|NewResolveDialer,Upstream,DialParallelInterface,DialContext,DialParallelNetwork…|改 6c1b8b3bc ≈6c1b8b3bc|同路径|
|709 1831b0e29|common/httpclient/client.go|M +6/−0|NewTransport|改 e58fda600 ≈e58fda600|ARCH-06 同路径|
|709 1831b0e29|common/httpclient/helpers.go|M +3/−17|dialTLS,requestAuthority,buildSTDTLSConfig,prepareTLSConfig|改 ea7b6f2f3 ≈eee84c384|ARCH-06 同路径|
|709 1831b0e29|common/httpclient/http3_transport.go|M +9/−10|newHTTP3RoundTripper|改 d2467461b ≈eee84c384|ARCH-06 同路径|
|709 1831b0e29|common/httpclient/managed_transport.go|M +1/−0||改 e58fda600 ≈e58fda600|ARCH-06 同路径|
|709 1831b0e29|common/httpclient/manager.go|M +10/−4|close,References|同 e58fda600 ≈e58fda600|ARCH-06 同路径|
|709 1831b0e29|common/ktls/ktls.go|M +6/−0|HandleSyscallReadError|同 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|common/ktls/ktls_read_wait.go|M +7/−1|WaitReadBuffer|同 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|common/listener/listener.go|M +22/−8|Start,Close,followBindInterface|同 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|common/listener/listener_udp.go|M +1/−1|loopUDPOut|改 839fefed2 ≈eee84c384|同路径|
|709 1831b0e29|common/sniff/quic.go|M +2/−1|ParseSocksaddrHostPort,Contains|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|common/sniff/tls.go|M +4/−1|TLSClientHello|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|common/stun/stun.go|M +13/−11|parseMappedAddress,roundTrip,Run,detectNATMapping|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|common/tls/acme.go|M +15/−18|GetCertificate,startACME,GetACMENextProtos|同 e58fda600 ≈e58fda600|LXPORT-04 同路径|
|709 1831b0e29|common/tls/acme_stub.go|M +2/−4|startACME|同 e58fda600 ≈e58fda600|LXPORT-04 同路径|
|709 1831b0e29|common/tls/client.go|M +23/−12|ListenPacket,dialContext|改 569da02eb ≈eee84c384|LXPORT-04 同路径|
|709 1831b0e29|common/tls/ech.go|M +109/−56|parseECHClientConfig,parseECHKeys,ClientHandshake,fetchAndHandshake,handshakeConfig…|改 6c1b8b3bc ≈6c1b8b3bc|LXPORT-04 同路径|
|709 1831b0e29|common/tls/ech_quic.go|M +2/−5|createHTTP3Transport|改 e58fda600 ≈e58fda600|LXPORT-04 common/tls/utls_client.go|
|709 1831b0e29|common/tls/std_client.go|M +3/−0|verifyConnection|改 b47e01092 ≈eee84c384|LXPORT-04 同路径|
|709 1831b0e29|common/tls/std_server.go|M +23/−61|NextProtos,SetNextProtos,SetHandshakeTimeout,hasACMEALPN,Start…|改 b47e01092 ≈eee84c384|LXPORT-04 同路径|
|709 1831b0e29|common/tls/utls_client.go|M +11/−1|ConnectionState,HandshakeContext|改 6c1b8b3bc ≈6c1b8b3bc|LXPORT-04 同路径|
|709 1831b0e29|common/urltest/urltest.go|M +10/−0|StoreURLTestHistory,UpdateURLTestHistory|改 6c1b8b3bc ≈eee84c384|同路径|
|709 1831b0e29|constant/timeout.go|M +14/−15||改 f78d3958c ≈eee84c384|同路径|
|709 1831b0e29|dns/client.go|M +4/−20|beginExchange,questionCache,applyResponseOptions,backgroundRefreshDNS|改 6c1b8b3bc ≈6c1b8b3bc|JJB-ARCH-05 同路径|
|709 1831b0e29|dns/client_truncate.go|M +4/−3|TruncateDNSMessage|同 e58fda600 ≈e58fda600|JJB-ARCH-05 同路径|
|709 1831b0e29|dns/router.go|M +29/−21|buildRules,prepareExchange,recordReverseMapping,Exchange,ExchangeAsync…|改 6c1b8b3bc ≈6c1b8b3bc|JJB-ARCH-05 同路径|
|709 1831b0e29|dns/transport/dhcp/dhcp.go|M +18/−28|Reset,Exchange,fetch,updateServersLocked,interfaceUpdated…|改 b62a84483 ≈eee84c384|FIX-04 同路径|
|709 1831b0e29|dns/transport/fakeip/fakeip.go|M +4/−1|NewTransport|改 e58fda600 ≈e58fda600|FIX-04 同路径|
|709 1831b0e29|dns/transport/fakeip/memory.go|M +2/−1|FakeIPSaveMetadata,FakeIPSaveMetadataAsync,FakeIPReserve|改 e58fda600 ≈eee84c384|FIX-04 同路径|
|709 1831b0e29|dns/transport/fakeip/store.go|M +112/−62|NewStore,newAddressPool,broadcastAddress,next,resetReservation…|改 e13830aa0 ≈eee84c384|FIX-04 同路径|
|709 1831b0e29|dns/transport/fakeip/store_lx.go|M +6/−6|LxStateOf,lxNoteCreate|同 6c1b8b3bc ≈6c1b8b3bc|FIX-04 dns/transport/multiplexer.go|
|709 1831b0e29|dns/transport/local/local.go|M +22/−4|NewTransport,PreferredDomain,useSystemResolver,ExchangeAsync|改 b62a84483 ≈eee84c384|FIX-04 同路径|
|709 1831b0e29|dns/transport/local/local_darwin.go|M +14/−5|reset,exchangeAsync,appendResponderHeader,buildQueryRequest|改 e58fda600 ≈e58fda600|FIX-04 同路径|
|709 1831b0e29|dns/transport/local/local_resolved_linux.go|M +17/−8|checkResolved,equal,createResolvedServerSet,shouldUpdateResolvedServerSet|改 6c1b8b3bc ≈6c1b8b3bc|FIX-04 同路径|
|709 1831b0e29|dns/transport/local/systemconfig/config.go|M +5/−1|defaultSearch|改 ac42c28a4 ≈e58fda600|FIX-04 同路径|
|709 1831b0e29|dns/transport/local/systemconfig/source_darwin.go|D +0/−106|NewSource,Configuration,Reset,Close,defaultInterfaceIndex…|离 e58fda600 ≈eee84c384|FIX-04 同路径|
|709 1831b0e29|dns/transport/local/systemconfig/source_resolv.go|M +1/−1||改 ac42c28a4 ≈e58fda600|FIX-04 同路径|
|709 1831b0e29|dns/transport/local/systemconfig/source_windows.go|M +4/−1|Configuration|改 ac42c28a4 ≈e58fda600|FIX-04 同路径|
|709 1831b0e29|dns/transport/mdns/mdns.go|M +34/−36|Exchange,exchangeTarget,fetchInterfaces|同 e58fda600 ≈e58fda600|FIX-04 同路径|
|709 1831b0e29|dns/transport/multiplexer.go|M +1/−4|exchangeAsync|改 e58fda600 ≈e58fda600|FIX-04 同路径|
|709 1831b0e29|dns/transport/quic/http3.go|M +16/−5|NewHTTP3,newTransport|改 6c1b8b3bc ≈6c1b8b3bc|FIX-04 同路径|
|709 1831b0e29|dns/transport/quic/quic.go|M +7/−1|NewQUIC,Exchange|改 e58fda600 ≈e58fda600|FIX-04 同路径|
|709 1831b0e29|dns/transport/tcp.go|M +3/−3|ReadMessage,WriteMessage|改 e58fda600 ≈e58fda600|FIX-04 同路径|
|709 1831b0e29|dns/transport_adapter.go|M +2/−2|Dependencies,References|改 6c1b8b3bc ≈6c1b8b3bc|FIX-04 同路径|
|709 1831b0e29|dns/transport_manager.go|M +50/−55|NewTransportManager,Initialize,Start,startTransports,sortTransports|同 e58fda600 ≈e58fda600|FIX-04 同路径|
|709 1831b0e29|experimental/cachefile/cache.go|M +31/−23|Start,start,view,batch,update…|改 e13830aa0 ≈eee84c384|JJB-ARCH-07 同路径|
|709 1831b0e29|experimental/cachefile/fakeip.go|M +69/−31|FakeIPMetadata,FakeIPReserve,FakeIPSaveMetadataAsync,putFakeIPMetadata,deleteFakeIPRange…|改 e13830aa0 ≈eee84c384|JJB-ARCH-07 同路径|
|709 1831b0e29|experimental/cachefile/release_lx.go|M +10/−51|isReleased,Release,flushPendingFakeIPMetadata,seedFakeIPMetadata,clearPendingFakeIPMetadata|改 6c1b8b3bc ≈eee84c384|JJB-ARCH-07 experimental/cachefile/cache.go|
|709 1831b0e29|experimental/clashapi/cache.go|M +6/−3|cacheRouter|同 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|experimental/clashapi/dns.go|M +1/−1|queryDNS|同 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|experimental/libbox/monitor.go|M +3/−68|updateDefaultInterface,updateDNSServers,readDNSServers|改 e58fda600 ≈e58fda600|MEM-07 同路径|
|709 1831b0e29|option/rule_action.go|M +2/−2||改 2d568e091 ≈e58fda600|同路径|
|709 1831b0e29|protocol/bridge/netfilter_linux.go|M +20/−13|enableBridgeForwarding|改 84bb48615 ≈e58fda600|同路径|
|709 1831b0e29|protocol/cloudflare/inbound.go|M +21/−21|NewInbound,routeContext,DialContext,ListenPacket,RouteICMPFlow…|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|protocol/cloudflare/resolver.go|M +28/−4|newRouterResolver,LookupSRV,LookupTXT|同 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|protocol/direct/outbound.go|M +13/−13|NewOutbound,WritePackets,DialParallel,DialParallelNetwork,ListenSerialNetworkPacket|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|protocol/dns/handle.go|M +48/−32|HandleStreamDNSRequest,NewDNSConnection,writeStreamResponse,NewDNSPacketConnection,newDNSPacketConnection|改 e58fda600 ≈e58fda600|JJB-ARCH-05 同路径|
|709 1831b0e29|protocol/dns/outbound.go|M +4/−13|ListenPacket|改 e58fda600 ≈e58fda600|JJB-ARCH-05 同路径|
|709 1831b0e29|protocol/dns/stream_write_lock_lx.go|D +0/−30|NewSerialWriteConn,Write,Upstream|离 6c1b8b3bc ≈6c1b8b3bc|JJB-ARCH-05 dns/router.go|
|709 1831b0e29|protocol/group/conntest_lx.go|M +8/−13|penaltyResetOnDial,deleteHistoryOnDialError|改 6c1b8b3bc ≈eee84c384|JJB-ARCH-03 protocol/group/selector.go|
|709 1831b0e29|protocol/group/selector.go|M +3/−3|AttachConnection,References|改 19b3bd497 ≈eee84c384|JJB-ARCH-03 同路径|
|709 1831b0e29|protocol/group/urltest.go|M +85/−55|Selected,AttachConnection,References,CheckOutbounds,DialContext…|改 6c1b8b3bc|JJB-ARCH-03 同路径|
|709 1831b0e29|protocol/group/urltest_failover_lx.go|M +3/−1|failoverCheck|离 6c1b8b3bc ≈eee84c384|JJB-ARCH-03 protocol/group/selector.go|
|709 1831b0e29|protocol/group/urltest_hooks_lx.go|M +9/−10|listenFailedLx,afterTestLx|改 cfa6f0454|JJB-ARCH-03 protocol/group/selector.go|
|709 1831b0e29|protocol/group/urltest_penalty_lx.go|M +5/−13|pickForDialNode|改 cfa6f0454 ≈eee84c384|JJB-ARCH-03 protocol/group/selector.go|
|709 1831b0e29|protocol/group/urltest_rr_run_lx.go|M +1/−1||改 6c1b8b3bc ≈7cb0ec319|JJB-ARCH-03 protocol/group/selector.go|
|709 1831b0e29|protocol/group/urltest_selected_lx.go|M +6/−14|Load,Store,path|改 6c1b8b3bc ≈6c1b8b3bc|JJB-ARCH-03 protocol/group/selector.go|
|709 1831b0e29|protocol/http/inbound.go|M +4/−1|NewConnection|改 d2467461b ≈eee84c384|FIX-06 同路径|
|709 1831b0e29|protocol/http/outbound.go|M +7/−6|NewOutbound|改 790e53bb4 ≈eee84c384|FIX-06 同路径|
|709 1831b0e29|protocol/mixed/inbound.go|M +16/−5|Start,newConnection|改 d2467461b ≈eee84c384|同路径|
|709 1831b0e29|protocol/naive/outbound.go|M +97/−25|RegisterOutbound,NewOutbound,DialContext,InterfaceUpdated,SetKeepIdleConnections…|改 6c1b8b3bc ≈6c1b8b3bc|同路径|
|709 1831b0e29|protocol/openconnect/client.go|M +4/−4|readLoop|改 512c8cf9b ≈e58fda600|同路径|
|709 1831b0e29|protocol/openconnect/dns_transport.go|M +4/−0|updateConfiguration,References|改 b62a84483 ≈e58fda600|同路径|
|709 1831b0e29|protocol/openvpn/client.go|M +4/−4|readLoop|改 512c8cf9b ≈e58fda600|同路径|
|709 1831b0e29|protocol/openvpn/dns_transport.go|M +4/−0|createResolver,References|改 b62a84483 ≈e58fda600|同路径|
|709 1831b0e29|protocol/openvpn/server.go|M +4/−2|readLoop|改 d319942c0 ≈e58fda600|同路径|
|709 1831b0e29|protocol/redirect/tproxy.go|M +41/−13|preparePacketConnection,cachedConn,listenPacket,WritePacket,close|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|protocol/shadowsocks/inbound_multi.go|M +31/−50|newMultiInbound,SetTracker,userName,NewPacket,newConnection|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|protocol/shadowtls/inbound.go|M +2/−2|NewConnectionEx,References|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|protocol/shadowtls/outbound.go|M +16/−5|NewOutbound|改 790e53bb4 ≈eee84c384|同路径|
|709 1831b0e29|protocol/socks/outbound.go|M +3/−11|NewOutbound,DialContext,ListenPacket|改 6c1b8b3bc ≈eee84c384|同路径|
|709 1831b0e29|protocol/tailscale/certificate_provider.go|M +8/−1|RegisterCertificateProvider,NewCertificateProvider,References|改 d319942c0 ≈e58fda600|FIX-08 同路径|
|709 1831b0e29|protocol/tailscale/dns_transport.go|M +34/−4|Start,References,exchangeOnce,lookupHosts,lookupViaHost|改 d319942c0 ≈e58fda600|FIX-08 同路径|
|709 1831b0e29|protocol/tailscale/endpoint.go|M +4/−4|NewEndpoint,References,HandlePeerDNSQuery|改 6c1b8b3bc ≈6c1b8b3bc|FIX-08 同路径|
|709 1831b0e29|protocol/tor/outbound.go|M +28/−17|Start,configure,start,recvLoop|同 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|protocol/trojan/inbound.go|M +2/−2|NewConnectionEx,References|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|protocol/trojan/outbound.go|M +0/−5|NewOutbound|同 6c1b8b3bc ≈6c1b8b3bc|同路径|
|709 1831b0e29|protocol/tun/inbound.go|M +34/−11|NewInbound,JudgeFlow,isDNSHijackDestination,NewConnectionEx,NewPacketConnectionEx…|改 8a1da2acd ≈eee84c384|ARCH-02 同路径|
|709 1831b0e29|protocol/vless/inbound.go|M +2/−2|NewConnectionEx,References|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|protocol/vless/outbound.go|M +0/−5|NewOutbound|改 6c1b8b3bc ≈6c1b8b3bc|同路径|
|709 1831b0e29|protocol/wireguard/endpoint.go|M +3/−3|DetachReturn,NewConnectionEx,NewPacketConnectionEx|改 512c8cf9b ≈e58fda600|ARCH-01/FIX-01 同路径|
|709 1831b0e29|route/conn.go|M +96/−67|Start,NewConnection,NewPacketConnection,deleteURLTestHistory,finishConnectionCopy…|改 6c1b8b3bc|MEM-05 同路径|
|709 1831b0e29|route/conntest_lx.go|M +11/−0|resolveSelectorsLx,deleteURLTestHistoryLx|改 6c1b8b3bc ≈6c1b8b3bc|MEM-05 route/conn_halfclose.go|
|709 1831b0e29|route/dns.go|M +5/−14|NewDNSConnection,IsClosedOrCanceled,Close|改 6c1b8b3bc ≈6c1b8b3bc|JJB-ARCH-03 同路径|
|709 1831b0e29|route/flow_tracker.go|M +5/−0|Close,FlowEstablished|改 9b479c68d ≈e58fda600|JJB-ARCH-03 同路径|
|709 1831b0e29|route/network_environment_linux.go|M +1/−7|systemGateways|同 e58fda600 ≈e58fda600|JJB-ARCH-03 同路径|
|709 1831b0e29|route/process_cache.go|M +1/−1|findProcessInfoCached|改 dce3924c3 ≈e58fda600|JJB-ARCH-03 同路径|
|709 1831b0e29|route/reference.go|M +55/−41|NewReferenceManager,appendDomainResolver,domainResolverServer,update|改 512c8cf9b ≈eee84c384|ARCH-05 同路径|
|709 1831b0e29|route/reference_rule.go|M +25/−1|evaluateDNSRule,collectRulePreferredBy,collectDNSRulePreferredBy,collectRuleReferences,collectDNSRuleReferences|改 197e73054 ≈eee84c384|ARCH-05 同路径|
|709 1831b0e29|route/route.go|M +0/−6||改 6c1b8b3bc ≈eee84c384|JJB-ARCH-03 同路径|
|709 1831b0e29|route/router.go|M +73/−37|NewRouter,Initialize,ValidateRuleActions,Start,AppendTracker…|改 a6efc86ae ≈eee84c384|JJB-ARCH-03 同路径|
|709 1831b0e29|route/rule/rule_abstract.go|M +2/−8|matchInner|同 e58fda600 ≈e58fda600|JJB-ARCH-03 同路径|
|709 1831b0e29|route/rule/rule_item_rule_set.go|M +11/−4|NewRuleSetItem|同 e58fda600 ≈e58fda600|JJB-ARCH-03 同路径|
|709 1831b0e29|service/ccm/service.go|M +3/−3|handleResponseWithTracking,References|离 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|service/derp/service.go|M +32/−12|startMeshWithHost,loopSTUNPacket,References|改 d319942c0 ≈e58fda600|同路径|
|709 1831b0e29|service/ocm/service.go|M +3/−3|startWebSocketShutdown,References|离 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|service/oomkiller/runtime_limit_lx.go|M +16/−1|nextStateRuntimeLimit,resetDueRuntimeLimit|改 6c1b8b3bc ≈6c1b8b3bc|未定位|
|709 1831b0e29|service/oomkiller/timer.go|M +31/−10|poll,resetDue,nextState,logDetails,nextPressureState|改 e13830aa0 ≈eee84c384|同路径|
|709 1831b0e29|service/powerreport/sysstats_darwin.go|M +3/−1|readClocks|同 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|service/resolved/service.go|M +1/−11|NewConnection|改 6c1b8b3bc ≈6c1b8b3bc|同路径|
|709 1831b0e29|service/usbip/client.go|M +3/−3|Start,References|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|transport/openconnect/device_system.go|M +32/−9|startLocked,UpdateConfiguration,writeBuffers,writePacket|离 77a05b927 ≈eee84c384|未定位|
|709 1831b0e29|transport/openvpn/device_system.go|M +32/−9|startLocked,UpdateConfiguration,writeBuffers,writePacket|离 77a05b927 ≈eee84c384|未定位|
|709 1831b0e29|transport/v2raygrpclite/conn.go|M +24/−13|newLateGunConn,FrontHeadroom|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|transport/v2rayhttp/conn.go|M +22/−12|NewLateHTTPConn,Write|改 ea7b6f2f3 ≈eee84c384|同路径|
|709 1831b0e29|transport/v2rayhttp/force_close_go127.go|M +1/−1||离 baef0da9c ≈e58fda600|同路径|
|709 1831b0e29|transport/v2rayhttpupgrade/client.go|M +16/−2|NewClient,DialContext|改 790e53bb4 ≈6c1b8b3bc|同路径|
|709 1831b0e29|transport/v2raywebsocket/client.go|M +11/−13|DialContext,upgrade|改 d2467461b ≈e58fda600|同路径|
|709 1831b0e29|transport/v2raywebsocket/conn.go|M +31/−17|Close,Read,writeRequest,WriteBuffer,Upstream…|改 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|transport/v2raywebsocket/writer.go|M +3/−1|WriteBuffer|同 e58fda600 ≈e58fda600|同路径|
|709 1831b0e29|transport/wireguard/client_bind.go|M +14/−44|NewClientBind,connect,receive,Send,SetReservedForEndpoint…|离 6c1b8b3bc ≈6c1b8b3bc|ARCH-01/FIX-01 同路径|
|709 1831b0e29|transport/wireguard/device_stack_gonet.go|M +0/−5|DialTCPWithBind|离 d319942c0 ≈eee84c384|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|709 1831b0e29|transport/wireguard/device_system_stack.go|M +1/−1|writeStack|离 d319942c0 ≈e58fda600|ARCH-01/FIX-01 同路径|
|709 1831b0e29|transport/wireguard/endpoint.go|M +3/−5|Start|离 6c1b8b3bc ≈eee84c384|ARCH-01/FIX-01 同路径|
|710 a187b9e0c|protocol/impair/packet.go|M +8/−1|writeLoop,storeWriteErr|同 6c1b8b3bc|未定位|
|712 790e53bb4|common/lxhandshake/handshake.go|D +0/−200|Error,Timeout,Temporary,Unwrap,Err…|改 f856abdae ≈f856abdae|未定位|
|712 790e53bb4|protocol/http/handshake_lx.go|D +0/−79|DialContext,dialHTTPWithHandshakeTimeoutLx|离 f856abdae ≈f856abdae|FIX-06 transport/http/forward.go|
|712 790e53bb4|protocol/http/outbound.go|M +1/−6|NewOutbound,DialContext|改 f856abdae ≈f856abdae|FIX-06 同路径|
|712 790e53bb4|protocol/shadowtls/handshake_lx.go|D +0/−29|boundTLSHandshakeLx|离 f856abdae ≈f856abdae|未定位|
|712 790e53bb4|protocol/shadowtls/outbound.go|M +0/−1|NewOutbound|同 f856abdae ≈f856abdae|同路径|
|712 790e53bb4|transport/v2rayhttpupgrade/client.go|M +0/−9|DialContext|改 f856abdae ≈f856abdae|同路径|
|718 f856abdae|common/lxhandshake/handshake.go|D +0/−200|Error,Timeout,Temporary,Unwrap,Err…|改 01fec038c ≈790e53bb4|未定位|
|718 f856abdae|protocol/http/handshake_lx.go|D +0/−79|DialContext,dialHTTPWithHandshakeTimeoutLx|离 01fec038c ≈790e53bb4|FIX-06 transport/http/forward.go|
|718 f856abdae|protocol/http/outbound.go|M +1/−6|NewOutbound,DialContext|改 d2467461b ≈790e53bb4|FIX-06 同路径|
|718 f856abdae|protocol/shadowtls/handshake_lx.go|D +0/−29|boundTLSHandshakeLx|离  ≈790e53bb4|未定位|
|718 f856abdae|protocol/shadowtls/outbound.go|M +0/−1|NewOutbound|同 6c1b8b3bc ≈790e53bb4|同路径|
|718 f856abdae|transport/v2rayhttpupgrade/client.go|M +0/−9|DialContext|改 6c1b8b3bc ≈790e53bb4|同路径|
|720 19b3bd497|adapter/carrier_lx.go|M +4/−3|RecordCarrier|同 afb5959ce ≈6c1b8b3bc|未定位|
|720 19b3bd497|adapter/chain_lx.go|M +45/−95|ContextWithChainHop,ContextWithoutChainHop,ContextWithChainDirect|改 cfa6f0454|未定位|
|720 19b3bd497|adapter/endpoint/manager.go|M +1/−8|NewManager,Create|同 afb5959ce ≈6c1b8b3bc|同路径|
|720 19b3bd497|adapter/endpoint/manager_chain_lx.go|D +0/−23|OptionsOf|离 afb5959ce ≈6c1b8b3bc|未定位|
|720 19b3bd497|adapter/outbound/manager.go|M +0/−20|NewManager,Outbound,Create|改 afb5959ce ≈afb5959ce|同路径|
|720 19b3bd497|adapter/outbound/manager_chain_lx.go|D +0/−63|OptionsOf,AddInternal,RemoveInternal|离 afb5959ce ≈6c1b8b3bc|未定位|
|720 19b3bd497|box_lx.go|M +136/−11|applyLXOptions,checkDetourExcept,detourNodes,expandLXDetour,alignPathMTU…|改 281815237|未定位|
|720 19b3bd497|common/lxmtu/graph.go|M +29/−2|Validate,capacityOf,alignOf,alignQUIC|改 afb5959ce ≈6c1b8b3bc|未定位|
|720 19b3bd497|common/lxmtu/mode.go|M +7/−0|it,field|改 afb5959ce ≈6c1b8b3bc|未定位|
|720 19b3bd497|constant/chain_lx.go|M +5/−0|chain|同 afb5959ce ≈6c1b8b3bc|未定位|
|720 19b3bd497|daemon/started_service.pb.go|M +249/−386|GetContent,Reset,String,ProtoMessage,ProtoReflect…|改 afb5959ce ≈afb5959ce|MEM-07 同路径|
|720 19b3bd497|daemon/started_service_chain_lx.go|M +26/−79|GetChains,GetChainStatus,GetChainCloneConfig,chainController,chainOutbound…|改 afb5959ce ≈6c1b8b3bc|MEM-07 daemon/started_service.go|
|720 19b3bd497|daemon/started_service_chain_lx_stub.go|M +3/−8|GetChains,GetChainStatus,SetChainPositionEnabled,GetChainCloneConfig|同 afb5959ce ≈6c1b8b3bc|MEM-07 daemon/started_service.go|
|720 19b3bd497|daemon/started_service_config_lx.go|A +130/−0|effectiveConfig,GetEffectiveConfig,GetOutboundConfig,outboundConfigJSON,findConfigNode|改 afb5959ce ≈6c1b8b3bc|MEM-07 daemon/started_service.go|
|720 19b3bd497|daemon/started_service_config_lx_stub.go|A +20/−0|GetEffectiveConfig,GetOutboundConfig|同 afb5959ce ≈6c1b8b3bc|MEM-07 daemon/started_service.go|
|720 19b3bd497|daemon/started_service_grpc.pb.go|M +80/−41|GetURLViaOutbound,GetChains,GetEffectiveConfig,SetChainPositionEnabled,GetOutboundConfig…|改 afb5959ce ≈afb5959ce|MEM-07 同路径|
|720 19b3bd497|experimental/clashapi/proxies.go|M +1/−1|proxyInfo|改 afb5959ce ≈6c1b8b3bc|同路径|
|720 19b3bd497|experimental/libbox/command_client_chain_lx.go|M +50/−106|Stripped,Positions,GetChains,GetChainStatus,SetChainPositionEnabled…|改 afb5959ce ≈6c1b8b3bc|MEM-07 experimental/libbox/command_server.go|
|720 19b3bd497|option/chain_lx.go|M +78/−17|StripEvasionEnabled,UnmarshalJSON,DescribeSchema,RegisterLXChainRewrite,RewriteLXChains|改 281815237|未定位|
|720 19b3bd497|option/lx.go|M +30/−79|UnmarshalJSON,MarshalJSON,DescribeSchema,validateLXMTUAlignMode,ResolveLX…|改 281815237|未定位|
|720 19b3bd497|option/lx_changes.go|A +111/−0|ApplyLXConfigChanges,NewLXEffectiveConfig,Content,Changes|改 7de41754b|未定位|
|720 19b3bd497|option/lx_detour.go|A +394/−0|field,lxDetourStripCatalog,Any,Excepted,UnmarshalJSON…|改 3a5c3bd3c|未定位|
|720 19b3bd497|protocol/chain/chain.go|M +86/−431|NewOutbound,hopTag,start,resolve,preload…|改 cfa6f0454|未定位|
|720 19b3bd497|protocol/chain/clone.go|D +0/−338|Type,Tag,Network,Dependencies,touch…|离 afb5959ce ≈6c1b8b3bc|未定位|
|720 19b3bd497|protocol/chain/hop.go|M +112/−117|newHop,NewHop,Type,Tag,Network…|改 281815237|未定位|
|720 19b3bd497|protocol/chain/mtu.go|D +0/−93|applyMTU,capacityBelow,leafCapacity|离 afb5959ce ≈6c1b8b3bc|未定位|
|720 19b3bd497|protocol/chain/rewrite.go|A +533/−0|HopTag,Rewrite,add,chainOptions,run…|改 1087d5b4b|未定位|
|720 19b3bd497|protocol/chain/transform.go|D +0/−322|buildStripSet,stripCatalogKeys,describe,buildCloneOptions,leafOptionsMap…|离 afb5959ce ≈6c1b8b3bc|未定位|
|720 19b3bd497|protocol/group/selector.go|M +1/−1|SelectOutbound|改 cfa6f0454|JJB-ARCH-03 同路径|
|720 19b3bd497|route/network.go|M +0/−14|ResetNetwork|改 afb5959ce ≈6c1b8b3bc|JJB-ARCH-03 同路径|
|720 19b3bd497|route/reachability_lx.go|M +0/−11|suspendIdleEndpoints|改 281815237 ≈6c1b8b3bc|ARCH-05 route/reference.go|
|721 569da02eb|common/tls/client.go|M +2/−2|parseTLSSpoofOptions,NewClientWithOptions|改 afb5959ce ≈afb5959ce|LXPORT-04 同路径|
|721 569da02eb|common/tls/ktls.go|M +3/−0|ClientHandshake|同 afb5959ce ≈6c1b8b3bc|LXPORT-04 同路径|
|721 569da02eb|common/tls/lx_detour_lx.go|A +232/−0|lxDetourDecide,lxDetourDecideContext,strippedNode,applied,ReaderReplaceable…|改 281815237|LXPORT-04 common/tls/utls_client.go|
|721 569da02eb|common/tls/sniff_guard_lx.go|M +34/−3|withoutSniffGuardLx,lxDetourStripConn,sniffGuardShapeLx,sniffGuardConnLx,sniffGuardShapedLx|改 dde80c745|LXPORT-04 common/tls/utls_client.go|
|721 569da02eb|common/tls/sniff_guard_utls_lx.go|M +1/−1||改 afb5959ce ≈6c1b8b3bc|LXPORT-04 go.mod|
|722 281815237|box_lx.go|M +2/−0|applyLXOptions|改 dde80c745|未定位|
|722 281815237|common/tls/lx_detour_lx.go|M +11/−13|skipKTLSLx,ClientHandshake|改 dde80c745|LXPORT-04 common/tls/utls_client.go|
|722 281815237|option/chain_lx.go|M +0/−12|UnmarshalJSON,DescribeSchema|改 30f79e637|未定位|
|722 281815237|option/lx.go|M +5/−1||改 dde80c745|未定位|
|722 281815237|protocol/chain/hop.go|M +23/−3|Start,resolve,doResolve,dialTarget,DialContext|改 cfa6f0454|未定位|
|722 281815237|route/reachability_lx.go|M +1/−1|walkReachable|改 afb5959ce|ARCH-05 route/reference.go|
|725 1087d5b4b|protocol/chain/rewrite.go|M +60/−3|leavesOf,isZeroJSON|改 c9d11621f|未定位|
|726 3a5c3bd3c|option/lx_detour.go|M +2/−5|parseLXDetourStrip,ExpandedLXDetour|同 afb5959ce|未定位|
|728 30f79e637|option/chain_lx.go|M +0/−1||改 afb5959ce|未定位|
|729 dde80c745|box_lx.go|M +21/−0|applyLXOptions,detourNodes,recordFragmentSet|改 c9d11621f|未定位|
|729 dde80c745|common/tls/lx_detour_lx.go|M +13/−6|lxDetourDecideContext,strippedNode,skipSpoofLx,skipKTLSLx|同 afb5959ce|LXPORT-04 common/tls/utls_client.go|
|729 dde80c745|common/tls/sniff_guard_lx.go|M +1/−0|sniffGuardConnLx|改 afb5959ce|LXPORT-04 common/tls/utls_client.go|
|729 dde80c745|option/lx.go|M +4/−0|included|改 afb5959ce|未定位|
|730 c9d11621f|box_lx.go|M +26/−0|applyLXOptions,copyAlignable,warnDroppedSocketFields|改 7de41754b|未定位|
|730 c9d11621f|protocol/chain/rewrite.go|M +20/−12|checkDialable,rewriteNode|改 7de41754b|未定位|
|731 7de41754b|box_lx.go|M +3/−26|applyLXOptions,copyAlignable,warnDroppedSocketFields|改 cfa6f0454|未定位|
|731 7de41754b|box_lx_detour.go|A +120/−0|showIgnoredUnderDetour,withoutIgnoredDialFields|改 4b2089a24|未定位|
|731 7de41754b|option/lx_changes.go|M +4/−1||改 0366fde23|未定位|
|731 7de41754b|protocol/chain/rewrite.go|M +0/−27|rewriteNode|改 cfa6f0454|未定位|
|732 cfa6f0454|adapter/chain_lx.go|M +13/−7|ContextWithChainDirect,ResolveChainLeaf|改 afb5959ce|未定位|
|732 cfa6f0454|box_lx.go|M +26/−0|applyLXOptions,copyAlignable,warnChainGroups|改 4b2089a24|未定位|
|732 cfa6f0454|protocol/chain/chain.go|M +32/−18|resolve,DialContext,NewPacketConnection,resolvedLeaf,resolvedLeafTag…|改 afb5959ce|未定位|
|732 cfa6f0454|protocol/chain/conntest_lx.go|M +1/−1|stages|同 afb5959ce ≈6c1b8b3bc|未定位|
|732 cfa6f0454|protocol/chain/hop.go|M +9/−4|doResolve,dialTarget|改 afb5959ce|未定位|
|732 cfa6f0454|protocol/chain/rewrite.go|M +13/−1|rewriteNode|改 ae746fcd4|未定位|
|732 cfa6f0454|protocol/group/selector.go|M +4/−4|DialContext|改 afb5959ce|JJB-ARCH-03 同路径|
|732 cfa6f0454|protocol/group/urltest_hooks_lx.go|M +2/−2|pickLx|改 0366fde23|JJB-ARCH-03 protocol/group/selector.go|
|732 cfa6f0454|protocol/group/urltest_penalty_lx.go|M +3/−3|penaltyFailoverDial|改 afb5959ce ≈afb5959ce|JJB-ARCH-03 protocol/group/selector.go|
|732 cfa6f0454|protocol/group/urltest_rr_heal_lx.go|M +2/−2|rrHealRetry|改 afb5959ce ≈afb5959ce|JJB-ARCH-03 protocol/group/selector.go|
|733 4b2089a24|box_lx.go|M +8/−2|applyLXOptions|改 0366fde23|未定位|
|733 4b2089a24|box_lx_detour.go|M +34/−12|showIgnoredUnderDetour,recordIgnoredUnderDetour,withoutIgnoredUnderDetour|改 0366fde23|未定位|
|734 ae746fcd4|protocol/chain/rewrite.go|M +35/−0|run,validatePositions,reach|改 02a61ee86|未定位|
|735 02a61ee86|protocol/chain/rewrite.go|M +60/−37|chainOptions,run,validatePositions,checkNoRings|改 d9fc75468|未定位|
