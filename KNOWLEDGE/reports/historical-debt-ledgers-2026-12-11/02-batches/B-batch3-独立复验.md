# B 批次 3 · 独立复验报告（11 行核销 + NEW-DS-02 + 4 行 unit 面）

日期：2026-12-05 20:45–21:20（UTC+08:00）
复验人：owner-b-debt（B 专项负责人，本轮同时承担独立复验）
候选：`1836b168073427418bcba4f83bf538cba9784064`（= `integ/2026-12-05` / 任务指定基线）

## 1. 独立性声明（实现者与复验者分离）

| 角色 | 工作树 | 分支/状态 | 说明 |
| --- | --- | --- | --- |
| 复验树 | `C:\Deepseek\.worktrees\b-verify` | detached @1836b1680，`git status --porcelain` 前后均 0 行 | 本轮**只读复跑**，未改任何文件；所有日志写入 audit/log |
| 前轮实现者 B1 | `C:\Deepseek\.worktrees\b-evidence` | `fix/b-evidence` @1eeea9359 | 未触碰 |
| 前轮实现者 B2 | `C:\Deepseek\.worktrees\b-route` | `fix/b-route` @341f41a0c | 未触碰 |
| 本轮子项实现者 | `C:\Deepseek\.worktrees\b-sub` | `fix/b-subentry`（进行中） | 未触碰；其产出将另树复验 |
| 主 checkout | `C:\Deepseek\JiejieBox` | `testing` @e63ffd175a | 只读，未 checkout/未提交 |

复验方式：不采信实现者的“已通过”陈述，按每行 **原 acceptance / evidence_cmd 的包与用例名**在候选树上重新执行，取退出码 + `=== RUN/--- PASS/--- FAIL/--- SKIP` 原样计数。候选相对 `e63ffd175a` 的包级差异已核对：`route/` 仅 +1 测试文件、`daemon/` 2 文件、`protocol/group/` 4 文件、`transport/v2rayquic/` 3 文件、`protocol/masque/` 2 文件；`transport/v2rayxhttp/`、`dns/transport/fakeip/`、`experimental/libbox/`、`test/` 零差异。因此前轮整包日志（route 457.953s、daemon 90.346s 等）在“产品代码未变”的包上仍成立，本轮聚焦复跑验收用例。

环境：Windows amd64、Go 1.27.4、`GOMODCACHE=D:\Go\mod-cache`、`CGO_ENABLED=0`、`GOTOOLCHAIN=local`；标签取 `release/DEFAULT_BUILD_TAGS_OTHERS`（CT07 取 `..._WINDOWS`，因 `experimental/libbox` 在 Windows 需 `with_purego`）。

## 2. 逐行结果（11 行全部核销）

| # | 行 | 命令（包/用例） | exit | RUN/PASS/FAIL/SKIP | 日志 |
| ---: | --- | --- | ---: | --- | --- |
| 1 | g10-fpv/NEW-F-01 | `./route`：TestClosingTheNATCancel… / TestEvictingAnEntry… / TestTheIdleTimeout… | 0 | 3/3/0/0（39.8s） | `log/b3-R1-route-NEWF01.log` |
| 2 | g13-obct/CT02 | `./daemon`：5 条 Persistence 用例 | 0 | 5/5（同命令 8/8，0/0，25.5s） | `log/b3-R2-daemon-CT02-CT03.log` |
| 3 | g14-dp/DP10 | `./transport/v2rayquic`：3 条共享创建用例 | 0 | 3/3/0/0（4.8s） | `log/b3-R3-v2rayquic-DP10.log` |
| 4 | g14-dp/DP11 | `./transport/v2rayxhttp`：2 条 xmux 关闭边界 | 0 | 2/2/0/0（4.7s） | `log/b3-R4-v2rayxhttp-DP11.log` |
| 5 | g11-dsrt/DS02 | `./protocol/group`：2 条 URLTest 并行转发 | 0 | 2/2（同命令 3/3，0/0，4.7s） | `log/b3-R5-group-DS02-RT07.log` |
| 6 | g11-dsrt/RT07 | `./protocol/group`：TestADemotionStartsOneRealForcedHealthRound | 0 | 1/1 | 同上 |
| 7 | g11-dsrt/RT08 | `./include ./dns/transport/group`：TestDNSGroupConfigurationReachesALiveQuery | 0/0 | 1/1；两包全绿（32.8s） | `log/b3-R6-RT08-dnsgroup.log` |
| 8 | g14-dp/DP08 | `cd test`：TestMASQUESelfToSelf/HTTP2 | 0 | 2/2（含子测试，1.532s） | `log/b3-R11b-masque-DP08.log` |
| 9 | g12-rspw/PW09 | `./daemon` 3 条 + `./experimental/libbox` 6 条 | 0/0 | daemon 3/3；libbox 6/6；0 FAIL/0 SKIP | `log/b3-R12-daemon-PW09.log`、`log/b3-R13-libbox-PW09.log` |

补充：`log/b3-runs.meta.tsv` 记录每条命令的 cwd、完整命令、exit、起止时间；`log/b3-R11-masque-DP08.log` 是首次在 repo 根跑 `./test` 的失败（`test` 是独立 module，`main module does not contain package`），保留为“已试路径”，有效日志是 `b3-R11b`。

### 2.3 B3b 追加两条（本轮自做，独立树复验）

| # | 行 | 改动/入口 | 验收 | 结果 | 日志 |
| ---: | --- | --- | --- | --- | --- |
| 10 | g13-obct/NEW-OB-03 | 3 个 `experimental/libbox/*_test.go` 文件头注释的双重编码破折号 `鈥?`→`—`（实现树 `b-batch3`，commit `279d95677`） | grep `鈥` 0 命中；`gofmt -l experimental/libbox` 无新增；`go test ./experimental/libbox -count=1` 不回归 | grep exit 1（0 命中）、gofmt 0 文件、整包 exit 0（82.6s）；复验树 `b-verify4` 独立执行 | `log/b3-R14-NEWOB03-grep.log`、`-gofmt.log`、`-libbox.log` |
| 11 | g8-s/S05 | 等价性核验（无代码改动）：生产 `tfo.Dialer` 构造点 | grep 全部构造点无自建绕过；双栈用例绿 | 生产构造点仅 `common/dialer/default.go:288-289`，均 `DisableTFO: !options.TCPFastOpen`；整包 `./common/dialer` 633 RUN/633 PASS/0 FAIL/0 SKIP（22.2s） | `log/b3-R15-S05-dualstack.log`（0 命中，反证账本 regex 失效）、`log/b3-R15b-S05-dialer-full.log` |

**账本缺陷**：S05 的 acceptance 写 `-run TestDualStack ./common/dialer`，但当前树没有任何 `TestDualStack*` 函数，该命令 **0 命中却 exit 0**——如果只看退出码会被误当 PASS。本轮保留该空跑日志为反证，改用整包覆盖，并把验收命令订正写入 `B-账本delta-第2轮.md` §5。

### 2.1 新增行 NEW-DS-02 的独立复跑

`./protocol/group`：`TestLoadBalanceFailoverNested` 前缀 6 条全部 PASS（含 PrimarySuccess 对照、TargetSideResultStopsTheOuterGroup、LocalAdmissionRejectionStopsTheOuterGroup、AttemptDeadlineStillReclaims、FirstHopAlternateStillReclaims、AlternateSuccessNeedsNoReclaim），6/6/0/0，0.105s，exit 0 → `log/b3-R10-group-NEWDS02.log`。前轮两条 `-overlay` 反证（撤掉 `cause` 选择、撤掉准入 marker）日志仍在 `log/ds02-overlay-red-*.log`，本轮未重跑变异，只复核其与当前树的对应关系。

### 2.2 四行 unit 面（只闭子项，不闭整行）

| 行 | unit 结果 | 日志 |
| --- | --- | --- |
| CT03 | 3/3 PASS（b3-R2 内） | `b3-R2-daemon-CT02-CT03.log` |
| CT07 | 5/5 PASS（Windows 标签，18.9s） | `b3-R8-libbox-CT07.log` |
| RT09 | 1/1 PASS（3.150s） | `b3-R9-masque-RT09-unit.log` |
| MH03 | 5/5 PASS（reload/overlap，0.117s） | `b3-R7-fakeip-MH03.log` |

按 Codex B-EVID-01：这四行**不整行核销**，保持 `needs_work=VERIFY`，子项见 `B-子项-四入口.tsv`：11 个子项中 5 个 CLOSED（unit/gRPC 读路径/reload-overlap）、5 个 IN_PROGRESS（boxdd、libbox、gRPC 缺片注入、route-settle 联合、活缓存删除）、1 个 BLOCKED_BY_ENVIRONMENT（Apple UI，需 macOS/Xcode/真机）。

## 3. 证据纪律自查

- 没有把 SKIP 当 PASS：本轮 11 条命令 SKIP 均为 0；CT07 在 Windows 无 SKIP；RT09 的 7 个 `requireHTTP3Client` SKIP 属另一维度，未计入。S05 的空跑（0 命中）已单列为账本缺陷，未当 PASS。
- 没有把“曾修过”当新证据：11 行均有本轮 exit 0 + 用例计数（S05 为等价性整包复跑）；状态已 FIXED 的 5 行明确记为 `VERIFY→NO`，不新增 FIXED 计数。
- 没有用单测替代互通/设备：DP08 是 acceptance 指定的 self-to-self 集成用例；Apple UI/真机面明确标环境阻塞。
- 前轮变异证据保留：NEW-F-01（3/3 FAIL）、RT07（forced round never measured）、RT08（unknown transport）、DP10/DP11（组合用例即 evidence_locs）、RT09（两变异 FAIL）均引用前轮日志，未重跑。

## 4. 本轮未能复验的面（写清原因）

1. **DP08 的 Linux/WSL 面**：本机 WSL/HCS 0x800705aa 不可用，按 acceptance 的 Windows 命令执行通过；Linux 复跑仍为环境阻塞子项。
2. **四行子项的 5 个 IN_PROGRESS 面**：实现者 impl-b-subentry 20:48 回报已开工，预计 3–4 小时（今晚 24:00 前）给出 4 个提交；本轮只验 unit 面。
3. **整包 `./route/...` 与 `./daemon`（全包）**：本轮未重跑全包（时间预算），沿用前轮同候选产品代码的全包日志；候选差异仅测试文件与已复核的修复文件。
4. **mutations**：本轮未重跑，引用前轮原始日志；若复审要求“当前候选重跑变异”，列入 B4 复验项。
