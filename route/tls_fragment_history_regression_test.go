package route

import (
	"context"
	"net"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

type reviewFragmentDialer struct {
	N.Dialer
	connection net.Conn
}

func (d reviewFragmentDialer) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return d.connection, nil
}
func TestReviewFragmentSetupFailureClearsURLTestHistory(t *testing.T) {
	inbound, inboundPeer := net.Pipe()
	remote, remotePeer := net.Pipe()
	defer inbound.Close()
	defer inboundPeer.Close()
	defer remote.Close()
	defer remotePeer.Close()
	storage := urltest.NewHistoryStorage()
	storage.StoreURLTestHistory("used", &adapter.URLTestHistory{Delay: 10})
	storage.StoreURLTestHistory("unused", &adapter.URLTestHistory{Delay: 20})
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	manager.SetURLTestHistory(storage)
	var handshakeErr error
	manager.NewConnection(context.Background(), reviewFragmentDialer{connection: remote}, inbound, adapter.InboundContext{
		TLSFragment:   C.TLSFragmentDisorder,
		Destination:   M.ParseSocksaddr("example.test:443"),
		OutboundChain: []adapter.Outbound{&historyStubGroup{tag: "auto"}, &historyStubOutbound{tag: "used"}},
	}, func(err error) { handshakeErr = err })
	require.ErrorContains(t, handshakeErr, "TLS disorder requires a direct TCP connection")
	require.Nil(t, storage.LoadURLTestHistory("used"))
	require.NotNil(t, storage.LoadURLTestHistory("unused"))
}
