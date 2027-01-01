# RELEASE 0.1.68 交接记录（历史回填记录）

> **补录性质：** 本文件为历史补录而非当时原始交接，依据已在仓库的 `KNOWLEDGE/releases/v0.1.68.md` 正式版本页及本次只读GitHub Releases API补写；不是当时生成的原始交接。不移动已发布tag/附件，不改历史发布身份。正式提交前应继续以版本页、`modules/ci-release.md`和Release API为准。

## 1. 内核正式发布

- tag `v0.1.68` annotated `42c2a312231b248f4ec8e147d3ab2c0e9caa5b4b` → `d684aa66b436b0537abc4add23edcf69c2b2e425`；前一正式版 `v0.1.67`→`da0687ff6ce7…`。
- 公开Release `v0.1.68`：2026-12-25T04:33:15Z，Release ID `496912977`，11项附件；该内核正式版经**恢复发布**成功，详见版本页及其链接的ci-release发布事实。
- 详见 [`KNOWLEDGE/releases/v0.1.68.md`](../../KNOWLEDGE/releases/v0.1.68.md) 的发布事实、范围、依赖pin与验证边界；本卡不重复整页。

## 2. 下游与未验边界

- **覆盖状态：** 正式版本页为`PARTIAL`。主仓、依赖、客户端与内核发布已核；TestFlight两平台最终上传结果/ASC处理/测试组仍待回读，不能提升为FILLED或写成可安装可测试。
- **Satelite：** 该版按审批排除，不宣称已发布Satelite。
- **TestFlight（KB-REVIEW-001独立回读后补正）：** 原版本页记录的预检`51726875768`已取消、预检`51727827185`成功；首次上传`51728821892`为**failure**，保留失败历史。后续正式来源恢复运行：**iOS upload `51733569397` success、macOS upload `51735582310` success**；两平台日志确认正式来源`v0.1.68`、kernel `d684aa66b436…`、build `202612250540`，最终两平台`uploaded`/upload exit0；**ASC仍`not-checked`，内部测试组可用性未回读**。因此只能写已上传/待ASC确认，不能写可安装可测；正式版本页及ci-release事实块应在v0.1.72发布后同步更新，保留失败记录，不改已发布tag/附件。
- **Android/Apple与跨仓：** Android SFA 0.1.68/756, 双ABI生产者`69a53b78ac93`, ARM64 run`51640210440`第2次/x86_64`51651144644`第1次，最终锁`319ec9bc`；Apple/依赖/Cronet变更及6仓246新增提交详见正式版本页§4–§6。
- **范围与边界：** 链式代理/UDP、订阅恢复、内存管理重构与PacketFlow队列限额、Desktop清理等详见版本页。发布时正文与后续文案差异、恢复发布事实均按版本页记录，不改历史tag/锁/附件。
