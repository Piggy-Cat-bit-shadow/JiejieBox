# JiejieBox 更新日志

按正式发布时间倒序排列，日期采用 UTC。统计与上一正式版相比有新增提交的仓库，包含主仓、依赖和客户端，同仓提交去重。

[当前配置](docs/FORK-CONFIGURATION.md) · [版本索引与未发布标签](KNOWLEDGE/releases/README.md) · [早期详细记录](docs/archive/2026-10-dev-cycle/CHANGELOG-DETAIL-2026-11-01.md)

## [v0.1.68](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.68) — 2026-12-25

本次更新涉及 **6 个仓库，共 246 个新增提交**。主仓 209 个，依赖 25 个，客户端 12 个。

### 链式代理与 SOCKS5 UDP

- 修复 SOCKS5 通过策略组建立 UDP 关联时，TCP 控制连接和 UDP 中继可能走不同节点的问题。例如上游是轮询负载均衡组，第一次选到 A，第二次拨号可能轮到 B。现在同一次关联在每一层都沿用首次选中的节点，嵌套代理链也一样。下一次独立关联仍按组策略重新选择。
- 选择组、自动测速组和负载均衡组共用这套机制。建立关联期间切换节点，若原连接仍允许继续使用，后续拨号沿用原路径。若切换已经中断控制连接，整次关联会停止，已打开的连接和占用的额度一并归还。修复了只给剩下的一段换节点、最后得到一条无法收发的关联的问题。
- 修复 SOCKS5 中继返回域名地址时无法建立 UDP 连接的问题。中继域名交给原来的上游拨号路径解析，沿用配置的 DNS、双栈策略和代理链。中继地址与数据报里的目标地址分别处理。
- 配置由本地解析目标域名后，同一条 UDP 关联发往不同域名的每个数据报都会按该策略处理。此前只在建连时解析首个目标，后续包仍可能把域名交给远端解析。普通写入、批量写入和非连接式 UoT 都已覆盖。某个域名解析失败时拒绝该包。
- 修复路由改写目标地址后，回包无法还原应用原先指定的域名或 FakeIP 的问题。回包按地址和端口对应原始目标。域名和直接填写的 IP 共用同一端点、无法区分时，保留实际 IP，避免把回包错认成另一个目标。
- 修复 UDP 写入被拒绝时缓冲区未归还，以及组内建连中断后仍继续拨号的问题。关联关闭时一并释放各级节点引用，订阅替换掉的旧节点可以在最后一条关联结束后回收。

### 订阅更新与多级代理链

- 修复订阅里上游节点已更新、依赖它的节点却一直使用旧路径的问题。例如 A 经 B 连接，B 经 C 连接。C 换代后，若 B 这次重建失败，原来的 A、B 仍可沿旧链工作。下次刷新即使配置文本没变，也会重新尝试 B，成功后继续更新 A。
- 同一份订阅中，部分节点或策略组更新失败时，已经生效的修改会保留，未完成部分留待重试。修复了后续刷新把这类订阅误判为“没有变化”的问题。
- 有待恢复的更新时，重新请求完整订阅内容，避免旧 ETag 让服务器只返回 304。服务器已经回滚或再次改版时，以这次取得的内容为准。无条件请求仍收到 304 时保留待重试状态，不覆盖现有缓存。
- 修复订阅正文和缓存标记分开写入时，重启后可能拿旧标记校验新内容的问题。能确认两者来自同一次更新时继续使用条件请求，否则重新获取完整内容。刷新进行中再次请求更新会返回“正在更新”，本轮未完成的部分仍会在下次刷新时重试。

### iOS 内存管理与回收水位

- 重构 Network Extension 的内存管理。内核根据进程实际占用调整建连、转发缓冲扩容和后台构建的额度，再按可释放容量、重建成本和共享关系安排回收。复用已有连接和新建连接分别处理，压力升高时优先限制新的增长。
- 调整 iOS 的进程内存水位。**23 MiB** 起可进行常规空闲整理，**30 MiB** 进入预警，**40 MiB** 进入危急回收。危急回收后降至 **35 MiB 以下**即可退出危急状态。例如从 40 降到 31 MiB 时保留预警，撤销尚未执行的网络重置，继续降到 30 MiB 以下才恢复正常。
- iOS 隧道的 50 MiB 预算和 Go 运行时的 40 MiB 软限制保持不变。上述水位只用于 iOS Network Extension，其他平台自行配置的内存上限仍按原有方式计算。
- 连接持续为空 10 秒后，达到整理水位时可检查过期缓存和空闲资源。两次采样之间即使只出现过一条短连接，也会重新计算空闲时间。仍有连接正在建立时暂缓处理，长时间空闲也不会反复执行同一轮清理。
- 修复危急回收刚结束、内存很快又涨上来时，仍需等待普通整理冷却结束的问题。回收完成后的新采样若比本轮触发时或上一次有效采样增加至少 512 KiB，可以提前评估下一项回收。排队等待期间保留这次机会，微小波动或回收期间的旧读数不会反复触发操作。
- 请求关闭连接后，根据实际释放结果和新的内存读数判断是否需要继续。普通整理只处理空闲资源。危急状态下也要取得明确许可才能退役活跃流，共享会话仍有其他使用者时保留底层连接。修复了超时、迟到结果和旧实例回执干扰下一轮回收的问题。

### TUN、PacketFlow 与缓冲区

- Go TUN 栈支持按压力限制读缓冲池增长，在安全时机缩减闲置容量。已经交给转发链路的缓冲区继续由使用方持有。等待 TUN 返回处理结果时，其他紧急回收工作可以继续执行。
- iOS 使用 PacketFlow 回退路径时，预警状态下发往内核的待处理队列限制为 1,024 包、4 MiB，危急状态下收紧到 64 包、256 KiB。队列排空后继续读取，避免长时间高压时连已有连接的上行和确认包也一起停住。压力解除后恢复正常队列策略。
- DNS 缓存可随压力缩减容量，压力下降后恢复预算。空闲连接池和按需创建的出站对象按各自的使用状态回收。连续整理没有实际收益时减少重复尝试，避免反复扫描和强制垃圾回收。
- 回收记录区分缓存淘汰、缓冲区缩容、Go 堆可回收空间和进程实际占用。可以追踪一次操作从发起到完成的结果，避免把降低额度或请求关闭连接直接算成已经释放的内存。

### 桌面与服务端空闲整理

- 普通桌面和服务端内核增加低频空闲整理。每分钟检查一次连接活动，有新的活动变化才检查缓存和资源池。即使仍有连接在传输，也能处理已经空闲的对象。
- 连续未释放资源时，整理间隔依次延长到 10、20、40 分钟，最长 60 分钟。确认有实际释放后恢复正常节奏。此路径不会主动拨号、强制垃圾回收或切换路由，也不会清掉 FakeIP 映射、连接历史和正在进行的 DNS 查询。
- 已启用自动内存管理的部署，以及 iOS 和 Android，继续使用各自的管理入口，避免重复调度。

### 客户端与升级说明

- SFA 更新至 0.1.68（版本号 756），ARM64 和 x86_64 安装包重新绑定本版内核。Apple 客户端接入 PacketFlow 压力控制。Native Naive 更新 Cronet 依赖，重新构建 macOS arm64 和 iOS arm64 原生库。
- 本版无需新增或修改配置字段。链式代理、订阅恢复和内存管理的修复随升级生效。iOS 的具体回收效果取决于设备、连接负载和系统压力。

[版本知识页与跨仓明细](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.68.md) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/docs/FORK-CONFIGURATION.md)

## [v0.1.67](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.67) — 2026-12-21

本版集中修复三类问题：QUIC 接收流的结束与取消生命周期、SFA 应用内更新与安装、以及 SFA 订阅更新的代理与失败回退。内核更新到修复后的 quic-go `0614fe22`，Android 客户端版本为 `0.1.67`（版本号 `755`），并绑定本版重新构建的双 ABI AAR。Apple Libbox 同版构建，Apple 的 TestFlight 分发状态见发布记录。

### QUIC 接收流与 HTTP/3 稳定性

- 修复 QUIC 接收流到达 FIN/EOF 后再次读取、取消读取或释放引用时，可能返回 typed-nil 的流错误并导致 HTTP/3 错误转换解引用崩溃的问题。流结束后的读取保持返回 EOF；重复取消是幂等的。
- 修复完整 FIN、空 FIN、连续读取、重置流及迟到数据帧与取消/关闭交错时，终态错误、可靠前缀数据与流控额度被提前或重复释放的问题。
- 修复 `RESET_STREAM_AT`、部分 FIN 及可靠边界读取中的跨帧拷贝和边界前移问题；新回归覆盖正常结束、远端重置、取消后关闭和真实 loopback 对端。
- 内核的 `transport/http` 与公共 HTTP 客户端实际使用更新后的 quic-go；原有 HTTP/3 测试与新加的 EOF→取消→再次读取真实验例一并通过。

### SFA 应用内更新与安装

- 设置页出现新版徽标时，单击可打开更新对话框；无更新时的展示与长按复制版本信息行为保留。
- 统一手动检查、首页提示、设置入口与后台 Worker 的更新入口：按是否启用静默安装与实际选择的安装方式决定后端，Hook 激活不再把关闭静默安装的用户强制改走 Root。
- 修复普通系统安装的未知来源授权、待用户确认和返回应用后的续接；取消、拒绝、失败和成功都有明确终态，用户取消待确认会话时会实际放弃对应的 PackageInstaller 会话。
- 安装资格检查与操作认领改为同一原子入口，已提交的操作不会被新操作静默替换；下载、校验、缓存发布与安装读取的 APK 归属于同一个操作，迟到的旧下载不会覆盖新的缓存或安装文件。
- 操作编号在进程重启后不会碰撞；持久化安装日志与恢复流程会在结果不明时显示恢复提示，阻止自动重复提交，直到用户明确确认或放弃。
- Root 与 Shizuku 的同步 Binder 调用移到有界工作线程并受超时约束；服务端在提交后等待结果超时、被中断或回执缺失时进入“结果未知”恢复状态。服务端收到待用户确认时会先实际放弃 session，确认终止后才允许重试；缺失状态的回执不再被当成确定失败。
- 安装终态只结算一次，重复或迟到的系统回执不会覆盖已确认的成功、失败或取消结果。

### SFA 订阅更新代理

- 新建/导入、首页与编辑页、后台定时更新等订阅入口统一使用运行中内核提供的代理入站：按实际运行的 HTTP/Mixed 入站、地址与动态端口发起显式代理请求，支持代理认证，并让目标域名遵循当前内核路由规则。
- 内核新增运行态入站快照接口；SFA 以当前运行实例/配置代际为准，兼容旧客户端库的回执快照回退。
- 订阅请求在每个向代理连接写入字节的动作前重新校验配置代际：HTTPS CONNECT、代理认证重发和普通 HTTP 请求都不会携带旧代凭据或落到已经切换的入口；换代时有界重试一次。
- 代理不可达、认证被拒、目标服务器错误和配置切换分别处理。设置中可控制失败时是否允许直连回退（默认允许）；禁用时不会隐式直连，配置切换的暂时空窗也不会触发回退，取消不会触发新的直连请求。
- 回退时界面会提示实际使用的路径与失败原因；所有既有入口继续沿用原子写入、配置校验、恢复和真实 reload 回执语义。

## [v0.1.66](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.66) — 2026-12-21

从 v0.1.65 到本版，主仓合入 **761 个提交**。本次新增 SSTP 客户端和服务端，扩展了分流规则、出站地址绑定和 TLS 分片选项。集中修复了服务启停与配置重载、锁屏唤醒、关闭连接后的内存回收、订阅更新、UDP 多目标转发，以及多个协议在丢包、超时和长连接下的问题。

### 升级前请检查配置

- **Mieru 用户请先检查传输方式。** 旧版 UDP 传输存在加密随机数重复使用的风险。本版入站和出站默认拒绝 `udp`、`both` 以及包含 UDP 的回退配置，沿用这些配置可能导致启动失败。建议两端改用 `"transport": "tcp"`，并移除 UDP 回退。确需临时兼容旧协议时，两端均需显式设置 `"allow_insecure_legacy_udp": true`，启用后仍有上述风险。此限制只针对 Mieru 隧道的传输方式。
- **MASQUE 站点互联用户请补充授权。** 默认只允许客户端使用本会话分配的源地址。若要转发客户端背后的局域网，服务端需在 `source_grants` 中按认证用户名授权对应网段，客户端同时通告该网段。只有双方列出的范围才生效。
- **使用 TLS 分片的配置可以逐步迁移。** 旧写法 `"fragment": true` 对应 `"fragment": "segment"`，`"record_fragment": true` 对应 `"fragment": "record"`。旧写法仍可读取，两个开关不能同时启用。路由动作中的对应字段为 `tls_fragment` 和 `tls_record_fragment`。
- **使用旧版 TUN 配置时请留意 `stack`。** 未填写时使用 Go 网络栈。显式指定 `system`、`gvisor` 或 `mixed` 时，按原配置选择。当前构建缺少所选网络栈会明确报错，避免隧道能启动，实际 UDP 行为却与配置不符。

### 新增协议与分流选项

- 新增 `sstp-client` 和 `sstp-server` 端点，以及 `sstp` DNS 服务器。客户端支持按需连接、用户名和密码认证或 EAP-TLS，服务端可配置隧道地址、用户、DNS 和通告路由。
- 路由规则和 DNS 规则新增 `gateway_mac_address`。家里和公司的网络即使都使用 `192.168.1.1` 作为网关，也可以按网关 MAC 地址选用不同的出口和 DNS。
- 出站及订阅节点的 `inet4_bind_address`、`inet6_bind_address` 支持 CIDR 前缀。接口地址会变化时，可以指定要匹配的网段，省去每次手动改写完整地址。
- TLS ClientHello 新增 `disorder` 方式，可选择乱序发送 TCP 分段。普通 TCP 分段和 TLS 记录分片分别使用 `segment` 和 `record`。

### 服务生命周期与配置重载

- 修复服务正在启动时点击「停止」，界面可能一直停在「启动中」的问题。即使此时某个组件也启动失败，服务仍会清理已经启动的部分并回到空闲状态，可以再次启动。
- 修复新配置只启动了一部分就失败时，临时实例可能影响后续恢复的问题。启动中断会按与初始化相反的顺序释放资源，保留上一次成功运行的配置供恢复使用。
- 重载失败并回到旧配置时，状态报告会区分「新配置已生效」和「已恢复上次可用配置」。如果启动和清理都出错，两项原因都会保留，方便查明究竟在哪一步失败。
- 修复旧服务退出时的错误被新服务启动结果覆盖的问题。新服务已正常运行时，旧实例的清理错误单独记录，并标明所属实例和配置版本。
- 修复停止服务时，组件释放最后一个订阅节点引用，又触发同组组件清理，导致关闭过程相互等待的问题。多个关闭请求同时到达时只清理一次，并等待同一次清理完成。
- 修复多个调用共用控制连接时，其中一次调用完成就把其他调用一起断开的问题。独立建立的连接在自己的调用结束后释放，共用连接会等最后一个使用者退出。
- 修复关闭平台事件监听时，另一个关闭请求可能在清理完成前就返回的问题。服务重新启动后，上一轮尚未结束的通知不会再驱动新实例。

### 锁屏、后台唤醒与网络恢复

- 修复 Apple 设备锁屏后，系统短暂唤醒应用、读取屏幕状态或恢复网络时，可能提前解除设备暂停的问题。亮屏与解锁分开处理，后台短暂唤醒期间仍保留锁屏状态。
- 修复重载配置期间，旧服务已经退出、新服务还没接手时收到的休眠或唤醒通知被漏掉的问题。新实例接手时按最近一次状态运行，避免锁屏时误恢复，或解锁后仍一直暂停。
- 设备暂停和网络中断分别记录。网络先恢复时仍尊重设备暂停，设备先解锁时也会等待网络恢复。重复到达的同一状态通知不会被当成又一次网络切换。
- 修复按需连接在准备休眠时恰好收到新流量，仍按之前的空闲判断关闭隧道的问题。MASQUE 在真正暂停前重新检查当前会话和近期流量，确认空闲后释放连接、停止后台重试，下次有请求时重新连接。
- 修复按需端点在服务暂停期间才完成连接，错过之前的空闲检查后一直保持在线的问题。连接建立后会重新检查空闲时间，建连等待的时间不会算成已经空闲的时间。
- 多个按需端点分别安排下一次检查。某个端点仍有流量、暂时不能休眠时，不会挤掉其他端点的重试。已经退出的端点也不会一直唤醒后台任务。
- 修复 MASQUE 在检查是否可以休眠时先暂停收发、随后发现仍有流量却已经丢包的问题。检查期间有新请求或数据到达，当前会话继续工作。已经进入关闭流程的会话不再向等待者报告可用。

### 「关闭全部」与内存回收

- 修复「关闭全部」与切换配置同时进行时，旧操作可能影响新配置连接的问题。关闭操作只跟踪发起时的服务实例，新实例已经建立的连接可以继续收发数据。
- 修复连接列表已经清空，后台转发任务却还没有交还缓冲区，导致首轮内存回收错过这批资源的问题。在等待窗口内，相关任务全部归还资源后最多补做一次回收。连续点击「关闭全部」也不会抹掉上一次仍在等待的记录。
- 修复空闲清理、手动关闭和系统内存压力同时触发时，部分清理重复执行，另一些请求却被跳过的问题。正在清理空闲连接时，后到的手动回收和内存压力请求会等到当前任务结束再处理。
- 修复服务停止后，先前排队的回收任务仍可能继续执行或写回旧状态的问题。已完成的操作记录会及时删除，避免长时间运行后不断累积。
- 内存紧张时限制转发缓冲区扩容，压力解除后，仍在传输的连接可以重新申请扩容。连接取消、半关闭或退出时，已经借用的缓冲区和额度按实际使用情况归还。
- 修复一次关闭尚在等待最后几条连接退出，第二次关闭或紧急内存清理就覆盖前一次记录的问题。每次操作按实际关闭的连接跟踪后续回收，超过等待期限或已在首轮归还的资源不会反复触发清理。
- 修复资源清理繁忙时反复轮询、停服后又抢到执行机会的问题。等待中的任务收到释放通知后再继续，服务已经停止时直接退出。

### 订阅节点更新与共享连接

- 修复多次更新订阅后，同名节点的多个旧版本长期留在内存中的问题。按实际使用的节点对象保留引用，最后一个使用者退出后释放旧节点。只在配置中引用节点名称，不会让历次更新的旧节点都留在内存里。
- 修复节点首次建立连接时恰逢订阅更新，旧节点迟到的创建结果又被投入使用的问题。已有连接继续由原节点处理，后续新连接使用更新后的节点。
- 修复节点刚创建就被空闲清理回收时，正在等待它的其他请求误报「连接已关闭」的问题。等待中的请求可以在清理结束后重新建立连接。
- 多条流共用一条底层连接时，关闭短连接或清理空闲连接会保留仍在传输的长连接。修复首个请求取消后，后台仍在建连却提前归还并发名额的问题，交互请求仍可使用预留名额。
- 修复订阅节点经其他出站转发时，缓存的旧节点只能等待垃圾回收才释放的问题。移除转发入口、替换配置或启动失败时会归还引用，已经开始的拨号可以正常结束。
- 修复节点描述信息与实际运行连接共用同一份引用，导致长时间没有流量也无法回收的问题。保留节点选择和配置的同时，可以释放空闲连接并在下次访问时重建。
- 修复清理节点期间同时收到新的内存回收请求，当前一轮结束后却遗漏下一轮的问题。正在拨号、测速或创建 UDP 监听的节点仍受保护。

### 控制连接、状态订阅与文件发送

- 修复在状态回调中关闭订阅时，关闭操作等待回调、回调又等待关闭完成而卡住的问题。控制连接断开时，会结束仍在建立中的订阅，避免断开后又连回旧服务。
- 修复重连后，旧订阅迟到的断开通知把新连接误标为离线，或旧服务的连接列表覆盖当前列表的问题。即使客户端仍在处理上一批数据，「关闭全部」也能继续执行。
- 修复 Taildrop 在进度回调中继续写入文件或结束当前文件，恰好遇到对端停止接收时，发送任务可能一直卡住的问题。
- Android 和 Apple 客户端会保留发送会话，等待读取服务端返回的具体失败原因。主动取消或本地文件读取失败时直接结束，避免一直等待服务端通知，也避免后续错误覆盖最早的失败原因。
- 修复网络质量检测、STUN 探测、Tailscale Ping 和 SSH、USB 设备列表、Taildrop 收发结束后，缓存在传输通道中的进度仍继续更新页面的问题。已经开始的回调允许执行完毕，关闭后停止接收新进度。
- 修复连接过多时列表快照分批送达，客户端只显示一部分或一直等待的问题。现在按顺序拼完整份列表，遇到缺页、乱序、异常空批或服务实例变化会重新同步。
- 修复日志订阅忽略服务端默认日志级别的问题。连接旧版服务端时，如果对方不支持连接列表接口，客户端会收到清空列表的通知。

### 配置依赖、证书与 TLS 握手

- 修复按需加载节点时只追踪到出站、漏掉出站继续引用的 DNS 服务器和下一层代理的问题。多层转发会沿着域名解析和拨号配置继续检查，避免仍在使用的依赖被当作空闲资源释放。
- 修复没有显式填写 `tag` 的出站或端点查不到对应域名解析器，以及 DNS 服务器和代理节点同名时误把旧代理长期保留的问题。
- 补齐 Cloudflare 控制连接和隧道连接、Tailscale、DERP 及证书提供者的依赖检查，修复部分间接引用在检查循环依赖或清理资源时被遗漏的问题。
- 修复 Cloudflare Origin CA 续期失败时误删上一次有效证书缓存的问题。修复 TLS 分片初始化失败后，自动测速仍保留这条线路旧成功记录的问题。
- 修复调整 TLS 协议列表后，应用层协议设置仍沿用原列表，以及经 uTLS 包装后读取不到 ECH 协商结果和对端状态的问题。直连和重试握手也会遵守并发限制。

### UDP 分流与 FakeIP

- 修复同一个 UDP 会话访问多个目标时，后续数据包可能沿用首个目标放行结果的问题。SOCKS5、混合代理、透明代理、TUN、支持多目标的代理协议和 VPN 入口按每个数据包的实际目的地检查路由。
- 域名解析出多个地址时逐个核对。只要其中一个地址应被拒绝或需要改走另一条出站链，本次转发就会被拒绝。仅用于匹配规则的地址不会被当成实际发送目标。
- 切换选择器或订阅更新替换同名节点后，旧会话会重新检查实际出口。即使节点名称相同，旧连接也不能借用新节点的授权继续发包。
- 修复 FakeIP 和真实 IP 指向同一服务器、不同端口时回包地址串用的问题。应用向 FakeIP 发出的请求，收到的响应仍显示对应的 FakeIP。两个不同目标落在同一个实际 IP 和端口、无法区分回包时，拒绝后来的冲突请求。
- 每个会话最多记录 512 个实际端点。两分钟回复窗口到期后拒绝迟到的回包，原目标再次发包可以刷新窗口。满表后拒绝新增端点，避免旧回包被算到另一个目标名下。
- 修复 UDP over TCP（UoT）经过带读取超时的转发路径时，原始域名可能丢失的问题。只给匹配规则用的解析结果不会替换发往远端的域名。
- 修复 UDP 嗅探被取消后仍有读取任务占用缓冲区的问题。等实际读取结束再归还缓冲区，避免后续连接复用时被迟到的数据覆盖。
- Linux 透明代理收到长度不足的原始目的地址信息时，直接拒绝该条数据，避免按不完整的地址和端口转发。

### DNS、规则集与 HTTP 请求

- 修复命中 DNS 负缓存时可能跳过响应检查的问题。复用串行 DNS 连接时校验响应编号和问题内容，避免上一次查询的迟到响应被下一次查询采用。
- 修复切网或重置后旧查询覆盖新结果、订阅节点使用的独立域名解析器丢失，以及部分 TXT、MX 查询类型处理错误。
- 修复 FakeIP 地址池耗尽后游标回绕可能把同一地址分给不同域名的问题。关闭地址库时正确保存分配进度，重置失败会报告错误。
- 修复规则集连续刷新时较早的下载覆盖新版本、文件监听与关闭并发时重复加载，以及规则集关闭后仍触发重载的问题。
- 修复跨主机重定向时重新附加原站凭据的问题。HTTP/2 直连失败或回退时及时关闭响应体，避免请求结束后仍占用连接。修正 HTTP 代理转发时对逐跳请求头和客户端来源地址的处理。
- 修复 DNS 的 UDP 响应被截断、改用 TCP 重试时漏掉响应校验的问题。压缩后的 DNS 消息按真正写出的字节数标注长度，避免接收端等待不存在的后续数据。
- 修复 DNS 拨号失败时已经创建的连接没有关闭，以及连接池重置后仍记住上一次失败路径的问题。切换网络后可以重新尝试可用路径。
- 修复 FakeIP 写入地址池信息失败时重复解锁可能导致进程退出的问题。关闭时保存地址分配进度与新建映射按顺序执行，避免旧进度覆盖新分配的地址。
- 修复设置 `cache_id` 后，清理旧缓存时漏掉该标识下过期数据的问题。

### TUN、透明代理与系统路由

- 修复更新隧道地址、路由或策略规则中途失败后，界面配置与系统实际状态不一致的问题。失败时按相反顺序撤销已执行的修改，使用相同配置重试也能继续生效。
- Linux 修复移除地址时内核连带删除直连路由、回滚漏恢复无网关策略路由的问题。多个 VPN 共用规则优先级时，关闭一个实例会保留其他实例的规则和并发新增的路由。
- Windows 修复地址或路由设置失败后提前记住新配置的问题。macOS 修复替换已有路由失败时丢失原路由的问题，恢复时保留链路层网关信息。路由监控读取出错后会重新打开监听并通知网络变化。
- 修复自动重定向从 nftables 回退到 iptables 后，已经创建的处理器仍按旧方式处理 IPv6 DNS 的问题。清理重定向规则时保留外部规则。显式指定 DNS 模式时，即使关闭自动路由，客户端也能取得 DNS 服务器信息。
- 修复重复启动网络栈造成监听器和 UDP 会话表重复创建、启动失败遗留后台任务、关闭后仍可启动或接收新任务的问题。
- 修复 IPv4、IPv6 的 UDP 头过短时可能崩溃、报文末尾填充被当作正文转发的问题。零长度 UDP 数据报可以正常转发，避免被误判为连接已关闭。
- Go 网络栈修复重叠 IP 分片错误重组、未完成分片长期占用内存、多队列处理新 TCP 连接时归属错乱，以及接收窗口耗尽时确认包和关闭信号处理异常的问题。
- 修复运行中调整系统隧道配置失败时，原有隧道和已生效配置一起丢失的问题。更新失败后保留当前可用设备，再次修改时从实际生效状态继续。
- 修复 TCP 地址映射和端口会话表并发更新时记录不一致的问题。内存型 TUN 关闭后停止接收新任务，避免已经关闭的设备又创建后台工作线程。
- 修复同一进程内多个实例同时配置 nftables 时分配集合编号发生冲突的问题。Android 关闭自动重定向时也按实例清理自己添加的规则。
- Linux 上，同一用户的多个进程归属查询可以共用一次扫描，不同用户的并发扫描设有上限。重置后，之前还没完成的扫描不会重新写入旧结果。

### MASQUE 与 TrustTunnel

- **MASQUE** 修复客户端通告大网段后可能冒用其他用户地址或服务端网关的问题。地址被撤回、会话断开或用户重新连接后，路由和回包查找同步更新，旧会话不能继续发包。
- 修复 CONNECT-IP 握手成功后一直等不到有效地址、连接却长期占用资源的问题。默认等待 15 秒，超时后清理并重试。地址被撤回时先暂停转发，重新配置成功后再恢复。
- 修正 CONNECT-IP 路径中通配符的编码、地址请求编号重复、部分合法成功响应被拒绝，以及对端未启用 Capsule 时的兼容问题。HTTP/3 无法承载实际数据报时可回退到 HTTP/2，切网前的迟到错误不会影响新连接。
- **TrustTunnel** 修复 HTTP/3 握手成功、实际 CONNECT 却无响应时，原本可用的 HTTP/2 连接被提前关闭的问题。现在先保留旧连接，用实际请求确认新通道可用。目标站点单独返回错误时，也不会轻易停用整条通道。
- 修复 HTTP/3 单条流被重置后服务端仍在等待的问题，区分暂时无数据、正常半关闭和流重置。单条流退出时，同一连接上的其他流可以继续使用。
- 按应用名称实际占用的字节数计算 UDP 负载上限。超长数据报在本地直接报错，避免对端解析错位后连正常的小包也无法收发。代理认证失败与目标访问被拒绝也会分别处理。
- 修复 MASQUE 将未分配地址的占位值当作有效地址、重复使用地址请求编号，以及撤回地址失败后仍显示就绪的问题。旧会话退出时一并清理经它转发的内层连接。
- 修复 TrustTunnel 收到 GOAWAY 后继续分配新请求的问题。已有流可以收尾，新请求改用可接收的连接。已建立的流发现底层连接失效时，也会通知连接池停止复用。
- 修复 TrustTunnel 在尝试 HTTP/3 失败后被下一次请求立即反复触发的问题。对无法立即判断原因的失败设置重试间隔，并为健康检查限制等待时间。

### NaiveProxy、Cronet 与 XHTTP

- **NaiveProxy** 修复部分 HTTP/2 连接未应用自定义并发数和流量窗口的问题。伪装站点按配置响应 GET、HEAD 请求，未配置时返回 404。
- 修复连接普通 HTTP/2 代理时，对端没有协商填充，客户端仍按填充格式等待数据而超时的问题。双方协商成功时继续使用填充。
- **Cronet** 修复预请求路径以双斜杠开头时可能偏离原站点的问题。自定义拨号增加排队上限，普通连接与本地 DNS 分开排队，避免大量慢连接把解析请求一起堵住。
- 修复拨号尚未返回时关闭客户端可能长时间卡住、迟到的拨号结果误交给新实例，以及错误日志回调中关闭客户端可能导致进程退出的问题。
- 修复请求取消后仍可能写入调用方缓冲区、重定向被拒绝后返回结果又被取消覆盖、请求结束后回调对象未释放的问题。TCP DNS 对端断开后及时取消正在进行的解析。
- 调整慢速读取和多流并发时的接收窗口补充逻辑，减少单条慢流挤占其他流可用窗口的情况。
- **XHTTP** 修复读取已经超时、下载响应稍后到达时仍可能读到数据或一直等待的问题。上传被拒绝或中断后，关联的下载也会及时结束并返回错误。
- 修复 `packet-up` 长连接超过 `h_max_request_times` 或 `h_max_reusable_secs` 后仍不断复用原连接的问题。新请求按限制轮换，已发出的请求可继续读完响应。
- 会话标识改用安全随机数，自定义 `session_table` 会检查重复字符。与 Xray 对齐，`x_padding_bytes` 填 `0` 或 `0-0` 时使用默认的 100–1000 字节范围，修复部分服务端返回 400 的问题。
- 修复 Naive 的 HTTP/3 CONNECT 隧道中，一侧发送结束把另一侧也一起关闭的问题。对端仍在接收时，客户端读到响应结束后可以继续发送剩余数据。
- 修复 Cronet 多个请求同时首次使用时重复创建引擎，以及引擎关闭后迟到的拨号结果或回调影响新请求的问题。自定义 UDP 拨号的关闭通知与 DNS 通知分开处理，避免其中一侧阻塞另一侧。
- 修复 Cronet 读取空缓冲区时推进响应正文、申请读取缓冲区失败后仍继续读取，以及关闭与读取同时发生时提前返回的问题。请求初始化或启动失败时同步清理上传内容和回调。
- 修复自定义 DNS 服务器地址格式错误时配置可能被静默忽略的问题。TCP DNS 连接中多个请求排队时，对端断开也能取消正在等待的解析。
- XHTTP 的 `stream-one` 和 `stream-up` 支持单独结束上传并继续读取下载内容，修复上传结束后响应尾部丢失的问题。

### Hysteria、TUIC 与 QUIC

- 修复 Hysteria、Hysteria2 和 TUIC 在乱序、重复或缺失分片时持续占用内存的问题。单个 UDP 会话和整条 QUIC 连接分别限制重组占用，未完成的分片超时主动清理，关闭连接时同步清空队列和定时器。
- 修复 TUIC 后续分片先于首片到达时无法完成重组，以及超大报文分片数量超过 255 后回绕的问题。连接退出时，迟到的清理操作不会误删复用同一编号的新会话。
- 修复 TUIC 启用 0-RTT 后过早执行认证、Hysteria2 在认证拒绝前提前放行，以及更新用户列表时并发读取异常的问题。
- 修复 TCP 一端发送完毕后另一端仍有数据要回传时，整条流提前关闭的问题。TUIC 和 Hysteria2 并发拨号时，排队中的请求现在可以单独取消，无需一直等待其他请求建连。
- 修复 HTTP/3 连接池清理旧连接时误删同地址新连接、关闭后的网络路径仍被探测，以及 QUIC 流重置、取消读取和丢弃乱序数据时缓冲区遗漏释放或重复归还的问题。
- Hysteria、Hysteria2 和 TUIC 同时考虑配置的包大小上限和实际转发路径能承载的大小，取更小的限制。路径太窄时提前报错，避免套用代理后仍按直连大小发包。
- 修复 Hysteria2 和 TUIC 并发创建同一 UDP 会话时重复登记，以及会话编号回绕时覆盖仍在使用的会话的问题。编号用尽时明确报错。
- 修复 Brutal 拥塞控制使用较小窗口时连一个完整数据报都难以发出，以及恰好达到可发送边界时被额外阻塞的问题。

### VMess、VLESS、Trojan 与 Shadowsocks

- **VMess / VLESS** 修复 Vision 数据头分多次到达时误判、短数据在连接结束时丢失，以及最后一批数据和 EOF 同时返回时尾部被截断的问题。
- **VMess** 修复分段读取请求头时握手失败的问题。AEAD 分块计数达到 65,536 次后停止继续使用该组密钥和计数器，避免回绕重复使用。超长单连接可能需要重新建立，具体传输量取决于每块大小。
- **Trojan** 修复认证字段跨多个 TCP 包到达时被过早判为无效的问题，避免根据密码前缀是否匹配表现出不同的等待行为。修复握手失败后底层连接未及时关闭的问题。
- **Shadowsocks 2022** 修复未通过认证的数据提前占用防重放记录，导致后续合法请求被拒绝的问题。修正 UDP 首次接收后短时间内错误接受另一服务端会话的情况。
- **Shadowsocks 出站** 修复部分旧加密方式直接改写调用方发送缓冲区、不同写入入口并发时数据顺序错乱，以及读取首个响应头后缓冲区未归还的问题。
- 修复 VMess、VLESS 创建数据流失败和 Trojan 遇到不支持的网络类型时，已经拨通的底层连接没有关闭的问题。
- 修复 Shadowsocks 使用 SIP003 插件时，代理退出后插件仍在运行、网络重置没有传递到插件的问题。

### WireGuard、Mieru 与其他代理协议

- **WireGuard / AmneziaWG** 修复运行中切换混淆参数后首批数据包丢失、批量发送部分成功后重复发送，以及批量接收末尾报错时连同前面有效数据一起丢弃的问题。
- 修复 AWG 3.1 追加随机尾部后，普通握手恰好达到混合握手长度时被误判的问题。发送被阻塞时，关闭连接和更新网络接口也不必一直等待发送锁。
- **Mieru** 修复单次拨号超时后跳过备用线路、首选线路恢复后迟迟未切回，以及长时间运行后序号回绕导致收包判断异常的问题。修正重传退避和往返时延估算。
- **AnyTLS** 修复写入超时不生效、读写期限相互影响、空闲回收误关正在创建的数据流，以及旧流迟到的关闭消息影响新流的问题。禁用复用后，已在传输的其他流可以继续完成。
- **SOCKS / UoT** 修复空闲预连接未及时清理和补充、取消认证后仍长时间等待、UDP 关联结束后连接未释放的问题。收到超长报文或读取缓冲区不足时，正确处理剩余数据，避免下一包从错误的位置开始解析。
- **SSH、OpenConnect、OpenVPN** 修复 SSH 通道关闭后连接计数未归还、OpenConnect 判断流量时可能崩溃，以及 OpenVPN 经 UDP 访问域名目标时地址信息丢失的问题。
- **TLS / ECH** 修复握手需要重新选择密钥交换参数时内外两层请求使用不同参数的问题。清理不存在的 TLS 会话缓存项时，也不会再误删仍可用的会话。
- 修复 WireGuard 开启持续保活后，启动时的第一次握手可能早于状态监听，导致已经建立的会话没有被及时识别的问题。
- 修复 WireGuard 已暂停时仍尝试重新绑定套接字，以及设备先唤醒、网络尚未恢复时过早重连的问题。多个恢复请求同时到达时只由一个任务负责重新绑定。
- 修复 Mieru 共用底层连接时，旧连接迟到的失败通知误伤其他会话的问题。备用线路在冷却期内也失败时，可以提前试回首选线路。
- 修复 AnyTLS 创建数据流期间连接被误当成空闲连接清理的问题。单套填充方案的累计填充量限制为 16 MiB，防止多条规则叠加后占用过多资源。
- 修复 SSH 等待远端打开通道时没有及时响应取消，以及通道包装后无法单独关闭写入方向的问题。

### Android、iOS 与 macOS 客户端

- Android 和 Apple 客户端统一显示 VPN 端点状态及认证请求。OpenVPN、OpenConnect 的登录表单、验证码、浏览器认证和错误提示按对应端点处理，区分当前错误与上次失败记录。
- Android 兼容旧版控制接口。只配置 OpenVPN 或只配置 OpenConnect 时，另一个协议没有端点也能正常订阅。修复旧服务已连接却不显示隧道信息、认证失败时无法读取错误消息的问题。
- 修复快速退出再进入 VPN 页面时，旧页面迟到的连接或错误回调覆盖当前页面的问题。连接列表、代理分组在服务重启或控制连接断开后重新同步。
- Android 连续切换代理分组中的节点时，按请求和当前控制连接核对返回结果，避免较早一次操作的回执把选中项改回去。
- Apple 连接页收到服务端确认的空列表后会清掉旧连接。重新连接或切换服务实例时，之前那份连接列表不会重新出现。

### Windows 桌面端与 Web 面板

- 修复切换控制目标、断开后重新连接时，面板仍显示上一次选择或遗漏后续状态更新的问题。桌面端内置面板与独立网页共用对应版本的界面组件。
- 修复 Windows 安装包生成时命令行引号解析错误，导致打包流程结束却没有生成安装程序的问题。打包失败现在会直接报告失败。
- 修复桌面端后台服务重启后，托盘菜单仍沿用上一次代理选择的问题。网页面板遇到连接事件缺失时会重新获取状态，并限制连续重试次数。

### 内核与客户端构建

- 更新 NaiveProxy 使用的 Cronet 原生库，覆盖 Android ARM64、Android x86_64、Windows x64、macOS ARM64 和 iOS ARM64。单独更新 Go 层的填充协商时复用已验证的原生库，各平台按实际产物记录版本。
- 修复部分目标构建成功后，其他平台的旧库也可能被标为新版本的问题。发布前逐项核对文件、校验值及原生库实际变化，根模块和各平台依赖准备完成后再统一更新。
- 修复 Android 内核源码与客户端打包使用的库可能不同步的问题。分别核对 ARM64 和 x86_64 的构建输入、库文件及 APK 内实际打包的 `libbox.so`。Apple 客户端也同步更新了 VPN 接口，恢复 iOS 和 macOS 产品构建。
- 修复 Windows 打包时把发布审批标签识别为正式版本号的问题，安装程序和随附服务使用同一套版本识别规则。

### 这次重点验证了哪些场景

- **关闭连接后立即再用。** 在主机上让连接列表回调暂时停住，执行「关闭全部」，确认调用能返回、活动连接表能清空。随后在同一个服务实例上通过真实 SOCKS 入口新建 TCP 连接，双向数据收发成功。
- **重载时新旧列表交错到达。** 先暂存包含旧连接的整批事件，等客户端已经切换到新服务后再放行。旧连接没有重新出现，新建连接仍能正常显示。
- **协议互通。** 与 Xray v26.9.30 对测 HTTP/1.1、HTTP/2、HTTP/3 下的四种 XHTTP 模式。与 TrustTunnel v1.3.1 对测 TCP、并发连接、UDP 和认证失败。官方客户端的 HTTP/3 半关闭仍有兼容性限制。
- **安装与运行。** Windows x64 完成安装、覆盖安装、卸载、系统服务及与官方客户端并存检查。手机锁屏与切网相关测试覆盖了主机上的状态变化，真机长时间运行的内存占用、蜂窝网络与 Wi-Fi 实际切换效果仍待验证。

### 下载与升级

- **Android** 提供 [ARM64](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/download/v0.1.66/JiejieBox-0.1.66-arm64-v8a.apk) 和 [x86_64](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/download/v0.1.66/JiejieBox-0.1.66-x86_64.apk) 签名 APK，版本号 0.1.66，构建号 754。[Satelite 同版下载](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.66)（构建号 78）。
- **Windows** 提供 [x64 桌面安装程序](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/download/v0.1.66/Jiejiebox-v0.1.66-windows-x64.exe)。只需要命令行内核的用户可下载对应平台的压缩包。
- **Apple** 提供 [iOS 自签用未签名 IPA](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/download/v0.1.66/jiejie-ios-selfsign-unsigned-0.1.66.ipa) 和 Apple Libbox。iOS、macOS 已上传 TestFlight，测试组可用性待确认。本版附件中的 macOS ARM64 压缩包为命令行内核。
- 本版同时提供 Android ARM64、Linux AMD64、macOS ARM64 和 Windows AMD64 内核。下载后可对照 [SHA256SUMS](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/download/v0.1.66/SHA256SUMS) 校验文件。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.66) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.66/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.66.md) · [完整代码差异](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/compare/v0.1.65...v0.1.66)

## [v0.1.65](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.65) — 2026-12-16

本次更新涉及 **4 个仓库，共 38 个新增提交**。

### iPhone 自签版配置导入

- 修复自签安装后在文件选择器中点选文件却没有响应的问题。「添加配置 → 从文件导入」支持 JSON 和 BPF，「手动新建 → 选 JSON」支持 JSON。两个入口都改用系统文件选择器的副本模式，取消后可以重新选择。
- 编辑器从应用内的临时副本读取 JSON，创建配置成功后清理副本。读取失败时会显示错误提示。感谢 [huami1314/FileImportFix](https://github.com/huami1314/FileImportFix) 提供的修复思路。
- iPad 和 macOS 继续使用原有文件导入入口。扫码、订阅和手动输入方式保持不变。

### Hako 首页与配置管理

- 恢复 iOS 15 至 25 配置列表中的「添加配置」和「全部更新」入口。确认远程配置链接后直接打开编辑页。修改 iCloud 路径或自动更新间隔后可以保存，列表加载失败时会显示具体错误。
- 从「客户端设置 → 管理服务器」可进入远程控制设置。远程控制模式下，首页显示远程设备面板，隐藏本机隧道和配置开关，避免误操作本机。
- 关闭首页卡片设置页后立即刷新首页。系统 HTTP 代理卡片在应用冷启动时也会根据连接状态和卡片设置决定是否显示。

### 连接列表、代理分组与测速

- 修复连接页可能一直显示「加载中」的问题。控制连接断开时，活动页和代理页会清除旧数据及加载状态。即使当前筛选没有匹配结果，仍可使用「关闭全部」。
- 搜索代理时可临时展开匹配的分组，退出搜索后恢复原来的展开状态。切换节点或展开分组失败时，界面回到上一次已确认的状态。
- 并发测速时分别跟踪尚未完成的任务，防止重复发起同一测试。重新连接后，旧连接迟到的测速结果不会提前清除当前测速的加载提示。

### 日志、终端与按需连接

- 日志页的「到文件」可打开导出界面，关闭搜索时同步清除筛选。终端启动期间显示加载状态，背景和对比度跟随终端主题，iOS 恢复「始终显示符号栏」选项。
- 按需连接规则可通过菜单上下移动，也可在编辑页删除。保存前会校验 DNS 和 URL 条件并统一格式。尚未创建隧道配置时也会保留开关偏好。
- Taildrop 连续发送失败时依次显示提示，避免弹窗互相覆盖。应用无响应报告保留 Hang 标记，方便与崩溃报告区分。

### 客户端与配置兼容

- SFA 更新至 0.1.65（构建号 753），配套更新 ARM64 和 x86_64 的 libbox AAR。[Satelite 同版 APK](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.65)（构建号 77）已独立发布，提供 arm64-v8a 和 x86_64。
- iOS 和 macOS 构建已上传 TestFlight，测试组可用性尚未确认。本版沿用现有 JSON 配置字段和默认值。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.65) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.65/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.65/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.65.md)

## [v0.1.64](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.64) — 2026-12-16

本次更新涉及 **4 个仓库，共 43 个新增提交**。

### TUN 分流与 DNS

- 修复关闭自动路由后，客户端拿不到 TUN DNS 服务器地址的问题。使用 `auto_route: false` 自行分流时，只要显式设置了非 `disabled` 的 `dns_mode`，libbox 就会把 DNS 地址交给客户端。Apple 客户端可据此配置隧道 DNS，无需为获取地址打开自动路由。
- 关闭自动路由且未指定 `dns_mode` 时，仍默认禁用 TUN DNS。显式设置 `dns_mode: disabled` 也不会下发地址。本版未新增配置字段或修改默认值。

### Android 自动重定向与网络切换

- SFA 现在可以从 Info 日志区分「开关是否生效」和「重定向是否启动」。`auto_redirect decision` 列出配置文件、应用覆盖值、自动路由状态和最终选择。启动成功后，`auto_redirect started` 会标明使用平台 Root（`platform-root`）还是进程内实现（`process-internal`）。
- 开关优先级保持不变。应用提供覆盖值时，以应用开关为准，且必须同时开启 `auto_route`。没有应用覆盖时沿用配置文件，单独开启 `auto_redirect` 而关闭 `auto_route` 仍会报错。
- 修复 Android 注销默认网络监听时可能找不到原注册记录的问题。即使注册和注销经过不同的 `sing-ffi` 包装对象，也能正确释放监听器。服务关闭后，旧监听器迟到的回调不会再改写默认接口、网络类型、计费或受限网络状态。

### HTTP 回退与服务重载

- HTTP 传输、Naive 和 TrustTunnel 等共用的 HTTP 客户端在关闭时一并关闭备用传输。HTTP/3 转向 HTTP/2、HTTP/2 协商后准备降到 HTTP/1.1 时都会重新检查关闭状态，避免服务已停止又通过备用连接发起拨号。关闭前已经开始的拨号仍可完成。
- 修复回退途中因服务关闭而拒绝请求时，未被读取的请求体可能没有释放的问题。HTTP/2 和回退层同时处理同一次错误时，也不会重复关闭底层请求体。
- 仍有两种请求体清理情况尚未覆盖，分别是重试时 `GetBody` 失败，以及 HTTP/3 并行尝试期间 HTTP/2 又降到 HTTP/1.1。

### MASQUE 与桌面连接

- 修复 MASQUE CONNECT-IP 回包可能丢失认证用户身份的问题。宿主同时提供匿名等待写入和可携带用户身份的普通写入接口时，优先保留用户身份。宿主只提供匿名接口时仍可正常写回。
- 修复桌面端较早发起的独立调用结束时，可能把后来建立的控制连接一起关闭的问题。每次调用只清理自己使用的那一代连接，Windows 本地 USB 服务也采用相同处理。

### 客户端与 libbox 集成

- iOS Hako 风格首页恢复上传与下载、状态与连接两组卡片的独立背景和边界。
- SFA 更新至 0.1.64（构建号 752）。自行集成 libbox 时需同步更新 AAR 和生成绑定，按新增的 `InterfaceUpdateListener.Identity()` 配对注册与注销。每个监听器只能启动一次，关闭后再次监听需创建新实例。
- [Satelite 同版 APK](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.64) 已独立发布，提供 arm64-v8a 和 x86_64。主发布页提供两个架构的 SFA、Apple Libbox 和 iOS 自签用未签名 IPA。macOS 提供 Apple 芯片命令行包，未提供 DMG。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.64) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.64/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.64/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.64.md)

## [v0.1.63](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.63) — 2026-12-15

本次更新涉及 **5 个仓库，共 155 个新增提交**。

### libbox 与客户端升级

- 内核与 Android、Apple、Satelite 一起从 gomobile/gobind 迁到 `sing-ffi`。代理配置格式保持不变。自行集成 libbox 的应用需要重新生成绑定并同步更新调用代码，旧绑定不能直接搭配新库。

### 自行集成 libbox

- 连接管理改用 `Get`、`Query`、`Events` 分别读取单条连接、按条件查询列表和订阅后续批量变化。迁移时需一并调整事件回调和可空参数，避免沿用旧绑定逐条读取连接的方式。
- 实现本地 DNS 的客户端需要改为异步返回结果。使用自签回环的 Apple 客户端要通过新版 `TunOptions` 传递回环选项，配置恢复接入点为 `ConfigureConfigRecovery`。

### 绑定生成与打包

- 迁移保留内核 Go API。自建客户端还需核对 `JudgeFlow` 传递文件描述符的约定。Android 继续交付 AAR 和 `libbox.provenance`，SFA 版本码为 751，独立发布的 Satelite 版本码为 75。
- 构建工具固定使用 `sing-ffi v0.1.0-beta.5`。Apple 在生成静态 XCFramework 时检查运行时适配是否已打入包内，Windows 修正生成器可执行文件后缀。修复 IPA 文件列表较长时校验脚本可能提前退出的问题。

### 平台交付

- SFA 同步更新两个 ABI 的绑定。Apple 通过 SwiftPM 引入 Libbox，保留自签与本地回环配置。iOS 和 macOS 已上传 TestFlight，测试组可用性尚未确认。
- 桌面端内嵌 Dashboard 的分组页显示完整出站名，可从组标题或折叠网格展开和收起成员。
- [Satelite 同版 APK](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.63) 已独立发布，提供 arm64-v8a 和 x86_64。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.63) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.63/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.63/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.63.md)

## [v0.1.62](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.62) — 2026-12-15

本次更新涉及 **6 个仓库，共 382 个新增提交**。

### VPN、认证与路由

- 新增 IKEv2 endpoint 及 DNS 支持，自行构建需开启 `with_ikev2`。认证用户信息可随入站转交和流量判断传递，IKEv2、OpenVPN、MASQUE 可按用户分配地址池和路由。
- MASQUE 可配置静态地址、协议选项、H2 CONNECT 与 Capsule。WireGuard 改进网络恢复后的重试，MPTCP 拨号覆盖双栈路径。

### 传输与客户端

- 修复 VLESS Vision 与新版 sing-vmess 的回调接口不兼容问题，并接入双向 splice 修订。修正 HTTP/2 代理转发的请求协议方案。
- Darwin 更新本地 DNS 处理，libbox 补充多语言日志。Android 配套更新内核绑定，集成时应使用同版库。

### 系统 VPN 与本地服务

- 系统 VPN 接口在重新配置后恢复原有名称，减少依赖接口名称的规则失效。Tailscale 和 tailcat 接收配置的入站 UDP 超时，未指定时沿用默认值。
- 修复 gRPC-lite 读取空消息时的处理，以及 SOCKS5 UDP 中继地址的选择。USB/IP 客户端取消操作和静态服务器状态查询也得到修正。

### 用户身份与系统服务

- 从入站转交到 `JudgeFlow` 判断都保留认证用户。本机生成的 ICMP Packet Too Big 回送给 VPN 会话时也会带上用户信息，便于多用户共用端点时按原路由返回。
- WireGuard 上一次恢复失败后可以重新尝试，旧的生命周期通知不会卡住新一轮恢复。Darwin 修复本地 DNS 查询取消及旧系统兼容问题，Linux 修正 systemd 服务刷新 systemd-resolved 缓存所需的 polkit 权限。

### 证书、日志与移动端

- 统一证书提供方的接入方式，加入 52 种语言的本地化资源。libbox 等服务启动后再读取默认日志级别，避免客户端显示启动前的值。
- Android SFA 升至 0.1.62（版本码 750），两种架构的 AAR 均在 Vision 修复后重新构建。移动端仍使用 `http2legacy`，此版未重建 Naive 和 Cronet 原生库。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.62) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.62/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.62/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.62) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.62.md)

## [v0.1.61](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.61) — 2026-12-13

本次更新涉及 **7 个仓库，共 925 个新增提交**。

### 连接与转发

- 修复 HTTP/2 预留请求槽后、实际发送前收到 GOAWAY 的竞态。Darwin 原生 UDP over TCP 写包时为协议头预留空间。
- TUN 分别判断 IPv4 和 IPv6 路由范围，只配置 IPv4 包含规则时不会连带排除 IPv6。

### HTTP 请求重试与连接退出

- 仅当 HTTP/2 明确确认请求尚未被连接接纳，才在原超时预算内换一次连接。对端直接返回 GOAWAY 错误时不会自动重发，防止服务端重复处理请求。
- HTTP/3 流可安全重复关闭，连接存活检查会识别 QUIC 空闲超时。正式构建继续使用既有 HTTP/2 实现，避免不同平台选中不同的标准库包装方式。

### FakeIP 与分发

- 持久化失败会报告错误并保留重试，旧批次不能覆盖较新的映射。重启后重新加载已提交记录，降低地址复用时解析到错误目标的风险。
- macOS 图形客户端移至 TestFlight，正式附件保留 arm64 命令行包，取消 GUI DMG。

### 地址分配与恢复

- FakeIP 从查找、选址到确认已分配区间都在同一次加锁期间完成。等待写盘的映射不会遮住已提交记录，重试成功的地址也会纳入保护范围，避免并发分配时重复使用。

### 多网卡与入站分流

- 指定接口的 DHCP DNS 会在该接口状态变化时刷新。其他网卡更新不再反复触发同一组 DNS 服务器重载。
- 普通 Shadowsocks 入站补齐监听器的 `detour` 信息。TCP 和 UDP 流量都会向后续路由传递转交来源。

### Windows 服务诊断

- Windows 后台服务停止超时时会留下包含版本与协程调用栈的崩溃报告，便于排查关停卡在哪一步。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.61) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.61/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.61/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.61) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.61.md)

## [v0.1.60](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.60) — 2026-12-09

本次更新涉及 **13 个仓库，共 1405 个新增提交**。

### 升级前检查

- AnyTLS 入站必须配置 TLS，缺失时会在启动阶段报错。认证前的短读会继续等待完整前缀，超时后已读数据可交给配置的回退后端。
- QUIC 的 `initial_packet_size` 和 `initial_packet_size_ceiling` 可用 0 表示未设置。显式设置时至少为 1200 字节，上限字段不能超过 65535。`route-options` 和 `reject` 动作中的未知字段也会导致加载失败。

### 会话与保活

- Mieru 入站新增 `tcp_idle_timeout`，默认关闭，启用时最短为 `1m`。收到超大 UDP over TCP 帧时只丢弃对应数据报，保留其余 UDP 会话。
- WireGuard peer 的 `persistent_keepalive_interval` 仍可填写固定秒数。带 `with_awg` 的构建还支持 `min-max` 区间，未编入该能力时会拒绝区间写法。

### AnyTLS 与握手兼容

- AnyTLS 双方都支持半关闭时，第一个 FIN 只结束一方的发送，另一方可以继续回传数据，第二个 FIN 才关闭整条流。重复调用 `CloseWrite` 不会再次关闭，连接旧版对端时仍沿用完整关闭。
- uTLS 现在会将 `tls.alpn` 实际写入 ClientHello。`randomized` 为每条连接单独生成随机种子，同时保留混合密钥交换和 ALPN。服务端 `handshake_timeout` 也会中止一直不发数据的握手。
- REALITY 用 17 KiB 缓冲接收目标记录，修复证书记录接近上限时已认证连接被误送到回退站点的问题。回退证书按本次连接的根证书和时钟校验。
- ECH 按查询名缓存配置，同名并发查询合并执行。服务器提供的重试配置只用于本次拨号，TTL 为零时不会再次取到刚被拒绝的旧配置。

### 上传与隧道

- XHTTP packet-up 新增 `sc_max_inflight_posts`，默认 1。H2/H3 可配置重叠 POST，HTTP/1.1 始终串行。上传失败会取消相关请求，避免重复发送。
- MASQUE 数据报新增实例级共享上传预算。CONNECT-UDP 在目标套接字就绪后才返回成功。
- H3 收到 GOAWAY 后停止分配新流，已接受的流可以跑完。只有尚未写出数据且无法再开流时，才换连接重试一次 CONNECT。等待本地建连额度超时不再被判为网络故障。

### XHTTP 与 HTTP 隧道兼容

- XHTTP 根据已识别的 User-Agent 配套生成请求头。默认 Host 去掉端口，packet-up POST 不再附带 Content-Type。
- MASQUE 允许服务端省略 Capsule 协商响应头，明确返回不兼容值时才拒绝。外层 QUIC 能承载的包长会限制内层实际发包，避免只调整初始值后又探测到过大尺寸。

### QUIC 与协议修复

- 嵌套 QUIC 将外层路径已确认的容量作为包长上限，Hysteria v1 也使用这项信息。TrustTunnel 可以结束发送后继续接收响应。
- 修正 TUIC 凭证热更新时的间歇认证失败。Naive 启用回退后，主引擎启动失败也可由独立 H2 引擎承接。

### 策略组与故障切换

- URLTest 区分目标拒绝与节点故障。嵌套组按实际拨号的节点记录失败，避免一个目标拒绝连接就让整组退出其他目标的轮换。
- 启用负载均衡 `failover` 后，普通组仍只尝试一个备选。嵌套组用完备选仍失败时，外层可再换一次成员。连同首次拨号总共最多三次，增加嵌套层数不会继续放大重试。

### DNS 与 TUN

- FakeIP 地址池耗尽时默认解析失败，防止旧地址被重新分配给其他域名。确需循环复用时显式设置 `exhaustion: "wrap"`。数字形式的 `fallback_delay` 开始提示弃用，建议改写为时长字符串。
- TUN 空闲读任务减少长期持有的缓冲区，macOS 客户端接入原生 TUN。

### 域名解析与连接测试

- 搜索后缀返回 SERVFAIL 时继续尝试其他候选和原始名称。最后一次查询超时时，不会用先前的 NXDOMAIN 覆盖并缓存结果。嗅探能否替换域名也会按 FakeIP 的恢复来源判断。
- 连接测试把缓存命中、未命中和未测量分开显示，命中时可查看记录年龄与 TTL。HTTPS 和 SVCB 记录里的 IPv4、IPv6 地址提示也进入反查映射。

### TUN、WireGuard 与 Tailscale

- `stack: "system"` 的 TCP NAT 空闲超时从 5 分钟延长到 2 小时，降低空闲 SSH 和数据库连接丢失映射的风险。UDP 回包也会刷新计时，持续下载时不再因上行流量少而过期。
- 未编入 `with_gvisor` 的程序收到 `gvisor` 或 `mixed` 时会改用 sing-tun 自带协议栈。自动重定向下支持桥接转发，转发 NAT 补齐 UDP 映射和分片处理。
- WireGuard 分开限制每个 peer 的队列与全局待发包总量，加密工作线程按容器 CPU 配额调整。修复握手索引和定时器持有旧 peer 的问题。Clash 订阅中负数保活间隔按关闭处理。
- Tailscale 适配批量读包，修正 Darwin 上报文偏移 4 字节的问题。后台服务新增 `TailscaleReauthenticate`，可为端点重新发起认证。

### DNS 缓存与移动端内存

- DoH 临时回退到 HTTP/1.1 后，换网可重新尝试 H2。混合 DNS 应答中存在 TTL 为零的记录时，不再沿用其他记录的较长有效期。
- Android 收到严重内存压力通知时，默认优先回收资源，避免直接重置网络。空闲 WireGuard 设备可在压力下释放，出现新流量时再恢复。

### 内存回收与配置恢复

- 默认仅报告内存危机时，也会先清理一级缓存再重新判断压力。低于恢复水位且 Go 运行时可归还至少 512 KiB 时，每个静默周期可主动归还一次堆内存，保留现有连接。
- 单个组件清理异常时，剩余组件继续退出。配置事务先把提交记录写入磁盘，再发布结果并原子替换生效文档，降低断电后读到新旧配置混合状态的风险。

### 客户端交付

- 首次在主发布页提供 SFA 的 arm64-v8a 和 x86_64 APK，可与原版 SFA 并装。本版另有未签名、未经公证的 macOS GUI DMG。iOS 与 macOS 已上传 TestFlight，处理结果以测试平台为准。

### 移动端与桌面端

- Apple 隧道意外退出时会把原因交给系统，避免界面一直显示已连接却没有流量。每次隧道启动最多上报一次故障，旧隧道迟到的通知不会关闭新隧道。
- Apple 在无法取得 utun 文件描述符时可通过 PacketFlow 转发。关闭 `auto_route` 后仍会设置 MTU、DNS 和接口地址，便于自行管理路由。
- Android 新安装默认开启内存限制，已手动关闭的用户保留原设置。客户端将前后台、亮屏、唤醒和系统内存压力等级交给内核判断，减少进入 Doze 时直接暂停隧道造成的中断。
- Linux 桌面包改名为 `sfl`，不再创建 `/usr/bin/sing-box` 链接。此版 macOS DMG 内应用显示的是上游版本 `1.15.0-alpha.13`（构建 10），与附件文件名的发布号不同。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.60) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.60/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.60/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.60) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.60.md)

## [v0.1.59](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.59) — 2026-12-02

本次更新涉及 **1 个仓库，共 149 个新增提交**。

### 配置兼容

- `fallback_delay` 开始接受文档中的时长字符串，例如 `"300ms"`。已有的数字写法仍可读取，本版尚未对其发出弃用提示。

### DNS 与隧道

- 换网时保留仍有效的 DHCP 服务器，libbox 上报实际生效的 DNS 模式。TUN 在路由判断前处理来自链路本地地址的 DNS 请求。
- REALITY 回退遵守握手超时。WireGuard 不再给每条隧道内 TCP 连接强制设置 15 秒保活，恢复平台或出站设定。

### Apple 分发

- 签名与 TestFlight 上传纳入发布流程。本轮 iOS 流程受阻，macOS 尚未开始，未确认测试组可用。

### Tailscale 按需休眠

- 如果端点仍在恢复时又收到空闲通知，会先记下请求，恢复完成后重新检查是否仍需暂停，避免没有流量时长期保持活跃。

### 配置迁移与错误提示

- 数字形式的 `fallback_delay` 仍按纳秒读取。例如要等待 300 毫秒，应写 `"300ms"`，直接填 `300` 只代表 300 纳秒。
- TUN 继续支持 `auto_redirect_tproxy_mark`。`multi_queue` 配置不兼容时，报错会指明所用协议栈。DNS 交换失败会写日志，策略主动拒绝的请求不会当作故障。
- TLS 重试时保持 ALPS 与 ALPN 的协议列表一致。路由判断会先排除无效地址，避免错误命中 IP 集合。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.59) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.59/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.59/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.59) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.59.md)

## [v0.1.58](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.58) — 2026-12-01

本次更新涉及 **4 个仓库，共 66 个新增提交**。

### AmneziaWG 升级提示

- 此前可以通过检查却不会生效的 `Id`、`Ip`、`Ib` 现在会在加载时报告错误，并指出字段和构建档位。如需配置伪装包，请直接填写 `I1` 字符串。

### DNS 启动与服务停止

- 在组件开始解析前准备好 DNS 缓存和网络管理器，避免启动后的首批请求跳过缓存。
- 路由和协议关闭时等待已取消的任务退出。Naive 引擎的创建和关闭也按生命周期协调，原生引擎按需启动，减少连续重载时旧资源仍被占用的问题。

### 原生引擎与停止流程

- Naive 在空闲时可释放原生引擎。仍有原生调用执行时会一直保留引擎，最后一个使用者退出后才允许清理。
- 清理任务出现异常时仍会通知等待方，更新器在启动前也可以安全关闭。内存回收不再采用读取失败的占用数据，批量关闭连接后会再执行回收。

### 故障定位

- Mieru 每次回退尝试单独计算超时并区分四类原因。连接关闭后，历史记录也会保留排障需要的诊断字段。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.58) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.58/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.58/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.58) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.58.md)

## [v0.1.57](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.57) — 2026-11-29

本次更新涉及 **5 个仓库，共 289 个新增提交**。

### 路由与 FakeIP

- 批量处理路由决策时丢弃被较新结果取代的操作。连接退出前提前开放重连窗口，减少短时间内重新建连时的等待。
- FakeIP 候选使用各自的域名和实际决策标签参与选择，避免多个候选互相覆盖。

### HTTP/3 与 TLS

- 调整 H3 探测的时间预算与失败归属，区分调用方取消和路径故障。TLS 分片与握手资源随请求结束释放。

### DNS 内存与协议恢复

- DNS 内存缓存同时限制记录条数和总字节数，减少少量大型应答占满缓存的风险。内存紧张时优先回收可重新生成的缓存。
- 只有允许重发的请求才会用于探测 H3 是否恢复。证书或身份校验失败单独报告，避免误判为 UDP 路径故障。
- HTTP 和 SOCKS 代理在 TCP 接通后仍会限制代理握手等待时间。关闭连接会中止 TLS 分片等待，TLS 1.3 握手完成后及时释放 uTLS 握手状态。

### 规则匹配与转发次序

- TUN 预匹配和实际拨号都按候选自己的地址族、地址及命中规则应用路由选项。反查缓存提供的域名只作参考，避免把其他连接曾使用的域名当成本次目标。
- 停止服务时，批次里还没有执行的路由操作会被取消并释放资源。只有确认写入前就被拒绝的操作才允许回退，避免重复发送已经写出的数据。

### 内存压力与断线重试

- 内存危机触发的回收会释放连接各自保留的额度，限制集中重连的频率。后台服务应用配置后也会释放不再需要的原始文档。
- 同一路径一次只执行一个 H3 恢复探测，等待其他拨号的时间也计入调用方的超时。修复 Windows 在 TLS 分片等待结束时可能重复写入的问题。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.57) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.57/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.57/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.57) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.57.md)

## [v0.1.56](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.56) — 2026-11-28

本次更新涉及 **9 个仓库，共 275 个新增提交**。

### 内存回收与隧道恢复

- 按实际扩容的缓冲区计算内存开销，双向复制同时增长时也受总预算限制。用户态 AmneziaWG 可释放空闲的重型组件，保留的流再次使用时按需重建。

### 测速显示

- URLTest 将失败的探测明确显示为超时，避免沿用上次成功的延迟值。

### 隧道关闭与规则更新

- Hysteria2 可以在请求发送完毕后单独关闭写方向，继续接收服务端回复。Mieru 中继也能把发送结束的信号传递到入站会话。
- MASQUE 在会话真正退役时释放内部虚拟设备，避免反复重连后仍保留旧设备。
- 本地规则集的派生缓存会核对实际文件内容。远程地址改变后，不再用旧地址对应的 HTTP 304 结果确认新规则有效。

### 设备保留与按需分配

- 只要 UDP 关联仍然活跃，用户态隧道就会保留设备，转发包装层也保留底层按包读写的能力。已释放设备可由原先保留的流重新唤起。
- 路由、测速和中继按实际复制方式申请扩容额度。连接刚开始转发、缓冲尚未增长时不会提前占用额度，多个缓冲也不再合并成一次计费。

### 节点与缓存一致性

- Apple 和桌面端同步显示 `Timeout`。手动测速的结果要能对应到测量时的节点，避免订阅刷新后把结果记到替换节点上。
- 订阅缓存每次抓取只编码一次，路径缓存改为流式处理。相同节点被复用时，引用登记与最后一次释放同步执行，避免节点刚被选中就被回收。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.56) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.56/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.56/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.56) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.56.md)

## [v0.1.55](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.55) — 2026-11-20

本次更新涉及 **4 个仓库，共 57 个新增提交**。

### 连接复用与证书更新

- TrustTunnel 借出会话时同步登记活跃流，避免被空闲清理误关。AnyTLS 复用前检查网络代次，切网或唤醒后绕开失效会话。
- 证书重载时协调新旧配置切换，并统一两条构建路径的 ClientHello 行为，减少更新前后握手结果不一致的问题。

### 休眠恢复与证书轮换

- AnyTLS 在内存紧张时只清理空闲会话。设备从睡眠恢复时还会检查一直挂着流却没有收发数据的旧会话，防止新请求继续复用失效连接。
- 服务端串行处理续期和证书库重载，避免先发起、后完成的旧读取覆盖新证书。Windows 客户端同步到 Go 1.27.4，安装包中的后台服务也会核对编译工具链。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.55) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.55/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.55/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.55) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.55.md)

## [v0.1.54](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.54) — 2026-11-19

本次更新涉及 **2 个仓库，共 72 个新增提交**。

### FakeIP 地址安全

- 缩小地址池时检查整个已分配区间，拒绝与客户端仍持有的旧地址冲突的配置。即使移除 FakeIP 服务器，旧地址也能继续被识别。

### 构建与兼容

- 更新 gRPC、Brotli、压缩库及 `golang.org/x/net` 等依赖，修复本版扫描确认的 13 项可达漏洞，将 Go 模块最低版本提高到 1.26.0。继续保留既有 TLS ClientHello 的默认密钥份额行为。

### 连接池与订阅

- 已关闭的 HTTP 客户端不再重建传输。Naive 回收空闲资源时保留活跃隧道。订阅节点被替换或删除后，新节点不会继承旧测速结果。

### 换网与连接分配

- 创建连接后，在交给请求方前再次确认网络是否仍然有效。旧网络的结果不能进入新连接池，已关闭的传输拒绝新拨号。容量恢复时优先唤醒已经排队的请求。
- TrustTunnel 在 Go 1.27 下继续使用与 Chrome 一致的 HTTP/2 连接前言。FakeIP 在启动完成前收到查询时也能安全返回，避免触发崩溃。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.54) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.54/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.54/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.54) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.54.md)

## [v0.1.53](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.53) — 2026-11-18

本次更新涉及 **1 个仓库，共 29 个新增提交**。

### iOS 稳定性

- 修复 v0.1.52 升级 Go 后内存采样记录布局不匹配的问题。iOS 隧道扩展收到内存压力通知时可能崩溃，建议使用上一版的用户优先更新。

### 客户端控制

- 加强 libbox 控制通道在断开和取消时的处理，减少客户端等待已经失效的操作。
- 命令套接字增加互斥保护，旧客户端退出时只清理自己的连接。

### 订阅刷新

- 换网导致请求在到达服务器前被拒绝时，远程 Provider 会重试。手动刷新与定时任务冲突时，等待时间按调用方的超时设置计算。

### 异常退出后的重启

- 命令服务会区分仍有进程监听的套接字和崩溃后残留的文件。启动时检查路径归属，避免旧实例清理时误删新实例的通信入口。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.53) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.53/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.53/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.53) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.53.md)

## [v0.1.52](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.52) — 2026-11-17

本次更新涉及 **9 个仓库，共 46 个新增提交**。

### 自行构建与传输兼容

- 官方构建使用 Go 1.27.4。自行编译请同步工具链与发布标签，三个预设档位沿用 `http2legacy`，避免 HTTP/2 包装层与新版标准库不兼容。
- 更新 Cronet 绑定与聚合包。使用本版的 iOS 集成建议升级到 v0.1.53，修复内存压力下的扩展崩溃。
- 关闭 `badlinkname` 的自定义构建不提供 extended CONNECT。依赖该功能的部署请核对构建标签。

### 代理认证与站点兼容

- 启用伪装站时，未通过认证的 CONNECT 会以访问根路径的 GET 请求交给站点处理，避免把隧道请求原样转发给普通网页服务。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.52) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.52/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.52/docs/FORK-CONFIGURATION.md) · [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.52) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.52.md)

## [v0.1.51](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.51) — 2026-11-15

本次更新涉及 **2 个仓库，共 22 个新增提交**。

### TrustTunnel 断流恢复

- 为 CONNECT 建立设置等待上限。H3 连接仍显示存活却不再响应时，将其从连接池退役，允许开启回退的出站尝试 H2。
- 区分证书或名称不匹配与一般 QUIC 连接故障，避免把可恢复的断流记成身份验证失败。旧网络的失败记录不再影响新网络。

### 切换节点

- 实际选择发生变化时，策略组可取消仍在建连的旧请求。已经建立的连接继续遵循原有中断策略。

### 策略组退出

- URLTest 组关闭后停止提供成员，新的拨号会立即返回关闭错误。迟到的访问或启动通知也不会重新拉起后台测速。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.51) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.51/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.51/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.51.md)

## [v0.1.50](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.50) — 2026-11-14

本次更新涉及 **8 个仓库，共 126 个新增提交**。

### 日志默认值

- 未指定日志级别时，默认值从 `trace` 改为 `info`。若需继续查看调试细节，请显式设置 `log.level`。

### 配置校验与平台日志

- `sing-box check` 会先校验实际填写的日志级别，拼写错误可在启动前发现。检查期间的构造警告写入标准错误，Naive 未指定拥塞控制时也会提示默认使用 CUBIC。
- 该设置只控制内核日志，客户端平台日志仍可独立筛选 debug 和 trace 消息。

### 隧道与 Apple 客户端

- WireGuard 修复重复握手响应的并发处理和较大 IPv6 载荷的长度计算。QUIC 套接字经过混淆层包装后也能设置底层缓冲区大小。
- Apple 客户端修复隧道扩展恢复时遗漏解锁的问题，并减少调试诊断对界面刷新的影响。

### 透明转发与桌面端

- 关闭自动重定向时先停止接收新连接，再撤销规则、路由和队列，避免退出过程中仍有连接进入已经失效的转发路径。
- 桌面端会把无法识别的订阅状态明确显示为失败，避免一直显示等待中。内嵌面板补齐远程更新结果的本地化文案。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.50) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.50/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.50/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.50.md)

## [v0.1.49](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.49) — 2026-11-14

本次更新涉及 **3 个仓库，共 11 个新增提交**。

### Apple 远程配置

- iOS 和 macOS 客户端现在会完整展示远程订阅的两部分更新结果。修复三处 Swift 调用缺少报告参数标签导致的编译错误，发布前增加配套客户端编译检查。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.49) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.49/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.49/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.49.md)

## [v0.1.48](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.48) — 2026-11-14

本次更新涉及 **3 个仓库，共 63 个新增提交**。

### 并发建连与 QUIC

- HTTP/3 握手、XHTTP 的 H3 连接池和 QUIC 传输在创建真实连接时统一申请额度。AnyTLS 首批并发流也受相同限制，已有会话仍可复用。
- 统一多条 QUIC 路径的拥塞控制选择，减少相同设置在不同传输中产生的行为差异。
- HTTP 和 MASQUE 入站开始应用 `quic_congestion_control`。它与 `bbr_profile` 同时设置会导致加载失败，升级前请只保留一项。
- DNS 查询也受并发额度约束。本地排队造成的失败不会直接记为代理节点故障。

### DNS 并发与后台耗电

- 同步、异步 DNS 查询和路由查找共用上限，最多 256 个查询执行、256 个排队，排队最多等待 2 秒。规则解析、嗅探和订阅查询也受限制。
- 严重内存压力下暂停周期测速和 DNS 后台刷新，仍允许手动测速。仅收紧容量时保留故障切换所需的测量，释放压力后可恢复后台任务。

### Naive 与 XHTTP

- Naive 入站按 `network` 决定是否开启 UDP 监听，QUIC 只协商 `h3`，避免配置检查通过却没有启动监听。XHTTP 关闭上传请求时会一并关闭底层请求体。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.48) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.48/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.48/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.48.md)

## [v0.1.47](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.47) — 2026-11-13

本次更新涉及 **1 个仓库，共 24 个新增提交**。

### 移动端协议支持

- 移动端共享构建补齐 `with_trusttunnel` 和 `with_awg`，修复 Apple Libbox 加载相关配置时报协议未编入的问题。使用这两种配置的移动端集成请更新配套库。

### 握手与探测

- TrustTunnel 和 Naive 双传输入站分别为 TCP、QUIC 选择 ALPN。修复 URLTest 并发发布结果时可能重复关闭通道的问题，NXDOMAIN 也不再作为异常错误记录。

### 并发复用与释放

- 同一批 TUIC 或 Hysteria2 首次请求共享一次双栈竞速，避免每条流各建一对连接。两个地址族同时返回时，恢复状态也能正确更新。
- XHTTP 在取出复用连接时就预留流位置，TrustTunnel 在 CONNECT 完成前就记录在途请求，防止空闲清理提前关闭连接。修复连接池重试留下拨号记录和重复注销网络监听的问题。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.47) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.47/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.47/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.47.md)

## [v0.1.46](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.46) — 2026-11-13

本次更新涉及 **1 个仓库，共 14 个新增提交**。

### TrustTunnel 回退

- 使用 `quic: true` 的出站新增 `quic_fallback_to_h2`，默认关闭。同一节点需同时提供 H3 和 H2。启用后，H3 建连失败或超时可改走 H2。
- 冷却期间新会话直接用 H2，到期后由新请求重试 H3。换网会清除判断，已建立的流不会迁移或重放。

### 触发条件与等待时间

- 开启回退后，H3 建连先尝试 3 秒，失败后进入 30 秒冷却。没有新请求时不会定时唤醒探测。H2 和 H3 分开协商 TLS，证书校验失败、远端 TLS 告警、认证拒绝和主动取消都不会触发降级。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.46) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.46/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.46/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.46.md)

## [v0.1.45](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.45) — 2026-11-13

本次更新涉及 **13 个仓库，共 1046 个新增提交**。

### 升级前检查

- `hidden` 只适用于策略组。希望隐藏某个订阅分组时，应把它写在组上，写到普通协议节点会导致配置解析失败。
- WireGuard endpoint 一旦填写 AWG 参数，缺少 `with_awg` 的程序会拒绝启动，避免按普通 WireGuard 参数发起连接。

### 新协议与传输

- TrustTunnel 入站和出站支持 H2 或 H3，可在隧道内承载 TCP、UDP。入站 `network` 选择外层监听，出站 `quic` 选择 H3。本版选择 H3 后不会自动切到 H2。
- 在现有 WireGuard endpoint 上配置 AmneziaWG 3.x/3.1，继续共用设备、peer 和路由。自编译分别需要 `with_trusttunnel`、`with_awg`。移动端 Libbox 要使用补齐这两个标签的 v0.1.47 或后续版本。
- Naive 回退到 H2 时改用关闭 QUIC 的独立引擎。Hysteria2、TUIC 首次建立会话时可让两种地址族竞争，分别记录结果。

### 协议互通与连接迁移

- 换网时，QUIC 会尝试把活跃流迁到新路径。旧路径失效后仍可继续验证候选路径，用户取消迁移也不会给候选路径记一次失败。
- HTTP/3 分别处理对端明确拒绝、请求尚未被处理和建连超时。若 CONNECT 已收到答复，即使本地等待窗口刚好结束，也保留代理答复。仅允许 H3 的配置不会擅自尝试 TCP。
- Snell 在读到截断流时清理服务端会话，防止上条流迟到的写入混进下一条复用流。SOCKS UDP 拒收其他主机发来的数据报，UDP over TCP 在处理结束后释放载荷缓冲。
- 修复 Hysteria 混淆层关闭时打断重传的问题，改进 OpenVPN 重协商和密钥交换方式的兼容性。

### DNS、规则与策略组

- 双栈候选按地址族交错进入拨号队列，过期网络的结果不再更新当前偏好。DNS 查询历史可查看实际应答端点并按需清空。
- 路由动作 `resolve` 新增 `match_only`，可先用 IP 规则判断去向，再把原域名交给代理。大批 `domain_keyword` 预先编译，远程规则集通过校验后再切换。
- `selector`、`urltest` 和 `loadbalance` 可用 `hidden` 隐藏辅助组，路由引用仍然有效。URLTest 可开启 `failover`，平时只测稳定成员，失败后扩大探测范围。默认仍测全组，相同测量可共享结果。

### 规则预览与重载

- 客户端可以在启动内核前检查配置引用、默认值和当前构建支持的能力。更新时会比较具体字段值，说明哪些修改需要重启，即使只改了原有字段的内容也能识别。
- 只想判断某个域名会命中哪条规则时，可以预览 DNS 和路由决策，无需实际发起连接。需要验证目标是否可达时，再运行主动诊断。

### 并发与内存

- 多个 XHTTP packet-up 流共用同一内核实例的上传字节预算。TUN 和 UDP 队列也按字节限额，双向转发缓冲扩容前都要检查可用空间。
- 新建 QUIC 连接或 AnyTLS 会话时才计入创建额度。等待同一会话的请求可以共享一次建连，单个等待者取消不会中断其他请求。

### 流量高峰与空闲回收

- XHTTP 同时核算排队中和已经发出的上传数据，并为控制消息预留空间。TUN 的 UDP 队列同时检查单个会话和全部会话的占用，避免一个突发流量大的应用挤占所有缓存。换网后，旧连接池停止接收新请求，正在使用的连接可逐步退出。
- 转发缓冲申请扩容失败后仍可用小缓冲继续复制。内存诊断按对象记录持有者，列出正在排空的连接池、参与回收的组件和实际释放量。 规则执行到需要进程路径的条件时才查询路径。
- Naive 通过 Cronet 的创建回调统计底层连接，区分引擎重建前后的连接。多个 CONNECT 共享连接时，可结合隧道请求和实际建连数判断复用情况。

### 配置、诊断与客户端

- 配置更新会保存最近一次成功应用的内容，失败时可恢复。应用、重载和选择节点各自带请求标识，客户端能区分当前操作的回执与迟到的旧结果。
- 主动诊断按实际路由目标拨号，展示 DNS 决策和协议握手进度。Android、Apple、桌面端和内嵌 Dashboard 同步更新，集成时请配套升级。

### Android、Apple 与桌面端

- Android 接入自动重定向和网络接口的 DNS 搜索域，切换节点后读取内核确认的选择。Apple 同步核对分组选择与重载结果，并调整 iOS 卡片配色。
- 桌面托盘与内嵌 Dashboard 按请求确认节点选择。配置应用和订阅更新绑定到已确认的内核实例，切换实例后到达的旧结果不会覆盖当前界面。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.45) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.45/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.45/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.45.md)

## [v0.1.44](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.44) — 2026-11-07

本次更新涉及 **2 个仓库，共 18 个新增提交**。

### 订阅更新与链式代理

- 仅含 Provider 节点的组可以作为 `detour`。订阅未加载时按等待处理，避免启动检查误判代理链断裂。
- 同名节点更新时，正在拨号的请求持有旧节点租约，新请求使用替换后的节点。TUN 本地回环也能识别 IPv4 映射地址。

### 节点发布与隧道接管

- 发布订阅前先检查动态出站之间的依赖。选择组重建成员期间，持有旧节点的拨号可以完成交接，避免同名节点刚替换就被提前关闭。
- Apple 客户端等待隧道接管时不再占用服务生命周期锁。停止或重新启动可以中断旧等待，新会话也不会沿用上次成功的标记。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.44) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.44/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.44/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.44.md)

## [v0.1.43](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.43) — 2026-11-07

本次更新涉及 **1 个仓库，共 8 个新增提交**。

### 外部订阅

- 新增顶层 `providers`，可从远程订阅、本地文件或内联配置导入节点。选择组和 URLTest 可指定来源或使用 `use_all_providers`，再用 `include`、`exclude` 筛选成员。
- 订阅尚未下载时可保留静态节点兜底，更新订阅无需逐个改写组成员。

### 订阅格式与导入范围

- 支持 Clash 或 Mihomo YAML、明文和 Base64 分享链接、sing-box 或 JiejieBox JSON 出站列表、Shadowsocks SIP008 及原始节点文档。只导入节点，保留本地策略组、DNS、规则和入站设置。
- 不递归拉取 Clash 的 `proxy-providers`。WireGuard 和 Tailscale 等端点仍需在主配置中声明。

### 更新和故障恢复

- 远程订阅支持定期刷新、缓存和 ETag 条件请求。本地文件发生变化时重新加载。可设置健康检查和 `override_dialer`，统一覆盖导入节点的拨号参数。
- 保留未变化的节点及其连接，单个替换失败时继续使用旧节点。选择组尽量保持原有选择，URLTest 按新成员重建探测列表。
- 下载超时、返回登录页或没有有效节点时保留上次可用集合。订阅日志会隐藏 URL 中的凭据。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.43) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.43/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.43/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.43.md)

## [v0.1.42](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.42) — 2026-11-07

本次更新涉及 **2 个仓库，共 35 个新增提交**。

### Apple 配置与版本识别

- Apple 客户端更新配置切换、隧道设置及命令失败提示。Libbox 版本串改由冻结源码确定。本版没有改动内核 Go 代码。

### 跨平台打包

- 发布由同一入口协调各平台构建，Apple 客户端与 Libbox 使用对应的冻结版本。排查版本不匹配时，可以直接对照客户端显示的内核版本和当版资料。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.42) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.42/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.42/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.42.md)

## [v0.1.39](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.39) — 2026-11-05

本次更新涉及 **4 个仓库，共 237 个新增提交**。

### iOS 安装与本地回环

- 正式附件首次提供未签名 IPA。自签环境可通过本地回环和主机路由把流量交回隧道，安装前需自行完成签名。

### 并发建连

- 新 TLS 握手和 AnyTLS 会话按进程内存压力限制并发创建。大量请求同时到达时，优先使用已有会话，减少短时内存峰值。

### 连接与诊断

- 设备地址变化时中断旧 UDP 套接字，DNS 冷启动建连移出收包路径。Apple 容器目录过深时，控制通道可以改用更短的临时路径。

### 交互请求与后台任务

- TLS 握手会区分交互请求和后台任务。后台批量建连不能借走为交互流量保留的额度，减少网页请求排在大批后台任务之后的情况。

### Apple 隧道诊断

- 配套客户端可以报告隧道已连接但尚未接管流量的状态。所选网络栈无法处理本地回环时，也会明确提示，便于区分签名、隧道和路由问题。

### 内存压力与会话复用

- 高成本建连额度与移动端现有内存压力状态联动。复用现有 AnyTLS 会话开流不再按新 TLS 握手收费，取消、超时和关闭时都会归还占用的额度。

### 自签后的启动检查

- 配套 Apple 客户端按实际签名授权查找可用的 App Group 和隧道扩展。主应用与扩展仍需正确签名并具备 VPN 权限。

### 建连额度与原生库

- 默认允许同时执行 32 个受限任务，最多排队 256 个，等待上限 5 秒，其中 4 个执行位置为交互流量保留。进入预警状态后，并发数、队列长度和等待时间减半。
- 内存诊断增加任务准入计数。多个压力通知先后到达时，只用最新观测结果调整额度。Cronet 与 NaiveProxy 同步补丁并重新构建四个目标的原生库。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.39) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.39/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.39/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.39.md)

## [v0.1.37](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.37) — 2026-11-02

本次更新涉及 **3 个仓库，共 53 个新增提交**。

### Linux 默认值

- Linux TCP 监听默认关闭 MPTCP。依赖多路径监听的部署需要显式开启 `tcp_multi_path`，管理和调试入口使用普通 TCP。

### 协议修复

- Naive 服务端收到无效的 H2/H3 CONNECT 时返回 400。XHTTP stream-up 的上传被拒绝后立即报告失败，避免下载端一直等待。
- 修复 VLESS Vision 切换直写后的连接关闭问题。Mieru 写入不再附带意外的读取期限，改善写完较久才读响应的应用。

### Cronet 与解析

- Naive 的原生客户端将代理服务器地址解析交回内核，便于沿用已有 DNS 设置。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.37) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.37/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.37/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.37.md)

## [v0.1.36](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.36) — 2026-11-01

本次更新涉及 **1 个仓库，共 2 个新增提交**。

### Apple 打包

- 冻结版本后即可并行准备 Apple 归档，macOS 可跟随同一轮构建提前打包。此调整不改变内核或配置，也不代表测试组已经收到版本。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.36) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.36/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.36/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.36.md)

## [v0.1.35](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.35) — 2026-10-31

本次更新涉及 **4 个仓库，共 76 个新增提交**。

### 客户端源码入口

- Apple 客户端关于页与 Windows 安装器内嵌面板的「Source Code」均指向 JiejieBox 内核仓库，便于核对分支和反馈问题。Hako 保留原有副标题。内核 Go 代码保持不变。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.35) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.35/docs/configuration) · [扩展配置](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1.35/docs/FORK-CONFIGURATION.md) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.35.md)

## [v0.1.34](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.34) — 2026-10-29

本次更新涉及 **6 个仓库，共 97 个新增提交**。

### 构建与客户端配套

- 打标签前冻结 Go 依赖、客户端和桌面端内嵌的 Dashboard 版本。重新构建同一版本时可以从源码锁找到对应组合，避免客户端分支继续前移导致版本混用。

### 订阅、启动与配置切换

- 配套 Apple、Android 和桌面客户端统一使用 `sing-box/1.15.0` 请求订阅正文。按 User-Agent 区分订阅格式的服务端可以返回匹配的配置。
- Android 客户端启动时等待 libbox 就绪，切换配置时按服务模式选择重载或重启。Apple 客户端修复服务端点关闭与连接切换的交接问题。

### TLS 握手

- uTLS 只在内外层 ClientHello 的 ALPN 一致且符合要求时压缩该扩展，并将握手状态构建失败传回调用方。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.34) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.34/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.34.md)

## [v0.1.33](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.33) — 2026-10-28

本次更新涉及 **1 个仓库，共 1 个新增提交**。

### 版本标识

- 仅更新发布版本号。内核、依赖和客户端源码沿用 v0.1.32，无需调整配置。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.33) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.33/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.33.md)

## [v0.1.32](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.32) — 2026-10-28

本次更新涉及 **3 个仓库，共 99 个新增提交**。

### 隧道本机地址

- 发往 endpoint 自身隧道地址的流量改由本地 TUN 栈应答。例如访问 WireGuard 隧道内的本机 DNS 地址时，无需操作系统另行持有该地址。

### 适用端点与 Apple 热点

- 这次本地交付覆盖 MASQUE 客户端和服务端、WireGuard 及 Tailscale。使用系统网络栈时仍由宿主处理，OpenVPN 和 OpenConnect 在本版尚未切换。
- 配套 Apple 客户端在热点桥接转发时按桥接接口限制 utun 的 MTU，避免向较小的链路发送过大的包。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.32) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.32/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.32.md)

## [v0.1.31](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.31) — 2026-10-28

本次更新涉及 **5 个仓库，共 19 个新增提交**。

### TUN 与 kTLS

- TUN 启动后每次接口更新都触发复位，修复复位过程中错过唤醒、长时间没有流量的问题。
- kTLS 读取末尾同时遇到数据和错误时，先交付已读字节，再报告错误，避免文件尾部被截断。

### 代理链与传输

- 策略组把完整候选列表交给成员，并行拨号时同一条流只选择一次成员，避免 IPv4、IPv6 两路分别落到不同节点。
- TUIC 和 HTTP/3 使用已知的路径包长上限。Naive 原生引擎启动异常会作为错误返回，调用方可以报告失败原因。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.31) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.31/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.31.md)

## [v0.1.30](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.30) — 2026-10-27

本次更新涉及 **2 个仓库，共 28 个新增提交**。

### 双栈选择与 macOS

- 并行拨号依据配置偏好和实际可用地址排序，先将 IPv4 映射地址还原为 IPv4。UDP 与 TCP 使用一致的地址族偏好。
- macOS 从睡眠恢复后复位网络状态，重新确定可用接口。

### AnyTLS 与 FakeIP

- 本地解析 AnyTLS 代理服务器且未指定地址族偏好时优先尝试 IPv4。显式策略仍优先，这项偏好不改变代理最终目标的解析方式。
- 已从 FakeIP 恢复域名时，不再为取得同一个域名等待后续 QUIC 分片。

### 唤醒和服务停止

- macOS 按同一次休眠合并重复唤醒事件，清理失效路径。关闭 libbox 命令服务时一并关闭其管理的内核实例。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.30) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.30/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.30.md)

## [v0.1.28](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.28) — 2026-10-27

本次更新涉及 **2 个仓库，共 6 个新增提交**。

### Wi-Fi 与蜂窝网络交接

- 先发布新的默认接口，再通知各组件恢复。跨接口切换时立即关闭旧数据报流，避免继续向已经失效的路径发包。
- 只有下行响应才会续期这类流，应用反复重发也不会让失效映射一直存活。

### 网络恢复时机

- 内核在通知唤醒前先判断中断程度，避免设备尚未恢复联网就开始重置连接。只按下行数据判断存活的调整限于数据报流，TCP 仍保留原来的活动判断。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.28) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.28/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.28.md)

## [v0.1.27](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.27) — 2026-10-25

本次更新涉及 **1 个仓库，共 3 个新增提交**。

### 双栈探测

- 域名只有 A 或只有 AAAA 记录时，另一族的空答案按正常结果处理。有效地址仍参与拨号，日志不再反复报错。

### 日志范围

- 只有双栈地址族探测把某一族的空结果视为正常情况。其他查询遇到实际解析错误时仍会报告，原有 DNS 配置无需调整。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.27) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.27/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.27.md)

## [v0.1.26](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.26) — 2026-10-25

本次更新涉及 **4 个仓库，共 7 个新增提交**。

### 默认仪表板

- 恢复 JiejieBox 构建的 Dashboard 下载地址。沿用默认仪表板设置时会获取项目配套的前端。

### 自定义下载源

- 这一变化只影响未设置 `services[].dashboard.download_url` 的 API 服务。已有自定义地址继续生效。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.26) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.26/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.26.md)

## [v0.1.25](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.25) — 2026-10-25

本次更新涉及 **8 个仓库，共 594 个新增提交**。

### 旧配置迁移

- 规则动作不再接受 `action: "direct"`。请改用 `route` 动作并指定 direct 类型的出站标签。重复的出站标签也会被拒绝。
- TUN 的 `stack` 已弃用，旧值会触发提示，建议删除。默认数据面使用 sing-tun 自研 TCP/IP 栈，不能再靠该字段切回旧栈。
- `multi_queue` 仅支持 Linux 的 Go 栈。开启多队列时请移除旧的 `stack` 设置，保留非空值时仅接受 `go`。

### TUN 与协议

- Forward NAT 补齐 UDP 映射和 IP 分片处理，修复已接收 TCP 连接滞留在流表的问题。Windows 和 Linux 同步修正接口路由。
- MASQUE 以 endpoint 形式提供客户端和服务端配置。新增 tailcat 入站、出站和生成命令。

### 协议修复与直连策略

- AnyTLS 迁到项目维护的协议库，修复单个 UDP 数据报被拆成多帧的问题。VLESS Vision 修正直写后的关闭流程，QUIC 遇到报文过长错误时保留会话。
- 显式设置的 `fast_path: false` 优先于内建直连授权。iOS 构建关闭隐式直连快路。命令服务器监听失败时直接报告错误，便于定位启动问题。

### 策略组与连接复用

- 嵌套策略组在解析成员和中断旧连接时使用实际选中的出站。URLTest 可预热基于会话的出站，路由建连失败后也能按组策略切换。
- HTTP 出站重新处理请求构造、连接复用和错误分类。Apple 平台修复 TLS 引擎连接泄漏，HTTP/2 扩展 CONNECT 在 Go 1.27 下恢复可用。

### 规则与内存

- 路由和 DNS 规则可以按 `dns_server_address`、`dns_search_domain` 判断当前网络。命中缓存的答案也执行 DNS 地址过滤。
- 并行拨号按解析顺序错开尝试。关闭不再被引用的出站和 DNS 服务器的空闲连接。

### DNS 与嗅探

- DNS 响应启用报文压缩。TLS 嗅探遇到 IP 字面量时不再将它记为域名，避免后续域名规则误命中。

### 设备与进程规则

- Linux 可以报告共享同一个套接字的多个进程，redirect 入站也可查询进程信息。Windows 查询 TCP 连接所属进程时减少了全表扫描。
- 接入 systemd-resolved 时，配置未变就保留已下发的服务器，DNS 设置发生变化时再刷新缓存。

### 缓存与内存回收

- 配置重载后重新评估内存压力，旧实例的紧急状态不会直接传给新实例。多次空闲清理请求合并处理，关闭时等待回收任务退出。
- iOS 可通过内存映射加载规则集。WireGuard 在设备已经暂停时创建，也会遵守当前暂停状态，避免刚启动就重新占用网络资源。

### 配置工具

- 修正 `config format` 的列表输出，要求数组的选项会保留数组结构。配置校验也会检查 IP 地址和网络前缀的格式。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.25) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.25/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.25.md)

## [v0.1.24](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.24) — 2026-10-22

本次更新涉及 **1 个仓库，共 19 个新增提交**。

### TCP 半关闭

- 对端消失后回收残留的半关闭连接。无法直接观察底层状态时采用有上限的等待，直连路径也会检查连接是否仍然存活。

### 直连与响应尾部

- 已经交给直连路径的连接也会跟踪存活状态。一端停止写入时，另一端仍能继续交付响应，确认对端消失后才清理残留状态。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.24) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.24/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.24.md)

## [v0.1.23](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.23) — 2026-10-21

本次更新涉及 **1 个仓库，共 7 个新增提交**。

### ShadowTLS 入站

- 限制认证前可读取的数据量并清理超时的握手目标连接，避免慢连接或中途退出的请求长期占用服务端资源。

### 认证与握手超时

- TLS 握手后的认证前读取沿用 15 秒 TCP 超时，无需额外配置。连接握手目标超时时按实际连接故障报告，便于与普通探测流量区分。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.23) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.23/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.23.md)

## [v0.1.22](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.22) — 2026-10-20

本次更新涉及 **4 个仓库，共 96 个新增提交**。

### 启动检查与隧道

- 部分运行环境能力不足改为启动警告，配置结构错误仍会阻止启动。升级后请查看警告确认所选路径可用。
- Naive 出站可选择在 H3 建连失败时改用 H2，默认关闭。

### macOS 订阅

- 配套 macOS 客户端在当前选中的配置上显示订阅剩余额度。

### 建连、回退与关停

- Naive 要等 CONNECT 握手结束才向调用方交付连接。开启 `quic_fallback_to_h2` 还需启用 `quic`，首次 H3 尝试会给 H2 留出时间。
- HTTP 的 CONNECT-UDP 路径可以把已有数据报缓冲直接交给发送队列。服务关闭时释放隧道客户端，接口变化时同步退役旧 SSH 会话。

### 如何看待启动警告

- 如果 `detour` 引用的节点存在，但不能提供调用方所需的传输能力，本版允许带警告启动。受影响的连接仍可能失败，应根据警告检查该代理链。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.22) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.22/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.22.md)

## [v0.1.21](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.21) — 2026-10-19

本次更新涉及 **6 个仓库，共 127 个新增提交**。

### Mieru 与双栈

- 新增 Mieru 入站和出站，支持 TCP、UDP 底层传输。出站可配置主备传输及冷却时间，切换偏好只影响新会话。
- 应用可见的 IPv6 能力改由本机网络状态判断，Apple 客户端同步传递网络信息，避免在单栈环境继续返回不可达候选。

### 数据报

- Hysteria2 和 TUIC 发送数据报时可直接移交已有载荷缓冲，减少发送前复制。

### 规则集

- 远程规则集在读取过程中检查校验和，能识别末尾被截断的下载，避免启用不完整的规则。

### 节点健康与规则下载

- 用户主动取消连接或关闭服务时，不把中断算作节点故障。URLTest 会区分目标站点失败与代理节点不可用，避免因单个站点异常切走正常节点。
- 没有本地缓存时，二进制规则集可边下载边解析。解压工作量设有上限，完整性检查仍覆盖下载末尾。

### Mieru 故障切换

- 主备传输各自管理会话。拨号器保留套接字返回的错误类型，区分本地解析、底层传输和目标站点故障。调用方已取消时，SDK 迟到的返回值不能覆盖取消原因。

### MASQUE 与 TUN

- CONNECT-IP 为 H3 尝试单独分配等待时间，慢响应不会直接让该路径被记为不可用。TUN 与隧道端口间批量交接数据报时，明确区分已接收的包和仍需发送方处理的包。

### IPv6 呈现

- 只有本机网络信息能确认 IPv6 不可用时，才向应用呈现仅 IPv4 的环境。单个代理节点超时不会让整台设备被当作单栈网络。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.21) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.21/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.21.md)

## [v0.1.20](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.20) — 2026-10-17

本次更新涉及 **3 个仓库，共 43 个新增提交**。

### 逐流拨号与客户端

- 每条流在开始时固定候选筛选策略，未连接的 UDP 发送也应用地址族限制。取消建连后，迟到的结果不会再作为成功连接交付。
- macOS 应用和 Windows 客户端统一使用 JiejieBox 名称。

### 候选与取消

- 同一次串行拨号沿用首次取得的候选策略，避免中途重新取样造成前后两次判断不一致。建连准备阶段被取消后，不再启动后续任务。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.20) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.20/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.20.md)

## [v0.1.19](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.19) — 2026-10-17

本次更新涉及 **1 个仓库，共 12 个新增提交**。

### 设备休眠

- 暂停期间推迟 DNS 乐观刷新和 Dashboard 下载，减少后台任务唤醒设备。恢复后再处理待执行的工作。

### 恢复后的下载

- 休眠期间到期的仪表板下载会等待设备恢复，不必再等完整的下一轮下载周期。DNS 后台刷新也会在触发前检查设备状态。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.19) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.19/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.19.md)

## [v0.1.18](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.18) — 2026-10-17

本次更新涉及 **1 个仓库，共 54 个新增提交**。

### 双栈与路由报告

- 直连快路也遵守地址族限制，已经排除的候选不会在后续步骤被重新加入。拨号或探测失败时，路由报告标出实际失败目标。

### 代理链与故障切换

- 切换到备用成员时继续传递这条流的拨号选项。已连接的 UDP 套接字保留分配到的网络策略，串联代理也要遵守同一地址族限制。
- 严格地址族策略不会阻止本来用于恢复该地址族的探测。换网时，路径重置和连接回收使用同一时间基准。

### 诊断与统计

- 嗅探报告区分未检查、已检查但未识别、识别成功和检查失败。运行功耗报告期间，需纳入统计的流量走可观测的转发路径，避免遗漏快路流量。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.18) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.18/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.18.md)

## [v0.1.17](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.17) — 2026-10-17

本次更新涉及 **2 个仓库，共 39 个新增提交**。

### FakeIP 与桌面升级

- 把退役的 FakeIP 地址段记录到磁盘。更换地址池并重启服务后，客户端缓存中的旧地址仍能被识别，避免误当成普通目标直连。
- Windows 安装器沿用旧版数据目录，升级后继续读取已有配置。

### 旧地址如何处理

- 退役记录根据实际发放过的地址区间判断。应用直接传入 IP 时也会尝试恢复域名，能确认属于旧池却无法恢复目标的地址会被拒绝，避免拨向错误主机。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.17) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.17/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.17.md)

## [v0.1.16](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.16) — 2026-10-16

本次更新涉及 **4 个仓库，共 138 个新增提交**。

### 双栈与 DNS

- 当系统明确只有链路本地 IPv6 地址、没有可用公网路径时，跳过无效的公网 IPv6 尝试。DNS 新增 `adblock` 动作，可在解析阶段拦截匹配域名。

### XHTTP

- packet-up 合并连续的小块上传，减少频繁发出小请求的开销。

### TUN 与 Naive

- 修复 IPv6-only 环境下系统栈停止接受连接的问题。Windows 对可恢复的读取错误继续收包。
- Naive 结束发送后可以继续读取响应，避免半关闭意外中断整条连接。

### 升级与缓存

- `adblock` 仅用于 DNS 规则。动作本身不接受 `ttl`、`method` 等附加选项，写入路由规则或附加不支持的参数都会导致配置加载失败。
- 读取损坏的 FakeIP 元数据时返回错误，避免单条坏记录导致整个缓存文件被删除。嗅探得到的 SNI 会先规范化，再参与域名匹配。

### 监听地址升级提示

- 在 Linux 上，`"listen": "::"` 只监听 IPv6。此前依靠同一个 IPv6 通配监听同时接收 IPv4 的部署，需要另行配置 IPv4 入口。两种地址族可分别绑定同一端口。

### 路由、隧道与设备恢复

- 地址族限制在读取 DNS 结果时应用，避免一次请求的偏好改变其他请求能看到的缓存内容。策略组也能正确识别 Windows 返回的底层拨号错误。
- 恢复 WireGuard 的暂停通知并调整设备锁的顺序。电源状态变更避免重复通知，网络管理器关闭后也不会继续写入共享状态。
- Windows 后台服务使用独立的 `jiejiebox-daemon` 名称，可以与上游服务并存。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.16) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.16/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.16.md)

## [v0.1.10](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.10) — 2026-10-14

本次更新涉及 **1 个仓库，共 17 个新增提交**。

### 直连与 Windows

- 修复 direct 藏在未配置 `fast_path` 的透明选择组后就失去快路的问题。
- Windows 后台服务补充处理 WinTrust 返回的时间错误码，避免同类证书时间问题在不同系统上产生不同结果。

### 直连策略的例外

- 只包含 direct 的透明选择组会先取得快路资格，即使组上写了 `fast_path: false` 也可能如此。仍需通过实际拨号选项检查。混有代理节点的组不适用这条例外。

### Windows 签名检查

- 仅对明确列出的证书时间错误继续检查。未签名、签名损坏、用途不符或证书已吊销的程序仍会被拒绝。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.10) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.10/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.10.md)

## [v0.1.9](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.9) — 2026-10-14

本次更新涉及 **1 个仓库，共 4 个新增提交**。

### 发布与下载

- 打包和发布共用一份附件清单，先在草稿中检查产物再公开，减少缺包或混入旧包的情况。运行时行为沿用上一版。

### 附件完整性

- 发布前逐个核对各平台产物名称，即使文件总数正确，也能发现某个平台缺包而另一个平台多传了文件的情况。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.9) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.9/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.9.md)

## [v0.1.8](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.8) — 2026-10-14

本次更新涉及 **5 个仓库，共 224 个新增提交**。

### 直连与桌面服务

- `selector` 和 `urltest` 可用 `fast_path` 控制直连快路。同一个 direct 出站通过不同组时，可以分别允许或禁止绕过常规转发。
- Windows 后台服务调整证书有效期错误处理，减少因时间校验导致的启动失败。

### 嵌套策略组

- 多层组从外向内查找，第一处显式设置生效。例如外层设为 `false`，内层即使允许快路也不会启用。
- 本版只允许在 `selector` 和 `urltest` 上设置 `fast_path`，写到普通出站会导致加载失败。即使组允许快路，指定了绑定地址、路由标记等约束的直连仍需走常规路径。

### TUN 回环与配置边界

- Go TUN 栈可以批量写回需要反射到本机的数据包。未配置 `fast_path` 的纯直连选择组在本版仍可能走常规转发，这一情况在 v0.1.10 调整。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.8) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.8/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.8.md)

## [v0.1.6](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.6) — 2026-10-12

本次更新涉及 **8 个仓库，共 850 个新增提交**。

### XHTTP、REALITY 与 VLESS

- 加入 XHTTP 客户端传输，可选 `packet-up`、`stream-up`、`stream-one` 或 `auto`，覆盖 HTTP/1.1、H2 和 H3。本版不提供 XHTTP 入站。
- REALITY 支持 X25519MLKEM768 混合密钥份额，首包分片设置也能作用于握手。VLESS 增加应用层加密与 Vision 适配，启用前需核对对端参数。

### 传输与构建范围

- XHTTP 支持 xmux 复用并保留路径里的查询参数。VLESS 的应用层后量子加密仅提供客户端能力，握手会随拨号取消，本版不提供服务端解密。
- TUN 转向 sing-tun 的 Go 协议栈，构建配置同步移除旧的 gVisor 选项。

### 链式代理与 DNS

- 启动时可沿代理链检查最终拨号出口，按嵌套封装开销计算可用 MTU。
- DNS 新增 `group`，可优先沿用可用成员、选择最快响应或并行查询。负载均衡可显式启用故障切换，每条流最多更换一次成员。

### 代理链与包长

- 启动检查沿 `detour` 和嵌套组查找实际拨号出口，提前发现循环引用和传输能力不匹配。预检不需要真的连到目标服务器。
- 启用 `destination_dns_ownership` 后，代理出站在本地解析目标。SOCKS5 向对端发送 IP 地址，HTTP CONNECT 发送 IP 和端口，原域名仍保留在连接信息中。
- WireGuard 向上层报告封装开销。Hysteria2、TUIC 和 MASQUE 在下层容量已知时据此限制包长，无法满足 IPv6 最小 MTU 要求的组合会被拒绝。

### 协议识别与 HTTP 连接

- TLS 嗅探直接检查握手数据。分片 QUIC 的补读次数和复制范围受限，WireGuard 握手也不再误判成 BitTorrent 流量。
- 同一次 H3 失败只记录一次降级，用户取消的尝试不会让后续请求绕开 H3。关闭 H2 连接时不再被阻塞中的写操作一直拖住。

### 换网与资源回收

- 网络变化后，各协议共用同一份网络状态来安排重建和后台探测，避免多个组件同时恢复同一条路径。内存压力升高时可提前回收空闲资源。
- WireGuard 重绑定被取消后，迟到的结果不能覆盖新接口。失效握手按需恢复，空闲 peer 无需跟着唤醒。

### 升级与下载

- 启动前请检查负载均衡标签是否重复、传输依赖是否齐全。WireGuard 指定监听端口却无法绑定时会报告错误。
- 新增 Android arm64 内核包。Windows 安装器沿用 v0.1.5 内核，需要本版传输功能时请选 v0.1.6 的 Windows 命令行包。

### 移动端集成

- libbox 的 `StringBox` 返回接口已变化，部分旧入口移除。自行构建 Android 和 Apple 客户端时需要同步更新调用端，旧绑定不能直接替换为本版内核。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.6) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.6/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.6.md)

## [v0.1.5](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.5) — 2026-10-07

本次更新涉及 **2 个仓库，共 25 个新增提交**。

### 移动端耗电

- 区分活跃、静默、深度空闲与唤醒阶段。熄屏时保留仍可复用的连接池，恢复时分批启动后台工作，减少集中重连。

### Windows 下载

- 新增 Windows amd64 命令行压缩包，解压后可直接使用内核。

### 业务流量与后台任务

- 设备发起的真实流量会推迟进入深度空闲，但一条推送不会把所有后台探测都唤醒。URLTest 和 DNS 维护请求也不会反过来把设备标为活跃。
- 休眠期间延后远程规则集刷新和流量统计写盘。唤醒后先放行业务流量，有可用路径后再依次恢复健康检查、统计和订阅刷新。
- 过期的空闲计时器不再对新的设备状态执行操作。本次调整不改变协议本身的保活间隔。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.5) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.5/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.5.md)

## [v0.1.4](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.4) — 2026-10-07

本次更新涉及 **3 个仓库，共 41 个新增提交**。

### 网络切换

- 默认路径变化时让旧连接逐步排空，网络中断时加快回收。设备暂停期间推迟通知，恢复后分批处理，减少同时重连。
- 同步 Forward NAT 的转发调整，使地址转换与接口变化按同一生命周期处理。

### 换网后的重连与清理

- 短暂失联只触发必要的路径切换，持续中断才进入更强的回收阶段。暂停期间先保留会话，待设备恢复后再处理积压的网络通知。
- 旧连接排空后停止周期性扫描。等待重连的请求由可用名额唤醒，同一条串行 DNS 传输只发起一次拨号。

### 转发与地址转换

- Forward NAT 更新 UDP 映射、IP 分片和端口处理，配套的 sing-tun 同步识别新选项。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.4) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.4/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.4.md)

## [v0.1.3](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.3) — 2026-10-06

本次更新涉及 **5 个仓库，共 494 个新增提交**。

### 上传与负载均衡

- 在 `route.traffic_scheduler.upload_rate` 设置总上传速率，让多条连接共享出口带宽。`loadbalance` 出站按流选成员，已建立的流继续使用原节点。

### 流量调度与选路

- 未配置上传速率时不创建整形队列。切换网络、修改速率或关闭调度器时会释放等待中的流，避免新连接继续沿用旧的排队状态。
- 负载均衡支持轮询、一致性哈希和粘性会话。每条 TCP 连接或 UDP 会话独立选路，管理接口不会再给整个组显示一个虚构的当前节点。

### DNS 与设备网络

- 解析和双栈拨号按网络代次记录结果，换网前返回的旧答案不会继续主导新连接。默认构建移除 `with_gvisor`，模块图仍保留间接依赖。
- 出站可用 `traffic_class` 区分交互与批量流量。URLTest 将历史显示与当前健康状态分开，避免把旧延迟当成本次可用的依据。
- DNS 可以先交付较快返回的地址族，另一族随后加入竞争。确认域名不存在时，不同查询类型可以共用这条否定答案。

### TUN 分流与缓存保护

- TUN 先处理 DNS 劫持，再检查路由地址集。IPv4 映射地址先还原再匹配，FakeIP 占位地址也不会被当成真实目的地址送去分流。
- 同一台 DNS 服务器的 TCP 连接可连续处理多次查询，减少重复握手。读取用量或缓存文件失败时保留原文件，避免用空数据覆盖已有记录。

### 逐流直连与网络切换

- 直连快路按每条流的实际拨号选项检查。需要进程信息却无法取得，或全局网络策略无法在快路上保留时，继续走常规转发。
- 网络环境变化时同步重置解析与候选状态，旧查询即使晚到也不能把原网络的判断写回新环境。

### 配置检查

- 上传限速只作用于经过调度器的流量。`upload_rate` 为负、单位无法识别或 `traffic_class` 未知时，内核会拒绝启动。

### 内存压力与兼容性

- 内存监测启动后逐步调整轮询间隔。关闭时等待正在处理的压力回调结束，避免旧实例干扰下一次启动。
- `traffic_scheduler`、`traffic_class` 和 `loadbalance` 是本项目扩展。需要在同期上游客户端复用配置时，请先移除或替换这些选项。

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.3) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1.3/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.3.md)

## [v0.1](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1) — 2026-09-30

> 首次发布 · 发布页显示为 v0.1.0，下载和查阅源码请使用标签 `v0.1`。

首版同时交付 **Linux amd64 服务端**和 **macOS arm64 命令行客户端**。两端共用一套内核。服务端可以让多种代理共用 443 端口，客户端可以用 TUN 接管系统流量，也可以只让指定应用通过 Mixed 端口接入。

### 平台与部署

- Linux 包关闭 CGO，内置 Native Naive 入站。macOS 包面向 Apple 芯片，启用 CGO 和 Cronet Naive 出站，可由 launchd 托管，通过浏览器访问 Native API 提供的控制面板。首版没有捆绑桌面 GUI。
- 两个构建保留上游协议注册表和命令行工具。除下文的定制协议外，也可使用 Hysteria2、TUIC、VMess、VLESS、Trojan、WireGuard 和 Tailscale 等能力。
- [服务端部署示例](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1/docs/JIEJIE-SERVER.md)中，Nginx 在 TCP 443 上按 SNI 和 ALPN 把连接分给本机不同监听端口。UDP 443 由内核直接接收 MASQUE H3 流量，无需经过 Nginx。

### MASQUE 与 CONNECT-IP

- HTTP 入站在 H2 和 H3 上都能处理经过认证的 CONNECT 和 CONNECT-UDP，分别转发 TCP 和 UDP。普通网站请求可交给配置的伪装站点。各入口可以独立限制请求头大小、接收窗口及认证前的资源占用。
- HTTP/3 隧道与 DoH 可以复用同一条底层连接。CONNECT 成功后仍保留双向数据流，后续 DNS 请求可在同一连接上单独完成。
- 需要承载完整 IP 包时，客户端使用 `masque-client` 端点建立 CONNECT-IP 会话，接收地址分配和路由通告。服务端通过 DNS_ASSIGN 下发的解析器接入已有 DNS 系统。PREF64 只记录前缀，首版不会据此自动合成 DNS64 答案。
- H3 可通过 DATAGRAM 传送数据包，另有 Capsule 回退路径。发送队列能批量接收数据报，减少逐包复制、加锁和唤醒。遇到超过路径容量的报文时，隧道可向发送端反馈 Packet Too Big。
- CONNECT-UDP 和 CONNECT-IP 遇到不支持的上下文编号时，只丢弃相关数据报，同一隧道中的正常流量仍可继续收发。

### Native Naive 与 Cronet

- 服务端支持 CONNECT 认证、可选填充、UDP over TCP、目标访问控制和网页伪装。可限制认证前的连接占用，并为 HTTP/2 设置流和连接接收窗口。
- 分别处理 HTTP/1 与 H2、H3 的分帧差异。底层一次只写出部分数据时，按实际写入长度继续发送，避免填充边界错位。
- macOS 客户端可将已缓存的首包直接交给 Cronet。异步读写完成前，内核会保留对应缓冲区，遇到取消、超时或关闭也会协调回收，避免回调仍在使用的数据被提前复用。

### AnyTLS、ShadowTLS 与 Shadowsocks 2022

- AnyTLS 入站在 TLS 握手完成后识别代理会话。未通过协议认证的连接可交给默认后端，也可按协商出的 ALPN 分发给不同站点。后端接收的是已经解密的数据。
- 在首版的组合部署中，ShadowTLS v3 负责外层握手，再把通过验证的连接转交 Shadowsocks 2022 入站。两个协议可分别管理外层连接和代理认证。
- Shadowsocks 按写入端可接收的包长和加密所需的额外空间安排缓冲。空间足够时直接在原缓冲区内完成加密封装，首包或预留空间不足时使用兼容路径。

### SOCKS5 链式出口与 DNS

- SOCKS5 出站提供默认关闭的 TCP 预连接池。空闲时可以提前完成 TCP 建连、SOCKS5 协商和认证，有请求时只需发送目标 CONNECT。池内没有可用连接时，直接按常规流程拨号。
- 多级转发可分别判断上传和下载方向是否需要扩大复制缓冲。一个方向持续传输大块数据时，另一方向可以继续使用小缓冲。
- 代理服务器地址和最终访问目标分别解析。例如首版的住宅出口配置由 Linux 服务端先解析目标 IPv4，再把地址交给下游 SOCKS5。SOCKS4 的目标解析也遵循出站自己的解析策略。
- 同一查询可以共享解析任务。共享任务失败后，等待者重新协调下一次尝试。缓存文件采用缓冲写入，FakeIP 映射与缓存文件协调保存。

### 网络规则与策略组

- 路由与 DNS 规则可通过 `dns_server_address` 和 `dns_search_domain` 匹配网络接口的 DNS 服务器与搜索域。例如接入办公网络后，可把内部域名交给办公网的解析器。
- 策略组嵌套时，内核沿选择链找到实际负责拨号的节点。切换成员需要中断旧连接时，操作也能传递到内层节点。
- Linux 支持识别共享同一套接字的多个进程，便于排查按进程分流时流量归属不明确的问题。

### TUN、连接回收与故障诊断

- TUN 默认使用 sing-tun 的 Go 协议栈。macOS 构建仍包含 `with_gvisor`，Linux 服务端构建未包含该标签。
- 不同目标分别限制待发送的数据，慢目标不会占满其他目标的发送额度。出站或 DNS 服务器不再被引用时，内核可关闭其空闲连接。
- HTTP/3 区分无状态重置、版本协商失败和正常关闭。排查连接中断时，可以从日志判断故障发生在 QUIC 建连阶段还是已建立的连接上。
- TLS 可按整张证书的 SHA-256 摘要校验对端。使用该方式的部署在更换证书时需要同步更新摘要。

### 管理接口与下载校验

- 两个平台均可同时开启 Clash API 和 Native API。通过其中一个接口切换路由模式，另一个接口也能读到新状态。两者共享连接、流量和日志信息。
- 发布页提供两个命令行归档和 `SHA256SUMS`。归档内的 `BUILD-INFO` 记录源码提交、构建标签和依赖版本，便于核对实际安装的二进制文件。

[macOS 使用指南](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1/docs/JIEJIE-MACOS-CLIENT.md) · [首版构建档位](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1/docs/BUILD-PROFILES.md) · [协议专题记录](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1/docs/commits) · [当版工程笔记](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/v0.1/docs/ENGINEERING-NOTES.md)

[本版下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1) · [配置参考](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/tree/v0.1/docs/configuration) · [版本知识页](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/blob/testing/KNOWLEDGE/releases/v0.1.md)
