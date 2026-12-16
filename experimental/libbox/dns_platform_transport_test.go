package libbox

// The platform LocalDNS transport is the FFI seam between the kernel's DNS client and the host's
// resolver. These tests exercise the Go side of the seam: raw Exchange, A/AAAA Lookup, cancellation
// during a request, and the next query on a fresh transport after the canceled one.

import (
	"context"
	"net"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	boxdns "github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport/local"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

type fakeLocalDNSTransport struct {
	raw      bool
	exchange func(ctx context.Context, message []byte) (LocalDNSExchangeResult, error)
	lookup   func(ctx context.Context, network string, domain string) (LocalDNSLookupResult, error)
}

func (f *fakeLocalDNSTransport) Raw() bool {
	return f.raw
}

func (f *fakeLocalDNSTransport) Exchange(ctx context.Context, message []byte) (LocalDNSExchangeResult, error) {
	if f.exchange == nil {
		return LocalDNSExchangeResult{}, context.Canceled
	}
	return f.exchange(ctx, message)
}

func (f *fakeLocalDNSTransport) Lookup(ctx context.Context, network string, domain string) (LocalDNSLookupResult, error) {
	if f.lookup == nil {
		return LocalDNSLookupResult{}, context.Canceled
	}
	return f.lookup(ctx, network, domain)
}

func newPlatformTransportForTest(fake LocalDNSTransport) *platformTransport {
	return &platformTransport{
		iif:               fake,
		preferredResolver: &local.PreferredDomainResolver{},
	}
}

func dnsQuery(t *testing.T, name string, qtype uint16) *mDNS.Msg {
	t.Helper()
	return &mDNS.Msg{
		MsgHdr:   mDNS.MsgHdr{Id: 0x1234},
		Question: []mDNS.Question{{Name: name, Qtype: qtype, Qclass: mDNS.ClassINET}},
	}
}

func packedAAnswer(t *testing.T, query *mDNS.Msg, address net.IP) []byte {
	t.Helper()
	response := &mDNS.Msg{
		MsgHdr: mDNS.MsgHdr{
			Id:       query.Id,
			Response: true,
		},
		Question: query.Question,
		Answer: []mDNS.RR{&mDNS.A{
			Hdr: mDNS.RR_Header{
				Name:   query.Question[0].Name,
				Rrtype: mDNS.TypeA,
				Class:  mDNS.ClassINET,
				Ttl:    60,
			},
			A: address,
		}},
	}
	data, err := response.Pack()
	require.NoError(t, err)
	return data
}

func TestPlatformLocalDNSTransportRawExchange(t *testing.T) {
	query := dnsQuery(t, "raw.example.test.", mDNS.TypeA)
	fake := &fakeLocalDNSTransport{
		raw: true,
		exchange: func(_ context.Context, message []byte) (LocalDNSExchangeResult, error) {
			var request mDNS.Msg
			require.NoError(t, request.Unpack(message))
			require.Equal(t, query.Id, request.Id)
			require.Len(t, request.Question, 1)
			return LocalDNSExchangeResult{
				Message: packedAAnswer(t, &request, net.IPv4(1, 2, 3, 4)),
			}, nil
		},
	}
	transport := newPlatformTransportForTest(fake)

	response, err := transport.Exchange(context.Background(), query)
	require.NoError(t, err)
	require.Len(t, response.Answer, 1)
	a, ok := response.Answer[0].(*mDNS.A)
	require.True(t, ok)
	require.True(t, a.A.Equal(net.IPv4(1, 2, 3, 4)))

	fake.exchange = func(context.Context, []byte) (LocalDNSExchangeResult, error) {
		return LocalDNSExchangeResult{Errno: 13}, nil
	}
	_, err = transport.Exchange(context.Background(), query)
	require.Error(t, err)
	require.ErrorIs(t, err, syscall.Errno(13))

	fake.exchange = func(context.Context, []byte) (LocalDNSExchangeResult, error) {
		return LocalDNSExchangeResult{Rcode: int32(mDNS.RcodeNameError)}, nil
	}
	_, err = transport.Exchange(context.Background(), query)
	require.Error(t, err)
	require.ErrorIs(t, err, boxdns.RcodeError(mDNS.RcodeNameError))
}

func TestPlatformLocalDNSTransportLookupFamilies(t *testing.T) {
	fake := &fakeLocalDNSTransport{
		raw: false,
		lookup: func(_ context.Context, network string, domain string) (LocalDNSLookupResult, error) {
			if network == "ip4" {
				return LocalDNSLookupResult{Addresses: []string{"192.0.2.10"}}, nil
			}
			return LocalDNSLookupResult{Addresses: []string{"2001:db8::10"}}, nil
		},
	}
	transport := newPlatformTransportForTest(fake)

	v4, err := transport.Exchange(context.Background(), dnsQuery(t, "lookup.example.test.", mDNS.TypeA))
	require.NoError(t, err)
	require.Len(t, v4.Answer, 1)
	require.True(t, v4.Answer[0].(*mDNS.A).A.Equal(net.IPv4(192, 0, 2, 10)))

	v6, err := transport.Exchange(context.Background(), dnsQuery(t, "lookup.example.test.", mDNS.TypeAAAA))
	require.NoError(t, err)
	require.Len(t, v6.Answer, 1)
	require.Equal(t, "2001:db8::10", v6.Answer[0].(*mDNS.AAAA).AAAA.String())

	_, err = transport.Exchange(context.Background(), dnsQuery(t, "lookup.example.test.", mDNS.TypeMX))
	require.Error(t, err)
}

func TestPlatformLocalDNSTransportCancellationAndRecovery(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	query := dnsQuery(t, "cancel.example.test.", mDNS.TypeA)
	started := make(chan struct{})
	fake := &fakeLocalDNSTransport{
		raw: true,
		exchange: func(requestCtx context.Context, _ []byte) (LocalDNSExchangeResult, error) {
			close(started)
			<-requestCtx.Done()
			return LocalDNSExchangeResult{}, requestCtx.Err()
		},
	}
	transport := newPlatformTransportForTest(fake)

	var callbackCount atomic.Int32
	result := make(chan error, 1)
	transport.ExchangeAsync(ctx, query, func(_ *mDNS.Msg, err error) {
		callbackCount.Add(1)
		result <- err
	})
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the fake resolver request never started")
	}
	cancel()
	select {
	case err := <-result:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(5 * time.Second):
		t.Fatal("the canceled request never completed")
	}
	time.Sleep(20 * time.Millisecond)
	require.EqualValues(t, 1, callbackCount.Load(), "a canceled request must complete exactly once")

	// A fresh transport, as a restarted service would create, must still answer its first query.
	freshQuery := dnsQuery(t, "fresh.example.test.", mDNS.TypeA)
	fresh := newPlatformTransportForTest(&fakeLocalDNSTransport{
		raw: true,
		exchange: func(_ context.Context, message []byte) (LocalDNSExchangeResult, error) {
			var request mDNS.Msg
			require.NoError(t, request.Unpack(message))
			return LocalDNSExchangeResult{Message: packedAAnswer(t, &request, net.IPv4(198, 51, 100, 7))}, nil
		},
	})
	response, err := fresh.Exchange(context.Background(), freshQuery)
	require.NoError(t, err)
	require.Len(t, response.Answer, 1)
	require.True(t, response.Answer[0].(*mDNS.A).A.Equal(net.IPv4(198, 51, 100, 7)))
}
