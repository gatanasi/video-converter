package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gatanasi/video-converter/internal/constants"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Everything that builds or hides paths relies on this.
func TestNew_DirectoriesAreAbsolute(t *testing.T) {
	workingDir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Chdir(workingDir)
	t.Setenv("GOOGLE_DRIVE_API_KEY", "test-api-key")
	for _, key := range []string{"UPLOADS_DIR", "CONVERTED_DIR"} {
		t.Setenv(key, "") // Restores the variable after the test
		require.NoError(t, os.Unsetenv(key))
	}

	config := New()
	assert.Equal(t, filepath.Join(workingDir, constants.DefaultUploadsDir), config.UploadsDir)
	assert.Equal(t, filepath.Join(workingDir, constants.DefaultConvertedDir), config.ConvertedDir)

	elsewhere := t.TempDir()
	t.Setenv("UPLOADS_DIR", "./data/../in")
	t.Setenv("CONVERTED_DIR", elsewhere)
	config = New()
	assert.Equal(t, filepath.Join(workingDir, "in"), config.UploadsDir)
	assert.Equal(t, elsewhere, config.ConvertedDir)
}

func TestNew_WorkerCount(t *testing.T) {
	t.Setenv("GOOGLE_DRIVE_API_KEY", "test-api-key")
	for value, want := range map[string]int{
		"":     constants.DefaultWorkerCount,
		"1":    1,
		"12":   12,
		"0":    constants.DefaultWorkerCount,
		"-3":   constants.DefaultWorkerCount,
		"many": constants.DefaultWorkerCount,
	} {
		t.Setenv("WORKER_COUNT", value)
		assert.Equal(t, want, New().WorkerCount, "WORKER_COUNT=%q", value)
	}
	assert.Equal(t, 2, constants.DefaultWorkerCount, "compose.yaml has the same default")
}

func TestNew_ReverseMemoryLimit(t *testing.T) {
	t.Setenv("GOOGLE_DRIVE_API_KEY", "test-api-key")
	for value, wantMB := range map[string]int64{
		"":     1024, // compose.yaml has the same default
		"1":    1,
		"4096": 4096,
		"0":    1024, // Not "no limit"
		"-1":   1024,
		"1G":   1024,
	} {
		t.Setenv("REVERSE_MEMORY_LIMIT_MB", value)
		assert.Equal(t, wantMB<<20, New().ReverseMemoryLimit, "REVERSE_MEMORY_LIMIT_MB=%q", value)
	}
}
