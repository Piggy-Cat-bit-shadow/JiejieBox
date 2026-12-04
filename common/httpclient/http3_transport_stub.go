//go:build !with_quic

package httpclient

import (
	"time"

	"github.com/sagernet/sing-box/common/quicpolicy"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	N "github.com/sagernet/sing/common/network"
)

func newHTTP3FallbackTransport(
	rawDialer N.Dialer,
	baseTLSConfig tls.Config,
	h2Fallback innerTransport,
	options option.QUICOptions,
	windows quicpolicy.ReceiveWindows,
	hasWindows bool,
	fallbackDelay time.Duration,
	admission creationAdmission,
) (innerTransport, error) {
	return nil, E.New("HTTP/3 requires building with the with_quic tag")
}

func newHTTP3Transport(
	rawDialer N.Dialer,
	baseTLSConfig tls.Config,
	options option.QUICOptions,
	windows quicpolicy.ReceiveWindows,
	hasWindows bool,
	admission creationAdmission,
) (innerTransport, error) {
	return nil, E.New("HTTP/3 requires building with the with_quic tag")
}
