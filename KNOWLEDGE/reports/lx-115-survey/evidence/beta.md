# 上游 Beta 5/6 与 LX 的同步差额

两枚标签均为上游真实对象，处于重写分支。以下给出两侧独有提交及同主题候选。相似标题只用于检索。

|基线|两侧提交数（同步点/标签）|共同祖先|
|---|---|---|
|v1.15.0-beta.5|177 / 163|ba7ac658bdb7052cc3aeec49e6e0c732598605f2|
|v1.15.0-beta.6|170 / 168|0c61bcfc0526eb380f2067a4820e8bed58e32b61|

## v1.15.0-beta.5

|方向|SHA|摘要|
|---|---|---|
|上游标签|ce6229e3a475|Use standard library HTTP/2 by default with Go 1.27|
|上游标签|a04a53c7ce7f|Format plural list options as arrays|
|上游标签|b7e654728e5a|Implement fully functional auto redirect for Android|
|上游标签|f92c069cb140|Migrate anytls into our own library|
|上游标签|0eca0cabe9d7|Load rule-sets through mmap on iOS|
|上游标签|7ea68fd41aa1|Buffer cache file writes|
|上游标签|bc98feb679e0|Close idle connections of unreferenced outbounds and DNS servers|
|上游标签|fcedda12dba3|Improve idle connection management|
|上游标签|4a1de36cd3be|Improve process search|
|上游标签|619f2a46fd9e|Report every process sharing a socket in Linux process search|
|上游标签|df019bc0bc57|Use screen state to end device pause on iOS|
|上游标签|c529b18ce6d5|Add go TUN stack|
|上游标签|e1d8e51ac74a|Remove dependency on gVisor|
|上游标签|b0dc6e3edd23|Add tailcat support|
|上游标签|2942117063ee|Resolve Windows connection owners without scanning the TCP table|
|上游标签|587b46fc5d73|Validate IP addresses and prefixes in JSON schema|
|上游标签|90359bf5de1d|Fix DNS sniffer matching non-DNS packets|
|上游标签|59524ab52f7b|Fix Android auto-redirect routing|
|上游标签|7930ba9fe2b4|Rewrite HTTP proxy protocol|
|上游标签|f5b3dcaf1520|Add MASQUE support|
|上游标签|54b3041d69af|Add full certificate SHA-256 pinning for TLS|
|上游标签|8b7536dabb12|Fix HTTP/2 extended CONNECT with Go 1.27|
|上游标签|50d0589f5af6|Fix AnyTLS splitting UDP packets into multiple frames|
|上游标签|e4642ccce639|Fix bridge forwarding with auto-redirect|
|上游标签|19c7f5c8a362|Use Prefixable for ip_cidr rule options|
|上游标签|5ff08b3cc3fb|Add dns_server_address and dns_search_domain rule items|
|上游标签|e816b46436e5|Fix on-demand endpoint resume|
|上游标签|619132a752e0|documentation: Remove shared field defaults from MASQUE endpoints|
|上游标签|f1eef0fe81e8|Fix per-destination backpressure to endpoints|
|上游标签|f285ed8f299b|Fix protocol input validation|
|上游标签|9c3d25db97e1|Fix Xcode build cache reuse across package updates|
|上游标签|d5299a034caa|Rework forward NAT with UDP mapping and fragment support|
|上游标签|d4b3d410ac77|Remove unused DNS search expansion|
|上游标签|4d7288210906|Apply backpressure to masque inbound packets|
|上游标签|e8029182adf4|Run systemd service as root|
|上游标签|4a5b433a8f28|Remove local replace from test module|
|上游标签|bdc7e09c408e|Remove stale workflow|
|上游标签|b85549644815|Forward endpoint local flows to tun|
|上游标签|75bb2e5eacbd|Close UDP sockets when device addresses change|
|上游标签|7b212eeb02ea|Fix platform auto-redirect close order|
|上游标签|7f55616f8f13|documentation: Fix broken anchors|
|上游标签|eec2ccfd6616|Fix auto-redirect not hijacking DNS from link-local sources|
|上游标签|da4e2c81b7f9|Fix HTTP/2 and HTTP/3 proxy client connection handling|
|上游标签|314fcf641d9b|Reduce iOS rule-set startup memory and fix invalid ipset lookups|
|上游标签|3cb4526d3278|Fix DNS server address and search domain rule items|
|上游标签|7c68750f9623|Fix on-demand endpoints staying resumed while idle|
|上游标签|44d63ce21592|Set AnyTLS control frame write deadline under the write lock|
|上游标签|9be25a990321|Fix WireGuard TCP keepalive overriding the default interval|
|上游标签|88fbb389ffb0|Add explanation to HTTP/1 error responses|
|上游标签|29bd6104952c|Name sing-tun's own stack in the multi_queue error|
|上游标签|ed70164fcc1d|Fix multiplex min_streams ignored without max_connections|
|上游标签|2d04561f71f9|Remove unused listener DialContext|
|上游标签|8e0e646f052f|Require Go 1.26 and update base dependencies|
|上游标签|602352b240db|Apply Go 1.26 lint rules to testing changes|
|上游标签|23068943fb20|Update Go to 1.27.4|
|上游标签|602d8f4899f3|Update quic-go to v0.66.0|
|上游标签|77fb277fee84|Update tailscale to v1.106.1|
|上游标签|b5502fa1cb9f|Sync tailssh with tailscale v1.106.1|
|上游标签|f42459909e8a|Remove auto_redirect_tproxy_mark option from TUN inbound|
|上游标签|87fb989478cf|Unify auto-redirect route address sets by address family in TUN inbound|
|上游标签|686d2709652b|Fall back gVisor TUN stacks to sing-tun stack without with_gvisor|
|上游标签|653a4a110e0e|Deprecate numeric fallback_delay in route rules|
|上游标签|40e010787d34|Preserve valid DHCP DNS state across network resets and track bound interfaces|
|上游标签|8651df11218c|Pass ICMP control function directly to ping.NewPort in direct outbound|
|上游标签|e1610314e8b2|Multiplex platform auto-redirect JudgeFlow over a Unix socketpair|
|上游标签|bfd88e7e0a99|Persist FakeIP records synchronously via batch writes and retain failed cache flushes|
|上游标签|25eb948c0382|Unify QUIC packet codecs, Brutal pacing and raw packet I/O|
|上游标签|ad584526590e|Fix AnyTLS session control frame write deadline race|
|上游标签|5c17f65b3c73|Complete LazyConn handshakes and remove internal timeouts in ShadowTLS, Snell and VMess|
|上游标签|22782dda4a39|Update tailscale to v1.106.3|
|上游标签|2f2df0a9e7ec|Fix HTTP/2 client connection initialization and reservation release|
|上游标签|1ea10a0e4e06|Add Tailscale reauthentication|
|上游标签|6452c336aaec|Apply UDP socket buffer size to inbound listeners|
|上游标签|db6cbabef619|Fix Android platform auto-redirect VPN routes and remove redundant TUN route address filter|
|上游标签|33103557d835|Fix bridge IPv4 forwarding on Android cellular networks|
|上游标签|e4b891f0b1e8|Unify HTTP/2 client connection management for HTTP proxy, V2Ray HTTP and gRPC lite transports|
|上游标签|717d2bd408dc|Fix unbounded concurrent process scans in Linux process search|
|上游标签|d99c99e5bac0|Add static addresses and protocol options to the MASQUE client|
|上游标签|4653b57e9d67|Fix Shadowsocks inbound detours|
|上游标签|b1cc85934b11|Unify certificate provider resolution for endpoints and TLS|
|上游标签|2836ded5f27e|Share VPN DNS search domain handling|
|上游标签|965f0d703826|Add IKEv2 endpoints and DNS support|
|上游标签|6dcb1e505828|boxdd: Generate crash reports on Windows service stop timeouts|
|上游标签|d9dca753158a|Update Go to 1.27.5|
|上游标签|31424c1d8706|Fix HTTP/3 connection timeouts preventing fallback|
|上游标签|74ceb60988c2|Fix HTTP/2 proxy forwarding with Go 1.27|
|上游标签|4f9207dff4ac|Use net/http for HTTP/2 client transports|
|上游标签|a7647d7e4e5a|Use net/http for HTTP/2 servers|
|上游标签|b0bc06cf96f6|Bump version|
|上游标签|aa83408b865c|Migrate libbox bindings to sing-ffi|
|上游标签|18b2b775540f|Fix Naive inbound handling of GET and HEAD requests|
|上游标签|ec272ab4d935|Fix Naive self tests|
|上游标签|5a2f52757768|Use async DNS callbacks and native collections in libbox|
|上游标签|dec3663ab04b|Enable Naive preamble in naive outbound|
|上游标签|ee74f45ff439|Add 52-language localization|
|上游标签|bcb056d4f220|Move documentation to sing-box.sagernet.org|
|上游标签|8836bfded999|Expose static USB/IP servers in device status|
|上游标签|c9f98db6ea47|Fix HTTP/3 CONNECT timeouts preventing version fallback|
|上游标签|6a7d1ff45a10|Fix SOCKS5 UDP relay addresses and HTTP connection cleanup|
|上游标签|ba9049669c10|Fix WireGuard rebinding while idle or paused|
|上游标签|17958e4f0fe7|Fix system VPN interface naming and recovery after failed reconfiguration|
|上游标签|a8eee69f534e|Simplify system VPN interface recovery|
|上游标签|1c11b03132b6|Limit the HTTP/3 fallback timeout to opening the CONNECT stream|
|上游标签|ceafd1e46d15|Support per-user VPN address pools and authenticated routing|
|上游标签|0570918cd85b|Add Windows platform support to libbox|
|上游标签|079bd102c1ab|Unify connection queries and search in libbox|
|上游标签|c8b95d620f46|Fix libbox log subscription failing before service start|
|上游标签|27938185822c|Add multi-user service ownership to Windows libbox|
|上游标签|eb050b5fb442|Switch Windows client builds to sing-box-for-windows|
|上游标签|727776b5c4aa|Revert HTTP proxy upstream close on client read errors|
|上游标签|1879b3023f3d|Fix HTTP/2 proxy forwarding rewriting client header frames|
|上游标签|ac7147cfac5e|Remove h2c upgrade support from HTTP/2 servers|
|上游标签|f41c1eb19656|Fix HTTP/3 proxy client ignoring the default TLS handshake timeout|
|上游标签|9b11c3ebb37e|Fix daemon stream subscriptions losing service state|
|上游标签|1d9009540da2|Fix Windows service sandbox paths, stream session setup and legacy directory migration|
|上游标签|03474c57dc9e|Fix local USB sharing sessions breaking on service reload and shared connections|
|上游标签|afd8860c1997|Pass libbox data types by value and limit F-Droid exports to Android|
|上游标签|605f44761946|Fix MASQUE server losing authenticated users for client advertised routes|
|上游标签|96ab1c64cfba|Fix libbox stream sessions deadlocking on close and missing connection loss, Windows legacy settings migration, WireGuard wake packet loss and slow HTTP/3 fallback|
|上游标签|f1f7c95820d0|Add out-of-order TCP segmentation for TLS ClientHello|
|上游标签|8c44f34c03e1|Fix HTTP/3 version fallback tests|
|上游标签|da1f9cc43b7e|Add gateway MAC address matching to route and DNS rules|
|上游标签|219e83971ba5|Support CIDR prefixes in outbound bind addresses|
|上游标签|05ef0d1268c2|Support live tunnel configuration and per-peer MTU|
|上游标签|3e17a289196f|Unify VPN endpoint status and authentication|
|上游标签|6b4c1c9d537b|Add SSTP client and server endpoints|
|上游标签|23d3dfa79afd|Fix TCP dispatch loops in the Go TUN stack|
|上游标签|da1cafbb0695|Release App Store versions automatically after approval|
|上游标签|593895e9cd68|Fix stalled writes blocking SSTP and OpenConnect timeout detection|
|上游标签|3af38064f133|Fix DNS query timeouts interrupting concurrent queries|
|上游标签|7d5b5ccffc43|Fix missing UDP stream destinations and dropped empty datagrams|
|上游标签|ccb0994850d5|Rewrite the HTTP/2 tunnel client|
|上游标签|250e0857597e|Fix requests stalling after HTTP/3 fallback|
|上游标签|71d9c8a79d3d|Configure Naive receive windows and connection rotation|
|上游标签|8913b6ff87e5|Add optional connection rotation for HTTP/2 and HTTP/3 clients|
|上游标签|de8cb3b28b78|Publish NativeAOT symbols for the Windows client and service|
|上游标签|e2c6aa5056da|Add WireGuard and Tailscale sniffing|
|上游标签|976bb3752db9|Support route-only domain resolution|
|上游标签|3c983abacf3f|Add goroutine leak reports for clients|
|上游标签|c657da86bb9e|Report service shutdown timeouts in clients|
|上游标签|e9854d9bab24|Fix Tailscale SSH sessions delaying shutdown|
|上游标签|e14f5ba5a405|Fix truncated Windows reports and inbound type filtering in libbox|
|上游标签|f642b05c690e|Support F5 SAML authentication|
|上游标签|378ac25cab15|Adopt explicit USB/IP device keys and snapshot API|
|上游标签|7411ad9adf70|Replace TaildropSendSession with pull-based SendTaildropFiles|
|上游标签|407a59410eaf|Unify HTTP Host header formatting and TLS server name fallback|
|上游标签|95869c42df55|Fix stalled connection relays after peer shutdown|
|上游标签|386ae39babfc|Load Wintun from the application directory in the Windows client|
|上游标签|44c546287d93|Migrate WireGuard and Tailscale to sing-wireguard and sing-tailscale|
|上游标签|785547af6e24|Support parameterized outbound references|
|上游标签|1a1b954b5987|Support WireGuard peer and Tailscale exit node selection in outbound references|
|上游标签|54a9fce6c234|Fix missing authorization of client advertised routes in MASQUE server|
|上游标签|8f5dd6b4ad68|Deprecate allowed IPs in WireGuard peers|
|上游标签|7a1a8e1289ce|Improve WireGuard and Tailscale UDP performance|
|上游标签|c4c5776a1a81|Fix IKEv2 certificate authentication and overly strict peer validation|
|上游标签|307106fc6d84|Fix lost SSTP disconnect causes and overly strict peer validation|
|上游标签|f96ad2c450a7|Fix TUN auto-redirect hijacking, stream data loss and stalled IPv6 connections|
|上游标签|359c78b9ae8b|Fix truncated responses after half-close over SSH and Windows TLS engine|
|上游标签|d3a480c69a7d|Fix inbound TLS accepting conflicting inline and path options|
|上游标签|bd78f148b2c1|Fix large IPv6 UDP datagram loss over TUN on macOS|
|上游标签|79ebc67119d8|Fix IPv6 DNS hijack in auto-redirect on Android|
|上游标签|d5b6984aa116|Fix Tailcat ignoring dial fields for DERP connections|
|上游标签|ec013e24c229|Unify VPN endpoint and DERP server options with common option formats|
|LX 同步点|dd41fd809165|Bump version|
|LX 同步点|bbd1a6b05ca5|Publish releases to package repositories|
|LX 同步点|985373a4fb49|Name pacman and SFL packages by release track and fix pacman prerelease version order|
|LX 同步点|dd0a2108137b|Fix package installation on Linux systems without systemd|
|LX 同步点|94bd31257fd0|Fix API and Clash API accepting WebSocket connections from disallowed origins|
|LX 同步点|c2ccfd7e6e03|Fix inconsistent user order in the SSM API|
|LX 同步点|0c61bcfc0526|Fix empty DNS queries for Tailscale DERP nodes without a host name|
|LX 同步点|404d5d746671|Remove Gemfury package publishing|
|LX 同步点|cd8610640a2c|Use standard library HTTP/2 by default with Go 1.27|
|LX 同步点|1cf53eb4b76e|Format plural list options as arrays|
|LX 同步点|071056b98074|Implement fully functional auto redirect for Android|
|LX 同步点|0797627d7770|Migrate anytls into our own library|
|LX 同步点|9018ba8aa32b|Load rule-sets through mmap on iOS|
|LX 同步点|d4906b8c5f86|Buffer cache file writes|
|LX 同步点|cd7b85f4f873|Close idle connections of unreferenced outbounds and DNS servers|
|LX 同步点|8d035c9484bb|Improve idle connection management|
|LX 同步点|e4ae5cc640f6|Improve process search|
|LX 同步点|c896a3dfa3a3|Report every process sharing a socket in Linux process search|
|LX 同步点|9e81e33618fe|Use screen state to end device pause on iOS|
|LX 同步点|ab0e167c14a1|Add go TUN stack|
|LX 同步点|ea1d4fbac64c|Remove dependency on gVisor|
|LX 同步点|0dc59c0753e6|Add tailcat support|
|LX 同步点|0b0b9e884194|Resolve Windows connection owners without scanning the TCP table|
|LX 同步点|66019b502323|Validate IP addresses and prefixes in JSON schema|
|LX 同步点|55167590aa78|Fix DNS sniffer matching non-DNS packets|
|LX 同步点|18faa1fe5a6d|Fix Android auto-redirect routing|
|LX 同步点|736f6d227120|Rewrite HTTP proxy protocol|
|LX 同步点|93ac25d89987|Add MASQUE support|
|LX 同步点|d1979042cc90|Add full certificate SHA-256 pinning for TLS|
|LX 同步点|fdbdb5cad8e2|Fix HTTP/2 extended CONNECT with Go 1.27|
|LX 同步点|d61d0b24e309|Fix AnyTLS splitting UDP packets into multiple frames|
|LX 同步点|3b5ae7770963|Fix bridge forwarding with auto-redirect|
|LX 同步点|83780b4a1d6a|Use Prefixable for ip_cidr rule options|
|LX 同步点|012bf35a2522|Add dns_server_address and dns_search_domain rule items|
|LX 同步点|42566a5bf4b6|Fix on-demand endpoint resume|
|LX 同步点|61fbbb9dad96|documentation: Remove shared field defaults from MASQUE endpoints|
|LX 同步点|79039a22f24b|Fix per-destination backpressure to endpoints|
|LX 同步点|367438220fc6|Fix protocol input validation|
|LX 同步点|cb707b5fc6c4|Fix Xcode build cache reuse across package updates|
|LX 同步点|dbc7a42e7b32|Rework forward NAT with UDP mapping and fragment support|
|LX 同步点|4dac486d58f9|Remove unused DNS search expansion|
|LX 同步点|a33e0f51c9f4|Apply backpressure to masque inbound packets|
|LX 同步点|12b74e1fb222|Run systemd service as root|
|LX 同步点|3799fa74e303|Remove local replace from test module|
|LX 同步点|0b4f6772ef15|Remove stale workflow|
|LX 同步点|3c5858f695bb|Forward endpoint local flows to tun|
|LX 同步点|8021ee671a7d|Close UDP sockets when device addresses change|
|LX 同步点|afdcc3c703bd|Fix platform auto-redirect close order|
|LX 同步点|87140ee0950a|documentation: Fix broken anchors|
|LX 同步点|a359c6f2b6da|Fix auto-redirect not hijacking DNS from link-local sources|
|LX 同步点|b4311f4d3bbd|Fix HTTP/2 and HTTP/3 proxy client connection handling|
|LX 同步点|f77dc951106b|Reduce iOS rule-set startup memory and fix invalid ipset lookups|
|LX 同步点|9a23309c8321|Fix DNS server address and search domain rule items|
|LX 同步点|b12821dcbb08|Fix on-demand endpoints staying resumed while idle|
|LX 同步点|1f69a7bf3d53|Set AnyTLS control frame write deadline under the write lock|
|LX 同步点|9289671ca031|Fix WireGuard TCP keepalive overriding the default interval|
|LX 同步点|978dd58b1d18|Add explanation to HTTP/1 error responses|
|LX 同步点|dcd73f7a86e3|Name sing-tun's own stack in the multi_queue error|
|LX 同步点|3b79e280d09e|Fix multiplex min_streams ignored without max_connections|
|LX 同步点|e19fce5d7dfe|Remove unused listener DialContext|
|LX 同步点|b79ef3eaa695|Require Go 1.26 and update base dependencies|
|LX 同步点|4890364d6f88|Apply Go 1.26 lint rules to testing changes|
|LX 同步点|8f44a59c55d7|Update Go to 1.27.4|
|LX 同步点|69a243837a7b|Update quic-go to v0.66.0|
|LX 同步点|92ea9a04f411|Update tailscale to v1.106.1|
|LX 同步点|485c2f531f25|Sync tailssh with tailscale v1.106.1|
|LX 同步点|0c6b29bb955a|Remove auto_redirect_tproxy_mark option from TUN inbound|
|LX 同步点|52613a07555e|Unify auto-redirect route address sets by address family in TUN inbound|
|LX 同步点|d988b676a46a|Fall back gVisor TUN stacks to sing-tun stack without with_gvisor|
|LX 同步点|28b84435e14b|Deprecate numeric fallback_delay in route rules|
|LX 同步点|5ab7863aebec|Preserve valid DHCP DNS state across network resets and track bound interfaces|
|LX 同步点|9bbd4cb5d23a|Pass ICMP control function directly to ping.NewPort in direct outbound|
|LX 同步点|ff432d51ff65|Multiplex platform auto-redirect JudgeFlow over a Unix socketpair|
|LX 同步点|feb96698f003|Persist FakeIP records synchronously via batch writes and retain failed cache flushes|
|LX 同步点|65a820c80422|Unify QUIC packet codecs, Brutal pacing and raw packet I/O|
|LX 同步点|6ddcfb685a52|Fix AnyTLS session control frame write deadline race|
|LX 同步点|ff237b51d999|Complete LazyConn handshakes and remove internal timeouts in ShadowTLS, Snell and VMess|
|LX 同步点|b1da7d3577d7|Update tailscale to v1.106.3|
|LX 同步点|acfbc91cfc0e|Fix HTTP/2 client connection initialization and reservation release|
|LX 同步点|4db4ea92d6c5|Add Tailscale reauthentication|
|LX 同步点|1f18ded093af|Apply UDP socket buffer size to inbound listeners|
|LX 同步点|d3248cc8ca50|Fix Android platform auto-redirect VPN routes and remove redundant TUN route address filter|
|LX 同步点|c2f8209dc6fe|Fix bridge IPv4 forwarding on Android cellular networks|
|LX 同步点|35232d2e1ef8|Unify HTTP/2 client connection management for HTTP proxy, V2Ray HTTP and gRPC lite transports|
|LX 同步点|b636f4b79b97|Fix unbounded concurrent process scans in Linux process search|
|LX 同步点|1e4e09266484|Add static addresses and protocol options to the MASQUE client|
|LX 同步点|6af46f77869d|Fix Shadowsocks inbound detours|
|LX 同步点|4f4244285cad|Unify certificate provider resolution for endpoints and TLS|
|LX 同步点|3e0df81ddd9f|Share VPN DNS search domain handling|
|LX 同步点|a236f2c5bce3|Add IKEv2 endpoints and DNS support|
|LX 同步点|b20b700fabfd|boxdd: Generate crash reports on Windows service stop timeouts|
|LX 同步点|5a4526d1b63d|Update Go to 1.27.5|
|LX 同步点|e2fee832d80e|Fix HTTP/3 connection timeouts preventing fallback|
|LX 同步点|64643f6e3439|Fix HTTP/2 proxy forwarding with Go 1.27|
|LX 同步点|5fec816f2588|Use net/http for HTTP/2 client transports|
|LX 同步点|fad3f6651a97|Use net/http for HTTP/2 servers|
|LX 同步点|7e35400d47ad|Bump version|
|LX 同步点|ce1e4a5f7a6b|Migrate libbox bindings to sing-ffi|
|LX 同步点|88f2d680c722|Fix Naive inbound handling of GET and HEAD requests|
|LX 同步点|f2585d43d8cc|Fix Naive self tests|
|LX 同步点|1cf19ba385e5|Use async DNS callbacks and native collections in libbox|
|LX 同步点|21da15b5a74a|Enable Naive preamble in naive outbound|
|LX 同步点|bd08b6903f75|Add 52-language localization|
|LX 同步点|f2784a44031f|Move documentation to sing-box.sagernet.org|
|LX 同步点|3d7d70e76279|Expose static USB/IP servers in device status|
|LX 同步点|a3324067e561|Fix HTTP/3 CONNECT timeouts preventing version fallback|
|LX 同步点|a41900777049|Fix SOCKS5 UDP relay addresses and HTTP connection cleanup|
|LX 同步点|043353652c80|Fix WireGuard rebinding while idle or paused|
|LX 同步点|76b2bf1af94c|Fix system VPN interface naming and recovery after failed reconfiguration|
|LX 同步点|c2a5797b7ce8|Simplify system VPN interface recovery|
|LX 同步点|6780fd65c1a0|Limit the HTTP/3 fallback timeout to opening the CONNECT stream|
|LX 同步点|1d88c4072e44|Support per-user VPN address pools and authenticated routing|
|LX 同步点|02ddc1a49b9b|Add Windows platform support to libbox|
|LX 同步点|276c81fc936d|Unify connection queries and search in libbox|
|LX 同步点|cec24f173ab4|Fix libbox log subscription failing before service start|
|LX 同步点|14d9325d52e4|Add multi-user service ownership to Windows libbox|
|LX 同步点|8738ec7b769c|Switch Windows client builds to sing-box-for-windows|
|LX 同步点|9061d5b80489|Revert HTTP proxy upstream close on client read errors|
|LX 同步点|8abf32a1ca4a|Fix HTTP/2 proxy forwarding rewriting client header frames|
|LX 同步点|0fef74b06fc0|Remove h2c upgrade support from HTTP/2 servers|
|LX 同步点|7d01f64f3091|Fix HTTP/3 proxy client ignoring the default TLS handshake timeout|
|LX 同步点|9902f4bff607|Fix daemon stream subscriptions losing service state|
|LX 同步点|f3e2ffeed549|Fix Windows service sandbox paths, stream session setup and legacy directory migration|
|LX 同步点|5182597eb332|Fix local USB sharing sessions breaking on service reload and shared connections|
|LX 同步点|c331b7e37704|Pass libbox data types by value and limit F-Droid exports to Android|
|LX 同步点|a4baf7361524|Fix MASQUE server losing authenticated users for client advertised routes|
|LX 同步点|7c0ea2163c98|Fix libbox stream sessions deadlocking on close and missing connection loss, Windows legacy settings migration, WireGuard wake packet loss and slow HTTP/3 fallback|
|LX 同步点|7382be7bacce|Add out-of-order TCP segmentation for TLS ClientHello|
|LX 同步点|acd1326e2776|Fix HTTP/3 version fallback tests|
|LX 同步点|af6578382cd5|Add gateway MAC address matching to route and DNS rules|
|LX 同步点|1800cc11ac84|Support CIDR prefixes in outbound bind addresses|
|LX 同步点|98228c11aa8b|Support live tunnel configuration and per-peer MTU|
|LX 同步点|35336d80234a|Unify VPN endpoint status and authentication|
|LX 同步点|702e76541d17|Add SSTP client and server endpoints|
|LX 同步点|8777bbc0c1c2|Fix TCP dispatch loops in the Go TUN stack|
|LX 同步点|71a36dc305d6|Release App Store versions automatically after approval|
|LX 同步点|c0434a9283b8|Fix stalled writes blocking SSTP and OpenConnect timeout detection|
|LX 同步点|1208f08ec354|Fix DNS query timeouts interrupting concurrent queries|
|LX 同步点|68a3d2fffeb0|Fix missing UDP stream destinations and dropped empty datagrams|
|LX 同步点|b70597736e27|Rewrite the HTTP/2 tunnel client|
|LX 同步点|20d5ed2ca1d0|Fix requests stalling after HTTP/3 fallback|
|LX 同步点|e2e2a245b1e6|Configure Naive receive windows and connection rotation|
|LX 同步点|ccff3057e3bf|Add optional connection rotation for HTTP/2 and HTTP/3 clients|
|LX 同步点|39e6796f048f|Publish NativeAOT symbols for the Windows client and service|
|LX 同步点|41c6b9cfc73b|Add WireGuard and Tailscale sniffing|
|LX 同步点|b990a4df05e0|Support route-only domain resolution|
|LX 同步点|5529ea58efa9|Add goroutine leak reports for clients|
|LX 同步点|f78d3958c630|Report service shutdown timeouts in clients|
|LX 同步点|d47385bdf8c4|Fix Tailscale SSH sessions delaying shutdown|
|LX 同步点|deb301cd797e|Fix truncated Windows reports and inbound type filtering in libbox|
|LX 同步点|c6d0ea443ad6|Support F5 SAML authentication|
|LX 同步点|17ff31318d4f|Adopt explicit USB/IP device keys and snapshot API|
|LX 同步点|a4135950e7c0|Replace TaildropSendSession with pull-based SendTaildropFiles|
|LX 同步点|0f829e32fe64|Unify HTTP Host header formatting and TLS server name fallback|
|LX 同步点|69cd4bdcbd6a|Fix stalled connection relays after peer shutdown|
|LX 同步点|6868bc8019f8|Load Wintun from the application directory in the Windows client|
|LX 同步点|916921c7f991|Migrate WireGuard and Tailscale to sing-wireguard and sing-tailscale|
|LX 同步点|38cab3be5c1f|Support parameterized outbound references|
|LX 同步点|7562c17e64d3|Support WireGuard peer and Tailscale exit node selection in outbound references|
|LX 同步点|a5e8a9d92512|Fix missing authorization of client advertised routes in MASQUE server|
|LX 同步点|b5fa3376be52|Deprecate allowed IPs in WireGuard peers|
|LX 同步点|574ef4ffb90f|Improve WireGuard and Tailscale UDP performance|
|LX 同步点|d087cf393069|Fix IKEv2 certificate authentication and overly strict peer validation|
|LX 同步点|e35d05d45bb4|Fix lost SSTP disconnect causes and overly strict peer validation|
|LX 同步点|362e5e2d1033|Fix TUN auto-redirect hijacking, stream data loss and stalled IPv6 connections|
|LX 同步点|b3a595725f5a|Fix truncated responses after half-close over SSH and Windows TLS engine|
|LX 同步点|c29237bd4d55|Fix inbound TLS accepting conflicting inline and path options|
|LX 同步点|6edadaf6abaa|Fix large IPv6 UDP datagram loss over TUN on macOS|
|LX 同步点|cb190ae4e963|Fix IPv6 DNS hijack in auto-redirect on Android|
|LX 同步点|08ed2b4b0ad8|Fix Tailcat ignoring dial fields for DERP connections|
|LX 同步点|bc8634055f39|Unify VPN endpoint and DERP server options with common option formats|
|LX 同步点|060c5f051411|Fix Tailscale control connection failing after certificate issuance|
|LX 同步点|c87812c25def|Fix Tailscale peer connectivity, exit node LAN exposure and re-authentication|
|LX 同步点|cf7e1616a92e|Fix empty DNS queries for Tailscale DERP nodes without a host name in sing-tailscale|
|LX 同步点|6ac8385dd343|Fix Tailscale DERP nodes with explicit addresses unreachable while DNS is unavailable|
|LX 同步点|cee6cf1bf2f7|Enable ARM64 cryptographic extensions in Apple library builds without patching Go|
|LX 同步点|744473e94642|Add NetBird endpoint and DNS support|

## v1.15.0-beta.6

|方向|SHA|摘要|
|---|---|---|
|上游标签|3c64f871f14f|Use standard library HTTP/2 by default with Go 1.27|
|上游标签|fb98219f6001|Format plural list options as arrays|
|上游标签|eb058ee39817|Implement fully functional auto redirect for Android|
|上游标签|0717c12601eb|Migrate anytls into our own library|
|上游标签|86d2c5fb6935|Load rule-sets through mmap on iOS|
|上游标签|17f7c6f4e900|Buffer cache file writes|
|上游标签|b875c0c88910|Close idle connections of unreferenced outbounds and DNS servers|
|上游标签|c4883f126a4d|Improve idle connection management|
|上游标签|4a111c8dfd65|Improve process search|
|上游标签|397e0087c087|Report every process sharing a socket in Linux process search|
|上游标签|e3e03bf97440|Use screen state to end device pause on iOS|
|上游标签|f86ad8a9ec8e|Add go TUN stack|
|上游标签|53cf5124511d|Remove dependency on gVisor|
|上游标签|bdfdd28491c2|Add tailcat support|
|上游标签|ad5b518112e7|Resolve Windows connection owners without scanning the TCP table|
|上游标签|de73baf43811|Validate IP addresses and prefixes in JSON schema|
|上游标签|f68af6926565|Fix DNS sniffer matching non-DNS packets|
|上游标签|21fa6104883a|Fix Android auto-redirect routing|
|上游标签|b9a502b11c52|Rewrite HTTP proxy protocol|
|上游标签|4ef0aa3a72ab|Add MASQUE support|
|上游标签|257bb69b8b76|Add full certificate SHA-256 pinning for TLS|
|上游标签|eeaab72fec3e|Fix HTTP/2 extended CONNECT with Go 1.27|
|上游标签|05a8d4aadd52|Fix AnyTLS splitting UDP packets into multiple frames|
|上游标签|cca6b4ffeb85|Fix bridge forwarding with auto-redirect|
|上游标签|73e7314abced|Use Prefixable for ip_cidr rule options|
|上游标签|68a98842c091|Add dns_server_address and dns_search_domain rule items|
|上游标签|de85d4683e7b|Fix on-demand endpoint resume|
|上游标签|f8c5a607bf82|documentation: Remove shared field defaults from MASQUE endpoints|
|上游标签|0395619a0bc0|Fix per-destination backpressure to endpoints|
|上游标签|cfd22e2edc53|Fix protocol input validation|
|上游标签|1a075db9bff5|Fix Xcode build cache reuse across package updates|
|上游标签|d2b6213b07ab|Rework forward NAT with UDP mapping and fragment support|
|上游标签|fde73cbcabe2|Remove unused DNS search expansion|
|上游标签|a5ea848fa797|Apply backpressure to masque inbound packets|
|上游标签|b835b102463c|Run systemd service as root|
|上游标签|9edd8febff97|Remove local replace from test module|
|上游标签|750156480178|Remove stale workflow|
|上游标签|8885c2d68b39|Forward endpoint local flows to tun|
|上游标签|7871add117cd|Close UDP sockets when device addresses change|
|上游标签|fde8cf8f032f|Fix platform auto-redirect close order|
|上游标签|803a435f6798|documentation: Fix broken anchors|
|上游标签|075b6d93e36d|Fix auto-redirect not hijacking DNS from link-local sources|
|上游标签|a79c66feff04|Fix HTTP/2 and HTTP/3 proxy client connection handling|
|上游标签|445b719a0d33|Reduce iOS rule-set startup memory and fix invalid ipset lookups|
|上游标签|99fc125d6eb2|Fix DNS server address and search domain rule items|
|上游标签|d52969f55426|Fix on-demand endpoints staying resumed while idle|
|上游标签|bdde16266c60|Set AnyTLS control frame write deadline under the write lock|
|上游标签|7bbd9c1b7428|Fix WireGuard TCP keepalive overriding the default interval|
|上游标签|6dc5e61b5eba|Add explanation to HTTP/1 error responses|
|上游标签|6815b0f95bed|Name sing-tun's own stack in the multi_queue error|
|上游标签|1adc6fa57898|Fix multiplex min_streams ignored without max_connections|
|上游标签|863e7fc6370b|Remove unused listener DialContext|
|上游标签|224620bbbc6c|Require Go 1.26 and update base dependencies|
|上游标签|141d8ac750db|Apply Go 1.26 lint rules to testing changes|
|上游标签|a051d382c52e|Update Go to 1.27.4|
|上游标签|315b79aeb095|Update quic-go to v0.66.0|
|上游标签|d87aac63b5ab|Update tailscale to v1.106.1|
|上游标签|88fe7c6eb7df|Sync tailssh with tailscale v1.106.1|
|上游标签|806345518c92|Remove auto_redirect_tproxy_mark option from TUN inbound|
|上游标签|1336ee171af1|Unify auto-redirect route address sets by address family in TUN inbound|
|上游标签|364f18d33c49|Fall back gVisor TUN stacks to sing-tun stack without with_gvisor|
|上游标签|9f1f87ae18b5|Deprecate numeric fallback_delay in route rules|
|上游标签|21c7e4f0727a|Preserve valid DHCP DNS state across network resets and track bound interfaces|
|上游标签|0699951b9bdb|Pass ICMP control function directly to ping.NewPort in direct outbound|
|上游标签|4280150534bc|Multiplex platform auto-redirect JudgeFlow over a Unix socketpair|
|上游标签|ae0ebdee27f0|Persist FakeIP records synchronously via batch writes and retain failed cache flushes|
|上游标签|01b066db932d|Unify QUIC packet codecs, Brutal pacing and raw packet I/O|
|上游标签|7beeee6d9ca8|Fix AnyTLS session control frame write deadline race|
|上游标签|5244bc3997c2|Complete LazyConn handshakes and remove internal timeouts in ShadowTLS, Snell and VMess|
|上游标签|2d0b0fa1a5cd|Update tailscale to v1.106.3|
|上游标签|21f438189781|Fix HTTP/2 client connection initialization and reservation release|
|上游标签|7af0dc65fb68|Add Tailscale reauthentication|
|上游标签|aa61b812756b|Apply UDP socket buffer size to inbound listeners|
|上游标签|7f741b34d240|Fix Android platform auto-redirect VPN routes and remove redundant TUN route address filter|
|上游标签|d611bb81504e|Fix bridge IPv4 forwarding on Android cellular networks|
|上游标签|64e5e63ddb21|Unify HTTP/2 client connection management for HTTP proxy, V2Ray HTTP and gRPC lite transports|
|上游标签|c5ff291d11c7|Fix unbounded concurrent process scans in Linux process search|
|上游标签|3866b593f2b3|Add static addresses and protocol options to the MASQUE client|
|上游标签|63f42eb852ce|Fix Shadowsocks inbound detours|
|上游标签|ba8021c65c6e|Unify certificate provider resolution for endpoints and TLS|
|上游标签|797dc8a6d113|Share VPN DNS search domain handling|
|上游标签|85f35a54d098|Add IKEv2 endpoints and DNS support|
|上游标签|b43609663b53|boxdd: Generate crash reports on Windows service stop timeouts|
|上游标签|51d0f6cf8e92|Update Go to 1.27.5|
|上游标签|de0f2f1cc129|Fix HTTP/3 connection timeouts preventing fallback|
|上游标签|0595fae666ed|Fix HTTP/2 proxy forwarding with Go 1.27|
|上游标签|689414a9051e|Use net/http for HTTP/2 client transports|
|上游标签|9a2b34a4ea8b|Use net/http for HTTP/2 servers|
|上游标签|89f974a29004|Bump version|
|上游标签|a3055305f810|Migrate libbox bindings to sing-ffi|
|上游标签|044a57e9bd2a|Fix Naive inbound handling of GET and HEAD requests|
|上游标签|18f11fb41658|Fix Naive self tests|
|上游标签|d55ec8731eb5|Use async DNS callbacks and native collections in libbox|
|上游标签|45f60b221506|Enable Naive preamble in naive outbound|
|上游标签|e8a6adc9d761|Add 52-language localization|
|上游标签|0bd216ff627e|Move documentation to sing-box.sagernet.org|
|上游标签|990adfc4e33d|Expose static USB/IP servers in device status|
|上游标签|40d8e26bd17c|Fix HTTP/3 CONNECT timeouts preventing version fallback|
|上游标签|70b9ffee33fd|Fix SOCKS5 UDP relay addresses and HTTP connection cleanup|
|上游标签|cc598521ccf1|Fix WireGuard rebinding while idle or paused|
|上游标签|7055be3505bc|Fix system VPN interface naming and recovery after failed reconfiguration|
|上游标签|1903e459ae2d|Simplify system VPN interface recovery|
|上游标签|00e742980cf7|Limit the HTTP/3 fallback timeout to opening the CONNECT stream|
|上游标签|2cd277118cb0|Support per-user VPN address pools and authenticated routing|
|上游标签|0fc3775bcd5f|Add Windows platform support to libbox|
|上游标签|32748344a2b1|Unify connection queries and search in libbox|
|上游标签|2e2b3ad7a1ec|Fix libbox log subscription failing before service start|
|上游标签|ca885b3e9748|Add multi-user service ownership to Windows libbox|
|上游标签|69ca97b4b1d0|Switch Windows client builds to sing-box-for-windows|
|上游标签|754df7bd00c7|Revert HTTP proxy upstream close on client read errors|
|上游标签|d30cdbb70022|Fix HTTP/2 proxy forwarding rewriting client header frames|
|上游标签|93c51735bcb8|Remove h2c upgrade support from HTTP/2 servers|
|上游标签|1b20b1e7c701|Fix HTTP/3 proxy client ignoring the default TLS handshake timeout|
|上游标签|2fd23c864e01|Fix daemon stream subscriptions losing service state|
|上游标签|462717ab64eb|Fix Windows service sandbox paths, stream session setup and legacy directory migration|
|上游标签|b3510e4da01c|Fix local USB sharing sessions breaking on service reload and shared connections|
|上游标签|010ca1556103|Pass libbox data types by value and limit F-Droid exports to Android|
|上游标签|b00d211e3a5a|Fix MASQUE server losing authenticated users for client advertised routes|
|上游标签|522f17e80210|Fix libbox stream sessions deadlocking on close and missing connection loss, Windows legacy settings migration, WireGuard wake packet loss and slow HTTP/3 fallback|
|上游标签|0fa3141ab655|Add out-of-order TCP segmentation for TLS ClientHello|
|上游标签|71023263ffbc|Fix HTTP/3 version fallback tests|
|上游标签|e31dced3728a|Add gateway MAC address matching to route and DNS rules|
|上游标签|770ce17476a7|Support CIDR prefixes in outbound bind addresses|
|上游标签|9b515da901ac|Support live tunnel configuration and per-peer MTU|
|上游标签|52a8c4e1941b|Unify VPN endpoint status and authentication|
|上游标签|64dd88a7183e|Add SSTP client and server endpoints|
|上游标签|07c57f78737c|Fix TCP dispatch loops in the Go TUN stack|
|上游标签|8a0614fdf1b3|Release App Store versions automatically after approval|
|上游标签|c1a45dc9d243|Fix stalled writes blocking SSTP and OpenConnect timeout detection|
|上游标签|aa917f0c4cba|Fix DNS query timeouts interrupting concurrent queries|
|上游标签|39bdd2f5838f|Fix missing UDP stream destinations and dropped empty datagrams|
|上游标签|2309f5c8a5a5|Rewrite the HTTP/2 tunnel client|
|上游标签|d686720c91b9|Fix requests stalling after HTTP/3 fallback|
|上游标签|7f7223a4f05a|Configure Naive receive windows and connection rotation|
|上游标签|979caff721dc|Add optional connection rotation for HTTP/2 and HTTP/3 clients|
|上游标签|cf955d31ce23|Publish NativeAOT symbols for the Windows client and service|
|上游标签|d6945d421713|Add WireGuard and Tailscale sniffing|
|上游标签|66b0b8cb0793|Support route-only domain resolution|
|上游标签|81d9f2aaf3d2|Add goroutine leak reports for clients|
|上游标签|4282c8dd1b19|Report service shutdown timeouts in clients|
|上游标签|3d8762e9d37a|Fix Tailscale SSH sessions delaying shutdown|
|上游标签|391afc13876d|Fix truncated Windows reports and inbound type filtering in libbox|
|上游标签|c7d6f769a699|Support F5 SAML authentication|
|上游标签|a4f135fdf802|Adopt explicit USB/IP device keys and snapshot API|
|上游标签|d3b230ea33cb|Replace TaildropSendSession with pull-based SendTaildropFiles|
|上游标签|b4ea548c7542|Unify HTTP Host header formatting and TLS server name fallback|
|上游标签|6c33fba0beaa|Fix stalled connection relays after peer shutdown|
|上游标签|4b907393d1ab|Load Wintun from the application directory in the Windows client|
|上游标签|780feafbd76b|Migrate WireGuard and Tailscale to sing-wireguard and sing-tailscale|
|上游标签|e0ec0adbe2cf|Support parameterized outbound references|
|上游标签|0d420fed04cb|Support WireGuard peer and Tailscale exit node selection in outbound references|
|上游标签|a1e446c8bcee|Fix missing authorization of client advertised routes in MASQUE server|
|上游标签|6f1fd0b98159|Deprecate allowed IPs in WireGuard peers|
|上游标签|4058a67c6c6c|Improve WireGuard and Tailscale UDP performance|
|上游标签|96c943b21054|Fix IKEv2 certificate authentication and overly strict peer validation|
|上游标签|33239b99f952|Fix lost SSTP disconnect causes and overly strict peer validation|
|上游标签|fea7da1e1f4d|Fix TUN auto-redirect hijacking, stream data loss and stalled IPv6 connections|
|上游标签|17d5208f4631|Fix truncated responses after half-close over SSH and Windows TLS engine|
|上游标签|f081e0ed64d0|Fix inbound TLS accepting conflicting inline and path options|
|上游标签|3f264109b3e4|Fix large IPv6 UDP datagram loss over TUN on macOS|
|上游标签|9753350d2cbf|Fix IPv6 DNS hijack in auto-redirect on Android|
|上游标签|8a76d1c4b607|Fix Tailcat ignoring dial fields for DERP connections|
|上游标签|2323c48c4516|Unify VPN endpoint and DERP server options with common option formats|
|上游标签|4bfa7bc50d9a|Fix Tailscale control connection failing after certificate issuance|
|上游标签|5f31f8a8760a|Fix Tailscale peer connectivity, exit node LAN exposure and re-authentication|
|上游标签|7ab4c2f1d949|Fix empty DNS queries for Tailscale DERP nodes without a host name in sing-tailscale|
|上游标签|964677b24467|Fix Tailscale DERP nodes with explicit addresses unreachable while DNS is unavailable|
|上游标签|ad93cbc1c408|Enable ARM64 cryptographic extensions in Apple library builds without patching Go|
|LX 同步点|404d5d746671|Remove Gemfury package publishing|
|LX 同步点|cd8610640a2c|Use standard library HTTP/2 by default with Go 1.27|
|LX 同步点|1cf53eb4b76e|Format plural list options as arrays|
|LX 同步点|071056b98074|Implement fully functional auto redirect for Android|
|LX 同步点|0797627d7770|Migrate anytls into our own library|
|LX 同步点|9018ba8aa32b|Load rule-sets through mmap on iOS|
|LX 同步点|d4906b8c5f86|Buffer cache file writes|
|LX 同步点|cd7b85f4f873|Close idle connections of unreferenced outbounds and DNS servers|
|LX 同步点|8d035c9484bb|Improve idle connection management|
|LX 同步点|e4ae5cc640f6|Improve process search|
|LX 同步点|c896a3dfa3a3|Report every process sharing a socket in Linux process search|
|LX 同步点|9e81e33618fe|Use screen state to end device pause on iOS|
|LX 同步点|ab0e167c14a1|Add go TUN stack|
|LX 同步点|ea1d4fbac64c|Remove dependency on gVisor|
|LX 同步点|0dc59c0753e6|Add tailcat support|
|LX 同步点|0b0b9e884194|Resolve Windows connection owners without scanning the TCP table|
|LX 同步点|66019b502323|Validate IP addresses and prefixes in JSON schema|
|LX 同步点|55167590aa78|Fix DNS sniffer matching non-DNS packets|
|LX 同步点|18faa1fe5a6d|Fix Android auto-redirect routing|
|LX 同步点|736f6d227120|Rewrite HTTP proxy protocol|
|LX 同步点|93ac25d89987|Add MASQUE support|
|LX 同步点|d1979042cc90|Add full certificate SHA-256 pinning for TLS|
|LX 同步点|fdbdb5cad8e2|Fix HTTP/2 extended CONNECT with Go 1.27|
|LX 同步点|d61d0b24e309|Fix AnyTLS splitting UDP packets into multiple frames|
|LX 同步点|3b5ae7770963|Fix bridge forwarding with auto-redirect|
|LX 同步点|83780b4a1d6a|Use Prefixable for ip_cidr rule options|
|LX 同步点|012bf35a2522|Add dns_server_address and dns_search_domain rule items|
|LX 同步点|42566a5bf4b6|Fix on-demand endpoint resume|
|LX 同步点|61fbbb9dad96|documentation: Remove shared field defaults from MASQUE endpoints|
|LX 同步点|79039a22f24b|Fix per-destination backpressure to endpoints|
|LX 同步点|367438220fc6|Fix protocol input validation|
|LX 同步点|cb707b5fc6c4|Fix Xcode build cache reuse across package updates|
|LX 同步点|dbc7a42e7b32|Rework forward NAT with UDP mapping and fragment support|
|LX 同步点|4dac486d58f9|Remove unused DNS search expansion|
|LX 同步点|a33e0f51c9f4|Apply backpressure to masque inbound packets|
|LX 同步点|12b74e1fb222|Run systemd service as root|
|LX 同步点|3799fa74e303|Remove local replace from test module|
|LX 同步点|0b4f6772ef15|Remove stale workflow|
|LX 同步点|3c5858f695bb|Forward endpoint local flows to tun|
|LX 同步点|8021ee671a7d|Close UDP sockets when device addresses change|
|LX 同步点|afdcc3c703bd|Fix platform auto-redirect close order|
|LX 同步点|87140ee0950a|documentation: Fix broken anchors|
|LX 同步点|a359c6f2b6da|Fix auto-redirect not hijacking DNS from link-local sources|
|LX 同步点|b4311f4d3bbd|Fix HTTP/2 and HTTP/3 proxy client connection handling|
|LX 同步点|f77dc951106b|Reduce iOS rule-set startup memory and fix invalid ipset lookups|
|LX 同步点|9a23309c8321|Fix DNS server address and search domain rule items|
|LX 同步点|b12821dcbb08|Fix on-demand endpoints staying resumed while idle|
|LX 同步点|1f69a7bf3d53|Set AnyTLS control frame write deadline under the write lock|
|LX 同步点|9289671ca031|Fix WireGuard TCP keepalive overriding the default interval|
|LX 同步点|978dd58b1d18|Add explanation to HTTP/1 error responses|
|LX 同步点|dcd73f7a86e3|Name sing-tun's own stack in the multi_queue error|
|LX 同步点|3b79e280d09e|Fix multiplex min_streams ignored without max_connections|
|LX 同步点|e19fce5d7dfe|Remove unused listener DialContext|
|LX 同步点|b79ef3eaa695|Require Go 1.26 and update base dependencies|
|LX 同步点|4890364d6f88|Apply Go 1.26 lint rules to testing changes|
|LX 同步点|8f44a59c55d7|Update Go to 1.27.4|
|LX 同步点|69a243837a7b|Update quic-go to v0.66.0|
|LX 同步点|92ea9a04f411|Update tailscale to v1.106.1|
|LX 同步点|485c2f531f25|Sync tailssh with tailscale v1.106.1|
|LX 同步点|0c6b29bb955a|Remove auto_redirect_tproxy_mark option from TUN inbound|
|LX 同步点|52613a07555e|Unify auto-redirect route address sets by address family in TUN inbound|
|LX 同步点|d988b676a46a|Fall back gVisor TUN stacks to sing-tun stack without with_gvisor|
|LX 同步点|28b84435e14b|Deprecate numeric fallback_delay in route rules|
|LX 同步点|5ab7863aebec|Preserve valid DHCP DNS state across network resets and track bound interfaces|
|LX 同步点|9bbd4cb5d23a|Pass ICMP control function directly to ping.NewPort in direct outbound|
|LX 同步点|ff432d51ff65|Multiplex platform auto-redirect JudgeFlow over a Unix socketpair|
|LX 同步点|feb96698f003|Persist FakeIP records synchronously via batch writes and retain failed cache flushes|
|LX 同步点|65a820c80422|Unify QUIC packet codecs, Brutal pacing and raw packet I/O|
|LX 同步点|6ddcfb685a52|Fix AnyTLS session control frame write deadline race|
|LX 同步点|ff237b51d999|Complete LazyConn handshakes and remove internal timeouts in ShadowTLS, Snell and VMess|
|LX 同步点|b1da7d3577d7|Update tailscale to v1.106.3|
|LX 同步点|acfbc91cfc0e|Fix HTTP/2 client connection initialization and reservation release|
|LX 同步点|4db4ea92d6c5|Add Tailscale reauthentication|
|LX 同步点|1f18ded093af|Apply UDP socket buffer size to inbound listeners|
|LX 同步点|d3248cc8ca50|Fix Android platform auto-redirect VPN routes and remove redundant TUN route address filter|
|LX 同步点|c2f8209dc6fe|Fix bridge IPv4 forwarding on Android cellular networks|
|LX 同步点|35232d2e1ef8|Unify HTTP/2 client connection management for HTTP proxy, V2Ray HTTP and gRPC lite transports|
|LX 同步点|b636f4b79b97|Fix unbounded concurrent process scans in Linux process search|
|LX 同步点|1e4e09266484|Add static addresses and protocol options to the MASQUE client|
|LX 同步点|6af46f77869d|Fix Shadowsocks inbound detours|
|LX 同步点|4f4244285cad|Unify certificate provider resolution for endpoints and TLS|
|LX 同步点|3e0df81ddd9f|Share VPN DNS search domain handling|
|LX 同步点|a236f2c5bce3|Add IKEv2 endpoints and DNS support|
|LX 同步点|b20b700fabfd|boxdd: Generate crash reports on Windows service stop timeouts|
|LX 同步点|5a4526d1b63d|Update Go to 1.27.5|
|LX 同步点|e2fee832d80e|Fix HTTP/3 connection timeouts preventing fallback|
|LX 同步点|64643f6e3439|Fix HTTP/2 proxy forwarding with Go 1.27|
|LX 同步点|5fec816f2588|Use net/http for HTTP/2 client transports|
|LX 同步点|fad3f6651a97|Use net/http for HTTP/2 servers|
|LX 同步点|7e35400d47ad|Bump version|
|LX 同步点|ce1e4a5f7a6b|Migrate libbox bindings to sing-ffi|
|LX 同步点|88f2d680c722|Fix Naive inbound handling of GET and HEAD requests|
|LX 同步点|f2585d43d8cc|Fix Naive self tests|
|LX 同步点|1cf19ba385e5|Use async DNS callbacks and native collections in libbox|
|LX 同步点|21da15b5a74a|Enable Naive preamble in naive outbound|
|LX 同步点|bd08b6903f75|Add 52-language localization|
|LX 同步点|f2784a44031f|Move documentation to sing-box.sagernet.org|
|LX 同步点|3d7d70e76279|Expose static USB/IP servers in device status|
|LX 同步点|a3324067e561|Fix HTTP/3 CONNECT timeouts preventing version fallback|
|LX 同步点|a41900777049|Fix SOCKS5 UDP relay addresses and HTTP connection cleanup|
|LX 同步点|043353652c80|Fix WireGuard rebinding while idle or paused|
|LX 同步点|76b2bf1af94c|Fix system VPN interface naming and recovery after failed reconfiguration|
|LX 同步点|c2a5797b7ce8|Simplify system VPN interface recovery|
|LX 同步点|6780fd65c1a0|Limit the HTTP/3 fallback timeout to opening the CONNECT stream|
|LX 同步点|1d88c4072e44|Support per-user VPN address pools and authenticated routing|
|LX 同步点|02ddc1a49b9b|Add Windows platform support to libbox|
|LX 同步点|276c81fc936d|Unify connection queries and search in libbox|
|LX 同步点|cec24f173ab4|Fix libbox log subscription failing before service start|
|LX 同步点|14d9325d52e4|Add multi-user service ownership to Windows libbox|
|LX 同步点|8738ec7b769c|Switch Windows client builds to sing-box-for-windows|
|LX 同步点|9061d5b80489|Revert HTTP proxy upstream close on client read errors|
|LX 同步点|8abf32a1ca4a|Fix HTTP/2 proxy forwarding rewriting client header frames|
|LX 同步点|0fef74b06fc0|Remove h2c upgrade support from HTTP/2 servers|
|LX 同步点|7d01f64f3091|Fix HTTP/3 proxy client ignoring the default TLS handshake timeout|
|LX 同步点|9902f4bff607|Fix daemon stream subscriptions losing service state|
|LX 同步点|f3e2ffeed549|Fix Windows service sandbox paths, stream session setup and legacy directory migration|
|LX 同步点|5182597eb332|Fix local USB sharing sessions breaking on service reload and shared connections|
|LX 同步点|c331b7e37704|Pass libbox data types by value and limit F-Droid exports to Android|
|LX 同步点|a4baf7361524|Fix MASQUE server losing authenticated users for client advertised routes|
|LX 同步点|7c0ea2163c98|Fix libbox stream sessions deadlocking on close and missing connection loss, Windows legacy settings migration, WireGuard wake packet loss and slow HTTP/3 fallback|
|LX 同步点|7382be7bacce|Add out-of-order TCP segmentation for TLS ClientHello|
|LX 同步点|acd1326e2776|Fix HTTP/3 version fallback tests|
|LX 同步点|af6578382cd5|Add gateway MAC address matching to route and DNS rules|
|LX 同步点|1800cc11ac84|Support CIDR prefixes in outbound bind addresses|
|LX 同步点|98228c11aa8b|Support live tunnel configuration and per-peer MTU|
|LX 同步点|35336d80234a|Unify VPN endpoint status and authentication|
|LX 同步点|702e76541d17|Add SSTP client and server endpoints|
|LX 同步点|8777bbc0c1c2|Fix TCP dispatch loops in the Go TUN stack|
|LX 同步点|71a36dc305d6|Release App Store versions automatically after approval|
|LX 同步点|c0434a9283b8|Fix stalled writes blocking SSTP and OpenConnect timeout detection|
|LX 同步点|1208f08ec354|Fix DNS query timeouts interrupting concurrent queries|
|LX 同步点|68a3d2fffeb0|Fix missing UDP stream destinations and dropped empty datagrams|
|LX 同步点|b70597736e27|Rewrite the HTTP/2 tunnel client|
|LX 同步点|20d5ed2ca1d0|Fix requests stalling after HTTP/3 fallback|
|LX 同步点|e2e2a245b1e6|Configure Naive receive windows and connection rotation|
|LX 同步点|ccff3057e3bf|Add optional connection rotation for HTTP/2 and HTTP/3 clients|
|LX 同步点|39e6796f048f|Publish NativeAOT symbols for the Windows client and service|
|LX 同步点|41c6b9cfc73b|Add WireGuard and Tailscale sniffing|
|LX 同步点|b990a4df05e0|Support route-only domain resolution|
|LX 同步点|5529ea58efa9|Add goroutine leak reports for clients|
|LX 同步点|f78d3958c630|Report service shutdown timeouts in clients|
|LX 同步点|d47385bdf8c4|Fix Tailscale SSH sessions delaying shutdown|
|LX 同步点|deb301cd797e|Fix truncated Windows reports and inbound type filtering in libbox|
|LX 同步点|c6d0ea443ad6|Support F5 SAML authentication|
|LX 同步点|17ff31318d4f|Adopt explicit USB/IP device keys and snapshot API|
|LX 同步点|a4135950e7c0|Replace TaildropSendSession with pull-based SendTaildropFiles|
|LX 同步点|0f829e32fe64|Unify HTTP Host header formatting and TLS server name fallback|
|LX 同步点|69cd4bdcbd6a|Fix stalled connection relays after peer shutdown|
|LX 同步点|6868bc8019f8|Load Wintun from the application directory in the Windows client|
|LX 同步点|916921c7f991|Migrate WireGuard and Tailscale to sing-wireguard and sing-tailscale|
|LX 同步点|38cab3be5c1f|Support parameterized outbound references|
|LX 同步点|7562c17e64d3|Support WireGuard peer and Tailscale exit node selection in outbound references|
|LX 同步点|a5e8a9d92512|Fix missing authorization of client advertised routes in MASQUE server|
|LX 同步点|b5fa3376be52|Deprecate allowed IPs in WireGuard peers|
|LX 同步点|574ef4ffb90f|Improve WireGuard and Tailscale UDP performance|
|LX 同步点|d087cf393069|Fix IKEv2 certificate authentication and overly strict peer validation|
|LX 同步点|e35d05d45bb4|Fix lost SSTP disconnect causes and overly strict peer validation|
|LX 同步点|362e5e2d1033|Fix TUN auto-redirect hijacking, stream data loss and stalled IPv6 connections|
|LX 同步点|b3a595725f5a|Fix truncated responses after half-close over SSH and Windows TLS engine|
|LX 同步点|c29237bd4d55|Fix inbound TLS accepting conflicting inline and path options|
|LX 同步点|6edadaf6abaa|Fix large IPv6 UDP datagram loss over TUN on macOS|
|LX 同步点|cb190ae4e963|Fix IPv6 DNS hijack in auto-redirect on Android|
|LX 同步点|08ed2b4b0ad8|Fix Tailcat ignoring dial fields for DERP connections|
|LX 同步点|bc8634055f39|Unify VPN endpoint and DERP server options with common option formats|
|LX 同步点|060c5f051411|Fix Tailscale control connection failing after certificate issuance|
|LX 同步点|c87812c25def|Fix Tailscale peer connectivity, exit node LAN exposure and re-authentication|
|LX 同步点|cf7e1616a92e|Fix empty DNS queries for Tailscale DERP nodes without a host name in sing-tailscale|
|LX 同步点|6ac8385dd343|Fix Tailscale DERP nodes with explicit addresses unreachable while DNS is unavailable|
|LX 同步点|cee6cf1bf2f7|Enable ARM64 cryptographic extensions in Apple library builds without patching Go|
|LX 同步点|744473e94642|Add NetBird endpoint and DNS support|
