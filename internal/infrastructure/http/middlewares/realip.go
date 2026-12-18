// RealIP sets r.RemoteAddr to the client IP, reading X-Forwarded-For only from trusted proxies.
package middlewares

import (
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

func RealIP(trusted []netip.Prefix) func(http.Handler) http.Handler {
	isTrusted := func(addr netip.Addr) bool {
		return slices.ContainsFunc(trusted, func(p netip.Prefix) bool { return p.Contains(addr) })
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				host = r.RemoteAddr
			}

			peer, err := netip.ParseAddr(host)
			if err != nil || !isTrusted(peer) {
				r.RemoteAddr = host
				next.ServeHTTP(w, r)
				return
			}

			client := peer
			hops := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
			for i := len(hops) - 1; i >= 0; i-- {
				addr, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
				if err != nil {
					break
				}
				client = addr
				if !isTrusted(addr) {
					break
				}
			}

			r.RemoteAddr = client.String()
			next.ServeHTTP(w, r)
		})
	}
}
