package device

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

var errInjectedSystemUpdateFailure = errors.New("injected system device UpdateOptions failure")

type systemUpdateFailureFakeTun struct {
	updateCalls int
	closeCalls  int
	failNext    bool
	lastOptions tun.Options
}

func (f *systemUpdateFailureFakeTun) Read([]byte) (int, error)    { return 0, io.EOF }
func (f *systemUpdateFailureFakeTun) Write(p []byte) (int, error) { return len(p), nil }
func (f *systemUpdateFailureFakeTun) Name() (string, error)       { return "oc0", nil }
func (f *systemUpdateFailureFakeTun) Start() error                { return nil }
func (f *systemUpdateFailureFakeTun) Close() error {
	f.closeCalls++
	return nil
}

func (f *systemUpdateFailureFakeTun) UpdateOptions(options tun.Options) error {
	f.updateCalls++
	if f.failNext {
		f.failNext = false
		return errInjectedSystemUpdateFailure
	}
	f.lastOptions = options
	return nil
}

// TestSystemDeviceUpdateOptionsFailureKeepsDeviceAndRetries pins the main-device half of the
// transaction: sing-tun's UpdateOptions restores the old address/route/rule state on error, so the
// owner must not call stopLocked and discard the live device. The cached configuration must be
// restored so a same-value retry recomputes the same update instead of believing it is unchanged.
func TestSystemDeviceUpdateOptionsFailureKeepsDeviceAndRetries(t *testing.T) {
	oldConfiguration := Configuration{
		MTU:     1500,
		Address: []netip.Prefix{netip.MustParsePrefix("10.0.0.1/24")},
	}
	newConfiguration := Configuration{
		MTU:     1500,
		Address: []netip.Prefix{netip.MustParsePrefix("10.0.0.2/24")},
	}
	fakeTun := &systemUpdateFailureFakeTun{failNext: true}
	readLoopDone := make(chan struct{})
	close(readLoopDone)
	instance := &systemDevice{
		options: Options{
			Context:       context.Background(),
			Logger:        log.NewNOPFactory().Logger(),
			MTU:           1500,
			Configuration: oldConfiguration,
		},
		device:        fakeTun,
		readLoopDone:  readLoopDone,
		interfaceName: "oc0",
		inet4Address:  oldConfiguration.Address[0].Addr(),
	}

	err := instance.UpdateConfiguration(newConfiguration)
	require.ErrorIs(t, err, errInjectedSystemUpdateFailure)
	require.Equal(t, 1, fakeTun.updateCalls)
	require.Zero(t, fakeTun.closeCalls, "a failed in-place update must not close the live device")
	require.Same(t, fakeTun, instance.device)
	require.Equal(t, oldConfiguration.Address, instance.options.Configuration.Address,
		"the cached address must be restored after a failed update")
	require.EqualValues(t, 1500, instance.options.MTU)
	require.Equal(t, oldConfiguration.Address[0].Addr(), instance.inet4Address)

	err = instance.UpdateConfiguration(newConfiguration)
	require.NoError(t, err, "the same-value retry must replay UpdateOptions")
	require.Equal(t, 2, fakeTun.updateCalls)
	require.Zero(t, fakeTun.closeCalls)
	require.Same(t, fakeTun, instance.device)
	require.Equal(t, newConfiguration.Address, instance.options.Configuration.Address)
	require.Equal(t, newConfiguration.Address[0].Addr(), instance.inet4Address)
	require.Equal(t, newConfiguration.Address, []netip.Prefix{fakeTun.lastOptions.Inet4Address[0]})
}
