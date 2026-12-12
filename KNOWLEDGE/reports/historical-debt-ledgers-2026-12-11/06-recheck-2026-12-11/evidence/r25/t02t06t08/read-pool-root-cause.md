# Windows TUN 读缓冲回收：根因、修复与量化对照

## 1. 结论先说

**缺陷在生产代码，不在测试。** `goReadSlots`（读取槽池）只有一条自动回收路径，而那条路径要求
**设备层面完全静默**：

- `park()` 里 `if tunReadable || eventCount > 0 { e.readBuffersHeld = true; e.idleSince = -1 }`
  —— 任何一次"可读/有事件"都把空闲时钟清零，**不管这帧是不是本栈要的**；
- 真正的回收判定 `waitDeadline()` 只在 `park()` 的**阻塞**分支被调用：
  `if timeout != 0 && !tunReadable && eventCount == 0 && ...`
  —— 设备持续可读时**这个函数根本不会被调用**，`releaseAt` 从来不被计算；
- 于是只要宿主网卡有 MLD/IGMP/NetBIOS 这类"别人发的包"（实测**空接口 5 秒 96 帧**），
  一次突发读进去的槽位就**终生驻留**，直到隧道关闭。

这与"Windows 专属"无关：**Linux/Darwin 同样成立**，只是那两台宿主恰好更安静、测试更容易撞上"静默窗口"。
旧 pin 与新 pin 都复现，正说明它是**长期存在的历史缺陷**，不是本轮引入。

## 2. 量化对照（同一台机器、同一份测试）

`read_pool_before_after_windows_test.go`（原生 Wintun 设备，测试注入可控流量）：

| 指标 | 旧策略 | 新策略 |
| --- | --- | --- |
| 突发后槽位物化数 | 3 | 7 |
| 突发后窗口内归还次数 | **0** | 6 |
| 持续 1 帧/250ms 涓流下的归还次数 | **0** | **21** |
| 该测试判定 | **FAIL**（从不归还） | **PASS** |

## 3. 修复：按"实测需求窗口"定尺寸

`noteReadBufferUse` 在每次真正读到帧时累加**当前窗口**（`goReadBufferIdle`，默认 1s；iOS 250ms）内的帧数，
并保持**一个** wheel 定时器在跑；`expireReadRelease` 在窗口结束时：

1. **归还槽位**（`releaseReadBuffers`，含 arena park / 缓冲释放）；
2. 用"覆盖本窗口需求的最小 2 的幂"设定下一次的池大小，下界 `goReadBatchFloor = 4`、上界 `goReadBatch`；
3. 窗口内有流量 → 重排下一个窗口；窗口内零流量 → 停在 floor，不再排队。

尺寸只在窗口边界变化，所以"突发 + 涓流"不会抖动；一次真正的大批量会把容量重新拉满。
`park()` 的"设备可读"分支也会**武装**这个定时器——这正是旧实现漏掉的那条路径。

另外补了两个**永久计数**（`goReadSlotMaterialized` / `goReadSlotReleased`），让"到底释放过没有"成为可测事实。

## 4. 原生测试矩阵（`read_pool_native_windows_test.go`）

| 场景 | 断言 |
| --- | --- |
| 完全空闲 | 池被释放（`held=false` 且尺寸回到 floor） |
| 低频后台（1 帧/~250ms） | 尺寸收敛到 ≤ 2×floor，**且随后真实 UDP 包仍被读出**（恢复） |
| 高负载后回落 | 先长到 32，涓流后缩到 4 |
| 突发再增长 | 缩到 floor 后一次突发立即回到 32 |

宿主自身噪声在**设备 seam**（`readFilter`）处被丢掉，注入帧由 `injectFrame` 控制速率并显式唤醒读等待
（auto-reset 事件丢信号的问题也一并处理）——这样"原生设备"与"确定性"同时成立。

## 5. 原始验收用例的测量口径（不是放宽）

`TestGoKernelPacketBatchIdle` 的 `waitIdle` 原先问的是"**设备**静默了多久"——在有任何后台帧的宿主上这个问题没有答案，
只能一直跑到 5s deadline（实测旧代码下就是 `30 pooled buffers retained` 超时）。现在它问的是**池的生命周期**：
该流最后一字节之后，`goReadSlotReleased` 必须至少前进一次，且 `active == 0`（缓冲全部归还）。判据没有放宽：
成功条件仍是"归还到零"，变的是**时钟**——从设备闲聊改成池自己的归还事实。

需要说明的边界：在这台宿主上，旧引擎有时也能满足它（宿主流量有空隙）；**真正能区分新旧的是受控注入的对照用例**
`read_pool_before_after_windows_test.go`（旧 0 次归还 / 新 21 次归怀），它才是这次修复的回归锚点。

## 6. 回归对照：`TestGoKernelFlowControl` 的抖动是既有的，不是本次引入

整包跑时 `TestGoKernelFlowControl` 偶发失败（`stalled readers did not backpressure both writers`）。同一台机器各跑 6 次：

| 引擎 | 失败次数 |
| --- | --- |
| 修复前（`f5bdc8e~2` 的 engine/profile 文件） | **2/6** |
| 修复后（`f5bdc8e`） | **2/6** |

即**既有的抖动**，与本次改动无关；`TestGoKernelDeadline` 单跑通过（整包失败是同一类时序抖动）。

## 7. 第二轮回归对照（TestGoKernelDeadline）

整包只在 TestGoKernelDeadline 上偶发失败。同机各跑 6 次：**旧引擎 4/6 失败，新引擎 3/6 失败**——既有抖动，与读池改动无关。

## 8. 尚未完成（本专项不宣布解决）

- ~~间歇性流量/内存压力~~ 已补：`TestTheReadPoolTracksIntermittentTraffic`（突发→静默→突发，尺寸跟着窗口走）与
  `TestTheReadPoolIsReleasedUnderMemoryPressureEvenWhileTrafficContinues`（压力下窗口需求强制归零，32→4）；
- `MemoryTun`/`packetSlots`/`gsoSlots`/splice 等其他池的**同类模式排查**（"无关事件重置计时器"）未做完；
- Linux/Darwin 的**原生**设备用例未补（引擎逻辑共享，但需要各自的设备 seam）；
- 全平台回归：Windows 整包在跑，WSL/Darwin 待跑；
- fork 分支 `fix/read-pool-matches-demand`（`56aa001`）已推，尚未进 `dev`、pin 仍未动。
