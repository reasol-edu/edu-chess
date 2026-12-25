package web

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/reasol-edu/edu-chess/internal/lobby"
	"github.com/reasol-edu/edu-chess/internal/match"
	"github.com/reasol-edu/edu-chess/internal/store"
)

type browser struct {
	t   *testing.T
	c   *http.Client
	url string
}

func start(t *testing.T) (*httptest.Server, func(name string) *browser) {
	st, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	// Con administradora y admitiendo invitados; el primer arranque se prueba aparte (accounts_test.go)
	if err := errors.Join(st.AddUsers([]store.User{{Login: "jefa", Name: "Marta", Pass: jefa, Admin: true}}, time.Now()),
		st.SetSettings(store.Settings{Name: "Prueba", Guests: true, Cuts: match.DefaultCuts})); err != nil {
		t.Fatal(err)
	}
	l, err := lobby.New(st, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	s, err := New(ctx, l, st, fstest.MapFS{"index.html": {Data: []byte("<p>hola</p>")}}, "1.2.3", nil)
	if err != nil {
		t.Fatal(err)
	}
	s.enter = newLimiter(1000, time.Second) // aquí todos salen de la misma dirección
	go l.Run(ctx.Done())
	h := httptest.NewServer(s.Handler())
	t.Cleanup(func() { stop(); h.Close(); st.Close() })
	return h, func(name string) *browser {
		jar, _ := cookiejar.New(nil)
		p := &browser{t, &http.Client{Jar: jar}, h.URL}
		if name != "" {
			p.want(200, "POST", "guest", `{"name":"`+name+`"}`)
		}
		return p
	}
}

func (p *browser) call(method, path, body string, set ...string) (int, map[string]any) {
	r, _ := http.NewRequest(method, p.url+"/api/v1/"+path, strings.NewReader(body))
	r.Header.Set(header, "1")
	for i := 0; i+1 < len(set); i += 2 {
		if set[i+1] == "" {
			r.Header.Del(set[i])
		} else {
			r.Header.Set(set[i], set[i+1])
		}
	}
	a, err := p.c.Do(r)
	if err != nil {
		p.t.Fatal(err)
	}
	defer a.Body.Close()
	var d map[string]any
	json.NewDecoder(a.Body).Decode(&d)
	return a.StatusCode, d
}

func (p *browser) want(code int, method, path, body string, set ...string) map[string]any {
	p.t.Helper()
	c, d := p.call(method, path, body, set...)
	if c != code {
		p.t.Fatalf("%s %s: %d %v, y se esperaba %d", method, path, c, d, code)
	}
	return d
}

// events abre una conexión en directo; next espera a un mensaje que cumpla algo
func events[T any](p *browser, path string) (next func(func(T) bool) T, stop func()) {
	p.t.Helper()
	a, err := p.c.Get(p.url + "/api/v1/" + path)
	if err != nil || a.StatusCode != 200 {
		p.t.Fatal(path, a.StatusCode, err)
	}
	ch := make(chan T, 100)
	go func() {
		defer close(ch)
		for b := bufio.NewScanner(a.Body); b.Scan(); {
			var v T
			if s, ok := strings.CutPrefix(b.Text(), "data: "); ok && json.Unmarshal([]byte(s), &v) == nil {
				ch <- v
			}
		}
	}()
	return func(f func(T) bool) T {
		p.t.Helper()
		end := time.After(5 * time.Second)
		for {
			select {
			case v, ok := <-ch:
				if !ok {
					p.t.Fatal("se ha cerrado")
				}
				if f(v) {
					return v
				}
			case <-end:
				p.t.Fatal("no llega")
			}
		}
	}, func() { a.Body.Close() }
}

func TestWholeGame(t *testing.T) {
	_, enter := start(t)
	ana, luis, eva := enter("Ana"), enter("  Luis\u202e  "), enter("Eva")
	if d := luis.want(200, "GET", "me", ""); d["name"] != "Luis" || d["build"] == "" {
		t.Fatal(d)
	}
	list, stop := events[lobby.List](luis, "lobby/events")
	defer stop()
	id := ana.want(201, "POST", "games", `{"color":1,"minutes":5}`)["id"].(string)
	a, stopA := events[match.View](ana, "games/"+id+"/events")
	defer stopA()
	if o := list(func(l lobby.List) bool { return len(l.Open) == 1 }).Open[0]; o.Rival != "Ana" || o.ID != id {
		t.Fatal(o)
	}
	if d := ana.want(409, "POST", "games", `{"color":0,"minutes":0}`); d["id"] != id {
		t.Fatal(d)
	}
	ana.want(409, "POST", "games/"+id+"/join", "")
	luis.want(200, "POST", "games/"+id+"/join", "")
	if d := eva.want(409, "POST", "games/"+id+"/join", ""); d["error"] != "taken" {
		t.Fatal(d)
	}
	b, stopB := events[match.View](luis, "games/"+id+"/events")
	defer stopB()
	for n, u := range strings.Fields("e2e4 e7e5 f1c4 b8c6 d1h5 g8f6 h5f7") {
		p, see := ana, a
		if n%2 == 1 {
			p, see = luis, b
		}
		v := see(func(v match.View) bool { return v.N == n && v.Legal != "" })
		o, _ := json.Marshal(match.Order{Do: "move", V: v.V, Move: u})
		if d := p.want(200, "POST", "games/"+id+"/cmd", string(o)); d["r"] != "ok" {
			t.Fatal(u, d)
		}
		if d := p.want(200, "POST", "games/"+id+"/cmd", string(o)); n < 6 && d["r"] != "repeated" {
			t.Fatal("repetir", u, d)
		}
	}
	if v := b(func(v match.View) bool { return v.Phase == match.Over }); v.Why != match.ByMate || v.Win != match.White || v.Last != "h5f7 Dxf7#" {
		t.Fatalf("%+v", v)
	}
	if d := luis.want(200, "GET", "games/"+id+"/moves", ""); !strings.HasSuffix(d["m"].(string), ",h5f7 Dxf7#") {
		t.Fatal(d)
	}
	// Revancha
	for _, p := range []*browser{ana, luis} {
		p.want(200, "POST", "games/"+id+"/cmd", `{"do":"again"}`)
	}
	next := b(func(v match.View) bool { return v.Next != "" }).Next
	luis.want(200, "POST", "games/"+next+"/cmd", `{"do":"move","v":1,"m":"e2e4"}`)
	luis.want(200, "POST", "games/"+next+"/cmd", `{"do":"resign"}`)
	// Privada, con código
	id2 := eva.want(201, "POST", "games", `{"color":1,"minutes":0,"private":true,"watch":2}`)["id"].(string)
	e, stopE := events[match.View](eva, "games/"+id2+"/events")
	defer stopE()
	code := e(func(v match.View) bool { return true }).Code
	luis.want(404, "GET", "codes/zzzzzz", "")
	if d := luis.want(200, "GET", "codes/"+code, ""); d["id"] != id2 {
		t.Fatal(d)
	}
	luis.want(200, "POST", "games/"+id2+"/join", "")
	// Con «todos», cualquiera mira, pero no toca
	m, stopM := events[match.View](ana, "games/"+id2+"/events")
	defer stopM()
	if v := m(func(match.View) bool { return true }); v.Me != match.Nobody || v.Code != "" {
		t.Fatalf("%+v", v)
	}
	ana.want(404, "POST", "games/"+id2+"/cmd", `{"do":"resign"}`)
	// Nadie más puede verla ni tocarla
	for _, x := range [][2]string{{"GET", "events"}, {"GET", "moves"}, {"POST", "cmd"}, {"POST", "ping"}} {
		eva.want(404, x[0], "games/"+id+"/"+x[1], "{}")
	}
}

func TestDoors(t *testing.T) {
	h, enter := start(t)
	nobody, ana := enter(""), enter("Ana")
	if d := nobody.want(200, "GET", "me", ""); d["name"] != nil {
		t.Fatal(d)
	}
	for _, x := range [][2]string{{"GET", "lobby/events"}, {"POST", "games"}, {"POST", "games/x/join"}, {"POST", "games/x/cmd"}} {
		nobody.want(401, x[0], x[1], "{}")
	}
	nobody.want(400, "POST", "guest", `{"name":" \u200b "}`)
	nobody.want(400, "POST", "guest", `{"name":"`+strings.Repeat("a", 2000)+`"}`)
	nobody.want(404, "GET", "nada", "")
	ana.want(403, "POST", "games", `{"color":0,"minutes":0}`, header, "")
	ana.want(403, "POST", "games", `{"color":0,"minutes":0}`, "Origin", "https://malo.example")
	ana.want(400, "POST", "games", `{"color":0,"minutes":4}`)
	ana.want(400, "POST", "games", `{"color":9,"minutes":0}`)
	id := ana.want(201, "POST", "games", `{"color":0,"minutes":0}`, "Origin", h.URL)["id"].(string)
	enter("Luis").want(404, "DELETE", "games/"+id, "")
	see, stop := events[any](ana, "games/"+id+"/events")
	defer stop()
	see(func(any) bool { return true })
	ana.want(200, "DELETE", "games/"+id, "")
	see(func(v any) bool { return v == 1.0 }) // «gone»
	ana.want(200, "DELETE", "session", "")
	ana.want(401, "POST", "games", `{"color":0,"minutes":0}`)
}

func TestShortList(t *testing.T) {
	_, enter := start(t)
	for range 4 {
		enter("Ana").want(201, "POST", "games", `{"color":1,"minutes":0}`)
	}
	for path, want := range map[string]int{"lobby/events": 4, "lobby/events?max=3": 3, "lobby/events?max=-1": 4} {
		see, stop := events[lobby.List](enter("Luis"), path)
		if l := see(func(lobby.List) bool { return true }); len(l.Open) != want {
			t.Error(path, len(l.Open))
		}
		stop()
	}
}

func TestTooManyTabs(t *testing.T) {
	_, enter := start(t)
	ana := enter("Ana")
	for range maxLive {
		_, stop := events[any](ana, "lobby/events")
		defer stop()
	}
	ana.want(429, "GET", "lobby/events", "")
}

func TestPage(t *testing.T) {
	h, _ := start(t)
	a, err := http.Get(h.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(a.Body)
	if string(b) != "<p>hola</p>" || !strings.Contains(a.Header.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatal(string(b), a.Header)
	}
	r, _ := http.NewRequest("GET", h.URL+"/index.html", nil)
	r.Header.Set("If-None-Match", a.Header.Get("ETag"))
	if a, _ = http.DefaultClient.Do(r); a.StatusCode != 304 {
		t.Fatal(a.Status)
	}
	if a, _ = http.Get(h.URL + "/../go.mod"); a.StatusCode != 404 {
		t.Fatal(a.Status)
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{"  Ana  María ": "Ana María", "Maximiliano": "Maximilian", "Ñandú\n": "Ñandú", "\x00\u202eAna": "Ana", "": "", "\u200b": "",
		"😀😀😀😀😀😀😀": "😀😀😀😀😀", "Anabelen de": "Anabelen d", "Anabelensa de": "Anabelensa"} {
		if got := cleanName(in); got != want {
			t.Errorf("%q: %q, y es %q", in, got, want)
		}
	}
}

func TestLimiter(t *testing.T) {
	l, now := newLimiter(3, time.Second), time.Unix(1, 0)
	for i, want := range []bool{true, true, true, false} {
		if l.allow("a", now) != want {
			t.Fatal(i)
		}
	}
	if !l.allow("b", now) || l.allow("a", now.Add(500*time.Millisecond)) || !l.allow("a", now.Add(1100*time.Millisecond)) {
		t.Fatal("recuperación")
	}
}
