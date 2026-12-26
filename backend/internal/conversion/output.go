package conversion

import (
	"bytes"

	"github.com/gatanasi/video-converter/internal/constants"
)

// lineWriter receives the output of a process and calls handle for each complete line. A line
// longer than MaxOutputLineLength is cut to that length. It never fails and uses limited memory,
// so the process cannot block on a full pipe, whatever it writes.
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

// flush handles the last line of a process that has ended without finishing the line.
func (w *lineWriter) flush() {
	if len(w.line) > 0 {
		w.handle(string(w.line))
		w.line = w.line[:0]
	}
}
