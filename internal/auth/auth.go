// Package auth guarda y comprueba contraseñas, y genera claves.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	memory  = 19 * 1024 // KiB; con dos pasadas, lo que recomienda OWASP para Argon2id
	passes  = 2
	keySize = 32

	MinPassword = 8
	maxPassword = 128 // bytes
)

// Cada comprobación ocupa 19 MB: que una avalancha de intentos no se coma la memoria.
var turn = make(chan struct{}, 4)

func derive(pass string, salt []byte, mem, passes uint32) []byte {
	turn <- struct{}{}
	defer func() { <-turn }()
	return argon2.IDKey([]byte(pass), salt, passes, mem, 1, keySize)
}

// ValidPassword: ni corta ni descomunal.
func ValidPassword(p string) bool {
	return utf8.ValidString(p) && utf8.RuneCountInString(p) >= MinPassword && len(p) <= maxPassword
}

// Hash prepara una contraseña para guardarla. El texto lleva los parámetros, así que se podrán endurecer más adelante.
func Hash(pass string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	b := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=1$%s$%s", argon2.Version, memory, passes, b.EncodeToString(salt), b.EncodeToString(derive(pass, salt, memory, passes)))
}

var decoy = Hash(Token())

// Check dice si la contraseña es la guardada. Con hash vacío (no existe ese usuario) tarda lo mismo, para no delatarlo.
func Check(pass, hash string) bool {
	known := hash != ""
	if !known {
		hash = decoy
	}
	var v int
	var m, t uint32
	parts := strings.Split(hash, "$")
	if len(pass) > maxPassword || len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	if _, err := fmt.Sscanf(parts[2]+" "+parts[3], "v=%d m=%d,t=%d,p=1", &v, &m, &t); err != nil || v != argon2.Version {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err1 != nil || err2 != nil {
		return false
	}
	return subtle.ConstantTimeCompare(derive(pass, salt, m, t), want) == 1 && known
}

// Token: una clave imposible de adivinar.
func Token() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Code: letras y cifras al azar, sin las que se confunden al leerlas.
func Code(n int) string {
	const abc = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 0, n)
	for r := make([]byte, 1); len(b) < n; {
		rand.Read(r)
		if int(r[0]) < 256/len(abc)*len(abc) {
			b = append(b, abc[int(r[0])%len(abc)])
		}
	}
	return string(b)
}

// Provisional: una contraseña para dar en mano, fácil de copiar.
func Provisional() string { return Code(4) + "-" + Code(4) }
