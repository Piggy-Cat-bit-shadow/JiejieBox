//go:build go1.24

package tls

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/pem"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	aTLS "github.com/sagernet/sing/common/tls"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/filemanager"

	mDNS "github.com/miekg/dns"
	"golang.org/x/crypto/cryptobyte"
)

func parseECHClientConfig(ctx context.Context, clientConfig ECHCapableConfig, options option.OutboundTLSOptions) (Config, error) {
	var echConfig []byte
	if len(options.ECH.Config) > 0 {
		echConfig = []byte(strings.Join(options.ECH.Config, "\n"))
	} else if options.ECH.ConfigPath != "" {
		content, err := filemanager.ReadFile(ctx, options.ECH.ConfigPath)
		if err != nil {
			return nil, E.Cause(err, "read ECH config")
		}
		echConfig = content
	}
	//nolint:staticcheck
	if options.ECH.PQSignatureSchemesEnabled || options.ECH.DynamicRecordSizingDisabled {
		return nil, E.New("legacy ECH options are deprecated in sing-box 1.12.0 and removed in sing-box 1.13.0")
	}
	if len(echConfig) > 0 {
		block, rest := pem.Decode(echConfig)
		if block == nil || block.Type != "ECH CONFIGS" || len(rest) > 0 {
			return nil, E.New("invalid ECH configs pem")
		}
		clientConfig.SetECHConfigList(block.Bytes)
		return clientConfig, nil
	} else {
		return &ECHClientConfig{
			ECHCapableConfig: clientConfig,
			cache:            newECHConfigCache(),
			dnsRouter:        service.FromContext[adapter.DNSRouter](ctx),
			queryServerName:  options.ECH.QueryServerName,
		}, nil
	}
}

func parseECHServerConfig(ctx context.Context, options option.InboundTLSOptions, tlsConfig *tls.Config, echKeyPath *string) error {
	if len(options.ECH.Key) > 0 && options.ECH.KeyPath != "" {
		return E.New("ech.key is conflict with ech.key_path")
	}
	var echKey []byte
	if len(options.ECH.Key) > 0 {
		echKey = []byte(strings.Join(options.ECH.Key, "\n"))
	} else if options.ECH.KeyPath != "" {
		content, err := filemanager.ReadFile(ctx, options.ECH.KeyPath)
		if err != nil {
			return E.Cause(err, "read ECH keys")
		}
		echKey = content
		*echKeyPath = options.ECH.KeyPath
	} else {
		return E.New("missing ECH keys")
	}
	echKeys, err := parseECHKeys(echKey)
	if err != nil {
		return E.Cause(err, "parse ECH keys")
	}
	tlsConfig.EncryptedClientHelloKeys = echKeys
	//nolint:staticcheck
	if options.ECH.PQSignatureSchemesEnabled || options.ECH.DynamicRecordSizingDisabled {
		return E.New("legacy ECH options are deprecated in sing-box 1.12.0 and removed in sing-box 1.13.0")
	}
	return nil
}

func (c *STDServerConfig) setECHServerConfig(echKey []byte) error {
	echKeys, err := parseECHKeys(echKey)
	if err != nil {
		return err
	}
	c.access.Lock()
	config := c.config.Clone()
	config.EncryptedClientHelloKeys = echKeys
	c.config = config
	c.access.Unlock()
	return nil
}

func parseECHKeys(echKey []byte) ([]tls.EncryptedClientHelloKey, error) {
	block, _ := pem.Decode(echKey)
	if block == nil || block.Type != "ECH KEYS" {
		return nil, E.New("invalid ECH keys pem")
	}
	echKeys, err := UnmarshalECHKeys(block.Bytes)
	if err != nil {
		return nil, E.Cause(err, "parse ECH keys")
	}
	return echKeys, nil
}

// ECHClientConfig is the dynamic ECH config: the ECH config list is not configured
// here, it is resolved from the HTTPS RR of the query name before the first
// handshake and then cached for the TTL of that answer.
//
// # Why the cache is shared between clones
//
// Every dial site that takes a dynamic ECH config clones it per connection
// (common/httpclient's dialTLS and the gRPC credentials). If the clone started
// with no memory, one dial would cost one HTTPS-RR lookup, which is the defect
// DC-01 recorded: the clone dropped lastTTL and asked DNS again. The resolved
// answer therefore lives in a cache the clones share, and the per-object fields
// below are the clone's own snapshot of it, so the common case (a clone taken from
// a config that already resolved its name) does not even take the cache lock.
//
// # Why it is keyed by query name
//
// A clone may be retargeted at another destination before its handshake
// (dialTLS rewrites the server name when the config has none). The answer that
// belongs to the old name must not be handed to the new one, so every entry is
// keyed by the name the query would use - query_server_name when set, the server
// name otherwise.
type ECHClientConfig struct {
	ECHCapableConfig
	access          sync.Mutex
	cache           *echConfigCache
	dnsRouter       adapter.DNSRouter
	queryServerName string

	// configList is the list resolved for listQueryName, and lastTTL/lastUpdate say
	// when the HTTPS-RR answer that produced it expires. Clone copies all of them.
	configList    []byte
	listQueryName string
	lastTTL       time.Duration
	lastUpdate    time.Time
}

// echRetryConfigListKey carries the list a peer supplied in an ECH rejection to
// exactly one handshake: the redial that follows the rejection. It travels in that
// dial's context, not on the shared config, so a concurrent dial cannot consume it
// and a TTL=0 answer cannot send the redial back to DNS (TP-P1-02).
type echRetryConfigListKey struct{}

// echConfigCacheLimit bounds the cache. The key is a DNS query name, so a config
// whose server name is rewritten per destination would otherwise keep one entry
// per destination forever.
const echConfigCacheLimit = 64

type echCacheEntry struct {
	configList []byte
	ttl        time.Duration
	updatedAt  time.Time
}

func (e echCacheEntry) fresh(now time.Time) bool {
	return len(e.configList) > 0 && e.ttl > 0 && now.Sub(e.updatedAt) <= e.ttl
}

// echConfigFlight is one in-progress HTTPS-RR lookup. Concurrent dials for the same
// name wait on it instead of asking DNS once per connection.
type echConfigFlight struct {
	done  chan struct{}
	entry echCacheEntry
	err   error
}

// echConfigCache holds the HTTPS-RR answers resolved for one dynamic ECH config,
// keyed by query name and shared by every clone of it.
type echConfigCache struct {
	access  sync.Mutex
	entries map[string]echCacheEntry
	flights map[string]*echConfigFlight
}

func newECHConfigCache() *echConfigCache {
	return &echConfigCache{
		entries: make(map[string]echCacheEntry),
		flights: make(map[string]*echConfigFlight),
	}
}

// entryFor returns a fresh answer for queryName, resolving it if needed. One lookup
// runs per name at a time; the others wait for its result instead of querying DNS.
// Failures are not cached: a name that could not be resolved is retried on the next
// dial, as before.
func (c *echConfigCache) entryFor(ctx context.Context, dnsRouter adapter.DNSRouter, queryName string) (echCacheEntry, error) {
	if dnsRouter == nil {
		return echCacheEntry{}, E.New("missing dns router for ECH config")
	}
	now := time.Now()
	c.access.Lock()
	if entry, loaded := c.entries[queryName]; loaded && entry.fresh(now) {
		c.access.Unlock()
		return entry, nil
	}
	if flight, loaded := c.flights[queryName]; loaded {
		c.access.Unlock()
		select {
		case <-flight.done:
			return flight.entry, flight.err
		case <-ctx.Done():
			return echCacheEntry{}, ctx.Err()
		}
	}
	flight := &echConfigFlight{done: make(chan struct{})}
	c.flights[queryName] = flight
	c.access.Unlock()

	entry, err := fetchECHConfigList(ctx, dnsRouter, queryName)
	flight.entry, flight.err = entry, err
	c.access.Lock()
	delete(c.flights, queryName)
	if err == nil {
		c.storeLocked(queryName, entry)
	}
	c.access.Unlock()
	close(flight.done)
	return entry, err
}

// replaceConfigList overwrites the cached answer for queryName with a list a peer
// supplied in an ECH rejection, keeping the HTTPS-RR answer's expiry. Returning
// false means there is no cached answer to correct, and the caller keeps the list
// on its own object.
func (c *echConfigCache) replaceConfigList(queryName string, configList []byte) bool {
	c.access.Lock()
	defer c.access.Unlock()
	entry, loaded := c.entries[queryName]
	if !loaded {
		return false
	}
	entry.configList = append([]byte(nil), configList...)
	c.entries[queryName] = entry
	return true
}

// storeLocked inserts one answer, dropping expired entries (and then the oldest one)
// when the cache is full. The caller holds c.access.
func (c *echConfigCache) storeLocked(queryName string, entry echCacheEntry) {
	if len(c.entries) >= echConfigCacheLimit {
		now := time.Now()
		for name, cached := range c.entries {
			if !cached.fresh(now) {
				delete(c.entries, name)
			}
		}
	}
	if len(c.entries) >= echConfigCacheLimit {
		oldestName := ""
		var oldestUpdate time.Time
		for name, cached := range c.entries {
			if oldestName == "" || cached.updatedAt.Before(oldestUpdate) {
				oldestName = name
				oldestUpdate = cached.updatedAt
			}
		}
		delete(c.entries, oldestName)
	}
	c.entries[queryName] = entry
}

func fetchECHConfigList(ctx context.Context, dnsRouter adapter.DNSRouter, queryServerName string) (echCacheEntry, error) {
	message := &mDNS.Msg{
		MsgHdr: mDNS.MsgHdr{
			RecursionDesired: true,
		},
		Question: []mDNS.Question{
			{
				Name:   mDNS.Fqdn(queryServerName),
				Qtype:  mDNS.TypeHTTPS,
				Qclass: mDNS.ClassINET,
			},
		},
	}
	response, err := dnsRouter.Exchange(ctx, message, adapter.DNSQueryOptions{})
	if err != nil {
		return echCacheEntry{}, E.Cause(err, "fetch ECH config list")
	}
	if response.Rcode != mDNS.RcodeSuccess {
		return echCacheEntry{}, E.Cause(dns.RcodeError(response.Rcode), "fetch ECH config list")
	}
	for _, rr := range response.Answer {
		resource, isHTTPS := rr.(*mDNS.HTTPS)
		if !isHTTPS {
			continue
		}
		for _, value := range resource.Value {
			if value.Key().String() != "ech" {
				continue
			}
			echConfigList, err := base64.StdEncoding.DecodeString(value.String())
			if err != nil {
				return echCacheEntry{}, E.Cause(err, "decode ECH config")
			}
			return echCacheEntry{
				configList: echConfigList,
				ttl:        time.Duration(rr.Header().Ttl) * time.Second,
				updatedAt:  time.Now(),
			}, nil
		}
	}
	return echCacheEntry{}, E.New("no ECH config found in DNS records")
}

func (s *ECHClientConfig) ClientHandshake(ctx context.Context, conn net.Conn) (aTLS.Conn, error) {
	tlsConn, err := s.fetchAndHandshake(ctx, conn)
	if err != nil {
		return nil, err
	}
	err = tlsConn.HandshakeContext(ctx)
	if err != nil {
		return nil, err
	}
	return tlsConn, nil
}

func (s *ECHClientConfig) fetchAndHandshake(ctx context.Context, conn net.Conn) (aTLS.Conn, error) {
	s.access.Lock()
	defer s.access.Unlock()
	configList, err := s.resolvedConfigList(ctx)
	if err != nil {
		return nil, err
	}
	// The resolved list goes onto a snapshot, not onto the embedded config: one
	// config may serve concurrent dials, and crypto/tls reads the ECH list from it
	// while a handshake runs. Rewriting the shared config here would race with the
	// handshake of another connection.
	snapshot, isECH := s.ECHCapableConfig.Clone().(ECHCapableConfig)
	if !isECH {
		return nil, E.New("clone of the ECH capable config is not ECH capable")
	}
	snapshot.SetECHConfigList(configList)
	return snapshot.Client(conn)
}

// resolvedConfigList returns the list the next handshake must use. The caller holds
// s.access.
func (s *ECHClientConfig) resolvedConfigList(ctx context.Context) ([]byte, error) {
	queryName := s.queryName()
	// A peer-supplied retry list is bound to the redial that follows the rejection.
	// It outranks DNS for exactly one handshake: a TTL=0 answer is never fresh, so
	// going through the cache here would ask DNS again and could hand the retry the
	// very list the peer just rejected (TP-P1-02). The DNS snapshot fields are left
	// untouched, so a later independent dial still obeys the HTTPS-RR TTL.
	if retryList, bound := ctx.Value(echRetryConfigListKey{}).([]byte); bound && len(retryList) > 0 {
		s.configList = retryList
		s.listQueryName = queryName
		return retryList, nil
	}
	now := time.Now()
	if len(s.configList) > 0 && s.listQueryName == queryName && s.lastTTL > 0 && now.Sub(s.lastUpdate) <= s.lastTTL {
		return s.configList, nil
	}
	entry, err := s.cache.entryFor(ctx, s.dnsRouter, queryName)
	if err != nil {
		return nil, err
	}
	s.configList = entry.configList
	s.listQueryName = queryName
	s.lastTTL = entry.ttl
	s.lastUpdate = entry.updatedAt
	return s.configList, nil
}

// queryName is the name the HTTPS RR is requested for: query_server_name when the
// options pin one, the server name otherwise. The caller holds s.access.
func (s *ECHClientConfig) queryName() string {
	if s.queryServerName != "" {
		return s.queryServerName
	}
	return s.ECHCapableConfig.ServerName()
}

func (s *ECHClientConfig) ServerName() string {
	s.access.Lock()
	defer s.access.Unlock()
	return s.ECHCapableConfig.ServerName()
}

func (s *ECHClientConfig) SetServerName(serverName string) {
	s.access.Lock()
	defer s.access.Unlock()
	s.ECHCapableConfig.SetServerName(serverName)
}

func (s *ECHClientConfig) ECHConfigList() []byte {
	s.access.Lock()
	defer s.access.Unlock()
	return s.configList
}

// SetECHConfigList installs a config list explicitly. Its producer is the ECH retry
// path: the peer rejected the cached list and supplied the one it accepts. The list
// becomes the answer for the current query name, including for later clones, so the
// next per-dial clone does not resurrect the rejected list from the still-fresh DNS
// answer. The redial itself gets the list through its context
// (echRetryConfigListKey), so this write is only the fallback for later dials.
func (s *ECHClientConfig) SetECHConfigList(configList []byte) {
	s.access.Lock()
	defer s.access.Unlock()
	s.installConfigList(s.queryName(), configList)
}

func (s *ECHClientConfig) installConfigList(queryName string, configList []byte) {
	s.configList = append([]byte(nil), configList...)
	s.listQueryName = queryName
	s.cache.replaceConfigList(queryName, s.configList)
}

// applyECHRetryConfigList installs a config list a peer supplied in an ECH
// rejection. kTLS wraps the TLS config, so the capability is looked through.
func applyECHRetryConfigList(config Config, configList []byte) bool {
	if ktlsConfig, isKTLS := config.(*KTLSClientConfig); isKTLS {
		return applyECHRetryConfigList(ktlsConfig.Config, configList)
	}
	echConfig, isECH := config.(ECHCapableConfig)
	if !isECH {
		return false
	}
	echConfig.SetECHConfigList(configList)
	return true
}

// Clone copies the resolved answer, including its TTL, so a per-dial clone taken
// after a handshake reuses it without touching the cache. The cache itself is the
// same object, so a clone taken before any handshake also avoids a second lookup
// when a concurrent dial resolves the name first.
func (s *ECHClientConfig) Clone() Config {
	s.access.Lock()
	defer s.access.Unlock()
	return &ECHClientConfig{
		ECHCapableConfig: s.ECHCapableConfig.Clone().(ECHCapableConfig),
		cache:            s.cache,
		dnsRouter:        s.dnsRouter,
		queryServerName:  s.queryServerName,
		configList:       append([]byte(nil), s.configList...),
		listQueryName:    s.listQueryName,
		lastTTL:          s.lastTTL,
		lastUpdate:       s.lastUpdate,
	}
}

func UnmarshalECHKeys(raw []byte) ([]tls.EncryptedClientHelloKey, error) {
	var keys []tls.EncryptedClientHelloKey
	rawString := cryptobyte.String(raw)
	for !rawString.Empty() {
		var key tls.EncryptedClientHelloKey
		if !rawString.ReadUint16LengthPrefixed((*cryptobyte.String)(&key.PrivateKey)) {
			return nil, E.New("error parsing private key")
		}
		if !rawString.ReadUint16LengthPrefixed((*cryptobyte.String)(&key.Config)) {
			return nil, E.New("error parsing config")
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return nil, E.New("empty ECH keys")
	}
	return keys, nil
}
