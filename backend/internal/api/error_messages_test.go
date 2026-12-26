package api

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/iotest"

	"github.com/gatanasi/video-converter/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Clients get a short message. The cause, which can contain paths and addresses, is only logged.
func TestErrorResponses_KeepDetailsInTheLog(t *testing.T) {
	const address = "10.1.2.3:4567"
	remote, err := net.ResolveTCPAddr("tcp", address)
	require.NoError(t, err)
	lostConnection := iotest.ErrReader(&net.OpError{Op: "read", Net: "tcp", Addr: remote, Err: errors.New("i/o timeout")})

	tests := []struct {
		name      string
		request   func(t *testing.T, env *handlerTestEnv) (*http.Request, http.HandlerFunc)
		wantCode  int
		wantError string
		wantLog   string
	}{
		{"converted directory is unreadable", func(t *testing.T, env *handlerTestEnv) (*http.Request, http.HandlerFunc) {
			require.NoError(t, os.Remove(env.convertedDir))
			require.NoError(t, os.WriteFile(env.convertedDir, nil, 0o600))
			return httptest.NewRequest(http.MethodGet, RouteListFiles, nil), env.handler.ListFilesHandler
		}, http.StatusInternalServerError, "Failed to list files", "not a directory"},

		{"uploads directory is missing", func(t *testing.T, env *handlerTestEnv) (*http.Request, http.HandlerFunc) {
			require.NoError(t, os.Remove(env.uploadsDir))
			return newUploadRequest(t), env.handler.UploadConvertHandler
		}, http.StatusInternalServerError, "Failed to save uploaded file", "no such file"},

		{"connection is lost during an upload", func(t *testing.T, env *handlerTestEnv) (*http.Request, http.HandlerFunc) {
			req := httptest.NewRequest(http.MethodPost, RouteConvertUpload, lostConnection)
			req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
			return req, env.handler.UploadConvertHandler
		}, http.StatusBadRequest, "Failed to parse multipart form", address},

		{"connection is lost during a Drive request", func(_ *testing.T, env *handlerTestEnv) (*http.Request, http.HandlerFunc) {
			return httptest.NewRequest(http.MethodPost, RouteConvertFromDrive, lostConnection), env.handler.ConvertFromDriveHandler
		}, http.StatusBadRequest, "Failed to parse request", address},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newHandlerTestEnv(t)
			req, handle := tt.request(t, env)
			logs := captureLogs(t)
			res := httptest.NewRecorder()

			handle(res, req)

			assert.Equal(t, tt.wantCode, res.Code)
			var response models.ConversionResponse
			require.NoError(t, json.NewDecoder(res.Body).Decode(&response))
			assert.Equal(t, tt.wantError, response.Error)
			assert.Contains(t, logs.String(), tt.wantLog)
		})
	}
}

func TestFailedConversion_TellsTheUserWhy(t *testing.T) {
	tests := []struct {
		name      string
		ffmpeg    string // Script; $4 is the input and $last the output
		wantError string
	}{
		{"error", `echo "[warning] odd input" >&2; echo "[error] bad input" >&2; exit 1`, "Conversion failed: bad input"},
		{"error in an unfinished line", `echo "[warning] odd input" >&2; printf "[error] bad input" >&2; exit 1`, "Conversion failed: bad input"},
		{"error names a file of the server", `echo "[error] Error opening input file $4." >&2; exit 1`, "Conversion failed"},
		{"ffmpeg says nothing", `exit 1`, "Conversion failed"},
		{"ffmpeg is killed", `echo "[error] corrupt frame" >&2; kill -KILL $$`,
			"Conversion failed: FFmpeg was killed, probably because the server ran out of memory"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			live := startLiveAPI(t)
			live.tools.replace("ffmpeg", tt.ffmpeg)

			assert.Equal(t, tt.wantError, live.waitForEnd(live.upload()).Error)
		})
	}

	t.Run("ffmpeg cannot start", func(t *testing.T) {
		live := startLiveAPI(t)
		ffmpeg := filepath.Join(live.tools.dir, "ffmpeg")
		require.NoError(t, os.WriteFile(ffmpeg, []byte("#!/no/such/interpreter\n"), 0o700))

		assert.Equal(t, "Failed to start FFmpeg", live.waitForEnd(live.upload()).Error)
	})
}
