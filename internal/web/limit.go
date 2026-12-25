package web

import (
	"sync"
	"time"
)

// limiter: cuántas veces puede hacer algo la misma dirección. Admite rachas (una clase entera sale a Internet con una sola IP).
type limiter struct {
	mu    sync.Mutex
	burst float64
	every time.Duration // lo que tarda en recuperar una
	seen  map[string]*bucket
}

type bucket struct {
	left float64
	at   time.Time
}

func newLimiter(burst int, every time.Duration) *limiter {
	return &limiter{burst: float64(burst), every: every, seen: map[string]*bucket{}}
}

func (l *limiter) allow(who string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.seen) > 10000 { // olvidar a los que ya lo tienen todo recuperado
		for k, b := range l.seen {
			if b.left+float64(now.Sub(b.at))/float64(l.every) >= l.burst {
				delete(l.seen, k)
			}
		}
	}
	b := l.seen[who]
	if b == nil {
		b = &bucket{left: l.burst, at: now}
		l.seen[who] = b
	}
	b.left = min(l.burst, b.left+float64(now.Sub(b.at))/float64(l.every))
	b.at = now
	if b.left < 1 {
		return false
	}
	b.left--
	return true
}

// counter: cuántas conexiones en directo tiene abiertas cada cual
type counter struct {
	mu sync.Mutex
	n  map[string]int
}

func (c *counter) take(who string, limit int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n[who] >= limit {
		return false
	}
	c.n[who]++
	return true
}

func (c *counter) free(who string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n[who]--; c.n[who] <= 0 {
		delete(c.n, who)
	}
}
