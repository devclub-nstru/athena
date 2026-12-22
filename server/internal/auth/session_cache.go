package auth

import (
	"sync"
	"time"
)

const (
	sessionCacheTTL   = 15 * time.Second
	touchThrottleStep = 60 * time.Second
)

type cachedAuth struct {
	authCtx   AuthContext
	expiresAt time.Time
}

// sessionCache provides a short-lived, explicitly invalidated in-memory cache
// so authenticated requests don't pay multiple sequential remote DB RTTs.
type sessionCache struct {
	mu      sync.RWMutex
	entries map[string]cachedAuth
	touched map[string]time.Time
}

func newSessionCache() *sessionCache {
	return &sessionCache{
		entries: make(map[string]cachedAuth),
		touched: make(map[string]time.Time),
	}
}

func (c *sessionCache) get(sessionID string) (*AuthContext, bool) {
	c.mu.RLock()
	entry, ok := c.entries[sessionID]
	c.mu.RUnlock()
	if !ok || time.Now().After(entry.expiresAt) {
		return nil, false
	}
	cp := entry.authCtx
	return &cp, true
}

func (c *sessionCache) set(sessionID string, ac AuthContext) {
	c.mu.Lock()
	c.entries[sessionID] = cachedAuth{
		authCtx:   ac,
		expiresAt: time.Now().Add(sessionCacheTTL),
	}
	c.mu.Unlock()
}

func (c *sessionCache) delete(sessionID string) {
	c.mu.Lock()
	delete(c.entries, sessionID)
	delete(c.touched, sessionID)
	c.mu.Unlock()
}

func (c *sessionCache) deleteByUser(userID string) {
	c.mu.Lock()
	for sid, entry := range c.entries {
		if entry.authCtx.User.ID == userID {
			delete(c.entries, sid)
			delete(c.touched, sid)
		}
	}
	c.mu.Unlock()
}

func (c *sessionCache) deleteByKaelSID(kaelSID string) {
	c.mu.Lock()
	for sid, entry := range c.entries {
		if entry.authCtx.Session.KaelSID != nil && *entry.authCtx.Session.KaelSID == kaelSID {
			delete(c.entries, sid)
			delete(c.touched, sid)
		}
	}
	c.mu.Unlock()
}

func (c *sessionCache) shouldTouch(sessionID string) bool {
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if last, ok := c.touched[sessionID]; ok && now.Sub(last) < touchThrottleStep {
		return false
	}
	c.touched[sessionID] = now
	return true
}
