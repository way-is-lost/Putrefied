package api

import (
	"sync"
	"time"
)

const (
	loginWindow         = 5 * time.Minute
	maxFailuresPerPair  = 5  // same username from the same address
	maxFailuresPerUser  = 50 // same username from any address (X-Forwarded-For can be spoofed)
	maxTrackedLoginKeys = 10000
)

type failureWindow struct {
	count   int
	resetAt time.Time
}

// loginLimiter counts failed logins in fixed windows, in memory.
type loginLimiter struct {
	mu      sync.Mutex
	entries map[string]failureWindow
	now     func() time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{entries: map[string]failureWindow{}, now: time.Now}
}

// retryAfter returns how long the caller must wait, or zero when a login attempt is allowed.
func (l *loginLimiter) retryAfter(username, ip string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	var wait time.Duration
	check := func(key string, limit int) {
		if e, ok := l.entries[key]; ok && now.Before(e.resetAt) && e.count >= limit {
			wait = max(wait, e.resetAt.Sub(now))
		}
	}
	check("p|"+username+"|"+ip, maxFailuresPerPair)
	check("u|"+username, maxFailuresPerUser)
	return wait
}

func (l *loginLimiter) fail(username, ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.entries) >= maxTrackedLoginKeys {
		for k, e := range l.entries {
			if !now.Before(e.resetAt) {
				delete(l.entries, k)
			}
		}
		if len(l.entries) >= maxTrackedLoginKeys {
			clear(l.entries)
		}
	}
	for _, key := range []string{"p|" + username + "|" + ip, "u|" + username} {
		e, ok := l.entries[key]
		if !ok || !now.Before(e.resetAt) {
			e = failureWindow{resetAt: now.Add(loginWindow)}
		}
		e.count++
		l.entries[key] = e
	}
}

func (l *loginLimiter) succeed(username, ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, "p|"+username+"|"+ip)
}
