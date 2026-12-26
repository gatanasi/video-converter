package api

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOutputNameUsesEightIDCharacters(t *testing.T) {
	env := newHandlerTestEnv(t)

	_, output, err := env.handler.resolveAndValidatePaths("clip.mov", "mp4", "1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed")

	require.NoError(t, err)
	assert.Equal(t, "clip-1b9d6bcd.mp4", filepath.Base(output))
}
