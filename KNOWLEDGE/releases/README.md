# 版本知识库（Release knowledge：逐版变化与证据入口）

本目录回答一个模块知识不回答的问题：**这一版相对上一版，用户拿到了什么、证据在哪。**
它不替代模块知识（机制现状），也不替代发布事实块（发布身份）——三者分工见下，读任何一页前先确认
自己在读哪一层。

| 层 | 回答的问题 | 主落点 | 是否有版本维度 |
|---|---|---|---|
| 发布事实 | 这一版发布了什么：tag → 剥离 SHA、附件、运行、三个发布面（内核 / Satelite / TestFlight） | [`modules/ci-release.md`](../modules/ci-release.md) 的 `v0.1.NN 发布事实` 块（格式见 [`REFRESH.md`](../REFRESH.md) §43.3） | 每版一块 |
| **版本页**（本目录） | 这一版**代码上**变了什么：按模块的用户可见变化、配置与默认值、兼容边界、依赖与跨仓工作 | `releases/v0.1.NN.md` | 每版一页 |
| 模块知识 | 某个机制现在为什么这样、必须保住什么、怎么复验 | [`modules/`](../modules/README.md) | 无（按固定目标带日期） |

**两层来源必须分开。** 发布身份以**正式 tag 的树**为准；`BASELINE.md` 的 pin 表描述的是**树 tip 的当前消费**，
tag 之后 `testing` 还会继续前进、换 pin。直接把 BASELINE 的 pin 抄进版本页，就是把「当前消费」写成「本版发布了什么」。
版本页一律从 `'vX.Y.Z^{}'` 读锁：

```sh
git show 'v0.1.60^{}:release/source-lock.json'
git show 'v0.1.60^{}:go.mod'
git ls-remote origin 'refs/tags/v0.1.60' 'refs/tags/v0.1.60^{}'
```

---

## 1. 状态词表

版本页与下表只用这五个状态词，不得混用：

```text
FILLED        已回填：页首固定了起止 tag 与剥离 SHA，正文每条带证据，覆盖清单齐全
PARTIAL       部分回填：说清缺哪一节（模块 / 依赖 / 客户端 / 发布面之一）
INDEXED-ONLY  索引里有这一版，没有版本页——从索引能查到 tag、剥离 SHA、发布事实；查不到代码变化
GAP           空档：版本号被判为存在过，但既无 tag 也无公开发布，依据不足
NOT-A-RELEASE 不是本仓发布（例如继承来的上游 tag）
```

`FILLED` 不等于「全部模块重审」：它只覆盖该版**实际有差异**的模块，页末的覆盖清单会写明哪些仓/目录
是「已核且无用户可见变化」，哪些是「未核」。

---

## 2. 正式发布索引

按发布时间排序，覆盖统计见第 5 节。`对比基线` 是**上一个正式发布**，版本页的差异范围就是
`<基线 tag>^{}..<本版 tag>^{}`；中间若存在只有 tag 的版本（见 §3），它们的提交落在该范围内，
**不单独成页**——没有公开发布就没有可核对的发布身份。

`发布时间` 取自 GitHub Releases 的 `published_at`（UTC），不是提交日期。

| 版本 | tag | tag 剥离提交 | 公开发布 (UTC) | 对比基线 | 发布事实 | 版本页 |
|---|---|---|---|---|---|---|
| `0.1` | `v0.1` | `62d8b7a7d2a0` | 2026-09-30T09:05:24Z | （首个正式发布） | — | [v0.1.md](v0.1.md) `FILLED` |
| `0.1.3` | `v0.1.3` | `4f999d461431` | 2026-10-06T16:03:04Z | `0.1` | — | [v0.1.3.md](v0.1.3.md) `FILLED` |
| `0.1.4` | `v0.1.4` | `5381be0b0abe` | 2026-10-07T01:19:51Z | `0.1.3` | — | [v0.1.4.md](v0.1.4.md) `FILLED` |
| `0.1.5` | `v0.1.5` | `e70f3d2c8527` | 2026-10-07T11:13:59Z | `0.1.4` | — | [v0.1.5.md](v0.1.5.md) `FILLED` |
| `0.1.6` | `v0.1.6` | `a267e99e0bf1` | 2026-10-12T04:35:34Z | `0.1.5` | — | [v0.1.6.md](v0.1.6.md) `FILLED` |
| `0.1.8` | `v0.1.8` | `455458c766c3` | 2026-10-14T13:39:08Z | `0.1.6` | — | [v0.1.8.md](v0.1.8.md) `FILLED` |
| `0.1.9` | `v0.1.9` | `5fc4f9366a60` | 2026-10-14T15:28:51Z | `0.1.8` | — | [v0.1.9.md](v0.1.9.md) `FILLED` |
| `0.1.10` | `v0.1.10` | `9711a97d0450` | 2026-10-14T18:58:23Z | `0.1.9` | — | [v0.1.10.md](v0.1.10.md) `FILLED` |
| `0.1.16` | `v0.1.16` | `873c4e631334` | 2026-10-16T16:02:38Z | `0.1.10` | — | [v0.1.16.md](v0.1.16.md) `FILLED` |
| `0.1.17` | `v0.1.17` | `5e337a35515a` | 2026-10-17T01:07:09Z | `0.1.16` | — | [v0.1.17.md](v0.1.17.md) `FILLED` |
| `0.1.18` | `v0.1.18` | `42222237dca0` | 2026-10-17T14:21:56Z | `0.1.17` | — | [v0.1.18.md](v0.1.18.md) `FILLED` |
| `0.1.19` | `v0.1.19` | `7ff857dbe101` | 2026-10-17T15:26:22Z | `0.1.18` | — | [v0.1.19.md](v0.1.19.md) `FILLED` |
| `0.1.20` | `v0.1.20` | `f18c5e1b91cc` | 2026-10-17T23:06:15Z | `0.1.19` | — | [v0.1.20.md](v0.1.20.md) `FILLED` |
| `0.1.21` | `v0.1.21` | `1cd71d073bc1` | 2026-10-19T16:48:56Z | `0.1.20` | — | [v0.1.21.md](v0.1.21.md) `FILLED` |
| `0.1.22` | `v0.1.22` | `25b99bafac78` | 2026-10-20T22:21:33Z | `0.1.21` | — | [v0.1.22.md](v0.1.22.md) `FILLED` |
| `0.1.23` | `v0.1.23` | `2a2b3cc2635a` | 2026-10-21T04:04:32Z | `0.1.22` | — | [v0.1.23.md](v0.1.23.md) `FILLED` |
| `0.1.24` | `v0.1.24` | `3c27a0e4a7bd` | 2026-10-22T07:32:45Z | `0.1.23` | — | [v0.1.24.md](v0.1.24.md) `FILLED` |
| `0.1.25` | `v0.1.25` | `271bbfdae943` | 2026-10-25T07:01:00Z | `0.1.24` | — | [v0.1.25.md](v0.1.25.md) `FILLED` |
| `0.1.26` | `v0.1.26` | `57b96bca3acc` | 2026-10-25T08:40:42Z | `0.1.25` | — | [v0.1.26.md](v0.1.26.md) `FILLED` |
| `0.1.27` | `v0.1.27` | `eb0b5857994a` | 2026-10-25T22:48:53Z | `0.1.26` | — | [v0.1.27.md](v0.1.27.md) `FILLED` |
| `0.1.28` | `v0.1.28` | `ae54b2cd4dc7` | 2026-10-27T09:28:40Z | `0.1.27` | — | [v0.1.28.md](v0.1.28.md) `PARTIAL` |
| `0.1.30` | `v0.1.30` | `6112aa170522` | 2026-10-27T17:18:19Z | `0.1.28` | — | [v0.1.30.md](v0.1.30.md) `PARTIAL` |
| `0.1.31` | `v0.1.31` | `cb71cf80d722` | 2026-10-28T00:38:59Z | `0.1.30` | — | [v0.1.31.md](v0.1.31.md) `FILLED` |
| `0.1.32` | `v0.1.32` | `8129c987aac8` | 2026-10-28T08:57:16Z | `0.1.31` | — | [v0.1.32.md](v0.1.32.md) `FILLED` |
| `0.1.33` | `v0.1.33` | `a0bbf666dec8` | 2026-10-28T11:47:59Z | `0.1.32` | — | [v0.1.33.md](v0.1.33.md) `FILLED` |
| `0.1.34` | `v0.1.34` | `0067b03e377f` | 2026-10-29T05:34:42Z | `0.1.33` | `ci-release.md` 对应历史节 | [v0.1.34.md](v0.1.34.md) `FILLED` |
| `0.1.35` | `v0.1.35` | `ff23cd8342e5` | 2026-10-31T23:54:44Z | `0.1.34` | — | [v0.1.35.md](v0.1.35.md) `FILLED` |
| `0.1.36` | `v0.1.36` | `a0490ad214b7` | 2026-11-01T01:01:23Z | `0.1.35` | — | [v0.1.36.md](v0.1.36.md) `FILLED` |
| `0.1.37` | `v0.1.37` | `ff47b2fe95c6` | 2026-11-02T01:28:03Z | `0.1.36` | — | [v0.1.37.md](v0.1.37.md) `FILLED` |
| `0.1.39` | `v0.1.39` | `fc7e400243d4` | 2026-11-05T11:19:26Z | `0.1.37` | `ci-release.md` 对应历史节 | [v0.1.39.md](v0.1.39.md) `FILLED` |
| `0.1.42` | `v0.1.42` | `9856b04964b5` | 2026-11-07T03:17:44Z | `0.1.39` | `ci-release.md` 对应历史节 | [v0.1.42.md](v0.1.42.md) `FILLED` |
| `0.1.43` | `v0.1.43` | `0d63a7a16dd4` | 2026-11-07T05:59:22Z | `0.1.42` | — | [v0.1.43.md](v0.1.43.md) `FILLED` |
| `0.1.44` | `v0.1.44` | `3b6ec64f7145` | 2026-11-07T16:54:35Z | `0.1.43` | `ci-release.md` 对应历史节 | [v0.1.44.md](v0.1.44.md) `FILLED` |
| `0.1.45` | `v0.1.45` | `97091ce3637e` | 2026-11-13T04:08:10Z | `0.1.44` | — | [v0.1.45.md](v0.1.45.md) `FILLED` |
| `0.1.46` | `v0.1.46` | `c795bb5cbbcd` | 2026-11-13T10:22:41Z | `0.1.45` | `ci-release.md` 0.1.46 节 | [v0.1.46.md](v0.1.46.md) `FILLED` |
| `0.1.47` | `v0.1.47` | `c50336676eb9` | 2026-11-13T23:02:35Z | `0.1.46` | `ci-release.md` §v0.1.47 | [v0.1.47.md](v0.1.47.md) `FILLED` |
| `0.1.48` | `v0.1.48` | `5017b8864dca` | 2026-11-14T07:29:27Z | `0.1.47` | `ci-release.md` §v0.1.48 | [v0.1.48.md](v0.1.48.md) `FILLED` |
| `0.1.49` | `v0.1.49` | `4e2b5d9f26db` | 2026-11-14T11:42:47Z | `0.1.48` | `ci-release.md` §v0.1.49 | [v0.1.49.md](v0.1.49.md) `FILLED` |
| `0.1.50` | `v0.1.50` | `934a290d4477` | 2026-11-14T20:08:33Z | `0.1.49` | `ci-release.md` §v0.1.50 | [v0.1.50.md](v0.1.50.md) `FILLED` |
| `0.1.51` | `v0.1.51` | `1bf3c91613da` | 2026-11-15T14:26:13Z | `0.1.50` | `ci-release.md` §v0.1.51 | [v0.1.51.md](v0.1.51.md) `FILLED` |
| `0.1.52` | `v0.1.52` | `e3aa2bb816dc` | 2026-11-17T02:26:52Z | `0.1.51` | `ci-release.md` §v0.1.52 | [v0.1.52.md](v0.1.52.md) `FILLED` |
| `0.1.53` | `v0.1.53` | `bc7eab50fc63` | 2026-11-18T11:50:22Z | `0.1.52` | `ci-release.md` §v0.1.53 | [v0.1.53.md](v0.1.53.md) `FILLED` |
| `0.1.54` | `v0.1.54` | `894de2062dfa` | 2026-11-19T22:29:19Z | `0.1.53` | `ci-release.md` §v0.1.54 | [v0.1.54.md](v0.1.54.md) `FILLED` |
| `0.1.55` | `v0.1.55` | `70e9109e9166` | 2026-11-20T16:39:41Z | `0.1.54` | `ci-release.md` §v0.1.55 | [v0.1.55.md](v0.1.55.md) `FILLED` |
| `0.1.56` | `v0.1.56` | `b3c3606b767d` | 2026-11-28T07:08:22Z | `0.1.55` | `ci-release.md` §v0.1.56 | [v0.1.56.md](v0.1.56.md) `FILLED` |
| `0.1.57` | `v0.1.57` | `381179eefe3e` | 2026-11-29T17:19:32Z | `0.1.56` | `ci-release.md` §v0.1.57 | [v0.1.57.md](v0.1.57.md) `FILLED` |
| `0.1.58` | `v0.1.58` | `2174d5bc6011` | 2026-12-01T21:37:53Z | `0.1.57` | `ci-release.md` §v0.1.58 | [v0.1.58.md](v0.1.58.md) `FILLED` |
| `0.1.59` | `v0.1.59` | `42912dab39ac` | 2026-12-02T04:27:52Z | `0.1.58` | `ci-release.md` §v0.1.59 | [v0.1.59.md](v0.1.59.md) `FILLED` |
| `0.1.60` | `v0.1.60` | `a46a30cb83b4` | 2026-12-09T19:39:21Z | `0.1.59` | `ci-release.md` §v0.1.60 | [v0.1.60.md](v0.1.60.md) `FILLED` |
| `0.1.61` | `v0.1.61` | `638a2d80e159` | 2026-12-13T21:08:31Z | `0.1.60` | `ci-release.md` §v0.1.61 | [v0.1.61.md](v0.1.61.md) `FILLED` |
| `0.1.62` | `v0.1.62` | `5bed62ead7b0` | 2026-12-15T04:28:02Z | `0.1.61` | `ci-release.md` §v0.1.62 | [v0.1.62.md](v0.1.62.md) `FILLED` |
| `0.1.63` | `v0.1.63` | `ef649d2e3535` | 2026-12-15T20:08:09Z | `0.1.62` | `ci-release.md` §v0.1.63 | [v0.1.63.md](v0.1.63.md) `FILLED` |
| `0.1.64` | `v0.1.64` | `5f545dc7f06d` | 2026-12-16T11:30:25Z | `0.1.63` | `ci-release.md` §v0.1.64 | [v0.1.64.md](v0.1.64.md) `FILLED` |
| `0.1.65` | `v0.1.65` | `569dcc2f1873` | 2026-12-16T19:08:19Z | `0.1.64` | `ci-release.md` §v0.1.65 | [v0.1.65.md](v0.1.65.md) `FILLED` |
| `0.1.66` | `v0.1.66` | `1d022440784c` | 2026-12-21T11:14:32Z | `0.1.65` | `ci-release.md` §v0.1.66 | [v0.1.66.md](v0.1.66.md) `FILLED` |
| `0.1.67` | `v0.1.67` | `da0687ff6ce7` | 2026-12-21T20:57:55Z | `0.1.66` | `ci-release.md` §v0.1.67 | [v0.1.67.md](v0.1.67.md) `FILLED` |
| `0.1.68` | `v0.1.68` | `d684aa66b436` | 2026-12-25T04:33:15Z | `0.1.67` | `ci-release.md` §v0.1.68 | [v0.1.68.md](v0.1.68.md) `FILLED` |
| `0.1.69` | `v0.1.69` | `959b88c72ecb` | 2026-12-26T01:16:19Z | `0.1.68` | `ci-release.md` §v0.1.69 | [v0.1.69.md](v0.1.69.md) `FILLED` |
| `0.1.70` | `v0.1.70` | `0c4deb5a138c` | 2026-12-26T10:50:49Z | `0.1.69` | `ci-release.md` §v0.1.70 | [v0.1.70.md](v0.1.70.md) `FILLED` |
| `0.1.71` | `v0.1.71` | `f434ca5fcc64` | 2026-12-31T11:48:09Z | `0.1.70` | `ci-release.md` §v0.1.71 | [v0.1.71.md](v0.1.71.md) `FILLED` |
| `0.1.72` | `v0.1.72` | `11d6651551bc` | 2027-01-01T04:51:24Z | `0.1.71` | `ci-release.md` §v0.1.72 | [v0.1.72.md](v0.1.72.md) `FILLED` |
| `0.1.73` | `v0.1.73` | `4b06e6f173bc` | 2027-01-01T14:13:47Z | `0.1.72` | `ci-release.md` §v0.1.73 | [v0.1.73.md](v0.1.73.md) `FILLED` |
| `0.1.74` | `v0.1.74` | `3e0868e38c0d` | 2027-01-01T17:37:33Z | `0.1.73` | `ci-release.md` §v0.1.74 | [v0.1.74.md](v0.1.74.md) `FILLED` |
| `0.1.75` | `v0.1.75` | `7429a6d37300` | 2027-01-02T08:57:08Z | `0.1.74` | `ci-release.md` §v0.1.75 | [v0.1.75.md](v0.1.75.md) `FILLED` |

生成方式（可复跑）：`gh api --paginate "repos/Piggy-Cat-bit-shadow/JiejieBox/releases?per_page=100"` 取公开发布，
`git tag --list 'v0.1*'` 取本地 tag，`git rev-parse '<tag>^{}'` 取剥离提交，`git ls-remote --tags origin`
确认 tag 是否已推远端。2026-12-12 实测：公开发布 **49**、draft 0、prerelease 0、
「公开发布但本地无 tag」0 项、「本地有 tag 但远端没有」0 项。

---

## 3. 有 tag 但未有公开发布的版本

这些 tag **已推到 `origin`**（`git ls-remote --tags origin` 能查到），但 GitHub Releases 里没有对应条目，
也没有可核对的附件与运行。它们按「未确认版本」单列，不建版本页；其提交落在相邻两版的比较范围内。

| tag | tag 类型 | 剥离提交 | 日期 | 当时状态（依据） |
|---|---|---|---|---|
| `v0.1.0` | lightweight | `0ca7d1595578` | 2022-08-12 | **不是本仓发布**：上游 sing-box 的 `v0.1.0` tag 对象，作者 `世界`，不是产品线祖先。归档报告已写明「there is no `v0.1.1` or `v0.1.2`」（`docs/archive/2026-10-dev-cycle/KNOWLEDGE_STAGE2_REINFORCEMENT_REPORT.md:96`） |
| `v0.1.7` | annotated | `6f0d5519c748` | 2026-10-14 | 发布工具迭代中的 tag，被明确保持不动、不重切（`KNOWLEDGE/reports/release/CI_RELEASE_POST_GREEN_OPTIMIZATION_REPORT.md:181`：「`v0.1.7` tag (not moved, not re-cut)」）；无 Release 对象 |
| `v0.1.11` | annotated | `c781d96c635b` | 2026-10-16 | **held failed candidate**：gate 6 FAIL，结论是「`v0.1.11` stays the held failed candidate」，建议升到 0.1.12（`KNOWLEDGE/reports/release/PHASE5_FINISH_ASSESSMENT.md:5,82-83`） |
| `v0.1.12` | lightweight | `3f4e5b559ac3` | 2026-10-16 | 0.1.11 之后的候选号（`chore(release): candidate 0.1.12 …`）；同窗口全部是候选提交，未产生 Release |
| `v0.1.13` | lightweight | `3066876e6af9` | 2026-10-16 | 同上（`candidate 0.1.13`）；无 Release |
| `v0.1.14` | lightweight | `41529f7c6dbb` | 2026-10-16 | 同上（`candidate 0.1.14`）；无 Release |
| `v0.1.15` | lightweight | `26643a5fb049` | 2026-10-16 | 窗口末期：内核吞错修复已合入，**门禁仍失败**（`KNOWLEDGE/reports/README.md:112` 登记的 `PHASE5_V0.1.15_CORE_FIX_STATUS.md` 标题）；无 Release |
| `v0.1.40` | annotated | `0de1c13dcb35` | 2026-11-07 | 只有 tag、无公开 Release；直接阻断是 Windows 安装器在该 SHA **查不到运行**（`docs/releases/RELEASE-0.1.40-READINESS-2026-11-07.md:32`）；下一份交接明确写「`v0.1.42` 是 0.1.39 之后第一个公开正式版；`v0.1.40` 只有 tag…，0.1.41 未被使用」（`docs/releases/RELEASE-0.1.42-HANDOFF.md:19-20`） |

**版本号空档**（今天既无 tag 也无 Release）：`0.1.1`、`0.1.2`、`0.1.29`、`0.1.38`、`0.1.41`。

| 号 | 依据 |
|---|---|
| `0.1.1` / `0.1.2` | 归档报告明确「there is no `v0.1.1` or `v0.1.2`」（同上）；首版 `v0.1` 之后直接是 `v0.1.3` |
| `0.1.29` | Release 运行 `40520844453` 因 macOS 失败停止，随后以 `0.1.30` 发布；`docs/RELEASE-PLAYBOOK.md:161` 记录该失败与「基础设施失败先原 SHA 重试，勿改版本求解排队问题」的教训 |
| `0.1.38` | **这个 tag 曾经存在过**：`fc7e400`（`release(0.1.39): cut 0.1.39 instead of 0.1.38`）的正文写明「a tag already existed at the previous commit, and this repository does not move published tags」，因为 flatten 拒绝了自签 IPA，候选改为 0.1.39。今天本地与远端都查不到该 ref，**未找到远端推送或删除记录**（无运行时日志、无交接文档），只有那条提交正文能证明它存在过。这一条本身就是覆盖缺口，写在这里而不是推测过程 |
| `0.1.41` | 未使用（`docs/releases/RELEASE-0.1.42-HANDOFF.md:19-20`：`0.1.41` 未被使用） |

**这一节的方法学结论**（都对后续回填有用）：

- **「今天没有 tag」不等于「从未存在过」**：`0.1.38` 就是反例——tag 出现过、因产物与承诺不一致被弃用；
  今天本地与远端都没有这个 ref，**推送与删除的过程没有留下记录**，只有提交正文能证明它存在过。
- **版本号连续不代表每个号都发布过**：判断「正式发布」只看 GitHub Releases + 可核对附件 + 发布运行，
  不看 `release/JIEJIE_VERSION` 的历史值，也不看版本号是否填满。
- **候选 tag 不建版本页**：没有公开发布就没有可核对的发布身份；它们的提交已经落在相邻两版的比较范围内，
  在那一版的「剩余不确定项」里按名列出即可。

---

## 4. 首次可查边界

| 问题 | 结论 | 证据 |
|---|---|---|
| 首个正式发布 | **`v0.1`**（Release 标题 `v0.1.0`，tag 名是 `v0.1`），发布于 `2026-09-30T09:05:24Z`，tag 对象 `acad4fb3cbf2` → 提交 `62d8b7a7d2a022091c516d649bbec5f878341b13`（`release: v0.1`） | `gh api repos/.../releases`；`git cat-file -t v0.1` = `tag`；`git rev-parse 'v0.1^{}'` |
| 首版的上游对应线 | 与 `upstream/testing` 的最近共同祖先是 `4537a1ac0`（2026-09-25）；首版可达历史中有 839 个提交不在任何 `upstream` ref 的可达历史内——这只说明「含大量上游不可达提交」，**不能**据此判断作者归属（见 `BASELINE.md` §provenance） | `git merge-base 'v0.1^{}' upstream/testing`；`git rev-list --count 'v0.1^{}' --not --remotes=upstream` |
| 早于首版能查到什么 | 只有继承来的上游 tag `v0.1.0`（2022-08-12，作者 `世界`，**不是产品线祖先**）。本仓没有早于 `v0.1` 的发布对象 | 见 §3 表第一行 |
| 末版（截至 2027-01-02） | `v0.1.75` → `7429a6d373001d038a947d876d5542e4b0181757`，2027-01-02T08:57:08Z | 同索引表末行，下游状态见[发布事实](../modules/ci-release.md) |
| 可以回查多早的代码差异 | 从 `v0.1` 起，每一对相邻正式发布都能算 `git diff`；但**证据强度随版本递减**：`0.1.47` 起有 §43.3 发布事实块，`0.1.40` 起有 `docs/releases/*-HANDOFF.md`，更早的版本只有 tag 与公告 | `git ls-files docs/releases/`；`git grep -n '^## v0\.1\.' -- KNOWLEDGE/modules/ci-release.md` |

---

## 5. 覆盖现状

| 项 | 当前值 |
|---|---|
| `FILLED` | 按第 2 节状态列统计，61 页 |
| `PARTIAL` | [v0.1.28](v0.1.28.md)、[v0.1.30](v0.1.30.md) 共 2 页，缺口见各版记录 |
| `GAP` | 5 个号：`0.1.1`、`0.1.2`、`0.1.29`、`0.1.38`、`0.1.41` |
| `NOT-A-RELEASE` | `v0.1.0`（上游 tag） |

截至 `v0.1.75`，本表 **64 个正式发布全部有版本页**（62 FILLED、2 PARTIAL）。发布交接按 [docs/releases](../../docs/releases/) 中实际文件核对；独立交接现有34份，早期30版只保留[缺口审计](../../docs/releases/HANDOFF-GAP-AUDIT.md)与正式版本页。

回填顺序、方法与验收条件见 [`REFRESH.md`](../REFRESH.md) §28A 与 [`TEMPLATE.md`](TEMPLATE.md)。

---

<!-- revert-inventory:begin -->

### 5A. 回滚与撤回（全量清单）

口径：`git log v0.1..v0.1.60 --grep` 命中标题含 `Revert` 或以 `revert` 开头的提交，按**首次包含它的正式 tag** 归组。每行是可回查的撤销；版本页在对应条目里写清「撤回了什么、最终树里是哪一版」。

| 落入版本 | 撤销提交 | 标题 |
|---|---|---|
| `0.1.3` | `4b75589` | Revert "fix(tun): release the auto-redirect output mark when construction fails" |
| `0.1.3` | `eb3b090` | Revert "fix(route): read the auto-redirect output mark atomically and tolerate no fwmark support" |
| `0.1.6` | `e661258` | Revert "fix(apple): a sleep edge begins a measurement only when the device level moves" |
| `0.1.22` | `1c64f1a` | Revert "ci(naive): run the native self-test in the macos client verification" |
| `0.1.39` | `73cf43e` | ﻿Revert "experiment: point this branch's Apple source at the feature branch" |
| `0.1.60` | `e12ccfc` | Revert "fix(ci): give the Apple regression tests the pinned SHA instead of asking the network" |
| `0.1.60` | `75be19d` | Revert "ci(apple): let a run ask for the GitHub-hosted macOS images" |
| `0.1.60` | `51b3e51` | revert(ci): verify runs on the long-lived branch only |
| `0.1.60` | `600429a` | Revert "fix(sniff): never let a sniffed name replace a Fake-IP flow's mapped domain" |
| `0.1.60` | `44cd9bb` | revert: keep the Go core on the Mac; hosted macOS cannot be relied on |

共 **10** 条。查法：`git log --format='%H %s' v0.1..v0.1.60 | grep -i revert`。
<!-- revert-inventory:end -->

<!-- repo-index:begin -->

### 5B. 仓 → 出现过的版本（反查表）

口径：从每个版本页的「跨仓核验」附录里取 `模块：旧 → 新` 行，按仓聚合成版本列表。用来回答「这个仓在哪些版本里动过、对应哪一页」。

| 仓 / 模块 | 出现版本（按发布顺序） | 页数 |
|---|---|---|
| `clients/apple` | [0.1.3](v0.1.3.md)、[0.1.4](v0.1.4.md)、[0.1.5](v0.1.5.md)、[0.1.6](v0.1.6.md)、[0.1.8](v0.1.8.md)、[0.1.20](v0.1.20.md)、[0.1.21](v0.1.21.md)、[0.1.22](v0.1.22.md)、[0.1.26](v0.1.26.md)、[0.1.28](v0.1.28.md)、[0.1.32](v0.1.32.md)、[0.1.34](v0.1.34.md)、[0.1.35](v0.1.35.md)、[0.1.39](v0.1.39.md)、[0.1.42](v0.1.42.md)、[0.1.44](v0.1.44.md)、[0.1.45](v0.1.45.md)、[0.1.49](v0.1.49.md)、[0.1.50](v0.1.50.md)、[0.1.51](v0.1.51.md)、[0.1.55](v0.1.55.md)、[0.1.56](v0.1.56.md)、[0.1.60](v0.1.60.md)、[0.1.68](v0.1.68.md)、[0.1.69](v0.1.69.md)、[0.1.70](v0.1.70.md)、[0.1.71](v0.1.71.md)、[0.1.72](v0.1.72.md)、[0.1.73](v0.1.73.md)、[0.1.74](v0.1.74.md) | 30 |
| `clients/desktop` | [0.1.8](v0.1.8.md)、[0.1.16](v0.1.16.md)、[0.1.17](v0.1.17.md)、[0.1.20](v0.1.20.md)、[0.1.25](v0.1.25.md)、[0.1.34](v0.1.34.md)、[0.1.35](v0.1.35.md)、[0.1.45](v0.1.45.md)、[0.1.50](v0.1.50.md)、[0.1.55](v0.1.55.md)、[0.1.56](v0.1.56.md)、[0.1.60](v0.1.60.md)、[0.1.71](v0.1.71.md) | 13 |
| `github.com/sagernet/sing-tun` | [0.1.39](v0.1.39.md)、[0.1.45](v0.1.45.md)、[0.1.48](v0.1.48.md)、[0.1.49](v0.1.49.md)、[0.1.50](v0.1.50.md)、[0.1.52](v0.1.52.md)、[0.1.54](v0.1.54.md)、[0.1.57](v0.1.57.md)、[0.1.58](v0.1.58.md)、[0.1.60](v0.1.60.md)、[0.1.68](v0.1.68.md)、[0.1.69](v0.1.69.md)、[0.1.71](v0.1.71.md)、[0.1.72](v0.1.72.md) | 14 |
| `clients/android` | [0.1.6](v0.1.6.md)、[0.1.30](v0.1.30.md)、[0.1.34](v0.1.34.md)、[0.1.45](v0.1.45.md)、[0.1.60](v0.1.60.md)、[0.1.68](v0.1.68.md)、[0.1.69](v0.1.69.md)、[0.1.70](v0.1.70.md)、[0.1.71](v0.1.71.md)、[0.1.72](v0.1.72.md)、[0.1.73](v0.1.73.md)、[0.1.74](v0.1.74.md)、[0.1.75](v0.1.75.md) | 13 |
| `github.com/sagernet/quic-go` | [0.1.45](v0.1.45.md)、[0.1.50](v0.1.50.md)、[0.1.52](v0.1.52.md)、[0.1.56](v0.1.56.md)、[0.1.60](v0.1.60.md)、[0.1.71](v0.1.71.md) | 6 |
| `github.com/sagernet/sing` | [0.1.45](v0.1.45.md)、[0.1.56](v0.1.56.md)、[0.1.57](v0.1.57.md)、[0.1.58](v0.1.58.md)、[0.1.60](v0.1.60.md)、[0.1.68](v0.1.68.md)、[0.1.69](v0.1.69.md)、[0.1.71](v0.1.71.md) | 8 |
| `github.com/sagernet/sing-anytls` | [0.1.48](v0.1.48.md)、[0.1.52](v0.1.52.md)、[0.1.55](v0.1.55.md)、[0.1.56](v0.1.56.md)、[0.1.60](v0.1.60.md)、[0.1.71](v0.1.71.md) | 6 |
| `github.com/sagernet/sing-quic` | [0.1.45](v0.1.45.md)、[0.1.50](v0.1.50.md)、[0.1.52](v0.1.52.md)、[0.1.56](v0.1.56.md)、[0.1.60](v0.1.60.md)、[0.1.71](v0.1.71.md) | 6 |
| `github.com/enfein/mieru/v3` | [0.1.52](v0.1.52.md)、[0.1.56](v0.1.56.md)、[0.1.58](v0.1.58.md)、[0.1.60](v0.1.60.md) | 4 |
| `github.com/metacubex/utls` | [0.1.45](v0.1.45.md)、[0.1.52](v0.1.52.md)、[0.1.57](v0.1.57.md)、[0.1.60](v0.1.60.md) | 4 |
| `github.com/sagernet/cronet-go` | [0.1.37](v0.1.37.md)、[0.1.39](v0.1.39.md)、[0.1.52](v0.1.52.md)、[0.1.60](v0.1.60.md)、[0.1.68](v0.1.68.md)、[0.1.71](v0.1.71.md) | 6 |
| `github.com/sagernet/wireguard-go` | [0.1.50](v0.1.50.md)、[0.1.52](v0.1.52.md)、[0.1.57](v0.1.57.md)、[0.1.60](v0.1.60.md) | 4 |
| `github.com/sagernet/sing-shadowsocks` | [0.1.71](v0.1.71.md) | 1 |
| `github.com/sagernet/sing-shadowsocks2` | [0.1.71](v0.1.71.md) | 1 |
| `github.com/sagernet/sing-vmess` | [0.1.71](v0.1.71.md) | 1 |
| `github.com/sagernet/sing-mux` | [0.1.71](v0.1.71.md) | 1 |
| `github.com/sagernet/sing-openconnect` | [0.1.71](v0.1.71.md) | 1 |
| `github.com/sagernet/tailscale` | [0.1.71](v0.1.71.md) | 1 |
| `github.com/sagernet/sing-ikev2` | [0.1.71](v0.1.71.md) | 1 |
| `github.com/sagernet/sing-usbip` | [0.1.71](v0.1.71.md) | 1 |
| `github.com/sagernet/sing-cloudflared` | [0.1.71](v0.1.71.md) | 1 |
| `golang.org/x/net` | [0.1.71](v0.1.71.md) | 1 |
| `clients/desktop/dashboard` | [0.1.71](v0.1.71.md) | 1 |
| `clients/windows` | [0.1.71](v0.1.71.md) | 1 |
| `github.com/sagernet/sing-ffi` | [0.1.72](v0.1.72.md)、[0.1.71](v0.1.71.md) | 2 |
| `github.com/sagernet/gliderssh` | [0.1.71](v0.1.71.md) | 1 |
| `github.com/sagernet/sing-snell` | [0.1.71](v0.1.71.md) | 1 |
| `github.com/sagernet/sing-sstp` | [0.1.71](v0.1.71.md) | 1 |

共 **28** 个仓/模块在版本页里出现过；按目前版本页的消费范围与附录汇总。
<!-- repo-index:end -->

<!-- silent-index:begin -->

### 5C. 不写字段也会变的行为（升级提示素材）

口径：取每页「不写任何字段也会变的行为」那一条的首句。写更新日志时，这一列就是「必须提醒用户」的部分；标 `无` 的版本升级即等价，除非用户改配置。

| 版本 | 不写字段也会变的行为（首句） |
|---|---|
| [0.1](v0.1.md) | 无——本版是首个公开发布，没有"上一版"可比，也不存在"升级后静默改变"的对象。 |
| [0.1.3](v0.1.3.md) | DNS 缓存/反向映射/NXDOMAIN 结论改为按网络代次归属（切网后旧结果不再命中）；双栈建连改成先到先用。这两条不需要配置。 |
| [0.1.4](v0.1.4.md) | 网络切换时旧路径连接的处置从"立即关闭"变成"排空后回收"；设备暂停期间的网络事件不再立即拆会话（延后到唤醒）；重连从并发改为有界排队。这三条都不需要配置，升级即生效。 |
| [0.1.5](v0.1.5.md) | 熄屏不再立刻清空连接池；睡眠期间规则集刷新与统计写入延后；解锁/恢复时后台任务分批启动。三条都不需要配置，升级即生效。 |
| [0.1.6](v0.1.6.md) | MTU 上限按"已证明的下层容量"施加（Hysteria2/TUIC/MASQUE）；HTTP/3 降级记账改成按失败事件；TUN 默认栈就是 Go 栈（gVisor 退役）；TLS/QUIC 嗅探开销下降。必须一起升级的：`clients/android` → `ec61030d3`（String…… |
| [0.1.8](v0.1.8.md) | 无。`fast_path` 缺省即旧行为；回环 hairpin 批写随 `sing-tun` pin 生效，与配置无关（§2）。 |
| [0.1.9](v0.1.9.md) | 无（生产代码零变化）。 |
| [0.1.10](v0.1.10.md) | 凡是「纯选择组链 → `direct`」的既有配置，升级后这些流会开始走内核直连快路（绕过用户态）。这是本版最需要写进升级说明的一条——它不报错、不提示，只是行为变了 |
| [0.1.16](v0.1.16.md) | `"listen": "::"` 从双栈变只 v6；XHTTP 上行合批与 `h_keep_alive_period: 0` = 45 s；Windows 上全局 IPv6 目标不再等一次必败的尝试；组失败分类开始真的生效（成员降级/换成员会变） |
| [0.1.17](v0.1.17.md) | ① 退役 FakeIP 段里、无映射记录的地址从“按字面量转发”变成“明确拒绝”（有正对照，见 §1）；② 目的地址已是 IP 的 TUN 流开始走字面量恢复（§2），能恢复出域名时会改用域名策略而不是把 IP 直接拨出去；③ Windows 安装器从“拒绝旧数据目录”变成“接管”。这三条都随升级生…… |
| [0.1.18](v0.1.18.md) | 严格族策略现在覆盖 bypass 与最后一跳字面量（`bf537c392`、`d28e8a841`、`ecf8025f3`）。旧配置若依赖「bypass 不受族策略约束」，升级后会看到该路径被限制到配置声明的族。 |
| [0.1.19](v0.1.19.md) | 设备睡眠期间 DNS 乐观刷新与 dashboard 下载的时机改变（`12aa6db06`、`dbf8de8b2`）。升级即生效，不需要改配置。 |
| [0.1.20](v0.1.20.md) | 未连接的 packet 流量开始应用准入策略（`489b4511e`）——依赖「UDP 不受准入约束」的旧用法在升级后会被约束。 |
| [0.1.21](v0.1.21.md) | 应用被告知的 IPv6 可用性由本机网络现场判定（`848bd494b`、`f2c15a153`）——同一份配置在不同网络下表现不同，这是本版最大的行为变化。 |
| [0.1.22](v0.1.22.md) | 启动校验把"能力类发现"从拒绝降为警告、结构性问题仍拒绝——原本起不来的 |
| [0.1.23](v0.1.23.md) | 公开端口上「连上但不发认证数据」的连接会被更早放弃（`2106e7ef3`），预算为 15 秒（§1）。如果有对端依赖长时间静默后再开始握手，升级后会看到更早断开。 |
| [0.1.24](v0.1.24.md) | 半关闭流在对端消失后会被更早回收（`5034c5ee0`、`08699fd2c`）：探针空闲 20 秒后开始、10 秒间隔、3 次；观测本身最多 2 分钟（§1）。对「半关闭后长时间静默、再靠对端恢复」的非常规用法，升级后会看到连接被释放。 |
| [0.1.25](v0.1.25.md) | TUN 的 TCP/IP 栈实现换成 sing-tun 自研栈（`d91e1175f`）；DNS 响应总是压缩（`e2008d6b7`）；命令服务器监听失败不再重试（`774f2a6bb`）。 |
| [0.1.26](v0.1.26.md) | 默认仪表板的下载来源与内容变化（见 §2）。若设备所在网络到 `github.com/Piggy-Cat-bit-shadow` 不可达，仪表板会取不到（与旧版取不到上游归档同类，但域名变了）。 |
| [0.1.27](v0.1.27.md) | DNS 错误日志的级别（`lookup failed for <domain>: empty result` → 族探测时 `no addresses for <domain>` 的 Debug 行）。任何以日志做告警的监控需要知道这一类行会消失。 |
| [0.1.28](v0.1.28.md) | 换网分类（默认接口变化一律 hard，取消 2 秒快速交接窗口，`2e029e4d9`）；UDP 流存活语义（只有收到对端数据报才刷新，`3fe5d2f0d`）——所以死路径上的 UDP 会话会比以前更早被回收，依赖「一直发包就算活着」的用法会看到更快的重连。 |
| [0.1.30](v0.1.30.md) | 并行拨号与报文路径的族顺序按有效偏好与候选族决定（`6a1aa55a4` `a6ee0c0d0`）；IPv4‑mapped 目标先 unmap（`869788077`）；AnyTLS 代理跳默认 `PreferIPv4`（`c9309d47d`）；macOS 合盖唤醒后会执行一次 medium 复位…… |
| [0.1.31](v0.1.31.md) | TUN 启动后接口变化一律复位（`1ff0af391`）；TUIC 路径有载荷上限时自动钉住初始包长并关 PMTUD（`417060257`）；FakeIP 域名已知时不再等分片 QUIC，嗅探会提前结束（`20482fa06`）。 |
| [0.1.32](v0.1.32.md) | 非 `system` 的 MASQUE / WireGuard / Tailscale endpoint，其自身隧道地址上的 TCP/UDP/ICMP 流从 `ActionAccept` 变为交给本地 TUN 栈应答。这条没有开关可以关掉，唯一退路是把该 endpoint 改成 `system` 模…… |
| [0.1.33](v0.1.33.md) | 无。0.1.32 → 0.1.33 的树内差异只有版本串。 |
| [0.1.34](v0.1.34.md) | 内核侧无。客户端侧：订阅请求的 UA 变成 `sing-box/1.15.0`，按 UA 分流的订阅服务端会看到不同身份（这是服务端可见、用户可能察觉的差别）。 |
| [0.1.35](v0.1.35.md) | 无内核侧变化（0 个 `.go` 文件）。但产物不是同一份字节：三个客户端 pin 变了，Apple/Windows 安装器的内容随之变化；本页没有做逐字节比对。 |
| [0.1.36](v0.1.36.md) | 无内核侧变化；客户端 pin 未动，所以产物内容也与 0.1.35 同源（本页未做逐字节比对）。 |
| [0.1.37](v0.1.37.md) | ① Linux 上所有 inbound 监听默认纯 TCP（依赖 MPTCP 的部署需要显式 `tcp_multi_path: true`）；② Clash/V2Ray API、Debug HTTP、libbox pprof、boxdd 恒纯 TCP（无开关）；③ Naive 服务端对非法 H2/H…… |
| [0.1.39](v0.1.39.md) | 内核配置面不变；但准入闸门会改变「并发握手很多」时的排队与失败时机——这是运行时行为改变，不是配置改变。 |
| [0.1.42](v0.1.42.md) | 无内核侧变化。唯一的用户面变化来自 Apple 客户端 pin 前移（§1）。 |
| [0.1.43](v0.1.43.md) | 无。不配置 `providers` 时，解码、组行为和 0.1.42 相同；已有 `selector`／`urltest` 配置不需要改。 |
| [0.1.44](v0.1.44.md) |  |
| [0.1.45](v0.1.45.md) | XHTTP 上传受 Box 级共享预算约束；TUN/UDP 有字节预算；网络切换时 QUIC 与连接池重置/迁移而不是关闭；DNS 候选按族交错并在等待队列里重新确认；URLTest 的探测产出受轮次预算约束；`resolve` 的进程路径不再为每条连接都计费。 |
| [0.1.46](v0.1.46.md) | 无。回退是 opt-in；不开启时链路与 0.1.45 一致，TLS 判定分类与代际记账只在这条回退路径上生效。 |
| [0.1.47](v0.1.47.md) | DNS NXDOMAIN 的日志级别（§4）；naive 启动多一条 Info；Apple/Android 产物从此带 `with_trusttunnel` 与 `with_awg`——但这条只在新产物上成立，见下一项。 |
| [0.1.48](v0.1.48.md) | 未设 `quic_congestion_control` 的四条路径统一成 CUBIC（§1 第一条）；naive 双传输入站的 H3 监听不再因 `tls.alpn` 缺 h3 而被关掉（§6 第四行）；DNS 查询在超过 256 并发时会被闸门拒绝而不是无限排队（§3）；`Critical` 压…… |
| [0.1.49](v0.1.49.md) | 内核侧无。唯一「不配置也会变」的是客户端：`clients/apple` 前移后，随该 pin 构建的 macOS/iOS 应用在远程订阅更新上显示两半结果。 |
| [0.1.50](v0.1.50.md) | 默认日志级别 `trace`→`info`（§6）；`check` 会把构造期警告（含 trusttunnel ALPN、naive CUBIC）打到 stderr，所以 check 的输出变多；naive 的 CUBIC 默认警告从 Info 提到 Warn，在默认级别下也会出现。 |
| [0.1.51](v0.1.51.md) | 分组切换会取消在途拨号（§2）；换网后旧代资源不再冒充新代、过渡不再重复执行（§3）；TrustTunnel 的 H3 静默载体从「继续复用」改为「退休并回退 H2」（§1）。 |
| [0.1.52](v0.1.52.md) | TLS 之上的 H2 实现被固定在 legacy 路径（§2）；`badlinkname` 关闭的构建不再尝试 extended CONNECT（§2）；伪装代理在认证失败时返回伪装页面而非空 502（§2）。 |
| [0.1.53](v0.1.53.md) | 控制通道在 core 退出后不再复用死连接、探测无法判定时拒绝接管 socket 路径（§2）；Go 1.27 的两处结构镜像改用可验证语义（§1）；手动刷新 Provider 的等待窗口从固定 150 ms 变成调用方超时（§3）。 |
| [0.1.54](v0.1.54.md) | Fake-IP 分配的范围/重叠/重载/继承规则（§1）；没有 fakeip 服务器时也按退休记录拒绝地址（§2）；传输代际的发布与确认（§3）；OOM 恢复边放行等待者（§4）；URL-test 历史随对象身份失效（§5）。 |
| [0.1.55](v0.1.55.md) | Apple/Android Libbox 与 Windows daemon 的 TLS ClientHello 回到 pre-1.26 组集（§3）；服务端模式下的证书/信任根续期不再有竞态窗口（§2）；AnyTLS 在睡眠/换网后的第一次写入使用新会话而不是撞死路径（§1）。 |
| [0.1.56](v0.1.56.md) | Apple 的链接期启动默认值改成关闭堆采样与自适应起始栈（§6）；增长预算改成 |
| [0.1.57](v0.1.57.md) | 内存危机改走单独回收类别并限制重连频率（§1）；DNS 缓存按字节设上限（§2）； |
| [0.1.58](v0.1.58.md) | DNS 缓存与网络管理器改成"先发布再允许解析"（启动期时序，§1）；close 会等 |
| [0.1.59](v0.1.59.md) | wireguard 不再给每条被隧道的连接强加 15 秒 TCP keepalive（§5）；reality 回退 |
| [0.1.60](v0.1.60.md) | Fake-IP 池耗尽默认改为失败；OOM 默认路径更积极回收、Android `RUNNING_CRITICAL` trim 不再默认重置网络；heavy 对象 >4 时空闲 WireGuard 可能被释放；MASQUE DATAGRAM 受 2 MiB 聚合上限；多个 XHTTP outboun…… |

| [0.1.68](v0.1.68.md) | SOCKS5 UDP 关联固定各级上游成员，订阅部分失败后重试，iOS 回收水位调整，普通桌面与服务端增加按活动触发的空闲整理。 |
| [0.1.69](v0.1.69.md) | NE ordinary 26MiB评估线与实测触发授权、Armed DNS/TUN明确空闲回收，PowerReport加性诊断与预算/残稿/默认变化；详见版本页 §3–§4。 |
| [0.1.70](v0.1.70.md) | Apple Libbox 启用堆采样，iOS 常规压力检查退避，Power Report 增加异常前历史和缺口记录。 |
| [0.1.71](v0.1.71.md) | 收紧 DNS/路由/HTTP/隧道生命周期，补齐资源回收边界，并完成 Android C/V2 绑定与文档收口。 |
| [0.1.72](v0.1.72.md) | 按实际平台能力选择进程查询、同步 FFI 临时对象及时释放、MASQUE 服务端 Go 栈 UDP 队列独立扩容。 |
| [0.1.73](v0.1.73.md) | iOS 四级水位与 47 MiB 硬熔断、独立 100ms 检查；Apple 默认关闭堆采样，持久恢复授权存在普通启动阻断缺陷；Android 双 ABI 与版本绑定。 |
| [0.1.74](v0.1.74.md) | iOS 内存保护 hotfix：移除跨启动持久恢复锁与设置入口，保留当前会话 47 MiB 硬熔断，修正新旧会话 stop/cancel 隔离；Android 双 ABI 锁、Satelite 与 TestFlight 同步正式发布。 |
| [0.1.75](v0.1.75.md) | 永久保留的 Lite 精简档位：裁剪 CLI/移动端标签与能力契约，不删除协议源码、不改业务逻辑/go.mod；真实 Android 0.1.75/763 双 ABI 锁、Lite 内存参考预算、最终精确 SHA 发布与施工回溯。 |

共 **55** 个版本有这条记录。
<!-- silent-index:end -->

## 6. 维护约定

1. **主落点唯一。** 发布身份（tag/剥离 SHA/附件/运行/发布面状态）只在 `modules/ci-release.md` 的发布事实块里维护；
   版本页只**链接**它，不复制附件清单。同一件事写两处，迟早互相矛盾——§43.3 的存在理由。
2. **版本页只写差异。** 「机制现在为什么这样」写进 `modules/`；版本页写「本版新增/改变了什么、用户看到什么差别」。
3. **新增一页的时机**：按[正式发布流程](../REFRESH.md#正式发布必做)在冻结后整理差异草稿，公开发布之后建立正式页面，但页首的发布身份必须能回读
   （tag → 剥离 SHA、附件、运行），否则状态只能是 `PARTIAL`。
4. **每条结论带证据**：`commit 短SHA` + `路径`，或 `gh` 命令 + `run id`。行号只在「截至某提交」的陈述里出现（§43.1）。
5. **索引与真相同步**：索引表由 GitHub Releases 与本地 tag 生成；发现不一致时先修索引，再修结论。

---

## 7. 复核命令（只读，可在任意 checkout 上跑）

### 7A. 独立复算四类对象（拿 `v0.1.60` 举例，结果应与版本页一致）

```sh
# ① 主仓：两个 tag 之间的范围与形状
git rev-list --count 'v0.1.59^{}..v0.1.60^{}'          # 706
git rev-list --count --first-parent 'v0.1.59^{}..v0.1.60^{}'   # 606
git rev-list --count --merges 'v0.1.59^{}..v0.1.60^{}'  # 4
git diff --shortstat 'v0.1.59^{}' 'v0.1.60^{}'          # 820 files, +84669 −6567

# ② 一个 Go 依赖：锁里的 pin 区间真在动（以 sing 为例）
git show 'v0.1.60^{}:release/source-lock.json' | grep -A2 '"sing"'
#   然后到该 fork 的 clone 里：git log --oneline <旧>..<新> | wc -l

# ③ 一个原生/嵌套依赖：cronet-go 的 29 个 native 模块是否同一 pin
git show 'v0.1.60^{}:go.mod' | grep -c 'cronet-go/lib/'   # 29 条 replace，全部同一 pin

# ④ 一个客户端：父仓 gitlink → 客户端仓区间
git ls-tree 'v0.1.59^{}' clients/ && git ls-tree 'v0.1.60^{}' clients/
#   再在客户端 clone 里 git log --oneline <旧>..<新>
```

四类都核过之后，版本页的「比较范围 / 依赖 / 客户端」三节才算是**第二人能复算**的，而不是抄来的数字。

### 7B. 结构检查

```sh
# 1) 结构与身份：本项目每个 tag 都被分类一次、行内 SHA 与 git 一致、对比基线就是上一正式发布、行只链自己的页、链接可达
python scripts/ci/check-release-pages.py
```

**它怎么分「本项目的 tag」和「继承来的上游 tag」**：向 `upstream` remote 要一份 `<tag 名, 直接 ref 对象 SHA>`
（`git ls-remote --tags upstream` 的非 `^{}` 行，可用 `--upstream-remote` 覆盖），**名字与直接对象 SHA 都相同**才算继承；
比较的是 ref 对象而不是剥开后的提交，因为本项目可能把同一个提交重新打成本仓的 annotated tag——那是本项目的发布，
必须登记。索引行内的「发布提交」校验仍用剥离后的 SHA，两者问的是不同的问题。除继承者外，`refs/tags` 下的
每个 `v*` 都必须在索引里恰好出现一次。2026-12-26 检查时有 162 个继承 tag、66 个本项目 tag，索引另保留已登记的历史记录。
**上游问不到时不假装查过**：检查器仍做结构检查，但以退出码 `3` 结束并打印 `INCOMPLETE: …`，
明确表示"历史覆盖本轮未验"（`BLOCKED_BY_ENVIRONMENT` 不是 `PASS`）。

**它必须会红，否则等于没查。** 四个负控 + 三个跨版本用例，逐条手工可复现：

| # | 破坏什么 | 期望报错片段 |
|---|---|---|
| 1 | 移走任意一个版本页（如 `v0.1.60.md`） | `… which is missing` |
| 2 | 在「有 tag 但未有公开发布」表里复制一行 | `appears in both tables` |
| 3 | 把某行的「对比基线」改成另一个**存在**的 tag | `a baseline must be the previous release` |
| 4 | 把 `release/JIEJIE_VERSION` 改成 `0.1.61` 并 `git tag v0.1.61 HEAD`（树声明的版本没登记） | `v0.1.61 is not an inherited upstream tag, but no row classifies it` |
| 5 | 把 `v0.1` 行的版本页链接指向另一版（`v0.1.60.md`） | `which is another release's page` |

隔离仓里的四个用例（`证据/cross-version-cases.py`，自带一个只广告上游 tag 的 `upstream` bare remote）：

| # | 场景 | 期望 |
|---|---|---|
| 6 | 保留全部 `v0.1` 行，`JIEJIE_VERSION` 改 `0.2.0`，加 `v0.2.0` 行（上一正式版 `0.1.60`） | **PASS**——旧行不因换线变成"tag 不存在" |
| 7 | 再叠 `v1.0.0`（上一正式版 `0.2.0`），本地同时有上游的 `v1.0`、`v1.0.1`–`v1.0.7` | **PASS**——继承来的上游 tag 不算本仓要登记的版本 |
| 8 | 同上但**不登记** `v1.0.0` | **只报 `v1.0.0`**，不得把上游 `v1.0.1`–`v1.0.7` 一并要求 |
| 9 | 删掉 `v0.1.40` 那一行（它既不是上游 tag，也是本项目的历史候选） | **必须红**——`v0.1.40 is not an inherited upstream tag` |
| 10 | 让本项目的 `v1.0.1` **指向与上游不同的对象**（同名不同物），且索引没有它的行 | **必须红**——只按名字排除会把这条漏掉 |
| 11 | 让本项目的 `v1.0.1` **指向与上游相同的提交**，但重新打成 annotated tag（ref 对象不同、剥开后相同），且索引没有它的行 | **必须红**——比较剥开后的提交会把这条漏掉，必须比**直接对象 SHA** |
| 12 | 用一个不存在的 remote 当 `--upstream-remote`（模拟离线） | **退出码 3 + `INCOMPLETE`**——结构照查，但"历史覆盖已验"这句话不许说 |

**规则是「本项目自己的 tag 必须登记」**：`git ls-remote --tags upstream` 广告的是继承来的上游 tag
（SagerNet 的 `v1.0`、`v1.0.1`–`v1.0.7`、2022 年的 `v0.1.0` 等），不要求登记；其余 `refs/tags` 下的 `v*`
都是本项目的，漏一行就红——**撤下某个候选 tag 的行也一样**（用例 9）。上游 remote 问不到时（离线、
没有 `upstream` remote），检查器降级为「只要求树声明的版本」，并在输出里明说降级，不会假装查过历史。
**2026-12-12 实测：1–5 全红、6–7 PASS、8 只点名 `v1.0.0`、9 点名 `v0.1.40`、10 点名同名的 `v1.0.1`、11 在"同提交重打 tag"场景照样点名 `v1.0.1`、12 退出码 3；上游 tag 从不出现在报错里。**

### 独立发布面怎么取证（内核之外的三个面各有自己的仓库和身份）

版本页第 5 节要写「内核 / Satelite / TestFlight」三面，它们的权威来源不是同一个地方，按面查：

```sh
# 内核：tag → 剥离 SHA → 附件（含 SFA APK、macOS DMG、Windows 安装器）
git ls-remote origin 'refs/tags/v0.1.60' 'refs/tags/v0.1.60^{}'
gh api repos/Piggy-Cat-bit-shadow/JiejieBox/releases/tags/v0.1.60   # assets[].digest 是逐资产的 sha256

# Satelite：另一个仓库，同名 tag 不代表同一个提交
gh api repos/Piggy-Cat-bit-shadow/satelite-one/releases/tags/v0.1.60
git -C <satelite-one clone> ls-remote origin 'refs/tags/v0.1.60' 'refs/tags/v0.1.60^{}'
# 消费者核对：Release 里的 build-info.json（app_version / app_version_code / core_commit）

# TestFlight：没有 Release 对象，只有运行；工作流版本可能与 tag 不同
gh run view <preflight-id> --json jobs,conclusion,headSha
gh run view <upload-id>   --json jobs,conclusion,headSha
# App Store Connect 的“处理完成/可测试”读不到时，只能写到“已上传”，不要写成“可安装”

# SFA APK：它是内核 Release 的资产，核心来自冻结的生产者 AAR
gh api repos/Piggy-Cat-bit-shadow/JiejieBox/contents/release/android-libbox-binding.json?ref=v0.1.60
```

**判据**：**该版实际提供的每个发布面**都要能给出「身份（tag/run/构建号）+ 证据（命令输出或文件）」两件东西；
该版根本没有安排的面记 `不适用`（`REFRESH.md` §28A.6），不拉低整版；只有"提供了面、却缺身份或证据"才写 `PARTIAL`（§43.5）。
