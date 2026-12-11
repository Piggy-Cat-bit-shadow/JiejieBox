# 关闭行重放 · 2026-12-11

本页是 HIST-02 `replay-ledger.py` 在 12-11 候选上的完整输出。只改了两个常量：`HEAD` 从 `41eadbedf` 换成本次 `577b4f67`，候选名改成 12-11；脚本其余逻辑与 12-07 版一致。

- 候选：`577b4f67895cc2a6cf52852be1a851b07a7142e0`
- 基线：`f225ac9608e94700739b4512499e09884bee05a4`
- 台账：`B-总账-20261207k.tsv`（253 行，SHA-256 `75d344a5…b82f63`）
- 复跑命令：`python replay-1211.py --repo C:/Deepseek/.tmp/debt-recheck/repo --out-json replay-1211.json`
- 原始输出：下方 `text` 代码块（316 行 / 53 KB）。

## 摘要

| 项 | 值 |
| --- | --- |
| 253 行 / 253 唯一键 | 一致，差异 0 |
| 关闭 / 开放 | 77 / 176，与 12-07 一致 |
| BASE..HEAD 改动文件 | 339 |
| 关闭行：可沿用 / 需重跑 / 外部锚点 | 35 / 23 / 19（其中 S05、RS04 重开） |
| `-run` 零命中 | `g12-rspw/RS04` |
| NEEDS_REOPEN | `g8-s/S05`、`g12-rspw/RS04` |

> 注：原始输出的 `[7]` 段把 `g8-s/S05` 放在 reuse、`g12-rspw/RS04` 放在 rerun，这是“代码证据可沿用/锚点文件被改”的分类，与 `[8]` 的“判据缺陷需重开”不矛盾；本次台账按后者把两行标成重开。

````text
====================================================================================================
HIST-02 ledger replay
candidate (HEAD) = 577b4f67895cc2a6cf52852be1a851b07a7142e0
closure-index candidate (BASE) = f225ac9608e94700739b4512499e09884bee05a4
repo = C:\Deepseek\.tmp\debt-recheck\repo
====================================================================================================
[input] ledger: C:\Deepseek\审核交付\JiejieBox\2026-12-06-收尾-866268b\01-账本与证据\B-总账-20261207k.tsv exists=True bytes=253984 sha256=75d344a52956a58d906f82e47e57432e0f14461e02ad2d61ed55d3bbe4b82f63
[input] closure_index: C:\Deepseek\审核交付\JiejieBox\2026-12-06-收尾-866268b\01-账本与证据\债务-关闭证据索引.md exists=True bytes=45745 sha256=e8e1fb4d6241894f08c31d9c175bd3d6bd62a4372e240b8d652df7dc40b708af
[input] decisions: C:\Deepseek\审核交付\JiejieBox\2026-12-06-收尾-866268b\01-账本与证据\裁决-全量裁决记录.md exists=True bytes=4079 sha256=b326ef67c4cb131103337eaab3405669af7c7bf9b503397b46f6c5592bf80d1f
[input] seeds: C:\Deepseek\审核交付\JiejieBox-历史债务全面攻坚\2026-12-05-final\05-账本\seeds-all.tsv exists=True bytes=389558 sha256=2a96d81a8c0c36c938ae1eb863cadb95554abac57ec66375f7894a189dbd35fc

[0] ledger data rows = 253 (expected 253)

[1] primary key (group,id)
  rows=253 unique_pairs=253 dup_pairs={}
  unique_ids=253 dup_ids={} blank_keys=[]

[2] status arithmetic
  unique_keys: computed=253 expected=253 diff=0
  closed: computed=77 expected=77 diff=0
  open: computed=176 expected=176 diff=0
  deferred: computed=16 expected=16 diff=0
  confirmed_open: computed=69 expected=69 diff=0
  closed by status: {'FIXED_AND_VERIFIED': 52, 'SUPERSEDED': 7, 'NOT_APPLICABLE': 13, 'EQUIVALENT_IMPLEMENTATION': 5}
  all statuses:
      8  BLOCKED_BY_ENVIRONMENT/VERIFY
     18  CONFIRMED_OPEN/DECIDE
      2  CONFIRMED_OPEN/VERIFY
     49  CONFIRMED_OPEN/YES
      5  EQUIVALENT_IMPLEMENTATION/NO
     52  FIXED_AND_VERIFIED/NO
      1  IMPLEMENTED_VERIFICATION_OWED/DECIDE
     45  IMPLEMENTED_VERIFICATION_OWED/VERIFY
      1  IMPLEMENTED_VERIFICATION_OWED/YES
     13  NOT_APPLICABLE/NO
     15  PARTIAL/DECIDE
      9  PARTIAL/VERIFY
     25  PARTIAL/YES
      7  SUPERSEDED/NO
      3  UNVERIFIED/VERIFY

[3] disposition replay (原状态 -> 现状态)
   14  CONFIRMED_OPEN/YES  ->  FIXED_AND_VERIFIED/NO
   14  DESIGN_DECISION_REQUIRED/DECIDE  ->  CONFIRMED_OPEN/YES
   11  PARTIAL/YES  ->  FIXED_AND_VERIFIED/NO
   10  DESIGN_DECISION_REQUIRED/DECIDE  ->  NOT_APPLICABLE/NO
    8  DESIGN_DECISION_REQUIRED/DECIDE  ->  FIXED_AND_VERIFIED/NO
    7  CONFIRMED_OPEN/YES  ->  IMPLEMENTED_VERIFICATION_OWED/VERIFY
    6  FIXED_AND_VERIFIED/VERIFY  ->  FIXED_AND_VERIFIED/NO
    5  EQUIVALENT_IMPLEMENTATION/VERIFY  ->  EQUIVALENT_IMPLEMENTATION/NO
    4  (blank)  ->  IMPLEMENTED_VERIFICATION_OWED/VERIFY
    4  CONFIRMED_OPEN/YES  ->  SUPERSEDED/NO
    4  IMPLEMENTED_VERIFICATION_OWED/VERIFY  ->  FIXED_AND_VERIFIED/NO
    4  IMPLEMENTED_VERIFICATION_OWED/VERIFY  ->  PARTIAL/YES
    3  CONFIRMED_OPEN/DECIDE  ->  CONFIRMED_OPEN/YES
    3  CONFIRMED_OPEN/YES  ->  PARTIAL/YES
    2  CONFIRMED_OPEN/DECIDE  ->  NOT_APPLICABLE/NO
    2  EQUIVALENT_IMPLEMENTATION/VERIFY  ->  IMPLEMENTED_VERIFICATION_OWED/VERIFY
    2  PARTIAL/VERIFY  ->  FIXED_AND_VERIFIED/NO
    2  UNVERIFIED/VERIFY  ->  FIXED_AND_VERIFIED/NO
    1  BLOCKED_BY_ENVIRONMENT/VERIFY  ->  PARTIAL/YES
    1  CONFIRMED_OPEN/VERIFY  ->  FIXED_AND_VERIFIED/NO
    1  CONFIRMED_OPEN/YES（W6 在真实 TUN 上确定性复现）  ->  FIXED_AND_VERIFIED/NO
    1  CONFIRMED_OPEN/YES（本轮新发现）  ->  FIXED_AND_VERIFIED/NO
    1  EQUIVALENT_IMPLEMENTATION/VERIFY  ->  PARTIAL/YES
    1  FIXED_AND_VERIFIED/DECIDE  ->  FIXED_AND_VERIFIED/NO
    1  FIXED_AND_VERIFIED/VERIFY  ->  PARTIAL/YES
    1  IMPLEMENTED_VERIFICATION_OWED/VERIFY  ->  PARTIAL/VERIFY
    1  NOT_APPLICABLE/DECIDE  ->  IMPLEMENTED_VERIFICATION_OWED/VERIFY
    1  NOT_APPLICABLE/DECIDE  ->  NOT_APPLICABLE/NO
    1  PARTIAL/VERIFY  ->  CONFIRMED_OPEN/YES
    1  PARTIAL/VERIFY  ->  IMPLEMENTED_VERIFICATION_OWED/YES
    1  PARTIAL/VERIFY  ->  PARTIAL/YES
    1  PARTIAL/VERIFY  ->  SUPERSEDED/NO
    1  PARTIAL/YES  ->  IMPLEMENTED_VERIFICATION_OWED/VERIFY
    1  PARTIAL/YES  ->  SUPERSEDED/NO
    1  UNVERIFIED/VERIFY  ->  SUPERSEDED/NO
    1  （新增）  ->  CONFIRMED_OPEN/YES
    1  （新增）  ->  FIXED_AND_VERIFIED/NO
  rows with a status change: 124

[4] alias / duplicate-label mapping
  L02: seeds=[('g1-tu', 'L02'), ('g4-llx', 'L02')] final=[('g4-llx', 'L02')]
    seed g1-tu/L02: status=FIXED_AND_VERIFIED needs_work=NO title=tailscale v1.106.1（12-02 LOST 之一）
    seed g4-llx/L02: status=PARTIAL needs_work=YES title=网络监控器退出/回调所有权
  L03: seeds=[('g1-tu', 'L03'), ('g4-llx', 'L03')] final=[]
    seed g1-tu/L03: status=FIXED_AND_VERIFIED needs_work=NO title=tailssh 同步（12-02 LOST 之一）
    seed g4-llx/L03: status=FIXED_AND_VERIFIED needs_work=NO title=网络代际认领后接口信息缺失的最终收敛
  -> L02/L03 are cross-group ID collisions, not aliases: composite key separates them.
     g1-tu/L02,L03 and g4-llx/L03 were FIXED/needs_work=NO in seeds, so they were not carried
     into the 244-row needs_work continuation; only g4-llx/L02 (still open) survived.
  DS key: g11-dsrt/DS02 = FIXED_AND_VERIFIED/NO
  DS key: g11-dsrt/DS04 = FIXED_AND_VERIFIED/NO
  DS key: g11-dsrt/DS05 = PARTIAL/VERIFY
  DS key: g11-dsrt/DS06 = CONFIRMED_OPEN/DECIDE
  DS key: g11-dsrt/DS08 = PARTIAL/DECIDE
  DS key: g11-dsrt/DS10 = FIXED_AND_VERIFIED/NO
  DS key: g11-dsrt/NEW-DS-02 = FIXED_AND_VERIFIED/NO
  DS key: g11-dsrt/NEW-DS-02-R1 = CONFIRMED_OPEN/YES
  -> 328:DS02 = URLTest dual-stack (g11-dsrt/DS02); old audit P1 DS-02 = admission-timeout
     decisive result (g11-dsrt/NEW-DS-02, residual NEW-DS-02-R1). Bare 'DS-02' is not a key.
  S05 present once: g8-s/S05 status=EQUIVALENT_IMPLEMENTATION/NO
  -> the duplicate was arithmetic, not a key collision: S05 was in the 11-row verification
     list but its status was already EQUIVALENT; counting it as a new FIXED inflated +11.
  NEW-OB-03: 原状态=CONFIRMED_OPEN/YES 现状态=FIXED_AND_VERIFIED/NO
  original fix 279d95677 ancestor-of-HEAD = False (0=yes)
  cherry-pick 13599f6c8 ancestor-of-HEAD = True (0=yes)
  patch-id 279d95677= 13599f6c8=53002fc227af20ef equal=False

[5] closure index cross-check
  closure rows parsed = 77
  duplicate keys in index = []
  closed keys missing from index = []
  index keys not closed in ledger = []
  status mismatches = []

[6] closed-row anchor resolution (files/tests cited by the row)
    key | status | files found/missing/changed | tests found/missing | flags
  fix-ledger-2/85a3914d5a                FIXED_AND_VERIFIED         2/1/2  0/0  FILE_MISSING,ANCHOR_CHANGED,NO_TEST_NAMED
  g1-tu/T01                              SUPERSEDED                 1/0/0  0/0  NO_TEST_NAMED
  g1-tu/T05                              NOT_APPLICABLE             1/1/0  0/0  FILE_MISSING,NO_TEST_NAMED
  g1-tu/T07                              NOT_APPLICABLE             1/1/0  0/0  FILE_MISSING,NO_TEST_NAMED
  g1-tu/U01                              NOT_APPLICABLE             0/0/0  0/0  NO_TEST_NAMED,NO_FILE_ANCHOR
  g1-tu/U04                              FIXED_AND_VERIFIED         2/3/2  0/0  FILE_MISSING,ANCHOR_CHANGED,NO_TEST_NAMED
  g1-tu/U05                              SUPERSEDED                 0/4/0  0/0  FILE_MISSING,NO_TEST_NAMED
  g10-fpv/F02                            FIXED_AND_VERIFIED         3/0/3  1/0  ANCHOR_CHANGED
  g10-fpv/F04                            NOT_APPLICABLE             3/0/1  0/0  ANCHOR_CHANGED,NO_TEST_NAMED
  g10-fpv/F07                            FIXED_AND_VERIFIED         3/0/0  1/0  
  g10-fpv/PV03                           SUPERSEDED                 2/0/0  0/0  NO_TEST_NAMED
  g10-fpv/PV11                           FIXED_AND_VERIFIED         3/1/1  0/0  FILE_MISSING,ANCHOR_CHANGED,NO_TEST_NAMED
  g10-fpv/NEW-F-01                       FIXED_AND_VERIFIED         2/2/1  3/0  FILE_MISSING,ANCHOR_CHANGED
  g10-fpv/NEW-PV-02                      FIXED_AND_VERIFIED         1/0/0  0/0  NO_TEST_NAMED
  g11-dsrt/DS02                          FIXED_AND_VERIFIED         3/0/0  0/0  NO_TEST_NAMED
  g11-dsrt/DS04                          FIXED_AND_VERIFIED         7/0/1  0/0  ANCHOR_CHANGED,NO_TEST_NAMED
  g11-dsrt/DS10                          FIXED_AND_VERIFIED         1/0/0  0/0  NO_TEST_NAMED
  g11-dsrt/RT03                          FIXED_AND_VERIFIED         3/0/0  0/0  NO_TEST_NAMED
  g11-dsrt/RT08                          FIXED_AND_VERIFIED         5/0/1  1/0  ANCHOR_CHANGED
  g11-dsrt/RT10                          NOT_APPLICABLE             3/0/0  0/0  NO_TEST_NAMED
  g11-dsrt/NEW-RT-01                     FIXED_AND_VERIFIED         1/0/0  1/1  TEST_MISSING
  g12-rspw/RS04                          FIXED_AND_VERIFIED         4/1/1  0/2  FILE_MISSING,TEST_MISSING,ANCHOR_CHANGED
  g12-rspw/RS06                          FIXED_AND_VERIFIED         2/0/1  0/0  ANCHOR_CHANGED,NO_TEST_NAMED
  g12-rspw/RS07                          FIXED_AND_VERIFIED         1/0/0  0/0  NO_TEST_NAMED
  g12-rspw/RS10                          FIXED_AND_VERIFIED         2/0/0  0/0  NO_TEST_NAMED
  g12-rspw/PW09                          FIXED_AND_VERIFIED         5/0/2  0/0  ANCHOR_CHANGED,NO_TEST_NAMED
  g13-obct/OB03                          FIXED_AND_VERIFIED         1/0/0  3/0  
  g13-obct/CT02                          FIXED_AND_VERIFIED         5/0/1  4/0  ANCHOR_CHANGED
  g13-obct/CT04                          FIXED_AND_VERIFIED         1/0/0  1/0  
  g13-obct/CT07                          FIXED_AND_VERIFIED         0/0/0  4/0  NO_FILE_ANCHOR
  g13-obct/CT08                          FIXED_AND_VERIFIED         2/1/0  0/0  FILE_MISSING,NO_TEST_NAMED
  g13-obct/NEW-OB-01                     FIXED_AND_VERIFIED         1/0/0  0/0  NO_TEST_NAMED
  g13-obct/NEW-OB-03                     FIXED_AND_VERIFIED         3/0/0  0/0  NO_TEST_NAMED
  g13-obct/NEW-CT-02                     FIXED_AND_VERIFIED         1/0/0  0/0  NO_TEST_NAMED
  g14-dp/DP08                            FIXED_AND_VERIFIED         4/0/0  1/0  
  g14-dp/DP09                            FIXED_AND_VERIFIED         2/0/0  1/0  
  g14-dp/DP10                            FIXED_AND_VERIFIED         2/0/0  3/0  
  g14-dp/DP11                            FIXED_AND_VERIFIED         3/0/0  2/0  
  g14-dp/NEW-DP-01                       SUPERSEDED                 2/0/0  1/0  
  g15-h/NEW-H-02                         FIXED_AND_VERIFIED         1/0/0  0/0  NO_TEST_NAMED
  g2-p/P05                               FIXED_AND_VERIFIED         3/0/0  1/0  
  g2-p/P10                               FIXED_AND_VERIFIED         3/0/1  0/0  ANCHOR_CHANGED,NO_TEST_NAMED
  g2-p/P11                               NOT_APPLICABLE             3/0/0  0/0  NO_TEST_NAMED
  g2-p/P14                               FIXED_AND_VERIFIED         2/0/1  0/0  ANCHOR_CHANGED,NO_TEST_NAMED
  g2-p/P15                               NOT_APPLICABLE             3/0/0  0/0  NO_TEST_NAMED
  g2-p/P16                               NOT_APPLICABLE             2/1/0  0/0  FILE_MISSING,NO_TEST_NAMED
  g3-dm/M09                              FIXED_AND_VERIFIED         3/0/0  0/0  NO_TEST_NAMED
  g3-dm/M10                              NOT_APPLICABLE             3/0/0  0/0  NO_TEST_NAMED
  g3-dm/M12                              NOT_APPLICABLE             3/0/0  0/0  NO_TEST_NAMED
  g4-llx/L01                             FIXED_AND_VERIFIED         4/0/2  0/0  ANCHOR_CHANGED,NO_TEST_NAMED
  g4-llx/L02                             FIXED_AND_VERIFIED         3/0/0  0/0  NO_TEST_NAMED
  g4-llx/L07                             FIXED_AND_VERIFIED         4/0/1  0/0  ANCHOR_CHANGED,NO_TEST_NAMED
  g4-llx/L12                             EQUIVALENT_IMPLEMENTATION  3/0/1  0/0  ANCHOR_CHANGED,NO_TEST_NAMED
  g4-llx/L13                             FIXED_AND_VERIFIED         4/0/2  1/0  ANCHOR_CHANGED
  g4-llx/LX01                            NOT_APPLICABLE             3/0/0  0/0  NO_TEST_NAMED
  g4-llx/LX02                            EQUIVALENT_IMPLEMENTATION  0/0/0  0/0  NO_TEST_NAMED,NO_FILE_ANCHOR
  g4-llx/LX12                            EQUIVALENT_IMPLEMENTATION  1/0/0  1/0  
  g4-llx/LX14                            FIXED_AND_VERIFIED         4/0/0  0/0  NO_TEST_NAMED
  g4-llx/NEW-L-01                        FIXED_AND_VERIFIED         1/0/0  0/0  NO_TEST_NAMED
  g5-apple/AP05                          FIXED_AND_VERIFIED         0/1/0  0/0  FILE_MISSING,NO_TEST_NAMED
  g5-apple/AP08                          NOT_APPLICABLE             0/1/0  0/0  FILE_MISSING,NO_TEST_NAMED
  g6-cam/C03                             FIXED_AND_VERIFIED         0/1/0  0/0  FILE_MISSING,NO_TEST_NAMED
  g6-cam/NEW-C-02                        SUPERSEDED                 1/0/1  0/0  ANCHOR_CHANGED,NO_TEST_NAMED
  g6-cam/NEW-AM-02                       SUPERSEDED                 0/0/0  0/0  NO_TEST_NAMED,NO_FILE_ANCHOR
  g7-eg/E01                              SUPERSEDED                 3/0/0  0/0  NO_TEST_NAMED
  g7-eg/E14                              FIXED_AND_VERIFIED         2/0/1  2/0  ANCHOR_CHANGED
  g7-eg/E15                              FIXED_AND_VERIFIED         2/0/1  0/0  ANCHOR_CHANGED,NO_TEST_NAMED
  g7-eg/G01                              NOT_APPLICABLE             2/0/0  0/0  NO_TEST_NAMED
  g7-eg/G05                              FIXED_AND_VERIFIED         1/0/0  0/0  NO_TEST_NAMED
  g7-eg/NEW-E-01                         FIXED_AND_VERIFIED         3/0/1  0/0  ANCHOR_CHANGED,NO_TEST_NAMED
  g7-eg/NEW-G-01                         FIXED_AND_VERIFIED         1/0/0  0/0  NO_TEST_NAMED
  g7-eg/NEW-G-03                         FIXED_AND_VERIFIED         2/0/0  0/0  NO_TEST_NAMED
  g8-s/S05                               EQUIVALENT_IMPLEMENTATION  3/0/0  1/0  
  g9-stqmh/Q14                           EQUIVALENT_IMPLEMENTATION  0/1/0  0/0  FILE_MISSING,NO_TEST_NAMED
  g11-dsrt/NEW-DS-02                     FIXED_AND_VERIFIED         1/0/0  1/0  
  NEW-2026-12-06/NEW-HTTP-01             FIXED_AND_VERIFIED         4/0/1  0/0  ANCHOR_CHANGED,NO_TEST_NAMED
  g7-eg/NEW-W6-01                        FIXED_AND_VERIFIED         2/1/0  1/0  FILE_MISSING

[7] reuse / rerun classification for closed rows
    BASE..HEAD changed files = 339
    go.mod modules whose version changed = 10: github.com/ebitengine/purego, github.com/sagernet/fswatch, github.com/sagernet/sing-usbip, go.yaml.in/yaml/v3, golang.org/x/exp, golang.org/x/net, golang.org/x/oauth2, golang.org/x/tools, google.golang.org/genproto/googleapis/rpc, google.golang.org/grpc
    workflows changed = ['.github/workflows/android-core-arm64.yml', '.github/workflows/android-core-x86_64.yml', '.github/workflows/android-libbox-binding.yml', '.github/workflows/apple-testflight.yml', '.github/workflows/kernel-release.yml', '.github/workflows/linux-kernel-verify.yml', '.github/workflows/linux-netns-verify.yml', '.github/workflows/maintenance-ledger.yml', '.github/workflows/mobile-contract.yml', '.github/workflows/release-contract-verify.yml', '.github/workflows/release.yml', '.github/workflows/sfa-apk-release.yml', '.github/workflows/upstream-merge-guard.yml', '.github/workflows/verify.yml']
  REUSE = 35  RERUN = 23  UNRESOLVED = 19
    REUSE g10-fpv/F07: product anchors unchanged, cited modules/workflows unchanged: daemon/config_recovery_provider_test.go, scripts/ci/go-toolchain-diff.sh
    REUSE g10-fpv/PV03: product anchors unchanged, cited modules/workflows unchanged: adapter/outbound/manager.go
    REUSE g10-fpv/NEW-PV-02: product anchors unchanged, cited modules/workflows unchanged: adapter/outbound/manager.go
    REUSE g11-dsrt/DS02: product anchors unchanged, cited modules/workflows unchanged: protocol/group/parallel_passthrough_test.go, protocol/group/urltest.go, protocol/group/urltest_parallel_passthrough_test.go
    REUSE g11-dsrt/DS10: product anchors unchanged, cited modules/workflows unchanged: protocol/group/urltest.go
    REUSE g11-dsrt/RT03: product anchors unchanged, cited modules/workflows unchanged: route/failover.go, route/failover.go, protocol/group/selector.go
    REUSE g11-dsrt/RT10: product anchors unchanged, cited modules/workflows unchanged: common/trafficsched/adaptive_controller_guard_test.go, common/trafficsched/adaptive_research_test.go
    REUSE g11-dsrt/NEW-RT-01: product anchors unchanged, cited modules/workflows unchanged: route/failover.go
    REUSE g12-rspw/RS10: product anchors unchanged, cited modules/workflows unchanged: box_lifecycle.go, common/power/governor.go
    REUSE g13-obct/OB03: product anchors unchanged, cited modules/workflows unchanged: dns/preview.go
    REUSE g13-obct/CT04: product anchors unchanged, cited modules/workflows unchanged: experimental/boxdd/server.go
    REUSE g13-obct/NEW-OB-01: product anchors unchanged, cited modules/workflows unchanged: experimental/libbox/analysis_objects.go
    REUSE g13-obct/NEW-OB-03: product anchors unchanged, cited modules/workflows unchanged: experimental/libbox/diagnose_connection_admission_test.go, experimental/libbox/diagnose_connection_protocol_stage_test.go, experimental/libbox/dns_history_binding_bytes_test.go
    REUSE g13-obct/NEW-CT-02: product anchors unchanged, cited modules/workflows unchanged: daemon/config_recovery.go
    REUSE g14-dp/DP08: product anchors unchanged, cited modules/workflows unchanged: transport/http/client_h2.go, transport/http/extended_connect_legacy.go, test/masque_test.go
    REUSE g14-dp/DP09: product anchors unchanged, cited modules/workflows unchanged: option/masque.go, test/masque_test.go
    REUSE g14-dp/DP10: product anchors unchanged, cited modules/workflows unchanged: transport/v2rayquic/client_shared_offer_reset_test.go, transport/v2rayquic/client_shared_offer_test.go
    REUSE g14-dp/DP11: product anchors unchanged, cited modules/workflows unchanged: transport/v2rayxhttp/xmux_close_boundary_test.go, transport/v2rayxhttp/xmux.go, transport/v2rayxhttp/xmux_close_boundary_test.go
    REUSE g14-dp/NEW-DP-01: product anchors unchanged, cited modules/workflows unchanged: test/masque_test.go, test/masque_test.go
    REUSE g15-h/NEW-H-02: product anchors unchanged, cited modules/workflows unchanged: common/routeflow/reach.go
    REUSE g2-p/P05: product anchors unchanged, cited modules/workflows unchanged: transport/trojan/mux.go, protocol/mieru/fallback.go, protocol/mieru/idle_underlay_test.go
    REUSE g2-p/P11: product anchors unchanged, cited modules/workflows unchanged: protocol/masque/pref64.go
    REUSE g2-p/P15: product anchors unchanged, cited modules/workflows unchanged: option/v2ray_transport.go, transport/v2rayxhttp/register.go
    REUSE g3-dm/M09: product anchors unchanged, cited modules/workflows unchanged: adapter/outbound/reclaim.go, box_buildgate.go, common/resourceguard/guard.go
    REUSE g3-dm/M10: product anchors unchanged, cited modules/workflows unchanged: box_buildgate.go, common/buildgate/buildgate.go, common/resourceguard/guard.go
    REUSE g3-dm/M12: product anchors unchanged, cited modules/workflows unchanged: common/resourceguard/gate.go, common/resourceguard/growth.go, common/resourceguard/guard.go
    REUSE g4-llx/L02: product anchors unchanged, cited modules/workflows unchanged: route/network.go, route/network_environment.go, route/network_monitor_teardown_test.go
    REUSE g4-llx/LX01: product anchors unchanged, cited modules/workflows unchanged: route/active_stall_backpressure_test.go, route/active_stall_discriminator_test.go
    REUSE g4-llx/LX12: product anchors unchanged, cited modules/workflows unchanged: common/urltest/failover_policy_test.go
    REUSE g4-llx/LX14: product anchors unchanged, cited modules/workflows unchanged: route/conn_reclaim.go, route/conn_reclaim.go, route/conn_reclaim_test.go
    REUSE g4-llx/NEW-L-01: product anchors unchanged, cited modules/workflows unchanged: route/network.go
    REUSE g7-eg/G05: product anchors unchanged, cited modules/workflows unchanged: adapter/lifecycle.go
    REUSE g7-eg/NEW-G-01: product anchors unchanged, cited modules/workflows unchanged: adapter/lifecycle.go
    REUSE g8-s/S05: product anchors unchanged, cited modules/workflows unchanged: common/dialer/default.go, common/dialer/tfo.go, common/dialer/default.go
    REUSE g11-dsrt/NEW-DS-02: product anchors unchanged, cited modules/workflows unchanged: protocol/group/loadbalance_failover.go
    RERUN fix-ledger-2/85a3914d5a: anchor file changed since BASE: docs/fork/debt-decisions-2026-12.md, protocol/tun/inbound.go
    RERUN g1-tu/U04: anchor file changed since BASE: docs/fork/debt-decisions-2026-12.md, route/reference.go
    RERUN g10-fpv/F02: anchor file changed since BASE: dns/transport/fakeip/store.go, docs/fork/debt-decisions-2026-12.md, option/dns.go
    RERUN g10-fpv/F04: anchor file changed since BASE: common/httpclient/http3_transport.go
    RERUN g10-fpv/PV11: anchor file changed since BASE: docs/fork/debt-decisions-2026-12.md
    RERUN g10-fpv/NEW-F-01: anchor file changed since BASE: release/source-lock.json
    RERUN g11-dsrt/DS04: anchor file changed since BASE: docs/fork/debt-decisions-2026-12.md
    RERUN g11-dsrt/RT08: anchor file changed since BASE: option/dns.go
    RERUN g12-rspw/RS04: anchor file changed since BASE: route/rule/rule_set_local.go
    RERUN g12-rspw/RS06: anchor file changed since BASE: docs/fork/debt-decisions-2026-12.md
    RERUN g12-rspw/PW09: anchor file changed since BASE: daemon/started_service.go, experimental/libbox/command_client.go
    RERUN g13-obct/CT02: anchor file changed since BASE: daemon/started_service.go
    RERUN g2-p/P10: anchor file changed since BASE: transport/masque/client_ready_test.go
    RERUN g2-p/P14: anchor file changed since BASE: docs/fork/debt-decisions-2026-12.md
    RERUN g4-llx/L01: anchor file changed since BASE: protocol/openconnect/client.go, protocol/openvpn/client.go
    RERUN g4-llx/L07: anchor file changed since BASE: docs/fork/debt-decisions-2026-12.md
    RERUN g4-llx/L12: anchor file changed since BASE: route/route.go
    RERUN g4-llx/L13: anchor file changed since BASE: experimental/libbox/command_client.go, daemon/started_service.go
    RERUN g6-cam/NEW-C-02: anchor file changed since BASE: protocol/tun/inbound.go
    RERUN g7-eg/E14: anchor file changed since BASE: .github/workflows/linux-netns-verify.yml | cited workflow changed: .github/workflows/linux-netns-verify.yml
    RERUN g7-eg/E15: anchor file changed since BASE: KNOWLEDGE/BASELINE.md
    RERUN g7-eg/NEW-E-01: anchor file changed since BASE: .github/workflows/kernel-release.yml | cited workflow changed: .github/workflows/kernel-release.yml
    RERUN NEW-2026-12-06/NEW-HTTP-01: anchor file changed since BASE: common/httpclient/http3_transport.go
    UNRESOLVED g1-tu/T01: no resolvable product-file anchor
    UNRESOLVED g1-tu/T05: missing anchor(s): tun_memory.go
    UNRESOLVED g1-tu/T07: missing anchor(s): tun_packetflow_frame.go
    UNRESOLVED g1-tu/U01: no resolvable product-file anchor
    UNRESOLVED g1-tu/U05: missing anchor(s): /dns/transport/local/local.go, /route/rule/rule_default.go, /route/rule/rule_dns.go
    UNRESOLVED g12-rspw/RS07: no resolvable product-file anchor
    UNRESOLVED g13-obct/CT07: no resolvable product-file anchor
    UNRESOLVED g13-obct/CT08: missing anchor(s): ct08_measure_order.go
    UNRESOLVED g2-p/P16: missing anchor(s): send_stream.go
    UNRESOLVED g4-llx/LX02: no resolvable product-file anchor
    UNRESOLVED g5-apple/AP05: missing anchor(s): scripts/run-interface-startup-tests.sh
    UNRESOLVED g5-apple/AP08: missing anchor(s): scripts/dev/gate_hako_platform_imports.py
    UNRESOLVED g6-cam/C03: missing anchor(s): app/build.gradle.kts
    UNRESOLVED g6-cam/NEW-AM-02: no resolvable product-file anchor
    UNRESOLVED g7-eg/E01: no resolvable product-file anchor
    UNRESOLVED g7-eg/G01: no resolvable product-file anchor
    UNRESOLVED g7-eg/NEW-G-03: no resolvable product-file anchor
    UNRESOLVED g9-stqmh/Q14: missing anchor(s): hysteria2/packet.go
    UNRESOLVED g7-eg/NEW-W6-01: missing anchor(s): udp_nat_cleanup.go

[8] closed-item spot checks on HEAD (implementation + consumer + executable criterion)
  g3-dm/M09                    ok=True verdict=still-closed files={'common/resourceguard/guard.go': True, 'box_buildgate.go': True, 'adapter/outbound/reclaim.go': True}
  g11-dsrt/DS10                ok=True verdict=still-closed files={'protocol/group/urltest.go': True, 'protocol/group/urltest_failure_facts_test.go': True}
  g14-dp/DP11                  ok=True verdict=still-closed files={'transport/v2rayxhttp/xmux.go': True, 'transport/v2rayxhttp/xmux_close_boundary_test.go': True}
  g13-obct/CT02                ok=True verdict=still-closed files={'daemon/config_persistence_test.go': True, 'daemon/started_service.go': True, 'common/configtx/store.go': True}
  g4-llx/L12                   ok=True verdict=still-closed files={'route/route.go': True, 'common/dialer/default.go': True, 'dns/history_access.go': True}
  g8-s/S05                     ok=False verdict=NEEDS_REOPEN files={'common/dialer/tfo.go': True, 'common/dialer/default.go': True}
    criterion: `go test ./common/dialer -run TestDualStack` -> TestDualStack exists=False
  g13-obct/NEW-OB-03           ok=True verdict=still-closed files={'experimental/libbox/diagnose_connection_admission_test.go': True, 'experimental/libbox/diagnose_connection_protocol_stage_test.go': True, 'experimental/libbox/dns_history_binding_bytes_test.go': True}
  g7-eg/E14                    ok=True verdict=still-closed files={'scripts/ci/tun-netns.sh': True, '.github/workflows/linux-netns-verify.yml': True}
  g10-fpv/NEW-F-01             ok=True verdict=still-closed files={'route/udp_nat_cancel_test.go': True, 'release/source-lock.json': True}

[8b] closed-row acceptance `-run` filters vs the tree's test inventory
  test/subtest names in tree = 9118
  ZERO-MATCH g12-rspw/RS04: -run 'TestTheSmallDomainCensus|TestTheLargeDomainCensus'
  PARTIAL-MATCH g11-dsrt/NEW-RT-01: -run 'TestFailover|TestMultiCandidate' -> [('TestFailover', 4), ('TestMultiCandidate', 0)]

[9] summary
  candidate: 577b4f67895cc2a6cf52852be1a851b07a7142e0
  ledger_rows: 253
  unique_keys: 253
  closed: 77
  open: 176
  deferred: 16
  confirmed_open: 69
  closure_index_rows: 77
  closed_rows_with_missing_file_anchor: 15
  closed_rows_with_missing_named_test: 2
  closed_rows_without_named_test: 55
  changed_files_since_base: 339
  reuse: 35
  rerun: 23
  unresolved: 19
  run_filter_zero_match: ['g12-rspw/RS04']
  needs_reopen: ['g8-s/S05', 'g12-rspw/RS04']

[json] written to C:\Deepseek\.tmp\debt-recheck\replay-1211.json

````
