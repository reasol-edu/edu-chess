package main

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/reasol-edu/edu-chess/internal/store"
)

func TestBackups(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "a.db")
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.Local)
	for i := range 10 {
		for range 2 {
			if err := backup(st, filepath.Join(dir, "copias"), now.AddDate(0, 0, i)); err != nil {
				t.Fatal(err)
			}
		}
	}
	list, _ := os.ReadDir(filepath.Join(dir, "copias"))
	if len(list) != copies || list[0].Name() != "edu-chess-2026-12-31.db" || list[6].Name() != "edu-chess-2027-01-06.db" {
		t.Fatal(list)
	}
	// Recuperar el acceso
	if reset(db, "nadie") == nil {
		t.Fatal()
	}
	u := []store.User{{Login: "marta", Name: "Marta", Pass: "x"}}
	if err := st.AddUsers(u, now); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if err := reset(db, "Marta"); err != nil {
		t.Fatal(err)
	}
	if st, err = store.Open(db); err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if m, _ := st.UserByLogin("marta"); !m.Admin || !m.Change || m.Pass == "x" {
		t.Fatalf("%+v", m)
	}
}

func TestURLs(t *testing.T) {
	for _, c := range []struct {
		addr, domain string
		tls          bool
		want         string
	}{
		{"0.0.0.0:8080", "", false, "http://localhost:8080"},
		{"127.0.0.1:80", "", false, "http://127.0.0.1"},
		{"0.0.0.0:443", "ajedrez.example", true, "https://ajedrez.example"},
		{"[::1]:8443", "", true, "https://[::1]:8443"},
	} {
		a, err := net.ResolveTCPAddr("tcp", c.addr)
		if err != nil {
			t.Fatal(err)
		}
		if u := urls(a, c.domain, c.tls); u[0] != c.want {
			t.Errorf("%+v: %v", c, u)
		}
	}
}

func TestEncryption(t *testing.T) {
	for _, c := range []struct {
		o    options
		addr string
		bad  bool
	}{
		{options{}, ":8080", false},
		{options{addr: ":9"}, ":9", false},
		{options{domain: "x.example"}, ":443", false},
		{options{domain: "x.example", cert: "a"}, "", true},
		{options{cert: "no-existe", key: "tampoco"}, "", true},
	} {
		e, err := encryption(&c.o)
		if (err != nil) != c.bad || !c.bad && (c.o.addr != c.addr || (e.challenge != nil) != (c.o.domain != "")) {
			t.Errorf("%+v %v", c, err)
		}
	}
}
