package auth

import (
	"sync"
	"time"
)

type IPLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	entries map[string]*ipWindow
}

type ipWindow struct {
	start time.Time
	count int
}

func NewIPLimiter(limit int, window time.Duration) *IPLimiter {
	return &IPLimiter{limit: limit, window: window, entries: make(map[string]*ipWindow)}
}

func (l *IPLimiter) Allow(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.entries) > 10000 {
		for key, e := range l.entries {
			if now.Sub(e.start) >= l.window {
				delete(l.entries, key)
			}
		}
	}

	e, ok := l.entries[ip]
	if !ok || now.Sub(e.start) >= l.window {
		l.entries[ip] = &ipWindow{start: now, count: 1}
		return true
	}
	if e.count >= l.limit {
		return false
	}
	e.count++
	return true
}
