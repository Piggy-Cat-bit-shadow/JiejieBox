package device

import (
	"testing"

	"github.com/sagernet/sing-tun"
)

func TestNewGoStackOptionsUDPNatPacketQueueCapacity(t *testing.T) {
	for _, test := range []struct {
		name    string
		options Options
		want    int
	}{
		{name: "default-zero", options: Options{}, want: 0},
		{name: "non-system-explicit-128", options: Options{UDPNatPacketQueueCapacity: 128}, want: 128},
		{name: "non-system-explicit-512", options: Options{UDPNatPacketQueueCapacity: 512}, want: 512},
		{name: "system-forces-zero", options: Options{System: true, UDPNatPacketQueueCapacity: 512}, want: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := newGoStackOptions(test.options, nil).UDPNatPacketQueueCapacity
			if got != test.want {
				t.Fatalf("StackOptions.UDPNatPacketQueueCapacity = %d, want %d", got, test.want)
			}
		})
	}
	if tun.DefaultUDPNatPacketQueueCapacity != 64 {
		t.Fatalf("sing-tun default packet queue capacity = %d, want 64", tun.DefaultUDPNatPacketQueueCapacity)
	}
}
