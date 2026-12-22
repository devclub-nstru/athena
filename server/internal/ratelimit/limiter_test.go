package ratelimit

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLimiterAllowAndRefill(t *testing.T) {
	now := time.Now()
	l := New(Config{
		Rate:       2,
		Burst:      2,
		MaxBuckets: 10,
		IdleTTL:    time.Minute,
	})
	l.now = func() time.Time { return now }

	if ok, _, rem := l.Allow("k1"); !ok || rem != 1 {
		t.Fatalf("first allow: got (%v, %d), want (true, 1)", ok, rem)
	}
	if ok, _, rem := l.Allow("k1"); !ok || rem != 0 {
		t.Fatalf("second allow: got (%v, %d), want (true, 0)", ok, rem)
	}
	if ok, retry, _ := l.Allow("k1"); ok || retry <= 0 {
		t.Fatalf("third allow should fail with retry > 0, got (%v, %v)", ok, retry)
	}

	// Advance 500ms -> 1 token refilled.
	now = now.Add(500 * time.Millisecond)
	if ok, _, _ := l.Allow("k1"); !ok {
		t.Fatal("expected request to succeed after refill")
	}
}

func TestLimiterBoundedLRUEviction(t *testing.T) {
	now := time.Now()
	l := New(Config{
		Rate:       10,
		Burst:      10,
		MaxBuckets: 3,
		IdleTTL:    time.Minute,
	})
	l.now = func() time.Time { return now }

	for i := 0; i < 100; i++ {
		l.Allow(fmt.Sprintf("ip-%d", i))
		now = now.Add(time.Millisecond)
		if l.Len() > 3 {
			t.Fatalf("bucket count %d exceeded MaxBuckets 3", l.Len())
		}
	}
	if l.Len() != 3 {
		t.Fatalf("expected 3 buckets, got %d", l.Len())
	}

	// Advance past IdleTTL and evict.
	now = now.Add(2 * time.Minute)
	evicted := l.EvictIdle()
	if evicted != 3 || l.Len() != 0 {
		t.Fatalf("expected all 3 idle buckets evicted, got evicted=%d len=%d", evicted, l.Len())
	}
}

func TestAuthenticatedCompositeBucket(t *testing.T) {
	l := New(Config{
		Rate:       1,
		Burst:      1,
		MaxBuckets: 10,
		IdleTTL:    time.Minute,
	})

	handler := Authenticated(l, func(r *http.Request) string {
		return r.Header.Get("X-Test-User")
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// user-a from 1.2.3.4 consumes its bucket.
	req1 := httptest.NewRequest(http.MethodGet, "/", nil)
	req1.RemoteAddr = "1.2.3.4:1234"
	req1.Header.Set("X-Test-User", "user-a")
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("req1 status = %d, want 200", rec1.Code)
	}

	// Same user + same IP is rate-limited with 429 + Retry-After.
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req1)
	if rec2.Code != http.StatusTooManyRequests {
		t.Fatalf("req2 status = %d, want 429", rec2.Code)
	}
	if rec2.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429")
	}

	// Different user from the same IP has its own bucket and succeeds.
	req3 := httptest.NewRequest(http.MethodGet, "/", nil)
	req3.RemoteAddr = "1.2.3.4:5678"
	req3.Header.Set("X-Test-User", "user-b")
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("req3 status = %d, want 200", rec3.Code)
	}
}
