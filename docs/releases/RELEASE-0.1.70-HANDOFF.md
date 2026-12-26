# RELEASE 0.1.70 交接记录（修复后复审阶段）

**状态：尚未创建 v0.1.70 正式 tag，尚未公开 Release，尚未发起 TestFlight。** Codex 终审退回了 `8f162f3809`；三项缺陷已在 `fbcaa819ef` 修复，正在重新做 Android 真实生产/绑定、最终 exact-SHA 门禁与复审。只有复审通过后才进行受保护审批和正式发布。最终发布事实在完成后回填。

## Codex 退回项与修复（fbcaa819efb4b72ed43238a537697d9018d1401b）

- **在飞旧采样不再取消新紧急复测。** 用既有 observationSeq 记录通知水线（urgentPollSeq/pendingPressureBaselineSeq/urgentRecheckAt）；只有水线之后开始的 poll 能消费 pending pressure baseline、forceMinInterval、regularCadenceReset 或清除最早到期时间；旧 poll 的普通 re-arm 不会覆盖更早的 minInterval timer。危机完成、Flow watcher/poll 检测终态、TUN/普通回执等完成路径统一走到期保护，均有实际唤醒测试。
- **默认配置的首次异常前历史不再为空。** OOM 已应用的 poll 在 `t.access` 外把已测 footprint、goroutines、connections、原观察序号、采样时刻送入 `Recorder.RecordPollObservation`，沿用现有 worker/环/批写，不触发完整快照、profile 或额外唤醒。环版本升为2、64槽×136B，独立 `ObservationSeq` 域及对应损失边界；live payload 8,704B、payload bound 43,520B、resident bound 44,192B ≤48KiB；标量写入零分配。
- **入队前丢失的关键事件有可还原缺口。** PowerReport samplingStats 新增 `diagnosticsClosedDropped` 与 `diagnosticLosses`（queueFull/enqueueClosed/closeFinalDrop/observerPendingFull/observerSinkReplaced，按入口记录次数、原始观察数、首末时间、序号范围、紧急标记及类别）；数组门丢失的 recordLosses 增加事件类型和诊断范围。OOM diagnosticOverflow 增加 `diagnosticLosses`（queue-full/closed，数量、pressure/reset、首末时间/序号）；accepted事件带入队前 `diagnosticSeq` 与 observedAt；observer 有固定容量损失累计与 out-of-band sink，aggregate尾项计真实原始次数。即使最后一次关键事件被拒且无后续事件，也能从封存 metadata 读回。
- 原 Codex `urgent.go` 反例修前 `reads=1`，修后 `reads=2, interval=2s`。新增回归：紧急水线/重复通知合并/危机完成/Flow终态/最终轮询检测、poll标量钩子/无效测量/stale poll排除、默认8秒历史/flush前history、混合序号域损失、队列满/关停/最终写失败/observer pending及OOM溢出序号范围等。
- **修复后验证：** 完整组合 `go test -mod=readonly ./service/powerreport ./service/oomkiller ./daemon ./cmd/internal/build_shared ./cmd/internal/build_libbox -count=1 -timeout 30m` PASS：4.206 / 204.201 / 96.723 / 6.811 / 5.592 秒；`go vet`这些相关包 PASS。新增 focused tests 全部通过；`service/powerreport` 多次通过。

## 修复后真实构建/绑定

- Apple run `51925211155` at `fbcaa819ef`（pin `b6781677cf1bbe6d03e5d3ad623b7a19f89e0159`）completed/success：libbox（含 Apple regression tests）、iOS、unsigned iOS selfsign均成功；macOS按输入false跳过。它是编译/打包证明，不是设备验证。
- Android repaired producer：ARM64 run `51925178913` attempt1 success；x86_64 `51925183790` attempt1 success；同一 kernel `fbcaa819efb4b72ed43238a537697d9018d1401b`、version0.1.70、NDK28.0.13004108。
  - 新输入 source digest `e6da732e631cdda5e72c3c254e4bed80915c1a6c63783cc42ba4994b3314a401` /2978；full `4e39c4bf1e1b0ca97b916de332ce95f7a1a60ced5ea21b1dffb48671377cbe02` /2979。
  - ARM main 32,687,262 B `dac7404ada4e34b3b58b8c6197d962e332f9e84d6c6aafa3061716c970a40f27`；legacy 28,095,764 B `a39cbd520c08291a030868359f5f0e2cb081818fce67eb01aaa556066e01eb3c`。
  - x86 main 34,956,652 B `9b0a89631eae0889537f130350a3bce191a8f77def9677b99367f7e9b1f9de6f`；legacy 30,235,546 B `52e9624a88b648a9a336a773e1a6a0b2d0724b219bda0a795e292edcc8b13e51`。
  - `bind --write` 生成 Android lock-only 客户端 `ed0a251201bb6b56ab90c76e33f68118433d8071`（父提交 `4f4113eb1286` 已把版本置0.1.70/758），已推送到 clients/android main；根 binding commit `83f15b2f4d`，lock SHA `442ac4548f0d9c5831b9e113d408a0e027e9959daa592436a39969f0b5c27e23`，consumer为ed0a。根 pin元数据提交 `85f355c82e` 更新 ABI SHA/pin-runs/BASELINE，已推送 mem04/integ。
- `release-freeze.py verify --strict` PASS。Selector coverage workflow `51927044997` 在85f355c82e上 completed/success，真实 proof artifact 已下载并经 `record-coverage --fetch-evidence` 接纳；本地 `preflight --check-evidence` 读回 `status=bound`、`selector_proof.status=valid`、`problems=[]`。

## 接下来与边界

- 接纳与proof的最终提交之后，把最终候选 fast-forward 到 `testing`，取得 fresh Verify/Release contract/native-macOS/其他门禁成功证据，重新发 Codex 审核。通过后才做 pinned read-only prepare → protected release-approval → kernel-release dry_run=false → 公开Release/附件/正文/摘要读回与双方约定的 TestFlight 范围。不得把旧8f候选的绿色门禁、旧7c生产者或旧proof冒充修复后证据。
- 按官方发布指引及根 AGENTS：本轮未被明确缩小范围，默认整轮包含内核、Satelite、iOS 与 macOS TestFlight；审批 `client_plan` 要明确覆盖这些平台/Satelite 版本，不能从预跑被跳过或旧版范围推定。
- 已按用户要求清理：远端 TF回执分支两个（同一 receipt snapshot）删除；三个仅用于二分/基线的临时 worktree移除。当前只保留本任务的 `mem04/integ` worktree/分支，发布完删除；不再新建工作分支。
