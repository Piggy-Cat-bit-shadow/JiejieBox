package tun

import "github.com/sagernet/sing-box/adapter"

// TUNMemoryOwner exposes the current concrete owner to the oomkiller's optional discovery.
// The owner itself remains valid only while this Inbound is open and its stack is running.
// The small adapter-owned handle carries the permit/revoke/one-shot rules; this method only gates
// discovery on Inbound lifecycle so a closed stack cannot be offered as a new candidate.
func (t *Inbound) TUNMemoryOwner() adapter.TUNMemoryOwner {
	if t == nil || t.closed.Load() {
		return nil
	}
	owner := t.tunMemoryOwner.Load()
	if owner == nil {
		return nil
	}
	return owner
}

var _ adapter.TUNMemoryOwnerProvider = (*Inbound)(nil)
