package httpapi

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// limiter counts events in a window. The map is capped so a scan of random
// keys cannot grow it without bound.
type limiter struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	max    int
	window time.Duration
}

func newLimiter(max int, window time.Duration) *limiter {
	if max < 1 {
		max = 1
	}
	if window <= 0 {
		window = time.Minute
	}
	return &limiter{hits: map[string][]time.Time{}, max: max, window: window}
}

func (l *limiter) blocked(now time.Time, key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(now, key)
	return len(l.hits[key]) >= l.max
}

func (l *limiter) add(now time.Time, key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(now, key)
	xs := l.hits[key]
	if len(xs) < l.max {
		l.hits[key] = append(xs, now)
	}
	l.shrink(now)
}

func (l *limiter) allow(now time.Time, key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(now, key)
	if len(l.hits[key]) >= l.max {
		l.shrink(now)
		return false
	}
	l.hits[key] = append(l.hits[key], now)
	l.shrink(now)
	return true
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}

func (l *limiter) prune(now time.Time, key string) {
	cut := now.Add(-l.window)
	xs := l.hits[key]
	n := 0
	for _, ts := range xs {
		if ts.After(cut) {
			xs[n] = ts
			n++
		}
	}
	if n == 0 {
		delete(l.hits, key)
		return
	}
	l.hits[key] = xs[:n]
}

func (l *limiter) shrink(now time.Time) {
	if len(l.hits) <= 4096 {
		return
	}
	cut := now.Add(-l.window)
	for key, xs := range l.hits {
		if len(xs) == 0 || !xs[len(xs)-1].After(cut) {
			delete(l.hits, key)
		}
	}
	if len(l.hits) > 4096 {
		l.hits = map[string][]time.Time{}
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || host == "" {
		if r.RemoteAddr == "" {
			return "unknown"
		}
		return r.RemoteAddr
	}
	return host
}
