# RELEASE 0.1.75 Lite 交接与施工记录

## 决定与最终身份

- 用户最终决定：**精简档位永久保留，不再恢复 Full，不维护并行 Full/Lite 双档**。v0.1.75 Lite 是正式内核发布，
  不是一次构建后回退的临时档位。旧 v0.1.74 Tag/Release 均未移动。
- 最终候选 **`7429a6d373001d038a947d876d5542e4b0181757`**；`release/JIEJIE_VERSION=0.1.75`；
  最终 `release/source-lock.json` blob **`1e9d378301937c965944195da97f6cf292b4ef3c`**；tree 与 Release 回填见下文。
- 不可变批准：`release-approval/v0.1.75` annotated tag 对象 `533d67887ac8e5535afbaa2962b8e445361d2833`
  → `7429a6d373001d038a947d876d5542e4b0181757`；run `53271806672` attempt 1 success，
  `verdict=pass`、`approved_at=2027-01-02T08:24:10Z`、reviewer `Piggy-Cat-bit-shadow`。
  批准依据：本会话用户明确授权正式发布 v0.1.75 Lite 永久保留；不受信任的工作流不能自批。
- 完整改动清单、时间线、困难与取舍见[施工回溯](RELEASE-0.1.75-RETROSPECTIVE.md)；
  [v0.1.75 版本知识页](../../KNOWLEDGE/releases/v0.1.75.md)和
  [发布事实](../../KNOWLEDGE/modules/ci-release.md)单独记录知识与发布面。

## 最终候选精确 SHA 证据

所有均为 attempt 1，未借用被替换候选的绿色：

| 门禁 | run | 结论/要点 |
|---|---|---|
| Verify | `53268924964` | success；正常构建/契约/测试及 race 全部通过，含修订后根包 control race |
| Release contract verification | `53268969908` | success；工作流只读验证与发布工具回归 |
| Windows daemon tests | `53269011043` | success；含 Lite 参考预算 Windows 内存门禁 **17 pass / 0 failed / 0 skipped，234 records** |
| macOS native UoT contract | `53268962286` | success；FFI lifetime probe 在自托管 `jiejie-mac-air-m3`，Darwin unit/Naive UoT 在 `jiejie-mac-air-m2` |
| Release preparation（只读 pinned） | `53271636130` | success；`overall_state=ready`、`problems=[]`、strict pin coverage passed |
| Release approval | `53271806672` | success；verdict pass 已写入不可变 annotated tag |
| Kernel release | `53271918210` | 正式生产；最终结果与时间见下文 |
| Android libbox binding / Core ARM64 | `53261612736` / `53268924920` | 采用真实 producer 与 selector proof 的绑定链；前一 proof 覆盖最终树检查通过，后一为最终 SHA 触发 |

Windows 内存新参考预算在干净提交 `605877f08d…`、干净 detached 工作树捕获；最终 `budget.json` 由
`01bafefd37…` 提交。参考账本 `f282551c…333f0a`，manifest `db40b2dd…a4f8`；最终候选 CI 的 JSON 记录
`candidate=7429… dirty=false`、`baseline=605… dirty=false`，实际 Go1.27.5、memorystudy 使用 `DEFAULT_BUILD_TAGS_OTHERS + with_purego` 八项标签（不包含 Naive 出站）。

## Android：真实双 ABI 与消费锁

- 真实 AAR producer：内核 `1266fc11b195ef646400157755b7cb5eca199f3c`；ARM64 run `53258470196`、
  x86_64 run `53258533054`，均 attempt1 success。AAR/provenance/manifest 已下载核验，版本0.1.75、
  Go1.27.5、sing-ffi beta.8、NDK28.0.13004108，main/legacy 标签与最终移动端契约一致。
- ARM64 main/legacy 与 x86_64 main/legacy 四 AAR，锁 SHA256
  `7e6656039ecd0a2f8ea3a2d0839a8bc96cb7df2a892a6244af0f9742ffb2d75e`。
- `sing-box-for-android` `main`：版本提交 `ef6d07fa712555999c0b13178ed4310594fdca81`（0.1.75/763）
  → bind 生成的锁提交 `5a2c5354857e8ccd835426d7949b7a314c05e51b`。根仓绑定 `d1ff54e2dce59c8618b0ebe7c39c58060ed95730`；
  pin 观察/proof 采纳 `7a575f1b40…`/`506cb98176…`。真实 selector proof 来自 run `53261612736`。
- 最终树 `android-libbox-binding.py preflight --check-evidence`：`status=bound, proof=valid, problems=0`。

## 永久保留的档位与实际改动

- 标签/FFI 白名单、构建脚本、Apple/Android 产物 contract、CLI/boxdd 与能力验证脚本、CHANGELOG 和测试注释
  均改成 retained Lite。三个 CLI 标签文件、移动端 `sharedTags`、`experimental/libbox/ffi.json` 已提交；
  **未删除协议源码、未修改内核业务逻辑、未升级 `go.mod`/`go.sum`、未改 Go pin**。
- 保留：Hysteria/Hysteria2/TUIC、VLESS/Reality、XHTTP、Shadowsocks/SS2022、AnyTLS、MASQUE、Mieru、
  TUN/FakeIP、Naive、TrustTunnel uTLS/H2/H3 等及既有服务；有意不编入：WireGuard/AWG、Tailscale/DERP、
  OpenVPN、OpenConnect、IKEv2、SSTP、USBIP、DHCP DNS transport、ACME/CCM/OCM、Cloudflared 等。
  精确每目标标签、实际解析与边界见回溯。
- 最终文档提交还修正了四份根包 `_test.go` 中仍用已移除 WireGuard/OpenConnect 的夹具，换为真实保留的
  `masque-client`；旧候选 race 失败无 `WARNING: DATA RACE`，只是配置构造被“not included”拒绝。
  本地实际 Linux Lite tags：`go test .` 16.060s PASS；`go test -race -count=3 .` 51.748s 测试时间 PASS。
- 本地 Lite Linux smoke binary（不是公开附件）：53,182,624 B，SHA256
  `238a815848c021e0b2eb0e47fdf2758665e678cdb49e3f9be599af7ad051551b`；适配后的能力 smoke
  **68 passed / 0 failed**（保留正例 + 14 类移除配置负例）；依赖图822个 package 保存在本地 `evidence/`。
  脚本回归：release-artifacts345项、Apple beta publish111项、canonical source18项、Apple TF candidate
  **24 passed/0 failed**、sing-ffi/FFI/publish-candidate 等通过。WSL 无 `/proc/net/tls_stat` 的 kTLS
  子测试属环境阻塞，不记作通过；真实 Linux CI 证据见最终 run。

## 正式发布回读

- **正式公开**：https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.75 ，
  Release ID `507418397`，`name=v0.1.75 Lite`，`isDraft=false`、`isPrerelease=false`、
  `publishedAt=2027-01-02T08:57:08Z`。annotated tag `v0.1.75` 对象
  `9c4ffb2ba030b18a07e9e0585188ed908cf3b1b6` → 最终候选
  `7429a6d373001d038a947d876d5542e4b0181757`，tree `006af6aa20a1f1878108ddd7030f2172a004a424`，
  tagger `08:56:31Z`；远端 `refs/tags/v0.1.75` 与 `^{}` 和 API 回读一致。
- **正式运行**：`kernel-release` run `53271918210` attempt 1 **success**；freeze
  `08:24:45Z–08:25:23Z`、stage `08:51:00Z–08:56:00Z`、publish `08:56:03Z–08:57:12Z`。
  正式任务各构建/platform job 无失败（freeze/windows/linux/macos/sfa/desktop/android/apple 等均 success），
  stage 完成严格 pin/证据/附件门禁后 publish 才写 Release。
- **发布时标题与正文**：标题 `v0.1.75 Lite`；正文 UTF-8 **1,972 B / 1,070 字符**，SHA256
  `a8d3333b23411429408fb0a1d75a022b1eeff4a67c155f50ed03279150b52250`，与候选树
  `release-notes.py --version 0.1.75` 抽取结果逐字相同（非仅去换行比较）。
- **附件**：11 项，总 **384,946,646 B**。公开 API 回读已保存；实际下载 11/11，逐项大小和 SHA256
  与 API digest 一致，下载的 `SHA256SUMS`（1,035 B，自身 digest `a579c14e…5e9f`）中 10/10 载荷行
  也与实际文件一致。首次下载遇 GitHub TLS 瞬断，重试后最终 11 项完整，不以部分下载作通过。

| 公开附件 | 字节 | 公开 API SHA-256（实际下载已逐项一致） |
|---|---:|---|
| `jiejie-ios-selfsign-unsigned-0.1.75.ipa` | 45,736,784 | `af14a846834686abc29df59559a629e5efe187f0e761bc60d651ce83739048f9` |
| `jiejie-libbox-apple-0.1.75.tar.gz` | 62,210,110 | `e9d3500ea8233c07759e96b2d26631cdbf742b8523ab69ed6685cf4a5c8f190d` |
| `jiejie-sing-box-android-arm64-v0.1.75.tar.gz` | 24,894,332 | `caa4b7cd19f88575c45d9dcdf58933ff48c4f7bc3f3e0689479cf831122f15f3` |
| `jiejie-sing-box-linux-amd64-v0.1.75.tar.gz` | 19,418,487 | `d24efb0f493dbffe6c29bea95c0687e5abe465511419e9c792830ddb4c4e4c9e` |
| `jiejie-sing-box-macos-arm64-v0.1.75.tar.gz` | 22,167,076 | `f75fb920a376f7da70c79e047b2a0f076b6b3791284a78cc11e74e16887dec2c` |
| `jiejie-sing-box-windows-amd64-v0.1.75.tar.gz` | 19,308,873 | `bdb0df788ecede11f73770ef58e955ff10cb9ac9cb7703e5dbcc0d0404b6fd74` |
| `JiejieBox-0.1.75-arm64-v8a.apk` | 34,502,852 | `0b6e35eff01ad6f9a3b332a47285660660dec38a5a041d3c796eb65412d7620b` |
| `JiejieBox-0.1.75-x86_64.apk` | 36,238,515 | `affb6324188a875f1c861d0e410f17fc2dbd89dc55d7c6f6b9bd3a77e675b376` |
| `Jiejiebox-v0.1.75-windows-x64.exe` | 120,468,528 | `5d07795485d8f1d0e11d13e1d5d17e2ff0a85cb229c77121ea3242c698cffce3` |
| `JiejieBox-version-metadata.json` | 54 | `8a5124aa9e6f598479080c6e263f0e9118ddc4bf034a7ebed4ef01e01800ffe9` |
| `SHA256SUMS` | 1,035 | `a579c14e6fbd99c363c59bf6074ca87b4b05e75a6856d9cd169b41589ca35e9f` |

附件包含内核 Release 自己的 SFA 双 ABI APK、Windows x64 安装器、unsigned 自签兼容 IPA、Apple Libbox、
Android ARM64/Linux/macOS/Windows 内核包与 metadata。它们是 **v0.1.75 Lite kernel-release 资产**；
不是独立 Satelite 仓发布。原始 API 快照与实际下载校验件保存在本地
`evidence/lite-v0.1.75/public-release/`（未提交为版本库内容）。

## TestFlight 后续执行（用户要求启动后）

内核首次发布时未派发 TestFlight；用户随后要求启动。此节记录真实上传层结果，不改正式 Tag、附件或原始施工结论。

- **预检**：run `53277689854` attempt1 **success**，Release 来源、`v0.1.75`、`platform=both`、`mode=preflight`；
  授权作业成功，签名能力探针在自托管 Mac 成功。此次只探测，不上传。
- **正式成功身份**：构建号 **`202701021827`**，release 来源、内核 Tag `v0.1.75`、最终内核提交
  `7429a6d373001d038a947d876d5542e4b0181757`；run **`53285463592`** attempt1 completed/success
  （`2027-01-02T10:35:35Z–10:52:29Z`），authorize success，`TestFlight upload (both)` 在自托管
  **`jiejie-mac-air-m1`** 上成功（`10:36:17Z–10:52:29Z`）。
- **durable 回执**：`refs/heads/jjb-tf-receipt/v1/0.1.75-202701021827` 最终 head
  **`771076da33404fcfd797a8d703eb8f532f035d72`**（sequence 2；parent `8a016b20…` sequence 1，
  identity SHA256 `ad4d19c5…`）。seq1 于 `10:37:55Z` 记录 signing 前 `uploading` intent；seq2
  `reason="upload result: success"`、recorded `10:52:06Z`。两平台 bundle `top.jiejie12131.jiejiebox`：
  - **iOS**：`state=uploaded`、`uploaded_at=2027-01-02T10:45:16Z`、`upload_exit=0`、`attempts=1`；
  - **macOS**：`state=uploaded`、`uploaded_at=2027-01-02T10:51:51Z`、`upload_exit=0`、`attempts=1`。
  回执 `asc.state=not-checked`：**只证明签名/导出成功且 Apple transport 接受，不能写成 ASC processing
  完成、processed、internal-testing 或测试者可用**；这些仍需真实 App Store Connect 回读。
- **失败与恢复（保留历史，不伪写成功）**：
  1. 首次新构建 `202701021723`、run `53277947607` attempt1 failure（m3）。durable 分支
     `jjb-tf-receipt/v1/0.1.75-202701021723` 仍只有 seq1 head `7841e032…`，iOS/macOS 都 `uploading`。
     作业失败、日志 blob 不可读且无 post 回执；用户实际查询 App Store Connect **确认没有该构建**。
     未删除/移动旧账本，也未同号重传。
  2. 按恢复规则改用新构建 `202701021827`；run `53284566866` attempt1 failure（m1），但失败发生在
     签名/上传前：日志明确为下载公开 Apple Libbox 时 GitHub 返回 `unexpected EOF`，该 build 未创建
     receipt、没有上传；用户随后修复 Mac 网络。
  3. 同来源、同新构建 `202701021827` 再次派发 run `53285463592`，成功并写 seq1 intent→seq2 uploaded。
  公开资产 SHA256 `e9d3500e…190d` 本身已由实际下载核验；第二次失败属网络传输，不是资产损坏。
- **最终边界**：成功 run 的授权与 post 审计工件已保存于本地 `evidence/tf-v0.1.75/success-run53285463592/`；
  历史失败证据在 `evidence/tf-v0.1.75/`。上传成功不代表 TestFlight 处理完成或内部测试组可安装。

## 范围、未运行面与边界

- 正式范围是 JiejieBox 内核发布（含 kernel-release 自己负责/SFA 等发布附件，精确清单以公开 API 回读为准）。
  独立 Satelite 仓发布未执行；不能把 Release 中的 SFA 资产说成 Satelite APK。TestFlight 在用户后续要求后
  已按上节实际上传 iOS/macOS，当前只到 Apple transport 接受的 `uploaded` 层。
- 本地 WSL kTLS 限制、没有真实设备长时/真实网络连通性/耗电/所有客户端安装验收，是独立边界；
  CI 编译、真实 AAR 字节、运行时配置 smoke 和内存矩阵不是这些设备结论。
- 回溯页保留中间失败与纠正：版本占用、永久保留文案切换、Android bind 父链重做、自托管 Mac 离线回退、
  Windows 旧 Full 预算不兼容、根包 race 夹具与本地 WSL 限制。旧 SHA 或失败 run 没有被改写成通过或借给最终候选。

## 知识刷新

发布后只提交文档/知识：本交接、施工回溯、`KNOWLEDGE/releases/v0.1.75.md`、版本索引、
`KNOWLEDGE/modules/ci-release.md`、`KNOWLEDGE/BASELINE.md`、`KNOWLEDGE/README.md`、
`docs/BUILD-PROFILES.md` 与根 README。正式 Tag、Release、附件和已批准候选提交不改；
后续文档 HEAD 可领先正式 Tag，可复核差异。检查结果：`check-release-pages.py` PASS（64 个正式版本行、
64 个版本页，全部 tag 身份/顺序/链接一致）；`check-knowledge-facts.py` PASS（入口统一指向 0.1.75 目标）；
`git diff --check` 清洁。正式附件归档在公开 Release，回溯与知识提交不改其字节或 Tag。


## 发布后正文修订

[版本页](../../KNOWLEDGE/releases/v0.1.75.md)推进实际消费统计，新增[Lite 档位机制与包体 A/B 证据](../../KNOWLEDGE/modules/lite-build-profile-0175.md)。修订 Release 正文身份见[发布事实](../../KNOWLEDGE/modules/ci-release.md)，原 tag 与附件摘要保持原值。
