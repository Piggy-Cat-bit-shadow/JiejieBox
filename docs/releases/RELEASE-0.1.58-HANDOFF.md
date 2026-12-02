# RELEASE 0.1.58 交接记录（补记）

**补记日**：2026-12-02
**说明**：本文件是**补记**，不是发布当日写的。0.1.58 发布时没有留交接文档（`docs/releases/` 此前只到 `0.1.57`）。
以下只写**当日可核实的身份事实**；未核实的字段明确标注，不猜。

## 一、内核（主仓）

| 项 | 值 |
|---|---|
| 版本 | `0.1.58` |
| 正式 tag | `v0.1.58`（annotated `f9f8880ba0fb6278be342351f2b7be6dcd9f423a`） |
| **tag 剥离后的完整 SHA** | **`2174d5bc6011c876d8b971cf2d4dfa6aa55b3e4a`** |
| Release URL | https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.58 |
| 公开状态 | 非 draft、非 prerelease，`createdAt=2026-12-01T21:37:40Z` |
| 公开附件（8 项） | `jiejie-ios-selfsign-unsigned-0.1.58.ipa`、`jiejie-libbox-apple-0.1.58.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.58.tar.gz`、`jiejie-sing-box-linux-amd64-v0.1.58.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.58.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.58.tar.gz`、`Jiejiebox-v0.1.58-windows-x64.exe`、`SHA256SUMS` |
| `Kernel release` 运行 | **未记录**：补记时未逐项核对当日运行 ID，不做推测 |

`SHA256SUMS` 内容已在 2026-12-02 复核：恰好 7 行，与上述 7 个产物名一一对应，不含自身。

## 二、Satelite 安卓客户端

| 项 | 值 |
|---|---|
| tag | `v0.1.58` |
| Release 资产（5 项） | 双 ABI 签名 APK、`apksigner-verify.txt`、`build-info.json`、`SHA256SUMS.txt` |
| 版本代码 | `versionCode=70`（据 `version.properties`；后续 0.1.59 为 71） |

## 三、补记目的

0.1.58 是**带病发布**：其后发现 `base-construct-delta` 内存预算门禁从 `dd8c7e366` 起就应失败，
只是该工作流的 path filter 不含 `box.go`/`dns/**`，直到 0.1.59 改 `JIEJIE_VERSION` 才首次触发。
所以 0.1.58 与 0.1.59 的产物都含该回归。修复见 `fix/mem-construct-stage`（`f046c261b`）。
