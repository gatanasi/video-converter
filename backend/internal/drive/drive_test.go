package drive

import (
	"bytes"
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestClient returns a client for a local server that records each request and
// answers it with body.
func newTestClient(t *testing.T, body string) (*Client, *[]*http.Request) {
	t.Helper()
	var requests []*http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	client := NewClient("test-api-key")
	client.BaseURL = server.URL + "/files"
	return client, &requests
}

func TestClientSendsAPIKeyInHeaderOnly(t *testing.T) {
	client, requests := newTestClient(t, `{"files":[]}`)

	_, err := client.ListVideos(t.Context(), "folder-id")
	require.NoError(t, err)
	require.NoError(t, client.DownloadFile(t.Context(), "file-id", filepath.Join(t.TempDir(), "video.mp4"), 1024))

	require.Len(t, *requests, 2)
	for _, r := range *requests {
		assert.Equal(t, "test-api-key", r.Header.Get("X-Goog-Api-Key"), r.URL.Path)
		assert.NotContains(t, r.URL.String(), "test-api-key")
	}
}

func TestClientEscapesIDs(t *testing.T) {
	client, requests := newTestClient(t, `{"files":[]}`)

	_, err := client.ListVideos(t.Context(), `x' or '\`)
	require.NoError(t, err)
	require.NoError(t, client.DownloadFile(t.Context(), "../about?fields=*&x=", filepath.Join(t.TempDir(), "video.mp4"), 1024))

	require.Len(t, *requests, 2)
	assert.Contains(t, (*requests)[0].URL.Query().Get("q"), `'x\' or \'\\' in parents and `)
	assert.Equal(t, "/files/..%2Fabout%3Ffields=%2A&x=?alt=media", (*requests)[1].RequestURI)
}

// Drive also lists the files in the trash unless the query excludes them.
func TestListVideos_Query(t *testing.T) {
	client, requests := newTestClient(t, `{"files":[]}`)

	_, err := client.ListVideos(t.Context(), "folder-id")
	require.NoError(t, err)

	require.Len(t, *requests, 1)
	assert.Equal(t, "'folder-id' in parents and mimeType contains 'video' and trashed = false", (*requests)[0].URL.Query().Get("q"))
}

func TestErrorWithoutAPIKeyIsNotRewritten(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":{"message":"File not found","code":404}}`, http.StatusNotFound)
	}))
	t.Cleanup(server.Close)

	// An empty key must not turn the redaction into "insert the marker between every byte".
	client := &Client{BaseURL: server.URL + "/files"}
	_, err := client.ListVideos(t.Context(), "folder-id")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "File not found")
	assert.NotContains(t, err.Error(), "[REDACTED]")
}

func TestDownloadFile_RespectsMaximumSize(t *testing.T) {
	const content = "0123456789"
	for name, reportLength := range map[string]bool{"reported size": true, "unreported size": false} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if !reportLength {
					_ = http.NewResponseController(w).Flush() // The headers go out without a Content-Length
				}
				_, _ = w.Write([]byte(content))
			}))
			t.Cleanup(server.Close)
			client := &Client{BaseURL: server.URL + "/files"}
			path := filepath.Join(t.TempDir(), "video.mp4")

			require.Error(t, client.DownloadFile(t.Context(), "file-id", path, int64(len(content)-1)))
			assert.NoFileExists(t, path)

			require.NoError(t, client.DownloadFile(t.Context(), "file-id", path, int64(len(content))))
			saved, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, content, string(saved))
		})
	}
}

// eachRequest runs a test for both kinds of requests.
func eachRequest(t *testing.T, test func(t *testing.T, send func(client *Client) error)) {
	t.Helper()
	for name, send := range map[string]func(t *testing.T, client *Client) error{
		"list": func(t *testing.T, client *Client) error {
			_, err := client.ListVideos(t.Context(), "folder-id")
			return err
		},
		"download": func(t *testing.T, client *Client) error {
			return client.DownloadFile(t.Context(), "file-id", filepath.Join(t.TempDir(), "video.mp4"), 1024)
		},
	} {
		t.Run(name, func(t *testing.T) { test(t, func(client *Client) error { return send(t, client) }) })
	}
}

func TestRedirectsKeepAPIKeyOnDrive(t *testing.T) {
	eachRequest(t, func(t *testing.T, send func(client *Client) error) {
		other, requestsToOther := newTestClient(t, `{"files":[]}`)

		var moved []string // The keys that arrived after a redirect to the same host
		mux := http.NewServeMux()
		server := httptest.NewServer(mux)
		t.Cleanup(server.Close)
		mux.Handle("/same/", http.RedirectHandler("/moved", http.StatusFound))
		mux.Handle("/same", http.RedirectHandler("/moved", http.StatusFound))
		mux.HandleFunc("/moved", func(w http.ResponseWriter, r *http.Request) {
			moved = append(moved, r.Header.Get(apiKeyHeader))
			_, _ = io.WriteString(w, `{"files":[]}`)
		})
		mux.Handle("/other/", http.RedirectHandler(other.BaseURL, http.StatusFound))
		mux.Handle("/other", http.RedirectHandler(other.BaseURL, http.StatusFound))

		require.NoError(t, send(&Client{APIKey: "test-api-key", BaseURL: server.URL + "/same"}))
		assert.Equal(t, []string{"test-api-key"}, moved)

		require.NoError(t, send(&Client{APIKey: "test-api-key", BaseURL: server.URL + "/other"}))
		require.Len(t, *requestsToOther, 1)
		assert.Empty(t, (*requestsToOther)[0].Header.Get(apiKeyHeader), "another host received the key")
	})
}

func TestCheckRedirect(t *testing.T) {
	const drive = "https://drive.test/files"
	request := func(address string) *http.Request {
		req, err := http.NewRequest(http.MethodGet, address, nil)
		require.NoError(t, err)
		req.Header.Set(apiKeyHeader, "test-api-key")
		return req
	}

	for name, tt := range map[string]struct {
		via     []string
		to      string
		wantKey bool
	}{
		"same host":                 {[]string{drive}, "https://drive.test/moved", true},
		"other host":                {[]string{drive}, "https://other.test/files", false},
		"other port":                {[]string{drive}, "https://drive.test:8443/files", false},
		"HTTP instead of HTTPS":     {[]string{drive}, "http://drive.test/files", false},
		"further on the other host": {[]string{drive, "https://other.test/a"}, "https://other.test/b", false},
		"back from another host":    {[]string{drive, "https://other.test/a"}, drive, false},
	} {
		t.Run(name, func(t *testing.T) {
			var via []*http.Request
			for _, address := range tt.via {
				via = append(via, request(address))
			}
			next := request(tt.to)

			require.NoError(t, checkRedirect(next, via))
			assert.Equal(t, tt.wantKey, next.Header.Get(apiKeyHeader) != "")
		})
	}

	t.Run("ends after 10 redirects", func(t *testing.T) {
		via := slices.Repeat([]*http.Request{request(drive)}, 10)
		assert.NoError(t, checkRedirect(request(drive), via[:9]))
		assert.Error(t, checkRedirect(request(drive), via))
	})
}

// net/http sends a header value without surrounding whitespace, so such a key works. Drive then
// names the key without the whitespace too.
func TestAPIKeyWithWhitespaceIsRedacted(t *testing.T) {
	eachRequest(t, func(t *testing.T, send func(client *Client) error) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"error":{"message":"Consumer 'api_key:`+r.Header.Get(apiKeyHeader)+`' has been suspended"}}`)
		}))
		t.Cleanup(server.Close)
		var logs bytes.Buffer
		original := log.Writer()
		log.SetOutput(&logs)
		t.Cleanup(func() { log.SetOutput(original) })

		client := NewClient(" test-api-key\n")
		client.BaseURL = server.URL
		err := send(client)

		require.ErrorContains(t, err, "api_key:[REDACTED]")
		assert.NotContains(t, logs.String(), "test-api-key")
	})
}

func TestErrorBodyIsNotReadWithoutLimit(t *testing.T) {
	eachRequest(t, func(t *testing.T, send func(client *Client) error) {
		const size = 256 << 20
		sent := make(chan int, 1)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
			total := 0
			for total < size {
				n, err := w.Write(make([]byte, 1<<20))
				total += n
				if err != nil {
					break
				}
			}
			sent <- total
		}))
		t.Cleanup(server.Close)

		assert.Error(t, send(&Client{BaseURL: server.URL}))
		assert.Less(t, <-sent, size)
	})
}

// A listing can take many requests. Nobody needs the rest once the browser has gone.
func TestListVideosStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		if requests == 3 {
			cancel()
		}
		_, _ = io.WriteString(w, `{"nextPageToken":"more"}`)
	}))
	t.Cleanup(server.Close)

	_, err := (&Client{BaseURL: server.URL}).ListVideos(ctx, "folder-id")

	assert.ErrorIs(t, err, context.Canceled)
	server.Close() // Waits for the last request
	assert.Equal(t, 3, requests)
}
