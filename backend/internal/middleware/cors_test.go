package middleware

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitCORS(t *testing.T) {
	t.Run("wildcard", func(t *testing.T) {
		InitCORS([]string{"*"})

		require.Len(t, AllowedOriginsMap, 1)
		assert.True(t, AllowedOriginsMap["*"])
	})

	t.Run("specific origins", func(t *testing.T) {
		origins := []string{"http://localhost:3000", "http://example.com"}
		InitCORS(origins)

		require.Len(t, AllowedOriginsMap, len(origins))
		for _, origin := range origins {
			assert.True(t, AllowedOriginsMap[origin])
		}
		assert.False(t, AllowedOriginsMap["*"])
	})

	t.Run("wildcard overrides specific", func(t *testing.T) {
		InitCORS([]string{"http://localhost:3000", "*", "http://example.com"})

		require.Len(t, AllowedOriginsMap, 1)
		assert.True(t, AllowedOriginsMap["*"])
	})
}

func TestCORS(t *testing.T) {
	const (
		page  = "https://converter.example.com" // The server's own page, behind a reverse proxy
		other = "https://other.example.com"
	)
	tests := []struct {
		name            string
		allowedOrigins  []string
		method          string
		host            string
		headers         map[string]string
		wantRefused     bool
		wantAllowOrigin string
	}{
		// The browser sends an Origin header with these, although nothing about them is cross-origin
		{name: "own page", allowedOrigins: []string{other}, method: http.MethodPost, host: "localhost:3000",
			headers: map[string]string{"Origin": "http://localhost:3000"}},
		{name: "own page deletes", allowedOrigins: []string{other}, method: http.MethodDelete, host: "192.168.1.5:3000",
			headers: map[string]string{"Origin": "http://192.168.1.5:3000"}},
		{name: "own page at an IPv6 address", allowedOrigins: []string{other}, method: http.MethodPost, host: "[::1]:3000",
			headers: map[string]string{"Origin": "http://[::1]:3000"}},
		{name: "own page behind a proxy that terminates TLS", allowedOrigins: []string{other}, method: http.MethodPost, host: "converter.example.com",
			headers: map[string]string{"Origin": page}},
		{name: "own page behind a proxy that adds the port", allowedOrigins: []string{other}, method: http.MethodPost, host: "converter.example.com:443",
			headers: map[string]string{"Origin": page}},
		{name: "own page over HTTP behind a proxy that adds the port", allowedOrigins: []string{other}, method: http.MethodPost, host: "converter.example.com:80",
			headers: map[string]string{"Origin": "http://converter.example.com"}},
		{name: "own page behind a proxy that writes the host differently", allowedOrigins: []string{other}, method: http.MethodPost, host: "Converter.Example.com",
			headers: map[string]string{"Origin": page}},
		{name: "own page behind a proxy that replaces the host", allowedOrigins: []string{other}, method: http.MethodPost, host: "localhost:3000",
			headers: map[string]string{"Origin": page, "Sec-Fetch-Site": "same-origin"}},
		{name: "own page, sent by the user", allowedOrigins: []string{other}, method: http.MethodPost, host: "localhost:3000",
			headers: map[string]string{"Origin": page, "Sec-Fetch-Site": "none"}},
		{name: "own page is also listed", allowedOrigins: []string{page}, method: http.MethodPost, host: "converter.example.com",
			headers: map[string]string{"Origin": page}, wantAllowOrigin: page},

		{name: "allowed origin", allowedOrigins: []string{other}, method: http.MethodPost, host: "converter.example.com",
			headers: map[string]string{"Origin": other, "Sec-Fetch-Site": "same-site"}, wantAllowOrigin: other},
		{name: "refused origin", allowedOrigins: []string{other}, method: http.MethodPost, host: "converter.example.com",
			headers: map[string]string{"Origin": "https://evil.example"}, wantRefused: true},
		{name: "refused origin that only reads", allowedOrigins: []string{other}, method: http.MethodGet, host: "converter.example.com",
			headers: map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"}, wantRefused: true},
		{name: "other port of the same host", allowedOrigins: []string{other}, method: http.MethodPost, host: "localhost:3000",
			headers: map[string]string{"Origin": "http://localhost:8080", "Sec-Fetch-Site": "same-site"}, wantRefused: true},
		// The proxy hides the difference, but the browser knows it
		{name: "own host without TLS", allowedOrigins: []string{other}, method: http.MethodPost, host: "converter.example.com",
			headers: map[string]string{"Origin": "http://converter.example.com", "Sec-Fetch-Site": "cross-site"}, wantRefused: true},
		{name: "other port behind a proxy that drops the port", allowedOrigins: []string{other}, method: http.MethodPost, host: "converter.example.com",
			headers: map[string]string{"Origin": page, "Sec-Fetch-Site": "same-site"}, wantRefused: true},
		{name: "own host with another scheme", allowedOrigins: []string{other}, method: http.MethodPost, host: "converter.example.com",
			headers: map[string]string{"Origin": "ftp://converter.example.com"}, wantRefused: true},
		{name: "host that only starts like the own one", allowedOrigins: []string{other}, method: http.MethodPost, host: "converter.example.com",
			headers: map[string]string{"Origin": page + ".evil.example"}, wantRefused: true},
		{name: "forwarded host is not trusted", allowedOrigins: []string{other}, method: http.MethodPost, host: "converter.example.com",
			headers: map[string]string{"Origin": "https://evil.example", "X-Forwarded-Host": "evil.example"}, wantRefused: true},
		{name: "opaque origin", allowedOrigins: []string{other}, method: http.MethodPost, host: "converter.example.com",
			headers: map[string]string{"Origin": "null"}, wantRefused: true},
		{name: "empty list of origins", allowedOrigins: []string{}, method: http.MethodPost, host: "converter.example.com",
			headers: map[string]string{"Origin": other}, wantRefused: true},

		{name: "no origin", allowedOrigins: []string{other}, method: http.MethodGet, host: "converter.example.com"},

		{name: "wildcard", allowedOrigins: []string{"*"}, method: http.MethodPost, host: "converter.example.com",
			headers: map[string]string{"Origin": other}, wantAllowOrigin: "*"},
		{name: "wildcard without origin", allowedOrigins: []string{"*"}, method: http.MethodGet, host: "converter.example.com",
			wantAllowOrigin: "*"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, handled := serveCORS(tt.allowedOrigins, tt.method, tt.host, tt.headers)

			assert.Equal(t, !tt.wantRefused, handled)
			if tt.wantRefused {
				assert.Equal(t, http.StatusForbidden, res.Code)
				assert.Contains(t, res.Body.String(), "CORS origin not allowed")
			} else {
				assert.Equal(t, http.StatusOK, res.Code)
			}
			assertCORSHeaders(t, res, tt.allowedOrigins, tt.wantAllowOrigin)
		})
	}
}

func TestCORS_Preflight(t *testing.T) {
	const allowed = "https://other.example.com"
	tests := []struct {
		name            string
		allowedOrigins  []string
		origin          string
		wantCode        int
		wantAllowOrigin string
	}{
		{"allowed origin", []string{allowed}, allowed, http.StatusOK, allowed},
		{"wildcard", []string{"*"}, allowed, http.StatusOK, "*"},
		{"refused origin", []string{allowed}, "https://evil.example", http.StatusForbidden, ""},
		{"own page", []string{allowed}, "https://converter.example.com", http.StatusOK, ""},
		{"no origin", []string{"*"}, "", http.StatusForbidden, "*"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			headers := map[string]string{"Access-Control-Request-Method": http.MethodDelete}
			if tt.origin != "" {
				headers["Origin"] = tt.origin
			}
			res, handled := serveCORS(tt.allowedOrigins, http.MethodOptions, "converter.example.com", headers)

			assert.False(t, handled, "a preflight request must not reach the handler")
			assert.Equal(t, tt.wantCode, res.Code)
			assertCORSHeaders(t, res, tt.allowedOrigins, tt.wantAllowOrigin)
		})
	}
}

// serveCORS sends a request through the middleware, and reports whether it reached the handler.
func serveCORS(allowedOrigins []string, method, host string, headers map[string]string) (res *httptest.ResponseRecorder, handled bool) {
	InitCORS(allowedOrigins)
	handler := CORS(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { handled = true }))
	req := httptest.NewRequest(method, "/test", nil)
	req.Host = host
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res, handled
}

func assertCORSHeaders(t *testing.T, res *httptest.ResponseRecorder, allowedOrigins []string, wantAllowOrigin string) {
	t.Helper()
	header := res.Header()
	assert.Equal(t, wantAllowOrigin, header.Get("Access-Control-Allow-Origin"))
	if wantAllowOrigin == "" {
		assert.Empty(t, header.Get("Access-Control-Allow-Methods"))
	} else {
		assert.Contains(t, header.Get("Access-Control-Allow-Methods"), http.MethodDelete)
	}
	// Nothing needs cookies or HTTP authentication, and browsers reject this together with "*"
	assert.Empty(t, header.Get("Access-Control-Allow-Credentials"))

	if slices.Contains(allowedOrigins, "*") {
		assert.Empty(t, header.Get("Vary"), "the response is the same for every origin")
	} else {
		assert.Equal(t, "Origin", header.Get("Vary"), "a cache must not give this response to other origins")
	}
}
