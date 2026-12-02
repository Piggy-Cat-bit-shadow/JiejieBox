# RELEASE 0.1.52 交接记录（补记）

**补记日**：2026-12-02。**取证方式**：本文每个身份值都由 `git ls-remote` / `gh api` 重新读出，
复跑命令见文末；不写没有来源的数字。

**为什么是补记**：0.1.52 发布时没有留交接文档。发布提交内 `docs/releases/` 的交接最高只到 `0.1.51`；
补记提交之前（`fdaee861b^`）最高已到 `0.1.59`。两种读法都说明当时确实缺这一份，
而不是“后来才丢”。

## 一、内核（主仓）

| 项 | 值 |
|---|---|
| 版本 | `0.1.52`（该提交 `release/JIEJIE_VERSION` = `0.1.52`） |
| 正式 tag | `v0.1.52`（附注对象 `72c6a95ff14c7ed203086d016c045e8fd0b99178`；`jiejie release preparation <release-prepare@users.noreply.github.com> 1794880869 +0000`） |
| **tag 剥离后的完整 SHA** | **`e3aa2bb816dc60b9f1542586fc790a22c7e1ccec`** |
| Release URL | https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.52 |
| 公开状态 | 非 draft、非 prerelease；`created_at=2026-11-17T02:01:09Z`、`published_at=2026-11-17T02:26:52Z` |
| `Kernel release` 运行 | run [`44000063046`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/44000063046)，attempt **1**，`publish` 作业 `success`；run [`43993298386`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/43993298386)，attempt **1**，`publish` 作业 `skipped` |
| 发布正文 | 非空，5094 字符 |
| 当日依赖 pin | `release/source-lock.json` 存在于该提交，2789 字节 |
| `clients/apple` | `2e5b71fa59809b17faff1e24ab2e56caee52612e` |
| `clients/android` | `9816e0068c82397e0ae48966cec982c0fd3dee18` |
| `clients/desktop` | `1bd68313caaca2986983a93d6dae18d11af80541` |
| Libbox 摘要 | `jiejie-libbox-apple-0.1.52.tar.gz` = `sha256:da8aede1ee8738388f344f4655b75720d34a80215ac478c49a835d4a3fb4e01a` |

### 公开附件（8 项，逐项 digest）

| 资产 | sha256 | 字节 |
|---|---|---|
| `jiejie-ios-selfsign-unsigned-0.1.52.ipa` | `sha256:77fde9c6d42db7765ce07e7d7fcbce2bb2f2a90f255607e2951873e8507fb453` | 47726833 |
| `jiejie-libbox-apple-0.1.52.tar.gz` | `sha256:da8aede1ee8738388f344f4655b75720d34a80215ac478c49a835d4a3fb4e01a` | 78468851 |
| `jiejie-sing-box-android-arm64-v0.1.52.tar.gz` | `sha256:09d3a97e78a4367f24b4549f955f65557a57a495c58b22f18390fbad9e801263` | 30264965 |
| `jiejie-sing-box-linux-amd64-v0.1.52.tar.gz` | `sha256:af31cc63e37394fe295c9b2c51ebc8e0145dda36e1a2a995e1c750348a96e291` | 28599876 |
| `jiejie-sing-box-macos-arm64-v0.1.52.tar.gz` | `sha256:6087866780c020f80f4e1bb0da24e4121cf5b5ba377c1befdca255e14b4995ac` | 30378658 |
| `jiejie-sing-box-windows-amd64-v0.1.52.tar.gz` | `sha256:f95a872370b1724d1158364540267ac3a7405fcc5550fefbfbf13fd15d7e32a1` | 28930687 |
| `Jiejiebox-v0.1.52-windows-x64.exe` | `sha256:19d89f99bf93a7aab08e904ed75f0149a69da01854a8e4a4721119273c4b4ef5` | 116642384 |
| `SHA256SUMS` | `sha256:2db71ff2a0e3c6f823a74d41be267c93381b468d674dde8aaa648f6020bb9851` | 746 |

## 二、Satelite 安卓客户端

| 项 | 值 |
|---|---|
| tag | `v0.1.52`（非 draft、非 prerelease，created `2026-11-17T02:31:57Z`） |
| URL | https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.52 |
| 附件（5 项） | `apksigner-verify.txt`、`build-info.json`、`satelite-one-0.1.52-arm64-v8a-signed-v0.1.52.apk`、`satelite-one-0.1.52-x86_64-signed-v0.1.52.apk`、`SHA256SUMS.txt` |
| `build-info.json` | `app_version=0.1.52`、`app_version_code=64`、`core_commit=e3aa2bb816dc60b9f1542586fc790a22c7e1ccec` |
| `core_commit` 与内核剥离 SHA 一致 | **是** |

## 三、TestFlight（第三发布面）

该提交上 `apple-testflight.yml` **没有任何运行**（该工作流最早的运行时间晚于本版发布）。
App Store Connect 侧的上传/处理/内部组状态无法用 `gh` 复核，因此本文**不声称**本版已完成 TestFlight 验收。

## 四、回读时间

- **原发布当时的回读时刻**：不可考。没有任何来源记录它，本文不编造一个时间。
- **本补记的回读时刻**：2026-12-02，用文末命令一次性重读；值与本文件逐项一致。

## 五、必须记住的歧义

- **同一个 SHA 上有两个 `Kernel release` 结论，只有一个真的发布了。** `43993298386` 的 `publish` 是 `skipped`（tag 当时还不存在，`release.py` 对已存在的 tag 走恢复路径）。交接只认**真发布**的那个 run，另一个必须写明，否则同一版本会有两个“success 的发布运行”。
- tag 对象由 **`release preparation`** 创建（其余三版是 `JiejieBox release`），tagger 时间等于 Release 的 `created_at`；这说明该版是准备入口建 tag、随后由 `Kernel release` 完成发布。

## 六、用途与复跑

用途：固定 tag 与剥离 SHA（供 `git show` / `git diff <ref> <ref>` 使用），并保留 §3 要求的九项
发布事实，避免“某个版本到底对应哪个提交”再被 `git describe` 之类的方法误判。

```bash
git -C <repo> ls-remote --tags origin 'refs/tags/v0.1.52' 'refs/tags/v0.1.52^{}'
git -C <repo> cat-file -p refs/tags/v0.1.52            # 附注标签与 tagger
gh api repos/Piggy-Cat-bit-shadow/JiejieBox/releases/tags/v0.1.52
gh run list -R Piggy-Cat-bit-shadow/JiejieBox --commit e3aa2bb816dc60b9f1542586fc790a22c7e1ccec --limit 30 --json databaseId,workflowName,conclusion,event
gh api repos/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/<id>        # run_attempt
gh api repos/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/<id>/jobs    # stage / publish
git -C <repo> ls-tree e3aa2bb816dc60b9f1542586fc790a22c7e1ccec clients/apple clients/android clients/desktop
git -C <repo> cat-file -s 'e3aa2bb816dc60b9f1542586fc790a22c7e1ccec:release/source-lock.json'
gh release view v0.1.52 -R Piggy-Cat-bit-shadow/satelite-one --json assets,isDraft
gh run list -R Piggy-Cat-bit-shadow/JiejieBox --workflow apple-testflight.yml --limit 100 --json databaseId,headSha,conclusion,createdAt
```
