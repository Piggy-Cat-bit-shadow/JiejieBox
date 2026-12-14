//go:build with_usbip && (linux || (darwin && cgo) || windows)

package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-usbip"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/emptypb"
)

type usbipStatusTestServer struct {
	tag string
}

var _ adapter.USBIPServer = (*usbipStatusTestServer)(nil)

func (s *usbipStatusTestServer) Type() string                                   { return "usbip-server" }
func (s *usbipStatusTestServer) Tag() string                                    { return s.tag }
func (s *usbipStatusTestServer) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (s *usbipStatusTestServer) SubscribeDevices(ctx context.Context, listener func([]usbip.ControlDeviceInfo)) {
	listener(nil)
	<-ctx.Done()
}

type usbipStatusTestDynamicServer struct {
	*usbipStatusTestServer
}

var _ adapter.USBIPDynamicServer = (*usbipStatusTestDynamicServer)(nil)

func (s *usbipStatusTestDynamicServer) AddDevice(usbip.ProvidedDeviceInfo, usbip.DeviceTransport) (string, error) {
	return "", nil
}
func (s *usbipStatusTestDynamicServer) RemoveDevice(string) {}

type usbipStatusTestManager struct {
	services []adapter.Service
}

var _ adapter.ServiceManager = (*usbipStatusTestManager)(nil)

func (m *usbipStatusTestManager) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (m *usbipStatusTestManager) Services() []adapter.Service                    { return m.services }
func (m *usbipStatusTestManager) Get(tag string) (adapter.Service, bool) {
	for _, serverService := range m.services {
		if serverService.Tag() == tag {
			return serverService, true
		}
	}
	return nil, false
}
func (m *usbipStatusTestManager) Create(context.Context, log.ContextLogger, string, string, any) error {
	return nil
}

type usbipStatusTestStream struct {
	ctx  context.Context
	sent chan *USBIPServerStatusUpdate
}

var _ grpc.ServerStreamingServer[USBIPServerStatusUpdate] = (*usbipStatusTestStream)(nil)

func (s *usbipStatusTestStream) Send(update *USBIPServerStatusUpdate) error {
	select {
	case s.sent <- update:
		return nil
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
}

func (s *usbipStatusTestStream) SetHeader(metadata.MD) error  { return nil }
func (s *usbipStatusTestStream) SendHeader(metadata.MD) error { return nil }
func (s *usbipStatusTestStream) SetTrailer(metadata.MD)       {}
func (s *usbipStatusTestStream) Context() context.Context     { return s.ctx }
func (s *usbipStatusTestStream) SendMsg(any) error            { return nil }
func (s *usbipStatusTestStream) RecvMsg(any) error            { return nil }

func TestSubscribeUSBIPServerStatusIncludesStaticServersAsReadOnly(t *testing.T) {
	staticServer := &usbipStatusTestServer{tag: "static"}
	dynamicServer := &usbipStatusTestDynamicServer{
		usbipStatusTestServer: &usbipStatusTestServer{tag: "dynamic"},
	}
	manager := &usbipStatusTestManager{services: []adapter.Service{staticServer, dynamicServer}}
	instanceCtx := service.ContextWith[adapter.ServiceManager](context.Background(), manager)

	started := NewStartedService(ServiceOptions{Context: context.Background()})
	started.serviceAccess.Lock()
	started.serviceStatus = &ServiceStatus{Status: ServiceStatus_STARTED}
	started.setInstanceLocked(&Instance{ctx: instanceCtx})
	started.serviceAccess.Unlock()

	streamCtx, cancelStream := context.WithCancel(context.Background())
	stream := &usbipStatusTestStream{ctx: streamCtx, sent: make(chan *USBIPServerStatusUpdate, 4)}
	finished := make(chan error, 1)
	go func() {
		finished <- started.SubscribeUSBIPServerStatus(&emptypb.Empty{}, stream)
	}()
	defer func() {
		cancelStream()
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Error("SubscribeUSBIPServerStatus did not return after the stream was cancelled")
		}
	}()

	var update *USBIPServerStatusUpdate
	select {
	case update = <-stream.sent:
	case <-time.After(5 * time.Second):
		t.Fatal("SubscribeUSBIPServerStatus sent no initial update")
	}
	require.Len(t, update.Servers, 2)
	byTag := make(map[string]*USBIPServerStatus, len(update.Servers))
	for _, server := range update.Servers {
		byTag[server.GetServerTag()] = server
	}
	staticStatus := byTag["static"]
	require.NotNil(t, staticStatus, "a static usbip-server must be exposed in device status")
	require.True(t, staticStatus.GetReadOnly(), "a static usbip-server is read-only for device provision")
	dynamicStatus := byTag["dynamic"]
	require.NotNil(t, dynamicStatus)
	require.False(t, dynamicStatus.GetReadOnly(), "a dynamic usbip-server accepts provided devices")
}

type usbipDeviceTestProvider struct {
	removed chan string
}

var _ adapter.USBIPDynamicServer = (*usbipDeviceTestProvider)(nil)

func (p *usbipDeviceTestProvider) Type() string                                   { return "usbip-server" }
func (p *usbipDeviceTestProvider) Tag() string                                    { return "dynamic" }
func (p *usbipDeviceTestProvider) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (p *usbipDeviceTestProvider) SubscribeDevices(context.Context, func([]usbip.ControlDeviceInfo)) {
}
func (p *usbipDeviceTestProvider) AddDevice(usbip.ProvidedDeviceInfo, usbip.DeviceTransport) (string, error) {
	return "", nil
}
func (p *usbipDeviceTestProvider) RemoveDevice(busID string) {
	p.removed <- busID
}

type usbipDeviceTestStream struct {
	ctx  context.Context
	sent chan *USBServerMessage
}

var _ grpc.BidiStreamingServer[USBProviderMessage, USBServerMessage] = (*usbipDeviceTestStream)(nil)

func (s *usbipDeviceTestStream) Send(message *USBServerMessage) error {
	select {
	case s.sent <- message:
		return nil
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
}

func (s *usbipDeviceTestStream) Recv() (*USBProviderMessage, error) {
	<-s.ctx.Done()
	return nil, s.ctx.Err()
}

func (s *usbipDeviceTestStream) SetHeader(metadata.MD) error  { return nil }
func (s *usbipDeviceTestStream) SendHeader(metadata.MD) error { return nil }
func (s *usbipDeviceTestStream) SetTrailer(metadata.MD)       {}
func (s *usbipDeviceTestStream) Context() context.Context     { return s.ctx }
func (s *usbipDeviceTestStream) SendMsg(any) error            { return nil }
func (s *usbipDeviceTestStream) RecvMsg(any) error            { return nil }

func TestUSBProvidedDeviceDetachCancelsPendingRequest(t *testing.T) {
	provider := &usbipDeviceTestProvider{removed: make(chan string, 1)}
	server := &usbipDeviceTestStream{
		ctx:  context.Background(),
		sent: make(chan *USBServerMessage, 4),
	}
	stream := &usbProviderStream{server: server}
	deviceCtx, cancel := context.WithCancel(context.Background())
	device := &usbProvidedDevice{
		deviceID: "device-1",
		busID:    "1-2",
		provider: provider,
		stream:   stream,
		ctx:      deviceCtx,
		cancel:   cancel,
		pending:  make(map[uint64]chan *USBURBResponse),
	}

	submitted := make(chan usbip.URBResponse, 1)
	go func() {
		submitted <- device.Submit(usbip.URBRequest{})
	}()
	select {
	case message := <-server.sent:
		require.NotNil(t, message.GetUrbRequest())
	case <-time.After(5 * time.Second):
		t.Fatal("the URB request was not forwarded")
	}

	device.close()
	select {
	case busID := <-provider.removed:
		require.Equal(t, "1-2", busID)
	case <-time.After(5 * time.Second):
		t.Fatal("the device was not removed from the provider")
	}

	select {
	case result := <-submitted:
		require.Error(t, result.Error, "detaching a shared device must cancel its pending request")
	case <-time.After(5 * time.Second):
		t.Fatal("Submit stayed blocked after the shared device detached")
	}
}
