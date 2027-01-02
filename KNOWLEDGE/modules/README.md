# 模块地图 —— 哪个任务该读哪个文件（Module map — which file to read for which task）

## v0.1.75 Lite 当前构建能力

[正式 Lite 档位、registry 与验证](lite-build-profile-0175.md) · [实际发布范围](../releases/v0.1.75.md) · [低内存 A/B](../reports/low-memory-ab-20270102/README.md)。历史协议模块保留其源码与旧版机制，但默认现行产物按 Lite 能力表判断。

## v0.1.74 当前会话级保护 hotfix

[启动授权简化、Provider 生命周期、旧 stop/cancel 隔离与通知](ios-memory-fuse-session-0174.md) · [版本范围与正式验证](../releases/v0.1.74.md)。0.1.73 Go 硬熔断及回收机制继续沿用。

## v0.1.73 iOS 硬熔断与回收治理

[内存熔断、回收权限、App/Extension 恢复与通知](ios-memory-fuse-0173.md) · [版本范围与发布后缺陷](../releases/v0.1.73.md) · [发布事实](ci-release.md)。

## v0.1.71–v0.1.72 机制入口

[连接生命周期、DNS、HTTP、重型端点与依赖融合](../releases/v0.1.71.md) · [Apple 平台能力、规则快照及同步 FFI 生命周期](../reports/2027-01-01-ios-memory-ffi.md) · [0.1.72 MASQUE 队列与发布范围](../releases/v0.1.72.md)。

## v0.1.70 正式发布专题（`0c4deb5a138c`）

[采样与诊断机制](power-report-diagnostics-0170.md)覆盖 Apple Libbox 默认堆采样、iOS 常规轮询与紧急复测、异步诊断、短时历史、快照和归档缺口。回收权限沿用[上一版策略](memory-reclaim-closed-loop-0169.md)。[版本页](../releases/v0.1.70.md) · [发布事实](ci-release.md)

## v0.1.69 正式发布专题（`959b88c72ecb`）

[内存回收闭环](memory-reclaim-closed-loop-0169.md)说明最终发布的 Director ordinary 权责、26 MiB/23 MiB 例外、实测触发授权、Armed DNS/TUN 权限与有界续作、P1 pending 证据、DNS 量子、TUN 生命周期、Flow/carrier 与引用图；[Power Report 与内存诊断](power-report-diagnostics-0169.md)说明加性事件、资源快照、容量续段、危急降级、残稿读写和 iPhone TestFlight/自签默认开启。正式发布范围见 [v0.1.69](../releases/v0.1.69.md) 和 [ci-release](ci-release.md)；host 残余成本、无设备收益证明、iPhone TF 已上传但 ASC/测试组未读等边界仍保留。仍适用于其固定版本的历史入口：[v0.1.68 链式代理与内存](chain-and-memory-0168.md)、[移动生命周期](power-mobile-lifecycle.md)、[子仓库](child-repositories.md)、[CI 发布](ci-release.md)。

## v0.1.68 机制入口

[链式代理与内存回收](chain-and-memory-0168.md) 说明 UDP 关联的节点租约、订阅局部失败恢复、内存调度、移动端缓冲区与普通 Box 的空闲整理。[版本差异](../releases/v0.1.68.md) · [发布事实](ci-release.md)

## 2026-12-21 P3-TUN 施工快照（`605d24e228`；历史模块章节）

> 这一节的固定目标是当时 `testing` 候选 `605d24e228`，不是当前发布。最新公开版与现行入口先看 [知识索引](../INDEX.md) 的最新发布段、[ci-release.md](ci-release.md) 顶部与 [Release 构建指引](../../docs/RELEASE-WINDOWS.md)。下文保留的是那轮施工的模块落点，不用它判断当前 pin 或发布状态。

| 如果你正在修改…… | 阅读 |
|---|---|
| 逐数据报目的地、OPEN-26、FakeIP 回程归属、outbound 对象链授权、waiter/batch 绕过 | [packet-destination-guard.md](packet-destination-guard.md)（主落点）；[DNS](dns-demand.md)、[路径选择](path-selection-validation.md)、[核心生命周期](core-lifecycle-runtime.md) |
| 经典协议审计：Trojan fallback、VMess/VLESS、Shadowsocks/Shadowsocks2、AWG trailers、sing-quic 协议语义 | [classic-protocol-audits.md](classic-protocol-audits.md) |
| MASQUE Round26 来源授权、ADDRESS_REQUEST、Capsule 状态、Windows 零长 UDP | [masque-connectip.md](masque-connectip.md) |
| TrustTunnel H3 reset/竞争判定、UDP payload 上限与头限制 | [trusttunnel-transport.md](trusttunnel-transport.md) |
| XHTTP Round26 过期读/上传轮换/session 熵/padding | [xhttp-client-transport.md](xhttp-client-transport.md) |
| Naive HTTP/2 options、masquerade、Cronet f05d Go-only | [naive-http-transport.md](naive-http-transport.md) |
| Mieru 旧 UDP 默认禁用、`allow_insecure_legacy_udp`、低层绕过范围 | [mieru.md](mieru.md) |
| Hysteria1/H2/TUIC fragment 预算与 TTL | [receive-budget-and-memory-gate.md](receive-budget-and-memory-gate.md) |
| 零长度 UDP waiter、guard copy/waiter/batch 所有权、XHTTP 池轮换 | [buffer-ownership.md](buffer-ownership.md) |
| 正式消费、维护分支、Cronet 四层身份 | [child-repositories.md](child-repositories.md) |
| 该历史候选的 CI/测试状态（不是当前发布事实） | [ci-release.md](ci-release.md) 当前入口/历史事实与 [报告 05](../reports/p3-tun-integration-2026-12-21/05-verification-and-ci-evidence.md) |
| 本会话 Debug 方法、时间线、证据与开放门禁 | [P3-TUN 报告目录](../reports/p3-tun-integration-2026-12-21/README.md) |

上述模块的固定目标均为 `testing` 候选 `605d24e228`；这里不替它补写最终发布身份。后续的正式发布、最终 CI 与 v0.1.67 版本页见 [ci-release](ci-release.md)、[版本索引](../releases/README.md) 与 [报告 06](../reports/p3-tun-integration-2026-12-21/06-open-items-and-release-gates.md)。更早的 0.1.45/0.1.64 模块章节同样保留为历史坐标。

## 0.1.45 专题模块与跨域接点

[协议扩展](protocols-0145.md)记录 TrustTunnel 与 AWG 的 fork 边界；[规则与组](rules-and-groups-0145.md)记录 match_only、hidden、URLTest、关键词编译匹配与产物发布。旧模块在其首页的 2026-11-13 专题段记录资源、DNS、生命周期、客户端与依赖的新增接点。所有专题段固定到 `3032ca5`，旧基线章节仍按各自固定版本读取。


## v0.1.39 新的所有权域（New ownership domains）

| 模块 | 主责与原模块的关系 |
| 要知道 2026-12-05~06 那批历史债务的口径、当时分布与未清缺口 | [`technical-debt.md`](technical-debt.md) |
| --- | --- |
| [resource-admission.md](resource-admission.md) | common/resourceguard、TLS/AnyTLS 准入、压力版本发布、许可与 OOM 账本；power/mobile 仍拥有其他生命周期和回收策略 |
| [apple-selfsign-loopback.md](apple-selfsign-loopback.md) | 签名授权、共享容器、短 command socket、覆盖→TUN→NE route；libbox-platform-contract 保留通用 ABI 责任 |
| [listener-security.md](listener-security.md) | 普通入站及 netx API/debug 的 MPTCP 默认值、显式 opt-in 与 Linux socket 测试 |
| [receive-budget-and-memory-gate.md](receive-budget-and-memory-gate.md) | 接收背压预算（`common/receivebudget`、`common/quicpolicy`、`dns/cache_budget`、`route/conn_growth_buffers`）与 `cmd/internal/memorystudy` 的回归门禁；resource-admission 仍拥有 `common/resourceguard` 的内部策略 |

固定目标与历史模块适用范围见 [增量校准](../CALIBRATION-2026-11-05.md)。这些领域的约束、测试环境和失败演进各自独立，因此单列模块，不将所有移动端内容塞进一份平台说明。

本表将常见任务映射到对应模块。按需阅读即可；各模块记录了相关源码位置、来源和证据范围。

## 任务 → 模块（Task → module）

| 如果你正在修改…… | 阅读 |
|---|---|
| 子仓库、客户端 gitlink、嵌套 dashboard 与 fork 依赖变更 | `child-repositories.md` |
| TUN、Mixed 系统代理和嗅探的数据路径及优化 | `data-path-optimization.md`、`sniff.md`；刷新流程见 `REFRESH.md` §18A |
| 端点本地流量、`JudgeHostFlow`、`HostPort` | `masque-connectip.md` |
| 发布源码冻结、源码锁定、Apple 单运行器 | `ci-release.md` |
| `experimental/boxdd/**` 中的任何内容、Windows 服务、每用户 worker、命名管道对端握手、对端/可执行文件认证、Authenticode 或签名者信任、更新路径 | `windows-daemon-security.md` |
| Box 启动/关闭顺序、`Scope`、资源清理、网络 epoch、空闲资源退役、`route/reference.go` | `core-lifecycle-runtime.md` |
| 启动期校验、`detour`、selector/urltest/loadbalance、`PhysicalPath`/`ControlPath`、故障转移、环 | `path-selection-validation.md` |
| DNS 路由/缓存、FakeIP、`domain_resolver`、DNS Demand、DNS 泄漏、网络切换期的 DNS | `dns-demand.md` |
| 未读 payload 预算、`receive_budget`、`quicpolicy`、iOS NE 的 QUIC 窗口 | `receive-budget-and-memory-gate.md` |
| `cmd/internal/memorystudy` 的预算与门禁、`base-construct-delta` 红了、`-gate` 怎么跑 | `receive-budget-and-memory-gate.md` |
| DNS 缓存的字节预算（`dns/cache_budget.go`）、增长预算的缓冲记账 | `receive-budget-and-memory-gate.md` |
| `adblock` DNS 规则动作 —— 用本地 NXDOMAIN 拦截广告域名，它为什么不是 `reject`/`predefined`，以及为什么不写入客户端负缓存 | `dns-adblock-action.md` |
| 任何嗅探器、peek/read、嗅探超时、分片 QUIC、嗅探→路由元数据 | `sniff.md` |
| MASQUE/CONNECT-IP、capsule、会话、DATAGRAM 批处理、地址/路由/DNS/PREF64、PTB | `masque-connectip.md` |
| 原生 Naive、HTTP CONNECT 代理、`transport/http`、`http_clients`、目标 ACL、填充/伪装 | `naive-http-transport.md` |
| XHTTP / SplitHTTP / XMUX / stream-one / packet-up —— 编写 VLESS XHTTP 节点、模式选择、连接复用 | `xhttp-client-transport.md` |
| Mieru 入站/出站、TCP/UDP 承载、按需启用的回退与网络重建 | `mieru.md` |
| Direct Offload / native bypass、`traffic_class`、`traffic_scheduler`、拨号调速器 | `data-path-optimization.md` |
| selector 或 urltest 组上的 `fast_path` —— 授权某个组的流尝试 Direct Fast Path，或拒绝该请求 | `fast-path-group-policy.md` |
| 出站 Provider 的订阅解析、缓存、热更新与 selector / URLTest 成员接入 | [outbound-provider.md](outbound-provider.md) |
| 任何零拷贝、内存分配、缓冲区池、批处理所有权、splice 问题 | `buffer-ownership.md` |
| 睡眠/唤醒/息屏/锁屏、内存裁剪、设备轴、`ReuseSuspect`、电源策略 | `power-mobile-lifecycle.md` |
| 某个 libbox 导出、`SetupOptions`、CommandServer API、ABI 版本、Apple/Android 标签集 | `libbox-platform-contract.md` |
| 构建标签、协议裁剪、发布档位、生成器、固定版本 | `build-pruning-release.md` |
| CI 门禁、工作流所有权、发布产物与溯源 | `ci-release.md` |
| MTU、包大小边界、缓冲区几何、低内存档位 | `mtu-and-geometry.md` |
| HTTP 客户端回退（H3→H2→HTTP/1.1）、Cordone、`Close` 后不得再开 TCP 腿 | `http-client-fallback.md` |
| TrustTunnel 会话/流槽位生命周期、截断与丢响应、代际排空 | `trusttunnel-transport.md` |

表中模块应与索引一起维护。如果路径失效，应检查知识库是否遗漏了相应更新。

## fork 自己的词汇，一览（The fork's own vocabulary, at a glance）

本项目保留上游的注册表、协议与构建档位，同时维护以下主要扩展：

- **启动期校验**：`common/physicalpath` 和 `common/routeflow` 报告能力警告，并在不拨号、不解析、不选择的前提下拒绝致命的结构性错误或无法满足的要求。
- **运行时协调**：`common/runtimecoord` 维护单调递增的网络 generation 和基于身份的重建租约；`common/power` 将平台状态转为睡眠、唤醒和连接复用策略。
- **流量优化**：`common/trafficsched` 和 `common/trafficclass` 管理上传调度与流量类别；**Direct Offload** 为可证明语义等价的直连流提供操作系统承载路径。
- **协议与传输**：`transport/masque` 实现 MASQUE/CONNECT-IP 数据面并区分内层解析器和引导解析器；Native Naive 入站支持 UoT、填充、伪装和预认证限制；`transport/http` 提供 HTTP/2 和 HTTP/3 传输。
- **客户端与发布**：构建管线覆盖 Apple 客户端源码解析及品牌身份、Android AAR/ABI 和 Windows 核心产物。独立的严格发布验收检查器会复核证据与字节，但发布路径不调用它；实际发布门禁及限制见 `ci-release.md`。

## fork 新增的包（Fork-created packages）

用 `git ls-tree` 比对 `e4b7e692` 与 `a267e99` 确认，这些确实是全新的：

| 包 | 规模（含测试的 Go 行数） | 模块 |
|---|---|---|
| `common/physicalpath` | 8,543 | `path-selection-validation.md` |
| `common/routeflow` | 340（无测试文件） | `path-selection-validation.md` |
| `common/runtimecoord` | 2,299 | `core-lifecycle-runtime.md` |
| `common/power` | 2,317 | `power-mobile-lifecycle.md` |
| `common/trafficsched` | 5,218 | `data-path-optimization.md` |
| `common/trafficclass` | 310 | `data-path-optimization.md` |
| `common/bufgeom` | 1,071 | `mtu-and-geometry.md`, `buffer-ownership.md` |
| `common/badh2` | 77 | `naive-http-transport.md` |
| `dns/transport/group` | 2,590 | `dns-demand.md` |
| `internal/memmetrics` | 877 | `power-mobile-lifecycle.md` |
| `transport/v2rayxhttp` | 7,181 | `xhttp-client-transport.md` |
| `protocol/vless/encryption` | 历史计数 1,771 | `xhttp-client-transport.md` —— 客户端加密边界 |
| `common/httpclient` | 20 个非测试文件、3,265 行：H3→H2 回退、cordoned、`Close` 收口与 H1 标记时限 | `http-client-fallback.md` |
| `transport/trusttunnel` | 20 个非测试文件、5,912 行：会话代际、流槽位、截断/丢响应的归还 | `trusttunnel-transport.md` |

## 大幅修改的包（Heavily modified packages）

| 路径 | 区间内新增文件数 | 模块 |
|---|---|---|
| `transport/http` | 共 90 个，fork 点处 20 个 | `naive-http-transport.md` |
| `transport/masque` | 共 57 个，fork 点处 7 个 | `masque-connectip.md` |
| `protocol/naive` | 共 31 个，fork 点处 4 个 | `naive-http-transport.md` |
| `protocol/masque` | 共 29 个，fork 点处 3 个 | `masque-connectip.md` |
| `route`、`adapter`、`dns` | 158 / 77 / 94 个提交 | 若干 |

MASQUE 与 Naive **不是 fork 的发明**：`MASQUE support` 由 `b83089ec`（即 "Add MASQUE support", 世界, 2026-09-21）
引入，而 `transport/http`/`protocol/naive` 在 `e4b7e692` 时就已存在。
fork 后续新增的内容按模块记录，并附有来源。

## 其他所有权与覆盖限制（Additional ownership and coverage limits）

### Windows 守护进程

`experimental/boxdd/**` 包含 55 个 `.go` 文件，其中 51 个不是测试文件，另有一个 `.proto`。它由 `windows-daemon-security.md` 负责，覆盖服务、worker、命名管道握手、可执行文件身份、签名者、Authenticode、安装和更新。

相关职责分别位于：`daemon/**` 的进程内核心 API 见 `libbox-platform-contract.md`；`cmd/internal/build_boxdd` 和打包流程见 `build-pruning-release.md`、`ci-release.md` §5；`clients/desktop/**` 则是独立仓库。客户端 ABI 文档不能替代守护进程授权模型的说明。

### 配置 schema

`docs/schema.json` 是受版本管理的生成产物，生成链为：选项结构体和 `option/schema.go` → `schema.Generate`（`cmd/sing-box/cmd_schema.go:36`）→ `make schema`（`Makefile:35-36`）。

历史上 schema 曾与 `User` 结构体不一致：产物声明 `Username`/`Password`，实际 JSON 键却是 `json:"username"` / `json:"password"`；当时 `fast_path` 则出现 83 次，并非这次漂移的位置。修复后，`cmd/sing-box/cmd_schema_artifact_test.go` 会比较生成结果和受跟踪文件，`verify.yml` 在相应标签下运行该测试。外部使用者包括 `docs/configuration/schema.md`、`docs/JIEJIE-SERVER.md` 和编辑器 schema URL，因此要验证生成产物本身。

复检命令：

```sh
go test -tags "$(cat release/DEFAULT_BUILD_TAGS_OTHERS)" -run TestTrackedSchemaMatchesTheGenerator ./cmd/sing-box
```

### 其他范围

| 领域 | 覆盖与限制 |
|---|---|
| `protocol/vless/encryption` | 客户端边界见 `xhttp-client-transport.md`；实际协议互通需要独立证据。部分 ABI 检查受 `//go:build !race` 限制。 |
| 各协议线格式 | shadowsocks、trojan、tuic、hysteria2 等主要沿用上游；fork 的特定补丁记在对应模块，不逐个复述完整协议。 |
| Apple、Android、Desktop 客户端 | 客户端是独立 Git 子模块，父仓库 gitlink 与本地检出状态需要分别检查。客户端范围和 Windows 符号链接限制见 `libbox-platform-contract.md`，子仓库变更见 `child-repositories.md`。 |
| Clash API / V2Ray API 内部实现 | 主要沿用上游；fork 的共存说明见 `build-pruning-release.md`。 |

## 如何判断一个模块是否仍然准确（How to decide whether a module is still accurate）

```sh
git log --oneline <baseline>..HEAD -- <paths the module cites>
```

结果为空，只说明这些路径在该区间内没有变化；它证明不了原始论断正确，也证明不了
固定版本依赖和跨模块行为没变。要针对该论断检查当前的源码与测试。
增量非空时，还要读该模块的 `AI cautions`，把发生变化的路径映射出来，
再决定是否依赖旧描述。

**行号只是建议，符号名才是定位器。** 信任一个 `file:line` 之前，
先重新解析它（用 `git grep -n` 找符号定义，不要搜旧行号）。
2026-10-31 的评审发现，有些表的行号已经整片漂移，
但每个符号名仍然有效 —— 符号仍是可靠的定位图，行号不是。
不要用统一的偏移量去“修正”行号：漂移随文件和插入点各不相同。

**不要**凭记忆或某份报告把旧标签抄进这条命令。标签属于
当前生产基线，记在 `BASELINE.md` 里，而且**会移动**；这里放一个过期的标签，
这项检查就变成了空操作，模块漂移时照样静默通过。（`v0.1.6` 与 `v0.1.9`
之间就是这样：命令里写的是 `v0.1.6`，基线那一行又说什么都没变，
于是没人重跑它。那一行和这条命令必须一起移动。）
