# 全仓审计当前事件定位

[原审计](../../JiejieBox-全仓库债务清理与选择性上游融合审计报告.md) §4 的当前 509 个事件。保留原分类，施工索引列指向 [架构升级台账](upgrade-ledger.md) 的原行号。行号以原报告 Git 对象为准。LX 列只对内核同 SHA 事件标明提交目录序号。其他仓按独立模块消费对照，未定位的历史对象仍按原文追查。没有独立施工行的事件保留原账处理，尤其已在 0.1.71 施工中的局部修复。敏感主题略。

|原行|原编号|分类|LX 序号|施工入口|原事项|
|---|---|---|---|---|---|
|388|U-JiejieBox-744473e94642|D|2516|1331|Add NetBird endpoint and DNS support|
|389|U-JiejieBox-cee6cf1bf2f7|C|2515|§4 原项|略|
|390|U-JiejieBox-6ac8385dd343|A/依赖|2514|§4 原项|Fix Tailscale DERP nodes with explicit addresses unreachable while DNS is unavailable|
|391|U-JiejieBox-cf7e1616a92e|A/依赖|2513|§4 原项|Fix empty DNS queries for Tailscale DERP nodes without a host name in sing-tailscale|
|392|U-JiejieBox-c87812c25def|A/依赖|2512|§4 原项|略|
|393|U-JiejieBox-060c5f051411|A|2511|§4 原项|略|
|394|U-JiejieBox-bc8634055f39|E|2510|1332|Unify VPN endpoint and DERP server options with common option formats|
|395|U-JiejieBox-08ed2b4b0ad8|A|2509|§4 原项|Fix Tailcat ignoring dial fields for DERP connections|
|396|U-JiejieBox-cb190ae4e963|A|2508|§4 原项|Fix IPv6 DNS hijack in auto-redirect on Android|
|397|U-JiejieBox-6edadaf6abaa|A/依赖|2507|§4 原项|Fix large IPv6 UDP datagram loss over TUN on macOS|
|398|U-JiejieBox-c29237bd4d55|A|2506|§4 原项|略|
|399|U-JiejieBox-b3a595725f5a|A|2505|§4 原项|略|
|400|U-JiejieBox-362e5e2d1033|A/依赖|2504|§4 原项|Fix TUN auto-redirect hijacking, stream data loss and stalled IPv6 connections|
|401|U-JiejieBox-e35d05d45bb4|A/依赖|2503|§4 原项|Fix lost SSTP disconnect causes and overly strict peer validation|
|402|U-JiejieBox-d087cf393069|A/依赖|2502|§4 原项|略|
|403|U-JiejieBox-574ef4ffb90f|B|2501|§4 原项|Improve WireGuard and Tailscale UDP performance|
|404|U-JiejieBox-b5fa3376be52|E|2500|1333|Deprecate allowed IPs in WireGuard peers|
|405|U-JiejieBox-a5e8a9d92512|A|2499|§4 原项|略|
|406|U-JiejieBox-7562c17e64d3|D|2498|1334|Support WireGuard peer and Tailscale exit node selection in outbound references|
|407|U-JiejieBox-38cab3be5c1f|D|2497|1335|Support parameterized outbound references|
|408|U-JiejieBox-916921c7f991|E|2496|1336|Migrate WireGuard and Tailscale to sing-wireguard and sing-tailscale|
|409|U-JiejieBox-6868bc8019f8|C|2495|§4 原项|Load Wintun from the application directory in the Windows client|
|410|U-JiejieBox-69cd4bdcbd6a|A|2494|§4 原项|Fix stalled connection relays after peer shutdown|
|411|U-JiejieBox-0f829e32fe64|E|2493|1337|略|
|412|U-JiejieBox-a4135950e7c0|E|2492|1338|Replace TaildropSendSession with pull-based SendTaildropFiles|
|413|U-JiejieBox-17ff31318d4f|C|2491|§4 原项|略|
|414|U-JiejieBox-c6d0ea443ad6|D|2490|1339|略|
|415|U-JiejieBox-deb301cd797e|A|2489|§4 原项|Fix truncated Windows reports and inbound type filtering in libbox|
|416|U-JiejieBox-d47385bdf8c4|A|2488|§4 原项|Fix Tailscale SSH sessions delaying shutdown|
|417|U-JiejieBox-f78d3958c630|C|2487|417|Report service shutdown timeouts in clients|
|418|U-JiejieBox-5529ea58efa9|A|2486|§4 原项|Add goroutine leak reports for clients|
|419|U-JiejieBox-b990a4df05e0|D|2485|1340|Support route-only domain resolution|
|420|U-JiejieBox-41c6b9cfc73b|D|2484|1341|Add WireGuard and Tailscale sniffing|
|421|U-JiejieBox-39e6796f048f|C|2483|§4 原项|Publish NativeAOT symbols for the Windows client and service|
|422|U-JiejieBox-ccff3057e3bf|D|2482|1342|Add optional connection rotation for HTTP/2 and HTTP/3 clients|
|423|U-JiejieBox-e2e2a245b1e6|C|2481|§4 原项|Configure Naive receive windows and connection rotation|
|424|U-JiejieBox-20d5ed2ca1d0|A|2480|§4 原项|Fix requests stalling after HTTP/3 fallback|
|425|U-JiejieBox-b70597736e27|E|2479|1343|Rewrite the HTTP/2 tunnel client|
|426|U-JiejieBox-68a3d2fffeb0|A/依赖|2478|§4 原项|Fix missing UDP stream destinations and dropped empty datagrams|
|427|U-JiejieBox-1208f08ec354|A|2477|§4 原项|Fix DNS query timeouts interrupting concurrent queries|
|428|U-JiejieBox-c0434a9283b8|A/依赖|2476|§4 原项|Fix stalled writes blocking SSTP and OpenConnect timeout detection|
|429|U-JiejieBox-71a36dc305d6|A|2475|§4 原项|Release App Store versions automatically after approval|
|430|U-JiejieBox-8777bbc0c1c2|A/依赖|2474|§4 原项|Fix TCP dispatch loops in the Go TUN stack|
|431|U-JiejieBox-702e76541d17|D|2473|1344|Add SSTP client and server endpoints|
|432|U-JiejieBox-35336d80234a|E|2472|1345|略|
|433|U-JiejieBox-98228c11aa8b|D|2471|1346|Support live tunnel configuration and per-peer MTU|
|434|U-JiejieBox-1800cc11ac84|C|2470|§4 原项|Support CIDR prefixes in outbound bind addresses|
|435|U-JiejieBox-af6578382cd5|D|2469|1347|Add gateway MAC address matching to route and DNS rules|
|436|U-JiejieBox-acd1326e2776|F|2468|§4 原项|Fix HTTP/3 version fallback tests|
|437|U-JiejieBox-7382be7bacce|D/E|2467|1348|略|
|438|U-JiejieBox-7c0ea2163c98|A|2466|438|Fix libbox stream sessions deadlocking on close and missing connection loss, Windows legacy settings migration, WireGuard wake packet loss and slow HTTP/3 fallback|
|439|U-JiejieBox-a4baf7361524|A|2465|§4 原项|略|
|440|U-JiejieBox-c331b7e37704|A|2464|§4 原项|Pass libbox data types by value and limit F-Droid exports to Android|
|441|U-JiejieBox-5182597eb332|A|2463|§4 原项|Fix local USB sharing sessions breaking on service reload and shared connections|
|442|U-JiejieBox-f3e2ffeed549|A|2462|§4 原项|Fix Windows service sandbox paths, stream session setup and legacy directory migration|
|443|U-JiejieBox-9902f4bff607|A|2461|§4 原项|Fix daemon stream subscriptions losing service state|
|444|U-JiejieBox-7d01f64f3091|A|2460|§4 原项|略|
|445|U-JiejieBox-0fef74b06fc0|D|2459|1349|Remove h2c upgrade support from HTTP/2 servers|
|446|U-JiejieBox-8abf32a1ca4a|A|2458|§4 原项|Fix HTTP/2 proxy forwarding rewriting client header frames|
|447|U-JiejieBox-9061d5b80489|A|2457|关联验收|Revert HTTP proxy upstream close on client read errors|
|448|U-JiejieBox-8738ec7b769c|E|2456|1350|Switch Windows client builds to sing-box-for-windows|
|449|U-JiejieBox-14d9325d52e4|D|2455|1351|Add multi-user service ownership to Windows libbox|
|450|U-JiejieBox-cec24f173ab4|A|2454|450|Fix libbox log subscription failing before service start|
|451|U-JiejieBox-276c81fc936d|E|2453|1352|Unify connection queries and search in libbox|
|452|U-JiejieBox-02ddc1a49b9b|D|2452|1353|Add Windows platform support to libbox|
|453|U-JiejieBox-1d88c4072e44|D|2451|1354|略|
|454|U-JiejieBox-6780fd65c1a0|A|2450|§4 原项|Limit the HTTP/3 fallback timeout to opening the CONNECT stream|
|455|U-JiejieBox-c2a5797b7ce8|C|2449|§4 原项|Simplify system VPN interface recovery|
|456|U-JiejieBox-76b2bf1af94c|A|2448|§4 原项|Fix system VPN interface naming and recovery after failed reconfiguration|
|457|U-JiejieBox-043353652c80|A|2447|关联验收|Fix WireGuard rebinding while idle or paused|
|458|U-JiejieBox-a41900777049|A|2446|§4 原项|Fix SOCKS5 UDP relay addresses and HTTP connection cleanup|
|459|U-JiejieBox-a3324067e561|A|2445|§4 原项|Fix HTTP/3 CONNECT timeouts preventing version fallback|
|460|U-JiejieBox-3d7d70e76279|D|2444|1355|Expose static USB/IP servers in device status|
|461|U-JiejieBox-f2784a44031f|C|2443|§4 原项|Move documentation to sing-box.sagernet.org|
|462|U-JiejieBox-bd08b6903f75|D|2442|1356|Add 52-language localization|
|463|U-JiejieBox-21da15b5a74a|C|2441|§4 原项|Enable Naive preamble in naive outbound|
|464|U-JiejieBox-1cf19ba385e5|C|2440|§4 原项|Use async DNS callbacks and native collections in libbox|
|465|U-JiejieBox-f2585d43d8cc|C|2439|§4 原项|Fix Naive self tests|
|466|U-JiejieBox-88f2d680c722|A|2438|§4 原项|Fix Naive inbound handling of GET and HEAD requests|
|467|U-JiejieBox-ce1e4a5f7a6b|E|2437|1357|Migrate libbox bindings to sing-ffi|
|468|U-JiejieBox-7e35400d47ad|C|2436|§4 原项|Bump version|
|469|U-JiejieBox-fad3f6651a97|C|2435|§4 原项|Use net/http for HTTP/2 servers|
|470|U-JiejieBox-5fec816f2588|C|2434|§4 原项|Use net/http for HTTP/2 client transports|
|471|U-JiejieBox-64643f6e3439|A|2433|§4 原项|Fix HTTP/2 proxy forwarding with Go 1.27|
|472|U-JiejieBox-e2fee832d80e|A|2432|§4 原项|Fix HTTP/3 connection timeouts preventing fallback|
|473|U-JiejieBox-5a4526d1b63d|C|2431|§4 原项|Update Go to 1.27.5|
|474|U-JiejieBox-b20b700fabfd|A|2430|§4 原项|boxdd: Generate crash reports on Windows service stop timeouts|
|475|U-JiejieBox-a236f2c5bce3|D|2429|1358|Add IKEv2 endpoints and DNS support|
|476|U-JiejieBox-3e0df81ddd9f|C|2428|§4 原项|Share VPN DNS search domain handling|
|477|U-JiejieBox-4f4244285cad|E|2427|1359|略|
|478|U-JiejieBox-6af46f77869d|A|2426|§4 原项|Fix Shadowsocks inbound detours|
|479|U-JiejieBox-1e4e09266484|D|2425|1360|Add static addresses and protocol options to the MASQUE client|
|480|U-JiejieBox-b636f4b79b97|A|2424|§4 原项|Fix unbounded concurrent process scans in Linux process search|
|481|U-JiejieBox-35232d2e1ef8|E|2423|1361|Unify HTTP/2 client connection management for HTTP proxy, V2Ray HTTP and gRPC lite transports|
|482|U-JiejieBox-c2f8209dc6fe|A|2422|§4 原项|Fix bridge IPv4 forwarding on Android cellular networks|
|483|U-JiejieBox-d3248cc8ca50|A|2421|§4 原项|Fix Android platform auto-redirect VPN routes and remove redundant TUN route address filter|
|484|U-JiejieBox-1f18ded093af|B|2420|§4 原项|Apply UDP socket buffer size to inbound listeners|
|485|U-JiejieBox-4db4ea92d6c5|D|2419|1362|略|
|486|U-JiejieBox-acfbc91cfc0e|A|2418|486|Fix HTTP/2 client connection initialization and reservation release|
|487|U-JiejieBox-b1da7d3577d7|C|2417|§4 原项|Update tailscale to v1.106.3|
|488|U-JiejieBox-ff237b51d999|C|2416|§4 原项|略|
|489|U-JiejieBox-6ddcfb685a52|A/依赖|2415|§4 原项|略|
|490|U-JiejieBox-65a820c80422|E|2414|1363|Unify QUIC packet codecs, Brutal pacing and raw packet I/O|
|491|U-JiejieBox-feb96698f003|B|2413|§4 原项|Persist FakeIP records synchronously via batch writes and retain failed cache flushes|
|492|U-JiejieBox-ff432d51ff65|C|2412|关联验收|Multiplex platform auto-redirect JudgeFlow over a Unix socketpair|
|493|U-JiejieBox-9bbd4cb5d23a|C|2411|§4 原项|Pass ICMP control function directly to ping.NewPort in direct outbound|
|494|U-JiejieBox-5ab7863aebec|A|2410|§4 原项|Preserve valid DHCP DNS state across network resets and track bound interfaces|
|495|U-JiejieBox-28b84435e14b|E|2409|1364|Deprecate numeric fallback_delay in route rules|
|496|U-JiejieBox-d988b676a46a|C|2408|§4 原项|Fall back gVisor TUN stacks to sing-tun stack without with_gvisor|
|497|U-JiejieBox-52613a07555e|E|2407|1365|Unify auto-redirect route address sets by address family in TUN inbound|
|498|U-JiejieBox-0c6b29bb955a|E|2406|1366|Remove auto_redirect_tproxy_mark option from TUN inbound|
|499|U-JiejieBox-485c2f531f25|C|2405|§4 原项|Sync tailssh with tailscale v1.106.1|
|500|U-JiejieBox-92ea9a04f411|C|2404|§4 原项|Update tailscale to v1.106.1|
|501|U-JiejieBox-69a243837a7b|C|2403|§4 原项|Update quic-go to v0.66.0|
|502|U-JiejieBox-8f44a59c55d7|C|2402|§4 原项|Update Go to 1.27.4|
|503|U-JiejieBox-4890364d6f88|C|2401|§4 原项|Apply Go 1.26 lint rules to testing changes|
|504|U-JiejieBox-b79ef3eaa695|C|2400|§4 原项|Require Go 1.26 and update base dependencies|
|505|U-JiejieBox-e19fce5d7dfe|E|2399|1367|Remove unused listener DialContext|
|506|U-JiejieBox-3b79e280d09e|A/依赖|2398|§4 原项|Fix multiplex min_streams ignored without max_connections|
|507|U-JiejieBox-dcd73f7a86e3|C|2397|§4 原项|Name sing-tun's own stack in the multi_queue error|
|508|U-JiejieBox-978dd58b1d18|D|2396|1368|Add explanation to HTTP/1 error responses|
|509|U-JiejieBox-9289671ca031|A|2395|§4 原项|Fix WireGuard TCP keepalive overriding the default interval|
|510|U-JiejieBox-1f69a7bf3d53|C|2394|§4 原项|略|
|511|U-JiejieBox-b12821dcbb08|A|2393|511|Fix on-demand endpoints staying resumed while idle|
|512|U-JiejieBox-9a23309c8321|A|2392|§4 原项|Fix DNS server address and search domain rule items|
|513|U-JiejieBox-f77dc951106b|A|2391|513|Reduce iOS rule-set startup memory and fix invalid ipset lookups|
|514|U-JiejieBox-b4311f4d3bbd|A|2390|514|Fix HTTP/2 and HTTP/3 proxy client connection handling|
|515|U-JiejieBox-a359c6f2b6da|A|2389|§4 原项|Fix auto-redirect not hijacking DNS from link-local sources|
|516|U-JiejieBox-87140ee0950a|C|2388|§4 原项|documentation: Fix broken anchors|
|517|U-JiejieBox-afdcc3c703bd|A|2387|关联验收|Fix platform auto-redirect close order|
|518|U-JiejieBox-8021ee671a7d|A|2386|关联验收|Close UDP sockets when device addresses change|
|519|U-JiejieBox-3c5858f695bb|C|2385|519|Forward endpoint local flows to tun|
|520|U-JiejieBox-0b4f6772ef15|F|2384|§4 原项|Remove stale workflow|
|521|U-JiejieBox-3799fa74e303|C|2383|§4 原项|Remove local replace from test module|
|522|U-JiejieBox-12b74e1fb222|C|2382|§4 原项|Run systemd service as root|
|523|U-JiejieBox-a33e0f51c9f4|C|2381|§4 原项|Apply backpressure to masque inbound packets|
|524|U-JiejieBox-4dac486d58f9|E|2380|1369|Remove unused DNS search expansion|
|525|U-JiejieBox-dbc7a42e7b32|E|2379|1370|Rework forward NAT with UDP mapping and fragment support|
|526|U-JiejieBox-cb707b5fc6c4|C|2378|§4 原项|Fix Xcode build cache reuse across package updates|
|527|U-JiejieBox-367438220fc6|A|2377|§4 原项|Fix protocol input validation|
|528|U-JiejieBox-79039a22f24b|A|2376|528|Fix per-destination backpressure to endpoints|
|529|U-JiejieBox-61fbbb9dad96|C|2375|§4 原项|documentation: Remove shared field defaults from MASQUE endpoints|
|530|U-JiejieBox-42566a5bf4b6|A|2374|530|Fix on-demand endpoint resume|
|531|U-JiejieBox-012bf35a2522|D|2373|1371|Add dns_server_address and dns_search_domain rule items|
|532|U-JiejieBox-83780b4a1d6a|C|2372|§4 原项|Use Prefixable for ip_cidr rule options|
|533|U-JiejieBox-3b5ae7770963|A|2371|533|Fix bridge forwarding with auto-redirect|
|534|U-JiejieBox-d61d0b24e309|A/依赖|2370|§4 原项|略|
|535|U-JiejieBox-fdbdb5cad8e2|A|2369|§4 原项|Fix HTTP/2 extended CONNECT with Go 1.27|
|536|U-JiejieBox-d1979042cc90|D|2368|1372|略|
|537|U-JiejieBox-93ac25d89987|D|2367|1373|Add MASQUE support|
|538|U-JiejieBox-736f6d227120|E|2366|1374|Rewrite HTTP proxy protocol|
|539|U-JiejieBox-18faa1fe5a6d|A|2365|§4 原项|Fix Android auto-redirect routing|
|540|U-JiejieBox-55167590aa78|F|2364|§4 原项|Fix DNS sniffer matching non-DNS packets|
|541|U-JiejieBox-66019b502323|C|2363|§4 原项|Validate IP addresses and prefixes in JSON schema|
|542|U-JiejieBox-0b0b9e884194|C|2362|§4 原项|Resolve Windows connection owners without scanning the TCP table|
|543|U-JiejieBox-0dc59c0753e6|D|2361|1375|Add tailcat support|
|544|U-JiejieBox-ea1d4fbac64c|E|2360|1376|Remove dependency on gVisor|
|545|U-JiejieBox-ab0e167c14a1|D|2359|1377|Add go TUN stack|
|546|U-JiejieBox-9e81e33618fe|C|2358|§4 原项|Use screen state to end device pause on iOS|
|547|U-JiejieBox-c896a3dfa3a3|C|2357|§4 原项|Report every process sharing a socket in Linux process search|
|548|U-JiejieBox-e4ae5cc640f6|B|2356|§4 原项|Improve process search|
|549|U-JiejieBox-8d035c9484bb|B|2355|549|Improve idle connection management|
|550|U-JiejieBox-cd7b85f4f873|A|2354|550|Close idle connections of unreferenced outbounds and DNS servers|
|551|U-JiejieBox-d4906b8c5f86|B|2353|§4 原项|Buffer cache file writes|
|552|U-JiejieBox-9018ba8aa32b|C|2352|§4 原项|Load rule-sets through mmap on iOS|
|553|U-JiejieBox-0797627d7770|E|2351|1378|略|
|554|U-JiejieBox-071056b98074|D|2350|1379|Implement fully functional auto redirect for Android|
|555|U-JiejieBox-1cf53eb4b76e|C|2349|§4 原项|Format plural list options as arrays|
|556|U-JiejieBox-cd8610640a2c|C|2348|§4 原项|Use standard library HTTP/2 by default with Go 1.27|
|557|U-JiejieBox-404d5d746671|E|2347|1380|Remove Gemfury package publishing|
|558|U-JiejieBox-0c61bcfc0526|A/依赖|2346|§4 原项|Fix empty DNS queries for Tailscale DERP nodes without a host name|
|559|U-JiejieBox-c2ccfd7e6e03|A|2345|§4 原项|Fix inconsistent user order in the SSM API|
|560|U-JiejieBox-94bd31257fd0|A|2344|§4 原项|Fix API and Clash API accepting WebSocket connections from disallowed origins|
|561|U-JiejieBox-dd0a2108137b|A|2343|§4 原项|Fix package installation on Linux systems without systemd|
|562|U-JiejieBox-985373a4fb49|A|2342|§4 原项|Name pacman and SFL packages by release track and fix pacman prerelease version order|
|563|U-JiejieBox-bbd1a6b05ca5|C|2341|§4 原项|Publish releases to package repositories|
|564|U-JiejieBox-dd41fd809165|C|2340|§4 原项|Bump version|
|565|U-JiejieBox-ba7ac658bdb7|A|2339|§4 原项|Fix uninitialized data in protocol padding and DNS queries|
|566|U-JiejieBox-de01b8af03c9|A/依赖|2338|§4 原项|Fix stalled OpenConnect tunnel writes blocking dead peer detection|
|567|U-JiejieBox-eed15eaa5576|A|2337|§4 原项|Fix WireGuard traffic looping back into TUN on Android|
|568|U-JiejieBox-8b9dbbf92ecf|A|2336|§4 原项|略|
|569|U-JiejieBox-cddbb596e1b7|A/依赖|2335|§4 原项|Fix VMess and VLESS mux inbound sending to ended sessions|
|570|U-JiejieBox-e996c9b79f6a|E|2334|1381|Remove default idle timeout for multiplexed DNS connections|
|571|U-JiejieBox-d649db13f875|A|2333|§4 原项|略|
|572|U-JiejieBox-8762d1760fb4|A|2332|§4 原项|Fix Tailscale SSH server not working in the Android command line client|
|573|U-JiejieBox-5a7162f03f1c|E|2331|1382|Remove HTTPS hints from DNS reverse mapping and ECH public name tracking|
|574|U-JiejieBox-98d6c0053ee0|A|2330|§4 原项|Fix FakeIP returning error for HTTPS and SVCB queries|
|575|U-JiejieBox-4242bcfc7c41|A|2329|§4 原项|Fix delayed and misleading network quality test errors|
|576|U-JiejieBox-7543bfbbc906|A|2328|§4 原项|Fix data race in network quality probe timing|
|577|U-JiejieBox-91fa5e071762|A|2327|§4 原项|Remove unavailable F-Droid mirrors and correct their regions|
|578|U-JiejieBox-83a841806790|A|2326|§4 原项|Fix Naive inbound data loss after read timeouts|
|579|U-JiejieBox-9909dc961d39|A|2325|§4 原项|Fix Naive inbound forwarding padding as application data|
|580|U-JiejieBox-561728142a68|C|2324|§4 原项|Separate stderr from stdout for non-interactive Tailscale SSH commands|
|581|U-JiejieBox-13fe6bf2efd1|A|2323|关联验收|Fix Tailscale SSH session startup blocking on terminal resize|
|582|U-JiejieBox-d8a5d6c13db0|A|2322|§4 原项|Fix Tailscale SSH terminal ownership when switching users|
|583|U-JiejieBox-9ec0aff35242|A|2321|§4 原项|略|
|584|U-JiejieBox-94d6bf11066f|C|2320|§4 原项|略|
|585|U-JiejieBox-b6687472371b|C|1848|§4 原项|Bump version|
|875|U-cronet-go-c5c3f24f3da9|C|子仓|§4 原项|Fix missing unzip on Windows CI|
|876|U-cronet-go-dfe0c787de62|A|子仓|§4 原项|Fix Naive padding leaking into application data|
|882|U-go-f5502b774a97|A|子仓|§4 原项|[release-branch.go1.27] go1.27.5|
|883|U-go-5c615f1922a3|A+B|子仓|§4 原项|[release-branch.go1.27] encoding/json: avoid repeated error allocation with legacy error semantics|
|884|U-go-745455bd5738|A|子仓|§4 原项|[release-branch.go1.27] mime/multipart: don't pin a large content-disposition header|
|885|U-go-8a8c5db08aea|A+B|子仓|§4 原项|[release-branch.go1.27] all: avoid excessive allocations in MIME media type decoding|
|886|U-go-43b35d771fb3|A|子仓|§4 原项|略|
|887|U-go-6990a1564e5c|A|子仓|§4 原项|略|
|888|U-go-7ca1705cc773|A|子仓|§4 原项|[release-branch.go1.27] all: update to x/mod@32bf2f0c693c|
|889|U-go-4effeb71df73|A|子仓|§4 原项|略|
|890|U-go-bab3014a735f|A|子仓|§4 原项|[release-branch.go1.27] cmd/compile: mark the x86 SBB carry-mask ops as clobbering flags|
|891|U-go-70aa2e61abad|A|子仓|§4 原项|[release-branch.go1.27] net/http/internal/http2: avoid O(N^2) in trailer deduplication|
|892|U-go-024d24088d9f|A|子仓|§4 原项|[release-branch.go1.27] all: update x/net|
|893|U-go-bd387375b447|A|子仓|§4 原项|[release-branch.go1.27] cmd/compile: don't lift unsafe.Pointer arithmetic out of loops|
|894|U-go-533839882659|A|子仓|§4 原项|[release-branch.go1.27] cmd/compile: preserve loop-carried booleans in phiopt|
|895|U-go-7d1fe13ff3dd|A|子仓|§4 原项|[release-branch.go1.27] cmd/go/internal/work: allow embedded LLVM bitcode sections and honor CGO_LDFLAGS_ALLOW|
|896|U-go-d1ec018352a1|A|子仓|§4 原项|[release-branch.go1.27] cmd/compile: don't mark type:.* helper symbols as used in interfaces|
|897|U-go-aa590a2a20d9|A|子仓|§4 原项|[release-branch.go1.27] net/http: avoid using HTTP/2 for proxy connections|
|898|U-go-7c2c79927e4f|A|子仓|§4 原项|[release-branch.go1.27] lib/fips140: re-seal v1.26.0|
|899|U-go-e6b4b0d25d2f|A|子仓|§4 原项|[release-branch.go1.27] time: use the real year length when extending past the last transition|
|900|U-go-349bfcba7866|A|子仓|§4 原项|[release-branch.go1.27] internal/poll: fix synchronous WSASendMsg byte counts on Windows|
|901|U-go-5ba25b283366|A|子仓|§4 原项|[release-branch.go1.27] runtime: crash if a Windows exception is dispatched below the goroutine stack|
|902|U-go-d7bf4a44ab54|A|子仓|§4 原项|[release-branch.go1.27] runtime: fix g0 check in racecallbackthunk on amd64|
|903|U-go-ca44beb39836|A|子仓|§4 原项|[release-branch.go1.27] net: preserve IPv6 zone in Resolver.LookupNetIP|
|904|U-go-43abad21ac3e|A|子仓|§4 原项|[release-branch.go1.27] encoding/json: fix UnsupportedValueError.Value for cycles|
|905|U-go-92cafb7c53f8|A|子仓|§4 原项|[release-branch.go1.27] encoding/json: fix Indent with a non-space prefix or indent|
|906|U-go-78eb63f21c91|A|子仓|§4 原项|[release-branch.go1.27] encoding/json: document `embed` tag option|
|907|U-go-1239208fcdd8|A|子仓|§4 原项|[release-branch.go1.27] html/template: document safe uses of JS interpolation|
|908|U-go-a2b694624af4|C|子仓|§4 原项|[release-branch.go1.27] cmd/internal/fuzztest: limit GOMAXPROCS for 386 subtests|
|914|U-mieru-14161ed29df8|F|子仓|§4 原项|fix: API client net.Conn leak when DialContext fail|
|920|U-naiveproxy-06f6bd63c7c8|A|子仓|§4 原项|Fix Naive connection rotation in Cronet|
|926|U-quic-go-80da2e178c54|A|子仓|§4 原项|Fix HTTP/3 datagrams dropped by undersized stream receive queue|
|932|U-sing-36ef201ba833|D|子仓|1383|filemanager: Add atomic file write|
|933|U-sing-4600cb2a55be|A|子仓|关联验收|Fix stalled bidirectional relays after half-close|
|934|U-sing-c2d2d0790875|A|子仓|§4 原项|bufio: Fix dropped empty datagrams in bound UDP batch writes|
|940|U-sing-box-dashboard-c586589d5f7b|A|子仓|§4 原项|Fix desktop toolbar submenus closing on pointer movement|
|946|U-sing-box-for-android-72d9c4f495e0|C|子仓|§4 原项|Bump version 1.15.0-beta.6|
|947|U-sing-box-for-android-21b9de7d670e|A|子仓|§4 原项|Fix IPv6 DNS hijack in auto-redirect|
|948|U-sing-box-for-android-fd67c7940014|E|子仓|1384|Adopt pull-based SendTaildropFiles in libbox|
|949|U-sing-box-for-android-73b48ac0a494|C|子仓|§4 原项|Marshal Binder transaction exceptions in auto-redirect stubs|
|950|U-sing-box-for-android-b657ac31e3df|D|子仓|1385|略|
|951|U-sing-box-for-android-b147d34010a6|A|子仓|§4 原项|Show goroutine leaks in crash reports|
|952|U-sing-box-for-android-ed6c70002f02|E|子仓|1386|略|
|953|U-sing-box-for-android-483025b41126|F|子仓|§4 原项|Fix log viewer staying in selection mode after logs are reset|
|954|U-sing-box-for-android-4bdf64f7913c|A|子仓|§4 原项|Use libbox value types and fix leaked command clients, stuck Taildrop sends and lost paused logs|
|955|U-sing-box-for-android-72501828d2ab|B|子仓|§4 原项|Improve groups, connections and logs performance|
|956|U-sing-box-for-android-b25b651f30b8|C|子仓|§4 原项|Hide sharing controls for static USB/IP servers|
|957|U-sing-box-for-android-9290862fc116|F|子仓|§4 原项|Fix MicroG RE false positive in per-app proxy scan|
|958|U-sing-box-for-android-94a92c265395|C|子仓|§4 原项|Add 52-language localization and update documentation links|
|959|U-sing-box-for-android-d2d9d9a33fbc|C|子仓|§4 原项|Use libbox FFI value types and async local DNS|
|960|U-sing-box-for-android-d43b9e049272|C|子仓|§4 原项|Use sing-ffi bindings for libbox|
|961|U-sing-box-for-android-4faf036ed802|D|子仓|1387|略|
|962|U-sing-box-for-android-22df28ca8b42|C|子仓|关联验收|Pass auto-redirect JudgeFlow socket descriptor to RootServer|
|963|U-sing-box-for-android-a7deca9c3f22|C|子仓|§4 原项|Report DNS search domains of network interfaces|
|964|U-sing-box-for-android-0eb128d49e3c|D|子仓|1388|Implement fully functional auto redirect for Android|
|965|U-sing-box-for-android-7c8204b4ae8d|C|子仓|§4 原项|Bump version 1.14.11|
|966|U-sing-box-for-android-7ed70eb858e5|A|子仓|关联验收|Fix default network being overridden by another VPN on startup|
|967|U-sing-box-for-android-595c91aca1a5|A|子仓|关联验收|Fix crash when opening deep links on startup|
|968|U-sing-box-for-android-8104f54b65f4|A|子仓|§4 原项|Fix file sharing when hiding VPN apps|
|969|U-sing-box-for-android-2b1639c2fb3c|A|子仓|关联验收|Fix ROOT package name resolution on cold start in Play builds|
|970|U-sing-box-for-android-1af56f0e8a3c|C|子仓|§4 原项|Use libghostty-android 0.1.0-alpha03 and shared custom config parser|
|971|U-sing-box-for-android-8b5d82b649db|C|子仓|§4 原项|Marshal Binder transaction exceptions in privileged stubs|
|972|U-sing-box-for-android-0f25557569c6|A|子仓|§4 原项|Fix repeated alerts for invalid QR codes|
|973|U-sing-box-for-android-44c4299340df|A|子仓|§4 原项|Fix Quick Settings tile crash before first unlock|
|974|U-sing-box-for-android-d8ba0bed4181|A|子仓|§4 原项|Fix Tailscale SSH stderr forwarding|
|975|U-sing-box-for-android-3a36165a1df4|A|子仓|§4 原项|Fix F-Droid update checks after a mirror is removed|
|976|U-sing-box-for-android-dccb1e2af242|C|子仓|§4 原项|Bump version 1.14.10|
|982|U-sing-box-for-apple-c2e0a4ca3884|E|子仓|1389|Remove redundant manual linking of libbox dependencies|
|983|U-sing-box-for-apple-ea9f2f1a22d1|C|子仓|§4 原项|Bump version 1.15.0-beta.6|
|984|U-sing-box-for-apple-24d12dd8fb99|E|子仓|1390|Adopt pull-based SendTaildropFiles in libbox|
|985|U-sing-box-for-apple-68de93706c07|D|子仓|1391|略|
|986|U-sing-box-for-apple-f8c95969670a|A|子仓|§4 原项|Show leak diagnostics in crash reports|
|987|U-sing-box-for-apple-5c8d87680b36|E|子仓|1392|略|
|988|U-sing-box-for-apple-c731cb7c37a4|C|子仓|§4 原项|Adopt libbox value types for options and platform data|
|989|U-sing-box-for-apple-65c913ad53ee|C|子仓|§4 原项|Move connection search and filtering to libbox|
|990|U-sing-box-for-apple-de1699bc03fa|C|子仓|§4 原项|Hide sharing controls for static USB/IP servers|
|991|U-sing-box-for-apple-4aab2c4799e6|C|子仓|§4 原项|Add 52-language localization and update documentation links|
|992|U-sing-box-for-apple-c743837b1840|C|子仓|§4 原项|Use libbox FFI value types|
|993|U-sing-box-for-apple-30037f2e62e1|C|子仓|§4 原项|Use sing-ffi bindings for libbox|
|994|U-sing-box-for-apple-e392d9b6e8eb|D|子仓|1393|略|
|995|U-sing-box-for-apple-07ff4672802f|C|子仓|§4 原项|Pass process paths through helper XPC|
|996|U-sing-box-for-apple-ea75ec314c7d|D|子仓|1394|Add stub for platform auto redirect|
|997|U-sing-box-for-apple-8db981dc8daf|A|子仓|§4 原项|Fix focus stuck on dashboard buttons on tvOS|
|998|U-sing-box-for-apple-96481343206d|A|子仓|§4 原项|Fix unreadable buttons on tvOS|
|999|U-sing-box-for-apple-7fd504d53729|A|子仓|§4 原项|Fix control not updating after stopping service from Shortcuts|
|1000|U-sing-box-for-apple-276e7fdbec6e|A|子仓|§4 原项|Fix Taildrop file preview not dismissible on iOS|
|1001|U-sing-box-for-apple-edb4d6644077|A|子仓|§4 原项|Fix invisible dashboard cards in light mode on iOS|
|1002|U-sing-box-for-apple-072d7c659d05|C|子仓|§4 原项|Bump version 1.14.11|
|1003|U-sing-box-for-apple-214aa09bc732|C|子仓|§4 原项|Update App Store marketing versions|
|1004|U-sing-box-for-apple-ad7dbb8bbe6e|A|子仓|1004|Fix network extension cleanup after stop and startup failure|
|1005|U-sing-box-for-apple-fa70ac20fc1c|A|子仓|§4 原项|Fix stale Wi-Fi state after macOS location permission changes|
|1006|U-sing-box-for-apple-3d6b4be949e4|A|子仓|§4 原项|Fix macOS system extension approval handling|
|1007|U-sing-box-for-apple-6a2c10a4a405|A|子仓|§4 原项|Fix log scrolling with the Apple TV remote|
|1008|U-sing-box-for-apple-750ee1490f50|C|子仓|§4 原项|Match dashboard and group cards to tvOS forms|
|1009|U-sing-box-for-apple-6cafc5159cc6|A|子仓|§4 原项|Fix navigation layout on tvOS|
|1010|U-sing-box-for-apple-e53ca34c754c|A|子仓|§4 原项|Fix proxy group scrolling on tvOS|
|1011|U-sing-box-for-apple-7c6bd30bd84f|A|子仓|§4 原项|Fix proxy group focus on tvOS|
|1012|U-sing-box-for-apple-903ceba00593|A|子仓|§4 原项|Fix stderr forwarding for non-interactive SSH commands|
|1013|U-sing-box-for-apple-6f1f527357ba|A|子仓|§4 原项|Fix proxy group layout and context menus on iOS|
|1014|U-sing-box-for-apple-be83252ecb69|C|子仓|§4 原项|Bump version 1.14.10|
|1015|U-sing-box-for-apple-7524d941c351|C|子仓|§4 原项|Update App Store marketing versions|
|1021|U-sing-box-for-desktop-cb42a791326e|C|子仓|§4 原项|Fix missing graphics and audio library dependencies in Linux packages|
|1022|U-sing-box-for-desktop-aa8f69ad553e|A|子仓|§4 原项|Name Linux packages by release track and fix missing conflicts between them|
|1023|U-sing-box-for-desktop-52a20b975831|C|子仓|§4 原项|Bump version 1.14.11|
|1024|U-sing-box-for-desktop-84d105d23589|A|子仓|§4 原项|Fix toolbar submenus closing on pointer movement|
|1025|U-sing-box-for-desktop-2ac73aa02883|A|子仓|§4 原项|Prevent automatic spell check dictionary downloads|
|1026|U-sing-box-for-desktop-ee58c783ade7|C|子仓|§4 原项|Bump version 1.14.10|
|1027|U-sing-box-for-desktop-b2f513a74965|E|子仓|1395|Upgrade to Electron 45 and drop 32-bit builds|
|1028|U-sing-box-for-desktop-012ff9bdd3fa|A|子仓|§4 原项|Fix NSIS argument handling on Windows|
|1034|U-sing-box-for-windows-b599d683d638|C|子仓|§4 原项|Bump version 1.15.0-beta.6|
|1035|U-sing-box-for-windows-33efde1dfce3|A|子仓|§4 原项|Fix UI colors not following the app or system theme|
|1036|U-sing-box-for-windows-1628a2ae2c31|C|子仓|§4 原项|Bundle Wintun DLL with the Windows client|
|1037|U-sing-box-for-windows-7bade37bc2b0|C|子仓|§4 原项|Use cancellable async terminal writes in SSH sessions|
|1038|U-sing-box-for-windows-c372b0500bd7|E|子仓|1396|Adopt pull-based SendTaildropFiles in libbox|
|1039|U-sing-box-for-windows-5c651036778e|C|子仓|§4 原项|略|
|1040|U-sing-box-for-windows-05dbaa61f597|D|子仓|1397|略|
|1041|U-sing-box-for-windows-c83cfb77809c|A|子仓|§4 原项|Restore missing features in the native Windows client|
|1042|U-sing-box-for-windows-d2085bb3ae9e|A|子仓|§4 原项|Show goroutine leaks in crash reports|
|1043|U-sing-box-for-windows-99abcd7212b5|A+B|子仓|§4 原项|Fix slow rendering and scrolling in the profile editor|
|1044|U-sing-box-for-windows-fdce80c65ec0|A|子仓|§4 原项|Fix automatic scrolling in the log viewer|
|1045|U-sing-box-for-windows-95638a5afef7|A|子仓|§4 原项|Fix missing exception details in Windows crash reports|
|1046|U-sing-box-for-windows-ff3f47ee3a2b|A|子仓|§4 原项|Fix a crash when pinging Tailscale peers|
|1047|U-sing-box-for-windows-3b5a10431a58|C|子仓|§4 原项|Exit the client immediately during updates and uninstallation|
|1048|U-sing-box-for-windows-47810ff8e3f7|A|子仓|§4 原项|Restore profile editor focus after saving|
|1049|U-sing-box-for-windows-dcde0fc4ee47|A|子仓|§4 原项|Fix clearing logs while the proxy is stopped|
|1050|U-sing-box-for-windows-36ee002b9547|A|子仓|§4 原项|Fix stale connection and log filters when closing search|
|1051|U-sing-box-for-windows-08901df5d9b8|A|子仓|§4 原项|Fix viewing remote profile content|
|1052|U-sing-box-for-windows-b4c2e7bb13e2|A|子仓|§4 原项|Fix outbound selection in groups and the tray menu|
|1053|U-sing-box-for-windows-786be70053d7|E|子仓|1398|略|
|1059|U-sing-quic-bde8d2c8158b|A+B|子仓|§4 原项|Fix poor BBR throughput|
|1060|U-sing-quic-4e091c605615|A|子仓|§4 原项|Fix uninitialized padding in Hysteria2 responses|
|1061|U-sing-quic-1a2916efde0d|A|子仓|§4 原项|Preserve client UDP datagram receive order|
|1062|U-sing-quic-a55ad99f9480|A|子仓|§4 原项|Fix premature exit from BBR ProbeRTT|
|1063|U-sing-quic-19a78b86559f|A|子仓|§4 原项|Fix ACK aggregation tracking in conservative BBR|
|1069|U-sing-shadowsocks-c2a6315dad87|A|子仓|§4 原项|Fix uninitialized padding in Shadowsocks 2022|
|1075|U-sing-shadowsocks2-5a07ac6276e6|A|子仓|§4 原项|Fix uninitialized padding in Shadowsocks 2022|
|1076|U-sing-shadowsocks2-46f0d2cda3d6|C|子仓|§4 原项|Propagate non-replay packet read errors in client packet conns|
|1077|U-sing-shadowsocks2-52ade8ab7e95|A|子仓|§4 原项|Drop invalid packets in client packet conns|
|1078|U-sing-shadowsocks2-a69d1086332b|A|子仓|§4 原项|Fix protocol input validation|
|1079|U-sing-shadowsocks2-1f9f20777fd1|A|子仓|§4 原项|Fix none method read buffer|
|1080|U-sing-shadowsocks2-0e19459406c0|F|子仓|§4 原项|Update dependencies|
|1081|U-sing-shadowsocks2-1d569c228447|D|子仓|1399|Implement read waiter for none/aead/aead-2022|
|1082|U-sing-shadowsocks2-e07da809e690|C|子仓|§4 原项|Update dependencies|
|1083|U-sing-shadowsocks2-8c657b448985|A|子仓|§4 原项|Fix pskList length check|
|1084|U-sing-shadowsocks2-42d69bf42ad0|C|子仓|§4 原项|Update dependencies|
|1085|U-sing-shadowsocks2-5d2917b29248|A|子仓|§4 原项|Fix WriteAddrPort usage|
|1086|U-sing-shadowsocks2-281c7216d13b|C|子仓|§4 原项|Update dependencies|
|1087|U-sing-shadowsocks2-ca0c6adde968|B|子仓|§4 原项|Remove stack buffer usage|
|1088|U-sing-shadowsocks2-66f019e7a606|C|子仓|§4 原项|Unwrap 4in6 address for packet conn|
|1089|U-sing-shadowsocks2-0a71173a1429|C|子仓|§4 原项|Update dependencies|
|1090|U-sing-shadowsocks2-942fbd98f846|A|子仓|§4 原项|Fix none client|
|1091|U-sing-shadowsocks2-31c05cddea4e|A|子仓|§4 原项|Fix ReadBuffer|
|1092|U-sing-shadowsocks2-23bb92c1eb97|A|子仓|§4 原项|Fix shadowstream Write|
|1093|U-sing-shadowsocks2-18b8e5920cb2|A|子仓|§4 原项|Fix aead packet ReadFrom|
|1094|U-sing-shadowsocks2-3a38f97e37cb|F|子仓|§4 原项|Update gci usage|
|1095|U-sing-shadowsocks2-72abf9c6fc83|B|子仓|§4 原项|Improve conn interface|
|1096|U-sing-shadowsocks2-9896afb7d1ba|A|子仓|§4 原项|Fix AEAD read packet|
|1097|U-sing-shadowsocks2-681c9c4ee0e9|A|子仓|§4 原项|略|
|1098|U-sing-shadowsocks2-38321e1355cc|C|子仓|§4 原项|Init commit|
|1104|U-sing-tun-d50bfc2ed814|A|子仓|关联验收|Fix lost data and lingering connections on close in the Go stack|
|1105|U-sing-tun-06b698623def|A+B|子仓|§4 原项|Fix slow transfers on lossy and high-latency links in the Go stack|
|1106|U-sing-tun-e0e2ef33ab96|A+B|子仓|§4 原项|Fix poor BBR throughput in the Go stack|
|1107|U-sing-tun-ff57fbc3f01b|C|子仓|§4 原项|Require wintun.dll next to the executable on Windows|
|1108|U-sing-tun-399e602e5448|D|子仓|1400|Add option to forward loopback destinations in the Go stack|
|1109|U-sing-tun-abd9dea54fb0|A|子仓|§4 原项|Fix IPv6 DNS hijack in iptables auto-redirect|
|1110|U-sing-tun-244f0dddd222|A|子仓|§4 原项|Fix crash when forwarding hijacked IPv6 DNS packets|
|1111|U-sing-tun-719969ddd74a|A|子仓|§4 原项|Fix large IPv6 UDP datagram loss on Darwin|
|1112|U-sing-tun-91fb1fae8360|C|子仓|§4 原项|Collect diagnostics on integration test failures|
|1113|U-sing-tun-a66cc845a0ac|C|子仓|§4 原项|Fix unstable SACK and CPU usage tests|
|1114|U-sing-tun-abbc2bafc868|A|子仓|§4 原项|Fix delayed dials before the peer MAC address is resolved|
|1115|U-sing-tun-42c02aacd634|A|子仓|§4 原项|Fix stalled IPv6 connections with large MTU on Darwin|
|1116|U-sing-tun-37323a53763f|A|子仓|§4 原项|Fix lost data at the end of streams in the Go stack|
|1117|U-sing-tun-82de8afe1756|A|子仓|§4 原项|Fix iptables auto-redirect hijacking IPv6 DNS queries from the host to itself|
|1118|U-sing-tun-d784b74065ae|A|子仓|§4 原项|Fix iptables auto-redirect hijacking replies and existing connections|
|1119|U-sing-tun-2256bf013f07|D|子仓|1401|Support batched packet reads on Windows|
|1120|U-sing-tun-7f6d0e3c94a1|D|子仓|1402|Support watching UDP egress members|
|1121|U-sing-tun-5fd2764cd5e2|D|子仓|1403|Support interface routes, memory TUN buffers and batched UDP egress|
|1122|U-sing-tun-7e9c9056f308|C|子仓|§4 原项|Add build tag to load Wintun from the executable directory|
|1123|U-sing-tun-e3b3e555f936|A|子仓|§4 原项|Fix stalled TCP relays after peer shutdown|
|1124|U-sing-tun-a54af6f629b7|D|子仓|1404|Support direct frame TUN devices in the Go stack|
|1125|U-sing-tun-05cc1572b084|C|子仓|§4 原项|Speed up and stabilize network integration tests|
|1126|U-sing-tun-3ad6517f1b4b|A|子仓|§4 原项|Fix lint failures and duplicate Go module cache restores|
|1127|U-sing-tun-c7df4b3dfdea|A|子仓|§4 原项|Fix TCP dispatch loops in the Go stack|
|1128|U-sing-tun-57437038f37c|C|子仓|§4 原项|Update TUN addresses and routes in place|
|1129|U-sing-tun-e9700490e927|C|子仓|§4 原项|Honor per-peer path MTU in the network stack|
|1130|U-sing-tun-68cf47736fca|D|子仓|1405|Extend gtcpip packet and neighbor discovery helpers|
|1131|U-sing-tun-e168d4315f36|A+B|子仓|1131|Fix forward NAT flow tables retaining memory after connection peaks|
|1132|U-sing-tun-2b24ae4e6ac8|A|子仓|§4 原项|Fix Android VPN service routing for tethered clients|
|1133|U-sing-tun-e295b5a60c34|D|子仓|1406|Add flow inspector to go stack|
|1134|U-sing-tun-6bbc3da5c149|A|子仓|§4 原项|Handle external Linux TUN descriptors in go stack|
|1135|U-sing-tun-4380d0a2746a|C|子仓|§4 原项|Apply UDP NAT backpressure to go stack|
|1136|U-sing-tun-6f5b66e24127|A|子仓|§4 原项|略|
|1137|U-sing-tun-725927124e98|A|子仓|§4 原项|略|
|1138|U-sing-tun-760ec63559bb|D|子仓|1407|Support forwarding UDP multicast in Go stack|
|1139|U-sing-tun-28190024d955|E|子仓|1408|Unify auto-redirect route address sets by family and rewrite hijacked DNS destinations|
|1140|U-sing-tun-c97bec59ddc7|A|子仓|§4 原项|Fix auto-redirect default marks and mark masks|
|1141|U-sing-tun-a6087bffceb3|F|子仓|§4 原项|Pass control function directly to ping.NewPort|
|1142|U-sing-tun-d71fd25eba8f|C|子仓|§4 原项|Disable Windows firewall before running tests in CI|
|1143|U-sing-tun-e751de22016c|D|子仓|1409|Add OpenUDPSession to Go stack|
|1144|U-sing-tun-7f5f49f282fa|C|子仓|§4 原项|Fix darwin packet tests assuming IPv6 fragment ordering and default receive buffer|
|1145|U-sing-tun-a7acc8d02c41|C|子仓|§4 原项|Fix keepalive test tripping Linux out-of-window ACK rate limit|
|1146|U-sing-tun-bfa66ee410af|A|子仓|§4 原项|Fix iptables strict route rejecting the disabled family with port unreachable|
|1147|U-sing-tun-2bb09ecadfec|C|子仓|§4 原项|Refresh UDP NAT sessions on replies|
|1148|U-sing-tun-e0960ec28c3d|A|子仓|§4 原项|略|
|1149|U-sing-tun-b09a23ff6724|A|子仓|§4 原项|Fix ICMP forwarder answering pings it cannot forward|
|1150|U-sing-tun-0cb9c2bcbba6|A|子仓|§4 原项|Fix strict_route rejecting local traffic of the disabled family|
|1151|U-sing-tun-8817dc1ec372|A|子仓|§4 原项|Fix auto-redirect DNS hijack loop and link-local DNS redirect|
|1152|U-sing-tun-98ef9961a3db|A|子仓|§4 原项|Fix iptables auto-redirect keeping foreign mark bits on Linux|
|1153|U-sing-tun-147ca237a1a7|A|子仓|§4 原项|Fix auto-redirect marks clashing with other programs|
|1154|U-sing-tun-8905fa57a2d6|A|子仓|§4 原项|Fix go stack resetting connections on tun write ENOMEM|
|1155|U-sing-tun-017b344bee43|A|子仓|§4 原项|Fix go stack engine sleeping on recoverable read errors|
|1156|U-sing-tun-b099a5803458|A|子仓|关联验收|Fix go stack keeping references into released read and arena buffers|
|1157|U-sing-tun-2ad13cdf749f|A|子仓|关联验收|Fix go stack reassembling fragments of forwarded flows|
|1158|U-sing-tun-db370afb8947|A|子仓|关联验收|Fix go stack publishing UDP tracker before attaching flow|
|1159|U-sing-tun-0a2042e8d78a|A|子仓|§4 原项|Fix system stack UDP writer ignoring headroom of downstream buffers|
|1160|U-sing-tun-45f609ac6655|B|子仓|§4 原项|Apply BufferProfile to engine, ring, and NAT capacities|
|1161|U-sing-tun-ef98884712b0|D|子仓|1410|Add native socket poller, Ethernet framing, and virtio offload to memory tun|
|1162|U-sing-tun-7e2efa8eb80a|A|子仓|§4 原项|Fix splice scratch vectors pointing into unmapped slabs|
|1163|U-sing-tun-d3b90173f17c|A|子仓|§4 原项|Fix auto-redirect not hijacking DNS from link-local sources|
|1164|U-sing-tun-29b8602b288b|A|子仓|关联验收|Fix auto-redirect routing replies of tun flows out directly|
|1165|U-sing-tun-b926adb6515a|A|子仓|§4 原项|Fix auto-redirect not capturing traffic marked by other programs|
|1166|U-sing-tun-c70e15505955|A|子仓|§4 原项|Fix uid rules silently ignored on Linux before 4.10|
|1167|U-sing-tun-aafe2625c373|A|子仓|§4 原项|Fix auto-redirect failing without nft_fib or nft_queue modules|
|1168|U-sing-tun-f9677770419a|C|子仓|§4 原项|Fall back to iptables when nftables lacks inet nat|
|1169|U-sing-tun-5487c4dcc395|A|子仓|§4 原项|Fix strict route rejecting own ICMPv6 with auto-redirect|
|1170|U-sing-tun-896233ecfe77|A|子仓|§4 原项|Fix auto-redirect reject on Linux before 5.9|
|1171|U-sing-tun-fc4327cd5566|A|子仓|§4 原项|Fix auto-redirect overwriting marks of other programs|
|1172|U-sing-tun-1126ffaa5ba5|A|子仓|关联验收|略|
|1173|U-sing-tun-5dfa9c1c2259|A|子仓|§4 原项|Fix go stack resetting connections on tun write ENOBUFS|
|1174|U-sing-tun-4c6edb3ba044|A|子仓|关联验收|Fix redirected connections hanging after auto-redirect close|
|1175|U-sing-tun-35e719bd6ced|A|子仓|关联验收|Fix auto redirect not routing replies of tun flows back into tun|
|1176|U-sing-tun-08a3bbacf1cd|A|子仓|关联验收|Fix auto redirect capturing flows to local addresses with iptables|
|1177|U-sing-tun-def1424e5c0d|A|子仓|§4 原项|Fix go stack UDP replies sharing a single IPv4 ID|
|1178|U-sing-tun-e8a9baef8975|D|子仓|1411|Add routed port support|
|1179|U-sing-tun-549dbbcc62d3|A|子仓|关联验收|Fix packets dropped after closing forward flows|
|1180|U-sing-tun-cc480d0deb82|A|子仓|§4 原项|Fix redirect port reject for TPROXY connections|
|1181|U-sing-tun-d654742f5e53|C|子仓|关联验收|Judge flows without blocking packet processing|
|1182|U-sing-tun-37a7152fa794|D|子仓|1412|Add blocking inbound write to memory tun|
|1183|U-sing-tun-41819d7cecf9|B|子仓|§4 原项|Batch loopback hairpin writes in go stack|
|1184|U-sing-tun-fd2cac55c561|E|子仓|1413|Rework forward NAT with UDP mapping and fragment support|
|1185|U-sing-tun-482d59c0e749|D|子仓|1414|Add Options.AutoRedirectOutputMarkOrDefault|
|1186|U-sing-tun-6a1693f93b7e|A|子仓|§4 原项|Fix protocol input validation|
|1187|U-sing-tun-1ddd2c88cabe|A|子仓|§4 原项|Fix packet splice reads on darwin|
|1188|U-sing-tun-f3893a0c76f9|B|子仓|§4 原项|Optimize header and NAT checksums|
|1189|U-sing-tun-65950251a691|A+B|子仓|§4 原项|Avoid allocations in checksum paths|
|1190|U-sing-tun-2a5efc3cbd04|A|子仓|§4 原项|Fix zero UDP checksum in checksum completion|
|1191|U-sing-tun-fb5bc8d5d8c0|D|子仓|1415|Add per-destination outbound queues to memory tun|
|1192|U-sing-tun-b1b928f07fa2|A|子仓|§4 原项|Fix auto-redirect interfering with bridge|
|1193|U-sing-tun-2d4c463a2605|C|子仓|§4 原项|Add ICMP error builder and IP transport protocol helper|
|1194|U-sing-tun-6535cb40f3e8|C|子仓|§4 原项|Exit go stack engine on unrecoverable read errors|
|1195|U-sing-tun-3109bb8e765c|A|子仓|§4 原项|略|
|1196|U-sing-tun-b237c6b4348c|E|子仓|1416|Refactor go stack memory|
|1197|U-sing-tun-78f891741e3f|A|子仓|§4 原项|Fix iptables DNS hijack skipped by input connmark|
|1198|U-sing-tun-0a819af252ad|D|子仓|1417|Add userspace API and improve qdisc for stack|
|1199|U-sing-tun-974c239753df|E|子仓|1418|Rework go conn concurrency|
|1200|U-sing-tun-9e3917252ed9|C|子仓|§4 原项|略|
|1201|U-sing-tun-c5130e475098|A|子仓|§4 原项|Fix go stack|
|1202|U-sing-tun-3e26f422b701|D|子仓|1419|Add go stack|
|1203|U-sing-tun-e0a3e4ef495a|A|子仓|§4 原项|Raise the utun receive buffer and derive the pending packet limit from it|
|1204|U-sing-tun-344e17072104|E|子仓|1420|Drop IPv6 packets carrying extension headers from the forward dispatcher|
|1205|U-sing-tun-21f516e8bcf6|C|子仓|§4 原项|Keep the forward packet network header as a byte slice|
|1206|U-sing-tun-ef20fd8c4e02|F|子仓|§4 原项|Add NEON checksum for arm64|
|1207|U-sing-tun-0dd23cc72604|A|子仓|§4 原项|Fix lint errors|
|1208|U-sing-tun-83f19e1fc8bd|D|子仓|1421|Implement fully functional auto redirect for Android|
|1209|U-sing-tun-09853d2cb194|A|子仓|§4 原项|Fix lint errors in NAT and auto-redirect|
|1210|U-sing-tun-580ba1550030|A|子仓|§4 原项|Fix IPv6 ping reads on Windows|
|1211|U-sing-tun-1a90cdf6be78|A+B|子仓|§4 原项|Fix TUN data corruption on Windows under high throughput|
|1212|U-sing-tun-255d762189fc|A|子仓|§4 原项|Fix hangs and crashes when creating TUN devices on Windows|
|1213|U-sing-tun-cdd2db231341|A|子仓|§4 原项|Fix unanswered TUN connections leaving through other interfaces on Windows|
|1219|U-sing-vmess-cfd88b812f47|A|子仓|关联验收|Close the VMess mux connection when its stream ends|
|1220|U-sing-vmess-561306bba469|E|子仓|1422|vless: Remove redundant closed state from Vision conn|
|1221|U-sing-vmess-5c5b8b6b1e07|D|子仓|1423|vless: Support bidirectional splice for Vision direct mode|
|1222|U-sing-vmess-389585b06e6f|A|子仓|§4 原项|Fix VMess request sent after header encoding failure|
|1223|U-sing-vmess-85fef2d8184a|A|子仓|§4 原项|Fix uninitialized padding in VMess requests and Vision|
|1224|U-sing-vmess-fbec9c294e40|A|子仓|§4 原项|Fix redundant close replies and sending to ended sessions in mux server|
|1230|U-bbolt-ea5cb2fe9f0a|E|子仓|1424|Remove stats|
|1231|U-bbolt-b2d6e2f20458|C|子仓|§4 原项|Reformat code|
|1232|U-bbolt-c0dbdf98d130|C|子仓|§4 原项|Rename module|
|1233|U-bbolt-5dc8095173eb|F|子仓|§4 原项|Add module_rename.py|
|1234|U-bbolt-8bc74c3a35cb|C|子仓|§4 原项|Downgrade go mod version|
|1235|U-bbolt-ed5b782118c8|E|子仓|1425|Remove unused|
|1236|U-bbolt-1334ba193c41|D|子仓|1426|Add remove unused script|
|1242|U-fswatch-e4effd4be707|C|子仓|§4 原项|[dependencies] Update golangci/golangci-lint-action action to v10|
|1243|U-fswatch-87532b482441|C|子仓|§4 原项|[dependencies] Update module golang.org/x/sys to v0.51.0|
|1244|U-fswatch-16040a5891aa|C|子仓|§4 原项|[dependencies] Update module golang.org/x/sys to v0.50.0|
|1250|U-gliderssh-3c435f70482b|A|子仓|§4 原项|Fix SSH session startup blocking on terminal resize|
|1256|U-sing-cloudflared-90d26f53df6a|C|子仓|§4 原项|Propagate tunnel stream closure to connection relays|
|1262|U-sing-ffi-a6fb7a20fba0|A|子仓|1262|Fix missing Apple linker dependencies and undetected binding differences between targets|
|1263|U-sing-ffi-07e678da85d2|A|子仓|1263|Fix module map conflicts between multiple Apple packages in Xcode|
|1264|U-sing-ffi-f26973132cbc|A|子仓|1264|Fix Android builds ignoring CGO_LDFLAGS|
|1265|U-sing-ffi-aebf69fa744d|D|子仓|1427|Support Go standard library overlays|
|1271|U-sing-ikev2-9048c43ef92e|E|子仓|1428|Remove overly strict validation of peers|
|1272|U-sing-ikev2-cb455528536d|A|子仓|§4 原项|略|
|1278|U-sing-mux-e0956bd0503b|A|子仓|§4 原项|Fix uninitialized padding in requests and frames|
|1279|U-sing-mux-cea218a74cf3|A|子仓|§4 原项|Fix missing destination addresses on UDP stream reads|
|1285|U-sing-openconnect-89c742e08215|A|子仓|§4 原项|Fix stalled tunnel writes blocking dead peer detection|
|1291|U-sing-shadowtls-ba0d1d119505|A/依赖|子仓|§4 原项|略|
|1297|U-sing-snell-6be4ed9421fb|A|子仓|§4 原项|Fix stalled relays over reused Snell connections|
|1303|U-sing-sstp-e0309992b8c5|A|子仓|§4 原项|略|
|1304|U-sing-sstp-ea01cc0ca99a|A|子仓|§4 原项|Fix overly strict validation rejecting compatible SSTP peers|
|1305|U-sing-sstp-7015ca634cbb|A|子仓|§4 原项|Fix lost disconnect cause after stalled SSTP writes|
|1306|U-sing-sstp-6364445b0f84|A|子仓|§4 原项|略|
|1307|U-sing-sstp-1b06ff5a4363|A|子仓|§4 原项|Fix stalled writes blocking SSTP echo timeouts|
|1313|U-sing-usbip-15aa21b7d738|A|子仓|§4 原项|Fix interrupted USB transfers and interface switching on macOS|
|1314|U-sing-usbip-546702904739|E|子仓|1429|略|
|1315|U-sing-usbip-bab083214ecb|A|子仓|§4 原项|Fix Linux USB/IP integration tests and Windows lint|
|1316|U-sing-usbip-8c7044b630de|C|子仓|§4 原项|Notify USB/IP clients of an empty initial device list|
|1317|U-sing-usbip-7b255b498dca|A|子仓|§4 原项|Fix USB control transfers interrupted by endpoint pauses on macOS|
|1318|U-sing-usbip-1dddbdd2f7b6|A|子仓|§4 原项|Fix USB control read transfers on Windows|
|1324|U-ws-0371dd8da583|C|子仓|§4 原项|dialer: add custom Host header to test|
|1325|U-ws-df1f386010e6|D|子仓|1430|dialer: support custom Host header|
