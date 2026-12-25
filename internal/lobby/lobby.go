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
	ErrMany     = errors.New("tienes demasiadas partidas suspendidas")
	ErrUsers    = errors.New("solo pueden entrar usuarios")
)

const (
	maxLive = 1000        // partidas sin acabar
	maxHeld = 10          // suspendidas por persona
	keep    = time.Minute // una partida acabada que nadie mira se queda este rato en memoria
)

// Orden de los cerrojos: primero el del lobby y luego el de una mesa; nunca al revés ni dos mesas a la vez.
type Lobby struct {
	st     *store.Store
	now    func() time.Time
	mu     sync.Mutex
	tables map[string]*table
	subs   map[chan struct{}]bool
	cuts   match.Cuts // las de las partidas nuevas
}

type table struct {
	mu   sync.Mutex
	m    *match.Match
	subs map[chan struct{}]bool
	eyes int       // cuántos miran sin jugar
	idle time.Time // desde cuándo no la sigue nadie
	dead bool      // retirada o descargada: hay que volver a buscarla
}

func New(st *store.Store, now func() time.Time) (*Lobby, error) {
	l := &Lobby{st: st, now: now, tables: map[string]*table{}, subs: map[chan struct{}]bool{}, cuts: match.DefaultCuts}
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
		m, err := match.Restore(r, now())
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
		if was != t.m.Suspended(now) {
			wake(t.subs)
		}
		id, abandoned := t.m.ID(), t.m.Withdrawn(now)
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
	if erase && !t.m.Withdrawn(now) || !erase && len(t.subs) > 0 { // ha cambiado mientras tanto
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

// newID: letras y cifras al azar, sin las que se confunden.
func newID(n int) string {
	const abc = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 0, n)
	for r := make([]byte, 1); len(b) < cap(b); {
		rand.Read(r)
		if int(r[0]) < 256/len(abc)*len(abc) {
			b = append(b, abc[int(r[0])%len(abc)])
		}
	}
	return string(b)
}

func coin() bool { b := make([]byte, 1); rand.Read(b); return b[0]&1 == 1 }

// SetCuts cambia las reglas de los cortes de las partidas que se creen desde ahora.
func (l *Lobby) SetCuts(c match.Cuts) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cuts = c
}

// free comprueba que alguien puede empezar otra partida. Si no, dice cuál tiene a medias. Con l.mu cogido.
func (l *Lobby) free(id string, now time.Time) (string, error) {
	held := 0
	for _, t := range l.tables {
		t.mu.Lock()
		mine, held1, gid := t.m.Has(id) && t.m.Phase() != match.Over, t.m.Suspended(now), t.m.ID()
		t.mu.Unlock()
		if !mine {
			continue
		}
		if !held1 {
			return gid, ErrBusy
		}
		held++
	}
	if held >= maxHeld {
		return "", ErrMany
	}
	if len(l.tables) >= maxLive {
		return "", ErrFull
	}
	return "", nil
}

// Create abre una partida que busca rival; `private` la deja fuera de la lista y le pone un código. Con ErrBusy, devuelve la que ya tenía.
func (l *Lobby) Create(p match.Player, o match.Options, private bool) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	o.Cuts, o.Code = l.cuts, ""
	if private {
		o.Code = l.newCode()
	}
	if !o.Valid() || o.Play == match.Users && p.Guest {
		return "", ErrOptions
	}
	now := l.now()
	if g, err := l.free(p.ID, now); err != nil {
		return g, err
	}
	m := match.New(newID(10), p, o, now)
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

// newCode: seis letras y cifras que no use otra partida que busque rival. Con l.mu cogido.
func (l *Lobby) newCode() string {
	for {
		if c := newID(6); l.coded(c) == nil {
			return c
		}
	}
}

func (l *Lobby) coded(code string) *table {
	for _, t := range l.tables {
		t.mu.Lock()
		same := t.m.Phase() == match.Waiting && t.m.Options().Code == code
		t.mu.Unlock()
		if same {
			return t
		}
	}
	return nil
}

// ByCode busca la partida que espera con ese código (da igual mayúsculas, espacios o guiones).
func (l *Lobby) ByCode(code string) (string, error) {
	code = strings.NewReplacer(" ", "", "-", "").Replace(strings.ToLower(code))
	l.mu.Lock()
	defer l.mu.Unlock()
	if t := l.coded(code); t != nil && code != "" {
		return t.m.ID(), nil
	}
	return "", ErrNotFound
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
	mine, own, who := t.m.Side(p.ID) != match.Nobody, t.m.Has(p.ID), t.m.Options().Play
	t.mu.Unlock()
	if mine { // ya estaba dentro: habrá repetido la petición
		return nil
	}
	if own {
		return ErrOwn
	}
	if !who.Allows(p) {
		return ErrUsers
	}
	if _, err := l.free(p.ID, now); err != nil && err != ErrFull {
		return err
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

// rematch empieza la revancha si la quieren los dos. Si alguno se ha metido en otra partida, se olvida.
func (l *Lobby) rematch(t *table) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	t.mu.Lock()
	agreed, r := t.m.Agreed(), t.m.Record()
	t.mu.Unlock()
	if !agreed {
		return nil
	}
	for _, p := range r.Players {
		if _, err := l.free(p.ID, now); err != nil {
			t.mu.Lock()
			t.m.Forgive(p.ID)
			wake(t.subs)
			t.mu.Unlock()
			return err
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	n := t.m.Rematch(newID(10), now)
	if err := l.st.SaveGame(n.Record()); err != nil {
		t.m.NoRematch()
		return err
	}
	l.tables[n.ID()] = newTable(n, now)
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

// find devuelve la mesa si esa persona juega en ella o, con `watch`, si puede mirarla. Si ya no está en memoria, la busca en el disco.
// Con l.mu cogido.
func (l *Lobby) find(id string, p match.Player, watch bool) (*table, error) {
	t := l.tables[id]
	if t == nil {
		r, err := l.st.Game(id)
		if errors.Is(err, store.ErrNotFound) || err == nil && r.Phase != match.Over {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		m, err := match.Restore(r, l.now())
		if err != nil {
			return nil, err
		}
		t = newTable(m, l.now())
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.m.Has(p.ID) && !(watch && visible(t.m, p)) {
		return nil, ErrNotFound // no se dice que existe
	}
	l.tables[id] = t // no se carga por la petición de un extraño
	return t, nil
}

func visible(m *match.Match, p match.Player) bool {
	return m.Phase() != match.Waiting && m.Options().Watch.Allows(p)
}

func (l *Lobby) table(id string, p match.Player, watch bool) (*table, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.find(id, p, watch)
}

// Seat es la conexión en directo con una partida, de quien la juega o de quien la mira.
type Seat struct {
	C chan struct{} // hay algo nuevo que ver
	l *Lobby
	t *table
	p match.Player
}

func (l *Lobby) Sit(id string, p match.Player) (*Seat, error) {
	l.mu.Lock()
	t, err := l.find(id, p, true)
	if err != nil {
		l.mu.Unlock()
		return nil, err
	}
	s := &Seat{C: make(chan struct{}, 1), l: l, t: t, p: p}
	t.mu.Lock()
	t.subs[s.C] = true
	if t.m.Has(p.ID) {
		t.m.Connect(p.ID, l.now())
	} else {
		t.eyes++
	}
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
	v := s.t.m.View(s.p.ID, s.l.now())
	v.Eyes = s.t.eyes
	return v, !s.t.dead
}

func (s *Seat) Leave() {
	s.t.mu.Lock()
	defer s.t.mu.Unlock()
	now := s.l.now()
	delete(s.t.subs, s.C)
	s.t.idle = now
	if s.t.m.Has(s.p.ID) {
		s.t.m.Disconnect(s.p.ID, now)
		s.t.m.Forgive(s.p.ID) // quien se va no quiere la revancha
	} else {
		s.t.eyes--
	}
	wake(s.t.subs)
}

func (l *Lobby) Moves(id string, p match.Player) (string, error) {
	t, err := l.table(id, p, true)
	if err != nil {
		return "", err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.m.Moves(), nil
}

// Heard: un jugador da señales de vida.
func (l *Lobby) Heard(id string, p match.Player, hidden bool) error {
	t, err := l.table(id, p, false)
	if err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	now := l.now()
	before := t.m.View(p.ID, now)
	t.m.Heard(p.ID, hidden, now)
	if after := t.m.View(p.ID, now); after.Here != before.Here || after.Run != before.Run {
		wake(t.subs)
	}
	return nil
}

// Do ejecuta una orden. Contesta cuando ya está guardada.
func (l *Lobby) Do(id string, p match.Player, o match.Order) (match.Reply, error) {
	t, err := l.table(id, p, false)
	if err != nil {
		return "", err
	}
	t.mu.Lock()
	now := l.now()
	before := t.m.Record()
	r, save := t.m.Do(p.ID, o, now)
	if save && !t.save(l, before, now) {
		t.mu.Unlock()
		return "", errors.New("no se ha podido guardar")
	}
	if save || r == match.OK {
		wake(t.subs)
	}
	agreed := t.m.Agreed()
	t.mu.Unlock()
	if agreed {
		if err := l.rematch(t); err != nil {
			return "", err
		}
	}
	if save {
		l.changed()
	}
	return r, nil
}

// ── La lista ─────────────────────────────────────────────────────────────

type Row struct {
	ID    string      `json:"id"`
	Phase match.Phase `json:"ph"`
	Rival string      `json:"rival,omitempty"` // o quien la creó, si busca rival
	Guest bool        `json:"guest,omitempty"`
	Color int         `json:"color"` // el que te toca: 0 blancas, 1 negras, -1 al azar
	Min   int         `json:"min"`
	N     int         `json:"n"`
	Turn  bool        `json:"turn,omitempty"`  // te toca
	Here  bool        `json:"here,omitempty"`  // el rival está conectado
	Hold  bool        `json:"hold,omitempty"`  // suspendida
	Code  bool        `json:"code,omitempty"`  // la mía es privada
	Users bool        `json:"users,omitempty"` // solo para usuarios
	Names []string    `json:"names,omitempty"` // las de otros: blancas y negras
	See   bool        `json:"see,omitempty"`   // y si puedes mirarla
	at    time.Time
}

type List struct {
	Mine []Row `json:"mine"`
	Open []Row `json:"open"`
	Live []Row `json:"live"` // las que juegan otros
	Held []Row `json:"held"` // y las que tienen suspendidas
}

// For prepara la lista de alguien.
func (l *Lobby) For(p match.Player) List {
	now := l.now()
	out := List{Mine: []Row{}, Open: []Row{}, Live: []Row{}, Held: []Row{}}
	for _, t := range l.all() {
		t.mu.Lock()
		m := t.m
		if t.dead || m.Phase() == match.Over {
			t.mu.Unlock()
			continue
		}
		o, mine, who := m.Options(), m.Has(p.ID), m.Players()
		row := Row{ID: m.ID(), Phase: m.Phase(), Min: o.Minutes, N: m.Game().Plies(), Hold: m.Suspended(now), Users: o.Play == match.Users, at: m.Created()}
		switch {
		case m.Phase() == match.Waiting:
			row.Rival, row.Guest, row.Code = m.Creator().Name, m.Creator().Guest, mine && o.Code != ""
			row.Color = map[match.Color]int{match.Random: -1, match.WantWhite: 1, match.WantBlack: 0}[o.Color]
			if mine {
				out.Mine = append(out.Mine, row)
			} else if o.Code == "" && m.Absent(0, now) == 0 && o.Play.Allows(p) { // si acaba de cortarse, mejor no ofrecerla
				out.Open = append(out.Open, row)
			}
		case mine:
			me := m.Side(p.ID)
			row.Color, row.Rival, row.Guest = int(me), who[me.Other()].Name, who[me.Other()].Guest
			row.Turn, row.Here = m.Game().WhiteToMove() == (me == match.White), m.Absent(me.Other(), now) == 0
			out.Mine = append(out.Mine, row)
		case o.Code != "": // privada: no es asunto de nadie más
		default:
			row.Names, row.See = []string{who[0].Name, who[1].Name}, visible(m, p)
			if row.Hold {
				out.Held = append(out.Held, row)
			} else {
				out.Live = append(out.Live, row)
			}
		}
		t.mu.Unlock()
	}
	old := func(a, b Row) int { return cmp.Or(a.at.Compare(b.at), strings.Compare(a.ID, b.ID)) }
	recent := func(a, b Row) int { return old(b, a) }
	slices.SortFunc(out.Mine, recent)
	slices.SortFunc(out.Open, old) // quien más lleva esperando, primero
	slices.SortFunc(out.Live, recent)
	slices.SortFunc(out.Held, recent)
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
