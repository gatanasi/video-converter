package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/gatanasi/video-converter/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests in this file check that both ways to start a conversion treat its options alike.

// convertRequests returns the same conversion request for every way to send the video.
func convertRequests(t *testing.T, options models.DriveConversionRequest) map[string]*http.Request {
	t.Helper()
	options.FileID = "file-id"
	payload, err := json.Marshal(options)
	require.NoError(t, err)
	return map[string]*http.Request{
		"Drive": httptest.NewRequest(http.MethodPost, RouteConvertFromDrive, bytes.NewReader(payload)),
		"upload": newFormRequest(t,
			formPart{"videoFile", options.FileName, "fake video content"},
			formPart{name: "targetFormat", content: options.TargetFormat},
			formPart{name: "quality", content: options.Quality},
			formPart{name: "reverseVideo", content: strconv.FormatBool(options.ReverseVideo)},
			formPart{name: "removeSound", content: strconv.FormatBool(options.RemoveSound)},
		),
	}
}

func sendVideo(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("fake video content")) }

func TestConvert_OptionsReachFFmpeg(t *testing.T) {
	tests := []struct {
		name        string
		options     models.DriveConversionRequest
		wantQuality string
		wantArgs    []string
		notWanted   []string
	}{
		{"defaults", models.DriveConversionRequest{FileName: "a.avi", TargetFormat: "mp4"},
			"default", []string{"-crf 22", "-preset slow "}, []string{"reverse", "-an"}},
		{"high quality without sound", models.DriveConversionRequest{FileName: "a.avi", TargetFormat: "mov", Quality: " High", RemoveSound: true},
			"high", []string{"-crf 20", "-an"}, []string{"reverse"}},
		{"unknown quality, reversed", models.DriveConversionRequest{FileName: "a.avi", TargetFormat: "mp4", Quality: "ultra", ReverseVideo: true},
			"default", []string{"-crf 22", "-vf reverse", "-af areverse"}, []string{"-an"}},
	}

	for _, tt := range tests {
		for source, req := range convertRequests(t, tt.options) {
			t.Run(tt.name+"/"+source, func(t *testing.T) {
				live := startLiveAPI(t)
				live.useFakeDrive(t, sendVideo)

				status := live.waitForSuccess(live.start(req))

				assert.Equal(t, tt.wantQuality, status.Quality)
				assert.Equal(t, tt.options.TargetFormat, status.Format)
				args, err := os.ReadFile(live.tools.runsFile("ffmpeg"))
				require.NoError(t, err)
				for _, want := range tt.wantArgs {
					assert.Contains(t, string(args), want)
				}
				for _, notWanted := range tt.notWanted {
					assert.NotContains(t, string(args), notWanted)
				}
			})
		}
	}
}

// Whatever a video is called, its files stay in their directories, their names are unique, and the
// result can be downloaded and deleted.
func TestConvert_FileNames(t *testing.T) {
	tests := []struct {
		fileName string
		wantName string // Without the ID and the extension
	}{
		{"clip.mov", "clip"},
		{"no extension", "no_extension"},
		{"../../evil.mov", "evil"},
		{"/etc/passwd", "passwd"},
		{`..\..\evil.mov`, "evil"},
		{"-i.mov", "-i"},
		{"$(rm x); 'é' \"q\".mov", "rm_x_q_"},
		{"my..clip.mov", "my.clip"},
		{"clip...mov", "clip"},
	}

	for _, tt := range tests {
		for source, req := range convertRequests(t, models.DriveConversionRequest{FileName: tt.fileName, TargetFormat: "mp4"}) {
			t.Run(tt.fileName+"/"+source, func(t *testing.T) {
				live := startLiveAPI(t)
				live.useFakeDrive(t, sendVideo)
				live.tools.hold("ffmpeg")
				id := live.start(req)
				live.tools.waitUntilRunning("ffmpeg", id)

				inputs, err := os.ReadDir(live.uploadsDir)
				require.NoError(t, err)
				require.Len(t, inputs, 1)
				assert.True(t, strings.HasPrefix(inputs[0].Name(), id+"-"), inputs[0].Name())
				live.tools.release("ffmpeg")

				status := live.waitForSuccess(id)
				assert.Equal(t, tt.wantName+"-"+id[:8]+".mp4", status.FileName)
				live.requireStoredFiles(status.FileName)

				assert.Equal(t, http.StatusOK, live.request(http.MethodGet, status.DownloadURL).Code)
				assert.Equal(t, http.StatusOK, live.request(http.MethodDelete, RouteDeleteFile+status.FileName).Code)
				live.requireStoredFiles()
			})
		}
	}
}

// A reversed video is kept in memory as a whole, so one that needs too much is refused.
func TestConvert_ReverseMemoryLimit(t *testing.T) {
	const (
		tooLong = `{"format": {"duration": "60"}, "streams": [{"codec_type": "video", "codec_name": "hevc",
			"width": 1920, "height": 1080, "pix_fmt": "yuv420p", "nb_read_packets": "1800"}]}`
		unknownSoundLength = `{"streams": [
			{"codec_type": "video", "width": 160, "height": 120, "pix_fmt": "yuv420p", "nb_read_packets": "30"},
			{"codec_type": "audio", "sample_fmt": "fltp", "sample_rate": "48000", "channels": 2, "nb_read_packets": "47"}]}`
	)
	tests := []struct {
		name      string
		probe     string
		options   models.DriveConversionRequest
		wantError string // Empty if the video is converted
	}{
		{"too long", tooLong, models.DriveConversionRequest{ReverseVideo: true},
			"This video is too long to reverse: it would need about 5.6 GB of memory and the limit is 1 GB."},
		{"too long, but not reversed", tooLong, models.DriveConversionRequest{}, ""},
		{"unknown length", "{}", models.DriveConversionRequest{ReverseVideo: true},
			"This video cannot be reversed: its frames could not be counted."},
		{"unknown length of the sound", unknownSoundLength, models.DriveConversionRequest{ReverseVideo: true},
			"This video cannot be reversed: the length of its sound is unknown. It may work without the sound."},
		{"unknown length of the sound, but no sound", unknownSoundLength, models.DriveConversionRequest{ReverseVideo: true, RemoveSound: true}, ""},
	}

	for _, tt := range tests {
		tt.options.FileName, tt.options.TargetFormat = "clip.mov", "mp4"
		for source, req := range convertRequests(t, tt.options) {
			t.Run(tt.name+"/"+source, func(t *testing.T) {
				live := startLiveAPI(t)
				live.useFakeDrive(t, sendVideo)
				live.tools.replace("ffprobe", "echo '"+tt.probe+"'")

				status := live.waitForEnd(live.start(req))

				assert.Equal(t, tt.wantError, status.Error)
				assert.Equal(t, tt.wantError == "", live.tools.ranFor("ffmpeg", status.ID))
				if tt.wantError != "" {
					assert.Equal(t, "failed", status.State)
					live.requireStoredFiles()
				}
				probeArgs, err := os.ReadFile(live.tools.runsFile("ffprobe"))
				require.NoError(t, err)
				assert.Equal(t, tt.options.ReverseVideo, strings.Contains(string(probeArgs), "-count_packets"))
			})
		}
	}
}
