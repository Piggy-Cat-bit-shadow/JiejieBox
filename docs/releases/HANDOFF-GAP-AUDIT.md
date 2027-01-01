# 发布知识库对账：GitHub正式Release ↔ 版本页 ↔ 交接文件（2027-01-01）

取证：2027-01-01只读 `GET /repos/Piggy-Cat-bit-shadow/JiejieBox/releases?per_page=100`（60个非draft非prerelease）与本仓J候选树（`11d6651551...`）文件清单。本轮仅以只读API核账；v0.1.72文档提交后后续正式Release总数应另行更新。

- 正式Release：**60**；版本页 `KNOWLEDGE/releases/v*.md`：**60/60 全部存在，0个漏版本页**。
- 独立交接 `docs/releases/RELEASE-<version>-HANDOFF.md`：存在 **27**，缺 **33**（30个早期版本 + 近期 v0.1.62/v0.1.66/v0.1.68；尚未公开的v0.1.72另属候选草稿）。
- 结论：不存在漏掉的正式版本页；缺的是部分独立交接文档。近期三版本次据已存在版本页与Release API补历史回填草稿；早期30版已在正式版本页中记录，本审计仅保留handoff缺口登记与正式版本页链接，不编造当时不存在的审批/上传细节。

| 缺独立交接的正式版本 | 公开时间(UTC) | Release ID | 附件数 | 已有正式版本页 |
|---|---|---:|---:|---|
| `v0.1` | 2026-09-30T09:05:24Z | 399874823 | 3 | `KNOWLEDGE/releases/v0.1.md` |
| `v0.1.3` | 2026-10-06T16:03:04Z | 404912813 | 3 | `KNOWLEDGE/releases/v0.1.3.md` |
| `v0.1.4` | 2026-10-07T01:19:51Z | 405275179 | 3 | `KNOWLEDGE/releases/v0.1.4.md` |
| `v0.1.5` | 2026-10-07T11:13:59Z | 405676401 | 4 | `KNOWLEDGE/releases/v0.1.5.md` |
| `v0.1.6` | 2026-10-12T04:35:34Z | 410166213 | 9 | `KNOWLEDGE/releases/v0.1.6.md` |
| `v0.1.8` | 2026-10-14T13:39:08Z | 412761784 | 6 | `KNOWLEDGE/releases/v0.1.8.md` |
| `v0.1.9` | 2026-10-14T15:28:51Z | 412877393 | 7 | `KNOWLEDGE/releases/v0.1.9.md` |
| `v0.1.10` | 2026-10-14T18:58:23Z | 413074966 | 7 | `KNOWLEDGE/releases/v0.1.10.md` |
| `v0.1.16` | 2026-10-16T16:02:38Z | 415139941 | 7 | `KNOWLEDGE/releases/v0.1.16.md` |
| `v0.1.17` | 2026-10-17T01:07:09Z | 415504313 | 7 | `KNOWLEDGE/releases/v0.1.17.md` |
| `v0.1.18` | 2026-10-17T14:21:56Z | 415844611 | 7 | `KNOWLEDGE/releases/v0.1.18.md` |
| `v0.1.19` | 2026-10-17T15:26:22Z | 415881085 | 7 | `KNOWLEDGE/releases/v0.1.19.md` |
| `v0.1.20` | 2026-10-17T23:06:15Z | 416121134 | 7 | `KNOWLEDGE/releases/v0.1.20.md` |
| `v0.1.21` | 2026-10-19T16:48:56Z | 417520628 | 7 | `KNOWLEDGE/releases/v0.1.21.md` |
| `v0.1.22` | 2026-10-20T22:21:33Z | 418939352 | 7 | `KNOWLEDGE/releases/v0.1.22.md` |
| `v0.1.23` | 2026-10-21T04:04:32Z | 419144059 | 7 | `KNOWLEDGE/releases/v0.1.23.md` |
| `v0.1.24` | 2026-10-22T07:32:45Z | 420422734 | 7 | `KNOWLEDGE/releases/v0.1.24.md` |
| `v0.1.25` | 2026-10-25T07:01:00Z | 423202131 | 7 | `KNOWLEDGE/releases/v0.1.25.md` |
| `v0.1.26` | 2026-10-25T08:40:42Z | 423259946 | 7 | `KNOWLEDGE/releases/v0.1.26.md` |
| `v0.1.27` | 2026-10-25T22:48:53Z | 423709788 | 7 | `KNOWLEDGE/releases/v0.1.27.md` |
| `v0.1.28` | 2026-10-27T09:28:40Z | 425248848 | 7 | `KNOWLEDGE/releases/v0.1.28.md` |
| `v0.1.30` | 2026-10-27T17:18:19Z | 425766662 | 7 | `KNOWLEDGE/releases/v0.1.30.md` |
| `v0.1.31` | 2026-10-28T00:38:59Z | 426139877 | 7 | `KNOWLEDGE/releases/v0.1.31.md` |
| `v0.1.32` | 2026-10-28T08:57:16Z | 426439525 | 7 | `KNOWLEDGE/releases/v0.1.32.md` |
| `v0.1.33` | 2026-10-28T11:47:59Z | 426601330 | 7 | `KNOWLEDGE/releases/v0.1.33.md` |
| `v0.1.34` | 2026-10-29T05:34:42Z | 427500887 | 7 | `KNOWLEDGE/releases/v0.1.34.md` |
| `v0.1.35` | 2026-10-31T23:54:44Z | 430258262 | 7 | `KNOWLEDGE/releases/v0.1.35.md` |
| `v0.1.36` | 2026-11-01T01:01:23Z | 430285064 | 7 | `KNOWLEDGE/releases/v0.1.36.md` |
| `v0.1.37` | 2026-11-02T01:28:03Z | 430982145 | 7 | `KNOWLEDGE/releases/v0.1.37.md` |
| `v0.1.39` | 2026-11-05T11:19:26Z | 435106794 | 8 | `KNOWLEDGE/releases/v0.1.39.md` |
| `v0.1.62` | 2026-12-15T04:28:02Z | 482677620 | 11 | `KNOWLEDGE/releases/v0.1.62.md` |
| `v0.1.66` | 2026-12-21T11:14:32Z | 491088628 | 11 | `KNOWLEDGE/releases/v0.1.66.md` |
| `v0.1.68` | 2026-12-25T04:33:15Z | 496912977 | 11 | `KNOWLEDGE/releases/v0.1.68.md` |

## 近期三版补录口径

- `RELEASE-0.1.62-HANDOFF.backfill-draft.md`：依据其已存在的`FILLED`正式版本页（含GitHub Release、kernel run、approval、Satelite、TestFlight上传层证据）；补录不改变原tag/附件，不把ASC处理写成已确认。
- `RELEASE-0.1.66-HANDOFF.backfill-draft.md`：依据其`FILLED`正式版本页，记录11附件、Satelite公开回读、两平台TF上传成功但ASC处理/内部测试组未回读。
- `RELEASE-0.1.68-HANDOFF.backfill-draft.md`：依据其`PARTIAL`正式版本页；该版经恢复发布，Satelite按审批排除，TF最终上传/后续状态按原页保持未回读，不升级为FILLED。
- 以上均是**历史补录草稿**而非当时原始交接；待J正式发布完成后随v0.1.72文档提交，早期30版只登记引用，不伪造原始handoff。


## Codex复核补充（KB-REVIEW-001）

PASS WITH CORRECTIONS；60/0/27/33与JSON逐项通过。v0.1.72正式公开并补入后应推进为61个版本页、31份HANDOFF、30份早期缺口。v0.1.68后续TF事实已补入回填草稿，正式页同步待发布后完成。
