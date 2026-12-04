//go:build with_tailscale

package tailscale

import (
	"net/netip"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-tun/gtcpip/header"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	tsTUN "github.com/sagernet/tailscale/net/tstun"
	"github.com/sagernet/tailscale/types/ipproto"
	"github.com/sagernet/tailscale/wgengine/filter"
)

func (t *Endpoint) PreMatchFlow(network string, destination netip.Addr) adapter.PreMatchAction {
	return adapter.PreMatchFlow
}

func (t *Endpoint) PortAddresses() (netip.Addr, netip.Addr) {
	if !t.started.Load() {
		return netip.Addr{}, netip.Addr{}
	}
	return t.server.TailscaleIPs()
}

func (t *Endpoint) PortMTU() uint32 {
	if t.systemInterface {
		return t.systemInterfaceMTU
	}
	return uint32(tsTUN.DefaultTUNMTU())
}

func (t *Endpoint) UpstreamPort() any {
	if !t.started.Load() {
		return nil
	}
	return t.stack
}

func (t *Endpoint) JudgeFlow(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	inet4Address, inet6Address := t.PortAddresses()
	if destination.Addr() == inet4Address || destination.Addr() == inet6Address {
		if t.systemInterface {
			return tun.FlowVerdict{Action: tun.ActionAccept}
		}
		return adapter.JudgeHostFlow(t.ctx, t.network, t.logger, network, source, destination)
	}
	if t.started.Load() {
		tsFilter := t.wgEngine.GetFilter()
		if tsFilter != nil {
			var (
				ipProto         ipproto.Proto
				destinationPort uint16
			)
			switch network {
			case uint8(header.TCPProtocolNumber):
				ipProto = ipproto.TCP
				destinationPort = destination.Port()
			case uint8(header.UDPProtocolNumber):
				ipProto = ipproto.UDP
				destinationPort = destination.Port()
			case uint8(header.ICMPv4ProtocolNumber):
				ipProto = ipproto.ICMPv4
			case uint8(header.ICMPv6ProtocolNumber):
				ipProto = ipproto.ICMPv6
			}
			switch tsFilter.Check(source.Addr(), destination.Addr(), destinationPort, ipProto) {
			case filter.Drop:
				return tun.FlowVerdict{Action: tun.ActionReject}
			case filter.DropSilently:
				return tun.FlowVerdict{Action: tun.ActionDrop}
			}
		}
	}
	return adapter.JudgeFlow(t.router, adapter.InboundContext{Inbound: t.Tag(), InboundType: t.Type()}, network, source, destination, firstPacket)
}

func (t *Endpoint) NewDNSPacket(payload []byte, source M.Socksaddr, destination M.Socksaddr, writer N.PacketWriter) {
	ctx := log.ContextWithNewID(t.ctx)
	var metadata adapter.InboundContext
	metadata.Inbound = t.Tag()
	metadata.InboundType = t.Type()
	metadata.Network = N.NetworkUDP
	metadata.Source = source
	metadata.Destination = destination
	metadata.Protocol = C.ProtocolDNS
	t.logger.InfoContext(ctx, "inbound DNS packet from ", source)
	t.router.HijackDNSPacket(ctx, payload, writer, metadata)
}

func (t *Endpoint) AttachReturn(returnPath tun.Return) error {
	t.returnAccess.Lock()
	defer t.returnAccess.Unlock()
	if t.returnPath == returnPath {
		return nil
	}
	if t.returnPath != nil {
		return E.New("return path already attached")
	}
	err := t.wgEngine.SetReturnPath(returnPath)
	if err != nil {
		return err
	}
	t.returnPath = returnPath
	return nil
}

func (t *Endpoint) DetachReturn(returnPath tun.Return) error {
	t.returnAccess.Lock()
	defer t.returnAccess.Unlock()
	if t.returnPath == nil || t.returnPath != returnPath {
		return nil
	}
	// The engine has to be told, not only this record. Upstream's SetReturnPath has no "clear"
	// form - it dereferences the path in ReturnHeadroom, so nil panics - and the wrapper offers
	// every decrypted batch to whatever it last stored. Leaving the engine alone therefore kept
	// handing packets to the object the dispatcher had just released: DetachReturn cleared the
	// record while the engine kept the reference, which is the opposite of what the tun.Return
	// contract promises (WireGuard's own DetachReturn stops delivery immediately).
	//
	// So a detach installs a sink instead of the old path. It reports the whole batch as
	// unconsumed, exactly like a dispatcher that has already closed (flow_dispatch returns the
	// batch unchanged), so only the ownership changes - not what happens to the packets.
	// The engine has to be told, not only this record. Upstream's SetReturnPath has no "clear"
	// form - it dereferences the path in ReturnHeadroom, so nil panics - and the wrapper offers
	// every decrypted batch to whatever it last stored. Leaving the engine alone therefore kept
	// handing packets to the object the dispatcher had just released: DetachReturn cleared the
	// record while the engine kept the reference, which is the opposite of what the tun.Return
	// contract promises (WireGuard's own DetachReturn stops delivery immediately).
	//
	// So a detach installs a sink instead of the old path. It reports the whole batch as
	// unconsumed, exactly like a dispatcher that has already closed (flow_dispatch returns the
	// batch unchanged), so only the ownership changes - not what happens to the packets.
	err := t.wgEngine.SetReturnPath(detachedReturnPath{})
	if err != nil {
		return err
	}
	t.returnPath = nil
	return nil
}

// detachedReturnPath is what the engine holds after a return path is detached: it has no owner to
// call back into, and its geometry is valid for the wrapper's headroom check.
type detachedReturnPath struct{}

func (detachedReturnPath) ReturnHeadroom() int { return 0 }

// ReturnPackets reports the batch as unconsumed, which is the closed-dispatcher semantics the
// previously still-attached object produced.
func (detachedReturnPath) ReturnPackets(packets [][]byte) [][]byte { return packets }

func (t *Endpoint) WritePackets(packets [][]byte) error {
	if !t.started.Load() {
		return E.New("Tailscale is not ready yet")
	}
	t.lastActivity.Store(time.Now().UnixNano())
	t.requestResume()
	unmatched, err := t.wgEngine.InputPackets(packets)
	if err != nil || len(unmatched) == 0 {
		return err
	}
	t.returnAccess.Lock()
	returnPath := t.returnPath
	t.returnAccess.Unlock()
	if returnPath == nil {
		return nil
	}
	headroom := returnPath.ReturnHeadroom()
	inet4Address, inet6Address := t.PortAddresses()
	var replies [][]byte
	for _, packet := range unmatched {
		source := inet4Address
		if header.IPVersion(packet) == header.IPv6Version {
			source = inet6Address
		}
		reply, replyOk := tun.BuildICMPError(packet, tun.ICMPErrorNoRoute, source, 0, headroom)
		if replyOk {
			replies = append(replies, reply)
		}
	}
	if len(replies) > 0 {
		returnPath.ReturnPackets(replies)
	}
	return nil
}
