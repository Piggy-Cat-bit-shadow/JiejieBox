# RELEASE 0.1.54 交接记录（补记）

**补记日**：2026-12-02。**取证方式**：本文每个身份值都由 `git ls-remote` / `gh api` 重新读出，
复跑命令见文末；不写没有来源的数字。

**为什么是补记**：0.1.54 发布时没有留交接文档。发布提交内 `docs/releases/` 的交接最高只到 `0.1.51`；
补记提交之前（`fdaee861b^`）最高已到 `0.1.59`。两种读法都说明当时确实缺这一份，
而不是“后来才丢”。

## 一、内核（主仓）

| 项 | 值 |
|---|---|
| 版本 | `0.1.54`（该提交 `release/JIEJIE_VERSION` = `0.1.54`） |
| 正式 tag | `v0.1.54`（附注对象 `d4b09d900d3c4a7f2f6ab634f5de422cac4d4d1c`；`JiejieBox release <actions@users.noreply.github.com> 1795127346 +0000`） |
| **tag 剥离后的完整 SHA** | **`894de2062dfa25b96367e974116c1ad287fadfee`** |
| Release URL | https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.54 |
| 公开状态 | 非 draft、非 prerelease；`created_at=2026-11-19T22:29:06Z`、`published_at=2026-11-19T22:29:19Z` |
| `Kernel release` 运行 | run [`44625107876`](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/44625107876)，attempt **1**，`publish` 作业 `success` |
| 发布正文 | 非空，6668 字符 |
| 当日依赖 pin | `release/source-lock.json` 存在于该提交，2789 字节 |
| `clients/apple` | `2e5b71fa59809b17faff1e24ab2e56caee52612e` |
| `clients/android` | `9816e0068c82397e0ae48966cec982c0fd3dee18` |
| `clients/desktop` | `1bd68313caaca2986983a93d6dae18d11af80541` |
| Libbox 摘要 | `jiejie-libbox-apple-0.1.54.tar.gz` = `sha256:5c52ff211294ec56ae4a9aae6309b33a27d5e26c286fe5ea783a8bedde615e4f` |

### 公开附件（8 项，逐项 digest）

| 资产 | sha256 | 字节 |
|---|---|---|
| `jiejie-ios-selfsign-unsigned-0.1.54.ipa` | `sha256:9dbba291e7f6925ffbd45b3052c0827d4c7c731db83efec92a6957e871531883` | 47786163 |
| `jiejie-libbox-apple-0.1.54.tar.gz` | `sha256:5c52ff211294ec56ae4a9aae6309b33a27d5e26c286fe5ea783a8bedde615e4f` | 78595417 |
| `jiejie-sing-box-android-arm64-v0.1.54.tar.gz` | `sha256:c0c35dc0bea52f433f2c0c954209b2c500a0989dcabd76cd2134f934d86a7259` | 30369041 |
| `jiejie-sing-box-linux-amd64-v0.1.54.tar.gz` | `sha256:066eef05085f23c2d0eb955d633cd76f78226cc51d432be3a7ed69276d44b79e` | 28654815 |
| `jiejie-sing-box-macos-arm64-v0.1.54.tar.gz` | `sha256:87d85529afdf1b2f8f587f2d6f81858551466b012d933a049d56f68ddab10def` | 30416565 |
| `jiejie-sing-box-windows-amd64-v0.1.54.tar.gz` | `sha256:6bc93cd480e1b974d7aff2a62b78680d218ebf1d8c24944e6acf3b8f0dd87c46` | 28981763 |
| `Jiejiebox-v0.1.54-windows-x64.exe` | `sha256:100a9a40315ea878c043e0a128672e98e064ebb8b2a6d31d4410cbf4c78a3fc9` | 116681840 |
| `SHA256SUMS` | `sha256:7241781554a19a9203333e3fa0c05815f1a2916806958944e399f678b5c185d2` | 746 |

## 二、Satelite 安卓客户端

| 项 | 值 |
|---|---|
| tag | `v0.1.54`（非 draft、非 prerelease，created `2026-11-19T22:33:17Z`） |
| URL | https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.54 |
| 附件（5 项） | `apksigner-verify.txt`、`build-info.json`、`satelite-one-0.1.54-arm64-v8a-signed-v0.1.54.apk`、`satelite-one-0.1.54-x86_64-signed-v0.1.54.apk`、`SHA256SUMS.txt` |
| `build-info.json` | `app_version=0.1.54`、`app_version_code=66`、`core_commit=894de2062dfa25b96367e974116c1ad287fadfee` |
| `core_commit` 与内核剥离 SHA 一致 | **是** |

内核 Release 正文里提到的运行号：`44610681999`、`44620291161`、`44620291244`、`44622051206`、`44623743277`。它们来自正文，本文不逐个回读其结论。

## 三、TestFlight（第三发布面）

该提交上 `apple-testflight.yml` **没有任何运行**（该工作流最早的运行时间晚于本版发布）。
App Store Connect 侧的上传/处理/内部组状态无法用 `gh` 复核，因此本文**不声称**本版已完成 TestFlight 验收。

## 四、回读时间

- **原发布当时的回读时刻**：不可考。没有任何来源记录它，本文不编造一个时间。
- **本补记的回读时刻**：2026-12-02，用文末命令一次性重读；值与本文件逐项一致。

## 六、用途与复跑

用途：固定 tag 与剥离 SHA（供 `git show` / `git diff <ref> <ref>` 使用），并保留 §3 要求的九项
发布事实，避免“某个版本到底对应哪个提交”再被 `git describe` 之类的方法误判。

```bash
git -C <repo> ls-remote --tags origin 'refs/tags/v0.1.54' 'refs/tags/v0.1.54^{}'
git -C <repo> cat-file -p refs/tags/v0.1.54            # 附注标签与 tagger
gh api repos/Piggy-Cat-bit-shadow/JiejieBox/releases/tags/v0.1.54
gh run list -R Piggy-Cat-bit-shadow/JiejieBox --commit 894de2062dfa25b96367e974116c1ad287fadfee --limit 30 --json databaseId,workflowName,conclusion,event
gh api repos/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/<id>        # run_attempt
gh api repos/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/<id>/jobs    # stage / publish
git -C <repo> ls-tree 894de2062dfa25b96367e974116c1ad287fadfee clients/apple clients/android clients/desktop
git -C <repo> cat-file -s '894de2062dfa25b96367e974116c1ad287fadfee:release/source-lock.json'
gh release view v0.1.54 -R Piggy-Cat-bit-shadow/satelite-one --json assets,isDraft
gh run list -R Piggy-Cat-bit-shadow/JiejieBox --workflow apple-testflight.yml --limit 100 --json databaseId,headSha,conclusion,createdAt
```
