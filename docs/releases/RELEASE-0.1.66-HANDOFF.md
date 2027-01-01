# RELEASE 0.1.66 交接记录（历史回填记录）

> **补录性质：** 本文件为历史补录而非当时原始交接，依据已在仓库的 `KNOWLEDGE/releases/v0.1.66.md` 正式版本页及本次只读GitHub Releases API补写；不是当时生成的原始交接。不移动已发布tag/附件，不改历史发布身份。正式提交前应继续以版本页、`modules/ci-release.md`和Release API为准。

## 1. 内核正式发布

- tag `v0.1.66` annotated object `fced0a9816ad40e7441543ff93926f5421da440b` → `1d022440784ca5c19917b4c08907950f2a0dd052`；前一正式版 `v0.1.65`→`569dcc2f1873…`。
- 公开Release `v0.1.66`：2026-12-21T11:14:32Z，Release ID `491088628`，11项附件；kernel run `50782264159` success；approval run `50782033323` success；发布时正文为空，后续按版本页说明回填。
- 详见 [`KNOWLEDGE/releases/v0.1.66.md`](../../KNOWLEDGE/releases/v0.1.66.md) 的发布事实、范围、依赖pin与验证边界；本卡不重复整页。

## 2. 下游与未验边界

- **Satelite：** tag `v0.1.66` annotated `6b87cffcba792963e0276502000a5c9c9ba5ccad` → client `67c3b9eebd68440786d213901420d86b13a48c14`；Release run `50788976756` success；公开Release `2026-12-21T11:39:02Z`、5附件、非draft/非prerelease；build-info app_version 0.1.66/code78/coreCommit `1d022440…`/signature_state `signed-by-user`。真机安装未验。
- **iOS TestFlight：** preflight `50790918802` success；upload `50791347628` completed/success；marketing version 0.1.66、build `202612211133`，iOS SFI上传日志 `2026-12-21T11:41:25Z`。**仅上传层已验证；Apple-side processing/内部测试组可用性未回读。**
- **macOS TestFlight：** 同preflight/upload run，build `202612211133`，macOS SFM上传 `2026-12-21T11:48:11Z`；同样只证明上传层，ASC processing/测试组未确认。
- **范围与边界：** P3-TUN深度修复、逐数据报guard、默认值收紧与兼容注意（Mieru旧UDP默认拒绝等）详见正式版本页§1–§3与§7；文档和上传证据不写成真机/完整验收。
