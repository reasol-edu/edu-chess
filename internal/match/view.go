package match

import (
	"strings"
	"time"
)

// View es lo que se manda a quien juega. Los nombres de los campos son cortos porque va en cada jugada.
type View struct {
	ID    string    `json:"id"`
	V     int       `json:"v"`
	Phase Phase     `json:"ph"`
	N     int       `json:"n"`           // jugadas hechas
	H     uint32    `json:"h"`           // huella de la lista de jugadas: el navegador lleva la misma cuenta
	Last  string    `json:"m,omitempty"` // "e2e4 e4": la última, en las dos notaciones
	Board string    `json:"b"`
	White bool      `json:"w"` // le toca a las blancas
	Check bool      `json:"k,omitempty"`
	Win   Side      `json:"win"` // 0 blancas, 1 negras, -1 nadie
	Why   string    `json:"why,omitempty"`
	Names [2]string `json:"names"`
	Guest [2]bool   `json:"guest"`
	Here  [2]bool   `json:"here"`
	Min   int       `json:"min"`
	Left  [2]int64  `json:"left"` // ms
	Run   bool      `json:"run"`
	Me    Side      `json:"me"`
	Undo  int       `json:"u"` // 0 nada, 1 lo he pedido, 2 me lo piden, 3 me han dicho que no
	CanU  bool      `json:"cu"`
	Legal string    `json:"l"`               // "e2e3e4 g1f3h3": origen y destinos
	Want  Color     `json:"want"`            // esperando rival: el color que pidió
	Code  string    `json:"code,omitempty"`  // y el código para entrar, si es privada
	Draw  int       `json:"d"`               // tablas: como Undo
	CanD  bool      `json:"cd"`              // puede ofrecerlas
	Again int       `json:"r"`               // revancha: 1 la quiero, 2 la quiere el rival, 3 los dos
	Next  string    `json:"next,omitempty"`  // y la partida en la que se juega
	Hold  bool      `json:"hold,omitempty"`  // suspendida
	Claim bool      `json:"claim,omitempty"` // puede darla por ganada
	Due   int64     `json:"due,omitempty"`   // ms que faltan para poder
	Spent [2]bool   `json:"spent"`           // a quién ya no se le para el reloj
	Eyes  int       `json:"eyes"`            // cuántos miran
}

func (m *Match) View(id string, now time.Time) View {
	me := m.Side(id)
	v := View{ID: m.r.ID, V: m.r.V, Phase: m.r.Phase, N: m.g.Plies(), H: m.hash(), Board: m.g.Board(), White: m.g.WhiteToMove(), Win: m.r.Winner,
		Why: m.r.Reason, Min: m.r.Minutes, Run: m.ticking, Me: me, Want: m.r.Color, Hold: m.Suspended(now), Spent: [2]bool{m.spent(White), m.spent(Black)}}
	if v.N > 0 {
		v.Last = m.g.Last() + " " + Spanish(m.g.LastSAN())
		v.Check = strings.ContainsAny(v.Last, "+#")
	}
	for i, p := range m.r.Players {
		v.Names[i], v.Guest[i], v.Here[i] = p.Name, p.Guest, m.seats[i].up
		v.Left[i] = m.left(Side(i), now).Milliseconds()
	}
	if m.r.Phase == Waiting {
		v.Names[0], v.Guest[0] = m.r.Creator.Name, m.r.Creator.Guest
		if id == m.r.Creator.ID {
			v.Code = m.r.Code
		}
	}
	if me == Nobody {
		return v
	}
	v.Undo, v.Draw = m.asked(m.undo, m.refused, me), m.asked(m.draw, m.noDraw, me)
	v.CanD = v.Draw == 0 && m.r.Phase == Playing && v.N >= 2
	v.Next = m.next
	if m.again[me] {
		v.Again = 1
	}
	if m.again[me.Other()] {
		v.Again |= 2
	}
	v.Claim = m.CanClaim(me, now)
	if v.Hold && !v.Claim && m.r.Cuts.Claim > 0 && m.Absent(me.Other(), now) > 0 {
		v.Due = (m.r.Cuts.Claim - m.Absent(me.Other(), now)).Milliseconds()
	}
	v.CanU = v.Undo == 0 && m.CanUndo(me)
	if m.r.Phase == Playing && m.turn() == me {
		v.Legal = group(m.g.Legal())
	}
	return v
}

// Moves es la lista entera, "e2e4 e4,e7e5 e5", para quien acaba de llegar.
func (m *Match) Moves() string {
	out := make([]string, 0, m.g.Plies())
	for i, san := range m.g.SANs() {
		out = append(out, m.r.Plies[i].UCI+" "+Spanish(san))
	}
	return strings.Join(out, ",")
}

// hash: FNV-1a de 32 bits sobre las jugadas, como en esp32-chess (casilla 0 = a8).
func (m *Match) hash() uint32 {
	h := uint32(2166136261)
	add := func(b byte) { h = (h ^ uint32(b)) * 16777619 }
	for _, p := range m.r.Plies {
		u := p.UCI
		add((8-(u[1]-'0'))*8 + u[0] - 'a')
		add((8-(u[3]-'0'))*8 + u[2] - 'a')
		if len(u) > 4 {
			add(u[4])
		} else {
			add(0)
		}
	}
	return h
}

// Spanish pasa la notación inglesa a la española: Nf3 -> Cf3.
func Spanish(san string) string {
	return strings.NewReplacer("K", "R", "Q", "D", "R", "T", "B", "A", "N", "C").Replace(san)
}

func group(ms []string) string {
	var from []string
	to := map[string]string{}
	for _, u := range ms {
		f, t := u[:2], u[2:4]
		if _, ok := to[f]; !ok {
			from = append(from, f)
		} else if contains(to[f], t) { // las cuatro coronaciones cuentan como una
			continue
		}
		to[f] += t
	}
	for i, f := range from {
		from[i] = f + to[f]
	}
	return strings.Join(from, " ")
}

func contains(list, sq string) bool {
	for i := 0; i+2 <= len(list); i += 2 {
		if list[i:i+2] == sq {
			return true
		}
	}
	return false
}

func (m *Match) asked(k, no mark, me Side) int {
	switch {
	case m.at(k, me):
		return 1
	case m.at(k, me.Other()):
		return 2
	case m.at(no, me):
		return 3
	}
	return 0
}
