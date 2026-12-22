package auth

import (
	"container/list"
	"sync"
	"time"
)

const (
	sessionCacheTTL        = 15 * time.Second
	touchThrottleStep      = 60 * time.Second
	maxSessionCacheEntries = 4096
)

type cachedAuth struct {
	sessionID string
	authCtx   AuthContext
	expiresAt time.Time
}

type touchEntry struct {
	sessionID string
	touchedAt time.Time
}

// sessionCache provides a bounded, LRU-evicted, explicitly invalidated in-memory
// cache so authenticated requests don't pay multiple sequential remote DB RTTs.
type sessionCache struct {
	mu         sync.Mutex
	maxEntries int
	now        func() time.Time

	entries   map[string]*list.Element
	entryLRU  *list.List
	touched   map[string]*list.Element
	touchLRU  *list.List
}

func newSessionCache() *sessionCache {
	return newSessionCacheWithCap(maxSessionCacheEntries, time.Now)
}

func newSessionCacheWithCap(maxEntries int, nowFn func() time.Time) *sessionCache {
	if maxEntries <= 0 {
		maxEntries = maxSessionCacheEntries
	}
	if nowFn == nil {
		nowFn = time.Now
	}
	return &sessionCache{
		maxEntries: maxEntries,
		now:        nowFn,
		entries:    make(map[string]*list.Element),
		entryLRU:   list.New(),
		touched:    make(map[string]*list.Element),
		touchLRU:   list.New(),
	}
}

func (c *sessionCache) get(sessionID string) (*AuthContext, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	elem, ok := c.entries[sessionID]
	if !ok {
		return nil, false
	}
	entry := elem.Value.(*cachedAuth)
	if c.now().After(entry.expiresAt) {
		c.entryLRU.Remove(elem)
		delete(c.entries, sessionID)
		return nil, false
	}
	c.entryLRU.MoveToFront(elem)
	cp := entry.authCtx
	return &cp, true
}

func (c *sessionCache) set(sessionID string, ac AuthContext) {
	c.mu.Lock()
	defer c.mu.Unlock()

	exp := c.now().Add(sessionCacheTTL)
	if elem, ok := c.entries[sessionID]; ok {
		entry := elem.Value.(*cachedAuth)
		entry.authCtx = ac
		entry.expiresAt = exp
		c.entryLRU.MoveToFront(elem)
		return
	}

	elem := c.entryLRU.PushFront(&cachedAuth{
		sessionID: sessionID,
		authCtx:   ac,
		expiresAt: exp,
	})
	c.entries[sessionID] = elem

	for c.entryLRU.Len() > c.maxEntries {
		back := c.entryLRU.Back()
		if back == nil {
			break
		}
		evicted := back.Value.(*cachedAuth)
		c.entryLRU.Remove(back)
		delete(c.entries, evicted.sessionID)
	}
}

func (c *sessionCache) deleteLocked(sessionID string) {
	if elem, ok := c.entries[sessionID]; ok {
		c.entryLRU.Remove(elem)
		delete(c.entries, sessionID)
	}
	if elem, ok := c.touched[sessionID]; ok {
		c.touchLRU.Remove(elem)
		delete(c.touched, sessionID)
	}
}

func (c *sessionCache) delete(sessionID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deleteLocked(sessionID)
}

func (c *sessionCache) deleteByUser(userID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for sid, elem := range c.entries {
		if elem.Value.(*cachedAuth).authCtx.User.ID == userID {
			c.deleteLocked(sid)
		}
	}
}

func (c *sessionCache) deleteByKaelSID(kaelSID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for sid, elem := range c.entries {
		entry := elem.Value.(*cachedAuth)
		if entry.authCtx.Session.KaelSID != nil && *entry.authCtx.Session.KaelSID == kaelSID {
			c.deleteLocked(sid)
		}
	}
}

func (c *sessionCache) deleteByKaelSub(kaelSub string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for sid, elem := range c.entries {
		entry := elem.Value.(*cachedAuth)
		if entry.authCtx.User.KaelSub != nil && *entry.authCtx.User.KaelSub == kaelSub {
			c.deleteLocked(sid)
		}
	}
}

func (c *sessionCache) shouldTouch(sessionID string) bool {
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, ok := c.touched[sessionID]; ok {
		te := elem.Value.(*touchEntry)
		if now.Sub(te.touchedAt) < touchThrottleStep {
			c.touchLRU.MoveToFront(elem)
			return false
		}
		te.touchedAt = now
		c.touchLRU.MoveToFront(elem)
		return true
	}

	elem := c.touchLRU.PushFront(&touchEntry{
		sessionID: sessionID,
		touchedAt: now,
	})
	c.touched[sessionID] = elem

	for c.touchLRU.Len() > c.maxEntries {
		back := c.touchLRU.Back()
		if back == nil {
			break
		}
		evicted := back.Value.(*touchEntry)
		c.touchLRU.Remove(back)
		delete(c.touched, evicted.sessionID)
	}
	return true
}
