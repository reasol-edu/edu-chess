// Package match lleva una partida entre dos personas: turnos, reloj, cortes, deshacer y final. Lógica pura: sin red, sin disco y sin
// reloj propio (quien llama dice la hora). No se puede usar desde dos sitios a la vez; de eso se ocupa el paquete lobby.
package match

import (
	"slices"
	"time"

	"github.com/reasol-edu/edu-chess/internal/rules"
)

const (
	Mute       = 6 * time.Second  // sin señales durante este tiempo, se para el reloj y se devuelve lo contado
	MuteHidden = 70 * time.Second // con la pestaña oculta, el navegador solo deja dar señales una vez por minuto
	Blink      = 2 * time.Second  // reconectar en este tiempo no se considera un corte
	Away       = 60 * time.Second // quien creó una partida y se va este tiempo, la retira
)

// Cuts son las reglas de los cortes. Cada partida se queda con las que había al crearla.
type Cuts struct {
	Grace time.Duration // con este tiempo fuera, la partida queda suspendida
	Claim time.Duration // y con este, el otro puede darla por ganada o anularla; 0: nunca
	Void  time.Duration // si no está ninguno durante este tiempo, se anula; 0: nunca
	Limit int           // a partir de este corte, su reloj ya no se para; 0: se para siempre
}

const day = 24 * time.Hour

var DefaultCuts = Cuts{Grace: time.Minute, Claim: 7 * day, Void: 30 * day, Limit: 3}

func (c Cuts) Valid() bool {
	return c.Grace >= 15*time.Second && c.Grace <= 10*time.Minute && (c.Claim == 0 || c.Claim >= day && c.Claim <= 90*day) &&
		(c.Void == 0 || c.Void >= day && c.Void <= 365*day) && c.Limit >= 0 && c.Limit <= 20
}

// Who dice a quién se le permite algo.
type Who int

const (
	NoOne Who = iota
	Users
	Everyone
)

func (w Who) Allows(p Player) bool { return w == Everyone || w == Users && p.ID != "" && !p.Guest }

type Options struct {
	Color   Color
	Minutes int
	Watch   Who    // quién puede mirar
	Play    Who    // quién puede unirse: Users o Everyone
	Code    string // con código no sale en la lista: solo entra quien lo tenga
	Cuts    Cuts
}

func (o Options) Valid() bool {
	return o.Color >= Random && o.Color <= WantBlack && slices.Contains(Minutes, o.Minutes) && o.Watch >= NoOne && o.Watch <= Everyone &&
		(o.Play == Users || o.Play == Everyone) && o.Cuts.Valid()
}

type Side int

const (
	White Side = iota
	Black
	Nobody Side = -1
)

func (s Side) Other() Side { return 1 - s }

type Phase int

const (
	Waiting Phase = iota // busca rival
	Playing
	Over
)

type Color int

const (
	Random Color = iota
	WantWhite
	WantBlack
)

// Cómo acabó
const (
	ByMate       = "mate"
	ByResign     = "resign"
	ByTime       = "time"
	ByStalemate  = "stalemate"
	ByMaterial   = "material"
	ByRepetition = "repetition"
	By50         = "fifty"
	ByAgreement  = "agreed"
	ByAbsence    = "absence"
	Cancelled    = "cancelled" // sin resultado
	Abandoned    = "abandoned" // no ha vuelto nadie; sin resultado
	Closed       = "closed"    // la ha cerrado el administrador; sin resultado
)

type Reply string

const (
	OK       Reply = "ok"
	Repeated Reply = "repeated" // ya estaba hecho: para quien lo manda es un sí
	Stale    Reply = "stale"    // hablaba de otra posición
	NotNow   Reply = "not_now"
	Illegal  Reply = "illegal"
)

func (r Reply) Done() bool { return r == OK || r == Repeated }

type Player struct {
	ID, Name string
	Guest    bool
}

// Minutes son los relojes que se pueden elegir, los mismos que en la pantalla. 0: sin reloj.
var Minutes = []int{0, 3, 5, 10, 15}

type Ply struct {
	UCI  string
	Left time.Duration // lo que le quedaba a quien la jugó
}

// Record es todo lo que hay que guardar para seguir la partida otro día.
type Record struct {
	ID      string
	Phase   Phase
	Creator Player
	Options
	Players                 [2]Player
	Winner                  Side
	Reason                  string
	V                       int
	Left                    [2]time.Duration
	Plies                   []Ply
	Gone                    [2]time.Time // desde cuándo falta cada uno; cero: estaba
	Lost                    [2]int       // cortes de cada uno
	Created, Started, Ended time.Time
}

type seat struct {
	conns         int
	heard, closed time.Time // última señal; cuándo se cerró su última conexión
	hidden        bool
	up            bool
	since         time.Time // desde cuándo está o falta
}

type mark struct { // algo dicho en una posición concreta
	side Side
	v    int
}

type Match struct {
	r             Record
	g             *rules.Game
	ticking       bool
	since         time.Time // desde cuándo corre el reloj
	seats         [2]seat
	undo, refused mark
	draw, noDraw  mark
	again         [2]bool // quieren la revancha
	next          string  // la partida de la revancha
}

func New(id string, creator Player, o Options, now time.Time) *Match {
	full := time.Duration(o.Minutes) * time.Minute
	return &Match{r: Record{ID: id, Creator: creator, Options: o, Left: [2]time.Duration{full, full}, Winner: Nobody, Created: now}, g: rules.New()}
}

// Rematch prepara la revancha: las mismas condiciones con los colores cambiados.
func (m *Match) Rematch(id string, now time.Time) *Match {
	n := New(id, m.r.Creator, m.r.Options, now)
	n.r.Phase, n.r.Started, n.r.V = Playing, now, 1
	n.r.Players = [2]Player{m.r.Players[1], m.r.Players[0]}
	for i := range n.seats { // un momento para que la abran los dos
		n.seats[i] = seat{up: true, since: now, closed: now}
	}
	m.next = id
	return n
}

// Restore recupera una partida guardada. Nadie está conectado todavía, así que el reloj está parado. A quien estaba cuando se guardó
// se le cuenta la ausencia desde ahora: no es culpa suya que el servidor se haya cerrado.
func Restore(r Record, now time.Time) (*Match, error) {
	m := &Match{}
	for i := range m.seats {
		m.seats[i].since = r.Gone[i]
		if r.Gone[i].IsZero() {
			m.seats[i].since = now
		}
	}
	return m, m.load(r)
}

func (m *Match) load(r Record) error {
	g := rules.New()
	for _, p := range r.Plies {
		if err := g.Move(p.UCI); err != nil {
			return err
		}
	}
	m.r, m.g = r, g
	m.r.Plies = slices.Clone(r.Plies)
	m.forget()
	return nil
}

func (m *Match) forget() { m.undo, m.refused, m.draw, m.noDraw = mark{}, mark{}, mark{}, mark{} }

// Rollback vuelve a lo guardado cuando no se ha podido guardar lo último, sin perder quién está conectado.
func (m *Match) Rollback(r Record, now time.Time) error {
	m.ticking = false
	err := m.load(r)
	m.run(now)
	return err
}

func (m *Match) Record() Record {
	r := m.r
	r.Plies = slices.Clone(r.Plies)
	for i, s := range m.seats {
		r.Gone[i] = time.Time{}
		if !s.up {
			r.Gone[i] = s.since
		}
	}
	return r
}

func (m *Match) ID() string         { return m.r.ID }
func (m *Match) Phase() Phase       { return m.r.Phase }
func (m *Match) Creator() Player    { return m.r.Creator }
func (m *Match) Ended() time.Time   { return m.r.Ended }
func (m *Match) Options() Options   { return m.r.Options }
func (m *Match) Next() string       { return m.next }
func (m *Match) NoRematch()         { m.next = "" }
func (m *Match) Players() [2]Player { return m.r.Players }
func (m *Match) Created() time.Time { return m.r.Created }
func (m *Match) Game() *rules.Game  { return m.g }

// Side dice con qué color juega alguien, o Nobody si no juega.
func (m *Match) Side(id string) Side {
	if m.r.Phase == Waiting || id == "" {
		return Nobody
	}
	for i, p := range m.r.Players {
		if p.ID == id {
			return Side(i)
		}
	}
	return Nobody
}

// Has: es suya, juegue ya o esté esperando rival.
func (m *Match) Has(id string) bool {
	return id != "" && (m.r.Phase == Waiting && m.r.Creator.ID == id || m.Side(id) != Nobody)
}

// Join sienta al rival y empieza. `coin` decide el color si es al azar.
func (m *Match) Join(p Player, coin bool, now time.Time) Reply {
	if m.r.Phase != Waiting || p.ID == m.r.Creator.ID || !m.r.Play.Allows(p) {
		return NotNow
	}
	white := m.r.Color == WantWhite || m.r.Color == Random && coin
	// Quien esperaba lo hacía en el sitio 0
	if white {
		m.r.Players = [2]Player{m.r.Creator, p}
	} else {
		m.r.Players = [2]Player{p, m.r.Creator}
		m.seats[0], m.seats[1] = m.seats[1], m.seats[0]
	}
	mine := White
	if white {
		mine = Black
	}
	other := &m.seats[mine]
	other.up, other.since, other.closed = true, now, now // se le da un momento para abrir la partida
	m.r.Phase = Playing
	m.r.Started = now
	m.r.V++
	return OK
}

// ── Presencia ────────────────────────────────────────────────────────────

func (m *Match) seatOf(id string) *seat {
	if m.r.Phase == Waiting {
		if id == m.r.Creator.ID {
			return &m.seats[0]
		}
		return nil
	}
	if s := m.Side(id); s != Nobody {
		return &m.seats[s]
	}
	return nil
}

// Connect y Disconnect: se abre o se cierra una conexión en directo (puede haber varias pestañas).
func (m *Match) Connect(id string, now time.Time) {
	if s := m.seatOf(id); s != nil {
		s.conns++
		s.heard = now
		s.hidden = false
		if !s.up {
			s.up, s.since = true, now
		}
		m.run(now)
	}
}

func (m *Match) Disconnect(id string, now time.Time) {
	if s := m.seatOf(id); s != nil && s.conns > 0 {
		if s.conns--; s.conns == 0 {
			s.closed = now
		}
	}
}

// Heard: ha dado señales de vida.
func (m *Match) Heard(id string, hidden bool, now time.Time) {
	if s := m.seatOf(id); s != nil {
		s.heard, s.hidden = now, hidden
		if s.conns > 0 && !s.up {
			s.up, s.since = true, now
		}
		m.run(now)
	}
}

func (s *seat) lostAt(now time.Time) (time.Time, bool) {
	limit := Mute
	if s.hidden {
		limit = MuteHidden
	}
	switch {
	case s.conns == 0:
		return s.closed, now.Sub(s.closed) >= Blink
	default:
		return s.heard, now.Sub(s.heard) >= limit
	}
}

// stayed: cuando el otro se fue en `at`, este seguía ahí. Si se van los dos a la vez, será cosa de la red y no se le apunta a nadie.
func (s *seat) stayed(closed bool, at time.Time) bool {
	return s.up && s.conns > 0 && (closed || s.hidden || s.heard.Sub(at) >= 2*time.Second)
}

// Absent dice cuánto lleva fuera un jugador (0: está).
func (m *Match) Absent(s Side, now time.Time) time.Duration {
	if m.seats[s].up {
		return 0
	}
	return max(now.Sub(m.seats[s].since), 1) // 0 es que está
}

// Suspended: se juega, pero falta alguien desde hace rato.
func (m *Match) Suspended(now time.Time) bool {
	return m.r.Phase == Playing && (m.Absent(White, now) >= m.r.Cuts.Grace || m.Absent(Black, now) >= m.r.Cuts.Grace)
}

// CanClaim: su rival lleva tanto sin venir que puede darla por ganada o anularla.
func (m *Match) CanClaim(s Side, now time.Time) bool {
	return m.r.Phase == Playing && m.r.Cuts.Claim > 0 && m.Absent(s, now) == 0 && m.Absent(s.Other(), now) >= m.r.Cuts.Claim
}

// Withdrawn: buscaba rival y quien la creó se ha ido.
func (m *Match) Withdrawn(now time.Time) bool {
	return m.r.Phase == Waiting && m.Absent(0, now) >= Away
}

// ── Reloj ────────────────────────────────────────────────────────────────

func (m *Match) turn() Side {
	if m.g.WhiteToMove() {
		return White
	}
	return Black
}

// run pone el reloj en marcha si toca: empieza a contar con la primera jugada y solo mientras están los dos.
func (m *Match) run(now time.Time) {
	if !m.ticking && m.runs() {
		m.ticking, m.since = true, now
	}
}

func (m *Match) runs() bool {
	if m.r.Phase != Playing || m.r.Minutes == 0 || m.g.Plies() == 0 {
		return false
	}
	t := m.turn()
	return m.seats[t.Other()].up && (m.seats[t].up || m.spent(t))
}

// spent: se ha cortado tantas veces que su reloj ya no se para.
func (m *Match) spent(s Side) bool { return m.r.Cuts.Limit > 0 && m.r.Lost[s] >= m.r.Cuts.Limit }

func (m *Match) stop(at time.Time) {
	if m.ticking {
		if d := at.Sub(m.since); d > 0 {
			m.r.Left[m.turn()] -= d
		}
		m.ticking = false
	}
}

func (m *Match) left(s Side, now time.Time) time.Duration {
	l := m.r.Left[s]
	if m.ticking && s == m.turn() {
		l -= now.Sub(m.since)
	}
	return max(l, 0)
}

// Tick hay que llamarlo a menudo. Dice si ha cambiado algo que se vea, y si además hay que guardarlo.
func (m *Match) Tick(now time.Time) (changed, save bool) {
	for i := range m.seats {
		s := &m.seats[i]
		if !s.up {
			continue
		}
		if at, lost := s.lostAt(now); lost {
			s.up, s.since = false, at
			changed, save = true, m.r.Phase == Playing
			if save && m.seats[1-i].stayed(s.conns == 0, at) {
				m.r.Lost[i]++
			}
			if !m.runs() {
				m.stop(at) // el tiempo desde su última señal no cuenta
			}
		}
	}
	if m.r.Phase == Playing && m.r.Cuts.Void > 0 && m.Absent(White, now) >= m.r.Cuts.Void && m.Absent(Black, now) >= m.r.Cuts.Void {
		m.finish(Nobody, Abandoned, now)
		return true, true
	}
	if m.ticking {
		t := m.turn()
		zero := m.since.Add(m.r.Left[t])
		// A cero, solo pierde si después se sabe que sigue ahí: puede ser que se le haya cortado
		if s := &m.seats[t]; !now.Before(zero) && (!s.up || s.hidden || !s.heard.Before(zero)) {
			m.stop(zero)
			m.finish(t.Other(), ByTime, now)
			return true, true
		}
	}
	return changed, save
}

func (m *Match) finish(winner Side, why string, now time.Time) {
	m.stop(now)
	m.r.Phase, m.r.Winner, m.r.Reason, m.r.Ended = Over, winner, why, now
	m.forget()
}

// Close la cierra sin resultado. false si no se estaba jugando.
func (m *Match) Close(now time.Time) bool {
	if m.r.Phase != Playing {
		return false
	}
	m.finish(Nobody, Closed, now)
	return true
}

// Forget quita a alguien de la partida, dejando otro nombre en su sitio.
func (m *Match) Forget(id, name string) {
	for _, p := range []*Player{&m.r.Creator, &m.r.Players[0], &m.r.Players[1]} {
		if p.ID == id && id != "" {
			*p = Player{Name: name}
		}
	}
}

// ── Órdenes ──────────────────────────────────────────────────────────────

type Order struct {
	Do   string `json:"do"`
	V    int    `json:"v"` // la posición de la que habla
	Move string `json:"m"`
}

// Do ejecuta una orden de un jugador. Repetirla no hace daño: si ya estaba hecha, contesta Repeated.
func (m *Match) Do(id string, o Order, now time.Time) (r Reply, save bool) {
	side := m.Side(id)
	if side == Nobody {
		return NotNow, false
	}
	m.Heard(id, false, now)
	was := m.r.Phase
	if _, save = m.Tick(now); was != m.r.Phase { // se le ha acabado el tiempo justo antes
		return NotNow, true
	}
	r, s := m.order(side, o, now)
	return r, s || save
}

func (m *Match) order(side Side, o Order, now time.Time) (Reply, bool) {
	switch o.Do {
	case "move":
		return m.move(side, o, now)
	case "resign":
		if m.r.Phase == Over {
			if m.r.Reason == ByResign && m.r.Winner == side.Other() || m.r.Reason == Cancelled {
				return Repeated, false
			}
			return NotNow, false
		}
		if m.g.Plies() == 0 { // no ha llegado a empezar
			m.finish(Nobody, Cancelled, now)
		} else {
			m.finish(side.Other(), ByResign, now)
		}
		return OK, true
	case "undo", "yes", "no":
		return m.undoOrder(side, o, now)
	case "draw", "drawyes", "drawno":
		return m.drawOrder(side, o, now)
	case "claim", "void":
		if !m.CanClaim(side, now) {
			return NotNow, false
		}
		if o.Do == "claim" {
			m.finish(side, ByAbsence, now)
		} else {
			m.finish(Nobody, Cancelled, now)
		}
		return OK, true
	case "again":
		if m.r.Phase != Over {
			return NotNow, false
		}
		if m.again[side] || m.next != "" {
			return Repeated, false
		}
		m.again[side] = true
		return OK, false
	}
	return NotNow, false
}

// Agreed: los dos quieren la revancha y aún no ha empezado.
func (m *Match) Agreed() bool { return m.next == "" && m.again[0] && m.again[1] }

// Forgive olvida que alguien quería la revancha.
func (m *Match) Forgive(id string) {
	if s := m.Side(id); s != Nobody && m.next == "" {
		m.again[s] = false
	}
}

func (m *Match) drawOrder(side Side, o Order, now time.Time) (Reply, bool) {
	if o.V != m.r.V {
		return Stale, false
	}
	other := side.Other()
	asked := m.at(m.draw, other)
	if m.r.Phase != Playing || m.g.Plies() < 2 {
		return NotNow, false
	}
	switch o.Do {
	case "draw":
		if m.at(m.draw, side) {
			return Repeated, false
		}
		if m.at(m.noDraw, side) {
			return NotNow, false
		}
		if !asked {
			m.draw = mark{side, m.r.V}
			return OK, false
		}
	case "drawno":
		if !asked {
			return NotNow, false
		}
		m.noDraw, m.draw = m.draw, mark{}
		return OK, false
	default:
		if !asked {
			return NotNow, false
		}
	}
	m.finish(Nobody, ByAgreement, now)
	return OK, true
}

func (m *Match) move(side Side, o Order, now time.Time) (Reply, bool) {
	if o.V == m.r.V-1 && m.turn() != side && m.g.Last() == o.Move && o.Move != "" {
		return Repeated, false
	}
	if o.V != m.r.V {
		return Stale, false
	}
	if m.r.Phase != Playing || m.turn() != side {
		return NotNow, false
	}
	left := m.left(side, now)
	if m.g.Move(o.Move) != nil {
		return Illegal, false
	}
	m.r.Left[side] = left
	m.ticking = false
	m.r.Plies = append(m.r.Plies, Ply{o.Move, left})
	m.r.V++
	m.forget()
	switch m.g.Status() {
	case rules.Mate:
		m.finish(side, ByMate, now)
	case rules.Stalemate:
		m.finish(Nobody, ByStalemate, now)
	case rules.DrawMaterial:
		m.finish(Nobody, ByMaterial, now)
	case rules.DrawRepetition:
		m.finish(Nobody, ByRepetition, now)
	case rules.Draw50:
		m.finish(Nobody, By50, now)
	}
	m.run(now)
	return OK, true
}

func (m *Match) at(k mark, s Side) bool { return k.v == m.r.V && k.v > 0 && k.side == s }

// CanUndo: ha jugado algo que retirar.
func (m *Match) CanUndo(s Side) bool {
	return m.r.Phase == Playing && m.g.Plies() >= m.undoPlies(s)
}

func (m *Match) undoPlies(s Side) int { // para que le vuelva a tocar
	if m.turn() == s {
		return 2
	}
	return 1
}

func (m *Match) undoOrder(side Side, o Order, now time.Time) (Reply, bool) {
	if o.V != m.r.V {
		return Stale, false
	}
	if m.r.Phase != Playing {
		return NotNow, false
	}
	other := side.Other()
	asker := side // quién recupera el turno
	switch o.Do {
	case "undo":
		if m.at(m.undo, side) {
			return Repeated, false
		}
		if !m.CanUndo(side) || m.at(m.refused, side) {
			return NotNow, false
		}
		if !m.at(m.undo, other) {
			m.undo = mark{side, m.r.V}
			return OK, false
		}
		asker = other // los dos lo han pedido a la vez: están de acuerdo
	case "no":
		if !m.at(m.undo, other) {
			return NotNow, false
		}
		m.refused, m.undo = m.undo, mark{}
		return OK, false
	default:
		if !m.at(m.undo, other) {
			return NotNow, false
		}
		asker = other
	}
	m.stop(now)
	n := m.undoPlies(asker)
	m.g.Undo(n)
	m.r.Plies = m.r.Plies[:len(m.r.Plies)-n]
	m.r.V++
	m.forget()
	m.run(now)
	return OK, true
}
