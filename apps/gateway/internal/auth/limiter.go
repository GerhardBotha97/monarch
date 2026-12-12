package auth

import (
	"sync"
	"time"
)

type limitEntry struct {
	count int
	reset time.Time
}

// Limiter is a small fixed-window limiter suitable for a single gateway
// instance. A distributed limiter is required before horizontal scaling.
type Limiter struct {
	mu      sync.Mutex
	entries map[string]limitEntry
	limit   int
	window  time.Duration
	now     func() time.Time
}

func NewLimiter(limit int, window time.Duration) *Limiter {
	return &Limiter{
		entries: make(map[string]limitEntry),
		limit:   limit,
		window:  window,
		now:     time.Now,
	}
}

func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	entry, exists := l.entries[key]
	if !exists || now.After(entry.reset) {
		entry = limitEntry{count: 0, reset: now.Add(l.window)}
	}
	entry.count++
	l.entries[key] = entry

	if len(l.entries) > 5000 {
		for candidate, value := range l.entries {
			if now.After(value.reset) {
				delete(l.entries, candidate)
			}
		}
	}

	if entry.count > l.limit {
		return false, time.Until(entry.reset)
	}
	return true, 0
}

// Reset clears a key after a successful authentication.
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}
