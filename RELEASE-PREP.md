# 正式版发布运行手册（0.1.58）｜2026-12-01

> 分支 `mem-2026-11-30/release-prep`（工作树 `C:\mj-release`）= 候选 `adfe5f0fb` 的**发布形态**。
> **本机已验证**：`release-freeze.py verify --strict` → **exit 0**；`go.sum`（root + test）已补全，pin 未改写；`check-pin-runs.py` 只剩 **1 条 FAIL**：还没有任何真实 CI 运行覆盖新 pin（这条必须推送后才能产生）。
> 版本：`release/JIEJIE_VERSION` = **0.1.58**（`v0.1.57` 标签已被占用，内核发布工作流会拒绝复用）。

## 0. 身份

| 项 | 值 |
| --- | --- |
| 分支 / 工作树 | `mem-2026-11-30/release-prep` / `C:\mj-release` |
| sing pin | `…/sing v0.9.6-0.20261130120023-c34e519f3fca`（`c34e519f3fca55ce6a7a0b6ddd996a03679eea11`） |
| mieru pin | `…/mieru/v3 v3.39.1-0.20261130115337-587b5361715e`（`587b5361715ef078a56b663e5f557f79be918cbf`） |
| 代码 | 与 `adfe5f0fb` 完全一致（只差 pin / lock / go.sum / 版本 / 本手册） |
| 子模块 | `clients/desktop` 及嵌套 `dashboard`、`vendor/iterm2-color-schemes` 已 init |

## 1. 推送两个依赖（必须先做）

```powershell
git -C C:\Deepseek\sing  push origin mem-2026-11-30/bufio-wait:dev
git -C C:\Deepseek\mieru push origin mem-2026-11-30/cancel-budget:main
git -C C:\Deepseek\sing  branch -r --contains c34e519f3fca55ce6a7a0b6ddd996a03679eea11   # 必须有输出
git -C C:\Deepseek\mieru branch -r --contains 587b5361715ef078a56b663e5f557f79be918cbf   # 必须有输出
```
推送后**刷新观测**：把 `release/pin-runs.json` 里 sing/mieru 两条的 `relation` 从 `ahead` 改成 `identical`、`observed_at` 改成当天（tip 应等于 pin）。这就是"推送前观测 → 推送后观测"的合法差异。

## 2. 干净环境验证依赖可下载

```powershell
$env:GOPROXY='https://proxy.golang.org,direct'
$go='C:\codex-audit\tools\go1.27.4\go\bin\go.exe'
cd C:\mj-release;      & $go mod download github.com/Piggy-Cat-bit-shadow/sing github.com/Piggy-Cat-bit-shadow/mieru/v3
cd C:\mj-release\test; & $go mod download github.com/Piggy-Cat-bit-shadow/sing github.com/Piggy-Cat-bit-shadow/mieru/v3
& $go mod verify
```
**判据**：下载成功；`go.sum` 里现成的条目与真实模块哈希一致（若不一致，删掉这两条后重跑 `go mod tidy`，并记录原因）。

## 3. 第一个带新 pin 的提交：先跑独立的 `Android Core ARM64`

1. 把 `release-prep` 推到 fork（任何分支名），触发/手工 `workflow_dispatch` 一次 **`Android Core ARM64`**（不要先跑 `Verify`——`Verify` 自己会读 `pin-runs.json`，现在还没有记录，会红）。
2. 记录这次 run：`run_id`、`head_sha`（该提交完整 SHA）、`event`、`conclusion`、`url`。
3. 写进 `release/pin-runs.json` 的 `parent_runs`（字段必须齐全）：

```jsonc
{
  "repo": "Piggy-Cat-bit-shadow/JiejieBox",
  "workflow": "Android Core ARM64",
  "run_id": <真实 run id>,
  "head_sha": "<该提交完整 SHA>",
  "event": "workflow_dispatch",
  "conclusion": "success",
  "url": "https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/<run id>"
}
```
4. `python scripts\ci\check-pin-runs.py` 必须 **exit 0**（当前只剩那一条 FAIL，回填后应清零）。

## 4. 合入 `testing` →  froze → `Verify`

1. 把含 pin、lock、go.sum、版本、pin-runs 记录的提交合入 `testing` 并推送。`testing` 上的 HEAD 就是**冻结提交**。
2. 在冻结提交上跑 **`Verify`**（现在账本已覆盖 pin，应当绿）与 **`Release contract verification`**、**`Mobile contract verification`**。
3. 复核：`release-freeze.py verify --lock release/source-lock.json --strict`（exit 0）+ `check-pin-runs.py`（exit 0），并记录冻结 SHA。

## 5. 版本与产物（标签由发布工作流创建，不要手工打）

1. **内核**：在最终 `testing` SHA 上先跑内核发布流程的 **dry run**，再从**同一 SHA** 正式发布；`v0.1.58` 标签由该工作流创建/校验（工作流要求 `refs/tags/v0.1.58` 若存在则必须指向 `GITHUB_SHA`）。
2. 产物：Android **ARM64 + amd64** AAR，注入 `SING_BOX_BUILD_COMMIT=<冻结SHA>`、`SING_BOX_BUILD_VERSION=<冻结SHA>`；记录 AAR / `libbox.so` / `libbox.provenance` 的 sha256。
3. **satelite-one**：`version.properties` 的 `coreCommit` = 冻结 SHA、`versionName` 0.1.58、`versionCode` 递增；先 dry run 通过，再由客户端仓库自己的工作流创建并推送客户端 tag；出两个 ABI 的正式 APK（生产签名）。
4. 回填：冻结 SHA、AAR/APK sha256、provenance、客户端 `coreCommit`/run/签名。

## 6. 发布前人类必须确认（5 条）

1. 两个 fork 提交已推送，干净环境能 `go mod download` 到这两个伪版本，`go mod verify` 通过。
2. `go.sum` 的哈希与真实模块一致；两条 pin 行未被 `tidy` 改写。
3. 冻结提交上 `Android Core ARM64` 与 `Verify` 均绿，`pin-runs.json` 已回填真实 run 与**推送后**观测，`check-pin-runs.py` exit 0。
4. `v0.1.58` 标签指向冻结提交；AAR/APK 的 provenance 与 SHA 已核对。
5. satelite-one 两个 ABI 的正式 APK 已用同一 SHA 构建、生产签名、安装并完成首拨验证。

## 7. 不要做的事

- 不要把目录 replace 带回发布分支（`--strict` 必失败）。
- 不要只改根 `go.mod` 漏 `test/go.mod`。
- 不要用 `git checkout -- go.mod` 当"通过验证"。
- **不要手工打 `v0.1.58` 标签**（由发布工作流创建/校验）。
- 不要为了绿而编造 run id 或观测（检查器会回读该 commit 的 lock）。