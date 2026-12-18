# Cronet 2026-12-18 三代版本关系（go list 读回）

本记录对应 testing `c138188c8858cc5f5b0075a34ed095743bd4c818` 的 Cronet 依赖消费。三个"层"的版本号**不是同一事实**，不能互相替代：

| 层 | 位置 | 版本 / SHA |
| --- | --- | --- |
| A. 新五个 native 模块 | `go.mod` require 与 replace；`go list -m -json` 的 `.Version` 与 `.Replace.Version` | `v0.0.0-20261218101850-c5cd0eeab427`（`c5cd0eeab427`） |
| B. 新 `all` 的 go.mod 对其余 24 个 native 的要求 | `all@v0.0.0-20261218102635-9f98d57488da/go.mod` | `v0.0.0-20261210181843-05d39c3f300a`（`05d39c3f300a`） |
| C. 内核实际保留的旧 24 个 native replace | 根 `go.mod` / `test/go.mod` 的 replace；`go list -m -json` 的 `.Replace.Version` | `v0.0.0-20261202054604-956013155a1e`（`956013155a1e`） |

`go list -m -json` 同时在 `.Version` 与 `.Replace.Version` 上读出这层差别：旧 24 个模块的 require 版本随 `go mod tidy` 是 all 要求的 `05d39c3f300a`，而实际 replace（真正消费的目录与字节）仍是旧代 `956013155a1e`；新五个模块两者都是 `c5cd0eeab427`。root require/replace 与 all require/replace 都一致。`go.mod` 与 `test/go.mod` 的 31 条模块结果相同（29 native + root + all）。

这是有意保留旧消费字节，不是误把 all 的 require 当 replace，也不是给旧字节贴新标签：

- `android_arm64`、`android_amd64`、`windows_amd64`、`darwin_arm64`、`ios_arm64` 五个已重建目标的真实 artifact（run 49972137134）在 Cronet go 提交 `9f98d57488da` 上逐字节可由 go 树 blob 复核，并由 2026-12-18 publication run 50274238793 生成；
- 其余 24 个 `lib/*` 的依赖哈希仍与旧 pin `956013155a1e` 对应，未重建、未换标签；旧 tag `archive/pin-956013155a1e` 仍可达（已读回）；
- 新根/新五目标可由新归档 refs `archive/pin-c5cd0eeab427` 与 `archive/pin-9f98d57488da` 保全（已 push/读回）；
- `release/source-lock.json` 同时记录 `cronet_native.shas = [956013155a1e, c5cd0eeab427]` 和逐模块 `cronet_native.module_shas`（5 个 c5cd、24 个 956013）。`release-freeze.py verify` 要求该 map 精确等于 go.mod；`check-pin-runs.py` 的 lock projection 也纳入 `module_shas`，因此把某个模块从旧 SHA 改到已在集合中的新 SHA 也会改变摘要，不再由旧 run 覆盖；
- `release/cronet-provenance-android.txt` 现在同时记录 `android_arm64` 与 `android_amd64` 的真实字节（`verify-cronet-provenance.sh android` 两个 glob；Git Bash 实测 PASS，2 个 archives）；其他平台 manifest 保持各自真实记录；
- `release/dependencies.json` 的 root / all / cronet_native note 与 archived_ref 已同步（root → archive/pin-c5cd0eeab427，all → archive/pin-9f98d57488da）。

读回命令（Windows Go 1.27.4）：

```
go list -m -json github.com/sagernet/cronet-go github.com/sagernet/cronet-go/all \
  github.com/sagernet/cronet-go/lib/<29 modules>
go -C test list -m -json <same 31 modules>
```

结果摘要（两份完全一致）：root `require=c5cd0eeab427 replace=c5cd0eeab427`；all `require=9f98d57488da replace=9f98d57488da`；native `(require, replace)` 计数 = `(05d39c3f300a, 956013155a1e) ×24` + `(c5cd0eeab427, c5cd0eeab427) ×5`；replace 目标都是 `github.com/Piggy-Cat-bit-shadow/cronet-go/...`（29 个不同 target）。
