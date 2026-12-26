package conversion

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFFmpegArgs_OnlyForTargetFormats(t *testing.T) {
	for format, want := range map[string]bool{"mov": true, "mp4": true, "": false, "avi": false, "MP4": false} {
		_, known := MediaType(format)
		assert.Equal(t, want, known, format)

		_, err := ffmpegArgs(Job{TargetFormat: format}, mediaInfo{}, 1, "out")
		assert.Equal(t, want, err == nil, format)
	}
}

// x265 does not follow ffmpeg's "-v". Without its own level, it writes a summary for every video.
func TestFFmpegArgs_X265OnlyReportsErrors(t *testing.T) {
	args, err := ffmpegArgs(Job{TargetFormat: "mp4"}, mediaInfo{}, 1, "out")
	require.NoError(t, err)

	option := slices.Index(args, "-x265-params")
	require.NotEqual(t, -1, option)
	assert.Contains(t, strings.Split(args[option+1], ":"), "log-level=error")
}

// Without the first "+", ffmpeg would write each repeated line instead of counting them.
func TestFFmpegArgs_KeepsTheDefaultLogFlags(t *testing.T) {
	args, err := ffmpegArgs(Job{TargetFormat: "mp4"}, mediaInfo{}, 1, "out")
	require.NoError(t, err)

	option := slices.Index(args, "-v")
	require.NotEqual(t, -1, option)
	assert.Equal(t, "+level+warning", args[option+1])
}
