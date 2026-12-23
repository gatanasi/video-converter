package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gatanasi/video-converter/internal/conversion"
	"github.com/gatanasi/video-converter/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests in this file follow whole jobs through the HTTP API, with one worker and with
// scripts in place of ffprobe, ffmpeg and exiftool.

const waitLimit = 10 * time.Second

// fakeTools are scripts that stand in for the real tools. Each one records its arguments, and
// can be held to keep a job in one state. ffmpeg writes its output before it is held.
type fakeTools struct {
	t   *testing.T
	dir string
}

func installFakeTools(t *testing.T) *fakeTools {
	t.Helper()
	tools := &fakeTools{t: t, dir: t.TempDir()}
	for name, action := range map[string]string{
		"ffprobe":  "echo '{}'",
		"ffmpeg":   `echo "converted video" > "$last"`,
		"exiftool": ":",
	} {
		tools.replace(name, fmt.Sprintf(`%s
while [ -e '%s' ]; do sleep 0.01; done`, action, tools.holdFile(name)))
	}
	t.Setenv("PATH", tools.dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return tools
}

// replace makes script the program that runs as name. $last is its last argument.
func (f *fakeTools) replace(name, script string) {
	f.t.Helper()
	script = fmt.Sprintf("#!/bin/sh\necho \"$*\" >> '%s'\nfor last; do :; done\n%s\n", f.runsFile(name), script)
	require.NoError(f.t, os.WriteFile(filepath.Join(f.dir, name), []byte(script), 0o700))
}

func (f *fakeTools) holdFile(name string) string { return filepath.Join(f.dir, name+".hold") }
func (f *fakeTools) runsFile(name string) string { return filepath.Join(f.dir, name+".runs") }

// liveAPI is the whole API with one running worker.
type liveAPI struct {
	*handlerTestEnv
	t     *testing.T
	mux   *http.ServeMux
	tools *fakeTools
}

func startLiveAPI(t *testing.T) *liveAPI {
	t.Helper()
	live := &liveAPI{handlerTestEnv: newHandlerTestEnv(t), t: t, mux: http.NewServeMux(), tools: installFakeTools(t)}
	live.handler.Converter = conversion.NewVideoConverter(1, live.store)
	live.handler.SetupRoutes(live.mux)
	live.handler.Converter.Start()
	t.Cleanup(live.handler.Converter.Stop)
	return live
}

func (a *liveAPI) do(req *http.Request) *httptest.ResponseRecorder {
	a.t.Helper()
	res := httptest.NewRecorder()
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		a.mux.ServeHTTP(res, req)
	}()
	select {
	case <-answered:
	case <-time.After(waitLimit):
		a.t.Fatalf("%s %s did not answer within %v", req.Method, req.URL.Path, waitLimit)
	}
	return res
}

func (a *liveAPI) request(method, path string) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.do(httptest.NewRequest(method, path, nil))
}

// start sends a convert request and returns the ID of the new job.
func (a *liveAPI) start(req *http.Request) string {
	a.t.Helper()
	res := a.do(req)
	require.Equal(a.t, http.StatusAccepted, res.Code, res.Body.String())
	var response models.ConversionResponse
	require.NoError(a.t, json.NewDecoder(res.Body).Decode(&response))
	return response.ConversionID
}

func (a *liveAPI) upload() string {
	a.t.Helper()
	return a.start(newUploadRequest(a.t))
}

func getJSON[T any](a *liveAPI, path string) T {
	a.t.Helper()
	res := a.request(http.MethodGet, path)
	require.Equal(a.t, http.StatusOK, res.Code, res.Body.String())
	var value T
	require.NoError(a.t, json.NewDecoder(res.Body).Decode(&value))
	return value
}

func (a *liveAPI) status(id string) models.ConversionStatusResponse {
	a.t.Helper()
	return getJSON[models.ConversionStatusResponse](a, RouteConversionStatus+id)
}

func (a *liveAPI) waitForEnd(id string) models.ConversionStatusResponse {
	a.t.Helper()
	require.Eventually(a.t, func() bool { return a.status(id).Complete }, waitLimit, time.Millisecond, "job %s never ended", id)
	return a.status(id)
}

// ffmpeg's last lines say what went wrong. A very long line before them must not hide them,
// stall ffmpeg, or end up in the status.
func TestFailedConversion_ReportsEndOfFFmpegOutput(t *testing.T) {
	live := startLiveAPI(t)
	live.tools.replace("ffmpeg", `head -c 1000000 /dev/zero | tr '\0' x >&2
echo >&2
echo "the actual reason" >&2
exit 1`)

	status := live.waitForEnd(live.upload())

	assert.Contains(t, status.Error, "the actual reason")
	assert.Less(t, len(status.Error), 10_000)
}
