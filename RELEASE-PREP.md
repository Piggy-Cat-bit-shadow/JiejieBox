# 正式版发布准备（release-prep）｜2026-12-01

> 本分支 = 候选 `adfe5f0fb` 的**发布形态**：两条目录 replace 已换回**模块路径 pin**，`release/source-lock.json` 已按新 pin 重新生成，`release-freeze.py verify --strict` 在本机 **exit 0**。
> 它现在还**不能直接构建**：`github.com/Piggy-Cat-bit-shadow/sing@v0.9.6-0.20261130120023-c34e519f3fca` 与 `github.com/Piggy-Cat-bit-shadow/mieru/v3@v3.39.1-0.20261130115337-587b5361715e` 尚未推到远端，抓不到。

## 一、本轮已改的三处（相对 `adfe5f0fb`）

| 文件 | 改动 |
| --- | --- |
| `go.mod` | `replace github.com/sagernet/sing => …/sing v0.9.6-0.20261130120023-c34e519f3fca`；`replace github.com/enfein/mieru/v3 => …/mieru/v3 v3.39.1-0.20261130115337-587b5361715e` |
| `test/go.mod` | 同两条 pin（独立模块，必须同步） |
| `release/source-lock.json` | `github.com/sagernet/sing`：`pinned c34e519f3fca`、`version v0.9.6-0.20261130120023-c34e519f3fca`；`github.com/enfein/mieru/v3`：`pinned 587b5361715e`、`version v3.39.1-0.20261130115337-587b5361715e` |

伪版本时间戳取各自 commit 的 committer time（UTC）：
- sing `c34e519f3fca`：`2026-11-30T20:00:23+08:00` → `20261130120023`
- mieru `587b5361715e`：`2026-11-30T19:53:37+08:00` → `20261130115337`

## 二、发布前必须由有推送权限的人做（顺序不能换）

1. **推这两个依赖提交**（fork 仓库）：
   ```
   git -C C:\Deepseek\sing  push origin mem-2026-11-30/bufio-wait:dev      # 或把 c34e519f3fca 合入 dev 后推送
   git -C C:\Deepseek\mieru push origin mem-2026-11-30/cancel-budget:main   # 或把 587b5361715e 合入 main 后推送
   ```
   推完确认 `git -C <repo> branch -r --contains <sha>` 能看到远端分支。
2. **拉取并填 `go.sum`**（本仓库，在 `C:\mj-release`）：
   ```
   $env:GOFLAGS='-mod=mod'
   C:\codex-audit\tools\go1.27.4\go\bin\go.exe mod tidy
   cd test; C:\codex-audit\tools\go1.27.4\go\bin\go.exe mod tidy
   ```
   `go.mod`/`test/go.mod` 的 pin 行不应再变化；只应新增 `go.sum` 条目。若 pin 行被 tidy 改写，停止并核对。
3. **严格复核**（必须 exit 0）：
   ```
   python scripts\ci\release-freeze.py verify --lock release/source-lock.json --strict
   ```
   当前本机结果：`PASS: every pin in the tree is the pin the lock records.`（`clients/desktop` 及其嵌套 `dashboard`、`vendor/iterm2-color-schemes` 已 init，`NOT CHECKED` 已消失）
4. **从冻结 SHA 重建产物**：`cmd/internal/build_libbox` 出 android ARM64 AAR（及需要的 amd64）→ satelite-one APK → 跑 `verifyCoreProvenance`。构建时注入完整冻结 SHA：`SING_BOX_BUILD_COMMIT=<冻结SHA>`、`SING_BOX_BUILD_VERSION=<冻结SHA>`。
5. **客户端消费**：satelite-one 的 `version.properties` `coreCommit` 改成同一冻结 SHA，出正式 APK 并核对 `libbox.so`/`libbox.provenance`。
6. 发布后回填：冻结 SHA、AAR/APK sha256、`libbox.provenance`、客户端 `coreCommit`/run/签名。

## 三、本机已证明 / 仍待外部

- **已证明（本机，离线）**：`release-freeze.py verify --strict` **exit 0**；`clients/desktop` 递归子模块可 init；pin 与 lock 一致。
- **仍待外部**：① 两个依赖提交可被 fetch（需要推送权限）② `go mod tidy` 后的 `go.sum` ③ 正式构建/签名/客户端消费。
- 本机**不能**在没有推送的情况下完成 `go.sum`：伪版本抓不到。

## 四、不要做的事

- 不要把目录 replace 带回发布分支（那会让 lock 与树不一致，`--strict` 必失败）。
- 不要只改根 `go.mod` 而漏 `test/go.mod`（上一轮 PIN-01 的教训）。
- 不要用 `git checkout -- go.mod` 当作"通过验证"——那只是回到旧锁基线。