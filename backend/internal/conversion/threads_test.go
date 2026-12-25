package conversion

import (
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncoderThreads(t *testing.T) {
	tests := []struct {
		cpus, workers int
		want          int
	}{
		{1, 1, 1},
		{1, 2, 1}, // Never 0, which would give x265 no thread pool
		{2, 1, 2},
		{2, 2, 1},
		{3, 2, 1},
		{4, 2, 2},
		{10, 1, 10},
		{10, 2, 5},
		{10, 3, 3},
		{10, 10, 1},
		{10, 64, 1},
		{64, 2, 32},
	}
	for _, tt := range tests {
		got := encoderThreads(tt.cpus, tt.workers)
		assert.Equal(t, tt.want, got, "%d CPUs, %d workers", tt.cpus, tt.workers)
		assert.LessOrEqual(t, got*tt.workers, max(tt.cpus, tt.workers), "%d CPUs, %d workers", tt.cpus, tt.workers)
	}
}

// GOMAXPROCS is the CPU limit of a container, if there is one.
func TestNewVideoConverter_SharesTheAvailableCPUs(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(4))
	assert.Equal(t, 2, NewVideoConverter(2, 0, NewStore()).encoderThreads)
}

// x265 takes the size of its thread pool only from its own option, not from ffmpeg's -threads.
func TestFFmpegArgs_LimitEncoderThreads(t *testing.T) {
	args, err := ffmpegArgs(Job{TargetFormat: "mp4"}, mediaInfo{}, 3, "out.mp4")
	require.NoError(t, err)
	assert.Contains(t, strings.Join(args, " "), "-x265-params log-level=error:pools=3 ")
	assert.NotContains(t, args, "-threads")
}
