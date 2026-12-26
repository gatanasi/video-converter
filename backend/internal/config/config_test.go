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
