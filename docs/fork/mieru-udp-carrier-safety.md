# Mieru UDP carrier safety contract

Status: **default-safe isolation is implemented; a replacement safe UDP protocol is not complete.**

The legacy Mieru UDP carrier reuses one AEAD key and nonce for the metadata and payload of a packet. That exposes the payload keystream and makes the one-time authenticator key reusable. Until a replacement protocol is designed and accepted, the UDP carrier is disabled by default. The validated TCP carrier remains available.

## Default behavior

- `transport` defaults to `tcp`. TCP carries TCP connections and UDP associations (through UoT) without using the Mieru UDP carrier.
- The Mieru UDP carrier is disabled by default on both outbound and inbound.
- For an outbound, `transport: "udp"`, `transport: "both"`, and an enabled fallback whose primary or backup transport uses UDP are rejected while the client config is built, before any socket or SDK runtime is created.
- For an inbound, `transport: "udp"` and `transport: "both"` are rejected while the server config is built, before any listener is created.
- At the SDK layer, the validated entrypoints are `apis/client`, `apis/server`, and `protocol.Mux`: a new `protocol.Mux` does not create or accept packet underlays and does not start a UDP listener unless the SDK's explicit opt-in is set. A mixed SDK endpoint list continues to use TCP only; a UDP-only endpoint reports a disabled error.
- These guards also apply to an active client select/fallback path, an input added to a running server, and configuration rebuilt after an interface or configuration reload. A reloaded or newly created default object cannot reach the old UDP path.

If UDP is requested without the opt-in, configuration fails with an error that names `allow_insecure_legacy_udp`. The default TCP configuration needs no new field.

## Scope boundary: low-level constructors

The default-disable guarantee covers the product configuration (`protocol/mieru`) and the SDK product entrypoints (`apis/client`, `apis/server`, and `protocol.Mux`).

`pkg/protocol` also exports low-level underlay constructors, notably `NewPacketUnderlay`. It is an implementation building block called by `Mux` (which applies the gate above); its own comment says it is only used by the proxy client. It is not an SDK client API, is not documented or tested as a supported product entrypoint, and has no direct consumer in this repository. **If called directly it bypasses the Mux opt-in and creates a UDP socket that uses the legacy shared-nonce packet path.** Do not use it for default-safe UDP and do not treat direct calls as covered by this guarantee. A supported embedding must use `apis/client` / `apis/server` or `protocol.Mux` with the documented opt-in; a future cleanup should make this raw constructor unexported or require an explicit opt-in parameter in a new SDK revision.

## Explicit insecure legacy opt-in

For transitional compatibility only, set `allow_insecure_legacy_udp: true` on the relevant Mieru **outbound and inbound**:

```json
{
  "outbounds": [
    {
      "type": "mieru",
      "tag": "mieru-out",
      "server": "example.com",
      "server_port": 8964,
      "username": "alice",
      "password": "password",
      "transport": "tcp",
      "allow_insecure_legacy_udp": true,
      "fallback": {
        "enabled": true,
        "transport": "udp",
        "server_port": 8964
      }
    }
  ]
}
```

The corresponding inbound also needs `"allow_insecure_legacy_udp": true` when it listens on UDP (`transport: "udp"` or `"both"`). The primary and backup still must use different single transports, and fallback cannot be combined with `transport: "both"` or `handshake_mode: "no_wait"`.

**Enabling the opt-in re-enables the legacy Mieru UDP carrier, which still has the known cryptographic risk.** It is not a safe UDP protocol and is not recommended for sensitive traffic. Use it only to communicate with an unupgraded peer during migration. Setting the field logs a warning. If peers have not both negotiated the SDK's in-progress payload-nonce handling, the old shared-nonce path remains in use.

At the SDK layer the same explicit opt-in is `AllowInsecureLegacyPacketNonce` on `apis/client.ClientConfig` or `apis/server.ServerConfig`, or `Mux.SetAllowInsecureLegacyPacketNonce(true)` for a protocol-level caller. Its default is `false`.

## Scope and compatibility

- **Done:** default-disable isolation for active client dial, server UDP acceptance, automatic fallback and configuration/endpoint reload.
- **Not done:** a new safe UDP protocol. The legacy protocol's cryptographic defect is not repaired by this default; it is kept out of the default path. Do not describe the default as "UDP is safe" or as a fixed UDP protocol.
- TCP remains compatible and is the supported default. The wire format and the TCP behavior are unchanged.
- `allow_insecure_legacy_udp` is a kernel configuration field. The generated `docs/schema.json` includes it for both the outbound and inbound Mieru option objects. The option comments in [`option/mieru.go`](../../option/mieru.go) describe the same contract.

See [`SUPPORTED-PROTOCOLS.md`](../SUPPORTED-PROTOCOLS.md), [`FORK-CONFIGURATION.md`](../FORK-CONFIGURATION.md), and [`mieru-integration.md`](mieru-integration.md) for the configuration and integration context.
