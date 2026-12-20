# MASQUE Client

!!! question "Since sing-box 1.15.0"

`masque-client` endpoint is an IP proxying over HTTP ([RFC 9484](https://datatracker.ietf.org/doc/html/rfc9484), CONNECT-IP) client.

## Structure

```json
{
  "type": "masque-client",
  "tag": "masque-client",

  "server": "127.0.0.1",
  "server_port": 443,
  "username": "",
  "password": "",
  "path": "",
  "headers": {},
  "version": 0,
  "disable_version_fallback": false,
  "tls": {},
  "advertise_routes": [],
  "system": false,
  "name": "",
  "mtu": 1280,
  "on_demand": false,

  ... // HTTP2 Fields / QUIC Fields
  ... // UDP NAT Fields
  ... // Dial Fields
}
```

!!! note ""

    You can ignore the JSON Array [] tag when the content is only one item

## Fields

### server

==Required==

The server address.

### server_port

==Required==

The server port.

### username

Basic authorization username.

### password

Basic authorization password.

### path

URI template path of the IP proxying resource, may contain the `target` and `ipproto` variables.

`/.well-known/masque/ip/{target}/{ipproto}/` is used by default.

### headers

Extra headers of HTTP request.

### version

HTTP version.

Available values: `1`, `2`, `3`.

`3` is used by default.

When `2`, [QUIC Fields](#quic-fields) are replaced by [HTTP2 Fields](#http2-fields).

### disable_version_fallback

Disable automatic fallback to lower HTTP version.

### tls

TLS configuration, see [TLS](/configuration/shared/tls/#outbound).

Required for HTTP/3.

### advertise_routes

List of IP prefixes to advertise to the server.

The server will route traffic for these prefixes into this endpoint only when its local `source_grants` configuration authorizes them for this authenticated user. An advertisement by itself grants neither routing nor source-address permission.

### system

Use system interface.

Requires privilege and cannot conflict with existing system interfaces.

If disabled, sing-box uses the internal network stack.

### name

Custom interface name for system interface.

An automatically generated `masque` interface name is used by default.

### mtu

Tunnel MTU.

`1280` will be used by default.

### on_demand

Allow the endpoint to be disconnected when necessary.

## Server-assigned DNS and PREF64

A `masque-client` endpoint accepts the draft-06 `DNS_ASSIGN` and `PREF64` response capsules.

Names claimed by a `DNS_ASSIGN` configuration are resolved through the resolver the server
advertised, inside the tunnel. A claimed name whose resolver is not usable fails instead of falling
back to the host resolver.

DoH from an assignment is carried by one of two shapes, chosen by the advertised `alpn` and the
current tunnel:

- **Same-connection DoH** when the server advertises `h3` and the tunnel itself is HTTP/3 for the
  same origin. The request is coalesced onto the tunnel's connection (draft-06 §3.5).
- **HTTP/2 through the tunnel** when the server advertises `h2` and a resolver address is covered
  by the advertised routes for TCP. The request is an ordinary HTTPS connection to that address
  inside the tunnel, verified against the assignment's authentication domain name.

The same-connection shape is preferred and the HTTP/2 shape is used when the tunnel falls back from
HTTP/3 to HTTP/2 or when the DoH origin differs from the tunnel's origin. The remaining cases fail
closed and are never resolved by another resolver: an advertisement that names neither `h3` nor
`h2` (for example DoT or DoQ only), an `h2` advertisement with no address or no TCP route, and a
same-connection advertisement on a non-HTTP/3 tunnel with no address.

`PREF64` prefixes are **recorded only**. The endpoint exposes the prefix state for diagnostics and
API consumers but performs no DNS64/NAT64 synthesis: `A` answers are not translated into `AAAA`, and
no address is synthesized from the prefix. A network that requires NAT64 must have the translation
done by its DNS resolver, not by this endpoint.

## HTTP2 Fields

When `version` is `2`.

See [HTTP2 Fields](/configuration/shared/http2/) for details.

## QUIC Fields

When `version` is `3` (default).

See [QUIC Fields](/configuration/shared/quic/) for details.

## UDP NAT Fields

See [UDP NAT Fields](/configuration/shared/udp-nat/) for details.

## Dial Fields

See [Dial Fields](/configuration/shared/dial/) for details.
