# Build profiles

One `testing` source tree produces platform-specific core binaries, mobile libraries and
client packages. The two CLI profiles below are part of that product matrix, not its complete
list. Features are selected by the actual tag files and constructors in `include/registry.go`;
the fork adds protocols and integration code as well as inheriting upstream capabilities.

For the current asset list, see the [platform table](../README.md#客户端与命令行内核).
Windows has a separate `release/DEFAULT_BUILD_TAGS_WINDOWS` profile, including
`with_naive_outbound,with_purego`. Mobile builds use the tags assembled by their builders;
the Apple/Android libbox shared set includes `with_trusttunnel`, `with_xhttp` and
`with_naive_outbound`; Apple mobile targets and both Android variants add
`with_low_memory`, while macOS does not. See [TF build](TESTFLIGHT-MAC.md).

| | Linux Server | macOS Client |
| --- | --- | --- |
| Target | `linux/amd64` | `darwin/arm64` |
| CGO | disabled | enabled for Cronet |
| Tag file | `release/DEFAULT_BUILD_TAGS_OTHERS` | `release/DEFAULT_BUILD_TAGS` |
| Registry | `include/registry.go` | `include/registry.go` |
| Workflow | `.github/workflows/server-linux-amd64.yml` | `.github/workflows/client-macos.yml` |

The files follow the upstream profile convention, with this fork's retained Lite whitelist and
platform requirements. `DEFAULT_BUILD_TAGS` is the Darwin profile despite its generic name;
do not use it as a Windows recipe. All three current CLI tag files include
`with_quic`, `with_utls`, `with_clash_api`, `with_xhttp`, `with_trusttunnel`, `badlinkname`
and `http2legacy`. The Darwin and Windows profiles additionally include
`with_naive_outbound`; Windows also includes `with_purego`. Consult the tag file used by each
mobile builder separately before claiming that a mobile artifact carries a feature.

One entry is deliberately missing from both, and it is not a capability:
`tfogo_checklinkname0`, which records that the build passes `-checklinkname=0`. The products do
pass that flag, but these files are also read by `go build ./...` and `go test ./...` under those
tags, where cmd/go cannot apply `-ldflags` to one package - and with the tag set,
`experimental/libbox`'s `//go:linkname` pulls of runtime internals stop linking. The tag lives
where the flag does: `cmd/internal/mobilebuildtags` for the libbox artifacts and
`cmd/internal/build_boxdd` for the daemon. See
[build from source](installation/build-from-source.md).

## Capability boundary

Since **v0.1.75 Lite** the default binaries deliberately carry a **retained reduced profile**,
not the complete upstream registry. The reduction is permanent for this profile: it is not a
one-off build followed by a restore, and there is no second Full default profile. The tag files
and tests are authoritative; removed protocol source remains in the tree but is not compiled or
promised by the shipped binaries.

The retained set includes `hysteria`, `hysteria2`, `tuic`, `vmess`, `trojan`, `vless`,
`shadowsocks`/SS2022, `anytls`, `snell`, `ssh`, `tor`, MASQUE, Mieru, the retained inbounds and
transports (including XHTTP and FakeIP/TUN), the `resolved` / `ssmapi` / `origin_ca` services,
and this fork's TrustTunnel uTLS/H2/H3. The default profile intentionally excludes WireGuard/AWG,
Tailscale/DERP, OpenVPN, OpenConnect, IKEv2, SSTP, USBIP, DHCP DNS transport, ACME/CCM/OCM and
Cloudflared. A rejected configuration must say `not included in this build`; consult the
capability boundary section in `scripts/ci/verify-full-capabilities.sh` for the exact positive
and negative matrix.

The practical differences must be read from the current files:

- The **server** profile omits `with_naive_outbound`, because the Cronet outbound
  is a client capability. The Naive **inbound** is present in both — the live
  production configuration declares one.
- The **Darwin client** profile adds `with_naive_outbound`; `with_utls` is present in
  all current CLI profiles. TrustTunnel inbound/outbound (uTLS and H2/H3) is retained
  through `with_trusttunnel` and `with_quic`. AmneziaWG is not part of v0.1.75 Lite:
  an AWG config is rejected rather than treated as plain WireGuard.
  The Darwin profile does NOT add `with_gvisor`:
  upstream retired that tag when it removed the gVisor dependency in favour of the
  in-process Go TUN stack, and both profiles follow. `scripts/ci/build-macos-client.sh`
  asserts this in both directions - the required tags must be present, and retired
  tags must not reappear.

An upstream protocol or dependency update still needs integration and verification of the
registry, tags and platform contracts. Sharing the registry design does not automatically
consume a moving upstream branch. Source support, a successful build and a published asset
are separate facts.

## Clash API

`with_clash_api` is enabled in both profiles, as upstream ships it. The Clash API and
the Native `api` service are two management surfaces over **one** instance: they share
the traffic manager and the routing-mode manager, so a mode set through the Native
API's `SetClashMode` is the mode the Clash API reports, and both observe the same
connection and log streams.

The two may be configured together. `external_controller` is what makes the Clash API
listen; the Native API listens through its own `api` service entry.

See [server](JIEJIE-SERVER.md) and [macOS client](JIEJIE-MACOS-CLIENT.md) for
product details, and [FORK-DIFF.md](FORK-DIFF.md) for the full list of
fork-specific changes.

## Build and verification

```sh
./scripts/ci/build-server.sh linux amd64 dist/sing-box-linux-amd64
./scripts/ci/build-macos-client.sh arm64 dist/sing-box-darwin-arm64

./scripts/ci/verify-full-capabilities.sh dist/sing-box-darwin-arm64
./scripts/ci/check-macos-client-config.sh dist/sing-box-darwin-arm64 /tmp/cfg
./scripts/ci/check-macos-client-runtime.sh dist/sing-box-darwin-arm64 /tmp/runtime
./scripts/ci/check-macos-client-headless.sh dist/sing-box-darwin-arm64 /tmp/headless
```

`verify-full-capabilities.sh` (the historical filename is kept) builds a minimal valid
configuration for every retained major protocol, DNS transport, endpoint and service through the
shipped binary's own registry, and checks that representative removed capabilities are rejected.
It is a representative runtime capability smoke, not a claim that every upstream option,
all-platform artifact or device path was executed.

Each build script reads its tag file, and each workflow checks the binary it
builds. The scripts inject the version, use `-trimpath` and disable VCS metadata.
Reproducibility means equal hashes for repeated builds with the same source,
toolchain and build environment; it does not promise bit-identical output across
unrelated machines or toolchains.

## CI

Push workflows run formatting, focused tests, one product build and
capability/config/runtime checks. `workflow_dispatch` with `deep_checks=true` adds
the expensive checks, including vet, reproducibility, race/fuzz work and relevant
reference or Cronet checks. Consult the two workflows for the exact current steps
and gates. Documentation-only changes are excluded from product builds by their
path filters.
