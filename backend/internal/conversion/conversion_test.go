package conversion

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gatanasi/video-converter/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// requireFFmpeg skips the test when ffmpeg or ffprobe is not installed.
func requireFFmpeg(t *testing.T) {
	t.Helper()
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s not found in PATH", bin)
		}
	}
}

// makeClip writes a short test clip with the given audio encoder ("" for no audio)
// to dir and returns its path. It skips the test if the local ffmpeg build cannot
// produce the clip (for example, it lacks the requested encoder).
func makeClip(t *testing.T, dir, name, audioEncoder string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	args := []string{"-y", "-v", "error", "-f", "lavfi", "-i", "testsrc=d=1:s=320x240"}
	if audioEncoder != "" {
		args = append(args, "-f", "lavfi", "-i", "sine=d=1", "-c:a", audioEncoder)
	}
	args = append(args, "-c:v", "libvpx", path)
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Skipf("cannot create %s fixture: %v: %s", name, err, out)
	}
	return path
}

// outputAudioCodecs returns the codec names of the audio streams in path.
func outputAudioCodecs(t *testing.T, path string) []string {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "a",
		"-show_entries", "stream=codec_name", "-of", "csv=p=0", path).Output()
	require.NoError(t, err)
	return strings.Fields(string(out))
}

func TestSelectAudioCodec(t *testing.T) {
	tests := []struct {
		name         string
		sourceCodecs []string
		expected     string
	}{
		{"AAC is copied", []string{"aac"}, "copy"},
		{"All AAC streams are copied", []string{"aac", "aac"}, "copy"},
		{"Vorbis is re-encoded", []string{"vorbis"}, "aac"},
		{"Opus is re-encoded", []string{"opus"}, "aac"},
		{"MP3 is re-encoded", []string{"mp3"}, "aac"},
		{"LATM AAC is re-encoded", []string{"aac_latm"}, "aac"},
		{"Any non-AAC stream forces re-encode", []string{"aac", "opus"}, "aac"},
		{"Unknown codecs are re-encoded", nil, "aac"},
		{"No audio streams", []string{}, "aac"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, selectAudioCodec(tt.sourceCodecs))
		})
	}
}

func TestProbeAudioCodecs(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()

	t.Run("Vorbis", func(t *testing.T) {
		codecs, err := probeAudioCodecs(makeClip(t, dir, "vorbis.webm", "libvorbis"))
		require.NoError(t, err)
		assert.Equal(t, []string{"vorbis"}, codecs)
	})

	t.Run("No audio", func(t *testing.T) {
		codecs, err := probeAudioCodecs(makeClip(t, dir, "silent.webm", ""))
		require.NoError(t, err)
		assert.Empty(t, codecs)
	})

	t.Run("Missing file", func(t *testing.T) {
		_, err := probeAudioCodecs(filepath.Join(dir, "missing.webm"))
		assert.Error(t, err)
	})
}

func TestConvertVideo_KeepSoundProducesAppleCompatibleAudio(t *testing.T) {
	requireFFmpeg(t)
	if testing.Short() {
		t.Skip("runs real ffmpeg encodes")
	}

	tests := []struct {
		name         string
		input        string
		audioEncoder string
		targetFormat string
	}{
		{"Vorbis to MP4", "in.webm", "libvorbis", "mp4"},
		{"Vorbis to MOV", "in.webm", "libvorbis", "mov"},
		{"Opus to MP4", "in.webm", "libopus", "mp4"},
		{"Opus to MOV", "in.webm", "libopus", "mov"},
		{"AAC to MP4", "in.mkv", "aac", "mp4"},
		{"AAC to MOV", "in.mkv", "aac", "mov"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			input := makeClip(t, dir, tt.input, tt.audioEncoder)
			output := filepath.Join(dir, "out."+tt.targetFormat)

			store := NewStore()
			converter := NewVideoConverter(1, store)
			job := models.ConversionJob{
				ConversionID:     "test-" + tt.targetFormat,
				TargetFormat:     tt.targetFormat,
				VideoPreset:      "ultrafast",
				VideoCRF:         28,
				UploadedFilePath: input,
				OutputFilePath:   output,
				Status:           &models.ConversionStatus{Format: tt.targetFormat},
			}

			converter.convertVideo(job)

			status, ok := store.GetStatus(job.ConversionID)
			require.True(t, ok)
			require.Empty(t, status.Error)
			require.True(t, status.Complete)
			assert.Equal(t, []string{"aac"}, outputAudioCodecs(t, output))
		})
	}
}
