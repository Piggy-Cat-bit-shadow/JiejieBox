package clashapi

// Regression tests for the debug-only meta endpoints: PUT /gc and the pprof tree under /debug.
//
// # The defect these pin
//
// setupMetaAPI opened its debug block with `r := chi.NewRouter()`, shadowing the router it was
// handed. Both debug routes were registered on a router nobody served, so under
// `log.level: debug` the GC trigger and every /debug/pprof path answered 404, while the routes
// registered after the block - which always used the parameter - kept working. The upstream
// sing-box release has the same code, so this was not a JiejieBox-local typo; it still makes the
// debug surface that operators are told to use dead.
//
// # What is asserted
//
//   - without debug logging the endpoints must stay absent (404): a non-debug Box must not expose
//     a GC trigger or a profiler;
//   - with debug logging both must be REACHABLE. The pprof assertion is "not 404" because the
//     profiler's own root legitimately redirects (301/302) and a reachable-but-method-restricted
//     route answers 405; none of those is the shadowing defect;
//   - /memory must still answer 200 on the same debug-enabled router, which proves the /debug
//     mount did not install a catch-all that swallows the sibling meta routes.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
)

// newMetaDebugServer builds a Server with just enough wired to register the meta API.
func newMetaDebugServer(logDebug bool) *Server {
	return &Server{
		ctx:            context.Background(),
		outbound:       &fixtureOutboundManager{byTag: map[string]adapter.Outbound{}, def: &fixtureOutbound{tag: ""}},
		endpoint:       &fixtureEndpointManager{},
		urlTestHistory: urltest.NewHistoryStorage(),
		logDebug:       logDebug,
	}
}

// newMetaDebugRouter assembles the meta API the way server.go does: on an inline router of a
// parent, so mounting and nested routing behave exactly as in production.
func newMetaDebugRouter(server *Server) http.Handler {
	router := chi.NewRouter()
	router.Group(func(r chi.Router) {
		server.setupMetaAPI(r)
	})
	return router
}

// TestMetaDebugEndpointsAreAbsentWithoutDebugLogging pins that the endpoints are debug-gated.
//
// Before the fix this passed for the wrong reason: the routes were registered on a discarded
// router, so they were 404 regardless of the configured log level. It is kept as the negative half
// of the pair below - a fix that registered them unconditionally would fail here.
func TestMetaDebugEndpointsAreAbsentWithoutDebugLogging(t *testing.T) {
	router := newMetaDebugRouter(newMetaDebugServer(false))

	for _, request := range []struct {
		method string
		path   string
	}{
		{http.MethodPut, "/gc"},
		{http.MethodGet, "/debug/pprof/"},
	} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(request.method, request.path, nil))
		require.Equal(t, http.StatusNotFound, recorder.Code,
			"%s %s must not exist without debug logging; a non-debug Box must not expose the GC "+
				"trigger or a profiler", request.method, request.path)
	}
}

// TestMetaDebugEndpointsAreReachableWithDebugLogging is the positive half.
//
// The defect: both routes were on a shadowed chi.NewRouter(), so this test saw 404 for each.
func TestMetaDebugEndpointsAreReachableWithDebugLogging(t *testing.T) {
	router := newMetaDebugRouter(newMetaDebugServer(true))

	t.Run("gc", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPut, "/gc", nil))
		require.Equal(t, http.StatusOK, recorder.Code,
			"PUT /gc must reach debug.FreeOSMemory under debug logging; it was registered on a "+
				"router that was never served and answered 404")
	})

	t.Run("pprof", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil))
		// A redirect is a legitimate answer here: the profiler's own mount root and the pprof
		// index both canonicalise paths with redirects, and the pprof handlers themselves are
		// registered by middleware.Profiler() as a subrouter under the mount prefix. A 405 is
		// also legitimate: it means the route exists but this method is not the one it serves.
		// What is NOT legitimate - and is the defect being pinned - is 404.
		require.Contains(t, []int{
			http.StatusOK,
			http.StatusMovedPermanently,
			http.StatusFound,
			http.StatusMethodNotAllowed,
		}, recorder.Code,
			"GET /debug/pprof/ must not be 404 under debug logging; 301/302 are allowed because "+
				"the profiler redirects non-canonical paths, and 405 because a reachable route may "+
				"refuse a method")
	})

	// The other mounts registered beside the debug block must still be routed. /gc is asserted
	// above; these two prove the sibling Mount() calls were not displaced by the /debug mount.
	t.Run("siblings", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/group/", nil))
		require.Equal(t, http.StatusOK, recorder.Code,
			"GET /group/ must still be served by the meta API when the profiler is mounted at /debug")

		recorder = httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/upgrade/ui", nil))
		require.Equal(t, http.StatusMethodNotAllowed, recorder.Code,
			"GET /upgrade/ui must reach the upgrade subrouter (which only accepts POST) when the "+
				"profiler is mounted at /debug")
	})
}

// TestMetaDebugProfilerMountDoesNotSwallowMemory pins the constraint that makes the /debug mount
// safe: mounting a subrouter must not add a catch-all that intercepts the sibling meta routes.
//
// /memory is a streaming handler: it writes its first sample after a one-second tick. The test
// therefore runs it over a real connection, waits for the first byte, and then cancels the Box
// context it selects on - which is exactly what a dashboard closing the panel does.
func TestMetaDebugProfilerMountDoesNotSwallowMemory(t *testing.T) {
	boxContext, cancelBox := context.WithCancel(context.Background())
	server := newMetaDebugServer(true)
	server.ctx = boxContext
	router := newMetaDebugRouter(server)

	httpServer := httptest.NewServer(router)
	defer httpServer.Close()

	response, err := http.Get(httpServer.URL + "/memory")
	require.NoError(t, err, "GET /memory must be routed by the debug-enabled meta API")
	defer response.Body.Close()

	require.Equal(t, http.StatusOK, response.StatusCode,
		"GET /memory must still answer 200 when the profiler is mounted at /debug; a root mount "+
			"would install a catch-all over the sibling meta routes")
	firstChunk := make([]byte, 128)
	read, readErr := response.Body.Read(firstChunk)
	require.Positive(t, read,
		"/memory must have written its first sample; got %d bytes, err %v", read, readErr)

	// A dashboard closing the panel cancels the Box context; the streaming handler then returns.
	cancelBox()
}
