package web

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reasol-edu/edu-chess/internal/auth"
	"github.com/reasol-edu/edu-chess/internal/match"
	"github.com/reasol-edu/edu-chess/internal/store"
)

const maxList = 200 // altas de una vez

// admin solo deja pasar a administradores.
func (s *Server) admin(h func(w http.ResponseWriter, r *http.Request, p person)) http.HandlerFunc {
	return s.known(func(w http.ResponseWriter, r *http.Request, p person) {
		if !p.user.Admin || p.user.Change {
			fail(w, 403, "admin")
			return
		}
		h(w, r, p)
	})
}

type userRow struct {
	ID      int64  `json:"id"`
	Login   string `json:"login"`
	Name    string `json:"name"`
	Admin   bool   `json:"admin"`
	Blocked bool   `json:"blocked"`
	Change  bool   `json:"change"`
	Seen    int64  `json:"seen"` // 0: nunca
	Devices int    `json:"devices"`
}

type settingsRow struct {
	Name   string `json:"name"`
	Guests bool   `json:"guests"`
	Grace  int    `json:"grace"` // segundos
	Claim  int    `json:"claim"` // días; 0, nunca
	Void   int    `json:"void"`
	Limit  int    `json:"limit"`
}

const day = 24 * time.Hour

func (s *Server) adminState(w http.ResponseWriter, r *http.Request, p person) {
	users, err := s.st.Users()
	n, err2 := s.st.CountGuests()
	if err = errors.Join(err, err2); err != nil {
		s.lobbyError(w, err)
		return
	}
	list := make([]userRow, len(users))
	for i, u := range users {
		list[i] = userRow{ID: u.ID, Login: u.Login, Name: u.Name, Admin: u.Admin, Blocked: u.Blocked, Change: u.Change, Devices: u.Devices}
		if !u.Seen.IsZero() {
			list[i].Seen = u.Seen.UnixMilli()
		}
	}
	c := s.settings()
	send(w, 200, map[string]any{"users": list, "me": p.user.ID, "guests": n, "games": s.l.All(), "version": s.version,
		"settings": settingsRow{c.Name, c.Guests, int(c.Cuts.Grace / time.Second), int(c.Cuts.Claim / day), int(c.Cuts.Void / day), c.Cuts.Limit}})
}

func (s *Server) adminSettings(w http.ResponseWriter, r *http.Request, _ person) {
	var q settingsRow
	if !read(w, r, &q) {
		return
	}
	c := store.Settings{Name: strings.TrimSpace(q.Name), Guests: q.Guests,
		Cuts: match.Cuts{Grace: time.Duration(q.Grace) * time.Second, Claim: time.Duration(q.Claim) * day, Void: time.Duration(q.Void) * day, Limit: q.Limit}}
	if c.Name == "" || utf8.RuneCountInString(c.Name) > 40 || q.Claim > 1000 || q.Void > 1000 || !c.Cuts.Valid() {
		fail(w, 400, "bad_request")
		return
	}
	s.setting.Lock()
	defer s.setting.Unlock()
	if err := s.st.SetSettings(c); err != nil {
		s.lobbyError(w, err)
		return
	}
	s.mu.Lock()
	s.set = c
	s.mu.Unlock()
	s.l.SetCuts(c.Cuts)
	send(w, 200, map[string]string{"r": "ok"})
}

// adminAdd da de alta a uno o a una clase entera. Sin contraseña, se inventa una provisional y la devuelve: es la única vez que se ve.
func (s *Server) adminAdd(w http.ResponseWriter, r *http.Request, _ person) {
	var q struct {
		Users []struct {
			Login, Name, Password string
			Admin                 bool
		}
	}
	if !readMax(w, r, &q, 64<<10) {
		return
	}
	if len(q.Users) == 0 || len(q.Users) > maxList {
		fail(w, 400, "bad_request")
		return
	}
	type done struct {
		Login    string `json:"login"`
		Name     string `json:"name"`
		Password string `json:"password,omitempty"`
	}
	list, out := make([]store.User, len(q.Users)), make([]done, len(q.Users))
	type bad struct {
		i   int
		why string
	}
	wrong := make(chan bad, len(list))
	ready := make(chan struct{}, len(list))
	for i, x := range q.Users { // cifrar cada contraseña cuesta: a la vez, las que deje auth
		go func() {
			defer func() { ready <- struct{}{} }()
			pass := x.Password
			if pass == "" {
				pass = auth.Provisional()
				out[i].Password = pass
			}
			u, why := newUser(x.Login, x.Name, pass)
			if why != "" {
				wrong <- bad{i, why}
				return
			}
			u.Admin, u.Change = x.Admin, true
			list[i], out[i].Login, out[i].Name = u, u.Login, u.Name
		}()
	}
	for range list {
		<-ready
	}
	select {
	case b := <-wrong:
		send(w, 400, map[string]any{"error": b.why, "row": b.i, "login": q.Users[b.i].Login})
		return
	default:
	}
	if err := s.st.AddUsers(list, time.Now()); err != nil {
		if errors.Is(err, store.ErrLogin) {
			_, login, _ := strings.Cut(err.Error(), ": ")
			send(w, 409, map[string]string{"error": "exists", "login": login})
			return
		}
		s.lobbyError(w, err)
		return
	}
	send(w, 201, map[string]any{"users": out})
}

// target busca al usuario de la ruta.
func (s *Server) target(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u, err := s.st.User(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			fail(w, 404, "not_found")
		} else {
			s.lobbyError(w, err)
		}
		return u, false
	}
	return u, true
}

func (s *Server) adminEdit(w http.ResponseWriter, r *http.Request, _ person) {
	u, ok := s.target(w, r)
	if !ok {
		return
	}
	var q struct {
		Login, Name    string
		Admin, Blocked bool
	}
	if !read(w, r, &q) {
		return
	}
	u.Login, u.Name, u.Admin, u.Blocked = strings.TrimSpace(q.Login), cleanName(q.Name), q.Admin, q.Blocked
	if !loginRx.MatchString(u.Login) || u.Name == "" {
		fail(w, 400, "name")
		return
	}
	err := s.st.UpdateUser(u)
	if err == nil {
		s.live.cut(u.Player().ID)
	}
	s.done(w, err)
}

func (s *Server) adminPassword(w http.ResponseWriter, r *http.Request, _ person) {
	u, ok := s.target(w, r)
	if !ok {
		return
	}
	pass := auth.Provisional()
	if err := s.st.SetPassword(u.ID, auth.Hash(pass), true, ""); err != nil {
		s.lobbyError(w, err)
		return
	}
	s.live.cut(u.Player().ID)
	send(w, 200, map[string]string{"password": pass})
}

// adminLogout cierra todas sus sesiones y desvincula sus pantallas.
func (s *Server) adminLogout(w http.ResponseWriter, r *http.Request, _ person) {
	u, ok := s.target(w, r)
	if !ok {
		return
	}
	err := s.st.DropSessions(u.ID)
	s.live.cut(u.Player().ID)
	s.done(w, err)
}

func (s *Server) adminDelete(w http.ResponseWriter, r *http.Request, p person) {
	u, ok := s.target(w, r)
	if !ok {
		return
	}
	if u.ID == p.user.ID {
		fail(w, 409, "self")
		return
	}
	id := u.Player().ID
	if err := s.st.UpdateUser(store.User{ID: u.ID, Login: u.Login, Name: u.Name, Blocked: true}); err != nil { // que no empiece otra partida mientras tanto
		s.done(w, err)
		return
	}
	s.live.cut(id)
	err := s.l.Forget(func(x string) bool { return x == id }, store.Deleted)
	if err == nil {
		err = s.st.DeleteUser(u.ID)
	}
	s.done(w, err)
}

// adminKick echa ya a todos los invitados y cierra sus partidas.
func (s *Server) adminKick(w http.ResponseWriter, r *http.Request, _ person) {
	if err := s.st.DropGuests(time.Time{}); err != nil {
		s.lobbyError(w, err)
		return
	}
	guest := func(id string) bool { return strings.HasPrefix(id, "g") }
	s.live.cutIf(guest)
	s.done(w, s.l.Forget(guest, "Invitado"))
}

func (s *Server) adminClose(w http.ResponseWriter, r *http.Request, _ person) {
	s.done(w, s.l.Close(r.PathValue("id")))
}

func (s *Server) adminBackup(w http.ResponseWriter, r *http.Request, _ person) {
	dir, err := os.MkdirTemp("", "edu-chess-")
	if err != nil {
		s.lobbyError(w, err)
		return
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "copia.db")
	if err := s.st.Backup(path); err != nil {
		s.lobbyError(w, err)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		s.lobbyError(w, err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/vnd.sqlite3")
	w.Header().Set("Content-Disposition", `attachment; filename="edu-chess-`+time.Now().Format("2006-01-02")+`.db"`)
	io.Copy(w, f)
}
