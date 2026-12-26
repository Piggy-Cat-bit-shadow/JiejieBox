# JiejieBox LX 1.15 全量修复与架构演进三方对照调查台账

JJB-POST-0.1.71-LX-1.15-ARCH · R2 · 2026-12-27 · 源码调查与迁移设计

## 阅读顺序与修订

**施工排期以 [上游架构升级施工台账](evidence/upgrade-ledger.md) 和 §12 为准。** 主账是 [全仓库债务清理与选择性上游融合审计报告](../JiejieBox-全仓库债务清理与选择性上游融合审计报告.md)，Git 固定点 1e91214a8190，报告 blob c3321bd9db8ace2de27ba94a1f1b12c830d12d9f。第 4.X 节 100 行全量重审，另补 23 个关联事件及复验入口。[第 4 节的 509 个当前事件](evidence/audit-index.md)、历史处置、253 项债务和补丁退休清单沿用原编号。本文以架构升级为主线，复用已有缺陷证据。§1–11 保留前轮快照与实验，当前施工判断以 §12 修订为准。

## 1. 决策摘要

**前轮确认三个独立修复候选，两个 XHTTP 和一个状态订阅。** 在开工主线、R5 与复核 R6 各执行三轮，三种模式均能在普通关闭后接收一个无人关闭的响应体。另一条独立反例把同一 XMUX 客户端的使用数从 0 加到 2，配置上限为 1。两处都在根仓内部，现有测试可以提供对照。先修迟到响应体，再把选中与预占放在同一个临界区。另在固定 R6 证实状态订阅跨实例重启出现负流量，见 §8。详见 §5 和 [复跑证据](evidence/probes.md)。

**启动架构优先做可观测的分段验收。** LX 首次引用扫描转入后台的原始动机是共享连接锁等待。JJB 已分离资源执行，保留同步生成首轮判断。先测扫描与执行各自的墙钟时间，以及首笔请求能否看见正确的网络代次。保留配置校验、实例发布和首个环境观测三个同步边界。

**其余高价值问题先做定向负控。** TUN 零窗口持续探测、MASQUE 重启期间旧 HTTP 判断、HTTP 转发等待和 QUIC 拒绝后状态寿命具备明确验证入口。M-01 的 FIN 尾部与零窗口有共享终态，M-03 已推进到主线。WG 后端和 MASQUE 整体替换涉及设备、共享传输和客户端能力，暂按行为提取。

### 快照与范围

|对象|冻结身份|消费与状态|
|---|---|---|
|LX|Leadaxe/sing-box-lx · lx-1.15 · 8a65ac003d66a9ebc3ec95638e01e47fc3b20a63|上游版本 1.15.0，go.version 为 go1.27.5。默认分支 lx，调查分支独立。任务书初查点 1970250ad 后另有 CI 基线定位修正。|
|上游|SagerNet/sing-box · testing · 744473e946427f6558e5c8a8422d51bc171f06a8|与 LX 当前共同基线。SPEC 155 第十次同步，合入 b7cc4b827。|
|公开版本|v0.1.70 · 0c4deb5a138c780146108c062b4039da3b068372|发布锁 blob f37e00c722cdb367463534ee914c31af09081a7a。开工时与 testing 的 Go 源码、根模块和发布锁一致。|
|开工主线|Piggy-Cat-bit-shadow/JiejieBox · testing · cf47e89a87811558fdea73046019a5e147cf12c6|远端 HEAD 指向 testing。主克隆本地 testing 落后且工作树路径解析异常，采用集成仓共享 Git 对象按 SHA 读取。|
|开工候选|v171/integration · fdc51312420dd58cd4ea9832b62213f777d4f125|本地状态干净，较开工主线多 24 提交。R5 代码 83ba4b53f1，0d4adce1af 已是祖先。|
|复核主线|testing · 4d1fa5123c9475f5795e4e88970f70eef12dd98f|R6 已推，包含 M-03、M-04 消费和 M-07。根仓两处 XHTTP 反例对应目录树均为 50d42cca7f65。|
|M-01 复核|v171/integration 与远端 v171/m07 · e060565b3ccc1169d282fb28e7f3b0d9f164ca38|03c4d08 → 4de6284 → 026a7fec929e，根仓依次消费 R7、R8。本报告到此冻结。后续 DSH 状态不作为调查继续条件。|

采集窗口为 2026-12-27 00:41 起（UTC+8）。正式、集成及子仓均以读回的 Git 对象为准。M-04 的 sing 为 05b87adf9973，M-07 的 sing-vmess 为 1cd23119eab9，主线 sing-tun 仍为 9b2d94171635。子仓主克隆 sing-tun 有未跟踪的 reassembly 测试，候选由独立工作树读取。历史锁、模块替换、客户端指针和依赖演进见 [依赖表](evidence/pins.md)。

**覆盖口径**。Git 全量目录覆盖 2,833 个提交、27,926 次文件差异、78,520 个补丁块。另按代码、测试、依赖和任务拆分。全量索引为机器提取，关键行为逐项人工复核。尚未完成对所有代码事件的人工语义裁决、所有平台复验和所有历史第三方 pin 的源级核验。历史范围以找回的原账为准，敏感文本略去。

## 2. LX 版本线与变更总账

[提交及归并表](evidence/commits.md) · [代码 1](evidence/code-1.md) · [代码 2](evidence/code-2.md) · [代码 3](evidence/code-3.md) · [代码 4](evidence/code-4.md) · [测试](evidence/test-1.md) · [依赖](evidence/dep-1.md) · [构建](evidence/build-1.md) · [任务 1](evidence/spec-1.md) · [任务 2](evidence/spec-2.md) · [辅助](evidence/other-1.md) · [Beta 5/6 差额](evidence/beta.md) · [文档和配置](evidence/doc-files.md) · [后像对照](evidence/blob-coverage.md) · [SPEC 路由](evidence/spec-register.md)

SPEC 155 给出 ec4b85566（v1.14.4-lx.31）为分叉点。首父 aee8dd866 先调整子仓，d83f565da 合入 9f1cd1ef7（alpha.13+2）。当时共同祖先为 8eb4395a39。分叉至终点 641 个首父提交，116 个多父提交。448 个提交可从上游同步点追溯。其余包含稳定线、旁支和上游改写史。提交日期早于开分支时间的条目由合入历史带来。

|阶段|证据|架构与修复含义|
|---|---|---|
|初迁移至 rc.1|d83f565da、2a32ab3db、accd36a10、b91e86dd2|Go TUN 接管设备，MASQUE 改用上游 endpoint，补 WARP profile 与 capsule。旧 outbound 入口保留迁移提示。|
|alpha 后续|9f10c8c6f、c161d4e9f、dcb897b1e、e58fda600、c2b9ebd5d、9a65820a1|上游反复改写。SPEC 020 以 ReferenceManager 的可达性代替独立遍历。SPEC 064 先纠正删除描述，ba66efcc8 再删无调用的包装。|
|Beta 1–4|a14fccf20、a9ed5b201、3c376d02f、e8de54f0a|连接闲置、DNS 并发、Tailscale UDP 生命周期和 QUIC 拒绝记忆。SPEC 179 上游已承担超时，清掉旧补丁。|
|Beta 5/6 与第十次同步|ec013e24c、ad93cbc1c、744473e94、916921c7f、2c6e1de24|Beta 5、6 标签在另一条重写历史上。以 Beta 6 为参照，双方各有 170、168 个独有提交（同步点在前），Go 差异涉及 95 个文件。实际后端迁移按同步点和 LX gitlink 裁定。|
|rc.10–13 及尾项|SPEC 204、b6798473a、3adc95969、1eedf331d、b6297c69c|跳板路径验证、WG 恢复与发送并发、AWG 计数扩展。rc.13 后继续修 rp_filter 现场日志、诊断归因和测试时序。|

**合并口径**。用父链追踪侧线，补丁后像和同路径后继用于排查撤销。SPEC 157 的写串行补丁由上游接替，SPEC 161 的等待约束则经历移除、恢复和重新定界。单看合入时间会漏掉这类相反处置。提交目录中的标签是筛查信号，语义判断以本报告为准。

## 3. 启动架构 P0 · JJB-ARCH-00

原始目标由 [启动兼容施工记录](../core/STARTUP_VALIDATION_COMPAT_CONSTRUCTION.md)、[阶段二验收](../../../docs/fork/phase2-acceptance-reconciliation-20261220.md) 与 [历史原账](evidence/history.md) 恢复。未找到一份标题和编号都能唯一对应“上一轮启动架构调整”的独立总任务书。JJB-ARCH-00 为本轮调查号。原始目标至少包含启动失败逆序释放、可取消构造、首笔业务、重载恢复和配置可用性。

**历史反例**。cd2316a704 将“某条可达路径只支持 TCP”从全局启动失败降为聚合告警。静态判定仍要报告具体路径，真实 UDP 请求仍应拒绝。缺失 detour、循环等结构错误保留硬失败。现入口 adapter/outbound/manager.go:298、371，验证用 box_startup_warning_capture_test.go 和 box_static_validation_false_deny_test.go。并行启动若提前发布部分图，会使结构错误与能力告警同时失真。

~~~mermaid
flowchart TD
  A[CLI run 或 libbox CommandServer] --> B[解析与构造 Box]
  B --> C[Initialize 注册 owner]
  C --> D[Start 依赖与路径校验]
  D --> E[PostStart 网络监听与探测]
  E --> F[Started 引用判断]
  F --> G[首次环境观测]
  G --> H[发布实例和变更回执]
  F --> I[异步执行各 owner 的闲置操作]
  C --> J[错误或取消]
  D --> J
  E --> J
  J --> K[Scope 逆序释放]
~~~

CLI 见 cmd/sing-box/cmd_run.go:166。libbox 由 experimental/libbox/command_server.go:498 进入 daemon/started_service.go:655、700、1083，daemon/instance.go:340、412 连接 Box。配置变更先打断旧启动，再取生命周期锁。结果在锁内写入本次 requestID 与实际在服 instanceID，失败恢复和无变化也有回执。WaitStartedInstance 在 577 处等待状态转换。不能把请求 ID、配置版本和实例身份合并成单一代数。

Box.New 在 box.go:356 起组装服务，746 建引用管理器，1139 创建 Scope。PreStart 先完成 Initialize 与部分 Start，完整 Start 再启动入站、证书和服务，执行 PostStart、Started。box.go:1380 和 route/network_environment.go:163 同步建立首个环境。后台监听可能稍后才返回，首笔业务若先进入，会被本次初始观察误判为网络切换。末尾才启动 idle maintenance，避免构造流量污染业务活动计数。

**首次扫描与资源执行的边界。** LX SPEC 136 的旧路径由 URLTest 的建连占用 sing-mux 锁，首轮 SetKeepIdleConnections 等待这把锁。LX route/reference.go:96–139 将 update 和 loop 放到同一后台任务，首轮扫描之前读取暂停状态，之后注册回调。需复核读取与注册之间的事件窗口。JJB 40a54cdb74 后的 route/reference.go:250–335 先订阅，按 pauseEpoch 校准初值，监听对象图变更，再启动 applyLoop、同步 update、启动 loop。enqueueApply 在 629，执行在 681，关闭在 800。R6 通过 TestPauseDuringInitialPassIsNotLost。

当前实际风险是 **同步扫描包含哪些外部操作**。单纯把 update 移到后台会把首轮可达性、图变更和暂停状态的顺序一起改变。再查 sing-mux 29cb936 的 offer 已先登记等待者并解锁，远端握手条件也发生变化。应先用真实 JJB 消费版本 9cdc0254e52b 复验锁等待，不能由 LX 新 pin 推断旧版本已经解决。

~~~mermaid
stateDiagram-v2
  [*] --> Constructing
  Constructing --> Starting
  Starting --> Ready: 首轮判断和环境提交
  Starting --> Closing: 取消或失败
  Ready --> Closing: 停止或替换
  Closing --> Closed: 已登记清理完成
  Closed --> Closed: 晚登记立即释放
~~~

adapter/lifecycle.go:197、240、278、367 显示 Scope 的边界。组件拥有子 Scope，Start 在锁外运行，Close 取消并摘取清理队列，其他 Close 等待同一 drain。未登记的在途 Start 可以迟到，后续 Add 立即清理。TestScopeCloseDoesNotWaitForAnInFlightStart 证实这个契约。下一步应关注 **applyLoop 启动到注册 stopApply 之间** 的取消，以及首轮 update 期间 graph 发布是否会被合并丢失。当前只列为待验证窗口。

**实施顺序与回滚**。先记录构造、校验、首次扫描、各 owner 执行、初始网络观察、首个可用流六段的 p50/p95/p99 和最高驻留。使用同一配置 1、100、1000 节点，对照冷启动、热重载、设备暂停、首笔 DNS 和 TCP。随后只把已证实阻塞的 owner 操作移出临界路径，保持同一代次栅栏。若实际瓶颈在大图遍历，按图快照版本缓存纯计算，变更时整批失效。按入口比对启动失败、晚回调、关停后重启，每阶段可单独回滚。禁止并发启动有依赖的组件，直到能给出依赖图和错误收敛顺序。S 级调查，FIT-LATER，收益高、成本中、风险高、信心中。

## 4. 三方架构对照

JJB 历史证据以 [原账](evidence/history.md)、[工程评估](../core/JiejieBox_工程架构与改造最终评估报告_2026-11-01.md)、[架构收敛](../convergence/ARCHITECTURE_CONVERGENCE_2026-10-17.md) 和 [生命周期模块](../../modules/core-lifecycle-runtime.md) 为入口。编号与主账分开。表中代码默认取复核主线，LX 取冻结终点。

|调查项|LX 的取舍|历史目标与 JJB 实际入口|建议与验收|
|---|---|---|---|
|JJB-ARCH-01 配置|38cab3be5 扩展参数化引用，Box 构造解析依赖|C01–06，common/configtx/commit.go、daemon/started_service.go、experimental/libbox/analysis.go|保留解析、预检和提交三层。以同名资源换内容、半途失败、外部文件变化验旧图可用。|
|JJB-ARCH-02 代际|SPEC 184、199 分别处理进程残留与会话重置|LIFE-01/R3，common/runtimecoord/coordinator.go、generation_gate.go:113–207|配置代次、真实网络切换、暂停复用边界独立验证。旧回调不得发布新状态。|
|JJB-ARCH-03 路由|6231b40d7、1a55e9ed2 将嵌套组展开及连接附着推到路由侧|PATH-01/02，box.go:1516–1618、common/physicalpath/physicalpath.go|沿物理跳数核实际承载，保留控制节点选择。用双菱形、同 tag 换代与中断测试。|
|JJB-ARCH-04 双栈|SPEC 155 的 endpoint、dns_server_address 与网络更新|D1–D6、D9，route/network_environment.go、common/dialer/admission.go|保持同次拨号事实一致，A/AAAA 增量抵达与网络切换分别验。|
|JJB-ARCH-05 DNS|SPEC 157、1208f08ec 并发写与单查询超时|D01/D02，dns/transport/multiplexer.go、dns/cache_budget.go|区分查询完成、共享连接退役和缓存提交。M-03 见 §6。|
|JJB-ARCH-06 复用|SPEC 020、097 可达性与构建预算|R01–06，route/reference.go:1228、adapter/outbound/reclaim.go|保留实际 holder 与资源枚举，首次构建限额按 owner 单独核。|
|JJB-ARCH-07 资源|SPEC 158、186、205 缩短驻留|G01–06，service/oomkiller/memory_director.go、common/resourceguard/growth.go:550|创建许可、增长许可、普通回收与危机处置分权。验证拒绝、撤权和迟到回执。|
|JJB-ARCH-08 Buffer|Go TUN、WG 包长与 splice 分支|B01–06，route/conn_growth_buffers.go、adapter/tun_memory_owner.go|串行追踪入队、借用、转移和末次释放。M-04、M-12 分平台。|
|JJB-ARCH-09 HTTP|共享 transport/http、MASQUE 版本选择与 H3 回退|R05/06，common/httpclient/managed_transport.go:58–160、transport/http/client.go:915|响应体持 epoch 至 Close，旧代应停止新借用并排空。|
|JJB-ARCH-10 失败|SPEC 195、199 把网络变化与真实拒绝拆开|D6、P03，adapter/failure.go、transport/trusttunnel/failure_facts.go|本地限额和取消保持中性，按具体尝试和代次更新健康。|
|JJB-ARCH-11 低功耗|SPEC 020、106 休眠和恢复|P01–04、M01，box_idle_maintenance.go、route/traffic_activity.go|业务流、后台探测和必要恢复分别计时。复验无流时唤醒频次与首包。|
|JJB-ARCH-12 构建|SPEC 155、049，子模块替换和 LX tags|M02/03，release/source-lock.json、cmd/internal/build_libbox/tag_golden_test.go|按构建入口复核 ABI、平台标签与实际子仓。|

**架构总图**

~~~mermaid
flowchart LR
  A[上游 1.15 Go TUN 与共享 HTTP] --> B[LX 按需设备与可达性]
  A --> C[LX sing-wireguard 和 sing-tailscale]
  A --> D[LX MASQUE 适配与回退]
  E[JJB 配置事务] --> F[Box 与 Scope]
  F --> G[RuntimeCoordinator 和网络代次]
  G --> H[ReferenceManager 判断]
  H --> I[Owner 创建与排空]
  J[ResourceGuard 许可] --> I
  K[MemoryDirector 决策] --> I
  I --> L[Lease 与 Buffer 归还]
  L --> K
~~~

共享组件保留一个执行者。创建时先按预算批准，发布前复核代次，旧实例只能完成既有业务；进入 draining 后拒绝新借用，末次 holder 归还才释放。只有实际 owner 确认执行后，回收策略才可依据结果调整。该模型能容纳 LX 的惰性构建和有界退出，无须引入第二套统一回收机制。


## 5. 移植与行为级复核

### LXPORT-01 / FIX-02 · XHTTP

JJB 2772f99de5（10 月 8 日）引入客户端，ba6e3daa16 加固拨号归属，083edc9768 补半关闭，16a306d7dd 加固期限与上传确认，3135ef377b 合入第 26 轮。with_xhttp 注册入口为 transport/v2rayxhttp/register.go，H3 另需 with_quic。LX 与 JJB 的现有实现已分化。

**普通关闭后迟到响应体。** 生产路径 Client.DialContext → dialPacketUp → GET 异步 RoundTrip → conn.setupReader。conn.go:354–417 先交还连接，后绑定下载体。网络代次变化时会主动关闭迟到的响应体，但普通 Close 可以在同代先结束。三个 setupReader 在 669、850、1063，仅对过期读期限做补偿。closeBoundReader 在未绑定时直接返回，finishClose 在 2099 处取消请求并归还槽位。后续绑定不会重新走已完成的 Close。

LX ca6c6e3b7 将模式合并到 late_reader.go，de7d7db07 补闭合标志。LX 的两个分支都能调用 body.Close，JJB 实现应保留 readerClose 的一次性屏障。先发布终止意图，再尝试关闭已就绪的 body，绑定端在发布 created 后检查终止意图。两路共用一次性关闭函数。packet-up 下载关闭时刻需与上传排空分开。现有 3 秒 drain 内的业务尾部不能被提前截走。测试覆盖普通关闭、过期、失败、同代迟到、跨代迟到、并发重复关闭和 body.Close 返回错误。**S / FIT-NOW，收益高、成本低、风险中、信心高。** 三个快照三模式重复红例，未量化真实网络泄漏规模。

**XMUX 最后槽位。** JJB client.go:368–372 先 getContext 再 acquireUsage。xmux.go:787–851 在池锁内按 openUsage 查找候选，155 的 client 锁只检查 retired。A、B 两次选中同一空闲连接，随后各自预占，均成功。LX 3a27e4f12 将计数合入交付。JJB 应在池锁内选中并预占，在 client 锁下同时检查关闭及余量。release 仍由单一 xmuxRelease 负责。验收要让两次选择在第一次预占前交错，验证限制按单连接计算，满载时新连接受原策略控制。**A / FIT-NOW，收益高、成本低、风险中、信心高。**

**退避与排空是独立决策。** 4f06f42cd 让新建受退避限制，即使池非空。JJB breaker_test.go:133 只承诺空池退避，现有健康连接应可复用。新增反例应区分健康复用与满池扩建。dbf9fa1ff 的 200 ms 下载宽限、按待发字节计算的 3–15 秒上传排空与本地固定 3 秒存在产品取舍。用慢链和并发关闭验证前，保留 packetup_alloc.go:159、220 的 backing capacity 账和 packetup_upload_budget.go 的逻辑字节账。A / FIT-LATER。

### LXPORT-02 / FIX-03 · TrustTunnel

a82adb33cc（11 月 9 日）移植 H2/H3，50bbebc944 限制 UDP，d5949d749 加入回退，20aee88e9e 合入第 26 轮。LX SPEC 133 的 1a7092ed7、119ab7b0d、23f340f90 分别隔离慢目的地、取消建连和处理 H3 并发写关闭。JJB client.go:1227、1812、2106、2142 以共享 offer、代次和 session 归属处理；client_quic.go:311–371 中流的 CloseWrite 发 FIN，完整 Close 中止两侧，session.close 才关闭 socket。R6 通过流重置保留 carrier 和旧代失败隔离验证。

保留 H3/H2 回退与建立失败冷却。service_udp_limit.go:42–61 已限定每流 256、服务 8192 个关联，队列分别 4 MiB、32 MiB，空闲 2 分钟。LX SPEC 134 的 78ed00a64 可按已覆盖处理。认证校验路径存在设计差异，敏感细节略。验收以慢流、同 session 活跃 sibling、建连中 Reset、超限后的已接入流为主。A / NO-FIT（已覆盖分面），剩余交错 B / FIT-LATER。

### LXPORT-03 / ARCH-01 / FIX-01 · WireGuard 与 AWG

993fd056439d 引入 AWG 3.x 与 lx-awg2-v007 的部分机制，JJB 保留 blocking per-peer injection。当前 wireguard-go 20c14314dacf 已处理随机 trailer 与混合尺寸，9314b31 避开阻塞发送时持 net.RLock。LX 在 916921c7f、2c6e1de24 后使用 sing-wireguard，生产指针 f30fcf94dd55，旧 wireguard-go 只作对端测试。LX 3adc95969 与 f30fcf9 调整同网络换 socket 时的握手和阻塞发送边界。SPEC 209 计数扩展属于新增能力。

先对照 transport/wireguard/endpoint.go:989、1052、1116、recovery.go:682 与 LX 的网络恢复和按需唤醒。JJB 已有 rebind lease 和 generation，R6 通过暂停期间禁止 rebind。按接口不变、接口改变、首笔发送被阻塞、关闭中恢复、固定 listen_port 和旧代失败逐项验证。**A / FIT-LATER**，需要子仓与内核共同验收。整体迁移至少包含设备、peer 分流、注入背压、AWG 兼容、Tailscale 消费与所有平台 socket 策略。成本高，先单独测握手恢复和队列占用。

### LXPORT-04～06 · 其他来源

- REALITY/uTLS 属于选择性参考。JJB 99e6aa8c2b、31716ab072 与 LX SPEC 086、122 分别涉及兼容能力和握手后状态释放。LX 5b1d579 升到 1.9.0-alpha.1 基线，JJB c6684e030883 有自身补丁。用握手完成后的存活引用及客户端互通判定。B / NO-FIT，敏感细节略。
- MASQUE 的上游起点为 adb18143aa，JJB 自有 CONNECT-IP 生命周期，LX SPEC 110 采用上游 endpoint 加 WARP 适配。详见 §6。
- 其他来源可确认 486b7e8e17 引入 daemon 支持。不能由相同文件名推断其他协议直接移植。SPEC 184、202 的重启与流量统计需要按平台核实。

## 6. 修复、资源与施工适配

下表的成本含跨仓和测试。S 表示优先处理确定缺陷，A 表示有明确收益，B 表示条件式投入，X 表示排除。FIT-NOW 指可提候选，仍须红转绿。除列明重叠外，R6 与 M-01 增量没有直接修改对应根仓文件。

|编号|三方判断与回归入口|优先级、窗口和成本|
|---|---|---|
|ARCH-02 / MEM-06|LX SPEC 205、4a8b9ba28、sing-tun 133f683/bcbfab1 以连续无应答计数，15 次后 ETIMEDOUT，活跃应答重置。JJB 9b2d94171635 的 stack_go_tcp_input.go:1229、1336 只把退避指数封顶为 8。R7 4de6284 的 1241、1348 同样存在。分别测丢失对端、暂停读但有 ACK、间歇丢包、窗口重开与 pending FIN。|S / FIT-WITH-COORDINATION，M-01 同一 GoConn 的 detach、尾部交付与 reaper，成本中，风险高，静态信心高。|
|MEM-05|LX 5312fea76、cd4ae8ed4 的 2 分钟按存活方向活动计时，splice 另有 7e0bc31。JJB route/conn_halfclose.go:312、433 用 keepalive 与终态观察，EOF 和本地期限退避，真实终态才回收。2 分钟是检测预算。长等待响应是关键反例。|A / FIT-WITH-COORDINATION，M-02 与 sing 4600cb2 的 relay 语义重叠。优先验证终态信号和读写尾部。|
|MEM-01|LX SPEC 158、160 以实际包大小降低驻留，read_datagram_count 在 b77aa8c97 已废弃。JJB wireguard-go device/pools.go:139–155 已有小池与按实际包长申请，见 §9。按队列 backing capacity、池空块和尺寸回退计费。|B / FIT-LATER，已有机制，实测差额待验。|
|MEM-02 / MEM-03|LX protocol/wireguard/endpoint_lazy_lx.go:35、183 冷建、预算淘汰，87186eb8d 排除监听端点。JJB R03/R04、OUT-01 已有 deferred 回收和 suspend。按活跃流、等待建连、监听端口与重建失败分别保护。|A / FIT-LATER，验证 11 个端点、3 个预算槽及并发恢复。|
|MEM-04|LX 进程驻留与 Go 内存拆分。JJB G01、DIAG-01、PERF-01 通过 MemoryDirector 与 PowerReport 观察。核对 heap live、空闲未归还页、native 与平台 footprint。|B / FIT-WITH-COORDINATION，M-08 工具链与 Apple overlay，设备成本高。|
|MEM-07|LX SPEC 184 记录约千节点同进程六次启动后 live heap 从 11.8 到 59.3 MB。402569b6f 修全局 logger，JJB 已有该提交。f5953c330 与 bd250e3de 涉及桥接句柄和并发网络更新。验 daemon/instance.go、libbox 订阅、FFI 和原生引用。|A / FIT-WITH-COORDINATION，M-14/M-16 同一归属边界；先用同进程循环、弱引用和 GC 后对象图区分 retention 与缓存。|
|MEM-08|LX e8de54f0a，route/udp_refusal_lx.go:24–46 以入站和地址端口为键，30 秒、1024 项，重试续期。JJB route/route.go:502 有拒绝分支。复核重载、网络变化、同端口复用、正常 UDP 与容量淘汰。|A / FIT-LATER，M-13 共享嗅探结论，现有规则行为待验证。|
|FIX-04|LX 4f7587c18 写锁后由上游接手。JJB R6 dns/transport/conn_pool.go:916 先验取消再认领 created，multiplexer.go:606、759、852 用 pending 身份和当前连接验证。436de5fb6a 每物理连接用 8 KiB 位图防 ID 复用。|S / NO-FIT，M-03 已进入 testing。两条定向 race 通过，保留慢 sibling、ID 耗尽、Reset 和迟到回调矩阵。|
|FIX-05|SPEC 136 与本地执行队列对照见 §3。|A / NO-FIT，先查首轮扫描耗时。|
|FIX-06|LX SPEC 161 的 55a24ee72、8cf1a3809 把 15 秒约束放在握手交换，避免覆盖拨号或整个连接寿命。JJB transport/http/client_h2.go:315 有调用者取消联动，需验证无外层期限。SPEC 162 的 7ea64e642 覆盖普通转发，JJB forward.go:104 等待上游响应。|A / FIT-LATER，先测客户端断开、已发送请求、半关闭和已建立长流。|
|FIX-07 / ARCH-03|LX SPEC 199、e7517e853 先阻止重连再重置 HTTP 判断。JJB transport/masque/client.go:917–926 先通知再解锁重置，loop:460 清 restarting，HTTP client.go:915–942 才推进 epoch。需验证复连抢先读取旧 H3 冷却。|A / FIT-WITH-COORDINATION，M-15 同一接口；低成本定向交错，待验证。|
|FIX-08|SPEC 178 的旧队列补丁已退出。SPEC 179 的 UDP 期限在 JJB protocol/tailscale/endpoint.go:292、1027 已由 canceler 命中。LX sing-tailscale 49660a4 还含 Taildrop 归属。|B / NO-FIT，复查 with_tailscale 的关闭顺序及真实 UDP idle，避免重复计时。|
|ARCH-04 / 05 / 06|保留 Scope、Generation、Lease 与 owner 登记。LX 1505e04ad 保护活动连接，JJB route/reference.go:881 的提议须经 owner 复验。|A / FIT-LATER，先验证重复事件和迟到回执。|
|ARCH-07 / 08|LX SPEC 155、004-HOTFIXES、005-UPSTREAM_SYNC 支持按条件移除。JJB PT-01 在途，逐项登记使用者、移除条件、负控和后继。|B / FIT-WITH-COORDINATION，复用现有补丁账。|

**MASQUE 队列和 MTU。** LX bbbe40b79 在 quic-go 的每流 32 项外增加独立队列，option/lx.go:218–224 默认关闭，推荐 512，上限 1024。client_datagram_queue_lx.go:48 满时丢弃，关闭由接收者负责。JJB quic-go 0614fe229ad0 的 http3/state_tracking_stream.go:12 同为 32。M-05 需要测每流深度、峰值活跃流数、每项实际 cap、排空延迟和丢包率。仅以每包 1500 字节估算，额外 512 项为 750 KiB/流，未计底层队列和分配器。SPEC 197 的 272dff826 改用较小 TCP 段，SPEC 204 的 2397ddbdc 后又有 10e971e68 修订。分别测试内层 MTU、外层封装和 IPv6 跳板路径，避免用一个探测结果同时决定三者。JJB protocol/masque/client.go:141、726、760 和 transport/masque/client.go:650、1139 已有尺寸、准入和配置补偿，整体替换成本高。

**资源账的验收单位。** 逻辑字节按已接受、已发、待发、丢弃守恒；数组按独占 backing capacity 与重叠分配计费。流量归还后仍可留在池中。Go runtime 管理量可用 Sys − HeapReleased 近似，HeapIdle 包含已释放页，RSS 和物理 footprint 按平台单独采集。TUN 需要区分 queued、handed-out、retained tail、reaper；每次回收同时记录 owner、代次、请求、执行、最终归还与下一轮实测收益。用配对负载比较 allocs/op、CPU、goroutine、首包、p95/p99 和恢复后的存活对象。

## 7. 施工顺序与止损

1. 独立设计 XHTTP 迟到响应体、XMUX 预占及状态跨实例计数修复，逐个跑三模式、H2/H3、竞态和失败回归。三项均无需改 ABI 或子仓。
2. 与 M-01 协调零窗口的终态和 FIN 尾部，M-02 验证半关闭存活模型，M-05 验证队列，M-03 复用既有证据。M-07 的 WS 读期限修正位于 transport/v2raywebsocket/conn.go，涉及终态所有权，和 XHTTP 连接无直接文件冲突。
3. 先做启动基准、MASQUE 重连交错及 HTTP 转发退出负控。以单一 owner 的行为修复为第一回滚点。只有证据显示跨层契约不足时，才扩大到共享传输或设备迁移。
4. 需产品决策的分叉包括长时间静默半关闭是否容许主动断开、XMUX 对新增连接的退避策略、冷设备首包延迟与内存上限、是否引入额外 H3 队列。先保留现行语义。
5. 排除 NetBird、Tailcat、AWG 计数扩展、跳板新功能、诊断 API 扩张及无消费者的整栈迁移。混合变更中的旧能力修复仍可单列。缺少设备、真实上游对象、原生生产者或互通证据的项目保持开放。对 0.1.71 后续变化只复核实际变化的文件、pin 与调用者。


## 8. 第二轮补证：新增行为缺口与保留项

本节冻结同一源码快照，R6 为 4d1fa5123c，集成工作树取 e060565b3c。后者与 R6 的 Go 文件树相同，仅新增依赖锁、证据和文档；0.1.71 尚在施工。本节保留该时点结论，§12 另用一次固定对照。

|专项|源码与因果证据|裁决、验收及施工窗口|
|---|---|---|
|LX SPEC 202 · 状态计数|8ea32ec20 引入与实例同归属的计数基线。JJB daemon/started_service.go:1394–1441 每次订阅先读总量，再逐次相减，实例替换时基线未切换。隔离测试使用真实 trafficcontrol.Manager 与状态订阅，切换到新实例，三轮均出现 -6/0。|A / FIT-NOW。把本次读数与同一个 instanceID 或 manager 身份一起返回，换代时重建基线，IDL 保持现状。验无实例、正常增长、连续重启、不同会话、客户端订阅连续性。收益明确、成本低、不涉及 M-01～07 源码。M-14/M-16 可复用。|
|LX SPEC 201 · 缓存失去数据库|b7f2fa1b6 与 experimental/cachefile/lost_database_lx.go。JJB cache.go:295–359 的 resetDB 重开失败可进入无 DB 状态，pending.go:113–140 无差别保留失败批次。JJB 三条临时写失败及 FakeIP 持久性回归均 PASS。|A / FIT-LATER。区别短期写失败和明确不可恢复的 owner；保证需要持久承诺的地址元数据失败可见。临时失败保持重试和映射，终态走有界退出。查关闭顺序、重新建立后账本和并发写入。成本中，信心为源码待验。与 M-09 的持久产物与重载协调。|
|LX SPEC 193 · UDP 接收顺序|LX 精确 pin 8f876198ea599b16336ef4ca3ebaa7b6db09fa4f 已通过 Go module proxy 下载并核验 Origin 与校验和。三个 client_packet.go 的 loopMessages 同步处理每个接收消息。JJB e70ba9003b00 的相同入口在每次接收后启动独立 goroutine。|A / FIT-WITH-COORDINATION，属于 sing-quic 子仓。按协议测试顺序、并发流公平、慢消费者及关闭后的尾包归还；确认同步 dispatch 保持非阻塞队列，不让单流拖住接收。关联 M-05 队列和 M-12 Buffer。收益可能兼及分配和 goroutine，尚无定量证据。|
|LX SPEC 177 · UDP 查询等待|aae89352e、22f0a8c5b 将重复等待放在单个请求内（重试次数 3，间隔 1 秒）。JJB dns/transport/udp.go:131、144 当前只有截断后的 TCP 回退。M-03 已改共享连接生命周期。|A / FIT-WITH-COORDINATION。先查上层 DNS retry 与 query deadline，避免叠加重试。若有收益，保持一个请求归属，重试与取消共用预算，回调一次，慢 sibling 不中断。|
|LX SPEC 170 · STUN 时延|26a7dd7d3 将暖路径初始 RTO 限制在 1 秒。JJB common/stun/stun.go:336–366 每轮指数退避，457 按 3 倍观测延迟更新，无同类初始上界。|B / FIT-NOW 候选。先确认诊断的总期限、两次重传和暖路径语义；只在丢包、较大 RTT 和正常路径对照成立后吸收。成本低，非数据面必改。|
|LX SPEC 200 · SOCKS 能力声明|288a901b1 区分不同 SOCKS 版本真实支持的 network 集合。JJB protocol/socks/outbound.go:119–165 解析版本并采用 options.Network.Build，202–206 再构造扩展路径。|A / FIT-LATER。核真实 capability 与 physicalpath 警告，区分明确只选 UDP 的配置和默认双栈。不要单独修改展示。查既有版本兼容和 UoT 测试，若行为明确可独立纳入。|
|LX SPEC 185 · OpenVPN 内联材料|323ce3f75、4713e2792 把材料连接归为一个函数处理换行。JJB protocol/openvpn/endpoint.go:156–165 用 strings.Join；读取文件另有路径。|B / FIT-NOW 候选。只处理文本换行规范，保持读取方式和证书解析职责，复验 LF/CRLF、内联和独立文件。需先查实际消费模块是否已规范化。|
|LX SPEC 194 · Clash delay|ed7ad91bb 的生命周期上下文问题。JJB experimental/clashapi/proxies.go:553–565 从 server.ctx 派生并接 request cancel，调用者期限叠加。两条现有定向回归 PASS。|A / NO-FIT，已覆盖。保留每次测量的目标、scope 和显示历史归属。|
|LX SPEC 198 · 工具初始化|744fa75f6 让工具命令显式引导 endpoint 进入可用阶段，当前 JJB 有 CLI/daemon 和按需 WaitReady 多个消费入口。|B / OPEN，先找真实前端调用，若使用常驻 Box 则复用其 scope，禁止为单个诊断创建另一个永久 owner。设备未启动与已启动但暂时不可用分开。|
|LX SPEC 173 · rp_filter|52a969e2c 消费 sing-tun 0e4e315 的恢复可观察性，Linux 自动重定向专用路径。|B / FIT-WITH-COORDINATION，M-12 仅在该平台路径和已有恢复责任核实后回移。Linux namespace 试验不代替路由器设备。|

## 9. 启动与资源专项实测补充

固定 R6，WSL Ubuntu 24.04，Go 1.27.4，测试仅构造轻型本地配置，不进行外部拨号。1/100/1000 个轻型 direct 节点、一个 selector，配置解码、Box.New、Box.Start 和 Close 各自计时，共 15 轮，关停后 goroutine 回到各轮基线。具体数据见 [实验记录](evidence/probes.md)。

|节点数|解码中位数|New 中位数|Start 中位数|Close 中位数|累计分配中位数（至 Start）|
|---:|---:|---:|---:|---:|---:|
|1|0.112 ms|0.132 ms|5.390 ms|0.252 ms|0.29 MiB|
|100|1.128 ms|0.874 ms|8.687 ms|0.579 ms|1.82 MiB|
|1000|10.244 ms|15.847 ms|20.828 ms|3.242 ms|23.75 MiB|

千节点的构造成本与 Start 已在同一数量级，单独移动 ReferenceManager 的首次 scan 最多只能影响 Start 的一部分。第一轮在函数返回前 GC 观察到约 3.5 MiB 的 post-Close heap 差值，进一步通过独立 build/close 函数、100 ms 静置及两次 GC 降低局部引用与异步退出影响。八轮累计差 432,008 字节，与 LX SPEC 184 所述每轮约 9–10 MB 旧实例滞留的量级不同。该轻型配置仍需真实重型 WG/MASQUE、规则集、provider、NE/Android 实物，不能据此宣称设备内存问题全部关闭。配置能力告警、DNS 跨类依赖与 provider 环依赖原有用例亦通过。

**WG 队列结论修正。** 正式消费的 wireguard-go 20c14314dacf 已采用双池和按包长申请机制，不能将 LX 的 packet-sized buffers 视为 JJB 新能力。device/pools.go:21、139–155 中小池 2048 字节、getInputPacketBuf 按实际预留尺寸申请；send.go:664、786 等为实际消费者。iOS 默认阶段队列每 peer 128 项，全局 staged 上限 1024。Android 全局 4096；一般默认和 Windows 为 0（底层默认不设该全局上限）。队列深度是对象数，不能直接推断常驻内存。LX sing-wireguard queue.go:11–70 的 batch 队列深度 1024，send.go:30 按 head/tailroom 和包长分配，接收批次还可能拥有更大 buffer。要比较真实队列峰值、池借用和末次释放。MEM-01 改为 **B / FIT-LATER，已有机制、实测差额待验**。

**惰性设备保留模型。** JJB transport/wireguard/endpoint.go:270 创建逻辑 TUN device，568 构建重型 wireguard-go；1052–1113 按 activeUses、returnPath 和其他安全条件判断可否释放重链，并保留内层 stack。LX 的 initLazyBuild、startLazy 和 budgetAcquire 用首次业务需求决定是否构建，监听模式例外。建议把 Holder 判定留在各 endpoint，构建许可归 ResourceGuard，淘汰通过现有 owner sweep。冷节点描述符可留，重型建构按许可。只在对照 100、1000 个含无活动 endpoint 的配置显示实质收益后继续整图拆分。

## 10. 分阶段迁移边界

|专题|最小可执行阶段|跨仓与潜在产品接口|验收与回滚|
|---|---|---|---|
|启动|记录 Box.New、各 Start stage、首次图快照及 owner 执行。先按纯计算快照缓存和已证实阻塞分开实验。|CLI、daemon、libbox、客户端 ABI 共用 Started 状态，发布回执保持一致。平台 build tag 见依赖表。|单阶段开关，原配置结构校验、启动失败逆序清理、reload 恢复、首包归属、并发 Stop 全通过后推进。|
|WireGuard 后端|先做抽象 adapter 兼容契约和双后端小范围 build 验证，保持原有实现可构建；然后端点内部迁移；最后按消费者决定移除旧依赖。|wireguard-go、sing-wireguard、sing-tun、Tailscale、QUIC、Android/Apple/Windows 的 socket 与回调。AWG 兼容和 blocking inject 单独验。|活跃 flow、监听、固定端口、换网络、静置、native IO、内存与延迟配对。每个 Pin 与接口独立回滚。|
|MASQUE|先局部修复 owner reset 顺序和队列尺寸。若上游共享 transport 能重用，再单独建立兼容层。|配置 schema、CONNECT-IP 的路由/地址/DNS 状态、PacketFlow、QUIC fork、H2/H3、客户端状态 ABI。|旧/新后端同配置比较首包、回退、关闭、setup timeout、旧代配置补偿与排空。全部建立前维持旧实现。|
|半关闭和 TUN|分开 relay 终态策略、M-01 尾数据交付和 zero-window 报告。|sing、sing-tun、root 及五平台路径。|两个方向各自 FIN、应用暂停、真实终结、Windows/Linux/Apple 的平台能力。改变超时策略需产品决定。|

其中 M-02 当前独立 sing 15d5b463 的 Linux 部分有本地通过，Windows/Unix 剩余约束仍待闭环；M-06 本地复验通过，待独立审核。M-14/15/16 是当前计划中的真实语义重合点，即使尚未改文件也应协调，分别覆盖原生桥接、MASQUE 重启和全局实例归还。与 R6 到 e060565b3c 无相同根仓源文件修改的事务可独立提出施工批次。

## 11. 未知项与报告验收边界

全版本线文件差异和任务目录可检索；关键设计与上述行为已有源码级核对及定向实测。2,833 次提交中 1,501 个含非测试 Go 文件，416 个在 JJB R6 祖先中，1,085 个不在其祖先中。按同路径对象查到全部变更后像完全一致 12 个、全部终点一致并优先按后像规则剔重后 12 个、包含至少一处仍等于前像 135 个、其他差异 1,342 个。后继可能改写上游历史。详细见 [后像核对](evidence/blob-coverage.md)。这些数字用于决定下阶段人工语义判读范围。

[原始 SPEC 路由](evidence/spec-register.md) 包含 218 个历史目录，其中 180 个在终点存在；编号重用以目录区分。敏感主题只保留编号与计数。尚未完成每个未定位的行为、所有依赖历史旧 pin、所有设备、ABI、外部互通和性能工况的逐项实测。后续开工以上游架构升级台账和 §12 为主，不将自动索引中的标签当作验收结论。

## 12. 本轮上游架构升级与 LX 后续融合

**冻结对照**。上游 744473e946427f6558e5c8a8422d51bc171f06a8，LX 8a65ac003d66a9ebc3ec95638e01e47fc3b20a63，JJB testing 201f77f330adbf725cb1c1f832c4e9474ef4a227。此次只用这次取样。JJB 从 R6 到此点的根仓 Go 差异为 transport/http/client.go 与 MASQUE 严格回退回归，依赖变更包括 sing-tun 026a7fec929e、quic-go c3023fb469ec、sing-anytls 73917437d02b。旧 R6 实验按原基线保留。实验与本节静态核对分别计证。

### 12.1 施工顺序

|批次|工作|开工条件与验收门|难度 / 性价比 / 0.1.71|
|---|---|---|---|
|先行|核销已消费的 Scope、Go TUN、sing-ffi、AnyTLS、Taildrop、连接查询|按原 U 编号给出消费者、后继、已覆盖分面和缺证。验证成功的分面转为保留，避免重复迁移。|低至中 / 高 / 可立即核销|
|第一批|启动与引用身份、配置提交、关停回执|用已有启动正负例固定时序，先分离引用绑定与实例租约，再决定是否修改创建顺序。|中高 / 高 / 先做独立验证|
|第二批|TUN 流表与设备契约、HTTP 共享连接管理|两线可并行。先固定 M-01、M-02、M-05、M-12、M-15 所涉测试，再逐仓验证下游。|高 / 高 / 需协调|
|第三批|WG/Tailscale 后端、MASQUE 适配、平台桥接|先通过新旧实现同一消费者的行为矩阵。按设备与协议分开切换，恢复原 pin 即可回退。|高 / 取决于实测 / 后续阶段|
|清理|重复实现、旧配置、辅助 API 和发布工具|旧消费者有替代入口、持久格式有兼容读路径且平台产物完成验证后再清理。|中 / 中 / 后续阶段|

本轮以 [施工台账](evidence/upgrade-ledger.md) 的 123 个原始事件为逐项索引。关联验收入口按同一行为并账，避免将跨仓的同一变更重复估价。敏感内容以及独立新功能按原编号保留范围。下面给出影响多个事项的共同开工方案。

### 12.2 启动架构 P0

原账第 840、868 行给出 scoped cleanup 与错误过滤，839 行涉及管理器热重载，417、438、450 行涉及关闭报告、订阅和服务状态，511、549、550 行涉及按需与引用，513 行涉及启动占用。它们组成一个完整的启动与退出问题。另从 11 月 29 日《LX架构融合》交付包的《三项设计冻结》§3 和《整改记录》第二至六轮恢复到原始 C-08。其目标是 keeper 被占住时 Start 仍能及时返回、保护资格已确定、执行串行合并、停机后不再提交旧决定。该设计在 c3b5f428e、8655fbd2a、6ba6243ad 已实施。后继改变了实现细节，原始判据仍有效。

~~~mermaid
sequenceDiagram
  participant C as CLI或客户端
  participant D as daemon及配置事务
  participant B as Box与Scope
  participant N as 网络协调
  participant O as 资源Owner
  C->>D: 解析、预检、请求身份
  D->>B: 构造注册表与依赖图
  B->>O: Initialize与Start，逐项登记清理
  B->>N: PostStart监听与初始网络观测
  B->>O: Started同步判定，异步执行
  B->>N: 确认初始环境
  B-->>D: Start返回
  D-->>C: 发布实例身份和本次回执
  C->>O: 首次使用，按代次申请租约
  N->>O: 暂停或切换，撤销过期许可
  C->>D: 停止或重载
  D->>B: 取消并等待已登记清理
  B->>O: 逆序归还
  D-->>C: 清理结果或失败恢复
  C->>D: 新请求与新实例
~~~

CLI 直接调用 Box，图中 daemon 发布步骤适用于服务路径。初始环境由 box.go:1380 在各组件 Started 后确认。失败分支由 box.go:1179–1192 进入 Close。具体对象和验收条件如下。

|对象与时机|现有责任与失败退出|开工检查|
|---|---|---|
|配置与对象图|daemon/instance.go:340、box.go:356，构造完成才进入阶段启动，daemon/started_service.go:700 在生命周期锁内发布回执|解析成功但构造失败、跨 DNS/出站环、provider 替换同名节点、恢复旧配置|
|网络与路由|route/network_environment.go:163、common/runtimecoord/generation_gate.go:113–207，区分初次观测、切换与暂停|首笔业务不能被初始观察误撤销，重复事件不推进新代|
|监听与平台|protocol/tun/inbound.go:229–302、1433、1912，startupGate 绑定负责释放的动作，规则回调与引用分别归还|Initialize 已取得资源、Start 失败、平台回调晚到、重复 Close|
|共享 HTTP 与 DNS|common/httpclient/managed_transport.go:58–160，响应体持有 epoch；DNS pool 按连接与 query 归属|首次请求前不提前建重型会话，迟到成功、错误和旧代归还|
|引用与后台|route/reference.go:250–335、629–821，初始 update 同步，keeper 执行异步，关停有界|首轮可达性、暂停事件、取批后被超越、关闭时批内剩余决定结算|
|诊断与桥接|daemon/instance.go 的 registerPowerReport、experimental/libbox/command_server.go:498、697，实例身份与宿主生命周期关联|停机后旧订阅、旧 recorder 和平台引用退出，新实例不会沿用旧计数|

LX SPEC 136 让首轮 update 与 loop 在同一个 goroutine 执行。JJB C-08 只移出 keeper 调用，保留首轮同步保护判定。当前 update 仍有 transport.Reset 调用（route/reference.go:603），应先证实是否有外部等待。LX adapter/lifecycle.go:128 对清理结果统一过滤，JJB adapter/lifecycle.go:367 起显式处理重复关闭、晚登记、错误拆分和诊断。建议保留本地完成语义，补齐服务端回执与客户端认知。超时只能表示等待结束，实际释放需要 owner 证据。

**开工入口**。先用 TestC08StartReturnsWhileAKeeperIsParked、TestASupersededDecisionInATakenBatchIsSkipped、TestStopDropsTheAbandonedBatchAndPendingDecisions 和 TestScopeCloseDoesNotWaitForAnInFlightStart 固定边界。R6 已执行 C-06/C-08、引用、设备驻留等定向 race 组合，五个包通过，provider 规模测试的 10000 节点子项 SKIP。真实服务使用启动失败、取消重启和网络切换三组回归。已有启动耗时见 §9。当前优先拆解同步路径中的外部调用，只有证明过早创建或重复创建，才进一步调整构造阶段。回滚点为原阶段顺序和原发布条件。

### 12.3 参数化引用与按需设备

上游 38cab3be5 的 adapter/outbound/reference.go:20–56 以 tag 和参数共同定位绑定，排序前登记，排序后只允许解析已注册引用。LX 保留该实现，叠加 SPEC 020 的可达性与按需控制。JJB adapter/outbound/manager.go:1040、1132 用实际对象身份获取 lease，拥有 endpoint 与动态 provider 的独立生命周期。两者解决的问题可以组合。

先在现有引用图增加解析键，编译时固定 target，运行时以当前发布对象获取 lease，旧对象排空。未带参数的配置继续走旧路径。跨组、跨 DNS、跨 endpoint 的依赖闭包必须一次校验完成。等身份层稳定再接 peer 与 exit 选择。回滚时旧配置直接恢复旧解析入口。若没有实际消费者，参数化能力只完成内部兼容设计。验收使用同名新对象、参数不同但底层共享、缺失引用、环依赖和旧租约迟到释放。

历史 C-06 的分项预算已由 acef11e89、5207bec23 落地。adapter/outbound/reclaim.go:779–890 枚举 endpoint 与 outbound，先计入已展开数量，再排除在用对象，按空闲时间排序。生产 heavy 上限见 244 行。LX 097 的 build_max 约束构建时机，JJB C-06 管存量，两者之间仍需建立清晰的首次构建准入。先验证监听、活流、重建失败、过预算和首次业务五类场景。保留现有 sweep 和 ResourceGuard 的角色。

### 12.4 TUN、WG 与 Tailscale

上游 ab0e167c1、ea1d4fbac 是 Go 栈与 gVisor 退役的起点。JJB 已有 Go 栈，下一轮重点是 1370、1401–1421 的接口与行为差异。子仓原始 SHA 在不同重写历史上，须按当前 pin 的实际行为判定。LX 在 Go 栈上另补 SPEC 186 的 splice 终态、205 的无回应探测和 173 的平台恢复日志。JJB 先结算 M-01 的 drainable FIN、timeout 及 reaper，再处理零窗口和并发退出。026a7fec929e 的 stack_go_tcp_input.go:1241、1348–1357 仍只限制退避指数。SPEC 205 的连续无应答终止可独立验证，需与 M-01 的 timeout 和尾数据交付一起验。M-12 负责 poller、队列和 arena。每一步按 packet、flow、设备三个层次归还，测试的最小单元是一次真实交付和一次终止。

设备层先冻结 transport/device/deferred.go:238、417、442、603、640 的构建、配置、背压、释放、关闭契约，再验证 916921c7f 的双后端迁移。LX 2c6e1de24 以子模块承接，WG 的按需构建、监听例外、网络恢复和同接口重绑在 87186eb8d、b6798473a、3adc95969 继续修订。JJB 需要在现有设备接口上做并行验证，先保持 wireguard-go 与现有 Tailscale 消费，再逐个迁移。不能用单次手握成功作为设备迁移通过条件。原有配置、阻塞注入、活流、路由回程、监听、暂停恢复及平台 IO 都通过才切换。若双后端维护成本高于实测收益，即止于接口与局部修复。

### 12.5 HTTP、QUIC、MASQUE

上游 35232d2e1、b70597736、acfbc91cf 的演进顺序是共享连接、重写隧道客户端、修复初始化与预占归还。LX transport/http/client_h2.go:13–85 以 http2client.Client.Open 统一打开流，SPEC 161 在共享连接取得后给握手设置期限。JJB transport/http/client_h2.go:42、83、162、186 与 transport/http2client/client.go:82、223 并存。开工先列清呼叫者和各自的 dial slot、stream、response body、retirement 权限。用一条协议做适配迁移，验证失败和取消后持有者清零，再迁其他消费者。外层保留 networkEpoch 和失败事实归因。共享连接与业务流关闭分别验收。

MASQUE 的入口已存在。上游 93ac25d89 和 1e4e09266 之后，LX 先以 SPEC 110 适配，再用 199 修订重启顺序，196、197 调整尺寸处理。JJB 当前 201f77f330 又修改了严格几何失败时的回退判定。先用 protocol/masque/m15_strict_geometry_regression_test.go 固定这一边界，再验证重置期间的旧 H3 判断、队列容量、退役和错误补偿。M-05 已改变 quic-go pin，§6 的 32 项只对应旧 pin。现 pin c3023fb469ec 的 http3/state_tracking_stream.go:18、220 已将每流上限升至 1024 项，满队列按 1200 字节载荷约 1.23 MB，另计切片和 backing。LX 默认关闭的附加队列暂不引入。先量测真实突发、并发流数与退出后驻留。现有可用的独立修复先做，整体迁移需要重用外层 transport 的证据。

### 12.6 旧账核销与范围

LX02 的历史紧凑分配在 Linux A/B 失败后回退，当前 wireguard-go 已有小池和按包长申请，按 §9 复核后继，保留旧负控。LX03、LX04、LX14、LX15 已有历史实现记录，按当前设备和握手消费入口复验。LX17 为已有机制验证。C-09、C-10、C-20 的探测与休眠扩展以及共享 underlay 仍需按实际协议归属逐项验收。历史证据来自 11 月 29 日归档《V1冻结清单》与《整改记录》，只作后续方案的交叉依据。

本次台账覆盖了指定审计的全部 4.X 和选定的架构关联项。第 4 节全量索引按冻结 SHA 对齐 LX，保留原分类和施工入口。509 个当前事件中其余条目仍由原审计和 0.1.71 执行账管理。原 LX 索引含 2833 项，未对所有事件完成手工行为裁决。设备和客户端产物差额保留到施工验收。高优先级项目先确定历史覆盖和消费者，只有独立差额才进入修改阶段。
