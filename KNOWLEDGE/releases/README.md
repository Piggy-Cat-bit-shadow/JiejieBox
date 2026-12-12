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

按发布时间排序，共 **49** 项。`对比基线` 是**上一个正式发布**，版本页的差异范围就是
`<基线 tag>^{}..<本版 tag>^{}`；中间若存在只有 tag 的版本（见 §3），它们的提交落在该范围内，
**不单独成页**——没有公开发布就没有可核对的发布身份。

`发布时间` 取自 GitHub Releases 的 `published_at`（UTC），不是提交日期。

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

生成方式（可复跑）：`gh api repos/Piggy-Cat-bit-shadow/JiejieBox/releases?per_page=100` 取公开发布，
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
| 末版 | `v0.1.60` → `a46a30cb83b475c001e4b480183012fe63e7053c`，`2026-12-09T19:39:21Z` | 同索引表末行 |
| 可以回查多早的代码差异 | 从 `v0.1` 起，每一对相邻正式发布都能算 `git diff`；但**证据强度随版本递减**：`0.1.47` 起有 §43.3 发布事实块，`0.1.40` 起有 `docs/releases/*-HANDOFF.md`，更早的版本只有 tag 与公告 | `git ls-files docs/releases/`；`git grep -n '^## v0\.1\.' -- KNOWLEDGE/modules/ci-release.md` |

---

## 5. 覆盖现状

| 项 | 当前值 |
|---|---|
| `FILLED` | **47** 个正式发布的版本页：九节都有实证（页首身份、模块变化、配置、兼容、依赖、覆盖清单、缺口、对外稿） |
| `PARTIAL` | **2** 个：页在、主线有证据，但明确缺一节（早期提交只到标题级、客户端未编译、首个版本无基线），缺口写在页首与 §9 |
| `GAP` | 5 个号：`0.1.1`、`0.1.2`、`0.1.29`、`0.1.38`、`0.1.41` |
| `NOT-A-RELEASE` | `v0.1.0`（上游 tag） |
| 有版本资料的版本 | `docs/releases/` 里有 `v0.1.33.md`、`v0.1.39.md`、`RELEASE-0.1.40-READINESS-2026-11-07.md`，以及 `RELEASE-0.1.42-HANDOFF.md` 起逐版连续到 `0.1.60`；更早版本没有逐版移交资料，只能靠 tag 与当时的公告 |

**49 个正式发布全部有版本页**（`v0.1.60` 起逐版补到 `v0.1`）。`FILLED` 与 `PARTIAL` 的区别是"九节是否都有实证"，不是"有没有写"：2 个 `PARTIAL` 的具体缺节写在各自页首，补证据后升 `FILLED` 不需要改结构。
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
| `clients/apple` | [0.1.3](v0.1.3.md)、[0.1.4](v0.1.4.md)、[0.1.5](v0.1.5.md)、[0.1.6](v0.1.6.md)、[0.1.8](v0.1.8.md)、[0.1.20](v0.1.20.md)、[0.1.21](v0.1.21.md)、[0.1.22](v0.1.22.md)、[0.1.26](v0.1.26.md)、[0.1.28](v0.1.28.md)、[0.1.32](v0.1.32.md)、[0.1.34](v0.1.34.md)、[0.1.35](v0.1.35.md)、[0.1.39](v0.1.39.md)、[0.1.42](v0.1.42.md)、[0.1.44](v0.1.44.md)、[0.1.45](v0.1.45.md)、[0.1.49](v0.1.49.md)、[0.1.50](v0.1.50.md)、[0.1.51](v0.1.51.md)、[0.1.55](v0.1.55.md)、[0.1.56](v0.1.56.md)、[0.1.60](v0.1.60.md) | 23 |
| `clients/desktop` | [0.1.8](v0.1.8.md)、[0.1.16](v0.1.16.md)、[0.1.17](v0.1.17.md)、[0.1.20](v0.1.20.md)、[0.1.25](v0.1.25.md)、[0.1.34](v0.1.34.md)、[0.1.35](v0.1.35.md)、[0.1.45](v0.1.45.md)、[0.1.50](v0.1.50.md)、[0.1.55](v0.1.55.md)、[0.1.56](v0.1.56.md)、[0.1.60](v0.1.60.md) | 12 |
| `github.com/sagernet/sing-tun` | [0.1.39](v0.1.39.md)、[0.1.45](v0.1.45.md)、[0.1.48](v0.1.48.md)、[0.1.49](v0.1.49.md)、[0.1.50](v0.1.50.md)、[0.1.52](v0.1.52.md)、[0.1.54](v0.1.54.md)、[0.1.57](v0.1.57.md)、[0.1.58](v0.1.58.md)、[0.1.60](v0.1.60.md) | 10 |
| `clients/android` | [0.1.6](v0.1.6.md)、[0.1.30](v0.1.30.md)、[0.1.34](v0.1.34.md)、[0.1.45](v0.1.45.md)、[0.1.60](v0.1.60.md) | 5 |
| `github.com/sagernet/quic-go` | [0.1.45](v0.1.45.md)、[0.1.50](v0.1.50.md)、[0.1.52](v0.1.52.md)、[0.1.56](v0.1.56.md)、[0.1.60](v0.1.60.md) | 5 |
| `github.com/sagernet/sing` | [0.1.45](v0.1.45.md)、[0.1.56](v0.1.56.md)、[0.1.57](v0.1.57.md)、[0.1.58](v0.1.58.md)、[0.1.60](v0.1.60.md) | 5 |
| `github.com/sagernet/sing-anytls` | [0.1.48](v0.1.48.md)、[0.1.52](v0.1.52.md)、[0.1.55](v0.1.55.md)、[0.1.56](v0.1.56.md)、[0.1.60](v0.1.60.md) | 5 |
| `github.com/sagernet/sing-quic` | [0.1.45](v0.1.45.md)、[0.1.50](v0.1.50.md)、[0.1.52](v0.1.52.md)、[0.1.56](v0.1.56.md)、[0.1.60](v0.1.60.md) | 5 |
| `github.com/enfein/mieru/v3` | [0.1.52](v0.1.52.md)、[0.1.56](v0.1.56.md)、[0.1.58](v0.1.58.md)、[0.1.60](v0.1.60.md) | 4 |
| `github.com/metacubex/utls` | [0.1.45](v0.1.45.md)、[0.1.52](v0.1.52.md)、[0.1.57](v0.1.57.md)、[0.1.60](v0.1.60.md) | 4 |
| `github.com/sagernet/cronet-go` | [0.1.37](v0.1.37.md)、[0.1.39](v0.1.39.md)、[0.1.52](v0.1.52.md)、[0.1.60](v0.1.60.md) | 4 |
| `github.com/sagernet/wireguard-go` | [0.1.50](v0.1.50.md)、[0.1.52](v0.1.52.md)、[0.1.57](v0.1.57.md)、[0.1.60](v0.1.60.md) | 4 |

共 **12** 个仓/模块在版本页里出现过；客户端三仓与 9 个依赖 fork 都在表内。
<!-- repo-index:end -->

## 6. 维护约定

1. **主落点唯一。** 发布身份（tag/剥离 SHA/附件/运行/发布面状态）只在 `modules/ci-release.md` 的发布事实块里维护；
   版本页只**链接**它，不复制附件清单。同一件事写两处，迟早互相矛盾——§43.3 的存在理由。
2. **版本页只写差异。** 「机制现在为什么这样」写进 `modules/`；版本页写「本版新增/改变了什么、用户看到什么差别」。
3. **新增一页的时机**：公开发布之后。冻结候选阶段可以先把差异整理成草稿，但页首的发布身份必须能回读
   （tag → 剥离 SHA、附件、运行），否则状态只能是 `PARTIAL`。
4. **每条结论带证据**：`commit 短SHA` + `路径`，或 `gh` 命令 + `run id`。行号只在「截至某提交」的陈述里出现（§43.1）。
5. **索引与真相同步**：索引表由 GitHub Releases 与本地 tag 生成；发现不一致时先修索引，再修结论。

---

## 7. 复核命令（只读，可在任意 checkout 上跑）

```sh
# 1) 结构与身份：本项目每个 tag 都被分类一次、行内 SHA 与 git 一致、对比基线就是上一正式发布、行只链自己的页、链接可达
python KNOWLEDGE/releases/check-release-pages.py
```

**它怎么分「本项目的 tag」和「继承来的上游 tag」**：向 `upstream` remote 要一份 `<tag 名, 直接 ref 对象 SHA>`
（`git ls-remote --tags upstream` 的非 `^{}` 行，可用 `--upstream-remote` 覆盖），**名字与直接对象 SHA 都相同**才算继承；
比较的是 ref 对象而不是剥开后的提交，因为本项目可能把同一个提交重新打成本仓的 annotated tag——那是本项目的发布，
必须登记。索引行内的「发布提交」校验仍用剥离后的 SHA，两者问的是不同的问题。除继承者外，`refs/tags` 下的
每个 `v*` 都必须在索引里恰好出现一次——当前 161 个继承、56 个本项目。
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
