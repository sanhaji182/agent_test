package auth

import (
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type windowBucket struct {
	count   int
	resetAt time.Time
}

// RateLimiter menyediakan fixed-window rate limiting per key tanpa goroutine latar belakang.
type RateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	buckets map[string]windowBucket
}

// NewRateLimiter membuat RateLimiter baru dengan batas limit request per window.
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	if limit <= 0 {
		limit = 10
	}
	if window <= 0 {
		window = time.Minute
	}
	return &RateLimiter{
		limit:   limit,
		window:  window,
		buckets: make(map[string]windowBucket),
	}
}

// Allow mengembalikan true jika key masih di bawah kuota window saat ini.
func (rl *RateLimiter) Allow(key string) bool {
	if rl == nil {
		return true
	}
	if key == "" {
		key = "unknown"
	}
	now := time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()

	if len(rl.buckets) > 1024 {
		for k, b := range rl.buckets {
			if !now.Before(b.resetAt) {
				delete(rl.buckets, k)
			}
		}
	}

	b, ok := rl.buckets[key]
	if !ok || !now.Before(b.resetAt) {
		rl.buckets[key] = windowBucket{count: 1, resetAt: now.Add(rl.window)}
		return true
	}
	if b.count >= rl.limit {
		return false
	}
	b.count++
	rl.buckets[key] = b
	return true
}

// ClientIP mengekstrak IP klien dengan aman (X-Forwarded-For hanya dipercaya jika TRUST_PROXY=true atau peer adalah loopback/private).
func ClientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	remoteHost := strings.TrimSpace(r.RemoteAddr)
	if h, _, err := net.SplitHostPort(remoteHost); err == nil {
		remoteHost = h
	}
	remoteHost = strings.Trim(remoteHost, "[]")

	trustProxy := strings.EqualFold(strings.TrimSpace(os.Getenv("TRUST_PROXY")), "true")
	if !trustProxy && remoteHost != "" {
		if ip := net.ParseIP(remoteHost); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
			trustProxy = true
		}
	}
	if trustProxy {
		if fwd := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); fwd != "" {
			first := fwd
			if idx := strings.IndexByte(fwd, ','); idx >= 0 {
				first = fwd[:idx]
			}
			first = strings.Trim(strings.TrimSpace(first), "[]")
			if first != "" {
				return first
			}
		}
	}
	return remoteHost
}
