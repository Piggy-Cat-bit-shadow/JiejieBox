# 固定源码主机证据

R6 4d1fa5123c 的干净归档副本。WSL Ubuntu 24.04 / Go 1.27.4 linux/amd64。原始用例或只在隔离副本添加的本地测试。前四项用 -race；启动规模及保留观测无 race，避免 instrumentation 污染时间。测试标签与下文对应。测试结果不外推到设备。

|证据|宿主结果|
|---|---|
|R6 原有定向用例|14 PASS，含 DNS、WS、引用、XHTTP、WG、TrustTunnel、MASQUE、Scope|
|XHTTP 局部 fixture 三轮|三模式普通 Close 的迟到体关闭计数未达验收；XMUX 局部槽位未达验收，期限正控通过|
|其余 SPEC 定向回归|缓存持久性 3 项、Clash delay 2 项、实例身份 1 项 PASS|
|状态跨实例替换|3/3 未达非负流量判据|
|启动规模|15 轮，3 个既有根启动用例通过；轻型节点模型|
|启动后保留|8 轮，独立函数退出、静置、两次 GC，goroutine 稳定为 2|

前一窗口的 cf47e89a87 / fdc5131242 三轮 XHTTP 日志曾读回同样失败，但临时 /tmp 日志已回收。本轮以固定 R6 的独立复跑日志作为耐久证据。

## r6b.log

原日志 SHA256 8a8603078c11b53ba6abb78d4bcf589d778e2f4a0e9d7d88acb6eeba4e828b03（UTF-8 文本），下方为筛选后的回执。

~~~text
--- PASS: TestM03FreshOldWriteAfterReset (0.00s)
--- PASS: TestM03R4CanceledFirstCollectorKeepsCreatedClaim (0.00s)
PASS
ok  	github.com/sagernet/sing-box/dns/transport	1.085s
--- PASS: TestM07R4PeerCloseHeaderStallBoundedByLocalClose (0.02s)
PASS
ok  	github.com/sagernet/sing-box/transport/v2raywebsocket	1.067s
--- PASS: TestHeaderStall (0.00s)
    --- PASS: TestHeaderStall/client/late (0.00s)
    --- PASS: TestHeaderStall/client/armFailure (0.00s)
    --- PASS: TestHeaderStall/client/early (0.00s)
    --- PASS: TestHeaderStall/client/interruptFailure (0.00s)
    --- PASS: TestHeaderStall/server/late (0.00s)
    --- PASS: TestHeaderStall/server/armFailure (0.00s)
    --- PASS: TestHeaderStall/server/early (0.00s)
    --- PASS: TestHeaderStall/server/interruptFailure (0.00s)
PASS
ok  	github.com/sagernet/sing-box/transport/v2raywebsocket/r5probe	1.045s
--- PASS: TestBackoffGatesOnlyEmptyPool (0.00s)
--- PASS: TestRound26LateBodyAfterExpiredDeadlineReleasesOnce (0.00s)
    --- PASS: TestRound26LateBodyAfterExpiredDeadlineReleasesOnce/stream-one (0.00s)
    --- PASS: TestRound26LateBodyAfterExpiredDeadlineReleasesOnce/stream-up (0.00s)
    --- PASS: TestRound26LateBodyAfterExpiredDeadlineReleasesOnce/packet-up (0.00s)
PASS
ok  	github.com/sagernet/sing-box/transport/v2rayxhttp	1.062s
--- PASS: TestHalfCloseDetectionBoundMatchesTheConstants (0.00s)
--- PASS: TestPauseDuringInitialPassIsNotLost (0.00s)
PASS
ok  	github.com/sagernet/sing-box/route	1.111s
--- PASS: TestScopeCloseDoesNotWaitForAnInFlightStart (0.00s)
PASS
ok  	github.com/sagernet/sing-box/adapter	1.049s
--- PASS: TestP11SuspendDuringSettleDoesNotRebind (0.25s)
PASS
ok  	github.com/sagernet/sing-box/transport/wireguard	1.307s
--- PASS: TestEstablishedHTTP3StreamResetKeepsCarrierAndRecovery (0.00s)
--- PASS: TestFallbackOldFailureAfterResetCannotCordonTheNewNetwork (0.00s)
PASS
ok  	github.com/sagernet/sing-box/transport/trusttunnel	1.069s
--- PASS: TestTheOldCONNECTIPInnerFlowIsReleasedWhenItsSessionRetires (0.09s)
--- PASS: TestOnDemandEndpointRecoversWhenFirstSetupNeverGetsAnAddress (16.20s)
PASS
ok  	github.com/sagernet/sing-box/protocol/masque	17.342s
~~~

## survey-xhttp.log

原日志 SHA256 e34450bd36e5d8ad30c975432214db56ec149769c511332d294ebb836df0f97d（UTF-8 文本），下方为筛选后的回执。

~~~text
--- PASS: TestBackoffGatesOnlyEmptyPool (0.00s)
--- PASS: TestRound26LateBodyAfterExpiredDeadlineReleasesOnce (0.00s)
    --- PASS: TestRound26LateBodyAfterExpiredDeadlineReleasesOnce/stream-one (0.00s)
    --- PASS: TestRound26LateBodyAfterExpiredDeadlineReleasesOnce/stream-up (0.00s)
    --- PASS: TestRound26LateBodyAfterExpiredDeadlineReleasesOnce/packet-up (0.00s)
    survey_test.go:20: late body Close=0, openUsage=0, want 1 and 0
    survey_test.go:20: late body Close=0, openUsage=0, want 1 and 0
    survey_test.go:20: late body Close=0, openUsage=0, want 1 and 0
--- FAIL: TestSurveyLateBodyAfterClose (0.00s)
    --- FAIL: TestSurveyLateBodyAfterClose/stream-one (0.00s)
    --- FAIL: TestSurveyLateBodyAfterClose/stream-up (0.00s)
    --- FAIL: TestSurveyLateBodyAfterClose/packet-up (0.00s)
    survey_test.go:38: selected one client twice before either reservation, openUsage=2 limit=1
--- FAIL: TestSurveyXMUXHandout (0.00s)
--- PASS: TestBackoffGatesOnlyEmptyPool (0.00s)
--- PASS: TestRound26LateBodyAfterExpiredDeadlineReleasesOnce (0.00s)
    --- PASS: TestRound26LateBodyAfterExpiredDeadlineReleasesOnce/stream-one (0.00s)
    --- PASS: TestRound26LateBodyAfterExpiredDeadlineReleasesOnce/stream-up (0.00s)
    --- PASS: TestRound26LateBodyAfterExpiredDeadlineReleasesOnce/packet-up (0.00s)
    survey_test.go:20: late body Close=0, openUsage=0, want 1 and 0
    survey_test.go:20: late body Close=0, openUsage=0, want 1 and 0
    survey_test.go:20: late body Close=0, openUsage=0, want 1 and 0
--- FAIL: TestSurveyLateBodyAfterClose (0.00s)
    --- FAIL: TestSurveyLateBodyAfterClose/stream-one (0.00s)
    --- FAIL: TestSurveyLateBodyAfterClose/stream-up (0.00s)
    --- FAIL: TestSurveyLateBodyAfterClose/packet-up (0.00s)
    survey_test.go:38: selected one client twice before either reservation, openUsage=2 limit=1
--- FAIL: TestSurveyXMUXHandout (0.00s)
--- PASS: TestBackoffGatesOnlyEmptyPool (0.00s)
--- PASS: TestRound26LateBodyAfterExpiredDeadlineReleasesOnce (0.00s)
    --- PASS: TestRound26LateBodyAfterExpiredDeadlineReleasesOnce/stream-one (0.00s)
    --- PASS: TestRound26LateBodyAfterExpiredDeadlineReleasesOnce/stream-up (0.00s)
    --- PASS: TestRound26LateBodyAfterExpiredDeadlineReleasesOnce/packet-up (0.00s)
    survey_test.go:20: late body Close=0, openUsage=0, want 1 and 0
    survey_test.go:20: late body Close=0, openUsage=0, want 1 and 0
    survey_test.go:20: late body Close=0, openUsage=0, want 1 and 0
--- FAIL: TestSurveyLateBodyAfterClose (0.00s)
    --- FAIL: TestSurveyLateBodyAfterClose/stream-one (0.00s)
    --- FAIL: TestSurveyLateBodyAfterClose/stream-up (0.00s)
    --- FAIL: TestSurveyLateBodyAfterClose/packet-up (0.00s)
    survey_test.go:38: selected one client twice before either reservation, openUsage=2 limit=1
--- FAIL: TestSurveyXMUXHandout (0.00s)
FAIL
FAIL	github.com/sagernet/sing-box/transport/v2rayxhttp	0.052s
FAIL
~~~

## specs-focused.log

原日志 SHA256 4b9b8dde57d20fa42bb760f92906d41628ddba4ca9725d927ba292ab8e9cfda4（UTF-8 文本），下方为筛选后的回执。

~~~text
--- PASS: TestFakeIPSaveMetadataReportsAFailedFlush (0.11s)
--- PASS: TestAFailedWriteKeepsTheBatchForTheNextFlush (0.29s)
--- PASS: TestAFailedFlushRetainsTheFakeIPMapping (0.23s)
PASS
ok  	github.com/sagernet/sing-box/experimental/cachefile	1.705s
--- PASS: TestClashDelayInheritsTheServerContext (0.02s)
--- PASS: TestClashDelayIsCancelledWithTheRequest (0.10s)
PASS
ok  	github.com/sagernet/sing-box/experimental/clashapi	1.146s
--- PASS: TestARestartRequestNamesTheNewInstance (0.07s)
PASS
ok  	github.com/sagernet/sing-box/daemon	1.107s
~~~

## survey-status.log

原日志 SHA256 33307bd4edc9630b96a93aa6a88d6fd45d09d77488071ff817836221fc276b36（UTF-8 文本），下方为筛选后的回执。

~~~text
    status_survey_test.go:97: new instance produced negative traffic delta: -6/0
--- FAIL: TestSurveyStatusAcrossInstanceReplacement (0.01s)
    status_survey_test.go:97: new instance produced negative traffic delta: -6/0
--- FAIL: TestSurveyStatusAcrossInstanceReplacement (0.01s)
    status_survey_test.go:97: new instance produced negative traffic delta: -6/0
--- FAIL: TestSurveyStatusAcrossInstanceReplacement (0.01s)
FAIL
FAIL	github.com/sagernet/sing-box/daemon	0.071s
FAIL
~~~

## survey-startup.log

原日志 SHA256 190697c5f60b1db991788c71bcd73fa3cfda423b7915938ea884d8fa5d0989ea（UTF-8 文本），下方为筛选后的回执。

~~~text
--- PASS: TestCrossKindDNSCycleIsRefusedAtStartup (0.00s)
    --- PASS: TestCrossKindDNSCycleIsRefusedAtStartup/dns-through-outbound-back-to-dns (0.00s)
    --- PASS: TestCrossKindDNSCycleIsRefusedAtStartup/cycle-through-a-selector-member (0.00s)
--- PASS: TestLocalProviderOverrideDetourCycleIsRefusedAtStartup (0.01s)
--- PASS: TestTheReportedUDPCapabilityShapeStartsWithAWarning (0.01s)
    startup_survey_test.go:64: n=1 round=0 decode=91.513µs new=153.572µs start=6.000443ms close=202.379µs totalAlloc=312856 startedHeapDelta=104384 afterGCHeapDelta=34976 startedGoroutinesDelta=7 closedGoroutinesDelta=0
    startup_survey_test.go:64: n=1 round=1 decode=111.818µs new=131.933µs start=5.348789ms close=199.519µs totalAlloc=308752 startedHeapDelta=59248 afterGCHeapDelta=-10160 startedGoroutinesDelta=7 closedGoroutinesDelta=0
    startup_survey_test.go:64: n=1 round=2 decode=103.43µs new=120.684µs start=4.650329ms close=252.33µs totalAlloc=306944 startedHeapDelta=151832 afterGCHeapDelta=82120 startedGoroutinesDelta=7 closedGoroutinesDelta=0
    startup_survey_test.go:64: n=1 round=3 decode=133.458µs new=184.171µs start=5.390066ms close=381.689µs totalAlloc=308608 startedHeapDelta=153464 afterGCHeapDelta=83576 startedGoroutinesDelta=7 closedGoroutinesDelta=0
    startup_survey_test.go:64: n=1 round=4 decode=122.019µs new=129.644µs start=5.844775ms close=273.206µs totalAlloc=309424 startedHeapDelta=154312 afterGCHeapDelta=84920 startedGoroutinesDelta=7 closedGoroutinesDelta=0
    startup_survey_test.go:64: n=100 round=0 decode=1.128289ms new=857.465µs start=8.697239ms close=795.312µs totalAlloc=1935488 startedHeapDelta=680160 afterGCHeapDelta=471064 startedGoroutinesDelta=7 closedGoroutinesDelta=0
    startup_survey_test.go:64: n=100 round=1 decode=1.330667ms new=793.501µs start=8.687421ms close=475.014µs totalAlloc=1912560 startedHeapDelta=667464 afterGCHeapDelta=454936 startedGoroutinesDelta=7 closedGoroutinesDelta=0
    startup_survey_test.go:64: n=100 round=2 decode=1.228095ms new=1.001886ms start=6.900996ms close=499.608µs totalAlloc=1904256 startedHeapDelta=659624 afterGCHeapDelta=445528 startedGoroutinesDelta=7 closedGoroutinesDelta=0
    startup_survey_test.go:64: n=100 round=3 decode=1.047261ms new=946.214µs start=9.412763ms close=831.25µs totalAlloc=1925624 startedHeapDelta=680240 afterGCHeapDelta=464816 startedGoroutinesDelta=7 closedGoroutinesDelta=0
    startup_survey_test.go:64: n=100 round=4 decode=1.03239ms new=874.338µs start=7.752551ms close=578.634µs totalAlloc=1912736 startedHeapDelta=668152 afterGCHeapDelta=454440 startedGoroutinesDelta=7 closedGoroutinesDelta=0
    startup_survey_test.go:64: n=1000 round=0 decode=13.679402ms new=17.414975ms start=20.827962ms close=3.241685ms totalAlloc=24985016 startedHeapDelta=5379712 afterGCHeapDelta=3701904 startedGoroutinesDelta=7 closedGoroutinesDelta=0
    startup_survey_test.go:64: n=1000 round=1 decode=9.292556ms new=15.847229ms start=20.670673ms close=3.190017ms totalAlloc=24873592 startedHeapDelta=5330264 afterGCHeapDelta=3657784 startedGoroutinesDelta=7 closedGoroutinesDelta=0
    startup_survey_test.go:64: n=1000 round=2 decode=10.243536ms new=17.160834ms start=19.820262ms close=3.280387ms totalAlloc=24898400 startedHeapDelta=5354896 afterGCHeapDelta=3681424 startedGoroutinesDelta=7 closedGoroutinesDelta=0
    startup_survey_test.go:64: n=1000 round=3 decode=12.718698ms new=14.981472ms start=21.4473ms close=3.11795ms totalAlloc=24925152 startedHeapDelta=5381712 afterGCHeapDelta=3708640 startedGoroutinesDelta=7 closedGoroutinesDelta=0
    startup_survey_test.go:64: n=1000 round=4 decode=10.136008ms new=15.220455ms start=23.690246ms close=3.357793ms totalAlloc=24861424 startedHeapDelta=5317968 afterGCHeapDelta=3645072 startedGoroutinesDelta=7 closedGoroutinesDelta=0
--- PASS: TestSurveyStartupScale (0.40s)
PASS
ok  	github.com/sagernet/sing-box	0.437s
~~~

## survey-retention.log

原日志 SHA256 d850afe7dc748aaf30e240f898cbf6fefb72368f08bc72775034a390b2c68f9a（UTF-8 文本），下方为筛选后的回执。

~~~text
    startup_retention_test.go:62: round=0 heap=1851736 deltaFromBase=234808 deltaFromPrevious=234808 objects=6838 goroutines=2
    startup_retention_test.go:62: round=1 heap=1891048 deltaFromBase=274120 deltaFromPrevious=39312 objects=6951 goroutines=2
    startup_retention_test.go:62: round=2 heap=1972456 deltaFromBase=355528 deltaFromPrevious=81408 objects=7108 goroutines=2
    startup_retention_test.go:62: round=3 heap=1973576 deltaFromBase=356648 deltaFromPrevious=1120 objects=7118 goroutines=2
    startup_retention_test.go:62: round=4 heap=1974408 deltaFromBase=357480 deltaFromPrevious=832 objects=7126 goroutines=2
    startup_retention_test.go:62: round=5 heap=1975736 deltaFromBase=358808 deltaFromPrevious=1328 objects=7141 goroutines=2
    startup_retention_test.go:62: round=6 heap=1995480 deltaFromBase=378552 deltaFromPrevious=19744 objects=7179 goroutines=2
    startup_retention_test.go:62: round=7 heap=2048936 deltaFromBase=432008 deltaFromPrevious=53456 objects=7294 goroutines=2
--- PASS: TestSurveyStartupRetention (1.17s)
PASS
ok  	github.com/sagernet/sing-box	1.186s
~~~

## 本地源与复跑范围

只上传统计回执及非敏感测量测试。自建测试位于本地调查目录并记录 SHA256。以下标记为预期红例的测试不属于当前仓库生产提交。

- survey_test.go · SHA256 58d2ec57d48b2ef7e686526e63e55d08ba24d8ed99fa74ca68bd5088684b0eed
- status_survey_test.go · SHA256 dba516921635a817b757d7116bcde9b6c2fe0032a50a399172244d5790b97b6d
- startup_survey_test.go · SHA256 4fa2563dfaa3ca4b8c74fcb7d03ab317f8fe8414ae41b60b17caf075d16cab92
- startup_retention_test.go · SHA256 129327910214ae03d2a2cdae3da3bcae56f1bbb1322493ae3c129fa32a5fb300

主机复跑模板：在 4d1fa5123c 归档副本，Go 1.27.4，go test -mod=readonly -race -count=1，使用 with_quic,with_xhttp,with_trusttunnel,with_wireguard,with_awg,with_utls,http2legacy，与目录名及上列测试名。启动测量去掉 -race，使用 with_quic,with_xhttp,with_trusttunnel,http2legacy。源码报告所列平台复验是后续设计。
