package conversion

import (
	"errors"
	"fmt"
	"math"
	"strconv"
)

// ffmpeg's reverse filters keep all decoded frames until the end of the input, so a small file can
// need more memory than there is. This file finds out how much, before ffmpeg starts. The result
// is an upper limit: a video that is refused although it would just have fitted is annoying, but
// one that is accepted and does not fit can take the whole machine down.

// bytesPerPixel lists the usual pixel formats of videos. The encoder accepts all of them, so
// ffmpeg does not convert the frames to a larger format before it reverses them.
var bytesPerPixel = map[string]float64{
	"gray":        1,
	"yuv420p":     1.5,
	"yuvj420p":    1.5,
	"yuv422p":     2,
	"yuvj422p":    2,
	"yuv444p":     3,
	"yuvj444p":    3,
	"gbrp":        3,
	"yuv420p10le": 3,
	"yuv420p12le": 3,
	"yuv422p10le": 4,
	"yuv422p12le": 4,
	"yuv444p10le": 6,
	"yuv444p12le": 6,
	"gbrp10le":    6,
	"gbrp12le":    6,
}

const (
	// maxBytesPerPixel is for all other pixel formats. The largest ones have 4 values of 32 bits.
	maxBytesPerPixel = 16

	// frameAlignment is what decoders round the width and height of a frame up to a multiple of.
	// Most of them round to less. dav1d needs this much.
	frameAlignment = 128

	// frameOverhead is the memory for a frame in addition to its pixels or samples.
	frameOverhead = 4 * 1024

	// audioOverallocation is how much more memory a decoder takes than its samples need. It is 2
	// for AAC, whose decoder always makes room for the double sample rate of HE-AAC.
	audioOverallocation = 2
)

// reverseRefusal tells the user why a video cannot be reversed within limit bytes of memory. The
// result is empty if it can.
func reverseRefusal(info mediaInfo, withSound bool, limit int64) string {
	need, err := reverseMemory(info, withSound)
	if err != nil {
		return fmt.Sprintf("This video cannot be reversed: %v.", err)
	}
	if need > float64(limit) {
		// Rounded so that the two sizes never look the same
		return fmt.Sprintf("This video is too long to reverse: it would need about %s of memory and the limit is %s.",
			formatMemory(need, math.Ceil), formatMemory(float64(limit), math.Floor))
	}
	return ""
}

// reverseMemory returns how many bytes of memory are enough for all decoded frames of a file whose
// frames were counted. If that is unknown, the error completes the sentence "It cannot be
// reversed: ...". ffmpeg uses one video and one audio stream; this expects the largest ones.
func reverseMemory(info mediaInfo, withSound bool) (float64, error) {
	var video, audio float64
	for _, stream := range info.Streams {
		if stream.Packets == 0 { // Nothing to decode
			continue
		}
		// A packet holds one frame. All numbers are floats, so that none can overflow.
		overhead := float64(stream.Packets) * frameOverhead

		switch stream.Type {
		case "video":
			width, height := max(stream.Width, stream.CodedWidth), max(stream.Height, stream.CodedHeight)
			if width <= 0 || height <= 0 {
				return 0, errors.New("the size of its frames is unknown")
			}
			pixelSize, ok := bytesPerPixel[stream.PixelFormat]
			if !ok {
				pixelSize = maxBytesPerPixel
			}
			frame := align(width) * align(height) * pixelSize
			video = max(video, float64(stream.Packets)*frame+overhead)

		case "audio":
			if !withSound {
				continue
			}
			samples := info.DurationSeconds * float64(stream.SampleRate) * float64(stream.Channels)
			if samples <= 0 {
				return 0, errors.New("the length of its sound is unknown. It may work without the sound")
			}
			sampleSize := 4.0 // At least, because the audio encoder gets 32-bit samples
			switch stream.SampleFormat {
			case "dbl", "dblp", "s64", "s64p":
				sampleSize = 8
			}
			audio = max(audio, samples*sampleSize*audioOverallocation+overhead)
		}
	}
	if video == 0 {
		return 0, errors.New("its frames could not be counted")
	}
	return video + audio, nil
}

// align rounds a width or height up to a multiple of frameAlignment.
func align(size int) float64 {
	return math.Ceil(float64(size)/frameAlignment) * frameAlignment
}

// formatMemory describes a number of bytes in MB or GB, rounded by round.
func formatMemory(bytes float64, round func(float64) float64) string {
	const mb, gb = 1 << 20, 1 << 30
	if bytes < gb {
		return fmt.Sprintf("%.0f MB", round(bytes/mb))
	}
	return strconv.FormatFloat(round(bytes/gb*10)/10, 'f', -1, 64) + " GB"
}
