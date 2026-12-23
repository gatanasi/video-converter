// Package filestore handles file storage and management operations
package filestore

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gatanasi/video-converter/internal/constants"
)

var (
	filenameSanitizeRegex   = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
	multipleUnderscoreRegex = regexp.MustCompile(`_+`)
	multipleDotRegex        = regexp.MustCompile(`\.{2,}`)
)

// EnsureDirectoryExists ensures the specified directory exists
func EnsureDirectoryExists(dirPath string) error {
	if dirPath == "" {
		return fmt.Errorf("empty directory path")
	}
	// Use MkdirAll which is idempotent and creates parent dirs if needed
	if err := os.MkdirAll(dirPath, constants.DirectoryPermissions); err != nil {
		return fmt.Errorf("failed to create directory %s: %w", dirPath, err)
	}
	return nil
}

// SanitizeFilename sanitizes a filename to be safe for file system operations. The result never
// contains "..", which the routes for converted files refuse.
func SanitizeFilename(fileName string) string {
	if fileName == "" {
		return fallbackFilename()
	}

	baseName := filepath.Base(fileName)
	sanitized := filenameSanitizeRegex.ReplaceAllString(baseName, "_")
	sanitized = multipleUnderscoreRegex.ReplaceAllString(sanitized, "_")
	sanitized = strings.Trim(sanitized, "._")

	// Limit length using rune count for Unicode safety
	sanitizedRunes := []rune(sanitized)
	if len(sanitizedRunes) > constants.MaxFilenameLength {
		ext := filepath.Ext(sanitized)
		extRuneCount := len([]rune(ext))
		baseRunes := []rune(strings.TrimSuffix(sanitized, ext))
		maxBaseLen := constants.MaxFilenameLength - extRuneCount

		if maxBaseLen < 0 {
			// Extension is longer than max length, truncate the whole string
			sanitized = string(sanitizedRunes[:constants.MaxFilenameLength])
		} else if len(baseRunes) > maxBaseLen {
			// Base name is too long, truncate it and append extension
			sanitized = string(baseRunes[:maxBaseLen]) + ext
		}
	}

	// Last, because shortening the name can put two dots next to each other
	sanitized = multipleDotRegex.ReplaceAllString(sanitized, ".")

	if sanitized == "" || sanitized == "." {
		// Fallback for edge cases where sanitization results in an invalid name
		return fallbackFilename()
	}
	return sanitized
}

func fallbackFilename() string {
	return fmt.Sprintf("sanitized_fallback_%d", time.Now().UnixNano())
}

// ErrTooLarge is returned by Save if the content does not fit in the maximum size.
var ErrTooLarge = errors.New("the file is too large")

// Save writes everything that it reads from content to a new file, and returns its size. If it
// fails, it leaves no file behind. An existing file is an error (fs.ErrExist) and stays as it is.
func Save(path string, content io.Reader, maxSize int64) (int64, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if err != nil {
		return 0, err
	}
	size, err := io.Copy(file, io.LimitReader(content, maxSize+1)) // One more byte shows that there is more
	if err == nil && size > maxSize {
		err = ErrTooLarge
	}
	if closeErr := file.Close(); err == nil { // Some filesystems report a full disk only here
		err = closeErr
	}
	if err != nil {
		Remove(path)
		return 0, err
	}
	return size, nil
}

// Remove removes a file that may be gone already. A failure is only logged.
func Remove(path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("WARN: Failed to remove %s: %v", path, err)
	}
}

// CleanupOldFiles removes files older than maxAge from the specified directory
func CleanupOldFiles(dirPath string, maxAge time.Duration) int {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		if !os.IsNotExist(err) { // Log only if it's not a "directory not found" error
			log.Printf("Error reading directory %s for cleanup: %v", dirPath, err)
		}
		return 0 // Directory doesn't exist or error reading, nothing removed
	}

	now := time.Now()
	removedCount := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue // Skip subdirectories
		}
		info, err := entry.Info()
		if err != nil {
			log.Printf("Error getting info for file %s in %s during cleanup: %v", entry.Name(), dirPath, err)
			continue
		}

		if now.Sub(info.ModTime()) > maxAge {
			filePath := filepath.Join(dirPath, entry.Name())
			err := os.Remove(filePath)
			if err != nil && !os.IsNotExist(err) { // Avoid logging errors for files already deleted
				log.Printf("Error removing old file %s: %v", filePath, err)
			} else if err == nil {
				removedCount++
			}
		}
	}

	if removedCount > 0 {
		log.Printf("Removed %d old files from %s", removedCount, dirPath)
	}
	return removedCount
}
