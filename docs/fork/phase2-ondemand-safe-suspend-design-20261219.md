# 第二阶段 · on-demand 安全重挂起设计（Codex adjudication c6a2eb6c, 2026-12-19）

状态：设计已裁决，尚未实现。当前 testing `e30cf204da88e14223d29868a012cf6e7dd5c212`。
通用 `keep=false` 重发因 detour 活跃流误判与队列复查→挂起窗口两个独立反例已撤回（revert e447ed98）。

## 裁决

选 A：只给 MASQUE 接入可选的安全重挂起能力，其他端点保持现有行为。第一版用
`transport/masque.Client.access` 短临界区可接受，但请求必须带**本次 pause 代号、预期 session
身份、现有 OnDemandIdleAfter 窗口**。队列里的旧请求必须能拒绝自己，不能执行时对当时的
`current` 挂起。

## 最小同步边界

1. ReferenceManager 只提议、MASQUE 决定；仅当端点实现可选能力且 `OnDemand()==true`。
   请求带 pause generation、expected session identity、window。wake、下一次 pause、owner
   退出使旧请求失效。校验 pause 资格与把 session 标 retiring 要有明确提交点：可用短的
   pause 许可 + `Client.access` 固定锁顺序，wake 路径持许可锁时不调用端点。
2. 发送、接收、业务拨号争同一个准入边界。发送把读取 current、检查 ready/retiring、登记本批
   活动、进行中操作合入同一 `Client.access`；接收按收到包的 session 身份登记（旧代包不能
   给新代续期）；`DialContext`/`ListenPacket` 在 demand 开始登记以覆盖
   `Resume → WaitReady → 首包`；`lastActivity==0` 还需该代 ready 或最近 demand 宽限；进行中
   只覆盖拨号、批次处理、所有权交接，不把长期空闲 socket 永久算活跃。
3. 提交时封旧代、锁外释放：短临界区内确认 pause 未失效、仍是预期 session、无进行中 demand
   或包、活动窗口已过，再标记该代不可准入；挂起先赢时新需求走正常 resume 等新代，需求先赢时
   挂起放弃。首版只 cancel 捕获的旧 session，不沿用 `ResetConnections()`（可能清掉新需求刚
   建的 HTTP carrier）。预算等待、收发、回调、关闭均留锁外。
4. 先跑现有 outbound/inbound 串行与并行 benchmark，再据数据决定是否值得原子方案。

## 必须验证的反例

- 真 CONNECT-IP peer：确实空闲时重挂起有效；旧代只退出一次，随后新需求建新代并可收发。
  可复用 `protocol/masque/session_release_test.go:320` 真实 UDP 往返与换代夹具。
- detour 有实际载荷时重挂起必须拒绝；覆盖只收不发的窗口；保持原 session 身份与双向数据面
  （路由 activity ledger 无命中是反例的前提）。
- 可控同步点验证两种先后顺序：挂起已排队时分别让发包、收包、`Resume → 首包` demand 先到
  → 旧流保留；挂起先提交 → 后到需求只能拿新代。
- pause A → wake → pause B 或 session 换代：旧请求不能处理新状态。
- 拒绝/取消路径同时核查 buffer 与预算归还。

## §5 下一项优先

`LIFE-01/R1-R3` 同一次执行：A 保留真实 TCP+UDP 流，在 CloseAll 已捕获 A 的边界插入 reload，
等 B 发布后让旧操作完成。验收：同一 operationID 留 A；A 的连接/资源退出；B TCP/UDP 继续
实际收发；B 不收到 A 的回收请求。用无 reload 的同实例 CloseAll 做对照。可复用
`daemon/started_service_reload_interleave_test.go:140` 与 `daemon/g08_whole_box_reload_test.go:135`。
普通主机可签收实例归属/释放/新代流量；p2ios overlay 可再核 accepted/executed；真机内存因果
独立保留。
