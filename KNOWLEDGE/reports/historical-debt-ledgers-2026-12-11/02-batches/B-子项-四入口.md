# B-子项-四入口

> 来源：本机原件 `C:\Deepseek\.codex-collab\JiejieBox-三项工作统筹-2026-12-05\audit\B-子项-四入口.tsv`
> 形态：原 `.tsv` 的表格内容，置于 `tsv` 代码块；仅增加本页标题与出处行，表格内容未改。
> 快照：2026-12-05～12-07 历史债务专项；不是当前树。

````tsv
parent	sub_item	acceptance	state	evidence	owner	next_action
g13-obct/CT03	CT03:unit	daemon 3 例恢复状态断言	CLOSED	b3-R2 3/3 PASS；前轮 pack green log 逐例 RUN=1 PASS=1	daemon	—
g13-obct/CT03	CT03:grpc	gRPC 读路径读到恢复状态	CLOSED	整包 ./daemon 内 product_config_rpcs_test.go:101 / configuration_bridge_test.go:44 PASS（batch1）	daemon	—
g13-obct/CT03	CT03:boxdd	boxdd 真实启动路径回滚后读到 LastConfigRecovery	IN_PROGRESS	impl-b-subentry 计划：desktopService.StartService 真实回滚 + gRPC 读回	daemon	等 impl-b-subentry 提交后独立复验
g13-obct/CT03	CT03:libbox	libbox CommandClient.GetLastConfigRecovery 返回非 null 且字段正确	IN_PROGRESS	impl-b-subentry 计划：in-process StartedService → 真 gRPC → CommandClient	daemon	同上
g13-obct/CT03	CT03:apple-ui	macOS GUI ConfigurationStatusProbe.swift 读回同一 recovery JSON 并截图	BLOCKED_BY_ENVIRONMENT	需 macOS/Xcode/真机；本机无 Apple 环境	apple	授权 macOS 宿主上执行并归档截图+JSON
g13-obct/CT07	CT07:unit	5 例分片状态机（含 interrupted snapshot）	CLOSED	b3-R8 5/5 PASS（Windows 标签）	daemon	—
g13-obct/CT07	CT07:grpc-injection	真实 daemon+client 注入 1 次缺片触发 resync	IN_PROGRESS	impl-b-subentry 计划复用 startSilentTailDaemon 丢弃第 2 片	daemon	等提交后独立复验
g11-dsrt/RT09	RT09:unit	代际清 H3 判决 + 会话重建（fake client 计数）	CLOSED	b3-R9 1/1 PASS；前轮 1210 PASS/0 FAIL/7 SKIP	route	—
g11-dsrt/RT09	RT09:route-settle-joint	真实 route settle → listener → 同一 MASQUE endpoint，代际断言	IN_PROGRESS	impl-b-subentry 计划：newPlatformSettleHarness + 真 ClientEndpoint + 共享 runtimecoord.Coordinator	route	等提交后独立复验
g9-stqmh/MH03	MH03:reload-overlap	reload/overlap 文件级用例 + 整包	CLOSED	b3-R7 5/5 PASS；前轮整包 21/21	protocol	—
g9-stqmh/MH03	MH03:live-cache-delete	活动客户端使用期间删除/重建缓存文件，旧地址不得被当新发	IN_PROGRESS	impl-b-subentry 计划：真 cachefile bbolt + 两代 Store 交错	protocol	等提交后独立复验
````
