# Poner en marcha el servidor

Este capítulo es para quien vaya a tener su propio servidor de edu-chess: un docente, un centro o una familia.

## Qué necesitas

Un ordenador con Windows, Linux o macOS, que esté encendido mientras se juega. El programa es **un solo archivo** y no necesita
instalar nada más. Quien juega solo necesita un navegador.

## Arrancarlo

Abre una ventana de órdenes en la carpeta del programa y escribe `./edu-chess` (en Windows, `edu-chess`). Verás algo así:

```
edu-chess 0.1.0 en marcha. Datos en /home/ana/.config/edu-chess
  http://localhost:8080
  http://192.168.1.20:8080
Ctrl-C para cerrarlo; las partidas a medias se conservan.
```

La primera dirección vale para ese mismo ordenador; las demás, para los que estén en **la misma red**.

!!! note "El cortafuegos"
    La primera vez, el sistema puede preguntar si dejas que el programa reciba conexiones. Di que sí, o los demás no podrán entrar.

## Opciones

| Opción | Para qué |
|---|---|
| `-addr :8080` | Dirección y puerto. `-addr localhost:8080` solo deja entrar desde ese ordenador |
| `-data carpeta` | Dónde guardar los datos |
| `-version` | Enseña la versión |

## Dónde están los datos

Todo está en el archivo `edu-chess.db`, dentro de la carpeta que se enseña al arrancar.
