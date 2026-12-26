package conversion

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/gatanasi/video-converter/internal/constants"
	"github.com/google/uuid"
)

// InputFileName returns the name of a job's input file. RemoveLeftovers depends on its form.
func InputFileName(conversionID, baseName string) string {
	return conversionID + "-" + baseName
}

func isInputFileName(name string) bool {
	const idLength = 36
	return len(name) > idLength && name[idLength] == '-' && uuid.Validate(name[:idLength]) == nil
}

// RemoveLeftovers removes the files of jobs that ended with an earlier process, such as after a
// crash. No job may be running. Files that no job created are kept.
func RemoveLeftovers(uploadsDir, convertedDir string) {
	if err := os.RemoveAll(filepath.Join(convertedDir, constants.TempDirName)); err != nil {
		log.Printf("WARN: Failed to remove unfinished videos of an earlier run: %v", err)
	}

	entries, err := os.ReadDir(uploadsDir)
	if err != nil {
		log.Printf("WARN: Failed to look for uploads of an earlier run: %v", err)
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() && isInputFileName(entry.Name()) {
			log.Printf("Removing %s, which an earlier run did not finish", entry.Name())
			removeFile(filepath.Join(uploadsDir, entry.Name()))
		}
	}
}

// makeWorkDir creates a directory where a job can build its output unseen. It is on the same
// filesystem as the output, unlike the uploads directory, so that publishFile works.
func makeWorkDir(conversionID, outputPath string) (string, error) {
	tempDir := filepath.Join(filepath.Dir(outputPath), constants.TempDirName)
	if err := os.MkdirAll(tempDir, constants.DirectoryPermissions); err != nil {
		return "", err
	}
	return os.MkdirTemp(tempDir, conversionID+"-")
}

// publishFile makes the finished file at tempPath available at path. If there is a file at path
// already, it fails with fs.ErrExist and leaves that file alone. The file may still exist at
// tempPath afterwards.
func publishFile(tempPath, path string) error {
	// Not os.Rename: it replaces an existing file.
	err := os.Link(tempPath, path)
	if err == nil || errors.Is(err, fs.ErrExist) {
		return err
	}
	log.Printf("Cannot link %s into place, moving it instead: %v", filepath.Base(path), err)
	return moveFile(tempPath, path)
}

// moveFile is publishFile for filesystems without hard links, such as exFAT and many network
// shares. The store lets only one job publish at a time, so nothing but another program could
// create a file with this name between the two steps. Reserving the name with an empty file would
// prevent that too, but clients could then see and download the empty file.
func moveFile(tempPath, path string) error {
	if _, err := os.Lstat(path); err == nil {
		return fs.ErrExist
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(tempPath, path)
}

func removeFile(path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("WARN: Failed to remove %s: %v", path, err)
	}
}
