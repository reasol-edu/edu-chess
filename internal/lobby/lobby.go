// Package lobby tiene las partidas vivas: las crea, sienta a los jugadores, les pasa las órdenes, las guarda y avisa a quien las sigue.
package lobby

import (
	"cmp"
	"crypto/rand"
	"errors"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/reasol-edu/edu-chess/internal/match"
	"github.com/reasol-edu/edu-chess/internal/store"
)

var (
	ErrNotFound = errors.New("esa partida no existe")
	ErrTaken    = errors.New("ya ha entrado otra persona")
	ErrOwn      = errors.New("es tu propia partida")
	ErrBusy     = errors.New("ya tienes una partida a medias")
	ErrOptions  = errors.New("opciones no válidas")
	ErrFull     = errors.New("hay demasiadas partidas")
)

const (
	maxLive = 1000        // partidas sin acabar
	keep    = time.Minute // una partida acabada que nadie mira se queda este rato en memoria
)

// Orden de los cerrojos: primero el del lobby y luego el de una mesa; nunca al revés ni dos mesas a la vez.
type Lobby struct {
	st     *store.Store
	now    func() time.Time
	mu     sync.Mutex
	tables map[string]*table
	subs   map[chan struct{}]bool
}

type table struct {
	mu   sync.Mutex
	m    *match.Match
	subs map[chan struct{}]bool
	idle time.Time // desde cuándo no la sigue nadie
	dead bool      // retirada o descargada: hay que volver a buscarla
}

func New(st *store.Store, now func() time.Time) (*Lobby, error) {
	l := &Lobby{st: st, now: now, tables: map[string]*table{}, subs: map[chan struct{}]bool{}}
	live, err := st.Live()
	if err != nil {
		return nil, err
	}
	for _, r := range live {
		if r.Phase == match.Waiting { // quien la creó ya no está: el programa se ha cerrado
			if err := st.DeleteGame(r.ID); err != nil {
				return nil, err
			}
			continue
		}
		m, err := match.Restore(r)
		if err != nil {
			log.Printf("la partida %s no se puede recuperar: %v", r.ID, err)
			continue
		}
		l.tables[r.ID] = newTable(m, now())
	}
	return l, nil
}

func newTable(m *match.Match, now time.Time) *table {
	return &table{m: m, subs: map[chan struct{}]bool{}, idle: now}
}

// Run vigila relojes y ausencias hasta que se cierre `done`.
func (l *Lobby) Run(done <-chan struct{}) {
	t := time.NewTicker(200 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
			l.Tick()
		}
	}
}

func wake(subs map[chan struct{}]bool) {
	for c := range subs {
		select {
		case c <- struct{}{}:
		default: // ya tiene un aviso pendiente
		}
	}
}

func (l *Lobby) changed() {
	l.mu.Lock()
	defer l.mu.Unlock()
	wake(l.subs)
}

func (l *Lobby) all() []*table {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]*table, 0, len(l.tables))
	for _, t := range l.tables {
		out = append(out, t)
	}
	return out
}

// Tick hace correr el tiempo en todas las partidas.
func (l *Lobby) Tick() {
	now, news := l.now(), false
	for _, t := range l.all() {
		t.mu.Lock()
		was, before := t.m.Suspended(now), t.m.Record()
		changed, save := t.m.Tick(now)
		if save && !t.save(l, before, now) {
			changed = false // se volverá a intentar en la siguiente vuelta
		}
		if changed {
			wake(t.subs)
		}
		news = news || changed || was != t.m.Suspended(now)
		id, abandoned := t.m.ID(), t.m.Abandoned(now)
		unload := t.m.Phase() == match.Over && len(t.subs) == 0 && now.Sub(t.idle) > keep
		t.mu.Unlock()
		if abandoned || unload {
			news = l.drop(id, t, abandoned) || news
		}
	}
	if news {
		l.changed()
	}
}

// drop quita la partida de la memoria, y del disco si nadie llegó a jugarla.
func (l *Lobby) drop(id string, t *table, erase bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	t.mu.Lock()
	defer t.mu.Unlock()
	now := l.now()
	if erase && !t.m.Abandoned(now) || !erase && len(t.subs) > 0 { // ha cambiado mientras tanto
		return false
	}
	if erase {
		if err := l.st.DeleteGame(id); err != nil {
			log.Printf("no se ha podido borrar la partida %s: %v", id, err)
			return false
		}
	}
	t.dead = true
	wake(t.subs)
	delete(l.tables, id)
	return erase
}

// save guarda; si no se puede, deja la partida como estaba: nadie ve una jugada que no está en el disco.
func (t *table) save(l *Lobby, before match.Record, now time.Time) bool {
	err := l.st.SaveGame(t.m.Record())
	if err == nil {
		return true
	}
	log.Printf("no se ha podido guardar la partida %s: %v", t.m.ID(), err)
	if err := t.m.Rollback(before, now); err != nil {
		log.Printf("ni volver atrás en la partida %s: %v", t.m.ID(), err)
	}
	return false
}

// ── Crear y entrar ───────────────────────────────────────────────────────

// newID: 10 letras y cifras al azar, sin las que se confunden.
func newID() string {
	const abc = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 0, 10)
	for r := make([]byte, 1); len(b) < cap(b); {
		rand.Read(r)
		if int(r[0]) < 256/len(abc)*len(abc) {
			b = append(b, abc[int(r[0])%len(abc)])
		}
	}
	return string(b)
}

func coin() bool { b := make([]byte, 1); rand.Read(b); return b[0]&1 == 1 }

// busy: la partida que alguien tiene a medias, si no está suspendida. Con l.mu cogido.
func (l *Lobby) busy(id string, now time.Time) string {
	for _, t := range l.tables {
		t.mu.Lock()
		mine := t.m.Has(id) && t.m.Phase() != match.Over && !t.m.Suspended(now)
		gid := t.m.ID()
		t.mu.Unlock()
		if mine {
			return gid
		}
	}
	return ""
}

// Create abre una partida que busca rival. Con ErrBusy, devuelve la que ya tenía.
func (l *Lobby) Create(p match.Player, color match.Color, minutes int) (string, error) {
	if color < match.Random || color > match.WantBlack || !slices.Contains(match.Minutes, minutes) {
		return "", ErrOptions
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if g := l.busy(p.ID, now); g != "" {
		return g, ErrBusy
	}
	if len(l.tables) >= maxLive {
		return "", ErrFull
	}
	m := match.New(newID(), p, color, minutes, now)
	// Cuenta como presente mientras abre la partida
	m.Connect(p.ID, now)
	m.Disconnect(p.ID, now)
	if err := l.st.SaveGame(m.Record()); err != nil {
		return "", err
	}
	l.tables[m.ID()] = newTable(m, now)
	wake(l.subs)
	return m.ID(), nil
}

// Join sienta a alguien. El primero que llega se queda el sitio.
func (l *Lobby) Join(p match.Player, id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	t, now := l.tables[id], l.now()
	if t == nil {
		return ErrNotFound
	}
	t.mu.Lock()
	mine, own := t.m.Side(p.ID) != match.Nobody, t.m.Has(p.ID)
	t.mu.Unlock()
	if mine { // ya estaba dentro: habrá repetido la petición
		return nil
	}
	if own {
		return ErrOwn
	}
	if l.busy(p.ID, now) != "" {
		return ErrBusy
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	before := t.m.Record()
	if t.m.Join(p, coin(), now) != match.OK {
		return ErrTaken
	}
	if err := l.st.SaveGame(t.m.Record()); err != nil {
		t.m.Rollback(before, now)
		return err
	}
	wake(t.subs)
	wake(l.subs)
	return nil
}

// Withdraw retira una partida propia que aún busca rival.
func (l *Lobby) Withdraw(p match.Player, id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.tables[id]
	if t == nil {
		return ErrNotFound
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.m.Has(p.ID) {
		return ErrNotFound
	}
	if t.m.Phase() != match.Waiting {
		return ErrTaken
	}
	if err := l.st.DeleteGame(id); err != nil {
		return err
	}
	t.dead = true
	delete(l.tables, id)
	wake(t.subs)
	wake(l.subs)
	return nil
}

// ── Seguir una partida ───────────────────────────────────────────────────

// find devuelve la mesa si es de esa persona; si ya no está en memoria, la busca en el disco. Con l.mu cogido.
func (l *Lobby) find(id, who string) (*table, error) {
	t := l.tables[id]
	if t == nil {
		r, err := l.st.Game(id)
		if errors.Is(err, store.ErrNotFound) || err == nil && r.Phase != match.Over {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		m, err := match.Restore(r)
		if err != nil {
			return nil, err
		}
		t = newTable(m, l.now())
		if m.Has(who) { // no se carga por la petición de un extraño
			l.tables[id] = t
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.m.Has(who) {
		return nil, ErrNotFound // no se dice que existe
	}
	return t, nil
}

func (l *Lobby) table(id, who string) (*table, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.find(id, who)
}

// Seat es la conexión en directo de un jugador con su partida.
type Seat struct {
	C  chan struct{} // hay algo nuevo que ver
	l  *Lobby
	t  *table
	id string
}

func (l *Lobby) Sit(id, who string) (*Seat, error) {
	l.mu.Lock()
	t, err := l.find(id, who)
	if err != nil {
		l.mu.Unlock()
		return nil, err
	}
	s := &Seat{C: make(chan struct{}, 1), l: l, t: t, id: who}
	t.mu.Lock()
	t.subs[s.C] = true
	t.m.Connect(who, l.now())
	wake(t.subs)
	t.mu.Unlock()
	wake(l.subs)
	l.mu.Unlock()
	return s, nil
}

// View dice cómo está la partida; false si la han retirado.
func (s *Seat) View() (match.View, bool) {
	s.t.mu.Lock()
	defer s.t.mu.Unlock()
	return s.t.m.View(s.id, s.l.now()), !s.t.dead
}

func (s *Seat) Leave() {
	s.t.mu.Lock()
	defer s.t.mu.Unlock()
	now := s.l.now()
	delete(s.t.subs, s.C)
	s.t.idle = now
	s.t.m.Disconnect(s.id, now)
}

func (l *Lobby) Moves(id, who string) (string, error) {
	t, err := l.table(id, who)
	if err != nil {
		return "", err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.m.Moves(), nil
}

// Heard: un jugador da señales de vida.
func (l *Lobby) Heard(id, who string, hidden bool) error {
	t, err := l.table(id, who)
	if err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	now := l.now()
	before := t.m.View(who, now)
	t.m.Heard(who, hidden, now)
	if after := t.m.View(who, now); after.Here != before.Here || after.Run != before.Run {
		wake(t.subs)
	}
	return nil
}

// Do ejecuta una orden. Contesta cuando ya está guardada.
func (l *Lobby) Do(id, who string, o match.Order) (match.Reply, error) {
	t, err := l.table(id, who)
	if err != nil {
		return "", err
	}
	t.mu.Lock()
	now := l.now()
	before := t.m.Record()
	r, save := t.m.Do(who, o, now)
	if save && !t.save(l, before, now) {
		t.mu.Unlock()
		return "", errors.New("no se ha podido guardar")
	}
	if save || r == match.OK {
		wake(t.subs)
	}
	t.mu.Unlock()
	if save {
		l.changed()
	}
	return r, nil
}

// ── La lista ─────────────────────────────────────────────────────────────

type Row struct {
	ID    string      `json:"id"`
	Phase match.Phase `json:"ph"`
	Rival string      `json:"rival"` // o quien la creó, si busca rival
	Guest bool        `json:"guest"`
	Color int         `json:"color"` // el que te toca: 0 blancas, 1 negras, -1 al azar
	Min   int         `json:"min"`
	N     int         `json:"n"`
	Turn  bool        `json:"turn"` // te toca
	Here  bool        `json:"here"` // el rival está conectado
	at    time.Time
}

type List struct {
	Mine []Row `json:"mine"`
	Open []Row `json:"open"`
}

// For prepara la lista de alguien: lo que tiene a medias y lo que busca rival.
func (l *Lobby) For(who string) List {
	now := l.now()
	out := List{Mine: []Row{}, Open: []Row{}}
	for _, t := range l.all() {
		t.mu.Lock()
		m := t.m
		r := m.Record()
		mine := m.Has(who)
		row := Row{ID: r.ID, Phase: r.Phase, Rival: r.Creator.Name, Guest: r.Creator.Guest, Min: r.Minutes, N: len(r.Plies), at: r.Created}
		switch {
		case t.dead || r.Phase == match.Over:
		case r.Phase == match.Waiting:
			row.Color = map[match.Color]int{match.Random: -1, match.WantWhite: 1, match.WantBlack: 0}[r.Color]
			if mine {
				out.Mine = append(out.Mine, row)
			} else if m.Absent(0, now) == 0 { // si acaba de cortarse, mejor no ofrecerla
				out.Open = append(out.Open, row)
			}
		case mine:
			me := m.Side(who)
			row.Color, row.Rival, row.Guest = int(me), r.Players[me.Other()].Name, r.Players[me.Other()].Guest
			row.Turn, row.Here = m.Game().WhiteToMove() == (me == match.White), m.Absent(me.Other(), now) == 0
			out.Mine = append(out.Mine, row)
		}
		t.mu.Unlock()
	}
	old := func(a, b Row) int { return cmp.Or(a.at.Compare(b.at), strings.Compare(a.ID, b.ID)) }
	slices.SortFunc(out.Mine, func(a, b Row) int { return old(b, a) })
	slices.SortFunc(out.Open, old) // quien más lleva esperando, primero
	return out
}

// Watch avisa cuando cambia la lista.
func (l *Lobby) Watch() (c chan struct{}, stop func()) {
	c = make(chan struct{}, 1)
	l.mu.Lock()
	l.subs[c] = true
	l.mu.Unlock()
	return c, func() {
		l.mu.Lock()
		delete(l.subs, c)
		l.mu.Unlock()
	}
}
