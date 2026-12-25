package web

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/reasol-edu/edu-chess/internal/auth"
	"github.com/reasol-edu/edu-chess/internal/match"
	"github.com/reasol-edu/edu-chess/internal/store"
)

var loginRx = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}._-]{1,30}[\p{L}\p{N}]$`)

func (s *Server) settings() store.Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.set
}

// me dice quién soy y, si no soy nadie, por dónde se puede entrar.
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	c := s.settings()
	out := map[string]any{"build": s.build, "api": 1, "server": c.Name, "guests": c.Guests, "setup": s.needsSetup()}
	p, err := s.person(r)
	if err == nil {
		out["name"], out["guest"] = p.Name, p.Guest
		if !p.Guest {
			out["login"], out["admin"], out["change"] = p.user.Login, p.user.Admin, p.user.Change
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		s.lobbyError(w, err)
		return
	}
	send(w, 200, out)
}

func (s *Server) cookie(w http.ResponseWriter, r *http.Request, v string) {
	c := &http.Cookie{Name: cookieName, Value: v, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.secure(r), MaxAge: int(year.Seconds())}
	if v == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

func (s *Server) slow(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "10")
	fail(w, 429, "slow_down")
}

// ── Primer arranque ──────────────────────────────────────────────────────

func (s *Server) needsSetup() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.setupCode != ""
}

// SetupCode es el código que pide el asistente del primer arranque; "" si ya hay administrador. Se enseña en la ventana del programa,
// para que no se adelante nadie desde fuera.
func (s *Server) SetupCode() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.setupCode
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Code, Login, Name, Password string
		Guests                      bool
	}
	if !read(w, r, &q) {
		return
	}
	if !s.logins.allow("setup", time.Now()) {
		s.slow(w)
		return
	}
	s.setting.Lock() // que no haya dos asistentes a la vez
	defer s.setting.Unlock()
	code := s.SetupCode()
	if code == "" {
		fail(w, 409, "done")
		return
	}
	if strings.ToLower(strings.TrimSpace(q.Code)) != code {
		fail(w, 403, "code")
		return
	}
	u, why := newUser(q.Login, q.Name, q.Password)
	if why != "" {
		fail(w, 400, why)
		return
	}
	u.Admin = true
	list := []store.User{u}
	c := s.settings()
	c.Guests = q.Guests
	if err := errors.Join(s.st.AddUsers(list, time.Now()), s.st.SetSettings(c)); err != nil {
		s.lobbyError(w, err)
		return
	}
	s.mu.Lock()
	s.set, s.setupCode = c, ""
	s.mu.Unlock()
	s.open(w, r, list[0])
}

// newUser prepara un alta. Si algo no vale, dice qué.
func newUser(login, name, pass string) (u store.User, why string) {
	u.Login = strings.TrimSpace(login)
	if !loginRx.MatchString(u.Login) {
		return u, "login"
	}
	if name == "" {
		name = u.Login
	}
	if u.Name = cleanName(name); u.Name == "" {
		return u, "name"
	}
	if !auth.ValidPassword(pass) {
		return u, "password"
	}
	u.Pass = auth.Hash(pass)
	return u, ""
}

// ── Entrar y salir ───────────────────────────────────────────────────────

func (s *Server) open(w http.ResponseWriter, r *http.Request, u store.User) {
	t := auth.Token()
	if err := s.st.AddSession(u.ID, t, "", time.Now()); err != nil {
		s.lobbyError(w, err)
		return
	}
	s.cookie(w, r, t)
	send(w, 200, map[string]string{"r": "ok"})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var q struct{ Login, Password string }
	if !read(w, r, &q) {
		return
	}
	now, name := time.Now(), strings.TrimSpace(q.Login)
	// Por dirección, holgado (una clase entera sale por la misma); por cuenta, estricto
	if !s.enter.allow(s.address(r), now) || !s.logins.allow("l:"+strings.ToLower(name), now) {
		s.slow(w)
		return
	}
	u, err := s.st.UserByLogin(name)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.lobbyError(w, err)
		return
	}
	if !auth.Check(q.Password, u.Pass) {
		fail(w, 403, "login")
		return
	}
	if u.Blocked {
		fail(w, 403, "blocked")
		return
	}
	s.logins.reset("l:" + strings.ToLower(name))
	s.open(w, r, u)
}

func (s *Server) guest(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Name   string
		Device bool // una pantalla: quiere la clave en la respuesta, no en una cookie
	}
	if !read(w, r, &q) {
		return
	}
	if !s.settings().Guests || s.needsSetup() {
		fail(w, 403, "no_guests")
		return
	}
	name := cleanName(q.Name)
	if name == "" {
		fail(w, 400, "name")
		return
	}
	if !s.enter.allow(s.address(r), time.Now()) {
		s.slow(w)
		return
	}
	t := auth.Token()
	if _, err := s.st.AddGuest(name, t, time.Now()); err != nil {
		s.lobbyError(w, err)
		return
	}
	out := map[string]any{"name": name, "guest": true}
	if q.Device {
		out["token"] = t
	} else {
		s.cookie(w, r, t)
	}
	send(w, 200, out)
}

func (s *Server) leave(w http.ResponseWriter, r *http.Request) {
	if t := token(r); t != "" {
		if err := errors.Join(s.st.DropSession(t), s.st.DropGuest(t)); err != nil {
			s.lobbyError(w, err)
			return
		}
	}
	s.cookie(w, r, "")
	send(w, 200, map[string]string{"r": "ok"})
}

func (s *Server) password(w http.ResponseWriter, r *http.Request, p person) {
	var q struct{ Old, New string }
	if !read(w, r, &q) {
		return
	}
	if p.Guest {
		fail(w, 403, "users")
		return
	}
	if !s.logins.allow("p:"+p.ID, time.Now()) {
		s.slow(w)
		return
	}
	if !auth.Check(q.Old, p.user.Pass) {
		fail(w, 403, "old")
		return
	}
	if !auth.ValidPassword(q.New) || q.New == q.Old {
		fail(w, 400, "password")
		return
	}
	s.done(w, s.st.SetPassword(p.user.ID, auth.Hash(q.New), false, p.token))
}

// ── Historial ────────────────────────────────────────────────────────────

func (s *Server) history(w http.ResponseWriter, r *http.Request, p match.Player) {
	if p.Guest {
		fail(w, 403, "users")
		return
	}
	var before time.Time
	if v, err := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64); err == nil {
		before = time.UnixMilli(v)
	}
	const page = 30
	list, err := s.st.History(p.ID, before, page)
	if err != nil {
		s.lobbyError(w, err)
		return
	}
	type row struct {
		ID    string    `json:"id"`
		Names [2]string `json:"names"`
		Me    int       `json:"me"`
		Win   int       `json:"win"`
		Why   string    `json:"why"`
		N     int       `json:"n"`
		At    int64     `json:"at"`
	}
	out := []row{}
	for _, g := range list {
		me := 0
		if g.Players[1] == p.ID {
			me = 1
		}
		out = append(out, row{g.ID, g.Names, me, int(g.Winner), g.Reason, g.Moves, g.Ended.UnixMilli()})
	}
	send(w, 200, map[string]any{"games": out, "more": len(out) == page})
}

func (s *Server) pgn(w http.ResponseWriter, r *http.Request, p match.Player) {
	t, err := s.l.PGN(r.PathValue("id"), p, s.settings().Name)
	if err != nil {
		s.lobbyError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/x-chess-pgn; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="partida-`+r.PathValue("id")+`.pgn"`)
	w.Write([]byte(t))
}

// ── Pantallas ────────────────────────────────────────────────────────────
//
// La pantalla pide un código y lo enseña; un usuario lo escribe en la web con su sesión abierta; la pantalla, que va preguntando, recibe
// una clave suya. Nadie teclea contraseñas en la pantalla.

const pairLife = 10 * time.Minute

type pairing struct {
	poll, token, name string // la clave con la que pregunta; y lo que recibe al vincularse
	until             time.Time
}

type pairs struct {
	mu   sync.Mutex
	open map[string]*pairing // por código
}

func (x *pairs) clean(now time.Time) {
	for k, p := range x.open {
		if now.After(p.until) {
			delete(x.open, k)
		}
	}
}

func (s *Server) pairStart(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	if !s.enter.allow(s.address(r), now) {
		s.slow(w)
		return
	}
	s.pairs.mu.Lock()
	defer s.pairs.mu.Unlock()
	s.pairs.clean(now)
	if len(s.pairs.open) >= 1000 {
		s.slow(w)
		return
	}
	code := auth.Code(6)
	for s.pairs.open[code] != nil {
		code = auth.Code(6)
	}
	p := &pairing{poll: auth.Token(), until: now.Add(pairLife)}
	s.pairs.open[code] = p
	send(w, 200, map[string]any{"code": code, "poll": p.poll, "seconds": int(pairLife.Seconds())})
}

func (s *Server) pairPoll(w http.ResponseWriter, r *http.Request) {
	var q struct{ Poll string }
	if !read(w, r, &q) {
		return
	}
	s.pairs.mu.Lock()
	defer s.pairs.mu.Unlock()
	s.pairs.clean(time.Now())
	for code, p := range s.pairs.open {
		if q.Poll == "" || p.poll != q.Poll {
			continue
		}
		if p.token == "" {
			send(w, 200, map[string]string{"r": "wait"})
			return
		}
		delete(s.pairs.open, code)
		send(w, 200, map[string]string{"r": "ok", "token": p.token, "name": p.name})
		return
	}
	fail(w, 404, "expired")
}

func (s *Server) devices(w http.ResponseWriter, r *http.Request, p person) {
	list, err := s.st.Devices(p.user.ID)
	if err != nil {
		s.lobbyError(w, err)
		return
	}
	out := []map[string]any{}
	for _, d := range list {
		out = append(out, map[string]any{"id": d.ID, "name": d.Name, "seen": d.Seen.UnixMilli()})
	}
	send(w, 200, map[string]any{"devices": out})
}

func (s *Server) pairAccept(w http.ResponseWriter, r *http.Request, p person) {
	var q struct{ Code, Name string }
	if !read(w, r, &q) {
		return
	}
	if p.Guest || p.user.Change {
		fail(w, 403, "users")
		return
	}
	now := time.Now()
	if !s.codes.allow(s.address(r), now) {
		s.slow(w)
		return
	}
	name := cleanName(q.Name)
	if name == "" {
		name = "Pantalla"
	}
	s.pairs.mu.Lock()
	defer s.pairs.mu.Unlock()
	s.pairs.clean(now)
	x := s.pairs.open[strings.NewReplacer(" ", "", "-", "").Replace(strings.ToLower(q.Code))]
	if x == nil || x.token != "" {
		fail(w, 404, "expired")
		return
	}
	t := auth.Token()
	if err := s.st.AddSession(p.user.ID, t, name, now); err != nil {
		s.lobbyError(w, err)
		return
	}
	x.token, x.name = t, p.Name
	send(w, 200, map[string]string{"r": "ok"})
}

func (s *Server) dropDevice(w http.ResponseWriter, r *http.Request, p person) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		fail(w, 404, "not_found")
		return
	}
	err = s.st.DropDevice(p.user.ID, id)
	if err == nil {
		s.live.cut(p.ID) // los que siguen valiendo reconectan solos
	}
	s.done(w, err)
}
