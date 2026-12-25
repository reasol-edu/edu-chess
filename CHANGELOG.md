# Registro de cambios

Todos los cambios relevantes del proyecto. El formato sigue [Keep a Changelog](https://keepachangelog.com/es-ES/1.1.0/)
y las versiones, [SemVer](https://semver.org/lang/es/).

## [0.1.0] - 2026-12-25

Primera versión.

### Añadido

- Partidas entre dos personas desde el navegador, en ordenador y en móvil: reloj opcional, deshacer y tablas de acuerdo con el rival, revancha y repaso de jugadas.
- Lista de partidas que buscan rival, en curso y suspendidas. Partidas con código para jugar con alguien concreto, y mirar las de otros si lo permiten.
- Los cortes de conexión paran el reloj, y la partida se puede seguir otro día. Reglas para las ausencias largas, que se pueden cambiar.
- Invitados y usuarios con contraseña, con historial y descarga en PGN.
- Se puede jugar desde las pantallas de [esp32-chess](https://github.com/reasol-edu/esp32-chess) (versión 0.5.0 o posterior), como invitado o vinculándolas a un usuario con un QR.
- Administración: usuarios, alta de una clase entera, invitados, partidas, ajustes y copias de seguridad.
- Un solo programa para Windows, Linux y macOS, con HTTPS automático, y también como imagen de Docker.
- Manual en web y en PDF.
