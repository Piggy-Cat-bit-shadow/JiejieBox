# 上一轮架构升级完整施工/核销队列

与原[升级台账](upgrade-ledger.md)相同的 123 个原行号和 U ID，沿优先级、性价比排序。B 类/P2 仍在本轮架构范围。施工决定与当前实现、验收独立；入口是否同官方只说明固定 blob，旧差异列是原台账的旧研究点 201f77f330 对照，其他历史与子仓关系以原证据为准。当前未逐行重新执行回归。产品另议条目存在对应独立功能/消费决策。

|P|性价比|难度|原行 / U ID|主题|消费者/入口|冻结实现状态|本轮决定|原 LX/JJB 文件差额|开工条件、处理及验收|0.1.71-fit（冻结窗口评估）|
|---|---|---|---|---|---|---|---|---|---|---|
|P0|高|中|1131 · U-sing-tun-e168d4315f36|TUN|flow_nat.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|NAT 表驻留与 1413 同批，peer 峰值后验证表、地址和定时器归零。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P0|高|高|1335 · U-JiejieBox-38cab3be5c1f|引用|adapter/endpoint/adapter.go|入口为不同对象；语义待核|接口迁移+本地契约复验|14/39 · 0/39|统一引用解析和依赖绑定，优先打通 graph → Resolve → Lease → retire。与 1334 同批，仅一个引用权威。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P0|高|高|1336 · U-JiejieBox-916921c7f991|设备|common/dialer/default.go|入口为不同对象；语义待核|接口迁移+本地契约复验|14/69 · 0/69|双后端先隔离 WG/Tailscale 设备接口。LX 2c6e1de24 使用两套子仓，按现有功能回归后再切换。见设备专题。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P0|高|高|1343 · U-JiejieBox-b70597736e27|HTTP|common/httpclient/http2_config.go|入口为不同对象；语义待核|接口迁移+本地契约复验|6/20 · 0/20|H2 隧道重写统一建连和流归还，LX 55a24ee72 将交换期限放在拨号后。先收敛 H2 内核和连接所有权，再迁真实消费者。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P0|高|高|1361 · U-JiejieBox-35232d2e1ef8|HTTP|transport/http/client.go|入口为不同对象；语义待核|接口迁移+本地契约复验|5/19 · 0/19|HTTP proxy、V2Ray HTTP、gRPC lite 统一 H2 连接管理，先核共享池的 request/stream 归还，见 HTTP 专题。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P0|高|高|1370 · U-JiejieBox-dbc7a42e7b32|TUN|protocol/masque/client.go|入口为不同对象；语义待核|接口迁移+本地契约复验|7/24 · 8/24|forward NAT 与 UDP mapping 和分片共用同一 owner。配套 1413。核平台端口池和过期回收，保留双向映射。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P0|高|高|1374 · U-JiejieBox-736f6d227120|HTTP|common/badhttp/badhttp.go|入口为不同对象；语义待核|接口迁移+本地契约复验|8/35 · 6/35|HTTP 代理重写已有共同入口，单独对照 server、client、forward 与升级路径，先修旧能力，再退重复实现。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P0|高|高|1377 · U-JiejieBox-ab0e167c14a1|TUN|adapter/network.go|入口为不同对象；语义待核|接口迁移+本地契约复验|8/17 · 4/17|Go stack 已在生产 pin，先按真实栈和平台能力做后续收敛。旧栈不回引，TUN 子账联动。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P0|高|高|1403 · U-sing-tun-5fd2764cd5e2|TUN|flow.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|接口路由、memory TUN、批量出口拆三项。与 M-12 先核缓冲和原生路径，再扩平台。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P0|高|高|1410 · U-sing-tun-ef98884712b0|TUN|flow_dispatch.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|poller、Ethernet、virtio 三类能力分开。M-12 按平台测真帧、关闭中断和队列尾包。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P0|高|中|1412 · U-sing-tun-37a7152fa794|TUN|stack_go_io_memory.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|blocking inbound write 与 transport/device/deferred.go:442 联动，满队列、取消、退出均应归还。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P0|高|高|1413 · U-sing-tun-fd2cac55c561|TUN|flow.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|1370 的子仓配套，验证 UDP mapping、分片、过期、peer 退出和多次重建。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P0|高|高|1416 · U-sing-tun-b237c6b4348c|TUN|flow_dispatch.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|内存布局演进须保留 trim receipt、交出对象和池回收，M-12 分别测逻辑字节和 backing。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P0|高|高|1418 · U-sing-tun-974c239753df|TUN|stack_go_conn.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|GoConn 并发语义与 M-01 的 FIN、超时、关闭竞争共用终态。验迟到回调及尾数据。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P0|高|中|486 · U-JiejieBox-acfbc91cfc0e|HTTP|transport/http/client_h2_wrap.go|本地已有入口，完整差额待核|接口迁移+本地契约复验|0/1 · 0/1|H2 初始化和 reservation 归还，紧跟 1361，检查失败、取消及旧代释放，避免连接槽泄漏。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P0|高|中|528 · U-JiejieBox-79039a22f24b|TUN|protocol/bridge/backend_darwin.go|入口为不同对象；语义待核|接口迁移+本地契约复验|6/23 · 2/23|目的地背压与 1415 联动，单队列繁忙不拖垮其他目的地，失败归还。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P0|高|中|549 · U-JiejieBox-8d035c9484bb|启动|adapter/endpoint.go|入口为不同对象；语义待核|接口迁移+本地契约复验|9/14 · 2/14|idle 管理对照 LX SPEC 020、JJB C-08，独立保留 reachability、活流和复用边界。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P0|高|中|840 · U-JiejieBox-a691a4402375|启动|按原事件核消费|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|跨仓/历史|Scope 迁移已存在，复核子 scope 和失败 cleanup，保留已登记清理与未完成 Start 两种终态。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|高|1004 · U-sing-box-for-apple-ad7dbb8bbe6e|启动|按原事件核消费|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|跨仓/历史|Apple NE 启动失败与停止归还，客户端桥接和 Go owner 共同验，M-14 真机。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|中|1262 · U-sing-ffi-a6fb7a20fba0|构建|按原事件核消费|跨仓/迁移路径需核实际消费|依赖与构建消费对齐|跨仓/历史|Apple 依赖链接及导出差异，核 ABI 产物与旧客户端，和 1389 同批。|FIT-LATER；先锁 schema/ABI、实际依赖或发行消费者，条件满足再定窗口|
|P1|高|中|1264 · U-sing-ffi-f26973132cbc|构建|按原事件核消费|跨仓/迁移路径需核实际消费|依赖与构建消费对齐|跨仓/历史|Android CGO 参数实际生效，核 producer、双 ABI 和消费者。|FIT-LATER；先锁 schema/ABI、实际依赖或发行消费者，条件满足再定窗口|
|P1|高|中|1332 · U-JiejieBox-bc8634055f39|配置|option/ikev2.go|入口为不同对象；语义待核|兼容迁移/核销|4/10 · 0/10|VPN/DERP 字段共用解析，先对照 option/masque.go 与 option/wireguard.go，复用现有选项类型。旧 JSON、默认值、序列化与客户端回读一致。|FIT-LATER；先锁 schema/ABI、实际依赖或发行消费者，条件满足再定窗口|
|P1|高|高|1334 · U-JiejieBox-7562c17e64d3|引用|option/endpoint.go|入口为不同对象；语义待核|接口迁移+本地契约复验|5/8 · 0/8|参数引用选 peer/出口，先做现有 endpoint 的独立引用解析，旧 tag 继续有效，换组/换代时 lease 能释放。见引用专题。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|中|1338 · U-JiejieBox-a4135950e7c0|桥接|daemon/started_service_taildrop.go|入口为不同对象；语义待核|实际消费者兼容对齐|3/4 · 0/4|daemon/started_service_taildrop.go:169 已有拉取入口，核旧发送对象是否仍由客户端持有。端到端取消、部分失败和重复结束。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|中|1340 · U-JiejieBox-b990a4df05e0|引用|adapter/inbound.go|入口为不同对象；语义待核|接口迁移+本地契约复验|6/9 · 0/9|仅路由解析需与目的地址解析分离，核 common/dialer/destination_ownership.go、route/route.go 与 DNS 归属。按域名策略和真实拨号对照。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|中|1342 · U-JiejieBox-ccff3057e3bf|HTTP|common/httpclient/apple_transport_darwin.go|入口为不同对象；语义待核|接口迁移+本地契约复验|6/16 · 0/16|连接轮换与活跃请求排空。common/httpclient/managed_transport.go:58–160 已有 epoch，先在单一池验证达到阈值后拒接新请求、旧 body 继续。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P1|高|高|1346 · U-JiejieBox-98228c11aa8b|设备|protocol/bridge/backend_darwin.go|入口为不同对象；语义待核|接口迁移+本地契约复验|3/8 · 1/8|运行中变更和 per-peer MTU 分开，transport/device/deferred.go:417 为配置入口。先验同代 mtu 更新及失败补偿。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|高|中|1352 · U-JiejieBox-276c81fc936d|桥接|experimental/libbox/command_connections.go|入口为不同对象；语义待核|实际消费者兼容对齐|2/2 · 0/2|experimental/libbox/command_connections.go:30 已有 Query，核筛选、排序、分页语义，旧客户端迁移与事件丢失恢复。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|高|1357 · U-JiejieBox-ce1e4a5f7a6b|桥接|cmd/internal/build_libbox/main.go|本地已有入口，完整差额待核|实际消费者兼容对齐|7/42 · 22/42|JJB 28d3e157fc 已迁 sing-ffi，核生成器与消费 pin，先对照 Android/Apple 导出、对象归还及旧调用。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|中|1359 · U-JiejieBox-4f4244285cad|配置|box.go|入口为不同对象；语义待核|兼容迁移/核销|1/1 · 0/1|统一 provider 解析入口，JJB 51f7296085 已收敛 Resolve。核 endpoint 引用、失效和重载，敏感细节略。|FIT-LATER；先锁 schema/ABI、实际依赖或发行消费者，条件满足再定窗口|
|P1|高|高|1363 · U-JiejieBox-65a820c80422|QUIC|common/httpclient/http3_transport.go|入口为不同对象；语义待核|兼容迁移/核销|2/8 · 0/8|packet codec、pacing、raw IO 分拆。先在现有 quic-go/sing-quic pin 证明 datagram 边界、地址、共享 socket 与 fallback。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P1|高|中|1365 · U-JiejieBox-52613a07555e|TUN|protocol/tun/inbound.go|入口为不同对象；语义待核|接口迁移+本地契约复验|1/2 · 0/2|IPv4/IPv6 redirect 集合独立，protocol/tun/inbound.go:1433 上下文，验证双栈与切网、同族地址更新。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|高|高|1373 · U-JiejieBox-93ac25d89987|HTTP|constant/proxy.go|入口为不同对象；语义待核|接口迁移+本地契约复验|16/48 · 4/48|JJB 已有 CONNECT-IP，核协议覆盖与 upstream 适配边界。LX SPEC 110 后续见 MASQUE 专题。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P1|高|中|1376 · U-JiejieBox-ea1d4fbac64c|TUN|cmd/internal/build_libbox/main.go|本地已有入口，完整差额待核|接口迁移+本地契约复验|10/53 · 5/53|退役 gVisor 已落实到产品标签，核依赖图剩余间接引用，保留无标签构建和设备路径验证。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|高|中|1378 · U-JiejieBox-0797627d7770|桥接|按原事件核消费|跨仓/迁移路径需核实际消费|实际消费者兼容对齐|跨仓/历史|AnyTLS 已独立消费，当前 73917437d02b，M-11 归还与期限为核销条件。以源码和消费者为准。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|高|1379 · U-JiejieBox-071056b98074|TUN|adapter/platform.go|入口为不同对象；语义待核|接口迁移+本地契约复验|4/16 · 4/16|Android auto redirect 与 1388、1421 同批，先核 prepare → Start → Close 和系统 VPN 路由，平台回归。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|高|中|1381 · U-JiejieBox-e996c9b79f6a|DNS|dns/transport/multiplexer.go|入口为不同对象；语义待核|兼容迁移/核销|0/1 · 0/1|多路复用 DNS 取消默认闲置期限，核 R6 lease 与最后持有者退出。M-03 已独立施工，先测慢 sibling 及过期连接复用。|FIT-WITH-COORDINATION；共享连接与 M-03 消费接口|
|P1|高|中|1383 · U-sing-36ef201ba833|配置|按原事件核消费|跨仓/迁移路径需核实际消费|兼容迁移/核销|跨仓/历史|sing filemanager 原子写，优先对照 common/configtx/commit.go 和 artifact/store.go。文件与目录持久化、失败回滚。|FIT-LATER；先锁 schema/ABI、实际依赖或发行消费者，条件满足再定窗口|
|P1|高|中|1384 · U-sing-box-for-android-fd67c7940014|桥接|按原事件核消费|跨仓/迁移路径需核实际消费|实际消费者兼容对齐|跨仓/历史|Android Taildrop 对齐 1338，固定 ed0a2512。验证 Kotlin 取消、旧对象释放和双 ABI。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|高|1388 · U-sing-box-for-android-0eb128d49e3c|TUN|按原事件核消费|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|跨仓/历史|Android 平台端配合 1379，核实际调用和关闭清理，系统切换和权限拒绝需真机。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|高|中|1390 · U-sing-box-for-apple-24d12dd8fb99|桥接|按原事件核消费|跨仓/迁移路径需核实际消费|实际消费者兼容对齐|跨仓/历史|Apple Taildrop 对齐 1338，核 Swift 持有和取消，平台调用结束后释放句柄。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|中|1399 · U-sing-shadowsocks2-1d569c228447|QUIC|按原事件核消费|跨仓/迁移路径需核实际消费|兼容迁移/核销|跨仓/历史|SS2 read waiter 按现有读链检查借用、批次释放、失败和回退，确认受益后再动子仓。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P1|高|高|1401 · U-sing-tun-2256bf013f07|TUN|tun_windows.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|Windows 批量读需原生 runner，对照单包、短批、错误、取消和关停，每包只交付一次。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|高|中|1406 · U-sing-tun-e295b5a60c34|TUN|flow.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|flow inspector 已有 JJB route/flow_tracker.go，核观测与决策分离、连接退出和无流量时成本。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|高|中|1408 · U-sing-tun-28190024d955|TUN|nfqueue_linux.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|与 1365 同批，双栈 redirect 与 DNS 目的地更新分别验，不叠两套规则。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|高|中|1409 · U-sing-tun-e751de22016c|TUN|stack_go_udp.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|OpenUDPSession 与现有 NAT owner 对齐，创建失败、引用和超时后释放。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|高|高|1411 · U-sing-tun-e8a9baef8975|TUN|flow.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|routed port 与 endpoint 回程关联，检查双向路由、端口回收和失败补偿。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|高|中|1415 · U-sing-tun-fb5bc8d5d8c0|TUN|stack_go.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|每目的地队列与 528 同批，核公平性、队列上限、旧队列回收及批量归还。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|高|高|1419 · U-sing-tun-3e26f422b701|TUN|flow_dispatch.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|Go 栈已在 026a7fec929e，按实际消费者核差额。归入 1377，避免重复切换。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|高|中|1420 · U-sing-tun-344e17072104|TUN|flow_parse.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|IPv6 扩展头处理面，先查当前转发路径，验合法帧、分片、无效输入及资源释放。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|高|高|1421 · U-sing-tun-83f19e1fc8bd|TUN|nfqueue_linux.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|与 1379、1388 共验，sing-tun native 和 Android 平台入口各有证据。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|高|高|1427 · U-sing-ffi-aebf69fa744d|构建|按原事件核消费|跨仓/迁移路径需核实际消费|依赖与构建消费对齐|跨仓/历史|sing-ffi overlay 与现有 cmd/internal/runtimeoverlay 并行对照，M-08 先核同工具链产物和 ABI。|FIT-LATER；先锁 schema/ABI、实际依赖或发行消费者，条件满足再定窗口|
|P1|高|中|417 · U-JiejieBox-f78d3958c630|启动|box.go|入口为不同对象；语义待核|接口迁移+本地契约复验|4/9 · 0/9|关停超时应可见，JJB adapter/lifecycle.go:367、539 有 drain 和诊断，核 daemon→libbox 回执，不能把超时当完成。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|高|438 · U-JiejieBox-7c0ea2163c98|启动|experimental/libbox/command_client.go|入口为不同对象；语义待核|接口迁移+本地契约复验|5/9 · 2/9|libbox stream 关闭和连接状态分拆，先查旧订阅归属与桥接终态，M-14 验重入和旧代释放。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|中|450 · U-JiejieBox-cec24f173ab4|启动|experimental/libbox/command_client.go|入口为不同对象；语义待核|接口迁移+本地契约复验|1/1 · 0/1|先订阅日志再启动服务，核日志订阅生命周期和未就绪的明确结果，覆盖失败后重启。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|中|511 · U-JiejieBox-b12821dcbb08|启动|protocol/tailscale/endpoint.go|入口为不同对象；语义待核|接口迁移+本地契约复验|2/2 · 0/2|按需空闲恢复，JJB route/reference.go:881 后仍由 owner 判定，核活流、旧判断、暂停中首笔。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|中|513 · U-JiejieBox-f77dc951106b|启动|common/ipset/set.go|入口为不同对象；语义待核|接口迁移+本地契约复验|1/6 · 0/6|规则集 mmap 和 invalid IP 各归 M-09，冷启动映射、解码失败和旧代释放验收。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|中|514 · U-JiejieBox-b4311f4d3bbd|HTTP|common/httpclient/helpers.go|入口为不同对象；语义待核|接口迁移+本地契约复验|7/18 · 0/18|H2/H3 代理连接处理按实际共享层核销，检查 fallback、旧连接与本地取消。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P1|高|高|519 · U-JiejieBox-3c5858f695bb|TUN|adapter/host.go|入口为不同对象；语义待核|接口迁移+本地契约复验|10/17 · 0/17|endpoint 本地流量转 TUN，adapter/host.go:23 与 transport/device/device.go:146 共同核路由与回程。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|高|中|530 · U-JiejieBox-42566a5bf4b6|启动|protocol/masque/client.go|入口为不同对象；语义待核|接口迁移+本地契约复验|4/5 · 0/5|endpoint resume 与真实需求绑定，核首次业务、暂停和关闭重叠。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|中|550 · U-JiejieBox-cd7b85f4f873|启动|按原事件核消费|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|跨仓/历史|失去引用的 DNS/outbound 回收，在实际 pool 与 holder 归还后验旧代，和 549 合批。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|中|587 · U-JiejieBox-0504d723e184|配置|option/rule_action.go|入口为不同对象；语义待核|兼容迁移/核销|1/1 · 0/1|未知字段检查必须在构造前，路由与 DNS 旧输入兼容、结构错误回归。|FIT-LATER；先锁 schema/ABI、实际依赖或发行消费者，条件满足再定窗口|
|P1|高|中|589 · U-JiejieBox-0a2101b864bd|HTTP|common/httpclient/apple_transport_darwin.go|入口为不同对象；语义待核|接口迁移+本地契约复验|0/6 · 0/6|共享 client 简化先核退役、fallback 和 H3 owner，保留能检出错误的生产入口测试。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P1|高|中|839 · U-JiejieBox-a364ff4794f0|启动|按原事件核消费|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|跨仓/历史|管理器删除未实现热载入口，先核 daemon/started_service.go 的变更计划和旧配置回滚，再清无效 API。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|高|低|868 · U-JiejieBox-69601481fd36|启动|按原事件核消费|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|跨仓/历史|聚合错误过滤已实现，adapter/lifecycle.go:358、367，保留真实错误与取消混合的负控。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|中|中|1263 · U-sing-ffi-07e678da85d2|构建|按原事件核消费|跨仓/迁移路径需核实际消费|依赖与构建消费对齐|跨仓/历史|Xcode 多模块 map 冲突按实际包组合验证。|FIT-LATER；先锁 schema/ABI、实际依赖或发行消费者，条件满足再定窗口|
|P1|中|高|1345 · U-JiejieBox-35336d80234a|桥接|adapter/vpn.go|入口为不同对象；语义待核|实际消费者兼容对齐|7/86 · 3/86|VPN 统一状态投影，按实际客户端和已支持协议迁移。新认证细节略。检查旧字段、空值、旧版本响应。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|中|高|1351 · U-JiejieBox-14d9325d52e4|桥接|experimental/libbox/command_client_desktop.go|入口为不同对象；语义待核|实际消费者兼容对齐|1/9 · 3/9|Windows 服务实例归属，按现有命令入口验多用户隔离、退出、重启与回收，涉及 Windows 实机。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|中|中|1360 · U-JiejieBox-1e4e09266484|HTTP|option/masque.go|入口为不同对象；语义待核|接口迁移+本地契约复验|7/7 · 0/7|MASQUE 既有 client 配置路径，按 option/masque.go 验默认、旧值与新配置冲突。新增能力另议。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P1|中|中|1371 · U-JiejieBox-012bf35a2522|DNS|adapter/dns.go|入口为不同对象；语义待核|兼容迁移/核销|3/19 · 4/19|DNS 服务器地址和搜索域参与匹配，先查实际网络事实提供者和缓存代次，匹配与重载独立验。|FIT-WITH-COORDINATION；共享连接与 M-03 消费接口|
|P1|中|中|1382 · U-JiejieBox-5a7162f03f1c|DNS|adapter/dns.go|入口为不同对象；语义待核|兼容迁移/核销|4/5 · 0/5|反向映射来源变化，核 DNS 目标身份与旧缓存，保留明确来源，敏感细节略。|FIT-WITH-COORDINATION；共享连接与 M-03 消费接口|
|P1|中|中|1386 · U-sing-box-for-android-ed6c70002f02|桥接|按原事件核消费|跨仓/迁移路径需核实际消费|实际消费者兼容对齐|跨仓/历史|Android 状态投影与 1345 同批，验证旧版本字段和无活动会话。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|中|中|1389 · U-sing-box-for-apple-c2e0a4ca3884|构建|按原事件核消费|跨仓/迁移路径需核实际消费|依赖与构建消费对齐|跨仓/历史|Apple 链接依赖调整在 b6781677 上核实际产物，独立链接、符号与运行启动验证。|FIT-LATER；先锁 schema/ABI、实际依赖或发行消费者，条件满足再定窗口|
|P1|中|中|1392 · U-sing-box-for-apple-5c8d87680b36|桥接|按原事件核消费|跨仓/迁移路径需核实际消费|实际消费者兼容对齐|跨仓/历史|Apple 状态投影与 1345 同批，旧客户端字段和订阅退出。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|中|中|1402 · U-sing-tun-7f6d0e3c94a1|TUN|udp_egress.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|UDP 出口成员变化，跟踪旧成员停止、地址迁移和回收，先验证已接线。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|中|高|1404 · U-sing-tun-a54af6f629b7|TUN|stack_go.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|直接帧设备入口，按真实读写所有权与回退路径复验，缺设备时先验内存链。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|中|高|1417 · U-sing-tun-0a819af252ad|TUN|flow_dispatch.go|跨仓/迁移路径需核实际消费|接口迁移+本地契约复验|子仓差异|用户态 API 和 qdisc 按设备分拆。先验队列上限、丢弃和公平性。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P1|中|高|1423 · U-sing-vmess-5c5b8b6b1e07|QUIC|按原事件核消费|跨仓/迁移路径需核实际消费|兼容迁移/核销|跨仓/历史|Vision 双向 splice 对照 M-02、M-07。先建立读写同时完成、半关闭及回退矩阵。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P1|中|中|1429 · U-sing-usbip-546702904739|桥接|按原事件核消费|跨仓/迁移路径需核实际消费|实际消费者兼容对齐|跨仓/历史|USBIP 回调与设备归属，先核生产调用，避免锁内外部回调，关停和重新连接并发复验。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P1|中|高|533 · U-JiejieBox-3b5ae7770963|TUN|adapter/network.go|入口为不同对象；语义待核|接口迁移+本地契约复验|2/7 · 2/7|bridge 与自动重定向配对，核 Linux Android 的转发与双栈回程。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P2|中|中|1333 · U-JiejieBox-b5fa3376be52|配置|experimental/deprecated/constants.go|入口为不同对象；语义待核|兼容迁移/核销|2/2 · 0/2|WG peer 旧字段兼容。先查 option/wireguard.go 与旧配置样本。保留历史输入，双写时定义优先级，按旧配置回放验收。|FIT-LATER；先锁 schema/ABI、实际依赖或发行消费者，条件满足再定窗口|
|P2|中|中|1337 · U-JiejieBox-0f829e32fe64|HTTP|common/badhttp/badhttp.go|入口为不同对象；语义待核|兼容迁移/核销|5/12 · 0/12|统一请求 authority 和连接目标的格式，保留客户端兼容，实际协议样本核对。敏感字段略。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P2|中|中|1344 · U-JiejieBox-702e76541d17|设备|constant/dns.go|入口为不同对象；语义待核|兼容迁移/核销|4/12 · 5/12|SSTP 已有 protocol/sstp 与标签，核配置和注册差额，独立检查端点启动/关闭，新增角色另议。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P2|中|中|1349 · U-JiejieBox-0fef74b06fc0|HTTP|protocol/naive/inbound.go|入口为不同对象；语义待核|兼容迁移/核销|1/7 · 2/7|移除旧升级入口前盘点 H2 客户端与服务端，旧连接握手、普通 H2 和失败退出分别测。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P2|中|高|1353 · U-JiejieBox-02ddc1a49b9b|桥接|daemon/started_service.go|入口为不同对象；语义待核|实际消费者兼容对齐|6/33 · 15/33|Windows libbox 与现有服务桥接边界，先建 ABI 对照，实机服务启动、重载与关闭。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P2|中|低|1355 · U-JiejieBox-3d7d70e76279|桥接|daemon/started_service.pb.go|入口为不同对象；语义待核|实际消费者兼容对齐|1/5 · 3/5|daemon/started_service_usbip.go 先核只读状态与运行对象，旧客户端兼容后再补展示。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P2|中|中|1358 · U-JiejieBox-a236f2c5bce3|设备|cmd/internal/build_libbox/main.go|本地已有入口，完整差额待核|兼容迁移/核销|8/19 · 3/19|IKEv2 已有 with_ikev2，核入口与 DNS owner，空配置、关闭和切网验证，新增协议能力另议。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P2|中|低|1364 · U-JiejieBox-28b84435e14b|配置|experimental/deprecated/constants.go|入口为不同对象；语义待核|兼容迁移/核销|3/4 · 0/4|数值 fallback_delay 兼容迁移，先核 schema 和旧客户端发出的 JSON，验证空值、零值、时长等价。|FIT-LATER；先锁 schema/ABI、实际依赖或发行消费者，条件满足再定窗口|
|P2|中|中|1366 · U-JiejieBox-0c6b29bb955a|TUN|experimental/libbox/redirect.go|入口为不同对象；语义待核|兼容迁移/核销|1/3 · 0/3|旧 mark 选项清理须先核客户端配置写入及历史版本，兼容过渡后才删除。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P2|中|低|1367 · U-JiejieBox-e19fce5d7dfe|TUN|common/listener/listener_udp.go|入口为不同对象；语义待核|兼容迁移/核销|0/1 · 0/1|listener 接口清理，查引用和外部实现，按平台构建和 UDP 入口负控裁定。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P2|中|低|1368 · U-JiejieBox-978dd58b1d18|HTTP|transport/http/server.go|入口为不同对象；语义待核|兼容迁移/核销|0/2 · 0/2|HTTP/1 错误呈现，先查 server_conn.go 现有响应，保持错误状态和关闭一致。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P2|中|低|1369 · U-JiejieBox-4dac486d58f9|DNS|dns/transport/exchange_strategy.go|入口为不同对象；语义待核|兼容迁移/核销|0/10 · 4/10|删除旧搜索扩展前核 DHCP/local 路径和 search domain 用户可见行为，旧配置回放。|FIT-WITH-COORDINATION；共享连接与 M-03 消费接口|
|P2|中|低|1394 · U-sing-box-for-apple-ea75ec314c7d|TUN|按原事件核消费|跨仓/迁移路径需核实际消费|兼容迁移/核销|跨仓/历史|Apple 平台 stub 限定能力，目标为不支持时明确退出，避免声明已接线。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P2|中|中|1396 · U-sing-box-for-windows-c372b0500bd7|桥接|按原事件核消费|跨仓/迁移路径需核实际消费|实际消费者兼容对齐|跨仓/历史|Windows Taildrop 与 1338 联动，先确认 5641cb20 是否实际消费，未消费则保持观察。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P2|中|中|1405 · U-sing-tun-68cf47736fca|TUN|flow_dns.go|跨仓/迁移路径需核实际消费|兼容迁移/核销|子仓差异|辅助函数按消费者提取，邻居刷新与包归还先做真实入口回归。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P2|中|低|1414 · U-sing-tun-482d59c0e749|TUN|redirect.go|跨仓/迁移路径需核实际消费|兼容迁移/核销|子仓差异|mark 默认值与 1366 同批，应用显式值与缺省值的兼容测试。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P2|中|低|1422 · U-sing-vmess-561306bba469|QUIC|按原事件核消费|跨仓/迁移路径需核实际消费|兼容迁移/核销|跨仓/历史|Vision 关闭状态简化，先核 1cd23119eab9 及 M-07。重复关闭、终态缓存和尾字节不退化。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P2|中|中|1428 · U-sing-ikev2-9048c43ef92e|设备|按原事件核消费|跨仓/迁移路径需核实际消费|兼容迁移/核销|跨仓/历史|IKEv2 peer 验证兼容性，先核固定依赖和真实配置，失败边界与旧行为独立验证。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P2|中|低|1430 · U-ws-df1f386010e6|HTTP|按原事件核消费|跨仓/迁移路径需核实际消费|兼容迁移/核销|跨仓/历史|WS 自定义 Host 仅按现有消费核兼容，新增配置待产品决定，M-07 终态测试保留。|FIT-WITH-COORDINATION；与共享 transport、M-15 接口和 pin 联动|
|P2|低|高|1350 · U-JiejieBox-8738ec7b769c|桥接|cmd/internal/update_windows_version/main.go|入口同官方；语义待核|实际消费者兼容对齐|0/1 · 1/1|Windows 客户端替换牵涉交付和升级链，先核现有 Desktop 消费与服务 ABI，独立产品决定。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P2|低|低|1380 · U-JiejieBox-404d5d746671|构建|按原事件核消费|跨仓/迁移路径需核实际消费|依赖与构建消费对齐|跨仓/历史|发布渠道清理，核实际发布 workflow 和现有 artifact 消费，按仓库策略决定。|FIT-LATER；先锁 schema/ABI、实际依赖或发行消费者，条件满足再定窗口|
|P2|低|中|1395 · U-sing-box-for-desktop-b2f513a74965|构建|按原事件核消费|跨仓/迁移路径需核实际消费|依赖与构建消费对齐|跨仓/历史|Desktop 15ba7327，Electron 版本和 32 位支持分开决策，旧安装包升级和产物核验。|FIT-LATER；先锁 schema/ABI、实际依赖或发行消费者，条件满足再定窗口|
|P2|低|中|1398 · U-sing-box-for-windows-786be70053d7|桥接|按原事件核消费|跨仓/迁移路径需核实际消费|实际消费者兼容对齐|跨仓/历史|Windows 状态模型跟随 1345，先核实际服务与构建入口。|FIT-WITH-COORDINATION；实例启动、引用与 M-14/16、平台消费|
|P2|低|中|1400 · U-sing-tun-399e602e5448|TUN|stack.go|跨仓/迁移路径需核实际消费|兼容迁移/核销|子仓差异|loopback 转发为独立选项，先证既有消费者与默认值，产品决定后开。|FIT-WITH-COORDINATION；与 TUN/WG 设备消费接口、M-01/05/12 复验联动|
|P2|低|低|1424 · U-bbolt-ea5cb2fe9f0a|配置|按原事件核消费|跨仓/迁移路径需核实际消费|兼容迁移/核销|跨仓/历史|bbolt stats 清理，先查磁盘缓存及诊断调用，旧数据库与工具可用才迁。|FIT-LATER；先锁 schema/ABI、实际依赖或发行消费者，条件满足再定窗口|
|P2|低|低|1425 · U-bbolt-ed5b782118c8|配置|按原事件核消费|跨仓/迁移路径需核实际消费|兼容迁移/核销|跨仓/历史|bbolt 死代码清理，先核 Go 模块版本与外部 API，保持持久格式。|FIT-LATER；先锁 schema/ABI、实际依赖或发行消费者，条件满足再定窗口|
|P2|低|低|1426 · U-bbolt-1334ba193c41|构建|按原事件核消费|跨仓/迁移路径需核实际消费|依赖与构建消费对齐|跨仓/历史|bbolt 检查工具仅作维护参考，随 1425 一起核，单独施工收益小。|FIT-LATER；先锁 schema/ABI、实际依赖或发行消费者，条件满足再定窗口|
|P3|低|低|1331 · U-JiejieBox-744473e94642|另议|略|产品边界/真实消费待判|产品另议|7/93 · 0/93|新端点与 DNS 需要新增产品入口。现有注册与 DNS 依赖图可独立演进。include/registry.go，产品批准且 schema 有消费方才开。|NO-FIT；独立产品边界|
|P3|低|高|1339 · U-JiejieBox-c6d0ea443ad6|另议|略|产品边界/真实消费待判|产品另议|跨仓/历史|新认证能力，按产品需求单列，敏感内容略。|NO-FIT；独立产品边界|
|P3|低|中|1341 · U-JiejieBox-41c6b9cfc73b|另议|略|产品边界/真实消费待判|产品另议|5/10 · 0/10|新识别能力单列。既有协议的包归还和解析失败另归 M-13。|NO-FIT；独立产品边界|
|P3|低|中|1347 · U-JiejieBox-af6578382cd5|另议|略|产品边界/真实消费待判|产品另议|2/12 · 5/12|新策略项，旧网络观测沿用 route/network_environment.go。外部需求明确后再接。|NO-FIT；独立产品边界|
|P3|低|高|1348 · U-JiejieBox-7382be7bacce|另议|略|产品边界/真实消费待判|产品另议|6/8 · 0/8|功能扩张，敏感内容略，现有收尾归 M-13。|NO-FIT；独立产品边界|
|P3|低|高|1354 · U-JiejieBox-1d88c4072e44|另议|略|产品边界/真实消费待判|产品另议|4/14 · 2/14|新产品能力单列，敏感内容略。|NO-FIT；独立产品边界|
|P3|低|中|1356 · U-JiejieBox-bd08b6903f75|另议|略|产品边界/真实消费待判|产品另议|0/54 · 0/54|多语言扩容属于产品决策。本轮只核旧文案兼容。|NO-FIT；独立产品边界|
|P3|低|高|1362 · U-JiejieBox-4db4ea92d6c5|另议|略|产品边界/真实消费待判|产品另议|6/6 · 0/6|新交互流程单列，敏感内容略。|NO-FIT；独立产品边界|
|P3|低|中|1372 · U-JiejieBox-d1979042cc90|另议|略|产品边界/真实消费待判|产品另议|0/1 · 0/1|新能力单列，敏感内容略。|NO-FIT；独立产品边界|
|P3|低|高|1375 · U-JiejieBox-0dc59c0753e6|另议|略|产品边界/真实消费待判|产品另议|4/16 · 3/16|新协议扩张，既有 Tailscale 修复独立处理。|NO-FIT；独立产品边界|
|P3|低|高|1385 · U-sing-box-for-android-b657ac31e3df|另议|略|产品边界/真实消费待判|产品另议|跨仓/历史|Android 新流程依赖 1339，敏感内容略。|NO-FIT；独立产品边界|
|P3|低|高|1387 · U-sing-box-for-android-4faf036ed802|另议|略|产品边界/真实消费待判|产品另议|跨仓/历史|Android 新交互依赖 1362，敏感内容略。|NO-FIT；独立产品边界|
|P3|低|高|1391 · U-sing-box-for-apple-68de93706c07|另议|略|产品边界/真实消费待判|产品另议|跨仓/历史|Apple 新流程依赖 1339，敏感内容略。|NO-FIT；独立产品边界|
|P3|低|高|1393 · U-sing-box-for-apple-e392d9b6e8eb|另议|略|产品边界/真实消费待判|产品另议|跨仓/历史|Apple 新交互依赖 1362，敏感内容略。|NO-FIT；独立产品边界|
|P3|低|高|1397 · U-sing-box-for-windows-05dbaa61f597|另议|略|产品边界/真实消费待判|产品另议|跨仓/历史|Windows 新流程依赖 1339，敏感内容略。|NO-FIT；独立产品边界|
|P3|低|高|1407 · U-sing-tun-760ec63559bb|另议|略|产品边界/真实消费待判|产品另议|子仓差异|UDP multicast 新转发需求单列，既有单播功能分别验。|NO-FIT；独立产品边界|
