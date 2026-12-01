# 正式版发布运行手册（0.1.58）｜2026-12-01（第 6 版，按 C8→C9 整改任务书修订）

> 分支 `mem-2026-11-30/release-prep`（`C:\mj-release`）= 本轮**发布形态**：continuity 线已合入、
> 三条依赖 pin 为模块路径伪版本、`source-lock.json` 重生成、`go.sum`（root + test）补全、版本 **0.1.58**。
>
> **本轮固化身份**（第 5 版的身份已全部过期，不要再照抄）：
>
> | 仓 | 工作树 | 分支 | SHA |
> | --- | --- | --- | --- |
> | JiejieBox | `C:\mj-release` | `mem-2026-11-30/release-prep` | `7f8aadad5b02d7f8624187baec2253ed92ef1092` |
> | sing | `C:\codex-audit\wt\sing-bufio` | `mem-2026-11-30/bufio-wait` → 推 `dev` | `4f6e9634fb3605f789d364f5ca98d0dd06b13ef5` |
> | mieru | `C:\mieru-cc` | `continuity/mieru-idle` → 推 `main` | `d8344fdd440851b009221a026cba49c3cd06fb1b`（merge commit） |
> | sing-tun | `C:\singtun-cc` | `continuity/tun-teardown` → 推 `dev` | `f13bd4869eaba7d7dc6be2e93ce120dadda002bd` |
>
> **本机已验证**：`release-freeze.py verify --strict` → **exit 0**；`go mod verify`（root 与 test）均
> `all modules verified`；根 build/vet exit 0；受影响六包 1,755 pass / 0 fail / 21 opt-in skip；
> test 模块编译 exit 0；`check-knowledge-facts.py` 与 `check-upstream-retirement.py` PASS。
> **本机不能验证**：伪版本的公网下载、真实 CI 运行、正式签名与客户端消费——都必须先推送。
> **当前已知红项**：`check-pin-runs.py` 有 **4 条 FAIL**（无覆盖新 pin 集的运行；sing/mieru/sing-tun
> 三条观测仍写旧 pin）。这是本手册 §1–§3 要消掉的，不是可以忽略的告警。

## 1. 推送三个依赖，并**成组更新**观测（不要只改 relation）

```powershell
git -C C:\codex-audit\wt\sing-bufio push origin HEAD:dev
git -C C:\mieru-cc                 push origin HEAD:main
git -C C:\singtun-cc               push origin HEAD:dev

# 用 ls-remote 读真实远端（--exit-code：分支不存在即失败），比对完整 SHA
git -C C:\codex-audit\wt\sing-bufio ls-remote --exit-code origin refs/heads/dev
git -C C:\mieru-cc                 ls-remote --exit-code origin refs/heads/main
git -C C:\singtun-cc               ls-remote --exit-code origin refs/heads/dev
# 期望：分别等于 4f6e9634fb3605f789d364f5ca98d0dd06b13ef5 / d8344fdd440851b009221a026cba49c3cd06fb1b
#       / f13bd4869eaba7d7dc6be2e93ce120dadda002bd
```

- 推送前先确认远端 tip 是候选的祖先（本轮实测：sing `dev`=`b94641703f75`、mieru `main`=`543072ab559b`、
  sing-tun `dev`=`13fc1d5f19f1`，三者都是候选祖先，可快进）。
- 推送后**同时**更新 `release/pin-runs.json` 里 **三条**（sing / mieru / sing-tun）的 `tip`、`relation`
  （`identical`）、`observed_at`（当天）与已失效的 `note`，`pin` 保持新值。
- **只改 `relation` 会新增 `pin/tip` 不符的 FAIL**（检查器会验 `identical` 时 pin 与 tip 一致）。
  只填匹配的 `tip` 而保持 `ahead` + 历史日期是允许的，但**必须是真实观测**。
- 若跟踪分支已**超前或分叉**：停止，复核 pin 与锁，不要为保住当前 pin 强推。
- 正式流程另有实时门槛：`release-freeze.py resolve --out <tsv>` → `check --resolve <tsv> --json <json>`，
  且拒绝 `policy=update` 的 `behind`。

## 2. 干净环境下核验三条伪版本可下载、校验和一致

用干净 checkout、独立空 `GOMODCACHE`、`GOWORK=off`，保留正式 CI 的代理与 checksum database 设置
（不要用本地 workspace、临时 replace、Git URL 映射）。
**不要**用裸路径下载（replace 右侧的 fork 名不是模块模式，会 `not a known dependency`）；要带精确版本：

```powershell
$go = 'C:\codex-audit\tools\go1.27.4\go\bin\go.exe'
$env:GOWORK = 'off'; $env:GOTOOLCHAIN = 'local'
$env:GOPROXY = 'https://proxy.golang.org,direct'
$pins = @(
    'github.com/Piggy-Cat-bit-shadow/sing@v0.9.6-0.20261201000220-4f6e9634fb36'
    'github.com/Piggy-Cat-bit-shadow/mieru/v3@v3.39.1-0.20261201012423-d8344fdd4408'
    'github.com/Piggy-Cat-bit-shadow/sing-tun@v0.9.7-0.20261130215400-f13bd4869eab'
)
foreach ($moduleDir in '.', 'test') {
    Push-Location $moduleDir
    try {
        $env:GOMODCACHE = Join-Path ([IO.Path]::GetTempPath()) ('jiejie-c9-' + [guid]::NewGuid())
        $committedSum = Get-Content -LiteralPath 'go.sum'
        foreach ($pin in $pins) {
            $raw = & $go mod download -json $pin
            if ($LASTEXITCODE -ne 0) { throw "Download failed ($moduleDir) $pin`n$raw" }
            $item = ($raw -join "`n") | ConvertFrom-Json -ErrorAction Stop
            $key = "$($item.Path) $($item.Version)"
            if ("$($item.Path)@$($item.Version)" -cne $pin -or $item.Error -or
                -not $item.Sum -or -not $item.GoModSum -or
                $committedSum -cnotcontains "$key $($item.Sum)" -or
                $committedSum -cnotcontains "$key/go.mod $($item.GoModSum)") {
                throw "Checksum or module identity mismatch ($moduleDir) $pin"
            }
        }
        & $go mod tidy -diff
        if ($LASTEXITCODE -ne 0) { throw "Tidy differs ($moduleDir)" }
        & $go mod verify
        if ($LASTEXITCODE -ne 0) { throw "Cache verification failed ($moduleDir)" }
    } finally { Pop-Location }
}
git diff --exit-code HEAD -- go.mod go.sum test/go.mod test/go.sum
if ($LASTEXITCODE -ne 0) { throw 'Review dependency-file changes before freezing' }
```

**判据**：每个模块×每个 pin 的 `Sum`/`GoModSum` 都出现在该目录 `go.sum` 里；`tidy -diff` 无差异；
`verify` 通过；依赖文件无改动。`go mod verify` 只证明缓存完整，不能单独证明"能从远端下载"或"值与提交一致"。
**遇到 checksum mismatch 先停**：在隔离副本 + 新缓存分别复验正式代理与 direct VCS 来源，direct 还要核
`Origin.Hash`；查清是草案、缓存还是来源问题后再改两份 `go.sum`（每模块 zip + `/go.mod` 两类条目，
三模块共六条/份），改完重跑本节与 §3，并以新提交的构建证明修正后的输入可构建。

## 3. 第一个带新 pin 的提交 A：先跑独立 `Android Core ARM64`

1. 把 `release-prep` 推到仓库的**准备分支**（A 必须已推送、含 pin/lock/已复核校验和）。本轮使用既有分支名
   `mem-2026-11-30/release-prep`，**不新建分支名**。
2. 显式派发：`gh workflow run android-core-arm64.yml -R Piggy-Cat-bit-shadow/JiejieBox --ref mem-2026-11-30/release-prep`
   （自动 push 触发只接受 `testing` 且要命中路径过滤；手动 dispatch 要求 workflow 登记在默认分支——已确认登记）。
3. 读回并确认：`gh run view <ID> -R Piggy-Cat-bit-shadow/JiejieBox --json databaseId,headSha,status,conclusion,event,url,workflowName`
   → `headSha=A`、`completed/success`。
4. 回填 `release/pin-runs.json` 的 `parent_runs`（字段齐全，缺一个检查器就报错）：

```jsonc
{
  "repo": "Piggy-Cat-bit-shadow/JiejieBox",
  "workflow": "Android Core ARM64",
  "run_id": <真实 run id>,
  "head_sha": "<A 的完整 SHA>",
  "event": "workflow_dispatch",
  "conclusion": "success",
  "url": "https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/<run id>"
}
```
5. `python scripts\ci\check-pin-runs.py` 必须 **exit 0**。检查器读 A 的 lock 投影，**允许 A 早于最终冻结
   提交 B**，前提是投影相同且 A 仍能从该仓取回（squash/rebase 会破坏这点，需保留承载 A 的分支或重新取证）。
   它不验证 run id 真实存在，也不证明 A 跑过 B 的全部测试——那要靠 §4。

## 4. 合入 `testing` 得到 B，并在 B 上跑齐门槛

1. 把含 pin/lock/go.sum/版本/账本的提交合入 `testing` 并推送；`testing` 的 HEAD 即**冻结提交 B**。
2. 在 B 上逐一实跑并核对完整 SHA 与成功状态：`Android Core ARM64`、`Verify`、`Release contract verification`、
   `Mobile contract verification`（缺失的用 `--ref testing` 派发）。
3. 复核：`release-freeze.py verify --strict` 与 `check-pin-runs.py` 均 exit 0；记录 B 的完整 SHA 与日期。
4. **发布窗口内保持 `testing` 不动**：同 SHA 是干跑与正式发布的前提。

## 5. 内核与客户端各走自己的触发路径

1. **内核只允许 `testing`**：`gh workflow run kernel-release.yml -R Piggy-Cat-bit-shadow/JiejieBox --ref testing -f dry_run=true`；
   验明 SHA=B、Apple 构建、各项产物成功。派发正式前再确认远端 `testing` 仍指 B（工作流入参只有 `dry_run`，
   没有用于比对干跑 SHA 的输入），同命令改 `dry_run=false`。发布统一走既有 Windows 指引的**无 tag preparation**
   （`dry_run=false`、`create_tag=false`）。
2. 回读 run 的 SHA、工作流创建的 tag 剥离 SHA 与公开资产。**内核 Android 工作流只产出 ARM64 AAR**，
   其 provenance 对齐 B、版本由构建器推导。
3. **Satelite** 负责 `SING_BOX_BUILD_*` 注入、`versionName=0.1.58`、`coreCommit=B`、`versionCode` 大于
   已发行最高值（当前 `version.properties` 是 69，届时核实）；客户端 dry run 通过后，由发布者把**客户端仓库**的
   `v0.1.58` 打在已验证的客户端提交上并推送——**该 tag push 才触发生产签名与发布**（工作流不会自己创建
   触发自己的 tag）。产出 arm64-v8a 与 x86_64 两份正式 APK。
4. 回读两份 APK 的签名证书、SHA256、provenance、安装与首拨。Apple 构建是 Kernel release 汇总的硬依赖，
   TestFlight 与真机验收按独立指引推进。

## 6. 归档建议

- 把根与 `test` 两份 `go.sum` 的 SHA256、§2 的远端下载报告、B 的完整 SHA 一起归档（冻结 SHA 已绑定这两份文件）。
- `recorded_at` 若定义为"本文件最近编辑日"就更新为当天；若定义为"整批证据统一回读日期"则保留原值。
- `not_covered` 保留 Desktop 的嵌套 Dashboard 缺口说明：`Verify` 检出不读该 gitlink，
  `kernel-release` 的 `freeze` 作业递归检出后会核对它。

## 7. 不要做的事

- 不要把目录 replace 带回发布分支（`--strict` 必失败）。
- 不要只改根 `go.mod` 漏 `test/go.mod`；不要用 `git checkout -- go.mod` 当"通过"。
- **不要手工打内核 `v0.1.58` 标签**（内核由发布工作流创建/校验）；客户端标签**要**由人推，因为生产签名由该 tag push 触发。
- 不要编造 run id 或观测（检查器会回读该 commit 的 lock）。
- 不要在 `testing` 变动后继续用旧 B 的干跑结论发布。
- 不要把 `check-pin-runs.py` 的 4 条 FAIL 当成已知可忽略项：它必须在 §3.5 关闭。

## 8. 本轮记录（2026-12-01）

- `7f8aadad5`：merge continuity + 三条 pin + 锁 + 真实 `go.sum` + upstream-retirement 账本重生成。
- `check-pin-runs.py` 在回填前的 4 条 FAIL 原文见
  `C:\codex-audit\evidence\release-0158\pin-runs.log`。
- mieru 合并提交 `d8344fdd4408` 同时带「按调用方预算的 SOCKS5 握手」与「凭据 cipher 缓存」两套修复；
  两线从 `543072ab` 分叉且文件零重叠。
- 生产 Mieru 出口会**间接消费 `apis/common`**（DNS 解析）；该包在本机有 4 条宿主 DNS 环境失败，
  候选与父提交完全相同，原始失败见 `C:\codex-audit\evidence\release-0158\mieru-apis-common-env.txt`。
