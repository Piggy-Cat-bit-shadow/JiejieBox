# JiejieBox

基于 [sing-box](https://github.com/SagerNet/sing-box) 持续开发的跨平台代理内核：在共享的路径模型、运行时协调与生命周期框架上，
把 XHTTP、Mieru、TrustTunnel、AmneziaWG、VLESS 加密、Native Naive 等协议实现收进同一条 DNS、双栈拨号、路由、资源所有权与
连接池的主干，并配套桌面端、Android 与 Apple 三套客户端集成。

[下载](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases) · [更新日志](CHANGELOG.md) · [配置文档](docs/configuration) · [扩展配置示例](docs/FORK-CONFIGURATION.md) · [问题反馈](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/issues)

> **本页状态**：v0.1.61 正式版（`v0.1.61` → `638a2d80e`，2026-12-13 公开）。平台表、协议表与依赖表取自 **tag 树**的
> `release/source-lock.json`，依赖的领先/落后为 2026-12-14 对各自上游分支的实测计数（`git rev-list --count`），
> 不是推算。历史版本的交付差异见[更新日志](CHANGELOG.md)与[版本知识页](KNOWLEDGE/releases)。

## AI 与维护者阅读指引

读到本页后请进入[知识库入口](KNOWLEDGE/README.md)，不要凭 README 的功能概览推断实现。先读 [AGENTS.md](AGENTS.md) 与
[知识库基线](KNOWLEDGE/BASELINE.md)，再读[项目总览](KNOWLEDGE/PROJECT.md)、[架构](KNOWLEDGE/ARCHITECTURE.md)与
[主题索引](KNOWLEDGE/INDEX.md)；按当前问题进入[模块索引](KNOWLEDGE/modules/README.md)，核对[跨模块约束](KNOWLEDGE/INVARIANTS.md)与
[验收范围](KNOWLEDGE/ACCEPTANCE.md)。

知识库部分章节保留历史基线：落到具体行为或配置字段时，继续核对当前分支源码、构建标签、`release/source-lock.json`、
依赖 gitlink 与基线后的 Git 增量。文档与实现不一致时按[知识库更新指引](KNOWLEDGE/REFRESH.md)修订入口和引用页。

## 平台与下载

| 平台 | 交付物 | 说明 |
| --- | --- | --- |
| **Windows x64** | `Jiejiebox-v<version>-windows-x64.exe` 安装器 + 命令行内核 tarball | 安装器绑定版本、源码、工具链与桌面客户端来源 |
| **Linux amd64** | `jiejie-sing-box-linux-amd64-v<version>.tar.gz` | 命令行内核；服务端部署见 [JIEJIE-SERVER](docs/JIEJIE-SERVER.md) |
| **macOS arm64** | `jiejie-sing-box-macos-arm64-v<version>.tar.gz` | **命令行内核**，不是 GUI 应用 |
| **macOS（GUI / TestFlight）** | 不随 Release 分发 | 原生 TUN 客户端经 `client-apple.yml` 构建并由 TestFlight 分发；[TF 指引](docs/TESTFLIGHT-MAC.md) |
| **Android（JiejieBox SFA）** | `JiejieBox-v<version>-arm64-v8a.apk`、`JiejieBox-v<version>-x86_64.apk`、`JiejieBox-version-metadata.json` | 由 `clients/android` gitlink 打包冻结 producer 的双 ABI AAR；**支持 Root `auto_redirect`**（`SettingsKey`/`ProfileOverrideScreen` 实现在 `clients/android@2bc6ae3`） |
| **Android（satelite-one）** | 独立仓 Release：`arm64-v8a` + `x86_64` 签名 APK、`SHA256SUMS.txt`、`build-info.json`、`apksigner-verify.txt` | 独立仓发布，内核锁不能替代它的签名与 `versionCode` 回读；**不提供** Root `auto_redirect` |
| **iOS / iPadOS arm64** | `jiejie-ios-selfsign-unsigned-<version>.ipa` | 未签名，自行签名安装；[自签与回环指南](docs/IOS-SELFSIGN-AND-LOOPBACK.md) |
| **Android 开发集成** | `jiejie-sing-box-android-arm64-v<version>.tar.gz`（AAR） | 供客户端仓打包，不是终端用户安装包 |
| **Apple 开发集成** | `jiejie-libbox-apple-<version>.tar.gz` | Libbox 是 TestFlight 的实际输入；身份以 tag 剥离 SHA 为准 |

**iOS 自签续签 / 本地回环**、SideStore / LiveContainer 操作链见 [IOS-SELFSIGN-AND-LOOPBACK](docs/IOS-SELFSIGN-AND-LOOPBACK.md)。

## 协议与网络能力

| 协议 / 能力 | 入站 | 出站 | 传输与边界 | 构建开关 |
| --- | --- | --- | --- | --- |
| VLESS（含 REALITY、加密） | ✓ | ✓ | TCP / XHTTP / gRPC，REALITY 握手超时与 ClientHello 预设衔接 | 默认档 |
| VMess / Trojan / Shadowsocks | ✓ | ✓ | TCP / WS / HTTP2；shadowsocks 入站按自身监听上报 detour | 默认档 |
| Hysteria2 / TUIC | — | ✓ | QUIC；ACK-only pacing、空闲超时与 `quic.IdleTimeoutError` 判据 | `with_quic` |
| AnyTLS | ✓ | ✓ | TLS；会话创建与复用分开计费 | `with_utls` |
| Mieru | ✓ | ✓ | TCP / UDP；underlay 附着与关闭协调 | 默认档 |
| Native Naive | ✓ | ✓ | HTTP/2 / HTTP/3；Chromium 154.0.8037.49 + NaiveProxy patch5 | `with_naive_outbound`（Android legacy 档**不含**） |
| TrustTunnel | ✓ | ✓ | HTTP/2 隧道；并发需求下的预算归还与物理尝试计数 | `with_trusttunnel` |
| MASQUE / CONNECT-IP | — | ✓ | HTTP/3 datagram | `with_quic` |
| WireGuard / AmneziaWG | — | ✓（endpoint） | UDP；WG/AWG 并发唤醒与批量读写 | `with_wireguard` / `with_awg` |
| OpenVPN / OpenConnect | — | ✓ | TCP / UDP | `with_openvpn` / `with_openconnect` |
| Tailscale | — | ✓（endpoint） | `net/udprelay` 监听 socket hook | `with_tailscale` |
| SSH / HTTP / SOCKS / DNS | ✓ | ✓ | TCP / UDP | 默认档 |

**客户端与服务端的代表实现**：客户端侧以 Windows 安装器 + 桌面 GUI、JiejieBox SFA、satelite-one、Apple 原生 TUN 为代表；
服务端侧以 `JIEJIE-SERVER` 的 Linux CLI 部署为代表，两者共用同一份配置解析、路由与出站实现。

**深度融合与运行时治理（同一段话概括）**：Mieru 与 XHTTP 都不是"再加一个出站点"——它们的会话、流与重传状态挂在共享的
DNS 解析、双栈拨号、路由判定、资源所有权、连接池与连接生命周期之上，因此取消、切网、关闭与内存回收在协议之间是同一套语义，
而不是每个协议各自造一套。H3/H2 的选择与回退同样走共享预算：本版修正了 H3 探测窗口重复切分调用方预算的问题，
短预算下会**更早**接入真实 H2（默认 ALPN 两入口约 155 ms）。

## 扩展功能

- **出站 Provider 与动态策略组**：外部节点来源、`resolve.match_only`、策略组 `hidden`、测速共享。
  入口：[Provider 配置](docs/configuration/provider/index.zh.md)、[出站 Provider 与动态策略组](#出站-provider-与动态策略组)。
- **测速与负载均衡**：URLTest 共享测量、强制轮排队语义、组级 failover。
- **双栈 DNS 与拨号**：按目的地址族判定路由地址集（0.1.61 修正），DNS/FakeIP 顺序与持久缓存语义保持。
- **FakeIP 与缓存**：持久缓存写失败保留批次（0.1.61 修正），重启后仍能找回同一映射。
- **配置与诊断**：配置/订阅更新、诊断与运行状态、跨端请求与回执、Clash API。
- **平台能力**：TUN 栈选择（`mixed`/`gvisor`）、GSO/多队列、`auto_redirect`（仅 SFA）、DHCP 接口变化回调。

字段级说明以中文配置文档为准：[常规配置](docs/configuration)、[扩展配置与示例](docs/FORK-CONFIGURATION.md)、
[DNS 广告拦截](KNOWLEDGE/modules/dns-adblock-action.md)、[构建档位](docs/BUILD-PROFILES.md)。
当前常规配置参考 sing-box **v1.15.0-alpha.13**；构建标签以 `release/DEFAULT_BUILD_TAGS*` 为准
（Windows 档额外含 `with_purego`，Darwin 档名为 `DEFAULT_BUILD_TAGS` 但并非 Windows 配方）。

## 性能设计

三段分开看，机制与可观察效果各自成立，历史实测保留场景链接，不把微基准泛化成整机吞吐：

1. **转发零拷贝与缓冲交接**：sing/sing-tun 的缓冲区所有权、批量读写、GSO/UDP 回包与队列字节预算；
   可观察效果是同一路径下每字节的复制次数与唤醒次数下降。入口：[零拷贝与缓冲区交接](#零拷贝与缓冲区交接)、
   [Fast Path 与内存管理](docs/FAST-PATH-AND-MEMORY.md)。
2. **并发峰值与字节预算**：上传/接收预算、`spliceSlots` 常驻成本、并发创建准入；可观察效果是峰值内存有上界且可解释。
   入口：[字节预算、背压与释放](#字节预算背压与释放)。
3. **移动端常驻内存与分层回收**：移动档缓冲区、高成本创建准入、后台任务与设备唤醒；可观察效果是静默期回收与唤醒后恢复。
   入口：[低内存与低功耗设计](#低内存与低功耗设计)、[性能参数](KNOWLEDGE/PERFORMANCE-FACTORS.md)。
   历史实测（含场景与日期）见 [性能对照](docs/PERFORMANCE-COMPARISONS.md)。

## 依赖与上游差距

一张表覆盖主仓与实际消费的依赖仓。`实际锁定` 取自 **v0.1.61 tag 树**的 `release/source-lock.json`；
`领先/落后` 是 2026-12-14 对各仓 `upstream/<branch>` 的实测：落后 = `pin..upstream`，领先 = `upstream..pin`（不含合并提交）。
两个方向同时为 0 才叫同步；只有落后非 0 说明该跟进而未跟进，只有领先非 0 说明有 fork 自有改动。

| 仓 | 消费线 | 实际锁定 | 对照上游分支 | 落后 | 领先 |
| --- | --- | --- | --- | --- | --- |
| sing | `dev` | `0f5cce423b37` | `SagerNet/sing:dev` | 0 | 150 |
| sing-tun | `dev` | `359c43697058` | `SagerNet/sing-tun:dev` | 43 | 625 |
| sing-quic | `main` | `fc25c33986b6` | `SagerNet/sing-quic:main` | 0 | 35 |
| quic-go | `dev` | `5dcec28705e3` | `SagerNet/quic-go:dev` | 0 | 436 |
| utls | `v1.9.0-mod-meta` | `66ffa90de8c2` | `MetaCubeX/utls` 同名分支 | 0 | 75 |
| wireguard-go | `main` | `6e9469b264c1` | `sagernet/wireguard-go:main` | 1 | 74 |
| sing-anytls | `main` | `63e840ef247f` | `sagernet/sing-anytls:main` | 0 | 15 |
| mieru/v3 | `main` | `9b14c1f845b8` | `enfein/mieru:main` | 0 | 35 |
| cronet-go（Go 发布线） | `go` | `956013155a1e` | `SagerNet/cronet-go:go` | 8 | 41 |
| sing-box-for-android | `main` | `65d28a235d7a` | `SagerNet/sing-box-for-android:main` | 28 | 82 |
| sing-box-for-apple | `main` | `b56aaf78fecd` | `SagerNet/sing-box-for-apple:main` | 21 | 308 |
| sing-box-for-desktop | `main` | `7b682595fa98` | `SagerNet/sing-box-for-desktop:main` | 3 | 54 |
| sing-box-dashboard（嵌套） | `main` | `63a68d8cb2a7` | — | — | — |

**怎么读这张表**：`落后` 只说明上游在该分支前进了多少，不等于必须跟进——`release/dependencies.json` 的 `policy`
（`update`/`controlled`/`report`）决定谁在前移、谁只记录。`sing-tun` 的 43 与 `cronet-go` 的 8 都在 `controlled`/`report`
的观察范围内；客户端的落后由各自仓库发布节奏决定，内核只冻结 gitlink。Cronet 的生成线是
`main` → native build → `go` 发布 → 内核 pin 消费，制品历史不等于待做源码修复，详见
[release/cronet-provenance.txt](release/cronet-provenance.txt) 与 [子仓路由](KNOWLEDGE/modules/child-repositories.md)。

## 构建与验证入口

- 构建档位：[docs/BUILD-PROFILES.md](docs/BUILD-PROFILES.md)；标签定义：`release/DEFAULT_BUILD_TAGS*`。
- 依赖与 pin：`release/source-lock.json`（10 Go 模块 + 3 客户端 + 1 嵌套）、`release/pin-runs.json`（真实运行覆盖）。
- Android AAR 链：`python scripts/ci/android-libbox-binding.py verify --client-tree clients/android`。
- Apple ABI：`bash scripts/ci/check-libbox-abi.sh --pin-only`、`scripts/ci/probe-accessors.py`。
- 桌面身份：`scripts/ci/check-desktop-source-identity.sh`、`scripts/ci/verify-desktop-package-integrity.cjs`。
- 验收范围与方法：[KNOWLEDGE/ACCEPTANCE.md](KNOWLEDGE/ACCEPTANCE.md)。

## 文档

- **配置与使用**：[配置参考](docs/configuration) · [扩展配置示例](docs/FORK-CONFIGURATION.md) · [NXDOMAIN](docs/DNS-NXDOMAIN.md)
- **构建与发布**：[Release 构建指引](docs/RELEASE-WINDOWS.md) · [构建档位](docs/BUILD-PROFILES.md) · [Apple TestFlight](docs/APPLE-BETA-RELEASE.md) · [更新日志](CHANGELOG.md)
- **性能与设计**：[架构与网络路径](docs/ARCHITECTURE-AND-NETWORK-PATH.md) · [性能对照](docs/PERFORMANCE-COMPARISONS.md) · [Fast Path 与内存](docs/FAST-PATH-AND-MEMORY.md)
- **开发维护**：[Fork 差异](docs/FORK-DIFF.md) · [知识库](KNOWLEDGE/README.md) · [任务索引](KNOWLEDGE/INDEX.md) · [维护指引](KNOWLEDGE/REFRESH.md) · [关联仓库](FORK_REPOSITORIES.md)

## 致谢与许可

感谢 [SagerNet/sing-box](https://github.com/SagerNet/sing-box) 及相关上游项目与贡献者。本项目采用
[GNU GPL v3.0 或更新版本](LICENSE)。
