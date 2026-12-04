//go:build with_tailscale

package tailscale

import (
	"net"
	"testing"

	"github.com/sagernet/tailscale/net/netmon"
)

// TestTheReleasedBindingLeavesTheBackingArray pins the second half of the ownership question:
// unregister truncates the slice, but `kept` shares the original array, so the released binding
// stays reachable through that tail slot unless it is cleared. A live manager captured by the
// getter closure would then outlive its cleanup, which is exactly what the review measured.
func TestTheReleasedBindingLeavesTheBackingArray(t *testing.T) {
	newGetter := func(name string) func() ([]netmon.Interface, error) {
		return func() ([]netmon.Interface, error) {
			return []netmon.Interface{{
				Interface: &net.Interface{Name: name, Index: 4902},
			}}, nil
		}
	}
	first := registerPlatformInterfaceGetter(newGetter("slot-test-first"))
	second := registerPlatformInterfaceGetter(newGetter("slot-test-second"))
	if len(processInterfaceBindings.bindings) != 2 {
		t.Fatalf("expected two live bindings, got %d", len(processInterfaceBindings.bindings))
	}
	backing := processInterfaceBindings.bindings[:cap(processInterfaceBindings.bindings)]

	if err := first.unregister(); err != nil {
		t.Fatalf("unregister: %v", err)
	}
	if len(processInterfaceBindings.bindings) != 1 || processInterfaceBindings.bindings[0] != second {
		t.Fatalf("the wrong binding survived unregister")
	}
	for index := len(processInterfaceBindings.bindings); index < len(backing); index++ {
		if backing[index] == first {
			t.Fatalf("slot %d still points at the released binding; the getter closure keeps its manager alive", index)
		}
	}
	if err := second.unregister(); err != nil {
		t.Fatalf("unregister second: %v", err)
	}
	if len(processInterfaceBindings.bindings) != 0 {
		t.Fatalf("expected an empty registry, got %d", len(processInterfaceBindings.bindings))
	}
	// The last unregister leaves `kept` empty; without clearing, the array still holds it.
	for index, slot := range backing {
		if slot != nil {
			t.Fatalf("slot %d still holds a released binding after the registry emptied", index)
		}
	}
}
