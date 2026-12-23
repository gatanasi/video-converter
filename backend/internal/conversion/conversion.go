// Package conversion handles video conversion operations
package conversion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gatanasi/video-converter/internal/constants"
	"github.com/gatanasi/video-converter/internal/filestore"
	"github.com/gatanasi/video-converter/internal/utils"
)

// VideoConverter runs the workers that process the jobs of a Store.
type VideoConverter struct {
	workersCount       int
	encoderThreads     int   // For each worker
	reverseMemoryLimit int64 // For each worker, in bytes
	store              *Store
	wg                 sync.WaitGroup
	killDelay          time.Duration // How long an interrupted process may take to exit
}

// NewVideoConverter creates a converter without starting its workers. Each worker may use up to
// reverseMemoryLimit bytes for the frames of a video that it reverses.
func NewVideoConverter(workerCount int, reverseMemoryLimit int64, store *Store) *VideoConverter {
	return &VideoConverter{
		workersCount: workerCount,
		// Unlike NumCPU, GOMAXPROCS takes the CPU limit of a container into account
		encoderThreads:     encoderThreads(runtime.GOMAXPROCS(0), workerCount),
		reverseMemoryLimit: reverseMemoryLimit,
		store:              store,
		killDelay:          constants.ProcessKillDelay,
	}
}

// encoderThreads divides the CPUs among the workers, so that all encoders together do not run
// many more threads than there are CPUs.
func encoderThreads(cpus, workers int) int {
	return max(cpus/workers, 1)
}

// Start initializes and starts the conversion workers.
func (c *VideoConverter) Start() {
	c.wg.Add(c.workersCount)
	for i := 0; i < c.workersCount; i++ {
		go c.worker(i + 1)
	}
	log.Printf("Started %d conversion workers with %d encoder threads each", c.workersCount, c.encoderThreads)
}

// Stop refuses new jobs, fails the current ones, and waits until their files are removed.
func (c *VideoConverter) Stop() {
	for _, job := range c.store.stop("Conversion interrupted: the server is shutting down") {
		filestore.Remove(job.InputPath)
	}
	c.wg.Wait() // Wait for all worker goroutines to exit
	log.Println("All conversion workers stopped")
}

// Abort ends a job in whatever state it is. The worker that has the job removes its files. It
// returns ErrNotFound or ErrEnded if there is nothing to abort.
func (c *VideoConverter) Abort(id string) error {
	job, wasQueued, err := c.store.abort(id)
	if err != nil {
		return err
	}
	log.Printf("INFO [job %s]: Aborted by user", id)
	if wasQueued {
		filestore.Remove(job.InputPath)
	}
	return nil
}

// worker processes queued jobs until the store is stopped.
func (c *VideoConverter) worker(id int) {
	defer c.wg.Done()
	log.Printf("Worker %d started", id)
	for {
		ctx, job, ok := c.store.next()
		if !ok {
			break
		}
		log.Printf("Worker %d: Processing job %s (File: %s)", id, job.ID, filepath.Base(job.InputPath))
		c.process(ctx, job)
		log.Printf("Worker %d: Finished job %s", id, job.ID)
	}
	log.Printf("Worker %d stopped", id)
}

// mediaInfo is what process needs to know about an input file.
type mediaInfo struct {
	DurationSeconds float64  // 0 when ffprobe reports no valid duration
	AudioCodecs     []string // Codec name of each audio stream, in stream order
	Streams         []mediaStream
}

// mediaStream is what ffprobe reports about a stream. A value that it does not know is zero.
type mediaStream struct {
	Type    string `json:"codec_type"`
	Codec   string `json:"codec_name"`
	Packets int64  `json:"nb_read_packets,string"` // Zero unless they were counted

	// Only for video. Decoders work with the coded size, which can be larger than what is shown.
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	CodedWidth  int    `json:"coded_width"`
	CodedHeight int    `json:"coded_height"`
	PixelFormat string `json:"pix_fmt"`

	// Only for audio
	SampleFormat string `json:"sample_fmt"`
	SampleRate   int    `json:"sample_rate,string"`
	Channels     int    `json:"channels"`
}

// probeMedia reads the properties of a file with a single ffprobe call. Counting the packets means
// reading the whole file, but it is the only reliable way to know the number of video frames: not
// every file says how many there are or how long it is, and the frame rate may vary.
func probeMedia(ctx context.Context, filePath string, countPackets bool) (mediaInfo, error) {
	timeout := constants.FFprobeTimeout
	args := []string{"-v", "error"} // Only show errors
	if countPackets {
		timeout = constants.FFprobeCountTimeout
		args = append(args, "-count_packets")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// JSON keeps parsing exact: text and CSV output add separators for nested side data
	// (ReplayGain, spatial audio, ...) and list MPEG-TS streams again under "programs".
	args = append(args,
		"-show_entries", "format=duration:stream=codec_type,codec_name,nb_read_packets,"+
			"width,height,coded_width,coded_height,pix_fmt,sample_fmt,sample_rate,channels",
		"-of", "json",
		"-i", filePath, // -i so a path starting with "-" is not parsed as an option
	)
	outputBytes, err := exec.CommandContext(ctx, "ffprobe", args...).Output()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return mediaInfo{}, fmt.Errorf("ffprobe timed out for %s", filepath.Base(filePath))
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return mediaInfo{}, fmt.Errorf("ffprobe failed for %s: %w, stderr: %s", filepath.Base(filePath), err, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return mediaInfo{}, fmt.Errorf("ffprobe failed for %s: %w", filepath.Base(filePath), err)
	}

	var probe struct {
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
		Streams []mediaStream `json:"streams"`
	}
	if err := json.Unmarshal(outputBytes, &probe); err != nil {
		return mediaInfo{}, fmt.Errorf("failed to parse ffprobe output for %s: %w", filepath.Base(filePath), err)
	}

	info := mediaInfo{AudioCodecs: []string{}, Streams: probe.Streams}
	for _, stream := range probe.Streams {
		if stream.Type == "audio" {
			info.AudioCodecs = append(info.AudioCodecs, stream.Codec)
		}
	}
	// Duration is absent or "N/A" for some inputs; leave it 0 so progress falls back to estimation.
	if duration, err := strconv.ParseFloat(probe.Format.Duration, 64); err == nil && duration > 0 {
		info.DurationSeconds = duration
	}
	return info, nil
}

// selectAudioCodec chooses the FFmpeg audio codec for an MP4/MOV output that keeps the
// source sound. Stream copy is used only when every source audio stream is AAC, which
// QuickTime and iOS decode; anything else (Vorbis, Opus, ...) is re-encoded to AAC.
// Unknown or absent source codecs also get "aac", the safe default.
func selectAudioCodec(sourceCodecs []string) string {
	if len(sourceCodecs) == 0 {
		return "aac"
	}
	for _, codec := range sourceCodecs {
		if codec != "aac" {
			return "aac"
		}
	}
	return "copy"
}

// command prepares a process that gets stopSignal when ctx is cancelled, and is killed if it
// has not exited after killDelay.
func (c *VideoConverter) command(ctx context.Context, stopSignal os.Signal, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Cancel = func() error {
		if err := cmd.Process.Signal(stopSignal); err != nil {
			return cmd.Process.Kill() // Windows has no other signals
		}
		return nil
	}
	cmd.WaitDelay = c.killDelay
	return cmd
}

// process takes a job from the queue to a terminal state. ctx is cancelled when the job is
// aborted or the converter stops. The store has then already ended the job, except when Stop
// comes after the video is complete. Nothing of the job is left on disk when process returns,
// except the published video.
func (c *VideoConverter) process(ctx context.Context, job Job) {
	defer filestore.Remove(job.InputPath)

	if job.Download != nil {
		if err := job.Download(ctx, job.InputPath); err != nil {
			log.Printf("WARN [job %s]: Download ended early: %v", job.ID, err)
			c.fail(job, "Failed to download file from Google Drive")
			return
		}
		if !c.store.advance(job.ID, StateDownloading, StateRunning) {
			return
		}
	}

	// Duration drives progress; audio codecs decide whether kept audio can be copied.
	// On failure the zero mediaInfo means estimated progress, AAC re-encoding and no reversing.
	info, err := probeMedia(ctx, job.InputPath, job.ReverseVideo)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		log.Printf("WARN [job %s]: Could not probe input: %v. Progress estimation will be inaccurate and kept audio will be re-encoded to AAC.", job.ID, err)
	} else {
		log.Printf("Probed input for job %s: duration %.2fs, audio codecs %v", job.ID, info.DurationSeconds, info.AudioCodecs)
		if info.DurationSeconds == 0 {
			log.Printf("WARN [job %s]: ffprobe reported no valid duration. Progress estimation will be inaccurate.", job.ID)
		}
	}
	if job.ReverseVideo {
		if refusal := reverseRefusal(info, !job.RemoveSound, c.reverseMemoryLimit); refusal != "" {
			c.fail(job, refusal)
			return
		}
	}

	workDir, err := makeWorkDir(job.ID, job.OutputPath)
	if err != nil {
		log.Printf("ERROR [job %s]: %v", job.ID, err)
		c.fail(job, "Failed to create the output directory")
		return
	}
	defer func() {
		if err := os.RemoveAll(workDir); err != nil {
			log.Printf("WARN [job %s]: Failed to remove %s: %v", job.ID, workDir, err)
		}
	}()

	// publishFile guarantees that no file is replaced. This only avoids converting for nothing.
	alreadyExists := fmt.Sprintf("Output file %s already exists", filepath.Base(job.OutputPath))
	if _, err := os.Lstat(job.OutputPath); err == nil {
		c.fail(job, alreadyExists)
		return
	}

	tempPath := filepath.Join(workDir, filepath.Base(job.OutputPath))
	if !c.runFFmpeg(ctx, job, info, tempPath) {
		return
	}
	output, err := os.Stat(tempPath)
	if err != nil {
		log.Printf("ERROR [job %s]: %v", job.ID, err)
		c.fail(job, "FFmpeg finished without an output file")
		return
	}
	if output.Size() == 0 {
		c.fail(job, "FFmpeg finished but output file is empty (0 bytes)")
		return
	}

	if !c.store.advance(job.ID, StateRunning, StateFinalizing) {
		return
	}
	c.copyMetadata(ctx, job, tempPath)

	err = c.store.finish(job.ID, func() error { return publishFile(tempPath, job.OutputPath) })
	switch {
	case err == nil:
		log.Printf("Conversion successful for job %s: %s -> %s (%s)", job.ID,
			filepath.Base(job.InputPath), filepath.Base(job.OutputPath), utils.FormatBytesToMB(output.Size()))
	case errors.Is(err, ErrEnded): // Aborted while finalizing
	case errors.Is(err, fs.ErrExist):
		c.fail(job, alreadyExists)
	default:
		log.Printf("ERROR [job %s]: %v", job.ID, err)
		c.fail(job, "Failed to save the converted video")
	}
}

// fail ends a job with an error message for the user. If the job has already ended, that is why
// something failed, and fail does nothing.
func (c *VideoConverter) fail(job Job, message string) {
	if c.store.fail(job.ID, message) {
		log.Printf("ERROR [job %s]: %s", job.ID, message)
	}
}

// runFFmpeg converts the input of a job to outputPath. If it returns false, the job has ended.
func (c *VideoConverter) runFFmpeg(ctx context.Context, job Job, info mediaInfo, outputPath string) bool {
	const cannotStart = "Failed to start FFmpeg"
	args, err := ffmpegArgs(job, info, c.encoderThreads, outputPath)
	if err != nil {
		log.Printf("ERROR [job %s]: %v", job.ID, err)
		c.fail(job, cannotStart)
		return false
	}
	log.Printf("Executing FFmpeg for job %s: ffmpeg %s", job.ID, strings.Join(args, " "))
	cmd := c.command(ctx, syscall.SIGTERM, "ffmpeg", args...)

	// With plain writers instead of pipes, Wait returns only after everything is read.
	var lastLine string
	cmd.Stdout = &lineWriter{handle: c.progressHandler(job.ID, info.DurationSeconds)}
	cmd.Stderr = &lineWriter{handle: func(line string) {
		log.Printf("FFmpeg stderr [%s]: %s", job.ID, line)
		if line = strings.TrimSpace(line); line != "" {
			lastLine = line
		}
	}}

	if err := cmd.Start(); err != nil {
		log.Printf("ERROR [job %s]: %v", job.ID, err)
		c.fail(job, cannotStart)
		return false
	}
	if err := cmd.Wait(); err != nil {
		log.Printf("WARN [job %s]: FFmpeg ended early: %v", job.ID, err)
		c.fail(job, failureMessage(lastLine))
		return false
	}
	return true
}

// absolutePath matches a slash that does not continue a word, or a Windows drive. FFmpeg writes
// other slashes too, such as in "[out#0/mp4 @ 0x5c66]" and "30000/1001".
var absolutePath = regexp.MustCompile(`(^|[^\w.])/\S|[A-Za-z]:\\`)

// failureMessage tells the user that ffmpeg failed. The last line that ffmpeg wrote usually says
// why, but it is left out if it names a file, because that is a path on the server.
func failureMessage(lastLine string) string {
	if lastLine == "" || absolutePath.MatchString(lastLine) {
		return "Conversion failed"
	}
	return "Conversion failed: " + lastLine
}

// ffmpegArgs returns the arguments that convert the input of a job to outputPath.
func ffmpegArgs(job Job, info mediaInfo, encoderThreads int, outputPath string) ([]string, error) {
	if _, ok := MediaType(job.TargetFormat); !ok {
		return nil, fmt.Errorf("unsupported target format %q", job.TargetFormat)
	}

	x265Params := []string{
		"log-level=error", // x265 ignores -v, and its summary would hide an error
		// Without this, x265 starts a thread for every CPU. ffmpeg's -threads does not change that:
		// it is the number of frames to encode at once, which x265 derives from its pool by itself.
		fmt.Sprintf("pools=%d", encoderThreads),
	}

	args := []string{
		"-n", "-nostdin", // Never overwrite a file or wait for an answer
		"-i", job.InputPath,
		"-progress", "pipe:1", // Send progress info to stdout
		"-nostats",      // Suppress encoding stats on stderr
		"-v", "warning", // Log level for FFmpeg messages on stderr
	}

	// Add video filters if requested
	if job.ReverseVideo {
		args = append(args, "-vf", "reverse")
	}

	switch {
	case job.RemoveSound:
		args = append(args, "-an") // No audio
	case job.ReverseVideo:
		// Reverse audio to match video. Filtering forces a re-encode, and the MP4/MOV muxers default to AAC.
		args = append(args, "-af", "areverse")
	default:
		// Copy audio if Apple players can decode it, otherwise re-encode to AAC
		args = append(args, "-c:a", selectAudioCodec(info.AudioCodecs))
	}

	return append(args, // The same for all target formats
		"-tag:v", "hvc1",
		"-c:v", "libx265",
		"-x265-params", strings.Join(x265Params, ":"),
		"-preset", job.Quality.Preset,
		"-crf", strconv.Itoa(job.Quality.CRF),
		"-movflags", "+faststart",
		outputPath,
	), nil
}

// copyMetadata copies the metadata of a job's input to the converted video at path. The video
// is usable without it, so a failure is only logged.
func (c *VideoConverter) copyMetadata(ctx context.Context, job Job, path string) {
	log.Printf("Attempting metadata copy for job %s using exiftool...", job.ID)
	// -overwrite_original modifies the output file directly
	// -preserve keeps the filesystem timestamp
	// exiftool removes its temporary file on SIGINT, but not on SIGTERM.
	cmd := c.command(ctx, syscall.SIGINT, "exiftool", "-tagsFromFile", job.InputPath, "-preserve", "-overwrite_original", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		log.Printf("WARN [job %s]: exiftool failed to copy metadata: %v. Output: %s", job.ID, err, out)
		return
	}
	log.Printf("Successfully copied metadata for job %s", job.ID)
}

// progressHandler returns a function that reads the lines of ffmpeg's "-progress" output and
// updates the progress of a job. Without a duration, the progress only shows that ffmpeg is
// still working.
func (c *VideoConverter) progressHandler(id string, durationSeconds float64) func(line string) {
	var estimate float64
	var lastEstimate time.Time

	return func(line string) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		if key != "out_time_us" {
			return
		}

		if durationSeconds > 0 {
			// ffmpeg writes "N/A" until it has encoded the first frame
			if outTimeUs, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil && outTimeUs >= 0 {
				c.store.setProgress(id, outTimeUs/1_000_000/durationSeconds*100)
			}
		} else if time.Since(lastEstimate) > constants.ProgressUpdateThrottle {
			estimate += constants.ProgressIncrementStep
			lastEstimate = time.Now()
			c.store.setProgress(id, estimate)
		}
	}
}
