package match

import (
	"fmt"
	"strings"
)

// PGN es la partida en el formato que entienden los demás programas de ajedrez (con la notación inglesa, como manda el formato).
func (m *Match) PGN(event string) string {
	result := "*"
	if m.r.Phase == Over {
		switch {
		case m.r.Winner == White:
			result = "1-0"
		case m.r.Winner == Black:
			result = "0-1"
		case m.r.Reason != Cancelled && m.r.Reason != Abandoned && m.r.Reason != Closed:
			result = "1/2-1/2"
		}
	}
	end := map[string]string{ByTime: "time forfeit", ByAbsence: "abandoned", Abandoned: "abandoned", Cancelled: "unterminated", Closed: "unterminated"}[m.r.Reason]
	if end == "" {
		end = "normal"
	}
	control := "-"
	if m.r.Minutes > 0 {
		control = fmt.Sprint(m.r.Minutes * 60)
	}
	var b strings.Builder
	tag := func(k, v string) {
		fmt.Fprintf(&b, "[%s \"%s\"]\n", k, strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v))
	}
	tag("Event", event)
	tag("Site", "?")
	tag("Date", m.r.Started.Format("2006.01.02"))
	tag("Round", "-")
	tag("White", m.r.Players[White].Name)
	tag("Black", m.r.Players[Black].Name)
	tag("Result", result)
	tag("TimeControl", control)
	tag("Termination", end)
	b.WriteByte('\n')
	line := 0
	word := func(w string) { // las líneas, de menos de 80
		if line > 0 && line+1+len(w) > 79 {
			b.WriteByte('\n')
			line = 0
		}
		if line > 0 {
			b.WriteByte(' ')
			line++
		}
		b.WriteString(w)
		line += len(w)
	}
	for i, san := range m.g.SANs() {
		if i%2 == 0 {
			word(fmt.Sprintf("%d.", i/2+1))
		}
		word(san)
	}
	word(result)
	b.WriteByte('\n')
	return b.String()
}
