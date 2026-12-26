# JiejieBox v0.1.71 第一阶段分支 / 工作树清理报告（保守批次）

**任务：** `JJB-0.1.71-FUSION-20261226`　**执行：** DSH 主窗口 `lead`　**时间：** 2026-12-26 22:06–22:45 +08:00
**本报告只签收本阶段实际完成的清理动作与证据，不代表 BR-01/BR-02 最终验收已通过；最终验收须独立复验。**

## 1. 证明链（先保全、后删除）

| 证据 | 位置 |
| --- | --- |
| 清理前 live refs / 本地 refs / worktree 清单 | `../../../../.codex-collab/0.1.71-upstream-fusion-evidence/snapshots/live-refs-before-cleanup.json`、`worktree-audit-before-cleanup.json`、`branch-classification-before-cleanup.json` |
| 清理前每个 worktree 的 `status --porcelain`、branch、HEAD、merged 状态 | `snapshots/worktree-audit.json`（执行前版本同结构，已含在 `worktree-audit-before-cleanup.json`） |
| 计划（每条 keep reason、remove/safety 判定） | `cleanup/20261226-221940/plan.json`、`cleanup/20261226-223506/plan.json`、`cleanup/20261226-223835/plan.json` |
| 每个仓库删除前后 `refs/heads`、`worktree list` | `cleanup/20261226-221940/<repo>.refs-before.txt` / `.refs-after.txt` / `.worktrees-before.txt` / `.worktrees-after.txt` |
| 第一次删除回执（97 个 worktree OK、293 分支 OK；5 个含 submodule 被普通 remove 拒绝） | `cleanup/20261226-221940/receipt.json` |
| 5 个已判定 clean+safe 的含 submodule worktree：检查 `submodule status`，确认无脏后 `worktree remove --force --force` | `cleanup/20261226-221940/forced-submodule-worktrees.json` |
| 第二次回执（删除 3 个已解除 checkout 的本地分支） | `cleanup/20261226-223835/receipt.json` |
| **全部 296 个已删本地分支 head 对真实 live mainline 的逐条重证** | `cleanup/VERIFY-DELETED-BRANCHES.json`（296/296 PASS：167 ancestor-of-live-mainline + 129 patch-equivalent-in-live-mainline） |
| 远端 / 保护引用前后对照、本地主维护线恢复验证 | `cleanup/PROTECTED-REFS-CHECK.json` |
| 431 条审计分支记录逐行 disposition | `registers/audit-branch-disposition.tsv` |
| 清理后 live refs / worktree / 分支分类 | `snapshots/live-refs-20261226-224017.json`（及稳定副本 `snapshots/live-refs.json`）、`snapshots/worktree-audit.json`、`snapshots/branch-classification.json` |

说明：`snapshots/*` 与 `cleanup/*` 的规范位置在本地证据根 `C:\Deepseek\.codex-collab\0.1.71-upstream-fusion-evidence\`；本报告随台账提交在知识库，后者只保存寄存器与摘要。首次 `live-refs-20261226-220643` 是开工原现场（JiejieBox testing `1e91214a…`）；首次抓取后本地窗口推送了只改知识库的台账提交 `b47a56de5fa599b610fff74409f53f62c0b84c65`，所以清理后 live `testing` 为该 docs 提交。源码树与 `release/source-lock.json` blob `f37e00c7…` 未变；没有修改产品代码、没有移动 tag、没有 force push、没有远端删除。

## 2. 结果

### 2.1 worktree

| 时点 | 注册数 | 说明 |
| --- | ---: | --- |
| 清理前 | 166 | 含 3 个 `prunable` 失效元数据（路径早已不存在）和主克隆/外部 Codex worktree |
| 移除 | −102 | 仅 `C:/Deepseek/.worktrees/` 下 clean 且内容为 live-mainline 祖先或补丁等价的 worktree：JiejieBox 96、cronet-go 1、sing-box-for-android 3、sing-box-for-apple 1、sing-tun 1；其中 5 个含 submodule 的 clean+safe worktree 在复核 submodule 状态后用 double `--force` 移除 |
| prune 元数据 | −3 | sing-vmess 2、sing-box-for-android 1：`gitdir file points to non-existent location`，只清理失效登记，不动任何现存文件（`prune-receipt.json`） |
| 清理后 | **61** | 见下 |

清理后保留的 61 个（互斥分类，基于清理后实际 `status --porcelain` 与 live mainline）：

| 分类 | 数量 | 说明 |
| --- | ---: | --- |
| `clean_external_or_primary_clone` | 32 | 36 个外部/主克隆路径中的 clean 者：主克隆、`C:/Users/Jie/.codex/worktrees`、`C:/mieru-*`、`C:/wt-*`、`C:/singtun-cc`、`C:/satelite-cand` 等外部归属；不越权删除 |
| `unique_commits` | 18 | 相对 true live mainline 有 `git cherry +` 独有提交；保留待逐提交评估 |
| `dirty_uncommitted` | 9 | JiejieBox 主克隆 2 子模块指针；`chain-session` 1 untracked probe；`chain-socks` 3 untracked probes；`mem-reclaim-adversarial` 3 untracked probes；`mem03-tf-entry/build/old-ctx-debug` 7 dirty；`mem04-flakediag` 1 modified test；外部 `jjb068docs/JiejieBox` 1 modified README；外部 `kd61/JiejieBox` 4 modified；`sing-tun` 主克隆 1 untracked `stack_go_reassembly_order_test.go` |
| `nested_parent_retained` | 1 | `mem03-tf-entry` 是 dirty 嵌套 worktree 的父 worktree，保留 |
| `v171_integration_self` | 1 | 本轮唯一集成工作树 `C:/Deepseek/.worktrees/v171-integration` |

详细逐 worktree 记录：`registers/worktrees-live.tsv`。未删除任何脏树、外部归属、独有提交、嵌套父树或主克隆；被删除 worktree 的 ignored 清单已保存在 `cleanup/ignored-before-remove.json`（仅 build/、`__pycache__/`、局部运行时缓存等生成物），其 tracked 内容均 clean。

### 2.2 本地分支

- 清理前本地 heads：**377**（20 个有本地对象仓库；`sing-shadowsocks2` 无本地 clone）。
- 实际成功删除 **296** 个本地分支引用（先 `branch -d`，必要时按已证明的 ancestor/patch-equivalent 证据用 `-D`；每条的 cherry 行、commits、diffstat、退出码在 receipt）。
- 删除后重新恢复 4 个被误命中为“已合并且非 checkout”的本仓库正式主线名，并指向真实 live 远端同 SHA：`mieru main`、`sing-box-for-apple main`、`sing-shadowsocks dev`、`sing-vmess dev`。恢复后无 repo 缺失本地主线名（`PROTECTED-REFS-CHECK.json`）。
- 净减少 **292**；清理后本地 heads：**85**。
- **296 个已删 head 全部对真实 live mainline 复核通过**：167 个是其祖先，129 个的提交补丁已在 live mainline 中存在（`git cherry` 只有 `-`，无 `+`）。没有以“标题相同”“同名 tag”“merge-base”替代内容核验。
- 清理后 85 个本地 heads 的分类：
  - `mainline_name` 20：各仓本地正式主维护线名（`testing`/`main`/`dev`/`sagernet`/`awg3-inject`/`cronet-go-dev-v154-patch5`）；保留，其中 14 个本地指针仍落后 live 远端，未强推/重写。
  - `unique` 49：相对真实 live mainline 有独有提交；保留待逐提交评估 S/A/B/X（不盲删）。
  - `safe_checked_out_retained_worktree` 15：内容已合入/补丁等价但仍在保留的脏树、外部 worktree 或主克隆中 checkout，`git branch` 不能/不应强删。
  - `other` 1：`upstream-latest-a5eca4d`（旧上游历史线，需进一步复核后处置）。

**重要更正（已计入验证）**：`sing-shadowsocks` / `sing-vmess` 的 `origin` 指 SagerNet 上游，自有 fork 是 `fork` remote；首次本地 tracking 对 3 个仓（sing-box-for-android、sing-shadowsocks、sing-vmess）不是 live head。因此最终安全判定不采用本地 tracking 名称，而是直接对 live own-origin SHA 重新证明；`VERIFY-DELETED-BRANCHES.json` 与 `PROTECTED-REFS-CHECK.json` 为最终口径。对这三个仓的已删分支（旧 dev/main 祖先）仍全部 PASS。该 tracking 口径差异已记为流程缺陷，后续 classify 脚本已改为直接对 live SHA。

### 2.3 431 条审计分支记录逐行 disposition

- 总数 **431** = 24 个 `*-branches.json` 的 427 条主克隆记录 + `branch-old-clones.tsv` 的 4 条旧克隆记录；`repo+branch+head` 唯一 431。
- 逐行结果在 `registers/audit-branch-disposition.tsv`。汇总：

| disposition | 行数 |
| --- | ---: |
| `DELETED_LOCAL_VERIFIED_ANCESTOR_OF_LIVE_MAINLINE` | 154 |
| `DELETED_LOCAL_VERIFIED_PATCH_EQUIVALENT_IN_LIVE_MAINLINE` | 129 |
| `PROTECTED_LIVE_MAINLINE_REMOTE` | 51 |
| `RETAIN_LOCAL_UNIQUE_COMMITS_PENDING_VALUE_REVIEW` | 46 |
| `PROTECTED_LOCAL_MAINLINE_BRANCH` | 14 |
| `RETAIN_LOCAL_SAFE_CONTENT_CHECKED_OUT_IN_RETAINED_WORKTREE` | 12 |
| `PROTECTED_OR_RETAINED_LIVE_REMOTE_HEAD` | 5 |
| `OLD_CLONE_RETAINED_PENDING_ARCHIVE` | 4 |
| `PROTECTED_DURABLE_RECEIPT_REMOTE` | 1 |
| `RETAIN_LOCAL_SAFE_CONTENT_OTHER` | 1 |
| `NOT_A_LOCAL_OR_LIVE_HEAD_AT_CLOSE (tracking/history snapshot only)` | 14 |

（后一类 14 条均为 tracking/旧历史快照行：更新后的主维护线、上游 tracking、或 fork 自有 `fork/*` 不再作为 `origin/*` 的快照；无对应可删本地 head。审计原行未改，新增 disposition 与当前状态逐条可查。）

### 2.4 受保护远端 refs（全部未删）

- 自有 21 仓 live heads：清理前 27 → 清理后 27；**没有任何远端分支被删除**。逐项 before/after 在 `cleanup/PROTECTED-REFS-CHECK.json`，唯一变化是 JiejieBox `testing` 由 `1e91214a…` 前进为 docs-only 台账提交 `b47a56de…`，不是清理动作。
- 保留：正式主线；JiejieBox `jjb-tf-receipt/v1/0.1.70-202612261905` durable receipt；cronet-go `go` 生成消费线；sing `mem-reclaim/sing`（root source-lock 消费 pin `696f5d21c77e`）、sing-tun `mem-reclaim/sing-tun`（消费 pin `9b2d94171635`）；旧副本、AWG `awg3-inject`、所有 release tags 均未动。
- `sing chain/session-association` 与 `sing-box-drover testing` 两个远端 head 未纳入任何已签消费锁，暂 `REMOTE_HEAD_RETAIN_PENDING_REVIEW`，不删，待消费/CI/回执核对后再定。

## 3. 未完成 / 保留事项（不伪报完成）

1. 49 个独有提交本地分支（含 46 条审计独有记录）尚未逐提交判 S/A/B/X 迁移/归档；BR-01 不能标 DONE，等下一批审查或明确带理由保留。
2. 36 个外部/主克隆 worktree 归属属其他工具/主克隆；其中外部脏树与主克隆脏子模块未动，需由用户/原 owner 决定。`JiejieBox` 主克隆的 `core.worktree=/mnt/c/...` 本地配置仍待最终修复（本轮只用只读 worktree 访问）。
3. 旧副本 `forks/mieru`、`forks/sing-quic`、`sing-box` 4 条记录保留未归档；未删除整个目录。
4. 14 个本地主维护线名落后 live origin；未 fast-forward 主克隆（避免改动旧工作树/子模块），实际源码工作使用新 worktree 基于 live SHA。
5. 本阶段没有远程删除动作，因此“精确远端分支删除回执”为 0；无权/未核清的远端 head 全部保留。

**环境：** Windows/amd64，Git for Windows，PowerShell/pwsh；所有 `git ls-remote` 实时成功；未触发 workflow（台账提交 `[skip ci]`，文档路径）。真实 CI 状态与发布结果尚未验证。
