# JiejieBox 第二阶段 · 资源回收与生命周期协同 最终交接（2026-12-20）

## 固定候选与消费

- 归档最终HEAD：`JiejieBox@5d7d1a6d4cf0e79bbdf1cef96a0e7745cd55d1a9`（在 Codex 已签收的 `3a6171edb79c` 后仅作普通知识文档订正；`3a617`为最终交接签收候选，消费绑定已签`173ab6e44f`；local=origin/testing）。源码 digest 不变：`68df5dd0b92e754beb540616888b42083468c174f32f27c924d3bf1797802340`。已签最终 Android 消费绑定 `173ab6e44f` 有效且无需重生产/重绑。
- Android 客户端锁：`969adce5725a36f278556f44cdb12a72ee57437b`；Apple 客户端：`2dd5958132529d2f0b3cd7dc5cab1387a0c4e049`。
- 最终双 ABI producer：ARM64 `50519888581` success（main SHA-256 d60bfe2c… / legacy 0f1b6fa6…），x86_64 `50519922547` success（main 248dfe89… / legacy 1b90586a…）。四份 AAR、provenance、客户端锁、gitlink、binding、source-lock、pin-runs 经 Codex ae9fb91b 独立核验。绑定历史 d98e→75b7→173ab6。
- 最终消费门禁：Verify 50526295922 success；Android libbox binding 50526295924 success；Release contract 50526295955 success；Upstream merge guard 50526295914 success；Android Core ARM64 50526295895 success；Mobile contract 50519888631 success；check-pin-runs PASS run50524259896。
- 归档文档提交 `3a6171edb7…` 后，Codex 588d63f9 签收工程收尾及外部受阻交接；普通知识文档订正 `5d7d1a6d4c…` 清掉 `e2?`、正名设备两轴测试并补入 `82006eba73`、`TestSuspendProposalRevalidatesCurrentReadyGeneration`、`TestInactiveEndpointClearsOnlyItsPreexistingRetry`。源码输入摘要仍 68df…；仅文档/知识增量，无新工程源码，不复建。

## 已签工程范围

- 原任务书 R1–R4 的已验证工程范围及 §5 **11/11 主机组合**通过；矩阵详列每项证据、修复提交与复跑入口。R1 晚归还回收/共享claim/operationID；R2 provider租约/引用命名空间/growth permit/共享承载；R3 cleanup错误归属/原子报告/设备网络两轴代际；R4 libbox gRPC 订阅/reload/CloseAll/同Box再入/SOCKS字节往返及 Taildrop。
- 首审退回的 Taildrop 阻断闭环：Go `21223968ad…` 让 Send 失败为异步本地 verdict，接收循环独占 RPC终态/OnFinish/lease；Android `f4ff71da…` 保留 session 等异步终态，本地读失败/取消独立；Apple `7c378ba3…`+`2dd59581…` 修复 cancel/terminal 先于登记发布竞态并保证首条服务端错误不被后续覆盖。Codex 多轮直接签收。
- 最终候选门禁与签收：最终 Taildrop Android 消费绑定由 Codex ae9fb91b 正式签收；首审后的工程成果由 Codex 35d445f6 复核确认继续有效，仅交接材料需补，本包及提交3a6171已按意见补齐。

## HIST/MAP 与知识沉淀

- `phase2-acceptance-reconciliation-20261220.md` 已更新为最终对账：同配置主机 memory gate 原始日志（d163 17/17、53eb0b22 17/17）仅为主机工具，不能代替 iPhone 自然 footprint；中间修复 SHA→最终消费者与验证范围映射明确。
- 知识模块追加（3a6171edb7）：`resource-admission.md`（CloseAll晚归还/GC边界、共享ReclaimClaim、accepted vs executed）；`outbound-provider.md`（retired代际/引用命名空间/租约/sweep重跑）；`masque-connectip.md`（安全挂起/pause epoch/代际隔离）；`core-lifecycle-runtime.md`（生命周期两轴与清理）；`libbox-platform-contract.md`（Taildrop异步终态与双客户端生命周期）。结论附适用范围、反例与复跑入口。

## 可复跑入口（摘要）

- Go：`go test -race -tags with_clash_api ./experimental/libbox`；Taildrop `-run '^TestTaildropSend' ./experimental/libbox`；p2ios overlay `go test -race -tags p2ios -overlay C:\Deepseek\.tools\absorb-20261218\codex-r3-device-network-real-overlay.json ./experimental/libbox`。
- Android：`TaildropSendPump.kt`+`TaildropSendTerminalTest.kt` 独立Kotlin+JUnit **OK(3 tests)**；完整 Gradle 被基线生成的 OpenConnect*/OpenVPN* 绑定缺失阻断。Apple：`swift test --package-path Tests/HakoScreenState`（52 tests 0 failures，含 Pump 3）；`swift test --package-path Tests/TaildropSendManager`（3 tests 0 failures）。Swift 测试对照生产 manager 的完整逻辑一致性由源码 guard 断言和 Codex 独立复验补强；该项是归档注意，不改变已签消费。
- 详细原始日志：`C:/Deepseek/.tools/absorb-20261218/`；唯一实时台账：`C:/Deepseek/.codex-collab/JiejieBox-全仓上游吸收与正式消费-2026-12-17/执行状态与验收台账.md`。

## 仍开放、保留原 ID 的外部设备项

- RES-01/R1、RES-02.measure：同配置 iPhone CloseAll→持续运行的自然 footprint（24–25 MB→约30 MB 真实差额与归因），同一 operationID 串起 accepted→executed→稳定采样；主机晚归还/共享 claim/operationID 证据不能替代。
- NET-02.tun、NET-01.interface-callback：真实系统 TUN（Windows 原生打开 Access is denied，需有权限 runner 或同 pin 现成证据）、Wi‑Fi/蜂窝切换、系统通知、后台/锁屏与切换后第一笔业务。
- LIFE-01/R4、PLAT-01：实际生成 Swift/Kotlin FFI 运行、UI/native 引用释放、自然生命周期；Android 完整 Gradle 生成绑定环境缺失。
- 单接口宿主：p2ios 异接口子场景为环境缺口；本地两个真实非loopback up接口已通过。
- 整任务未宣称完成；接续人：原 DSH 主窗口 + Codex 原领航聊天 01a2885b-6b58-73d3-9c8a-8720dcb7f9ee。恢复条件：获得上述设备/平台环境后按原任务书复验，不改已有主机签收与消费。

## 归档清单

本入口、phase2-pairwise-matrix-20261219.md、phase2-acceptance-reconciliation-20261220.md、phase2-reclaim-lifecycle-findings-20261219.md、release/android-libbox-binding.json、clients/android/libbox.lock.properties、5个 KNOWLEDGE 模块副本、MANIFEST-SHA256.txt。MANIFEST-SHA256.txt 只列其余文件并校验它们，不自我引用。ZIP 与目录源自同一快照；独立 `.zip.sha256` 记录最终压缩包摘要。
