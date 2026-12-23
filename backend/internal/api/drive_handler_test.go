package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gatanasi/video-converter/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// useFakeDrive points the handler's Drive client at a local server.
func (env *handlerTestEnv) useFakeDrive(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	env.handler.Drive.BaseURL = server.URL
	return server
}

// captureLogs collects everything written to the standard logger until the test ends.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	original := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(original) })
	return &logs
}

func newListRequest(folderID string) *http.Request {
	return httptest.NewRequest(http.MethodGet, RouteListDriveVideos+"?folderId="+url.QueryEscape(folderID), nil)
}

func newConvertRequest(t *testing.T, fileID string) *http.Request {
	t.Helper()
	payload, err := json.Marshal(models.DriveConversionRequest{FileID: fileID, FileName: "test.mov", TargetFormat: "mp4"})
	require.NoError(t, err)
	return httptest.NewRequest(http.MethodPost, RouteConvertFromDrive, bytes.NewReader(payload))
}

func TestDriveFailuresDoNotLeakAPIKey(t *testing.T) {
	const apiKey = "SECRETKEY123"

	failures := []struct {
		name    string
		respond http.HandlerFunc // nil: the server is unreachable
		wantLog string           // the operator still needs the cause
	}{
		{"transport error", nil, "http://127.0.0.1"},
		{"Google's message names the key", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprintf(w, `{"error":{"code":403,"message":"Permission denied: Consumer 'api_key:%s' has been suspended."}}`, apiKey)
		}, "has been suspended"},
		{"truncated non-JSON body holds the key", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = fmt.Fprint(w, strings.Repeat("x", 92)+apiKey+strings.Repeat("x", 50))
		}, "502 Bad Gateway"},
	}

	// Each returns everything that the client receives, and the error message in it.
	endpoints := map[string]func(a *liveAPI) (received, message string){
		"Failed to list videos from Google Drive": func(a *liveAPI) (string, string) {
			res := a.do(newListRequest("folder-id"))
			assert.Equal(a.t, http.StatusInternalServerError, res.Code)
			received := res.Body.String()
			var response models.ConversionResponse
			require.NoError(a.t, json.NewDecoder(res.Body).Decode(&response))
			return received, response.Error
		},
		"Failed to download file from Google Drive": func(a *liveAPI) (string, string) {
			id := a.start(newConvertRequest(a.t, "file-id"))
			status := a.waitForEnd(id)
			assert.Equal(a.t, "failed", status.State)
			return a.request(http.MethodGet, RouteConversionStatus+id).Body.String(), status.Error
		},
	}

	for _, failure := range failures {
		for wantError, call := range endpoints {
			t.Run(failure.name+"/"+wantError, func(t *testing.T) {
				logs := captureLogs(t)
				live := startLiveAPI(t)
				live.handler.Drive.APIKey = apiKey
				server := live.useFakeDrive(t, failure.respond)
				if failure.respond == nil {
					server.Close()
				}

				received, message := call(live)
				live.handler.Converter.Stop() // Nothing writes to the log after this

				assert.Equal(t, wantError, message)
				// "SECRET" also catches a key cut short by truncation.
				assert.NotContains(t, received, "SECRET")
				assert.NotContains(t, logs.String(), "SECRET")
				assert.Contains(t, logs.String(), failure.wantLog)
				assertNoUploads(t, live.handlerTestEnv)
			})
		}
	}
}

func TestDriveHandlersRejectInvalidIDs(t *testing.T) {
	for _, id := range []string{"x' in parents or 'y", "../about", "a/b", "a?b=c", "a b", "a\n", "é"} {
		t.Run(id, func(t *testing.T) {
			env := newHandlerTestEnv(t)
			env.useFakeDrive(t, func(_ http.ResponseWriter, r *http.Request) {
				t.Errorf("invalid ID reached Google Drive: %s", r.URL)
			})

			res := httptest.NewRecorder()
			env.handler.ListDriveVideosHandler(res, newListRequest(id))
			assert.Equal(t, http.StatusBadRequest, res.Code)
			assert.Contains(t, res.Body.String(), "folderId")

			res = httptest.NewRecorder()
			env.handler.ConvertFromDriveHandler(res, newConvertRequest(t, id))
			assert.Equal(t, http.StatusBadRequest, res.Code)
			assert.Contains(t, res.Body.String(), "fileId")
		})
	}
}

func TestConvertFromDriveHandler(t *testing.T) {
	t.Run("missing fields", func(t *testing.T) {
		env := newHandlerTestEnv(t)

		request := models.DriveConversionRequest{
			FileID:       "",
			FileName:     "test.mov",
			TargetFormat: "mp4",
		}
		payload, marshalErr := json.Marshal(request)
		assert.NoError(t, marshalErr)

		req := httptest.NewRequest(http.MethodPost, RouteConvertFromDrive, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()

		env.handler.ConvertFromDriveHandler(res, req)

		assert.Equal(t, http.StatusBadRequest, res.Code)

		var response models.ConversionResponse
		decodeErr := json.NewDecoder(res.Body).Decode(&response)
		assert.NoError(t, decodeErr)
		assert.False(t, response.Success)
		assert.Contains(t, response.Error, "required fields")
	})

	t.Run("invalid format", func(t *testing.T) {
		env := newHandlerTestEnv(t)

		request := models.DriveConversionRequest{
			FileID:       "test-file-id",
			FileName:     "test.mov",
			TargetFormat: "avi",
		}
		payload, marshalErr := json.Marshal(request)
		assert.NoError(t, marshalErr)

		req := httptest.NewRequest(http.MethodPost, RouteConvertFromDrive, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()

		env.handler.ConvertFromDriveHandler(res, req)

		assert.Equal(t, http.StatusBadRequest, res.Code)

		var response models.ConversionResponse
		decodeErr := json.NewDecoder(res.Body).Decode(&response)
		assert.NoError(t, decodeErr)
		assert.False(t, response.Success)
		assert.Contains(t, response.Error, "Invalid target format")
	})
}

func TestListDriveVideosHandler(t *testing.T) {
	t.Run("missing folder id", func(t *testing.T) {
		env := newHandlerTestEnv(t)

		req := httptest.NewRequest(http.MethodGet, RouteListDriveVideos, nil)
		res := httptest.NewRecorder()

		env.handler.ListDriveVideosHandler(res, req)

		assert.Equal(t, http.StatusBadRequest, res.Code)

		var response models.ConversionResponse
		decodeErr := json.NewDecoder(res.Body).Decode(&response)
		assert.NoError(t, decodeErr)
		assert.False(t, response.Success)
		assert.Contains(t, response.Error, "folderId")
	})

	t.Run("method not allowed", func(t *testing.T) {
		env := newHandlerTestEnv(t)

		req := httptest.NewRequest(http.MethodPost, RouteListDriveVideos+"?folderId=test", nil)
		res := httptest.NewRecorder()

		env.handler.ListDriveVideosHandler(res, req)

		assert.Equal(t, http.StatusMethodNotAllowed, res.Code)
	})
	t.Run("returns the videos from every page", func(t *testing.T) {
		env := newHandlerTestEnv(t)
		pages := map[string]string{
			"":       `{"nextPageToken":"page/2","files":[{"id":"a"},{"id":"b"}]}`,
			"page/2": `{"nextPageToken":"page/3"}`, // Drive may send empty pages before the last one
			"page/3": `{"files":[{"id":"c"}]}`,
		}
		env.useFakeDrive(t, func(w http.ResponseWriter, r *http.Request) {
			query := r.URL.Query()
			assert.Equal(t, "1000", query.Get("pageSize"))
			assert.Contains(t, query.Get("fields"), "nextPageToken")
			_, _ = fmt.Fprint(w, pages[query.Get("pageToken")])
		})
		res := httptest.NewRecorder()

		env.handler.ListDriveVideosHandler(res, newListRequest("folder-id"))

		require.Equal(t, http.StatusOK, res.Code)
		var videos []models.GoogleDriveFile
		require.NoError(t, json.NewDecoder(res.Body).Decode(&videos))
		assert.Equal(t, []models.GoogleDriveFile{{ID: "a"}, {ID: "b"}, {ID: "c"}}, videos)
	})

	t.Run("sends an empty folder as an empty list", func(t *testing.T) {
		env := newHandlerTestEnv(t)
		env.useFakeDrive(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = fmt.Fprint(w, `{"files":[]}`)
		})
		res := httptest.NewRecorder()

		env.handler.ListDriveVideosHandler(res, newListRequest("folder-id"))

		assert.Equal(t, http.StatusOK, res.Code)
		assert.JSONEq(t, `[]`, res.Body.String())
	})

	// Usually a typing error, or a folder that is not shared. Neither is a fault of the server.
	t.Run("says that a folder does not exist", func(t *testing.T) {
		env := newHandlerTestEnv(t)
		env.useFakeDrive(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = fmt.Fprint(w, `{"error":{"code":404,"message":"File not found: ."}}`)
		})
		res := httptest.NewRecorder()

		env.handler.ListDriveVideosHandler(res, newListRequest("folder-id"))

		assert.Equal(t, http.StatusNotFound, res.Code)
		var response models.ConversionResponse
		require.NoError(t, json.NewDecoder(res.Body).Decode(&response))
		assert.Equal(t, "Folder not found, or not shared publicly", response.Error)
	})

	t.Run("stops when the browser has gone", func(t *testing.T) {
		env := newHandlerTestEnv(t)
		ctx, cancel := context.WithCancel(t.Context())
		requests := 0
		server := env.useFakeDrive(t, func(w http.ResponseWriter, _ *http.Request) {
			requests++
			cancel()
			_, _ = fmt.Fprint(w, `{"nextPageToken":"more"}`)
		})
		logs := captureLogs(t)

		env.handler.ListDriveVideosHandler(httptest.NewRecorder(), newListRequest("folder-id").WithContext(ctx))

		server.Close() // Waits for the last request
		assert.Equal(t, 1, requests)
		assert.Contains(t, logs.String(), "context canceled")
		assert.NotContains(t, logs.String(), "ERROR", "nothing is wrong with Drive or the server")
	})

	t.Run("gives up when pages never end", func(t *testing.T) {
		env := newHandlerTestEnv(t)
		requests := 0
		env.useFakeDrive(t, func(w http.ResponseWriter, _ *http.Request) {
			requests++
			_, _ = fmt.Fprint(w, `{"nextPageToken":"again","files":[{"id":"a"}]}`)
		})
		res := httptest.NewRecorder()

		env.handler.ListDriveVideosHandler(res, newListRequest("folder-id"))

		assert.Equal(t, http.StatusInternalServerError, res.Code)
		assert.Equal(t, 100, requests)
	})
}
