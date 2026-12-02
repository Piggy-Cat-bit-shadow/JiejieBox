# RELEASE 0.1.53 交接记录（补记）

**补记日**：2026-12-02。**取证方式**：本文每个身份值都由 `git ls-remote` / `gh api` 重新读出，
复跑命令见文末；不写没有来源的数字。

**为什么是补记**：0.1.53 发布时没有留交接文档。发布提交内 `docs/releases/` 的交接最高只到 `0.1.51`；
补记提交之前（`fdaee861b^`）最高已到 `0.1.59`。两种读法都说明当时确实缺这一份，
而不是“后来才丢”。

## 一、内核（主仓）

| 项 | 值 |
|---|---|
| 版本 | `0.1.53`（该提交 `release/JIEJIE_VERSION` = `0.1.53`） |
| 正式 tag | `v0.1.53`（附注对象 `794edda6622137995ac7f71fb9aeb789992900ee`；`JiejieBox release <actions@users.noreply.github.com> 1795002608 +0000`） |
| **tag 剥离后的完整 SHA** | **`bc7eab50fc63131ad7b28295965b43b8ef2cba01`** |
| Release URL | https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.53 |
| 公开状态 | 非 draft、非 prerelease；`created_at=2026-11-18T11:50:08Z`、`published_at=2026-11-18T11:50:22Z` |
| `Kernel release` 运行 | run [`44290513674`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/44290513674)，attempt **2**，`publish` 作业 `success` |
| 发布正文 | 非空，5590 字符 |
| 当日依赖 pin | `release/source-lock.json` 存在于该提交，2789 字节 |
| `clients/apple` | `2e5b71fa59809b17faff1e24ab2e56caee52612e` |
| `clients/android` | `9816e0068c82397e0ae48966cec982c0fd3dee18` |
| `clients/desktop` | `1bd68313caaca2986983a93d6dae18d11af80541` |
| Libbox 摘要 | `jiejie-libbox-apple-0.1.53.tar.gz` = `sha256:b983d647d7d90cb50bb7121957be109a293cf8308fbe82a02fa006832e92602f` |

### 公开附件（8 项，逐项 digest）

| 资产 | sha256 | 字节 |
|---|---|---|
| `jiejie-ios-selfsign-unsigned-0.1.53.ipa` | `sha256:32145889586285916b03db111dc5cf6586d53f028d7fc2c7a64c334acccdf921` | 47737550 |
| `jiejie-libbox-apple-0.1.53.tar.gz` | `sha256:b983d647d7d90cb50bb7121957be109a293cf8308fbe82a02fa006832e92602f` | 78511389 |
| `jiejie-sing-box-android-arm64-v0.1.53.tar.gz` | `sha256:87d9b4abc17a7cd4d4c2c67a3fa2838da2354923ff8467ea7ecc81b3dee3a7f6` | 30278703 |
| `jiejie-sing-box-linux-amd64-v0.1.53.tar.gz` | `sha256:9e70b485948b17ee864dfb3d2c1b038a01e549c76a934d9429d4b20f909d41fe` | 28600390 |
| `jiejie-sing-box-macos-arm64-v0.1.53.tar.gz` | `sha256:b0a84adf5a99573c475df166e2175353931d4365c48ace0a073077009105407b` | 30376285 |
| `jiejie-sing-box-windows-amd64-v0.1.53.tar.gz` | `sha256:b6ffd5c77c6da15e6d94581e5f6a4fbbe072507273e1b8c69932fecbc968b2fd` | 28933732 |
| `Jiejiebox-v0.1.53-windows-x64.exe` | `sha256:2393ab8f2623fc40f61d0fc377ebf712624ca777179d5b8fef250e598b08cde8` | 116653040 |
| `SHA256SUMS` | `sha256:b7c1580901a8929562a411c1cac6550e6bd4cc31c5a3dbdf85d67e0ea5fb1b65` | 746 |

## 二、Satelite 安卓客户端

| 项 | 值 |
|---|---|
| tag | `v0.1.53`（非 draft、非 prerelease，created `2026-11-18T11:53:52Z`） |
| URL | https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.53 |
| 附件（5 项） | `apksigner-verify.txt`、`build-info.json`、`satelite-one-0.1.53-arm64-v8a-signed-v0.1.53.apk`、`satelite-one-0.1.53-x86_64-signed-v0.1.53.apk`、`SHA256SUMS.txt` |
| `build-info.json` | `app_version=0.1.53`、`app_version_code=65`、`core_commit=bc7eab50fc63131ad7b28295965b43b8ef2cba01` |
| `core_commit` 与内核剥离 SHA 一致 | **是** |

内核 Release 正文里提到的运行号：`44282222321`、`44282222662`、`44282224484`、`44282451342`、`44282894436`、`44284638177`。它们来自正文，本文不逐个回读其结论。

## 三、TestFlight（第三发布面）

该提交上 `apple-testflight.yml` **没有任何运行**（该工作流最早的运行时间晚于本版发布）。
App Store Connect 侧的上传/处理/内部组状态无法用 `gh` 复核，因此本文**不声称**本版已完成 TestFlight 验收。

## 四、回读时间

- **原发布当时的回读时刻**：不可考。没有任何来源记录它，本文不编造一个时间。
- **本补记的回读时刻**：2026-12-02，用文末命令一次性重读；值与本文件逐项一致。

## 五、必须记住的歧义

- **发布 run 是 attempt 2。** attempt 1 的作业结论已不在 `jobs` 接口里（该接口只回读当前 attempt），因此这里只能断言“attempt 2 重跑了全部作业并发布成功”，不能声称 attempt 1 的失败原因。这正是 v0.1.46 事故里 `run_attempt` 与 Apple 身份耦合的同一类风险位。

## 六、用途与复跑

用途：固定 tag 与剥离 SHA（供 `git show` / `git diff <ref> <ref>` 使用），并保留 §3 要求的九项
发布事实，避免“某个版本到底对应哪个提交”再被 `git describe` 之类的方法误判。

```bash
git -C <repo> ls-remote --tags origin 'refs/tags/v0.1.53' 'refs/tags/v0.1.53^{}'
git -C <repo> cat-file -p refs/tags/v0.1.53            # 附注标签与 tagger
gh api repos/Piggy-Cat-bit-shadow/JiejieBox/releases/tags/v0.1.53
gh run list -R Piggy-Cat-bit-shadow/JiejieBox --commit bc7eab50fc63131ad7b28295965b43b8ef2cba01 --limit 30 --json databaseId,workflowName,conclusion,event
gh api repos/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/<id>        # run_attempt
gh api repos/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/<id>/jobs    # stage / publish
git -C <repo> ls-tree bc7eab50fc63131ad7b28295965b43b8ef2cba01 clients/apple clients/android clients/desktop
git -C <repo> cat-file -s 'bc7eab50fc63131ad7b28295965b43b8ef2cba01:release/source-lock.json'
gh release view v0.1.53 -R Piggy-Cat-bit-shadow/satelite-one --json assets,isDraft
gh run list -R Piggy-Cat-bit-shadow/JiejieBox --workflow apple-testflight.yml --limit 100 --json databaseId,headSha,conclusion,createdAt
```
