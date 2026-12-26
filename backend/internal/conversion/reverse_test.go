package conversion

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const megabyte = 1 << 20

func videoStream(width, height int, pixelFormat string, packets int64) mediaStream {
	return mediaStream{Type: "video", Width: width, Height: height, PixelFormat: pixelFormat, Packets: packets}
}

func audioStream(sampleFormat string, sampleRate, channels int, packets int64) mediaStream {
	return mediaStream{Type: "audio", SampleFormat: sampleFormat, SampleRate: sampleRate, Channels: channels, Packets: packets}
}

func TestReverseMemory(t *testing.T) {
	fullHD := videoStream(1920, 1080, "yuv420p", 300)
	stereo := audioStream("fltp", 48000, 2, 470)
	coded := videoStream(16, 16, "yuv420p", 300)
	coded.CodedWidth, coded.CodedHeight = 1920, 1088

	tests := []struct {
		name      string
		info      mediaInfo
		withSound bool
		// The memory of the frames themselves. The estimate must not be lower, and not much higher.
		framesMB float64
	}{
		{"10 s of 1080p", mediaInfo{Streams: []mediaStream{fullHD}}, false, 890},
		{"portrait", mediaInfo{Streams: []mediaStream{videoStream(1080, 1920, "yuv420p", 300)}}, false, 890},
		{"30 s of 4K", mediaInfo{Streams: []mediaStream{videoStream(3840, 2160, "yuv420p", 900)}}, false, 10678},
		{"10 bits per color", mediaInfo{Streams: []mediaStream{videoStream(1920, 1080, "yuv420p10le", 300)}}, false, 1780},
		{"ProRes 422", mediaInfo{Streams: []mediaStream{videoStream(1920, 1080, "yuv422p10le", 300)}}, false, 2373},
		{"unusual format counts as the largest", mediaInfo{Streams: []mediaStream{videoStream(1920, 1080, "gbrapf32le", 300)}}, false, 9492},
		{"unknown format counts as the largest", mediaInfo{Streams: []mediaStream{videoStream(1920, 1080, "", 300)}}, false, 9492},
		{"decoder needs more than what is shown", mediaInfo{Streams: []mediaStream{coded}}, false, 896},
		{"no duration", mediaInfo{Streams: []mediaStream{fullHD, stereo}}, false, 890},
		{"cover picture", mediaInfo{Streams: []mediaStream{fullHD, videoStream(600, 600, "yuvj444p", 1)}}, false, 890},
		{"larger second video", mediaInfo{Streams: []mediaStream{videoStream(640, 360, "yuv420p", 300), fullHD}}, false, 890},
		{"audio is dropped", mediaInfo{DurationSeconds: 10, Streams: []mediaStream{fullHD, stereo}}, false, 890},
		{"no audio", mediaInfo{DurationSeconds: 10, Streams: []mediaStream{fullHD}}, true, 890},

		// The AAC decoder allocates twice as much as the samples need
		{"with audio", mediaInfo{DurationSeconds: 10, Streams: []mediaStream{fullHD, stereo}}, true, 890 + 2*3.7},
		{"hours of audio with a still picture", mediaInfo{DurationSeconds: 7200, Streams: []mediaStream{
			videoStream(640, 360, "yuv420p", 1), audioStream("fltp", 48000, 2, 337500)}}, true, 2 * 2637},
		{"64-bit samples", mediaInfo{DurationSeconds: 7200, Streams: []mediaStream{
			videoStream(640, 360, "yuv420p", 1), audioStream("dblp", 48000, 2, 337500)}}, true, 2 * 5273},
		{"empty audio", mediaInfo{DurationSeconds: 10, Streams: []mediaStream{fullHD, audioStream("fltp", 0, 2, 0)}}, true, 890},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := reverseMemory(tt.info, tt.withSound)
			require.NoError(t, err)
			assert.GreaterOrEqual(t, got/megabyte, tt.framesMB)
			assert.LessOrEqual(t, got/megabyte, tt.framesMB*1.3)
		})
	}
}

// Whatever ffprobe could not find out must lead to a refusal, not to a low estimate.
func TestReverseMemory_Unknown(t *testing.T) {
	video := videoStream(1920, 1080, "yuv420p", 300)
	tests := []struct {
		name       string
		info       mediaInfo
		wantReason string
	}{
		{"nothing is known", mediaInfo{}, "its frames could not be counted"},
		{"only audio", mediaInfo{DurationSeconds: 10, Streams: []mediaStream{audioStream("fltp", 48000, 2, 470)}}, "its frames could not be counted"},
		{"no frames", mediaInfo{DurationSeconds: 10, Streams: []mediaStream{videoStream(1920, 1080, "yuv420p", 0)}}, "its frames could not be counted"},
		{"no frame size", mediaInfo{DurationSeconds: 10, Streams: []mediaStream{videoStream(0, 0, "yuv420p", 300)}}, "the size of its frames is unknown"},
		{"no duration", mediaInfo{Streams: []mediaStream{video, audioStream("fltp", 48000, 2, 470)}}, "the length of its sound is unknown"},
		{"no sample rate", mediaInfo{DurationSeconds: 10, Streams: []mediaStream{video, audioStream("fltp", 0, 2, 470)}}, "the length of its sound is unknown"},
		{"no channels", mediaInfo{DurationSeconds: 10, Streams: []mediaStream{video, audioStream("fltp", 48000, 0, 470)}}, "the length of its sound is unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := reverseMemory(tt.info, true)
			assert.ErrorContains(t, err, tt.wantReason)
		})
	}
}

func TestReverseRefusal(t *testing.T) {
	// 100 frames, each 4 MB and some overhead
	info := mediaInfo{Streams: []mediaStream{videoStream(1024, 1024, "yuv422p10le", 100)}}

	for limitMB, want := range map[int64]string{
		500: "",
		401: "",
		400: "This video is too long to reverse: it would need about 401 MB of memory and the limit is 400 MB.",
		1:   "This video is too long to reverse: it would need about 401 MB of memory and the limit is 1 MB.",
	} {
		assert.Equal(t, want, reverseRefusal(info, true, limitMB*megabyte), "limit of %d MB", limitMB)
	}

	info.Streams[0].Packets = 1600
	assert.Equal(t, "This video is too long to reverse: it would need about 6.3 GB of memory and the limit is 1 GB.",
		reverseRefusal(info, true, 1024*megabyte))
	assert.Equal(t, "This video is too long to reverse: it would need about 6.3 GB of memory and the limit is 6.2 GB.",
		reverseRefusal(info, true, 6400*megabyte), "the two sizes must not look the same")

	assert.Equal(t, "This video cannot be reversed: its frames could not be counted.",
		reverseRefusal(mediaInfo{}, true, 1024*megabyte))
}

func TestProcess_Reverse(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	run := func(name string, limit int64) Status {
		job := newTestJob(name, makeClip(t, dir, name+".mkv", "aac"), filepath.Join(dir, name+".mp4"))
		job.ReverseVideo = true
		return runJobWithLimit(t, job, limit)
	}

	status := run("fits", 20*megabyte)
	assert.Equal(t, StateDone, status.State, status.Error)
	info, err := probeMedia(t.Context(), filepath.Join(dir, "fits.mp4"), true)
	require.NoError(t, err)
	assert.Equal(t, []string{"aac"}, info.AudioCodecs)
	assert.EqualValues(t, 25, info.Streams[0].Packets)

	status = run("refused", megabyte)
	assert.Equal(t, StateFailed, status.State)
	assert.Regexp(t, `^This video is too long to reverse: it would need about \d+ MB of memory and the limit is 1 MB\.$`, status.Error)
	assert.Equal(t, []string{"fits.mp4"}, filesUnder(t, dir))
}
