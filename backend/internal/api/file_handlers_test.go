package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gatanasi/video-converter/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListFilesHandler(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		env := newHandlerTestEnv(t)

		first := filepath.Join(env.convertedDir, "video1.mp4")
		second := filepath.Join(env.convertedDir, "video2.mov")

		writeErr := os.WriteFile(first, []byte("test content 1"), 0o644)
		assert.NoError(t, writeErr)
		// Set an explicit, older timestamp for the first file to guarantee sort order
		firstTime := time.Now().Add(-1 * time.Minute)
		assert.NoError(t, os.Chtimes(first, firstTime, firstTime))

		writeErr = os.WriteFile(second, []byte("test content 2"), 0o644)
		assert.NoError(t, writeErr)

		req := httptest.NewRequest(http.MethodGet, RouteListFiles, nil)
		res := httptest.NewRecorder()

		env.handler.ListFilesHandler(res, req)

		assert.Equal(t, http.StatusOK, res.Code)

		var files []models.FileInfo
		decodeErr := json.NewDecoder(res.Body).Decode(&files)
		assert.NoError(t, decodeErr)
		assert.Len(t, files, 2)
		assert.Equal(t, "video2.mov", files[0].Name)
		assert.Equal(t, "video1.mp4", files[1].Name)
	})

	t.Run("empty directory", func(t *testing.T) {
		env := newHandlerTestEnv(t)

		req := httptest.NewRequest(http.MethodGet, RouteListFiles, nil)
		res := httptest.NewRecorder()

		env.handler.ListFilesHandler(res, req)

		assert.Equal(t, http.StatusOK, res.Code)

		var files []models.FileInfo
		decodeErr := json.NewDecoder(res.Body).Decode(&files)
		assert.NoError(t, decodeErr)
		assert.Empty(t, files)
	})
}

func TestDeleteFileHandler(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		env := newHandlerTestEnv(t)

		target := filepath.Join(env.convertedDir, "test-delete.mp4")
		writeErr := os.WriteFile(target, []byte("test content"), 0o644)
		assert.NoError(t, writeErr)

		req := httptest.NewRequest(http.MethodDelete, RouteDeleteFile+"test-delete.mp4", nil)
		res := httptest.NewRecorder()

		env.handler.DeleteFileHandler(res, req)

		assert.Equal(t, http.StatusOK, res.Code)

		var payload map[string]any
		decodeErr := json.NewDecoder(res.Body).Decode(&payload)
		assert.NoError(t, decodeErr)
		assert.True(t, payload["success"].(bool))

		_, statErr := os.Stat(target)
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("file not found", func(t *testing.T) {
		env := newHandlerTestEnv(t)

		req := httptest.NewRequest(http.MethodDelete, RouteDeleteFile+"missing.mp4", nil)
		res := httptest.NewRecorder()

		env.handler.DeleteFileHandler(res, req)

		assert.Equal(t, http.StatusOK, res.Code)

		var payload map[string]any
		decodeErr := json.NewDecoder(res.Body).Decode(&payload)
		assert.NoError(t, decodeErr)
		assert.True(t, payload["success"].(bool))
	})
}

func TestDownloadHandler(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		env := newHandlerTestEnv(t)

		content := []byte("test video content")
		target := filepath.Join(env.convertedDir, "test-download.mp4")
		writeErr := os.WriteFile(target, content, 0o644)
		assert.NoError(t, writeErr)

		req := httptest.NewRequest(http.MethodGet, RouteDownload+"test-download.mp4", nil)
		res := httptest.NewRecorder()

		env.handler.DownloadHandler(res, req)

		assert.Equal(t, http.StatusOK, res.Code)
		assert.Equal(t, "video/mp4", res.Header().Get("Content-Type"))
		assert.Contains(t, res.Header().Get("Content-Disposition"), "attachment")
		assert.Equal(t, content, res.Body.Bytes())
	})

	t.Run("invalid filename", func(t *testing.T) {
		env := newHandlerTestEnv(t)

		req := httptest.NewRequest(http.MethodGet, RouteDownload+"../../../etc/passwd", nil)
		res := httptest.NewRecorder()

		env.handler.DownloadHandler(res, req)

		assert.Equal(t, http.StatusBadRequest, res.Code)
	})
}

// Only regular files directly in the converted directory can be downloaded or deleted.
func TestFileRoutes_RefuseEverythingElse(t *testing.T) {
	const notAName, notAFile = "not a name", "not a file"
	tests := []struct{ name, kind string }{
		{"", notAName},
		{"..", notAName},
		{"../uploads/secret.mp4", notAName},
		{`..\uploads\secret.mp4`, notAName},
		{"folder/inside.mp4", notAName},
		{"two..dots.mp4", notAName},
		{".", notAFile},
		{"folder", notAFile},
		{"link.mp4", notAFile},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newHandlerTestEnv(t)
			secret := filepath.Join(env.uploadsDir, "secret.mp4")
			inside := filepath.Join(env.convertedDir, "folder", "inside.mp4")
			require.NoError(t, os.Mkdir(filepath.Dir(inside), 0o755))
			require.NoError(t, os.WriteFile(secret, []byte("secret"), 0o600))
			require.NoError(t, os.WriteFile(inside, []byte("secret"), 0o600))
			require.NoError(t, os.Symlink(secret, filepath.Join(env.convertedDir, "link.mp4")))

			request := func(method, route string, handle http.HandlerFunc) *httptest.ResponseRecorder {
				req := httptest.NewRequest(method, route, nil)
				req.URL.Path = route + tt.name
				res := httptest.NewRecorder()
				handle(res, req)
				assert.NotContains(t, res.Body.String(), "secret")
				return res
			}

			download := request(http.MethodGet, RouteDownload, env.handler.DownloadHandler)
			assert.Equal(t, http.StatusBadRequest, download.Code)

			deletion := request(http.MethodDelete, RouteDeleteFile, env.handler.DeleteFileHandler)
			if tt.kind == notAName {
				assert.Equal(t, http.StatusBadRequest, deletion.Code)
				assert.Contains(t, deletion.Body.String(), "invalid filename")
			} else {
				assert.Equal(t, http.StatusInternalServerError, deletion.Code)
				assert.Contains(t, deletion.Body.String(), "Failed to delete file")
			}
			for _, path := range []string{secret, inside, filepath.Join(env.convertedDir, "link.mp4")} {
				_, err := os.Lstat(path)
				assert.NoError(t, err)
			}
		})
	}
}

func TestDownloadHandler_HeadAndRange(t *testing.T) {
	tests := []struct {
		name, method, file, rangeHeader string
		wantCode                        int
		wantType, wantLength, wantBody  string
	}{
		{"whole file", http.MethodGet, "a.mp4", "", http.StatusOK, "video/mp4", "10", "0123456789"},
		{"mov", http.MethodGet, "a.MOV", "", http.StatusOK, "video/quicktime", "10", "0123456789"},
		{"other file", http.MethodGet, "a.txt", "", http.StatusOK, "application/octet-stream", "10", "0123456789"},
		{"headers only", http.MethodHead, "a.mp4", "", http.StatusOK, "video/mp4", "10", ""},
		{"range", http.MethodGet, "a.mp4", "bytes=2-5", http.StatusPartialContent, "video/mp4", "4", "2345"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newHandlerTestEnv(t)
			require.NoError(t, os.WriteFile(filepath.Join(env.convertedDir, tt.file), []byte("0123456789"), 0o600))
			req := httptest.NewRequest(tt.method, RouteDownload+tt.file, nil)
			if tt.rangeHeader != "" {
				req.Header.Set("Range", tt.rangeHeader)
			}
			res := httptest.NewRecorder()

			env.handler.DownloadHandler(res, req)

			assert.Equal(t, tt.wantCode, res.Code)
			assert.Equal(t, tt.wantType, res.Header().Get("Content-Type"))
			assert.Equal(t, tt.wantLength, res.Header().Get("Content-Length"))
			assert.Equal(t, `attachment; filename="`+tt.file+`"`, res.Header().Get("Content-Disposition"))
			assert.Equal(t, tt.wantBody, res.Body.String())
		})
	}

	t.Run("missing file", func(t *testing.T) {
		env := newHandlerTestEnv(t)
		res := httptest.NewRecorder()
		env.handler.DownloadHandler(res, httptest.NewRequest(http.MethodGet, RouteDownload+"missing.mp4", nil))
		assert.Equal(t, http.StatusNotFound, res.Code)
	})
}
