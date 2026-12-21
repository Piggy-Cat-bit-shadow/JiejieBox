# Release source lock

Derived from the pins the tree actually builds - `go.mod`, `test/go.mod` and the
client gitlinks - by `scripts/ci/release-freeze.py snapshot`. Not a wish list: a
value here that disagrees with the tree fails `release-freeze.py verify`.

`derived at commit` below is the parent the file was generated from, not the release
candidate. The candidate is the commit that contains this file, which is the commit a
release tag names.

| | |
|---|---|
| release version | `0.1.66` |
| derived at commit | `ce49712b061c2860f34de02788266000dadb059a` |

This file is the report; `release/source-lock.json` is the committed lock and
carries the pins only, so a branch moving without changing a pin does not churn it.
| branch | `p3/integration-r25` |

## Go modules

| module | pinned | branch tip | relation | policy |
|---|---|---|---|---|
| `github.com/sagernet/sing` | `v0.9.6-0.20261220203235-c9c5041cf36b` | `c9c5041cf36b` | identical | update |
| `github.com/sagernet/sing-tun` | `v0.9.7-0.20261220192208-712e493bd4f2` | `712e493bd4f2` | identical | update |
| `github.com/sagernet/sing-quic` | `v0.7.2-0.20261220222508-616b6cc04f0a` | `616b6cc04f0a` | identical | update |
| `github.com/sagernet/quic-go` | `v0.61.1-0.20261220191656-f3bd87da0d70` | `f3bd87da0d70` | identical | update |
| `github.com/metacubex/utls` | `v1.8.8-0.20261220160810-c6684e030883` | `c6684e030883` | identical | update |
| `github.com/sagernet/wireguard-go` | `v0.8.0-awg.4.0.20261220201525-20c14314dacf` | `20c14314dacf` | identical | controlled |
| `github.com/sagernet/sing-anytls` | `v0.0.0-20261220192832-71fe2dcbcf16` | `71fe2dcbcf16` | identical | update |
| `github.com/sagernet/sing-shadowsocks` | `v0.2.9-0.20261220201244-22b76cd75792` | `22b76cd75792` | identical | update |
| `github.com/sagernet/sing-shadowsocks2` | `v0.0.0-20261220220941-0683bfcbab71` | `0683bfcbab71` | identical | update |
| `github.com/sagernet/sing-vmess` | `v0.2.9-0.20261220202826-0fd6b4954fb2` | `0fd6b4954fb2` | identical | update |
| `github.com/enfein/mieru/v3` | `v3.39.1-0.20261220203228-834596bf16f7` | `834596bf16f7` | identical | update |
| `github.com/sagernet/cronet-go` | `v0.0.1-143.0.7499.109-2.0.20261221003209-86ab484d435f` | `86ab484d435f` | identical | controlled |
| `github.com/sagernet/cronet-go/all` | `v0.0.0-20261221003209-86ab484d435f` | `86ab484d435f` | identical | controlled |

cronet-go native modules: 29, pinned at `42b76a07535c,956013155a1e` (policy `controlled`; the
archives come from a Chromium toolchain this repository does not have).

## Clients

| path | pinned | branch tip | relation | policy |
|---|---|---|---|---|
| `clients/apple` | `c36c4cba59af3de9f8b724ac3449854a79a5cdfc` | `c36c4cba59af` | identical | update |
| `clients/android` | `0e5cb6ba01ee9b786448cf6201a75b98db9cef7f` | `0e5cb6ba01ee` | identical | update |
| `clients/desktop` | `55e2f960a625945a1c5a18793e1347059665547e` | `55e2f960a625` | identical | report |
| `clients/desktop:dashboard` | `-` | `3b6d4eea410b` | skipped | report |

## Upstream references

| upstream | branch | tip |
|---|---|---|
| `MetaCubeX/utls` | `v1.9.0-mod-meta` | `89a07ad380e2` |
| `SagerNet/sing-box` | `testing` | `cabe4b2386ce` |
