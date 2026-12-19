package hysteria

// The shared QUIC bounds check on hysteria v1's own constructor.
//
// # The gap this closes
//
// Hysteria v1's outbound and inbound build their outer QUIC option set here, from a
// constructor-supplied option value. Every other public carrier of that value calls
// option.ValidateQUICOptions first - the HTTP outbound, `http_clients`, the HTTP/3 transport and both
// MASQUE endpoints - because these numbers are NARROWED downstream:
//
//	MaxConcurrentStreams     -> uint32: > MaxUint32 wraps
//	Stream/ConnectionWindow  -> int32(min(v, MaxInt32)): larger values are silently clamped
//	InitialPacketSize        -> uint16: > MaxUint16 WRAPS (65536 becomes 0)
//	InitialPacketSizeCeiling -> uint16: 65536 wraps to 0, which REMOVES the cap
//	idle_timeout/keep_alive -> negative durations
//
// Hysteria v1 called none of it. The only bound it had was a hand-written lower limit on the ceiling,
// added when the ceiling first became effective on the outbound, and even that covered one field in
// one direction. A configuration with a 65536 ceiling therefore reached quic-go as "no ceiling", and
// a negative keep-alive reached it as a negative keep-alive, without a word anywhere.
//
// # Why the assertions drive the production builders
//
// The validators run inside buildOutboundQUICOptions / buildInboundQUICOptions, so the tests call
// those rather than reproducing the checks. A test that only called option.ValidateQUICOptions would
// pass even if these two constructors stopped calling it - the same shape the 03 lane rejected when
// it put the hysteria2 policy assertion at the option set AND at quic.Config.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	qtls "github.com/sagernet/sing-quic"

	"github.com/stretchr/testify/require"
)

// decodeHysteriaOutboundOptions parses a literal through the real option decoder so a MemoryBytes /
// duration field is parsed by the same code a configuration file uses, including the negative-value
// and oversize cases this file pins.
func decodeHysteriaOutboundOptions(t *testing.T, literal string) option.HysteriaOutboundOptions {
	t.Helper()
	var options option.HysteriaOutboundOptions
	require.NoError(t, json.Unmarshal([]byte(literal), &options),
		"test fixture %s must decode", literal)
	return options
}

// decodeHysteriaInboundOptions is the server-side counterpart of the helper above.
func decodeHysteriaInboundOptions(t *testing.T, literal string) option.HysteriaInboundOptions {
	t.Helper()
	var options option.HysteriaInboundOptions
	require.NoError(t, json.Unmarshal([]byte(literal), &options),
		"test fixture %s must decode", literal)
	return options
}

// quicBoundCase is one unrepresentable value and the field name its error must name, so a rejection
// can never be about a different field.
type quicBoundCase struct {
	name      string
	literal   string
	wantField string
}

func unrepresentableQUICBounds() []quicBoundCase {
	return []quicBoundCase{
		{
			name:      "a ceiling that wraps to zero removes the cap",
			literal:   `{"initial_packet_size_ceiling": 65536}`,
			wantField: "initial_packet_size_ceiling",
		},
		{
			name:      "a ceiling below the QUIC minimum cannot be honoured",
			literal:   `{"initial_packet_size_ceiling": 1199}`,
			wantField: "initial_packet_size_ceiling",
		},
		{
			name:      "an initial size that wraps to zero",
			literal:   `{"initial_packet_size": 65536}`,
			wantField: "initial_packet_size",
		},
		{
			name:      "an initial below the QUIC minimum cannot be honoured",
			literal:   `{"initial_packet_size": 1199}`,
			wantField: "initial_packet_size",
		},
		{
			name:      "a negative idle timeout",
			literal:   `{"idle_timeout": "-1s"}`,
			wantField: "idle_timeout",
		},
		{
			name:      "a negative keep-alive period",
			literal:   `{"keep_alive_period": "-1s"}`,
			wantField: "keep_alive_period",
		},
		{
			name:      "a receive window the narrowing would clamp",
			literal:   `{"stream_receive_window": "3G"}`,
			wantField: "stream_receive_window",
		},
	}
}

// TestTheHysteriaOutboundRejectsUnrepresentableQUICBounds is the constructor half. Each value used
// to be accepted here and then silently changed downstream.
func TestTheHysteriaOutboundRejectsUnrepresentableQUICBounds(t *testing.T) {
	for _, testCase := range unrepresentableQUICBounds() {
		t.Run(testCase.name, func(t *testing.T) {
			options := decodeHysteriaOutboundOptions(t, testCase.literal)
			_, err := buildOutboundQUICOptions(context.Background(), nil, options)
			require.Error(t, err,
				"an unrepresentable QUIC value must be refused at construction, not narrowed later")
			require.Contains(t, err.Error(), testCase.wantField,
				"the error must name the field that is wrong")
		})
	}
}

// TestTheHysteriaInboundRejectsUnrepresentableQUICBounds is the same contract for the server side.
// The inbound shares the base builder and reaches the pinned hysteria service, so an illegal value
// used to be copied (or ignored) without a diagnostic exactly as on the outbound.
func TestTheHysteriaInboundRejectsUnrepresentableQUICBounds(t *testing.T) {
	for _, testCase := range unrepresentableQUICBounds() {
		t.Run(testCase.name, func(t *testing.T) {
			options := decodeHysteriaInboundOptions(t, testCase.literal)
			_, err := buildInboundQUICOptions(options)
			require.Error(t, err,
				"an unrepresentable QUIC value must be refused at construction, not narrowed later")
			require.Contains(t, err.Error(), testCase.wantField,
				"the error must name the field that is wrong")
		})
	}
}

// TestABelowMinimumInitialIsRefusedAsTheInitialNotAsThePath is the attribution half of the path-size
// refusal.
//
// The detour here PROVES 1232 bytes - enough for a conforming QUIC Initial - so the path is not the
// thing that is wrong. A configured initial of 1000 is refused because quic-go would raise it to
// 1200 regardless of the path, and the error must name initial_packet_size. The previous shape
// clamped first and then judged the result: the clamp kept 1000, the guard read it as "the path
// cannot carry an Initial", and the operator was told to raise a tunnel MTU that was already large
// enough.
func TestABelowMinimumInitialIsRefusedAsTheInitialNotAsThePath(t *testing.T) {
	_, err := buildOutboundQUICOptions(detourContext(map[string]adapter.Endpoint{
		"masque-us": &fixedMTUEndpoint{mtu: 1280},
	}), nil, option.HysteriaOutboundOptions{
		QUICOptions:   option.QUICOptions{InitialPacketSize: 1000},
		DialerOptions: option.DialerOptions{Detour: "masque-us"},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "initial_packet_size")
	require.NotContains(t, err.Error(), "lower tunnel",
		"the path proves 1232 bytes; the refusal must not blame the detour")
}

// TestTheHysteriaConstructorsAcceptRepresentableQUICBounds is the negative control: the shared
// validator must not turn a valid configuration into a startup failure. The values are the exact
// boundaries the validator documents as representable, plus the legacy single-value windows.
func TestTheHysteriaConstructorsAcceptRepresentableQUICBounds(t *testing.T) {
	literal := `{
		"initial_packet_size": 1400,
		"initial_packet_size_ceiling": 1452,
		"stream_receive_window": "1M",
		"connection_receive_window": "2M",
		"max_concurrent_streams": 256,
		"idle_timeout": "30s",
		"keep_alive_period": "10s"
	}`

	outboundOptions := decodeHysteriaOutboundOptions(t, literal)
	quicOptions, err := buildOutboundQUICOptions(context.Background(), nil, outboundOptions)
	require.NoError(t, err)
	require.Equal(t, 1400, quicOptions.InitialPacketSize)
	require.Equal(t, 1452, quicOptions.InitialPacketSizeCeiling)
	require.EqualValues(t, 1024*1024, quicOptions.StreamReceiveWindow)
	require.EqualValues(t, 2*1024*1024, quicOptions.ConnectionReceiveWindow)
	require.Equal(t, 256, quicOptions.MaxConcurrentStreams)

	inboundOptions := decodeHysteriaInboundOptions(t, literal)
	inboundQUICOptions, err := buildInboundQUICOptions(inboundOptions)
	require.NoError(t, err)
	require.Equal(t, 1400, inboundQUICOptions.InitialPacketSize)
	require.Equal(t, 1452, inboundQUICOptions.InitialPacketSizeCeiling)
	require.EqualValues(t, 1024*1024, inboundQUICOptions.StreamReceiveWindow)
	require.Equal(t, 256, inboundQUICOptions.MaxConcurrentStreams)
}

// The inbound had no detour to merge, but it was dropping the operator's
// initial_packet_size_ceiling when it copied the base option set. Its ceiling
// is now forwarded and the preference is clamped to it just like the outbound.
func TestTheHysteriaInboundHonoursOperatorCeiling(t *testing.T) {
	cases := []struct {
		name         string
		initial      int
		ceiling      int
		disablePMTUD bool
		wantInitial  int
		wantCeiling  int
		wantPMTUD    bool
	}{
		{name: "zero keeps library defaults"},
		{name: "ceiling supplies preference", ceiling: 1232, wantInitial: 1232, wantCeiling: 1232},
		{name: "ceiling clamps higher preference", initial: 1400, ceiling: 1232, wantInitial: 1232, wantCeiling: 1232},
		{name: "ceiling keeps lower preference", initial: 1200, ceiling: 1232, wantInitial: 1200, wantCeiling: 1232},
		{name: "explicit higher ceiling", initial: 1232, ceiling: 1300, wantInitial: 1232, wantCeiling: 1300},
		{name: "PMTUD policy is independent", initial: 1400, disablePMTUD: true, wantInitial: 1400, wantPMTUD: true},
		{name: "ceiling and PMTUD policy coexist", initial: 1400, ceiling: 1232, disablePMTUD: true, wantInitial: 1232, wantCeiling: 1232, wantPMTUD: true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			quicOptions, err := buildInboundQUICOptions(option.HysteriaInboundOptions{
				QUICOptions: option.QUICOptions{
					InitialPacketSize:        testCase.initial,
					InitialPacketSizeCeiling: testCase.ceiling,
					DisablePathMTUDiscovery:  testCase.disablePMTUD,
				},
			})
			require.NoError(t, err)
			require.Equal(t, testCase.wantInitial, quicOptions.InitialPacketSize)
			require.Equal(t, testCase.wantCeiling, quicOptions.InitialPacketSizeCeiling)
			require.Equal(t, testCase.wantPMTUD, quicOptions.DisablePathMTUDiscovery)

			config := &quic.Config{}
			qtls.ApplyQUICOptions(config, quicOptions)
			require.EqualValues(t, testCase.wantInitial, config.InitialPacketSize)
			require.EqualValues(t, testCase.wantCeiling, config.InitialPacketSizeCeiling)
			require.Equal(t, testCase.wantPMTUD, config.DisablePathMTUDiscovery)
		})
	}
}
