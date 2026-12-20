package hysteria2

import (
	"context"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// OPEN-26-01 source: a single Hysteria2 UDP session (one server sessionID)
// returns a different destination from ReadPacket for each datagram sent by the
// client over the same ListenPacket conn.
func TestOpen26Hysteria2SessionCarriesMultipleDatagramDestinations(t *testing.T) {
	handler := &echoUDPHandler{hysteriaCarrierHandler: &hysteriaCarrierHandler{}}
	port := startHysteriaUDPCarrierServer(t, handler)
	outbound := newHysteriaCarrierOutbound(t, port)
	firstDestination := M.ParseSocksaddr("first.open26.test:53")
	secondDestination := M.ParseSocksaddr("10.0.0.5:53")

	ctx, cancel := context.WithTimeout(context.Background(), hysteriaCarrierSettle)
	defer cancel()
	packetConn, err := outbound.ListenPacket(ctx, firstDestination)
	require.NoError(t, err)
	defer packetConn.Close()

	for _, datagram := range []struct {
		destination M.Socksaddr
		payload     string
	}{
		{destination: firstDestination, payload: "open26-first"},
		{destination: secondDestination, payload: "open26-second"},
	} {
		_, err = packetConn.WriteTo([]byte(datagram.payload), datagram.destination)
		require.NoError(t, err)
		require.NoError(t, packetConn.SetReadDeadline(time.Now().Add(5*time.Second)))
		reply := make([]byte, 64)
		count, _, readErr := packetConn.ReadFrom(reply)
		require.NoError(t, readErr)
		require.Equal(t, datagram.payload, string(reply[:count]))
	}
	require.Equal(t, []M.Socksaddr{firstDestination, secondDestination}, handler.destinationRecords(),
		"one server-side Hysteria2 UDP session must deliver each datagram with its own destination")
	require.Equal(t, []string{"open26-first", "open26-second"}, handler.records())
}
