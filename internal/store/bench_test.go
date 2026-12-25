package store

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/reasol-edu/edu-chess/internal/match"
)

func BenchmarkSaveMove(b *testing.B) {
	s, err := Open(filepath.Join(b.TempDir(), "a.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	r := match.Record{ID: "p", Phase: match.Playing}
	for i := range b.N {
		if i%200 == 0 {
			r.Plies = nil
			r.ID += "x"
		}
		r.Plies = append(r.Plies, match.Ply{UCI: "e2e4", Left: time.Second})
		if err := s.SaveGame(r); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGuest(b *testing.B) {
	s, _ := Open(filepath.Join(b.TempDir(), "a.db"))
	defer s.Close()
	s.AddGuest("Ana", "k", time.Now())
	for range b.N {
		if _, err := s.Guest("k", time.Now()); err != nil {
			b.Fatal(err)
		}
	}
}
