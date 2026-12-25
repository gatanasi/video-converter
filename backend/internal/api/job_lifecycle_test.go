package api

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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
		"ffprobe":  `echo '{"streams": [{"codec_type": "video", "width": 160, "height": 120, "pix_fmt": "yuv420p", "nb_read_packets": "30"}]}'`,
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

func (f *fakeTools) hold(name string) {
	f.t.Helper()
	require.NoError(f.t, os.WriteFile(f.holdFile(name), nil, 0o600))
}

func (f *fakeTools) release(name string) {
	f.t.Helper()
	require.NoError(f.t, os.Remove(f.holdFile(name)))
}

// ranFor reports whether a tool was started for a job. Input paths contain the job's ID.
func (f *fakeTools) ranFor(name, id string) bool {
	runs, _ := os.ReadFile(f.runsFile(name))
	return strings.Contains(string(runs), id)
}

func (f *fakeTools) waitUntilRunning(name, id string) {
	f.t.Helper()
	require.Eventually(f.t, func() bool { return f.ranFor(name, id) }, waitLimit, time.Millisecond,
		"%s never started for job %s", name, id)
}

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
	live.handler.Converter = conversion.NewVideoConverter(1, live.handler.Config.ReverseMemoryLimit, live.store)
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

func (a *liveAPI) waitForSuccess(id string) models.ConversionStatusResponse {
	a.t.Helper()
	status := a.waitForEnd(id)
	require.Empty(a.t, status.Error)
	return status
}

func (a *liveAPI) listedFiles() []string {
	a.t.Helper()
	names := []string{}
	for _, file := range getJSON[[]models.FileInfo](a, RouteListFiles) {
		names = append(names, file.Name)
	}
	return names
}

// storedFiles returns the names of all files on disk, at any depth.
func (a *liveAPI) storedFiles() []string {
	names := []string{}
	for _, dir := range []string{a.uploadsDir, a.convertedDir} {
		// Errors are entries that a worker removed during the walk.
		_ = filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				names = append(names, entry.Name())
			}
			return nil
		})
	}
	return names
}

func (a *liveAPI) requireStoredFiles(want ...string) {
	a.t.Helper()
	require.Eventually(a.t, func() bool {
		return assert.ObjectsAreEqual(append([]string{}, want...), a.storedFiles())
	}, waitLimit, time.Millisecond, "unexpected files on disk")
}

func (a *liveAPI) abort(id string) {
	a.t.Helper()
	res := a.request(http.MethodPost, RouteConversionAbort+id)
	require.Equal(a.t, http.StatusOK, res.Code, res.Body.String())

	status := a.status(id)
	assert.True(a.t, status.Complete)
	assert.Equal(a.t, "aborted", status.State)
	assert.Equal(a.t, "Conversion aborted by user", status.Error)
	assert.Empty(a.t, status.DownloadURL)
	assert.Equal(a.t, http.StatusConflict, a.request(http.MethodPost, RouteConversionAbort+id).Code)
}

// An aborted job stops where it is, leaves no file, and lets the worker continue.
func TestAbort_WorksInEveryState(t *testing.T) {
	pipeline := []string{"ffprobe", "ffmpeg", "exiftool"}
	tests := []struct {
		name  string
		state string
		// begin brings a job into the state and returns its ID, and a function that lets the
		// fakes run freely again.
		begin    func(a *liveAPI) (id string, release func())
		neverRan []string // Tools that must not be started for the job
	}{
		{"while downloading from Drive", "downloading", func(a *liveAPI) (string, func()) {
			return a.startStuckDownload(), func() {}
		}, pipeline},
		{"while probing", "running", func(a *liveAPI) (string, func()) {
			return holdJobIn(a, "ffprobe")
		}, pipeline[1:]},
		{"while converting", "running", func(a *liveAPI) (string, func()) {
			return holdJobIn(a, "ffmpeg")
		}, pipeline[2:]},
		{"while copying metadata", "finalizing", func(a *liveAPI) (string, func()) {
			return holdJobIn(a, "exiftool")
		}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			live := startLiveAPI(t)
			id, release := tt.begin(live)
			require.Equal(t, tt.state, live.status(id).State)

			live.abort(id)

			live.requireStoredFiles()
			assert.Empty(t, live.listedFiles())
			release()
			next := live.waitForSuccess(live.upload()) // On the only worker, so the aborted job is over
			live.requireStoredFiles(next.FileName)
			assert.Equal(t, "Conversion aborted by user", live.status(id).Error)
			for _, tool := range tt.neverRan {
				assert.False(t, live.tools.ranFor(tool, id), "%s ran for an aborted job", tool)
			}
		})
	}
}

// holdJobIn uploads a video and waits until its job is inside a tool, which is held.
func holdJobIn(a *liveAPI, tool string) (id string, release func()) {
	a.t.Helper()
	a.tools.hold(tool)
	id = a.upload()
	a.tools.waitUntilRunning(tool, id)
	return id, func() { a.tools.release(tool) }
}

// startStuckDownload starts a job whose download from Drive stops halfway.
func (a *liveAPI) startStuckDownload() (id string) {
	a.t.Helper()
	downloading := make(chan struct{})
	a.useFakeDrive(a.t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("the first part of a video"))
		_ = http.NewResponseController(w).Flush()
		close(downloading)
		<-r.Context().Done()
	})
	id = a.start(newConvertRequest(a.t, "file-id"))
	<-downloading
	return id
}

func TestAbort_QueuedJobNeverRuns(t *testing.T) {
	live := startLiveAPI(t)
	running, release := holdJobIn(live, "ffmpeg")
	queued := live.upload()
	require.Equal(t, "queued", live.status(queued).State)

	live.abort(queued)

	for _, name := range live.storedFiles() {
		assert.NotContains(t, name, queued, "the input is removed at once, not when a worker is free")
	}
	release()
	first := live.waitForSuccess(running)
	next := live.waitForSuccess(live.upload())
	assert.ElementsMatch(t, []string{first.FileName, next.FileName}, live.listedFiles())
	assert.False(t, live.tools.ranFor("ffprobe", queued))
	assert.False(t, live.tools.ranFor("ffmpeg", queued))
}

func TestOutputAppearsOnlyWhenComplete(t *testing.T) {
	live := startLiveAPI(t)

	assertHidden := func(tool, id string) {
		t.Helper()
		name := live.status(id).FileName
		assert.Empty(t, live.listedFiles(), "listed while %s runs", tool)
		assert.Equal(t, http.StatusNotFound, live.request(http.MethodGet, RouteDownload+name).Code, "downloadable while %s runs", tool)
		live.request(http.MethodDelete, RouteDeleteFile+name) // Must not reach the unfinished file
	}

	live.tools.hold("exiftool")
	id, release := holdJobIn(live, "ffmpeg")
	assertHidden("ffmpeg", id)
	release()
	live.tools.waitUntilRunning("exiftool", id)
	assertHidden("exiftool", id)
	live.tools.release("exiftool")

	status := live.waitForSuccess(id)
	assert.Equal(t, []string{status.FileName}, live.listedFiles())
	res := live.request(http.MethodGet, status.DownloadURL)
	assert.Equal(t, http.StatusOK, res.Code)
	assert.Equal(t, "converted video\n", res.Body.String())
	live.requireStoredFiles(status.FileName)
}

// Every way to fail leaves no file behind.
func TestFailedJobLeavesNoFiles(t *testing.T) {
	tests := []struct {
		name      string
		prepare   func(t *testing.T, a *liveAPI)
		wantError string
	}{
		{"ffmpeg cannot start", func(t *testing.T, a *liveAPI) {
			t.Setenv("PATH", t.TempDir())
		}, "Failed to start FFmpeg"},
		{"ffmpeg fails", func(_ *testing.T, a *liveAPI) {
			a.tools.replace("ffmpeg", `echo partial > "$last"; echo "[error] bad input" >&2; exit 1`)
		}, "bad input"},
		{"ffmpeg writes an empty file", func(_ *testing.T, a *liveAPI) {
			a.tools.replace("ffmpeg", `: > "$last"`)
		}, "empty"},
		{"ffmpeg writes no file", func(_ *testing.T, a *liveAPI) {
			a.tools.replace("ffmpeg", ":")
		}, "output file"},
		{"the output directory cannot be created", func(t *testing.T, a *liveAPI) {
			require.NoError(t, os.Remove(a.convertedDir))
			require.NoError(t, os.WriteFile(a.convertedDir, nil, 0o600))
			t.Cleanup(func() { _ = os.Remove(a.convertedDir) })
		}, "output directory"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			live := startLiveAPI(t)
			tt.prepare(t, live)

			status := live.waitForEnd(live.upload())

			assert.Equal(t, "failed", status.State)
			assert.Contains(t, status.Error, tt.wantError)
			require.Eventually(t, func() bool {
				inputs, err := os.ReadDir(live.uploadsDir)
				return err == nil && len(inputs) == 0
			}, waitLimit, time.Millisecond, "the input was not removed")
			if info, err := os.Stat(live.convertedDir); err == nil && info.IsDir() {
				live.requireStoredFiles()
			}
		})
	}
}

// ffmpeg's last lines can say what went wrong. A very long line before them must not hide them,
// stall ffmpeg, or end up in the status.
func TestFailedConversion_ReportsEndOfFFmpegOutput(t *testing.T) {
	live := startLiveAPI(t)
	live.tools.replace("ffmpeg", `head -c 1000000 /dev/zero | tr '\0' x >&2
echo >&2
echo "[error] the actual reason" >&2
exit 1`)

	status := live.waitForEnd(live.upload())

	assert.Contains(t, status.Error, "the actual reason")
	assert.Less(t, len(status.Error), 10_000)
}

func TestConvertFromDrive_AnswersBeforeDownload(t *testing.T) {
	live := startLiveAPI(t)
	send := make(chan struct{})
	live.useFakeDrive(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-send:
			_, _ = w.Write([]byte("video from Drive"))
		case <-r.Context().Done():
		}
	})

	// More at once than the old queue of two jobs per worker could take
	ids := make([]string, 20)
	for i := range ids {
		ids[i] = live.start(newConvertRequest(t, fmt.Sprintf("file-%d", i)))
	}

	require.Eventually(t, func() bool { return live.status(ids[0]).State == "downloading" }, waitLimit, time.Millisecond)
	assert.Equal(t, "queued", live.status(ids[1]).State)
	close(send)
	for _, id := range ids {
		live.waitForSuccess(id)
	}
	assert.Len(t, live.listedFiles(), len(ids))
}
