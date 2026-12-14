package wireguard

import (
	"context"
	"io"
	"net"
	"net/netip"
	"os"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/kernelports"
	transportDevice "github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/wireguard-go/device"
	wgTun "github.com/sagernet/wireguard-go/tun"
)

var _ Device = (*systemDevice)(nil)

type systemDevice struct {
	options      DeviceOptions
	dialer       N.Dialer
	device       tun.Tun
	ports        atomic.Pointer[kernelports.Pool]
	batchDevice  tun.LinuxTUN
	readBuffers  [][]byte
	readSizes    []int
	events       chan wgTun.Event
	closeOnce    sync.Once
	inet4Address netip.Addr
	inet6Address netip.Addr
}

func newSystemDevice(options DeviceOptions) (*systemDevice, error) {
	inet4Address, inet6Address := deviceAddresses(options.Address)
	return &systemDevice{
		options:      options,
		events:       make(chan wgTun.Event, 1),
		inet4Address: inet4Address,
		inet6Address: inet6Address,
	}, nil
}

func (w *systemDevice) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	return w.dialer.DialContext(ctx, network, destination)
}

func (w *systemDevice) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return w.dialer.ListenPacket(ctx, destination)
}

func (w *systemDevice) Inet4Address() netip.Addr {
	return w.inet4Address
}

func (w *systemDevice) Inet6Address() netip.Addr {
	return w.inet6Address
}

func (w *systemDevice) SetDevice(device *device.Device, peers []*device.Peer) {
}

func (w *systemDevice) UpstreamPort() any {
	ports := w.ports.Load()
	if ports == nil {
		return nil
	}
	return ports
}

func (w *systemDevice) Start() error {
	networkManager := service.FromContext[adapter.NetworkManager](w.options.Context)
	tunOptions := tun.Options{
		Name: w.options.Name,
		Inet4Address: common.Filter(w.options.Address, func(it netip.Prefix) bool {
			return it.Addr().Is4()
		}),
		Inet6Address: common.Filter(w.options.Address, func(it netip.Prefix) bool {
			return it.Addr().Is6()
		}),
		MTU:            w.options.MTU,
		GSO:            true,
		InterfaceScope: true,
		DNSMode:        tun.DNSModeDisabled,
		Inet4RouteAddress: common.Filter(w.options.AllowedAddress, func(it netip.Prefix) bool {
			return it.Addr().Is4()
		}),
		Inet6RouteAddress: common.Filter(w.options.AllowedAddress, func(it netip.Prefix) bool { return it.Addr().Is6() }),
		InterfaceMonitor:  networkManager.InterfaceMonitor(),
		InterfaceFinder:   networkManager.InterfaceFinder(),
		Logger:            w.options.Logger,
	}
	// works with Linux, macOS with IFSCOPE routes, not tested on Windows
	if runtime.GOOS == "darwin" {
		tunOptions.AutoRoute = true
	}
	tunInterface, err := transportDevice.OpenTun(&tunOptions, "wg", "")
	if err != nil {
		return err
	}
	err = tunInterface.Start()
	if err != nil {
		tunInterface.Close()
		return err
	}
	w.options.Name = tunOptions.Name
	w.dialer = w.options.CreateDialer(tunOptions.Name)
	ports, err := kernelports.New()
	if err != nil {
		w.options.Logger.Warn(E.Cause(err, "reserve selector ports"))
	} else {
		w.ports.Store(ports)
	}
	w.options.Logger.Info("started at ", w.options.Name)
	w.device = tunInterface
	batchTUN, isBatchTUN := tunInterface.(tun.LinuxTUN)
	if isBatchTUN && batchTUN.BatchSize() > 1 {
		w.batchDevice = batchTUN
	}
	w.events <- wgTun.EventUp
	return nil
}

func (w *systemDevice) File() *os.File {
	return nil
}

func (w *systemDevice) Read(slab []byte, packets []wgTun.ReadPacket) (int, error) {
	// The slab belongs to wireguard-go: every packet gets ReadPacketSpacing bytes of room before it,
	// between it and its neighbour, and after the last one. sing-tun's own header reservation
	// (tun.PacketOffset) sits INSIDE that spacing, so the device is pointed past it and the reported
	// size is trimmed back by the same amount - that is what keeps the virtual header out of the
	// packet wireguard-go parses.
	if w.batchDevice == nil {
		n, err := w.device.Read(slab[wgTun.ReadPacketSpacing-tun.PacketOffset : len(slab)-wgTun.ReadPacketSpacing])
		if err != nil {
			return 0, err
		}
		if n < tun.PacketOffset {
			return 0, io.ErrUnexpectedEOF
		}
		packets[0] = wgTun.ReadPacket{Offset: wgTun.ReadPacketSpacing, Size: n - tun.PacketOffset}
		return 1, nil
	}
	stride := wgTun.ReadPacketSpacing + int(w.options.MTU)
	batchSize := min(len(packets), (len(slab)-wgTun.ReadPacketSpacing)/stride)
	if batchSize <= 0 {
		return 0, io.ErrShortBuffer
	}
	if cap(w.readBuffers) < batchSize {
		w.readBuffers = make([][]byte, batchSize)
		w.readSizes = make([]int, batchSize)
	}
	buffers := w.readBuffers[:batchSize]
	for i := range buffers {
		buffers[i] = slab[i*stride : (i+1)*stride]
	}
	// BatchRead's offset is the payload write point inside each slot, and the
	// offset reported to wireguard-go must point at that same byte. It is
	// ReadPacketSpacing, NOT ReadPacketSpacing-tun.PacketOffset: BatchRead copies
	// the bare IP packet (GSOSplit does no header reservation), while PacketOffset
	// describes the virtual header that only the non-batch Tun.Read adds.
	payloadOffset := wgTun.ReadPacketSpacing
	count, err := w.batchDevice.BatchRead(buffers, payloadOffset, w.readSizes[:batchSize])
	for i := range count {
		packets[i] = wgTun.ReadPacket{Offset: i*stride + payloadOffset, Size: w.readSizes[i]}
	}
	return count, err
}

func (w *systemDevice) Write(bufs [][]byte, offset int) (count int, err error) {
	if w.batchDevice != nil {
		return w.batchDevice.BatchWrite(bufs, offset)
	} else {
		for _, packet := range bufs {
			if tun.PacketOffset > 0 {
				clear(packet[offset-tun.PacketOffset : offset])
				tun.PacketFillHeader(packet[offset-tun.PacketOffset:], tun.PacketIPVersion(packet[offset:]))
			}
			_, err = w.device.Write(packet[offset-tun.PacketOffset:])
			if err != nil {
				return
			}
		}
	}
	// WireGuard will not read count
	return
}

func (w *systemDevice) Flush() error {
	return nil
}

func (w *systemDevice) MTU() (int, error) {
	return int(w.options.MTU), nil
}

func (w *systemDevice) Name() (string, error) {
	return w.options.Name, nil
}

func (w *systemDevice) Events() <-chan wgTun.Event {
	return w.events
}

func (w *systemDevice) Close() error {
	var err error
	w.closeOnce.Do(func() {
		close(w.events)
		if w.device != nil {
			err = w.device.Close()
		}
		ports := w.ports.Load()
		if ports != nil {
			err = E.Errors(err, ports.Close())
		}
	})
	return err
}

func (w *systemDevice) BatchSize() int {
	if w.batchDevice != nil {
		return w.batchDevice.BatchSize()
	}
	return 1
}
