# M-07：VMess mux EOF / underlay Close 专项报告（Codex 退回 M-07-WSCLOSE → 已整改，待新 SHA 复审）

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
- ~~尚未处理 `WriteBuffer` 的并发 writer~~ → 已由 Codex 退回整改 `M-07-WSCLOSE` 修复（见 §6）；`Read` 并发调用仍未宣称支持（本次单 reader 语义；`readEnded` 未加锁，不把 net.Conn 全并发语义冒充已覆盖）。正常数据 frame 解析、Vision/VMess AEAD Round26 原有回归保持通过。
- **独立复验回执（已读回）：** `returns/M07-INDEPENDENT-REVIEW/RETURN.md`，结论 **PASS / 签收** 固定对 sing-vmess `35c50919dc4a` + kernel `a92881a270`（M-07 blobs 在后续 ccd7/c4bf 未变）；复跑旧候选 0/3、上游仅一行 1/3、新候选 3/3、sing-vmess 全包、root tags 全量相关包、Vision 7/7 无 SKIP、真实 v2raywebsocket 本地 e2e（真 WebSocket server/client，双流：首流 EOF 真关其物理 conn、sibling 仍通、dials=2）、独立对抗 probe（部分读、Close 错误缓存、并发 Close、300 轮竞争、EOF 后 Write、shared 计数）全部 PASS；模块身份与下载 hash 一致。
- **未证明差额：** race 未能构建（无 gcc；clang/MSVC link LNK1143）、真实外部 v2ray-plugin 互操作、非 Windows 平台、整仓库测试未跑（只跑受影响包与指定回归包）。
- **独立复验列出的非阻断新问题（已登记，不在本次 M-07 签收范围）：** `M-07b` 异常 EOF/OptionError 处理：非 StatusEnd 的截断 header/payload 或 `StatusKeep+OptionError` 不 Close/不锁存；`StatusEnd+OptionError` 被当纯 EOF（旧行为）。`M-07` 原签收只覆盖正常 StatusEnd/重复 EOF/exactly-once Close/真实 websocket 路径。StatusEnd 内部 Close 的 error 被丢弃、只能由后续显式 Close 取到；`MuxConnWrapper` 含 `sync.Once` 不应按值复制。`M-07b` 归入下一轮 M-07 整改，不把旧行为冒充已修。

## 6. Codex 复审退回 M-07-WSCLOSE 与整改（新固定候选，待复审）

- **Codex 回执（请求 329e6671，status=completed，2026-12-26）：** `codex/M07-CODEX-RECHECK-329e6671/RECHECK.md`。**裁定：退回 M-07 源码签收，不授权推 dev/testing/Actions。** 方向（EOF 主动关独占 conn、sync.Once+closeErr）正确；但真实 WebSocket 消费链存在关闭竞争：
  - `sing-vmess mux_wrapper.go:53` 在 EOF 同步调 `Close`；`transport/v2raywebsocket/conn.go:54` 的 Close 用 `ws.WriteFrame` 分两次 raw Write 写 close header(6 字节)与 payload(2 字节)；同时普通 `Write`（wsutil.WriteMessage 也分 header/payload）或 `WriteBuffer` 可在中间插入 binary frame。
  - Codex 独立固定候选复现：`kernel-write-competition_test.go` 观察到写长度 6/27/2（close header、binary frame、close payload），Write 返回成功；`codex_m07_peer_test.go` 真实 net.Pipe+ws.ReadFrame 对端收不到合法 close code；两个反例各重复 3 次 **6/6 失败**。原上游一行 Close 同样经过此 WebSocket Close，且缺幂等/稳定 EOF。
  - 另阻断：a928 的 `release/pin-runs.json` 把 dev 写成 35c/identical，实际远端 dev 仍 0fd6；整改必须按真实观察（tip=dev实际、pin ahead），不得预填未发生的推进。
- **主窗口复现：** 将 Codex 两红例作为 kernel 测试（`transport/sip003/m07_ws_competition_test.go`、`m07_ws_peer_test.go`；不改断言语义）在旧候选 `b80d20a6fb` 上复跑：**原两红 FAIL**（6/27/2 穿插、对端无效 close）——`m07b/NEGATIVE-CODEX-RED.log`。
- **整改实现（kernel commit `99f395f6ed48343336b6fbd729618f4f2d8173cc`，仅 `transport/v2raywebsocket/{writer,conn}.go`）：**
  - `Writer` 新增 `writeAccess sync.Mutex` + `closed atomic.Bool`。`WriteMessage`（普通 Write）持锁检查 closed 后 `wsutil.WriteMessage`；`WriteBuffer` 持锁检查 closed 后按原逻辑组完整 frame 再写，closed 时 `buffer.Release()` 返回 `net.ErrClosed`；`WriteRaw` 给 control handler 的 pong/close 应答经由 `rawFrameWriter` 同一把锁串行化。
  - `NewConn` 的 `wsutil.ControlFrameHandler` 改用 `rawFrameWriter{wsWriter}`（不再直接写 raw conn），控制帧路径与数据帧共用写闸。
  - `WebsocketConn` 增 `closeOnce/closeErr`；`Close` 首次：① `Writer.closed.Store(true)` 拒绝新数据/控制写；② `c.Conn.SetWriteDeadline(time.Now())` 打断已阻塞的在途写，使其返回并释放 writeAccess（不把 Close 永久堵在一把锁上）；③ 获 `writeAccess` 后重置 deadline=`now+TCPTimeout`，在锁内 `ws.WriteFrame` 一次完整 close header+payload（客户端 mask）不被穿插；④ `c.Conn.Close()` 真正关底层；⑤ `errors.Join(wrapWsError(writeErr), closeErr)` 缓存首错，重复 Close 返回同一结果。`WebsocketConn.Write` 委托 `Writer.WriteMessage`。
  - **没有**新增 QUIC mux 功能；`v2ray-plugin` QUIC 分支 mux 仍 0 不走 wrapper；QUIC StreamWrapper 仅是共享 owner 防御性核验。
- **整改自验（证据 `m07b/`）：**
  - 原 Codex 两红改为绿：`go test -mod=readonly ./transport/sip003 -run TestM07 -count=5 -v` → **exit0 全PASS**（旧候选红 log 保留；新绿 `FIXED-WS-CLOSE.log`）。
  - 新同步/生命周期测试 `transport/v2raywebsocket/conn_sync_test.go`：`-run TestM07Websocket -count=3 -v` → exit0；关闭后 Write、WriteBuffer 返回 net.ErrClosed 且 buffer 已释放；Close 后重复 Close 安全；阻塞中的在途 Write 被 deadline 有界打断，随后对端收到唯一合法 FIN CLOSE(1000) frame 且不再允许写。日志 `WS-SYNC-TESTS.log`。
  - 全包默认 tags：`./transport/v2raywebsocket ./transport/sip003 ./protocol/shadowsocks/...` → exit0；`WS-ALL.log`。
  - 全包 `DEFAULT_BUILD_TAGS_WINDOWS`：`./transport/sip003 ./transport/v2raywebsocket ./transport/v2rayquic ./protocol/shadowsocks/...` → exit0；`WS-TAGGED-FULL.log`。`go vet` 上述三包+`./dns/transport`+`./protocol/vless/encryption` → exit0；`VET-WS-DNS.log`。
- **消费观察修正：** `release/pin-runs.json` 的 sing-vmess 行改回真实 `tip=0fd6b4954fb2`、`pin=35c50919dc4a`、`relation=ahead`，note 明确候选仅在非主线 `v171/m07-eof`、须等签收并推进 dev 后才可填 identical；`release/source-lock.json`/go.mod 仍是待签收候选身份（未声称已在主线）。dependencies note 同步待签收口径。
- **待办：** 新 kernel 固定候选为包含 `99f395f6ed` 的 HEAD（并含 M-03 R1 `d5695f0aee`；见台账）；先推候选分支 `v171/m07`，再送 Codex 复审新 SHA，取得签收前不推 dev/testing。`M-07b` 已整改为 `READY_FOR_REVIEW`（见 §7）。完整 `Read` 并发语义仍未声称；本机 race 仍受 gcc/cgo 限制（Codex 已在 WSL/Linux race PASS 了 sing-vmess 层）。§5 中“未跑带完整 tags”已由本轮整改后的 tagged 定向包覆盖取代，但整仓全 tags 构建仍未跑。

## 7. M-07b 异常 EOF / OptionError 整改（新固定候选，待复验）

- **来源：** `m07-verify RETURN.md §7.1`：旧候选 `35c50919dc4a` 对非 StatusEnd 的 header/payload 读取错误、`OptionError`、unexpected frame 直接返回错误，不 Close、不 latch；`StatusEnd+OptionError` 因先判 status 被当纯 io.EOF。整改后这些问题已由代码 + 测试固定，不再是 OPEN 旧行为。
- **sing-vmess 新 commit `2a72617bfd39ad984b9d892ea5454bc5cd8e8222`（branch `v171/m07-eof`，在 35c 之上；尚未推 dev）**，只改 `mux_wrapper.go` 并新增 `m07b_abnormal_eof_test.go`：
  - `MuxConnWrapper` 增 `readErr error`；`finishRead(err)`：若尚未结束，置 `readEnded=true/readErr=err`，调用自身幂等 `Close()` 释放底层一次；返回并后续 Read 始终返回同一 `readErr`（不再触底层）。
  - `readFailure(err)`：若错误是 `net.Error.Timeout()` 则原样返回、不锁存不关闭（read deadline 重试仍可用）；其他终态错误调用 `finishRead`。
  - 所有读取路径接入：header `io.ReadFull`、`io.CopyN` 丢弃额外数据、payload-length `io.ReadFull`、data `c.Conn.Read`（含 n>0+err）、unexpected proto status、StatusKeep/OptionError；**StatusEnd+OptionError 现在返回 `E.Cause(net.ErrClosed,"remote closed")` 且 errors.Is(net.ErrClosed)，非 plain EOF**；正常 StatusEnd 无错误仍 io.EOF。Close once、closeErr 语义不变；`WriteBuffer` 等写侧未改。
- **负控/正例（`m07b/`）：** 旧 35c + 新 M07b tests → **exit1，7 FAIL/1 PASS**（旧候选不 close/不 latch/OptionError 不 close/StatusEnd+OptionError 错当EOF；`ReadTimeoutRemainsRetryable` 正控旧新均 PASS）`M07B-NEGATIVE-35c.log`；新 2a72617 → **8/8 PASS** `M07B-FIXED.log`；sing-vmess 全包 PASS `M07B-ALL.log`、`go vet ./...` exit0 `M07B-VET.log`。
- **root 消费（kernel `27fb9827c7968d1fa8c93c7db2a8eed50f181dab`）：** root/test replace→`v0.2.9-0.20261226153124-2a72617bfd39`、go.sum、`release/source-lock.json` pinned/version、pin-runs/dependencies 观测 note、`protocol/vless/encryption/vision.go` tripwire replacement/re-audit 注释；expectedSingVMessVersion require 不变。实跑：root 模块路径 `go test -mod=readonly github.com/sagernet/sing-vmess -run 'TestM07b|TestM07' -count=1 -v` → M07b 8/8 + M07 3/3 PASS（`M07B-ROOT-CONSUMER.log`）；Vision 7/7 无 SKIP（`M07B-VISION-FULL.log`）；`./transport/sip003 ./transport/v2raywebsocket -run 'TestM07|TestM07Websocket'` PASS（`M07B-ROOT-M07-M07B.log`）；`go list -m` 解析 2a72617、`go mod verify` PASS、`go mod tidy -diff` exit0（`M07B-ROOT-MODULE.log` 等）。
- **状态：** M-07b `READY_FOR_REVIEW`（新 kernel `27fb9827c7` + sing `2a72617`）；当前 Codex review:3 仍审 833ba（不含 M07b）；取得 WSCLOSE/R1 回执后再送含 M07b 的新固定 SHA。`M-07-WSCLOSE` 仍待复审，未推主线。未验证：真实外部 VMess 服务端、并发 Read 全语义、其他 OS；本机 race 环境差额未变。

## 8. Codex WSCLOSE 第二轮退回与整改（`30afe33b22`，新候选待复审）

Codex `review:3`（请求 `31af06e4-344a-4860-8268-7eaa198f7e5b`，回执 `codex/M04-M07-M03-RECHECK-31af06e4/RECHECK.md` §M-07-WSCLOSE）确认原两项帧穿插反例与新增测试转绿、StatusEnd 独占关闭可保留，但在 `99f395f6ed` 上新增三组真实探针三轮均失败（`codex/M07-M03-CODEX-RECHECK-fb0a6b21/codex_ws_r2_test.go`, `websocket-new-red.log`）。整改 kernel 提交 `30afe33b22`（`transport/v2raywebsocket/writer.go`, `conn.go`, 新 `m07_ws_r2_test.go`, 更新 `conn_sync_test.go`）：

1. **半帧后不得追加 Close：** Writer 增 `abortClose`，任何普通/控制写报错或无法完成帧即置位；Close/Read 控制路径在未确认帧边界时直接 `closeRaw`，不追加 Close frame。`TestM07R2PartialFrameMustAbortInsteadOfAppendingClose`（Write/WriteBuffer）从旧候选红转绿。旧自测“被打断的在途写后对端仍收到 Close frame”改为新保守合同：对端读 0 字节、Close 有界、后续 Write `net.ErrClosed`。
2. **写期限设置失败仍有界：** Close 首次 `SetWriteDeadline(time.Now())` 若失败，立即置 abort 并 `closeRaw()` 打断阻塞写，再去等 writeAccess；拿锁后仅在 `!abortClose && closeSent.CAS(false,true)` 且第二次设置未来 deadline 成功时尝试一帧 Close；第二次失败只收尾不再无界写握手。`TestM07R2CloseWithUnsupportedWriteDeadlineStillUnblocks` 由红转绿。
3. **对端 Close 的单帧/终态所有权：** `closed`/`closeSent`/`allowCloseReply` 统一本地关闭和对端 Close 应答；Read 收到 OpClose 先置 closed，只有 CAS 获准的一方才允许通过 rawFrameWriter 写一次应答，随后 raw only-once 收尾；对端关闭后普通 Write/WriteBuffer 被拒，显式 Close 不再发第二帧。client/server 语义由共用状态机覆盖。`TestM07R2PeerCloseOnlyOneReplyAndTerminalWrite` 转绿；raw Close 由 `rawCloseOnce`，缓存首错。

**追加验证（均 exit0）：**

- `FINAL-WS-R2-COUNT3.log`: `./transport/v2raywebsocket -run 'TestM07R2|TestM07Websocket' -count=3 -v` 全部 PASS（旧自测已按新 abort 合同修正，不改 Codex 三红断言）。
- `FINAL-WS-TAGGED-FULL.log`: 使用 `release/DEFAULT_BUILD_TAGS_WINDOWS` 跑 `./transport/sip003 ./transport/v2raywebsocket ./transport/v2rayquic ./protocol/shadowsocks/...` 全 PASS。
- `FINAL-WS-VET-TAGGED.log`: 同 tags `go vet` 上述包 exit0。
- WSL Linux Go 1.27.4 `CGO_ENABLED=1` `go test -mod=readonly -tags with_quic -race ./transport/sip003 ./transport/v2raywebsocket ./transport/v2rayquic ./protocol/shadowsocks/... -count=1` → PASS (`m07b/FINAL-WS-WSL-RACE.log`)。此前 `WS-R2-ALL.log` 默认包回归也 exit0。

**状态：** `M-07-WSCLOSE` 为 `READY_FOR_REVIEW`；连同已整改 M-07b（sing-vmess `2a72617bfd39`，root 候选已含 pin）新固定源码候选 `JieJieBox@436de5fb6a944d1d18e3bc6253d0023f2b5ae164` 待提交 Codex 下一轮复审。M-04 已被 Codex 签收且仅授权并完成 sing 两条正式引用快进；该授权不包含 M-07，sing-vmess dev 仍 `0fd6b4954fb2`、kernel `testing` 仍 `cf47e89a87`。无签收前不推主线、不触发 Actions。

## 9. review:4 policy-blocked 回合的额外探针与 R3 整改（`88961ed282` / sing-vmess `1cd23119eab9`）

review:4（请求 `c05acdfd-f04f-4442-916f-c12408ae5d67`，candidate 436de）在回合末尾因 `cyber_policy` 被拦，无正式 reply/RECHECK，**不是签收也不是退回**；但回合已生成并运行了新的真实探针（证据 `codex/M07-M03-RECHECK-c05acdfd/{ws-peer.log,vmess-timeout.log,vmess-race.log}` 和 `C:/Deepseek/.tmp/v171-recheck-c05acdfd/`）。主窗口已将探针适配进 repo 并修复：

### M-07-WSCLOSE R3 — peer Close 统一终态（kernel `88961ed282`）

失败三例（`codex_peer_close_test.go` → `transport/v2raywebsocket/m07_ws_peer_close_r3_test.go`，只改前缀 TestM07R3）：
1. `PeerCloseBlockedWriter`：数据 Write 被 net.Pipe 阻塞占住 writeAccess，Read 收到对端 Close 后应答写等锁直至对端断开（500ms 红）。修：对端 Close 先消耗完整 Close payload（让同步对端 WriteFrame 完成），`closed=true`，若未 abort 且 CAS 获得唯一 Close 帧权，则 `SetWriteDeadline(now)` 打断数据写并获取 writeAccess 确认其退场，再设置未来 deadline、允许一次 reply、解锁后由 default control handler 经同一 write gate 写应答，最后 raw once。`Read` 0ms 左右返回 terminal，原 Write 得到错误。
2. `PeerCloseAfterPartialWrite`：数据写被 deadline 打断后 raw 边界未知，Read 仍追加 8 字节 Close。修：`abortClose` 置位时 handlePeerClose 直接 raw 终止，不授予 allowCloseReply；`WriteRaw` 在 closed 下额外检查 abortClose，绝不为控制应答放行。wire 读到 0 字节。
3. `PeerCloseBetweenFragments`：对端在非 FIN 数据片后插入 Close 经 wsutil `OnIntermediate` 调默认 control handler，绕过 WebsocketConn closed/所有权，之后 Write 成功且出现第二帧。修：`NewConn` 将 reader 的 `OnIntermediate` 也指向同一 `controlHandler`；OpClose 一律走 `handlePeerClose`，普通 NextFrame 与分片中间路径行为一致。`closed`/`closeSent`/`allowCloseReply` 终态后写拒绝、只 8 字节一帧 reply、显式 Close 不重发。正常 `ClosedError` 由 wrap 映射 EOF；读 fragment 首字节仍返回 nil。

验证 exit0：`m07b/R3-WS-FIXED.log`（Round3 测试全 PASS）、`R3-WS-COUNT3.log`（TestM07 全部三轮）、`R3-WS-RACE.log`（WSL Go1.27.4 CGO `-race ./transport/v2raywebsocket -run TestM07`）、`R3-WS-TAGGED-FULL.log`（DEFAULT_BUILD_TAGS_WINDOWS：sip003/v2raywebsocket/v2rayquic/shadowsocks）、`R3-WS-VET-TAGGED.log`；早前 `FINAL-WS-WSL-RACE.log` 的 `-tags with_quic -race` 四包也保持 PASS（本轮新改仅 websocket 及新增 R3 用例，最终改后无 tag race 已重跑；带 tags 全量 race 仍在复验清单）。

### M-07b R3 — deadline 落在 frame header/length 时可续读（sing-vmess `1cd23119eab9`）

`vmess-timeout.log` 三例（`codex_partial_timeout_test.go` → repo `m07b_partial_timeout_test.go`，TestM07bR3TimeoutAtFrameOffset）：在 frame 6-byte header 第3字节或延伸 header/length 第7字节读完前半后 raw deadline 到期，旧 wrapper 丢弃 `io.ReadFull` 已读计数，重试从剩余字节当新 header → `unexpected frame: 5/108` 红；payload 第9字节路径旧新均 PASS。修 `mux_wrapper.go`：

- 增加可续读状态 `readState`、`header[6]/headerRead`、`frameOption/discardRemaining`、`lengthBuf[2]/lengthRead`。header `io.ReadFull` 的部分 n 先累计；timeout 后下次从 offset 继续，丢弃 length-4 额外 header 按已消耗 n 递减，2 字节 data length 同样累计。payload 仍按 `remaining` 增量消耗，原 n>0+timeout 保留已交付 n。
- 终态 EOF/UnexpectedEOF/OptionError/StatusEnd+OptionError/异常 status 的 once-Close/latch 与 timeout retryable 语义保持；普通 StatusEnd 仍 EOF。
- 旧候选 2/3 FAIL（header,length；payload PASS）→ 新候选 **3/3 PASS**（`R3-M07B-FIXED.log`）；sing-vmess 全包/vet PASS（`R3-M07B-ALL.log`, `R3-M07B-VET.log`）；WSL Linux race 全 `./...` PASS（`R3-SINGVMESS-RACE.log`）。分支 `v171/m07-eof` 已 push 至 `1cd23119eab9`，真实 dev 仍 `0fd6b4954fb2`。

### root 消费新 pin

kernel `88961ed282` 更新 go.mod/test replace → `v0.2.9-0.20261226161123-1cd23119eab9`、go.sum/test go.sum、release/source-lock、pin-runs/dependencies note、Vision tripwire replacement 与注释（require 仍 b26a… 不变；仅 mux_wrapper.go + 新 timeout test 相对上次审计 2a72617 变化，source-shape/runtime tripwire 保持）。实跑 `R3-ROOT-SINGVMESS.log`：M07b 9/9（含 R3 3）+ 原 M07 3/3 PASS；`R3-VISION.log` 7/7 无 SKIP；`R3-MODULE.log` 解析新伪版本；`R3-MOD-VERIFY.log`、`R3-TIDY-DIFF.log` exit0。最终固定候选为 `JieJieBox@88961ed2828fac1603da4f61fac76770d4b5ca59`；等待中性措辞 Codex review:5，未签收不推 dev/testing。

## 10. 全新独立线程复验发现与 R4 终态所有权收敛（`4bd564fb2e`）

用户要求改措辞并开新窗口后，独立新线程 `01a2b32b-8b7f-7831-a9fc-8d5d7a9848a0`（`codex exec --json`，不复用旧线程）对固定 88961 运行 332.8s。基线 WebSocket/M07b/Vision/DNS 全包等全部通过，但其新测试矩阵 `C:/Deepseek/.tmp/fresh-r3-review/kernel/transport/v2raywebsocket/fresh_r3_review_test.go` 暴露两处真实失败（最终回复被平台内容策略拦截，无正式回执，不算签收）：

- `TestFreshPeerTerminal/client/compete`：本地 `go c.Close()` 与对端 Close 同时进行时 wire 只收到 `8882…`（Client Close header+mask 6 字节）后 EOF，缺 2 字节 payload。原因：对端 Close 路径 CAS 失败后直接 `closeRaw()`，把正在由本地 Close 发出的 Close 帧从中间截断；另外用 mutex 串行整个 Close/应答会在同步 net.Pipe 上产生“c.Read 等锁、local Close 写 payload 等 peer 读、peer写 payload等 c.Read”的环。
- `TestFreshPeerTerminal/server/partial`（后重跑也影响 client/partial 的调度）：数据写已写出部分帧、对端 Close 到达；处理器先读对端 Close payload 后对端立即开始读取我方残帧，阻塞写被 drain 成成功（`blocked write succeeded`）。必须在对端能开始 drain 之前打断写者。

**R4 修复 `4bd564fb2e`：**
1. `WebsocketConn` 增加 `terminalOnce/terminalDone`；`Writer.closeSent` CAS 现在作为**整个终态交换的唯一所有权 token**，不再让 mutex 跨同步写等待持有。`Close` 开头即 CAS 取得权；失败者等待 `<-terminalDone` 后返回，不拦截胜者的帧、不提前 raw close。胜者写最多一帧 Close、raw once 后 close `terminalDone`。
2. `handlePeerClose`：closed=true 后先 CAS `closeSent`；若失败（本地 Close 已拥有）仍读取对端 Close payload 以便对端同步 WriteFrame 完成，然后等 `terminalDone`；若成功，则先 `SetWriteDeadline(now)` 打断阻塞数据写，**立即获取 writeAccess 等写者真正退出**，持锁期间再读有界 Close payload（不让对端先开始 drain 残帧），确认 `abortClose` 后决定丢弃/回复；无 abort 则重设未来 deadline、置 allowCloseReply、解锁，经 defaultControl/WriteRaw 同一 gate 写完整一帧 reply，最后 raw once 与 finishTerminal。deadline失败先 raw close 且不回复。每次错误路径都释放 writeAccess。
3. 本地 Close 的 deadline 失败、abortClose、部分帧、无应答等旧逻辑保留；`terminalDone` 保证竞争双方 Read/Write/Close 返回前底层只 close 一次，胜者帧完整。

**验证 exit0：** `m07b/R4-WS-FRESH-RETRY.log`（10 个 client/server×normal/fragment/partial/deadline/compete 组合全 PASS）、`R4-WS-FRESH-COUNT20.log`（`-run TestM07FreshPeerTerminal -count=20`）、`R4-WS-COUNT3-FINAL.log`（全部 TestM07 三轮）、`R4-WS-RACE.log`（WSL Linux Go1.27.4 CGO `-race ./transport/v2raywebsocket -run TestM07`）、`R4-WS-TAGGED-FULL.log`（DEFAULT_BUILD_TAGS_WINDOWS：SIP003/WebSocket/v2rayquic/shadowsocks）、`R4-WS-VET-TAGGED.log`；`R4-ROOT-SINGVMESS.log`（9/9 M07b+3/3 M07）、`R4-VISION.log`（7/7 无SKIP）。M07b fresh 额外测试 `TestM07bFreshExtraHeaderOffsets`（每个 split offset 0..len(frame)-1）PASS（`R4-M07B-FRESH.log`；副本保留在 `m07b/m07b_fresh_offsets_test.go`，未改 sing-vmess 发布 pin）。固定新源码 `JieJieBox@4bd564fb2e`；第二全新线程 `01a2b335-064c-72e1-824f-206f255abff0` 已用只读新简报启动（不引用旧策略/历史文件），等待结果；未签收不推 dev/testing。

## 11. 第二全新线程正式退回与 R5 修复（`83ba4b53f1`）

第二全新线程 `01a2b335-064c-72e1-824f-206f255abff0` 成功返回正式意见（`codex/FRESH-R4-REVIEW-LAST.md`）：**Publication declined for 4bd564；No remote refs may advance**。7 项规定命令、DNS/WS/sing-vmess/Vision/vet/WSL race 全通过；源码审查指出：对端若只发送 Close header 后停顿、尚未发送 payload，拿到 closeSent 所有权的 handler 阻塞在 `io.ReadFull`，只设了写 deadline；并发本地 `Close()` CAS 失败后等 `terminalDone` 可无限等待、raw 保持打开。

R5 `83ba4b53f1` 修：`handlePeerClose` 在读取有界 peer payload 前 `SetReadDeadline(now+C.TCPTimeout)`，失败则 abort/raw close；payload 成功后清 read deadline。本地 `Close` CAS 失败转为等待期间 `SetReadDeadline(time.Now())` 让 owner 的 payload read 以超时退出，handler defer finishTerminal 使本地 Close 返回到期错误；raw once。这样即使没有预先 read deadline、对端停滞，owner 与并发 Close 都有界。测试 `TestM07R4PeerCloseHeaderStallBoundedByLocalClose`：net.Pipe peer 仅写 Close header（2字节payload withheld），并发 c.Close 在 1s 内返回、Read 也退出、raw closes=1；x10 PASS（`m07b/R5-WS-STALL-TEST.log`）。`R5-WS-COUNT3.log` 全部 TestM07 x3 PASS、`R5-WS-RACE.log`（WSL Linux CGO `-race`）PASS。sing-vmess pin/源码未变。当前固定源码 `83ba4b53f1babe16b49bad22b9be9da49477a511`，需用新线程正式重审；未签收不推 testing/dev。


## 12. 第三全新线程正式意见与 R6 本地修复（`4d1fa5123c`，未推送）

第三全新线程 `01a2b33a-5304-7100-83d4-5811e199f5c4` 对 R5 83ba 返回 **Publication declined**（DNS PASS、WebSocket FAIL，所有规定命令通过）。额外 `header_stall_test.go` 的 deterministic harness 在 client/server 的 early/interruptFailure 失败：本地 Close 的立即读 deadline 可被 peer handler 随后写入的 15s deadline 覆盖；或本地打断 SetReadDeadline 返回 os.ErrInvalid 后被丢弃，Close 无限等 terminalDone。

R6 `4d1fa5123c9475f5795e4e88970f70eef12dd98f`（本地 commit，按用户要求**不推云端**）：`WebsocketConn.readInterrupt atomic.Bool`；本地 Close 输给 peer handler 时先 store true，再 SetReadDeadline(now)，失败则 closeRaw 释放 owner read；peer handler 仅在 `!readInterrupt` 时安装 TCPTimeout deadline，之后再次 Load，若竞态已置位则 abort+closeRaw 而不是覆盖；成功后清 read deadline。审核者原配额外 harness 保存在 `transport/v2raywebsocket/r5probe/header_stall_test.go`（package probe，原样）。验证：`m07b/R6-WS-HEADER-PROBE.log` client/server late/armFailure/early/interruptFailure all PASS x10；`R6-WS-COUNT3.log` 标准 WS 包+probe x3 PASS；`R6-WS-RACE.log` 两包 WSL race PASS。DNS 方案未改，第三线程 DNS PASS。新固定本地源码 4d1fa5123c；远端仍停在 fdc5131242/docs（未推新源码）。
