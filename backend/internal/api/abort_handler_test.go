package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gatanasi/video-converter/internal/models"
	"github.com/stretchr/testify/assert"
)

// See TestAbort_WorksInEveryState for successful aborts.
func TestAbortConversionHandler(t *testing.T) {
	t.Run("conversion not found", func(t *testing.T) {
		env := newHandlerTestEnv(t)

		req := httptest.NewRequest(http.MethodPost, RouteConversionAbort+"missing-id", nil)
		res := httptest.NewRecorder()

		env.handler.AbortConversionHandler(res, req)

		assert.Equal(t, http.StatusNotFound, res.Code)
	})

	t.Run("already complete", func(t *testing.T) {
		live := startLiveAPI(t)
		id := live.upload()
		done := live.waitForSuccess(id)

		res := live.request(http.MethodPost, RouteConversionAbort+id)

		assert.Equal(t, http.StatusConflict, res.Code)
		var response models.ConversionResponse
		assert.NoError(t, json.NewDecoder(res.Body).Decode(&response))
		assert.False(t, response.Success)
		assert.Contains(t, response.Error, "already complete")
		assert.Equal(t, done, live.status(id))
		assert.Equal(t, []string{done.FileName}, live.listedFiles())
	})
}
