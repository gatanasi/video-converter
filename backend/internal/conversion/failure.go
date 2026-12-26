package conversion

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
)

// errorLine matches a line of ffmpeg's output that reports an error. It captures the message
// without the component that wrote it, such as "[out#0/mp4 @ 0x5c66]", and without the level, which
// "-v level+warning" adds. x265 writes its own lines and always adds the level.
var errorLine = regexp.MustCompile(`^(?:x265 |\[[^\]]+ @ [^\]]+\] )*\[(?:error|fatal|panic)\]:? *(.+)`)

// absolutePath matches a slash that does not continue a word, or a Windows drive. FFmpeg writes
// other slashes too, such as in "30000/1001".
var absolutePath = regexp.MustCompile(`(^|[^\w.])/\S|[A-Za-z]:\\`)

// numaError is what x265 writes for every thread of its pool where it cannot use NUMA, as in many
// containers. That is harmless, and log-level does not hide it.
const numaError = "unable to set thread affinity for NUMA node mask"

// ffmpegErrors collects what ffmpeg says about a failure. The first error usually is the cause of
// the others. But ffmpeg can continue after some errors, and then the last one says why it ended.
type ffmpegErrors struct{ first, last string }

// add takes a line of ffmpeg's output. Errors that name a file are left out, because the name is a
// path on the server.
func (e *ffmpegErrors) add(line string) {
	match := errorLine.FindStringSubmatch(line)
	if match == nil || absolutePath.MatchString(match[1]) {
		return
	}
	if strings.Contains(match[1], numaError) {
		return
	}
	e.last = strings.TrimRight(match[1], ". ")
	if e.first == "" {
		e.first = e.last
	}
}

// failureMessage tells the user why ffmpeg failed. err says how the process ended.
func (e *ffmpegErrors) failureMessage(err error) string {
	const failed = "Conversion failed"
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			if status.Signal() == syscall.SIGKILL {
				return failed + ": FFmpeg was killed, probably because the server ran out of memory"
			}
			return fmt.Sprintf("%s: FFmpeg crashed (%v)", failed, status.Signal())
		}
	}
	switch e.last {
	case "":
		return failed
	case e.first:
		return failed + ": " + e.first
	default:
		return failed + ": " + e.first + "; " + e.last
	}
}
