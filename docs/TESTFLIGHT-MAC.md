# TF 构建指引（正式 Release 来源的本机/应急入口）

在 Mac 独立执行，**本页只用于正式 Release 来源**：指定内核仓库的正式 Release 已公开、全部契约资产已回读验收，并收到 [Windows 交接记录](RELEASE-WINDOWS.md)。Satelite 可在其自己的时间发布。

自动入口与**两条独立来源**见 [GitHub TF 短指引](TESTFLIGHT-GITHUB.md)：正式 Release 来源（`source=release`）和只支持 iOS 的候选来源（`source=candidate`）。本页的公开 Libbox / Mac 回退只适用于正式来源；候选来源消费一次 iOS-only Apple CI run 的冻结 identity 与 Libbox artifact，不依赖公开 Release/tag。候选只读校验见 [GitHub TF §候选来源](TESTFLIGHT-GITHUB.md#2-候选来源sourcecandidate仅-ios)（`--libbox-source candidate --verify-only`）。

0.1.45 的知识库专题 SHA 只是文档校准点。正式 TF 使用**已公开 Release 的 tag 剥离 SHA**、本次发布的 Libbox manifest 和其中记录的 Apple 客户端 SHA；不要从当前 `testing` 或客户端 `main` 重新选源码。

## 1. 固定版本、公开合同与授权

根据交接记录选择 tag、完整 core SHA、Apple SHA 和 Libbox 摘要。正式来源必须有覆盖该候选/版本、`workflows` 含 `apple-testflight.yml`、且 `client_plan` 覆盖所选平台的本轮 `release-approval`；只有 `kernel-release` 的旧批准不能授权 TF。手工入口也执行同一受保护审批与最新 `Verify`/`release-contract`/`native-macos` 证据门禁（pre 与 post 各一次，作为签名出口的最后防线）。**`mode=preflight`/本机 `publish-apple-beta.sh` 非 verify-only 路径都会解锁钥匙串并签临时探针；它不是无审批的只读检查。**

只读检查公开来源（无需签名/审批）：

```bash
python3 scripts/ci/apple-tf-gate.py verify-release --repo Piggy-Cat-bit-shadow/JiejieBox \
  --tag "$tag" --version "$version" --candidate-sha "$expected_sha"
```

它要求公开、稳定（非 draft/prerelease）、正文非空、tag 与 `release/JIEJIE_VERSION` 一致，并用当前完整资产合同（含 SFA 开关）确认公开 Release 的资产集合精确相等。旧步骤仍可核对：`gh release view "$tag" --repo "$repo" --json isDraft,isPrerelease,url,body,assets`、`git fetch origin "refs/tags/$tag:refs/tags/$tag"`、检查 `git rev-parse "$tag^{commit}"`，然后 `git switch --detach "$tag"`、`git submodule update --init --recursive`，要求 `git status --porcelain` 为空。检查 Xcode、签名证书、profile、Team、Bundle ID、App Group 与 App Store Connect 账号/可用构建号；签名设置见 [Apple 构建与签名说明](APPLE-BETA-RELEASE.md)。归档前确认 `CFBundleShortVersionString` 对齐内核正式版本，`CFBundleVersion` 在 Apple 对应平台可用。

## 2. 在 Mac 签名、归档和上传

```bash
export APPLE_BUILD_NUMBER=<显式数字构建号>   # 重试同一构建复用它；新构建换号
./scripts/publish-apple-beta.sh --libbox-source release
```

该入口默认构建两个平台；仅需一个平台时加 `--platform ios` 或 `--platform macos`。它下载指定公开 Release 的 Libbox，验证 core SHA、版本、摘要、slices 以及 manifest 的 `build_tags`（必须含 `with_trusttunnel` 和 `with_awg`），从 manifest 读取 Apple 源码并把同一份已发布库装入客户端。若公开资产/正文/标签校验失败，先停止并回查内核发布，不切换到另一次 Actions Libbox。**没有 `build_tags` 字段的旧 Libbox 会被拒绝**：v0.1.46 的已发布 Libbox 缺少 `with_trusttunnel`（及 `with_awg`）时构建，不能用于这些能力；须使用修复后内核重新发布的 manifest。

**手工入口与 hosted 使用同一个 durable receipt 合同**：每个 Apple build identity 有一条 commit 账本分支 `refs/heads/jjb-tf-receipt/v1/<version>-<build_number>`；每个 snapshot 是以上一快照为 parent 的 Git commit，tree 含 `receipt.json`，message JSON 携带完整 receipt 与 identity。`publish-apple-beta.sh` 在来源/批准/最新证据检查之后、Apple checkout/归档/签名之前调用 `prepare`；需要上传时先以**原子 create-if-absent / fast-forward CAS（`force:false`）**持久追加 `uploading` intent 并 readback，然后才签名/上传，最后由 `finish` 用同一 CAS 追加真实结果（成功 `uploaded`、失败则 `upload-uncertain`）。并发时只有一个快进成功，其余重读并重新决策，不覆盖、不 force、不删除；最多 200 个快照。已 `uploaded`/`processed`/`internal-testing` 的平台跳过，不重新签名/上传；`uploading`/`upload-uncertain`/`failed` 阻断；显式 ASC readback 的 `import-asc` 也通过同一 CAS 追加，后续任一环境的 `prepare`/`fetch` 会读到并跳过（字段与命令见 [GitHub TF §状态与回执](TESTFLIGHT-GITHUB.md#3-状态回执与完成)）。`APPLE_TF_RECEIPT` 只是本地物化路径（默认 `build/apple-tf-receipt.json`），**不再是“不设置就不启用”的可选开关**；`APPLE_TF_STORE_TOKEN` 可选覆盖用于 receipt store 的 token。手动 `gh` 认证必须能读取、创建并快进更新这些 `jjb-tf-receipt` 分支；若权限/保护规则拒绝写，签名前的 intent 追加失败就中止、不会上传；上传后 finish 失败会留下 `uploading` 并让 retry fail closed，修好权限后按真实 ASC 状态或新 build number 恢复。`APPLE_TF_AUTH_DIR`（默认 `build/apple-tf-authorization`）保存 pre/post 授权与证据。`--libbox-source actions|auto` 的正式 canonical 路径也调用 `verify-release`；`--follow-run` 同样调 prepare/finish 并经过审批门禁。只有候选 `--libbox-source candidate --verify-only` 保持无审批、无签名；候选真正 preflight/upload 也需要该候选的审批。

## 3. 验收与恢复

在 App Store Connect 分别确认上传、处理、测试组分配与测试者可用状态。**上传命令退出 0 只表示 Apple transport 接受构建，`uploaded` 不等于 processing/processed，也不等于测试者可用**；本机脚本与 GitHub workflow 都不查询 ASC，需人工（或真实 ASC readback）确认。记录 Release URL、core 和 Apple SHA、Libbox 摘要、平台、版本、构建号、ASC 处理结果和测试组可见时间。上传超时先查询 Apple 是否已接收，再决定是否重试；已接收不重传。单平台失败时用同一已发布来源、同一 build number 续作；若 durable 状态为 `upload-uncertain` 或 `failed`，先查 ASC，确认未接收才换显式新构建号。**durable 链存在时 Actions artifact 丢失/过期不影响恢复；链缺失/被改写/gap/duplicate/同 build 冲突都 fail closed。既无 durable 又无有效 legacy artifact 时无法证明历史上从未上传，必须用真实 ASC 确认或新 build number，不能无证同号重传。** 不要把 `scripts/release-apple.sh testflight` 当作独立授权入口；公开入口是 `publish-apple-beta.sh --libbox-source ...`。完整链格式、权限与恢复规则见 [GitHub TF 指引](TESTFLIGHT-GITHUB.md)。
