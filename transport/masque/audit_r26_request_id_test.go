package masque

import (
	"context"
	"io"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
)

func auditR26RequestCapsule(ids ...uint64) []byte {
	addresses := make([]AssignedAddress, 0, len(ids))
	for _, id := range ids {
		addresses = append(addresses, AssignedAddress{
			RequestID: id,
			Prefix:    netip.MustParsePrefix("192.0.2.1/32"),
		})
	}
	capsule := newAddressCapsule(capsuleTypeAddressRequest, addresses)
	payload := append([]byte(nil), capsule.Bytes()...)
	capsule.Release()
	return payload
}

func auditR26RunRequestCapsules(t *testing.T, payload []byte) (error, *countingSessionHandler) {
	t.Helper()
	handler := &countingSessionHandler{}
	current := newSession(context.Background(), newBurstStream(payload, false), handler,
		func() int { return PacketHeadroom })
	return current.run(), handler
}

// TestAuditR26AddressRequestRejectsReusedIDs enforces RFC 9484 section 4.7.2:
// each request from one endpoint carries a different identifier and Request IDs
// MUST NOT be reused. A duplicate within one capsule or across capsules is
// malformed input and must abort before the handler sees the duplicate batch.
func TestAuditR26AddressRequestRejectsReusedIDs(t *testing.T) {
	t.Run("duplicate within one capsule", func(t *testing.T) {
		err, handler := auditR26RunRequestCapsules(t, auditR26RequestCapsule(7, 7))
		require.Error(t, err)
		require.ErrorContains(t, err, "reused request ID 7")
		require.Zero(t, handler.addressRequest.Load(),
			"a malformed capsule with any duplicate must not be partially applied")
	})
	t.Run("reused across ADDRESS_REQUEST capsules", func(t *testing.T) {
		payload := append(auditR26RequestCapsule(7), auditR26RequestCapsule(7)...)
		err, handler := auditR26RunRequestCapsules(t, payload)
		require.Error(t, err)
		require.ErrorContains(t, err, "reused request ID 7")
		require.Equal(t, int64(1), handler.addressRequest.Load(),
			"the first valid request is delivered once; the duplicate capsule must not reach the handler")
	})
	t.Run("distinct IDs remain valid for the whole request stream", func(t *testing.T) {
		payload := append(auditR26RequestCapsule(7), auditR26RequestCapsule(8)...)
		err, handler := auditR26RunRequestCapsules(t, payload)
		require.ErrorIs(t, err, io.EOF, "the finite stream ends normally after both valid capsules")
		require.Equal(t, int64(2), handler.addressRequest.Load())
	})
	t.Run("same request ID with different capsule framing", func(t *testing.T) {
		first := newAddressCapsule(capsuleTypeAddressRequest, []AssignedAddress{{
			RequestID: 1, Prefix: netip.MustParsePrefix("192.0.2.1/32"),
		}})
		second := newAddressCapsule(capsuleTypeAddressRequest, []AssignedAddress{{
			RequestID: 1, Prefix: netip.MustParsePrefix("192.0.2.1/32"),
		}})
		combined := append(append([]byte(nil), first.Bytes()...), second.Bytes()...)
		first.Release()
		second.Release()
		err, handler := auditR26RunRequestCapsules(t, combined)
		require.Error(t, err)
		require.ErrorContains(t, err, "reused request ID 1")
		require.Equal(t, int64(1), handler.addressRequest.Load())
	})
}
