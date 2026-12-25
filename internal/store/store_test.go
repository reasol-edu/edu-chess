package store

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/reasol-edu/edu-chess/internal/match"
)

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestGuests(t *testing.T) {
	path := filepath.Join(t.TempDir(), "con espacios y ñ.db")
	s, now := open(t, path), time.UnixMilli(5000)
	p, err := s.AddGuest("Ana", "clave", now)
	if err != nil || !p.Guest || p.Name != "Ana" {
		t.Fatal(p, err)
	}
	if q, err := s.Guest("clave", now.Add(2*time.Hour)); err != nil || q != p {
		t.Fatal(q, err)
	}
	if _, err := s.Guest("otra", now); err != ErrNotFound {
		t.Fatal(err)
	}
	s.Close()
	s = open(t, path)
	if q, err := s.Guest("clave", now); err != nil || q != p {
		t.Fatal("no sobrevive a cerrar", q, err)
	}
	if s.DropGuest("clave") != nil {
		t.Fatal()
	}
	if _, err := s.Guest("clave", now); err != ErrNotFound {
		t.Fatal(err)
	}
}

func TestGames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	s := open(t, path)
	left := time.Minute
	r := match.Record{ID: "p1", Phase: match.Waiting, Creator: match.Player{ID: "g1", Name: "Ana", Guest: true}, Options: match.Options{Color: match.WantBlack, Minutes: 5, Watch: match.Users, Play: match.Everyone, Code: "abc", Cuts: match.DefaultCuts}, Winner: match.Nobody, Created: time.UnixMilli(1000)}
	check := func(what string) {
		t.Helper()
		if err := s.SaveGame(r); err != nil {
			t.Fatal(what, err)
		}
		if g, err := s.Game("p1"); err != nil || !reflect.DeepEqual(g, r) {
			t.Fatalf("%s: %v\n%+v\n%+v", what, err, g, r)
		}
	}
	check("esperando")
	r.Phase, r.Started, r.V = match.Playing, time.UnixMilli(2000), 1
	r.Players = [2]match.Player{{ID: "g2", Name: "Luis", Guest: true}, r.Creator}
	r.Left = [2]time.Duration{left, 2 * left}
	r.Gone[1], r.Lost = time.UnixMilli(2500), [2]int{1, 2}
	check("empezada")
	for _, u := range []string{"e2e4", "e7e5", "g1f3"} {
		r.Plies = append(r.Plies, match.Ply{UCI: u, Left: left})
		check(u)
	}
	r.Plies = r.Plies[:1]
	check("deshacer dos")
	r.Plies = append(r.Plies, match.Ply{UCI: "d7d5", Left: left})
	check("otro camino")
	r.Plies = nil
	r.Plies = append(r.Plies, match.Ply{UCI: "d2d4", Left: left})
	check("deshacer y otra primera")
	if live, err := s.Live(); err != nil || len(live) != 1 {
		t.Fatal(live, err)
	}
	r.Phase, r.Winner, r.Reason, r.Ended = match.Over, match.Black, match.ByTime, time.UnixMilli(9000)
	check("acabada")
	if live, _ := s.Live(); len(live) != 0 {
		t.Fatal(live)
	}
	r.Plies = append(r.Plies, match.Ply{UCI: "a7a6"}, match.Ply{UCI: "a2a3"})
	if s.SaveGame(r) == nil {
		t.Fatal("se traga un hueco en las jugadas")
	}
	if g, _ := s.Game("p1"); len(g.Plies) != 1 {
		t.Fatal("y encima lo deja a medias")
	}
	if s.DeleteGame("p1") != nil {
		t.Fatal()
	}
	if _, err := s.Game("p1"); err != ErrNotFound {
		t.Fatal(err)
	}
	if p, _ := s.plies("p1"); len(p) != 0 {
		t.Fatal("quedan jugadas sueltas")
	}
}

// Una base de datos de la primera versión se convierte sin perder nada
func TestMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	all := steps
	steps = steps[:1]
	s, err := Open(path)
	steps = all
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("INSERT INTO games VALUES ('p',1,'g1','Ana',1,0,5,'g1','Ana',1,'g2','Luis',1,-1,'',1,1000,2000,1,2,0); INSERT INTO moves VALUES ('p',0,'e2e4',1000)"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	g, err := open(t, path).Game("p")
	if err != nil || len(g.Plies) != 1 || g.Cuts != match.DefaultCuts || g.Play != match.Everyone || g.Left[1] != 2*time.Second {
		t.Fatalf("%v %+v", err, g)
	}
}

func TestNewerDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	s := open(t, path)
	if _, err := s.db.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "más nueva") {
		t.Fatal(err)
	}
}
