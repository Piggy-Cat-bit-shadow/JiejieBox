//go:build linux

package libbox

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

var _ func([]byte, AutoRedirectHandler) (AutoRedirectSession, error) = NewAutoRedirectService
var _ func([]byte, AutoRedirectHandlerWithPacket) (AutoRedirectSession, error) = NewAutoRedirectServiceWithPacket

// legacyRedirectHandler implements only the original AutoRedirectHandler.
type legacyRedirectHandler struct{}

func (*legacyRedirectHandler) JudgeFlowFileDescriptor() (int32, error) { return 0, os.ErrInvalid }
func (*legacyRedirectHandler) RedirectListenerFileDescriptor() (int32, error) {
	return 0, os.ErrInvalid
}
func (*legacyRedirectHandler) RouteAddressSetFileDescriptor() (int32, error) {
	return 0, os.ErrInvalid
}
func (*legacyRedirectHandler) WriteLog(int32, string) {}

var _ AutoRedirectHandler = (*legacyRedirectHandler)(nil)
var _ AutoRedirectHandlerWithPacket = (*autoRedirectHandlerWrapper)(nil)

type packetRedirectHandler struct {
	*legacyRedirectHandler
	fd int32
}

func (h *packetRedirectHandler) RedirectPacketFileDescriptor() (int32, error) {
	return h.fd, nil
}

var _ AutoRedirectPacketHandler = (*packetRedirectHandler)(nil)
var _ AutoRedirectHandlerWithPacket = (*packetRedirectHandler)(nil)

func TestLegacyAutoRedirectHandlerLacksOptionalPacketCapability(t *testing.T) {
	require.Nil(t, autoRedirectPacketCallback(&legacyRedirectHandler{}),
		"the original handler interface must still be accepted without the packet capability")
}

func TestOptionalAutoRedirectPacketProvider(t *testing.T) {
	callback := autoRedirectPacketCallback(&packetRedirectHandler{
		legacyRedirectHandler: &legacyRedirectHandler{},
		fd:                    42,
	})
	require.NotNil(t, callback)
	fd, err := callback()
	require.NoError(t, err)
	require.Equal(t, 42, fd)
}

func TestAutoRedirectHandlerWrapperPacketDescriptorGuard(t *testing.T) {
	wrapper := &autoRedirectHandlerWrapper{}
	var fd int32
	var err error
	require.NotPanics(t, func() {
		fd, err = wrapper.RedirectPacketFileDescriptor()
	})
	require.ErrorIs(t, err, os.ErrInvalid)
	require.Zero(t, fd)

	wrapper.packetFileDescriptor = func() (int, error) { return 77, nil }
	fd, err = wrapper.RedirectPacketFileDescriptor()
	require.NoError(t, err)
	require.Equal(t, int32(77), fd)
}

type stubAutoRedirectSession struct{}

func (stubAutoRedirectSession) Close() error                 { return nil }
func (stubAutoRedirectSession) UpdateRouteAddressSet() error { return nil }

// legacyAutoRedirectPlatform implements only the original PlatformInterface
// CreateAutoRedirect method. Embedding the interface keeps the other methods out
// of this test fixture; only CreateAutoRedirect is called.
type legacyAutoRedirectPlatform struct {
	PlatformInterface
	calls int
}

func (p *legacyAutoRedirectPlatform) CreateAutoRedirect([]byte, AutoRedirectHandler) (AutoRedirectSession, error) {
	p.calls++
	return stubAutoRedirectSession{}, nil
}

// packetAutoRedirectPlatform implements the optional typed platform contract and
// records the FD returned by the complete handler callback.
type packetAutoRedirectPlatform struct {
	PlatformInterface
	legacyCalls int
	packetCalls int
	packetFD    int32
	packetErr   error
}

func (p *packetAutoRedirectPlatform) CreateAutoRedirect([]byte, AutoRedirectHandler) (AutoRedirectSession, error) {
	p.legacyCalls++
	return stubAutoRedirectSession{}, nil
}

func (p *packetAutoRedirectPlatform) CreateAutoRedirectWithPacket(_ []byte, handler AutoRedirectHandlerWithPacket) (AutoRedirectSession, error) {
	p.packetCalls++
	p.packetFD, p.packetErr = handler.RedirectPacketFileDescriptor()
	return stubAutoRedirectSession{}, nil
}

func TestLegacyAutoRedirectPlatformStillReceivesHandlerWithoutPanic(t *testing.T) {
	platform := &legacyAutoRedirectPlatform{}
	wrapper := &platformInterfaceWrapper{iif: platform}
	handler := &autoRedirectHandlerWrapper{}
	session, err := wrapper.createAutoRedirectPlatformSession(nil, handler)
	require.NoError(t, err)
	require.NotNil(t, session)
	require.Equal(t, 1, platform.calls)
	require.Nil(t, autoRedirectPacketCallback(&legacyRedirectHandler{}))
}

func TestOptionalPlatformReceivesPacketFDAndLegacyPathIsSkipped(t *testing.T) {
	legacy := &legacyAutoRedirectPlatform{}
	platform := &packetAutoRedirectPlatform{}
	wrapper := &platformInterfaceWrapper{iif: legacy}
	wrapper.setAutoRedirectPacketHandler(platform)
	handler := &autoRedirectHandlerWrapper{
		packetFileDescriptor: func() (int, error) { return 42, nil },
	}
	session, err := wrapper.createAutoRedirectPlatformSession(nil, handler)
	require.NoError(t, err)
	require.NotNil(t, session)
	require.Equal(t, 1, platform.packetCalls)
	require.Zero(t, platform.legacyCalls)
	require.Zero(t, legacy.calls)
	require.Equal(t, int32(42), platform.packetFD)
	require.NoError(t, platform.packetErr)

	wrapper.setAutoRedirectPacketHandler(nil)
	session, err = wrapper.createAutoRedirectPlatformSession(nil, handler)
	require.NoError(t, err)
	require.NotNil(t, session)
	require.Equal(t, 1, legacy.calls)
}

func TestNewAutoRedirectServiceWithPacketNilHandler(t *testing.T) {
	var session AutoRedirectSession
	var err error
	require.NotPanics(t, func() {
		session, err = NewAutoRedirectServiceWithPacket(nil, nil)
	})
	require.Nil(t, session)
	require.Error(t, err)
	require.Contains(t, err.Error(), "auto-redirect packet handler is nil")
}

func TestNewAutoRedirectServiceWithPacketDecodeErrorMatchesLegacy(t *testing.T) {
	handler := &packetRedirectHandler{legacyRedirectHandler: &legacyRedirectHandler{}, fd: 42}
	legacySession, legacyErr := NewAutoRedirectService([]byte("{"), &legacyRedirectHandler{})
	packetSession, packetErr := NewAutoRedirectServiceWithPacket([]byte("{"), handler)
	require.Nil(t, legacySession)
	require.Nil(t, packetSession)
	require.Error(t, legacyErr)
	require.Error(t, packetErr)
	require.Equal(t, legacyErr.Error(), packetErr.Error())
	require.Contains(t, packetErr.Error(), "decode auto-redirect options")
}

func TestNewAutoRedirectServiceWithPacketAcceptsComposedHandler(t *testing.T) {
	handler := &packetRedirectHandler{legacyRedirectHandler: &legacyRedirectHandler{}, fd: 42}
	legacySession, legacyErr := NewAutoRedirectService([]byte("{}"), handler)
	packetSession, packetErr := NewAutoRedirectServiceWithPacket([]byte("{}"), handler)
	require.Nil(t, legacySession)
	require.Nil(t, packetSession)
	require.ErrorIs(t, legacyErr, os.ErrInvalid)
	require.ErrorIs(t, packetErr, os.ErrInvalid)
	require.Equal(t, legacyErr.Error(), packetErr.Error())
	callback := autoRedirectPacketCallback(handler)
	require.NotNil(t, callback)
	fd, err := callback()
	require.NoError(t, err)
	require.Equal(t, 42, fd)
}
