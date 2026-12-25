// Package rules lleva las reglas de una partida: jugadas legales, posición y final. Envuelve la biblioteca de ajedrez para que
// el resto del programa hable con las mismas casillas y códigos de estado que esp32-chess (casilla 0 = a8, 63 = h1).
package rules

import (
	"errors"
	"strings"

	"github.com/corentings/chess/v2"
)

// Status usa los mismos números que ce::Status del firmware.
type Status int

const (
	Play Status = iota
	Check
	Mate
	Stalemate
	DrawMaterial
	DrawRepetition
	Draw50
)

func (s Status) Over() bool { return s >= Mate }

var ErrIllegal = errors.New("jugada ilegal")

// Game es una partida desde la posición inicial. No se puede usar desde dos sitios a la vez.
type Game struct {
	pos   []*chess.Position // pos[n]: tras n jugadas
	moves []chess.Move
}

func New() *Game { return &Game{pos: []*chess.Position{chess.StartingPosition()}} }

func (g *Game) cur() *chess.Position { return g.pos[len(g.pos)-1] }

func (g *Game) Plies() int        { return len(g.moves) }
func (g *Game) WhiteToMove() bool { return g.cur().Turn() == chess.White }

// Last devuelve la última jugada en notación larga (e7e8q), o "" si no hay.
func (g *Game) Last() string {
	if len(g.moves) == 0 {
		return ""
	}
	return g.moves[len(g.moves)-1].String()
}

func (g *Game) san(i int) string { return chess.AlgebraicNotation{}.Encode(g.pos[i], &g.moves[i]) }

// LastSAN devuelve la última jugada en notación algebraica inglesa.
func (g *Game) LastSAN() string {
	if len(g.moves) == 0 {
		return ""
	}
	return g.san(len(g.moves) - 1)
}

// SANs devuelve todas las jugadas en notación algebraica inglesa.
func (g *Game) SANs() []string {
	out := make([]string, len(g.moves))
	for i := range out {
		out[i] = g.san(i)
	}
	return out
}

// Legal devuelve las jugadas legales en notación larga; ninguna si la partida ha acabado.
func (g *Game) Legal() []string {
	if g.Status().Over() {
		return nil
	}
	ms := g.cur().ValidMoves()
	out := make([]string, len(ms))
	for i := range ms {
		out[i] = ms[i].String()
	}
	return out
}

// Move juega una jugada en notación larga.
func (g *Game) Move(uci string) error {
	if g.Status().Over() {
		return ErrIllegal
	}
	ms := g.cur().ValidMoves()
	for i := range ms {
		if ms[i].String() == uci {
			g.pos = append(g.pos, g.cur().Update(&ms[i]))
			g.moves = append(g.moves, ms[i])
			return nil
		}
	}
	return ErrIllegal
}

// Undo deshace n medias jugadas (o las que haya).
func (g *Game) Undo(n int) {
	n = min(max(n, 0), len(g.moves))
	g.moves = g.moves[:len(g.moves)-n]
	g.pos = g.pos[:len(g.pos)-n]
}

// Board devuelve las 64 casillas desde a8: mayúsculas blancas, minúsculas negras, '.' vacía.
func (g *Game) Board() string {
	var b [64]byte
	for i := range b {
		b[i] = '.'
	}
	for sq, p := range g.cur().Board().SquareMap() {
		c := "?kqrbnp"[p.Type()]
		if p.Color() == chess.White {
			c -= 'a' - 'A'
		}
		b[(7-int(sq.Rank()))*8+int(sq.File())] = c
	}
	return string(b[:])
}

// Status dice cómo está la partida. Como en la pantalla, la triple repetición y las 50 jugadas acaban en tablas sin pedirlo.
func (g *Game) Status() Status {
	p := g.cur()
	check := len(g.moves) > 0 && g.moves[len(g.moves)-1].HasTag(chess.Check)
	if len(p.ValidMoves()) == 0 {
		if check {
			return Mate
		}
		return Stalemate
	}
	switch {
	case bare(g.Board()):
		return DrawMaterial
	case p.HalfMoveClock() >= 100:
		return Draw50
	case g.repeated() >= 3:
		return DrawRepetition
	case check:
		return Check
	}
	return Play
}

func (g *Game) repeated() int {
	n, last, now := 0, len(g.pos)-1, same(g.cur())
	for i := last; i >= 0 && i >= last-g.cur().HalfMoveClock(); i -= 2 {
		if same(g.pos[i]) == now {
			n++
		}
	}
	return n
}

// same: dos posiciones son la misma si coinciden piezas, turno, enroques y captura al paso posible (el FEN sin sus dos contadores).
// La huella de la biblioteca no vale: cambia con los contadores.
func same(p *chess.Position) string {
	f := strings.Fields(p.XFENString())
	return strings.Join(f[:4], " ")
}

// bare: nadie puede dar mate ni queriendo (rey solo contra rey, contra rey y alfil o contra rey y caballo; o solo alfiles del mismo color).
func bare(b string) bool {
	if strings.ContainsAny(b, "PpRrQq") {
		return false
	}
	knights, bishops, light := 0, 0, 0
	for i, c := range b {
		switch c {
		case 'N', 'n':
			knights++
		case 'B', 'b':
			bishops++
			light += (i/8 + i) % 2
		}
	}
	if knights > 0 {
		return knights == 1 && bishops == 0
	}
	return light == 0 || light == bishops
}
