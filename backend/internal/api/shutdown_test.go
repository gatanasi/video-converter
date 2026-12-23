package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gatanasi/video-converter/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func assertNoUploads(t *testing.T, env *handlerTestEnv) {
	t.Helper()
	leftovers, err := os.ReadDir(env.uploadsDir)
	require.NoError(t, err)
	assert.Empty(t, leftovers)
}

func TestUploadConvertHandler_DuringShutdown(t *testing.T) {
	env := newHandlerTestEnv(t)
	env.handler.Converter.Stop()
	res := httptest.NewRecorder()

	env.handler.UploadConvertHandler(res, newUploadRequest(t))

	assert.Equal(t, http.StatusServiceUnavailable, res.Code)
	var response models.ConversionResponse
	require.NoError(t, json.NewDecoder(res.Body).Decode(&response))
	assert.Equal(t, "Server is shutting down", response.Error)
	assertNoUploads(t, env)
}

func TestStop_InterruptsDriveDownload(t *testing.T) {
	live := startLiveAPI(t)
	id := live.startStuckDownload()

	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		live.handler.Converter.Stop()
	}()

	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("the download kept running after Stop")
	}
	assertNoUploads(t, live.handlerTestEnv)
	assert.Equal(t, "failed", live.status(id).State)
	assert.Contains(t, live.status(id).Error, "shutting down")
}
