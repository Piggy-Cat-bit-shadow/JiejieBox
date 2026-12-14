# JiejieBox

JiejieBox 是基于 [sing-box](https://github.com/SagerNet/sing-box) 的跨平台代理内核，支持客户端代理和 Linux 服务端部署。

当前正式版 [v0.1.61](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.61) 有 11 项附件。已有安装可先看[更新日志](CHANGELOG.md)。

## 下载

| 设备或用途 | 选哪个 |
| --- | --- |
| **Windows x64** | 使用图形客户端，选 [`.exe` 安装器](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/download/v0.1.61/Jiejiebox-v0.1.61-windows-x64.exe)。只用命令行，选发布页的 Windows amd64 压缩包。 |
| **Android** | 安装 JiejieBox 的 SFA 客户端，按设备架构选 [`arm64-v8a`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/download/v0.1.61/JiejieBox-0.1.61-arm64-v8a.apk) 或 [`x86_64`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/download/v0.1.61/JiejieBox-0.1.61-x86_64.apk) APK。使用 Satelite，请到[独立发布页](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases)。 |
| **macOS（Apple 芯片）** | 终端使用 [macOS arm64 命令行包](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/download/v0.1.61/jiejie-sing-box-macos-arm64-v0.1.61.tar.gz)。图形客户端走 TestFlight，v0.1.61 无 DMG。 |
| **iPhone / iPad** | 有测试权限时从 TestFlight 安装。已有自签环境可选发布页的未签名 IPA，参见[自签指南](docs/IOS-SELFSIGN-AND-LOOPBACK.md)。Apple 客户端的可用性以 TestFlight 为准。 |
| **Linux amd64** | 下载 [Linux 命令行包](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/download/v0.1.61/jiejie-sing-box-linux-amd64-v0.1.61.tar.gz)，参见[部署指南](docs/JIEJIE-SERVER.md)。 |
| **开发集成** | Android AAR 和 Apple Libbox 是客户端开发库。Android 用户安装 APK，Apple 用户按上面的渠道安装。 |

## 使用与配置

- 配置代理、DNS 和路由，查阅[配置参考](docs/configuration)。
- 使用订阅节点、策略组或本项目新增字段，参见[扩展配置与示例](docs/FORK-CONFIGURATION.md)。
- 在 Linux 上部署服务，按[服务端部署指南](docs/JIEJIE-SERVER.md)操作。

## 支持的能力

项目支持 VLESS、VMess、Trojan、Shadowsocks、Mieru、Native Naive、TrustTunnel、WireGuard 和 AmneziaWG 等协议，也提供 DNS 分流、出站 Provider 和 TUN 隧道。各协议的入站、出站和传输范围见[协议与能力矩阵](docs/SUPPORTED-PROTOCOLS.md)。

实际可用的协议取决于下载包的[构建档位](docs/BUILD-PROFILES.md)。例如 Android 的 legacy 构建不含 Native Naive。需要在 Android 上以 Root 方式使用 `auto_redirect`，请选择 JiejieBox 的 SFA 客户端。

## 开发与维护

- **集成客户端**：先看[构建档位](docs/BUILD-PROFILES.md)和[关联仓库](FORK_REPOSITORIES.md)。构建产物的来源、校验和与平台边界见[版本知识页](KNOWLEDGE/releases)。
- **维护项目**：从 [AGENTS.md](AGENTS.md) 和[知识库入口](KNOWLEDGE/README.md)开始。构建与发布按[发布指引](docs/RELEASE-WINDOWS.md)执行。

## 文档

- [更新日志](CHANGELOG.md) · [版本知识页](KNOWLEDGE/releases)
- [架构与网络路径](docs/ARCHITECTURE-AND-NETWORK-PATH.md) · [性能对照与测量条件](docs/PERFORMANCE-COMPARISONS.md)
- [问题反馈](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/issues)

## 许可与致谢

本项目采用 [GNU GPL v3.0 或更新版本](LICENSE)。感谢 SagerNet/sing-box、相关上游项目及贡献者。
