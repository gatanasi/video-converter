package conversion

import (
	"bytes"

	"github.com/gatanasi/video-converter/internal/constants"
)

// The writers in this file receive the output of a process. They never fail and use limited
// memory, so the process cannot block on a full pipe, whatever it writes.

// tailWriter keeps the last FFmpegErrorTailSize bytes written to it.
type tailWriter struct {
	tail []byte
}

func (w *tailWriter) Write(p []byte) (int, error) {
	w.tail = append(w.tail, p...)
	if excess := len(w.tail) - constants.FFmpegErrorTailSize; excess > 0 {
		w.tail = append(w.tail[:0], w.tail[excess:]...)
	}
	return len(p), nil
}

func (w *tailWriter) String() string {
	return string(bytes.TrimSpace(w.tail))
}

// lineWriter calls handle for each complete line written to it. A line longer than
// MaxOutputLineLength is cut to that length.
type lineWriter struct {
	handle func(line string)
	line   []byte // The start of the current line
}

func (w *lineWriter) Write(p []byte) (int, error) {
	rest := p
	for {
		part, next, ended := bytes.Cut(rest, []byte("\n"))
		w.line = append(w.line, part[:min(len(part), constants.MaxOutputLineLength-len(w.line))]...)
		if !ended {
			return len(p), nil
		}
		w.handle(string(w.line))
		w.line = w.line[:0]
		rest = next
	}
}
