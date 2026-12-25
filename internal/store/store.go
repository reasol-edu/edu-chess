// Package store guarda invitados y partidas en un archivo SQLite.
package store

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/reasol-edu/edu-chess/internal/match"
)

var ErrNotFound = errors.New("no existe")

// Cada paso lleva la base de datos de una versión a la siguiente. No se cambia uno ya publicado: se añade otro.
var steps = []string{`
CREATE TABLE guests (
	id      INTEGER PRIMARY KEY,
	name    TEXT NOT NULL,
	token   BLOB NOT NULL UNIQUE,   -- resumen SHA-256 de la clave, nunca la clave
	created INTEGER NOT NULL,
	seen    INTEGER NOT NULL
) STRICT;
CREATE TABLE games (
	id            TEXT PRIMARY KEY,
	phase         INTEGER NOT NULL,
	creator       TEXT NOT NULL, creator_name TEXT NOT NULL, creator_guest INTEGER NOT NULL,
	color         INTEGER NOT NULL,
	minutes       INTEGER NOT NULL,
	white         TEXT NOT NULL, white_name TEXT NOT NULL, white_guest INTEGER NOT NULL,
	black         TEXT NOT NULL, black_name TEXT NOT NULL, black_guest INTEGER NOT NULL,
	winner        INTEGER NOT NULL,
	reason        TEXT NOT NULL,
	v             INTEGER NOT NULL,
	left_w        INTEGER NOT NULL, left_b INTEGER NOT NULL,
	created       INTEGER NOT NULL, started INTEGER NOT NULL, ended INTEGER NOT NULL
) STRICT;
CREATE INDEX games_live ON games (phase) WHERE phase < 2;
CREATE TABLE moves (
	game TEXT NOT NULL REFERENCES games (id) ON DELETE CASCADE,
	n    INTEGER NOT NULL,
	uci  TEXT NOT NULL,
	left INTEGER NOT NULL,          -- ms que le quedaban a quien la jugó
	PRIMARY KEY (game, n)
) STRICT, WITHOUT ROWID;
`, `
ALTER TABLE games ADD COLUMN watch     INTEGER NOT NULL DEFAULT 0;
ALTER TABLE games ADD COLUMN play      INTEGER NOT NULL DEFAULT 2;
ALTER TABLE games ADD COLUMN code      TEXT NOT NULL DEFAULT '';
ALTER TABLE games ADD COLUMN cut_grace INTEGER NOT NULL DEFAULT 60;       -- segundos
ALTER TABLE games ADD COLUMN cut_claim INTEGER NOT NULL DEFAULT 604800;
ALTER TABLE games ADD COLUMN cut_void  INTEGER NOT NULL DEFAULT 2592000;
ALTER TABLE games ADD COLUMN cut_limit INTEGER NOT NULL DEFAULT 3;
ALTER TABLE games ADD COLUMN gone_w    INTEGER NOT NULL DEFAULT 0;
ALTER TABLE games ADD COLUMN gone_b    INTEGER NOT NULL DEFAULT 0;
ALTER TABLE games ADD COLUMN lost_w    INTEGER NOT NULL DEFAULT 0;
ALTER TABLE games ADD COLUMN lost_b    INTEGER NOT NULL DEFAULT 0;
`, `
-- AUTOINCREMENT: que nadie herede el número, ni las partidas, de alguien borrado
CREATE TABLE guests2 (
	id      INTEGER PRIMARY KEY AUTOINCREMENT,
	name    TEXT NOT NULL,
	token   BLOB NOT NULL UNIQUE,
	created INTEGER NOT NULL,
	seen    INTEGER NOT NULL
) STRICT;
INSERT INTO guests2 SELECT * FROM guests;
DROP TABLE guests;
ALTER TABLE guests2 RENAME TO guests;
CREATE TABLE users (
	id      INTEGER PRIMARY KEY AUTOINCREMENT,
	login   TEXT NOT NULL UNIQUE COLLATE NOCASE,
	name    TEXT NOT NULL,
	pass    TEXT NOT NULL,
	admin   INTEGER NOT NULL,
	blocked INTEGER NOT NULL,
	change  INTEGER NOT NULL,       -- tiene que cambiar la contraseña
	created INTEGER NOT NULL,
	seen    INTEGER NOT NULL
) STRICT;
CREATE TABLE sessions (
	token   BLOB NOT NULL UNIQUE,   -- resumen SHA-256
	user    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	device  TEXT NOT NULL,          -- nombre de la pantalla; vacío, un navegador
	created INTEGER NOT NULL,
	seen    INTEGER NOT NULL
) STRICT;
CREATE INDEX sessions_user ON sessions (user);
CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL) STRICT;
CREATE INDEX games_white ON games (white, ended);
CREATE INDEX games_black ON games (black, ended);
`}

type Store struct {
	db   *sql.DB
	path string
}

// Open abre o crea la base de datos. Se niega si la ha usado un programa más nuevo.
func Open(path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	p := filepath.ToSlash(abs)
	if p[0] != '/' { // C:/…
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_pragma=foreign_keys(1)&_txlock=immediate"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite solo admite una escritura a la vez, y aquí casi todo son escrituras cortas
	s := &Store{db, abs}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	var v int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v > len(steps) {
		return fmt.Errorf("la base de datos es de una versión más nueva del programa (%d; esta entiende hasta la %d)", v, len(steps))
	}
	if v > 0 && v < len(steps) { // antes de convertir nada, una copia
		if err := s.Backup(fmt.Sprintf("%s.antes-de-v%d-%d", s.path, len(steps), time.Now().Unix())); err != nil {
			return err
		}
	}
	for ; v < len(steps); v++ {
		err := s.tx(func(tx *sql.Tx) error {
			if _, err := tx.Exec(steps[v]); err != nil {
				return err
			}
			_, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", v+1))
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) tx(f func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func ms(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func when(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return time.UnixMilli(v)
}

// ── Invitados ────────────────────────────────────────────────────────────

func sum(token string) []byte { h := sha256.Sum256([]byte(token)); return h[:] }

func guest(id int64, name string) match.Player {
	return match.Player{ID: fmt.Sprintf("g%d", id), Name: name, Guest: true}
}

func (s *Store) AddGuest(name, token string, now time.Time) (match.Player, error) {
	r, err := s.db.Exec("INSERT INTO guests (name, token, created, seen) VALUES (?, ?, ?, ?)", name, sum(token), ms(now), ms(now))
	if err != nil {
		return match.Player{}, err
	}
	id, err := r.LastInsertId()
	return guest(id, name), err
}

// Guest busca a quién pertenece una clave y apunta que se ha pasado (como mucho, una vez por hora).
func (s *Store) Guest(token string, now time.Time) (match.Player, error) {
	var id, seen int64
	var name string
	err := s.db.QueryRow("SELECT id, name, seen FROM guests WHERE token = ?", sum(token)).Scan(&id, &name, &seen)
	if errors.Is(err, sql.ErrNoRows) {
		return match.Player{}, ErrNotFound
	}
	if err == nil && now.Sub(when(seen)) > time.Hour {
		_, err = s.db.Exec("UPDATE guests SET seen = ? WHERE id = ?", ms(now), id)
	}
	return guest(id, name), err
}

func (s *Store) DropGuest(token string) error {
	_, err := s.db.Exec("DELETE FROM guests WHERE token = ?", sum(token))
	return err
}

// ── Partidas ─────────────────────────────────────────────────────────────

const columns = `id, phase, creator, creator_name, creator_guest, color, minutes, white, white_name, white_guest, black, black_name, black_guest,
	winner, reason, v, left_w, left_b, created, started, ended, watch, play, code, cut_grace, cut_claim, cut_void, cut_limit, gone_w, gone_b, lost_w, lost_b`

func secs(d time.Duration) int64 { return int64(d / time.Second) }

// SaveGame guarda la partida tal como está. De las jugadas solo toca las que han cambiado al final de la lista.
func (s *Store) SaveGame(r match.Record) error {
	return s.tx(func(tx *sql.Tx) error {
		w, b := r.Players[0], r.Players[1]
		c := r.Cuts
		_, err := tx.Exec("INSERT INTO games ("+columns+") VALUES (?"+strings.Repeat(",?", strings.Count(columns, ","))+`) ON CONFLICT (id) DO UPDATE SET
			phase=excluded.phase, white=excluded.white, white_name=excluded.white_name, white_guest=excluded.white_guest,
			black=excluded.black, black_name=excluded.black_name, black_guest=excluded.black_guest, winner=excluded.winner, reason=excluded.reason,
			v=excluded.v, left_w=excluded.left_w, left_b=excluded.left_b, started=excluded.started, ended=excluded.ended,
			gone_w=excluded.gone_w, gone_b=excluded.gone_b, lost_w=excluded.lost_w, lost_b=excluded.lost_b`,
			r.ID, r.Phase, r.Creator.ID, r.Creator.Name, r.Creator.Guest, r.Color, r.Minutes, w.ID, w.Name, w.Guest, b.ID, b.Name, b.Guest, r.Winner, r.Reason, r.V,
			r.Left[0].Milliseconds(), r.Left[1].Milliseconds(), ms(r.Created), ms(r.Started), ms(r.Ended),
			r.Watch, r.Play, r.Code, secs(c.Grace), secs(c.Claim), secs(c.Void), c.Limit, ms(r.Gone[0]), ms(r.Gone[1]), r.Lost[0], r.Lost[1])
		if err != nil {
			return err
		}
		// Entre dos guardados cambia, como mucho, la última jugada (o se quitan una o dos)
		from := max(len(r.Plies)-1, 0)
		if _, err := tx.Exec("DELETE FROM moves WHERE game = ? AND n >= ?", r.ID, from); err != nil {
			return err
		}
		for i := from; i < len(r.Plies); i++ {
			if _, err := tx.Exec("INSERT INTO moves VALUES (?,?,?,?)", r.ID, i, r.Plies[i].UCI, r.Plies[i].Left.Milliseconds()); err != nil {
				return err
			}
		}
		var n int
		if err := tx.QueryRow("SELECT count(*) FROM moves WHERE game = ?", r.ID).Scan(&n); err != nil {
			return err
		}
		if n != len(r.Plies) {
			return fmt.Errorf("partida %s: %d jugadas guardadas y son %d", r.ID, n, len(r.Plies))
		}
		return nil
	})
}

func (s *Store) DeleteGame(id string) error {
	_, err := s.db.Exec("DELETE FROM games WHERE id = ?", id)
	return err
}

func (s *Store) load(where string, args ...any) ([]match.Record, error) {
	rows, err := s.db.Query("SELECT "+columns+" FROM games WHERE "+where, args...)
	if err != nil {
		return nil, err
	}
	var out []match.Record
	for rows.Next() {
		var r match.Record
		w, b := &r.Players[0], &r.Players[1]
		var lw, lb, created, started, ended, grace, claim, void, gw, gb int64
		if err := rows.Scan(&r.ID, &r.Phase, &r.Creator.ID, &r.Creator.Name, &r.Creator.Guest, &r.Color, &r.Minutes, &w.ID, &w.Name, &w.Guest, &b.ID, &b.Name, &b.Guest,
			&r.Winner, &r.Reason, &r.V, &lw, &lb, &created, &started, &ended,
			&r.Watch, &r.Play, &r.Code, &grace, &claim, &void, &r.Cuts.Limit, &gw, &gb, &r.Lost[0], &r.Lost[1]); err != nil {
			rows.Close()
			return nil, err
		}
		r.Left = [2]time.Duration{time.Duration(lw) * time.Millisecond, time.Duration(lb) * time.Millisecond}
		r.Created, r.Started, r.Ended = when(created), when(started), when(ended)
		r.Cuts.Grace, r.Cuts.Claim, r.Cuts.Void = time.Duration(grace)*time.Second, time.Duration(claim)*time.Second, time.Duration(void)*time.Second
		r.Gone = [2]time.Time{when(gw), when(gb)}
		out = append(out, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Plies, err = s.plies(out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Store) plies(id string) (out []match.Ply, err error) {
	rows, err := s.db.Query("SELECT uci, left FROM moves WHERE game = ? ORDER BY n", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p match.Ply
		var l int64
		if err := rows.Scan(&p.UCI, &l); err != nil {
			return nil, err
		}
		p.Left = time.Duration(l) * time.Millisecond
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) Game(id string) (match.Record, error) {
	g, err := s.load("id = ?", id)
	if err == nil && len(g) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return match.Record{}, err
	}
	return g[0], nil
}

// Live devuelve las que no han acabado.
func (s *Store) Live() ([]match.Record, error) { return s.load("phase < 2") }
