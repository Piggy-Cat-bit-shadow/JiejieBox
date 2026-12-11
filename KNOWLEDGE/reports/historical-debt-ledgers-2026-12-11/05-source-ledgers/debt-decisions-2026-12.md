# 债务裁决落地记录（2026-12-07，第 16 轮修订）

台账 `B-总账-20261207k.tsv` 的 253 行中，**目前有 10 行**在 `docs_ref` 列指回本文的 §A-N 锚点（8 条裁决 + 2 条退役）。其余 243 行还没有锚点，**不表示它们已被本文覆盖**：总账的「落地文档」列仍是空的，补锚点是一项独立的收尾工作（D/G01），按原 ID 逐行进行，不要按行数外推覆盖程度。

owner 以台账 `owner` 字段为准；本文写的 owner 与台账冲突时，以台账为准并在台账里注明（第 16 轮指出 A-1 的 owner 写错：台账是 `release`，不是 `protocol`）。

---

## §A-1 `fix-ledger-2/85a3914d5a`：TUN 下的 DNS 由谁解析

**问的是什么**：TUN 接管后，DNS 是否应改由系统解析器决定，而不是按端口 hijack。

**决定**：保留按端口 hijack；不引入系统解析器路径。

**依据**：
- 上游提交 `85e5a3b40` 引入 `useSystemResolver`；它在**本 fork 消费的候选路径**（`protocol/tun`、`dns/`、consume 的 sing-tun pin `499a8eb5a40f`）上 **0 命中**，因此本 fork 没有可切换的实现。
- 按端口 hijack 与 `auto_route`/`strict_route` 一起在 `protocol/tun/inbound.go` 门控；改动它等于改产品行为。
- 回归回执：`protocol/tun` 全包与 `dns/transport/fakeip` 的解析路径用例都在 `Verify`（run `47671650116`）执行集合内。

**owner**：`release`（台账 `owner` 字段；DNS/路由发布面归 release）。**范围**：仅本 fork 的 TUN inbound，不含 Apple NE 的 `dnsSettings`。

**剩余范围**：企业 DNS / mDNS 后缀放行属功能改动，见裁决记录 C 类触发条件。

---

## §A-2 `g1-tu/U04`：五个 endpoint kind 上的 `keep=false` 重复施加

**问的是什么**：同一 endpoint 被多个 outbound 以 `keep=false` 引用时，重复施加是否幂等、五个 kind 是否一致。

**决定**：**记录为"被公共守卫抑制的重复施加"**，不按缺陷处理；per-kind 契约以证据覆盖到的范围为准。

**依据**（第 16 轮更正了 kind 列表）：
- 五个 kind 在 `route/reference_pause_test.go:153` 建模：**MASQUE、WireGuard、OpenVPN、OpenConnect、Tailscale**。
- 公共守卫：设置未变化时不重申（重复申斥会切断已有 flow），这条行为对五个 kind 一致。
- **per-kind 契约的现状**：未逐 kind 验证"首次施加失败语义"；本轮证据只覆盖"重复施加不重申"这一共同行为。因此**不声称 per-kind 幂等已证**。

**owner**：`route`。**剩余范围**：per-kind 首次施加失败语义需逐 kind 用例，触发条件：出现多 outbound 共享同一 endpoint 的配置报告。

---

## §A-3 `g10-fpv/F02`：小 Fake-IP 池 +2 偏移

**问的是什么**：小池耗尽时"拒绝启动"还是"回绕 +2 偏移"。

**决定**：拒绝启动。**依据**：`TestAReloadOfAnExhaustedSmallPoolRefusesToStart` 在候选上 1 PASS / 0 SKIP；回绕会把地址耗尽推迟到运行期。

**owner**：`protocol`。**剩余范围**：无。

---

## §A-4 `g10-fpv/PV11`：`allow_empty` 是否实现

**问的是什么**：空节点集是否允许（`allow_empty`）。

**决定**：不实现。空集启动即拒绝；重载为空时**保留旧集**；**受支持的移除路径是从配置里删掉该 provider**。

**依据**：启动拒绝与重载保留的 provider 用例；`provider` 的 reload 路径。**owner**：`protocol`。**剩余范围**：无。

---

## §A-5 `g11-dsrt/DS04`：双栈恢复后的 DNS/接口一致性

**问的是什么**：v4/v6 恢复时，DNS 与接口是否需要同步更新。

**决定**：**latch 到重启**：恢复期间不重新推导 DNS；动态恢复需要**先重建/重编址接口，再更新 DNS 的有序流程**，当前不实现。

**依据**（第 16 轮更正）：`docs/fork/ipv6-entry-adaptive.md:311` 指出风险——AAAA 答案恢复而 TUN 仍未承载 IPv6 时形成**绕过**；因此当前要求是"重启"而非"自动恢复"。

**owner**：`route`。**剩余范围**：动态恢复需要有序列（接口先重编址 → 再更新 DNS）+ 多网卡宿主实测。

---

## §A-6 `g12-rspw/RS06`：首次探测延迟是否可配置

**问的是什么**：URLTest 的**首探测延迟**是否应暴露为配置。

**决定**：不暴露；保持 `PostStart` 的异步首探测。

**依据**（第 16 轮更正）：`protocol/group/urltest.go:1062–1073` 的首次检查在 `PostStart` 里**异步发起、没有固定延迟**；因此"固定延迟"的表述错误，本轮删除。可配置化会让同一配置在不同机器产生不同启动行为。

**owner**：`runtime`。**剩余范围**：若出现"启动后首包走了未测量节点"的报告，再引入一次性预热。

---

## §A-7 `g2-p/P14`：XMUX 是否要物理连接硬上限

**问的是什么**：XMUX 是否应施加物理连接数硬上限。

**决定**：不新增第三层上限；以现有两个旋钮为准。

**依据**（第 16 轮补齐配置契约）：`transport/v2rayxhttp/xmux.go:853–857` 使 `max_connections` 与 `max_concurrency` **互斥**：
- `max_connections` 模式：限制**池内成员数**（连接创建受此约束，收满即复用）；
- `max_concurrency` 模式：限制**单连接上的并发流数**，连接按需创建，物理连接数不设第二上限；
- "池内成员"与"活着的物理连接"不是同一计数：前者含空闲可复用连接，后者含正在关闭的连接。

**owner**：`protocol`。**剩余范围**：若服务端要求客户端硬上限，按新配置项立项。

---

## §A-8 `g4-llx/L07`：三代计数的契约

**问的是什么**：是否需要统一的资源 API。

**决定**：不统一，三个域独立；**不提供派生/相减 API**；跨域关系只能通过快照关联观察。

**依据**（第 16 轮更正了推进条件）：
- **coordinator epoch**：由一次**被声称的网络转换**推进——`route/network.go:1470–1501`。
- **connection manager 的 stamp**：由一次 **draining 回收转换**推进——`route/conn_reclaim.go:362–364`。
- **HTTP/2 池序号**：由**替换传输的安装**推进——`transport/v2rayhttp/generation.go` 的 `GenerationPool.Retire`。
- 三个序号**各自域内可比**；跨域只能靠快照关联（同一时刻的三元组），不能相减。

**owner**：`lifecycle`。**剩余范围**：若需要"网络转换导致回收"的因果视图，另立跨域关联条目。

---

## 退役结论

- **§R-1 `g7-eg/E01`（deferred-census）**：`evidence/g7-eg/deferred-census.tsv` 在树与全部历史 0 命中 → **退役**；追踪位置 = 本文 §R-1 + 台账 `g7-eg` 段。
- **§R-2 `g1-tu/T01`（`OpenUDPSession`）**：内核与 consume 的 sing-tun pin `499a8eb5a40f` 上 0 命中；该 API 由上游子提交 `e304e81b` 引入且未被 pin 消费 → **当前消费者退役**；pin 到含该 API 的上游时重建行。
