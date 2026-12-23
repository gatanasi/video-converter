package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gatanasi/video-converter/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStatusHandler(t *testing.T) {
	t.Run("conversion found", func(t *testing.T) {
		live := startLiveAPI(t)
		live.tools.replace("ffprobe", `echo '{"format": {"duration": "10"}}'`)
		live.tools.replace("ffmpeg", fmt.Sprintf(`echo "converted video" > "$last"
echo out_time_us=5000000
while [ -e '%s' ]; do sleep 0.01; done`, live.tools.holdFile("ffmpeg")))
		id, release := holdJobIn(live, "ffmpeg")
		require.Eventually(t, func() bool { return live.status(id).Progress > 0 }, waitLimit, time.Millisecond)

		running := live.status(id)
		release()
		done := live.waitForEnd(id)

		fileName := "test-video-" + id[:8] + ".mp4"
		assert.Equal(t, models.ConversionStatusResponse{
			ID: id, FileName: fileName, Format: "mp4", Quality: "default", State: "running", Progress: 50,
		}, running)
		assert.Equal(t, models.ConversionStatusResponse{
			ID: id, FileName: fileName, Format: "mp4", Quality: "default", State: "done", Progress: 100,
			Complete: true, DownloadURL: RouteDownload + fileName,
		}, done)
	})

	t.Run("conversion not found", func(t *testing.T) {
		env := newHandlerTestEnv(t)

		req := httptest.NewRequest(http.MethodGet, RouteConversionStatus+"missing-id", nil)
		res := httptest.NewRecorder()

		env.handler.StatusHandler(res, req)

		assert.Equal(t, http.StatusNotFound, res.Code)

		var payload models.ConversionResponse
		decodeErr := json.NewDecoder(res.Body).Decode(&payload)
		assert.NoError(t, decodeErr)
		assert.False(t, payload.Success)
		assert.Contains(t, payload.Error, "not found")
	})
}
