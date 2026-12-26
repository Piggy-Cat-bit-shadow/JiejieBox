# RELEASE 0.1.69 交接记录

**公开时点**：2026-12-26T01:16:19Z（2026-12-26 09:16:19 Asia/Shanghai）；createdAt 2026-12-26T01:15:37Z。
**状态**：内核正式 CI 绿、审批、公开 Release、11 项资产与 Android/SFA 发布已读回；自签 IPA 验证通过；iPhone TestFlight 已上传（Apple transport 接受，ASC 处理/测试组未读回）；Satelite excluded；macOS TestFlight 本轮未执行；DEVICE-01/物理 RSS/长期稳定未验。版本页 **FILLED**（边界见 §8）。
**范围**：内核、SFA、Apple Libbox、unsigned iOS self-sign IPA；Satelite **excluded**（不施工/无 tag/无客户端/无 APK/无运行）。

## 一、内核与公开 Release

| 项 | 值 |
|---|---|
| 版本 | `0.1.69`（`release/JIEJIE_VERSION`）；`v0.1.69^{}:release/source-lock.json` `release_version=0.1.69` |
| 最终候选 | M `959b88c72ecbc365877634f12bf710e65a4db75d`（`testing`，批准 tag 剥离目标） |
| 正式 tag | `v0.1.69` annotated object `80d8d37b400297fea35cf8a34c52bad6a4c5c1a0` → **`959b88c72ecbc365877634f12bf710e65a4db75d`** |
| Release | [v0.1.69](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.69)，ID `497906368`；`isDraft=false`、`isPrerelease=false` |
| 范围 | `v0.1.68^{}..v0.1.69^{}`：114 提交（first-parent 114、merge 0），218 文件 / +28,299 −1,121 |
| 发布运行 | `Kernel release` **51873321192 attempt 1 completed/success**；freeze、windows、desktop、apple resolve/libbox/ios/ios-selfsign、linux、SFA signed APKs、macos arm64、android frozen、stage、publish 等必需 job 全部成功 |
| 附件 | **11 项，总 472,060,999 B**：4 个 sing-box tarball（linux-amd64、windows-amd64、macos-arm64、android-arm64）、`jiejie-libbox-apple-0.1.69.tar.gz`、`jiejie-ios-selfsign-unsigned-0.1.69.ipa`、`Jiejiebox-v0.1.69-windows-x64.exe`、`JiejieBox-0.1.69-arm64-v8a.apk`、`JiejieBox-0.1.69-x86_64.apk`、`JiejieBox-version-metadata.json`、`SHA256SUMS`；无 DMG、无 Satelite 资产 |
| 摘要/正文 | 11 个资产全量下载，API 11 个 SHA-256 digest 全匹配，`SHA256SUMS` 10 条本地复核全过；`SHA256SUMS` 1,035 B、sha256 `14e81b613292e4ac6d8ec3fa3db7433bef1035c65e0a00559592fe4043ef9b67`。发布时 API 正文 13,547 UTF-8 bytes，sha256 `272e3f493c20ffcfbec009b016aa00a325d365375598c4890b3e25711941a4d0`；与 tag `CHANGELOG.md` v0.1.69 节经 `release-notes.py` 提取一致（CRLF 规范化后）。发布后正文修订见[发布事实](../../KNOWLEDGE/modules/ci-release.md) |

**最终 runtime 与发布输入分开。** Codex r8 签收 runtime `fb760e7bef6c57f1be7369a755c7eddb60481d6d`；其后 `clients/android@f39c96c` 只机械改版本属性（0.1.68/756→0.1.69/757），`J=34fdaef4a7` 为 pin、`K=0cf44f8823` 为 selector proof、root L/M 仅 `.github/workflows/client-apple.yml` 给 Apple regression tests 传 resolved `APPLE_CLIENT_SHA` 并在 signing suite 后 `unset APPLE_CLIENT_SHA APPLE_CLIENT_REF`，避免污染 source-selection 临时仓。r9 发现该泄漏，r10 签收 M；**不是运行时源码变化**。更早被否候选 I/K 的 approval 从未对应公开 tag/Release，最终只保留有效审批。

## 二、最终审批与门禁

- `release-approval/v0.1.69` annotated object **`3a197326b262c53f5c0a429060a30fd312cbda50`** → candidate M `959b88c72ecbc365877634f12bf710e65a4db75d`；run **51873203139** 经 protected Environment 实际批准后 completed/success；`approved_at=2026-12-26T00:49:36Z`、reviewer `Piggy-Cat-bit-shadow`、verdict `pass`、`source_lock_blob=d4c9614fe903e0491b224f4dea1d86bfc265890e`。
- 审批 workflows：`kernel-release.yml`、`apple-testflight.yml`；client_plan：`ios_testflight=0.1.69`、`macos_testflight=0.1.69`、`satelite=excluded`。最终 M 前的 Verify 51869889317、Release contract 51869889462、native-macOS 51869902479、Android libbox binding 51869889324、Android Core ARM64 51869889302、Upstream merge guard 51869889336、Maintenance ledger 51869906186 及 Apple proactive 51869910018 均成功；Kernel release 另外完成实际 11 资产。
- 验证记录：Codex r8（`D/D-L/COMBINED-FINAL-r8-reply.md`）签收 runtime fb760；r10（`D/D-L/RELEASE-GATE-r10-reply.md`）签收发布接线 M。`RETURN-delta7.md` 的 P0 gate 10 分支 0 alloc/0B/on golden、P1 pending 12/12+race；`RETURN-delta10/11.md` 的实测授权/35 退出/Guard cover/Armed DNS reserve 均通过；早期 delta8 below-resume 失败经 b07a test-only 消噪（host goroutine/quiet 噪声），非产品回退。报告链接见证据目录与版本页。

## 三、Android/SFA 与自签

- Android 客户端 **`f39c96c3d4f280a359c5627eb15601fbde0ab465`** = `0.1.69/757`。相对上一正式版 pin 先由 `801365de` 更新双 ABI 绑定，再由 `f39c96c` 修改 `version.properties` 的 `VERSION_CODE 756→757`、`VERSION_NAME 0.1.68→0.1.69`；SFA signed APK 首次 kernel run 因版本与内核不符真实失败，修正后通过。相对直接父提交，lock 与 AAR 未改。相对上一正式版，lock 与双 ABI AAR 摘要均有变化，sing-ffi Kotlin 源码未改。AAR 生产者为 `fb760e7be`。
- producer kernel `fb760e7be`：ARM64 run `51849047710` attempt1；x86_64 run `51849077760` attempt1。最终 `release/android-libbox-binding.json`：ARM64 libbox 32,638,433 B/`15161164…`、legacy 28,036,222 B/`1e0deec7…`；x86_64 libbox 34,850,353 B/`a8939726…`、legacy 30,159,796 B/`82d6a0fc…`。consumer lock_sha256 `7924c8e8…`；build_inputs source 2973/`3149f21b…`，含版本 2974/`300420a7…`；selector proof/candidate 证据已记录。公开 SFA 双 APK 见 Release 资产；真机 VPNService/Doze 未验。
- 自签 IPA：`jiejie-ios-selfsign-unsigned-0.1.69.ipa`，52,103,797 B，sha256 `e31cfd3aa243ea10f208aad0881668d1342e18e7db01340082ceddf8e748ef96`；ZIP 901 entries/testzip None；Info `CFBundleIdentifier=io.jiejiebox.app`、`CFBundleShortVersionString=0.1.69`、`CFBundleVersion=169`；无 `embedded.mobileprovision`/`CodeSignature`，符合 unsigned 设计。`jiejie-libbox-apple-0.1.69.tar.gz` 同公开；Apple pin `e16ed4ed5a48959af049e1724661a5d66a0bb896` 未变；真实 Apple CI 用 Xcode 编译/打包通过（非发布 `51869910018`、正式 `51873321192`），仍无真机结论。

## 四、TestFlight 与 Satelite

- **iPhone TestFlight**（`source=release`、`kernel_tag=v0.1.69`、`confirm_tag=v0.1.69`、`platform=ios`，build `202612260920`）：preflight **51876497328 attempt1 completed/success**（仅 probe，无 archive/upload；Authorize/Mac job success、`signing capability: PASS` / `preflight: PASS`；artifact `testflight-authorization-51876497328-1`）；upload **51876701617 attempt1 completed/success**（head M；Authorize success、sign/export/upload success；post authorization checked_at `2026-12-26T01:30:28Z` passed）。
- **iPhone 最终 durable receipt（权威）：** ref `refs/heads/jjb-tf-receipt/v1/0.1.69-202612260920`；根/上传前 intent `346287a6665979ad00dc540946f830d35239bd23`（已写 uploading；identity 绑定 repo、source=release、version 0.1.69、kernel_tag v0.1.69、kernel_sha M、build）；最终 finish `f448511c2329396610029263fc6b63472397edf2`（parent=346…，sequence=2），`receipt.json` sha256 `8e523e938212b3354a96f988f3075f28eace9f70317a048f7043442783c9f3c9`；proof identity_sha256 `736e3a51cd806018f8bc188ac893136c6e4eeaa8b634acd6a6f861e8baab5f9a`。`last_run.sign_outcome=success`、run 51876701617 attempt1、finalized_at `2026-12-26T01:30:30Z`；`platforms.ios.state=uploaded`、bundle_id `top.jiejie12131.jiejiebox`、upload_exit=0、attempts=1、uploaded_at `2026-12-26T01:30:08Z`。**asc.state=not-checked**（workflow 无 ASC API helper）：**已上传，Apple transport 接受；ASC 处理/内部测试组未读回，不能写 processed 或测试者可用**。上传审计 artifacts `...post`（id17884226582，8661B）与 authorization 51876701617-1（id17883347901，5120B）仅辅助。无后续上传/cancelled attempts。
- **macOS TestFlight**：本轮未执行（审批覆盖但未运行），不能写成成功或已上传。
- **Satelite**：`client_plan.satelite=excluded`，不适用；未施工、无 tag/versionCode/双 ABI/运行。**不记作证据缺失而不降低覆盖。**
- 物理退页、原生堆归因、DEVICE-01、Jetsam/footprint、长期稳定性与净内存收益仍待真机验证；host/CI 证据不作此替身。

## 五、知识更新与复核

- 正式版本页：`KNOWLEDGE/releases/v0.1.69.md`（**FILLED**），记录实际范围、13 Go+3 clients+nested 锁、26 MiB/实测授权/Armed DNS-TUN 等行为变化、Android/Apple/三发布面、最终 durable receipt 与 §7 覆盖。关联模块：`KNOWLEDGE/modules/memory-reclaim-closed-loop-0169.md`、`power-report-diagnostics-0169.md`、`ci-release.md`、`child-repositories.md`、`power-mobile-lifecycle.md`、`apple-selfsign-loopback.md`、`libbox-platform-contract.md`、`chain-and-memory-0168.md`（历史入口仅指新页）。
- 当前入口/基线/索引已切到 `v0.1.69`：`KNOWLEDGE/README.md`、`BASELINE.md`、`INDEX.md`、`modules/README.md`、`ARCHITECTURE.md`、`INVARIANTS.md`、`ACCEPTANCE.md`；`KNOWLEDGE/releases/README.md` 新增正式行，保留 `v0.1.68` 旧页不改。
- 已运行：`python scripts/ci/check-knowledge-facts.py --repo <worktree>` **PASS/exit0**、`python scripts/ci/check-release-pages.py --repo <worktree>` **PASS/exit0**（本轮最终更新后结果见交付消息）。这两门不等于完整覆盖/pin=t锁校核，详见 REFRESH §28A.7/§43.4。
- 后续边界：若需 ASC 处理完成/内部测试组可用性，由有权限者补查；macOS TF 本轮未执行，Satelite excluded；DEVICE-01、物理退页、真实 RSS/长期稳定未验；不得把本版架构升级、CI 发布或 host 测试写成真实内存收益。

## 六、关键本地证据

- 公开读回：`C:/Deepseek/审核交付/JJB-MEM-DIAG-04/release-v0.1.69/published-v0.1.69-release.json`、`published-v0.1.69-assets.txt`、`published-v0.1.69-assets/SHA256SUMS`、`approved-M-approval-tag.txt`、`M-Apple-libbox-job.log`。
- 最终复验：`C:/Deepseek/.codex-collab/JiejieBox-内存回收体系闭环完善-证据/memory-verify/RETURN-delta7.md`～`RETURN-delta11.md`、`POLICY/RETURN.md`；Codex r8/r10 回执在 `C:/Deepseek/审核交付/JJB-MEM-DIAG-04/D/D-L/`。
- TF：`release-v0.1.69/iphone-tf-preflight-job.log`、`iphone-tf-upload-dispatch.json`、`iphone-tf-upload-monitor.log`、`iphone-tf-receipt-final.json`、`iphone-tf-upload-artifacts.txt`、`iphone-tf-post-artifact`。
