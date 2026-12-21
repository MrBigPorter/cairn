package middleware

import (
	"errors"
	"math"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"

	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestid"
)

const (
	defaultRateLimitMaxEntries      = 10_000
	defaultRateLimitIdleTTL         = 3 * time.Minute
	defaultRateLimitCleanupInterval = time.Minute
)

// RateLimiterOption customizes a RateLimiter's memory bounds and cleanup cadence.
type RateLimiterOption func(*rateLimiterOptions)

type rateLimiterOptions struct {
	maxEntries      int
	idleTTL         time.Duration
	cleanupInterval time.Duration
}

// WithMaxEntries sets the maximum number of per-client token buckets retained.
func WithMaxEntries(maxEntries int) RateLimiterOption {
	return func(opts *rateLimiterOptions) { opts.maxEntries = maxEntries }
}

// WithIdleTTL sets how long an unused client bucket is retained.
func WithIdleTTL(ttl time.Duration) RateLimiterOption {
	return func(opts *rateLimiterOptions) { opts.idleTTL = ttl }
}

// WithCleanupInterval sets how often idle client buckets are reclaimed.
func WithCleanupInterval(interval time.Duration) RateLimiterOption {
	return func(opts *rateLimiterOptions) { opts.cleanupInterval = interval }
}

type rateLimitEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// RateLimiter keeps bounded per-client token buckets and a background cleanup
// loop. Call Close during graceful shutdown to stop and wait for that loop.
type RateLimiter struct {
	rps             rate.Limit
	burst           int
	maxEntries      int
	idleTTL         time.Duration
	cleanupInterval time.Duration

	mu      sync.Mutex
	entries map[string]*rateLimitEntry

	stop      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
}

// NewRateLimiter constructs a per-client token bucket limiter.
func NewRateLimiter(rps float64, burst int, opts ...RateLimiterOption) (*RateLimiter, error) {
	if rps <= 0 || math.IsNaN(rps) || math.IsInf(rps, 0) {
		return nil, errors.New("rate limiter: rps must be greater than zero")
	}
	if burst <= 0 {
		return nil, errors.New("rate limiter: burst must be greater than zero")
	}
	options := rateLimiterOptions{
		maxEntries:      defaultRateLimitMaxEntries,
		idleTTL:         defaultRateLimitIdleTTL,
		cleanupInterval: defaultRateLimitCleanupInterval,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	if options.maxEntries <= 0 {
		return nil, errors.New("rate limiter: max entries must be greater than zero")
	}
	if options.idleTTL <= 0 {
		return nil, errors.New("rate limiter: idle ttl must be greater than zero")
	}
	if options.cleanupInterval <= 0 {
		return nil, errors.New("rate limiter: cleanup interval must be greater than zero")
	}

	limiter := &RateLimiter{
		rps:             rate.Limit(rps),
		burst:           burst,
		maxEntries:      options.maxEntries,
		idleTTL:         options.idleTTL,
		cleanupInterval: options.cleanupInterval,
		entries:         make(map[string]*rateLimitEntry),
		stop:            make(chan struct{}),
		done:            make(chan struct{}),
	}
	go limiter.cleanupLoop()
	return limiter, nil
}

// Close stops the cleanup loop and waits for it to exit. It is idempotent and
// safe to call concurrently.
func (l *RateLimiter) Close() {
	if l == nil {
		return
	}
	l.closeOnce.Do(func() {
		close(l.stop)
		<-l.done
	})
}

func (l *RateLimiter) cleanupLoop() {
	defer close(l.done)
	ticker := time.NewTicker(l.cleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-l.stop:
			return
		case now := <-ticker.C:
			l.cleanupExpired(now)
		}
	}
}

func (l *RateLimiter) cleanupExpired(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for client, entry := range l.entries {
		if now.Sub(entry.lastSeen) > l.idleTTL {
			delete(l.entries, client)
		}
	}
}

func (l *RateLimiter) allow(client string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	entry, ok := l.entries[client]
	if !ok {
		if len(l.entries) >= l.maxEntries {
			l.evictOldestLocked()
		}
		entry = &rateLimitEntry{
			limiter: rate.NewLimiter(l.rps, l.burst),
		}
		l.entries[client] = entry
	}
	entry.lastSeen = now

	reservation := entry.limiter.ReserveN(now, 1)
	if !reservation.OK() {
		return false, time.Second
	}
	delay := reservation.DelayFrom(now)
	if delay > 0 {
		reservation.CancelAt(now)
		return false, delay
	}
	return true, 0
}

func (l *RateLimiter) evictOldestLocked() {
	var oldestClient string
	var oldestSeen time.Time
	for client, entry := range l.entries {
		if oldestClient == "" || entry.lastSeen.Before(oldestSeen) {
			oldestClient = client
			oldestSeen = entry.lastSeen
		}
	}
	if oldestClient != "" {
		delete(l.entries, oldestClient)
	}
}

func (l *RateLimiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.entries)
}

func (l *RateLimiter) hasEntry(client string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, ok := l.entries[client]
	return ok
}

// RateLimit rejects clients that exceed their token bucket with 429
// RATE_LIMITED and a Retry-After header. OPTIONS requests do not consume a
// token so CORS preflights cannot be throttled into failures.
func RateLimit(limiter *RateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodOptions {
			c.Next()
			return
		}
		allowed, delay := limiter.allow(clientIP(c.Request), time.Now())
		if allowed {
			c.Next()
			return
		}
		retryAfter := int(math.Ceil(delay.Seconds()))
		if retryAfter < 1 {
			retryAfter = 1
		}
		c.Header("Retry-After", strconv.Itoa(retryAfter))
		apperror.WriteHTTP(c.Writer, requestid.FromContext(c.Request.Context()), apperror.New(apperror.CodeRateLimited))
		c.Abort()
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}
