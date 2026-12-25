package auth

import (
	"strings"
	"testing"
)

func TestPasswords(t *testing.T) {
	h := Hash("contraseña")
	if !Check("contraseña", h) || Check("contrasena", h) || Check("", h) || Check("contraseña", "") || Check("contraseña", "basura") {
		t.Fatal("comprobación")
	}
	if strings.Contains(h, "contrase") || Hash("contraseña") == h {
		t.Fatal("cada una lleva su sal")
	}
	for p, want := range map[string]bool{"1234567": false, "12345678": true, "ñññññññ": false, "ññññññññ": true, strings.Repeat("a", 129): false} {
		if ValidPassword(p) != want {
			t.Error(p)
		}
	}
}

func TestCodes(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		c := Code(6)
		if len(c) != 6 || strings.ContainsAny(c, "ilo01") || seen[c] {
			t.Fatal(c)
		}
		seen[c] = true
	}
	if !ValidPassword(Provisional()) || Token() == Token() {
		t.Fatal()
	}
}
