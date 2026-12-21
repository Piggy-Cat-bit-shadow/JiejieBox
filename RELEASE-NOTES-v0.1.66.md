# JiejieBox v0.1.66 发布说明

> 发布日期：2026-12-21（UTC）；本次更新是 P3-TUN 全仓深度审计后的正式版本。详细证据、提交、
> 依赖与未验边界见 `CHANGELOG.md` / `KNOWLEDGE/releases/v0.1.66.md`。设备、物理网络与
> 长期压力边界未因本次发布改变。

## 路由、安全与协议

- **逐数据报目的地授权与 FakeIP 回程归属**：UDP/packet 会话按每个数据报的实际目的地和实时策略
  检查，不再只按会话首个目的地放行；FakeIP 回程归属有界保留并在生命周期内不可重新认领。
- **MASQUE**：默认只允许本会话实际分配的源地址；站点到站点跨源流量需显式 `source_grants`。
  修复 ADDRESS_REQUEST/未分配地址、握手、Capsule 普通 2xx 与零长度 UDP 边界。
- **Mieru 旧 UDP 默认禁用**：`udp`/`both` 及含 UDP 的 fallback 默认被拒；仅两端显式
  `allow_insecure_legacy_udp: true` 才启用旧协议，且旧协议仍有已知 nonce 复用风险。建议迁移 TCP。
- **协议修复**：Naive HTTP/2 options 与 masquerade；TrustTunnel H3 reset/半关闭边界；
  XHTTP 过期读、上传轮换、session 熵、零 padding；Trojan/VMess/VLESS/Shadowsocks/SS2、
  AWG3.1 与 sing-quic TUIC/Hysteria 生命周期/预算/context 修复。

## 稳定性和资源

- 修复 TUN UpdateOptions 回滚/同值重试、启动关闭锁、UDP 长度校验、AutoRedirect DNS 与 Darwin
  AF_ROUTE 监控等问题，防止失败回滚误删其他实例或外部网络对象。
- 修复 quic-go 池化帧早丢弃泄漏/重复归还、RESET 降级释放；sing-quic 关闭后 timer/分片回绕、
  TUIC/Hysteria2 waiter 取消与共享创建上下文；wireguard-go AWG 批量读取和 sticky-src 并发。
- Mieru/AnyTLS/sing 的 close、fallback、deadline、ARQ 回绕、共享创建与资源归属问题收敛。
- Q05 跨代持续流与共享准入饱和、F10 真实 QUICHE flow-controller fake-clock 测试均在最终候选
  记录中通过（F10 有明确 scoped 边界，见下）。

## 客户端

- **Apple**：迁移到统一 VPN endpoint 状态/认证 API，并同步 Hako 状态/认证 UI。
- **Android**：版本 `0.1.66`（versionCode `754`），API3–6 兼容、generation-fenced VPN 状态订阅；
  双 ABI 新 AAR（producer 16035a53）绑定/验证通过，发布 `arm64-v8a` 与 `x86_64` APK。
- **Windows Desktop**：修复 NSIS 经 cross-spawn 调用时的引号错位，直接调用真实 `makensis.exe`
  并传播失败退出码；修复前曾出现未生成安装包却把打包标成功的问题。发布 Windows x64 安装器。
- **Dashboard/Desktop**：Dashboard 共享 shell pin 对齐后，正式 pin 链为 Dashboard `1822cfc4f591`
  → Desktop `15ba7327a661` → 内核；本地 lint/tests/build、独立 Deploy 运行和 Windows 产品门禁通过。

## 发布工程与验证（摘要）

- 修复过 SFA `VERSION_NAME=0.1.65/753` 与内核 0.1.66 不一致、Apple 旧 per-protocol VPN API
  与统一内核不匹配、Desktop NSIS 错误被吞、审批 tag 干扰 `git describe` 等发布阻断。最终候选
  `1d022440784ca5c19917b4c08907950f2a0dd052` 的主 CI、Android binding、macOS UoT contract、
  Release contract、Upstream guard、Maintenance 与 Android Core ARM64 全部 success。
- `Kernel release` run **50782264159** 成功；公开 annotated tag `v0.1.66`（object
  `fced0a9816ad40e7441543ff93926f5421da440b`）剥离提交为 `1d022440…`。GitHub Release
  `2026-12-21T11:14:32Z` 发布，11 项附件（四平台 tar.gz、Apple libbox、iOS 自签未签名 IPA、
  Windows x64 安装器、双 ABI Android APK、版本 metadata、`SHA256SUMS`）。
- **未验证边界**：未进行真机 iOS/Android、物理网卡/TUN、移动/Wi-Fi 切换、外网/官方服务端全
  矩阵、长期/恶意压力；F10 为实际 QUICHE 单翻译单元 fake-clock harness（new 28/28、old 26/26）
  的 scoped 证据，不是完整 GN/GTEST/Chromium 构建，也未重编 Windows Cronet。DF04 的窗口时序
  anomaly 当前判断为 inconclusive（未被证实为缺陷，也不能宣称每轮首帧必达上限）。
- **Satelite**：v0.1.66 已公开发布（5 项附件；app_version `0.1.66` / code `78` / core `1d022440…`；Android 签名状态 signed-by-user）。**iOS/macOS TestFlight 已上传**：preflight `50790918802` success，upload `50791347628` completed/success，两平台 marketing version `0.1.66`、build `202612211133`（iOS SFI 11:41:25Z / macOS SFM 11:48:11Z）；仅上传层已验，Apple 侧处理与 TestFlight 内部测试组可用性尚未确认。

## 校验

请从 Release 附件下载 `SHA256SUMS` 核对（大小 1,035 B，SHA-256
`e5fc9d565959827cdfc216e03af18e388f0d278ffaf72dd7b92b423d0a3f841d`）。
