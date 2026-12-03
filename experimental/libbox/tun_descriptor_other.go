//go:build !darwin

package libbox

// isPacketFlowDescriptor is the non-Darwin answer. The handled-over socketpair transport is an
// Apple PacketFlow concept: other platforms hand over a real TUN descriptor, and a descriptor
// whose name cannot be queried is an error, not a bridge.
func isPacketFlowDescriptor(fd int32) bool {
	return false
}
