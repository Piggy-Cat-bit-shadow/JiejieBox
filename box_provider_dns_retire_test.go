package box_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

// TestDNSDependencyDoesNotPinSameNamedProviderGenerations is the real-Box regression for the
// outbound-retirement namespace bug. A DNS server's domain_resolver names a resolver TAG. When
// that resolver tag happens to equal a provider node's outbound tag p/n, the old code treated the
// DNS-to-DNS edge as an outbound reference and kept every replaced generation open. Only the
// transport's actual outbound detour (ReferencesOf's first group) may pin an old outbound.
func TestDNSDependencyDoesNotPinSameNamedProviderGenerations(t *testing.T) {
	for _, dnsTag := range []string{"separate-tag", "p/n"} {
		t.Run(dnsTag, func(t *testing.T) {
			var port atomic.Int64
			port.Store(1080)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = fmt.Fprintf(w, `{"outbounds":[{"type":"socks","tag":"n","server":"127.0.0.1","server_port":%d,"version":"5"}]}`, port.Load())
			}))
			t.Cleanup(server.Close)
			instance, ctx := newProviderLifecycleBox(t, `{
				"log":{"disabled":true},
				"providers":[{"type":"remote","tag":"p","url":`+strconv.Quote(server.URL+"/sub")+`,"update_interval":"24h"}],
				"outbounds":[{"type":"selector","tag":"pick","providers":["p"]},{"type":"direct","tag":"direct"}],
				"route":{"final":"direct"},
				"dns":{"servers":[{"type":"local","tag":`+strconv.Quote(dnsTag)+`},
					{"type":"udp","tag":"test-dns","server":"resolver.example","domain_resolver":`+strconv.Quote(dnsTag)+`}]}
			}`)
			require.NoError(t, instance.Start())
			group := outboundGroup(t, instance, "pick")
			waitForGroupMembers(t, group, "p/n")
			provider := providerByTag(t, ctx, "p")
			manager := instance.Outbound().(adapter.OutboundLeaseManager)
			var old []adapter.Outbound
			for i := 0; i < 3; i++ {
				prior := group.Selected("tcp")
				old = append(old, prior)
				port.Add(1)
				require.NoError(t, updateProvider(t, provider))
				current, ok := instance.Outbound().Outbound("p/n")
				require.True(t, ok)
				require.NotSame(t, prior, current)
				require.Same(t, current, group.Selected("tcp"))
			}
			retained := 0
			for _, prior := range old {
				if release, ok := manager.AcquireOutbound(prior); ok {
					retained++
					release()
				}
			}
			require.Zero(t, retained, "retired provider objects still leaseable after three successful replacements")
		})
	}
}
