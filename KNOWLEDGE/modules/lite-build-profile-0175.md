# v0.1.75 Lite 正式构建档位、能力边界与验证

正式根仓 `7429a6d373001d038a947d876d5542e4b0181757`、锁 blob `1e9d378301937c965944195da97f6cf292b4ef3c`。从本版起精简编译标签是保留的正式配置；历史源码仍在树中。Go 依赖 pin、业务逻辑、Apple/桌面客户端 pin 与 Cronet 原生 pin 无变更。本页给出实际产物与机制的统一入口；[发布交接](../../docs/releases/RELEASE-0.1.75-HANDOFF.md)和[施工回溯](../../docs/releases/RELEASE-0.1.75-RETROSPECTIVE.md)保留完整原始事实、失败与恢复。

## 1. 标签组成与平台边界

CLI 的公共集为 `with_quic,with_utls,with_clash_api,with_xhttp,with_trusttunnel,badlinkname,http2legacy`，由三份配置文件分别固定。移动公共集为 `with_quic,with_utls,with_naive_outbound,with_xhttp,with_trusttunnel,with_clash_api,badlinkname,tfogo_checklinkname0,grpcnotrace,http2legacy`，由 mobilebuildtags 和 FFI manifest 一致声明。

| 目标 | 解析后的档位 / 数量 |
|---|---|
| Linux/others CLI | CLI 公共集 / 7 |
| Darwin CLI | CLI 公共集 + with_naive_outbound / 8 |
| Windows CLI | Darwin 集 + with_purego / 9 |
| Windows Boxdd | Windows CLI + tfogo_checklinkname0、with_external_windivert、with_external_usbip_drivers / 既有专用附加 |
| Apple 公共 Libbox（macOS） | 移动公共集 / 10 |
| iOS/tvOS 与模拟器 | 移动公共集 + with_low_memory / 11 |
| Android Main | 移动公共集 + with_low_memory / 11 |
| Android Legacy | 移动公共集去 with_naive_outbound + with_low_memory / 10 |

低内存标记只在移动受限目标加上，不能加入 Apple 公共标签后让 macOS 获得同样缓冲几何；实际混合目标 builder 通过非 macOS 专用参数组合。tfogo_checklinkname0 与对应链接参数同生命周期，普通 CLI 测试标签不直接引入。with_external_usbip_drivers 属 Boxdd 平台附加标签，USB/IP 实际注册仍受 with_usbip 开关限制。Naive 服务端入站保持，Linux/Android Legacy 不提供 Cronet 出站。Mieru 无单独 with_mieru 标签，registry 无条件接入；http2legacy 保留已验证 x/net HTTP/2 路径。

源码：[CLI Darwin](../../release/DEFAULT_BUILD_TAGS)、[Linux](../../release/DEFAULT_BUILD_TAGS_OTHERS)、[Windows](../../release/DEFAULT_BUILD_TAGS_WINDOWS)、[移动公共集合](../../cmd/internal/mobilebuildtags/tags.go)、[FFI](../../experimental/libbox/ffi.json)、[Boxdd](../../cmd/internal/build_boxdd/main.go)。更多见 [BUILD-PROFILES](../../docs/BUILD-PROFILES.md)。

## 2. 运行时注册与升级兼容性

- 保留 VLESS/VMess/Trojan、Shadowsocks/SS2022、ShadowTLS、AnyTLS、Mieru、Hysteria/Hysteria2、TUIC、Snell、SSH、HTTP/SOCKS、Tor、MASQUE 客户端与服务端、Native Naive 入站（部分平台含出站）、TrustTunnel H2/H3、XHTTP、Clash API，以及 DNS 的 UDP/TCP/TLS/HTTPS/QUIC/H3、本地解析、hosts、FakeIP 等。核心路由、资源治理、TUN 与 iOS 硬熔断路径不因裁剪改写。
- 排除 WireGuard/AWG、Tailscale/Tailcat/DERP、OpenVPN、OpenConnect、IKEv2、SSTP、USB/IP、DHCP DNS transport、ACME、CCM、OCM、Cloudflared 和十一个 ts_omit_* 标签。with_gvisor 继续排除。历史文档中的这些能力描述仅用于旧版本/相应源码构建。
- 旧配置引用被移除注册项时构造器返回 `not included in this build`，必须在升级前按配置实际引用核对。新版本无自动替换协议或降级迁移；已保留协议的字段行为继续按原契约。
- 构建成功、go.mod 依赖存在、包图中的传递引用与 registry 真正注册是分别需要核对的事实。例：protocol/tailscale 或 certmagic 可能因其他路径进入包图，但相关配置被拒绝；不能只按包名判断能力。验证脚本历史名 `verify-full-capabilities.sh` 保留，实际正例和负例按 Lite 合同执行。

## 3. 测试、参考预算与绑定

本地 Linux 实际 Lite smoke 68/0：54 个保留能力构造正例和 14 个移除配置负例；包图 822 package，为此 Linux 构建的观察值。保留 H2/H3 TrustTunnel、uTLS VLESS 等额外探针通过。全平台构建门禁仍须通过实际目标契约，不能把一个 Linux smoke 扩写成各平台功能全量实测。旧控制 Race run 的失败是 WG/OpenConnect fixture 在 Lite 中被明确拒绝（无 DATA RACE），最后 7429 提交只改四份根包 _test.go，换为保留的 MASQUE client，保留跨类型标签冲突、DNS ownership、消费者 demand 和启动不 panic 测试。真实 Linux CI Verify `53268924964` 最终 success，WSL kTLS 缺 `/proc/net/tls_stat` 的环境限制另记。

Windows 内存研究门禁以目标构建、Go 版本、fixture 与源身份核对预算兼容性。实际 memorystudy 的标签由 `DEFAULT_BUILD_TAGS_OTHERS + with_purego` 组成（8 项，不包含 Naive 出站；区别于正式 Windows CLI 9 项）。旧 Full 预算与新标签不匹配被拒绝。干净 `605877f08d` 正式 Lite 源上捕获参考账本（3 × 6 规格 = 18 runs / 234 records），`01bafefd37` 更新预算 JSON，最终 `7429` 同标签重验。参考账本摘要 `f282551c5a99ba2a6522785dfd041ff88e235431a97fd8cd18b8bbaca5333f0a`，manifest `db40b2dddad4791b27dbbc9b00fbddfb24a11531d2e688005f8cd4dd1b06a4f8`，最终 Windows run `53269011043` 17 pass/0 failed/0 skipped。真实预算用于回归门禁，不是减小内存的前后对照数据。

Android producer 固定 `1266fc11b1`，两 ABI 四 AAR 由真实 run 53258470196/53258533054 生产；客户端版本 0.1.75/763 后的 lock-only commit 5a2c5354 绑定新库。先前以旧 consumer 为父生成的锁仅在本地、已废弃；重绑并真实校验 selector proof（53261612736），最终 pin/allowlist/provenance 一致。Apple FFI/构建脚本与能力契约使用共享白名单，实际 Darwin native CI `53268962286` 在自托管 m2/m3 通过。发布面边界、附件与具体 run 见[版本页](../releases/v0.1.75.md)。

## 4. 发布包体变化

同类公开附件（v0.1.74 对比 v0.1.75 Lite），下表为 Release API 的真实字节数，降幅按上一版为分母；各版名称仅版本号差异。总大小 476,853,314 → 384,946,646 B，减少 91,906,668 B（19.27%）。

| 公开附件 | v0.1.74 B | v0.1.75 B | 减小 |
|---|---:|---:|---:|
| Linux amd64 内核包 | 31,666,748 | 19,418,487 | 38.68% |
| Windows amd64 内核包 | 31,932,901 | 19,308,873 | 39.53% |
| macOS arm64 内核包 | 33,500,845 | 22,167,076 | 33.83% |
| Android arm64 内核包 | 33,025,716 | 24,894,332 | 24.62% |
| Apple Libbox | 78,059,154 | 62,210,110 | 20.30% |
| SFA ARM64 APK | 42,280,012 | 34,502,852 | 18.39% |
| SFA x86_64 APK | 44,694,887 | 36,238,515 | 18.92% |
| iOS unsigned/selfsign IPA | 52,756,618 | 45,736,784 | 13.31% |
| Windows 安装器 | 128,935,344 | 120,468,528 | 6.57% |
| metadata / SHA256SUMS | 54 / 1,035 | 54 / 1,035 | 0% |

证据：[v0.1.74 发布交接](../../docs/releases/RELEASE-0.1.74-HANDOFF.md)、[v0.1.75 交接](../../docs/releases/RELEASE-0.1.75-HANDOFF.md)。这是压缩/安装附件的变化，不能直接换算进程 RSS、物理 footprint、启动时延或耗电。

## 5. 低内存 A/B 与 Lite 的关系

同日归档的[实测报告](../reports/low-memory-ab-20270102/README.md)固定在完整档位 `03cb27fe13`（0.1.74），只比较有无 with_low_memory，不是 Full 对 Lite。固定 sing pin 提供 32/16 KiB → 16/8 KiB 流/UDP 缓冲、pooled read-wait 分支和 UDP NAT 每会话/服务上限 208KiB/16MiB → 64KiB/4MiB；iOS 即使未传此标签也有较小 UDP 排队限额，未在该实验实测 UDP 背压。

三对 WSL2 回环比较：空载客户端 RSS 减 0.47 MiB、TCP 32 流峰值减 0.20 MiB（范围重叠）；TCP 512 流峰值减 5.52 MiB，双进程负载中位 PSS 减 4.11 MiB（三对均降）；TrustTunnel H3 32 流客户端峰值减 4.07 MiB（三对均降）。H3 单流 CPU s/GiB 三对均增加、中位 +12.39%，吞吐中位 −9.51%，H3 32 流综合方向相反，TCP 未见一致损失。负载后约 15–19 秒两档接近共同基线，+19 秒客户端差 0.42 MiB。由此维持桌面标准/移动低内存的既有默认；这不是对 Lite 内存降幅或 iPhone footprint/耗电的证明。原始采样、重采 TCP-512、时钟校正与 Codex 三轮报告复核保存在本地 `evidence/low-memory-ab-20270102`；不要将 superseded 样本重新纳入最终数据。

## 6. 维护约束

本版的已发布产物身份不变。任何未来扩大或缩小默认协议范围，应在新版本同步 CLI/mobile/FFI 标签、实际构造正负例、构建声明、AAR 绑定以及同目标内存预算；仅将旧标签加回单个平台会造成产物能力不一致。初次正式 0.1.75 发布只执行内核发布面，Satelite 未执行；随后用户要求的 iOS/macOS TestFlight 已上传（build `202701021827`，ASC `not-checked`）。没有真机/长时/真实网络/全客户端验收结论；[后续上传回执](../../docs/releases/RELEASE-0.1.75-HANDOFF.md#testflight-后续执行用户要求启动后)。
