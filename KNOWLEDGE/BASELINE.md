# 基线（Baseline）

## v0.1.75 Lite 正式发布身份（2027-01-02，永久保留精简档位）

`v0.1.75` 正式公开于 2027-01-02T08:57:08Z，Release ID `507418397`，标题 `v0.1.75 Lite`；annotated tag 对象 `9c4ffb2ba030b18a07e9e0585188ed908cf3b1b6` → `7429a6d373001d038a947d876d5542e4b0181757`（tree `006af6aa20a1f1878108ddd7030f2172a004a424`）。正式 source-lock blob `1e9d378301937c965944195da97f6cf292b4ef3c`；相比 v0.1.74 仅 Android 客户端前进，20条 Go pin/官方 sing-ffi/Apple/Desktop/Cronet native 未变。用户明确决定永久保留精简档位，不恢复 Full、不维护双档。完整锁以本版 tag 树为准。[版本页](releases/v0.1.75.md) · [发布事实](modules/ci-release.md) · [交接](../docs/releases/RELEASE-0.1.75-HANDOFF.md) · [施工回溯](../docs/releases/RELEASE-0.1.75-RETROSPECTIVE.md)。[当前档位与能力表](modules/lite-build-profile-0175.md)；历史协议模块的源码机制与 0.1.75 的实际默认注册范围需分别核对。下方为历史发布身份。

### 本版正式消费锁

| 模块 / 客户端 | 发布 pin |
|---|---|
| 20 条 Go 模块 pin | **与 v0.1.74 逐项相同**；权威值见正式 tag 树的 `release/source-lock.json`，本版未升级 `go.mod`/`go.sum` |
| `clients/apple` | `7b72a33b19604590d8830813a5e4e63489a19c81`（不变） |
| `clients/android` | `5a2c5354857e8ccd835426d7949b7a314c05e51b`（由 `8d7c4a436c8c44b83ecd64ba7e281024c5728a61` 前进，0.1.75/763 锁） |
| `clients/desktop` | `642111f7222a120150d42c51417661c2f4927ff8`（不变） |
| `clients/desktop/dashboard` | `a342eae3f28571ff39c9397724b21e55114fcaa9`（不变） |

`v0.1.75 Lite` 是用户最终决定**永久保留**的精简档位：不删除协议源码、不改业务逻辑、不修改依赖版本、不恢复 Full、不做双档。
CLI/mobile/FFI 保留的白名单、被移除能力、最终 exact-SHA 门禁、Android 真实双 ABI 锁、Windows Lite 内存预算及全部施工困难见[施工回溯](../docs/releases/RELEASE-0.1.75-RETROSPECTIVE.md)。29 个 Cronet 原生模块不变，按正式锁的 `cronet_native.module_shas` 读取。

## v0.1.74 正式发布身份（2027-01-01）

`v0.1.74` 正式公开于 2027-01-01T17:37:33Z，Release ID `506724973`，tag 对象 `aece5e2f9ede03cedadfe4cbcdc4a3329c565fae` → `3e0868e38c0d7d15572c78b4eb159a7083b5929e`（tree `c9288055adb9db90028add0168830f8657b7dfc1`）。正式锁 blob `ca0c0a7caea1fed201a55c922b6fa99ee54370f5`；与 v0.1.73 相比 Apple → `7b72a33b19604590d8830813a5e4e63489a19c81`、Android → `8d7c4a436c8c44b83ecd64ba7e281024c5728a61`，20 条锁定 Go pin、官方 sing-ffi beta.8与 Desktop/Dashboard/Cronet native 未变。完整锁以本版 tag 树为准。[版本页](releases/v0.1.74.md) · [发布事实](modules/ci-release.md) · [交接](../docs/releases/RELEASE-0.1.74-HANDOFF.md)。下方为历史发布身份。

### 本版正式消费锁

| 模块 / 客户端 | 发布 pin |
|---|---|
| `github.com/sagernet/sing` | `e51548d08f7a` |
| `github.com/sagernet/sing-tun` | `ee382fbcf9bc` |
| `github.com/sagernet/sing-quic` | `60f87a76104b` |
| `github.com/sagernet/quic-go` | `d709a498751f` |
| `github.com/metacubex/utls` | `c6684e030883` |
| `github.com/sagernet/wireguard-go` | `20c14314dacf` |
| `github.com/sagernet/sing-anytls` | `73917437d02b` |
| `github.com/sagernet/sing-shadowsocks` | `ad597980a2ee` |
| `github.com/sagernet/sing-shadowsocks2` | `526e5ea332fa` |
| `github.com/sagernet/sing-vmess` | `6a8cac5c40b9` |
| `github.com/sagernet/sing-mux` | `f1652b9a6e77` |
| `github.com/enfein/mieru/v3` | `834596bf16f7` |
| `github.com/sagernet/cronet-go` | `c04c832660c6` |
| `github.com/sagernet/cronet-go/all` | `c04c832660c6` |
| `github.com/sagernet/sing-openconnect` | `e9d7982ee7ab` |
| `github.com/sagernet/tailscale` | `8b84cd1404c8` |
| `github.com/sagernet/sing-ikev2` | `5bd8e02afba1` |
| `github.com/sagernet/sing-usbip` | `45cf17b55ae5` |
| `github.com/sagernet/sing-cloudflared` | `5e5d4e97223e` |
| `golang.org/x/net` | `b6668d91e6c3` |
| `clients/apple` | `7b72a33b19604590d8830813a5e4e63489a19c81` |
| `clients/android` | `5a2c5354857e8ccd835426d7949b7a314c05e51b` |
| `clients/desktop` | `642111f7222a120150d42c51417661c2f4927ff8` |
| `clients/desktop/dashboard` | `a342eae3f28571ff39c9397724b21e55114fcaa9` |

29 个 Cronet 原生模块未变，按正式锁的 `cronet_native.module_shas` 逐项读取。

`v0.1.74` 是已公开的内存保护 hotfix：修复内存熔断只约束当前会话，移除跨启动持久恢复锁/设置入口与自定义通知 opt-in。Go 47 MiB 熔断策略不变。Android 绑定来自内核 `a1a338159ce9` 的真实双 ABI AAR（ARM64 run `53162749785`、x86_64 run `53162767623`，均 attempt 1），AAR 版本为 0.1.74。

## v0.1.71 发布身份（2026-12-31）

`v0.1.71` 正式发布于 2026-12-31T11:48:09Z，Release ID `505294798`。tag 对象 `a4e5ee2d6ab7acbbe163b0a63469187382866bd3` → `f434ca5fcc64a8498d889cedbd27cb9706102d91`。发布清单 `release/source-lock.json` blob `3801b74d5871d3faf3e02c858df7e03f954d2d2a`（release_version `0.1.71`）；主仓自 `v0.1.70` 可达新增 690 个提交，第一父链 368，合并 2；客户端 pin 均变化。这是发布身份与增量覆盖目标；版本页已补齐逐仓消费清单与仓库反向索引，不代表完整模块重审或全量验收。见 [版本页](releases/v0.1.71.md) · [发布事实](modules/ci-release.md) · [发布交接](../docs/releases/RELEASE-0.1.71-HANDOFF.md) · [子仓库](modules/child-repositories.md)。

## v0.1.70 发布身份（2026-12-26）

`v0.1.70` 正式发布于 2026-12-26T10:50:49Z。tag 对象 `a418ad9407f3664b84e26579b10508651565a309` → `0c4deb5a138c780146108c062b4039da3b068372`。发布锁 `f37e00c722cdb367463534ee914c31af09081a7a`，主仓 30 个提交，Apple 1 个，Android 3 个。见 [版本页](releases/v0.1.70.md) · [发布事实](modules/ci-release.md) · [子仓库](modules/child-repositories.md)。

### 发布前工作树消费快照（2026-12-27，历史）

以下记录当前 `release/source-lock.json` 中相对 v0.1.69/v0.1.70 已前进的 Go pins，以及本pin候选对 `clients/desktop` 的非发布消费更新；用于避免模块表把历史发布 pin 当成当前消费；这是发布前的历史快照，不代表完整验收。v0.1.71 已于 2026-12-31 正式发布，最终发布 pin 以本页顶部发布身份和 v0.1.71 tag 树为准。其他模块与 clients 仍以当前 source-lock 及下方历史表为准。

2027-01-01 R3 iOS/macOS 候选的**历史工作树消费**：`clients/apple` = `4b5800e697e5533d1a89268632174f0a9667e3da`。它在 v0.1.71 发布 pin a9b1533 之上加入进程查询能力声明，并保持既有 PacketFlow overlay 锚点，另同步一个测试-only的实际statusInterval签名断言；父仓候选 go.mod/go.sum 另将官方 `sing-ffi` 升至 `v0.1.0-beta.8`。该 pin 是候选/临时分支观察（远端正 main 仍 a9b，gitlink/lock/allowlist 已同步候选724），当时尚非正式发布或 16 键签收；真机与正式发布边界见 [专项报告](reports/2027-01-01-ios-memory-ffi.md)。

| 模块 | 当前 pin（非发布 tag 锁） | 当前消费说明 |
|---|---|---|
| `github.com/sagernet/sing` | `e51548d08f7a` | `v0.9.7-0.20261229122412-e51548d08f7a`；2026-12-28 B211-D05 pause回调锁序修复（sing fork 分支 `v171/b211-d05-pause-callbacks`，父 `f48399f2f5af`）：state access在快照后、回调前释放；独立transition互斥串行化状态迁移与同步回调投递；保留原子幂等快路径并增加回归测试。独立PASS仅窄D05（Windows12PASS、WSL -race12PASS无数据竞争）；相反状态同步重入仍等待，Unregister不再等待已快照回调；原kernel runtimecoord race重新验收另记。root/test replace消费该候选；fork dev仍bd59；未Release。 Next pin candidate B342: 2026-12-29 B342 root pin consumption candidate on testing841d21ecf9c64ff589210bedc2abd777bc08c455: reviewed fork branch v171/b342-sing-atomic-write tip e51548d08f7a6a46267974ea2eb8e3b573c1071f, direct child fd2742ab6fe2. Canonical36ef201ba83372f2b3da4c424476d817f0c6074b adds the exact +23-line WriteFileAtomic helper (crypto/rand temp suffix, O_EXCL create, write/sync/close first-error ordering, rename, cleanup on post-open error); manager.go blob equals canonical and canonical changes no callers. Codex batch136 Technical PASS exacte515; owner branch approved reviewed dependency source. Root/test consume Go direct-VCS v0.9.7-0.20261229122412-e51548d08f7a Sum h1:HeyCI/m6dijlwg5d1nyRXb2dS8IYpiioMphD8EctxKw= GoModSum h1:K3Owt3xPhHugvlnlPPxZJ/exXdaJfEPOTNorGk4AXjo= via normal download/tidy. Root consumer validation recorded in r3/B342-SING-ATOMIC-ROOT-PIN.md; helper has no existing production callers; no live device/Release. Candidate awaits separate exact review. |
| `github.com/sagernet/sing-tun` | `ee382fbcf9bc` | `v0.9.7-0.20261231170737-ee382fbcf9bc`；2026-12-29 B263 round3 Wintun memmod测试 remediations（fork 分支 `v171/b263-round3-wintun-memmod`，父d60e0cb80016，父链已发布8f172保留B251）。batch89唯一阻断是Windows386测试误要求每个架构都注册exception table；bundled x86 DLL异常目录为空，loader正确留runtimeFuncs nil。生产canonical九文件改动不变，仅memmod_windows_test.go+6/-1改为从加载PE头异常目录判断期望注册/不注册，Free清理断言不变。Lead Windows386真实运行Wintun PASS（amd64-only foreign-DLL test按设计SKIP）、386 count10 PASS；amd64 PASS/count10 PASS；amd64/386/arm64整构建及386/arm64测试编译PASS；vet/gofmt/diffcheck PASS。残余无真实adapter/device/driver IOCTL/TUN流量，amd64/386运行验证、arm64仅编译，无race/高负载；root/test pin候选，固定Codex重审pending，未Release。 | Next pin candidate B344: 2026-12-29 B344 root pin consumption candidate on testing5c30ab82a958acea592b504fca9940a481da692e: reviewed fork branch v171/b344-singtun-forward-loopback tip 43645edd2cf32b9ca6979f3850b6dbd313290c5e, direct child of pinned19b27f0944f1. Canonical399e602e5448cadbe9bd3e31489e4a9b7450b3cb adds +6 lines of opt-in library capability: StackOptions.ForwardLoopback bool, Go.forwardLoopback copied in NewGo, and dropNonUnicast allows loopback after the existing broadcast and UDP-only multicast guards. Default remains false; no root user-facing option/config wiring and no production call site changed. Codex batch139 Technical PASS exact43645; owner branch approved reviewed dependency source. Fork r3/B344-SINGTUN-FORWARD-LOOPBACK: 21-case pure filter matrix plus NewGo propagation tests PASS Windows and WSL focused -race; full fork package has documented privilege/census baseline failures. Root/test consume Go direct-VCS v0.9.7-0.20261229125027-43645edd2cf3 Sum h1:4h45Zwcmk3/+qTxnjdmrl1zLxL5gjKuQQVaeDp+aWyA= GoModSum h1:QjTvjGYEgjGWNvv+x0xidK2FiWNXuVaVTM7tofj36p8=. Root consumer validation recorded r3/B344-SINGTUN-ROOT-PIN.md; no live TUN/device/Release; candidate awaits separate exact review. Next pin candidate M05-05c: 2027-01-01 local root consumption candidate on testing8296057e pins pushed independently accepted fork branch v172/m05-udpnat-burst tip ee382fbcf9bcd088cef9024dc104479a2489d37d (pseudo-version v0.9.7-0.20261231170737-ee382fbcf9bc). Fork adds internal UDPNatOptions.PacketQueueCapacity default64 through StackOptions/NewGo/getOrCreate with nonblocking enqueue, byte caps and close unchanged; root adds internal device.Options capacity, forces zero for System, and selects512 only for MASQUE ServerEndpoint. Local candidate only; not merged/pushed/Release; evidence under r4/m05-preh3/exact-side/fix-candidate/root-candidate. |
| `github.com/sagernet/sing-usbip` | `45cf17b55ae5` | `v0.0.0-20261229113928-45cf17b55ae5`；2026-12-28 B264 owner-fork bounded Darwin backport（官方require `v0.0.0-20261220060220-7b255b498dca` 保留，replace fork 分支 `v171/b264-usbip-15aa-backport`，父exact pin7b255）：仅`iousbhost_sdk.h`/`usbhost_darwin.m`两文件+70/-21，两blob等于canonical15aa21b7d738、API兼容并避开546702大重构；接口cleanup/alternate setting/pipe invalidation/进程信号guard。r262作者与r227独立source PASS，模块Windows/Linux测试/vet与darwin/arm64 CGO0编译PASS；无macOS SDK/cgo/IOUSBHost运行/设备。root/test以replace消费真实proxy版本与sums，modverify/tidy-diff及with_usbip消费者adapter/service/daemon/libbox编译PASS。固定Codex待审，未Release。 Next pin candidate B341: 2026-12-29 B341 root pin consumption candidate on testing52bc8bc62d8b7ae7c455fe1d63d5cd9f60eeb1c3: reviewed fork branch v171/b341-usbip-empty-initial tip45cf17b55ae536bd46398f9679ce0d47c25293a7, direct child of pinned4ed0bbb28871. Canonical8c7044b630de95f92af64034f2a345d17ebe62af is the exact remote_client.go +3/-2 nil-vs-empty initial snapshot notification; fork adds pure state/net.Pipe regression tests. Codex batch132 Technical PASS exact45cf; r262 source review full production file equals canonical. Fork r3/B341-USBIP-EMPTY-INITIAL: full/focused Windows and WSL race tests, vet PASS. Root consumption via Go direct VCS pseudo-version v0.0.0-20261229113928-45cf17b55ae5 Sum h1:HkJor/jyE2AW9/8sX75kmeIHNPT7xV+swlL/AwjYzhg= GoModSum h1:ADAZZU85MnM91XNhd2TdZRTaIbA7RjTZuQ1KCHcUbNg=. Root/test tidy, modverify, with_usbip compile/vet and USBIP consumer tests PASS Windows+WSL; no live USB hardware/device. Candidate awaits separate exact review; no Release. |
| `github.com/sagernet/sing-quic` | `60f87a76104b` | `v0.7.2-0.20261228120850-60f87a76104b`；2026-12-28 B233 BBR吞吐canonical bde8d2c8158b修复（sing-quic fork 分支 `v171/b233-bbr-throughput`，父5a8e9cefbef1）：pacer blob与canonical一致，新增4x maxBurstPacingDelayMultiplier；bandwidth_sampler采用Microseconds比值、零/负/subµs边界与受检128位乘除正向饱和，普通结果等价canonical。新增101行测试；独立r227 PASS exact60f87 focused11算术+4burst、全12模块/vet/gofmt/0alloc bench、WSL Go1.27.5 selected -race15sub无race；base5a8红。root/test pin消费；无live QUIC吞吐/ARM/设备或增益保证，未Release。 |
| `github.com/sagernet/sing-quic` | `b01512f14452` | `v0.7.2-0.20261227080029-b01512f14452`；2026-12-27 S69-1 Hysteria2 TCP response padding 候选（fork 分支 v171/up-69-quic-padding，直接基于 fork main e70ba9003b00，ahead 1）：`WriteTCPResponse` 的 padding 由 `buffer.Extend` 改为 `common.Must(buffer.WriteZeroN(paddingLen))`，显式零填充以避免复用池化 buffer 时保留旧字节；新增 278 行 poisoned-buffer 回归测试。Fork worker 验证：Windows targeted protocol tests/vet PASS、WSL race PASS、旧 `buffer.Extend` 负例 32 个测试失败事件（4 顶层 + 28 子测试）。仅限此 TCP response padding zero-fill，不代表完整 #69/UP-01；真实 peer interop 未测试。Root/test pin 元数据已同步待 one combined S69-1 Fusion Package review；当前 testing 为 `b761dfac64aa`，未消费本 pin，仍需 exact authorization。No release。 |
| `github.com/sagernet/sing-shadowsocks` | `ad597980a2ee` | `v0.2.9-0.20261227094313-ad597980a2ee`；2026-12-27 S69-3 Shadowsocks-2022 padding zero-fill 候选（fork 分支 v171/up-69-ss-padding，直接基于 fork dev 22b76cd75792 的 replay-salt 修复，ahead 1）：`shadowaead_2022/protocol.go` 三处与 `shadowaead_2022/service.go` 一处 padding 由 `Extend` 改为 `common.Must(...WriteZeroN(paddingLen))`（与上游 c2a6315dad87 四 hunk 一致）；新增 656 行 poisoned-buffer 回归测试 `shadowaead_2022/padding_zero_test.go`，3 files +660/-4。Fork worker 验证 Windows focused/package/module/vet/gofmt PASS、WSL race PASS、旧 Extend 负控 4 顶层/18 叶子失败；pin worker 复核下载模块 zip 30/30 条目与 fork commit 一致、下载模块全测试、短负控与 root 消费测试见 r3/B05P-S69-SS-PIN。Root/test pin 元数据已同步待 combined S69-3 Fusion Package review；当前 testing a0634383d09d 尚未消费本 pin，仍需 exact authorization。No release。 |
| `github.com/sagernet/sing-shadowsocks2` | `526e5ea332fa` | `v0.0.0-20261228121025-526e5ea332fa`；2026-12-28 B234无效包丢弃（sing-shadowsocks2 fork 分支 `v171/b234-ss2-invalid-drop`，父217b1c9f4048）：按canonical52ade8ab7e95为none/AEAD/shadowstream/2022 ReadPacket与WaitReadPacket补齐malformed丢弃重试，唯一terminal ErrTooManyServerSessions；2022重复/窗口/session语义不变，新增4文件593行测试。独立r262 PASS exact526e focused9、全模块/race/vet/gofmt、base217b红线9/9；仅合成单测无live UDP/e2e/fuzz/Windows/ARM。root/test pin消费；malformed-only可重试至transport/deadline，未Release。 |
| `github.com/sagernet/quic-go` | `d709a498751f` | `v0.61.1-0.20261230193449-d709a498751f`；2026-12-31 M-05 GOAWAY test-only race fix（fork 分支 `v171/m05-goaway-test-race`，父 `d2f1ca59c2ca`）：发布分支 commit `d709a498751f00185c9fc458e48c4ec860d8ac96` 仅修改 `http3/pool_goaway_round10_test.go`，在读取 `clientConn`/`goAwayCtx` 前等待既有 `dialing` 完成通道，建立与异步 dial/`newClientConn` 写入的 happens-before，不改变生产行为。WSL Go1.27.5 `-race` 完整 http3 38 PASS/0 RACE、targeted count50 50 PASS/0 RACE；当前候选工作树消费，未发布、未Release。 |
| `github.com/sagernet/sing-anytls` | `73917437d02b` | `v0.0.0-20261226183345-73917437d02b`，M-11 deadline/retire pin；当前工作树消费。 |
| `github.com/sagernet/sing-vmess` | `6a8cac5c40b9` | `v0.2.9-0.20261227094559-6a8cac5c40b9`；2026-12-27 S69-4 + UP-01 #73 sing-vmess 候选（fork 分支 v171/up-69-vmess-69-73，直接基于此前 pin 1cd23119eab9，ahead 2：A 0c3680cf7f3e S69-4 VMess/Vision padding zero-fill 与 AEAD encodeHeader 错误保护；B 6a8cac5c40b9 #73 mux ended-session 写拒绝与按 stream 指针关闭）：base..head 7 files +1028/-41，source-only 3 files +60/-41，4 个新测试文件 968 行；fork worker 验证 Windows focused/package/module/vet/gofmt PASS、WSL race PASS、旧源码/旧 mux 负控失败；pin-aware consumer 接线：protocol/vless/encryption/vision.go 的 expectedSingVMessReplacement 由 v0.2.9-0.20261226161123-1cd23119eab9 精确更新为 v0.2.9-0.20261227094559-6a8cac5c40b9（仅期望身份与审计注释，未删/跳过/弱化守卫；接线前 2 个 Vision tripwire 按设计红，接线后 root vless 全 PASS）；pin worker 复核 canonical pseudo/sums、下载模块 zip 45/45 条目与 fork commit 一致、root/test verify/tidy/list、root protocol/vmess+vless 消费者测试、下载模块全测试、vet/gofmt、JSON/pin-runs schema/knowledge facts/diffcheck 见 r3/B06P-S69-VMESS-UP73-PIN。root/test pin 元数据已同步待 combined S69-4+#73 Fusion Package review；当前 testing a0634383d09d 尚未消费此 pin，仍需 exact authorization。No release。 |
| `github.com/sagernet/sing-vmess` | `1cd23119eab9` | `v0.2.9-0.20261226161123-1cd23119eab9`，当前工作树测试消费。 |
| `github.com/sagernet/tailscale` | `8b84cd1404c8` | `v1.106.3-sing-box-1.15-mod.1.0.20261227071001-8b84cd1404c8`；2026-12-28 B245 netcheck空HostName守卫（owner fork 分支 `v171/b245-tailscale-emptyhost`，父官方 mod.1 pin `ebd0640814fe`）：`net/netcheck/netcheck.go` 的 `nodeAddrPort` 在proto switch后若HostName为空直接返回zero,false，不再对空串调用lookupIPAddr；新增`netcheck_dns_test.go` fake resolver回归。独立r205 Windows Go1.27.5 exact pinned source+test红线（空host IPv4OnlyProbeIPv6/IPv6OnlyProbeIPv4失败），候选3top/6sub+full ./net/netcheck0.085s+vet/gofmt PASS。root/test以replace消费该owner fork、官方require保留；无live DNS/DERP；未Release。 |
| `github.com/sagernet/sing-mux` | `f1652b9a6e77` | `v0.3.10-0.20261228123115-f1652b9a6e77`；2026-12-28 B238固定destination-address（fork 分支 `v171/b238-mux-destination`，父52f77ecdaf9a）：clientPacketConn ReadFrom/ReadPacket/WaitReadPacket与服务端ReadFrom仅在成功读取后设置domain Socksaddr/IP UDPAddr，错误路径保留；PacketAddr与padding/minStreams不动；3个生产post blob与canonical cea218a一致，新增231行domain/IPv4/IPv6+错误对照测试。独立m14 PASS exactf165 focused18leaves/full/vet/WSL race1.030无race、base红线12失败；仅模块合成单测无live UDP/peer/fuzz/设备。root/test消费该pin，未Release。 |
| `github.com/sagernet/sing-ikev2` | `5bd8e02afba1` | `v0.0.0-20261228155048-5bd8e02afba1`；2026-12-28 B237 legacy certificate signature auth（owner fork 分支 `v171/b262-ikev2-legacy`，父官方当前pin `10b5bf01520b`）：canonical cb455528经GitHub API核验PGP，唯一生产改动 `crypto_certificate.go` -3，仅删去generic negotiated下拒绝legacy RSA/ECDSA方法的错误降级守卫，保留generic协商与签名/曲线/身份校验；新增202行真实生成RSA2048/P256自签证书正负/tamper/wrong-key/curve/truncation/FQDN tests。因Go proxy无法解析canonical unreachable commit，root/test保留官方require并以owner fork replace消费backport；r246独立PASS、Windows/WSL focused/full/vet/gofmt、WSL race PASS，父+测试旧错误red。无live IKE handshake/strongSwan互操作/嵌套test模块/Windows race；未Release。 |
| `github.com/sagernet/sing-openconnect` | `e9d7982ee7ab` | `v0.1.1-0.20261228125357-e9d7982ee7ab`；2026-12-28 B239保持alive stalled-write DPD（owner fork 分支 `v171/b239-openconnect-dpd`，父官方pin `af1e0fb9e9c7`，保留五个pin-only提交）：canonical `89c742e08215` CSTP/GPST/PPP 写截止时间与已收数据重置，CSTP/GPST真实TLS net.Pipe停滞写超时测试。独立r244 scoped PASS（exact deps临时外部modfile caveat）及固定Codex batch73B Technical PASS；root/test replace消费该pin，无live VPN/设备，未Release。 |
| `github.com/sagernet/cronet-go` | `c04c832660c6` | 2026-12-27 M-10 Go-only 修复：root replace `v0.0.1-143.0.7499.109-2.0.20261226232802-c04c832660c6`；cronet-go fork go=`c04c832660c645a7a8a4d66275af29b4339d628d`；当前工作树非发布消费。 |
| `github.com/sagernet/cronet-go/all` | `c04c832660c6` | 2026-12-27 同 fork go commit `c04c832660c645a7a8a4d66275af29b4339d628d`；all replace `v0.0.0-20261226232802-c04c832660c6`；其 go.mod 仍指 root e01869dd56bf、29 native lib pins 未变。 |
| `clients/android` | `2606f3de3049c3754c4b70fe01f401f2489fb079` | 2027-01-01 v0.1.72 release client: lock-only C `c64a3f49` 的 version-only child D `2606f3de`，仅把 `version.properties` 从 0.1.71/759 调整为 0.1.72/760，libbox lock 字节不变。真实官方双ABI producer仍为 kernel `e8b615a2179b` 的 ARM64 run `53063887123`、x86_64 run `53063926738`（attempt1），四个AAR/ZIP/manifest/lock已验证；root B `47b5f72cbe` 将 consumer/gitlink/source-lock 指向D。selector proof须由workflow针对D新候选重算，Android instrumentation、真实设备和正式签名仍未验证。 |
| `clients/apple` | `a9b1533777c4ca11221e351ca6b1e37db3770fcf` | 2026-12-31 cleanup后P2非发布消费：将旧发布线b6781677合入生命周期主线4a945d9f（共同祖先3cd7d437）得a9b1533，保留两侧改动；fixed Codex batch216源码合并PASS；Windows Swift语法解析+111项纯Foundation XCTest通过；根仓 fafa2144 上 Apple client run52936648637首次attempt成功完成真实iOS unsigned/selfsign IPA与macOS unsigned DMG Xcode构建及已安装Libbox的sing-ffi ABI验证（resolved Apple a9b1533）。仍无真机/原生运行、签名/公证或TestFlight；最终发布候选需按最终SHA重验，native runtime gates OPEN。 |
| `github.com/sagernet/sing-cloudflared` | `5e5d4e97223e` | 非发布当前工作树消费：cloudflared closure-fix owner fork branch `v171/up-next-cloudflared-closure` tip `5e5d4e97223eab0234c35b68481130bd03232380`（伪版本 `v0.1.4-0.20261229162152-5e5d4e97223e`），三提交在旧官方 git pin 52a3a5dde868 之上；移植上游90d26 closure通知到relay，fake-tunnel+loopback主机回归通过；真实 Cloudflare 边缘/实际 H2/QUIC 传输/设备未验，full root/nested/tidy 未完成。 |
| `golang.org/x/net` | `b6668d91e6c3` | 非发布当前工作树消费：M15 unread-close/stalled-writer owner fork branch `v171/m15-xnet-v063-flowcredit` tip `b6668d91e6c35e7fdd61c6b34e7dd50fe597771d`（真实上游 v0.63.0 tag e573c118 基础上 backport；伪版本 `v0.63.1-0.20261229162311-b6668d91e6c3`），coalesced deferred flow credit 修复；Windows/WSLrace focused+actualClose 通过；full parity/network/ABI 未验。 |
| `clients/desktop` | `642111f7222a120150d42c51417661c2f4927ff8` | 2026-12-30 r244 root consumption candidate: one-line version.json `go_version` go1.27.4→go1.27.5 fix from parent08c7444b (`v171/r244-desktop-go1275`); fixes declared-toolchain daemon build against root9faa Go1.27.5+`tlsdemote256ecc=0` (1.27.4 failed unknown godebug; 1.27.5 build_boxdd PASS). Existing B290 NSIS/Linux candidate changes remain; nested dashboard a342 unchanged. Received batch164 exact Technical+Publication PASS fac746413ab9e36a39ad58d9d1b574a7c402c7b6; normal FF published; runtime artifacts/full acceptance/Release still open. |

`nested`候选：`clients/desktop/dashboard` = `a342eae3f28571ff39c9397724b21e55114fcaa9`（pinned1822+canonical c586一行CSS；host-static验证`.toolbar :global(.menu)`进入`-webkit-app-region:no-drag`组且ui.tsx菜单节点为消费者）。这是B267候选，非发布pin、未计COVERED。

### v0.1.70 正式依赖 pin（13 Go + 3 clients，另列嵌套 Dashboard）

Go、Cronet 原生层、Desktop 与嵌套 Dashboard 沿用下方 v0.1.69 表的相同值。两项变化如下。

| 模块 | 正式 pin | 说明 |
|---|---|---|
| `clients/apple` | `b6781677cf1bbe6d03e5d3ad623b7a19f89e0159` | 后台暂停本地状态订阅，前台按视图需求恢复刷新。 |
| `clients/android` | `ed0a251201bb6b56ab90c76e33f68118433d8071` | SFA 0.1.70/758，ARM64 `51925178913`、x86_64 `51925183790`，生产者 `fbcaa819efb4`。 |

## v0.1.69 发布身份（2026-12-26）

| | |
|---|---|
| 版本 | `release/JIEJIE_VERSION` = `0.1.69`；`v0.1.69^{}:release/source-lock.json` 的 `release_version` 同值，blob `d4c9614fe903e0491b224f4dea1d86bfc265890e` |
| 发布身份 | **`v0.1.69` 已公开**：annotated tag `80d8d37b400297fea35cf8a34c52bad6a4c5c1a0` → 剥离 **`959b88c72ecbc365877634f12bf710e65a4db75d`**；[Release](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.69) ID `497906368`，createdAt `2026-12-26T01:15:37Z`，publishedAt **`2026-12-26T01:16:19Z`**，`isDraft=false`、`isPrerelease=false`，11 项附件共 472,060,999 B；发布时正文 API 13,547 UTF-8 bytes、SHA256 `272e3f493c20ffcfbec009b016aa00a325d365375598c4890b3e25711941a4d0`（与 tag CHANGELOG 经 `release-notes.py` 提取一致） |
| 发布时范围 | `v0.1.68^{}..v0.1.69^{}` = **114 commits**（first-parent 114、merge 0），**218 files / +28,299 −1,121**；13 Go pin + 3 clients + nested Dashboard；最终 runtime 为 r8 签收 `fb760e7bef6c57f1be7369a755c7eddb60481d6d`，其后仅发布输入/证据接线（Android `f39c96c` 版本号、pin/selector proof、Apple CI 测试 env 接线），不计运行时变化 |
| pin 来源 | `v0.1.69^{}:release/source-lock.json`（blob `d4c9614f…`）：13 Go + 3 clients；`clients/android=f39c96c3d4f280a359c5627eb15601fbde0ab465`（0.1.69/757，双 ABI producer `fb760e7be`），`clients/apple=e16ed4ed5a48959af049e1724661a5d66a0bb896`；逐条见下方 [v0.1.69 正式依赖 pin](#v0.1.69-正式依赖-pin13-go--3-clients另列嵌套-dashboard) |
| 发布运行/下游 | `Kernel release` **51873321192 attempt 1 success**；审批 run `51873203139` 产生 annotated `release-approval/v0.1.69` `3a197326b262c53f5c0a429060a30fd312cbda50`（approved_at `2026-12-26T00:49:36Z`）。Satelite **excluded**；iPhone TestFlight preflight `51876497328` attempt1 success（仅 probe）、upload `51876701617` attempt1 success，build `202612260920`，durable receipt `f448511c…` state `uploaded`、upload_exit=0、uploaded_at `2026-12-26T01:30:08Z`；**ASC processing/内部测试组未读回（not-checked）**；macOS TestFlight 本轮未执行；版本页 **FILLED** |
| 广泛 Production Baseline | 仍为 `0.1.45` 的 `3032ca5199dbd151be0b2cd006fba191b87cc1e8`（历史完整校准点）；本轮为 v0.1.69 版本范围刷新，不宣称全库/全模块重审完成 |

## v0.1.68 发布身份（2026-12-25）

v0.1.68 已于 2026-12-25T04:33:15Z 公开，11 项附件，Satelite 按审批排除。TestFlight 最终结果待回读。正式 tag 剥离到 `d684aa66b436b0537abc4add23edcf69c2b2e425`。正式锁与文档更新基点 `aba6caacfc` 的锁一致。发布后有工作流修订，代码变更范围按正式 tag 计算。详见 [发布事实](modules/ci-release.md)、[版本页](releases/v0.1.68.md) 和 [消费表](modules/child-repositories.md)。模块级全库校准仍保留历史基线。

> **历史公开版：`v0.1.67`（2026-12-21 发布）**。公开 annotated tag `v0.1.67` object `2e46bfe5dd7a9ebdce283ce511e588951111d6f8` → peeled **`da0687ff6ce7c7f8354a716b40de57b593930471`**；GitHub Release published `2026-12-21T20:57:55Z`，非 draft/非 prerelease，11 项附件、无 DMG，正文 1580 chars；正式发布运行 `Kernel release` **50889276403** success。最终候选/公开代码树 = `da0687ff6ce7`。上游/发布事实/附件见 [ci-release.md](modules/ci-release.md) 的 `v0.1.67 发布事实`，变化见 [releases/v0.1.67.md](releases/v0.1.67.md)。
>
> **下游/边界（v0.1.67）**：**Satelite 严格 excluded**（用户/Codex 裁定，`client_plan.satelite=excluded`），本版不适用 Satelite 发布；iOS/macOS TestFlight upload `50898033074` completed/success（preflight `50897836811`；build `202612212102`，仅上传层），**Apple-side processing/内部测试组未确认**；设备/物理网络/外网/长期压力未验。版本页覆盖 `FILLED`（缺口见 §7）。v0.1.66 的 P3-TUN 深度覆盖见 [09 附录](reports/p3-tun-integration-2026-12-21/09-r1-r23-early-coverage-appendix.md)（知识归并，不重跑物理验证），不是对 v0.1.67 全模块重审。

## v0.1.67 发布身份（2026-12-21 公开）

| | |
|---|---|
| 版本 | `release/JIEJIE_VERSION` 在发布树为 `0.1.67`，`v0.1.67^{}:release/source-lock.json` 的 `release_version` 同值；后续版本的 pin 见下方消费表 |
| 发布身份 | **`v0.1.67` 已公开**：annotated `2e46bfe5dd7a9ebdce283ce511e588951111d6f8` → 剥离 `da0687ff6ce7c7f8354a716b40de57b593930471`；发布时间 `2026-12-21T20:57:55Z`，11 项附件、无 DMG，`SHA256SUMS` 1,035 B，正文 1580 chars 回读非空 |
| 发布时范围 | `v0.1.66^{}..v0.1.67^{}` = 15 commits，39 files / +1349 −155；13 Go pin + 3 clients + nested dashboard；QUIC 接收流生命周期、SFA 应用内更新、订阅代理专项修复 |
| 下游 | Satelite **excluded**（不适用 tag/客户端/versionCode）；TF upload `50898033074` success（build `202612212102`，仅上传层，ASC 处理/内部组未回查）；版本页覆盖 `FILLED`（范围与缺口见 v0.1.67 页） |

## v0.1.66 发布身份（2026-12-21 公开，历史快照）

| | |
|---|---|
| 版本 | `release/JIEJIE_VERSION` = `0.1.66`，`release/source-lock.json` 的 `release_version` 同值 |
| 发布身份 | **`v0.1.66` 已公开**：annotated `fced0a9816ad40e7441543ff93926f5421da440b` → 剥离 `1d022440784ca5c19917b4c08907950f2a0dd052`；发布时间 `2026-12-21T11:14:32Z`，11 项附件、无 DMG；`SHA256SUMS` 1,035 B（sha256 e5fc9d565959…）；Release 正文发布时为空，后续发布说明另行回填 |
| 发布时范围 | `v0.1.65^{}..v0.1.66^{}` = **761 commits**（first-parent 399、merge 26），**1142 files / +70867 −54891**；13 Go pin + 3 clients + nested dashboard；P3-TUN 全链安全/协议/生命周期/客户端/发布工程 |
| pin 来源 | `v0.1.66^{}:release/source-lock.json`（不是后续 testing tip；后续若前进，tag 树不变）：`go_modules` **13 条** + `clients` **3 条** + `nested` 1；`nested` = `clients/desktop/dashboard` **`1822cfc4f5911b81861cf85c1504de882c919b0f`**（非 null） |
| 当前消费（树 tip，非发布锁） | 公开后继续开发的 `testing` tip 可能前进；此页/下方 pin 表截至 1d022/0.1.66 公开快照。最终 pin 逐条见 `v0.1.66^{}` 的 source-lock 与 §下；未来新提交另算 |
| 广泛 Production Baseline | 仍为 `0.1.45` 的 `3032ca5199dbd151be0b2cd006fba191b87cc1e8`（历史完整校准点）；本轮不宣称全库/全模块重审完成 |
| 下游发布面 | Satelite **已公开回读**（5 附件、67c3b9e、code78）；TestFlight upload **50791347628 success**（两平台 build 202612211133；仅上传层，ASC/内部测试组未验证） |

## 0.1.65 发布身份（2026-12-16 公开）与 testing 后续 pin（非发布）

本段保留 0.1.65 的公开身份；其下 pin 表已按 2026-12-21 候选 `605d24e228` 的锁更新，**不是
v0.1.65 tag 树的发布锁**（发布时 10 条 Go pin；当前 13 条，另 3 条 client）。下方 0.1.63 及更早
段落保留为历史，不再作为当前消费入口。

| | |
|---|---|
| 版本 | `release/JIEJIE_VERSION` = `0.1.65`，`release/source-lock.json` 的 `release_version` 同值 |
| 发布身份 | **`v0.1.65` 已公开**：annotated tag `7e1732791e8f7c649a5fbb6aeba5f8e4640b9856` → 剥离 `569dcc2f187355c4b4672907f7267d04d65b7020`；发布时间 2026-12-16T19:08:19Z，11 项附件、无 DMG、`SHA256SUMS` 1,035 B；正文经 Codex 起草后由用户重写并回填（4 仓 38 口径）；回读 `gh release view v0.1.65 --json assets,publishedAt,body` |
| pin 来源 | 下方 16 条是**当前工作树** `release/source-lock.json`（13 Go + 3 clients；`release_version=0.1.66`；在 605d24e228 之上含 2026-12-21 r25 dashboard alignment；非 v0.1.65 tag 的发布锁）；`nested` 的 `clients/desktop/dashboard` 记录实际 gitlink 并单列在下表之后 |
| 发布时范围 | 2026-12-16 的 `v0.1.65`：iPhone 自签配置导入（副本模式/沙盒暂存/安全读取）、Hako UI 接线与全面审计修复、三轮 Codex 复审修复、Android 0.1.65/753 锁与双 ABI AAR 绑定；发布时 Go pin 10 条与 0.1.64 相同，Apple `7931887adec1`/Android `f58052134250`；168 行内容完整性 `CONTENT-COMPLETE=NO`。这些是发布历史，不是当前消费 pin |
| 候选知识目标 | 当前 `testing` 候选是上节 `605d24e228`（版本 0.1.66，未发布）；v0.1.65 发布树为 `569dcc2f…`。客户端消费以当前 `release/source-lock.json` 与下表为准；真机 `IOS-FI-01`/`IOS-FI-04` 仍 `NEEDS_DEVICE` |

### v0.1.69 正式依赖 pin（13 Go + 3 clients，另列嵌套 Dashboard）

> **来源：`v0.1.69^{}:release/source-lock.json`（blob `d4c9614fe903e0491b224f4dea1d86bfc265890e`），不是树 tip。** 相对 `v0.1.68^{}` 的发布锁，sing、sing-tun、clients/apple 前进，clients/android 从 `319ec9bc…` 前进到 `f39c96c3…`（先更新双 ABI 绑定，再调整版本号）；其余 pin、Cronet 原生层、Desktop 与 nested Dashboard 均同前。最终 tag 及锁已回读，逐条见下方表。

| 模块 | pin | 说明 |
|---|---|---|
| `github.com/sagernet/sing` | `696f5d21c77e` | 2026-12-26 内存回收闭环：pin `v0.9.7-0.20261225155007-696f5d21c77e`（fork branch `mem-reclaim/sing`；Go buffer 真实 backing capacity 与最终 Release observer，叠加 chain/session-association 修复；宿主证据见本仓内存闭环报告） |
| `github.com/sagernet/sing-tun` | `9b2d94171635` | 2026-12-26 内存回收闭环：pin `v0.9.7-0.20261225143307-9b2d94171635`（fork branch `mem-reclaim/sing-tun`；TUNMemoryControl 生命周期有界回执与 trim 后旧 read-window 封闭；宿主证据见 A2/内存闭环报告） |
| `github.com/sagernet/sing-quic` | `e70ba9003b00` | 2026-12-21 round41 独立复核 PASS：pin `v0.7.2-0.20261221024453-e70ba9003b00`（TUIC/Hysteria2/Hysteria1 newOfferContext 保留触发 demand 的 context values、共享 offer 生命周期绑定 client ctx、waiter cancel/deadline 仅结束自身等待） |
| `github.com/sagernet/quic-go` | `0614fe229ad0` | 2026-12-22 post066 消费：pin `v0.61.1-0.20261221161256-0614fe229ad0`（完整/空 FIN 后 CancelRead 保持 EOF、partial FIN 与可靠 reset 真实错误、FIN dequeue 后 RESET_STREAM_AT 可靠边界当次返回真实错误、frame/credit 一次性；http3 maybeReplaceError typed-nil 防御；q-verify 复验 PASS；JJB-POST066 Q-01–Q-04） |
| `github.com/metacubex/utls` | `c6684e030883` | 2026-12-21 round23 独立复核 PASS：pin `v1.8.8-0.20261220160810-c6684e030883`（LRU nil guard、cookie-only HRR coverage；实际消费的 uTLS module path） |
| `github.com/sagernet/wireguard-go` | `20c14314dacf` | 2026-12-21 round26 消费：pin `v0.8.0-awg.4.0.20261220201525-20c14314dacf`（AWG3.1 random_trailers/hybrid handshake 候选先全 unmask 再按 MAC1 边界判定；policy controlled） |
| `github.com/sagernet/sing-anytls` | `71fe2dcbcf16` | 2026-12-21 round25b 独立复核 PASS：pin `v0.0.0-20261220192832-71fe2dcbcf16`（idleExpiryState 单 RLock 原子 snapshot，消除 stale-T0 cleanup window；保留 no-reuse/deadline/padding 语义） |
| `github.com/sagernet/sing-shadowsocks` | `22b76cd75792` | 2026-12-21 round26 新 fork 消费（dev）：pin `v0.2.9-0.20261220201244-22b76cd75792`（replayFilter check-add 移至完整头部认证之后，阻止未认证 salt 污染） |
| `github.com/sagernet/sing-shadowsocks2` | `0683bfcbab71` | 2026-12-21 round27 新 fork 消费（branch `dev`，已 force-update 到审核 SHA；旧 upstream dev 46f0d2 归档为 `archive/upstream-dev-46f0d2`）：pin `v0.0.0-20261220220941-0683bfcbab71`（基于实际上游 46f0d2 的干净发布分支；ShadowStream plaintext 拷贝、shadowio 锁、2022 server-session/readResponse 修复） |
| `github.com/sagernet/sing-vmess` | `0fd6b4954fb2` | 2026-12-21 round26 新 fork 消费（dev）：pin `v0.2.9-0.20261220202826-0fd6b4954fb2`（VLESS Vision 短分片头缓存、VMess AEAD/legacy 短读、AEAD nonce 65537 耗尽拒绝） |
| `github.com/enfein/mieru/v3` | `834596bf16f7` | 2026-12-21 round26 消费：pin `v3.39.1-0.20261220203228-834596bf16f7`（默认禁用 UDP，显式 AllowInsecureLegacyPacketNonce opt-in + capability gate，kernel SDK 所需） |
| `github.com/sagernet/cronet-go` | `2b465c6aa954` | 2026-12-24 E07 受控 native generation（Build run 51599105339 attempt1，main f3c5f2cf4e65 → go 7ea82bd9ec8c，声明 darwin_arm64/ios_arm64 字节变）+ H2 受控 Go-only（run 51627494918 attempt1，main 1551d3948e79，publish-go-only success）：go tip / root replace `2b465c6aa9540afea5046d1d70bbb02bf38d11e3`，canonical `v0.0.1-143.0.7499.109-2.0.20261224173351-2b465c6aa954`；root require 为父 build `v0.0.1-143.0.7499.109-2.0.20261224172335-e01869dd56bf`；五个 controlled libs require+replace 均为 `5cb02380d61d`，其余 24 个 require `05d39c3f300a`、replace 保持 `956013155a1e` |
| `github.com/sagernet/cronet-go/all` | `2b465c6aa954` | 2026-12-24 H2 Go-only aggregate：生成提交 2b465c6aa954（父 build e01869dd56bf，main 1551d3948e79）`v0.0.0-20261224173351-2b465c6aa954`；其 go.mod 指 root e01869dd56bf、五个 5cb02380d61d lib、24 个 05d39c3f300a require（内核 replace 保持五 5cb + 24 956013155a1e） |
| `clients/apple` | `e16ed4ed5a48959af049e1724661a5d66a0bb896` | 2026-12-26 内存回收闭环：fork branch `mem04/apple-consumer-fix`（基于 main 3cd7d43744ca；加入诊断导出的隔离残稿读取/类型明确导出、PowerReport 仅 TF/自签默认开、PacketFlow 旧代 fence 与预算低水位修复）；发布前本地仅 Windows Swift hostcheck/parse，最终 M 的 Apple CI（`51869910018`）与正式 release（`51873321192`）在真实 macOS runner 用 Xcode 成功编译 Libbox/iOS/selfsign，仍无真机结论 |
| `clients/android` | `f39c96c3d4f280a359c5627eb15601fbde0ab465` | 2026-12-26 v0.1.69 release preparation: direct child of binding-generated `801365de2f02` (itself lock-only on verified `319ec9bca2bd`, generated from ARM64 run `51849047710` attempt1 + x86_64 run `51849077760` attempt1 at kernel `fb760e7bef6c`). This child changes only `version.properties` VERSION_CODE 756→757 and VERSION_NAME 0.1.68→0.1.69 for the SFA signed APK contract; lock bytes, sing-ffi Kotlin sources, AARs and their real producer binding are unchanged. |
| `clients/desktop` | `15ba7327a6613eb646ff8fbdf17a89bee9d26e26` | 2026-12-21 release gate：修复electron-builder 26.18.1经cross-spawn调NSIS shim的引号错位（直接真实makensis.exe），并保留子进程失败退出码；Dashboard1822嵌套pin不变，最终1d022 Windows build audit `50772446156` + runtime `50775887226`/`50775938189` success（NSIS 直接 makensis + exit code 传播）；Electron 真窗口未验 |

`nested`：`clients/desktop/dashboard` = `1822cfc4f5911b81861cf85c1504de882c919b0f`。2026-12-21 r25 alignment（parent 3b6d4eea；source-lock 记录实际 gitlink；behind 0）

> 本表由 `scripts/ci/check-knowledge-facts.py` 门禁守着：锁里每一条 pin 都必须在本文件里与它所属的模块/子仓名出现在同一行。

## 0.1.63 发布与依赖 pin 校准（2026-12-16，sing-ffi 迁移）

本段是当前入口：它校准**已发布版本与依赖 pin 表**及客户端入口数字。0.1.62 段保留为已发布历史，不再作为当前消费入口。

| | |
|---|---|
| 版本 | `release/JIEJIE_VERSION` = `0.1.63`，`release/source-lock.json` 的 `release_version` 同值 |
| 发布身份 | **`v0.1.63` 已公开**：annotated tag `ba41142171b7641970f71828f31ad49aec2c7490` → 剥离 `ef649d2e35351f9ab9c9df2f4b3eade875fa3431`，发布于 2026-12-15T20:08:09Z，11 项附件、无 DMG、正文「略」；`v0.1.62` 的 tag、11 项资产与消费锁保持已发布不变 |
| pin 来源 | `release/source-lock.json`：`go_modules` 10 条 + `clients` 3 条 = **13 条**；`nested` 的 `clients/desktop/dashboard` 单列在下表之后 |
| 校准范围 | 将内核 libbox 与 Android/Apple/Satelite 迁移到 `sing-ffi`（value types、批量连接事件、async LocalDNS 等），替换 gomobile/gobind；保留 fork 身份/发布链；168 行内容完整性仍为 `CONTENT-COMPLETE=NO` |
| 知识库目标 | 内核 `0.1.63` 发布树（`ef649d2e3`）与 `testing` 当前消费；客户端消费以本表与 `release/source-lock.json` 为准 |

### 0.1.63 依赖 pin（13 条）

下表逐条抄自当前 `release/source-lock.json`，并与 `go.mod`/`test/go.mod` 的 replace 与客户端 gitlink 对照。

| 模块 | pin | 说明 |
|---|---|---|
| `github.com/sagernet/sing` | `ba6f3196f2f8` | 0.1.63 继续消费；真实合并 `703a6b8c4579`，behind 0 |
| `github.com/sagernet/sing-tun` | `a5acba8dbb23` | 0.1.63 继续消费；保留 fork 的 NAT/流表/分片/内存 TUN 行为，behind 0 |
| `github.com/sagernet/sing-quic` | `fc25c33986b6` | 内容合并 `a512d1004402`，behind 0 |
| `github.com/sagernet/quic-go` | `5dcec28705e3` | 内容合并（169 文件） |
| `github.com/metacubex/utls` | `66ffa90de8c2` | behind 0，无需合并 |
| `github.com/sagernet/wireguard-go` | `6d7af26281a1` | controlled pin |
| `github.com/sagernet/sing-anytls` | `63e840ef247f` | 仅祖先记录（上游那条已被 `f386524` 超集覆盖） |
| `github.com/enfein/mieru/v3` | `5f60842f44d4` | 0.1.63 继续消费；吸收上游 `717b4589e618`（空闲 underlay 回收入口保留），behind 0 |
| `github.com/sagernet/cronet-go` | `956013155a1e` | 0.1.63 继续消费（受控代次复用，29 个原生归档与根模块同一提交） |
| `github.com/sagernet/cronet-go/all` | `956013155a1e` | 与根模块同一 pin，`go_modules` 的第二条 |
| `clients/apple` | `b341b088e214d84232d605982c09bf453ce3fc3c` | 0.1.64 候选：0.1.63（a813014）之上的 `b341b08` 只改 `HakoHomeView.swift`（恢复 Hako 首页配对口令卡表面），保留 sing-ffi SwiftPM Libbox 与 fork 身份；`check-libbox-abi.sh --client-root clients/apple --skip-pin` 通过 |
| `clients/android` | `368b651032445216d7258f48e69d2cd132d9882a` | 0.1.64 发布候选：客户端 `VERSION_NAME=0.1.64` / `VERSION_CODE=752`，`libbox.lock.properties` 指向内核 `c08c451f1` 重建的双 ABI AAR（ARM64 run `49770170442` / x86_64 run `49770178172`）；含按核心 `Identity()` 的监听者注册表迁移 |
| `clients/desktop` | `15ba7327a6613eb646ff8fbdf17a89bee9d26e26` | 2026-12-21 release gate：修复electron-builder 26.18.1经cross-spawn调NSIS shim的引号错位（直接真实makensis.exe），并保留子进程失败退出码；Dashboard1822嵌套pin不变，最终1d022 Windows build audit `50772446156` + runtime `50775887226`/`50775938189` success（NSIS 直接 makensis + exit code 传播）；Electron 真窗口未验 |

`nested`：`clients/desktop/dashboard` = `c66bde290eb8960d1ff33b53442bcff70977615f`。 2026-12-17（behind 0）

> 这张表由 `scripts/ci/check-knowledge-facts.py` 门禁守着：锁里每一条 pin 都必须在本文件里与它所属的模块/子仓名出现在同一行。

## 0.1.62 依赖 pin 校准（2026-12-15）

本段是当前入口：它校准**依赖 pin 表**与客户端入口数字。上一段（0.1.60，历史）仍保留其被发布身份与范围说明，不再作为当前消费入口。

| | |
|---|---|
| 版本 | `release/JIEJIE_VERSION` = `0.1.62`，`release/source-lock.json` 的 `release_version` 同值 |
| 发布身份 | **`v0.1.62` 已打 tag 并发布**：annotated tag `b5ac6ad9f3e324a4691747b6dfafc7a7ca6dee89` → 剥离 `5bed62ead7b067c2683f6426fbac159eb0879689`；`published_at=2026-12-15T04:28:02Z`，11 项附件、无 DMG；Release 正文写「略」。逐条见 [`releases/v0.1.62.md`](releases/v0.1.62.md) |
| pin 来源 | `release/source-lock.json`：`go_modules` 10 条 + `clients` 3 条 = **13 条**；`nested` 的 `clients/desktop/dashboard` 单列在下表之后 |
| 校准范围 | 只更新 pin 表与客户端入口；0.1.62 之后的客户端上游合并保持 0.1.62 gomobile ABI，未吸收需要 sing-ffi/新 FFI API 的上游客户端提交；168 行内容完整性仍为 `CONTENT-COMPLETE=NO` |
| 知识库目标 | 内核 `5bed62ead7b067c2683f6426fbac159eb0879689`（v0.1.62 发布快照；README 当前目标），客户端同步后的 consumption 以本表与 `release/source-lock.json` 为准 |

### 0.1.62 依赖 pin（13 条）

下表逐条抄自当前 `release/source-lock.json`，并与 `go.mod`/`test/go.mod` 的 replace 与客户端 gitlink 对照；客户端三项是 2026-12-15 上游真实合并后的 fork `main`。

| 模块 | pin | 说明 |
|---|---|---|
| `github.com/sagernet/sing` | `ba6f3196f2f8` | 0.1.62 消费；真实合并 `703a6b8c4579`，behind 0（详见上一版 pin 说明与依赖处置） |
| `github.com/sagernet/sing-tun` | `a5acba8dbb23` | 0.1.62 消费；专门合入轮次，保留 fork 的 NAT/流表/分片/内存 TUN 行为，behind 0 |
| `github.com/sagernet/sing-quic` | `fc25c33986b6` | 内容合并 `a512d1004402`，behind 0 |
| `github.com/sagernet/quic-go` | `5dcec28705e3` | 内容合并（169 文件） |
| `github.com/metacubex/utls` | `66ffa90de8c2` | behind 0，无需合并 |
| `github.com/sagernet/wireguard-go` | `6d7af26281a1` | controlled pin；维护 tip `7e0ef17` 与之树相同，本次只更新观察值 |
| `github.com/sagernet/sing-anytls` | `63e840ef247f` | 仅祖先记录（上游那条已被 `f386524` 超集覆盖） |
| `github.com/enfein/mieru/v3` | `5f60842f44d4` | 0.1.62 消费；吸收上游 `717b4589e618`（空闲 underlay 回收入口保留），behind 0 |
| `github.com/sagernet/cronet-go` | `956013155a1e` | 0.1.62 继续消费（受控代次复用，29 个原生归档与根模块同一提交）；7078 是未来独立候选 |
| `github.com/sagernet/cronet-go/all` | `956013155a1e` | 与根模块同一 pin，`go_modules` 的第二条 |
| `clients/apple` | `e8a8553c7bf11f8f28b6ad43b6f65e67761c5819` | 2026-12-15 二次真实合并 upstream/dev@142bbdc7605（上游 force-push 重写；第二父），behind 0；保留 JiejieBox 身份/underAppStore/自签配置与 0.1.62 gomobile ABI；吸收 APNs 路由修复；sing-ffi/value-types/libbox-query 迁移未吸收；Xcode 构建待 macOS 验证 |
| `clients/android` | `d752ef1daddf23bcb4d5a148bcdc832f62a8eb8f` | 2026-12-15 二次真实合并 upstream/dev@c97956fb（第二父），保留 0.1.62/750、libbox 锁与 gomobile ABI；吸收日志选择模式/泄漏/Taildrop 修复；behind 0；本地 debug 编译与单测通过 |
| `clients/desktop` | `15ba7327a6613eb646ff8fbdf17a89bee9d26e26` | 2026-12-21 release gate：修复electron-builder 26.18.1经cross-spawn调NSIS shim的引号错位（直接真实makensis.exe），并保留子进程失败退出码；Dashboard1822嵌套pin不变，最终1d022 Windows build audit `50772446156` + runtime `50775887226`/`50775938189` success（NSIS 直接 makensis + exit code 传播）；Electron 真窗口未验 |

`nested`：`clients/desktop/dashboard` = `c66bde290eb8960d1ff33b53442bcff70977615f`（2026-12-15 二次真实合并 upstream/main@e994369，behind 0；保留 fork 选择请求身份/urlTest 语义）。 2026-12-17（behind 0）

> 这张表由 `scripts/ci/check-knowledge-facts.py` 门禁守着：锁里每一条 pin 都必须在本文件里与它所属的模块/子仓名出现在同一行。换锁时忘了同步这里，会被当场拦住。

## 0.1.60 依赖 pin 校准（2026-12-06，历史）

本段是 0.1.60 的历史入口（当前入口见上面的 0.1.62 段）：它只校准**依赖 pin 表**。下一段标题仍是 0.1.59，那段记录的是 0.1.59 的发布身份、上游祖先与「覆盖不到的范围」，仍然有效，**不因本段重写**；但它的 pin 表属于 0.1.59 树 tip，已不是当前消费。

| | |
|---|---|
| 版本 | `release/JIEJIE_VERSION` = `0.1.60`，`release/source-lock.json` 的 `release_version` 同值 |
| 发布身份 | **`v0.1.60` 已打 tag 并发布**（2026-12-12 更正：annotated tag `f57846e134f9` → 剥离 `a46a30cb83b4`，`published_at=2026-12-09T19:39:21Z`，12 项附件）。本段 2026-12-06 写作时该 tag 尚不存在，原文「尚未打 tag / `git cat-file -t` 报 not a valid object」只对当时成立；发布身份以 tag 树为准，逐条见 [`releases/v0.1.60.md`](releases/v0.1.60.md) |
| pin 来源 | `release/source-lock.json`：`go_modules` 10 条 + `clients` 3 条 = **13 条**（`cronet-go` 与 `cronet-go/all` 同 pin，占两条）；`nested` 的 `clients/desktop/dashboard` 单列在下表之后 |
| 校准范围 | 只换 pin 表；0.1.59 之后的模块正文、行为与平台增量**未**在本轮重审（见下一段「这一节覆盖不到的范围」） |
| 知识库目标 | 内核 `33f5a8e563732ee6d884510168514b582f3b2a85`（本知识库当前描述的候选，由 `README.md` §开发入口声明） |

> **2026-12-12 指向性更正（版本知识库专项，不改本表数值）。** 本表的 pin 逐条等于**树 tip**
> `be9468b04`（2026-12-12）的 `release/source-lock.json`，**不等于**本段声明的「知识库目标 `33f5a8e563`」
> 那把锁：`33f5a8e563` 的锁与已发布 `v0.1.60`（剥离 `a46a30cb8`）的锁相同
> （`sing dd446587d3fa`、`mieru 68aa038ab582`、`clients/apple 28d68283b97b`，实测三条）。
> 所以本表是「**当前消费**」，不是「v0.1.60 发布了什么」；发布身份以 tag 的锁为准，逐条见
> [`releases/v0.1.60.md`](releases/v0.1.60.md) §4。「知识库目标」这一行本轮未重算，保留原值待下一轮刷新。

### 0.1.60 依赖 pin（13 条）

下表逐条抄自 0.1.60 的 `release/source-lock.json`，并与 `go.mod` 的 `replace` 逐条对照（10 条 Go replace + 3 条子仓 gitlink）。**它不是 `v0.1.59` tag 的 pin**：tag 剥离 `42912dab3` 对应的是 0.1.59 的锁集，逐条见下一段。

| 模块 | pin | 说明 |
|---|---|---|
| `github.com/sagernet/sing` | `ba6f3196f2f8` | 2026-12-14 真实合并 `703a6b8c4579`（22 个上游提交）：network 并行拨号的 stagger/取消/空目标、socks UDP 批量与未指定绑定地址修复、cache 的 `Clear` 与锁读、`winiphlpapi` 套接字归属查询、`domain` mmap 构造、`http` 读错误关闭上游。冲突集中在 fork 自有的 `common/bufio` 快速路径（`copy_direct.go`、`counter_packet_conn.go` 与 Darwin 批量 sendto 测试）：保留 fork 实现，上游 `89066b4`/`fecee68` 的批量分配与 sendto 属同层替代，未采纳。`common/network/multi.go` 保留 fork 的取消与退化处理。behind 0 |
| `github.com/sagernet/sing-tun` | `a5acba8dbb23` | 2026-12-15 专门合入轮次（`e988951e998a` → 本提交）：真实合并 `upstream/dev@587e0212a6ed`，60 个冲突按 A→B→C→D 解完，**保留 fork 全部本阶段行为**（NAT 生命周期/耗尽不缓存拒绝、TCP 泄漏、有界流表、分片重组、非阻塞判定、内存 TUN、ping 端口），采纳上游认证用户维度（`UserHandler`、`WritePacketsWithUser`、`flowKey.user`、`JudgeFlowWithUser`、`GVisorUser.Users`、`NewDNSPacketWithUser`、`OpenUDPSession`）并 fail-closed 收口；`BufferProfile` API 撤下单列差额。behind 0 / ahead 622（`refs/remotes/upstream/dev`）。适配用例 `stack_go_reassembly_order_test.go`、`stack_go_dispatch_parsed_judge_test.go`、`user_dimension_test.go`、`stack_gvisor_user_test.go` |
| `github.com/sagernet/sing-quic` | `fc25c33986b6` | 内容合并：真实合并 `a512d1004402`，behind 0 |
| `github.com/sagernet/quic-go` | `5dcec28705e3` | 内容合并（169 文件） |
| `github.com/metacubex/utls` | `66ffa90de8c2` | behind 0，无需合并 |
| `github.com/sagernet/wireguard-go` | `6d7af26281a1` | 2026-12-14 单提交吸收：cherry-pick 上游 `e688beddfd07`（failed bind 后保留配置的 listen port，仅动 `device/device.go`/`device/uapi.go`，不碰 `tun.Device.Read`，因此不触发下方 tailscale 的约束）。behind 0。**注意**：`awg3-inject` 分支对 `tun.Device.Read` 的改动仍在，tailscale 的钉住关系不变 |
| `github.com/sagernet/sing-anytls` | `63e840ef247f` | 仅祖先记录（上游那条已被 `f386524` 超集覆盖） |
| `github.com/enfein/mieru/v3` | `5f60842f44d4` | 2026-12-15 吸收上游 `main@717b4589e618` 两条提交（`e00f194` 新 TCP 分片流模式、`717b458` 废弃 `userHintIsMandatory`），旧配置兼容用例覆盖；`protocol/mieru` 语义不变（L05 空闲 underlay 回收入口仍在）。behind 0 / ahead 30（`refs/remotes/upstream/main`）。此前记录：`94ca75505773` 为空闲 underlay 回收入口（`CloseIdleConnections`）；更早真实合并 `4ebaaae1e627` |
| `github.com/sagernet/cronet-go` | `956013155a1e` | 生成线已按 Go 1.27.4 cgo/link 修复重建；29 个原生归档与根模块同一提交 |
| `github.com/sagernet/cronet-go/all` | `956013155a1e` | 与根模块同一 pin，`go_modules` 的第二条 |
| `clients/apple` | `b56aaf78fecd551308b78bc6030560e3fe24f611` | 子仓 gitlink（Apple 客户端 pin） |
| `clients/android` | `1a88b668b3629f2c1ffa36f23279e2c79c4e3c96` | 2026-12-15 0.1.62 发布绑定（Vision ABI 修复后重建）：客户端 `VERSION_NAME=0.1.62` / `VERSION_CODE=750`，`libbox.lock.properties` 指向在 `3a2032778` 重建的 0.1.62 双 ABI 生产者——ARM64 run `49454810365`（main `320a3743` / legacy `2413b542`）、x86_64 run `49454816059`（main `35680944` / legacy `67a2e71d`）；`rebind` 从树派生并与生产者一致，`binding verify` 全链 PASS |
| `clients/desktop` | `15ba7327a6613eb646ff8fbdf17a89bee9d26e26` | 2026-12-21 release gate：修复electron-builder 26.18.1经cross-spawn调NSIS shim的引号错位（直接真实makensis.exe），并保留子进程失败退出码；Dashboard1822嵌套pin不变，最终1d022 Windows build audit `50772446156` + runtime `50775887226`/`50775938189` success（NSIS 直接 makensis + exit code 传播）；Electron 真窗口未验 |

`nested`：`clients/desktop/dashboard` = `63a68d8cb2a7e18494b4022c70bbef2e5753014e`（不在这 13 条内，单独列出）。

> 这张表由 `scripts/ci/check-knowledge-facts.py` 门禁守着：锁里每一条 pin 都必须在本文件里与它所属的模块/子仓名出现在同一行，否则门禁失败。换锁时忘了同步这里，会被当场拦住。

## 0.1.59 上游融合基线（2026-12-02）

本段记录 0.1.59 的发布身份与彼时 pin 表（当前 pin 表见上一段）。它替换「最新基线」的位置，但**不撤销**下方 0.1.46 及更早章节的固定目标——那些章节仍按各自目标
计算增量。

| | |
|---|---|
| 已发布身份 | `v0.1.59`，tag 对象 `490ee019bdd3`，剥离到 **`42912dab39acbd944642bbabfaaa5b4225353828`** |
| 当前消费（树 tip） | `574533d32e6a` —— `release: record the runs that built the new pin set` |
| 版本 | `release/JIEJIE_VERSION` = `0.1.59`，`release/source-lock.json` 的 `release_version` 同值 |
| 上游祖先 | `SagerNet/sing-box@testing` 的 `21ce047e1941` 已是产品分支祖先，behind 0（合并提交 `7347a794c`，树 `05b59218db` 与第一父逐字节相同） |
| 内容完整性 | **`CONTENT-COMPLETE = NO`**：101 条上游提交全部有处置，行为级吸收 11 行（上游 10 + 我方 1） |

### 当前依赖 pin（**属于树 tip `574533d3`，锁 `0514dece96a6`**）

下表**不是** `v0.1.59` tag 的 pin。tag 剥离 `42912dab3` 对应锁 `ff5af4f39bd5`，其中 6 条与下表不同：
`sing 4f6e9634fb36`、`sing-tun f13bd4869eab`、`sing-quic 08d3812472b6`、`quic-go 61b6144fd83e`、
`sing-anytls 460710636c7f`、`mieru d89f0af1f92c`（`wireguard-go f29ef572d821` 与 `cronet-go b9f445ddb1f4` 两版相同）。
**按「当前验收目标」指向 tag checkout 的读者会看到另一组 pin**，这是有意的：tag 是发布身份，树 tip 是当前消费。

> **2026-12-03 指向性更正（B3-4 台账审计；不刷新知识库）。** 本节的身份是树 tip `574533d3`、sing-tun pin `586d2d0bc32f`。本轮实际消费的树 tip 是 `963ab6453`，sing-tun pin 是 **`583a76efd6b7`**（`go.mod` replace 与 `release/source-lock.json` 一致）。下表 sing-tun 行的“零 Go 差异”**不成立**：`586d2d0` 虽以 `f1dd9d4` 为父提交，树相对 `f1dd9d4` 仍是 **160 文件 / +14452 −5518**；当前 pin 相对 `f1dd9d4` 是 **156 文件 / +14989 −4167**（其中 6 个 redirect 文件因 B2-1 改回上游实现而与 `f1dd9d4` 逐字节相同）。53 条 `DEFERRED` 的逐项处置与锚点见 [sing-tun-107 台账](../docs/fork/sing-tun-107-ledger.md)：42 个逻辑项 = 关闭 15 / B2 24 / B3 1 / Hako 2，并附漂移即失败的断言脚本。除本条指针外，本节其余内容未重审。

> **2026-12-04 指向性更正（C 路，文档同步；不刷新知识库）。** 下表 `cronet-go` 与 `clients/android` 两行按当前 `release/source-lock.json`（0.1.60 冻结，树 tip `d6996f13d`）更新：cronet `956013155a1e`、android `337641bfb237`。本节其余身份仍是 0.1.59 树 tip `574533d3` 的记录，**不等于**整节已按 0.1.60 重审。

| 模块 | pin | 说明 |
|---|---|---|
| `github.com/sagernet/sing` | `0b1cc6d4448f` | 内容合并 |
| `github.com/sagernet/sing-tun` | `586d2d0bc32f` | **仅祖先记录**（“零 Go 差异”已被上方 2026-12-03 更正推翻）：107 条中 53 条 `DEFERRED` |
| `github.com/sagernet/sing-quic` | `aff66bf5ed99` | 内容合并（`PacketInfo` 适配） |
| `github.com/sagernet/quic-go` | `5dcec28705e3` | 内容合并（169 文件） |
| `github.com/metacubex/utls` | `39d9a35c3b5b` | behind 0，无需合并 |
| `github.com/sagernet/wireguard-go` | `f29ef572d821` | **保持旧 pin**：新分支改了 `tun.Device.Read`，会破钉住的 tailscale |
| `github.com/sagernet/sing-anytls` | `5400ffb66368` | 仅祖先记录（上游那条已被 `f386524` 超集覆盖） |
| `github.com/enfein/mieru/v3` | `efe3cf8a2343` | 内容合并（`HashPassword` 拆分 + 关闭状态机） |
| `github.com/sagernet/cronet-go` | `956013155a1e` | 生成线已按 Go 1.27.4 cgo/link 修复重建；29 个原生归档与根模块同一提交 |
| `clients/apple` / `clients/android` / `clients/desktop` | `cb56592ece39` / `337641bfb237` / `cbd27f73d7ad` | android 是内存取证链 `feat/memory-trim-wiring` 的 pin（main 为 `9816e00`）；desktop 为 `policy=report`，落后 6 个 Linux 打包文件 |

### 这一节覆盖不到的范围

- **`v0.1.47`–`v0.1.59` 共 13 个已发布版本现在各有 `modules/ci-release.md` 的 §43.3 发布事实块，但没有逐版模块正文**（核实：`git grep -n -E '^## v0\.1\.(4[7-9]|5[0-9]) 发布事实' -- KNOWLEDGE/` 命中 13 行）。
  0.1.46 之前按各章固定目标；0.1.47–0.1.59 的代码/协议/平台增量仍未重审，不能把发布事实块当成「已覆盖」。
- 主仓台账里仍有 4 条上游行为未落地，其中 3 条仍缺：tailscale `v1.106.1`、tailssh、DNS 规则项。
  quic-go 的 `v0.66` 内容据其 pin 提交信息称已合入，但模块版本串仍显示 `v0.61.1-…`，**此处不单独断言已补上**。
- `sing-tun` 的 53 条延后内容、`cronet-go` 的 `go` 线重建、原生 29 模块，均未在本轮验证。

### 2026-12-04 实测增量与待校准模块（本轮只做定点刷新）

以本节记录的树 tip `574533d32e6a` 为起点、本轮基线 `293a925ef` 为终点实测：**196 个提交、326 个文件**（`git rev-list --count 574533d3..293a925ef`；`--no-merges --first-parent` 为 183 个提交）。本轮没有做全库重写，只刷新了一处已由代码固定的判定：

- `modules/dns-demand.md`：“覆盖整个 QNAME 的 NXDOMAIN 负缓存”一节里，`rewrite_ttl` 与零 SOA 头部 TTL 的读取次序已修复并有回归用例（原先记为 `UNVERIFIED`）。
- `ACCEPTANCE.md` 第 4.6 行随之从 `VERIFIED_SOURCE`（未重跑）升级为 `VERIFIED_UNIT`（2026-12-04 实跑 28 PASS / 0 FAIL）。

下列模块的正文在该区间内有源码改动，必须在下一轮完整校准时重核（按改动文件数排序；行号一律用符号名重新定位，不要沿用旧行号）：

| 模块 | 区间内改动 | 为什么必须重核 |
|---|---|---|
| `path-selection-validation.md` | `protocol/tailscale` 26、`transport/wireguard` 20、`common/tls` 6、`protocol/openvpn` 3、`protocol/openconnect` 3 | 启动期校验、detour 能力与 IP 隧道族行为 |
| `naive-http-transport.md` | `common/httpclient` 17、`transport/http` 14 | HTTP 客户端与 Naive 传输的消费者契约 |
| `libbox-platform-contract.md` | `experimental/libbox` 15、`adapter/outbound` 4 | ABI、平台事件与内存裁剪接线 |
| `ci-release.md` | `scripts/ci` 13、`.github/workflows` 9 | 门禁与产物所有权的新增和搬迁 |
| `masque-connectip.md` | `protocol/masque` 13、`transport/masque` 6 | CONNECT-IP 数据面与会话 |
| `mieru.md` | `protocol/mieru` 11 | 回退与网络重建 |
| `dns-demand.md` | `dns/transport` 7 | 传输组与私有解析器（D02 已定点刷新，其余段落未重核） |
| `power-mobile-lifecycle.md` | `service/oomkiller` 6、`internal/memmetrics` | 内存裁剪与危机策略（A2 整改） |
| `data-path-optimization.md` / `mtu-and-geometry.md` | `protocol/tun` 6、`common/sniff` 2 | TUN 数据面与嗅探 |
| `core-lifecycle-runtime.md` | `common/runtimecoord` 2、串行重载整改 | 串行重载与有界淘汰 |
| `outbound-provider.md` | `adapter/provider` 2、Provider 刷新 | 健康证据与对象交接（02 整改） |
| `child-repositories.md` | `clients/*` gitlink、cronet pin、嵌套 dashboard | 客户端 pin 与嵌套 pin |
| `build-pruning-release.md` | 构建档位与生成器 | 标签/档位改动 |

## 0.1.46 发布后专题增量（2026-11-13）

固定源码目标为已发布 `v0.1.46` / `c795bb5cbbcd9b6a4d2d2f18e854b629915335f5`。本次覆盖 TrustTunnel H3→H2 回退、DNS 测试同步修复、发布前检查与正式发布证据；见 [专题刷新](CALIBRATION-0.1.46.md)、[协议模块](modules/protocols-0145.md)和 [CI 发布模块](modules/ci-release.md)。全局广泛生产基线仍保留 `0067b03e377fbfbe5ecc7ae01d0deaf9e1e10f28`，0.1.45 专题与更早模块仍按各自固定目标计算增量；本次不宣称全仓重新验收。

## 2026-11-13 0.1.45 专题目标（Scoped target）

本轮按 [刷新报告](KNOWLEDGE_REFRESH_2026-11-13.md) 校准的源码目标为 `3032ca5199dbd151be0b2cd006fba191b87cc1e8`，在专题校准时 `testing` 与 `origin/testing` 均指向此提交；其后分支已前进，使用时须检查 `3032ca5..HEAD` 的增量。`v0.1.44^{commit}` 为 `3b6ec64f7145a2add99656d47caaa4f22a1cc478`，是目标祖先。0.1.45 此时是候选源码，不是已发布 Release。下方广泛生产基线 `0067b03e…` 仍是旧模块完整校准点；专题文档只覆盖其明确列出的模块。760 个 v0.1.44 之后的提交与 1951 个改动路径不因专题刷新自动视为全部审核完毕；在其余模块校准前不移动全局 Production Baseline。


## 2026-11-08 发布后专题增量（Scoped refresh）

| 范围 | 固定目标 |
| --- | --- |
| 2026-11-08 当时回读的公开正式版 | [内核 v0.1.44](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.44)，附注标签剥离后的提交 `3b6ec64f7145a2add99656d47caaa4f22a1cc478`；[正式运行 42391992312](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/actions/runs/42391992312) 成功，8 项公开附件已回读。[Satelite v0.1.44](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases/tag/v0.1.44) 独立签名构建与 5 项公开附件亦已回读。 |
| Provider、路径图、租约、Apple 回环与发布工具的专题目标 | 同一 `3b6ec64f7145a2add99656d47caaa4f22a1cc478`；覆盖与证据边界见 [2026-11-08 专题刷新](CALIBRATION-2026-11-08.md)。 |
| 全局广泛知识基线 | 仍保留 `0067b03e377fbfbe5ecc7ae01d0deaf9e1e10f28` 的 v0.1.34 快照；未逐条重审的旧模块继续从该基线计算增量。 |

本次发布后的 `CHANGELOG.md`、Release 指引和知识文档是文档增量，不改变 v0.1.44 tag 的生产源码。Android 客户端在另一仓库独立验收；其已发布结论来自该仓 [Release APK 42393794665](https://github.com/Piggy-Cat-bit-shadow/satelite-one/actions/runs/42393794665)，不能从内核 Release 成功推断。

## 2026-11-07 专题增量（Historical scoped refresh）

| 范围 | 固定目标 |
| --- | --- |
| 当时最近回读的公开正式版 | [v0.1.42](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.42)，剥离后的提交 `9856b04964b5b137e83bfed4d4a3ebcadb934ac0`。 |
| 出站 Provider 源码、配置与组集成 | `08bb7d67d3cefc0793058227b69e0481c30ae333`（`testing`，在 v0.1.42 之后） |
| 全局广泛知识基线 | 保留 2026-10-31 的 v0.1.34 快照，旧模块按各自覆盖范围计算增量 |

该次 Provider 增量从当时的专题 SHA 算起；后续到 v0.1.44 的变化见上方新专题。v0.1.42 当时的发布证据见 [v0.1.42 交接](../docs/releases/RELEASE-0.1.42-HANDOFF.md)，该次覆盖与未核验事项见 [2026-11-07 专题刷新](CALIBRATION-2026-11-07.md)。

## v0.1.39 的固定目标与增量覆盖（Release target and delta coverage）

2026-11-05 独立核对的正式发布目标为 **`fc7e400243d46a451b2dffbe68cb5a3147c66289` / v0.1.39**，与文档所在提交分开。已发布状态、子仓 pin、CI、模块覆盖和报告取代关系见 [增量校准](CALIBRATION-2026-11-05.md)。

下文 v0.1.34 仍是最后一次广泛知识基线，本轮不把未逐条重审的旧模块冒充当前版本全量认证。旧基线到 v0.1.39 有 **275 个提交**；当前使用模型是“广泛快照 + 本轮明确覆盖的增量 + 目标之后的 Git 变化”。
按本轮目标检查新增改动可用 `git diff --name-only fc7e400243d46a451b2dffbe68cb5a3147c66289..HEAD`；对未覆盖领域仍从旧基线计算，不能跳过中间增量。

## 当前校准基线——2026-10-31（Current calibrated baseline — 2026-10-31）

| 字段 | 取值与范围 |
|---|---|
| 仓库 / 分支 | `Piggy-Cat-bit-shadow/JiejieBox` / `testing`；先前的 `sing-box` 远端 URL 会重定向到本仓库 |
| 生产基线 | `0067b03e377fbfbe5ecc7ae01d0deaf9e1e10f28` —— 2026-10-31 广泛快照；此后已有生产变更，另见上方 v0.1.39 增量入口 |
| 发布基线 | [v0.1.34](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/releases/tag/v0.1.34)，发布于 2026-10-29 05:34:42 UTC，既不是 draft 也不是 prerelease；附注标签（annotated tag）剥离后指向生产基线 |
| 上游祖先 | 观察到的 `upstream/testing` `e5d91fa79f6319d5de940d6c81d81f0fe53b9476` 是合并基；祖先关系证明不了作者身份 |
| 上一个生产基线 | `dbcfc1d359d6ed818dfaaefb6d4e637b6e785f07`；基线到目标区间内有 12 个可达提交，包含知识库/文档 |
| 知识修订 | `git log -1 --format=%H -- KNOWLEDGE/BASELINE.md` |
| 基线之后的增量 | `git diff --name-only 0067b03e377fbfbe5ecc7ae01d0deaf9e1e10f28..HEAD` |

范围与继承下来的限制见 [2026-10-31 校准](CALIBRATION-2026-10-31.md)、它的
[全面的第二轮审阅](CALIBRATION-2026-10-31-REVIEW.md)，以及更早的台账。运行证据与 SHA 和
具体任务绑定；源码审阅或 CI 都证明不了真实设备行为。子仓库源码 pin 和独立观察到的分支头
是两类不同的事实。

## 历史 v0.1.9 基线（Historical v0.1.9 baseline）

下面的表格和叙述保留了 v0.1.9 那次审阅。它们不是当前基线，取值和结论只适用于那个历史修订。

| 字段 | 取值 | 如何重新测量 |
|---|---|---|
| 仓库 | `Piggy-Cat-bit-shadow/sing-box` | `git remote -v` |
| 产品分支 | `testing`（唯一的长期源码分支） | `git branch --show-current` |
| **生产基线** | `5fc4f9366a60202fdc7c98cd6fa280cceace65ba` | `git rev-parse v0.1.9^{commit}`；这不一定是 HEAD |
| 发布基线 | 标签 **`v0.1.9`** = 同一个提交 | `git rev-parse v0.1.9^{commit}` |
| 发布日期 | 2026-10-14 23:02:14 +0800（“test(wireguard): the census poll must not starve the goroutine it waits for”） | `git log -1 --format=%ci v0.1.9` |
| 基线时的分支版本 | `release/JIEJIE_VERSION` = `0.1.9` | `git show v0.1.9:release/JIEJIE_VERSION` |
| 上游项目 | `https://github.com/SagerNet/sing-box.git`（远端 `upstream`） | `git remote -v` |
| **历史上游锚点** | `e4b7e692f4545890bfc9d43960328e1449fa803b` —— 供 v0.1.9 时期的审阅使用 | 历史快照；针对目标与当前上游引用重新测量 |
| **分支分叉点（fork branch point）** | `0d91c4547921a7b72e9c9913e2bc6f3a556801e2` | 见下文 |
| 知识审阅时间 | 2026-10-14（在 v0.1.9 发布时刷新） | 本文件的 Git 历史 |
| 知识修订 | 动态解析 —— `git log -1 --format=%H -- KNOWLEDGE/BASELINE.md` | 不要硬编码 |
| **基线之后的生产增量** | 很大；动态检查，见上方的校准警告 | `git diff --name-only v0.1.9..HEAD` |

## 历史基线为何需要更新（Why the historical baseline needed updating）

上一个基线是 `a267e99e0`（= `v0.1.6`），它的增量行写着：

> **基线之后的生产增量**：**没有。** `v0.1.6..HEAD` 是 5 个提交，且**没有任何 `.go` 源码发生变化**。

这条静态描述在后续两个 release 期间已过期。刷新时重新核对的结果如下：

```sh
git rev-list --count a267e99e0..5fc4f9366     # 181        (the row said 5)
git diff --shortstat  a267e99e0 5fc4f9366     # 141 files changed, 33110 insertions(+), 1816 deletions(-)
git diff --name-only  a267e99e0 5fc4f9366 -- '*.go' ':(exclude)*_test.go'   # 12 files  (the row said 0)
```

有变更的 12 个生产文件：

```text
adapter/experimental.go              option/fast_path.go        route/fast_path.go
box.go                               option/outbound.go         route/route.go
cmd/internal/build_libbox/main.go    option/schema.go           route/router.go
experimental/boxdd/authenticode_windows.go
protocol/group/selector.go           protocol/group/urltest.go
```

这次失效说明：**基线之后的增量必须在使用时重新计算**，静态描述不会自动更新。若在 `v0.1.7` 至 `v0.1.9` 期间沿用旧结论，就可能误判已发布的 `fast_path` 组策略、根包（`box.go`）以及 Android/Apple 构建路径。

刷新把基线移到 `HEAD`，理由是变更的子系统已经对照当前源码审计过，而不是因为时间过去了。
`REFRESH.md` §39 列出了基线**不得**移动的条件；这里没有一条适用。

这次历史刷新针对增量涉及的行为核对了当时的源码；其中两个模块与源码不一致，并在同一轮刷新中修正：

* `modules/fast-path-group-policy.md` §6 声称 `canFastBypass` 资格门禁 *“unchanged
  by this field”*（中文：未被该字段改变），并且 *“none of the existing blocking conditions is bypassed.”*（中文：现有阻断条件都没有被绕过。）这实际上不成立：
  `route/route.go` 加了一个 `fastPathAuthorized` 参数，恰好放宽了一个阻断条件
  （`BypassRefusedOutboundChain`），用在已授权且全透明的链上。少了那个分支，这个特性就是
  惰性的，因为被路由进组的流总是有 `len(chain) >= 2`。
* `modules/data-path-optimization.md` §A.8 把出站链列为不在范围内。**不透明**组（opaque group）
  仍然如此，这也是 `loadbalance` 仍被拒绝的原因——但对声明了 `FastPathTransparent() bool`
  的组已经不成立。

`modules/core-lifecycle-runtime.md` §2 的**行锚点过期约 +47**，但架构方面的结论仍然成立；
锚点只是被标出来，没有统一平移——统一偏移从未逐锚点验证过，猜出来的行号会显得像权威结论。

**v0.1.9 那次审阅时，那个基线对所审计的子系统是最新的；它并不等于“每个模块的每一行都重新推导过”。**
增量没碰到的模块没有重读。
任何带 `file:line` 的模块陈述，依赖之前都该重新测量，测量时按 `modules/README.md`
§How to decide whether a module is still accurate 用
`git log --oneline v0.1.9..HEAD -- <path>`。

## 分支发布谱系（Fork release lineage）

下面的数据都是实测的，免得标签自己的对象和被它命名的提交混在一起。**每个分支标签都是附注标签
（annotated）**，所以 `git rev-parse vX` 返回的是 *标签对象*，而 `git rev-parse vX^{commit}` 返回的是
提交。拿错对象去做 diff，得到的是针对标签对象的 diff，那是另一回事。

| 标签 | 标签对象 | 提交（剥离后） | 日期 | 主题 |
|---|---|---|---|---|
| `v0.1.5` | `0b4725149` | `e70f3d2c8` | 2026-10-07 18:45:11 +0800 | release: correct version to v0.1.5 |
| `v0.1.6` | `a34dac049` | `a267e99e0` | 2026-10-12 11:53:53 +0800 | release: include Windows and Android artifacts |
| `v0.1.7` | `46361ea86` | `ccab3645d` | 2026-10-12 23:33:22 +0800 | fix(release): stage the Android AAR, its checksum and its record together |
| `v0.1.8` | `e4df57f03` | `455458c76` | 2026-10-14 21:12:08 +0800 | fix(release): resolve staged desktop installer path |
| `v0.1.9` | `58f99c630` | `5fc4f9366` | 2026-10-14 23:02:14 +0800 | test(wireguard): the census poll must not starve the goroutine it waits for |

**`v0.1.8` 是一个历史身份，绝不能挪。** 它作为 GitHub Release 发布时带了**六个**资产，
契约却要求七个，所以它既是一次*已知缺陷*的发布，也是一次被修复的发布。缺陷和它的修复
落在 `v0.1.9`；无论如何这个标签不可变。

## 两个基线不同，且两者都重要（The two baselines are different, and both matter）

```text
historical upstream anchor e4b7e692  used by the v0.1.9-era review
        │
        │  1,834 commits in the historical ancestor range to v0.1.6
        │  2,015 commits in the historical ancestor range to v0.1.9
        ▼
production baseline 5fc4f9366  tag v0.1.9 — last declared broad knowledge baseline
        │
        │  substantial production and documentation changes since that baseline
        ▼
HEAD                          current branch tip; re-measure, not necessarily a release
```

下面是实测结果，读者不必相信上面那张示意图：

```sh
git merge-base v0.1.9 refs/remotes/upstream/testing   # remeasure: the ref may be rewritten
git rev-parse refs/remotes/upstream/testing           # remeasure the locally recorded ref
git rev-list --count e4b7e692..a267e99e0              # 1834  (the v0.1.6 baseline)
git rev-list --count e4b7e692..v0.1.9                 # 2015
git rev-list --count v0.1.9 --not --remotes=upstream  # 2014 at that review; unreachable ancestry, not an authorship count
git rev-list --count a267e99e0..v0.1.9                # 181   (the delta this refresh absorbed)
git diff --shortstat e4b7e692 v0.1.9                  # see the row above
```

> 关于最后一行：**不要**把 `.go` 过滤器写成 `... | grep -c '\.go$'`。`grep -c` 在没有匹配时
> 打印 `0` **并以退出码 1 退出**，所以用脚本复检时，一个正确结果会被读成失败。过滤器
> 要改用带 `--` 的路径规范形式：`git diff --name-only <a> <b> -- '*.go' ':(exclude)*_test.go'`。

`e4b7e692..a267e99` 是**祖先到后代的区间**，不是分支区间：`e4b7e692` 是本分支吸收的上游
顶端，分支基线是它的后代。这个区间做不了作者身份普查；上游重写和别的引用意味着光看可达性，
定不了每个补丁的来源。

## 来源检验——用它，绝不要用 `git describe`（The provenance test — use this, never use `git describe`）

### `<sha>` 是从上游继承的，还是分支侧的？（Is `<sha>` inherited from upstream, or is it fork-side?）

```sh
git rev-list --count <sha> --not --remotes=upstream
```

```text
0  ⇒ <sha> is reachable from an upstream ref
≥1 ⇒ at least one ancestor of <sha> is not reachable from the current upstream refs
```

这是祖先关系检验，不是作者身份分类器：被重写的上游孤儿提交可能到不了当前上游引用；而某个
祖先不可达，也定不了所命名提交的来源。来源重要时，就比对补丁、blob 和历史证据。

方向要读准：`--remotes=origin` 是拿**本分支**做比较，不是上游；拿它做可达性检查，定不了
上游来源。

### 本仓库已经付过代价的三个陷阱（The three traps this repository has already paid for）

1. **`git describe` 的结果不能直接证明来源。** 有个提交并不携带该标签，命令却报告
   `v1.14.3-38-ge4b7e692f`，原因是本分支的历史里有重写前的上游孤儿提交。来源判断永远
   不要用它。
2. **上游历史会被重写。** `refs/remotes/upstream/testing` 从 `e4b7e692` 移到了
   `dfb80349b`，本分支并没有吸收它。所以光靠 SHA 祖先关系不总够用；来源属于关键信息时，
   要用不止一种检查手段。
3. **绝不要按 SHA 统计上游工作量。** 一次逻辑上的上游变更被重写后，在一个区间里最多可能出现十一次。

## 基线之后的增量阅读——预期工作流（Post-baseline incremental reading — the intended workflow）

```sh
# 1. What moved since the knowledge baseline?
git log --oneline v0.1.9..HEAD
git diff --name-only v0.1.9..HEAD

# 2. An empty/code-free delta does not prove old entries are correct.
#    Map changed paths and independently verify existing load-bearing claims.

# 3. Nothing in KNOWLEDGE/ needs editing for a normal development commit.
```

## 本文件的证据级别（Evidence level of this file）

`VERIFIED_GIT` —— 每一行都是刷新时针对本工作树跑出来的命令输出。没有一行依赖报告、文档
或推断。只有一行是**关于模块的声明**而不是关于 Git 的声明，也就是生产基线那一行；它的
可信度只取决于 `REFRESH.md` 刷新报告里记录的模块审计。

## 本基线的已知局限（Known limitations of this baseline）

* 客户端**源码**仓库（`clients/apple`、`clients/android`、`clients/desktop`）是
  独立仓库，在干净工作树里是空的。它们的修订只记为 gitlink；
  历史 v0.1.9 审阅没有覆盖其内容。当前子仓库的覆盖情况见 `modules/child-repositories.md`。
* `experimental/boxdd/**`（Windows 守护进程）在本次增量里发生了变化，归
  **`modules/windows-daemon-security.md`** 所有。它曾是最后一个无主的变更子系统；现在
  所有权地图能解析到它，`daemon/**`、构建驱动和打包记为 CROSS-MODULE。
  **它的信任边界没有文档化的端到端测试** —— 见该模块的 §15。现在声明了一个 Windows
  测试工作流；要证明真的跑过，还需要运行证据。
* 这里的历史 v0.1.9 条目在代码树里没有关联的 CI 运行记录。后来有一次 Windows 守护进程
  运行经过独立检查，连同 SHA 记在 `modules/windows-daemon-security.md` 里。
