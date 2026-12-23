// Package conversion handles video conversion operations
package conversion

import (
	"context" // Import context package
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gatanasi/video-converter/internal/constants"
	"github.com/gatanasi/video-converter/internal/models"
	"github.com/gatanasi/video-converter/internal/utils"
)

// ErrStopped is returned by QueueJob once Stop has been called.
var ErrStopped = errors.New("the conversion workers are stopped")

// VideoConverter manages the conversion worker pool and queue.
type VideoConverter struct {
	workersCount int
	queue        chan models.ConversionJob
	queueMutex   sync.Mutex // Keeps QueueJob from sending while Stop closes the queue
	wg           sync.WaitGroup
	store        *Store
	ctx          context.Context // Cancelled by Stop
	cancel       context.CancelFunc
	killDelay    time.Duration // How long an interrupted process may take to exit
}

// NewVideoConverter creates a new VideoConverter.
func NewVideoConverter(workerCount int, store *Store) *VideoConverter {
	ctx, cancel := context.WithCancel(context.Background())
	return &VideoConverter{
		workersCount: workerCount,
		queue:        make(chan models.ConversionJob, workerCount*2),
		store:        store,
		ctx:          ctx,
		cancel:       cancel,
		killDelay:    constants.ProcessKillDelay,
	}
}

// Start initializes and starts the conversion workers.
func (c *VideoConverter) Start() {
	c.wg.Add(c.workersCount)
	for i := 0; i < c.workersCount; i++ {
		go c.worker(i + 1)
	}
	log.Printf("Started %d conversion workers", c.workersCount)
}

// Context returns a context that Stop cancels, for work that prepares a job.
func (c *VideoConverter) Context() context.Context {
	return c.ctx
}

// Stop refuses new jobs, interrupts the running ones, fails the queued ones, and waits until
// their files are removed. It must be called only once.
func (c *VideoConverter) Stop() {
	c.queueMutex.Lock()
	c.cancel()
	close(c.queue)
	c.queueMutex.Unlock()

	c.wg.Wait() // Wait for all worker goroutines to exit
	log.Println("All conversion workers stopped")
}

// worker processes jobs from the queue until the queue is closed and empty.
func (c *VideoConverter) worker(id int) {
	defer c.wg.Done()
	log.Printf("Worker %d started", id)
	for job := range c.queue {
		if c.ctx.Err() == nil {
			log.Printf("Worker %d: Processing job %s (File: %s)", id, job.ConversionID, filepath.Base(job.UploadedFilePath))
			c.convertVideo(job)
			log.Printf("Worker %d: Finished job %s", id, job.ConversionID)
		}
		if c.ctx.Err() != nil {
			c.discardJob(job)
		}
	}
	log.Printf("Worker %d stopped", id)
}

// discardJob fails a job that Stop interrupted or that never started, and removes its input.
// It changes nothing for a job that had already finished.
func (c *VideoConverter) discardJob(job models.ConversionJob) {
	c.store.UpdateStatusWithError(job.ConversionID, "Conversion interrupted: the server is shutting down")
	removeFile(job.UploadedFilePath)
}

// QueueJob adds a job to the conversion queue. Returns an error if the queue is full, or
// ErrStopped after Stop.
func (c *VideoConverter) QueueJob(job models.ConversionJob) error {
	c.queueMutex.Lock()
	defer c.queueMutex.Unlock()
	if c.ctx.Err() != nil {
		return ErrStopped
	}

	select {
	case c.queue <- job:
		log.Printf("Job %s queued (File: %s)", job.ConversionID, filepath.Base(job.UploadedFilePath))
		return nil
	default:
		// Non-blocking check if queue is full
		err := fmt.Errorf("conversion queue is full, cannot accept job %s", job.ConversionID)
		log.Printf("ERROR: Failed to queue job %s: %v", job.ConversionID, err)
		return err
	}
}

// mediaInfo is what convertVideo needs to know about an input file.
type mediaInfo struct {
	DurationSeconds float64  // 0 when ffprobe reports no valid duration
	AudioCodecs     []string // Codec name of each audio stream, in stream order
}

// probeMedia reads the duration and audio stream codecs of a file with a single ffprobe call.
func probeMedia(ctx context.Context, filePath string) (mediaInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, constants.FFprobeTimeout)
	defer cancel()

	// JSON keeps parsing exact: text and CSV output add separators for nested side data
	// (ReplayGain, spatial audio, ...) and list MPEG-TS streams again under "programs".
	outputBytes, err := exec.CommandContext(ctx, "ffprobe",
		"-v", "error", // Only show errors
		"-select_streams", "a", // Limits the stream entries to audio; format entries are unaffected
		"-show_entries", "format=duration:stream=codec_name",
		"-of", "json",
		"-i", filePath, // -i so a path starting with "-" is not parsed as an option
	).Output()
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
		Streams []struct {
			CodecName string `json:"codec_name"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(outputBytes, &probe); err != nil {
		return mediaInfo{}, fmt.Errorf("failed to parse ffprobe output for %s: %w", filepath.Base(filePath), err)
	}

	info := mediaInfo{AudioCodecs: make([]string, 0, len(probe.Streams))}
	for _, stream := range probe.Streams {
		info.AudioCodecs = append(info.AudioCodecs, stream.CodecName)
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

// command prepares a process that gets stopSignal when Stop is called, and is killed if it
// has not exited after killDelay.
func (c *VideoConverter) command(stopSignal os.Signal, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(c.ctx, name, args...)
	cmd.Cancel = func() error { return cmd.Process.Signal(stopSignal) }
	cmd.WaitDelay = c.killDelay
	return cmd
}

// convertVideo converts the input of a job and publishes the result. Nothing of the job is
// left on disk when it returns, except the published video.
func (c *VideoConverter) convertVideo(job models.ConversionJob) {
	defer removeFile(job.UploadedFilePath)

	// Duration drives progress; audio codecs decide whether kept audio can be copied.
	// On failure the zero mediaInfo means estimated progress and AAC re-encoding.
	info, err := probeMedia(c.ctx, job.UploadedFilePath)
	if c.ctx.Err() != nil {
		return // The worker discards the job
	}
	if err != nil {
		log.Printf("WARN [job %s]: Could not probe input: %v. Progress estimation will be inaccurate and kept audio will be re-encoded to AAC.", job.ConversionID, err)
	} else {
		log.Printf("Probed input for job %s: duration %.2fs, audio codecs %v", job.ConversionID, info.DurationSeconds, info.AudioCodecs)
		if info.DurationSeconds == 0 {
			log.Printf("WARN [job %s]: ffprobe reported no valid duration. Progress estimation will be inaccurate.", job.ConversionID)
		}
	}

	workDir, err := makeWorkDir(job.ConversionID, job.OutputFilePath)
	if err != nil {
		log.Printf("ERROR [job %s]: %v", job.ConversionID, err)
		c.fail(job, "Failed to create the output directory")
		return
	}
	defer func() {
		if err := os.RemoveAll(workDir); err != nil {
			log.Printf("WARN [job %s]: Failed to remove %s: %v", job.ConversionID, workDir, err)
		}
	}()

	// publishFile guarantees that no file is replaced. This only avoids converting for nothing.
	alreadyExists := fmt.Sprintf("Output file %s already exists", filepath.Base(job.OutputFilePath))
	if _, err := os.Lstat(job.OutputFilePath); err == nil {
		c.fail(job, alreadyExists)
		return
	}

	tempPath := filepath.Join(workDir, filepath.Base(job.OutputFilePath))
	if !c.runFFmpeg(job, info, tempPath) {
		return
	}
	output, err := os.Stat(tempPath)
	if err != nil {
		log.Printf("ERROR [job %s]: %v", job.ConversionID, err)
		c.fail(job, "FFmpeg finished without an output file")
		return
	}
	if output.Size() == 0 {
		c.fail(job, "FFmpeg finished but output file is empty (0 bytes)")
		return
	}

	// The video itself is finished here, so if Stop interrupts exiftool the job still succeeds.
	c.copyMetadata(job, tempPath)

	if err := publishFile(tempPath, job.OutputFilePath); err != nil {
		log.Printf("ERROR [job %s]: %v", job.ConversionID, err)
		if errors.Is(err, fs.ErrExist) {
			c.fail(job, alreadyExists)
		} else {
			c.fail(job, "Failed to save the converted video")
		}
		return
	}
	c.store.UpdateStatusOnSuccess(job.ConversionID)
	log.Printf("Conversion successful for job %s: %s -> %s (%s)", job.ConversionID,
		filepath.Base(job.UploadedFilePath), filepath.Base(job.OutputFilePath), utils.FormatBytesToMB(output.Size()))
}

// fail ends a job with an error message for the user.
func (c *VideoConverter) fail(job models.ConversionJob, message string) {
	log.Printf("ERROR [job %s]: %s", job.ConversionID, message)
	c.store.UpdateStatusWithError(job.ConversionID, message)
}

// runFFmpeg converts the input of a job to outputPath. If it returns false, the conversion was
// interrupted or the job has failed.
func (c *VideoConverter) runFFmpeg(job models.ConversionJob, info mediaInfo, outputPath string) bool {
	args, err := ffmpegArgs(job, info, outputPath)
	if err != nil {
		c.fail(job, fmt.Sprintf("Failed to start FFmpeg: %v", err))
		return false
	}
	log.Printf("Executing FFmpeg for job %s: ffmpeg %s", job.ConversionID, strings.Join(args, " "))
	cmd := c.command(syscall.SIGTERM, "ffmpeg", args...)

	// With plain writers instead of pipes, Wait returns only after everything is read.
	var errorTail tailWriter
	cmd.Stdout = &lineWriter{handle: c.progressHandler(job.ConversionID, info.DurationSeconds)}
	cmd.Stderr = io.MultiWriter(&errorTail, &lineWriter{handle: func(line string) {
		log.Printf("FFmpeg stderr [%s]: %s", job.ConversionID, line)
	}})

	// Register command for potential abort
	c.store.RegisterActiveCmd(job.ConversionID, cmd)
	defer c.store.UnregisterActiveCmd(job.ConversionID)

	if err := cmd.Start(); err != nil {
		c.fail(job, fmt.Sprintf("Failed to start FFmpeg: %v", err))
		return false
	}
	if err := cmd.Wait(); err != nil {
		if c.ctx.Err() == nil {
			c.fail(job, fmt.Sprintf("FFmpeg execution failed: %v: %s", err, errorTail.String()))
		}
		return false
	}
	return true
}

// ffmpegArgs returns the arguments that convert the input of a job to outputPath.
func ffmpegArgs(job models.ConversionJob, info mediaInfo, outputPath string) ([]string, error) {
	// Determine optimal thread count (can be adjusted)
	threadCount := max(runtime.NumCPU()-constants.ThreadCountReserve, constants.MinThreadCount)

	args := []string{
		"-n", "-nostdin", // Never overwrite a file or wait for an answer
		"-i", job.UploadedFilePath,
		"-threads", strconv.Itoa(threadCount),
		"-progress", "pipe:1", // Send progress info to stdout
		"-nostats",      // Suppress encoding stats on stderr
		"-v", "warning", // Log level for FFmpeg messages on stderr
	}

	defaultQuality := ResolveQualitySetting(models.DefaultQualityName)
	preset := job.VideoPreset
	if preset == "" {
		preset = defaultQuality.Preset
	}
	crf := job.VideoCRF
	if crf <= 0 {
		crf = defaultQuality.CRF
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

	// Add format-specific arguments (consider making these configurable)
	switch job.TargetFormat {
	case "mov", "mp4":
		args = append(args,
			"-tag:v", "hvc1",
			"-c:v", "libx265",
			"-preset", preset,
			"-crf", strconv.Itoa(crf),
			"-movflags", "+faststart",
		)
	default:
		return nil, fmt.Errorf("unsupported target format %q", job.TargetFormat)
	}

	return append(args, outputPath), nil
}

// copyMetadata copies the metadata of a job's input to the converted video at path. The video
// is usable without it, so a failure is only logged.
func (c *VideoConverter) copyMetadata(job models.ConversionJob, path string) {
	log.Printf("Attempting metadata copy for job %s using exiftool...", job.ConversionID)
	// -overwrite_original modifies the output file directly
	// -preserve keeps the filesystem timestamp
	// exiftool removes its temporary file on SIGINT, but not on SIGTERM.
	cmd := c.command(syscall.SIGINT, "exiftool", "-tagsFromFile", job.UploadedFilePath, "-preserve", "-overwrite_original", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		log.Printf("WARN [job %s]: exiftool failed to copy metadata: %v. Output: %s", job.ConversionID, err, out)
		return
	}
	log.Printf("Successfully copied metadata for job %s", job.ConversionID)
}

// progressHandler returns a function that reads the lines of ffmpeg's "-progress" output and
// updates the progress of a job. Without a duration, the progress only shows that ffmpeg is
// still working.
func (c *VideoConverter) progressHandler(conversionID string, durationSeconds float64) func(line string) {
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
				c.store.SetProgressPercentage(conversionID, outTimeUs/1_000_000/durationSeconds*100)
			}
		} else if time.Since(lastEstimate) > constants.ProgressUpdateThrottle {
			estimate += constants.ProgressIncrementStep
			lastEstimate = time.Now()
			c.store.SetProgressPercentage(conversionID, estimate)
		}
	}
}
