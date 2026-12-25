# Fase 0: ¿aguanta la pantalla una partida por HTTPS?

**Sí, con una condición: la memoria del cifrado tiene que ir a la PSRAM.** Se mantiene el diseño del plan (SSE + POST, dos conexiones).

Prueba del 25-12-2026: Guition JC1060P470 (ESP32-P4 rev. 3.2) por WiFi contra `spike/` en un Mac de la misma red. TLS 1.2, certificado
ECDSA con autoridad intermedia. Firmware de prueba a partir de esp32-chess 0.4.1; no está en ningún repositorio.

| Medida | Resultado |
|---|---|
| Jugadas seguidas sin error, 62 s a toda velocidad | 407 (9 partidas), ninguna orden rechazada |
| Desde que se manda la jugada hasta ver la respuesta del rival | 137 ms de media en la red local |
| Orden por POST reutilizando la conexión | 25 ms de media |
| Abrir una conexión cifrada | 0,3 a 0,5 s |
| 3 cortes del servidor de 3 s | vuelve sola 1,3 a 1,6 s después |
| Certificado de una autoridad desconocida | lo rechaza |
| Firmware | 54 % del espacio |
| Memoria interna libre para el WiFi, en el peor momento | 34 KB con el cifrado en PSRAM; 264 bytes sin ello |

## Lo que hay que hacer en el firmware

1. **Cifrado en PSRAM.** Las bibliotecas de Arduino lo ponen en la memoria interna: las dos conexiones gastan unos 110 KB, el controlador
   del WiFi se queda sin sitio y la placa se reinicia (`assert failed: sdio_push_data_to_queue`). Pasó en 2 de las 3 pruebas largas, y en
   la tercera falló la reserva sin llegar a reiniciarse. Se arregla enlazando con `-Wl,--wrap=esp_mbedtls_mem_calloc` y reservando con
   `MALLOC_CAP_SPIRAM`.
2. **Reutilizar la conexión de las órdenes.** Si cada jugada abriera la suya, tardaría medio segundo más.
3. **Pila de 16 KB** en la tarea `guest` (se probó con ese tamaño, no con los 8 KB actuales).
4. No intentar conectar hasta que el WiFi tenga IP, o decirlo: ahora sale «El otro aparato no contesta».

El momento de menos memoria es la pantalla de fin de partida, que gasta unos 70 KB: es el que hay que vigilar.

## Sin comprobar

- Un servidor de verdad en Internet: más retardo, y un certificado de una autoridad pública.
- Redes de centros, y partidas de horas.
- La placa antigua (`_v1`).
- La pantalla se paró entre 0,4 y 1,6 s dibujando al jugar 8 veces por segundo. Con el rival tardando 1,5 s no pasó durante la partida.

## Biblioteca de ajedrez

`corentings/chess` v2 (MIT) acierta en las seis posiciones de referencia, y se adopta. Su huella de posición (`Hash`) incluye los
contadores y no sirve para la triple repetición; `internal/rules` compara el FEN.
