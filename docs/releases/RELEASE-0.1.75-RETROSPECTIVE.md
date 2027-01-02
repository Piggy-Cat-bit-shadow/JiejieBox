# v0.1.75 Lite 施工回溯与保留说明

这份文档回答三个问题：**最后保留了什么、施工中实际改了什么、遇到了什么困难以及如何收口。**
它是 v0.1.75 内核发布的回溯记录；逐资产清单和发布事实以正式交接页为准。

## 1. 最终决定与范围

- 用户最终决定是“**精简构建就保留，不用回溯**”。因此 v0.1.75 Lite 的精简编译标签就是后续正式构建配置，
  不再恢复此前的 Full 标签，也不建立并行 Full/Lite 双档。代码中的历史 Full 协议实现没有被删除；
  它们不进入本版及后续 Lite 默认构建。
- 原定版本号 v0.1.74 已被此前正式 Release/Tag 占用。经用户授权改用 **v0.1.75 / Tag `v0.1.75`**；
  旧 Tag、Release、其提交与资产均未移动或重写。
- 首次交付范围是**内核 Release**，并为真实 Lite 构建更新 Android 消费锁/绑定证据。用户随后明确要求启动
  iOS/macOS TestFlight；最终两平台已上传，详细重试与 durable 回执见文末“TestFlight 后续执行”。独立
  Satelite APK 仍未执行，不把它声称为已发布。
- 最终候选和正式发布身份见文末“正式事实”。任何较早 SHA 的绿色记录都只属于该 SHA，不是最终发布的批准证据。

## 2. 永久保留的编译配置

三个 CLI 标签文件不再使用“one-off、发布后恢复”的语义：

| 目标 | 文件 | 保留的标签 |
|---|---|---|
| macOS CLI / Darwin headless | `release/DEFAULT_BUILD_TAGS` | `with_quic,with_utls,with_clash_api,with_naive_outbound,with_xhttp,with_trusttunnel,badlinkname,http2legacy` |
| Linux 及其他 CLI | `release/DEFAULT_BUILD_TAGS_OTHERS` | `with_quic,with_utls,with_clash_api,with_xhttp,with_trusttunnel,badlinkname,http2legacy` |
| Windows CLI | `release/DEFAULT_BUILD_TAGS_WINDOWS` | `with_quic,with_utls,with_clash_api,with_naive_outbound,with_purego,with_xhttp,with_trusttunnel,badlinkname,http2legacy` |

移动端公共标签（`cmd/internal/mobilebuildtags/tags.go` 的 `sharedTags` 与 `experimental/libbox/ffi.json`）为：

`with_quic,with_utls,with_naive_outbound,with_xhttp,with_trusttunnel,with_clash_api,badlinkname,tfogo_checklinkname0,grpcnotrace,http2legacy`

实际解析：android-main 11 项（公共集 + `with_low_memory`），android-legacy 10 项（去 naïve、
加 `with_low_memory`），Apple 公共 10 项，iOS/iOS simulator/tvOS/tvOS simulator 11 项（+ low memory）；
macOS 移动端为公共集，不加 low memory。Android 两个 flavor 的产物名仍是 `libbox.aar` 与
`libbox-legacy.aar`。

**保留的能力族**包括 Hysteria/Hysteria2/TUIC、VLESS/Reality、XHTTP、Shadowsocks/SS2022、AnyTLS、
MASQUE、Mieru、TUN/FakeIP，以及本 fork 的 TrustTunnel（uTLS、H2/H3）等。**有意从默认档位移除**：
WireGuard/AWG、Tailscale/DERP、OpenVPN、OpenConnect、IKEv2、SSTP、USBIP、DHCP DNS transport、
ACME/CCM/OCM、Cloudflared 等。验收以实际编译的标签契约、运行时正反例和依赖图为据；仅凭某个包名在
传递依赖图中出现，不能证明对应配置构造器已编译为可用能力（例如 `protocol/tailscale`、
`caddyserver/certmagic` 的传递出现已在记录中单列）。

## 3. 实际改了什么

### 3.1 版本、标签与能力契约

- `release/JIEJIE_VERSION`：`0.1.74 → 0.1.75`；`release/source-lock.json` 的 `release_version` 同步。
  源锁只另外改了 `clients/android` 消费 pin；20 条 Go 依赖 pin **未升级**，`go.mod`/`go.sum` 未改。
- `CHANGELOG.md`：新增 `[v0.1.75]` 的永久 Lite 说明、保留/移除能力、兼容边界、验收边界；
  `scripts/ci/release-notes.py --version 0.1.75` 可抽取。用户改为永久保留后，删掉了“一次性/发布后恢复 Full”
  的旧表述，改为“精简档位保留为正式配置，不切回 Full”。
- `release/DEFAULT_BUILD_TAGS*` 三文件、`cmd/internal/mobilebuildtags/tags.go`、
  `experimental/libbox/ffi.json`：按上表裁剪。
- `cmd/internal/build_libbox/{tag_golden_test.go,tag_policy_test.go,ffi_adapter_test.go}`：把各平台解析后的
  标签白名单、移除项与 FFI 契约测试改为最终 Lite 档位。`scripts/ci/libbox-ffi-contract.py` 与相关
  Apple/mobile 构建、发布前断言同步，防止工具仍要求已移除标签或把精简产物误判为错误。
- `scripts/ci/verify-full-capabilities.sh`（文件名保留，契约内容已适配）及
  `.github/workflows/server-linux-amd64.yml`、`.github/workflows/verify.yml`：正例检查保留能力；
  负例检查被移除配置在运行时因 `not included in this build` 被拒绝，并检查依赖图。workflow 不再要求
  本档位中不存在的端点，也不把仅传递出现的包误列为“已编译能力”。
- `scripts/ci/publish-kernel-candidate.sh`：版本 0.1.75 的 Release 标题为 **`v0.1.75 Lite`**，创建 draft 与
  所有回读都带该标题；新增回归断言。`scripts/ci/build-macos-client.sh`、`build-apple-libbox.sh`、
  `apple-libbox-artifact.sh`、`check-libbox-abi.sh` 与 `test-apple-*`、`test-release-artifacts.sh`、
  `test-sing-ffi-toolchain.sh` 同步了产物/标签/版本/绑定契约。

### 3.2 真实 Android 产物与消费锁

没有手工伪造 AAR、provenance 或 selector proof：

| 项 | 最终保留值 |
|---|---|
| Lite producer 源码 | `1266fc11b195ef646400157755b7cb5eca199f3c`（真实 AAR 仍出自该提交） |
| ARM64 producer run | `53258470196`，attempt 1，success；产出 main + legacy AAR、manifest、provenance、SHA256SUMS |
| x86_64 producer run | `53258533054`，attempt 1，success；产出 main + legacy AAR、records |
| AAR 锁 SHA256 | `7e6656039ecd0a2f8ea3a2d0839a8bc96cb7df2a892a6244af0f9742ffb2d75e` |
| Android 客户端仓 `main` | 版本提交 `ef6d07fa712555999c0b13178ed4310594fdca81` → 最终锁提交 `5a2c5354857e8ccd835426d7949b7a314c05e51b` |
| 客户端版本 | `VERSION_CODE=763`、`VERSION_NAME=0.1.75`、`GO_VERSION=go1.27.4` |
| 主仓绑定提交 | `d1ff54e2dce59c8618b0ebe7c39c58060ed95730`，gitlink 与 source-lock 指向 `5a2…` |
| 观察/覆盖 | pin 观察 `7a575f1b40`；真实 selector proof run `53261612736`，由工作流计算，随后 `record-coverage` 采纳 |

四个 AAR 的实际 provenance 记录版本 `0.1.75`、Go1.27.5、sing-ffi beta.8、NDK28.0.13004108，
Android main/legacy 与 Apple 的标签和上节一致。真实 producer 提交早于最终文档/测试提交是允许的：
bind 比较的是实际构建输入、AAR 字节摘要、运行身份和消费者锁，而不是要求 producer SHA == release SHA。

### 3.3 Windows 内存参考基线

`cmd/internal/memorystudy/testdata/budget.json` 从旧 Full 标签基线换成真实捕获的 **Windows amd64 Lite**
参考预算。捕获在仓库外干净的 detached 工作树 `C:\j605`（提交 `605877f08d…`）执行，使用 Go1.27.5 和实际
Windows memorystudy 实际标签为 `DEFAULT_BUILD_TAGS_OTHERS + with_purego`（八项，不含 Naive 出站）；`dirty=false`，3 次重复 × 6 个规格 = 18 个 run、234 条记录。

参考账本 SHA256 `f282551c5a99ba2a6522785dfd041ff88e235431a97fd8cd18b8bbaca5333f0a`，
manifest SHA256 `db40b2dddad4791b27dbbc9b00fbddfb24a11531d2e688005f8cd4dd1b06a4f8`。
预算文件记录 `provenance.kind=reference`、三次重复、fixture digests、源 SHA 及无脏工作树。
该提交（`01bafefd37…`）只替换预算 JSON；生产业务代码未改。

### 3.4 根包测试夹具

`box_static_validation_no_crash_test.go`、`box_static_validation_final_wire_test.go`、
`box_static_validation_consumer_demand_test.go`、`box_static_validation_ownership_parity_test.go`
原先在根包 `-race` 中用 WireGuard/OpenConnect endpoint 作为真实协议夹具。协议从 Lite 编译档位移除后，
测试期望它们 `Start` 就与产品档位冲突。最终仅改这四份 **`_test.go`**：使用仍保留的真实
`masque-client` endpoint（显式 TLS 配置、回环地址）验证同一套标签冲突、跨类型依赖图、DNS ownership、
消费者 demand 与端到端启动不 panic 的不变量，并删除不再属于本档位的 OpenVPN fixture。
没有改 `box.go`、adapter/manager、协议实现或任何生产逻辑。历史注释中保留“原缺陷在 WireGuard/OpenConnect
上测得”的来源说明，并注明当前执行夹具已换成保留的 MASQUE。

### 3.5 文档与知识

本回溯页、v0.1.75 正式交接、`KNOWLEDGE/releases/v0.1.75.md`、`KNOWLEDGE/modules/ci-release.md` 的发布事实、
`KNOWLEDGE/BASELINE.md`、README/索引以及 `docs/BUILD-PROFILES.md` 中“完整 Full registry/发布后恢复”
的过期陈述，在公开 Release 回读后按真实 Tag、资产、运行与边界更新。最终文档提交只改知识/回溯记录，
不修改构建标签、移动 Tag 或重写发布提交。

### 3.6 文件总表

相对施工前基线 `f6c5409613`，内核正式候选 `7429a6d373…` 涉及以下受跟踪改动（`clients/android`
是 gitlink；未跟踪的 `evidence/` 是本地留存证据，不进入发布提交）：

```text
.github/workflows/server-linux-amd64.yml
.github/workflows/verify.yml
CHANGELOG.md
KNOWLEDGE/BASELINE.md
box_static_validation_consumer_demand_test.go
box_static_validation_final_wire_test.go
box_static_validation_no_crash_test.go
box_static_validation_ownership_parity_test.go
clients/android
cmd/internal/build_libbox/ffi_adapter_test.go
cmd/internal/build_libbox/tag_golden_test.go
cmd/internal/build_libbox/tag_policy_test.go
cmd/internal/memorystudy/testdata/budget.json
cmd/internal/mobilebuildtags/tags.go
docs/fork/upstream-retirement-batch2.tsv
experimental/libbox/ffi.json
release/DEFAULT_BUILD_TAGS
release/DEFAULT_BUILD_TAGS_OTHERS
release/DEFAULT_BUILD_TAGS_WINDOWS
release/JIEJIE_VERSION
release/android-libbox-binding.json
release/pin-runs.json
release/source-lock.json
scripts/ci/apple-libbox-artifact.sh
scripts/ci/build-apple-libbox.sh
scripts/ci/build-macos-client.sh
scripts/ci/check-libbox-abi.sh
scripts/ci/libbox-ffi-contract.py
scripts/ci/publish-kernel-candidate.sh
scripts/ci/test-apple-beta-publish.sh
scripts/ci/test-apple-canonical-source.sh
scripts/ci/test-apple-tf-candidate.sh
scripts/ci/test-release-artifacts.sh
scripts/ci/test-sing-ffi-toolchain.sh
scripts/ci/verify-full-capabilities.sh
```

发布后的回溯/交接/知识文档另列于该文档提交。

## 4. 关键施工时间线（2027-01-02）

| 阶段 | 提交/运行 | 结果与说明 |
|---|---|---|
| 冻结前基线 | `f6c5409613` | 之前 v0.1.74 已发布；从这里开始本轮改动 |
| 首次 Lite 准备 | `1266fc11b1` | 版本 0.1.75、标签/契约/构建工具适配；成为 Android 真实 AAR producer |
| ARM64/x86_64 真实 AAR | runs `53258470196` / `53258533054` | 都 attempt 1 success；工件保存在 `evidence/lite-v0.1.75/aar/` |
| Android 版本准备 | client `ef6d07f` | v0.1.75/763；先推客户端 main |
| 绑定/观察/proof | root `d1ff54e2dc`、`7a575f1b40`、`506cb98176` | 客户端锁 `5a2…`；真实 selector proof `53261612736`；构建证据被固定 |
| 用户决定永久保留 | `605877f08d` | 只改永久 Lite 说明/注释；旧 SHA 证据全部作废，重新取证 |
| Windows 内存基线 | `01bafefd37` | 以干净 `605…` 捕获的新参考预算；真实 Windows CI17/17；旧 SHA 证据不再作为最终证据 |
| 根包 race 夹具修复 | **`7429a6d373001d038a947d876d5542e4b0181757`** | 最终候选；仅四份 `_test.go` 换成保留 MASQUE；重新触发全部最终证据 |

上表强调一条纪律：**证据跟精确 SHA 走**。每次冻结文本、预算或测试修订都会形成新 SHA，旧 SHA 的
绿色/失败 run 僅作施工记录，不借给最终候选。

## 5. 遇到的困难、根因与处理

### 5.1 版本已被占用

v0.1.74 的 Tag/Release 已正式存在且禁止移动。没有覆盖旧 Tag；经用户明确授权把本轮新版本设为
0.1.75，客户端版本码 763，Release 标题加 `Lite`。v0.1.74 原身份完整保留。

### 5.2 “一次性、发布后恢复”改成永久保留

最初按“一次编译，发布后恢复 Full”准备了文字和证据。用户改为永久保留后，继续使用旧文案或旧 SHA
就会发布与实际配置相反的说明。于是提交 `605…` 把 CHANGELOG、测试注释、构建/发布脚本注释中的
one-off/temporary/restore 表述改成 retained Lite；之后所有审批证据都以新 SHA 重算。

### 5.3 Android bind 的 consumer 父链

第一次本地 bind 用了旧 consumer `8d7…`，生成的客户端锁会漏掉已推的 v0.1.75/763 版本提交。
该绑定提交只存在本地、**从未推送**；发现后把根仓 reset 回绑定前基线、恢复客户端 `ef6d07f`，
再以它为父重做 bind。最终客户端历史是 `8d7… → ef6… → 5a2…`，根仓绑定 `d1ff…` 明确消费 `5a2…`；
随后未推送的错误提交和中间 `bfa0f67` 不再被任何最终记录引用。`android-libbox-binding.py preflight
--check-evidence` 对最终树返回 `status=bound, proof=valid, problems=0`。

### 5.4 自托管 Mac 离线与托管机排队

第一次派发 `native-macos.yml` 时三台 `jiejie-mac-air-m1/m2/m3` 都为 offline；selector 按设计退回
`macos-latest`，随后用户指出托管机基本不可用。该次运行被取消，**不算通过**。用户把自托管 Mac 上线后，
`apple-runner.sh` 选择成功；最终候选的 run `53268962286` 真实 API 记录显示 FFI Darwin 探针在
`jiejie-mac-air-m3`，macOS unit/Naive UoT 套件在 `jiejie-mac-air-m2`，标签均为
`self-hosted,jiejie-apple`，两个 job 都 success。
仅使用最终候选的 run 作审批证据；此前候选的 run 被替换，不借用。

### 5.5 Windows 内存预算因标签变化拒绝比较

旧 `testdata/budget.json` 是 Full Windows 标签下捕获的。Lite 候选运行真实门禁时，工具先报
`incompatible build tags: …`，而不是内存回归；这是有意的门禁保护。没有删规则、放宽阈值或伪造
通过报告。最终做法是在真正干净、与候选生产代码相同的源码树中重新捕获参考预算和 manifest，
把真实预算文件提交到候选，再让 Windows CI 在最终 SHA 上对候选重新执行完整矩阵。

捕获时还发现：在含未跟踪证据的普通工作树中运行会把 `source_dirty=true`，样本不能作为干净参考；
该次捕获被弃用。最终使用仓库外短路径 detached worktree，确认 `git status` 为空、`dirty=false` 后才
接纳结果。最终 Windows run 的判定为 **17 pass / 0 failed / 0 skipped，234 records，go1.27.5**。

### 5.6 控制通道 race 门禁暴露的是已移除夹具

旧候选 `605…` 的 Verify run `53265639131` 被取消；`01b…` 的 run `53266835369` 在
`race checks / race on the control channel` 报根包测试失败。逐条日志核对是
`WireGuard is not included in this build` / `OpenConnect is not included in this build`，
**没有 `WARNING: DATA RACE`**。根因是四个通用回归测试仍用被 Lite 排除的协议作为 endpoint 夹具。
没有重新把这些标签塞回产品 profile，也没有跳过失败；只把测试夹具换成实际保留的 `masque-client`，
保留同样断言并让真正 `git diff --name-only` 仅四个测试文件。实际 Linux Lite 标签本地结果：
`go test .` PASS（16.060s）；`go test -race -count=3 .` PASS（测试时长51.748s，墙钟约104.7s）。
最终候选的 Verify 必须重新完整跑完；本地结果仅用于定位和回归确认，不替代 CI。

### 5.7 本地 WSL 环境边界

WSL 本地没有可用的 `/proc/net/tls_stat` kTLS 环境能力；`scripts/ci/test-low-memory.sh` 的其余包通过，
唯一失败是该环境限制，记为 **BLOCKED_BY_ENVIRONMENT**，不写成代码通过。Linux CI 的真实运行和
最终候选门禁另行记录。一次本地 WSL 标签读取曾因 Windows-CRLF/命令引号处理不当出现假的 QUIC 缺标签
失败；改用仓库内 LF 脚本后核对实际 `tags=` 输出，实际 Linux Lite 标签的正常与 race 根包均通过；
该假失败没有进入候选，也不作为代码回归结论。最终验收以 Linux CI 与明确的本地结果为准。

## 6. 验收证据索引（本地留存与远端回读）

| 类别 | 结果 / 证据 |
|---|---|
| Lite Linux 本地构建 | `scripts/ci/build-server.sh`；版本0.1.75；53,182,624 B；SHA256 `238a815848c021e0b2eb0e47fdf2758665e678cdb49e3f9be599af7ad051551b`（本地验证产物，**不是**发布附件） |
| 能力契约 | 本地适配后 `verify-full-capabilities.sh`：**68 passed, 0 failed**；保留能力正例与14类移除配置负例；记录在 `evidence/lite-v0.1.75/` |
| Lite 依赖图 | `go list -deps` 实际 Linux Lite 图保存822个 package；用于核对保留/缺席，传递依赖不被误当成已编译能力 |
| 标签/FFI 单测 | 实际 Lite tags 下 `cmd/internal/{mobilebuildtags,applebuildtags,appletags,build_libbox,build_boxdd}` PASS；全包仅编译检查通过 |
| 脚本回归 | sing-ffi toolchain、FFI contract、publish candidate、apple beta publish111项、canonical source18项、apple TF candidate **24 passed / 0 failed**、release artifacts345项等已运行；日志在本地证据目录 |
| 根包回归 | 最终测试修订后 Linux Lite tags：`go test .` PASS；`go test -race -count=3 .` PASS，无 DATA RACE |
| Windows 内存门禁 | 最终 SHA run `53269011043` success；`memory-budget-ledger` 的 gate JSON：17 pass / 0 failed / 0 skipped，234 records，candidate `7429…` dirty=false，baseline `605…` dirty=false；工件存 `evidence/lite-v0.1.75/windows-final-742/` |
| Android | 双 ABI 真实 producer runs、锁 SHA、客户端/根仓绑定与 selector proof 见 §3.2；最终树 `preflight --check-evidence`：bound、proof valid、0 problems |
| 最终 CI 与 Release | 见下文正式事实；以精确 SHA 的最终 run 和公开 API 回读为准 |

## 7. 正式事实（发布后回读）

- **正式公开 Release**：https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.75 ，
  Release ID `507418397`，名称 **`v0.1.75 Lite`**，`isDraft=false`、`isPrerelease=false`、
  `publishedAt=2027-01-02T08:57:08Z`；11 项附件，总 **384,946,646 B**。
- **正式 Tag / 最终提交**：annotated tag `v0.1.75` 对象 `9c4ffb2ba030b18a07e9e0585188ed908cf3b1b6`
  → `7429a6d373001d038a947d876d5542e4b0181757`，tree `006af6aa20a1f1878108ddd7030f2172a004a424`。
  远端普通 tag ref 与 peeled ref、GitHub API 三者一致。正式 source-lock blob 仍是
  `1e9d378301937c965944195da97f6cf292b4ef3c`；v0.1.74 原 Tag/Release 没动。
- **审批**：`release-approval/v0.1.75` annotated tag 对象 `533d67887ac8e5535afbaa2962b8e445361d2833`
  → `7429a6d373…`；run `53271806672` success，`verdict=pass`、`approved_at=2027-01-02T08:24:10Z`。
  本会话用户明确授权发布永久 v0.1.75 Lite；受保护 environment 的 reviewer 为该用户账号，批准记录写入不可变 tag。
- **最终精确 SHA 门禁**（均 attempt1 success）：Verify `53268924964`（含最终通过 control race）、
  Release contract `53268969908`、Windows daemon tests `53269011043`（17/0/0、234 records）、
  macOS native `53268962286`（真实 m2/m3，均 success）。只读 pinned release-prepare `53271636130`：
  `overall_state=ready`、`problems=[]`、strict pin coverage passed。没有被替换候选的旧绿被借给最终批准。
- **正式运行**：`kernel-release` run `53271918210` attempt1 **success**；freeze
  `2027-01-02T16:24:45+08` 即 `08:24:45Z–08:25:23Z`、stage `08:51:00Z–08:56:00Z`、
  publish `08:56:03Z–08:57:12Z`（UTC）。Release 标题正确为 `v0.1.75 Lite`；正文 1,972 UTF-8 B /
  1,070 字符，SHA256 `a8d3333b23411429408fb0a1d75a022b1eeff4a67c155f50ed03279150b52250`，
  与候选树抽取的已审 notes 完全相同。11 项公开附件实际全部下载，大小/SHA256 与 API digest 11/11 一致，
  `SHA256SUMS` 10/10 载荷行一致（逐项表与证据见[正式交接](RELEASE-0.1.75-HANDOFF.md)）。
- **发布面边界**：独立 Satelite 仓 APK **未执行**；正式 Release 自带的 SFA 双 ABI
  APK、Windows 安装器、unsigned 自签兼容 IPA、Apple Libbox 和四平台内核包是 kernel-release 附件。
  首次内核发布时未派发 TestFlight，用户随后要求启动后的实际上传记录见下节。CI、真实 AAR、配置 smoke
  和内存矩阵不等于真机/长期网络/耗电/所有客户端验收。
- **回溯文档保留**：本页与[正式交接](RELEASE-0.1.75-HANDOFF.md)在公开回读后提交；它们只属于发布后知识/文档，
  不改已发布 Tag、已批准候选、附件、构建标签或历史失败记录。知识页、基线、索引与 README 指向同一正式事实。

### 保留与维护结论

最终正式保留的是 **v0.1.75 Lite 的标签集合、移动端公共标签、FFI 标签、对应能力断言、真实 AAR 消费链、
Windows Lite 内存参考预算和公开发布产物**。不恢复 Full，不维护双档；移除的协议源码仍留在树中，
但后续默认构建不再承诺其可用。若未来要重新启用某个被移除能力，应作为新的产品决定显式修改标签、
能力契约、测试夹具与相应基线，不能把本版悄悄改回 Full。


发布后补充的[逐项包体对比与低内存 A/B 证据](../../KNOWLEDGE/modules/lite-build-profile-0175.md)按两个正式版本的 API 附件记录核算，旧 Full/low-memory 对照与本版 Lite 产物大小分开解释。

## 8. TestFlight 后续执行：试错、恢复与真实回读

用户在内核发布后明确要求为 `v0.1.75` 启动 TestFlight。随后使用仓库 `apple-testflight.yml` 的正式
`source=release`、`kernel_tag=v0.1.75`、`confirm_tag=v0.1.75`、`platform=both`，没有改用候选来源，
没有改公开 Tag/附件/批准。

1. **预检成功**：run `53277689854` attempt1 success；authorize 校验批准、公开 Release/tag、资产与最新
   exact-SHA 证据通过；签名能力探针在自托管 Mac 成功。预检只证明签名环境，不归档/不上传。
2. **第一次上传失败（build `202701021723`）**：run `53277947607` attempt1 failure（m3）。durable
   `jjb-tf-receipt/v1/0.1.75-202701021723` 只有 seq1 `7841e032…`（`uploading` intent，两平台
   `uploading`，`asc=not-checked`）。签验步骤失败且 GitHub job log/blob 与 post 工件不可读；没有成功回执。
   用户实际查询 App Store Connect **确认没有该构建**。该历史账本保留、不移动/删除/同号重传。
3. **新 build 第一次失败（`202701021827`，run `53284566866`）**：用户确认旧 build 未被接收后，才按恢复规则
   换新号。授权成功但签名脚本下载公开 `jiejie-libbox-apple-0.1.75.tar.gz` 时 GitHub 返回
   `unexpected EOF`，在签名前失败，未为该 build 写 receipt、无上传。Mac 网络随后由用户调整。
4. **同新 build 重试成功（run `53285463592`）**：使用相同已发布来源、tag、平台和新构建号
   `202701021827`。run attempt1 completed/success，authorize success，m1 上两平台签名/导出/上传成功。
   durable 分支 `jjb-tf-receipt/v1/0.1.75-202701021827`：seq1 commit `8a016b20…` 在签名前写入
   `uploading` intent；seq2 commit `771076da…` 写入 `upload result: success`，identity SHA256
   `ad4d19c5…`。iOS uploaded_at `2027-01-02T10:45:16Z`，macOS `10:51:51Z`；均 `upload_exit=0`、
   attempts1、bundle `top.jiejie12131.jiejiebox`。

**严格边界**：durable 的 `uploaded` 只表示 `xcodebuild -exportArchive`/Apple transport 接受；workflow
不查 App Store Connect，`asc.state=not-checked`。因此本记录不声称 processing 完成、内部测试组可用或
测试者可安装，需另取真实 ASC 状态。失败的旧 build `202701021723` 仍是不可变 `uploading` 历史，成功
的是显式新 build `202701021827`；这条区别不得在交接中省略。
