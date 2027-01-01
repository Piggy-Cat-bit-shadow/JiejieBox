# RELEASE 0.1.62 交接记录（历史回填记录）

> **补录性质：** 本文件为历史补录而非当时原始交接，依据已在仓库的 `KNOWLEDGE/releases/v0.1.62.md` 正式版本页及本次只读GitHub Releases API补写；不是当时生成的原始交接。不移动已发布tag/附件，不改历史发布身份。正式提交前应继续以版本页、`modules/ci-release.md`和Release API为准。

## 1. 内核正式发布

- tag `v0.1.62` annotated `b5ac6ad9f3e324a4691747b6dfafc7a7ca6dee89` → `5bed62ead7b067c2683f6426fbac159eb0879689`；前一正式版 `v0.1.61` → `638a2d80e159…`。
- 公开Release `v0.1.62`：2026-12-15T04:28:02Z，Release ID `482677620`，11项附件（无DMG）；kernel run `49460511656` success；approval `f7b750f9…`→候选`5bed62ead`。
- 详见 [`KNOWLEDGE/releases/v0.1.62.md`](../../KNOWLEDGE/releases/v0.1.62.md) 的发布事实、范围、依赖pin与验证边界；本卡不重复整页。

## 2. 下游与未验边界

- **Satelite：** 同版tag `v0.1.62`→客户端`ba77b9192…`，coreCommit `5bed62ead`，versionName 0.1.62 / versionCode 74；Release APK run `49463391571` success；公开Release已回读5项附件（两ABI签名APK、SHA256SUMS、build-info、apksigner-verify），published 2026-12-15T04:55:03Z。详见版本页§5。
- **TestFlight：** preflight `49463308788` success；upload `49463412312` success（both）；**只证明上传步骤成功，App Store Connect处理/内部测试组可用性未回读**，保留外部差额。详见版本页§5。
- **Android/Apple：** 双ABI AAR来自冻结树`3a2032778`（ARM64 run `49454810365`、x86_64 run `49454816059`）；Android客户端`1a88b668b362`，Apple`b56aaf78fecd`，详见版本页§1/§3。
- **范围与边界：** 上游真实合并、VLESS Vision/sing-vmess ABI修复、IKEv2/认证用户路由/SFA绑定等见正式版本页§4；上游历史完整性`CONTENT-COMPLETE=NO`及设备/长期边界按版本页原文保留。
