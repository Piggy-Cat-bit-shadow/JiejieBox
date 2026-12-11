# W2-LEDGER-OB

> 来源：本机原件 `C:\Deepseek\.codex-collab\JiejieBox-三项工作统筹-2026-12-05\债务八窗口接续\W2-回传\W2-LEDGER-OB\W2-LEDGER-OB.tsv`
> 形态：原 `.tsv` 的表格内容，置于 `tsv` 代码块；仅增加本页标题与出处行，表格内容未改。
> 快照：2026-12-05～12-07 历史债务专项；不是当前树。

````tsv
_group	id	原验收入口	账本现状(20261206g)	本机复跑@3987db837	证据入口	结论	下一动作
g13-obct	OB01	route 预览三例 + libbox TestConnectionTestReportsTheDecidingRule；断言 rules 阶段给出命中规则且 Apple/Android 能消费（真机展示）；账户 acceptance 里 TestPreviewRoute 不存在	IMPLEMENTED_VERIFICATION_OWED/VERIFY；阻塞=需裁决+需客户端实现	route: RUN=7 PASS=7 exit=0（TestThePreview* / TestAPreviewDoesNotSniffOrDial / TestTheThreeObservers）；libbox: RUN=1 PASS=1 exit=0	W2-LEDGER-OB/OB01-OB02-route.log, OB01-libbox.log；W2-只读候选与证据 §3/§4.B	需裁决+需客户端实现	NEW-OB-02 裁决 -> Apple/Android 实现 -> 设备复验；账户用例名按 W2 建议更正
g13-obct	OB02	route preview 的 action/resolve 与实跑一致（route_diagnose.go:95-98）；客户端展示同上	IMPLEMENTED_VERIFICATION_OWED/VERIFY；阻塞=需裁决+需客户端实现	route: RUN=7 PASS=7 exit=0（同上一条，含预览落空/未知事实两例）	W2-LEDGER-OB/OB01-OB02-route.log	需裁决+需客户端实现	同 OB01：客户端入口是前置，真机验证不能替代
g13-obct	OB03	dns PreviewResult 带 cache hit/age/TTL 并接 dns history；诊断报告含三字段	FIXED_AND_VERIFIED/NO；阻塞=已闭环	dns: RUN=10 PASS=10 exit=0；libbox: RUN=3 PASS=3 exit=0	W2-LEDGER-OB/OB03-dns.log, OB03-libbox.log	核销	无
g13-obct	OB04	analysis.go / diagnose_connection.go 的 stage 词表扩展（provider_pending/needs_facts）或明确不做	PARTIAL/DECIDE；阻塞=需裁决	无独立验收命令（裁决项），未复跑	experimental/libbox/analysis.go:53-57,120；diagnose_connection.go:99-104	需裁决	daemon owner 出裁决记录；裁决前保持 PARTIAL
g13-obct	OB05	10s 总预算/5s 单阶段/并发 2；拒绝而非排队	IMPLEMENTED_VERIFICATION_OWED/VERIFY；阻塞=需裁决+需客户端实现	libbox: RUN=2 PASS=2 exit=0（TestConnectionTestIsBoundedByTheStageBudget / ...CallerCancellation...）	W2-LEDGER-OB/OB05.log	需裁决+需客户端实现	Go 面已证；展示面随 OB01 的客户端入口一起做
g13-obct	OB06	stage.Parent 的 parent/seq 完整与 deadline 生效；客户端渲染父子阶段	IMPLEMENTED_VERIFICATION_OWED/VERIFY；阻塞=需裁决+需客户端实现	无独立验收命令（账本为 VERIFIED_UNIT 源码面），未复跑	diagnose_connection.go:127-136,450,503；diagnose_emitter.go:53-66	需裁决+需客户端实现	同 OB01；建议补一条可跑用例（parent/seq 断言）
g13-obct	OB07	256KiB / 16 findings / 事件队列 64 的截断与丢弃计数；客户端解析截断字段	IMPLEMENTED_VERIFICATION_OWED/VERIFY；阻塞=需裁决+需客户端实现	无独立验收命令（账本为 VERIFIED_UNIT 源码面），未复跑	diagnose_connection.go:1194,1255-1266,150；diagnose_emitter.go:69-182	需裁决+需客户端实现	同 OB01；建议补一条可跑用例（截断/丢弃计数）
g13-obct	OB08	诊断失败不降低成员健康（fake 组 penalty/健康写入=0）+ 真实网络复验一次	PARTIAL/YES（VERIFIED_UNIT：单测面 3/3 已证；真实网络一次未做）	protocol/group: RUN=3 PASS=3 exit=0（TestADiagnosticDial*）	W2-LEDGER-OB/OB08.log；W6-回传/W6-宿主结果.md	部分	只剩「真实网络拨号一次」，建议并入 interop 对端批次，不单独为本条拨号
g13-obct	OB09	dns history 128 条/256KiB/绑定 64KiB/4KiB 字段上限；平台 UI 消费	IMPLEMENTED_VERIFICATION_OWED/VERIFY；阻塞=需环境（owner=protocol）	dns: RUN=39 PASS=39 exit=0（History|Bound|Cap 子集）	W2-LEDGER-OB/OB09-dns.log	部分	单测面已证；UI 消费需真机，随 OB01 客户端入口一起做
g13-obct	OB10	NeedsResync 客户端读取并重建表；Go 侧 TestConnection* 绿	PARTIAL/VERIFY；阻塞=需客户端实现	未复跑（客户端面）；Go 侧证据在账本 VERIFIED_SOURCE	command_types.go:223-267；command_client.go:723-795；Apple/Android grep NeedsResync 0 命中	需客户端实现	Apple/Android 补读取实现 -> 设备复验；不是「需真机」
g13-obct	OB11	bridge 边界 7/7 + 28 个稳定 code；裁决「信封结构化字段」或「维持 error+code」	IMPLEMENTED_VERIFICATION_OWED/DECIDE；阻塞=需裁决	libbox: RUN=3 PASS=3 exit=0（bridge_boundary_test.go 三例）	W2-LEDGER-OB/OB11.log	需裁决	daemon owner 出跨语言兼容裁决
g13-obct	OB12	APIVersion=4 只读不比较；裁决最小版本闸/协商策略与旧客户端行为	PARTIAL/DECIDE；阻塞=需裁决	无独立验收命令（裁决项），未复跑	started_service.go:43,389；command_client.go:1292-1306；started_service.proto:278-290	需裁决	产品出兼容承诺后实现版本闸
g13-obct	CT01	SYSTEM 拥有目录 + 真实认证服务上跑 daemon 配置事务用例	BLOCKED_BY_ENVIRONMENT/VERIFY；阻塞=部分已证（Windows CI gate 5b）/待 CI 步骤	本机不可做（非管理员、无服务宿主）；未复跑	W6-回传/logs/runtime-audit-*gate5b.log；W6-宿主结果.md	需宿主	windows-latest 上追加「经已认证服务通道跑配置事务」一步（W6-CT01-WIN 批次可承接）
g13-obct	CT02	saved/degraded/not_configured 三态 + 恢复态 Persistence 非空	FIXED_AND_VERIFIED/NO；阻塞=已闭环	daemon: RUN=4 PASS=4 exit=0	W2-LEDGER-OB/CT02.log	核销	无
g13-obct	CT03	三例恢复语义 + gRPC/boxdd/libbox/Apple UI 四个消费面都读到恢复状态	IMPLEMENTED_VERIFICATION_OWED/VERIFY（3/4 面已闭；apple-ui 待宿主）	daemon RUN=3 PASS=3；boxdd RUN=1 PASS=1；libbox RUN=1 PASS=1；全部 exit=0	W2-LEDGER-OB/CT03-daemon.log, CT03-boxdd.log, CT03-libbox.log；任务单见 W2 只读报告 §7	部分（3/4 面）	仅 Apple UI：macOS 真机按 W2 §7 断言 1/2/3 取证（W6-APPLE-SWIFT 可承接）
g13-obct	CT04	开机跑 Store.Recover 并消费四字段；崩溃残留 candidate 被 settle	FIXED_AND_VERIFIED/NO；阻塞=已闭环（真机面另记）	daemon: RUN=3 PASS=3 exit=0（boot repair / crash pending / discard 三例）	W2-LEDGER-OB/CT04.log；commit 1ea45905e	核销（代码面）	真机面（Apple UI 展示、断电 fsync、Windows 服务开机）另记，不重复计工
g13-obct	CT05	Xcode/iPhone 上跑 ConfigurationPlanVerdictTests 并核对 PreviewServiceChange 展示	BLOCKED_BY_ENVIRONMENT/VERIFY；阻塞=待前置	本机不可做（无 macOS/Xcode）；未复跑	W6-回传/logs/apple-swift-tests.log；client-apple.yml:609-622	需宿主	需 macOS + 已签名客户端；测试脚本当前未接任何 workflow，W6-APPLE-SWIFT 批次可先补 workflow 草案
g13-obct	CT06	同上，覆盖在线变更/重启/stale 三种文案	BLOCKED_BY_ENVIRONMENT/VERIFY；阻塞=待前置	本机不可做；未复跑	同上	需宿主	与 CT05 同一 Swift 包，同批处理
g13-obct	CT07	5 例快照分片 + 真实 gRPC 缺片注入触发 resync	FIXED_AND_VERIFIED/NO（子项全闭）	libbox: RUN=5 PASS=5 exit=0（4 例分片 + 真实 gRPC 注入）	W2-LEDGER-OB/CT07.log	核销	无
g13-obct	CT08	四个入口加 Benchmark 与预算门，超阈值 FAIL	FIXED_AND_VERIFIED/NO；阻塞=已闭环	门禁自测与本地 CI 步骤复现见 W2-B2 / W2-OPT-02；本批在 3987db837 上复测比值见表后说明	commit 0d7299959；Verify 47596488457 的 budget 步骤；W2-回传/W2-B2/	核销（3/4 入口）	FormatConfig 仍无基准/预算行（W2 §8 已提）：要么并入后续小批补上，要么在总账按 3/4 记账
g13-obct	NEW-OB-01	AnalyzeConfig ≤ CheckConfig（倒序对照收敛）	FIXED_AND_VERIFIED/NO；阻塞=已闭环	本条由 W2-OPT-02 在 3987db837 上复测：3x 比值 0.892@1.08MB / 0.859@36KB；10x 0.854 / 0.833（详见 W2-OPT-02.md）	commit c2f8cbb0b；W5-复验报告-第二波 §2；W2-回传/W2-OPT-02/	核销	无（门禁 cap 是否收紧见 W2-OPT-02 的影响评估）
g13-obct	NEW-OB-02	裁决是否单独暴露只读 PreviewRoute 客户端入口	DESIGN_DECISION_REQUIRED/DECIDE；阻塞=需裁决	无独立验收命令（裁决项），未复跑	route/route_preview.go:126-127；command_server.go:364-398	需裁决	它现在同时阻塞 OB01/02/05/06/07/10 六行，建议优先裁决
g13-obct	NEW-OB-03	三个文件头注释的双重编码破折号修好（grep 0 命中、gofmt 无新增、整包不回归）	FIXED_AND_VERIFIED/NO（账本依据 commit 279d95677 / b-verify4@279d95677）	复现：experimental/libbox 下 Select-String '鈥' 命中 3 个文件第 3 行；git merge-base --is-ancestor 279d95677 origin/testing => 1（非祖先），该提交只在分支 fix/b-batch4-small	`Select-String experimental/libbox/*.go -Pattern <mojibake>`；git merge-base/--contains	未集成（新发现，账本应回退为未闭）	把 279d95677（1 提交、3 行）cherry-pick 进 testing 后重新核销；在此之前该行不得记核销
g13-obct	NEW-CT-02	裁决 Store.Rollback 去留并说明 combined/non-combined 恢复语义	FIXED_AND_VERIFIED/DECIDE；阻塞=需裁决	无独立验收命令（裁决项），未复跑；W7 已补正面判据、W5 接受	W7-回传/W7-复核-271a0a15d.md §2.1；commit 1ea45905e	需裁决	产品/架构出裁决即可关闭
````
