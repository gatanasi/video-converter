// Package drive provides Google Drive API integration
package drive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gatanasi/video-converter/internal/constants"
	"github.com/gatanasi/video-converter/internal/models"
	"github.com/gatanasi/video-converter/internal/utils"
)

// apiKeyHeader carries the API key. The key must stay out of URLs because net/http puts
// the full URL in its errors, which are logged.
const apiKeyHeader = "X-Goog-Api-Key"

// maxListPages stops ListVideos if Drive keeps returning another page token.
const maxListPages = 100

// maxErrorBodySize is how much of an error response is read. Google's are much smaller.
const maxErrorBodySize = 64 << 10

// ErrNotFound is returned for a file or folder that does not exist or is not shared publicly.
var ErrNotFound = errors.New("not found in Google Drive")

// queryEscaper escapes a value for a quoted string in a Drive search query.
var queryEscaper = strings.NewReplacer(`\`, `\\`, `'`, `\'`)

// Client reads files from Google Drive with an API key.
type Client struct {
	APIKey  string
	BaseURL string // Drive "files" endpoint; tests point it at a local server
}

// NewClient creates a client for the public Google Drive API.
func NewClient(apiKey string) *Client {
	// net/http sends the key without surrounding spaces. It has to be known in the same form, or
	// it cannot be found in an error message to redact it.
	return &Client{APIKey: strings.TrimSpace(apiKey), BaseURL: "https://www.googleapis.com/drive/v3/files"}
}

// get requests an address of the Drive API. If there is no error, the status is 200 and the caller has
// to close the body. action describes the request in errors.
func (c *Client) get(ctx context.Context, address string, timeout time.Duration, action string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", action, err)
	}
	req.Header.Set(apiKeyHeader, c.APIKey)

	client := &http.Client{Timeout: timeout, CheckRedirect: checkRedirect}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", action, err)
	}
	if resp.StatusCode != http.StatusOK {
		defer closeBody(resp, action)
		return nil, c.responseError(resp, action)
	}
	return resp, nil
}

// checkRedirect keeps the API key from other hosts. On a redirect, net/http copies all headers of
// the first request except for a few that it knows to be secret. Like those, the key is not sent
// again after a redirect to another host, even if the next one leads back.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 { // The limit of net/http, which this function replaces
		return errors.New("stopped after 10 redirects")
	}
	for _, earlier := range via {
		if req.URL.Scheme != earlier.URL.Scheme || req.URL.Host != earlier.URL.Host {
			req.Header.Del(apiKeyHeader)
		}
	}
	return nil
}

func closeBody(resp *http.Response, action string) {
	if err := resp.Body.Close(); err != nil {
		log.Printf("WARN: %s: error closing the response: %v", action, err)
	}
}

// DownloadFile downloads a file from Google Drive, respecting size limits, until ctx is cancelled.
func (c *Client) DownloadFile(ctx context.Context, fileID, destinationPath string, maxFileSize int64) error {
	log.Printf("Attempting download: File ID %s to %s", fileID, destinationPath)
	downloadURL := fmt.Sprintf("%s/%s?alt=media", c.BaseURL, url.PathEscape(fileID))

	action := fmt.Sprintf("download of file ID %s", fileID)
	resp, err := c.get(ctx, downloadURL, constants.DriveAPIDownloadTimeout, action)
	if err != nil {
		return err
	}
	defer closeBody(resp, action)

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

// ListVideos lists video files within a specific Google Drive folder, until ctx is cancelled.
func (c *Client) ListVideos(ctx context.Context, folderID string) ([]*models.GoogleDriveFile, error) {
	ctx, cancel := context.WithTimeout(ctx, constants.DriveAPIListTimeout)
	defer cancel()

	queryParams := url.Values{}
	// Query for video mime types within the specified parent folder
	queryParams.Set("q", fmt.Sprintf("'%s' in parents and mimeType contains 'video'", queryEscaper.Replace(folderID)))
	// Request specific fields to minimize response size
	queryParams.Set("fields", "nextPageToken,files(id,name,mimeType,modifiedTime,size)")
	queryParams.Set("orderBy", "name")  // Order results by name
	queryParams.Set("pageSize", "1000") // The maximum Drive allows

	videos := []*models.GoogleDriveFile{} // Not nil, so an empty folder is sent as []
	for range maxListPages {
		page, err := c.listPage(ctx, folderID, queryParams)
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
func (c *Client) listPage(ctx context.Context, folderID string, queryParams url.Values) (*models.GoogleDriveFileList, error) {
	action := fmt.Sprintf("listing of folder %s", folderID)
	resp, err := c.get(ctx, c.BaseURL+"?"+queryParams.Encode(), constants.DriveAPIRequestTimeout, action)
	if err != nil {
		return nil, err
	}
	defer closeBody(resp, action)

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%s: failed to read the response: %w", action, err)
	}
	var page models.GoogleDriveFileList
	if err := json.Unmarshal(bodyBytes, &page); err != nil {
		return nil, fmt.Errorf("%s: failed to parse the response: %w", action, err)
	}
	return &page, nil
}

// responseError describes a response that is not 200, with Google's message if there is one.
func (c *Client) responseError(resp *http.Response, action string) error {
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodySize)) // Use what there is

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

	errMsg := fmt.Sprintf("%s: %s", action, resp.Status)
	if googleError.Error.Message != "" {
		errMsg = fmt.Sprintf("%s: %s (Code: %d)", action, googleError.Error.Message, googleError.Error.Code)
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

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w: %s", ErrNotFound, errMsg)
	}
	return errors.New(errMsg)
}
