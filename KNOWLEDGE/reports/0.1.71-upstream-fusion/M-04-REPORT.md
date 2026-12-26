# M-04：bound UDP batch 零长度 datagram / delivered mask / buffer ownership（候选，待独立复验）

**任务：** `JJB-0.1.71-FUSION-20261226`　**验收键：** M-04 / DBG-09　**状态：** `READY_FOR_REVIEW`
**执行：** DSH 主窗口 `lead`　**sing 候选 commit：** `05b87adf9973869eb3260a78ce39f642ab5d1426`（fork 候选分支 `v171/m04-zero-datagram`，基于实际消费 pin `696f5d21c77e…`）；**kernel 候选 commit：** `bd5f4aa671d16bda894089d72ce254955b0ba42b`（本地 `v171/integration`，未推 fork dev / kernel testing）。

## 1. 根因（旧候选代码事实）

`sing/common/bufio/bind_batch.go` 的 `boundConnectedPacketBatchWriter.WriteConnectedPacketBatch`（消费 pin `696f5d21c77e`）：
- 先遍历 `buffers`，`buffer.IsEmpty()` 时直接 `buffer.Release(); continue`，不交给 inner `WritePacketBatch`；
- 非空 buffer 被 compact 到前部并记录 `positions`，如果全部为空则直接 `return nil`；
- inner 返回 partial error 时，把原数组所有位置先设 `true`（注释称空包已“consumed/released”，因此算 delivered），再映射 inner 的 delivered；因此**没有送达的零长度 datagram 被标成功/释放**，且 inner 从未收到它。
- 该 wrapper 是 `UnbindPacketConn.CreateConnectedPacketBatchWriter()` 的生产返回类型；`UnbindPacketConn` 用于 SOCKS `UdpAssociate` 类连接（`WriteConnectedPacketBatch` 调用链见 `sing/common/bufio` 与 root `route` batch 消费）。正常 writer 的契约是 inner batch writer 拥有并释放其收到的所有 buffer，并按原位置报告 delivered。

## 2. 实现（sing commit `05b87adf9973`，1 个生产文件）

`common/bufio/bind_batch.go`：
- 删除过滤/压缩空 datagram 与重排 `positions` 的代码；`len(buffers)==0` 直接返回 nil（真正的空 batch）。
- 所有 buffer（包括 `Len()==0`）按原顺序原位置传给 `w.writer.WritePacketBatch(buffers, destinations)`；delivered mask 长度/位置现在天然与调用方一致，不再 remap，也不会把未交付空包伪造成成功。
- buffer ownership 完全由 inner batch writer 按其现有契约消费：成功/partial/fatal 均 `ReleaseMulti` 一次；wrapper 不再自行 Release 空 buffer，避免 double release/漏 release。`access` 互斥与 `destinations` scratch 保留。
- 更新旧 `TestRound21BoundConnectedBatchWriterRemapsDeliveredMask`：它原来把“空包未交给 inner 却算 delivered”编码为正确预期；现在 inner 接收 3 个（0 长度 / first / second）并返回 `[true,true,false]`，新增断言 payload 顺序为空、first、second。这个旧测试变更是行为合同纠正，不是绕过；新增 M04 负控旧候选六项均 FAIL。

## 3. 负控 / 正例（证据本地 `C:\Deepseek\.codex-collab\0.1.71-upstream-fusion-evidence\m04\`）

| 判据 | 候选/命令 | 结果 |
| --- | --- | --- |
| 旧候选负控（红） | sing `696f5d21c77e` 旧 `bind_batch.go` + 新 `m04_bound_batch_zero_test.go`/修订旧测试，`go test ./common/bufio -run 'TestM04|TestRound21BoundConnectedBatchWriterRemapsDeliveredMask' -count=1 -v` | **exit1，6/6 FAIL**：单零长度被丢（inner 只见 `[7]` 而非 `[0,7,0]`）；全空 batch 返回 nil 从未写；混合 delivered mask 丢失位置；失败前空包被标成功；raw failure 同样丢空；Round21 inner payloads 缺空包。`NEGATIVE-CONTROL-baseline.log` |
| 新候选 M04（绿） | sing `05b87adf9973` 同上 | **exit0，6/6 PASS**：空/非空/全空都真正进入 inner；非连续 `[false,true,false,true,false]` 逐位保留；失败前/后空包不被伪标成功；raw error 不伪造 mask；每用例 counting allocator liveBuffers=0。`FIXED-M04.log` |
| sing 全包 | `go test -mod=readonly ./common/bufio -count=1 -timeout 300s`（GOMODCACHE=D:\Go\mod-cache） | **exit0**（1.355s）含 Round21/R26 回归；`BUFIO-ALL.log` |
| 静态 | `go vet ./common/bufio`；`git diff --check` | exit0 / 无输出；`VET.log` |
| root 真正消费新 pin | kernel 工作树 `go test -mod=readonly github.com/sagernet/sing/common/bufio -run 'TestM04|TestRound21BoundConnectedBatchWriterRemapsDeliveredMask|TestR26' -count=1 -v` | **exit0**：新 M04 5/5 + Round21 + Round26 全绿；说明 root replace 实际解析到候选；`ROOT-SING-BUFIO-M04.log` |
| root 真实 route 消费者 | `go test -mod=readonly ./route -run 'Batch|UDP|Packet' -count=1 -timeout 300s` | **exit0**（9.447s）；`ROOT-ROUTE-BATCH.log` |
| root 模块身份/一致性 | `go list -mod=readonly -m github.com/sagernet/sing`、`go mod verify`、root `go mod tidy -diff` | 解析为 `... v0.9.7-0.20261226150603-05b87adf9973`（replace），verify/tidy-diff exit0；`ROOT-MODULE-IDENTITY.log` 等 |

**未验证/环境差额（不记 PASS）：**
- 本机 Windows：`createSyscallConnectedPacketBatchWriter` 在非 Linux/NetBSD/Darwin 为 stub，本机不能运行真正的 `sendmmsg`/`sendmsg_x` 零长度报文发送路径。上述 M04 使用记录型 inner `PacketBatchWriter` 真实验证 wrapper 转发/掩码/所有权；**Linux/macOS 原生 syscall 路径及对端实际收到零长度 UDP 数据仍待 Linux/macOS/真实 UDP socket 验收**（原 M-04 最终目标未由本机伪通过）。
- 未跑 race（本机 CGO 未启用且无 gcc，M-07 已记录）；未跑 Android/iOS；未做完整 `go test ./...`（只跑受影响 common/bufio 与 root route batch 相关）。
- 该修复依赖 inner writer 对零长度 buffer 的支持；已查 `packet_batch_mmsg.go` 在 `buffer.IsEmpty()` 时不设 iovec（零长度发送）且 writer 释放全部 buffers，但 native 运行证据仍如上待补。
- 旧 fork 消费边界：sing dev `c9c504` 是候选 commit 的祖先；新 pin `05b87adf9973` 位于已消费的 `mem-reclaim/sing`（696f5）之上。候选仅在 fork 分支 `v171/m04-zero-datagram`（已推），未推正式 `dev`/`mem-reclaim/sing`；root/testing 未推，等独立复验与源码签收。

## 4. Codex 源码签收、正式引用推进与残余差额

Codex `review:3`（请求 `31af06e4-344a-4860-8268-7eaa198f7e5b`；回执 `codex/M04-M07-M03-RECHECK-31af06e4/RECHECK.md`）明确：**签收** sing `05b87adf9973869eb3260a78ce39f642ab5d1426` 与 kernel `bd5f4aa671d16bda894089d72ce254955b0ba42b` 的 M-04 消费增量；**仅授权** `Piggy-Cat-bit-shadow/sing` 的 `refs/heads/dev` 与 `refs/heads/mem-reclaim/sing` 从 `v171/m04-zero-datagram` 普通快进到 `05b87adf9973`，未授权 sing-vmess dev、kernel testing 或 Actions。

- **主窗口已按授权执行（回执 `m04/PUSH-RECEIPT.md`）：** push 前 `ls-remote` 读回 dev=`c9c5041cf36ba275e8b3375c112317a59a20f6ca`、mem-reclaim/sing=`696f5d21c77e23b900702ddd18f96d0f40de96d1`，与授权起点一致；两次 `git push origin <target>:refs/heads/<name>` rc=0；push 后 `ls-remote` 两条均=`05b87adf9973869eb3260a78ce39f642ab5d1426`。无 force，未推其他引用，未触发测试 Action。
- **观察字段更新（kernel commit `d4b17c1e7c`）：** `release/pin-runs.json` 的 sing 行按实测改为 `tip=05b87adf9973`、`pin=05b87adf9973`、`relation=identical`、`observed_at=2026-12-26`，note 记录 Codex 签收与真实 fast-forward；未把 root kernel/testing 写成已推。
- **平台受限签收：** Codex 在 WSL Linux 自带真实 UDP loopback 与原生 `sendmmsg` 路径三轮 race 通过混合空包、全空包、超长 EMSGSIZE partial mask、关闭后发送；`M04-POSIX-NATIVE` 补记 **Linux WSL 通过**。Windows 无 native raw UDP creator 的 10 项仍 SKIP 不计 PASS；Darwin 原生发送、真机及全仓验证未完成。
- **仍开放的非阻断键：** `M04-PROD-PATH-TESTS` 需将真实 creator/UOT/CopyPacketWithCounters 精简探针吸收成 sing 长期回归；`M04-POSIX-NATIVE` 继续跟踪 NetBSD/Darwin 原生及真机差额，不声称全平台 native PASS。
- **边界：** kernel `bd5f4aa` 已含 M-07 前序 pin，不能作为独立 M-04 的 testing 推进点；本轮 M-04 签收不授权 kernel testing。M-04 代码已在 sing 两个正式引用落地，但 root 的候选 pin 与 `testing` 仍待整批（M-07/M-07b/M-03 等）签收后再推进。
