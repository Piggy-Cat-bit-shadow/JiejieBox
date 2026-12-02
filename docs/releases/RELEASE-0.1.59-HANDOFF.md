# RELEASE 0.1.59 交接记录

**发布日**：2026-12-02（Asia/Shanghai）
**执行者**：DeepSeek Harness（DSH）会话内推进；发布运行由本会话之外派发
**依据**：[Release 构建指引](../RELEASE-WINDOWS.md) §1–§5

## 一、内核（主仓）

| 项 | 值 |
|---|---|
| 版本 | `0.1.59`（`release/JIEJIE_VERSION`） |
| 分支 | `testing` |
| 正式 tag | `v0.1.59`（annotated `490ee019bdd3b7e8ed8fed3b78f4cede7588c2cf`） |
| **tag 剥离后的完整 SHA** | **`42912dab39acbd944642bbabfaaa5b4225353828`** |
| Release URL | https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.59 |
| 公开状态 | 非 draft、非 prerelease，`published_at=2026-12-02T04:27:52Z` |
| `Kernel release` 运行 | **46805748301**（`head_sha` = 上述 SHA，成功并建 tag） |
| 公开附件（8 项） | `jiejie-ios-selfsign-unsigned-0.1.59.ipa`、`jiejie-libbox-apple-0.1.59.tar.gz`、`jiejie-sing-box-android-arm64-v0.1.59.tar.gz`、`jiejie-sing-box-linux-amd64-v0.1.59.tar.gz`、`jiejie-sing-box-macos-arm64-v0.1.59.tar.gz`、`jiejie-sing-box-windows-amd64-v0.1.59.tar.gz`、`Jiejiebox-v0.1.59-windows-x64.exe`、`SHA256SUMS` |

独立复核（子代理 `SESSION-AUDIT-INDEPENDENT.md`）：tag 为 annotated、剥离 SHA 一致、8 项资产、
`SHA256SUMS` 恰好 7 行（不含自身）、`created_at 04:27:00Z`。**五项全部 CONFIRMED**。

### 本版内容与边界

本版发布提交相对上一正式版包含：上游祖先同步（合并 `7347a794c`，behind 0，101 条有处置但**行为级吸收 11 行**）、
发布流程整改的门禁与契约测试、TestFlight 入口基础设施。**`CONTENT-COMPLETE = NO`**。

发布时的依赖 pin 以 tag 剥离提交的锁为准（`ff5af4f39bd5`）：`sing 4f6e9634fb36`、`sing-tun f13bd4869eab`、
`sing-quic 08d3812472b6`、`quic-go 61b6144fd83e`、`sing-anytls 460710636c7f`、`mieru d89f0af1f92c`、
`wireguard-go f29ef572d821`、`cronet-go b9f445ddb1f4`、`utls 39d9a35c3b5b`。
**发布之后** `testing` 又推进到 `574533d32e6a`（新 pin 集，锁 `0514dece96a6`），并回填了 `pin-runs.json`；
那是**下一版**的输入，不属于 0.1.59 的产物。

### 已知缺陷（发布后发现）

`base-construct-delta` 内存预算门禁在本提交上**红**：观测 96 816，预算 25 608。
根因是 `dd8c7e366` 把 DNS 缓存分配从 `service_start` 阶段提前到 `construct` 阶段（阶段漂移，非增长）；
该工作流的 path filter 不含 `box.go`/`dns/**`，所以它直到发布提交改 `JIEJIE_VERSION` 才首次运行。
修复分支 `fix/mem-construct-stage`（`f046c261b`）：把 `AttachCacheStores()` 移入 `preStart()` 顶部
（`PreStart()` 与 `Start()` 都经它），本地复跑门禁 exit 0。**证据边界**：这是**本机**证据，不是 CI 证据——
`windows-boxdd-tests` 的 path filter 仍不含 `box.go`/`dns/**`，要么补过滤，要么手动 dispatch 一次该 workflow。
**修复不在 0.1.59 产物内。**

## 二、Satelite 安卓客户端

| 项 | 值 |
|---|---|
| 仓库 | `Piggy-Cat-bit-shadow/satelite-one` |
| 客户端提交 | `933365e7f6e68a5368a50fb80187e2fbbe334307`（`main`） |
| tag | `v0.1.59` |
| 版本字段 | `build-info.json` 的 `app_version=0.1.59`、`app_version_code=71`、`core_commit=42912dab3`（字段名以文件为准，不是 `versionName`/`versionCode`/`coreCommit`） |
| Release 资产（5 项） | 双 ABI 签名 APK（arm64-v8a / x86_64）、`apksigner-verify.txt`、`build-info.json`、`SHA256SUMS.txt` |
| 签名核验 | `apksigner` 报两个 ABI 均 `SIGNED`、v2 `true`（独立复核确认） |

## 三、TestFlight

| 项 | 值 |
|---|---|
| 运行 | `46812286358`（04:46:39Z）、`46812460471`（04:48:08Z） |
| 结果 | 均 `success`，`head_sha=d951cf00c1aa4f825b440b77629a01c3e32764dd` |
| 工作流 | `apple-testflight.yml`，仅 `workflow_dispatch`，`permissions: contents: read`，`[self-hosted, macOS, jiejie-apple]` |

签名链路的凭据处理经独立安全审核，给出 4 条必须修；整改分支 `fix/tf-security`（`26aabb62a`）3 修 1 延后，
并引入**专用签名钥匙串**（缺失时 fail closed）。上线前需在签名 Mac 上完成一次性设置，见该分支报告。

## 四、未覆盖 / 外部条件

1. **内存预算门禁在发布提交上为红**，修复待发布（见上）。
2. **TestFlight 的 Mac 一次性设置**（专用钥匙串）未完成，工作流现为 fail-closed，跳过则下次上传被拒。
3. 主仓台账 4 条上游行为仍缺 3 条：tailscale `v1.106.1`、tailssh、DNS 规则项。
4. `sing-tun` 53 条延后内容、`cronet-go` 的 `go` 线重建、原生 29 模块，均未验证。
5. iOS 自签 VPN 注册顺序问题：源码侧调查结论为 `NO CODE-SIDE CAUSE FOUND`，待真机取 error domain/code
   （见 `.audit-kernel-0.1.58\mergereport\IOS-VPN-REG-PATH.md`，含 15 个真机实验）。
