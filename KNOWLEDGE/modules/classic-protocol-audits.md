# 经典协议与 fork 修复（Classic protocol audits，Round26–27）

> **固定坐标**：`testing` 候选 **`fe13fc27644b8dceb62242ab73ad539ed4958f5f`**（2026-12-21，未发布）。
> 本模块是 Round26–27 对上游继承协议/依赖 fork 的审计主落点；不表示这些协议的全部规范、互操作
> 或设备行为已被重审。MASQUE、Naive、TrustTunnel、XHTTP、Mieru 各有自己的模块。

## 证据级别

- **VERIFIED_SOURCE**：本知识提交对最终树的文件/符号只读核对。
- **VERIFIED_UNIT / VERIFIED_INTEGRATION**：下列红→绿、包测试、loopback 与 race 结果由作者/独立复核
  记录在外部台账 `C:\Deepseek\.codex-collab\JiejieBox-全仓上游吸收与正式消费-2026-12-17\执行状态与验收台账.md`；
  本知识提交没有重新执行，均限定于所引 SHA/环境。
- **UNVERIFIED / BLOCKED_BY_ENVIRONMENT**：真实外网、物理网卡、平台设备、长时压力及未列协议面。

## Trojan：fallback 前缀判定与 prefix oracle

- **旧行为**：`transport/trojan/service.go` 曾用一次 `conn.Read(key[:56])` 的短读决定是否像已配置
  密码哈希；短分段可误进 fallback。`6aac1fd78d` 改为「匹配已配置 key 前缀才 `io.ReadFull`」。
- **反例与最终行为**：该修让攻击者可按十六进制 nibble 探测「立即 fallback/关闭」旁路，恢复 56 B
  凭据哈希（prefix oracle）。最终树 `846187efec` 的 `hasPossibleKeyPrefix` 改为只按**公开字符集**
  （Trojan key 为 lowercase hex）判断前缀，不看已配置 key；合法前缀继续重组，其他短探测立即 fallback。
  现在有 `round26_prefix_oracle_test.go` 与 `round26_protocol_audit_test.go`；`846187ef` 的独立复核
  在台账记录为 PASS（仅该提交）。不要重新使用被取代的 `6aac1fd`/`332b0398` 作为最终形状。

## VMess / VLESS（`sing-vmess` fork）

最终 pin（`0fd6b4954fb2`，fork `dev`）包含三组修复，均来自该 fork 的审计分支：

1. **VLESS Vision 短分片头**：`initialHeaderPendingErr`/`flushShortInitialHeader` 缓冲不足 21 B 的
   非 UUID 前缀；遇到 EOF 或读错时先交付已缓冲 prefix，再在下一读返回原错误；修复大 buffer
   读（`n>0, err=io.EOF`）丢尾部的问题。失败过的中间版 `b3efd954`/`8aead6fb` 的「仅 flush 前缀」
   或大读截断反例是负例；最终 `0fd6b495` 由复核 PASS（含 len 1/5/10/20、EOF、>8192 read）。
2. **VMess AEAD/legacy 短读**：用 `ReadAtLeastFrom` 等凑齐最小头，TCP 任意分段不再直接 bad header。
   旧 `ReadOnceFrom` 单次读是已证实的反例。
3. **AEAD chunk nonce 耗尽**：计数按真实 AEAD 操作计 0..65535（65536 次）；下一（第 65537）条
   wrapped record 返回 `ErrAEADNonceExhausted`，不回绕重用 nonce。Codex 裁定允许旧 peer 到边界
   断流；reader 不把耗尽伪装成 EOF。wire 格式未变；这是否影响旧 peer 的边界属已接受安全代价。
   测试覆盖 AES-GCM、ChaCha20-Poly1305 与 authenticated-length 的精确边界。

边界：fork 结果来自单元/loopback 与主仓真实链测试；没有真实外部 Xray/TLS 1.3、UDP/TLS 与官方
客户端全矩阵。nonce 耗尽之外另有旧 peer 语义风险；不要把该模块写成「VMess 安全已完成」。

## Shadowsocks：两个**不同**的消费

- **服务端侧 fork `sing-shadowsocks` = `22b76cd75792`**：`replayFilter` 的 check-add 从「认证前」
  移到完整头部认证/时间戳/padding/地址校验之后，避免未认证 salt 烧掉合法 replay 状态
  （`ErrSaltNotUnique` 污染）。这是安全控制，不改变 SIP022 §3.1.4 的「每连接只读一次」MUST；
  `ReadFull` 的探索改动已回退。`22b76cd75792` 复核 PASS。
- **出站上游包 `sing-shadowsocks2` 的 fork = `0683bfcbab71`**（`dev`；旧 upstream `46f0d2` 不变，
  用 `archive/upstream-dev-46f0d2` 可追溯）：审计发现 4 个生产 bug 并修——
  `shadowstream.clientConn.Write` 原地 XOR 污染调用方明文的 shallow mutation（改为 pooled copy）；
  `shadowio.Writer.WriteBuffer` 绕过 access 锁与非锁写并发（统一带锁 helper）；
  2022 UDP `lastRemoteSeen` 首个 server session 未设导致第二不同会话绕过错误；
  `readResponse` 首头缓冲在 `reader.cache` 中被二次读覆盖且未释放。
  这些修复的评审在 `05ce48a9` 审计树，但该树含本地 replace/测试 harness，**不可发布**；发布分支
  `0683bfcb` 的 9 个文件与审阅树 byte-identical、go.mod/go.sum 保持 upstream 基线。
  两条 Shadowsocks 消费的审计对象不同，不能互相替代。

## WireGuard / AWG 3.1（`wireguard-go` = `20c14314dacf`）

- `random_trailers` + hybrid 时经典握手可达 55+148+1200=1403 B；旧分类器先截到 classical 长度
  再校验 MAC1，导致合法 classical/hybrid 边界失败。最终行为：对非 transport 包先把所有候选
  区完整 unmask（8 B headerHash + 连续 XOR）再按 MAC1 边界选 classical 或 hybrid；`transport`
  只 unmask 16 B；选后再截断，删掉原 switch 的二次 unmask。MAC1 只用于候选分类，完整
  `RoutineHandshake` 的 MAC1/AEAD/static/时间/状态/KEM 校验不省略。
- 证据：真实 `Device` channelBind e2e 的 classical（extra 0/64/512）与 hybrid 切换；hybrid 保持
  `isHybrid=true` / hybrid-size wire；错误 classical MAC1 拒绝；Windows/WSL 定向、race、tailscale
  与 transport 测试由台账记录 PASS（`20c14314` 独立复核 PASS）。
- 边界/未修：两次读取 `randomTrailers` 的 UAPI 原子切换瞬态（true→false）可能单包丢失；只覆盖
  e2e channelBind，未做物理 UDP、外部 AWG peer、1000 次压力；大 unmask 长度含 trailer 的 CPU
  优化留待后续，不属正确性。

## Hysteria2 / TUIC / Hysteria1 等 sing-quic 修复（pin `616b6cc04f0a`）

下列是协议行为修；H1/H2/TUIC 的 fragment 内存预算见
[接收预算与内存门禁](receive-budget-and-memory-gate.md)。

- **TUIC 0-RTT**：`DialEarly` 恢复返回后 exporter 尚未就绪、提前 `OpenUniStream` 对 quic-go
  `streamsMap` 有数据竞争；修复等 `HandshakeComplete` 后再开认证流/导出 token，服务端同样。
  有 ALPN 时恢复 `Used0RTT=true`；无 ALPN 时 Go 本不发 0-RTT，是 no-op 边界。
- **半关闭**：TUIC/Hysteria1 客户端补 `CloseWrite`；三个服务端 `serverConn.CloseWrite` 补真实
  FIN；`CloseWrite` 先于首写时 Hysteria2 不发请求头/服务端空响应不发握手头等问题由 loopback
  半关闭测试覆盖。
- **TUIC 乱序 fragment**：先到合法 fragment 1（Name=None）会在旧实现用 `0:` 建路由 session；
  现在会话级 pending 最多 255 个并在正确首地址 fragment 后回灌；close 全部释放。测试用裸
  quic-go 真 UDP peer，先 0 后 1，最终 1024 重组。
- **Gecko**：maxPacket 512..2048 但读缓冲 1472 会截断；改 2048 内部读缓冲并按认证回显。
- **Brutal**：cwnd 增加官方 `maxDatagramSize` 下限并把 `CanSend` 从 `<` 修正为 `<=`；
  小 RTT/小窗口 case 不再低于下限。
- 上述 `1de6b458` 的独立复核 PASS；`aded273a` 只补 fragment 容量（后被 `616b6cc0` 扩到 H1），
  不是新的协议语义。H1 的 `udpDefragger` 容量/TTL 与发送端 >255 分片 guard 的独立复核见报告 04。
- **未修/未证**：Realm 启动 STUN 失败不重试、TUIC 预认证流 fanout、fragmentTotal<=1 旁路、真实
  外部 peer/移动/长期压力；`Hysteria1` 等真实互操作不因单测通过而宣称完成。

## 通用边界与 AI cautions

- 这些审计的「通过」是**指定 fork commit / 指定红绿用例 / 指定环境**通过；不是全部协议规范重审。
  旧失败补丁（`6aac1fd`、`332b0398`、`b3efd954`、`8aead6fb`、`05ce48a9` 可发布性问题）不要复活。
- 不要把「测试文件存在」或「作者 PASS」改写成 `VERIFIED_INTEROP`/`VERIFIED_DEVICE`。
- 不要试图把 VMess nonce 回绕「兼容地」继续写；不要用 `ReadOnceFrom` 换回短读；不要把
  Shadowsocks 两个包的修复互相移植为已审结论。
- 本模块不覆盖 XHTTP、TrustTunnel、MASQUE、Naive、Mieru（各自模块），也不覆盖 DNS、TUN、
  selector 等主仓机制（[按数据报 guard](packet-destination-guard.md) 与各自模块为主）。
