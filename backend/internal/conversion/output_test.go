package conversion

import (
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/gatanasi/video-converter/internal/constants"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// copyOutput writes output to w in large pieces, then byte by byte to another w.
func copyOutput(t *testing.T, output string, newWriter func() io.Writer, check func(t *testing.T, w io.Writer)) {
	t.Helper()
	for name, reader := range map[string]io.Reader{
		"at once":      strings.NewReader(output),
		"byte by byte": iotest.OneByteReader(strings.NewReader(output)),
	} {
		t.Run(name, func(t *testing.T) {
			w := newWriter()
			written, err := io.Copy(w, reader)
			require.NoError(t, err)
			require.EqualValues(t, len(output), written)
			check(t, w)
		})
	}
}

func TestLineWriter_SplitsLinesOfAnyLength(t *testing.T) {
	long := strings.Repeat("x", 3*constants.MaxOutputLineLength)
	output := "frame=1\n\n" + long + "\nframe=2\nunfinished"

	var lines []string
	copyOutput(t, output, func() io.Writer {
		lines = nil
		return &lineWriter{handle: func(line string) { lines = append(lines, line) }}
	}, func(t *testing.T, w io.Writer) {
		want := []string{"frame=1", "", long[:constants.MaxOutputLineLength], "frame=2"}
		assert.Equal(t, want, lines)

		// The process has ended, so the last line stays as it is
		w.(*lineWriter).flush()
		w.(*lineWriter).flush()
		assert.Equal(t, append(want, "unfinished"), lines)
	})
}
