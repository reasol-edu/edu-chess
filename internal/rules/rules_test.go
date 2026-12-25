package rules

import (
	"strings"
	"testing"

	"github.com/corentings/chess/v2"
)

func perft(p *chess.Position, d int) int {
	ms := p.ValidMoves()
	if d == 1 {
		return len(ms)
	}
	n := 0
	for i := range ms {
		n += perft(p.Update(&ms[i]), d-1)
	}
	return n
}

// Posiciones de referencia (chessprogramming.org/Perft_Results): si la biblioteca cambia y falla en algo, se nota aquí.
func TestPerft(t *testing.T) {
	for _, c := range []struct {
		fen  string
		d, n int
	}{
		{"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", 4, 197281},
		{"r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1", 3, 97862},
		{"8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1", 5, 674624},
		{"r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1", 4, 422333},
		{"rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8", 4, 2103487},
		{"r4rk1/1pp1qppp/p1np1n2/2b1p1B1/2B1P1b1/P1NP1N2/1PP1QPPP/R4RK1 w - - 0 10", 3, 89890},
	} {
		t.Run(c.fen, func(t *testing.T) {
			t.Parallel()
			o, err := chess.FEN(c.fen)
			if err != nil {
				t.Fatal(err)
			}
			if n := perft(chess.NewGame(o).Position(), c.d); n != c.n {
				t.Fatalf("%d, y son %d", n, c.n)
			}
		})
	}
}

func play(t *testing.T, moves string) *Game {
	t.Helper()
	g := New()
	for _, m := range strings.Fields(moves) {
		if err := g.Move(m); err != nil {
			t.Fatalf("%s: %v", m, err)
		}
	}
	return g
}

func fen(t *testing.T, s string) *Game {
	t.Helper()
	o, err := chess.FEN(s)
	if err != nil {
		t.Fatal(err)
	}
	return &Game{pos: []*chess.Position{chess.NewGame(o).Position()}}
}

func TestBoard(t *testing.T) {
	g := New()
	if g.Board() != "rnbqkbnrpppppppp"+strings.Repeat(".", 32)+"PPPPPPPPRNBQKBNR" {
		t.Fatal(g.Board())
	}
	if len(g.Legal()) != 20 || !g.WhiteToMove() || g.Status() != Play {
		t.Fatal("posición inicial")
	}
	if g.Move("e2e5") != ErrIllegal || g.Plies() != 0 {
		t.Fatal("acepta una jugada ilegal")
	}
}

func TestEnds(t *testing.T) {
	const dance = " g1f3 g8f6 f3g1 f6g8"
	for _, c := range []struct {
		moves string
		want  Status
	}{
		{"f2f3 e7e5 g2g4 d8h4", Mate},
		{"e2e4 f7f5 d1h5", Check},
		{dance, Play},
		{dance + dance, DrawRepetition},
		{"e2e4" + " g8f6 g1f3 f6g8 f3g1" + " g8f6 g1f3 f6g8 f3g1", DrawRepetition}, // nadie puede comer al paso: ya era la misma
		{"e2e4 a7a6 e4e5 d7d5" + dance + dance, Play},                              // aquí sí se podía: la primera no cuenta
		{"e2e4 a7a6 e4e5 d7d5" + dance + dance + " g1f3", DrawRepetition},          // la de después del caballo sí va por la tercera
		{"e2e4 e7e5 e1e2 e8e7 e2e1 e7e8" + " e1e2 e8e7 e2e1 e7e8", Play},           // con el enroque perdido, tampoco es la primera
	} {
		if s := play(t, c.moves).Status(); s != c.want {
			t.Errorf("%q: %d, y es %d", c.moves, s, c.want)
		}
	}
	for _, c := range []struct {
		fen, move string
		want      Status
	}{
		{"k7/8/1K6/8/8/8/8/2Q5 w - - 0 1", "c1c7", Stalemate},
		{"k7/8/8/8/8/8/1r6/K7 w - - 0 1", "a1b2", DrawMaterial},
		{"k7/8/8/8/8/8/1r6/K6N w - - 0 1", "a1b2", DrawMaterial},
		{"k7/8/8/8/8/8/8/K6R w - - 99 80", "h1h2", Draw50},
		{"k7/8/8/8/8/8/8/K6R w - - 98 80", "h1h2", Play},
	} {
		g := fen(t, c.fen)
		if err := g.Move(c.move); err != nil {
			t.Fatal(err)
		}
		if s := g.Status(); s != c.want {
			t.Errorf("%s: %d, y es %d", c.fen, s, c.want)
		}
		if g.Status().Over() && len(g.Legal()) != 0 {
			t.Errorf("%s: acabada y con jugadas", c.fen)
		}
	}
}

func TestBare(t *testing.T) {
	pad := func(s string) string { return s + strings.Repeat(".", 64-len(s)) }
	for b, want := range map[string]bool{"Kk": true, "KkB": true, "KkN": true, "KkNn": false, "KkBn": false, "KkB.b": true, "KkBb": false, "KkP": false} {
		if bare(pad(b)) != want {
			t.Error(b)
		}
	}
}

func TestPromotionAndUndo(t *testing.T) {
	g := fen(t, "8/P6k/8/8/8/8/8/K7 w - - 0 1")
	if err := g.Move("a7a8"); err != ErrIllegal {
		t.Fatal("corona sin decir en qué")
	}
	if err := g.Move("a7a8n"); err != nil || g.Board()[0] != 'N' || g.Last() != "a7a8n" {
		t.Fatal("coronación", err)
	}
	g.Undo(1)
	if g.Board()[0] != '.' || g.Plies() != 0 || !g.WhiteToMove() {
		t.Fatal("deshacer")
	}
	h := play(t, "e2e4 e7e5 g1f3")
	if h.LastSAN() != "Nf3" {
		t.Fatal(h.LastSAN())
	}
	h.Undo(9)
	if h.Plies() != 0 || h.Last() != "" {
		t.Fatal("deshacer de más")
	}
}
