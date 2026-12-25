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

func (l *limiter) reset(who string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.seen, who)
}

// streams son las conexiones en directo de cada cual: para que nadie abra demasiadas y para poder cortárselas.
type streams struct {
	mu   sync.Mutex
	open map[string]map[chan struct{}]bool
}

// take abre una. Hay que atender a `cut` y llamar a `free` al acabar.
func (s *streams) take(who string, limit int) (cut chan struct{}, free func(), ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.open[who]) >= limit {
		return nil, nil, false
	}
	if s.open[who] == nil {
		s.open[who] = map[chan struct{}]bool{}
	}
	cut = make(chan struct{})
	s.open[who][cut] = true
	return cut, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if delete(s.open[who], cut); len(s.open[who]) == 0 {
			delete(s.open, who)
		}
	}, true
}

func (s *streams) cut(who string) { s.cutIf(func(x string) bool { return x == who }) }

func (s *streams) cutIf(f func(who string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for who, all := range s.open {
		if !f(who) {
			continue
		}
		for c := range all {
			close(c)
		}
		delete(s.open, who)
	}
}
