package drive

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

	_, err := client.ListVideos("folder-id")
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

	_, err := client.ListVideos(`x' or '\`)
	require.NoError(t, err)
	require.NoError(t, client.DownloadFile(t.Context(), "../about?fields=*&x=", filepath.Join(t.TempDir(), "video.mp4"), 1024))

	require.Len(t, *requests, 2)
	assert.Contains(t, (*requests)[0].URL.Query().Get("q"), `'x\' or \'\\' in parents and `)
	assert.Equal(t, "/files/..%2Fabout%3Ffields=%2A&x=?alt=media", (*requests)[1].RequestURI)
}

// Drive also lists the files in the trash unless the query excludes them.
func TestListVideos_Query(t *testing.T) {
	client, requests := newTestClient(t, `{"files":[]}`)

	_, err := client.ListVideos("folder-id")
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
	_, err := client.ListVideos("folder-id")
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
