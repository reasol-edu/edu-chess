# edu-chess: propuesta

Servidor para jugar al ajedrez por Internet entre dos personas, desde un navegador o desde las pantallas de
[esp32-chess](https://github.com/reasol-edu/esp32-chess).

Estado: **terminadas las seis fases** (de la 0 hay [resultados](FASE0.md)). Sin probar: dos pantallas entre sí, Windows, un móvil de verdad,
el certificado automático en un servidor público y las acciones de GitHub.
Lo marcado con ➕ no estaba en la petición y sigue sin confirmar expresamente.

## 1. Qué es

Un programa que se descarga, se abre y ya funciona, en Windows, Linux y macOS. Sirve la página web, guarda las partidas y hace de
árbitro: el servidor tiene la partida buena, valida cada jugada y lleva los relojes. Navegadores y pantallas son solo jugadores.

Fuera de la primera versión: jugar contra la máquina, torneos, clasificación, chat y varios servidores conectados entre sí.
El chat se descarta a propósito: juegan menores y obligaría a moderar.

## 2. Tecnología

Decidido: **Go**. La comparación que se hizo:

| | Go | Symfony + FrankenPHP (como nexo-fp) |
|---|---|---|
| Entrega | un solo archivo, sin instalar nada | carpeta con PHP, DLL y scripts de arranque |
| Mac con Intel | sí | no hay binario oficial reciente |
| Relojes y presencia | en memoria, dentro del propio programa | requiere procesos aparte y Mercure |
| HTTPS automático | incluido | incluido (Caddy) |
| Mantenimiento | lenguaje nuevo en tus proyectos | lo conoces y puedes reutilizar usuarios, 2FA y empaquetado |

Lo que decide es que una partida es estado vivo: relojes que vencen, gente que se cae y vuelve. En un proceso que no termina es
sencillo; en PHP hay que montarlo alrededor.

Con Go:

- **Base de datos:** SQLite en un archivo, con un controlador sin C para poder compilar todos los sistemas desde uno.
- **Web:** HTML, CSS y JavaScript sin framework ni paso de compilación, incrustados en el programa. El tablero y las piezas parten de
  la página actual de esp32-chess.
- **Reglas:** la biblioteca `corentings/chess`, ya validada con posiciones de referencia.
- **Licencia:** GPL v3, porque se reutilizan la página y las piezas.
- **Sistemas:** Windows x64, Linux x64 y ARM64 (Raspberry Pi), macOS Intel y Apple Silicon; además, imagen Docker.

## 3. Cómo llega a Internet

Es la parte que no resuelve el programa solo: el ordenador que lo ejecute tiene que ser accesible desde fuera.

| Situación | Qué hace falta |
|---|---|
| Probar o jugar en la red local | nada: abrirlo |
| Servidor alquilado o del centro | un dominio; el programa obtiene y renueva el certificado HTTPS |
| Detrás de Caddy, nginx o Apache | modo «tras proxy», indicando de qué proxy fiarse |
| Ordenador de casa | dominio y abrir puertos en el router; imposible si el operador usa CG-NAT |
| Casa con CG-NAT | un túnel (Cloudflare, Tailscale…); hay que probar que no retiene los mensajes en directo |

Por Internet, siempre HTTPS. Sin HTTPS solo se admiten direcciones de red local, y se avisa de que las contraseñas viajan sin cifrar.

## 4. Usuarios

| | Invitado | Usuario | Administrador |
|---|---|---|---|
| Ver el lobby, crear partidas y unirse | sí, si se permite | sí | sí |
| Mirar partidas | las abiertas a todos | también las abiertas a usuarios | también |
| Recuperar una partida desde otro aparato | no | sí | sí |
| Historial | no | sí | sí |
| Vincular pantallas | no | sí | sí |
| Gestionar | no | no | sí |

- **Invitado:** elige nombre y entra. Se le reconoce por el navegador o la pantalla; si borra los datos, pierde el acceso a sus partidas.
  En el lobby lleva la etiqueta «invitado», para que nadie se haga pasar por un usuario.
- **Usuario:** nombre de acceso, contraseña y nombre visible de hasta 10 caracteres (el límite de la pantalla). No se pide correo.
- **Altas:** las hace solo el administrador; no hay registro libre.
- **Contraseña olvidada:** el administrador genera una provisional, que hay que cambiar al entrar.
- **Primer arranque:** un asistente crea el administrador y pregunta si se admiten invitados. Pide un código que solo aparece en la
  ventana del programa, para que no se adelante alguien desde Internet. Hay una orden de consola para recuperar el acceso.

**Panel de administración:** crear, editar, bloquear y borrar usuarios; cambiar contraseñas; cerrar sesiones; desvincular pantallas;
permitir o denegar invitados; ver y cerrar partidas; descargar una copia de seguridad.
Alta de una clase entera pegando una lista o un CSV.

**Al denegar invitados** no entra ninguno nuevo; los que están jugando acaban su partida. ➕ Un botón aparte los expulsa ya.

**Al borrar un usuario**, sus partidas acabadas quedan como «Jugador eliminado» y las pendientes se cierran sin resultado.

## 5. Partidas

### Crear
- Color: blancas, negras o al azar.
- Reloj: sin reloj, 3, 5, 10 o 15 minutos, los que ya conoce la pantalla.
- Quién puede mirar: **nadie** (de fábrica), **usuarios** o **todos**, invitados incluidos.
- Quién puede jugar: todos o solo usuarios.
- «Solo con código»: no sale en el lobby y se comparte un código corto, también como enlace. Sirve para jugar con una persona concreta.

Quien pulsa *Unirse* entra directamente; el primero se queda el sitio.

### Estados

```
buscando rival ──se une alguien──► en curso ──mate, tablas, rendición o tiempo──► terminada
      │                             │    ▲
      │ se va el creador            │    │ están los dos
      ▼                             ▼    │
   retirada                       suspendida ──caduca o la cierran──► terminada o anulada
```

| Situación | Qué pasa |
|---|---|
| Alguien deja de dar señales | a los 6 s (70 s con la pestaña oculta, porque el navegador apenas le deja) se para el reloj y se le devuelve ese tiempo, como ahora en la red local; el otro ve «Se ha cortado…» |
| Vuelve antes de 60 s | sigue la partida sin más |
| Pasan 60 s | **suspendida**: el otro puede irse al lobby y empezar otra |
| Vuelve uno solo | espera en el tablero; al otro le sale el aviso «Ana te espera» si está en el lobby |
| Están los dos | se reanuda con los relojes como estaban |
| Uno falta 7 días | el que sí ha vuelto puede darla por ganada o anularla |
| Nadie vuelve en 30 días | se anula |
| Se cierra o reinicia el servidor | las partidas en curso se recuperan como suspendidas, sin gastar reloj |
| El creador se va antes de que llegue nadie | a los 60 s la partida desaparece del lobby |

Para que cortar la conexión no sirva para ganar tiempo a pensar, a partir del tercer corte de la misma persona en una partida el
reloj deja de pararse.

El administrador puede cambiar estos valores:

| Ajuste | De fábrica | Admite |
|---|---|---|
| Espera antes de suspender | 60 s | de 15 s a 10 min |
| Ausencia para poder ganarla o anularla | 7 días | de 1 a 90 días, o nunca |
| Abandono de los dos hasta anularla | 30 días | de 1 a 365 días, o nunca |
| Corte a partir del cual el reloj no se para | el tercero | del 1.º al 20.º, o sin límite |

Cada partida se queda con los valores que había al crearla: cambiarlos no altera las que ya están empezadas.

➕ Cada persona tiene como mucho una partida buscando rival o en curso, y hasta 10 suspendidas.

Se conservan de la red local: pedir deshacer (el rival acepta o no), rendirse y revancha con los colores cambiados.
Se añade ofrecer tablas, primero en la web.

### Lobby
1. **Mis partidas**, arriba y solo si las hay: la que tengo a medias y las suspendidas, con *Continuar*.
2. **Buscan rival**: quién, color que te toca, reloj y *Unirse*.
3. **En curso**: jugadores, número de jugadas y *Mirar*, o un candado si no se puede.
4. **Suspendidas**: ocultas tras «Mostrar suspendidas (3)».

La lista se actualiza sola. Quien mira no ve más que el tablero, los nombres y el reloj; los jugadores ven cuántos miran.

### Historial
Cada usuario repasa sus partidas acabadas jugada a jugada y las descarga en PGN.

## 6. Pantallas

En la red local una pantalla es la que manda y la otra la invitada. Aquí las dos son invitadas del servidor, así que se aprovecha el
modo invitado que ya existe: el mensaje con la partida (tablero, relojes, jugadas legales) puede mantenerse casi igual.

**Lo que falta en el firmware** (irá en esp32-chess, no aquí):

- Configuración: dirección del servidor y *Probar conexión*.
- *Jugar por Internet*: lobby, crear partida, unirse, mirar y retomar las suspendidas.
- Conexión por nombre y HTTPS; hoy solo sabe hablar por IP y sin cifrar. El HTTPS ya se usa para las actualizaciones, pero habrá que
  añadir más autoridades de certificación.
- Mostrar que el rival se ha cortado: el mensaje actual da por hecho que está siempre.
- Lo nuevo se guarda aparte de los ajustes actuales, para no impedir volver a una versión anterior.

**Entrar desde la pantalla**, sin teclear contraseñas:
1. La pantalla enseña un código de 6 caracteres y un QR.
2. El usuario lo confirma en la web, con su sesión abierta.
3. La pantalla queda vinculada y se puede desvincular desde la web en cualquier momento.

También puede entrar como invitada, solo con un nombre. ➕ En una pantalla compartida, como la de un aula, conviene lo segundo o un
usuario propio del aula.

Las partidas de Internet se guardan en el servidor y no ocupan los huecos de la pantalla. El juego en la red local sigue igual y no
necesita servidor.

## 7. Comunicación

El servidor envía por SSE y recibe órdenes por POST, como ahora. Atraviesa bien los proxys, el navegador reconecta solo y ya está
probado en la pantalla. Cambios respecto a la red local:

- API propia bajo `/api/v1`, con su versión. El servidor admite también la anterior: no se actualizarán a la vez todas las pantallas.
- La pantalla reutiliza la conexión HTTPS entre jugadas; abrir una por jugada la haría lenta.
- Cada orden dice sobre qué partida y jugada actúa, así que repetirla tras un corte no hace daño.
- Los que miran reciben lo mismo sin las jugadas legales ni los botones.

| Ruta | Para qué |
|---|---|
| `GET /api/v1/hello` | versión del servidor, si admite invitados |
| `POST /api/v1/session`, `/guest`, `/device` | entrar con contraseña, como invitado o con pantalla |
| `GET /api/v1/lobby/events` | lista de partidas en directo |
| `POST /api/v1/games` | crear |
| `POST /api/v1/games/{id}/join` | unirse |
| `GET /api/v1/games/{id}/events` | partida en directo, para jugar o mirar |
| `POST /api/v1/games/{id}/cmd` | jugar, rendirse, deshacer, tablas, revancha |
| `GET /api/v1/games/{id}/pgn` | descargar |
| `/api/v1/admin/…` | administración |

## 8. Datos

- `users`: acceso, nombre visible, contraseña cifrada (Argon2id), papel, bloqueado.
- `sessions` y `devices`: solo el resumen de la clave, nunca la clave; caducidad y último uso.
- `guests`: nombre y última visita. Se borran a los 30 días sin partidas pendientes.
- `games`: jugadores, opciones, reglas de cortes, estado, resultado, relojes y fechas.
- `moves`: partida, número, jugada y tiempo restante.
- `settings`: invitados, reglas de cortes, nombre del servidor.

Cada jugada se guarda antes de confirmarla. ➕ Copia diaria automática; se conservan 7. Al actualizar, la base de datos se convierte
sola tras hacer una copia, y un programa más antiguo se niega a abrirla.

## 9. Seguridad

- Límite de intentos por cuenta y por dirección al entrar, crear invitados y probar códigos.
- Sesión del navegador en cookie `HttpOnly` y `SameSite`; comprobación de origen en cada orden.
- Permisos comprobados en el servidor: una partida cerrada a mirones no se envía, no solo se oculta.
- Topes de conexiones, partidas por persona y tamaño de los mensajes.
- Mínimos datos personales: sin correo, sin publicidad y sin servicios externos. Las direcciones IP no se guardan en la base de datos.

## 10. Organización del código

```
cmd/edu-chess/        arranque, opciones y órdenes de consola
internal/rules/       ajedrez: jugadas legales, final, notación y PGN
internal/match/       una partida: turnos, reloj, cortes, deshacer (sin red ni base de datos)
internal/lobby/       partidas vivas, presencia y avisos
internal/store/       SQLite y conversiones de versión
internal/auth/        contraseñas, sesiones, invitados y pantallas
internal/web/         API, SSE y administración
web/                  página
docs/                 plan, API y manual
```

## 11. Fases

Cada fase acaba en algo que se puede usar, con sus pruebas, un commit por cambio.

| Fase | Contenido | Se da por buena cuando |
|---|---|---|
| **0. Prueba de riesgos** | servidor mínimo con HTTPS y firmware de prueba | la placa juega 90 jugadas por HTTPS sin errores; medidos memoria, tiempo por jugada y reconexión |
| **1. Jugar** | reglas, partidas, relojes, SQLite, invitados y web en móvil y ordenador | dos navegadores acaban una partida, y otra sobrevive a cerrar el servidor |
| **2. Lobby y cortes** | lobby completo, suspender y retomar, mirar, partida con código, tablas, revancha | pasan todas las situaciones de la tabla de estados |
| **3. Usuarios** | asistente inicial, acceso, administración, reglas de cortes configurables, alta de una clase, permisos, historial y PGN | cada permiso de la tabla tiene su prueba, también saltándose la página |
| **4. Publicable** | HTTPS automático, modo proxy, copias, paquetes, Docker, manual | el paquete arranca en los tres sistemas desde cero → **edu-chess 0.1.0** |
| **5. Pantallas** | vincular, lobby y juego en el firmware | partida pantalla–navegador y pantalla–pantalla por Internet → **esp32-chess 0.5.0** |

La fase 0 iba primero porque era lo único que podía obligar a cambiar el diseño. La placa lleva bien las dos conexiones cifradas, así que
se mantiene.

**Pruebas:** reglas con posiciones de referencia; partida y relojes con hora simulada; cortes, repeticiones y dos personas uniéndose a
la vez; páginas con navegador real en tamaño de móvil y de ordenador; carga con 200 partidas simultáneas. En GitHub, en los tres sistemas.

## 12. Riesgos

| Riesgo | Qué se hace |
|---|---|
| Memoria de la placa con HTTPS y la interfaz a la vez | medido: hay que llevar el cifrado a la PSRAM ([fase 0](FASE0.md)) |
| Windows y macOS avisan de «programa desconocido» porque no va firmado | explicarlo en el manual; firmarlo cuesta dinero y se puede decidir después |
| Certificado de una autoridad que la pantalla no conoce | incluir las habituales y dar un mensaje claro |
| Redes de centros que cortan conexiones largas | latidos y reconexión; probarlo en un centro real |
| Datos de menores si lo usa un centro | recoger lo mínimo; la decisión legal es del centro |

## 13. Decisiones

Tomadas el 25-12-2026:

1. **Go.**
2. **Alojamiento sin decidir:** se empieza en la red local. El modo con dominio y el modo proxy se hacen en la fase 4; conviene saber
   dónde irá antes de llegar a ella.
3. **Reglas de los cortes:** las propuestas, configurables por el administrador.
4. **Añadidos:** partida con código, ofrecer tablas y alta de una clase. Sin registro libre.
