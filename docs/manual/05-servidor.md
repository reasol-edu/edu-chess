# Poner en marcha el servidor

Este capítulo es para quien vaya a tener su propio servidor de edu-chess: un docente, un centro o una familia.

## Qué necesitas

Un ordenador con Windows, Linux o macOS, que esté encendido mientras se juega. No hay que instalar nada más. Quien juega solo necesita un
navegador.

## 1. Descarga y descomprime

En la [página de descargas](https://github.com/reasol-edu/edu-chess/releases/latest) hay un paquete para cada sistema:

| Sistema | Archivo |
|---|---|
| Windows | El que acaba en `windows.zip` |
| macOS, con cualquier procesador | El que acaba en `macos.zip` |
| Linux en un PC | El que acaba en `linux-amd64.tar.gz` |
| Linux en una Raspberry Pi de 64 bits | El que acaba en `linux-arm64.tar.gz` |

## 2. Ábrelo

- **Windows:** haz doble clic en **edu-chess.exe**. Si aparece *Windows protegió su PC*, pulsa **Más información** y **Ejecutar de todas
  formas**. Si pregunta por el cortafuegos, permite las **redes privadas**.
- **macOS:** haz doble clic en **edu-chess**. La primera vez, macOS no te dejará. Ve a **Ajustes del Sistema**, **Privacidad y seguridad**,
  baja hasta el mensaje sobre edu-chess y pulsa **Abrir igualmente**.
- **Linux:** abre una terminal en la carpeta y escribe `./edu-chess`.

!!! note "¿Por qué avisa el sistema?"
    Windows y macOS desconfían de los programas que no llevan una firma de pago. Si quieres comprobar que tu descarga es la original,
    compara su suma con la del archivo `SHA256SUMS` de la misma página.

## 3. Crea tu cuenta

Se abre el navegador con el asistente. Elige tu usuario y tu contraseña, y decide si se admiten invitados.

![Asistente del primer arranque](img/asistente.png)

Si lo abres desde otro ordenador, te pedirá un **código**: es el que sale en la ventana del programa. Así nadie se te adelanta.

## 4. Invita a los demás

En la ventana del programa están las direcciones por las que se puede entrar:

```
edu-chess 0.1.0 en marcha. Se puede entrar en:
  http://localhost:8080
  http://192.168.1.20:8080
```

La primera solo vale para ese mismo ordenador. Las demás, para los que estén en **la misma red**. Para que se pueda entrar desde fuera, lee
[Abrirlo a Internet](07-internet.md).

**Deja la ventana abierta** mientras se juega. Para cerrarlo, ciérrala o pulsa Ctrl-C: las partidas a medias se conservan.

## Que arranque solo en Linux

El paquete de Linux trae `edu-chess.service`, con las instrucciones dentro. En resumen:

```
sudo install edu-chess /usr/local/bin/
sudo install -m 644 edu-chess.service /etc/systemd/system/
sudo systemctl enable --now edu-chess
sudo journalctl -u edu-chess -n 20
```

La última orden enseña el código del primer arranque.

## Con Docker

```
docker run -d --name edu-chess --restart unless-stopped \
  -p 8080:8080 -v edu-chess:/datos ghcr.io/reasol-edu/edu-chess
docker logs edu-chess
```

## Actualizar

Cierra el programa, cambia el archivo por el nuevo y vuelve a abrirlo. Los datos no están en esa carpeta, así que no se pierden. Si hay que
convertirlos, se guarda antes una copia. Una versión antigua se niega a abrir los datos de una más nueva, para no estropearlos.

## Opciones

Si lo abres sin opciones, atiende en el puerto 8080 y abre el navegador.

| Opción | Variable | Para qué |
|---|---|---|
| `-addr :8080` | `EDU_CHESS_ADDR` | Dirección y puerto. Con `localhost:8080` solo se entra desde ese ordenador |
| `-data carpeta` | `EDU_CHESS_DATA` | Dónde guardar los datos |
| `-domain nombre` | `EDU_CHESS_DOMAIN` | Dominio, con HTTPS automático |
| `-cert` y `-key` | `EDU_CHESS_CERT`, `EDU_CHESS_KEY` | Tu propio certificado HTTPS |
| `-proxy dirección` | `EDU_CHESS_PROXY` | El servidor web que tiene delante |
| `-browser` | | Abre el navegador al arrancar |
| `-reset-password usuario` | | Le da una contraseña provisional y lo hace administrador |
| `-version` | | Enseña la versión |
