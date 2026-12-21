package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/goleak"

	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
)

func TestRateLimit_RejectsBeyondBurstWithRetryAfterEnvelope(t *testing.T) {
	limiter, err := NewRateLimiter(1, 1)
	if err != nil {
		t.Fatalf("NewRateLimiter() error = %v", err)
	}
	defer limiter.Close()

	engine := newTestEngine(RequestID, RateLimit(limiter))
	engine.GET("/v1/sessions", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	first := httptest.NewRecorder()
	engine.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/v1/sessions", nil))
	if first.Code != http.StatusOK {
		t.Fatalf("first status = %d, want 200", first.Code)
	}

	second := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/sessions", nil)
	req.Header.Set("X-Request-Id", "req-rate-limit")
	engine.ServeHTTP(second, req)

	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second status = %d, want 429", second.Code)
	}
	retryAfter, err := strconv.Atoi(second.Header().Get("Retry-After"))
	if err != nil || retryAfter < 1 {
		t.Fatalf("Retry-After = %q, want integer >= 1", second.Header().Get("Retry-After"))
	}
	var envelope map[string]any
	if err := json.Unmarshal(second.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	if envelope["code"] != string(apperror.CodeRateLimited) ||
		envelope["request_id"] != "req-rate-limit" ||
		envelope["retryable"] != true {
		t.Fatalf("unexpected rate limit envelope: %v", envelope)
	}
}

func TestRateLimit_IsolatesClientsByIP(t *testing.T) {
	limiter, err := NewRateLimiter(1, 1)
	if err != nil {
		t.Fatalf("NewRateLimiter() error = %v", err)
	}
	defer limiter.Close()

	engine := newTestEngine(RateLimit(limiter))
	engine.GET("/ok", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	first := httptest.NewRequest(http.MethodGet, "/ok", nil)
	first.RemoteAddr = "192.0.2.10:1111"
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, first)
	if rec.Code != http.StatusOK {
		t.Fatalf("first client status = %d, want 200", rec.Code)
	}

	second := httptest.NewRequest(http.MethodGet, "/ok", nil)
	second.RemoteAddr = "192.0.2.11:2222"
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, second)
	if rec.Code != http.StatusOK {
		t.Fatalf("second client status = %d, want 200", rec.Code)
	}

	spoofed := httptest.NewRequest(http.MethodGet, "/ok", nil)
	spoofed.RemoteAddr = "192.0.2.10:3333"
	spoofed.Header.Set("X-Forwarded-For", "192.0.2.11")
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, spoofed)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("spoofed forwarded-for status = %d, want 429", rec.Code)
	}
}

func TestRateLimit_OPTIONSPreflightDoesNotConsumeToken(t *testing.T) {
	limiter, err := NewRateLimiter(1, 1)
	if err != nil {
		t.Fatalf("NewRateLimiter() error = %v", err)
	}
	defer limiter.Close()

	engine := newTestEngine(RateLimit(limiter))
	engine.Any("/v1/sessions", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	options := httptest.NewRequest(http.MethodOptions, "/v1/sessions", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, options)
	if rec.Code != http.StatusOK {
		t.Fatalf("OPTIONS status = %d, want 200", rec.Code)
	}

	get := httptest.NewRequest(http.MethodGet, "/v1/sessions", nil)
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, get)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET after OPTIONS status = %d, want 200", rec.Code)
	}
}

func TestRateLimiter_CleanupRemovesIdleAndEvictsOldestAtCapacity(t *testing.T) {
	limiter, err := NewRateLimiter(10, 10, WithMaxEntries(2), WithIdleTTL(time.Minute))
	if err != nil {
		t.Fatalf("NewRateLimiter() error = %v", err)
	}
	defer limiter.Close()

	base := time.Unix(1000, 0)
	if allowed, _ := limiter.allow("192.0.2.1", base); !allowed {
		t.Fatal("first client was not allowed")
	}
	if allowed, _ := limiter.allow("192.0.2.2", base.Add(time.Second)); !allowed {
		t.Fatal("second client was not allowed")
	}
	if allowed, _ := limiter.allow("192.0.2.3", base.Add(2*time.Second)); !allowed {
		t.Fatal("third client was not allowed")
	}
	if got := limiter.size(); got != 2 {
		t.Fatalf("entry count = %d, want bounded at 2", got)
	}
	if limiter.hasEntry("192.0.2.1") {
		t.Fatal("oldest entry was not evicted at capacity")
	}
	if !limiter.hasEntry("192.0.2.2") || !limiter.hasEntry("192.0.2.3") {
		t.Fatal("newest entries missing after eviction")
	}

	limiter.cleanupExpired(base.Add(3*time.Second + time.Minute + time.Nanosecond))
	if got := limiter.size(); got != 0 {
		t.Fatalf("entry count after idle cleanup = %d, want 0", got)
	}
}

func TestRateLimit_RetryAfterRoundsUpToWholeSeconds(t *testing.T) {
	limiter, err := NewRateLimiter(0.1, 1)
	if err != nil {
		t.Fatalf("NewRateLimiter() error = %v", err)
	}
	defer limiter.Close()

	now := time.Unix(2000, 0)
	if allowed, _ := limiter.allow("192.0.2.5", now); !allowed {
		t.Fatal("first request was not allowed")
	}
	allowed, delay := limiter.allow("192.0.2.5", now)
	if allowed {
		t.Fatal("second request was allowed before refill")
	}
	if delay < 9*time.Second || delay > 10*time.Second {
		t.Fatalf("delay = %v, want about 10s", delay)
	}
}

func TestRateLimiter_ConcurrentAllowAndCloseAreRaceFree(t *testing.T) {
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())

	limiter, err := NewRateLimiter(100, 100, WithCleanupInterval(time.Millisecond), WithIdleTTL(time.Millisecond))
	if err != nil {
		t.Fatalf("NewRateLimiter() error = %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ip := "192.0.2." + strconv.Itoa(i%4+1)
			for j := 0; j < 20; j++ {
				limiter.allow(ip, time.Now())
			}
		}(i)
	}
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			limiter.Close()
		}()
	}
	wg.Wait()
	limiter.Close()
}

func TestNewRateLimiter_RejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name    string
		rps     float64
		burst   int
		options []RateLimiterOption
	}{
		{name: "zero rps", rps: 0, burst: 1},
		{name: "negative rps", rps: -1, burst: 1},
		{name: "zero burst", rps: 1, burst: 0},
		{name: "zero max entries", rps: 1, burst: 1, options: []RateLimiterOption{WithMaxEntries(0)}},
		{name: "zero idle ttl", rps: 1, burst: 1, options: []RateLimiterOption{WithIdleTTL(0)}},
		{name: "zero cleanup interval", rps: 1, burst: 1, options: []RateLimiterOption{WithCleanupInterval(0)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			limiter, err := NewRateLimiter(tt.rps, tt.burst, tt.options...)
			if err == nil {
				limiter.Close()
				t.Fatal("NewRateLimiter() succeeded, want validation error")
			}
		})
	}
}
