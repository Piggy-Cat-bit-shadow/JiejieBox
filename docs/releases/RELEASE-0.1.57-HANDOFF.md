# RELEASE 0.1.57 交接记录

**发布日**：2026-11-30（Asia/Shanghai）
**执行者**：DeepSeek Harness（DSH）
**依据**：[Release 构建指引](../RELEASE-WINDOWS.md) §1–§5

## 一、内核（主仓）

| 项 | 值 |
| --- | --- |
| 版本 | `0.1.57`（`release/JIEJIE_VERSION`） |
| 分支 | `testing` |
| 正式 tag | `v0.1.57`（annotated `aea25318f765d87b945b920dea55fd72e7be6ab4`） |
| **tag 剥离后的完整 SHA** | **`381179eefe3ea72d26c65c95f595061fbabe0900`** |
| Release URL | https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.57 |
| 公开状态 | 非 draft、非 prerelease，`publishedAt=2026-11-29T17:19:32Z` |
| 发布正文 | 已写入（5828 字符），来源为 `CHANGELOG.md` 的 v0.1.57 节，相对链接已转绝对 |
| `Kernel release` 运行 | **46285888690**（`head_sha` = 上述 SHA，全部作业成功） |
| `Release preparation` | 46285556428（`dry_run=false`、`create_tag=false`，报告无需前移 pin） |
| 公开附件（8 项） | `jiejie-ios-selfsign-unsigned-0.1.57.ipa`、`jiejie-libbox-apple-0.1.57.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.57.tar.gz`、`jiejie-sing-box-linux-amd64-v0.1.57.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.57.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.57.tar.gz`、`Jiejiebox-v0.1.57-windows-x64.exe`、`SHA256SUMS` |

### 候选上的门禁（全部 success，且 `head_sha` 均为候选 SHA）

| 工作流 | run |
| --- | --- |
| Verify | 46279448806 |
| Release contract verification | 46285166378 |
| linux-kernel-verify | 46280859496 |
| Android Core ARM64 | 46279448815 |
| Mobile contract verification | 46279448805 |
| iOS resource guard | 46277696810 |
| Apple client（iOS / 自签 / macOS 六作业） | 46280863111 |

### 依赖与 gitlink

- 9 个依赖 fork 的 pin 均在各自远端分支头可达：sing `r6/sing`、sing-tun `mem-alloc-2026-11-28/sing-tun`、
  sing-quic `main`、quic-go `sagernet`、utls `main`、wireguard-go `awg3-inject`、sing-anytls `main`、
  mieru `main`、cronet-go `go`（+ 源码线 `main`，双分支结构保持）。
- `clients/apple` gitlink = `cb56592ece39c520cc06cb1b870b29bf002ef65f`，与 Apple 源仓库 `main` 头一致（authority = gitlink）。
- `clients/android` = `9816e0068c82397e0ae48966cec982c0fd3dee18`，`clients/desktop` = `cbd27f73d7ad0e94e1732ff0f06d1eb41f4f0d46`，
  均与 `release/source-lock.json` 一致。

## 二、Satelite 安卓客户端

| 项 | 值 |
| --- | --- |
| 仓库 | `Piggy-Cat-bit-shadow/satelite-one` |
| 客户端提交 | `ca19473e0d65e04bc9e3ee77ac2e1ff92060977f`（在 `origin/main` 上，前一条为 v0.1.56 发布提交） |
| tag | `v0.1.57` → 上述客户端提交（**在 main 上**） |
| `versionName` / `versionCode` / `coreCommit` | `0.1.57` / **69**（上一分发为 68） / `381179eefe3ea72d26c65c95f595061fbabe0900` |
| `Release APK` 运行 | **46289215820**（tag push 触发） |

> 过程说明：首次推送时本地 `main` 落后于 `origin/main`（`e0672e4` = v0.1.56 发布提交），
> 导致发布提交建在过期基线上并被拒。当时**尚未产生任何 APK 附件**，因此取消了那次运行
> （46289127689）、删除刚推的 tag，把提交 rebase 到 `origin/main` 后重新推送并重新打 tag。
> 结果：`main` 快进到 `ca19473`，tag 落在 main 上，只保留一次有效发布运行。

## 三、本轮修复的发布阻塞

| 阻塞 | 根因 | 修复 |
| --- | --- | --- |
| `linux-kernel-verify` / `awg` 红 | 新增 WireGuard 批次用例直接驱动 `StdNetBind.Send`，只适用 Windows 路径 | 按平台收窄，跳过原因写明 Linux 侧真实覆盖 |
| `Verify` / e2e 红 | `e2e/dns_chain_test.go` 仍断言 D06 反转前的契约 | 改为"缓存名只是提示、流不带身份" |
| `Verify` / race 红 | 对"栈增量"做断言，而 `-race` 下合法为负 | 改为只记录，不变量改为 goroutine 计数 |
| Apple 构建记录缺失 | `client-apple.yml` 仅 dispatch 触发 | 在候选上 dispatch 并取得六作业成功 |

## 四、未覆盖 / 外部条件

1. **Darwin `SO_NWRITE`** 运行时实测：无 macOS 主机，仍为 `BLOCKED_BY_ENVIRONMENT`。
2. **真机段**：TUN `TestGoKernel*`、Android/iOS `RUNNING_CRITICAL`、`phys_footprint`。
3. **TestFlight**：本轮未执行（按 [TF 构建指引](../TESTFLIGHT-MAC.md) 单独任务在 Mac 上进行，需要本机签名条件）。
4. ECH 接受路径、TLS1.3 KeyUpdate、`sing.delivered` 跨握手边界仍为源码级标注。
