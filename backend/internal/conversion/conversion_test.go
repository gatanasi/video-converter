package conversion

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gatanasi/video-converter/internal/constants"
	"github.com/gatanasi/video-converter/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// requireFFmpeg skips the test when ffmpeg or ffprobe is not installed. In CI it
// fails instead, so the real-ffmpeg tests cannot silently stop running there.
func requireFFmpeg(t *testing.T) {
	t.Helper()
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			if os.Getenv("CI") != "" {
				t.Fatalf("%s not found in PATH; CI must install it", bin)
			}
			t.Skipf("%s not found in PATH", bin)
		}
	}
}

// makeClip writes a 1-second test clip to dir and returns its path. audioEncoder selects
// the audio encoder ("" for no audio track), and outputArgs go just before the output
// path. Fixtures use only encoders built into FFmpeg itself (mpeg4, aac, and the
// experimental vorbis and opus), never optional external libraries such as libvorbis,
// which builds like Homebrew's omit. So a fixture error is a real failure on any build.
// Vorbis and Opus clips go in Matroska rather than WebM, because WebM requires VP8, VP9
// or AV1 video, which FFmpeg has no built-in encoder for.
func makeClip(t *testing.T, dir, name, audioEncoder string, outputArgs ...string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	args := []string{"-y", "-v", "error", "-f", "lavfi", "-i", "testsrc=d=1:s=320x240"}
	if audioEncoder != "" {
		args = append(args, "-f", "lavfi", "-i", "sine=d=1",
			"-ac", "2", // The built-in vorbis encoder only supports stereo
			"-c:a", audioEncoder, "-strict", "experimental")
	}
	args = append(args, "-c:v", "mpeg4")
	args = append(args, outputArgs...)
	args = append(args, path)
	out, err := exec.Command("ffmpeg", args...).CombinedOutput()
	require.NoError(t, err, "cannot create %s fixture: %s", name, out)
	return path
}

// audioPacketHash hashes the encoded packets of the first audio stream in path. A stream
// copy leaves the hash unchanged; any re-encode changes it.
func audioPacketHash(t *testing.T, path string) string {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-v", "error", "-i", path,
		"-map", "0:a:0", "-c", "copy", "-f", "hash", "-").Output()
	require.NoError(t, err)
	return strings.TrimSpace(string(out))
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

func TestProbeMedia(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()

	tests := []struct {
		name         string
		file         string
		audioEncoder string
		outputArgs   []string
		expected     []string
	}{
		{"Vorbis", "vorbis.mkv", "vorbis", nil, []string{"vorbis"}},
		{"No audio", "silent.mkv", "", nil, []string{}},
		// ReplayGain tags become audio side data, which made CSV output read "aac,".
		{"AAC with side data", "replaygain.mp4", "aac",
			[]string{"-movflags", "use_metadata_tags", "-metadata", "replaygain_track_gain=-5.0 dB"},
			[]string{"aac"}},
		// MPEG-TS repeats each stream under "programs", which made text output list it twice.
		{"AAC in MPEG-TS", "aac.ts", "aac", nil, []string{"aac"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, err := probeMedia(t.Context(), makeClip(t, dir, tt.file, tt.audioEncoder, tt.outputArgs...))
			require.NoError(t, err)
			assert.Equal(t, tt.expected, info.AudioCodecs)
			assert.InDelta(t, 1.0, info.DurationSeconds, 0.1)
		})
	}

	t.Run("Missing file", func(t *testing.T) {
		_, err := probeMedia(t.Context(), filepath.Join(dir, "missing.mkv"))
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
		audioEncoder string
		targetFormat string
		wantAudio    []string
		wantCopy     bool // the source audio must be stream-copied, not re-encoded
	}{
		{"Vorbis to MP4", "vorbis", "mp4", []string{"aac"}, false},
		{"Vorbis to MOV", "vorbis", "mov", []string{"aac"}, false},
		{"Opus to MP4", "opus", "mp4", []string{"aac"}, false},
		{"Opus to MOV", "opus", "mov", []string{"aac"}, false},
		{"AAC to MP4", "aac", "mp4", []string{"aac"}, true},
		{"AAC to MOV", "aac", "mov", []string{"aac"}, true},
		{"No audio to MP4", "", "mp4", []string{}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			input := makeClip(t, dir, "in.mkv", tt.audioEncoder)
			output := filepath.Join(dir, "out."+tt.targetFormat)

			// Hash before converting: convertVideo deletes the input on success.
			var inputHash string
			if tt.wantCopy {
				inputHash = audioPacketHash(t, input)
			}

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

			store.SetStatus(job.ConversionID, job.Status)
			converter.convertVideo(job)

			status, ok := store.GetStatus(job.ConversionID)
			require.True(t, ok)
			require.Empty(t, status.Error)
			require.True(t, status.Complete)

			info, err := probeMedia(t.Context(), output)
			require.NoError(t, err)
			assert.Equal(t, tt.wantAudio, info.AudioCodecs)
			if tt.wantCopy {
				assert.Equal(t, inputHash, audioPacketHash(t, output), "AAC audio was re-encoded instead of copied")
			}
		})
	}
}

// A job must not report another job's file as its own result, or modify or delete it.
func TestConvertVideo_ExistingOutputFailsJobAndIsUntouched(t *testing.T) {
	requireFFmpeg(t)

	tests := []struct {
		name      string
		makeInput func(t *testing.T, dir string) string
	}{
		{"Valid input", func(t *testing.T, dir string) string {
			return makeClip(t, dir, "in.mkv", "")
		}},
		// ffmpeg fails on this one, which leads to the cleanup that deletes the output.
		{"Unreadable input", func(t *testing.T, dir string) string {
			path := filepath.Join(dir, "in.mkv")
			require.NoError(t, os.WriteFile(path, []byte("not a video"), 0o600))
			return path
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			input := tt.makeInput(t, dir)
			output := makeClip(t, dir, "out.mp4", "")
			before, err := os.ReadFile(output)
			require.NoError(t, err)

			store := NewStore()
			job := models.ConversionJob{
				ConversionID:     "test",
				TargetFormat:     "mp4",
				VideoPreset:      "ultrafast",
				VideoCRF:         28,
				UploadedFilePath: input,
				OutputFilePath:   output,
				Status:           &models.ConversionStatus{Format: "mp4", OutputPath: output},
			}
			store.SetStatus(job.ConversionID, job.Status)
			NewVideoConverter(1, store).convertVideo(job)

			status, ok := store.GetStatus("test")
			require.True(t, ok)
			assert.True(t, status.Complete)
			assert.Equal(t, "Output file out.mp4 already exists", status.Error)

			after, err := os.ReadFile(output)
			require.NoError(t, err, "the existing output was deleted")
			assert.True(t, bytes.Equal(before, after), "the existing output was modified")
			assert.NoFileExists(t, input, "the job's own input was not cleaned up")
		})
	}
}

// copyingFFmpeg replaces ffmpeg by a script that copies its input to its output, and the other
// tools by scripts that do nothing. Then more is run after the copy.
func copyingFFmpeg(t *testing.T, more string) {
	t.Helper()
	putInPath(t, "ffprobe", "echo '{}'")
	putInPath(t, "ffmpeg", `[ "$3" = -i ] || exit 9
for output; do :; done
cp "$4" "$output"
`+more)
	putInPath(t, "exiftool", ":")
}

func newTestJob(id, input, output string) models.ConversionJob {
	return models.ConversionJob{
		ConversionID:     id,
		TargetFormat:     "mp4",
		VideoPreset:      "ultrafast",
		VideoCRF:         28,
		UploadedFilePath: input,
		OutputFilePath:   output,
		Status:           &models.ConversionStatus{Format: "mp4", OutputPath: output},
	}
}

// Nothing was in the way when the job started, but something is when it wants to publish.
func TestConvertVideo_OutputCreatedMeanwhileIsUntouched(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "in.mkv"), filepath.Join(dir, "out.mp4")
	require.NoError(t, os.WriteFile(input, []byte("this job's video"), 0o600))
	copyingFFmpeg(t, fmt.Sprintf("echo 'another file' > '%s'", output))

	store := NewStore()
	job := newTestJob("test", input, output)
	store.SetStatus(job.ConversionID, job.Status)
	NewVideoConverter(1, store).convertVideo(job)

	status, _ := store.GetStatus(job.ConversionID)
	assert.True(t, status.Complete)
	assert.Equal(t, "Output file out.mp4 already exists", status.Error)
	assert.Equal(t, []string{"out.mp4"}, filesUnder(t, dir))
	assertFileContent(t, "another file\n", output)
}

// Jobs with the same output path are as good as impossible, but must not mix up their results.
func TestConvertVideo_SameOutputPathSucceedsOnce(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "out.mp4")
	copyingFFmpeg(t, "")
	store := NewStore()
	converter := NewVideoConverter(1, store)

	var wg sync.WaitGroup
	ids := []string{"a", "b", "c", "d", "e"}
	for _, id := range ids {
		job := newTestJob(id, filepath.Join(dir, id+".mkv"), output)
		require.NoError(t, os.WriteFile(job.UploadedFilePath, []byte("video of "+id), 0o600))
		store.SetStatus(id, job.Status)
		wg.Go(func() { converter.convertVideo(job) })
	}
	wg.Wait()

	succeeded := []string{}
	for _, id := range ids {
		status, _ := store.GetStatus(id)
		assert.True(t, status.Complete)
		if status.Error == "" {
			succeeded = append(succeeded, id)
		}
	}
	require.Len(t, succeeded, 1)
	assertFileContent(t, "video of "+succeeded[0], output)
	assert.Equal(t, []string{"out.mp4"}, filesUnder(t, dir))
}

func TestProgressHandler(t *testing.T) {
	const id = "test"
	newJob := func(durationSeconds float64) (handle func(string), progress func() float64) {
		store := NewStore()
		store.SetStatus(id, &models.ConversionStatus{})
		handle = NewVideoConverter(1, store).progressHandler(id, durationSeconds)
		return handle, func() float64 {
			status, _ := store.GetStatus(id)
			return status.Progress
		}
	}

	t.Run("Known duration", func(t *testing.T) {
		handle, progress := newJob(8)
		handle("out_time_us=N/A")
		assert.Zero(t, progress())
		handle("out_time_us=2000000")
		assert.InDelta(t, 25, progress(), 0.001)
		handle("frame=7")
		handle("out_time_us=-1")
		handle("not a pair")
		assert.InDelta(t, 25, progress(), 0.001)
		handle("out_time_us=9000000")
		assert.InDelta(t, constants.ProgressMaxBeforeCompletion, progress(), 0.001)
	})

	t.Run("Unknown duration", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			handle, progress := newJob(0)
			for range 3 {
				handle("out_time_us=N/A")
				handle("out_time_us=N/A") // Too soon to count
				time.Sleep(constants.ProgressUpdateThrottle + time.Millisecond)
			}
			assert.InDelta(t, 3*constants.ProgressIncrementStep, progress(), 0.001)
		})
	})
}
