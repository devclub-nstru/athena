package ratelimit

import (
	"container/list"
	"context"
	"math"
	"sync"
	"time"
)

// Config configures a token-bucket Limiter with bounded O(1) LRU eviction.
type Config struct {
	Rate       float64       // tokens refilled per second
	Burst      int           // maximum bucket capacity
	MaxBuckets int           // hard upper bound on tracked keys (prevents OOM)
	IdleTTL    time.Duration // idle buckets older than this are evicted
}

type bucketEntry struct {
	key        string
	tokens     float64
	lastRefill time.Time
	lastSeen   time.Time
}

// Limiter implements a concurrency-safe, bounded in-memory token bucket rate
// limiter using an O(1) LRU list for eviction.
type Limiter struct {
	rate       float64
	burst      float64
	maxBuckets int
	idleTTL    time.Duration
	now        func() time.Time

	mu      sync.Mutex
	entries map[string]*list.Element
	lru     *list.List // front = most recently used, back = least recently used
}

// New constructs a bounded token-bucket Limiter.
func New(cfg Config) *Limiter {
	if cfg.Rate <= 0 {
		cfg.Rate = 100
	}
	if cfg.Burst <= 0 {
		cfg.Burst = int(math.Ceil(cfg.Rate))
	}
	if cfg.MaxBuckets <= 0 {
		cfg.MaxBuckets = 50000
	}
	if cfg.IdleTTL <= 0 {
		cfg.IdleTTL = 5 * time.Minute
	}
	return &Limiter{
		rate:       cfg.Rate,
		burst:      float64(cfg.Burst),
		maxBuckets: cfg.MaxBuckets,
		idleTTL:    cfg.IdleTTL,
		now:        time.Now,
		entries:    make(map[string]*list.Element),
		lru:        list.New(),
	}
}

// Allow checks whether a request for key is permitted, returning allowed,
// retryAfter (when denied), and remaining whole tokens.
func (l *Limiter) Allow(key string) (allowed bool, retryAfter time.Duration, remaining int) {
	now := l.now()

	l.mu.Lock()
	defer l.mu.Unlock()

	elem, ok := l.entries[key]
	if !ok {
		l.evictIfFullLocked(now)
		entry := &bucketEntry{
			key:        key,
			tokens:     l.burst,
			lastRefill: now,
			lastSeen:   now,
		}
		elem = l.lru.PushFront(entry)
		l.entries[key] = elem
	} else {
		l.lru.MoveToFront(elem)
	}

	entry := elem.Value.(*bucketEntry)
	if elapsed := now.Sub(entry.lastRefill).Seconds(); elapsed > 0 {
		entry.tokens = math.Min(l.burst, entry.tokens+elapsed*l.rate)
		entry.lastRefill = now
	}
	entry.lastSeen = now

	if entry.tokens >= 1.0 {
		entry.tokens -= 1.0
		return true, 0, int(entry.tokens)
	}

	deficit := 1.0 - entry.tokens
	waitSec := deficit / l.rate
	retry := time.Duration(math.Ceil(waitSec * float64(time.Second)))
	if retry < time.Millisecond {
		retry = time.Millisecond
	}
	return false, retry, 0
}

// Limit returns the configured burst capacity.
func (l *Limiter) Limit() int {
	return int(l.burst)
}

// Len returns the current number of tracked buckets.
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.entries)
}

// EvictIdle removes buckets idle longer than IdleTTL by walking from the LRU
// tail (stops at the first non-expired bucket).
func (l *Limiter) EvictIdle() int {
	return l.evictIdleAt(l.now())
}

func (l *Limiter) evictIdleAt(now time.Time) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.evictIdleLocked(now)
}

func (l *Limiter) evictIdleLocked(now time.Time) int {
	cutoff := now.Add(-l.idleTTL)
	evicted := 0
	for {
		back := l.lru.Back()
		if back == nil {
			break
		}
		entry := back.Value.(*bucketEntry)
		if !entry.lastSeen.Before(cutoff) {
			break
		}
		l.lru.Remove(back)
		delete(l.entries, entry.key)
		evicted++
	}
	return evicted
}

func (l *Limiter) evictIfFullLocked(now time.Time) {
	if len(l.entries) < l.maxBuckets {
		return
	}
	// First reclaim any expired buckets; if still full, drop the LRU tail.
	l.evictIdleLocked(now)
	for len(l.entries) >= l.maxBuckets {
		back := l.lru.Back()
		if back == nil {
			break
		}
		entry := back.Value.(*bucketEntry)
		l.lru.Remove(back)
		delete(l.entries, entry.key)
	}
}

// StartCleanup periodically evicts idle buckets until ctx is canceled.
func (l *Limiter) StartCleanup(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = time.Minute
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				l.EvictIdle()
			}
		}
	}()
}
