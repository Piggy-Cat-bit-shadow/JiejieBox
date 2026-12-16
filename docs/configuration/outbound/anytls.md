---
icon: material/new-box
---

!!! question "Since sing-box 1.12.0"

### Structure

```json
{
  "type": "anytls",
  "tag": "anytls-out",

  "server": "127.0.0.1",
  "server_port": 1080,
  "password": "8JCsPssfgS8tiRwiMlhARg==",
  "idle_session_check_interval": "30s",
  "idle_session_timeout": "30s",
  "min_idle_session": 5,
  "client_metadata": "",
  "tls": {},

  ... // Dial Fields
}
```

### Fields

#### server

==Required==

The server address.

#### server_port

==Required==

The server port.

#### password

==Required==

The AnyTLS password.

#### idle_session_check_interval

Interval checking for idle sessions. Default: 30s.

#### idle_session_timeout

In the check, close sessions that have been idle for longer than this. Default: 30s.

#### min_idle_session

In the check, at least the first `n` idle sessions are kept open. Default value: `n`=0

#### client_metadata

!!! question "Since sing-box 1.13.16"

Check [AnyTLS client metadata](/manual/misc/anytls-client-metadata/).

#### tls

==Required==

TLS configuration, see [TLS](/configuration/shared/tls/#outbound).

### TCP half-close

Peers negotiate half-close support through the session settings. When both peers support the extension,
`CloseWrite` ends the sending direction and leaves the response readable. The first `FIN` closes one
direction. A repeated `FIN` signals that the stream is fully closed.

If the peer does not advertise support, `CloseWrite` closes the entire stream. Applications that finish
sending before reading a response need compatible peers at both ends.

### Dial Fields

See [Dial Fields](/configuration/shared/dial/) for details.
