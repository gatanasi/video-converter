package filestore

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/gatanasi/video-converter/internal/constants"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnsureDirectoryExists(t *testing.T) {
	t.Run("creates directory", func(t *testing.T) {
		baseDir := t.TempDir()
		target := filepath.Join(baseDir, "nested")

		err := EnsureDirectoryExists(target)
		require.NoError(t, err)

		info, statErr := os.Stat(target)
		require.NoError(t, statErr)
		assert.True(t, info.IsDir())
	})

	t.Run("creates nested directories", func(t *testing.T) {
		baseDir := t.TempDir()
		target := filepath.Join(baseDir, "parent", "child", "grandchild")

		err := EnsureDirectoryExists(target)
		require.NoError(t, err)

		info, statErr := os.Stat(target)
		require.NoError(t, statErr)
		assert.True(t, info.IsDir())
	})

	t.Run("returns error on empty path", func(t *testing.T) {
		err := EnsureDirectoryExists("")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "empty directory path")
	})

	t.Run("idempotent for existing directory", func(t *testing.T) {
		baseDir := t.TempDir()
		target := filepath.Join(baseDir, "existing")

		require.NoError(t, EnsureDirectoryExists(target))
		require.NoError(t, EnsureDirectoryExists(target))
	})
}

func TestSanitizeFilename(t *testing.T) {
	t.Run("normalizes common cases", func(t *testing.T) {
		cases := map[string]string{
			"video.mp4":           "video.mp4",
			"my video file.mov":   "my_video_file.mov",
			"file@#$%^&*().mp4":   "file_.mp4",
			"/path/to/file.mp4":   "file.mp4",
			"..\\weird\\path.mp4": "weird_path.mp4",
		}

		for input, expected := range cases {
			input, expected := input, expected
			t.Run(input, func(t *testing.T) {
				t.Parallel()
				assert.Equal(t, expected, SanitizeFilename(input))
			})
		}
	})

	t.Run("falls back for empty or invalid names", func(t *testing.T) {
		cases := []string{"", "...", "@#$%^&*()"}
		for _, input := range cases {
			input := input
			t.Run("fallback_"+input, func(t *testing.T) {
				t.Parallel()
				sanitized := SanitizeFilename(input)
				assert.NotEmpty(t, sanitized)
				assert.Contains(t, sanitized, "sanitized_fallback")
			})
		}
	})

	t.Run("enforces maximum length", func(t *testing.T) {
		var builder string
		for i := 0; i < 200; i++ {
			builder += "a"
		}
		builder += ".mp4"

		sanitized := SanitizeFilename(builder)
		assert.LessOrEqual(t, len(sanitized), 100)
		assert.Greater(t, len(sanitized), 0)
	})

	// The routes for converted files refuse every name with two dots in a row.
	t.Run("leaves no dots in a row", func(t *testing.T) {
		tooLong := strings.Repeat("a", constants.MaxFilenameLength-len(".")-len(".mov"))
		cases := map[string]string{
			"my..clip.mov":        "my.clip.mov",
			"wait.....what..mov":  "wait.what.mov",
			"a.. ..b.mov":         "a._.b.mov",
			tooLong + ".bc.mov":   tooLong + ".mov", // It is shortened right after the first dot
			tooLong + "...bc.mov": tooLong + ".mov",
		}
		for input, expected := range cases {
			assert.Equal(t, expected, SanitizeFilename(input))
		}
	})

	t.Run("handles extension longer than max length", func(t *testing.T) {
		t.Parallel()
		longExt := "." + strings.Repeat("b", constants.MaxFilenameLength)
		input := "short" + longExt

		assert.NotPanics(t, func() {
			sanitized := SanitizeFilename(input)
			assert.LessOrEqual(t, len(sanitized), constants.MaxFilenameLength)
		})
	})
}

func TestSave(t *testing.T) {
	const content = "0123456789"

	t.Run("up to the maximum size", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "video")
		size, err := Save(path, strings.NewReader(content), int64(len(content)))
		require.NoError(t, err)
		assert.EqualValues(t, len(content), size)
		saved, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, content, string(saved))
	})

	t.Run("too large", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "video")
		source := strings.NewReader(content + "more")
		_, err := Save(path, source, int64(len(content)))
		assert.ErrorIs(t, err, ErrTooLarge)
		assert.NoFileExists(t, path)
		assert.Equal(t, len("ore"), source.Len(), "it should stop as soon as it knows")
	})

	t.Run("source fails", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "video")
		failure := errors.New("connection lost")
		_, err := Save(path, io.MultiReader(strings.NewReader(content), iotest.ErrReader(failure)), 100)
		assert.ErrorIs(t, err, failure)
		assert.NoFileExists(t, path)
	})

	t.Run("name is taken", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "video")
		require.NoError(t, os.WriteFile(path, []byte("another file"), 0o600))
		_, err := Save(path, strings.NewReader(content), 100)
		assert.ErrorIs(t, err, fs.ErrExist)
		saved, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "another file", string(saved))
	})
}

func TestCleanupOldFiles(t *testing.T) {
	t.Run("removes files older than max age", func(t *testing.T) {
		dir := t.TempDir()
		oldFile := filepath.Join(dir, "old.txt")
		recentFile := filepath.Join(dir, "recent.txt")

		require.NoError(t, os.WriteFile(oldFile, []byte("old"), 0o644))
		oldTimestamp := time.Now().Add(-25 * time.Hour)
		require.NoError(t, os.Chtimes(oldFile, oldTimestamp, oldTimestamp))

		require.NoError(t, os.WriteFile(recentFile, []byte("recent"), 0o644))

		removed := CleanupOldFiles(dir, 24*time.Hour)
		assert.Equal(t, 1, removed)

		_, err := os.Stat(oldFile)
		assert.True(t, os.IsNotExist(err))

		_, err = os.Stat(recentFile)
		assert.NoError(t, err)
	})

	t.Run("returns zero for empty directory", func(t *testing.T) {
		dir := t.TempDir()
		removed := CleanupOldFiles(dir, 24*time.Hour)
		assert.Equal(t, 0, removed)
	})
}
