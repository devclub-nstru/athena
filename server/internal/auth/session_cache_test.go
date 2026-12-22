package auth

import (
	"testing"
	"time"
)

func TestSessionCacheBoundedLRUAndExpiration(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	cache := newSessionCacheWithCap(2, func() time.Time { return now })

	cache.set("s1", AuthContext{User: User{ID: "u1"}, Session: Session{ID: "s1"}})
	cache.set("s2", AuthContext{User: User{ID: "u2"}, Session: Session{ID: "s2"}})

	// Touch s1 via get so s2 becomes LRU.
	if _, ok := cache.get("s1"); !ok {
		t.Fatal("expected s1 hit")
	}
	// Adding s3 must evict s2, keeping size <= 2.
	cache.set("s3", AuthContext{User: User{ID: "u3"}, Session: Session{ID: "s3"}})
	if len(cache.entries) != 2 {
		t.Fatalf("entries len = %d, want 2", len(cache.entries))
	}
	if _, ok := cache.get("s2"); ok {
		t.Fatal("expected s2 to be evicted")
	}
	if _, ok := cache.get("s1"); !ok {
		t.Fatal("expected s1 to remain cached")
	}

	// Advancing past TTL lazily deletes expired entries on get.
	now = now.Add(sessionCacheTTL + time.Second)
	if _, ok := cache.get("s1"); ok {
		t.Fatal("expected expired s1 miss")
	}
	if _, exists := cache.entries["s1"]; exists {
		t.Fatal("expected expired s1 to be deleted from map")
	}

	// Touch throttle map is also strictly bounded at maxEntries.
	cache.shouldTouch("t1")
	cache.shouldTouch("t2")
	cache.shouldTouch("t3")
	if len(cache.touched) != 2 {
		t.Fatalf("touched len = %d, want 2", len(cache.touched))
	}
}

func TestSessionCacheInvalidatesByKaelSub(t *testing.T) {
	cache := newSessionCache()
	sub1 := "kael-sub-1"
	sub2 := "kael-sub-2"
	cache.set("s1", AuthContext{User: User{ID: "u1", KaelSub: &sub1}, Session: Session{ID: "s1"}})
	cache.set("s2", AuthContext{User: User{ID: "u2", KaelSub: &sub2}, Session: Session{ID: "s2"}})

	cache.deleteByKaelSub(sub1)

	if _, ok := cache.get("s1"); ok {
		t.Fatal("expected s1 to be evicted by kael_sub")
	}
	if _, ok := cache.get("s2"); !ok {
		t.Fatal("expected s2 to remain cached")
	}
}
