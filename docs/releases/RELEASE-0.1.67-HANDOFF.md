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

## 五、最终 Android 消费验证（2026-12-22，模拟器）与保留差额

### 已完成（设备级模拟器）

- **S 线 PASS**（s-lane，AVD dsh36/emulator-5556；源 8129366 + 官方 87c0adf AAR 重建 debug，release 源未改）：`runningInboundsSnapshot()` 真反射（source=kernel，instance/revision 与 apply 回执一致）；config `listen_port:0` → 动态端口 39271（新代 39087）被选中且 authenticated；HTTP/HTTPS 经混合入站 + domain rule + node → origin 成功，`direct_exit.count=0`，TLS 源站无 Proxy-Authorization；错密码 407 无直连；换代 identity/rev/密码/动态端口全更换后 HTTPS_GEN2/HTTP_GEN2 成功。证据 `证据/lead/release-0.1.67/final-android/s/RETURN.md`。
- **U 线 PASS**（u-lane，AVD pp07/emulator-5554）：公开 `JiejieBox-0.1.67-x86_64.apk` SHA256 `efed8b79…` 安装、启动显示 0.1.67、Check Update 返回 No updates；自有 debug harness（8129366 + 87c0adf AAR）验证 755→756（0.1.68）更新确认→Pending→系统确认→成功、Submitted 系统取消→aborted→Cancelled、下载中取消→无残留/无 commit、取消后立即重试→仅一 op→757（0.1.69）成功、503→Failed→重试→Grant→自动续接→Pending→成功。证据 `证据/lead/release-0.1.67/final-android/u/RETURN.md`（142 文件）。
- 上述 lab 清理完成；未改/未推源码；Satelite 未触碰。

### 保留环境差额（不冒充 PASS）

- 真机/Root/Shizuku 特权安装、60s 实际超时、真实跨进程 Binder marker、API21–28 abandon、进程强杀恢复、真实系统 cancel/Recovering UI、ARM64/release/Play/legacy/WorkManager 真机；TUN/VpnService 全捕获；S 为 debug harness + test-only 自签 TLS/非 TUN、U 的更新只有本地测试版本（公开 0.1.67 没有更高公开版可作 release 自更新）；仅 x86_64 AVD。
- 知识归档已补齐（版本页 FILLED、README 索引、ci-release 发布事实块、本交接、CHANGELOG）。TestFlight 仅上传层，ASC 处理完成/内部测试组可用性未回读。
- 这些差额按任务书保留；X-01 **DONE**（环境差额保留）。Satelite 继续严格排除。
