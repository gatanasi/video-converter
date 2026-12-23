package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRoutes_RefuseOtherMethods(t *testing.T) {
	routes := []struct {
		path    string
		allowed []string
	}{
		{RouteConfig, []string{http.MethodGet}},
		{RouteListDriveVideos, []string{http.MethodGet}},
		{RouteConvertFromDrive, []string{http.MethodPost}},
		{RouteConvertUpload, []string{http.MethodPost}},
		{RouteActiveConversions, []string{http.MethodGet}},
		{RouteActiveConversionsStream, []string{http.MethodGet}},
		{RouteConversionStatus + "id", []string{http.MethodGet}},
		{RouteConversionAbort + "id", []string{http.MethodPost}},
		{RouteListFiles, []string{http.MethodGet}},
		{RouteDeleteFile + "video.mp4", []string{http.MethodDelete}},
		{RouteDownload + "video.mp4", []string{http.MethodGet, http.MethodHead}},
	}
	methods := []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

	env := newHandlerTestEnv(t)
	require.NoError(t, os.WriteFile(filepath.Join(env.convertedDir, "video.mp4"), []byte("video"), 0o600))
	mux := http.NewServeMux()
	env.handler.SetupRoutes(mux)
	for _, route := range routes {
		for _, method := range methods {
			if slices.Contains(route.allowed, method) {
				continue
			}
			t.Run(method+" "+route.path, func(t *testing.T) {
				res := httptest.NewRecorder()
				mux.ServeHTTP(res, httptest.NewRequest(method, route.path, nil))

				assert.Equal(t, http.StatusMethodNotAllowed, res.Code)
				assert.Contains(t, res.Body.String(), "Method not allowed")
				assert.Equal(t, strings.Join(route.allowed, ", "), res.Header().Get("Allow"))
			})
		}
	}
}

func TestStaticFiles(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for name, content := range map[string]string{
		"secret.txt":              "secret",
		"static/index.html":       "<html>the app</html>",
		"static/bundle.js":        "the script",
		"static/fonts/font.woff2": "the font",
	} {
		require.NoError(t, os.MkdirAll(filepath.Dir(name), 0o755))
		require.NoError(t, os.WriteFile(name, []byte(content), 0o600))
	}
	mux := http.NewServeMux()
	newHandlerTestEnv(t).handler.SetupRoutes(mux)
	get := func(path string) *httptest.ResponseRecorder {
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
		return res
	}

	for path, want := range map[string]struct{ body, contentType string }{
		"/":                 {"<html>the app</html>", "text/html"},
		"/bundle.js?v=1":    {"the script", "text/javascript"},
		"/fonts/font.woff2": {"the font", ""}, // Go does not know the type on every system
	} {
		t.Run("serves "+path, func(t *testing.T) {
			res := get(path)
			assert.Equal(t, http.StatusOK, res.Code)
			assert.Equal(t, want.body, res.Body.String())
			assert.Contains(t, res.Header().Get("Content-Type"), want.contentType)
		})
	}

	for _, path := range []string{"/missing.js", "/fonts/missing.woff2", "/library", "/fonts", "/fonts/", "/api/unknown", "/bundle.js/more"} {
		t.Run("does not find "+path, func(t *testing.T) {
			res := get(path)
			assert.Equal(t, http.StatusNotFound, res.Code)
			assert.Equal(t, "404 page not found\n", res.Body.String())
		})
	}

	for _, path := range []string{"/../secret.txt", "/%2e%2e/secret.txt", "/..%2fsecret.txt", "/fonts/..%2f..%2fsecret.txt", `/..%5csecret.txt`} {
		t.Run("does not leave its directory for "+path, func(t *testing.T) {
			res := get(path)
			if location := res.Header().Get("Location"); location != "" { // The mux redirects to the cleaned path
				res = get(location)
			}
			assert.NotEqual(t, http.StatusOK, res.Code)
			assert.NotContains(t, res.Body.String(), "secret")
		})
	}

	t.Run("without the app", func(t *testing.T) {
		require.NoError(t, os.Remove("static/index.html"))
		assert.Equal(t, http.StatusNotFound, get("/").Code, "the files must not be listed instead")
		require.NoError(t, os.RemoveAll("static"))
		assert.Equal(t, http.StatusNotFound, get("/").Code)
	})
}
