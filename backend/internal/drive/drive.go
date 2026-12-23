// Package drive provides Google Drive API integration
package drive

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/gatanasi/video-converter/internal/constants"
	"github.com/gatanasi/video-converter/internal/models"
	"github.com/gatanasi/video-converter/internal/utils"
)

// apiKeyHeader carries the API key. The key must stay out of URLs because net/http puts
// the full URL in its errors, which are logged.
const apiKeyHeader = "X-Goog-Api-Key"

// maxListPages stops ListVideos if Drive keeps returning another page token.
const maxListPages = 100

// queryEscaper escapes a value for a quoted string in a Drive search query.
var queryEscaper = strings.NewReplacer(`\`, `\\`, `'`, `\'`)

// Client reads files from Google Drive with an API key.
type Client struct {
	APIKey  string
	BaseURL string // Drive "files" endpoint; tests point it at a local server
}

// NewClient creates a client for the public Google Drive API.
func NewClient(apiKey string) *Client {
	return &Client{APIKey: apiKey, BaseURL: "https://www.googleapis.com/drive/v3/files"}
}

// DownloadFile downloads a file from Google Drive, respecting size limits, until ctx is cancelled.
func (c *Client) DownloadFile(ctx context.Context, fileID, destinationPath string, maxFileSize int64) error {
	log.Printf("Attempting download: File ID %s to %s", fileID, destinationPath)
	downloadURL := fmt.Sprintf("%s/%s?alt=media", c.BaseURL, url.PathEscape(fileID))

	req, err := http.NewRequestWithContext(ctx, "GET", downloadURL, nil)
	if err != nil {
		return fmt.Errorf("failed to create download request for file ID %s: %w", fileID, err)
	}
	req.Header.Set(apiKeyHeader, c.APIKey)

	client := &http.Client{Timeout: constants.DriveAPIDownloadTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download request failed for file ID %s: %w", fileID, err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.Printf("WARN: Error closing response body for file ID %s download: %v", fileID, closeErr)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return c.handleDriveAPIError(resp, fmt.Sprintf("download failed for file ID %s", fileID))
	}

	// Check Content-Length header against max size *before* writing to disk
	contentLength := resp.ContentLength // Can be -1 if unknown
	if contentLength > 0 && contentLength > maxFileSize {
		return fmt.Errorf("file ID %s exceeds maximum size: %d bytes > %d bytes (reported by Content-Length)",
			fileID, contentLength, maxFileSize)
	}

	// Create the destination file
	out, err := os.Create(destinationPath)
	if err != nil {
		return fmt.Errorf("failed to create output file %s: %w", destinationPath, err)
	}
	defer func() {
		if closeErr := out.Close(); closeErr != nil { // Ensure file handle is closed
			log.Printf("WARN: Error closing output file %s for file ID %s: %v", destinationPath, fileID, closeErr)
		}
	}()

	// Use io.LimitedReader to enforce maxFileSize during download, even if Content-Length was wrong/missing
	limitedReader := &io.LimitedReader{R: resp.Body, N: maxFileSize + 1} // Read one extra byte to detect oversize

	written, err := io.Copy(out, limitedReader)
	if err != nil {
		// Clean up partially written file on copy error
		if removeErr := os.Remove(destinationPath); removeErr != nil && !os.IsNotExist(removeErr) {
			log.Printf("WARN: Failed to remove partially written file %s: %v", destinationPath, removeErr)
		}
		return fmt.Errorf("failed to write file %s during download: %w", destinationPath, err)
	}

	// Check if the limit was hit
	if limitedReader.N <= 0 {
		// Clean up oversized file
		if removeErr := os.Remove(destinationPath); removeErr != nil && !os.IsNotExist(removeErr) {
			log.Printf("WARN: Failed to remove oversized file %s: %v", destinationPath, removeErr)
		}
		return fmt.Errorf("file ID %s download exceeded maximum size of %d bytes", fileID, maxFileSize)
	}

	log.Printf("Successfully downloaded %s for file ID %s to %s", utils.FormatBytesToMB(written), fileID, destinationPath)
	return nil
}

// ListVideos lists video files within a specific Google Drive folder.
func (c *Client) ListVideos(folderID string) ([]*models.GoogleDriveFile, error) {
	queryParams := url.Values{}
	// Query for video mime types within the specified parent folder
	queryParams.Set("q", fmt.Sprintf("'%s' in parents and mimeType contains 'video'", queryEscaper.Replace(folderID)))
	// Request specific fields to minimize response size
	queryParams.Set("fields", "nextPageToken,files(id,name,mimeType,modifiedTime,size)")
	queryParams.Set("orderBy", "name")  // Order results by name
	queryParams.Set("pageSize", "1000") // The maximum Drive allows

	videos := []*models.GoogleDriveFile{} // Not nil, so an empty folder is sent as []
	for range maxListPages {
		page, err := c.listPage(folderID, queryParams)
		if err != nil {
			return nil, err
		}
		videos = append(videos, page.Files...)
		if page.NextPageToken == "" {
			return videos, nil
		}
		queryParams.Set("pageToken", page.NextPageToken)
	}
	return nil, fmt.Errorf("listing folder %s did not end after %d pages", folderID, maxListPages)
}

// listPage requests a single page of a file listing.
func (c *Client) listPage(folderID string, queryParams url.Values) (*models.GoogleDriveFileList, error) {
	listURL := c.BaseURL + "?" + queryParams.Encode()

	req, err := http.NewRequest("GET", listURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create list request for folder %s: %w", folderID, err)
	}
	req.Header.Set(apiKeyHeader, c.APIKey)

	client := &http.Client{Timeout: constants.DriveAPIRequestTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list request failed for folder %s: %w", folderID, err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.Printf("WARN: Error closing response body for folder %s list: %v", folderID, closeErr)
		}
	}()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read list response body for folder %s: %w", folderID, err)
	}

	if resp.StatusCode != http.StatusOK {
		// Reuse error handling logic, passing the raw body bytes
		return nil, c.handleDriveAPIErrorResponse(resp.StatusCode, resp.Status, bodyBytes, fmt.Sprintf("list videos failed for folder %s", folderID))
	}

	var page models.GoogleDriveFileList
	if err := json.Unmarshal(bodyBytes, &page); err != nil {
		return nil, fmt.Errorf("failed to parse list response for folder %s: %w", folderID, err)
	}
	return &page, nil
}

// handleDriveAPIError parses Google Drive API error responses.
func (c *Client) handleDriveAPIError(resp *http.Response, contextMsg string) error {
	bodyBytes, _ := io.ReadAll(resp.Body) // Read body even on error
	return c.handleDriveAPIErrorResponse(resp.StatusCode, resp.Status, bodyBytes, contextMsg)
}

// handleDriveAPIErrorResponse processes status code and body for errors.
func (c *Client) handleDriveAPIErrorResponse(statusCode int, status string, bodyBytes []byte, contextMsg string) error {
	// Some Google messages name the key ("Consumer 'api_key:...' has been suspended").
	if c.APIKey != "" {
		bodyBytes = bytes.ReplaceAll(bodyBytes, []byte(c.APIKey), []byte("[REDACTED]"))
	}

	var googleError struct {
		Error struct {
			Message string `json:"message"`
			Code    int    `json:"code"`
		} `json:"error"`
	}

	// Attempt to parse Google's specific error format
	if err := json.Unmarshal(bodyBytes, &googleError); err != nil {
		log.Printf("Failed to parse Google API error response: %v", err)
	}

	errMsg := fmt.Sprintf("%s: %s", contextMsg, status)
	if googleError.Error.Message != "" {
		errMsg = fmt.Sprintf("%s: %s (Code: %d)", contextMsg, googleError.Error.Message, googleError.Error.Code)
	} else if len(bodyBytes) > 0 {
		// Include raw body snippet if JSON parsing failed but body exists
		bodySnippet := string(bodyBytes)
		if len(bodySnippet) > 100 { // Limit snippet length
			bodySnippet = bodySnippet[:100] + "..."
		}
		errMsg += fmt.Sprintf(" - Response: %s", bodySnippet)
	}

	// Log the detailed error
	log.Printf("Google Drive API Error: %s", errMsg)

	return fmt.Errorf("%s", errMsg) // Use a constant format string with the variable as argument
}
