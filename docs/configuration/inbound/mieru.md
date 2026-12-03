---
icon: material/new-box
---

### Structure

```json
{
  "type": "mieru",
  "tag": "mieru-in",

  "listen": "::",
  "listen_port": 8964,
  "listen_port_ranges": ["8965-8999"],
  "transport": "both",
  "users": [
    {
      "name": "alice",
      "password": "password"
    }
  ],
  "mtu": 1400,
  "traffic_pattern": "",
  "user_hint_is_mandatory": false,
  "tcp_idle_timeout": "30m"
}
```

### Fields

#### listen

Listen address. Default: `127.0.0.1`.

#### listen_port

The primary port to listen on. Either this or `listen_port_ranges` must be set.

#### listen_port_ranges

Additional ports or ranges to listen on, for example `["8965-8999"]`.

Each entry is expanded by the Mieru SDK; every port gets one socket per
selected transport. A port that fails to bind fails the whole inbound at
startup instead of leaving a partially listening server.

#### transport

The underlay protocol: `tcp`, `udp`, or `both`. Default: `tcp`.

The value is case-insensitive: the official downstream integration's `TCP` and
`UDP` spellings are accepted as well as the lowercase forms.

`both` serves both protocols on every configured port from one inbound. This is
equivalent to running two inbounds with the same ports (one `tcp`, one `udp`),
and both forms are supported.

#### users

==Required==

The user list. Each entry has a `name` and exactly one of `password` or
`hashed_password`.

`hashed_password` is the 64-character hexadecimal SHA-256 form stored by
`mita`, which allows migrating an existing server configuration without
putting the plaintext back on disk.

Duplicate user names and empty credentials are rejected at startup.

#### mtu

The L2 payload size used by Mieru's UDP transport. Valid range: `1280` to
`1500`. Default: the SDK default (1280).

#### traffic_pattern

The base64-encoded traffic pattern produced by `mieru export traffic-pattern`
or `mita describe config`. When set, it must be the pattern the clients use.

#### user_hint_is_mandatory

Require every client to present a user-name hint matching a configured user
before a session is authenticated. Default: `false`.

#### tcp_idle_timeout

A Go duration string (`600s`, `15m`, `1h30m`) after which the server closes a
TCP connection to a client when no bytes have been read or written in either
direction for that long. Every session sharing the connection is closed with
it; the UDP transport is unaffected.

Minimum: `1m`. A shorter value, or a string that is not a Go duration, fails the
inbound at startup with an error naming `tcp_idle_timeout`.

Default: empty, which disables the timeout. The SDK then keeps an idle underlay
open until the client closes it or the process exits, so a server carrying many
short sessions holds their sessions and buffers for as long as the connection
lives.

This is the Mieru SDK's own session-manager setting, not a sing-box idle policy:
the SDK owns the teardown. The value is validated when the inbound configuration
is built (the SDK rejects anything below one minute), so a typo is reported
against this field instead of surfacing later as a session that never expires.

### Notes

Mieru has no TLS layer: the protocol's own encryption and traffic pattern are
the transport. Do not put a TLS inbound in front of it and expect official
clients to interoperate.

The inbound honours the full listen options (`bind_interface`, `routing_mark`,
`reuse_addr`, `netns`, TCP keepalive / fast open / multipath, UDP fragment):
Mieru's sockets are created through sing-box's listener factories, not by the
SDK's default `net.ListenConfig`.
