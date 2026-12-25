// Prueba de la fase 0: ¿aguanta la pantalla una partida por HTTPS? Servidor mínimo, de usar y tirar, que habla el protocolo de red
// local de esp32-chess (API 1) pero con dos invitados, y que trae sus propios rivales. No es el servidor de verdad.
//
//	go run ./spike -cert servidor.pem -key clave.pem     HTTPS en 8443 y HTTP en 8080
//	/spike/cut?ms=3000      corta las conexiones en directo y no contesta durante ese tiempo
//	/spike/stat             cuentas
package main

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reasol-edu/edu-chess/internal/rules"
)

const maxPlies = 90

type player struct {
	key, name string
	ch        chan struct{} // hay algo nuevo
	again     bool
}
type match struct {
	mu   sync.Mutex
	id   int
	g    *rules.Game
	p    [2]*player // blancas, negras
	left [2]int64
	turn time.Time
	res  int
}

var (
	mu               sync.Mutex
	matches          = map[string]*match{} // por clave
	nextID           atomic.Int64
	down             atomic.Int64 // hasta cuándo no se contesta (ms Unix)
	cut              = make(chan struct{})
	tlsConns         atomic.Int64
	cmds, bad, games atomic.Int64
	botDelay         = flag.Duration("bot", 0, "lo que tarda el rival en contestar")
)

func (m *match) seat(key string) int {
	for i, p := range m.p {
		if p.key == key {
			return i
		}
	}
	return -1
}

func (m *match) wake() {
	for _, p := range m.p {
		select {
		case p.ch <- struct{}{}:
		default:
		}
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// El mensaje player_json del firmware
func (m *match) state(side int) []byte {
	g := m.g
	st := g.Status()
	over := st.Over() || m.res != 0
	left := m.left
	t := b2i(!g.WhiteToMove())
	if !over && g.Plies() > 0 {
		left[t] -= time.Since(m.turn).Milliseconds()
	}
	legal := ""
	if !over && t == side {
		was := ""
		for _, l := range group(g.Legal()) {
			if l[0] != was {
				legal += " " + l[0]
				was = l[0]
			}
			legal += l[1]
		}
		legal = strings.TrimSpace(legal)
	}
	d := map[string]any{
		"g": m.id, "n": g.Plies(), "h": 0, "b": g.Board(), "w": b2i(g.WhiteToMove()), "st": int(st), "over": b2i(over), "res": m.res, "two": 1, "lv": 0,
		"hw": 1, "wait": 0, "net": 2, "n1": m.p[0].name, "n2": m.p[1].name, "c": []int64{10, left[0], left[1], int64(b2i(!over && g.Plies() > 0))},
		"p": map[string]any{"id": m.id, "w": b2i(side == 0), "u": 0, "r": b2i(m.p[side].again) | b2i(m.p[1-side].again)<<1, "l": legal},
	}
	if g.Plies() > 0 {
		d["m"] = g.Last() + " " + g.LastSAN()
	}
	b, _ := json.Marshal(d)
	return b
}

// Origen y destino, agrupados por origen y sin repetir las cuatro coronaciones
func group(ms []string) (out [][2]string) {
	seen := map[string]bool{}
	for _, a := range ms {
		if seen[a[:2]] {
			continue
		}
		seen[a[:2]] = true
		for _, b := range ms {
			if b[:2] == a[:2] && !seen[b[:4]] {
				seen[b[:4]] = true
				out = append(out, [2]string{b[:2], b[2:4]})
			}
		}
	}
	return
}

func newKey() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func pick(n int) int {
	i, _ := rand.Int(rand.Reader, big.NewInt(int64(n)))
	return int(i.Int64())
}

func (m *match) start() {
	m.id = int(nextID.Add(1))
	m.g = rules.New()
	m.res = 0
	m.left = [2]int64{600000, 600000}
	m.turn = time.Now()
	m.p[0].again, m.p[1].again = false, false
	games.Add(1)
}

func (m *match) do(side int, what string, id, n int, mv string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if what == "ping" {
		return "ok"
	}
	if what == "leave" || what == "cancel" {
		return "ok"
	}
	if id != m.id {
		return "stale"
	}
	over := m.g.Status().Over() || m.res != 0
	switch what {
	case "move":
		if n == m.g.Plies()-1 && m.g.Last() == mv {
			return "repeated"
		}
		if n != m.g.Plies() {
			return "stale"
		}
		if over || m.g.WhiteToMove() != (side == 0) {
			return "not_now"
		}
		if m.g.Move(mv) != nil {
			return "illegal"
		}
		if m.g.Plies() > 1 {
			m.left[side] -= time.Since(m.turn).Milliseconds()
		}
		m.turn = time.Now()
		if m.g.Plies() >= maxPlies && !m.g.Status().Over() {
			m.res = 2 - side // para no eternizarse
		}
	case "resign":
		if over {
			return "not_now"
		}
		m.res = side + 1
	case "again":
		if !over {
			return "not_now"
		}
		m.p[side].again = true
		if m.p[1-side].again {
			m.p[0], m.p[1] = m.p[1], m.p[0]
			m.start()
		}
	default:
		return "not_now"
	}
	m.wake()
	return "ok"
}

// El rival: juega al azar y siempre quiere la revancha
func bot(m *match, p *player) {
	t := time.NewTicker(2 * time.Second)
	for {
		select {
		case <-p.ch:
		case <-t.C:
		}
		time.Sleep(*botDelay)
		m.mu.Lock()
		side, id, n, l, over := m.seat(p.key), m.id, m.g.Plies(), m.g.Legal(), m.g.Status().Over() || m.res != 0
		mine := m.g.WhiteToMove() == (side == 0)
		m.mu.Unlock()
		if over {
			m.do(side, "again", id, 0, "")
		} else if mine && len(l) > 0 {
			m.do(side, "move", id, n, l[pick(len(l))])
		}
	}
}

func reply(w http.ResponseWriter, v any) {
	b, _ := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", fmt.Sprint(len(b)))
	w.Write(b)
}

func main() {
	cert, key := flag.String("cert", "", "certificado con su cadena"), flag.String("key", "", "clave")
	flag.Parse()
	x := http.NewServeMux()
	x.HandleFunc("GET /api/hello", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"api": 1, "live": 0, "code": 0, "play": 1, "net": 1, "ask": 0, "new": 1, "hw": 1, "min": 10, "host": "Servidor", "guest": ""})
	})
	x.HandleFunc("POST /api/join", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			API  int
			Name string
		}
		if json.NewDecoder(io.LimitReader(r.Body, 512)).Decode(&q) != nil {
			http.Error(w, "", 400)
			return
		}
		me, b := &player{key: newKey(), name: q.Name, ch: make(chan struct{}, 1)}, &player{key: newKey(), name: "Rival", ch: make(chan struct{}, 1)}
		m := &match{p: [2]*player{me, b}}
		m.start()
		mu.Lock()
		matches[me.key] = m
		mu.Unlock()
		go bot(m, b)
		reply(w, map[string]any{"r": "ok", "key": me.key})
	})
	x.HandleFunc("POST /api/cmd", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Key, Do, M string
			ID, N      int
		}
		if json.NewDecoder(io.LimitReader(r.Body, 512)).Decode(&q) != nil {
			http.Error(w, "", 400)
			return
		}
		mu.Lock()
		m := matches[q.Key]
		mu.Unlock()
		res := "closed"
		if m != nil {
			m.mu.Lock()
			s := m.seat(q.Key)
			m.mu.Unlock()
			res = m.do(s, q.Do, q.ID, q.N, q.M)
		}
		cmds.Add(1)
		if res != "ok" && res != "repeated" {
			bad.Add(1)
			log.Println("orden rechazada:", q.Do, q.ID, q.N, q.M, res)
		}
		reply(w, map[string]string{"r": res})
	})
	x.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		k := r.URL.Query().Get("p")
		mu.Lock()
		m, c := matches[k], cut
		mu.Unlock()
		if m == nil {
			http.Error(w, "", 404)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Accel-Buffering", "no")
		w.Header().Set("Transfer-Encoding", "identity") // el cliente de la pantalla aún no entiende los trozos
		f := w.(http.Flusher)
		beat := time.NewTicker(10 * time.Second)
		defer beat.Stop()
		for {
			m.mu.Lock()
			s := m.seat(k)
			b, ch := m.state(s), m.p[s].ch
			m.mu.Unlock()
			if _, e := fmt.Fprintf(w, "data:%s\n\n", b); e != nil {
				return
			}
			f.Flush()
			select {
			case <-ch:
			case <-beat.C:
			case <-r.Context().Done():
				return
			case <-c:
				panic(http.ErrAbortHandler)
			}
		}
	})
	x.HandleFunc("GET /spike/cut", func(w http.ResponseWriter, r *http.Request) {
		ms := int64(3000)
		fmt.Sscan(r.URL.Query().Get("ms"), &ms)
		down.Store(time.Now().UnixMilli() + ms)
		mu.Lock()
		close(cut)
		cut = make(chan struct{})
		mu.Unlock()
		fmt.Fprintln(w, "cortado", ms)
	})
	x.HandleFunc("GET /spike/stat", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "cifradas=%d ordenes=%d rechazadas=%d partidas=%d\n", tlsConns.Load(), cmds.Load(), bad.Load(), games.Load())
	})
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api") && time.Now().UnixMilli() < down.Load() {
			panic(http.ErrAbortHandler)
		}
		x.ServeHTTP(w, r)
	})
	quiet := log.New(io.Discard, "", 0)
	if *cert != "" {
		s := &http.Server{Addr: ":8443", Handler: h, IdleTimeout: 2 * time.Minute, TLSNextProto: map[string]func(*http.Server, *tls.Conn, http.Handler){}, ErrorLog: log.Default()}
		s.TLSConfig = &tls.Config{VerifyConnection: func(c tls.ConnectionState) error {
			tlsConns.Add(1)
			log.Printf("TLS %x %s sni=%s", c.Version, tls.CipherSuiteName(c.CipherSuite), c.ServerName)
			return nil
		}}
		go func() { log.Fatal(s.ListenAndServeTLS(*cert, *key)) }()
	}
	log.Println("listo")
	s := &http.Server{Addr: ":8080", Handler: h, IdleTimeout: 2 * time.Minute, ErrorLog: quiet}
	log.Fatal(s.ListenAndServe())
}
