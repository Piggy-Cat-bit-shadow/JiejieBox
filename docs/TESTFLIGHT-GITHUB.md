# TestFlight 发布入口（GitHub）

面向发布执行者的短指引；完整发布规则见 [Release 构建指引](RELEASE-WINDOWS.md) §2。**两条来源都是正式入口，必须保留、可独立使用；不是一条要先成功、另一条才有资格。** 本机回退见 [TF 构建指引](TESTFLIGHT-MAC.md)。

| 选择 | `source` | 适用时机 | 平台 | 依赖 |
|---|---|---|---|---|
| 正式 Release 来源（默认） | `release` | 内核正式版已公开并验收后；整轮发布默认走这条 | `both` / `ios` / `macos` | 公开 `kernel_tag` 的 Libbox 资产与 manifest |
| 独立候选来源 | `candidate` | 正式发版前做 iOS 候选；**不依赖公开 Release、版本 tag、macOS/Android 产物** | **仅 `ios`** | 一次成功的 iOS-only `client-apple.yml` run 的冻结 identity 与 Libbox artifact |

## 1. 正式 Release 来源（`source=release`，默认）

**前置（缺一不可）：** 内核 Release 已在 GitHub 公开，并按 [Release 指引](RELEASE-WINDOWS.md) 回读 tag 剥离 SHA、附件清单、`SHA256SUMS` 与非空正文；签名 Mac 在线且 `apple-testflight` 能取得；目标版本/平台的 App Store Connect 构建号尚未被占用。TF 消费的是**已公开 Release 的 Libbox 资产**，不是某个 Actions 目录里“最新的 Libbox”。

Actions → `Apple TestFlight` → Run workflow。正式来源沿用输入：

| 输入 | 值 |
|---|---|
| `source` | `release` |
| `kernel_tag` | 已公开的 tag，如 `v0.1.67` |
| `confirm_tag` | 与 `kernel_tag` **完全相同**；不一致在任何工作前失败 |
| `platform` | `both`（默认）/ `ios` / `macos` |
| `mode` | 先 `preflight`，确认签名环境后 `upload`；正式来源不接受 `verify` |

```powershell
$repo = 'Piggy-Cat-bit-shadow/JiejieBox'
gh workflow run apple-testflight.yml -R $repo --ref testing -f source=release -f "kernel_tag=$kernelTag" -f "confirm_tag=$kernelTag" -f platform=both -f mode=preflight
# 回读 signing capability 为通过后，使用同一个 tag：
gh workflow run apple-testflight.yml -R $repo --ref testing -f source=release -f "kernel_tag=$kernelTag" -f "confirm_tag=$kernelTag" -f platform=both -f mode=upload
```

`preflight` 记录 Xcode/SDK、签名身份及描述文件数量，并用分发身份签一个临时探针；它只探测、不归档/上传。`confirm_tag`、公开性（拒绝 draft/prerelease）、Libbox 资产与 manifest 检查都在任何签名动作前。同一时刻只有一个 `apple-testflight` 作业：`concurrency: apple-testflight` 排队不取消，取消可能留下半个归档。需要 `platform=ios` 或 `macos` 时改 platform 一个值，其余身份不变。

## 2. 候选来源（`source=candidate`，仅 iOS）

**先产生一次成功的 iOS-only Apple CI 运行。** 从受信 `testing` 派发，`apple_client_sha` 用完整 40-hex；`build_ios=true`、`build_macos=false`（不需要自签 IPA 时可 `build_selfsign=false`）：

```powershell
gh workflow run client-apple.yml -R $repo --ref testing -f "apple_client_sha=$appleClientSha" -f build_ios=true -f build_macos=false -f build_selfsign=false
```

等该次 `client-apple.yml` run 的 `libbox` 与 `ios` 两个 job 都 completed success（skipped 不算），并固定下面**全部**输入；不要用“最新成功 run”、移动分支头或另一个 attempt：

- `kernel_sha`：该次 Apple run 构建的完整 40 位小写内核提交（run 的 `head_sha`）；
- `apple_run_id`、`apple_run_attempt`：该次 `client-apple.yml` run 及其**确切** attempt（重跑后 attempt 递增，旧 attempt 不接受）；
- `apple_client_sha`：该次 run identity（`apple-release.json`）冻结的 Apple client 提交；
- `producer_ref`：派发该 Apple run 的可信维护分支；当前 allowlist 只有 `testing`。它必须等于 run 的 `head_branch`、在仓库确有 `refs/heads/<producer_ref>`，并且本 TF workflow 也必须从同一分支派发；
- `platform=ios`：候选只接受 ios，其他值在接触签名环境前失败。

**先做无需签名 Mac 的纯校验（推荐）：**

```bash
./scripts/publish-apple-beta.sh --libbox-source candidate --platform ios \
  --kernel-sha <40-hex> --apple-run-id <id> --apple-run-attempt <n> \
  --apple-client-sha <40-hex> --producer-ref testing --verify-only
```

只需 `gh` 已登录，读取该 run 的元数据和两个 artifact；不读凭据键值、钥匙串或 profile，不运行 Xcode。成功会打印 `CANDIDATE VERIFIED - NO SIGNING, NO UPLOAD`；失败就在 metadata/identity/字节校验处停住，不会转去 `release`、`auto`、最新 run 或其他来源。

**GitHub 入口（同一 tuple）：** Actions → `Apple TestFlight` → Run workflow，选择 `source=candidate`，填上述五个输入、`platform=ios`，再按 `mode`：

- `verify`：只在 GitHub 托管 Ubuntu runner 跑纯校验（只给只读 `GITHUB_TOKEN`，无签名 secret，不接触签名 Mac）；`source=release` 配 `mode=verify` 会失败，不会静默绿。`source=candidate` 也必须从 `testing` 派发，且 `kernel_sha` 必须是该受信 `GITHUB_SHA` 的祖先。
- `preflight`：先做与 verify 相同的冻结候选校验，全部通过后才在签名 Mac 探测签名环境；不归档、不上传。
- `upload`：唯一会安装 profiles、归档并上传 App Store Connect 的显式选择。

```powershell
gh workflow run apple-testflight.yml -R $repo --ref testing -f source=candidate -f platform=ios -f mode=verify -f "kernel_sha=$kernelSha" -f "apple_run_id=$appleRunId" -f "apple_run_attempt=$appleAttempt" -f "apple_client_sha=$appleClientSha" -f producer_ref=testing
# 校验通过后依次用同一 tuple 改为 mode=preflight，再改为 mode=upload
```

候选校验检查 run 的 workflow/repo/head SHA/attempt、identity 与 Libbox manifest 的 `parent_sha`、`jj_version`、`run_id`、`run_attempt`、`apple_client_sha`、仓库，以及实际 `Libbox.tar.gz` 的 sha256、build tags（含 `with_trusttunnel`/`with_awg`）与 slices。**可信工具优先：** workflow 检出受信派发修订（`GITHUB_SHA`）并只用该树的 `publish-apple-beta.sh --verify-only` 校验；较旧的候选内核不会先覆盖工作树。只有显式 `mode=upload` 通过校验后，才在 `RUNNER_TEMP` 另建候选内核的 detached worktree，并把受信树的 `scripts/` 精确覆盖进去（其余路径保持候选内核；dirty gate 只接受这一种 overlay）。签名机只按候选 identity 的 `apple_client_sha` 检出 Apple 客户端；下载的 artifact 只作为验证后的 Libbox 字节安装，不作为驱动脚本或源码。失败/取消也执行原 `restore_clients` 清理、候选 worktree 删除和钥匙串锁回。

候选和正式来源共用 build number 规则（UTC `YYYYMMDDHHMM`，或显式 `APPLE_BUILD_NUMBER`）；同版本多次候选沿用同一生成规则。候选校验/`mode=verify` 都不产生签名或上传；候选只到放行的 verify/preflight 时不能写成已上传或可安装。

## 3. 查状态与完成

```bash
gh run list --repo Piggy-Cat-bit-shadow/JiejieBox --workflow apple-testflight.yml -L 5
gh run view <run-id> --repo Piggy-Cat-bit-shadow/JiejieBox --json conclusion,jobs,headSha
```

完成判据三层，缺一层都不算完成：

1. workflow 的 upload 作业 `conclusion=success`（已上传）；
2. App Store Connect 显示该构建号**处理完成**；
3. 该构建号已进入**内部测试组**（测试者可用另行记录）。

只到第 1 层写「已上传，处理中」；第 2、3 层都到才写该平台完成。两个平台分别判定。`mode=verify`、`mode=preflight`、上传命令退出 0 都不是测试者可用。

## 4. 恢复

- **正式来源只重试失败平台：** `platform=ios` 或 `macos`，`kernel_tag`/来源保持不变，不重建、不重签名已成功的另一个平台。
- **候选来源只重试 iOS 且必须保留原 tuple：** `source=candidate`、`platform=ios`、原 `kernel_sha`/`apple_run_id`/`apple_run_attempt`/`apple_client_sha`/`producer_ref`；不能换 attempt、换成 release、或改走 macOS 补平台。需要新 attempt 就重新固定新 tuple，不伪装同一候选。
- **Apple 已接收该构建号**（上传超时或中断）：先查 App Store Connect；已接收就继续轮询，不重传、不重建。归档失败且未上传：可重跑该平台；构建号冲突时按 Apple 实际状态换新构建号，不覆盖已接收的构建。
- **签名环境不可用**：状态写 `IMPLEMENTED-BLOCKED`，附错误原文、所需环境和下一步（按 [INVARIANTS](../KNOWLEDGE/INVARIANTS.md) 同级证据要求）。日志不得贴凭据、证书名、描述文件路径或密钥材料。
- **本地签名 Mac 不可用**（正式来源的回退）：用 [TF 构建指引](TESTFLIGHT-MAC.md) 的 `publish-apple-beta.sh --libbox-source release`。回退同样只消费同一份已公开 Libbox、核对 tag 剥离 SHA/公开状态/摘要；**不得**从当前 `testing` 或客户端 `main` 重新选源码。候选来源的 verify-only 命令（§2）无需签名 Mac；它不是本机签名上传回退。

## 5. 材料与责任人（只列类别）

| 材料 | 谁维护 | 边界 |
|---|---|---|
| 分发证书与私钥 | 所有者 | 签名 Mac 的专用签名钥匙串；登录钥匙串用于 Apple Development 与 Xcode |
| App Store 分发描述文件 | 所有者 | 受保护 Secret，运行期临时装入，结束后删除 |
| App Store Connect 会话 | 所有者 | 在签名 Mac 的 Xcode 中 |
| Runner 凭据 | 所有者 | 只用于 `gh release view/download` 与私有客户端检出，不进 codesign |

具体 Secret 名称、文件路径和录入步骤不写进公开文档。

### 5.1 历史：专用钥匙串 ACL 探针（2026-12-06 回读）

这是 2026-12-02 的历史实测，不是当前作业名/步骤号的实时证明。`apple-testflight.yml` 当时的 job `TestFlight upload (both)` 在 `testing` run [46843651490](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/46843651490)（13m54s，success）里逐步成功：`unlock the dedicated signing keychain` → `preflight the signing environment (probe only, no archive or upload)` → `sign, export and upload` → `remove the profiles ...` → `lock the keychains when the job ends`。因此该 run 同时证明专用钥匙串可解锁、ACL 探针 PASS、签名与上传真的发生，不是只有 preflight 的假绿；钥匙串在 runner 上临时解锁，作业结束锁回。

**按分支过滤再判断“最近一次”。** 2026-12-02 08:58 的 [46846389502](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/46846389502) 只有 35 秒，跑在 `fix/tf-security`，是安全修复期间 preflight 专用 run；把它当“最近一次带签名的 run”会误判。取证要按 `head_branch=testing` 过滤。后续步骤名/来源选择已变化，以当次 workflow 的实际 job 和日志为准。
