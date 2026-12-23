package conversion

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFailureMessage(t *testing.T) {
	const generic = "Conversion failed"

	shown := []string{
		"Error opening input files: Invalid data found when processing input",
		"[out#0/mp4 @ 0x5c66c27aad80] Error closing file: No space left on device",
		"[vost#0:0/libx265 @ 0x5c66c27aad80] Error while opening encoder",
		"Unsupported frame rate 30000/1001 and/or size",
	}
	for _, line := range shown {
		assert.Equal(t, generic+": "+line, failureMessage(line))
	}

	hidden := []string{
		"",
		"/app/uploads/clip.mov: Invalid data found when processing input",
		"Error opening output file /app/converted/.tmp/clip.mp4.",
		"[out#0/mp4 @ 0x5c66c27aad80] Error opening output /app/converted/clip.mp4: Permission denied",
		"Cannot open '/.hidden/clip.mov'",
		"file:/app/uploads/clip.mov: Input/output error",
		"/vidéos/été.mov: No such file or directory",
		`C:\converter\uploads\clip.mov: Permission denied`,
	}
	for _, line := range hidden {
		assert.Equal(t, generic, failureMessage(line), line)
	}
}
