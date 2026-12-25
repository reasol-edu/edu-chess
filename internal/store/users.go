package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/reasol-edu/edu-chess/internal/match"
)

var (
	ErrLogin     = errors.New("ese nombre de acceso ya existe")
	ErrLastAdmin = errors.New("tiene que quedar un administrador")
)

type User struct {
	ID      int64
	Login   string
	Name    string // el que se ve al jugar
	Pass    string // Argon2id
	Admin   bool
	Blocked bool
	Change  bool // tiene que cambiar la contraseña
	Seen    time.Time
	Devices int
}

func (u User) Player() match.Player {
	return match.Player{ID: "u" + strconv.FormatInt(u.ID, 10), Name: u.Name}
}

const userColumns = "id, login, name, pass, admin, blocked, change, seen, (SELECT count(*) FROM sessions WHERE user = users.id AND device <> '')"

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	var seen int64
	err := row.Scan(&u.ID, &u.Login, &u.Name, &u.Pass, &u.Admin, &u.Blocked, &u.Change, &seen, &u.Devices)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	u.Seen = when(seen)
	return u, err
}

// Users devuelve todos, por orden alfabético.
func (s *Store) Users() ([]User, error) {
	rows, err := s.db.Query("SELECT " + userColumns + " FROM users ORDER BY login COLLATE NOCASE")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// lower: los nombres de acceso se guardan en minúsculas, porque NOCASE no sabe que Ñ y ñ son la misma letra.
func lower(login string) string { return strings.ToLower(login) }

func (s *Store) UserByLogin(login string) (User, error) {
	return scanUser(s.db.QueryRow("SELECT "+userColumns+" FROM users WHERE login = ?", lower(login)))
}

func (s *Store) User(id int64) (User, error) {
	return scanUser(s.db.QueryRow("SELECT "+userColumns+" FROM users WHERE id = ?", id))
}

func (s *Store) HasAdmin() (yes bool, err error) {
	err = s.db.QueryRow("SELECT EXISTS (SELECT 1 FROM users WHERE admin AND NOT blocked)").Scan(&yes)
	return
}

func taken(err error) error {
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed: users.login") {
		return ErrLogin
	}
	return err
}

// AddUsers da de alta a varios, o a ninguno si alguno no puede ser.
func (s *Store) AddUsers(list []User, now time.Time) error {
	return s.tx(func(tx *sql.Tx) error {
		for i := range list {
			u := &list[i]
			u.Login = lower(u.Login)
			r, err := tx.Exec("INSERT INTO users (login, name, pass, admin, blocked, change, created, seen) VALUES (?,?,?,?,0,?,?,0)", u.Login, u.Name, u.Pass, u.Admin, u.Change, ms(now))
			if err != nil {
				if err = taken(err); err == ErrLogin {
					return fmt.Errorf("%w: %s", err, u.Login)
				}
				return err
			}
			if u.ID, err = r.LastInsertId(); err != nil {
				return err
			}
		}
		return nil
	})
}

// UpdateUser cambia todo menos la contraseña.
func (s *Store) UpdateUser(u User) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE users SET login=?, name=?, admin=?, blocked=? WHERE id=?", lower(u.Login), u.Name, u.Admin, u.Blocked, u.ID); err != nil {
			return taken(err)
		}
		if u.Blocked {
			if _, err := tx.Exec("DELETE FROM sessions WHERE user = ?", u.ID); err != nil {
				return err
			}
		}
		return oneAdmin(tx)
	})
}

func oneAdmin(tx *sql.Tx) error {
	var yes bool
	if err := tx.QueryRow("SELECT EXISTS (SELECT 1 FROM users WHERE admin AND NOT blocked)").Scan(&yes); err != nil {
		return err
	}
	if !yes {
		return ErrLastAdmin
	}
	return nil
}

// SetPassword cambia la contraseña y cierra todas las sesiones, menos la de `keep` y las de las pantallas.
func (s *Store) SetPassword(id int64, hash string, change bool, keep string) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE users SET pass = ?, change = ? WHERE id = ?", hash, change, id); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM sessions WHERE user = ? AND device = '' AND token <> ?", id, sum(keep))
		return err
	})
}

// DeleteUser lo borra. En sus partidas queda como «Eliminado».
func (s *Store) DeleteUser(id int64) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM users WHERE id = ?", id); err != nil {
			return err
		}
		if err := forget(tx, User{ID: id}.Player().ID); err != nil {
			return err
		}
		return oneAdmin(tx)
	})
}

const Deleted = "Eliminado"

func forget(tx *sql.Tx, player string) error {
	for _, side := range []string{"creator", "white", "black"} {
		if _, err := tx.Exec("UPDATE games SET "+side+" = '', "+side+"_name = ? WHERE "+side+" = ?", Deleted, player); err != nil {
			return err
		}
	}
	return nil
}

// ── Sesiones y pantallas ─────────────────────────────────────────────────

const sessionLife = 180 * 24 * time.Hour // sin usarla

// AddSession abre una sesión. `device` es el nombre de la pantalla, o "" si es un navegador.
func (s *Store) AddSession(user int64, token, device string, now time.Time) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM sessions WHERE device = '' AND seen < ?", ms(now.Add(-sessionLife))); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE users SET seen = ? WHERE id = ?", ms(now), user); err != nil {
			return err
		}
		_, err := tx.Exec("INSERT INTO sessions (token, user, device, created, seen) VALUES (?,?,?,?,?)", sum(token), user, device, ms(now), ms(now))
		return err
	})
}

// Session busca de quién es una clave. Las pantallas no caducan: se desvinculan.
func (s *Store) Session(token string, now time.Time) (u User, device string, err error) {
	var id, seen int64
	err = s.db.QueryRow("SELECT user, device, seen FROM sessions WHERE token = ?", sum(token)).Scan(&id, &device, &seen)
	if errors.Is(err, sql.ErrNoRows) || err == nil && device == "" && now.Sub(when(seen)) > sessionLife {
		return u, "", ErrNotFound
	}
	if err != nil {
		return u, "", err
	}
	if u, err = s.User(id); err != nil {
		return u, "", err
	}
	if u.Blocked {
		return User{}, "", ErrNotFound
	}
	if now.Sub(when(seen)) > time.Hour {
		if _, err = s.db.Exec("UPDATE sessions SET seen = ? WHERE token = ?", ms(now), sum(token)); err == nil {
			_, err = s.db.Exec("UPDATE users SET seen = ? WHERE id = ?", ms(now), id)
		}
	}
	return u, device, err
}

func (s *Store) DropSession(token string) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE token = ?", sum(token))
	return err
}

// DropSessions cierra todas las de un usuario, pantallas incluidas.
func (s *Store) DropSessions(user int64) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE user = ?", user)
	return err
}

type Device struct {
	ID   int64
	Name string
	Seen time.Time
}

func (s *Store) Devices(user int64) ([]Device, error) {
	rows, err := s.db.Query("SELECT rowid, device, seen FROM sessions WHERE user = ? AND device <> '' ORDER BY created", user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Device{}
	for rows.Next() {
		var d Device
		var seen int64
		if err := rows.Scan(&d.ID, &d.Name, &seen); err != nil {
			return nil, err
		}
		d.Seen = when(seen)
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) DropDevice(user, id int64) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE user = ? AND rowid = ? AND device <> ''", user, id)
	return err
}

// ── Invitados ────────────────────────────────────────────────────────────

func (s *Store) CountGuests() (n int, err error) {
	err = s.db.QueryRow("SELECT count(*) FROM guests").Scan(&n)
	return
}

// DropGuests borra a los que no han venido desde `before` y no tienen partidas a medias. Con cero, a todos.
func (s *Store) DropGuests(before time.Time) error {
	return s.tx(func(tx *sql.Tx) error {
		where := "1"
		if !before.IsZero() {
			where = fmt.Sprintf("seen < %d AND NOT EXISTS (SELECT 1 FROM games WHERE phase < 2 AND 'g' || guests.id IN (creator, white, black))", ms(before))
		}
		_, err := tx.Exec("DELETE FROM guests WHERE " + where)
		return err
	})
}

// ── Ajustes ──────────────────────────────────────────────────────────────

type Settings struct {
	Name   string // el del servidor
	Guests bool   // se admiten invitados
	Cuts   match.Cuts
}

func (s *Store) Settings() (Settings, error) {
	c := Settings{Name: "edu-chess", Cuts: match.DefaultCuts}
	var v string
	err := s.db.QueryRow("SELECT value FROM settings WHERE key = 'main'").Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(v), &c)
	}
	return c, err
}

func (s *Store) SetSettings(c Settings) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT INTO settings VALUES ('main', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", string(b))
	return err
}

// ── Historial y copias ───────────────────────────────────────────────────

type Past struct {
	ID      string
	Names   [2]string
	Players [2]string
	Winner  match.Side
	Reason  string
	Moves   int
	Ended   time.Time
}

// History devuelve las partidas acabadas de alguien, de la última a la primera, a partir de `before`.
func (s *Store) History(player string, before time.Time, n int) ([]Past, error) {
	limit := ms(before)
	if limit == 0 {
		limit = 1 << 62
	}
	rows, err := s.db.Query(`SELECT id, white_name, black_name, white, black, winner, reason, (SELECT count(*) FROM moves WHERE game = games.id), ended FROM games
		WHERE phase = 2 AND (white = ?1 OR black = ?1) AND ended < ?2 AND EXISTS (SELECT 1 FROM moves WHERE game = games.id) ORDER BY ended DESC LIMIT ?3`, player, limit, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Past{}
	for rows.Next() {
		var p Past
		var ended int64
		if err := rows.Scan(&p.ID, &p.Names[0], &p.Names[1], &p.Players[0], &p.Players[1], &p.Winner, &p.Reason, &p.Moves, &ended); err != nil {
			return nil, err
		}
		p.Ended = when(ended)
		out = append(out, p)
	}
	return out, rows.Err()
}

// Backup deja una copia completa en un archivo que no debe existir.
func (s *Store) Backup(path string) error {
	_, err := s.db.Exec("VACUUM INTO ?", path)
	return err
}
