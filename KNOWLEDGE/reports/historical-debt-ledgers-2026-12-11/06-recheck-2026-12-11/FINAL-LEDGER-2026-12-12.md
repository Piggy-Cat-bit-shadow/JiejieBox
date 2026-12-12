# 历史债务最终台账 — 施工窗口 2026-12-12

- 起点：`FINAL-LEDGER-2026-12-11`（176 条复核内 + 77 条 12-07 原已闭 = 253）
- 本页：施工窗口按计划书 §12.1 替换的**当前口径**。旧 12-11 复核文件保留为历史入口，不覆盖原始证据。
- 候选：内核分支 `debt/historical-debt-closeout`（自 `testing` 切出，**尚未合并回去**；2026-12-12 最终 tip 见 `05-入口` 同级的 `01-执行状态-STATUS.md`），Apple 客户端 pin `b56aaf78`、Android 客户端 pin `12ba0aef`、发布 pin 未前移
- 读回：`git rev-parse HEAD` 与 `git rev-parse HEAD:<本文件>` 的当前值记在交付入口 `01-执行状态-STATUS.md`（那张表由脚本从仓库状态生成，不会与本页脱节）。本页只保证**内容**与结论一致
- 结论（R48 裁定回填后）：176 条复核内 **112 CLOSED / 15 WAIVED_NO_HOST / 23 BLOCKED_BY_INTEGRATION / 1 VERIFY / 5 OPEN / 0 DECIDE / 17 DEFERRED_0.1.62 / 3 OTHER_WINDOW**；加 77 条 12-07 原已闭 = **189/253**。
  （R11 关掉 `AP01`、`OB12`、`A13`、`C04` 四项；**R26 关掉 `RT07`**、**R29 关掉 `MH07`**、**R37 关掉 `DS05`**、**R38 关掉 `A10`/`AP10`**、**R40 关掉 `PW08`**；`T02`、`T06`、`T08`、`C01`、`NEW-E-05` 仍 OPEN，逐条见 §「R11 裁定回填」与 §「R25 本机判据补测」。）
（R5 曾把 `L06` 退回 VERIFY、`OB12` 退回 OPEN；`L06` 已按 R6 补齐真实端点 busy 格并重新 CLOSED；`OB12` 由 **R11 裁定关闭**，历史 owner 席位照实保留。剩下五项 OPEN 是 `T02`、`T06`、`T08`、`C01`、`NEW-E-05`，理由逐条见 §OPEN。）

## 与 12-11 口径的差异（第一窗口的七条）

R11 之后另有四条变化（`AP01`、`OB12`、`A13`、`C04` 关闭），见 §「R11 裁定回填」；本表保留第一窗口原文。

| key | 12-11 | 现在 | 依据 |
| --- | --- | --- | --- |
| `g5-apple/AP07` | VERIFY | **CLOSED** | 三套 Swift 套件在 Mac 上真跑：screen-state 49/0、subscription-usage 66 执行 5 跳过 0 失败、quota-caption 10/0，exit 全 0；run 48832251341 |
| `g4-llx/L06` | VERIFY | **CLOSED**（R6 指出的 busy 格已补） | 覆盖范围按 R6 的要求写准：**每协议四条真实端点断言** —— 初始 keep、空闲暂停收到 suspend、**busy 暂停收不到 suspend**（R6 指出的缺格，现已补 `TestTheRealEndpointsKeepACarryingTunnelThroughAPause`）、唤醒恢复；端点用各自真实构造函数装配（真实 `NewNetworkManager` 上下文、不拨号），装饰器记录后**委派**给真实实现。外加共享层 15 格与五类型 conformance。证据 `evidence/g4-llx/L06-real-endpoints.log` |
| `g7-eg/NEW-G-02` | OPEN | **CLOSED** | `_superseded` tombstone 在位；`check-round1-audit.py` 只把该路径列进「允许变更」白名单、不读真值；audit PASS |
| `g3-dm/D09` | OPEN | **CLOSED** | naiveproxy 源修订进独立账 `release/cronet-source-revisions.txt`；`cronet-provenance.txt` 仍是 5 条归档（门禁形状不变）；audit PASS |
| `g7-eg/NEW-E-02` | OPEN | **CLOSED** | `check-pin-runs.py --verify-tips` 做 `git ls-remote` 回读；负例（旧记录）判 FAIL、修正后只剩「无覆盖 run」一条 |
| `g7-eg/G08` | OPEN | **CLOSED** | 4 条过期 observed_tip 刷新为当前远端 tip（pin 不动）；当前 `release/pin-runs.json` 回读 **11/13 identical、2 条 behind（cronet-go、sing-box-for-desktop）** |
| `g13-obct/OB12` | OPEN | **OPEN**（R5 退回） | 实现与三向测试被接受为 API 5 按操作设闸的技术证据；但未核到 daemon owner 的原裁决记录，关闭前需补该证据链接 |

`g9-stqmh/MH03` **没有**变成 CLOSED，而是拆项：`MH03-FakeIP` 已闭（反例 + 红对照 + 整包 31 例绿），
`MH03-AppleUI` 仍是 VERIFY（需 macOS），整行仍按 VERIFY 计。VERIFY 从 5 降到 3 的原因是 `AP07` 与 `L06` 各由 VERIFY 转 CLOSED（5−2=3），与 MH03 的拆项无关。

## BLOCKED_BY_INTEGRATION（23）— 根因已修，逐条判定待构建证据

23 条共同根因是客户端 pin 缺 `underAppStore()`，使 Apple 构建停在
`ExtensionPlatformInterface.swift:13: type 'ExtensionPlatformInterface' does not conform to protocol
'LibboxPlatformInterfaceProtocol'`。该根因本轮已修并进候选：

- 客户端 `2a965a1`（cherry-pick）+ `50778a5`（SELFSIGN 豁免）+ `b56aaf78`（套件 locale 修正）
- 内核 `9319ff171`（启动期拒绝 + 两层测试）
- pin 链 `b93ce27d6`（gitlink / source-lock / VERIFIED_APPLE_SHA / 知识库四处 + pin-runs 观测）

**但这不等于 23 条可以写成 CLOSED**。按计划书 §A6：

- 纯 CI 行 `A10`/`AP10` 要 Debug+Release 双配置 ABI probe；`AP08-T` 要 tvOS 构建**并运行**。
- MIXED 行要「代码/构建半 + 设备半按六件套豁免」才能半豁免关闭。
- DEVICE 行缺真机仍按六件套 WAIVED_NO_HOST，不能算 PASS。

23 条 key：`U16`、`RT09`、`RS08`、`CT03`、`CT05`、`CT06`、`A01`、`A02`、`A03`、`A06`、`A07`、`A08`、
`A09`、`A10`、`A11`、`A12`、`AP03`、`AP04`、`AP10`、`AP08-T`、`E13`、`S10`、`S22`。

**下一动作**：在 macOS 构建 run 绿之后，按每条的 acceptance 逐条给出「构建已过 / 行为已证 / 仍需设备」，
纯 CI 行随构建关闭，设备行转六件套。这一步是逐条 judgement，不能用一个 run 号代替 23 条结论。

### 2026-12-12 01:25 更新：构建已绿，逐条判定已做，**仍然 0/23 CLOSED**

macOS-only 构建**通过**：run 48829664798 与 48832251341（`f41472c02`）各产出
`jiejiebox-macos-arm64-0.1.60-f41472c02-unsigned.dmg` ~97 MB + `jiejiebox-libbox-…` ~75.7 MB；
**run 48835784789（`838cd475f`）在 pin 本身上也通过**——该 commit 的 `release/source-lock.json` 已 pin
`b56aaf78`，所以构建、pin 与证据是同一个候选，并同时作为 `check-pin-runs` 的覆盖 run（门禁转 PASS）。
这证明 23 条的共同根因（客户端缺 `underAppStore` 导致 `ExtensionPlatformInterface.swift:13` 协议一致性失败）已消失。

逐条判定后，23 条的 acceptance 分别要求：18 条真机/Instruments/越狱/tvOS 运行、3 条 Apple UI 消费面截图、
2 条 Debug+Release 双配置 ABI probe。**构建绿不覆盖任何一条的真实断言**，所以一条都没有写成 CLOSED。
本轮新增的单元/CI 半边证据：

- `RS08`：`go test ./dns/ -run TestOptimisticRefresh` 5/5 PASS（设备半：唤醒首查 RTT 记录）
- `CT03`：`go test ./daemon -run '<三例>'` 3/3 PASS（缺 gRPC/boxdd/libbox/Apple UI 四个消费面）
- `A11`：macOS 上 `run-screen-state-tests.sh` 49/0 exit 0（缺真机锁屏→解锁）
- `A10`/`AP10`：前置已具备（run 48832251341 产出 `Libbox.xcframework`），缺「双配置 `apple-abi-probe.sh` 各一次」
- `RT09`：`./protocol/masque/... ./route/...` 全绿，但 acceptance 要的「H3 判决被清 + fake client 计数=1」代际断言未独立复核

逐行表见 `C:\Deepseek\.tmp\debt-verify\evidence\apple\A5-A6-build-and-23-rows.md`。


## VERIFY（2）

| key | 原因 | 下一动作 |
| --- | --- | --- |
| `g12-rspw/PW08` | **R40 裁定 CLOSED**。①Go 侧收敛表 9 种顺序（含模拟器实际投递的`关屏→转后台→回前台→开屏→trim`）；②客户端在**跨越进核心的那一刻**留证：`trim.callback`（系统送到）/`trim.invoke`（原等级交给 libbox）/`trim.return`（成功），带 pid 与单调时钟；③Android 16 x86_64 模拟器实测：`trim_level_before=0` 时 `RUNNING_LOW` 注入 `rc=0`，客户端收到 10 并原值投递；④**debug 构建限定**（`BuildConfig.DEBUG`，release 折叠掉），复跑入口为 `scripts/ci/pw08-android-order.sh` | 设备实测顺序与投递成功均在原始 logcat 中 | 无（trim 为 **shell 注入**，非系统内存压力；APK 为 x86_64 debug，未重建核心、未改发布 pin） | **CLOSED**（R40） |
| `g9-stqmh/MH03` | **R48 裁定：按可追溯的 FakeIP 判据关闭**。原始台账的可追溯要求是三条 FakeIP 行为——写盘中途退出后重启、旧地址不被当成新地址、活动缓存删除的复验——这三条已由 FakeIP 半的证据覆盖（反例 + 红对照 + 31 例绿）。R47 曾把"Apple UI 面"当作一条已定义的 GUI 验收，R48 明确撤回：后续记录只留下 UI 备注，没有对应的行为/入口/断言。Swift 套件在 Mac 上跑过（`49009271083`：49/66/10 例 0 失败）作为附注保留，不是本项判据 | **CLOSED**（R48）；屏幕状态与 `reconcile` 去重属另一条验证线 |
| `g15-h/NEW-H-03` | 缺 ≥2 网卡 Linux 宿主；只有源码锚点 | 六件套已登记；宿主出现后跑 wire witness。**未**用 WSL 顶替（合成网卡证明不了真机线序） |

（`g5-apple/AP07` 与 `g4-llx/L06` 已从这里转 CLOSED：`L06` 的真实端点差额由 `route/reference_on_demand_real_test.go` 补上，`AP07` 由三套 Swift 套件在 Mac 上真跑通过。）

## OPEN（5）

| key | 现在为什么还 OPEN | 下一动作 |
| --- | --- | --- |
| `g1-tu/T02` | 读错误退避已在隔离候选实现（`b4192ba`）：fd poller 的 tun 在退避期间摘出 poll 集、Windows 改为读暂停；引擎不再 `sleep`。**本轮做了消费侧验证**：内核用 `alt.mod` 指向 fork `dev`（`fddf7d9`，比 pin 前 14 个提交）**build 通过**，`./protocol/tun/`、`./common/dialer/` 通过，fork 整包在 WSL root 下 475.9s 通过。**未做且现在不能做**：pin 前移——elevated Windows 原生跑 fork 整包时 `TestGoKernelPacketBatchIdle` **单跑三次三败**（`32 pooled buffers retained`，native I/O 仍在发生），前移会把该 Windows 行为发出去 | 先在 fork 修 Windows 的空闲释放，再用 `.github/workflows/sing-tun-crossverify.yml` 复验三平台后前移 pin |
| `g1-tu/T06` | 隔离验证通过（正超时等待不再逐次建/停 timer）。**本轮拿到 Darwin 实跑**：`sing-tun-crossverify` 的 `darwin-targeted` job（self-hosted macOS）在 fork `fddf7d9` 上跑 T06 的五个用例——`TestGoEngineParkDoesNotCreateOrStopTheDeviceTimer`、`TestGoEngineCloseIsNotHeldUpByAParkedDeadline`、`TestGoEngineReadRetryParksInsteadOfSleeping`、`TestMemoryIOArmWaitDeadlineRearmsOnlyWhenTheInstantChanges`、`TestMemoryIOWaitReturnsAtTheArmedDeadline`，**5/5 PASS**（run `49014699611`，1.28s）；Linux 侧整包在 WSL root 下 475.9s 通过。**未做**：pin 前移（与 T02 同一 Windows 阻塞） | pin 前移待 T02 的 Windows 空闲释放修复；Darwin 差额已清 | 
| `g1-tu/T08` | **隔离功能通过**：真实 TCP 输出驱动声明 offload 的假设备，实测 86 帧中 18 帧多段、最大 14542 字节；零聚合在能跑的宿主上已判失败。**本轮**：功能在 `fddf7d9` 上经 WSL root 整包复验通过。**未做**：真机 CPU/吞吐收益（需手机）、pin 前移（与 T02 同一 Windows 阻塞） | 真机基线 |
| `g6-cam/C01` | **R46：12 项全部有结论，阶段交接**。`R01`–`R10` 执行断言已验（含本轮重跑的 kotlin accessor probe 333/0/3、`.github` 树两坐标、`Application`→libbox 三项预设值、`gomobile`+`gobind` 同源自 v0.1.12）；**`R11` PASS（AOSP Android 16 模拟器）**：等级 10 原值送达 + 档位策略矩阵（`UI_HIDDEN` 忽略、critical 未授权降级）；**`R12` CLOSED（R46）**：设备侧半关闭流经隧道，`half-closed flows: 3 observed … stopped 3, pending 0`，`3 == 0 + 3`，同批 `skipped_for_tls_rewrite=3` 证明确实走 copy 路径 | **只剩 R11 的 OEM 逐档投递**（真机） |
| `g7-eg/NEW-E-05` | 严格路径已绑真实待合并对象（`--premerge`）、改写残留与承载有 7c/7d/7e、落地走"一个 SHA：创建→门禁→推送→远端读回"；**未做**：真实 PR 事件由远端触发一遍 | 下一次真实同步合并时观察 |

`AP01` 与 `OB12` 已由 R11 裁定关闭，不再是 OPEN——原表把"待 owner 签字"当成 OPEN 的理由，而 R11 明确授权由 Codex 技术裁定，故转 CLOSED 并保留历史 owner 席位。

### C01 的当前口径（PAUSED 已是历史）

`PAUSED` 是 12-11 的状态，**12-12 已解除**。当前口径按 R11 的裁定：

- **正式口径 = 12 项（`R01`–`R12`）**：10 项执行断言 + 2 项设备断言。`X1` 移出 Android 计数；旧「8 份文档 → 10 项」
  映射**不存在**，写法固定为「已由 R11 替代，原映射未找到」。
- 主项**仍 OPEN**，理由不是缺口径，而是 **`R11`/`R12` 两项设备断言 `NOT_RUN`**（需要能跑候选 APK 的设备/模拟器）。
- 重建表与纠偏：`evidence/c01/C01-10items-rebuilt.md`（R10-E 回填：文档纠偏四处、证据回填四项）。

**关于那条零命中证据**：`g6-cam-C01-android-10item-doc.log` 的 `exit=1 hits=0` 来自对 `337641b` 的搜索，
而那棵树上**根本没有 `docs/` 目录**——所以它证明的是「搜错了树」，不是「表不存在」。台账已撤掉用它支撑
计数的用法；它只作为「曾经这样找过」的记录保留。

**为什么不是「凑出 10 项」**：旧口径要求 8 份文档对 10 项，实测该输入不存在（12-07 总账 C01 行的
`evidence` 列是 5 个**代码**锚点；`docs/fork` 下与 Android 债务相关的文档只有 4 份）。R11 已裁定改用
12 项可溯源口径，本项不再需要虚构映射。

## DECIDE（0）

`A13`（pin 真值源）与 `C04`（桌面范围）已由 **R11 裁定关闭**：A13 定为「`main` 选候选、`source-lock` 冻结 SHA
用于正式验证与重跑」；C04 定为「本轮正式桌面产物限定 Windows x64 安装器，其余平台另立验收」
（`docs/fork/desktop-scope-2026-12-12.md`）。两项的历史论证原文保留在 R11 之前的版本里，结论以 R11 为准。

## WAIVED_NO_HOST（20）

与 12-11 一致，未变。逐行六件套见 `KNOWLEDGE/reports/historical-debt-ledgers-2026-12-11/03-gaps/`。

## DEFERRED_0.1.62（17）/ OTHER_WINDOW（3）

未变。`Q01` 解冻后补 30min quic-go soak；`E02/E03/E04` 由另一窗口负责。

## CLOSED（105）

12-11 已有的 95 条（key 列表见同目录 `delta-2026-12-11.md`，本页不重复搬运）：

`g1-tu/U06`、`g1-tu/U10`、`g10-fpv/F01`、`g10-fpv/F08`、`g10-fpv/F09`、`g10-fpv/NEW-PV-01`、
`g11-dsrt/DS06`、`g11-dsrt/DS08`、`g11-dsrt/RT02`、`g12-rspw/PW01`、`g12-rspw/PW02`、`g12-rspw/PW03`、
`g12-rspw/PW04`、`g12-rspw/PW05`、`g12-rspw/PW07`、`g12-rspw/NEW-PW-01`、`g12-rspw/NEW-PW-02`、
`g13-obct/OB01`、`g13-obct/OB02`、`g13-obct/OB04`、`g13-obct/OB05`、`g13-obct/OB06`、`g13-obct/OB07`、
`g13-obct/OB08`、`g13-obct/OB09`、`g13-obct/OB10`、`g13-obct/OB11`、`g13-obct/CT01`、`g14-dp/DP01`、
`g14-dp/DP02`、`g14-dp/DP03`、`g14-dp/DP04`、`g14-dp/DP05`、`g14-dp/DP06`、`g14-dp/DP12`、
`g14-dp/NEW-DP-02`、`g14-dp/NEW-DP-03`、`g15-h/H20`、`g2-p/P03`、`g2-p/P06`、`g2-p/NEW-P-02`、
`g2-p/NEW-P-03`、`g2-p/NEW-P-04`、`g3-dm/D05`、`g3-dm/M01`、`g3-dm/M03`、`g3-dm/M04`、`g3-dm/M11`、
`g3-dm/M13`、`g3-dm/M15`、`g3-dm/M16`、`g4-llx/LX04`、`g4-llx/LX09`、`g4-llx/LX10`、`g4-llx/LX13`、
`g4-llx/NEW-L-03`、`g4-llx/NEW-L-04`、`g5-apple/A04`、`g5-apple/A05`、`g5-apple/AP02`、`g5-apple/AP06`、
`g5-apple/AP09`、`g6-cam/C02`、`g6-cam/C07`、`g6-cam/C08`、`g6-cam/AM06`、`g6-cam/AM07`、`g6-cam/AM09`、
`g6-cam/NEW-C-01`、`g6-cam/NEW-AM-01`、`g7-eg/E05`、`g7-eg/E08`、`g7-eg/E09`、`g7-eg/E16`、`g7-eg/G02`、
`g7-eg/NEW-E-03`、`g7-eg/NEW-E-04`、`g8-s/S04`、`g8-s/S15`、`g8-s/S18`、`g8-s/S20`、`g8-s/NEW-S-02`、
`g9-stqmh/ST02`、`g9-stqmh/ST03`、`g9-stqmh/ST04`、`g9-stqmh/ST05`、`g9-stqmh/Q02`、`g9-stqmh/Q05`、
`g9-stqmh/MH01`、`g9-stqmh/NEW-Q-01`、`g9-stqmh/NEW-Q-02`、`g11-dsrt/NEW-DS-02-R1`、
`g13-obct/NEW-CT-03`、`g4-llx/NEW-LX-03`、`g4-llx/NEW-LX-04`

本轮新增 6 条（证据见下一节）。原列的 `OB12` 按 R5 结论退回 OPEN，不在本节：

| key | 命令 | 退出码 | 证据路径 | 复核人 |
| --- | --- | --- | --- | --- |
| `g4-llx/L06` | `go test -tags $TAGS ./route/ -run 'TestTheRealEndpointsAcceptWhatTheManagerSends|TestTheRealEndpointsKeepACarryingTunnelThroughAPause|TestTheOnDemandSuspendMatrix|TestEveryOnDemandKindIsOneOfTheFiveConformers'` | 0 | `evidence/g4-llx/L06-real-endpoints.log` | R6 已复核三例，busy 格为补后待复审 |
| `g5-apple/AP07` | `./scripts/ci/apple-unit-tests.sh`（run 48832251341 job macos） | 0 | `evidence/apple/AP07/AP07-three-suites.md` | 待 Codex |
| `g7-eg/NEW-G-02` | `python scripts/ci/check-round1-audit.py` | 0 | 本页 §与 12-11 差异 | 待 Codex |
| `g3-dm/D09` | `git -C cronet-go ls-tree 956013155a1e naiveproxy` + audit | 0 | `release/cronet-source-revisions.txt` | 待 Codex |
| `g7-eg/NEW-E-02` | `python scripts/ci/check-pin-runs.py --verify-tips` | 0（修正后） | 本页 §与 12-11 差异 + 负例见施工记录 | 待 Codex |
| `g7-eg/G08` | 同上（回读 13 行） | 0 | 同上 | 待 Codex |

> 「待 Codex」= 本窗口实现了这些条，但按计划书 §10.3，复核人必须是未实现该条的独立复核者。
> 在 Codex 复核落盘前，这 7 条的证据齐全但**签署未完成**。

## 已研究过的否定结论（必须保留，避免下个窗口重试）

1. **Apple A+ 的 B/C 方案都不成立**：B「把 `UnderAppStore` 改成可选接口 + 类型断言」对 gomobile 绑定的
   Swift/Kotlin 客户端无效——绑定会为每个接口生成一个代理类型，从 `PlatformInterface` 值上做类型断言看不到
   客户端额外加的一致性（`experimental/libbox/platform.go` 的 `TunFailureReporter` 注释记录了同一条理由）。
   C「从 `PlatformInterface` 移除 `UnderAppStore`」会破坏内核已经要求的 ABI。唯一可行路线是客户端补实现（已做）。
2. **AP07 此前不是「假绿」**：`set -euo pipefail` + `exec swift test` 能正确传播构建失败。真正缺的是**入口**——
   三套脚本没有任何 workflow 引用。第一次真跑就抓出一个真实缺陷（locale 相关断言）。
3. **C01 的 10/10 表不能从现有材料重建**：见上节四条实测。
4. **L06 的「整包绿」不等于 15 格**：整包绿证明包能跑，证明不了 5 协议 × 3 状态每一格都收到期望判定。
5. **D09 不能靠「加第 6 行」**：`cronet-provenance.txt` 是门禁输入，行形状是「每归档一条」；加 gitlink 行会让
   `verify-cronet-provenance.sh` 失败。源修订必须走独立账。
6. **NEW-E-05 的默认输入此前指向一个从不存在的文件**：接受默认值的调度者会拿到「ledger not found」。
7. **T02/T06/T08 现在不能动**：改 sing-tun 并 re-pin 会让本轮 Apple 候选的构建证据全部失效。

## 证据入口

| 路径 | 内容 |
| --- | --- |
| `C:\Deepseek\.tmp\debt-verify\construction\STATUS.md` | 执行状态、授权与操作记录、工具链现场 |
| `C:\Deepseek\.tmp\debt-verify\evidence\apple\` | A1 / A2 / A3 / AP07 证据 |
| `C:\Deepseek\.tmp\debt-verify\evidence\g4-llx\L06-matrix.log` | 15 格逐格输出 |
| `C:\Deepseek\.tmp\debt-verify\evidence\g9-stqmh\MH03-fakeip.log` | FakeIP 反例 + 红对照 + 整包 |
| `C:\Deepseek\.tmp\debt-verify\evidence\WAIVED-six-piece-2026-12-12.md` | 六件套与阻塞记录（PW08 / NEW-H-03 / T02-T08 / C01 / NEW-E-05 / A13-C04） |


## R5 复核结论与回填（2026-12-12 01:55）

原请求 `R5-DEBT-CLOSEOUT-20261212`（桥接 id `e459b943-a905-4242-a045-23f51f9b614b`）。
原目标 Codex 聊天 `01a2569a-…` 处于 `notLoaded`；当前 Codex 聊天 `01a24e98-a9e1-7613-bd88-23278b83d39a`
按原编号接管定向复核，记录在
[`R5-复审接管与口径-2026-12-12.md`](../../../../../../.codex-collab/R5-复审接管与口径-2026-12-12.md)，
回传任务 `tmxj9ujaxjazedm`。**本窗口已收到并回填。**

| R5 口径 | 落点 |
| --- | --- |
| L06：共享层矩阵接受，真实端点保留 VERIFY | 本页差异表与 VERIFY 表，L06 退回 VERIFY |
| A4/A5-1：接受同 pin 集 macOS 构建证据，登记准确构建提交与适用范围 | 构建提交 `838cd475f`（run `48835784789`）；当前候选 `9f5ee83dd` 上 `Verify` run `48838373150` 亦为 success |
| MH03：按计划允许拆项，整行保持 VERIFY | 本页 MH03 行与差异表不变（FakeIP 子项 + AppleUI 单列） |
| OB12：实现可作技术证据，但关闭前补 owner 原决定链接 | 本页 OPEN 表，OB12 退回 OPEN |
| AP07：接受测试入口/已执行用例/负对照；五条 gated 用例另登记为验证差额 | 本页 AP07 行 + 下方「AP07 验证差额」 |

### AP07 验证差额（R5 要求单列）

`CoreTests.UAGatedPanelTests` 的 5 条用例由 `HAKO_UA_PROBE_URL` 显式 gate，本轮未跑。它们是：

`testProbeCapturesTheHeaderWithoutDownloadingTheBody`、`testProbeIsGrantedTheHeaderTheBodyIdentityIsDenied`、
`testProbeRequestAsksIntermediariesToRevalidate`、`testRepeatedProbesKeepCapturingDespiteACacheablePanelResponse`、
`testTheBodyRequestStillReadsTheWholeConfiguration`。

恢复条件：提供一个合用且有授权的订阅测试端点，设置 `HAKO_UA_PROBE_URL` 后重跑
`./scripts/ci/apple-unit-tests.sh`；届时 `subscription-usage` 的 executed 从 66 升到 71、skipped 归 0。

### 独立评审（DSH）

`dsh_collab_review` 任务 `tmxj9thcbxrnzmt` 已提交（wait 超时，仍在跑）。其结果作为**独立评审证据**并入本页；
该任务与 R5 的 Codex 定向复核是两条不同来源，结论冲突时以能给出命令+退出码的一侧为准。

### R6：R5 之后的增量复核

R5 的结论只覆盖到内核 `838cd475f` / 阶段包 `12a29ba84`。之后本窗口又做了 Android 生产者重建与整链搬迁、
retirement 索引再生、L06 差额分析，因此另开了一条**只审增量**的请求：

- 请求键 `R6-ANDROID-PRODUCER-20261212`，id `ee2c6f2a-2a6e-4599-9fd1-f74c1e9fa3a1`，状态 `queued`
- 候选 `JiejieBox@4bc5cdfb2` + `sing-box-for-apple@b56aaf78` + `sing-box-for-android@12ba0aef`
- 请它判定三处：「编译进 AAR 即过期」的路径集合是否够严；consumer 这一跳顺带四个上游 sync 是否可接受；
  `consumer.lock_sha256` 是否该由工具生成而不是手工维护

**桥接口径提醒**：`R5-DEBT-CLOSEOUT-20261212` 在 relay 里永远是 `queued`，因为原目标聊天 `notLoaded`、
Codex 走接管通道回复。下个窗口按请求键先查
[`R5-复审接管与口径-2026-12-12.md`](../../../../../../.codex-collab/R5-复审接管与口径-2026-12-12.md)，
不要重发。


## Android producer 刷新（2026-12-12，R5 §12 的红门处置）

`testing@9f5ee83dd` 的 `Android libbox binding` 失败，原因不是摘要抄错，而是**冻结生产者过期**：
`3cae8edf` 落后候选 121 提交，而 `experimental/libbox/command_client.go`（OB12）与
`protocol/tun/inbound.go`（A2）都编译进 AAR，旧生产者的字节不含这两处修复。

重建生产者并一次搬完整条链（细节与逐值证据见
`C:\Deepseek\.tmp\debt-verify\evidence\android-producer-refresh-2026-12-12.md`）：

| ABI | run | `libbox.aar` | `libbox-legacy.aar` |
| --- | --- | --- | --- |
| android/arm64 | 48838373089 | `8b828145…` | `50719647…` |
| android/x86_64 | 48841704604 | `aebbd089…` | `7fc70f39…` |

| 位置 | 新值 |
| --- | --- |
| `sing-box-for-android:main` / `clients/android` gitlink | `12ba0aef8cc3473ec52c139bd2cb8e148a02c20a` |
| `release/source-lock.json` / `VERIFIED_ANDROID_SHA` | 同上 |
| `release/android-libbox-binding.json` | producer `9f5ee83dd`，含 x86_64 additional producer 与两个 build-input 摘要 |
| `release/pin-runs.json` | android 观测行 `pin=tip=12ba0aef`；新增覆盖 run `48843878922`（AAR 构建）与 `48843879039`（binding 验证） |

云端定向验收：`Android libbox binding` `48843879039` **success**（整链、第二 ABI、lock 交叉核对全过）、
`Release contract verification` `48843878829` success。
最终候选 `8d4e42195` 上的 `Verify`（`workflow_dispatch`，run `48850125506`）**success**，即在云端确认
「frozen pins 由已执行 run 承载」一步转绿；覆盖 run 为 `48843878922`（AAR 构建）与 `48843879039`（binding 验证）。

### 写进台账的教训

**任何编译进 AAR 的改动都会让 Android producer 过期。** 判据不是「binding 摘要有没有变」，而是
`git diff <producer>..HEAD -- experimental/libbox common adapter route protocol` 是否非空；非空即需重建生产者、
重刷 `libbox.lock.properties`、移动 `clients/android` gitlink 与四处 pin。只改 `release/*.json` 无法绕过：
摘要的作用正是拒绝这种绕过。

### 同时修掉的维护门

`Maintenance ledger` 在 `4c9b9ad4f` 因 `docs/fork/upstream-retirement-batch2.tsv` 索引未随新增测试文件再生而失败
（两行 regression-surface 计数 91→93、364→366）；已用 `upstream-retirement-batch2.py --write` 再生，
`ecc56fc66` 上该门 **success**。


### L06 按 R6 的三次纠正（写清楚，避免第四次的同样往返）

R6 独立复跑了真实端点、共享层 15 格、五类型一致性，三项都通过，但指出**真实端点用例只覆盖了初始 keep、
空闲暂停、唤醒**，而「busy 暂停仍保活」只在共享层模型里覆盖。于是：

1. 上一版台账写「真实端点已补三态」——**夸大**，R6 要求改为准确覆盖范围；
2. 补上 `TestTheRealEndpointsKeepACarryingTunnelThroughAPause`，五个真实端点各一格：流量在身时暂停，
   管理器**不再下发**任何 verdict（`keep` 未变即提前返回），并已 armed 复查期限；
3. 补后五格全绿，覆盖范围现在准确表述为「每协议四条真实端点断言 + 共享层 15 格 + conformance」。

另记 R6 对 Android 那批的三条建议（都不影响通过结论）：生产者失效判据应从「目录 diff」改为「与冻结生产者
记录比对真实构建输入」，且现有选择器**不含** `.github/workflows/android-core-x86_64.yml`（本批无差异，
但后续改该流程时要单独校验并补负对照）；四个 sync 作为 pin 前移的实际范围单独留证，只有确需保留旧客户端
行为时才做 lock-only 候选；`consumer.lock_sha256` 应改为派生生成（当前值已被 R6 独立复算一致）。

## 2026-12-12 第二窗口：六件收口（续作任务书 §2）

本窗口按 `JiejieBox-收口续作任务书-2026-12-12.md` 施工，R9 §8 的口径修正优先。
**发布 pin 未动**（`release/source-lock.json`、`release/android-libbox-binding.json` 的 commit/run、
两个客户端 gitlink 全部保持 `b5693be7c` 时的值），所以 Apple `48835784789` 与
Android `48838373089`/`48841704604` 的证据不作废。

### 状态变化（只有这几项，别的一律不动）

| key | 12-12 第一窗口 | 现在 | 依据 |
| --- | --- | --- | --- |
| `g1-tu/T06` | OPEN | **OPEN**（隔离候选已验，待集成） | `feat/t06-memory-timer@6d6eba5`：判据=Start 后恰好 1 个 deadline timer、24 次 park 里创建 0/停止 0；红→绿同一命令；Windows 21/21、Linux 21/21 |
| `g1-tu/T02` | OPEN | **OPEN**（隔离候选已验，待集成） | 同一候选：退避期间 parked 采样由 0/554 转正；`Close()` 由 778.8ms 转正；退避序列逐项不变 |
| `g1-tu/T08` | OPEN | **OPEN**（本机判据成立，收益外阻） | 同一候选：能力/前缀/分段计数 7 例正反对照 + 4 条复核回归；offload 的 CPU/吞吐与 TCP 每帧段数未测 |
| `g6-cam/C01` | OPEN（PAUSED） | **OPEN**（口径已定，缺设备断言） | R11 批准 12 项为正式口径；`evidence/c01/C01-10items-rebuilt.md`：10 项执行可溯源 + `R11`/`R12` 两项 `NOT_RUN`（需设备）+ 1 个非 Android 锚点；8 份文档 0/8、10 个旧编号 0/10 |
| `g7-eg/NEW-E-05` | OPEN | 见下节 | 冻结 range `fcb5e9cd7e..d23e153a33`（90 个非 merge 提交）+ guard 增强 + 五条对照 |
| `g16-…/Q01` | DEFERRED_0.1.62 | 见下节 | 32 分钟 quic-go soak（`5dcec28705e3`，loopback） |

**这三项为什么仍是 OPEN**：本窗口只完成"隔离验证"，把 `feat/t06-memory-timer` 前移成消费 pin
属集成动作；前移时要按影响重建 Android 生产者、复核 Apple/Android 覆盖证据（R8 第 6 条）。
按 R9 §8 第 4 条，隔离验证、正式消费集成、真机验收、owner 签字分别记账。

### R6 两条 Android 防错（本窗口实施）

| 建议 | 实施 | 判据与证据 |
| --- | --- | --- |
| 生产者失效判据改为"与冻结生产者记录比对真实构建输入" | `scripts/ci/android-libbox-binding.py` 的构建输入选择改为**两份 ABI 组合流程都算输入**（arm64 + x86_64）；摘要重算为 `7aa1849c…`，在生产者 `9f5ee83dd` 与当前候选上**相同**（2825 项） | 负对照 `scripts/ci/test-android-binding-inputs.py` 7/7 PASS；对旧选择器实测 `is_build_input('.github/workflows/android-core-x86_64.yml')=False`（红） |
| `consumer.lock_sha256` 改派生生成 | 新增 `scripts/ci/derive-consumer-lock.py`：从冻结 consumer 提交的锁文件**原始字节**派生 | 复现记录值 `facf1829…`（exit 0）；负对照换 consumer 提交 → 派生出不同值 |

**仍未实施**：第三条建议里的"端到端摘要契约变更"（改摘要契约需成套迁移），以及把 `--write` 接入
现有的绑定更新入口（本窗口只提供生成器与判据）。

### NEW-E-05 —— 冻结 range 台账 + PR 入口 + 五条对照

- **冻结对象**：F0 `fcb5e9cd7eff1c0db45843c2e446783df2f7683e`（上一轮真实 sync `c97ae25b6` 吸收的上游 tip）、
  U0 `d23e153a336c860df9c918ee823b22ce1f94bc38`（当前 `upstream/testing` tip）。区间内
  **90 个非 merge 提交**，逐提交一行。
- **一个决定形态的发现**：U0 已经是候选 tip 的祖先 —— 2026-12-11 的 `1dcd7f5eb`
  （"record … as an ancestor (**tree unchanged**)"）把它塞进来的；而 F0 甚至不是 U0 的祖先（上游改写过分支）。
  所以"祖先齐了"与"树里有"完全脱钩，这正是本条要堵的口子。
- **树级判据**：把上游提交的 diff **反向套到第一父树的 tree object**（临时索引 + 只物化本补丁涉及的路径），
  patch-id 只用来定位对应提交。guard 新增 gate 3a/3b/7/8，并修掉 gate 4 在"第一父已含 U0"时的误拒。
- **台账**：`docs/fork/DISPOSITION-fcb5e9cd7e..d23e153a33.md` —— `MATCHED-H` 24
  （STILL-PRESENT 13 + REWRITTEN-EQUIVALENT 11）、`RE-LANDED-PARTIAL` 41、`DEFERRED-PIN-CHAIN` 8、
  `MATCHED-R` 3、`UNVERIFIED` 14，合计 90；两个 LOST 分类均为 0。
- **入口**：`.github/workflows/upstream-merge-guard.yml` 从"只有 dispatch"补成
  **PR 预检（`--audit-only`，合成预期合并提交）+ 正式合并（完整 guard）**两条真入口，
  并把 range 与 U0 跟台账的 frozen-objects 段交叉校验。
- **真跑出的退出码**：`--check` 0（三个 revision）；guard 单测 0（25 checks）；`--audit-only` 正对照 0；
  正式 guard 跑**真实 merge** `1dcd7f5eb` 0；五条负对照各 1（缺台账 / pending 行 / 错 range /
  历史有对应但当前树已撤回 / 分类填错）；workflow YAML 解析 0。
- **负对照 4 用真实历史**：`git log -S` 证明 `6d43364f9b` 的 go.mod 行由 `4ebc00414e` 引入、`3aff5d0f10` 删除，
  当前树已无 —— patch-id 与祖先仍说"有对应"，只有 gate 7 能拒。
- **差额**：14 行 `UNVERIFIED`（`CONTENT-COMPLETE = NO`，这些补丁从未在本 fork 落地）、8 行 pin 链未动、
  41 行只量化"部分携带"；两条 Actions 路径**没有真实 run**（本机无 GitHub runner，只有 YAML 解析 +
  本地等价命令），记 `BLOCKED_BY_ENVIRONMENT`。

### Q01 —— 30 分钟 quic-go soak

固定消费 pin `5dcec28705e3`（`github.com/sagernet/quic-go v0.61.1-0.20261202051618-5dcec28705e3`），
loopback 持续流量 + 连接 churn（16 workers，每个连接 2–6 s 生命周期，每流 4 KiB 双向），5 s 采样一次；
**32.0 分钟流量**，预热 120 s 不进趋势，分析窗口 **30.0 分钟**，停止后回收 120 s。

| 计数 | 值 |
| --- | --- |
| 连接 opened / closed | **9224 / 9224** |
| 流 / 回显字节 / 错误 | 2,802,128 / 21.38 GiB / **0** |
| RSS | 首 35.67 → 末 29.64 MiB；窗口跨度 12.76 MiB；拟合 **−0.078 MiB/分钟** |
| heap_alloc | 首 8.37 → 末 10.24 MiB；跨度 12.55 MiB；拟合 +0.035 MiB/分钟 |
| 停止后回收 | RSS 峰值 37.40 → 19.26 MiB；heap_alloc → **1.23 MiB**；objects 53,681 → 3,309；goroutines 135 → 7 |

**结论**：趋势比噪声小（RSS 拟合在 30 分钟里只解释 −2.33 MiB，跨度 12.76 MiB），这次运行
**没有观察到爬升**，且停止后资源确实还回去了。**差额**：只有 loopback（无真实链路、无丢包/重排/网络切换）；
单进程兼做两端；quic-go 无公开池计数，"池/对象"用 `heap_objects` + `goroutines` 代理；
驱动脚本的进程退出码未记到（进程打完全部采样才结束，所以运行完整，但"退出码 0"不写）。

### R10 复核裁定（Codex，2026-12-12，逐条回填）

五个请求键全部被受理并回复，裁定如下。**任何一项都没有按"实现完成"改状态。**

| 请求键 | 裁定 | 本窗口的处置 |
| --- | --- | --- |
| `R10-A-T06T02T08` | **T06 通过**（独立复跑：正超时等待不再逐次建/停 timer，同一截止时刻不重复 Reset）；**T02 退回**（共享唤醒被清掉，实测 801ms）；**T08 退回**（4 字节帧仍被交付；GSO 帧与普通帧字节相同） | 三条缺陷已在 `6d6eba5` 整改，并作为 `R10-A2` 复交 |
| `R10-A2-T06T02T08-REVIEW-FIX` | 原三条整改**通过**，四条永久用例可替代旧 overlay（把生产文件还原到 `768e2317` 后四条按预期失败）；但 **T08 又出现两处实测失败**：(a) 丢短帧释放预算后**没通知等待方**；(b) 超 MTU 的 GSO 聚合帧仍走普通 IP 分片（应收到 2450 字节聚合帧，实测首帧 1510）。**T02 的 fd poller `sleep` 仍是待办** | (a)(b) 已在 `b015a0f` 整改并加两条回归；fd poller 见下 |
| `R10-E-C01` | 12 项重建表**通过阶段复核**；C01 保持 `OPEN` 但**解除 PAUSED**；Owner 只需裁定是否接受 12 项为正式替代口径；三条输入纠正均认可（含"W4 的零命中来自搜索 337641b 中不存在的 docs/，应撤掉台账用它支撑的结论"）；R11/R12 记 `NOT_RUN` | 状态改为"表已交、口径待 owner"；文档纠偏与证据回填列为下一步 |
| `R10-D-NEW-E-05` | **定向退回**（保持 OPEN）：①严格检查要绑定**真实待合并对象**并在合并前生效（当前 PR 用基线+U0 合成、只能算预检；push 事后路径读取第二父后没校验它就是 U0；远端 `testing` 没有必过规则）；②正式入口的**树证据**要补齐（只重验 13 条 STILL-PRESENT，11 条 REWRITTEN-EQUIVALENT 的复算没接进 Actions；落地引用要按真实第一父链核，部分携带比例要标成可复算数据或参考测量） | 两处均是新增施工，本窗口未做；`CONTENT-COMPLETE = NO` 保留 |
| `R10-F-Q01` | 受理中（本窗口收尾时状态 `running`） | —— |

**由此产生的必须继续事项（下一窗口直接接）**：

1. **T02**：fd poller（`goLinuxIO`/`goDarwinIO`/`goWindowsIO`）的退避仍是 engine 内 `sleep`；
   修法参照 `e33a43bd` 的读兴趣开关与时间轮做法。
2. **T08**：用**真实 TCP 输出**驱动假设备，验证 offload 开关两侧的段数、段长与校验和；
   真机 CPU 与吞吐单列为外部验证。
3. **NEW-E-05**：把严格路径绑到真实待合并对象（真实第一父 + 第二父 = U0）、补 `REWRITTEN-EQUIVALENT`
   的 Actions 复算、给远端 `testing` 加必过规则（后者属仓库设置授权差额）。
4. **C01**：按 R10-E 的逐条回填（R01/R06 当前 pin 的 APK 证据、R08 两批次 `gomobile`/`gobind` 均为 `v0.1.12`、
   R03/R04/R10 的 Cronet 实跑与 WSL 用例），并做文档纠偏（A3 改第 14 行、A4 移出 C01、A5 指到第 53 行起）。

**T06 的通过不改变状态**：隔离验证通过、Darwin 未跑、正式消费集成未做，仍记 `OPEN`。

### R11 裁定回填（Codex，2026-12-12，用户授权的本轮技术裁定）

用户本轮明确授权：**不把签字项留给用户**，技术证据足够、在现有目标与授权内可决定的，由 Codex 直接裁定。
裁定记录 `.codex-collab/R11-OWNER-裁定-2026-12-12.md`；署名口径「Codex，2026-12-12，用户授权的本轮技术裁定」。
**历史 owner 记录照实保留**，不覆盖。

#### 关掉的四项

| key | 新状态 | 裁定与证据 |
| --- | --- | --- |
| `g5-apple/AP01` | **CLOSED** | 接受现有 ABI 与「每 profile 一个在途 `ServiceClose`、无客户端 deadline」的风险；系统停止与 UI 恢复不依赖该 RPC。风险复现 `evidence/AP01-同步调用实验.md`；AP01/OB12 共 5 条定向测试通过 |
| `g13-obct/OB12` | **CLOSED** | 批准 API 5 按操作设闸；低版本对新操作明确拒绝、旧操作维持兼容。原缺的 owner 裁决记录由本裁定补齐 |
| `g5-apple/A13` | **CLOSED**（原 DECIDE） | `main` 选候选、`source-lock` 冻结 SHA 用于正式构建与重跑；`release/dependencies.json:124` 的 0.1.51 说明保留为历史并指回权威入口 |
| `g6-cam/C04` | **CLOSED**（原 DECIDE） | 本轮正式桌面产物限定 Windows x64 安装器；其余桌面平台另立验收（`docs/fork/desktop-scope-2026-12-12.md`） |

#### C01 口径

- **批准以 12 项（`R01`–`R12`）作为正式替代口径**，`X1` 移出 Android 计数；旧 8→10 写
  「已由 R11 替代，原映射未找到」，历史原文保留。
- `C01` 主项**保持 OPEN**（按现有证据与设备差额施工，不必再等签字）；R11/R12 维持 `NOT_RUN`。
- 重建表已按 R10-E 回填（`evidence/c01/C01-10items-rebuilt.md` §6）：文档纠偏四处、证据回填四项。

#### 延后项与"假阻塞"的逐类处置

| 类别 | 处置 |
| --- | --- |
| `DEFERRED_0.1.62`（17） | **只延后依赖尚未发版产物的那一步**（pin 链 8 条）；设计项逐项裁定，不再一律挂着 |
| `BLOCKED_BY_INTEGRATION`（23） | `A10`/`AP10` 转**自托管 Mac 双配置 CI**；`AP08-T` 先构建、再凭 tvOS 运行证据关闭；其余维持设备外阻 |
| `VERIFY`（3） | `PW08` 改用**可运行候选 APK 的模拟器**取日志；`MH03-AppleUI` 用可启动 UI 的 Mac runner；`NEW-H-03` 保留真实多网卡 Linux 差额 |
| `WAIVED_NO_HOST`（20） | 只保留真正缺宿主的部分；**`DS05`、`RT07`、`L05`、`S12`、`MH07` 的本机判据先复跑** |

#### Q01

`g9-stqmh/Q01`（旧写法 `g16-…/Q01` 是错的，已改正）主账**保持 `VERIFY`**：本机 loopback 结论归档，
真实链路与 packet buffer pool 专项继续挂账。归档按 R10-F 校正三处：覆盖范围写明单进程双端/回环/并发负载
与独立 harness 的差异；连接计数是建立与关闭调用次数，堆对象与 goroutine 是进程级指标；
完成证据由 `traffic_stopped`/`after_recovery`/`final` 三个采样支撑，**退出码仍记未记录**。

#### R11-C 指出的本机判据复跑（`DS05`、`RT07`、`L05`、`S12`、`MH07`）

R11 说这五条的"缺宿主"里有一部分根本不存在，本机判据先复跑。复跑结果如下，**没有一条被写成 CLOSED**：
只有"本机判据确实跑过、且结果与验收断言对得上"的那部分才改口径。

| key | 本机复跑 | 结果 | 仍缺 |
| --- | --- | --- | --- |
| `g11-dsrt/DS05` | **R37 裁定 CLOSED**。四层在一条流上：纯网络夹具（恢复候选 + 组级 failover）**300 轮/600 次断言**；真实 veth 上（`scripts/ci/run-interface-fallback-netns.sh`）`member-a:[原地址, 恢复地址]`、`member-b:[原地址, 原地址]`（主接口尝试 + fallback）、**合计 4 socket、1 次恢复查找**、成功连接读回 **`SO_BINDTODEVICE=ds05f`**，两条 Linux 用例各三轮无 SKIP。Codex 独立复跑一致 | ——（四层均在同一条流上计数） | 无 | **CLOSED**（R37） |
| `g11-dsrt/RT07` | `go test -tags $tags -run 'TestLoadBalance|TestGroup|TestFailover|TestURLTest|TestForcedRetest|TestOutboundGroup' -v ./protocol/group/` | **exit 0，111 个用例命中、0 FAIL** | fake checker 计数=1 的强制轮断言仍在既有用例里，未单列 |
| `g4-llx/L05` | 代码前提复核：`protocol/mieru/outbound.go` 仍无 `IdleConnectionReleaser` | **前提成立**（不是宿主问题，是上游缺口） | 需在依赖仓补实现；本机不可代做 |
| `g8-s/S12` | 代码前提复核：pin `9cdc0254e52b` 的 `client.go:251` 确为 `cmp.Or(maxStreams, minStreams, 8)` | **前提成立** | 上游 #4373 场景的 H2Mux+Brutal 会话失效用例仍缺 |
| `g9-stqmh/MH07` | `go test -tags $tags -run 'TestRuleSet|TestRemoteRuleSet|TestDerived' -v ./route/rule/` | **exit 0，25 个用例命中、0 FAIL** | detour=URLTest 组探测中的交错用例（fake group）仍缺 |

证据：`evidence/r11-local/`（`DS05-RT07-dialer-group.log`、`RT07-group-targeted.log`、`MH07-rule-targeted.log`）。

**结论**：这五条里 `DS05`、`RT07`、`MH07` 的"缺宿主"不成立——本机可以跑包级判据并已跑绿，
但它们各自的**专项断言**（预算上限、强制轮计数、交错时序）仍需新增用例；`L05`、`S12` 的缺口在
**依赖仓与上游场景**，不是宿主。五条都保持原状态，理由从"缺宿主"改为各自的实际缺口。

#### T02 / T08 的继续项

- **T02**：`b4192ba` 让退避等待**交付普通 socket 事件**（此前传 `nil` 等于丢弃）；Windows 改为 1 ms 分片等待
  以消化 IOCP 完成事件、避免被"设备可读"变成零超时；入方向字节预算补上设备头。
- **T08**：两条永久回归已改成**能区分新旧**——在 `6d6eba5` 上分别以
  "dropping short frames freed ring slots without waking the parked writer" 与
  "a 2400-byte aggregate left as 2 frames, want 1" 失败（红日志在 `evidence/t08/`）。
  真实 TCP 输出对照已落地：**负对照通过**（无声明设备 → 每帧一段、无头）；**正对照测到聚合为 0**
  （96 KiB → 68 个单段帧、最大 1510 字节），作为**未决测量**记录，不写成通过。

### R12 与 R12-A1 复核回填（Codex，2026-12-12）

**R12**：退回继续施工。**R12-A1**（本候选 `d6c306197` 上的增量复核）：
- **T08 = 隔离功能通过**。Codex 在独立网络命名空间复跑真实 TCP：**87 帧中 19 帧实际聚合，最大 14,542 字节**，
  负对照通过。状态从"未决测量"推进为「隔离功能通过，待正式集成与性能验证」。
  同时要求：**零聚合在能跑的宿主上应判失败**，不能让功能回归藏在 `SKIP` 后面 —— 已改为 `t.Fatalf`。
- **T02 的两个 Windows 退回项通过**。独立 IOCP 对照：新版在设备已可读时仍按 **150 ms** 等待，
  收到控制唤醒后约 **30 ms** 返回；旧版分别立即返回与等满 800 ms。原生 Wintun 全链与消费集成仍按原范围验收。
- **gate 7c 只完成旧内容残留检查**（11 条改写里 9 条有符合条件的删除行），要求补"替代内容有效"的正向校验与
  "严格检查接到真实待合并对象"。→ 已加 **gate 7d**：上游提交**新增的行**必须在当前树对应路径里至少落一条；
  `REWRITTEN-EQUIVALENT` 的撤销会同时躲过 7b（仍不能反向套用）与 7c（删除行确已不在），只有 7d 能发现。
  单测 27 checks 全绿（含"接受删除后又放回"的夹具）。**"严格检查接真实待合并对象 + 必过规则"仍是授权差额**。
- **交付包**：重封后文件集与摘要通过（116 文件、台账 blob 对上远端）；指出 `10-` 文档含 NUL 字节、
  入口需指向当前候选与门禁。→ 已把 `10-` 的 NUL 去掉，并把交付目录内 **31 个 UTF-16 日志转成 UTF-8**，
  入口与状态指向当前候选，重新封装。

**云端五条门禁（代码身份 `3fe68ac99`）全部 success**：
Maintenance ledger 48923232352（43s）· Android libbox binding 48923225950（3m41s）·
Release contract verification 48923238809（3m53s）· Android Core ARM64 48923245452（7m13s）·
**Verify 48923252170（30m53s）**。同一组在前两个候选（`531a8c621`、`1d782ce0e`）上也已四绿，
所以不是一次性通过。

**Codex 侧状态**：`R12-A1` 已回（T08 隔离功能通过、T02 两个 Windows 项通过、7c 需补正向与真实对象）；
`R12-A2`/`R12-A3` 两次投递均以 `failed` 结束（有 turn id、无 reply、`reason=null`），
按启动词 §1 卡点表记为「已入队、回合失败、待复投」——**不当作判定**。已完成的整改不依赖该判定。

仍按原样保留的：T08 的 CPU/吞吐（真机）、23 条 BLOCKED、3 条 VERIFY、17 条 DEFERRED、发布 pin 停位。

### R13 复核回填（Codex，2026-12-12）：四条缺口与整改

R13 判定「继续施工」，四个缺口逐条对应如下（都在 `84390d3ce` → `c0ff44d15` 之间完成）：

| R13 缺口 | 整改 | 判据 |
| --- | --- | --- |
| `--premerge` 通过但真实待合并对象未接入；PR 仍从 base 树合成、第二父由脚本指定 | PR 作业现在**同时判两个对象**：基线合并 + **以 PR head 为第一父的合并**（合并保留第一父，所以落地后 head 就是第一父的 tip）。两者都跑严格门禁，第二父必须是 U0 | `--premerge HEAD` 通过；workflow 两个 run 各自留 `guard-precheck*.log` |
| 7c/7d 只是文字证据，替代行为仍待验；11 条改写里只有 8 条真正跑了新增行比较 | **gate 7e**：每条 `REWRITTEN-EQUIVALENT` 必须写 `anchor=\`<path>\`|\`<line>\``，门禁核那一行确实在该路径的树里；11 条全部绑定锚点，1 条无合格行→改记 `UNVERIFIED`（MATCHED-H 24→23、UNVERIFIED 14→15，摘要表按行重写） | 10 条锚点全过；把锚点指向不存在的行→**逐条点名拒绝**（`evidence/new-e-05/gate7e-negative-control.log`） |
| T08 的零聚合仍是 `Skipf`，`Fatalf` 版只在工作树 | 已提交（`fddf7d9`）：能跑的宿主上零聚合 = 失败；WSL root 正/负对照各 PASS | `evidence/t08/linux-real-tcp.log` |
| 交付包：00/01/10 仍引用旧候选与旧门禁；13 份日志含 NUL | 三份文档改指 `c0ff44d15` 与本轮 run id；目录内 **33 份文本**统一转 UTF-8（含 UTF-16 日志转码与 NUL 清理），复查 0 份残留 | 重新封包，MANIFEST/ZIP 同源 |

**仍然只能记差额的**：分支必过规则（PR 已跑严格门禁，但"必须通过才能合并"是分支保护设置，属授权差额）；
T08 的 CPU/吞吐（真机）；Darwin；23 条 BLOCKED；3 条 VERIFY；17 条 DEFERRED；发布 pin 停位。

### R14 复核回填（Codex，2026-12-12）

R14：**T08 的回归整改通过**（独立复跑：正对照 86 帧中 18 帧多段、负对照通过）；交付目录与 ZIP 的 118 个文件
一致、116 份文本通过 UTF-8/NUL 检查。仍要补三条，逐条整改如下：

| R14 缺口 | 整改 | 判据 |
| --- | --- | --- |
| 两次检查各用各自的树合成对象，"判过的"与"落地的"不是同一个对象 | 新增 **`--expect-tree`**：预合并运行记录它批准的树，合并入口拒绝任何树不是该值的对象；workflow 把它作为 dispatch 输入并做 40-hex 校验 | 同树→`gate 1b: tree is the approved one`，异树→逐条点名拒绝（`evidence/new-e-05/expect-tree-negative-control.log`） |
| 7e 只覆盖 10 条改写中的 8 条（`87d4189ebe`、`db2d7c4206` 在 7c 因无删除行提前跳过） | 把 7e 移到**反向套用判定之后**——那是所有改写行最先共有的检查点，不再受 7c/7d 的 `continue` 影响 | 把这两行的锚点指向不存在的路径 → 两条都被点名拒绝（`evidence/new-e-05/gate7e-reaches-all-rows.log`） |
| 包已重封，但 00/01/10 仍引用旧摘要与旧门禁 | 三页按**同一份现行记录**重新生成：`00` 写明现行候选与台账 SHA256，`01` 的读回块由当前值生成，`10` §6 换成本轮 run id | 重新封包；MANIFEST/ZIP 同源 |

**分支必过规则**仍单列为授权差额（PR 已跑严格门禁，但"必须通过才能合并"是分支保护设置）。

### R15 / R16 复核回填（Codex，2026-12-12）

**R15**：继续施工，三条——`--expect-tree` 只是可选手工参数、7e 缺"撤回实现"的对照、包内三页仍引用旧身份。
**R16**：继续施工，三条——`on.push` 重复且自动 push 会进入需要手工 `expected_tree` 的作业、7e 的负对照只证明了
锚点文本变化、`10` 的门禁表列的是上一轮 run。

整改（`8ee4a0b95` → `094e2c2d2`）：

| 缺口 | 整改 | 判据 |
| --- | --- | --- |
| 审批没接进落地路径 | **一条写入前路径**：PR 预检判"会落地的对象"并把批准的树写进工件；合并入口**从工件读取**批准的树（不再靠人记），`expected_tree` 缺失时自动取最近一次成功的预检工件；`on.push` 重复已去掉，`landed` 作业删除，push 上第二父不是冻结上游就明确记录"不是本门禁的对象" | `--expect-tree` 两向实测：同树 `gate 1b: tree is the approved one`，异树点名拒绝（`evidence/new-e-05/expect-tree-negative-control.log`） |
| 7e 的负对照只改了错误文本 | **撤掉实现本身**：临时分支把锚点对应的实现改成不含该锚点的版本，对该提交跑严格预检 → `gate 7e: 61c4337621 names anchor … which is not in …`（`evidence/new-e-05/gate7e-withdraw-control.log`）；**并承认该行的锚点只是文本**：它的锚点是引号字符串，证不了行为，**已降级为 `UNVERIFIED` 并记 `carried=text-only`**，计数 MATCHED-H 23→22、UNVERIFIED 15→16 | 门禁与 `--check` 双绿；摘要表按行重写 |
| 7e 只覆盖 10 条里的 8 条 | 7e 移到反向套用判定之后——所有改写行最先共有的检查点 | 把 `87d4189ebe`、`db2d7c4206` 的锚点改成不存在 → 两条都被点名拒绝（`evidence/new-e-05/gate7e-reaches-all-rows.log`） |
| 门禁表列上一轮 run | `10` §6 改为**封装时按 `headSha` 过滤生成**，只列本代码身份的 run | `094e2c2d2` 五条：48933511241 / 48933505409 / 48933517083 / 48933523948 / 48933530473，**全 success**（含 `Verify`） |

**分支必过设置**继续单列授权差额。

### R17 / R18 / R19 复核回填：NEW-E-05 的"审批 → 写入"链

三轮退回都只落在同一条链上，逐轮如下（**没有一条被写成通过**，只有可重放的证据）：

| 轮次 | 退回项 | 整改 | 证据 |
| --- | --- | --- | --- |
| R17 | 自动读取拿不到批准树（预检没写该字段；脚本只打印 10 位、读取端匹配 12 位）；审批未绑定本次写入 | 机器可读行 `premerge-candidate/base/tree/upstream`、`approved-tree=<40>`；读取逻辑从 shell 管道变成脚本 `read-approved-tree.py`；预检记录坐标 | 读取器命中 40 位树；无审批/空工件/候选变更三组被拒 |
| R18 | 演练没更新目标分支；手填 `expected_tree` 可绕过工件；审批没绑定目标基线 | 判定与写入合成一个脚本 `land-approved-merge.py`；`expected_tree` 弃用（只认工件）；预检记录 `premerge-base`，读取器校验目标当前 tip | `landing-rehearsal.log` 四组：有效审批落地并读回、无工件/手填树/基线移动三组拒绝且指针不动 |
| R19 | 正式工作流接不上 PR 工件（`precheck-base` vs `premerge-base`、reader 两行被当单个 SHA、两步各选一次工件）；远端写入没有锁旧 SHA；同树异 SHA 可被替换 | 预检统一写 `premerge-base`（`--premerge-baseline`）；合并路径只保留**一个**工件消费者；落地脚本**自己创建** merge（不再接受外部 SHA）；远端用 `--force-with-lease=<old>` | `remote-landing-rehearsal.log` 六组，含"远端在检查后前移 → 推送被 lease 拒绝，远端不动" |

修掉的两处编码缺陷（都是跑这条链时撞到的，不是读代码看出来的）：Windows 工件是 UTF-16LE，
CRLF 行尾让 `$` 锚定的模式永不匹配。

**观察到的性质**：空提交不改变树，所以仅靠树绑定不住候选与基线——绑定必须同时有 candidate、base、
tree 三个值，且写入端的 CAS 必须作用在**远端**旧值上，而不是只作用在本地 ref。

### R20–R24：NEW-E-05 落地链的收尾，与 Codex 的阶段交接判定

R20 之后的五轮都只落在"审批 → 写入"这一条链上。逐轮与整改：

| 轮次 | 退回项 | 整改 |
| --- | --- | --- |
| R20 | 严格门禁与推送是两个 SHA；lease 成功但新提交不含旧 tip 会丢历史 | 一个有序路径：**创建 → 对同一 SHA 跑门禁 → 落地同一 SHA**；写入前与提交时各做一次 `merge-base --is-ancestor` |
| R21 | 正常落地请求被跳过（`land=true` 仍去扫已有合并 → 写 `GUARD_SUBJECT=no`）；工件按"最近一次成功"选，未绑定候选与目标 | 落地请求即主体、要求 `candidate`；预检记录 `premerge-target=<ref>`；选择按候选 + ref |
| R22 | 选择器漏传 `--target-ref`；正式入口依赖本地目标分支 | 传 ref；读取与写入都走远端（`ls-remote` / `--force-with-lease` / **从远端读回**） |
| R23 | Prepare 过不了 `bash -n`（`${VAR:?…}` 里的撇号）；Land 取不到 `remote_url`（另一 shell 的变量） | 去掉撇号、Prepare 补 `LAND_TOKEN`、Land 自行定义 `remote_url`；**新增 `check-workflow-shell.py` 门禁** |
| R24 | 计数口径（摘要把总数标成 Bash 数） | 一行三个数：**359 个 shell 块 / 324 个由 bash 验证 / 35 个 PowerShell 跳过**，同一分母（324+35=359） |

**Codex R24 判定（原文）**：「R23 的退回项已关闭，R24 可以进入阶段交接。」并由其独立复跑确认：从 `a3ebae07d`
提取正式工作流的四个步骤，在独立 shell 与隔离远端（目标分支只存在于远端、同旧 SHA 的错 ref 工件排在前面）
原样复跑，Resolve/Prepare/严格门禁/Land 全部 exit 0，远端读回的完整 SHA 与严格门禁使用的 SHA 一致。

**最终门禁（代码身份 `4e5897d54`，五条全绿）**：
Maintenance ledger 48950057512 · Android libbox binding 48950050308 ·
Release contract verification 48950064766 · Android Core ARM64 48950071752 ·
**Verify 48950079254**。

**仍单列授权差额**：生产分支的必过规则（仓库分支保护设置）。**仍单列外部差额**：T08 的 CPU/吞吐（真机）、
Darwin、23 条 BLOCKED、3 条 VERIFY、17 条 DEFERRED、发布 pin 停位。

### R25 本机判据补测：DS05 / RT07 / MH07（**状态未改，等裁定**）

R25 指出「推无可推」不成立，并给出这三项的具体缺口。本机判据已补，**分类计数一律未动**——
下面只是新增证据与我的建议，改不改由裁定决定。

| key | 已有（本轮复跑或新增） | 覆盖到哪 | 仍缺 | 我的建议 |
| --- | --- | --- | --- | --- |
| `g11-dsrt/RT07` | 四个具名用例全 PASS：`TestADemotionStartsOneRealForcedHealthRound`（强制轮**恰好一次**、探针计数=1）、`TestForcedRoundQueuesWhenAGuardIsHeldByARealRound`（守卫被真实轮占用时**排队而非丢弃**，且随后被服务）、`TestForcedRecheckIsQueuedRatherThanDroppedWhenBusy`（单元级同一命题）、`TestTrafficFailureBurstCoalescesToOneQueuedForcedRound`（突发合并成一轮） | 验收断言**两条都在**，且是真实 checker + 真实 HTTP 204，不是内部标志 | 无（R25 的"先复跑、只补未覆盖的排队语义"——排队语义已有三条） | **CLOSED（R26 裁定）** |
| `g11-dsrt/DS05` | 新增 `dual_stack_dial_budget_test.go` 三例：一次调用 ≤ 候选数且**无候选被拨两次**、调用方重试不放大预算、死路（两候选都拒）仍 ≤ 预算 | **候选调度**与**恢复查找**两层可测；文件里写明接口 fallback（在 leaf 传输内）与组级 failover 重试（另一包）**测不到** | 接口 fallback 与组级 failover 叠加后的总预算 | **PARTIAL→CLOSED（附两层不可测的声明）** 或保持 OPEN，看你 |
| `g9-stqmh/MH07` | 新增 `rule_set_remote_detour_test.go` 四例：`download_detour` 必须解析成 `DisableEmptyDirectCheck=true` 的传输（不因未测量而拒）、`http_client` 与 detour 冲突被拒、5 分钟界钉住、**真实 HTTP 服务上"迟到→失败→重试成功"** | 下载侧的两条机制（不被 empty-direct 拒、超时后可重试）已钉住 | "URLTest 组自身在首轮探测时 `DialContext` 立即返回"——那是 `protocol/group` 的性质，本文件写明未断言 | **CLOSED（附未断言项）** 或保持 VERIFY |

#### RT07 的实际语义（R26 要求按两种情况改写）

旧文写的「强制轮不排队」只在空闲情形下成立，按 R26 改成两条：

1. **空闲时**：一次降级/一次请求触发的强制轮**恰好执行一次**，探针计数 = 1，不会重复成「重连风暴」；
2. **忙时**：已有真实轮占用时，**调用方立即返回**，该请求作为**待办**记下来
   （`recheckRequested > recheckServed`），由随后的一次强制轮**合并执行**——不是丢弃，也不是各自排队成多轮。

对应用例：`urltest_recheck_handoff_test.go` 的三个（含 `:273` 的「守卫被真实轮占用」格）与
`loadbalance_forced_retest_round_test.go` 的强制轮用例。

证据：`evidence/r25/RT07-four-tests.log`、`DS05-package.log`、`MH07-package.log`。
三处都在 `git log` 里各有一条提交与 `git push`（内核候选已推到远端，不再是本地副本）。

### R25 剩下三批的第一步：探测结果（2026-12-12）

#### Apple：**三台自托管 macOS ARM64 runner 在线**（`jiejie-mac-air-m1/m2/m3`，标签 `self-hosted, macOS, ARM64, jiejie-apple`，均 idle）

这把 R11 里「Apple 项缺宿主」的判断翻过来了：A10/AP10（双配置 ABI probe）、MH03-AppleUI、T06 的 Darwin 实跑、
AP08-T 构建，都变成**可派发**而不是等宿主。现有的 `scripts/ci/apple-runner.sh` 已经会在这池在线时选它、
否则回落 hosted（`client-apple.yml` 的 `select-runner` 作业发布该选择），所以派发路径是现成的。

**已用单 runner 验收模式实跑**（run `48972493682`，job `macos`，`build_macos=true`/`build_ios=false`/
`run_abi_probe=true`）：该 job 内建出 Libbox → 校验并安装 → **`apple-abi-probe` 双配置各一次**：

```
== apple-abi-probe: debug
PROBE configuration=debug swiftc_optimization=-Onone
apple-abi-probe: PASS
== apple-abi-probe: release
PROBE configuration=release swiftc_optimization=-O
apple-abi-probe: PASS
```

run 结论 `success`（整条流水含未签名 DMG 构建）。证据 `evidence/r25/apple-abi/run-48972493682.log`。
A10/AP10 的判据（"callsites/implementer/redcheck 在 Debug+Release 均编译通过、脚本 exit 0"）**已满足**，
只等 Codex 裁定。

#### PW08：本机探测——模拟器不可用

| 探测 | 结果 |
| --- | --- |
| `adb` | 在（`C:\Android\Sdk\platform-toolsdb.exe`，1.0.41），**无设备** |
| `emulator` 包 | **未安装**（SDK 只有 `build-tools;36.0.0` 与 `platform-tools`） |
| `system-images` | **不存在** |
| AVD | 有两个配置（`dsh36.avd`、`pp07.avd`），都指向 `system-images/android-36/google_apis/x86_64` —— **该镜像未安装** |

所以 PW08 的"真实投递顺序日志"在本机拿不到，缺的是 **emulator 包 + system image（约 2 GB 下载）** 与可用的
硬件加速，不是权限。六件套与采集命令先备好，是否下载镜像另行裁定。

#### NEW-H-03：判据与采集命令已就绪，本机 **REFUSE**（这条差额是真的）

写了 `scripts/ci/wire-witness-multinic.sh`：对每个"up 且非 loopback 且有地址"的接口做三件事——
`SO_BINDTODEVICE` 能否设置、`SO_MARK` 能否设置并读回、以及**从该绑定 socket 发出的报文的源地址**
（有同网段对端时标 `WIRE=checked`，没有则标 `not-observed` 并说明原因）。

它**拒绝在不足两个可用接口的宿主上出结论**（exit 2）。R38 指出脚本两处缺陷，都已修：

| 缺陷 | 修法 | 自证 |
| --- | --- | --- |
| 按**地址族**计数，单块双栈网卡被算成两块 | 改为按 **ifindex** 计数（`devices_from_listing`） | `--self-test` 喂入 `2 eth0 inet` + `2 eth0 inet6`，断言 **1** |
| `WIRE=checked` 只看 `sendto` 成功 | 必须有**对端回显**，且用 `IP_PKTINFO`/`IPV6_PKTINFO` 读**入接口**，与预期 ifindex 比对才 print `WIRE=checked`；无对端一律 `not-observed` 并写原因 | 本机无对端，如实 `not-observed` |

（`SO_MARK` 现在也在**发送端 socket** 上读回，符合裁定第 2 点。）

本机 WSL root 实跑：

```
WITNESS devices=eth0
REFUSE: this host has 1 usable interface(s); NEW-H-03 needs at least two DEVICES ...
```

即：**差额是真的**。台账原先写的"未用 WSL 顶替（合成网卡证明不了真机线序）"保留，且现在有了可执行的判据——
宿主一到位就是一条命令的事，不需要再设计。

### 仍存差额（逐条，无一写成通过）

1. **Darwin 未跑**：本机无 macOS 宿主。`go test -count=1 -run 'MemoryTun|Poller'` 在 Darwin 上需宿主窗口。
2. **~~fd poller 的退避仍是 sleep~~（已收）**：`goLinuxIO`/`goDarwinIO` 退避时把 tun 描述符从 poll 集摘掉，
   `goWindowsIO` 改用读暂停标志；欠的是原生 Wintun 全链与消费集成的验收，不是实现。
3. **T08 的收益未测**：offload 前后 CPU/吞吐需真机基线；engine 级 TCP 每帧段数需 routed TCP harness。
4. **C01 缺设备断言**：口径已由 R11 定为 12 项，10 项执行断言可溯源；`R11`/`R12` 两项
   `NOT_RUN`，需要能跑候选 APK 的设备或模拟器。~~口径待 owner~~ 与 ~~8→10 映射~~ 都已不是差额。
5. **NEW-E-05 的真实 PR 事件**：正式入口已在隔离远端按原样入口验证（目标分支只在远端、错 ref 工件在前，
   远端读回与门禁同一 SHA），**欠的是一次真实 PR 触发**，不是实现。
6. **Q01 只有 loopback**：归档本机结论，真机/真实链路的资源曲线仍是差额。
7. **~~三件签字仍未拿到~~（已收）**：`AP01`、`OB12`、`A13`、`C04` 由 **R11** 以「Codex，2026-12-12，
   用户授权的本轮技术裁定」关闭；历史 owner 席位照实保留。仍单列的是**授权差额**：远端 `testing` 的必过规则。
8. **23 条 BLOCKED 与其余外阻逐条保留**：只有拿到设备/端点/裁决才改状态。

### 一笔要记住的教训（写进台账，避免第四次往返）

T06 的"计时器数 0"、T02 的"不再 `time.Sleep`"、T08 的"1 帧 = 1 次写入"**都能在不满足语义的情况下成立**。
本窗口的独立复核用三条对抗用例证明：退避等待把别人的唤醒吃掉时，"不再 sleep"等于又睡了一个窗口；
短于设备头的帧"被读出"等于把半个 IP 头交给引擎；声明了 offload 却没让设备看到任何分段事实。
三条已整改并由分支内永久回归用例钉住（`stack_go_memory_review_regression_test.go`，4/4）。
**判据要写成"语义在什么条件下还能被打破"，不是"我改掉的那个调用消失了吗"。**
