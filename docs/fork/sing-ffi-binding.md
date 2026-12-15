# libbox bindings: sing-ffi (replaces gomobile)

The binding generator is `go tool sing-ffi build`, pinned by the
`tool github.com/sagernet/sing-ffi/cmd/sing-ffi` directive in `go.mod` and configured by
`experimental/libbox/ffi.json`. The old gomobile StringBox ABI contract
(`docs/fork/libbox-abi-contract.tsv`), the accessor scanner (`scripts/ci/probe-accessors.py`) and
the Apple ObjC probe (`scripts/ci/apple-abi-probe*`) are retired; they described bindings this kernel
no longer produces.

## Outputs

| Platform | Output | Consumer |
| --- | --- | --- |
| `android-main` | `_libbox_build/libbox.aar` | Android `play` / `other` flavors (API 24+, naive outbound) |
| `android-legacy` | `_libbox_build/libbox-legacy.aar` | Android `otherLegacy` flavor (API 21, no naive outbound) |
| `apple` | `_libbox_build/Libbox` SwiftPM package (`Package.swift`, `Sources/Libbox/Bindings.swift`, `CLibbox.xcframework`) | Apple client local package reference `Frameworks/Libbox` |

The wrapper `cmd/internal/build_libbox` composes tags, runs the Apple runtime overlay/startup
policy, and writes `libbox.provenance` with:

```
commit=<40-hex>
version=<release version>
tags.android-main=...
tags.android-legacy=...
tags.apple=...
toolchain.sing_ffi=github.com/sagernet/sing-ffi@<version>
toolchain.go=...
toolchain.kotlin=...
toolchain.ndk=...
toolchain.jdk=...
```

The Android client's `verifyLibboxProvenance` gate continues to read `commit`, `version`,
`tags.android-main` and `tags.android-legacy`; the `toolchain.*` keys are additive provenance.

## Gates

- `scripts/ci/check-libbox-abi.sh` — checks the go.mod tool pin, the `ffi.json` contract, runs
  `go tool sing-ffi build --dry-run` for all three platforms, inspects an Apple client checkout for
  the SwiftPM package + new API symbols, and checks the client gitlink pins (`--pin-only` is the
  push gate; `--skip-client`/`--skip-pin` exist for jobs that already resolved the client).
- `scripts/ci/test-sing-ffi-toolchain.sh` — single-source check: no workflow installs
  gomobile/gobind, the tool directive and ffi.json platforms still agree.
- `scripts/ci/libbox-ffi-contract.py` — offline validator for `ffi.json` and `sing-ffi --dry-run`
  output used by the gate and its self-test.
- Android AAR provenance is validated by `scripts/ci/android-libbox-binding.py` and
  `scripts/ci/android_libbox_binding_abi.py`; producers must record the sing-ffi/Kotlin/NDK/JDK
  toolchain and no longer carry gomobile fields.
- Apple artifacts switch from `Libbox.xcframework` to the `Libbox` SwiftPM package: the inner
  archive is `Libbox.tar.gz`, installed under `Frameworks/Libbox`; the public release asset name
  stays `jiejie-libbox-apple-<version>.tar.gz`.
