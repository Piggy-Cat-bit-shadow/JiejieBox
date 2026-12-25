# Release 构建指引

本页是当前发布操作入口。事故复盘和历史日期证据在 [Release 调查稿](RELEASE-PLAYBOOK.md)；TestFlight 的专门入口在 [正式/候选 GitHub TF 指引](TESTFLIGHT-GITHUB.md)，本机回退在 [TF 构建指引](TESTFLIGHT-MAC.md)。

> **流程状态（2026-12-24，E04–E11 本地集成候选，待源码签收）。** 本页按最终本地候选的 workflow/脚本描述：v0.1.68 发布正文已加入本候选 `CHANGELOG.md` 且可提取（未发布，发布前须随最终候选冻结/重新取证）；正常发布与 tagged recovery 共用 draft-first publisher 并要求各自批准；Android 有确定性 bind 与真实 run 的 selector proof；TestFlight 非 verify 路径有受保护审批、实时证据和逐 build 的 **durable commit receipt 账本**。E08 的固定候选、只读 pinned 审计与准备计划见 §1 与附录 A.8；E09–E11 部分复用/恢复边界仍以本文“当前实现/真实缺口”为准。候选尚未推送/上线，也没有发布授权；实际执行仍须核对合入后的入口。

## 0. 范围与授权

「按 Release 指引发布」默认是整轮发布：内核正式版、同版 Satelite 签名 APK，以及 iOS 和 macOS TestFlight；内核公开并验收后，由同一执行者继续 Satelite 和第 2 节的正式 TF，无需另等一条用户指令。只在用户明确缩小范围时跳过相应部分，并在交接中记录；Satelite 可以按用户选择单独 included 或 excluded。

只有非发布演练（`kernel-release` 的 `dry_run=true`、候选 TF 的 `mode=verify`、Satelite 的 `dry_run=true` 等）不需要发布授权，也**不构成**发布。实际写 `testing`、建立 approval、推正式 tag/公开 Release、TF `mode=upload`、Satelite 正式 tag push 都需要用户本轮对应范围的明确授权。发布审批由 `release-approval` Environment 单独守住，不能用本地文件、工作流声明或手推轻量 tag 代替。

**候选固定后才发布。** 从 `release-prepare` 得到最终候选到 `kernel-release` 写完，不再向 `testing` 推任何提交（包括文档）；任何新 SHA 都要重新取得同一候选的源码、Darwin 证据和批准。远端 `testing` 必须仍等于该候选。当前候选是 `release/JIEJIE_VERSION` 所指的未发布版本；最新公开版本是 `v0.1.67`。不要用知识库的旧基线或本地 HEAD 代替远端候选。

## 1. 正常发布（一条主路径）

普通发布只做下面一条路径；详细校验和故障检查在[附录](#附录-a-当前候选检查与读回)。

1. **一次定稿版本与面向读者的说明。** 需要时更新 `release/JIEJIE_VERSION`，按根 `CHANGELOG.md` 的既有排版定稿本版说明并提交到 `testing`。**新候选正文的唯一来源是候选树中该版本的 `## [vX.Y.Z](...)` 节**：`scripts/ci/release-notes.py` 在 `kernel-release` 的 freeze、`release.yml` 下载前和共享 publisher 每次写入前提取该节（去掉版本标题行）并要求恰好一节、正文非空；缺节、0 字节、纯空白或版本不对都在第一次 tag/draft/公开写入前阻断，dry run 也会显示这一阻断。`.github/RELEASE_NOTES.md` 不再被发布路径读取，也不要改旧文件来绕开审核。**当前候选已加入非空的 v0.1.68 节，并可通过 `release-notes.py` 提取预览；它尚未冻结/发布**。加入正文的提交会产生新的候选 SHA，必须按最终候选重新冻结、重新取得同 SHA 的证据与批准，不能沿用旧 SHA 的批准。唯一的历史例外是 tag 树尚无自身版本节的历史 tag（当前登记 `v0.1.67`）：只有 tagged recovery 在 `--recovery` 下且经 recovery 批准时，才可用 `scripts/ci/historical-release-notes/` 中 manifest 绑定（版本、tag、剥离 SHA、`body_sha256`、公开来源）的正文；新候选永远不接受该 fallback，未知 tag、错 SHA 或摘要不符都拒绝。 可在本地预检：`python scripts/ci/release-notes.py --changelog CHANGELOG.md --version <version>`（缺节/重复/空白/错版 exit 1）。
2. **冻结候选并读回准备计划。** 运行 [release-prepare](../.github/workflows/release-prepare.yml)，**正常首次准备只用 `dry_run=false`、`create_tag=false`**：

   ```powershell
   $repo = 'Piggy-Cat-bit-shadow/JiejieBox'
   gh workflow run release-prepare.yml -R $repo --ref testing -f dry_run=false -f create_tag=false
   ```

   正常 fresh 路径仍按 `release/dependencies.json` 的 `update` / `controlled` / `report` 策略 resolve 远端维护线，只 apply 落后的 `update` pin，再 snapshot 并校验锁；有实际改动且有本轮写 `testing` 授权时才提交、推送候选。候选提交消息带成对的 `Release-Prepared-Candidate: v<version>` 与 `Release-Prepared-Lock: <release/source-lock.json blob id>` trailer。没有 pin 改动不会造空提交，候选就是当前 `testing` HEAD；不要为补 `parent_runs` 新建提交，也不要在常规路径使用 `create_tag=true`（见 §4）。

   **固定后重复 dispatch 不追上游。** 当前 `testing` HEAD 的版本与 source-lock blob 精确匹配上述 trailer 时，新的无参 dispatch 自动进入只读 **pinned** 模式（即使传了 `dry_run=false`）：不 resolve 后 apply/snapshot、不 build/vet、不 commit/push/tag，只核验固定 SHA 的 strict lock、已有 exact-SHA evidence 与只读 E04 coverage 并生成 plan。marker 只切换只读路径，不授予权限。没有 trailer 的旧候选，或不在当前 `testing` HEAD 的候选，要显式只读核验：

   ```powershell
   gh workflow run release-prepare.yml -R $repo --ref testing `
     -f dry_run=true -f create_tag=false -f candidate_sha=<40位小写完整commit SHA>
   ```

   `candidate_sha` 必须是 40 位小写 SHA、只能配 `dry_run=true`、必须从 `refs/heads/testing` 派发且是 `origin/testing` 的祖先；checkout 的 detached HEAD 必须精确等于它。pinned 仍会做一次只读 upstream 观察，但只把 `behind_updates` / `release_blockers` 记入 plan 的 `upstream_observation`，**不进入 apply/snapshot，不移动固定 SHA 或锁**；显式审计不把旧 SHA 变成当前发布候选（正式发布仍要求远端 `testing` 等于该候选，见 §0）。

   此入口只读：不 resolve 后 apply、不 build/vet、不 commit/push，也不改候选。工作流始终在 `refs/heads/testing` 的本次派发 SHA（当前 workflow/工具版本）检出权威工具；指定的旧候选另检出到 `.e08-candidate-data` 仅作数据源（隐藏于主工作树状态检查），从其查看版本、source-lock、pin/git 和既有 CI 证据。**即便旧候选树里没有新 `release-prepare-plan.py`/`release-prepare-coverage.sh`（例如更早的旧候选），也使用派发版本的工具审计，不执行旧候选里的脚本，不修改旧候选。** 只读审计允许候选是 `origin/testing` 历史（不要求仍是当前头）；正式 approval/publish 仍各自要求候选是远端当前头且证明/批准一致。新版本准备提交带 `Release-Prepared-Candidate`/`Release-Prepared-Lock` trailer 后，在 `testing` 上重复普通 dispatch 会自动进入同一只读路径；此前无 trailer 的旧候选需首次显式传 `candidate_sha`。上游 tip 已移动只写进 `upstream_observation.behind_updates`（不应用、不换候选）；job summary/artifact 的 `release-prepare-plan.json` 给 `ready` / `pending-verification` / `pending-production` / `failed` 和 next。缺/在途证据是 pending，真实失败或严格候选验证失败（含历史 CI 绿）是 failed，绝不算 ready。

   读回 run summary 的 **Release preparation plan**，或下载 `release-candidate-evidence` artifact 的 `release-prepare-plan.json`，先看 `overall_state` / `next`（字段、命令和值见附录 A.8）：**只有 `ready` 才进入后续门；`pending-production` 按 next 产生/推送真实候选后再读，`pending-verification` 等最新 attempt 或补齐，`failed` 先修**。不要用 workflow 绿色或 CLI exit 0 代替 `ready`：pinned 的 `pending-*` 仍可 exit 0，但不是 PASS；`ready` 也只表示准备阶段通过，仍须第 3–4 步的 `native-macos` 和受保护批准。

   **无变化可复用准备证据。** 正常 fresh 在 `changed=false` 时，只有 `HEAD == origin/testing` 且同 SHA 的 Verify/Release-contract evidence 已 `passed`，才跳过重复的本地 `go build` / `go vet` 与 module-integrity 步骤；lock/ABI、strict coverage 与严格证据门照常（dry-run 本就不宣称证据）。evidence missing/pending/failed 或 HEAD 不是远端头就仍运行本地 build/vet。pinned 路径本来就不 build/vet。这是复用准备阶段证据，**不是放宽或回填 strict evidence**：不会把旧 SHA 的绿写给新候选，也不补 `release/pin-runs.json` 来制造通过。

3. **补同一候选的证据，不把未来证据当现状。** 当前 `release-approval` 必需三条 exact-SHA 成功：`Verify`、`Release contract verification`、`native-macos.yml`。若 `native-macos` 尚无候选上的成功运行，在候选仍是 `testing` HEAD 时派发 `native-macos.yml --ref testing` 并等成功；它失败先排查，不能跳过。Android pin 变化时在候选上运行便宜的 binding 预检，状态 `stale/pending-production` 就补缺失 ABI 的真实生产，结构错误先修（[附录 A.3](#a3-android-aar绑定与确定性写入入口)）。Apple/Android pin 或 Libbox API 改变时，保留真实目标平台编译和 [ABI 验证](#a2-锁gitlink-与-abi-检查)。
4. **审核并批准。** 由审核方在 `release-approval` Environment 批准后运行 [release-approval](../.github/workflows/release-approval.yml)（参数见[附录 A.4](#a4-批准环境与读回)；`purpose=candidate` 是常规新版本）。它验证候选、版本、未占用版本 tag、source-lock blob 与三条 exact-SHA 最新证据，再写附注记录 `refs/tags/release-approval/v<version>`，并用自己的 reader 自检。记录还带 `workflows`（含 `apple-testflight.yml`）和逐平台 `client_plan`：本轮选择发布的 iOS/macOS 必须各为同版本，Satelite 按用户范围记版本或 excluded。**这是唯一有效批准**；记录指向别的候选/版本、锁在批准后改变、证据不是最新 completed success、结论不是 pass，内核 publish 与 TestFlight 都不接受。
5. **发布。** 确认远端 `testing` 仍是获准候选，派发：

   ```powershell
   gh workflow run kernel-release.yml -R $repo --ref testing -f dry_run=false
   ```

   读回 run 的 `head_sha`。它的 `freeze` 严格核对 source lock、嵌套 gitlink、分支策略、Android 绑定与本版正文，检查批准并读取各 gate 的最新 attempt 决定是否复用同 SHA 的 Verify/contract；有批准但该二门最新失败/缺失/在途时，本 run 的真实 Verify/contract 子作业可恢复，native-macos 仍须已有最新成功。**E04 严格 pin 覆盖在 `stage` 最前**（任何打包/公开之前）：standalone Verify 复用仍走 `pin-evidence`+`check-pin-runs --at`，本 run 子作业恢复走同 `PIN_COVERAGE_JOBS` 的真实 child job/step 核验；dry-run 也过此门。freeze（含 dry_run=true 的非发布演练）也会为唯一输入安全的 producer `server-linux-amd64.yml`（唯一输入 `deep_checks` 只增加验证、不改产物）生成复用计划（`producer-reuse-plan --caller-run-id`）：计划冻结 source_scope（无 caller 为 `standalone-linux-only`，有 caller 为 `standalone-and-prior-kernel`）和 caller_run_id；后者在最新 standalone run 与同一 SHA 先前成功 `kernel-release.yml` 的显式 `kernel-release-linux-artifact` 来源之间按最新 fact 选一个，前者只选 standalone。只有选中的**最新 fact 是 attempt 1、completed/success 且 payload artifact 唯一 live 的 artifact ID+digest 可得**时，才按 ID 下载、校验 digest 并重新上传到本 run（跳过 linux producer job）。如果选中的最新 fact 是仍 in-flight 的 standalone Linux producer，freeze 以有界 wait（7200s、15s poll）跟随到终态，只在完成后满足上述成功条件时复用；pending、失败、取消、超时均仍回退真实 linux、绝不把 pending 当绿；kernel-source pending 不等待也不当作可复用证据。来源、kind、workflow 都写入计划，download 前后及最终 gate 用 `producer-reuse-recheck` **按计划冻结的同一 source_scope 与 caller_run_id 重查**（缺 caller、caller 不符或只把范围缩到已选来源均拒绝，并同样排除当前 kernel run）：选中的首 attempt 成功 run、唯一 live artifact 的 ID+digest 不变（并核 run 状态/身份及 artifact 名称/摘要/归属）；`artifact_name` 必须等于由输入安全 workflow 与 SHA 独立推导的 `linux-amd64-<sha>`，按该名从 run listing 的唯一 live artifact 对照计划 ID/digest，并按 ID 回读 API 的 id/name/digest/owner，不能换成同 run 的 `release-pin-report` 等其它制品；同 SHA 新 source run（失败/在途/取消/新成功换选，无论来自 standalone 还是 kernel）、rerun、过期或漂移都会撤销复用，`reuse_gate` 回退为运行真实 linux producer（不重传旧包）；stage 与 publish 在消费/写入前分别下载同一冻结计划并再次 `producer-reuse-recheck`，若此时最新 exact-SHA 事实已改变则直接阻断本次发布（此阶段不能再启动真实 producer）；candidate 模式共享 publisher 也通过 `RELEASE_REUSE_PLAN` 接收该冻结计划，在其 `check_authority` 的首次写入前与 `gh release edit --draft=false` 前的公开晋升复核中，先让 `evidence-state` 的 Verify/contract/native 查询成功，再以 `producer-reuse-recheck` 作为晋升前最后一道检查（同 SHA 新失败即使在 evidence-state 执行期间出现，只要在最后复核时已是当前最新事实即被拒）；若 draft 已写入后同 SHA 新失败则保留 draft、拒绝晋升、不删 draft（tagged recovery 不接受该变量）。缺失/失败/在途/取消/非首次 attempt/过期/歧义一律照常运行。**SFA 不复用**：其签名证书/密钥来自仓库 variables/secrets，同一 SHA 下可轮换，跳过生产作业会让旧证书 APK 借用制品自记录的旧指纹通过；SFA 作业始终运行并核对当前权威指纹（变量与 secret 冲突、缺失或非 SHA256 都会失败）。其他 producer（windows/macos/desktop/apple/android）的输入也可能改字节，一律照常运行。dry_run=true 仍执行该 Linux 复用计划、按 ID 下载/校验/重传、gate 与 stage 的冻结计划复核：命中时跳过 linux 真实生产，计划判定 run 或 gate 失效时运行真实 linux producer（dry-run 下计划查询 API 不可用时明确输出 planned_linux=false、删除未完成计划文件并同样回退真实 linux producer；正式路径仍 fail-closed；可用显式 `rehearse_producer_plan_failure=true` 仅配合 dry_run=true 将这一次 plan 查询指向不存在仓库触发真实 gh 404 演练回退，默认 false，非 dry_run 会在 freeze 前置拒绝且 publish 条件显式排除，不改变其他步骤的仓库、权限或行为）；dry-run 仍不需要审批、不复用 Verify/contract 源证据、不创建 tag/Release，`publish` 作业始终跳过。正式运行时 `stage` 重查批准和最新三 gate 证据、等齐并校验产物才到 `publish`。`publish` 在任何 tag、Release 或附件写入前再检查本轮批准与最新执行证据，然后把已验证的 bundle 交给共享的 draft-first publisher：先创建正式 tag，draft 的正文来自上述 CHANGELOG 节；已有 draft 只补缺失附件，摘要冲突或额外附件拒绝，不覆盖不删除；draft 与公开后都按 API 读回标题/正文/稳定状态/完整附件/摘要/tag 目标。candidate 模式两次 evidence 检查都带本次 kernel run/attempt（`RELEASE_RECOVERY_RUN/ATTEMPT`），tagged recovery 禁止/不接受这对 kernel 身份。**正常路径在 `kernel-release` 之前没有正式版本 tag。** 只验收不发布的演练用 `-f dry_run=true`；它会实际演练 E10 Linux 复用命中/回退与 stage 消费校验，但不创建 tag/Release，也不代替下一次正式运行。

6. **读回并交接。** 确认 `freeze`、`stage`、`publish` 及本次必需产品作业都成功；回读公开 tag 剥离后的完整 SHA、非 draft/非 prerelease、附件清单与真实内容或 `SHA256SUMS`、非空正文。正文必须与已审核的版本说明一致，不能只查非空。然后继续 Satelite 和两个 TestFlight 来源中本轮选择的面，按 §5 写交接与发布事实。

## 2. 两个 TestFlight 路径（都保留、可选、独立）

两条路径共享签名/上传实现，但**来源判定、适用平台、权限和完成条件不同**。详细输入、校验和 ACL 历史见 [GitHub TF 指引](TESTFLIGHT-GITHUB.md)。

| | 正式 Release 来源（默认） | 独立候选来源 |
|---|---|---|
| `source` | `release` | `candidate` |
| 何时用 | 内核正式版已公开并验收后 | 正式发版前，用一次成功的 iOS-only Apple CI 运行；**不依赖公开 Release/tag** |
| 允许平台 | `both`（默认）、`ios`、`macos` | **只 `ios`**；不造 macOS |
| 输入身份 | 已公开的 `kernel_tag` + 完全相同的 `confirm_tag` | 冻结的 `kernel_sha`、`apple_run_id`、`apple_run_attempt`、`apple_client_sha`、`producer_ref=testing`，全 tuple 固定 |
| 输入产物 | 公开 Release 中的 Libbox 资产及其 manifest | 该次 `client-apple.yml` 运行（`libbox`+`ios` 均成功，`build_ios=true`、`build_macos=false`）的 identity + Libbox artifact |
| 受保护审批 | 本轮 `release-approval`（该候选/版本，`workflows` 含 `apple-testflight.yml`，`client_plan` 覆盖所选平台） | 同一 `release-approval`，候选为 `kernel_sha`；upload/preflight 也必须有，覆盖 `ios_testflight` |
| 构建号 | `mode=upload` 必填显式 `build_number`；同 build 重试复用同号，新上传换新号 | 同左；候选回滚/恢复同输入复用同号 |

**正式来源（整轮发布默认走这条）：** 内核已经公开且按 §1 第 6 步回读；先取得覆盖该版本的批准。`mode=preflight` 与 `mode=upload` 都要先经受保护的批准和同候选最新 `Verify`/`release-contract`/`native-macos` 证据检查。`preflight` 会解锁钥匙串并签一个临时探测程序（不是无签名副作用的检查）；托管 `authorize` 作业无 secrets，先核来源/审批/证据/回执，只有需要签名时才占用 Mac。公开 Release 必须是稳定、正文非空且资产集合精确等于合同（`verify-release`）；通过并回读 `signing capability` 后才用 `mode=upload`：

```powershell
gh workflow run apple-testflight.yml -R $repo --ref testing -f source=release -f "kernel_tag=$kernelTag" -f "confirm_tag=$kernelTag" -f platform=both -f mode=preflight
# signing capability 通过后（build_number 是显式数字；重试同一个构建复用它）
gh workflow run apple-testflight.yml -R $repo --ref testing -f source=release -f "kernel_tag=$kernelTag" -f "confirm_tag=$kernelTag" -f platform=both -f mode=upload -f "build_number=$buildNumber"
```

**候选来源（仅 iOS，可独立于正式版）：** 从受信 `testing` 派发一次 `client-apple.yml`（`apple_client_sha` 用完整 40-hex，`build_ios=true`、`build_macos=false`，不需要自签可加 `build_selfsign=false`），等 `libbox` 与 `ios` 都成功；记录该 run 的 `head_sha`、run id、**确切** attempt 和 identity 中的 Apple SHA。然后以同一 tuple 选择 `source=candidate` / `platform=ios`：`mode=verify` 是托管 Ubuntu 的只读纯校验（无签名 Mac、无 secret、**不需要审批**）；`mode=preflight` 会解锁钥匙串/签探针，因此和 upload 一样需要该候选/版本的 `release-approval`（覆盖 `apple-testflight.yml` 与 `client_plan.ios_testflight`）及最新三 gate 证据；只有 `mode=upload` 才安装 profile、归档并上传，并必须有显式 `build_number`。命令和允许的 `producer_ref` 见 [TESTFLIGHT-GITHUB §候选来源](TESTFLIGHT-GITHUB.md#2-候选来源sourcecandidate仅-ios)。

**回执与完成。** 权威恢复状态是每个 build identity 一条 `refs/heads/jjb-tf-receipt/v1/<version>-<build_number>` commit 账本：每个快照以上一 commit 为 parent，tree 含 `receipt.json`、message 是 JSON envelope；根 ref 原子 create-if-absent，之后只允许 `force:false` fast-forward CAS 追加。并发写入只有一个快进成功，其余重读并重决策，不覆盖、不 force、不删除；校验完整 parent 链，上限 200，链缺失/并发冲突/身份不符/篡改都 fail closed。`import-asc` 也经同一 CAS 持久追加，后续任一环境的 prepare/fetch 读到 `processed`/`internal-testing` 会跳过。Actions `testflight-receipt-*` 只是会过期的审计副本（仅在无账本时可做迁移种子）。签名前先持久追加 `uploading` intent，签名/上传后 `finish` 再追加真实逐平台结果；hosted 仅签名 Mac job 有 `contents:write`，manual 使用同一 prepare/finish 且 gh 凭据必须能读取、创建并快进更新这些分支。`uploaded` 只表示 Apple transport 接受了该构建（`xcodebuild -exportArchive` 成功），**不表示 processing 完成或已进测试组**。本仓/本 workflow **没有查询 App Store Connect API**，回执里的 `asc.state` 仍是 `not-checked`；只能由人工在 App Store Connect 分别确认处理完成、内部测试组可用，或由受信任步骤导入真实 ASC readback。只上传成功就写「已上传，处理中」，两个平台分别记录。账本格式、命令、权限和恢复规则见 [TESTFLIGHT-GITHUB §状态与回执](TESTFLIGHT-GITHUB.md#3-状态回执与完成)。

## 3. 恢复与授权边界

- **先分类，再恢复。** 候选源码/pin/工具/版本变化就是新 SHA：重新取得源码与批准（若正式 tag 已存在则新版本）。纯 runner 容量、下载或临时服务失败才考虑同候选重跑；反复同位置失败先诊断，不无限重试到绿。同 SHA 的新失败否定旧绿；严格入口只接受该候选最新事实，不能挑旧 run。
- **已有批准的候选可以在当前 kernel run 内恢复 Verify/contract。** 最新独立 Verify/contract 失败、缺失或在途时，非 dry-run 且已有有效本轮批准的候选可重新派发 `kernel-release`，由本 run 的 Verify/contract 子作业产出**真实 job/step/reference 证据**；`stage` 前按 `PIN_COVERAGE_JOBS` 对该 in-run Verify 做同等严格核验。没有当前批准的全新候选仍在 freeze 阻断，须先独立取得三 gate 与批准；`native-macos` 不在 kernel 内恢复，必须已有最新成功。之后任何更新的失败/取消/在途都重查并阻断，不能用这条恢复路径跳过 E04。
- **同 run 暂时失败**：核对产物和身份仍可被新 attempt 合法消费后，只重跑失败 job；已成功的不重签名、不重建。**Apple Libbox 尚未产出时**，`apple-client.json` 和 Libbox manifest 绑 `run_attempt`；不要只重跑 Libbox 去混用 attempt。重跑整次 `kernel-release`，或使用已确认把源解析与全部 Apple 下游放在同一 attempt 的恢复入口；绝不改 identity 文件。
- **发布步骤中断**：先重跑 `publish`，使用已验证的同一 bundle 与同一批准；共享 publisher 会补建缺失的 draft 附件，若已有附件摘要冲突或多出合同外附件立即停下调查，不覆盖、不删除。如果 bundle 已丢失或只剩正式 tag，旧 tag 的正式恢复入口是 [Release (tagged recovery)](../.github/workflows/release.yml)：它不重编译，按 tag 的固定工具核对产物合同，然后调用同一个共享 publisher，所以同样只补缺失附件、校验摘要并读回正文/标题/状态/完整附件。恢复前要求同一提交已有成功的 self-sign、desktop 等对应产物；缺时先取同 SHA 的产物。**恢复需要新的 recovery 批准，不读取旧 kernel 批准**，操作顺序见下：
  1. 用 `release.yml` 的 `dry_run=true` 对目标 tag 做只读验证（正文、最新证据、产物合同与 bundle 摘要都会校验）；从该 run 的 job summary 读取 `bundle sha256`（该次验证后的 `upload/SHA256SUMS` 的 SHA256）。
  2. 由审核方在 `release-approval` Environment 批准后运行 `release-approval.yml`，使用 `purpose=recovery`、`version=<版本>`、`candidate_sha=<tag 剥离 SHA>`、`bundle_sha256=<上一步值>`、`verdict=pass`、`review_source`、`satelite_version`。它写的是独立的 `refs/tags/release-approval/recovery-v<version>` 附注记录，绑定 tag、剥离 SHA、`source_lock_blob` 与 `bundle_sha256`，不修改也不扩写历史 `release-approval/v<version>`；同版本已有 recovery 记录时拒绝覆盖。
  3. 再派发 `release.yml` 的 `dry_run=false`。共享 publisher 在 tag/draft 写入前要求该 recovery 批准与当前 `bundle_sha256` 精确匹配，并严格读取最新 attempt 的 `Verify`/`Release contract`/`native-macos` 证据；任何同 SHA 后续失败、取消或在途都会阻断。历史 tag 拒绝移动，预发布/draft 以外的公开资产不会覆盖或删除。
  历史 tag 若 tag 树 `CHANGELOG.md` 没有自身版本节（如 `v0.1.67`），recovery 正文来自受控 `scripts/ci/historical-release-notes/manifest.json` 登记并绑定版本/tag/剥离 SHA/`body_sha256` 的历史 notes（公开 `v0.1.67` Release 正文，2026-12-24 经 GitHub API 读取）；源文件被篡改、SHA 不符、未知 tag 或候选模式冒用都会被拒绝。
  历史 `v0.1.67` 的 tag、附件与旧批准记录保持原样，不因本次改造被改写或删除。
- **TestFlight**：`preflight` 也解锁钥匙串/签探针，和 `upload` 一样要受保护审批与最新证据，并须显式 `build_number` 才能 upload；候选只接受 `platform=ios` 和原 frozen tuple（含原 `apple_run_attempt`），`mode=verify` 是唯一无签名副作用的只读检查（仅候选、无需审批/secrets）。同来源身份 + 同 build number 的新 dispatch，已 `uploaded` 或经 ASC 导入为 `processed`/`internal-testing` 的平台由 durable 账本跳过（不重新 archive/sign/export/upload）；`uploading`/`upload-uncertain`/`failed` 阻断，安全恢复只有真实 ASC readback（`import-asc`，workflow 不自动查询）或显式新 `build_number`，不能盲目重传。Actions artifact 只是审计副本，commit 账本在它过期/被清掉后仍是权威；若既无 durable 又无有效旧 artifact，无法证明历史上从未上传，必须 ASC 确认或新号，不能无证同号重传。批准/回执/ASC 三层与命令见 [GitHub TF](TESTFLIGHT-GITHUB.md)。
- **授权边界**：不把 `dry_run`、候选 `mode=verify`、本地自测或 Satelite 预检说成已发布；`preflight` 已不是无审批探测。不要为了排障改 `release-approval` Environment、分支保护、权限或 secrets；需要所有者另行明确授权。不改历史 tag、不覆盖公开资产、不改写审批记录；证据缺失写清缺口、复查命令与恢复条件。

## 4. `create_tag=true` 已被 fail-closed 禁用，正常路径始终 `false`

[release-prepare](../.github/workflows/release-prepare.yml) 历史上会在最后直接创建并推送不可移的 `v<version>` tag，受 exact-SHA 证据约束但不检查 `release-approval`；而 `release-approval.yml` 对一个版本已有正式 tag 的候选拒绝建立审批。现在该开关已被封堵：**非 dry-run** 传入 `create_tag=true` 会由 legacy direct-tag guard 明确失败（exit 1），不执行后面保留的不可达 legacy tag 步骤，也不创建或推送 tag；`dry_run=true` 本身不写 tag。该 guard 位于正常准备步骤之后，non-dry-run 下前面的 resolve/apply/commit/push 可能已经发生，所以不要把 `create_tag=true` 当作无副作用的演练开关；正常路径始终只传 `create_tag=false`。

- 正常路径始终 `create_tag=false`；正式 tag 由 `kernel-release` 的 `publish` 在审批通过后创建（[§1](#1-正常发布一条主路径)）。
- 不要用 `create_tag=true` 作为“CI 绿后多按一下”的下一步；即使已有批准，它也会拒绝。正常顺序仍是 `prepare(create_tag=false)` → 保护审批 → `kernel-release` 生成正式 tag 并公开。
- 版本号已被 tag、Release（包括 draft/prerelease）或审批占用时，按状态读回后使用下一个未占用号；不得移动/覆盖旧身份。

## 5. 发布后：Satelite、TF、交接与知识

**Satelite 是独立发布面。** 内核完成第 6 步读回后，取本轮已公开内核的 `versionName` 和 tag 剥离 SHA：在 `Piggy-Cat-bit-shadow/satelite-one` 的 `version.properties` 对齐 `versionName`、`coreCommit`、递增 `versionCode`，提交客户端并推 Satelite 自己的 `v<versionName>` tag（`.github/workflows/release-apk.yml` 的正式签名构建与发布入口）。读回该仓 `main`/tag、`Release APK` run 的 `head_sha`、公开 Release 的 tag、`arm64-v8a` 与 `x86_64` 两个签名 APK、`SHA256SUMS.txt`、`build-info.json` 和 `apksigner-verify.txt`。Satelite 有自己的 tag、客户端提交与签名；内核锁或 AAR 不能为它背书。用户本轮 excluded 时记录并跳过，不能不记。正式发版提交/tag 不要把 `[skip ci]` 写进消息。

**TestFlight** 按 §2 的两个独立来源之一继续；整轮默认是正式 Release 来源的 `platform=both`。若不发布 Satelite/TF，分别写未选原因；不得把「内核已发布」写成整轮完成。

**交接文件**写 `docs/releases/RELEASE-<版本号>-HANDOFF.md`（`testing` 上的文档提交，保持冻结 tag 不动），并从 [发布事实模板](../KNOWLEDGE/REFRESH.md#正式发布必做) 更新 `KNOWLEDGE/modules/ci-release.md` 的发布事实块、版本页和 [版本索引](../KNOWLEDGE/releases/README.md)。至少记录：版本/tag 剥离 SHA、Release URL 与回读时间、附件及校验和读取结果、批准记录、Kernel release run/attempt、Android/Apple 身份、Satelite 链接/tag/客户端 SHA/run、TF 来源/平台/构建号/ASC 状态；未验边界保留。发布事实以正式 tag 为准；**不要预先写下一个未发布版本的发布事实**。当前最新公开 `v0.1.67`，本候选 `0.1.68` 尚未发布。

收尾只读检查（在有完整历史的树）：

```powershell
python scripts/ci/check-knowledge-facts.py
python scripts/ci/check-release-pages.py
git diff --check
```

最后记录实测耗时：从开始准备到整轮验收的总墙钟、最终正式编排、失败/排队、人工排障、Satelite 与 TF 完成时间；没有起点就写未知，不把成功 run 的时长当整轮耗时。历史教训只读参考：v0.1.45/v0.1.46 的 28:17/28:38 只是成功 run 时长，用户经历包含失败重建；v0.1.58 的 race 阻断与 TF 工具缺陷、v0.1.46 的 attempt 身份错误、v0.1.67 的空正文→TF 失败都在 [RELEASE-PLAYBOOK](RELEASE-PLAYBOOK.md) 和版本记录中保留为历史，不当成当前步骤。

---

## 附录 A. 当前候选检查与读回

这些是失败时的依据和发布前的可选读回，不需要每一次都重新执行；**不要用旧 SHA 的绿色替代当前候选**。

### A.1 版本占用与候选读回的准确命令

```powershell
git -C <主仓> ls-remote --tags origin
gh release list -R Piggy-Cat-bit-shadow/JiejieBox --json tagName,isDraft,isPrerelease
git -C <主仓> ls-remote --tags origin 'refs/tags/release-approval/*'
```

三条都要带 `origin`（最后一条漏 `origin` 会把 pattern 当仓库路径并报退出 128，看起来像“没有记录”）。冻结之前按正式 tag、GitHub Release（含草稿与预发布）、审批 ref、保留候选和在途记录共同判断占用；命中就顺延版本，原 tag/Release/资产保留。`release-prepare` 的默认 `dry_run=true` 不提交/推送新候选，不能把 changed=true 的预冻结 HEAD 当最终 SHA 的证据；它只有在当前远端 HEAD 未变化或显式 `candidate_sha` 的只读核验中才读回真实既有候选的 plan，不产生新证据（见附录 A.8）。

### A.2 锁、gitlink 与 ABI 检查

最终候选上确认 `release/source-lock.json` 是自洽的快照：

```powershell
git submodule update --init --recursive
python scripts/ci/release-freeze.py verify --lock release/source-lock.json --strict
git ls-tree HEAD clients/apple clients/android clients/desktop
```

锁定当前是 **13 个 Go 模块 + 29 个 Cronet native 模块（两档 SHA）+ 3 clients + 1 nested dashboard**；不要把诊断数字复制成第二份权威，读 `release/source-lock.json` / `release/dependencies.json`。Cronet 的 `go` 是发布消费线，`main` 是源码/原生生产追溯；`controlled` 的 29 个本机模块不会被 preparation 移动。`report` 的 Desktop/dashboard 只报告滞后，不自动重写；改 Dashboard 先改 Desktop 再冻结父仓。

Apple/Android pin、Libbox API 或调用方改变时，`--pin-only` 不能替代真实编译。先做目标客户端 ABI/类型检查；例如 Apple：

```powershell
scripts/ci/check-libbox-abi.sh --client-root <Apple checkout> --skip-pin
```

最终候选再 `scripts/ci/check-libbox-abi.sh --pin-only`；同时看客户端实际 iOS/macOS 编译结果，而不是只看语法探针。旧 v0.1.42 preparation 曾用 `git add -A` 让暂存的新 gitlink 被旧 checkout 覆盖；现在以 committed HEAD 的 `git ls-tree` 为准，实际子模块检出与锁不一致就停下。

### A.3 Android AAR、绑定与确定性写入入口

`release/JIEJIE_VERSION`、`go.mod`/`go.sum`、两个 AAR workflow、参与 AAR 的 Go/C 源和客户端 NDK 都是 AAR 输入；只改版本号就使旧 producer 字节失效，不能沿用旧锁定产物。`controlled` Cronet 本机库则是另一层，不能为了追版本重编 Chromium。

当前候选有便宜的预检（E05）和从真实 producer 材料生成 P → C → B 的确定性入口 `bind`（E06）：

```powershell
git submodule update --init clients/android
python scripts/ci/android-libbox-binding.py preflight --root . --client-tree clients/android --json
```

- `bound`：继续完整的 producer 字节与输入链校验；`stale/pending-production` 表示源码/版本/NDK 输入已越过冻结 producer，preflight 只给缺的 ABI/下一生产入口，**全量 binding 被跳过不是 PASS**；结构/锁/ABI/attempt 错误是 FAIL。
- 只有元数据（`release/android-libbox-binding.json`、`release/source-lock.json`、文档、测试等非 AAR 输入）变化时不需要新 producer；版本、Go/C 源、两个 AAR workflow、参与构建的配置或客户端 `ndkVersion` 变化则必须重建。按下列顺序，不要手工把摘要改成“能过”：

1. 改版本/源码并提交到 `testing`；在**最终候选**上重新派发受影响的两个 AAR producer（`producer_run_id` 留空才会真实重建）：`gh workflow run android-core-arm64.yml -R $repo --ref testing`、`gh workflow run android-core-x86_64.yml -R $repo --ref testing`。
2. 下载两个 run 的产物，并保持 `gh run download` 的目录结构（目录名就是 artifact 名，bind 据此还原 artifact identity；把 AAR 拷到别的目录会被拒绝）：`gh run download <arm64 run> --dir <arm64-bundle>`、`gh run download <x86 run> --dir <x86-bundle>`。**`bind --write` 还强制要求两个 ABI 各自的真实 GitHub 生产证据（run、artifacts 列表和实际 artifact zip 的内容）**：可加 `--fetch-evidence`，让 bind 用已登录的 `gh api`（只读）按 producer manifest/record 中的 run id 读取 run 对象与 artifacts 列表，并下载每个 artifact 的 `actions/artifacts/<id>/zip` 到 `--artifact-zip-dir`（或临时目录）；也可把 `gh run view <id> --repo $repo --json databaseId,attempt,headSha,workflowPath,status,conclusion` 与 `gh api repos/$repo/actions/runs/<id>/artifacts` 的输出保存后用 `--arm64-receipt`/`--x86-receipt` 传入，并把 `gh api repos/$repo/actions/artifacts/<id>/zip` 输出保存为 `<artifact-zip-dir>/<artifact-name>.zip`。bind 核对 run id/attempt/head SHA/workflow/status=completed/conclusion=success、每个应有 artifact 的 name/正整数 id/`expired=false`/未来 `expires_at`/size/`sha256:<hex>` digest/`workflow_run` 身份与 URL-id 一致性；并核对 **zip 实际字节**：zip 的 sha256 必须等于 API digest、大小等于 `size_in_bytes`，安全校验成员（拒绝路径穿越/绝对路径/反斜杠/符号链接/非普通文件/加密/重复/额外/缺失成员，不落盘解压）后逐文件逐字节等于本地 bundle 的 manifest/provenance/BUILD-RECORD/SHA256SUMS/AAR。缺任一 ABI、缺 run 或 artifacts、缺 zip 或内容不符、失败/在途/过期/错 artifact 一律拒绝，且在写 C 之前就拒绝，不落任何 client/root。
3. 预览（默认不写任何文件、不提交；建议带 `--fetch-evidence` 或完整 receipts + `--artifact-zip-dir`）：`python scripts/ci/android-libbox-binding.py bind --root . --client-tree clients/android --arm64-bundle <dir> --x86-bundle <dir> --fetch-evidence [--artifact-zip-dir <zip-dir>]`。它校验真实 manifest/provenance/BUILD-RECORD/SHA256SUMS 与实际 AAR 字节、版本、run/attempt、artifact 名、ABI/profile/build tags/NDK、producer 提交与当前候选树的 AAR 输入摘要是否相同，并要求当前 binding/consumer 链完整、工作树只有 bind 自己的文件有改动；随后报告将写入的 12 个 lock 字段、binding 字段与 `evidence`（含逐 ABI 的 run、artifact ids、zip sha256/members）。`stale/pending-production` 表示需按第 1 步重建并重新下载；`rejected` 是材料/结构/证据/zip 内容错误。**不带 receipt 或 zip 的离线预览仍可用，但状态是 `unverified-preview`（`preview_only=true`、`write_allowed=false`，exit 1），明确不是已验证的生产链，也不能用于 `--write`。**
4. 确认预览且 evidence 为 verified 后加 `--write`：bind 先写并提交 `clients/android/libbox.lock.properties`（主六键与六个 `*X8664` 键，保留原注释）为 C，再更新 `release/android-libbox-binding.json`（producer、additional_producers[0]、consumer、build_inputs 及派生摘要）、根 `clients/android` gitlink、`release/source-lock.json` 并提交为 B；随后从 Git 回读并运行 preflight、带 producer 字节的 `verify`、额外 ABI 校验与 lock-vs-manifest checker。**它不会 push**：先 push 客户端提交 C，再 push 根提交 B。重复执行同一输入（同一份已验证 evidence）不产生新提交；若 C 已提交而 B 未落盘（中断/部分失败），重跑用同一真实材料 + 已验证 evidence 只补 B。`rebind` 仍只重算派生字段，且拒绝“树已越过 producer”的旧 AAR，不要用 `rebind` 代替 `bind`。
5. `selector_proof` 不由 bind 写入或伪造：需要覆盖证明时，由 binding workflow 在真实双 profile `covers --require-native --require-embed` 之后产出 `selector-proof.json`（`android-selector-proof-<sha>` artifact，并打印 `SELECTOR_PROOF_V2=<digest>`），再由 `record-coverage --proof <file> --fetch-evidence` 采纳；preflight `--check-evidence` 会核对 run/attempt/job/covers step 和日志 marker。proof 缺失/stale/未验证时 workflow 会重算 covers，bind 只在报告里列出下一步。

### A.4 批准环境与读回

**一次性设置（仓库所有者，需 GitHub 管理权限）：** Settings → Environments 创建 `release-approval`，Required reviewers 加授权审核人（建议勾 Prevent self-review）；建议 Deployment branches 只允许受保护分支。设置不在仓库里，本专项不修改这些权限。

批准（由审核方对最终候选；`reviewSource` 写审核来源）：

```powershell
gh workflow run release-approval.yml -R $repo --ref testing -f "version=$version" -f "candidate_sha=$candidateSha" -f purpose=candidate -f verdict=pass -f "review_source=$reviewSource" -f "satelite_version=$sateliteVersion"
```

它当前要求同候选的 `Verify`、`Release contract verification` 与 `native-macos.yml` 最新 attempt 都是 passed（native 的两个必跑步骤都必须 completed success，skipped 拒绝），并绑定 `source_lock_blob`。记录还写入 `workflows: [kernel-release.yml, apple-testflight.yml]` 与 `client_plan`：`ios_testflight`/`macos_testflight` 要分别覆盖所选平台，Satelite 按本轮范围写版本或 `excluded`。Apple TF 的 `authorize` 会拒绝缺 `apple-testflight.yml` scope 或缺对应平台条目的旧记录；只有 `kernel-release` 的计划覆盖不等于 TF 授权。读回：

```powershell
git ls-remote --tags origin "refs/tags/release-approval/v<version>"
bash scripts/ci/release-approval.sh check --candidate <sha> --version <x.y.z>
bash scripts/ci/release-approval.sh print-required --version <x.y.z> --candidate <sha>
```

恢复已有 tag 的批准（由审核方在同一个 `release-approval` Environment 批准；需要先取得上面 `release.yml` dry run summary 的 `bundle sha256`）：

```powershell
gh workflow run release-approval.yml -R $repo --ref testing -f "version=$version" -f "candidate_sha=$tagSha" -f purpose=recovery -f "bundle_sha256=$bundleSha256" -f verdict=pass -f "review_source=$reviewSource" -f "satelite_version=$sateliteVersion"
git ls-remote --tags origin "refs/tags/release-approval/recovery-v<version>"
bash scripts/ci/release-approval.sh check-recovery --candidate <sha> --version <x.y.z> --tag "v<x.y.z>" --bundle-sha256 <sha256>
```

批准后候选 SHA、版本、锁或范围变化都要重新审核；同一版本已有批准记录就按实际状态处理，不要覆盖。审批 writer 与所有发布/恢复入口读取即时最新 attempt 的 `evidence-state`；同 SHA 后续失败、取消或在途会撤销此前绿色，`release.yml` 与共享 publisher 在恢复的写入前及 promote 前都会重查，不能靠手改记录或挑旧 run 弥补。**审批写入仍只接受独立的 completed run，不接受 kernel run 的 in-run child 作为授予批准的来源**；E09 的 in-run 恢复只适用于已持有有效批准的候选，由 `stage` 按 `PIN_COVERAGE_JOBS` 严格核对通过的 Verify child jobs；native-macos 没有 in-run producer，必须另有最新成功。E04 最终 strict pin gate 位于 `stage` 最前，失败/取消/在途都不会被打包。

### A.5 公开发布契约

公开资产清单的唯一权威是目标提交 `scripts/ci/release-artifacts.sh::public_asset_names()` 与 workflow 开关，不抄数量。当前公开面含 Linux/macOS CLI、Windows core、Android AAR、Apple Libbox、Windows 安装器、自签 unsigned IPA，以及开启 SFA 时的两个签名 APK 与 version metadata（以实际开关为准）。**macOS GUI DMG 不在公开 Release 资产内**；仍可是开发/验证产物，塞进 staging 会被 `check-upload` 拒绝。Satelite 的独立 APK 不在这个清单。发布前用目标提交脚本生成 expected-assets 核对名称，不为追求固定数量删掉真实平台或消费验证。

### A.6 发布前定向检查（按改动/失败使用）

| 场景 | 先做什么 | 保留的教训 |
|---|---|---|
| 每个最终候选 | `check-upstream-retirement.py`、`check-knowledge-facts.py`；账本漂移先重新生成并审阅差异再复检 | 0.1.46 marker/测试计数过期；不能用 Verify 绿替代 ledger |
| Android AAR | 先 preflight，再回读绑定和覆盖的 producer；记录双 ABI | 锁摘要一致只说明指向同一绑定；输入摘要不一致要逐文件核对，真实改输入才重建 |
| Apple pin/ABI/调用方改变 | `--skip-pin` ABI + 真实 iOS/macOS 编译；已有同源成功证据时不重跑无差异生产 | 0.1.44 pin-only 不能替代 Swift 类型/链接；0.1.45 到整轮才发现类型/调用错误 |
| 生命周期/事件/并发改变 | 相应 headless/目标平台 smoke；对受影响用例有界重复、改变 CPU 并发、等业务完成条件 | 0.1.45 实例身份、0.1.46 DNS 收集器；不能只延长 sleep/碰运气重跑 |
| Apple/Desktop 作业重跑 | 先查 resolver identity、Libbox manifest、consumer 的 run_id/attempt | 0.1.46 failed-only 混用 attempt；0.1.46 macOS runner 容量错误不要用重开整轮掩盖 |
| 发布工具/检查器失败 | 看失败用例、真实 workflow 与同 SHA 独立运行，修复检查器后重新验证再自由冻结 | v0.1.44 `grep -v | grep -q` SIGPIPE 假红；stale 测试不能当真实失败/无害 |
| 同类 race 复发 | 对受影响用例定向重复、留原始失败；参考历史 DNS 例 | v0.1.58 两次 race 阻断说明采样与启动期竞态；绿色重跑不抹掉首轮失败 |

只读参考命令示例（有相关改动或复发才用，不要求每版跑全仓压力）：

```powershell
go test -run '^TestFastestWinExpiryTriggersReelection$' -count=1000 '-cpu=1,2,8,32' -failfast -timeout=90s ./dns/transport/group
```

### A.7 生产/消费读回表（按本轮范围填，不是额外清单）

| 面 | 生产者 | 消费 / 读回 |
|---|---|---|
| 内核源码 | `testing` 上的最终候选 SHA | `git ls-remote origin refs/heads/testing`；`source-lock`（13 Go + 29 native + 3 clients + nested） |
| Android AAR | 冻结的 ARM64/x86 producer run；K 发布时消费冻结者 | `android-libbox-binding.py preflight/verify`、producer manifest、双 ABI 摘要；SFA APK 打包后核对实际 libbox |
| SFA / Satelite APK | SFA 是父仓 `sfa-apk-release` 的签名生产；Satelite 是独立仓自己的构建 | 两者各自读回签名、版本/版本码、实际 ABI 与公开资产；内核锁不为 Satelite 背书 |
| Windows Desktop | `clients/desktop` + 安装器 | 安装器绑定版本/源码/工具/desktop 来源；`check-desktop-source-identity.sh`；runtime audit 独立 |
| Dashboard | 子仓冻结 → Desktop 嵌套 gitlink | 先冻 Dashboard，再更新 Desktop 并读回；父仓不重造其提交 |
| Apple Libbox / 自签 / TF | `client-apple.yml` 的 Libbox 产物；TF 两来源分别读回 | `apple-libbox-artifact.sh`、Libbox manifest、ASC 自身状态；`source=release` 与 `source=candidate` 不互相冒充 |
| Cronet / naiveproxy | 现成 native 发布代次 + Go-only 发布线 | `release/dependencies.json` 的 `controlled`；核对 `go` 伪版本、29 模块两档 SHA、五目标字节与 consumer replace；匹配才复用，真 native 输入改变才重评生产 |

### A.8 Release preparation plan 与状态读回

`release-prepare` 的 plan 文件是 `build/release-prepare-plan.json`，同时写入 run summary 的 **Release preparation plan**，并由 `release-candidate-evidence` artifact 上传（同一 artifact 还含 `evidence-state.json`、`pin-coverage.json`、`candidate-validation.json`、`pinned-upstream-report.json`、source-lock-before、changed-files；保留 30 天）。preflight 成功后即使后续 evidence/validation 失败也会生成并上传，`flow_status` / `candidate_validation` 会记录失败；preflight 失败，或被禁用的 `create_tag=true` legacy guard 拒绝时，不生成计划，直接看该步骤错误。

```powershell
gh run view <run-id> -R $repo --json status,conclusion,headSha,url
gh run download <run-id> -R $repo -n release-candidate-evidence -D <dir>
$plan = Get-Content <dir>\release-prepare-plan.json -Raw | ConvertFrom-Json
$plan.overall_state; $plan.next; $plan.next_action
$plan.candidate_sha; $plan.pinned; $plan.dry_run
$plan.needed_evidence | Format-Table workflow,decision,run_id,run_attempt,run_status,run_conclusion,next
$plan.strict_pin_coverage; $plan.candidate_validation; $plan.upstream_observation; $plan.problems
```

`overall_state` 只有四个固定值，必须按它而不是 job 颜色/exit code 决策：

| overall_state | 含义与操作 |
|---|---|
| `ready` | 有真实候选；strict candidate validation passed、`flow_status=success`、`needed_evidence` 的 Verify 与 Release contract verification 都 passed、strict pin coverage passed。`next_action=request-release-approval`。仅表示可进入受保护审批，不包括 `native-macos` 证据或批准本身，也不创建 tag/Release。 |
| `pending-production` | 还没有真实候选（例如 dry-run 发现 pin 会变，预冻结 HEAD 不是候选）。`next_action=produce-candidate`；审阅后按 §1 首次准备用 `dry_run=false, create_tag=false` 产生并推送候选，再读回。不是 PASS。 |
| `pending-verification` | 候选存在，但所需 evidence 为 pending/missing，或 strict pin coverage 为 pending/not-evaluated。`next_action=obtain-verification`；等最新 attempt、按 next 补齐后重读，不得借旧 SHA/旧 attempt 的绿。不是 PASS。 |
| `failed` | 真实 evidence failed/skipped/cancelled、candidate validation 或 `flow_status` 失败、SHA/version 不匹配、输入损坏等。`next_action=fix-blocking-failure`，CLI exit 1；先按 `problems` / `next` 修。 |

补充字段：

- `needed_evidence[]` 是两个必需 workflow（Verify、Release contract verification）的逐项读回，`decision` 为 `passed` / `pending` / `failed` / `missing`，带真实 `run_id`、`run_attempt`、状态、结论和 `next`；必须看最新 attempt，不能挑旧绿。
- `candidate_validation` 是固定候选的 strict lock/流程验证结果（`passed` / `failed` / `not-evaluated`）；`strict_pin_coverage.decision` 为 `passed` / `failed` / `pending` / `not-evaluated`（只读，不回填 `release/pin-runs.json`）。有真实 candidate 但 validation 缺失也判 failed，不会被历史证据绿掩盖。
- `upstream_observation.behind_updates` / `release_blockers` 只是当前上游 tip 的只读观察，不改变固定 SHA/锁，也不改变 `overall_state`；不要拿它触发 pinned 候选的 apply。
- `next_action` 的四个值为 `request-release-approval` / `produce-candidate` / `obtain-verification` / `fix-blocking-failure`；`overall_state` 为 pending 时 helper 仍可 exit 0，只有 `ready` 可进入后续审批流程，`failed` exit 1。`flow_status` 记录作业自身状态，后置验证失败会强制 plan failed，历史 CI 绿不能覆盖。

---

**维护说明。** 本页的现状入口保持在 §0–§5；A 节是可操作的细节与事故索引。历史事故原文和日期事实继续保存在 [RELEASE-PLAYBOOK](../docs/RELEASE-PLAYBOOK.md)、[发布事实](../KNOWLEDGE/modules/ci-release.md) 与逐版交接，不在本页重写“当前”。
