package conversion

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFFmpegArgs_OnlyForTargetFormats(t *testing.T) {
	for format, want := range map[string]bool{"mov": true, "mp4": true, "": false, "avi": false, "MP4": false} {
		_, known := MediaType(format)
		assert.Equal(t, want, known, format)

		_, err := ffmpegArgs(Job{TargetFormat: format}, mediaInfo{}, 1, "out")
		assert.Equal(t, want, err == nil, format)
	}
}
