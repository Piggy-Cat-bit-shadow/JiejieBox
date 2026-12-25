package remote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/provider"
	"github.com/sagernet/sing-box/common/artifact"
	"github.com/sagernet/sing-box/common/buildgate"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/resourceguard"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/provider/parser"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/filemanager"
)

func RegisterProvider(registry *provider.Registry) {
	provider.Register[option.ProviderRemoteOptions](registry, C.ProviderTypeRemote, NewProviderRemote)
}

const (
	// defaultFetchTimeout bounds one subscription download, including reading the body. It is the
	// difference between "this airport is slow" and "this provider silently stopped updating".
	defaultFetchTimeout = 30 * time.Second
	// defaultMaxDocumentSize is a safety limit for an untrusted document, not a product limit: a
	// few thousand nodes fit well below it, while an endless or decompression-bomb body does not.
	defaultMaxDocumentSize = 10 << 20
)

var _ adapter.Provider = (*ProviderRemote)(nil)

type ProviderRemote struct {
	provider.Adapter
	ctx              context.Context
	fetchAccess      sync.Mutex
	workers          sync.WaitGroup
	cancel           context.CancelFunc
	logger           log.ContextLogger
	outbound         adapter.OutboundManager
	provider         adapter.ProviderManager
	cacheFile        adapter.CacheFile
	httpClient       *http.Client
	infoMu           sync.RWMutex
	lastEtag         string
	lastOutOpts      []option.Outbound
	lastUpdated      time.Time
	subscriptionInfo adapter.SubscriptionInfo
	ticker           *time.Ticker
	updating         atomic.Bool
	// pendingRecovery is true while the provider is not known to be consistent: an apply reached
	// UpdateNodes (node failures), UpdateGroups failed, or storePublishedDocument could not save
	// every part of the same response (artifact snapshot, path cache, cachefile, metadata/ETag).
	// While it is set, the next refresh omits If-None-Match and fetches the server's current body
	// unconditionally, so the body and the validator that are stored afterwards come from the
	// SAME response (see fetchReport). A 304 answer to that unconditional request is refused
	// without storing anything. It is cleared only after a document is applied AND every store
	// step of that same response succeeded. Guarded by fetchAccess; the startup restore runs
	// before any fetch worker starts.
	pendingRecovery bool

	// Application report state (C03). The revision counters are separate so an attempt can be
	// counted without claiming a document was applied.
	requestedRevision atomic.Uint64
	appliedRevision   atomic.Uint64
	reportAccess      sync.Mutex
	lastReport        *ApplyReport

	httpClientOptions *option.HTTPClientOptions
	downloadDetour    string
	url               string
	// artifactStore keeps the exact node snapshot a configuration used, so a recovery can pin it
	// instead of accepting whatever the subscription serves now.
	artifactStore *artifact.Store
	artifactKey   string
	artifactLease *artifact.Version
	// logURL is the subscription URL with its credentials, query and fragment removed, so a token
	// in a query parameter never reaches the log. The raw s.url is used only for the request.
	logURL         string
	hostIsDomain   bool
	urlHash        [32]byte
	path           string
	initialPath    string
	userAgent      string
	updateInterval time.Duration
	// fetchTimeout bounds one download INCLUDING reading the body. Without it a server that accepts
	// the connection and then stalls would block the refresh worker forever: no later refresh could
	// run (the updating flag stays set) and the provider would silently stop updating.
	fetchTimeout time.Duration
	// maxDocumentSize bounds the policy document read into memory. It is a safety limit for
	// untrusted input, not a product limit; a real node list is far below it.
	maxDocumentSize int64
	exclude         *regexp.Regexp
	include         *regexp.Regexp

	overrideDialer *option.OverrideDialerOptions
}

func NewProviderRemote(ctx context.Context, router adapter.Router, logFactory log.Factory, tag string, options option.ProviderRemoteOptions) (adapter.Provider, error) {
	if options.URL == "" {
		return nil, E.New("provider URL is required")
	}
	parsedURL, err := url.Parse(options.URL)
	if err != nil {
		return nil, E.Cause(err, "provider URL is not a valid URL")
	}
	switch parsedURL.Scheme {
	case "http", "https":
	default:
		return nil, E.New("provider URL must use http or https, got ", strconv.Quote(parsedURL.Scheme))
	}
	if parsedURL.Host == "" {
		return nil, E.New("provider URL has no host: ", redactedURL(parsedURL))
	}
	if options.Path != "" && options.InitialPath != "" {
		return nil, E.New("provider path and initial_path are mutually exclusive")
	}
	var (
		path        string
		initialPath string
	)
	if options.Path != "" {
		path = filemanager.BasePath(ctx, options.Path)
		path, _ = filepath.Abs(path)
	}
	if options.InitialPath != "" {
		initialPath = filemanager.BasePath(ctx, options.InitialPath)
		initialPath, _ = filepath.Abs(initialPath)
	}
	if path != "" {
		info, err := filemanager.Stat(ctx, path)
		if err == nil && info.IsDir() {
			return nil, E.New("provider path is a directory: ", path)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, E.Cause(err, "check provider path")
		}
	}
	if initialPath != "" {
		info, err := filemanager.Stat(ctx, initialPath)
		if err == nil && info.IsDir() {
			return nil, E.New("provider initial_path is a directory: ", initialPath)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, E.Cause(err, "check provider initial_path")
		}
	}
	updateInterval := time.Duration(options.UpdateInterval)
	if updateInterval <= 0 {
		updateInterval = 24 * time.Hour
	}
	if updateInterval < time.Hour {
		updateInterval = time.Hour
	}
	if options.UserAgent != "" && options.HTTPClient != nil && !options.HTTPClient.IsEmpty() {
		return nil, E.New("user_agent conflicts with http_client: configure User-Agent via http_client.headers instead")
	}
	var userAgent string
	if options.UserAgent == "" {
		userAgent = "sing-box " + C.Version
	} else {
		userAgent = options.UserAgent
	}
	ctx, cancel := context.WithCancel(ctx)
	outbound := service.FromContext[adapter.OutboundManager](ctx)
	logger := logFactory.NewLogger(F.ToString("provider/remote", "[", tag, "]"))
	providerURL := options.URL
	return &ProviderRemote{
		Adapter:  provider.NewAdapter(ctx, router, outbound, logFactory, logger, tag, C.ProviderTypeRemote, options.HealthCheck),
		ctx:      ctx,
		cancel:   cancel,
		logger:   logger,
		outbound: outbound,
		provider: service.FromContext[adapter.ProviderManager](ctx),

		httpClientOptions: options.HTTPClient,
		url:               providerURL,
		logURL:            redactedURL(parsedURL),
		hostIsDomain:      parsedURL.Hostname() != "" && net.ParseIP(parsedURL.Hostname()) == nil,
		urlHash:           sha256.Sum256([]byte(providerURL)),
		path:              path,
		initialPath:       initialPath,
		userAgent:         userAgent,
		updateInterval:    updateInterval,
		fetchTimeout:      defaultFetchTimeout,
		maxDocumentSize:   defaultMaxDocumentSize,
		exclude:           options.Exclude.Build(),
		include:           options.Include.Build(),

		overrideDialer: options.OverrideDialer,

		//nolint:staticcheck
		downloadDetour: options.DownloadDetour,
	}, nil
}

func (s *ProviderRemote) referenceSet() *artifact.ReferenceSet {
	return service.FromContext[*artifact.ReferenceSet](s.ctx)
}

// openArtifactStore prepares the per-Box snapshot store for this provider.
func (s *ProviderRemote) openArtifactStore() {
	base := filemanager.BasePath(s.ctx, "")
	if base == "" {
		return
	}
	store, err := artifact.Open(filepath.Join(base, "provider-artifacts"))
	if err != nil {
		s.logger.Warn(E.Cause(err, "open provider artifact store"))
		return
	}
	s.artifactStore = store
	s.artifactKey = providerArtifactKey(s.Tag(), s.url)
}

func providerArtifactKey(tag string, source string) string {
	name := strings.Map(func(character rune) rune {
		switch {
		case character >= 'a' && character <= 'z',
			character >= 'A' && character <= 'Z',
			character >= '0' && character <= '9',
			character == '-', character == '_', character == '.':
			return character
		default:
			return '_'
		}
	}, tag)
	if name == "" {
		name = "provider"
	}
	digest := sha256.Sum256([]byte(source))
	return name + "-" + hex.EncodeToString(digest[:8])
}

func (s *ProviderRemote) providerManifest() artifact.Manifest {
	return artifact.NewManifest(
		"provider/remote",
		C.Version,
		"tag="+s.Tag(),
		"url="+s.url,
		"url-sha256="+hex.EncodeToString(s.urlHash[:]),
	)
}

// restorePinned loads the exact node snapshot a recovered configuration names.
//
// A pinned snapshot that cannot be loaded fails the start instead of silently taking the current
// subscription: a recovery report must not claim old nodes while serving new ones.
func (s *ProviderRemote) restorePinned() (bool, error) {
	references := s.referenceSet()
	if references == nil || s.artifactStore == nil {
		return false, nil
	}
	pinnedID, pinned := references.Pinned(s.artifactKey)
	if !pinned {
		return false, nil
	}
	version, err := s.artifactStore.LoadExact(s.artifactKey, pinnedID)
	if err != nil {
		return false, E.Cause(err, "pinned provider snapshot ", pinnedID, " is not loadable")
	}
	content, err := os.ReadFile(version.Path())
	if err != nil {
		version.Release()
		return false, E.Cause(err, "read pinned provider snapshot")
	}
	if err = s.updateProviderFromContent(string(content)); err != nil {
		version.Release()
		return false, err
	}
	s.adoptArtifact(version)
	references.Record(s.artifactKey, version.ID())
	// The restored document is as fresh as the snapshot; without this the update loop would see a
	// zero lastUpdated and immediately refetch the changed subscription.
	s.infoMu.Lock()
	s.lastUpdated = time.Unix(0, version.Manifest().Created)
	s.lastEtag = ""
	s.infoMu.Unlock()
	// The artifact carries the document but no validator: there is no provable (body, ETag) pair
	// for it, so the first refresh after a pinned restore must fetch the current body
	// unconditionally instead of trusting whatever validator a separate cache file might hold.
	s.pendingRecovery = true
	return true, nil
}

// cacheDocumentBytes is the one-shot normalized document used by the path cache, the cacheFile-only
// contract and the artifact snapshot. It exists so a fetch can encode the document once and hand the
// same bytes to all three consumers.
func (s *ProviderRemote) cacheDocumentBytes() ([]byte, error) {
	return json.Marshal(option.Options{Outbounds: s.lastOutOpts})
}

// snapshotPublishedNodes stores the normalized node document that this provider just published.
func (s *ProviderRemote) snapshotPublishedNodes() {
	if err := s.snapshotPublishedNodesContent(nil); err != nil {
		// The document was restored but its recovery snapshot was not stored. Do not trust the
		// restored validator on the next refresh: fetch the current body unconditionally.
		s.pendingRecovery = true
	}
}

// snapshotPublishedNodesContent lets a caller that already encoded the document pass those bytes
// instead of paying a second full marshal for the artifact snapshot. nil means encode here. The
// returned error is the caller's signal that the committed document's recovery snapshot was NOT
// stored: storePublishedDocument turns it into an inconsistent (pending) publication.
func (s *ProviderRemote) snapshotPublishedNodesContent(content []byte) error {
	if s.artifactStore == nil || s.lastOutOpts == nil {
		return nil
	}
	if content == nil {
		var err error
		content, err = s.cacheDocumentBytes()
		if err != nil {
			s.logger.Warn(E.Cause(err, "encode provider snapshot"))
			return E.Cause(err, "encode provider snapshot")
		}
	}
	version, err := s.artifactStore.Commit(s.artifactKey, s.providerManifest(), bytes.NewReader(content))
	if err != nil {
		s.logger.Warn(E.Cause(err, "store provider snapshot"))
		return E.Cause(err, "store provider snapshot")
	}
	s.adoptArtifact(version)
	if references := s.referenceSet(); references != nil {
		references.Record(s.artifactKey, version.ID())
	}
	var retained []string
	if references := s.referenceSet(); references != nil {
		if retainedID, ok := references.RetainedID(s.artifactKey); ok {
			retained = append(retained, retainedID)
		}
	}
	if collectErr := s.artifactStore.Collect(s.artifactKey, retained...); collectErr != nil {
		s.logger.Warn(E.Cause(collectErr, "collect provider snapshots"))
		return E.Cause(collectErr, "collect provider snapshots")
	}
	return nil
}

// adoptArtifact installs the lease of the snapshot the published nodes came from.
func (s *ProviderRemote) adoptArtifact(version *artifact.Version) {
	previous := s.artifactLease
	s.artifactLease = version
	if previous != nil && previous != version {
		previous.Release()
	}
}

func (s *ProviderRemote) StartContext(ctx context.Context, startContext *adapter.HTTPStartContext) error {
	s.cacheFile = service.FromContext[adapter.CacheFile](s.ctx)
	s.openArtifactStore()
	restored, pinErr := s.restorePinned()
	if pinErr != nil {
		return pinErr
	}
	if !restored {
		loadedFromCache, err := s.loadCacheFile()
		if err != nil {
			s.logger.Warn(E.Cause(err, "restore cached outbound provider, will refetch"))
		}
		if loadedFromCache {
			restored = true
		}
		if !loadedFromCache && s.initialPath != "" {
			err = s.loadInitialPath()
			if err != nil {
				s.logger.Warn(E.Cause(err, "load initial outbound provider from ", s.initialPath))
			} else {
				restored = true
			}
		}
		s.snapshotPublishedNodes()
	}
	// A download routed through a group this provider itself feeds can never complete its first
	// fetch: the group has no member until the fetch publishes one. Refuse the configuration with a
	// message naming the loop, instead of leaving a group that is permanently empty. A restored
	// document already populated the group, so the check is only about the bootstrap case.
	//
	// The implicit default transport follows `route.final` (dialer.Options.DefaultOutbound), so it
	// is part of the download path even when the provider configures no http_client at all - the
	// common shape where `route.final` is the subscription's own group.
	if !restored {
		detour := s.downloadDetourTag()
		followsDefaultOutbound := detour == "" && (s.httpClientOptions == nil || s.httpClientOptions.IsEmpty())
		if err := s.Adapter.CheckDownloadPath(detour, followsDefaultOutbound); err != nil {
			return err
		}
		// The HTTP client cannot dial before it resolved its own server name. When that resolution
		// goes through an explicitly configured or route-default DNS server, that server's detour
		// chain is part of the download path too.
		if s.hostIsDomain {
			if resolverTag := s.downloadResolverTag(); resolverTag != "" {
				if err := s.Adapter.CheckDownloadResolver(resolverTag); err != nil {
					return err
				}
			}
		}
	}
	transport, err := s.resolveTransport()
	if err != nil {
		return E.Cause(err, "create provider http client")
	}
	startContext.Register(transport)
	s.httpClient = &http.Client{Transport: transport, Timeout: s.fetchTimeout}
	if err = s.Adapter.Start(); err != nil {
		return err
	}
	s.ticker = time.NewTicker(s.updateInterval)
	s.workers.Add(1)
	go func() {
		defer s.workers.Done()
		s.loopUpdate()
	}()
	// Publish the nodes the cache produced. Groups registered their callbacks at their own Start,
	// which runs BEFORE this provider start (the outbound manager starts first), so this is the
	// notification that gives them their initial provider membership.
	//
	// The returned error is the graph validator refusing a membership. A cached document is
	// untrusted input, and a refusal here is the same defect a fresh download would hit; the Box
	// must not start with a group the validator has already proven recursive.
	if err = s.UpdateGroups(); err != nil {
		return err
	}
	// A provider with no cache performs its first download inside loopUpdate on its own goroutine:
	// a Box start must not block on a subscription URL, because the device may be offline, the
	// airport behind a captive portal, or the URL slow. Until that download completes, a
	// provider-only group has no members and its dials fail with a clear error rather than the
	// whole Box failing to start.
	return nil
}

// downloadResolverTag reports the DNS server the dialer would use to resolve the provider's own
// hostname: the explicit http_client resolver when one is configured, otherwise
// route.default_domain_resolver. An empty answer means the system resolver is used, which cannot
// depend on the provider's outbound nodes.
func (s *ProviderRemote) downloadResolverTag() string {
	if s.httpClientOptions != nil && !s.httpClientOptions.IsEmpty() &&
		s.httpClientOptions.DialerOptions.DomainResolver != nil {
		return s.httpClientOptions.DialerOptions.DomainResolver.Server
	}
	if reader, isReader := s.outbound.(interface{ DefaultDomainResolverTag() string }); isReader {
		return reader.DefaultDomainResolverTag()
	}
	return ""
}

// downloadDetourTag reports the outbound the download's dialer is configured to detour through.
//
// The two sources are mutually exclusive at resolveTransport time (a deprecated `download_detour`
// alongside an explicit http_client is refused there), so reading the effective one here cannot
// disagree with the transport that will be built.
func (s *ProviderRemote) downloadDetourTag() string {
	if s.httpClientOptions != nil && !s.httpClientOptions.IsEmpty() {
		return s.httpClientOptions.DialerOptions.Detour
	}
	return s.downloadDetour
}

func (s *ProviderRemote) Update() error {
	_, err := s.UpdateWithReport()
	return err
}

// UpdateWithReport refreshes the provider and returns what the attempt actually did.
//
// Update() keeps its error-only contract for existing callers; the report is additional and
// describes the same attempt.
func (s *ProviderRemote) UpdateWithReport() (*ApplyReport, error) {
	return s.UpdateWithReportContext(s.ctx)
}

// UpdateWithReportContext is the same refresh with the CALLER's cancellation and deadline.
//
// # Why the caller's context has to reach the fetch
//
// `UpdateWithReport` fetched with the provider's own lifecycle context, so a caller's deadline was
// decorative: the daemon created a bounded context for the provider, checked it between retries,
// and then started an HTTP request that only the provider's shutdown could cancel. On a slow or
// black-holed subscription endpoint the caller's bound therefore did not bound anything - the
// request ran to the provider's own `fetch_timeout` (30s by default), once per provider, inside a
// call whose caller had asked for seconds.
//
// # Why the caller's context does not REPLACE the provider's
//
// It contributes cancellation and a deadline; the fetch still descends from the provider's own
// context, where the Box's build gate and the provider's lifecycle live. Substituting the caller's
// tree would silently disable both: a quota-refused Box would still send the HTTP request, and
// `Close` could no longer cancel an in-flight download.
//
// # Why the report is this attempt's own
//
// A provider's timer and a manual refresh can complete in either order. Comparing revision counters
// before and after, and then reading `LastApplyReport`, is not ownership: the counter only says that
// SOME attempt finished, so a refused attempt can pick up a timer's publish. The report is returned
// from the fetch that produced it instead, and a refused attempt (which never created one) returns
// nil.
func (s *ProviderRemote) UpdateWithReportContext(ctx context.Context) (*ApplyReport, error) {
	if s.ticker != nil {
		s.ticker.Reset(s.updateInterval)
	}
	fetchContext, cancel := s.fetchContext(ctx)
	defer cancel()
	report, err := s.fetchReport(fetchContext, false)
	if s.ticker != nil && errors.Is(err, buildgate.ErrDeferred) {
		// The explicit refresh was refused by the same pressure gate as the scheduled one. Its ticker
		// reset above must not turn that refusal into a full update_interval wait, so arm the same
		// bounded deferred retry the automatic loop uses. A manual success keeps its historical
		// reset-at-start cadence.
		s.ticker.Reset(resourceguard.DeferredRetryDelay(s.updateInterval, 1))
	}
	return report, err
}

func (s *ProviderRemote) UpdatedAt() time.Time {
	s.infoMu.RLock()
	defer s.infoMu.RUnlock()
	return s.lastUpdated
}

func (s *ProviderRemote) SubscriptionInfo() adapter.SubscriptionInfo {
	s.infoMu.RLock()
	defer s.infoMu.RUnlock()
	return s.subscriptionInfo
}

func (s *ProviderRemote) Close() error {
	s.cancel()
	s.workers.Wait()
	s.fetchAccess.Lock()
	defer s.fetchAccess.Unlock()
	if s.ticker != nil {
		s.ticker.Stop()
	}
	if s.artifactLease != nil {
		s.artifactLease.Release()
		s.artifactLease = nil
	}
	return common.Close(&s.Adapter)
}

func (s *ProviderRemote) resolveTransport() (adapter.HTTPTransport, error) {
	httpClientManager := service.FromContext[adapter.HTTPClientManager](s.ctx)
	if s.httpClientOptions != nil && !s.httpClientOptions.IsEmpty() {
		if s.downloadDetour != "" {
			return nil, E.New("http_client conflicts with deprecated download_detour field")
		}
		return httpClientManager.ResolveTransport(s.ctx, s.logger, *s.httpClientOptions)
	}
	if s.downloadDetour != "" {
		return httpClientManager.ResolveTransport(s.ctx, s.logger, option.HTTPClientOptions{
			DialerOptions: option.DialerOptions{
				Detour: s.downloadDetour,
			},
			DisableEmptyDirectCheck: true,
		})
	}
	// The shared default transport, deliberately. An outbound provider has no per-provider field
	// that would express "an HTTP client with the default outbound", so this IS the supported shape
	// for a provider without `http_client`; the `implicit-default-http-client` deprecation names
	// remote RULE-SETS and is reported where that fallback is taken (route/rule/rule_set_remote.go),
	// not here. Revisit when upstream removes the shared default client: a provider must then build
	// an explicit default-outbound transport of its own.
	defaultTransport := httpClientManager.DefaultTransport()
	if defaultTransport == nil {
		return nil, E.New("default http client transport is not initialized")
	}
	return defaultTransport, nil
}

func (s *ProviderRemote) updateOnce() error {
	err := s.fetch(s.ctx, false)
	if err != nil {
		if errors.Is(err, buildgate.ErrDeferred) {
			// A deferral is a safe, retryable pressure decision, not an operator error. Retries are
			// bounded, but logging each one at Error would still make a long Critical episode noisy.
			s.logger.Debug("update outbound provider deferred: ", err)
		} else {
			s.logger.Error("update outbound provider: ", err)
		}
	}
	return err
}

// fetchContext binds the provider's build gate and lifecycle to the caller's cancellation and deadline.
//
// # Why the caller's context is the BASE, and what has to be carried over
//
// The caller owns when to stop waiting: a request cancellation, a client disconnect, a deadline.
// Deriving from it is what makes `ctx.Err()` see a cancellation SYNCHRONOUSLY - which matters at the
// publish boundary, where the difference between "the caller left" and "the caller left a moment ago
// and the goroutine has not run yet" is the difference between publishing and not.
//
// Two things then have to be carried over from the provider's own context:
//
//   - the Box's build gate. It is a value in the provider's tree, and without it a manual refresh
//     would send the HTTP request that a quota-exhausted Box must defer.
//   - the provider's lifecycle. `Close` cancels the provider's context; `AfterFunc` turns that into a
//     cancellation of this fetch, so an in-flight download ends when the provider does, even when
//     the caller has no deadline of its own.
func (s *ProviderRemote) fetchContext(caller context.Context) (context.Context, context.CancelFunc) {
	if caller == nil {
		caller = s.ctx
	}
	ctx, cancel := context.WithCancel(caller)
	if gate := buildgate.FromContext(s.ctx); gate != nil && buildgate.FromContext(ctx) == nil {
		ctx = buildgate.ContextWithGate(ctx, gate)
	}
	stopLifecycle := context.AfterFunc(s.ctx, cancel)
	return ctx, func() {
		stopLifecycle()
		cancel()
	}
}

// fetch downloads and applies one provider document.
//
// It returns the report THIS attempt recorded, or nil when the attempt never started (not started,
// already updating, cancelled before the request, or refused by the build gate). The report is a
// return value rather than a later read of `LastApplyReport` because a provider's own timer and a
// manual refresh can complete in either order: reading the global value afterwards is how one
// attempt ends up reporting another attempt's publish.
// providerDownloadRetries and providerDownloadRetryDelay bound the recovery from a download that never
// left the device.
//
// # The failure this exists for
//
// The dialer refuses a dial taken across a network reset with dialer.ErrNetworkChanged ("network
// changed while dialling"). On a Linux host the interface monitor emits its first event during
// start-up, which lands inside a provider's FIRST document download: the download fails, the provider
// publishes nothing, and the subscription stays empty until the next update_interval - an hour, in a
// profile that idles at an hour. That is measured, not hypothetical: it is why the daemon provider test
// failed on every alone-run on Linux and never on Windows.
//
// The dialer's own contract says such a dial "is retryable in exactly the way a failed one is", and the
// request provably never reached the server (the reset happened while connecting), so a retry cannot
// double-apply anything. The budget is small on purpose: a start-up event settles in milliseconds, and a
// caller waiting on a manual refresh must not wait through a long backoff.
const (
	providerDownloadRetries    = 2
	providerDownloadRetryDelay = 100 * time.Millisecond
)

// downloadDocument performs the GET, retrying only the failure that provably never reached the server.
func (s *ProviderRemote) downloadDocument(ctx context.Context, req *http.Request) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		// A request cannot be handed to Do twice, so each attempt gets its own copy. Clone keeps the
		// conditional headers (If-None-Match) and the user agent.
		response, err := s.httpClient.Do(req.Clone(ctx))
		if err == nil {
			return response, nil
		}
		if attempt >= providerDownloadRetries || !dialer.IsNetworkChanged(err) || ctx.Err() != nil {
			return nil, err
		}
		s.logger.Debug("provider ", s.Tag(), ": download refused by a network change while dialling, retrying (", attempt+1, "/", providerDownloadRetries, ")")
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(time.Duration(attempt+1) * providerDownloadRetryDelay):
		}
	}
}

func (s *ProviderRemote) fetch(ctx context.Context, isStart bool) error {
	_, err := s.fetchReport(ctx, isStart)
	return err
}

func (s *ProviderRemote) fetchReport(ctx context.Context, isStart bool) (*ApplyReport, error) {
	if s.httpClient == nil {
		// StartContext installs the client. A fetch before that (a manual Update from an embedder,
		// or a start that failed before the transport was resolved) has nothing to send through,
		// and must say so instead of dereferencing nil.
		return nil, E.New("provider is not started")
	}
	if s.updating.Swap(true) {
		return nil, E.New("provider is updating")
	}
	defer s.updating.Store(false)
	s.fetchAccess.Lock()
	defer s.fetchAccess.Unlock()
	if err := s.ctx.Err(); err != nil {
		return nil, err
	}
	// The build reservation is taken AFTER this provider's own fetch lock, so a provider that
	// is already mid-fetch cannot consume a reservation it will not use, and two DIFFERENT
	// providers contend on the shared gate. A refusal is a retryable deferral: the version
	// currently serving traffic is untouched, which is the whole point of charging the build
	// rather than the download. A refusal happens before the report exists, so it is reported as
	// "no attempt" rather than as an attempt that did nothing.
	//
	// The overlap shape is declared here because only this owner knows it: a provider that already
	// published a document keeps that document resident while the new one is downloaded and
	// applied, while the FIRST refresh of a provider replaces nothing. Q20's budget must describe
	// both without charging every build an old document.
	buildReservation, buildErr := buildgate.AcquireBuildFromContext(ctx, buildgate.BuildOptions{
		HasPreviousVersion: s.lastOutOpts != nil,
	})
	if buildErr != nil {
		s.logger.Debug("outbound provider ", s.Tag(), " build deferred: ", buildErr)
		return nil, buildErr
	}
	buildStarted := time.Now()
	// The report is created before anything is requested and recorded on EVERY exit path: a
	// path that did not classify itself is honestly "unknown" rather than silently committed.
	report := &ApplyReport{
		Tag:               s.Tag(),
		RequestedRevision: s.requestedRevision.Add(1),
		Status:            ApplyStatusUnknown,
	}
	defer func() { s.recordApply(report) }()
	// The reservation's outcome is the report's: a build that committed or confirmed the current
	// document succeeded, a build that ended unknown or partial failed, and either way the slot is
	// returned here. That is the same fact the report carries, so the two cannot disagree.
	defer func() {
		// The reservation's outcome is the report's: a build that committed or confirmed the current
		// document succeeded, a build the caller cancelled published nothing and is ABANDONED, and
		// anything else that ended without a result failed. The three-way split is the same one the
		// rule-set owner applies (`route/rule/rule_set_remote.go`): the two consumers of this gate
		// share one budget, so they must not disagree about what one event was. Either way the slot
		// is returned here, so the classification cannot leak a permit.
		switch {
		case report.Status == ApplyStatusCommitted || report.Status == ApplyStatusUnchanged:
			buildReservation.Succeed()
		case report.Status == ApplyStatusUnknown && errors.Is(ctx.Err(), context.Canceled):
			// The caller left before anything was installed. Counting this as a failure would
			// describe cancellations as provider errors in the counters the OOM-killer service
			// exports, which is the signal an operator reads as "the provider is broken".
			buildReservation.Release()
		default:
			buildReservation.Fail()
		}
		if gate := buildgate.FromContext(ctx); gate != nil {
			stats := gate.Stats()
			s.logger.Debug("outbound provider ", s.Tag(), " build finished in ", time.Since(buildStarted),
				" inflight=", stats.Inflight, " admitted=", stats.AdmittedBuilds, " deferred=", stats.Deferred,
				" succeeded=", stats.Succeeded, " failed=", stats.Failed)
		}
	}()
	s.logger.Debug("updating outbound provider ", s.Tag(), " from URL: ", s.logURL)
	req, err := http.NewRequest(http.MethodGet, s.url, nil)
	if err != nil {
		return report, E.New("create provider request: ", s.redact(err.Error()))
	}
	// A pending recovery means the provider's live set, caches or metadata no longer match a
	// validator. The next request must therefore fetch the server's CURRENT body
	// unconditionally: the ETag and the body have to come from the same response. Sending the
	// old validator here would let a conforming server answer 304 after it reverted to the old
	// document, and replaying lastOutOpts would then pair that old validator with the failed
	// new document. With no pending recovery the ordinary conditional request is unchanged.
	if s.lastEtag != "" && !s.pendingRecovery {
		req.Header.Set("If-None-Match", s.lastEtag)
	}
	req.Header.Set("User-Agent", s.userAgent)
	if !isStart {
		defer s.httpClient.CloseIdleConnections()
	}
	resp, err := s.downloadDocument(ctx, req)
	if err != nil {
		// The transport error embeds the request URL, query string and all. It is redacted here
		// rather than at every log site, so a token cannot leak through a wrapped error.
		return report, E.New("download provider document: ", s.redact(err.Error()))
	}
	defer resp.Body.Close()
	infoStr := resp.Header.Get("subscription-userinfo")
	info, hasInfo := parseInfo(infoStr)
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotModified:
		if s.pendingRecovery {
			// No If-None-Match was sent for this request because a pending recovery has no validator
			// that describes its live state. A 304 here is therefore not a valid answer: accepting
			// it (or replaying lastOutOpts) would pair the old cached validator with a document
			// the server may no longer serve - e.g. after the server rolled back. Store NOTHING;
			// leave the pending retry armed so the next refresh asks unconditionally again.
			return report, E.New("provider returned 304 Not Modified for an unconditional request with a pending recovery")
		}
		s.infoMu.Lock()
		s.subscriptionInfo = info
		s.lastUpdated = time.Now()
		s.infoMu.Unlock()
		hasCacheRecord := false
		if s.cacheFile != nil {
			saveSub := s.cacheFile.LoadSubscription(s.Tag())
			if saveSub != nil {
				if len(saveSub.URLHash) > 0 && !bytes.Equal(saveSub.URLHash, s.urlHash[:]) {
					// The conditional request belongs to a different URL than the cached record.
					// Accepting the 304 would rewrite the record with this URL's identity while its
					// content is the old URL's document. Forget the tag so the next update downloads.
					s.infoMu.Lock()
					s.lastEtag = ""
					s.infoMu.Unlock()
					return report, E.New("provider cache belongs to another URL; refetching")
				}
				hasCacheRecord = true
				if s.path == "" && hasInfo {
					index := bytes.IndexByte(saveSub.Content, '\n')
					if index != -1 {
						saveSub.Content = append([]byte(infoStr+"\n"), saveSub.Content[index+1:]...)
					}
				}
				saveSub.LastUpdated = s.lastUpdated
				saveSub.URLHash = s.urlHash[:]
				if err := s.cacheFile.SaveSubscription(s.Tag(), saveSub); err != nil {
					s.logger.Error("save outbound provider cache file: ", err)
				}
			}
		}
		// Rewriting the path cache refreshes its mtime, which a start WITHOUT a cachefile record
		// uses as LastUpdated. With a cachefile record the timestamp and the content already exist,
		// so a 304 must not re-encode and rewrite the whole document just to refresh mtime.
		// It is only safe to rewrite when this provider actually has a document: a spurious 304
		// before any content was loaded would otherwise replace a valid cache file with
		// `{"outbounds":null}`.
		if s.path != "" && s.lastOutOpts != nil && !hasCacheRecord {
			content, encodeErr := s.cacheDocumentBytes()
			if encodeErr != nil {
				report.AncillaryError = s.redact(encodeErr.Error())
				return report, E.Cause(encodeErr, "encode outbound provider cache file")
			}
			if err := s.saveCacheFile(hasInfo, info, content); err != nil {
				report.AncillaryError = s.redact(err.Error())
				return report, E.Cause(err, "save outbound provider cache file")
			}
		}
		report.Status = ApplyStatusUnchanged
		s.logger.Info("update outbound provider ", s.Tag(), ": not modified")
		return report, nil
	default:
		return report, E.New("unexpected status: ", resp.Status)
	}
	contentRaw, err := io.ReadAll(io.LimitReader(resp.Body, s.maxDocumentSize+1))
	if err != nil {
		return report, E.New("read provider document: ", s.redact(err.Error()))
	}
	if int64(len(contentRaw)) > s.maxDocumentSize {
		return report, E.New("provider document is larger than the ", s.maxDocumentSize, " byte limit")
	}
	// The caller may have left while the body was being read - and a cancellation that arrives at
	// the end of the read is the moment before the only irreversible side effect of this function.
	// Publishing here would commit a document for a request whose answer has nowhere to go, and the
	// report would say `committed` for an update nobody asked for any more.
	if ctxErr := ctx.Err(); ctxErr != nil {
		return report, E.Cause(ctxErr, "read provider document")
	}
	report.Downloaded = true
	content, _ := parser.DecodeBase64URLSafe(string(contentRaw))
	if !hasInfo {
		firstLine, others := getFirstLine(content)
		if info, hasInfo = parseInfo(firstLine); hasInfo {
			infoStr = firstLine
			content, _ = parser.DecodeBase64URLSafe(others)
		}
	}
	nodeErr, groupErr := s.applyContent(ctx, content)
	if err = s.classifyApply(report, nodeErr, groupErr); err != nil {
		return report, err
	}
	newEtag := resp.Header.Get("Etag")
	if err = s.storePublishedDocument(report, hasInfo, infoStr, info, newEtag); err != nil {
		return report, err
	}
	s.logger.Info("updated outbound provider ", s.Tag())
	return report, nil
}

// classifyApply fills the per-tag report fields from what the node and group rounds of one apply
// actually did, and returns the first failure (the node round's before the group round's). It is
// shared by the downloaded-document path and by the 304 path that re-applies a pending document.
func (s *ProviderRemote) classifyApply(report *ApplyReport, nodeErr, groupErr error) error {
	after := s.publishedTags()
	report.RequestedTags = s.ResolvedTags(s.lastOutOpts)
	report.AppliedTags, report.PendingTags = diffTags(report.RequestedTags, after)
	report.RetainedTags = retainedTags(report.RequestedTags, after)
	report.GroupRejected = groupErr != nil
	// A retry re-reads the same document and its callbacks refuse it again; only a restart
	// rebuilds the groups from configuration. That is why this is not just another partial.
	report.RestartRequired = groupErr != nil
	report.Diagnostics = dedupeDiagnostics([]string{s.redact(errorText(nodeErr)), s.redact(errorText(groupErr))})
	switch {
	case errors.Is(nodeErr, provider.ErrEmptyPublication):
		// The apply refused itself before touching the previous publication: nothing was installed and
		// nothing was removed. Reporting that as "unknown" (the download/parse vocabulary) or as
		// "partial" (the some-members-are-live vocabulary) would both be wrong; see ApplyStatusFailed.
		// RetainedTags already names the nodes still in service, and PendingTags names every node the
		// document asked for, so a consumer can read "this round published nothing, the old set is
		// intact" from the fields it already knows.
		report.Status = ApplyStatusFailed
	case nodeErr != nil || groupErr != nil:
		if len(report.AppliedTags) > 0 {
			report.Status = ApplyStatusPartial
		} else {
			report.Status = ApplyStatusUnknown
		}
	default:
		report.Status = ApplyStatusCommitted
	}
	if nodeErr != nil {
		return nodeErr
	}
	if groupErr != nil {
		return groupErr
	}
	return nil
}

// storePublishedDocument records a document whose nodes were fully published: the artifact
// snapshot, the path cache, the cachefile record, the subscription info and the ETag. The ETag is
// evidence that the SERVER's document is in the cache, so it advances only after every write
// succeeded; on a cache failure the tag stays behind and the next refresh downloads the body again.
func (s *ProviderRemote) storePublishedDocument(report *ApplyReport, hasInfo bool, infoStr string, info adapter.SubscriptionInfo, newEtag string) error {
	// The nodes are published; snapshot the exact document a recovery would pin. The same bytes are
	// used for the path cache / cacheFile below, so a fetch no longer encodes the document twice.
	var documentContent []byte
	if s.artifactStore != nil || s.path != "" || s.cacheFile != nil {
		encoded, encodeErr := s.cacheDocumentBytes()
		if encodeErr != nil {
			report.AncillaryError = s.redact(encodeErr.Error())
			s.pendingRecovery = true
			return E.Cause(encodeErr, "encode outbound provider cache document")
		}
		documentContent = encoded
	}
	if err := s.snapshotPublishedNodesContent(documentContent); err != nil {
		// The recovery snapshot is part of the committed document. Failing to store it leaves the
		// live nodes ahead of the recovery entry, so nothing after it may advance the validator.
		report.AncillaryError = s.redact(err.Error())
		s.pendingRecovery = true
		return err
	}
	cacheSaved := true
	if s.path != "" || s.cacheFile != nil {
		content := documentContent
		if content == nil {
			var encodeErr error
			content, encodeErr = s.cacheDocumentBytes()
			if encodeErr != nil {
				report.AncillaryError = s.redact(encodeErr.Error())
				s.pendingRecovery = true
				return E.Cause(encodeErr, "encode outbound provider cache file")
			}
		}
		if s.path != "" {
			if err := s.saveCacheFile(hasInfo, info, content); err != nil {
				report.AncillaryError = s.redact(err.Error())
				s.pendingRecovery = true
				return E.Cause(err, "save outbound provider cache file")
			}
		}
		// Persist the same rendered bytes in the cachefile record as well. Having the record carry
		// the exact content it was saved with is what lets loadCacheFile PROVE that the path bytes
		// and the stored validator belong to the same commit after a restart.
		content = subscriptionCacheContent(hasInfo, info, content)
		if s.cacheFile != nil {
			saveSub := &adapter.SavedBinary{
				Content:     content,
				LastUpdated: time.Now(),
				LastEtag:    newEtag,
				URLHash:     s.urlHash[:],
			}
			if err := s.cacheFile.SaveSubscription(s.Tag(), saveSub); err != nil {
				s.logger.Error("save outbound provider cache file: ", err)
				report.AncillaryError = s.redact(err.Error())
				s.pendingRecovery = true
				cacheSaved = false
			}
		}
	}
	s.infoMu.Lock()
	s.subscriptionInfo = info
	s.lastUpdated = time.Now()
	if cacheSaved {
		s.lastEtag = newEtag
	}
	s.infoMu.Unlock()
	if !cacheSaved {
		s.logger.Warn("outbound provider cache was not saved; the next refresh will download the document again")
		// The cachefile record was not stored, so the validator stays behind and the next refresh
		// must fetch unconditionally. The live nodes ARE the new document: exactly the
		// inconsistent state pendingRecovery exists to recover from.
		return nil
	}
	// Every part of the commit - artifact snapshot, path cache, cachefile record, subscription
	// info, lastUpdated and the ETag - succeeded. Only now may the next refresh be conditional.
	s.pendingRecovery = false
	return nil
}

func (s *ProviderRemote) loadCacheFile() (bool, error) {
	var content []byte
	var lastUpdated time.Time
	var lastEtag string
	var saveSub *adapter.SavedBinary
	// unpaired means the document we are about to load cannot be proven to belong to the same
	// commit as the validator we could have taken from the cachefile record.
	unpaired := false
	if s.cacheFile != nil {
		if saveSub = s.cacheFile.LoadSubscription(s.Tag()); saveSub != nil {
			if len(saveSub.URLHash) > 0 && !bytes.Equal(saveSub.URLHash, s.urlHash[:]) {
				s.logger.Info("cached outbound provider was downloaded from another URL, will refetch")
				return false, nil
			}
		}
	}
	if s.path != "" {
		exists, err := pathExists(s.ctx, s.path)
		if err != nil {
			return false, err
		}
		if !exists {
			return false, nil
		}
		file, err := filemanager.Open(s.ctx, s.path)
		if err != nil {
			return false, err
		}
		content, err = io.ReadAll(file)
		if err != nil {
			file.Close()
			return false, err
		}
		fileInfo, err := file.Stat()
		closeErr := file.Close()
		if err != nil {
			return false, err
		}
		if closeErr != nil {
			return false, closeErr
		}
		if saveSub != nil {
			lastUpdated = saveSub.LastUpdated
			if len(saveSub.Content) > 0 && bytes.Equal(saveSub.Content, content) {
				// The record carries the exact bytes it was saved with (see storePublishedDocument),
				// and they are byte-for-byte what the path file holds: a provable same-commit pair.
				lastEtag = saveSub.LastEtag
			} else {
				// Not provable: the path may have been rewritten while the following cachefile save
				// failed (old record content/validator vs new path bytes), or the record predates
				// content pairing. Use the cached body for startup, but do NOT pair it with the
				// record's validator: mark recovery so the first refresh fetches unconditionally.
				unpaired = true
				lastUpdated = time.Time{}
			}
		} else {
			lastUpdated = fileInfo.ModTime()
		}
	} else if saveSub != nil && len(saveSub.Content) > 0 {
		content = saveSub.Content
		lastUpdated = saveSub.LastUpdated
		lastEtag = saveSub.LastEtag
	} else {
		return false, nil
	}
	if err := s.loadFromContent(content); err != nil {
		return false, err
	}
	s.lastUpdated, s.lastEtag = lastUpdated, lastEtag
	if unpaired {
		s.pendingRecovery = true
	} else {
		s.pendingRecovery = false
	}
	return true, nil
}

func (s *ProviderRemote) loadInitialPath() error {
	contentRaw, err := filemanager.ReadFile(s.ctx, s.initialPath)
	if err != nil {
		return err
	}
	content := s.decodeContent(contentRaw)
	return s.updateProviderFromContent(content)
}

func (s *ProviderRemote) loadFromContent(contentRaw []byte) error {
	content := s.decodeContent(contentRaw)
	// The cached document MUST go through the same reader as a fresh download. Parsing it with the
	// native reader only would silently drop the format detection, the include/exclude filters and
	// the dialer override on every restart: the running provider would then differ from a provider
	// that had just downloaded the same bytes.
	return s.updateProviderFromContent(content)
}

func (s *ProviderRemote) decodeContent(contentRaw []byte) string {
	content, _ := parser.DecodeBase64URLSafe(string(contentRaw))
	firstLine, others := getFirstLine(content)
	if info, ok := parseInfo(firstLine); ok {
		s.infoMu.Lock()
		s.subscriptionInfo = info
		s.infoMu.Unlock()
		content, _ = parser.DecodeBase64URLSafe(others)
	}
	return content
}

func pathExists(ctx context.Context, path string) (bool, error) {
	info, err := filemanager.Stat(ctx, path)
	if err == nil {
		if info.IsDir() {
			return false, E.New("provider path is a directory: ", path)
		}
		return true, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func (s *ProviderRemote) loopUpdate() {
	s.ticker.Stop()
	select {
	case <-s.ticker.C:
	default:
	}
	// Only consecutive BuildGate deferrals count: a successful refresh (or an ordinary failure)
	// returns the loop to update_interval, leaving the normal update cadence untouched.
	var deferredAttempts int
	lastAttemptDeferred := false
	if remaining := time.Until(func() time.Time {
		s.infoMu.RLock()
		defer s.infoMu.RUnlock()
		return s.lastUpdated
	}().Add(s.updateInterval)); remaining > 0 {
		s.ticker.Reset(remaining)
	} else {
		delay, deferred := s.nextAutoUpdateDelay(s.updateOnce(), &deferredAttempts)
		lastAttemptDeferred = deferred
		s.ticker.Reset(delay)
	}
	for {
		// A deferred attempt did not download or build anything. Running a full GC before its short
		// retry would turn pressure recovery itself into extra heap work.
		if !lastAttemptDeferred {
			runtime.GC()
		}
		select {
		case <-s.ctx.Done():
			return
		case <-s.ticker.C:
			delay, deferred := s.nextAutoUpdateDelay(s.updateOnce(), &deferredAttempts)
			lastAttemptDeferred = deferred
			s.ticker.Reset(delay)
		}
	}
}

// nextAutoUpdateDelay schedules the next automatic refresh. A BuildGate deferral retries the same
// provider document after a bounded, jittered backoff; the retry still goes through BuildGate and
// keeps the published version. Any non-deferred attempt resets the streak and restores the normal
// update_interval cadence.
func (s *ProviderRemote) nextAutoUpdateDelay(err error, deferredAttempts *int) (time.Duration, bool) {
	if errors.Is(err, buildgate.ErrDeferred) {
		*deferredAttempts = *deferredAttempts + 1
		return resourceguard.DeferredRetryDelay(s.updateInterval, *deferredAttempts), true
	}
	*deferredAttempts = 0
	return s.updateInterval, false
}

// subscriptionCacheContent renders the bytes a cache stores for a normalized document: the raw
// JSON, or the subscription-userinfo line followed by it. The path cache and the cachefile record
// receive the same rendering, which is what makes a same-commit (body, validator) pair verifiable
// after a restart.
func subscriptionCacheContent(hasInfo bool, info adapter.SubscriptionInfo, contentRaw []byte) []byte {
	if !hasInfo {
		return contentRaw
	}
	infoStr := fmt.Sprint(
		"# upload=", info.Upload,
		"; download=", info.Download,
		"; total=", info.Total,
		"; expire=", info.Expire,
		";")
	return append([]byte(infoStr+"\n"), contentRaw...)
}

func (s *ProviderRemote) saveCacheFile(hasInfo bool, info adapter.SubscriptionInfo, contentRaw []byte) error {
	if len(contentRaw) == 0 {
		return E.New("outbound provider cache document is empty")
	}
	content := subscriptionCacheContent(hasInfo, info, contentRaw)
	dir := filepath.Dir(s.path)
	err := filemanager.MkdirAll(s.ctx, dir, 0o755)
	if err != nil {
		return err
	}
	// Write-then-rename in the same directory: a crash between the two leaves the previous cache
	// intact instead of a half-written document that the next start would have to reject. The temp
	// name is fixed, so a leftover from an interrupted write is overwritten rather than accumulating.
	tempPath := s.path + ".tmp"
	err = filemanager.WriteFile(s.ctx, tempPath, content, 0o666)
	if err != nil {
		return err
	}
	err = filemanager.Rename(s.ctx, tempPath, s.path)
	if err != nil {
		_ = filemanager.Remove(s.ctx, tempPath)
		return err
	}
	return nil
}

func (s *ProviderRemote) updateProviderFromContent(content string) error {
	nodeErr, groupErr := s.applyContent(s.ctx, content)
	if nodeErr != nil {
		return nodeErr
	}
	return groupErr
}

// applyContent parses the document and applies it, returning the node round's failure and the
// group round's failure SEPARATELY: they mean different things to the report (a node failure
// leaves members pending, a group refusal leaves the published graph differ from the document).
//
// # Where the cancellable boundary is
//
// Parsing, decoding and filtering are PURE: a cancellation that arrives while they run has nothing to
// undo. `UpdateNodes` is the first irreversible step - the nodes become live, the report's applied
// tags describe them, and nothing later can put the previous set back without a second publish. So
// the caller's context is checked exactly there, not only after the body was read: a cancellation
// that lands during option decoding used to publish the whole document and report `committed`,
// because the parse ran on the provider's lifecycle context and could not see the caller leaving.
//
// The check sits BETWEEN the two phases rather than inside them for the same reason the report
// distinguishes partials: once `UpdateNodes` has run the document IS partly installed, and calling it
// "not applied" would be a lie. The group round then proceeds, because it refines what is already
// live.
func (s *ProviderRemote) applyContent(ctx context.Context, content string) (nodeErr error, groupErr error) {
	// The parser resolves services (the outbound registry) from the context, so it keeps running on
	// the provider's own tree: the caller's context is the cancellation signal, not a service
	// carrier, and swapping it in here would make every document undecodable outside a Box.
	outboundOpts, err := parser.ParseSubscription(s.ctx, content, s.overrideDialer, s.Tag())
	if err != nil {
		return err, nil
	}
	outboundOpts = common.Filter(outboundOpts, func(it option.Outbound) bool {
		return (s.exclude == nil || !s.exclude.MatchString(it.Tag)) && (s.include == nil || s.include.MatchString(it.Tag))
	})
	if ctxErr := ctx.Err(); ctxErr != nil {
		return E.Cause(ctxErr, "apply provider document"), nil
	}
	updateErr := s.UpdateNodes(outboundOpts)
	if updateErr != nil {
		// UpdateNodes is the first point at which the runtime can change. A node failure may have
		// left some nodes on the new document while the caches and the validator still describe
		// the old one: mark the provider inconsistent so the next refresh fetches the server's
		// current body unconditionally instead of sending a validator from another document.
		s.pendingRecovery = true
	}
	// The callbacks may refuse the membership the update would create (a cycle in the published
	// graph). Reporting that is what keeps a refresh honest: the nodes are installed, but the
	// group kept its previous members and selection, so the document was NOT applied as written.
	groupErr = s.UpdateGroups()
	if groupErr != nil {
		// The nodes are published but the group membership/selection was refused: the published
		// state is inconsistent even though UpdateNodes returned nil. The next refresh must
		// re-fetch unconditionally and retry the very same document.
		s.pendingRecovery = true
	}
	// Record the applied document even when a node failed to construct: the published set already
	// reflects this document (the failed tag keeps its previous object), and a later 304 must not
	// rewrite the cache from the PREVIOUS document.
	s.lastOutOpts = outboundOpts
	return updateErr, groupErr
}

// redactedURL keeps the address of a subscription URL and removes what makes it a credential: the
// userinfo, the query string and the fragment. Logs and errors use this form, never the raw URL.
func redactedURL(parsed *url.URL) string {
	if parsed == nil {
		return "<nil>"
	}
	redacted := *parsed
	redacted.User = nil
	redacted.RawQuery = ""
	redacted.Fragment = ""
	return redacted.String()
}

// redact removes the raw subscription URL from text that is about to be logged. Transport errors
// embed the request URL, so redacting at the error boundary is what keeps a token out of the log
// even when the message is produced by a package that has never seen this configuration.
func (s *ProviderRemote) redact(text string) string {
	if s.url == "" {
		return text
	}
	logURL := s.logURL
	if logURL == "" {
		if parsed, err := url.Parse(s.url); err == nil {
			logURL = redactedURL(parsed)
		} else {
			logURL = "<redacted provider url>"
		}
	}
	text = strings.ReplaceAll(text, s.url, logURL)
	if escaped := url.QueryEscape(s.url); escaped != s.url {
		text = strings.ReplaceAll(text, escaped, logURL)
	}
	return text
}

func getFirstLine(content string) (string, string) {
	// Only the header boundary matters. Splitting every subscription line and
	// joining the body kept a second full document and an index of every line
	// alive while parsing a replacement provider generation.
	first, rest, _ := strings.Cut(content, "\n")
	return first, rest
}

var subscriptionInfoRegex = regexp.MustCompile(`(upload|download|total|expire)[\s\t]*=[\s\t]*(-?\d*);?`)

func parseInfo(infoStr string) (adapter.SubscriptionInfo, bool) {
	info := adapter.SubscriptionInfo{}
	if infoStr == "" {
		return info, false
	}
	reg := subscriptionInfoRegex
	matches := reg.FindAllStringSubmatch(infoStr, 4)
	if len(matches) == 0 {
		return info, false
	}
	for _, match := range matches {
		key, value := match[1], match[2]
		switch key {
		case "upload":
			info.Upload = parser.StringToType[int64](value)
		case "download":
			info.Download = parser.StringToType[int64](value)
		case "total":
			info.Total = parser.StringToType[int64](value)
		case "expire":
			info.Expire = parser.StringToType[int64](value)
		default:
			return info, false
		}
	}
	return info, true
}
