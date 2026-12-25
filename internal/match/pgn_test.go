package match

import (
	"strings"
	"testing"

	"github.com/corentings/chess/v2"
)

func TestPGN(t *testing.T) {
	x := sit(t, 5)
	x.m.r.Players[0].Name = `A"na\`
	x.play("e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7 f1e1 b7b5 a4b3 d7d6 c2c3 e8g8 h2h3 c6a5 b3c2 c7c5 d2d4 d8c7")
	x.do("l", "resign", "")
	p := x.m.PGN("Colegio")
	for _, want := range []string{`[White "A\"na\\"]`, `[Result "1-0"]`, `[TimeControl "300"]`, "1. e4 e5 2. Nf3 Nc6 3. Bb5", "5. O-O", "1-0\n"} {
		if !strings.Contains(p, want) {
			t.Fatalf("falta %s en\n%s", want, p)
		}
	}
	for _, l := range strings.Split(p, "\n") {
		if len(l) > 79 {
			t.Fatal("línea larga", l)
		}
	}
	o, err := chess.PGN(strings.NewReader(p))
	if err != nil {
		t.Fatal(err)
	}
	if g := chess.NewGame(o); len(g.Moves()) != 22 || g.Outcome() != chess.WhiteWon {
		t.Fatal("otro programa no la entiende", len(g.Moves()), g.Outcome())
	}
}

func TestClose(t *testing.T) {
	x := sit(t, 0)
	x.play("e2e4")
	x.want("la cierra el administrador", x.m.Close(x.now) && x.m.r.Reason == Closed && x.m.r.Winner == Nobody && !x.m.Close(x.now))
	x.m.Forget("a", "Eliminado")
	x.want("sin nombre", x.m.r.Players[0] == Player{Name: "Eliminado"} && x.m.r.Creator.ID == "" && x.m.Side("a") == Nobody && x.m.Side("") == Nobody)
}
