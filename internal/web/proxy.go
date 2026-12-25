package web

import (
	"net/http"
	"net/netip"
	"strings"
)

// Proxies son las direcciones de los servidores que hay delante, si los hay (Caddy, nginx, un túnel…). Solo a ellos se les cree cuando
// dicen de quién viene una petición: si no, cualquiera podría hacerse pasar por otra dirección y saltarse los límites.
type Proxies []netip.Prefix

// ParseProxies entiende "127.0.0.1, 10.0.0.0/8".
func ParseProxies(s string) (out Proxies, err error) {
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x == "" {
			continue
		}
		p, err := netip.ParsePrefix(x)
		if err != nil {
			a, err2 := netip.ParseAddr(x)
			if err2 != nil {
				return nil, err2
			}
			p = netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen())
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

func (p Proxies) trust(a netip.Addr) bool {
	for _, x := range p {
		if x.Contains(a) {
			return true
		}
	}
	return false
}

func peer(r *http.Request) netip.Addr {
	a, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	return a.Addr().Unmap()
}

// address dice de dónde viene de verdad: la última dirección de la cadena que no es de un proxy nuestro.
func (s *Server) address(r *http.Request) string {
	a := peer(r)
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0 && s.proxies.trust(a); i-- {
		x, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		a = x.Unmap()
	}
	if a.Is6() { // en casa se reparte un /64 entero: cuenta como una sola dirección
		if p, err := a.WithZone("").Prefix(64); err == nil {
			return p.String()
		}
	}
	return a.String()
}

// secure: el navegador ha llegado por HTTPS, aquí o hasta el proxy.
func (s *Server) secure(r *http.Request) bool {
	return r.TLS != nil || s.proxies.trust(peer(r)) && r.Header.Get("X-Forwarded-Proto") == "https"
}
