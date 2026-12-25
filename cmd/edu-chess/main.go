// edu-chess: servidor para jugar al ajedrez entre dos personas.
package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"github.com/reasol-edu/edu-chess/internal/auth"
	"github.com/reasol-edu/edu-chess/internal/lobby"
	"github.com/reasol-edu/edu-chess/internal/store"
	"github.com/reasol-edu/edu-chess/internal/web"
	page "github.com/reasol-edu/edu-chess/web"
)

var version = "dev" // la pone la compilación

type options struct {
	addr, dir, domain, proxy, cert, key, reset string
	browser                                    bool
}

func main() {
	log.SetFlags(log.LstdFlags)
	o, clicked, done := parse()
	if done {
		return
	}
	if err := run(o); err != nil {
		fmt.Fprintln(os.Stderr, "\nedu-chess:", err)
		if clicked && runtime.GOOS == "windows" { // abierto con doble clic: que dé tiempo a leerlo
			fmt.Fprint(os.Stderr, "\nPulsa Intro para cerrar.")
			bufio.NewReader(os.Stdin).ReadString('\n')
		}
		os.Exit(1)
	}
}

func parse() (o options, clicked, done bool) {
	// Cada opción se puede dar también en una variable: -addr es EDU_CHESS_ADDR
	str := func(p *string, name, def, help string) {
		env := "EDU_CHESS_" + strings.ToUpper(name)
		if v := os.Getenv(env); v != "" {
			def = v
		}
		flag.StringVar(p, name, def, help)
	}
	str(&o.addr, "addr", "", "dirección y puerto en los que atiende (de fábrica :8080, o :443 con -domain)")
	str(&o.dir, "data", dataDir(), "carpeta de los datos")
	str(&o.domain, "domain", "", "dominio del servidor: obtiene y renueva solo el certificado HTTPS (necesita los puertos 80 y 443)")
	str(&o.cert, "cert", "", "archivo con tu propio certificado HTTPS y su cadena")
	str(&o.key, "key", "", "archivo con la clave de ese certificado")
	str(&o.proxy, "proxy", "", "direcciones de los servidores que tiene delante, separadas por comas (por ejemplo, 127.0.0.1)")
	flag.StringVar(&o.reset, "reset-password", "", "pone una contraseña provisional a ese usuario, lo hace administrador y sale")
	flag.BoolVar(&o.browser, "browser", false, "abre el navegador al arrancar (es lo normal si no se da ninguna opción)")
	show := flag.Bool("version", false, "enseña la versión y sale")
	flag.Parse()
	if *show {
		fmt.Println("edu-chess", version)
		return o, false, true
	}
	clicked = len(os.Args) == 1 && os.Getenv("EDU_CHESS_DATA") == ""
	o.browser = o.browser || clicked && desktop()
	return o, clicked, false
}

func dataDir() string {
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "edu-chess")
	}
	return "edu-chess-datos"
}

func run(o options) error {
	if err := os.MkdirAll(o.dir, 0o700); err != nil {
		return err
	}
	db := filepath.Join(o.dir, "edu-chess.db")
	if o.reset != "" {
		return reset(db, o.reset)
	}
	proxies, err := web.ParseProxies(o.proxy)
	if err != nil {
		return fmt.Errorf("-proxy: %w", err)
	}
	conf, err := encryption(&o)
	if err != nil {
		return err
	}
	// Primero el puerto: si ya hay otro edu-chess en marcha, no hay que tocar sus datos
	ln, err := net.Listen("tcp", o.addr)
	if err != nil {
		if u := "http://localhost" + o.addr; o.browser && ours(u) {
			fmt.Println("edu-chess ya estaba en marcha. Se abre en el navegador:", u)
			return open(u)
		}
		return fmt.Errorf("no se puede atender en %s. ¿Lo está usando otro programa? Prueba con otro puerto: -addr :8081 (%w)", o.addr, err)
	}
	defer ln.Close()
	st, err := store.Open(db)
	if err != nil {
		return err
	}
	defer st.Close()
	l, err := lobby.New(st, time.Now)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s, err := web.New(ctx, l, st, page.Files, version, proxies)
	if err != nil {
		return err
	}
	go l.Run(ctx.Done())
	go maintain(ctx, st, filepath.Join(o.dir, "copias"))

	srv := &http.Server{Handler: s.Handler(), TLSConfig: conf.tls, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10, ErrorLog: log.New(quiet{}, "", 0)}
	fallen := make(chan error, 2)
	if conf.challenge != nil {
		go func() {
			h := &http.Server{Addr: ":80", Handler: conf.challenge, ReadHeaderTimeout: 10 * time.Second}
			fallen <- fmt.Errorf("puerto 80, necesario para el certificado: %w", h.ListenAndServe())
		}()
	}
	go func() {
		if conf.tls != nil {
			fallen <- srv.ServeTLS(ln, "", "")
		} else {
			fallen <- srv.Serve(ln)
		}
	}()
	all := urls(ln.Addr().(*net.TCPAddr), o.domain, conf.tls != nil)
	welcome(o, all, s.SetupCode(), conf.tls != nil)
	if o.browser {
		u := all[0]
		if c := s.SetupCode(); c != "" { // en este ordenador no hace falta copiar el código
			u += "/#/setup/" + c
		}
		if err := open(u); err != nil {
			fmt.Println("No se ha podido abrir el navegador. Entra tú en", all[0])
		}
	}
	select {
	case err := <-fallen:
		return err
	case <-ctx.Done():
	}
	stop() // un segundo Ctrl-C cierra ya
	fmt.Println("Cerrando…")
	end, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(end); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		log.Print(err)
	}
	return nil
}

func welcome(o options, all []string, code string, encrypted bool) {
	fmt.Println("edu-chess", version, "en marcha. Se puede entrar en:")
	for _, u := range all {
		fmt.Println("  " + u)
	}
	if code != "" {
		fmt.Printf("\n  Es la primera vez: entra y crea el administrador. Código: %s\n", strings.ToUpper(code))
	}
	if !encrypted && o.proxy == "" {
		fmt.Println("\nSin HTTPS: úsalo solo en tu red, no lo abras a Internet así.")
	}
	fmt.Println("\nDatos en", o.dir)
	fmt.Println("Para cerrarlo, Ctrl-C. Las partidas a medias se conservan.")
}

// ── HTTPS ────────────────────────────────────────────────────────────────

type encrypted struct {
	tls       *tls.Config
	challenge http.Handler // lo que hay que atender en el puerto 80 para conseguir el certificado
}

func encryption(o *options) (e encrypted, err error) {
	switch {
	case o.domain != "" && o.cert != "":
		return e, errors.New("-domain y -cert no van juntos")
	case o.domain != "":
		m := &autocert.Manager{Prompt: autocert.AcceptTOS, HostPolicy: autocert.HostWhitelist(o.domain), Cache: autocert.DirCache(filepath.Join(o.dir, "certificados"))}
		e.tls, e.challenge = m.TLSConfig(), m.HTTPHandler(nil)
	case o.cert != "" || o.key != "":
		c, err := tls.LoadX509KeyPair(o.cert, o.key)
		if err != nil {
			return e, err
		}
		e.tls = &tls.Config{Certificates: []tls.Certificate{c}}
	}
	if o.addr == "" {
		o.addr = ":8080"
		if e.tls != nil {
			o.addr = ":443"
		}
	}
	if e.tls != nil {
		e.tls.MinVersion = tls.VersionTLS12 // las pantallas no saben más
	}
	return e, nil
}

// quiet calla los avisos de quien llama a la puerta y se va, que en Internet son constantes.
type quiet struct{}

func (quiet) Write(b []byte) (int, error) {
	if s := string(b); !strings.Contains(s, "TLS handshake error") {
		log.Print(strings.TrimSpace(s))
	}
	return len(b), nil
}

// ── Mantenimiento ────────────────────────────────────────────────────────

const (
	copies     = 7
	guestsLife = 30 * 24 * time.Hour
)

// maintain hace una copia al día, conserva las últimas y olvida a los invitados que ya no vienen.
func maintain(ctx context.Context, st *store.Store, dir string) {
	for {
		if err := errors.Join(backup(st, dir, time.Now()), st.DropGuests(time.Now().Add(-guestsLife))); err != nil {
			log.Print("mantenimiento: ", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}

func backup(st *store.Store, dir string, now time.Time) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, "edu-chess-"+now.Format("2006-01-02")+".db")
	if _, err := os.Stat(path); err == nil {
		return nil // la de hoy ya está
	}
	tmp := path + ".tmp" // que una copia a medias no pase por buena
	os.Remove(tmp)
	if err := st.Backup(tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	old, err := filepath.Glob(filepath.Join(dir, "edu-chess-????-??-??.db")) // en orden de fecha
	if err != nil {
		return err
	}
	for i := 0; i < len(old)-copies; i++ {
		if err := os.Remove(old[i]); err != nil {
			return err
		}
	}
	return nil
}

func reset(db, login string) error {
	if _, err := os.Stat(db); err != nil {
		return fmt.Errorf("no hay datos en %s", filepath.Dir(db))
	}
	st, err := store.Open(db)
	if err != nil {
		return err
	}
	defer st.Close()
	u, err := st.UserByLogin(login)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("no existe el usuario %q", login)
	}
	if err != nil {
		return err
	}
	u.Admin, u.Blocked = true, false
	pass := auth.Provisional()
	if err := errors.Join(st.UpdateUser(u), st.SetPassword(u.ID, auth.Hash(pass), true, "")); err != nil {
		return err
	}
	fmt.Printf("Contraseña provisional de %s: %s\n", u.Login, pass)
	return nil
}

// ── Direcciones ──────────────────────────────────────────────────────────

// urls: por dónde se puede entrar desde este ordenador y desde su red.
func urls(a *net.TCPAddr, domain string, encrypted bool) (out []string) {
	scheme, usual := "http", 80
	if encrypted {
		scheme, usual = "https", 443
	}
	add := func(host string) {
		if a.Port != usual {
			host = net.JoinHostPort(host, fmt.Sprint(a.Port))
		}
		out = append(out, scheme+"://"+host)
	}
	if domain != "" {
		add(domain)
		return out
	}
	if !a.IP.IsUnspecified() {
		add(a.IP.String())
		return out
	}
	add("localhost")
	addrs, _ := net.InterfaceAddrs()
	for _, x := range addrs {
		if n, ok := x.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			add(n.IP.String())
		}
	}
	return out
}
