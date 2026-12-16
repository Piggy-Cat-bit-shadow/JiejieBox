# Upstream testing rewrite 2026-12-15 -> 2026-12-17: mapping appendix for the 185-row ledger

This file is an appendix for `DISPOSITION-fcb5e9cd7e..1718cc952a.md`. It is not a guard row set.

# 旧 168 行与改写后 185 行（fcb5e9cd7e..1718cc952a）对账初稿

- 旧账：`docs/fork/DISPOSITION-fcb5e9cd7e..d1abdf6e6d.md`（168 行），F0=`fcb5e9cd7e…` U0=`d1abdf6e6d…` 判树 tip `69b8b50bed…`。
- 新范围：`fcb5e9cd7e..1718cc952a` 185 行（本窗口 bounded 重测 draft），F0 与旧账相同。
- **上游已改写**：`git merge-base --is-ancestor d1abdf 1718` exit 1；merge-base(d1abdf, 1718)=`c549feb93d6e6eefaa2b58107cbc3d35e23dca3e`；`git rev-list --left-right --count d1abdf...1718` = 123 / 140。
- 集合分解：共享(同一 SHA 在两范围)=45；旧独有(1718 已不含)=123；新独有=140。45+140=185。
- patch-id 映射：旧独有 123 中 87 条与新独有中 87 条 patch-id 相同（1:1）；旧独有未匹配 36；新独有未匹配 53。明细 `rewrite-map-patchid-20261217.md`。

## 旧账分类 × 改写映射

| 旧账类别 | 共享(同 SHA) | patch-id 对应到新 | 旧独有未匹配 |
| --- | ---: | ---: | ---: |
| `MATCHED-H` | 10 | 19 | 6 |
| `UNVERIFIED` | 18 | 31 | 21 |
| `DEFERRED-PIN-CHAIN` | 14 | 0 | 7 |
| `MATCHED-R` | 2 | 7 | 2 |
| `FORK-KEPT` | 1 | 0 | 0 |
| `RE-LANDED-PARTIAL` | 0 | 30 | 0 |

## 新独有 140 的 bounded 初测（未人工判定）

{'UNVERIFIED': 102, 'MATCHED-H': 15, 'DEFERRED-PIN-CHAIN': 13, 'MATCHED-R': 10}

## 旧独有 36（平台已重写/替换或撤回的旧 SHA）

- `fd88d0c99897f2c196e80da3d217c7cda326436f` [UNVERIFIED] Migrate anytls into our own library
- `8ac2cb9a65af85f4c62d10aecf6c23022d425cdb` [UNVERIFIED] Close idle connections of unreferenced outbounds and DNS servers
- `1b5147d1f0803bdfa8842e581d370823e4acb8d0` [UNVERIFIED] Improve idle connection management
- `ea6aa37e95b17170e90a458a275acad70ba63e54` [UNVERIFIED] Add go TUN stack
- `e707fbe49d92937f7c883dacdcd92c14588befa8` [UNVERIFIED] Remove dependency on gVisor
- `650d84d34a910d84e9fdcbb9b8a17e3226e29b38` [UNVERIFIED] Add tailcat support
- `740e988d7b7dfda380d94eb1eb819b83088e2a7d` [DEFERRED-PIN-CHAIN] Fix AnyTLS splitting UDP packets into multiple frames
- `7ef95e9e694ba1a7d34baa1c343389b72328c891` [UNVERIFIED] Fix per-destination backpressure to endpoints
- `0a85009700b0cdca1b71074c725118425f38d5d5` [UNVERIFIED] Fix protocol input validation
- `59f30ed19793a9e1d07db81c5ac9781cbafb591a` [DEFERRED-PIN-CHAIN] Remove local replace from test module
- `ac496794dd40c2c2dde299c8ba6b44419bea5792` [UNVERIFIED] Forward endpoint local flows to tun
- `9c21200ee37e8739aa51e4e2b4c8fc33405248da` [DEFERRED-PIN-CHAIN] Set AnyTLS control frame write deadline under the write lock
- `6d6e4f7a0cac83ea31d7279883194863ca6ab86f` [UNVERIFIED] Fix multiplex min_streams ignored without max_connections
- `543effa47ea61609ecfecdcd06ee96d2eda2fbab` [UNVERIFIED] Require Go 1.26 and update base dependencies
- `2a4292c22567a72da50b6140ad28464f12d2a8da` [MATCHED-R] Update Go to 1.27.4
- `e9c73304df9d21caac588d49d2c42f8cc92adaaf` [UNVERIFIED] Update tailscale to v1.106.1
- `7bb8b5f9de90ef8b7d2f2a10e6920434093b4c2c` [MATCHED-H] Fix min_streams handling and bound h2mux server concurrency
- `d1c55e4c4cbbf2f52a74abd2c869e7e63aa57afc` [DEFERRED-PIN-CHAIN] Fix AnyTLS session control frame write deadline race
- `cfed9dcde812325c294ea739b00cb9516a313998` [DEFERRED-PIN-CHAIN] Complete LazyConn handshakes and remove internal timeouts in ShadowTLS, Snell and VMess
- `e19c39fde3ccd9adfc36f365c8a3a07f1bc9e7c2` [MATCHED-H] Remove speculative cipher probing from Shadowsocks2
- `46541db655c13f1166d5e93783c82ffd0bcc4881` [MATCHED-H] Fix edge rotation and stream handling in Cloudflared
- `abf484da110f594614221e4fe52b0a550796e08b` [MATCHED-H] Update tailscale to v1.106.3
- `9eec1545c3668a040674a7f996d93764ceb33857` [UNVERIFIED] Add IKEv2 endpoints and DNS support
- `b46265de3f98d9ab6b3edf9b493b244b4ebddcd0` [MATCHED-H] Use refactored OpenVPN and OpenConnect session handling
- `6ce80d6084416fdb19ca25784bc99876e4aa25d1` [MATCHED-H] Support bidirectional splice in VLESS Vision
- `b0e700902bb839c8688c1e9efb5e331f1f35b7cb` [UNVERIFIED] Migrate libbox bindings to sing-ffi
- `fe4eea6f7077e05e906774cc3ce6de71499fa8c3` [UNVERIFIED] Use async DNS callbacks and native collections in libbox
- `2c01601f7552ec1e6a8c0f02f8de430bd257c487` [MATCHED-R] documentation: Update package installation and translations
- `19a32d63d7cd0b53788830b3271b2af5a5c7e40b` [UNVERIFIED] Fix idle UDP session cleanup for Tailscale and Tailcat inbound traffic
- `aaef3df94067bb655b7c67f725796d48469daf79` [UNVERIFIED] Fix WireGuard recovery after a failed resume or rebind
- `2604e11e576df0f9ec440ccaaba1be8ccd3c5e1d` [UNVERIFIED] Fix Tailcat UDP timeout overriding longer route timeouts
- `4c8c5225c8c5fe345de7612a5a890c04012142f4` [UNVERIFIED] Retry failed WireGuard resumes on network and activity changes
- `83ac5d4eb81487d4c7e3ee4ee7406896d73815dd` [UNVERIFIED] Support per-user VPN address pools and authenticated routing
- `ac2d71773928b7cdfe72f127c5f08e73a636b9bd` [DEFERRED-PIN-CHAIN] Fix Android hotspot replies with VPN auto-redirect
- `c79d197015c0cee39a5be90eea1a9e1115323e80` [UNVERIFIED] Add Windows platform support to libbox
- `d1abdf6e6d0561fc3d7f78062ae9ed26a06d3a1b` [DEFERRED-PIN-CHAIN] Switch Windows client builds to sing-box-for-windows

## 新独有 53（无 patch-id 旧对应，待逐条判定）

- `810351fd0367971bf7dbd90772ca860b32952d7e` [draft UNVERIFIED] Fix Tailscale inbound UDP idle timeout being applied by the router
- `1d29ca92555ae057a3a05a3b53a0bee62e5172f7` [draft UNVERIFIED] Remove WireGuard resume failure tracking
- `3861f71a3c2b69da7d9ef02b7285a1994940d89e` [draft UNVERIFIED] Resolve OpenVPN server authenticated users by tunnel source address
- `a0d29e2817e4390ec7d17e1c6832517fff1b654e` [draft DEFERRED-PIN-CHAIN] Fix USB/IP transfer errors and device release on Windows, Linux and macOS
- `4ccdca6c6ac2c1d12be76abbc2a3e0034e49fd77` [draft DEFERRED-PIN-CHAIN] Fix test module dependencies out of sync with the main module
- `59c2e5a8bdf782cc416002f2d62dde99a144a1bf` [draft DEFERRED-PIN-CHAIN] Fix Linux desktop crashes when changing the system theme
- `5bc58e5ebac682eda5bce10d778204c2f67477fe` [draft UNVERIFIED] Fix truncated cloudflared HTTP responses and QUIC stream cancellation
- `275588f699241a39aacfccef906b27cb2a048c70` [draft DEFERRED-PIN-CHAIN] Hide connection status for the local Tailscale device
- `c23e2ed67b5e962dfad00f05057be49c6c0b4f51` [draft DEFERRED-PIN-CHAIN] Refresh client dependencies and support pnpm 12 in desktop builds
- `dd137b2c16edf10a7c29549cc47cf14749214751` [draft DEFERRED-PIN-CHAIN] Update Go to 1.26.12
- `198818bc6408b1b0faf7044275523bf1d6dec31c` [draft UNVERIFIED] Migrate anytls into our own library
- `2abae60f932103617318b51aeb57066c6dc71d62` [draft UNVERIFIED] Close idle connections of unreferenced outbounds and DNS servers
- `bdb023d41b22de2731e99ddd1c8038b3f7c5f72e` [draft UNVERIFIED] Improve idle connection management
- `fcdcebbe12f7fb496ddb5c4931cfea9902a9f103` [draft UNVERIFIED] Add go TUN stack
- `7c24a0e7a9f92efc53f10bf42b091de26f5bae2c` [draft UNVERIFIED] Remove dependency on gVisor
- `9a57d8c4010e9bcb1cbf6baa68726e18df71ab96` [draft UNVERIFIED] Add tailcat support
- `97ea4f889186f1cda6b39b3f2611ad6674b62eee` [draft DEFERRED-PIN-CHAIN] Fix AnyTLS splitting UDP packets into multiple frames
- `ca067ecec07b0d28ad8c7e1807dd1c0a2d396d64` [draft UNVERIFIED] Fix per-destination backpressure to endpoints
- `552f5643cb443953294149f36b08d401ed6ee844` [draft UNVERIFIED] Fix protocol input validation
- `3ca02dd2b6c37233de44933f250ac5ae773d6fad` [draft DEFERRED-PIN-CHAIN] Remove local replace from test module
- `5641404654b4c9469a16d98a4679dc9d94646357` [draft UNVERIFIED] Forward endpoint local flows to tun
- `150f4d0159890d49480f64faec7b643940445de2` [draft DEFERRED-PIN-CHAIN] Set AnyTLS control frame write deadline under the write lock
- `3c41b2c447609f4c8f66522779c4d115d894250c` [draft UNVERIFIED] Fix multiplex min_streams ignored without max_connections
- `f965ac482ad1de19998c34064dd08d720358ecb0` [draft UNVERIFIED] Require Go 1.26 and update base dependencies
- `42e334f16182049a403020266d259bb521431553` [draft MATCHED-R] Update Go to 1.27.4
- `00026a175b7044f54783e850c3c7ff2737496bff` [draft UNVERIFIED] Update tailscale to v1.106.1
- `c7bf7c130db2c10b2db0795a5dc67a87ea29ae83` [draft UNVERIFIED] Fix min_streams handling and bound h2mux server concurrency
- `b223ef90ab77d9ab14eccdbc8b168d07d870d936` [draft DEFERRED-PIN-CHAIN] Fix AnyTLS session control frame write deadline race
- `e8dc95352d271d999d9ad58f7059f00b772365e4` [draft DEFERRED-PIN-CHAIN] Complete LazyConn handshakes and remove internal timeouts in ShadowTLS, Snell and VMess
- `51d9465c67f789019c7eb45089ee436cfe259625` [draft UNVERIFIED] Remove speculative cipher probing from Shadowsocks2
- `584189629e89e2ead659301007f80c7064ad3528` [draft UNVERIFIED] Update tailscale to v1.106.3
- `69788d552660db30837662297f7a5c0f137bdfef` [draft UNVERIFIED] Add IKEv2 endpoints and DNS support
- `7bf27d8852a10d634d91c3649563a08c3680513a` [draft UNVERIFIED] Use refactored OpenVPN and OpenConnect session handling
- `61f62c1f4a7f19484130a393278b8af0cc30c747` [draft DEFERRED-PIN-CHAIN] Support bidirectional splice in VLESS Vision
- `e5cd2964c398bae526234626d6fceb00d1e6efad` [draft UNVERIFIED] Migrate libbox bindings to sing-ffi
- `20a7e866f25d99c3704882eab9b77d64fd6e6c9c` [draft UNVERIFIED] Use async DNS callbacks and native collections in libbox
- `85911fef07a67105c970c2fe933b8a801eaa3dd7` [draft MATCHED-R] documentation: Update package installation and translations
- `d7643e2994ec8cb31feb3a3682c044fb39b22d58` [draft UNVERIFIED] Fix WireGuard rebinding while idle or paused
- `be9e8602cfaa3d40661884fb4942ad3fb7310fcd` [draft UNVERIFIED] Support per-user VPN address pools and authenticated routing
- `55a6ac5a233392a3d34bced4f58ffcc74ece68c0` [draft UNVERIFIED] Add Windows platform support to libbox
- `b501c53765b887446acaf800a6f95b628972d64d` [draft DEFERRED-PIN-CHAIN] Switch Windows client builds to sing-box-for-windows
- `dd40ceeab6ee1847a5c56f68b7800c38e772ac94` [draft UNVERIFIED] Revert HTTP proxy upstream close on client read errors
- `c9d35c5131b9c1ac070f7370ca43cfeb5ddc7b87` [draft UNVERIFIED] Fix HTTP/2 proxy forwarding rewriting client header frames
- `345c3b5a1a896aaae2e4c008fe418f727d6d5d02` [draft UNVERIFIED] Remove h2c upgrade support from HTTP/2 servers
- `53ca805c8f4e4c5054e9ab6deb3adc2b68f7657e` [draft UNVERIFIED] Fix HTTP/3 proxy client ignoring the default TLS handshake timeout
- `0d26a59ac28c60654b6b1d93f1fec1903fc8ca21` [draft UNVERIFIED] Fix daemon stream subscriptions losing service state
- `e094f7434f64d5eb63bc8e3f646ea38cca86d205` [draft UNVERIFIED] Fix Windows service sandbox paths, stream session setup and legacy directory migration
- `e202dece8ae493e99f36959cb335cc14b7f8773d` [draft UNVERIFIED] Fix local USB sharing sessions breaking on service reload and shared connections
- `030a186529618e51fe3a95ebc1bda6db26d62830` [draft UNVERIFIED] Pass libbox data types by value and limit F-Droid exports to Android
- `2e5bf3094388decdd9fb859038d434145ec38d4d` [draft UNVERIFIED] Fix MASQUE server losing authenticated users for client advertised routes
- `5064134b7fda6f3418d3cc01f7783d60e1bef4b1` [draft UNVERIFIED] Fix libbox stream sessions deadlocking on close and missing connection loss, Windows legacy settings migration, WireGuard wake packet loss and slow HTTP/3 fallback
- `e53e24c33447b10d59e5daf16f72d28a5aa9c83f` [draft MATCHED-R] documentation: Recommend empty HTTPS and SVCB responses for FakeIP
- `1718cc952a3e5c5194f76040db22bdd61fd57e07` [draft UNVERIFIED] Add out-of-order TCP segmentation for TLS ClientHello


---

# Upstream testing rewrite mapping (d1abdf6e -> 1718cc95), patch-id based

- old-only: 1718..d1abdf = 123 non-merge; new-only: d1abdf..1718 = 140 non-merge
- shared patch-ids: 87; old matched: 87; new matched: 87

## old -> new (patch-id equal)

| old | subject | new |
| --- | --- | --- |
| `ad08afb2713443f3e23a90a60a6f1fc76c47cef2` | Use standard library HTTP/2 by default with Go 1.27 | ``1b60241441d7`` |
| `fd831d9af6903cba1b43610d2cf43dce177359f9` | Format plural list options as arrays | ``d8de8b6ee66b`` |
| `32ba31b972e5646ff41d678f2289954ad8b4b026` | Implement fully functional auto redirect for Android | ``ca5bcb1f83e2`` |
| `051198ca43b8b7c8cf4bfc8d5491c7777bfe5f60` | Load rule-sets through mmap on iOS | ``f21ab4d1b2b2`` |
| `e9ae727118753efae725b953247124f9eb1d906b` | Buffer cache file writes | ``7b2f464d8526`` |
| `931f1b144f3ff0ae6a3581dbec7811a984b047b4` | Improve process search | ``0a47deb382ae`` |
| `7ffb4749696972a9b53d6a20a394536feb899210` | Report every process sharing a socket in Linux process search | ``c94aba1a4832`` |
| `b49000d8cca7d34c1a1f8d91f0f5463562f2ee86` | Use screen state to end device pause on iOS | ``fc5e274221c4`` |
| `d1e29bcad39bf1f0db8d6170fd9416c8abb88b5a` | Resolve Windows connection owners without scanning the TCP table | ``5f9d8bbccd39`` |
| `425af4af972d673f2a984e29fdb7d5fff38e2d87` | Validate IP addresses and prefixes in JSON schema | ``ca082972b1cc`` |
| `cf6f1449d9b75ad9be3e89f4cfbfe84109046e20` | Fix DNS sniffer matching non-DNS packets | ``df4ca5032289`` |
| `8d0db2bf169e101405d47dcf5c4aebde0ec2ce80` | Fix Android auto-redirect routing | ``d9f0fbc3239b`` |
| `45f66b512b3cfdb0ecb5b7a58b42a42f38908bfd` | Rewrite HTTP proxy protocol | ``829053d5851f`` |
| `4b1cbc8c2d8ab96c78ea4adc98ee2c4fa994bc2f` | Add MASQUE support | ``d869b004b668`` |
| `9fe9b96026afdb14fc6ea2009258f93f311b07e7` | Add full certificate SHA-256 pinning for TLS | ``f3c962448f80`` |
| `4f1f45e01372bb60bca1f58654f46f9ec8d62d9b` | Fix HTTP/2 extended CONNECT with Go 1.27 | ``82f266de7bca`` |
| `8114b56f8239744e6a5b13fc24c39934cc016bfd` | Fix bridge forwarding with auto-redirect | ``5ccac2ed011f`` |
| `1eec7d37e848468e8ed3e0cbafb650926ab795b8` | Use Prefixable for ip_cidr rule options | ``0090e408b26d`` |
| `a3a7ee5dbfe1c8df17ff2998c011627a94060852` | Add dns_server_address and dns_search_domain rule items | ``528d96db2505`` |
| `5c8d802ba53e6520e4003dd5ae51e0cc14712b7e` | Fix on-demand endpoint resume | ``4bd3efb33050`` |
| `2a5cd7c76e5812844adad38eb4d37328e7d824f5` | documentation: Remove shared field defaults from MASQUE endpoints | ``077c7e955fad`` |
| `7054c47c2efcf9e3d2f988eba20cddd08cccf16e` | Fix Xcode build cache reuse across package updates | ``25a1c1b0ea2b`` |
| `63181d55e0f4e7048e269eb2dbab3e1aa1d7ad0b` | Rework forward NAT with UDP mapping and fragment support | ``8925f00d1a3c`` |
| `bd75a6bfba6a995dfefcdbdcfc30c3ea5ed7059f` | Remove unused DNS search expansion | ``ac6bdb21646d`` |
| `4758ebc7705271523c50efd0294eb96869ad85e7` | Apply backpressure to masque inbound packets | ``2b53fcbb4341`` |
| `664797353d4e7d1069f517b8ff3079fa8ead49cf` | Run systemd service as root | ``ffc0b27608e1`` |
| `92261e43a64d119ba5b2ddb371fe9b54c1e9350f` | Remove stale workflow | ``9632dafd699b`` |
| `cc37f3e184b953a0f9f0565598f4601f97cf465f` | Close UDP sockets when device addresses change | ``97f218aedebc`` |
| `3902e92d874ac1d9700bae7579b3426d25881e68` | Fix platform auto-redirect close order | ``5f67e0db3dce`` |
| `6d0ff365073ed705b8d0ca7237fb7c23102691ab` | documentation: Fix broken anchors | ``0522a79e1507`` |
| `466e7c59725a941b4e9e89deb7573a3b7cbaa3a9` | Fix auto-redirect not hijacking DNS from link-local sources | ``ebf9c283031e`` |
| `bbda2c92ec01baa6f51614dd81d1f0a8fc6e5c97` | Fix HTTP/2 and HTTP/3 proxy client connection handling | ``d509e21f39f9`` |
| `53238f6f088661b44529b0cf40bd07236cd028c9` | Reduce iOS rule-set startup memory and fix invalid ipset lookups | ``6060bc7f34c3`` |
| `91d31d5b0aaf92cd161da3b5c81211c3a2f9f482` | Fix DNS server address and search domain rule items | ``b71f0b245922`` |
| `7d7e9b7be2fcd84ec360501ec11ad0b37d33a8aa` | Fix on-demand endpoints staying resumed while idle | ``d1b14fd47fd9`` |
| `7437c5a014e3f5515cd42e0447281fad19dddc8f` | Fix WireGuard TCP keepalive overriding the default interval | ``65af2cca8b47`` |
| `b0584aeeaa21bc50d75f9123f5778842a30445da` | Add explanation to HTTP/1 error responses | ``eac4667306f0`` |
| `7aebc03e0e1aacb1d94df682ca3f9955ce8a7b0a` | Name sing-tun's own stack in the multi_queue error | ``dfa26b2579d7`` |
| `2e0bdd99c763be6a8429f4c85f6c3e5b73863292` | Remove unused listener DialContext | ``8ad9675a0efd`` |
| `27085fc997fb88ff756aca70a5f12c25264ae7c4` | Apply Go 1.26 lint rules to testing changes | ``44cf2821a870`` |
| `92d16606139713af3318c171c029e604049bbb70` | Update quic-go to v0.66.0 | ``35c519b738a0`` |
| `e36f5ad7f333a78583ef5465147f349e7c7db143` | Sync tailssh with tailscale v1.106.1 | ``ae1dc2230129`` |
| `86bf7ffb102b74d2dce0d6d8211355ce25e99e78` | Remove auto_redirect_tproxy_mark option from TUN inbound | ``b32af7206af3`` |
| `992250177f1c5678c3645815e2ed3adc2ce8963a` | Unify auto-redirect route address sets by address family in TUN inbound | ``9c64d4cca517`` |
| `c86e41dce21dfdd19354cc952de51311fd7b6c9b` | Fall back gVisor TUN stacks to sing-tun stack without with_gvisor | ``70e839944f54`` |
| `acf7d061cd07c37615843048b1f2531232be3af5` | Deprecate numeric fallback_delay and reject unknown fields in route-options | ``9c251421d200`` |
| `e8cafd3cb873dc69ac308278c8fc452c15ae1814` | Preserve valid DHCP DNS state across network resets and track bound interfaces | ``2b4eb1141e3a`` |
| `ac92a0b324b36a9ea41a3d48393dc05b3c3278d2` | Pass ICMP control function directly to ping.NewPort in direct outbound | ``d2996f9b9b6d`` |
| `579966846cdc36c52ecd1c9fd011465508f15cd8` | Multiplex platform auto-redirect JudgeFlow over a Unix socketpair | ``d59024d68399`` |
| `5808142311db1ff2267d941a0b632d5dad839ee7` | Persist FakeIP records synchronously via batch writes and retain failed cache flushes | ``9ed6576a02ab`` |
| `3035a24ac033450fb80c05da32bff5db75f0b00e` | Unify QUIC packet codecs, Brutal pacing and raw packet I/O | ``038c03b5dbb8`` |
| `f3a32ff6f9aa8f0e0ce7a14c9af4cc8c1375d308` | Fix HTTP/2 client connection initialization and reservation release | ``1bfe7ad7d1e6`` |
| `8d494f1977ad4e6fba78a7e2181ff278db4f5a67` | Add Tailscale reauthentication | ``4365579fa2bb`` |
| `80b02f678efc8c6d495de21f4c9e3a237c19a633` | Apply UDP socket buffer size to inbound listeners | ``7e8f54906513`` |
| `1488c0d5080022b3f808947f0db528e65d6d1bff` | Fix Android platform auto-redirect VPN routes and remove redundant TUN route address filter | ``8aab67c0c314`` |
| `bf31df797d78c1e17c8ada6dac9b96359de2b8df` | Fix bridge IPv4 forwarding on Android cellular networks | ``26e6503a11de`` |
| `8d63c6c13a05daa7b56cf4b8e576c3f03ba3aa77` | Unify HTTP/2 client connection management for HTTP proxy, V2Ray HTTP and gRPC lite transports | ``8bd89a18686f`` |
| `c76e30ecaabc0328eddaeeac5c18fb4743116aee` | Fix unbounded concurrent process scans in Linux process search | ``6ad6b404de99`` |
| `dcc009679ec9df450b87ee369839236cfbd211ad` | Add static addresses and protocol options to the MASQUE client | ``8d09156c7efc`` |
| `fac5f58852d84711e92b7cf0dac04d99ac054fff` | Fix Shadowsocks inbound detours | ``01f4337a60e7`` |
| `4c0e06822cefa94a19b97a380f8dc917466ced78` | Unify certificate provider resolution for endpoints and TLS | ``8dc95b500cc8`` |
| `38e3e7989b8eba28c62c45ca22e1b1ee9ccbca6a` | Share VPN DNS search domain handling | ``c0e19d17aa45`` |
| `715ff5fc7519307fee7db2f4582cc8643d42f819` | boxdd: Generate crash reports on Windows service stop timeouts | ``f39841e5e35e`` |
| `b148ecbe9fce1ae3316cfb128e8955888f38195d` | Update Go to 1.27.5 | ``abf737637d83`` |
| `381a90bca98277769cd1dad12e227d9de0e0130e` | Fix HTTP/3 connection timeouts preventing fallback | ``a9712da861e8`` |
| `515a5086caa74a8ef71a8dd60758e1c2d6d74871` | Fix HTTP/2 proxy forwarding with Go 1.27 | ``8a3e231fd129`` |
| `2146d42eb289a1a80651366bfe21d2841402ccec` | Use net/http for HTTP/2 client transports | ``7399d6782ecd`` |
| `503e6df179214a04fbdfbae695c037a3ec347957` | Use net/http for HTTP/2 servers | ``bc5c360cf9c7`` |
| `d9cc594348a7ebb94a6cbe8c4fd4dafe87f7b2dd` | Run HTTP proxy and MASQUE tests in CI | ``05db9094a91d`` |
| `a8fd58be03e4a1b14051ff20c19fdcd62077c93e` | Bump version | ``588cbeadf4de`` |
| `a3cf74ea2048678cbd6dd7e80be19dfced4b391e` | Fix Naive inbound handling of GET and HEAD requests | ``6a24875aae20`` |
| `a503586f555872788d87853623ee42828b0763c0` | Fix Naive self tests | ``74ccaf905922`` |
| `568639c1ad6dfc116d7ef061b914c7e83f8c340b` | Enable Naive preamble in naive outbound | ``8f7ab2982a4a`` |
| `9a5cf012d7f4fd85fb4277c8fce44759a7b1904b` | Add 52-language localization | ``3d70e82164a7`` |
| `46fa41b71e27a70e3509623cc9c6a5ebbadc027f` | Migrate documentation to Fumadocs | ``92f79d651295`` |
| `81a5cff6e03e106bd066401662ceb427a2cc7992` | documentation: Speed up builds and publishing | ``e8c5123f3b87`` |
| `8d2953364e1bdc12efe54c815a6b24c7c22969eb` | documentation: Update sponsorship and TestFlight invitation instructions | ``a989df5beb14`` |
| `fda4cbe31acff380c2279c31bd419e5f65a9fb56` | Expose static USB/IP servers in device status | ``e00b506e3784`` |
| `552c3540ed46fadccc40df4ed080007b5153397d` | documentation: Remove stale USB/IP server requirement from translations | ``4b08feffc73e`` |
| `e3bbe260ef12777c2f42e9f1675fcf642fd7a080` | Fix HTTP/3 CONNECT timeouts preventing version fallback | ``d18eac42201d`` |
| `e003d227866ed486478529eac1eb2e9619caf4f7` | Fix SOCKS5 UDP relay addresses and HTTP connection cleanup | ``25fed95b1887`` |
| `e4b77eb43c134d2340e824b2d794951323145673` | Fix system VPN interface naming and recovery after failed reconfiguration | ``816d1c0a7550`` |
| `aefb563a247bd2949422f949d13d28a50ed7dea8` | Simplify system VPN interface recovery | ``3ef44f7f2cb2`` |
| `f76754edc0ae1ff3eddbd9469f977d1dc23fcb02` | Limit the HTTP/3 fallback timeout to opening the CONNECT stream | ``53e86d3bad0b`` |
| `8568e9d97f9efcb3fa4a36736c90bad2e3ed071b` | Unify connection queries and search in libbox | ``56f041d7433e`` |
| `d5921181ac7a58caefe609bff4dc40e04664eb87` | Fix libbox log subscription failing before service start | ``3dd320d1532e`` |
| `824c0c36b5bfc007b702e468f311e97eb6e9a187` | Add multi-user service ownership to Windows libbox | ``4cd23373327f`` |

## unmatched old (36)

- `fd88d0c99897f2c196e80da3d217c7cda326436f` Migrate anytls into our own library
- `8ac2cb9a65af85f4c62d10aecf6c23022d425cdb` Close idle connections of unreferenced outbounds and DNS servers
- `1b5147d1f0803bdfa8842e581d370823e4acb8d0` Improve idle connection management
- `ea6aa37e95b17170e90a458a275acad70ba63e54` Add go TUN stack
- `e707fbe49d92937f7c883dacdcd92c14588befa8` Remove dependency on gVisor
- `650d84d34a910d84e9fdcbb9b8a17e3226e29b38` Add tailcat support
- `740e988d7b7dfda380d94eb1eb819b83088e2a7d` Fix AnyTLS splitting UDP packets into multiple frames
- `7ef95e9e694ba1a7d34baa1c343389b72328c891` Fix per-destination backpressure to endpoints
- `0a85009700b0cdca1b71074c725118425f38d5d5` Fix protocol input validation
- `59f30ed19793a9e1d07db81c5ac9781cbafb591a` Remove local replace from test module
- `ac496794dd40c2c2dde299c8ba6b44419bea5792` Forward endpoint local flows to tun
- `9c21200ee37e8739aa51e4e2b4c8fc33405248da` Set AnyTLS control frame write deadline under the write lock
- `6d6e4f7a0cac83ea31d7279883194863ca6ab86f` Fix multiplex min_streams ignored without max_connections
- `543effa47ea61609ecfecdcd06ee96d2eda2fbab` Require Go 1.26 and update base dependencies
- `2a4292c22567a72da50b6140ad28464f12d2a8da` Update Go to 1.27.4
- `e9c73304df9d21caac588d49d2c42f8cc92adaaf` Update tailscale to v1.106.1
- `7bb8b5f9de90ef8b7d2f2a10e6920434093b4c2c` Fix min_streams handling and bound h2mux server concurrency
- `d1c55e4c4cbbf2f52a74abd2c869e7e63aa57afc` Fix AnyTLS session control frame write deadline race
- `cfed9dcde812325c294ea739b00cb9516a313998` Complete LazyConn handshakes and remove internal timeouts in ShadowTLS, Snell and VMess
- `e19c39fde3ccd9adfc36f365c8a3a07f1bc9e7c2` Remove speculative cipher probing from Shadowsocks2
- `46541db655c13f1166d5e93783c82ffd0bcc4881` Fix edge rotation and stream handling in Cloudflared
- `abf484da110f594614221e4fe52b0a550796e08b` Update tailscale to v1.106.3
- `9eec1545c3668a040674a7f996d93764ceb33857` Add IKEv2 endpoints and DNS support
- `b46265de3f98d9ab6b3edf9b493b244b4ebddcd0` Use refactored OpenVPN and OpenConnect session handling
- `6ce80d6084416fdb19ca25784bc99876e4aa25d1` Support bidirectional splice in VLESS Vision
- `b0e700902bb839c8688c1e9efb5e331f1f35b7cb` Migrate libbox bindings to sing-ffi
- `fe4eea6f7077e05e906774cc3ce6de71499fa8c3` Use async DNS callbacks and native collections in libbox
- `2c01601f7552ec1e6a8c0f02f8de430bd257c487` documentation: Update package installation and translations
- `19a32d63d7cd0b53788830b3271b2af5a5c7e40b` Fix idle UDP session cleanup for Tailscale and Tailcat inbound traffic
- `aaef3df94067bb655b7c67f725796d48469daf79` Fix WireGuard recovery after a failed resume or rebind
- `2604e11e576df0f9ec440ccaaba1be8ccd3c5e1d` Fix Tailcat UDP timeout overriding longer route timeouts
- `4c8c5225c8c5fe345de7612a5a890c04012142f4` Retry failed WireGuard resumes on network and activity changes
- `83ac5d4eb81487d4c7e3ee4ee7406896d73815dd` Support per-user VPN address pools and authenticated routing
- `ac2d71773928b7cdfe72f127c5f08e73a636b9bd` Fix Android hotspot replies with VPN auto-redirect
- `c79d197015c0cee39a5be90eea1a9e1115323e80` Add Windows platform support to libbox
- `d1abdf6e6d0561fc3d7f78062ae9ed26a06d3a1b` Switch Windows client builds to sing-box-for-windows

## unmatched new (53)

- `810351fd0367971bf7dbd90772ca860b32952d7e` Fix Tailscale inbound UDP idle timeout being applied by the router
- `1d29ca92555ae057a3a05a3b53a0bee62e5172f7` Remove WireGuard resume failure tracking
- `3861f71a3c2b69da7d9ef02b7285a1994940d89e` Resolve OpenVPN server authenticated users by tunnel source address
- `a0d29e2817e4390ec7d17e1c6832517fff1b654e` Fix USB/IP transfer errors and device release on Windows, Linux and macOS
- `4ccdca6c6ac2c1d12be76abbc2a3e0034e49fd77` Fix test module dependencies out of sync with the main module
- `59c2e5a8bdf782cc416002f2d62dde99a144a1bf` Fix Linux desktop crashes when changing the system theme
- `5bc58e5ebac682eda5bce10d778204c2f67477fe` Fix truncated cloudflared HTTP responses and QUIC stream cancellation
- `275588f699241a39aacfccef906b27cb2a048c70` Hide connection status for the local Tailscale device
- `c23e2ed67b5e962dfad00f05057be49c6c0b4f51` Refresh client dependencies and support pnpm 12 in desktop builds
- `dd137b2c16edf10a7c29549cc47cf14749214751` Update Go to 1.26.12
- `198818bc6408b1b0faf7044275523bf1d6dec31c` Migrate anytls into our own library
- `2abae60f932103617318b51aeb57066c6dc71d62` Close idle connections of unreferenced outbounds and DNS servers
- `bdb023d41b22de2731e99ddd1c8038b3f7c5f72e` Improve idle connection management
- `fcdcebbe12f7fb496ddb5c4931cfea9902a9f103` Add go TUN stack
- `7c24a0e7a9f92efc53f10bf42b091de26f5bae2c` Remove dependency on gVisor
- `9a57d8c4010e9bcb1cbf6baa68726e18df71ab96` Add tailcat support
- `97ea4f889186f1cda6b39b3f2611ad6674b62eee` Fix AnyTLS splitting UDP packets into multiple frames
- `ca067ecec07b0d28ad8c7e1807dd1c0a2d396d64` Fix per-destination backpressure to endpoints
- `552f5643cb443953294149f36b08d401ed6ee844` Fix protocol input validation
- `3ca02dd2b6c37233de44933f250ac5ae773d6fad` Remove local replace from test module
- `5641404654b4c9469a16d98a4679dc9d94646357` Forward endpoint local flows to tun
- `150f4d0159890d49480f64faec7b643940445de2` Set AnyTLS control frame write deadline under the write lock
- `3c41b2c447609f4c8f66522779c4d115d894250c` Fix multiplex min_streams ignored without max_connections
- `f965ac482ad1de19998c34064dd08d720358ecb0` Require Go 1.26 and update base dependencies
- `42e334f16182049a403020266d259bb521431553` Update Go to 1.27.4
- `00026a175b7044f54783e850c3c7ff2737496bff` Update tailscale to v1.106.1
- `c7bf7c130db2c10b2db0795a5dc67a87ea29ae83` Fix min_streams handling and bound h2mux server concurrency
- `b223ef90ab77d9ab14eccdbc8b168d07d870d936` Fix AnyTLS session control frame write deadline race
- `e8dc95352d271d999d9ad58f7059f00b772365e4` Complete LazyConn handshakes and remove internal timeouts in ShadowTLS, Snell and VMess
- `51d9465c67f789019c7eb45089ee436cfe259625` Remove speculative cipher probing from Shadowsocks2
- `584189629e89e2ead659301007f80c7064ad3528` Update tailscale to v1.106.3
- `69788d552660db30837662297f7a5c0f137bdfef` Add IKEv2 endpoints and DNS support
- `7bf27d8852a10d634d91c3649563a08c3680513a` Use refactored OpenVPN and OpenConnect session handling
- `61f62c1f4a7f19484130a393278b8af0cc30c747` Support bidirectional splice in VLESS Vision
- `e5cd2964c398bae526234626d6fceb00d1e6efad` Migrate libbox bindings to sing-ffi
- `20a7e866f25d99c3704882eab9b77d64fd6e6c9c` Use async DNS callbacks and native collections in libbox
- `85911fef07a67105c970c2fe933b8a801eaa3dd7` documentation: Update package installation and translations
- `d7643e2994ec8cb31feb3a3682c044fb39b22d58` Fix WireGuard rebinding while idle or paused
- `be9e8602cfaa3d40661884fb4942ad3fb7310fcd` Support per-user VPN address pools and authenticated routing
- `55a6ac5a233392a3d34bced4f58ffcc74ece68c0` Add Windows platform support to libbox
- `b501c53765b887446acaf800a6f95b628972d64d` Switch Windows client builds to sing-box-for-windows
- `dd40ceeab6ee1847a5c56f68b7800c38e772ac94` Revert HTTP proxy upstream close on client read errors
- `c9d35c5131b9c1ac070f7370ca43cfeb5ddc7b87` Fix HTTP/2 proxy forwarding rewriting client header frames
- `345c3b5a1a896aaae2e4c008fe418f727d6d5d02` Remove h2c upgrade support from HTTP/2 servers
- `53ca805c8f4e4c5054e9ab6deb3adc2b68f7657e` Fix HTTP/3 proxy client ignoring the default TLS handshake timeout
- `0d26a59ac28c60654b6b1d93f1fec1903fc8ca21` Fix daemon stream subscriptions losing service state
- `e094f7434f64d5eb63bc8e3f646ea38cca86d205` Fix Windows service sandbox paths, stream session setup and legacy directory migration
- `e202dece8ae493e99f36959cb335cc14b7f8773d` Fix local USB sharing sessions breaking on service reload and shared connections
- `030a186529618e51fe3a95ebc1bda6db26d62830` Pass libbox data types by value and limit F-Droid exports to Android
- `2e5bf3094388decdd9fb859038d434145ec38d4d` Fix MASQUE server losing authenticated users for client advertised routes
- `5064134b7fda6f3418d3cc01f7783d60e1bef4b1` Fix libbox stream sessions deadlocking on close and missing connection loss, Windows legacy settings migration, WireGuard wake packet loss and slow HTTP/3 fallback
- `e53e24c33447b10d59e5daf16f72d28a5aa9c83f` documentation: Recommend empty HTTPS and SVCB responses for FakeIP
- `1718cc952a3e5c5194f76040db22bdd61fd57e07` Add out-of-order TCP segmentation for TLS ClientHello
