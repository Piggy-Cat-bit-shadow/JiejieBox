# 行号引用复核表（Line-reference audit, 2026-12-02）

按 `REFRESH.md` §43.1 / §40-13 产出的复核表。范围：本次刷新触及的知识文件。
方法：抽取被引用的 `path:line`，解析到所在文件的**最近一层 Go 声明**（`func`/`type`/`var`/`const`），
裸文件名按全仓唯一后缀解析；锚点提交为远端 `testing` 的 `e312cf457`。

## 结论（先读这一段）

- 命中 **146** 处引用：**98** 处解析到具体符号，**48** 处未能解析（原因逐条列在表里）。
- 因此本次刷新在 §40-13 上是 **`INCOMPLETE`**：复核表已产出，但未全部解析，且未逐处改写成符号形式。
  未解析不等于"引用是错的"，只等于"本轮没有证明它是对的"——按 §43.4，这必须写成未覆盖，而不是通过。
- 未解析的主要形态：`shell`/`yaml` 文件没有 Go 声明可锚定；裸文件名在仓内存在同名多份，或解析到错误文件
  （如 `manager.go:235-237` 命中的文件只有 83 行）。这些需要人工改成「路径 + 符号」才能复核。

## 复核表
| knowledge file | citation | symbol at that line | status |
|---|---|---|---|
| `ACCEPTANCE.md` | `box_cross_kind_cycle_test.go:91` | `func newBoxFromConfig` | OK @ `e312cf457` |
| `ACCEPTANCE.md` | `adapter/lifecycle.go:112-138` | `type scopeCleanup` | OK @ `e312cf457` |
| `ACCEPTANCE.md` | `common/runtimecoord/coordinator.go:80-104` | `func Advance` | OK @ `e312cf457` |
| `ACCEPTANCE.md` | `route/reference.go:440-494` | `func update` | OK @ `e312cf457` |
| `ACCEPTANCE.md` | `box.go:1166-1168` | `func Start` | OK @ `e312cf457` |
| `ACCEPTANCE.md` | `manager.go:235-237` | �� | **UNRESOLVED**: line beyond end of file (83 lines) |
| `ACCEPTANCE.md` | `manager_physicalpath_test.go:357-373` | `func TestNoDryRunWithoutTheDeclarationsKeepsTheManagerUnchanged` | OK @ `e312cf457` |
| `ACCEPTANCE.md` | `physicalpath.go:564-600` | `func reversePacketOrder` | OK @ `e312cf457` |
| `ACCEPTANCE.md` | `physicalpath_test.go:462-482` | `func TestHopZeroIsTheNearestEntryForTheWholeMatrix` | OK @ `e312cf457` |
| `ACCEPTANCE.md` | `route/route.go:1211-1217` | `func preMatchFlowWithTruth` | OK @ `e312cf457` |
| `ACCEPTANCE.md` | `quic_ownership_test.go:271-280` | `func TestQUICSniffContextOwnershipEndToEnd` | OK @ `e312cf457` |
| `ACCEPTANCE.md` | `common/runtimecoord/platform_events.go:152-220` | `type TrimLevel` | OK @ `e312cf457` |
| `ACCEPTANCE.md` | `verify.yml:252-258` | �� | **UNRESOLVED**: no enclosing declaration |
| `ACCEPTANCE.md` | `common/runtimecoord/platform_events.go:152-220` | `type TrimLevel` | OK @ `e312cf457` |
| `ACCEPTANCE.md` | `daemon/started_service.go:39` | �� | **UNRESOLVED**: no enclosing declaration |
| `ACCEPTANCE.md` | `experimental/libbox/command_client.go:760` | `func handleConnectionsStream` | OK @ `e312cf457` |
| `ACCEPTANCE.md` | `apple-client-source.sh:110-133` | �� | **UNRESOLVED**: no enclosing declaration |
| `ACCEPTANCE.md` | `release-apple.sh:181` | �� | **UNRESOLVED**: no enclosing declaration |
| `buffer-ownership.md` | `common/buf/alloc.go:11` | �� | **UNRESOLVED**: no such file |
| `buffer-ownership.md` | `buffer_standard.go:7` | �� | **UNRESOLVED**: no such file |
| `buffer-ownership.md` | `common/buf/alloc.go:89-97` | �� | **UNRESOLVED**: no such file |
| `buffer-ownership.md` | `common/buf/alloc.go:41-44` | �� | **UNRESOLVED**: no such file |
| `buffer-ownership.md` | `buffer.go:343-369` | �� | **UNRESOLVED**: no such file |
| `buffer-ownership.md` | `common/buf/buffer.go:137-144` | �� | **UNRESOLVED**: no such file |
| `buffer-ownership.md` | `common/bufgeom/geometry_test.go:99` | `func TestBufferAcquireNeverReallocatesThePayload` | OK @ `e312cf457` |
| `buffer-ownership.md` | `common/sniff/sniff.go:88-91` | `var DefaultPacketSniffers` | OK @ `e312cf457` |
| `buffer-ownership.md` | `common/sniff/quic.go:23-35` | �� | **UNRESOLVED**: no enclosing declaration |
| `buffer-ownership.md` | `common/sniff/quic.go:184` | `func QUICClientHello` | OK @ `e312cf457` |
| `buffer-ownership.md` | `common/sniff/quic.go:306-307` | `func QUICClientHello` | OK @ `e312cf457` |
| `buffer-ownership.md` | `common/sniff/quic.go:125-131` | `func QUICClientHello` | OK @ `e312cf457` |
| `buffer-ownership.md` | `quic_ownership_test.go:314-350` | `func TestQUICSniffContextFragmentsDoNotAliasTheDatagram` | OK @ `e312cf457` |
| `buffer-ownership.md` | `quic_boundary_test.go:427-456` | `func TestQUICInitialFragmentOutlivesTheDatagram` | OK @ `e312cf457` |
| `buffer-ownership.md` | `sniff_bounded_copy_internal_test.go:120-156` | `func TestTheRetainedFragmentIsBoundedByThePacketNotTheDatagram` | OK @ `e312cf457` |
| `buffer-ownership.md` | `transport/masque/session.go:530-533` | `func writePackets` | OK @ `e312cf457` |
| `buffer-ownership.md` | `transport/masque/session.go:472-477` | `func classifyWrappedDatagramError` | OK @ `e312cf457` |
| `buffer-ownership.md` | `transport/masque/session.go:584-588` | `const maxOwnedDatagramBatch` | OK @ `e312cf457` |
| `buffer-ownership.md` | `protocol/masque/client.go:594` | `func h3ConnectionState` | OK @ `e312cf457` |
| `buffer-ownership.md` | `transport/masque/server.go:428` | `func WritePacketBuffers` | OK @ `e312cf457` |
| `buffer-ownership.md` | `route/route.go:394-400` | `func RoutePacketConnectionEx` | OK @ `e312cf457` |
| `buffer-ownership.md` | `route/route.go:146` | `func routeConnection` | OK @ `e312cf457` |
| `buffer-ownership.md` | `route/route.go:400` | `func RoutePacketConnectionEx` | OK @ `e312cf457` |
| `buffer-ownership.md` | `route/dns.go:44` | `func hijackDNSStream` | OK @ `e312cf457` |
| `buffer-ownership.md` | `route/fakeip_conn.go:205` | `func WritePacketBatch` | OK @ `e312cf457` |
| `buffer-ownership.md` | `common/trafficsched/gate.go:135` | `func WriteVectorised` | OK @ `e312cf457` |
| `buffer-ownership.md` | `adapter/outbound.go:214-219` | `type DynamicOutboundManager` | OK @ `e312cf457` |
| `buffer-ownership.md` | `route/reference.go:420-440` | `func update` | OK @ `e312cf457` |
| `buffer-ownership.md` | `route/reference.go:394-411` | `func update` | OK @ `e312cf457` |
| `buffer-ownership.md` | `route/reference.go:496-511` | `func update` | OK @ `e312cf457` |
| `buffer-ownership.md` | `route/reference.go:479-484` | `func update` | OK @ `e312cf457` |
| `buffer-ownership.md` | `adapter/lifecycle.go:124-125` | `const closeDiagnosticsStackBudget` | OK @ `e312cf457` |
| `buffer-ownership.md` | `common/runtimecoord/coordinator.go:307-309` | `func Complete` | OK @ `e312cf457` |
| `buffer-ownership.md` | `experimental/libbox/internal/runtimeinfo/pool_badlinkname.go:14` | �� | **UNRESOLVED**: no enclosing declaration |
| `buffer-ownership.md` | `splice_linux.go:68-70` | �� | **UNRESOLVED**: no such file |
| `buffer-ownership.md` | `ktls_read_wait.go:35` | `func WaitReadBuffer` | OK @ `e312cf457` |
| `buffer-ownership.md` | `ktls_read_wait.go:22-27` | `func InitializeReadWaiter` | OK @ `e312cf457` |
| `masque-connectip.md` | `test/jiejie/reference/connect_ip_go_interop_test.go:14` | �� | **UNRESOLVED**: no enclosing declaration |
| `masque-connectip.md` | `capsule.go:45` | `func ReadVarint` | OK @ `e312cf457` |
| `masque-connectip.md` | `capsule.go:30` | `func ReadVarint` | OK @ `e312cf457` |
| `masque-connectip.md` | `capsule_dns.go:179` | `func validate` | OK @ `e312cf457` |
| `masque-connectip.md` | `capsule_dohpath.go:290` | `func validateTemplateExpression` | OK @ `e312cf457` |
| `masque-connectip.md` | `capsule_svcb.go:150` | `func ValidateServiceParameters` | OK @ `e312cf457` |
| `masque-connectip.md` | `template.go:15` | `type expression` | OK @ `e312cf457` |
| `masque-connectip.md` | `transport/masque/client.go:704` | `func handleRouteAdvertisement` | OK @ `e312cf457` |
| `masque-connectip.md` | `server.go:579` | �� | **UNRESOLVED**: line beyond end of file (65 lines) |
| `masque-connectip.md` | `session.go:20` | �� | **UNRESOLVED**: line beyond end of file (14 lines) |
| `masque-connectip.md` | `session.go:80` | �� | **UNRESOLVED**: line beyond end of file (14 lines) |
| `masque-connectip.md` | `session.go:493` | �� | **UNRESOLVED**: line beyond end of file (14 lines) |
| `masque-connectip.md` | `client.go:24` | `type creationAdmission` | OK @ `e312cf457` |
| `masque-connectip.md` | `server.go:24` | `func NewServer` | OK @ `e312cf457` |
| `masque-connectip.md` | `pool.go:10` | �� | **UNRESOLVED**: no enclosing declaration |
| `masque-connectip.md` | `route_matcher.go:49` | `type routeMatcher` | OK @ `e312cf457` |
| `masque-connectip.md` | `session.go:530-532` | �� | **UNRESOLVED**: line beyond end of file (14 lines) |
| `masque-connectip.md` | `session.go:472-477` | �� | **UNRESOLVED**: line beyond end of file (14 lines) |
| `masque-connectip.md` | `session.go:584-588` | �� | **UNRESOLVED**: line beyond end of file (14 lines) |
| `masque-connectip.md` | `protocol/masque/client.go:594` | `func h3ConnectionState` | OK @ `e312cf457` |
| `masque-connectip.md` | `transport/masque/server.go:428` | `func WritePacketBuffers` | OK @ `e312cf457` |
| `masque-connectip.md` | `session.go:562-573` | �� | **UNRESOLVED**: line beyond end of file (14 lines) |
| `masque-connectip.md` | `transport/http/client_h3.go:105` | `func newHTTP3Client` | OK @ `e312cf457` |
| `masque-connectip.md` | `client.go:50` | `func NewTransport` | OK @ `e312cf457` |
| `masque-connectip.md` | `client.go:473` | �� | **UNRESOLVED**: line beyond end of file (151 lines) |
| `masque-connectip.md` | `transport/masque/client.go:585` | `func WritePacketBuffers` | OK @ `e312cf457` |
| `masque-connectip.md` | `transport/masque/server.go:495` | `func assignedAddresses` | OK @ `e312cf457` |
| `masque-connectip.md` | `option/masque.go:34-40` | `type _MASQUEClientEndpointOptions` | OK @ `e312cf457` |
| `masque-connectip.md` | `option/masque.go:33-44` | `type _MASQUEClientEndpointOptions` | OK @ `e312cf457` |
| `masque-connectip.md` | `bootstrap_cache.go:311` | `func buildBootstrapResolution` | OK @ `e312cf457` |
| `masque-connectip.md` | `client.go:745` | �� | **UNRESOLVED**: line beyond end of file (151 lines) |
| `masque-connectip.md` | `session.go:516-524` | �� | **UNRESOLVED**: line beyond end of file (14 lines) |
| `masque-connectip.md` | `server.go:298` | �� | **UNRESOLVED**: line beyond end of file (65 lines) |
| `ci-release.md` | `client-macos.yml:46` | �� | **UNRESOLVED**: no enclosing declaration |
| `ci-release.md` | `release-contract-verify.yml:311` | �� | **UNRESOLVED**: no enclosing declaration |
| `ci-release.md` | `server-linux-amd64.yml:742` | �� | **UNRESOLVED**: no enclosing declaration |
| `ci-release.md` | `check-go-module-integrity.sh:165-167` | �� | **UNRESOLVED**: no enclosing declaration |
| `ci-release.md` | `local_resolved_linux.go:60-62` | `type DBusResolvedResolver` | OK @ `e312cf457` |
| `ci-release.md` | `release-artifacts.sh:1706` | �� | **UNRESOLVED**: no enclosing declaration |
| `ci-release.md` | `release-artifacts.sh:1378` | �� | **UNRESOLVED**: no enclosing declaration |
| `ci-release.md` | `test-release-artifacts.sh:1909-1930` | �� | **UNRESOLVED**: no enclosing declaration |
| `ci-release.md` | `client-apple.yml:268` | �� | **UNRESOLVED**: no enclosing declaration |
| `ci-release.md` | `client-apple.yml:319` | �� | **UNRESOLVED**: no enclosing declaration |
| `ci-release.md` | `client-apple.yml:265` | �� | **UNRESOLVED**: no enclosing declaration |
| `ci-release.md` | `verify.yml:337-338` | �� | **UNRESOLVED**: no enclosing declaration |
| `ci-release.md` | `transport/masque/session.go:496` | `func writePackets` | OK @ `e312cf457` |
| `ci-release.md` | `transport/http/client_h3.go:690` | `func SendDatagramOwned` | OK @ `e312cf457` |
| `INVARIANTS.md` | `adapter/lifecycle.go:112-138` | `type scopeCleanup` | OK @ `e312cf457` |
| `INVARIANTS.md` | `common/runtimecoord/coordinator.go:191-238` | `type Registration` | OK @ `e312cf457` |
| `INVARIANTS.md` | `protocol/group/loadbalance.go:259-261` | `func All` | OK @ `e312cf457` |
| `INVARIANTS.md` | `common/physicalpath/physicalpath.go:261-264` | `type Hop` | OK @ `e312cf457` |
| `INVARIANTS.md` | `leaves.go:305-310` | `func Leaves` | OK @ `e312cf457` |
| `INVARIANTS.md` | `physicalpath_test.go:462-482` | `func TestHopZeroIsTheNearestEntryForTheWholeMatrix` | OK @ `e312cf457` |
| `INVARIANTS.md` | `dependency_on_group_test.go:148-155` | `func TestANestedGroupDependencyEchoesOnceAndNotTwice` | OK @ `e312cf457` |
| `INVARIANTS.md` | `common/dialer/dialer.go:187` | `func ResolveAuthority` | OK @ `e312cf457` |
| `INVARIANTS.md` | `common/dialer/capability.go:100` | `func resolvedDetour` | OK @ `e312cf457` |
| `INVARIANTS.md` | `detour.go:63` | `func Dialer` | OK @ `e312cf457` |
| `INVARIANTS.md` | `adapter/outbound/manager.go:235-237` | `func EnablePhysicalPathValidation` | OK @ `e312cf457` |
| `INVARIANTS.md` | `manager_physicalpath_test.go:357-373` | `func TestNoDryRunWithoutTheDeclarationsKeepsTheManagerUnchanged` | OK @ `e312cf457` |
| `INVARIANTS.md` | `sniff.go:88-91` | `var DefaultPacketSniffers` | OK @ `e312cf457` |
| `INVARIANTS.md` | `quic.go:36-54` | �� | **UNRESOLVED**: no enclosing declaration |
| `INVARIANTS.md` | `quic.go:183-184` | `func QUICClientHello` | OK @ `e312cf457` |
| `INVARIANTS.md` | `quic.go:125-131` | `func QUICClientHello` | OK @ `e312cf457` |
| `INVARIANTS.md` | `session.go:484-489` | �� | **UNRESOLVED**: line beyond end of file (14 lines) |
| `INVARIANTS.md` | `quic_ownership_test.go:314-350` | `func TestQUICSniffContextFragmentsDoNotAliasTheDatagram` | OK @ `e312cf457` |
| `INVARIANTS.md` | `quic_boundary_test.go:427-456` | `func TestQUICInitialFragmentOutlivesTheDatagram` | OK @ `e312cf457` |
| `INVARIANTS.md` | `sniff_bounded_copy_internal_test.go:120-156` | `func TestTheRetainedFragmentIsBoundedByThePacketNotTheDatagram` | OK @ `e312cf457` |
| `INVARIANTS.md` | `transport/masque/session.go:551-579` | `func writePackets` | OK @ `e312cf457` |
| `INVARIANTS.md` | `route/reference.go:440-494` | `func update` | OK @ `e312cf457` |
| `INVARIANTS.md` | `route/reference.go:154-197` | `func appendDomainResolver` | OK @ `e312cf457` |
| `INVARIANTS.md` | `route/reset_entrypoints_test.go:95` | `func TestReleaseMemoryResetsThenClosesIdle` | OK @ `e312cf457` |
| `INVARIANTS.md` | `route/reset_entry_matrix_test.go:103` | `func TestWindowsPowerResumeWithoutSuspendIsIgnored` | OK @ `e312cf457` |
| `INVARIANTS.md` | `box_lifecycle.go:141` | `func resumed` | OK @ `e312cf457` |
| `INVARIANTS.md` | `check-apple-source-selection.sh:124-136` | �� | **UNRESOLVED**: no enclosing declaration |
| `INVARIANTS.md` | `apple-client-source.sh:88-105` | �� | **UNRESOLVED**: no enclosing declaration |
| `INVARIANTS.md` | `release.yml:144-204` | �� | **UNRESOLVED**: no enclosing declaration |
| `INVARIANTS.md` | `scripts/ci/verify-release-acceptance.sh:99-102` | �� | **UNRESOLVED**: no enclosing declaration |
| `INVARIANTS.md` | `common/trafficsched/doc.go:93-97` | �� | **UNRESOLVED**: no enclosing declaration |
| `INVARIANTS.md` | `route/dial_governor.go:22-24` | �� | **UNRESOLVED**: no enclosing declaration |
| `INVARIANTS.md` | `option/traffic_scheduler_test.go:31` | `func TestTrafficSchedulerAbsentIsUnset` | OK @ `e312cf457` |
| `INVARIANTS.md` | `scripts/ci/check-go-module-integrity.sh:105-124` | �� | **UNRESOLVED**: no enclosing declaration |
| `INVARIANTS.md` | `include/quic_stub.go:48` | `func registerQUICInbounds` | OK @ `e312cf457` |
| `INVARIANTS.md` | `include/quic_stub.go:48` | `func registerQUICInbounds` | OK @ `e312cf457` |
| `INVARIANTS.md` | `protocol/naive/inbound.go:212-236` | `func Start` | OK @ `e312cf457` |
| `INVARIANTS.md` | `route/route.go:1437-1444` | `func prepareMatchMetadata` | OK @ `e312cf457` |
| `INVARIANTS.md` | `route/route.go:791-796` | `func routeOptionsForAction` | OK @ `e312cf457` |
| `INVARIANTS.md` | `route/bypass_verdict.go:29` | `type BypassVerdict` | OK @ `e312cf457` |
| `INVARIANTS.md` | `route/route.go:1211-1217` | `func preMatchFlowWithTruth` | OK @ `e312cf457` |
| `INVARIANTS.md` | `common/sniff/sniff.go:182-199` | `func peekStream` | OK @ `e312cf457` |
| `INVARIANTS.md` | `dns/client_negative.go:139` | `func nxdomainKeyFrom` | OK @ `e312cf457` |
| `INVARIANTS.md` | `dryrun.go:470-493` | `func ValidateRoots` | OK @ `e312cf457` |

citations: 146, resolved: 98, unresolved: 48
