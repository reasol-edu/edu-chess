# Anexo: cómo está hecho

Para quien quiera modificar el programa o entender cómo funciona.

## Compilarlo

Hace falta [Go](https://go.dev) 1.27 o posterior. No hace falta compilador de C ni Node.js.

```
git clone https://github.com/reasol-edu/edu-chess
cd edu-chess
make build        # deja el programa en ./edu-chess
make test         # pruebas, con el detector de carreras
make load         # 200 partidas a la vez
make e2e          # con navegadores de verdad: Chrome, Node.js y puppeteer
make docs         # este manual, en PDF y en web
```

## Las piezas

| Carpeta | Contenido |
|---|---|
| `cmd/edu-chess` | Arranque y opciones |
| `internal/rules` | Reglas del ajedrez |
| `internal/match` | Una partida: turnos, reloj, cortes, deshacer. Sin red ni disco, para poder probarla con la hora simulada |
| `internal/lobby` | Partidas vivas, entrada de rivales y avisos |
| `internal/store` | Base de datos SQLite |
| `internal/web` | API y página |
| `web` | La página: HTML, CSS y JavaScript sin compilar |

El servidor es el árbitro: valida cada jugada, lleva los relojes y guarda la jugada **antes** de confirmarla.

## La API

Los navegadores mandan órdenes por `POST` y reciben los cambios por una conexión que se queda abierta (*Server-Sent Events*). La lista de
rutas está al principio de `internal/web/web.go`. Cada orden dice sobre qué posición actúa (`v`), así que repetirla no hace daño.

Las peticiones que cambian algo tienen que llevar la cabecera `X-Edu-Chess: 1`.
