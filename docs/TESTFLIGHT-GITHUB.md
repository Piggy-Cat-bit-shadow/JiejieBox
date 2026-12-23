# TestFlight 发布入口（GitHub）

面向发布执行者的短指引；完整发布规则见 [Release 构建指引](RELEASE-WINDOWS.md) §2。**两条来源都是正式入口，必须保留、可独立使用。** 本机回退见 [TF 构建指引](TESTFLIGHT-MAC.md)。

| 选择 | `source` | 适用时机 | 平台 | 依赖 |
|---|---|---|---|---|
| 正式 Release 来源（默认） | `release` | 内核正式版已公开并验收后；整轮发布默认走这条 | `both` / `ios` / `macos` | 公开 `kernel_tag` 的 Libbox 与完整公开资产 |
| 独立候选来源 | `candidate` | 正式发版前做 iOS 候选；**不依赖公开 Release、版本 tag、macOS/Android 产物** | **仅 `ios`** | 一次成功的 iOS-only `client-apple.yml` run 的冻结 identity 与 Libbox artifact |

## 0. 共同门禁：批准、最新证据与模式

**除候选 `mode=verify` 外，`preflight` 和 `upload` 都要在便宜的托管 `authorize` 作业先过同一道门（无 secrets）**：校验所选来源 → 读取受保护的 `release-approval` → 用严格 `evidence-state` 核对该精确候选的最新 `Verify` / `Release contract verification` / `native-macos` → 查逐平台回执。`testflight`（签名 Mac）作业依赖它；在 `upload` 模式，若请求平台均已 uploaded/done，不会占用 Mac；`preflight` 仍需要 Mac 做签名探针。

- 批准记录必须由 `release-approval` Environment 后的 `release-approval.yml` 写出，覆盖该精确候选与版本，`workflows` 含 `apple-testflight.yml`，且 `client_plan` 的 `ios_testflight`（或无 macOS 的对应项）覆盖所选平台版本。`both` 必须两个平台都覆盖；只有 kernel-release scope、缺 `apple-testflight.yml` 或缺平台条目的旧批准**不能**授权 TF。候选来源以 `kernel_sha` 为 approval 的 `candidate_sha`。
- 实时证据只认各 gate **最新 attempt** 的严格结果；同候选后续失败、取消或在途会撤销旧绿。候选来源还要求所 pin 的 `apple_run_id/apple_run_attempt` 是同一内核 SHA 最新的 `client-apple.yml` 成功运行；同 SHA 后出现的失败/取消/在途 run 或不同 attempt 会使旧成功失效（然后仍须通过原始字节/身份校验）。
- **`mode=verify`**：仅候选可用，托管 Ubuntu，只读 `GITHUB_TOKEN`，无签名 secret、不接触签名 Mac、**不需批准**；`source=release` 配 verify 会失败。这是唯一无签名副作用的只读检查。
- **`mode=preflight`**：先做来源/批准/最新证据检查，再解锁专用钥匙串并签一个临时探测程序来确认签名能力；它只探测、不归档、不上传、不写回执，但**有签名副作用，因此同样需要批准和最新证据**，会占用 Mac。
- **`mode=upload`**：唯一会安装 profiles、归档并上传 App Store Connect 的显式选择；除上述门禁外，**必须给显式数字 `build_number`**（`^[1-9][0-9]{0,17}$`）。重试同一构建复用同一号码；新构建换新号码。

同一时刻只有一个 `apple-testflight` 作业（`concurrency: apple-testflight`，排队不取消；取消可能留下半个归档）。

## 1. 正式 Release 来源（`source=release`，默认）

**前置（缺一不可）：** 内核 Release 已公开且稳定（非 draft/prerelease），按 [Release 指引](RELEASE-WINDOWS.md) 回读 tag 剥离 SHA、完整资产与 `SHA256SUMS`、非空正文，并有覆盖本版本的批准。`verify-release` 会核对公开 Release 正文非空、`tag == v<version>`、tag 树的版本，以及用当前完整合同（含 SFA 开关）得到的资产集合**精确相等**且含 Apple Libbox；不是只看“有一个同名资产”。

Actions → `Apple TestFlight` → Run workflow，或：

```powershell
$repo = 'Piggy-Cat-bit-shadow/JiejieBox'
gh workflow run apple-testflight.yml -R $repo --ref testing -f source=release -f "kernel_tag=$kernelTag" -f "confirm_tag=$kernelTag" -f platform=both -f mode=preflight
# 回读 signing capability 通过后（build_number 是显式数字）
gh workflow run apple-testflight.yml -R $repo --ref testing -f source=release -f "kernel_tag=$kernelTag" -f "confirm_tag=$kernelTag" -f platform=both -f mode=upload -f "build_number=$buildNumber"
```

`confirm_tag` 必须与 `kernel_tag` 完全相同；确认、公开性、资产与 provenance 检查都在任何签名动作前。`platform=ios|macos` 只选一个平台时，批准/`client_plan` 仍必须覆盖该平台。不要用 `mode=preflight` 当作无审批的免费环境探测。

## 2. 候选来源（`source=candidate`，仅 iOS）

**先产生一次成功的 iOS-only Apple CI 运行。** 从受信 `testing` 派发，`apple_client_sha` 用完整 40-hex；`build_ios=true`、`build_macos=false`（不需要自签 IPA 时可 `build_selfsign=false`）：

```powershell
gh workflow run client-apple.yml -R $repo --ref testing -f "apple_client_sha=$appleClientSha" -f build_ios=true -f build_macos=false -f build_selfsign=false
```

等该次 `client-apple.yml` 的 `libbox` 与 `ios` 都 completed success（skipped 不算），并固定下面**全部**输入；不要用“最新成功 run”、移动分支头或另一个 attempt：

- `kernel_sha`：该次 Apple run 构建的完整 40 位小写内核提交（run 的 `head_sha`）；
- `apple_run_id`、`apple_run_attempt`：该次 `client-apple.yml` run 及其**确切** attempt（重跑后 attempt 递增，旧 attempt 不接受）；
- `apple_client_sha`：该次 run identity（`apple-release.json`）冻结的 Apple client 提交；
- `producer_ref`：派发该 Apple run 的可信维护分支；当前 allowlist 只有 `testing`。它必须等于 run 的 `head_branch`、在仓库确有 `refs/heads/<producer_ref>`，并且本 TF workflow 也必须从同一分支派发；
- `platform=ios`：候选只接受 ios，其他值在接触签名环境前失败。

**纯校验不需要批准/签名：**

```bash
./scripts/publish-apple-beta.sh --libbox-source candidate --platform ios \
  --kernel-sha <40-hex> --apple-run-id <id> --apple-run-attempt <n> \
  --apple-client-sha <40-hex> --producer-ref testing --verify-only
```

只需 `gh` 已登录，读取该 run 的元数据和两个 artifact；不读凭据键值、钥匙串或 profile，不运行 Xcode。成功会打印 `CANDIDATE VERIFIED - NO SIGNING, NO UPLOAD`；失败就在 metadata/identity/字节校验处停住，不会转去 `release`、`auto`、最新 run 或其他来源。GitHub 入口的 `mode=verify` 也是同一纯校验，托管 Ubuntu、无签名 secret、不占 Mac。

**preflight/upload 需要候选批准。** 先用候选的 `kernel_sha`/版本取得 `release-approval`（覆盖 `apple-testflight.yml`、`client_plan.ios_testflight`），再到 GitHub 选择 `source=candidate` / `platform=ios`。`mode=preflight` 与 `mode=upload` 都先过托管 `authorize` 和签名 Mac 的二次批准/证据复核；只有 `mode=upload` 才归档上传，并必须给显式数字 `build_number`。例如 `mode=verify`：

```powershell
gh workflow run apple-testflight.yml -R $repo --ref testing -f source=candidate -f platform=ios -f mode=verify -f "kernel_sha=$kernelSha" -f "apple_run_id=$appleRunId" -f "apple_run_attempt=$appleAttempt" -f "apple_client_sha=$appleClientSha" -f producer_ref=testing
# preflight/upload 用同一 tuple；upload 再加 -f "build_number=$buildNumber"
```

`source=candidate` 必须从 `testing` 派发，`kernel_sha` 必须是该受信 `GITHUB_SHA` 的祖先。校验会检查 run 的 workflow/repo/head SHA/attempt、identity 与 Libbox manifest 的 `parent_sha`、`jj_version`、`run_id`、`run_attempt`、`apple_client_sha`、仓库，以及实际 `Libbox.tar.gz` 的 sha256、build tags（含 `with_trusttunnel`/`with_awg`）与 slices。**可信工具优先：** workflow 检出受信派发修订并只用该树的 `publish-apple-beta.sh --verify-only` 校验；较旧的候选内核不会先覆盖工作树。只有 `mode=upload` 通过后才在 `RUNNER_TEMP` 另建候选内核的 detached worktree，并把受信树的 `scripts/` 精确覆盖（候选其余路径保持原样；dirty gate 只接受这一种 overlay）。签名机只按候选 identity 的 `apple_client_sha` 检出 Apple 客户端；下载的 artifact 只作为验证后的 Libbox 字节安装，不作为驱动脚本或源码。失败/取消仍执行清理、worktree 删除和钥匙串锁回。

## 3. 状态、回执与完成

```bash
gh run list --repo Piggy-Cat-bit-shadow/JiejieBox --workflow apple-testflight.yml -L 5
gh run view <run-id> --repo Piggy-Cat-bit-shadow/JiejieBox --json conclusion,jobs,headSha
```

托管 `authorize` 留 `testflight-authorization-<run-id>-<attempt>` 证据 artifact。upload 写逐平台回执，名字为 `testflight-receipt-<source>-<version>-<build>-<kernel12>-run<id>-attempt<n>-{pre,post}`（保留 30 天）；可在该 run 的 artifacts 页面查看，或按名字模式下载后读 summary：

```bash
gh run download <run-id> --repo Piggy-Cat-bit-shadow/JiejieBox --pattern 'testflight-receipt-*-post' --dir <dir>
python3 scripts/ci/apple-tf-receipt.py summary --receipt <dir>/<artifact-dir>/receipt.json
```

每平台状态：`not-uploaded` → `uploading` → `uploaded` / `upload-uncertain`；`processing`、`processed`、`internal-testing`、`failed` 只能由显式 App Store Connect readback 导入（`apple-tf-receipt.py import-asc --receipt <receipt> --evidence <file>`，不是 workflow 自动调用）。**`uploaded` 仅表示 `xcodebuild -exportArchive` 成功、Apple transport 接受，绝不表示 ASC 已处理或测试者可用。** workflow 不做 ASC 网络查询，因此其 `asc.state` 一律 `not-checked`。

完成仍需分别在 App Store Connect 确认：**处理完成**、**进入内部测试组**（测试者可用另行记录）；最后两层只能由人工/真实 ASC readback 证实。只到 `uploaded` 写「已上传，处理中」，两个平台分别判定。`mode=verify`、`mode=preflight`、上传命令退出 0 都不是测试者可用。

## 4. 恢复

- **同 identity + 同 `build_number` 新 dispatch 才是正常续作。** 正式来源保持原 `kernel_tag`/来源；候选保持原 `kernel_sha`/`apple_run_id`/`apple_run_attempt`/`apple_client_sha`/`producer_ref`/`platform=ios`，全部不能换。已 `uploaded` 的平台由 receipt 跳过（不重新 archive/sign/export/upload）；只 `not-uploaded` 的平台会继续。`both` 中一个平台已上传时，可用相同输入同号重派，不要创建第二个版本/源码身份来补平台。
- **`uploading` / `upload-uncertain` / `failed` 阻断盲目重试。** 先查 App Store Connect：已接收就按真实状态推进，`failed` 或确认未接收才用**新 build_number** 重新上传；不要覆盖已接收构建。`uploading` 的 run 可能仍在运行，先读状态而不是重发。
- **回执丢失/过期的限制：** receipt 仅保留 30 天；若 rerun 清掉旧 attempt artifact 或过期，系统无法区分“从未上传”与“上传过但回执丢了”，会把新 dispatch 当新构建。**不要在不清点 ASC/历史 artifacts 的情况下重跑已有平台**；保留 receipt、按原号码新 dispatch 是首选恢复。没有回执不等于未上传。
- **Apple 已接收但本地超时**：先查 ASC；已接收则继续轮询，不重传、不重建。签名环境不可用写 `IMPLEMENTED-BLOCKED`，附错误原文、所需环境和下一步（按 [INVARIANTS](../KNOWLEDGE/INVARIANTS.md) 同级证据要求）；日志不得贴凭据、证书名、描述文件路径或密钥材料。
- **本机回退**（仅正式来源）：签名 Mac 不可用时按 [TF 构建指引](TESTFLIGHT-MAC.md) 的 `publish-apple-beta.sh --libbox-source release`，它现在也要求同一批准/最新证据/公开正文与完整资产，不得从当前 `testing` 或客户端 `main` 重新选源码。手动 `publish-apple-beta.sh` 不自动使用 receipt；用 `APPLE_BUILD_NUMBER` 固定号码并先查 ASC，`APPLE_TF_RECEIPT` 可选用于同输入跳过。只有 `--verify-only` 仍无审批/无签名。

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

**按分支过滤再判断“最近一次”。** 2026-12-02 08:58 的 [46846389502](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/46846389502) 只有 35 秒，跑在 `fix/tf-security`，是安全修复期间 preflight 专用 run；把它当“最近一次带签名的 run”会误判。取证要按 `head_branch=testing` 过滤。后续步骤名/来源选择/审批与回执已变化，以当次 workflow 的实际 job 和日志为准。
