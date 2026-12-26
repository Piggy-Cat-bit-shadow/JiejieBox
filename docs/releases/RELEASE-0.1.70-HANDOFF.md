# RELEASE 0.1.70 交接记录（发布施工中，事实待正式发布回填）

**状态：预发布，未创建 v0.1.70 正式 tag、未公开 Release。** 本文件记录已真实验证的事实；最终 tag、Release、审批、附件读回和 TestFlight 状态在完成后回填。

## 已完成的运行与产物证据

- 版本与说明准备：`release/JIEJIE_VERSION=0.1.70`；CHANGELOG 有本版正式章节；`check-knowledge-facts.py`、`check-release-pages.py`、`release-freeze.py verify --strict` 本地通过。发布锁和最终知识页身份尚待正式标签/审批回填。
- 完整跨包集成（HEAD 含 0.1.70 版本、测试计时调整）：
  `go test -mod=readonly ./service/powerreport ./service/oomkiller ./daemon ./cmd/internal/build_shared ./cmd/internal/build_libbox -count=1 -timeout 30m`
  全部 PASS（3.38s / 206.46s / 97.42s / 6.70s / 4.97s）；`go vet` 相关包 PASS。`route -short` 97.36s、`common/dialer` 23.83s、route Copy Capacity 定向与 PowerReport 多次回归 PASS。Windows 主机无 CGO/clang，`-race` 未在本机执行。
- Apple 新客户端 pin `b6781677cf1bbe6d03e5d3ad623b7a19f89e0159`（基于已验证 e16ed4ed）：
  - 预跑 run `51913729503`（root `267ce6a65f`，版本仍 0.1.69）completed/success；libbox、iOS、unsigned iOS selfsign 全部成功，macOS 输入 false 跳过。
  - 0.1.70 候选 run `51915223251`（root `e79156e103f0bbafb1e53ea33b8a301a7ca1bd19`）completed/success；libbox、iOS、unsigned iOS selfsign 全部成功，macOS 跳过。实际产物：unsigned iOS IPA 51,726,560 B、selfsign IPA artifact，Libbox 77,039,746 B；均只有 artifact 记录，尚未把未签名/CI产物说成设备验证。
  - Swift 新候选内容：后台暂停本地订阅刷新，前台普通3s/live1s，实时需求由视图持有；真机后台效果仍未测。
- Android 真实 producer（两者同一 kernel 源 `7c62e7e5f5e1acf21757990b8205e9e6a217a167`，version 0.1.70，NDK 28.0.13004108）：
  - ARM64 run `51914505718` attempt 1 success：main libbox 32,680,239 B，SHA-256 `d13ffacba3206983278ad290c73f1ee66d1ee057f3d8fc4c81b72b797b4bdbd2`；legacy 28,055,928 B，`d4b8b30f572789961c7aea314421e535e6c88528bf78d339db76a1b408b311ea`；records manifest SHA-256 `66dae5dc5b486eb895f65803c13ad90e987fea62b9bb40a04df9a6218010b0f4`。
  - x86_64 run `51914509720` attempt 1 success：main 34,955,396 B，`13d970af36793d4f4ad819046fe2af34c91652164c1ddb221d5b3d818c94a3ae`；legacy 30,226,760 B，`34d55f7864b27ef26470cb45c43a25522bc4e9bcf0f7302f0920e3aab93e61b8`。
  - 真实 `bind --write` 生成 Android lock-only 客户端 `3edf0cee94dfb6e3647f22bc3f2abac67ee8dc71`，随后直接子提交 `4f4113eb128695f5cb9b6579f61768759a3541ec` 仅把 version.properties 改为0.1.70/758；已推送 clients/android main 并读回。根 binding commit `4ffea116b9` / consumer 更新 `647114b5f1`，lock SHA-256 `6715c2e2707e3c8d16947bafefd45aa6ea3943a7084a192e9f162d1c6413650b`；build inputs source `2d6c2707…`/2978，full `2711ff86…`/2979。随后 root 元数据提交 `656443232c` 更新 ABI SHA、pin-runs、BASELINE。

## 尚需完成的正式发布步骤

- Android binding workflow run `51916444344` 在 `656443232c` 上预检已成功，full covers 运行中；需下载真实 selector-proof、用 `record-coverage --proof … --fetch-evidence` 接纳后提交并再次读回 `selector_proof=valid`。
- 将最终候选 fast-forward 到 `testing`；取得同一最终 SHA 的 Verify、Release contract、native-macOS 等 exact-SHA 成功证据，完成 release-prepare 的 pin/锁冻结（可能产生新提交）、Codex 最终审核、protected `release-approval`、正式 kernel-release、公开 Release/附件/正文/摘要读回，以及 TestFlight 实际状态。
- 更新 `KNOWLEDGE/releases/v0.1.70.md`、releases索引、README/BASELINE/INDEX、modules/ci-release 等最终发布事实；未发生前不得把上述任何步骤写成已发布或设备验证成功。
