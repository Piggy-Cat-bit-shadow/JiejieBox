# 原审计 §4 关联行为复验（A 类等）

依据原审计固定报告 §4 的 509 个事件。第 4.X 和此前入升级台账的原事件继续沿用原编号；全量 D/E 分类已有映射，本表从剩余原项中选择与生命周期、实际资源、时序和消费依赖直接相关的行为。它们沿用原债务的施工义务，不能由架构升级新建一份重复实现。对象差异仅作定位，后续须按每个原行为核销。Go 版本历史和构建维护在原依赖台账管理；敏感主题略。

|复验优先级|价值|原行|原 U 编号|原问题|专题|冻结源码/消费关系|处理及验收边界|
|---|---|---|---|---|---|---|---|
|P0|高|1123|U-sing-tun-e3b3e555f936|Fix stalled TCP relays after peer shutdown|T08|消费 pin 026a7fec929e；本克隆无 Fork pin 对象，按原账/消费锁验证|单向关闭后仍存活业务的数据交付与末次释放；和 M-01/M-02 同行为核。|
|P0|高|1154|U-sing-tun-8905fa57a2d6|Fix go stack resetting connections on tun write ENOMEM|T07|消费 pin 026a7fec929e；本克隆无 Fork pin 对象，按原账/消费锁验证|Go 栈接口与平台缓冲归属；同一引擎策略、TUN read/write、后继与 M-01/M-12 共享测试。|
|P0|高|1155|U-sing-tun-017b344bee43|Fix go stack engine sleeping on recoverable read errors|T07|消费 pin 026a7fec929e；本克隆无 Fork pin 对象，按原账/消费锁验证|Go 栈接口与平台缓冲归属；同一引擎策略、TUN read/write、后继与 M-01/M-12 共享测试。|
|P0|高|1173|U-sing-tun-5dfa9c1c2259|Fix go stack resetting connections on tun write ENOBUFS|T07|消费 pin 026a7fec929e；本克隆无 Fork pin 对象，按原账/消费锁验证|Go 栈接口与平台缓冲归属；同一引擎策略、TUN read/write、后继与 M-01/M-12 共享测试。|
|P0|高|1224|U-sing-vmess-fbec9c294e40|Fix redundant close replies and sending to ended sessions in mux server|T08|消费 pin 1cd23119eab9；本克隆无 Fork pin 对象，按原账/消费锁验证|read buffer、复用和结束后的缓冲归还按真实消费及声明的 buffer contract 验。|
|P0|高|410|U-JiejieBox-69cd4bdcbd6a|Fix stalled connection relays after peer shutdown|T08|protocol/naive/inbound.go LX=官方 JJB≠官方；protocol/ssh/outbound.go LX=官方 JJB≠官方|单向关闭后仍存活业务的数据交付与末次释放；和 M-01/M-02 同行为核。|
|P0|高|427|U-JiejieBox-1208f08ec354|Fix DNS query timeouts interrupting concurrent queries|T05|dns/transport/multiplexer.go LX=官方 JJB≠官方；本地 M-03 正控已有，旧事件差额仍按原行为核|查询取消共享连接、缓存/批次提交和 DNS 绑定世代按 M-03/OWNER-02 核。|
|P0|高|428|U-JiejieBox-c0434a9283b8|Fix stalled writes blocking SSTP and OpenConnect timeout detection|T15|固定上游对象，原审计已记录差分入口；本轮未锁定非测试路径|既有协议等待/读写终态及设备配置恢复由实际 endpoint owner 验。|
|P0|高|441|U-JiejieBox-5182597eb332|Fix local USB sharing sessions breaking on service reload and shared connections|T14|experimental/libbox/command_client.go LX≠官方 JJB≠官方；experimental/libbox/command_types_usbip_local_windows.go LX=官方 JJB≠官方；冻结 JJB USB local provider 入口存在|本地 USB/Windows/Apple 客户端状态及实际桥接回调的身份与关闭。|
|P0|高|443|U-JiejieBox-9902f4bff607|Fix daemon stream subscriptions losing service state|T12|daemon/attached_service.go LX=官方 JJB≠官方；daemon/instance.go LX≠官方 JJB≠官方|客户端与服务生命周期，订阅和宿主回调换代需按实际消费验证。|
|P0|高|491|U-JiejieBox-feb96698f003|Persist FakeIP records synchronously via batch writes and retain failed cache flushes|T05|adapter/fakeip.go LX=官方 JJB≠官方；dns/transport/fakeip/memory.go LX=官方 JJB≠官方|查询取消共享连接、缓存/批次提交和 DNS 绑定世代按 M-03/OWNER-02 核。|
|P0|高|551|U-JiejieBox-d4906b8c5f86|Buffer cache file writes|T13|adapter/experimental.go LX=官方 JJB≠官方；dns/transport/fakeip/store.go LX≠官方 JJB≠官方|缓存写回批次与永久失效、owner 保证有界。|
|P1|中|1005|U-sing-box-for-apple-fa70ac20fc1c|Fix stale Wi-Fi state after macOS location permission changes|T14|跨仓原消费锁及客户端版本；行为证据保留原始范围|本地 USB/Windows/Apple 客户端状态及实际桥接回调的身份与关闭。|
|P1|中|1042|U-sing-box-for-windows-d2085bb3ae9e|Show goroutine leaks in crash reports|T12|跨仓原消费锁及客户端版本；行为证据保留原始范围|客户端与服务生命周期，订阅和宿主回调换代需按实际消费验证。|
|P1|中|1079|U-sing-shadowsocks2-1f9f20777fd1|Fix none method read buffer|T08|消费 pin 0683bfcbab71；本克隆无 Fork pin 对象，按原账/消费锁验证|read buffer、复用和结束后的缓冲归还按真实消费及声明的 buffer contract 验。|
|P1|中|1087|U-sing-shadowsocks2-ca0c6adde968|Remove stack buffer usage|T08|消费 pin 0683bfcbab71；本克隆无 Fork pin 对象，按原账/消费锁验证|read buffer、复用和结束后的缓冲归还按真实消费及声明的 buffer contract 验。|
|P1|中|1091|U-sing-shadowsocks2-31c05cddea4e|Fix ReadBuffer|T08|消费 pin 0683bfcbab71；本克隆无 Fork pin 对象，按原账/消费锁验证|read buffer、复用和结束后的缓冲归还按真实消费及声明的 buffer contract 验。|
|P1|中|1115|U-sing-tun-42c02aacd634|Fix stalled IPv6 connections with large MTU on Darwin|T07|消费 pin 026a7fec929e；本克隆无 Fork pin 对象，按原账/消费锁验证|Go 栈接口与平台缓冲归属；同一引擎策略、TUN read/write、后继与 M-01/M-12 共享测试。|
|P1|中|1159|U-sing-tun-0a2042e8d78a|Fix system stack UDP writer ignoring headroom of downstream buffers|T07|消费 pin 026a7fec929e；本克隆无 Fork pin 对象，按原账/消费锁验证|Go 栈接口与平台缓冲归属；同一引擎策略、TUN read/write、后继与 M-01/M-12 共享测试。|
|P1|中|1160|U-sing-tun-45f609ac6655|Apply BufferProfile to engine, ring, and NAT capacities|T07|消费 pin 026a7fec929e；本克隆无 Fork pin 对象，按原账/消费锁验证|Go 栈接口与平台缓冲归属；同一引擎策略、TUN read/write、后继与 M-01/M-12 共享测试。|
|P1|中|1203|U-sing-tun-e0a3e4ef495a|Raise the utun receive buffer and derive the pending packet limit from it|T07|消费 pin 026a7fec929e；本克隆无 Fork pin 对象，按原账/消费锁验证|Go 栈接口与平台缓冲归属；同一引擎策略、TUN read/write、后继与 M-01/M-12 共享测试。|
|P1|中|1212|U-sing-tun-255d762189fc|Fix hangs and crashes when creating TUN devices on Windows|T07|消费 pin 026a7fec929e；本克隆无 Fork pin 对象，按原账/消费锁验证|Go 栈接口与平台缓冲归属；同一引擎策略、TUN read/write、后继与 M-01/M-12 共享测试。|
|P1|中|1285|U-sing-openconnect-89c742e08215|Fix stalled tunnel writes blocking dead peer detection|T15|消费 pin af1e0fb9e9c7；本克隆无 Fork pin 对象，按原账/消费锁验证|既有协议等待/读写终态及设备配置恢复由实际 endpoint owner 验。|
|P1|中|1297|U-sing-snell-6be4ed9421fb|Fix stalled relays over reused Snell connections|T09|消费 pin 408285b2f496；事件非 pin 祖先，需核 patch 等价；实际 go.mod 指向 408285b2f496，6be4ed9421fb 非其祖先|已有协议复用后的读写等待和失效 carrier 责任，按独立协议消费 pin 验。|
|P1|中|1305|U-sing-sstp-7015ca634cbb|Fix lost disconnect cause after stalled SSTP writes|T15|消费 pin 7984c15784a9；事件非 pin 祖先，需核 patch 等价|既有协议等待/读写终态及设备配置恢复由实际 endpoint owner 验。|
|P1|中|400|U-JiejieBox-362e5e2d1033|Fix TUN auto-redirect hijacking, stream data loss and stalled IPv6 connections|T07|固定上游对象，原审计已记录差分入口；本轮未锁定非测试路径|Go 栈接口与平台缓冲归属；同一引擎策略、TUN read/write、后继与 M-01/M-12 共享测试。|
|P1|中|416|U-JiejieBox-d47385bdf8c4|Fix Tailscale SSH sessions delaying shutdown|T12|protocol/tailscale/tailssh/conn.go LX=官方 JJB≠官方；protocol/tailscale/tailssh/server.go LX=官方 JJB≠官方|客户端与服务生命周期，订阅和宿主回调换代需按实际消费验证。|
|P1|中|418|U-JiejieBox-5529ea58efa9|Add goroutine leak reports for clients|T12|common/leakcheck/check.go LX=官方 JJB无同路径；daemon/started_service.go LX≠官方 JJB≠官方|客户端与服务生命周期，订阅和宿主回调换代需按实际消费验证。|
|P1|中|424|U-JiejieBox-20d5ed2ca1d0|Fix requests stalling after HTTP/3 fallback|T09|common/httpclient/http3_transport.go LX=官方 JJB≠官方|H3 fallback/CONNECT 的建连期与运行期分开；数据报队列按实际消费核。|
|P1|中|454|U-JiejieBox-6780fd65c1a0|Limit the HTTP/3 fallback timeout to opening the CONNECT stream|T09|transport/http/client_h3.go LX≠官方 JJB≠官方|H3 fallback/CONNECT 的建连期与运行期分开；数据报队列按实际消费核。|
|P1|中|456|U-JiejieBox-76b2bf1af94c|Fix system VPN interface naming and recovery after failed reconfiguration|T15|protocol/ikev2/client.go LX≠官方 JJB≠官方；transport/device/system.go LX=官方 JJB≠官方|既有协议等待/读写终态及设备配置恢复由实际 endpoint owner 验。|
|P1|中|458|U-JiejieBox-a41900777049|Fix SOCKS5 UDP relay addresses and HTTP connection cleanup|T09|transport/http/forward.go LX≠官方 JJB≠官方；transport/http/server_h2.go LX≠官方 JJB≠官方|H3 fallback/CONNECT 的建连期与运行期分开；数据报队列按实际消费核。|
|P1|中|459|U-JiejieBox-a3324067e561|Fix HTTP/3 CONNECT timeouts preventing version fallback|T09|transport/http/client_h3.go LX≠官方 JJB≠官方|H3 fallback/CONNECT 的建连期与运行期分开；数据报队列按实际消费核。|
|P1|中|472|U-JiejieBox-e2fee832d80e|Fix HTTP/3 connection timeouts preventing fallback|T09|transport/http/client.go LX≠官方 JJB≠官方；transport/http/client_h3.go LX≠官方 JJB≠官方|H3 fallback/CONNECT 的建连期与运行期分开；数据报队列按实际消费核。|
|P1|中|474|U-JiejieBox-b20b700fabfd|boxdd: Generate crash reports on Windows service stop timeouts|T14|experimental/boxdd/cmd_run_windows.go LX=官方 JJB≠官方|本地 USB/Windows/Apple 客户端状态及实际桥接回调的身份与关闭。|
|P1|中|480|U-JiejieBox-b636f4b79b97|Fix unbounded concurrent process scans in Linux process search|T04|adapter/router.go LX=官方 JJB≠官方；common/process/searcher.go LX=官方 JJB≠官方|后台资源扫描和测量时序成本归自身 owner，和低功耗及事实账对照。|
|P1|中|484|U-JiejieBox-1f18ded093af|Apply UDP socket buffer size to inbound listeners|T07|common/listener/listener_udp.go LX=官方 JJB≠官方|真实 socket buffer 的消费与预算归属，按平台和流量实际验。|
|P1|中|494|U-JiejieBox-5ab7863aebec|Preserve valid DHCP DNS state across network resets and track bound interfaces|T05|dns/transport/dhcp/dhcp.go LX=官方 JJB≠官方|查询取消共享连接、缓存/批次提交和 DNS 绑定世代按 M-03/OWNER-02 核。|
|P1|中|566|U-JiejieBox-de01b8af03c9|Fix stalled OpenConnect tunnel writes blocking dead peer detection|T15|固定上游对象，原审计已记录差分入口；本轮未锁定非测试路径|既有协议等待/读写终态及设备配置恢复由实际 endpoint owner 验。|
|P1|中|576|U-JiejieBox-7543bfbbc906|Fix data race in network quality probe timing|T04|common/networkquality/networkquality.go LX=官方 JJB≠官方|后台资源扫描和测量时序成本归自身 owner，和低功耗及事实账对照。|
|P1|中|578|U-JiejieBox-83a841806790|Fix Naive inbound data loss after read timeouts|T15|protocol/naive/inbound_conn.go LX=官方 JJB≠官方|既有协议等待/读写终态及设备配置恢复由实际 endpoint owner 验。|
|P1|中|914|U-mieru-14161ed29df8|fix: API client net.Conn leak when DialContext fail|T09|跨仓原消费锁及客户端版本；行为证据保留原始范围|已有协议复用后的读写等待和失效 carrier 责任，按独立协议消费 pin 验。|
|P1|中|926|U-quic-go-80da2e178c54|Fix HTTP/3 datagrams dropped by undersized stream receive queue|T09|消费 pin c3023fb469ec；本克隆无 Fork pin 对象，按原账/消费锁验证|H3 fallback/CONNECT 的建连期与运行期分开；数据报队列按实际消费核。|
|P1|中|951|U-sing-box-for-android-b147d34010a6|Show goroutine leaks in crash reports|T12|跨仓原消费锁及客户端版本；行为证据保留原始范围|客户端与服务生命周期，订阅和宿主回调换代需按实际消费验证。|
|P1|中|953|U-sing-box-for-android-483025b41126|Fix log viewer staying in selection mode after logs are reset|T12|跨仓原消费锁及客户端版本；行为证据保留原始范围|客户端与服务生命周期，订阅和宿主回调换代需按实际消费验证。|
|P1|中|954|U-sing-box-for-android-4bdf64f7913c|Use libbox value types and fix leaked command clients, stuck Taildrop sends and lost paused logs|T12|跨仓原消费锁及客户端版本；行为证据保留原始范围|客户端与服务生命周期，订阅和宿主回调换代需按实际消费验证。|
|P1|中|986|U-sing-box-for-apple-f8c95969670a|Show leak diagnostics in crash reports|T12|跨仓原消费锁及客户端版本；行为证据保留原始范围|客户端与服务生命周期，订阅和宿主回调换代需按实际消费验证。|
