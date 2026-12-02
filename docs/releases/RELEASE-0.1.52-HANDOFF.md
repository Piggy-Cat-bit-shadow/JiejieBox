# RELEASE 0.1.52 交接记录（补记）

**补记日**：2026-12-02
**说明**：本文件是**补记**。0.1.52 发布时没有留交接文档（`docs/releases/` 当时只到 `0.1.57`）。
以下只写**当前可核实**的身份事实；未核实的字段明确标注，不推测。

## 一、内核（主仓）

| 项 | 值 |
|---|---|
| 版本 | `0.1.52` |
| 正式 tag | `v0.1.52`（annotated `72c6a95ff14c7ed203086d016c045e8fd0b99178`） |
| **tag 剥离后的完整 SHA** | **`e3aa2bb816dc60b9f1542586fc790a22c7e1ccec`** |
| Release URL | https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.52 |
| 公开状态 | 非 draft、非 prerelease，`created_at=2026-11-17T02:01:09Z` |
| 公开附件 | **8 项**（资产明细未逐项回读，不做推测） |
| `Kernel release` 运行 | **未记录**：补记时未逐项核对当日运行 ID |
| 发布正文 | 未回读 |
| 当日依赖 pin | **未记录**：未回读当时的 `release/source-lock.json` |

## 二、Satelite 安卓客户端

| 项 | 值 |
|---|---|
| tag | **未核实**：补记时未回读 `satelite-one` 对应版本的 tag 与资产 |

## 三、补记的用途与限制

这份记录的价值只在于**固定 tag 与剥离 SHA**，供后续 `git show` / `git diff <ref> <ref>` 使用，
以及避免「某个版本到底对应哪个提交」再被 `git describe` 之类的方法误判。

它**不**声称记录了当日的发布流程、验证结果或依赖状态。需要那些内容时，按
`KNOWLEDGE/BASELINE.md` 的 provenance 方法从 tag 与 Git 历史重新取得，不要引用本文。
