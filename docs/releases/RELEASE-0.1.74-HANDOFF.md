# RELEASE 0.1.74 交接记录（内核、Satelite、iOS/macOS TestFlight 已完成）

## 标识与正式公开结果

- 内核最终候选 **`3e0868e38c0d7d15572c78b4eb159a7083b5929e`**，`release/JIEJIE_VERSION=0.1.74`；正式 source-lock blob **`ca0c0a7caea1fed201a55c922b6fa99ee54370f5`**。
- Codex 审核：R18–R21 的阻断均在 Apple 修复分支整改，R22 明确批准代码 `CODE_REVIEW_APPROVED dda172ba486b2ada5ea73fe20c15805507d46e47 7b72a33b19604590d8830813a5e4e63489a19c81`；R23 批准加入 v0.1.74 版本/真实 AAR 绑定元数据的 `2699ec9cc334…`；R24 对最终 proof-only 增量再次批准 **`CODE_REVIEW_APPROVED 3e0868e38c0d7d15572c78b4eb159a7083b5929e 7b72a33b19604590d8830813a5e4e63489a19c81`**。记录位于 `.codex-collab/JJB-IOS-MEM-FUSE-20270101-证据/CODEX-HOTFIX-CODE-REVIEW-R22-LAST.md`、`…R23-LAST.md`、`…R24-LAST.md`。
- 审批：`release-approval/v0.1.74` annotated tag 对象 `5e5d33fe4960cc089583d4233d0e83f32a23250c` → 最终候选；run `53170776757` attempt1 success，`verdict=pass`、`approved_at=2027-01-01T17:08:23Z`；`client_plan` satelite/ios_testflight/macos_testflight 均 `0.1.74`。
- exact-SHA 门禁（均 attempt1 success）：Verify `53167380886`；Release contract `53167380962`；Android libbox binding `53167380969`；native macOS `53167421631`。最终 pinned release-prepare `53170601217`：`overall_state=ready`、`problems=[]`、strict pin coverage passed。
- 正式 `kernel-release` run **`53170894511` attempt1 success**：freeze `17:08:52Z–17:09:31Z`、stage `17:30:22Z–17:36:27Z`、publish `17:36:29Z–17:37:37Z`。macOS 原生作业实际在 `jiejie-mac-air-m3`，Apple libbox/ios-selfsign 在 `jiejie-mac-air-m2`，Apple ios 在 `jiejie-mac-air-m1`；Linux/Windows 专有作业仍由对应平台 CI 宿主执行。
- 公开 tag `v0.1.74` 对象 **`aece5e2f9ede03cedadfe4cbcdc4a3329c565fae`** → **`3e0868e38c0d7d15572c78b4eb159a7083b5929e`**，tree `c9288055adb9db90028add0168830f8657b7dfc1`。
- 公开 Release：https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.74 ，Release ID `506724973`，`isDraft=false`、`isPrerelease=false`、`publishedAt=2027-01-01T17:37:33Z`。发布时正文 UTF-8 1491 B、SHA-256 `f78c77477d01298a24196fd7a7f64d0ce8264b10f656910db634f96505ddcf4c`；去掉末尾换行后的 654 字符与候选树 `release-notes.py --version 0.1.74` 提取的已审 notes 一致。

## 本版修复内容

- 删除跨启动持久保护授权记录、一次性恢复 token、设置恢复入口、App 自定义通知 opt-in/租约层；旧持久文件不参与新启动决策。普通首页连接、自动重连、Widget、快捷指令和系统 VPN 入口不再被旧保护状态拒绝。
- 保留 Go `service/oomkiller/memory_fuse.go` 的当前会话 47 MiB 硬熔断及 33/38/42/47 MiB 水位、采样和回收节奏；触发后尽力通知，下一次正常连接是独立新会话并自动重新受保护。权限只走 iOS 系统通知提示，拒绝通知不影响连接或保护。
- `ProviderStartGate` 串行化新启动并跟踪旧 stop 清理；`MemoryFuseTerminalGate` 对已建立会话分别记录“排队 cancel 已领取/完成”和“stop 清理完成”。普通 stop 抢先可原子撤销尚未领取的旧 cancel；cancel 已领取则后继必须等它返回且旧 stop 完成。取消在 Go 同步 reporter 之外提交，旧回调按 session/generation 拒绝操作新会话。
- 本地 WSL Swift 6.4.2 `swift test --package-path Tests/HakoTunnelTakeover`：**105 tests, 0 failures**（`v174-policy-tests-9.log`）；最终 macOS native CI 通过 Darwin tags 单测、Naive UoT 与 FFI lifetime probe。没有真实 iPhone NetworkExtension 真机验收结论。
- Apple `main`=`7b72a33b19604590d8830813a5e4e63489a19c81`（1 个提交、20 文件 +762/−1,729）；正式 root 范围 `v0.1.73^{}..v0.1.74^{}` 为 8 个提交、22 文件 +369/−96；Android 2 个提交仅 `version.properties` 与 `libbox.lock.properties` 共 +12/−12。代码与文档/测试/发布元数据分开计入，不将祖先或元数据算成设备验证。

## 公开附件与校验和

共 11 项：10 个载荷 + `SHA256SUMS`，总 **476,853,314 B**。下载的 `SHA256SUMS`（1,035 B）SHA-256 `2aef58c513c8a2e23bc16bbcf3b8b16e040df12baa9fd21b1dad24deb3f789f9` 与公开 API digest 一致；其 10 项载荷摘要逐项等于 Release asset digest（10/10）。

| 附件 | 字节 | 公开 API SHA-256 |
|---|---:|---|
| `JiejieBox-0.1.74-arm64-v8a.apk` | 42,280,012 | `b49b6825ef68467e134d8af0c7eb4729a7451c17c8ec095d76c1024c04fd7988` |
| `JiejieBox-0.1.74-x86_64.apk` | 44,694,887 | `ca0743f28a60f3e6647d6a3f448790eaeee58dc94c664c4de78b5aac01513356` |
| `Jiejiebox-v0.1.74-windows-x64.exe` | 128,935,344 | `88fe6f6a4a7879d0ac94bd8dc37ec2adc9c2129405e0a3665ea869af1b1b0ed4` |
| `JiejieBox-version-metadata.json` | 54 | `0e2131d5dd326a2f78feb20265ba1eabead4e2793a5bd88a78913f300710d103` |
| `jiejie-ios-selfsign-unsigned-0.1.74.ipa` | 52,756,618 | `78ab98f8a2ca72d6a2fb516dd70939d5e3fd0d486cb2415328708c5201abc290` |
| `jiejie-libbox-apple-0.1.74.tar.gz` | 78,059,154 | `ada3a59a2063c0a968bdff90550f20b3bb91b9db47e950424ee129c5d5995a65` |
| `jiejie-sing-box-android-arm64-v0.1.74.tar.gz` | 33,025,716 | `695303d322ad0e33b1eb9e11b7b0e847e54bd620caddac436c4a8b7690611bf1` |
| `jiejie-sing-box-linux-amd64-v0.1.74.tar.gz` | 31,666,748 | `d1554867441863cf4e99e0b34b6c121cebec6fd4dcc57d2839ff0cc4fa30fddc` |
| `jiejie-sing-box-macos-arm64-v0.1.74.tar.gz` | 33,500,845 | `c6dc0c9cbc3eae893c4ff6985af002e657d66da16c560c018eeba88722ec5166` |
| `jiejie-sing-box-windows-amd64-v0.1.74.tar.gz` | 31,932,901 | `4bd36dd58dd27e7af69b598996c14ebfe55cb98ddcb37cc10ed356165bb4b605` |
| `SHA256SUMS` | 1,035 | `2aef58c513c8a2e23bc16bbcf3b8b16e040df12baa9fd21b1dad24deb3f789f9` |

API 快照：`r174-public-release-api.json`、`r174-kernel-tag-api.json`；下载核验件：`r174-public-SHA256SUMS.txt`。

## Android 双 ABI 与 selector proof

- producer 为真实内核候选 `a1a338159ce964fce759f4a135be4d3aac33b4e4`：ARM64 run `53162749785`、x86_64 run `53162767623`，均 attempt1 success。下载的公开产物共 5 ZIP、4 AAR 与生产记录，bind `--fetch-evidence` 核对摘要及 AAR 版本 0.1.74。
- Android `main`=`8d7c4a436c8c44b83ecd64ba7e281024c5728a61`，父 `938054b025e166434254e3b9c2f31cc7629be193`（0.1.74/762 版本提交，父 `6de5533a…`）。`8d7c4a43` 只由官方 bind 更新 `libbox.lock.properties`，锁 SHA-256 `b45d38cb8c6b1799987b8bce6412397ca70ecf13f4a454a730af56f806240781`。最终 `release/android-libbox-binding.json` 绑定 producer `a1a33815…`、Android consumer `8d7c4a43…`，完整 `verify` 通过。
- selector proof 来自 push 触发的 binding run `53165925660` attempt1 success（候选 `2699ec9cc334…`），artifact `android-selector-proof-2699ec9cc334d24d20716be3488693c5806d5dbf`；`record-coverage --fetch-evidence` 验证后采纳。最终提交 `3e0868e…` 的 diff 仅该 `selector_proof`，发布锁与 gitlink 不变；最终 binding run `53167380969` 成功复用。未手工伪造 proof。

## 独立发布面

- **Satelite**：main `af8cde120673e67614973a01d4e55ab8e9081f70`，annotated tag `v0.1.74` 对象 `9ade0c6e1670cbc8992e672e3cec3bb5bf3a9e36` → 上述 main。版本 `0.1.74`、versionCode `84`、app_commit `af8cde12…`、coreCommit `3e0868e38c0d7d15572c78b4eb159a7083b5929e`。`Release APK` run `53174665517` attempt1 success；公开 https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.74 ，Release ID `506745026`，`publishedAt=2027-01-01T18:00:04Z`，非 draft/非 prerelease，5附件共 70,567,113 B：arm64-v8a 签名 APK 34,122,387 B `88ddd8a61895d1e67116b57be30461bdafd99d50c20fb5ddaee4ca917c352c4f`；x86_64 签名 APK 36,440,504 B `1021dccd1170004c72dbe2010253e24a1f5feda92d4b5fb87ef3519f1d59181d`；`SHA256SUMS.txt`、`build-info.json`、`apksigner-verify.txt`。下载后两个 APK 实际摘要与 build-info、SHA256SUMS、公开 API 全部一致；build-info 标明 `signature_state=signed-by-user`、version/code `0.1.74/84`、run `53174665517`；apksigner 对两包均 `Verifies`，APK Signature Scheme v2 true。
- **TestFlight，正式 Release 来源，platform=both**：preflight run `53174692124` attempt1 success（自托管 m1）；upload run `53175103469` attempt1 success（自托管 m2 `sign, export and upload`），build number `202701020145`、version `0.1.74`、kernel tag `v0.1.74`、kernel SHA `3e0868e…`。durable receipt `refs/heads/jjb-tf-receipt/v1/0.1.74-202701020145` 最终提交 `1185d2b604bdf50d8ace370c28e685d3ce01c5a5`：`ios.state=uploaded`（`uploaded_at=2027-01-01T17:52:22Z`）、`macos.state=uploaded`（`17:58:36Z`）；两平台 `upload_exit=0`、attempts=1、bundle `top.jiejie12131.jiejiebox`。`asc.state=not-checked`，工作流未回读 App Store Connect，不宣称 Apple processing 完成或测试组可安装。

## 恢复过程、未验边界与知识刷新

- 最初在版本提交 `a1a33815` 中同步提高 root Android pin，正式 `bind` 因旧 binding 的 consumer 仍是 `6de5533a…` 而拒绝。保留已完成且成功的 AAR producer，增加 `9e260020775ec14d303c56ec043318f691ff1b0b` 仅恢复旧 consumer 基线一致，随后 `bind --write --fetch-evidence` 产生 Android `8d7c4a43…` 和 root `353bd1fe…`；同步 ABI allowlist、pin-runs、候选基线并加正式 trailer 得 `2699ec9c…`。最终采纳真实 selector proof 得 `3e0868e…`。未改写旧公开 tag/Release，也未删除或重写 `release-approval/v0.1.73`。
- 首次 `release-prepare` 在较早 `2699ec9c…` 上运行时两门禁仍在跑，仅报 `pending-verification`，不是生产失败；最终 `3e0868e…` 的 pinned prepare 为 `ready/problems=[]`。最终 kernel production attempt1 全绿，没有借旧候选证据发布。
- 真机方面仍是 `BLOCKED_BY_ENVIRONMENT`：没有实际 iPhone 安装后长期运行、锁屏通知、系统 VPN 重连和旧数据升级的真机结果；上传成功/CI 编译成功不是这些验收。TestFlight 只有权威 durable receipt 的 uploaded；ASC processing/内部测试组可用性需人工在 App Store Connect 回读。
- 发布后知识已刷新：更新 `KNOWLEDGE/BASELINE.md`、`KNOWLEDGE/modules/ci-release.md`、`KNOWLEDGE/releases/v0.1.74.md`、版本索引、`KNOWLEDGE/README.md` 与根 README；`check-knowledge-facts.py`、`check-release-pages.py` 结果见最终交付。`Maintenance ledger` 生成索引问题不属于 release-approval 三项硬门禁，未宣称所有维护检查全绿。已公开 tag 和附件保持原值。


## 正文与机制回填

发布后按两版实际 tag 和 Apple 源码重写公开说明。逐仓统计及详细交错见[版本页](../../KNOWLEDGE/releases/v0.1.74.md)和[会话级内存熔断机制](../../KNOWLEDGE/modules/ios-memory-fuse-session-0174.md)。正式 tag、批准和附件身份保持原值。
