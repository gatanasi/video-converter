package conversion

import (
	"errors"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFFmpegErrors(t *testing.T) {
	const generic = "Conversion failed"
	exitStatus := errors.New("exit status 183")

	tests := []struct {
		name  string
		lines []string // As ffmpeg writes them with "-v +level+warning"
		want  string
	}{
		{"nothing", nil, generic},
		{"cause and consequences", []string{
			"[vost#0:0/libx265 @ 0x796ecd8000] [warning] Discarding stream metadata 'DURATION'.",
			"x265 [error]: Picture width must be an integer multiple of the specified chroma subsampling",
			"[libx265 @ 0x796ec4ca80] [error] Cannot open libx265 encoder.",
			"[vost#0:0/libx265 @ 0x796ecd8000] [enc:libx265 @ 0x796f064000] [error] Could not open encoder before EOF",
			"[out#0/mp4 @ 0x796f040240] [error] Nothing was written into output file.",
		}, generic + ": Picture width must be an integer multiple of the specified chroma subsampling; Nothing was written into output file"},
		{"a single error", []string{"[fatal] Error opening input files: Invalid data found when processing input"},
			generic + ": Error opening input files: Invalid data found when processing input"},
		{"only warnings", []string{"[in#0 @ 0x7986c34000] [warning] misdetection possible!"}, generic},
		{"repeated error", []string{
			"[in#0 @ 0x793ec34000] [error] moov atom not found",
			"    Last message repeated 5 times",
		}, generic + ": moov atom not found"},
		{"not from ffmpeg", []string{"ffmpeg: error while loading shared libraries: libx265.so.215"}, generic},
		{"slashes that are no path", []string{"[error] Unsupported frame rate 30000/1001 and/or size"},
			generic + ": Unsupported frame rate 30000/1001 and/or size"},

		{"paths of the server", []string{
			"[error] /app/uploads/clip.mov: Invalid data found when processing input",
			"[error] Error opening output file /app/converted/.tmp/clip.mp4.",
			"[out#0/mp4 @ 0x5c66c27aad80] [error] Error opening output /app/converted/clip.mp4: Permission denied",
			"[error] Cannot open '/.hidden/clip.mov'",
			"[error] file:/app/uploads/clip.mov: Input/output error",
			"[error] /vidéos/été.mov: No such file or directory",
			`[error] C:\converter\uploads\clip.mov: Permission denied`,
		}, generic},
		{"path between errors", []string{
			"[in#0 @ 0x793ec34000] [error] moov atom not found",
			"[error] Error opening input file /app/uploads/clip.mov.",
		}, generic + ": moov atom not found"},

		{"harmless error of x265 before the cause", []string{
			"x265 [error]: unable to set thread affinity for NUMA node mask",
			"x265 [error]: unable to set thread affinity for NUMA node mask",
			"[vost#0:0/libx265 @ 0x796ecd8000] [error] Error submitting a packet to the muxer: No space left on device",
			"[out#0/mp4 @ 0x796f040240] [error] Error closing file: No space left on device",
		}, generic + ": Error submitting a packet to the muxer: No space left on device; Error closing file: No space left on device"},

		// A decoder can also write after ffmpeg has given up, because it has its own thread
		{"damage that ffmpeg survives", []string{
			"[h264 @ 0x756ee08e00] [error] non-existing PPS 0 referenced",
			"[h264 @ 0x756ee08e00] [error] no frame!",
			"[aac_adtstoasc @ 0x756f12a2b0] [error] Error parsing ADTS frame header!",
			"[mp4 @ 0x756ec37700] [error] Error applying bitstream filters to an output packet for stream #1: Invalid data found when processing input",
			"[out#0/mp4 @ 0x756ec0c780] [error] Terminating thread with error: Invalid data found when processing input",
			"[h264 @ 0x756ee08e00] [error] error while decoding MB 10 22, bytestream -10",
		}, generic + ": Error parsing ADTS frame header!; Terminating thread with error: Invalid data found when processing input"},
		{"damage that ffmpeg does not survive", []string{
			"[h264 @ 0x74d8c98380] [error] non-existing PPS 0 referenced",
			"[vist#0:0/h264 @ 0x74d8c1c780] [dec:h264 @ 0x74d8c2c500] [error] Decoding error: Invalid data found when processing input",
			"[vist#0:0/h264 @ 0x74d8c1c780] [dec:h264 @ 0x74d8c2c500] [fatal] Decode error rate 1 exceeds maximum 0.666667",
		}, generic + ": Decoding error: Invalid data found when processing input; Decode error rate 1 exceeds maximum 0.666667"},
		{"errors without text", []string{
			"[in#0 @ 0x793ec34000] [error] moov atom not found\r",
			"[in#0 @ 0x793ec34000] [error] ",
			"[error] .",
			"[error] \r",
		}, generic + ": moov atom not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ffmpegErrors ffmpegErrors
			for _, line := range tt.lines {
				ffmpegErrors.add(line)
			}
			assert.Equal(t, tt.want, ffmpegErrors.failureMessage(exitStatus))
		})
	}
}

// Whatever ffmpeg wrote before is not the reason why it ended.
func TestFFmpegErrors_EndedBySignal(t *testing.T) {
	ffmpegErrors := ffmpegErrors{first: "corrupt decoded frame", last: "corrupt decoded frame"}
	for signal, want := range map[string]string{
		"KILL": "Conversion failed: FFmpeg was killed, probably because the server ran out of memory",
		"SEGV": "Conversion failed: FFmpeg crashed (segmentation fault)",
	} {
		err := exec.Command("sh", "-c", "kill -"+signal+" $$").Run()
		assert.Equal(t, want, ffmpegErrors.failureMessage(err))
	}
}

// The other tests know what ffmpeg writes. This one checks it.
func TestProcess_ReportsTheCauseThatFFmpegGives(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "in.mkv")
	out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc=d=1:s=321x241",
		"-pix_fmt", "yuv420p", "-c:v", "ffv1", input).CombinedOutput()
	require.NoError(t, err, string(out))

	status := runJob(t, newTestJob("test", input, filepath.Join(dir, "out.mp4")))

	assert.Equal(t, StateFailed, status.State)
	assert.Contains(t, status.Error, "Conversion failed: Picture width must be an integer multiple")
}
