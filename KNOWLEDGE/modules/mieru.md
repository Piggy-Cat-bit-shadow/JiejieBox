# Mieru 协议集成（Mieru protocol integration）

## v0.1.66–v0.1.67 安全默认（P3-TUN Round26）

候选证据始于 `605d24e22869da6e3a89a828444c6bc05b3a5bc2`。已核对 v0.1.66
正式 tag（`1d02244078`）、v0.1.67 正式 tag（`da0687ff`）的源码和发布锁，
两版均消费 SDK fork pin `834596bf16f7`（`v3.39.1-0.20261220203228-834596bf16f7`）。
两版间 `option/mieru.go`、`protocol/mieru` 与 schema 无差异。
用户字段与迁移示例见 [扩展配置](../../docs/FORK-CONFIGURATION.md#mieru-tcp--udp-回退)。
正文下方「Round26 安全默认」段是机制主文；
本节记录候选边界与证据，**不是**新的安全 UDP 协议。证据：**VERIFIED_SOURCE** 最终树
`option/mieru.go` / `protocol/mieru/{config,inbound,outbound}.go` 与
[安全合同](../../docs/fork/mieru-udp-carrier-safety.zh.md)；作者/独立复核的红绿为
**VERIFIED_UNIT / VERIFIED_INTEGRATION**（外部台账），本知识提交未重跑。

- **默认行为**：旧 UDP carrier 默认禁用；`transport: "udp"` / `"both"` 以及含 UDP 的 fallback
  默认被拒绝（`validateUDPTransportAllowed`）。启用中的 fallback 才参与校验；关闭或省略回退后，备用传输不生效。
  `allow_insecure_legacy_udp` 为入站/出站根层的布尔字段，缺省为 `false`。只有使用旧 UDP 的出站与对应 UDP 入站都显式
  `allow_insecure_legacy_udp: true` 才可启用，并打 `INSECURE` 警告；TCP 无需新字段仍可用，并可经 UoT 承载目标 UDP 流量。
  低层 `NewPacketUnderlay` 直接调用绕过 Mux/product gating，**不属于**默认安全保证范围
  （`docs/fork/mieru-udp-carrier-safety.zh.md` 的 Scope boundary；`d0fb4c51` 文档补齐）。
- **原因与边界**：旧协议被证实 metadata 与 payload 复用同一 AEAD nonce（HIGH F1）；显式 opt-in
  路径的 `nonce+1` capability 只是实验性兼容，不是经认可的 purpose-separated subkey 安全 UDP
  修复。新的安全 UDP 协议尚未完成；不要把本项读成「Mieru 安全 UDP 已实现」。
- **证据范围**：默认 UDP 禁用/TCP E2E、mixed 仅 TCP、热更新新增 UDP 被拒、显式 opt-in 的
  capability gate 测试由作者/独立复核记录 PASS；不证明真实外部 mita 互通。完整 SDUI/fork
  修复列表（F2 RTO、F3 Karn 与遗留未修 ARQ 项）见报告 04；旧 `9259d249a060` 默认仍开放 UDP
  且存在 HIGH，**不是**可发布 pin。发布消费身份以 [v0.1.66](../releases/v0.1.66.md) 和 [v0.1.67](../releases/v0.1.67.md) 为准。

## 0.1.45 underlay 生命周期（2026-11-13 scoped delta）

固定源码目标：`3032ca5199dbd151be0b2cd006fba191b87cc1e8`。以下为本轮源码锚点与既有定向回归层级；设备、性能和发布结论另见验收索引。

Mieru SDK fork 在 underlay attach 与 close 间串行化状态，防止新 session 附着已退出承载；主仓在真实 socket 创建处准入，跨代结果由 owner 清理。当前 pin 以 go.mod 与 release/source-lock.json 为准。


## v0.1.39 依赖与测量边界（Current dependency and evidence）

v0.1.39 时的 SDK 基准为 **v3.39.0**，自 v0.1.37 纳入；修复持续单向上传的读 deadline 及相关空数据报/空闲 underlay 边界。下文集成机制的历史审阅目标与当时 SDK 应分别阅读。
[实现速度对照](../../docs/PERFORMANCE-COMPARISONS.md) 汇总官方客户端、Mihomo 与真实 mita 的正负结果；主要来自 v3.38.1，Mihomo 使用 v3.38.0，尚未在 v3.39.0 全矩阵重跑。1200B UoT 的 118.8/666.1 ns 是帧处理微基准，不是全协议 5.6 倍吞吐。
后续边界验收仍记录官方握手固定 10 s 等限制；见 [专项验收](../../docs/fork/mieru-masque-final-acceptance.md)。不要将错误归因改善写成取消延迟已消除。

**范围与证据。** 以下描述针对源码版本 `011f3fdcd99`。该版本的 `include/registry.go` 注册了
Mieru 入站和出站；`protocol/mieru` 将 `github.com/enfein/mieru/v3` SDK 接入 sing-box 的
路由和生命周期。协议及多路复用由 SDK 提供，适配层负责配置、listener、dialer 和资源管理。
这些源码只能说明集成方式，不能证明所有网络环境都可互通。校准时，本地运行了部分 fallback、
错误分类、配置和生命周期测试；具体范围见 `ACCEPTANCE.md`。

记录的上游祖先 `e4b7e692` 不包含 `protocol/mieru`。本项目在 `3f67490206d` 引入适配层，
又在 `e1efe4cafdc` 增加了需要显式开启的 fallback。Mieru SDK 是外部依赖，本项目新增的是
集成代码，而非协议本身。上游引用可能变化，扩大归因范围前应重新检查源码历史。

## 配置与数据路径（Configuration and data path）

`option/mieru.go` 与 `protocol/mieru/config.go` 描述 **Mieru underlay** 配置；省略 transport 时默认使用 TCP。
**Round26 安全默认：旧 Mieru UDP carrier 默认禁用，`transport: "udp"` / `"both"` 及包含 UDP 的 fallback 默认被拒绝；只有出站与入站都显式 `allow_insecure_legacy_udp: true` 才启用仍有已知密码学风险的旧协议（[安全合同](../../docs/fork/mieru-udp-carrier-safety.zh.md)）。默认安全隔离已完成，新的安全 UDP 协议尚未完成；保证仅覆盖产品配置与 SDK 的 `apis/client` / `apis/server` / `protocol.Mux` 入口，低层导出的 `NewPacketUnderlay` 直接调用绕过门控，见合同“适用范围边界”。** 主端口可以附带端口范围。密码与哈希后的密码二选一；
Mieru 的多路复用由 SDK 自身提供。省略 UDP MTU 时取
SDK 默认值；校验规则与确切范围在 `config.go` 中，不属于外层 TUN 的 MTU。

出站根据 sing-box 的 dialer 选项构建到代理服务器的 dialer，并接入 resolver；代理服务器的
连接路径与通过 Mieru 访问的目标需要分别考虑。TCP 目标通过 SDK 拨号，UDP 目标则通过 UoT
适配层使用 Mieru 流（`outbound.go`、`uot.go`、`packetconn.go`）。已连接的 UDP 流和逐数据报
指定目标的语义不一定相同，修改前应分别检查 `DialContext` 与 `ListenPacket`。

## 可选启用的 fallback（Opt-in fallback）

`fallback.enabled` 默认关闭。启用后，backup 必须显式使用另一种单一 underlay（TCP 或 UDP）；
以下配置都会被拒绝：primary 或 backup 为 `both`、两者 transport 相同、`no_wait` 握手。
backup 的 server 与 port 可以继承 primary；primary 只配置了端口范围时，必须给出显式的
backup 端口。凭据与其他协议设置由主备共享，不是第二个独立账号。`resolveFallbackOptions`
在构建运行时之前完成校验。

出站分别维护 primary 和 secondary SDK 运行时。偏好变化只影响 **新会话** 使用的 transport，不会因此关闭现有会话。首次冷却为 30 秒，恢复探测失败后冷却时间增长，最长五分钟；探测由需求触发，不会在后台轮询。

每个冷却窗口内只允许一个并发恢复探测，过期 generation 的报告会被丢弃。探测失败后会清除 `probing`，后续冷却结束后仍可再次探测，同一代次没有探测次数上限（`fallback.go:485-503`、`:528-538`）。

只有错误分类允许时，primary 才能重试 secondary 一次。目标端 SOCKS 拒绝、调用方取消和含义不明的 TCP EOF 都不足以证明 transport 不健康；端点地址准备失败则可能促使系统尝试另一个 backup 端点，但无需因此将 primary 网络路径标为损坏。UDP 的 SOCKS 响应 EOF 另有分类。详细分支与带类型的 socket 观测见 `fallback.go` 和 `dial_observation.go`；分类测试不能证明与外部对端互通。

## 生命周期与网络变更（Lifecycle and network change）

入站和出站分别向各自的 scope 注册清理函数，并在调用 `scope.Add` 前释放生命周期锁：
如果 scope 已开始关闭，清理函数可能立即在调用方同步执行。入站先启动 accept 循环，再注册
关闭函数；部分启动失败时会关闭桥接层创建的 listener。关闭入站时会取消相关工作、关闭其
listener 和已跟踪会话、停止 SDK，并在规定时限内等待 accept 循环和 handler（`inbound.go`）。
出现等待超时告警时，不能认为所有 handler 都已退出。

出站关闭后不再接受新的拨号，最多等待五秒让正在建立的连接完成，然后停止 SDK 运行时。
等待超时会被记录，但不能说明剩余连接已经建立或退出。首次使用之前，`InterfaceUpdated`
不会重建运行时；使用之后收到更新时，它先构建并启动新运行时，再切换 generation、重置
fallback 状态并停止旧运行时。如果构建失败，继续使用旧 generation。

fallback 路径在返回连接前会检查 generation；不经过 fallback 的路径需要单独核对，不能假定
它们都有相同检查（`outbound.go`）。网络切换可能终止现有 Mieru 会话；单纯更改 fallback 偏好
则不会因为这一操作主动关闭既有会话。

## 验证与维护（Verification and maintenance）

- `protocol/mieru/config_test.go`：fallback 校验与 option 转换。
- `protocol/mieru/fallback_test.go`、`early_failure_test.go`：分类、回滚、冷却、
  stale-generation 与目标拒绝行为。请检查确切选中的测试与环境。
- `protocol/mieru/inbound_test.go`、`outbound_test.go`、`e2e_test.go`：生命周期与本地 SDK 路径；
  这些文件存在，并不能证明它们被执行过，也不能证明与外部对端兼容。
- `KNOWLEDGE/modules/path-selection-validation.md`：失败事实如何影响路由选择；
  `KNOWLEDGE/modules/naive-http-transport.md`：通用的 UoT 按数据报 guard 及其限制。

改动 SDK pin、transport 选择或网络重建路径之前，请复检 option 校验、在途 dial 与会话所有权、
fallback 分类，以及 SDK 的确切行为。请区分本地单元测试与真实网络切换或独立对端测试。
