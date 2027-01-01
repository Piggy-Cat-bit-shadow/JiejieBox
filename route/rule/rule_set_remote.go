package rule

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/artifact"
	"github.com/sagernet/sing-box/common/buildgate"
	"github.com/sagernet/sing-box/common/srs"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/deprecated"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/common/x/list"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/filemanager"
	"github.com/sagernet/sing/service/pause"

	"go4.org/netipx"
)

var _ adapter.RuleSet = (*RemoteRuleSet)(nil)

// remoteRuleSetHTTPTimeout bounds one refresh. The updater runs every remote rule-set
// sequentially, so without a per-client deadline a server that completes the handshake and then
// never sends response headers blocks every later rule-set for the life of the session.
const remoteRuleSetHTTPTimeout = 5 * time.Minute

type RemoteRuleSet struct {
	ctx            context.Context
	cancel         context.CancelFunc
	logger         logger.ContextLogger
	outbound       adapter.OutboundManager
	tag            string
	url            string
	urlHash        [32]byte
	initialPath    string
	options        option.RuleSet
	updateInterval time.Duration
	httpClient     *http.Client
	access         sync.RWMutex
	rules          []adapter.HeadlessRule
	metadata       adapter.RuleSetMetadata
	lastUpdated    time.Time
	lastEtag       string
	metaAccess     sync.Mutex
	cacheFile      adapter.CacheFile
	pauseManager   pause.Manager
	callbacks      list.List[adapter.RuleSetUpdateCallback]
	refs           atomic.Int32
	closed         atomic.Bool
	// artifactStore is the versioned store the downloaded bytes are published into, or nil when
	// it could not be opened (the legacy cache keeps working in that case). artifactKey names the
	// store entry for this rule set: its tag and source URL, so two tags pointing at one document
	// share a version and two sources never do.
	artifactStore *artifact.Store
	artifactKey   string
	// artifactLease is the source version the live rules were built from. It is held until the
	// next publish replaces it or the set closes, so a collector can never remove the bytes a
	// live rule set still needs.
	artifactLease *artifact.Version
	// derivedCache reuses the compiled SRSM of the exact bytes a source version holds, so a warm
	// start or a 200 of unchanged content does not parse and convert the document again. It is nil
	// when this platform does not serve rule sets from a mapping or when no persistent store is
	// available; every use is guarded, and it can only make a load cheaper, never change its result.
	derivedCache *derivedRuleSetCache
	// generation orders overlapping refreshes: a fetch that started before another one must not
	// publish after the newer one committed. It is compared immediately before the live rules are
	// swapped in.
	generation atomic.Uint64
	// tailAccess makes the post-fetch bookkeeping (generation recheck, update metadata and the
	// legacy cache write) one step across overlapping refreshes. Without it the older refresh can
	// pass its generation check, pause before SaveRuleSet while a newer refresh completes, and
	// then write its superseded bytes and ETag over the newer cache entry.
	tailAccess sync.Mutex
}

func NewRemoteRuleSet(ctx context.Context, logger logger.ContextLogger, tag string, options option.RuleSet) (*RemoteRuleSet, error) {
	ctx, cancel := context.WithCancel(ctx)
	var updateInterval time.Duration
	if options.RemoteOptions.UpdateInterval > 0 {
		updateInterval = time.Duration(options.RemoteOptions.UpdateInterval)
	} else {
		updateInterval = 24 * time.Hour
	}
	var initialPath string
	if options.RemoteOptions.InitialPath != "" {
		initialPath = filemanager.BasePath(ctx, strings.ReplaceAll(options.RemoteOptions.InitialPath, C.RuleSetTagPlaceholder, tag))
		initialPath, _ = filepath.Abs(initialPath)
	}
	url := strings.ReplaceAll(options.RemoteOptions.URL, C.RuleSetTagPlaceholder, tag)
	return &RemoteRuleSet{
		ctx:            ctx,
		cancel:         cancel,
		outbound:       service.FromContext[adapter.OutboundManager](ctx),
		logger:         logger,
		tag:            tag,
		url:            url,
		urlHash:        sha256.Sum256([]byte(url)),
		initialPath:    initialPath,
		options:        options,
		updateInterval: updateInterval,
		pauseManager:   service.FromContext[pause.Manager](ctx),
	}, nil
}

func (s *RemoteRuleSet) Name() string {
	return s.tag
}

// currentRules returns the published rule slice, or nil once it has been released.
//
// Every read of `rules` goes through here or through a lock held for a longer section, because the
// slice is written from three places that are NOT the caller: `loadBytes` publishes a new one on each
// update, `updateOnce` and `Cleanup` release it when nothing references the set any more, and `Close`
// releases it on shutdown. `Match` runs on the dial path while a reload can be in flight, so reading
// the field directly is exactly the race `go test -race` reported between `loadBytes` and `Match`.
//
// The snapshot is taken under the read lock and used after it is dropped. That is sound because a
// published slice is never mutated in place - an update assigns a brand new slice - so the header this
// returns stays valid and keeps pointing at immutable contents. Holding the lock for the whole match
// would work too, but it would block a reload for the duration of a packet's rule evaluation for no
// benefit.
func (s *RemoteRuleSet) currentRules() []adapter.HeadlessRule {
	s.access.RLock()
	defer s.access.RUnlock()
	return s.rules
}

func (s *RemoteRuleSet) String() string {
	return strings.Join(F.MapToString(s.currentRules()), " ")
}

func (s *RemoteRuleSet) StartContext(ctx context.Context, startContext *adapter.HTTPStartContext) error {
	s.cacheFile = service.FromContext[adapter.CacheFile](s.ctx)
	s.openArtifactStore()
	transport, err := s.resolveTransport()
	if err != nil {
		return E.Cause(err, "create rule-set http client")
	}
	startContext.Register(transport)
	s.httpClient = &http.Client{Transport: transport, Timeout: remoteRuleSetHTTPTimeout}
	restored := false
	if s.artifactStore != nil {
		var restoreErr error
		restored, restoreErr = s.restoreStoredRuleSet()
		if restoreErr != nil {
			return E.Cause(restoreErr, "restore rule-set ", s.tag)
		}
	}
	if !restored && s.cacheFile != nil {
		restored = s.restoreCachedRuleSet()
	}
	var loadedFromInitialPath bool
	if !restored && s.lastUpdateTime().IsZero() && s.initialPath != "" {
		var content []byte
		content, err = filemanager.ReadFile(s.ctx, s.initialPath)
		if err == nil {
			err = s.loadBytes(content)
		}
		if err != nil {
			s.logger.Warn(E.Cause(err, "load initial rule-set from ", s.initialPath))
		} else {
			loadedFromInitialPath = true
		}
	}
	if s.lastUpdateTime().IsZero() && !loadedFromInitialPath {
		err = s.fetch(ctx, true)
		if err != nil {
			return E.Cause(err, "initial rule-set: ", s.tag)
		}
	}
	return nil
}

// openArtifactStore prepares the versioned store the downloaded bytes are kept in.
//
// The store lives under the process's file base directory, next to the other persisted state, and
// every rule set opens the same directory: the store shares leases across handles by canonical
// path, so one rule set's collector cannot remove another's live version.
func (s *RemoteRuleSet) openArtifactStore() {
	// A context without a file base has nowhere persistent to put versions; do not create a
	// directory in the process working directory.
	base := filemanager.BasePath(s.ctx, "")
	if base == "" {
		return
	}
	store, err := artifact.Open(filepath.Join(base, "rule-set-artifacts"))
	if err != nil {
		s.logger.Warn(E.Cause(err, "open rule-set artifact store"))
		return
	}
	s.artifactStore = store
	s.artifactKey = artifactKeyFor(s.tag, s.url)
	// The derived cache shares the source store (one directory, one lease table) and is active only
	// where a rule set is served from a mapping, which today is iOS. It is initialised here, next to
	// the store it uses, so every caller that opens the store gets the same behaviour.
	if mmapRuleSetPlatform {
		s.derivedCache = &derivedRuleSetCache{ctx: s.ctx, store: store, logger: s.logger}
	}
}

// artifactKeyFor names the store entry for one rule set: the tag (sanitised, because it becomes a
// directory name) and a digest of the source URL. The URL is part of the identity so re-pointing a
// tag at another document does not load the previous document's bytes as if they were current.
func artifactKeyFor(tag string, sourceURL string) string {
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
		name = "rule-set"
	}
	digest := sha256.Sum256([]byte(sourceURL))
	return name + "-" + hex.EncodeToString(digest[:8])
}

// newArtifactManifest records what produced the bytes and what they are: the format, the build
// that wrote them, the tag, and the exact source URL (with its digest, so two URLs that sanitise
// to the same key are still distinguishable in the manifest).
func (s *RemoteRuleSet) newArtifactManifest() artifact.Manifest {
	return artifact.NewManifest(
		"rule-set/"+s.options.Format,
		C.Version,
		"tag="+s.tag,
		"url="+s.url,
		"url-sha256="+hex.EncodeToString(s.urlHash[:]),
		"cache-key="+s.tag,
	)
}

// referenceSet returns the per-Box record of exact artifact versions, or nil outside a Box.
func (s *RemoteRuleSet) referenceSet() *artifact.ReferenceSet {
	return service.FromContext[*artifact.ReferenceSet](s.ctx)
}

// restoreStoredRuleSet loads the stored version this Box is pinned to, or the newest one when the
// configuration did not name a version.
//
// A pinned version that cannot be loaded is NOT replaced with the newest one: that would report a
// recovery of the old configuration while serving different rules. The only substitute accepted is
// the legacy cache bytes when their digest IS the pinned digest (the cache is then used to repair
// the damaged version). Otherwise the caller gets an error and the start fails honestly.
func (s *RemoteRuleSet) restoreStoredRuleSet() (bool, error) {
	references := s.referenceSet()
	var pinnedID string
	pinned := false
	if references != nil {
		pinnedID, pinned = references.Pinned(s.artifactKey)
	}
	var version *artifact.Version
	if pinned {
		loaded, err := s.artifactStore.LoadExact(s.artifactKey, pinnedID)
		if err == nil {
			version = loaded
		} else {
			repaired, repairErr := s.repairPinnedFromCache(pinnedID)
			if repairErr != nil {
				return false, E.Cause(err, "pinned rule-set version ", pinnedID, " is unavailable and the cache does not hold it: ", repairErr)
			}
			s.logger.Warn("pinned rule-set version ", pinnedID, " was missing or damaged; restored from the legacy cache")
			version = repaired
		}
	} else {
		loaded, err := s.artifactStore.Load(s.artifactKey)
		if err != nil {
			return false, nil
		}
		version = loaded
	}
	if err := s.publishStoredVersion(version); err != nil {
		version.Release()
		s.logger.Warn(E.Cause(err, "restore stored rule-set, will refetch"))
		return false, nil
	}
	s.setUpdateMetadata(time.Unix(0, version.Manifest().Created), "")
	return true, nil
}

// publishStoredVersion builds one stored version and installs its rules, lease and reference in a
// single commit.
//
// The stored bytes are the authority, and their digest/size are already verified by the store. A
// derived conversion of exactly those bytes is tried first: a hit builds the rules from the mapping
// without reading or parsing the source. Any failure of the hit is about THIS Box's context (an
// option it refuses), so it falls back to the source; a miss parses the source and publishes the
// conversion for the next start.
func (s *RemoteRuleSet) publishStoredVersion(version *artifact.Version) error {
	storedManifest := version.Manifest()
	derived := s.remoteDerivedIdentity(storedManifest.Digest, storedManifest.Size)
	if mapped, hit := s.openDerivedRuleSet(derived); hit {
		rules, metadata, buildErr := s.buildRulesFrom(mapped)
		if buildErr == nil {
			return s.commitGeneration(0, rules, metadata, version)
		}
		// The conversion is of these exact bytes, so this is not cache corruption: leave the
		// artifact for a Box whose context accepts it and load the source for this one.
		s.logger.Debug(E.Cause(buildErr, "derived rule-set is unusable for rule-set ", s.tag, ", re-parsing the source"))
	}
	content, err := os.ReadFile(version.Path())
	if err != nil {
		return E.Cause(err, "read stored rule-set")
	}
	// The store verified this version's digest when it was loaded. Reading the file again gives a
	// second chance for the name to have changed (an in-place write, a sync tool, a concurrent
	// repair); parsing whatever is there now would attribute another document's rules to the
	// verified digest. Re-check the bytes we actually hold before they become the live generation.
	contentSum := sha256.Sum256(content)
	if int64(len(content)) != storedManifest.Size || hex.EncodeToString(contentSum[:]) != storedManifest.Digest {
		return E.New("stored rule-set ", storedManifest.Digest, " changed on disk after it was verified")
	}
	ruleSet, err := s.decodeRuleSet(content)
	if err != nil {
		return err
	}
	rules, metadata, err := s.buildRulesFor(ruleSet, derived)
	if err != nil {
		return err
	}
	return s.commitGeneration(0, rules, metadata, version)
}

// repairPinnedFromCache recreates a damaged pinned version from the legacy cache, and only when the
// cache holds exactly the pinned bytes. The repaired version is returned leased.
func (s *RemoteRuleSet) repairPinnedFromCache(pinnedID string) (*artifact.Version, error) {
	if s.cacheFile == nil {
		return nil, E.New("no legacy cache is configured")
	}
	savedSet := s.cacheFile.LoadRuleSet(s.tag)
	if savedSet == nil {
		return nil, E.New("the legacy cache has no entry for ", s.tag)
	}
	if len(savedSet.URLHash) > 0 && !bytes.Equal(savedSet.URLHash, s.urlHash[:]) {
		return nil, E.New("the legacy cache was downloaded from another URL")
	}
	sum := sha256.Sum256(savedSet.Content)
	if hex.EncodeToString(sum[:]) != pinnedID {
		return nil, E.New("the legacy cache holds another version")
	}
	manifest := s.newArtifactManifest()
	if !savedSet.LastUpdated.IsZero() {
		manifest.Created = savedSet.LastUpdated.UnixNano()
	}
	// A corrupt entry under the same name must be removed first, or Commit would keep it.
	_ = s.artifactStore.Discard(s.artifactKey, pinnedID)
	version, err := s.artifactStore.Commit(s.artifactKey, manifest, bytes.NewReader(savedSet.Content))
	if err != nil {
		return nil, err
	}
	return version, nil
}

// restoreCachedRuleSet reads the legacy single-slot cache. An installation that predates the
// versioned store keeps its rules, and the bytes are migrated into the store once so the next
// start (and a pinned recovery) can find them there. The legacy cache is not removed: an older
// build that only knows the cache keeps working.
func (s *RemoteRuleSet) restoreCachedRuleSet() bool {
	savedSet := s.cacheFile.LoadRuleSet(s.tag)
	if savedSet == nil {
		return false
	}
	if len(savedSet.URLHash) > 0 && !bytes.Equal(savedSet.URLHash, s.urlHash[:]) {
		s.logger.Info("cached rule-set was downloaded from another URL, will refetch")
		return false
	}
	// The cached bytes are a stable source identity even before they are migrated into the artifact
	// store, so the conversion of exactly these bytes can be reused here too. A derived hit skips
	// the parse; the migration commit below still publishes the source version.
	content := savedSet.Content
	sum := sha256.Sum256(content)
	derived := s.remoteDerivedIdentity(hex.EncodeToString(sum[:]), int64(len(content)))
	var (
		rules    []adapter.HeadlessRule
		metadata adapter.RuleSetMetadata
		built    bool
	)
	if mapped, hit := s.openDerivedRuleSet(derived); hit {
		builtRules, buildMetadata, buildErr := s.buildRulesFrom(mapped)
		if buildErr == nil {
			rules, metadata, built = builtRules, buildMetadata, true
		} else {
			s.logger.Debug(E.Cause(buildErr, "derived rule-set is unusable for rule-set ", s.tag, ", re-parsing the cached source"))
		}
	}
	if !built {
		ruleSet, err := s.decodeRuleSet(content)
		if err != nil {
			s.logger.Warn(E.Cause(err, "restore cached rule-set, will refetch"))
			return false
		}
		builtRules, buildMetadata, buildErr := s.buildRulesFor(ruleSet, derived)
		if buildErr != nil {
			s.logger.Warn(E.Cause(buildErr, "restore cached rule-set, will refetch"))
			return false
		}
		rules, metadata = builtRules, buildMetadata
	}
	if s.artifactStore != nil {
		manifest := s.newArtifactManifest()
		if !savedSet.LastUpdated.IsZero() {
			manifest.Created = savedSet.LastUpdated.UnixNano()
		}
		version, commitErr := s.artifactStore.Commit(s.artifactKey, manifest, bytes.NewReader(savedSet.Content))
		if commitErr == nil {
			if publishErr := s.commitGeneration(0, rules, metadata, version); publishErr == nil {
				s.setUpdateMetadata(savedSet.LastUpdated, savedSet.LastEtag)
				return true
			}
			version.Release()
		} else {
			s.logger.Warn(E.Cause(commitErr, "migrate cached rule-set"))
		}
	}
	if err := s.commitGeneration(0, rules, metadata, nil); err != nil {
		s.logger.Warn(E.Cause(err, "publish cached rule-set"))
		return false
	}
	s.setUpdateMetadata(savedSet.LastUpdated, savedSet.LastEtag)
	return true
}

// lastUpdateTime and updateMetadata read the refresh bookkeeping under the lock that concurrent
// refreshes write it through.
func (s *RemoteRuleSet) lastUpdateTime() time.Time {
	s.metaAccess.Lock()
	defer s.metaAccess.Unlock()
	return s.lastUpdated
}

func (s *RemoteRuleSet) updateMetadata() (time.Time, string) {
	s.metaAccess.Lock()
	defer s.metaAccess.Unlock()
	return s.lastUpdated, s.lastEtag
}

func (s *RemoteRuleSet) setUpdateMetadata(updated time.Time, etag string) {
	s.metaAccess.Lock()
	s.lastUpdated = updated
	s.lastEtag = etag
	s.metaAccess.Unlock()
}

// errRuleSetSuperseded is returned by a refresh whose generation was replaced while it worked.
var errRuleSetSuperseded = E.New("rule-set update superseded by a newer one")

// hasResidentRules reports whether this rule-set is currently serving a version, which is what
// decides the build's overlap shape: a refresh of a resident version keeps the old matcher alive
// while the new document is parsed and built, while the FIRST load of a rule-set replaces nothing.
func (s *RemoteRuleSet) hasResidentRules() bool {
	s.access.Lock()
	defer s.access.Unlock()
	return s.rules != nil
}

// commitGeneration is the ONE publication owner: the generation check, the live rules/metadata
// swap, the artifact lease and the exact reference are installed together under the rule-set lock.
//
// Notifications run after the commit and outside the lock, so a callback observes the committed
// state and can even trigger another refresh without deadlocking. A generation that was replaced
// while it worked changes nothing - not the rules, not the lease, not the recorded digest.
func (s *RemoteRuleSet) commitGeneration(generation uint64, rules []adapter.HeadlessRule, metadata adapter.RuleSetMetadata, version *artifact.Version) error {
	s.access.Lock()
	if s.closed.Load() {
		s.access.Unlock()
		return E.New("rule-set is closed")
	}
	if generation != 0 && s.generation.Load() != generation {
		s.access.Unlock()
		return errRuleSetSuperseded
	}
	previous := s.artifactLease
	if version != nil {
		s.artifactLease = version
		// Recorded inside the same lock as the lease: a late completion can never write an older
		// digest over the one belonging to the live rules.
		s.recordArtifactLocked(version)
	}
	s.metadata = metadata
	s.rules = rules
	callbacks := s.callbacks.Array()
	s.access.Unlock()
	if previous != nil && previous != version {
		previous.Release()
	}
	if s.closed.Load() {
		return nil
	}
	for _, callback := range callbacks {
		callback(s)
	}
	return nil
}

// recordArtifactLocked records a version's digest. The caller holds s.access.
func (s *RemoteRuleSet) recordArtifactLocked(version *artifact.Version) {
	if version == nil {
		return
	}
	if references := s.referenceSet(); references != nil {
		references.Record(s.artifactKey, version.ID())
	}
}

// Metadata returns the committed rule-set metadata.
func (s *RemoteRuleSet) Metadata() adapter.RuleSetMetadata {
	s.access.RLock()
	defer s.access.RUnlock()
	return s.metadata
}

func (s *RemoteRuleSet) ExtractIPSet() []*netipx.IPSet {
	s.access.RLock()
	defer s.access.RUnlock()
	return common.FlatMap(s.rules, extractIPSetFromRule)
}

func (s *RemoteRuleSet) IncRef() {
	s.refs.Add(1)
}

func (s *RemoteRuleSet) DecRef() {
	if s.refs.Add(-1) < 0 {
		panic("rule-set: negative refs")
	}
}

func (s *RemoteRuleSet) Cleanup() {
	if s.refs.Load() == 0 {
		s.access.Lock()
		s.rules = nil
		s.access.Unlock()
	}
}

func (s *RemoteRuleSet) RegisterCallback(callback adapter.RuleSetUpdateCallback) *list.Element[adapter.RuleSetUpdateCallback] {
	s.access.Lock()
	defer s.access.Unlock()
	return s.callbacks.PushBack(callback)
}

func (s *RemoteRuleSet) UnregisterCallback(element *list.Element[adapter.RuleSetUpdateCallback]) {
	s.access.Lock()
	defer s.access.Unlock()
	s.callbacks.Remove(element)
}

func (s *RemoteRuleSet) loadBytes(content []byte) error {
	ruleSet, err := s.decodeRuleSet(content)
	if err != nil {
		return err
	}
	return s.publishRules(ruleSet)
}

// decodeRuleSet parses the downloaded bytes according to the declared format. It touches no live
// state: a candidate that fails here has published nothing.
func (s *RemoteRuleSet) decodeRuleSet(content []byte) (option.PlainRuleSetCompat, error) {
	remoteDerivedCounters.sourceDecodes.Add(1)
	switch s.options.Format {
	case C.RuleSetFormatSource:
		return json.UnmarshalExtended[option.PlainRuleSetCompat](content)
	case C.RuleSetFormatBinary:
		return srs.Read(bytes.NewReader(content), false)
	default:
		return option.PlainRuleSetCompat{}, E.New("unknown rule-set format: ", s.options.Format)
	}
}

// remoteDerivedIdentity returns the derived identity of one exact source version, or nil when the
// derived path is not active.
func (s *RemoteRuleSet) remoteDerivedIdentity(digest string, size int64) *derivedSource {
	if s.derivedCache == nil {
		return nil
	}
	return remoteDerivedSource(s.tag, s.artifactKey, derivedFormatName(s.options.Format), digest, size)
}

// openDerivedRuleSet tries the persisted conversion of one exact source version.
//
// The artifact store verified the artifact bytes and the derived manifest pins the same source
// digest, size and format, so a hit really is the conversion of these bytes; every context-dependent
// check still runs in buildRulesFrom. A hit transfers the store lease to the mapping (released when
// the last matcher is collected); a miss leaves nothing to release.
func (s *RemoteRuleSet) openDerivedRuleSet(source *derivedSource) (option.PlainRuleSetCompat, bool) {
	if s.derivedCache == nil || source == nil {
		return option.PlainRuleSetCompat{}, false
	}
	mapped, hit := s.derivedCache.open(source)
	if hit {
		remoteDerivedCounters.hits.Add(1)
		remoteDerivedTestPoint("derived-hit")
		return mapped, true
	}
	remoteDerivedCounters.misses.Add(1)
	remoteDerivedTestPoint("derived-miss")
	return option.PlainRuleSetCompat{}, false
}

// buildRulesFrom turns already-prepared options into the live rules and metadata. It is the shared
// tail of every load: a derived hit passes the mapped options straight here, so a hit performs no
// source decode, no SRSM write and no second mapping, but the same Upgrade, rule construction and
// metadata validation still run for THIS Box.
func (s *RemoteRuleSet) buildRulesFrom(ruleSet option.PlainRuleSetCompat) ([]adapter.HeadlessRule, adapter.RuleSetMetadata, error) {
	plainRuleSet, err := ruleSet.Upgrade()
	if err != nil {
		return nil, adapter.RuleSetMetadata{}, err
	}
	rules := make([]adapter.HeadlessRule, len(plainRuleSet.Rules))
	for i, ruleOptions := range plainRuleSet.Rules {
		rules[i], err = NewHeadlessRule(s.ctx, ruleOptions)
		if err != nil {
			return nil, adapter.RuleSetMetadata{}, E.Cause(err, "parse rule_set.rules.[", i, "]")
		}
	}
	metadata := buildRuleSetMetadata(plainRuleSet.Rules)
	err = validateRuleSetMetadataUpdate(s.ctx, s.tag, metadata)
	if err != nil {
		return nil, adapter.RuleSetMetadata{}, err
	}
	return rules, metadata, nil
}

// buildRules is the original path: hand the options to the platform's mmap helper and build from the
// result. It is used when the derived path is inactive (non-iOS, no store) or when a conversion could
// not be written.
func (s *RemoteRuleSet) buildRules(ruleSet option.PlainRuleSetCompat) ([]adapter.HeadlessRule, adapter.RuleSetMetadata, error) {
	remoteDerivedCounters.heapBuilds.Add(1)
	return s.buildRulesFrom(mmapRuleSet(s.ctx, s.logger, s.tag, ruleSet))
}

// buildRulesFor builds a freshly parsed document. With the derived path active the SRSM is written
// once, published as the conversion of these bytes, and the same file is mapped for this load -
// instead of a temp write that is thrown away. A failure to prepare the temp file falls back to the
// original helper, so the cache can only add work it can afford, never fail a load.
func (s *RemoteRuleSet) buildRulesFor(ruleSet option.PlainRuleSetCompat, derived *derivedSource) ([]adapter.HeadlessRule, adapter.RuleSetMetadata, error) {
	if s.derivedCache != nil && derived != nil {
		file, srsmDigest, srsmSize, ok := writeRuleSetMmapFile(s.ctx, s.logger, s.tag, ruleSet)
		if ok {
			defer file.Close()
			remoteDerivedCounters.srsmWrites.Add(1)
			rules, metadata, buildErr := s.buildRulesFrom(mapRuleSetMmapFile(s.logger, s.tag, file, ruleSet))
			if buildErr == nil {
				// Publish only after THIS Box accepted the build. The conversion itself is
				// context-independent, but a document this Box rejects should not become a cached
				// success for a Box that would reject it for the same reason; a compatible Box can
				// still rebuild it from the source.
				s.derivedCache.publish(derived, ruleSet.Version, srsmDigest, srsmSize, file)
			}
			return rules, metadata, buildErr
		}
	}
	return s.buildRules(ruleSet)
}

// loadBinaryStream parses a binary rule-set straight from the response body.
//
// # Why this is not just loadBytes without the slice
//
// A binary rule-set is already a stream (`srs.Read` decompresses it as it parses), and the parsed
// form is compact: the v3+ format stores a succinct matcher, not the domain strings. Reading the
// whole compressed body into a []byte first therefore adds a second, temporary copy of the entire
// download to the load's peak for no parsing benefit. On a memory-limited platform that peak is
// what matters: a 10 MiB rule-set costs 10 MiB of avoidable transient on top of the parsed form.
//
// The cache path cannot use this: `CacheFile.SaveRuleSet` takes the bytes and stores them, so the
// download must be retained in some form. The streaming path is therefore used only when there is
// no cache file to write; a cached profile keeps the previous behaviour exactly.
//
// # Why the body is drained after parsing
//
// `srs.Read` now verifies its own zlib stream (checksum and truncation), but it stops at the end of
// that stream: bytes after it, or a body shorter than the HTTP framing claims once the zlib stream
// is complete, are outside the parser's view. The read-all path read the body to EOF, so such a
// download failed the update. Draining preserves that HTTP-level check, and copies the remainder
// through one small buffer instead of retaining it, so the peak win stands.
//
// The drain happens BEFORE publish, and its error is returned, for that reason. (It also lets
// net/http return the connection to the idle pool, but the updater closes idle connections after
// every non-initial refresh anyway; the framing check is the load-bearing reason.)
func (s *RemoteRuleSet) loadBinaryStream(body io.ReadCloser, generation uint64) error {
	remoteDerivedCounters.sourceDecodes.Add(1)
	ruleSet, err := srs.Read(body, false)
	if err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, body)
	if err != nil {
		return err
	}
	rules, metadata, err := s.buildRules(ruleSet)
	if err != nil {
		return err
	}
	return s.commitGeneration(generation, rules, metadata, nil)
}

// publishRules builds and publishes one parsed generation. It is used by the paths that are not a
// network refresh (the initial path and the cache restore), where there is no generation to order.
func (s *RemoteRuleSet) publishRules(ruleSet option.PlainRuleSetCompat) error {
	rules, metadata, err := s.buildRules(ruleSet)
	if err != nil {
		return err
	}
	return s.publishBuilt(rules, metadata)
}

// publishBuilt installs a generation that is not a network refresh (the initial path), where there
// is no generation to compare.
func (s *RemoteRuleSet) publishBuilt(rules []adapter.HeadlessRule, metadata adapter.RuleSetMetadata) error {
	return s.commitGeneration(0, rules, metadata, nil)
}

func (s *RemoteRuleSet) updateOnce() error {
	err := s.fetch(s.ctx, false)
	if err != nil {
		if errors.Is(err, buildgate.ErrDeferred) {
			// A deferral is a safe, retryable pressure decision; the updater retries it with
			// backoff. Logging each refusal at Error would make a long Critical episode noisy.
			s.logger.Debug("fetch rule-set ", s.tag, " deferred: ", err)
		} else {
			s.logger.Error("fetch rule-set ", s.tag, ": ", err)
		}
	} else if s.refs.Load() == 0 {
		s.access.Lock()
		s.rules = nil
		s.access.Unlock()
	}
	return err
}

func (s *RemoteRuleSet) fetch(ctx context.Context, isStart bool) (fetchErr error) {
	s.logger.Debug("updating rule-set ", s.tag, " from URL: ", s.url)
	// One refresh attempt is one generation. A refresh that started earlier and finishes later
	// must not publish over the one that started after it; the generation is checked immediately
	// before the live rules are swapped.
	generation := s.generation.Add(1)
	started := time.Now()
	request, err := http.NewRequest("GET", s.url, nil)
	if err != nil {
		return err
	}
	_, lastEtag := s.updateMetadata()
	if lastEtag != "" {
		request.Header.Set("If-None-Match", lastEtag)
	}
	if !isStart {
		defer s.httpClient.CloseIdleConnections()
	}
	// F03: a rule-set refresh is a BUILD - it downloads a document, parses it into a matcher
	// index and swaps it in - so it shares the box's build reservation with provider refreshes.
	// The reservation is taken BEFORE the request: a deferred build must not download at all,
	// and the version currently serving traffic stays untouched.
	//
	// The overlap shape is declared from what this rule-set currently serves: a refresh replaces a
	// resident matcher (old document + new document), while the first load of a rule-set replaces
	// nothing (Q20: the budget must describe both, not charge every build an old document).
	buildReservation, buildErr := buildgate.AcquireBuildFromContext(ctx, buildgate.BuildOptions{
		HasPreviousVersion: s.hasResidentRules(),
	})
	if buildErr != nil {
		s.logger.Debug("rule-set ", s.tag, " build deferred: ", buildErr)
		return buildErr
	}
	buildSucceeded := false
	// The outcome is the refresh's own: an error fails, a completed publish or not-modified answer
	// succeeds, and a refresh a later generation superseded declares neither - it returns its slot
	// without claiming a result it did not produce.
	defer func() {
		switch {
		case fetchErr != nil:
			buildReservation.Fail()
		case buildSucceeded:
			buildReservation.Succeed()
		default:
			buildReservation.Release()
		}
	}()
	response, err := s.httpClient.Do(request.WithContext(ctx))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNotModified:
		// A 304 from a refresh that has already been superseded says nothing about the newer one.
		// The check and the bookkeeping it protects run under tailAccess: a newer refresh can
		// otherwise finish between them and have its cache entry and ETag overwritten here.
		committed := false
		func() {
			s.tailAccess.Lock()
			defer s.tailAccess.Unlock()
			if s.closed.Load() || s.generation.Load() != generation {
				return
			}
			updated := time.Now()
			s.setUpdateMetadata(updated, lastEtag)
			if s.cacheFile != nil {
				savedRuleSet := s.cacheFile.LoadRuleSet(s.tag)
				if savedRuleSet != nil {
					savedRuleSet.LastUpdated = updated
					savedRuleSet.URLHash = s.urlHash[:]
					err = s.cacheFile.SaveRuleSet(s.tag, savedRuleSet)
					if err != nil {
						s.logger.Error("save rule-set updated time: ", err)
						return
					}
				}
			}
			s.logger.Info("update rule-set ", s.tag, ": not modified")
			committed = true
		}()
		if committed {
			buildSucceeded = true
		}
		return nil
	default:
		return E.New("unexpected status: ", response.Status)
	}
	var content []byte
	switch {
	case s.artifactStore != nil:
		manifest := s.newArtifactManifest()
		manifest.Created = started.UnixNano()
		staged, stageErr := s.artifactStore.Stage(s.artifactKey, manifest, response.Body, maxRemoteRuleSetSize)
		if stageErr != nil {
			return E.Cause(stageErr, "stage rule-set download")
		}
		if s.cacheFile != nil {
			// The legacy cache stores bytes; only a profile that still writes it pays for the slice.
			content, err = os.ReadFile(staged.Path())
			if err != nil {
				staged.Discard()
				return err
			}
		}
		err = s.publishStaged(staged, generation)
	case s.cacheFile == nil && s.options.Format == C.RuleSetFormatBinary:
		// No store and no cache to write, so the download does not need to exist as a slice: parse
		// the stream. A configured store streams to disk and validates the staged file; a cache
		// needs the bytes to save them.
		err = s.loadBinaryStream(response.Body, generation)
	default:
		content, err = io.ReadAll(response.Body)
		if err != nil {
			return err
		}
		err = s.publishDownload(content, started, generation)
	}
	if err != nil {
		return err
	}
	// A refresh that was superseded while it worked must not write its ETag, its update time or
	// its cache entry over the newer generation's. The recheck, metadata update and cache write
	// are one guarded step: checking before SaveRuleSet without a lock lets an older refresh
	// pass the check, wait until a newer refresh finishes, and write its superseded entry last.
	committed := false
	func() {
		s.tailAccess.Lock()
		defer s.tailAccess.Unlock()
		if s.closed.Load() || s.generation.Load() != generation {
			return
		}
		eTagHeader := response.Header.Get("Etag")
		finalEtag := lastEtag
		if eTagHeader != "" {
			finalEtag = eTagHeader
		}
		updated := time.Now()
		s.setUpdateMetadata(updated, finalEtag)
		if s.cacheFile != nil {
			err = s.cacheFile.SaveRuleSet(s.tag, &adapter.SavedBinary{
				LastUpdated: updated,
				Content:     content,
				LastEtag:    finalEtag,
				URLHash:     s.urlHash[:],
			})
			if err != nil {
				s.logger.Error("save rule-set cache: ", err)
			}
		}
		committed = true
	}()
	if !committed {
		return nil
	}
	s.logger.Info("updated rule-set ", s.tag)
	buildSucceeded = true
	return nil
}

// publishDownload turns one downloaded body into a validated generation, stores the bytes as a
// version, and only then swaps the live rules in.
//
// The order is the contract: a body that does not parse or does not build publishes nothing; a
// version is committed before the rules that were built from it become live, so the lease this
// rule set takes can always be traced to the bytes it is serving; and a refresh superseded while
// it worked commits no live change, even though it may have stored its bytes.
func (s *RemoteRuleSet) publishDownload(content []byte, started time.Time, generation uint64) error {
	ruleSet, err := s.decodeRuleSet(content)
	if err != nil {
		return err
	}
	rules, metadata, err := s.buildRules(ruleSet)
	if err != nil {
		return err
	}
	var version *artifact.Version
	if s.artifactStore != nil {
		manifest := s.newArtifactManifest()
		// Created is the time the REFRESH STARTED, not the time it finished: an older refresh
		// that finishes later must not become the "newest" version a restart loads.
		manifest.Created = started.UnixNano()
		version, err = s.artifactStore.Commit(s.artifactKey, manifest, bytes.NewReader(content))
		if err != nil {
			return E.Cause(err, "store rule-set artifact")
		}
	}
	if err = s.commitGeneration(generation, rules, metadata, version); err != nil {
		if version != nil {
			version.Release()
		}
		return err
	}
	s.collectArtifacts()
	return nil
}

// maxRemoteRuleSetSize bounds one download written to the artifact store. It is a safety limit
// for an untrusted source, not a product limit; a real rule set is far below it.
var maxRemoteRuleSetSize int64 = 64 << 20

// publishStaged validates a streamed temp artifact and publishes it as one generation.
//
// The body was never held in memory: Stage streamed it into the store with a byte limit while
// hashing it, and this function parses it from the staged file. Only after the format, compression
// tail and build checks pass does Publish make it visible, and the generation commit installs the
// rules, lease and reference together.
//
// With the derived path active, the staged digest identifies the exact downloaded bytes, so a
// conversion of the same bytes is tried BEFORE the source is parsed: a hit builds the rules from the
// mapping and still publishes the source artifact (the source remains the authority), while a miss
// parses as before and publishes the conversion for the next fetch.
func (s *RemoteRuleSet) publishStaged(staged *artifact.StagedVersion, generation uint64) error {
	stagedManifest := staged.Manifest()
	derived := s.remoteDerivedIdentity(stagedManifest.Digest, stagedManifest.Size)
	if remoteStagedTestHook != nil {
		remoteStagedTestHook(staged.Path())
	}
	if mapped, hit := s.openDerivedRuleSet(derived); hit {
		rules, metadata, buildErr := s.buildRulesFrom(mapped)
		if buildErr == nil {
			// The conversion is of the bytes Stage hashed; the source artifact published below must
			// still be exactly those bytes, or a later restart would load a different document under
			// the digest this generation recorded.
			if !s.stagedMatches(staged, stagedManifest) {
				staged.Discard()
				return E.New("staged rule-set ", stagedManifest.Digest, " changed before it was published")
			}
			remoteDerivedTestPoint("before-source-publish")
			version, publishErr := staged.Publish()
			if publishErr != nil {
				return publishErr
			}
			remoteDerivedTestPoint("before-commit")
			if commitErr := s.commitGeneration(generation, rules, metadata, version); commitErr != nil {
				version.Release()
				return commitErr
			}
			s.collectArtifacts()
			return nil
		}
		s.logger.Debug(E.Cause(buildErr, "derived rule-set is unusable for rule-set ", s.tag, ", re-parsing the source"))
	}
	var (
		ruleSet option.PlainRuleSetCompat
		err     error
	)
	if s.options.Format == C.RuleSetFormatBinary {
		file, openErr := os.Open(staged.Path())
		if openErr != nil {
			staged.Discard()
			return openErr
		}
		// Hash the exact bytes the parser consumes (plus the tail drain), so a rewrite of the staged
		// file between Stage and parse cannot become the source of a conversion published under the
		// staged digest.
		hasher := sha256.New()
		counted := &countingReader{reader: io.TeeReader(file, hasher)}
		remoteDerivedCounters.sourceDecodes.Add(1)
		ruleSet, err = srs.Read(counted, false)
		if err == nil {
			// The parser stops at the end of the zlib stream; drain the rest so a body shorter
			// than its HTTP framing still fails, exactly as the read-all path did.
			_, err = io.Copy(io.Discard, counted)
		}
		_ = file.Close()
		if err == nil && (counted.count != stagedManifest.Size || hex.EncodeToString(hasher.Sum(nil)) != stagedManifest.Digest) {
			staged.Discard()
			return E.New("staged rule-set ", stagedManifest.Digest, " changed before it was parsed")
		}
	} else {
		var content []byte
		content, err = os.ReadFile(staged.Path())
		if err == nil {
			contentSum := sha256.Sum256(content)
			if int64(len(content)) != stagedManifest.Size || hex.EncodeToString(contentSum[:]) != stagedManifest.Digest {
				staged.Discard()
				return E.New("staged rule-set ", stagedManifest.Digest, " changed before it was parsed")
			}
			ruleSet, err = s.decodeRuleSet(content)
		}
	}
	if err != nil {
		staged.Discard()
		return err
	}
	rules, metadata, err := s.buildRulesFor(ruleSet, derived)
	if err != nil {
		staged.Discard()
		return err
	}
	// The build may take a while; re-check the bytes that are about to become this generation.
	if !s.stagedMatches(staged, stagedManifest) {
		staged.Discard()
		return E.New("staged rule-set ", stagedManifest.Digest, " changed before it was published")
	}
	remoteDerivedTestPoint("before-source-publish")
	version, err := staged.Publish()
	if err != nil {
		return err
	}
	remoteDerivedTestPoint("before-commit")
	if err = s.commitGeneration(generation, rules, metadata, version); err != nil {
		version.Release()
		return err
	}
	s.collectArtifacts()
	return nil
}

// stagedMatches reports whether the staged file still holds exactly the bytes Stage hashed. The
// source artifact is the authority a restart reloads, so it cannot be published when a concurrent
// writer changed the temp file after staging.
func (s *RemoteRuleSet) stagedMatches(staged *artifact.StagedVersion, manifest artifact.Manifest) bool {
	file, err := os.Open(staged.Path())
	if err != nil {
		return false
	}
	defer file.Close()
	hasher := sha256.New()
	written, err := io.Copy(hasher, file)
	if err != nil || written != manifest.Size {
		return false
	}
	return hex.EncodeToString(hasher.Sum(nil)) == manifest.Digest
}

// countingReader counts the bytes a parser consumed through it.
type countingReader struct {
	reader io.Reader
	count  int64
}

func (r *countingReader) Read(p []byte) (int, error) {
	read, err := r.reader.Read(p)
	r.count += int64(read)
	return read, err
}

// collectArtifacts removes older unleased versions, keeping the live version's lease and the
// last-good reference a recovery may still name.
func (s *RemoteRuleSet) collectArtifacts() {
	if s.artifactStore == nil {
		return
	}
	var retained []string
	if references := s.referenceSet(); references != nil {
		if retainedID, ok := references.RetainedID(s.artifactKey); ok {
			retained = append(retained, retainedID)
		}
	}
	if collectErr := s.artifactStore.Collect(s.artifactKey, retained...); collectErr != nil {
		s.logger.Warn(E.Cause(collectErr, "collect rule-set artifacts"))
	}
}

func (s *RemoteRuleSet) resolveTransport() (adapter.HTTPTransport, error) {
	httpClientManager := service.FromContext[adapter.HTTPClientManager](s.ctx)
	if s.options.RemoteOptions.HTTPClient != nil && !s.options.RemoteOptions.HTTPClient.IsEmpty() {
		if s.options.RemoteOptions.DownloadDetour != "" { //nolint:staticcheck
			return nil, E.New("http_client is conflict with deprecated download_detour field")
		}
		return httpClientManager.ResolveTransport(s.ctx, s.logger, *s.options.RemoteOptions.HTTPClient)
	}
	if s.options.RemoteOptions.DownloadDetour != "" { //nolint:staticcheck
		deprecated.Report(s.ctx, deprecated.OptionLegacyRuleSetDownloadDetour)
		return httpClientManager.ResolveTransport(s.ctx, s.logger, option.HTTPClientOptions{
			DialerOptions: option.DialerOptions{
				Detour: s.options.RemoteOptions.DownloadDetour, //nolint:staticcheck
			},
			DisableEmptyDirectCheck: true,
		})
	}
	// This is the shape the note `implicit-default-http-client` names: a remote rule-set with no
	// `http_client` of its own, downloading through the client the Box built at start. The report
	// lives HERE rather than in the transport's initializer because the initializer is shared with
	// every other consumer of the default client (an outbound provider with no `http_client` is the
	// one that matters): reporting at construction turned one deprecated shape into a modal warning
	// for configurations that never used it - a provider-based subscription showed "Deprecated
	// Warning" on every start while the user had no field to change.
	deprecated.Report(s.ctx, deprecated.OptionImplicitDefaultHTTPClient)
	defaultTransport := httpClientManager.DefaultTransport()
	if defaultTransport == nil {
		return nil, E.New("default http client transport is not initialized")
	}
	return defaultTransport, nil
}

func (s *RemoteRuleSet) Close() error {
	// Close is part of the same tail boundary as a refresh's metadata/cache commit. Acquiring the
	// tail lock first waits for an in-flight SaveRuleSet and holds the boundary while closed is
	// set, so no old same-tag instance can write its cache entry after Close returns and a new
	// owner takes the tag. A tail that starts while Close holds this lock sees closed and skips
	// its write.
	s.tailAccess.Lock()
	defer s.tailAccess.Unlock()
	if !s.closed.CompareAndSwap(false, true) {
		return nil
	}
	s.access.Lock()
	s.rules = nil
	lease := s.artifactLease
	s.artifactLease = nil
	s.access.Unlock()
	if lease != nil {
		lease.Release()
	}
	s.cancel()
	return nil
}

func (s *RemoteRuleSet) Match(metadata *adapter.InboundContext) bool {
	matched, _ := s.matchWithMetadata(metadata)
	return matched
}

func (s *RemoteRuleSet) matchWithMetadata(metadata *adapter.InboundContext) (bool, adapter.RuleSetMetadata) {
	s.access.RLock()
	rules, ruleSetMetadata := s.rules, s.metadata
	s.access.RUnlock()
	return matchAnyHeadlessRule(rules, metadata), ruleSetMetadata
}

func (s *RemoteRuleSet) mergeableRuleWithMetadata() (*DefaultHeadlessRule, adapter.RuleSetMetadata) {
	s.access.RLock()
	rules, ruleSetMetadata := s.rules, s.metadata
	s.access.RUnlock()
	return mergeableRuleIn(rules), ruleSetMetadata
}
