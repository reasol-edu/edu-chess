package web

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const nameMax = 10 // lo que cabe en la pantalla de esp32-chess (y 23 bytes)

// cleanName deja un nombre corto que se pueda enseñar: sin espacios de más, sin caracteres invisibles ni los que cambian el sentido
// de la escritura.
func cleanName(s string) string {
	var b strings.Builder
	chars, gap := 0, false
	for _, r := range s {
		if unicode.IsSpace(r) {
			gap = b.Len() > 0
			continue
		}
		if r == utf8.RuneError || !unicode.IsGraphic(r) {
			continue
		}
		need := utf8.RuneLen(r)
		n := 1
		if gap {
			need++
			n++
		}
		if chars+n > nameMax || b.Len()+need > 23 {
			break
		}
		if gap {
			b.WriteByte(' ')
			gap = false
		}
		b.WriteRune(r)
		chars += n
	}
	return b.String()
}
