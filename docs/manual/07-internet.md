# Abrirlo a Internet

Para que se pueda entrar desde fuera de tu red hacen falta dos cosas: que el servidor sea **accesible** y que use **HTTPS**.

!!! warning "Nunca sin HTTPS"
    Sin HTTPS, cualquiera que esté por el camino puede leer las contraseñas. El programa te avisa al arrancar cuando no lo usa.

## ¿Qué caso es el tuyo?

| Dónde está el servidor | Qué hacer |
|---|---|
| Un servidor alquilado, con un dominio | [Con un dominio](#con-un-dominio) |
| Un servidor que ya tiene páginas web | [Detrás de otro servidor web](#detras-de-otro-servidor-web) |
| Un ordenador en casa | [Desde casa](#desde-casa) |

## Con un dominio

Haz que el dominio apunte a la dirección del servidor y arranca con:

```
edu-chess -domain ajedrez.example.org
```

El programa consigue el certificado de Let's Encrypt y lo renueva solo. Necesita los puertos **80 y 443** libres y abiertos. En Linux, el
servicio que viene en el paquete ya tiene permiso para usarlos: pon el dominio con `sudo systemctl edit edu-chess`:

```
[Service]
Environment=EDU_CHESS_DOMAIN=ajedrez.example.org
```

Al usarlo aceptas las condiciones de Let's Encrypt.

## Detrás de otro servidor web

Si ya tienes Caddy, nginx o Apache, que se ocupe él del HTTPS. Dile a edu-chess desde qué dirección le llegarán las peticiones, para que
sepa quién es quién:

```
edu-chess -addr localhost:8080 -proxy 127.0.0.1
```

Con **Caddy**:

```
ajedrez.example.org {
    reverse_proxy localhost:8080
}
```

Con **nginx**, dentro del `server` que ya tiene el certificado:

```
location / {
    proxy_pass http://localhost:8080;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header Connection "";
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_read_timeout 1h;
}
```

!!! note "Tiene que estar en la raíz del dominio"
    Usa un dominio o subdominio para edu-chess. No funciona dentro de una carpeta, como `example.org/ajedrez/`.

## Desde casa

Necesitas un dominio, aunque sea de los gratuitos, que apunte a la dirección de tu casa. En el router, reenvía los puertos 80 y 443 al
ordenador del servidor, y arráncalo con `-domain`.

Algunos operadores comparten la misma dirección entre varios clientes (se llama **CG-NAT**), y entonces no se puede. Tienes dos salidas:

- pedir al operador una dirección propia;
- usar un **túnel**, como los de Cloudflare o Tailscale: un programa que conecta tu ordenador con un servidor suyo que sí es accesible.
  Arranca edu-chess con `-addr localhost:8080 -proxy 127.0.0.1` y dile al túnel que envíe ahí las visitas.

!!! warning "Prueba el túnel antes de fiarte"
    edu-chess envía las jugadas por una conexión que se queda abierta. Algunos túneles, sobre todo los de prueba, las retienen y las
    jugadas no llegan. Juega una partida entre dos aparatos antes de invitar a nadie.

## Antes de abrirlo

- Decide si de verdad quieres **invitados**: cualquiera que dé con la dirección podrá entrar.
- Usa una contraseña larga en tu cuenta de administración.
- Mantén el programa actualizado.
