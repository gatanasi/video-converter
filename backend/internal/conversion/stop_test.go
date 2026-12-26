package conversion

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/gatanasi/video-converter/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// putInPath makes script the program that runs as name until the test ends.
func putInPath(t *testing.T, name, script string) {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// queueTestJob queues a job the way the handlers do: its status is stored first.
func queueTestJob(converter *VideoConverter, id, input, output string) error {
	status := &models.ConversionStatus{Format: "mp4", OutputPath: output}
	converter.store.SetStatus(id, status)
	return converter.QueueJob(models.ConversionJob{
		ConversionID:     id,
		TargetFormat:     "mp4",
		VideoPreset:      "ultrafast",
		VideoCRF:         28,
		UploadedFilePath: input,
		OutputFilePath:   output,
		Status:           status,
	})
}

func requireStopWithin(t *testing.T, converter *VideoConverter, limit time.Duration) {
	t.Helper()
	stopped := make(chan struct{})
	go func() {
		converter.Stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(limit):
		t.Fatalf("Stop did not return within %v", limit)
	}
}

func assertInterrupted(t *testing.T, store *Store, id string) {
	t.Helper()
	status, ok := store.GetStatus(id)
	require.True(t, ok)
	assert.True(t, status.Complete, "job %s never ended", id)
	assert.Contains(t, status.Error, "shutting down", "job %s", id)
}

func TestStop_InterruptsRunningAndQueuedJobs(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	runningInput := makeClip(t, dir, "running.mkv", "")
	queuedInput := makeClip(t, dir, "queued.mkv", "")
	runningOutput := filepath.Join(dir, "running.mp4")

	// The real ffmpeg, reading the clip in an endless loop at normal playback speed.
	ffmpeg, err := exec.LookPath("ffmpeg")
	require.NoError(t, err)
	putInPath(t, "ffmpeg", fmt.Sprintf("exec '%s' -stream_loop -1 -re \"$@\"", ffmpeg))

	store := NewStore()
	converter := NewVideoConverter(1, store)
	converter.Start()
	require.NoError(t, queueTestJob(converter, "running", runningInput, runningOutput))
	require.NoError(t, queueTestJob(converter, "queued", queuedInput, filepath.Join(dir, "queued.mp4")))
	require.Eventually(t, func() bool {
		_, err := os.Stat(runningOutput)
		return err == nil
	}, 10*time.Second, 5*time.Millisecond, "ffmpeg never started")

	requireStopWithin(t, converter, converter.killDelay/2) // So SIGTERM was enough, without SIGKILL

	assertInterrupted(t, store, "running")
	assertInterrupted(t, store, "queued")
	leftovers, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, leftovers)
}

func TestStop_KillsFFmpegThatIgnoresSIGTERM(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "in.mkv"), filepath.Join(dir, "out.mp4")
	require.NoError(t, os.WriteFile(input, []byte("video"), 0o600))
	putInPath(t, "ffprobe", "exit 1")
	putInPath(t, "ffmpeg", `trap '' TERM
for output; do :; done
echo partial > "$output"
exec sleep 60`)

	store := NewStore()
	converter := NewVideoConverter(1, store)
	converter.killDelay = 50 * time.Millisecond
	converter.Start()
	require.NoError(t, queueTestJob(converter, "stubborn", input, output))
	require.Eventually(t, func() bool {
		_, err := os.Stat(output)
		return err == nil
	}, 10*time.Second, 5*time.Millisecond, "ffmpeg never started")

	requireStopWithin(t, converter, 5*time.Second)

	assertInterrupted(t, store, "stubborn")
	assert.NoFileExists(t, output)
	assert.NoFileExists(t, input)
}

// Once ffmpeg is done the video is complete, so stopping while exiftool copies the metadata
// must not throw it away.
func TestStop_KeepsFinishedVideoWhenExiftoolIsInterrupted(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "in.mkv"), filepath.Join(dir, "out.mp4")
	exiftoolStarted := filepath.Join(t.TempDir(), "started")
	require.NoError(t, os.WriteFile(input, []byte("video"), 0o600))
	putInPath(t, "ffprobe", "exit 1")
	putInPath(t, "ffmpeg", `for output; do :; done
echo finished > "$output"`)
	// Like the real exiftool, which cleans up only on SIGINT
	putInPath(t, "exiftool", fmt.Sprintf(`trap '' TERM
trap 'exit 1' INT
touch '%s'
while :; do sleep 0.02; done`, exiftoolStarted))

	store := NewStore()
	converter := NewVideoConverter(1, store)
	converter.Start()
	require.NoError(t, queueTestJob(converter, "finished", input, output))
	require.Eventually(t, func() bool {
		_, err := os.Stat(exiftoolStarted)
		return err == nil
	}, 10*time.Second, 5*time.Millisecond, "exiftool never started")

	requireStopWithin(t, converter, converter.killDelay/2) // So SIGINT was enough, without SIGKILL

	status, ok := store.GetStatus("finished")
	require.True(t, ok)
	assert.True(t, status.Complete)
	assert.Empty(t, status.Error)
	assert.FileExists(t, output)
	assert.NoFileExists(t, input)
}

// Stopping must not touch a file that was already at the job's output path.
func TestStop_KeepsFilesOfOtherJobs(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "in.mkv"), filepath.Join(dir, "out.mp4")
	require.NoError(t, os.WriteFile(input, []byte("video"), 0o600))
	require.NoError(t, os.WriteFile(output, []byte("another job's result"), 0o600))

	store := NewStore()
	converter := NewVideoConverter(1, store)
	require.NoError(t, queueTestJob(converter, "queued", input, output))
	converter.Start()
	requireStopWithin(t, converter, 5*time.Second)

	assert.FileExists(t, output)
}

func TestQueueJob_WhileStopping(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // Without ffmpeg every job fails at once
	dir := t.TempDir()
	store := NewStore()
	converter := NewVideoConverter(2, store)
	converter.Start()

	accepted := make(chan []string)
	started := make(chan struct{})
	go func() {
		var ids []string
		for i := 0; ; i++ {
			id := fmt.Sprintf("job-%d", i)
			err := queueTestJob(converter, id, filepath.Join(dir, id+".mkv"), filepath.Join(dir, id+".mp4"))
			if errors.Is(err, ErrStopped) {
				accepted <- ids
				return
			}
			if err == nil {
				ids = append(ids, id)
			}
			if i == 10 {
				close(started)
			}
		}
	}()
	<-started
	requireStopWithin(t, converter, 5*time.Second)

	for _, id := range <-accepted {
		status, ok := store.GetStatus(id)
		require.True(t, ok)
		assert.True(t, status.Complete, "%s was accepted but never ended", id)
	}
}
