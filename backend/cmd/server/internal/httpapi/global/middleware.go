package global

import (
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

func Wrap(next http.Handler) http.Handler {
	return withSecurityHeaders(withRateLimit(newRateLimiter(), withLogging(next)))
}

type routeLimit struct {
	name   string
	limit  int
	window time.Duration
}

type rateBucket struct {
	count    int
	resetAt  time.Time
	lastSeen time.Time
}

type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]rateBucket
	now     func() time.Time
}

func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Referrer-Policy", "same-origin")
		header.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; base-uri 'none'; frame-ancestors 'none'")
		if IsHTTPS(r) {
			header.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func withRateLimit(limiter *rateLimiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit, ok := limitForRequest(r)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		allowed, retryAfter := limiter.Allow(ClientIP(r), limit)
		if !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
			WriteError(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func limitForRequest(r *http.Request) (routeLimit, bool) {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == APIPrefix+"/admin/login":
		return routeLimit{name: "admin-login", limit: 5, window: 5 * time.Minute}, true
	case r.Method == http.MethodPost && r.URL.Path == APIPrefix+"/calls":
		return routeLimit{name: "create-call", limit: 10, window: 10 * time.Minute}, true
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, APIPrefix+"/calls/"):
		return routeLimit{name: "track-call", limit: 60, window: time.Minute}, true
	default:
		return routeLimit{}, false
	}
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{
		buckets: make(map[string]rateBucket),
		now:     time.Now,
	}
}

func (limiter *rateLimiter) Allow(ip string, limit routeLimit) (bool, time.Duration) {
	now := limiter.now()
	key := ip + ":" + limit.name

	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	limiter.cleanupLocked(now)

	bucket := limiter.buckets[key]
	if bucket.resetAt.IsZero() || !now.Before(bucket.resetAt) {
		limiter.buckets[key] = rateBucket{count: 1, resetAt: now.Add(limit.window), lastSeen: now}
		return true, 0
	}
	bucket.lastSeen = now
	if bucket.count >= limit.limit {
		limiter.buckets[key] = bucket
		return false, time.Until(bucket.resetAt).Round(time.Second)
	}
	bucket.count++
	limiter.buckets[key] = bucket
	return true, 0
}

func (limiter *rateLimiter) cleanupLocked(now time.Time) {
	for key, bucket := range limiter.buckets {
		if now.Sub(bucket.lastSeen) > 15*time.Minute {
			delete(limiter.buckets, key)
		}
	}
}

func ClientIP(r *http.Request) string {
	remoteIP := remoteIPFromAddress(r.RemoteAddr)
	if !isTrustedProxyIP(remoteIP) {
		if remoteIP != "" {
			return remoteIP
		}
		return r.RemoteAddr
	}
	if value := validHeaderIP(r.Header.Get("CF-Connecting-IP")); value != "" {
		return value
	}
	if value := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); value != "" {
		first, _, _ := strings.Cut(value, ",")
		if ip := validHeaderIP(first); ip != "" {
			return ip
		}
	}
	return remoteIP
}

func remoteIPFromAddress(address string) string {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	if ip := net.ParseIP(strings.TrimSpace(host)); ip != nil {
		return ip.String()
	}
	return ""
}

func validHeaderIP(value string) string {
	if ip := net.ParseIP(strings.TrimSpace(value)); ip != nil {
		return ip.String()
	}
	return ""
}

func isTrustedProxyIP(value string) bool {
	ip := net.ParseIP(value)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	for _, rawCIDR := range strings.Split(os.Getenv("TRUSTED_PROXY_CIDRS"), ",") {
		rawCIDR = strings.TrimSpace(rawCIDR)
		if rawCIDR == "" {
			continue
		}
		_, network, err := net.ParseCIDR(rawCIDR)
		if err == nil && network.Contains(ip) {
			return true
		}
	}
	return false
}
