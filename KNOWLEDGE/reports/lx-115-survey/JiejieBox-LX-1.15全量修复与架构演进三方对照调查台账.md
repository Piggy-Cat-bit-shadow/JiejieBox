# JiejieBox LX 1.15 全量修复与架构演进三方对照调查台账

JJB-POST-0.1.71-LX-1.15-ARCH · R2 · 2026-12-27 · 源码调查与迁移设计

## 阅读顺序与修订

**施工排期以文末[总施工台账](#总施工台账)为准。** [上游架构升级施工台账](evidence/upgrade-ledger.md)保留逐项来源与比较方法。 主账是 [全仓库债务清理与选择性上游融合审计报告](../JiejieBox-全仓库债务清理与选择性上游融合审计报告.md)，Git 固定点 1e91214a8190，报告 blob c3321bd9db8ace2de27ba94a1f1b12c830d12d9f。第 4.X 节 100 行全量重审，另补 23 个关联事件及复验入口。[第 4 节的 509 个当前事件](evidence/audit-index.md)、历史处置、253 项债务和补丁退休清单沿用原编号。本文以架构升级为主线，复用已有缺陷证据。§1–11 保留前轮快照与实验，§12 记录上游迁移的技术背景。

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

## 总施工台账

**目标是先完成官方 1.15 架构同步，再把仍有差额的修复和设计接到 JiejieBox。** 以 2026-12-27 06:07（UTC+8）一次性取样为准。官方 testing 744473e946427f6558e5c8a8422d51bc171f06a8，LX 8a65ac003d66a9ebc3ec95638e01e47fc3b20a63，JiejieBox testing 88b63f503888d15a8fa5d2df356327683fe56f2e。相对 §12 的 201f77f330，后者改动在 DNS 嗅探与 M-13 测试。历史实测沿用各自的本地快照和版本标签。

**排期**　P0 先固定升级契约、可复现的错误和阻断项。P1 迁移主要实现，补官方终点仍有的缺口。P2 完成平台、兼容与资源收尾。P3 单列产品扩展。按优先级、性价比从高到低排，同档先列行为与验收，再列源事件。难度低指局部实现，中指调用链或并发语义，高指跨仓、平台或生命周期联动。性价比综合影响面、复现把握和维护成本。

**范围**　共 193 行，P0 32 行、P1 100 行、P2 43 行、P3 18 行。其中 123 条原事件含 §4.X 全部 100 条及 §4 关联 23 条，12 条横向验收和 58 条具体施工判断。行数按视角统计，同一改动只施工一次。U 编号对应原报告行号，其他数字按上下文指 LX SPEC 或关联原行。横向验收与专项行共用对应的升级分支。原账 S/A/B/X 依次对应 P0/P1/P2/P3。P2 的架构项也进入本轮，条件用于决定适配方式。

**开工与核销**　先在官方基线和 JJB 候选上运行同一失败样例。已覆盖的按回归通过核销，缺失的先取官方后继，再看 LX 的净改动。现有机制先跑旧例与新边界，复现后补最小差额。P0 的 LX 项可先写复现和验收，正式落地等对应官方接口固定。单独新增产品能力按 P3 处理。

**施工顺序**　先锁依赖、构建标签和配置兼容，再定启动、实例代际、引用和资源归属。TUN/WG 与 HTTP/QUIC 两线并行，最后联调设备恢复、平台回调、工具与客户端。保留 JJB 的资源许可、路径事实和回收回执。LX 的惰性创建、迟到结果隔离和按包长申请分别在设备、共享传输和队列边界验证。

**协同**　0.1.71 的 M-01、03、04、05、07、11、15 已进入 testing，M-02 部分覆盖，M-06 已覆盖，M-09 仍需本地验收，M-08、10、12、13、14、16 仍开放。对应行沿用既有用例，先把旧任务结果带入新基线，再判断差额。

[前轮实测](evidence/probes.md) · [启动测量](evidence/startup-measurement-source.md) · [原审计事件](evidence/audit-index.md) · [LX 版本与提交](evidence/commits.md) · [SPEC 索引](evidence/spec-register.md) · [依赖定位](evidence/pins.md)

|优先级|性价比|难度|专题 / 编号|原行或关联|三方差额、处理与验收|施工窗口|
|---|---|---|---|---|---|---|
|P0|高|中|启动 · JJB-ARCH-00/ARCH-04|840、868、417、839、450|**启动阶段和就绪回执** 1e91214a §4.1。LX SPEC 030/136、f78d3958c 保留 Scope 及关闭时限报告。 JJB box.go:1224–1390、daemon/started_service.go:700、adapter/lifecycle.go:367 已有分阶段启动和逆序 cleanup。先固定实际 readiness、配置事务和错误返回，区分首次环境与首笔业务。先验证后拆同步外部等待。 结构错误、能力告警、跨类环、失败恢复、晚 Add、重复 Close、启动取消和首笔业务全通过。|M-14/16协同|
|P0|高|中|引用 · ARCH-05/FIX-05|C-08、549、511、530|**首轮引用扫描与执行边界** LX SPEC 136 把 update 放到后台，SPEC 020 的 846d1cb71 让按需与 idle 各有唯一执行者。 JJB route/reference.go:250–335、629–821 已有 C-08，仍有同步 transport.Reset:603。保留同步保护判断，先测这条非 keeper 分支是否阻塞。只移动外部执行。 keeper 被占时启动完成，初始保护有效，跨批旧决定跳过，停机结算完整。TestC08StartReturnsWhileAKeeperIsParked。|后续|
|P0|高|高|设备 · ARCH-01/MEM-02|1336、1346、1334|**新后端的首次构建与预算** LX SPEC 097、87186eb8d。endpoint_lazy_lx.go:35–99、build_budget_lx.go:94–197 同算建成和在建，监听例外，超限排序按超额、手动和自动引用、空闲时长。 JJB transport/wireguard/endpoint.go:284–319 在 Start 建重链，1052 后才可回收。C-06 分项统计和 ResourceGuard 准入分立。先把首次构建接入现存 owner，避免维护两套库存。 11 个端点、3 个预算槽，监听端点不进入淘汰，活流不受损。并发首拨一次创建，失败、取消、重试、关闭归还。|后续|
|P0|高|高|TUN · ARCH-02/MEM-06|1418、1419、1377|**零窗口探测永久驻留** LX SPEC 205，4a8b9ba28、sing-tun 133f683/bcbfab1，连续无响应计数，活动证据重置，达到 15 后退出。 JJB 026a7fec929e stack_go_tcp_input.go:1241、1348–1357 仅限制退避指数。把沉默判断接到 GoConn 原终态，保留 M-01 的可读尾部和超时错误。 TestGoPersistVanishedPeer、TestGoPersistPausedReader 对照，间歇丢包、延迟 ACK、窗口重开、FIN 尾部和 reaper 清账。|M-01/12协同|
|P0|高|高|HTTP · ARCH-03/FIX-07/LXPORT-05|1373、1360、1343|**MASQUE** 会话重置顺序 LX SPEC 199，6fb10d9b1→6b0f8cb2a→e7517e853→c30a0866d，先停旧 opening，再重置连接，最后放行新尝试。 JJB transport/masque/client.go:917–926 通知后才 ResetConnections，loop:462 可先清 restarting。先做定向交错，若成立加同代重置屏障，锁外关闭旧连接。 旧 H3 冷却不能影响新网络，旧成功不能发布。暂停再唤醒、Close 中断、严格几何失败禁止回退。|M-15协同|
|P0|高|高|HTTP · ARCH-06/FIX-06|1361、1343、486|**HTTP** 共享连接所有权 上游 35232d2e1→b70597736→acfbc91cf，LX SPEC 161/110 附加请求期限、迟到结果和失败退役。 JJB transport/http/client_h2.go:42–210 与 transport/http2client/client.go:82、223 并存，先把 dial gate、预占、流和响应体归还统一到同一池，再迁调用方。 三个消费者各验 reservation、取消、失败、旧代归还、同连接 sibling 与新请求的复用行为。|后续|
|P0|高|中|设备 · MEM-01|LX02、LX03、LX04|**按包长收费和批次持有** LX SPEC 158/160，b77aa8c97 废弃旧读批选项。sing-wireguard send.go:30 按包长和头尾空间申请，queue.go:12 以 batch 计数。 JJB 20c14314dacf device/pools.go:139–155、send.go:664 已有紧凑申请和小池，避免重复移植。复核 GRO/GSO、队列元素真实 cap 和空闲池，不按 64 KiB 乘所有槽。 同平台 A/B 测入队 backing、真实吞吐和包完整性，iOS/Windows 另测。历史 LX02 失败负控保留。|后续|
|P0|高|低|XHTTP · FIX-02/LXPORT-01|141|**普通关闭后迟到响应体** LX ca6c6e3b7→de7d7db07，late_reader.go 共享迟到绑定与关闭意图。 JJB 2772f99de5 后分化，conn.go:669、850、1063 只补过期期限。三模式共用终止意图和一次性 body 关闭，保留上传排空。 TestSurveyLateBodyAfterClose 三快照红例，原 Round26 期限正控，普通并发关闭、旧代迟到和失败归还各一次。|已有反例|
|P0|高|高|JJB-ARCH-01 配置|§4|38cab3be5 扩展参数化引用，Box 构造解析依赖。JJB C01–06，common/configtx/commit.go、daemon/started_service.go、experimental/libbox/analysis.go。保留解析、预检和提交三层。以同名资源换内容、半途失败、外部文件变化验旧图可用。|跨项验收|
|P0|高|高|JJB-ARCH-02 代际|§4|SPEC 184、199 分别处理进程残留与会话重置。JJB LIFE-01/R3，common/runtimecoord/coordinator.go、generation_gate.go:113–207。配置代次、真实网络切换、暂停复用边界独立验证。旧回调不得发布新状态。|跨项验收|
|P0|高|高|JJB-ARCH-07 资源|§4|SPEC 158、186、205 缩短驻留。JJB G01–06，service/oomkiller/memory_director.go、common/resourceguard/growth.go:550。创建许可、增长许可、普通回收与危机处置分权。验证拒绝、撤权和迟到回执。|跨项验收|
|P0|高|高|JJB-ARCH-08 Buffer|§4|Go TUN、WG 包长与 splice 分支。JJB B01–06，route/conn_growth_buffers.go、adapter/tun_memory_owner.go。串行追踪入队、借用、转移和末次释放。M-04、M-12 分平台。|跨项验收|
|P0|高|高|JJB-ARCH-09 HTTP|§4|共享 transport/http、MASQUE 版本选择与 H3 回退。JJB R05/06，common/httpclient/managed_transport.go:58–160、transport/http/client.go:915。响应体持 epoch 至 Close，旧代应停止新借用并排空。|跨项验收|
|P0|高|高|JJB-ARCH-12 构建|§4|SPEC 155、049，子模块替换和 LX tags。JJB M02/03，release/source-lock.json、cmd/internal/build_libbox/tag_golden_test.go。按构建入口复核 ABI、平台标签与实际子仓。|跨项验收|
|P0|高|高|引用 · U-JiejieBox-38cab3be5c1f|1335|**adapter/endpoint/adapter.go** 统一引用解析和依赖绑定，优先打通 graph → Resolve → Lease → retire。与 1334 同批，仅一个引用权威。|升级基线|
|P0|高|高|设备 · U-JiejieBox-916921c7f991|1336|**common/dialer/default.go** 双后端先隔离 WG/Tailscale 设备接口。LX 2c6e1de24 使用两套子仓，按现有功能回归后再切换。见设备专题。|升级基线|
|P0|高|高|HTTP · U-JiejieBox-b70597736e27|1343|**common/httpclient/http2_config.go** H2 隧道重写统一建连和流归还，LX 55a24ee72 将交换期限放在拨号后。先收敛 H2 内核和连接所有权，再迁真实消费者。|升级基线|
|P0|高|高|HTTP · U-JiejieBox-35232d2e1ef8|1361|**transport/http/client.go** HTTP proxy、V2Ray HTTP、gRPC lite 统一 H2 连接管理，先核共享池的 request/stream 归还，见 HTTP 专题。|升级基线|
|P0|高|高|TUN · U-JiejieBox-dbc7a42e7b32|1370|**protocol/masque/client.go** forward NAT 与 UDP mapping 和分片共用同一 owner。配套 1413。核平台端口池和过期回收，保留双向映射。|升级基线|
|P0|高|高|HTTP · U-JiejieBox-736f6d227120|1374|**common/badhttp/badhttp.go** HTTP 代理重写已有共同入口，单独对照 server、client、forward 与升级路径，先修旧能力，再退重复实现。|升级基线|
|P0|高|高|TUN · U-JiejieBox-ab0e167c14a1|1377|**adapter/network.go** Go stack 已在生产 pin，先按真实栈和平台能力做后续收敛。旧栈不回引，TUN 子账联动。|升级基线|
|P0|高|高|TUN · U-sing-tun-5fd2764cd5e2|1403|**flow.go** 接口路由、memory TUN、批量出口拆三项。与 M-12 先核缓冲和原生路径，再扩平台。|升级基线|
|P0|高|高|TUN · U-sing-tun-ef98884712b0|1410|**flow_dispatch.go** poller、Ethernet、virtio 三类能力分开。M-12 按平台测真帧、关闭中断和队列尾包。|升级基线|
|P0|高|中|TUN · U-sing-tun-37a7152fa794|1412|**stack_go_io_memory.go** blocking inbound write 与 transport/device/deferred.go:442 联动，满队列、取消、退出均应归还。|升级基线|
|P0|高|高|TUN · U-sing-tun-fd2cac55c561|1413|**flow.go** 1370 的子仓配套，验证 UDP mapping、分片、过期、peer 退出和多次重建。|升级基线|
|P0|高|高|TUN · U-sing-tun-b237c6b4348c|1416|**flow_dispatch.go** 内存布局演进须保留 trim receipt、交出对象和池回收，M-12 分别测逻辑字节和 backing。|升级基线|
|P0|高|高|TUN · U-sing-tun-974c239753df|1418|**stack_go_conn.go** GoConn 并发语义与 M-01 的 FIN、超时、关闭竞争共用终态。验迟到回调及尾数据。|升级基线|
|P0|高|中|HTTP · U-JiejieBox-acfbc91cfc0e|486|**transport/http/client_h2_wrap.go** H2 初始化和 reservation 归还，紧跟 1361，检查失败、取消及旧代释放，避免连接槽泄漏。|升级基线|
|P0|高|中|TUN · U-JiejieBox-79039a22f24b|528|**protocol/bridge/backend_darwin.go** 目的地背压与 1415 联动，单队列繁忙不拖垮其他目的地，失败归还。|升级基线|
|P0|高|中|启动 · U-JiejieBox-8d035c9484bb|549|**adapter/endpoint.go** idle 管理对照 LX SPEC 020、JJB C-08，独立保留 reachability、活流和复用边界。|升级基线|
|P0|高|中|启动 · U-JiejieBox-a691a4402375|840|**按原事件核消费** Scope 迁移已存在，复核子 scope 和失败 cleanup，保留已登记清理与未完成 Start 两种终态。|升级基线|
|P0|高|中|TUN · U-sing-tun-e168d4315f36|1131|**flow_nat.go** NAT 表驻留与 1413 同批，peer 峰值后验证表、地址和定时器归零。|升级基线|
|P1|高|低|XHTTP · FIX-02/LXPORT-01|059|**XMUX** 交付与预占分离 LX 3a27e4f12 交付时计数，xmux.go:503。 JJB client.go:368、xmux.go:155、787 选中与预占分离。池锁内选中并预占，检查退役和槽位。保留 sync.Once 归还。 TestSurveyXMUXHandout 上限为 1 的交错红例，满载建新池、退役竞态和失败释放。|已有反例|
|P1|高|低|启动 · FIX-09|202、438|**状态订阅跨实例减出负流量** LX 8ea32ec20 独立实例读数与管理器身份。 JJB daemon/started_service.go:1394–1441 直接减前值，按同一实例身份返回总量和基线，重启后基线重建。 TestSurveyStatusAcrossInstanceReplacement 三轮 -6/0，验证停止、重启、正常增长与保持订阅。|已有反例|
|P1|高|中|HTTP · FIX-06|1374、161|**CONNECT** 交换期限 LX 790e53bb4 撤销后 01fec038c 恢复，55a24ee72、8cf1a3809 收窄到成功获取连接后的交换。 JJB transport/http/client.go:964 已限 H1，client_h2.go:315 依赖调用者 ctx。H2/H3 分别核对无外层期限场景，避免误约束已建立长流。 TestDEvalHTTPConnectToASilentProxyMustReturn 为 H1 入口，补 H2/H3 静默、慢拨号、正常持续流。|先复现|
|P1|高|中|HTTP · FIX-06|1374、162|**普通** HTTP 转发离开后等待 LX 7ea64e642 forward_watch_lx.go:50–101 监听客户端退出，144a7a983 保留半关闭限制。 JJB transport/http/forward.go:104 等待上游响应。不直接移植 watcher，先验证读写 ownership、body 与 pipeline 并发。 客户端离开、已发送完请求、半关闭仍要响应、Upgrade 前后、H2/H3 独立。|后续|
|P1|高|中|HTTP · FIX-10|1361、486|**H2** 失败拨号残留任务 LX a72ab9265 修改 v2rayhttp、v2raygrpclite 的失败拨号及写入收尾。 JJB 两个 transport 的 client.go:129、122 分别建连接。核对当前错误退出和新 H2 共享层，再统一取消任务及归还。 两个真实 transport 在建连失败、取消和已写部分请求的 worker、body、连接都归零。|后续|
|P1|高|中|QUIC · FIX-10|1363、193|**客户端** datagram 顺序 LX 消费 8f876198ea59，HY、HY2、TUIC 的 loopMessages 顺序处理。 JJB e70ba9003b00 三处 client_packet.go 在每个包启动 goroutine。只收敛处理顺序，保留每流队列、代次和现有 fragment 预算。 逐流顺序、慢流不阻塞其他流、关闭无泄漏、吞吐与 goroutine 峰值。|M-05/12协同|
|P1|高|中|DNS · FIX-04|1381、157|**共享查询超时与旧代退役** 上游 1208f08ec、e996c9b79。LX SPEC 157 写锁补丁撤回。 JJB M-03 已进 testing，保留 pending 身份、共享创建认领、每物理连接 ID 位图和单次关闭。升级时按行为回放。 取消的首个 collector、慢 sibling、ID 耗尽、旧回调、迟到写错误、idle 语义，R6 已有正控。|M-03核销|
|P1|高|中|DNS · FIX-04|177|**UDP** 单请求重试 LX aae89352e、22f0a8c5b，udp_retransmit_lx.go:46–66 单请求有界重试，reset 后重发。 JJB dns/transport/udp.go:131–155 截断回退 TCP。核上层重试预算与新 query lease，取消、失败和重试共用一次完成权。 丢包、迟到响应、重置和并发 sibling，回调只结算一次，额外请求计数有上限。|M-03协同|
|P1|高|中|设备 · FIX-01/LXPORT-03|1336、195|**同接口更新与旧** socket 退出 LX b6798473a、3adc95969、f30fcf9 将 socket 替换与握手重试分开，同接口不重复新建会话。 JJB 20c14314dacf 已有 9314b31 发送锁分离，transport/wireguard/endpoint.go:1401 和 recovery.go:682 有重绑与失败恢复。按实际后端复核。 P11 暂停与 generation 测试、同接口/真实切换、固定监听端口、阻塞发送和首次业务恢复。|后续|
|P1|高|中|设备 · FIX-01/LXPORT-03|020、106|**重型设备与出口池的末次归还** LX 1205d67e3 在 teardown 关闭 egress pool，1505e04ad 保护活流和 tunnel 自身的队列。 JJB endpoint.go:1052–1113 释放重链并保留 stack。核现有 egress owner 归还是否随重链退出，保持 blocking injection。 反复唤醒、失败重建、旧队列迟到归还、回程仍有使用者时不淘汰。|后续|
|P1|高|中|TT · FIX-03/LXPORT-02|133|**共享建连取消与迟到发布** LX 119ab7b0d drop 先摘 pending 后取消，锁外关闭 session。 JJB transport/trusttunnel/client.go:1227–1282、2058–2142 有独立 waiter、offer 与发布检查。保留现有代际契约，复验创建与停机交错。 慢建连中 Reset、一个 waiter 退出、末位 waiter 退出、旧成功晚到、创建许可归还。|已有机制|
|P1|高|中|TT · FIX-03/LXPORT-02|133|**H3** 流终止与共享 session LX 1a7092ed7、639b54ffb、23f340f90 处理慢目标、流重置和写中关闭。 JJB client_quic.go:311–371 区分 FIN 与完整中止，client.go:1341 起分配槽位。保留 stream slot 与 fallback。 TestEstablishedHTTP3StreamResetKeepsCarrierAndRecovery、写中关闭、同 carrier 另一条流继续、槽归还。|M-15协同|
|P1|高|中|HTTP · FIX-07|110、199|**H3/H2** 并发建立与失败归因 LX 55e0b329e、5d6aefde7、1172f8899、c30a0866d，握手与应答分段，迟到通道单独退役。 JJB transport/http/tunnel_client.go:254 与 client.go:707 有 H3 预算，201f77f330 保留严格失败条件。只迁有益部分，非可回退错误保持终态。 慢 H3、H2 成功、双成功、双方失败、切网、旧请求迟到、无重复提交和旧连接归还。|M-15协同|
|P1|高|中|生命周期 · ARCH-06|152、C-06|**共享隧道与首个调用者身份** LX SPEC 152，805cded70 把底层会话归属放在隧道内部。 JJB a884fa0deb 的 TrustTunnel 已接 NewSessionDialerLx。HY2、TUIC 用构造 ctx 与独立 generation，MASQUE 走 HTTP client。逐路径确认底层持有者。 selector 切换、首位调用者取消、同 session 其他流、旧网络失败和共享建连并发。|后续|
|P1|高|中|启动 · MEM-07/FIX-09|184、1004|**同进程旧实例与平台回调** LX SPEC 184，d5b7200f0 退出已由上游解决的 logger 修复，f5953c330、bd250e3de 处理桥接持有。 JJB 402569b6f 已在历史，复查 libbox/monitor.go、daemon 实例、平台订阅及 FFI 引用。§9 轻型重启实测保留。 20–50 轮重启、切网重叠、设备 sleep/wake、旧对象和 native 句柄归还。|M-14/16协同|
|P1|高|中|内存 · MEM-03/ARCH-05|020、106、549|**休眠分层与低功耗** LX route/reachability_lx.go:64–145 事件更新可达性、低频暂停感知检查，endpoint_idle_lx.go:43–154 逐级回收。 JJB route/reference.go:519–609、881、1034 有活动跟踪和重检。按协议区分闲置连接、暂停 socket、释放重链和保留描述符。 探测不误唤醒、活流不误关、触发合并、复用恢复首包及空闲 wake 频度。|后续|
|P1|高|中|内存 · MEM-03/ARCH-05|110、1373|**MASQUE** 按需恢复和休眠阶段 LX f2751f14e、1c5aaa76e、2dbdd1381，idle_lx.go:129–175 保护等待者，首次请求唤醒，等待期间有界。 JJB protocol/masque/client.go:734–768、transport/masque/client.go:738、833 有 OnDemand 和 owner 快照。按实际业务需求排空，保留旧代补偿。 TestWaitReadyIgnoresTheErrorOfAReplacedGeneration、暂停与首拨并发、过期、空队列、错误后下一次业务。|M-15协同|
|P1|高|中|内存 · MEM-05|186、933|**半关闭后的存活判据** LX 5312fea76、cd4ae8ed4、7e0bc31 以剩余方向活动计时，splice 另处理切断。 JJB route/conn_halfclose.go:312、433 采用明确终态和 keepalive。先整合 M-02 真实退出判据，长等待是否允许主动截断需产品决定。 双向 FIN、缓慢响应、长时间健康等待、对端断开、真实 timeout 和 copy permit 归还。|M-02协同|
|P1|高|中|内存 · ARCH-06/ARCH-05|C-06、097|**存量预算与在建预算衔接** LX build_budget_lx.go:94–197 先计算存量与正在构建，再按引用和活动排序，等待者按变更唤醒。 JJB adapter/outbound/reclaim.go:779–890 已有 C-06，重型单位上限与实际许可分开。将 build reservation 计入同一库存，避免复制全局预算器。 TestAUnitCapCountsInUseExpansions、TestAPerUnitCapEvictsTheHeavyUnitInsideTheGlobalBudget、等待和失败后的总量守恒。|后续|
|P1|高|中|内存 · ARCH-06/MEM-04|148、201|**压力决策与实际回收闭环** LX 9419bace3、b53fc8f73 修正 resetDue 的 runtime 限额条件，runtime_limit_lx.go:36–96。 JJB service/oomkiller/timer.go、memory_director.go:256–283 负责策略与许可。常态闲置由 owner 回收，区分下一次采样与旧回执。 同负载检查无收益重复回收、旧采样、压力解除、native 和 Go footprint 分列，设备补证。|M-08/16协同|
|P1|高|中|引用 · JJB-ARCH-11|019、168、187|**探测合并、取消与选择证据** LX 4e1e6e3e7、99894e209、098dc73d1 对 run、信号和重检分开，urltest_runs_lx.go:99–110 连接调用方与组生命周期。 JJB common/urltest/coordinator.go:47、72 有 2 个 round 与 4 个等待名额，protocol/group/urltest.go:470 负责关闭。按目标和代次验证去重与公平。 首位请求取消、组删除、切换中旧结果、并发探测和正常业务首拨不互相阻塞。|后续|
|P1|高|中|内存 · JJB-ARCH-07|201、1383|**数据库永久失效后的队列归还** LX b7f2fa1b6，lost_database_lx.go:12 处理已失去数据库的延迟写。 JJB experimental/cachefile/cache.go:342–359 重开失败可令 DB 为 nil，pending.go:113–140 保留写入。区分可恢复失败和永久终态，持久性承诺要可见。 现有三条 FakeIP 暂时失败正控。补重开失败、关闭、稳定重试上限、旧映射不丢。|M-09协同|
|P1|高|中|构建 · ARCH-07/ARCH-08|155、190、PT-01|**补丁退休与版本回归** LX SPEC 064、157、161、179 的撤销、恢复与上游替代。 JJB PT-01 保留同义修复的使用者、唯一 owner 与重开条件。按后继行为裁决，保留正负控，同名 patch 不重复计费。 候选去掉补丁后原反例仍通过，回退能恢复旧行为。|保留治理|
|P1|高|中|设备 · FIX-08|1336、175|**Tailscale** 恢复与状态切换 LX 150d79f84、f31f6f36c、7845a64a4 保护历史状态并串行处理切换。 JJB protocol/tailscale/endpoint.go:335、393、459 使用现有 backend 和 state watcher。先按配置恢复和二次启动核对，再迁新后端。 旧状态、不可读状态、重启、同一时刻切换、失败保留原数据。|后续|
|P1|高|中|启动 · FIX-10|198、1344、1358|**工具入口与** endpoint 就绪 LX 57f6814cb、e03a604f2、744fa75f6 为直连及嵌套 endpoint 提供就绪等待。 JJB CLI 与 daemon 路径独立，先查工具的实际注册和 Box.PreStart 使用者。只为实际消费端补等待，避免提前建立无用会话。 依赖链、失败、取消、工具退出不留 owner，正常服务启动不受影响。|后续|
|P1|高|中|TUN · FIX-10|052、1377|**Go** stack 拨号等待 LX a5ab1a9b4 约束共享栈 TCP connect，1946f8caf 处理平台超时的健康归因。 JJB transport/device/deferred.go:494 DialContext，分别检查 WG、MASQUE、Tailscale 实际调用者，caller 期限优先。 无响应、主动取消、初始设备创建、超时不错误污染组健康和许可归还。|M-12协同|
|P1|高|高|HTTP · LXPORT-05|1373、1360、110|**CONNECT-IP** 数据面适配 上游 adb18143aa 到 93ac25d89 引入 endpoint，LX SPEC 110 接上游入口。 JJB 自有 CONNECT-IP 负责数据面，先在 option/masque.go 和 transport/masque/client.go 对齐配置、连接状态和重启契约，保留本地数据路径。 验旧配置、首包、切网后双向流量、MTU 边界、旧会话排空和资源归还。|M-15协同|
|P1|高|高|JJB-ARCH-03 路由|§4|6231b40d7、1a55e9ed2 将嵌套组展开及连接附着推到路由侧。JJB PATH-01/02，box.go:1516–1618、common/physicalpath/physicalpath.go。沿物理跳数核实际承载，保留控制节点选择。用双菱形、同 tag 换代与中断测试。|跨项验收|
|P1|高|中|JJB-ARCH-04 双栈|§4|SPEC 155 的 endpoint、dns_server_address 与网络更新。JJB D1–D6、D9，route/network_environment.go、common/dialer/admission.go。保持同次拨号事实一致，A/AAAA 增量抵达与网络切换分别验。|跨项验收|
|P1|高|高|JJB-ARCH-05 DNS|§4|SPEC 157、1208f08ec 并发写与单查询超时。JJB D01/D02，dns/transport/multiplexer.go、dns/cache_budget.go。区分查询完成、共享连接退役和缓存提交。M-03 见 §6。|跨项验收|
|P1|高|高|JJB-ARCH-06 复用|§4|SPEC 020、097 可达性与构建预算。JJB R01–06，route/reference.go:1228、adapter/outbound/reclaim.go。保留实际 holder 与资源枚举，首次构建限额按 owner 单独核。|跨项验收|
|P1|高|中|JJB-ARCH-10 失败|§4|SPEC 195、199 把网络变化与真实拒绝拆开。JJB D6、P03，adapter/failure.go、transport/trusttunnel/failure_facts.go。本地限额和取消保持中性，按具体尝试和代次更新健康。|跨项验收|
|P1|高|中|JJB-ARCH-11 低功耗|§4|SPEC 020、106 休眠和恢复。JJB P01–04、M01，box_idle_maintenance.go、route/traffic_activity.go。业务流、后台探测和必要恢复分别计时。复验无流时唤醒频次与首包。|跨项验收|
|P1|高|中|配置 · U-JiejieBox-bc8634055f39|1332|**option/ikev2.go** VPN/DERP 字段共用解析，先对照 option/masque.go 与 option/wireguard.go，复用现有选项类型。旧 JSON、默认值、序列化与客户端回读一致。|架构迁移|
|P1|高|高|引用 · U-JiejieBox-7562c17e64d3|1334|**option/endpoint.go** 参数引用选 peer/出口，先做现有 endpoint 的独立引用解析，旧 tag 继续有效，换组/换代时 lease 能释放。见引用专题。|架构迁移|
|P1|高|中|桥接 · U-JiejieBox-a4135950e7c0|1338|**daemon/started_service_taildrop.go** daemon/started_service_taildrop.go:169 已有拉取入口，核旧发送对象是否仍由客户端持有。端到端取消、部分失败和重复结束。|架构迁移|
|P1|高|中|引用 · U-JiejieBox-b990a4df05e0|1340|**adapter/inbound.go** 仅路由解析需与目的地址解析分离，核 common/dialer/destination_ownership.go、route/route.go 与 DNS 归属。按域名策略和真实拨号对照。|架构迁移|
|P1|高|中|HTTP · U-JiejieBox-ccff3057e3bf|1342|**common/httpclient/apple_transport_darwin.go** 连接轮换与活跃请求排空。common/httpclient/managed_transport.go:58–160 已有 epoch，先在单一池验证达到阈值后拒接新请求、旧 body 继续。|架构迁移|
|P1|高|高|设备 · U-JiejieBox-98228c11aa8b|1346|**protocol/bridge/backend_darwin.go** 运行中变更和 per-peer MTU 分开，transport/device/deferred.go:417 为配置入口。先验同代 mtu 更新及失败补偿。|架构迁移|
|P1|高|中|桥接 · U-JiejieBox-276c81fc936d|1352|**experimental/libbox/command_connections.go** experimental/libbox/command_connections.go:30 已有 Query，核筛选、排序、分页语义，旧客户端迁移与事件丢失恢复。|架构迁移|
|P1|高|高|桥接 · U-JiejieBox-ce1e4a5f7a6b|1357|**cmd/internal/build_libbox/main.go** JJB 28d3e157fc 已迁 sing-ffi，核生成器与消费 pin，先对照 Android/Apple 导出、对象归还及旧调用。|架构迁移|
|P1|高|中|配置 · U-JiejieBox-4f4244285cad|1359|**box.go** 统一 provider 解析入口，JJB 51f7296085 已收敛 Resolve。核 endpoint 引用、失效和重载，敏感细节略。|架构迁移|
|P1|高|高|QUIC · U-JiejieBox-65a820c80422|1363|**common/httpclient/http3_transport.go** packet codec、pacing、raw IO 分拆。先在现有 quic-go/sing-quic pin 证明 datagram 边界、地址、共享 socket 与 fallback。|架构迁移|
|P1|高|中|TUN · U-JiejieBox-52613a07555e|1365|**protocol/tun/inbound.go** IPv4/IPv6 redirect 集合独立，protocol/tun/inbound.go:1433 上下文，验证双栈与切网、同族地址更新。|架构迁移|
|P1|高|高|HTTP · U-JiejieBox-93ac25d89987|1373|**constant/proxy.go** JJB 已有 CONNECT-IP，核协议覆盖与 upstream 适配边界。LX SPEC 110 后续见 MASQUE 专题。|架构迁移|
|P1|高|中|TUN · U-JiejieBox-ea1d4fbac64c|1376|**cmd/internal/build_libbox/main.go** 退役 gVisor 已落实到产品标签，核依赖图剩余间接引用，保留无标签构建和设备路径验证。|架构迁移|
|P1|高|中|桥接 · U-JiejieBox-0797627d7770|1378|**按原事件核消费** AnyTLS 已独立消费，当前 73917437d02b，M-11 归还与期限为核销条件。以源码和消费者为准。|架构迁移|
|P1|高|高|TUN · U-JiejieBox-071056b98074|1379|**adapter/platform.go** Android auto redirect 与 1388、1421 同批，先核 prepare → Start → Close 和系统 VPN 路由，平台回归。|架构迁移|
|P1|高|中|DNS · U-JiejieBox-e996c9b79f6a|1381|**dns/transport/multiplexer.go** 多路复用 DNS 取消默认闲置期限，核 R6 lease 与最后持有者退出。M-03 已独立施工，先测慢 sibling 及过期连接复用。|架构迁移|
|P1|高|中|配置 · U-sing-36ef201ba833|1383|**按原事件核消费** sing filemanager 原子写，优先对照 common/configtx/commit.go 和 artifact/store.go。文件与目录持久化、失败回滚。|架构迁移|
|P1|高|中|桥接 · U-sing-box-for-android-fd67c7940014|1384|**按原事件核消费** Android Taildrop 对齐 1338，固定 ed0a2512。验证 Kotlin 取消、旧对象释放和双 ABI。|架构迁移|
|P1|高|高|TUN · U-sing-box-for-android-0eb128d49e3c|1388|**按原事件核消费** Android 平台端配合 1379，核实际调用和关闭清理，系统切换和权限拒绝需真机。|架构迁移|
|P1|高|中|桥接 · U-sing-box-for-apple-24d12dd8fb99|1390|**按原事件核消费** Apple Taildrop 对齐 1338，核 Swift 持有和取消，平台调用结束后释放句柄。|架构迁移|
|P1|高|中|QUIC · U-sing-shadowsocks2-1d569c228447|1399|**按原事件核消费** SS2 read waiter 按现有读链检查借用、批次释放、失败和回退，确认受益后再动子仓。|架构迁移|
|P1|高|高|TUN · U-sing-tun-2256bf013f07|1401|**tun_windows.go** Windows 批量读需原生 runner，对照单包、短批、错误、取消和关停，每包只交付一次。|架构迁移|
|P1|高|中|TUN · U-sing-tun-e295b5a60c34|1406|**flow.go** flow inspector 已有 JJB route/flow_tracker.go，核观测与决策分离、连接退出和无流量时成本。|架构迁移|
|P1|高|中|TUN · U-sing-tun-28190024d955|1408|**nfqueue_linux.go** 与 1365 同批，双栈 redirect 与 DNS 目的地更新分别验，不叠两套规则。|架构迁移|
|P1|高|中|TUN · U-sing-tun-e751de22016c|1409|**stack_go_udp.go** OpenUDPSession 与现有 NAT owner 对齐，创建失败、引用和超时后释放。|架构迁移|
|P1|高|高|TUN · U-sing-tun-e8a9baef8975|1411|**flow.go** routed port 与 endpoint 回程关联，检查双向路由、端口回收和失败补偿。|架构迁移|
|P1|高|中|TUN · U-sing-tun-fb5bc8d5d8c0|1415|**stack_go.go** 每目的地队列与 528 同批，核公平性、队列上限、旧队列回收及批量归还。|架构迁移|
|P1|高|高|TUN · U-sing-tun-3e26f422b701|1419|**flow_dispatch.go** Go 栈已在 026a7fec929e，按实际消费者核差额。归入 1377，避免重复切换。|架构迁移|
|P1|高|中|TUN · U-sing-tun-344e17072104|1420|**flow_parse.go** IPv6 扩展头处理面，先查当前转发路径，验合法帧、分片、无效输入及资源释放。|架构迁移|
|P1|高|高|TUN · U-sing-tun-83f19e1fc8bd|1421|**nfqueue_linux.go** 与 1379、1388 共验，sing-tun native 和 Android 平台入口各有证据。|架构迁移|
|P1|高|高|构建 · U-sing-ffi-aebf69fa744d|1427|**按原事件核消费** sing-ffi overlay 与现有 cmd/internal/runtimeoverlay 并行对照，M-08 先核同工具链产物和 ABI。|架构迁移|
|P1|高|中|启动 · U-JiejieBox-f78d3958c630|417|**box.go** 关停超时应可见，JJB adapter/lifecycle.go:367、539 有 drain 和诊断，核 daemon→libbox 回执，不能把超时当完成。|架构迁移|
|P1|高|高|启动 · U-JiejieBox-7c0ea2163c98|438|**experimental/libbox/command_client.go** libbox stream 关闭和连接状态分拆，先查旧订阅归属与桥接终态，M-14 验重入和旧代释放。|架构迁移|
|P1|高|中|启动 · U-JiejieBox-cec24f173ab4|450|**experimental/libbox/command_client.go** 先订阅日志再启动服务，核日志订阅生命周期和未就绪的明确结果，覆盖失败后重启。|架构迁移|
|P1|高|中|启动 · U-JiejieBox-b12821dcbb08|511|**protocol/tailscale/endpoint.go** 按需空闲恢复，JJB route/reference.go:881 后仍由 owner 判定，核活流、旧判断、暂停中首笔。|架构迁移|
|P1|高|中|启动 · U-JiejieBox-f77dc951106b|513|**common/ipset/set.go** 规则集 mmap 和 invalid IP 各归 M-09，冷启动映射、解码失败和旧代释放验收。|架构迁移|
|P1|高|中|HTTP · U-JiejieBox-b4311f4d3bbd|514|**common/httpclient/helpers.go** H2/H3 代理连接处理按实际共享层核销，检查 fallback、旧连接与本地取消。|架构迁移|
|P1|高|高|TUN · U-JiejieBox-3c5858f695bb|519|**adapter/host.go** endpoint 本地流量转 TUN，adapter/host.go:23 与 transport/device/device.go:146 共同核路由与回程。|架构迁移|
|P1|高|中|启动 · U-JiejieBox-42566a5bf4b6|530|**protocol/masque/client.go** endpoint resume 与真实需求绑定，核首次业务、暂停和关闭重叠。|架构迁移|
|P1|高|中|启动 · U-JiejieBox-cd7b85f4f873|550|**按原事件核消费** 失去引用的 DNS/outbound 回收，在实际 pool 与 holder 归还后验旧代，和 549 合批。|架构迁移|
|P1|高|中|配置 · U-JiejieBox-0504d723e184|587|**option/rule_action.go** 未知字段检查必须在构造前，路由与 DNS 旧输入兼容、结构错误回归。|架构迁移|
|P1|高|中|HTTP · U-JiejieBox-0a2101b864bd|589|**common/httpclient/apple_transport_darwin.go** 共享 client 简化先核退役、fallback 和 H3 owner，保留能检出错误的生产入口测试。|架构迁移|
|P1|高|中|启动 · U-JiejieBox-a364ff4794f0|839|**按原事件核消费** 管理器删除未实现热载入口，先核 daemon/started_service.go 的变更计划和旧配置回滚，再清无效 API。|架构迁移|
|P1|高|低|启动 · U-JiejieBox-69601481fd36|868|**按原事件核消费** 聚合错误过滤已实现，adapter/lifecycle.go:358、367，保留真实错误与取消混合的负控。|架构迁移|
|P1|高|高|启动 · U-sing-box-for-apple-ad7dbb8bbe6e|1004|**按原事件核消费** Apple NE 启动失败与停止归还，客户端桥接和 Go owner 共同验，M-14 真机。|架构迁移|
|P1|高|中|构建 · U-sing-ffi-a6fb7a20fba0|1262|**按原事件核消费** Apple 依赖链接及导出差异，核 ABI 产物与旧客户端，和 1389 同批。|架构迁移|
|P1|高|中|构建 · U-sing-ffi-f26973132cbc|1264|**按原事件核消费** Android CGO 参数实际生效，核 producer、双 ABI 和消费者。|架构迁移|
|P1|中|低|XHTTP · FIX-02/LXPORT-01|076|**满池新建与退避** LX 4f06f42cd 约束非空池扩容，保留健康连接借用。 JJB xmux.go:820–851 仅空池受限，breaker_test.go:133 证明健康复用。只对新建入口加约束，按实际负载决定。 复用不延迟、满载扩建不形成重试风暴、成功解除退避、取消可退出。|后续|
|P1|中|中|XHTTP · FIX-02/LXPORT-01|141|**关闭对下载和上传的不同影响** LX 348168066、7bd70c7d1、258a6d620、dbf9fa1ff，普通关闭释放堵塞读，上传有短宽限和动态排空预算。 JJB conn.go:2030、2082 固定 3 秒排空。先分开下载读、停写和尾部上传，再评价 200 ms 宽限以及最长期限。 无待发立即结束、慢链、失败 post、并发关闭、待发及 backing 归零，保留旧预算。|后续|
|P1|中|中|设备 · FIX-08|178、179|**Tailscale** UDP 寿命与关闭 LX 5c3fb11c9→3c376d02f，UDP 超时改归上游设备，旧 gVisor 补丁退出。 JJB endpoint.go:292、1027 已接 canceler，切后端时避免双定时器。 验真实 UDP idle、旧连接活流、重载、队列排空及关停。|已有机制|
|P1|中|中|HTTP · FIX-07|196、197|**传输几何与路径宽度** LX da66c1586→03f4e1662→272dff826 收敛 H3 MTU，移除路径探测，改用分段约束。 JJB protocol/masque/client.go:141 有外层尺寸，禁止直接复制单一数值。按包头、路径 MTU、内层 IP 和承载能力核算。 IPv4/IPv6、窄路径、不同封装、H2 回退和严格几何失败。|M-15协同|
|P1|中|中|内存 · MEM-08|191、1382|**临时拒绝状态有界** LX e8de54f0a，route/udp_refusal_lx.go:24–46 限时限量状态。 JJB route/route.go:502 有规则裁决，先核同一状态的有效期、网络代次与旧配置清理，敏感细节略。 按正常规则回归、容量淘汰、过期、重载和非目标流量验证。|M-13协同|
|P1|中|高|桥接 · U-JiejieBox-35336d80234a|1345|**adapter/vpn.go** VPN 统一状态投影，按实际客户端和已支持协议迁移。新认证细节略。检查旧字段、空值、旧版本响应。|架构迁移|
|P1|中|高|桥接 · U-JiejieBox-14d9325d52e4|1351|**experimental/libbox/command_client_desktop.go** Windows 服务实例归属，按现有命令入口验多用户隔离、退出、重启与回收，涉及 Windows 实机。|架构迁移|
|P1|中|中|HTTP · U-JiejieBox-1e4e09266484|1360|**option/masque.go** MASQUE 既有 client 配置路径，按 option/masque.go 验默认、旧值与新配置冲突。新增能力另议。|架构迁移|
|P1|中|中|DNS · U-JiejieBox-012bf35a2522|1371|**adapter/dns.go** DNS 服务器地址和搜索域参与匹配，先查实际网络事实提供者和缓存代次，匹配与重载独立验。|架构迁移|
|P1|中|中|DNS · U-JiejieBox-5a7162f03f1c|1382|**adapter/dns.go** 反向映射来源变化，核 DNS 目标身份与旧缓存，保留明确来源，敏感细节略。|架构迁移|
|P1|中|中|桥接 · U-sing-box-for-android-ed6c70002f02|1386|**按原事件核消费** Android 状态投影与 1345 同批，验证旧版本字段和无活动会话。|架构迁移|
|P1|中|中|构建 · U-sing-box-for-apple-c2e0a4ca3884|1389|**按原事件核消费** Apple 链接依赖调整在 b6781677 上核实际产物，独立链接、符号与运行启动验证。|架构迁移|
|P1|中|中|桥接 · U-sing-box-for-apple-5c8d87680b36|1392|**按原事件核消费** Apple 状态投影与 1345 同批，旧客户端字段和订阅退出。|架构迁移|
|P1|中|中|TUN · U-sing-tun-7f6d0e3c94a1|1402|**udp_egress.go** UDP 出口成员变化，跟踪旧成员停止、地址迁移和回收，先验证已接线。|架构迁移|
|P1|中|高|TUN · U-sing-tun-a54af6f629b7|1404|**stack_go.go** 直接帧设备入口，按真实读写所有权与回退路径复验，缺设备时先验内存链。|架构迁移|
|P1|中|高|TUN · U-sing-tun-0a819af252ad|1417|**flow_dispatch.go** 用户态 API 和 qdisc 按设备分拆。先验队列上限、丢弃和公平性。|架构迁移|
|P1|中|高|QUIC · U-sing-vmess-5c5b8b6b1e07|1423|**按原事件核消费** Vision 双向 splice 对照 M-02、M-07。先建立读写同时完成、半关闭及回退矩阵。|架构迁移|
|P1|中|中|桥接 · U-sing-usbip-546702904739|1429|**按原事件核消费** USBIP 回调与设备归属，先核生产调用，避免锁内外部回调，关停和重新连接并发复验。|架构迁移|
|P1|中|高|TUN · U-JiejieBox-3b5ae7770963|533|**adapter/network.go** bridge 与自动重定向配对，核 Linux Android 的转发与双栈回程。|架构迁移|
|P1|中|中|构建 · U-sing-ffi-07e678da85d2|1263|**按原事件核消费** Xcode 多模块 map 冲突按实际包组合验证。|架构迁移|
|P2|中|低|DNS · FIX-04|033|**DNS** 组成员发布 LX f01f133bf 在锁内发布成员。 JJB dns/transport/group/group.go:230–277 已在锁内更新。确认消费者读侧与重载一致，优先核销。 并发更新、退出、选举和旧组引用。|已有机制|
|P2|中|低|桥接 · FIX-09|016、1352|**连接批次汇总并发** LX 773d96778 恢复 accumulator 的同步。 JJB experimental/libbox/command_connections.go:16、30 已锁住更新与 Query，检查其他读取者。 订阅、查询、快照和重载的 race。|已有机制|
|P2|中|低|配置 · FIX-10|170|**STUN** 暖路径响应预算 LX 26a7dd7d3 约束首次 RTO 为 1 秒。 JJB common/stun/stun.go:336–366、457 按 RTT 计算并指数退避，先对照总耗时与实际消费者。 丢包、延迟和正常暖链的诊断结果及等待上限。|先复现|
|P2|中|低|配置 · FIX-10|200|**SOCKS** 能力与配置声明 LX 87992e40f→f03b9831d 明确不同版本的协议能力。 JJB protocol/socks/outbound.go:119–165、202 现按配置构造，核实际支持能力和 PhysicalPath 结果。 默认值、显式配置、旧配置兼容和运行期能力。|后续|
|P2|中|低|配置 · FIX-10|185|**OpenVPN** 文本换行 LX 4713e2792、323ce3f75 统一内联文本连接。 JJB protocol/openvpn/endpoint.go:156–165 直接 Join。先核子仓是否已处理，敏感材料略。 LF、CRLF、文件路径与内联解析一致。|先复现|
|P2|中|低|内存 · MEM-04|039|**诊断记录归档上限** LX bdce23450 统一自动归档和报告的保留上限。 JJB experimental/libbox/oom_report.go、daemon/power_report_wiring.go 分别核实际输出与预算。保留故障现场。 长时运行、存储上限、写失败、关闭期间最后一份回执。|后续|
|P2|中|低|引用 · JJB-ARCH-10|194、168|**手工探测与健康状态隔离** LX SPEC 194 的生命周期上下文与 SPEC 019 的共享探测。 JJB experimental/clashapi/proxies.go:553–590 已接 server ctx 与请求取消，手工结果只影响 display history。 既有两项 Clash delay 正控及旧代事件隔离。|已有机制|
|P2|中|低|TT · FIX-03/LXPORT-02|134|**UDP** 关联容量和快速失败 LX 78ed00a64 对 UDP flow 限量。 JJB service_udp_limit.go:42–61 已有每流 256、服务 8192、4/32 MiB 双预算。保留本地范围。 满载下活动流继续通行、关联退出和计数归零。|已有机制|
|P2|中|低|XHTTP · FIX-02/LXPORT-01|050|**期限先于响应到达** LX b9bc36c7f 把过期期限作为终态。 JJB conn.go:1063、1087 已补期限路径，普通 Close 见独立红例。 TestRound26LateBodyAfterExpiredDeadlineReleasesOnce 三种模式均有正控。|已有机制|
|P2|中|中|TUN · FIX-10|173、1421|**平台恢复日志与实际恢复** LX 52a969e2c、sing-tun 0e4e315 区分自有设备与异常退出。 JJB 按 Linux auto-redirect 实际消费者验证，日志记录与平台状态恢复分开。 namespace、正常退出、异常重启与设备差额。|M-12协同|
|P2|中|中|设备 · FIX-08|181、1338|**Taildrop** 会话与文件关联 LX 7845a64a4、sing-tailscale 49660a4 按文件寿命维护发送者身份。 JJB daemon/started_service_taildrop.go:169 与客户端消费联合核旧记录及删除。 删除、失败、中断、重新创建和重复订阅。|M-14协同|
|P2|中|中|桥接 · ARCH-07|182、206、208|**daemon** 工具与配置兼容 LX SPEC 182 统一停止预算，13cb052cb 废弃选项降级为警告，Windows 入口单列。 JJB 独立 daemon 服务路径，核实际宿主和产品消费，复用超时回执与配置兼容原则。 服务暂停、取消、重启、旧配置和错误反馈。|后续|
|P2|中|中|配置 · ARCH-07|155、049、1427|**构建选项和独立补丁边界** LX 以 build tags、独立文件、明确注释追踪差异，版本 pin 与 gitlink 联合核。 JJB 保留版本化 replace、锁文件与 tag_golden_test，先抽离高冲突接口的兼容胶水。 默认/精简档、Windows/Apple/Android、FFI 产物同源和旧客户端。|M-08协同|
|P2|中|中|引用 · JJB-ARCH-03|165、073、1340|**代理链物理路径与控制路径** LX 23fa52b7a 让 detour 沿实际 hop 表达，f06caca43 修正并发位置切换。 JJB common/physicalpath/physicalpath.go、box.go:1598 已分控制与实际路径，按现有消费核对。 双菱形、同名替换、跨组切换、当前引用与路径解释一致。|后续|
|P2|中|中|引用 · JJB-ARCH-10|187、019|**探测能力和失败事实** LX 7e359054c 按节点承载能力处理探测，避免将无可测能力判为远端失败。 JJB common/urltest/measure.go、adapter/failure.go、route/candidate_admission.go 已区分本地准入与探测。 无 TCP、暂停、排队、取消、失败与真实健康状态分开。|后续|
|P2|中|中|HTTP · FIX-07|204、1373|**临时建立与正式路径分离** LX SPEC 204 多次修正切换、超时和旧路径状态复用，10e971e68 为后继。 JJB 只借鉴独立连接身份、退出和尺寸判断，新增跳板能力另议。 临时过程失败、正式路径未发布、旧结果和误归因。|后续|
|P2|中|中|配置 · U-JiejieBox-b5fa3376be52|1333|**experimental/deprecated/constants.go** WG peer 旧字段兼容。先查 option/wireguard.go 与旧配置样本。保留历史输入，双写时定义优先级，按旧配置回放验收。|升级收尾|
|P2|中|中|HTTP · U-JiejieBox-0f829e32fe64|1337|**common/badhttp/badhttp.go** 统一请求 authority 和连接目标的格式，保留客户端兼容，实际协议样本核对。敏感字段略。|升级收尾|
|P2|中|中|设备 · U-JiejieBox-702e76541d17|1344|**constant/dns.go** SSTP 已有 protocol/sstp 与标签，核配置和注册差额，独立检查端点启动/关闭，新增角色另议。|升级收尾|
|P2|中|中|HTTP · U-JiejieBox-0fef74b06fc0|1349|**protocol/naive/inbound.go** 移除旧升级入口前盘点 H2 客户端与服务端，旧连接握手、普通 H2 和失败退出分别测。|升级收尾|
|P2|中|高|桥接 · U-JiejieBox-02ddc1a49b9b|1353|**daemon/started_service.go** Windows libbox 与现有服务桥接边界，先建 ABI 对照，实机服务启动、重载与关闭。|升级收尾|
|P2|中|低|桥接 · U-JiejieBox-3d7d70e76279|1355|**daemon/started_service.pb.go** daemon/started_service_usbip.go 先核只读状态与运行对象，旧客户端兼容后再补展示。|升级收尾|
|P2|中|中|设备 · U-JiejieBox-a236f2c5bce3|1358|**cmd/internal/build_libbox/main.go** IKEv2 已有 with_ikev2，核入口与 DNS owner，空配置、关闭和切网验证，新增协议能力另议。|升级收尾|
|P2|中|低|配置 · U-JiejieBox-28b84435e14b|1364|**experimental/deprecated/constants.go** 数值 fallback_delay 兼容迁移，先核 schema 和旧客户端发出的 JSON，验证空值、零值、时长等价。|升级收尾|
|P2|中|中|TUN · U-JiejieBox-0c6b29bb955a|1366|**experimental/libbox/redirect.go** 旧 mark 选项清理须先核客户端配置写入及历史版本，兼容过渡后才删除。|升级收尾|
|P2|中|低|TUN · U-JiejieBox-e19fce5d7dfe|1367|**common/listener/listener_udp.go** listener 接口清理，查引用和外部实现，按平台构建和 UDP 入口负控裁定。|升级收尾|
|P2|中|低|HTTP · U-JiejieBox-978dd58b1d18|1368|**transport/http/server.go** HTTP/1 错误呈现，先查 server_conn.go 现有响应，保持错误状态和关闭一致。|升级收尾|
|P2|中|低|DNS · U-JiejieBox-4dac486d58f9|1369|**dns/transport/exchange_strategy.go** 删除旧搜索扩展前核 DHCP/local 路径和 search domain 用户可见行为，旧配置回放。|升级收尾|
|P2|中|低|TUN · U-sing-box-for-apple-ea75ec314c7d|1394|**按原事件核消费** Apple 平台 stub 限定能力，目标为不支持时明确退出，避免声明已接线。|升级收尾|
|P2|中|中|桥接 · U-sing-box-for-windows-c372b0500bd7|1396|**按原事件核消费** Windows Taildrop 与 1338 联动，先确认 5641cb20 是否实际消费，未消费则保持观察。|升级收尾|
|P2|中|中|TUN · U-sing-tun-68cf47736fca|1405|**flow_dns.go** 辅助函数按消费者提取，邻居刷新与包归还先做真实入口回归。|升级收尾|
|P2|中|低|TUN · U-sing-tun-482d59c0e749|1414|**redirect.go** mark 默认值与 1366 同批，应用显式值与缺省值的兼容测试。|升级收尾|
|P2|中|低|QUIC · U-sing-vmess-561306bba469|1422|**按原事件核消费** Vision 关闭状态简化，先核 1cd23119eab9 及 M-07。重复关闭、终态缓存和尾字节不退化。|升级收尾|
|P2|中|中|设备 · U-sing-ikev2-9048c43ef92e|1428|**按原事件核消费** IKEv2 peer 验证兼容性，先核固定依赖和真实配置，失败边界与旧行为独立验证。|升级收尾|
|P2|中|低|HTTP · U-ws-df1f386010e6|1430|**按原事件核消费** WS 自定义 Host 仅按现有消费核兼容，新增配置待产品决定，M-07 终态测试保留。|升级收尾|
|P2|低|高|桥接 · U-JiejieBox-8738ec7b769c|1350|**cmd/internal/update_windows_version/main.go** Windows 客户端替换牵涉交付和升级链，先核现有 Desktop 消费与服务 ABI，独立产品决定。|升级收尾|
|P2|低|低|构建 · U-JiejieBox-404d5d746671|1380|**按原事件核消费** 发布渠道清理，核实际发布 workflow 和现有 artifact 消费，按仓库策略决定。|升级收尾|
|P2|低|中|构建 · U-sing-box-for-desktop-b2f513a74965|1395|**按原事件核消费** Desktop 15ba7327，Electron 版本和 32 位支持分开决策，旧安装包升级和产物核验。|升级收尾|
|P2|低|中|桥接 · U-sing-box-for-windows-786be70053d7|1398|**按原事件核消费** Windows 状态模型跟随 1345，先核实际服务与构建入口。|升级收尾|
|P2|低|中|TUN · U-sing-tun-399e602e5448|1400|**stack.go** loopback 转发为独立选项，先证既有消费者与默认值，产品决定后开。|升级收尾|
|P2|低|低|配置 · U-bbolt-ea5cb2fe9f0a|1424|**按原事件核消费** bbolt stats 清理，先查磁盘缓存及诊断调用，旧数据库与工具可用才迁。|升级收尾|
|P2|低|低|配置 · U-bbolt-ed5b782118c8|1425|**按原事件核消费** bbolt 死代码清理，先核 Go 模块版本与外部 API，保持持久格式。|升级收尾|
|P2|低|低|构建 · U-bbolt-1334ba193c41|1426|**按原事件核消费** bbolt 检查工具仅作维护参考，随 1425 一起核，单独施工收益小。|升级收尾|
|P3|低|高|产品 · LXPORT-04|086、122|**既有** TLS 兼容与资源释放 LX uTLS 5b1d579、SPEC 122。敏感实现略。 JJB 31716ab072、c6684e030883 已有状态释放路径，按既有兼容和真实消费复核。 核已有连接资源释放、客户端稳定性与旧连接可用。|已有机制|
|P3|低|高|产品 · LXPORT-06|139、203、209|**LX** 扩展与维护边界 新诊断接口、协议扩展和外部工具不属于当前升级的必要条件。 JJB 对已有 API、消费者及迁移的依赖单独核对。敏感内容略。 出现明确消费需求及旧协议的独立失败再开。|产品另议|
|P3|低|低|另议 · U-JiejieBox-744473e94642|1331|新端点与 DNS 需要新增产品入口。现有注册与 DNS 依赖图可独立演进。include/registry.go，产品批准且 schema 有消费方才开。|产品另议|
|P3|低|高|另议 · U-JiejieBox-c6d0ea443ad6|1339|产品边界，敏感内容略。|产品另议|
|P3|低|中|另议 · U-JiejieBox-41c6b9cfc73b|1341|新识别能力单列。既有协议的包归还和解析失败另归 M-13。|产品另议|
|P3|低|中|另议 · U-JiejieBox-af6578382cd5|1347|新策略项，旧网络观测沿用 route/network_environment.go。外部需求明确后再接。|产品另议|
|P3|低|高|另议 · U-JiejieBox-7382be7bacce|1348|产品边界，敏感内容略。|产品另议|
|P3|低|高|另议 · U-JiejieBox-1d88c4072e44|1354|产品边界，敏感内容略。|产品另议|
|P3|低|中|另议 · U-JiejieBox-bd08b6903f75|1356|多语言扩容属于产品决策。本轮只核旧文案兼容。|产品另议|
|P3|低|高|另议 · U-JiejieBox-4db4ea92d6c5|1362|产品边界，敏感内容略。|产品另议|
|P3|低|中|另议 · U-JiejieBox-d1979042cc90|1372|产品边界，敏感内容略。|产品另议|
|P3|低|高|另议 · U-JiejieBox-0dc59c0753e6|1375|新协议扩张，既有 Tailscale 修复独立处理。|产品另议|
|P3|低|高|另议 · U-sing-box-for-android-b657ac31e3df|1385|产品边界，敏感内容略。|产品另议|
|P3|低|高|另议 · U-sing-box-for-android-4faf036ed802|1387|产品边界，敏感内容略。|产品另议|
|P3|低|高|另议 · U-sing-box-for-apple-68de93706c07|1391|产品边界，敏感内容略。|产品另议|
|P3|低|高|另议 · U-sing-box-for-apple-e392d9b6e8eb|1393|产品边界，敏感内容略。|产品另议|
|P3|低|高|另议 · U-sing-box-for-windows-05dbaa61f597|1397|产品边界，敏感内容略。|产品另议|
|P3|低|高|另议 · U-sing-tun-760ec63559bb|1407|UDP multicast 新转发需求单列，既有单播功能分别验。|产品另议|
