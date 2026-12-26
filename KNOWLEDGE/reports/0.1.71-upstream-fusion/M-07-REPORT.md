# M-07：VMess mux EOF / underlay Close 专项报告（独立复验 PASS，待 Codex 源码签收/推主线）

**任务：** `JJB-0.1.71-FUSION-20261226`　**验收键：** M-07 / DBG-05　**状态：** `READY_FOR_REVIEW`（不冒充 DONE）
**执行：** DSH 主窗口 `lead`（本包由主窗口直接施工；未先灌根因给任何复验者）

## 1. 施工前事实（重新读取当前源码与 pin）

- 消费 pin：root `replace github.com/sagernet/sing-vmess => github.com/Piggy-Cat-bit-shadow/sing-vmess v0.2.9-0.20261220202826-0fd6b4954fb2`，实际对象 `C:\Deepseek\forks\sing-vmess@0fd6b4954fb2e87b64b44844a6aa1cf921e0edc6`；上游候选 `cfd88b812f47f27d6ddce378442e3066ea4573db`（`Close the VMess mux connection when its stream ends`）。
- 上游候选 diff 仅 `mux_wrapper.go` 的 `Read` 在 `StatusEnd` 分支增加 `c.Conn.Close()` 一行；它描述“stream ends”，不是要求关闭 QUIC client 或 transport 集合。
- `MuxConnWrapper.Read` 在 `StatusEnd` 旧实现直接 `return 0, io.EOF`，不关闭 `c.Conn`；`MuxConnWrapper` 嵌入 `net.Conn`，因此调用方显式 `Close()` 直接关闭原 conn（可重复调用原 Close）；重复 Read 会再次读底层。EOF 后被退出但未 Close 的会话依赖上层恰好调用 Close，wrapper 自己不释放它独占的 per-dial conn。
- 真实消费者（全工作树 `rg NewMuxConnWrapper|MuxConnWrapper`）：生产代码唯一调用者是 `transport/sip003/v2ray.go:128` 的 `v2rayMuxWrapper.DialContext`，对 `V2RayClientTransport.DialContext(ctx)` 返回的 conn 包装。按 `v2ray.go:78-90,100-104`：只有 `case "websocket"` 解析 `mux` 且默认 1；`case "quic"` 不设 mux（恒 0），直接返回 transport，**QUIC 模式根本不经过 MuxConnWrapper**。独立复验纠正了本报告初稿把 QUIC 写成实际被包装路径的表述。
- 所有权：
  - websocket：`transport/v2raywebsocket.Client.dialContext` 每次 `dialer.DialContext` 新建一条物理/TLS WebSocket conn，返回独占 conn。
  - QUIC（**当前不触发的防御性核验**）：`transport/v2rayquic.Client.DialContext` 每次在共享 QUIC connection 上开一个新 stream，返回 `StreamWrapper`；其 Close 只关闭自己的 stream，不关闭共享 `quic.Conn`。这证明“若将来共享 owner 被接入 wrapper，也只关本 stream”，不是本轮实际运行的 M-07 路径。
  - `v2rayMuxWrapper.Close/Reset` 仍归 transport；`MuxConnWrapper.Upstream()` 暴露 c.Conn 仍不变。
- 结论：上游方向正确；本 Fork 需要保留的语义是“独占 per-dial conn 恰好一次 Close；EOF 稳定返回；只碰本次 DialContext 返回的 conn，不碰共享 transport/client；正常数据路径不变”。

## 2. 实现（sing-vmess 候选 commit `35c50919dc4a53b706fc5d019fd47f33d7a89f72`）

文件：`C:\Deepseek\.worktrees\v171-m07-vmess\mux_wrapper.go`（push 到 fork 非主线候选分支 `v171/m07-eof`；尚未强推/尚未推进 `dev` 主线，等签收）。
- `StatusEnd`：`readEnded=true` -> `_ = c.Close()` -> `return 0, io.EOF`（采用上游关闭行为，保留 EOF 语义）。
- `Read` 开头 `if c.readEnded { return 0, io.EOF }`：EOF 后重复读保持 EOF，不再读底层、不再重复 Close。
- 新增 `Close() error`：`sync.Once` 包住 `c.Conn.Close()` 并保存 `closeErr`，使 EOF 内部关闭与调用方随后的显式 Close 共享同一一次物理释放；首次错误原样返回，后续 Close 返回同一结果。
- 相比上游一行 `c.Conn.Close()` 的增强：不改变 Close 目标/正常数据路径，只补足幂等 EOF 与“Close 恰一次”的说明。若独立复验认为应严格采用上游行为，此增强可单独评估；其反例（重复读非 EOF/重复 Close 两次）已由测试固定。
- 新增 `mux_wrapper_eof_test.go`：3 个测试——(a) 成功数据正控 + StatusEnd -> 恰一次 Close + 重复 EOF 稳定 + caller Close 不多关；(b) 读数据后 caller Close -> 恰一次；(c) 两个 sibling wrapper 在同一逻辑 shared underlay 的各自 per-stream conn 上：先结束一个只关闭自己，第二个仍读到完整数据并可正常 EOF，shared underlay Close=0。
- 新根消费者回归 `transport/sip003/v2ray_mux_eof_test.go`：经真实生产入口 `v2rayMuxWrapper.DialContext` 创建两个 wrapper；第一个 EOF 只关闭首个 per-dial conn，`V2RayClientTransport.Close` 0 次、sibling 数据仍可达。测试不依赖 admin/socket 外网。

## 3. 负控 / 正例结果（实际落盘日志在本地 `C:\Deepseek\.codex-collab\0.1.71-upstream-fusion-evidence\m07\`）

| 判据 | 命令/候选 | 结果 |
| --- | --- | --- |
| 旧候选负控（红） | sing-vmess `0fd6b4954fb2` + 新 `mux_wrapper_eof_test.go`，`go test ./... -run TestM07 -count=1 -v` | **exit 1，3/3 FAIL**：EOF 后 Close=0（want1）；显式重复 Close=2；sibling Close=0——见 `NEGATIVE-CONTROL-sing-vmess.log` |
| 新候选 M-07（绿） | sing-vmess `35c50919dc4a`，同上 | **exit 0，3/3 PASS**——`FIXED-M07.log` |
| 新候选全包回归 | `go test ./... -count=1 -timeout 180s` | **exit 0**：sing-vmess 0.487s、vless 0.070s（含原 Round26 套件）；`FIXED-ALL.log` |
| 静态 | `go vet ./...`；`git diff --check` | vet exit0；diff check 无输出 |
| Race | `go test -race ./... -run TestM07 ...` | **未能运行：`-race requires cgo; enable cgo`，CGO 未启用且本机无 gcc**——`RACE-ATTEMPT.log`；不计 PASS，列环境差额 |
| 根消费者新回归 | kernel 候选 `go test -mod=readonly ./transport/sip003 -run TestM07 -count=1 -v`，另加 `-tags with_quic` | 两次 **exit 0**，消费者入口 M-07 PASS——`ROOT-SIP003-M07.log`、`ROOT-SIP003-M07-TAGGED.log` |
| 共享 QUIC owner 防御性回归（非本轮实际 wrapper 路径） | `-tags with_quic ./transport/v2rayquic -run 'TestACancelledStreamDoesNotPoisonTheSharedConnection|TestAStalledStreamDoesNotStopAnotherStreamOnTheSharedConnection|TestKeepSessionIsPerFlowNotPerUnderlay'` | **exit0 3/3 PASS**：一 stream 结束/取消不 poison 共享连接，keep_session per-flow；`ROOT-V2RAYQUIC-TAGGED.log`。独立复验证实当前 v2ray-plugin QUIC mux=0，不走 wrapper |
| 根协议回归 | `go test -mod=readonly ./protocol/vmess ./protocol/vless/...` | **exit0**：vmess、vless、vless/encryption 全包 PASS；`ROOT-VMESS-VLESS-FULL.log`。独立复验另以 `DEFAULT_BUILD_TAGS_WINDOWS` 跑 sip003/v2rayquic/v2raywebsocket/Vision 全包并 PASS（见 RETURN） |
| Vision ABI/pin tripwire | 显式 `GOMODCACHE=D:\Go\mod-cache` 后 `go test -mod=readonly ./protocol/vless/encryption -run 'TestVisionTripwire|TestVisionAcceptsCommonConn' -v` | **exit0 7/7 PASS（无 SKIP；补全首次缺 GOMODCACHE 时的 source-shape SKIP）**——`ROOT-VISION-TRIPWIRE-FULLCACHE.log`。初跑 `ROOT-VISION-TRIPWIRE.log` 的 source-shape SKIP 不记为 PASS |
| 根模块身份 | `go list -mod=readonly -m github.com/sagernet/sing-vmess` | `github.com/sagernet/sing-vmess v0.2.9-...b26a => github.com/Piggy-Cat-bit-shadow/sing-vmess v0.2.9-0.20261226144938-35c50919dc4a`（`ROOT-MODULE-IDENTITY.log`） |
| 模块一致性 | `go mod verify`；root `go mod tidy -diff`；test `go mod tidy -diff` | 均 **exit0**/无 diff（日志 `ROOT-MOD-VERIFY.log`、`ROOT-MOD-TIDY-DIFF.log`、`TEST-MOD-TIDY-DIFF.log`） |

## 4. 根消费 pin bump（已固定 kernel 候选 `a92881a27051ead0c6fa4514925bce6f58e6e625`，位于远端候选分支 `v171/m07`，尚未推 testing）

- `go.mod` replace 与 `test/go.mod` replace：`github.com/Piggy-Cat-bit-shadow/sing-vmess v0.2.9-0.20261226144938-35c50919dc4a`；`go.sum`/`test/go.sum` 只替换该模块两条 hash；`go list -m` 实际解析确认。
- `release/source-lock.json` sing-vmess `pinned`→`35c50919dc4a`、`version`→新伪版本；`release/pin-runs.json`/`release/dependencies.json` 观测 note 同步并注明 **fork dev 主线提升待审核**（候选在 fork `v171/m07-eof` 分支，未强推 dev/main）。
- `protocol/vless/encryption/vision.go`：re-audit 结论“新 rev 相对旧审计 fork 只改 `mux_wrapper.go` 与新增 M-07 测试，`vless/common.go` 及其 ABI 未变”，只更新 `expectedSingVMessReplacement` 与其注释；`expectedSingVMessVersion` require 行仍 `v0.2.9-...b26a184` 不变。tripwire 全 7 项实际 PASS。
- **未做**：未提交/推送 kernel 代码到 `testing` 或任何受 workflow 监听分支；未提升 sing-vmess `dev`。原因：按任务指南，会触发 Actions 的代码推送前需先有 Codex 源码签收。候选先在本地 `v171/integration`；待复验/签收后同批推送 dev 与 root 主维护线并重新验证身份。

## 5. 剩余风险 / 未验证

- 未在真实外部 VMess/v2ray-plugin 服务端上做互操作实测；只做了源码所有权、协议帧单测、真实 root consumer wrapper 测试、真实 v2rayquic 共享 stream 隔离回归。该外部互操作差额保留。
- 未跑 race（见上）；未跑带完整 Windows release tags 的整套构建/全仓测试；尚未跑 Linux/macOS/iOS/Android。
- 尚未处理 `WriteBuffer` 的并发 writer 或 `Read` 并发调用（M-07 范围是 EOF/Close/sibling）。正常数据 frame 解析、Vision/VMess AEAD Round26 原有回归全部保持通过。
- **独立复验回执（已读回）：** `returns/M07-INDEPENDENT-REVIEW/RETURN.md`，结论 **PASS / 签收** 固定对 sing-vmess `35c50919dc4a` + kernel `a92881a270`（M-07 blobs 在后续 ccd7/c4bf 未变）；复跑旧候选 0/3、上游仅一行 1/3、新候选 3/3、sing-vmess 全包、root tags 全量相关包、Vision 7/7 无 SKIP、真实 v2raywebsocket 本地 e2e（真 WebSocket server/client，双流：首流 EOF 真关其物理 conn、sibling 仍通、dials=2）、独立对抗 probe（部分读、Close 错误缓存、并发 Close、300 轮竞争、EOF 后 Write、shared 计数）全部 PASS；模块身份与下载 hash 一致。
- **未证明差额：** race 未能构建（无 gcc；clang/MSVC link LNK1143）、真实外部 v2ray-plugin 互操作、非 Windows 平台、整仓库测试未跑（只跑受影响包与指定回归包）。
- **独立复验列出的非阻断新问题（已登记，不在本次 M-07 签收范围）：** `M-07b` 异常 EOF/OptionError 处理：非 StatusEnd 的截断 header/payload 或 `StatusKeep+OptionError` 不 Close/不锁存；`StatusEnd+OptionError` 被当纯 EOF（旧行为）。`M-07` 原签收只覆盖正常 StatusEnd/重复 EOF/exactly-once Close/真实 websocket 路径。StatusEnd 内部 Close 的 error 被丢弃、只能由后续显式 Close 取到；`MuxConnWrapper` 含 `sync.Once` 不应按值复制。`M-07b` 归入下一轮 M-07 整改，不把旧行为冒充已修。
