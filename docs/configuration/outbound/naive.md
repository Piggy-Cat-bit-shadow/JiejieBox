---
icon: material/new-box
---

!!! question "Since sing-box 1.13.0"

### Structure

```json
{
  "type": "naive",
  "tag": "naive-out",

  "server": "127.0.0.1",
  "server_port": 443,
  "username": "sekai",
  "password": "password",
  "insecure_concurrency": 0,
  "extra_headers": {},
  "stream_receive_window": "",
  "udp_over_tcp": false | {},
  "quic": false,
  "quic_fallback_to_h2": false,
  "quic_congestion_control": "",
  "quic_session_receive_window": "",
  "tls": {},

  ... // Dial Fields
}
```

!!! warning "Platform Support"

    NaiveProxy outbound is only available on Apple platforms, Android, Windows and certain Linux builds.

    **Official Release Build Variants:**

    | Build Variant | Platforms | Description |
    |---------------|-----------|-------------|
    | (no suffix) | Linux amd64/arm64 | purego build, `libcronet.so` included |
    | `-glibc` | Linux 386/amd64/arm/arm64/mipsle/mips64le/riscv64/loong64 | CGO build, dynamically linked with glibc, requires glibc >= 2.31 (loong64: >= 2.36) |
    | `-musl` | Linux 386/amd64/arm/arm64/mipsle/riscv64/loong64 | CGO build, statically linked with musl |
    | (no suffix) | Windows amd64/arm64 | purego build, `libcronet.dll` included |

    For Linux, choose the glibc or musl variant based on your distribution's libc type.

    **Runtime Requirements:**

    - **Linux purego**: `libcronet.so` must be in the same directory as the sing-box binary or in system library path
    - **Windows**: `libcronet.dll` must be in the same directory as `sing-box.exe` or in a directory listed in `PATH`

    For self-built binaries, see [Build from source](/installation/build-from-source/#with_naive_outbound).

### Fields

#### server

==Required==

The server address.

#### server_port

==Required==

The server port.

#### username

Authentication username.

#### password

Authentication password.

#### insecure_concurrency

Number of concurrent tunnel connections. Multiple connections make the tunneling easier to detect through traffic analysis, which defeats the purpose of NaiveProxy's design to resist traffic analysis.

#### insecure_concurrency_single_engine

Makes `insecure_concurrency` share a single Cronet engine instead of starting one per tunnel connection.

Each engine is a complete Chromium network stack with its own thread pool, socket pools, caches and DNS layer, so
`insecure_concurrency: 4` on macOS otherwise starts four of them. With this option the client keeps one engine and
still opens N independent HTTP/2 sessions, using a per-pool `-network-isolation-key` header - the mechanism the iOS
build already relies on.

It is opt-in because it changes which Chromium code path carries the traffic, not only how much memory it uses.
Compare both shapes before making it the default; see [engineering notes](../../ENGINEERING-NOTES.md) for the A/B
boundary and why the macOS default is unchanged.

#### extra_headers

Extra headers to send in HTTP requests.

#### stream_receive_window

The flow control window.

When `quic` is enabled, it sets the initial QUIC stream receive window, and `6 MB` is used by default.

Otherwise, it sets the HTTP/2 session receive window, the stream receive window is set to half of it, and `4 MB` is used by default on iOS, `128 MB` on other platforms.

#### udp_over_tcp

UDP over TCP protocol settings.

See [UDP Over TCP](/configuration/shared/udp-over-tcp/) for details.

#### quic

Use QUIC instead of HTTP/2.

#### quic_fallback_to_h2

!!! question "Since sing-box 1.13.0"

Retry a failed QUIC CONNECT once over HTTP/2. Default: `false`.

Only the transport is retried: the request is opened again with HTTP/2 and the
original credentials, before any application data is handed to the failed
connection. A CONNECT that the proxy actually answered — `407`, any other status
— is **not** retried, and neither is a caller cancellation; those say nothing
about whether QUIC works.

After one transport failure the client uses HTTP/2 directly for 30 seconds
instead of paying the failed QUIC attempt on every new connection, and a network
change clears that memory.

Requires `quic: true`, since without a QUIC attempt there is nothing to fall back
from.

!!! note ""

    This is an availability option, not a speed option. It does not choose
    "whichever is faster": `quic: true` still means "try QUIC first", and the
    reference client has no such behaviour at all.

#### quic_congestion_control

QUIC congestion control algorithm.

| Algorithm | Description |
|-----------|-------------|
| `bbr` | BBR |
| `bbr2` | BBRv2 |
| `cubic` | CUBIC |
| `reno` | New Reno |

`cubic` is used by default (the default of Chromium, which NaiveProxy is based on). BBR is **not** the default; set `"quic_congestion_control": "bbr"` explicitly on lossy paths.

#### quic_session_receive_window

!!! note ""

    Only used when `quic` is enabled.

The initial QUIC session receive window.

`15 MB` is used by default.

#### tls

==Required==

TLS configuration, see [TLS](/configuration/shared/tls/#outbound).

Only `server_name`, `certificate`, `certificate_path` and `ech` are supported.

Self-signed certificates change traffic behavior significantly, which defeats the purpose of NaiveProxy's design to resist traffic analysis, and should not be used in production.

### Dial Fields

See [Dial Fields](/configuration/shared/dial/) for details.
