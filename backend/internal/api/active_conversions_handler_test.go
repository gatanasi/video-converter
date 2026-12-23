package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gatanasi/video-converter/internal/models"
	"github.com/stretchr/testify/assert"
)

func TestActiveConversionsHandler(t *testing.T) {
	t.Run("queued and running", func(t *testing.T) {
		live := startLiveAPI(t)
		assert.JSONEq(t, "[]", live.request(http.MethodGet, RouteActiveConversions).Body.String())
		running, release := holdJobIn(live, "ffmpeg")
		queued := live.upload()

		active := getJSON[[]models.ConversionStatusResponse](live, RouteActiveConversions)

		assert.Equal(t, []models.ConversionStatusResponse{live.status(running), live.status(queued)}, active)
		assert.Equal(t, []string{"running", "queued"}, []string{active[0].State, active[1].State})

		release()
		live.waitForEnd(running)
		live.waitForEnd(queued)
		assert.Empty(t, getJSON[[]models.ConversionStatusResponse](live, RouteActiveConversions))
	})

	t.Run("method not allowed", func(t *testing.T) {
		env := newHandlerTestEnv(t)

		req := httptest.NewRequest(http.MethodPost, RouteActiveConversions, nil)
		res := httptest.NewRecorder()

		env.handler.ActiveConversionsHandler(res, req)

		assert.Equal(t, http.StatusMethodNotAllowed, res.Code)
	})
}
