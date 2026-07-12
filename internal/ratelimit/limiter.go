package ratelimit

import (
	"sync"
	"time"
)

type Limiter struct {
	mu          sync.Mutex
	limit       int
	windows     map[string]window
	lastCleanup time.Time
	now         func() time.Time
}

type window struct {
	count int
	reset time.Time
}

func New(limit int) *Limiter {
	if limit <= 0 {
		limit = 100
	}
	return &Limiter{limit: limit, windows: make(map[string]window), now: time.Now}
}

func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	if l.lastCleanup.IsZero() || now.Sub(l.lastCleanup) >= time.Minute {
		for key, item := range l.windows {
			if !now.Before(item.reset) {
				delete(l.windows, key)
			}
		}
		l.lastCleanup = now
	}

	item := l.windows[key]
	if item.reset.IsZero() || !now.Before(item.reset) {
		item = window{reset: now.Add(time.Minute)}
	}
	if item.count >= l.limit {
		l.windows[key] = item
		return false
	}
	item.count++
	l.windows[key] = item
	return true
}
