# Non-self-managed dependencies: what is adopted, what is not

This is the register HD-4/HD-5 asked for ("all actual dependencies, including the non-self-managed
`sing-openvpn` / `sing-openconnect` / `sing-vmess`; identify fixes that are not adopted") for the
dependencies that have no fork of ours behind them.

A dependency is **non-self-managed** here when all three hold:

1. `go.mod` has no `replace` for it;
2. `scripts/ci/check-go-module-integrity.sh`'s `REQUIRED_FORK_REPLACES` does not name it (that list
   is the repository's own statement of which modules the product is built on: `sing`, `sing-tun`,
   `quic-go`, `sing-quic`, plus the `cronet-go` prefix tree);
3. it does not appear in `release/source-lock.json` (which freezes the fork pins and the client
   revisions).

Their content is pinned by `go.mod` + `go.sum` (and the nested `test` module's pair), i.e. by the
module checksum, not by a fork branch. There is therefore **no fork diff to compare** for them;
what can be audited is whether the pinned revision carries the fix the consuming code was waiting
for, and whether the consumer was adapted in the same change.

| Repository | Pin (root and `test`) | Consumed by | Why it is not forked | Upstream change the pin carries | Consumer adaptation | Conclusion |
| --- | --- | --- | --- | --- | --- | --- |
| `github.com/sagernet/sing-vmess` | `v0.2.9-0.20261110093549-d800eb57f96c` | `protocol/vmess` (inbound, outbound), `protocol/vless/encryption` (`vless` package, `//go:linkname` ABI tests) | Upstream module; the fork has no patches to carry | `15ad18ab5` "Fix VMess and VLESS mux servers with concurrent streams" — dependency-only bump (`go.mod`/`go.sum`, 2 files). Old → new: 10 files, +85 −317, dominated by the `mux.go` rewrite and the chunk-length AEAD/stream paths | None needed; the bump is the whole change | **已接入** — the concurrent-stream fix is in the pin and the only commit that consumes it is the dependency bump. No missing consumer change |
| `github.com/sagernet/sing-openvpn` | `v0.1.1-0.20261110111939-ad7a6ce7d11b` | `protocol/openvpn` (`client.go`, `endpoint.go`, `server.go`, `status.go`, data-channel contract test) | Upstream module; `protocol/openvpn` is our code, the tunnel state machine is upstream's | `729230af1` "Improve idle connection management" — the pin moves from `7d24ecd92837`; old → new: 11 files, +288 −293 (`control_channel.go`, `renegotiation.go`, `tls_config.go`, `peer_data.go`, ...) | Same commit adds the endpoint-side idle policy (`adapter/endpoint.go`, docs, schema) | **已接入** — the pin and its consumer change landed together. The bounded-exit evidence gap is consumer-side (`protocol/openvpn/client.go` `readLoop`) and belongs to B3-05 / B3-3, not to this repository |
| `github.com/sagernet/sing-openconnect` | `v0.1.1-0.20261110063215-cd35f41e8f69` | `protocol/openconnect` (`client.go`, `endpoint.go`, `status.go`, `dns_transport.go`) | Upstream module; same split as OpenVPN | `729230af1` — the pin moves from `6c98622bada6`; old → new: 4 files, +57 −24 (`anyconnect_auth.go`, `client_supervisor.go`, `pulse_session.go`, `anyconnect_session.go`) | Same commit as OpenVPN | **已接入** — same reasoning; the read-loop gap is consumer-side and belongs to B3-05 / B3-3 |
| `github.com/sagernet/gliderssh` | `v0.3.4-0.20261023092853-e0cad6d28647` (root; `test` module indirect at the same version) | `protocol/tailscale/tailssh` (`server.go`, `recording.go`, `server_helper_*.go`, tests) | Upstream SSH fork that the pinned Tailscale expects; our fork-of-Tailscale depends on it | `a71966f67` "deps: consume upstream gliderssh's symlink-checking Unix forwarding" — dependency-only bump (`go.mod`/`go.sum`/`test/*`, 4 files). Old → new: 1 file, `streamlocal.go`, +125 −28 (the symlink check on Unix socket forwarding) | None needed | **已接入** — the symlink fix is in the pin; the tailssh sync itself is B3-02 / B3-1 |

## What "未接入" means here, and why the answer is "none identified"

For a forked module the question is "does our fork carry the fix?". For these four the question is
"does the version we pin carry it?", and each adopted change above is visible in the module cache
as a content delta between the previous and the pinned pseudo-version, plus the consuming commit
that names the pin. **No known fix is missing from the pinned revisions.**

The honest boundary:

- Upstream commits *after* the pinned timestamp cannot be enumerated from this checkout: there is
  no local clone of these four repositories, and the module cache holds released versions only.
  That part of HD-4 is `BLOCKED_BY_ENVIRONMENT` (needs `git ls-remote`/clone of each upstream).
  It does not change the conclusion for the pinned revisions the product actually builds.
- The three known behaviour gaps that touch OpenVPN/OpenConnect are **our** read loops and DNS
  search implementations, not the upstream modules: `protocol/openvpn/client.go` /
  `protocol/openconnect/client.go` bounded exit (B3-05 / B3-3) and the three `dns_transport.go`
  search-domain paths (B3-04 / B3-3). Listing them here would double-assign them; they are
  recorded in the B3-3 handoff instead.
- `protocol/vmess` has no known missing fix beyond the adopted mux change; it is outside B3-2's
  QUIC/uTLS consumer audit and was not otherwise in this batch's scope.

## Reproduce

```sh
# 1. Classification: no replace for these modules, and not in the required-fork list.
git grep -n "replace github.com/sagernet/sing-\(openvpn\|openconnect\|vmess\)\|replace github.com/sagernet/gliderssh" -- go.mod   # no output
grep -A12 '^REQUIRED_FORK_REPLACES=' scripts/ci/check-go-module-integrity.sh
grep -n "sing-openvpn\|sing-openconnect\|sing-vmess\|gliderssh" release/source-lock.json   # no output

# 2. Pins and consumer commits.
git log --oneline -1 -S d800eb57f96c -- go.mod      # 15ad18ab5
git log --oneline -1 -S ad7a6ce7d11b -- go.mod      # 729230af1
git log --oneline -1 -S cd35f41e8f69 -- go.mod      # 729230af1
git log --oneline -1 -S e0cad6d28647 -- go.mod      # a71966f67

# 3. What each bump changed (module cache; read-only).
M="$GOMODCACHE/github.com/sagernet"
git diff --no-index --stat "$M/sing-vmess@v0.2.9-0.20261019223527-a0c58542bd9d" "$M/sing-vmess@v0.2.9-0.20261110093549-d800eb57f96c"
git diff --no-index --stat "$M/sing-openvpn@v0.1.1-0.20261020061844-7d24ecd92837" "$M/sing-openvpn@v0.1.1-0.20261110111939-ad7a6ce7d11b"
git diff --no-index --stat "$M/sing-openconnect@v0.1.1-0.20261103042440-6c98622bada6" "$M/sing-openconnect@v0.1.1-0.20261110063215-cd35f41e8f69"
git diff --no-index --stat "$M/gliderssh@v0.3.4-0.20260531100337-2194faca5648" "$M/gliderssh@v0.3.4-0.20261023092853-e0cad6d28647"
```

The `--no-index` diffs exit 1 by design (a difference exists); that is the measurement, not a
failure.

## The Chromium native archive is not a Go module, and its source is a separate account

`github.com/sagernet/cronet-go` is consumed two ways, and only one of them is a Go module:

- its `lib/*` directories carry prebuilt Chromium native archives (`libcronet.a`) that a release
  build LINKS. Those are not Go modules and `go.mod` says nothing about them; what a release links
  is frozen by `release/cronet-provenance.txt` (archive size + sha256), checked by
  `scripts/ci/verify-cronet-provenance.sh` when the archives are present.
- its `naiveproxy` submodule is a SOURCE dependency: the archives above are built from it. That
  revision is a gitlink inside the cronet-go tree, not an archive, so it cannot go into
  `cronet-provenance.txt` - that file is a gate input whose shape is one row per archive, and a row
  naming a gitlink fails it.

The source revision therefore has its own account, `release/cronet-source-revisions.txt`
(`naiveproxy 0ca66a00765564593eb4d2e6d061fe950ac7cce2` at cronet-go pin `956013155a1e`). The two
files answer different questions - which bytes shipped versus which source produced them - and
neither substitutes for the other. D09 is closed by that split; the reason it could not be closed by
"just add a sixth row" is recorded here so the next window does not retry it.

