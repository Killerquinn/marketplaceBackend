package middlewares

import (
	"net"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
)

// ClientIPResolver picks how the client IP is resolved and stores it in the request context.
// No trusted proxies: IP of the TCP peer. Otherwise X-Forwarded-For is walked right-to-left,
// skipping the trusted proxy ranges, so a client can't spoof its IP with headers.
// Replaces chi's deprecated RealIP, which trusted X-Forwarded-For/X-Real-IP from anyone.
func ClientIPResolver(trustedProxies []string) func(http.Handler) http.Handler {
	if len(trustedProxies) == 0 {
		return middleware.ClientIPFromRemoteAddr
	}
	return middleware.ClientIPFromXFF(trustedProxies...)
}

// ClientIP returns the resolved IP, or the TCP peer if X-Forwarded-For was unusable.
func ClientIP(r *http.Request) string {
	if ip := middleware.GetClientIP(r.Context()); ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
