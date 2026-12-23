package server

import (
	"net"
	"net/http"
	"strings"
)

// useForwardedAddress makes RemoteAddr the visitor's address behind Vercel's
// proxy, so rate limits are per visitor. Only enable it where the platform
// overwrites these headers; elsewhere a client could forge them.
func useForwardedAddress(next http.Handler, trusted bool) http.Handler {
	if !trusted {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, header := range []string{"X-Vercel-Forwarded-For", "X-Real-Ip"} {
			value, _, _ := strings.Cut(r.Header.Get(header), ",")
			if ip := net.ParseIP(strings.TrimSpace(value)); ip != nil {
				r.RemoteAddr = ip.String()
				break
			}
		}
		next.ServeHTTP(w, r)
	})
}
