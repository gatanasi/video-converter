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

// A Drive download runs inside its request, so it would hold up the shutdown.
func TestConvertFromDriveHandler_StopInterruptsDownload(t *testing.T) {
	env := newHandlerTestEnv(t)
	downloading := make(chan struct{})
	env.useFakeDrive(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("the first part of a video"))
		_ = http.NewResponseController(w).Flush()
		close(downloading)
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})
	res := httptest.NewRecorder()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		env.handler.ConvertFromDriveHandler(res, newConvertRequest(t, "file-id"))
	}()
	<-downloading

	env.handler.Converter.Stop()

	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("the download kept running after Stop")
	}
	assert.Equal(t, http.StatusInternalServerError, res.Code)
	assertNoUploads(t, env)
	for id, status := range env.store.GetAllStatuses() {
		assert.True(t, status.Complete, "job %s never ended", id)
	}
}
