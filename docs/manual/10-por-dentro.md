# Anexo: cómo está hecho

Para quien quiera modificar el programa o entender cómo funciona.

## Compilarlo

Hace falta [Go](https://go.dev) 1.27 o posterior. No hace falta compilador de C ni Node.js.

```
git clone https://github.com/reasol-edu/edu-chess
cd edu-chess
make build        # deja el programa en ./edu-chess
make dist         # los paquetes de cada sistema, en dist/
make test         # pruebas, con el detector de carreras
make load         # 200 partidas a la vez
make e2e          # con navegadores: Chrome y puppeteer
make docs         # este manual, en PDF y en web
make screenshots  # las capturas del manual
```

## Las piezas

| Carpeta | Contenido |
|---|---|
| `cmd/edu-chess` | Arranque, opciones, HTTPS y copias diarias |
| `internal/rules` | Reglas del ajedrez |
| `internal/match` | Una partida: turnos, reloj, cortes, peticiones, PGN. Sin red ni disco, para probarla con la hora simulada |
| `internal/lobby` | Partidas vivas, entrada de rivales, espectadores y avisos |
| `internal/store` | Base de datos SQLite y sus conversiones de versión |
| `internal/auth` | Contraseñas y claves |
| `internal/web` | API, cuentas, administración y página |
| `web` | La página: HTML, CSS y JavaScript sin compilar |

El servidor es el árbitro: valida cada jugada, lleva los relojes y guarda la jugada **antes** de confirmarla. Si no puede guardarla, la
partida vuelve a como estaba.

## La API

Los navegadores y las pantallas mandan órdenes por `POST` y reciben los cambios por una conexión que se queda abierta (*Server-Sent
Events*). La lista de rutas está al principio de `internal/web/web.go`. Cada orden dice sobre qué posición actúa (`v`), así que repetirla
tras un corte no hace daño.

Las peticiones que cambian algo tienen que llevar la cabecera `X-Edu-Chess: 1`. Los navegadores se identifican con una cookie; las
pantallas, con `Authorization: Bearer`.

## Publicar una versión

1. Pon la versión y la fecha en `CHANGELOG.md`: de ahí salen la del programa y la del manual.
2. Sube el cambio a `main` y espera a que pasen las comprobaciones.
3. Crea la etiqueta, por ejemplo `v0.1.0`, y súbela.

GitHub Actions comprueba que coinciden, arranca cada paquete en su sistema y publica los programas, la imagen de Docker y este manual.
