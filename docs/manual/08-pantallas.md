# Las pantallas de ajedrez

Además del navegador, se puede jugar desde un [ajedrez con pantalla táctil](https://reasol-edu.github.io/esp32-chess/). Hace falta que tenga
la **versión 0.5.0** o posterior. Desde una pantalla se juega contra quien sea: otra pantalla o un navegador.

![Una partida en la pantalla táctil](img/pantalla-partida.png)

## Conectarla al servidor

1. En la pantalla, conecta el WiFi en **Configuración**.
2. En la pantalla de nueva partida, toca **En red** y luego **Por Internet**.
3. Toca **Poner la dirección** y escríbela:

| El servidor está… | Escribe |
|---|---|
| Abierto a Internet, con su dominio | `ajedrez.example.org` |
| En la red de casa o de clase | Los números que enseña la ventana del programa, como `192.168.1.20:8080` |

Por Internet, la pantalla solo se conecta **con HTTPS** y un certificado válido. Uno hecho por ti no sirve. Cómo tenerlo está en
[Abrirlo a Internet](07-internet.md).

## Entrar

- **Como invitado:** con el nombre que se ponga en la pantalla, si el servidor [admite invitados](06-administrar.md).
- **Con tu cuenta:** se vincula una vez, y la pantalla se acuerda.

### Vincular una pantalla a tu cuenta

![La pantalla enseña un código y un QR](img/pantalla-vincular.png)

1. En la pantalla, toca **Entrar** en *Con mi cuenta*. Sale un código y un QR.
2. Escanea el QR con el móvil. O entra en la web con tu usuario, abre **Mi cuenta** y escribe el código.
3. En unos segundos, la pantalla entra sola con tu nombre.

La contraseña no se escribe nunca en la pantalla.

!!! warning "Vincula solo pantallas que tengas delante"
    Quien use esa pantalla jugará con tu nombre. Si alguien te manda un código, no lo escribas.

### Desvincularla

En la web, en **Mi cuenta**, quítala de la lista: deja de funcionar al momento. En la pantalla, **Salir de la cuenta** hace lo mismo.
Quien administra también puede desvincular las pantallas de un usuario.

## En clase

- Con las pantallas compartidas, lo más cómodo es entrar **como invitado** con un apodo.
- Ponle un **PIN** a la configuración de cada pantalla para que nadie cambie el servidor.
- Para que jueguen dos concretos, uno crea la partida **con código** y le dice el código al otro.

## Si no conecta

| La pantalla dice… | Prueba |
|---|---|
| El servidor no contesta | Comprobar la dirección y el puerto, y que el cortafuegos del ordenador deje pasar a edu-chess. |
| Su certificado no es válido | Que el certificado no haya caducado y que el archivo incluya la cadena completa. |
| El servidor está sin estrenar | Entrar desde un navegador y terminar el asistente. |
| Hay que actualizar | Actualizar lo que diga: la pantalla, en *Configuración › Versiones*, o el servidor. |
