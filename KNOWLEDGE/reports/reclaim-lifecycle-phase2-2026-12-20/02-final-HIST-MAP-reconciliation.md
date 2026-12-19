# 第二阶段 §8 原验收键对账（2026-12-20 首审后）

最终固定候选：`JiejieBox@173ab6e44fb2d18180c10d1ead5d98ab883b3313`。Taildrop Go/Android/Apple 修复及其测试均已签收；最终 Android 消费绑定由 Codex ae9fb91b 正式签收，无需重复构建/绑定。唯一实时台账为 `C:/Deepseek/.codex-collab/JiejieBox-全仓上游吸收与正式消费-2026-12-17/执行状态与验收台账.md`；逐条主机证据、修复提交与复跑入口以 `docs/fork/phase2-pairwise-matrix-20261219.md` 为主索引。

| 原验收键 | 实际结果与证据入口 | 状态/范围 |
| --- | --- | --- |
| `HIST-01/02`、`MAP-01` | 同配置主机 gate：第一阶段 `d163ceec` 原始日志 `memory-gate-phase2-baseline.log` 17项通过；整改中 `53eb0b22` 原始日志 `memory-gate-20261218-clean.log` 17项通过。逐项历史→缺陷→修复提交→最终消费者对应见下方“最终 HIST/MAP 对账”；旧首审独立复跑日志 `codex-phase2-final-ecd41cc9-*`、最终 `codex-taildrop-*` 可复用，最终候选已重算 digest68df…与消费哈希。历史 findings 已标历史快照 | 对账已补齐；同配置主机数据不能替代 iPhone 自然 footprint，设备差值保持开放 |
| `RES-01/R1`、`RES-02.measure` | `service/oomkiller`、`common/resourceguard`、`daemon` 主机反例/修复及矩阵逐条记录；首审确认同 operationID 的 accepted→executed | 主机 PASS；同配置 iPhone 的 24–25 MB→30 MB 实测与修复贡献待真机，保留原 ID |
| `FLOW-02/R2`、`FLOW-03`、`LIFE-01.readpool`、`NET-02.tun` | provider replacement/sweep/packet listener、route growth permit、Mieru shared underlay、XHTTP H3 trim、MemoryTun UDP trim/reset、fixed sing-tun ReadPool 求和/结算证据见矩阵 | 主机 PASS；Windows 原生 TUN 权限失败（Access is denied）需有权限 runner/同 pin 现成证据，保留原 ID |
| `LIFE-01/R3`、`NET-01.interface-callback`、`CFG-01` | daemon cleanup/start failure、ruleset recovery、p2ios 真实 CommandServer/Box+真实接口监视器两轴 `TestRealDeviceNetworkAxesStayIndependentThroughWakeAndUnlock`；首审复跑通过 | 主机 PASS；实际系统通知/TUN/Wi‑Fi↔蜂窝切换及切换后首笔业务待真机 |
| `LIFE-01/R4`、`FLOW-03`、`PLAT-01` | libbox 真实 gRPC 订阅、重连、reload、CloseAll、同 Box SOCKS 字节往返见矩阵；Taildrop 发送终态 Go `21223968` + 双客户端 `f4ff71da`/`7c378ba3`+`2dd59581` 及回归/消费绑定均由 Codex 签收 | Go/gRPC 主机 PASS；实际 Swift/Kotlin FFI、UI/native 引用释放仍待客户端设备 |
| §5 组合（`RES-01`、`LIFE-01`、`NET-02`、`FLOW-02/03`、`LIFE-01/R3-device-network`） | 11/11 行在 `phase2-pairwise-matrix-20261219.md` 有主机证据和签收；最后两项 p2ios 两轴测试经 Codex 真实宿主探针永久化 | 主机 PASS 继续有效；后续 Taildrop 同族按影响复验，设备移交原 ID |
| `DEP-01.consumer-chain`、`CI-01` | 最终 `173ab6e44f` Verify 50526295922 success、binding50526295924 success、Release contract50526295955 success、guard50526295914 success；ARM64 producer50519888581 / x86_6450519922547，四AAR SHA/provenance与client lock969adce5/gitlink/Apple pin2dd59581/binding/source-lock/pin-runs一致（Codex ae9fb91b 签收） | PASS；无需重复构建/绑定 |
| `ORG-01` | 本 reconciliation、矩阵、唯一台账；已追加知识模块 `resource-admission.md`、`outbound-provider.md`、`masque-connectip.md`、`core-lifecycle-runtime.md`、`libbox-platform-contract.md` 的 2026-12-20 第二阶段结论；正式交接包/目录/ZIP/MANIFEST-SHA256 位于审核交付。 | 文档归档已补齐；真机/设备差额原ID外部受阻允许交接。 |

## 明确不冒充已证的设备差额

- 同配置 iPhone CloseAll 后 Box 持续运行自然 footprint，同 operationID 串起 accepted→executed→稳定采样。
- 真实系统 TUN、Wi‑Fi/蜂窝与后台/锁屏平台通知、切换后首笔业务。
- 生成 Swift/Kotlin 绑定实际运行、UI/native 引用释放、设备资源债务接续。
- 单接口宿主：p2ios 两轴异接口子场景是环境缺口；本地已用两个真实非loopback up接口跑通。


## 最终 HIST/MAP 对账（d163ceec → 173ab6e44f）

| 时期/范围 | 固定身份 | 同配置主机验证 | 已证实缺陷 → 最终修复（消费者仍为最终候选） |
| --- | --- | --- | --- |
| 第一阶段收口 | `d163ceec` | `memory-gate-phase2-baseline.log`：17 pass/0 fail；主机 gate 不采自然 footprint | baseline 证明工具与旧行为，但不证明 CloseAll 后 natural stable memory |
| 第二阶段资源/生命周期整改 | `53eb0b22` 及中间签收（见矩阵逐行 SHA） | `memory-gate-20261218-clean.log`：17 pass/0 fail；同配置同 gate | closeAll/reclaim/共享claim/缓存 permit/provider租约/代际清理反例→对应修复 `db89bb63/f34d94de/0dd36fe2/ec9e36db/7fe54237/745fa0c9/f9f32121/646bd66c` 等；反例改题仍在最终候选签收 |
| Taildrop 整合与消费 | `21223968`(Go) → `f4ff71da`(Android) / `7c378ba3`+`2dd59581`(Apple) → `173ab6e44f`（顶层/Android消费） | Go 全包 -race；双客户端可控屏障/首终态测试；Android 双ABI producer 50519888581/50519922547；最终 Verify50526295922 | progress 回调 Send EOF 自等待→异步本地 verdict；客户端提前关闭丢服务端原因/迟到session发布→保留session+guard |

适用范围：两份 memory gate 是同一主机人工测量工具的原始日志复用，不能折算为同配置 iPhone 24–25 MB→30 MB 实测；真实系统 TUN/Wi-Fi/蜂窝、FFI/UI/native 引用与自然 footprint 仍在原ID。依赖变化以此固定候选实际 pin/binding 为准，旧中间哈希只作历史溯源不作为最终消费引用。
