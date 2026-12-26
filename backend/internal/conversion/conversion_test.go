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
			info, err := probeMedia(t.Context(), makeClip(t, dir, tt.file, tt.audioEncoder, tt.outputArgs...), false)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, info.AudioCodecs)
			assert.InDelta(t, 1.0, info.DurationSeconds, 0.1)
			for _, stream := range info.Streams {
				assert.Zero(t, stream.Packets, "reading the whole file takes long and was not asked for")
			}
		})
	}

	// What reverseMemory needs, from a file whose header has no duration, as browsers record them
	t.Run("Counted frames", func(t *testing.T) {
		info, err := probeMedia(t.Context(), makeClip(t, dir, "live.mkv", "aac", "-live", "1"), true)
		require.NoError(t, err)
		assert.Zero(t, info.DurationSeconds)
		require.Len(t, info.Streams, 2)
		video, audio := info.Streams[0], info.Streams[1]
		assert.Equal(t, videoStream(320, 240, "yuv420p", 25), mediaStream{Type: video.Type,
			Width: video.Width, Height: video.Height, PixelFormat: video.PixelFormat, Packets: video.Packets})
		assert.GreaterOrEqual(t, video.CodedWidth, 320)
		assert.GreaterOrEqual(t, video.CodedHeight, 240)
		assert.Equal(t, "aac", audio.Codec)
		assert.Equal(t, 2, audio.Channels)
		assert.Equal(t, 44100, audio.SampleRate)
		assert.Equal(t, "fltp", audio.SampleFormat)
		assert.Positive(t, audio.Packets)
	})

	t.Run("Missing file", func(t *testing.T) {
		_, err := probeMedia(t.Context(), filepath.Join(dir, "missing.mkv"), false)
		assert.Error(t, err)
	})
}

func TestProcess_KeepSoundProducesAppleCompatibleAudio(t *testing.T) {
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

			// Hash before converting, which removes the input
			var inputHash string
			if tt.wantCopy {
				inputHash = audioPacketHash(t, input)
			}

			status := runJob(t, newTestJob("test", input, output))
			require.Equal(t, StateDone, status.State, status.Error)

			info, err := probeMedia(t.Context(), output, false)
			require.NoError(t, err)
			assert.Equal(t, tt.wantAudio, info.AudioCodecs)
			if tt.wantCopy {
				assert.Equal(t, inputHash, audioPacketHash(t, output), "AAC audio was re-encoded instead of copied")
			}
		})
	}
}

// A job must not report another job's file as its own result, or modify or delete it.
func TestProcess_ExistingOutputFailsJobAndIsUntouched(t *testing.T) {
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

			status := runJob(t, newTestJob("test", input, output))
			assert.Equal(t, StateFailed, status.State)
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

func newTestJob(id, input, output string) Job {
	return Job{
		ID:           id,
		InputPath:    input,
		OutputPath:   output,
		TargetFormat: strings.TrimPrefix(filepath.Ext(output), "."),
		Quality:      models.QualitySetting{Name: "test", Preset: "ultrafast", CRF: 28},
	}
}

// runJob takes a job through a converter of its own and returns how it ended.
func runJob(t *testing.T, job Job) Status {
	t.Helper()
	return runJobWithLimit(t, job, 0)
}

func runJobWithLimit(t *testing.T, job Job, reverseMemoryLimit int64) Status {
	t.Helper()
	store := NewStore()
	require.NoError(t, store.Enqueue(job))
	ctx, job, ok := store.next()
	require.True(t, ok)
	NewVideoConverter(1, reverseMemoryLimit, store).process(ctx, job)
	status, ok := store.Status(job.ID)
	require.True(t, ok)
	require.True(t, status.State.Terminal(), "the job is still %s", status.State)
	return status
}

// x265 prints a summary when it closes, also after a failure. It must not hide what went wrong.
func TestProcess_ReportsWhyFFmpegFailed(t *testing.T) {
	requireFFmpeg(t)
	ffmpeg, err := exec.LookPath("ffmpeg")
	require.NoError(t, err)
	dir := t.TempDir()
	input := makeClip(t, dir, "in.mov", "")
	// Writing fails after the first block, as on a full disk
	putInPath(t, "ffmpeg", fmt.Sprintf(`trap '' XFSZ; ulimit -f 1; exec '%s' "$@"`, ffmpeg))

	status := runJob(t, newTestJob("test", input, filepath.Join(dir, "out.mp4")))

	assert.Equal(t, StateFailed, status.State)
	assert.Regexp(t, "^Conversion failed: .*File too large", status.Error)
	assert.Empty(t, filesUnder(t, dir))
}

// Nothing was in the way when the job started, but something is when it wants to publish.
func TestProcess_OutputCreatedMeanwhileIsUntouched(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "in.mkv"), filepath.Join(dir, "out.mp4")
	require.NoError(t, os.WriteFile(input, []byte("this job's video"), 0o600))
	copyingFFmpeg(t, fmt.Sprintf("echo 'another file' > '%s'", output))

	status := runJob(t, newTestJob("test", input, output))

	assert.Equal(t, StateFailed, status.State)
	assert.Equal(t, "Output file out.mp4 already exists", status.Error)
	assert.Equal(t, []string{"out.mp4"}, filesUnder(t, dir))
	assertFileContent(t, "another file\n", output)
}

// Jobs with the same output path are as good as impossible, but must not mix up their results.
func TestProcess_SameOutputPathSucceedsOnce(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "out.mp4")
	copyingFFmpeg(t, "")

	var wg sync.WaitGroup
	ids := []string{"a", "b", "c", "d", "e"}
	statuses := make([]Status, len(ids))
	for i, id := range ids {
		job := newTestJob(id, filepath.Join(dir, id+".mkv"), output)
		require.NoError(t, os.WriteFile(job.InputPath, []byte("video of "+id), 0o600))
		wg.Go(func() { statuses[i] = runJob(t, job) })
	}
	wg.Wait()

	succeeded := []string{}
	for _, status := range statuses {
		if status.State == StateDone {
			succeeded = append(succeeded, status.ID)
		} else {
			assert.Equal(t, "Output file out.mp4 already exists", status.Error)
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
		require.NoError(t, store.Enqueue(Job{ID: id}))
		_, _, _ = store.next()
		handle = NewVideoConverter(1, 0, store).progressHandler(id, durationSeconds)
		return handle, func() float64 {
			status, _ := store.Status(id)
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
