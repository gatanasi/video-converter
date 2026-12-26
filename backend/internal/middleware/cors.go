// Package middleware contains HTTP middleware functions
package middleware

import (
	"log"
	"net/http"
	"net/url"
	"strings"
)

// AllowedOriginsMap stores allowed origins for quick lookups.
var AllowedOriginsMap map[string]bool

// InitCORS initializes the CORS configuration.
func InitCORS(allowedOrigins []string) {
	AllowedOriginsMap = make(map[string]bool)
	hasWildcard := false
	for _, origin := range allowedOrigins {
		trimmedOrigin := strings.TrimSpace(origin)
		if trimmedOrigin == "*" {
			hasWildcard = true
			break // Wildcard overrides specific origins
		}
		if trimmedOrigin != "" {
			AllowedOriginsMap[trimmedOrigin] = true
		}
	}
	// If wildcard is present, clear specific origins and just store wildcard
	if hasWildcard {
		AllowedOriginsMap = map[string]bool{"*": true}
		log.Println("CORS initialized: Allowing all origins (*)")
	} else {
		log.Printf("CORS initialized: Allowing specific origins: %v", allowedOrigins)
	}
}

// CORS decides which web pages may use the server, and tells browsers about it. A page may if
//   - it is the server's own page (see isOwnPage), or
//   - its origin is one of the allowed origins, or these include "*".
//
// Requests of other pages are refused if they have an Origin header, as every POST and DELETE does.
// Browsers leave it out for links, images and the like, also on pages of other origins. These
// requests pass, so a GET must never change anything.
func CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")

		allowOrigin := ""
		if AllowedOriginsMap["*"] {
			allowOrigin = "*"
		} else {
			// Always, so that no cache gives this response to a page of another origin
			w.Header().Add("Vary", "Origin")
			if AllowedOriginsMap[origin] {
				allowOrigin = origin
			}
		}
		if allowOrigin != "" {
			w.Header().Set("Access-Control-Allow-Origin", allowOrigin)
			w.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS, PUT, DELETE") // Adjust methods as needed
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")     // Adjust headers as needed
		}
		allowed := allowOrigin != "" || isOwnPage(r)

		// Handle preflight (OPTIONS) requests
		if r.Method == http.MethodOptions {
			if origin != "" && allowed {
				// Preflight request is allowed, send OK status
				w.WriteHeader(http.StatusOK)
			} else {
				// Preflight request from disallowed origin or without origin header
				http.Error(w, "CORS preflight check failed", http.StatusForbidden)
			}
			return // Stop processing for OPTIONS requests
		}

		// For actual requests: if an origin was provided but not allowed, block it.
		if origin != "" && !allowed {
			http.Error(w, "CORS origin not allowed", http.StatusForbidden)
			return
		}

		// Call the next handler in the chain
		next.ServeHTTP(w, r)
	})
}

// isOwnPage reports whether a request comes from a page of this server. Browsers send an Origin
// header with every POST and DELETE, also to the page's own server. This is the rule of
// http.CrossOriginProtection:
//   - If there is a Sec-Fetch-Site header, it decides. Pages cannot set it. Browsers send it only
//     over HTTPS and to localhost.
//   - Else the host and port in Origin must be those in the Host header. A default port may be
//     missing. The scheme is not compared, because the server does not know it behind a proxy that
//     terminates TLS.
//
// Forwarded headers are not used: without a proxy, they could come from anyone.
//
// Like that rule, this one does not stop a website whose own name points at this server (DNS
// rebinding). That would take a list of the server's names, and with an incomplete list the own
// page would not work.
func isOwnPage(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "same-origin", "none":
		return true
	case "":
	default:
		return false
	}

	origin, err := url.Parse(r.Header.Get("Origin"))
	if err != nil || origin.Host == "" {
		return false
	}
	host := r.Host
	switch origin.Scheme {
	case "http":
		host = strings.TrimSuffix(host, ":80")
	case "https":
		host = strings.TrimSuffix(host, ":443")
	default:
		return false
	}
	return strings.EqualFold(origin.Host, host)
}
