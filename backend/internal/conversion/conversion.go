// Package conversion handles video conversion operations
package conversion

import (
	"bufio"
	"context" // Import context package
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	outputPaths  sync.Map        // Output paths of the jobs that are converting now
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
	if err := os.Remove(job.UploadedFilePath); err != nil && !os.IsNotExist(err) {
		log.Printf("WARN [job %s]: Failed to remove input file %s of interrupted job: %v", job.ConversionID, job.UploadedFilePath, err)
	}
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

// claimOutputPath reserves path for one job until release is called. It reports false if a
// file is already there or another running job holds the path. convertVideo needs this
// before it starts: it edits and deletes whatever is at its output path, and ffmpeg exits 0
// when it refuses to overwrite a file.
func (c *VideoConverter) claimOutputPath(path string) (release func(), ok bool) {
	if _, taken := c.outputPaths.LoadOrStore(path, struct{}{}); taken {
		return nil, false
	}
	release = func() { c.outputPaths.Delete(path) }
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		release()
		return nil, false
	}
	return release, true
}

// convertVideo performs the actual video conversion using FFmpeg.
func (c *VideoConverter) convertVideo(job models.ConversionJob) {
	status := job.Status // Use the status pointer from the job
	inputPath := job.UploadedFilePath
	outputPath := job.OutputFilePath
	conversionID := job.ConversionID

	// --- Probe Input ---
	// Duration drives progress; audio codecs decide whether kept audio can be copied.
	// On failure the zero mediaInfo means estimated progress and AAC re-encoding.
	info, probeErr := probeMedia(c.ctx, inputPath)
	if c.ctx.Err() != nil {
		return // The worker discards the job
	}
	if probeErr != nil {
		log.Printf("WARN [job %s]: Could not probe input: %v. Progress estimation will be inaccurate and kept audio will be re-encoded to AAC.", conversionID, probeErr)
	} else {
		log.Printf("Probed input for job %s: duration %.2fs, audio codecs %v", conversionID, info.DurationSeconds, info.AudioCodecs)
		if info.DurationSeconds == 0 {
			log.Printf("WARN [job %s]: ffprobe reported no valid duration. Progress estimation will be inaccurate.", conversionID)
		}
	}
	status.DurationSeconds = info.DurationSeconds
	// Update status in store immediately with duration info
	c.store.SetStatus(conversionID, status)
	// --- End Probe Input ---

	// Ensure output directory exists
	if err := os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
		errMsg := fmt.Sprintf("Failed to ensure output directory exists: %v", err)
		log.Printf("ERROR [job %s]: %s", conversionID, errMsg)
		c.store.UpdateStatusWithError(conversionID, errMsg)
		return
	}

	releaseOutput, ok := c.claimOutputPath(outputPath)
	if !ok {
		errMsg := fmt.Sprintf("Output file %s already exists", filepath.Base(outputPath))
		log.Printf("ERROR [job %s]: %s", conversionID, errMsg)
		c.store.UpdateStatusWithError(conversionID, errMsg)
		if removeErr := os.Remove(inputPath); removeErr != nil && !os.IsNotExist(removeErr) {
			log.Printf("WARN [job %s]: Failed to remove input file %s: %v", conversionID, inputPath, removeErr)
		}
		return
	}
	defer releaseOutput()

	// Determine optimal thread count (can be adjusted)
	threadCount := runtime.NumCPU() - constants.ThreadCountReserve
	if threadCount < constants.MinThreadCount {
		threadCount = constants.MinThreadCount
	}

	// Build FFmpeg arguments
	ffmpegArgs := []string{
		"-n", "-nostdin", // Never overwrite a file or wait for an answer
		"-i", inputPath,
		"-threads", strconv.Itoa(threadCount),
		"-progress", "pipe:1", // Send progress info to stdout
		"-nostats",      // Suppress encoding stats on stderr
		"-v", "warning", // Log level for FFmpeg messages on stderr
	}

	selectedPreset := job.VideoPreset
	selectedCRF := job.VideoCRF
	if selectedPreset == "" || selectedCRF <= 0 {
		defaultQuality := ResolveQualitySetting(models.DefaultQualityName)
		if selectedPreset == "" {
			selectedPreset = defaultQuality.Preset
		}
		if selectedCRF <= 0 {
			selectedCRF = defaultQuality.CRF
		}
	}

	// Add video filters if requested
	if job.ReverseVideo {
		ffmpegArgs = append(ffmpegArgs, "-vf", "reverse")
	}

	// Handle audio options
	if job.RemoveSound {
		ffmpegArgs = append(ffmpegArgs, "-an") // No audio
	} else {
		if job.ReverseVideo {
			// Reverse audio to match video. Filtering forces a re-encode, and the MP4/MOV muxers default to AAC.
			ffmpegArgs = append(ffmpegArgs, "-af", "areverse")
		} else {
			// Default: copy audio if Apple players can decode it, otherwise re-encode to AAC
			ffmpegArgs = append(ffmpegArgs, "-c:a", selectAudioCodec(info.AudioCodecs))
		}
	}

	// Add format-specific arguments (consider making these configurable)
	switch job.TargetFormat {
	case "mov", "mp4":
		ffmpegArgs = append(ffmpegArgs,
			"-tag:v", "hvc1",
			"-c:v", "libx265",
			"-preset", selectedPreset,
			"-crf", strconv.Itoa(selectedCRF),
			"-movflags", "+faststart",
		)
	default:
		errMsg := fmt.Sprintf("Unsupported target format '%s'", job.TargetFormat)
		log.Printf("ERROR [job %s]: %s", conversionID, errMsg)
		c.store.UpdateStatusWithError(conversionID, errMsg)
		return
	}

	ffmpegArgs = append(ffmpegArgs, outputPath)

	log.Printf("Executing FFmpeg for job %s: ffmpeg %s", conversionID, strings.Join(ffmpegArgs, " "))
	cmd := c.command(syscall.SIGTERM, "ffmpeg", ffmpegArgs...)

	// Register command for potential abort
	c.store.RegisterActiveCmd(conversionID, cmd)
	defer c.store.UnregisterActiveCmd(conversionID)

	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		errMsg := fmt.Sprintf("Failed to create stderr pipe: %v", err)
		log.Printf("ERROR [job %s]: %s", conversionID, errMsg)
		c.store.UpdateStatusWithError(conversionID, errMsg)
		return
	}
	stdoutPipe, err := cmd.StdoutPipe() // For progress
	if err != nil {
		errMsg := fmt.Sprintf("Failed to create stdout pipe: %v", err)
		log.Printf("ERROR [job %s]: %s", conversionID, errMsg)
		c.store.UpdateStatusWithError(conversionID, errMsg)
		return
	}

	if err := cmd.Start(); err != nil {
		errMsg := fmt.Sprintf("Failed to start FFmpeg: %v", err)
		log.Printf("ERROR [job %s]: %s", conversionID, errMsg)
		c.store.UpdateStatusWithError(conversionID, errMsg)
		return
	}

	// Read stderr and stdout concurrently
	var wg sync.WaitGroup
	var ffmpegErrOutput strings.Builder
	wg.Add(2)

	// Goroutine to read stderr (FFmpeg logs/errors)
	go func() {
		defer wg.Done()
		scanner := bufio.NewScanner(stderrPipe)
		for scanner.Scan() {
			line := scanner.Text()
			// Log FFmpeg output for debugging
			log.Printf("FFmpeg stderr [%s]: %s", conversionID, line)
			ffmpegErrOutput.WriteString(line + "\n") // Capture for error reporting
		}
	}()

	// Goroutine to read stdout (FFmpeg progress)
	go func() {
		defer wg.Done()
		// Pass the original status pointer, which includes the duration if found.
		// processFFmpegProgress needs a pointer to potentially read DurationSeconds.
		c.processFFmpegProgress(stdoutPipe, conversionID, status)
	}()

	// Wait for FFmpeg command to complete
	err = cmd.Wait()

	// Wait for stderr/stdout reading goroutines to finish
	wg.Wait()

	// Check FFmpeg exit code *after* reading pipes
	if err != nil {
		if c.ctx.Err() != nil {
			// Stop interrupted FFmpeg, so the output is incomplete. The worker discards the job.
			if removeErr := os.Remove(outputPath); removeErr != nil && !os.IsNotExist(removeErr) {
				log.Printf("WARN [job %s]: Failed to remove output file %s of interrupted job: %v", conversionID, outputPath, removeErr)
			}
			return
		}

		// Fetch status *once* after command completion to check for abort/errors
		currentStatus, exists := c.store.GetStatus(conversionID)
		if !exists {
			// This is unexpected if the command ran, log a warning.
			// The job might have been deleted concurrently?
			log.Printf("WARN [job %s]: Status not found after FFmpeg command finished.", conversionID)
			// Attempt cleanup anyway, assuming an error occurred.
			if removeErr := os.Remove(outputPath); removeErr != nil && !os.IsNotExist(removeErr) {
				log.Printf("WARN [job %s]: Failed to remove potentially incomplete output file %s after status missing: %v", conversionID, outputPath, removeErr)
			}
			if removeErr := os.Remove(inputPath); removeErr != nil && !os.IsNotExist(removeErr) {
				log.Printf("WARN [job %s]: Failed to remove input file %s after status missing: %v", conversionID, inputPath, removeErr)
			}
			return // Cannot proceed without status
		}

		// Check if the error is due to the process being killed (aborted)
		isAbortError := currentStatus.Error == "Conversion aborted by user"
		// Check if the FFmpeg error itself indicates a kill signal (less reliable)
		isKilledError := strings.Contains(err.Error(), "signal: killed") || strings.Contains(err.Error(), "exit status -1") // OS-dependent

		if !isAbortError && !isKilledError {
			// Genuine FFmpeg execution error
			errMsg := fmt.Sprintf("FFmpeg execution failed: %v", err)
			log.Printf("ERROR [job %s]: %s\nFFmpeg Output:\n%s", conversionID, errMsg, ffmpegErrOutput.String())
			// Update status only if it wasn't already marked by abort
			if currentStatus.Error == "" { // Avoid overwriting specific abort message
				c.store.UpdateStatusWithError(conversionID, errMsg+": "+ffmpegErrOutput.String())
			}
		} else if !isAbortError {
			// If it was killed but not via our specific abort message, log it.
			// The status might have already been set by the abort handler, or we set a generic one now.
			log.Printf("WARN [job %s]: FFmpeg process killed unexpectedly: %v", conversionID, err)
			if currentStatus.Error == "" { // Avoid overwriting specific abort message
				c.store.UpdateStatusWithError(conversionID, "Conversion process terminated unexpectedly")
			}
		}
		// Cleanup potentially incomplete output file if error occurred (and not aborted cleanly)
		// We check isAbortError based on the status we fetched.
		if !isAbortError {
			if removeErr := os.Remove(outputPath); removeErr != nil && !os.IsNotExist(removeErr) {
				log.Printf("WARN [job %s]: Failed to remove incomplete output file %s: %v", conversionID, outputPath, removeErr)
			}
		}
		// Input file cleanup happens regardless of error type if conversion failed/aborted
		if removeErr := os.Remove(inputPath); removeErr != nil && !os.IsNotExist(removeErr) {
			log.Printf("WARN [job %s]: Failed to remove input file %s after error/abort: %v", conversionID, inputPath, removeErr)
		}
		return
	}

	// Verify output file exists and is not empty
	outputInfo, statErr := os.Stat(outputPath)
	if statErr != nil {
		errMsg := fmt.Sprintf("FFmpeg finished but output file error: %v", statErr)
		log.Printf("ERROR [job %s]: %s", conversionID, errMsg)
		c.store.UpdateStatusWithError(conversionID, errMsg)
		if removeErr := os.Remove(inputPath); removeErr != nil && !os.IsNotExist(removeErr) {
			log.Printf("WARN [job %s]: Failed to remove input file %s after output file error: %v", conversionID, inputPath, removeErr)
		}
		return
	}
	if outputInfo.Size() == 0 {
		errMsg := "FFmpeg finished but output file is empty (0 bytes)"
		log.Printf("ERROR [job %s]: %s", conversionID, errMsg)
		c.store.UpdateStatusWithError(conversionID, errMsg)
		if removeErr := os.Remove(outputPath); removeErr != nil && !os.IsNotExist(removeErr) { // Clean up empty output
			log.Printf("WARN [job %s]: Failed to remove empty output file %s: %v", conversionID, outputPath, removeErr)
		}
		if removeErr := os.Remove(inputPath); removeErr != nil && !os.IsNotExist(removeErr) { // Clean up input
			log.Printf("WARN [job %s]: Failed to remove input file %s after empty output: %v", conversionID, inputPath, removeErr)
		}
		return
	}

	// Attempt to copy metadata using exiftool (optional, log warning on failure)
	log.Printf("Attempting metadata copy for job %s using exiftool...", conversionID)
	// -overwrite_original modifies the output file directly
	// -preserve keeps original file modification time if possible
	// -P preserves filesystem timestamp
	// The video itself is finished here, so if Stop interrupts exiftool the job still succeeds.
	// exiftool removes its temporary file on SIGINT, but not on SIGTERM.
	exifCmd := c.command(syscall.SIGINT, "exiftool", "-tagsFromFile", inputPath, "-preserve", "-overwrite_original", outputPath)
	exifOutput, exifErr := exifCmd.CombinedOutput()
	if exifErr != nil {
		// Log warning, don't fail the conversion
		log.Printf("Warning [job %s]: exiftool failed to copy metadata: %v. Output: %s", conversionID, exifErr, string(exifOutput))
	} else {
		log.Printf("Successfully copied metadata for job %s", conversionID)
	}

	// Mark as complete
	c.store.UpdateStatusOnSuccess(conversionID)
	log.Printf("Conversion successful for job %s: %s -> %s (%s)",
		conversionID, filepath.Base(inputPath), filepath.Base(outputPath), utils.FormatBytesToMB(outputInfo.Size()))

	// Clean up the original downloaded file *after* successful conversion and metadata copy
	err = os.Remove(inputPath)
	if err != nil {
		log.Printf("Warning [job %s]: Failed to remove original downloaded file %s: %v", conversionID, inputPath, err)
	} else {
		log.Printf("Removed original downloaded file for job %s: %s", conversionID, inputPath)
	}
}

// processFFmpegProgress parses FFmpeg progress output from stdout.
// It now uses the duration stored in the status for more accurate calculation.
func (c *VideoConverter) processFFmpegProgress(stdout io.ReadCloser, conversionID string, status *models.ConversionStatus) {
	defer func() {
		if err := stdout.Close(); err != nil {
			log.Printf("WARN [job %s]: Error closing FFmpeg stdout pipe: %v", conversionID, err)
		}
	}()
	scanner := bufio.NewScanner(stdout)
	var lastProgressUpdate time.Time
	// Check duration directly from the passed status pointer
	hasDuration := status != nil && status.DurationSeconds > 0

	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.SplitN(strings.TrimSpace(line), "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		if hasDuration && key == "out_time_us" {
			outTimeUs, err := strconv.ParseFloat(value, 64)
			// Ensure status pointer is not nil before accessing DurationSeconds
			if err == nil && outTimeUs >= 0 && status != nil {
				outTimeSec := outTimeUs / 1_000_000.0
				progress := (outTimeSec / status.DurationSeconds) * 100.0
				// Update progress using the calculated percentage
				c.store.SetProgressPercentage(conversionID, progress)
				lastProgressUpdate = time.Now() // Update timestamp even for accurate progress
			}
		} else if !hasDuration && (key == "out_time_us" || key == "frame") {
			// Fallback: Increment progress periodically if duration is unknown
			if time.Since(lastProgressUpdate) > constants.ProgressUpdateThrottle {
				// Fetch current progress to increment it
				// Handle the 'exists' boolean correctly
				currentStatus, exists := c.store.GetStatus(conversionID)
				if exists {
					newProgress := currentStatus.Progress + constants.ProgressIncrementStep // Simple increment
					c.store.SetProgressPercentage(conversionID, newProgress)
					lastProgressUpdate = time.Now() // Corrected typo: Now() instead of now()
				} else {
					// Log if status is unexpectedly missing during fallback progress update
					log.Printf("WARN [job %s]: Status not found during fallback progress update.", conversionID)
					// Optionally break or return if this indicates a problem
				}
			}
		} else if key == "progress" && value == "end" {
			log.Printf("FFmpeg progress stream ended for job %s", conversionID)
			// Optionally set progress to 99% here if using duration,
			// but UpdateStatusOnSuccess handles the final 100%
			// c.store.SetProgressPercentage(conversionID, 99.0)
			return // Stop processing progress stream
		}
	}

	if err := scanner.Err(); err != nil && err != io.EOF {
		log.Printf("Error reading FFmpeg progress for job %s: %v", conversionID, err)
	}
}
