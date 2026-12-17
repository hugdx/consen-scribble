package netclient

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// maxLimit bounds how long one answer can keep an origin shut, so a hostile
// header cannot disable a feature for the rest of the session.
const maxLimit = time.Hour

// The gate is package-level on purpose: the app rebuilds its Client whenever
// the proxy setting changes, and a rebuilt client must not forget that an
// origin is limited. Tests rely on every httptest server having a fresh port.
var (
	limitMu sync.Mutex
	limited = map[string]time.Time{} // origin -> until
)

// checkLimit returns a *RateLimitError while origin is limited.
func checkLimit(origin, host string, now time.Time) error {
	limitMu.Lock()
	defer limitMu.Unlock()
	until, ok := limited[origin]
	if !ok {
		return nil
	}
	if !now.Before(until) {
		delete(limited, origin)
		return nil
	}
	return &RateLimitError{Host: host, Until: until}
}

// noteLimit marks origin limited when the answer says so: 403 or 429 with
// X-RateLimit-Remaining: 0 (until X-RateLimit-Reset) or with Retry-After
// (GitHub's secondary limits answer 403); the later time wins.
func noteLimit(origin string, status int, h http.Header, now time.Time) {
	if status != http.StatusForbidden && status != http.StatusTooManyRequests {
		return
	}
	var until time.Time
	if strings.TrimSpace(h.Get("X-RateLimit-Remaining")) == "0" {
		until = now.Add(time.Minute)
		if secs, err := strconv.ParseInt(strings.TrimSpace(h.Get("X-RateLimit-Reset")), 10, 64); err == nil {
			until = time.Unix(secs, 0)
		}
		if !until.After(now) { // clock skew: a reset already past would disable the gate
			until = now.Add(time.Minute)
		}
	}
	if ra := strings.TrimSpace(h.Get("Retry-After")); ra != "" {
		var t time.Time
		if secs, err := strconv.ParseInt(ra, 10, 64); err == nil && secs >= 0 {
			t = now.Add(time.Duration(min(secs, int64(maxLimit/time.Second))) * time.Second)
		} else if d, err := http.ParseTime(ra); err == nil {
			t = d
		}
		if t.After(until) {
			until = t
		}
	}
	if !until.After(now) {
		return
	}
	if until.After(now.Add(maxLimit)) {
		until = now.Add(maxLimit)
	}
	limitMu.Lock()
	limited[origin] = until
	limitMu.Unlock()
}
