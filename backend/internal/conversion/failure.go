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
// "-v +level+warning" adds. x265 writes its own lines and always adds the level.
var errorLine = regexp.MustCompile(`^(?:x265 |\[[^\]]+ @ [^\]]+\] )*\[(?:error|fatal|panic)\]:? *(.+)`)

// survivedError matches errors after which ffmpeg continues, so they do not say why it failed. Video
// decoders report damage this way and go on with the next picture. If too much is damaged, ffmpeg
// says so itself, for example "Decode error rate 1 exceeds maximum 0.666667".
//
// Nothing marks a line as written by a decoder, so this names the usual ones. AAC is missing because
// the encoder has the same name.
//
// x265 writes the NUMA error for every thread of its pool where it cannot use NUMA, as in many
// containers. That is harmless, and log-level does not hide it.
var survivedError = regexp.MustCompile(`^\[(?:h264|hevc|libdav1d|mpeg2video|mpeg4|prores|vp8|vp9) @ ` +
	`|^x265 \[error\]: unable to set thread affinity for NUMA node mask`)

// absolutePath matches a slash that does not continue a word, or a Windows drive. FFmpeg writes
// other slashes too, such as in "30000/1001".
var absolutePath = regexp.MustCompile(`(^|[^\w.])/\S|[A-Za-z]:\\`)

// ffmpegErrors collects what ffmpeg says about a failure. The first error usually is the cause of
// the others. But ffmpeg can continue after some errors, and then the last one says why it ended.
// It is only a hint and can still name an error that ffmpeg survived. The server log has every line.
type ffmpegErrors struct{ first, last string }

// add takes a line of ffmpeg's output. Errors that name a file are left out, because the name is a
// path on the server.
func (e *ffmpegErrors) add(line string) {
	match := errorLine.FindStringSubmatch(line)
	if match == nil || survivedError.MatchString(line) || absolutePath.MatchString(match[1]) {
		return
	}
	message := strings.TrimRight(match[1], ". \r")
	if message == "" {
		return
	}
	e.last = message
	if e.first == "" {
		e.first = message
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
