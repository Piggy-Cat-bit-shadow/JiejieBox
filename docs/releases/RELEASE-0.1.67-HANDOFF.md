# RELEASE 0.1.67 交接记录

**发布时**：2026-12-21T20:57:55Z（2026-12-22 04:57:55 Asia/Shanghai）
**执行者**：DeepSeek Harness 会话（JJB-POST066-20261221）；Codex review:4 通过后按用户授权发布
**范围**：内核、SFA、Apple Libbox／iOS+macOS TestFlight。**Satelite 严格排除**，不施工、不打 tag、不发布。

## 一、内核

| 项 | 值 |
|---|---|
| 版本 | `0.1.67`（`release/JIEJIE_VERSION`） |
| 最终候选 | `da0687ff6ce7c7f8354a716b40de57b593930471`（`testing`；批准 tag `release-approval/v0.1.67` 的剥离目标） |
| 正式 tag | `v0.1.67` annotated object `2e46bfe5dd7a9ebdce283ce511e588951111d6f8` → `da0687ff6ce7c7f8354a716b40de57b593930471` |
| Release URL | https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.67 |
| 公开状态 | 非 draft、非 prerelease，`published_at=2026-12-21T20:57:55Z`，11 项附件，无 DMG |
| 正式运行 | `Kernel release` `50889276403` **attempt 2 success**；freeze/contract/desktop/windows/verify+race/linux/android frozen producer/SFA signed APKs/apple libbox/ios-selfsign/ios 在 attempt 1 成功，attempt 1 唯一失败 macos/macos-arm64 的 wireguard timing test 经 `rerun --failed` attempt 2 成功，随后 stage/publish success |
| 附件 | 4 个 sing-box tarball（linux-amd64、macos-arm64、windows-amd64、android-arm64）、`jiejie-libbox-apple-0.1.67.tar.gz`、`jiejie-ios-selfsign-unsigned-0.1.67.ipa`、`Jiejiebox-v0.1.67-windows-x64.exe`、`JiejieBox-0.1.67-arm64-v8a.apk`、`JiejieBox-0.1.67-x86_64.apk`、`JiejieBox-version-metadata.json`、`SHA256SUMS` |
| Release 正文 | `CHANGELOG.md` v0.1.67 节去掉标题写入公开 Release（1580 chars 已回读非空）；CHANGELOG commit `48d4e8da30ce4a0da48d2f88d4f7229de1c12f8d` 已 push testing（`[skip ci]`） |

发布前门禁（均在同一候选 da0687f）：
- Verify `50872787256` success；Release contract verification `50872787066` success；Android libbox binding `50872787242` success；Android Core ARM64 `50872787055`、Upstream merge guard `50872787232` success。
- `release-prepare.yml` `50872827635` success（快照 0.1.67；无 pin 移动，candidate commit `da0687f…`）。
- `native-macos.yml` `50883214673` **attempt 2 success**（attempt 1 m1 的 masque DialAddr 5s handshake timeout 是负载 flake；attempt 2 m2 同候选全套 Darwin 单测+UoT 两个 step 均 success）。
- `release-approval.yml` `50889087443` success；annotated object `f3b015b215d6ddb7099a8d4afaeab5c7702a2b55`；evidence = verify 50872787256、release-contract 50872787066、native-macos 50883214673 attempt2；review_source = `JJB-POST066-20261221 review:4 e931c12f-e8e9-4c7b-90e6-258730f800b8`；`client_plan.satelite=excluded`、iOS/macOS=0.1.67。lead 按用户授权用 pending_deployments API 批准 Environment `29384319897`。

## 二、SFA / Android AAR

- SFA 最终源码候选：`sing-box-for-android@ebf95e554abe70d36d504ca6e1c987a0ae5a6d6f`（Codex review:4 签收；含 S fix3 + U fix5）。
- Android main 发布链：`6ff1943`（0.1.67/755 版本）→ `812936616844cca9c2a333e701a8600bedb52ba3`（`libbox.lock.properties` 指向 0.1.67 AAR producers）。
- AAR producer：源 `87c0adf72325f7f88b0327fcdd4edbe0a9685582`；ARM64 run `50868275739`（libbox.aar 32170539 B/4b16b1ba…，libbox-legacy.aar 27528215 B/94863df7…）；x86_64 run `50868282406`（libbox.aar 34388860 B/3540e65a…，libbox-legacy.aar 29656205 B/03bc8971…）。
- binding rebind：source_digest `6892455e8338238474b532099d9beb84922ac27b931df6ed12681396e7b49085`（2934），digest `68ff1b7ab797ff5df3fa0c70369a4aa0ef677333a643f6cc949eb745c5a8693b`（2935），consumer.lock_sha256 `247fe11a4f560c572cfcbfa64e4d5c83988cfc4ed1de6f68a52f325ea654ae5f`。`android-libbox-binding.py verify --root . --client-tree clients/android --manifest … --aar … --aar-legacy …` 全 PASS；rebind commit `a7d202c92`。
- `SFA signed APKs` 作业 success，两个公开 APK 为 `JiejieBox-0.1.67-arm64-v8a.apk` 与 `JiejieBox-0.1.67-x86_64.apk`（见 Release assets）。

## 三、Apple 与 TestFlight

- Apple 客户端 pin：`clients/apple@aaa52c0f6103f4e4ac01a84795fc414d2d877ed8`（本轮未改）。
- `jiejie-libbox-apple-0.1.67.tar.gz` 与 unsigned IPA 由 `Kernel release` Apple 作业产出并公开。
- TestFlight preflight `50897836811` success（`signing capability: PASS`；首次 50897610569 因 release body 为空失败，写正文后通过）。
- TestFlight upload `50898033074` success（`platform=both`、`kernel_tag=v0.1.67`、`confirm_tag=v0.1.67`；当前 workflow 文件头的 docs head 48d4e8da）。build number **202612212102**；iOS uploaded 2026-12-21T21:09:11Z，macOS uploaded 2026-12-21T21:15:55Z。
- 验收边界：按 docs，仅确认「已上传」层；**App Store Connect 处理完成与内部测试组可用性未回读**，状态写「已上传，处理中」。

## 四、Satelite

Satelite 严格排除：未施工、未打 tag、未发布、未列为验收对象；`client_plan.satelite=excluded`。

## 五、明确差额与未验项（不冒充 PASS）

- 真机分面未验：真实 Root/Shizuku 授权/安装、60s 实际超时、真实跨进程 Binder marker、真实 pending cancel 回执/系统 ABORTED 广播、API21–28 abandon、进程强杀恢复、Recovering UI、ARM64/release/Play/legacy/WorkManager 真机。
- 最终消费分面未完成：新 AAR 反射运行态接口（`runningInboundsSnapshot`）、动态端口、Android HTTPS 订阅路径的设备级端到端验证；TUN 全捕获、UI/Worker 真机 e2e 也未在最终公开制品上复跑。已有证据主要是 JVM/宿主/真内核和 8dbdb57 阶段模拟器证据。
- 这些差额按任务书保留，未写入任何“PASS”结论；X-01 为 PARTIAL。
