# 本会话 Debug 思路与方式（P3-TUN，2026-12-20～21）

> 这是一份方法记录，不是「所有条目已通过」的结论。对象是 `testing` 候选
> `fe13fc27644b8dceb62242ab73ad539ed4958f5f`（0.1.66 候选，未发布）；外部台账见报告
> [README](README.md)。下面引用的红绿/复核记录除特别说明外来自该台账，本知识提交未重跑。

## 1. 先固定坐标，再谈事实

- 每轮先确定**树/分支/SHA 与工作树是否干净**；把发现的失败固定在其 SHA 上，不用「最新」等价于
  当前候选。P3-TUN 从 r24 `8e852` 到本候选经过 46 个提交（含 8 个 merge），中间很多修复又被
  独立复核退回；旧 SHA 上的 PASS 不能借用给新 SHA。
- 每个重要结论至少写三件东西：**固定对象**（SHA/提交）、**证据等级**、**适用边界**（平台、命令、
  主机/loopback/CI/设备、是否作者自测/独立复核）。
- 区分五种身份：已公开 `v0.1.65`、当前 `testing` 候选（fe13）、`fe13fc2764` 的 pin、最终 final SHA、以及 release tag
  （尚不存在）。发布成功与知识刷新状态分开报告；候选树不能写成发布身份。
- `KNOWLEDGE/verify-evidence/**` 按其自身规则已 stale，不作为当前结论来源。CI 声明/日志存在也
  不是 CI 已运行；必须用实际 run + SHA + 结论回读。

## 2. 分层审计：从规范到可观测性能

Round26 把「验证活着时每行为正确」拆成七层，并要求每协议分别列证据（不是只审资源/生命周期）：

1. **L1 规范**：RFC/官方参考实现逐项；没有完整公开规范时明确用可获得的参考实现与兼容实测，
   不把「我们兼容自己」当规范通过；
2. **L2 线格式**：握手、编码、字段边界、截断/非最小 varint/通配符；
3. **L3 状态机**：合法/非法迁移、时序、并发、半关闭、流 reset 与同连接 sibling 流；
4. **L4 传输**：丢包、乱序、重传、流控、多个 HTTP 版本等价；
5. **L5 安全**：畸形包、认证/重放、资源耗尽、nonce 重用、reflection/prefix oracle；
6. **L6 工程资源**：有界内存/对象/TTL/回收（前两轮已有大量结论，不拿来冒充新协议审计）；
7. **L7 性能/互操作**：真实参考服务端、官方 binary、真实网络/设备、长期与吞吐。

同时区分四类实现归属：**内核自研机制 / 吸收项目机制 / 依赖仓库修复 / 主仓适配层**。只在主仓
加 flag 不叫修完依赖；只在依赖 fork 修也不自动关闭主仓消费者问题（如 `sing-quic` 的 H1
容量修复与主仓 pin 消费是两步）。

## 3. 红→绿、反例与独立复核是一套流程

1. **先写能失败的最小反例**（尽量直接走生产入口与真实 loopback/receiver 计数），保留原始失败
   日志；修复后同一反例复绿，再补正控（旧行为合法路径仍通过）和永久回归测试。
2. **修复后必须由作者之外的人复核**，复核绑定确切 SHA；作者任何新提交都会使旧 PASS 失效，
   必须重跑/重审。报告和知识只能引用**覆盖当前 SHA**的复核。
3. **对抗式复核常发现「修了一个，另一个仍在」**：见报告 03/04 的退回链；不要把一带而过的
   PASS 当成整个主题通过。典型链条：
   - 逐数据报 guard `ade32`（只覆盖 3 个 QUIC）→ `cadf`（classwide）；`ab65` 被 3 HIGH 退回→`605f`；
     组合验证 `b332` 又发现 FakeIP 回程/同 tag 放行/性能三个真问题→`633b`；整审 `a60973bb`
     又退回 FakeIP 回程归属和 generation 合同→`a71ed`/`cf167`；复交 `9a0d21be` 再退 2 个
     FakeIP 生命周期 HIGH。每一次都是「已过独立复核」后又被更精确的反例退回。
   - Trojan：`6aac1fd` 用已配置 key 前缀补读→被证明能被 nibble 探测恢复 hash→`332b0398` 改公共
     字符集→`846187ef` 最终复核 PASS。前两版是负例，不应复活。
   - TrustTunnel H3 reset：`991e22cb`→`e5950cf0`；复核发现把 `ErrWouldBlock` 当 reset 会误取消
     健康流→`a30758fb` 只认 `*quic.StreamError`、竞争有界重试，才 PASS。
   - XHTTP：`9bd765b8` 有独立 PASS，但会诊要求补 deadline generation/late body/上行归属等→
     `16a306d7`；race 复核抓出 test-only 数据竞争→`e884fe7e` 才最终 PASS。
   - Mieru：验证 HIGH nonce 复用后，不强行用未审完的加密重协议救场；Codex 会诊裁定**默认禁用
     旧 UDP carrier、保留 TCP**，旧协议仅显式 opt-in 且带 `INSECURE` 警告。安全 UDP 尚未完成，
     不得把 opt-in 当修复。
4. **会诊只提供方向与约束，不替代本地证据**：复杂协议先给出原始 ID、已试办法、自身推断、
   待决取舍与影响；把问题交给 Codex 会诊，DSH 自主实现与复跑。会诊 ACK 后仍要按回复整改并
   再复核（XHTTP `935a62de`、TrustTunnel `9e4720b0`、MASQUE `3bca6eb3`、Mieru `560afaf9`）。

## 4. 独立通过后仍要做组合验证

单项测试通过不代表它们在真实组合中成立。Round35 专门做四项组合并抓到两个真 bug：

- **FakeIP + replyNAT 双向**：真实 TUN/FakeIP metadata + replyNAT + UDP loopback；旧修只记下
  单个 placeholder 的 origin，随后同 session 直连同 IP 另一端口会把直连 IP 写进
  `directDestinations`，FakeIP 回复被误当直连源返回。先 `b332`/`633b` 的 observer 方案被
  独立复核通过仍不够；`9a0d21be` 指出淘汰后可重认领、多目标 fallback 等，继续退回。
- **同 tag Provider 换代**：只比较 tag 时，旧会话仍可能被缓存放行；必须比较实际 outbound
  对象链 pin（`a71ed`/`cf167` 后 generation 合同才被 Codex 接受）。
- **read waiter / batch copy**：生产路径可能不经过 `ReadPacket`，guard 必须不暴露绕过 waiter；
  用正控验证允许目的地仍交付、拒绝目的地丢弃、计数器为 0。
- **大规则集的逐包成本**：规则 stamp 原为 O(rules)，作者基准证明开销巨大后加 epoch/slice ptr
  + TTL 缓存，才有约 222–230 ns/包（微基准）。这仍是作者测试，不等于真实 NAT 吞吐；TTL 内
  无回调原位变异只靠 1s 兜底是必须披露的边界。

## 5. 把 CI 失败先分型，再改

- `common/process` 的 Linux miss-cache 测试假设 uid=42，CI 非特权/非 42 时被 `crossUserAccess`
  guard 判为 scans=0：WSL 非 root 复现、root 下 PASS → 证明是 test-only 问题，修为用当前 euid。
- TrustTunnel GOAWAY：CI 无 `http2legacy` tag 时用 x/net wrapper，其 `State{}` 在 graceful GOAWAY
  后仍返回 alive；产品 legacy 实现会走旧 session 退役/新 session/旧流 drain。故修测试识别
  `CanTakeNewRequest()` 共同信号，不改产品。**不要把 wrapper 的假象写成产品 bug**。
- H3 reset-order：`-count100` 36% fail，原因测试在 reset 已到达后等待一个被 `ServeHTTP` return
  `defer stop()` 取消的 AfterFunc；实际 signal ctx 已 canceled。测试改为先等 server `ready`
  再 reset，并用已有 hook 扣住第三观察器→`-count300` 300 pass。**不是数据面吞 reset**。
- Verify 少了 `./common/redir`：新增 Linux pure-logic 步骤跑它，而不是塞进 uncovered baseline。
- Maintenance ledger 是文档/TSV 相对当前树的漂移，用官方生成脚本重测/重写，不手改假数字。
- Android libbox binding fail 在最终 AAR producer/rebind 前是预期未完成，不当成可忽略的绿。
- **规则**：先复现、分型（产品/测试/文档）、找能证伪的跨环境对照，再最小修改；不要因为 CI 红
  就扩 workflow 或把 baseline 放宽；每个「flake」都要写出机制与最终复跑范围。

## 6. 记录方式：台账、边界、可复跑入口

- 每轮都在外部真实台账追加候选/SHA、命令/测试名、结果、时间/平台、未决与证据路径；知识库
  的模块/报告只摘可长期保存的结论，并把不可复用的临时日志路径写清。
- 每个修复段落写「**旧行为 → 现行为 → 为什么 → 验证 → 未验/残余**」。旧错误不要删，保留为
  superseded/负例；未来 AI 最需要知道哪些看似合理的修法曾被证实错误。
- 对未执行/不能执行项写 `UNVERIFIED`/`BLOCKED_BY_ENVIRONMENT`，不写 PASS；单测不升格为
  interop/device；一个平台不推广到全平台；作者运行不冒称 CI。
- 正式发布后才把发布事实写入 `ci-release.md` 的 §43.3；当前候选只记录 run IDs 与状态快照。

## 7. 仍开放的检查面（当前）

- FakeIP：r37–r39 `daaa0f6e2e`/`2830b4f8ca`/`af9c90269b` 闭合永久 ownership/512 硬上限/TTL 只
  回复窗/single-target fallback 交付前登记 ownership/shown non-origin flag；**三类提前源码审均通过**
  （main 79ebbed8 on af9c、protocol de85f1c7、deps 12fa1d34）；仍非最终整项目终审；
- Cronet：reuse-only `50697353301` 与五目标重建 `50697913241` 都被 native refresh 门禁拒绝；
  显式 go-only 模式源 `0419d737` 复核 PASS，run `50700096671` **publish success**（go 86ab484d435f）；
  a5d 已消费 root/all 86ab（native 29 个不变），独立 consumer review PASS；仍待 final CI/最终终审。
- Android producers（parent ce497）双 ABI 重建/rebind；final CI/pin-runs verify；最终整项目 review；
  0.1.66 仍未声明占用/未发布，DRAFT 版本页/公告待公开回读后才转正；Satelite/TF 分面；
- 真实外部 peer、物理 TUN/网卡、移动/切换、长期/恶意 server/性能压力等未验项。

这些问题未关闭之前，「已修复/已通过」只能带固定 SHA 和范围引用；不能加速成整专项完成。
