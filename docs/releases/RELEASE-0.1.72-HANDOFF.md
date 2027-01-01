# RELEASE 0.1.72 交接记录（内核、Satelite、TestFlight已完成回读）

> **状态：** 2027-01-01内核v0.1.72已正式公开：tag对象`946db7e9f52cceda710ab6bab166f0dd82f58da1`→J=`11d6651551bcd4554a140b91ee2008660f1638f6`，Release ID `506137779`，2027-01-01T04:51:24Z，11项资产。Satelite `v0.1.72`已公开5项签名产物；TestFlight正式来源build`202701010600`两平台已上传（`uploaded`），ASC仍`not-checked`，不预写processed或测试者可用。

## 0. 精确候选与当前门禁

- 本版正式发布身份（tag剥离）：**`11d6651551bcd4554a140b91ee2008660f1638f6`**（tree `818004404a5b8ef0d1057686996619e76fdd87d0`），root source-lock blob `f04bf25326db2de9160ef569ef6677bbf7f56c35`，`release_version=0.1.72`；发布后文档提交只前进testing，不移动tag。
- Codex固定thread：首次正式源码审核`CODEX-REVIEW-IOS-001-LAST.md`唯一阻断CAP rule-set fast path；之后`CODEX-REVIEW-IOS-002-LAST.md`实际签收的是**520c25f8**（Technical PASS + Publication PASS，仅testing），不是对J的独立精确SHA审核；`CODEX-CONSULT-004-LAST.md`对J的发布基础设施失败给**CONTINUE/RETRY**并确认旧eadd审批需正式归档退役。J的受保护正式审批是独立记录（b837…→J），三者不可混写。SPEC DEV-01/02仍`BLOCKED_BY_ENVIRONMENT`，不宣称16/16。
- **J exact-SHA gates**：Verify run `53082504512` attempt1 success；Release contract `53082504564` attempt1 success；native-macos `53082510804` attempt4 success（前3次GOPROXY证书失败未运行探针）；Android Core ARM64 `53082504485` success；Android libbox binding `53082504445` success；release-prepare `53082516163` success且`overall_state=ready`、`next_action=request-release-approval`、`changed.any=false`、strict pin coverage passed。
- J受保护审批：run `53085515362` completed/success；`refs/tags/release-approval/v0.1.72` annotated tag object `b837a450de21746f14032b127fc56d2040c22475` → J；Environment owner token正常审批，sandbox/权限未修改。
- 新正式内核run：**`53085622125`**（testing=J）attempt1因Apple runner下载Action超时失败，同run --failed attempt2恢复并completed/success；freeze/stage/publish均成功。旧eadd kernel run `53077910080`失败，未生成正式tag/Release。正式Release ID `506137779`/published `2027-01-01T04:51:24Z`/11附件/正文3354B SHA256 `5e23663d71b1eebbc0ea17f0b8456ee5eff9f151b7d3911999cd647ac5e84ac7`/SHA256SUMS 1035B digest `06897b…`已回读；完整资产摘要见`E\lead\integration\139-v0172-release-full.json`与SHA256SUMS本地复算。
- **Satelite已公开**：main `9b9d24376d7eee700659057c23fb9deee85563a1`（client 0.1.72/versionCode82/coreCommit J）；annotated tag `v0.1.72`对象`b44452232ca62781faa383ec4bca12e25757f589`→`9b9d2437…`；[satelite Release v0.1.72](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.72) ID `506151661`，2027-01-01T05:14:07Z公开，非draft/prerelease，5附件。Release APK run `53091107949` attempt1 success；`build-info.json`确认signed-by-user、coreCommit J、code82；arm64 APK 34,099,771B SHA256 `fc6c8f971100bc8a0f09548239f4e0ac1c76a211ede10f3998f5f3c47e83a6cb`, x86_64 36,416,608B `65d27ca70664fc5b58c62166c9af9e669fad4790bc22568c6c6f5af418b26ec7`与SHA256SUMS一致，apksigner两份均Verifies(v2 true)；证据`E\lead\integration\149-satelite-v0172-release.json`与下载的build-info/apksigner。未做真实Android设备安装/instrumentation。

## 0A. 11项公开附件与校验和（2027-01-01回读）

| 附件 | 字节 | GitHub API SHA256 digest（与下载的SHA256SUMS对照） |
|---|---:|---|
| `JiejieBox-0.1.72-arm64-v8a.apk` | 42,257,640 | `sha256:393043af30c57ad584e4b44fc52a2f79a04807e63feb56255973e178cfe20b06` |
| `JiejieBox-0.1.72-x86_64.apk` | 44,671,235 | `sha256:8225825bc736b3f478fb19c40b609d2ffa5b2ec39585988274d270a28e2dd9ee` |
| `JiejieBox-version-metadata.json` | 54 | `sha256:4ab87c25d76c180e3e806f072c48b4748d1f1d9d6094392e99a62398d49105eb` |
| `Jiejiebox-v0.1.72-windows-x64.exe` | 128,841,640 | `sha256:5429394305ca4714e513f9e26f1e77dd25ae616070ad254a69b040dd96954a44` |
| `SHA256SUMS` | 1,035 | `sha256:06897b08017640fb62789c89028da81ef0533b4b5364eb0fcb6c5069ad95076d` |
| `jiejie-ios-selfsign-unsigned-0.1.72.ipa` | 52,685,822 | `sha256:8e6ed51373a8da4ad397c3e9cfa7770658b692cc9ba3bd8b32d6fd5d2ffa71c6` |
| `jiejie-libbox-apple-0.1.72.tar.gz` | 78,007,638 | `sha256:5d6520b07f56a3ca9bde4d2acf09a65dc1fe9cc6bb525975a3c454077c4a30ee` |
| `jiejie-sing-box-android-arm64-v0.1.72.tar.gz` | 32,999,953 | `sha256:c909a583da760c1c19c6ce1c616c5d3800dbeff38f77b3c75ca979944b0dd92f` |
| `jiejie-sing-box-linux-amd64-v0.1.72.tar.gz` | 31,654,342 | `sha256:bef8cd62fa4bed06f62e5091ca61bcf702bf48ee85449d5a2a859439b951b675` |
| `jiejie-sing-box-macos-arm64-v0.1.72.tar.gz` | 33,483,952 | `sha256:fba4160b99b0ab5fee0eef5f1728af289d2cc1364119e195da9223e42f534c89` |
| `jiejie-sing-box-windows-amd64-v0.1.72.tar.gz` | 31,916,871 | `sha256:6d92b235a01bf7e0b665ecd4dbc58e1f8837120b8d19e891011ad98eef6ddcc7` |

以上均为`uploaded`；本地下载的`SHA256SUMS` (1035B, SHA256 `06897b08017640fb62789c89028da81ef0533b4b5364eb0fcb6c5069ad95076d`) 逐项摘要与API digest一致。公开正文3354B SHA256 `5e23663d71b1eebbc0ea17f0b8456ee5eff9f151b7d3911999cd647ac5e84ac7`。

## 1. CAP/FFI/路由证据摘要

- 普通非越狱iOS/tvOS capability=`Unsupported`不安装/调用不可用进程查询；macOS App Extension显式native fallback，System Extension/越狱保留platform；旧embedder默认历史Platform；setter完整int32校验。根修复链`a456a211→ffd0eeef→338e37d6→3657b5ab→88982908`，Apple最终`4b5800e697e5533d1a89268632174f0a9667e3da`经批准main FF；生产代码仅`Library/Network/ExtensionProvider.swift`声明/传递三态。
- 规则集进程需求从真实求值快照取得，修复Codex唯一产品阻断：`52470150a1`及`route/process_rule_set_snapshot_test.go`；生产入口真实RemoteRuleSet发布/移除窗口、旧流并发保持unproven、CIDR-only恢复bypass、诊断/预览一致；route全量473.310s PASS；独立复核CAP-FIX ACCEPT并在补delta后保持。
- 官方sing-ffi beta.8（`e06048b…`）同步dispatch局部autoreleasepool；Darwin A/B真实120k/480 dense阈值未放宽，历史0b0d峰值误计和eadd attempt1峰值波动失败均保留，由dense判别与后续成功证据说明。最终J native attempt4：beta8 deinit120000/120000、worker2000/2000、overall blocks slope+0.011655175/call、size+0.559339275B/call、dense peaks+0.001572657 blocks/call、+0.100650024B/call、coarse pass；beta7预期exit2。原始artifact：`E\verify\ffi-darwin\run-53082510804-attempt4`。
- 真实iPhone同配置长期对照、普通NE沙箱实机、签名安装/ASC未由Windows主机完成；真实Darwin host探针与Apple SDK CI构建是工程证据，不替代真机长期。

## 2. Android producer / 版本与绑定

- 官方双ABI真实producer at `e8b615a2179b38afc343cc20d6c5cd58ebcbdf9c`：ARM64 run `53063887123`、x86_64 run `53063926738`，attempt1；四main/legacy AAR、artifact ZIP摘要、manifest/provenance/lock经`bind`核对。
- 绑定C=`c64a3f494ca8985674f2de7e2971b02759e2dcfa`（lock-only on v0.1.71 client）先记录0.1.72 AAR；随后发现kernel-release SFA要求客户端`VERSION_NAME`同内核，故补**D=`2606f3de3049c3754c4b70fe01f401f2489fb079`**（仅`VERSION_CODE 759→760`、`VERSION_NAME 0.1.71→0.1.72`，lock字节不变），push Android main。D是binding生成的版本化consumer；AAR未重生产，同一producer真实验证后重绑；C已推main后D为下一commit。
- C 为锁文件绑定提交，D 为 C 的版本属性修改子提交，AAR及锁文件字节保持不变。根 `47b5f72cbe` 重绑到D，`31f56e5ff1`同步allowlist/pin-runs/BASELINE；根 `31f56e5ff1…` 的 workflow `53080939272` 成功重算covers并生成新 selector proof，**J=`11d6651551…` 采纳该证据**（binding on J也success）。最终 `release/android-libbox-binding.json` status bound、selector proof verified，原生payload仍同一 `e8b615a` 两run。
- 验证边界：真实CI producer/bind/ABI证据成立；Android instrumentation、真实设备、正式签名APK未由本主机验证；SFA signed APK仅在kernel-release流程内产出，最终资产待公开读回。

## 3. 依赖维护线 BR-01

最终24个用户自有依赖仓，**25条heads**：`cronet-go`保留`main`+`go`；其余每仓1条（sing-tun/sing-shadowsocks2/tailscale为`dev`；sing-mux/openconnect/ikev2/usbip/cloudflared/net为`maintenance`；其余为原规范线）。共删37条旧heads：所有非祖先tips均有archive tag指向原SHA；4条无新tag旧支由live GitHub compare确认是保留线祖先。root临时candidate branch、R3临时worktrees/local branches已清理，canonical primary testing clean、Apple canonical main/submodule对齐。保留release/approval/archive tags、receipts。证据：`E\br\BR-CLEANUP-FINAL.md`、`raw\live-inventory-after-retire.json`、`cleanup-retire-execution.json`、`cleanup-freeze-check.json`、`raw\worktree-cleanup.txt`。v0.1.72后端Android main从19c→D，Apple main a9b→4b58，仍维持每仓head数限制。

## 4. 失败与恢复历史（保留，不抹去）

- 旧eadd kernel-release `53077910080`失败：SFA `VERSION_NAME=0.1.71`≠内核0.1.72；Apple ios-selfsign下载artifact后缺manifest（同一artifact经gh下载实际有manifest.json 2051B/完整SHA与BuildInfo；构建job success；根据完整artifact内容与下载日志，疑似下载或解包环节异常，具体机制未确认）。未发布tag/Release。修复路线：补Android D→重绑→proof→J；新J上重新申请审批并启动kernel run `53085622125`。Codex consult004允许新批准候选正常重跑。
- **审批作废**：旧eadd未使用审批tag对象`1428ea8a003a641fc12818c8df197a35463ef776`→`eadd7b50…`完整归档到`refs/tags/archive/release-approval-v0.1.72-eadd7b50-1428ea8a`并读回；随后删除旧`release-approval/v0.1.72`。旧审批正文/run证据在`E\lead\integration\130-*`。新J审批独立、未用recovery绕过。
- J native `53082510804` attempts1–3（其中至少1/2/3有artifact）均在自托管Mac官方生成器前因`goproxy.cn`证书实际为`*.ctcdn.cn`失败，未执行探针；attempt3后用户修正Mac证书/网络，attempt4成功。attempt1–3 artifact保留（约2KB generator log）。eadd native `53073316515` attempt1真实峰值0.065768>0.05失败、attempt2 goproxy502、attempt3 success；同代码f89/520c曾成功。未放宽阈值/算法、未伪造对象析构。

## 5. 发布后回读与仍然待完成项

1. **内核已回读**：v0.1.72 tag对象`946db7e9…`→`11d6651551…`、Release ID506137779、publishedAt、正文/11附件SHA256与SHA256SUMS见§0/§0A；kernel run `53085622125` attempt2 success。
2. **Satelite已回读**：tag/客户端commit/versionName0.1.72/code82/coreCommit J、Release APK run53091107949 success、5项公开附件（双ABI signed APK、SHA256SUMS.txt、build-info.json、apksigner-verify.txt）；详情见§0。真实Android设备安装/instrumentation未验。
3. **TestFlight已回读（仅上传层）**：正式来源preflight run`53091153852` success。build`202701010530` run`53091303615` attempt1失败且receipt `c29f47e5…`停在seq1 uploading，失败历史保留。新build **`202701010600`** run **`53093067473`** attempt1 success；durable `jjb-tf-receipt/v1/0.1.72-202701010600` head **`2d0d8411d0677c8c8c76e6b962be74b1388afbaf`**，iOS uploaded_at `2027-01-01T05:27:09Z`、macOS `05:35:02Z`，均`state=uploaded`、`upload_exit=0`、bundle `top.jiejie12131.jiejiebox`、attempts1。**`asc.state=not-checked`；processing/processed/internal-testing/测试者可用未回读**。
4. **知识页已按公开事实入本地树并完成**：`KNOWLEDGE/releases/v0.1.72.md`（FILLED，ASC/DEV边界保留）、索引61版本页/59 FILLED+2 PARTIAL、`modules/ci-release.md`v0.1.72块、本交接、近期三份历史回填与缺口审计；`check-knowledge-facts.py`/`check-release-pages.py`/`git diff --check`通过。早期30版仅在缺口审计登记，不伪造原始交接；随后再读回BR heads（24仓25heads、主仓testing+合法receipt）。
5. 目标状态：DEV-01/02按真实环境继续`BLOCKED_BY_ENVIRONMENT`，诚实披露；只有整个原始16键完成后才更新Goal `complete`/结案。

## 6. 当前知识库缺口对账

只读GitHub Releases API（提交本稿前60正式，加入v0.1.72后61）与本地树：提交前60/60都有`KNOWLEDGE/releases/v*.md`，**0个漏版本页**；独立handoff文件27/60，缺33（30早期+近期v0.1.62/v0.1.66/v0.1.68）。本次已按现有正式版本页与Release API补齐近期3份历史回填记录及缺口审计；早期30版仅登记缺口与正式版本页链接，不编造原始交接。v0.1.72自身为新增第61个版本页（发布完整回读后FILLED，ASC/DEV边界保留）；三份补录保留其历史PARTIAL/FILLED状态，KB审核结论为PASS WITH CORRECTIONS且全部必改项已应用。
