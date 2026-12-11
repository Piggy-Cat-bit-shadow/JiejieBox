# B-gap-1111-31map

> 来源：本机原件 `C:\Deepseek\.codex-collab\JiejieBox-三项工作统筹-2026-12-05\audit\B-gap-1111-31map.tsv`
> 形态：原 `.tsv` 的表格内容，置于 `tsv` 代码块；仅增加本页标题与出处行，表格内容未改。
> 快照：2026-12-05～12-07 历史债务专项；不是当前树。

````tsv
issue_id	finding	severity	ledger_status	anchor_328_row	basis	current_check	disposition
B1	XHTTP has no in-fork server transport	Medium	MITIGATED	g2-p/P15	seeds 行 notes 引用 B1；in-fork server 属产品变更	源码：无 in-fork server（g2-p/P15 已记录）；参考 Xray 26.9.30 作对端	映射已建；无需新行
B2	Cronet cgo link fails on this host	Low	MITIGATED	B-1111-B2	无 seeds 行；锚点记录承载	源码/构建：purego+libcronet 路径已测，cgo 链接本机不可用	锚点：环境限制，非产品缺陷
B3	Go heap/native memory cannot be split from outside	Medium	BLOCKED_BY_ENVIRONMENT	g7-eg/E08 + NEW-E-04	两行 notes 均引用 B3	本机无 pprof 端点；RSS/VmHWM 口径已记录	映射已建
B4	No privileged network operations	Medium	BLOCKED_BY_ENVIRONMENT	B-1111-B4	无 seeds 行；属平台环境总项	本轮无 root/特权宿主；与 g7-eg/E10 同口径	锚点：需特权宿主
B5	Independent tooling absent (iperf3/perf/tcpdump)	Low	BLOCKED_BY_ENVIRONMENT	B-1111-B5	无 seeds 行；测量工具限制	本机无该组工具；与 g7-eg/E09/E10 同口径	锚点：需工具链宿主
B6	Platform cells not run	Medium	BLOCKED_BY_ENVIRONMENT	g7-eg/E10	E10 notes 引用 B6	Apple/Android/Windows runtime cells 均需各自宿主	映射已建
B7	Userspace WireGuard/AWG stalls after first concurrent flows	High	FIXED_AND_VERIFIED	B-1111-B7	无 seeds 行；修复=分支 7ece3d66d79d + closure/WG-AWG-B7.md 36/36 cells	本轮未复跑（需两进程 WG/AWG 宿主）；证据在封包 closure 记录	锚点：已修，证据在封包
B8	UDP over tunnel collapses at 1% loss	Low	UNRESOLVED	g2-p/P12 + g2-p/P13	两行 notes 引用 B8	旧 cell 不能测 loss；paced 设计未实现	映射已建；未闭
F-01	Device pause can suspend an on-demand tunnel carrying traffic	High	DEFERRED	B-1111-F-01	无 seeds 行；策略裁决：仅空闲才 suspend 或接受 teardown	源码窗口存在；需产品裁决	锚点：DEFERRED（需裁决）
F-03	XHTTP pool opens a connection after Close	Medium-High	FIXED_AND_VERIFIED	g14-dp/DP11	同一 xmux close 边界用例	本轮 b3-R4 2/2 PASS	映射已建（已闭环）
F-04	Fast-fail rate limit measured queue time as creation time	Medium	FIXED_AND_VERIFIED	B-1111-F-04	无 seeds 行；修复=clock 在 Acquire 之后 + handshake_rate_window_test.go	本轮未复跑该用例；证据在封包 issue ledger	锚点：已修
F-05	MASQUE endpoint has no Close; duplicate-tag loser leaks HTTP client	Medium	DEFERRED	g2-p/P09	P09 notes 引用 F-05；two-closers 已良性	Client.Close 幂等（closeOnce）；残余为接口缺失	映射已建
F-06	AnyTLS charges a creation permit for a pure reuse	Medium	DEFERRED	g2-p/P02	P02 即该修复（会话复用不消耗许可）	源码 pendingCreation+abandon + idle 复用路径在	映射已建（状态陈旧：实际已修）
F-07	Mieru single-transport dial published across generation change	Medium	FIXED_AND_VERIFIED	B-1111-F-07	无 seeds 行；修复=acceptGeneratedConn + generation_boundary_test.go	本轮未复跑；证据在封包 issue ledger	锚点：已修
F-07b	Mieru has no creation single-flight; SDK cleaner can race AddSession	Medium	DEFERRED	g2-p/P03	P03 即 creation single-flight 跟踪项	P03 CONFIRMED_OPEN/YES，已入队	映射已建
F-08	REALITY fallback ran on a connection the caller had closed	Medium	FIXED_AND_VERIFIED	B-1111-F-08	无 seeds 行；修复=realityFallbackError handoff + reality_fallback_ownership_test.go	本轮未复跑；证据在封包 issue ledger	锚点：已修
F-10	QUIC/H3 creations are outside the admission budget	Medium	DEFERRED	g3-dm/M05+M06+M07; NEW-F-02	具体缝 M05/M06/M07 已修；H3 0-RTT 由 NEW-F-02 跟踪；伞形决策 D-2 在 docs/coupling/DECISIONS.md	docs/coupling/DECISIONS.md D-2 未采纳（设计前置）	映射已建（伞形决策仍 DEFERRED）
F-11	retireIdleResources reports owners asked, not connections closed	Low	CONFIRMED_NOT_A_BUG	B-1111-F-11	无 seeds 行；契约无法知道关闭	wording 建议改为 asked；无行为缺陷	锚点：非缺陷
F-12	Reclaim returns before disposal; close errors dropped	Low	CONFIRMED_NOT_A_BUG	g7-eg/G05 + NEW-G-01	两行 notes 引用 F-12	CloseAll 等待；async 路径在 route/conn_reclaim.go 有文档	映射已建
F-13	Registration.Stale/Acknowledge have no production caller	Low	DEFERRED	g4-llx/L08	L08 即消费面；生产消费点已覆盖 12+ 协议	L08 已 FIXED；F-13 状态陈旧	映射已建（实际已修）
F-14	Reference graph recomputed only on events	Low	DEFERRED	B-1111-F-14	无 seeds 行；需事件源（provider/dynamic-graph）	源码无事件源；需设计裁决	锚点：DEFERRED
F-15	Dial during 6s listener phase can reuse a pre-transition session	Low	DEFERRED	B-1111-F-15	无 seeds 行；与 DS09/RT09 同一 settle 窗口但非同一面	DS09 修恢复面，不复用面；RT09 联合测试进行中	锚点：DEFERRED（与 RT09 子项相关）
F-16	DNS/dual-stack bypasses in MASQUE/Mieru/Cronet/WireGuard	Low	CONFIRMED_NOT_A_BUG	B-1111-F-16	无 seeds 行；受 native/QUIC 生命周期强制	记录为一致性缺口，非缺陷	锚点：非缺陷
S3-1	Laboratory recorded superseded require pin for replaced modules	Medium	FIXED_AND_VERIFIED	B-1111-S3-1	无 seeds 行；修复=modulePins 记录 replace target + source_test.go	本轮未复跑；证据在封包 issue ledger	锚点：已修
S3-2	Mieru FD count grows across connect repetitions	Medium	DEFERRED	g2-p/P06	P06 notes 引用 S3-2	P06 IMPL/VERIFY，已入队	映射已建
S3-3	go_heap_peak_bytes is always null	Low	BLOCKED_BY_ENVIRONMENT	g7-eg/E08	E08 notes 引用 S3-3	同 B3；RSS-only	映射已建
S3-4	Goodput denominator includes dial/handshake time	Low	CONFIRMED_NOT_A_BUG	B-1111-S3-4	无 seeds 行；5s 窗口下 <1%	测量定义问题，已记录	锚点：非缺陷
S3-5	Three different generations share a word	Low	DEFERRED	g4-llx/L07	L07 即代际语义统一裁决	L07 DESIGN_DECISION_REQUIRED/DECIDE，已入队	映射已建
S3-7	Fast-fail rate state is process-wide, not per destination	Medium	DEFERRED	g3-dm/M14	M14 即按 key 分桶修复	M14 已 FIXED；S3-7 状态陈旧	映射已建（实际已修）
S3-8	TrustTunnel QUIC redo loop is unbounded in source	Low	CONFIRMED_NOT_A_BUG	B-1111-S3-8	无 seeds 行；生产 hook 为 nil	仅测试 hook 触发；无缺陷	锚点：非缺陷
S3-9	Mieru idle-underlay recovery race	Medium	UNRESOLVED	g2-p/P05	P05 notes 引用 S3-9	P05 PARTIAL/YES，已入队	映射已建
````
