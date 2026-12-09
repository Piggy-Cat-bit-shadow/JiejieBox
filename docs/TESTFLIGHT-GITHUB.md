# TestFlight 自动构建（GitHub 入口）

面向发布执行者的短指引。完整规则见 [Windows 发布指引](RELEASE-WINDOWS.md) §4A；
本地/应急入口见 [TF 构建指引](TESTFLIGHT-MAC.md)。本页只写入口、判据和恢复动作，不写凭据细节。

## 0. 前置（缺一不可）

- 内核 Release **已公开**，且已按 [RELEASE-WINDOWS](RELEASE-WINDOWS.md) 第 3 节回读：tag 剥离 SHA、附件清单、
  `SHA256SUMS`、正文非空。TF 消费的是**已公开 Release 的 Libbox 资产**，不是某次 Actions 产物。
- 签名 Mac 在线、且 `apple-testflight` 作业能拿到它（自托管标签由所有者维护）。
- 目标版本在 App Store Connect 的构建号未被占用；两个平台分别记录构建号。

## 1. 触发（自动入口）

Actions → `Apple TestFlight` → Run workflow。四个输入：

| 输入 | 值 |
|---|---|
| `kernel_tag` | 已公开的 tag，如 `v0.1.59` |
| `confirm_tag` | 与 `kernel_tag` **完全相同**；不一致会在任何工作之前失败 |
| `platform` | `both` / `ios` / `macos` |
| `mode` | 先 `preflight`，确认签名环境可用后再 `upload` |

- `preflight` 记录 Xcode/SDK 版本及签名身份、描述文件的**数量**，并尝试用分发身份签一个临时探针。回读 `signing capability` 的实际结果，应用归档和上传在 `upload` 模式执行。
- `confirm_tag` 校验、公开性检查（拒绝 draft/prerelease）、Libbox 资产存在性检查都在任何签名动作之前完成。
- 同一时刻只有一个 TF 作业（`concurrency: apple-testflight`，排队而不是取消；取消可能留下半个归档）。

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
