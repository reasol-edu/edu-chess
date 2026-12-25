package match

import (
	"strings"
	"testing"
	"time"
)

type table struct {
	t   *testing.T
	m   *Match
	now time.Time
}

var ana, luis = Player{ID: "a", Name: "Ana", Guest: true}, Player{ID: "l", Name: "Luis", Guest: true}

func opts(c Color, minutes int) Options {
	return Options{Color: c, Minutes: minutes, Play: Everyone, Cuts: DefaultCuts}
}

func sit(t *testing.T, minutes int) *table {
	x := &table{t: t, now: time.Unix(1000, 0)}
	x.m = New("p1", ana, opts(WantWhite, minutes), x.now)
	x.m.Connect("a", x.now)
	if r := x.m.Join(luis, false, x.now); r != OK {
		t.Fatal(r)
	}
	x.m.Connect("l", x.now)
	return x
}

// pass deja correr el tiempo; dan señales los que se diga
func (x *table) pass(d time.Duration, alive string) {
	for end := x.now.Add(d); x.now.Before(end); {
		x.now = x.now.Add(500 * time.Millisecond)
		for _, id := range alive {
			x.m.Heard(string(id), false, x.now)
		}
		x.m.Tick(x.now)
	}
}

func (x *table) do(id, what, move string) Reply {
	r, _ := x.m.Do(id, Order{Do: what, V: x.m.r.V, Move: move}, x.now)
	return r
}

func (x *table) play(moves string) {
	x.t.Helper()
	for i, u := range strings.Fields(moves) {
		id := "al"[(x.m.g.Plies())%2 : x.m.g.Plies()%2+1]
		if r := x.do(id, "move", u); r != OK {
			x.t.Fatalf("jugada %d %s: %s", i, u, r)
		}
	}
}

func (x *table) left(s Side) int { return int(x.m.left(s, x.now).Seconds() + .5) }

func (x *table) want(what string, ok bool) {
	x.t.Helper()
	if !ok {
		x.t.Fatalf("%s: %+v asientos=%+v", what, x.m.r, x.m.seats)
	}
}

func TestSeats(t *testing.T) {
	now := time.Unix(1, 0)
	for _, c := range []struct {
		color Color
		coin  bool
		ana   Side
	}{{WantWhite, false, White}, {WantBlack, true, Black}, {Random, true, White}, {Random, false, Black}} {
		m := New("x", ana, opts(c.color, 5), now)
		m.Connect("a", now)
		if m.Join(ana, true, now) != NotNow {
			t.Fatal("juega contra sí misma")
		}
		if m.Join(luis, c.coin, now) != OK || m.Side("a") != c.ana || m.Side("l") != c.ana.Other() || m.Side("z") != Nobody {
			t.Fatal(c)
		}
		if !m.seats[0].up || !m.seats[1].up || m.seats[c.ana].conns != 1 {
			t.Fatalf("asientos %+v", m.seats)
		}
		if m.Join(Player{ID: "z"}, true, now) != NotNow {
			t.Fatal("caben tres")
		}
	}
}

func TestOrders(t *testing.T) {
	x := sit(t, 0)
	x.want("no es su turno", x.do("l", "move", "e7e5") == NotNow)
	x.want("ilegal", x.do("a", "move", "e2e5") == Illegal)
	x.want("un extraño", x.do("z", "move", "e2e4") == NotNow)
	x.play("e2e4")
	r, save := x.m.Do("a", Order{"move", x.m.r.V - 1, "e2e4"}, x.now)
	x.want("repetida", r == Repeated && !save && x.m.g.Plies() == 1)
	r, _ = x.m.Do("a", Order{"move", x.m.r.V - 1, "d2d4"}, x.now)
	x.want("atrasada", r == Stale)
	x.play("e7e5 f1c4 b8c6 d1h5 g8f6 h5f7")
	x.want("mate", x.m.r.Phase == Over && x.m.r.Reason == ByMate && x.m.r.Winner == White)
	x.want("acabada", x.do("l", "move", "e8f7") == NotNow && x.do("l", "resign", "") == NotNow && x.do("l", "undo", "") == NotNow)
	x.want("sin jugadas", x.m.View("l", x.now).Legal == "")
}

func TestResign(t *testing.T) {
	x := sit(t, 0)
	x.want("antes de empezar, se anula", x.do("l", "resign", "") == OK && x.m.r.Reason == Cancelled && x.m.r.Winner == Nobody)
	x = sit(t, 0)
	x.play("e2e4")
	x.want("rendirse", x.do("a", "resign", "") == OK && x.m.r.Winner == Black)
	x.want("dos veces", x.do("a", "resign", "") == Repeated && x.do("l", "resign", "") == NotNow)
}

func TestClock(t *testing.T) {
	x := sit(t, 3)
	x.pass(30*time.Second, "al")
	x.want("no corre hasta la primera jugada", x.left(White) == 180)
	x.play("e2e4")
	x.pass(10*time.Second, "al")
	x.want("corre el de negras", x.left(White) == 180 && x.left(Black) == 170)
	x.play("e7e5")
	x.pass(20*time.Second, "al")
	x.want("y el de blancas", x.left(White) == 160 && x.left(Black) == 170)
	x.want("lo que quedaba se apunta", x.m.r.Plies[1].Left == 170*time.Second)
	x.pass(159*time.Second, "al")
	x.want("aún no", x.m.r.Phase == Playing)
	x.pass(2*time.Second, "al")
	x.want("se acabó", x.m.r.Reason == ByTime && x.m.r.Winner == Black && x.left(White) == 0)
}

func TestLateMoveLoses(t *testing.T) {
	x := sit(t, 3)
	x.play("e2e4")
	x.pass(178*time.Second, "al")
	x.now = x.now.Add(3 * time.Second)
	r, save := x.m.Do("l", Order{"move", x.m.r.V, "e7e5"}, x.now)
	x.want("llega tarde", r == NotNow && save && x.m.r.Reason == ByTime && x.m.r.Winner == White)
}

func TestSilenceRefundsClock(t *testing.T) {
	x := sit(t, 3)
	x.play("e2e4")
	x.pass(10*time.Second, "al")
	x.pass(5*time.Second, "a")
	x.want("todavía no se nota", x.m.seats[Black].up && x.left(Black) == 165)
	x.pass(3*time.Second, "a")
	x.want("se para y se le devuelve", !x.m.seats[Black].up && !x.m.ticking && x.left(Black) == 170)
	x.pass(300*time.Second, "a")
	x.want("no pierde por estar fuera", x.m.r.Phase == Playing && x.left(Black) == 170 && x.m.Suspended(x.now))
	x.m.Heard("l", false, x.now)
	x.want("vuelve", x.m.ticking && !x.m.Suspended(x.now))
	x.pass(10*time.Second, "al")
	x.want("sigue contando", x.left(Black) == 160)
}

// Si se corta justo antes de llegar a cero, no pierde
func TestNoFlagWhileSilent(t *testing.T) {
	x := sit(t, 3)
	x.play("e2e4")
	x.pass(177*time.Second, "al")
	x.pass(30*time.Second, "a")
	x.want("sigue viva", x.m.r.Phase == Playing && x.left(Black) == 3)
}

func TestReconnect(t *testing.T) {
	x := sit(t, 3)
	x.play("e2e4")
	x.m.Disconnect("l", x.now)
	x.pass(time.Second, "a")
	x.m.Connect("l", x.now)
	x.pass(3*time.Second, "al")
	x.want("recargar la página no es un corte", x.m.seats[Black].up && x.left(Black) == 176)
	x.m.Connect("l", x.now) // otra pestaña
	x.m.Disconnect("l", x.now)
	x.pass(4*time.Second, "al")
	x.want("queda una pestaña", x.m.seats[Black].up)
	x.m.Disconnect("l", x.now)
	x.pass(4*time.Second, "al")
	x.want("se ha ido", !x.m.seats[Black].up && x.left(Black) == 172)
	x.want("jugar sin conexión en directo no la da por abierta", x.do("a", "undo", "") == OK && !x.m.ticking)
}

func TestHiddenTab(t *testing.T) {
	x := sit(t, 3)
	x.play("e2e4")
	x.m.Heard("l", true, x.now)
	x.pass(60*time.Second, "a")
	x.want("oculta no es ausente", x.m.seats[Black].up && x.left(Black) == 120)
	x.m.Heard("l", true, x.now)
	x.pass(60*time.Second, "a")
	x.m.Heard("l", true, x.now)
	x.pass(61*time.Second, "a")
	x.want("y puede perder por tiempo", x.m.r.Reason == ByTime)
}

func TestUndo(t *testing.T) {
	x := sit(t, 3)
	x.want("nada que deshacer", x.do("a", "undo", "") == NotNow)
	x.play("e2e4")
	x.want("negras no han jugado", x.do("l", "undo", "") == NotNow)
	x.want("pide", x.do("a", "undo", "") == OK && x.do("a", "undo", "") == Repeated)
	x.want("se ve", x.m.View("a", x.now).Undo == 1 && x.m.View("l", x.now).Undo == 2)
	x.want("no puede contestarse", x.do("a", "yes", "") == NotNow)
	x.want("no", x.do("l", "no", "") == OK && x.m.View("a", x.now).Undo == 3)
	x.want("no se insiste", x.do("a", "undo", "") == NotNow)
	x.play("e7e5")
	x.want("dos medias jugadas", x.do("a", "undo", "") == OK && x.do("l", "yes", "") == OK && x.m.g.Plies() == 0 && len(x.m.r.Plies) == 0)
	x.play("d2d4")
	v := x.m.r.V
	x.want("una", x.do("a", "undo", "") == OK && x.do("l", "yes", "") == OK && x.m.g.Plies() == 0)
	r, _ := x.m.Do("a", Order{"move", v - 1, "d2d4"}, x.now)
	x.want("una orden vieja no resucita la jugada", r == Stale && x.m.g.Plies() == 0)
	x.play("d2d4 d7d5")
	x.want("a la vez", x.do("a", "undo", "") == OK && x.do("l", "undo", "") == OK && x.m.g.Plies() == 0)
}

func TestSaveAndRestore(t *testing.T) {
	x := sit(t, 5)
	x.play("e2e4 e7e5 g1f3")
	x.pass(10*time.Second, "al")
	r := x.m.Record()
	back := x.now.Add(47 * time.Hour)
	m, err := Restore(r, back)
	if err != nil {
		t.Fatal(err)
	}
	if m.Suspended(back) || m.Absent(White, back.Add(time.Minute)) != time.Minute {
		t.Fatal("el tiempo con el servidor cerrado no es una ausencia")
	}
	later := back.Add(time.Hour)
	if v := m.View("l", later); v.N != 3 || v.Board != x.m.g.Board() || v.Run || v.Left[1] != 300000 || !m.Suspended(later) || v.H != x.m.hash() {
		t.Fatalf("%+v", v)
	}
	m.Connect("a", later)
	if m.ticking {
		t.Fatal("corre con uno solo")
	}
	m.Connect("l", later)
	if !m.ticking || m.Suspended(later) {
		t.Fatal("no se reanuda")
	}
	x.play("b8c6")
	if len(r.Plies) != 3 {
		t.Fatal("lo guardado cambia solo")
	}
	if x.m.Rollback(r, x.now) != nil || x.m.g.Plies() != 3 || !x.m.ticking {
		t.Fatal("no vuelve atrás")
	}
	r.Plies[0].UCI = "e2e5"
	if _, err := Restore(r, x.now); err == nil {
		t.Fatal("se traga una partida imposible")
	}
}

func TestWaiting(t *testing.T) {
	now := time.Unix(1000, 0)
	m := New("x", ana, opts(Random, 0), now)
	m.Connect("a", now)
	m.Disconnect("a", now)
	m.Tick(now.Add(3 * time.Second))
	if m.Withdrawn(now.Add(30*time.Second)) || !m.Withdrawn(now.Add(61*time.Second)) {
		t.Fatal("caducidad")
	}
	if v := New("x", ana, opts(Random, 5), now).View("a", now); v.Left != [2]int64{300000, 300000} {
		t.Fatal("el reloj antes de empezar", v.Left)
	}
	if !m.Has("a") || m.Has("l") || m.Has("") {
		t.Fatal("de quién es")
	}
}

func TestView(t *testing.T) {
	x := sit(t, 0)
	x.play("e2e4 e7e5 g1f3")
	v := x.m.View("l", x.now)
	if v.Last != "g1f3 Cf3" || !strings.Contains(v.Legal, "b8a6c6") || v.Me != Black || x.m.View("a", x.now).Legal != "" {
		t.Fatalf("%+v", v)
	}
	if x.m.Moves() != "e2e4 e4,e7e5 e5,g1f3 Cf3" {
		t.Fatal(x.m.Moves())
	}
	if g := group([]string{"a7a8q", "a7a8r", "a7a8b", "a7a8n", "a7b8q", "a7b8n", "b1c3"}); g != "a7a8b8 b1c3" {
		t.Fatal(g)
	}
	if s := Spanish("Rxb1=Q+"); s != "Txb1=D+" {
		t.Fatal(s)
	}
}

func TestDraw(t *testing.T) {
	x := sit(t, 0)
	x.play("e2e4")
	x.want("demasiado pronto", x.do("a", "draw", "") == NotNow)
	x.play("e7e5")
	x.want("ofrece", x.do("l", "draw", "") == OK && x.m.View("a", x.now).Draw == 2 && x.do("l", "drawyes", "") == NotNow)
	x.want("no", x.do("a", "drawno", "") == OK && x.m.View("l", x.now).Draw == 3 && x.do("l", "draw", "") == NotNow)
	x.want("el otro sí puede", x.do("a", "draw", "") == OK)
	x.play("g1f3")
	x.want("al mover, caduca", x.m.View("l", x.now).Draw == 0 && x.do("l", "drawyes", "") == NotNow)
	x.want("acuerdo", x.do("l", "draw", "") == OK && x.do("a", "drawyes", "") == OK && x.m.r.Reason == ByAgreement && x.m.r.Winner == Nobody)
}

func TestRematch(t *testing.T) {
	x := sit(t, 5)
	x.want("aún no", x.do("a", "again", "") == NotNow)
	x.play("e2e4")
	x.do("a", "resign", "")
	x.want("uno", x.do("a", "again", "") == OK && x.do("a", "again", "") == Repeated && !x.m.Agreed() && x.m.View("l", x.now).Again == 2)
	x.want("los dos", x.do("l", "again", "") == OK && x.m.Agreed())
	n := x.m.Rematch("p2", x.now)
	x.want("colores cambiados", n.Side("a") == Black && n.Side("l") == White && n.Phase() == Playing && !x.m.Agreed() && x.m.View("a", x.now).Next == "p2")
	if v := n.View("l", x.now); v.Left[0] != 300000 || v.Legal == "" || !v.Here[0] {
		t.Fatalf("%+v", v)
	}
}

func TestThirdCutDoesNotStopTheClock(t *testing.T) {
	x := sit(t, 5)
	x.play("e2e4")
	for i := 1; i <= 2; i++ {
		x.pass(10*time.Second, "a")
		x.want("se para", !x.m.ticking && x.m.r.Lost[Black] == i)
		x.pass(5*time.Second, "al")
	}
	x.want("ha gastado 9 s", x.left(Black) == 291)
	x.pass(20*time.Second, "a")
	x.want("el tercero ya no", !x.m.seats[Black].up && x.m.ticking && x.left(Black) == 271 && x.m.View("a", x.now).Spent[1])
	x.pass(280*time.Second, "a")
	x.want("y pierde por tiempo", x.m.r.Reason == ByTime && x.m.r.Winner == White)

	x = sit(t, 5)
	x.play("e2e4")
	for range 3 {
		x.pass(10*time.Second, "a")
		x.pass(time.Second, "al")
	}
	x.play("e7e5")
	x.pass(30*time.Second, "a")
	x.want("si le toca al que está, se para el suyo", !x.m.ticking && x.left(White) >= 299)

	x = sit(t, 5)
	x.play("e2e4")
	for range 5 {
		x.pass(10*time.Second, "")
		x.pass(time.Second, "al")
	}
	x.want("si se van los dos, no cuenta", x.m.r.Lost == [2]int{})
}

func TestClaimAndVoid(t *testing.T) {
	x := sit(t, 0)
	x.m.r.Cuts.Claim, x.m.r.Cuts.Void = day, 2*day
	x.play("e2e4")
	x.pass(10*time.Second, "a")
	x.want("aún no", x.do("a", "claim", "") == NotNow && x.m.View("a", x.now).Due == 0)
	x.pass(80*time.Second, "a")
	x.want("suspendida", x.m.Suspended(x.now) && x.m.View("a", x.now).Due > 0)
	m, _ := Restore(x.m.Record(), x.now.Add(day)) // el servidor se reinicia: la ausencia de Luis sigue contando
	x.now = x.now.Add(day)
	x.m = m
	x.want("hay que estar", x.do("a", "claim", "") == NotNow)
	x.m.Connect("a", x.now)
	x.want("el ausente no puede", x.do("l", "claim", "") == NotNow)
	x.want("ganada", x.m.View("a", x.now).Claim && x.do("a", "claim", "") == OK && x.m.r.Reason == ByAbsence && x.m.r.Winner == White)

	x = sit(t, 0)
	x.m.r.Cuts.Void = 2 * day
	x.play("e2e4")
	x.pass(20*time.Second, "")
	x.now = x.now.Add(2*day - time.Minute)
	x.m.Tick(x.now)
	x.want("todavía", x.m.r.Phase == Playing)
	x.now = x.now.Add(time.Minute)
	_, save := x.m.Tick(x.now)
	x.want("anulada", save && x.m.r.Reason == Abandoned && x.m.r.Winner == Nobody)
}

func TestOptions(t *testing.T) {
	ok := opts(Random, 5)
	if !ok.Valid() {
		t.Fatal()
	}
	for i, f := range []func(*Options){func(o *Options) { o.Minutes = 4 }, func(o *Options) { o.Play = NoOne }, func(o *Options) { o.Watch = 7 }, func(o *Options) { o.Cuts.Grace = time.Second },
		func(o *Options) { o.Cuts.Claim = time.Hour }, func(o *Options) { o.Cuts.Limit = 21 }} {
		o := ok
		if f(&o); o.Valid() {
			t.Error(i)
		}
	}
	user := Player{ID: "u1"}
	if NoOne.Allows(user) || !Users.Allows(user) || Users.Allows(ana) || !Everyone.Allows(ana) {
		t.Fatal("quién puede")
	}
	o := ok
	o.Play = Users
	if m := New("x", user, o, time.Unix(1, 0)); m.Join(luis, true, time.Unix(1, 0)) != NotNow {
		t.Fatal("entra un invitado")
	}
}
