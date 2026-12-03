package api

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"sklad/server/internal/auth"
)

// Anonymous rental saves are public (rental mode) and every save can post a
// Discord alert, so one client is limited to a generous budget per window. A
// person scanning and saving items one by one never gets near it; a script
// flooding the team channel does. Signed-in users are not limited.
const (
	publicWriteLimit  = 120
	publicWriteWindow = 10 * time.Minute
)

// writeLimiter is a fixed-window counter per client address.
type writeLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	clients map[string]*writeWindow
}

type writeWindow struct {
	start time.Time
	count int
}

func newWriteLimiter(limit int, window time.Duration) *writeLimiter {
	return &writeLimiter{limit: limit, window: window, clients: make(map[string]*writeWindow)}
}

// allow records one write for key and reports whether it is within budget,
// and if not, how long until the window resets.
func (l *writeLimiter) allow(key string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.clients) > 10_000 {
		// Bound memory: drop windows that have already expired.
		for k, w := range l.clients {
			if now.Sub(w.start) >= l.window {
				delete(l.clients, k)
			}
		}
	}
	w := l.clients[key]
	if w == nil || now.Sub(w.start) >= l.window {
		l.clients[key] = &writeWindow{start: now, count: 1}
		return true, 0
	}
	if w.count >= l.limit {
		return false, l.window - now.Sub(w.start)
	}
	w.count++
	return true, 0
}

// publicWriteLimit applies the anonymous write budget.
func (a *API) publicWriteLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth.UserFrom(r.Context()) == nil && a.writeLimiter != nil {
			ok, retry := a.writeLimiter.allow(ClientIP(r, a.cfg.TrustProxy), a.now())
			if !ok {
				w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
				Error(w, r, http.StatusTooManyRequests, CodeRateLimited, "too many saves; try again later")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
