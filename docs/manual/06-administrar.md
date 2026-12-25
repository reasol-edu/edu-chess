# Administrar el servidor

Quien administra ve el botón **Administrar** en la pantalla de inicio.

![Página de administración](img/administrar.png)

## Usuarios

Solo tú puedes crear cuentas: no hay registro libre. Con **Nuevo usuario** das de alta a una persona. Te enseña su **contraseña
provisional** una sola vez, y al entrar tendrá que cambiarla.

Pulsa **Cambiar** en un usuario para:

- cambiar su usuario o el nombre con el que juega;
- darle permiso para administrar;
- **bloquearlo**: no puede entrar y se cierran sus sesiones, pero conserva sus partidas;
- darle una **contraseña nueva** si la ha olvidado;
- cerrar sus sesiones y desvincular sus pantallas;
- **borrarlo**: se cierran sus partidas a medias, y en las terminadas quedará como *Eliminado*.

![Cambiar un usuario](img/usuario.png)

Siempre tiene que quedar un administrador.

## Dar de alta una clase

Pulsa **Dar de alta una clase** y pega la lista, con un nombre por línea.

![Alta de una clase](img/clase.png)

A «Ana García» le tocará el usuario `ana.garcia` y jugará como *Ana*. Si se repite, se le añade un número. Si prefieres elegirlo tú, escribe
`usuario; nombre; contraseña`. También vale lo que copies de una hoja de cálculo con esas columnas.

Al terminar sale la tabla de contraseñas. **Imprímela en ese momento**, porque no se vuelve a enseñar.

![Contraseñas provisionales de la clase](img/clase-hecha.png)

## Invitados

En *Ajustes*, **Admitir invitados** decide si se puede entrar solo con un nombre. Si lo quitas, los que estén jugando acaban su partida y no
entra nadie más. Para echarlos ya, usa **Expulsar ya a los invitados**: sus partidas se cierran sin resultado.

## Cuando alguien se desconecta

| Ajuste | De fábrica |
|---|---|
| La partida queda suspendida | A los 60 segundos |
| El rival puede darla por ganada | A los 7 días |
| Si no vuelve ninguno, se anula | A los 30 días |
| El reloj deja de pararse | En el tercer corte |

Los cambios valen para las partidas nuevas. Las que ya están empezadas siguen con las reglas que tenían.

## Partidas

*Partidas sin acabar* las enseña todas, también las privadas. **Cerrar** termina una sin resultado.

## Copias de seguridad

Cada día se guarda una copia en la carpeta `copias`, dentro de la de datos, y se conservan las 7 últimas. En *Mantenimiento* puedes
descargar una en cualquier momento. Guarda alguna **fuera de ese ordenador**.

Para recuperar una copia, cierra el programa, borra `edu-chess.db`, `edu-chess.db-wal` y `edu-chess.db-shm` de la carpeta de datos, y pon
la copia en su lugar con el nombre `edu-chess.db`.

## Si pierdes tu contraseña de administración

En el ordenador del servidor, cierra el programa y escribe:

```
edu-chess -reset-password tu-usuario
```

Si lo tienes con `-data` u otras opciones, añade también esa.
