# RELEASE 0.1.48 交接记录（补记）

**补记日**：2026-12-02。**取证方式**：本文每个身份值都由 `git ls-remote` / `gh api` 重新读出，
复跑命令见文末；不写没有来源的数字。

**为什么是补记**：0.1.48 发布时没有留交接文档。发布提交内 `docs/releases/` 的交接最高只到 `0.1.47`；
补记提交之前（`fdaee861b^`）最高已到 `0.1.59`。两种读法都说明当时确实缺这一份，
而不是“后来才丢”。

## 一、内核（主仓）

| 项 | 值 |
|---|---|
| 版本 | `0.1.48`（该提交 `release/JIEJIE_VERSION` = `0.1.48`） |
| 正式 tag | `v0.1.48`（附注对象 `a6844f3f1593b92318c4e97bd12be1a9e027bff9`；`JiejieBox release <actions@users.noreply.github.com> 1794641355 +0000`） |
| **tag 剥离后的完整 SHA** | **`5017b8864dca20eaa6bec203dd912d9f7cba0e14`** |
| Release URL | https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.48 |
| 公开状态 | 非 draft、非 prerelease；`created_at=2026-11-14T07:29:15Z`、`published_at=2026-11-14T07:29:27Z` |
| `Kernel release` 运行 | run [`43569490140`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/43569490140)，attempt **1**，`publish` 作业 `success` |
| 发布正文 | 非空，4927 字符 |
| 当日依赖 pin | `release/source-lock.json` 存在于该提交，2781 字节 |
| `clients/apple` | `aa8e16aa21a7f28aefc944fac76086c144195e3b` |
| `clients/android` | `9816e0068c82397e0ae48966cec982c0fd3dee18` |
| `clients/desktop` | `a658231fcd976fbcd7658f0c49d8132a9fc4860a` |
| Libbox 摘要 | `jiejie-libbox-apple-0.1.48.tar.gz` = `sha256:95ee597262c64376c3de57d921b2434861ca22c25bbeccd5f0c75e85d9a14ffc` |

### 公开附件（8 项，逐项 digest）

| 资产 | sha256 | 字节 |
|---|---|---|
| `jiejie-ios-selfsign-unsigned-0.1.48.ipa` | `sha256:080f4acd61d2c5ebce6289fda845263dd90231a8b6572dde78f7ef52593542fc` | 45914539 |
| `jiejie-libbox-apple-0.1.48.tar.gz` | `sha256:95ee597262c64376c3de57d921b2434861ca22c25bbeccd5f0c75e85d9a14ffc` | 74283739 |
| `jiejie-sing-box-android-arm64-v0.1.48.tar.gz` | `sha256:4005778aff51929afea40082a2eb6e2e0af3ef86833112269b9a1dbed6baaba5` | 30102176 |
| `jiejie-sing-box-linux-amd64-v0.1.48.tar.gz` | `sha256:6143f11bfe49ab66dd5dab0c373dab1572fb21529107fe598ea6601e4f8cf044` | 28947687 |
| `jiejie-sing-box-macos-arm64-v0.1.48.tar.gz` | `sha256:1e66eea236110eda522f8a5161932e33eac5bad2e752f794257577d485b31c5a` | 30800796 |
| `jiejie-sing-box-windows-amd64-v0.1.48.tar.gz` | `sha256:6bc3f2b8fed48ccbc016ae084553e79410806a9f798ca39abdbc99d98d60f41f` | 29281656 |
| `Jiejiebox-v0.1.48-windows-x64.exe` | `sha256:0b83b4747e2a4b3742b4ccd40fdf9ecf9e7bd3f1a79c95416cd02bd1e6249f51` | 116639808 |
| `SHA256SUMS` | `sha256:dd176bc278952960667464eed0e54cd7989e6c02801ae3ec0d5afc3dbab21fc0` | 746 |

## 二、Satelite 安卓客户端

| 项 | 值 |
|---|---|
| tag | `v0.1.48`（非 draft、非 prerelease，created `2026-11-14T07:31:43Z`） |
| URL | https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.48 |
| 附件（5 项） | `apksigner-verify.txt`、`build-info.json`、`satelite-one-0.1.48-arm64-v8a-signed-v0.1.48.apk`、`satelite-one-0.1.48-x86_64-signed-v0.1.48.apk`、`SHA256SUMS.txt` |
| `build-info.json` | `app_version=0.1.48`、`app_version_code=59`、`core_commit=5017b8864dca20eaa6bec203dd912d9f7cba0e14` |
| `core_commit` 与内核剥离 SHA 一致 | **是** |

内核 Release 正文里提到的运行号：`43571517986`。它们来自正文，本文不逐个回读其结论。

## 三、TestFlight（第三发布面）

该提交上 `apple-testflight.yml` **没有任何运行**（该工作流最早的运行时间晚于本版发布）。
App Store Connect 侧的上传/处理/内部组状态无法用 `gh` 复核，因此本文**不声称**本版已完成 TestFlight 验收。

## 四、回读时间

- **原发布当时的回读时刻**：不可考。没有任何来源记录它，本文不编造一个时间。
- **本补记的回读时刻**：2026-12-02，用文末命令一次性重读；值与本文件逐项一致。

## 五、必须记住的歧义

- 同一提交上另有一次 `Apple client` 运行 `43583341667` 在发布后约 2.5 小时失败；本次 `Kernel release` 内的 apple 相关作业（libbox / ios / macos / ios-selfsign）均成功，故 Apple 身份仍以 gitlink 为准，但那次失败不应被静默略过。

## 六、用途与复跑

用途：固定 tag 与剥离 SHA（供 `git show` / `git diff <ref> <ref>` 使用），并保留 §3 要求的九项
发布事实，避免“某个版本到底对应哪个提交”再被 `git describe` 之类的方法误判。

```bash
git -C <repo> ls-remote --tags origin 'refs/tags/v0.1.48' 'refs/tags/v0.1.48^{}'
git -C <repo> cat-file -p refs/tags/v0.1.48            # 附注标签与 tagger
gh api repos/Piggy-Cat-bit-shadow/JiejieBox/releases/tags/v0.1.48
gh run list -R Piggy-Cat-bit-shadow/JiejieBox --commit 5017b8864dca20eaa6bec203dd912d9f7cba0e14 --limit 30 --json databaseId,workflowName,conclusion,event
gh api repos/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/<id>        # run_attempt
gh api repos/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/<id>/jobs    # stage / publish
git -C <repo> ls-tree 5017b8864dca20eaa6bec203dd912d9f7cba0e14 clients/apple clients/android clients/desktop
git -C <repo> cat-file -s '5017b8864dca20eaa6bec203dd912d9f7cba0e14:release/source-lock.json'
gh release view v0.1.48 -R Piggy-Cat-bit-shadow/satelite-one --json assets,isDraft
gh run list -R Piggy-Cat-bit-shadow/JiejieBox --workflow apple-testflight.yml --limit 100 --json databaseId,headSha,conclusion,createdAt
```
