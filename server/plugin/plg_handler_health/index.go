// Package plg_handler_health exposes an admin-only system health snapshot
// (OPS-1): uptime, Go runtime, memory and disk usage of the state volume. It
// complements the public liveness probe (/healthz) and the Prometheus /metrics
// endpoint, giving the admin console a human-readable "is the box healthy" view.
package plg_handler_health

import (
	"net/http"
	"runtime"
	"time"

	. "github.com/mickael-kerjean/filestash/server/common"
	. "github.com/mickael-kerjean/filestash/server/middleware"

	"github.com/gorilla/mux"
)

var startTime = time.Now()

func init() {
	Hooks.Register.HttpEndpoint(func(r *mux.Router) error {
		m := []Middleware{ApiHeaders, AdminOnly, SecureOrigin, PluginInjector}
		r.HandleFunc(WithBase("/healthz/system"), NewMiddlewareChain(handleHealth, m)).Methods("GET")
		return nil
	})
}

func handleHealth(app *App, res http.ResponseWriter, req *http.Request) {
	SendSuccessResult(res, snapshot())
}

// snapshot gathers the health report. Pure except for the disk stat, so it is
// straightforward to unit-test.
func snapshot() map[string]interface{} {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)

	disk := map[string]interface{}{}
	if total, free, err := diskUsage(GetAbsolutePath(DB_PATH, "")); err == nil && total > 0 {
		disk = map[string]interface{}{
			"total_bytes": total,
			"free_bytes":  free,
			"used_bytes":  total - free,
			"used_pct":    int((float64(total-free) / float64(total)) * 100),
		}
	}

	return map[string]interface{}{
		"status":         "ok",
		"uptime_seconds": int64(time.Since(startTime).Seconds()),
		"go": map[string]interface{}{
			"version":    runtime.Version(),
			"goroutines": runtime.NumGoroutine(),
			"num_cpu":    runtime.NumCPU(),
		},
		"memory": map[string]interface{}{
			"alloc_bytes":      ms.Alloc,
			"sys_bytes":        ms.Sys,
			"heap_inuse_bytes": ms.HeapInuse,
			"num_gc":           ms.NumGC,
		},
		"disk": disk,
	}
}
