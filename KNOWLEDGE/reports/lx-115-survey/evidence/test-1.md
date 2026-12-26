# TEST 文件事件 1

[提交目录](commits.md) · [主报告](../JiejieBox-LX-1.15全量修复与架构演进三方对照调查台账.md)

记录第一父差异。符号优先列变动函数或测试，其次列新增调用线索，至多五项。多父提交另查侧线合入点。仅保留任务文档主版本。

|序号/提交|LX 路径|动作/行数|符号/依赖|末态/后继/同补丁|JJB 对照|
|---|---|---|---|---|---|
|2 347c3a341|common/httpclient/apple_transport_darwin_test.go|M +2/−2|TestNewAppleSessionConfig|改 da47aa948 ≈9855469ef|回归入口|
|3 b7eb47b30|common/srs/compat_test.go|M +2/−2|TestPrefixCompat|改 658c85328 ≈071056b98|回归入口|
|5 658c85328|common/srs/compat_test.go|M +7/−9|oldReadIPSet,TestIPSetCompat|同 d83f565da ≈9018ba8aa|回归入口|
|5 658c85328|common/srs/mmap_test.go|A +80/−0|TestMmapMatchesSource|改 4ddc0dafe ≈9018ba8aa|回归入口|
|5 658c85328|route/rule/rule_set_update_validation_test.go|M +7/−2|〔略〕|改 d83f565da ≈9018ba8aa|回归入口|
|10 251319d79|common/process/socket_diag_linux_test.go|M +2/−2|TestLinuxSearcherFindProcessInfo|改 d83f565da ≈c896a3dfa|回归入口|
|13 3c5862c6b|test/endpoint_udp_nat_test.go|M +11/−6|TestOpenConnectEndpointUDPNATDataPlane,testEndpointUDPNATDataPlane,writeEndpointUDPPacket,endpointUDPPacketBuffer|改 3ddbc0450 ≈ea1d4fbac|回归入口|
|13 3c5862c6b|test/go.mod|M +51/−49|v0.61.0-sing → v0.9.0-beta. → v0.0.0-20260 → v0.7.0-beta. → v0.61.0-sing → v0.9.5-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.8.12-0.20 → v0.9.4-0.202 → v1.11.1 → v1.12.0 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../sing-t → ../../tailsc|改 298e7af3e ≈d319942c0|回归入口|
|13 3c5862c6b|test/go.sum|M +90/−96||改 298e7af3e ≈d319942c0|回归入口|
|13 3c5862c6b|test/openconnect_test.go|M +7/−0|TestOpenConnectDockerInterop,openConnectInstanceOptions|改 d83f565da ≈ea1d4fbac|回归入口|
|13 3c5862c6b|test/wireguard_test.go|A +161/−0|TestWireGuardEndpointDataPlane|改 d83f565da ≈ea1d4fbac|回归入口|
|14 298e7af3e|test/go.mod|M +4/−6|v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → ../../tailsc|改 3d5eb9498 ≈bddbd4c94|回归入口|
|14 298e7af3e|test/go.sum|M +6/−4||改 c14e9c15f ≈bddbd4c94|回归入口|
|14 298e7af3e|test/tailcat_test.go|A +288/−0|TestTailcat|改 d83f565da ≈0dc59c075|回归入口|
|15 3d5eb9498|test/go.mod|M +1/−1|v0.9.4-0.202 → v0.9.4-0.202|改 c14e9c15f ≈ab24eae21|回归入口|
|20 c14e9c15f|test/clash_test.go|M +4/−3|testLargeDataWithPacketConnSize|改 d83f565da ≈736f6d227|回归入口|
|20 c14e9c15f|test/go.mod|M +3/−3|v0.9.5-0.202 → v0.9.6-0.202 → v0.9.4-0.202 → v0.9.6-0.202 → indirect → indirect|改 0b63da9a5 ≈d2467461b|回归入口|
|20 c14e9c15f|test/go.sum|M +4/−4||改 0b63da9a5 ≈d2467461b|回归入口|
|20 c14e9c15f|test/http_forward_test.go|A +526/−0|TestHTTPForwardKeepAlive,TestHTTPForwardChunked,TestHTTPForwardEarlyHints,TestHTTPForwardWebSocket,TestHTTPForwardConnect…|改 d83f565da ≈736f6d227|回归入口|
|20 c14e9c15f|test/http_h2_test.go|A +630/−0|TestHTTPInboundHTTP2,TestHTTPOutboundHTTP2,TestHTTPSelfTLS,TestHTTPForwardEarlyResponse,TestHTTPInboundHTTP2Cleartext…|改 d83f565da ≈f30cfe8db|回归入口|
|20 c14e9c15f|test/http_h3_test.go|A +373/−0|TestHTTPInboundHTTP3,TestHTTPInboundConnectUDPHTTP3,TestHTTPOutboundHTTP3,TestHTTPOutboundHTTP3Fallback,TestHTTPOutboundHTTP3NoFallback…|改 d83f565da ≈736f6d227|回归入口|
|20 c14e9c15f|test/http_json_test.go|A +56/−0|TestHTTPJSONConfig|同 d83f565da ≈736f6d227|回归入口|
|20 c14e9c15f|test/http_udp_test.go|A +371/−0|TestHTTPInboundConnectUDP,TestHTTPInboundConnectUDPHTTP2,TestHTTPOutboundUDP,TestHTTPOutboundUDPHTTP2,TestHTTPOutboundUDPIPv6Path…|改 080ffba79 ≈736f6d227|回归入口|
|20 c14e9c15f|test/wrapper_test.go|M +2/−2|TestOptionsWrapper|同 d83f565da ≈736f6d227|回归入口|
|22 3ddbc0450|test/endpoint_udp_nat_test.go|M +24/−80|TestOpenVPNEndpointUDPNATDataPlane,TestOpenConnectEndpointUDPNATDataPlane,TestEndpointDeviceUDPNATDataPlane|改 d83f565da ≈93ac25d89|回归入口|
|22 3ddbc0450|test/masque_test.go|A +287/−0|TestMASQUESelfToSelf,TestMASQUEVersionFallback,TestMASQUEAdvertiseRoutes,TestMASQUENoRoute,TestMASQUEPacketTooBig…|改 d83f565da ≈93ac25d89|回归入口|
|23 da47aa948|common/httpclient/apple_transport_darwin_test.go|M +77/−21|TestAppleTransportVerifyPublicKeySHA256,TestAppleTransportVerifyPinnedCertificate,TestAppleTransportPinnedCertificate|改 d83f565da ≈74dfc6182|回归入口|
|23 da47aa948|common/tls/pinned_certificate_test.go|A +175/−0|TestClientCertificateSHA256,TestServerClientCertificateSHA256|同 d83f565da ≈d1979042c|回归入口|
|23 da47aa948|common/tls/windows_client_test.go|M +38/−0|TestWindowsClientHandshakeHonorsCertificatePinSuccess,TestWindowsClientHandshakeHonorsCertificatePinFailure|改 d83f565da ≈d1979042c|回归入口|
|24 080ffba79|test/http_udp_test.go|M +0/−35|TestHTTPInboundConnectUDPHTTP2|改 d83f565da ≈fdbdb5cad|回归入口|
|27 4ddc0dafe|common/srs/mmap_test.go|M +7/−2|TestMmapMatchesSource|改 d83f565da ≈83780b4a1|回归入口|
|27 4ddc0dafe|route/rule/rule_set_semantics_test.go|M +10/−2|addOtherItem,addDestinationRegexItem,addDestinationPortRangeItem,parsePrefixables|改 d83f565da ≈83780b4a1|回归入口|
|31 0b63da9a5|test/go.mod|M +9/−9|v1.8.14 → v0.9.6-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.9.6-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.9.6-0.202 → v1.102.1-sin → v0.9.6-0.202 → v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 027baf260 ≈e3a18e5c7|回归入口|
|31 0b63da9a5|test/go.sum|M +14/−14||改 027baf260 ≈e3a18e5c7|回归入口|
|39 027baf260|test/go.mod|M +47/−49|v0.61.0-sing → v0.9.6-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.2.8 → v0.2.1 → v0.9.6-0.202 → v1.102.1-sin → v0.61.0-sing → v0.9.7-0.202 → v0.1.1-0.202 → v0.7.2-0.202 → v0.2.9-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../sing-t|改 d83f565da ≈89fc8ed2f|回归入口|
|39 027baf260|test/go.sum|M +94/−92||改 d83f565da ≈89fc8ed2f|回归入口|
|46 d83f565da|box_lx_mtu_test.go|M +15/−15|mtuTestContext,TestMTUAlignIssue37,TestMTUAlignGraph,TestMTUAlignWireGuardOverMASQUE|改 19b3bd497|回归入口|
|46 d83f565da|common/httpclient/apple_transport_darwin_test.go|M +79/−23|TestAppleTransportVerifyPublicKeySHA256,TestAppleTransportVerifyPinnedCertificate,TestAppleTransportPinnedCertificate|改 aac7dabaa|回归入口|
|46 d83f565da|common/lxmtu/lxmtu_test.go|M +38/−37|TestTable,TestApply,hy2,masque,TestResolverQUICOverTunnel…|改 19b3bd497|回归入口|
|46 d83f565da|common/lxtrace/trace_lx_test.go|M +1/−1|TestRoutedFullAttrsAndSelectorUnfold|改 37e4e7e4e|回归入口|
|46 d83f565da|common/process/socket_diag_linux_test.go|M +2/−2|TestLinuxSearcherFindProcessInfo|改 d9e14409f ≈c896a3dfa|回归入口|
|46 d83f565da|common/srs/compat_test.go|M +9/−11|oldReadIPSet,TestPrefixCompat,TestIPSetCompat|同 39545f00a|回归入口|
|46 d83f565da|common/srs/mmap_test.go|A +85/−0|TestMmapMatchesSource|改 290f73792|回归入口|
|46 d83f565da|common/tls/pinned_certificate_test.go|A +175/−0|TestClientCertificateSHA256,TestServerClientCertificateSHA256|同 b8026930e ≈d1979042c|回归入口|
|46 d83f565da|common/tls/windows_client_test.go|M +38/−0|TestWindowsClientHandshakeHonorsCertificatePinSuccess,TestWindowsClientHandshakeHonorsCertificatePinFailure|改 b8026930e ≈d1979042c|回归入口|
|46 d83f565da|daemon/conntest_findings_lx_test.go|M +3/−1|TestRuleAddressConditions_LX|同 |回归入口|
|46 d83f565da|experimental/cachefile/release_lx_test.go|M +15/−2|TestReleaseFlushesPendingFakeIPMetadata,TestReleaseFlushesPendingWrites|改 eee84c384|回归入口|
|46 d83f565da|lx-test/startclose/wireguard_fast_close_lx_test.go|M +2/−2|TestWGFastClose_LX|同 |回归入口|
|46 d83f565da|lx-test/startclose/wireguard_start_close_race_lx_test.go|M +2/−2|TestWGStartCloseRace_LX|同 |回归入口|
|46 d83f565da|option/lx_test.go|M +1/−19|TestMASQUEIdleTimeoutZeroIsAValue|改 d85cc9bec|回归入口|
|46 d83f565da|protocol/chain/chain_test.go|M +9/−8|newStand,TestChainMTU,masqueOptions|改 886468d63|回归入口|
|46 d83f565da|protocol/masque/auto_h2_recover_lx_test.go|D +0/−123|TestAutoRememberedH2FailureTriesH3,TestAutoRememberedH2FailureForgetsOnTotalFailure,TestAutoRememberedH2FailureWaitsForSlowH3,TestAutoRememberedH2KeptOnCallerCancellation,TestFixedH2NeverTriesH3|离 2986ea388 ≈8bd6f31c8|回归入口|
|46 d83f565da|protocol/masque/auto_memory_lx_test.go|D +0/−133|TestAutoFirstH2WinIsRememberedBriefly,TestAutoH2WindowClimbsLadderAndResets,TestAutoH2WindowOffWhenUnwired,TestAutoH2LadderIsSane|离 2986ea388 ≈8bd6f31c8|回归入口|
|46 d83f565da|protocol/masque/auto_vhttp_lx_test.go|D +0/−567|TestEffectiveNetworkStartsWithH3,TestEffectiveNetworkHonoursConfiguredWhenNotAuto,TestRememberNetworkSticks,TestRememberNetworkIsRaceFree,TestAutoTimeoutConstantIsSane…|离 2986ea388 ≈8bd6f31c8|回归入口|
|46 d83f565da|protocol/masque/close_wedge_lx_test.go|D +0/−267|TestH3DialReturnsWhenDetourConnLacksReadDeadline,TestCloseDoesNotWaitForDialInFlight,TestSessionBuiltAfterCloseIsTornDown|离 2986ea388 ≈8bd6f31c8|回归入口|
|46 d83f565da|protocol/masque/conntest_lx_test.go|D +0/−125|TestConnTestAuth_status,TestConnTestQUIC,TestConnTestTunnelReused,TestConnTestNoTraceLx|离 2986ea388 ≈8bd6f31c8|回归入口|
|46 d83f565da|protocol/masque/h2_tls_client_lx_test.go|D +0/−169|TestH2TLSClientKeepsPinning,TestH2TLSClientPinningRejectsOtherKey,TestH2TLSClientSkipCertVerify,TestH2TLSClientEmptyServerName|离 2986ea388|回归入口|
|46 d83f565da|protocol/masque/idle_default_lx_test.go|D +0/−78|TestIdleWindowPriority,TestNewOutboundIdleTimeoutFromContext|离 2986ea388 ≈8bd6f31c8|回归入口|
|46 d83f565da|protocol/masque/legacy_options_lx_test.go|D +0/−134|TestResolveLegacySNI,TestResolveLegacyBools,TestResolveLegacyFallbackDelay,TestResolveLegacyAllocatesTLS,TestResolveLegacyNoReportWithoutLegacy|离 839d2b5da|回归入口|
|46 d83f565da|protocol/masque/lifecycle_test.go|D +0/−85|TestTeardownGenerationGuard,TestTeardownIdempotent,TestClosePreventsNewSession|离 2986ea388 ≈8bd6f31c8|回归入口|
|46 d83f565da|protocol/masque/outbound_test.go|D +0/−88|TestParsePrefixes,TestParseECKeys|离 2986ea388|回归入口|
|46 d83f565da|protocol/masque/outer_packet_size_lx_test.go|D +0/−61|TestOuterInitialPacketSize,TestNewOutboundInitialPacketSizeFromMTU|离 2986ea388 ≈8bd6f31c8|回归入口|
|46 d83f565da|protocol/masque/oversize_datagram_lx_test.go|D +0/−111|TestH3DialSurvivesOversizeDatagramThroughDetour|离 2986ea388 ≈8bd6f31c8|回归入口|
|46 d83f565da|protocol/masque/pump_fatal_lx_test.go|D +0/−77|TestPumpFatalLogsOnLiveCtxOnly,TestPumpFromTunnelWarnsOnceAndTearsDown|离 2986ea388 ≈8bd6f31c8|回归入口|
|46 d83f565da|protocol/masque/standard_uri_lx_test.go|D +0/−81|TestLxMASQUEStandardWithoutURIIsOneError,TestLxMASQUEStandardH2StillRejectedWhenURIIsSet,TestLxMASQUECloudflareNeedsNoURI|离 2986ea388 ≈8bd6f31c8|回归入口|
|46 d83f565da|protocol/tailscale/control_https_lx_test.go|M +1/−1||离 b7cc4b827|回归入口|
|46 d83f565da|protocol/tailscale/send_headroom_lx_test.go|M +1/−1||离 b7cc4b827|回归入口|
|46 d83f565da|protocol/tailscale/status_lx_test.go|M +1/−1||改 ea56f6e19|回归入口|
|46 d83f565da|protocol/tailscale/taildrop_lx_test.go|M +1/−1||改 ea56f6e19|回归入口|
|46 d83f565da|protocol/tailscale/toggle_lx_test.go|M +1/−1||改 7e5f31ec5|回归入口|
|46 d83f565da|protocol/wireguard/endpoint_lazy_lx_test.go|M +8/−4|ListenPacket,Start,SetDevice,Inet4Address,Inet6Address…|改 d467a89ef|回归入口|
|46 d83f565da|protocol/wireguard/endpoint_quiesce_lx_test.go|M +2/−2|TestQuiesceForShutdown_setsClosingGate|改 b7cc4b827|回归入口|
|46 d83f565da|route/rule/rule_item_package_name_regex_test.go|M +1/−1|TestPackageNameRegexItem|同 |回归入口|
|46 d83f565da|route/rule/rule_set_semantics_test.go|M +10/−2|addOtherItem,addDestinationRegexItem,addDestinationPortRangeItem,parsePrefixables|改 ed6c1689e ≈83780b4a1|回归入口|
|46 d83f565da|route/rule/rule_set_update_validation_test.go|M +7/−2|〔略〕|改 290f73792 ≈9018ba8aa|回归入口|
|46 d83f565da|service/oomkiller/runtime_limit_lx_test.go|M +2/−1|newRuntimeLimitTestTimer|改 eee84c384|回归入口|
|46 d83f565da|service/oomkiller/start_log_lx_test.go|M +3/−1|TestStartLogDetails,TestStartTimerLogsPolicy|同 |回归入口|
|46 d83f565da|test/clash_test.go|M +4/−3|testLargeDataWithPacketConnSize|改 7880f4cc8 ≈736f6d227|回归入口|
|46 d83f565da|test/endpoint_udp_nat_test.go|M +35/−86|TestOpenVPNEndpointUDPNATDataPlane,TestOpenConnectEndpointUDPNATDataPlane,TestEndpointDeviceUDPNATDataPlane|改 c1cc12b3f|回归入口|
|46 d83f565da|test/go.mod|M +54/−56|v1.8.14 → v0.61.0-sing → v0.9.0-beta. → v0.0.0-20260 → v0.7.0-beta. → v0.2.8 → v0.2.1 → v0.8.12-0.20 → v0.61.0-sing → v0.9.7-0.202 → v0.1.1-0.202 → v0.7.2-0.202 → v0.2.9-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → v1.102.1-sin → v1.11.1 → v1.12.0 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 c1cc12b3f|回归入口|
|46 d83f565da|test/go.sum|M +104/−106||改 c1cc12b3f|回归入口|
|46 d83f565da|test/http_forward_test.go|A +526/−0|TestHTTPForwardKeepAlive,TestHTTPForwardChunked,TestHTTPForwardEarlyHints,TestHTTPForwardWebSocket,TestHTTPForwardConnect…|改 7880f4cc8 ≈736f6d227|回归入口|
|46 d83f565da|test/http_h2_test.go|A +630/−0|TestHTTPInboundHTTP2,TestHTTPOutboundHTTP2,TestHTTPSelfTLS,TestHTTPForwardEarlyResponse,TestHTTPInboundHTTP2Cleartext…|改 7880f4cc8 ≈f30cfe8db|回归入口|
|46 d83f565da|test/http_h3_test.go|A +373/−0|TestHTTPInboundHTTP3,TestHTTPInboundConnectUDPHTTP3,TestHTTPOutboundHTTP3,TestHTTPOutboundHTTP3Fallback,TestHTTPOutboundHTTP3NoFallback…|改 7880f4cc8 ≈736f6d227|回归入口|
|46 d83f565da|test/http_json_test.go|A +56/−0|TestHTTPJSONConfig|同 7880f4cc8 ≈736f6d227|回归入口|
|46 d83f565da|test/http_udp_test.go|A +336/−0|TestHTTPInboundConnectUDP,TestHTTPOutboundUDP,TestHTTPOutboundUDPHTTP2,TestHTTPOutboundUDPIPv6Path,TestHTTPOutboundUDPDialContext…|改 7880f4cc8|回归入口|
|46 d83f565da|test/masque_lx_test.go|D +0/−64|TestMASQUEOptionDecode|离 67b767dc4 ≈8bd6f31c8|回归入口|
|46 d83f565da|test/masque_test.go|A +287/−0|TestMASQUESelfToSelf,TestMASQUEVersionFallback,TestMASQUEAdvertiseRoutes,TestMASQUENoRoute,TestMASQUEPacketTooBig…|改 1b5ff60a4 ≈93ac25d89|回归入口|
|46 d83f565da|test/openconnect_test.go|M +7/−0|TestOpenConnectDockerInterop,openConnectInstanceOptions|改 c1cc12b3f ≈ea1d4fbac|回归入口|
|46 d83f565da|test/tailcat_test.go|A +288/−0|TestTailcat|改 1ec54398d ≈0dc59c075|回归入口|
|46 d83f565da|test/wireguard_detour_lx_test.go|M +5/−5|testAWGOverAWGDetour|同 |回归入口|
|46 d83f565da|test/wireguard_detour_order_lx_test.go|M +5/−5|TestWGDetourStartOrder_LX|同 |回归入口|
|46 d83f565da|test/wireguard_test.go|A +161/−0|TestWireGuardEndpointDataPlane|改 c1cc12b3f ≈ea1d4fbac|回归入口|
|46 d83f565da|test/wrapper_test.go|M +2/−2|TestOptionsWrapper|同 7880f4cc8 ≈736f6d227|回归入口|
|46 d83f565da|transport/masque/client_h2_test.go|D +0/−83|TestH2ReassemblyAcrossDataFrames,TestH2NonZeroCapsuleSkipped|离 2986ea388 ≈8bd6f31c8|回归入口|
|46 d83f565da|transport/masque/connectip/capsule_test.go|D +0/−120|TestRouteAdvertisementRoundTrip,TestAddressAssignRoundTrip,TestIPv4Checksum,TestIPv4ChecksumWithOptions|离 2986ea388 ≈8bd6f31c8|回归入口|
|46 d83f565da|transport/masque/connectip/icmp_mtu_lx_test.go|D +0/−159|TestICMPAdvertisedMTU,TestWritePacketTooBigAdvertisesBudget|离 ff50cf20d|回归入口|
|46 d83f565da|transport/masque/hang_lx_test.go|D +0/−155|TestH2CloseDoesNotWaitForStuckWriter,TestH2CloseSendsResetWhenIdle,TestReadResponseHonoursContext,TestReadResponseReleasesStreamOnSuccess|离 2986ea388 ≈8bd6f31c8|回归入口|
|46 d83f565da|transport/masque/idle_timeout_lx_test.go|D +0/−67|TestIdleTimeoutSurvivesWrapping,TestIdleTimeoutMessageKeepsCause,TestNonIdleErrorIsNotClaimedAsTimeout|改 2986ea388|回归入口|
|46 d83f565da|transport/masque/profile_test.go|D +0/−108|TestParseProfile,TestPrepareTLSConfigPinning,TestVerifyPinnedCert|离 2986ea388 ≈8bd6f31c8|回归入口|
|46 d83f565da|transport/wireguard/connect_deadline_lx_test.go|M +5/−55|TestDialTCPWithBind_deadlineCutsBlackholeConnect|离 a5ab1a9b4|回归入口|
|46 d83f565da|transport/wireguard/device_awg3_test.go|M +2/−2|TestAwgKeepaliveSpec|改 51295b8d1|回归入口|
|46 d83f565da|transport/wireguard/endpoint_lazy_lx_test.go|M +13/−10|newLazyTransportEndpoint,ListenPacket,Start,SetDevice,Inet4Address…|离 c2b9ebd5d|回归入口|
|46 d83f565da|transport/wireguard/endpoint_pause_dispatch_lx_test.go|M +21/−91|TestPauseEventsLatestWins,TestPauseEventInvalidatedByShutdownStamp,TestCloseAndTeardownBumpPauseStamp,TestPauseEventAfterShutdownIsNoop|离 a9ed5b201|回归入口|
|46 d83f565da|transport/wireguard/endpoint_quiesce_lx_test.go|M +14/−12|newQuiesceTestEndpoint,TestQuiesceForShutdownClosesSocket,TestQuiesceForShutdownNilDevice|离 eff271839|回归入口|
|46 d83f565da|transport/wireguard/endpoint_teardown_lx_test.go|M +6/−7|newTeardownTestEndpoint|离 a9ed5b201|回归入口|
|46 d83f565da|transport/wireguard/peer_status_live_lx_test.go|M +3/−2|startPeerStatusEndpoint|离 9f0a5d63d|回归入口|
|46 d83f565da|transport/wireguard/peer_status_lx_test.go|M +12/−1|TestParsePeerStatuses,TestMarkSession,mustNoiseKey|离 b7cc4b827|回归入口|
|50 64e75006f|option/masque_lx_test.go|A +75/−0|TestMASQUEClientLXOptions,TestMASQUEClientLXOptionsMarshalOmitsEmpty,TestMASQUEClientLXOptionsUnknownKey|离 2986ea388|回归入口|
|50 64e75006f|protocol/masque/warp_lx_test.go|A +83/−0|TestApplyLXProfile,TestApplyLXProfileUnknown|离 20723b7c8|回归入口|
|50 64e75006f|transport/http/tunnel_lx_test.go|A +257/−0|TestOpenTunnelHTTP3ConnectBudget,TestOpenTunnelHTTP3ParentCancelled,TestOpenTunnelHTTP3ParentDeadlineFirst,TestOpenTunnelHTTP3PassThrough,TestOpenTunnelSilentHTTP3FallsBack…|离 20723b7c8|回归入口|
|50 64e75006f|transport/masque/client_lx_test.go|A +389/−0|TestClientTunnelProtocol,TestRequestOrApplyAddressStatic,TestRequestOrApplyAddressRequest,TestIgnoreAddressAssign,TestRawCapsulesRead…|改 a14fccf20|回归入口|
|51 d467a89ef|protocol/wireguard/endpoint_lazy_lx_test.go|M +4/−4|newLazyTestEndpoint|改 c2b9ebd5d|回归入口|
|60 20723b7c8|protocol/masque/warp_lx_test.go|M +11/−0|TestApplyLXProfileCloudflareRejectsHTTP1|离 a14fccf20|回归入口|
|60 20723b7c8|transport/http/tunnel_lx_test.go|M +24/−0|TestOpenTunnelNoHTTP1|离 e58fda600|回归入口|
|64 d85cc9bec|common/lxdatagram/kernel_test.go|A +85/−0|TestKernelSocketUnderDialerCounters,TestKernelPacketSocketUnderSelector|同 cd8a9eec8 ≈cd8a9eec8|回归入口|
|64 d85cc9bec|option/lx_test.go|M +10/−10|TestLXQUICSniffDecoy,TestLXAWGMasquerade|改 cb7540bf7|回归入口|
|64 d85cc9bec|transport/wireguard/handshake_burst_lx_test.go|M +2/−2|TestHandshakeBurstFilterTable|改 cb7540bf7|回归入口|
|67 cb7540bf7|adapter/carrier_lx_test.go|A +72/−0|TestCarrierRecord|改 cd8a9eec8 ≈cd8a9eec8|回归入口|
|67 cb7540bf7|box_lx_test.go|M +29/−0|TestApplyLXOptions_sniffDecoyDetourTypes|改 cd8a9eec8 ≈cd8a9eec8|回归入口|
|67 cb7540bf7|common/lxdatagram/decoy_test.go|M +264/−51|TestPolicyApplies,TestNewSniffDecoyByOutboundType,TestRetryMemory,TestDialerSendsSniffDecoyFirstOnUDPOnly,TestRetryNoRedoOnTimeout…|改 cd8a9eec8 ≈cd8a9eec8|回归入口|
|67 cb7540bf7|common/lxdatagram/session_test.go|M +1/−1|ListenPacket|同 cd8a9eec8 ≈cd8a9eec8|回归入口|
|67 cb7540bf7|common/lxdatagram/truncate_test.go|M +1/−1|ListenPacket|改 cd8a9eec8 ≈cd8a9eec8|回归入口|
|67 cb7540bf7|option/lx_test.go|M +62/−69|TestLXAWGMasquerade|改 cd8a9eec8|回归入口|
|67 cb7540bf7|transport/v2rayxhttp/http3_test.go|M +2/−2|TestHTTP3KeepAlivePeriod|改 cd8a9eec8 ≈cd8a9eec8|回归入口|
|67 cb7540bf7|transport/v2rayxhttp/std_config_quic_test.go|M +1/−1|TestSTDConfigForQUICDisableSNI|改 cd8a9eec8 ≈cd8a9eec8|回归入口|
|67 cb7540bf7|transport/wireguard/handshake_burst_lx_test.go|M +61/−37|TestClientBindPathIsKernel,TestClientBindPath|改 cd8a9eec8|回归入口|
|69 cd8a9eec8|adapter/carrier_lx_test.go|A +72/−0|TestCarrierRecord|改 c2c0b5aff ≈cb7540bf7|回归入口|
|69 cd8a9eec8|box_lx_test.go|M +29/−0|TestApplyLXOptions_sniffDecoyDetourTypes|改 c2c0b5aff ≈cb7540bf7|回归入口|
|69 cd8a9eec8|common/lxdatagram/decoy_test.go|M +264/−51|TestPolicyApplies,TestNewSniffDecoyByOutboundType,TestRetryMemory,TestDialerSendsSniffDecoyFirstOnUDPOnly,TestRetryNoRedoOnTimeout…|改 c2c0b5aff ≈cb7540bf7|回归入口|
|69 cd8a9eec8|common/lxdatagram/kernel_test.go|A +85/−0|TestKernelSocketUnderDialerCounters,TestKernelPacketSocketUnderSelector|同  ≈d85cc9bec|回归入口|
|69 cd8a9eec8|common/lxdatagram/session_test.go|M +1/−1|ListenPacket|同  ≈cb7540bf7|回归入口|
|69 cd8a9eec8|common/lxdatagram/truncate_test.go|M +1/−1|ListenPacket|改 c2c0b5aff ≈cb7540bf7|回归入口|
|69 cd8a9eec8|option/lx_test.go|M +62/−69|TestLXAWGMasquerade|改 a7d2564ed|回归入口|
|69 cd8a9eec8|transport/v2rayxhttp/http3_test.go|M +2/−2|TestHTTP3KeepAlivePeriod|改 c2c0b5aff ≈cb7540bf7|回归入口|
|69 cd8a9eec8|transport/v2rayxhttp/std_config_quic_test.go|M +1/−1|TestSTDConfigForQUICDisableSNI|改 c2c0b5aff ≈cb7540bf7|回归入口|
|69 cd8a9eec8|transport/wireguard/handshake_burst_lx_test.go|M +61/−37|TestClientBindPathIsKernel,TestClientBindPath|改 c2c0b5aff|回归入口|
|70 ba66efcc8|common/interrupt/group_lx_test.go|M +0/−4||同 bd49f6dfa ≈bd49f6dfa|回归入口|
|70 ba66efcc8|protocol/group/interrupt_nested_deadlock_lx_test.go|M +1/−1||同 bd49f6dfa ≈bd49f6dfa|回归入口|
|111 aac7dabaa|common/httpclient/apple_transport_darwin_test.go|M +2/−2|TestNewAppleSessionConfig|改 b8026930e ≈9855469ef|回归入口|
|112 39545f00a|common/srs/compat_test.go|M +2/−2|TestPrefixCompat|改 290f73792 ≈071056b98|回归入口|
|114 290f73792|common/srs/compat_test.go|M +7/−9|oldReadIPSet,TestIPSetCompat|同 f3bf0b59c ≈9018ba8aa|回归入口|
|114 290f73792|common/srs/mmap_test.go|A +80/−0|TestMmapMatchesSource|改 ed6c1689e ≈9018ba8aa|回归入口|
|114 290f73792|route/rule/rule_set_update_validation_test.go|M +7/−2|〔略〕|改 b678b4e73 ≈9018ba8aa|回归入口|
|119 d9e14409f|common/process/socket_diag_linux_test.go|M +2/−2|TestLinuxSearcherFindProcessInfo|改 e8517132b ≈c896a3dfa|回归入口|
|122 c1cc12b3f|test/endpoint_udp_nat_test.go|M +11/−6|TestOpenConnectEndpointUDPNATDataPlane,testEndpointUDPNATDataPlane,writeEndpointUDPPacket,endpointUDPPacketBuffer|改 1b5ff60a4 ≈ea1d4fbac|回归入口|
|122 c1cc12b3f|test/go.mod|M +51/−49|v0.61.0-sing → v0.9.0-beta. → v0.0.0-20260 → v0.7.0-beta. → v0.61.0-sing → v0.9.5-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.8.12-0.20 → v0.9.4-0.202 → v1.11.1 → v1.12.0 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../sing-t → ../../tailsc|改 1ec54398d ≈d319942c0|回归入口|
|122 c1cc12b3f|test/go.sum|M +90/−96||改 1ec54398d ≈d319942c0|回归入口|
|122 c1cc12b3f|test/openconnect_test.go|M +7/−0|TestOpenConnectDockerInterop,openConnectInstanceOptions|改 bb3e3b132 ≈ea1d4fbac|回归入口|
|122 c1cc12b3f|test/wireguard_test.go|A +161/−0|TestWireGuardEndpointDataPlane|改 bb3e3b132 ≈ea1d4fbac|回归入口|
|123 1ec54398d|test/go.mod|M +4/−6|v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → ../../tailsc|改 1634ed68b ≈bddbd4c94|回归入口|
|123 1ec54398d|test/go.sum|M +6/−4||改 7880f4cc8 ≈bddbd4c94|回归入口|
|123 1ec54398d|test/tailcat_test.go|A +288/−0|TestTailcat|改 bcb605417 ≈0dc59c075|回归入口|
|124 1634ed68b|test/go.mod|M +1/−1|v0.9.4-0.202 → v0.9.4-0.202|改 7880f4cc8 ≈ab24eae21|回归入口|
|129 7880f4cc8|test/clash_test.go|M +4/−3|testLargeDataWithPacketConnSize|改 f30cfe8db ≈736f6d227|回归入口|
|129 7880f4cc8|test/go.mod|M +3/−3|v0.9.5-0.202 → v0.9.6-0.202 → v0.9.4-0.202 → v0.9.6-0.202 → indirect → indirect|改 471910941 ≈d2467461b|回归入口|
|129 7880f4cc8|test/go.sum|M +4/−4||改 471910941 ≈d2467461b|回归入口|
|129 7880f4cc8|test/http_forward_test.go|A +526/−0|TestHTTPForwardKeepAlive,TestHTTPForwardChunked,TestHTTPForwardEarlyHints,TestHTTPForwardWebSocket,TestHTTPForwardConnect…|改 f30cfe8db ≈736f6d227|回归入口|
|129 7880f4cc8|test/http_h2_test.go|A +630/−0|TestHTTPInboundHTTP2,TestHTTPOutboundHTTP2,TestHTTPSelfTLS,TestHTTPForwardEarlyResponse,TestHTTPInboundHTTP2Cleartext…|改 f30cfe8db ≈f30cfe8db|回归入口|
|129 7880f4cc8|test/http_h3_test.go|A +373/−0|TestHTTPInboundHTTP3,TestHTTPInboundConnectUDPHTTP3,TestHTTPOutboundHTTP3,TestHTTPOutboundHTTP3Fallback,TestHTTPOutboundHTTP3NoFallback…|改 f30cfe8db ≈736f6d227|回归入口|
|129 7880f4cc8|test/http_json_test.go|A +56/−0|TestHTTPJSONConfig|同 f30cfe8db ≈736f6d227|回归入口|
|129 7880f4cc8|test/http_udp_test.go|A +371/−0|TestHTTPInboundConnectUDP,TestHTTPInboundConnectUDPHTTP2,TestHTTPOutboundUDP,TestHTTPOutboundUDPHTTP2,TestHTTPOutboundUDPIPv6Path…|改 92934796c ≈736f6d227|回归入口|
|129 7880f4cc8|test/wrapper_test.go|M +2/−2|TestOptionsWrapper|同 f30cfe8db ≈736f6d227|回归入口|
|131 1b5ff60a4|test/endpoint_udp_nat_test.go|M +24/−80|TestOpenVPNEndpointUDPNATDataPlane,TestOpenConnectEndpointUDPNATDataPlane,TestEndpointDeviceUDPNATDataPlane|改 bb3e3b132 ≈93ac25d89|回归入口|
|131 1b5ff60a4|test/masque_test.go|A +287/−0|TestMASQUESelfToSelf,TestMASQUEVersionFallback,TestMASQUEAdvertiseRoutes,TestMASQUENoRoute,TestMASQUEPacketTooBig…|改 3dde0fd05 ≈93ac25d89|回归入口|
|132 b8026930e|common/httpclient/apple_transport_darwin_test.go|M +77/−21|TestAppleTransportVerifyPublicKeySHA256,TestAppleTransportVerifyPinnedCertificate,TestAppleTransportPinnedCertificate|改 df93115b0 ≈74dfc6182|回归入口|
|132 b8026930e|common/tls/pinned_certificate_test.go|A +175/−0|TestClientCertificateSHA256,TestServerClientCertificateSHA256|同 72815f8ab ≈d1979042c|回归入口|
|132 b8026930e|common/tls/windows_client_test.go|M +38/−0|TestWindowsClientHandshakeHonorsCertificatePinSuccess,TestWindowsClientHandshakeHonorsCertificatePinFailure|改 af9e2af9d ≈d1979042c|回归入口|
|133 92934796c|test/http_udp_test.go|M +0/−35|TestHTTPInboundConnectUDPHTTP2|改 f30cfe8db ≈fdbdb5cad|回归入口|
|136 ed6c1689e|common/srs/mmap_test.go|M +7/−2|TestMmapMatchesSource|改 b678b4e73 ≈83780b4a1|回归入口|
|136 ed6c1689e|route/rule/rule_set_semantics_test.go|M +10/−2|addOtherItem,addDestinationRegexItem,addDestinationPortRangeItem,parsePrefixables|改 d93be091a ≈83780b4a1|回归入口|
|140 471910941|test/go.mod|M +9/−9|v1.8.14 → v0.9.6-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.9.6-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.9.6-0.202 → v1.102.1-sin → v0.9.6-0.202 → v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 f10d31b17 ≈e3a18e5c7|回归入口|
|140 471910941|test/go.sum|M +14/−14||改 f10d31b17 ≈e3a18e5c7|回归入口|
|148 f10d31b17|test/go.mod|M +47/−49|v0.61.0-sing → v0.9.6-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.2.8 → v0.2.1 → v0.9.6-0.202 → v1.102.1-sin → v0.61.0-sing → v0.9.7-0.202 → v0.1.1-0.202 → v0.7.2-0.202 → v0.2.9-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../sing-t|改 3e34bc176 ≈89fc8ed2f|回归入口|
|148 f10d31b17|test/go.sum|M +94/−92||改 3e34bc176 ≈89fc8ed2f|回归入口|
|158 a7d2564ed|option/lx_test.go|M +25/−0|TestLXWGRejectsOnDemand|改 846d1cb71|回归入口|
|158 a7d2564ed|protocol/group/urltest_pool_health_lx_test.go|M +14/−17|TestPerformUpdateCheck_firstSelectionInvalidates,TestPerformUpdateCheck_firstSelectionNotifies|改 852e4eff7|回归入口|
|158 a7d2564ed|route/idle_tick_endpoints_lx_test.go|M +10/−55|TestComputeReachable_seedsDNSDetours,TestOutboundReachable_readsCache,TestOutboundReachable_readsPublishedSet|改 cb9611662|回归入口|
|158 a7d2564ed|route/reachability_cache_lx_test.go|D +0/−90|TestReachCache_recomputesOnlyWhenDirty,TestReachCache_resultIsCorrect,TestReachCache_invalidateIsLockFree|离 815688763|回归入口|
|158 a7d2564ed|route/reachability_lx_test.go|D +0/−238|TestReachableFinalSeedOnly,TestReachableDetourChain,TestReachableSelectorOnlyNow,TestReachableURLTestWholePool,TestReachableSelectorToSubSelector…|离 |回归入口|
|158 a7d2564ed|route/reachability_refs_lx_test.go|D +0/−130|TestSelectionRefs_edgeClasses,TestSelectionRefs_noInheritanceThroughNestedGroup,TestSelectionRefs_edgesCountedTagExpandedOnce,TestSelectionRefs_cycle,TestSelectionRefs_unreachableGroupCountsNothing…|离 cb9611662|回归入口|
|158 a7d2564ed|route/reference_lx_test.go|A +270/−0|TestReferenceLx_activeTree,TestReferenceLx_noInheritanceThroughNestedGroup,TestReferenceLx_suspendableEndpointIsNotItsOwnSeed,TestCountSelectionRefs_seededElsewhere,TestCountSelectionRefs_everyEdge|改 96e3ad129|回归入口|
|159 846d1cb71|option/lx_test.go|M +0/−25|TestLXWGRejectsOnDemand|改 e36f159df|回归入口|
|159 846d1cb71|protocol/wireguard/endpoint_ondemand_lx_test.go|A +104/−0|TestOnDemand_suspendAndWakeAreAccounted,TestOnDemand_keepWakesOnlyItsOwnSleep,TestOnDemand_stateGates,TestTransportWake_goesThroughState|改 b7cc4b827|回归入口|
|159 846d1cb71|transport/wireguard/endpoint_wake_hook_lx_test.go|A +24/−0|TestResume_handsWakeToHook|离 a9ed5b201|回归入口|
|160 e36f159df|common/lxdatagram/deadline_test.go|A +91/−0|TestReadDeadlineDialer_wakesBlockedRead,TestReadDeadlineDialer_passesThrough|同 |回归入口|
|160 e36f159df|daemon/instance_command_lx_test.go|M +7/−7|TestCaptureRunningConfig_canonicalLXBlock_LX|改 cb9611662|回归入口|
|160 e36f159df|option/lx_test.go|M +4/−5|TestLXBlockParsesEveryKey,TestLXBlockValidation,TestLXCanonicalForm,TestLXResolveIdempotent|改 c2c0b5aff|回归入口|
|160 e36f159df|protocol/masque/warp_keys_lx_test.go|A +119/−0|TestPrepareLXProfileCloudflare,TestPrepareLXProfileKeepsExplicit,TestPrepareLXProfileRejects|离 c041cb645|回归入口|
|160 e36f159df|route/idle_suspend_stub_lx_test.go|M +1/−1|TestStartIdleSuspend_stubRejectsLXWGKeys|改 cb9611662|回归入口|
|160 e36f159df|transport/masque/client_conntest_lx_test.go|A +24/−0|TestTunnelInfoLx|改 54991f3af|回归入口|
|161 c041cb645|protocol/masque/warp_keys_lx_test.go|M +30/−0|TestPrepareLXProfileDetourFragment|离 4802351f7|回归入口|
|162 df8d8c364|common/lxdatagram/fragment_test.go|A +46/−0|TestOwnedSocketDialer_hidesTheSocket|同 |回归入口|
|166 bd49f6dfa|common/interrupt/group_lx_test.go|M +0/−4||同  ≈ba66efcc8|回归入口|
|166 bd49f6dfa|protocol/group/interrupt_nested_deadlock_lx_test.go|M +1/−1||同  ≈ba66efcc8|回归入口|
|167 af9e2af9d|common/tls/windows_client_test.go|M +1/−1|TestValidateWindowsTLSOptionsRejections|改 4802351f7 ≈4802351f7|回归入口|
|168 839d2b5da|common/tls/detour_fragment_lx_test.go|M +53/−6|TestRecordFragmentJSON|离 c2c0b5aff|回归入口|
|168 839d2b5da|common/tls/reality_client_lx_test.go|M +10/−1|lxRealityOptions,lxRealityServerOptions,lxRecordFragment|改 c2c0b5aff|回归入口|
|168 839d2b5da|protocol/masque/legacy_options_lx_test.go|M +1/−1|TestResolveLegacyBools|离 2986ea388|回归入口|
|172 c2c0b5aff|adapter/carrier_lx_test.go|M +26/−1|TestOutboundTagAndExistingRecord|改 4802351f7 ≈4802351f7|回归入口|
|172 c2c0b5aff|adapter/outbound/sniff_guard_lx_test.go|A +201/−0|TestSniffGuardWrapperRetry,TestSniffGuardWrapperNoMarkNoRetry,TestSniffGuardWrapperUncovered,TestSniffGuardWrapperPreservesInterfaces|同 4802351f7 ≈4802351f7|回归入口|
|172 c2c0b5aff|box_lx_sniff_guard_check_test.go|A +160/−0|TestSniffGuardCheckFullBlock,TestSniffGuardCheckNodeFilters,TestSniffGuardCheckOff,TestSniffGuardCheckErrors|改 b21c1c48b|回归入口|
|172 c2c0b5aff|box_lx_sniff_guard_test.go|A +115/−0|TestSniffGuardNodeInfo,TestSniffGuardCarrierInfo|改 4802351f7|回归入口|
|172 c2c0b5aff|box_lx_test.go|M +0/−29|TestApplyLXOptions_sniffDecoyDetourTypes|同 4802351f7 ≈4802351f7|回归入口|
|172 c2c0b5aff|common/dialer/carrier_lx_test.go|A +154/−0|TestDetourHidesSniffGuardAttempt,TestLookupHidesSniffGuard|改 4802351f7 ≈4802351f7|回归入口|
|172 c2c0b5aff|common/lxdatagram/decoy_test.go|M +219/−210|TestPolicyApplies,TestGuardQUICDecoyByDecision,TestNewSniffDecoyByOutboundType,TestRetryMemory,TestIsQUICInitial…|同 4802351f7 ≈4802351f7|回归入口|
|172 c2c0b5aff|common/lxdatagram/truncate_test.go|M +133/−0|TestDialerReportsSuccessAtWindowWithoutNextDial,TestDialerReportsEarlyCloseAsFailure,TestDialerReportsOncePerConnection,TestDialerHopSettlesAndStopsTimer|同 4802351f7 ≈4802351f7|回归入口|
|172 c2c0b5aff|common/lxsniffguard/attempt_test.go|A +116/−0|TestDecideAfterSettle,TestWithdraw,TestBeginReport,TestAttemptMethodAndContext|改 b21c1c48b|回归入口|
|172 c2c0b5aff|common/lxsniffguard/cache_late_test.go|A +51/−0|TestLoadCacheLate|改 b21c1c48b|回归入口|
|172 c2c0b5aff|common/lxsniffguard/guard_test.go|A +639/−0|TestNilSafe,TestContext,TestLabelTransitions,TestProtocolsIndependent,TestPendingPairOnTimeout…|改 b21c1c48b|回归入口|
|172 c2c0b5aff|common/tls/detour_fragment_lx_test.go|D +0/−176|TestDialedThroughDetour,TestApplyDetourFragmentDefault,TestApplyDetourFragmentDefaultKeepsDelay,TestNewClientWithOptionsAppliesDefault,TestRecordFragmentJSON|离 4802351f7|回归入口|
|172 c2c0b5aff|common/tls/reality_client_lx_test.go|M +5/−29|TestLxRealityDetourDefaultFragmentsFirstFlight|改 4802351f7|回归入口|
|172 c2c0b5aff|common/tls/record_fragment_lx_test.go|A +46/−0|TestRecordFragmentJSON|改 4802351f7 ≈4802351f7|回归入口|
|172 c2c0b5aff|common/tls/sniff_guard_lx_test.go|A +487/−0|TestLxSniffGuardNoAttemptIsUpstream,TestLxSniffGuardNoDetourDefault,TestLxSniffGuardRecordFragment,TestLxSniffGuardFragment,TestLxSniffGuardDelay…|改 b21c1c48b|回归入口|
|172 c2c0b5aff|common/tls/sniff_guard_utls_lx_test.go|A +167/−0|TestLxSniffGuardUTLS,TestLxSniffGuardReality,TestLxSniffGuardRealityEngineSkipsNodeWrapper|改 4802351f7 ≈4802351f7|回归入口|
|172 c2c0b5aff|experimental/cachefile/sniff_guard_lx_test.go|A +27/−0|TestSniffGuardBucket|改 b21c1c48b|回归入口|
|172 c2c0b5aff|option/lx_sniff_guard_test.go|A +256/−0|TestLXSniffGuardFullBlock,TestLXSniffGuardDefaults,TestLXSniffGuardOutboundTypeNoFilter,TestLXSniffGuardCanonicalOff,TestLXSniffGuardCanonicalSection…|改 96a880bfc|回归入口|
|172 c2c0b5aff|option/lx_test.go|M +12/−61|TestLXQUICSniffDecoy,TestLXRemovedKeys|改 b21c1c48b|回归入口|
|172 c2c0b5aff|protocol/masque/sniff_guard_lx_test.go|A +158/−0|TestAutoH3FastFailureRetriedBeforeFallback,TestAutoSilentH3LeavesPairForNextH3Leg,TestAutoLegsWithoutGuard|离 3701fdf29|回归入口|
|172 c2c0b5aff|protocol/trusttunnel/sniff_decoy_lx_test.go|A +87/−0|TestSniffGuardHook|离 b21c1c48b|回归入口|
|172 c2c0b5aff|transport/v2rayxhttp/http3_test.go|M +2/−2|TestHTTP3KeepAlivePeriod|同 4802351f7 ≈4802351f7|回归入口|
|172 c2c0b5aff|transport/v2rayxhttp/sniff_guard_lx_test.go|A +39/−0|TestSniffGuardRequestContext|同 4802351f7 ≈4802351f7|回归入口|
|172 c2c0b5aff|transport/v2rayxhttp/std_config_quic_test.go|M +1/−1|TestSTDConfigForQUICDisableSNI|同 4802351f7 ≈4802351f7|回归入口|
|172 c2c0b5aff|transport/wireguard/handshake_burst_lx_test.go|M +104/−56|TestHandshakeBurstFilterTable,TestHandshakeBurstFilterByLabel,TestHandshakeBurstFilterInstalledOnlyWhenItCanAct,TestHandshakeBurstFilterInstalledOnlyWhenCovered,TestHandshakeBurstDecisionPerSocketGeneration|改 4802351f7 ≈4802351f7|回归入口|
|176 b21c1c48b|box_lx_sniff_guard_check_test.go|M +3/−0|TestSniffGuardCheckFullBlock|改 4802351f7|回归入口|
|176 b21c1c48b|common/lxsniffguard/attempt_test.go|M +112/−3|TestReportOnceAndOnlyBegin,TestReportAfterNetworkChange,TestReportSuccessClosesOlderPair,TestDecideOtherKeyKeepsMark|改 4802351f7|回归入口|
|176 b21c1c48b|common/lxsniffguard/cache_late_test.go|M +2/−0|TestLoadCacheLate|同 4802351f7|回归入口|
|176 b21c1c48b|common/lxsniffguard/guard_test.go|M +12/−35|TestReportAndLate|改 4802351f7|回归入口|
|176 b21c1c48b|common/tls/sniff_guard_lx_test.go|M +35/−0|TestLxSniffGuardECHExchangeHidesAttempt|改 4802351f7|回归入口|
|176 b21c1c48b|experimental/cachefile/sniff_guard_lx_test.go|M +18/−0|TestSniffGuardBucketDelete|同 4802351f7|回归入口|
|176 b21c1c48b|option/lx_test.go|M +3/−0|TestLXRemovedKeys|改 4802351f7|回归入口|
|176 b21c1c48b|protocol/trusttunnel/sniff_decoy_lx_test.go|D +0/−87|TestSniffGuardHook|离 |回归入口|
|176 b21c1c48b|protocol/trusttunnel/sniff_guard_lx_test.go|A +87/−0|TestSniffGuardHook|同 4802351f7 ≈4802351f7|回归入口|
|183 886468d63|protocol/chain/chain_test.go|M +45/−0|TestApplyStripXHTTPPadding|改 4802351f7 ≈4802351f7|回归入口|
|184 5c2d80115|protocol/group/urltest_penalty_lx_test.go|M +43/−0|TestSelectedOutboundConcurrentPickAndMove|改 4802351f7 ≈4802351f7|回归入口|
|186 dff0f16a4|dns/transport/group/group_test.go|M +55/−0|TestCancelledQueryLeavesMemberHealthIntact|改 4802351f7 ≈4802351f7|回归入口|
|190 96a880bfc|option/lx_sniff_guard_test.go|M +43/−2|TestLXSniffGuardSNIMismatchDefault|同 4802351f7|回归入口|
|210 3e34bc176|test/go.mod|M +1/−1|indirect → indirect|改 1d596afa1 ≈4802351f7|回归入口|
|210 3e34bc176|test/go.sum|M +2/−0||改 1d596afa1 ≈4802351f7|回归入口|
|216 1d596afa1|test/go.mod|M +1/−1|indirect → indirect|改 4802351f7 ≈4802351f7|回归入口|
|216 1d596afa1|test/go.sum|M +2/−0||改 4802351f7 ≈4802351f7|回归入口|
|218 4802351f7|adapter/carrier_lx_test.go|M +26/−1|TestOutboundTagAndExistingRecord|改 cfa6f0454 ≈c2c0b5aff|回归入口|
|218 4802351f7|adapter/outbound/sniff_guard_lx_test.go|A +201/−0|TestSniffGuardWrapperRetry,TestSniffGuardWrapperNoMarkNoRetry,TestSniffGuardWrapperUncovered,TestSniffGuardWrapperPreservesInterfaces|同  ≈c2c0b5aff|回归入口|
|218 4802351f7|box_lx_sniff_guard_check_test.go|A +169/−0|TestSniffGuardCheckFullBlock,TestSniffGuardCheckNodeFilters,TestSniffGuardCheckOff,TestSniffGuardCheckErrors|同 |回归入口|
|218 4802351f7|box_lx_sniff_guard_test.go|A +115/−0|TestSniffGuardNodeInfo,TestSniffGuardCarrierInfo|改 da1fd5502|回归入口|
|218 4802351f7|box_lx_test.go|M +0/−29|TestApplyLXOptions_sniffDecoyDetourTypes|同  ≈c2c0b5aff|回归入口|
|218 4802351f7|common/dialer/carrier_lx_test.go|A +154/−0|TestDetourHidesSniffGuardAttempt,TestLookupHidesSniffGuard|改 d50f09e9e ≈c2c0b5aff|回归入口|
|218 4802351f7|common/lxdatagram/decoy_test.go|M +219/−210|TestPolicyApplies,TestGuardQUICDecoyByDecision,TestNewSniffDecoyByOutboundType,TestRetryMemory,TestIsQUICInitial…|同  ≈c2c0b5aff|回归入口|
|218 4802351f7|common/lxdatagram/truncate_test.go|M +133/−0|TestDialerReportsSuccessAtWindowWithoutNextDial,TestDialerReportsEarlyCloseAsFailure,TestDialerReportsOncePerConnection,TestDialerHopSettlesAndStopsTimer|同  ≈c2c0b5aff|回归入口|
|218 4802351f7|common/lxsniffguard/attempt_test.go|A +225/−0|TestDecideAfterSettle,TestWithdraw,TestBeginReport,TestReportOnceAndOnlyBegin,TestReportAfterNetworkChange…|改 8246715b8|回归入口|
|218 4802351f7|common/lxsniffguard/cache_late_test.go|A +53/−0|TestLoadCacheLate|同 |回归入口|
|218 4802351f7|common/lxsniffguard/guard_test.go|A +616/−0|TestNilSafe,TestContext,TestLabelTransitions,TestProtocolsIndependent,TestPendingPairOnTimeout…|改 8246715b8|回归入口|
|218 4802351f7|common/tls/detour_fragment_lx_test.go|D +0/−129|TestDialedThroughDetour,TestApplyDetourFragmentDefault,TestApplyDetourFragmentDefaultKeepsDelay,TestNewClientWithOptionsAppliesDefault|离 |回归入口|
|218 4802351f7|common/tls/reality_client_lx_test.go|M +14/−29|TestLxRealityDetourDefaultFragmentsFirstFlight|改 a9ed5b201|回归入口|
|218 4802351f7|common/tls/record_fragment_lx_test.go|A +46/−0|TestRecordFragmentJSON|改 a9ed5b201 ≈c2c0b5aff|回归入口|
|218 4802351f7|common/tls/sniff_guard_lx_test.go|A +522/−0|TestLxSniffGuardNoAttemptIsUpstream,TestLxSniffGuardNoDetourDefault,TestLxSniffGuardRecordFragment,TestLxSniffGuardFragment,TestLxSniffGuardDelay…|改 567655d3f|回归入口|
|218 4802351f7|common/tls/sniff_guard_utls_lx_test.go|A +167/−0|TestLxSniffGuardUTLS,TestLxSniffGuardReality,TestLxSniffGuardRealityEngineSkipsNodeWrapper|改 a9ed5b201 ≈c2c0b5aff|回归入口|
|218 4802351f7|common/tls/windows_client_test.go|M +1/−1|TestValidateWindowsTLSOptionsRejections|改 72815f8ab ≈af9e2af9d|回归入口|
|218 4802351f7|dns/transport/group/group_test.go|M +55/−0|TestCancelledQueryLeavesMemberHealthIntact|改 eee84c384 ≈dff0f16a4|回归入口|
|218 4802351f7|experimental/cachefile/sniff_guard_lx_test.go|A +45/−0|TestSniffGuardBucket,TestSniffGuardBucketDelete|同 |回归入口|
|218 4802351f7|option/lx_sniff_guard_test.go|A +297/−0|TestLXSniffGuardFullBlock,TestLXSniffGuardDefaults,TestLXSniffGuardSNIMismatchDefault,TestLXSniffGuardOutboundTypeNoFilter,TestLXSniffGuardCanonicalOff…|同 |回归入口|
|218 4802351f7|option/lx_test.go|M +14/−60|TestLXQUICSniffDecoy,TestLXRemovedKeys|改 cb9611662|回归入口|
|218 4802351f7|protocol/chain/chain_test.go|M +45/−0|TestApplyStripXHTTPPadding|改 eee84c384 ≈886468d63|回归入口|
|218 4802351f7|protocol/group/urltest_penalty_lx_test.go|M +43/−0|TestSelectedOutboundConcurrentPickAndMove|改 c8d291e28 ≈5c2d80115|回归入口|
|218 4802351f7|protocol/masque/warp_keys_lx_test.go|M +0/−30|TestPrepareLXProfileDetourFragment|离 da1fd5502|回归入口|
|218 4802351f7|protocol/trusttunnel/sniff_guard_lx_test.go|A +87/−0|TestSniffGuardHook|同  ≈b21c1c48b|回归入口|
|218 4802351f7|test/go.mod|M +1/−1|indirect → indirect|改 bb3e3b132 ≈1d596afa1|回归入口|
|218 4802351f7|test/go.sum|M +2/−0||改 bb3e3b132 ≈1d596afa1|回归入口|
|218 4802351f7|transport/v2rayxhttp/http3_test.go|M +2/−2|TestHTTP3KeepAlivePeriod|同  ≈c2c0b5aff|回归入口|
|218 4802351f7|transport/v2rayxhttp/sniff_guard_lx_test.go|A +39/−0|TestSniffGuardRequestContext|同  ≈c2c0b5aff|回归入口|
|218 4802351f7|transport/v2rayxhttp/std_config_quic_test.go|M +1/−1|TestSTDConfigForQUICDisableSNI|同  ≈c2c0b5aff|回归入口|
|218 4802351f7|transport/wireguard/handshake_burst_lx_test.go|M +104/−56|TestHandshakeBurstFilterTable,TestHandshakeBurstFilterByLabel,TestHandshakeBurstFilterInstalledOnlyWhenItCanAct,TestHandshakeBurstFilterInstalledOnlyWhenCovered,TestHandshakeBurstDecisionPerSocketGeneration|改 eee84c384 ≈c2c0b5aff|回归入口|
|219 df93115b0|common/httpclient/apple_transport_darwin_test.go|M +2/−2|TestNewAppleSessionConfig|改 72815f8ab ≈9855469ef|回归入口|
|220 f3bf0b59c|common/srs/compat_test.go|M +2/−2|TestPrefixCompat|改 b678b4e73 ≈071056b98|回归入口|
|222 b678b4e73|common/srs/compat_test.go|M +7/−9|oldReadIPSet,TestIPSetCompat|同 ea106ba86 ≈9018ba8aa|回归入口|
|222 b678b4e73|common/srs/mmap_test.go|A +80/−0|TestMmapMatchesSource|改 d93be091a ≈9018ba8aa|回归入口|
|222 b678b4e73|route/rule/rule_set_update_validation_test.go|M +7/−2|〔略〕|改 f0fbf236f ≈9018ba8aa|回归入口|
|227 e8517132b|common/process/socket_diag_linux_test.go|M +2/−2|TestLinuxSearcherFindProcessInfo|改 557ba8e22 ≈c896a3dfa|回归入口|
|230 bb3e3b132|test/endpoint_udp_nat_test.go|M +11/−6|TestOpenConnectEndpointUDPNATDataPlane,testEndpointUDPNATDataPlane,writeEndpointUDPPacket,endpointUDPPacketBuffer|改 3dde0fd05 ≈ea1d4fbac|回归入口|
|230 bb3e3b132|test/go.mod|M +51/−49|v0.61.0-sing → v0.9.0-beta. → v0.0.0-20260 → v0.7.0-beta. → v0.61.0-sing → v0.9.5-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.8.12-0.20 → v0.9.4-0.202 → v1.11.1 → v1.12.0 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../sing-t → ../../tailsc|改 bcb605417 ≈d319942c0|回归入口|
|230 bb3e3b132|test/go.sum|M +90/−96||改 bcb605417 ≈d319942c0|回归入口|
|230 bb3e3b132|test/openconnect_test.go|M +7/−0|TestOpenConnectDockerInterop,openConnectInstanceOptions|改 f312124af ≈ea1d4fbac|回归入口|
|230 bb3e3b132|test/wireguard_test.go|A +161/−0|TestWireGuardEndpointDataPlane|改 f312124af ≈ea1d4fbac|回归入口|
|231 bcb605417|test/go.mod|M +4/−6|v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → ../../tailsc|改 be8f3f2a6 ≈bddbd4c94|回归入口|
|231 bcb605417|test/go.sum|M +6/−4||改 f30cfe8db ≈bddbd4c94|回归入口|
|231 bcb605417|test/tailcat_test.go|A +288/−0|TestTailcat|改 d9e9e216f ≈0dc59c075|回归入口|
|232 be8f3f2a6|test/go.mod|M +1/−1|v0.9.4-0.202 → v0.9.4-0.202|改 f30cfe8db ≈ab24eae21|回归入口|
|237 f30cfe8db|test/clash_test.go|M +4/−3|testLargeDataWithPacketConnSize|改 868bd4428 ≈736f6d227|回归入口|
|237 f30cfe8db|test/go.mod|M +3/−3|v0.9.5-0.202 → v0.9.6-0.202 → v0.9.4-0.202 → v0.9.6-0.202 → indirect → indirect|改 2bebcb1d1 ≈d2467461b|回归入口|
|237 f30cfe8db|test/go.sum|M +4/−4||改 2bebcb1d1 ≈d2467461b|回归入口|
|237 f30cfe8db|test/http_forward_test.go|A +526/−0|TestHTTPForwardKeepAlive,TestHTTPForwardChunked,TestHTTPForwardEarlyHints,TestHTTPForwardWebSocket,TestHTTPForwardConnect…|改 868bd4428 ≈736f6d227|回归入口|
|237 f30cfe8db|test/http_h2_test.go|A +630/−0|TestHTTPInboundHTTP2,TestHTTPOutboundHTTP2,TestHTTPSelfTLS,TestHTTPForwardEarlyResponse,TestHTTPInboundHTTP2Cleartext…|改 868bd4428 ≈7880f4cc8|回归入口|
|237 f30cfe8db|test/http_h3_test.go|A +373/−0|TestHTTPInboundHTTP3,TestHTTPInboundConnectUDPHTTP3,TestHTTPOutboundHTTP3,TestHTTPOutboundHTTP3Fallback,TestHTTPOutboundHTTP3NoFallback…|改 868bd4428 ≈736f6d227|回归入口|
|237 f30cfe8db|test/http_json_test.go|A +56/−0|TestHTTPJSONConfig|同 868bd4428 ≈736f6d227|回归入口|
|237 f30cfe8db|test/http_udp_test.go|A +371/−0|TestHTTPInboundConnectUDP,TestHTTPInboundConnectUDPHTTP2,TestHTTPOutboundUDP,TestHTTPOutboundUDPHTTP2,TestHTTPOutboundUDPIPv6Path…|改 40f41693e ≈736f6d227|回归入口|
|237 f30cfe8db|test/wrapper_test.go|M +2/−2|TestOptionsWrapper|同 868bd4428 ≈736f6d227|回归入口|
|239 3dde0fd05|test/endpoint_udp_nat_test.go|M +24/−80|TestOpenVPNEndpointUDPNATDataPlane,TestOpenConnectEndpointUDPNATDataPlane,TestEndpointDeviceUDPNATDataPlane|改 f312124af ≈93ac25d89|回归入口|
|239 3dde0fd05|test/masque_test.go|A +287/−0|TestMASQUESelfToSelf,TestMASQUEVersionFallback,TestMASQUEAdvertiseRoutes,TestMASQUENoRoute,TestMASQUEPacketTooBig…|改 17aa3ddf6 ≈93ac25d89|回归入口|
|240 72815f8ab|common/httpclient/apple_transport_darwin_test.go|M +77/−21|TestAppleTransportVerifyPublicKeySHA256,TestAppleTransportVerifyPinnedCertificate,TestAppleTransportPinnedCertificate|改 c64c892a6 ≈74dfc6182|回归入口|
|240 72815f8ab|common/tls/pinned_certificate_test.go|A +175/−0|TestClientCertificateSHA256,TestServerClientCertificateSHA256|同 5935461bf ≈d1979042c|回归入口|
|240 72815f8ab|common/tls/windows_client_test.go|M +38/−0|TestWindowsClientHandshakeHonorsCertificatePinSuccess,TestWindowsClientHandshakeHonorsCertificatePinFailure|改 5935461bf ≈d1979042c|回归入口|
|241 40f41693e|test/http_udp_test.go|M +0/−35|TestHTTPInboundConnectUDPHTTP2|改 868bd4428 ≈fdbdb5cad|回归入口|
|244 d93be091a|common/srs/mmap_test.go|M +7/−2|TestMmapMatchesSource|改 f82277765 ≈83780b4a1|回归入口|
|244 d93be091a|route/rule/rule_set_semantics_test.go|M +10/−2|addOtherItem,addDestinationRegexItem,addDestinationPortRangeItem,parsePrefixables|改 f0fbf236f ≈83780b4a1|回归入口|
|248 2bebcb1d1|test/go.mod|M +9/−9|v1.8.14 → v0.9.6-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.9.6-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.9.6-0.202 → v1.102.1-sin → v0.9.6-0.202 → v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 be59a1c55 ≈e3a18e5c7|回归入口|
|248 2bebcb1d1|test/go.sum|M +14/−14||改 be59a1c55 ≈e3a18e5c7|回归入口|
|256 be59a1c55|test/go.mod|M +47/−49|v0.61.0-sing → v0.9.6-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.2.8 → v0.2.1 → v0.9.6-0.202 → v1.102.1-sin → v0.61.0-sing → v0.9.7-0.202 → v0.1.1-0.202 → v0.7.2-0.202 → v0.2.9-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../sing-t|改 f312124af ≈89fc8ed2f|回归入口|
|256 be59a1c55|test/go.sum|M +94/−92||改 f312124af ≈89fc8ed2f|回归入口|
|273 a6dee2d42|dns/transport/multiplexer_write_lock_lx_test.go|A +204/−0|TestLxMultiplexerConcurrentWritesOnVLESSConn,TestLxMultiplexerConcurrentWritesOnMuxConn|同 f45b5a326 ≈c93fba322|回归入口|
|277 e38585502|protocol/dns/handle_write_lock_lx_test.go|A +180/−0|TestLxStreamDNSConcurrentResponsesOnVLESSConn,TestLxStreamDNSConcurrentResponsesOnMuxConn|改 f387b42d7|回归入口|
|282 f387b42d7|protocol/dns/handle_write_lock_lx_test.go|M +4/−11|ExchangeAsync|改 f45b5a326|回归入口|
|282 f387b42d7|route/dns_stream_write_lock_lx_test.go|A +92/−0|TestLxHijackDNSStreamSerializesResponseWrites|改 f45b5a326 ≈c93fba322|回归入口|
|282 f387b42d7|service/resolved/stream_write_lock_lx_test.go|A +94/−0|TestLxResolvedStreamSerializesResponseWrites|改 f45b5a326 ≈c93fba322|回归入口|
|285 f45b5a326|dns/transport/multiplexer_write_lock_lx_test.go|A +204/−0|TestLxMultiplexerConcurrentWritesOnVLESSConn,TestLxMultiplexerConcurrentWritesOnMuxConn|同 c93fba322 ≈c93fba322|回归入口|
|285 f45b5a326|protocol/dns/handle_write_lock_lx_test.go|A +173/−0|TestLxStreamDNSConcurrentResponsesOnVLESSConn,TestLxStreamDNSConcurrentResponsesOnMuxConn|改 c93fba322 ≈c93fba322|回归入口|
|285 f45b5a326|route/dns_stream_write_lock_lx_test.go|A +92/−0|TestLxHijackDNSStreamSerializesResponseWrites|改 c93fba322 ≈c93fba322|回归入口|
|285 f45b5a326|service/resolved/stream_write_lock_lx_test.go|A +94/−0|TestLxResolvedStreamSerializesResponseWrites|改 c93fba322 ≈c93fba322|回归入口|
|286 b9d2bf459|transport/wireguard/port_merge_lx_test.go|A +44/−0|TestReturnDeviceMergesWrites|离 c93fba322 ≈c93fba322|回归入口|
|297 f0fbf236f|route/rule/rule_set_semantics_test.go|M +6/−8|headlessLogicalRule|改 567655d3f ≈c93fba322|回归入口|
|297 f0fbf236f|route/rule/rule_set_update_validation_test.go|M +4/−4|〔略〕|改 567655d3f ≈c93fba322|回归入口|
|298 567655d3f|common/tls/sniff_guard_lx_test.go|M +19/−1|Exchange,Transport,TestLxSniffGuardECHExchangeHidesAttempt|改 c93fba322 ≈c93fba322|回归入口|
|298 567655d3f|route/rule/rule_set_semantics_test.go|M +6/−8|headlessLogicalRule|改 c93fba322 ≈c93fba322|回归入口|
|298 567655d3f|route/rule/rule_set_update_validation_test.go|M +4/−4|〔略〕|改 c93fba322 ≈c93fba322|回归入口|
|301 399eae9b1|lxd/resource_check_test.go|A +133/−0|TestCheckRuleSetContent,TestResourcePutReplacesReferencedRuleSet,TestResourcePutReplacesRuleSetReferencedByLastGood,TestResourcePutRejectsBrokenReferencedRuleSet,TestResourcePutFreeNameSkipsCheck|同 c93fba322 ≈c93fba322|回归入口|
|301 399eae9b1|lxd/resource_replace_test.go|A +313/−0|TestResourceStoreKeepsOldestPrevious,TestCheckRuleSetContentBuildsRules,TestPendingReplaceConfirmedByStart,TestPendingReplaceRevertedByFailedStart,TestApplyRevertsPendingReplaceAndFallsBack…|改 c93fba322 ≈c93fba322|回归入口|
|301 399eae9b1|lxd/resources_test.go|M +9/−2|TestResourcePutRejectsBadName,TestResourcePutConflictWhenReferenced|改 c93fba322 ≈c93fba322|回归入口|
|305 c93fba322|common/tls/sniff_guard_lx_test.go|M +19/−1|Exchange,Transport,TestLxSniffGuardECHExchangeHidesAttempt|改 eee84c384 ≈567655d3f|回归入口|
|305 c93fba322|dns/transport/multiplexer_write_lock_lx_test.go|A +204/−0|TestLxMultiplexerConcurrentWritesOnVLESSConn,TestLxMultiplexerConcurrentWritesOnMuxConn|同  ≈f45b5a326|回归入口|
|305 c93fba322|lxd/resource_check_test.go|A +133/−0|TestCheckRuleSetContent,TestResourcePutReplacesReferencedRuleSet,TestResourcePutReplacesRuleSetReferencedByLastGood,TestResourcePutRejectsBrokenReferencedRuleSet,TestResourcePutFreeNameSkipsCheck|同  ≈399eae9b1|回归入口|
|305 c93fba322|lxd/resource_replace_test.go|A +313/−0|TestResourceStoreKeepsOldestPrevious,TestCheckRuleSetContentBuildsRules,TestPendingReplaceConfirmedByStart,TestPendingReplaceRevertedByFailedStart,TestApplyRevertsPendingReplaceAndFallsBack…|改 825aafc2e ≈399eae9b1|回归入口|
|305 c93fba322|lxd/resources_test.go|M +9/−2|TestResourcePutRejectsBadName,TestResourcePutConflictWhenReferenced|改 825aafc2e ≈399eae9b1|回归入口|
|305 c93fba322|protocol/dns/handle_write_lock_lx_test.go|A +173/−0|TestLxStreamDNSConcurrentResponsesOnVLESSConn,TestLxStreamDNSConcurrentResponsesOnMuxConn|改 eee84c384 ≈f45b5a326|回归入口|
|305 c93fba322|route/dns_stream_write_lock_lx_test.go|A +92/−0|TestLxHijackDNSStreamSerializesResponseWrites|改 eee84c384 ≈f45b5a326|回归入口|
|305 c93fba322|route/rule/rule_set_semantics_test.go|M +6/−8|headlessLogicalRule|改 13a1721a3 ≈567655d3f|回归入口|
|305 c93fba322|route/rule/rule_set_update_validation_test.go|M +4/−4|〔略〕|同 f82277765 ≈567655d3f|回归入口|
|305 c93fba322|service/resolved/stream_write_lock_lx_test.go|A +94/−0|TestLxResolvedStreamSerializesResponseWrites|改 eee84c384 ≈f45b5a326|回归入口|
|305 c93fba322|transport/wireguard/port_merge_lx_test.go|A +44/−0|TestReturnDeviceMergesWrites|离 b7cc4b827 ≈b9d2bf459|回归入口|
|307 c64c892a6|common/httpclient/apple_transport_darwin_test.go|M +2/−2|TestNewAppleSessionConfig|改 5935461bf ≈9855469ef|回归入口|
|308 ea106ba86|common/srs/compat_test.go|M +2/−2|TestPrefixCompat|改 f82277765 ≈071056b98|回归入口|
|310 f82277765|common/srs/compat_test.go|M +7/−9|oldReadIPSet,TestIPSetCompat|同 8a1da2acd ≈9018ba8aa|回归入口|
|310 f82277765|common/srs/mmap_test.go|A +80/−0|TestMmapMatchesSource|改 13a1721a3 ≈9018ba8aa|回归入口|
|310 f82277765|route/rule/rule_set_update_validation_test.go|M +7/−2|〔略〕|同 54e70efc5 ≈9018ba8aa|回归入口|
|315 557ba8e22|common/process/socket_diag_linux_test.go|M +2/−2|TestLinuxSearcherFindProcessInfo|改 5335d4d98 ≈c896a3dfa|回归入口|
|318 f312124af|test/endpoint_udp_nat_test.go|M +11/−6|TestOpenConnectEndpointUDPNATDataPlane,testEndpointUDPNATDataPlane,writeEndpointUDPPacket,endpointUDPPacketBuffer|改 17aa3ddf6 ≈ea1d4fbac|回归入口|
|318 f312124af|test/go.mod|M +51/−49|v0.61.0-sing → v0.9.0-beta. → v0.0.0-20260 → v0.7.0-beta. → v0.61.0-sing → v0.9.5-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.8.12-0.20 → v0.9.4-0.202 → v1.11.1 → v1.12.0 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../sing-t → ../../tailsc|改 d9e9e216f ≈d319942c0|回归入口|
|318 f312124af|test/go.sum|M +90/−96||改 d9e9e216f ≈d319942c0|回归入口|
|318 f312124af|test/openconnect_test.go|M +7/−0|TestOpenConnectDockerInterop,openConnectInstanceOptions|改 d319942c0 ≈ea1d4fbac|回归入口|
|318 f312124af|test/wireguard_test.go|A +161/−0|TestWireGuardEndpointDataPlane|改 d319942c0 ≈ea1d4fbac|回归入口|
|319 d9e9e216f|test/go.mod|M +4/−6|v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → ../../tailsc|改 89f45b9c9 ≈bddbd4c94|回归入口|
|319 d9e9e216f|test/go.sum|M +6/−4||改 868bd4428 ≈bddbd4c94|回归入口|
|319 d9e9e216f|test/tailcat_test.go|A +288/−0|TestTailcat|改 bddbd4c94 ≈0dc59c075|回归入口|
|320 89f45b9c9|test/go.mod|M +1/−1|v0.9.4-0.202 → v0.9.4-0.202|改 868bd4428 ≈ab24eae21|回归入口|
|325 868bd4428|test/clash_test.go|M +4/−3|testLargeDataWithPacketConnSize|改 d2467461b ≈736f6d227|回归入口|
|325 868bd4428|test/go.mod|M +3/−3|v0.9.5-0.202 → v0.9.6-0.202 → v0.9.4-0.202 → v0.9.6-0.202 → indirect → indirect|改 65ac37e8f ≈d2467461b|回归入口|
|325 868bd4428|test/go.sum|M +4/−4||改 65ac37e8f ≈d2467461b|回归入口|
|325 868bd4428|test/http_forward_test.go|A +526/−0|TestHTTPForwardKeepAlive,TestHTTPForwardChunked,TestHTTPForwardEarlyHints,TestHTTPForwardWebSocket,TestHTTPForwardConnect…|改 d2467461b ≈736f6d227|回归入口|
|325 868bd4428|test/http_h2_test.go|A +635/−0|TestHTTPInboundHTTP2,TestHTTPOutboundHTTP2,TestHTTPSelfTLS,TestHTTPForwardEarlyResponse,TestHTTPInboundHTTP2Cleartext…|改 dcb897b1e ≈736f6d227|回归入口|
|325 868bd4428|test/http_h3_test.go|A +373/−0|TestHTTPInboundHTTP3,TestHTTPInboundConnectUDPHTTP3,TestHTTPOutboundHTTP3,TestHTTPOutboundHTTP3Fallback,TestHTTPOutboundHTTP3NoFallback…|改 d2467461b ≈736f6d227|回归入口|
|325 868bd4428|test/http_json_test.go|A +56/−0|TestHTTPJSONConfig|同 d2467461b ≈736f6d227|回归入口|
|325 868bd4428|test/http_udp_test.go|A +371/−0|TestHTTPInboundConnectUDP,TestHTTPInboundConnectUDPHTTP2,TestHTTPOutboundUDP,TestHTTPOutboundUDPHTTP2,TestHTTPOutboundUDPIPv6Path…|改 af69705ff ≈736f6d227|回归入口|
|325 868bd4428|test/wrapper_test.go|M +2/−2|TestOptionsWrapper|同 d2467461b ≈736f6d227|回归入口|
|327 17aa3ddf6|test/endpoint_udp_nat_test.go|M +24/−80|TestOpenVPNEndpointUDPNATDataPlane,TestOpenConnectEndpointUDPNATDataPlane,TestEndpointDeviceUDPNATDataPlane|改 d319942c0 ≈93ac25d89|回归入口|
|327 17aa3ddf6|test/masque_test.go|A +287/−0|TestMASQUESelfToSelf,TestMASQUEVersionFallback,TestMASQUEAdvertiseRoutes,TestMASQUENoRoute,TestMASQUEPacketTooBig…|改 77a05b927 ≈93ac25d89|回归入口|
|328 5935461bf|common/httpclient/apple_transport_darwin_test.go|M +77/−21|TestAppleTransportVerifyPublicKeySHA256,TestAppleTransportVerifyPinnedCertificate,TestAppleTransportPinnedCertificate|改 89d75780a ≈74dfc6182|回归入口|
|328 5935461bf|common/tls/pinned_certificate_test.go|A +175/−0|TestClientCertificateSHA256,TestServerClientCertificateSHA256|同 b47e01092 ≈d1979042c|回归入口|
|328 5935461bf|common/tls/windows_client_test.go|M +38/−0|TestWindowsClientHandshakeHonorsCertificatePinSuccess,TestWindowsClientHandshakeHonorsCertificatePinFailure|改 b47e01092 ≈d1979042c|回归入口|
|329 af69705ff|test/http_udp_test.go|M +0/−35|TestHTTPInboundConnectUDPHTTP2|改 d2467461b ≈fdbdb5cad|回归入口|
|332 13a1721a3|common/srs/mmap_test.go|M +7/−2|TestMmapMatchesSource|改 54e70efc5 ≈83780b4a1|回归入口|
|332 13a1721a3|route/rule/rule_set_semantics_test.go|M +10/−2|addOtherItem,addDestinationRegexItem,addDestinationPortRangeItem,parsePrefixables|改 5d57fee00 ≈83780b4a1|回归入口|
|336 65ac37e8f|test/go.mod|M +9/−9|v1.8.14 → v0.9.6-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.9.6-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.9.6-0.202 → v1.102.1-sin → v0.9.6-0.202 → v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 a5e93eda4 ≈e3a18e5c7|回归入口|
|336 65ac37e8f|test/go.sum|M +14/−14||改 a5e93eda4 ≈e3a18e5c7|回归入口|
|344 a5e93eda4|test/go.mod|M +47/−49|v0.61.0-sing → v0.9.6-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.2.8 → v0.2.1 → v0.9.6-0.202 → v1.102.1-sin → v0.61.0-sing → v0.9.7-0.202 → v0.1.1-0.202 → v0.7.2-0.202 → v0.2.9-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../sing-t|改 d319942c0 ≈89fc8ed2f|回归入口|
|344 a5e93eda4|test/go.sum|M +94/−92||改 d319942c0 ≈89fc8ed2f|回归入口|
|356 dcb897b1e|test/http_h2_test.go|M +10/−5|TestHTTPOutboundHTTP2Deadline|改 d2467461b|回归入口|
|359 825aafc2e|lxd/resource_replace_test.go|M +14/−3|TestCheckRuleSetContentBuildsRules,refConfigFor,stoppedReplace,runningReplace|改 84410400f ≈84410400f|回归入口|
|359 825aafc2e|lxd/resources_test.go|M +17/−0|TestResourceReferencedByWindowsPath|改 84410400f ≈84410400f|回归入口|
|362 84410400f|lxd/resource_replace_test.go|M +14/−3|TestCheckRuleSetContentBuildsRules,refConfigFor,stoppedReplace,runningReplace|改 2981d9a0e ≈825aafc2e|回归入口|
|362 84410400f|lxd/resources_test.go|M +17/−0|TestResourceReferencedByWindowsPath|改 27b497110 ≈825aafc2e|回归入口|
|367 cb9611662|daemon/instance_command_lx_test.go|M +14/−6|TestCaptureRunningConfig_canonicalLXBlock_LX|改 30da904dd ≈30da904dd|回归入口|
|367 cb9611662|option/lx_test.go|M +172/−40|TestLXWGMovedIdleKeys,TestLXWGIdleResolvesAsFlat,TestLXWGBuffers,TestLXWGConnectedSocket,TestLXWGSchema|改 30da904dd|回归入口|
|367 cb9611662|route/idle_suspend_stub_lx_test.go|M +19/−15|TestStartIdleSuspend_stubRejectsLXWGKeys,TestStartIdleSuspend_stubRejectsLXWGIdleKeys|改 30da904dd ≈30da904dd|回归入口|
|367 cb9611662|route/idle_tick_endpoints_lx_test.go|M +4/−4|TestIdleTick_passesTeardownThreshold,TestOutboundReachable_featureOffAlwaysTrue,TestStartIdleSuspend_teardownRequiresSuspend|改 30da904dd ≈30da904dd|回归入口|
|367 cb9611662|route/lx_block_lx_test.go|M +5/−4|idleFieldsOf,TestRouterIdleFields_lxBlock|同 30da904dd ≈30da904dd|回归入口|
|367 cb9611662|route/reachability_refs_lx_test.go|M +2/−2|TestSelectionRefs_reachableSetUnchanged|离 |回归入口|
|368 d0c4b1716|transport/wireguard/tuning_lx_test.go|A +50/−0|TestTuneStandardBindReadCount|离 30da904dd ≈30da904dd|回归入口|
|371 4a85f780a|protocol/wireguard/endpoint_idle_lx_test.go|M +4/−4|TestResumeOnDial_dialBeforeTickRace,TestSuspendIfIdle_reachableThreshold,TestSuspendIfIdle_transferDeltaGate,TestTeardownIfSlept_onlyAfterSleepWindow|改 30da904dd ≈30da904dd|回归入口|
|375 30da904dd|daemon/instance_command_lx_test.go|M +14/−6|TestCaptureRunningConfig_canonicalLXBlock_LX|改 d7b6db35e ≈cb9611662|回归入口|
|375 30da904dd|option/lx_test.go|M +172/−40|TestLXWGMovedIdleKeys,TestLXWGIdleResolvesAsFlat,TestLXWGBuffers,TestLXWGConnectedSocket,TestLXWGSchema|改 19b3bd497|回归入口|
|375 30da904dd|protocol/wireguard/endpoint_idle_lx_test.go|M +4/−4|TestResumeOnDial_dialBeforeTickRace,TestSuspendIfIdle_reachableThreshold,TestSuspendIfIdle_transferDeltaGate,TestTeardownIfSlept_onlyAfterSleepWindow|改 e0f0b6615 ≈4a85f780a|回归入口|
|375 30da904dd|route/idle_suspend_stub_lx_test.go|M +19/−15|TestStartIdleSuspend_stubRejectsLXWGKeys,TestStartIdleSuspend_stubRejectsLXWGIdleKeys|改 ebf0cad3f ≈cb9611662|回归入口|
|375 30da904dd|route/idle_tick_endpoints_lx_test.go|M +4/−4|TestIdleTick_passesTeardownThreshold,TestOutboundReachable_featureOffAlwaysTrue,TestStartIdleSuspend_teardownRequiresSuspend|同  ≈cb9611662|回归入口|
|375 30da904dd|route/lx_block_lx_test.go|M +5/−4|idleFieldsOf,TestRouterIdleFields_lxBlock|同  ≈cb9611662|回归入口|
|375 30da904dd|transport/wireguard/tuning_lx_test.go|A +50/−0|TestTuneStandardBindReadCount|离 b77aa8c97 ≈d0c4b1716|回归入口|
|379 d4174b199|transport/wireguard/endpoint_close_race_lx_test.go|A +108/−0|TestCloseRace_tunDeviceAgainstDial,TestCloseRace_deviceAndAllowedIPsAgainstTeardown,TestCloseRace_attachReturnAgainstRebuild|离 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|383 3ad1df747|transport/wireguard/device_stack_close_lx_test.go|A +106/−0|TestStackDeviceClose_pendingConnects,TestStackDeviceClose_connectsDuringClose,TestStackDeviceDial_afterClose|离 |回归入口|
|387 a3ffdaa16|lxd/update_lowspace_test.go|A +416/−0|TestLowSpaceUpdateSucceeds,TestLowSpaceForced,TestLowSpaceStageFailuresChangeNothing,TestLowSpaceDryRun,TestLowSpaceNewBinaryLargerThanOld…|改 6c10d4992|回归入口|
|387 a3ffdaa16|lxd/update_test.go|M +5/−2|env,TestUpdateKeepsUPXFlavour,TestUpdateRoomForTheNewBinary|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|390 49a01c50f|protocol/http/handshake_lx_test.go|A +180/−0|TestLxHTTPConnectOutage|离 8a1ec3b96|回归入口|
|393 8a1ec3b96|protocol/http/handshake_lx_test.go|M +82/−19|TestLxHTTPConnectOutage,Outbound,Tag,DialContext|离 2cb262b89|回归入口|
|399 2cb262b89|protocol/http/handshake_lx_test.go|M +99/−0|TestLxHTTPConnectWatchdogRace|离 02801ae1c|回归入口|
|405 02801ae1c|protocol/http/handshake_lx_test.go|A +342/−0|TestLxHTTPConnectOutage,TestLxHTTPConnectWatchdogRace|离 790e53bb4|回归入口|
|408 ff50cf20d|common/lxdatagram/batch_linux_test.go|A +159/−0|TestBatchReadsSequenceIPv4,TestBatchReadsSequenceIPv6,TestBatchReadsTruncatesToBuffer,TestBatchReadsDeadline,TestBatchReadsLoneDatagramAfterIdle…|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|408 ff50cf20d|common/lxdatagram/batch_test.go|A +13/−0|TestBatchReadsKeepsNonKernelConn|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|408 ff50cf20d|transport/masque/connectip/icmp_mtu_lx_test.go|M +25/−1|TestWritePacketTooBigAdvertisesBudget,onesSum|离 2986ea388|回归入口|
|408 ff50cf20d|transport/masque/connectip/read_queued_lx_test.go|A +106/−0|TestReadQueuedPacket|离 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|408 ff50cf20d|transport/wireguard/device_stack_coalesce_lx_test.go|A +188/−0|TestNewCoalescingWriterNonStack,TestCoalescingWriterTCP,TestCoalescingWriterTCPSharedBucket|离 |回归入口|
|414 86cf40bc3|common/dialer/actual_lx_test.go|A +48/−0|TestLookupHidesActualCell_LX|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|414 86cf40bc3|common/trafficcontrol/tracker_actual_lx_test.go|A +177/−0|TestActualNodeTwoConnectionsTwoSlots_LX,TestActualNodeNestedGroups_LX,TestActualNodeSelectorUnchanged_LX,TestActualNodeConcurrentReaders_LX|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|414 86cf40bc3|daemon/started_service_actual_lx_test.go|A +98/−0|TestActualViewAnnouncedOnce_LX|改 1e65d0bfa|回归入口|
|414 86cf40bc3|protocol/group/conntest_actual_lx_test.go|A +61/−0|TestBalancedPickRecordsActualNode_LX,TestLeastTestDialLeavesActualCellEmpty_LX|改 9c82ca59e|回归入口|
|414 86cf40bc3|protocol/group/urltest_rr_heal_lx_test.go|A +743/−0|TestRRHeal_deadNodeRetriedStruckReplaced,TestRRHeal_refusedIsLikeTimeout,TestRRHeal_bothSilentThirdDecides,TestRRHeal_singleSlotPool,TestRRHeal_revivedNodeStaysOut…|改 a0ab31414|回归入口|
|414 86cf40bc3|protocol/group/urltest_rr_heal_probe_lx_test.go|A +50/−0|TestRRHeal_connectionTestRetriesWithoutCheck_LX|改 a0ab31414|回归入口|
|414 86cf40bc3|protocol/group/urltest_rr_heal_review_lx_test.go|A +236/−0|TestRRHeal_controlsProbedLiveDespiteFreshHistory,TestRRHeal_strikeKeepsNewerHistory,TestRRHeal_retrySkipsNestedURLTest,TestRRHeal_networkChangeAbortsSearchAndRuns,TestRRHeal_failedRetryKeepsFirstPick…|改 f96d3b795|回归入口|
|416 a0ab31414|protocol/group/urltest_rr_firstbyte_lx_test.go|A +330/−0|TestRRFirstByte_success,TestRRFirstByte_silentClose,TestRRFirstByte_copyReselectsPath,TestRRFirstByte_writeHandshakeUnchanged,TestRRFirstByte_directNotWrappedInterruptWorks|改 d93e70439|回归入口|
|416 a0ab31414|protocol/group/urltest_rr_heal_lx_test.go|M +37/−9|fresh,failAt,testPick,TestRRHeal_tickDuringCheck,TestRRHeal_oneCheckInFlightAndGap…|改 0bc512d07|回归入口|
|416 a0ab31414|protocol/group/urltest_rr_heal_probe_lx_test.go|M +32/−0|TestRRShift_connectionTestRecordsNothing_LX|改 d93e70439|回归入口|
|416 a0ab31414|protocol/group/urltest_rr_shift_lx_test.go|A +653/−0|TestRRShift_aliveNodeShiftsKey,TestRRShift_retryFailsToo,TestRRShift_fullCircleMarksAddress,TestRRShift_ipWithoutDomain,TestRRShift_lazyNodeClosesWithoutByte…|改 d93e70439|回归入口|
|416 a0ab31414|protocol/group/urltest_rr_shift_review_lx_test.go|A +387/−0|TestRRReview_readTimeoutIsNoOutcome,TestRRReview_retryCancelledIsNoFailure,TestRRReview_freezeSinceStartNeedsProbe,TestRRReview_passedNodeShiftsAgain,TestRRReview_departedNodesLeaveCircle…|离 d93e70439|回归入口|
|416 a0ab31414|protocol/group/urltest_rr_skip_lx_test.go|M +2/−1|TestRRSkip_deadMemberKeptButSkipped|改 d93e70439|回归入口|
|416 a0ab31414|protocol/group/urltest_rr_stand_lx_test.go|A +224/−0|TestRRStand_killedRightAfterProbe,TestRRStand_proxyDialFailureNoVerdictInGap,TestRRStand_cancelAfterWaitTriggersCheck,TestRRStand_ownCloseAfterWaitTriggersCheck,TestRRStand_checkWithoutProbeLeavesNoGap…|离 d93e70439|回归入口|
|418 0bc512d07|protocol/group/urltest_rr_heal_lx_test.go|M +2/−1|waitCheck,TestRRHeal_tickDuringCheck|改 d93e70439|回归入口|
|418 0bc512d07|protocol/group/urltest_rr_udp_lx_test.go|A +918/−0|TestRRUDP_poolSkipsDeadAndQuarantined,TestRRUDP_openErrorRetriesAndStrikes,TestRRUDP_retrySkipsSlotWithoutUDP,TestRRUDP_clientCancelNoRetry,TestRRUDP_firstPacketConfirmsRetryNoShift…|改 f96d3b795|回归入口|
|418 0bc512d07|protocol/group/urltest_rr_udp_probe_lx_test.go|A +57/−0|TestRRUDP_connectionTestRetriesRecordsNothing_LX|改 075250943|回归入口|
|420 d93e70439|protocol/group/urltest_rr_firstbyte_lx_test.go|M +200/−29|TestRRFirstByte_writeHandshakeUnchanged,TestRRFirstByte_writeHandshake,TestRRFirstByte_copyReselectsWritePath|改 f96d3b795|回归入口|
|420 d93e70439|protocol/group/urltest_rr_heal_lx_test.go|M +10/−22|TestRRHeal_freshNodeNotProbed,TestRRHeal_freshHistoryIsNoVerdict|改 f96d3b795|回归入口|
|420 d93e70439|protocol/group/urltest_rr_heal_probe_lx_test.go|M +25/−0|TestRRTrack_connectionTestNotTracked_LX|改 075250943|回归入口|
|420 d93e70439|protocol/group/urltest_rr_shift_lx_test.go|M +48/−31|DialContext,TestRRShift_aliveNodeShiftsKey,TestRRShift_retryFailsToo,TestRRShift_ipWithoutDomain,TestRRShift_lazyNodeClosesWithoutByte…|改 f96d3b795|回归入口|
|420 d93e70439|protocol/group/urltest_rr_shift_review_lx_test.go|M +11/−2|TestRRReview_stickyHashWithoutStrings|离 075250943|回归入口|
|420 d93e70439|protocol/group/urltest_rr_skip_lx_test.go|M +1/−1|TestRRSkip_deadMemberKeptButSkipped|改 1f960c2e9|回归入口|
|420 d93e70439|protocol/group/urltest_rr_stand_lx_test.go|M +24/−68|TestRRStand_proxyDialFailureNoVerdictInGap,TestRRStand_proxyDialFailureSettledByByte,TestRRStand_checkWithoutProbeLeavesNoGap|离 075250943|回归入口|
|420 d93e70439|protocol/group/urltest_rr_track_lx_test.go|A +636/−0|TestRRTrack_hungDialCancelledByDeadVerdict,TestRRTrack_waitingConnectionClosedByDeadVerdict,TestRRTrack_ownNetworkCancelsNothing,TestRRTrack_halfCloseKeepsReason,TestRRTrack_followsNode…|改 f96d3b795|回归入口|
|420 d93e70439|route/conn_halfclose_lx_test.go|A +66/−0|TestLxClientFinished_onlyOnWritePath|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|422 c8d291e28|protocol/group/urltest_penalty_lx_test.go|M +121/−31|TestPenaltySiteOnOpen,TestPenaltyFailoverDial_proxyRefused|改 eee84c384|回归入口|
|422 c8d291e28|protocol/group/urltest_tick_lx_test.go|M +30/−3|TestTick_runEndMonotonic|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|424 8ec170786|common/lxhandshake/handshake_test.go|A +124/−0|TestErrTimeoutIsDeadlineExceeded,TestContextTimerStartsOnlyAfterDial,TestContextTimerReportsTimeout,TestGuard|改 075250943|回归入口|
|424 8ec170786|protocol/shadowtls/handshake_lx_test.go|A +47/−0|TestLxShadowTLSHandshakeBounded|离 790e53bb4|回归入口|
|424 8ec170786|protocol/socks/handshake_timeout_lx_test.go|A +257/−0|TestLxSOCKSHandshakeSilentServerTimesOut,TestLxSOCKSHandshakeCancelReturnsImmediately,TestLxSOCKSHandshakeEarlierContextDeadlineWins,TestLxSOCKSHandshakeSuccessKeepsTunnel,TestLxSOCKSHandshakeDialerWithoutContextIsTransparent|改 eee84c384|回归入口|
|424 8ec170786|transport/v2rayhttpupgrade/handshake_timeout_lx_test.go|A +159/−0|TestLxHTTPUpgradeSilentServerTimesOut,TestLxHTTPUpgradeCancelReturnsImmediately,TestLxHTTPUpgradeSuccessKeepsTunnel|改 790e53bb4|回归入口|
|426 4f152445a|daemon/started_service_pool_lx_test.go|A +101/−0|TestGetPool_selfHealState_LX|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|426 4f152445a|protocol/group/urltest_rr_status_lx_test.go|A +101/−0|TestRRStatus_poolAndHeal,TestRRStatus_notRoundRobin|改 2f9b99e8c|回归入口|
|428 1e65d0bfa|daemon/started_service_actual_lx_test.go|M +71/−0|TestActualViewRefreshCarriesTickDelta_LX|同 6c1b8b3bc|回归入口|
|430 f96d3b795|protocol/group/urltest_rr_cycle_lx_test.go|A +137/−0|TestRRCycle_wrapperAllocatesOnce|改 9c82ca59e|回归入口|
|430 f96d3b795|protocol/group/urltest_rr_firstbyte_lx_test.go|M +44/−7|TestRRFirstByte_directReadAfterFirstByte|改 075250943|回归入口|
|430 f96d3b795|protocol/group/urltest_rr_heal_lx_test.go|M +14/−3|Type,newHealFixture,waitCheck|改 075250943|回归入口|
|430 f96d3b795|protocol/group/urltest_rr_heal_review_lx_test.go|M +1/−1|TestRRHeal_controlsProbedLiveDespiteFreshHistory|改 9b5718a68|回归入口|
|430 f96d3b795|protocol/group/urltest_rr_shift_lx_test.go|M +2/−0|TestRRShift_lazyNodeClosesWithoutByte,TestRRShift_keyConfirmsPassedNodes|改 075250943|回归入口|
|430 f96d3b795|protocol/group/urltest_rr_suspect_lx_test.go|A +253/−0|TestRRSuspect_hungSlotSkipped,TestRRSuspect_longPollIdleAndBusy,TestRRVerdict_settlesAtOnceOutsideTheCheck,TestRRVerdict_silentHandsOverToTheCheck,TestRRVerdict_limits…|离 e137c5666|回归入口|
|430 f96d3b795|protocol/group/urltest_rr_track_lx_test.go|M +11/−8|TestRRTrack_waitingConnectionClosedByDeadVerdict,TestRRPending_freezeVoids,TestRRPending_deadDropsPending,TestRRTrack_delayMeasurementUnwatched|改 075250943|回归入口|
|430 f96d3b795|protocol/group/urltest_rr_udp_lx_test.go|M +6/−6|TestRRHang_skipsNodeProvedAlive,TestRRHang_skipsFreshHistory,TestRRHang_ownGap|改 075250943|回归入口|
|434 075250943|common/lxhandshake/handshake_test.go|M +30/−1|TestGuardCancelBeforeFinish|改 790e53bb4|回归入口|
|434 075250943|protocol/group/urltest_rr_firstbyte_lx_test.go|M +3/−3|TestRRFirstByte_success,TestRRFirstByte_copyReselectsPath,TestRRFirstByte_directNotWrappedInterruptWorks|改 1f960c2e9|回归入口|
|434 075250943|protocol/group/urltest_rr_heal_lx_test.go|M +0/−1|TestRRHeal_freshHistoryIsNoVerdict|改 9b5718a68|回归入口|
|434 075250943|protocol/group/urltest_rr_heal_probe_lx_test.go|M +2/−2|TestRRShift_connectionTestRecordsNothing_LX|改 1f960c2e9|回归入口|
|434 075250943|protocol/group/urltest_rr_review_round4_lx_test.go|A +269/−0|TestRRTrack_udpWaitNoSuspicion,TestRRVerdict_groupBudget,TestRRSuspect_deadSlotKeysStay,TestRRSuspect_detourFailureShiftsNothing,TestRRSuspect_skippedSlotLooked…|离 b9a26646f|回归入口|
|434 075250943|protocol/group/urltest_rr_shift_lx_test.go|M +14/−3|TestRRShift_networkGoneNoShiftByHistory|改 9b5718a68|回归入口|
|434 075250943|protocol/group/urltest_rr_shift_review_lx_test.go|M +1/−2|TestRRReview_readTimeoutIsNoOutcome,TestRRReview_freezeSinceStartNeedsProbe|离 b9a26646f|回归入口|
|434 075250943|protocol/group/urltest_rr_stand_lx_test.go|M +0/−1||离 2f9b99e8c|回归入口|
|434 075250943|protocol/group/urltest_rr_track_lx_test.go|M +14/−4|provedAny,TestRRTrack_udpFlowWaits|改 2f9b99e8c|回归入口|
|434 075250943|protocol/group/urltest_rr_udp_lx_test.go|M +3/−3|TestRRUDP_firstPacketConfirmsRetryNoShift,TestRRUDP_directLeafNotWrapped,TestRRUDP_copyReselectsReadPath|改 9b5718a68|回归入口|
|434 075250943|protocol/group/urltest_rr_udp_probe_lx_test.go|M +2/−2|TestRRUDP_connectionTestRetriesRecordsNothing_LX|同 6c1b8b3bc|回归入口|
|434 075250943|protocol/masque/dials_destination_lx_test.go|A +21/−0|TestDialsDestinationLx|改 6c1b8b3bc ≈2986ea388|回归入口|
|450 9b5718a68|protocol/group/urltest_rr_heal_lx_test.go|M +11/−4|TestRRHeal_deadNodeRetriedStruckReplaced,TestRRHeal_replacementProbesInParallel|改 e137c5666|回归入口|
|450 9b5718a68|protocol/group/urltest_rr_heal_review_lx_test.go|M +3/−3|TestRRHeal_controlsProbedLiveDespiteFreshHistory,TestRRHeal_retrySkipsNestedURLTest,TestRRHeal_networkChangeAbortsSearchAndRuns|改 e137c5666|回归入口|
|450 9b5718a68|protocol/group/urltest_rr_shift_lx_test.go|M +15/−2|releaseChan,DialContext|改 b9a26646f|回归入口|
|450 9b5718a68|protocol/group/urltest_rr_stall_lx_test.go|A +244/−0|TestRRSilence_decidedAtTheFailure,TestRRStall_networkBackFreezes,TestRRStall_oneNodeIsNoStall,TestRRBracket_lateControlStrikesNobody,TestRRBracket_deadPairStruckInOneCheck…|离 e137c5666|回归入口|
|450 9b5718a68|protocol/group/urltest_rr_udp_lx_test.go|M +3/−2|TestRRHang_ownGap,TestRRUDP_controlNeedsTCPOnly|改 e137c5666|回归入口|
|486 e137c5666|protocol/group/urltest_rr_heal_lx_test.go|M +2/−2|TestRRHeal_deadNodeRetriedStruckReplaced|改 2f9b99e8c|回归入口|
|486 e137c5666|protocol/group/urltest_rr_heal_review_lx_test.go|M +7/−0|TestRRHeal_failedRetryKeepsFirstPick|改 630d081a6|回归入口|
|486 e137c5666|protocol/group/urltest_rr_round5_lx_test.go|A +253/−0|TestRRSiteSilence_liveNodeUnderLoad,TestRRSiteSilence_idleNodeProbeAnswers,TestRRSiteSilence_noProofNoShift,TestRRSiteSilence_atTheEndOfTheWaitAndLateAnswer,TestRRSilence_stickySuspicion…|离 b9a26646f|回归入口|
|486 e137c5666|protocol/group/urltest_rr_stall_lx_test.go|M +3/−4|TestRRBracket_silentNodeAndProofDuringSecondProbe|离 b9a26646f|回归入口|
|486 e137c5666|protocol/group/urltest_rr_suspect_lx_test.go|M +4/−2|TestRRSuspect_longPollIdleAndBusy|离 b9a26646f|回归入口|
|486 e137c5666|protocol/group/urltest_rr_udp_lx_test.go|M +1/−1|TestRRUDP_controlNeedsTCPOnly|改 b8f59854c|回归入口|
|487 b9a26646f|protocol/group/urltest_rr_review_round4_lx_test.go|M +3/−2|suspectNow,TestRRTrack_udpWaitNoSuspicion|离 1f960c2e9|回归入口|
|487 b9a26646f|protocol/group/urltest_rr_round5_lx_test.go|M +19/−8|TestRRSiteSilence_noProofNoShift,TestRRSilence_stickySuspicion,TestRRFreeze_firstCheckAfterTheFreezeAtOnce,TestRRStall_provedNodeIsNoStall|离 b8f59854c|回归入口|
|487 b9a26646f|protocol/group/urltest_rr_round6_lx_test.go|A +198/−0|TestRREvent_connectionBeforeTheEventGivesNoVerdict,TestRRStall_foreignControlIsNoNetworkBack,TestRRBracket_slowNetworkStrikesDeadNode,TestRRBracket_poolOfOneOwnNetwork,TestRRSilence_noStickyMarkWhileFrozen…|离 b8f59854c|回归入口|
|487 b9a26646f|protocol/group/urltest_rr_shift_lx_test.go|M +9/−3|Type,pickAt,TestRRShift_frozenRecordsNothing|改 b8f59854c|回归入口|
|487 b9a26646f|protocol/group/urltest_rr_shift_review_lx_test.go|M +10/−3|TestRRReview_retryCancelledIsNoFailure,TestRRReview_freezeSinceStartNeedsProbe|离 b8f59854c|回归入口|
|487 b9a26646f|protocol/group/urltest_rr_stall_lx_test.go|M +25/−18|shortProbes,TestRRSilence_decidedAtTheFailure,TestRRStall_networkBackFreezes,TestRRBracket_lateControlStrikesNobody,TestRRBracket_silentNodeAndProofDuringSecondProbe|离 630d081a6|回归入口|
|487 b9a26646f|protocol/group/urltest_rr_suspect_lx_test.go|M +5/−4|TestRRSuspect_hungSlotSkipped,TestRRSuspect_longPollIdleAndBusy|离 1f960c2e9|回归入口|
|488 b8f59854c|protocol/group/urltest_rr_round5_lx_test.go|M +67/−21|TestRRSiteSilence_slowAnswerIsNoSilence|离 630d081a6|回归入口|
|488 b8f59854c|protocol/group/urltest_rr_round6_lx_test.go|M +2/−2|TestRRSiteSilence_confirmsNoFailure|离 2f9b99e8c|回归入口|
|488 b8f59854c|protocol/group/urltest_rr_round7_lx_test.go|A +131/−0|TestRRProxyFailure_noShiftButCount,TestRRProxyFailure_slotSuspectAtOnce,TestRRFill_deadStartingPoolFillsDuringTheRun,TestRRFill_healthyPoolUnchanged|离 630d081a6|回归入口|
|488 b8f59854c|protocol/group/urltest_rr_shift_lx_test.go|M +14/−3|DialContext,newShiftFixture,destinationRefused,TestRRShift_networkGoneNoShiftByHistory|改 2f9b99e8c|回归入口|
|488 b8f59854c|protocol/group/urltest_rr_shift_review_lx_test.go|M +3/−3|TestRRReview_freezeSinceStartNeedsProbe|离 2f9b99e8c|回归入口|
|488 b8f59854c|protocol/group/urltest_rr_udp_lx_test.go|M +2/−7|TestRRUDP_keyTableUntouched|改 1f960c2e9|回归入口|
|488 b8f59854c|protocol/http/destination_refused_lx_test.go|A +36/−0|TestLxDestinationRefused|改 2f9b99e8c|回归入口|
|488 b8f59854c|protocol/socks/destination_refused_lx_test.go|A +40/−0|TestLxDestinationRefused|改 2f9b99e8c|回归入口|
|490 2f9b99e8c|protocol/group/urltest_rr_heal_lx_test.go|M +10/−0|waitCheck|改 630d081a6|回归入口|
|490 2f9b99e8c|protocol/group/urltest_rr_round6_lx_test.go|M +5/−7|TestRREvent_connectionBeforeTheEventGivesNoVerdict,TestRRClockJump_sleepFreezes|离 630d081a6|回归入口|
|490 2f9b99e8c|protocol/group/urltest_rr_round8_lx_test.go|A +172/−0|TestRRBracket_poolOfOneFirstCandidateDead,TestRREvent_loneStuckNodeIsNoEvent,TestRRUDP_failedOpenNoTCPSuspicion,TestRRSilence_confirmCountsNothing,TestRRProxyFailure_detourMarkIsTheNodes…|离 630d081a6|回归入口|
|490 2f9b99e8c|protocol/group/urltest_rr_shift_lx_test.go|M +30/−7|DialContext,newShiftFixture,settleDeferred,TestRRShift_fullCircleMarksAddress,TestRRShift_networkGoneNoShiftByHistory|改 1f960c2e9|回归入口|
|490 2f9b99e8c|protocol/group/urltest_rr_shift_review_lx_test.go|M +1/−1|TestRRReview_countsRecheckPoolUnderLock|离 630d081a6|回归入口|
|490 2f9b99e8c|protocol/group/urltest_rr_stand_lx_test.go|M +1/−0|TestRRStand_proxyDialFailureSettledByByte|离 1f960c2e9|回归入口|
|490 2f9b99e8c|protocol/group/urltest_rr_status_lx_test.go|M +2/−2|TestRRStatus_poolAndHeal|改 630d081a6|回归入口|
|490 2f9b99e8c|protocol/group/urltest_rr_track_lx_test.go|M +1/−0|TestRRPending_quarantineWithoutProbes|改 630d081a6|回归入口|
|490 2f9b99e8c|protocol/http/destination_refused_lx_test.go|M +2/−2|TestLxDestinationRefused|同 6c1b8b3bc|回归入口|
|490 2f9b99e8c|protocol/socks/destination_refused_lx_test.go|M +5/−1|TestLxDestinationRefused|改 87903d9d1|回归入口|
|498 630d081a6|protocol/group/urltest_rr_epoch_lx_test.go|A +81/−0|TestRREpoch_C9_firstOutcomeAfterSleepIsAnEvent,TestRREpoch_I4_startedInTheFreezeGivesNothing,TestRREpoch_signalExtendsTheFreeze,TestRREpoch_C1_networkBackIsNoEvent|改 1f960c2e9|回归入口|
|498 630d081a6|protocol/group/urltest_rr_heal_lx_test.go|M +4/−8|TestRRHeal_tickDuringCheck,TestRRHeal_freeze,TestRRHeal_networkChangeFreezesWithoutRun|改 1f960c2e9|回归入口|
|498 630d081a6|protocol/group/urltest_rr_heal_review_lx_test.go|M +1/−1|TestRRHeal_marksMonotonic|改 1f960c2e9|回归入口|
|498 630d081a6|protocol/group/urltest_rr_round5_lx_test.go|M +6/−27|TestRRStall_provedNodeIsNoStall|离 1f960c2e9|回归入口|
|498 630d081a6|protocol/group/urltest_rr_round6_lx_test.go|M +1/−79|TestRREvent_connectionBeforeTheEventGivesNoVerdict,TestRRStall_foreignControlIsNoNetworkBack,TestRRSilence_noStickyMarkWhileFrozen|离 1f960c2e9|回归入口|
|498 630d081a6|protocol/group/urltest_rr_round7_lx_test.go|M +1/−1|TestRRProxyFailure_slotSuspectAtOnce|离 1f960c2e9|回归入口|
|498 630d081a6|protocol/group/urltest_rr_round8_lx_test.go|M +3/−33|TestRREvent_loneStuckNodeIsNoEvent|离 1f960c2e9|回归入口|
|498 630d081a6|protocol/group/urltest_rr_shift_review_lx_test.go|M +2/−3|TestRRReview_freezeSinceStartNeedsProbe|离 1f960c2e9|回归入口|
|498 630d081a6|protocol/group/urltest_rr_stall_lx_test.go|M +0/−87|TestRRStall_networkBackFreezes,TestRRStall_oneNodeIsNoStall|离 1f960c2e9|回归入口|
|498 630d081a6|protocol/group/urltest_rr_status_lx_test.go|M +1/−8|TestRRStatus_poolAndHeal|改 1f960c2e9|回归入口|
|498 630d081a6|protocol/group/urltest_rr_track_lx_test.go|M +1/−1|TestRRPending_freezeVoids|改 1f960c2e9|回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_algorithm_lx_test.go|A +536/−0|TestRRAlgo_C1_networkDownAndBack,TestRRAlgo_1_killedNodeStruckAndReplaced,TestRRAlgo_S1_noBypassBeforeTheLifeProbeFails,TestRRAlgo_3_hungNodeBypassedAndStruck,TestRRAlgo_liveNodeWithOneEOFIsNotStruck…|改 0fddeff77|回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_epoch_lx_test.go|M +1/−1|TestRREpoch_C1_networkBackIsNoEvent|改 0fddeff77|回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_firstbyte_lx_test.go|M +10/−10|TestRRFirstByte_success,TestRRFirstByte_silentClose|改 9f234a0b7|回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_heal_lx_test.go|M +48/−393|TestRRHeal_deadNodeRetriedStruckReplaced,TestRRHeal_refusedIsLikeTimeout,TestRRHeal_bothSilentThirdDecides,TestRRHeal_singleSlotPool,TestRRHeal_revivedNodeStaysOut…|改 0fddeff77|回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_heal_probe_lx_test.go|M +1/−1|TestRRShift_connectionTestRecordsNothing_LX|改 335089d57|回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_heal_review_lx_test.go|M +2/−109|TestRRHeal_controlsProbedLiveDespiteFreshHistory,TestRRHeal_strikeKeepsNewerHistory,TestRRHeal_networkChangeAbortsSearchAndRuns|改 335089d57|回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_review_round4_lx_test.go|D +0/−270|TestRRTrack_udpWaitNoSuspicion,TestRRVerdict_groupBudget,TestRRSuspect_deadSlotKeysStay,TestRRSuspect_detourFailureShiftsNothing,TestRRSuspect_skippedSlotLooked…|离 |回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_round5_lx_test.go|D +0/−289|TestRRSiteSilence_liveNodeUnderLoad,TestRRSiteSilence_idleNodeProbeAnswers,TestRRSiteSilence_slowAnswerIsNoSilence,TestRRSiteSilence_noProofNoShift,TestRRSiteSilence_atTheEndOfTheWaitAndLateAnswer…|离 |回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_round6_lx_test.go|D +0/−118|TestRRBracket_slowNetworkStrikesDeadNode,TestRRBracket_poolOfOneOwnNetwork,TestRRBracket_noThirdWhenNeighbourAnswered,TestRRClockJump_sleepFreezes,TestRRSiteSilence_confirmsNoFailure|离 |回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_round7_lx_test.go|D +0/−131|TestRRProxyFailure_noShiftButCount,TestRRProxyFailure_slotSuspectAtOnce,TestRRFill_deadStartingPoolFillsDuringTheRun,TestRRFill_healthyPoolUnchanged|离 |回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_round8_lx_test.go|D +0/−142|TestRRBracket_poolOfOneFirstCandidateDead,TestRRUDP_failedOpenNoTCPSuspicion,TestRRSilence_confirmCountsNothing,TestRRProxyFailure_detourMarkIsTheNodes,TestRRShift_creditOncePerKey…|离 |回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_shift_lx_test.go|M +20/−297|TestRRShift_aliveNodeShiftsKey,TestRRShift_retryFailsToo,TestRRShift_fullCircleMarksAddress,TestRRShift_lazyNodeClosesWithoutByte,TestRRShift_networkGoneNoShiftByHistory…|改 8ab84cbef|回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_shift_review_lx_test.go|D +0/−401|TestRRReview_readTimeoutIsNoOutcome,TestRRReview_retryCancelledIsNoFailure,TestRRReview_freezeSinceStartNeedsProbe,TestRRReview_passedNodeShiftsAgain,TestRRReview_departedNodesLeaveCircle…|离 |回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_skip_lx_test.go|M +2/−1|TestRRSkip_deadMemberKeptButSkipped|改 852e4eff7|回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_stall_lx_test.go|D +0/−163|TestRRSilence_decidedAtTheFailure,TestRRBracket_lateControlStrikesNobody,TestRRBracket_deadPairStruckInOneCheck,TestRRBracket_silentNodeAndProofDuringSecondProbe|离 |回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_stand_lx_test.go|D +0/−180|TestRRStand_killedRightAfterProbe,TestRRStand_proxyDialFailureSettledByByte,TestRRStand_cancelAfterWaitTriggersCheck,TestRRStand_ownCloseAfterWaitTriggersCheck,TestRRStand_ownNetworkLogNamesThird|离 |回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_status_lx_test.go|M +1/−1|TestRRStatus_poolAndHeal|改 8ab84cbef|回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_suspect_lx_test.go|D +0/−256|TestRRSuspect_hungSlotSkipped,TestRRSuspect_longPollIdleAndBusy,TestRRVerdict_settlesAtOnceOutsideTheCheck,TestRRVerdict_silentHandsOverToTheCheck,TestRRVerdict_limits…|离 |回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_track_lx_test.go|M +12/−272|TestRRTrack_ownNetworkCancelsNothing,TestRRTrack_halfCloseKeepsReason,TestRRPending_proofAfterFailureOnly,TestRRPending_freezeVoids,TestRRPending_deadDropsPending…|改 9f234a0b7|回归入口|
|499 1f960c2e9|protocol/group/urltest_rr_udp_lx_test.go|M +10/−275|TestRRUDP_openErrorRetriesAndStrikes,TestRRUDP_noAnswerIsOnlyAReason,TestRRUDP_noAnswerAliveNodeNothingChanges,TestRRUDP_interruptAndCloseNoReason,TestRRHang_silentStreamRate…|改 8ab84cbef|回归入口|
|502 8ab84cbef|protocol/group/urltest_rr_shift_lx_test.go|M +1/−1|dials|改 9f234a0b7|回归入口|
|502 8ab84cbef|protocol/group/urltest_rr_status_lx_test.go|M +1/−1|TestRRStatus_poolAndHeal|改 6c1b8b3bc|回归入口|
|502 8ab84cbef|protocol/group/urltest_rr_udp_lx_test.go|M +1/−1|TestRRUDP_keyTableUntouched|改 9f234a0b7|回归入口|
|504 0fddeff77|protocol/group/urltest_balance_ref_lx_test.go|A +38/−0|pick,stickyKey,hashKey|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|504 0fddeff77|protocol/group/urltest_rr_algorithm_lx_test.go|M +2/−2|TestRRAlgo_C1_networkDownAndBack,TestRRAlgo_D5_noControlNoVerdict|改 f965d6020|回归入口|
|504 0fddeff77|protocol/group/urltest_rr_epoch_lx_test.go|M +1/−1|TestRREpoch_C1_networkBackIsNoEvent|改 78eacdb71|回归入口|
|504 0fddeff77|protocol/group/urltest_rr_heal_lx_test.go|M +0/−17|TestRRHeal_nextLiveSlot|改 78eacdb71|回归入口|
|506 f965d6020|protocol/group/urltest_rr_algorithm_lx_test.go|M +1/−1|TestRRAlgo_S2_openTimeout|改 78eacdb71|回归入口|
|506 f965d6020|protocol/group/urltest_rr_coverage_lx_test.go|A +949/−0|TestRRCov_D1_answerSinceTheStartKeepsTheNode,TestRRCov_D1_newerHistoryKeepsTheNode,TestRRCov_D4_controlAfterSilentNoVerdict,TestRRCov_18_wholePoolStruckInOneCheck,TestRRCov_5_6_lateControl…|改 335089d57|回归入口|
|509 78eacdb71|protocol/group/urltest_rr_algorithm_lx_test.go|M +109/−0|TestRRAlgo_N0_retryInTheFreezeChangesNothing|改 335089d57|回归入口|
|509 78eacdb71|protocol/group/urltest_rr_epoch_lx_test.go|M +3/−3|TestRREpoch_C9_firstOutcomeAfterSleepIsAnEvent|改 9f234a0b7|回归入口|
|509 78eacdb71|protocol/group/urltest_rr_heal_lx_test.go|M +4/−3|TestRRHeal_tickDuringCheck,assertFrozen|改 335089d57|回归入口|
|516 87903d9d1|protocol/socks/destination_refused_lx_test.go|M +2/−1|TestLxDestinationRefused|同 6c1b8b3bc|回归入口|
|517 335089d57|protocol/group/urltest_rr_algorithm_lx_test.go|M +22/−4|TestRRAlgo_V5_emptySlotStartsTheCheck,TestRRAlgo_I9_emptySlotStartsOnlyTheSearch|改 16cec25fc|回归入口|
|517 335089d57|protocol/group/urltest_rr_coverage_lx_test.go|M +18/−17|TestRRCov_28_34_struckLiveNodeComesBackAsCandidate,TestRRCov_L3_oneCheckAndTheGap,TestRRCov_L3_lifeProbeLimits,TestRRCov_L3_oneKPerCheck,TestRRCov_K2_evictionAndErasure|改 16cec25fc|回归入口|
|517 335089d57|protocol/group/urltest_rr_heal_lx_test.go|M +4/−1|DialContext,TestRRHeal_tickDuringCheck|改 9f234a0b7|回归入口|
|517 335089d57|protocol/group/urltest_rr_heal_probe_lx_test.go|M +2/−2|TestRRTrack_connectionTestNotTracked_LX|改 9f234a0b7|回归入口|
|517 335089d57|protocol/group/urltest_rr_heal_review_lx_test.go|M +2/−2|TestRRHeal_marksMonotonic|改 9f234a0b7|回归入口|
|517 335089d57|protocol/group/urltest_rr_round9_lx_test.go|A +526/−0|TestRR9_W2_growsOnlyAfterALap,TestRR9_W3_resetByAnswerAndSignal,TestRR9_W5_oneExtraRoundPerPause,TestRR9_W4_lifeProbeWaitsForThePause,TestRR9_U1U2_capAndTurns…|改 16cec25fc|回归入口|
|520 852e4eff7|protocol/group/urltest_pool_health_lx_test.go|M +11/−10|〔略〕|改 9c82ca59e|回归入口|
|520 852e4eff7|protocol/group/urltest_rr_reserve_lx_test.go|A +67/−0|TestRRReserve_size,TestRRReserve_stopsAtPoolPlusReserve,TestRRReserve_fewLiveWalksToTheEnd,TestRRReserve_quarantinedNodeProbed|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|520 852e4eff7|protocol/group/urltest_rr_skip_lx_test.go|M +1/−1|TestRRSkip_deadMemberKeptButSkipped|改 e328009fc|回归入口|
|523 3701fdf29|protocol/masque/sniff_guard_lx_test.go|M +14/−5|TestAutoSilentH3LeavesPairForNextH3Leg|离 2986ea388|回归入口|
|524 6c10d4992|lxd/update_lowspace_test.go|M +6/−1|TestLowSpaceRollsBack|改 6c1b8b3bc|回归入口|
|526 4004c21f2|protocol/group/urltest_rr_review9_lx_test.go|A +67/−0|TestRRReview9_cancelledFlightNotJoined,TestRRReview9_cancelledDecisiveIsNoMiss|改 5cd4128f8|回归入口|
|527 5cd4128f8|protocol/group/urltest_rr_review9_lx_test.go|M +20/−0|TestRRReview9_decisiveBesideFirstProbe|改 6a90c6807|回归入口|
|528 6a90c6807|protocol/group/urltest_rr_review9_lx_test.go|M +29/−0|TestRRReview9_joinedGroupComparesClocks|改 f06c9cb5b|回归入口|
|529 f06c9cb5b|protocol/group/urltest_rr_review9_lx_test.go|M +30/−0|TestRRReview9_staleHistoryGoesByCursor|改 a9d1f8244|回归入口|
|530 a9d1f8244|protocol/group/urltest_rr_review9_lx_test.go|M +27/−0|TestRRReview9_searchLeavesManualTest|改 ca9535926|回归入口|
|531 ca9535926|protocol/group/urltest_rr_review9_lx_test.go|M +48/−0|TestRRReview9_searchUnderRunIsNoRound,TestRRReview9_noCandidateNoRound|改 16cec25fc|回归入口|
|532 16cec25fc|protocol/group/urltest_rr_algorithm_lx_test.go|M +19/−12|TestRRAlgo_19_cursorAndK|改 9f234a0b7|回归入口|
|532 16cec25fc|protocol/group/urltest_rr_coverage_lx_test.go|M +6/−4|TestRRCov_L3_lifeProbeLimits,TestRRCov_L3_oneKPerCheck|改 9f234a0b7|回归入口|
|532 16cec25fc|protocol/group/urltest_rr_review9_lx_test.go|M +55/−0|TestRRReview9_runKeepsStruckNodeOut,TestRRReview9_slotWithoutHistoryIsEmpty|改 87cb7c208|回归入口|
|532 16cec25fc|protocol/group/urltest_rr_round9_lx_test.go|M +8/−2|deadGroup,TestRR9_L3_fiveGroupsCoreBound|改 9f234a0b7|回归入口|
|533 87cb7c208|protocol/group/urltest_rr_review9_lx_test.go|M +33/−0|TestRRReview9_nestedRoundRobinRetriesOnce|改 6263bacc4|回归入口|
|534 6263bacc4|protocol/group/urltest_rr_review9_lx_test.go|M +25/−0|TestRRReview9_lateFirstPartKeepsItsBatch|改 9f234a0b7|回归入口|
|536 9f234a0b7|protocol/group/urltest_rr_algorithm_lx_test.go|M +14/−14|shortProbes,TestRRAlgo_S1_noBypassBeforeTheLifeProbeFails,TestRRAlgo_D5_noControlNoVerdict,TestRRAlgo_I9_emptySlotStartsOnlyTheSearch,TestRRAlgo_V9_udpWaitNoTCPBypass…|改 9c82ca59e|回归入口|
|536 9f234a0b7|protocol/group/urltest_rr_coverage_lx_test.go|M +8/−8|countsOf,TestRRCov_L3_oneCheckAndTheGap,TestRRCov_networkRunAbortsTheCheck,TestRRCov_bypassedSlotLooked|改 620ba03b9|回归入口|
|536 9f234a0b7|protocol/group/urltest_rr_epoch_lx_test.go|M +2/−2|TestRREpoch_C9_firstOutcomeAfterSleepIsAnEvent,TestRREpoch_I4_startedInTheFreezeGivesNothing|改 6c1b8b3bc|回归入口|
|536 9f234a0b7|protocol/group/urltest_rr_firstbyte_lx_test.go|M +3/−3|TestRRFirstByte_success,TestRRFirstByte_silentClose,TestRRFirstByte_directNotWrappedInterruptWorks|改 9c82ca59e|回归入口|
|536 9f234a0b7|protocol/group/urltest_rr_fixture_lx_test.go|A +52/−0|roundBusy,holdRound,tryHoldRound,dropRound,pauseEnd…|改 620ba03b9|回归入口|
|536 9f234a0b7|protocol/group/urltest_rr_heal_lx_test.go|M +5/−5|waitCheck,TestRRHeal_tickDuringCheck,assertFrozen,TestRRHeal_clientCancel|改 9c82ca59e|回归入口|
|536 9f234a0b7|protocol/group/urltest_rr_heal_probe_lx_test.go|M +1/−1|TestRRHeal_connectionTestRetriesWithoutCheck_LX|同 6c1b8b3bc|回归入口|
|536 9f234a0b7|protocol/group/urltest_rr_heal_review_lx_test.go|M +6/−6|TestRRHeal_failedRetryKeepsFirstPick|改 620ba03b9|回归入口|
|536 9f234a0b7|protocol/group/urltest_rr_review9_lx_test.go|M +15/−15|TestRRReview9_decisiveBesideFirstProbe,TestRRReview9_staleHistoryGoesByCursor,TestRRReview9_searchLeavesManualTest,TestRRReview9_searchUnderRunIsNoRound,TestRRReview9_noCandidateNoRound…|改 620ba03b9|回归入口|
|536 9f234a0b7|protocol/group/urltest_rr_round9_lx_test.go|M +22/−22|TestRR9_W2_growsOnlyAfterALap,TestRR9_W5_oneExtraRoundPerPause,TestRR9_W4_lifeProbeWaitsForThePause,virtualRounds,TestRR9_L3_poolOfThreeAllDead…|改 620ba03b9|回归入口|
|536 9f234a0b7|protocol/group/urltest_rr_rules_lx_test.go|A +208/−0|TestRRRun_seedPool,TestRRRun_tolerantPool,TestRRRun_manualRun,TestRRPause_extraRoundChecks,TestRRPause_extraRoundSearches…|改 620ba03b9|回归入口|
|536 9f234a0b7|protocol/group/urltest_rr_shift_lx_test.go|M +2/−2|TestRRShift_concurrent|改 e328009fc|回归入口|
|536 9f234a0b7|protocol/group/urltest_rr_track_lx_test.go|M +2/−2|TestRRTrack_hungDialCancelledByDeadVerdict,TestRRTrack_delayMeasurementUnwatched|改 e328009fc|回归入口|
|536 9f234a0b7|protocol/group/urltest_rr_udp_lx_test.go|M +1/−1|counts|改 6c1b8b3bc|回归入口|
|541 620ba03b9|protocol/group/urltest_rr_coverage_lx_test.go|M +7/−7|TestRRCov_28_34_struckLiveNodeComesBackAsCandidate|改 9c82ca59e|回归入口|
|541 620ba03b9|protocol/group/urltest_rr_fixture_lx_test.go|M +60/−14|roundBusy,holdRound,tryHoldRound,dropRound,pauseEnd…|改 6d368387c|回归入口|
|541 620ba03b9|protocol/group/urltest_rr_heal_review_lx_test.go|M +3/−3|TestRRHeal_marksMonotonic|改 6c1b8b3bc|回归入口|
|541 620ba03b9|protocol/group/urltest_rr_review9_lx_test.go|M +1/−1|TestRRReview9_searchUnderRunIsNoRound|改 551320f18|回归入口|
|541 620ba03b9|protocol/group/urltest_rr_round9_lx_test.go|M +17/−17|TestRR9_W2_growsOnlyAfterALap,TestRR9_W5_oneExtraRoundPerPause,virtualRounds|改 1a7379415|回归入口|
|541 620ba03b9|protocol/group/urltest_rr_rules_lx_test.go|M +3/−3|TestRRPause_extraRoundChecks,TestRRPause_extraRoundSearches,TestRRPause_extraRoundWaitsForAReason|改 cab8e7c7c|回归入口|
|543 551320f18|protocol/group/urltest_rr_review9_lx_test.go|M +2/−2|TestRRReview9_joinedGroupComparesClocks|改 841cb091d|回归入口|
|544 6d368387c|protocol/group/urltest_rr_fixture_lx_test.go|M +20/−0|setPollCount,rrQuarantine,rrStruck|改 c84c975a0|回归入口|
|546 e328009fc|protocol/group/urltest_rr_shift_lx_test.go|M +1/−1|BenchmarkRRPick|改 790e53bb4|回归入口|
|546 e328009fc|protocol/group/urltest_rr_skip_lx_test.go|M +19/−9|alive,slotAlive,rrOnPick,rrPoolLook,rrRunAnswer…|改 9c82ca59e|回归入口|
|546 e328009fc|protocol/group/urltest_rr_track_lx_test.go|M +1/−2|BenchmarkRRPickTracked|改 6c1b8b3bc|回归入口|
|550 c84c975a0|protocol/group/urltest_rr_fixture_lx_test.go|M +2/−2|pauseStep,setPauseStep|改 cab8e7c7c|回归入口|
|551 9c82ca59e|protocol/group/conntest_actual_lx_test.go|M +1/−1|TestBalancedPickRecordsActualNode_LX|改 6c1b8b3bc|回归入口|
|551 9c82ca59e|protocol/group/urltest_balance_lx_test.go|M +2/−2|TestURLTestModeReporting,TestPoolReferences|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|551 9c82ca59e|protocol/group/urltest_cancel_lx_test.go|M +2/−2|DialContext,newHangingGroup|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|551 9c82ca59e|protocol/group/urltest_failover_lx_test.go|M +1/−1|newFailoverTestGroup|离 eee84c384|回归入口|
|551 9c82ca59e|protocol/group/urltest_pool_health_lx_test.go|M +1/−1|newPoolTestGroup|改 eee84c384|回归入口|
|551 9c82ca59e|protocol/group/urltest_rr_algorithm_lx_test.go|M +1/−1|TestSiteOnOpen_destinationDialer|改 841cb091d|回归入口|
|551 9c82ca59e|protocol/group/urltest_rr_coverage_lx_test.go|M +1/−1|TestRRCov_outcomeClassesByPlatform|改 a8f41ba57|回归入口|
|551 9c82ca59e|protocol/group/urltest_rr_cycle_lx_test.go|M +1/−1|BenchmarkRRConnectionCycle|同 6c1b8b3bc|回归入口|
|551 9c82ca59e|protocol/group/urltest_rr_firstbyte_lx_test.go|M +3/−3|BenchmarkRRFirstByteCopy,BenchmarkRRFirstByteUpload|改 6c1b8b3bc|回归入口|
|551 9c82ca59e|protocol/group/urltest_rr_heal_lx_test.go|M +2/−3|newHealFixture|改 841cb091d|回归入口|
|551 9c82ca59e|protocol/group/urltest_rr_skip_lx_test.go|M +1/−1|TestRRSkip_deadMemberKeptButSkipped|改 6c1b8b3bc|回归入口|
|552 1a7379415|protocol/group/urltest_rr_round9_lx_test.go|M +31/−0|TestRR9_U_requestsKeepTheirOrder|改 cab8e7c7c|回归入口|
|553 841cb091d|protocol/group/urltest_rr_algorithm_lx_test.go|M +3/−0|TestRRAlgo_S2_openTimeout|改 6c1b8b3bc|回归入口|
|553 841cb091d|protocol/group/urltest_rr_heal_lx_test.go|M +77/−16|DialContext,newPipeServer,dial,Accept,Close…|改 6c1b8b3bc|回归入口|
|553 841cb091d|protocol/group/urltest_rr_review9_lx_test.go|M +12/−2|TestRRReview9_searchLeavesManualTest|改 b4f9fb3ee|回归入口|
|557 cab8e7c7c|protocol/group/urltest_rr_fixture_lx_test.go|M +9/−3|setPauseStep|改 62012bc0e|回归入口|
|557 cab8e7c7c|protocol/group/urltest_rr_round9_lx_test.go|M +4/−4|TestRR9_W5_oneExtraRoundPerPause,virtualRounds|改 b4f9fb3ee|回归入口|
|557 cab8e7c7c|protocol/group/urltest_rr_rules_lx_test.go|M +3/−3|TestRRPause_extraRoundChecks,TestRRPause_extraRoundSearches,TestRRPause_extraRoundWaitsForAReason|改 6c1b8b3bc|回归入口|
|558 b67f28b9c|protocol/group/urltest_rr_stand9_lx_test.go|A +145/−0|TestRRStand9_runLayoutKeepsMidRunFill,TestRRStand9_searchPickGivesNoExtraRound,TestRRStand9_pauseStepsWithSilentNetwork,TestRRStand9_bigGroupStepWaitsForTheLap,TestRRStand9_extraRoundOnlyAboveTheBase|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|560 803c73849|common/tlsfragment/conn_ackwait_budget_lx_test.go|A +63/−0|TestAckWaitBudgetLx|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|560 803c73849|common/tlsfragment/conn_ackwait_lx_test.go|A +80/−0|TestTLSFragmentAckWaitHonoursHandshakeContext|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|563 b4f9fb3ee|protocol/group/urltest_rr_review9_lx_test.go|M +7/−11|TestRRReview9_cancelledFlightNotJoined,TestRRReview9_lateFirstPartKeepsItsBatch|改 a8f41ba57|回归入口|
|563 b4f9fb3ee|protocol/group/urltest_rr_round9_lx_test.go|M +0/−1|TestRR9_U_requestsKeepTheirOrder|改 a8f41ba57|回归入口|
|564 a8f41ba57|protocol/group/urltest_rr_coverage_lx_test.go|M +1/−1|TestRRCov_networkRunAbortsTheCheck|改 ccab767cf|回归入口|
|564 a8f41ba57|protocol/group/urltest_rr_review9_lx_test.go|M +2/−2|TestRRReview9_decisiveBesideFirstProbe,TestRRReview9_slotWithoutHistoryIsEmpty|改 6c1b8b3bc|回归入口|
|564 a8f41ba57|protocol/group/urltest_rr_round9_lx_test.go|M +1/−1|TestRR9_L3_fiveGroupsCoreBound|改 6c1b8b3bc|回归入口|
|565 ccab767cf|protocol/group/urltest_rr_coverage_lx_test.go|M +19/−0|TestRRCov_Q2_medianWithoutNodeWithoutHistory|改 6c1b8b3bc|回归入口|
|569 18a8b124d|protocol/impair/bench_test.go|A +138/−0|cpuTime,reportCPU,ReadFrom,WriteTo,Close…|改 87fcebf7d ≈87fcebf7d|回归入口|
|569 18a8b124d|protocol/impair/export_test.go|A +10/−0|DownStats|改 87fcebf7d ≈87fcebf7d|回归入口|
|569 18a8b124d|protocol/impair/integration_test.go|A +584/−0|TestIntegrationUDPRate,TestIntegrationUDPDelayLossOutage,TestIntegrationTCP,TestIntegrationTCPOutageAndReset,TestIntegrationChains…|改 d6be74416|回归入口|
|569 18a8b124d|protocol/impair/model_test.go|A +377/−0|〔略〕|改 87fcebf7d ≈87fcebf7d|回归入口|
|573 d6be74416|protocol/impair/integration_test.go|M +28/−0|TestIntegrationTCPCloseFlushes|改 87fcebf7d|回归入口|
|576 87fcebf7d|protocol/impair/bench_test.go|A +138/−0|cpuTime,reportCPU,ReadFrom,WriteTo,Close…|改 da9d94a3b ≈18a8b124d|回归入口|
|576 87fcebf7d|protocol/impair/export_test.go|A +10/−0|DownStats|改 4f7a0274c ≈18a8b124d|回归入口|
|576 87fcebf7d|protocol/impair/integration_test.go|A +612/−0|TestIntegrationUDPRate,TestIntegrationUDPDelayLossOutage,TestIntegrationTCP,TestIntegrationTCPOutageAndReset,TestIntegrationChains…|改 c2ebcf2d0|回归入口|
|576 87fcebf7d|protocol/impair/model_test.go|A +377/−0|〔略〕|改 ea83ddf3e ≈18a8b124d|回归入口|
|578 c8e5ba830|protocol/impair/packet_test.go|A +86/−0|TestPacketBlockedCarrierIsolated|改 ea83ddf3e|回归入口|
|581 ea83ddf3e|protocol/impair/model_test.go|M +39/−0|TestEventLogs,TestStallLogs|改 c2ebcf2d0|回归入口|
|581 ea83ddf3e|protocol/impair/packet_test.go|M +30/−0|TestEventLoopLogsOnTime|改 da9d94a3b|回归入口|
|586 c2ebcf2d0|protocol/impair/integration_test.go|M +64/−3|TestIntegrationControl|改 4f7a0274c|回归入口|
|586 c2ebcf2d0|protocol/impair/model_test.go|M +130/−0|TestSetOnTopOfSchedule,TestReplaceScheduleRestoresConfig,TestReplaceScheduleFirstUseByData,TestResetNotLostByOutageCheck,TestReplaceScheduleReseeds|改 da9d94a3b|回归入口|
|587 e9000c491|daemon/started_service_impair_lx_test.go|A +115/−0|TestImpairCommands_LX|改 fea58b6e3|回归入口|
|591 4f7a0274c|protocol/impair/export_test.go|M +5/−0|DownStats,Stopped|同 6c1b8b3bc|回归入口|
|591 4f7a0274c|protocol/impair/integration_test.go|M +42/−0|TestIntegrationBoxCloseStopsImpair,TestIntegrationSilentOutageDialTimeout|改 da9d94a3b|回归入口|
|595 62012bc0e|protocol/group/urltest_rr_fixture_lx_test.go|M +6/−3|rrQuarantine|同 6c1b8b3bc|回归入口|
|595 62012bc0e|protocol/group/urltest_rr_run_lx_test.go|A +176/−0|TestRRRun_noAnswerChangesNothing,TestRRRun_manualNoAnswerChangesNothing,TestRRRun_outageAtRunStartKeepsPool,TestRRRun_struckBeforeRunIsCandidate,TestRRRun_layoutSkipsNodeStruckDuringRun…|改 4c10e841c|回归入口|
|597 4c10e841c|protocol/group/urltest_rr_run_lx_test.go|M +30/−0|TestRRRun_deadPoolOfOneReplaced,TestRRRun_deadPoolReplaced|改 831f88047|回归入口|
|602 da9d94a3b|protocol/impair/bench_test.go|M +4/−4|RemoteAddr,BenchmarkPacketUp,BenchmarkStreamUp,BenchmarkAdmitPacket|改 7705d3fee|回归入口|
|602 da9d94a3b|protocol/impair/control_test.go|A +318/−0|TestProfileTemplateAndSwitch,TestProfileErrors,TestSublinkPick,TestSublinkShareRepeats,TestSublinkSecondStage…|改 06e72bacd|回归入口|
|602 da9d94a3b|protocol/impair/integration_test.go|M +109/−27|TestIntegrationV2Config,TestIntegrationV2RejectsFlatKeys|改 06e72bacd|回归入口|
|602 da9d94a3b|protocol/impair/model_test.go|M +116/−108|〔略〕|改 9ee61e900|回归入口|
|602 da9d94a3b|protocol/impair/packet_test.go|M +6/−6|SetWriteDeadline,TestPacketBlockedCarrierIsolated,TestEventLoopLogsOnTime|改 6c1b8b3bc|回归入口|
|603 fea58b6e3|daemon/started_service_impair_lx_test.go|M +6/−6|ImpairSet,ImpairSchedule,TestImpairCommands_LX|同 6c1b8b3bc|回归入口|
|606 831f88047|protocol/group/urltest_rr_run_lx_test.go|M +38/−3|TestRRRun_manualNoAnswerChangesNothing,TestRRRun_networkRunNoAnswerChangesNothing,TestRRRun_manualNoAnswerErasesHistory|改 48d8ff8e7|回归入口|
|610 5195c7a4d|protocol/group/urltest_rr_unverified_lx_test.go|A +180/−0|TestRRUnverified_manualOutageKeepsSlots,TestRRUnverified_networkBackPoolKept,TestRRUnverified_deadNodeLosesSlot,TestRRUnverified_scheduledRunFirst,TestRRUnverified_fillSkipsUnverified…|改 87e3d8579|回归入口|
|611 87e3d8579|protocol/group/urltest_rr_unverified_lx_test.go|M +34/−0|TestRRUnverified_scheduledRunPoolBatchNoAnswer|改 6c1b8b3bc|回归入口|
|612 48d8ff8e7|protocol/group/urltest_rr_run_lx_test.go|M +44/−0|TestRRRun_noAnswerRestoresOnlyOwnErasure|改 eee84c384|回归入口|
|613 13614e70e|protocol/group/urltest_dial_history_lx_test.go|A +42/−0|TestDialHistory_nestedMemberErasesLeaf|改 eee84c384|回归入口|
|615 06e72bacd|protocol/impair/control_test.go|M +8/−6|TestProfileTemplateAndSwitch,TestScheduleRepeat,TestScheduleSublinks,TestEmptyRefused|改 9ee61e900|回归入口|
|615 06e72bacd|protocol/impair/integration_test.go|M +18/−5|TestIntegrationFalseSurvivesDecoder|同 6c1b8b3bc|回归入口|
|622 9ee61e900|protocol/impair/control_test.go|M +27/−4|TestResetCauseAndProfileOmitted|同 6c1b8b3bc|回归入口|
|622 9ee61e900|protocol/impair/model_test.go|M +2/−2|TestSchedule,TestStreamOutageWaits|同 6c1b8b3bc|回归入口|
|629 45103315e|protocol/group/selector_atomic_lx_test.go|A +121/−0|TestLxSelectorInvalidatesOnRealSwitchOnly,TestLxSelectorConcurrentSameTargetSwitchesOnce,TestLxSelectorConcurrentDifferentTargets|改 dba715e9f|回归入口|
|631 dba715e9f|protocol/group/selector_atomic_lx_test.go|M +2/−2|TestLxSelectorConcurrentSameTargetSwitchesOnce|改 6c1b8b3bc|回归入口|
|637 7705d3fee|protocol/impair/bench_cpu_other_test.go|A +9/−0|cpuTime|同 ed141c85f ≈6c1b8b3bc|回归入口|
|637 7705d3fee|protocol/impair/bench_cpu_unix_test.go|A +17/−0|cpuTime|同 ed141c85f ≈6c1b8b3bc|回归入口|
|637 7705d3fee|protocol/impair/bench_test.go|M +9/−11|cpuTime,BenchmarkPacketUp,BenchmarkStreamUp|同 ed141c85f ≈ed141c85f|回归入口|
|702 eee84c384|common/tls/sniff_guard_lx_test.go|M +2/−1|TestLxSniffGuardECHExchangeHidesAttempt|改 1831b0e29 ≈6c1b8b3bc|回归入口|
|702 eee84c384|dns/transport/fakeip/store_lx_test.go|M +9/−2|newLxTestStore,TestLxStoreReadsDoNotAllocate|改 1831b0e29 ≈6c1b8b3bc|回归入口|
|702 eee84c384|dns/transport/group/group_test.go|M +16/−4|newTestManager,startTestManager,TestManagerRejectsGroupCycle,TestManagerRejectsMissingMember,TestManagerRejectsLocalSourceMember…|改 1831b0e29 ≈6c1b8b3bc|回归入口|
|702 eee84c384|dns/transport/group/hosts_test.go|M +2/−2|TestHostsRealTransportThroughManager,TestManagerValidatesHostsMembers|同 1831b0e29 ≈6c1b8b3bc|回归入口|
|702 eee84c384|dns/transport/quic/http3_fresh_lx_test.go|M +13/−1|newDoH3TestServer,newDoH3TestTransport|同 1831b0e29 ≈6c1b8b3bc|回归入口|
|702 eee84c384|experimental/cachefile/release_lx_test.go|M +0/−10|TestReleaseFlushesPendingFakeIPMetadata|改 1831b0e29 ≈1831b0e29|回归入口|
|702 eee84c384|protocol/chain/chain_test.go|M +9/−3|newStand,chain|改 1831b0e29 ≈1831b0e29|回归入口|
|702 eee84c384|protocol/dns/handle_write_lock_lx_test.go|M +1/−1|ExchangeAsync|同 1831b0e29 ≈6c1b8b3bc|回归入口|
|702 eee84c384|protocol/group/conntest_lx_test.go|M +9/−4|TestProbeDialLeavesPenaltiesUntouched_LX|改 1831b0e29 ≈6c1b8b3bc|回归入口|
|702 eee84c384|protocol/group/urltest_dial_history_lx_test.go|M +1/−1|TestDialHistory_nestedMemberErasesLeaf|改 1831b0e29 ≈1831b0e29|回归入口|
|702 eee84c384|protocol/group/urltest_failover_lx_test.go|M +2/−2|tick|离 1831b0e29 ≈1831b0e29|回归入口|
|702 eee84c384|protocol/group/urltest_penalty_lx_test.go|M +4/−4|TestPenaltyFailoverDial,TestPenaltyFailoverDial_proxyRefused|改 1831b0e29 ≈1831b0e29|回归入口|
|702 eee84c384|protocol/group/urltest_pool_health_lx_test.go|M +1/−1|TestPerformUpdateCheck_firstSelectionInvalidates|改 1831b0e29 ≈1831b0e29|回归入口|
|702 eee84c384|protocol/group/urltest_rr_run_lx_test.go|M +7/−3|TestRRRun_layoutSkipsNodeStruckDuringRun|改 1831b0e29 ≈1831b0e29|回归入口|
|702 eee84c384|protocol/socks/handshake_timeout_lx_test.go|M +15/−30|TestLxSOCKSHandshakeDialerWithoutContextIsTransparent|改 1831b0e29 ≈1831b0e29|回归入口|
|702 eee84c384|route/dns_stream_write_lock_lx_test.go|M +3/−2|TestLxHijackDNSStreamSerializesResponseWrites|同 1831b0e29 ≈6c1b8b3bc|回归入口|
|702 eee84c384|route/reference_start_lx_test.go|M +10/−0|DefaultOptions,CertificateProviders,newReferenceTestContext|同 1831b0e29 ≈6c1b8b3bc|回归入口|
|702 eee84c384|service/oomkiller/runtime_limit_lx_test.go|M +23/−1|TestRuntimeLimitResetDue|改 1831b0e29 ≈6c1b8b3bc|回归入口|
|702 eee84c384|service/resolved/stream_write_lock_lx_test.go|M +3/−2|TestLxResolvedStreamSerializesResponseWrites|同 1831b0e29 ≈6c1b8b3bc|回归入口|
|702 eee84c384|transport/wireguard/awg_detour_clientbind_lx_test.go|M +4/−5|buildDevice|离 1831b0e29 ≈6c1b8b3bc|回归入口|
|702 eee84c384|transport/wireguard/client_bind_dial_timeout_lx_test.go|M +2/−2|TestConnectDialBounded|离 1831b0e29 ≈6c1b8b3bc|回归入口|
|702 eee84c384|transport/wireguard/handshake_burst_lx_test.go|M +29/−5|DialContext,ListenPacket,ReadFrom,WriteTo,Close…|改 1831b0e29 ≈6c1b8b3bc|回归入口|
|704 7cb0ec319|protocol/group/urltest_dial_reselect_lx_test.go|A +104/−0|TestDialDeadPathMovesSelectionWithoutInterrupt,TestDialDestinationRefusedReselectsAsUpstream,TestRoundRobinPerformUpdateCheckIsNoop|改 1831b0e29 ≈6c1b8b3bc|回归入口|
|704 7cb0ec319|route/conn_probe_urltest_lx_test.go|A +69/−0|TestLxFailedOpenOfProbeLeavesURLTestGroups|同 1831b0e29 ≈6c1b8b3bc|回归入口|
|709 1831b0e29|common/tls/sniff_guard_lx_test.go|M +2/−1|TestLxSniffGuardECHExchangeHidesAttempt|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|709 1831b0e29|dns/transport/fakeip/store_lx_test.go|M +9/−2|newLxTestStore,TestLxStoreReadsDoNotAllocate|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|709 1831b0e29|dns/transport/group/group_test.go|M +16/−4|newTestManager,startTestManager,TestManagerRejectsGroupCycle,TestManagerRejectsMissingMember,TestManagerRejectsLocalSourceMember…|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|709 1831b0e29|dns/transport/group/hosts_test.go|M +2/−2|TestHostsRealTransportThroughManager,TestManagerValidatesHostsMembers|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|709 1831b0e29|dns/transport/quic/http3_fresh_lx_test.go|M +13/−1|newDoH3TestServer,newDoH3TestTransport|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|709 1831b0e29|experimental/cachefile/release_lx_test.go|M +0/−10|TestReleaseFlushesPendingFakeIPMetadata|改 6c1b8b3bc ≈eee84c384|回归入口|
|709 1831b0e29|protocol/chain/chain_test.go|M +9/−3|newStand,chain|改 19b3bd497 ≈eee84c384|回归入口|
|709 1831b0e29|protocol/dns/handle_write_lock_lx_test.go|M +1/−1|ExchangeAsync|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|709 1831b0e29|protocol/group/conntest_lx_test.go|M +9/−4|TestProbeDialLeavesPenaltiesUntouched_LX|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|709 1831b0e29|protocol/group/urltest_dial_history_lx_test.go|M +1/−1|TestDialHistory_nestedMemberErasesLeaf|改 6c1b8b3bc ≈eee84c384|回归入口|
|709 1831b0e29|protocol/group/urltest_dial_reselect_lx_test.go|A +104/−0|TestDialDeadPathMovesSelectionWithoutInterrupt,TestDialDestinationRefusedReselectsAsUpstream,TestRoundRobinPerformUpdateCheckIsNoop|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|709 1831b0e29|protocol/group/urltest_failover_lx_test.go|M +2/−2|tick|离 6c1b8b3bc ≈eee84c384|回归入口|
|709 1831b0e29|protocol/group/urltest_penalty_lx_test.go|M +4/−4|TestPenaltyFailoverDial,TestPenaltyFailoverDial_proxyRefused|改 6c1b8b3bc ≈eee84c384|回归入口|
|709 1831b0e29|protocol/group/urltest_pool_health_lx_test.go|M +1/−1|TestPerformUpdateCheck_firstSelectionInvalidates|改 6c1b8b3bc ≈eee84c384|回归入口|
|709 1831b0e29|protocol/group/urltest_rr_run_lx_test.go|M +7/−3|TestRRRun_layoutSkipsNodeStruckDuringRun|改 6c1b8b3bc ≈eee84c384|回归入口|
|709 1831b0e29|protocol/socks/handshake_timeout_lx_test.go|M +15/−30|TestLxSOCKSHandshakeDialerWithoutContextIsTransparent|改 6c1b8b3bc ≈eee84c384|回归入口|
|709 1831b0e29|route/conn_probe_urltest_lx_test.go|A +69/−0|TestLxFailedOpenOfProbeLeavesURLTestGroups|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|709 1831b0e29|route/dns_stream_write_lock_lx_test.go|M +3/−2|TestLxHijackDNSStreamSerializesResponseWrites|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|709 1831b0e29|route/reference_start_lx_test.go|M +10/−0|DefaultOptions,CertificateProviders,newReferenceTestContext|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|709 1831b0e29|service/oomkiller/runtime_limit_lx_test.go|M +23/−1|TestRuntimeLimitResetDue|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|709 1831b0e29|service/resolved/stream_write_lock_lx_test.go|M +3/−2|TestLxResolvedStreamSerializesResponseWrites|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|709 1831b0e29|transport/wireguard/awg_detour_clientbind_lx_test.go|M +4/−5|buildDevice|离 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|709 1831b0e29|transport/wireguard/client_bind_dial_timeout_lx_test.go|M +2/−2|TestConnectDialBounded|离 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|709 1831b0e29|transport/wireguard/handshake_burst_lx_test.go|M +29/−5|DialContext,ListenPacket,ReadFrom,WriteTo,Close…|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|712 790e53bb4|common/lxhandshake/handshake_test.go|D +0/−153|TestErrTimeoutIsDeadlineExceeded,TestContextTimerStartsOnlyAfterDial,TestContextTimerReportsTimeout,TestGuard,TestGuardCancelBeforeFinish|改 f856abdae ≈f856abdae|回归入口|
|712 790e53bb4|protocol/group/urltest_rr_shift_lx_test.go|M +2/−3|DialContext|改 f856abdae ≈f856abdae|回归入口|
|712 790e53bb4|protocol/http/handshake_lx_test.go|M +23/−12|setHandshakeTimeout,TestLxHTTPConnectOutage,DialContext,TestLxHTTPConnectWatchdogRace|离 f856abdae ≈f856abdae|回归入口|
|712 790e53bb4|protocol/shadowtls/handshake_lx_test.go|D +0/−47|TestLxShadowTLSHandshakeBounded|离 f856abdae ≈f856abdae|回归入口|
|712 790e53bb4|transport/v2rayhttpupgrade/handshake_timeout_lx_test.go|M +12/−16|setHandshakeTimeout,silentAfterRequest,TestLxHTTPUpgradeSilentServerTimesOut,TestLxHTTPUpgradeCancelReturnsImmediately|同 f856abdae ≈f856abdae|回归入口|
|714 ed141c85f|protocol/impair/bench_cpu_other_test.go|A +9/−0|cpuTime|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|714 ed141c85f|protocol/impair/bench_cpu_unix_test.go|A +17/−0|cpuTime|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|714 ed141c85f|protocol/impair/bench_test.go|M +9/−11|cpuTime,BenchmarkPacketUp,BenchmarkStreamUp|同 6c1b8b3bc ≈7705d3fee|回归入口|
|718 f856abdae|common/lxhandshake/handshake_test.go|D +0/−153|TestErrTimeoutIsDeadlineExceeded,TestContextTimerStartsOnlyAfterDial,TestContextTimerReportsTimeout,TestGuard,TestGuardCancelBeforeFinish|改 01fec038c ≈790e53bb4|回归入口|
|718 f856abdae|protocol/group/urltest_rr_shift_lx_test.go|M +2/−3|DialContext|改 6c1b8b3bc ≈790e53bb4|回归入口|
|718 f856abdae|protocol/http/handshake_lx_test.go|M +23/−12|setHandshakeTimeout,TestLxHTTPConnectOutage,DialContext,TestLxHTTPConnectWatchdogRace|离 6c1b8b3bc ≈790e53bb4|回归入口|
|718 f856abdae|protocol/shadowtls/handshake_lx_test.go|D +0/−47|TestLxShadowTLSHandshakeBounded|离  ≈790e53bb4|回归入口|
|718 f856abdae|transport/v2rayhttpupgrade/handshake_timeout_lx_test.go|M +12/−16|setHandshakeTimeout,silentAfterRequest,TestLxHTTPUpgradeSilentServerTimesOut,TestLxHTTPUpgradeCancelReturnsImmediately|同 6c1b8b3bc ≈790e53bb4|回归入口|
|720 19b3bd497|box_lx_detour_test.go|A +295/−0|TestPrePassИ4EveryNode,TestPrePassТ1LxBox233,TestPrePassТ14RewriteThenAlign,TestPrePassР9ExpandedDetourAndExcept,TestPrePassР8UnknownExcept…|改 281815237|回归入口|
|720 19b3bd497|box_lx_mtu_test.go|M +5/−5|TestMTUAlignIssue37|改 afb5959ce ≈6c1b8b3bc|回归入口|
|720 19b3bd497|common/lxmtu/lxmtu_test.go|M +38/−10|TestResolverМ2ChainHop|改 afb5959ce ≈afb5959ce|回归入口|
|720 19b3bd497|daemon/started_service_config_lx_test.go|A +60/−0|TestOutboundConfigН3Н4Н5|同 afb5959ce ≈6c1b8b3bc|回归入口|
|720 19b3bd497|lx-test/chain/chain_e2e_lx_test.go|M +20/−34|TestChainEndToEndShadowsocksHops,TestChainRuntimeToggleEndToEnd|改 d9fc75468|回归入口|
|720 19b3bd497|option/lx_test.go|M +63/−42|TestLXMTUAlign,TestLXDetourР1toР7,TestLXDetourР8Errors|改 afb5959ce ≈6c1b8b3bc|回归入口|
|720 19b3bd497|protocol/chain/chain_test.go|M +476/−996|TestChainAllNodes,TestRewriteП1П6Hops,TestChainAllSelectorsSwitchAndEvict,TestRewriteП2П3Detour,TestChainLiveConnectionHoldsClone…|改 1087d5b4b|回归入口|
|721 569da02eb|common/tls/lx_detour_lx_test.go|A +178/−0|TestLxDetourС2FragmentDroppedInTunnel,TestLxDetourС2RecordFragmentKept,TestLxDetourС1NotCovered,TestLxDetourС3GuardWins,TestLxDetourSpoofAndKernel…|改 281815237|回归入口|
|722 281815237|box_lx_detour_test.go|M +12/−1|TestPrePassИ4EveryNode,TestPrePassН1Н2И4EveryNode,TestPrePassМ3Except|改 c9d11621f|回归入口|
|722 281815237|common/tls/lx_detour_lx_test.go|M +15/−2|TestLxDetourSpoofAndKernel,TestLxDetourС2С5SpoofAndKernel,TestLxDetourEngine,TestLxDetourС2С5Engine,TestLxDetourС4LoggedOncePerNode|改 dde80c745|回归入口|
|722 281815237|lx-test/chain/chain_wireguard_lx_test.go|A +141/−0|TestChainWireGuardOnPositionТ1|改 4e5b153bd|回归入口|
|723 4e5b153bd|lx-test/chain/chain_wireguard_lx_test.go|M +98/−0|TestChainGroupMeasuresChainPathКритерий1|改 dde80c745|回归入口|
|725 1087d5b4b|protocol/chain/chain_test.go|M +52/−5|TestRewriteК5LocalPorts,TestRewriteК5SocketFields|改 dde80c745|回归入口|
|729 dde80c745|common/tls/lx_detour_lx_test.go|M +21/−0|TestLxDetourС3ExplicitRecordFragmentStands|改 afb5959ce|回归入口|
|729 dde80c745|lx-test/chain/chain_strip_lx_test.go|A +121/−0|TestChainStripС2FragmentOnLiveNode|改 afb5959ce ≈6c1b8b3bc|回归入口|
|729 dde80c745|lx-test/chain/chain_wireguard_lx_test.go|M +3/−1|TestChainGroupMeasuresChainPathКритерий1|改 afb5959ce|回归入口|
|729 dde80c745|protocol/chain/chain_test.go|M +23/−0|TestHopWrapperKeepsKernelSocketVisible|改 c9d11621f|回归入口|
|730 c9d11621f|box_lx_detour_test.go|M +20/−0|TestPrePassК5аSocketFieldsWarnAndChange|改 7de41754b|回归入口|
|730 c9d11621f|protocol/chain/chain_test.go|M +25/−4|TestRewriteК5SocketFields,TestRewriteК5аSocketFieldsDropped|改 7de41754b|回归入口|
|731 7de41754b|box_lx_detour_test.go|M +46/−15|TestPrePassК5аSocketFieldsWarnAndChange,TestPrePassД1IgnoredUnderDetour,TestPrePassД3ReadByProtocol|改 cfa6f0454|回归入口|
|731 7de41754b|protocol/chain/chain_test.go|M +0/−52|TestRewriteК5аSocketFieldsDropped|改 cfa6f0454|回归入口|
|732 cfa6f0454|adapter/carrier_lx_test.go|M +1/−1|ResolveChainLeafRecords|同 afb5959ce ≈6c1b8b3bc|回归入口|
|732 cfa6f0454|box_lx_detour_test.go|M +4/−0|TestPrePassН1Н2И4EveryNode,TestPrePassТ1LxBox233|改 4b2089a24|回归入口|
|732 cfa6f0454|protocol/chain/chain_test.go|M +61/−5|TestHopХ8MarkDoesNotReachNodeDials,TestChainDialBeforeStart|改 ae746fcd4|回归入口|
|733 4b2089a24|box_lx_detour_test.go|M +11/−1|TestPrePassМ3Except,TestPrePassД1IgnoredUnderDetour|改 0366fde23|回归入口|
|734 ae746fcd4|protocol/chain/chain_test.go|M +21/−0|TestRewriteК2аNodeTwiceOnOneChain|改 02a61ee86|回归入口|
|735 02a61ee86|protocol/chain/chain_test.go|M +71/−18|TestRewriteК2аNodeTwiceOnOneChain,TestRewriteК1NoRings,TestRewriteК1WithoutRingsWorks|改 d9fc75468|回归入口|
|736 d9fc75468|lx-test/chain/chain_e2e_lx_test.go|M +25/−0|TestChainRingFailsAtUpstreamCheck|改 afb5959ce|回归入口|
|736 d9fc75468|protocol/chain/chain_test.go|M +51/−7|TestRewriteК6Cycle,TestRewriteК1RingThroughOwnDetour,TestRewriteК1NoRings,TestRewriteК1RingsStopAtUpstream,TestRewriteК1Conflicts|改 0366fde23|回归入口|
|737 0366fde23|box_lx_detour_test.go|M +32/−1|TestPrePassД3ImpairConnectTimeout,TestPrePassЛ3NestedGroupsWarned|改 afb5959ce|回归入口|
|737 0366fde23|protocol/chain/chain_test.go|M +35/−0|TestRewriteК1SharedEntry|改 afb5959ce|回归入口|
|738 afb5959ce|adapter/carrier_lx_test.go|M +1/−1|ResolveChainLeafRecords|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|738 afb5959ce|box_lx_detour_test.go|A +402/−0|TestPrePassН1Н2И4EveryNode,TestPrePassТ1LxBox233,TestPrePassТ14RewriteThenAlign,TestPrePassР9ExpandedDetourAndExcept,TestPrePassР8UnknownExcept…|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|738 afb5959ce|box_lx_mtu_test.go|M +5/−5|TestMTUAlignIssue37|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|738 afb5959ce|common/lxmtu/lxmtu_test.go|M +38/−10|TestResolverМ2ChainHop|改 6c1b8b3bc ≈19b3bd497|回归入口|
|738 afb5959ce|common/tls/lx_detour_lx_test.go|A +212/−0|TestLxDetourС2FragmentDroppedInTunnel,TestLxDetourС2RecordFragmentKept,TestLxDetourС1NotCovered,TestLxDetourС3GuardWins,TestLxDetourС3ExplicitRecordFragmentStands…|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|738 afb5959ce|daemon/started_service_config_lx_test.go|A +60/−0|TestOutboundConfigН3Н4Н5|同 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|738 afb5959ce|lx-test/chain/chain_e2e_lx_test.go|M +45/−34|TestChainRingFailsAtUpstreamCheck|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|738 afb5959ce|lx-test/chain/chain_strip_lx_test.go|A +121/−0|TestChainStripС2FragmentOnLiveNode|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|738 afb5959ce|lx-test/chain/chain_wireguard_lx_test.go|A +241/−0|TestChainWireGuardOnPositionТ1,TestChainGroupMeasuresChainPathКритерий1|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|738 afb5959ce|option/lx_test.go|M +63/−42|TestLXMTUAlign,TestLXDetourР1toР7,TestLXDetourР8Errors|改 6c1b8b3bc ≈6c1b8b3bc|回归入口|
|738 afb5959ce|protocol/chain/chain_test.go|M +706/−978|TestChainAllNodes,TestRewriteП1П6Hops,TestChainAllSelectorsSwitchAndEvict,TestRewriteП2П3Detour,TestChainLiveConnectionHoldsClone…|改 6c1b8b3bc|回归入口|
|742 6c1b8b3bc|adapter/carrier_lx_test.go|M +1/−1|ResolveChainLeafRecords|同  ≈afb5959ce|回归入口|
|742 6c1b8b3bc|box_lx_detour_test.go|A +402/−0|TestPrePassН1Н2И4EveryNode,TestPrePassТ1LxBox233,TestPrePassТ14RewriteThenAlign,TestPrePassР9ExpandedDetourAndExcept,TestPrePassР8UnknownExcept…|改 8bd6f31c8 ≈afb5959ce|回归入口|
|742 6c1b8b3bc|box_lx_mtu_test.go|M +5/−5|TestMTUAlignIssue37|改 edf482d61 ≈afb5959ce|回归入口|
|742 6c1b8b3bc|common/dialer/actual_lx_test.go|A +48/−0|TestLookupHidesActualCell_LX|同  ≈86cf40bc3|回归入口|
|742 6c1b8b3bc|common/lxdatagram/batch_linux_test.go|A +159/−0|TestBatchReadsSequenceIPv4,TestBatchReadsSequenceIPv6,TestBatchReadsTruncatesToBuffer,TestBatchReadsDeadline,TestBatchReadsLoneDatagramAfterIdle…|改 c00f82054 ≈ff50cf20d|回归入口|
|742 6c1b8b3bc|common/lxdatagram/batch_test.go|A +13/−0|TestBatchReadsKeepsNonKernelConn|同  ≈ff50cf20d|回归入口|
|742 6c1b8b3bc|common/lxmtu/lxmtu_test.go|M +38/−10|TestResolverМ2ChainHop|改 8bd6f31c8|回归入口|
|742 6c1b8b3bc|common/tls/lx_detour_lx_test.go|A +212/−0|TestLxDetourС2FragmentDroppedInTunnel,TestLxDetourС2RecordFragmentKept,TestLxDetourС1NotCovered,TestLxDetourС3GuardWins,TestLxDetourС3ExplicitRecordFragmentStands…|改 a9ed5b201 ≈afb5959ce|回归入口|
|742 6c1b8b3bc|common/tls/sniff_guard_lx_test.go|M +2/−1|TestLxSniffGuardECHExchangeHidesAttempt|改 a9ed5b201 ≈1831b0e29|回归入口|
|742 6c1b8b3bc|common/tlsfragment/conn_ackwait_budget_lx_test.go|A +63/−0|TestAckWaitBudgetLx|改 a9ed5b201 ≈803c73849|回归入口|
|742 6c1b8b3bc|common/tlsfragment/conn_ackwait_lx_test.go|A +80/−0|TestTLSFragmentAckWaitHonoursHandshakeContext|改 a9ed5b201 ≈803c73849|回归入口|
|742 6c1b8b3bc|common/trafficcontrol/tracker_actual_lx_test.go|A +177/−0|TestActualNodeTwoConnectionsTwoSlots_LX,TestActualNodeNestedGroups_LX,TestActualNodeSelectorUnchanged_LX,TestActualNodeConcurrentReaders_LX|同  ≈86cf40bc3|回归入口|
|742 6c1b8b3bc|daemon/started_service_actual_lx_test.go|A +169/−0|TestActualViewAnnouncedOnce_LX,TestActualViewRefreshCarriesTickDelta_LX|同 |回归入口|
|742 6c1b8b3bc|daemon/started_service_config_lx_test.go|A +60/−0|TestOutboundConfigН3Н4Н5|同  ≈afb5959ce|回归入口|
|742 6c1b8b3bc|daemon/started_service_impair_lx_test.go|A +115/−0|TestImpairCommands_LX|同 |回归入口|
|742 6c1b8b3bc|daemon/started_service_pool_lx_test.go|A +101/−0|TestGetPool_selfHealState_LX|同  ≈4f152445a|回归入口|
|742 6c1b8b3bc|dns/transport/fakeip/store_lx_test.go|M +9/−2|newLxTestStore,TestLxStoreReadsDoNotAllocate|改 a442b18ae ≈1831b0e29|回归入口|
|742 6c1b8b3bc|dns/transport/group/group_test.go|M +16/−4|newTestManager,startTestManager,TestManagerRejectsGroupCycle,TestManagerRejectsMissingMember,TestManagerRejectsLocalSourceMember…|改 f01f133bf ≈1831b0e29|回归入口|
|742 6c1b8b3bc|dns/transport/group/hosts_test.go|M +2/−2|TestHostsRealTransportThroughManager,TestManagerValidatesHostsMembers|同  ≈1831b0e29|回归入口|
|742 6c1b8b3bc|dns/transport/quic/http3_fresh_lx_test.go|M +13/−1|newDoH3TestServer,newDoH3TestTransport|同  ≈1831b0e29|回归入口|
|742 6c1b8b3bc|experimental/cachefile/release_lx_test.go|M +0/−23|TestReleaseFlushesPendingWrites|改 ac7720fcd|回归入口|
|742 6c1b8b3bc|lx-test/chain/chain_e2e_lx_test.go|M +45/−34|TestChainRingFailsAtUpstreamCheck|改 ea56f6e19 ≈afb5959ce|回归入口|
|742 6c1b8b3bc|lx-test/chain/chain_strip_lx_test.go|A +121/−0|TestChainStripС2FragmentOnLiveNode|改 a9ed5b201 ≈afb5959ce|回归入口|
|742 6c1b8b3bc|lx-test/chain/chain_wireguard_lx_test.go|A +241/−0|TestChainWireGuardOnPositionТ1,TestChainGroupMeasuresChainPathКритерий1|改 9de745a76 ≈afb5959ce|回归入口|
|742 6c1b8b3bc|lxd/update_lowspace_test.go|A +421/−0|TestLowSpaceUpdateSucceeds,TestLowSpaceForced,TestLowSpaceStageFailuresChangeNothing,TestLowSpaceDryRun,TestLowSpaceNewBinaryLargerThanOld…|改 9486f96af|回归入口|
|742 6c1b8b3bc|lxd/update_test.go|M +5/−2|env,TestUpdateKeepsUPXFlavour,TestUpdateRoomForTheNewBinary|改 281723d3a ≈a3ffdaa16|回归入口|
|742 6c1b8b3bc|option/lx_test.go|M +63/−42|TestLXMTUAlign,TestLXDetourР1toР7,TestLXDetourР8Errors|改 2986ea388 ≈afb5959ce|回归入口|
|742 6c1b8b3bc|protocol/chain/chain_test.go|M +708/−975|TestChainAllNodes,TestRewriteП1П6Hops,TestChainAllSelectorsSwitchAndEvict,TestRewriteП2П3Detour,TestChainLiveConnectionHoldsClone…|改 f06caca43|回归入口|
|742 6c1b8b3bc|protocol/dns/handle_write_lock_lx_test.go|M +1/−1|ExchangeAsync|同  ≈1831b0e29|回归入口|
|742 6c1b8b3bc|protocol/group/conntest_actual_lx_test.go|A +61/−0|TestBalancedPickRecordsActualNode_LX,TestLeastTestDialLeavesActualCellEmpty_LX|改 6a2f43614|回归入口|
|742 6c1b8b3bc|protocol/group/conntest_lx_test.go|M +9/−4|TestProbeDialLeavesPenaltiesUntouched_LX|改 53eb0cf5a ≈1831b0e29|回归入口|
|742 6c1b8b3bc|protocol/group/selector_atomic_lx_test.go|A +121/−0|TestLxSelectorInvalidatesOnRealSwitchOnly,TestLxSelectorConcurrentSameTargetSwitchesOnce,TestLxSelectorConcurrentDifferentTargets|改 e58fda600|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_balance_lx_test.go|M +2/−2|TestURLTestModeReporting,TestPoolReferences|改 53eb0cf5a ≈9c82ca59e|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_balance_ref_lx_test.go|A +38/−0|pick,stickyKey,hashKey|改 d14f5adcd ≈0fddeff77|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_cancel_lx_test.go|M +2/−2|DialContext,newHangingGroup|同  ≈9c82ca59e|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_dial_history_lx_test.go|A +42/−0|TestDialHistory_nestedMemberErasesLeaf|改 c227f1e86|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_dial_reselect_lx_test.go|A +104/−0|TestDialDeadPathMovesSelectionWithoutInterrupt,TestDialDestinationRefusedReselectsAsUpstream,TestRoundRobinPerformUpdateCheckIsNoop|改 c227f1e86 ≈1831b0e29|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_failover_lx_test.go|M +3/−3|newFailoverTestGroup,tick|离 7929087ae|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_penalty_lx_test.go|M +123/−33|TestPenaltySiteOnOpen,TestPenaltyFailoverDial_proxyRefused|改 53eb0cf5a|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_pool_health_lx_test.go|M +13/−12|〔略〕|同 |回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_algorithm_lx_test.go|A +673/−0|TestRRAlgo_C1_networkDownAndBack,TestRRAlgo_1_killedNodeStruckAndReplaced,TestRRAlgo_S1_noBypassBeforeTheLifeProbeFails,TestRRAlgo_3_hungNodeBypassedAndStruck,TestRRAlgo_liveNodeWithOneEOFIsNotStruck…|改 592f734e6|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_coverage_lx_test.go|A +971/−0|TestRRCov_D1_answerSinceTheStartKeepsTheNode,TestRRCov_D1_newerHistoryKeepsTheNode,TestRRCov_D4_controlAfterSilentNoVerdict,TestRRCov_18_wholePoolStruckInOneCheck,TestRRCov_5_6_lateControl…|改 96e3ad129|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_cycle_lx_test.go|A +137/−0|TestRRCycle_wrapperAllocatesOnce|同 |回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_epoch_lx_test.go|A +81/−0|TestRREpoch_C9_firstOutcomeAfterSleepIsAnEvent,TestRREpoch_I4_startedInTheFreezeGivesNothing,TestRREpoch_signalExtendsTheFreeze,TestRREpoch_C1_networkBackIsNoEvent|改 592f734e6|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_firstbyte_lx_test.go|A +538/−0|TestRRFirstByte_success,TestRRFirstByte_silentClose,TestRRFirstByte_copyReselectsPath,TestRRFirstByte_directReadAfterFirstByte,TestRRFirstByte_writeHandshake…|改 592f734e6|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_fixture_lx_test.go|A +127/−0|roundBusy,holdRound,tryHoldRound,dropRound,pauseEnd…|同 |回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_heal_lx_test.go|A +485/−0|TestRRHeal_tickDuringCheck,TestRRHeal_networkChangeFreezesWithoutRun,TestRRHeal_clientCancel,TestRRHeal_nestedGroups,TestRRHeal_replaceSlot|改 592f734e6|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_heal_probe_lx_test.go|A +107/−0|TestRRHeal_connectionTestRetriesWithoutCheck_LX,TestRRShift_connectionTestRecordsNothing_LX,TestRRTrack_connectionTestNotTracked_LX|同 |回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_heal_review_lx_test.go|A +136/−0|TestRRHeal_retrySkipsNestedURLTest,TestRRHeal_failedRetryKeepsFirstPick,TestRRHeal_marksMonotonic|改 592f734e6|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_reserve_lx_test.go|A +67/−0|TestRRReserve_size,TestRRReserve_stopsAtPoolPlusReserve,TestRRReserve_fewLiveWalksToTheEnd,TestRRReserve_quarantinedNodeProbed|同  ≈852e4eff7|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_review9_lx_test.go|A +340/−0|TestRRReview9_cancelledFlightNotJoined,TestRRReview9_cancelledDecisiveIsNoMiss,TestRRReview9_decisiveBesideFirstProbe,TestRRReview9_joinedGroupComparesClocks,TestRRReview9_staleHistoryGoesByCursor…|改 592f734e6|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_round9_lx_test.go|A +562/−0|TestRR9_W2_growsOnlyAfterALap,TestRR9_W3_resetByAnswerAndSignal,TestRR9_W5_oneExtraRoundPerPause,TestRR9_W4_lifeProbeWaitsForThePause,TestRR9_U_requestsKeepTheirOrder…|改 592f734e6|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_rules_lx_test.go|A +208/−0|TestRRRun_seedPool,TestRRRun_tolerantPool,TestRRRun_manualRun,TestRRPause_extraRoundChecks,TestRRPause_extraRoundSearches…|改 592f734e6|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_run_lx_test.go|A +289/−0|TestRRRun_noAnswerChangesNothing,TestRRRun_networkRunNoAnswerChangesNothing,TestRRRun_manualNoAnswerErasesHistory,TestRRRun_outageAtRunStartKeepsPool,TestRRRun_deadPoolOfOneReplaced…|改 592f734e6|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_shift_lx_test.go|A +458/−0|TestRRShift_ipWithoutDomain,TestRRShift_tableBounded,TestRRShift_noStickinessNoShift,TestRRShift_quarantine,TestRRShift_equalFailuresNoQuarantine…|改 96e3ad129|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_skip_lx_test.go|M +25/−13|alive,slotAlive,rrOnPick,rrPoolLook,rrRunAnswer…|改 592f734e6|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_stand9_lx_test.go|A +145/−0|TestRRStand9_runLayoutKeepsMidRunFill,TestRRStand9_searchPickGivesNoExtraRound,TestRRStand9_pauseStepsWithSilentNetwork,TestRRStand9_bigGroupStepWaitsForTheLap,TestRRStand9_extraRoundOnlyAboveTheBase|改 592f734e6 ≈b67f28b9c|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_status_lx_test.go|A +94/−0|TestRRStatus_poolAndHeal,TestRRStatus_notRoundRobin|改 592f734e6|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_track_lx_test.go|A +389/−0|TestRRTrack_hungDialCancelledByDeadVerdict,TestRRTrack_waitingConnectionClosedByDeadVerdict,TestRRTrack_followsNode,TestRRTrack_udpFlowWaits,TestRRTrack_pickAllocatesNothing…|改 96e3ad129|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_udp_lx_test.go|A +649/−0|TestRRUDP_poolSkipsDeadAndQuarantined,TestRRUDP_retrySkipsSlotWithoutUDP,TestRRUDP_clientCancelNoRetry,TestRRUDP_firstPacketConfirmsRetryNoShift,TestRRUDP_keyTableUntouched…|改 96e3ad129|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_udp_probe_lx_test.go|A +57/−0|TestRRUDP_connectionTestRetriesRecordsNothing_LX|同 |回归入口|
|742 6c1b8b3bc|protocol/group/urltest_rr_unverified_lx_test.go|A +214/−0|TestRRUnverified_manualOutageKeepsSlots,TestRRUnverified_networkBackPoolKept,TestRRUnverified_deadNodeLosesSlot,TestRRUnverified_scheduledRunFirst,TestRRUnverified_scheduledRunPoolBatchNoAnswer…|改 747f73a93|回归入口|
|742 6c1b8b3bc|protocol/group/urltest_tick_lx_test.go|M +30/−3|TestTick_runEndMonotonic|改 7929087ae ≈c8d291e28|回归入口|
|742 6c1b8b3bc|protocol/http/destination_refused_lx_test.go|A +36/−0|TestLxDestinationRefused|同 |回归入口|
|742 6c1b8b3bc|protocol/http/handshake_lx_test.go|A +353/−0|TestLxHTTPConnectOutage,TestLxHTTPConnectWatchdogRace|离 96e3ad129|回归入口|
|742 6c1b8b3bc|protocol/impair/bench_cpu_other_test.go|A +9/−0|cpuTime|同  ≈ed141c85f|回归入口|
|742 6c1b8b3bc|protocol/impair/bench_cpu_unix_test.go|A +17/−0|cpuTime|同  ≈ed141c85f|回归入口|
|742 6c1b8b3bc|protocol/impair/bench_test.go|A +136/−0|reportCPU,ReadFrom,WriteTo,Close,LocalAddr…|同 |回归入口|
|742 6c1b8b3bc|protocol/impair/control_test.go|A +343/−0|TestProfileTemplateAndSwitch,TestProfileErrors,TestSublinkPick,TestSublinkShareRepeats,TestSublinkSecondStage…|同 |回归入口|
|742 6c1b8b3bc|protocol/impair/export_test.go|A +15/−0|DownStats,Stopped|同 |回归入口|
|742 6c1b8b3bc|protocol/impair/integration_test.go|A +810/−0|TestIntegrationUDPRate,TestIntegrationUDPDelayLossOutage,TestIntegrationTCP,TestIntegrationTCPOutageAndReset,TestIntegrationChains…|同 |回归入口|
|742 6c1b8b3bc|protocol/impair/model_test.go|A +554/−0|〔略〕|同 |回归入口|
|742 6c1b8b3bc|protocol/impair/packet_test.go|A +116/−0|TestPacketBlockedCarrierIsolated,TestEventLoopLogsOnTime|改 6dfb89563|回归入口|
|742 6c1b8b3bc|protocol/masque/dials_destination_lx_test.go|A +21/−0|TestDialsDestinationLx|改 e58fda600 ≈2986ea388|回归入口|
|742 6c1b8b3bc|protocol/socks/destination_refused_lx_test.go|A +45/−0|TestLxDestinationRefused|同 |回归入口|
|742 6c1b8b3bc|protocol/socks/handshake_timeout_lx_test.go|A +242/−0|TestLxSOCKSHandshakeSilentServerTimesOut,TestLxSOCKSHandshakeCancelReturnsImmediately,TestLxSOCKSHandshakeEarlierContextDeadlineWins,TestLxSOCKSHandshakeSuccessKeepsTunnel|改 01fec038c|回归入口|
|742 6c1b8b3bc|route/conn_halfclose_lx_test.go|A +66/−0|TestLxClientFinished_onlyOnWritePath|同  ≈d93e70439|回归入口|
|742 6c1b8b3bc|route/conn_probe_urltest_lx_test.go|A +69/−0|TestLxFailedOpenOfProbeLeavesURLTestGroups|同  ≈1831b0e29|回归入口|
|742 6c1b8b3bc|route/dns_stream_write_lock_lx_test.go|M +3/−2|TestLxHijackDNSStreamSerializesResponseWrites|同  ≈1831b0e29|回归入口|
|742 6c1b8b3bc|route/reference_start_lx_test.go|M +10/−0|DefaultOptions,CertificateProviders,newReferenceTestContext|同  ≈1831b0e29|回归入口|
|742 6c1b8b3bc|service/oomkiller/runtime_limit_lx_test.go|M +23/−1|TestRuntimeLimitResetDue|改 9419bace3 ≈1831b0e29|回归入口|
|742 6c1b8b3bc|service/resolved/stream_write_lock_lx_test.go|M +3/−2|TestLxResolvedStreamSerializesResponseWrites|同  ≈1831b0e29|回归入口|
|742 6c1b8b3bc|transport/masque/connectip/read_queued_lx_test.go|A +106/−0|TestReadQueuedPacket|离 8bd6f31c8 ≈ff50cf20d|回归入口|
|742 6c1b8b3bc|transport/v2rayhttpupgrade/handshake_timeout_lx_test.go|A +155/−0|TestLxHTTPUpgradeSilentServerTimesOut,TestLxHTTPUpgradeCancelReturnsImmediately,TestLxHTTPUpgradeSuccessKeepsTunnel|同 |回归入口|
|742 6c1b8b3bc|transport/wireguard/awg_detour_clientbind_lx_test.go|M +4/−5|buildDevice|离 c2b9ebd5d ≈1831b0e29|回归入口|
|742 6c1b8b3bc|transport/wireguard/client_bind_dial_timeout_lx_test.go|M +2/−2|TestConnectDialBounded|离 b7cc4b827 ≈1831b0e29|回归入口|
|742 6c1b8b3bc|transport/wireguard/endpoint_close_race_lx_test.go|A +108/−0|TestCloseRace_tunDeviceAgainstDial,TestCloseRace_deviceAndAllowedIPsAgainstTeardown,TestCloseRace_attachReturnAgainstRebuild|离 019ba97d6 ≈d4174b199|回归入口|
|742 6c1b8b3bc|transport/wireguard/handshake_burst_lx_test.go|M +29/−5|DialContext,ListenPacket,ReadFrom,WriteTo,Close…|改 b7cc4b827 ≈1831b0e29|回归入口|
|743 89d75780a|common/httpclient/apple_transport_darwin_test.go|M +2/−2|TestNewAppleSessionConfig|改 b47e01092 ≈9855469ef|回归入口|
|744 8a1da2acd|common/srs/compat_test.go|M +2/−2|TestPrefixCompat|改 54e70efc5 ≈071056b98|回归入口|
|746 54e70efc5|common/srs/compat_test.go|M +7/−9|oldReadIPSet,TestIPSetCompat|同 f2a06f9e4 ≈9018ba8aa|回归入口|
|746 54e70efc5|common/srs/mmap_test.go|A +80/−0|TestMmapMatchesSource|改 5d57fee00 ≈9018ba8aa|回归入口|
|746 54e70efc5|route/rule/rule_set_update_validation_test.go|M +7/−2|〔略〕|同 726fda60f ≈9018ba8aa|回归入口|
|751 5335d4d98|common/process/socket_diag_linux_test.go|M +2/−2|TestLinuxSearcherFindProcessInfo|改 5b8f8b7ec ≈c896a3dfa|回归入口|
|754 d319942c0|test/endpoint_udp_nat_test.go|M +11/−6|TestOpenConnectEndpointUDPNATDataPlane,testEndpointUDPNATDataPlane,writeEndpointUDPPacket,endpointUDPPacketBuffer|改 77a05b927 ≈ea1d4fbac|回归入口|
|754 d319942c0|test/go.mod|M +51/−49|v0.61.0-sing → v0.9.0-beta. → v0.0.0-20260 → v0.7.0-beta. → v0.61.0-sing → v0.9.5-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.8.12-0.20 → v0.9.4-0.202 → v1.11.1 → v1.12.0 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../sing-t → ../../tailsc|改 bddbd4c94 ≈f312124af|回归入口|
|754 d319942c0|test/go.sum|M +90/−96||改 bddbd4c94 ≈f312124af|回归入口|
|754 d319942c0|test/openconnect_test.go|M +7/−0|TestOpenConnectDockerInterop,openConnectInstanceOptions|改 f19d29f65 ≈ea1d4fbac|回归入口|
|754 d319942c0|test/wireguard_test.go|A +161/−0|TestWireGuardEndpointDataPlane|改 f19d29f65 ≈ea1d4fbac|回归入口|
|755 bddbd4c94|test/go.mod|M +4/−6|v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → ../../tailsc|改 ab24eae21 ≈d9e9e216f|回归入口|
|755 bddbd4c94|test/go.sum|M +6/−4||改 d2467461b ≈d9e9e216f|回归入口|
|755 bddbd4c94|test/tailcat_test.go|A +288/−0|TestTailcat|改 9355cdcad ≈0dc59c075|回归入口|
|756 ab24eae21|test/go.mod|M +1/−1|v0.9.4-0.202 → v0.9.4-0.202|改 d2467461b ≈89f45b9c9|回归入口|
|761 d2467461b|test/clash_test.go|M +4/−3|testLargeDataWithPacketConnSize|改 a7a422513 ≈736f6d227|回归入口|
|761 d2467461b|test/go.mod|M +3/−3|v0.9.5-0.202 → v0.9.6-0.202 → v0.9.4-0.202 → v0.9.6-0.202 → indirect → indirect|改 e3a18e5c7 ≈868bd4428|回归入口|
|761 d2467461b|test/go.sum|M +4/−4||改 e3a18e5c7 ≈868bd4428|回归入口|
|761 d2467461b|test/http_forward_test.go|A +526/−0|TestHTTPForwardKeepAlive,TestHTTPForwardChunked,TestHTTPForwardEarlyHints,TestHTTPForwardWebSocket,TestHTTPForwardConnect…|改 a7a422513 ≈736f6d227|回归入口|
|761 d2467461b|test/http_h2_test.go|A +635/−0|TestHTTPInboundHTTP2,TestHTTPOutboundHTTP2,TestHTTPSelfTLS,TestHTTPForwardEarlyResponse,TestHTTPInboundHTTP2Cleartext…|改 a7a422513 ≈736f6d227|回归入口|
|761 d2467461b|test/http_h3_test.go|A +373/−0|TestHTTPInboundHTTP3,TestHTTPInboundConnectUDPHTTP3,TestHTTPOutboundHTTP3,TestHTTPOutboundHTTP3Fallback,TestHTTPOutboundHTTP3NoFallback…|改 a7a422513 ≈736f6d227|回归入口|
|761 d2467461b|test/http_json_test.go|A +56/−0|TestHTTPJSONConfig|同 a7a422513 ≈736f6d227|回归入口|
|761 d2467461b|test/http_udp_test.go|A +371/−0|TestHTTPInboundConnectUDP,TestHTTPInboundConnectUDPHTTP2,TestHTTPOutboundUDP,TestHTTPOutboundUDPHTTP2,TestHTTPOutboundUDPIPv6Path…|改 baef0da9c ≈736f6d227|回归入口|
|761 d2467461b|test/wrapper_test.go|M +2/−2|TestOptionsWrapper|同 a7a422513 ≈736f6d227|回归入口|
|763 77a05b927|test/endpoint_udp_nat_test.go|M +24/−80|TestOpenVPNEndpointUDPNATDataPlane,TestOpenConnectEndpointUDPNATDataPlane,TestEndpointDeviceUDPNATDataPlane|改 f19d29f65 ≈93ac25d89|回归入口|
|763 77a05b927|test/masque_test.go|A +287/−0|TestMASQUESelfToSelf,TestMASQUEVersionFallback,TestMASQUEAdvertiseRoutes,TestMASQUENoRoute,TestMASQUEPacketTooBig…|改 d1990e920 ≈93ac25d89|回归入口|
|764 b47e01092|common/httpclient/apple_transport_darwin_test.go|M +77/−21|TestAppleTransportVerifyPublicKeySHA256,TestAppleTransportVerifyPinnedCertificate,TestAppleTransportPinnedCertificate|改 1368245f2 ≈74dfc6182|回归入口|
|764 b47e01092|common/tls/pinned_certificate_test.go|A +175/−0|TestClientCertificateSHA256,TestServerClientCertificateSHA256|同 ece76e0cb ≈d1979042c|回归入口|
|764 b47e01092|common/tls/windows_client_test.go|M +38/−0|TestWindowsClientHandshakeHonorsCertificatePinSuccess,TestWindowsClientHandshakeHonorsCertificatePinFailure|改 ece76e0cb ≈d1979042c|回归入口|
|765 baef0da9c|test/http_udp_test.go|M +0/−35|TestHTTPInboundConnectUDPHTTP2|改 a7a422513 ≈fdbdb5cad|回归入口|
|768 5d57fee00|common/srs/mmap_test.go|M +7/−2|TestMmapMatchesSource|改 a92ac5c13 ≈83780b4a1|回归入口|
|768 5d57fee00|route/rule/rule_set_semantics_test.go|M +10/−2|addOtherItem,addDestinationRegexItem,addDestinationPortRangeItem,parsePrefixables|改 a92ac5c13 ≈83780b4a1|回归入口|
|772 e3a18e5c7|test/go.mod|M +9/−9|v1.8.14 → v0.9.6-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.9.6-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.9.6-0.202 → v1.102.1-sin → v0.9.6-0.202 → v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 89fc8ed2f ≈65ac37e8f|回归入口|
|772 e3a18e5c7|test/go.sum|M +14/−14||改 89fc8ed2f ≈65ac37e8f|回归入口|
|780 89fc8ed2f|test/go.mod|M +47/−49|v0.61.0-sing → v0.9.6-0.202 → v0.0.0-20260 → v0.7.1-0.202 → v0.2.8 → v0.2.1 → v0.9.6-0.202 → v1.102.1-sin → v0.61.0-sing → v0.9.7-0.202 → v0.1.1-0.202 → v0.7.2-0.202 → v0.2.9-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../sing-t|改 b9fe68f6c ≈a5e93eda4|回归入口|
|780 89fc8ed2f|test/go.sum|M +94/−92||改 b9fe68f6c ≈a5e93eda4|回归入口|
|806 e58fda600|protocol/group/selector_atomic_lx_test.go|M +19/−10|Load,InvalidateReachability,newSelectorWithInvalidator|同 |回归入口|
|806 e58fda600|protocol/masque/dials_destination_lx_test.go|D +0/−21|TestDialsDestinationLx|改 2986ea388|回归入口|
|806 e58fda600|transport/http/tunnel_lx_test.go|M +2/−0|OpenTunnel,CloseIdleConnections|离 a14fccf20|回归入口|
|807 96e3ad129|protocol/group/urltest_rr_coverage_lx_test.go|M +1/−1|TestRRCov_stickyHashIsHashOfStickyKey|改 592f734e6|回归入口|
|807 96e3ad129|protocol/group/urltest_rr_shift_lx_test.go|M +3/−3|keyOn,TestRRShift_concurrent,BenchmarkRRPick|改 592f734e6|回归入口|
|807 96e3ad129|protocol/group/urltest_rr_track_lx_test.go|M +1/−1|BenchmarkRRPickTracked|改 592f734e6|回归入口|
|807 96e3ad129|protocol/group/urltest_rr_udp_lx_test.go|M +1/−1|keyOn|改 37e4e7e4e|回归入口|
|807 96e3ad129|protocol/http/handshake_lx_test.go|D +0/−353|TestLxHTTPConnectOutage,TestLxHTTPConnectWatchdogRace|离 01fec038c|回归入口|
|807 96e3ad129|route/reference_lx_test.go|M +2/−1|References,runReferenceUpdate|改 ea56f6e19|回归入口|
|808 2986ea388|option/lx_test.go|M +24/−5|TestMASQUEIdleTimeoutZeroIsAValue|改 c2b9ebd5d|回归入口|
|808 2986ea388|option/masque_client_lx_test.go|A +75/−0|TestMASQUEClientLXOptions,TestMASQUEClientLXOptionsMarshalOmitsEmpty,TestMASQUEClientLXOptionsUnknownKey|改 da1fd5502|回归入口|
|808 2986ea388|option/masque_lx_test.go|D +0/−75|TestMASQUEClientLXOptions,TestMASQUEClientLXOptionsMarshalOmitsEmpty,TestMASQUEClientLXOptionsUnknownKey|离 |回归入口|
|808 2986ea388|protocol/masque/auto_h2_recover_lx_test.go|A +123/−0|TestAutoRememberedH2FailureTriesH3,TestAutoRememberedH2FailureForgetsOnTotalFailure,TestAutoRememberedH2FailureWaitsForSlowH3,TestAutoRememberedH2KeptOnCallerCancellation,TestFixedH2NeverTriesH3|离 8bd6f31c8|回归入口|
|808 2986ea388|protocol/masque/auto_memory_lx_test.go|A +133/−0|TestAutoFirstH2WinIsRememberedBriefly,TestAutoH2WindowClimbsLadderAndResets,TestAutoH2WindowOffWhenUnwired,TestAutoH2LadderIsSane|离 8bd6f31c8|回归入口|
|808 2986ea388|protocol/masque/auto_vhttp_lx_test.go|A +567/−0|TestEffectiveNetworkStartsWithH3,TestEffectiveNetworkHonoursConfiguredWhenNotAuto,TestRememberNetworkSticks,TestRememberNetworkIsRaceFree,TestAutoTimeoutConstantIsSane…|离 8bd6f31c8|回归入口|
|808 2986ea388|protocol/masque/close_wedge_lx_test.go|A +267/−0|TestH3DialReturnsWhenDetourConnLacksReadDeadline,TestCloseDoesNotWaitForDialInFlight,TestSessionBuiltAfterCloseIsTornDown|离 8bd6f31c8|回归入口|
|808 2986ea388|protocol/masque/conntest_lx_test.go|A +125/−0|TestConnTestAuth_status,TestConnTestQUIC,TestConnTestTunnelReused,TestConnTestNoTraceLx|离 8bd6f31c8|回归入口|
|808 2986ea388|protocol/masque/device_lx_test.go|A +123/−0|TestTunnelDeviceCarriesPacketsBothWays|离 73feb6bdb|回归入口|
|808 2986ea388|protocol/masque/dials_destination_lx_test.go|A +21/−0|TestDialsDestinationLx|改 a0bbe8439 ≈6c1b8b3bc|回归入口|
|808 2986ea388|protocol/masque/h2_tls_client_lx_test.go|A +169/−0|TestH2TLSClientKeepsPinning,TestH2TLSClientPinningRejectsOtherKey,TestH2TLSClientSkipCertVerify,TestH2TLSClientEmptyServerName|离 9233ff46a|回归入口|
|808 2986ea388|protocol/masque/idle_default_lx_test.go|A +78/−0|TestIdleWindowPriority,TestNewOutboundIdleTimeoutFromContext|离 8bd6f31c8|回归入口|
|808 2986ea388|protocol/masque/legacy_options_lx_test.go|A +134/−0|TestResolveLegacySNI,TestResolveLegacyBools,TestResolveLegacyFallbackDelay,TestResolveLegacyAllocatesTLS,TestResolveLegacyNoReportWithoutLegacy|离 9233ff46a|回归入口|
|808 2986ea388|protocol/masque/lifecycle_test.go|A +85/−0|TestTeardownGenerationGuard,TestTeardownIdempotent,TestClosePreventsNewSession|离 8bd6f31c8|回归入口|
|808 2986ea388|protocol/masque/outbound_test.go|A +88/−0|TestParsePrefixes,TestParseECKeys|离 2deb1ce1d|回归入口|
|808 2986ea388|protocol/masque/outer_packet_size_lx_test.go|A +61/−0|TestOuterInitialPacketSize,TestNewOutboundInitialPacketSizeFromMTU|离 8bd6f31c8|回归入口|
|808 2986ea388|protocol/masque/oversize_datagram_lx_test.go|A +111/−0|TestH3DialSurvivesOversizeDatagramThroughDetour|离 8bd6f31c8|回归入口|
|808 2986ea388|protocol/masque/pump_fatal_lx_test.go|A +77/−0|TestPumpFatalLogsOnLiveCtxOnly,TestPumpFromTunnelWarnsOnceAndTearsDown|离 8bd6f31c8|回归入口|
|808 2986ea388|protocol/masque/sniff_guard_lx_test.go|A +167/−0|TestAutoH3FastFailureRetriedBeforeFallback,TestAutoSilentH3LeavesPairForNextH3Leg,TestAutoLegsWithoutGuard|离 8246715b8|回归入口|
|808 2986ea388|protocol/masque/standard_uri_lx_test.go|A +81/−0|TestLxMASQUEStandardWithoutURIIsOneError,TestLxMASQUEStandardH2StillRejectedWhenURIIsSet,TestLxMASQUECloudflareNeedsNoURI|离 8bd6f31c8|回归入口|
|808 2986ea388|transport/masque/client_h2_test.go|A +83/−0|TestH2ReassemblyAcrossDataFrames,TestH2NonZeroCapsuleSkipped|离 8bd6f31c8|回归入口|
|808 2986ea388|transport/masque/connectip/capsule_test.go|A +120/−0|TestRouteAdvertisementRoundTrip,TestAddressAssignRoundTrip,TestIPv4Checksum,TestIPv4ChecksumWithOptions|离 8bd6f31c8|回归入口|
|808 2986ea388|transport/masque/connectip/icmp_mtu_lx_test.go|A +183/−0|TestICMPAdvertisedMTU,TestWritePacketTooBigAdvertisesBudget|离 8bd6f31c8|回归入口|
|808 2986ea388|transport/masque/hang_lx_test.go|A +155/−0|TestH2CloseDoesNotWaitForStuckWriter,TestH2CloseSendsResetWhenIdle,TestReadResponseHonoursContext,TestReadResponseReleasesStreamOnSuccess|离 8bd6f31c8|回归入口|
|808 2986ea388|transport/masque/idle_timeout_lx_test.go|A +67/−0|TestIdleTimeoutSurvivesWrapping,TestIdleTimeoutMessageKeepsCause,TestNonIdleErrorIsNotClaimedAsTimeout|改 8bd6f31c8|回归入口|
|808 2986ea388|transport/masque/profile_test.go|A +108/−0|TestParseProfile,TestPrepareTLSConfigPinning,TestVerifyPinnedCert|离 8bd6f31c8|回归入口|
|810 67b767dc4|test/masque_lx_test.go|A +64/−0|TestMASQUEOptionDecode|离 8bd6f31c8|回归入口|
|811 73feb6bdb|protocol/masque/device_lx_test.go|M +32/−0|TestTunnelDeviceCloseDuringRead|离 c2b9ebd5d|回归入口|
|813 9de745a76|lx-test/chain/chain_wireguard_lx_test.go|M +4/−4|TestChainWireGuardOnPositionТ1,TestChainGroupMeasuresChainPathКритерий1|改 d13306733|回归入口|
|815 edf482d61|box_lx_mtu_test.go|M +1/−0|mtuTestContext|改 8bd6f31c8|回归入口|
|820 b9fe68f6c|test/go.mod|M +71/−71|1.25.5 → 1.26.11 → v0.61.0-sing → v0.9.7-0.202 → v0.1.1-0.202 → v0.7.2-0.202 → v0.61.0-sing → v0.9.7-0.202 → v0.1.1-0.202 → v0.7.2-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → v1.102.1-sin → v0.2.2-0.202 → v0.9.7-0.202 → v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 bc83649e7|回归入口|
|820 b9fe68f6c|test/go.sum|M +146/−150||改 bc83649e7|回归入口|
|821 a92ac5c13|common/srs/mmap_test.go|M +4/−5|TestMmapMatchesSource|同 c2b9ebd5d ≈4890364d6|回归入口|
|821 a92ac5c13|route/rule/rule_set_semantics_test.go|M +1/−1|addDestinationPortRangeItem|同 c2b9ebd5d ≈4890364d6|回归入口|
|825 bc83649e7|test/go.mod|M +5/−5|v0.61.0-sing → v0.66.0-sing → v0.7.2-0.202 → v0.7.2-0.202 → v0.9.7-0.202 → v0.9.7-0.202 → v1.12.0 → v1.12.1|改 f6cc046fa|回归入口|
|825 bc83649e7|test/go.sum|M +10/−16||改 f6cc046fa|回归入口|
|826 f6cc046fa|test/go.mod|M +25/−23|v1.8.14 → v1.8.15 → v1.102.1-sin → v1.106.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 c2b9ebd5d|回归入口|
|826 f6cc046fa|test/go.sum|M +58/−55||改 c2b9ebd5d|回归入口|
|828 c2b9ebd5d|common/srs/mmap_test.go|M +4/−5|TestMmapMatchesSource|同 726fda60f ≈4890364d6|回归入口|
|828 c2b9ebd5d|option/lx_test.go|M +15/−12|TestLXBlockParsesEveryKey,TestLXBlockValidation,TestLXWGIdleResolvesAsFlat,TestLXWGBuffers|改 b77aa8c97|回归入口|
|828 c2b9ebd5d|protocol/masque/device_lx_test.go|M +2/−1|TestTunnelDeviceCarriesPacketsBothWays|离 8bd6f31c8|回归入口|
|828 c2b9ebd5d|protocol/wireguard/endpoint_lazy_lx_test.go|M +1/−1|Read|改 b21ad4407|回归入口|
|828 c2b9ebd5d|route/rule/rule_set_semantics_test.go|M +1/−1|addDestinationPortRangeItem|同 7f20e104e ≈4890364d6|回归入口|
|828 c2b9ebd5d|test/go.mod|M +96/−94|1.25.5 → 1.26.11 → v1.8.14 → v1.8.15 → v0.61.0-sing → v0.9.7-0.202 → v0.1.1-0.202 → v0.7.2-0.202 → v0.66.0-sing → v0.9.7-0.202 → v0.1.1-0.202 → v0.7.2-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → v1.102.1-sin → v0.2.2-0.202 → v0.9.7-0.202 → v1.106.1-sin → v1.12.0 → v1.12.1 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 4840891bb|回归入口|
|828 c2b9ebd5d|test/go.sum|M +204/−211||改 4840891bb|回归入口|
|828 c2b9ebd5d|transport/wireguard/awg_detour_clientbind_lx_test.go|M +2/−3|newChannelTUN,Read|离 b7cc4b827|回归入口|
|828 c2b9ebd5d|transport/wireguard/client_bind_reserved_lx_test.go|D +0/−67|TestClientBindHasReserved,TestClientBindReceiveKeepsMagic|离 cdf64db90|回归入口|
|828 c2b9ebd5d|transport/wireguard/endpoint_lazy_lx_test.go|M +2/−2|newFakeDevice,Read,TestLazyEndpoint_placeholderDeviceSafe|离 a9ed5b201|回归入口|
|829 b77aa8c97|option/lx_test.go|M +4/−4|TestLXCanonicalForm,TestLXWGBuffers|改 9718dff8b|回归入口|
|829 b77aa8c97|transport/wireguard/tuning_lx_test.go|M +0/−34|TestTuneStandardBindReadCount|离 b7cc4b827|回归入口|
|831 7ea64e642|transport/http/forward_watch_lx_test.go|A +162/−0|TestLXForwardClientGoneClosesUpstream,TestLXForwardKeepAlive,TestLXForwardPipelining,TestLXForwardNoDeadlines|改 144a7a983|回归入口|
|832 9718dff8b|option/lx_test.go|M +1/−1|TestLXBlockEmptyEqualsAbsent|改 8bd6f31c8|回归入口|
|835 5b2f91a2f|experimental/libbox/command_client_impair_lx_test.go|A +93/−0|TestCommandClientImpair_LX,TestImpairShape_LX|改 f680c3857 ≈f680c3857|回归入口|
|837 f680c3857|experimental/libbox/command_client_impair_lx_test.go|A +93/−0|TestCommandClientImpair_LX,TestImpairShape_LX|改 a9ed5b201 ≈5b2f91a2f|回归入口|
|847 37e4e7e4e|common/lxtrace/trace_lx_test.go|M +16/−0|TestRootCauseSkipsRecoveredFailure|改 82c4194a0 ≈82c4194a0|回归入口|
|847 37e4e7e4e|protocol/group/urltest_rr_udp_lx_test.go|M +3/−0|checkStarted|改 592f734e6|回归入口|
|848 592f734e6|protocol/group/urltest_rr_algorithm_lx_test.go|M +12/−12|TestRRAlgo_S1_noBypassBeforeTheLifeProbeFails,TestRRAlgo_26_localOnlyRetries,watchedOn,TestRRAlgo_31_Q1closeWithoutCode,TestRRAlgo_12_silentCountsShiftsAndIsTakenBack…|改 c227f1e86|回归入口|
|848 592f734e6|protocol/group/urltest_rr_coverage_lx_test.go|M +25/−25|TestRRCov_D1_answerSinceTheStartKeepsTheNode,TestRRCov_28_34_struckLiveNodeComesBackAsCandidate,TestRRCov_retryPrefersSlotWithoutSuspicion,TestRRCov_bypassedSlotLooked,TestRRCov_signOnDetourShiftsNothing…|改 747f73a93|回归入口|
|848 592f734e6|protocol/group/urltest_rr_epoch_lx_test.go|M +4/−4|TestRREpoch_C9_firstOutcomeAfterSleepIsAnEvent,TestRREpoch_I4_startedInTheFreezeGivesNothing,TestRREpoch_C1_networkBackIsNoEvent|同 82c4194a0 ≈82c4194a0|回归入口|
|848 592f734e6|protocol/group/urltest_rr_firstbyte_lx_test.go|M +3/−3|watched,BenchmarkRRFirstByteCopy,BenchmarkRRFirstByteUpload|同 82c4194a0 ≈82c4194a0|回归入口|
|848 592f734e6|protocol/group/urltest_rr_heal_lx_test.go|M +6/−6|newHealFixture,fresh,TestRRHeal_networkChangeFreezesWithoutRun,TestRRHeal_nestedGroups|改 82c4194a0 ≈82c4194a0|回归入口|
|848 592f734e6|protocol/group/urltest_rr_heal_review_lx_test.go|M +3/−3|TestRRHeal_marksMonotonic|同 82c4194a0 ≈82c4194a0|回归入口|
|848 592f734e6|protocol/group/urltest_rr_review9_lx_test.go|M +14/−14|TestRRReview9_cancelledFlightNotJoined,TestRRReview9_joinedGroupComparesClocks,TestRRReview9_searchUnderRunIsNoRound,TestRRReview9_noCandidateNoRound,TestRRReview9_runKeepsStruckNodeOut…|同 82c4194a0 ≈82c4194a0|回归入口|
|848 592f734e6|protocol/group/urltest_rr_round9_lx_test.go|M +16/−16|TestRR9_W3_resetByAnswerAndSignal,TestRR9_W4_lifeProbeWaitsForThePause,TestRR9_U3_oneProbePerNode,TestRR9_clientFinishedIsCancel,TestRR9_onlyTheOuterGroupRetries…|改 82c4194a0 ≈82c4194a0|回归入口|
|848 592f734e6|protocol/group/urltest_rr_rules_lx_test.go|M +11/−11|TestRRRun_seedPool,TestRRRun_manualRun,TestRRPause_extraRoundChecks,TestRRPause_extraRoundSearches,TestRRPause_extraRoundWaitsForAReason…|同 82c4194a0 ≈82c4194a0|回归入口|
|848 592f734e6|protocol/group/urltest_rr_run_lx_test.go|M +2/−2|TestRRRun_layoutSkipsNodeStruckDuringRun,TestRRRun_searchPollsLiveHistoryFirst|改 82c4194a0 ≈82c4194a0|回归入口|
|848 592f734e6|protocol/group/urltest_rr_shift_lx_test.go|M +5/−5|TestRRShift_quarantine,TestRRShift_equalFailuresNoQuarantine,TestRRShift_countersHalve|改 82c4194a0 ≈82c4194a0|回归入口|
|848 592f734e6|protocol/group/urltest_rr_skip_lx_test.go|M +1/−1|TestRRSkip_deadMemberKeptButSkipped|同 82c4194a0 ≈82c4194a0|回归入口|
|848 592f734e6|protocol/group/urltest_rr_stand9_lx_test.go|M +5/−5|TestRRStand9_searchPickGivesNoExtraRound,TestRRStand9_extraRoundOnlyAboveTheBase|同 82c4194a0 ≈82c4194a0|回归入口|
|848 592f734e6|protocol/group/urltest_rr_status_lx_test.go|M +2/−3|TestRRStatus_poolAndHeal|同 82c4194a0 ≈82c4194a0|回归入口|
|848 592f734e6|protocol/group/urltest_rr_track_lx_test.go|M +12/−12|TestRRTrack_waitingConnectionClosedByDeadVerdict,TestRRTrack_followsNode,TestRRTrack_udpFlowWaits,TestRRTrack_pickAllocatesNothing,BenchmarkRRPickTracked…|改 82c4194a0 ≈82c4194a0|回归入口|
|848 592f734e6|protocol/group/urltest_rr_udp_lx_test.go|M +4/−4|TestRRUDP_connectedFlow,TestRRUDP_copyReselectsReadPath,TestRRUDP_writePathAfterFirstPacket,TestRRUDP_failedWriteIsNotSent|改 82c4194a0|回归入口|
|849 fcbaded12|daemon/export_lx_test.go|A +8/−0|libbox|改 1c0c76d75|回归入口|
|849 fcbaded12|daemon/format_snapshot_lx_test.go|A +66/−0|TestFormatConfigMatchesRunningConfig_LX,TestFormatConfigInvalidLXBlock_LX|改 82c4194a0 ≈82c4194a0|回归入口|
|855 3fbd6463b|daemon/started_service_rule_hits_lx_test.go|A +241/−0|TestRuleHits_P7_ZerosListed_LX,TestRuleHits_P3_PreMatchVerdict_LX,TestRuleHits_P1_MainMatchCountsOnce_LX,TestRuleHits_P5_ConnectionTestNotCounted_LX,TestRuleHits_P4_DNSRule_LX|改 d7b6db35e|回归入口|
|855 3fbd6463b|dns/rule_hits_lx_test.go|A +74/−0|TestRuleHits_P4_WalkCountsOnce_LX,TestRuleHits_P4_ArmedCountsOnMatch_LX,TestRuleHits_P5_TraceNotCounted_LX|改 d7b6db35e|回归入口|
|855 3fbd6463b|route/rule_hits_lx_test.go|A +107/−0|TestRuleHits_NoAllocation_LX,TestRuleHits_P3_PreMatchVerdicts_LX|改 d7b6db35e|回归入口|
|855 3fbd6463b|route/rule_hits_stub_lx_test.go|A +22/−0|TestRuleHits_StubCountsNothing_LX|改 d7b6db35e|回归入口|
|860 479ebbce0|daemon/response_headers_lx_test.go|A +212/−0|〔略〕|改 a056c511a|回归入口|
|861 a056c511a|daemon/response_headers_lx_test.go|M +9/−9|TestResponseHeaderPairs_OrderAndRepeats_LX|同 82c4194a0|回归入口|
|861 a056c511a|〔略〕|A +103/−0|TestGetURLResultFromGRPC_Headers_LX,TestConnectionTestResultFromGRPC_Headers_LX,TestGetURLHeadersGomobileSignatures_LX|改 82c4194a0 ≈82c4194a0|回归入口|
|866 d7b6db35e|common/trafficcontrol/rule_traffic_lx_test.go|A +56/−0|TestRuleTrafficAdd_NoAllocation_LX|同 82c4194a0 ≈82c4194a0|回归入口|
|866 d7b6db35e|daemon/instance_command_lx_test.go|M +6/−2|TestGetRulesHandler_LX|改 82c4194a0 ≈82c4194a0|回归入口|
|866 d7b6db35e|daemon/started_service_rule_hits_lx_test.go|M +216/−10|TestRuleHits_P7_FinalCounted_LX,TestRuleHits_P3a_QueuePreMatch_LX,TestRuleHits_P8_TrafficPerRule_LX|改 82c4194a0|回归入口|
|866 d7b6db35e|dns/rule_hits_lx_test.go|M +20/−4|TestRuleHits_P7_WalkFinal_LX|同 82c4194a0|回归入口|
|866 d7b6db35e|protocol/tun/queue_router_lx_test.go|A +44/−0|TestQueueRouterMarksPreMatch_LX|同 82c4194a0 ≈82c4194a0|回归入口|
|866 d7b6db35e|route/rule_hits_lx_test.go|M +37/−3|TestRuleHits_P3a_QueueVerdicts_LX|改 f2c948dad|回归入口|
|866 d7b6db35e|route/rule_hits_stub_lx_test.go|M +1/−1|TestRuleHits_StubCountsNothing_LX|同 82c4194a0|回归入口|
|871 1c0c76d75|daemon/export_lx_test.go|M +4/−0||同 82c4194a0|回归入口|
|871 1c0c76d75|daemon/outbound_config_comments_lx_test.go|A +79/−0|TestOutboundConfigSnapshotWithComments_LX,TestOutboundConfigBrokenSnapshotKeepsEffective_LX|同 82c4194a0 ≈82c4194a0|回归入口|
|874 7929087ae|protocol/group/urltest_failover_lx_test.go|M +3/−2|newFailoverTestGroup|离 53eb0cf5a|回归入口|
|874 7929087ae|protocol/group/urltest_tick_lx_test.go|M +5/−5|TestTick_leastTestProbesEveryTick,TestTick_manualRunStaysFresh,TestTick_windowCappedAtInterval,TestTick_quietPauseAfterLongRun,TestTick_runEndMonotonic|改 82c4194a0 ≈82c4194a0|回归入口|
|875 53eb0cf5a|protocol/group/conntest_lx_test.go|M +1/−1|TestProbeDialLeavesPenaltiesUntouched_LX|改 c227f1e86|回归入口|
|875 53eb0cf5a|protocol/group/urltest_balance_lx_test.go|M +7/−5|TestWarnLegacyTolerance,TestURLTestModeReporting|改 82c4194a0 ≈82c4194a0|回归入口|
|875 53eb0cf5a|protocol/group/urltest_degrade_lx_test.go|D +0/−113|TestDegrade_moveWhenConfirmed,TestDegrade_noTriggerBelowTwice,TestDegrade_spikeFiltered,TestDegrade_stayWhenNobodyMuchFaster,TestDegrade_ratios|离 82c4194a0 ≈82c4194a0|回归入口|
|875 53eb0cf5a|protocol/group/urltest_failover_lx_test.go|D +0/−408|TestFailover_coldStart,TestFailover_holdProbesOnlyCurrent,TestFailover_moveOnProbeFailure,TestFailover_moveOnDialFailure,TestFailover_noReturnToFormerBest…|离 82c4194a0|回归入口|
|875 53eb0cf5a|protocol/group/urltest_hold_lx_test.go|A +411/−0|TestHold_coldStart,TestHold_holdProbesOnlyCurrent,TestHold_moveOnProbeFailure,TestHold_moveOnDialFailure,TestHold_noReturnToFormerBest…|改 c7d211276|回归入口|
|875 53eb0cf5a|protocol/group/urltest_ordered_lx_test.go|A +446/−0|TestOrdered_F1_firstMemberBeforeFirstRun,TestOrdered_F2_probesCurrentAndAboveOnly,TestOrdered_F6_walkDownStopsAtFirstAnswer,TestOrdered_F4_returnAfterTwoAnswers,TestOrdered_F4_singleAnswerDoesNotReturn…|改 0e2e1f1e5|回归入口|
|875 53eb0cf5a|protocol/group/urltest_penalty_lx_test.go|M +1/−1|TestSelectedOutboundConcurrentPickAndMove|改 c227f1e86|回归入口|
|876 70d985782|protocol/group/urltest_runs_lx_test.go|A +270/−0|TestMain,TestRuns_R3_forcedResultReused,TestRuns_R1_forcedJoinsForced,TestRuns_R2_R4_forcedAfterScheduled,TestRuns_R5_waitEndsWithRequest…|改 0e2e1f1e5|回归入口|
|877 008a4f10a|daemon/started_service_urltest_history_lx_test.go|A +47/−0|TestURLTestOutbound_W1_LeavesHistoryIntact_LX|同 82c4194a0 ≈82c4194a0|回归入口|
|879 0e2e1f1e5|protocol/group/urltest_ordered_lx_test.go|M +11/−35|TestOrdered_F8_retryViaNextSelectionStays,TestOrdered_F8_noRetryThroughLowerMember,TestOrdered_F8_noRetryOutsideDeadPath|改 c7d211276|回归入口|
|879 0e2e1f1e5|protocol/group/urltest_runs_lx_test.go|M +62/−0|TestRuns_G1_failedRequestErasesTheLeafBefore,TestRuns_G1_scheduledWalkSendsOneRequest|改 82c4194a0|回归入口|
|881 c7d211276|protocol/group/urltest_hold_lx_test.go|M +8/−0|setErr|改 c227f1e86|回归入口|
|881 c7d211276|protocol/group/urltest_ordered_lx_test.go|M +141/−12|〔略〕|改 54c4156e8|回归入口|
|882 54c4156e8|protocol/group/urltest_ordered_lx_test.go|M +26/−1|〔略〕|改 c227f1e86|回归入口|
|884 4ad9f1ff0|cmd/sing-box/cmd_schema_lx_test.go|M +2/−1|TestSchemaGeneratesWithLXTypes|同 82c4194a0 ≈82c4194a0|回归入口|
|894 4840891bb|test/go.mod|M +60/−62|1.25.5 → 1.26.0 → v0.61.0-sing → v0.9.0-beta. → v0.0.0-20260 → v0.7.0-beta. → v0.2.8 → v0.2.1 → v0.8.12-0.20 → v0.61.0-sing → v0.9.7-0.202 → v0.1.1-0.202 → v0.7.2-0.202 → v0.2.9-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → v1.11.1 → v1.12.0 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 169c60e4a ≈169c60e4a|回归入口|
|894 4840891bb|test/go.sum|M +118/−122||改 169c60e4a ≈169c60e4a|回归入口|
|905 169c60e4a|test/go.mod|M +60/−62|1.25.5 → 1.26.0 → v0.61.0-sing → v0.9.0-beta. → v0.0.0-20260 → v0.7.0-beta. → v0.2.8 → v0.2.1 → v0.8.12-0.20 → v0.61.0-sing → v0.9.7-0.202 → v0.1.1-0.202 → v0.7.2-0.202 → v0.2.9-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → v1.11.1 → v1.12.0 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 34948cee2 ≈4840891bb|回归入口|
|905 169c60e4a|test/go.sum|M +118/−122||改 34948cee2 ≈4840891bb|回归入口|
|908 f2c948dad|route/rule_hits_lx_test.go|M +2/−2|TestRuleHits_P3_PreMatchVerdicts_LX,TestRuleHits_P3a_QueueVerdicts_LX|同 82c4194a0|回归入口|
|915 02721d388|daemon/packet_pipe_lx_test.go|A +152/−0|TestPacketPipe_AddressesBothWays_LX,TestPacketPipe_DeadlineAndClose_LX|同 82c4194a0 ≈82c4194a0|回归入口|
|915 02721d388|daemon/started_service_stun_helpers_lx_test.go|A +192/−0|startSTUNResponder,stunService,stunTestConfig,portOf,newRecordingSTUNStream…|同 82c4194a0 ≈82c4194a0|回归入口|
|915 02721d388|daemon/started_service_stun_lx_stub_test.go|A +43/−0|TestStartSTUNTestStub_EmptyTagIsRouteFinal_LX|同 82c4194a0 ≈82c4194a0|回归入口|
|915 02721d388|daemon/started_service_stun_lx_test.go|A +214/−0|TestStartSTUNTest_ThroughRouter_LX,TestStartSTUNTest_RejectRule_LX,TestStartSTUNTest_SlowDialFailure_LX,TestStartSTUNTest_Busy_LX|改 82c4194a0 ≈82c4194a0|回归入口|
|916 736b4fd58|experimental/libbox/command_client_stun_lx_test.go|A +58/−0|TestDeliverSTUNTestStagesEvent_LX|改 02a8fe23b|回归入口|
|918 6a2f43614|protocol/group/conntest_actual_lx_test.go|M +5/−5|TestBalancedPickRecordsActualNode_LX|同 82c4194a0 ≈82c4194a0|回归入口|
|918 6a2f43614|protocol/group/conntest_udp_lx_test.go|A +119/−0|TestTraceGroupUDPPick_Flat_LX,TestTraceGroupUDPPick_NestedGroup_LX|同 82c4194a0 ≈82c4194a0|回归入口|
|920 02a8fe23b|experimental/libbox/command_client_stun_lx_test.go|M +3/−3|TestDeliverSTUNTestStagesEvent_LX|改 82c4194a0|回归入口|
|923 34948cee2|test/go.mod|M +1/−1|indirect → indirect|改 0d8233546 ≈c9fb84d56|回归入口|
|923 34948cee2|test/go.sum|M +2/−0||改 0d8233546 ≈c9fb84d56|回归入口|
|925 26a7dd7d3|common/stun/rto_lx_test.go|A +105/−0|TestClampRTO_LX,TestNATTypeSlowFirstRequest_LX|同 82c4194a0 ≈82c4194a0|回归入口|
|931 a1a2bff52|lxd/nofile_linux_test.go|A +92/−0|TestRaiseNofile,TestRaiseNofileOnHost|同 82c4194a0 ≈82c4194a0|回归入口|
|931 a1a2bff52|lxd/service_linux_test.go|M +10/−8|TestProcdRecipeContents,TestSystemdRecipeContents|改 82c4194a0 ≈82c4194a0|回归入口|
|933 6b410d044|daemon/started_service_nq_helpers_lx_test.go|A +220/−0|startNQServer,WriteMessage,nqService,newRecordingNQStream,Context…|同 82c4194a0 ≈82c4194a0|回归入口|
|933 6b410d044|daemon/started_service_nq_lx_stub_test.go|A +42/−0|TestStartNetworkQualityTestStub_EmptyTagIsRouteFinal_LX|同 82c4194a0 ≈82c4194a0|回归入口|
|933 6b410d044|daemon/started_service_nq_lx_test.go|A +308/−0|TestStartNetworkQualityTest_ThroughRouter_LX,TestStartNetworkQualityTest_RejectRule_LX,TestStartNetworkQualityTest_Busy_LX,TestStartNetworkQualityTest_HTTP3AndNoRouter_LX,TestNetworkQualityRouterDialer_LX…|改 82c4194a0 ≈82c4194a0|回归入口|
|939 6a12d5af2|dns/transport/multiplexer_test.go|M +106/−0|TestMultiplexerEDNS0TCPKeepalive|同 7be691602 ≈9a65820a1|回归入口|
|943 0d8233546|test/go.mod|M +2/−2|v0.9.7-0.202 → v0.9.7-0.202 → v0.9.7-0.202 → v0.9.7-0.202|改 124a4f4ce|回归入口|
|943 0d8233546|test/go.sum|M +4/−4||改 124a4f4ce|回归入口|
|944 124a4f4ce|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 c2f00876a|回归入口|
|944 124a4f4ce|test/go.sum|M +2/−2||改 c2f00876a|回归入口|
|945 c2f00876a|test/go.mod|M +2/−2|v0.61.0-sing → v0.61.0-sing → v0.7.2-0.202 → v0.7.2-0.202|改 6566c4250|回归入口|
|945 c2f00876a|test/go.sum|M +4/−4||改 6566c4250|回归入口|
|946 6566c4250|test/go.mod|M +1/−1|indirect → indirect|改 9c6361ca2|回归入口|
|946 6566c4250|test/go.sum|M +2/−2||改 9c6361ca2|回归入口|
|947 9c6361ca2|test/go.mod|M +3/−3|indirect → indirect → indirect → indirect → indirect → indirect|改 6dd43e0dc ≈10cbb54ff|回归入口|
|947 9c6361ca2|test/go.sum|M +6/−6||改 6dd43e0dc ≈10cbb54ff|回归入口|
|948 6dd43e0dc|test/go.mod|M +1/−1|v0.2.2-0.202 → v0.2.2-0.202|改 4fc4579bb ≈cea6668f6|回归入口|
|948 6dd43e0dc|test/go.sum|M +2/−2||改 4fc4579bb ≈cea6668f6|回归入口|
|949 4fc4579bb|test/go.mod|M +1/−1|indirect → indirect|改 380bcdd4e ≈670558e3e|回归入口|
|949 4fc4579bb|test/go.sum|M +2/−2||改 380bcdd4e ≈670558e3e|回归入口|
|950 380bcdd4e|test/go.mod|M +1/−1|indirect → indirect|改 7be691602|回归入口|
|950 380bcdd4e|test/go.sum|M +2/−2||改 7be691602|回归入口|
|953 7be691602|dns/transport/multiplexer_test.go|M +106/−0|TestMultiplexerEDNS0TCPKeepalive|同 9a65820a1 ≈9a65820a1|回归入口|
|953 7be691602|test/go.mod|M +11/−11|v0.61.0-sing → v0.9.7-0.202 → v0.61.0-sing → v0.9.7-0.202 → v0.7.2-0.202 → v0.7.2-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 9ceabd283|回归入口|
|953 7be691602|test/go.sum|M +22/−22||改 9ceabd283|回归入口|
|956 01fec038c|common/lxhandshake/handshake_test.go|A +70/−0|TestErrTimeoutIsDeadlineExceeded,TestContextTimerStartsOnlyAfterDial,TestContextTimerReportsTimeout|同 82c4194a0 ≈82c4194a0|回归入口|
|956 01fec038c|protocol/http/handshake_lx_test.go|M +12/−23|setHandshakeTimeout,TestLxHTTPConnectOutage,DialContext,TestLxHTTPConnectWatchdogRace|离 |回归入口|
|956 01fec038c|protocol/socks/handshake_timeout_lx_test.go|M +30/−15|TestLxSOCKSHandshakeDialerWithoutContextIsTransparent|同 82c4194a0 ≈82c4194a0|回归入口|
|968 81ca3d63c|daemon/started_service_dnscache_lx_test.go|A +53/−0|TestClearDNSCache_LX|同 82c4194a0 ≈82c4194a0|回归入口|
|968 81ca3d63c|daemon/started_service_dnscache_stub_lx_test.go|A +21/−0|TestClearDNSCacheStub_LX|同 82c4194a0 ≈82c4194a0|回归入口|
|968 81ca3d63c|experimental/libbox/command_client_dnscache_lx_test.go|A +55/−0|TestCommandClientClearDNSCache_LX|改 82c4194a0 ≈82c4194a0|回归入口|
|976 6eb24f99a|lxd/initsystem_test.go|M +10/−0|TestReleasePlatformOverride|同 82c4194a0 ≈82c4194a0|回归入口|
|985 c06f8052c|common/srs/inspect_lx_test.go|A +490/−0|TestLXDomainSetMirror,TestLXInspectDomainsMatchDump,TestLXInspectIPAndPlainLists,TestLXInspectAdGuard,TestLXInspectVerdict…|改 e397de2e6|回归入口|
|985 c06f8052c|experimental/libbox/ruleset_inspect_lx_test.go|A +42/−0|TestInspectRuleSet_LX|改 82c4194a0 ≈82c4194a0|回归入口|
|987 e397de2e6|common/srs/inspect_lx_test.go|M +15/−11|TestLXInspectMalformed,TestLXInspectRealFiles,lxCountRecovered,lxHeapPeak|改 82c4194a0|回归入口|
|989 79c15701f|daemon/conntest_appdns_inbound_lx_test.go|A +112/−0|TestStartConnectionTest_AppDNSDomainRuleNeedsInbound_LX|同 db9b641cb ≈82c4194a0|回归入口|
|990 5cb7c335a|daemon/conntest_emit_flush_lx_test.go|A +54/−0|TestStartConnectionTest_ProxyHeaderWithSlowStream_LX|同 db9b641cb ≈82c4194a0|回归入口|
|992 db9b641cb|daemon/conntest_appdns_inbound_lx_test.go|A +112/−0|TestStartConnectionTest_AppDNSDomainRuleNeedsInbound_LX|同 82c4194a0 ≈82c4194a0|回归入口|
|992 db9b641cb|daemon/conntest_emit_flush_lx_test.go|A +54/−0|TestStartConnectionTest_ProxyHeaderWithSlowStream_LX|同 82c4194a0 ≈82c4194a0|回归入口|
|994 399cff702|transport/wireguard/client_bind_verbatim_lx_test.go|A +76/−0|TestClientBindReservedLeavesBurstVerbatim|离 82c4194a0 ≈82c4194a0|回归入口|
|997 6dfb89563|protocol/impair/packet_test.go|M +3/−1|TestEventLoopLogsOnTime|同 82c4194a0 ≈82c4194a0|回归入口|
|999 c227f1e86|protocol/group/conntest_lx_test.go|M +10/−11|TestProbeDialLeavesPenaltiesUntouched_LX|同 82c4194a0|回归入口|
|999 c227f1e86|protocol/group/urltest_dial_history_lx_test.go|M +15/−12|TestDialHistory_nestedMemberErasesLeaf,TestDialHistory_I8_nestedMemberKeepsLeaf|同 82c4194a0 ≈82c4194a0|回归入口|
|999 c227f1e86|protocol/group/urltest_dial_reselect_lx_test.go|M +29/−30|TestDialDeadPathMovesSelectionWithoutInterrupt,TestDial_I8_S5_deadPathKeepsSelectionAndHistory,TestDialDestinationRefusedReselectsAsUpstream,TestDial_S5_refusedDirectGetsSecondAttempt|同 82c4194a0 ≈82c4194a0|回归入口|
|999 c227f1e86|protocol/group/urltest_hold_lx_test.go|M +49/−21|TestHold_moveOnDialFailure,TestHold_H6_H7_dialFailurePenaltiesThenMove,TestHold_H7_newHeldSilentEscalates|改 82c4194a0|回归入口|
|999 c227f1e86|protocol/group/urltest_ordered_lx_test.go|M +4/−5|TestFastest_U1_udpErrorErasesNothing,TestFastest_U1_I8_openErrorErasesNothing|改 82c4194a0|回归入口|
|999 c227f1e86|protocol/group/urltest_penalty_lx_test.go|M +471/−185|TestIsPathDeadDialError,TestPenaltySiteOnOpen,TestSiteOnOpen,TestPenaltyEmergencyRanking,TestPenalty_S7_ceilingAndHalving…|改 8551b17b4|回归入口|
|999 c227f1e86|protocol/group/urltest_rr_algorithm_lx_test.go|M +3/−6|DialsDestinationLx,TestSiteOnOpen_destinationDialer|改 82c4194a0|回归入口|
|999 c227f1e86|protocol/group/urltest_urgent_lx_test.go|A +543/−0|TestUrgent_S1_S9_S10_deadSelectedInTheMiddle,TestUrgent_S9_coldStart,TestUrgent_S9_fastestOfAnswered,TestUrgent_I11_S10_aliveSelectionWaitsForTheEnd,TestUrgent_S9_freshCountsAsAnswered…|改 cd9589778|回归入口|
|1003 cd9589778|protocol/group/urltest_urgent_lx_test.go|M +41/−11|waitSelection,closedSoon,TestUrgent_S1_S9_S10_deadSelectedInTheMiddle,TestUrgent_S9_coldStart,TestUrgent_S9_freshCountsAsAnswered…|改 82c4194a0|回归入口|
|1005 77a6cc696|protocol/tailscale/start_failure_lx_test.go|A +270/−0|TestStateParseMatchesStore_LX,TestSetAsideCorruptState_LX,TestSetAsideCorruptStateLeavesMissingAndEmpty_LX,TestSetAsideCorruptStateNameTaken_LX,TestStartSetsAsideCorruptState_LX…|改 2efe89e36|回归入口|
|1006 13f63a6cc|lxd/tailscale_state_test.go|A +257/−0|TestTailscaleStateDeleteAndInUse,TestTailscaleStateRejectsNamesOutsideRoot,TestTailscaleStateRefusesSymlinkAndFile,TestTailscaleStateDefaultDirectoryIsRoot,TestTailscaleStateUnreadableConfigRefuses…|改 2d45eef05|回归入口|
|1008 8551b17b4|protocol/group/urltest_penalty_lx_test.go|M +14/−1|openErr,TestPenalty_S2_twoLevels,TestPenalty_S5_secondAttemptAnyError|改 82c4194a0|回归入口|
|1009 2efe89e36|protocol/tailscale/start_failure_lx_test.go|M +22/−5|TestSetAsideCorruptStateNameTaken_LX,TestSetAsideCorruptStateKeepsLastCopy_LX|改 82c4194a0|回归入口|
|1013 5587e8bca|protocol/group/urltest_status_push_lx_test.go|A +102/−0|TestStatusPush_runStartAndEnd,TestStatusPush_penalties|离 c21545f43|回归入口|
|1014 2d45eef05|lxd/tailscale_state_test.go|M +158/−1|TestTailscaleStateExtraRoot,TestTailscaleStateRootUnderUserSymlink,TestTailscaleStateRootSwappedWhileOpen|改 3156349e7|回归入口|
|1020 3156349e7|lxd/tailscale_state_test.go|M +5/−80|TestTailscaleStateExtraRoot|改 b0448809b|回归入口|
|1021 c21545f43|daemon/started_service_group_lx_test.go|A +230/−0|TestGetGroups_leanList_LX,TestLeanGroupItems_LX,TestGetGroup_fullStatus_LX|同 82c4194a0 ≈82c4194a0|回归入口|
|1021 c21545f43|protocol/group/urltest_last_check_time_lx_test.go|A +43/−0|TestLastCheckTime_scheduledRunSetsItSkippedTickDoesNot|改 af2b25dca|回归入口|
|1021 c21545f43|protocol/group/urltest_status_push_lx_test.go|D +0/−102|TestStatusPush_runStartAndEnd,TestStatusPush_penalties|离 |回归入口|
|1023 b0448809b|lxd/tailscale_path_test.go|A +326/−0|TestTailscaleNodeName,TestTailscalePathStateDirectory,TestTailscalePathTaildropDirectory,TestTailscalePathUnchangedBytes,TestTailscalePathKeepsTheRest…|改 ea20f75a6|回归入口|
|1023 b0448809b|lxd/tailscale_state_test.go|M +14/−7|TestTailscaleStateDefaultDirectoryIsRoot,TestTailscaleStateNodeWithoutPath|改 82c4194a0|回归入口|
|1025 094ae1ed3|lx-test/conntest/conntest_e2e_lx_test.go|M +4/−9|TestConnectionTestAcceptance|改 82c4194a0 ≈82c4194a0|回归入口|
|1027 bb6f53aeb|lxd/tailscale_gc_test.go|A +540/−0|TestTailscaleGCRemovedNode,TestTailscaleGCNodeKeptByRollback,TestTailscaleGCTouchKeepsDisabledNode,TestTailscaleGCLaptopOff,TestTailscaleGCWallClockIgnored…|改 77c2c625b|回归入口|
|1029 ea20f75a6|lxd/tailscale_path_test.go|M +38/−0|TestTailscalePathKeysWithoutCase|改 e175baff3|回归入口|
|1031 e175baff3|lxd/tailscale_path_test.go|M +104/−0|TestTailscalePathTrailingCommas,TestTailscalePathCoreTextInZone|改 82c4194a0|回归入口|
|1033 77c2c625b|lxd/tailscale_gc_test.go|M +1/−1|newGCTest|改 82c4194a0|回归入口|
|1033 77c2c625b|lxd/tailscale_taildrop_test.go|A +292/−0|TestTaildropFileNobodyRemoved,TestTaildropFileClientDeleted,TestTaildropFileJustReceived,TestTaildropFilePartial,TestTaildropFileReceivedAgain…|改 82c4194a0 ≈82c4194a0|回归入口|
|1036 9ceabd283|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 36a1609f8|回归入口|
|1036 9ceabd283|test/go.sum|M +2/−2||改 36a1609f8|回归入口|
|1037 36a1609f8|test/go.mod|M +1/−1|indirect → indirect|改 0bbd796da|回归入口|
|1037 36a1609f8|test/go.sum|M +2/−2||改 0bbd796da|回归入口|
|1039 0bbd796da|test/go.mod|M +1/−1|indirect → indirect|改 082f7270b|回归入口|
|1039 0bbd796da|test/go.sum|M +2/−2||改 082f7270b|回归入口|
|1040 082f7270b|test/go.mod|M +1/−1|v0.7.2-0.202 → v0.7.2-0.202|改 ec4eadbd9|回归入口|
|1040 082f7270b|test/go.sum|M +2/−2||改 ec4eadbd9|回归入口|
|1045 ec4eadbd9|test/go.mod|M +6/−6|v0.9.7-0.202 → v0.9.7-0.202 → v0.9.7-0.202 → v0.9.7-0.202 → v1.12.0 → v1.12.1 → indirect → indirect → indirect → indirect|改 8c1ccdcbf|回归入口|
|1045 ec4eadbd9|test/go.sum|M +12/−18||改 8c1ccdcbf|回归入口|
|1052 8c1ccdcbf|test/go.mod|M +3/−3|v0.7.2-0.202 → v0.7.2-0.202 → v0.9.7-0.202 → v0.9.7-0.202 → indirect → indirect|改 474f5c2f3|回归入口|
|1052 8c1ccdcbf|test/go.sum|M +6/−6||改 474f5c2f3|回归入口|
|1053 474f5c2f3|test/go.mod|M +10/−10|v0.9.7-0.202 → v0.9.7-0.202 → v0.7.2-0.202 → v0.7.2-0.202 → v0.9.7-0.202 → v0.9.7-0.202 → v1.12.0 → v1.12.1 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 f19d29f65|回归入口|
|1053 474f5c2f3|test/go.sum|M +20/−26||改 f19d29f65|回归入口|
|1054 2981d9a0e|lxd/resource_replace_test.go|M +37/−3|TestReplaceUnreferencedSetIsPending|同 82c4194a0 ≈82c4194a0|回归入口|
|1057 6b69c7188|dns/transport/udp_first_pair_lx_test.go|A +223/−0|TestLxUDPFirstPair,TestLxUDPFirstPairAsync,TestLxUDPFirstPairLargeEDNS0,TestLxUDPLostDatagramOfFirstPair,TestLxDNSClientRetryAfterLostDatagram|改 82c4194a0 ≈82c4194a0|回归入口|
|1058 aae89352e|dns/transport/udp_retransmit_fresh_lx_test.go|A +40/−0|TestLxUDPRetransmitR8FreshDoesNotRetransmit|同 82c4194a0 ≈82c4194a0|回归入口|
|1058 aae89352e|dns/transport/udp_retransmit_lx_test.go|A +472/−0|TestLxUDPRetransmitR1OneDatagramWhenAnswered,TestLxUDPRetransmitR2ResendsAfterInterval,TestLxUDPRetransmitR3BackoffAndLimit,TestLxUDPRetransmitR4AnyAnswerWins,TestLxUDPRetransmitR5FirstAttemptErrorEnds…|同 82c4194a0 ≈82c4194a0|回归入口|
|1061 d0b904ddc|common/tls/utls_alps_lx_test.go|A +198/−0|TestLxUTLSALPSFollowsALPNOnWire,TestLxUTLSECHRejectionCarriesRetryConfigs|同 82c4194a0 ≈82c4194a0|回归入口|
|1061 d0b904ddc|common/tls/utls_release_lx_test.go|M +3/−2|TestLxUTLSReleaseConcurrentHandshake,TestLxUTLSReleaseFailedHandshakeKeepsState|同 82c4194a0 ≈82c4194a0|回归入口|
|1065 9233ff46a|protocol/masque/h2_tls_client_lx_test.go|M +35/−0|TestH2TLSClientIgnoresUnsupportedTLSKeys|离 474b2cb82|回归入口|
|1065 9233ff46a|protocol/masque/legacy_options_lx_test.go|M +47/−0|TestWarnUnsupportedTLSOptions|离 035048431|回归入口|
|1067 035048431|protocol/masque/legacy_options_lx_test.go|M +24/−10|WarnContext,TestWarnUnsupportedTLSOptions|离 474b2cb82|回归入口|
|1069 474b2cb82|protocol/masque/h2_tls_client_lx_test.go|M +5/−3|TestH2TLSClientEmptyServerName,TestH2TLSClientIgnoresUnsupportedTLSKeys|离 82c4194a0|回归入口|
|1069 474b2cb82|protocol/masque/legacy_options_lx_test.go|M +4/−1|TestWarnUnsupportedTLSOptions|离 82c4194a0|回归入口|
|1072 af2b25dca|protocol/group/urltest_last_check_time_lx_test.go|M +65/−0|TestLastCheckTime_holdCountsTheCheckOfTheHeldNode|改 82c4194a0|回归入口|
|1075 747f73a93|protocol/group/urltest_rr_coverage_lx_test.go|M +56/−4|TestRRCov_fillKeepsTheSlotOfAnAnswerOfTheBatch|改 82c4194a0|回归入口|
|1075 747f73a93|protocol/group/urltest_rr_unverified_lx_test.go|M +1/−1|TestRRUnverified_fillSkipsUnverified|同 82c4194a0 ≈82c4194a0|回归入口|
|1077 281723d3a|cmd/sing-box/cmd_lxd_lx_test.go|M +27/−2|TestPrepareServiceConfigDecidesEverything|改 82c4194a0 ≈82c4194a0|回归入口|
|1077 281723d3a|lxd/update_launchd_test.go|A +238/−0|TestUpdateLaunchdSucceeds,TestUpdateLaunchdRollsBack,TestUpdateLaunchdGuards,TestShellQuoteArg|同 82c4194a0 ≈82c4194a0|回归入口|
|1077 281723d3a|lxd/update_test.go|M +7/−4|TestUpdatePrereleaseAndGuards,TestServiceCommands|改 82c4194a0 ≈82c4194a0|回归入口|
|1080 82c4194a0|cmd/sing-box/cmd_lxd_lx_test.go|M +27/−2|TestPrepareServiceConfigDecidesEverything|改 5d062185b ≈281723d3a|回归入口|
|1080 82c4194a0|cmd/sing-box/cmd_schema_lx_test.go|M +2/−1|TestSchemaGeneratesWithLXTypes|同  ≈4ad9f1ff0|回归入口|
|1080 82c4194a0|common/lxhandshake/handshake_test.go|A +70/−0|TestErrTimeoutIsDeadlineExceeded,TestContextTimerStartsOnlyAfterDial,TestContextTimerReportsTimeout|同  ≈01fec038c|回归入口|
|1080 82c4194a0|common/lxtrace/trace_lx_test.go|M +16/−0|TestRootCauseSkipsRecoveredFailure|改 ea56f6e19 ≈37e4e7e4e|回归入口|
|1080 82c4194a0|common/srs/inspect_lx_test.go|A +494/−0|TestLXDomainSetMirror,TestLXInspectDomainsMatchDump,TestLXInspectIPAndPlainLists,TestLXInspectAdGuard,TestLXInspectVerdict…|改 c9fb84d56|回归入口|
|1080 82c4194a0|common/stun/rto_lx_test.go|A +105/−0|TestClampRTO_LX,TestNATTypeSlowFirstRequest_LX|同  ≈26a7dd7d3|回归入口|
|1080 82c4194a0|common/tls/utls_alps_lx_test.go|A +198/−0|TestLxUTLSALPSFollowsALPNOnWire,TestLxUTLSECHRejectionCarriesRetryConfigs|同  ≈d0b904ddc|回归入口|
|1080 82c4194a0|common/tls/utls_release_lx_test.go|M +3/−2|TestLxUTLSReleaseConcurrentHandshake,TestLxUTLSReleaseFailedHandshakeKeepsState|同  ≈d0b904ddc|回归入口|
|1080 82c4194a0|common/trafficcontrol/rule_traffic_lx_test.go|A +56/−0|TestRuleTrafficAdd_NoAllocation_LX|同  ≈d7b6db35e|回归入口|
|1080 82c4194a0|daemon/conntest_appdns_inbound_lx_test.go|A +112/−0|TestStartConnectionTest_AppDNSDomainRuleNeedsInbound_LX|同  ≈db9b641cb|回归入口|
|1080 82c4194a0|daemon/conntest_emit_flush_lx_test.go|A +54/−0|TestStartConnectionTest_ProxyHeaderWithSlowStream_LX|同  ≈db9b641cb|回归入口|
|1080 82c4194a0|daemon/export_lx_test.go|A +12/−0|libbox|同 |回归入口|
|1080 82c4194a0|daemon/format_snapshot_lx_test.go|A +66/−0|TestFormatConfigMatchesRunningConfig_LX,TestFormatConfigInvalidLXBlock_LX|改 a442b18ae ≈fcbaded12|回归入口|
|1080 82c4194a0|daemon/instance_command_lx_test.go|M +6/−2|TestGetRulesHandler_LX|改 ea56f6e19 ≈d7b6db35e|回归入口|
|1080 82c4194a0|daemon/outbound_config_comments_lx_test.go|A +79/−0|TestOutboundConfigSnapshotWithComments_LX,TestOutboundConfigBrokenSnapshotKeepsEffective_LX|同  ≈1c0c76d75|回归入口|
|1080 82c4194a0|daemon/packet_pipe_lx_test.go|A +152/−0|TestPacketPipe_AddressesBothWays_LX,TestPacketPipe_DeadlineAndClose_LX|同  ≈02721d388|回归入口|
|1080 82c4194a0|daemon/response_headers_lx_test.go|A +212/−0|〔略〕|同 |回归入口|
|1080 82c4194a0|daemon/started_service_dnscache_lx_test.go|A +53/−0|TestClearDNSCache_LX|同  ≈81ca3d63c|回归入口|
|1080 82c4194a0|daemon/started_service_dnscache_stub_lx_test.go|A +21/−0|TestClearDNSCacheStub_LX|同  ≈81ca3d63c|回归入口|
|1080 82c4194a0|daemon/started_service_group_lx_test.go|A +230/−0|TestGetGroups_leanList_LX,TestLeanGroupItems_LX,TestGetGroup_fullStatus_LX|同  ≈c21545f43|回归入口|
|1080 82c4194a0|daemon/started_service_nq_helpers_lx_test.go|A +220/−0|startNQServer,WriteMessage,nqService,newRecordingNQStream,Context…|同  ≈6b410d044|回归入口|
|1080 82c4194a0|daemon/started_service_nq_lx_stub_test.go|A +42/−0|TestStartNetworkQualityTestStub_EmptyTagIsRouteFinal_LX|同  ≈6b410d044|回归入口|
|1080 82c4194a0|daemon/started_service_nq_lx_test.go|A +308/−0|TestStartNetworkQualityTest_ThroughRouter_LX,TestStartNetworkQualityTest_RejectRule_LX,TestStartNetworkQualityTest_Busy_LX,TestStartNetworkQualityTest_HTTP3AndNoRouter_LX,TestNetworkQualityRouterDialer_LX…|改 eb2b99ce0 ≈6b410d044|回归入口|
|1080 82c4194a0|daemon/started_service_rule_hits_lx_test.go|A +447/−0|TestRuleHits_P7_ZerosListed_LX,TestRuleHits_P3_PreMatchVerdict_LX,TestRuleHits_P1_MainMatchCountsOnce_LX,TestRuleHits_P5_ConnectionTestNotCounted_LX,TestRuleHits_P4_DNSRule_LX…|改 eb2b99ce0|回归入口|
|1080 82c4194a0|daemon/started_service_stun_helpers_lx_test.go|A +192/−0|startSTUNResponder,stunService,stunTestConfig,portOf,newRecordingSTUNStream…|同  ≈02721d388|回归入口|
|1080 82c4194a0|daemon/started_service_stun_lx_stub_test.go|A +43/−0|TestStartSTUNTestStub_EmptyTagIsRouteFinal_LX|同  ≈02721d388|回归入口|
|1080 82c4194a0|daemon/started_service_stun_lx_test.go|A +214/−0|TestStartSTUNTest_ThroughRouter_LX,TestStartSTUNTest_RejectRule_LX,TestStartSTUNTest_SlowDialFailure_LX,TestStartSTUNTest_Busy_LX|改 90ced2d38 ≈02721d388|回归入口|
|1080 82c4194a0|daemon/started_service_urltest_history_lx_test.go|A +47/−0|TestURLTestOutbound_W1_LeavesHistoryIntact_LX|同  ≈008a4f10a|回归入口|
|1080 82c4194a0|dns/rule_hits_lx_test.go|A +90/−0|TestRuleHits_P4_WalkCountsOnce_LX,TestRuleHits_P4_ArmedCountsOnMatch_LX,TestRuleHits_P5_TraceNotCounted_LX,TestRuleHits_P7_WalkFinal_LX|同 |回归入口|
|1080 82c4194a0|dns/transport/udp_first_pair_lx_test.go|A +223/−0|TestLxUDPFirstPair,TestLxUDPFirstPairAsync,TestLxUDPFirstPairLargeEDNS0,TestLxUDPLostDatagramOfFirstPair,TestLxDNSClientRetryAfterLostDatagram|改 22f0a8c5b ≈6b69c7188|回归入口|
|1080 82c4194a0|dns/transport/udp_retransmit_fresh_lx_test.go|A +40/−0|TestLxUDPRetransmitR8FreshDoesNotRetransmit|同  ≈aae89352e|回归入口|
|1080 82c4194a0|dns/transport/udp_retransmit_lx_test.go|A +472/−0|TestLxUDPRetransmitR1OneDatagramWhenAnswered,TestLxUDPRetransmitR2ResendsAfterInterval,TestLxUDPRetransmitR3BackoffAndLimit,TestLxUDPRetransmitR4AnyAnswerWins,TestLxUDPRetransmitR5FirstAttemptErrorEnds…|同  ≈aae89352e|回归入口|
|1080 82c4194a0|experimental/libbox/command_client_dnscache_lx_test.go|A +55/−0|TestCommandClientClearDNSCache_LX|改 a9ed5b201 ≈81ca3d63c|回归入口|
|1080 82c4194a0|〔略〕|A +103/−0|TestGetURLResultFromGRPC_Headers_LX,TestConnectionTestResultFromGRPC_Headers_LX,TestGetURLHeadersGomobileSignatures_LX|改 a9ed5b201 ≈a056c511a|回归入口|
|1080 82c4194a0|experimental/libbox/command_client_stun_lx_test.go|A +58/−0|TestDeliverSTUNTestStagesEvent_LX|改 a9ed5b201|回归入口|
|1080 82c4194a0|experimental/libbox/ruleset_inspect_lx_test.go|A +42/−0|TestInspectRuleSet_LX|改 a9ed5b201 ≈c06f8052c|回归入口|
|1080 82c4194a0|lx-test/conntest/conntest_e2e_lx_test.go|M +4/−9|TestConnectionTestAcceptance|改 90ced2d38 ≈094ae1ed3|回归入口|
|1080 82c4194a0|lxd/initsystem_test.go|M +10/−0|TestReleasePlatformOverride|同  ≈6eb24f99a|回归入口|
|1080 82c4194a0|lxd/nofile_linux_test.go|A +92/−0|TestRaiseNofile,TestRaiseNofileOnHost|同  ≈a1a2bff52|回归入口|
|1080 82c4194a0|lxd/resource_replace_test.go|M +37/−3|TestReplaceUnreferencedSetIsPending|同  ≈2981d9a0e|回归入口|
|1080 82c4194a0|lxd/service_linux_test.go|M +10/−8|TestProcdRecipeContents,TestSystemdRecipeContents|改 c4bfec554 ≈a1a2bff52|回归入口|
|1080 82c4194a0|lxd/tailscale_gc_test.go|A +540/−0|TestTailscaleGCRemovedNode,TestTailscaleGCNodeKeptByRollback,TestTailscaleGCTouchKeepsDisabledNode,TestTailscaleGCLaptopOff,TestTailscaleGCWallClockIgnored…|改 ac5d3d3ee|回归入口|
|1080 82c4194a0|lxd/tailscale_path_test.go|A +468/−0|TestTailscaleNodeName,TestTailscalePathStateDirectory,TestTailscalePathTaildropDirectory,TestTailscalePathUnchangedBytes,TestTailscalePathKeepsTheRest…|改 ac5d3d3ee|回归入口|
|1080 82c4194a0|lxd/tailscale_state_test.go|A +346/−0|TestTailscaleStateDeleteAndInUse,TestTailscaleStateRejectsNamesOutsideRoot,TestTailscaleStateRefusesSymlinkAndFile,TestTailscaleStateNodeWithoutPath,TestTailscaleStateUnreadableConfigRefuses…|改 ac5d3d3ee|回归入口|
|1080 82c4194a0|lxd/tailscale_taildrop_test.go|A +292/−0|TestTaildropFileNobodyRemoved,TestTaildropFileClientDeleted,TestTaildropFileJustReceived,TestTaildropFilePartial,TestTaildropFileReceivedAgain…|改 ac5d3d3ee ≈77c2c625b|回归入口|
|1080 82c4194a0|lxd/update_launchd_test.go|A +238/−0|TestUpdateLaunchdSucceeds,TestUpdateLaunchdRollsBack,TestUpdateLaunchdGuards,TestShellQuoteArg|同  ≈281723d3a|回归入口|
|1080 82c4194a0|lxd/update_test.go|M +7/−4|TestUpdatePrereleaseAndGuards,TestServiceCommands|改 9486f96af ≈281723d3a|回归入口|
|1080 82c4194a0|protocol/group/conntest_actual_lx_test.go|M +5/−5|TestBalancedPickRecordsActualNode_LX|同  ≈6a2f43614|回归入口|
|1080 82c4194a0|protocol/group/conntest_lx_test.go|M +11/−12|TestProbeDialLeavesPenaltiesUntouched_LX|同 |回归入口|
|1080 82c4194a0|protocol/group/conntest_udp_lx_test.go|A +119/−0|TestTraceGroupUDPPick_Flat_LX,TestTraceGroupUDPPick_NestedGroup_LX|同  ≈6a2f43614|回归入口|
|1080 82c4194a0|protocol/group/urltest_balance_lx_test.go|M +7/−5|TestWarnLegacyTolerance,TestURLTestModeReporting|改 d14f5adcd ≈53eb0cf5a|回归入口|
|1080 82c4194a0|protocol/group/urltest_degrade_lx_test.go|D +0/−113|TestDegrade_moveWhenConfirmed,TestDegrade_noTriggerBelowTwice,TestDegrade_spikeFiltered,TestDegrade_stayWhenNobodyMuchFaster,TestDegrade_ratios|离  ≈53eb0cf5a|回归入口|
|1080 82c4194a0|protocol/group/urltest_dial_history_lx_test.go|M +15/−12|TestDialHistory_nestedMemberErasesLeaf,TestDialHistory_I8_nestedMemberKeepsLeaf|同  ≈c227f1e86|回归入口|
|1080 82c4194a0|protocol/group/urltest_dial_reselect_lx_test.go|M +29/−30|TestDialDeadPathMovesSelectionWithoutInterrupt,TestDial_I8_S5_deadPathKeepsSelectionAndHistory,TestDialDestinationRefusedReselectsAsUpstream,TestDial_S5_refusedDirectGetsSecondAttempt|同  ≈c227f1e86|回归入口|
|1080 82c4194a0|protocol/group/urltest_failover_lx_test.go|D +0/−407|TestFailover_coldStart,TestFailover_holdProbesOnlyCurrent,TestFailover_moveOnProbeFailure,TestFailover_moveOnDialFailure,TestFailover_noReturnToFormerBest…|离 |回归入口|
|1080 82c4194a0|protocol/group/urltest_hold_lx_test.go|A +447/−0|TestHold_coldStart,TestHold_holdProbesOnlyCurrent,TestHold_moveOnProbeFailure,TestHold_H6_H7_dialFailurePenaltiesThenMove,TestHold_H7_newHeldSilentEscalates…|改 2c68ec722|回归入口|
|1080 82c4194a0|protocol/group/urltest_last_check_time_lx_test.go|A +108/−0|TestLastCheckTime_scheduledRunSetsItSkippedTickDoesNot,TestLastCheckTime_holdCountsTheCheckOfTheHeldNode|改 2c68ec722|回归入口|
|1080 82c4194a0|protocol/group/urltest_ordered_lx_test.go|A +575/−0|TestOrdered_F1_firstMemberBeforeFirstRun,TestOrdered_F2_probesCurrentAndAboveOnly,TestOrdered_F6_walkDownStopsAtFirstAnswer,TestOrdered_F4_returnAfterTwoAnswers,TestOrdered_F4_singleAnswerDoesNotReturn…|改 2c68ec722|回归入口|
|1080 82c4194a0|protocol/group/urltest_penalty_lx_test.go|M +485/−186|TestIsPathDeadDialError,TestPenaltySiteOnOpen,TestSiteOnOpen,TestPenaltyEmergencyRanking,TestPenalty_S7_ceilingAndHalving…|改 1990d2142|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_algorithm_lx_test.go|M +15/−18|TestRRAlgo_S1_noBypassBeforeTheLifeProbeFails,TestRRAlgo_26_localOnlyRetries,watchedOn,TestRRAlgo_31_Q1closeWithoutCode,TestRRAlgo_12_silentCountsShiftsAndIsTakenBack…|改 d14f5adcd|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_coverage_lx_test.go|M +81/−29|TestRRCov_fillKeepsTheSlotOfAnAnswerOfTheBatch|改 7a11c20dd|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_epoch_lx_test.go|M +4/−4|TestRREpoch_C9_firstOutcomeAfterSleepIsAnEvent,TestRREpoch_I4_startedInTheFreezeGivesNothing,TestRREpoch_C1_networkBackIsNoEvent|同  ≈592f734e6|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_firstbyte_lx_test.go|M +3/−3|watched,BenchmarkRRFirstByteCopy,BenchmarkRRFirstByteUpload|同  ≈592f734e6|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_heal_lx_test.go|M +6/−6|newHealFixture,fresh,TestRRHeal_networkChangeFreezesWithoutRun,TestRRHeal_nestedGroups|改 d14f5adcd ≈592f734e6|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_heal_review_lx_test.go|M +3/−3|TestRRHeal_marksMonotonic|同  ≈592f734e6|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_review9_lx_test.go|M +14/−14|TestRRReview9_cancelledFlightNotJoined,TestRRReview9_joinedGroupComparesClocks,TestRRReview9_searchUnderRunIsNoRound,TestRRReview9_noCandidateNoRound,TestRRReview9_runKeepsStruckNodeOut…|同  ≈592f734e6|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_round9_lx_test.go|M +16/−16|TestRR9_W3_resetByAnswerAndSignal,TestRR9_W4_lifeProbeWaitsForThePause,TestRR9_U3_oneProbePerNode,TestRR9_clientFinishedIsCancel,TestRR9_onlyTheOuterGroupRetries…|改 65ad6e660 ≈592f734e6|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_rules_lx_test.go|M +11/−11|TestRRRun_seedPool,TestRRRun_manualRun,TestRRPause_extraRoundChecks,TestRRPause_extraRoundSearches,TestRRPause_extraRoundWaitsForAReason…|同  ≈592f734e6|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_run_lx_test.go|M +2/−2|TestRRRun_layoutSkipsNodeStruckDuringRun,TestRRRun_searchPollsLiveHistoryFirst|改 99894e209 ≈592f734e6|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_shift_lx_test.go|M +5/−5|TestRRShift_quarantine,TestRRShift_equalFailuresNoQuarantine,TestRRShift_countersHalve|改 d14f5adcd ≈592f734e6|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_skip_lx_test.go|M +1/−1|TestRRSkip_deadMemberKeptButSkipped|同  ≈592f734e6|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_stand9_lx_test.go|M +5/−5|TestRRStand9_searchPickGivesNoExtraRound,TestRRStand9_extraRoundOnlyAboveTheBase|同  ≈592f734e6|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_status_lx_test.go|M +2/−3|TestRRStatus_poolAndHeal|同  ≈592f734e6|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_track_lx_test.go|M +12/−12|TestRRTrack_waitingConnectionClosedByDeadVerdict,TestRRTrack_followsNode,TestRRTrack_udpFlowWaits,TestRRTrack_pickAllocatesNothing,BenchmarkRRPickTracked…|同  ≈592f734e6|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_udp_lx_test.go|M +7/−4|checkStarted,TestRRUDP_connectedFlow,TestRRUDP_copyReselectsReadPath,TestRRUDP_writePathAfterFirstPacket,TestRRUDP_failedWriteIsNotSent|改 d14f5adcd|回归入口|
|1080 82c4194a0|protocol/group/urltest_rr_unverified_lx_test.go|M +1/−1|TestRRUnverified_fillSkipsUnverified|同  ≈747f73a93|回归入口|
|1080 82c4194a0|protocol/group/urltest_runs_lx_test.go|A +332/−0|TestMain,TestRuns_R3_forcedResultReused,TestRuns_R1_forcedJoinsForced,TestRuns_R2_R4_forcedAfterScheduled,TestRuns_R5_waitEndsWithRequest…|改 2c68ec722|回归入口|
|1080 82c4194a0|protocol/group/urltest_tick_lx_test.go|M +5/−5|TestTick_leastTestProbesEveryTick,TestTick_manualRunStaysFresh,TestTick_windowCappedAtInterval,TestTick_quietPauseAfterLongRun,TestTick_runEndMonotonic|改 2c68ec722 ≈7929087ae|回归入口|
|1080 82c4194a0|protocol/group/urltest_urgent_lx_test.go|A +573/−0|TestUrgent_S1_S9_S10_deadSelectedInTheMiddle,TestUrgent_S9_coldStart,TestUrgent_S9_fastestOfAnswered,TestUrgent_I11_S10_aliveSelectionWaitsForTheEnd,TestUrgent_S9_freshCountsAsAnswered…|改 2c68ec722|回归入口|
|1080 82c4194a0|protocol/impair/packet_test.go|M +3/−1|TestEventLoopLogsOnTime|同  ≈6dfb89563|回归入口|
|1080 82c4194a0|protocol/masque/h2_tls_client_lx_test.go|M +37/−0|TestH2TLSClientIgnoresUnsupportedTLSKeys|离 8bd6f31c8|回归入口|
|1080 82c4194a0|protocol/masque/legacy_options_lx_test.go|M +64/−0|TestWarnUnsupportedTLSOptions|离 a9ed5b201|回归入口|
|1080 82c4194a0|protocol/socks/handshake_timeout_lx_test.go|M +30/−15|TestLxSOCKSHandshakeDialerWithoutContextIsTransparent|同  ≈01fec038c|回归入口|
|1080 82c4194a0|protocol/tailscale/start_failure_lx_test.go|A +287/−0|TestStateParseMatchesStore_LX,TestSetAsideCorruptState_LX,TestSetAsideCorruptStateLeavesMissingAndEmpty_LX,TestSetAsideCorruptStateKeepsLastCopy_LX,TestStartSetsAsideCorruptState_LX…|改 c9fb84d56|回归入口|
|1080 82c4194a0|protocol/tun/queue_router_lx_test.go|A +44/−0|TestQueueRouterMarksPreMatch_LX|同  ≈d7b6db35e|回归入口|
|1080 82c4194a0|route/rule_hits_lx_test.go|A +141/−0|TestRuleHits_NoAllocation_LX,TestRuleHits_P3_PreMatchVerdicts_LX,TestRuleHits_P3a_QueueVerdicts_LX|同 |回归入口|
|1080 82c4194a0|route/rule_hits_stub_lx_test.go|A +22/−0|TestRuleHits_StubCountsNothing_LX|同 |回归入口|
|1080 82c4194a0|transport/wireguard/client_bind_verbatim_lx_test.go|A +76/−0|TestClientBindReservedLeavesBurstVerbatim|离 b7cc4b827 ≈399cff702|回归入口|
|1081 1368245f2|common/httpclient/apple_transport_darwin_test.go|M +2/−2|TestNewAppleSessionConfig|改 ece76e0cb ≈9855469ef|回归入口|
|1082 f2a06f9e4|common/srs/compat_test.go|M +2/−2|TestPrefixCompat|改 726fda60f ≈071056b98|回归入口|
|1084 726fda60f|common/srs/compat_test.go|M +7/−9|oldReadIPSet,TestIPSetCompat|同 dbf234751 ≈9018ba8aa|回归入口|
|1084 726fda60f|common/srs/mmap_test.go|A +80/−0|TestMmapMatchesSource|改 7f20e104e ≈9018ba8aa|回归入口|
|1084 726fda60f|route/rule/rule_set_update_validation_test.go|M +7/−2|〔略〕|同 24d668ffe ≈9018ba8aa|回归入口|
|1089 5b8f8b7ec|common/process/socket_diag_linux_test.go|M +2/−2|TestLinuxSearcherFindProcessInfo|改 3bc029c77 ≈c896a3dfa|回归入口|
|1092 f19d29f65|test/endpoint_udp_nat_test.go|M +11/−6|TestOpenConnectEndpointUDPNATDataPlane,testEndpointUDPNATDataPlane,writeEndpointUDPPacket,endpointUDPPacketBuffer|改 d1990e920 ≈ea1d4fbac|回归入口|
|1092 f19d29f65|test/go.mod|M +53/−47|v0.61.0-sing → v0.9.7-0.202 → v0.66.0-sing → v0.9.7-0.202 → v0.7.2-0.202 → v0.7.2-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../sing-t → ../../tailsc|改 9355cdcad|回归入口|
|1092 f19d29f65|test/go.sum|M +102/−103||改 9355cdcad|回归入口|
|1092 f19d29f65|test/openconnect_test.go|M +7/−0|TestOpenConnectDockerInterop,openConnectInstanceOptions|改 383b046cb ≈ea1d4fbac|回归入口|
|1092 f19d29f65|test/wireguard_test.go|A +161/−0|TestWireGuardEndpointDataPlane|改 383b046cb ≈ea1d4fbac|回归入口|
|1093 9355cdcad|test/go.mod|M +35/−39|v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../tailsc|改 a7a422513 ≈4b95aeefe|回归入口|
|1093 9355cdcad|test/go.sum|M +77/−78||改 8c7872fb2 ≈4b95aeefe|回归入口|
|1093 9355cdcad|test/tailcat_test.go|A +288/−0|TestTailcat|改 4b95aeefe ≈0dc59c075|回归入口|
|1098 a7a422513|test/clash_test.go|M +4/−3|testLargeDataWithPacketConnSize|改 023ef0c2f ≈736f6d227|回归入口|
|1098 a7a422513|test/go.mod|M +1/−1|v1.8.14 → indirect|改 8c7872fb2 ≈736f6d227|回归入口|
|1098 a7a422513|test/http_forward_test.go|A +526/−0|TestHTTPForwardKeepAlive,TestHTTPForwardChunked,TestHTTPForwardEarlyHints,TestHTTPForwardWebSocket,TestHTTPForwardConnect…|改 a392041f7 ≈736f6d227|回归入口|
|1098 a7a422513|test/http_h2_test.go|A +635/−0|TestHTTPInboundHTTP2,TestHTTPOutboundHTTP2,TestHTTPSelfTLS,TestHTTPForwardEarlyResponse,TestHTTPInboundHTTP2Cleartext…|改 a392041f7 ≈736f6d227|回归入口|
|1098 a7a422513|test/http_h3_test.go|A +373/−0|TestHTTPInboundHTTP3,TestHTTPInboundConnectUDPHTTP3,TestHTTPOutboundHTTP3,TestHTTPOutboundHTTP3Fallback,TestHTTPOutboundHTTP3NoFallback…|改 a392041f7 ≈736f6d227|回归入口|
|1098 a7a422513|test/http_json_test.go|A +56/−0|TestHTTPJSONConfig|同 a392041f7 ≈736f6d227|回归入口|
|1098 a7a422513|test/http_udp_test.go|A +371/−0|TestHTTPInboundConnectUDP,TestHTTPInboundConnectUDPHTTP2,TestHTTPOutboundUDP,TestHTTPOutboundUDPHTTP2,TestHTTPOutboundUDPIPv6Path…|改 e3ecbd189 ≈736f6d227|回归入口|
|1098 a7a422513|test/wrapper_test.go|M +2/−2|TestOptionsWrapper|同 a392041f7 ≈736f6d227|回归入口|
|1099 d1990e920|test/endpoint_udp_nat_test.go|M +24/−80|TestOpenVPNEndpointUDPNATDataPlane,TestOpenConnectEndpointUDPNATDataPlane,TestEndpointDeviceUDPNATDataPlane|改 383b046cb ≈93ac25d89|回归入口|
|1099 d1990e920|test/masque_test.go|A +287/−0|TestMASQUESelfToSelf,TestMASQUEVersionFallback,TestMASQUEAdvertiseRoutes,TestMASQUENoRoute,TestMASQUEPacketTooBig…|改 0b2ee2b4f ≈93ac25d89|回归入口|
|1100 ece76e0cb|common/httpclient/apple_transport_darwin_test.go|M +77/−21|TestAppleTransportVerifyPublicKeySHA256,TestAppleTransportVerifyPinnedCertificate,TestAppleTransportPinnedCertificate|改 9855469ef ≈74dfc6182|回归入口|
|1100 ece76e0cb|common/tls/pinned_certificate_test.go|A +175/−0|TestClientCertificateSHA256,TestServerClientCertificateSHA256|同 74dfc6182 ≈d1979042c|回归入口|
|1100 ece76e0cb|common/tls/windows_client_test.go|M +38/−0|TestWindowsClientHandshakeHonorsCertificatePinSuccess,TestWindowsClientHandshakeHonorsCertificatePinFailure|改 74dfc6182 ≈d1979042c|回归入口|
|1101 e3ecbd189|test/http_udp_test.go|M +0/−35|TestHTTPInboundConnectUDPHTTP2|改 a392041f7 ≈fdbdb5cad|回归入口|
|1104 7f20e104e|common/srs/mmap_test.go|M +7/−2|TestMmapMatchesSource|改 7612c507e ≈83780b4a1|回归入口|
|1104 7f20e104e|route/rule/rule_set_semantics_test.go|M +10/−2|addOtherItem,addDestinationRegexItem,addDestinationPortRangeItem,parsePrefixables|改 7612c507e ≈83780b4a1|回归入口|
|1108 8c7872fb2|test/go.mod|M +1/−1|indirect → indirect|改 70074bf72 ≈d61d0b24e|回归入口|
|1108 8c7872fb2|test/go.sum|M +2/−2||改 70074bf72 ≈d61d0b24e|回归入口|
|1115 70074bf72|test/go.mod|M +1/−3|indirect → indirect → ../../sing-t|改 0e64605d2 ≈90d232c69|回归入口|
|1115 70074bf72|test/go.sum|M +4/−2||改 0e64605d2 ≈90d232c69|回归入口|
|1133 0e64605d2|test/go.mod|M +25/−25|1.26.0 → 1.26.11 → v0.1.1-0.202 → v0.1.1-0.202 → v1.102.1-sin → v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 8c612153d ≈f918184bd|回归入口|
|1133 0e64605d2|test/go.sum|M +56/−58||改 8c612153d|回归入口|
|1134 7612c507e|common/srs/mmap_test.go|M +4/−5|TestMmapMatchesSource|同 24d668ffe ≈4890364d6|回归入口|
|1134 7612c507e|route/rule/rule_set_semantics_test.go|M +1/−1|addDestinationPortRangeItem|同 3a350c2d9 ≈4890364d6|回归入口|
|1137 8c612153d|test/go.mod|M +24/−22|v1.8.14 → v1.8.15 → v1.102.1-sin → v1.106.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 dd8c7ea49 ≈e4081db13|回归入口|
|1137 8c612153d|test/go.sum|M +56/−53||改 dd8c7ea49 ≈e4081db13|回归入口|
|1142 c04cd3a61|option/rule_action_test.go|M +45/−0|TestRouteOptionsActionRejectsUnknownFields,TestRouteOptionsFallbackDelayCompatAndDeprecation|同 9a65820a1 ≈28b84435e|回归入口|
|1148 dd8c7ea49|test/go.mod|M +1/−1|indirect → indirect|改 1359c8869 ≈d0d332a7e|回归入口|
|1148 dd8c7ea49|test/go.sum|M +2/−2||改 1359c8869 ≈d0d332a7e|回归入口|
|1149 1359c8869|test/go.mod|M +1/−1|indirect → indirect|改 28493c313 ≈6ddcfb685|回归入口|
|1149 1359c8869|test/go.sum|M +2/−2||改 28493c313 ≈6ddcfb685|回归入口|
|1150 28493c313|test/go.mod|M +3/−3|indirect → indirect → indirect → indirect → indirect → indirect|改 0d7a6ad4b ≈10cbb54ff|回归入口|
|1150 28493c313|test/go.sum|M +6/−6||改 0d7a6ad4b ≈10cbb54ff|回归入口|
|1151 0d7a6ad4b|test/go.mod|M +1/−1|v0.2.2-0.202 → v0.2.2-0.202|改 b147eb5c1 ≈cea6668f6|回归入口|
|1151 0d7a6ad4b|test/go.sum|M +2/−2||改 b147eb5c1 ≈cea6668f6|回归入口|
|1152 b147eb5c1|test/go.mod|M +1/−1|indirect → indirect|改 2ad8e2fc1 ≈670558e3e|回归入口|
|1152 b147eb5c1|test/go.sum|M +2/−2||改 2ad8e2fc1 ≈670558e3e|回归入口|
|1153 2ad8e2fc1|test/go.mod|M +1/−1|v1.106.1-sin → v1.106.3-sin|改 9a65820a1 ≈b1da7d357|回归入口|
|1153 2ad8e2fc1|test/go.sum|M +2/−2||改 9a65820a1 ≈b1da7d357|回归入口|
|1160 9a65820a1|dns/transport/multiplexer_test.go|M +106/−0|TestMultiplexerEDNS0TCPKeepalive|同  ≈7be691602|回归入口|
|1160 9a65820a1|option/rule_action_test.go|M +45/−0|TestRouteOptionsActionRejectsUnknownFields,TestRouteOptionsFallbackDelayCompatAndDeprecation|同 d165e8afa ≈28b84435e|回归入口|
|1160 9a65820a1|test/go.mod|M +48/−48|v0.66.0-sing → v0.9.7-0.202 → v0.66.0-sing → v0.9.7-0.202 → v0.7.2-0.202 → v0.7.2-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → v1.106.1-sin → v0.2.2-0.202 → v0.9.7-0.202 → v1.106.3-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 c9fb84d56|回归入口|
|1160 9a65820a1|test/go.sum|M +96/−96||改 c9fb84d56|回归入口|
|1161 c9fb84d56|common/srs/inspect_lx_test.go|M +37/−6|lxPrefixes,lxPrefixStrings,TestLXInspectIPAndPlainLists,TestLXInspectAdGuard,TestLXInspectRealFiles|同 |回归入口|
|1161 c9fb84d56|protocol/tailscale/start_failure_lx_test.go|M +1/−1||改 0ae2b66ea|回归入口|
|1161 c9fb84d56|test/go.mod|M +1/−1|indirect → indirect|改 8bc288a08 ≈34948cee2|回归入口|
|1161 c9fb84d56|test/go.sum|M +2/−0||改 8bc288a08 ≈34948cee2|回归入口|
|1162 303c84432|transport/http/handshake_lx_test.go|A +64/−0|TestLXConnectHandshakeBounded|改 fd6f819ae|回归入口|
|1167 fd6f819ae|transport/http/handshake_lx_test.go|M +63/−0|TestLXConnectHandshakeBoundLeavesTunnel|同 |回归入口|
|1172 a442b18ae|daemon/format_snapshot_lx_test.go|M +3/−1|false|改 a9ed5b201|回归入口|
|1172 a442b18ae|dns/transport/fakeip/store_lx_test.go|M +10/−3|TestLxStoreWrapCounter|同 |回归入口|
|1194 11df7d46e|lx-test/tsclose/netstack_close_hang_lx_test.go|A +196/−0|TestCloseBelowQueue,TestCloseAboveQueue,TestCloseAboveQueueAbortedFirst|离 14d080c22 ≈14d080c22|回归入口|
|1203 14d080c22|lx-test/tsclose/netstack_close_hang_lx_test.go|A +196/−0|TestCloseBelowQueue,TestCloseAboveQueue,TestCloseAboveQueueAbortedFirst|离 13aede483 ≈11df7d46e|回归入口|
|1214 a5ab1a9b4|transport/device/connect_deadline_lx_test.go|A +101/−0|TestConnectContextLx_budget,TestStackDeviceDialBlackhole|同 |回归入口|
|1214 a5ab1a9b4|transport/wireguard/connect_deadline_lx_test.go|D +0/−42|TestConnectContextLx_budget|离 |回归入口|
|1218 13aede483|lx-test/tsclose/netstack_close_hang_lx_test.go|D +0/−196|TestCloseBelowQueue,TestCloseAboveQueue,TestCloseAboveQueueAbortedFirst|离 8016fd127 ≈8016fd127|回归入口|
|1218 13aede483|protocol/tailscale/close_netstack_lx_test.go|A +259/−0|TestCloseNetstackQueueReaderAlive_LX,TestCloseNetstackQueueFullNoReader_LX,TestCloseNetstackQueueAbsent_LX|离 d5b7200f0|回归入口|
|1220 2631120a5|protocol/tailscale/inbound_udp_timeout_lx_test.go|A +293/−0|TestTailscaleInboundUDPIdleTimeout_LX,TestTailscaleInboundUDPProtocolTimeoutKept_LX,TestTailscaleInboundUDPTimeoutNests_LX|离 8016fd127 ≈8016fd127|回归入口|
|1224 8016fd127|lx-test/tsclose/netstack_close_hang_lx_test.go|D +0/−196|TestCloseBelowQueue,TestCloseAboveQueue,TestCloseAboveQueueAbortedFirst|离  ≈13aede483|回归入口|
|1224 8016fd127|protocol/tailscale/inbound_udp_timeout_lx_test.go|A +293/−0|TestTailscaleInboundUDPIdleTimeout_LX,TestTailscaleInboundUDPProtocolTimeoutKept_LX,TestTailscaleInboundUDPTimeoutNests_LX|离 5c3fb11c9 ≈2631120a5|回归入口|
|1225 5c3fb11c9|protocol/tailscale/close_open_flows_lx_test.go|A +94/−0|TestCloseWithOpenNetstackConnections_LX|离 b7cc4b827|回归入口|
|1225 5c3fb11c9|protocol/tailscale/inbound_udp_timeout_lx_test.go|M +7/−13|newUDPStandLx,fromTailnet,open,netstackUDPEndpoints,TestTailscaleInboundUDPIdleTimeout_LX|离 b7cc4b827|回归入口|
|1226 4785aef57|protocol/tailscale/close_box_lx_test.go|A +149/−0|TestTailscaleBoxCloseAboveNetstackQueue_LX|离 d5b7200f0|回归入口|
|1231 9f0a5d63d|transport/wireguard/peer_status_live_lx_test.go|M +4/−1|freeUDPPort|离 b7cc4b827|回归入口|
|1231 9f0a5d63d|transport/wireguard/peer_status_pause_lx_test.go|A +112/−0|TestPeerStatuses_networkWakeStartsSession|离 a9ed5b201|回归入口|
|1232 eff271839|transport/wireguard/endpoint_quiesce_lx_test.go|M +19/−0|TestNetworkWakeAfterQuiesceKeepsSocketClosed|离 d934fcaec|回归入口|
|1233 d934fcaec|transport/wireguard/endpoint_quiesce_lx_test.go|M +19/−9|newQuiesceTestEndpoint|离 839f74741|回归入口|
|1235 9d6a6aef8|protocol/tailscale/tailcat_export_lx_test.go|A +31/−0|SetTailcatUDPTimeoutForTestLx,InjectTailcatPacketForTestLx|离 b7cc4b827|回归入口|
|1235 9d6a6aef8|protocol/tailscale/tailcat_inbound_udp_timeout_lx_test.go|A +148/−0|TestTailcatInboundUDPIdleTimeout_LX|离 b7cc4b827|回归入口|
|1236 839f74741|transport/wireguard/endpoint_quiesce_lx_test.go|M +18/−7|newQuiesceTestEndpoint|离 b49855c8c|回归入口|
|1237 b49855c8c|transport/wireguard/endpoint_quiesce_lx_test.go|M +37/−0|TestNetworkWakeAfterQuiesceKeepsSocketClosed|离 faf10e1ce|回归入口|
|1239 faf10e1ce|transport/wireguard/endpoint_quiesce_lx_test.go|M +16/−2|TestQuiesceForShutdownClosesSocket,TestNetworkWakeAfterQuiesceKeepsSocketClosed,udpPortHeldSure|离 5c1778b0a|回归入口|
|1240 5d062185b|cmd/sing-box/cmd_lxd_lx_test.go|M +52/−0|TestEnterStateDirOnEverySystem,TestEnterStateDirRefusesFile|改 b346e68c4 ≈b346e68c4|回归入口|
|1243 b346e68c4|cmd/sing-box/cmd_lxd_lx_test.go|M +52/−0|TestEnterStateDirOnEverySystem,TestEnterStateDirRefusesFile|改 ac5d3d3ee ≈5d062185b|回归入口|
|1257 ac5d3d3ee|cmd/sing-box/cmd_lxd_lx_test.go|M +25/−12|TestEnterStateDirOnEverySystem,TestEnterCoreDirOnEverySystem,TestEnterStateDirRefusesFile,TestEnterCoreDirRefusesFile|改 ea89e5ba4 ≈24ca2e998|回归入口|
|1257 ac5d3d3ee|lxd/admin_test.go|M +9/−0|TestAdminInfoEndpoint|改 ea89e5ba4 ≈24ca2e998|回归入口|
|1257 ac5d3d3ee|lxd/corelog_test.go|A +124/−0|TestCoreLogOutput,TestCoreLogRotatesBySize,TestCoreLogRotatesByAge,TestCoreLogLeavesOthers|改 ea89e5ba4 ≈24ca2e998|回归入口|
|1257 ac5d3d3ee|lxd/daemonconfig_sections_test.go|A +270/−0|TestDaemonConfigSections,TestDaemonConfigSectionsOrder,TestDaemonConfigOldForm,TestDaemonConfigBothForms,TestDaemonConfigWrittenAfterStarted…|改 e2acb7896|回归入口|
|1257 ac5d3d3ee|lxd/daemonconfig_test.go|M +1/−0|TestDaemonConfigRoundTrip|同 ea89e5ba4 ≈24ca2e998|回归入口|
|1257 ac5d3d3ee|lxd/dirs_test.go|A +214/−0|TestDaemonDirsDefaults,TestDaemonDirsAbsoluteAndRelative,TestDaemonDirsRefused,TestDaemonDirsCase,TestDaemonDirsTaildropFallback…|改 e2acb7896|回归入口|
|1257 ac5d3d3ee|lxd/dirs_unix_test.go|A +73/−0|TestDaemonDirsTaildropForeignOwner,TestDaemonDirsPermissions|改 e2acb7896|回归入口|
|1257 ac5d3d3ee|lxd/tailscale_dirs_test.go|A +109/−0|TestTailscaleGCRemovesTaildropFolder,TestTailscaleGCStateOff,TestTaildropRetentionOnlyInTaildropDir,TestTailscaleGCExplicitZoneKeepsAll,TestTailscaleWarningsOnlyOnApply|改 e2acb7896|回归入口|
|1257 ac5d3d3ee|lxd/tailscale_gc_test.go|M +20/−2|useTailscaleDirs,newGCTest,record,inboxRecord|同 ea89e5ba4 ≈24ca2e998|回归入口|
|1257 ac5d3d3ee|lxd/tailscale_path_test.go|M +80/−86|TestTailscalePathStateDirectory|改 ea89e5ba4 ≈24ca2e998|回归入口|
|1257 ac5d3d3ee|lxd/tailscale_state_test.go|M +2/−2|newTailscaleStateTestController,TestTailscaleStateRootUnderUserSymlink|同 ea89e5ba4 ≈24ca2e998|回归入口|
|1257 ac5d3d3ee|lxd/tailscale_taildrop_test.go|M +7/−7|newTaildropTest,TestTaildropFileNobodyRemoved,TestTaildropFileClientDeleted,TestTaildropFileJustReceived,TestTaildropFilePartial…|同 ea89e5ba4 ≈24ca2e998|回归入口|
|1260 e2acb7896|lxd/daemonconfig_sections_test.go|M +5/−1|TestDaemonConfigSections|同 ea89e5ba4|回归入口|
|1260 e2acb7896|lxd/dirs_test.go|M +1/−1|TestDaemonDirsRefused|改 ea89e5ba4|回归入口|
|1260 e2acb7896|lxd/dirs_unix_test.go|M +28/−0|TestTailscaleNodeDirsPermissions,TestCoreLogLeavesFIFO|改 ea89e5ba4|回归入口|
|1260 e2acb7896|lxd/tailscale_dirs_test.go|M +21/−0|TestTailscaleDeleteRemovesTaildropFolder|同 ea89e5ba4|回归入口|
|1262 eb03b47ee|lxd/update_config_test.go|A +76/−0|TestUpdateRestoresDaemonConfig,TestConvertedConfigWrittenWithoutCore|同 ea89e5ba4 ≈24ca2e998|回归入口|
|1265 ea89e5ba4|cmd/sing-box/cmd_lxd_lx_test.go|M +25/−12|TestEnterStateDirOnEverySystem,TestEnterCoreDirOnEverySystem,TestEnterStateDirRefusesFile,TestEnterCoreDirRefusesFile|改 24ca2e998 ≈24ca2e998|回归入口|
|1265 ea89e5ba4|lxd/admin_test.go|M +9/−0|TestAdminInfoEndpoint|改 24ca2e998 ≈24ca2e998|回归入口|
|1265 ea89e5ba4|lxd/corelog_test.go|A +124/−0|TestCoreLogOutput,TestCoreLogRotatesBySize,TestCoreLogRotatesByAge,TestCoreLogLeavesOthers|改 24ca2e998 ≈24ca2e998|回归入口|
|1265 ea89e5ba4|lxd/daemonconfig_sections_test.go|A +274/−0|TestDaemonConfigSections,TestDaemonConfigSectionsOrder,TestDaemonConfigOldForm,TestDaemonConfigBothForms,TestDaemonConfigWrittenAfterStarted…|同 24ca2e998 ≈24ca2e998|回归入口|
|1265 ea89e5ba4|lxd/daemonconfig_test.go|M +1/−0|TestDaemonConfigRoundTrip|同 24ca2e998 ≈24ca2e998|回归入口|
|1265 ea89e5ba4|lxd/dirs_test.go|A +214/−0|TestDaemonDirsDefaults,TestDaemonDirsAbsoluteAndRelative,TestDaemonDirsRefused,TestDaemonDirsCase,TestDaemonDirsTaildropFallback…|改 24ca2e998 ≈24ca2e998|回归入口|
|1265 ea89e5ba4|lxd/dirs_unix_test.go|A +101/−0|TestDaemonDirsTaildropForeignOwner,TestDaemonDirsPermissions,TestTailscaleNodeDirsPermissions,TestCoreLogLeavesFIFO|改 24ca2e998 ≈24ca2e998|回归入口|
|1265 ea89e5ba4|lxd/tailscale_dirs_test.go|A +130/−0|TestTailscaleGCRemovesTaildropFolder,TestTailscaleGCStateOff,TestTaildropRetentionOnlyInTaildropDir,TestTailscaleGCExplicitZoneKeepsAll,TestTailscaleWarningsOnlyOnApply…|同 24ca2e998 ≈24ca2e998|回归入口|
|1265 ea89e5ba4|lxd/tailscale_gc_test.go|M +20/−2|useTailscaleDirs,newGCTest,record,inboxRecord|同 24ca2e998 ≈24ca2e998|回归入口|
|1265 ea89e5ba4|lxd/tailscale_path_test.go|M +80/−86|TestTailscalePathStateDirectory|改 24ca2e998 ≈24ca2e998|回归入口|
|1265 ea89e5ba4|lxd/tailscale_state_test.go|M +2/−2|newTailscaleStateTestController,TestTailscaleStateRootUnderUserSymlink|同 24ca2e998 ≈24ca2e998|回归入口|
|1265 ea89e5ba4|lxd/tailscale_taildrop_test.go|M +7/−7|newTaildropTest,TestTaildropFileNobodyRemoved,TestTaildropFileClientDeleted,TestTaildropFileJustReceived,TestTaildropFilePartial…|同 24ca2e998 ≈24ca2e998|回归入口|
|1265 ea89e5ba4|lxd/update_config_test.go|A +76/−0|TestUpdateRestoresDaemonConfig,TestConvertedConfigWrittenWithoutCore|同 24ca2e998 ≈24ca2e998|回归入口|
|1277 6f3a8743d|box_close_observer_lx_test.go|A +154/−0|TestBoxCloseWithoutObserver_LX,TestBoxCloseObserved_LX,TestBoxCloseObservedInFailedStart_LX,TestBoxCloseObserverRemoved_LX|同 7a8369c7c ≈24ca2e998|回归入口|
|1277 6f3a8743d|common/lxclosewatch/reported_test.go|A +130/−0|TestReportedAfterTheReportIsWritten,TestReportedWaitsForTheInnerWatchdog,TestReportedWhenTheUnreportedWatchdogStops,TestReportedNotAfterEverythingReturned,TestReportedCancelled…|同 7a8369c7c ≈24ca2e998|回归入口|
|1277 6f3a8743d|lxd/close_deadline_test.go|A +802/−0|TestCoreCloseDeadlinePerOperation,TestCoreCloseDeadlineExitsAfterWatchdogReport,TestCoreCloseDeadlineHardLimit,TestCoreCloseDeadlineCloseInTime,TestCoreCloseDeadlineExitNotHeldByWrites…|改 7a8369c7c ≈24ca2e998|回归入口|
|1278 c4bfec554|lxd/service_linux_test.go|M +1/−1|TestProcdRecipeContents|改 7a8369c7c ≈24ca2e998|回归入口|
|1280 7a8369c7c|box_close_observer_lx_test.go|A +154/−0|TestBoxCloseWithoutObserver_LX,TestBoxCloseObserved_LX,TestBoxCloseObservedInFailedStart_LX,TestBoxCloseObserverRemoved_LX|同 24ca2e998 ≈24ca2e998|回归入口|
|1280 7a8369c7c|common/lxclosewatch/reported_test.go|A +130/−0|TestReportedAfterTheReportIsWritten,TestReportedWaitsForTheInnerWatchdog,TestReportedWhenTheUnreportedWatchdogStops,TestReportedNotAfterEverythingReturned,TestReportedCancelled…|同 24ca2e998 ≈24ca2e998|回归入口|
|1280 7a8369c7c|lxd/close_deadline_test.go|A +802/−0|TestCoreCloseDeadlinePerOperation,TestCoreCloseDeadlineExitsAfterWatchdogReport,TestCoreCloseDeadlineHardLimit,TestCoreCloseDeadlineCloseInTime,TestCoreCloseDeadlineExitNotHeldByWrites…|改 24ca2e998 ≈24ca2e998|回归入口|
|1280 7a8369c7c|lxd/service_linux_test.go|M +1/−1|TestProcdRecipeContents|改 24ca2e998 ≈24ca2e998|回归入口|
|1295 24ca2e998|box_close_observer_lx_test.go|A +154/−0|TestBoxCloseWithoutObserver_LX,TestBoxCloseObserved_LX,TestBoxCloseObservedInFailedStart_LX,TestBoxCloseObserverRemoved_LX|同  ≈7a8369c7c|回归入口|
|1295 24ca2e998|cmd/sing-box/cmd_lxd_lx_test.go|M +25/−12|TestEnterStateDirOnEverySystem,TestEnterCoreDirOnEverySystem,TestEnterStateDirRefusesFile,TestEnterCoreDirRefusesFile|改 4b68e2fc4 ≈ea89e5ba4|回归入口|
|1295 24ca2e998|common/lxclosewatch/reported_test.go|A +130/−0|TestReportedAfterTheReportIsWritten,TestReportedWaitsForTheInnerWatchdog,TestReportedWhenTheUnreportedWatchdogStops,TestReportedNotAfterEverythingReturned,TestReportedCancelled…|同  ≈7a8369c7c|回归入口|
|1295 24ca2e998|lxd/admin_test.go|M +9/−0|TestAdminInfoEndpoint|改 0260fb79f ≈ea89e5ba4|回归入口|
|1295 24ca2e998|lxd/close_deadline_test.go|A +802/−0|TestCoreCloseDeadlinePerOperation,TestCoreCloseDeadlineExitsAfterWatchdogReport,TestCoreCloseDeadlineHardLimit,TestCoreCloseDeadlineCloseInTime,TestCoreCloseDeadlineExitNotHeldByWrites…|改 ae85329d1 ≈7a8369c7c|回归入口|
|1295 24ca2e998|lxd/corelog_test.go|A +124/−0|TestCoreLogOutput,TestCoreLogRotatesBySize,TestCoreLogRotatesByAge,TestCoreLogLeavesOthers|改 dd9bb553f ≈ea89e5ba4|回归入口|
|1295 24ca2e998|lxd/daemonconfig_sections_test.go|A +274/−0|TestDaemonConfigSections,TestDaemonConfigSectionsOrder,TestDaemonConfigOldForm,TestDaemonConfigBothForms,TestDaemonConfigWrittenAfterStarted…|同  ≈ea89e5ba4|回归入口|
|1295 24ca2e998|lxd/daemonconfig_test.go|M +1/−0|TestDaemonConfigRoundTrip|同  ≈ea89e5ba4|回归入口|
|1295 24ca2e998|lxd/dirs_test.go|A +214/−0|TestDaemonDirsDefaults,TestDaemonDirsAbsoluteAndRelative,TestDaemonDirsRefused,TestDaemonDirsCase,TestDaemonDirsTaildropFallback…|改 0b7fa173f ≈ea89e5ba4|回归入口|
|1295 24ca2e998|lxd/dirs_unix_test.go|A +101/−0|TestDaemonDirsTaildropForeignOwner,TestDaemonDirsPermissions,TestTailscaleNodeDirsPermissions,TestCoreLogLeavesFIFO|改 0b7fa173f ≈ea89e5ba4|回归入口|
|1295 24ca2e998|lxd/service_linux_test.go|M +1/−1|TestProcdRecipeContents|改 e379e6e79 ≈7a8369c7c|回归入口|
|1295 24ca2e998|lxd/tailscale_dirs_test.go|A +130/−0|TestTailscaleGCRemovesTaildropFolder,TestTailscaleGCStateOff,TestTaildropRetentionOnlyInTaildropDir,TestTailscaleGCExplicitZoneKeepsAll,TestTailscaleWarningsOnlyOnApply…|同  ≈ea89e5ba4|回归入口|
|1295 24ca2e998|lxd/tailscale_gc_test.go|M +20/−2|useTailscaleDirs,newGCTest,record,inboxRecord|同  ≈ea89e5ba4|回归入口|
|1295 24ca2e998|lxd/tailscale_path_test.go|M +80/−86|TestTailscalePathStateDirectory|改 0b7fa173f ≈ea89e5ba4|回归入口|
|1295 24ca2e998|lxd/tailscale_state_test.go|M +2/−2|newTailscaleStateTestController,TestTailscaleStateRootUnderUserSymlink|同  ≈ea89e5ba4|回归入口|
|1295 24ca2e998|lxd/tailscale_taildrop_test.go|M +7/−7|newTaildropTest,TestTaildropFileNobodyRemoved,TestTaildropFileClientDeleted,TestTaildropFileJustReceived,TestTaildropFilePartial…|同  ≈ea89e5ba4|回归入口|
|1295 24ca2e998|lxd/update_config_test.go|A +76/−0|TestUpdateRestoresDaemonConfig,TestConvertedConfigWrittenWithoutCore|同  ≈ea89e5ba4|回归入口|
|1303 bf1757efc|transport/wireguard/device_stack_flows_lx_test.go|A +92/−0|TestActiveTCPFlows_quietConnectionCounts|离 1b03f465c|回归入口|
|1305 821ba641e|transport/http/client_h3_lx_test.go|A +145/−0|TestLXConnectHandshakeBoundedHTTP3,TestLXConnectHandshakeBoundLeavesTunnelHTTP3|改 8cf1a3809|回归入口|
|1306 5a394734d|transport/http/handshake_outage_lx_test.go|A +417/−0|TestLXConnectOutagePartialResponse,TestLXConnectOutage503,TestLXConnectOutageCallerCancel,TestLXConnectOutageCallerDeadlineFirst,TestLXConnectOutageBufferedBytesSurvive…|改 8cf1a3809|回归入口|
|1307 7a11c20dd|protocol/group/urltest_rr_coverage_lx_test.go|M +16/−9|TestRRCov_outcomeClassesByPlatform|改 d14f5adcd|回归入口|
|1308 1b03f465c|transport/wireguard/device_stack_flows_lx_test.go|M +88/−0|TestActiveTCPFlows_peerOpenedConnectionCounts|离 b7cc4b827|回归入口|
|1309 8cf1a3809|transport/http/client_h3_lx_test.go|M +29/−0|TestLXConnectHandshakeBoundSparesDialHTTP3|改 a9ed5b201|回归入口|
|1309 8cf1a3809|transport/http/handshake_outage_lx_test.go|M +42/−0|TestLXConnectHandshakeBoundSparesDial|改 a9ed5b201|回归入口|
|1311 7403bad4c|protocol/tailscale/taildrop_owner_lx_test.go|A +248/−0|TestTaildropHookSetsModeOnPartialAndFinal_LX,TestTaildropHookRepeatsOnResumedReceive_LX,TestTaildropHookFailureFailsReceive_LX,TestTaildropWithoutHookKeepsUpstreamMode_LX,TestTaildropHookGivesFileToOwner_LX…|离 a1b70b8fc|回归入口|
|1312 6d9b72470|lxd/trustdir_test.go|A +200/−0|TestTrustWalk,TestTrustProblemAdvice,TestMakeTrustedDirCreatesTail,TestMakeTrustedDirCreatesNothingBelowAFailure|同 a1b70b8fc ≈a1b70b8fc|回归入口|
|1314 0b7fa173f|lxd/dirs_test.go|M +75/−9|TestDaemonDirsTaildropFallback,TestDaemonDirsTaildropOff,TestDaemonDirsTaildropOverlap|改 4b68e2fc4|回归入口|
|1314 0b7fa173f|lxd/dirs_unix_test.go|M +11/−25|TestDaemonDirsTaildropForeignOwner|改 4b68e2fc4|回归入口|
|1314 0b7fa173f|lxd/taildrop_owner_test.go|A +212/−0|TestTaildropOwnerKey,TestTaildropDirectoryRejected,TestTaildropOffInCoreCopy|同 a1b70b8fc ≈a1b70b8fc|回归入口|
|1314 0b7fa173f|lxd/taildrop_root_test.go|A +414/−0|TestTaildropRootOwnLayout,TestTaildropRootOwnerUnusable,TestTaildropRootClaimForeign,TestTaildropRootFolderChecks,TestTaildropRootStartPass…|改 4e3a10894|回归入口|
|1314 0b7fa173f|lxd/tailscale_path_test.go|M +6/−2|TestTailscalePathTaildropDirectory,TestTailscalePathCoreTextInZone|同 a1b70b8fc ≈a1b70b8fc|回归入口|
|1317 4b68e2fc4|cmd/sing-box/cmd_lxd_lx_test.go|M +8/−1|TestEnterCoreDirOnEverySystem,TestEnterCoreDirRefusesFile|改 a1b70b8fc ≈a1b70b8fc|回归入口|
|1317 4b68e2fc4|lxd/dirs_test.go|M +6/−2|TestDaemonDirsRefused|改 4e3a10894|回归入口|
|1317 4b68e2fc4|lxd/dirs_unix_test.go|M +8/−1|TestDaemonDirsPermissions|改 4e3a10894|回归入口|
|1317 4b68e2fc4|lxd/pathgate_test.go|A +499/−0|TestTrustGateEntries,TestTrustCoreDirUntrusted,TestTrustCoreDirBoot,TestTrustResourcesUntrusted,TestTrustTailscaleZoneUntrusted…|改 a3fd9fbc1|回归入口|
|1319 4e3a10894|lxd/dirs_test.go|M +5/−0|prepareDirsTest|改 e9cf66574|回归入口|
|1319 4e3a10894|lxd/dirs_unix_test.go|M +0/−5|TestDaemonDirsPermissions|改 a1b70b8fc|回归入口|
|1319 4e3a10894|lxd/taildrop_root_test.go|M +4/−1|TestTaildropRootClaimForeign|同 a1b70b8fc|回归入口|
|1321 a3fd9fbc1|lxd/pathgate_test.go|M +48/−1|TestTrustDaemonLogChoice|改 a1b70b8fc|回归入口|
|1321 a3fd9fbc1|lxd/pathgate_windows_test.go|A +38/−0|TestTrustJunctionWindows|同 a1b70b8fc ≈a1b70b8fc|回归入口|
|1323 e379e6e79|lxd/listenmulti_lx_test.go|M +5/−1|TestRunServesEveryConfiguredAddress|改 e9cf66574|回归入口|
|1323 e379e6e79|lxd/service_linux_test.go|M +2/−1|TestProcdRecipeContents,TestSystemdRecipeContents|改 a1b70b8fc ≈a1b70b8fc|回归入口|
|1323 e379e6e79|lxd/startwait_test.go|A +203/−0|TestWaitStartFixed,TestWaitStartLimit,TestWaitStartStopped,TestListenWaitsForHeldPort,TestListenWaitLimitAndStop…|改 9486f96af|回归入口|
|1324 e9cf66574|lxd/dirs_test.go|M +15/−0|TestDaemonDirsTaildropOff|同 a1b70b8fc|回归入口|
|1324 e9cf66574|lxd/listenmulti_lx_test.go|M +33/−0|TestRunStopWhileWaitingForAddress|同 a1b70b8fc|回归入口|
|1326 9486f96af|lxd/startwait_test.go|M +10/−1|TestWaitStartFixed|同 a1b70b8fc|回归入口|
|1326 9486f96af|lxd/update_lowspace_test.go|M +10/−0|TestLowSpaceRollsBack|改 75e1185f4|回归入口|
|1326 9486f96af|lxd/update_test.go|M +6/−0|TestUpdateWaitsForCore|改 75e1185f4|回归入口|
|1328 75e1185f4|lxd/update_lowspace_test.go|M +0/−10|TestLowSpaceRollsBack|改 31effd5ee|回归入口|
|1328 75e1185f4|lxd/update_test.go|M +0/−6|TestUpdateWaitsForCore|改 31effd5ee|回归入口|
|1331 a1b70b8fc|cmd/sing-box/cmd_lxd_lx_test.go|M +8/−1|TestEnterCoreDirOnEverySystem,TestEnterCoreDirRefusesFile|改 158710647 ≈4b68e2fc4|回归入口|
|1331 a1b70b8fc|lxd/dirs_test.go|M +101/−11|TestDaemonDirsTaildropFallback,TestDaemonDirsTaildropOff,TestDaemonDirsTaildropOverlap|同 |回归入口|
|1331 a1b70b8fc|lxd/dirs_unix_test.go|M +14/−26|TestDaemonDirsTaildropForeignOwner|改 0ae2b66ea|回归入口|
|1331 a1b70b8fc|lxd/listenmulti_lx_test.go|M +38/−1|TestRunStopWhileWaitingForAddress|同 |回归入口|
|1331 a1b70b8fc|lxd/pathgate_test.go|A +546/−0|TestTrustGateEntries,TestTrustCoreDirUntrusted,TestTrustCoreDirBoot,TestTrustResourcesUntrusted,TestTrustTailscaleZoneUntrusted…|改 e96efa74a|回归入口|
|1331 a1b70b8fc|lxd/pathgate_windows_test.go|A +38/−0|TestTrustJunctionWindows|同  ≈a3fd9fbc1|回归入口|
|1331 a1b70b8fc|lxd/service_linux_test.go|M +2/−1|TestProcdRecipeContents,TestSystemdRecipeContents|改 3b33f6a3f ≈e379e6e79|回归入口|
|1331 a1b70b8fc|lxd/startwait_test.go|A +212/−0|TestWaitStartFixed,TestWaitStartLimit,TestWaitStartStopped,TestListenWaitsForHeldPort,TestListenWaitLimitAndStop…|同 |回归入口|
|1331 a1b70b8fc|lxd/taildrop_owner_test.go|A +212/−0|TestTaildropOwnerKey,TestTaildropDirectoryRejected,TestTaildropOffInCoreCopy|同  ≈0b7fa173f|回归入口|
|1331 a1b70b8fc|lxd/taildrop_root_test.go|A +417/−0|TestTaildropRootOwnLayout,TestTaildropRootOwnerUnusable,TestTaildropRootClaimForeign,TestTaildropRootFolderChecks,TestTaildropRootStartPass…|同 |回归入口|
|1331 a1b70b8fc|lxd/tailscale_path_test.go|M +6/−2|TestTailscalePathTaildropDirectory,TestTailscalePathCoreTextInZone|同  ≈0b7fa173f|回归入口|
|1331 a1b70b8fc|lxd/trustdir_test.go|A +200/−0|TestTrustWalk,TestTrustProblemAdvice,TestMakeTrustedDirCreatesTail,TestMakeTrustedDirCreatesNothingBelowAFailure|同  ≈6d9b72470|回归入口|
|1331 a1b70b8fc|protocol/tailscale/taildrop_owner_lx_test.go|A +248/−0|TestTaildropHookSetsModeOnPartialAndFinal_LX,TestTaildropHookRepeatsOnResumedReceive_LX,TestTaildropHookFailureFailsReceive_LX,TestTaildropWithoutHookKeepsUpstreamMode_LX,TestTaildropHookGivesFileToOwner_LX…|离 ea56f6e19|回归入口|
|1336 e96efa74a|lxd/pathgate_test.go|M +53/−0|TestTaildropOffInPathProblems|同 2f4763024 ≈2f4763024|回归入口|
|1338 2f4763024|lxd/pathgate_test.go|M +53/−0|TestTaildropOffInPathProblems|同  ≈e96efa74a|回归入口|
|1339 22f0a8c5b|dns/transport/udp_first_pair_lx_test.go|M +49/−0|TestLxUDPResetUnderInFlightQuery,TestLxUDPCloseUnderInFlightQuery|同 457162515 ≈457162515|回归入口|
|1341 457162515|dns/transport/udp_first_pair_lx_test.go|M +49/−0|TestLxUDPResetUnderInFlightQuery,TestLxUDPCloseUnderInFlightQuery|同  ≈22f0a8c5b|回归入口|
|1345 8bc288a08|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 4ff7b16ad ≈e784ce5a6|回归入口|
|1345 8bc288a08|test/go.sum|M +2/−2||改 4ff7b16ad ≈e784ce5a6|回归入口|
|1347 4ff7b16ad|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 e784ce5a6 ≈e784ce5a6|回归入口|
|1347 4ff7b16ad|test/go.sum|M +2/−2||改 e784ce5a6 ≈e784ce5a6|回归入口|
|1350 ae85329d1|lxd/close_deadline_test.go|M +4/−1|newDeadlineHarness|改 e784ce5a6 ≈e0adbc4f7|回归入口|
|1351 7a94f6eca|protocol/masque/connect_bound_lx_test.go|A +259/−0|TestH3ConnectExchangeBounded,TestH3ConnectExchangeHonoursCaller,TestH3ConnectExchangeBoundLeavesTunnel|离 296a4c286|回归入口|
|1352 296a4c286|protocol/masque/connect_bound_lx_test.go|M +86/−0|TestH2ConnectExchangeBounded|离 ab7964f08|回归入口|
|1355 ab7964f08|protocol/masque/connect_bound_lx_test.go|M +41/−0|TestAutoConnectExchangeBoundedWhenH2Fails|离 e0adbc4f7|回归入口|
|1359 94be29729|common/tls/reality_client_version_lx_test.go|A +228/−0|TestLxRealityClientVersionOnWire,TestLxRealityClientVersionRejected,TestLxRealityClientVersionJSON,TestLxRealityClientVersionAgainstServerBounds|同 d9ec8e68f ≈e0adbc4f7|回归入口|
|1363 e784ce5a6|lxd/close_deadline_test.go|M +4/−1|newDeadlineHarness|改 e0adbc4f7 ≈e0adbc4f7|回归入口|
|1363 e784ce5a6|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 023ef0c2f ≈4ff7b16ad|回归入口|
|1363 e784ce5a6|test/go.sum|M +2/−2||改 023ef0c2f ≈4ff7b16ad|回归入口|
|1365 d9ec8e68f|common/tls/reality_client_version_lx_test.go|A +228/−0|TestLxRealityClientVersionOnWire,TestLxRealityClientVersionRejected,TestLxRealityClientVersionJSON,TestLxRealityClientVersionAgainstServerBounds|同 e0adbc4f7 ≈e0adbc4f7|回归入口|
|1370 e0adbc4f7|common/tls/reality_client_version_lx_test.go|A +228/−0|TestLxRealityClientVersionOnWire,TestLxRealityClientVersionRejected,TestLxRealityClientVersionJSON,TestLxRealityClientVersionAgainstServerBounds|同  ≈d9ec8e68f|回归入口|
|1370 e0adbc4f7|lxd/close_deadline_test.go|M +4/−1|newDeadlineHarness|改 bacf32521 ≈e784ce5a6|回归入口|
|1370 e0adbc4f7|protocol/masque/connect_bound_lx_test.go|A +386/−0|TestH3ConnectExchangeBounded,TestH3ConnectExchangeHonoursCaller,TestH3ConnectExchangeBoundLeavesTunnel,TestH2ConnectExchangeBounded,TestAutoConnectExchangeBoundedWhenH2Fails|离 8bd6f31c8|回归入口|
|1374 f47828596|experimental/libbox/platform_retain_lx_test.go|A +278/−0|TestInterfaceMonitorPlatformDoesNotPinInstance,TestInterfaceMonitorProxyAfterClose,TestPlatformTunOptionsDropInstanceObjects,TestPlatformDNSExchangeDoesNotPinQueryContext,TestStopStartPlatformDoesNotPinInstance|改 f5953c330 ≈59d8a9e28|回归入口|
|1375 f5953c330|experimental/libbox/platform_retain_lx_test.go|A +278/−0|TestInterfaceMonitorPlatformDoesNotPinInstance,TestInterfaceMonitorProxyAfterClose,TestPlatformTunOptionsDropInstanceObjects,TestPlatformDNSExchangeDoesNotPinQueryContext,TestStopStartPlatformDoesNotPinInstance|改 0eed30b5a ≈59d8a9e28|回归入口|
|1376 0eed30b5a|experimental/libbox/platform_retain_lx_test.go|A +278/−0|TestInterfaceMonitorPlatformDoesNotPinInstance,TestInterfaceMonitorProxyAfterClose,TestPlatformTunOptionsDropInstanceObjects,TestPlatformDNSExchangeDoesNotPinQueryContext,TestStopStartPlatformDoesNotPinInstance|改 59d8a9e28 ≈59d8a9e28|回归入口|
|1379 59d8a9e28|experimental/libbox/platform_retain_lx_test.go|A +278/−0|TestInterfaceMonitorPlatformDoesNotPinInstance,TestInterfaceMonitorProxyAfterClose,TestPlatformTunOptionsDropInstanceObjects,TestPlatformDNSExchangeDoesNotPinQueryContext,TestStopStartPlatformDoesNotPinInstance|改 a9ed5b201 ≈0eed30b5a|回归入口|
|1385 0efb6c317|lxd/clientinfo_test.go|M +4/−4|TestClientInfoMergesProvidersInPriorityOrder|改 3eeabb2ec ≈3eeabb2ec|回归入口|
|1395 f350f3a0f|protocol/wireguard/start_budget_deadlock_lx_test.go|A +104/−0|TestManagerStart_rebuildWaitingOnBudget|同 2f11bfb0c ≈2f11bfb0c|回归入口|
|1401 023ef0c2f|test/clash_test.go|M +0/−60|init|改 a392041f7 ≈bc74b2031|回归入口|
|1401 023ef0c2f|test/docker_test.go|M +12/−0|startDockerContainer|同 a14fccf20 ≈bc74b2031|回归入口|
|1401 023ef0c2f|test/go.mod|M +1/−1|indirect → indirect|改 383b046cb ≈bc74b2031|回归入口|
|1401 023ef0c2f|test/go.sum|M +2/−2||改 383b046cb ≈bc74b2031|回归入口|
|1404 9855469ef|common/httpclient/apple_transport_darwin_test.go|M +2/−2|TestNewAppleSessionConfig|改 74dfc6182 ≈1368245f2|回归入口|
|1405 dbf234751|common/srs/compat_test.go|M +2/−2|TestPrefixCompat|改 24d668ffe ≈071056b98|回归入口|
|1407 24d668ffe|common/srs/compat_test.go|M +7/−9|oldReadIPSet,TestIPSetCompat|同 eedc6826f ≈9018ba8aa|回归入口|
|1407 24d668ffe|common/srs/mmap_test.go|A +80/−0|TestMmapMatchesSource|改 3a350c2d9 ≈9018ba8aa|回归入口|
|1407 24d668ffe|route/rule/rule_set_update_validation_test.go|M +7/−2|〔略〕|同 35a4b1842 ≈9018ba8aa|回归入口|
|1412 3bc029c77|common/process/socket_diag_linux_test.go|M +2/−2|TestLinuxSearcherFindProcessInfo|改 5f61e4bfc ≈c896a3dfa|回归入口|
|1415 383b046cb|test/endpoint_udp_nat_test.go|M +11/−6|TestOpenConnectEndpointUDPNATDataPlane,testEndpointUDPNATDataPlane,writeEndpointUDPPacket,endpointUDPPacketBuffer|改 0b2ee2b4f ≈ea1d4fbac|回归入口|
|1415 383b046cb|test/go.mod|M +53/−47|v0.61.0-sing → v0.9.7-0.202 → v0.66.0-sing → v0.9.7-0.202 → v0.7.2-0.202 → v0.7.2-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → v0.2.2-0.202 → v0.9.7-0.202 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../sing-t → ../../tailsc|改 4b95aeefe|回归入口|
|1415 383b046cb|test/go.sum|M +102/−103||改 4b95aeefe|回归入口|
|1415 383b046cb|test/openconnect_test.go|M +7/−0|TestOpenConnectDockerInterop,openConnectInstanceOptions|改 10b0c6df0 ≈ea1d4fbac|回归入口|
|1415 383b046cb|test/wireguard_test.go|A +161/−0|TestWireGuardEndpointDataPlane|改 10b0c6df0 ≈ea1d4fbac|回归入口|
|1416 4b95aeefe|test/go.mod|M +35/−39|v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../tailsc|改 a392041f7 ≈9355cdcad|回归入口|
|1416 4b95aeefe|test/go.sum|M +77/−78||改 5b83e79ed ≈9355cdcad|回归入口|
|1416 4b95aeefe|test/tailcat_test.go|A +288/−0|TestTailcat|改 bd358c670 ≈0dc59c075|回归入口|
|1421 a392041f7|test/clash_test.go|M +4/−3|testLargeDataWithPacketConnSize|同 a14fccf20 ≈736f6d227|回归入口|
|1421 a392041f7|test/go.mod|M +1/−1|v1.8.14 → indirect|改 5b83e79ed ≈736f6d227|回归入口|
|1421 a392041f7|test/http_forward_test.go|A +526/−0|TestHTTPForwardKeepAlive,TestHTTPForwardChunked,TestHTTPForwardEarlyHints,TestHTTPForwardWebSocket,TestHTTPForwardConnect…|改 2c8be1ce8 ≈736f6d227|回归入口|
|1421 a392041f7|test/http_h2_test.go|A +635/−0|TestHTTPInboundHTTP2,TestHTTPOutboundHTTP2,TestHTTPSelfTLS,TestHTTPForwardEarlyResponse,TestHTTPInboundHTTP2Cleartext…|改 2c8be1ce8 ≈736f6d227|回归入口|
|1421 a392041f7|test/http_h3_test.go|A +373/−0|TestHTTPInboundHTTP3,TestHTTPInboundConnectUDPHTTP3,TestHTTPOutboundHTTP3,TestHTTPOutboundHTTP3Fallback,TestHTTPOutboundHTTP3NoFallback…|改 2c8be1ce8 ≈736f6d227|回归入口|
|1421 a392041f7|test/http_json_test.go|A +56/−0|TestHTTPJSONConfig|同 2c8be1ce8 ≈736f6d227|回归入口|
|1421 a392041f7|test/http_udp_test.go|A +371/−0|TestHTTPInboundConnectUDP,TestHTTPInboundConnectUDPHTTP2,TestHTTPOutboundUDP,TestHTTPOutboundUDPHTTP2,TestHTTPOutboundUDPIPv6Path…|改 52822cc2e ≈736f6d227|回归入口|
|1421 a392041f7|test/wrapper_test.go|M +2/−2|TestOptionsWrapper|同 2c8be1ce8 ≈736f6d227|回归入口|
|1422 0b2ee2b4f|test/endpoint_udp_nat_test.go|M +24/−80|TestOpenVPNEndpointUDPNATDataPlane,TestOpenConnectEndpointUDPNATDataPlane,TestEndpointDeviceUDPNATDataPlane|改 10b0c6df0 ≈93ac25d89|回归入口|
|1422 0b2ee2b4f|test/masque_test.go|A +287/−0|TestMASQUESelfToSelf,TestMASQUEVersionFallback,TestMASQUEAdvertiseRoutes,TestMASQUENoRoute,TestMASQUEPacketTooBig…|改 c0a7b0242 ≈93ac25d89|回归入口|
|1423 74dfc6182|common/httpclient/apple_transport_darwin_test.go|M +77/−21|TestAppleTransportVerifyPublicKeySHA256,TestAppleTransportVerifyPinnedCertificate,TestAppleTransportPinnedCertificate|改 0a2101b86 ≈ece76e0cb|回归入口|
|1423 74dfc6182|common/tls/pinned_certificate_test.go|A +175/−0|TestClientCertificateSHA256,TestServerClientCertificateSHA256|同 9a8935de4 ≈d1979042c|回归入口|
|1423 74dfc6182|common/tls/windows_client_test.go|M +38/−0|TestWindowsClientHandshakeHonorsCertificatePinSuccess,TestWindowsClientHandshakeHonorsCertificatePinFailure|改 9a8935de4 ≈d1979042c|回归入口|
|1424 52822cc2e|test/http_udp_test.go|M +0/−35|TestHTTPInboundConnectUDPHTTP2|改 2f30a5213 ≈fdbdb5cad|回归入口|
|1427 3a350c2d9|common/srs/mmap_test.go|M +7/−2|TestMmapMatchesSource|改 4634b830c ≈83780b4a1|回归入口|
|1427 3a350c2d9|route/rule/rule_set_semantics_test.go|M +10/−2|addOtherItem,addDestinationRegexItem,addDestinationPortRangeItem,parsePrefixables|改 4634b830c ≈83780b4a1|回归入口|
|1431 5b83e79ed|test/go.mod|M +1/−1|indirect → indirect|改 90d232c69 ≈d61d0b24e|回归入口|
|1431 5b83e79ed|test/go.sum|M +2/−2||改 90d232c69 ≈d61d0b24e|回归入口|
|1438 90d232c69|test/go.mod|M +1/−3|indirect → indirect → ../../sing-t|改 f918184bd ≈70074bf72|回归入口|
|1438 90d232c69|test/go.sum|M +4/−2||改 f918184bd ≈70074bf72|回归入口|
|1456 f918184bd|test/go.mod|M +25/−25|1.26.0 → 1.26.11 → v0.1.1-0.202 → v0.1.1-0.202 → v1.102.1-sin → v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 e4081db13 ≈0e64605d2|回归入口|
|1456 f918184bd|test/go.sum|M +56/−58||改 e4081db13|回归入口|
|1457 4634b830c|common/srs/mmap_test.go|M +4/−5|TestMmapMatchesSource|同 35a4b1842 ≈4890364d6|回归入口|
|1457 4634b830c|route/rule/rule_set_semantics_test.go|M +1/−1|addDestinationPortRangeItem|同 6fd308120 ≈4890364d6|回归入口|
|1460 e4081db13|test/go.mod|M +24/−22|v1.8.14 → v1.8.15 → v1.102.1-sin → v1.106.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 3f29a4013 ≈8c612153d|回归入口|
|1460 e4081db13|test/go.sum|M +56/−53||改 3f29a4013 ≈8c612153d|回归入口|
|1465 d165e8afa|option/rule_action_test.go|M +45/−0|TestRouteOptionsActionRejectsUnknownFields,TestRouteOptionsFallbackDelayCompatAndDeprecation|同 adbfaf7bd ≈28b84435e|回归入口|
|1471 3f29a4013|test/go.mod|M +1/−1|indirect → indirect|改 68b0748fe ≈d0d332a7e|回归入口|
|1471 3f29a4013|test/go.sum|M +2/−2||改 68b0748fe ≈d0d332a7e|回归入口|
|1472 68b0748fe|test/go.mod|M +1/−1|indirect → indirect|改 9d254e0be ≈6ddcfb685|回归入口|
|1472 68b0748fe|test/go.sum|M +2/−2||改 9d254e0be ≈6ddcfb685|回归入口|
|1473 9d254e0be|test/go.mod|M +3/−3|indirect → indirect → indirect → indirect → indirect → indirect|改 77ac7599a ≈10cbb54ff|回归入口|
|1473 9d254e0be|test/go.sum|M +6/−6||改 77ac7599a ≈10cbb54ff|回归入口|
|1474 77ac7599a|test/go.mod|M +1/−1|v0.2.2-0.202 → v0.2.2-0.202|改 670558e3e ≈cea6668f6|回归入口|
|1474 77ac7599a|test/go.sum|M +2/−2||改 670558e3e ≈cea6668f6|回归入口|
|1475 670558e3e|test/go.mod|M +1/−1|indirect → indirect|改 8eb86a489 ≈b147eb5c1|回归入口|
|1475 670558e3e|test/go.sum|M +2/−2||改 8eb86a489 ≈b147eb5c1|回归入口|
|1476 8eb86a489|test/go.mod|M +1/−1|v1.106.1-sin → v1.106.3-sin|改 ae97ff2fd ≈b1da7d357|回归入口|
|1476 8eb86a489|test/go.sum|M +2/−2||改 ae97ff2fd ≈b1da7d357|回归入口|
|1483 5f61e4bfc|common/process/socket_diag_linux_test.go|M +2/−2|TestLinuxSearcherFindProcessInfo|同 a14fccf20 ≈b636f4b79|回归入口|
|1485 c0a7b0242|test/masque_test.go|M +88/−0|TestMASQUEHTTP2ConnectMode|改 a14fccf20 ≈1e4e09266|回归入口|
|1486 fba31e568|test/inbound_detour_test.go|M +4/−0|TestChainedInbound|改 a14fccf20 ≈6af46f778|回归入口|
|1489 ae97ff2fd|test/box_test.go|M +5/−1|startInstance|同 a14fccf20 ≈a236f2c5b|回归入口|
|1489 ae97ff2fd|test/go.mod|M +2/−0|v0.0.0-20261|改 cfa5502a9 ≈a236f2c5b|回归入口|
|1489 ae97ff2fd|test/go.sum|M +4/−0||改 cfa5502a9 ≈a236f2c5b|回归入口|
|1489 ae97ff2fd|test/ikev2_test.go|A +548/−0|TestIKEv2SelfToSelf,TestIKEv2Status,TestIKEv2CertificateStore,TestIKEv2ServerName,TestIKEv2RemoteID…|改 a14fccf20 ≈a236f2c5b|回归入口|
|1490 cfa5502a9|test/go.mod|M +2/−2|v0.1.1-0.202 → v0.1.1-0.202 → indirect → indirect|改 a14fccf20|回归入口|
|1490 cfa5502a9|test/go.sum|M +4/−4||改 a14fccf20|回归入口|
|1495 2f30a5213|common/httpclient/http2_fallback_transport_test.go|M +2/−2|TestHTTP2FallbackAuthorityIsolation|离 a14fccf20 ≈a14fccf20|回归入口|
|1495 2f30a5213|test/http_udp_test.go|M +1/−2|TestHTTPOutboundUDPHTTP2|同 a14fccf20 ≈5fec816f2|回归入口|
|1499 a14fccf20|common/httpclient/http2_fallback_transport_test.go|M +2/−2|TestHTTP2FallbackAuthorityIsolation|离 0a2101b86 ≈2f30a5213|回归入口|
|1499 a14fccf20|common/process/socket_diag_linux_test.go|M +2/−2|TestLinuxSearcherFindProcessInfo|同 3578b7cb6 ≈b636f4b79|回归入口|
|1499 a14fccf20|protocol/masque/warp_lx_test.go|M +47/−27|TestApplyLXProfile,TestApplyLXProfileUnknown,TestApplyLXProfileCloudflareRejectsHTTP1|离 da1fd5502|回归入口|
|1499 a14fccf20|test/box_test.go|M +5/−1|startInstance|同 08eeb394d ≈a236f2c5b|回归入口|
|1499 a14fccf20|test/clash_test.go|M +0/−60|init|同 bc74b2031 ≈bc74b2031|回归入口|
|1499 a14fccf20|test/docker_test.go|M +12/−0|startDockerContainer|同 bc74b2031 ≈bc74b2031|回归入口|
|1499 a14fccf20|test/go.mod|M +6/−4|v0.1.1-0.202 → v0.0.0-20261 → v0.1.1-0.202 → v0.9.7-0.202 → v0.9.7-0.202 → indirect → indirect → indirect → indirect|改 34c699d50|回归入口|
|1499 a14fccf20|test/go.sum|M +12/−8||改 34c699d50|回归入口|
|1499 a14fccf20|test/http_udp_test.go|M +1/−2|TestHTTPOutboundUDPHTTP2|同 2c8be1ce8 ≈5fec816f2|回归入口|
|1499 a14fccf20|test/ikev2_test.go|A +548/−0|TestIKEv2SelfToSelf,TestIKEv2Status,TestIKEv2CertificateStore,TestIKEv2ServerName,TestIKEv2RemoteID…|改 08eeb394d ≈a236f2c5b|回归入口|
|1499 a14fccf20|test/inbound_detour_test.go|M +4/−0|TestChainedInbound|改 566cd9856 ≈6af46f778|回归入口|
|1499 a14fccf20|test/masque_test.go|M +88/−0|TestMASQUEHTTP2ConnectMode|改 102b4f6ee ≈1e4e09266|回归入口|
|1499 a14fccf20|transport/http/tunnel_lx_test.go|M +5/−6|DialContext,OpenTunnel,ReceiveDatagram,testTunnelRequest|离 da1fd5502|回归入口|
|1499 a14fccf20|transport/masque/client_lx_test.go|M +12/−54|TestClientTunnelProtocol,TestRequestOrApplyAddressStatic,TestRequestOrApplyAddressRequest|改 272dff826|回归入口|
|1499 a14fccf20|transport/v2raygrpclite/stream_error_test.go|M +9/−15|Read|离 a9ed5b201|回归入口|
|1499 a14fccf20|transport/v2rayhttp/stream_error_test.go|M +9/−15|Read|同 |回归入口|
|1504 ebf0cad3f|route/idle_suspend_stub_lx_test.go|M +70/−36|TestStartIdleSuspend_stubErrorsWhenOptionSet,TestStartIdleSuspend_stubIgnoresOptionSet,TestStartIdleSuspend_stubErrorsOnExplicitTeardownZero,TestStartIdleSuspend_stubWarnsOnExplicitTeardownZero,TestStartIdleSuspend_stubNoopWhenUnset…|同 21b18b9e8 ≈21b18b9e8|回归入口|
|1507 323ce3f75|protocol/openvpn/material_lx_test.go|A +84/−0|TestJoinInlineMaterial_CRLineEndsLoad,TestJoinInlineMaterial_UnchangedWithoutCR,TestMaterialSource_PathNotRead|同 9b969e06f ≈9b969e06f|回归入口|
|1512 b21ad4407|protocol/wireguard/endpoint_lazy_lx_test.go|M +0/−52|TestInitLazyBuild_fromContext|改 092a1de5a ≈092a1de5a|回归入口|
|1512 b21ad4407|protocol/wireguard/lazy_build_stub_lx_test.go|A +35/−0|TestInitLazyBuild_ignoredWithoutTag|同 092a1de5a ≈092a1de5a|回归入口|
|1512 b21ad4407|protocol/wireguard/lazy_build_tag_lx_test.go|A +62/−0|TestInitLazyBuild_fromContext|改 092a1de5a ≈092a1de5a|回归入口|
|1516 f41e4b025|route/conn_halfclose_idle_lx_test.go|A +434/−0|TestLxHalfCloseR4ClientFinishedSilentRemote,TestLxHalfCloseR7RemoteFinishedSilentClient,TestLxHalfCloseR2DataKeepsAlive,TestLxHalfCloseR5NormalCloseUnchanged,TestLxHalfCloseR6OnCloseOnceRace…|改 1b8a4605b ≈7515d04ce|回归入口|
|1519 1b8a4605b|route/conn_halfclose_idle_lx_test.go|M +8/−5|lxHCExpectEOF,TestLxHalfCloseR4ClientFinishedSilentRemote,TestLxHalfCloseR7RemoteFinishedSilentClient,TestLxHalfCloseR2DataKeepsAlive,TestLxHalfCloseT9SourceEOFAtHandshake|同 7515d04ce ≈7977ada1b|回归入口|
|1523 09def6881|route/conn_halfclose_idle_splice_lx_test.go|A +16/−0|TestLxHalfCloseSpliceLimitMatchesRoute|同 |回归入口|
|1536 da1fd5502|box_lx_sniff_guard_test.go|M +1/−1|TestSniffGuardNodeInfo|同 |回归入口|
|1536 da1fd5502|option/masque_client_lx_test.go|D +0/−75|TestMASQUEClientLXOptions,TestMASQUEClientLXOptionsMarshalOmitsEmpty,TestMASQUEClientLXOptionsUnknownKey|改 e62853dbb|回归入口|
|1536 da1fd5502|protocol/masque/client_lx_test.go|A +27/−0|TestApplyLXClientOptionsWithoutSniffGuard|同 |回归入口|
|1536 da1fd5502|protocol/masque/warp_keys_lx_test.go|D +0/−119|TestPrepareLXProfileCloudflare,TestPrepareLXProfileKeepsExplicit,TestPrepareLXProfileRejects|离 |回归入口|
|1536 da1fd5502|protocol/masque/warp_lx_test.go|D +0/−114|TestApplyLXProfile,TestApplyLXProfileUnknown,TestApplyLXProfileCloudflareRejectsHTTP1|离 |回归入口|
|1536 da1fd5502|transport/http/tunnel_lx_test.go|D +0/−282|TestOpenTunnelHTTP3ConnectBudget,TestOpenTunnelHTTP3ParentCancelled,TestOpenTunnelHTTP3ParentDeadlineFirst,TestOpenTunnelHTTP3PassThrough,TestOpenTunnelSilentHTTP3FallsBack…|离 |回归入口|
|1539 1990d2142|protocol/group/urltest_penalty_lx_test.go|M +22/−0|TestPenalty_W4_measureOutOfTime|改 be825e366 ≈be825e366|回归入口|
|1539 1990d2142|protocol/group/urltest_switch_log_lx_test.go|A +96/−0|TestSwitchLog_endOfRun,TestSwitchLog_afterComplaint|改 be825e366 ≈be825e366|回归入口|
|1541 2f11bfb0c|protocol/wireguard/start_budget_deadlock_lx_test.go|A +104/−0|TestManagerStart_rebuildWaitingOnBudget|同  ≈f350f3a0f|回归入口|
|1545 34c699d50|test/go.mod|M +17/−16|indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 bc74b2031|回归入口|
|1545 34c699d50|test/go.sum|M +21/−0||改 bc74b2031|回归入口|
|1547 bc74b2031|test/clash_test.go|M +0/−60|init|改 2c8be1ce8 ≈a14fccf20|回归入口|
|1547 bc74b2031|test/docker_test.go|M +12/−0|startDockerContainer|同  ≈a14fccf20|回归入口|
|1547 bc74b2031|test/go.mod|M +1/−1|indirect → indirect|改 00bebf442 ≈023ef0c2f|回归入口|
|1547 bc74b2031|test/go.sum|M +2/−2||改 00bebf442 ≈023ef0c2f|回归入口|
|1553 3eeabb2ec|lxd/clientinfo_test.go|M +4/−4|TestClientInfoMergesProvidersInPriorityOrder|改 ad6f3b67f ≈0efb6c317|回归入口|
|1556 21b18b9e8|route/idle_suspend_stub_lx_test.go|M +70/−36|TestStartIdleSuspend_stubErrorsWhenOptionSet,TestStartIdleSuspend_stubIgnoresOptionSet,TestStartIdleSuspend_stubErrorsOnExplicitTeardownZero,TestStartIdleSuspend_stubWarnsOnExplicitTeardownZero,TestStartIdleSuspend_stubNoopWhenUnset…|改  ≈ebf0cad3f|回归入口|
|1558 9b969e06f|protocol/openvpn/material_lx_test.go|A +84/−0|TestJoinInlineMaterial_CRLineEndsLoad,TestJoinInlineMaterial_UnchangedWithoutCR,TestMaterialSource_PathNotRead|同  ≈323ce3f75|回归入口|
|1563 092a1de5a|protocol/wireguard/endpoint_lazy_lx_test.go|M +0/−52|TestInitLazyBuild_fromContext|改 b7cc4b827 ≈b21ad4407|回归入口|
|1563 092a1de5a|protocol/wireguard/lazy_build_stub_lx_test.go|A +35/−0|TestInitLazyBuild_ignoredWithoutTag|同  ≈b21ad4407|回归入口|
|1563 092a1de5a|protocol/wireguard/lazy_build_tag_lx_test.go|A +62/−0|TestInitLazyBuild_fromContext|改 87186eb8d ≈b21ad4407|回归入口|
|1566 00bebf442|test/go.mod|M +1/−1|v0.1.1-0.202 → v0.1.1-0.202|改 f7e825881|回归入口|
|1566 00bebf442|test/go.sum|M +2/−2||改 f7e825881|回归入口|
|1568 f7e825881|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 ff7715f07|回归入口|
|1568 f7e825881|test/go.sum|M +2/−2||改 ff7715f07|回归入口|
|1569 ff7715f07|test/go.mod|M +0/−7|indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 9ac45583f|回归入口|
|1569 ff7715f07|test/go.sum|M +0/−20||改 9ac45583f|回归入口|
|1573 9ac45583f|test/go.mod|M +1/−1|indirect → indirect|改 e792a91e3|回归入口|
|1573 9ac45583f|test/go.sum|M +2/−2||改 e792a91e3|回归入口|
|1575 e792a91e3|test/go.mod|M +1/−1|indirect → indirect|改 4226bb92c|回归入口|
|1575 e792a91e3|test/go.sum|M +2/−2||改 4226bb92c|回归入口|
|1579 4226bb92c|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 e57ec9b9f|回归入口|
|1579 4226bb92c|test/go.sum|M +2/−2||改 e57ec9b9f|回归入口|
|1581 e57ec9b9f|test/go.mod|M +1/−1|indirect → indirect|改 9ab15aa20|回归入口|
|1581 e57ec9b9f|test/go.sum|M +2/−2||改 9ab15aa20|回归入口|
|1582 9ab15aa20|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 3ed7de139|回归入口|
|1582 9ab15aa20|test/go.sum|M +2/−2||改 3ed7de139|回归入口|
|1583 3ed7de139|test/go.mod|M +1/−1|indirect → indirect|改 ba8568727|回归入口|
|1583 3ed7de139|test/go.sum|M +2/−2||改 ba8568727|回归入口|
|1586 ba8568727|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 fedf2db21|回归入口|
|1586 ba8568727|test/go.sum|M +2/−2||改 fedf2db21|回归入口|
|1588 fedf2db21|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 bad847626|回归入口|
|1588 fedf2db21|test/go.sum|M +2/−2||改 bad847626|回归入口|
|1591 bad847626|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 1a4d6eb14|回归入口|
|1591 bad847626|test/go.sum|M +2/−2||改 1a4d6eb14|回归入口|
|1592 1a4d6eb14|test/go.mod|M +2/−2|v0.9.7-0.202 → v0.9.7-0.202 → v0.2.9-0.202 → v0.2.9-0.202|改 c07264ab1|回归入口|
|1592 1a4d6eb14|test/go.sum|M +4/−4||改 c07264ab1|回归入口|
|1593 c07264ab1|test/go.mod|M +2/−2|v0.1.1-0.202 → v0.1.1-0.202 → v0.9.7-0.202 → v0.9.7-0.202|改 3adaf962a|回归入口|
|1593 c07264ab1|test/go.sum|M +4/−4||改 3adaf962a|回归入口|
|1595 3adaf962a|test/go.mod|M +7/−14|v0.9.7-0.202 → v0.1.1-0.202 → v0.9.7-0.202 → v0.1.1-0.202 → v0.2.9-0.202 → v0.2.9-0.202 → v0.9.7-0.202 → v0.9.7-0.202 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 c549feb93|回归入口|
|1595 3adaf962a|test/go.sum|M +14/−34||改 c549feb93|回归入口|
|1596 5bb4d1f68|transport/wireguard/endpoint_resume_err_lx_test.go|A +63/−0|TestResumeErrFailsDials,TestBindUpdateLeavesSuspendedDeviceDown,TestTeardownClearsResumeErr|离 f5bd99fde|回归入口|
|1597 763e53d83|common/sniff/wireguard_lx_test.go|M +6/−4|TestSniffNotWireGuard|改 be825e366 ≈be825e366|回归入口|
|1598 6bc4abd9a|protocol/socks/udp_associate_lx_test.go|M +4/−0|TestLxRelayAddress|改 d5b7200f0|回归入口|
|1605 7515d04ce|route/conn_halfclose_idle_lx_test.go|A +434/−0|TestLxHalfCloseR4ClientFinishedSilentRemote,TestLxHalfCloseR7RemoteFinishedSilentClient,TestLxHalfCloseR2DataKeepsAlive,TestLxHalfCloseR5NormalCloseUnchanged,TestLxHalfCloseR6OnCloseOnceRace…|改 7977ada1b ≈f41e4b025|回归入口|
|1608 7977ada1b|route/conn_halfclose_idle_lx_test.go|M +8/−5|lxHCExpectEOF,TestLxHalfCloseR4ClientFinishedSilentRemote,TestLxHalfCloseR7RemoteFinishedSilentClient,TestLxHalfCloseR2DataKeepsAlive,TestLxHalfCloseT9SourceEOFAtHandshake|同 933bc5595 ≈1b8a4605b|回归入口|
|1611 933bc5595|route/conn_halfclose_idle_lx_test.go|A +437/−0|TestLxHalfCloseR4ClientFinishedSilentRemote,TestLxHalfCloseR7RemoteFinishedSilentClient,TestLxHalfCloseR2DataKeepsAlive,TestLxHalfCloseR5NormalCloseUnchanged,TestLxHalfCloseR6OnCloseOnceRace…|同 |回归入口|
|1615 d5b7200f0|protocol/socks/udp_associate_lx_test.go|M +0/−119|TestLxRelayAddress,TestLxUpstreamSocksClientDialsUnspecifiedBind,TestLxRelayDialerNormalisesBind,TestLxRelayDialerRejectsRelayPortZero|同 be825e366|回归入口|
|1615 d5b7200f0|protocol/tailscale/close_box_lx_test.go|M +5/−5||离 |回归入口|
|1615 d5b7200f0|protocol/tailscale/close_netstack_lx_test.go|D +0/−259|TestCloseNetstackQueueReaderAlive_LX,TestCloseNetstackQueueFullNoReader_LX,TestCloseNetstackQueueAbsent_LX|离 |回归入口|
|1618 3ba892aab|option/lx_fast_fail_test.go|A +244/−0|TestFastFail_C1_Off,TestFastFail_C2_C3_Forms,TestFastFail_C4_Lookahead,TestFastFail_C5_LoadErrors,TestFastFail_C6_CrossCheck…|改 be825e366 ≈be825e366|回归入口|
|1620 81c260511|protocol/openconnect/fast_fail_lx_test.go|A +29/−0|TestFastFail_J3_OpenConnectSession|同 be825e366 ≈be825e366|回归入口|
|1620 81c260511|protocol/openvpn/fast_fail_lx_test.go|A +43/−0|TestFastFail_J3_OpenVPNSession|同 be825e366 ≈be825e366|回归入口|
|1620 81c260511|protocol/wireguard/fast_fail_lx_test.go|A +59/−0|TestFastFail_J3_LazyEndpointIsNotBuilt|改 739b5a9af|回归入口|
|1620 81c260511|transport/wireguard/fast_fail_lx_test.go|A +54/−0|TestFastFail_J5_AllowedContains|离 be825e366 ≈be825e366|回归入口|
|1623 2a9df84e4|route/fast_fail_hits_lx_test.go|A +62/−0|TestFastFail_H1_H2_H3_Counters,TestFastFail_H4_QueueCounters|同 be825e366 ≈be825e366|回归入口|
|1623 2a9df84e4|route/fast_fail_lx_test.go|A +512/−0|TestFastFail_S1_RejectWithoutNameRefusesIPv6Only,TestFastFail_S2_RejectIPv6AfterSniff,TestFastFail_S3_RejectAboveSniff,TestFastFail_S4_S5_S6_FinalWithoutIPv6,TestFastFail_S7_T2_RouteWithoutSniff…|改 2e65af866|回归入口|
|1624 2e65af866|route/fast_fail_lx_test.go|M +28/−0|TestFastFail_O4_NoFloodDrop|改 739b5a9af|回归入口|
|1630 739b5a9af|protocol/wireguard/fast_fail_lx_test.go|M +19/−0|TestFastFail_J3_LazyEndpointIsNotBuilt|改 be825e366|回归入口|
|1630 739b5a9af|route/fast_fail_lx_test.go|M +12/−0|TestFastFail_C2_RouterFromConfig|改 be825e366|回归入口|
|1636 be825e366|common/sniff/wireguard_lx_test.go|M +6/−4|TestSniffNotWireGuard|改 a9ed5b201 ≈763e53d83|回归入口|
|1636 be825e366|option/lx_fast_fail_test.go|A +244/−0|TestFastFail_C1_Off,TestFastFail_C2_C3_Forms,TestFastFail_C4_Lookahead,TestFastFail_C5_LoadErrors,TestFastFail_C6_CrossCheck…|改 01d5cfa9d ≈3ba892aab|回归入口|
|1636 be825e366|protocol/group/urltest_penalty_lx_test.go|M +22/−0|TestPenalty_W4_measureOutOfTime|改 2c68ec722 ≈1990d2142|回归入口|
|1636 be825e366|protocol/group/urltest_switch_log_lx_test.go|A +96/−0|TestSwitchLog_endOfRun,TestSwitchLog_afterComplaint|改 2c68ec722 ≈1990d2142|回归入口|
|1636 be825e366|protocol/openconnect/fast_fail_lx_test.go|A +29/−0|TestFastFail_J3_OpenConnectSession|同  ≈81c260511|回归入口|
|1636 be825e366|protocol/openvpn/fast_fail_lx_test.go|A +43/−0|TestFastFail_J3_OpenVPNSession|同  ≈81c260511|回归入口|
|1636 be825e366|protocol/socks/udp_associate_lx_test.go|M +0/−115|TestLxRelayAddress,TestLxUpstreamSocksClientDialsUnspecifiedBind,TestLxRelayDialerNormalisesBind,TestLxRelayDialerRejectsRelayPortZero|同 |回归入口|
|1636 be825e366|protocol/wireguard/fast_fail_lx_test.go|A +78/−0|TestFastFail_J3_LazyEndpointIsNotBuilt|改 b7cc4b827|回归入口|
|1636 be825e366|route/fast_fail_hits_lx_test.go|A +62/−0|TestFastFail_H1_H2_H3_Counters,TestFastFail_H4_QueueCounters|同  ≈2a9df84e4|回归入口|
|1636 be825e366|route/fast_fail_lx_test.go|A +552/−0|TestFastFail_S1_RejectWithoutNameRefusesIPv6Only,TestFastFail_S2_RejectIPv6AfterSniff,TestFastFail_S3_RejectAboveSniff,TestFastFail_S4_S5_S6_FinalWithoutIPv6,TestFastFail_S7_T2_RouteWithoutSniff…|改 01d5cfa9d|回归入口|
|1636 be825e366|transport/wireguard/fast_fail_lx_test.go|A +54/−0|TestFastFail_J5_AllowedContains|离 b7cc4b827 ≈81c260511|回归入口|
|1638 c549feb93|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 4ccdca6c6|回归入口|
|1638 c549feb93|test/go.sum|M +2/−2||改 4ccdca6c6|回归入口|
|1643 4ccdca6c6|test/go.mod|M +4/−4|v0.9.7-0.202 → v0.1.1-0.202 → v0.9.7-0.202 → v0.1.1-0.202 → v0.9.7-0.202 → v0.9.7-0.202 → indirect → indirect|改 5bc58e5eb|回归入口|
|1643 4ccdca6c6|test/go.sum|M +8/−8||改 5bc58e5eb|回归入口|
|1645 5bc58e5eb|test/go.mod|M +1/−1|indirect → indirect|改 671ef45f7|回归入口|
|1645 5bc58e5eb|test/go.sum|M +2/−2||改 671ef45f7|回归入口|
|1649 671ef45f7|test/go.mod|M +1/−1|indirect → indirect|改 40958d644|回归入口|
|1649 671ef45f7|test/go.sum|M +2/−2||改 40958d644|回归入口|
|1652 0a2101b86|common/httpclient/apple_transport_darwin_test.go|M +3/−453|〔略〕|改 9a8935de4 ≈f5bd99fde|回归入口|
|1652 0a2101b86|common/httpclient/helpers_test.go|D +0/−51|TestRequestAuthority|离 a9ed5b201 ≈f5bd99fde|回归入口|
|1652 0a2101b86|common/httpclient/http2_fallback_transport_test.go|D +0/−37|TestHTTP2FallbackAuthorityIsolation,TestHTTP2FallbackEmptyAuthorityNoOp|离 a9ed5b201 ≈f5bd99fde|回归入口|
|1652 0a2101b86|common/httpclient/http3_transport_test.go|D +0/−99|TestHTTP3BrokenAuthorityIsolation,TestHTTP3BrokenBackoffPerAuthority,TestHTTP3BrokenBackoffCap,TestHTTP3BrokenClearDeletesEntry,TestHTTP3BrokenExpiredEntryGarbageCollected…|离 a9ed5b201 ≈f5bd99fde|回归入口|
|1657 eedc6826f|common/srs/compat_test.go|M +2/−2|TestPrefixCompat|改 35a4b1842 ≈071056b98|回归入口|
|1658 40958d644|test/go.mod|M +7/−7|v0.61.0-sing → v0.9.7-0.202 → v0.66.0-sing → v0.9.7-0.202 → v0.2.9-0.202 → v0.2.9-0.202 → v0.9.7-0.202 → v0.9.7-0.202 → indirect → indirect → indirect → indirect|改 34717e4d8|回归入口|
|1658 40958d644|test/go.sum|M +14/−14||改 34717e4d8|回归入口|
|1659 35a4b1842|common/srs/compat_test.go|M +7/−9|oldReadIPSet,TestIPSetCompat|同 071056b98 ≈9018ba8aa|回归入口|
|1659 35a4b1842|common/srs/mmap_test.go|A +80/−0|TestMmapMatchesSource|改 6fd308120 ≈9018ba8aa|回归入口|
|1659 35a4b1842|route/rule/rule_set_update_validation_test.go|M +7/−2|〔略〕|同 9018ba8aa ≈9018ba8aa|回归入口|
|1661 34717e4d8|test/go.mod|M +1/−1|indirect → indirect|改 d667b3cac ≈cd7b85f4f|回归入口|
|1661 34717e4d8|test/go.sum|M +2/−2||改 d667b3cac ≈cd7b85f4f|回归入口|
|1662 d667b3cac|test/go.mod|M +1/−1|indirect → indirect|改 10b0c6df0 ≈8d035c948|回归入口|
|1662 d667b3cac|test/go.sum|M +2/−2||改 10b0c6df0 ≈8d035c948|回归入口|
|1664 3578b7cb6|common/process/socket_diag_linux_test.go|M +2/−2|TestLinuxSearcherFindProcessInfo|改 f4c34447c ≈c896a3dfa|回归入口|
|1667 10b0c6df0|test/endpoint_udp_nat_test.go|M +11/−6|TestOpenConnectEndpointUDPNATDataPlane,testEndpointUDPNATDataPlane,writeEndpointUDPPacket,endpointUDPPacketBuffer|改 102b4f6ee ≈ea1d4fbac|回归入口|
|1667 10b0c6df0|test/go.mod|M +45/−39|v0.7.2-0.202 → v0.7.2-0.202 → v0.2.2-0.202 → v0.2.2-0.202 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../sing-t → ../../tailsc|改 bd358c670|回归入口|
|1667 10b0c6df0|test/go.sum|M +90/−91||改 bd358c670|回归入口|
|1667 10b0c6df0|test/openconnect_test.go|M +7/−0|TestOpenConnectDockerInterop,openConnectInstanceOptions|改 6969d8e2d ≈ea1d4fbac|回归入口|
|1667 10b0c6df0|test/wireguard_test.go|A +161/−0|TestWireGuardEndpointDataPlane|改 ea1d4fbac ≈ea1d4fbac|回归入口|
|1668 bd358c670|test/go.mod|M +34/−38|v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../tailsc|改 2c8be1ce8 ≈0dc59c075|回归入口|
|1668 bd358c670|test/go.sum|M +75/−76||改 3bd1f606e ≈0dc59c075|回归入口|
|1668 bd358c670|test/tailcat_test.go|A +288/−0|TestTailcat|改 0dc59c075 ≈0dc59c075|回归入口|
|1673 2c8be1ce8|test/clash_test.go|M +4/−3|testLargeDataWithPacketConnSize|同 736f6d227 ≈736f6d227|回归入口|
|1673 2c8be1ce8|test/go.mod|M +1/−1|v1.8.14 → indirect|改 3bd1f606e ≈736f6d227|回归入口|
|1673 2c8be1ce8|test/http_forward_test.go|A +526/−0|TestHTTPForwardKeepAlive,TestHTTPForwardChunked,TestHTTPForwardEarlyHints,TestHTTPForwardWebSocket,TestHTTPForwardConnect…|改 736f6d227 ≈736f6d227|回归入口|
|1673 2c8be1ce8|test/http_h2_test.go|A +635/−0|TestHTTPInboundHTTP2,TestHTTPOutboundHTTP2,TestHTTPSelfTLS,TestHTTPForwardEarlyResponse,TestHTTPInboundHTTP2Cleartext…|改 df08e6791 ≈736f6d227|回归入口|
|1673 2c8be1ce8|test/http_h3_test.go|A +373/−0|TestHTTPInboundHTTP3,TestHTTPInboundConnectUDPHTTP3,TestHTTPOutboundHTTP3,TestHTTPOutboundHTTP3Fallback,TestHTTPOutboundHTTP3NoFallback…|改 0c977d1d8 ≈736f6d227|回归入口|
|1673 2c8be1ce8|test/http_json_test.go|A +56/−0|TestHTTPJSONConfig|同 736f6d227 ≈736f6d227|回归入口|
|1673 2c8be1ce8|test/http_udp_test.go|A +371/−0|TestHTTPInboundConnectUDP,TestHTTPInboundConnectUDPHTTP2,TestHTTPOutboundUDP,TestHTTPOutboundUDPHTTP2,TestHTTPOutboundUDPIPv6Path…|改 fc9063b44 ≈736f6d227|回归入口|
|1673 2c8be1ce8|test/wrapper_test.go|M +2/−2|TestOptionsWrapper|同 736f6d227 ≈736f6d227|回归入口|
|1674 102b4f6ee|test/endpoint_udp_nat_test.go|M +24/−80|TestOpenVPNEndpointUDPNATDataPlane,TestOpenConnectEndpointUDPNATDataPlane,TestEndpointDeviceUDPNATDataPlane|改 ea1d4fbac ≈93ac25d89|回归入口|
|1674 102b4f6ee|test/masque_test.go|A +287/−0|TestMASQUESelfToSelf,TestMASQUEVersionFallback,TestMASQUEAdvertiseRoutes,TestMASQUENoRoute,TestMASQUEPacketTooBig…|改 fed20f07d ≈93ac25d89|回归入口|
|1675 9a8935de4|common/httpclient/apple_transport_darwin_test.go|M +58/−8|TestAppleTransportPinnedCertificate|同 a9ed5b201 ≈d1979042c|回归入口|
|1675 9a8935de4|common/tls/pinned_certificate_test.go|A +175/−0|TestClientCertificateSHA256,TestServerClientCertificateSHA256|同 d1979042c ≈d1979042c|回归入口|
|1675 9a8935de4|common/tls/windows_client_test.go|M +38/−0|TestWindowsClientHandshakeHonorsCertificatePinSuccess,TestWindowsClientHandshakeHonorsCertificatePinFailure|改 5a39cd6ce ≈d1979042c|回归入口|
|1676 fc9063b44|test/http_udp_test.go|M +0/−35|TestHTTPInboundConnectUDPHTTP2|改 1b36abd16 ≈fdbdb5cad|回归入口|
|1677 3bd1f606e|test/go.mod|M +1/−1|indirect → indirect|改 be0456e75 ≈d61d0b24e|回归入口|
|1677 3bd1f606e|test/go.sum|M +2/−2||改 be0456e75 ≈d61d0b24e|回归入口|
|1679 6fd308120|common/srs/mmap_test.go|M +7/−2|TestMmapMatchesSource|改 06b0c8e9d ≈83780b4a1|回归入口|
|1679 6fd308120|route/rule/rule_set_semantics_test.go|M +10/−2|addOtherItem,addDestinationRegexItem,addDestinationPortRangeItem,parsePrefixables|改 06b0c8e9d ≈83780b4a1|回归入口|
|1684 be0456e75|test/go.mod|M +1/−1|indirect → indirect|改 983317be4 ≈367438220|回归入口|
|1684 be0456e75|test/go.sum|M +2/−2||改 983317be4 ≈367438220|回归入口|
|1690 983317be4|test/go.mod|M +0/−2|../../sing-t|改 94679f0b5 ≈3799fa74e|回归入口|
|1690 983317be4|test/go.sum|M +2/−0||改 94679f0b5 ≈3799fa74e|回归入口|
|1701 94679f0b5|test/go.mod|M +1/−1|indirect → indirect|改 e7e51fefd ≈1f69a7bf3|回归入口|
|1701 94679f0b5|test/go.sum|M +2/−2||改 e7e51fefd ≈1f69a7bf3|回归入口|
|1705 e7e51fefd|test/go.mod|M +2/−2|v0.1.1-0.202 → v0.1.1-0.202|改 36f3ea666 ≈3b79e280d|回归入口|
|1705 e7e51fefd|test/go.sum|M +4/−4||改 36f3ea666 ≈3b79e280d|回归入口|
|1707 36f3ea666|test/go.mod|M +21/−21|1.26.0 → 1.26.11 → indirect → indirect → indirect → indirect → indirect → indirect|改 ec51bb57a|回归入口|
|1707 36f3ea666|test/go.sum|M +46/−48||改 ec51bb57a|回归入口|
|1708 06b0c8e9d|common/srs/mmap_test.go|M +4/−5|TestMmapMatchesSource|同 9018ba8aa ≈4890364d6|回归入口|
|1708 06b0c8e9d|route/rule/rule_set_semantics_test.go|M +1/−1|addDestinationPortRangeItem|同 83780b4a1 ≈4890364d6|回归入口|
|1711 ec51bb57a|test/go.mod|M +22/−20|v1.8.14 → v1.8.15 → v1.102.1-sin → v1.106.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 d0d332a7e ≈92ea9a04f|回归入口|
|1711 ec51bb57a|test/go.sum|M +52/−49||改 d0d332a7e ≈92ea9a04f|回归入口|
|1716 adbfaf7bd|option/rule_action_test.go|M +45/−0|TestRouteOptionsActionRejectsUnknownFields,TestRouteOptionsFallbackDelayCompatAndDeprecation|同 28b84435e ≈28b84435e|回归入口|
|1722 d0d332a7e|test/go.mod|M +1/−1|indirect → indirect|改 532228da1 ≈3f29a4013|回归入口|
|1722 d0d332a7e|test/go.sum|M +2/−2||改 532228da1 ≈3f29a4013|回归入口|
|1723 532228da1|test/go.mod|M +1/−1|indirect → indirect|改 10cbb54ff ≈6ddcfb685|回归入口|
|1723 532228da1|test/go.sum|M +2/−2||改 10cbb54ff ≈6ddcfb685|回归入口|
|1724 10cbb54ff|test/go.mod|M +3/−3|indirect → indirect → indirect → indirect → indirect → indirect|改 cea6668f6 ≈9d254e0be|回归入口|
|1724 10cbb54ff|test/go.sum|M +6/−6||改 cea6668f6 ≈9d254e0be|回归入口|
|1725 cea6668f6|test/go.mod|M +1/−1|v0.2.2-0.202 → v0.2.2-0.202|改 6cb56bd51 ≈77ac7599a|回归入口|
|1725 cea6668f6|test/go.sum|M +2/−2||改 6cb56bd51 ≈77ac7599a|回归入口|
|1726 6cb56bd51|test/go.mod|M +1/−1|v1.106.1-sin → v1.106.3-sin|改 08eeb394d ≈b1da7d357|回归入口|
|1726 6cb56bd51|test/go.sum|M +2/−2||改 08eeb394d ≈b1da7d357|回归入口|
|1733 f4c34447c|common/process/socket_diag_linux_test.go|M +2/−2|TestLinuxSearcherFindProcessInfo|同 c896a3dfa ≈b636f4b79|回归入口|
|1734 fed20f07d|test/masque_test.go|M +88/−0|TestMASQUEHTTP2ConnectMode|改 e61b468d7 ≈1e4e09266|回归入口|
|1735 566cd9856|test/inbound_detour_test.go|M +4/−0|TestChainedInbound|改 6af46f778 ≈6af46f778|回归入口|
|1738 08eeb394d|test/box_test.go|M +5/−1|startInstance|同 a236f2c5b ≈a236f2c5b|回归入口|
|1738 08eeb394d|test/go.mod|M +2/−0|v0.0.0-20261|改 84cee8e37 ≈a236f2c5b|回归入口|
|1738 08eeb394d|test/go.sum|M +4/−0||改 84cee8e37 ≈a236f2c5b|回归入口|
|1738 08eeb394d|test/ikev2_test.go|A +548/−0|TestIKEv2SelfToSelf,TestIKEv2Status,TestIKEv2CertificateStore,TestIKEv2ServerName,TestIKEv2RemoteID…|改 e61b468d7 ≈a236f2c5b|回归入口|
|1743 1b36abd16|test/http_udp_test.go|M +1/−2|TestHTTPOutboundUDPHTTP2|同 736f6d227 ≈5fec816f2|回归入口|
|1746 84cee8e37|test/go.mod|M +1/−1|indirect → indirect|改 2edec954e|回归入口|
|1746 84cee8e37|test/go.sum|M +2/−2||改 2edec954e|回归入口|
|1749 5dff9302c|test/naive_self_test.go|M +36/−21|TestNaiveSelfECH,TestNaiveSelfInsecureConcurrency,TestNaiveSelfQUIC,TestNaiveSelfQUICCongestionControl|改 a9ed5b201 ≈f2585d43d|回归入口|
|1751 2edec954e|test/go.mod|M +31/−31|indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 e61b468d7 ≈21da15b5a|回归入口|
|1751 2edec954e|test/go.sum|M +62/−62||改 e61b468d7 ≈21da15b5a|回归入口|
|1761 e61b468d7|test/go.mod|M +1/−1|v0.0.0-20261 → v0.0.0-20261|改 e4a8e1969 ≈1d88c4072|回归入口|
|1761 e61b468d7|test/go.sum|M +2/−2||改 e4a8e1969 ≈1d88c4072|回归入口|
|1761 e61b468d7|test/ikev2_test.go|M +1/−2||改 6969d8e2d ≈1d88c4072|回归入口|
|1761 e61b468d7|test/masque_test.go|M +1/−2|startMASQUE|改 6969d8e2d ≈1d88c4072|回归入口|
|1761 e61b468d7|test/openvpn_test.go|M +3/−4|runOpenVPNSelfToSelf,TestOpenVPNClientReconnectSelfToSelf,testOpenVPNDockerOfficialClientToSingBoxServer|改 6969d8e2d ≈1d88c4072|回归入口|
|1768 df08e6791|test/http_h2_test.go|M +5/−1|TestHTTPInboundHTTP2Cleartext|同 a9ed5b201 ≈8abf32a1c|回归入口|
|1776 0c977d1d8|test/http_h3_test.go|M +1/−0|TestHTTPOutboundHTTP3Fallback|改 41e12a940 ≈7c0ea2163|回归入口|
|1777 5a39cd6ce|common/tls/utls_client_test.go|M +59/−59|TestUTLSClient_Client_NoFragment_DoesNotWrap,TestClientHelloFragment,TestUTLSClient_Client_FragmentOnly_Wraps,TestUTLSClient_Client_RecordFragmentOnly_Wraps,TestUTLSClient_Client_BothFragment_Wraps|同 a9ed5b201 ≈7382be7ba|回归入口|
|1777 5a39cd6ce|common/tls/windows_client_test.go|M +1/−5|TestValidateWindowsTLSOptionsRejections|同 a9ed5b201 ≈7382be7ba|回归入口|
|1777 5a39cd6ce|common/tlsfragment/conn_test.go|M +25/−28|TestTLSRecordFragment,TestTLS2Fragment|同 a9ed5b201 ≈7382be7ba|回归入口|
|1778 41e12a940|test/http_h3_test.go|M +23/−81|TestHTTPOutboundHTTP3NoFallback|同 a9ed5b201 ≈acd1326e2|回归入口|
|1781 e4a8e1969|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 6969d8e2d ≈98228c11a|回归入口|
|1781 e4a8e1969|test/go.sum|M +2/−2||改 6969d8e2d ≈98228c11a|回归入口|
|1782 6969d8e2d|test/go.mod|M +2/−2|v0.0.0-20261 → v0.1.1-0.202 → v0.0.0-20261 → v0.1.1-0.202|改 45cae7209 ≈35336d802|回归入口|
|1782 6969d8e2d|test/go.sum|M +6/−4||改 45cae7209 ≈35336d802|回归入口|
|1782 6969d8e2d|test/ikev2_test.go|M +38/−69|TestIKEv2SelfToSelf,TestIKEv2Status,TestIKEv2CertificateStore,TestIKEv2ServerName,startIKEv2ServerName…|改 a9ed5b201 ≈35336d802|回归入口|
|1782 6969d8e2d|test/masque_test.go|M +17/−17|startMASQUE,TestMASQUESelfToSelf,TestMASQUEHTTP2ConnectMode,TestMASQUENoRoute,TestMASQUEReconnectBackoff…|改 a9ed5b201 ≈35336d802|回归入口|
|1782 6969d8e2d|test/openconnect_test.go|M +19/−50|TestOpenConnectDockerInterop,openConnectInstanceOptions,requireOpenConnectEndpoint,waitForOpenConnectState,driveOpenConnectInteractiveAuthentication…|同 a9ed5b201 ≈35336d802|回归入口|
|1782 6969d8e2d|test/openvpn_test.go|M +85/−702|TestOpenVPNStaticKeyClientDataPath,runOpenVPNStaticKeySelfToSelf,runOpenVPNSelfToSelf,testOpenVPNDockerOfficialServerToSingBoxClient,TestOpenVPNDockerMultiRemoteFailover…|改 a9ed5b201 ≈35336d802|回归入口|
|1782 6969d8e2d|test/vpn_test.go|A +642/−0|createVPNCertificateBundle,createVPNCertificateBundleWithServerKeyUsage,createVPNLeafCertificate,writePEMFile,reserveLoopbackTCPPort…|同 a9ed5b201 ≈35336d802|回归入口|
|1783 45cae7209|test/go.mod|M +1/−0|v0.0.0-20261|改 0f8a77f3c ≈702e76541|回归入口|
|1783 45cae7209|test/go.sum|M +2/−0||改 0f8a77f3c ≈702e76541|回归入口|
|1783 45cae7209|test/sstp_test.go|A +393/−0|TestSSTPSelfToSelf,TestSSTPUserRoutes,TestSSTPDNSReconnect,TestSSTPOnDemand|改 a9ed5b201 ≈702e76541|回归入口|
|1784 0f8a77f3c|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 d24eba00c ≈8777bbc0c|回归入口|
|1784 0f8a77f3c|test/go.sum|M +2/−2||改 d24eba00c ≈8777bbc0c|回归入口|
|1786 d24eba00c|test/go.mod|M +2/−2|v0.0.0-20261 → v0.0.0-20261 → indirect → indirect|改 360da2744|回归入口|
|1786 d24eba00c|test/go.sum|M +4/−4||改 360da2744|回归入口|
|1789 360da2744|test/go.mod|M +2/−2|v0.9.7-0.202 → v0.9.7-0.202 → indirect → indirect|改 4a0bcf0bb|回归入口|
|1789 360da2744|test/go.sum|M +4/−4||改 4a0bcf0bb|回归入口|
|1792 4a0bcf0bb|test/go.mod|M +31/−31|indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 a9ed5b201 ≈e2e2a245b|回归入口|
|1792 4a0bcf0bb|test/go.sum|M +62/−62||改 a9ed5b201 ≈e2e2a245b|回归入口|
|1797 a9ed5b201|common/httpclient/apple_transport_darwin_test.go|M +3/−459|〔略〕|同 f5bd99fde|回归入口|
|1797 a9ed5b201|common/httpclient/helpers_test.go|D +0/−51|TestRequestAuthority|离 f5bd99fde ≈f5bd99fde|回归入口|
|1797 a9ed5b201|common/httpclient/http2_fallback_transport_test.go|D +0/−37|TestHTTP2FallbackAuthorityIsolation,TestHTTP2FallbackEmptyAuthorityNoOp|离 f5bd99fde|回归入口|
|1797 a9ed5b201|common/httpclient/http3_transport_test.go|D +0/−99|TestHTTP3BrokenAuthorityIsolation,TestHTTP3BrokenBackoffPerAuthority,TestHTTP3BrokenBackoffCap,TestHTTP3BrokenClearDeletesEntry,TestHTTP3BrokenExpiredEntryGarbageCollected…|离 f5bd99fde ≈f5bd99fde|回归入口|
|1797 a9ed5b201|common/sniff/lx_sniffers_test.go|M +3/−3|TestSniffTailscaleDisco,TestSniffSIPStream,TestDefaultPacketOrderLX|改 d1a880022|回归入口|
|1797 a9ed5b201|common/sniff/wireguard_lx_test.go|M +12/−3|sized,sniffWireGuardBoth,TestSniffWireGuard,TestSniffNotWireGuard,TestSniffWireGuardBeforeUTP|同 |回归入口|
|1797 a9ed5b201|common/tls/lx_detour_lx_test.go|M +12/−5|lxDetourSTDConfig,TestLxDetourС2FragmentDroppedInTunnel,TestLxDetourС2С5SpoofAndKernel|同 |回归入口|
|1797 a9ed5b201|common/tls/reality_client_lx_test.go|M +4/−5|lxRealityOptions|同 |回归入口|
|1797 a9ed5b201|common/tls/record_fragment_lx_test.go|M +30/−11|TestRecordFragmentJSON,lxFragmentMethod|同 |回归入口|
|1797 a9ed5b201|common/tls/sniff_guard_lx_test.go|M +6/−7|lxGuardSTDConfig,TestLxSniffGuardNoDetourDefault|同 |回归入口|
|1797 a9ed5b201|common/tls/sniff_guard_utls_lx_test.go|M +6/−5|lxGuardUTLSConfig|同 |回归入口|
|1797 a9ed5b201|common/tls/utls_client_test.go|M +59/−59|TestUTLSClient_Client_NoFragment_DoesNotWrap,TestClientHelloFragment,TestUTLSClient_Client_FragmentOnly_Wraps,TestUTLSClient_Client_RecordFragmentOnly_Wraps,TestUTLSClient_Client_BothFragment_Wraps|同 7382be7ba ≈7382be7ba|回归入口|
|1797 a9ed5b201|common/tls/windows_client_test.go|M +1/−5|TestValidateWindowsTLSOptionsRejections|同 d1979042c|回归入口|
|1797 a9ed5b201|common/tlsfragment/conn_ackwait_budget_lx_test.go|M +4/−1|TestAckWaitBudgetLx|同 |回归入口|
|1797 a9ed5b201|common/tlsfragment/conn_ackwait_lx_test.go|M +5/−1|TestTLSFragmentAckWaitHonoursHandshakeContext|同 |回归入口|
|1797 a9ed5b201|common/tlsfragment/conn_test.go|M +25/−28|TestTLSRecordFragment,TestTLS2Fragment|同 7382be7ba ≈7382be7ba|回归入口|
|1797 a9ed5b201|daemon/format_snapshot_lx_test.go|M +4/−4|TestFormatConfigMatchesRunningConfig_LX|同 |回归入口|
|1797 a9ed5b201|experimental/libbox/command_client_dnscache_lx_test.go|M +2/−2|ClearDNSCache|同 |回归入口|
|1797 a9ed5b201|experimental/libbox/command_client_endpoint_lx_test.go|M +2/−2|SetEndpointEnabled|同 |回归入口|
|1797 a9ed5b201|〔略〕|M +17/−18|TestGetURLHeadersGomobileSignatures_LX,TestGetURLHeadersBindingSignatures_LX|同 |回归入口|
|1797 a9ed5b201|experimental/libbox/command_client_impair_lx_test.go|M +2/−2|GetImpairStatus|同 |回归入口|
|1797 a9ed5b201|experimental/libbox/command_client_stun_lx_test.go|M +7/−7|OnProgress,OnStage,OnResult,TestDeliverSTUNTestStagesEvent_LX|同 |回归入口|
|1797 a9ed5b201|〔略〕|M +2/−2|TailscaleLogin|同 |回归入口|
|1797 a9ed5b201|experimental/libbox/command_client_tailscale_lx_test.go|M +14/−12|TestCommandClientGetTailscaleStatus_LX|同 |回归入口|
|1797 a9ed5b201|experimental/libbox/command_types_conntest_lx_test.go|M +42/−43|TestConnectionTestStageFromGRPC_LX,TestConnectionTestResultFromGRPC_LX,StartConnectionTest,OnStage,OnResult…|同 |回归入口|
|1797 a9ed5b201|〔略〕|M +8/−5|TestOutboundGroupItemListFromGRPC_endpointState,TestOutboundGroupItemsFromGRPC_endpointState|同 |回归入口|
|1797 a9ed5b201|experimental/libbox/command_types_race_test.go|D +0/−52|TestConnectionsConcurrentAccess|离 |回归入口|
|1797 a9ed5b201|experimental/libbox/command_types_wireguard_lx_test.go|M +11/−8|TestCommandClientGetWireGuardStatus_LX|同 |回归入口|
|1797 a9ed5b201|experimental/libbox/platform_retain_lx_test.go|M +18/−108|TestPlatformTunOptionsDropInstanceObjects,TestPlatformDNSExchangeDoesNotPinQueryContext|改 bd250e3de|回归入口|
|1797 a9ed5b201|experimental/libbox/ruleset_inspect_lx_test.go|M +2/−2|TestInspectRuleSet_LX|同 |回归入口|
|1797 a9ed5b201|lx-test/chain/chain_strip_lx_test.go|M +1/−1|TestChainStripС2FragmentOnLiveNode|改 ea56f6e19|回归入口|
|1797 a9ed5b201|protocol/masque/legacy_options_lx_test.go|M +17/−6|TestResolveLegacyBools,TestWarnUnsupportedTLSOptions|离 8bd6f31c8|回归入口|
|1797 a9ed5b201|route/group_resolve_lx_test.go|M +2/−2|TestResolveOutboundLxStopsAtPerConnectionGroup|同 |回归入口|
|1797 a9ed5b201|test/go.mod|M +43/−49|v0.9.7-0.202 → v0.0.0-20261 → v0.1.1-0.202 → v0.9.7-0.202 → v0.0.0-20261 → v0.1.1-0.202 → v0.2.9-0.202 → v0.2.9-0.202 → v0.9.7-0.202 → v0.0.0-20261 → v0.9.7-0.202 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 f5bd99fde|回归入口|
|1797 a9ed5b201|test/go.sum|M +88/−104||改 f5bd99fde|回归入口|
|1797 a9ed5b201|test/http_h2_test.go|M +5/−1|TestHTTPInboundHTTP2Cleartext|同 736f6d227 ≈8abf32a1c|回归入口|
|1797 a9ed5b201|test/http_h3_test.go|M +23/−80|TestHTTPOutboundHTTP3NoFallback|同 736f6d227|回归入口|
|1797 a9ed5b201|test/ikev2_test.go|M +39/−71|TestIKEv2SelfToSelf,TestIKEv2Status,TestIKEv2CertificateStore,TestIKEv2ServerName,startIKEv2ServerName…|改 a236f2c5b|回归入口|
|1797 a9ed5b201|test/masque_test.go|M +18/−19|startMASQUE,TestMASQUESelfToSelf,TestMASQUEHTTP2ConnectMode,TestMASQUENoRoute,TestMASQUEReconnectBackoff…|改 93ac25d89|回归入口|
|1797 a9ed5b201|test/naive_self_test.go|M +36/−21|TestNaiveSelfECH,TestNaiveSelfInsecureConcurrency,TestNaiveSelfQUIC,TestNaiveSelfQUICCongestionControl|改 f2585d43d ≈f2585d43d|回归入口|
|1797 a9ed5b201|test/openconnect_test.go|M +19/−50|TestOpenConnectDockerInterop,openConnectInstanceOptions,requireOpenConnectEndpoint,waitForOpenConnectState,driveOpenConnectInteractiveAuthentication…|同 ea1d4fbac ≈35336d802|回归入口|
|1797 a9ed5b201|test/openvpn_test.go|M +88/−706|TestOpenVPNStaticKeyClientDataPath,runOpenVPNStaticKeySelfToSelf,runOpenVPNSelfToSelf,testOpenVPNDockerOfficialServerToSingBoxClient,TestOpenVPNDockerMultiRemoteFailover…|改 1d88c4072|回归入口|
|1797 a9ed5b201|test/sstp_test.go|A +393/−0|TestSSTPSelfToSelf,TestSSTPUserRoutes,TestSSTPDNSReconnect,TestSSTPOnDemand|改 702e76541 ≈702e76541|回归入口|
|1797 a9ed5b201|test/vpn_test.go|A +642/−0|createVPNCertificateBundle,createVPNCertificateBundleWithServerKeyUsage,createVPNLeafCertificate,writePEMFile,reserveLoopbackTCPPort…|同 35336d802 ≈35336d802|回归入口|
|1797 a9ed5b201|transport/http/client_h3_lx_test.go|M +5/−3|TestLXConnectHandshakeBoundLeavesTunnelHTTP3,TestLXConnectHandshakeBoundSparesDialHTTP3|同 |回归入口|
|1797 a9ed5b201|transport/http/handshake_outage_lx_test.go|M +7/−1|Deadline,Until,Load,Store|改 55a24ee72|回归入口|
|1797 a9ed5b201|transport/v2raygrpclite/service_name_lx_test.go|M +3/−6|TestOldFormUnchanged|同 |回归入口|
|1797 a9ed5b201|transport/v2raygrpclite/stream_error_test.go|D +0/−32|TestGunConnHidesStreamError|离 |回归入口|
|1797 a9ed5b201|transport/wireguard/endpoint_lazy_lx_test.go|M +2/−2|TestLazyEndpoint_bornTornDown,TestLazyEndpoint_attachReturnBeforeBuild|离 b7cc4b827|回归入口|
|1797 a9ed5b201|transport/wireguard/endpoint_pause_dispatch_lx_test.go|M +2/−2|TestPauseEventAfterShutdownIsNoop|离 b7cc4b827|回归入口|
|1797 a9ed5b201|transport/wireguard/endpoint_suspend_lx_test.go|M +2/−2|TestOnPauseUpdated_wakeSkipsSuspendedDevice|离 1205d67e3|回归入口|
|1797 a9ed5b201|transport/wireguard/endpoint_teardown_lx_test.go|M +2/−2|TestTeardownRebuildCycle|离 1205d67e3|回归入口|
|1797 a9ed5b201|transport/wireguard/endpoint_wake_hook_lx_test.go|M +2/−2|TestResume_handsWakeToHook|离 b7cc4b827|回归入口|
|1797 a9ed5b201|transport/wireguard/peer_status_pause_lx_test.go|M +1/−1|waitNetworkPaused|离 b7cc4b827|回归入口|
|1798 61884abf1|transport/v2rayxhttp/headers_case_lx_test.go|A +143/−0|TestHeaderNamesCaseInsensitive|改 4b803aebf ≈d45fb576b|回归入口|
|1799 4b803aebf|transport/v2rayxhttp/headers_case_lx_test.go|A +143/−0|TestHeaderNamesCaseInsensitive|改 d45fb576b ≈d45fb576b|回归入口|
|1803 d45fb576b|transport/v2rayxhttp/headers_case_lx_test.go|A +143/−0|TestHeaderNamesCaseInsensitive|改 b20532b31 ≈4b803aebf|回归入口|
|1805 019ba97d6|transport/wireguard/endpoint_close_race_lx_test.go|M +22/−2|raceTogether,DialContext,ListenPacket,TestCloseRace_deviceAndAllowedIPsAgainstTeardown|离 b7cc4b827|回归入口|
|1806 55b356c89|protocol/masque/fast_fail_lx_test.go|A +174/−0|TestFastFail_J3_MASQUEClientStaticAddresses,TestFastFail_J3_MASQUEClientAssignedAddresses|同 def726d1e ≈def726d1e|回归入口|
|1806 55b356c89|route/fast_fail_masque_lx_test.go|A +103/−0|TestFastFail_J2_MASQUETypes,TestFastFail_S21_MASQUEClientWithoutIPv6,TestFastFail_S22_MASQUEClientWithoutSession|改 def726d1e ≈def726d1e|回归入口|
|1811 def726d1e|protocol/masque/fast_fail_lx_test.go|A +174/−0|TestFastFail_J3_MASQUEClientStaticAddresses,TestFastFail_J3_MASQUEClientAssignedAddresses|同  ≈55b356c89|回归入口|
|1811 def726d1e|route/fast_fail_masque_lx_test.go|A +103/−0|TestFastFail_J2_MASQUETypes,TestFastFail_S21_MASQUEClientWithoutIPv6,TestFastFail_S22_MASQUEClientWithoutSession|改 8bd6f31c8 ≈55b356c89|回归入口|
|1817 cb803d007|common/refusal/store_test.go|A +208/−0|TestE2_IdenticalMerged,TestKey_DifferentKept,TestKey_LocalSourceAndCaseMerged,TestE3_OldestReplaced,TestS1_SnapshotThenChanges…|同 58286100c ≈58286100c|回归入口|
|1817 cb803d007|daemon/started_service_refused_lx_test.go|A +300/−0|TestRefused_R1_AfterSniff_LX,TestRefused_R1_UDP_LX,TestRefused_R2_R5_PreMatch_LX,TestRefused_R2_Queue_LX,TestRefused_R4_DNS_LX…|改 365fea571|回归入口|
|1817 cb803d007|dns/refusal_lx_test.go|A +63/−0|TestRefused_R4_RaceWon_LX,TestRefused_R4_RaceLost_LX,TestRefused_R4_ArmedReject_LX|同 58286100c ≈58286100c|回归入口|
|1818 365fea571|daemon/started_service_refused_lx_test.go|M +80/−26|TestRefused_S5_NotAsked_LX|同 58286100c|回归入口|
|1818 365fea571|experimental/libbox/command_refused_lx_test.go|A +55/−0|TestRefused_Accumulator_LX|改 58286100c|回归入口|
|1820 01a66594d|lx-test/hostingress/hostingress_lx_test.go|A +445/−0|TestHostIngress,TestHostIngressTunnelTypes,TestHostIngressContextTag,TestHostIngressFullPass,TestHostIngressCloseFromList|改 df9e6d043|回归入口|
|1820 01a66594d|route/host_ingress_hits_lx_test.go|A +33/−0|TestHostIngressRuleHitsLx|同 58286100c ≈58286100c|回归入口|
|1820 01a66594d|route/host_ingress_lx_test.go|A +259/−0|TestHostIngressLx,TestHostIngressFloodCounterLx,TestHostIngressTrackersLx,TestHostIngressSelectorInterruptLx|改 df9e6d043|回归入口|
|1820 01a66594d|route/rule/rule_unknown_lx_test.go|A +123/−0|TestMatchBlindLx,TestMatchBlindRuleSetLx,TestMatchBlindNewConditionLx|同 58286100c ≈58286100c|回归入口|
|1823 df9e6d043|lx-test/hostingress/hostingress_lx_test.go|M +83/−6|TestHostIngressWithoutPort,TestHostIngressRefusedOnce|改 58286100c|回归入口|
|1823 df9e6d043|route/host_ingress_lx_test.go|M +2/−1|TestHostIngressLx|同 58286100c|回归入口|
|1825 58286100c|common/refusal/store_test.go|A +208/−0|TestE2_IdenticalMerged,TestKey_DifferentKept,TestKey_LocalSourceAndCaseMerged,TestE3_OldestReplaced,TestS1_SnapshotThenChanges…|同  ≈cb803d007|回归入口|
|1825 58286100c|daemon/started_service_refused_lx_test.go|A +354/−0|TestRefused_R1_AfterSniff_LX,TestRefused_R1_UDP_LX,TestRefused_R2_R5_PreMatch_LX,TestRefused_R2_Queue_LX,TestRefused_R4_DNS_LX…|同 |回归入口|
|1825 58286100c|dns/refusal_lx_test.go|A +63/−0|TestRefused_R4_RaceWon_LX,TestRefused_R4_RaceLost_LX,TestRefused_R4_ArmedReject_LX|同  ≈cb803d007|回归入口|
|1825 58286100c|experimental/libbox/command_refused_lx_test.go|A +55/−0|TestRefused_Accumulator_LX|同 |回归入口|
|1825 58286100c|lx-test/hostingress/hostingress_lx_test.go|A +524/−0|TestHostIngress,TestHostIngressTunnelTypes,TestHostIngressContextTag,TestHostIngressFullPass,TestHostIngressWithoutPort…|同 |回归入口|
|1825 58286100c|route/fast_fail_refusal_lx_test.go|A +30/−0|TestFastFail_Refusals|同 |回归入口|
|1825 58286100c|route/host_ingress_hits_lx_test.go|A +33/−0|TestHostIngressRuleHitsLx|同  ≈01a66594d|回归入口|
|1825 58286100c|route/host_ingress_lx_test.go|A +260/−0|TestHostIngressLx,TestHostIngressFloodCounterLx,TestHostIngressTrackersLx,TestHostIngressSelectorInterruptLx|同 |回归入口|
|1825 58286100c|route/rule/rule_unknown_lx_test.go|A +123/−0|TestMatchBlindLx,TestMatchBlindRuleSetLx,TestMatchBlindNewConditionLx|同  ≈01a66594d|回归入口|
|1827 f2751f14e|protocol/masque/idle_lx_test.go|A +716/−0|TestIdleSleep,TestIdleTrafficKeepsAwake,TestIdleOwnICMPIsNotActivity,TestIdleWakeByDial,TestIdleWakeByDialFails…|改 7d3a8f561|回归入口|
|1828 a0bbe8439|protocol/group/site_on_open_masque_lx_test.go|A +55/−0|TestSiteOnOpen_masqueClient|改 ea56f6e19|回归入口|
|1828 a0bbe8439|protocol/masque/dials_destination_lx_test.go|M +5/−4|DialsDestinationLx,Fatalf|改 8bd6f31c8|回归入口|
|1829 54991f3af|transport/masque/client_conntest_lx_test.go|M +2/−2|TestTunnelInfoLx|同 |回归入口|
|1829 54991f3af|transport/masque/tunnel_version_lx_test.go|A +162/−0|TestTunnelVersionLine|改 740a69aa5|回归入口|
|1831 114f294c2|lx-test/hostingress/masque_idle_lx_test.go|A +104/−0|TestMASQUEIdleSleep|同 |回归入口|
|1834 7d3a8f561|protocol/masque/idle_lx_test.go|M +56/−4|TestIdleQueueMemory|改 0b15cff70|回归入口|
|1835 0b15cff70|protocol/masque/idle_lx_test.go|M +48/−23|openCount,ids,packets,requireAwake,queue…|同 |回归入口|
|1836 8246715b8|common/lxsniffguard/attempt_test.go|M +9/−4|TestReportAfterNetworkChange,TestReportSuccessClosesOlderPair|同 ac4176a2e ≈31926a169|回归入口|
|1836 8246715b8|common/lxsniffguard/guard_test.go|M +18/−2|TestPendingPairKeptByOtherProtocol|同 ac4176a2e ≈31926a169|回归入口|
|1836 8246715b8|protocol/masque/sniff_guard_lx_test.go|M +83/−0|TestAutoSilentH3PairSurvivesLaterH2Leg,TestAutoRememberedH2KeepsQUICPair|离 ac4176a2e ≈31926a169|回归入口|
|1838 ac4176a2e|common/lxsniffguard/attempt_test.go|M +9/−4|TestReportAfterNetworkChange,TestReportSuccessClosesOlderPair|同 47f9f5865 ≈31926a169|回归入口|
|1838 ac4176a2e|common/lxsniffguard/guard_test.go|M +18/−2|TestPendingPairKeptByOtherProtocol|同 47f9f5865 ≈31926a169|回归入口|
|1838 ac4176a2e|protocol/masque/sniff_guard_lx_test.go|M +83/−0|TestAutoSilentH3PairSurvivesLaterH2Leg,TestAutoRememberedH2KeepsQUICPair|离 47f9f5865 ≈31926a169|回归入口|
|1839 e8de54f0a|route/udp_refusal_hits_lx_test.go|A +16/−0|TestUDPRefusal_R3_RuleHits|同 47f9f5865 ≈408bd57f0|回归入口|
|1839 e8de54f0a|route/udp_refusal_lx_test.go|A +421/−0|TestUDPRefusal_S1_S2_RepeatWithAFragment,TestUDPRefusal_WithoutMemoryTheRepeatPasses,TestUDPRefusal_S3_S4_SilenceEndsTheMemory,TestUDPRefusal_S5_S6_AnotherConnection,TestUDPRefusal_S9_TheAnswerOfTheRule…|同 47f9f5865 ≈408bd57f0|回归入口|
|1839 e8de54f0a|route/udp_refusal_record_lx_test.go|A +37/−0|TestUDPRefusal_R3_OneRecordGrows|同 47f9f5865 ≈47f9f5865|回归入口|
|1840 47f9f5865|common/lxsniffguard/attempt_test.go|M +9/−4|TestReportAfterNetworkChange,TestReportSuccessClosesOlderPair|同 31926a169 ≈31926a169|回归入口|
|1840 47f9f5865|common/lxsniffguard/guard_test.go|M +18/−2|TestPendingPairKeptByOtherProtocol|同 31926a169 ≈31926a169|回归入口|
|1840 47f9f5865|protocol/masque/sniff_guard_lx_test.go|M +83/−0|TestAutoSilentH3PairSurvivesLaterH2Leg,TestAutoRememberedH2KeepsQUICPair|离 31926a169 ≈31926a169|回归入口|
|1840 47f9f5865|route/udp_refusal_hits_lx_test.go|A +16/−0|TestUDPRefusal_R3_RuleHits|同 408bd57f0 ≈408bd57f0|回归入口|
|1840 47f9f5865|route/udp_refusal_lx_test.go|A +421/−0|TestUDPRefusal_S1_S2_RepeatWithAFragment,TestUDPRefusal_WithoutMemoryTheRepeatPasses,TestUDPRefusal_S3_S4_SilenceEndsTheMemory,TestUDPRefusal_S5_S6_AnotherConnection,TestUDPRefusal_S9_TheAnswerOfTheRule…|同 408bd57f0 ≈408bd57f0|回归入口|
|1840 47f9f5865|route/udp_refusal_record_lx_test.go|A +37/−0|TestUDPRefusal_R3_OneRecordGrows|同  ≈e8de54f0a|回归入口|
|1841 2deb1ce1d|protocol/masque/outbound_test.go|M +6/−4|TestParseECKeys|离 8bd6f31c8|回归入口|
|1843 e62853dbb|box_lx_masque_profile_new_test.go|A +87/−0|TestApplyLXOptionsMASQUEProfileBox|改 cd13204fc|回归入口|
|1843 e62853dbb|box_lx_masque_profile_test.go|A +99/−0|TestApplyLXOptionsMASQUEProfile,TestApplyLXOptionsMASQUEProfileUnderChain|改 e8824e729|回归入口|
|1843 e62853dbb|option/masque_client_lx_test.go|A +372/−0|TestMASQUEClientProfileEqualsUpstreamKeys,TestMASQUEClientProfileLeavesUpstreamDefaults,TestMASQUEClientProfileExplicitWins,TestMASQUEClientProfileRejects,TestMASQUEClientNoProfile…|改 aa4e0add7|回归入口|
|1846 aa4e0add7|option/masque_client_lx_test.go|M +19/−6|〔略〕|改 e8824e729|回归入口|
|1846 aa4e0add7|protocol/masque/client_profile_lx_test.go|A +86/−0|TestClientProfileKeepAlive|改 7b7e87b7f|回归入口|
|1849 f5bd99fde|common/httpclient/apple_transport_darwin_test.go|M +3/−453|〔略〕|改 d1979042c ≈0a2101b86|回归入口|
|1849 f5bd99fde|common/httpclient/helpers_test.go|D +0/−51|TestRequestAuthority|离  ≈a9ed5b201|回归入口|
|1849 f5bd99fde|common/httpclient/http2_fallback_transport_test.go|D +0/−37|TestHTTP2FallbackAuthorityIsolation,TestHTTP2FallbackEmptyAuthorityNoOp|离  ≈0a2101b86|回归入口|
|1849 f5bd99fde|common/httpclient/http3_transport_test.go|D +0/−99|TestHTTP3BrokenAuthorityIsolation,TestHTTP3BrokenBackoffPerAuthority,TestHTTP3BrokenBackoffCap,TestHTTP3BrokenClearDeletesEntry,TestHTTP3BrokenExpiredEntryGarbageCollected…|离  ≈a9ed5b201|回归入口|
|1849 f5bd99fde|test/go.mod|M +6/−6|v0.9.7-0.202 → v0.1.1-0.202 → v0.9.7-0.202 → v0.1.1-0.202 → v0.9.7-0.202 → v0.9.7-0.202 → indirect → indirect → indirect → indirect → indirect → indirect|改 13fe6bf2e|回归入口|
|1849 f5bd99fde|test/go.sum|M +12/−12||改 13fe6bf2e|回归入口|
|1849 f5bd99fde|transport/wireguard/endpoint_resume_err_lx_test.go|D +0/−63|TestResumeErrFailsDials,TestBindUpdateLeavesSuspendedDeviceDown,TestTeardownClearsResumeErr|离 |回归入口|
|1861 31926a169|common/lxsniffguard/attempt_test.go|M +9/−4|TestReportAfterNetworkChange,TestReportSuccessClosesOlderPair|同  ≈47f9f5865|回归入口|
|1861 31926a169|common/lxsniffguard/guard_test.go|M +18/−2|TestPendingPairKeptByOtherProtocol|同  ≈47f9f5865|回归入口|
|1861 31926a169|protocol/masque/sniff_guard_lx_test.go|M +83/−0|TestAutoSilentH3PairSurvivesLaterH2Leg,TestAutoRememberedH2KeepsQUICPair|离 8bd6f31c8 ≈47f9f5865|回归入口|
|1867 408bd57f0|route/udp_refusal_hits_lx_test.go|A +16/−0|TestUDPRefusal_R3_RuleHits|同  ≈47f9f5865|回归入口|
|1867 408bd57f0|route/udp_refusal_lx_test.go|A +421/−0|TestUDPRefusal_S1_S2_RepeatWithAFragment,TestUDPRefusal_WithoutMemoryTheRepeatPasses,TestUDPRefusal_S3_S4_SilenceEndsTheMemory,TestUDPRefusal_S5_S6_AnotherConnection,TestUDPRefusal_S9_TheAnswerOfTheRule…|同  ≈47f9f5865|回归入口|
|1873 e8824e729|box_lx_masque_profile_test.go|M +2/−5|warpProfileNode,TestApplyLXOptionsMASQUEProfile|改 7b7e87b7f|回归入口|
|1873 e8824e729|option/masque_client_lx_test.go|M +12/−15|〔略〕|改 604c109ee|回归入口|
|1874 604c109ee|option/masque_client_lx_test.go|M +1/−1|TestMASQUEClientProfileEqualsUpstreamKeys|改 cd13204fc|回归入口|
|1875 cd13204fc|box_lx_masque_profile_new_test.go|M +7/−2|TestApplyLXOptionsMASQUEProfileBox|同 |回归入口|
|1875 cd13204fc|option/masque_client_lx_test.go|M +1/−0|TestMASQUEClientProfileRejects|改 1fd775a8f|回归入口|
|1876 1fd775a8f|option/masque_client_lx_test.go|M +67/−3|TestMASQUEClientProfileEqualsSPECSamples|改 1e348f63d|回归入口|
|1887 fc57dde4a|log/platform_entry_lx_test.go|A +246/−0|TestPlatformWriterGluedLine,TestPlatformEntryFields,TestPlatformWritersMixed,TestPlatformEntryTrailingLineBreaks|改 11f2630ea ≈ec0005089|回归入口|
|1888 3229038f6|daemon/log_line_lx_test.go|A +247/−0|TestSubscribeLogForms,TestSubscribeLogEmptyRequestCompatible,TestLogLineSharesText,TestSubscribeLogConcurrent|改 11f2630ea ≈1c9549419|回归入口|
|1888 3229038f6|experimental/libbox/command_client_log_lx_test.go|A +91/−0|TestCommandClientLogForms|改 c11d90ee2|回归入口|
|1891 11f2630ea|daemon/log_line_box_lx_test.go|A +69/−0|TestBoxPlatformLogEntry|改 c11d90ee2 ≈22c838a16|回归入口|
|1891 11f2630ea|daemon/log_line_lx_test.go|M +3/−2|newLogLineStand|改 c11d90ee2 ≈22c838a16|回归入口|
|1891 11f2630ea|log/platform_entry_lx_test.go|M +2/−2|goldenContext,newGoldenFactory|改 c11d90ee2 ≈22c838a16|回归入口|
|1892 c11d90ee2|daemon/log_line_box_lx_test.go|M +3/−1|TestBoxPlatformLogEntry|同 22c838a16 ≈485d52ce9|回归入口|
|1892 c11d90ee2|daemon/log_line_lx_test.go|M +6/−0|checkStructuredLogLines|改 9613fa9ac ≈485d52ce9|回归入口|
|1892 c11d90ee2|experimental/libbox/command_client_log_lx_test.go|M +2/−2|SubscribeLog,TestCommandClientLogForms|改 9613fa9ac ≈485d52ce9|回归入口|
|1892 c11d90ee2|log/platform_entry_lx_test.go|M +9/−1|checkEntries,TestPlatformEntryFields|改 9613fa9ac ≈485d52ce9|回归入口|
|1894 9613fa9ac|cmd/sing-box/cmd_api_logs_lx_test.go|A +29/−0|TestAPILogLine|同 |回归入口|
|1894 9613fa9ac|daemon/log_line_lx_test.go|M +9/−73|TestSubscribeLogForms,TestSubscribeLogObjects,TestSubscribeLogEmptyRequestCompatible,TestLogLineSharesText|同 1c9549419|回归入口|
|1894 9613fa9ac|experimental/libbox/command_client_log_lx_test.go|M +5/−9|Recv,SubscribeLog,WriteLogs|同 1c9549419|回归入口|
|1894 9613fa9ac|log/platform_entry_lx_test.go|M +17/−6|TestPlatformEntryBuildsNoString|同 ec0005089|回归入口|
|1897 c2e20a959|protocol/group/urltest_base_domain_lx_test.go|A +48/−0|TestStickyBaseDomain|改 868851936|回归入口|
|1899 d14f5adcd|protocol/group/urltest_balance_lx_test.go|M +6/−5|TestBalancerUnknownModeRejected,TestBalancerDefaults,TestBalancerStickyHashEmptyIsDefault|同 c5c871a2a ≈b5325588d|回归入口|
|1899 d14f5adcd|protocol/group/urltest_balance_ref_lx_test.go|M +10/−4|pick|同 c5c871a2a ≈b5325588d|回归入口|
|1899 d14f5adcd|protocol/group/urltest_rr_algorithm_lx_test.go|M +2/−2|TestRRAlgo_K5_circleAndAnswer,watchedOn|改 c5c871a2a ≈b5325588d|回归入口|
|1899 d14f5adcd|protocol/group/urltest_rr_coverage_lx_test.go|M +7/−7|TestRRCov_K2_premises,TestRRCov_K2_evictionAndErasure,TestRRCov_K2_shiftBack,TestRRCov_stickyHashIsHashOfStickyKey|改 c5c871a2a ≈b5325588d|回归入口|
|1899 d14f5adcd|protocol/group/urltest_rr_heal_lx_test.go|M +1/−1|failAt|改 c5c871a2a ≈b5325588d|回归入口|
|1899 d14f5adcd|protocol/group/urltest_rr_shift_lx_test.go|M +5/−3|TestRRShift_ipWithoutDomain,TestRRShift_tableBounded|改 c5c871a2a ≈b5325588d|回归入口|
|1899 d14f5adcd|protocol/group/urltest_rr_site_lx_test.go|A +644/−0|TestRRSite_39_movesOnRetry,TestRRSite_40_deadHost,TestRRSite_41_circle,TestRRSite_K7_scheduledRun,TestRRSite_42_erasesOthers…|改 868851936|回归入口|
|1899 d14f5adcd|protocol/group/urltest_rr_udp_lx_test.go|M +1/−1|TestRRUDP_keyTableUntouched|改 c5c871a2a ≈b5325588d|回归入口|
|1899 d14f5adcd|protocol/group/urltest_sticky_bench_lx_test.go|A +44/−0|BenchmarkStickyKey|改 c5c871a2a ≈b5325588d|回归入口|
|1899 d14f5adcd|protocol/group/urltest_sticky_box_lx_test.go|A +74/−0|TestStickyBox|同 c5c871a2a ≈b5325588d|回归入口|
|1899 d14f5adcd|protocol/group/urltest_sticky_chain_lx_test.go|A +187/−0|TestStickyChain_startErrors,TestStickyChain_default,TestStickyChain_takenValue,TestStickyBaseDomain_slot,TestStickyBaseDomain_noName|改 c5c871a2a ≈b5325588d|回归入口|
|1899 d14f5adcd|protocol/group/urltest_sticky_legacy_lx_test.go|A +162/−0|TestStickyLegacy_keys,TestStickyLegacy_shifts|改 c5c871a2a ≈b5325588d|回归入口|
|1901 868851936|protocol/group/urltest_base_domain_lx_test.go|M +3/−0|TestStickyBaseDomain|同 c5c871a2a|回归入口|
|1901 868851936|protocol/group/urltest_rr_site_lx_test.go|M +125/−13|TestRRSite_K7_manualAndNetwork,TestRRSite_deadSlotSpreads|改 c5c871a2a|回归入口|
|1904 c5c871a2a|protocol/group/urltest_balance_lx_test.go|M +6/−5|TestBalancerUnknownModeRejected,TestBalancerDefaults,TestBalancerStickyHashEmptyIsDefault|同 f7cd97430 ≈b5325588d|回归入口|
|1904 c5c871a2a|protocol/group/urltest_balance_ref_lx_test.go|M +10/−4|pick|同 f7cd97430 ≈b5325588d|回归入口|
|1904 c5c871a2a|protocol/group/urltest_base_domain_lx_test.go|A +51/−0|TestStickyBaseDomain|同 f7cd97430 ≈b5325588d|回归入口|
|1904 c5c871a2a|protocol/group/urltest_rr_algorithm_lx_test.go|M +2/−2|TestRRAlgo_K5_circleAndAnswer,watchedOn|改 f7cd97430 ≈b5325588d|回归入口|
|1904 c5c871a2a|protocol/group/urltest_rr_coverage_lx_test.go|M +7/−7|TestRRCov_K2_premises,TestRRCov_K2_evictionAndErasure,TestRRCov_K2_shiftBack,TestRRCov_stickyHashIsHashOfStickyKey|改 f7cd97430 ≈b5325588d|回归入口|
|1904 c5c871a2a|protocol/group/urltest_rr_heal_lx_test.go|M +1/−1|failAt|改 f7cd97430 ≈b5325588d|回归入口|
|1904 c5c871a2a|protocol/group/urltest_rr_shift_lx_test.go|M +5/−3|TestRRShift_ipWithoutDomain,TestRRShift_tableBounded|同 f7cd97430 ≈b5325588d|回归入口|
|1904 c5c871a2a|protocol/group/urltest_rr_site_lx_test.go|A +756/−0|TestRRSite_39_movesOnRetry,TestRRSite_40_deadHost,TestRRSite_41_circle,TestRRSite_K7_scheduledRun,TestRRSite_K7_manualAndNetwork…|同 f7cd97430 ≈f7cd97430|回归入口|
|1904 c5c871a2a|protocol/group/urltest_rr_udp_lx_test.go|M +1/−1|TestRRUDP_keyTableUntouched|同 f7cd97430 ≈b5325588d|回归入口|
|1904 c5c871a2a|protocol/group/urltest_sticky_bench_lx_test.go|A +44/−0|BenchmarkStickyKey|同 f7cd97430 ≈f7cd97430|回归入口|
|1904 c5c871a2a|protocol/group/urltest_sticky_box_lx_test.go|A +74/−0|TestStickyBox|同 f7cd97430 ≈b5325588d|回归入口|
|1904 c5c871a2a|protocol/group/urltest_sticky_chain_lx_test.go|A +187/−0|TestStickyChain_startErrors,TestStickyChain_default,TestStickyChain_takenValue,TestStickyBaseDomain_slot,TestStickyBaseDomain_noName|同 f7cd97430 ≈f7cd97430|回归入口|
|1904 c5c871a2a|protocol/group/urltest_sticky_legacy_lx_test.go|A +162/−0|TestStickyLegacy_keys,TestStickyLegacy_shifts|同 f7cd97430 ≈f7cd97430|回归入口|
|1905 f7cd97430|protocol/group/urltest_balance_lx_test.go|M +6/−5|TestBalancerUnknownModeRejected,TestBalancerDefaults,TestBalancerStickyHashEmptyIsDefault|同 b5325588d ≈b5325588d|回归入口|
|1905 f7cd97430|protocol/group/urltest_balance_ref_lx_test.go|M +10/−4|pick|同 b5325588d ≈b5325588d|回归入口|
|1905 f7cd97430|protocol/group/urltest_base_domain_lx_test.go|A +51/−0|TestStickyBaseDomain|同 b5325588d ≈b5325588d|回归入口|
|1905 f7cd97430|protocol/group/urltest_rr_algorithm_lx_test.go|M +2/−2|TestRRAlgo_K5_circleAndAnswer,watchedOn|改 b5325588d ≈b5325588d|回归入口|
|1905 f7cd97430|protocol/group/urltest_rr_coverage_lx_test.go|M +7/−7|TestRRCov_K2_premises,TestRRCov_K2_evictionAndErasure,TestRRCov_K2_shiftBack,TestRRCov_stickyHashIsHashOfStickyKey|改 b5325588d ≈b5325588d|回归入口|
|1905 f7cd97430|protocol/group/urltest_rr_heal_lx_test.go|M +1/−1|failAt|改 b5325588d ≈b5325588d|回归入口|
|1905 f7cd97430|protocol/group/urltest_rr_shift_lx_test.go|M +5/−3|TestRRShift_ipWithoutDomain,TestRRShift_tableBounded|同 b5325588d ≈b5325588d|回归入口|
|1905 f7cd97430|protocol/group/urltest_rr_site_lx_test.go|A +756/−0|TestRRSite_39_movesOnRetry,TestRRSite_40_deadHost,TestRRSite_41_circle,TestRRSite_K7_scheduledRun,TestRRSite_K7_manualAndNetwork…|同 b5325588d ≈c5c871a2a|回归入口|
|1905 f7cd97430|protocol/group/urltest_rr_udp_lx_test.go|M +1/−1|TestRRUDP_keyTableUntouched|同 b5325588d ≈b5325588d|回归入口|
|1905 f7cd97430|protocol/group/urltest_sticky_bench_lx_test.go|A +44/−0|BenchmarkStickyKey|同 b5325588d ≈c5c871a2a|回归入口|
|1905 f7cd97430|protocol/group/urltest_sticky_box_lx_test.go|A +74/−0|TestStickyBox|同 b5325588d ≈b5325588d|回归入口|
|1905 f7cd97430|protocol/group/urltest_sticky_chain_lx_test.go|A +187/−0|TestStickyChain_startErrors,TestStickyChain_default,TestStickyChain_takenValue,TestStickyBaseDomain_slot,TestStickyBaseDomain_noName|同 b5325588d ≈c5c871a2a|回归入口|
|1905 f7cd97430|protocol/group/urltest_sticky_legacy_lx_test.go|A +162/−0|TestStickyLegacy_keys,TestStickyLegacy_shifts|同 b5325588d ≈c5c871a2a|回归入口|
|1907 ec0005089|log/platform_entry_lx_test.go|A +246/−0|TestPlatformWriterGluedLine,TestPlatformEntryFields,TestPlatformWritersMixed,TestPlatformEntryTrailingLineBreaks|改 22c838a16 ≈fc57dde4a|回归入口|
|1908 1c9549419|daemon/log_line_lx_test.go|A +247/−0|TestSubscribeLogForms,TestSubscribeLogEmptyRequestCompatible,TestLogLineSharesText,TestSubscribeLogConcurrent|改 22c838a16 ≈3229038f6|回归入口|
|1908 1c9549419|experimental/libbox/command_client_log_lx_test.go|A +93/−0|TestCommandClientLogForms|改 485d52ce9|回归入口|
|1911 22c838a16|daemon/log_line_box_lx_test.go|A +69/−0|TestBoxPlatformLogEntry|改 485d52ce9 ≈11f2630ea|回归入口|
|1911 22c838a16|daemon/log_line_lx_test.go|M +3/−2|newLogLineStand|改 485d52ce9 ≈11f2630ea|回归入口|
|1911 22c838a16|log/platform_entry_lx_test.go|M +2/−2|goldenContext,newGoldenFactory|改 485d52ce9 ≈11f2630ea|回归入口|
|1912 485d52ce9|daemon/log_line_box_lx_test.go|M +3/−1|TestBoxPlatformLogEntry|同  ≈c11d90ee2|回归入口|
|1912 485d52ce9|daemon/log_line_lx_test.go|M +6/−0|checkStructuredLogLines|改  ≈c11d90ee2|回归入口|
|1912 485d52ce9|experimental/libbox/command_client_log_lx_test.go|M +2/−2|SubscribeLog,TestCommandClientLogForms|改  ≈c11d90ee2|回归入口|
|1912 485d52ce9|log/platform_entry_lx_test.go|M +9/−1|checkEntries,TestPlatformEntryFields|改  ≈c11d90ee2|回归入口|
|1915 b5325588d|protocol/group/urltest_balance_lx_test.go|M +6/−5|TestBalancerUnknownModeRejected,TestBalancerDefaults,TestBalancerStickyHashEmptyIsDefault|同  ≈f7cd97430|回归入口|
|1915 b5325588d|protocol/group/urltest_balance_ref_lx_test.go|M +10/−4|pick|同  ≈f7cd97430|回归入口|
|1915 b5325588d|protocol/group/urltest_base_domain_lx_test.go|A +51/−0|TestStickyBaseDomain|同  ≈f7cd97430|回归入口|
|1915 b5325588d|protocol/group/urltest_rr_algorithm_lx_test.go|M +2/−2|TestRRAlgo_K5_circleAndAnswer,watchedOn|改 8bd6f31c8 ≈f7cd97430|回归入口|
|1915 b5325588d|protocol/group/urltest_rr_coverage_lx_test.go|M +7/−7|TestRRCov_K2_premises,TestRRCov_K2_evictionAndErasure,TestRRCov_K2_shiftBack,TestRRCov_stickyHashIsHashOfStickyKey|改 99894e209 ≈f7cd97430|回归入口|
|1915 b5325588d|protocol/group/urltest_rr_heal_lx_test.go|M +1/−1|failAt|改 65ad6e660 ≈f7cd97430|回归入口|
|1915 b5325588d|protocol/group/urltest_rr_shift_lx_test.go|M +5/−3|TestRRShift_ipWithoutDomain,TestRRShift_tableBounded|改  ≈f7cd97430|回归入口|
|1915 b5325588d|protocol/group/urltest_rr_site_lx_test.go|A +756/−0|TestRRSite_39_movesOnRetry,TestRRSite_40_deadHost,TestRRSite_41_circle,TestRRSite_K7_scheduledRun,TestRRSite_K7_manualAndNetwork…|改 |回归入口|
|1915 b5325588d|protocol/group/urltest_rr_udp_lx_test.go|M +1/−1|TestRRUDP_keyTableUntouched|改  ≈f7cd97430|回归入口|
|1915 b5325588d|protocol/group/urltest_sticky_bench_lx_test.go|A +44/−0|BenchmarkStickyKey|改  ≈d14f5adcd|回归入口|
|1915 b5325588d|protocol/group/urltest_sticky_box_lx_test.go|A +74/−0|TestStickyBox|同  ≈f7cd97430|回归入口|
|1915 b5325588d|protocol/group/urltest_sticky_chain_lx_test.go|A +187/−0|TestStickyChain_startErrors,TestStickyChain_default,TestStickyChain_takenValue,TestStickyBaseDomain_slot,TestStickyBaseDomain_noName|改  ≈d14f5adcd|回归入口|
|1915 b5325588d|protocol/group/urltest_sticky_legacy_lx_test.go|A +162/−0|TestStickyLegacy_keys,TestStickyLegacy_shifts|改  ≈d14f5adcd|回归入口|
|1926 e67832888|experimental/clashapi/delay_lx_test.go|A +237/−0|TestDelayCustomCA,TestProxyDelayCancellation|同 416fe277c ≈995b41f5f|回归入口|
|1927 37e6b3e63|daemon/probe_context_live_lx_test.go|A +60/−0|TestLxURLTestOutboundCertificate|改 e2284e8e1 ≈abfa270cb|回归入口|
|1927 37e6b3e63|daemon/probe_context_lx_test.go|A +58/−0|TestLxProbeContext|改 416fe277c ≈995b41f5f|回归入口|
|1929 e2284e8e1|daemon/probe_context_live_lx_test.go|M +12/−2|TestLxURLTestOutboundCertificate|改 416fe277c ≈6893fb803|回归入口|
|1931 416fe277c|daemon/probe_context_live_lx_test.go|A +70/−0|TestLxURLTestOutboundCertificate|改 abfa270cb ≈995b41f5f|回归入口|
|1931 416fe277c|daemon/probe_context_lx_test.go|A +58/−0|TestLxProbeContext|改 abfa270cb ≈995b41f5f|回归入口|
|1931 416fe277c|experimental/clashapi/delay_lx_test.go|A +237/−0|TestDelayCustomCA,TestProxyDelayCancellation|同 2def1b4e3 ≈995b41f5f|回归入口|
|1934 2def1b4e3|experimental/clashapi/delay_lx_test.go|A +237/−0|TestDelayCustomCA,TestProxyDelayCancellation|同 26cce7f12 ≈995b41f5f|回归入口|
|1935 abfa270cb|daemon/probe_context_live_lx_test.go|A +60/−0|TestLxURLTestOutboundCertificate|改 6893fb803 ≈37e6b3e63|回归入口|
|1935 abfa270cb|daemon/probe_context_lx_test.go|A +58/−0|TestLxProbeContext|改 26cce7f12 ≈995b41f5f|回归入口|
|1940 6893fb803|daemon/probe_context_live_lx_test.go|M +12/−2|TestLxURLTestOutboundCertificate|改 26cce7f12 ≈e2284e8e1|回归入口|
|1944 26cce7f12|daemon/probe_context_live_lx_test.go|A +70/−0|TestLxURLTestOutboundCertificate|改 995b41f5f ≈995b41f5f|回归入口|
|1944 26cce7f12|daemon/probe_context_lx_test.go|A +58/−0|TestLxProbeContext|改 995b41f5f ≈995b41f5f|回归入口|
|1944 26cce7f12|experimental/clashapi/delay_lx_test.go|A +237/−0|TestDelayCustomCA,TestProxyDelayCancellation|同 995b41f5f ≈995b41f5f|回归入口|
|1954 995b41f5f|daemon/probe_context_live_lx_test.go|A +70/−0|TestLxURLTestOutboundCertificate|改 75e931e05 ≈26cce7f12|回归入口|
|1954 995b41f5f|daemon/probe_context_lx_test.go|A +58/−0|TestLxProbeContext|改 75e931e05 ≈26cce7f12|回归入口|
|1954 995b41f5f|experimental/clashapi/delay_lx_test.go|A +237/−0|TestDelayCustomCA,TestProxyDelayCancellation|同  ≈26cce7f12|回归入口|
|1958 8bd6f31c8|box_lx_detour_test.go|M +2/−2||改 a9aa6ab78|回归入口|
|1958 8bd6f31c8|box_lx_masque_removed_test.go|A +22/−0|TestMASQUEOutboundRemoved|同 |回归入口|
|1958 8bd6f31c8|box_lx_mtu_test.go|M +0/−1|mtuTestContext|改 7522d773e|回归入口|
|1958 8bd6f31c8|common/lxmtu/lxmtu_test.go|M +1/−6|TestTable,TestResolverМ2ChainHop|改 2d369bfa7|回归入口|
|1958 8bd6f31c8|option/lx_test.go|M +0/−20|TestMASQUEIdleTimeoutZeroIsAValue|改 1e348f63d|回归入口|
|1958 8bd6f31c8|protocol/group/urltest_rr_algorithm_lx_test.go|M +1/−1|Type|同 |回归入口|
|1958 8bd6f31c8|protocol/masque/auto_h2_recover_lx_test.go|D +0/−123|TestAutoRememberedH2FailureTriesH3,TestAutoRememberedH2FailureForgetsOnTotalFailure,TestAutoRememberedH2FailureWaitsForSlowH3,TestAutoRememberedH2KeptOnCallerCancellation,TestFixedH2NeverTriesH3|离  ≈d83f565da|回归入口|
|1958 8bd6f31c8|protocol/masque/auto_memory_lx_test.go|D +0/−133|TestAutoFirstH2WinIsRememberedBriefly,TestAutoH2WindowClimbsLadderAndResets,TestAutoH2WindowOffWhenUnwired,TestAutoH2LadderIsSane|离  ≈d83f565da|回归入口|
|1958 8bd6f31c8|protocol/masque/auto_vhttp_lx_test.go|D +0/−567|TestEffectiveNetworkStartsWithH3,TestEffectiveNetworkHonoursConfiguredWhenNotAuto,TestRememberNetworkSticks,TestRememberNetworkIsRaceFree,TestAutoTimeoutConstantIsSane…|离 f2d50f7d3 ≈d83f565da|回归入口|
|1958 8bd6f31c8|protocol/masque/close_wedge_lx_test.go|D +0/−267|TestH3DialReturnsWhenDetourConnLacksReadDeadline,TestCloseDoesNotWaitForDialInFlight,TestSessionBuiltAfterCloseIsTornDown|离  ≈d83f565da|回归入口|
|1958 8bd6f31c8|protocol/masque/connect_bound_lx_test.go|D +0/−386|TestH3ConnectExchangeBounded,TestH3ConnectExchangeHonoursCaller,TestH3ConnectExchangeBoundLeavesTunnel,TestH2ConnectExchangeBounded,TestAutoConnectExchangeBoundedWhenH2Fails|离 |回归入口|
|1958 8bd6f31c8|protocol/masque/conntest_lx_test.go|D +0/−125|TestConnTestAuth_status,TestConnTestQUIC,TestConnTestTunnelReused,TestConnTestNoTraceLx|离  ≈d83f565da|回归入口|
|1958 8bd6f31c8|protocol/masque/device_lx_test.go|D +0/−156|TestTunnelDeviceCarriesPacketsBothWays,TestTunnelDeviceCloseDuringRead|离 |回归入口|
|1958 8bd6f31c8|protocol/masque/dials_destination_lx_test.go|M +1/−1||同 |回归入口|
|1958 8bd6f31c8|protocol/masque/h2_tls_client_lx_test.go|D +0/−206|TestH2TLSClientKeepsPinning,TestH2TLSClientPinningRejectsOtherKey,TestH2TLSClientSkipCertVerify,TestH2TLSClientEmptyServerName,TestH2TLSClientIgnoresUnsupportedTLSKeys|离 |回归入口|
|1958 8bd6f31c8|protocol/masque/idle_default_lx_test.go|D +0/−78|TestIdleWindowPriority,TestNewOutboundIdleTimeoutFromContext|离  ≈d83f565da|回归入口|
|1958 8bd6f31c8|protocol/masque/legacy_options_lx_test.go|D +0/−209|TestResolveLegacySNI,TestResolveLegacyBools,TestResolveLegacyFallbackDelay,TestResolveLegacyAllocatesTLS,TestResolveLegacyNoReportWithoutLegacy…|离 |回归入口|
|1958 8bd6f31c8|protocol/masque/lifecycle_test.go|D +0/−85|TestTeardownGenerationGuard,TestTeardownIdempotent,TestClosePreventsNewSession|离  ≈d83f565da|回归入口|
|1958 8bd6f31c8|protocol/masque/outbound_test.go|D +0/−90|TestParsePrefixes,TestParseECKeys|离 |回归入口|
|1958 8bd6f31c8|protocol/masque/outer_packet_size_lx_test.go|D +0/−61|TestOuterInitialPacketSize,TestNewOutboundInitialPacketSizeFromMTU|离  ≈d83f565da|回归入口|
|1958 8bd6f31c8|protocol/masque/oversize_datagram_lx_test.go|D +0/−111|TestH3DialSurvivesOversizeDatagramThroughDetour|离  ≈d83f565da|回归入口|
|1958 8bd6f31c8|protocol/masque/pump_fatal_lx_test.go|D +0/−77|TestPumpFatalLogsOnLiveCtxOnly,TestPumpFromTunnelWarnsOnceAndTearsDown|离  ≈d83f565da|回归入口|
|1958 8bd6f31c8|protocol/masque/sniff_guard_lx_test.go|D +0/−250|TestAutoH3FastFailureRetriedBeforeFallback,TestAutoSilentH3LeavesPairForNextH3Leg,TestAutoSilentH3PairSurvivesLaterH2Leg,TestAutoRememberedH2KeepsQUICPair,TestAutoLegsWithoutGuard|离 f2d50f7d3|回归入口|
|1958 8bd6f31c8|protocol/masque/standard_uri_lx_test.go|D +0/−81|TestLxMASQUEStandardWithoutURIIsOneError,TestLxMASQUEStandardH2StillRejectedWhenURIIsSet,TestLxMASQUECloudflareNeedsNoURI|离  ≈d83f565da|回归入口|
|1958 8bd6f31c8|route/fast_fail_masque_lx_test.go|M +2/−2|TestFastFail_J2_MASQUETypes|同 |回归入口|
|1958 8bd6f31c8|test/masque_lx_test.go|D +0/−64|TestMASQUEOptionDecode|离  ≈d83f565da|回归入口|
|1958 8bd6f31c8|transport/masque/client_h2_test.go|D +0/−83|TestH2ReassemblyAcrossDataFrames,TestH2NonZeroCapsuleSkipped|离 7ded41111 ≈d83f565da|回归入口|
|1958 8bd6f31c8|transport/masque/connectip/capsule_test.go|D +0/−120|TestRouteAdvertisementRoundTrip,TestAddressAssignRoundTrip,TestIPv4Checksum,TestIPv4ChecksumWithOptions|离  ≈d83f565da|回归入口|
|1958 8bd6f31c8|transport/masque/connectip/icmp_mtu_lx_test.go|D +0/−183|TestICMPAdvertisedMTU,TestWritePacketTooBigAdvertisesBudget|离 |回归入口|
|1958 8bd6f31c8|transport/masque/connectip/read_queued_lx_test.go|D +0/−106|TestReadQueuedPacket|离 |回归入口|
|1958 8bd6f31c8|transport/masque/hang_lx_test.go|D +0/−155|TestH2CloseDoesNotWaitForStuckWriter,TestH2CloseSendsResetWhenIdle,TestReadResponseHonoursContext,TestReadResponseReleasesStreamOnSuccess|离  ≈d83f565da|回归入口|
|1958 8bd6f31c8|transport/masque/idle_timeout_lx_test.go|M +1/−1||同 |回归入口|
|1958 8bd6f31c8|transport/masque/profile_test.go|D +0/−108|TestParseProfile,TestPrepareTLSConfigPinning,TestVerifyPinnedCert|离  ≈d83f565da|回归入口|
|1960 b04fdad0e|lx-test/hostingress/masque_detour_group_lx_test.go|A +121/−0|TestMASQUEFollowsDetourGroup|同 |回归入口|
|1964 da66c1586|protocol/masque/client_mtu_lx_test.go|A +238/−0|TestMTULimitHTTP3,TestMTULimitHTTP2,TestMTULimitFollowsVersion,TestMTULimitKeepsSmallMTU|改 6fb10d9b1|回归入口|
|1964 da66c1586|transport/http/client_h3_requests_lx_test.go|A +80/−0|TestLXHTTP3RequestLimit,TestLXHTTP3RequestLimitVarint|同 |回归入口|
|1964 da66c1586|transport/masque/client_mtu_lx_test.go|A +29/−0|TestTunnelMTULx|改 03f4e1662|回归入口|
|1966 6fb10d9b1|protocol/masque/client_mtu_lx_test.go|M +1/−4|startMTUServer,newMTUStand,TestMTULimitFollowsVersion|改 6b0f8cb2a|回归入口|
|1966 6fb10d9b1|protocol/masque/client_restart_lx_test.go|A +20/−0|TestRestartSessionRetriesHTTP3|改 6b0f8cb2a|回归入口|
|1968 57f6814cb|lx-test/startclose/tools_endpoint_start_lx_test.go|A +98/−0|TestToolsEndpointStart_LX|改 15d7c1299|回归入口|
|1968 57f6814cb|protocol/masque/tools_ready_lx_test.go|A +98/−0|TestToolsWaitEndpointReady,TestToolsWaitEndpointReadyOnDemand,TestToolsWaitEndpointReadyTimeout|改 1c5aaa76e|回归入口|
|1969 e03a604f2|protocol/ikev2/tools_ready_lx_test.go|A +252/−0|TestToolsWaitEndpointReady,TestToolsWaitEndpointReadyOnDemand,TestToolsWaitEndpointReadyTimeout,TestToolsWaitEndpointReadyClosed|改 ed61bae68|回归入口|
|1969 e03a604f2|protocol/openconnect/tools_ready_lx_test.go|A +173/−0|TestToolsWaitEndpointReady,TestToolsWaitEndpointReadyOnDemand,TestToolsWaitEndpointReadyTimeout,TestToolsWaitEndpointReadyClosed|改 8db5bb62c|回归入口|
|1969 e03a604f2|protocol/openvpn/tools_ready_lx_test.go|A +158/−0|TestToolsWaitEndpointReady,TestToolsWaitEndpointReadyOnDemand,TestToolsWaitEndpointReadyTimeout,TestToolsWaitEndpointReadyClosed|改 8db5bb62c|回归入口|
|1969 e03a604f2|protocol/sstp/tools_ready_lx_test.go|A +253/−0|TestToolsWaitEndpointReady,TestToolsWaitEndpointReadyOnDemand,TestToolsWaitEndpointReadyTimeout,TestToolsWaitEndpointReadyClosed|改 ed61bae68|回归入口|
|1971 6b0f8cb2a|protocol/masque/client_mtu_lx_test.go|M +27/−8|DialContext,startMTUServer,newMTUStand,requireSession,blockUDP…|改 1e348f63d|回归入口|
|1971 6b0f8cb2a|protocol/masque/client_restart_lx_test.go|M +1/−2|newMTUStand|改 e7517e853|回归入口|
|1973 1e348f63d|box_lx_masque_path_probe_test.go|A +129/−0|TestApplyLXOptionsMASQUEPathProbeTargets,TestApplyLXOptionsMASQUEPathProbeWithProfile,TestApplyLXOptionsMASQUEPathProbeErrors|离 eb8bbce6f|回归入口|
|1973 1e348f63d|option/lx_test.go|M +21/−1|TestLXMASQUEPathProbeCanonical|改 eb8bbce6f|回归入口|
|1973 1e348f63d|option/masque_client_lx_test.go|M +1/−1|TestMASQUEClientProfileSchema|改 7b7e87b7f|回归入口|
|1973 1e348f63d|protocol/masque/client_mtu_lx_test.go|M +8/−1|DialContext,startTunnelServer,startMTUServer|改 03f4e1662|回归入口|
|1973 1e348f63d|protocol/masque/client_path_probe_lx_test.go|A +250/−0|TestClientPathProbeFine,TestClientPathProbeTight,TestClientPathProbeOff,TestClientPathProbeClose|离 03f4e1662|回归入口|
|1973 1e348f63d|protocol/masque/path_probe_lx_test.go|A +622/−0|TestPathProbeScenario1Fine,TestPathProbeScenarios278Tight,TestPathProbeScenario3SecondTargetJudges,TestPathProbeScenario4ListOrder,TestPathProbeJudgeDoesNotWait…|离 03f4e1662|回归入口|
|1978 87992e40f|protocol/socks/outbound_network_lx_test.go|A +108/−0|TestLxOutboundNetworkByVersion|改 f03b9831d ≈e677989e3|回归入口|
|1979 f03b9831d|protocol/socks/outbound_network_lx_test.go|M +35/−4|TestLxOutboundNetworkByVersion|同 e677989e3 ≈288a901b1|回归入口|
|1983 3bf2aaf2d|common/lxmtu/masque_h3_test.go|A +59/−0|TestResolverOverMASQUEHTTP3Limit|改 03f4e1662|回归入口|
|1986 e6c2753f3|protocol/socks/fast_fail_lx_test.go|A +51/−0|TestFastFailFactsLx|改 c5c56a35c|回归入口|
|1986 e6c2753f3|protocol/tailscale/fast_fail_lx_test.go|A +17/−0|TestFastFailRoutesLx_NotStarted|同 6c9f9500d ≈6c9f9500d|回归入口|
|1987 01d5cfa9d|option/lx_fast_fail_test.go|M +199/−86|TestFastFail_C1_Off,TestFastFail_C1_K5_Off,TestFastFail_C2_C3_Forms,TestFastFail_K1_TrueIsTheDefaults,TestFastFail_K2_K3_K4_Forms…|同 6c9f9500d ≈6c9f9500d|回归入口|
|1987 01d5cfa9d|route/fast_fail_lx_test.go|M +5/−1|TestFastFail_O4_NoFloodDrop|同 6c9f9500d ≈6c9f9500d|回归入口|
|1987 01d5cfa9d|route/fast_fail_probe_lx_test.go|A +727/−0|TestFastFail_AU1_DirectScopes,TestFastFail_AU1_DirectBindInterface,TestFastFail_S25_SOCKS4,TestFastFail_S26_Network,TestFastFail_AU5_Order…|改 a7b382c29|回归入口|
|1988 a7b382c29|route/fast_fail_probe_lx_test.go|M +26/−0|TestFastFail_S37_DirectNoAnswer|改 12b86a260|回归入口|
|1990 12b86a260|route/fast_fail_probe_lx_test.go|M +148/−31|TestFastFail_PR5_PairsWrapByFamily,TestFastFail_S38_DirectNoAnswer,TestFastFail_PR4_EndpointNoAnswer,TestFastFail_PR5_AgedNoAnswer,TestFastFail_S39_NodeBack…|改 6c9f9500d|回归入口|
|1991 c5c56a35c|protocol/socks/fast_fail_lx_test.go|M +1/−0|TestFastFailFactsLx|同 6c9f9500d|回归入口|
|1993 6c9f9500d|option/lx_fast_fail_test.go|M +199/−86|TestFastFail_C1_Off,TestFastFail_C1_K5_Off,TestFastFail_C2_C3_Forms,TestFastFail_K1_TrueIsTheDefaults,TestFastFail_K2_K3_K4_Forms…|同  ≈01d5cfa9d|回归入口|
|1993 6c9f9500d|protocol/socks/fast_fail_lx_test.go|A +52/−0|TestFastFailFactsLx|同 |回归入口|
|1993 6c9f9500d|protocol/tailscale/fast_fail_lx_test.go|A +17/−0|TestFastFailRoutesLx_NotStarted|同  ≈e6c2753f3|回归入口|
|1993 6c9f9500d|route/fast_fail_lx_test.go|M +5/−1|TestFastFail_O4_NoFloodDrop|同 2d6273d73 ≈01d5cfa9d|回归入口|
|1993 6c9f9500d|route/fast_fail_probe_lx_test.go|A +870/−0|TestFastFail_AU1_DirectScopes,TestFastFail_AU1_DirectBindInterface,TestFastFail_S25_SOCKS4,TestFastFail_S26_Network,TestFastFail_AU5_Order…|改 7e359054c|回归入口|
|1997 03f4e1662|common/lxmtu/masque_h3_test.go|M +5/−5|TestResolverOverMASQUEHTTP3Limit|改 7b7e87b7f|回归入口|
|1997 03f4e1662|protocol/masque/client_mtu_lx_test.go|M +155/−22|TestMTULimitPacketArrives,TestMTULimitForwardedTooBig|改 7b7e87b7f|回归入口|
|1997 03f4e1662|protocol/masque/client_path_probe_lx_test.go|M +1/−1|requireLine|离 d8f0dccb9|回归入口|
|1997 03f4e1662|protocol/masque/path_probe_lx_test.go|M +5/−5|TestPathProbeScenario1Fine,TestPathProbeScenarios278Tight,TestPathProbeScenario4ListOrder,TestPathProbeScenario9NoFamily|离 eb8bbce6f|回归入口|
|1997 03f4e1662|transport/masque/client_mtu_lx_test.go|M +5/−5|TestTunnelMTULx|同 |回归入口|
|1999 6c44ed98d|transport/http/client_h3_datagram_size_lx_test.go|A +323/−0|TestLXHTTP3DatagramSize|改 ea56f6e19|回归入口|
|2010 7b7e87b7f|box_lx_masque_profile_test.go|M +31/−0|TestApplyLXOptionsMASQUEProfileMTU|改 7522d773e|回归入口|
|2010 7b7e87b7f|common/lxmtu/masque_h3_test.go|M +22/−0|TestResolverMASQUEProfileMTU|改 ea56f6e19|回归入口|
|2010 7b7e87b7f|option/masque_client_lx_test.go|M +32/−5|TestMASQUEClientProfileMTU|改 eb8bbce6f|回归入口|
|2010 7b7e87b7f|protocol/masque/client_mtu_lx_test.go|M +1/−1|TestMTULimitFollowsVersion|改 eb8bbce6f|回归入口|
|2010 7b7e87b7f|protocol/masque/client_profile_lx_test.go|M +57/−8|TestClientProfileMTU|改 eb8bbce6f|回归入口|
|2023 15d7c1299|lx-test/startclose/tools_endpoint_start_lx_test.go|A +98/−0|TestToolsEndpointStart_LX|改 744fa75f6|回归入口|
|2024 8db5bb62c|protocol/openconnect/tools_ready_lx_test.go|A +158/−0|TestToolsWaitEndpointReady,TestToolsWaitEndpointReadyTimeout,TestToolsWaitEndpointReadyClosed|改 ed61bae68|回归入口|
|2024 8db5bb62c|protocol/openvpn/tools_ready_lx_test.go|A +143/−0|TestToolsWaitEndpointReady,TestToolsWaitEndpointReadyTimeout,TestToolsWaitEndpointReadyClosed|改 ed61bae68|回归入口|
|2032 e677989e3|protocol/socks/outbound_network_lx_test.go|A +108/−0|TestLxOutboundNetworkByVersion|改 288a901b1 ≈87992e40f|回归入口|
|2033 288a901b1|protocol/socks/outbound_network_lx_test.go|M +35/−4|TestLxOutboundNetworkByVersion|同  ≈f03b9831d|回归入口|
|2039 51295b8d1|option/wireguard_awg3_test.go|M +5/−5|TestAWG3OptionsUnmarshal|同 615e3bc43 ≈615e3bc43|回归入口|
|2039 51295b8d1|transport/wireguard/device_awg3_test.go|M +3/−3|TestAwgIpcLinesAWG3,TestAwgIpcLinesAWG3SingleValueRange|改 615e3bc43 ≈615e3bc43|回归入口|
|2041 615e3bc43|option/wireguard_awg3_test.go|M +5/−5|TestAWG3OptionsUnmarshal|同  ≈51295b8d1|回归入口|
|2041 615e3bc43|transport/wireguard/device_awg3_test.go|M +3/−3|TestAwgIpcLinesAWG3,TestAwgIpcLinesAWG3SingleValueRange|改 d75d014dc ≈51295b8d1|回归入口|
|2048 d8f0dccb9|protocol/masque/client_path_probe_lx_test.go|M +89/−7|TestClientPathProbeWARPSegments,TestClientPathProbeInitialPacket|离 c40ef13d3|回归入口|
|2048 d8f0dccb9|protocol/masque/path_probe_size_lx_test.go|A +52/−0|TestPathProbeSizes|离 eb8bbce6f|回归入口|
|2050 c40ef13d3|protocol/masque/client_path_probe_lx_test.go|M +7/−5|TestClientPathProbeTight|离 eb8bbce6f|回归入口|
|2074 d13306733|lx-test/chain/chain_wireguard_lx_test.go|M +3/−1|TestChainGroupMeasuresChainPathКритерий1|改 7e84cd544 ≈ef4e84c4b|回归入口|
|2076 7e84cd544|lx-test/chain/chain_wireguard_lx_test.go|M +3/−4|TestChainGroupMeasuresChainPathКритерий1|改 ea56f6e19 ≈e7e48d2a3|回归入口|
|2077 e7517e853|protocol/masque/client_restart_lx_test.go|M +108/−0|TestRestartSessionStuckCloseKeepsPacketPath|同 |回归入口|
|2080 ac7720fcd|experimental/cachefile/release_lx_test.go|M +41/−0|TestReleasedInstanceDropsPendingWrites|同 |回归入口|
|2081 bd250e3de|experimental/libbox/platform_retain_lx_test.go|M +62/−0|TestCloseServiceDuringInterfaceUpdate|同 812bd929d|回归入口|
|2082 bdce23450|experimental/libbox/report_rotation_wiring_lx_test.go|A +124/−0|TestOOMRecorderStartCapsArchive,TestPromoteOOMDraftCapsArchive,TestOOMOwnerCallbackCapsArchive,TestPowerReportCapsArchive|同 c641e4f0f ≈c641e4f0f|回归入口|
|2087 23fa52b7a|protocol/chain/detour_path_lx_test.go|A +126/−0|TestDetourPathDisabledPosition,TestDetourPathDirectOnPosition,TestDetourPathGroupPicksDirect,TestDetourPathDirectOnEntry|同 f3421e524 ≈f3421e524|回归入口|
|2088 f06caca43|protocol/chain/chain_test.go|M +49/−0|TestHopToggleConcurrentPersistence|改 ea56f6e19 ≈576ab7723|回归入口|
|2089 d1a880022|common/sniff/lx_sniffers_test.go|M +38/−0|TestSniffOpenVPNClientClockAhead,TestSniffOpenVPNRandomData|同 26b6727f5 ≈26b6727f5|回归入口|
|2092 bc365f04a|route/sniff_order_lx_test.go|A +88/−0|TestDefaultPacketSniffersLX,TestDefaultStreamSniffersLX|同 bf0ce5bc1|回归入口|
|2093 d50f09e9e|common/dialer/carrier_lx_test.go|M +2/−2|TestLookupHidesSniffGuard|改 ea56f6e19 ≈f8f45108d|回归入口|
|2097 f01f133bf|dns/transport/group/group_test.go|M +25/−0|TestExchangeDuringStart|同 1373463ab ≈1373463ab|回归入口|
|2098 7f29bcbf8|protocol/impair/stream_test.go|A +105/−0|TestStreamEndDelayed,TestStreamEndHeldByOutage|同 02b813a1a ≈02b813a1a|回归入口|
|2101 7e359054c|route/fast_fail_probe_lx_test.go|M +79/−0|TestFastFail_PR1_NodeWithoutTCP,TestFastFail_PR4_HandshakeRefused|同 |回归入口|
|2102 eca772d69|protocol/ikev2/fast_fail_lx_test.go|A +39/−0|TestFastFail_J3_IKEv2Session|同 |回归入口|
|2102 eca772d69|protocol/sstp/fast_fail_lx_test.go|A +40/−0|TestFastFail_J3_SSTPSession|同 |回归入口|
|2104 55a24ee72|transport/http/handshake_outage_lx_test.go|M +81/−2|TestLXConnectHandshakeBoundSparesDialHTTP2,TestLXConnectOutageHTTP2NoSettings|同 |回归入口|
|2105 7193b8a23|route/dns_hijack_async_lx_test.go|M +76/−80|TestHijackDNSPacket_hungExchangeDoesNotBlockCaller,TestHijackDNSPacket_overLimitDropsWithoutBlocking,TestHijackDNSPacket_hungDialDoesNotBlockCaller|改 0774d896d ≈c8a10a441|回归入口|
|2107 924cde62b|common/tlsfragment/conn_ackwait_write_error_lx_test.go|A +33/−0|TestAckWaitWriteErrorPastBudgetLx|同 018438272|回归入口|
|2108 0774d896d|route/dns_hijack_async_lx_test.go|M +5/−0||同 c8a10a441 ≈4292aed59|回归入口|
|2109 144a7a983|transport/http/forward_watch_lx_test.go|M +33/−0|TestLXForwardHalfClosedClientDropped|同 |回归入口|
|2110 348168066|transport/v2rayxhttp/packetup_close_test.go|A +160/−0|TestPacketUpCloseDeliversTail,TestPacketUpCloseKeepsSessionForTail,TestPacketUpCloseIdleIsImmediate,TestPacketUpCloseFailedPostEndsDrain|改 258a6d620 ≈4eee8c8a6|回归入口|
|2110 348168066|transport/v2rayxhttp/packetup_test.go|M +29/−12|TestPacketUpFailedPostFailsStream,TestPacketUpCloseWithHeldResponses|改 258a6d620 ≈4eee8c8a6|回归入口|
|2112 3a27e4f12|transport/v2rayxhttp/breaker_test.go|M +1/−0|TestBreakerTripsAndEvicts|改 4f06f42cd ≈414689842|回归入口|
|2112 3a27e4f12|transport/v2rayxhttp/deadline_test.go|M +0/−1||改 b20532b31 ≈414689842|回归入口|
|2112 3a27e4f12|transport/v2rayxhttp/xmux_packetup_test.go|M +0/−1|TestPacketUpUploadsCountAgainstRequestLimit|同 414689842 ≈414689842|回归入口|
|2112 3a27e4f12|transport/v2rayxhttp/xmux_parallel_test.go|A +53/−0|TestXmuxHandoutCountsStream,TestXmuxEvictionSparesHandedOut|同 414689842 ≈414689842|回归入口|
|2112 3a27e4f12|transport/v2rayxhttp/xmux_test.go|M +0/−5|TestXmuxReusesConnection,TestXmuxConcurrencyLimit,TestXmuxDeferredClose,TestXmuxReleaseIsIdempotent,TestXmuxManagerCloseKeepsLiveStreams|改 b20532b31 ≈414689842|回归入口|
|2113 b9bc36c7f|transport/v2rayxhttp/read_deadline_late_test.go|A +69/−0|TestReadDeadlineExpiredBeforeResponse|改 ca6c6e3b7 ≈b4e52a2df|回归入口|
|2114 4f06f42cd|transport/v2rayxhttp/breaker_pool_test.go|A +97/−0|TestBackoffHoldsPoolGrowth,TestBackoffGatesFullConcurrency|同 47121357e ≈47121357e|回归入口|
|2114 4f06f42cd|transport/v2rayxhttp/breaker_test.go|M +2/−2|TestBackoffGatesOnlyEmptyPool,TestBackoffGatesOpeningOnly|改 ca6c6e3b7 ≈47121357e|回归入口|
|2116 ca6c6e3b7|transport/v2rayxhttp/breaker_test.go|M +0/−6|TestReadAfterLocalCloseIsErrClosed|同 258a6d620 ≈3bf45e6b9|回归入口|
|2116 ca6c6e3b7|transport/v2rayxhttp/read_deadline_late_test.go|M +0/−4|TestReadDeadlineExpiredBeforeResponse|同 b4e52a2df ≈3bf45e6b9|回归入口|
|2117 b20532b31|transport/v2rayxhttp/audit_test.go|M +1/−4|TestPathIsLiteral|同 b662775e3 ≈b662775e3|回归入口|
|2117 b20532b31|transport/v2rayxhttp/deadline_test.go|M +3/−3|dialStreamOneAsync,TestStreamOneWriteDeadlineUnblocksWrite,TestStreamOneCancelAfterStreamUpKeepsConnAlive|同 414689842 ≈b662775e3|回归入口|
|2117 b20532b31|transport/v2rayxhttp/headers_case_lx_test.go|M +1/−4|headerCaseRequest|同 b662775e3 ≈b662775e3|回归入口|
|2117 b20532b31|transport/v2rayxhttp/url_query_test.go|M +3/−12|TestPathQueryPreserved,TestPathQueryKeptByQueryPadding|同 b662775e3 ≈b662775e3|回归入口|
|2117 b20532b31|transport/v2rayxhttp/url_test.go|M +3/−12|TestRequestURLPaths,TestTrailingSlashPreservedOffPath,TestStreamOnePathPrefixMatchesServer|同 b662775e3 ≈b662775e3|回归入口|
|2117 b20532b31|transport/v2rayxhttp/xhttp_test.go|M +1/−4|clientWith|改 7a4f7df11 ≈b662775e3|回归入口|
|2117 b20532b31|transport/v2rayxhttp/xmux_test.go|M +6/−0|poolOf,get|同 414689842 ≈b662775e3|回归入口|
|2118 7a4f7df11|transport/v2rayxhttp/xhttp_test.go|M +5/−1|TestValidationAccepts,TestUplinkGetFallsBackToPostOutsidePacketUp|同 b662775e3 ≈3d6599f84|回归入口|
|2121 258a6d620|transport/v2rayxhttp/breaker_test.go|M +9/−3|TestReadAfterLocalCloseIsErrClosed|改 dbf9fa1ff ≈441810cea|回归入口|
|2121 258a6d620|transport/v2rayxhttp/packetup_close_test.go|M +82/−0|TestPacketUpCloseReleasesReadBeforeTail,TestPacketUpReadStream|改 dbf9fa1ff ≈441810cea|回归入口|
|2121 258a6d620|transport/v2rayxhttp/packetup_test.go|M +28/−15|TestPacketUpFailedPostFailsStream,TestPacketUpCloseWithHeldResponses,blockedRead|改 dbf9fa1ff ≈441810cea|回归入口|
|2122 8698061af|transport/wireguard/masque_awg_test.go|M +9/−7|TestMasqueI1DomainOptionalForNonQUIC,TestMasqueSTUNRequestUniqueness,TestMasqueSIPInviteStructure|同 55d2f6d01 ≈55d2f6d01|回归入口|
|2122 8698061af|transport/wireguard/quic_clienthello_utls_awg_test.go|M +3/−3|TestQUICInitialBrowserFingerprint|同 55d2f6d01 ≈55d2f6d01|回归入口|
|2122 8698061af|transport/wireguard/quic_initial_awg_test.go|M +5/−6|readU16|同 55d2f6d01 ≈55d2f6d01|回归入口|
|2123 d75d014dc|transport/wireguard/device_awg3_test.go|M +7/−0|TestAwgKeepaliveSpec|改 b7cc4b827 ≈2a0926a94|回归入口|
|2123 d75d014dc|transport/wireguard/device_awg_test.go|M +113/−1|TestAwgIpcLinesSizeLimits,TestAwgSizeWarnings,TestAwgLargestTransportPaddingRuns,TestAwgIpcLinesNonSIPNoI2,TestAwgIpcLinesStaticProfilesFillOnlyI1|改 b7cc4b827 ≈2a0926a94|回归入口|
|2123 d75d014dc|transport/wireguard/device_stub_awg3_test.go|M +2/−0|TestAwgKeepaliveSpecStub|改 b7cc4b827 ≈2a0926a94|回归入口|
|2126 b7f2fa1b6|experimental/cachefile/lost_database_lx_test.go|A +72/−0|TestLostDatabaseDropsPendingWrites,TestFailedFlushKeepsPendingWrites|同 |回归入口|
|2129 f085786d2|transport/v2rayxhttp/sniff_guard_learn_lx_test.go|A +132/−0|TestSniffGuardLearnsFromPooledHandshake|同 7c7fe3448 ≈7c7fe3448|回归入口|
|2130 27b497110|lxd/resources_test.go|M +78/−0|TestResourceReferencedInConfiguredDir,TestResourceReferencedIgnoresCaseWhereFilesDo|同 01c9a4f44 ≈01c9a4f44|回归入口|
|2131 158710647|cmd/sing-box/cmd_lxd_lx_test.go|M +26/−0|TestClientConnectionPrefersLoopback|同 a220592a3 ≈a220592a3|回归入口|
|2132 31f34f24b|lxd/svcrun_windows_test.go|M +22/−10|equalStates,TestServiceHandlerExecute|同 e0cb7efc0 ≈e0cb7efc0|回归入口|
|2133 bb98e26ee|lxd/service_darwin_test.go|M +63/−0|TestServiceRootLeavesUserAgent,TestUserScopeUnderSudo|改 399e6265e ≈6511e6efa|回归入口|
|2134 a08e8c12f|lxd/tlsca_test.go|M +46/−15|TestServerIdentityKeyWithoutCertFails,TestServerIdentityHalfPairRecreated,TestServerIdentityHalfPairKeptForClients|改 133d2fec8 ≈a60ea031d|回归入口|
|2135 ae07e67ee|lxd/clients_test.go|M +42/−0|TestRevocationCutsOnlyItsStreams|同 d5b540d34 ≈d5b540d34|回归入口|
|2136 692f6f3fe|lxd/daemon_streams_test.go|A +149/−0|TestClientRemoveCutsOpenStreams,TestStopDoesNotWaitForOpenStreams,TestShutdownBoundedByGrace|同 215695e9c ≈215695e9c|回归入口|
|2137 3b33f6a3f|lxd/service_linux_test.go|M +1/−0|TestProcdRecipeContents|改 bacf32521 ≈50dc45675|回归入口|
|2137 3b33f6a3f|lxd/service_recipe_test.go|A +51/−0|TestDaemonHomeRecipe|同 50dc45675 ≈50dc45675|回归入口|
|2138 0260fb79f|lxd/admin_test.go|M +34/−0|TestAdminEnrollNameNorm|同 c0c49bf35 ≈c0c49bf35|回归入口|
|2141 4fc35993b|lxd/hostinfo_test.go|M +8/−1|TestHostCacheThrottles|同 76c5fc82a ≈76c5fc82a|回归入口|
|2144 ad6f3b67f|lxd/clientinfo_test.go|M +3/−0|TestClientInfoEmptySnapshotIsAMapNotNull|同 75218977a ≈75218977a|回归入口|
|2145 133d2fec8|lxd/tlsca_test.go|M +25/−0|TestServerIdentityHalfPairRecreated,TestServerIdentityHalfPairKeptForClients|同 a60ea031d ≈a05c1dbeb|回归入口|
|2147 399e6265e|lxd/service_darwin_test.go|M +5/−0|TestBuildPlist|同 6511e6efa ≈820886c7f|回归入口|
|2148 bacf32521|lxd/close_deadline_test.go|M +10/−0|TestServiceStopCoversTheDeadline|同 017b10ac6 ≈017b10ac6|回归入口|
|2148 bacf32521|lxd/service_linux_test.go|M +1/−0|TestProcdRecipeContents|同 50dc45675 ≈017b10ac6|回归入口|
|2149 31effd5ee|lxd/update_lowspace_test.go|M +106/−6|TestLowSpaceStageIsNew,TestLowSpaceStageUntrustedRoot|同 8819cf58d ≈8819cf58d|回归入口|
|2149 31effd5ee|lxd/update_test.go|M +78/−0|TestUpdateDurableOrder,TestUpdateDiskFailureChangesNothing,TestCreateBinaryNotExecutable|改 7a5944396 ≈8819cf58d|回归入口|
|2150 7a5944396|lxd/update_test.go|M +56/−0|TestUpdateStateDir,TestUpdateWithoutStateRefuses|改 31512df3f ≈b2e8b55b4|回归入口|
|2151 31512df3f|lxd/update_test.go|M +57/−1|TestUpdateStaysInLine|改 7ee2c850f ≈cddf0b5a0|回归入口|
|2152 0713de918|lxd/hooks_test.go|M +37/−0|TestHooksStubsNameTheirReasons|改 4ec7bb8eb ≈9ff87acb7|回归入口|
|2153 4ec7bb8eb|lxd/commands_test.go|M +226/−3|TestTrustCommandOutcomeDir,TestCommandCleanupKeepsStrangers,TestCommandFiles,TestCommandRecordedBeforeStart,TestCommandPidReused…|改 8dd1620c9 ≈df91395b7|回归入口|
|2153 4ec7bb8eb|lxd/hooks_test.go|M +36/−0|TestTrustHookLogDir|同 9ff87acb7 ≈df91395b7|回归入口|
|2154 0ae2b66ea|lxd/dirs_unix_test.go|M +41/−0|TestTailscaleForeignStateDir|同 a87f468c9 ≈a87f468c9|回归入口|
|2154 0ae2b66ea|protocol/tailscale/start_failure_lx_test.go|M +30/−0|TestStateDirectoryCheckFailsEndpointOnly_LX|改 ea56f6e19 ≈a87f468c9|回归入口|
|2155 dd9bb553f|lxd/corelog_test.go|M +13/−0|coreLogOutput|同 2e1e8a369 ≈2e1e8a369|回归入口|
|2157 7ee2c850f|lxd/update_test.go|M +12/−9|TestUpdateStaysInLine,TestUpdateLines|改 1d146fb2d ≈2f026613b|回归入口|
|2158 1d146fb2d|lxd/update_test.go|M +42/−1|TestUpdateServiceWithoutDaemonConfig|同 8819cf58d ≈77f5cb80e|回归入口|
|2163 99894e209|protocol/group/urltest_rr_coverage_lx_test.go|M +1/−1|TestRRCov_fillOnAlive|同 048738da1 ≈048738da1|回归入口|
|2163 99894e209|protocol/group/urltest_rr_run_lx_test.go|M +1/−1|TestRRRun_noAnswerRestoresOnlyOwnErasure|同 048738da1 ≈048738da1|回归入口|
|2163 99894e209|protocol/group/urltest_runs_gate_lx_test.go|A +360/−0|TestRuns_G1_balancerScheduledKeepsNestedHold,TestRuns_G1_balancerScheduledKeepsNestedQuarantine,TestRuns_G1_balancerNoAnswerKeepsNestedRecord,TestOrdered_F4_forcedConfirmsNestedWithProbe,TestCloseCancelsRunOnForeignContext…|改 4e1e6e3e7 ≈048738da1|回归入口|
|2169 4e1e6e3e7|protocol/group/urltest_runs_gate_lx_test.go|M +32/−6|TestRuns_R5_closeStartsNoRunForTheWaiting,TestRuns_R5_closeStartsNoRun,TestRuns_N1_signalsOutOfOrder|改 2c68ec722 ≈d8b3f2c2c|回归入口|
|2170 9419bace3|service/oomkiller/runtime_limit_lx_test.go|M +27/−0|TestRuntimeLimitResetDueForeignCondition|同 5d9a9b595 ≈5d9a9b595|回归入口|
|2171 75e931e05|daemon/probe_context_live_lx_test.go|M +40/−2|Context,Send,TestLxURLTestOutboundCertificate|同 e6a55c597 ≈e6a55c597|回归入口|
|2171 75e931e05|daemon/probe_context_lx_test.go|M +41/−0|TestLxProbeClock|同 e6a55c597 ≈e6a55c597|回归入口|
|2172 c59985e6a|daemon/stream_stall_lx_test.go|A +87/−0|TestStalledClientFreesTheSlot_LX,TestGuardedStreamPanic_LX|改 112da52a9 ≈1d689f959|回归入口|
|2173 eb2b99ce0|daemon/started_service_nq_lx_test.go|M +3/−0|TestStartNetworkQualityTest_ThroughRouter_LX|同 6de675a78 ≈6de675a78|回归入口|
|2173 eb2b99ce0|daemon/started_service_rule_hits_lx_test.go|M +32/−0|TestRuleHits_P8_ConnectionTestTrafficNotCounted_LX|改 6de675a78 ≈6de675a78|回归入口|
|2174 90ced2d38|common/lxtrace/findings_lx_test.go|M +8/−8|TestFindingResolveCycle,TestFindingQUICRejected|同 6b9189606 ≈6b9189606|回归入口|
|2174 90ced2d38|daemon/conntest_route_rule_lx_test.go|A +67/−0|TestStartConnectionTest_RouteRule_LX|同 6b9189606 ≈6b9189606|回归入口|
|2174 90ced2d38|daemon/started_service_conntest_lx_test.go|M +3/−0|TestStartConnectionTest_ViaRouter_Reject_LX|改 ea56f6e19 ≈6b9189606|回归入口|
|2174 90ced2d38|daemon/started_service_stun_lx_test.go|M +3/−0|TestStartSTUNTest_RejectRule_LX|同 6b9189606 ≈6b9189606|回归入口|
|2174 90ced2d38|lx-test/conntest/conntest_e2e_lx_test.go|M +2/−1|TestConnectionTestAcceptance|同 6b9189606 ≈6b9189606|回归入口|
|2177 51c2a0653|cmd/sing-box/cmd_api_peers_lx_test.go|A +36/−0|TestAPIPeersEndpointTags,TestAPITailscalePeersEndpointFlag|同 f7f5f3666 ≈f7f5f3666|回归入口|
|2179 773d96778|experimental/libbox/command_connections_race_lx_test.go|A +46/−0|TestConnectionsConcurrentAccess|同 |回归入口|
|2180 5fed2d4fb|daemon/started_at_lx_test.go|A +34/−0|TestStartedAtAfterFailedReload|同 ceed668a1 ≈ceed668a1|回归入口|
|2181 8ea32ec20|daemon/status_traffic_lx_test.go|A +87/−0|TestSubscribeStatusAcrossRestart_LX|同 e0dee8a67 ≈e0dee8a67|回归入口|
|2183 112da52a9|daemon/stream_stall_lx_test.go|M +13/−1|Send,TestStalledClientFreesTheSlot_LX|同 1d689f959 ≈1427c942b|回归入口|
|2185 e0f0b6615|protocol/wireguard/endpoint_idle_lx_test.go|M +50/−0|TestSuspendIfIdle_dialInFlight,TestSuspendIfIdle_racesDials|改 b7cc4b827 ≈5d9f4bdf1|回归入口|
|2185 e0f0b6615|protocol/wireguard/endpoint_toggle_lx_test.go|M +13/−0|TestSetEnabled_enableStartsIdleClock|改 b7cc4b827 ≈5d9f4bdf1|回归入口|
|2186 1205d67e3|transport/wireguard/endpoint_suspend_lx_test.go|M +33/−0|TestSuspendResumeUnderStateAccess|离 e40a85713|回归入口|
|2186 1205d67e3|transport/wireguard/endpoint_teardown_lx_test.go|M +40/−0|TestTeardownClosesEgressPool|离 b7cc4b827 ≈3ed10dfd8|回归入口|
|2187 744fa75f6|lx-test/startclose/tools_endpoint_start_lx_test.go|M +47/−0|TestToolsEndpointStartThroughOutbound_LX|改 94c9cdf34 ≈f9e4d2012|回归入口|
|2190 5c1778b0a|transport/wireguard/endpoint_quiesce_lx_test.go|M +3/−4|TestQuiesceForShutdownClosesSocket|离 b7cc4b827|回归入口|
|2195 f2ddd15f3|transport/trusttunnel/service_test.go|M +177/−1|NewConnection,NewPacketConnection,runEndToEnd,testStaleSession,testStaleSessionSlowDestination…|改 639b54ffb ≈a4b543904|回归入口|
|2196 7b8f01966|transport/trusttunnel/auth_test.go|M +53/−1|TestAuthenticationFailureLog|改 b0fdbe95d ≈82a3500e8|回归入口|
|2197 74d3b04d3|protocol/trusttunnel/conntest_lx_test.go|M +41/−0|TestOutboundHandshakeSeenByConnTest|同 6fab042ce ≈6fab042ce|回归入口|
|2197 74d3b04d3|transport/trusttunnel/imports_test.go|A +37/−0|TestNoSingBoxImports|同 6fab042ce ≈6fab042ce|回归入口|
|2199 a61c8ed4f|protocol/vless/encryption/handshake_lx_test.go|A +298/−0|TestHandshake_LX|同 3e55bc89d ≈3e55bc89d|回归入口|
|2199 a61c8ed4f|protocol/vless/lx_encryption_test.go|M +9/−1|TestParseClientEncryptionAccepts|同 3e55bc89d ≈3e55bc89d|回归入口|
|2203 639b54ffb|transport/trusttunnel/service_quic_test.go|M +22/−0|TestAuthenticationRefusalClosesSession|同 693e8c7b7 ≈693e8c7b7|回归入口|
|2203 639b54ffb|transport/trusttunnel/service_test.go|M +161/−60|TestHealthCheckLateAnswer|改 a22aff1f7 ≈693e8c7b7|回归入口|
|2204 a22aff1f7|transport/trusttunnel/service_test.go|M +13/−2|echoRoundTrip,testResetWhileOpening|改 c609fab7c ≈b1debdc5b|回归入口|
|2206 c609fab7c|transport/trusttunnel/service_test.go|M +2/−0|TestHealthCheckLateAnswer|改 23f340f90 ≈b0aea95f1|回归入口|
|2207 b0fdbe95d|transport/trusttunnel/auth_test.go|M +6/−11|TestUserTable,WarnContext,ErrorContext,TestAuthenticationFailureLog|同 82a3500e8 ≈9e5aa186e|回归入口|
|2208 23f340f90|transport/trusttunnel/service_test.go|M +59/−0|NewConnection,runEndToEnd,testStreamReset,testCloseWhileWriting|同 a4b543904 ≈8ae6f5e00|回归入口|
|2220 2d369bfa7|common/lxmtu/lxmtu_test.go|M +0/−119|TestAlignMap|改 ee183d97d|回归入口|
|2224 e40a85713|transport/wireguard/endpoint_suspend_lx_test.go|M +1/−1|down|离 b7cc4b827 ≈f0c704bb8|回归入口|
|2227 37e7612ca|transport/wireguard/endpoint_awg_mtu_lx_test.go|A +65/−0|TestNewEndpointAWGMTU|改 b7cc4b827 ≈91c4a706a|回归入口|
|2228 8dd1620c9|lxd/commands_test.go|M +54/−0|TestCommandExitCodeOrder|同 df91395b7 ≈59006682a|回归入口|
|2229 65ad6e660|protocol/group/urltest_rr_heal_lx_test.go|M +20/−0|enter,DialContext|同 2a22d7201 ≈2a22d7201|回归入口|
|2229 65ad6e660|protocol/group/urltest_rr_round9_lx_test.go|M +24/−40|TestRR9_L3_poolIsTheGroupOneDead,TestRR9_L3_fiveGroupsCoreBound|同 2a22d7201 ≈2a22d7201|回归入口|
|2230 dbf9fa1ff|transport/v2rayxhttp/breaker_test.go|M +3/−9|TestReadAfterLocalCloseIsErrClosed|同 414689842 ≈7e7b9f9d6|回归入口|
|2230 dbf9fa1ff|transport/v2rayxhttp/packetup_close_test.go|M +143/−59|TestPacketUpCloseReleasesReadBeforeTail,TestPacketUpCloseDownloadOutlivesTail,TestPacketUpCloseGrace,TestPacketUpCloseDeadTransport,TestPacketUpReadStream…|改 de7d7db07 ≈7e7b9f9d6|回归入口|
|2230 dbf9fa1ff|transport/v2rayxhttp/packetup_test.go|M +5/−5|TestPacketUpFailedPostFailsStream,TestPacketUpCloseWithHeldResponses|同 4eee8c8a6 ≈7e7b9f9d6|回归入口|
|2231 de7d7db07|transport/v2rayxhttp/packetup_close_test.go|M +20/−0|TestPacketUpDownloadBoundAfterFailure|改 2bfcbce45 ≈6fab8be33|回归入口|
|2232 2bfcbce45|transport/v2rayxhttp/packetup_close_test.go|M +1/−0|TestPacketUpCloseDownloadOutlivesTail|同 4eee8c8a6 ≈dbf49fedd|回归入口|
|2235 eb8bbce6f|box_lx_masque_path_probe_test.go|D +0/−129|TestApplyLXOptionsMASQUEPathProbeTargets,TestApplyLXOptionsMASQUEPathProbeWithProfile,TestApplyLXOptionsMASQUEPathProbeErrors|离 |回归入口|
|2235 eb8bbce6f|option/lx_test.go|M +11/−17|TestLXMASQUEPathProbeCanonical,TestMASQUEPathProbeKeysRemoved|改 8ae61fc6b|回归入口|
|2235 eb8bbce6f|option/masque_client_lx_test.go|M +1/−1|TestMASQUEClientProfileSchema|改 777cc8436|回归入口|
|2235 eb8bbce6f|protocol/masque/client_mtu_lx_test.go|M +3/−4|startMTUServer,startTunnelServer|同 |回归入口|
|2235 eb8bbce6f|protocol/masque/client_path_probe_lx_test.go|D +0/−334|TestClientPathProbeFine,TestClientPathProbeTight,TestClientPathProbeWARPSegments,TestClientPathProbeInitialPacket,TestClientPathProbeOff…|离 |回归入口|
|2235 eb8bbce6f|protocol/masque/client_profile_lx_test.go|M +2/−4|TestClientProfileKeepAlive,TestClientProfileMTU|同 |回归入口|
|2235 eb8bbce6f|protocol/masque/path_probe_lx_test.go|D +0/−622|TestPathProbeScenario1Fine,TestPathProbeScenarios278Tight,TestPathProbeScenario3SecondTargetJudges,TestPathProbeScenario4ListOrder,TestPathProbeJudgeDoesNotWait…|离 |回归入口|
|2235 eb8bbce6f|protocol/masque/path_probe_size_lx_test.go|D +0/−52|TestPathProbeSizes|离 |回归入口|
|2236 272dff826|common/lxmss/lxmss_test.go|A +155/−0|TestValues,TestLowerIPv6,TestLowerIPv6Checksum,TestLowerIPv6Unchanged|同 474519739 ≈474519739|回归入口|
|2236 272dff826|protocol/masque/path_width_lx_test.go|A +594/−0|TestPathWidthSockets,TestPathWidthHidesTheSocket,TestPathWidthEndpoint,TestPathWidthMeasuredByServer,TestPathWidthNotApplied…|改 c67de2509|回归入口|
|2236 272dff826|transport/masque/client_lx_test.go|M +39/−14|TestClientWARPSessionOverHTTP1,testIPv6SYN|改 1c5aaa76e|回归入口|
|2240 c67de2509|protocol/masque/path_width_lx_test.go|M +6/−2|TestPathWidthSockets|改 d0916cc92|回归入口|
|2243 d0916cc92|protocol/masque/path_width_lx_test.go|M +4/−1|TestPathWidthSockets|改 ea56f6e19|回归入口|
|2245 8ae61fc6b|option/lx_test.go|M +38/−2|TestLXMASQUEReceiveQueue|同 |回归入口|
|2246 bbbe40b79|protocol/masque/client_receive_queue_lx_test.go|A +25/−0|TestReceiveQueueKeyReachesClient|同 |回归入口|
|2247 4bdf60735|transport/masque/client_datagram_queue_lx_test.go|A +408/−0|TestDatagramQueueBurst,TestDatagramQueueOverflow,TestDatagramQueueShutdown,TestDatagramQueueStuckDevice,TestDatagramQueueSize…|同 |回归入口|
|2254 7d46d1726|protocol/group/urltest_recheck_lx_test.go|A +447/−0|TestRecheck_K2_fastestMovesToMemberThatCameUp,TestRecheck_K4_threeRechecksThenTheNextRun,TestRecheck_K4_ordinaryDeathEndsTheSeries,TestRecheck_K1_onlyRefusalOfTunnelNotUp,TestRecheck_K1_memberBehindTunnelNode…|改 43fe56a8f|回归入口|
|2255 43fe56a8f|protocol/group/urltest_recheck_lx_test.go|M +29/−0|TestBatch_A4_keepsRecordNewerThanItsFailure|改 098dc73d1|回归入口|
|2256 098dc73d1|protocol/group/urltest_recheck_lx_test.go|M +13/−1|TestRecheck_K6_networkChangeEndsTheSeries|改 2c68ec722|回归入口|
|2257 f6fa67011|cmd/sing-box/cmd_api_masque_lx_test.go|A +26/−0|TestAPIMasque|同 |回归入口|
|2257 f6fa67011|daemon/started_service_masque_lx_test.go|A +59/−0|TestGetMasqueStatus_LX|改 ac7f29276|回归入口|
|2257 f6fa67011|experimental/libbox/command_client_masque_lx_test.go|A +48/−0|TestCommandClientGetMasqueStatus_LX|改 ac7f29276|回归入口|
|2257 f6fa67011|transport/masque/client_status_lx_test.go|A +169/−0|TestStatusConnectingThenUp,TestStatusHTTP3Fallback,TestStatusFailedAttempt,TestStatusBrokenTunnel|同 |回归入口|
|2259 1c5aaa76e|protocol/masque/ready_wait_lx_test.go|A +205/−0|TestReadyWaitStart,TestReadyWaitFailedAttempt,TestReadyWaitNetworkChange,TestReadyWaitBound,TestReadyWaitPaused…|改 2dbdd1381|回归入口|
|2259 1c5aaa76e|protocol/masque/tools_ready_lx_test.go|M +16/−5|runToolsReadyStage,runToolsReady|同 |回归入口|
|2259 1c5aaa76e|transport/http/client_h3_fallback_timeout_lx_test.go|A +63/−0|TestLXHTTP3FallbackTimeout|同 |回归入口|
|2259 1c5aaa76e|transport/masque/client_lx_test.go|M +6/−0|TestHTTP3FallbackTimeoutLx|同 |回归入口|
|2261 2dbdd1381|protocol/masque/ready_wait_lx_test.go|M +48/−0|TestReadyWaitAfterDrop|同 |回归入口|
|2262 ed61bae68|common/lxready/wait_test.go|A +184/−0|TestWindowLength,TestWindowWaitsForTunnel,TestWindowIsShared,TestWindowReopensAfterReady,TestWindowTerminalError…|改 5c5c1d2a0|回归入口|
|2262 ed61bae68|protocol/ikev2/ready_wait_lx_test.go|A +92/−0|TestReadyWaitStart,TestReadyWaitWindow,TestReadyWaitClose,TestReadyWaitBeforeStart|同 |回归入口|
|2262 ed61bae68|protocol/ikev2/tools_ready_lx_test.go|M +4/−2|toolsReadyDial|同 |回归入口|
|2262 ed61bae68|protocol/openconnect/ready_wait_lx_test.go|A +92/−0|TestReadyWaitStart,TestReadyWaitWindow,TestReadyWaitClose,TestReadyWaitBeforeStart|同 378d4b2ac|回归入口|
|2262 ed61bae68|protocol/openconnect/tools_ready_lx_test.go|M +4/−2|toolsReadyDial|同 378d4b2ac|回归入口|
|2262 ed61bae68|protocol/openvpn/ready_wait_lx_test.go|A +92/−0|TestReadyWaitStart,TestReadyWaitWindow,TestReadyWaitClose,TestReadyWaitBeforeStart|同 378d4b2ac|回归入口|
|2262 ed61bae68|protocol/openvpn/tools_ready_lx_test.go|M +4/−2|toolsReadyDial|同 378d4b2ac|回归入口|
|2262 ed61bae68|protocol/sstp/ready_wait_lx_test.go|A +69/−0|TestReadyWaitStart,TestReadyWaitWindow,TestReadyWaitClose|同 |回归入口|
|2262 ed61bae68|protocol/sstp/tools_ready_lx_test.go|M +4/−2|runToolsReady|同 |回归入口|
|2263 5c5c1d2a0|common/lxready/wait_test.go|M +10/−4|TestWindowIsShared|同 378d4b2ac|回归入口|
|2265 ee183d97d|common/lxmtu/awg_default_test.go|A +48/−0|TestResolverAWGDefaultMTU|改 ea56f6e19 ≈db0d3d351|回归入口|
|2265 ee183d97d|common/lxmtu/lxmtu_test.go|M +2/−2|TestTable,TestResolverFloor|改 7522d773e|回归入口|
|2266 7522d773e|box_lx_masque_profile_test.go|M +3/−3|TestApplyLXOptionsMASQUEProfile,TestApplyLXOptionsMASQUEProfileMTU|改 531918268|回归入口|
|2266 7522d773e|box_lx_mtu_test.go|M +70/−10|TestMTUAlignChromeParrotDoesNotFit|同 b84217b82|回归入口|
|2266 7522d773e|common/lxmtu/lxmtu_test.go|M +1/−0|hy2|改 ea56f6e19 ≈b84217b82|回归入口|
|2266 7522d773e|common/lxmtu/parrot_test.go|A +176/−0|TestResolverChromeParrotFits,TestResolverChromeParrotDoesNotFit,TestResolverChromeParrotUntouched,TestChromeParrotPacketSizeMatchesLibrary|改 5a2174f39 ≈b84217b82|回归入口|
|2268 da8bed2b4|common/lxmtu/obfs_test.go|A +102/−0|TestResolverObfs,TestObfsOverheadMatchesLibrary|改 ea56f6e19 ≈200ff5197|回归入口|
|2268 da8bed2b4|common/lxmtu/obfs_wire_test.go|A +52/−0|TestResolverObfsCeiling|同 200ff5197|回归入口|
|2270 5a2174f39|common/lxmtu/parrot_test.go|M +30/−1|TestResolverChromeParrotReplacesExplicitSize|同 b84217b82 ≈d22cc4f74|回归入口|
|2272 a9aa6ab78|box_lx_detour_test.go|M +3/−2|TestPrePassТ14RewriteThenAlign|改 ea56f6e19 ≈840f8443c|回归入口|
|2273 5d6aefde7|transport/http/client_h3_connect_wait_lx_test.go|A +173/−0|TestLXTunnelSilentAfterHandshakeFallsBack,TestLXTunnelLateAnswerWithoutFallback,TestLXTunnelOutlivesHTTP3Wait|改 1172f8899|回归入口|
|2276 1172f8899|transport/http/client_h3_connect_wait_lx_test.go|M +191/−46|TestLXTunnelSurvivesLateNeighbour,TestLXTunnelCallerCancelKeepsConnection,TestLXTunnelAnswerAtTheEndOfTheWait|改 55e0b329e|回归入口|
|2279 55e0b329e|protocol/masque/tunnel_race_lx_test.go|A +86/−0|TestTunnelRaceLateHTTP3,TestTunnelRaceNetworkChange|同 |回归入口|
|2279 55e0b329e|transport/http/client_h3_connect_wait_lx_test.go|M +7/−2|DialContext,startTunnelServersVia,startTunnelServers|同 |回归入口|
|2279 55e0b329e|transport/http/tunnel_race_lx_test.go|A +367/−0|TestLXTunnelRaceLateHTTP3Wins,TestLXTunnelRaceClosesOpenHTTP2,TestLXTunnelRaceHTTP2Wins,TestLXTunnelRaceBothSilent,TestLXTunnelRaceOutlivesHTTP2Failure…|改 c30a0866d|回归入口|
|2279 55e0b329e|transport/masque/tunnel_race_lx_test.go|A +70/−0|TestTunnelRaceGuardRetriesFastError,TestTunnelRaceGuardIgnoresLoser|改 c30a0866d|回归入口|
|2281 c30a0866d|transport/http/tunnel_race_lx_test.go|M +42/−0|TestLXTunnelRaceCancelledFailureForgotten,TestLXTunnelRaceExpired|改 531918268|回归入口|
|2281 c30a0866d|transport/masque/client_restart_lx_test.go|A +107/−0|TestNetworkChangeForgetsOpeningHTTP3|同 |回归入口|
|2281 c30a0866d|transport/masque/tunnel_race_lx_test.go|M +18/−0|TestTunnelRaceGuardIgnoresNetworkChange|改 531918268|回归入口|
|2284 777cc8436|option/masque_client_lx_test.go|M +20/−0|TestMASQUEClientHandshakeDetour|改 531918268|回归入口|
|2286 fee36a19a|box_lx_handshake_detour_test.go|A +98/−0|TestApplyLXOptionsHandshakeDetourRejects,TestApplyLXOptionsHandshakeDetourLeftOut|改 ea56f6e19|回归入口|
|2289 c0c22373b|protocol/masque/handshake_detour_lx_test.go|A +900/−0|TestHandshakeDetour,TestHandshakeDetourLargeDatagram,TestHandshakeDetourHelperRefuses,TestHandshakeDetourHelperSilent,TestHandshakeDetourForeignServer…|改 cc21e4922|回归入口|
|2290 ac7f29276|daemon/started_service_masque_lx_test.go|M +2/−0|TestGetMasqueStatus_LX|同 |回归入口|
|2290 ac7f29276|experimental/libbox/command_client_masque_lx_test.go|M +2/−2|TestCommandClientGetMasqueStatus_LX|同 |回归入口|
|2291 94c9cdf34|lx-test/startclose/tools_endpoint_start_lx_test.go|M +46/−0|TestToolsEndpointStartHandshakeDetour_LX|改 99fec58d5|回归入口|
|2293 99fec58d5|lx-test/startclose/tools_endpoint_start_lx_test.go|M +60/−9|TestToolsEndpointStartHandshakeDetour_LX,TestHandshakeDetourHelperKeptAwake_LX,TestToolsEndpointStartHandshakeDetour_LX|改 ea56f6e19|回归入口|
|2295 f3f56e9ae|transport/masque/client_around_open_lx_test.go|A +48/−0|TestAroundOpenQuickSleepAndWake|改 ca12169e0|回归入口|
|2297 cc21e4922|protocol/masque/handshake_detour_lx_test.go|M +67/−11|serveTunnel,lastConn,endTunnel,connCount,startSocksHelper…|改 8e134277e|回归入口|
|2297 cc21e4922|protocol/masque/handshake_detour_moves_lx_test.go|A +196/−0|TestHandshakeDetourSleepWhileMoving,TestHandshakeDetourClose,TestHandshakeDetourHelperDiesWhileMoving,TestHandshakeDetourHelperStuck,TestHandshakeDetourRotation…|改 8e134277e|回归入口|
|2298 8e134277e|protocol/masque/handshake_detour_lx_test.go|M +1/−1|TestMovableConnDeadline|改 a387c9c6e|回归入口|
|2298 8e134277e|protocol/masque/handshake_detour_moves_lx_test.go|M +14/−0|TestMovableConnDropsProbes|改 a387c9c6e|回归入口|
|2301 a387c9c6e|protocol/masque/handshake_detour_lx_test.go|M +28/−13|TestHandshakeDetour,TestHandshakeDetourLargeDatagram,TestHandshakeDetourServerSilent|改 dc1322ed0|回归入口|
|2301 a387c9c6e|protocol/masque/handshake_detour_moves_lx_test.go|M +42/−2|TestHandshakeDetourLateMove,TestHandshakeDetourWidthInForce|改 dc1322ed0|回归入口|
|2302 dc1322ed0|protocol/masque/handshake_detour_lx_test.go|M +1/−1|TestHandshakeDetourDirectLineBlocked|改 7b426ffe8|回归入口|
|2302 dc1322ed0|protocol/masque/handshake_detour_moves_lx_test.go|M +1/−1|TestHandshakeDetourHelperStuck|改 af3556bf0|回归入口|
|2306 af3556bf0|protocol/masque/handshake_detour_moves_lx_test.go|M +21/−0|TestHandshakeDetourBreakWhileMoving|改 7b426ffe8|回归入口|
|2307 ca12169e0|transport/masque/client_around_open_lx_test.go|M +40/−0|TestAroundOpenReopen|改 deca46491|回归入口|
|2308 7b426ffe8|protocol/masque/handshake_detour_lx_test.go|M +47/−15|serveTunnel,Outbound,Write,Read,all…|改 531918268|回归入口|
|2308 7b426ffe8|protocol/masque/handshake_detour_moves_lx_test.go|M +3/−4|TestHandshakeDetourLateMove|同 |回归入口|
|2308 7b426ffe8|protocol/masque/handshake_detour_narrow_lx_test.go|A +245/−0|TestHandshakeDetourLineCheck,TestHandshakeDetourNarrowLine,TestHandshakeDetourNarrowLineHelperDown,TestHandshakeDetourLineCheckCut,TestLineCheckDeadline…|改 d5f1c3327|回归入口|
|2312 2c68ec722|protocol/group/fake_clock_lx_test.go|A +88/−0|onFakeClock,add,take,fakeProbeConn|同 70c151d91 ≈70c151d91|回归入口|
|2312 2c68ec722|protocol/group/urltest_hold_lx_test.go|M +28/−16|TestHold_coldStart,TestHold_coldStart,TestHold_holdProbesOnlyCurrent,TestHold_holdProbesOnlyCurrent,TestHold_moveOnProbeFailure…|改 ea56f6e19 ≈70c151d91|回归入口|
|2312 2c68ec722|protocol/group/urltest_last_check_time_lx_test.go|M +8/−0|testLastCheckTime_scheduledRunSetsItSkippedTickDoesNot,TestLastCheckTime_scheduledRunSetsItSkippedTickDoesNot,testLastCheckTime_holdCountsTheCheckOfTheHeldNode|同 70c151d91 ≈70c151d91|回归入口|
|2312 2c68ec722|protocol/group/urltest_ordered_lx_test.go|M +82/−2|TestHold_H4_slowNodeIsKept,TestHold_H4_slowNodeIsKept,TestOrdered_F6_slowCurrentStays,TestOrdered_F6_slowCurrentStays|改 ea56f6e19 ≈70c151d91|回归入口|
|2312 2c68ec722|protocol/group/urltest_penalty_lx_test.go|M +1/−1|AttachConnection|同 70c151d91 ≈70c151d91|回归入口|
|2312 2c68ec722|protocol/group/urltest_recheck_lx_test.go|M +62/−5|baseOf,newRecheckGroup,selectedTag,testRecheck_K2_fastestMovesToMemberThatCameUp,TestRecheck_K2_fastestMovesToMemberThatCameUp…|同 70c151d91|回归入口|
|2312 2c68ec722|protocol/group/urltest_runs_gate_lx_test.go|M +30/−1|TestRuns_N1_oneSignalConverges,TestRuns_N1_oneSignalConverges|同 048738da1 ≈70c151d91|回归入口|
|2312 2c68ec722|protocol/group/urltest_runs_lx_test.go|M +31/−5|TestRuns_R3_forcedResultReused,TestRuns_R3_forcedResultReused,TestRuns_R1_forcedJoinsForced,TestRuns_R1_forcedJoinsForced,TestRuns_R5_waitEndsWithRequest…|同 70c151d91 ≈70c151d91|回归入口|
|2312 2c68ec722|protocol/group/urltest_switch_log_lx_test.go|M +6/−2|TestSwitchLog_endOfRun,TestSwitchLog_endOfRun,TestSwitchLog_afterComplaint,TestSwitchLog_afterComplaint|同 70c151d91 ≈70c151d91|回归入口|
|2312 2c68ec722|protocol/group/urltest_tick_lx_test.go|M +20/−4|TestTick_manualRunStaysFresh,TestTick_manualRunStaysFresh,TestTick_windowCappedAtInterval,TestTick_windowCappedAtInterval,TestTick_quietPauseAfterLongRun…|同 70c151d91 ≈70c151d91|回归入口|
|2312 2c68ec722|protocol/group/urltest_urgent_lx_test.go|M +75/−22|TestUrgent_S9_coldStart,TestUrgent_S9_coldStart,TestUrgent_S9_fastestOfAnswered,TestUrgent_S9_fastestOfAnswered,TestUrgent_H5_holdForcedRun…|同 70c151d91 ≈70c151d91|回归入口|
|2314 531918268|box_lx_masque_profile_test.go|M +1/−1|TestApplyLXOptionsMASQUEProfile|改 ea56f6e19|回归入口|
|2314 531918268|common/lxdatagram/passed_test.go|A +35/−0|TestDialedHandshakePassed,TestDialedNothing|同 |回归入口|
|2314 531918268|option/masque_client_lx_test.go|M +4/−3|TestMASQUEClientProfileEqualsUpstreamKeys,TestMASQUEClientProfileEqualsSPECSamples,TestMASQUEClientProfileKeepsCallerOptions,TestMASQUEClientHandshakeDetour|改 ea56f6e19|回归入口|
|2314 531918268|protocol/masque/handshake_detour_lx_test.go|M +18/−2|startDetourServer,serveCarrier,newDetourStand|改 6af683c90|回归入口|
|2314 531918268|protocol/masque/warp_refusal_lx_test.go|A +173/−0|TestWARPRefusedRegistration,TestWARPAnswerOverHTTP3,TestWARPAnswerWithHandshakeDetour|同 80afa1748|回归入口|
|2314 531918268|transport/http/tunnel_race_lx_test.go|M +8/−0|TestLXTunnelRaceCallerCancel,testCancelledFailureForgotten|同 |回归入口|
|2314 531918268|transport/http/warp_refusal_lx_test.go|A +374/−0|TestLXWARPRefusedOverHTTP3,TestLXWARPRefusedOverHTTP2,TestLXWARPRefusedOverHTTP2NextToHTTP3,TestLXWARPRefusedOverHTTP3NextToHTTP2,TestLXWARPAnswerLeadsToHTTP2…|改 00bd4edff|回归入口|
|2314 531918268|transport/masque/tunnel_race_lx_test.go|M +17/−0|TestTunnelRaceGuardIgnoresRefusal|同 |回归入口|
|2317 00bd4edff|transport/http/warp_refusal_lx_test.go|M +199/−11|TestLXWARPOnlyServerAnswers,TestLXWARPRefusalOfDetour|同 |回归入口|
|2318 6af683c90|protocol/masque/handshake_detour_lx_test.go|M +50/−4|serve,readServerName,sniffed,newDetourStand|改 ea56f6e19|回归入口|
|2318 6af683c90|protocol/masque/handshake_detour_sniff_lx_test.go|A +174/−0|TestHandshakeDetourSniffingJumpServer,TestHandshakeDetourSniffGuardOff,TestHandshakeDetourSniffGuardTries,TestHandshakeDetourSniffGuardRefusal,TestHandshakeDetourSniffGuardCut|改 8d559ce10|回归入口|
|2319 8d559ce10|common/lxsniffguard/series_test.go|A +97/−0|TestDialSeries,TestDialSeriesPendingPair,TestDialSeriesWithoutMark|改 56c530727|回归入口|
|2319 8d559ce10|protocol/masque/handshake_detour_sniff_lx_test.go|M +71/−9|TestHandshakeDetourSniffGuardTries,TestHandshakeDetourSniffGuardSeries,TestHandshakeDetourSwallowedClientHello,TestHandshakeDetourSniffGuardTries|改 56c530727|回归入口|
|2323 13fe6bf2e|test/go.mod|M +1/−1|indirect → indirect|改 cddbb596e|回归入口|
|2323 13fe6bf2e|test/go.sum|M +2/−2||改 cddbb596e|回归入口|
|2335 cddbb596e|test/go.mod|M +1/−1|indirect → indirect|改 de01b8af0|回归入口|
|2335 cddbb596e|test/go.sum|M +2/−2||改 de01b8af0|回归入口|
|2338 de01b8af0|test/go.mod|M +1/−1|indirect → indirect|改 ba7ac658b|回归入口|
|2338 de01b8af0|test/go.sum|M +2/−2||改 ba7ac658b|回归入口|
|2339 ba7ac658b|test/go.mod|M +5/−5|v0.7.2-0.202 → v0.2.9-0.202 → v0.2.2-0.202 → v0.7.2-0.202 → v0.2.9-0.202 → v0.2.2-0.202 → indirect → indirect → indirect → indirect|改 0797627d7|回归入口|
|2339 ba7ac658b|test/go.sum|M +10/−10||改 0797627d7|回归入口|
|2350 071056b98|common/srs/compat_test.go|M +2/−2|TestPrefixCompat|改 9018ba8aa ≈eedc6826f|回归入口|
|2351 0797627d7|test/go.mod|M +6/−6|v0.61.0-sing → v0.9.7-0.202 → v0.66.0-sing → v0.9.7-0.202 → v0.9.7-0.202 → v0.9.7-0.202 → indirect → indirect → indirect → indirect|改 cd7b85f4f|回归入口|
|2351 0797627d7|test/go.sum|M +12/−12||改 cd7b85f4f|回归入口|
|2352 9018ba8aa|common/srs/compat_test.go|M +7/−9|oldReadIPSet,TestIPSetCompat|同  ≈35a4b1842|回归入口|
|2352 9018ba8aa|common/srs/mmap_test.go|A +80/−0|TestMmapMatchesSource|改 83780b4a1 ≈35a4b1842|回归入口|
|2352 9018ba8aa|route/rule/rule_set_update_validation_test.go|M +7/−2|〔略〕|同  ≈35a4b1842|回归入口|
|2354 cd7b85f4f|test/go.mod|M +1/−1|indirect → indirect|改 8d035c948 ≈34717e4d8|回归入口|
|2354 cd7b85f4f|test/go.sum|M +2/−2||改 8d035c948 ≈34717e4d8|回归入口|
|2355 8d035c948|test/go.mod|M +1/−1|indirect → indirect|改 ea1d4fbac ≈d667b3cac|回归入口|
|2355 8d035c948|test/go.sum|M +2/−2||改 ea1d4fbac ≈d667b3cac|回归入口|
|2357 c896a3dfa|common/process/socket_diag_linux_test.go|M +2/−2|TestLinuxSearcherFindProcessInfo|改 b636f4b79 ≈3578b7cb6|回归入口|
|2360 ea1d4fbac|test/endpoint_udp_nat_test.go|M +11/−6|TestOpenConnectEndpointUDPNATDataPlane,testEndpointUDPNATDataPlane,writeEndpointUDPPacket,endpointUDPPacketBuffer|改 93ac25d89 ≈10b0c6df0|回归入口|
|2360 ea1d4fbac|test/go.mod|M +44/−38|v0.7.2-0.202 → v0.7.2-0.202 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../sing-t → ../../tailsc|改 0dc59c075|回归入口|
|2360 ea1d4fbac|test/go.sum|M +88/−89||改 0dc59c075|回归入口|
|2360 ea1d4fbac|test/openconnect_test.go|M +7/−0|TestOpenConnectDockerInterop,openConnectInstanceOptions|改 35336d802 ≈10b0c6df0|回归入口|
|2360 ea1d4fbac|test/wireguard_test.go|A +161/−0|TestWireGuardEndpointDataPlane|改 38cab3be5 ≈10b0c6df0|回归入口|
|2361 0dc59c075|test/go.mod|M +34/−38|v1.102.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → ../../tailsc|改 736f6d227 ≈bd358c670|回归入口|
|2361 0dc59c075|test/go.sum|M +75/−76||改 d61d0b24e ≈bd358c670|回归入口|
|2361 0dc59c075|test/tailcat_test.go|A +288/−0|TestTailcat|改 916921c7f ≈bd358c670|回归入口|
|2366 736f6d227|test/clash_test.go|M +4/−3|testLargeDataWithPacketConnSize|同  ≈2c8be1ce8|回归入口|
|2366 736f6d227|test/go.mod|M +1/−1|v1.8.14 → indirect|改 d61d0b24e ≈2c8be1ce8|回归入口|
|2366 736f6d227|test/http_forward_test.go|A +526/−0|TestHTTPForwardKeepAlive,TestHTTPForwardChunked,TestHTTPForwardEarlyHints,TestHTTPForwardWebSocket,TestHTTPForwardConnect…|改 38cab3be5 ≈2c8be1ce8|回归入口|
|2366 736f6d227|test/http_h2_test.go|A +635/−0|TestHTTPInboundHTTP2,TestHTTPOutboundHTTP2,TestHTTPSelfTLS,TestHTTPForwardEarlyResponse,TestHTTPInboundHTTP2Cleartext…|改 8abf32a1c ≈2c8be1ce8|回归入口|
|2366 736f6d227|test/http_h3_test.go|A +373/−0|TestHTTPInboundHTTP3,TestHTTPInboundConnectUDPHTTP3,TestHTTPOutboundHTTP3,TestHTTPOutboundHTTP3Fallback,TestHTTPOutboundHTTP3NoFallback…|改 7c0ea2163 ≈2c8be1ce8|回归入口|
|2366 736f6d227|test/http_json_test.go|A +56/−0|TestHTTPJSONConfig|同  ≈2c8be1ce8|回归入口|
|2366 736f6d227|test/http_udp_test.go|A +371/−0|TestHTTPInboundConnectUDP,TestHTTPInboundConnectUDPHTTP2,TestHTTPOutboundUDP,TestHTTPOutboundUDPHTTP2,TestHTTPOutboundUDPIPv6Path…|改 fdbdb5cad ≈2c8be1ce8|回归入口|
|2366 736f6d227|test/wrapper_test.go|M +2/−2|TestOptionsWrapper|同  ≈2c8be1ce8|回归入口|
|2367 93ac25d89|test/endpoint_udp_nat_test.go|M +24/−80|TestOpenVPNEndpointUDPNATDataPlane,TestOpenConnectEndpointUDPNATDataPlane,TestEndpointDeviceUDPNATDataPlane|改 916921c7f ≈102b4f6ee|回归入口|
|2367 93ac25d89|test/masque_test.go|A +287/−0|TestMASQUESelfToSelf,TestMASQUEVersionFallback,TestMASQUEAdvertiseRoutes,TestMASQUENoRoute,TestMASQUEPacketTooBig…|改 1e4e09266 ≈102b4f6ee|回归入口|
|2368 d1979042c|common/httpclient/apple_transport_darwin_test.go|M +58/−8|TestAppleTransportPinnedCertificate|同  ≈9a8935de4|回归入口|
|2368 d1979042c|common/tls/pinned_certificate_test.go|A +175/−0|TestClientCertificateSHA256,TestServerClientCertificateSHA256|同  ≈9a8935de4|回归入口|
|2368 d1979042c|common/tls/windows_client_test.go|M +38/−0|TestWindowsClientHandshakeHonorsCertificatePinSuccess,TestWindowsClientHandshakeHonorsCertificatePinFailure|改 7382be7ba ≈9a8935de4|回归入口|
|2369 fdbdb5cad|test/http_udp_test.go|M +0/−35|TestHTTPInboundConnectUDPHTTP2|改 5fec816f2 ≈fc9063b44|回归入口|
|2370 d61d0b24e|test/go.mod|M +1/−1|indirect → indirect|改 367438220 ≈3bd1f606e|回归入口|
|2370 d61d0b24e|test/go.sum|M +2/−2||改 367438220 ≈3bd1f606e|回归入口|
|2372 83780b4a1|common/srs/mmap_test.go|M +7/−2|TestMmapMatchesSource|改 4890364d6 ≈6fd308120|回归入口|
|2372 83780b4a1|route/rule/rule_set_semantics_test.go|M +10/−2|addOtherItem,addDestinationRegexItem,addDestinationPortRangeItem,parsePrefixables|改 4890364d6 ≈6fd308120|回归入口|
|2377 367438220|test/go.mod|M +1/−1|indirect → indirect|改 3799fa74e ≈be0456e75|回归入口|
|2377 367438220|test/go.sum|M +2/−2||改 3799fa74e ≈be0456e75|回归入口|
|2383 3799fa74e|test/go.mod|M +0/−2|../../sing-t|改 1f69a7bf3 ≈983317be4|回归入口|
|2383 3799fa74e|test/go.sum|M +2/−0||改 1f69a7bf3 ≈983317be4|回归入口|
|2394 1f69a7bf3|test/go.mod|M +1/−1|indirect → indirect|改 3b79e280d ≈94679f0b5|回归入口|
|2394 1f69a7bf3|test/go.sum|M +2/−2||改 3b79e280d ≈94679f0b5|回归入口|
|2398 3b79e280d|test/go.mod|M +2/−2|v0.1.1-0.202 → v0.1.1-0.202|改 b79ef3eaa ≈e7e51fefd|回归入口|
|2398 3b79e280d|test/go.sum|M +4/−4||改 b79ef3eaa ≈e7e51fefd|回归入口|
|2400 b79ef3eaa|test/go.mod|M +20/−20|1.26.0 → 1.26.11 → indirect → indirect → indirect → indirect|改 92ea9a04f|回归入口|
|2400 b79ef3eaa|test/go.sum|M +44/−46||改 92ea9a04f|回归入口|
|2401 4890364d6|common/srs/mmap_test.go|M +4/−5|TestMmapMatchesSource|同  ≈06b0c8e9d|回归入口|
|2401 4890364d6|route/rule/rule_set_semantics_test.go|M +1/−1|addDestinationPortRangeItem|同  ≈06b0c8e9d|回归入口|
|2404 92ea9a04f|test/go.mod|M +22/−20|v1.8.14 → v1.8.15 → v1.102.1-sin → v1.106.1-sin → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 6ddcfb685 ≈ec51bb57a|回归入口|
|2404 92ea9a04f|test/go.sum|M +52/−49||改 6ddcfb685 ≈ec51bb57a|回归入口|
|2409 28b84435e|option/rule_action_test.go|M +45/−0|TestRouteOptionsActionRejectsUnknownFields,TestRouteOptionsFallbackDelayCompatAndDeprecation|同  ≈adbfaf7bd|回归入口|
|2415 6ddcfb685|test/go.mod|M +1/−1|indirect → indirect|改 ff237b51d ≈532228da1|回归入口|
|2415 6ddcfb685|test/go.sum|M +2/−2||改 ff237b51d ≈532228da1|回归入口|
|2416 ff237b51d|test/go.mod|M +2/−2|indirect → indirect → indirect → indirect|改 b1da7d357|回归入口|
|2416 ff237b51d|test/go.sum|M +4/−4||改 b1da7d357|回归入口|
|2417 b1da7d357|test/go.mod|M +1/−1|v1.106.1-sin → v1.106.3-sin|改 a236f2c5b ≈6cb56bd51|回归入口|
|2417 b1da7d357|test/go.sum|M +2/−2||改 a236f2c5b ≈6cb56bd51|回归入口|
|2424 b636f4b79|common/process/socket_diag_linux_test.go|M +2/−2|TestLinuxSearcherFindProcessInfo|同  ≈f4c34447c|回归入口|
|2425 1e4e09266|test/masque_test.go|M +88/−0|TestMASQUEHTTP2ConnectMode|改 1d88c4072 ≈fed20f07d|回归入口|
|2426 6af46f778|test/inbound_detour_test.go|M +4/−0|TestChainedInbound|改 38cab3be5 ≈566cd9856|回归入口|
|2429 a236f2c5b|test/box_test.go|M +5/−1|startInstance|同  ≈08eeb394d|回归入口|
|2429 a236f2c5b|test/go.mod|M +2/−0|v0.0.0-20261|改 21da15b5a ≈08eeb394d|回归入口|
|2429 a236f2c5b|test/go.sum|M +4/−0||改 21da15b5a ≈08eeb394d|回归入口|
|2429 a236f2c5b|test/ikev2_test.go|A +548/−0|TestIKEv2SelfToSelf,TestIKEv2Status,TestIKEv2CertificateStore,TestIKEv2ServerName,TestIKEv2RemoteID…|改 1d88c4072 ≈08eeb394d|回归入口|
|2434 5fec816f2|test/http_udp_test.go|M +1/−2|TestHTTPOutboundUDPHTTP2|同  ≈1b36abd16|回归入口|
|2439 f2585d43d|test/naive_self_test.go|M +36/−21|TestNaiveSelfECH,TestNaiveSelfInsecureConcurrency,TestNaiveSelfQUIC,TestNaiveSelfQUICCongestionControl|改 38cab3be5 ≈a9ed5b201|回归入口|
|2441 21da15b5a|test/go.mod|M +31/−31|indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 1d88c4072 ≈2edec954e|回归入口|
|2441 21da15b5a|test/go.sum|M +62/−62||改 1d88c4072 ≈2edec954e|回归入口|
|2451 1d88c4072|test/go.mod|M +1/−1|v0.0.0-20261 → v0.0.0-20261|改 98228c11a ≈e61b468d7|回归入口|
|2451 1d88c4072|test/go.sum|M +2/−2||改 98228c11a ≈e61b468d7|回归入口|
|2451 1d88c4072|test/ikev2_test.go|M +1/−2||改 35336d802 ≈e61b468d7|回归入口|
|2451 1d88c4072|test/masque_test.go|M +1/−2|startMASQUE|改 35336d802 ≈e61b468d7|回归入口|
|2451 1d88c4072|test/openvpn_test.go|M +3/−4|runOpenVPNSelfToSelf,TestOpenVPNClientReconnectSelfToSelf,testOpenVPNDockerOfficialClientToSingBoxServer|改 35336d802 ≈e61b468d7|回归入口|
|2458 8abf32a1c|test/http_h2_test.go|M +5/−1|TestHTTPInboundHTTP2Cleartext|同  ≈a9ed5b201|回归入口|
|2466 7c0ea2163|test/http_h3_test.go|M +1/−0|TestHTTPOutboundHTTP3Fallback|改 acd1326e2 ≈0c977d1d8|回归入口|
|2467 7382be7ba|common/tls/utls_client_test.go|M +59/−59|TestUTLSClient_Client_NoFragment_DoesNotWrap,TestClientHelloFragment,TestUTLSClient_Client_FragmentOnly_Wraps,TestUTLSClient_Client_RecordFragmentOnly_Wraps,TestUTLSClient_Client_BothFragment_Wraps|同  ≈a9ed5b201|回归入口|
|2467 7382be7ba|common/tls/windows_client_test.go|M +1/−5|TestValidateWindowsTLSOptionsRejections|同  ≈5a39cd6ce|回归入口|
|2467 7382be7ba|common/tlsfragment/conn_test.go|M +25/−28|TestTLSRecordFragment,TestTLS2Fragment|同  ≈a9ed5b201|回归入口|
|2468 acd1326e2|test/http_h3_test.go|M +23/−81|TestHTTPOutboundHTTP3NoFallback|同  ≈41e12a940|回归入口|
|2471 98228c11a|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 35336d802 ≈e4a8e1969|回归入口|
|2471 98228c11a|test/go.sum|M +2/−2||改 35336d802 ≈e4a8e1969|回归入口|
|2472 35336d802|test/go.mod|M +2/−2|v0.0.0-20261 → v0.1.1-0.202 → v0.0.0-20261 → v0.1.1-0.202|改 702e76541 ≈6969d8e2d|回归入口|
|2472 35336d802|test/go.sum|M +6/−4||改 702e76541 ≈6969d8e2d|回归入口|
|2472 35336d802|test/ikev2_test.go|M +38/−69|TestIKEv2SelfToSelf,TestIKEv2Status,TestIKEv2CertificateStore,TestIKEv2ServerName,startIKEv2ServerName…|改 38cab3be5 ≈6969d8e2d|回归入口|
|2472 35336d802|test/masque_test.go|M +17/−17|startMASQUE,TestMASQUESelfToSelf,TestMASQUEHTTP2ConnectMode,TestMASQUENoRoute,TestMASQUEReconnectBackoff…|改 38cab3be5 ≈6969d8e2d|回归入口|
|2472 35336d802|test/openconnect_test.go|M +19/−50|TestOpenConnectDockerInterop,openConnectInstanceOptions,requireOpenConnectEndpoint,waitForOpenConnectState,driveOpenConnectInteractiveAuthentication…|同  ≈a9ed5b201|回归入口|
|2472 35336d802|test/openvpn_test.go|M +85/−702|TestOpenVPNStaticKeyClientDataPath,runOpenVPNStaticKeySelfToSelf,runOpenVPNSelfToSelf,testOpenVPNDockerOfficialServerToSingBoxClient,TestOpenVPNDockerMultiRemoteFailover…|改 38cab3be5 ≈6969d8e2d|回归入口|
|2472 35336d802|test/vpn_test.go|A +642/−0|createVPNCertificateBundle,createVPNCertificateBundleWithServerKeyUsage,createVPNLeafCertificate,writePEMFile,reserveLoopbackTCPPort…|同  ≈a9ed5b201|回归入口|
|2473 702e76541|test/go.mod|M +1/−0|v0.0.0-20261|改 8777bbc0c ≈45cae7209|回归入口|
|2473 702e76541|test/go.sum|M +2/−0||改 8777bbc0c ≈45cae7209|回归入口|
|2473 702e76541|test/sstp_test.go|A +393/−0|TestSSTPSelfToSelf,TestSSTPUserRoutes,TestSSTPDNSReconnect,TestSSTPOnDemand|改 38cab3be5 ≈a9ed5b201|回归入口|
|2474 8777bbc0c|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 c0434a928 ≈0f8a77f3c|回归入口|
|2474 8777bbc0c|test/go.sum|M +2/−2||改 c0434a928 ≈0f8a77f3c|回归入口|
|2476 c0434a928|test/go.mod|M +1/−1|v0.0.0-20261 → v0.0.0-20261|改 68a3d2fff|回归入口|
|2476 c0434a928|test/go.sum|M +2/−2||改 68a3d2fff|回归入口|
|2478 68a3d2fff|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 e2e2a245b|回归入口|
|2478 68a3d2fff|test/go.sum|M +2/−2||改 e2e2a245b|回归入口|
|2481 e2e2a245b|test/go.mod|M +31/−31|indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 0f829e32f ≈4a0bcf0bb|回归入口|
|2481 e2e2a245b|test/go.sum|M +62/−62||改 0f829e32f ≈4a0bcf0bb|回归入口|
|2493 0f829e32f|test/go.mod|M +2/−2|v0.0.0-20261 → v0.0.0-20261 → indirect → indirect|改 69cd4bdcb|回归入口|
|2493 0f829e32f|test/go.sum|M +4/−4||改 69cd4bdcb|回归入口|
|2494 69cd4bdcb|test/go.mod|M +4/−4|v0.9.7-0.202 → v0.9.7-0.202 → v0.9.7-0.202 → v0.9.7-0.202 → indirect → indirect → indirect → indirect|改 6868bc801|回归入口|
|2494 69cd4bdcb|test/go.sum|M +8/−8||改 6868bc801|回归入口|
|2495 6868bc801|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 916921c7f|回归入口|
|2495 6868bc801|test/go.sum|M +2/−2||改 916921c7f|回归入口|
|2496 916921c7f|test/endpoint_udp_nat_test.go|M +1/−3|writeEndpointUDPPacket|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2496 916921c7f|test/go.mod|M +5/−25|v0.9.7-0.202 → v0.9.7-0.202 → v0.9.7-0.202 → v1.106.3-sin → v0.0.0-20261 → v0.9.7-0.202 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 7562c17e6|回归入口|
|2496 916921c7f|test/go.sum|M +24/−65||改 7562c17e6|回归入口|
|2496 916921c7f|test/tailcat_test.go|M +10/−30|TestTailcat|改 38cab3be5|回归入口|
|2497 38cab3be5|route/rule/rule_nested_action_test.go|M +1/−1|TestNewRuleRejectsNestedRuleAction|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/brutal_test.go|M +4/−4|TestBrutalShadowsocks,TestBrutalTrojan,TestBrutalVMess,TestBrutalVLESS|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/direct_test.go|M +1/−1|_TestProxyProtocol|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/domain_inbound_test.go|M +1/−1|TestTUICDomainUDP|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/ech_test.go|M +3/−3|TestECH,TestECHQUIC,TestECHHysteria2|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/http_forward_test.go|M +1/−1|TestHTTPForwardUserIsolation|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/http_test.go|M +1/−1|TestHTTPSelf|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/hysteria2_test.go|M +1/−1|testHysteria2Self|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/hysteria_test.go|M +1/−1|TestHysteriaSelf|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/ikev2_test.go|M +2/−2|ikev2InstanceOptions|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/inbound_detour_test.go|M +2/−2|TestChainedInbound|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/ktls_test.go|M +3/−3|TestKTLS,TestKTLSECH,TestKTLSReality|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/masque_test.go|M +2/−2|masqueInstanceOptions|改 a5e8a9d92|回归入口|
|2497 38cab3be5|test/mux_cool_test.go|M +1/−1|TestMuxCoolSelf|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/mux_test.go|M +2/−2|testShadowsocksMux,testVMessMux|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/naive_self_test.go|M +5/−5|TestNaiveSelf,TestNaiveSelfECH,TestNaiveSelfInsecureConcurrency,TestNaiveSelfQUIC,TestNaiveSelfQUICCongestionControl|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/openvpn_test.go|M +1/−1|openVPNClientInstanceOptions|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/reality_test.go|M +1/−1|TestReality|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/shadowsocks_test.go|M +3/−3|testShadowsocksSelf,TestShadowsocksUoT,testShadowsocks2022EIH|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/shadowtls_test.go|M +5/−5|testShadowTLS,TestShadowTLSInbound,TestShadowTLSOutbound|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/sstp_test.go|M +2/−2|sstpClientInstanceOptions,TestSSTPUserRoutes|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/tailcat_test.go|M +2/−2|TestTailcat|改 bc8634055|回归入口|
|2497 38cab3be5|test/tfo_test.go|M +1/−1|TestTCPSlowOpen|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/tls_test.go|M +1/−1|TestUTLS|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/trojan_test.go|M +2/−2|TestTrojanSelf,TestTrojanPlainSelf|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/tuic_test.go|M +1/−1|testTUICSelf|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/v2ray_transport_test.go|M +4/−4|testVMessTransportSelf,testTrojanTransportSelf,TestVMessQUICSelf,testV2RayTransportNOTLSSelf|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/vmess_test.go|M +1/−1|testVMessSelf|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2497 38cab3be5|test/wireguard_test.go|M +1/−1|TestWireGuardEndpointDataPlane|同 b7cc4b827 ≈b7cc4b827|回归入口|
|2498 7562c17e6|test/go.mod|M +2/−2|v0.0.0-20261 → v0.0.0-20261 → indirect → indirect|改 d087cf393|回归入口|
|2498 7562c17e6|test/go.sum|M +4/−4||改 d087cf393|回归入口|
|2499 a5e8a9d92|test/masque_test.go|M +4/−1|startMASQUE|改 bc8634055|回归入口|
|2502 d087cf393|test/go.mod|M +4/−4|v0.0.0-20261 → v0.0.0-20261 → v0.0.0-20261 → v0.9.7-0.202 → v0.0.0-20261 → v0.9.7-0.202 → indirect → indirect|改 e35d05d45|回归入口|
|2502 d087cf393|test/go.sum|M +8/−8||改 e35d05d45|回归入口|
|2503 e35d05d45|test/go.mod|M +1/−1|v0.0.0-20261 → v0.0.0-20261|改 362e5e2d1|回归入口|
|2503 e35d05d45|test/go.sum|M +2/−2||改 362e5e2d1|回归入口|
|2504 362e5e2d1|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 cb190ae4e|回归入口|
|2504 362e5e2d1|test/go.sum|M +2/−2||改 cb190ae4e|回归入口|
|2508 cb190ae4e|test/go.mod|M +1/−1|v0.9.7-0.202 → v0.9.7-0.202|改 bc8634055|回归入口|
|2508 cb190ae4e|test/go.sum|M +2/−2||改 bc8634055|回归入口|
|2510 bc8634055|test/go.mod|M +1/−1|v0.0.0-20261 → v0.0.0-20261|改 c87812c25|回归入口|
|2510 bc8634055|test/go.sum|M +2/−2||改 c87812c25|回归入口|
|2510 bc8634055|test/masque_test.go|M +1/−1|TestMASQUEHTTP2ConnectMode|同 b7cc4b827|回归入口|
|2510 bc8634055|test/tailcat_test.go|M +8/−7|TestTailcat|同 b7cc4b827|回归入口|
|2512 c87812c25|test/go.mod|M +1/−1|v0.0.0-20261 → v0.0.0-20261|改 744473e94|回归入口|
|2512 c87812c25|test/go.sum|M +2/−2||改 744473e94|回归入口|
|2516 744473e94|test/go.mod|M +3/−2|v0.0.0-20261 → v0.0.0-20261 → indirect → indirect → indirect|改 b7cc4b827|回归入口|
|2516 744473e94|test/go.sum|M +6/−4||改 b7cc4b827|回归入口|
|2517 b7cc4b827|protocol/tailscale/close_open_flows_lx_test.go|D +0/−94|TestCloseWithOpenNetstackConnections_LX|离 |回归入口|
|2517 b7cc4b827|protocol/tailscale/control_https_lx_test.go|D +0/−29|TestForceNoise443Default|离 |回归入口|
|2517 b7cc4b827|protocol/tailscale/inbound_udp_timeout_lx_test.go|D +0/−287|TestTailscaleInboundUDPIdleTimeout_LX,TestTailscaleInboundUDPProtocolTimeoutKept_LX,TestTailscaleInboundUDPTimeoutNests_LX|离 |回归入口|
|2517 b7cc4b827|protocol/tailscale/send_headroom_lx_test.go|D +0/−19|TestSendHeadroomMatchesGeneveHeader|离 |回归入口|
|2517 b7cc4b827|protocol/tailscale/tailcat_export_lx_test.go|D +0/−31|SetTailcatUDPTimeoutForTestLx,InjectTailcatPacketForTestLx|离 |回归入口|
|2517 b7cc4b827|protocol/tailscale/tailcat_inbound_udp_timeout_lx_test.go|D +0/−148|TestTailcatInboundUDPIdleTimeout_LX|离 |回归入口|
|2517 b7cc4b827|protocol/wireguard/build_budget_lx_test.go|M +3/−11|Warn|同 aa451f887|回归入口|
|2517 b7cc4b827|protocol/wireguard/conntest_lx_test.go|M +1/−1|TestConnTestWake_slept|同 |回归入口|
|2517 b7cc4b827|protocol/wireguard/endpoint_idle_lx_test.go|M +8/−17|TestResumeOnDial_wakeFailureKeepsAsleep,TestSuspendIfIdle_dialInFlight,TestSuspendIfIdle_racesDials|同 5d9f4bdf1|回归入口|
|2517 b7cc4b827|protocol/wireguard/endpoint_lazy_lx_test.go|M +111/−68|TestRebuild_keepsReturnPath,TestTunnelSwap_race|改 1505e04ad|回归入口|
|2517 b7cc4b827|protocol/wireguard/endpoint_ondemand_lx_test.go|M +12/−34|TestTransportWake_goesThroughState,TestPacketWake_goesThroughState|改 1505e04ad|回归入口|
|2517 b7cc4b827|protocol/wireguard/endpoint_quiesce_lx_test.go|M +11/−24|TestQuiesceForShutdown_reachesTransport,TestQuiesceForShutdown_suspends|同 3ed10dfd8|回归入口|
|2517 b7cc4b827|protocol/wireguard/endpoint_toggle_lx_test.go|M +6/−6|TestSetEnabled_disableAwake,TestSetEnabled_enableWakes,TestSetEnabled_enableWakeFailureKeepsAsleep,TestSetEnabled_idempotent,TestSetEnabled_enableTornDownRebuildsOnDial|同 5d9f4bdf1|回归入口|
|2517 b7cc4b827|protocol/wireguard/fast_fail_lx_test.go|M +6/−34|TestFastFail_J3_LazyEndpointIsNotBuilt|同 |回归入口|
|2517 b7cc4b827|protocol/wireguard/harness_lx_test.go|A +55/−0|newBareTestEndpoint,newTunnelTestEndpoint,SetResumeErrHookForTest|同 |回归入口|
|2517 b7cc4b827|route/rule/rule_nested_action_test.go|M +1/−1|TestNewRuleRejectsNestedRuleAction|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/brutal_test.go|M +4/−4|TestBrutalShadowsocks,TestBrutalTrojan,TestBrutalVMess,TestBrutalVLESS|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/direct_test.go|M +1/−1|_TestProxyProtocol|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/domain_inbound_test.go|M +1/−1|TestTUICDomainUDP|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/ech_test.go|M +3/−3|TestECH,TestECHQUIC,TestECHHysteria2|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/endpoint_udp_nat_test.go|M +1/−3|writeEndpointUDPPacket|同  ≈916921c7f|回归入口|
|2517 b7cc4b827|test/go.mod|M +18/−37|v0.9.7-0.202 → v0.0.0-20261 → v0.9.7-0.202 → v0.0.0-20261 → v0.7.2-0.202 → v0.2.9-0.202 → v0.2.2-0.202 → v0.0.0-20261 → v0.9.7-0.202 → v1.106.3-sin → v0.7.2-0.202 → v0.2.9-0.202 → v0.2.2-0.202 → v0.0.0-20261 → v0.0.0-20261 → v0.9.7-0.202 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|同 2d6273d73|回归入口|
|2517 b7cc4b827|test/go.sum|M +50/−89||同 2d6273d73|回归入口|
|2517 b7cc4b827|test/http_forward_test.go|M +1/−1|TestHTTPForwardUserIsolation|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/http_test.go|M +1/−1|TestHTTPSelf|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/hysteria2_test.go|M +1/−1|testHysteria2Self|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/hysteria_test.go|M +1/−1|TestHysteriaSelf|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/ikev2_test.go|M +2/−2|ikev2InstanceOptions|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/inbound_detour_test.go|M +2/−2|TestChainedInbound|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/ktls_test.go|M +3/−3|TestKTLS,TestKTLSECH,TestKTLSReality|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/masque_test.go|M +7/−4|startMASQUE,masqueInstanceOptions,TestMASQUEHTTP2ConnectMode|同 |回归入口|
|2517 b7cc4b827|test/mux_cool_test.go|M +1/−1|TestMuxCoolSelf|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/mux_test.go|M +2/−2|testShadowsocksMux,testVMessMux|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/naive_self_test.go|M +5/−5|TestNaiveSelf,TestNaiveSelfECH,TestNaiveSelfInsecureConcurrency,TestNaiveSelfQUIC,TestNaiveSelfQUICCongestionControl|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/openvpn_test.go|M +1/−1|openVPNClientInstanceOptions|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/reality_test.go|M +1/−1|TestReality|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/shadowsocks_test.go|M +3/−3|testShadowsocksSelf,TestShadowsocksUoT,testShadowsocks2022EIH|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/shadowtls_test.go|M +5/−5|testShadowTLS,TestShadowTLSInbound,TestShadowTLSOutbound|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/sstp_test.go|M +2/−2|sstpClientInstanceOptions,TestSSTPUserRoutes|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/tailcat_test.go|M +20/−39|TestTailcat|同 |回归入口|
|2517 b7cc4b827|test/tfo_test.go|M +1/−1|TestTCPSlowOpen|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/tls_test.go|M +1/−1|TestUTLS|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/trojan_test.go|M +2/−2|TestTrojanSelf,TestTrojanPlainSelf|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/tuic_test.go|M +1/−1|testTUICSelf|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/v2ray_transport_test.go|M +4/−4|testVMessTransportSelf,testTrojanTransportSelf,TestVMessQUICSelf,testV2RayTransportNOTLSSelf|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/vmess_test.go|M +1/−1|testVMessSelf|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|test/wireguard_test.go|M +1/−1|TestWireGuardEndpointDataPlane|同  ≈38cab3be5|回归入口|
|2517 b7cc4b827|transport/wireguard/awg_detour_clientbind_lx_test.go|D +0/−378|TestAwgDetourClientBindDelivers|离 |回归入口|
|2517 b7cc4b827|transport/wireguard/awg_reference_test.go|A +563/−0|TestAWGAgainstReference,TestAWGHeaderMismatch,TestAWGHandshakeOnTheWire,TestAWGCookies,TestAWGTrailersVary|改 558c9957c|回归入口|
|2517 b7cc4b827|transport/wireguard/client_bind_dial_timeout_lx_test.go|D +0/−117|TestConnectDialBounded,TestConnectDialContextReleasedOnConnClose|离 |回归入口|
|2517 b7cc4b827|transport/wireguard/client_bind_verbatim_lx_test.go|D +0/−76|TestClientBindReservedLeavesBurstVerbatim|离 |回归入口|
|2517 b7cc4b827|transport/wireguard/device_awg3_test.go|M +22/−76|TestAwgIpcLinesAWG3,TestAwgIpcLinesAWG3UnsetOmitted,TestAwgIpcLinesAWG3SingleValueRange,TestAwgIpcLinesHeaderKeyRequiresPadding,TestAWGLayerHeaderKeyRequiresPadding…|同 2a0926a94|回归入口|
|2517 b7cc4b827|transport/wireguard/device_awg_test.go|M +87/−203|TestAwgIpcLines,TestAWGLayerInvalidHeader,TestAwgIpcLinesSingleHeaders,TestAwgIpcLinesUnsetHeadersOmitted,TestAwgIpcLinesPlainWireGuard…|同 2a0926a94|回归入口|
|2517 b7cc4b827|transport/wireguard/device_stack_flows_lx_test.go|D +0/−180|TestActiveTCPFlows_quietConnectionCounts,TestActiveTCPFlows_peerOpenedConnectionCounts|离 |回归入口|
|2517 b7cc4b827|transport/wireguard/device_stub_awg3_test.go|M +8/−7|TestAwgKeepaliveSpecStub,TestAwgKeepaliveStub|同 2a0926a94|回归入口|
|2517 b7cc4b827|transport/wireguard/endpoint_awg_mtu_lx_test.go|M +7/−14|TestNewEndpointAWGMTU,TestAWGMTU|同 91c4a706a|回归入口|
|2517 b7cc4b827|transport/wireguard/endpoint_close_race_lx_test.go|D +0/−128|TestCloseRace_tunDeviceAgainstDial,TestCloseRace_deviceAndAllowedIPsAgainstTeardown,TestCloseRace_attachReturnAgainstRebuild|离 2d6273d73|回归入口|
|2517 b7cc4b827|transport/wireguard/endpoint_lazy_lx_test.go|D +0/−222|TestLazyEndpoint_bornTornDown,TestLazyEndpoint_placeholderDeviceSafe,TestLazyEndpoint_portAddressesFromOptions,TestLazyEndpoint_attachReturnBeforeBuild|离 3ed10dfd8|回归入口|
|2517 b7cc4b827|transport/wireguard/endpoint_pause_dispatch_lx_test.go|D +0/−49|TestOnPauseUpdatedNeverBlocks,TestPauseEventAfterShutdownIsNoop|离 3ed10dfd8|回归入口|
|2517 b7cc4b827|transport/wireguard/endpoint_quiesce_lx_test.go|D +0/−192|TestDevicePauseLeavesSocketOpen,TestQuiesceForShutdownClosesSocket,TestNetworkWakeAfterQuiesceKeepsSocketClosed,TestQuiesceForShutdownThenCloseIsClean,TestQuiesceForShutdownNilDevice|离 3ed10dfd8|回归入口|
|2517 b7cc4b827|transport/wireguard/endpoint_suspend_lx_test.go|D +0/−74|TestOnPauseUpdated_wakeSkipsSuspendedDevice,TestTransferTotalsNilDevice,TestSuspendResumeUnderStateAccess|离 3ed10dfd8|回归入口|
|2517 b7cc4b827|transport/wireguard/endpoint_teardown_lx_test.go|D +0/−220|TestTeardownRebuildCycle,TestPortAddressesSurviveTeardown,TestRebuildKeepsAttachedReturnPath,TestTeardownAfterPartialRebuild,TestRebuildWithoutTeardownIsNoop…|离 3ed10dfd8|回归入口|
|2517 b7cc4b827|transport/wireguard/endpoint_wake_hook_lx_test.go|D +0/−24|TestResume_handsWakeToHook|离 |回归入口|
|2517 b7cc4b827|transport/wireguard/fast_fail_lx_test.go|D +0/−54|TestFastFail_J5_AllowedContains|离 |回归入口|
|2517 b7cc4b827|transport/wireguard/handshake_burst_lx_test.go|M +18/−26|TestClientBindPath,TestDetourPath|同 |回归入口|
|2517 b7cc4b827|transport/wireguard/link_lx_test.go|A +277/−0|TestLinkOverDetour,TestReservedOnMessagesOnly,TestDetourDialTimeout,TestSelfHealFreshPort,TestRebindIfSessionStale…|改 a51ebbb98|回归入口|
|2517 b7cc4b827|transport/wireguard/peer_status_live_lx_test.go|D +0/−187|TestPeerStatuses_serverLearnsEndpoint|离 |回归入口|
|2517 b7cc4b827|transport/wireguard/peer_status_lx_test.go|D +0/−145|TestParsePeerStatuses,TestParsePeerStatuses_noPeers,TestApplySession_noBase,TestApplySession_afterResume,TestMarkSession|离 |回归入口|
|2517 b7cc4b827|transport/wireguard/peer_status_pause_lx_test.go|D +0/−112|TestPeerStatuses_networkWakeStartsSession|离 |回归入口|
|2517 b7cc4b827|transport/wireguard/port_merge_lx_test.go|D +0/−44|TestReturnDeviceMergesWrites|离 |回归入口|
|2517 b7cc4b827|transport/wireguard/tuning_lx_test.go|D +0/−16|tuningEndpoint|离 |回归入口|
|2519 ea56f6e19|box_lx_detour_test.go|M +5/−5|TestPrePassТ1LxBox233,TestPrePassД1IgnoredUnderDetour,TestPrePassИ5DetourFalse,TestPrePassЛ3NestedGroupsWarned|同 840f8443c|回归入口|
|2519 ea56f6e19|box_lx_handshake_detour_test.go|M +1/−1|TestApplyLXOptionsHandshakeDetourLeftOut|同 |回归入口|
|2519 ea56f6e19|box_lx_masque_profile_test.go|M +1/−1|TestApplyLXOptionsMASQUEProfileUnderChain|同 |回归入口|
|2519 ea56f6e19|common/dialer/carrier_lx_test.go|M +9/−1|BindReference,TestDetourHidesSniffGuardAttempt|同 f8f45108d|回归入口|
|2519 ea56f6e19|common/dialer/udp_fragment_lx_test.go|M +1/−1|listenUDPForDF|同 |回归入口|
|2519 ea56f6e19|common/lxmtu/awg_default_test.go|M +1/−1|TestResolverAWGDefaultMTU|同 db0d3d351|回归入口|
|2519 ea56f6e19|common/lxmtu/lxmtu_test.go|M +23/−23|hy2,masque,TestResolverTUICAndHysteria,TestResolverGroups,TestResolverProxyBoundary…|同 2c57714e9|回归入口|
|2519 ea56f6e19|common/lxmtu/masque_h3_test.go|M +1/−1|TestResolverOverMASQUEHTTP3Limit|同 |回归入口|
|2519 ea56f6e19|common/lxmtu/obfs_test.go|M +1/−1|hy1Obfs|同 200ff5197|回归入口|
|2519 ea56f6e19|common/lxtrace/trace_lx_test.go|M +5/−0|Outbound,BindReference|改 0940c3b5c|回归入口|
|2519 ea56f6e19|daemon/instance_command_lx_test.go|M +1/−1|TestCaptureRunningConfig_canonicalLXBlock_LX|同 |回归入口|
|2519 ea56f6e19|daemon/started_service_conntest_lx_test.go|M +2/−2|routerService|同 6b9189606|回归入口|
|2519 ea56f6e19|lx-test/chain/chain_e2e_lx_test.go|M +6/−6|TestChainEndToEndShadowsocksHops,TestChainRuntimeToggleEndToEnd,TestChainRingFailsAtUpstreamCheck|同 |回归入口|
|2519 ea56f6e19|lx-test/chain/chain_strip_lx_test.go|M +2/−2|TestChainStripС2FragmentOnLiveNode|同 |回归入口|
|2519 ea56f6e19|lx-test/chain/chain_wireguard_lx_test.go|M +11/−11|TestChainWireGuardOnPositionТ1,TestChainGroupMeasuresChainPathКритерий1|同 ef4e84c4b|回归入口|
|2519 ea56f6e19|lx-test/startclose/tools_endpoint_start_lx_test.go|M +5/−5|toolsTestEndpoint,TestHandshakeDetourHelperKeptAwake_LX,TestToolsEndpointStartThroughOutbound_LX|同 f9e4d2012|回归入口|
|2519 ea56f6e19|lx-test/zombie/urltest_zombie_lx_test.go|M +1/−1|newStandBox|同 |回归入口|
|2519 ea56f6e19|option/masque_client_lx_test.go|M +3/−5|TestMASQUEClientProfileEqualsUpstreamKeys,TestMASQUEClientProfileExplicitWins,TestMASQUEClientNoProfile,TestMASQUEClientProfileChangesCarryValues|改 e1b6025a6|回归入口|
|2519 ea56f6e19|protocol/chain/chain_test.go|M +19/−11|newStand,fake,detourOf,TestRewriteП2П3Detour,TestRewriteП4GroupsOfAnyDepth…|同 576ab7723|回归入口|
|2519 ea56f6e19|protocol/group/site_on_open_masque_lx_test.go|M +1/−1|TestSiteOnOpen_masqueClient|同 |回归入口|
|2519 ea56f6e19|protocol/group/urltest_hold_lx_test.go|M +3/−3|testHold_udpHeldSeparately,TestHold_config|改 70c151d91|回归入口|
|2519 ea56f6e19|protocol/group/urltest_ordered_lx_test.go|M +1/−1|TestMode_namesAndFormerNames|同 70c151d91|回归入口|
|2519 ea56f6e19|protocol/masque/handshake_detour_lx_test.go|M +5/−0|BindReference|改 911c7ab3f|回归入口|
|2519 ea56f6e19|protocol/masque/path_width_lx_test.go|M +1/−1||同 |回归入口|
|2519 ea56f6e19|protocol/tailscale/start_failure_lx_test.go|M +9/−46|TestStateParseMatchesStore_LX|改 150d79f84|回归入口|
|2519 ea56f6e19|protocol/tailscale/status_lx_test.go|M +13/−21|TestConvertTailscaleStatus_health_LX|同 |回归入口|
|2519 ea56f6e19|protocol/tailscale/taildrop_lx_test.go|M +48/−68|TestTaildropDisabledRefusesPeerRequests_LX,TestTaildropInboxSenderID_LX,TestTaildropDisabledDoesNotTouchFolder_LX,TestTaildropSenderID_LX|改 7e5f31ec5|回归入口|
|2519 ea56f6e19|protocol/tailscale/taildrop_owner_lx_test.go|D +0/−248|TestTaildropHookSetsModeOnPartialAndFinal_LX,TestTaildropHookRepeatsOnResumedReceive_LX,TestTaildropHookFailureFailsReceive_LX,TestTaildropWithoutHookKeepsUpstreamMode_LX,TestTaildropHookGivesFileToOwner_LX…|离 |回归入口|
|2519 ea56f6e19|route/reference_lx_test.go|M +1/−1|routeRule|同 |回归入口|
|2519 ea56f6e19|transport/http/client_h3_datagram_size_lx_test.go|M +7/−7|TestLXHTTP3DatagramSize,sendInnerLx,waitInnerLx,openDatagramStreamLx|同 |回归入口|
|2523 558c9957c|protocol/wireguard/endpoint_live_lx_test.go|A +128/−0|TestLiveTunnel|同 |回归入口|
|2523 558c9957c|transport/wireguard/awg_reference_test.go|M +1/−0|TestAWGAgainstReference|改 a51ebbb98|回归入口|
|2527 a51ebbb98|transport/wireguard/awg_reference_test.go|M +46/−5|TestAWGHeaderZero|改 2e5872beb|回归入口|
|2527 a51ebbb98|transport/wireguard/link_lx_test.go|M +144/−0|TestWarpRefusalOfAnotherServer,TestIsWARP,TestReservedOfAnotherPeer,TestReservedInAnswers,TestReservedInCookieReply…|改 2e5872beb|回归入口|
|2528 1505e04ad|protocol/wireguard/endpoint_lazy_lx_test.go|M +29/−0|TestTeardown_lateOutboundQueue|同 |回归入口|
|2528 1505e04ad|protocol/wireguard/endpoint_ondemand_lx_test.go|M +79/−0|TestOnDemand_waitsForLiveConnections,TestOnDemand_duringBuild,TestOnDemand_dialEndsItsSleep|改 87186eb8d|回归入口|
|2529 911c7ab3f|protocol/masque/handshake_detour_lx_test.go|M +30/−2|TestHandshakeDetourDomainServer|改 df520a914|回归入口|
|2530 150d79f84|protocol/tailscale/start_failure_lx_test.go|M +1/−1||同 a87f468c9|回归入口|
|2535 df520a914|protocol/masque/handshake_detour_lx_test.go|M +16/−0|TestHandshakeDetourDeadlineFirst|改 56c530727|回归入口|
|2538 2e5872beb|transport/wireguard/awg_reference_test.go|M +32/−23|TestAWGHeaderZero,TestAWGCookies,TestAWGTrailersVary|改 0a0879f69|回归入口|
|2538 2e5872beb|transport/wireguard/link_lx_test.go|M +109/−1|TestSelfHealLongRekeyTimeout,TestDetourSocketContext,TestReservedWithoutPlace,TestBurstGoesWithInitiation|改 0a0879f69|回归入口|
|2539 aa451f887|protocol/wireguard/build_budget_lx_test.go|M +10/−0|TestBudget_listeningEndpointIsNoVictim|改 87186eb8d|回归入口|
|2540 7e5f31ec5|protocol/tailscale/derp_detour_lx_test.go|A +144/−0|TestDetourCarriesControlAndDERP_LX|同 |回归入口|
|2540 7e5f31ec5|protocol/tailscale/taildrop_lx_test.go|M +3/−25|TestTaildropSenderID_LX|同 |回归入口|
|2540 7e5f31ec5|protocol/tailscale/toggle_lx_test.go|M +3/−0|TestTailscaleDisabledRefusesDials_LX|改 7845a64a4|回归入口|
|2543 0a0879f69|transport/wireguard/awg_reference_test.go|M +17/−3|newLinkNode,newUDPRelay|同 |回归入口|
|2543 0a0879f69|transport/wireguard/link_lx_test.go|M +57/−1|TestReservedInAnswersFromAnotherAddress,TestReservedPeer|改 3360f89ed|回归入口|
|2544 87186eb8d|protocol/wireguard/build_budget_lx_test.go|M +0/−10|TestBudget_listeningEndpointIsNoVictim|同 |回归入口|
|2544 87186eb8d|protocol/wireguard/endpoint_ondemand_lx_test.go|M +53/−0|TestOnDemand_sleepOutlivesTheSwitch|同 |回归入口|
|2544 87186eb8d|protocol/wireguard/lazy_build_tag_lx_test.go|M +4/−4|TestInitLazyBuild_fromContext|同 |回归入口|
|2545 7845a64a4|protocol/tailscale/toggle_lx_test.go|M +16/−0|TestReauthenticateWaitsForSwitch_LX|同 |回归入口|
|2546 56c530727|common/lxsniffguard/series_test.go|M +8/−6|TestDialSeries,TestDialSeriesWithoutMark|同 |回归入口|
|2546 56c530727|protocol/masque/handshake_detour_lx_test.go|M +2/−2|TestHandshakeDetourForeignServer|改 db83aa1bb|回归入口|
|2546 56c530727|protocol/masque/handshake_detour_sniff_lx_test.go|M +40/−10|TestHandshakeDetourSniffGuardBreaks|同 |回归入口|
|2547 db83aa1bb|protocol/masque/handshake_detour_lx_test.go|M +13/−3|detourCertificate,startDetourServer,serveTunnel|改 97b514bd2|回归入口|
|2547 db83aa1bb|protocol/masque/handshake_detour_verify_lx_test.go|A +276/−0|TestHandshakeDetourUnverified,TestHandshakeDetourVerifySlow,TestPathWatchVerdict,TestReopenUnverified,TestPathQuestionRenew|改 0ed67a323|回归入口|
|2548 97b514bd2|protocol/masque/handshake_detour_lx_test.go|M +31/−10|serveTunnel,answerSYN,newDetourStand|改 7949d1f09|回归入口|
|2548 97b514bd2|protocol/masque/handshake_detour_tcp_lx_test.go|A +69/−0|TestHandshakeDetourTCP,TestPathSYN|离 7949d1f09|回归入口|
|2549 7949d1f09|protocol/masque/handshake_detour_lx_test.go|M +10/−31|serveTunnel,answerSYN,newDetourStand|改 d5f1c3327|回归入口|
|2549 7949d1f09|protocol/masque/handshake_detour_tcp_lx_test.go|D +0/−69|TestHandshakeDetourTCP,TestPathSYN|离 |回归入口|
|2550 0ed67a323|protocol/masque/handshake_detour_verify_lx_test.go|M +228/−15|TestHandshakeDetourVerifyLift,TestHandshakeDetourVerifyDoubt,TestVerifyAddress,TestReopenDeadline|改 044368649|回归入口|
|2571 ef4e84c4b|lx-test/chain/chain_wireguard_lx_test.go|M +3/−1|TestChainGroupMeasuresChainPathКритерий1|改 e7e48d2a3 ≈d13306733|回归入口|
|2573 f2d50f7d3|protocol/masque/auto_vhttp_lx_test.go|M +75/−4|TestAutoH2SuccessCancelsLateH3,TestAutoLateFailureKeepsH3Reason|离 |回归入口|
|2573 f2d50f7d3|protocol/masque/sniff_guard_lx_test.go|M +7/−2|guardLegs,silentH3Legs|离 |回归入口|
|2574 7ded41111|transport/masque/client_h2_test.go|M +64/−0|TestH2WritePacketChecksum,TestH2WritePacketDropsBrokenHeaderLength|离 |回归入口|
|2575 c00f82054|common/lxdatagram/batch_linux_test.go|M +45/−0|TestBatchReadsKeepsDialerCounters|同 8251fcc84 ≈41e9c7cc0|回归入口|
|2576 2e5739def|protocol/masque/idle_suspend_lx_test.go|A +157/−0|TestIdleSuspendTakesSilentTunnelDown,TestPumpToTunnelWriteFailureTearsDown,TestEnsureSessionExpiredCallerDoesNotDial|离 be354c85e|回归入口|
|2581 812bd929d|experimental/libbox/platform_retain_lx_test.go|M +62/−0|TestCloseServiceDuringInterfaceUpdate|改 |回归入口|
|2582 c641e4f0f|experimental/libbox/report_rotation_wiring_lx_test.go|A +124/−0|TestOOMRecorderStartCapsArchive,TestPromoteOOMDraftCapsArchive,TestOOMOwnerCallbackCapsArchive,TestPowerReportCapsArchive|同  ≈bdce23450|回归入口|
|2587 f3421e524|protocol/chain/detour_path_lx_test.go|A +126/−0|TestDetourPathDisabledPosition,TestDetourPathDirectOnPosition,TestDetourPathGroupPicksDirect,TestDetourPathDirectOnEntry|同  ≈23fa52b7a|回归入口|
|2588 576ab7723|protocol/chain/chain_test.go|M +49/−0|TestHopToggleConcurrentPersistence|改  ≈f06caca43|回归入口|
|2589 26b6727f5|common/sniff/lx_sniffers_test.go|M +38/−0|TestSniffOpenVPNClientClockAhead,TestSniffOpenVPNRandomData|改  ≈d1a880022|回归入口|
|2593 bf0ce5bc1|route/sniff_order_lx_test.go|A +88/−0|TestDefaultPacketSniffersLX,TestDefaultStreamSniffersLX|改 |回归入口|
|2594 f8f45108d|common/dialer/carrier_lx_test.go|M +2/−2|TestLookupHidesSniffGuard|改  ≈d50f09e9e|回归入口|
|2600 815688763|route/reachability_cache_lx_test.go|M +67/−0|TestReachCache_staleWalkDoesNotOutliveEvent|离 |回归入口|
|2601 1373463ab|dns/transport/group/group_test.go|M +25/−0|TestExchangeDuringStart|同  ≈f01f133bf|回归入口|
|2602 02b813a1a|protocol/impair/stream_test.go|A +105/−0|TestStreamEndDelayed,TestStreamEndHeldByOutage|同  ≈7f29bcbf8|回归入口|
|2603 c8a10a441|route/dns_hijack_async_lx_test.go|M +76/−80|TestHijackDNSPacket_hungExchangeDoesNotBlockCaller,TestHijackDNSPacket_overLimitDropsWithoutBlocking,TestHijackDNSPacket_hungDialDoesNotBlockCaller|改 4292aed59 ≈7193b8a23|回归入口|
|2605 018438272|common/tlsfragment/conn_ackwait_write_error_lx_test.go|A +30/−0|TestAckWaitWriteErrorPastBudgetLx|改 |回归入口|
|2606 4292aed59|route/dns_hijack_async_lx_test.go|M +5/−0||同  ≈0774d896d|回归入口|
|2608 e7e48d2a3|lx-test/chain/chain_wireguard_lx_test.go|M +3/−4|TestChainGroupMeasuresChainPathКритерий1|改  ≈7e84cd544|回归入口|
|2609 4eee8c8a6|transport/v2rayxhttp/packetup_close_test.go|A +160/−0|TestPacketUpCloseDeliversTail,TestPacketUpCloseKeepsSessionForTail,TestPacketUpCloseIdleIsImmediate,TestPacketUpCloseFailedPostEndsDrain|改 441810cea ≈348168066|回归入口|
|2609 4eee8c8a6|transport/v2rayxhttp/packetup_test.go|M +29/−12|TestPacketUpFailedPostFailsStream,TestPacketUpCloseWithHeldResponses|改 441810cea ≈348168066|回归入口|
|2611 414689842|transport/v2rayxhttp/breaker_test.go|M +1/−0|TestBreakerTripsAndEvicts|改 47121357e ≈3a27e4f12|回归入口|
|2611 414689842|transport/v2rayxhttp/deadline_test.go|M +0/−1||改 b662775e3 ≈3a27e4f12|回归入口|
|2611 414689842|transport/v2rayxhttp/xmux_packetup_test.go|M +0/−1|TestPacketUpUploadsCountAgainstRequestLimit|同  ≈3a27e4f12|回归入口|
|2611 414689842|transport/v2rayxhttp/xmux_parallel_test.go|A +53/−0|TestXmuxHandoutCountsStream,TestXmuxEvictionSparesHandedOut|同  ≈3a27e4f12|回归入口|
|2611 414689842|transport/v2rayxhttp/xmux_test.go|M +0/−5|TestXmuxReusesConnection,TestXmuxConcurrencyLimit,TestXmuxDeferredClose,TestXmuxReleaseIsIdempotent,TestXmuxManagerCloseKeepsLiveStreams|改 b662775e3 ≈3a27e4f12|回归入口|
|2612 b4e52a2df|transport/v2rayxhttp/read_deadline_late_test.go|A +69/−0|TestReadDeadlineExpiredBeforeResponse|改 3bf45e6b9 ≈b9bc36c7f|回归入口|
|2613 47121357e|transport/v2rayxhttp/breaker_pool_test.go|A +97/−0|TestBackoffHoldsPoolGrowth,TestBackoffGatesFullConcurrency|同  ≈4f06f42cd|回归入口|
|2613 47121357e|transport/v2rayxhttp/breaker_test.go|M +2/−2|TestBackoffGatesOnlyEmptyPool,TestBackoffGatesOpeningOnly|改 3bf45e6b9 ≈4f06f42cd|回归入口|
|2615 3bf45e6b9|transport/v2rayxhttp/breaker_test.go|M +0/−6|TestReadAfterLocalCloseIsErrClosed|同 441810cea ≈ca6c6e3b7|回归入口|
|2615 3bf45e6b9|transport/v2rayxhttp/read_deadline_late_test.go|M +0/−4|TestReadDeadlineExpiredBeforeResponse|同  ≈ca6c6e3b7|回归入口|
|2616 b662775e3|transport/v2rayxhttp/audit_test.go|M +1/−4|TestPathIsLiteral|同  ≈b20532b31|回归入口|
|2616 b662775e3|transport/v2rayxhttp/deadline_test.go|M +3/−3|dialStreamOneAsync,TestStreamOneWriteDeadlineUnblocksWrite,TestStreamOneCancelAfterStreamUpKeepsConnAlive|同  ≈b20532b31|回归入口|
|2616 b662775e3|transport/v2rayxhttp/headers_case_lx_test.go|M +1/−4|headerCaseRequest|同  ≈b20532b31|回归入口|
|2616 b662775e3|transport/v2rayxhttp/url_query_test.go|M +3/−12|TestPathQueryPreserved,TestPathQueryKeptByQueryPadding|同  ≈b20532b31|回归入口|
|2616 b662775e3|transport/v2rayxhttp/url_test.go|M +3/−12|TestRequestURLPaths,TestTrailingSlashPreservedOffPath,TestStreamOnePathPrefixMatchesServer|同  ≈b20532b31|回归入口|
|2616 b662775e3|transport/v2rayxhttp/xhttp_test.go|M +1/−4|clientWith|改 3d6599f84 ≈b20532b31|回归入口|
|2616 b662775e3|transport/v2rayxhttp/xmux_test.go|M +6/−0|poolOf,get|同  ≈b20532b31|回归入口|
|2617 3d6599f84|transport/v2rayxhttp/xhttp_test.go|M +5/−1|TestValidationAccepts,TestUplinkGetFallsBackToPostOutsidePacketUp|同  ≈7a4f7df11|回归入口|
|2620 441810cea|transport/v2rayxhttp/breaker_test.go|M +9/−3|TestReadAfterLocalCloseIsErrClosed|改 7e7b9f9d6 ≈258a6d620|回归入口|
|2620 441810cea|transport/v2rayxhttp/packetup_close_test.go|M +82/−0|TestPacketUpCloseReleasesReadBeforeTail,TestPacketUpReadStream|改 7e7b9f9d6 ≈258a6d620|回归入口|
|2620 441810cea|transport/v2rayxhttp/packetup_test.go|M +28/−15|TestPacketUpFailedPostFailsStream,TestPacketUpCloseWithHeldResponses,blockedRead|改 7e7b9f9d6 ≈258a6d620|回归入口|
|2621 cdf64db90|transport/wireguard/client_bind_reserved_lx_test.go|M +24/−1|TestClientBindReservedWriteWhileReceiving|离 |回归入口|
|2622 55d2f6d01|transport/wireguard/masque_awg_test.go|M +9/−7|TestMasqueI1DomainOptionalForNonQUIC,TestMasqueSTUNRequestUniqueness,TestMasqueSIPInviteStructure|同  ≈8698061af|回归入口|
|2622 55d2f6d01|transport/wireguard/quic_clienthello_utls_awg_test.go|M +3/−3|TestQUICInitialBrowserFingerprint|同  ≈8698061af|回归入口|
|2622 55d2f6d01|transport/wireguard/quic_initial_awg_test.go|M +5/−6|readU16|同  ≈8698061af|回归入口|
|2623 2a0926a94|transport/wireguard/device_awg3_test.go|M +7/−0|TestAwgKeepaliveSpec|改  ≈d75d014dc|回归入口|
|2623 2a0926a94|transport/wireguard/device_awg_test.go|M +113/−1|TestAwgIpcLinesSizeLimits,TestAwgSizeWarnings,TestAwgLargestTransportPaddingRuns,TestAwgIpcLinesNonSIPNoI2,TestAwgIpcLinesStaticProfilesFillOnlyI1|改  ≈d75d014dc|回归入口|
|2623 2a0926a94|transport/wireguard/device_stub_awg3_test.go|M +2/−0|TestAwgKeepaliveSpecStub|改  ≈d75d014dc|回归入口|
|2627 be354c85e|protocol/masque/idle_suspend_lx_test.go|M +115/−0|TestDialSurvivesIdleWindowDuringLookup,TestEnsureSessionMarksReusedSession,TestIdleWatcherWithdrawsSessionBeforeTeardown|离 |回归入口|
|2629 7c7fe3448|transport/v2rayxhttp/sniff_guard_learn_lx_test.go|A +132/−0|TestSniffGuardLearnsFromPooledHandshake|同  ≈f085786d2|回归入口|
|2630 01c9a4f44|lxd/resources_test.go|M +78/−0|TestResourceReferencedInConfiguredDir,TestResourceReferencedIgnoresCaseWhereFilesDo|同  ≈27b497110|回归入口|
|2631 a220592a3|cmd/sing-box/cmd_lxd_lx_test.go|M +26/−0|TestClientConnectionPrefersLoopback|同  ≈158710647|回归入口|
|2632 e0cb7efc0|lxd/svcrun_windows_test.go|M +22/−10|equalStates,TestServiceHandlerExecute|同  ≈31f34f24b|回归入口|
|2633 6511e6efa|lxd/service_darwin_test.go|M +63/−0|TestServiceRootLeavesUserAgent,TestUserScopeUnderSudo|改 820886c7f ≈bb98e26ee|回归入口|
|2634 a60ea031d|lxd/tlsca_test.go|M +46/−15|TestServerIdentityKeyWithoutCertFails,TestServerIdentityHalfPairRecreated,TestServerIdentityHalfPairKeptForClients|改 a05c1dbeb ≈a08e8c12f|回归入口|
|2635 d5b540d34|lxd/clients_test.go|M +42/−0|TestRevocationCutsOnlyItsStreams|同  ≈ae07e67ee|回归入口|
|2636 215695e9c|lxd/daemon_streams_test.go|A +149/−0|TestClientRemoveCutsOpenStreams,TestStopDoesNotWaitForOpenStreams,TestShutdownBoundedByGrace|同  ≈692f6f3fe|回归入口|
|2637 50dc45675|lxd/service_linux_test.go|M +1/−0|TestProcdRecipeContents|改 017b10ac6 ≈3b33f6a3f|回归入口|
|2637 50dc45675|lxd/service_recipe_test.go|A +51/−0|TestDaemonHomeRecipe|同  ≈3b33f6a3f|回归入口|
|2638 c0c49bf35|lxd/admin_test.go|M +34/−0|TestAdminEnrollNameNorm|同  ≈0260fb79f|回归入口|
|2641 76c5fc82a|lxd/hostinfo_test.go|M +8/−1|TestHostCacheThrottles|同  ≈4fc35993b|回归入口|
|2644 75218977a|lxd/clientinfo_test.go|M +3/−0|TestClientInfoEmptySnapshotIsAMapNotNull|同  ≈ad6f3b67f|回归入口|
|2645 a05c1dbeb|lxd/tlsca_test.go|M +25/−0|TestServerIdentityHalfPairRecreated,TestServerIdentityHalfPairKeptForClients|同  ≈133d2fec8|回归入口|
|2647 820886c7f|lxd/service_darwin_test.go|M +5/−0|TestBuildPlist|同  ≈399e6265e|回归入口|
|2648 017b10ac6|lxd/close_deadline_test.go|M +10/−0|TestServiceStopCoversTheDeadline|同  ≈bacf32521|回归入口|
|2648 017b10ac6|lxd/service_linux_test.go|M +1/−0|TestProcdRecipeContents|同  ≈bacf32521|回归入口|
|2649 8819cf58d|lxd/update_lowspace_test.go|M +106/−6|TestLowSpaceStageIsNew,TestLowSpaceStageUntrustedRoot|同  ≈31effd5ee|回归入口|
|2649 8819cf58d|lxd/update_test.go|M +78/−0|TestUpdateDurableOrder,TestUpdateDiskFailureChangesNothing,TestCreateBinaryNotExecutable|改 b2e8b55b4 ≈31effd5ee|回归入口|
|2650 b2e8b55b4|lxd/update_test.go|M +56/−0|TestUpdateStateDir,TestUpdateWithoutStateRefuses|改 cddf0b5a0 ≈7a5944396|回归入口|
|2651 cddf0b5a0|lxd/update_test.go|M +57/−1|TestUpdateStaysInLine|改 2f026613b ≈31512df3f|回归入口|
|2652 9ff87acb7|lxd/hooks_test.go|M +37/−0|TestHooksStubsNameTheirReasons|改 df91395b7 ≈0713de918|回归入口|
|2653 df91395b7|lxd/commands_test.go|M +226/−3|TestTrustCommandOutcomeDir,TestCommandCleanupKeepsStrangers,TestCommandFiles,TestCommandRecordedBeforeStart,TestCommandPidReused…|改 59006682a ≈4ec7bb8eb|回归入口|
|2653 df91395b7|lxd/hooks_test.go|M +36/−0|TestTrustHookLogDir|同  ≈4ec7bb8eb|回归入口|
|2654 a87f468c9|lxd/dirs_unix_test.go|M +41/−0|TestTailscaleForeignStateDir|同  ≈0ae2b66ea|回归入口|
|2654 a87f468c9|protocol/tailscale/start_failure_lx_test.go|M +30/−0|TestStateDirectoryCheckFailsEndpointOnly_LX|改  ≈0ae2b66ea|回归入口|
|2655 2e1e8a369|lxd/corelog_test.go|M +13/−0|coreLogOutput|同  ≈dd9bb553f|回归入口|
|2657 2f026613b|lxd/update_test.go|M +12/−9|TestUpdateStaysInLine,TestUpdateLines|改 77f5cb80e ≈7ee2c850f|回归入口|
|2658 77f5cb80e|lxd/update_test.go|M +42/−1|TestUpdateServiceWithoutDaemonConfig|同  ≈1d146fb2d|回归入口|
|2663 048738da1|protocol/group/urltest_rr_coverage_lx_test.go|M +1/−1|TestRRCov_fillOnAlive|改  ≈99894e209|回归入口|
|2663 048738da1|protocol/group/urltest_rr_run_lx_test.go|M +1/−1|TestRRRun_noAnswerRestoresOnlyOwnErasure|同  ≈99894e209|回归入口|
|2663 048738da1|protocol/group/urltest_runs_gate_lx_test.go|A +360/−0|TestRuns_G1_balancerScheduledKeepsNestedHold,TestRuns_G1_balancerScheduledKeepsNestedQuarantine,TestRuns_G1_balancerNoAnswerKeepsNestedRecord,TestOrdered_F4_forcedConfirmsNestedWithProbe,TestCloseCancelsRunOnForeignContext…|改 d8b3f2c2c ≈99894e209|回归入口|
|2669 d8b3f2c2c|protocol/group/urltest_runs_gate_lx_test.go|M +32/−6|TestRuns_R5_closeStartsNoRunForTheWaiting,TestRuns_R5_closeStartsNoRun,TestRuns_N1_signalsOutOfOrder|改 70c151d91 ≈4e1e6e3e7|回归入口|
|2670 5d9a9b595|service/oomkiller/runtime_limit_lx_test.go|M +27/−0|TestRuntimeLimitResetDueForeignCondition|改  ≈9419bace3|回归入口|
|2671 e6a55c597|daemon/probe_context_live_lx_test.go|M +40/−2|Context,Send,TestLxURLTestOutboundCertificate|同  ≈75e931e05|回归入口|
|2671 e6a55c597|daemon/probe_context_lx_test.go|M +41/−0|TestLxProbeClock|同  ≈75e931e05|回归入口|
|2672 1d689f959|daemon/stream_stall_lx_test.go|A +87/−0|TestStalledClientFreesTheSlot_LX,TestGuardedStreamPanic_LX|改 1427c942b ≈c59985e6a|回归入口|
|2673 6de675a78|daemon/started_service_nq_lx_test.go|M +3/−0|TestStartNetworkQualityTest_ThroughRouter_LX|同  ≈eb2b99ce0|回归入口|
|2673 6de675a78|daemon/started_service_rule_hits_lx_test.go|M +32/−0|TestRuleHits_P8_ConnectionTestTrafficNotCounted_LX|改 0a5b62182 ≈eb2b99ce0|回归入口|
|2674 6b9189606|common/lxtrace/findings_lx_test.go|M +8/−8|TestFindingResolveCycle,TestFindingQUICRejected|同  ≈90ced2d38|回归入口|
|2674 6b9189606|daemon/conntest_route_rule_lx_test.go|A +67/−0|TestStartConnectionTest_RouteRule_LX|同  ≈90ced2d38|回归入口|
|2674 6b9189606|daemon/started_service_conntest_lx_test.go|M +3/−0|TestStartConnectionTest_ViaRouter_Reject_LX|改  ≈90ced2d38|回归入口|
|2674 6b9189606|daemon/started_service_stun_lx_test.go|M +3/−0|TestStartSTUNTest_RejectRule_LX|同  ≈90ced2d38|回归入口|
|2674 6b9189606|lx-test/conntest/conntest_e2e_lx_test.go|M +2/−1|TestConnectionTestAcceptance|同  ≈90ced2d38|回归入口|
|2677 f7f5f3666|cmd/sing-box/cmd_api_peers_lx_test.go|A +36/−0|TestAPIPeersEndpointTags,TestAPITailscalePeersEndpointFlag|同  ≈51c2a0653|回归入口|
|2679 ceed668a1|daemon/started_at_lx_test.go|A +34/−0|TestStartedAtAfterFailedReload|同  ≈5fed2d4fb|回归入口|
|2680 e0dee8a67|daemon/status_traffic_lx_test.go|A +87/−0|TestSubscribeStatusAcrossRestart_LX|同  ≈8ea32ec20|回归入口|
|2682 1427c942b|daemon/stream_stall_lx_test.go|M +13/−1|Send,TestStalledClientFreesTheSlot_LX|同  ≈112da52a9|回归入口|
|2684 5d9f4bdf1|protocol/wireguard/endpoint_idle_lx_test.go|M +50/−0|TestSuspendIfIdle_dialInFlight,TestSuspendIfIdle_racesDials|改  ≈e0f0b6615|回归入口|
|2684 5d9f4bdf1|protocol/wireguard/endpoint_toggle_lx_test.go|M +13/−0|TestSetEnabled_enableStartsIdleClock|改  ≈e0f0b6615|回归入口|
|2685 3ed10dfd8|protocol/wireguard/endpoint_quiesce_lx_test.go|M +2/−2|TestQuiesceForShutdown_setsClosingGate|改 |回归入口|
|2685 3ed10dfd8|transport/wireguard/endpoint_lazy_lx_test.go|M +1/−1|TestLazyEndpoint_bornTornDown|离 |回归入口|
|2685 3ed10dfd8|transport/wireguard/endpoint_pause_dispatch_lx_test.go|M +21/−91|TestPauseEventsLatestWins,TestPauseEventInvalidatedByShutdownStamp,TestCloseAndTeardownBumpPauseStamp,TestPauseEventAfterShutdownIsNoop|离 |回归入口|
|2685 3ed10dfd8|transport/wireguard/endpoint_quiesce_lx_test.go|M +7/−9|TestQuiesceForShutdownClosesSocket,udpPortHeldSure,TestQuiesceForShutdownNilDevice|离 |回归入口|
|2685 3ed10dfd8|transport/wireguard/endpoint_suspend_lx_test.go|M +34/−3|TestSuspendResumeUnderStateAccess|离 f0c704bb8|回归入口|
|2685 3ed10dfd8|transport/wireguard/endpoint_teardown_lx_test.go|M +40/−0|TestTeardownClosesEgressPool|离  ≈1205d67e3|回归入口|
|2686 f9e4d2012|lx-test/startclose/tools_endpoint_start_lx_test.go|M +47/−0|TestToolsEndpointStartThroughOutbound_LX|改  ≈744fa75f6|回归入口|
|2692 a4b543904|transport/trusttunnel/service_test.go|M +177/−1|NewConnection,NewPacketConnection,runEndToEnd,testStaleSession,testStaleSessionSlowDestination…|改 693e8c7b7 ≈f2ddd15f3|回归入口|
|2693 82a3500e8|transport/trusttunnel/auth_test.go|M +53/−1|TestAuthenticationFailureLog|改 9e5aa186e ≈7b8f01966|回归入口|
|2694 6fab042ce|protocol/trusttunnel/conntest_lx_test.go|M +41/−0|TestOutboundHandshakeSeenByConnTest|同  ≈74d3b04d3|回归入口|
|2694 6fab042ce|transport/trusttunnel/imports_test.go|A +37/−0|TestNoSingBoxImports|同  ≈74d3b04d3|回归入口|
|2696 3e55bc89d|protocol/vless/encryption/handshake_lx_test.go|A +298/−0|TestHandshake_LX|同  ≈a61c8ed4f|回归入口|
|2696 3e55bc89d|protocol/vless/lx_encryption_test.go|M +9/−1|TestParseClientEncryptionAccepts|同  ≈a61c8ed4f|回归入口|
|2700 693e8c7b7|transport/trusttunnel/service_quic_test.go|M +22/−0|TestAuthenticationRefusalClosesSession|同  ≈639b54ffb|回归入口|
|2700 693e8c7b7|transport/trusttunnel/service_test.go|M +161/−60|TestHealthCheckLateAnswer|改 b1debdc5b ≈639b54ffb|回归入口|
|2702 b1debdc5b|transport/trusttunnel/service_test.go|M +13/−2|echoRoundTrip,testResetWhileOpening|改 b0aea95f1 ≈a22aff1f7|回归入口|
|2703 b0aea95f1|transport/trusttunnel/service_test.go|M +2/−0|TestHealthCheckLateAnswer|改 8ae6f5e00 ≈c609fab7c|回归入口|
|2704 9e5aa186e|transport/trusttunnel/auth_test.go|M +6/−11|TestUserTable,WarnContext,ErrorContext,TestAuthenticationFailureLog|同  ≈b0fdbe95d|回归入口|
|2705 8ae6f5e00|transport/trusttunnel/service_test.go|M +59/−0|NewConnection,runEndToEnd,testStreamReset,testCloseWhileWriting|同  ≈23f340f90|回归入口|
|2716 2c57714e9|common/lxmtu/lxmtu_test.go|M +0/−119|TestAlignMap|改 db0d3d351|回归入口|
|2720 f0c704bb8|transport/wireguard/endpoint_suspend_lx_test.go|M +1/−1|down|离  ≈e40a85713|回归入口|
|2723 91c4a706a|transport/wireguard/endpoint_awg_mtu_lx_test.go|A +65/−0|TestNewEndpointAWGMTU|改  ≈37e7612ca|回归入口|
|2724 59006682a|lxd/commands_test.go|M +54/−0|TestCommandExitCodeOrder|同  ≈8dd1620c9|回归入口|
|2725 2a22d7201|protocol/group/urltest_rr_heal_lx_test.go|M +20/−0|enter,DialContext|同  ≈65ad6e660|回归入口|
|2725 2a22d7201|protocol/group/urltest_rr_round9_lx_test.go|M +24/−40|TestRR9_L3_poolIsTheGroupOneDead,TestRR9_L3_fiveGroupsCoreBound|同  ≈65ad6e660|回归入口|
|2726 7e7b9f9d6|transport/v2rayxhttp/breaker_test.go|M +3/−9|TestReadAfterLocalCloseIsErrClosed|同  ≈dbf9fa1ff|回归入口|
|2726 7e7b9f9d6|transport/v2rayxhttp/packetup_close_test.go|M +143/−59|TestPacketUpCloseReleasesReadBeforeTail,TestPacketUpCloseDownloadOutlivesTail,TestPacketUpCloseGrace,TestPacketUpCloseDeadTransport,TestPacketUpReadStream…|改 6fab8be33 ≈dbf9fa1ff|回归入口|
|2726 7e7b9f9d6|transport/v2rayxhttp/packetup_test.go|M +5/−5|TestPacketUpFailedPostFailsStream,TestPacketUpCloseWithHeldResponses|同  ≈dbf9fa1ff|回归入口|
|2727 6fab8be33|transport/v2rayxhttp/packetup_close_test.go|M +20/−0|TestPacketUpDownloadBoundAfterFailure|改 dbf49fedd ≈de7d7db07|回归入口|
|2728 dbf49fedd|transport/v2rayxhttp/packetup_close_test.go|M +1/−0|TestPacketUpCloseDownloadOutlivesTail|同  ≈2bfcbce45|回归入口|
|2731 474519739|common/lxmss/lxmss_test.go|A +155/−0|TestValues,TestLowerIPv6,TestLowerIPv6Checksum,TestLowerIPv6Unchanged|同  ≈272dff826|回归入口|
|2732 66e5ea487|protocol/masque/narrow_path_lx_test.go|A +382/−0|TestNarrowPathTunnel,TestNarrowPathStandardProfile,TestNarrowPathHTTP2,TestPathWidth|离 |回归入口|
|2745 db0d3d351|common/lxmtu/awg_default_test.go|A +48/−0|TestResolverAWGDefaultMTU|改  ≈ee183d97d|回归入口|
|2745 db0d3d351|common/lxmtu/lxmtu_test.go|M +2/−2|TestTable,TestResolverFloor|改 b84217b82|回归入口|
|2746 b84217b82|box_lx_mtu_test.go|M +70/−10|TestMTUAlignChromeParrotDoesNotFit|改 |回归入口|
|2746 b84217b82|common/lxmtu/lxmtu_test.go|M +1/−0|hy2|改  ≈7522d773e|回归入口|
|2746 b84217b82|common/lxmtu/parrot_test.go|A +176/−0|TestResolverChromeParrotFits,TestResolverChromeParrotDoesNotFit,TestResolverChromeParrotUntouched,TestChromeParrotPacketSizeMatchesLibrary|改 d22cc4f74 ≈7522d773e|回归入口|
|2748 200ff5197|common/lxmtu/obfs_test.go|A +102/−0|TestResolverObfs,TestObfsOverheadMatchesLibrary|改  ≈da8bed2b4|回归入口|
|2748 200ff5197|common/lxmtu/obfs_wire_test.go|A +56/−0|TestResolverObfsCeiling|改 |回归入口|
|2750 d22cc4f74|common/lxmtu/parrot_test.go|M +30/−1|TestResolverChromeParrotReplacesExplicitSize|同  ≈5a2174f39|回归入口|
|2752 840f8443c|box_lx_detour_test.go|M +3/−2|TestPrePassТ14RewriteThenAlign|改  ≈a9aa6ab78|回归入口|
|2754 2d6273d73|route/fast_fail_lx_test.go|M +0/−1|LookupECHPublicName|改 |回归入口|
|2754 2d6273d73|test/go.mod|M +7/−7|v0.7.2-0.202 → v0.2.9-0.202 → v0.2.2-0.202 → v0.7.2-0.202 → v0.2.9-0.202 → v0.2.2-0.202 → indirect → indirect → indirect → indirect → indirect → indirect → indirect → indirect|改 |回归入口|
|2754 2d6273d73|test/go.sum|M +14/−14||改 |回归入口|
|2754 2d6273d73|transport/wireguard/endpoint_close_race_lx_test.go|M +1/−1|TestCloseRace_deviceAndAllowedIPsAgainstTeardown|离 |回归入口|
|2756 70c151d91|protocol/group/fake_clock_lx_test.go|A +88/−0|onFakeClock,add,take,fakeProbeConn|同  ≈2c68ec722|回归入口|
|2756 70c151d91|protocol/group/urltest_hold_lx_test.go|M +28/−16|TestHold_coldStart,TestHold_coldStart,TestHold_holdProbesOnlyCurrent,TestHold_holdProbesOnlyCurrent,TestHold_moveOnProbeFailure…|改 397677713 ≈2c68ec722|回归入口|
|2756 70c151d91|protocol/group/urltest_last_check_time_lx_test.go|M +8/−0|testLastCheckTime_scheduledRunSetsItSkippedTickDoesNot,TestLastCheckTime_scheduledRunSetsItSkippedTickDoesNot,testLastCheckTime_holdCountsTheCheckOfTheHeldNode|同  ≈2c68ec722|回归入口|
|2756 70c151d91|protocol/group/urltest_ordered_lx_test.go|M +82/−2|TestHold_H4_slowNodeIsKept,TestHold_H4_slowNodeIsKept,TestOrdered_F6_slowCurrentStays,TestOrdered_F6_slowCurrentStays|改  ≈2c68ec722|回归入口|
|2756 70c151d91|protocol/group/urltest_penalty_lx_test.go|M +1/−1|AttachConnection|同  ≈2c68ec722|回归入口|
|2756 70c151d91|protocol/group/urltest_recheck_lx_test.go|A +545/−0|TestRecheck_K2_fastestMovesToMemberThatCameUp,TestRecheck_K4_threeRechecksThenTheNextRun,TestRecheck_K4_ordinaryDeathEndsTheSeries,TestRecheck_K1_onlyRefusalOfTunnelNotUp,TestRecheck_K1_memberBehindTunnelNode…|同 257ed2729|回归入口|
|2756 70c151d91|protocol/group/urltest_runs_gate_lx_test.go|M +30/−1|TestRuns_N1_oneSignalConverges,TestRuns_N1_oneSignalConverges|同  ≈2c68ec722|回归入口|
|2756 70c151d91|protocol/group/urltest_runs_lx_test.go|M +31/−5|TestRuns_R3_forcedResultReused,TestRuns_R3_forcedResultReused,TestRuns_R1_forcedJoinsForced,TestRuns_R1_forcedJoinsForced,TestRuns_R5_waitEndsWithRequest…|同  ≈2c68ec722|回归入口|
|2756 70c151d91|protocol/group/urltest_switch_log_lx_test.go|M +6/−2|TestSwitchLog_endOfRun,TestSwitchLog_endOfRun,TestSwitchLog_afterComplaint,TestSwitchLog_afterComplaint|同  ≈2c68ec722|回归入口|
|2756 70c151d91|protocol/group/urltest_tick_lx_test.go|M +20/−4|TestTick_manualRunStaysFresh,TestTick_manualRunStaysFresh,TestTick_windowCappedAtInterval,TestTick_windowCappedAtInterval,TestTick_quietPauseAfterLongRun…|同  ≈2c68ec722|回归入口|
|2756 70c151d91|protocol/group/urltest_urgent_lx_test.go|M +75/−22|TestUrgent_S9_coldStart,TestUrgent_S9_coldStart,TestUrgent_S9_fastestOfAnswered,TestUrgent_S9_fastestOfAnswered,TestUrgent_H5_holdForcedRun…|同  ≈2c68ec722|回归入口|
|2757 378d4b2ac|common/lxready/wait_test.go|A +190/−0|TestWindowLength,TestWindowWaitsForTunnel,TestWindowIsShared,TestWindowReopensAfterReady,TestWindowTerminalError…|同 |回归入口|
|2757 378d4b2ac|protocol/openconnect/ready_wait_lx_test.go|A +126/−0|TestReadyWaitStart,TestReadyWaitWindow,TestReadyWaitClose,TestReadyWaitBeforeStart|改 |回归入口|
|2757 378d4b2ac|protocol/openconnect/tools_ready_lx_test.go|M +4/−3|toolsReadyDial|改 |回归入口|
|2757 378d4b2ac|protocol/openvpn/ready_wait_lx_test.go|A +126/−0|TestReadyWaitStart,TestReadyWaitWindow,TestReadyWaitClose,TestReadyWaitBeforeStart|改 |回归入口|
|2757 378d4b2ac|protocol/openvpn/tools_ready_lx_test.go|M +4/−3|toolsReadyDial|改 |回归入口|
|2758 80afa1748|protocol/masque/warp_refusal_lx_test.go|A +390/−0|TestWARPRefusedOverH3,TestWARPRefusedOverH2,TestWARPRefusedOverH2AfterSilentH3,TestWARPRefusedOverLateH3,TestWARPOtherAnswerFallsBackToH2…|改 |回归入口|
|2760 257ed2729|protocol/group/urltest_recheck_lx_test.go|M +1/−1|testRecheck_K6_networkChangeEndsTheSeries|改 |回归入口|
|2762 8251fcc84|common/lxdatagram/batch_linux_test.go|M +45/−0|TestBatchReadsKeepsDialerCounters|同 41e9c7cc0 ≈41e9c7cc0|回归入口|
|2765 3360f89ed|transport/wireguard/link_lx_test.go|M +83/−0|TestSilentWithoutTraffic|改 41e9c7cc0 ≈41e9c7cc0|回归入口|
|2768 0a5b62182|daemon/started_service_rule_hits_lx_test.go|M +3/−0|TestRuleHits_P8_TrafficPerRule_LX|改 41e9c7cc0 ≈41e9c7cc0|回归入口|
|2772 41e9c7cc0|common/lxdatagram/batch_linux_test.go|M +45/−0|TestBatchReadsKeepsDialerCounters|同  ≈8251fcc84|回归入口|
|2772 41e9c7cc0|daemon/started_service_rule_hits_lx_test.go|M +3/−0|TestRuleHits_P8_TrafficPerRule_LX|改 1970250ad ≈0a5b62182|回归入口|
|2772 41e9c7cc0|transport/wireguard/link_lx_test.go|M +83/−0|TestSilentWithoutTraffic|改 affbf9a1f ≈3360f89ed|回归入口|
|2773 044368649|protocol/masque/handshake_detour_verify_lx_test.go|M +97/−115|TestPathWatchVerdict,TestPathWatch,TestHandshakeDetourVerifyDoubt|改 b3a11b646|回归入口|
|2775 b3a11b646|protocol/masque/handshake_detour_verify_lx_test.go|M +84/−52|TestHandshakeDetourVerifySilentLine|改 3b6c36159|回归入口|
|2778 740a69aa5|transport/masque/tunnel_version_lx_test.go|M +13/−2|startVersionServer|同 2f20e1d79 ≈2f20e1d79|回归入口|
|2779 d5f1c3327|protocol/masque/handshake_detour_large_lx_test.go|A +298/−0|TestHandshakeDetourLargeAcknowledged,TestHandshakeDetourLargeMoveFails,TestMovableConnLargeCarried|改 2f20e1d79 ≈2f20e1d79|回归入口|
|2779 d5f1c3327|protocol/masque/handshake_detour_lx_test.go|M +5/−2|startDetourServer,serveTunnel|改 2f20e1d79|回归入口|
|2779 d5f1c3327|protocol/masque/handshake_detour_narrow_lx_test.go|M +0/−49|TestMovableConnLargeCarried|同 2f20e1d79 ≈2f20e1d79|回归入口|
|2781 2f20e1d79|protocol/masque/handshake_detour_large_lx_test.go|A +298/−0|TestHandshakeDetourLargeAcknowledged,TestHandshakeDetourLargeMoveFails,TestMovableConnLargeCarried|改 3b6c36159 ≈d5f1c3327|回归入口|
|2781 2f20e1d79|protocol/masque/handshake_detour_lx_test.go|M +6/−3|startDetourServer,serveTunnel|改 3b6c36159|回归入口|
|2781 2f20e1d79|protocol/masque/handshake_detour_narrow_lx_test.go|M +0/−49|TestMovableConnLargeCarried|同  ≈d5f1c3327|回归入口|
|2781 2f20e1d79|transport/masque/tunnel_version_lx_test.go|M +13/−2|startVersionServer|同  ≈740a69aa5|回归入口|
|2782 397677713|protocol/group/urltest_hold_lx_test.go|M +3/−1|testHold_H7_newHeldSilentEscalates|同 599dadd0f ≈599dadd0f|回归入口|
|2783 599dadd0f|protocol/group/urltest_hold_lx_test.go|M +3/−1|testHold_H7_newHeldSilentEscalates|同  ≈397677713|回归入口|
|2784 3b6c36159|protocol/masque/handshake_detour_large_lx_test.go|M +22/−14|probe,acked,TestHandshakeDetourLargeAcknowledged,TestMovableConnLargeCarried|改 9f999713c|回归入口|
|2784 3b6c36159|protocol/masque/handshake_detour_lx_test.go|M +1/−0||改 e1b6025a6|回归入口|
|2784 3b6c36159|protocol/masque/handshake_detour_verify_lx_test.go|M +72/−6|TestProveAddressSilence|改 e1b6025a6|回归入口|
|2785 4ea5bbb05|protocol/wireguard/network_return_lx_test.go|A +147/−0|TestNetworkReturn|改 b0edd8ce7|回归入口|
|2786 b0edd8ce7|protocol/wireguard/network_return_lx_test.go|M +189/−83|TestReboundSocketKeepsSession,TestInterfaceUpdateDuringHandshake|改 ae829f1c1|回归入口|
|2787 ae829f1c1|protocol/wireguard/network_return_lx_test.go|M +14/−5|count,ListenPacket,newReturnStand|改 c58933457|回归入口|
|2788 c58933457|protocol/wireguard/network_return_lx_test.go|A +262/−0|TestNetworkReturn,TestReboundSocketKeepsSession,TestInterfaceUpdateDuringHandshake|改 b6798473a|回归入口|
|2790 b6798473a|protocol/wireguard/network_return_lx_test.go|M +30/−7|TestDialAheadOfLink|改 0623eb7be|回归入口|
|2791 13cb052cb|cmd/sing-box/deprecated_lxd_lx_test.go|A +37/−0|TestLxdDeprecatedOnlyWarns|同 |回归入口|
|2792 3fd4cce2a|lxd/datadir_windows_test.go|A +62/−0|TestPrepareDataDirFirstRunOwner|同 |回归入口|
|2793 e1b6025a6|option/masque_client_lx_test.go|M +10/−1|TestHandshakeDetourServer6|同 390f16c9a ≈390f16c9a|回归入口|
|2793 e1b6025a6|protocol/masque/handshake_detour_lx_test.go|M +91/−33|detourCertificate,startDetourServerOn,startDetourServer,serveCarrier,readUDP…|改 db04c1a3c|回归入口|
|2793 e1b6025a6|protocol/masque/handshake_detour_server6_lx_test.go|A +121/−0|TestHandshakeDetourServer6,TestHandshakeDetourServer6Unverified,TestHandshakeDetourServer6NarrowLine,TestHandshakeDetourServer6NoAddress,TestUDP6Packet|改 9f999713c|回归入口|
|2793 e1b6025a6|protocol/masque/handshake_detour_verify_lx_test.go|M +1/−1|TestPathQuestionRenew|同 390f16c9a ≈390f16c9a|回归入口|
|2794 db04c1a3c|dns/lookup_empty_lx_test.go|A +40/−0|TestLookupEmptyResult_LX|同 390f16c9a ≈390f16c9a|回归入口|
|2794 db04c1a3c|protocol/masque/handshake_detour_lx_test.go|M +24/−8|TestHandshakeDetourDomainServer,TestHandshakeDetourResolve|改 9f999713c|回归入口|
|2795 deca46491|transport/masque/client_around_open_lx_test.go|M +18/−0|TestAroundOpenPauseUnseen|同 390f16c9a ≈390f16c9a|回归入口|
|2796 9f999713c|protocol/masque/handshake_detour_large_lx_test.go|M +18/−0|newLargeCarrier,TestMovableConnLargeCarried|同 390f16c9a ≈390f16c9a|回归入口|
|2796 9f999713c|protocol/masque/handshake_detour_lx_test.go|M +12/−0|serveTunnel,serve|改 390f16c9a|回归入口|
|2796 9f999713c|protocol/masque/handshake_detour_server6_lx_test.go|M +33/−0|TestHandshakeDetourServer6LargeFirst,TestHandshakeDetourServer6HelperRefuses|改 390f16c9a|回归入口|
|2797 390f16c9a|dns/lookup_empty_lx_test.go|A +40/−0|TestLookupEmptyResult_LX|同  ≈db04c1a3c|回归入口|
|2797 390f16c9a|option/masque_client_lx_test.go|M +10/−1|TestHandshakeDetourServer6|同  ≈e1b6025a6|回归入口|
|2797 390f16c9a|protocol/masque/handshake_detour_large_lx_test.go|M +18/−0|newLargeCarrier,TestMovableConnLargeCarried|同  ≈9f999713c|回归入口|
|2797 390f16c9a|protocol/masque/handshake_detour_lx_test.go|M +120/−34|detourCertificate,startDetourServerOn,startDetourServer,serveCarrier,readUDP…|改 2397ddbdc|回归入口|
|2797 390f16c9a|protocol/masque/handshake_detour_server6_lx_test.go|A +154/−0|TestHandshakeDetourServer6,TestHandshakeDetourServer6Unverified,TestHandshakeDetourServer6NarrowLine,TestHandshakeDetourServer6LargeFirst,TestHandshakeDetourServer6HelperRefuses…|改 2397ddbdc|回归入口|
|2797 390f16c9a|protocol/masque/handshake_detour_verify_lx_test.go|M +1/−1|TestPathQuestionRenew|同  ≈e1b6025a6|回归入口|
|2797 390f16c9a|transport/masque/client_around_open_lx_test.go|M +18/−0|TestAroundOpenPauseUnseen|同  ≈deca46491|回归入口|
|2798 2397ddbdc|protocol/masque/handshake_detour_lx_test.go|M +9/−2|DialContext,count,Read|改 604c35bee|回归入口|
|2798 2397ddbdc|protocol/masque/handshake_detour_server6_lx_test.go|M +69/−15|TestHandshakeDetourServer6SilentMove,TestPathWatchWentSilent,TestHandshakeDetourServer6LargeFirst,TestHandshakeDetourLargeFirst|改 10e971e68|回归入口|
|2799 0623eb7be|protocol/wireguard/network_return_lx_test.go|M +45/−2|TestReturnOpensSocketOnce|改 affbf9a1f|回归入口|
|2800 affbf9a1f|protocol/wireguard/network_return_lx_test.go|M +28/−2|TestInterfaceChangeSilentServer|改 a2f879b96|回归入口|
|2800 affbf9a1f|transport/wireguard/link_lx_test.go|M +8/−2|TestRebindIfSessionStale,TestWarpRefusalStartsHandshake|同 a2f879b96 ≈f9ed69f2c|回归入口|
|2801 a2f879b96|protocol/wireguard/network_return_lx_test.go|M +73/−4|TestReturnOpensSocketOnce,TestInterfaceChangeSilentServer|改 f9ed69f2c ≈f9ed69f2c|回归入口|
|2801 a2f879b96|transport/wireguard/link_lx_test.go|M +8/−2|TestRebindIfSessionStale,TestWarpRefusalStartsHandshake|同 f9ed69f2c ≈f9ed69f2c|回归入口|
|2802 f9ed69f2c|protocol/wireguard/network_return_lx_test.go|M +73/−4|TestReturnOpensSocketOnce,TestInterfaceChangeSilentServer|改 a4576f599 ≈a2f879b96|回归入口|
|2802 f9ed69f2c|transport/wireguard/link_lx_test.go|M +8/−2|TestRebindIfSessionStale,TestWarpRefusalStartsHandshake|同  ≈a2f879b96|回归入口|
|2803 10e971e68|protocol/masque/handshake_detour_server6_lx_test.go|M +27/−24|TestHandshakeDetourLargeFirst,TestHandshakeDetourServer6LargeFirst|同 |回归入口|
|2806 604c35bee|protocol/masque/handshake_detour_lx_test.go|M +2/−1|requireFailed|改 4f7934930|回归入口|
|2811 a4576f599|protocol/wireguard/network_return_lx_test.go|M +33/−14|settle,TestNetworkReturn,TestDialAheadOfLink,TestReturnOpensSocketOnce|改 bb520e7b3 ≈bb520e7b3|回归入口|
|2812 bb520e7b3|protocol/wireguard/network_return_lx_test.go|M +33/−14|settle,TestNetworkReturn,TestDialAheadOfLink,TestReturnOpensSocketOnce|改 3adc95969 ≈a4576f599|回归入口|
|2813 e902664a1|transport/wireguard/awg_counter_lx_test.go|A +99/−0|TestAWGCounterOnTheWire,TestAWGCounterConcurrent,TestAWGCounterTemplate|同 1eedf331d ≈1eedf331d|回归入口|
|2814 1eedf331d|transport/wireguard/awg_counter_lx_test.go|A +99/−0|TestAWGCounterOnTheWire,TestAWGCounterConcurrent,TestAWGCounterTemplate|同  ≈e902664a1|回归入口|
|2815 3adc95969|protocol/wireguard/network_return_lx_test.go|M +41/−0|TestSameInterfaceUpdate|同 |回归入口|
|2818 4c49b0ad0|daemon/started_service_match_route_lx_stub_test.go|A +18/−0|TestMatchRouteStub_LX|同 |回归入口|
|2818 4c49b0ad0|daemon/started_service_match_route_lx_test.go|A +465/−0|TestMatchRoute_LX,TestMatchRoute_Example_LX,TestMatchRoute_SelectorFollowsChoice_LX,TestMatchRoute_InvalidRequest_LX,TestMatchRouteTarget_LX…|同 |回归入口|
|2818 4c49b0ad0|experimental/libbox/command_client_match_route_lx_test.go|A +84/−0|TestCommandClientMatchRoute_LX|同 |回归入口|
|2818 4c49b0ad0|route/rule/rule_match_route_lx_test.go|A +198/−0|TestMatchedRuleSetLx,TestUnknownRuleAgreesLx,TestNotEvaluatedLx|同 |回归入口|
|2824 d0d6e4086|daemon/conntest_appdns_lx_test.go|M +72/−4|TestStartConnectionTest_AppDNSRootCause_LX|同 |回归入口|
|2825 0940c3b5c|common/lxtrace/trace_lx_test.go|M +67/−0|TestRootCauseAppDNSAnswered|同 |回归入口|
|2831 4f7934930|protocol/masque/handshake_detour_lx_test.go|M +3/−1|serve|同 |回归入口|
|2832 1970250ad|daemon/started_service_rule_hits_lx_test.go|M +10/−2|TestRuleHits_P8_ConnectionTestTrafficNotCounted_LX|同 |回归入口|
