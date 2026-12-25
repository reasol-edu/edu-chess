// edu-chess: servidor para jugar al ajedrez entre dos personas.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/reasol-edu/edu-chess/internal/lobby"
	"github.com/reasol-edu/edu-chess/internal/store"
	"github.com/reasol-edu/edu-chess/internal/web"
	page "github.com/reasol-edu/edu-chess/web"
)

var version = "dev" // la pone la compilación

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "edu-chess:", err)
		os.Exit(1)
	}
}

func dataDir() string {
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "edu-chess")
	}
	return "edu-chess-datos"
}

func run() error {
	addr := flag.String("addr", ":8080", "dirección y puerto en los que atiende")
	dir := flag.String("data", dataDir(), "carpeta de los datos")
	show := flag.Bool("version", false, "enseña la versión y sale")
	flag.Parse()
	if *show {
		fmt.Println("edu-chess", version)
		return nil
	}
	if err := os.MkdirAll(*dir, 0o700); err != nil {
		return err
	}
	// Primero el puerto: si ya hay otro edu-chess en marcha, no hay que tocar sus datos
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return fmt.Errorf("no se puede atender en %s (¿ya está abierto?): %w", *addr, err)
	}
	defer ln.Close()
	st, err := store.Open(filepath.Join(*dir, "edu-chess.db"))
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
	s, err := web.New(ctx, l, st, page.Files)
	if err != nil {
		return err
	}
	go l.Run(ctx.Done())
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10}
	fmt.Println("edu-chess", version, "en marcha. Datos en", *dir)
	for _, u := range urls(ln.Addr().(*net.TCPAddr)) {
		fmt.Println("  " + u)
	}
	fmt.Println("Ctrl-C para cerrarlo; las partidas a medias se conservan.")
	fallen := make(chan error, 1)
	go func() { fallen <- srv.Serve(ln) }()
	select {
	case err := <-fallen:
		return err
	case <-ctx.Done():
	}
	stop() // un segundo Ctrl-C cierra ya
	end, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(end); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		log.Print(err)
	}
	return nil
}

// urls: por dónde se puede entrar desde este ordenador y desde su red.
func urls(a *net.TCPAddr) (out []string) {
	if !a.IP.IsUnspecified() {
		return []string{fmt.Sprintf("http://%s", a)}
	}
	out = append(out, fmt.Sprintf("http://localhost:%d", a.Port))
	addrs, _ := net.InterfaceAddrs()
	for _, x := range addrs {
		if n, ok := x.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			out = append(out, fmt.Sprintf("http://%s:%d", n.IP, a.Port))
		}
	}
	return out
}
