package clashapi

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/ws"
	"github.com/sagernet/ws/wsutil"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/render"
)

// API created by Clash.Meta

func (s *Server) setupMetaAPI(r chi.Router) {
	if s.logDebug {
		// The debug routes are registered on the ROUTER THAT WAS PASSED IN.
		//
		// This block used to open with `r := chi.NewRouter()`, shadowing the parameter. Both
		// routes were then added to a throwaway router that nothing served, so with
		// `log.level: debug` the GC trigger and the pprof endpoints answered 404 while the
		// routes registered below - which always used the parameter - worked. The debug-only
		// diagnostics are part of the shipped surface, so they are registered here again.
		r.Put("/gc", func(w http.ResponseWriter, r *http.Request) {
			debug.FreeOSMemory()
		})
		// Mounted under /debug, which is the prefix middleware.Profiler() is documented for
		// (and the prefix net/http/pprof's own paths assume).
		//
		// Profiler() is a subrouter, not a bare handler: its routes are "/" (a redirect to
		// /pprof/), "/pprof", "/pprof/*", the named profiles and "/vars". Mounting it at "/"
		// would publish all of those at the API root and install a catch-all there, which is
		// why the mount is namespaced instead. /gc, /memory, /group and /upgrade are static
		// paths on the same router, so the /debug mount does not shadow them.
		r.Mount("/debug", middleware.Profiler())
	}
	r.Get("/memory", memory(s.ctx))
	r.Mount("/group", groupRouter(s))
	r.Mount("/upgrade", upgradeRouter(s))
}

type Memory struct {
	Inuse   uint64 `json:"inuse"`
	OSLimit uint64 `json:"oslimit"` // maybe we need it in the future
}

func inuseMemory() uint64 {
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)
	return memStats.StackInuse + memStats.HeapInuse + memStats.HeapIdle - memStats.HeapReleased
}

func memory(ctx context.Context) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		var conn net.Conn
		if r.Header.Get("Upgrade") == "websocket" {
			var err error
			conn, _, _, err = ws.UpgradeHTTP(r, w)
			if err != nil {
				return
			}
			defer conn.Close()
		}

		if conn == nil {
			w.Header().Set("Content-Type", "application/json")
			render.Status(r, http.StatusOK)
		}

		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		buf := &bytes.Buffer{}
		var err error
		first := true
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			buf.Reset()

			inuse := inuseMemory()

			// make chat.js begin with zero
			// this is shit var,but we need output 0 for first time
			if first {
				first = false
				inuse = 0
			}
			if err := json.NewEncoder(buf).Encode(Memory{
				Inuse:   inuse,
				OSLimit: 0,
			}); err != nil {
				break
			}
			if conn == nil {
				_, err = w.Write(buf.Bytes())
				w.(http.Flusher).Flush()
			} else {
				err = wsutil.WriteServerText(conn, buf.Bytes())
			}
			if err != nil {
				break
			}
		}
	}
}
