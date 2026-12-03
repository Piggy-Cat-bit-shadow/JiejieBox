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

### Known limitation

The AnyTLS protocol has no half-close: a `FIN` frame ends the whole stream. When the sending side of
a proxied connection finishes while the receiving side is still expected to deliver data - for
example a client that shuts down its write side and then waits for the response - the stream is
closed and the remaining response is lost. Fixing this needs a protocol-level half-close extension
in the AnyTLS library, and it works fully only when both peers implement it.

### Dial Fields

See [Dial Fields](/configuration/shared/dial/) for details.
