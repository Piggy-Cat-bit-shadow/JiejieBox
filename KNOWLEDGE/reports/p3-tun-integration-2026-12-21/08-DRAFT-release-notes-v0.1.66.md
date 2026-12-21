# DRAFT — v0.1.66 更新日志（未发布，不是 CHANGELOG/GitHub Release 正文）

> **SUPERSEDED**：v0.1.66 已于 2026-12-21T11:14:32Z 公开；正式版本页为 `KNOWLEDGE/releases/v0.1.66.md`，正式发布说明见仓库根 `RELEASE-NOTES-v0.1.66.md`。本文件仅保留发布前 DRAFT 历史，不要作为当前事实。

> **DRAFT / PARTIAL。** 固定候选 `605d24e22869da6e3a89a828444c6bc05b3a5bc2`（2026-12-21）。
> 0.1.66 只是版本候选；**未声明占用、未打 tag、未公开**。本文件仅供后续起草/复核，不是
> `CHANGELOG.md` 的正式条目，也不是 GitHub Release 正文；不得在发布前复制进公开公告或
> `modules/ci-release.md`。最终跨仓提交数、附件、发布身份和用户可见范围须等 final candidate 与
> 实际发布回读后由发布执行人重写/核对。

## 0.1.66（DRAFT — 未发布）

**P3-TUN 综合修复候选。** 具体最终范围、提交统计与升级提示以正式发布冻结稿为准；以下是草稿素材。

### 传输与路由安全

- 修复 UDP/packet 会话仅按首个目的地授权的问题：现在每个数据报的目的地都会按实际路由策略
  检查，只有与当前会话相同的 outbound 链才会被放行；对未授权/混合候选采用保守拒绝。
- 修复 FakeIP 回程归属与生命周期的边界：归属绑定实际远端 endpoint 与原始请求身份，会话生命周期
  内保持不可重新认领，满 512 条后拒绝新增，TTL 只约束回复有效期；退化的 single-target 场景不再
  被用于多目标会话的未知/过期目的地。
- MASQUE 默认按本会话已分配源地址授权；如需站点到站点跨源流量，请显式配置 `source_grants`；
  `ROUTE_ADVERTISEMENT` 不再自行授予权限。同时修复 ADDRESS_REQUEST 标识复用、握手/通配符编码与
  Capsule 成功状态判定等协议边界。

### 协议与传输修复

- **Mieru**：旧 UDP 传输默认禁用；`transport: "udp"`、`"both"` 及包含 UDP 的 fallback 默认会被
  拒绝。仅当出站和入站都显式设置 `allow_insecure_legacy_udp: true` 才启用仍有已知密码学风险
  的旧 UDP 协议（这不是安全 UDP，建议继续使用 TCP；新的安全 UDP 尚未完成）。
- **Naive / HTTP**：修复 HTTP/2 服务端选项未进入实际 TLS/h2c 链路及 masquerade 对 GET/HEAD
  的处理；修复无 Padding 应答的 HTTP/2 CONNECT 在 Cronet 侧的错误等待。
- **TrustTunnel**：修复 HTTP/3 流 reset 的传播与健康流被竞争误判取消、客户端 UDP 负载上限及
  头部/空闲边界。
- **XHTTP**：修复过期读/迟到响应、上传轮换与确认归属、会话标识熵、零 padding 归一与 keepalive
  状态问题。
- **经典协议与依赖**：修复 Trojan fallback 前缀探测、VMess/VLESS 短读与 AEAD 耗尽、Shadowsocks
  replay 状态污染及出站协议问题、AWG3.1 握手长度分类，以及 sing-quic 的 TUIC 0-RTT、半关闭、
  乱序分片与 Hysteria/TUIC 分片内存预算。

### 依赖与发布

- 新增/更新 sing、sing-quic、quic-go、uTLS、wireguard-go、sing-anytls、sing-shadowsocks、
  sing-shadowsocks2、sing-vmess、mieru 等依赖 pin（逐条见候选 source-lock / DRAFT 版本页 §4）。
- Cronet Go-only 发布已消费到 root/all `86ab484d435f`（main `0419d737`）；原生 29 个库保持
  `42b76a07535c`（五目标）/`956013155a1e`（其余 24 个）不变，Chromium/native 未重编。
- 0.1.66 版本候选已写入 `release/JIEJIE_VERSION` 与 source-lock `release_version`，**尚未发布**。

### 升级注意（草稿）

- 使用 Mieru 旧 UDP 或包含 UDP fallback 的配置升级后可能被拒绝；改用 TCP，或在明确知悉风险的
  前提下在两端显式设置 `allow_insecure_legacy_udp: true`。
- MASQUE 跨源广告需要本地 `source_grants`，否则相关未授权来源不再具有权限。
- 请一并更新内核与对应客户端/依赖 pin；最终 Android AAR 绑定、客户端版本及发布附件待 final
  candidate 后确认。

> **未验证范围**：真机、真实外网/官方服务端全矩阵、物理网卡/TUN、移动切换、长期/恶意压力等
> 尚未验证；最终 CI、Android producers/rebind、最终整项目 review 与公开回读未完成。不要把这些
> 草稿素材当作已发布的完整更新日志或性能承诺。
