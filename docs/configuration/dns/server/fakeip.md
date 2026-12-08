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
| `refuse` (default) | Fail the query instead of rebinding an address a client may still hold. |
| `wrap` | Advance past the last address and rebind the oldest one. Every name keeps resolving, at the cost of routing a live client to the newest name for that address. |

The default is `refuse`, matching the semantics already chosen for a previous generation's addresses
and recorded in `docs/fork/debt-decisions-2026-12.md`: an exhausted pool must not hand out an address
a client may still hold. `wrap` is the explicit opt-out for deployments that must keep resolving every
name and accept that a live client may be routed to the newest name for a rebound address.
