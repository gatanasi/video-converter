package conversion

import (
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gatanasi/video-converter/internal/constants"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// filesUnder returns the paths of all files in dir, at any depth, relative to dir.
func filesUnder(t *testing.T, dir string) []string {
	t.Helper()
	files := []string{}
	// Errors are entries that a worker removed during the walk.
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			name, err := filepath.Rel(dir, path)
			require.NoError(t, err)
			files = append(files, name)
		}
		return nil
	})
	return files
}

func assertFileContent(t *testing.T, want, path string) {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, want, string(content))
}

func TestPublishFile(t *testing.T) {
	for name, publish := range map[string]func(tempPath, path string) error{
		"by link": publishFile,
		"by move": moveFile, // Used where hard links do not work
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			temp, path := filepath.Join(dir, "temp"), filepath.Join(dir, "out.mp4")
			require.NoError(t, os.WriteFile(temp, []byte("new"), 0o600))

			require.NoError(t, publish(temp, path))
			assertFileContent(t, "new", path)

			require.NoError(t, os.WriteFile(temp+"2", []byte("newer"), 0o600))
			assert.ErrorIs(t, publish(temp+"2", path), fs.ErrExist)
			assertFileContent(t, "new", path)
			assertFileContent(t, "newer", temp+"2")

			// A symlink is in the way too, even if it leads nowhere
			link := filepath.Join(dir, "link.mp4")
			require.NoError(t, os.Symlink("gone.mp4", link))
			assert.ErrorIs(t, publish(temp+"2", link), fs.ErrExist)
			assertFileContent(t, "newer", temp+"2")

			assert.Error(t, publish(filepath.Join(dir, "missing"), filepath.Join(dir, "other.mp4")))
			assert.NoFileExists(t, filepath.Join(dir, "other.mp4"))
		})
	}
}

// The routes for converted files do not wait for the store, so they could offer such a file.
func TestMoveFile_NeverShowsAnUnfinishedFile(t *testing.T) {
	dir := t.TempDir()
	temp, path := filepath.Join(dir, "temp"), filepath.Join(dir, "out.mp4")
	var unfinished atomic.Bool
	done := make(chan struct{})
	var reader sync.WaitGroup
	reader.Go(func() {
		for {
			if info, err := os.Stat(path); err == nil && info.Size() == 0 {
				unfinished.Store(true)
			}
			select {
			case <-done:
				return
			default:
			}
		}
	})

	for range 500 {
		require.NoError(t, os.WriteFile(temp, []byte("video"), 0o600))
		require.NoError(t, moveFile(temp, path))
		require.NoError(t, os.Remove(path))
	}
	close(done)
	reader.Wait()

	assert.False(t, unfinished.Load())
}

func TestPublishFile_MovesWhatItCannotLink(t *testing.T) {
	dir := t.TempDir()
	temp, path := filepath.Join(dir, "temp"), filepath.Join(dir, "out.mp4")
	// Stands for a video on a filesystem without hard links: a directory cannot have any either
	require.NoError(t, os.Mkdir(temp, 0o700))
	require.Error(t, os.Link(temp, path))

	require.NoError(t, publishFile(temp, path))

	assert.DirExists(t, path)
}

func TestRemoveLeftovers(t *testing.T) {
	uploads, converted := t.TempDir(), t.TempDir()
	write := func(path string) {
		t.Helper()
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte("content"), 0o600))
	}
	id := uuid.NewString()
	write(filepath.Join(uploads, InputFileName(id, "clip.mov")))
	write(filepath.Join(uploads, "holiday.mov"))
	write(filepath.Join(uploads, "0123456789-0123456789-0123456789-01234-clip.mov"))
	link := InputFileName(id, "link.mov") // Jobs only create regular files
	require.NoError(t, os.Symlink("holiday.mov", filepath.Join(uploads, link)))
	workDir, err := makeWorkDir(id, filepath.Join(converted, "clip.mp4"))
	require.NoError(t, err)
	write(filepath.Join(workDir, "clip.mp4"))
	write(filepath.Join(workDir, "clip.mp4_exiftool_tmp"))
	write(filepath.Join(converted, "done.mp4"))

	RemoveLeftovers(uploads, converted)

	assert.ElementsMatch(t, []string{
		"holiday.mov",
		"0123456789-0123456789-0123456789-01234-clip.mov",
		link,
	}, filesUnder(t, uploads), "files that no job created must stay")
	assert.Equal(t, []string{"done.mp4"}, filesUnder(t, converted))
	assert.NoDirExists(t, filepath.Join(converted, constants.TempDirName))

	RemoveLeftovers(filepath.Join(uploads, "missing"), filepath.Join(converted, "missing")) // Must not panic
}
