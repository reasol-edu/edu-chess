package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/reasol-edu/edu-chess/internal/match"
)

func TestUsers(t *testing.T) {
	s, now := open(t, filepath.Join(t.TempDir(), "a.db")), time.UnixMilli(1e12)
	if yes, err := s.HasAdmin(); yes || err != nil {
		t.Fatal(yes, err)
	}
	list := []User{{Login: "marta", Name: "Marta", Pass: "x", Admin: true}, {Login: "leo", Name: "Leo", Pass: "y", Change: true}}
	if err := s.AddUsers(list, now); err != nil {
		t.Fatal(err)
	}
	if err := s.AddUsers([]User{{Login: "nuevo"}, {Login: "LEO"}}, now); !errors.Is(err, ErrLogin) {
		t.Fatal(err)
	}
	if all, _ := s.Users(); len(all) != 2 || all[0].Login != "leo" {
		t.Fatal("alta a medias", all)
	}
	marta, leo := list[0], list[1]
	if err := s.AddUsers([]User{{Login: "Íñigo"}}, now); err != nil {
		t.Fatal(err)
	}
	if u, err := s.UserByLogin("ÍÑIGO"); err != nil || u.Login != "íñigo" || !errors.Is(s.AddUsers([]User{{Login: "íÑigo"}}, now), ErrLogin) {
		t.Fatal("mayúsculas con tilde", u, err)
	}
	if u, err := s.UserByLogin("Leo"); err != nil || u.ID != leo.ID || !u.Change {
		t.Fatal(u, err)
	}
	marta.Admin = false
	if s.UpdateUser(marta) != ErrLastAdmin || s.DeleteUser(marta.ID) != ErrLastAdmin {
		t.Fatal("se queda sin administrador")
	}
	if yes, _ := s.HasAdmin(); !yes {
		t.Fatal("y encima lo hace")
	}

	// Sesiones
	for _, k := range [][2]string{{"a", ""}, {"b", ""}, {"p", "Salón"}} {
		if err := s.AddSession(leo.ID, k[0], k[1], now); err != nil {
			t.Fatal(err)
		}
	}
	if u, d, err := s.Session("p", now.Add(5000*time.Hour)); err != nil || u.ID != leo.ID || d != "Salón" || u.Devices != 1 {
		t.Fatal(u, d, err)
	}
	if _, _, err := s.Session("a", now.Add(5000*time.Hour)); err != ErrNotFound {
		t.Fatal("no caduca", err)
	}
	if err := s.SetPassword(leo.ID, "z", false, "b"); err != nil {
		t.Fatal(err)
	}
	_, _, ea := s.Session("a", now)
	u, _, eb := s.Session("b", now)
	_, _, ep := s.Session("p", now)
	if ea != ErrNotFound || eb != nil || ep != nil || u.Pass != "z" || u.Change {
		t.Fatal(ea, eb, ep)
	}
	d, _ := s.Devices(leo.ID)
	if len(d) != 1 || s.DropDevice(marta.ID, d[0].ID) != nil {
		t.Fatal(d)
	}
	if _, _, err := s.Session("p", now); err != nil {
		t.Fatal("otra persona la ha desvinculado")
	}
	s.DropDevice(leo.ID, d[0].ID)
	if _, _, err := s.Session("p", now); err != ErrNotFound {
		t.Fatal(err)
	}
	leo.Blocked = true
	if s.UpdateUser(leo) != nil {
		t.Fatal()
	}
	if _, _, err := s.Session("b", now); err != ErrNotFound {
		t.Fatal("bloqueado y dentro")
	}

	// Borrado: sus partidas quedan sin su nombre
	r := match.Record{ID: "p", Phase: match.Over, Creator: leo.Player(), Players: [2]match.Player{leo.Player(), list[0].Player()}, Plies: []match.Ply{{UCI: "e2e4"}}, Ended: now}
	if err := s.SaveGame(r); err != nil {
		t.Fatal(err)
	}
	if h, err := s.History(leo.Player().ID, time.Time{}, 10); err != nil || len(h) != 1 || h[0].Moves != 1 {
		t.Fatal(h, err)
	}
	if err := s.DeleteUser(leo.ID); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.Game("p"); g.Players[0].Name != Deleted || g.Players[0].ID != "" || g.Players[1].Name != "Marta" {
		t.Fatalf("%+v", g)
	}
	again := []User{{Login: "leo", Name: "Leo"}}
	if s.AddUsers(again, now) != nil || again[0].ID <= leo.ID {
		t.Fatal("hereda el número")
	}
}

func TestGuestsExpire(t *testing.T) {
	s, now := open(t, filepath.Join(t.TempDir(), "a.db")), time.UnixMilli(1e12)
	a, _ := s.AddGuest("Ana", "a", now)
	s.AddGuest("Luis", "l", now)
	s.SaveGame(match.Record{ID: "p", Phase: match.Playing, Players: [2]match.Player{a, {}}})
	if err := s.DropGuests(now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Guest("a", now); err != nil {
		t.Fatal("tenía una partida a medias", err)
	}
	if n, _ := s.CountGuests(); n != 1 {
		t.Fatal(n)
	}
	s.DropGuests(time.Time{})
	if b, _ := s.AddGuest("Eva", "e", now); b.ID == a.ID || b.ID == "g2" {
		t.Fatal("hereda las partidas de otro", b)
	}
}

func TestSettingsAndBackup(t *testing.T) {
	dir := t.TempDir()
	s := open(t, filepath.Join(dir, "a.db"))
	c, err := s.Settings()
	if err != nil || c.Guests || c.Cuts != match.DefaultCuts {
		t.Fatal(c, err)
	}
	c.Guests, c.Name, c.Cuts.Limit = true, "Colegio", 0
	if err := s.SetSettings(c); err != nil {
		t.Fatal(err)
	}
	if err := s.Backup(filepath.Join(dir, "copia.db")); err != nil {
		t.Fatal(err)
	}
	if d, err := open(t, filepath.Join(dir, "copia.db")).Settings(); err != nil || d != c {
		t.Fatal(d, err)
	}
}
