# edu-chess

Servidor para jugar al ajedrez entre dos personas desde un navegador y, más adelante, desde las pantallas de
[esp32-chess](https://github.com/reasol-edu/esp32-chess). Un solo programa para Windows, Linux y macOS, sin nada que instalar.

**En desarrollo.** Ya se puede jugar en la red local; todavía no está preparado para abrirlo a Internet (faltan HTTPS, usuarios y
administración). El plan está en [docs/PLAN.md](docs/PLAN.md).

## Probarlo

Con [Go](https://go.dev) 1.27 o posterior:

```
go run ./cmd/edu-chess
```

Al arrancar enseña las direcciones por las que se puede entrar. Cada persona pone su nombre; una crea la partida y la otra pulsa *Jugar*.

| Opción | Para qué |
|---|---|
| `-addr :8080` | dirección y puerto |
| `-data carpeta` | dónde guardar las partidas (de fábrica, la carpeta de configuración del usuario) |

## Comprobar los cambios

```
go vet ./... && go test -race -short ./...
go test -run TestLoad -v ./internal/web    # 200 partidas a la vez
node test/e2e.js [carpeta de capturas]     # con dos navegadores; necesita Chrome y puppeteer
```

## Cómo está organizado

| Carpeta | Contenido |
|---|---|
| `cmd/edu-chess` | arranque |
| `internal/rules` | reglas del ajedrez |
| `internal/match` | una partida: turnos, reloj, cortes, deshacer. Sin red ni disco |
| `internal/lobby` | partidas vivas, entrada de rivales y avisos |
| `internal/store` | SQLite |
| `internal/web` | API (las rutas, al principio de `web.go`) y página |
| `web` | la página |
| `spike` | servidor de usar y tirar de la [fase 0](docs/FASE0.md) |

Licencia GPL v3. Créditos en [NOTICE.md](NOTICE.md).
