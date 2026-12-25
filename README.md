# edu-chess

Servidor para jugar al ajedrez entre dos personas por Internet o en la red de casa o de clase, desde un navegador o desde las pantallas de
[esp32-chess](https://github.com/reasol-edu/esp32-chess). Un solo programa para Windows, Linux y macOS, sin nada que instalar.

![Una partida en el navegador](docs/manual/img/jugando.png)

## Usarlo

1. Descarga el paquete de tu sistema en [Releases](https://github.com/reasol-edu/edu-chess/releases/latest) y descomprímelo.
2. Abre `edu-chess`. Se abre el navegador con el asistente.
3. Los demás entran con las direcciones que enseña la ventana del programa.

**Manual:** [web](https://reasol-edu.github.io/edu-chess/) y [PDF](https://reasol-edu.github.io/edu-chess/edu-chess-manual.pdf). Explica
cómo jugar, cómo [administrarlo](docs/manual/06-administrar.md) y cómo [abrirlo a Internet](docs/manual/07-internet.md) con HTTPS.

## Desarrollo

Con [Go](https://go.dev) 1.27 o posterior:

```
go run ./cmd/edu-chess -browser
make test
```

El resto de órdenes y la organización del código están en el [anexo del manual](docs/manual/10-por-dentro.md). El plan y las decisiones, en
[docs/PLAN.md](docs/PLAN.md).

Licencia GPL v3. Créditos en [NOTICE.md](NOTICE.md).
