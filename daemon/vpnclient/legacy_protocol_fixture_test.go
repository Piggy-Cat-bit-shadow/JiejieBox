package vpnclient

import (
	"context"
	"net"
	"sync"
	"testing"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
	vpna3 "github.com/sagernet/sing-box/daemon/vpnclient/legacyfixture/vpna3"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/emptypb"
)

type currentVPNFixture struct {
	daemon.UnimplementedStartedServiceServer
	apiVersion           int32
	openConnect          *daemon.OpenConnectStatusUpdate
	openVPN              *daemon.OpenVPNStatusUpdate
	unified              *daemon.VPNStatusUpdate
	missingOpenConnect   bool
	missingOpenVPN       bool
	mu                   sync.Mutex
	openConnectResponses []*daemon.VPNAuthResponseSubmission
	openConnectCancels   []*daemon.VPNAuthChallengeCancel
	openVPNSubmissions   []*daemon.OpenVPNChallengeSubmission
	openVPNCancels       []*daemon.VPNAuthChallengeCancel
	unifiedResponses     []*daemon.VPNAuthResponseSubmission
	unifiedCancels       []*daemon.VPNAuthChallengeCancel
}

func (f *currentVPNFixture) GetVersion(context.Context, *emptypb.Empty) (*daemon.Version, error) {
	return &daemon.Version{Version: "vpn-fixture", ApiVersion: f.apiVersion}, nil
}

func (f *currentVPNFixture) SubscribeOpenConnectStatus(_ *emptypb.Empty, stream grpc.ServerStreamingServer[daemon.OpenConnectStatusUpdate]) error {
	if f.missingOpenConnect {
		return status.Error(codes.NotFound, "no OpenConnect endpoint found")
	}
	if f.openConnect != nil {
		if err := stream.Send(f.openConnect); err != nil {
			return err
		}
	}
	<-stream.Context().Done()
	return nil
}

func (f *currentVPNFixture) SubscribeOpenVPNStatus(_ *emptypb.Empty, stream grpc.ServerStreamingServer[daemon.OpenVPNStatusUpdate]) error {
	if f.missingOpenVPN {
		return status.Error(codes.NotFound, "no OpenVPN endpoint found")
	}
	if f.openVPN != nil {
		if err := stream.Send(f.openVPN); err != nil {
			return err
		}
	}
	<-stream.Context().Done()
	return nil
}

func (f *currentVPNFixture) SubmitOpenConnectAuthResponse(_ context.Context, request *daemon.VPNAuthResponseSubmission) (*emptypb.Empty, error) {
	f.mu.Lock()
	f.openConnectResponses = append(f.openConnectResponses, request)
	f.mu.Unlock()
	return &emptypb.Empty{}, nil
}

func (f *currentVPNFixture) CancelOpenConnectAuthChallenge(_ context.Context, request *daemon.VPNAuthChallengeCancel) (*emptypb.Empty, error) {
	f.mu.Lock()
	f.openConnectCancels = append(f.openConnectCancels, request)
	f.mu.Unlock()
	return &emptypb.Empty{}, nil
}

func (f *currentVPNFixture) SubmitOpenVPNChallengeResponse(_ context.Context, request *daemon.OpenVPNChallengeSubmission) (*emptypb.Empty, error) {
	f.mu.Lock()
	f.openVPNSubmissions = append(f.openVPNSubmissions, request)
	f.mu.Unlock()
	return &emptypb.Empty{}, nil
}

func (f *currentVPNFixture) CancelOpenVPNChallenge(_ context.Context, request *daemon.VPNAuthChallengeCancel) (*emptypb.Empty, error) {
	f.mu.Lock()
	f.openVPNCancels = append(f.openVPNCancels, request)
	f.mu.Unlock()
	return &emptypb.Empty{}, nil
}

func (f *currentVPNFixture) SubscribeVPNStatus(_ *emptypb.Empty, stream grpc.ServerStreamingServer[daemon.VPNStatusUpdate]) error {
	if f.unified != nil {
		if err := stream.Send(f.unified); err != nil {
			return err
		}
	}
	<-stream.Context().Done()
	return nil
}

func (f *currentVPNFixture) SubmitVPNAuthResponse(_ context.Context, request *daemon.VPNAuthResponseSubmission) (*emptypb.Empty, error) {
	f.mu.Lock()
	f.unifiedResponses = append(f.unifiedResponses, request)
	f.mu.Unlock()
	return &emptypb.Empty{}, nil
}

func (f *currentVPNFixture) CancelVPNAuthChallenge(_ context.Context, request *daemon.VPNAuthChallengeCancel) (*emptypb.Empty, error) {
	f.mu.Lock()
	f.unifiedCancels = append(f.unifiedCancels, request)
	f.mu.Unlock()
	return &emptypb.Empty{}, nil
}

type api3Fixture struct {
	vpna3.UnimplementedStartedServiceServer
	openConnect         *vpna3.OpenConnectStatusUpdate
	openVPN             *vpna3.OpenVPNStatusUpdate
	mu                  sync.Mutex
	openConnectMissing  bool
	openVPNMissing      bool
	openConnectForms    []*vpna3.OpenConnectAuthFormSubmission
	openConnectCancels  []*vpna3.OpenConnectAuthFormCancel
	openVPNSubmissions  []*vpna3.OpenVPNChallengeSubmission
	openVPNCancels      []*vpna3.OpenVPNChallengeCancel
	openConnectSubCalls int
	openVPNSubCalls     int
}

func (f *api3Fixture) GetVersion(context.Context, *emptypb.Empty) (*vpna3.Version, error) {
	return &vpna3.Version{Version: "api3-fixture", ApiVersion: 3}, nil
}

func (f *api3Fixture) SubscribeOpenConnectStatus(_ *emptypb.Empty, stream grpc.ServerStreamingServer[vpna3.OpenConnectStatusUpdate]) error {
	f.mu.Lock()
	f.openConnectSubCalls++
	f.mu.Unlock()
	if f.openConnectMissing {
		return status.Error(codes.NotFound, "no OpenConnect endpoint found")
	}
	if f.openConnect != nil {
		if err := stream.Send(f.openConnect); err != nil {
			return err
		}
	}
	<-stream.Context().Done()
	return nil
}

func (f *api3Fixture) SubscribeOpenVPNStatus(_ *emptypb.Empty, stream grpc.ServerStreamingServer[vpna3.OpenVPNStatusUpdate]) error {
	f.mu.Lock()
	f.openVPNSubCalls++
	f.mu.Unlock()
	if f.openVPNMissing {
		return status.Error(codes.NotFound, "no OpenVPN endpoint found")
	}
	if f.openVPN != nil {
		if err := stream.Send(f.openVPN); err != nil {
			return err
		}
	}
	<-stream.Context().Done()
	return nil
}

func (f *api3Fixture) SubmitOpenConnectAuthForm(_ context.Context, request *vpna3.OpenConnectAuthFormSubmission) (*emptypb.Empty, error) {
	f.mu.Lock()
	f.openConnectForms = append(f.openConnectForms, request)
	f.mu.Unlock()
	return &emptypb.Empty{}, nil
}

func (f *api3Fixture) CancelOpenConnectAuthForm(_ context.Context, request *vpna3.OpenConnectAuthFormCancel) (*emptypb.Empty, error) {
	f.mu.Lock()
	f.openConnectCancels = append(f.openConnectCancels, request)
	f.mu.Unlock()
	return &emptypb.Empty{}, nil
}

func (f *api3Fixture) SubmitOpenVPNChallengeResponse(_ context.Context, request *vpna3.OpenVPNChallengeSubmission) (*emptypb.Empty, error) {
	f.mu.Lock()
	f.openVPNSubmissions = append(f.openVPNSubmissions, request)
	f.mu.Unlock()
	return &emptypb.Empty{}, nil
}

func (f *api3Fixture) CancelOpenVPNChallenge(_ context.Context, request *vpna3.OpenVPNChallengeCancel) (*emptypb.Empty, error) {
	f.mu.Lock()
	f.openVPNCancels = append(f.openVPNCancels, request)
	f.mu.Unlock()
	return &emptypb.Empty{}, nil
}

func startVPNFixture(t *testing.T, register func(*grpc.Server)) *grpc.ClientConn {
	t.Helper()
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	register(server)
	go func() {
		_ = server.Serve(listener)
	}()
	conn, err := grpc.NewClient(
		"passthrough:///vpn-fixture",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("create fixture client: %v", err)
	}
	t.Cleanup(func() {
		_ = conn.Close()
		server.Stop()
		_ = listener.Close()
	})
	return conn
}

func startCurrentVPNFixture(t *testing.T, fixture *currentVPNFixture) *grpc.ClientConn {
	t.Helper()
	return startVPNFixture(t, func(server *grpc.Server) {
		daemon.RegisterStartedServiceServer(server, fixture)
	})
}

func startAPI3VPNFixture(t *testing.T, fixture *api3Fixture) *grpc.ClientConn {
	t.Helper()
	return startVPNFixture(t, func(server *grpc.Server) {
		descriptor := vpna3.StartedService_ServiceDesc
		descriptor.ServiceName = "daemon.StartedService"
		server.RegisterService(&descriptor, fixture)
	})
}

func fixtureContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return ctx
}

func currentLegacyOpenConnectEndpoint() *daemon.OpenConnectEndpointStatus {
	return &daemon.OpenConnectEndpointStatus{
		EndpointTag: "oc",
		State:       "auth-pending",
		StateText:   "Authentication pending",
		Error:       "oc terminal error",
		AuthChallenge: &daemon.OpenConnectAuthChallenge{
			Id:      "oc-challenge",
			Banner:  "banner",
			Message: "message",
			Error:   "oc challenge error",
			Challenge: &daemon.OpenConnectAuthChallenge_Form{Form: &daemon.VPNAuthForm{
				Fields: []*daemon.VPNAuthFormField{
					{SubmissionKey: "username", Name: "username", Label: "Username", Kind: "text", Value: "alice"},
					{SubmissionKey: "password", Name: "password", Label: "Password", Kind: "password"},
				},
			}},
		},
	}
}

func currentLegacyOpenVPNEndpoint() *daemon.OpenVPNEndpointStatus {
	return &daemon.OpenVPNEndpointStatus{
		EndpointTag: "ov",
		State:       "auth-pending",
		StateText:   "Authentication pending",
		Error:       "ov terminal error",
		Challenge: &daemon.OpenVPNChallenge{
			Id:            "ov-challenge",
			Kind:          "credentials",
			Username:      "alice",
			Message:       "enter credentials",
			SecretMessage: "OTP",
			Echo:          true,
			PreviousError: "wrong password",
			Deadline:      456,
		},
	}
}

func TestLegacyAPI3OpenVPNOnlyToleratesMissingOpenConnect(t *testing.T) {
	ctx := fixtureContext(t)
	fixture := &api3Fixture{
		openConnectMissing: true,
		openVPN: &vpna3.OpenVPNStatusUpdate{Endpoints: []*vpna3.OpenVPNEndpointStatus{{
			EndpointTag: "ov",
			State:       "auth-pending",
			Challenge: &vpna3.OpenVPNChallenge{
				Id:            "ov-challenge",
				Kind:          "credentials",
				Username:      "alice",
				Message:       "enter credentials",
				SecretMessage: "OTP",
				Echo:          true,
				PreviousError: "wrong password",
				Deadline:      456,
			},
			Error: "terminal error",
			TunnelInfo: &vpna3.OpenVPNTunnelInfo{
				Server:         "vpn.example",
				Network:        "udp",
				Cipher:         "AES-256-GCM",
				Ipv4:           []string{"10.0.0.2/32"},
				Ipv6:           []string{"fd00::2/128"},
				Dns:            []string{"1.1.1.1"},
				Mtu:            1400,
				ConnectedSince: 1234,
			},
		}}},
	}
	conn := startAPI3VPNFixture(t, fixture)
	client := New(daemon.NewStartedServiceClient(conn), 3)
	stream, err := client.Subscribe(ctx)
	if err != nil {
		t.Fatalf("subscribe with OpenVPN-only API3 daemon: %v", err)
	}
	update, err := stream.Recv()
	if err != nil {
		t.Fatalf("receive first API3 OpenVPN update: %v", err)
	}
	if len(update.Endpoints) != 1 {
		t.Fatalf("expected the OpenVPN endpoint, got %d", len(update.Endpoints))
	}
	endpoint := update.Endpoints[0]
	if endpoint.EndpointType != C.TypeOpenVPNClient || endpoint.ProtocolName != C.VPNOpenVPN {
		t.Fatalf("unexpected endpoint identity: %+v", endpoint)
	}
	if endpoint.StateText == "" {
		t.Fatal("API3 OpenVPN stateText was not synthesized")
	}
	if endpoint.Error != "terminal error" {
		t.Fatalf("endpoint error = %q", endpoint.Error)
	}
	if endpoint.AuthChallenge == nil || endpoint.AuthChallenge.Id != "ov-challenge" || endpoint.AuthChallenge.Error != "wrong password" {
		t.Fatalf("unexpected OpenVPN challenge: %+v", endpoint.AuthChallenge)
	}
	if endpoint.AuthChallenge.Deadline != 456 {
		t.Fatalf("deadline = %d", endpoint.AuthChallenge.Deadline)
	}
	form := endpoint.AuthChallenge.GetForm()
	if form == nil || len(form.Fields) != 3 {
		t.Fatalf("unexpected credentials form: %+v", form)
	}
	if form.Fields[0].SubmissionKey != "username" || form.Fields[0].Value != "alice" {
		t.Fatalf("unexpected username field: %+v", form.Fields[0])
	}
	if form.Fields[2].SubmissionKey != "secret" || form.Fields[2].Label != "OTP" || form.Fields[2].Kind != C.VPNFieldKindText {
		t.Fatalf("unexpected secret field: %+v", form.Fields[2])
	}
	if endpoint.TunnelInfo == nil || endpoint.TunnelInfo.Server != "vpn.example" || endpoint.TunnelInfo.Cipher != "AES-256-GCM" {
		t.Fatalf("unexpected tunnel info: %+v", endpoint.TunnelInfo)
	}

	submitValues := map[string]string{"username": "alice", "password": "pw", "secret": "1234"}
	err = client.Submit(ctx, C.TypeOpenVPNClient, &daemon.VPNAuthResponseSubmission{
		EndpointTag: "ov",
		ChallengeID: "ov-challenge",
		Response: &daemon.VPNAuthResponseSubmission_Form{Form: &daemon.VPNAuthFormResponse{
			Values: submitValues,
		}},
	})
	if err != nil {
		t.Fatalf("submit API3 OpenVPN credentials: %v", err)
	}
	fixture.mu.Lock()
	if len(fixture.openVPNSubmissions) != 1 {
		fixture.mu.Unlock()
		t.Fatalf("OpenVPN submissions = %d", len(fixture.openVPNSubmissions))
	}
	submitted := fixture.openVPNSubmissions[0]
	fixture.mu.Unlock()
	if submitted.EndpointTag != "ov" || submitted.ChallengeID != "ov-challenge" ||
		submitted.Username != "alice" || submitted.Password != "pw" || submitted.Secret != "1234" {
		t.Fatalf("unexpected OpenVPN submission: %+v", submitted)
	}
	err = client.Cancel(ctx, C.TypeOpenVPNClient, &daemon.VPNAuthChallengeCancel{
		EndpointTag: "ov",
		ChallengeID: "ov-challenge",
	})
	if err != nil {
		t.Fatalf("cancel API3 OpenVPN challenge: %v", err)
	}
	fixture.mu.Lock()
	if len(fixture.openVPNCancels) != 1 || fixture.openVPNCancels[0].ChallengeID != "ov-challenge" {
		fixture.mu.Unlock()
		t.Fatalf("unexpected OpenVPN cancellation: %+v", fixture.openVPNCancels)
	}
	fixture.mu.Unlock()
}

func TestLegacyAPI3OpenConnectOldWireAndAuthRPC(t *testing.T) {
	ctx := fixtureContext(t)
	fixture := &api3Fixture{
		openConnect: &vpna3.OpenConnectStatusUpdate{Endpoints: []*vpna3.OpenConnectEndpointStatus{
			{
				EndpointTag: "oc-form",
				State:       "auth-pending",
				AuthForm: &vpna3.OpenConnectAuthForm{
					Id:      "old-form-id",
					Banner:  "banner",
					Message: "message",
					Error:   "challenge failure",
					Fields: []*vpna3.OpenConnectAuthFormField{
						{SubmissionKey: "username", Name: "username", Label: "", Kind: "text", Value: "alice"},
						{SubmissionKey: "choice", Name: "choice", Label: "Choice", Kind: "select", Value: "missing", Options: []*vpna3.OpenConnectAuthFormChoice{{Value: "first", Label: "First"}, {Value: "second", Label: "Second"}}},
					},
				},
				Error: "old terminal error",
				TunnelInfo: &vpna3.OpenConnectTunnelInfo{
					Server: "oc.example", Flavor: "anyconnect", Transport: "https",
					Ipv4: []string{"10.0.0.3/32"}, Ipv6: []string{"fd00::3/128"}, Dns: []string{"9.9.9.9"},
					Mtu: 1380, ConnectedSince: 77,
				},
			},
			{
				EndpointTag: "oc-url",
				State:       "auth-pending",
				AuthForm: &vpna3.OpenConnectAuthForm{
					Id:      "old-url-id",
					Message: "open url",
					Url:     "https://sso.example/login",
				},
			},
			{
				EndpointTag: "oc-connecting",
				State:       "connecting",
			},
			{
				EndpointTag: "oc-connected",
				State:       "connected",
				TunnelInfo: &vpna3.OpenConnectTunnelInfo{
					Server:         "connected.example",
					Flavor:         "anyconnect",
					Transport:      "https",
					Ipv4:           []string{"10.0.0.4/32"},
					Ipv6:           []string{"fd00::4/128"},
					Dns:            []string{"8.8.8.8"},
					Mtu:            1350,
					ConnectedSince: 99,
				},
			},
			{
				EndpointTag: "oc-failed",
				State:       "error",
				Error:       "old terminal failure",
			},
		}},
		openVPN: &vpna3.OpenVPNStatusUpdate{Endpoints: []*vpna3.OpenVPNEndpointStatus{{
			EndpointTag: "ov",
			State:       "connecting",
		}}},
	}
	conn := startAPI3VPNFixture(t, fixture)
	client := New(daemon.NewStartedServiceClient(conn), 3)
	stream, err := client.Subscribe(ctx)
	if err != nil {
		t.Fatalf("subscribe to API3 OpenConnect daemon: %v", err)
	}
	update, err := stream.Recv()
	if err != nil {
		t.Fatalf("receive API3 OpenConnect update: %v", err)
	}
	if len(update.Endpoints) != 6 {
		t.Fatalf("expected all five old OpenConnect endpoints and the old OpenVPN endpoint, got %d", len(update.Endpoints))
	}
	byTag := map[string]*daemon.VPNEndpointStatus{}
	for _, endpoint := range update.Endpoints {
		byTag[endpoint.EndpointTag] = endpoint
	}
	formEndpoint := byTag["oc-form"]
	if formEndpoint == nil || formEndpoint.StateText == "" || formEndpoint.Error != "old terminal error" {
		t.Fatalf("unexpected old OpenConnect form endpoint: %+v", formEndpoint)
	}
	if formEndpoint.AuthChallenge == nil || formEndpoint.AuthChallenge.Id != "old-form-id" ||
		formEndpoint.AuthChallenge.Error != "challenge failure" || formEndpoint.AuthChallenge.Banner != "banner" {
		t.Fatalf("unexpected old OpenConnect challenge: %+v", formEndpoint.AuthChallenge)
	}
	form := formEndpoint.AuthChallenge.GetForm()
	if form == nil || len(form.Fields) != 2 {
		t.Fatalf("old OpenConnect fields were not converted: %+v", form)
	}
	if form.Fields[0].Label == "" {
		t.Fatal("old OpenConnect empty label was not localized")
	}
	if form.Fields[1].Value != "first" {
		t.Fatalf("old OpenConnect select default was not fixed: %+v", form.Fields[1])
	}
	if formEndpoint.TunnelInfo == nil || formEndpoint.TunnelInfo.Flavor != "anyconnect" || formEndpoint.TunnelInfo.Mtu != 1380 {
		t.Fatalf("unexpected old OpenConnect tunnel: %+v", formEndpoint.TunnelInfo)
	}
	urlEndpoint := byTag["oc-url"]
	if urlEndpoint == nil || urlEndpoint.AuthChallenge == nil || urlEndpoint.AuthChallenge.GetOpenURL() != "https://sso.example/login" {
		t.Fatalf("old OpenConnect URL challenge was not preserved: %+v", urlEndpoint)
	}
	connectingEndpoint := byTag["oc-connecting"]
	if connectingEndpoint == nil || connectingEndpoint.State != "connecting" || connectingEndpoint.StateText == "" ||
		connectingEndpoint.AuthChallenge != nil || connectingEndpoint.Error != "" || connectingEndpoint.TunnelInfo != nil {
		t.Fatalf("old OpenConnect no-auth-form snapshot was not decoded: %+v", connectingEndpoint)
	}
	connectedEndpoint := byTag["oc-connected"]
	if connectedEndpoint == nil || connectedEndpoint.State != "connected" || connectedEndpoint.AuthChallenge != nil ||
		connectedEndpoint.Error != "" || connectedEndpoint.TunnelInfo == nil ||
		connectedEndpoint.TunnelInfo.Server != "connected.example" || connectedEndpoint.TunnelInfo.Flavor != "anyconnect" ||
		connectedEndpoint.TunnelInfo.Transport != "https" || connectedEndpoint.TunnelInfo.Mtu != 1350 ||
		len(connectedEndpoint.TunnelInfo.Ipv4) != 1 || connectedEndpoint.TunnelInfo.Ipv4[0] != "10.0.0.4/32" ||
		connectedEndpoint.TunnelInfo.ConnectedSince != 99 {
		t.Fatalf("old OpenConnect connected/no-auth-form snapshot was not decoded: %+v", connectedEndpoint)
	}
	failedEndpoint := byTag["oc-failed"]
	if failedEndpoint == nil || failedEndpoint.State != "error" || failedEndpoint.Error != "old terminal failure" ||
		failedEndpoint.AuthChallenge != nil || failedEndpoint.TunnelInfo != nil || failedEndpoint.StateText == "" {
		t.Fatalf("old OpenConnect terminal failure/no-auth-form snapshot was not decoded: %+v", failedEndpoint)
	}

	err = client.Submit(ctx, C.TypeOpenConnect, &daemon.VPNAuthResponseSubmission{
		EndpointTag: "oc-form",
		ChallengeID: "old-form-id",
		Response: &daemon.VPNAuthResponseSubmission_Form{Form: &daemon.VPNAuthFormResponse{
			Values: map[string]string{"username": "alice", "password": "secret", "choice": "second"},
		}},
	})
	if err != nil {
		t.Fatalf("submit old API3 OpenConnect form: %v", err)
	}
	fixture.mu.Lock()
	if len(fixture.openConnectForms) != 1 {
		fixture.mu.Unlock()
		t.Fatalf("old OpenConnect form submissions = %d", len(fixture.openConnectForms))
	}
	submitted := fixture.openConnectForms[0]
	fixture.mu.Unlock()
	if submitted.EndpointTag != "oc-form" || submitted.FormID != "old-form-id" ||
		submitted.Values["username"] != "alice" || submitted.Values["password"] != "secret" || submitted.Values["choice"] != "second" {
		t.Fatalf("unexpected old OpenConnect form submission: %+v", submitted)
	}
	err = client.Cancel(ctx, C.TypeOpenConnect, &daemon.VPNAuthChallengeCancel{
		EndpointTag: "oc-form",
		ChallengeID: "old-form-id",
	})
	if err != nil {
		t.Fatalf("cancel old API3 OpenConnect challenge: %v", err)
	}
	fixture.mu.Lock()
	if len(fixture.openConnectCancels) != 1 || fixture.openConnectCancels[0].FormID != "old-form-id" {
		fixture.mu.Unlock()
		t.Fatalf("unexpected old OpenConnect cancellation: %+v", fixture.openConnectCancels)
	}
	fixture.mu.Unlock()
}

func TestLegacyAPI3OpenConnectOnlyToleratesMissingOpenVPN(t *testing.T) {
	ctx := fixtureContext(t)
	fixture := &api3Fixture{
		openVPNMissing: true,
		openConnect: &vpna3.OpenConnectStatusUpdate{Endpoints: []*vpna3.OpenConnectEndpointStatus{{
			EndpointTag: "oc",
			State:       "connecting",
		}}},
	}
	conn := startAPI3VPNFixture(t, fixture)
	client := New(daemon.NewStartedServiceClient(conn), 3)
	stream, err := client.Subscribe(ctx)
	if err != nil {
		t.Fatalf("subscribe with OpenConnect-only API3 daemon: %v", err)
	}
	update, err := stream.Recv()
	if err != nil {
		t.Fatalf("receive first API3 OpenConnect-only update: %v", err)
	}
	if len(update.Endpoints) != 1 || update.Endpoints[0].EndpointTag != "oc" {
		t.Fatalf("unexpected OpenConnect-only update: %+v", update.Endpoints)
	}
}

func TestLegacyAPI3OpenConnectNoAuthFormSnapshots(t *testing.T) {
	snapshots := []struct {
		name     string
		endpoint *vpna3.OpenConnectEndpointStatus
		check    func(t *testing.T, endpoint *daemon.VPNEndpointStatus)
	}{
		{
			name:     "connecting",
			endpoint: &vpna3.OpenConnectEndpointStatus{EndpointTag: "oc", State: "connecting"},
			check: func(t *testing.T, endpoint *daemon.VPNEndpointStatus) {
				if endpoint.State != "connecting" || endpoint.StateText == "" || endpoint.Error != "" ||
					endpoint.AuthChallenge != nil || endpoint.TunnelInfo != nil {
					t.Fatalf("unexpected connecting snapshot: %+v", endpoint)
				}
			},
		},
		{
			name: "connected",
			endpoint: &vpna3.OpenConnectEndpointStatus{
				EndpointTag: "oc",
				State:       "connected",
				TunnelInfo: &vpna3.OpenConnectTunnelInfo{
					Server:         "connected.example",
					Flavor:         "anyconnect",
					Transport:      "https",
					Ipv4:           []string{"10.0.0.4/32"},
					Ipv6:           []string{"fd00::4/128"},
					Dns:            []string{"8.8.8.8"},
					Mtu:            1350,
					ConnectedSince: 99,
				},
			},
			check: func(t *testing.T, endpoint *daemon.VPNEndpointStatus) {
				if endpoint.State != "connected" || endpoint.TunnelInfo == nil ||
					endpoint.TunnelInfo.Server != "connected.example" || endpoint.TunnelInfo.Mtu != 1350 ||
					endpoint.TunnelInfo.ConnectedSince != 99 || endpoint.AuthChallenge != nil || endpoint.Error != "" {
					t.Fatalf("connected snapshot lost its tunnel: %+v", endpoint)
				}
			},
		},
		{
			name: "terminal-failure",
			endpoint: &vpna3.OpenConnectEndpointStatus{
				EndpointTag: "oc",
				State:       "error",
				Error:       "old terminal failure",
			},
			check: func(t *testing.T, endpoint *daemon.VPNEndpointStatus) {
				if endpoint.State != "error" || endpoint.Error != "old terminal failure" ||
					endpoint.AuthChallenge != nil || endpoint.TunnelInfo != nil {
					t.Fatalf("terminal failure snapshot lost its error: %+v", endpoint)
				}
			},
		},
	}
	for _, snapshot := range snapshots {
		snapshot := snapshot
		t.Run(snapshot.name, func(t *testing.T) {
			ctx := fixtureContext(t)
			fixture := &api3Fixture{
				openVPNMissing: true,
				openConnect:    &vpna3.OpenConnectStatusUpdate{Endpoints: []*vpna3.OpenConnectEndpointStatus{snapshot.endpoint}},
			}
			conn := startAPI3VPNFixture(t, fixture)
			client := New(daemon.NewStartedServiceClient(conn), 3)
			stream, err := client.Subscribe(ctx)
			if err != nil {
				t.Fatalf("subscribe: %v", err)
			}
			update, err := stream.Recv()
			if err != nil {
				t.Fatalf("receive snapshot: %v", err)
			}
			if len(update.Endpoints) != 1 {
				t.Fatalf("expected one endpoint, got %d", len(update.Endpoints))
			}
			snapshot.check(t, update.Endpoints[0])
		})
	}
}

func TestLegacyAPI4AndAPI5SubscribeAndAuth(t *testing.T) {
	for _, apiVersion := range []int32{4, 5} {
		apiVersion := apiVersion
		t.Run(map[int32]string{4: "api4", 5: "api5"}[apiVersion], func(t *testing.T) {
			ctx := fixtureContext(t)
			fixture := &currentVPNFixture{
				apiVersion:  apiVersion,
				openConnect: &daemon.OpenConnectStatusUpdate{Endpoints: []*daemon.OpenConnectEndpointStatus{currentLegacyOpenConnectEndpoint()}},
				openVPN:     &daemon.OpenVPNStatusUpdate{Endpoints: []*daemon.OpenVPNEndpointStatus{currentLegacyOpenVPNEndpoint()}},
			}
			conn := startCurrentVPNFixture(t, fixture)
			client := New(daemon.NewStartedServiceClient(conn), apiVersion)
			version, err := daemon.NewStartedServiceClient(conn).GetVersion(ctx, &emptypb.Empty{})
			if err != nil || version.ApiVersion != apiVersion {
				t.Fatalf("fixture version = %+v, %v", version, err)
			}
			stream, err := client.Subscribe(ctx)
			if err != nil {
				t.Fatalf("subscribe API%d: %v", apiVersion, err)
			}
			update, err := stream.Recv()
			if err != nil {
				t.Fatalf("receive API%d update: %v", apiVersion, err)
			}
			if len(update.Endpoints) != 2 {
				t.Fatalf("API%d expected 2 endpoints, got %d", apiVersion, len(update.Endpoints))
			}
			openConnect := update.Endpoints[0]
			openVPN := update.Endpoints[1]
			if openConnect.EndpointTag != "oc" || openConnect.Error != "oc terminal error" ||
				openConnect.StateText != "Authentication pending" || openConnect.AuthChallenge == nil ||
				openConnect.AuthChallenge.Error != "oc challenge error" || openConnect.AuthChallenge.GetForm() == nil {
				t.Fatalf("API%d unexpected OpenConnect projection: %+v", apiVersion, openConnect)
			}
			if openVPN.EndpointTag != "ov" || openVPN.Error != "ov terminal error" ||
				openVPN.AuthChallenge == nil || openVPN.AuthChallenge.Error != "wrong password" ||
				openVPN.AuthChallenge.GetForm() == nil {
				t.Fatalf("API%d unexpected OpenVPN projection: %+v", apiVersion, openVPN)
			}
			formSubmission := &daemon.VPNAuthResponseSubmission{
				EndpointTag: "oc",
				ChallengeID: "oc-challenge",
				Response: &daemon.VPNAuthResponseSubmission_Form{Form: &daemon.VPNAuthFormResponse{
					Values: map[string]string{"username": "alice", "password": "pw"},
				}},
			}
			if err = client.Submit(ctx, C.TypeOpenConnect, formSubmission); err != nil {
				t.Fatalf("API%d submit OpenConnect: %v", apiVersion, err)
			}
			cancel := &daemon.VPNAuthChallengeCancel{EndpointTag: "oc", ChallengeID: "oc-challenge"}
			if err = client.Cancel(ctx, C.TypeOpenConnect, cancel); err != nil {
				t.Fatalf("API%d cancel OpenConnect: %v", apiVersion, err)
			}
			if err = client.Submit(ctx, C.TypeOpenVPNClient, &daemon.VPNAuthResponseSubmission{
				EndpointTag: "ov",
				ChallengeID: "ov-challenge",
				Response: &daemon.VPNAuthResponseSubmission_Form{Form: &daemon.VPNAuthFormResponse{
					Values: map[string]string{"username": "alice", "password": "pw", "secret": "1234"},
				}},
			}); err != nil {
				t.Fatalf("API%d submit OpenVPN: %v", apiVersion, err)
			}
			if err = client.Cancel(ctx, C.TypeOpenVPNClient, &daemon.VPNAuthChallengeCancel{EndpointTag: "ov", ChallengeID: "ov-challenge"}); err != nil {
				t.Fatalf("API%d cancel OpenVPN: %v", apiVersion, err)
			}
			fixture.mu.Lock()
			defer fixture.mu.Unlock()
			if len(fixture.openConnectResponses) != 1 || fixture.openConnectResponses[0].GetForm().GetValues()["password"] != "pw" {
				t.Fatalf("API%d openconnect responses: %+v", apiVersion, fixture.openConnectResponses)
			}
			if len(fixture.openConnectCancels) != 1 || fixture.openConnectCancels[0].ChallengeID != "oc-challenge" {
				t.Fatalf("API%d openconnect cancels: %+v", apiVersion, fixture.openConnectCancels)
			}
			if len(fixture.openVPNSubmissions) != 1 || fixture.openVPNSubmissions[0].Secret != "1234" {
				t.Fatalf("API%d openvpn submissions: %+v", apiVersion, fixture.openVPNSubmissions)
			}
			if len(fixture.openVPNCancels) != 1 || fixture.openVPNCancels[0].ChallengeID != "ov-challenge" {
				t.Fatalf("API%d openvpn cancels: %+v", apiVersion, fixture.openVPNCancels)
			}
		})
	}
}

func TestLegacyAPI3ModernWireStillCompatible(t *testing.T) {
	ctx := fixtureContext(t)
	fixture := &currentVPNFixture{
		apiVersion:  3,
		openConnect: &daemon.OpenConnectStatusUpdate{Endpoints: []*daemon.OpenConnectEndpointStatus{currentLegacyOpenConnectEndpoint()}},
		openVPN:     &daemon.OpenVPNStatusUpdate{Endpoints: []*daemon.OpenVPNEndpointStatus{currentLegacyOpenVPNEndpoint()}},
	}
	conn := startCurrentVPNFixture(t, fixture)
	client := New(daemon.NewStartedServiceClient(conn), 3)
	stream, err := client.Subscribe(ctx)
	if err != nil {
		t.Fatalf("subscribe late API3 wire: %v", err)
	}
	update, err := stream.Recv()
	if err != nil {
		t.Fatalf("receive late API3 wire: %v", err)
	}
	if len(update.Endpoints) != 2 {
		t.Fatalf("expected both endpoints from late API3 wire, got %d", len(update.Endpoints))
	}
	openConnect := update.Endpoints[0]
	if openConnect.AuthChallenge == nil || openConnect.AuthChallenge.Id != "oc-challenge" || openConnect.AuthChallenge.GetForm() == nil {
		t.Fatalf("late API3 OpenConnect challenge not decoded: %+v", openConnect)
	}
	if openConnect.Error != "oc terminal error" {
		t.Fatalf("late API3 OpenConnect error = %q", openConnect.Error)
	}
	openVPN := update.Endpoints[1]
	if openVPN.AuthChallenge == nil || openVPN.AuthChallenge.Error != "wrong password" || openVPN.AuthChallenge.GetForm() == nil {
		t.Fatalf("late API3 OpenVPN challenge not decoded: %+v", openVPN)
	}
	if err = client.Submit(ctx, C.TypeOpenConnect, &daemon.VPNAuthResponseSubmission{
		EndpointTag: "oc",
		ChallengeID: "oc-challenge",
		Response: &daemon.VPNAuthResponseSubmission_Form{Form: &daemon.VPNAuthFormResponse{
			Values: map[string]string{"username": "alice", "password": "pw"},
		}},
	}); err != nil {
		t.Fatalf("late API3 OpenConnect submit: %v", err)
	}
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	if len(fixture.openConnectResponses) != 1 {
		t.Fatalf("late API3 OpenConnect responses = %d", len(fixture.openConnectResponses))
	}
}

func TestUnifiedAPI6SubscribeAndAuth(t *testing.T) {
	ctx := fixtureContext(t)
	fixture := &currentVPNFixture{
		apiVersion: 6,
		unified: &daemon.VPNStatusUpdate{Endpoints: []*daemon.VPNEndpointStatus{
			{
				EndpointTag:  "oc",
				EndpointType: C.TypeOpenConnect,
				ProtocolName: C.VPNOpenConnect,
				State:        "auth-pending",
				StateText:    "Authentication pending",
				Error:        "oc terminal error",
				LastError:    "oc previous terminal error",
				AuthChallenge: &daemon.VPNAuthChallenge{
					Id:      "oc-challenge",
					Message: "message",
					Error:   "oc challenge error",
					Challenge: &daemon.VPNAuthChallenge_Form{Form: &daemon.VPNAuthForm{
						Fields: []*daemon.VPNAuthFormField{{SubmissionKey: "username", Name: "username", Kind: "text"}},
					}},
				},
			},
			{
				EndpointTag:  "ov",
				EndpointType: C.TypeOpenVPNClient,
				ProtocolName: C.VPNOpenVPN,
				State:        "error",
				StateText:    "Error",
				Error:        "ov terminal error",
			},
		}},
	}
	conn := startCurrentVPNFixture(t, fixture)
	client := New(daemon.NewStartedServiceClient(conn), 6)
	stream, err := client.Subscribe(ctx)
	if err != nil {
		t.Fatalf("subscribe unified API6: %v", err)
	}
	update, err := stream.Recv()
	if err != nil {
		t.Fatalf("receive unified API6 update: %v", err)
	}
	if len(update.Endpoints) != 2 || update.Endpoints[0].EndpointType != C.TypeOpenConnect || update.Endpoints[1].Error != "ov terminal error" {
		t.Fatalf("unexpected unified endpoints: %+v", update.Endpoints)
	}
	if update.Endpoints[0].LastError != "oc previous terminal error" {
		t.Fatalf("lastError = %q", update.Endpoints[0].LastError)
	}
	submission := &daemon.VPNAuthResponseSubmission{
		EndpointTag: "oc",
		ChallengeID: "oc-challenge",
		Response: &daemon.VPNAuthResponseSubmission_Form{Form: &daemon.VPNAuthFormResponse{
			Values: map[string]string{"username": "alice"},
		}},
	}
	if err = client.Submit(ctx, C.TypeOpenConnect, submission); err != nil {
		t.Fatalf("submit unified API6: %v", err)
	}
	if err = client.Cancel(ctx, C.TypeOpenConnect, &daemon.VPNAuthChallengeCancel{EndpointTag: "oc", ChallengeID: "oc-challenge"}); err != nil {
		t.Fatalf("cancel unified API6: %v", err)
	}
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	if len(fixture.unifiedResponses) != 1 || fixture.unifiedResponses[0].GetForm().GetValues()["username"] != "alice" {
		t.Fatalf("unified submissions: %+v", fixture.unifiedResponses)
	}
	if len(fixture.unifiedCancels) != 1 || fixture.unifiedCancels[0].ChallengeID != "oc-challenge" {
		t.Fatalf("unified cancels: %+v", fixture.unifiedCancels)
	}
	if len(fixture.openConnectResponses) != 0 || len(fixture.openConnectCancels) != 0 {
		t.Fatal("API6 must use the unified submit/cancel RPCs, not legacy methods")
	}
}
