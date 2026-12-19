# 第二阶段 §8 原验收键对账（2026-12-20 首审后）

固定源码候选：本地 `JiejieBox@21223968adf678441029730accc832d499e71753`（Taildrop 异步终态整改复审中，尚未重新绑定 Android）；上一首审 Android 消费候选 `JiejieBox@ecd41cc91db04a94caec897eda64cddbf2153bca` 已按首审签收。唯一实时台账为 `C:/Deepseek/.codex-collab/JiejieBox-全仓上游吸收与正式消费-2026-12-17/执行状态与验收台账.md`；逐条主机证据、修复提交与复跑入口以 `docs/fork/phase2-pairwise-matrix-20261219.md` 为主索引。

| 原验收键 | 实际结果与证据入口 | 状态/范围 |
| --- | --- | --- |
| `HIST-01/02`、`MAP-01` | 第一阶段最终边界 `d163ceec…`、后续各主机签收 SHA、首审独立复跑日志（`C:/Deepseek/.tools/absorb-20261218/codex-phase2-final-ecd41cc9-*`）与矩阵中的修复提交/消费者映射；历史 findings 已加“历史快照”声明 | 主机已证范围已复用/复跑；缺本专项独立完整历史表与最终候选重算，待补齐，设备差值另列 |
| `RES-01/R1`、`RES-02.measure` | `service/oomkiller`、`common/resourceguard`、`daemon` 主机反例/修复及矩阵逐条记录；首审确认同 operationID 的 accepted→executed | 主机 PASS；同配置 iPhone 的 24–25 MB→30 MB 实测与修复贡献待真机，保留原 ID |
| `FLOW-02/R2`、`FLOW-03`、`LIFE-01.readpool`、`NET-02.tun` | provider replacement/sweep/packet listener、route growth permit、Mieru shared underlay、XHTTP H3 trim、MemoryTun UDP trim/reset、fixed sing-tun ReadPool 求和/结算证据见矩阵 | 主机 PASS；Windows 原生 TUN 权限失败（Access is denied）需有权限 runner/同 pin 现成证据，保留原 ID |
| `LIFE-01/R3`、`NET-01.interface-callback`、`CFG-01` | daemon cleanup/start failure、ruleset recovery、p2ios 真实 CommandServer/Box+真实接口监视器两轴 `TestRealDeviceNetworkAxesStayIndependentThroughWakeAndUnlock`；首审复跑通过 | 主机 PASS；实际系统通知/TUN/Wi‑Fi↔蜂窝切换及切换后首笔业务待真机 |
| `LIFE-01/R4`、`FLOW-03`、`PLAT-01` | libbox 真实 gRPC 订阅、重连、reload、CloseAll、同 Box SOCKS 字节往返见矩阵；Taildrop 发送终态整改见台账 233+ 轮与 `taildrop_send_reentrant_matrix_test.go` | Go/gRPC 主机范围直到 Taildrop 复审通过前保持开放；Swift/Kotlin FFI/UI/native 引用释放待客户端设备 |
| §5 组合（`RES-01`、`LIFE-01`、`NET-02`、`FLOW-02/03`、`LIFE-01/R3-device-network`） | 11/11 行在 `phase2-pairwise-matrix-20261219.md` 有主机证据和签收；最后两项 p2ios 两轴测试经 Codex 真实宿主探针永久化 | 主机 PASS 继续有效；后续 Taildrop 同族按影响复验，设备移交原 ID |
| `DEP-01.consumer-chain`、`CI-01` | `ecd41cc91` 最终 Verify 50513972487、binding 50513972497、guard 50513972485 成功；ARM64 50510208918 / x86_64 50510242305 producer，digest e6cf6389…、client 26d33827、binding 4a215a1c…、pin 3aa6ca7f…；首审确认四份 AAR SHA 与锁/gitlink/绑定一致 | 首审按 ecd41 签收；Taildrop 候选改动后须重算摘要，匹配制品复用，缺才统一新生产/绑定 |
| `ORG-01` | 本 reconciliation、矩阵、唯一台账；知识文件见 `KNOWLEDGE/modules/resource-admission.md`、`power-mobile-lifecycle.md`、`core-lifecycle-runtime.md` 与 docs/fork 对应契约报告 | 仍开放：Taildrop 复审/重算输入与消费；补齐稳定知识结论链接；正式交接包须从同一最终快照生成目录、ZIP、清单、SHA-256 |

## 明确不冒充已证的设备差额

- 同配置 iPhone CloseAll 后 Box 持续运行自然 footprint，同 operationID 串起 accepted→executed→稳定采样。
- 真实系统 TUN、Wi‑Fi/蜂窝与后台/锁屏平台通知、切换后首笔业务。
- 生成 Swift/Kotlin 绑定实际运行、UI/native 引用释放、设备资源债务接续。
- 单接口宿主：p2ios 两轴异接口子场景是环境缺口；本地已用两个真实非loopback up接口跑通。
