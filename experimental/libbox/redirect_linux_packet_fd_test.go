//go:build linux

package libbox

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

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

type packetRedirectHandler struct {
	*legacyRedirectHandler
	fd int32
}

func (h *packetRedirectHandler) RedirectPacketFileDescriptor() (int32, error) {
	return h.fd, nil
}

var _ AutoRedirectPacketHandler = (*packetRedirectHandler)(nil)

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
