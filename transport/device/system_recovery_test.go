package device

import (
	"context"
	"net"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

func TestSystemDeviceDefersNameAndDialerUntilStart(t *testing.T) {
	instance := newSystemDevice(Options{
		Context:    context.Background(),
		Logger:     log.NewNOPFactory().Logger(),
		NamePrefix: "oc",
		MTU:        1500,
		Configuration: Configuration{
			Address: []netip.Prefix{netip.MustParsePrefix("10.0.0.1/24")},
		},
	})
	require.Empty(t, instance.options.Name, "OpenTun chooses the automatic interface name at Start")
	require.Nil(t, instance.dialer, "the interface dialer is created only after the interface exists")
	require.Empty(t, instance.interfaceName)
	require.Nil(t, instance.device)

	err := instance.UpdateConfiguration(Configuration{
		MTU:     1400,
		Address: []netip.Prefix{netip.MustParsePrefix("10.0.0.2/24")},
	})
	require.NoError(t, err)
	require.EqualValues(t, 1400, instance.options.MTU)
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.0.0.2/24")}, instance.options.Configuration.Address)
	inet4, _ := instance.PortAddresses()
	require.Equal(t, netip.MustParseAddr("10.0.0.2"), inet4)
}

func TestSystemDeviceRetriesStartWhenInterfaceNameWasRetained(t *testing.T) {
	// The final recovery rule: once an interface name has been established, a configuration
	// update with no live device retries the TUN start, including while a reconfiguration is
	// flagged. closed makes the retry fail fast without touching the host TUN.
	instance := &systemDevice{
		options: Options{
			Logger: log.NewNOPFactory().Logger(),
			MTU:    1500,
			Configuration: Configuration{
				Address: []netip.Prefix{netip.MustParsePrefix("10.0.0.1/24")},
			},
		},
		interfaceName: "oc0",
		reconfiguring: true,
		closed:        true,
	}
	err := instance.UpdateConfiguration(Configuration{
		MTU:     1500,
		Address: []netip.Prefix{netip.MustParsePrefix("10.0.0.2/24")},
	})
	require.ErrorIs(t, err, net.ErrClosed)
	require.Equal(t, "oc0", instance.interfaceName, "a failed restart keeps the previous interface name")
	require.Nil(t, instance.device)
}

func TestSystemDeviceDropsWritesWhileReconfiguring(t *testing.T) {
	instance := &systemDevice{
		options: Options{
			Logger: log.NewNOPFactory().Logger(),
			MTU:    1500,
		},
		reconfiguring: true,
	}
	packet := buf.NewSize(20)
	require.NoError(t, instance.WriteInboundBuffers([]*buf.Buffer{packet}))
	require.NoError(t, instance.WaitWriteInboundBuffers([]*buf.Buffer{packet}))
	require.NoError(t, instance.writePacket([]byte{0x45}))

	destination := M.Socksaddr{Addr: netip.MustParseAddr("192.0.2.1")}
	_, err := instance.DialContext(context.Background(), "tcp", destination)
	require.ErrorContains(t, err, "system device is not ready")
	_, err = instance.ListenPacket(context.Background(), destination)
	require.ErrorContains(t, err, "system device is not ready")
	_, err = instance.DialContext(context.Background(), "tcp", M.Socksaddr{Fqdn: "example.com"})
	require.ErrorContains(t, err, "invalid non-IP destination")

	instance.reconfiguring = false
	require.ErrorContains(t, instance.WriteInboundBuffers([]*buf.Buffer{packet}), "system device is not ready")
	require.ErrorContains(t, instance.writePacket([]byte{0x45}), "system device is not ready")
}

func TestSystemDeviceReconfigurationClosesWaitsAndKeepsNameOnRestartFailure(t *testing.T) {
	oldAddresses := []netip.Prefix{netip.MustParsePrefix("10.0.0.1/24")}
	newAddresses := []netip.Prefix{netip.MustParsePrefix("10.0.0.2/24")}
	fakeTun := newSystemReadFakeTun(nil)
	readLoopDone := make(chan struct{})
	close(readLoopDone)
	instance := &systemDevice{
		options: Options{
			Logger: log.NewNOPFactory().Logger(),
			MTU:    1500,
			Configuration: Configuration{
				Address: oldAddresses,
			},
		},
		device:        fakeTun,
		readLoopDone:  readLoopDone,
		interfaceName: "oc0",
		closed:        true,
	}
	// A same-MTU address change is the in-place path now (sing-tun 1f4fbb5): the device receives
	// UpdateOptions and is NOT closed or restarted.
	err := instance.UpdateConfiguration(Configuration{
		MTU:     1500,
		Address: newAddresses,
	})
	require.NoError(t, err)
	require.Equal(t, 1, fakeTun.updateCalls, "an address change must go through UpdateOptions")
	require.Equal(t, newAddresses, fakeTun.lastUpdateOptions.Inet4Address)
	require.Same(t, fakeTun, instance.device)
	require.Equal(t, "oc0", instance.interfaceName)
	// An MTU change still takes the restart path: the previous TUN is closed first, and a failed
	// start keeps the previous name while reporting the failure.
	err = instance.UpdateConfiguration(Configuration{
		MTU:     1400,
		Address: newAddresses,
	})
	require.ErrorIs(t, err, net.ErrClosed, "the failed restart is reported to the caller")
	select {
	case <-fakeTun.release:
	default:
		t.Fatal("the previous TUN must be closed before the new one is started")
	}
	require.Nil(t, instance.device)
	require.False(t, instance.reconfiguring)
	require.Equal(t, "oc0", instance.interfaceName)
	require.Equal(t, newAddresses, instance.options.Configuration.Address)
}
