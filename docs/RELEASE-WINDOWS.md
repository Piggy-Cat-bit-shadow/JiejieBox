# Release 构建指引

**发布请求的默认范围**。「按 Release 指引发布」指整轮发布，包含内核正式版、Satelite 签名 APK，以及同版的 iOS 和 macOS TestFlight。先公开并验收内核，再由同一执行者主动启动 Satelite 和第 4A 节的 TestFlight，两者可以并行。整轮发布请求已包含派发 TestFlight 的授权，无需等用户另行发指令。只在用户明确缩小范围时跳过相应部分，并在交接中注明。

发布前先核对远端 `testing`、目标版本和本轮候选，再按第 3A 节取得该候选的发布批准。历史交接见[版本记录](releases/)，例如 [0.1.59 交接](releases/RELEASE-0.1.59-HANDOFF.md)。知识库基线用于查证过去的发布和验收范围，正式发布以本轮 preparation 确认的候选 SHA 为准。

**正式发布包含本版知识刷新。** 发布执行人按[知识库刷新指引](../KNOWLEDGE/REFRESH.md#正式发布必做)从准备阶段持续记录到第 5 节交接，无需另行发起刷新任务。发布批准、构建和分发仍按本文执行。

## 1. 锁定本轮候选

从 [调查基线](RELEASE-PLAYBOOK.md) 查旧事故和证据。每次记录本轮 Git SHA、对照基线和观察时间。检查基线到目标提交的 workflow、发布脚本、依赖声明、客户端 gitlink 与产物差异。当前构建入口见 [Kernel release](../.github/workflows/kernel-release.yml)，公开资产契约见 [release-artifacts.sh](../scripts/ci/release-artifacts.sh)。以候选源码为准。

**版本占用与跳号。** 冻结前按远端正式 tag、GitHub Release（含草稿与预发布）、审批 ref、已保留候选与在途发布记录核定目标版本；目标号已被占用时**顺延到下一个未占用号**，并在交接里记录原因。原有 tag、Release 与制品一律保留，不覆盖、不复用。占用判断与冻结使用同一个读回入口，三条命令都要写全参数：`git -C <主仓> ls-remote --tags origin`、`gh release list -R Piggy-Cat-bit-shadow/JiejieBox --json tagName,isDraft,isPrerelease`、`git -C <主仓> ls-remote --tags origin 'refs/tags/release-approval/*'`。最后一条**不能省 `origin`**：`git ls-remote 'refs/tags/release-approval/*'` 会把 pattern 当成仓库路径，直接 `fatal: ... does not appear to be a git repository`（退出 128），看起来像"没有记录"。三者任一命中即视为占用。

- 核对主仓 `testing` 上的 `release/JIEJIE_VERSION`，确认目标版本的远端 tag 与 Release 尚未占用。版本已正确时直接准备候选，需要改版本时才更新该文件并提交到 `testing`。Release preparation 会按实际依赖生成 `release/source-lock.json`。
- **准备版本知识页。** 按[版本页模板](../KNOWLEDGE/releases/TEMPLATE.md)从上一正式版对比到候选，冻结后固定 SHA。逐仓核对主仓、实际消费的依赖和客户端，列出受影响模块、默认值和升级风险。草稿与正式索引分开，换候选时重新核对。
- **提前准备面向读者的版本说明。** `.github/RELEASE_NOTES.md` 按现有自动发布契约保持空文件，但这不代表公开 Release 页面应一直空白。按根目录 `CHANGELOG.md` 的既有排版起草本版内容；正式构建通过、附件公开并回读后，把同一版说明写入 `CHANGELOG.md` 和 GitHub Release 正文。发布后的文档提交不移动已冻结 tag。
- 对照 `release/dependencies.json` 声明的消费分支和策略，核对根和 test 模块、Apple/Android/Desktop gitlink、嵌套 dashboard 及 Cronet native provenance。Cronet 的 Go 模块和原生库对照发布分支 `go`，源码分支 `main` 用于追溯上游输入。按 `update`、`controlled`、`report` 策略处理差异，记录采用或保留理由。dashboard 更新先进入 Desktop，再冻结主仓。Cronet 原生库更新走受控重建和字节校验。
- **核对 pin 的执行证据。** `release/source-lock.json` 证明冻结版本与源码一致；`release/pin-runs.json` 的 `parent_runs` 只是历史审计/静态一致性记录（包括 workflow 为 Verify 的行），不能单独作为最终覆盖。新 pin 的第一次 Verify 只执行 preflight：它不传 `--evidence`，静态检查通过后输出结构化 `PENDING`（pin 摘要、缺少的可信 Verify 运行证据和后续入口）并让本次编译、race 与消费测试继续；观察不实、错 pin、未登记依赖、不实的既有记录等静态错误仍失败。**不要再为补 `parent_runs` 新建提交。** Verify 结束后，release preparation、审批、tagged recovery 与 kernel-release 的严格出口会调用 `release-artifacts.sh pin-evidence` 从 GitHub 读取该候选最新 Verify run 的 attempt/jobs/关键步骤，在该 run 提交重读 source-lock 重算 pin 摘要，再由 `check-pin-runs.py --at <sha> --repository <owner/repo> --evidence <file>` 验证；缺失可信证据时 strict 即使看到历史 Verify 成功记录也必须拒绝，没有历史豁免。缺失、在途、失败、取消、跳过、错仓、错 workflow、错 SHA、错 attempt 或同 SHA 后续新失败都会阻断。严格出口不依赖向 `release/pin-runs.json` 补录提交；历史记录仍按原格式读回并审计。preparation 前移 pin 时会把同一次 resolve 的观察同步到被移动 pin 的 `observed_tips`，随后用新候选的 Verify。离线 strict 必须传 `--evidence <pin-evidence.json>`，默认绑定当前 HEAD；`--at <sha>` 绑定指定候选；`--preflight` 用于查看 `PENDING` 报告，浅克隆可加 `--fetch-missing`。不能借用旧 SHA 的绿色运行。
- 运行 `python scripts/ci/check-knowledge-facts.py`，检查知识库入口、版本、source lock 与报告索引的一致性；该门禁不替代协议互通、设备或发布产物验证。
- 在正式构建前运行 Release preparation，**同时指定 `dry_run=false` 和 `create_tag=false`**，取得最终候选提交。该运行会前移仅落后的 update pin、重新生成锁文件、在有变更时提交推送，并等待最终 SHA 的门禁。默认 `dry_run=true` 只生成报告，不会更新 pin 或锁文件；不能把它的起始 SHA 当成最终候选。分叉的 pin 会提前失败，须先查明并处理。若 Apple 客户端修复尚未进入父仓 `clients/apple` gitlink，此步不可跳过。

```powershell
$repo = 'Piggy-Cat-bit-shadow/JiejieBox'
gh workflow run release-prepare.yml -R $repo --ref testing -f dry_run=false -f create_tag=false
```

- **在最终候选提交上复核锁和 gitlink。** 在干净检出执行 `git submodule update --init --recursive`、`python scripts/ci/release-freeze.py verify --lock release/source-lock.json --strict`，并用 `git ls-tree HEAD clients/apple clients/android clients/desktop` 对照锁文件。v0.1.42 的 preparation 曾用 `git add -A` 把已暂存的新 gitlink 覆盖成旧 checkout。发现不一致时先修候选，确认根仓提交和子模块实际检出与锁文件一致，再启动正式构建。参见 [v0.1.42 交接记录](releases/RELEASE-0.1.42-HANDOFF.md)。
- **在 preparation 可能前移 Apple gitlink 时，先比较跟踪分支头与 `scripts/ci/check-libbox-abi.sh` 的已验证 Apple SHA。** v0.1.44 首次 preparation 前移 gitlink 后因 ABI 常量仍指向旧客户端而失败，且尚未推送候选。旧 gomobile `probe-accessors.py` / `libbox-abi-contract.tsv` 与 Apple ObjC probe 已随 sing-ffi 迁移退役；先对目标客户端运行 `scripts/ci/check-libbox-abi.sh --client-root <Apple checkout> --skip-pin`，它会核对 `experimental/libbox/ffi.json`、`go tool sing-ffi build --dry-run` 以及客户端的 `Frameworks/Libbox` SwiftPM 包和新 API 符号，结合客户端差异核对 Libbox 消费者，再更新已验证 SHA；重新运行 preparation。最终候选上仍要跑 `scripts/ci/check-libbox-abi.sh --pin-only`。改动 Apple workflow、Libbox 消费者或 TF 参数时，在正式构建前跑 `scripts/ci/test-apple-beta-publish.sh`，确认回归断言跟上实现。
- **确认最终候选有同一 SHA 的 Verify 与 Release contract 成功运行。** 从 preparation 日志读取 `candidate commit`。工作流推送、路径过滤或 `[skip ci]` 都可能让自动运行缺席。若缺失，先确认远端 `testing` 仍指向候选，再手动派发缺失的 `verify.yml` 或 `release-contract-verify.yml`。回读运行的 `head_sha` 和必需作业结果，全部成功后重跑 preparation。即使候选相对上次绿色运行只改了文档，也要使用候选自身的运行记录。
- **Darwin 原生用例和完整发布单测都要在批准之前跑这条腿。** `Verify` 在 `ubuntu-latest` 上跑，从不编译 Darwin profile（`with_naive_outbound` 需要 CGO 与 macOS 工具链），所以 Naive UoT 的原生用例过去只在正式构建里跑过：`49123177928` 与 `49134014954` 两次正式运行都在批准之后才被这条腿拦下，`stage`/`publish` 全部 skipped。现在 `release-approval.yml` 的必需证据是 `native-macos.yml`，流程是：候选 → `gh workflow run native-macos.yml -R $repo --ref testing`（一个 macOS runner，同时跑 Naive UoT 两个原生用例 `-count=3` 和 `client-macos.yml` 发布时同一套 `Darwin/arm64`、`CGO_ENABLED=1`、`release/DEFAULT_BUILD_TAGS` 完整单测包列表，包含 `protocol/hysteria2`，并同步 `GOPRIVATE`）→ 绿了再写批准记录。批准记录会读回同一候选、同一 attempt 的 macOS job 和两个必跑步骤结果，明确拒绝 skipped/failed；`scripts/ci/test-native-macos-release-gate.py` 负责防止包列表漂移、禁用 job/步骤、零命中 `-run` 和缺少 `GOPRIVATE`。正式发布仍保留 Verify 与 macOS 检查，重试失败 job 只作恢复并保留首轮失败证据。

- **Android AAR 的重绑顺序：改号 → 双 ABI 重建 → rebind → 客户端锁 → verify。** `release/JIEJIE_VERSION` 和 `go.mod`、`go.sum`、两个 AAR workflow、任何 Go 源一样是 AAR 的**输入**，所以"只是把 0.1.60 改成 0.1.61"就已经让冻结的 AAR 失效（`constant.Version` 在字节里），不能沿用旧 producer。顺序固定、不可跳步：
  1. 改 `release/JIEJIE_VERSION` 并提交到 `testing`；
  2. 在**最终候选**上重派两个 producer（`producer_run_id` 留空才是重建）：`gh workflow run android-core-arm64.yml -R $repo --ref testing`、`gh workflow run android-core-x86_64.yml -R $repo --ref testing`；
  3. `git submodule update --init clients/android`（`rebind` 从对象库读客户端锁，没有该 checkout 会直接 refused），然后 `python scripts/ci/android-libbox-binding.py rebind --root . --rev HEAD` —— **不带 `--write` 只报告差异**；确认差异与预期一致后加 `--write` 落盘。它只重算派生字段（`consumer.lock_sha256`、`build_inputs.source_digest/source_count`、`build_inputs.digest/count`、`additional_producers[*].build_inputs`），**不产生任何字节**；
  4. 在 `clients/android` 写 `libbox.lock.properties`：`coreCommit`、`coreVersion`、`coreRunId`、`coreRunAttempt`、`libboxSha256`、`libboxLegacySha256`（x86_64 用对应的 `*X8664` 六个键），并把 `release/android-libbox-binding.json` 的 `producer.*`／`additional_producers[0].*` 换成新 run；
  5. `python scripts/ci/android-libbox-binding.py verify --client-tree clients/android --manifest <manifest.json> --aar <libbox.aar> --aar-legacy <libbox-legacy.aar>` 直到全 PASS（不给 `--manifest` 时该项只报 NOTE，不算通过）。
  **哪些改动会移动输入摘要**：会 —— `release/JIEJIE_VERSION`、`go.mod`、`go.sum`、两个 AAR workflow、任何参与 AAR 的 Go/C 源（含根包与 `common/jni`、`common/certificate` 这类 cgo 源），以及客户端 `gradle.properties` 里的 `ndkVersion` 取值；不会 —— `release/android-libbox-binding.json` 自身（它是元数据）、`release/source-lock.json`、`release/` 下其余文件、`scripts/`、`docs/`、`KNOWLEDGE/`、`e2e/`、`test/`、`clients/`（除 NDK 取值）、非 AAR 的其它 workflow、`.md/.txt/LICENSE` 与图片。**两个陷阱**：① 改 `scripts/ci/android-libbox-binding.py` 的选择规则本身不会移动字节，但会改变**重算出来的**摘要（0.1.61 之前就是在 `KNOWLEDGE/` 上踩了两次，选择器一变，旧绑定立刻"过期"）；② 凭"只改了文档"就去复用旧 producer 是这类失配的常见来源。
- 重新枚举本轮公开附件。当前是 Linux amd64、macOS arm64 CLI、Windows amd64 core、Android ARM64 AAR、Apple Libbox、Windows x64 安装器、自签 unsigned IPA 和 SHA256SUMS（SFA 打开时再加两个 APK 与 versionmetadata）。新增或移除产物时同时更新编排、产物契约和验收：名字由 `release-artifacts.sh` 的 `public_asset_names` 派生并进入 `SHA256SUMS`，缺失会失败，契约外文件也会失败。**macOS GUI DMG 不在公开附件里**：它仍由 `client-apple.yml` 的 macOS 作业构建与校验（`scripts/ci/verify-apple-signed-artifact.sh`），也是本机可用的开发产物，但不再是任何一次 Release 的附件；把 `.dmg` 放进暂存目录会被 `check-upload` 拒绝（按扩展名拒绝，不只是"未知名字"），因此重新纳入需要单独的产品裁决与候选。Android AAR 与独立仓 Satelite APK 分别记录。

### 正式构建前的检查与止损

先用便宜、定向的检查排除已知问题，再占用整轮平台构建。**Verify / Release contract 通过不等于所有平台冒烟与维护账本都通过。** 为本轮记录“候选 SHA、检查、成功 run 或本地结果、未覆盖项”，有已知阻断时不启动正式编排。

| 检查时机 | 前置动作 | 对应教训 |
| --- | --- | --- |
| 每个最终候选 | 完整 Git 历史下执行 `python scripts/ci/check-upstream-retirement.py` 与 `python scripts/ci/check-knowledge-facts.py`；账本漂移先用 `python scripts/ci/upstream-retirement-batch2.py --write` 重生成、审阅差异，再复检 | 0.1.46 marker 行号和测试文件计数过期；该门禁在独立 Maintenance ledger 中，不能用 Verify 绿色替代 |
| 每个最终候选的 Android AAR | 初始化 Android 子模块后运行 `python scripts/ci/android-libbox-binding.py verify --client-tree clients/android`。核对候选输入摘要（源码和 NDK）、客户端锁及冻结生产者。在覆盖当前绑定的 `Android libbox binding` 运行中回读双 ABI 的生产记录和 AAR 校验结果 | 客户端锁摘要一致只证明它指向同一份绑定。若输入摘要不一致，逐文件核对选择范围。归档文档若被误计入，先修正选择规则并复验。实际构建输入变化时，重新构建受影响的 AAR 并更新绑定与客户端锁 |
| Apple pin、Libbox API 或调用方改变 | ABI 探针之外，先取得实际目标客户端 iOS/macOS 编译证据；语法解析与 pin-only 不能替代 Swift 类型检查和链接。核对已有成功运行的源码与 pin，已有适用证据时不重复生产 | 0.1.45 到整轮构建才发现未穷尽分支、类型及绑定方法调用错误 |
| Native API、实例生命周期、事件订阅改变 | 在目标平台提前运行对应 headless 冒烟，包含独立 `run` 的 `SubscribeConnections` 初始快照；使用当前平台工作流中的实际命令 | 0.1.45 实例身份未初始化，直到 macOS 冒烟才报 `service is not running` |
| 并发竞速、选举、取消或相关测试改变；或最近出现同类失败 | 对受影响用例做有界重复运行，改变 CPU 并发度；等待业务完成条件而非请求已发出。修复后保留原业务断言 | 0.1.45 HTTP 竞速断言和 0.1.46 DNS 收集器同步缺陷；不能简单延长 sleep 或碰运气重跑 |
| 准备重跑 Apple 作业 | 先查 resolver 身份、Libbox manifest 和下游所需的 `run_id` / `run_attempt`，确定能否同一 attempt 消费 | 0.1.46 failed-only 重跑把 attempt 1 身份与 attempt 2 的库混用 |

DNS 历史故障的定向复检示例（有相关改动或复发时使用，不要求每版跑全仓压力测试）：

```powershell
go test -run '^TestFastestWinExpiryTriggersReelection$' -count=1000 '-cpu=1,2,8,32' -failfast -timeout=90s ./dns/transport/group
```

正式运行前查看当前同分支的排队/运行任务，复用适用的门禁证据，避免重复派发与并发组互相取消；只取消已确认被新候选取代的本轮任务。runner 容量无法由源码预检保证：超过约 10 分钟仍未分配 runner 时，核对 job 状态和 annotation，区分排队、环境失败与实际测试失败，记录等待时间；不要通过重复启动整轮构建抢资源。该时间是调查提醒，不是自动取消或完成承诺。

## 2. 从 Windows 启动

在有 Git 和已登录 GitHub CLI 的 Windows PowerShell 里执行其中一个入口。**正式运行前先完成第 3A 节的批准，并确认远端 `testing` 仍指向已批准的候选 SHA。** 仅构建验收可走 dry run。

```powershell
$repo = 'Piggy-Cat-bit-shadow/JiejieBox'
# 仅构建与验收
gh workflow run kernel-release.yml -R $repo --ref testing -f dry_run=true

# 一次运行完成构建、验收和发布
gh workflow run kernel-release.yml -R $repo --ref testing -f dry_run=false
```

发起后在 Actions 核对 run 的 `head_sha` 等于计划 SHA。只验收时用 dry run。已明确要正式发版时直接发起正式运行，避免例行先干跑再从头构建。dry run 不建 tag 或 Release，它的产物当前没有跨 run 晋升入口。

冻结检查通过后，源码与契约检查、Linux、macOS CLI、Windows core、Windows 安装器、Android AAR 和 Apple 作业并行启动。`freeze` 核对 source lock、嵌套 gitlink、远端分支关系、pin-runs 记录和 Android 绑定。回读 `release-pin-report` 确认分支关系和门禁结果。Android 作业复用绑定中冻结的 ARM64 生产者产物。Windows 安装器在候选模式绑定版本、源码、工具和桌面客户端来源。Apple 先固定客户端并构建一份 Libbox，iOS 验证与自签 IPA 随后消费同一次运行的库；macOS GUI（含 DMG）仍可经该作业构建与校验，但**不进入 Release 暂存**（`build_macos: false`），所以 DMG 生产者的缺失不会阻塞发布。Apple 的单平台手动入口用于诊断。

## 3. 内核正式版验收、恢复和交接

- 确认本次 run 的必需作业、stage 和 publish 均通过。产物与摘要校验由 Actions 完成。发布者只需在 GitHub 回读公开状态、tag 对应的提交、附件清单和发布正文。无需再次下载附件或在本地复算校验和。
- **公开页面必须有本版更新说明。** 当前 `Kernel release` 自动创建的 Release 正文为空；附件验收后默认从 `CHANGELOG.md` 取当前版本的概述和各节内容，去掉日志自身的版本标题后写入 Release 正文。
- 回读正文与本版日志草稿逐段核对，不能仅检查非空或用「略」占位。按 [REFRESH §43.3](../KNOWLEDGE/REFRESH.md) 建立[发布事实块](../KNOWLEDGE/modules/ci-release.md)，用正式 tag 校准版本页和索引。下游待回读项标明状态，按第 4、4A 节继续分发，无需等待整份知识页定稿。

- 暂时故障先检查产物与身份依赖，确认原成功产物可被新 attempt 合法消费后，才在同一 run 重跑失败 job；Apple 身份耦合按下一条处理。发布步骤中断时优先重跑 publish，使用已验证的 bundle。现有 draft 只补缺失的文件，若已有文件摘要不一致则停下调查。记录 queue、实际 job 时间和阶段间等待，按冻结至公开回读的墙钟时间衡量优化。
- **Apple Libbox 尚未产出时，局部重跑须同时重建发布身份。** `resolve the Apple client source` 上传的 `apple-release.json` 和 Libbox manifest 都绑定 `run_attempt`。v0.1.46 在 runner 容量失败后仅重跑失败 job，沿用了 attempt 1 的身份，却构建 attempt 2 的库，因 `Libbox run_attempt differs from the frozen release` 被正确拒绝。此时不能继续只重跑 Libbox；须重跑整次 `Kernel release`，或使用已确认能把身份解析与全部 Apple 下游放在同一 attempt 的恢复入口。需要修改源码时仍按下一条重新冻结和完整构建，不改写身份文件或放宽校验。详见 [v0.1.46 交接记录](releases/RELEASE-0.1.46-HANDOFF.md)。
- 需要改代码、pin 或工具时重新冻结并构建。若正式 tag 已指向不同提交，使用新版本。旧 tag 的历史恢复入口为 Release (tagged recovery)，按对应提交的工作流契约和产物来源恢复；该恢复入口不重新构建，要求同一提交已有成功的 self-sign 产物。缺少时先从同一 SHA 的 Apple client self-sign 入口取得产物，再运行恢复流程。这是历史恢复的前置条件，不是正常 `Kernel release` 的额外步骤。
- v0.1.44 的首轮正式构建在 `contract / release helper tests` 被误判阻断：测试用 `grep -v | grep -q` 查找 workflow 调用，`set -o pipefail` 下前一个进程偶发收到 SIGPIPE，虽然 `release.yml` 确实调用了 `evidence`。遇到类似失败，先核对失败用例、实际 workflow 文本与同 SHA 的独立契约运行；修复检查器后必须提交、重新运行门禁和 preparation，再启动新的正式构建。v0.1.44 还遇到 Verify 的并发测试丢失对端读取信号：确认是测试同步缺陷后修复，不能把测试失败直接当作可忽略的偶发错误。
- 交接记录应包含版本、tag 剥离后的完整 SHA、Release URL、公开资产和校验和、Apple SHA、Libbox 摘要、run ID/attempt、回读时间。内核验收后，立即按第 4A 节启动同版 TestFlight，同时继续第 4 节的 Satelite 发布。

## 3A. 正式构建前取得发布批准

任何内核正式写入之前，`Kernel release` 的 publish 作业会运行
`bash scripts/ci/release-approval.sh check --candidate "$GITHUB_SHA" --version "$APPROVAL_VERSION" --workflow kernel-release.yml`。
它只认一条记录：`refs/tags/release-approval/v<version>` 的**附注标签**，标签正文就是审核结论 JSON。
没有记录、记录指向别的候选或别的版本、`release/source-lock.json` 在审核之后变过、结论不是 `pass`、
证据不是该候选上的 completed success，任一条都会在**任何 tag、Release 或附件写入之前**中止，并打印
需要的下一步。树里放一个文件、工作流自己声明、手推一个轻量标签都不构成批准。

**一次性设置（仓库所有者，需 GitHub 管理权限）：**

1. 仓库 Settings → Environments → New environment，名字必须是 `release-approval`。
2. 在 Required reviewers 里加入授权审核人（可多个）；建议同时勾选 Prevent self-review。
3. 建议在 Deployment branches 里只允许受保护分支，避免从任意分支触发记录写入。

**由审核方为本轮最终候选建立记录。** 在 Windows PowerShell 中，将 `$candidateSha`、`$version`、`$reviewSource` 和 `$sateliteVersion` 设为本轮的完整候选 SHA、内核版本、审核记录来源和 Satelite 版本。

```powershell
$repo = 'Piggy-Cat-bit-shadow/JiejieBox'
gh workflow run release-approval.yml -R $repo --ref testing -f "version=$version" -f "candidate_sha=$candidateSha" -f verdict=pass -f "review_source=$reviewSource" -f "satelite_version=$sateliteVersion"
```

工作流在 Environment 审核通过后才开始，依次校验候选、`release/JIEJIE_VERSION`、版本尚未打 tag、
`verify.yml` 与 `release-contract-verify.yml` 在该候选上有 completed success；拒绝覆盖已存在的记录；
写完记录后用同一个读取方自检。回读成功运行和批准 tag，确认批准记录指向本轮候选，然后执行第 2 节正式构建。候选换 SHA（包括新增文档提交）时，需重新审核。已有批准记录时，改用新版本，或由维护者撤销旧记录后重新审核。

**回读与排障：**

```bash
git ls-remote --tags origin "refs/tags/release-approval/v<version>"
bash scripts/ci/release-approval.sh check --candidate <sha> --version <x.y.z>
bash scripts/ci/release-approval.sh print-required --version <x.y.z> --candidate <sha>
bash scripts/ci/test-release-approval.sh          # 14 个拒绝用例，含绕过/复用/改候选
```

## 4. 发布并验收 Satelite 安卓客户端

1. 内核的 `Kernel release` 运行完成后，从 `publish` 作业摘要取 Satelite 交接信息。打开 `Piggy-Cat-bit-shadow/satelite-one`，核对远端 `main`、最新客户端发布和已有 tag。以本轮**已公开并验收**的内核版本及其 tag 剥离后的完整 SHA 为输入。在 Satelite 的 `version.properties` 中令 `versionName` 等于内核版本，`coreCommit` 等于上述完整 SHA，`versionCode` 大于此前已分发的最高构建号。核对该仓依赖与内核兼容性，记录 Satelite 自己的候选提交。
2. 将对齐后的 Satelite 提交推到 `main`，确认 `v<versionName>` 尚未被占用，再把 Satelite 自己的正式 tag 打到**该客户端提交**并推送至 Satelite 的 `origin`。这是 `.github/workflows/release-apk.yml` 的正式签名构建和发布入口。手动 dry run 只能用于预检。正式发版提交和 tag 推送应允许 Actions 运行，避免在发版提交消息中加入 `[skip ci]`。
3. 确认 `Release APK` 是本轮 Satelite tag push 触发，run 的 `head_sha` 等于该客户端提交。等待构建、签名与发布完成。若 tag 已存在，先核对目标 SHA、已有运行和 Release 状态。相同提交的暂时故障优先在原运行重跑失败任务，已有 tag 指向其他提交时停止并查明原因。
4. 确认本次 `Release APK` 运行的构建、产物校验、签名检查和发布均通过。回读 Satelite 的指定公开 Release，核对 tag、客户端提交和附件清单。清单应包含 `arm64-v8a` 和 `x86_64` 两个签名 APK、`SHA256SUMS.txt`、`build-info.json` 与 `apksigner-verify.txt`。版本和内核来源以本次运行记录及已核对的客户端提交为准，无需下载附件重复验包。
5. 把 Satelite Release 链接、tag、客户端 SHA、内核 SHA、`versionCode`、run ID、APK 校验结果与内核记录汇总。内核已公开而 Satelite 尚未验收时，状态写「内核已发布，Satelite 待验收」，并单独记录两个平台的 TestFlight 状态。主仓 Android ARM64 AAR 和 Satelite 的两个 APK 分别在各自仓库验收。

## 3B. 生产与消费的验证入口（按候选逐项读回）

发布前把「谁生产、谁消费、怎么读回」写成一张表，每一项都指向**可执行的检查**而不是描述：

| 面 | 生产者 | 消费 / 读回 |
| --- | --- | --- |
| 内核源码 | `testing` 上的候选 SHA | `git ls-remote origin refs/heads/testing` 与候选比对；`release/source-lock.json` 的 10 个模块 + 3 个客户端 + 嵌套项 |
| Android AAR | `android-core-arm64` / `android-core-x86_64` 的 producer 运行 | `python scripts/ci/android-libbox-binding.py verify --client-tree clients/android`（客户端锁、gitlink、source-lock、双 ABI 摘要、构建输入全链）；`bash scripts/ci/check-libbox-abi.sh --pin-only` |
| SFA / Satelite APK | 客户端仓自己的构建 | 双 ABI APK 的签名与 `versionCode` 回读；内核锁**不能**替独立仓背书 |
| Windows Desktop | Desktop 仓 + 安装器 | 安装器绑定版本/源码/工具链/桌面客户端来源；`scripts/ci/check-desktop-source-identity.sh` |
| Dashboard | 子仓冻结 → Desktop 嵌套 gitlink | 先冻子仓，再更新嵌套 gitlink 并读回 |
| Apple Libbox / 自签 / TestFlight | `client-apple.yml` 的 Libbox 产物 | `scripts/ci/check-apple-source-selection.sh`、`apple-libbox-artifact.sh`；TestFlight 的状态用 App Store Connect 自己的记录 |
| Cronet | 现成原生发布代次 | 先解析 `go.mod` 的 `replace` 是否能取到该版本、目标平台 `lib/*` 是否齐备、字节与摘要是否与锁一致；**一致就复用**，只有源码变化或必交平台缺制品时才重评重建。四层身份（源码 / 原生构建 / `go` 发布 / 内核消费）分开写 |

原则：**内核锁只能证明内核锁了哪个 commit**。独立仓的产物、签名、上传与可测状态各用该面自己的 tag、运行与记录取证；
缺证据时写影响与恢复条件，不用相邻面的绿灯顶替（§28A.7A.2 同一条要求）。

## 4A. 发布 iOS / macOS TestFlight

**内核验收后由发布执行者派发本版 TestFlight。** `Kernel release` 完成后，`apple-testflight.yml` 仍需要独立派发。若本轮已有人启动同版 TestFlight，先回读已有运行和 App Store Connect 状态，继续尚未完成的阶段或平台，避免重复上传。[GitHub TF 短指引](TESTFLIGHT-GITHUB.md)

1. **前置**。内核正式版已公开并完成第 3 节回读，含 tag 剥离 SHA、该版本契约的完整附件与 `SHA256SUMS`、非空正文。
   TF 消费的是**已公开 Release 的 Libbox 资产**，不是某次 Actions 产物；身份以 tag 剥离 SHA 为准。
2. **派发**。在 Windows PowerShell 中把 `$kernelTag` 设为刚验收的公开 tag。整轮默认用 `platform=both`。先执行第一条命令，回读对应运行的 `signing capability`，确认签名预检通过后再执行第二条。两个命令使用同一内核 tag。

   ```powershell
   $repo = 'Piggy-Cat-bit-shadow/JiejieBox'
   gh workflow run apple-testflight.yml -R $repo --ref testing -f "kernel_tag=$kernelTag" -f "confirm_tag=$kernelTag" -f platform=both -f mode=preflight
   # 预检通过后再运行
   gh workflow run apple-testflight.yml -R $repo --ref testing -f "kernel_tag=$kernelTag" -f "confirm_tag=$kernelTag" -f platform=both -f mode=upload
   ```
3. **签名环境**。分发私钥留在自托管签名 Mac 的专用签名钥匙串。上传模式临时安装 App Store 分发描述文件，结束后清理。`confirm_tag` 与公开性检查在签名探针和上传前完成。本地应急入口见 [TF 构建指引](TESTFLIGHT-MAC.md)。
4. **验收**：`mode=upload` 成功后仍需在 App Store Connect 确认「已上传 → 处理完成 → 内部测试组可用」。
   只上传成功、未经处理与分组，状态写「已上传，处理中」，不写完成。两个平台分别记录构建号。
5. **阻塞与恢复**：签名环境不可用时状态写 `IMPLEMENTED-BLOCKED`，并记录**错误原文、所需环境、下一步**
   （按 `KNOWLEDGE/INVARIANTS.md` A22 同级的证据要求）。0.1.58 的实例是归档在
   `FileProviderExtension.appex: errSecInternalComponent`——自托管 runner 会话下登录钥匙串锁定。
   单平台失败时只重跑该平台；若 Apple 已接收该构建号，先查状态再决定是否重传，不要盲目重建。
6. **整轮完成条件**：内核、Satelite、TF（iOS 与 macOS 两个平台）三面都达到各自验收条件才记录整轮完成；
   任一为 `IMPLEMENTED-BLOCKED` 时整轮只能写「有条件」，并附阻塞点。

## 5. 发布后文档收尾与耗时复盘

把以下结果写入 `docs/releases/RELEASE-<版本号>-HANDOFF.md`，在 `testing` 完成文档提交。即使某一发布面受阻，也先记录已经核实的部分。

- [ ] 按第 3、4、4A 节核对内核、Satelite、iOS 和 macOS 的各自状态、固定源码、运行链接与回读时间。在[发布事实块](../KNOWLEDGE/modules/ci-release.md)记录证据，交接链接到本版小节。
- [ ] 补齐[版本页与索引](../KNOWLEDGE/releases/README.md)，核对上一正式版、各仓覆盖、回退项、兼容性和状态统计。按[模块更新表](../KNOWLEDGE/REFRESH.md#本版变化应写到哪里)更新相关模块与入口，列出实际修改的文档和未核实项。无机制变化时记录核对依据。
- [ ] 核对 `CHANGELOG.md` 与公开 Release 正文，分发进展变化时同步修订并回读。保留原有 tag、附件和签名。
- [ ] 在有完整历史和本版 tag 的产品分支运行下列检查，记录结果、上游查询降级及 §28A.7 的人工复核结果。第一项检查知识入口和报告，第二项检查 tag 分类、前后版与页面身份。仍须人工核对发布资产、模块覆盖和实际消费的依赖。

```powershell
python scripts/ci/check-knowledge-facts.py
python scripts/ci/check-release-pages.py
git diff --check
```

交接分别报告发布结果和知识刷新结果。缺项写清证据缺口、复查命令和恢复步骤，补证后更新原记录。仅当已审阅范围满足刷新协议时才推进相应基线。

每轮交接记录分别统计：开始准备至整轮验收的总墙钟时间、最终成功编排时间、失败构建与排队时间、人工排障与补证时间、内核完成后的 Satelite 时间。没有起点记录就写未知，不把最终成功 run 的时长当作整轮耗时。0.1.45 最终成功内核运行 28 分 17 秒，0.1.46 为 28 分 38 秒；用户经历的数小时还包含此前失败与重建，必须把可前置发现的缺陷转成上面的检查项。一次正式运行中途需要修代码时，先收集已暴露的其它独立失败，集中修复、复检、重冻，避免修一个就立刻重开整轮。
