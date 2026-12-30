module github.com/sagernet/sing-box

go 1.26.11

toolchain go1.27.5

// The go line moved to 1.26 so that golang.org/x/net v0.63.0 and golang.org/x/crypto v0.59.0 - the
// releases that cover every advisory govulncheck reported as reachable - can be required at all.
// Moving it also moves Go's GODEBUG defaults, and one of them changes the wire: `tlssecpmlkem`
// became on, which adds SecP256r1MLKEM768 and SecP384r1MLKEM1024 to every ClientHello. This
// product's camouflage is built for the pre-1.26 group set, so that default is pinned back here
// instead of trading a fingerprint for the fixes. Measured with scripts/ci/clienthello-probe:
// 1.25.5 -> [4588 29 23 24 25]; 1.26.0 without this -> [4588 4587 4589 29 23 24 25]; with it ->
// [4588 29 23 24 25]. Scope: this is the main module's build context, so the CLI, the daemon and
// gomobile/libbox built from this module inherit it; an embedder building its own main module does
// not, and needs the same line (or an explicit CurvePreferences) of its own. Release binaries also
// link with release/LDFLAGS' -X runtime.godebugDefault=..., which REPLACES this computed default
// string instead of merging into it: that list must keep tlssecpmlkem=0 (and the other names in
// `go version -m`'s DefaultGODEBUG), or the shipped ClientHello is the 7-group 1.26 set.
// Go 1.27.5 also changes the default curve order and key share (tlsdemote256ecc); pin that back
// too so the shipped ClientHello stays the measured pre-1.27.5 group set.
godebug tlssecpmlkem=0

godebug tlsdemote256ecc=0

require (
	filippo.io/age v1.3.1
	github.com/anthropics/anthropic-sdk-go v1.26.0
	github.com/caddyserver/certmagic v0.25.3-0.20260421143802-60d9d8b415d6
	github.com/caddyserver/zerossl v0.1.5
	github.com/coder/websocket v1.8.15
	github.com/creack/pty v1.1.24
	github.com/cretz/bine v0.2.0
	github.com/database64128/tfo-go/v2 v2.3.2
	github.com/dblohm7/wingoes v0.0.0-20260526185140-fb298caac7ca
	github.com/enfein/mieru/v3 v3.39.0
	github.com/go-chi/chi/v5 v5.2.5
	github.com/go-chi/render v1.0.3
	github.com/godbus/dbus/v5 v5.2.2
	github.com/gofrs/uuid/v5 v5.5.1
	github.com/insomniacslk/dhcp v0.0.0-20260901064844-234b97448fae
	github.com/jsimonetti/rtnetlink v1.4.2
	github.com/keybase/go-keychain v0.0.1
	github.com/klauspost/cpuid/v2 v2.3.0
	github.com/libdns/acmedns v0.5.0
	github.com/libdns/alidns v1.0.6
	github.com/libdns/cloudflare v0.2.2
	github.com/libdns/libdns v1.1.1
	github.com/logrusorgru/aurora v2.0.3+incompatible
	github.com/mattn/go-runewidth v0.0.27
	github.com/mdlayher/netlink v1.11.2
	github.com/metacubex/utls v1.8.7
	github.com/mholt/acmez/v3 v3.1.6
	github.com/miekg/dns v1.1.72
	github.com/openai/openai-go/v3 v3.26.0
	github.com/oschwald/maxminddb-golang v1.13.1
	github.com/pkg/sftp v1.13.10
	github.com/sagernet/asc-go v0.0.0-20260914163356-9e3d45a797c1
	github.com/sagernet/bbolt v0.0.0-20260915102804-500ee1e84832
	github.com/sagernet/cors v1.2.1
	github.com/sagernet/cronet-go v0.0.1-143.0.7499.109-2.0.20261224172335-e01869dd56bf
	github.com/sagernet/cronet-go/all v0.0.0-20261224153222-7ea82bd9ec8c
	github.com/sagernet/fswatch v0.1.3-0.20261206004412-0f3da2cc8c36
	github.com/sagernet/gliderssh v0.3.4-0.20261220033922-3c435f70482b
	github.com/sagernet/netlink v0.0.0-20261125120807-b006b90aa077
	github.com/sagernet/nftables v0.3.0-mod.4.0.20261114074246-0b310c3e010b
	github.com/sagernet/quic-go v0.61.0-sing-box-mod.16
	github.com/sagernet/sing v0.9.7-0.20261221041315-4600cb2a55be
	github.com/sagernet/sing-anytls v0.0.0-20260928104022-580984e4d8cb
	github.com/sagernet/sing-cloudflared v0.1.4-0.20261215151234-52a3a5dde868
	github.com/sagernet/sing-ikev2 v0.0.0-20261217042009-10b5bf01520b
	github.com/sagernet/sing-mux v0.3.10-0.20261130041448-9cdc0254e52b
	github.com/sagernet/sing-openconnect v0.1.1-0.20261217090410-af1e0fb9e9c7
	github.com/sagernet/sing-openvpn v0.1.1-0.20261217042010-ab47cee6201b
	github.com/sagernet/sing-quic v0.7.2-0.20261109110824-5253224b67cf
	github.com/sagernet/sing-shadowsocks v0.2.9-0.20261213145502-4f499931b16e
	github.com/sagernet/sing-shadowsocks2 v0.2.2-0.20261130040933-46f0d2cda3d6
	github.com/sagernet/sing-shadowtls v0.2.2-0.20261130041900-48a23e99c5db
	github.com/sagernet/sing-snell v0.0.0-20261222102955-6be4ed9421fb
	github.com/sagernet/sing-sstp v0.0.0-20261222094048-e0309992b8c5
	github.com/sagernet/sing-tun v0.9.7-0.20261217041505-f007fa411c3f
	github.com/sagernet/sing-usbip v0.0.0-20261220060220-7b255b498dca
	github.com/sagernet/sing-vmess v0.2.9-0.20261215040148-b26a184b5b73
	github.com/sagernet/smux v1.5.50-sing-box-mod.1
	github.com/sagernet/tailscale v1.106.3-sing-box-1.15-mod.1
	github.com/sagernet/wireguard-go v0.0.8-0.20261126003404-5825d8004736
	github.com/sagernet/ws v0.0.0-20231204124109-acfe8907c854
	github.com/spf13/cobra v1.10.2
	github.com/stretchr/testify v1.12.1
	github.com/tailscale/go-winio v0.0.0-20231025203758-c4f33415bf55
	github.com/vishvananda/netns v0.0.5
	go.uber.org/zap v1.27.1
	go4.org/mem v0.0.0-20240501181205-ae6ca9944745
	go4.org/netipx v0.0.0-20260823151212-3075585bcbeb
	golang.org/x/crypto v0.59.0
	golang.org/x/exp v0.0.0-20261124000051-d6646c509b6d
	golang.org/x/mod v0.43.0
	golang.org/x/net v0.63.0
	golang.org/x/sync v0.25.0
	golang.org/x/sys v0.50.0
	golang.org/x/term v0.48.0
	golang.org/x/text v0.44.0
	golang.zx2c4.com/wireguard/wgctrl v0.0.0-20241231184526-a9ab2273dd10
	golang.zx2c4.com/wireguard/windows v1.0.1
	google.golang.org/grpc v1.85.0
	google.golang.org/protobuf v1.36.12
	gopkg.in/yaml.v3 v3.0.1
	howett.net/plist v1.0.1
	lukechampine.com/blake3 v1.3.0
)

require (
	filippo.io/bigmod v0.1.0 // indirect
	filippo.io/edwards25519 v1.2.0 // indirect
	filippo.io/hpke v0.4.0 // indirect
	github.com/RyuaNerin/go-krypto v1.3.0 // indirect
	github.com/ajg/form v1.5.1 // indirect
	github.com/akutz/memconn v0.1.0 // indirect
	github.com/alexbrainman/sspi v0.0.0-20250919150558-7d374ff0d59e // indirect
	github.com/anchore/go-lzo v0.1.0 // indirect
	github.com/andybalholm/brotli v1.2.7 // indirect
	github.com/anmitsu/go-shlex v0.0.0-20200514113438-38f4b401e2be // indirect
	github.com/axiomhq/hyperloglog v0.2.6 // indirect
	github.com/cenkalti/backoff/v4 v4.3.0 // indirect
	github.com/clipperhouse/uax29/v2 v2.2.0 // indirect
	github.com/coreos/go-iptables v0.8.0 // indirect
	github.com/coreos/go-oidc/v3 v3.17.0 // indirect
	github.com/database64128/netx-go v0.1.1 // indirect
	github.com/dgrijalva/jwt-go/v4 v4.0.0-preview1 // indirect
	github.com/dgryski/go-camellia v0.0.0-20191119043421-69a8a13fb23d // indirect
	github.com/dgryski/go-metro v0.0.0-20250106013310-edb8663e5e33 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/florianl/go-nfqueue/v2 v2.1.0 // indirect
	github.com/fsnotify/fsnotify v1.10.1 // indirect
	github.com/fxamacker/cbor/v2 v2.9.3 // indirect
	github.com/gaissmai/bart v0.29.0 // indirect
	github.com/go-jose/go-jose/v4 v4.1.6 // indirect
	github.com/go-json-experiment/json v0.0.0-20260820222146-c27c302e5fc3 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/go4org/hashtriemap v0.0.0-20260925222741-44e5305f85d9 // indirect
	github.com/gobwas/httphead v0.1.0 // indirect
	github.com/gobwas/pool v0.2.1 // indirect
	github.com/golang/groupcache v0.0.0-20241129210726-2c02b8208cf8 // indirect
	github.com/google/btree v1.1.3 // indirect
	github.com/google/certificate-transparency-go v1.3.2 // indirect
	github.com/google/go-cmp v0.7.0 // indirect
	github.com/google/go-querystring v1.1.0 // indirect
	github.com/google/gopacket v1.1.19 // indirect
	github.com/google/nftables v0.3.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/hashicorp/yamux v0.1.2 // indirect
	github.com/hdevalence/ed25519consensus v0.2.0 // indirect
	github.com/huin/goupnp v1.3.0 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/jackpal/go-nat-pmp v1.0.2 // indirect
	github.com/kamstrup/intmap v0.5.2 // indirect
	github.com/klauspost/compress v1.20.2 // indirect
	github.com/koron/go-ssdp v0.0.4 // indirect
	github.com/kr/fs v0.1.0 // indirect
	github.com/libp2p/go-nat v1.0.1-0.20250821073202-01afc089f138 // indirect
	github.com/libp2p/go-netroute v0.2.1 // indirect
	github.com/mdlayher/socket v0.7.0 // indirect
	github.com/mitchellh/go-ps v1.0.0 // indirect
	github.com/pierrec/lz4/v4 v4.1.26 // indirect
	github.com/pion/dtls/v3 v3.1.5 // indirect
	github.com/pion/logging v0.2.4 // indirect
	github.com/pion/transport/v4 v4.0.2 // indirect
	github.com/pires/go-proxyproto v0.15.0 // indirect
	github.com/quic-go/qpack v0.6.0 // indirect
	github.com/safchain/ethtool v0.7.0 // indirect
	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20261224152329-5cb02380d61d // indirect
	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20261224152329-5cb02380d61d // indirect
	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20261224152329-5cb02380d61d // indirect
	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20261224152329-5cb02380d61d // indirect
	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20261224152329-5cb02380d61d // indirect
	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20261210181843-05d39c3f300a // indirect
	github.com/sagernet/gvisor v0.0.0-20260727.0-sing-box-mod.1 // indirect
	github.com/sagernet/sing-ffi v0.1.0-beta.7 // indirect
	github.com/smallstep/pkcs7 v0.1.1 // indirect
	github.com/spf13/pflag v1.0.10 // indirect
	github.com/tailscale/certstore v0.1.1-0.20260409135935-3638fb84b77d // indirect
	github.com/tailscale/hujson v0.0.0-20260727124030-b80ff77dac4f // indirect
	github.com/tailscale/netlink v1.1.1-0.20240822203006-4d49adab4de7 // indirect
	github.com/tailscale/peercred v0.0.0-20250107143737-35a0c7bd7edc // indirect
	github.com/tailscale/web-client-prebuilt v0.0.0-20260917222731-e0ed2d0d0fea // indirect
	github.com/tidwall/gjson v1.18.0 // indirect
	github.com/tidwall/match v1.1.1 // indirect
	github.com/tidwall/pretty v1.2.1 // indirect
	github.com/tidwall/sjson v1.2.5 // indirect
	github.com/tinylib/msgp v1.6.5 // indirect
	github.com/tjfoc/gmsm v1.4.1 // indirect
	github.com/u-root/uio v0.0.0-20240224005618-d2acac8f3701 // indirect
	github.com/x448/float16 v0.8.4 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	github.com/zeebo/blake3 v0.2.4 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	go.uber.org/zap/exp v0.3.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/oauth2 v0.38.0 // indirect
	golang.org/x/time v0.16.0 // indirect
	golang.org/x/tools v0.53.0 // indirect
	golang.zx2c4.com/wintun v0.0.0-20230126152724-0fa3db229ce2 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260817212433-ac3dfec99bb1 // indirect
	zombiezen.com/go/capnproto2 v2.18.2+incompatible // indirect
)

tool github.com/sagernet/sing-ffi/cmd/sing-ffi

// Adds WriteOwnedBuffer for cached first-payload ownership handoff and keeps the local
// byteformats overflow rejection on top of the synced sing base.
//
// This pin also carries the bufio splice fix: a Pipe2 setup failure used to return
// handed=true, which made CopyWithCounters skip the userspace fallback and leave a session
// that moved zero bytes looking like a stall. The commit is
// fix(bufio): a Pipe2 setup failure must fall back, not claim the stream, and the branch
// also carries the Linux runtime proof for unix.Splice() that runs in this fork's
// linux-splice-proof workflow.
//
// The 2026-11-21 pin (7246d06) makes badoption.Regexp point at ONE canonical compiled
// expression per pattern through a weak-reference cache, instead of BEING the compiled
// object. Build() returns the same shallow copy the standard library's Regexp.Copy
// returns, so a caller's Longest cannot change another holder's matching.
replace github.com/sagernet/sing => github.com/Piggy-Cat-bit-shadow/sing v0.9.7-0.20261229122412-e51548d08f7a

// Adds async read/write buffer pinning (correctness: the native side retains the pointer
// until its completion callback) and the EarlyCopyBufferGrowth capability the upload copy
// loop asks for. Both are additive; no existing API changed.
// The cronet-go pin is 31 modules, not one: the repository publishes `all` and each
// `lib/<os>_<arch>` as its own module, and a replace directive rewrites one module path. A
// replace for the root alone left the fork's bindings and its native archives out of the
// build entirely - the Go code was the fork's and the .a files were upstream's, a pairing
// that was never built or tested anywhere, and on linux/amd64 upstream's archive does not
// even link. Every path the repository publishes is therefore pinned here.
//
// This pin is the NaiveProxy v154.0.8037.49-5 sync: Chromium stays 154.0.8037.49, the eight
// compromised eMudhra SPKI hashes, the QUIC receive-window limits with dynamic scaling, and
// the Linux DNS bridge fix (a reply on the anonymous AF_UNIX socketpair went to a nil
// address and was dropped, so the engine fell back to the system resolver and dialled a
// public address on the proxy port). The root and the 29 natives resolve to b9f445dd, the
// Go 1.27.4 publish commit that replaces the `-l:libcronet.a` cgo flag Go 1.27 rejects with
// an explicit archive path; that commit rebuilds no native archive, so the bytes recorded in
// release/cronet-provenance.txt are the same ones 362e63b carried. `all` resolves to the
// same publish commit, which regenerates the aggregate module and the lib requires. The
// fork's `go` branch is the publish line these pins name.
replace github.com/sagernet/cronet-go => github.com/Piggy-Cat-bit-shadow/cronet-go v0.0.1-143.0.7499.109-2.0.20261226232802-c04c832660c6

replace github.com/sagernet/cronet-go/all => github.com/Piggy-Cat-bit-shadow/cronet-go/all v0.0.0-20261226232802-c04c832660c6

replace github.com/sagernet/cronet-go/lib/android_386 => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/android_386 v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/android_amd64 => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/android_amd64 v0.0.0-20261224152329-5cb02380d61d

replace github.com/sagernet/cronet-go/lib/android_arm => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/android_arm v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/android_arm64 => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/android_arm64 v0.0.0-20261224152329-5cb02380d61d

replace github.com/sagernet/cronet-go/lib/darwin_amd64 => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/darwin_amd64 v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/darwin_arm64 => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/darwin_arm64 v0.0.0-20261224152329-5cb02380d61d

replace github.com/sagernet/cronet-go/lib/ios_amd64_simulator => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/ios_amd64_simulator v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/ios_arm64 => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/ios_arm64 v0.0.0-20261224152329-5cb02380d61d

replace github.com/sagernet/cronet-go/lib/ios_arm64_simulator => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/ios_arm64_simulator v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/linux_386 => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/linux_386 v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/linux_386_musl => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/linux_386_musl v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/linux_amd64 => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/linux_amd64 v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/linux_amd64_musl => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/linux_amd64_musl v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/linux_arm => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/linux_arm v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/linux_arm64 => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/linux_arm64 v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/linux_arm64_musl => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/linux_arm64_musl v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/linux_arm_musl => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/linux_arm_musl v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/linux_loong64 => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/linux_loong64 v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/linux_loong64_musl => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/linux_loong64_musl v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/linux_mips64le => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/linux_mips64le v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/linux_mipsle => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/linux_mipsle v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/linux_mipsle_musl => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/linux_mipsle_musl v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/linux_riscv64 => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/linux_riscv64 v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/linux_riscv64_musl => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/linux_riscv64_musl v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/tvos_amd64_simulator => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/tvos_arm64 => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/tvos_arm64 v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/tvos_arm64_simulator => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261202054604-956013155a1e

replace github.com/sagernet/cronet-go/lib/windows_amd64 => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/windows_amd64 v0.0.0-20261224152329-5cb02380d61d

replace github.com/sagernet/cronet-go/lib/windows_arm64 => github.com/Piggy-Cat-bit-shadow/cronet-go/lib/windows_arm64 v0.0.0-20261202054604-956013155a1e

// Adds the ownership-transferring DATAGRAM API (SendDatagramOwned, SendDatagramsOwned and
// datagramQueue.AddBatch) used by the MASQUE zero-copy outbound path, plus the
// InitialPacketSizeCeiling that is applied AFTER the ChromeParrot fingerprint override, so a
// path proven to carry 1232 bytes is not asked to carry Chrome's 1250 (and PMTUD cannot grow
// past it).
//
// The release line is now based on v0.61.0-sing-box-mod.12: EMSGSIZE from a connected socket
// read is recoverable, the Chrome ClientHello carries trust_anchors, and application-limited
// is decided after every send attempt instead of ending on any sent packet.
//
// This is the `jiejie-masque-mod9` branch, the Sagernet module line sing-quic and sing-box
// actually build. It is pinned by SHA; the repository default remains `jiejie-masque-stable`,
// which is the separate github.com/metacubex/quic-go v0.62 line used by independent MASQUE
// projects (connect-ip-go, jiejie-masque-unified). The two lines have different module paths
// and a second, incompatible owned-DATAGRAM API; they must not be merged. The release line is
// the only one that can satisfy this `github.com/sagernet/quic-go` require.
//
// The 2026-11-14 pin (a99a3c4) adds the exported SetDesiredBufferSizes(syscall.RawConn) that
// sing-quic calls for a socket hidden behind an obfuscation wrapper. It checks SO_TYPE first, so
// the TCP socket under a UDP-over-TCP detour is never sized as a datagram socket, and it keeps
// the library's SO_RCVBUFFORCE/SO_SNDBUFFORCE fallback instead of a hardcoded size.
replace github.com/sagernet/quic-go => github.com/Piggy-Cat-bit-shadow/quic-go v0.61.1-0.20261230161125-b1bb5e8fee66

// Carries InitialPacketSizeCeiling through qtls.QUICOptions and ApplyQUICOptions, and the
// owned-DATAGRAM send path for Hysteria2 and TUIC.
//
// Default branch now contains upstream main at 7e0a5869 (EMSGSIZE in the hysteria2 port
// hopping receive loop) plus the three packet-ceiling/owned-datagram commits that sing-box
// already pinned. The default branch also resolves quic-go to the fork release line, so it
// builds and tests on its own; sing-box keeps its own replace, which wins for this build.
//
// The 2026-11-14 pin (08c6abd) sizes the socket at the entry points that hand a conn to quic-go
// (withSyscallConn, CreatePacketTransport, ListenWithOptions, ListenEarlyWithOptions) through
// that helper, which covers the obfuscated hysteria/hysteria2 clients and the realm punch conn;
// the per-hop calls of the port-hopping conn stay because a HopConn exposes no Upstream().
//
// The 2026-11-21 pins split the receive windows: 4464211 lets QUICOptions state the advertised
// initial window and the local auto-tuning ceiling separately, while StreamReceiveWindow /
// ConnectionReceiveWindow keep their "one value for both" meaning and still win when set; 6c2f947
// adds the real-loopback matrix that proves 1/10/40 streams still deliver byte-exact payloads under
// the lowered grant with immediate, throttled and paused readers.
replace github.com/sagernet/sing-quic => github.com/Piggy-Cat-bit-shadow/sing-quic v0.7.2-0.20261228120850-60f87a76104b

// The system stack's TCP accept loop used to die permanently on one unexpected listener error:
// the listener is bound to the stack's own address and its port is what every new SYN is rewritten
// onto, so once the loop exited the stack kept rewriting connections onto a dead port, the OS
// answered RST, and all new TCP failed until the tunnel was rebuilt while UDP/QUIC kept working.
// Upstream dev still returns bare on that error (checked 2026-10-08), so the fix is carried here.
//
// Current pin (2026-11-14): dev @ 59d246f. It carries the auto-redirect fusion - mark ownership
// through a masked nftables compare/store and the nfqueue verdict, the Android POSTROUTING
// connmark, the nftables capability probe with a bounded iptables fallback, strict route skipping
// the disabled family instead of rejecting it, the pre-4.10 uid-range check, the aborted-flow
// expiry and the nftables flush retry - described in docs/audits/upstream-smart-integration-
// 20261114.md. The branch narrative below records the earlier fix/listenconfig-ipv6-only-selfheal
// pin; those fixes are part of dev now and the narrative is kept as history.
//
// Fork: github.com/Piggy-Cat-bit-shadow/sing-tun (a fork of SagerNet/sing-tun)
//   base:   9ffa5391a2adc292182ffbeac089e795b1a3190d  (= the version this replaces, i.e. the
//           revision upstream's "Batch loopback hairpin writes in go stack" pins; the hairpin
//           batching in stack_go_engine.go, the platformIO.flush() lifecycle in
//           stack_go_io_darwin.go and the arena change are carried intact)
//   branch: fix/listenconfig-ipv6-only-selfheal @ d092c6459f4d9150e0082fdc397c65d89a8bf717
//           (based on sync/go-stack-plus-040-and-race-9ffa539 @ 2980fca, which carries both fixes
//           below; that base's own tip differs from the previous pin by documentation only)
//   change: stack_system.go (040: classify the accept error, re-bind on an unexpected failure,
//           bounded backoff, never resurrect the listener after Close) and stack_go.go (make the Go
//           stack's Start/Close a published handshake under the existing s.access lock: Close owns
//           the started state and snapshots the resources under the lock, Start refuses once closed,
//           a duplicate Start is a no-op), plus their regression tests.
//           NEW in d092c64: stack_system.go records the re-bind configuration ONCE, before either
//           family is bound. It used to be recorded inside the IPv4 branch only, so an IPv6-only
//           stack had nothing to re-bind with, recoverListener returned "no listen configuration
//           recorded for tcp6", and the accept loop exited PERMANENTLY - every new IPv6 TCP
//           connection rewritten onto a dead port while UDP and QUIC kept working. The two fields
//           that were assigned and never read (listenNetwork4/6, listenAddress4/6) are removed.
//           Regression test: stack_system_listenconfig_test.go, which drives the PRODUCTION re-bind
//           path with no test seam. The four existing accept-loop tests all inject
//           system.recreateListener, so they never evaluated the listenConfig == nil branch - which
//           is exactly why the defect survived them.
//   prior:  sync/go-stack-plus-040-and-race @ 8dde9c8cbe27c8fa2be94fe68de10a05396b0379
//           (based on 7539c985; that base is no longer used, the fixes were re-applied to 9ffa5391)
//   remove: when upstream makes acceptLoop recover on its own, records the bind configuration for
//           every family rather than one, and makes the Go stack's Start/Close a published
//           handshake. verify-upstream-assumptions.sh checks the pin really is this fork and probes
//           upstream on every run.
// The fixes are cherry-picked onto the new upstream revision rather than merged, because the old
// base (7539c985) is an upstream revision upstream has since rewritten out of `dev`; carrying the fix
// on a dead base would ship a stack revision nobody else has tested. Both still apply cleanly to
// 9ffa5391 with no conflicts, which is also the evidence that upstream has adopted neither: every
// upstream branch still ends the accept loop on any error, and no upstream branch records a re-bind
// configuration for the IPv6-only case (re-checked 2026-10-15). The fix remains the only thing
// standing between an unexpected accept failure and a permanently dead TCP path while UDP/QUIC keep
// working, between a stop landing on a starting stack and a reported data race (a nil-engine panic on
// the unpinned revision), and between an IPv6-only stack and a TCP path that can never self-heal.
// See docs/fork/lx-stability-audit-phase1.md (040) and FORK.md in the fork.
// AmneziaWG 3.1: the AWG graft plus this repository's packet-injection API, published as a
// fork (tag v0.8.0-awg.4, branch awg3-inject). The fork keeps the upstream module path, so the
// import sites and the source lock stay one truth; AWG01-AWG04 record what was grafted and how it
// was verified. v0.8.0-awg.3/.4 also carry device.NewPeerConfig.PresharedKey and
// device.Peer.SetPresharedKey, which the pinned sagernet/tailscale wgengine/wgcfg requires; without
// them the Android/Mobile libbox build does not compile.
//
// The 2026-11-14 pin (957715c) adds upstream's double-response guard in ConsumeMessageResponse and
// the IPv6 payload-length widening in the receive path, plus the virtio header clear in the GRO
// table; the AWG classification, padding and rebind paths are untouched.
replace github.com/sagernet/wireguard-go => github.com/Piggy-Cat-bit-shadow/wireguard-go v0.8.0-awg.4.0.20261220201525-20c14314dacf

// 2026-11-28 memory-allocation round (branch mem-alloc-2026-11-28/sing-tun, pinned below):
// two allocations that never came back down. (1) ForwardStage.table is a Go map, and a Go map
// never returns its bucket array when entries are deleted, so a burst of short flows that reached
// flowTableCapacity (16384) left the stage holding those buckets for the life of the process; a
// table that had drained to 1024 entries still held 2,704,448 B of live heap. sweep now rebuilds
// the map once it is down to a quarter of the high-water it reached, re-inserting the live
// pointers under the lock sweep already holds. flowTableCapacity itself is deliberately
// unchanged: the peak is not the defect, the retention after the peak is. (2) NativeTun allocated
// its batch machinery in New, but the DEFAULT Darwin stack is the Go stack, which drives the tun
// through its own kqueue + recvmsg_x loop and never calls BatchRead/BatchWrite; those four arrays
// are now built on first use (33,280 B at the NE MTU of 4064). The system and mixed stacks still
// call them, so the machinery stays - only the eager allocation goes.
replace github.com/sagernet/sing-tun => github.com/Piggy-Cat-bit-shadow/sing-tun v0.9.7-0.20261229125027-43645edd2cf3

// Fork: github.com/Piggy-Cat-bit-shadow/sing-usbip (a fork of SagerNet/sing-usbip)
replace github.com/sagernet/sing-usbip => github.com/Piggy-Cat-bit-shadow/sing-usbip v0.0.0-20261229113928-45cf17b55ae5

// gVisor is RETIRED, and this is deliberately a comment rather than a replace directive.
//
// LX 048 was real: the pinned gVisor dereferences the TCP endpoint's handshake after checking only
// the endpoint state, and the handshake is cleared before the endpoint leaves the connecting state,
// so a late segment could hit a nil handshake inside gVisor's own goroutine - an unrecoverable
// process crash. The dependency fork below was the correct response WHILE gVisor shipped.
//
// gVisor no longer ships: the Android UI stopped depending on "stack": "mixed"/"gvisor" and the Go
// TUN stack replaced that code path, so no shipped variant compiles with_gvisor any more. The
// exposure is gone, so the replacement is gone with it.
//
// Retired fork, preserved for the record (NOT deleted on the remote):
//   github.com/Piggy-Cat-bit-shadow/gvisor
//   base:   e9989ea3436fa7e226f61a2bcd64f38fb42b23d4  (= tag v0.0.0-20260727.0-sing-box-mod.1)
//   branch: fix/tcp-handshake-nil-guard @ 0ef874d4b88c6c0bd09924e6d18142b8d2f81475
//
// `github.com/sagernet/gvisor` therefore stays in the module graph only as a transitive
// requirement of sing-tun, which still contains with_gvisor-tagged packages; it must remain
// `// indirect` and must never be imported by this module again. The hard invariant lives in
// cmd/internal/build_libbox/tag_policy_test.go (TestGVisorIsRetiredFromTheModuleGraph) and
// scripts/ci/verify-upstream-assumptions.sh.
//
// See docs/fork/lx-stability-audit-phase1.md (048) and docs/fork/upstream-sync-2026-10.md.

replace github.com/metacubex/utls => github.com/Piggy-Cat-bit-shadow/utls v1.8.8-0.20261220160810-c6684e030883

replace github.com/sagernet/sing-anytls => github.com/Piggy-Cat-bit-shadow/sing-anytls v0.0.0-20261226183345-73917437d02b

// The 2026-11-21 pin (44aaf95) adds a per-session unread-payload byte counter that covers
// recvChan, recvBuf, recvQueue and unreadBuf, releases it only as Read consumes bytes, and returns
// it on every drop, duplicate, close and late-delivery path; and a byte quota that pauses the
// EXCLUSIVE stream underlay's reader instead of allocating more. Library default stays disabled;
// common/receivebudget is what turns it on, per Box.
replace github.com/enfein/mieru/v3 => github.com/Piggy-Cat-bit-shadow/mieru/v3 v3.39.1-0.20261220203228-834596bf16f7

replace github.com/sagernet/sing-vmess => github.com/Piggy-Cat-bit-shadow/sing-vmess v0.2.9-0.20261227094559-6a8cac5c40b9

replace github.com/sagernet/sing-shadowsocks => github.com/Piggy-Cat-bit-shadow/sing-shadowsocks v0.2.9-0.20261227094313-ad597980a2ee

replace github.com/sagernet/sing-shadowsocks2 => github.com/Piggy-Cat-bit-shadow/sing-shadowsocks2 v0.0.0-20261228121025-526e5ea332fa

replace github.com/sagernet/sing-mux => github.com/Piggy-Cat-bit-shadow/sing-mux v0.3.10-0.20261228123115-f1652b9a6e77

replace github.com/sagernet/sing-ikev2 => github.com/Piggy-Cat-bit-shadow/sing-ikev2 v0.0.0-20261228155048-5bd8e02afba1

replace github.com/sagernet/tailscale => github.com/Piggy-Cat-bit-shadow/tailscale v1.106.3-sing-box-1.15-mod.1.0.20261227071001-8b84cd1404c8

replace github.com/sagernet/sing-openconnect => github.com/Piggy-Cat-bit-shadow/sing-openconnect v0.1.1-0.20261228125357-e9d7982ee7ab

replace github.com/sagernet/sing-cloudflared => github.com/Piggy-Cat-bit-shadow/sing-cloudflared v0.1.4-0.20261229162152-5e5d4e97223e

// 2026-12-30 M-15 unread-close relay fix: owner fork of the real golang.org/x/net
// v0.63.0 tag (e573c118f8a9), candidate b6668d91e6c3 on the reviewed
// v171/m15-xnet-v063-flowcredit branch. The owner fork keeps the upstream module
// path; this controlled pin is identical to the published branch tip.
replace golang.org/x/net => github.com/Piggy-Cat-bit-shadow/net v0.63.1-0.20261229162311-b6668d91e6c3
