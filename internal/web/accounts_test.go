package web

import (
	"context"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/reasol-edu/edu-chess/internal/auth"
	"github.com/reasol-edu/edu-chess/internal/lobby"
	"github.com/reasol-edu/edu-chess/internal/match"
	"github.com/reasol-edu/edu-chess/internal/store"
)

var jefa = auth.Hash("contraseña1")

func (p *browser) login(login, pass string) *browser {
	p.t.Helper()
	p.want(200, "POST", "session", fmt.Sprintf(`{"login":%q,"password":%q}`, login, pass))
	return p
}

func anything(any) bool { return true }

func TestSetup(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	l, _ := lobby.New(st, time.Now)
	s, err := New(context.Background(), l, st, fstest.MapFS{"index.html": {}}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	h := httptest.NewServer(s.Handler())
	defer h.Close()
	jar, _ := cookiejar.New(nil)
	p := &browser{t, &http.Client{Jar: jar}, h.URL}
	if d := p.want(200, "GET", "me", ""); d["setup"] != true {
		t.Fatal(d)
	}
	p.want(403, "POST", "guest", `{"name":"Ana"}`)
	body := `{"code":%q,"login":"marta","name":"Marta","password":%q,"guests":true}`
	p.want(403, "POST", "setup", fmt.Sprintf(body, "mal", "contraseña1"))
	if d := p.want(400, "POST", "setup", fmt.Sprintf(body, s.SetupCode(), "corta")); d["error"] != "password" {
		t.Fatal(d)
	}
	code := s.SetupCode()
	p.want(200, "POST", "setup", fmt.Sprintf(body, strings.ToUpper(code), "contraseña1"))
	if d := p.want(200, "GET", "me", ""); d["setup"] != false || d["admin"] != true || d["name"] != "Marta" || d["guests"] != true {
		t.Fatal(d)
	}
	p.want(409, "POST", "setup", fmt.Sprintf(body, code, "contraseña1"))
	if s, _ := New(context.Background(), l, st, fstest.MapFS{}, "", nil); s.SetupCode() != "" {
		t.Fatal("vuelve a pedirlo al reiniciar")
	}
}

func TestLogin(t *testing.T) {
	_, enter := start(t)
	p := enter("")
	for range 7 {
		p.want(403, "POST", "session", `{"login":"jefa","password":"adivina"}`)
	}
	p.login("JEFA", "contraseña1") // acertar pone la cuenta a cero
	for range 8 {
		enter("").want(403, "POST", "session", `{"login":"Jefa","password":"adivina"}`)
	}
	enter("").want(429, "POST", "session", `{"login":"jefa","password":"contraseña1"}`)
	p.want(200, "DELETE", "session", "")
	p.want(401, "GET", "me/games", "")
}

// Cada puerta de administración, llamada directamente por quien no debe
func TestAdminIsClosedToOthers(t *testing.T) {
	_, enter := start(t)
	m := enter("").login("jefa", "contraseña1")
	pass := m.want(201, "POST", "admin/users", `{"users":[{"login":"leo"}]}`)["users"].([]any)[0].(map[string]any)["password"].(string)
	leo := enter("").login("leo", pass)
	leo.want(200, "POST", "me/password", fmt.Sprintf(`{"old":%q,"new":"otra-clave"}`, pass))
	doors := [][2]string{{"GET", ""}, {"PUT", "/settings"}, {"POST", "/users"}, {"PUT", "/users/1"}, {"DELETE", "/users/1"}, {"POST", "/users/1/password"}, {"POST", "/users/1/logout"},
		{"DELETE", "/guests"}, {"DELETE", "/games/x"}, {"GET", "/backup"}}
	for _, d := range doors {
		enter("").want(401, d[0], "admin"+d[1], "{}")
		enter("Ana").want(403, d[0], "admin"+d[1], "{}")
		leo.want(403, d[0], "admin"+d[1], "{}")
	}
}

func TestUserLife(t *testing.T) {
	_, enter := start(t)
	m := enter("").login("jefa", "contraseña1")
	class := m.want(201, "POST", "admin/users", `{"users":[{"login":"leo","name":"Leo"},{"login":"eva.garcía"},{"login":"nora","password":"la-que-sea"}]}`)["users"].([]any)
	pass := class[0].(map[string]any)["password"].(string)
	if class[2].(map[string]any)["password"] != nil {
		t.Fatal("no hay que devolver la que ya se sabe")
	}
	if d := m.want(409, "POST", "admin/users", `{"users":[{"login":"nuevo"},{"login":"Leo"}]}`); d["login"] != "Leo" {
		t.Fatal(d)
	}
	if d := m.want(400, "POST", "admin/users", `{"users":[{"login":"nuevo"},{"login":"a b"}]}`); d["error"] != "login" || d["row"] != 1.0 {
		t.Fatal(d)
	}
	m.want(201, "POST", "admin/users", `{"users":[{"login":"nuevo"}]}`)

	leo := enter("").login("leo", pass)
	if d := leo.want(200, "GET", "me", ""); d["change"] != true {
		t.Fatal(d)
	}
	if d := leo.want(403, "POST", "games", `{"color":0,"minutes":0}`); d["error"] != "change" {
		t.Fatal(d)
	}
	leo.want(403, "POST", "me/password", `{"old":"no es","new":"otra-clave"}`)
	leo.want(400, "POST", "me/password", fmt.Sprintf(`{"old":%q,"new":"corta"}`, pass))
	leo.want(200, "POST", "me/password", fmt.Sprintf(`{"old":%q,"new":"otra-clave"}`, pass))
	id := leo.want(201, "POST", "games", `{"color":1,"minutes":0,"users":true}`)["id"].(string)
	ana := enter("Ana")
	if d := ana.want(403, "POST", "games/"+id+"/join", ""); d["error"] != "users" {
		t.Fatal(d)
	}
	m.want(200, "POST", "games/"+id+"/join", "")
	leo.want(200, "POST", "games/"+id+"/cmd", `{"do":"move","v":1,"m":"e2e4"}`)
	leo.want(200, "POST", "games/"+id+"/cmd", `{"do":"resign"}`)
	h := leo.want(200, "GET", "me/games", "")["games"].([]any)
	if len(h) != 1 || h[0].(map[string]any)["win"] != 1.0 || h[0].(map[string]any)["me"] != 0.0 {
		t.Fatal(h)
	}
	leo.want(200, "GET", "games/"+id+"/pgn", "")
	ana.want(404, "GET", "games/"+id+"/pgn", "")
	ana.want(403, "GET", "me/games", "")

	// Bloquear lo echa en el acto
	next := leo.want(201, "POST", "games", `{"color":1,"minutes":0}`)["id"].(string)
	see, stop := events[any](leo, "games/"+next+"/events")
	defer stop()
	see(anything)
	list := m.want(200, "GET", "admin", "")["users"].([]any)
	var uid int
	for _, u := range list {
		if x := u.(map[string]any); x["login"] == "leo" {
			uid = int(x["id"].(float64))
		}
	}
	at := fmt.Sprintf("admin/users/%d", uid)
	m.want(200, "PUT", at, `{"login":"leo","name":"Leo","blocked":true}`)
	leo.want(401, "GET", "games/"+next+"/moves", "")
	if d := enter("").want(403, "POST", "session", `{"login":"leo","password":"otra-clave"}`); d["error"] != "blocked" {
		t.Fatal(d)
	}
	m.want(200, "PUT", at, `{"login":"leo","name":"Leo"}`)
	again := m.want(200, "POST", at+"/password", "")["password"].(string)
	enter("").want(403, "POST", "session", `{"login":"leo","password":"otra-clave"}`)
	enter("").login("leo", again)
	m.want(200, "DELETE", at, "")
	enter("").want(403, "POST", "session", fmt.Sprintf(`{"login":"leo","password":%q}`, again))
	if h := m.want(200, "GET", "me/games", "")["games"].([]any); h[0].(map[string]any)["names"].([]any)[0] != store.Deleted {
		t.Fatal(h)
	}
	if d := m.want(409, "DELETE", "admin/users/1", ""); d["error"] != "self" {
		t.Fatal(d)
	}
	if d := m.want(409, "PUT", "admin/users/1", `{"login":"jefa","name":"Marta"}`); d["error"] != "last_admin" {
		t.Fatal(d)
	}
}

func TestGuestsDenied(t *testing.T) {
	_, enter := start(t)
	m, ana, luis, eva := enter("").login("jefa", "contraseña1"), enter("Ana"), enter("Luis"), enter("Eva")
	id := ana.want(201, "POST", "games", `{"color":1,"minutes":0}`)["id"].(string)
	luis.want(200, "POST", "games/"+id+"/join", "")
	set := `{"name":"Colegio","guests":%v,"grace":30,"claim":2,"void":0,"limit":0}`
	m.want(400, "PUT", "admin/settings", `{"name":"x","grace":1}`)
	m.want(200, "PUT", "admin/settings", fmt.Sprintf(set, false))
	enter("").want(403, "POST", "guest", `{"name":"Leo"}`)
	eva.want(401, "GET", "lobby/events", "") // no estaba jugando
	ana.want(200, "POST", "games/"+id+"/cmd", `{"do":"move","v":1,"m":"e2e4"}`)
	if d := ana.want(403, "POST", "games", `{"color":1,"minutes":0}`); d["error"] != "no_guests" {
		t.Fatal(d)
	}
	see, stop := events[match.View](luis, "games/"+id+"/events")
	defer stop()
	see(func(v match.View) bool { return v.N == 1 })
	m.want(200, "DELETE", "admin/guests", "")
	luis.want(401, "GET", "games/"+id+"/moves", "")
	if g := m.want(200, "GET", "admin", ""); len(g["games"].([]any)) != 0 || g["guests"] != 0.0 {
		t.Fatal(g)
	}
	// Las reglas nuevas valen para las partidas nuevas
	id = m.want(201, "POST", "games", `{"color":1,"minutes":0}`)["id"].(string)
	m.want(200, "DELETE", "admin/games/"+id, "")
	m.want(404, "GET", "games/"+id+"/moves", "")
}

func TestDevices(t *testing.T) {
	h, enter := start(t)
	m := enter("").login("jefa", "contraseña1")
	screen := &browser{t, http.DefaultClient, h.URL}
	d := screen.want(200, "POST", "device", "{}")
	code, poll := d["code"].(string), fmt.Sprintf(`{"poll":%q}`, d["poll"])
	if d := screen.want(200, "POST", "device/poll", poll); d["r"] != "wait" {
		t.Fatal(d)
	}
	screen.want(404, "POST", "device/poll", `{"poll":""}`)
	enter("Ana").want(403, "POST", "me/devices", fmt.Sprintf(`{"code":%q}`, code))
	m.want(404, "POST", "me/devices", `{"code":"zzzzzz"}`)
	m.want(200, "POST", "me/devices", fmt.Sprintf(`{"code":%q,"name":"Salón"}`, strings.ToUpper(code)))
	d = screen.want(200, "POST", "device/poll", poll)
	key := "Bearer " + d["token"].(string)
	screen.want(404, "POST", "device/poll", poll)
	if d := screen.want(200, "GET", "me", "", "Authorization", key); d["name"] != "Marta" {
		t.Fatal(d)
	}
	screen.want(201, "POST", "games", `{"color":1,"minutes":0}`, "Authorization", key)
	list := m.want(200, "GET", "me/devices", "")["devices"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["name"] != "Salón" {
		t.Fatal(list)
	}
	m.want(200, "DELETE", fmt.Sprintf("me/devices/%v", list[0].(map[string]any)["id"]), "")
	screen.want(401, "GET", "me/games", "", "Authorization", key)
	// Como invitada, la clave va en la respuesta
	g := screen.want(200, "POST", "guest", `{"name":"Aula","device":true}`)
	screen.want(201, "POST", "games", `{"color":1,"minutes":0}`, "Authorization", "Bearer "+g["token"].(string))
}

func TestBackup(t *testing.T) {
	h, enter := start(t)
	m := enter("").login("jefa", "contraseña1")
	a, err := m.c.Get(h.URL + "/api/v1/admin/backup")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Body.Close()
	b := make([]byte, 15)
	if a.Body.Read(b); string(b) != "SQLite format 3" {
		t.Fatalf("%q", b)
	}
}

func TestProxies(t *testing.T) {
	p, err := ParseProxies("127.0.0.1, 10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseProxies("casa"); err == nil {
		t.Fatal()
	}
	for _, c := range []struct{ peer, fwd, want string }{
		{"8.8.8.8:1", "1.2.3.4", "8.8.8.8"}, // no es un proxy nuestro: no se le cree
		{"127.0.0.1:1", "1.2.3.4", "1.2.3.4"},
		{"127.0.0.1:1", "6.6.6.6, 1.2.3.4, 10.0.0.7", "1.2.3.4"}, // lo de la izquierda lo pudo escribir cualquiera
		{"127.0.0.1:1", "", "127.0.0.1"},
		{"127.0.0.1:1", "basura", "127.0.0.1"},
		{"[2001:db8::1]:1", "", "2001:db8::/64"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.peer
		r.Header.Set("X-Forwarded-For", c.fwd)
		r.Header.Set("X-Forwarded-Proto", "https")
		s := &Server{proxies: p}
		if got := s.address(r); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
		if s.secure(r) != strings.HasPrefix(c.peer, "127.") {
			t.Errorf("%+v: HTTPS", c)
		}
	}
}
