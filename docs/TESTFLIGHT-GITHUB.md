# TestFlight 自动构建（GitHub 入口）

面向发布执行者的短指引。完整规则见 [Windows 发布指引](RELEASE-WINDOWS.md) §4A；
本地/应急入口见 [TF 构建指引](TESTFLIGHT-MAC.md)。本页只写入口、判据和恢复动作，不写凭据细节。

## 0. 前置（缺一不可）

- 内核 Release **已公开**，且已按 [RELEASE-WINDOWS](RELEASE-WINDOWS.md) 第 3 节回读：tag 剥离 SHA、附件清单、
  `SHA256SUMS`、正文非空。TF 消费的是**已公开 Release 的 Libbox 资产**，不是某次 Actions 产物。
- 签名 Mac 在线、且 `apple-testflight` 作业能拿到它（自托管标签由所有者维护）。
- 目标版本在 App Store Connect 的构建号未被占用；两个平台分别记录构建号。

## 1. 触发（自动入口）

Actions → `Apple TestFlight` → Run workflow。正式来源（`source=release`，默认）沿用原有输入：

| 输入 | 值 |
|---|---|
| `source` | `release`（正式来源，默认） |
| `kernel_tag` | 已公开的 tag，如 `v0.1.59` |
| `confirm_tag` | 与 `kernel_tag` **完全相同**；不一致会在任何工作之前失败 |
| `platform` | `both` / `ios` / `macos` |
| `mode` | 先 `preflight`，确认签名环境可用后再 `upload`（候选另有 `verify`） |

- `preflight` 记录 Xcode/SDK 版本及签名身份、描述文件的**数量**，并尝试用分发身份签一个临时探针。回读 `signing capability` 的实际结果，应用归档和上传在 `upload` 模式执行。
- `confirm_tag` 校验、公开性检查（拒绝 draft/prerelease）、Libbox 资产存在性检查都在任何签名动作之前完成。
- 同一时刻只有一个 TF 作业（`concurrency: apple-testflight`，排队而不是取消；取消可能留下半个归档）。

### 1A. 候选入口（定稿前内核 + iOS-only Apple CI 运行；不依赖公开 Release/tag）

用户可在正式发版前用一次**成功的 iOS-only Apple CI 运行**制作 TestFlight 候选。候选来源独立于公开
Release、版本 tag、macOS/Android 产物；它验证通过后与正式来源进入**同一个签名/上传出口**
（`scripts/release-apple.sh testflight-ios` → `build-ios-testflight.sh`）。候选仅支持 iOS；macOS
仍只走上面的正式来源。

准备以下冻结输入（不要用“最新的成功 run”或移动分支头代替）：

- `kernel_sha`：该次 Apple 运行构建的完整 40 位小写内核提交；
- `apple_run_id`、`apple_run_attempt`：`client-apple.yml` 的那次 `workflow_dispatch` run 及其**确切
  attempt**（重跑后 attempt 递增，旧 attempt 不会被接受）；
- `apple_client_sha`：该次运行冻结身份（`apple-release.json`）中的 Apple client 提交；
- `producer_ref`：派发该 Apple 运行的可信维护分支名。当前明确 allowlist 只有实际正式维护/默认分支
  `testing`（也是旧合法 run 51278894703 的 `head_branch`）；它必须等于该 run 的 `head_branch`、
  在仓库中确实是 `refs/heads/<producer_ref>` 分支，并且本 TF workflow 必须就是从同一分支派发
  （`GITHUB_REF == refs/heads/$PRODUCER_REF`）。`feature/unreviewed` 之类的任意功能分支即使
  run 的 `head_branch` 与参数完全相同也会被拒绝；输入相等本身不是信任。
- `platform=ios`：候选只接受 `ios`，其他值在接触签名环境前失败。

该次运行必须 `status=completed`、`conclusion=success`，`libbox` 与 `ios` 两个 job 均为
`completed/success`（skipped 不算），身份 `build_ios=true` 且 `build_macos=false`。候选的身份校验
还会比对 run 的 workflow/repo/head SHA/attempt，identity artifact 与 Libbox manifest 中的
`parent_sha`、`jj_version`、`run_id`、`run_attempt`、`apple_client_sha`、仓库，以及实际
`Libbox.tar.gz` 的 sha256、build tags（含 `with_trusttunnel`/`with_awg`）与 slices。

**纯验证（无需签名 Mac、无需 App Store Connect 凭据）**

```bash
./scripts/publish-apple-beta.sh --libbox-source candidate --platform ios \
  --kernel-sha <40-hex> --apple-run-id <id> --apple-run-attempt <n> \
  --apple-client-sha <40-hex> --producer-ref testing --verify-only
```

只需 `gh` 已登录（本命令只读 GitHub 元数据与下载该 run 的两个 artifact），不需要凭据键值、钥匙串、
profile 或 Xcode。成功打印 `CANDIDATE VERIFIED - NO SIGNING, NO UPLOAD` 并退出 0；失败时在
`github` 元数据/身份/字节验证分支停止，不会转去 `release`、`auto`、最新 run 或任何其它来源。

**GitHub 入口**：Actions → `Apple TestFlight` → Run workflow，选择 `source=candidate`，填上述五个
候选输入、`platform=ios`。`mode` 三选一：

- `verify`：只在 GitHub 托管 Ubuntu runner 上跑纯验证（只装只读 `GITHUB_TOKEN`，无签名 secret，
  不接触签名 Mac）；`source=release` 配 `mode=verify` 会失败而不是静默绿。
- `preflight`（默认）：先执行与 `verify` 相同的冻结候选验证，全部通过后才在签名 Mac 上探测签名环境；
  不签名、不归档、不上传。
- `upload`：唯一会装 profiles、归档并上传到 App Store Connect 的显式选择。

在自托管签名 Mac 派发前，候选内核提交必须是本次 workflow 所属受信分支提交（`GITHUB_SHA`）的祖先：
候选 workflow 必须从 `testing` 派发，`source=candidate` 的其他 `GITHUB_REF` 会在任何 checkout 之前失败。
**可信工具优先**：workflow 始终检出可信派发修订（`GITHUB_SHA`）并只执行该树的
`scripts/publish-apple-beta.sh --verify-only` 做候选验证；较旧的候选内核（例如 9d8b3875，其树内脚本
早于候选入口）绝不会先覆盖工作树或成为驱动脚本。只有显式 `mode=upload` 通过验证后，才会在
`RUNNER_TEMP` 另建候选内核的 detached git worktree，并把受信 `GITHUB_SHA` 的整个 `scripts/` 覆盖进去
（该候选 worktree 的其余路径必须保持候选内核原样；dirty gate 只接受这一种精确 overlay）。
Apple client 只按候选 identity 冻结的 `apple_client_sha` 检出（`APPLE_CLIENT_REF/SHA`），
候选 gitlink 的 Apple 提交仅作对比报告，不是 build 来源；下载的 run artifact 只作为验证后的
Libbox 字节安装（走既有 `apple-libbox-artifact.sh validate/install`），不会被当作签名机的代码或
脚本来源。失败/取消后照常执行原有 `restore_clients` 精确清理、候选 worktree 删除与钥匙串锁回；
同一时刻仍只有一个 `apple-testflight` 作业（排队不取消）。

候选入口同样沿用原 build number 规则（UTC `YYYYMMDDHHMM`，或显式 `APPLE_BUILD_NUMBER`）；同版本多次
候选运行使用同一个生成规则。候选验证（含 `--verify-only`）与 `mode=verify` 都不产生签名或上传；本轮
实际验证只到获准的只验证出口，未进行真实签名、上传或 App Store Connect 处理/分发。

## 2. 查状态

```bash
gh run list --repo Piggy-Cat-bit-shadow/JiejieBox --workflow apple-testflight.yml -L 5
gh run view <run-id> --repo Piggy-Cat-bit-shadow/JiejieBox --json conclusion,jobs,headSha
```

判据三层，缺一层都不算完成：

1. workflow `conclusion=success`（已上传）；
2. App Store Connect 显示该构建号**处理完成**；
3. 该构建号已进入**内部测试组**。

只到第 1 层时状态写「已上传，处理中」；第 2、3 层都到才写该平台完成。两个平台分别判定。

## 3. 单平台恢复

- **只重跑失败平台**：`platform=ios` 或 `macos`，`kernel_tag` 保持不变，不要重建另一个平台。
- **Apple 已接收该构建号**（上传超时或连接中断）：先查 App Store Connect 状态；已接收就继续轮询，不重传、不重建。
- **归档失败且未上传**：可重跑该平台；若构建号冲突，按 Apple 实际状态换新构建号，不覆盖已接收的构建。
- **签名环境不可用**：状态写 `IMPLEMENTED-BLOCKED`，附错误原文、所需环境与下一步（按 `KNOWLEDGE/INVARIANTS.md` 同级证据要求）。
  不贴凭据、证书名、描述文件路径或任何密钥材料。

## 4. 本地回退

自托管签名 Mac 不可用时，用 [TF 构建指引](TESTFLIGHT-MAC.md)：在所有者 Mac 上按 Release 来源执行
`scripts/publish-apple-beta.sh --libbox-source release`，消费同一份已公开 Libbox。回退同样先核对
tag 剥离 SHA、非 draft/prerelease、Libbox 摘要一致；**不得**从当前 `testing` 或客户端 `main` 重新选源码。

## 5. 材料与责任人（只列类别）

| 材料 | 谁维护 | 边界 |
|---|---|---|
| 分发证书与私钥 | 所有者 | 签名 Mac 的专用签名钥匙串。登录钥匙串用于 Apple Development 身份与 Xcode 会话 |
| App Store 分发描述文件 | 所有者 | 以受保护 Secret 形式存放，运行期临时装入、结束后删除 |
| App Store Connect 会话 | 所有者 | 在签名 Mac 的 Xcode 中 |
| Runner 凭据 | 所有者 | 只用于 `gh release view/download` 与私有客户端检出，不进 codesign |

具体 Secret 名称、文件路径与录入步骤不写进公开文档。

### 5.1 钥匙串 ACL 探针的最近实测（2026-12-06 回读）

`apple-testflight.yml` 的 job `TestFlight upload (both)` 在 2026-12-02 的 `testing` 运行
[46843651490](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/46843651490)（13m54s，结论
success）里逐步成功：`6 unlock the dedicated signing keychain` → `7 preflight the signing environment
(probe only, no archive or upload)` → `9 sign, export and upload` → `10 remove the profiles ...` →
`11 lock the keychains when the job ends`。

第 7 步就是专用钥匙串的 ACL 探针，它只能在第 6 步解锁成功之后通过；第 9 步是真实签名、导出与上传。
所以这一 run 同时证明「专用钥匙串可解锁、ACL 探针 PASS、签名与上传真的发生」，不是一条只跑 preflight
的假绿。签名钥匙串在 runner 上临时解锁，作业结束后锁回。

**按分支过滤再判断「最近一次」。** 2026-12-02 08:58 的
[46846389502](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/46846389502) 只有 35 秒，
且跑在 `fix/tf-security` 分支上，是安全修复期间的 preflight 专用 run；把它当成「最近一次带签名的 run」
会得出「只有 preflight」的错误结论。取证时要按 `head_branch=testing` 过滤。

## 6. 完成条件

内核、Satelite、TF（iOS 与 macOS 两平台）三面都达到各自验收条件，才算整轮完成；
任一为 `IMPLEMENTED-BLOCKED` 时整轮只能写「有条件」，并附阻塞点、证据与下一步。
