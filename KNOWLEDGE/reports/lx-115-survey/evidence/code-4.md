# CODE 文件事件 4

[提交目录](commits.md) · [主报告](../JiejieBox-LX-1.15全量修复与架构演进三方对照调查台账.md)

记录第一父差异。符号优先列变动函数或测试，其次列新增调用线索，至多五项。多父提交另查侧线合入点。仅保留任务文档主版本。

|序号/提交|LX 路径|动作/行数|符号/依赖|末态/后继/同补丁|JJB 对照|
|---|---|---|---|---|---|
|2482 ccff3057e|transport/http2client/client_conn.go|M +9/−0|state,openStream|同  ≈d84a67ca5|未定位|
|2484 41c6b9cfc|common/sniff/bittorrent.go|M +1/−8|UTP|同  ≈986559c54|同路径|
|2484 41c6b9cfc|common/sniff/stun.go|M +7/−6|Is,Uint16,ParseBindingRequest|改 916921c7f ≈a9ed5b201|同路径|
|2484 41c6b9cfc|common/sniff/tailscale.go|A +36/−0|TailscaleDisco,unwrapTailscalePeerRelay|同  ≈a9ed5b201|FIX-08 protocol/tailscale/endpoint.go|
|2484 41c6b9cfc|common/sniff/wireguard.go|A +52/−0|WireGuard,isWireGuardHandshake|同  ≈a9ed5b201|ARCH-01/FIX-01 同路径|
|2484 41c6b9cfc|constant/protocol.go|M +18/−15||改  ≈986559c54|同路径|
|2484 41c6b9cfc|option/rule.go|M +1/−1||改 38cab3be5 ≈986559c54|同路径|
|2484 41c6b9cfc|option/rule_action.go|M +1/−1|UnmarshalJSONContext|改 b990a4df0 ≈986559c54|同路径|
|2484 41c6b9cfc|option/rule_dns.go|M +1/−1||同  ≈986559c54|同路径|
|2484 41c6b9cfc|route/route.go|M +2/−0||改 b990a4df0 ≈986559c54|JJB-ARCH-03 同路径|
|2484 41c6b9cfc|route/rule/rule_action.go|M +4/−0|build|改 b990a4df0 ≈986559c54|JJB-ARCH-03 同路径|
|2485 b990a4df0|adapter/inbound.go|M +1/−0||改 2d6273d73 ≈cabe4b238|同路径|
|2485 b990a4df0|adapter/outbound.go|M +5/−0|IPOnly|改 38cab3be5 ≈a9ed5b201|同路径|
|2485 b990a4df0|option/rule_action.go|M +1/−0||改 38cab3be5 ≈cabe4b238|同路径|
|2485 b990a4df0|protocol/socks/outbound.go|M +5/−1|RegisterOutbound,NewOutbound,IPOnly|改  ≈a9ed5b201|同路径|
|2485 b990a4df0|protocol/tailscale/tailcat_outbound.go|M +5/−1|InterfaceUpdated,IPOnly|改 916921c7f ≈a9ed5b201|FIX-08 同路径|
|2485 b990a4df0|protocol/vless/outbound.go|M +5/−0|RegisterOutbound,NewOutbound,IPOnly|改 7f7f00575 ≈a9ed5b201|同路径|
|2485 b990a4df0|protocol/vmess/outbound.go|M +5/−0|RegisterOutbound,Start,IPOnly|同  ≈a9ed5b201|同路径|
|2485 b990a4df0|route/route.go|M +22/−7|routeConnection,resolveOutbound,outboundRequiresIP,routePacketConnection,PreMatch…|改 416efcd26 ≈cabe4b238|JJB-ARCH-03 同路径|
|2485 b990a4df0|route/rule/rule_action.go|M +5/−0|NewRuleAction,String|改 38cab3be5 ≈cabe4b238|JJB-ARCH-03 同路径|
|2486 5529ea58e|common/leakcheck/check.go|A +139/−0|CurrentSession,Start,Finish,Dump,stacks…|改 f78d3958c|未定位|
|2486 5529ea58e|daemon/started_service.go|M +15/−1|NewStartedService,followInstance,StartOrReloadService,CloseService|改 f78d3958c|MEM-07 同路径|
|2486 5529ea58e|experimental/boxdd/crash_report.go|M +15/−2|ListCrashReports,ReadCrashReport|同 b7cc4b827 ≈b7cc4b827|同路径|
|2486 5529ea58e|experimental/boxdd/desktop_service.pb.go|M +22/−4|GetIsRead,GetSubtype,GetContent,GetIsBinary|改 b7cc4b827 ≈b7cc4b827|同路径|
|2486 5529ea58e|experimental/boxdd/oom_report.go|M +3/−1|ListOOMReports|同 b7cc4b827 ≈b7cc4b827|同路径|
|2486 5529ea58e|experimental/boxdd/power_report.go|M +3/−1|ListPowerReports|同 b7cc4b827 ≈b7cc4b827|同路径|
|2486 5529ea58e|experimental/boxdd/report.go|M +0/−23|deleteReportsForUser,reportTime|同 b7cc4b827 ≈b7cc4b827|同路径|
|2486 5529ea58e|experimental/boxdd/server.go|M +3/−2|newDaemon|同 b7cc4b827 ≈b7cc4b827|同路径|
|2486 5529ea58e|experimental/desktop/report.go|A +38/−0|ReadReportInfo,IsCrashReportAttachment|同 b7cc4b827 ≈b7cc4b827|未定位|
|2486 5529ea58e|experimental/libbox/command_client_reports.go|M +2/−1|ListReports|改 deb301cd7|MEM-07 同路径|
|2486 5529ea58e|experimental/libbox/command_reports_windows.go|M +10/−23|forEachReport,reportTimestamp,ReadReport|改 deb301cd7|MEM-07 同路径|
|2486 5529ea58e|experimental/libbox/command_server.go|M +16/−2|newCommandServer,Close,StartOrReloadService|改 f78d3958c|MEM-07 同路径|
|2486 5529ea58e|experimental/libbox/command_server_windows.go|M +7/−3|NewWindowsCommandServer,Start,claimLocked|改 f78d3958c|MEM-07 同路径|
|2486 5529ea58e|experimental/libbox/debug.go|M +4/−9|TriggerGoHang|同 b7cc4b827 ≈b7cc4b827|MEM-07 同路径|
|2486 5529ea58e|experimental/libbox/internal/desktop/service.pb.go|M +11/−2|GetIsRead,GetSubtype|改 deb301cd7|MEM-07 同路径|
|2486 5529ea58e|experimental/libbox/leak_report.go|A +90/−0|invalidateLeakReports,NewLeakReporter|改 f78d3958c|MEM-07 experimental/libbox/command_server.go|
|2486 5529ea58e|experimental/libbox/log.go|M +11/−11|archiveCrashReport|改 b7cc4b827|MEM-07 同路径|
|2486 5529ea58e|experimental/libbox/oom_report.go|M +12/−8|OOMRecorderOptions,writeRuntimeSnapshot|改 b7cc4b827 ≈b7cc4b827|MEM-07 同路径|
|2486 5529ea58e|experimental/libbox/report.go|M +50/−28|baseReportMetadata,writeReportFile,writeReportMetadata,copyConfigSnapshotFrom,readPlatformSnapshot…|同 b7cc4b827 ≈b7cc4b827|MEM-07 同路径|
|2486 5529ea58e|experimental/libbox/setup.go|M +3/−0|invalidateLeakReports|改 b7cc4b827 ≈b7cc4b827|MEM-07 同路径|
|2487 f78d3958c|box.go|M +5/−0|start|改 38cab3be5|JJB-ARCH-00 同路径|
|2487 f78d3958c|cmd/sing-box/cmd_run.go|M +1/−1|run|同 b7cc4b827 ≈b7cc4b827|同路径|
|2487 f78d3958c|common/leakcheck/check.go|M +66/−27|CurrentSession,Start,Finish,WatchClose|同 b7cc4b827|未定位|
|2487 f78d3958c|constant/timeout.go|M +0/−1||同 b7cc4b827 ≈b7cc4b827|同路径|
|2487 f78d3958c|daemon/instance.go|M +2/−0|newInstance|改 b7cc4b827 ≈b7cc4b827|MEM-07 同路径|
|2487 f78d3958c|daemon/started_service.go|M +22/−9|NewStartedService,StartOrReloadService,Close,closeInstance,CloseService|改 744473e94|MEM-07 同路径|
|2487 f78d3958c|experimental/libbox/command_server.go|M +10/−7|newCommandServer,serve,Close|改 b7cc4b827|MEM-07 同路径|
|2487 f78d3958c|experimental/libbox/command_server_windows.go|M +1/−1|NewWindowsCommandServer|改 916921c7f|MEM-07 同路径|
|2487 f78d3958c|experimental/libbox/leak_report.go|M +13/−7|NewLeakReporter|同 b7cc4b827|MEM-07 experimental/libbox/command_server.go|
|2488 d47385bdf|protocol/tailscale/tailssh/conn.go|M +0/−3|attachSession,detachSession|改 916921c7f|FIX-08 同路径|
|2488 d47385bdf|protocol/tailscale/tailssh/server.go|M +46/−19|New,Close,handleSession,startSessionRecording,openShell…|改 916921c7f|FIX-08 同路径|
|2488 d47385bdf|protocol/tailscale/tailssh/session.go|M +1/−0|Kill|同 b7cc4b827|FIX-08 同路径|
|2488 d47385bdf|protocol/tailscale/tailssh/session_platform.go|M +16/−9|OpenSession,Close,Signal,Kill|同 b7cc4b827|FIX-08 同路径|
|2488 d47385bdf|protocol/tailscale/tailssh/session_windows.go|M +77/−139|OpenSession,createShellProcess,Close,openConPTYSession,waitProcess…|改 916921c7f|FIX-08 同路径|
|2488 d47385bdf|protocol/tailscale/tailssh/shell_unix.go|M +7/−0|Signal,Kill|同 b7cc4b827|FIX-08 同路径|
|2489 deb301cd7|experimental/libbox/command_client_reports.go|M +6/−2|ListReports,ReadReport|同 b7cc4b827|MEM-07 同路径|
|2489 deb301cd7|experimental/libbox/command_connections.go|M +1/−1|matchesTerm|改 b7cc4b827 ≈b7cc4b827|MEM-07 同路径|
|2489 deb301cd7|experimental/libbox/command_reports_windows.go|M +27/−17|ReadReport,readReportPreview,sendReportFile|同 b7cc4b827|MEM-07 同路径|
|2489 deb301cd7|experimental/libbox/internal/desktop/service.pb.go|M +11/−2|GetEncrypt,GetFullContent|改 b7cc4b827|MEM-07 同路径|
|2490 c6d0ea443|cmd/sing-box/cmd_api_vpn_auth_browser.go|M +8/−4|promptVPNBrowserCookies|改 744473e94|同路径|
|2492 a4135950e|daemon/started_service_taildrop.go|M +7/−0|SendTaildropFiles|改 b7cc4b827 ≈b7cc4b827|MEM-07 同路径|
|2492 a4135950e|experimental/libbox/command_client.go|M +0/−72|SubscribeTaildropInbox,SendTaildropFiles|改 744473e94|MEM-07 同路径|
|2492 a4135950e|experimental/libbox/command_client_taildrop.go|A +128/−0|SendTaildropFiles,uploadTaildropFiles|同 b7cc4b827 ≈b7cc4b827|MEM-07 experimental/libbox/command_server.go|
|2492 a4135950e|experimental/libbox/command_types_taildrop.go|M +3/−41|WriteChunk,FinishFile,finishSend|改 b7cc4b827 ≈b7cc4b827|MEM-07 同路径|
|2493 0f829e32f|common/badhttp/badhttp.go|M +15/−0|URLSetPath,FormatHost,FormatHostPort|同 b7cc4b827 ≈b7cc4b827|同路径|
|2493 0f829e32f|common/tls/client.go|M +13/−0|resolveServerName|改 b7cc4b827 ≈b7cc4b827|LXPORT-04 同路径|
|2493 0f829e32f|common/tls/std_client.go|M +3/−8|NewSTDClient|改 b7cc4b827 ≈b7cc4b827|LXPORT-04 同路径|
|2493 0f829e32f|common/tls/system_client_engine.go|M +3/−8|newSystemTLSConfig|同 b7cc4b827 ≈b7cc4b827|LXPORT-04 同路径|
|2493 0f829e32f|common/tls/utls_client.go|M +3/−8|NewUTLSClient|改 b7cc4b827 ≈b7cc4b827|LXPORT-04 同路径|
|2493 0f829e32f|dns/transport/https.go|M +6/−16|NewHTTPS|改 b7cc4b827 ≈b7cc4b827|FIX-04 同路径|
|2493 0f829e32f|dns/transport/quic/http3.go|M +6/−16|NewHTTP3|改 b7cc4b827 ≈b7cc4b827|FIX-04 同路径|
|2493 0f829e32f|protocol/masque/client.go|M +0/−10|NewClientEndpoint|改 916921c7f|ARCH-03/FIX-07 同路径|
|2493 0f829e32f|protocol/openvpn/dns_transport.go|M +2/−8|createResolver|同 b7cc4b827 ≈b7cc4b827|同路径|
|2493 0f829e32f|service/derp/service.go|M +7/−8|startMeshWithHost|改 916921c7f|同路径|
|2493 0f829e32f|transport/http/client.go|M +11/−0|NewClientWithTLS|改 b7cc4b827 ≈b7cc4b827|FIX-06 同路径|
|2493 0f829e32f|transport/v2raygrpc/client.go|M +2/−1|NewClient|同 b7cc4b827 ≈b7cc4b827|同路径|
|2493 0f829e32f|transport/v2raygrpclite/client.go|M +2/−1|NewClient|改 b7cc4b827 ≈b7cc4b827|同路径|
|2493 0f829e32f|transport/v2rayhttp/client.go|M +1/−3|NewClient|同 b7cc4b827 ≈b7cc4b827|同路径|
|2493 0f829e32f|transport/v2rayhttpupgrade/client.go|M +1/−6|NewClient|同 b7cc4b827 ≈b7cc4b827|同路径|
|2493 0f829e32f|transport/v2raywebsocket/client.go|M +1/−6|NewClient|同 b7cc4b827|同路径|
|2494 69cd4bdcb|protocol/naive/inbound.go|M +1/−1|newConnection|同 b7cc4b827 ≈b7cc4b827|同路径|
|2494 69cd4bdcb|protocol/ssh/outbound.go|M +47/−8|Start,ListenPacket,NotifyClose,LocalAddr,RemoteAddr|改 b3a595725|同路径|
|2494 69cd4bdcb|route/conn.go|M +25/−37|NewConnection,deleteURLTestHistory,connectionCopy,finishConnectionCopy,kickWriteHandshake…|改 b7cc4b827|MEM-05 同路径|
|2494 69cd4bdcb|route/conn_windows.go|A +31/−0|NotifyClose|同 b7cc4b827 ≈b7cc4b827|MEM-05 route/conn_halfclose.go|
|2494 69cd4bdcb|transport/http/client_h3.go|M +11/−50|openStream,OpenTunnel,CloseWrite,NotifyClose,NeedAdditionalReadDeadline…|改 b7cc4b827|FIX-06 同路径|
|2494 69cd4bdcb|transport/http/connect_udp.go|M +1/−1|serveConnectUDP|同 b7cc4b827 ≈b7cc4b827|FIX-06 同路径|
|2494 69cd4bdcb|transport/http/forward.go|M +1/−1|relayUpgrade|改 b7cc4b827 ≈b7cc4b827|FIX-06 同路径|
|2494 69cd4bdcb|transport/http/server_h2.go|M +1/−1|serveConnect|改 b7cc4b827 ≈b7cc4b827|FIX-06 同路径|
|2494 69cd4bdcb|transport/http/server_h3.go|M +39/−8|init,Write,SendDatagram|同 b7cc4b827 ≈b7cc4b827|FIX-06 同路径|
|2494 69cd4bdcb|transport/http/tunnel_server.go|M +1/−1|Accept|同 b7cc4b827 ≈b7cc4b827|FIX-06 同路径|
|2494 69cd4bdcb|transport/http2client/conn.go|M +23/−0|finishResponse,NotifyClose,notifyClosed,fail,CloseWrite|同 b7cc4b827 ≈b7cc4b827|同路径|
|2494 69cd4bdcb|transport/http2client/read.go|M +3/−0|applySetting|同 b7cc4b827 ≈b7cc4b827|未定位|
|2494 69cd4bdcb|transport/v2raygrpc/conn.go|M +16/−1|Write,NotifyClose,CloseWrite|同 b7cc4b827 ≈b7cc4b827|同路径|
|2494 69cd4bdcb|transport/v2raygrpc/server.go|M +4/−3|NewServer,Tun|同 b7cc4b827 ≈b7cc4b827|同路径|
|2494 69cd4bdcb|transport/v2raygrpclite/server.go|M +1/−1|ServeHTTP|改 b7cc4b827 ≈b7cc4b827|同路径|
|2494 69cd4bdcb|transport/v2rayhttp/conn.go|M +11/−1|Close,NewHTTP2Wrapper,NotifyClose|同 b7cc4b827 ≈b7cc4b827|同路径|
|2494 69cd4bdcb|transport/v2rayhttp/server.go|M +1/−1|ServeHTTP|同 b7cc4b827 ≈b7cc4b827|同路径|
|2494 69cd4bdcb|transport/v2rayquic/stream.go|M +5/−0|Upstream,NotifyClose|同 b7cc4b827 ≈b7cc4b827|同路径|
|2494 69cd4bdcb|transport/v2raywebsocket/conn.go|M +58/−40|NotifyClose,beginClose,Read|同 b7cc4b827 ≈b7cc4b827|同路径|
|2496 916921c7f|common/dialer/default.go|M +31/−8|listenSerialInterfacePacket,UDPListenerControl,ListenUDP,NewUDPListenerConn|改 574ef4ffb|同路径|
|2496 916921c7f|common/dialer/udp_listener.go|D +0/−9||离 b7cc4b827 ≈b7cc4b827|同路径|
|2496 916921c7f|common/osuser/group_ids.go|A +56/−0|GetGroupIds,getGroupIdsWithId,parseGroupIds|同 b7cc4b827 ≈b7cc4b827|未定位|
|2496 916921c7f|common/osuser/user.go|A +193/−0|LookupByUsernameWithShell,lookup,checkGetentInput,userLookupGetent,getentFallback…|同 b7cc4b827 ≈b7cc4b827|未定位|
|2496 916921c7f|common/sniff/stun.go|M +1/−1||同 b7cc4b827 ≈b7cc4b827|同路径|
|2496 916921c7f|common/winutil/conpty/conpty_windows.go|A +118/−0|NewPseudoConsole,Resize,Close,ConfigureStartupInfo,OutputPipe…|同 b7cc4b827 ≈b7cc4b827|未定位|
|2496 916921c7f|common/winutil/mksyscall.go|A +13/−0|int32,Copyright,dsGetDcName,expandEnvironmentStringsForUser,loadUserProfile…|同 b7cc4b827 ≈b7cc4b827|未定位|
|2496 916921c7f|common/winutil/startupinfo_windows.go|A +196/−0|Close,Resolve,canBeInherited,SetStdHandles,makeAttrs…|同 b7cc4b827 ≈b7cc4b827|未定位|
|2496 916921c7f|common/winutil/userprofile_windows.go|A +196/−0|LoadUserProfile,Close,getRoamingProfilePath,getComputerAndUserName|同 b7cc4b827 ≈b7cc4b827|未定位|
|2496 916921c7f|common/winutil/winenv/winenv_windows.go|A +20/−0|IsDomainJoined|同 b7cc4b827 ≈b7cc4b827|未定位|
|2496 916921c7f|common/winutil/winutil_windows.go|A +202/−0|IsCurrentProcessElevated,NewEnvBlock,AllocateContiguousBuffer,alignUp,SetNTString…|同 b7cc4b827 ≈b7cc4b827|未定位|
|2496 916921c7f|common/winutil/zsyscall_windows.go|A +90/−0|errnoErr,dsGetDcName,netValidateName,expandEnvironmentStringsForUser,loadUserProfile…|同 b7cc4b827 ≈b7cc4b827|未定位|
|2496 916921c7f|experimental/boxdd/desktop_service.go|M +2/−2|StartService|同 b7cc4b827 ≈b7cc4b827|同路径|
|2496 916921c7f|experimental/boxdd/settings.go|M +3/−2|updateDaemonSettings|同 b7cc4b827 ≈b7cc4b827|同路径|
|2496 916921c7f|experimental/boxdd/snapshot.go|M +4/−3|saveOwner,saveStartOptions|同 b7cc4b827 ≈b7cc4b827|同路径|
|2496 916921c7f|〔略〕|M +2/−2||同 b7cc4b827 ≈b7cc4b827|同路径|
|2496 916921c7f|experimental/libbox/command_server_windows.go|M +5/−5|saveOwner,migrateWindowsLegacyFiles,saveState,StartOrReloadService|同 b7cc4b827|MEM-07 同路径|
|2496 916921c7f|experimental/libbox/command_settings_windows.go|M +3/−3|SetInsecureModeEnabled,SetReportSettings|同 b7cc4b827 ≈b7cc4b827|MEM-07 同路径|
|2496 916921c7f|option/tailscale.go|M +5/−0||改 bc8634055|FIX-08 同路径|
|2496 916921c7f|protocol/ikev2/client.go|M +0/−1|readLoop|改 b7cc4b827 ≈b7cc4b827|同路径|
|2496 916921c7f|protocol/ikev2/server.go|M +0/−1|readLoop|同 b7cc4b827 ≈b7cc4b827|同路径|
|2496 916921c7f|protocol/masque/client.go|M +2/−6|WriteInboundBuffers,WaitWriteInboundBuffers|改 bc8634055|ARCH-03/FIX-07 同路径|
|2496 916921c7f|protocol/masque/server.go|M +2/−6|NewConnection|改 a5e8a9d92|ARCH-03/FIX-07 同路径|
|2496 916921c7f|protocol/openconnect/client.go|M +0/−1|readLoop|改 38cab3be5|同路径|
|2496 916921c7f|protocol/openvpn/client.go|M +0/−1|readLoop|改 b7cc4b827 ≈b7cc4b827|同路径|
|2496 916921c7f|protocol/openvpn/server.go|M +9/−44|ReadFrom,WriteTo,Start,readLoop|同 b7cc4b827 ≈b7cc4b827|同路径|
|2496 916921c7f|protocol/sstp/endpoint.go|M +0/−1|startReading|同 b7cc4b827 ≈b7cc4b827|同路径|
|2496 916921c7f|protocol/tailscale/certificate.go|M +4/−4|Get|同 b7cc4b827 ≈b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/certificate_provider.go|M +25/−44|NewCertificateProvider,References|同 b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/dns_transport.go|M +109/−467|RegistryTransport,NewDNSTransport,Start,References,onReconfig…|同 b7cc4b827 ≈b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/endpoint.go|M +275/−811|init,NewEndpoint,Start,postStart,watchState…|改 38cab3be5|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/environment.go|A +106/−0|newEnvironment,DialContext,ListenPacket|改 38cab3be5|FIX-08 protocol/tailscale/endpoint.go|
|2496 916921c7f|protocol/tailscale/hostinfo_tvos.go|D +0/−16|init|离 b7cc4b827 ≈b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/ping.go|M +11/−14|StartTailscalePing,convertPingResult|改 b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/platform_tvos.go|D +0/−9|init|离 b7cc4b827 ≈b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/port.go|M +179/−90|flowNetwork,isStackFlow,PreMatchFlow,AttachReturn,DetachReturn…|改 b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/status.go|M +65/−151|convertTailscaleStatus,convertStatus,convertTailscalePeer,convertPeer|改 b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/system_binding.go|D +0/−149|newSystemBinding,hooks,watch|离 b7cc4b827 ≈b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tailcat_derp.go|M +36/−148|newTailcatDERP,newTailcatDERPOptions,start,resolve,newDERPRegion…|改 bc8634055|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tailcat_disco.go|D +0/−101|isTailcatMeowPacket,isTailcatMeowedPacket,encodeTailcatMeowPing,encodeTailcatMeowed,parseTailcatMeowPing…|离 b7cc4b827 ≈b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tailcat_inbound.go|M +54/−106|RegisterTailcatInbound,NewTailcatInbound,Start,InterfaceUpdated,rewriteDestination…|改 38cab3be5|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tailcat_key.go|M +9/−51|EncodeTailcatKey,clampTailcatPrivateKey|同 b7cc4b827 ≈b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tailcat_node.go|M +31/−622|newTailcatNode,buildFilter,start,close,selfNode…|同 b7cc4b827 ≈b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tailcat_outbound.go|M +43/−293|RegisterTailcatOutbound,NewTailcatOutbound,closeNodeLocked,acquire,ensureLocked…|改 08ed2b4b0|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/taildrop.go|M +121/−941|init,registerTaildropEndpoint,unregisterTaildropEndpoint,handleTaildropRequest,Write…|改 b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/taildrop_send.go|M +17/−181|taildropResume,Read,taildropTargets|改 b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tailssh/accept_env.go|D +0/−86|acceptClientEnv,isDangerousEnvVar,forbiddenEnvKey,matchAcceptEnvPattern|离 b7cc4b827 ≈b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tailssh/conn.go|M +26/−312|Error,evaluatePolicy,matchPrincipals,mapLocalUser,isRootUser…|同 b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tailssh/recording.go|D +0/−259|Error,Unwrap,newConnID,startNewRecording,notifyControl…|离 b7cc4b827 ≈b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tailssh/server.go|M +169/−336|New,loadOrGenerateHostKey,Start,HostKeys,HandleConnection…|同 b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tailssh/server_helper_unix.go|M +2/−2|chownUserSocket,privilegedPortRestricted|同 b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tailssh/server_helper_windows.go|M +2/−2|chownUserSocket,privilegedPortRestricted|同 b7cc4b827 ≈b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tailssh/session_windows.go|M +2/−2||同 b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tailssh/user.go|M +31/−9|lookupUser,IsRoot,SameAccount|同 b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tailssh/user_unix.go|M +1/−1||同 b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tun_device_unix.go|D +0/−160|newTunDeviceAdapter,File,Read,Write,MTU…|离 b7cc4b827 ≈b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/tailscale/tun_device_windows.go|D +0/−136|newTunDeviceAdapter,File,Read,Write,MTU…|离 b7cc4b827 ≈b7cc4b827|FIX-08 同路径|
|2496 916921c7f|protocol/wireguard/endpoint.go|M +354/−58|NewEndpoint,initialize,newLink,Start,start…|改 38cab3be5|ARCH-01/FIX-01 同路径|
|2496 916921c7f|service/derp/service.go|M +91/−336|Register,NewService,Start,checkMeshKey,startMeshWithHost…|改 38cab3be5|同路径|
|2496 916921c7f|transport/device/device.go|M +28/−17|processInboundBuffers,firstAddresses,isLocalAddress|同 b7cc4b827 ≈b7cc4b827|同路径|
|2496 916921c7f|transport/device/stack.go|M +3/−8|IsLocalAddress,WaitWriteInboundBuffers|改 b7cc4b827 ≈b7cc4b827|同路径|
|2496 916921c7f|transport/device/system.go|M +14/−11|buildTunOptions,UpdateConfiguration,WriteInboundBuffers,Close,configurationAddresses|改 574ef4ffb|同路径|
|2496 916921c7f|transport/device/system_stack.go|M +34/−43|newSystemStackDevice,PathMTU,WriteInboundBuffers,writeBuffers,isLocalDestination…|同 b7cc4b827 ≈b7cc4b827|同路径|
|2496 916921c7f|transport/wireguard/client_bind.go|D +0/−258|NewClientBind,connect,Open,receive,Close…|离 b7cc4b827|ARCH-01/FIX-01 同路径|
|2496 916921c7f|transport/wireguard/device.go|D +0/−74|NewDevice,newStack,deviceAddresses|离 b7cc4b827 ≈b7cc4b827|ARCH-01/FIX-01 同路径|
|2496 916921c7f|transport/wireguard/device_peer_router.go|D +0/−122|newPeerRouter,setPeers,route,writeUnrouted,close…|离 b7cc4b827 ≈b7cc4b827|ARCH-01/FIX-01 同路径|
|2496 916921c7f|transport/wireguard/device_stack.go|D +0/−170|newStackDevice,DialContext,ListenPacket,bindAddress,Inet4Address…|离 b7cc4b827|ARCH-01/FIX-01 同路径|
|2496 916921c7f|transport/wireguard/device_system.go|D +0/−220|newSystemDevice,DialContext,ListenPacket,Inet4Address,Inet6Address…|离 b7cc4b827 ≈b7cc4b827|ARCH-01/FIX-01 同路径|
|2496 916921c7f|transport/wireguard/device_system_stack.go|D +0/−102|newSystemStackDevice,SetDevice,Start,Write,isLocalDestination…|离 b7cc4b827 ≈b7cc4b827|ARCH-01/FIX-01 同路径|
|2496 916921c7f|transport/wireguard/endpoint.go|D +0/−417|NewEndpoint,Initialize,Start,DialContext,ListenPacket…|离 b7cc4b827|ARCH-01/FIX-01 同路径|
|2496 916921c7f|transport/wireguard/endpoint_options.go|D +0/−48||离 b7cc4b827|ARCH-01/FIX-01 同路径|
|2496 916921c7f|transport/wireguard/port.go|D +0/−162|PortAddresses,PortMTU,UpstreamPort,WritePackets,AttachReturn…|离 b7cc4b827|ARCH-01/FIX-01 同路径|
|2497 38cab3be5|adapter/endpoint/adapter.go|M +2/−2|NewAdapter|同 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|adapter/outbound.go|M +23/−0|BindOutboundReference|同 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|adapter/outbound/adapter.go|M +2/−2|NewAdapter|同 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|adapter/outbound/manager.go|M +41/−24|NewManager,Initialize,Outbounds,lookup,Create|同 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|adapter/outbound/reference.go|A +113/−0|BindReference,registerReference,resolveReferences|改 7562c17e6|ARCH-05 route/reference.go|
|2497 38cab3be5|box.go|M +15/−0|New|改 b7cc4b827|JJB-ARCH-00 同路径|
|2497 38cab3be5|common/dialer/detour.go|M +9/−4|NewDetour,Dialer|改 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|common/dialer/dialer.go|M +10/−9|NewWithOptions|同 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|common/httpclient/client.go|M +2/−2|NewTransport|同 b7cc4b827 ≈b7cc4b827|ARCH-06 同路径|
|2497 38cab3be5|dns/transport_adapter.go|M +4/−4|NewTransportAdapterWithLocalOptions,NewTransportAdapterWithRemoteOptions|改 b7cc4b827|FIX-04 同路径|
|2497 38cab3be5|experimental/clashapi/server.go|M +10/−7|NewServer|改 b7cc4b827|同路径|
|2497 38cab3be5|option/experimental.go|M +1/−1||同 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|option/group.go|M +9/−9||改 b7cc4b827|同路径|
|2497 38cab3be5|option/outbound.go|M +1/−1||同 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|option/outbound_reference.go|A +72/−0|UnmarshalJSON,MarshalJSON,DescribeSchema|同 b7cc4b827 ≈b7cc4b827|ARCH-05 route/reference.go|
|2497 38cab3be5|option/route.go|M +7/−7||同 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|option/rule.go|M +2/−2|unmarshalDefaultRuleContext,unmarshalLogicalRuleContext|改 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|option/rule_action.go|M +1/−1|UnmarshalJSONContext|改 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|option/rule_set.go|M +1/−1||同 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|protocol/cloudflare/inbound.go|M +1/−1|NewInbound|同 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|protocol/direct/outbound.go|M +1/−1||同 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|protocol/group/reference.go|A +30/−0|bindMembers|同 b7cc4b827 ≈b7cc4b827|ARCH-05 route/reference.go|
|2497 38cab3be5|protocol/group/selector.go|M +9/−13|NewSelector|改 b7cc4b827 ≈b7cc4b827|JJB-ARCH-03 同路径|
|2497 38cab3be5|protocol/group/urltest.go|M +6/−13|NewURLTest|改 b7cc4b827 ≈b7cc4b827|JJB-ARCH-03 同路径|
|2497 38cab3be5|protocol/openconnect/client.go|M +2/−2|NewEndpoint,buildClientOptions|改 b7cc4b827|同路径|
|2497 38cab3be5|protocol/shadowtls/inbound.go|M +4/−4|NewInbound|同 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|protocol/tailscale/endpoint.go|M +13/−5|NewEndpoint,References|改 7562c17e6|FIX-08 同路径|
|2497 38cab3be5|protocol/tailscale/environment.go|M +1/−1|newEnvironment|改 574ef4ffb|FIX-08 protocol/tailscale/endpoint.go|
|2497 38cab3be5|protocol/tailscale/tailcat_inbound.go|M +1/−1|NewTailcatInbound|改 08ed2b4b0|FIX-08 同路径|
|2497 38cab3be5|protocol/trojan/inbound.go|M +2/−2|NewInbound|同 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|protocol/vless/inbound.go|M +2/−2|NewInbound|同 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|protocol/wireguard/endpoint.go|M +2/−2|NewEndpoint|改 7562c17e6|ARCH-01/FIX-01 同路径|
|2497 38cab3be5|route/reference.go|M +1/−1|NewReferenceManager|改 b7cc4b827 ≈b7cc4b827|ARCH-05 同路径|
|2497 38cab3be5|route/reference_rule.go|M +3/−3|collectRuleReferences|同 b7cc4b827 ≈b7cc4b827|ARCH-05 同路径|
|2497 38cab3be5|route/rule/rule_action.go|M +13/−9|newRuleActionRouteOptions,NewRuleAction|改 b7cc4b827 ≈b7cc4b827|JJB-ARCH-03 同路径|
|2497 38cab3be5|route/rule/rule_default.go|M +4/−4|NewRule|同 b7cc4b827 ≈b7cc4b827|JJB-ARCH-03 同路径|
|2497 38cab3be5|route/rule/rule_set_remote.go|M +12/−2|resolveTransport|同 b7cc4b827 ≈b7cc4b827|JJB-ARCH-03 同路径|
|2497 38cab3be5|service/api/server.go|M +6/−0|NewService|同 b7cc4b827 ≈b7cc4b827|同路径|
|2497 38cab3be5|service/derp/service.go|M +13/−1|NewService,startMeshWithHost|同 b7cc4b827|同路径|
|2497 38cab3be5|service/usbip/client.go|M +1/−1|NewClientService|同 b7cc4b827 ≈b7cc4b827|同路径|
|2498 7562c17e6|adapter/outbound/reference.go|M +5/−3|resolveReferences|同 b7cc4b827|ARCH-05 route/reference.go|
|2498 7562c17e6|option/endpoint.go|M +6/−0|UnmarshalJSONContext|改 b7cc4b827|同路径|
|2498 7562c17e6|option/wireguard.go|M +30/−0|checkPeerFields|改 b7cc4b827 ≈b7cc4b827|ARCH-01/FIX-01 同路径|
|2498 7562c17e6|protocol/tailscale/endpoint.go|M +1/−0|start|改 08ed2b4b0|FIX-08 同路径|
|2498 7562c17e6|protocol/tailscale/exit.go|A +77/−0|DeriveOutbound,newExitNodeStack,UpdateAddresses|同 b7cc4b827 ≈b7cc4b827|FIX-08 protocol/tailscale/endpoint.go|
|2498 7562c17e6|protocol/wireguard/endpoint.go|M +51/−7|NewEndpoint,initialize,close,DetachReturn,judgeFlow|改 b5fa3376b|ARCH-01/FIX-01 同路径|
|2498 7562c17e6|protocol/wireguard/peer.go|A +123/−0|DeriveOutbound,prepare,load,writeInbound,close…|改 b7cc4b827|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2498 7562c17e6|transport/device/peer.go|A +100/−0|NewPeerOutbound,IPOnly,MultiplexEnabled,DialContext,ListenPacketWithDestination…|同 b7cc4b827 ≈b7cc4b827|未定位|
|2499 a5e8a9d92|option/masque.go|M +6/−1|DescribeSchema|改 bc8634055|ARCH-03/FIX-07 同路径|
|2499 a5e8a9d92|protocol/masque/server.go|M +52/−10|NewServerEndpoint,buildAllowedRoutes|同 b7cc4b827|ARCH-03/FIX-07 同路径|
|2499 a5e8a9d92|transport/masque/capsule.go|M +20/−0|parseRoutes,intersectRoutes|同 b7cc4b827 ≈b7cc4b827|ARCH-03/FIX-07 同路径|
|2499 a5e8a9d92|transport/masque/server.go|M +47/−34|NewServer,lookup,Contains,AuthenticatedUsername,handleAddressRequest…|同 b7cc4b827 ≈b7cc4b827|ARCH-03/FIX-07 同路径|
|2500 b5fa3376b|experimental/deprecated/constants.go|M +10/−0||改 b7cc4b827|同路径|
|2500 b5fa3376b|protocol/wireguard/endpoint.go|M +2/−1|NewEndpoint|改 574ef4ffb|ARCH-01/FIX-01 同路径|
|2501 574ef4ffb|common/dialer/default.go|M +13/−2|NewUDPListenerConn,WatchUDPEgress,udpEgressOptions|改 b7cc4b827|同路径|
|2501 574ef4ffb|protocol/tailscale/environment.go|M +1/−0|newEnvironment|改 08ed2b4b0|FIX-08 protocol/tailscale/endpoint.go|
|2501 574ef4ffb|protocol/wireguard/endpoint.go|M +1/−7|newLink|改 b7cc4b827|ARCH-01/FIX-01 同路径|
|2501 574ef4ffb|transport/device/system.go|M +7/−4|buildTunOptions,readLoop,readLoopLinux,readLoopDarwin,readLoopBatch|同 b7cc4b827|同路径|
|2505 b3a595725|common/schannel/schannel_windows.go|M +53/−17|PostHandshake,Shutdown,initializeSecurityContext,runInitializeSecurityContext|同 b7cc4b827 ≈b7cc4b827|同路径|
|2505 b3a595725|common/schannel/syscall_windows.go|M +1/−0|〔略〕|同 b7cc4b827 ≈b7cc4b827|同路径|
|2505 b3a595725|common/schannel/types_windows.go|M +2/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2505 b3a595725|common/schannel/zsyscall_windows.go|M +7/−0|〔略〕|同 b7cc4b827 ≈b7cc4b827|同路径|
|2505 b3a595725|common/tls/windows_client.go|M +33/−0|〔略〕|同 b7cc4b827 ≈b7cc4b827|LXPORT-04 同路径|
|2505 b3a595725|protocol/ssh/outbound.go|M +3/−3|DialContext,ListenPacket|同 b7cc4b827|同路径|
|2506 c29237bd4|common/tls/ech.go|M +3/−0|parseECHClientConfig|改 b7cc4b827 ≈b7cc4b827|LXPORT-04 同路径|
|2506 c29237bd4|common/tls/std_server.go|M +9/−0|NewSTDServer|同 b7cc4b827|LXPORT-04 同路径|
|2508 cb190ae4e|adapter/platform.go|M +1/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2508 cb190ae4e|experimental/libbox/platform.go|M +1/−0|RedirectPacketFileDescriptor|同 b7cc4b827 ≈b7cc4b827|MEM-07 同路径|
|2508 cb190ae4e|experimental/libbox/redirect_linux.go|M +14/−0|CreateAutoRedirect,RedirectListenerFileDescriptor,RedirectPacketFileDescriptor,NewAutoRedirectService|同 b7cc4b827 ≈b7cc4b827|MEM-07 同路径|
|2508 cb190ae4e|protocol/tun/redirect_platform_linux.go|M +1/−0|Start|同 b7cc4b827 ≈b7cc4b827|ARCH-02 同路径|
|2509 08ed2b4b0|protocol/tailscale/endpoint.go|M +19/−1|Start|改 bc8634055|FIX-08 同路径|
|2509 08ed2b4b0|protocol/tailscale/environment.go|M +4/−18|newEnvironment|同 b7cc4b827|FIX-08 protocol/tailscale/endpoint.go|
|2509 08ed2b4b0|protocol/tailscale/tailcat_inbound.go|M +1/−1|Start|改 bc8634055|FIX-08 同路径|
|2509 08ed2b4b0|protocol/tailscale/tailcat_outbound.go|M +1/−1|Start|改 bc8634055|FIX-08 同路径|
|2510 bc8634055|option/ikev2.go|M +8/−8||同 b7cc4b827 ≈b7cc4b827|同路径|
|2510 bc8634055|option/masque.go|M +4/−4|DescribeSchema|改 b7cc4b827|ARCH-03/FIX-07 同路径|
|2510 bc8634055|option/sstp.go|M +1/−1||同 b7cc4b827 ≈b7cc4b827|同路径|
|2510 bc8634055|option/tailcat.go|M +5/−47|MarshalJSON,UnmarshalJSON,DescribeSchema|同 b7cc4b827 ≈b7cc4b827|同路径|
|2510 bc8634055|option/tailscale.go|M +61/−26|DescribeSchema,MarshalJSON,UnmarshalJSONContext|改 b7cc4b827|FIX-08 同路径|
|2510 bc8634055|protocol/masque/client.go|M +1/−1|NewClientEndpoint|改 b7cc4b827|ARCH-03/FIX-07 同路径|
|2510 bc8634055|protocol/tailscale/endpoint.go|M +5/−1|NewEndpoint|改 060c5f051|FIX-08 同路径|
|2510 bc8634055|protocol/tailscale/tailcat_derp.go|M +27/−13|newTailcatDERPOptions,newDERPRegion|同 b7cc4b827|FIX-08 同路径|
|2510 bc8634055|protocol/tailscale/tailcat_inbound.go|M +1/−1|NewTailcatInbound|同 b7cc4b827|FIX-08 同路径|
|2510 bc8634055|protocol/tailscale/tailcat_outbound.go|M +1/−1|NewTailcatOutbound|同 b7cc4b827|FIX-08 同路径|
|2511 060c5f051|protocol/tailscale/endpoint.go|M +1/−1|start|改 b7cc4b827|FIX-08 同路径|
|2515 cee6cf1bf|experimental/libbox/overlay/cpu_arm64_ios.go|A +14/−0|osInit|同 b7cc4b827 ≈b7cc4b827|MEM-07 experimental/libbox/command_server.go|
|2516 744473e94|adapter/netbird.go|A +86/−0|const,SubscribeNetBirdStatus,StartNetBirdPing,SetNetBirdExitNode,SetNetBirdNetworks…|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|adapter/vpn.go|M +27/−8|State,SetAddresses|同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|cmd/sing-box/cmd_api_netbird.go|A +32/−0|init,fetchNetBirdStatus|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|cmd/sing-box/cmd_api_netbird_exit_node.go|A +64/−0|init,runAPINetBirdExitNode,formatNetBirdActiveExitNode|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|cmd/sing-box/cmd_api_netbird_exit_node_clear.go|A +34/−0|init,runAPINetBirdExitNodeClear|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|cmd/sing-box/cmd_api_netbird_exit_node_list.go|A +65/−0|init,runAPINetBirdExitNodeList|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|cmd/sing-box/cmd_api_netbird_exit_node_reset.go|A +34/−0|init,runAPINetBirdExitNodeReset|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|cmd/sing-box/cmd_api_netbird_exit_node_set.go|A +47/−0|init,runAPINetBirdExitNodeSet|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|cmd/sing-box/cmd_api_netbird_login.go|A +33/−0|init,runAPINetBirdLogin|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|cmd/sing-box/cmd_api_netbird_logout.go|A +33/−0|init,runAPINetBirdLogout|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|cmd/sing-box/cmd_api_netbird_network.go|A +100/−0|init,runAPINetBirdNetworkList,runAPINetBirdSetNetworks|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|cmd/sing-box/cmd_api_netbird_peer.go|A +180/−0|init,netbirdPeerEntries,resolveNetBirdPeer,newNetBirdAmbiguousPeerError,sortNetBirdPeerEntries…|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|cmd/sing-box/cmd_api_netbird_peer_list.go|A +49/−0|init,runAPINetBirdPeerList|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|cmd/sing-box/cmd_api_netbird_peer_show.go|A +61/−0|init,runAPINetBirdPeerShow|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|cmd/sing-box/cmd_api_netbird_ping.go|A +134/−0|init,runAPINetBirdPing,formatNetBirdPong|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|cmd/sing-box/cmd_api_vpn.go|M +5/−0|newVPNCommand|同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|cmd/sing-box/cmd_api_vpn_auth.go|M +59/−10|current,watchChallenge,displayedChallenge,useDeviceCode,authenticate…|同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|cmd/sing-box/cmd_api_vpn_auth_browser.go|M +32/−6|openURLInBrowser,promptVPNOpenURL,promptOpenURL|同 b7cc4b827|同路径|
|2516 744473e94|cmd/sing-box/cmd_api_vpn_status.go|M +7/−1|writeStatus|同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|constant/dns.go|M +1/−0||改 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|constant/proxy.go|M +3/−0|ProxyDisplayName|改 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|constant/vpn.go|M +1/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|daemon/started_service.go|M +1/−1||改 b7cc4b827|MEM-07 同路径|
|2516 744473e94|daemon/started_service.pb.go|M +1428/−264|GetUsername,GetLocalURL,GetSupportsDeviceCode,GetDeviceCode,isVPNAuthChallenge_Challenge…|改 b7cc4b827|MEM-07 同路径|
|2516 744473e94|daemon/started_service_grpc.pb.go|M +249/−9|StartTailscaleSSHSession,SubscribeNetBirdStatus,StartNetBirdPing,SetNetBirdExitNode,SetNetBirdNetworks…|改 b7cc4b827|MEM-07 同路径|
|2516 744473e94|daemon/started_service_netbird.go|A +208/−0|resolveNetBirdEndpoint,findNetBirdEndpoint,SubscribeNetBirdStatus,netbirdStatusToProto,netbirdNetworkToProto…|同 b7cc4b827 ≈b7cc4b827|MEM-07 daemon/started_service.go|
|2516 744473e94|daemon/started_service_vpn.go|M +50/−6|isRemoteClient,subscribeVPNStatus,vpnEndpointStatusToProto,applyVPNLoginPage,SubmitVPNAuthResponse|同 b7cc4b827 ≈b7cc4b827|MEM-07 同路径|
|2516 744473e94|daemon/started_service_vpn_legacy.go|M +1/−1|SubscribeOpenVPNStatus|同 b7cc4b827 ≈b7cc4b827|MEM-07 同路径|
|2516 744473e94|experimental/libbox/command_client.go|M +114/−0|SubscribeTailscaleStatus,SubscribeNetBirdStatus,StartTailscalePing,SetNetBirdExitNode,SetNetBirdNetworks…|改 b7cc4b827|MEM-07 同路径|
|2516 744473e94|experimental/libbox/command_types_netbird.go|A +152/−0|netbirdEndpointStatusFromGRPC,netbirdNetworkFromGRPC,netbirdPeerFromGRPC|同 b7cc4b827 ≈b7cc4b827|MEM-07 experimental/libbox/command_server.go|
|2516 744473e94|experimental/libbox/command_types_netbird_ping.go|A +30/−0|netbirdPingResultFromGRPC|同 b7cc4b827 ≈b7cc4b827|MEM-07 experimental/libbox/command_server.go|
|2516 744473e94|experimental/libbox/command_types_vpn.go|M +49/−17|SubmitVPNBrowserResponse,RequestVPNDeviceCode,vpnAuthChallengeFromGRPC|同 b7cc4b827 ≈b7cc4b827|MEM-07 同路径|
|2516 744473e94|experimental/locale/locale.go|M +8/−0|VPNStateText|同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_ar.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_bg.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_bn.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_ca.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_cs.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_da.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_de.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_el.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_es.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_es_419.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_fa.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_fi.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_fr.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_fr_CA.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_gu.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_he.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_hi.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_hr.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_hu.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_id.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_it.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_ja.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_kk.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_kn.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_ko.go|M +3/−0|s을|同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_lt.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_ml.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_mr.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_ms.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_nb.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_nl.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_or.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_pa.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_pl.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_pt_BR.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_pt_PT.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_ro.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_ru.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_sk.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_sl.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_sv.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_ta.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_te.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_th.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_tr.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_uk.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_ur.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_vi.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_zh_HK.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_zh_Hans.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|experimental/locale/locale_zh_Hant.go|M +3/−0||同 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|include/netbird.go|A +17/−0|registerNetBirdEndpoint,registerNetBirdTransport|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|include/netbird_stub.go|A +27/−0|registerNetBirdEndpoint,registerNetBirdTransport|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|include/registry.go|M +2/−0|EndpointRegistry,DNSTransportRegistry|改 b7cc4b827 ≈b7cc4b827|同路径|
|2516 744473e94|option/netbird.go|A +32/−0||同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|protocol/netbird/dns_transport.go|A +171/−0|RegisterTransport,NewDNSTransport,Start,References,Reset…|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|protocol/netbird/endpoint.go|A +564/−0|RegisterEndpoint,NewEndpoint,References,Start,start…|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|protocol/netbird/environment.go|A +109/−0|newEnvironment,DialContext,ListenPacket|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|protocol/netbird/exit.go|A +83/−0|DeriveOutbound,newExitNodeStack,UpdateAddresses|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|protocol/netbird/peer.go|A +198/−0|SubscribeNetBirdStatus,SetNetBirdExitNode,SetNetBirdNetworks,Login,Logout…|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|protocol/netbird/ping.go|A +64/−0|StartNetBirdPing,ping,convertPingResult|同 b7cc4b827 ≈b7cc4b827|未定位|
|2516 744473e94|protocol/netbird/status.go|A +83/−0|VPNStatus,vpnStatus,StatusUpdated,CompleteAuthChallenge,RequestDeviceCode…|同 b7cc4b827 ≈b7cc4b827|未定位|
|2517 b7cc4b827|adapter/endpoint/adapter.go|M +2/−2|NewAdapter|同  ≈38cab3be5|同路径|
|2517 b7cc4b827|adapter/netbird.go|A +86/−0|const,SubscribeNetBirdStatus,StartNetBirdPing,SetNetBirdExitNode,SetNetBirdNetworks…|同  ≈744473e94|未定位|
|2517 b7cc4b827|adapter/outbound.go|M +23/−0|BindOutboundReference|同  ≈38cab3be5|同路径|
|2517 b7cc4b827|adapter/outbound/adapter.go|M +2/−2|NewAdapter|同  ≈38cab3be5|同路径|
|2517 b7cc4b827|adapter/outbound/manager.go|M +41/−24|NewManager,Initialize,Outbounds,lookup,Create|同  ≈38cab3be5|同路径|
|2517 b7cc4b827|adapter/outbound/reference.go|A +115/−0|BindReference,registerReference,resolveReferences|同 |ARCH-05 route/reference.go|
|2517 b7cc4b827|adapter/platform.go|M +1/−0||同  ≈cb190ae4e|同路径|
|2517 b7cc4b827|adapter/tailscale.go|M +1/−0|StderrFD|同 2d6273d73 ≈2d6273d73|FIX-08 同路径|
|2517 b7cc4b827|adapter/vpn.go|M +27/−8|State,SetAddresses|同  ≈744473e94|同路径|
|2517 b7cc4b827|box.go|M +20/−0|New,Close|同 |JJB-ARCH-00 同路径|
|2517 b7cc4b827|box_lx.go|M +6/−6|applyLXOptions,detourNodes,warnChainGroups|同 b84217b82|未定位|
|2517 b7cc4b827|box_lx_detour.go|M +1/−1|withoutIgnoredDialFields|同 |未定位|
|2517 b7cc4b827|box_lx_handshake_detour.go|M +3/−3|dialsThrough|同 |未定位|
|2517 b7cc4b827|cmd/sing-box/cmd_api_netbird.go|A +32/−0|init,fetchNetBirdStatus|同  ≈744473e94|未定位|
|2517 b7cc4b827|cmd/sing-box/cmd_api_netbird_exit_node.go|A +64/−0|init,runAPINetBirdExitNode,formatNetBirdActiveExitNode|同  ≈744473e94|未定位|
|2517 b7cc4b827|cmd/sing-box/cmd_api_netbird_exit_node_clear.go|A +34/−0|init,runAPINetBirdExitNodeClear|同  ≈744473e94|未定位|
|2517 b7cc4b827|cmd/sing-box/cmd_api_netbird_exit_node_list.go|A +65/−0|init,runAPINetBirdExitNodeList|同  ≈744473e94|未定位|
|2517 b7cc4b827|cmd/sing-box/cmd_api_netbird_exit_node_reset.go|A +34/−0|init,runAPINetBirdExitNodeReset|同  ≈744473e94|未定位|
|2517 b7cc4b827|cmd/sing-box/cmd_api_netbird_exit_node_set.go|A +47/−0|init,runAPINetBirdExitNodeSet|同  ≈744473e94|未定位|
|2517 b7cc4b827|cmd/sing-box/cmd_api_netbird_login.go|A +33/−0|init,runAPINetBirdLogin|同  ≈744473e94|未定位|
|2517 b7cc4b827|cmd/sing-box/cmd_api_netbird_logout.go|A +33/−0|init,runAPINetBirdLogout|同  ≈744473e94|未定位|
|2517 b7cc4b827|cmd/sing-box/cmd_api_netbird_network.go|A +100/−0|init,runAPINetBirdNetworkList,runAPINetBirdSetNetworks|同  ≈744473e94|未定位|
|2517 b7cc4b827|cmd/sing-box/cmd_api_netbird_peer.go|A +180/−0|init,netbirdPeerEntries,resolveNetBirdPeer,newNetBirdAmbiguousPeerError,sortNetBirdPeerEntries…|同  ≈744473e94|未定位|
|2517 b7cc4b827|cmd/sing-box/cmd_api_netbird_peer_list.go|A +49/−0|init,runAPINetBirdPeerList|同  ≈744473e94|未定位|
|2517 b7cc4b827|cmd/sing-box/cmd_api_netbird_peer_show.go|A +61/−0|init,runAPINetBirdPeerShow|同  ≈744473e94|未定位|
|2517 b7cc4b827|cmd/sing-box/cmd_api_netbird_ping.go|A +134/−0|init,runAPINetBirdPing,formatNetBirdPong|同  ≈744473e94|未定位|
|2517 b7cc4b827|cmd/sing-box/cmd_api_vpn.go|M +5/−0|newVPNCommand|同  ≈744473e94|同路径|
|2517 b7cc4b827|cmd/sing-box/cmd_api_vpn_auth.go|M +59/−10|current,watchChallenge,displayedChallenge,useDeviceCode,authenticate…|同  ≈744473e94|同路径|
|2517 b7cc4b827|cmd/sing-box/cmd_api_vpn_auth_browser.go|M +40/−10|promptVPNBrowserCookies,openURLInBrowser,promptVPNOpenURL,promptOpenURL|同 |同路径|
|2517 b7cc4b827|cmd/sing-box/cmd_api_vpn_status.go|M +7/−1|writeStatus|同  ≈744473e94|同路径|
|2517 b7cc4b827|cmd/sing-box/cmd_merge.go|M +3/−0|mergeTLSInboundOptions|同 2d6273d73 ≈2d6273d73|同路径|
|2517 b7cc4b827|cmd/sing-box/cmd_run.go|M +1/−1|run|同  ≈f78d3958c|同路径|
|2517 b7cc4b827|common/badhttp/badhttp.go|M +15/−0|URLSetPath,FormatHost,FormatHostPort|同  ≈0f829e32f|同路径|
|2517 b7cc4b827|common/dialer/default.go|M +42/−8|listenSerialInterfacePacket,UDPListenerControl,ListenUDP,NewUDPListenerConn,WatchUDPEgress…|同 |同路径|
|2517 b7cc4b827|common/dialer/detour.go|M +9/−4|NewDetour,Dialer|同  ≈38cab3be5|同路径|
|2517 b7cc4b827|common/dialer/dialer.go|M +10/−9|NewWithOptions|同  ≈38cab3be5|同路径|
|2517 b7cc4b827|common/dialer/udp_listener.go|D +0/−9||离  ≈916921c7f|同路径|
|2517 b7cc4b827|common/httpclient/client.go|M +2/−2|NewTransport|同  ≈38cab3be5|ARCH-06 同路径|
|2517 b7cc4b827|common/leakcheck/check.go|A +178/−0|CurrentSession,Start,WatchClose,Finish,Dump…|同 |未定位|
|2517 b7cc4b827|common/lxmtu/graph.go|M +3/−3|capacityOf,detourOf|同 db0d3d351|未定位|
|2517 b7cc4b827|common/networkquality/networkquality.go|M +53/−51|measureParallel,measureDirection,collectProbeRound,runProbe|同 2d6273d73 ≈2d6273d73|同路径|
|2517 b7cc4b827|common/osuser/group_ids.go|A +56/−0|GetGroupIds,getGroupIdsWithId,parseGroupIds|同  ≈916921c7f|未定位|
|2517 b7cc4b827|common/osuser/user.go|A +193/−0|LookupByUsernameWithShell,lookup,checkGetentInput,userLookupGetent,getentFallback…|同  ≈916921c7f|未定位|
|2517 b7cc4b827|common/schannel/schannel_windows.go|M +53/−17|PostHandshake,Shutdown,initializeSecurityContext,runInitializeSecurityContext|同  ≈b3a595725|同路径|
|2517 b7cc4b827|common/schannel/syscall_windows.go|M +1/−0|〔略〕|同  ≈b3a595725|同路径|
|2517 b7cc4b827|common/schannel/types_windows.go|M +2/−0||同  ≈b3a595725|同路径|
|2517 b7cc4b827|common/schannel/zsyscall_windows.go|M +7/−0|〔略〕|同  ≈b3a595725|同路径|
|2517 b7cc4b827|common/sniff/stun.go|M +1/−1||同  ≈916921c7f|同路径|
|2517 b7cc4b827|common/tls/client.go|M +13/−0|resolveServerName|同  ≈0f829e32f|LXPORT-04 同路径|
|2517 b7cc4b827|common/tls/ech.go|M +3/−0|parseECHClientConfig|同  ≈c29237bd4|LXPORT-04 同路径|
|2517 b7cc4b827|common/tls/std_client.go|M +3/−8|NewSTDClient|同  ≈0f829e32f|LXPORT-04 同路径|
|2517 b7cc4b827|common/tls/std_server.go|M +17/−5|NewSTDServer|同 2d6273d73|LXPORT-04 同路径|
|2517 b7cc4b827|common/tls/system_client_engine.go|M +3/−8|newSystemTLSConfig|同  ≈0f829e32f|LXPORT-04 同路径|
|2517 b7cc4b827|common/tls/utls_client.go|M +3/−8|NewUTLSClient|同  ≈0f829e32f|LXPORT-04 同路径|
|2517 b7cc4b827|common/tls/windows_client.go|M +33/−0|〔略〕|同  ≈b3a595725|LXPORT-04 同路径|
|2517 b7cc4b827|common/winutil/conpty/conpty_windows.go|A +118/−0|NewPseudoConsole,Resize,Close,ConfigureStartupInfo,OutputPipe…|同  ≈916921c7f|未定位|
|2517 b7cc4b827|common/winutil/mksyscall.go|A +13/−0|int32,Copyright,dsGetDcName,expandEnvironmentStringsForUser,loadUserProfile…|同  ≈916921c7f|未定位|
|2517 b7cc4b827|common/winutil/startupinfo_windows.go|A +196/−0|Close,Resolve,canBeInherited,SetStdHandles,makeAttrs…|同  ≈916921c7f|未定位|
|2517 b7cc4b827|common/winutil/userprofile_windows.go|A +196/−0|LoadUserProfile,Close,getRoamingProfilePath,getComputerAndUserName|同  ≈916921c7f|未定位|
|2517 b7cc4b827|common/winutil/winenv/winenv_windows.go|A +20/−0|IsDomainJoined|同  ≈916921c7f|未定位|
|2517 b7cc4b827|common/winutil/winutil_windows.go|A +202/−0|IsCurrentProcessElevated,NewEnvBlock,AllocateContiguousBuffer,alignUp,SetNTString…|同  ≈916921c7f|未定位|
|2517 b7cc4b827|common/winutil/zsyscall_windows.go|A +90/−0|errnoErr,dsGetDcName,netValidateName,expandEnvironmentStringsForUser,loadUserProfile…|同  ≈916921c7f|未定位|
|2517 b7cc4b827|constant/dns.go|M +1/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|constant/proxy.go|M +3/−0|ProxyDisplayName|同 7f7f00575 ≈744473e94|同路径|
|2517 b7cc4b827|constant/timeout.go|M +0/−1||同  ≈f78d3958c|同路径|
|2517 b7cc4b827|constant/vpn.go|M +1/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|daemon/instance.go|M +2/−0|newInstance|同 c74cc1e67 ≈f78d3958c|MEM-07 同路径|
|2517 b7cc4b827|daemon/started_service.go|M +33/−6|NewStartedService,followInstance,StartOrReloadService,Close,closeInstance…|同 e0dee8a67|MEM-07 同路径|
|2517 b7cc4b827|daemon/started_service.pb.go|M +1673/−509|GetUsername,GetLocalURL,GetSupportsDeviceCode,GetDeviceCode,isVPNAuthChallenge_Challenge…|改 4c49b0ad0|MEM-07 同路径|
|2517 b7cc4b827|daemon/started_service_grpc.pb.go|M +251/−11|StartTailscaleSSHSession,SubscribeNetBirdStatus,StartNetBirdPing,SetNetBirdExitNode,SetNetBirdNetworks…|改 68dc25007|MEM-07 同路径|
|2517 b7cc4b827|daemon/started_service_netbird.go|A +208/−0|resolveNetBirdEndpoint,findNetBirdEndpoint,SubscribeNetBirdStatus,netbirdStatusToProto,netbirdNetworkToProto…|同  ≈744473e94|MEM-07 daemon/started_service.go|
|2517 b7cc4b827|daemon/started_service_taildrop.go|M +7/−0|SendTaildropFiles|同  ≈a4135950e|MEM-07 同路径|
|2517 b7cc4b827|daemon/started_service_vpn.go|M +50/−6|isRemoteClient,subscribeVPNStatus,vpnEndpointStatusToProto,applyVPNLoginPage,SubmitVPNAuthResponse|同  ≈744473e94|MEM-07 同路径|
|2517 b7cc4b827|daemon/started_service_vpn_legacy.go|M +1/−1|SubscribeOpenVPNStatus|同  ≈744473e94|MEM-07 同路径|
|2517 b7cc4b827|dns/extension_edns0_tcp_keepalive.go|A +49/−0|SetTCPKeepalive,StripTCPKeepalive|同 2d6273d73 ≈2d6273d73|JJB-ARCH-05 dns/router.go|
|2517 b7cc4b827|dns/transport/fakeip/fakeip.go|M +5/−1|Reset|同 2d6273d73 ≈2d6273d73|FIX-04 同路径|
|2517 b7cc4b827|dns/transport/https.go|M +6/−16|NewHTTPS|同  ≈0f829e32f|FIX-04 同路径|
|2517 b7cc4b827|dns/transport/multiplexer.go|M +4/−10|readSingle,writePooled,dialConn|同 2d6273d73 ≈2d6273d73|FIX-04 同路径|
|2517 b7cc4b827|dns/transport/quic/http3.go|M +6/−16|NewHTTP3|同  ≈0f829e32f|FIX-04 同路径|
|2517 b7cc4b827|dns/transport/tcp.go|M +4/−44|readMessage,writeMessage,setEDNS0TCPKeepalive,stripEDNS0TCPKeepalive|同 2d6273d73 ≈2d6273d73|FIX-04 同路径|
|2517 b7cc4b827|dns/transport_adapter.go|M +6/−6|NewTransportAdapterWithLocalOptions,NewTransportAdapterWithRemoteOptions|同 |FIX-04 同路径|
|2517 b7cc4b827|experimental/boxdd/crash_report.go|M +15/−2|ListCrashReports,ReadCrashReport|同  ≈5529ea58e|同路径|
|2517 b7cc4b827|experimental/boxdd/desktop_service.go|M +2/−2|StartService|同  ≈916921c7f|同路径|
|2517 b7cc4b827|experimental/boxdd/desktop_service.pb.go|M +22/−4|GetIsRead,GetSubtype,GetContent,GetIsBinary|同  ≈5529ea58e|同路径|
|2517 b7cc4b827|experimental/boxdd/oom_report.go|M +3/−1|ListOOMReports|同  ≈5529ea58e|同路径|
|2517 b7cc4b827|experimental/boxdd/power_report.go|M +3/−1|ListPowerReports|同  ≈5529ea58e|同路径|
|2517 b7cc4b827|experimental/boxdd/report.go|M +0/−23|deleteReportsForUser,reportTime|同  ≈5529ea58e|同路径|
|2517 b7cc4b827|experimental/boxdd/server.go|M +3/−2|newDaemon|同  ≈5529ea58e|同路径|
|2517 b7cc4b827|experimental/boxdd/settings.go|M +3/−2|updateDaemonSettings|同  ≈916921c7f|同路径|
|2517 b7cc4b827|experimental/boxdd/snapshot.go|M +4/−3|saveOwner,saveStartOptions|同  ≈916921c7f|同路径|
|2517 b7cc4b827|experimental/clashapi/server.go|M +27/−8|NewServer,Start,webSocketOrigin|同 2d6273d73|同路径|
|2517 b7cc4b827|experimental/deprecated/constants.go|M +20/−9|MessageWithLink|同 491823408|同路径|
|2517 b7cc4b827|experimental/desktop/report.go|A +38/−0|ReadReportInfo,IsCrashReportAttachment|同  ≈5529ea58e|未定位|
|2517 b7cc4b827|〔略〕|M +2/−2||同  ≈916921c7f|同路径|
|2517 b7cc4b827|experimental/libbox/command_client.go|M +114/−72|SubscribeTailscaleStatus,SubscribeNetBirdStatus,StartTailscalePing,SetNetBirdExitNode,SetNetBirdNetworks…|同 |MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/command_client_reports.go|M +8/−3|ListReports,ReadReport|同 |MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/command_client_taildrop.go|A +128/−0|SendTaildropFiles,uploadTaildropFiles|同  ≈a4135950e|MEM-07 experimental/libbox/command_server.go|
|2517 b7cc4b827|experimental/libbox/command_connections.go|M +1/−1|matchesTerm|同  ≈deb301cd7|MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/command_reports_windows.go|M +37/−40|forEachReport,reportTimestamp,ReadReport,readReportPreview,sendReportFile|同 |MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/command_server.go|M +25/−9|newCommandServer,serve,Close,StartOrReloadService|同 1e104e6ca|MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/command_server_windows.go|M +12/−8|NewWindowsCommandServer,Start,saveOwner,claimLocked,migrateWindowsLegacyFiles…|同 |MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/command_settings_windows.go|M +3/−3|SetInsecureModeEnabled,SetReportSettings|同  ≈916921c7f|MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/command_types_netbird.go|A +152/−0|netbirdEndpointStatusFromGRPC,netbirdNetworkFromGRPC,netbirdPeerFromGRPC|同  ≈744473e94|MEM-07 experimental/libbox/command_server.go|
|2517 b7cc4b827|experimental/libbox/command_types_netbird_ping.go|A +30/−0|netbirdPingResultFromGRPC|同  ≈744473e94|MEM-07 experimental/libbox/command_server.go|
|2517 b7cc4b827|experimental/libbox/command_types_taildrop.go|M +3/−41|WriteChunk,FinishFile,finishSend|同  ≈a4135950e|MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/command_types_vpn.go|M +49/−17|SubmitVPNBrowserResponse,RequestVPNDeviceCode,vpnAuthChallengeFromGRPC|同  ≈744473e94|MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/debug.go|M +4/−9|TriggerGoHang|同  ≈5529ea58e|MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/fdroid_mirrors.go|M +12/−12||同 2d6273d73 ≈2d6273d73|MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/internal/desktop/service.pb.go|M +22/−4|GetEncrypt,GetFullContent,GetIsRead,GetSubtype|改 3d9cbd124|MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/leak_report.go|A +96/−0|invalidateLeakReports,NewLeakReporter|同 |MEM-07 experimental/libbox/command_server.go|
|2517 b7cc4b827|experimental/libbox/log.go|M +14/−14|archiveCrashReport|同 |MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/native_shell_session.go|M +7/−0|MasterFD,StderrFD|同 2d6273d73 ≈2d6273d73|MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/oom_report.go|M +12/−8|OOMRecorderOptions,writeRuntimeSnapshot|同 c641e4f0f ≈5529ea58e|MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/overlay/cpu_arm64_ios.go|A +14/−0|osInit|同  ≈cee6cf1bf|MEM-07 experimental/libbox/command_server.go|
|2517 b7cc4b827|experimental/libbox/platform.go|M +1/−0|RedirectPacketFileDescriptor|同  ≈cb190ae4e|MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/redirect_linux.go|M +14/−0|CreateAutoRedirect,RedirectListenerFileDescriptor,RedirectPacketFileDescriptor,NewAutoRedirectService|同  ≈cb190ae4e|MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/report.go|M +50/−28|baseReportMetadata,writeReportFile,writeReportMetadata,copyConfigSnapshotFrom,readPlatformSnapshot…|同 0cb5f16b9 ≈5529ea58e|MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/setup.go|M +3/−0|invalidateLeakReports|同  ≈5529ea58e|MEM-07 同路径|
|2517 b7cc4b827|experimental/libbox/ssh_shell.go|M +2/−0|StderrFD|同 2d6273d73 ≈2d6273d73|MEM-07 同路径|
|2517 b7cc4b827|experimental/locale/locale.go|M +8/−0|VPNStateText|同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_ar.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_bg.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_bn.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_ca.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_cs.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_da.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_de.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_el.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_es.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_es_419.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_fa.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_fi.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_fr.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_fr_CA.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_gu.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_he.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_hi.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_hr.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_hu.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_id.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_it.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_ja.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_kk.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_kn.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_ko.go|M +3/−0|s을|同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_lt.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_ml.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_mr.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_ms.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_nb.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_nl.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_or.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_pa.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_pl.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_pt_BR.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_pt_PT.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_ro.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_ru.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_sk.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_sl.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_sv.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_ta.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_te.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_th.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_tr.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_uk.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_ur.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_vi.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_zh_HK.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_zh_Hans.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|experimental/locale/locale_zh_Hant.go|M +3/−0||同  ≈744473e94|同路径|
|2517 b7cc4b827|include/netbird.go|A +17/−0|registerNetBirdEndpoint,registerNetBirdTransport|同  ≈744473e94|未定位|
|2517 b7cc4b827|include/netbird_stub.go|A +27/−0|registerNetBirdEndpoint,registerNetBirdTransport|同  ≈744473e94|未定位|
|2517 b7cc4b827|include/registry.go|M +2/−0|EndpointRegistry,DNSTransportRegistry|同  ≈744473e94|同路径|
|2517 b7cc4b827|option/api.go|M +1/−1||同 2d6273d73 ≈2d6273d73|同路径|
|2517 b7cc4b827|option/endpoint.go|M +7/−1|UnmarshalJSONContext|同 |同路径|
|2517 b7cc4b827|option/experimental.go|M +1/−1||同  ≈38cab3be5|同路径|
|2517 b7cc4b827|option/group.go|M +9/−9|false|同 6cab9314b|同路径|
|2517 b7cc4b827|option/ikev2.go|M +8/−8||同  ≈bc8634055|同路径|
|2517 b7cc4b827|option/masque.go|M +9/−4|DescribeSchema|同 |ARCH-03/FIX-07 同路径|
|2517 b7cc4b827|option/masque_client_lx.go|M +3/−3|ExpandLXProfile|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2517 b7cc4b827|option/masque_handshake_detour_lx.go|M +1/−1|checkHandshakeDetour|改 e1b6025a6|ARCH-03/FIX-07 transport/masque/client.go|
|2517 b7cc4b827|option/netbird.go|A +32/−0||同  ≈744473e94|未定位|
|2517 b7cc4b827|option/outbound.go|M +1/−1||同  ≈38cab3be5|同路径|
|2517 b7cc4b827|option/outbound_reference.go|A +72/−0|UnmarshalJSON,MarshalJSON,DescribeSchema|同  ≈38cab3be5|ARCH-05 route/reference.go|
|2517 b7cc4b827|option/outbound_reference_lx.go|A +12/−0|OutboundTagsLx|同 |ARCH-05 route/reference.go|
|2517 b7cc4b827|option/renamed_keys_lx.go|A +27/−0|explainRenamedKeyLx|同 |未定位|
|2517 b7cc4b827|option/route.go|M +7/−7||同  ≈38cab3be5|同路径|
|2517 b7cc4b827|option/rule.go|M +2/−2|unmarshalDefaultRuleContext,unmarshalLogicalRuleContext|同  ≈38cab3be5|同路径|
|2517 b7cc4b827|option/rule_action.go|M +1/−1|UnmarshalJSONContext|同  ≈38cab3be5|同路径|
|2517 b7cc4b827|option/rule_set.go|M +1/−1||同  ≈38cab3be5|同路径|
|2517 b7cc4b827|option/sstp.go|M +1/−1||同  ≈bc8634055|同路径|
|2517 b7cc4b827|option/tailcat.go|M +5/−47|MarshalJSON,UnmarshalJSON,DescribeSchema|同  ≈bc8634055|同路径|
|2517 b7cc4b827|option/tailscale.go|M +61/−21|DescribeSchema,MarshalJSON,UnmarshalJSONContext|同 |FIX-08 同路径|
|2517 b7cc4b827|option/wireguard.go|M +30/−0|checkPeerFields|同  ≈7562c17e6|ARCH-01/FIX-01 同路径|
|2517 b7cc4b827|protocol/chain/rewrite.go|M +2/−2|groupMembers|同 416efcd26|未定位|
|2517 b7cc4b827|protocol/cloudflare/inbound.go|M +1/−1|NewInbound|同  ≈38cab3be5|同路径|
|2517 b7cc4b827|protocol/direct/outbound.go|M +1/−1||同  ≈38cab3be5|同路径|
|2517 b7cc4b827|protocol/dns/handle.go|M +8/−4|NewDNSConnection,writeStreamResponse|同 2d6273d73 ≈2d6273d73|JJB-ARCH-05 同路径|
|2517 b7cc4b827|protocol/group/reference.go|A +30/−0|bindMembers|同  ≈38cab3be5|ARCH-05 route/reference.go|
|2517 b7cc4b827|protocol/group/selector.go|M +9/−13|NewSelector|同  ≈38cab3be5|JJB-ARCH-03 同路径|
|2517 b7cc4b827|protocol/group/urltest.go|M +6/−13|NewURLTest|同 70c151d91 ≈38cab3be5|JJB-ARCH-03 同路径|
|2517 b7cc4b827|protocol/ikev2/client.go|M +0/−1|readLoop|同  ≈916921c7f|同路径|
|2517 b7cc4b827|protocol/ikev2/server.go|M +0/−1|readLoop|同  ≈916921c7f|同路径|
|2517 b7cc4b827|protocol/impair/outbound.go|M +2/−2|New|同 |未定位|
|2517 b7cc4b827|protocol/masque/client.go|M +3/−17|NewClientEndpoint,WriteInboundBuffers,WaitWriteInboundBuffers|同 |ARCH-03/FIX-07 同路径|
|2517 b7cc4b827|protocol/masque/handshake_detour_lx.go|M +6/−2|openCarrier|改 911c7ab3f|ARCH-03/FIX-07 transport/masque/client.go|
|2517 b7cc4b827|protocol/masque/server.go|M +54/−16|NewServerEndpoint,buildAllowedRoutes,NewConnection|同 |ARCH-03/FIX-07 同路径|
|2517 b7cc4b827|protocol/naive/inbound.go|M +1/−1|newConnection|同  ≈69cd4bdcb|同路径|
|2517 b7cc4b827|protocol/naive/inbound_conn.go|M +22/−40|readWithPadding,writerMTU|同 2d6273d73 ≈2d6273d73|同路径|
|2517 b7cc4b827|protocol/netbird/dns_transport.go|A +171/−0|RegisterTransport,NewDNSTransport,Start,References,Reset…|同  ≈744473e94|未定位|
|2517 b7cc4b827|protocol/netbird/endpoint.go|A +564/−0|RegisterEndpoint,NewEndpoint,References,Start,start…|同  ≈744473e94|未定位|
|2517 b7cc4b827|protocol/netbird/environment.go|A +109/−0|newEnvironment,DialContext,ListenPacket|同  ≈744473e94|未定位|
|2517 b7cc4b827|protocol/netbird/exit.go|A +83/−0|DeriveOutbound,newExitNodeStack,UpdateAddresses|同  ≈744473e94|未定位|
|2517 b7cc4b827|protocol/netbird/peer.go|A +198/−0|SubscribeNetBirdStatus,SetNetBirdExitNode,SetNetBirdNetworks,Login,Logout…|同  ≈744473e94|未定位|
|2517 b7cc4b827|protocol/netbird/ping.go|A +64/−0|StartNetBirdPing,ping,convertPingResult|同  ≈744473e94|未定位|
|2517 b7cc4b827|protocol/netbird/status.go|A +83/−0|VPNStatus,vpnStatus,StatusUpdated,CompleteAuthChallenge,RequestDeviceCode…|同  ≈744473e94|未定位|
|2517 b7cc4b827|protocol/openconnect/client.go|M +2/−3|NewEndpoint,buildClientOptions,readLoop|同 378d4b2ac|同路径|
|2517 b7cc4b827|protocol/openvpn/client.go|M +0/−1|readLoop|同 378d4b2ac ≈916921c7f|同路径|
|2517 b7cc4b827|protocol/openvpn/dns_transport.go|M +2/−8|createResolver|同  ≈0f829e32f|同路径|
|2517 b7cc4b827|protocol/openvpn/server.go|M +9/−44|ReadFrom,WriteTo,Start,readLoop|同  ≈916921c7f|同路径|
|2517 b7cc4b827|protocol/shadowtls/inbound.go|M +4/−4|NewInbound|同  ≈38cab3be5|同路径|
|2517 b7cc4b827|protocol/ssh/outbound.go|M +47/−8|Start,ListenPacket,NotifyClose,LocalAddr,RemoteAddr|同 |同路径|
|2517 b7cc4b827|protocol/sstp/endpoint.go|M +0/−1|startReading|同  ≈916921c7f|同路径|
|2517 b7cc4b827|protocol/tailscale/certificate.go|M +4/−4|Get|同  ≈916921c7f|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/certificate_provider.go|M +25/−53|NewCertificateProvider,References|同 |FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/connect_deadline_lx.go|D +0/−20|connectContextLx|离 |FIX-08 protocol/tailscale/endpoint.go|
|2517 b7cc4b827|protocol/tailscale/control_https_lx.go|D +0/−28|init,setForceNoise443Default|离 |FIX-08 protocol/tailscale/endpoint.go|
|2517 b7cc4b827|protocol/tailscale/dns_transport.go|M +109/−467|RegistryTransport,NewDNSTransport,Start,References,onReconfig…|同  ≈916921c7f|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/endpoint.go|M +310/−824|init,NewEndpoint,startStage,postStart,watchState…|改 7e5f31ec5|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/environment.go|A +93/−0|newEnvironment,DialContext,ListenPacket|同 |FIX-08 protocol/tailscale/endpoint.go|
|2517 b7cc4b827|protocol/tailscale/exit.go|A +77/−0|DeriveOutbound,newExitNodeStack,UpdateAddresses|同  ≈7562c17e6|FIX-08 protocol/tailscale/endpoint.go|
|2517 b7cc4b827|protocol/tailscale/fast_fail_lx.go|M +4/−4|FastFailRoutesLx|同 |FIX-08 protocol/tailscale/endpoint.go|
|2517 b7cc4b827|protocol/tailscale/hostinfo_tvos.go|D +0/−16|init|离  ≈916921c7f|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/ping.go|M +12/−15|StartTailscalePing,convertPingResult|同 |FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/platform_tvos.go|D +0/−9|init|离  ≈916921c7f|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/port.go|M +194/−87|flowNetwork,isStackFlow,PreMatchFlow,AttachReturn,DetachReturn…|同 |FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/start_failure_lx.go|M +21/−18|startStageLx,subscribeFailedStatusLx,removeOlderCorruptStatesLx,stateFileParseErrorLx|改 150d79f84|FIX-08 protocol/tailscale/endpoint.go|
|2517 b7cc4b827|protocol/tailscale/status.go|M +67/−139|SubscribeTailscaleStatus,convertTailscaleStatus,convertStatus,convertTailscalePeer,convertPeer|同 |FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/status_lx.go|M +19/−43|TailscaleStatus,collectTailscaleStatus,fillTailscalePeerPath|同 |FIX-08 protocol/tailscale/endpoint.go|
|2517 b7cc4b827|protocol/tailscale/system_binding.go|D +0/−149|newSystemBinding,hooks,watch|离  ≈916921c7f|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailcat_derp.go|M +50/−148|newTailcatDERP,newTailcatDERPOptions,start,resolve,newDERPRegion…|同 |FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailcat_disco.go|D +0/−101|isTailcatMeowPacket,isTailcatMeowedPacket,encodeTailcatMeowPing,encodeTailcatMeowed,parseTailcatMeowPing…|离  ≈916921c7f|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailcat_inbound.go|M +54/−107|RegisterTailcatInbound,NewTailcatInbound,Start,InterfaceUpdated,rewriteDestination…|同 |FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailcat_inbound_udp_timeout_lx.go|D +0/−34|withTailcatUDPTimeoutLx|离 |FIX-08 protocol/tailscale/endpoint.go|
|2517 b7cc4b827|protocol/tailscale/tailcat_key.go|M +9/−51|EncodeTailcatKey,clampTailcatPrivateKey|同  ≈916921c7f|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailcat_node.go|M +31/−622|newTailcatNode,buildFilter,start,close,selfNode…|同  ≈916921c7f|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailcat_outbound.go|M +43/−295|RegisterTailcatOutbound,NewTailcatOutbound,closeNodeLocked,acquire,ensureLocked…|同 |FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/taildrop.go|M +130/−987|init,registerTaildropEndpoint,unregisterTaildropEndpoint,handleTaildropRequest,Write…|改 7e5f31ec5|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/taildrop_lx.go|A +51/−0|noteSender,senderID,taildropTargetsLx|改 7e5f31ec5|FIX-08 protocol/tailscale/endpoint.go|
|2517 b7cc4b827|protocol/tailscale/taildrop_send.go|M +18/−182|taildropResume,Read,taildropTargets|同 |FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/accept_env.go|D +0/−86|acceptClientEnv,isDangerousEnvVar,forbiddenEnvKey,matchAcceptEnvPattern|离  ≈916921c7f|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/conn.go|M +26/−315|Error,evaluatePolicy,matchPrincipals,mapLocalUser,isRootUser…|同 |FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/recording.go|D +0/−259|Error,Unwrap,newConnID,startNewRecording,notifyControl…|离  ≈916921c7f|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/server.go|M +220/−356|New,loadOrGenerateHostKey,Start,HostKeys,HandleConnection…|同 2d6273d73|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/server_helper_unix.go|M +24/−4|systemHostKeyPath,chownUserSocket,privilegedPortRestricted|同 2d6273d73|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/server_helper_windows.go|M +2/−2|chownUserSocket,privilegedPortRestricted|同  ≈916921c7f|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/session.go|M +3/−0|Stderr,Kill|同 2d6273d73|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/session_android.go|M +16/−10|selectShellBackend|同 2d6273d73 ≈2d6273d73|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/session_direct.go|A +36/−0|selectShellBackend,OpenSession,Close|同 2d6273d73|FIX-08 protocol/tailscale/endpoint.go|
|2517 b7cc4b827|protocol/tailscale/tailssh/session_platform.go|M +33/−8|OpenSession,Close,Write,Stderr,Signal…|同 2d6273d73|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/session_unix.go|M +0/−28|selectShellBackend,CheckServerSupport,OpenSession,Close|同 2d6273d73 ≈2d6273d73|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/session_windows.go|M +109/−151|OpenSession,createShellProcess,Close,openConPTYSession,waitProcess…|同 2d6273d73|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/shell_unix.go|M +17/−1|OpenPtyShell,OpenSocketpairShell,MasterFD,Stderr,Signal…|同 2d6273d73|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/subprocess_unix.go|M +35/−9|StartPtyProcess,StartSocketpairProcess|同 2d6273d73 ≈2d6273d73|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/user.go|M +31/−9|lookupUser,IsRoot,SameAccount|同 2d6273d73|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/user_android.go|M +25/−2|resolveLocalUserNative|同 2d6273d73 ≈2d6273d73|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/user_unix.go|M +3/−2|resolveLocalUserNative|同 2d6273d73|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tailssh/user_windows.go|M +2/−1|resolveLocalUserNative|同 2d6273d73 ≈2d6273d73|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/toggle_lx.go|M +30/−42|SetEnabled,IdleState,TailscaleLogin,loggedInLx,holdSwitchLx|同 |FIX-08 protocol/tailscale/endpoint.go|
|2517 b7cc4b827|protocol/tailscale/tun_device_unix.go|D +0/−160|newTunDeviceAdapter,File,Read,Write,MTU…|离  ≈916921c7f|FIX-08 同路径|
|2517 b7cc4b827|protocol/tailscale/tun_device_windows.go|D +0/−136|newTunDeviceAdapter,File,Read,Write,MTU…|离  ≈916921c7f|FIX-08 同路径|
|2517 b7cc4b827|protocol/trojan/inbound.go|M +2/−2|NewInbound|同  ≈38cab3be5|同路径|
|2517 b7cc4b827|protocol/tun/redirect_platform_linux.go|M +1/−0|Start|同  ≈cb190ae4e|ARCH-02 同路径|
|2517 b7cc4b827|protocol/vless/inbound.go|M +2/−2|NewInbound|同  ≈38cab3be5|同路径|
|2517 b7cc4b827|protocol/wireguard/conntest_lx.go|M +5/−5|lookupLx|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|protocol/wireguard/endpoint.go|M +432/−213|NewEndpoint,initialize,Start,newLink,Close…|改 1505e04ad|ARCH-01/FIX-01 同路径|
|2517 b7cc4b827|protocol/wireguard/endpoint_idle_lx.go|M +23/−37|IdleSince,SuspendIfIdle,SleepSince,TeardownIfSlept,resumeOnDial|改 1505e04ad|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|protocol/wireguard/endpoint_lazy_lx.go|M +4/−4|fallAsleepLocked,TeardownForBudget|改 aa451f887|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|protocol/wireguard/endpoint_ondemand_lx.go|M +2/−19|setOnDemandKeepLx,wakeByTrafficLx,wakeLocked|改 1505e04ad|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|protocol/wireguard/endpoint_quiesce_lx.go|M +1/−1|QuiesceForShutdown|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|protocol/wireguard/endpoint_rebind_lx.go|M +3/−3|RebindStale|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|protocol/wireguard/endpoint_start_lx.go|A +133/−0|beginStartLx,Close|改 1505e04ad|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|protocol/wireguard/endpoint_toggle_lx.go|M +1/−1|SetEnabled|改 1505e04ad|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|protocol/wireguard/fast_fail_lx.go|M +11/−3|PortAddresses,PortMTU,Unmap,Search,Addr…|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|protocol/wireguard/flows_lx.go|A +92/−0|count,DialContext,Close,Upstream,wrapHandler…|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|protocol/wireguard/peer.go|A +130/−0|DeriveOutbound,prepare,load,writeInbound,close…|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|protocol/wireguard/peer_status_lx.go|M +5/−6|none,had,Load,PeerStatuses|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|protocol/wireguard/tunnel_lx.go|A +460/−0|load,initTunnelLx,installTunnelLx,newLinkLx,install…|改 4ea5bbb05|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|route/conn.go|M +26/−40|NewConnection,deleteURLTestHistory,connectionCopy,finishConnectionCopy,kickWriteHandshake…|同 |MEM-05 同路径|
|2517 b7cc4b827|route/conn_relay_lx.go|A +54/−0|lxConnRelay,Finish|同 |MEM-05 route/conn_halfclose.go|
|2517 b7cc4b827|route/conn_windows.go|A +31/−0|NotifyClose|同  ≈69cd4bdcb|MEM-05 route/conn_halfclose.go|
|2517 b7cc4b827|route/reference.go|M +1/−1|NewReferenceManager|同  ≈38cab3be5|ARCH-05 同路径|
|2517 b7cc4b827|route/reference_rule.go|M +3/−3|collectRuleReferences|同  ≈38cab3be5|ARCH-05 同路径|
|2517 b7cc4b827|route/rule/rule_action.go|M +13/−9|newRuleActionRouteOptions,NewRuleAction|同  ≈38cab3be5|JJB-ARCH-03 同路径|
|2517 b7cc4b827|route/rule/rule_default.go|M +4/−4|NewRule|同  ≈38cab3be5|JJB-ARCH-03 同路径|
|2517 b7cc4b827|route/rule/rule_item_process_name.go|M +10/−2|NewProcessItem,Match,processMatchKey|同 2d6273d73|JJB-ARCH-03 同路径|
|2517 b7cc4b827|route/rule/rule_item_process_path.go|M +4/−2|NewProcessPathItem,Match|同 2d6273d73|JJB-ARCH-03 同路径|
|2517 b7cc4b827|route/rule/rule_set_remote.go|M +12/−2|resolveTransport|同  ≈38cab3be5|JJB-ARCH-03 同路径|
|2517 b7cc4b827|service/api/server.go|M +6/−0|NewService|同  ≈38cab3be5|同路径|
|2517 b7cc4b827|service/api/web_bridge_websocket.go|M +1/−1|serveWebSocket|同 2d6273d73 ≈2d6273d73|同路径|
|2517 b7cc4b827|service/derp/service.go|M +108/−342|Register,NewService,Start,checkMeshKey,startMeshWithHost…|同 |同路径|
|2517 b7cc4b827|service/ssmapi/cache.go|M +10/−19|decodeCache,encodeCache,typedAtomicInt64Map,typedMap|同 2d6273d73 ≈2d6273d73|同路径|
|2517 b7cc4b827|service/ssmapi/user.go|M +21/−16|NewUserManager,List,Add,Update,Delete|同 2d6273d73 ≈2d6273d73|同路径|
|2517 b7cc4b827|service/usbip/client.go|M +1/−1|NewClientService|同  ≈38cab3be5|同路径|
|2517 b7cc4b827|transport/device/device.go|M +28/−17|processInboundBuffers,firstAddresses,isLocalAddress|同  ≈916921c7f|同路径|
|2517 b7cc4b827|transport/device/peer.go|A +100/−0|NewPeerOutbound,IPOnly,MultiplexEnabled,DialContext,ListenPacketWithDestination…|同  ≈7562c17e6|未定位|
|2517 b7cc4b827|transport/device/stack.go|M +3/−8|IsLocalAddress,WaitWriteInboundBuffers|同  ≈916921c7f|同路径|
|2517 b7cc4b827|transport/device/system.go|M +21/−15|buildTunOptions,readLoop,readLoopLinux,readLoopDarwin,readLoopBatch…|同 |同路径|
|2517 b7cc4b827|transport/device/system_stack.go|M +34/−43|newSystemStackDevice,PathMTU,WriteInboundBuffers,writeBuffers,isLocalDestination…|同  ≈916921c7f|同路径|
|2517 b7cc4b827|transport/http/client.go|M +11/−0|NewClientWithTLS|同  ≈0f829e32f|FIX-06 同路径|
|2517 b7cc4b827|transport/http/client_h3.go|M +12/−50|openStream,OpenTunnel,CloseWrite,NotifyClose,NeedAdditionalReadDeadline…|同 |FIX-06 同路径|
|2517 b7cc4b827|transport/http/connect_udp.go|M +1/−1|serveConnectUDP|同  ≈69cd4bdcb|FIX-06 同路径|
|2517 b7cc4b827|transport/http/forward.go|M +1/−1|relayUpgrade|同  ≈69cd4bdcb|FIX-06 同路径|
|2517 b7cc4b827|transport/http/server_h2.go|M +1/−1|serveConnect|同  ≈69cd4bdcb|FIX-06 同路径|
|2517 b7cc4b827|transport/http/server_h3.go|M +39/−8|init,Write,SendDatagram|同  ≈69cd4bdcb|FIX-06 同路径|
|2517 b7cc4b827|transport/http/tunnel_server.go|M +1/−1|Accept|同  ≈69cd4bdcb|FIX-06 同路径|
|2517 b7cc4b827|transport/http2client/conn.go|M +23/−0|finishResponse,NotifyClose,notifyClosed,fail,CloseWrite|同  ≈69cd4bdcb|同路径|
|2517 b7cc4b827|transport/http2client/read.go|M +3/−0|applySetting|同  ≈69cd4bdcb|未定位|
|2517 b7cc4b827|transport/masque/capsule.go|M +20/−0|parseRoutes,intersectRoutes|同  ≈a5e8a9d92|ARCH-03/FIX-07 同路径|
|2517 b7cc4b827|transport/masque/server.go|M +47/−34|NewServer,lookup,Contains,AuthenticatedUsername,handleAddressRequest…|同  ≈a5e8a9d92|ARCH-03/FIX-07 同路径|
|2517 b7cc4b827|transport/v2raygrpc/client.go|M +2/−1|NewClient|同  ≈0f829e32f|同路径|
|2517 b7cc4b827|transport/v2raygrpc/conn.go|M +16/−1|Write,NotifyClose,CloseWrite|同  ≈69cd4bdcb|同路径|
|2517 b7cc4b827|transport/v2raygrpc/server.go|M +4/−3|NewServer,Tun|同  ≈69cd4bdcb|同路径|
|2517 b7cc4b827|transport/v2raygrpclite/client.go|M +2/−1|NewClient|同  ≈0f829e32f|同路径|
|2517 b7cc4b827|transport/v2raygrpclite/server.go|M +1/−1|ServeHTTP|同  ≈69cd4bdcb|同路径|
|2517 b7cc4b827|transport/v2rayhttp/client.go|M +1/−3|NewClient|同  ≈0f829e32f|同路径|
|2517 b7cc4b827|transport/v2rayhttp/conn.go|M +11/−1|Close,NewHTTP2Wrapper,NotifyClose|同  ≈69cd4bdcb|同路径|
|2517 b7cc4b827|transport/v2rayhttp/server.go|M +1/−1|ServeHTTP|同  ≈69cd4bdcb|同路径|
|2517 b7cc4b827|transport/v2rayhttpupgrade/client.go|M +1/−6|NewClient|同  ≈0f829e32f|同路径|
|2517 b7cc4b827|transport/v2rayquic/stream.go|M +5/−0|Upstream,NotifyClose|同  ≈69cd4bdcb|同路径|
|2517 b7cc4b827|transport/v2raywebsocket/client.go|M +2/−0|NewClient|同 2d6273d73|同路径|
|2517 b7cc4b827|transport/v2raywebsocket/conn.go|M +58/−40|NotifyClose,beginClose,Read|同  ≈69cd4bdcb|同路径|
|2517 b7cc4b827|transport/wireguard/awg_layer.go|A +394/−0|isSet,contains,overlaps,pick,parseAWGRange…|改 2e5872beb|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/awg_template.go|A +120/−0|build,parsePacketTemplate,parseTemplateTag,parseUint32|改 e902664a1|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/client_bind.go|D +0/−329|NewClientBind,connect,Open,receive,Close…|离 cdf64db90|ARCH-01/FIX-01 同路径|
|2517 b7cc4b827|transport/wireguard/connect_deadline_lx.go|D +0/−18|connectContextLx|离 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/device.go|D +0/−74|NewDevice,newStack,deviceAddresses|离  ≈916921c7f|ARCH-01/FIX-01 同路径|
|2517 b7cc4b827|transport/wireguard/device_awg.go|M +21/−205|awgIpcLines,awgHeaderProtectionKeyHex,awgKeepalive,awgKeepaliveSpec,validateSizes…|同 55d2f6d01|ARCH-01/FIX-01 同路径|
|2517 b7cc4b827|transport/wireguard/device_peer_router.go|D +0/−122|newPeerRouter,setPeers,route,writeUnrouted,close…|离  ≈916921c7f|ARCH-01/FIX-01 同路径|
|2517 b7cc4b827|transport/wireguard/device_stack.go|D +0/−176|newStackDevice,DialContext,ListenPacket,bindAddress,Inet4Address…|离 |ARCH-01/FIX-01 同路径|
|2517 b7cc4b827|transport/wireguard/device_stack_coalesce_stub_lx.go|D +0/−12|NewCoalescingWriter,Write|离 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/device_stack_flows_lx.go|D +0/−89|track,CurrentEstablished,Close,Upstream,wrapHandler…|离 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/device_stub_awg.go|M +42/−22|awgIpcLines,newAWGLayer,apply,padsContent,receiveSize…|改 2e5872beb|ARCH-01/FIX-01 同路径|
|2517 b7cc4b827|transport/wireguard/device_system.go|D +0/−220|newSystemDevice,DialContext,ListenPacket,Inet4Address,Inet6Address…|离  ≈916921c7f|ARCH-01/FIX-01 同路径|
|2517 b7cc4b827|transport/wireguard/device_system_stack.go|D +0/−102|newSystemStackDevice,SetDevice,Start,Write,isLocalDestination…|离  ≈916921c7f|ARCH-01/FIX-01 同路径|
|2517 b7cc4b827|transport/wireguard/endpoint.go|D +0/−501|NewEndpoint,Initialize,Start,DialContext,ListenPacket…|离 2a0926a94|ARCH-01/FIX-01 同路径|
|2517 b7cc4b827|transport/wireguard/endpoint_awg_mtu_lx.go|M +11/−11|awgMTU|同 600a457c0|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/endpoint_close_lx.go|D +0/−31|closeTunDevice|离 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/endpoint_lazy_lx.go|D +0/−164|SetNewDeviceFnForTest,initializeLazy,devicePortAddresses,File,Read…|离 e3b4fc774|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/endpoint_options.go|D +0/−60||离 |ARCH-01/FIX-01 同路径|
|2517 b7cc4b827|transport/wireguard/endpoint_quiesce_lx.go|D +0/−47|QuiesceForShutdown,quiescedLx,QuiesceCountForTest|离 3ed10dfd8|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/endpoint_snapshot_lx.go|D +0/−113|dialTunDevice,listenTunDevice,loadAllowedIPs,loadReturnDevice,loadPortAddresses…|离 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/endpoint_suspended_lx.go|D +0/−142|Suspended,SetWakeHookLx,wakeLx,Suspend,Resume…|离 e3b4fc774|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/fast_fail_lx.go|D +0/−23|AllowedContainsLx|离 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/handshake_burst_lx.go|M +2/−3|newHandshakeBurstFilter|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/link_detour_lx.go|A +120/−0|ListenPacket,dial,path,forget,reset|改 2e5872beb|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/link_heal_lx.go|A +148/−0|take,answered,next,healBeforeInitiation,rebind…|改 a51ebbb98|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/link_lx.go|A +535/−0|NewAmneziaWG,Keepalive,MTU,ApplyOptions,NewLink…|改 a51ebbb98|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/link_refusal_lx.go|A +101/−0|note,warpRefusalMatches,receiveRefusal|改 a51ebbb98|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/peer_session_lx.go|D +0/−96|markSessionDown,markSessionUp,resetSession,applySession|离 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/peer_status_lx.go|D +0/−109|PeerStatuses,parsePeerStatuses,orderPeerStatuses,hexKeyToBase64|离 3ed10dfd8|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/port.go|D +0/−168|PortAddresses,PortMTU,UpstreamPort,WritePackets,AttachReturn…|离 |ARCH-01/FIX-01 同路径|
|2517 b7cc4b827|transport/wireguard/port_merge_lx.go|D +0/−26|MergesWrites|离 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2517 b7cc4b827|transport/wireguard/tuning_lx.go|D +0/−49|lxTuning,connectStandardBind,tuneDevice|离 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2527 a51ebbb98|transport/wireguard/link_heal_lx.go|M +14/−5|healBeforeInitiation,rebind,RebindIfSessionStale|改 2e5872beb|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2527 a51ebbb98|transport/wireguard/link_lx.go|M +65/−20|NewLink,Reply,Receive,reservedPeer,isAt…|改 2e5872beb|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2527 a51ebbb98|transport/wireguard/link_refusal_lx.go|M +14/−1|isWARP,receiveRefusal|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2528 1505e04ad|protocol/wireguard/endpoint.go|M +4/−3|NewEndpoint,initialize|改 5d9f4bdf1|ARCH-01/FIX-01 同路径|
|2528 1505e04ad|protocol/wireguard/endpoint_idle_lx.go|M +3/−4|SuspendIfIdle,resumeOnDial|改 f39e5dba1|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2528 1505e04ad|protocol/wireguard/endpoint_ondemand_lx.go|M +58/−19|setOnDemandKeepLx,suspendOnDemand,retryOnDemand,transferMovedLocked,wakeLocked|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2528 1505e04ad|protocol/wireguard/endpoint_start_lx.go|M +4/−2||改 b0edd8ce7|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2528 1505e04ad|protocol/wireguard/endpoint_toggle_lx.go|M +1/−0|SetEnabled|改 87186eb8d|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2529 911c7ab3f|protocol/masque/handshake_detour_lx.go|M +14/−1|openCarrier|改 df520a914|ARCH-03/FIX-07 transport/masque/client.go|
|2530 150d79f84|protocol/tailscale/start_failure_lx.go|M +7/−5|subscribeFailedStatusLx,stateFileParseErrorLx|同 a87f468c9|FIX-08 protocol/tailscale/endpoint.go|
|2535 df520a914|protocol/masque/handshake_detour_lx.go|M +5/−1|DialContext|改 56c530727|ARCH-03/FIX-07 transport/masque/client.go|
|2538 2e5872beb|transport/wireguard/awg_layer.go|M +24/−4|encode,decode,stampsReserved,longestRekeyTimeout|改 e902664a1|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2538 2e5872beb|transport/wireguard/device_stub_awg.go|M +8/−7|newAWGLayer,apply,padsContent,receiveSize,padContent…|同 2a0926a94|ARCH-01/FIX-01 同路径|
|2538 2e5872beb|transport/wireguard/link_detour_lx.go|M +25/−1|dial,Close,Upstream,ReaderReplaceable,WriterReplaceable|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2538 2e5872beb|transport/wireguard/link_heal_lx.go|M +5/−4|answered,next|改 4ea5bbb05|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2538 2e5872beb|transport/wireguard/link_lx.go|M +42/−48|ApplyOptions,NewLink,SendInitiation,sendBurst,Receive|改 0a0879f69|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2539 aa451f887|protocol/wireguard/endpoint_lazy_lx.go|M +3/−1|TeardownForBudget|改 87186eb8d|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2540 7e5f31ec5|protocol/tailscale/derp_detour_lx.go|A +19/−0|defaultDERPDialerLx|同 |FIX-08 protocol/tailscale/endpoint.go|
|2540 7e5f31ec5|protocol/tailscale/endpoint.go|M +5/−2|startStage,start,Logout|改 7845a64a4|FIX-08 同路径|
|2540 7e5f31ec5|protocol/tailscale/taildrop.go|M +2/−3|handleEvent,SubscribeTaildropInbox|同 |FIX-08 同路径|
|2540 7e5f31ec5|protocol/tailscale/taildrop_lx.go|M +1/−37|noteSender,senderID|同 |FIX-08 protocol/tailscale/endpoint.go|
|2541 e0e2d26c2|adapter/peer_status_lx.go|M +8/−7|wake,that|同 |未定位|
|2541 e0e2d26c2|option/wireguard_awg.go|M +4/−6|DescribeSchema,IsRange|同 2a0926a94|ARCH-01/FIX-01 同路径|
|2543 0a0879f69|transport/wireguard/link_lx.go|M +8/−4|Endpoint,address,Receive,reservedPeer|改 4ea5bbb05|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2544 87186eb8d|protocol/wireguard/endpoint_lazy_lx.go|M +6/−7|TeardownForBudget|同 5d9f4bdf1|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2544 87186eb8d|protocol/wireguard/endpoint_toggle_lx.go|M +12/−1|SetEnabled|同 5d9f4bdf1|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2545 7845a64a4|protocol/tailscale/endpoint.go|M +5/−1|Logout|同 |FIX-08 同路径|
|2546 56c530727|common/lxsniffguard/series.go|M +9/−10|DialSeries,settleSeries|同 |未定位|
|2546 56c530727|protocol/masque/handshake_detour_lx.go|M +15/−4|dialCarried,isForeignServer|改 db83aa1bb|ARCH-03/FIX-07 transport/masque/client.go|
|2547 db83aa1bb|protocol/masque/handshake_detour_conn_lx.go|M +8/−1|bind,readLine,passes,Write|改 044368649|ARCH-03/FIX-07 transport/masque/client.go|
|2547 db83aa1bb|protocol/masque/handshake_detour_lx.go|M +16/−4|networkChanged,openCarrier,move|改 97b514bd2|ARCH-03/FIX-07 transport/masque/client.go|
|2547 db83aa1bb|protocol/masque/handshake_detour_packet_lx.go|M +28/−5|newPathQuestionLx,renew,isLate,answerID,ReceiveDatagram|改 97b514bd2|ARCH-03/FIX-07 transport/masque/client.go|
|2547 db83aa1bb|protocol/masque/handshake_detour_verify_lx.go|A +237/−0|noteSent,noteReceived,begin,verdict,verifyAddress…|改 97b514bd2|ARCH-03/FIX-07 transport/masque/client.go|
|2548 97b514bd2|protocol/masque/handshake_detour_lx.go|M +1/−0||改 7949d1f09|ARCH-03/FIX-07 transport/masque/client.go|
|2548 97b514bd2|protocol/masque/handshake_detour_packet_lx.go|M +7/−0|isAnswer|改 7949d1f09|ARCH-03/FIX-07 transport/masque/client.go|
|2548 97b514bd2|protocol/masque/handshake_detour_tcp_lx.go|A +142/−0|newPathSYNLx,datagram,matches,send,take…|离 7949d1f09|ARCH-03/FIX-07 transport/masque/client.go|
|2548 97b514bd2|protocol/masque/handshake_detour_verify_lx.go|M +23/−5|verifyAddress,await|改 7949d1f09|ARCH-03/FIX-07 transport/masque/client.go|
|2549 7949d1f09|protocol/masque/handshake_detour_lx.go|M +0/−1||改 0ed67a323|ARCH-03/FIX-07 transport/masque/client.go|
|2549 7949d1f09|protocol/masque/handshake_detour_packet_lx.go|M +0/−7|isAnswer|改 e1b6025a6|ARCH-03/FIX-07 transport/masque/client.go|
|2549 7949d1f09|protocol/masque/handshake_detour_tcp_lx.go|D +0/−142|newPathSYNLx,datagram,matches,send,take…|离 |ARCH-03/FIX-07 transport/masque/client.go|
|2549 7949d1f09|protocol/masque/handshake_detour_verify_lx.go|M +5/−23|verifyAddress,await|改 0ed67a323|ARCH-03/FIX-07 transport/masque/client.go|
|2550 0ed67a323|protocol/masque/handshake_detour_lx.go|M +12/−0|open|改 d5f1c3327|ARCH-03/FIX-07 transport/masque/client.go|
|2550 0ed67a323|protocol/masque/handshake_detour_verify_lx.go|M +92/−39|verdict,verifyAddress,proveAddress,reopenUnverified,seriesRest|改 044368649|ARCH-03/FIX-07 transport/masque/client.go|
|2551 6b69bbf83|scripts-lx/openwrt/lxd-openwrt-setup-ru.sh|M +4/−6||改 50e5d719e ≈3c23201e2|未定位|
|2551 6b69bbf83|scripts-lx/openwrt/lxd-openwrt-setup.sh|M +4/−6||改 50e5d719e ≈3c23201e2|未定位|
|2560 7f7f00575|constant/proxy.go|M +2/−1|ProxyDisplayName|改 91dd1c682|同路径|
|2560 7f7f00575|include/quic.go|M +2/−2|registerQUICOutbounds|改 |同路径|
|2560 7f7f00575|include/quic_stub.go|M +1/−0|registerQUICOutbounds|改 |同路径|
|2560 7f7f00575|protocol/vless/outbound.go|M +3/−1|DialContext,ListenPacket|改  ≈3848dcb57|同路径|
|2561 042129386|internal/winmutex/mutex_windows.go|D +0/−73|WithLock|离  ≈d47e8494b|未定位|
|2561 042129386|scripts-lx/openwrt/extra.sh|D +0/−26||离  ≈d47e8494b|未定位|
|2561 042129386|scripts-lx/openwrt/he.sh|D +0/−5||离  ≈d47e8494b|未定位|
|2561 042129386|scripts-lx/openwrt/listen.sh|D +0/−11||离  ≈d47e8494b|未定位|
|2561 042129386|scripts-lx/openwrt/sr.sh|D +0/−6||离  ≈d47e8494b|未定位|
|2561 042129386|scripts-lx/openwrt/sum.sh|D +0/−22||离  ≈d47e8494b|未定位|
|2568 68dc25007|daemon/managed_service_grpc.pb.go|M +7/−7|Error|同 3d9cbd124 ≈41e9c7cc0|MEM-07 同路径|
|2568 68dc25007|daemon/started_service_grpc.pb.go|M +66/−66|Error|改 3d9cbd124|MEM-07 同路径|
|2568 68dc25007|experimental/boxdd/desktop_service_grpc.pb.go|M +38/−38|Error|同 3d9cbd124 ≈41e9c7cc0|同路径|
|2568 68dc25007|experimental/v2rayapi/stats_grpc.pb.go|M +4/−4|Error|同 3d9cbd124 ≈41e9c7cc0|同路径|
|2568 68dc25007|transport/v2raygrpc/stream_grpc.pb.go|M +2/−2|Error|同 3d9cbd124|同路径|
|2573 f2d50f7d3|protocol/masque/outbound.go|M +9/−3|connect|离 2e5739def|ARCH-03/FIX-07 transport/masque/client.go|
|2574 7ded41111|transport/masque/client_h2.go|M +5/−50|receiveDatagram,WritePacket,validateProxiedPacket,composeH2Datagram,ipv4Checksum|离 |ARCH-03/FIX-07 transport/masque/client.go|
|2574 7ded41111|transport/masque/connectip/connectip.go|M +33/−22|WritePacket,restoreHopCount,composeDatagram,ForwardPacket|离 80afa1748|ARCH-03/FIX-07 transport/masque/client.go|
|2575 c00f82054|common/lxdatagram/batch_linux.go|M +16/−1|batchReads,Read|同 8251fcc84 ≈41e9c7cc0|未定位|
|2576 2e5739def|protocol/masque/outbound.go|M +33/−21|ensureSession,startDevice,forgetNetwork,connectH3|离 c9e213032|ARCH-03/FIX-07 transport/masque/client.go|
|2577 491823408|experimental/deprecated/constants.go|M +2/−3|line,Impending|改 |同路径|
|2577 491823408|option/masque_lx.go|M +8/−8||离 |ARCH-03/FIX-07 transport/masque/client.go|
|2578 c9e213032|protocol/masque/outbound.go|M +15/−4|ensureSession,pumpToTunnel,pumpFromTunnel|离 be354c85e|ARCH-03/FIX-07 transport/masque/client.go|
|2581 812bd929d|experimental/libbox/monitor.go|M +8/−2|updateDefaultInterface|同  ≈bd250e3de|MEM-07 同路径|
|2581 812bd929d|experimental/libbox/platform_retain_lx.go|M +11/−0|detachExchangeContextLx,networkManagerLx,setNetworkManagerLx|改  ≈bd250e3de|MEM-07 experimental/libbox/command_server.go|
|2581 812bd929d|experimental/libbox/service.go|M +1/−1|setNetworkManagerLx|改  ≈bd250e3de|MEM-07 同路径|
|2582 c641e4f0f|experimental/libbox/oom_report.go|M +18/−4|OOMRecorderOptions,acceptOOMDraft,acceptOOMDraftInto,PromoteOOMDraft|改  ≈bdce23450|MEM-07 同路径|
|2582 c641e4f0f|experimental/libbox/power_report.go|M +2/−0|PowerReportOptions|同  ≈bdce23450|MEM-07 同路径|
|2583 1e104e6ca|experimental/libbox/command_server.go|M +6/−6|SetError,NeedWIFIState,RecordScreenState,ResetNetwork|改  ≈1b7aebf73|MEM-07 同路径|
|2587 f3421e524|adapter/chain_lx.go|M +9/−0|itself,position,ChainHopRoute|改 416efcd26 ≈23fa52b7a|未定位|
|2587 f3421e524|common/trafficcontrol/tracker_lx.go|M +49/−32|displayChainPicksLx,detourChainPicksLx,nextDetourLx|同  ≈23fa52b7a|未定位|
|2587 f3421e524|protocol/chain/hop.go|M +28/−8|doResolve,passes,ChainHopRoute,wrapError|同  ≈23fa52b7a|未定位|
|2588 576ab7723|protocol/chain/chain.go|M +18/−5|loadDisabled,SetPositionEnabled,togglePosition|改 b43a24cb2 ≈f06caca43|未定位|
|2589 26b6727f5|common/sniff/openvpn_lx.go|M +4/−4|time,behind|同  ≈d1a880022|未定位|
|2594 f8f45108d|common/dialer/carrier_lx.go|M +2/−2|recordCarrierLx,withoutSniffGuardLx,WithoutSniffGuardLx|同  ≈d50f09e9e|未定位|
|2594 f8f45108d|common/dialer/conntest_lx.go|M +1/−1|resolverNameLx|同  ≈d50f09e9e|未定位|
|2594 f8f45108d|common/tls/sniff_guard_lx.go|M +3/−19|sniffGuardNodeOf,sniffGuardPath,sniffGuardShapeLx|改  ≈d50f09e9e|LXPORT-04 common/tls/utls_client.go|
|2595 b43a24cb2|protocol/chain/chain.go|M +4/−4|DialContext,ListenPacket|改 416efcd26 ≈bab064d38|未定位|
|2596 416efcd26|adapter/chain_lx.go|M +20/−18|ContextWithChainDirect|同  ≈f455ee096|未定位|
|2596 416efcd26|common/tls/reality_client.go|M +1/−1|prepareClientHello|改 c561f295e ≈f455ee096|LXPORT-04 同路径|
|2596 416efcd26|daemon/started_service_chain_lx.go|M +3/−3|tag|同  ≈f455ee096|MEM-07 daemon/started_service.go|
|2596 416efcd26|include/lx_chain.go|M +1/−1||同  ≈f455ee096|未定位|
|2596 416efcd26|include/lx_chain_stub.go|M +3/−2|upstream|同  ≈f455ee096|未定位|
|2596 416efcd26|option/chain_lx.go|M +14/−11|UnmarshalJSON|同  ≈f455ee096|未定位|
|2596 416efcd26|protocol/chain/chain.go|M +10/−10|NewPacketConnection,resolvedLeafTag|同  ≈f455ee096|未定位|
|2596 416efcd26|protocol/chain/rewrite.go|M +2/−2|mapToOptions|改  ≈f455ee096|未定位|
|2596 416efcd26|route/route.go|M +3/−2|bittorrent|改 2d6273d73|JJB-ARCH-03 同路径|
|2600 815688763|route/reachability_lx.go|M +34/−11|reachability,claimReachabilityWalk,walkReachable|改 |ARCH-05 route/reference.go|
|2601 1373463ab|dns/transport/group/group.go|M +7/−2|Start|同  ≈f01f133bf|FIX-04 同路径|
|2602 02b813a1a|protocol/impair/model.go|M +4/−2|commitStream|同  ≈7f29bcbf8|未定位|
|2602 02b813a1a|protocol/impair/stream.go|M +37/−22|flush,readLoop,Read|同  ≈7f29bcbf8|未定位|
|2603 c8a10a441|route/dns.go|M +8/−29|hijackDNSPacket,HijackDNSPacket|同  ≈7193b8a23|JJB-ARCH-03 同路径|
|2603 c8a10a441|route/router.go|M +0/−9|NewRouter|改  ≈7193b8a23|JJB-ARCH-03 同路径|
|2605 018438272|common/tlsfragment/conn_lx.go|M +3/−2|writeAndWaitAckLx|同  ≈924cde62b|LXPORT-04 同路径|
|2609 4eee8c8a6|transport/v2rayxhttp/packetup.go|M +95/−25|releaseWhenIdle,Write,uploadLoop,post,nextPostDelay…|改 f14ed680a ≈348168066|FIX-02 transport/v2rayxhttp/conn.go|
|2610 f14ed680a|transport/v2rayxhttp/packetup.go|M +8/−2|newPacketConn|改 b4e52a2df ≈7bd70c7d1|FIX-02 transport/v2rayxhttp/conn.go|
|2611 414689842|transport/v2rayxhttp/client.go|M +0/−1|DialContext|改 b662775e3 ≈3a27e4f12|FIX-02 同路径|
|2611 414689842|transport/v2rayxhttp/conntest_lx.go|M +1/−0|newDetachedClient|同  ≈3a27e4f12|FIX-02 transport/v2rayxhttp/conn.go|
|2611 414689842|transport/v2rayxhttp/xmux.go|M +15/−4|acquireContext,acquire,acquireLocked|改 47121357e ≈3a27e4f12|FIX-02 同路径|
|2612 b4e52a2df|transport/v2rayxhttp/conn.go|M +16/−0|setupReader,Read|改 3bf45e6b9 ≈b9bc36c7f|FIX-02 同路径|
|2612 b4e52a2df|transport/v2rayxhttp/packetup.go|M +8/−0|setupReader,Read|改 3bf45e6b9 ≈b9bc36c7f|FIX-02 transport/v2rayxhttp/conn.go|
|2613 47121357e|transport/v2rayxhttp/xmux.go|M +58/−18|noteBreakerTrip,resetBackoff,Close,openLocked,backoffSignal…|改 b662775e3 ≈4f06f42cd|FIX-02 同路径|
|2614 2c29684c3|transport/v2ray/registry.go|M +5/−32|lookupClientTransport,init|同  ≈dacdb92cf|同路径|
|2614 2c29684c3|transport/v2ray/transport.go|M +20/−6|NewClientTransport|同  ≈dacdb92cf|同路径|
|2615 3bf45e6b9|transport/v2rayxhttp/conn.go|M +29/−220|dialStreamUp,stop,outboundErr,newStreamConn,setupReader…|改 b662775e3 ≈ca6c6e3b7|FIX-02 同路径|
|2615 3bf45e6b9|transport/v2rayxhttp/late_reader.go|A +83/−0|init,setupReader,closeReader,Read|改 6fab8be33 ≈ca6c6e3b7|FIX-02 transport/v2rayxhttp/conn.go|
|2615 3bf45e6b9|transport/v2rayxhttp/packetup.go|M +8/−68|newPacketConn,setupReader,Read,abort,drain|改 b662775e3 ≈ca6c6e3b7|FIX-02 transport/v2rayxhttp/conn.go|
|2616 b662775e3|transport/v2rayxhttp/client.go|M +19/−28|NewClient,dialMode,Close,baseURL,newRequest|改 3d6599f84 ≈b20532b31|FIX-02 同路径|
|2616 b662775e3|transport/v2rayxhttp/conn.go|M +5/−22|abortRaise,dialStreamOne,dialStreamUp,dialPacketUp|改 4313b16ff ≈b20532b31|FIX-02 同路径|
|2616 b662775e3|transport/v2rayxhttp/packetup.go|M +1/−5|post|改 441810cea ≈b20532b31|FIX-02 transport/v2rayxhttp/conn.go|
|2616 b662775e3|transport/v2rayxhttp/xmux.go|M +6/−12|acquireContext,get|改 4313b16ff ≈b20532b31|FIX-02 同路径|
|2617 3d6599f84|transport/v2rayxhttp/client.go|M +12/−11|NewClient|改 4313b16ff ≈7a4f7df11|FIX-02 同路径|
|2617 3d6599f84|transport/v2rayxhttp/meta.go|M +6/−3|normalizeMeta|同  ≈7a4f7df11|FIX-02 同路径|
|2618 4313b16ff|option/v2ray_xhttp.go|M +6/−8|NoGRPCHeader|同  ≈846dd8371|同路径|
|2618 4313b16ff|transport/v2rayxhttp/client.go|M +7/−7|NewClient|改 7c7fe3448 ≈846dd8371|FIX-02 同路径|
|2618 4313b16ff|transport/v2rayxhttp/conn.go|M +6/−8|transportContext,dialStreamUp,dialPacketUp|改 7e7b9f9d6 ≈846dd8371|FIX-02 同路径|
|2618 4313b16ff|transport/v2rayxhttp/xmux.go|M +1/−1|getOpenUsage|改 7e7b9f9d6 ≈846dd8371|FIX-02 同路径|
|2620 441810cea|transport/v2rayxhttp/packetup.go|M +137/−18|newPacketConn,releaseWhenIdle,setupReader,readLoop,nextPostDelay…|改 7e7b9f9d6 ≈258a6d620|FIX-02 transport/v2rayxhttp/conn.go|
|2621 cdf64db90|transport/wireguard/client_bind.go|M +12/−9|NewClientBind,SetReservedForEndpoint|离 |ARCH-01/FIX-01 同路径|
|2622 55d2f6d01|transport/wireguard/device_awg.go|M +8/−14|awgIpcLines|改 2a0926a94 ≈8698061af|ARCH-01/FIX-01 同路径|
|2622 55d2f6d01|transport/wireguard/masque_awg.go|M +7/−28|masqueI1,masqueI1I2|同  ≈8698061af|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2622 55d2f6d01|transport/wireguard/quic_initial_awg.go|M +0/−15|pickTotalLen,masqueQUICInitialCPS|同  ≈8698061af|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2623 2a0926a94|option/wireguard_awg.go|M +21/−0|Spec,SpecMax|改  ≈d75d014dc|ARCH-01/FIX-01 同路径|
|2623 2a0926a94|transport/wireguard/device_awg.go|M +81/−15|awgIpcLines,awgHeaderProtectionKeyHex,validateJunk,validateSizes,awgSizeWarnings…|改 |ARCH-01/FIX-01 同路径|
|2623 2a0926a94|transport/wireguard/device_stub_awg.go|M +7/−1|awgIpcLines,awgDecoyFunc,warnAWGSizes|改  ≈d75d014dc|ARCH-01/FIX-01 同路径|
|2623 2a0926a94|transport/wireguard/endpoint.go|M +1/−0|NewEndpoint|离 3ed10dfd8 ≈d75d014dc|ARCH-01/FIX-01 同路径|
|2627 be354c85e|protocol/masque/outbound.go|M +31/−11|ensureSession,idleWatcher,pumpFatal,DialContext,ListenPacket|离 66e5ea487|ARCH-03/FIX-07 transport/masque/client.go|
|2629 7c7fe3448|transport/v2rayxhttp/client.go|M +2/−2|NewClient|同  ≈f085786d2|FIX-02 同路径|
|2629 7c7fe3448|transport/v2rayxhttp/sniff_guard_lx.go|M +32/−0|sniffGuardRequestContext,newSniffGuardTLSDialer,DialTLSContext|同  ≈f085786d2|FIX-02 transport/v2rayxhttp/conn.go|
|2630 01c9a4f44|lxd/apply.go|M +27/−12|announceFatal,resourceReferenced,referencesResource|同  ≈27b497110|未定位|
|2631 a220592a3|cmd/sing-box/cmd_lxd_lx.go|M +2/−4|clientConnection,printServiceSummary|改 b2e8b55b4 ≈158710647|未定位|
|2631 a220592a3|lxd/localclient.go|M +11/−0|NewLocalClient,LocalAddress|同  ≈158710647|未定位|
|2632 e0cb7efc0|lxd/daemon.go|M +1/−0|Run|改 d5b540d34 ≈31f34f24b|未定位|
|2632 e0cb7efc0|lxd/scm_windows.go|M +9/−6|stopAndWait,start,waitState|同  ≈31f34f24b|未定位|
|2632 e0cb7efc0|lxd/svcrun_other.go|M +6/−0|RunService,exitDaemon|同  ≈31f34f24b|未定位|
|2632 e0cb7efc0|lxd/svcrun_windows.go|M +81/−19|RunService,exitDaemon,Execute,stop|同  ≈31f34f24b|未定位|
|2633 6511e6efa|lxd/service_darwin.go|M +28/−3|userScope,launchdUserID,InstallServiceCopy,uninstall|改 820886c7f ≈bb98e26ee|未定位|
|2633 6511e6efa|lxd/service_hooks_other.go|M +12/−1|PrepareServiceHome,checkUserScope|同  ≈bb98e26ee|未定位|
|2634 a60ea031d|lxd/tlsca.go|M +33/−21|generateIdentity,loadOrCreateServerIdentity|改 a05c1dbeb ≈a08e8c12f|未定位|
|2635 d5b540d34|lxd/clients.go|M +58/−0|enroll,remove,openStream,cutRevokedLocked,isTrusted…|同  ≈ae07e67ee|未定位|
|2635 d5b540d34|lxd/daemon.go|M +13/−3|Run|改 215695e9c ≈ae07e67ee|未定位|
|2636 215695e9c|lxd/daemon.go|M +16/−2|shutdown|改 df91395b7 ≈692f6f3fe|未定位|
|2637 50dc45675|lxd/service_linux.go|M +4/−24|printRecipe,shellArg|改 017b10ac6|未定位|
|2637 50dc45675|lxd/service_recipe.go|A +42/−0|daemonHomeRecipe,shellArg|同  ≈3b33f6a3f|未定位|
|2638 c0c49bf35|lxd/admin.go|M +6/−1|handleEnroll|改 35d4cfea1 ≈0260fb79f|未定位|
|2639 25965cba7|lxd/resources.go|M +4/−24|pathOf|同  ≈499dd2b72|未定位|
|2640 35d4cfea1|lxd/admin.go|M +5/−4|handleHostInterfaces,handleStatus|同  ≈aeb650344|未定位|
|2641 76c5fc82a|lxd/hostinfo.go|M +10/−3|Interfaces,buildInterfacesLocked|同  ≈4fc35993b|未定位|
|2643 50e5d719e|scripts-lx/openwrt/lxd-openwrt-setup-ru.sh|M +12/−8||改 017b10ac6|未定位|
|2643 50e5d719e|scripts-lx/openwrt/lxd-openwrt-setup.sh|M +12/−8||改 017b10ac6|未定位|
|2644 75218977a|lxd/clientinfo.go|M +2/−1|invalidate|同  ≈ad6f3b67f|未定位|
|2645 a05c1dbeb|lxd/tlsca.go|M +45/−13|generateIdentity,loadOrCreateServerIdentity,keyOfAnotherCert|同  ≈133d2fec8|未定位|
|2647 820886c7f|lxd/service_darwin.go|M +19/−7|newServiceEnv,launchctlLoad,buildPlist|改 082d3a434 ≈399e6265e|未定位|
|2648 017b10ac6|lxd/close_deadline.go|M +7/−0|templates,exit,budget|改 082d3a434 ≈bacf32521|未定位|
|2648 017b10ac6|lxd/service_linux.go|M +3/−1||同  ≈bacf32521|未定位|
|2648 017b10ac6|scripts-lx/openwrt/lxd-openwrt-setup-ru.sh|M +4/−3||改 4337e0693 ≈bacf32521|未定位|
|2648 017b10ac6|scripts-lx/openwrt/lxd-openwrt-setup.sh|M +4/−3||改 4337e0693 ≈bacf32521|未定位|
|2649 8819cf58d|lxd/update.go|M +96/−12|packedWithUPX,extractBinary,writeFileFrom,createBinary,makeExecutable…|改 b2e8b55b4 ≈31effd5ee|未定位|
|2649 8819cf58d|lxd/update_lowspace.go|M +59/−21|runLowSpaceUpdate,createStageDir,removeStageLeftovers,finishLowSpaceUpdate,gzipFile…|同  ≈31effd5ee|未定位|
|2650 b2e8b55b4|cmd/sing-box/cmd_lxd_lx.go|M +6/−6|LXD_STATE_DIR,UpdateStateDir,Flags,Changed|改 cddf0b5a0 ≈7a5944396|未定位|
|2650 b2e8b55b4|lxd/update.go|M +49/−0|runUpdate,Update,UpdateStateDir,checkUpdateStateDir|改 cddf0b5a0 ≈7a5944396|未定位|
|2651 cddf0b5a0|cmd/sing-box/cmd_lxd_lx.go|M +4/−1|init|改 2f026613b ≈31512df3f|未定位|
|2651 cddf0b5a0|lxd/update.go|M +112/−33|refreshInstallMarker,latestReleaseTag,sameLine,lineName,lineReleaseTag…|改 2f026613b ≈31512df3f|未定位|
|2652 9ff87acb7|lxd/hooks.go|M +30/−7|record,configured,hookStubBefore20261222,renderHookStub|改 df91395b7 ≈0713de918|未定位|
|2653 df91395b7|lxd/commands.go|M +172/−36|validateCommands,newCommandRunner,checkOutcomeDir,commandsUnavailable,checkOutcomeFolders…|改 59006682a ≈4ec7bb8eb|未定位|
|2653 df91395b7|lxd/commands_process_darwin.go|A +20/−0|processStamp|同  ≈4ec7bb8eb|未定位|
|2653 df91395b7|lxd/commands_process_linux.go|A +30/−0|processStamp|同  ≈4ec7bb8eb|未定位|
|2653 df91395b7|lxd/commands_process_other.go|A +6/−0|processStamp|同  ≈4ec7bb8eb|未定位|
|2653 df91395b7|lxd/commands_unix.go|M +64/−7|spawnDetached,systemdScope|同  ≈4ec7bb8eb|未定位|
|2653 df91395b7|lxd/commands_windows.go|M +5/−2|spawnDetached,processStamp|同  ≈4ec7bb8eb|未定位|
|2653 df91395b7|lxd/daemon.go|M +1/−0|Run|改 a87f468c9 ≈4ec7bb8eb|未定位|
|2653 df91395b7|lxd/hooks.go|M +18/−8|newHookRunner,hookLogDir,logTrusted,fire|同  ≈4ec7bb8eb|未定位|
|2653 df91395b7|lxd/hooks_unix.go|M +6/−2|file,output,OpenFile|同  ≈4ec7bb8eb|未定位|
|2653 df91395b7|lxd/pathgate.go|M +6/−0||同  ≈4ec7bb8eb|未定位|
|2654 a87f468c9|common/lxtailscale/lxtailscale.go|A +28/−0|SetCheckStateDirectory,CheckStateDirectory|同  ≈0ae2b66ea|FIX-08 protocol/tailscale/endpoint.go|
|2654 a87f468c9|lxd/daemon.go|M +3/−0|Run|同  ≈0ae2b66ea|未定位|
|2654 a87f468c9|lxd/tailscale_path.go|M +51/−2|checkTaildropFolder,foreignStateDir,foreignStateDirMissing,prepareNodeDirs|同  ≈0ae2b66ea|FIX-08 protocol/tailscale/endpoint.go|
|2654 a87f468c9|protocol/tailscale/start_failure_lx.go|M +10/−1|startStageLx|改  ≈0ae2b66ea|FIX-08 protocol/tailscale/endpoint.go|
|2655 2e1e8a369|lxd/corelog.go|M +0/−12|coreLogPath,coreLogOutput|同  ≈dd9bb553f|未定位|
|2655 2e1e8a369|lxd/trustdir.go|M +0/−7|statFile,errTrust|同  ≈dd9bb553f|未定位|
|2657 2f026613b|cmd/sing-box/cmd_lxd_lx.go|M +4/−3|init|改 77f5cb80e ≈7ee2c850f|未定位|
|2657 2f026613b|lxd/update.go|M +37/−55|refreshInstallMarker,lineName,lineReleaseTag,lineReleaseOnPage,fetchText…|改 77f5cb80e ≈7ee2c850f|未定位|
|2658 77f5cb80e|cmd/sing-box/cmd_lxd_lx.go|M +4/−3||改 13cb052cb ≈1d146fb2d|未定位|
|2658 77f5cb80e|lxd/daemonconfig.go|M +4/−0|〔略〕|同  ≈1d146fb2d|未定位|
|2658 77f5cb80e|lxd/update.go|M +37/−14|waitForCore,probeClient,coreProbe,UpdateStateDir,isDirectory…|同  ≈1d146fb2d|未定位|
|2660 082d3a434|lxd/close_deadline.go|M +5/−4|procd,launchd,exit,budget|同  ≈64b90354e|未定位|
|2660 082d3a434|lxd/service_darwin.go|M +1/−1|newServiceEnv|同  ≈64b90354e|未定位|
|2662 6cab9314b|option/group.go|M +1/−1||改  ≈2b87eddb1|同路径|
|2663 048738da1|protocol/group/urltest_complaint_lx.go|M +11/−12|complainAll|同  ≈99894e209|JJB-ARCH-03 protocol/group/selector.go|
|2663 048738da1|protocol/group/urltest_hold_lx.go|M +3/−3|holdCheck|改 70c151d91 ≈99894e209|JJB-ARCH-03 protocol/group/selector.go|
|2663 048738da1|protocol/group/urltest_hooks_lx.go|M +5/−1|startLx,afterTestLx|改 0f79036d5 ≈99894e209|JJB-ARCH-03 protocol/group/selector.go|
|2663 048738da1|protocol/group/urltest_ordered_lx.go|M +3/−1|settle|同  ≈99894e209|JJB-ARCH-03 protocol/group/selector.go|
|2663 048738da1|protocol/group/urltest_penalty_lx.go|M +1/−1|leaveBad|改 1e132dbde ≈99894e209|JJB-ARCH-03 protocol/group/selector.go|
|2663 048738da1|protocol/group/urltest_policy_lx.go|M +4/−3|mode|同  ≈99894e209|JJB-ARCH-03 protocol/group/selector.go|
|2663 048738da1|protocol/group/urltest_rr_heal_lx.go|M +8/−1|rrHasCandidate|改 0f79036d5 ≈99894e209|JJB-ARCH-03 protocol/group/selector.go|
|2663 048738da1|protocol/group/urltest_rr_run_lx.go|M +8/−4|leafAnswered,rrBatchBegin|改 70c151d91 ≈99894e209|JJB-ARCH-03 protocol/group/selector.go|
|2663 048738da1|protocol/group/urltest_runs_lx.go|M +111/−35|answers,withRunSignalsLx,runSignalsLx,runContext,runLx…|改 70322a19e ≈99894e209|JJB-ARCH-03 protocol/group/selector.go|
|2663 048738da1|protocol/group/urltest_urgent_lx.go|M +8/−3|wait|改 1e132dbde ≈99894e209|JJB-ARCH-03 protocol/group/selector.go|
|2664 0f79036d5|protocol/group/urltest_hooks_lx.go|M +3/−2|probeGatedLx|改 70c151d91 ≈847ce4da2|JJB-ARCH-03 protocol/group/selector.go|
|2664 0f79036d5|protocol/group/urltest_rr_heal_lx.go|M +1/−1||改 70322a19e ≈847ce4da2|JJB-ARCH-03 protocol/group/selector.go|
|2664 0f79036d5|protocol/group/urltest_rr_queue_lx.go|M +1/−1||同  ≈847ce4da2|JJB-ARCH-03 protocol/group/selector.go|
|2664 0f79036d5|protocol/group/urltest_rr_shift_lx.go|M +1/−1||同  ≈847ce4da2|JJB-ARCH-03 protocol/group/selector.go|
|2664 0f79036d5|protocol/group/urltest_rr_track_lx.go|M +2/−2||同  ≈847ce4da2|JJB-ARCH-03 protocol/group/selector.go|
|2665 1e132dbde|protocol/group/urltest_penalty_lx.go|M +6/−34|penalize|同  ≈75b715838|JJB-ARCH-03 protocol/group/selector.go|
|2665 1e132dbde|protocol/group/urltest_urgent_lx.go|M +21/−8|state,leaveSelected,reselectLost|改 d8b3f2c2c ≈75b715838|JJB-ARCH-03 protocol/group/selector.go|
|2666 70322a19e|protocol/group/urltest_rr_heal_lx.go|M +2/−13|rrProbeNode|同  ≈a932cb2f0|JJB-ARCH-03 protocol/group/selector.go|
|2666 70322a19e|protocol/group/urltest_runs_lx.go|M +19/−13|goRequestLx,probeOnceLx|改 d8b3f2c2c ≈a932cb2f0|JJB-ARCH-03 protocol/group/selector.go|
|2667 933e12395|protocol/group/urltest_rr_firstbyte_lx.go|M +12/−5|set,await,wrote|同  ≈00f6957ff|JJB-ARCH-03 protocol/group/selector.go|
|2667 933e12395|protocol/group/urltest_rr_udp_lx.go|M +1/−5|sent|同  ≈00f6957ff|JJB-ARCH-03 protocol/group/selector.go|
|2669 d8b3f2c2c|protocol/group/urltest_runs_lx.go|M +12/−3|runLx,end,noteSignals|改 70c151d91 ≈4e1e6e3e7|JJB-ARCH-03 protocol/group/selector.go|
|2669 d8b3f2c2c|protocol/group/urltest_urgent_lx.go|M +1/−3|networkChangedLx|改 70c151d91 ≈4e1e6e3e7|JJB-ARCH-03 protocol/group/selector.go|
|2670 5d9a9b595|service/oomkiller/runtime_limit_lx.go|M +7/−4|nextStateRuntimeLimit,resetDueRuntimeLimit|同  ≈9419bace3|未定位|
|2671 e6a55c597|daemon/probe_transport_lx.go|A +65/−0|newProbeTransport|同  ≈75e931e05|MEM-07 daemon/started_service.go|
|2671 e6a55c597|daemon/started_service_command_lx.go|M +6/−40|GetURLViaOutbound|改 9e33a3e73 ≈75e931e05|MEM-07 daemon/started_service.go|
|2671 e6a55c597|daemon/started_service_conntest_lx.go|M +8/−28|waitRouteClosed,runHTTP|改 1d689f959 ≈75e931e05|MEM-07 daemon/started_service.go|
|2672 1d689f959|daemon/started_service_conntest_lx.go|M +9/−5|StartConnectionTest,observe|改 6b9189606 ≈c59985e6a|MEM-07 daemon/started_service.go|
|2672 1d689f959|daemon/started_service_stun_lx.go|M +10/−8|startSTUNTestLx|改 6de675a78 ≈c59985e6a|MEM-07 daemon/started_service.go|
|2672 1d689f959|daemon/stream_stall_lx.go|A +68/−0|Send,stalled,runGuardedStream|改 1427c942b ≈c59985e6a|MEM-07 daemon/started_service.go|
|2673 6de675a78|common/lxtrace/probe_inbound_lx.go|A +19/−0|IsProbeInbound|同  ≈eb2b99ce0|未定位|
|2673 6de675a78|common/trafficcontrol/rule_traffic_lx.go|M +9/−1|RuleTrafficLx|同  ≈eb2b99ce0|未定位|
|2673 6de675a78|daemon/conntest_lx.go|M +1/−1||改 c74cc1e67 ≈eb2b99ce0|MEM-07 daemon/started_service.go|
|2673 6de675a78|daemon/started_service_nq_lx.go|M +1/−1||改 1427c942b ≈eb2b99ce0|MEM-07 daemon/started_service.go|
|2673 6de675a78|daemon/started_service_stun_lx.go|M +1/−1||同  ≈eb2b99ce0|MEM-07 daemon/started_service.go|
|2674 6b9189606|common/lxtrace/findings_lx.go|M +7/−9|findIPRulesNotEvaluated,selectedRuleIndex|同  ≈90ced2d38|未定位|
|2674 6b9189606|common/lxtrace/findings_stub.go|M +0/−1||同  ≈90ced2d38|未定位|
|2674 6b9189606|common/lxtrace/trace_lx.go|M +75/−8|rootCause,String,action,RuleMatched,AttrRefusedRule…|改 0940c3b5c ≈90ced2d38|未定位|
|2674 6b9189606|common/lxtrace/trace_stub.go|M +4/−0|Routed,RuleMatched,AttrRefusedRule|同  ≈90ced2d38|未定位|
|2674 6b9189606|daemon/started_service_conntest_lx.go|M +4/−7|recordRouteError,connectionTestTUNs,connectionTestRouteRules|改 c74cc1e67 ≈90ced2d38|MEM-07 daemon/started_service.go|
|2674 6b9189606|route/rule_hits_lx.go|M +10/−2|initRuleHits|改  ≈90ced2d38|JJB-ARCH-03 route/route.go|
|2675 c74cc1e67|daemon/conntest_config_lx.go|A +79/−0|conntestOptionsLx,multiplexedLx|同  ≈6b10b9b3e|MEM-07 daemon/started_service.go|
|2675 c74cc1e67|daemon/conntest_lx.go|M +2/−39|resolveNode,multiplexed,synthesizeAfterDial|改 4c49b0ad0 ≈6b10b9b3e|MEM-07 daemon/started_service.go|
|2675 c74cc1e67|daemon/instance.go|M +2/−0||改  ≈6b10b9b3e|MEM-07 同路径|
|2675 c74cc1e67|daemon/instance_command_lx_stub.go|M +3/−0|captureRunningConfig|同  ≈6b10b9b3e|MEM-07 daemon/started_service.go|
|2675 c74cc1e67|daemon/started_service_conntest_lx.go|M +3/−10|findingState|改 4c49b0ad0 ≈6b10b9b3e|MEM-07 daemon/started_service.go|
|2676 58dc57d99|common/dnstrack/manager.go|M +1/−1||同  ≈b2177a7f3|未定位|
|2677 f7f5f3666|cmd/sing-box/cmd_api_peers_lx.go|M +14/−7|runAPIPeers,wireGuardEndpointTags|同  ≈51c2a0653|未定位|
|2677 f7f5f3666|cmd/sing-box/cmd_api_tailscale_peers_lx.go|M +1/−0|Flags,StringVar|同  ≈51c2a0653|FIX-08 protocol/tailscale/endpoint.go|
|2678 9e33a3e73|cmd/sing-box/cmd_api_group_pool_lx.go|M +3/−3|runAPIGroupPool|同  ≈95fb8c1f3|未定位|
|2678 9e33a3e73|daemon/started_service_actual_lx.go|M +1/−1|group|同  ≈95fb8c1f3|MEM-07 daemon/started_service.go|
|2678 9e33a3e73|daemon/started_service_command_lx.go|M +4/−4|GetOutbounds|改  ≈95fb8c1f3|MEM-07 daemon/started_service.go|
|2678 9e33a3e73|experimental/libbox/command_client_command_lx.go|M +6/−6|Slots,GetPool|改 |MEM-07 experimental/libbox/command_server.go|
|2679 ceed668a1|daemon/started_service_stats_lx.go|M +4/−0|StartedAt|改 |MEM-07 daemon/started_service.go|
|2680 e0dee8a67|daemon/started_service.go|M +8/−2|SubscribeStatus|改 1427c942b ≈8ea32ec20|MEM-07 同路径|
|2680 e0dee8a67|daemon/status_traffic_lx.go|A +27/−0|readStatusTrafficLx,trafficManagerLx|同  ≈8ea32ec20|MEM-07 daemon/started_service.go|
|2682 1427c942b|daemon/started_service.go|M +5/−0|StartNetworkQualityTest|改  ≈112da52a9|MEM-07 同路径|
|2682 1427c942b|daemon/started_service_nq_lx.go|M +12/−0|guardNetworkQualityTestLx|同  ≈112da52a9|MEM-07 daemon/started_service.go|
|2682 1427c942b|daemon/started_service_nq_lx_stub.go|M +4/−0|guardNetworkQualityTestLx|同  ≈112da52a9|MEM-07 daemon/started_service.go|
|2682 1427c942b|daemon/stream_stall_lx.go|M +7/−2|Lock,Unlock|同  ≈112da52a9|MEM-07 daemon/started_service.go|
|2684 5d9f4bdf1|protocol/wireguard/endpoint.go|M +9/−9|NewEndpoint,SuspendIfIdle,TeardownIfSlept|改 f39e5dba1 ≈e0f0b6615|ARCH-01/FIX-01 同路径|
|2684 5d9f4bdf1|protocol/wireguard/endpoint_lazy_lx.go|M +24/−14|budgetRegister,fallAsleepLocked,TeardownForBudget|改  ≈e0f0b6615|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2684 5d9f4bdf1|protocol/wireguard/endpoint_toggle_lx.go|M +4/−5|SetEnabled|改  ≈e0f0b6615|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2685 3ed10dfd8|transport/wireguard/endpoint.go|M +37/−76|NewEndpoint,Teardown,Close,Suspend,Lookup…|离 e3b4fc774|ARCH-01/FIX-01 同路径|
|2685 3ed10dfd8|transport/wireguard/endpoint_quiesce_lx.go|M +18/−23|QuiesceForShutdown,PauseSeqForTest,QuiescedForTest|离 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2685 3ed10dfd8|transport/wireguard/peer_status_lx.go|M +3/−3|Lock,Unlock|离 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2686 f9e4d2012|box_lx_tools_endpoint.go|M +15/−11|startToolsEndpoint,toolsEndpointChain|改  ≈744fa75f6|未定位|
|2689 7ca56b977|transport/trusttunnel/client.go|M +60/−16|openStream,roundTrip,probeStale,check,silentFor…|改 c26b4e511 ≈1a7092ed7|FIX-03 同路径|
|2689 7ca56b977|transport/trusttunnel/errors.go|M +7/−0|isStreamClosed,isStreamReset|同  ≈1a7092ed7|FIX-03 同路径|
|2689 7ca56b977|transport/trusttunnel/errors_quic.go|M +7/−0|quicStreamClosedError,isQUICStreamReset|同  ≈1a7092ed7|FIX-03 同路径|
|2689 7ca56b977|transport/trusttunnel/errors_quic_stub.go|M +4/−0|quicStreamClosedError,isQUICStreamReset|同  ≈1a7092ed7|FIX-03 同路径|
|2690 c26b4e511|transport/trusttunnel/client.go|M +102/−27|NewClient,Check,drop,retryable,liveSession…|改 6fab042ce ≈119ab7b0d|FIX-03 同路径|
|2691 fefc5e5ea|transport/trusttunnel/service_udp.go|M +32/−0|dispatch,idlestLocked,markActivity,WritePacket|改 693e8c7b7 ≈78ed00a64|FIX-03 同路径|
|2693 82a3500e8|transport/trusttunnel/auth.go|M +26/−5|BasicAuthorization,update|同  ≈7b8f01966|FIX-03 同路径|
|2693 82a3500e8|transport/trusttunnel/service.go|M +1/−1|ServeHTTP|改 693e8c7b7 ≈7b8f01966|FIX-03 同路径|
|2694 6fab042ce|protocol/trusttunnel/outbound.go|M +1/−0|NewOutbound|同  ≈74d3b04d3|FIX-03 同路径|
|2694 6fab042ce|transport/trusttunnel/client.go|M +9/−0|NewClient|改 6ba2fe67d ≈74d3b04d3|FIX-03 同路径|
|2694 6fab042ce|transport/trusttunnel/client_http2.go|M +1/−4|connectHTTP2|同  ≈74d3b04d3|FIX-03 同路径|
|2695 6ba2fe67d|protocol/trusttunnel/inbound.go|M +1/−4|Start|同  ≈726a9bc64|FIX-03 同路径|
|2695 6ba2fe67d|transport/trusttunnel/client.go|M +1/−1|NewClient|改 693e8c7b7 ≈726a9bc64|FIX-03 同路径|
|2695 6ba2fe67d|transport/trusttunnel/client_quic.go|M +2/−1|half|改 8ae6f5e00 ≈726a9bc64|FIX-03 同路径|
|2695 6ba2fe67d|transport/trusttunnel/client_quic_stub.go|M +2/−1|half|同  ≈726a9bc64|FIX-03 同路径|
|2697 ba68cfdfe|protocol/vless/encryption/client.go|M +0/−4|Init,IsFullRandomXorMode|同  ≈241bca639|同路径|
|2697 ba68cfdfe|protocol/vless/encryption/common.go|M +0/−9|Upstream,IsEncryptionLayer|同  ≈241bca639|同路径|
|2697 ba68cfdfe|protocol/vless/encryption/xor.go|M +0/−4|Upstream,IsEncryptionLayer|同  ≈241bca639|同路径|
|2698 c561f295e|common/tls/reality_client.go|M +15/−21|prepareClientHello|改 405afab8d|LXPORT-04 同路径|
|2699 405afab8d|common/tls/reality_client.go|M +2/−2|prepareClientHello|改  ≈3d63fcd41|LXPORT-04 同路径|
|2699 405afab8d|option/tls_lx.go|M +3/−2|sniff_guard|改 |未定位|
|2700 693e8c7b7|transport/trusttunnel/client.go|M +23/−7|drop,openStream,probeStale,getSession,getSessionAgain…|同  ≈639b54ffb|FIX-03 同路径|
|2700 693e8c7b7|transport/trusttunnel/service.go|M +1/−1|serveHTTP2|改 9e5aa186e ≈639b54ffb|FIX-03 同路径|
|2700 693e8c7b7|transport/trusttunnel/service_quic.go|M +1/−1|ServeQUIC|改  ≈639b54ffb|FIX-03 同路径|
|2700 693e8c7b7|transport/trusttunnel/service_udp.go|M +55/−22|contextWithUDPFlows,newUDPFlowTable,add,remove,serveUDP…|同  ≈639b54ffb|FIX-03 同路径|
|2704 9e5aa186e|transport/trusttunnel/service.go|M +1/−1|ServeHTTP|同  ≈b0fdbe95d|FIX-03 同路径|
|2705 8ae6f5e00|transport/trusttunnel/client_quic.go|M +30/−2|roundTrip,Write,close|改  ≈23f340f90|FIX-03 同路径|
|2710 91dd1c682|constant/proxy.go|M +0/−31||改  ≈025f15f9c|同路径|
|2710 91dd1c682|constant/urltest_lx.go|A +36/−0|list,const,mode,fails,decoder|同  ≈025f15f9c|未定位|
|2711 0cb5f16b9|experimental/libbox/report.go|M +0/−88|chownReport,pruneReports,reportDirSize|改  ≈135d6a1b0|MEM-07 同路径|
|2711 0cb5f16b9|experimental/libbox/report_prune_lx.go|A +96/−0|pruneReports,reportDirSize|同  ≈135d6a1b0|MEM-07 experimental/libbox/command_server.go|
|2712 07737595b|dns/client_log.go|M +0/−141|emitQueryEvent,emitFailedQuery,processInfoFromContext,answersFromMessage|同  ≈3d03e63dc|JJB-ARCH-05 同路径|
|2712 07737595b|dns/client_log_lx.go|A +155/−0|emitQueryEvent,emitFailedQuery,processInfoFromContext,answersFromMessage|同  ≈3d03e63dc|JJB-ARCH-05 dns/router.go|
|2713 e3b4fc774|transport/wireguard/endpoint.go|M +0/−153|NewEndpoint,Teardown,Rebuild,TornDown,Close…|离 600a457c0|ARCH-01/FIX-01 同路径|
|2713 e3b4fc774|transport/wireguard/endpoint_lazy_lx.go|M +56/−0|Inet4Address,Teardown,Rebuild,TornDown|离 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2713 e3b4fc774|transport/wireguard/endpoint_suspended_lx.go|M +96/−0|Suspended,Suspend,Resume,ActiveTCPFlows,TransferTotals|离 ecc7c0bab|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2714 f39e5dba1|protocol/wireguard/endpoint.go|M +0/−235|Start,stampActivity,IdleSince,SuspendIfIdle,SleepSince…|改 4ea5bbb05|ARCH-01/FIX-01 同路径|
|2714 f39e5dba1|protocol/wireguard/endpoint_idle_lx.go|A +242/−0|stampActivity,IdleSince,SuspendIfIdle,SleepSince,TeardownIfSlept…|改 b6798473a|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2715 600a457c0|transport/wireguard/endpoint.go|M +1/−32|NewEndpoint|离 ecc7c0bab ≈3d46aa2e2|ARCH-01/FIX-01 同路径|
|2715 600a457c0|transport/wireguard/endpoint_awg_mtu_lx.go|A +44/−0|awgMTU|改 db0d3d351 ≈3d46aa2e2|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2716 2c57714e9|common/lxmtu/map.go|D +0/−192|AlignMap,alignMapTunnel,mapPadding,mapCarriesIPv6,prefixIs6…|离 |未定位|
|2716 2c57714e9|common/lxmtu/mode.go|M +0/−16|String,ChainReason|改 b84217b82 ≈2d369bfa7|未定位|
|2718 ecc7c0bab|transport/wireguard/endpoint.go|M +0/−16|SetResumeErrHookForTest,BindUpdate,RebindIfSessionStale|离 2d6273d73|ARCH-01/FIX-01 同路径|
|2718 ecc7c0bab|transport/wireguard/endpoint_suspended_lx.go|M +16/−0|TransferTotals,SetResumeErrHookForTest,RebindIfSessionStale|离 f4dd860de|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2719 f4dd860de|transport/wireguard/endpoint_suspended_lx.go|M +9/−7|Suspended|离 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2724 59006682a|lxd/commands.go|M +29/−13|view,exitCode|同  ≈8dd1620c9|未定位|
|2726 7e7b9f9d6|transport/v2rayxhttp/conn.go|M +3/−1|dialPacketUp|同  ≈dbf9fa1ff|FIX-02 同路径|
|2726 7e7b9f9d6|transport/v2rayxhttp/packetup.go|M +73/−141|newPacketConn,releaseWhenIdle,readLoop,nextPostDelay,Close…|改 6fab8be33 ≈dbf9fa1ff|FIX-02 transport/v2rayxhttp/conn.go|
|2726 7e7b9f9d6|transport/v2rayxhttp/xmux.go|M +9/−0|roundTrip,dead|同  ≈dbf9fa1ff|FIX-02 同路径|
|2727 6fab8be33|transport/v2rayxhttp/late_reader.go|M +9/−5|setupReader|同  ≈de7d7db07|FIX-02 transport/v2rayxhttp/conn.go|
|2727 6fab8be33|transport/v2rayxhttp/packetup.go|M +0/−9|releaseWhenIdle,setupReader|同  ≈de7d7db07|FIX-02 transport/v2rayxhttp/conn.go|
|2731 474519739|common/lxmss/lxmss.go|A +100/−0|LowerIPv6,lowerOptions|同  ≈272dff826|未定位|
|2732 66e5ea487|protocol/masque/narrow_path_lx.go|A +73/−0|narrow,watch,largeDatagram,Read,tunnelPath|离 |ARCH-03/FIX-07 transport/masque/client.go|
|2732 66e5ea487|protocol/masque/outbound.go|M +18/−2|ensureSession,connectH3Once,pumpToTunnel|离 80afa1748|ARCH-03/FIX-07 transport/masque/client.go|
|2745 db0d3d351|common/lxmtu/graph.go|M +1/−1|tunnelFields|改 b84217b82 ≈ee183d97d|未定位|
|2745 db0d3d351|common/lxmtu/table.go|M +11/−3|IsQUICType,TunnelDefaultMTU|改  ≈ee183d97d|未定位|
|2745 db0d3d351|transport/wireguard/endpoint_awg_mtu_lx.go|M +6/−2|awgMTU|改  ≈ee183d97d|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2746 b84217b82|box_lx.go|M +16/−9|expandLXDetour,alignPathMTU,mtuAlignChanges|改  ≈7522d773e|未定位|
|2746 b84217b82|common/lxmtu/graph.go|M +15/−7|Validate,Align,alignOf,alignQUIC|改 200ff5197 ≈7522d773e|未定位|
|2746 b84217b82|common/lxmtu/mode.go|M +17/−3|FieldChanged,String|改 d22cc4f74 ≈7522d773e|未定位|
|2746 b84217b82|common/lxmtu/parrot.go|A +127/−0|ChromeParrotPacketSize,chromeParrotOptions,alignChromeParrot,chromeParrotWarnings,quicReason…|改 200ff5197 ≈7522d773e|未定位|
|2748 200ff5197|common/lxmtu/graph.go|M +16/−7|alignOf,alignQUIC|改  ≈da8bed2b4|未定位|
|2748 200ff5197|common/lxmtu/obfs.go|A +77/−0|obfsOf,String,quicSizeCeiling,frameWarning|改 |未定位|
|2748 200ff5197|common/lxmtu/parrot.go|M +10/−7|chromeParrotOptions,alignChromeParrot,chromeParrotWarnings,quicReason|改 d22cc4f74 ≈da8bed2b4|未定位|
|2750 d22cc4f74|common/lxmtu/mode.go|M +4/−1|String|同  ≈5a2174f39|未定位|
|2750 d22cc4f74|common/lxmtu/parrot.go|M +17/−7|chromeParrotOptions,alignChromeParrot,chromeParrotWarnings,chromeParrotWarning|同  ≈5a2174f39|未定位|
|2754 2d6273d73|adapter/dns.go|M +0/−1||改  ≈5a7162f03|同路径|
|2754 2d6273d73|adapter/inbound.go|M +33/−39|DNSResponseAddresses,AppendDNSRecordAddresses|改  ≈5a7162f03|同路径|
|2754 2d6273d73|adapter/tailscale.go|M +1/−0|StderrFD|改  ≈b7cc4b827|FIX-08 同路径|
|2754 2d6273d73|cmd/sing-box/cmd_merge.go|M +3/−0|mergeTLSInboundOptions|同  ≈b7cc4b827|同路径|
|2754 2d6273d73|common/networkquality/networkquality.go|M +53/−51|measureParallel,measureDirection,collectProbeRound,runProbe|同  ≈b7cc4b827|同路径|
|2754 2d6273d73|common/sniff/quic.go|M +1/−1|QUICClientHello|同  ≈5a7162f03|同路径|
|2754 2d6273d73|common/sniff/tls.go|M +1/−4|TLSClientHello|同  ≈5a7162f03|同路径|
|2754 2d6273d73|common/tls/std_server.go|M +8/−5|NewSTDServer|改  ≈8b9dbbf92|LXPORT-04 同路径|
|2754 2d6273d73|dns/extension_edns0_tcp_keepalive.go|A +49/−0|SetTCPKeepalive,StripTCPKeepalive|同  ≈b7cc4b827|JJB-ARCH-05 dns/router.go|
|2754 2d6273d73|dns/router.go|M +15/−90|NewRouter,prepareExchange,recordReverseMapping,echPublicName,ClearCache…|改 db04c1a3c ≈5a7162f03|JJB-ARCH-05 同路径|
|2754 2d6273d73|dns/transport/fakeip/fakeip.go|M +5/−1|Reset|同  ≈b7cc4b827|FIX-04 同路径|
|2754 2d6273d73|dns/transport/multiplexer.go|M +4/−10|readSingle,writePooled,dialConn|改  ≈b7cc4b827|FIX-04 同路径|
|2754 2d6273d73|dns/transport/tcp.go|M +4/−44|readMessage,writeMessage,setEDNS0TCPKeepalive,stripEDNS0TCPKeepalive|同  ≈b7cc4b827|FIX-04 同路径|
|2754 2d6273d73|experimental/clashapi/server.go|M +17/−1|NewServer,Start,webSocketOrigin|改  ≈94bd31257|同路径|
|2754 2d6273d73|experimental/libbox/fdroid_mirrors.go|M +12/−12||改  ≈b7cc4b827|MEM-07 同路径|
|2754 2d6273d73|experimental/libbox/native_shell_session.go|M +7/−0|MasterFD,StderrFD|改  ≈b7cc4b827|MEM-07 同路径|
|2754 2d6273d73|experimental/libbox/ssh_shell.go|M +2/−0|StderrFD|同  ≈b7cc4b827|MEM-07 同路径|
|2754 2d6273d73|option/api.go|M +1/−1||同  ≈b7cc4b827|同路径|
|2754 2d6273d73|protocol/dns/handle.go|M +8/−4|NewDNSConnection,writeStreamResponse|同  ≈b7cc4b827|JJB-ARCH-05 同路径|
|2754 2d6273d73|protocol/naive/inbound_conn.go|M +22/−40|readWithPadding,writerMTU|同  ≈b7cc4b827|同路径|
|2754 2d6273d73|protocol/tailscale/tailssh/server.go|M +8/−4|connInfoFromContext,handleSession,pumpSession|改 |FIX-08 同路径|
|2754 2d6273d73|protocol/tailscale/tailssh/server_helper_unix.go|M +22/−2|systemHostKeyPath,newAgentListener|改 |FIX-08 同路径|
|2754 2d6273d73|protocol/tailscale/tailssh/session.go|M +2/−0|Stderr|改  ≈561728142|FIX-08 同路径|
|2754 2d6273d73|protocol/tailscale/tailssh/session_android.go|M +16/−10|selectShellBackend|改  ≈b7cc4b827|FIX-08 同路径|
|2754 2d6273d73|protocol/tailscale/tailssh/session_direct.go|A +36/−0|selectShellBackend,OpenSession,Close|改  ≈8762d1760|FIX-08 protocol/tailscale/endpoint.go|
|2754 2d6273d73|protocol/tailscale/tailssh/session_platform.go|M +18/−0|OpenSession,Write,Stderr|改  ≈561728142|FIX-08 同路径|
|2754 2d6273d73|protocol/tailscale/tailssh/session_unix.go|M +0/−28|selectShellBackend,CheckServerSupport,OpenSession,Close|改  ≈b7cc4b827|FIX-08 同路径|
|2754 2d6273d73|protocol/tailscale/tailssh/session_windows.go|M +38/−18|Write,Stderr,openPipeSession,Close|改  ≈561728142|FIX-08 同路径|
|2754 2d6273d73|protocol/tailscale/tailssh/shell_unix.go|M +10/−1|OpenPtyShell,OpenSocketpairShell,MasterFD,Stderr,Close|改  ≈561728142|FIX-08 同路径|
|2754 2d6273d73|protocol/tailscale/tailssh/subprocess_unix.go|M +35/−9|StartPtyProcess,StartSocketpairProcess|同  ≈b7cc4b827|FIX-08 同路径|
|2754 2d6273d73|protocol/tailscale/tailssh/user.go|M +4/−2|resolveLocalUser|改  ≈8762d1760|FIX-08 同路径|
|2754 2d6273d73|protocol/tailscale/tailssh/user_android.go|M +25/−2|resolveLocalUserNative|改  ≈b7cc4b827|FIX-08 同路径|
|2754 2d6273d73|protocol/tailscale/tailssh/user_unix.go|M +2/−1|resolveLocalUserNative|改  ≈8762d1760|FIX-08 同路径|
|2754 2d6273d73|protocol/tailscale/tailssh/user_windows.go|M +2/−1|resolveLocalUserNative|改  ≈b7cc4b827|FIX-08 同路径|
|2754 2d6273d73|route/route.go|M +0/−2|prepareMatchMetadata|改  ≈5a7162f03|JJB-ARCH-03 同路径|
|2754 2d6273d73|route/rule/rule_item_process_name.go|M +10/−2|NewProcessItem,Match,processMatchKey|改  ≈94d6bf110|JJB-ARCH-03 同路径|
|2754 2d6273d73|route/rule/rule_item_process_path.go|M +2/−2|NewProcessPathItem,Match|改  ≈94d6bf110|JJB-ARCH-03 同路径|
|2754 2d6273d73|service/api/web_bridge_websocket.go|M +1/−1|serveWebSocket|改  ≈b7cc4b827|同路径|
|2754 2d6273d73|service/ssmapi/cache.go|M +10/−19|decodeCache,encodeCache,typedAtomicInt64Map,typedMap|同  ≈b7cc4b827|同路径|
|2754 2d6273d73|service/ssmapi/user.go|M +21/−16|NewUserManager,List,Add,Update,Delete|同  ≈b7cc4b827|同路径|
|2754 2d6273d73|transport/v2raywebsocket/client.go|M +7/−0|NewClient|改  ≈9ec0aff35|同路径|
|2754 2d6273d73|transport/wireguard/endpoint.go|M +1/−1|Start|离  ≈eed15eaa5|ARCH-01/FIX-01 同路径|
|2756 70c151d91|adapter/endpoint_ready_lx.go|M +13/−0|instead,EndpointNotReady|同  ≈7d46d1726|未定位|
|2756 70c151d91|common/urltest/history_lx.go|M +20/−0|RestoreURLTestHistoryLx,UpdateURLTestHistoryKeepNewerLx|同  ≈098dc73d1|未定位|
|2756 70c151d91|protocol/group/urltest.go|M +4/−2|URLTestOutbounds,urlTestOutbounds,test|改 |JJB-ARCH-03 同路径|
|2756 70c151d91|protocol/group/urltest_hold_lx.go|M +1/−0|holdCheck|同  ≈7d46d1726|JJB-ARCH-03 protocol/group/selector.go|
|2756 70c151d91|protocol/group/urltest_hooks_lx.go|M +4/−2|testNodes|同  ≈7d46d1726|JJB-ARCH-03 protocol/group/selector.go|
|2756 70c151d91|protocol/group/urltest_recheck_lx.go|A +496/−0|due,withRecheckGroupLx,withRecheckRunLx,recheckRunLx,probeRefusedLx…|同 |JJB-ARCH-03 protocol/group/selector.go|
|2756 70c151d91|protocol/group/urltest_rr_run_lx.go|M +12/−2|withProbeFailed,probeFailedLx,probeFailedMemberLx|同 |JJB-ARCH-03 protocol/group/selector.go|
|2756 70c151d91|protocol/group/urltest_runs_lx.go|M +57/−2|runLx,noteSignals,knownSignals,goRequestLx,probeOnceLx…|同 |JJB-ARCH-03 protocol/group/selector.go|
|2756 70c151d91|protocol/group/urltest_urgent_lx.go|M +1/−0|networkChangedLx|同 |JJB-ARCH-03 protocol/group/selector.go|
|2756 70c151d91|protocol/openconnect/tools_ready_lx.go|M +16/−3|WaitEndpointReady,EndpointNotReady|改 |未定位|
|2756 70c151d91|protocol/openvpn/tools_ready_lx.go|M +16/−3|WaitEndpointReady,EndpointNotReady|改 |未定位|
|2757 378d4b2ac|common/lxready/wait.go|A +120/−0|Held,WindowOf,Ready,Wait|同  ≈ed61bae68|未定位|
|2757 378d4b2ac|protocol/openconnect/client.go|M +6/−0|DialContext|改 |同路径|
|2757 378d4b2ac|protocol/openconnect/ready_wait_lx.go|A +27/−0|waitUpLx|改 |未定位|
|2757 378d4b2ac|protocol/openvpn/client.go|M +6/−0|DialContext|改 |同路径|
|2757 378d4b2ac|protocol/openvpn/ready_wait_lx.go|A +27/−0|waitUpLx|改 |未定位|
|2758 80afa1748|lx-test/warprefusal/alert.go|A +145/−0|ListenAlert,sendAlert,alertRecord,expandLabel|改 |未定位|
|2758 80afa1748|protocol/masque/outbound.go|M +24/−7|connect,connectH3WithBudget,connectH3Once,connectH2,connectH2Once…|离 |ARCH-03/FIX-07 transport/masque/client.go|
|2758 80afa1748|protocol/masque/warp_refusal_lx.go|A +100/−0|refusalLx,withoutRefusalLx,isStaleRegistrationLx,isCertificateRefusedLx,guardedLx|离 |ARCH-03/FIX-07 transport/masque/client.go|
|2758 80afa1748|transport/masque/connectip/connectip.go|M +4/−2|NewProxiedConn|离 |ARCH-03/FIX-07 transport/masque/client.go|
|2762 8251fcc84|common/lxdatagram/batch_linux.go|M +16/−1|batchReads,Read|同 41e9c7cc0 ≈41e9c7cc0|未定位|
|2763 3d9cbd124|daemon/managed_service_grpc.pb.go|M +7/−7|Error|同 41e9c7cc0 ≈41e9c7cc0|MEM-07 同路径|
|2763 3d9cbd124|daemon/started_service_grpc.pb.go|M +77/−77|Error|改 41e9c7cc0 ≈41e9c7cc0|MEM-07 同路径|
|2763 3d9cbd124|experimental/boxdd/desktop_service_grpc.pb.go|M +38/−38|Error|同 41e9c7cc0 ≈41e9c7cc0|同路径|
|2763 3d9cbd124|experimental/libbox/internal/desktop/service.pb.go|M +0/−1||同 41e9c7cc0 ≈41e9c7cc0|MEM-07 同路径|
|2763 3d9cbd124|experimental/v2rayapi/stats_grpc.pb.go|M +4/−4|Error|同 41e9c7cc0 ≈41e9c7cc0|同路径|
|2763 3d9cbd124|transport/v2raygrpc/stream_grpc.pb.go|M +3/−2|Error|同 41e9c7cc0 ≈41e9c7cc0|同路径|
|2772 41e9c7cc0|common/lxdatagram/batch_linux.go|M +16/−1|batchReads,Read|同  ≈8251fcc84|未定位|
|2772 41e9c7cc0|daemon/managed_service_grpc.pb.go|M +7/−7|Error|同  ≈3d9cbd124|MEM-07 同路径|
|2772 41e9c7cc0|daemon/started_service_grpc.pb.go|M +77/−77|Error|改 4c49b0ad0 ≈3d9cbd124|MEM-07 同路径|
|2772 41e9c7cc0|experimental/boxdd/desktop_service_grpc.pb.go|M +38/−38|Error|同  ≈3d9cbd124|同路径|
|2772 41e9c7cc0|experimental/libbox/internal/desktop/service.pb.go|M +0/−1||同  ≈3d9cbd124|MEM-07 同路径|
|2772 41e9c7cc0|experimental/v2rayapi/stats_grpc.pb.go|M +4/−4|Error|同  ≈3d9cbd124|同路径|
|2772 41e9c7cc0|transport/v2raygrpc/stream_grpc.pb.go|M +3/−2|Error|同  ≈3d9cbd124|同路径|
|2773 044368649|protocol/masque/handshake_detour_conn_lx.go|M +1/−1|bind|改 b3a11b646|ARCH-03/FIX-07 transport/masque/client.go|
|2773 044368649|protocol/masque/handshake_detour_verify_lx.go|M +75/−149|newPathWatchLx,noteSent,noteReceived,begin,verdict…|改 b3a11b646|ARCH-03/FIX-07 transport/masque/client.go|
|2775 b3a11b646|protocol/masque/handshake_detour_conn_lx.go|M +3/−1|Write|改 d5f1c3327|ARCH-03/FIX-07 transport/masque/client.go|
|2775 b3a11b646|protocol/masque/handshake_detour_verify_lx.go|M +49/−28|newPathWatchLx,noteSent,noteReceived,holdsProbe,silentSince…|改 3b6c36159|ARCH-03/FIX-07 transport/masque/client.go|
|2779 d5f1c3327|protocol/masque/handshake_detour_conn_lx.go|M +82/−28|WriteInboundBuffers,WaitWriteInboundBuffers,hold,releaseHeld,bind…|改 2f20e1d79 ≈2f20e1d79|ARCH-03/FIX-07 transport/masque/client.go|
|2779 d5f1c3327|protocol/masque/handshake_detour_lx.go|M +4/−0|move|改 2f20e1d79 ≈2f20e1d79|ARCH-03/FIX-07 transport/masque/client.go|
|2781 2f20e1d79|protocol/masque/handshake_detour_conn_lx.go|M +82/−28|WriteInboundBuffers,WaitWriteInboundBuffers,hold,releaseHeld,bind…|改 3b6c36159 ≈d5f1c3327|ARCH-03/FIX-07 transport/masque/client.go|
|2781 2f20e1d79|protocol/masque/handshake_detour_lx.go|M +4/−0|move|改 e1b6025a6 ≈d5f1c3327|ARCH-03/FIX-07 transport/masque/client.go|
|2784 3b6c36159|protocol/masque/handshake_detour_conn_lx.go|M +19/−18|WriteInboundBuffers,WaitWriteInboundBuffers,hold,takeCarried|改 e1b6025a6|ARCH-03/FIX-07 transport/masque/client.go|
|2784 3b6c36159|protocol/masque/handshake_detour_verify_lx.go|M +28/−10|noteReceived,silentSince,seen,proveAddress,reopenUnverified…|改 2397ddbdc|ARCH-03/FIX-07 transport/masque/client.go|
|2785 4ea5bbb05|protocol/wireguard/endpoint.go|M +2/−0|MultiplexEnabled,updateNetworkPause|改 b0edd8ce7|ARCH-01/FIX-01 同路径|
|2785 4ea5bbb05|protocol/wireguard/tunnel_lx.go|M +21/−0|Suspend,DropSessions,Resume,forgetSessionsLx|改 b0edd8ce7|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2785 4ea5bbb05|transport/wireguard/link_heal_lx.go|M +1/−1|healBeforeInitiation|同 c58933457 ≈c58933457|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2785 4ea5bbb05|transport/wireguard/link_lx.go|M +13/−0|Rebind,RebindFresh,DropSessions|改 b0edd8ce7|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2786 b0edd8ce7|protocol/wireguard/endpoint.go|M +15/−3|start,MultiplexEnabled,resumeLocked,updateBind,onPauseUpdated…|改 c58933457|ARCH-01/FIX-01 同路径|
|2786 b0edd8ce7|protocol/wireguard/endpoint_start_lx.go|M +6/−0||改 ae829f1c1|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2786 b0edd8ce7|protocol/wireguard/tunnel_lx.go|M +25/−7|Resume,sleeperNetworkChangedLx|改 ae829f1c1|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2786 b0edd8ce7|transport/wireguard/link_lx.go|M +3/−0|Rebind|改 c58933457|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2787 ae829f1c1|protocol/wireguard/endpoint_start_lx.go|M +2/−0||改 c58933457|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2787 ae829f1c1|protocol/wireguard/tunnel_lx.go|M +4/−0|forgetSessionsLx|改 c58933457|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2788 c58933457|protocol/wireguard/endpoint.go|M +15/−1|start,MultiplexEnabled,resumeLocked,updateBind,onPauseUpdated|改 b6798473a|ARCH-01/FIX-01 同路径|
|2788 c58933457|protocol/wireguard/endpoint_start_lx.go|M +8/−0||改 b6798473a|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2788 c58933457|protocol/wireguard/tunnel_lx.go|M +43/−0|Suspend,DropSessions,Resume,forgetSessionsLx,sleeperNetworkChangedLx|改 b6798473a|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2788 c58933457|transport/wireguard/link_heal_lx.go|M +1/−1|healBeforeInitiation|同  ≈4ea5bbb05|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2788 c58933457|transport/wireguard/link_lx.go|M +16/−0|Rebind,RebindFresh,DropSessions|改 b6798473a|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2790 b6798473a|protocol/wireguard/endpoint.go|M +3/−4|start,resumeLocked,onPauseUpdated|改 0623eb7be|ARCH-01/FIX-01 同路径|
|2790 b6798473a|protocol/wireguard/endpoint_idle_lx.go|M +1/−0|resumeOnDial|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2790 b6798473a|protocol/wireguard/endpoint_start_lx.go|M +3/−3||改 0623eb7be|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2790 b6798473a|protocol/wireguard/tunnel_lx.go|M +31/−11|Resume,forgetSessionsLx,openLinkLx,awaitLinkLx,linkOverdueLx…|改 0623eb7be|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2790 b6798473a|transport/wireguard/link_lx.go|M +1/−1|Rebind|改 3adc95969|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2791 13cb052cb|cmd/sing-box/cmd_lxd_lx.go|M +2/−2|lxdMain,lxdServiceBody|同 |未定位|
|2791 13cb052cb|cmd/sing-box/deprecated_lxd_lx.go|A +39/−0|contextWithLxdDeprecated,ReportDeprecated|同 |未定位|
|2792 3fd4cce2a|lxd/datadir_windows.go|M +6/−1|prepareDataDir|同 |未定位|
|2792 3fd4cce2a|lxd/execsafe_windows.go|M +22/−0|〔略〕|同 |未定位|
|2793 e1b6025a6|option/masque_handshake_detour_lx.go|M +7/−2|checkHandshakeDetour|同 390f16c9a ≈390f16c9a|ARCH-03/FIX-07 transport/masque/client.go|
|2793 e1b6025a6|protocol/masque/handshake_detour_conn_lx.go|M +11/−7|newMovableConnLx,FrontHeadroom,deliver,Write|改 9f999713c|ARCH-03/FIX-07 transport/masque/client.go|
|2793 e1b6025a6|protocol/masque/handshake_detour_lx.go|M +30/−20|DialContext,dialCarried,guardCarrier,resolve|改 db04c1a3c|ARCH-03/FIX-07 transport/masque/client.go|
|2793 e1b6025a6|protocol/masque/handshake_detour_packet_lx.go|M +84/−22|udpHeaderSizeLx,innerPortLx,encodeUDPLx,encodeUDP6Lx,encodeUDP4Lx…|同 390f16c9a ≈390f16c9a|ARCH-03/FIX-07 transport/masque/client.go|
|2794 db04c1a3c|dns/lookup_empty_lx.go|A +7/−0|addresses,New|同 390f16c9a ≈390f16c9a|JJB-ARCH-05 dns/router.go|
|2794 db04c1a3c|dns/router.go|M +1/−1|Lookup|同 390f16c9a ≈390f16c9a|JJB-ARCH-05 同路径|
|2794 db04c1a3c|protocol/masque/handshake_detour_lx.go|M +14/−8|guardCarrier,resolve,isNoAddress|改 9f999713c|ARCH-03/FIX-07 transport/masque/client.go|
|2795 deca46491|transport/masque/client.go|M +1/−0|Suspend|同 390f16c9a ≈390f16c9a|ARCH-03/FIX-07 同路径|
|2795 deca46491|transport/masque/client_around_open_lx.go|M +8/−4|openAroundLx,cancelInterruptedLx|同 390f16c9a ≈390f16c9a|ARCH-03/FIX-07 transport/masque/client.go|
|2795 deca46491|transport/masque/client_restart_lx.go|M +1/−0|access|同 390f16c9a ≈390f16c9a|ARCH-03/FIX-07 transport/masque/client.go|
|2796 9f999713c|protocol/masque/handshake_detour_conn_lx.go|M +18/−4|WaitWriteInboundBuffers,takeCarried,noteReply|同 390f16c9a|ARCH-03/FIX-07 transport/masque/client.go|
|2796 9f999713c|protocol/masque/handshake_detour_lx.go|M +11/−2|DialContext,dialCarried,openCarrier,waitLarge|改 390f16c9a|ARCH-03/FIX-07 transport/masque/client.go|
|2797 390f16c9a|dns/lookup_empty_lx.go|A +7/−0|addresses,New|同  ≈db04c1a3c|JJB-ARCH-05 dns/router.go|
|2797 390f16c9a|dns/router.go|M +1/−1|Lookup|同  ≈db04c1a3c|JJB-ARCH-05 同路径|
|2797 390f16c9a|option/masque_handshake_detour_lx.go|M +7/−2|checkHandshakeDetour|同  ≈e1b6025a6|ARCH-03/FIX-07 transport/masque/client.go|
|2797 390f16c9a|protocol/masque/handshake_detour_conn_lx.go|M +29/−11|newMovableConnLx,FrontHeadroom,WaitWriteInboundBuffers,takeCarried,noteReply…|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2797 390f16c9a|protocol/masque/handshake_detour_lx.go|M +48/−23|DialContext,dialCarried,guardCarrier,resolve,isNoAddress…|改 2397ddbdc|ARCH-03/FIX-07 transport/masque/client.go|
|2797 390f16c9a|protocol/masque/handshake_detour_packet_lx.go|M +84/−22|udpHeaderSizeLx,innerPortLx,encodeUDPLx,encodeUDP6Lx,encodeUDP4Lx…|同  ≈e1b6025a6|ARCH-03/FIX-07 transport/masque/client.go|
|2797 390f16c9a|transport/masque/client.go|M +1/−0|Suspend|同  ≈deca46491|ARCH-03/FIX-07 同路径|
|2797 390f16c9a|transport/masque/client_around_open_lx.go|M +8/−4|openAroundLx,cancelInterruptedLx|同  ≈deca46491|ARCH-03/FIX-07 transport/masque/client.go|
|2797 390f16c9a|transport/masque/client_restart_lx.go|M +1/−0|access|同  ≈deca46491|ARCH-03/FIX-07 transport/masque/client.go|
|2798 2397ddbdc|protocol/masque/handshake_detour_lx.go|M +23/−3|DialContext,move,waitLarge|改 10e971e68|ARCH-03/FIX-07 transport/masque/client.go|
|2798 2397ddbdc|protocol/masque/handshake_detour_verify_lx.go|M +19/−2|noteReceived,silentSince,wentSilent,proveAddress|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2799 0623eb7be|protocol/wireguard/endpoint.go|M +3/−0|updateBind|改 a2f879b96 ≈f9ed69f2c|ARCH-01/FIX-01 同路径|
|2799 0623eb7be|protocol/wireguard/endpoint_start_lx.go|M +6/−0||改 a2f879b96 ≈f9ed69f2c|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2799 0623eb7be|protocol/wireguard/tunnel_lx.go|M +28/−0|openLinkLx,updateFollowsOpenLx,defaultInterfaceLx|改 a2f879b96 ≈f9ed69f2c|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2801 a2f879b96|protocol/wireguard/endpoint.go|M +3/−0|updateBind|改 f9ed69f2c ≈f9ed69f2c|ARCH-01/FIX-01 同路径|
|2801 a2f879b96|protocol/wireguard/endpoint_start_lx.go|M +6/−0||改 f9ed69f2c ≈f9ed69f2c|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2801 a2f879b96|protocol/wireguard/tunnel_lx.go|M +28/−0|openLinkLx,updateFollowsOpenLx,defaultInterfaceLx|改 f9ed69f2c ≈f9ed69f2c|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2802 f9ed69f2c|protocol/wireguard/endpoint.go|M +3/−0|updateBind|改 3adc95969 ≈a2f879b96|ARCH-01/FIX-01 同路径|
|2802 f9ed69f2c|protocol/wireguard/endpoint_start_lx.go|M +6/−0||改 3adc95969 ≈a2f879b96|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2802 f9ed69f2c|protocol/wireguard/tunnel_lx.go|M +28/−0|openLinkLx,updateFollowsOpenLx,defaultInterfaceLx|改 3adc95969 ≈a2f879b96|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2803 10e971e68|protocol/masque/handshake_detour_lx.go|M +3/−9|DialContext,move|同 |ARCH-03/FIX-07 transport/masque/client.go|
|2813 e902664a1|transport/wireguard/awg_layer.go|M +6/−1|burst|同 1eedf331d ≈1eedf331d|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2813 e902664a1|transport/wireguard/awg_template.go|M +20/−10|build,parsePacketTemplate,parseTemplateTag|同 1eedf331d ≈1eedf331d|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2814 1eedf331d|transport/wireguard/awg_layer.go|M +6/−1|burst|同  ≈e902664a1|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2814 1eedf331d|transport/wireguard/awg_template.go|M +20/−10|build,parsePacketTemplate,parseTemplateTag|同  ≈e902664a1|ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2815 3adc95969|protocol/wireguard/endpoint.go|M +1/−1|updateBind|同 |ARCH-01/FIX-01 同路径|
|2815 3adc95969|protocol/wireguard/endpoint_start_lx.go|M +2/−2||同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2815 3adc95969|protocol/wireguard/tunnel_lx.go|M +19/−0|Close,RebindSameNetwork,updateFollowsOpenLx,rebindLx|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2815 3adc95969|transport/wireguard/link_lx.go|M +10/−1|Start,RebindSameNetwork,rebindWith,Rebind|同 |ARCH-01/FIX-01 transport/wireguard/endpoint.go|
|2818 4c49b0ad0|daemon/conntest_lx.go|M +2/−1||同 |MEM-07 daemon/started_service.go|
|2818 4c49b0ad0|daemon/started_service.pb.go|M +623/−238|GetQueryType,Reset,String,ProtoMessage,ProtoReflect…|同 |MEM-07 同路径|
|2818 4c49b0ad0|daemon/started_service_conntest_lx.go|M +10/−5|runAppDNS|改 0940c3b5c|MEM-07 daemon/started_service.go|
|2818 4c49b0ad0|daemon/started_service_grpc.pb.go|M +45/−0|GetMasqueStatus,MatchRoute,_StartedService_GetMasqueStatus_Handler,_StartedService_MatchRoute_Handler|同 |MEM-07 同路径|
|2818 4c49b0ad0|daemon/started_service_match_route_lx.go|A +381/−0|MatchRoute,matchRouteInvalid,matchRouteTrace,parseMatchRouteTarget,normalizeDomainLx…|同 |MEM-07 daemon/started_service.go|
|2818 4c49b0ad0|daemon/started_service_match_route_lx_stub.go|A +15/−0|MatchRoute|同 |MEM-07 daemon/started_service.go|
|2818 4c49b0ad0|experimental/libbox/command_client_match_route_lx.go|A +178/−0|NewMatchRouteRequest,SetTarget,SetNetwork,SetPort,SetAppDNS…|同 |MEM-07 experimental/libbox/command_server.go|
|2818 4c49b0ad0|route/match_route_lx.go|A +242/−0|MatchRouteLx,completeNeighborLx,recordMatchLx,matched,evaluate…|同 |JJB-ARCH-03 route/route.go|
|2818 4c49b0ad0|route/refusal_lx.go|M +9/−2|uint,From,RuleMatched,recordMatchLx,Add|同 |JJB-ARCH-03 route/route.go|
|2818 4c49b0ad0|route/rule/rule_match_route_lx.go|A +306/−0|MatchedRuleSetLx,matchedRuleSetLx,repeatsRuleLx,NotEvaluatedLx,unknownRuleLx…|同 |JJB-ARCH-03 route/route.go|
|2825 0940c3b5c|common/lxtrace/trace_lx.go|M +57/−3|Unawaited,Stopped,Finish,RouteRecorded,rootCause…|同 |未定位|
|2825 0940c3b5c|daemon/started_service_conntest_lx.go|M +5/−0|run,runAppDNS|同 |MEM-07 daemon/started_service.go|
|2830 4337e0693|scripts-lx/openwrt/lxd-openwrt-setup-ru.sh|M +25/−7||同 |未定位|
|2830 4337e0693|scripts-lx/openwrt/lxd-openwrt-setup.sh|M +25/−7||同 |未定位|
