# 正式版发布运行手册（release-prep）｜2026-12-01

> 本分支 `mem-2026-11-30/release-prep` = 候选 `adfe5f0fb` 的**发布形态**：依赖 pin 已是模块路径伪版本、`release/source-lock.json` 已重生成、版本已升到 **0.1.58**（`v0.1.57` 标签已被占用，内核发布工作流会拒绝同版本复用）。
>
> **本机已验证**：`python scripts\ci\release-freeze.py verify --lock release/source-lock.json --strict` → **exit 0**（`PASS: every pin in the tree is the pin the lock records.`）。
> **本机不能验证**：`check-pin-runs.py` 仍需 ① 一次真实的、在含新 pin 的提交上执行的 CI 运行 ② 两条依赖的新鲜分支观测。这两件事都必须先推送。

## 0. 现在的身份

| 项 | 值 |
| --- | --- |
| 发布分支 | `mem-2026-11-30/release-prep`（工作树 `C:\mj-release`） |
| 版本 | `release/JIEJIE_VERSION` = **0.1.58**；lock `release_version` 同步 |
| sing pin | `github.com/sagernet/sing => …/sing v0.9.6-0.20261130120023-c34e519f3fca` |
| mieru pin | `github.com/enfein/mieru/v3 => …/mieru/v3 v3.39.1-0.20261130115337-587b5361715e` |
| 代码内容 | 与 `adfe5f0fb` 完全一致（只差 pin / lock / 版本 / 本手册） |
| 子模块 | `clients/desktop` 及嵌套 `dashboard`、`vendor/iterm2-color-schemes` 已 init（strict 不再报 `NOT CHECKED`） |

## 1. 推送两个依赖（必须，否则伪版本抓不到）

```powershell
# sing: c34e519f3fca 必须在远端可达（合入 dev 或直接推分支）
git -C C:\Deepseek\sing  push origin mem-2026-11-30/bufio-wait:dev
# mieru: 587b5361715e 必须在远端可达（合入 main 或直接推分支）
git -C C:\Deepseek\mieru push origin mem-2026-11-30/cancel-budget:main

# 确认远端可达（两条都必须有输出）
git -C C:\Deepseek\sing  branch -r --contains c34e519f3fca55ce6a7a0b6ddd996a03679eea11
git -C C:\Deepseek\mieru branch -r --contains 587b5361715ef078a56b663e5f557f79be918cbf
```

## 2. 填 go.sum（本仓库 root + test 两个模块）

```powershell
$go='C:\codex-audit\tools\go1.27.4\go\bin\go.exe'
$env:GOFLAGS='-mod=mod'
cd C:\mj-release;        & $go mod tidy
cd C:\mj-release\test;   & $go mod tidy
```
**判据**：只允许 `go.sum` 变化；两条 pin 行不得被改写（`git diff go.mod test/go.mod` 应只剩空）。若 pin 被改写，停止并核对伪版本时间戳。

## 3. 严格冻结校验（必须 exit 0）

```powershell
cd C:\mj-release
python scripts\ci\release-freeze.py verify --lock release/source-lock.json --strict
```
本机当前结果：`PASS`。

## 4. 在冻结提交上跑一次 CI，然后回填 pin-runs（这是 Codex 第 12 轮指出的第二道门槛）

`release/pin-runs.json` 是"这些 pin 真的被构建过"的证据账本，检查器会**回到每个记录运行的那个 commit 重读 lock**，所以：
1. 把本分支合入 `testing`（内核发布工作流只在 `refs/heads/testing` 上触发），推送；
2. 在 GitHub Actions 上确认至少一次 **Verify**（构建/vet/测试）与 **Android Core ARM64** 在**该提交**上成功；
3. 在 `release/pin-runs.json` 的 `parent_runs` 追加一条真实记录，并把 `observed_tips` 里 sing/mieru 两条更新为**当日**观测（分支名、tip、relation），例如：

```jsonc
// parent_runs[] 追加（run id / sha / 名称必须真实）
{ "workflow": "Verify", "run_id": <真实 run id>, "pin": "<冻结提交短 sha>",
  "head_sha": "<冻结提交完整 sha>", "result": "success", "observed": "2026-12-DD" }

// observed_tips[] 更新两条（tip 必须与当日远端一致）
{ "repo": "Piggy-Cat-bit-shadow/sing",  "branch": "dev",  "tip": "<当日 tip>",
  "pin": "c34e519f3fca", "relation": "identical"|"behind"|"ahead"|"diverged", "observed": "2026-12-DD" }
{ "repo": "Piggy-Cat-bit-shadow/mieru", "branch": "main", "tip": "<当日 tip>",
  "pin": "587b5361715e", "relation": "…", "observed": "2026-12-DD" }
```
4. 复核：`python scripts\ci\check-pin-runs.py` 必须 **exit 0**（本机当前是 3 条 FAIL：无运行记录 + 两条观测仍指旧 pin）。

> **不要伪造 run id 或观测**：检查器会在该 commit 上重读 lock，伪造会被直接判失败。

## 5. 打标签与产物流水线

1. `testing` 上 HEAD 就是冻结提交后：`git tag v0.1.58 && git push origin v0.1.58`（工作流要求 `v0.1.58` 若已存在则必须指向同一提交）。
2. 跑内核 Release：产出 Android **ARM64**（与 amd64）AAR，注入 `SING_BOX_BUILD_COMMIT=<冻结SHA>`、`SING_BOX_BUILD_VERSION=<冻结SHA>`。
3. satelite-one：`version.properties` 的 `coreCommit` 改成同一冻结 SHA、`versionName` 0.1.58，出正式 APK（两个 ABI），核对 `libbox.so` / `libbox.provenance` / 生产签名。
4. 回填发布记录：冻结 SHA、AAR/APK sha256、provenance、客户端 coreCommit/run/签名。

## 6. 发布前必须由人确认（最短清单）

1. 两个 fork 提交已推送，干净环境能 `go mod download` 到这两个伪版本。
2. 两份 `go.sum` 已提交且 pin 未被改写。
3. 冻结提交上至少一次 Verify + Android Core ARM64 成功，`pin-runs.json` 已回填真实 run 与当日观测，`check-pin-runs.py` exit 0。
4. `v0.1.58` 标签指向冻结提交；AAR/APK 的 provenance 与 SHA 已核对。
5. satelite-one 正式 APK 已用同一 SHA 构建、签名并验证安装/首拨。

## 7. 不要做的事

- 不要把目录 replace 带回发布分支（`--strict` 必失败）。
- 不要只改根 `go.mod` 漏 `test/go.mod`。
- 不要 `git checkout -- go.mod` 当作"通过验证"（那只是回到旧锁基线）。
- 不要为了让 `check-pin-runs.py` 变绿而编造 run/观测。