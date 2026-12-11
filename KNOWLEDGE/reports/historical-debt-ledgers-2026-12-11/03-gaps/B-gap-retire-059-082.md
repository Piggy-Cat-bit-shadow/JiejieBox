# B-gap-retire-059-082

> 来源：本机原件 `C:\Deepseek\.codex-collab\JiejieBox-三项工作统筹-2026-12-05\audit\B-gap-retire-059-082.tsv`
> 形态：原 `.tsv` 的表格内容，置于 `tsv` 代码块；仅增加本页标题与出处行，表格内容未改。
> 快照：2026-12-05～12-07 历史债务专项；不是当前树。

````tsv
spec	commit_sha	mechanism	ours_at_1836b1680	upstream_dev_check	retirement_condition	state	basis	next_action
059	2772f99de5527ea766f3243a78b99ad7967ec6ae	transport/v2rayxhttp/xmux_test.go（TestXmuxEventLog：debug log 代替 pool metrics，SPEC 059 §8.2）	1836b1680 树内存在且测试在位	SagerNet/sing-box dev（2026-12-04 pushed）无该文件：GitHub contents 404	上游等价实现或产品放弃该行为	HOLD	fork-only 未被上游吸收；本轮回读上游 dev 仍 404	保持 HOLD；上游出现等价实现或产品裁决放弃时退役
082	2772f99de5527ea766f3243a78b99ad7967ec6ae	common/badh2/stream_error.go（HTTP/2 StreamError 类型不泄漏，SPEC 082）	1836b1680 树内存在；breaker_test/stream_error_test 在位	SagerNet/sing-box dev（2026-12-04 pushed）无该文件：GitHub contents 404	上游等价实现或产品放弃该行为	HOLD	fork-only 未被上游吸收；本轮回读上游 dev 仍 404	保持 HOLD；上游出现等价实现或产品裁决放弃时退役
````
