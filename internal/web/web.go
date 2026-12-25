// Package web sirve la página y la API.
//
//	GET    /api/v1/me                 quién soy (404 si nadie) y versión de la página
//	POST   /api/v1/guest              {"name":"Ana"}: entrar como invitado; deja una cookie
//	DELETE /api/v1/session            salir
//	GET    /api/v1/lobby/events       la lista, en directo (SSE)
//	POST   /api/v1/games              crear -> {"id":"…"}. {"color":0 azar|1 blancas|2 negras,"minutes":10,"watch":0 nadie|1 usuarios|2 todos,
//	                                  "users":false,"private":false}
//	GET    /api/v1/codes/{code}       qué partida privada espera con ese código -> {"id":"…"}
//	POST   /api/v1/games/{id}/join    entrar
//	DELETE /api/v1/games/{id}         retirar la que aún busca rival
//	GET    /api/v1/games/{id}/events  la partida, en directo (SSE)
//	GET    /api/v1/games/{id}/moves   la lista de jugadas
//	POST   /api/v1/games/{id}/cmd     {"do":"move","v":3,"m":"e2e4"} (o resign, undo, yes, no, draw, drawyes, drawno, claim, void, again) -> {"r":"ok"}
//	POST   /api/v1/games/{id}/ping    {"hidden":false}: sigo aquí
package web

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/reasol-edu/edu-chess/internal/lobby"
	"github.com/reasol-edu/edu-chess/internal/match"
	"github.com/reasol-edu/edu-chess/internal/store"
)

const (
	cookieName = "edu-chess"
	header     = "X-Edu-Chess"        // una página ajena no puede mandarla sin permiso
	beat       = 10 * time.Second     // latido de las conexiones en directo
	maxLive    = 8                    // conexiones en directo por persona
	year       = 365 * 24 * time.Hour //
)

type Server struct {
	l      *lobby.Lobby
	st     *store.Store
	build  string // huella de la página: si cambia, los navegadores abiertos la recargan
	files  map[string]file
	enter  *limiter
	orders *limiter
	codes  *limiter
	live   counter
	ctx    context.Context
}

type file struct {
	kind, etag string
	raw, gz    []byte
}

// New prepara el servidor. Al cancelarse ctx, se cierran las conexiones en directo.
func New(ctx context.Context, l *lobby.Lobby, st *store.Store, page fs.FS) (*Server, error) {
	s := &Server{l: l, st: st, ctx: ctx, files: map[string]file{}, enter: newLimiter(60, 2*time.Second), orders: newLimiter(60, 100*time.Millisecond), codes: newLimiter(40, 2*time.Second),
		live: counter{n: map[string]int{}}}
	all := sha256.New()
	err := fs.WalkDir(page, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(page, p)
		if err != nil {
			return err
		}
		all.Write([]byte(p))
		all.Write(b)
		h := sha256.Sum256(b)
		var z bytes.Buffer
		w, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
		w.Write(b)
		w.Close()
		kind := map[string]string{".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".html": "text/html; charset=utf-8", ".svg": "image/svg+xml"}[path.Ext(p)]
		if kind == "" {
			kind = mime.TypeByExtension(path.Ext(p))
		}
		s.files["/"+p] = file{kind, `"` + base64.RawURLEncoding.EncodeToString(h[:9]) + `"`, b, z.Bytes()}
		return nil
	})
	s.files["/"] = s.files["/index.html"]
	s.build = base64.RawURLEncoding.EncodeToString(all.Sum(nil)[:9])
	return s, err
}

func (s *Server) Handler() http.Handler {
	x := http.NewServeMux()
	x.HandleFunc("/", s.page)
	x.HandleFunc("GET /api/v1/me", s.me)
	x.HandleFunc("POST /api/v1/guest", s.guest)
	x.HandleFunc("DELETE /api/v1/session", s.leave)
	x.HandleFunc("GET /api/v1/lobby/events", s.who(s.lobbyEvents))
	x.HandleFunc("POST /api/v1/games", s.who(s.create))
	x.HandleFunc("GET /api/v1/codes/{code}", s.who(s.code))
	x.HandleFunc("POST /api/v1/games/{id}/join", s.who(s.join))
	x.HandleFunc("DELETE /api/v1/games/{id}", s.who(s.withdraw))
	x.HandleFunc("GET /api/v1/games/{id}/events", s.who(s.gameEvents))
	x.HandleFunc("GET /api/v1/games/{id}/moves", s.who(s.moves))
	x.HandleFunc("POST /api/v1/games/{id}/cmd", s.who(s.cmd))
	x.HandleFunc("POST /api/v1/games/{id}/ping", s.who(s.ping))
	x.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "not_found") })
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
			if r.Method != "GET" && r.Method != "HEAD" && !sameSite(r) {
				fail(w, 403, "origin")
				return
			}
		}
		x.ServeHTTP(w, r)
	})
}

// sameSite: contra páginas ajenas que usen el navegador de alguien para mandar órdenes en su nombre.
func sameSite(r *http.Request) bool {
	if r.Header.Get(header) == "" {
		return false
	}
	o := r.Header.Get("Origin")
	if o == "" {
		return true // no es un navegador
	}
	u, err := url.Parse(o)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}

func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "", 405)
		return
	}
	f, ok := s.files[r.URL.Path]
	if !ok {
		http.Error(w, "No existe esa página", 404)
		return
	}
	h := w.Header()
	h.Set("Content-Type", f.kind)
	h.Set("ETag", f.etag)
	h.Set("Cache-Control", "no-cache") // se pregunta siempre, y casi siempre contesta «no ha cambiado»
	h.Set("Vary", "Accept-Encoding")
	if r.Header.Get("If-None-Match") == f.etag {
		w.WriteHeader(304)
		return
	}
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		w.Write(f.gz)
		return
	}
	w.Write(f.raw)
}

// ── Mensajes ─────────────────────────────────────────────────────────────

func send(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, why string) {
	send(w, code, map[string]string{"error": why})
}

func read(w http.ResponseWriter, r *http.Request, v any) bool {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(v) != nil {
		fail(w, 400, "bad_request")
		return false
	}
	return true
}

func (s *Server) lobbyError(w http.ResponseWriter, err error) {
	for e, a := range map[error]struct {
		code int
		why  string
	}{lobby.ErrNotFound: {404, "not_found"}, lobby.ErrTaken: {409, "taken"}, lobby.ErrOwn: {409, "own"}, lobby.ErrBusy: {409, "busy"}, lobby.ErrOptions: {400, "bad_request"},
		lobby.ErrFull: {503, "full"}, lobby.ErrMany: {409, "many"}, lobby.ErrUsers: {403, "users"}} {
		if errors.Is(err, e) {
			fail(w, a.code, a.why)
			return
		}
	}
	log.Print(err)
	fail(w, 500, "server")
}

// ── Quién es quién ───────────────────────────────────────────────────────

func (s *Server) player(r *http.Request) (match.Player, error) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return match.Player{}, store.ErrNotFound
	}
	return s.st.Guest(c.Value, time.Now())
}

type handler func(w http.ResponseWriter, r *http.Request, p match.Player)

func (s *Server) who(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := s.player(r)
		if errors.Is(err, store.ErrNotFound) {
			fail(w, 401, "who")
			return
		}
		if err != nil {
			s.lobbyError(w, err)
			return
		}
		if r.Method != "GET" && !s.orders.allow(p.ID, time.Now()) {
			fail(w, 429, "slow_down")
			return
		}
		h(w, r, p)
	}
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"build": s.build}
	p, err := s.player(r)
	if err == nil {
		out["name"], out["guest"] = p.Name, p.Guest
	} else if !errors.Is(err, store.ErrNotFound) {
		s.lobbyError(w, err)
		return
	}
	send(w, 200, out)
}

func (s *Server) cookie(w http.ResponseWriter, r *http.Request, v string, age time.Duration) {
	c := &http.Cookie{Name: cookieName, Value: v, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil, MaxAge: int(age.Seconds())}
	if v == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

func address(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func (s *Server) guest(w http.ResponseWriter, r *http.Request) {
	var q struct{ Name string }
	if !read(w, r, &q) {
		return
	}
	name := cleanName(q.Name)
	if name == "" {
		fail(w, 400, "name")
		return
	}
	if !s.enter.allow(address(r), time.Now()) {
		w.Header().Set("Retry-After", "10")
		fail(w, 429, "slow_down")
		return
	}
	b := make([]byte, 32)
	rand.Read(b)
	token := base64.RawURLEncoding.EncodeToString(b)
	if _, err := s.st.AddGuest(name, token, time.Now()); err != nil {
		s.lobbyError(w, err)
		return
	}
	s.cookie(w, r, token, year)
	send(w, 200, map[string]any{"name": name, "guest": true})
}

func (s *Server) leave(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		if err := s.st.DropGuest(c.Value); err != nil {
			s.lobbyError(w, err)
			return
		}
	}
	s.cookie(w, r, "", 0)
	send(w, 200, map[string]string{"r": "ok"})
}

// ── En directo ───────────────────────────────────────────────────────────

// stream manda un mensaje cada vez que `news` avisa, y un latido si no hay nada. next devuelve nil para acabar.
func (s *Server) stream(w http.ResponseWriter, r *http.Request, who string, news <-chan struct{}, next func() any) {
	if !s.live.take(who, maxLive) {
		fail(w, 429, "tabs")
		return
	}
	defer s.live.free(who)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("X-Accel-Buffering", "no") // que nginx no lo retenga
	c := http.NewResponseController(w)
	put := func(t string) bool {
		c.SetWriteDeadline(time.Now().Add(10 * time.Second)) // quien no lee, fuera
		_, err := w.Write([]byte(t))
		return err == nil && c.Flush() == nil
	}
	defer c.SetWriteDeadline(time.Time{})
	t := time.NewTicker(beat)
	defer t.Stop()
	msg := func() bool {
		v := next()
		if v == nil {
			put("event: gone\ndata: 1\n\n")
			return false
		}
		b, err := json.Marshal(v)
		return err == nil && put("data: "+string(b)+"\n\n")
	}
	if !msg() {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.ctx.Done():
			return
		case <-news:
			if !msg() {
				return
			}
		case <-t.C:
			if !put("event: beat\ndata: 1\n\n") {
				return
			}
		}
	}
}

func (s *Server) lobbyEvents(w http.ResponseWriter, r *http.Request, p match.Player) {
	c, stop := s.l.Watch()
	defer stop()
	s.stream(w, r, p.ID, c, func() any { return s.l.For(p) })
}

func (s *Server) gameEvents(w http.ResponseWriter, r *http.Request, p match.Player) {
	seat, err := s.l.Sit(r.PathValue("id"), p)
	if err != nil {
		s.lobbyError(w, err)
		return
	}
	defer seat.Leave()
	s.stream(w, r, p.ID, seat.C, func() any {
		v, ok := seat.View()
		if !ok {
			return nil
		}
		return v
	})
}

// ── Partidas ─────────────────────────────────────────────────────────────

func (s *Server) create(w http.ResponseWriter, r *http.Request, p match.Player) {
	var q struct {
		Color   match.Color
		Minutes int
		Watch   match.Who
		Users   bool // solo pueden entrar usuarios
		Private bool // no sale en la lista: se entra con un código
	}
	if !read(w, r, &q) {
		return
	}
	o := match.Options{Color: q.Color, Minutes: q.Minutes, Watch: q.Watch, Play: match.Everyone}
	if q.Users {
		o.Play = match.Users
	}
	id, err := s.l.Create(p, o, q.Private)
	if errors.Is(err, lobby.ErrBusy) {
		send(w, 409, map[string]string{"error": "busy", "id": id})
		return
	}
	if err != nil {
		s.lobbyError(w, err)
		return
	}
	send(w, 201, map[string]string{"id": id})
}

func (s *Server) done(w http.ResponseWriter, err error) {
	if err != nil {
		s.lobbyError(w, err)
		return
	}
	send(w, 200, map[string]string{"r": "ok"})
}

func (s *Server) code(w http.ResponseWriter, r *http.Request, p match.Player) {
	if !s.codes.allow(address(r), time.Now()) {
		w.Header().Set("Retry-After", "10")
		fail(w, 429, "slow_down")
		return
	}
	id, err := s.l.ByCode(r.PathValue("code"))
	if err != nil {
		s.lobbyError(w, err)
		return
	}
	send(w, 200, map[string]string{"id": id})
}

func (s *Server) join(w http.ResponseWriter, r *http.Request, p match.Player) {
	s.done(w, s.l.Join(p, r.PathValue("id")))
}

func (s *Server) withdraw(w http.ResponseWriter, r *http.Request, p match.Player) {
	s.done(w, s.l.Withdraw(p, r.PathValue("id")))
}

func (s *Server) moves(w http.ResponseWriter, r *http.Request, p match.Player) {
	m, err := s.l.Moves(r.PathValue("id"), p)
	if err != nil {
		s.lobbyError(w, err)
		return
	}
	send(w, 200, map[string]string{"m": m})
}

func (s *Server) cmd(w http.ResponseWriter, r *http.Request, p match.Player) {
	var o match.Order
	if !read(w, r, &o) {
		return
	}
	a, err := s.l.Do(r.PathValue("id"), p, o)
	if err != nil {
		s.lobbyError(w, err)
		return
	}
	send(w, 200, map[string]match.Reply{"r": a})
}

func (s *Server) ping(w http.ResponseWriter, r *http.Request, p match.Player) {
	var q struct{ Hidden bool }
	if !read(w, r, &q) {
		return
	}
	s.done(w, s.l.Heard(r.PathValue("id"), p, q.Hidden))
}
