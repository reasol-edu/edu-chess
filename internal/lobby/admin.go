package lobby

import (
	"cmp"
	"slices"

	"github.com/reasol-edu/edu-chess/internal/match"
)

// Lo que solo puede hacer el administrador.

type AdminRow struct {
	ID    string      `json:"id"`
	Phase match.Phase `json:"ph"`
	Names []string    `json:"names"`
	N     int         `json:"n"`
	Hold  bool        `json:"hold"`
	Since int64       `json:"since"` // ms
}

// All devuelve todas las partidas sin acabar, privadas incluidas.
func (l *Lobby) All() []AdminRow {
	now, out := l.now(), []AdminRow{}
	for _, t := range l.all() {
		t.mu.Lock()
		if m := t.m; !t.dead && m.Phase() != match.Over {
			r := AdminRow{ID: m.ID(), Phase: m.Phase(), Names: []string{m.Creator().Name}, N: m.Game().Plies(), Hold: m.Suspended(now), Since: m.Created().UnixMilli()}
			if m.Phase() == match.Playing {
				p := m.Players()
				r.Names = []string{p[0].Name, p[1].Name}
			}
			out = append(out, r)
		}
		t.mu.Unlock()
	}
	slices.SortFunc(out, func(a, b AdminRow) int { return cmp.Or(cmp.Compare(b.Since, a.Since), cmp.Compare(a.ID, b.ID)) })
	return out
}

// Playing: tiene alguna partida sin acabar.
func (l *Lobby) Playing(id string) bool {
	for _, t := range l.all() {
		t.mu.Lock()
		yes := !t.dead && t.m.Phase() != match.Over && t.m.Has(id)
		t.mu.Unlock()
		if yes {
			return true
		}
	}
	return false
}

// Close cierra una partida sin resultado, o la retira si aún buscaba rival.
func (l *Lobby) Close(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.tables[id]
	if t == nil {
		return ErrNotFound
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return l.end(t)
}

// end la acaba como sea. Con los dos cerrojos cogidos.
func (l *Lobby) end(t *table) error {
	id := t.m.ID()
	if t.m.Phase() == match.Waiting {
		if err := l.st.DeleteGame(id); err != nil {
			return err
		}
		t.dead = true
		delete(l.tables, id)
	} else {
		now := l.now()
		before := t.m.Record()
		if t.m.Close(now) && !t.save(l, before, now) {
			return errSave
		}
	}
	wake(t.subs)
	wake(l.subs)
	return nil
}

// Forget cierra las partidas a medias de quien diga `who` y le quita el nombre de las que hay en memoria.
func (l *Lobby) Forget(who func(id string) bool, name string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, t := range l.tables {
		t.mu.Lock()
		err := l.forget(t, who, name)
		t.mu.Unlock()
		if err != nil {
			return err
		}
	}
	return nil
}

func (l *Lobby) forget(t *table, who func(string) bool, name string) error {
	p := t.m.Players()
	for _, id := range []string{t.m.Creator().ID, p[0].ID, p[1].ID} {
		if id == "" || !who(id) {
			continue
		}
		if t.m.Phase() != match.Over {
			if err := l.end(t); err != nil {
				return err
			}
		}
		t.m.Forget(id, name)
		wake(t.subs)
	}
	return nil
}

// PGN devuelve la partida para otros programas.
func (l *Lobby) PGN(id string, p match.Player, event string) (string, error) {
	t, err := l.table(id, p, true)
	if err != nil {
		return "", err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.m.PGN(event), nil
}
