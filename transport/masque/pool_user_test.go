package masque

import (
	"context"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
	"go4.org/netipx"
)

func newUserAddressPool(t *testing.T, address netip.Prefix, userPools map[string][]netip.Prefix) (*addressPool, *netipx.IPSet) {
	t.Helper()
	var builder netipx.IPSetBuilder
	for _, prefixes := range userPools {
		for _, prefix := range prefixes {
			builder.AddPrefix(prefix)
		}
	}
	reserved, err := builder.IPSet()
	require.NoError(t, err)
	pool, err := newAddressPool(address, userPools, reserved)
	require.NoError(t, err)
	return pool, reserved
}

func TestAddressPoolAssignsPerUserRangesAndSharesTheRest(t *testing.T) {
	serverPrefix := netip.MustParsePrefix("198.18.0.1/24")
	alicePrefix := netip.MustParsePrefix("198.18.0.64/26")
	pool, reserved := newUserAddressPool(t, serverPrefix, map[string][]netip.Prefix{
		"alice": {alicePrefix},
	})

	require.True(t, reserved.Contains(netip.MustParseAddr("198.18.0.64")))
	require.True(t, reserved.Contains(netip.MustParseAddr("198.18.0.127")))
	require.False(t, reserved.Contains(netip.MustParseAddr("198.18.0.63")))
	require.False(t, reserved.Contains(netip.MustParseAddr("198.18.0.128")))

	allocated := make(map[netip.Addr]struct{})
	for range 64 {
		address, ok := pool.allocate("alice")
		require.True(t, ok, "alice's pool must hand out all 64 reserved addresses")
		require.True(t, alicePrefix.Contains(address), "alice received %s outside her pool", address)
		_, duplicate := allocated[address]
		require.False(t, duplicate, "address %s was assigned twice", address)
		allocated[address] = struct{}{}
	}
	_, ok := pool.allocate("alice")
	require.False(t, ok, "alice must not spill into the shared pool after her pool is exhausted")

	for range 100 {
		address, ok := pool.allocate("bob")
		require.True(t, ok, "bob must be served from the shared pool")
		require.False(t, alicePrefix.Contains(address), "bob received alice's reserved address %s", address)
		require.False(t, reserved.Contains(address), "anonymous/shared allocation received reserved address %s", address)
		_, duplicate := allocated[address]
		require.False(t, duplicate, "shared address %s was assigned twice", address)
		allocated[address] = struct{}{}
	}
}

func TestAddressPoolRejectsUserPrefixWithoutUsableAddresses(t *testing.T) {
	serverPrefix := netip.MustParsePrefix("198.18.0.1/24")
	userPrefix := netip.MustParsePrefix("198.18.0.0/31")
	var builder netipx.IPSetBuilder
	builder.AddPrefix(userPrefix)
	reserved, err := builder.IPSet()
	require.NoError(t, err)
	_, err = newAddressPool(serverPrefix, map[string][]netip.Prefix{"alice": {userPrefix}}, reserved)
	require.Error(t, err)
}

func TestAddressPoolIgnoresOtherFamilyUserPrefixes(t *testing.T) {
	pool, reserved := newUserAddressPool(t,
		netip.MustParsePrefix("198.18.0.1/24"),
		map[string][]netip.Prefix{"alice": {netip.MustParsePrefix("2001:db8::/120")}},
	)
	require.False(t, reserved.Contains(netip.MustParseAddr("198.18.0.2")))
	address, ok := pool.allocate("alice")
	require.True(t, ok)
	require.True(t, address.Is4(), "an IPv6-only user pool must not remove IPv4 shared addresses")
}

type userPoolTestHandler struct{}

func (h *userPoolTestHandler) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	buf.ReleaseMulti(packetBuffers)
	return nil
}

func (h *userPoolTestHandler) FrontHeadroom() int {
	return 0
}

func (h *userPoolTestHandler) NewOutboundQueue(handler func(packetBuffers []*buf.Buffer)) *tun.OutboundQueue {
	return nil
}

var _ ServerHandler = (*userPoolTestHandler)(nil)

func TestServerReservesUserAddressPoolsFromSharedLookup(t *testing.T) {
	alicePrefix := netip.MustParsePrefix("198.18.0.64/26")
	server, err := NewServer(ServerOptions{
		Context: context.Background(),
		Logger:  logger.NOP(),
		Address: []netip.Prefix{netip.MustParsePrefix("198.18.0.1/24")},
		UserAddressPools: map[string][]netip.Prefix{
			"alice": {alicePrefix},
		},
		Handler: &userPoolTestHandler{},
	})
	require.NoError(t, err)

	reservedAddress := netip.MustParseAddr("198.18.0.70")
	require.True(t, server.isReserved(reservedAddress))
	require.False(t, server.Contains(reservedAddress), "a user's reserved address is not a route for other sessions")
	require.Nil(t, server.lookup(reservedAddress, 6), "lookup must not route a user's reserved address")

	require.Len(t, server.pools, 1)
	for range 64 {
		address, ok := server.pools[0].allocate("alice")
		require.True(t, ok)
		require.True(t, alicePrefix.Contains(address))
	}
	_, ok := server.pools[0].allocate("alice")
	require.False(t, ok)

	shared, ok := server.pools[0].allocate("bob")
	require.True(t, ok)
	require.False(t, alicePrefix.Contains(shared), "the shared pool must exclude reserved user ranges")
	require.False(t, server.Contains(shared), "unassigned shared addresses are not tunnel addresses")
}
