// Package ratelimit counts attempts in memory. The count is per process and is
// lost on restart, which is enough while one server runs; several servers would
// need a shared store.
package ratelimit

import (
	"sync"
	"time"
)

const pruneAbove = 10_000

// Limiter allows a number of attempts per key in a fixed window.
type Limiter struct {
	limit  int
	window time.Duration
	now    func() time.Time

	mu      sync.Mutex
	entries map[string]entry
	pruneAt int
}

type entry struct {
	count int
	ends  time.Time
}

// New returns a limiter; now is time.Now outside of tests.
func New(limit int, window time.Duration, now func() time.Time) *Limiter {
	return &Limiter{limit: limit, window: window, now: now, entries: map[string]entry{}, pruneAt: pruneAbove}
}

// Allow counts one attempt and reports whether it is within the limit. Counting
// first means that parallel attempts cannot slip past.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.prune(now)

	current := l.entries[key]
	if !now.Before(current.ends) {
		current = entry{ends: now.Add(l.window)}
	}

	if current.count >= l.limit {
		return false
	}

	current.count++
	l.entries[key] = current

	return true
}

// Reset forgets key, for example after a correct password.
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	delete(l.entries, key)
}

func (l *Limiter) prune(now time.Time) {
	if len(l.entries) < l.pruneAt {
		return
	}

	for key, value := range l.entries {
		if !now.Before(value.ends) {
			delete(l.entries, key)
		}
	}

	// What is left is still needed: wait until it doubles before scanning again.
	l.pruneAt = max(pruneAbove, 2*len(l.entries))
}
