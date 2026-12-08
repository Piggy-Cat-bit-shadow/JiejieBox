---
icon: material/new-box
---

!!! question "Since sing-box 1.12.0"

# Fake IP

### Structure

```json
{
  "dns": {
    "servers": [
      {
        "type": "fakeip",
        "tag": "",

        "inet4_range": "198.18.0.0/15",
        "inet6_range": "fc00::/18"
      }
    ]
  }
}
```

### Fields

#### inet4_range

IPv4 address range for FakeIP.

#### inet6_address

IPv6 address range for FakeIP.

#### exhaustion

What the pool does when every address it may issue is already issued and a new name arrives.

| Value | Behaviour |
| --- | --- |
| `wrap` (default) | Advance past the last address and rebind the oldest one. |
| `refuse` | Fail the query instead of rebinding an address a client may still hold. |

`wrap` is the shipped default because a released client must keep resolving. It is not harmless at
small pool sizes: `Lookup` answers with the newest domain for a rebound address, so a client still
holding the old answer is routed to a different host with no error anywhere. `refuse` fails that one
query instead, and leaves every live mapping untouched. The cross-generation path already refuses in
the same situation; this field extends the choice to exhaustion within one generation and is
recommended when the configured range is small.
