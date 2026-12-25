# Si se corta la conexión

No pasa nada: **las partidas se guardan en el servidor** jugada a jugada.

## Si te vas tú

Vuelve a abrir la página. En *Mis partidas* estará la que dejaste a medias, y con borde amarillo si te toca. Pulsa **Continuar**.

![Una partida a medias en la pantalla de inicio](img/mis-partidas.png)

## Si se va tu rival

A los pocos segundos verás un «zzz» junto a su nombre. **El reloj se para** y se le devuelve el tiempo que se le había contado sin estar.
En cuanto vuelva, la partida sigue sola.

![El rival se ha cortado y el reloj está parado](img/cortado.png)

Si tarda, la partida queda **suspendida**: puedes salir y empezar otra. Cuando tu rival vuelva a esa partida, en *Mis partidas* te avisará
de que te espera.

| Tiempo sin tu rival | Qué pasa |
|---|---|
| 1 minuto | La partida queda suspendida |
| 7 días | Puedes darla por ganada o anularla |
| 30 días sin ninguno de los dos | Se anula sola |

!!! warning "Cortarse no da tiempo para pensar"
    A partir del **tercer corte** de la misma persona en una partida, su reloj ya no se para.

Estos valores son los de fábrica. Quien administra el servidor puede [cambiarlos](06-administrar.md).

## Si falla el servidor

Sale un aviso rojo y la página lo sigue intentando. Cuando el servidor vuelve, la partida continúa donde estaba, sin que nadie haya
gastado reloj.

![Aviso de que no hay conexión con el servidor](img/sin-conexion.png)
