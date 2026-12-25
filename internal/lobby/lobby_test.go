package lobby

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reasol-edu/edu-chess/internal/match"
	"github.com/reasol-edu/edu-chess/internal/store"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

var ana, luis, eva = match.Player{ID: "g1", Name: "Ana"}, match.Player{ID: "g2", Name: "Luis"}, match.Player{ID: "g3", Name: "Eva"}

func opts(c match.Color, minutes int) match.Options {
	return match.Options{Color: c, Minutes: minutes, Play: match.Everyone}
}

func setup(t *testing.T) (*Lobby, *store.Store, *clock) {
	st, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	c := &clock{t: time.UnixMilli(1e12)}
	l, err := New(st, c.now)
	if err != nil {
		t.Fatal(err)
	}
	return l, st, c
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func TestOnlyOneGetsTheSeat(t *testing.T) {
	l, _, _ := setup(t)
	id := must[string](t)(l.Create(ana, opts(match.WantWhite, 5), false))
	if l.Join(ana, id) != ErrOwn {
		t.Fatal("contra sí misma")
	}
	var wg sync.WaitGroup
	res := make(chan error, 40)
	for i := range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res <- l.Join(match.Player{ID: "x" + string(rune('A'+i)), Name: "X"}, id)
		}()
	}
	wg.Wait()
	close(res)
	ok := 0
	for e := range res {
		if e == nil {
			ok++
		} else if e != ErrTaken {
			t.Fatal(e)
		}
	}
	if ok != 1 {
		t.Fatal(ok, "han entrado")
	}
}

func TestLists(t *testing.T) {
	l, _, c := setup(t)
	watch, stop := l.Watch()
	defer stop()
	id := must[string](t)(l.Create(ana, opts(match.WantWhite, 5), false))
	<-watch
	if g, err := l.Create(ana, opts(match.Random, 0), false); err != ErrBusy || g != id {
		t.Fatal(g, err)
	}
	if _, err := l.Create(luis, opts(match.Random, 7), false); err != ErrOptions {
		t.Fatal(err)
	}
	if o := l.For(luis).Open; len(o) != 1 || o[0].Rival != "Ana" || o[0].Color != 1 || len(l.For(ana).Mine) != 1 || len(l.For(ana).Open) != 0 {
		t.Fatal(o)
	}
	if err := l.Join(luis, id); err != nil {
		t.Fatal(err)
	}
	if err := l.Join(luis, id); err != nil {
		t.Fatal("repetir la petición", err)
	}
	if len(l.For(eva).Open)+len(l.For(eva).Mine) != 0 || len(l.For(eva).Live) != 1 || l.For(eva).Live[0].See || len(l.For(luis).Mine) != 1 || !l.For(ana).Mine[0].Turn {
		t.Fatal("lista con la partida empezada")
	}
	if _, err := l.Sit(id, eva); err != ErrNotFound {
		t.Fatal("entra un extraño", err)
	}
	if _, err := l.Do(id, eva, match.Order{Do: "resign"}); err != ErrNotFound {
		t.Fatal(err)
	}
	// Si el otro se va, a los 60 s se puede empezar otra
	a := must[*Seat](t)(l.Sit(id, ana))
	defer a.Leave()
	if l.Tick(); !l.For(ana).Mine[0].Here {
		t.Fatal("recién llegado")
	}
	for range 30 {
		c.add(time.Second)
		l.Heard(id, ana, false)
		l.Tick()
	}
	if _, err := l.Create(ana, opts(match.Random, 0), false); err != ErrBusy || l.For(ana).Mine[0].Here {
		t.Fatal(err)
	}
	c.add(40 * time.Second)
	l.Tick()
	other := must[string](t)(l.Create(ana, opts(match.Random, 0), false))
	if len(l.For(ana).Mine) != 2 {
		t.Fatal("debería conservar la suspendida")
	}
	if l.Withdraw(luis, other) != ErrNotFound || l.Withdraw(ana, id) != ErrTaken || l.Withdraw(ana, other) != nil {
		t.Fatal("retirar")
	}
}

func TestAbandonedOfferDisappears(t *testing.T) {
	l, st, c := setup(t)
	id := must[string](t)(l.Create(ana, opts(match.Random, 0), false))
	s := must[*Seat](t)(l.Sit(id, ana))
	for range 100 {
		c.add(time.Second)
		l.Heard(id, ana, false)
		l.Tick()
	}
	if len(l.For(luis).Open) != 1 {
		t.Fatal("ha caducado estando ella")
	}
	s.Leave()
	c.add(3 * time.Second)
	l.Tick()
	if len(l.For(luis).Open) != 0 {
		t.Fatal("se sigue ofreciendo")
	}
	c.add(61 * time.Second)
	l.Tick()
	if l.Join(luis, id) != ErrNotFound {
		t.Fatal("sigue ahí")
	}
	if _, err := st.Game(id); err != store.ErrNotFound {
		t.Fatal(err)
	}
}

func TestSurvivesRestart(t *testing.T) {
	l, st, c := setup(t)
	id := must[string](t)(l.Create(ana, opts(match.WantWhite, 5), false))
	if err := l.Join(luis, id); err != nil {
		t.Fatal(err)
	}
	waiting := must[string](t)(l.Create(eva, opts(match.Random, 0), false))
	a, b := must[*Seat](t)(l.Sit(id, ana)), must[*Seat](t)(l.Sit(id, luis))
	v, _ := a.View()
	if r, err := l.Do(id, ana, match.Order{Do: "move", V: v.V, Move: "e2e4"}); r != match.OK || err != nil {
		t.Fatal(r, err)
	}
	c.add(5 * time.Second)
	if v, _ = b.View(); v.Left[1] != 295000 || !v.Run {
		t.Fatalf("%+v", v)
	}
	c.add(time.Hour)
	l, err := New(st, c.now)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.For(luis).Open) != 0 || l.Join(luis, waiting) != ErrNotFound {
		t.Fatal("la oferta debería haberse retirado")
	}
	if m := l.For(luis).Mine; len(m) != 1 || !m[0].Turn {
		t.Fatal(m)
	}
	b = must[*Seat](t)(l.Sit(id, luis))
	if v, _ = b.View(); v.N != 1 || v.Run || v.Left[1] != 300000 {
		t.Fatalf("%+v", v)
	}
	must[*Seat](t)(l.Sit(id, ana))
	if v, _ = b.View(); !v.Run {
		t.Fatal("no se reanuda")
	}
}

func TestDiskFailure(t *testing.T) {
	l, st, _ := setup(t)
	id := must[string](t)(l.Create(ana, opts(match.WantWhite, 5), false))
	l.Join(luis, id)
	a := must[*Seat](t)(l.Sit(id, ana))
	v, _ := a.View()
	st.Close()
	if _, err := l.Do(id, ana, match.Order{Do: "move", V: v.V, Move: "e2e4"}); err == nil {
		t.Fatal("dice que sí sin haberla guardado")
	}
	if w, _ := a.View(); w.N != 0 || w.V != v.V {
		t.Fatalf("se ve una jugada que no está guardada: %+v", w)
	}
}

func TestFinishedGameUnloadsAndComesBack(t *testing.T) {
	l, _, c := setup(t)
	id := must[string](t)(l.Create(ana, opts(match.WantWhite, 0), false))
	l.Join(luis, id)
	a := must[*Seat](t)(l.Sit(id, ana))
	l.Do(id, ana, match.Order{Do: "resign"})
	a.Leave()
	c.add(2 * time.Minute)
	l.Tick()
	if len(l.tables) != 0 {
		t.Fatal("sigue en memoria")
	}
	if _, err := l.Sit(id, eva); err != ErrNotFound || len(l.tables) != 0 {
		t.Fatal("la carga un extraño")
	}
	b := must[*Seat](t)(l.Sit(id, luis))
	if v, ok := b.View(); !ok || v.Why != match.Cancelled {
		t.Fatal(v)
	}
}

// Muchas partidas a la vez, para que el detector de carreras tenga qué mirar
func TestManyAtOnce(t *testing.T) {
	l, _, _ := setup(t)
	done := make(chan struct{})
	go l.Run(done)
	defer close(done)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, q := match.Player{ID: "a" + string(rune('A'+i)), Name: "A"}, match.Player{ID: "b" + string(rune('A'+i)), Name: "B"}
			id, err := l.Create(p, opts(match.WantWhite, 5), false)
			if err != nil {
				t.Error(err)
				return
			}
			if err := l.Join(q, id); err != nil {
				t.Error(err)
				return
			}
			a, _ := l.Sit(id, p)
			b, _ := l.Sit(id, q)
			defer a.Leave()
			defer b.Leave()
			for n, u := range []string{"e2e4", "e7e5", "f1c4", "b8c6", "d1h5", "g8f6", "h5f7"} {
				who, s := p, a
				if n%2 == 1 {
					who, s = q, b
				}
				v, _ := s.View()
				l.For(who)
				if r, err := l.Do(id, who, match.Order{Do: "move", V: v.V, Move: u}); r != match.OK || err != nil {
					t.Error(n, r, err)
				}
			}
			if v, _ := b.View(); v.Why != match.ByMate {
				t.Error(v.Why)
			}
		}()
	}
	wg.Wait()
}

func TestWatching(t *testing.T) {
	l, _, c := setup(t)
	user := match.Player{ID: "u1", Name: "Marta"}
	guest := match.Player{ID: "g9", Name: "Leo", Guest: true}
	o := opts(match.WantWhite, 0)
	o.Watch = match.Users
	id := must[string](t)(l.Create(ana, o, false))
	if _, err := l.Sit(id, user); err != ErrNotFound {
		t.Fatal("aún no hay nada que mirar", err)
	}
	l.Join(luis, id)
	if _, err := l.Sit(id, guest); err != ErrNotFound || l.For(guest).Live[0].See || !l.For(user).Live[0].See {
		t.Fatal("invitados", err)
	}
	a, s := must[*Seat](t)(l.Sit(id, ana)), must[*Seat](t)(l.Sit(id, user))
	if v, _ := a.View(); v.Eyes != 1 {
		t.Fatal(v.Eyes)
	}
	if v, _ := s.View(); v.Me != match.Nobody || v.Legal != "" || v.CanU || v.Names[0] != "Ana" {
		t.Fatalf("%+v", v)
	}
	if _, err := l.Do(id, user, match.Order{Do: "resign"}); err != ErrNotFound {
		t.Fatal("un mirón manda", err)
	}
	s.Leave()
	if v, _ := a.View(); v.Eyes != 0 {
		t.Fatal(v.Eyes)
	}
	a.Leave()
	c.add(3 * time.Second)
	l.Tick()
	c.add(61 * time.Second)
	l.Tick()
	if g := l.For(user); len(g.Live) != 0 || len(g.Held) != 1 {
		t.Fatalf("%+v", g)
	}
}

func TestPrivateGame(t *testing.T) {
	l, _, _ := setup(t)
	id := must[string](t)(l.Create(ana, opts(match.Random, 0), true))
	a := must[*Seat](t)(l.Sit(id, ana))
	v, _ := a.View()
	if len(v.Code) != 6 || len(l.For(luis).Open) != 0 || !l.For(ana).Mine[0].Code {
		t.Fatalf("%+v", v)
	}
	if _, err := l.ByCode(""); err != ErrNotFound {
		t.Fatal(err)
	}
	if g, err := l.ByCode(" " + strings.ToUpper(v.Code[:3]) + "-" + v.Code[3:]); err != nil || g != id {
		t.Fatal(g, err)
	}
	if err := l.Join(luis, id); err != nil {
		t.Fatal(err)
	}
	if _, err := l.ByCode(v.Code); err != ErrNotFound || len(l.For(eva).Live) != 0 {
		t.Fatal("ya empezada, se sigue viendo", err)
	}
	if v, _ = a.View(); v.Code != "" {
		t.Fatal("el código sigue saliendo")
	}
}

func TestUsersOnly(t *testing.T) {
	l, _, _ := setup(t)
	guest := match.Player{ID: "g9", Name: "Leo", Guest: true}
	o := opts(match.Random, 0)
	o.Play = match.Users
	if _, err := l.Create(guest, o, false); err != ErrOptions {
		t.Fatal(err)
	}
	id := must[string](t)(l.Create(ana, o, false))
	if len(l.For(guest).Open) != 0 || l.Join(guest, id) != ErrUsers || l.Join(luis, id) != nil {
		t.Fatal()
	}
}

func TestRematch(t *testing.T) {
	l, _, c := setup(t)
	id := must[string](t)(l.Create(ana, opts(match.WantWhite, 5), false))
	l.Join(luis, id)
	a, b := must[*Seat](t)(l.Sit(id, ana)), must[*Seat](t)(l.Sit(id, luis))
	l.Do(id, ana, match.Order{Do: "resign"})
	again := match.Order{Do: "again"}
	l.Do(id, ana, again)
	a.Leave()
	a = must[*Seat](t)(l.Sit(id, ana))
	if v, _ := b.View(); v.Again != 0 {
		t.Fatal("quien se va no quiere la revancha")
	}
	// Si Luis se mete en otra, no hay revancha
	other := must[string](t)(l.Create(luis, opts(match.Random, 0), false))
	l.Do(id, ana, again)
	if _, err := l.Do(id, luis, again); err != ErrBusy {
		t.Fatal(err)
	}
	l.Withdraw(luis, other)
	if r, err := l.Do(id, luis, again); r != match.OK || err != nil {
		t.Fatal(r, err)
	}
	v, _ := a.View()
	if v.Next == "" {
		t.Fatalf("%+v", v)
	}
	if s := must[*Seat](t)(l.Sit(v.Next, luis)); s == nil {
		t.Fatal()
	} else if w, _ := s.View(); w.Me != match.White || w.Phase != match.Playing {
		t.Fatalf("%+v", w)
	}
	if r, _ := l.Do(id, ana, again); r != match.Repeated {
		t.Fatal("otra revancha de la misma")
	}
	c.add(time.Second)
	l.Tick()
}
