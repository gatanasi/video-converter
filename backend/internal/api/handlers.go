package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gatanasi/video-converter/internal/constants"
	"github.com/gatanasi/video-converter/internal/conversion"
	"github.com/gatanasi/video-converter/internal/drive"
	"github.com/gatanasi/video-converter/internal/filestore"
	"github.com/gatanasi/video-converter/internal/models"
	"github.com/gatanasi/video-converter/internal/utils"
	"github.com/google/uuid"
)

// driveIDPattern matches Google Drive file and folder IDs.
var driveIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Handler encapsulates dependencies for API handlers.
type Handler struct {
	Config    models.Config
	Converter *conversion.VideoConverter
	Store     *conversion.Store
	Drive     *drive.Client
}

// NewHandler creates a new API handler.
func NewHandler(config models.Config, converter *conversion.VideoConverter, store *conversion.Store) *Handler {
	return &Handler{
		Config:    config,
		Converter: converter,
		Store:     store,
		Drive:     drive.NewClient(config.GoogleDriveAPIKey),
	}
}

// SetupRoutes configures the HTTP routes.
func (h *Handler) SetupRoutes(mux *http.ServeMux) {
	// API Routes
	mux.HandleFunc(RouteConfig, h.ConfigHandler)
	mux.HandleFunc(RouteListDriveVideos, h.ListDriveVideosHandler)
	mux.HandleFunc(RouteConvertFromDrive, h.ConvertFromDriveHandler)
	mux.HandleFunc(RouteConvertUpload, h.UploadConvertHandler)
	mux.HandleFunc(RouteActiveConversions, h.ActiveConversionsHandler)
	mux.HandleFunc(RouteActiveConversionsStream, h.ActiveConversionsStreamHandler)
	mux.HandleFunc(RouteConversionStatus, h.StatusHandler)
	mux.HandleFunc(RouteConversionAbort, h.AbortConversionHandler)
	mux.HandleFunc(RouteListFiles, h.ListFilesHandler)
	mux.HandleFunc(RouteDeleteFile, h.DeleteFileHandler)
	mux.HandleFunc(RouteDownload, h.DownloadHandler)

	// --- Static File Serving ---
	staticDir := "static"
	if _, err := os.Stat(staticDir); os.IsNotExist(err) {
		log.Printf("WARN: Static file directory '%s' not found. Frontend assets will not be served.", staticDir)
		// Handle root path minimally if static dir is missing
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			// Only handle exact root path if static dir is missing and it's not an API call
			if r.URL.Path == "/" {
				http.NotFound(w, r)
			} else {
				http.NotFound(w, r)
			}
		})
		return
	} else {
		log.Printf("Serving static files and index.html from: %s", staticDir)
	}

	// Serve static files and the main index.html using a single handler for non-API routes
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Basic check to prevent serving API/download routes via this handler
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/download/") {
			http.NotFound(w, r) // Let the more specific handlers deal with these
			return
		}

		// Prevent path traversal
		if strings.Contains(r.URL.Path, "..") {
			http.Error(w, "Invalid path", http.StatusBadRequest)
			return
		}

		// Determine the target file path relative to staticDir
		requestedPath := r.URL.Path
		if requestedPath == "/" {
			requestedPath = "index.html" // Serve index.html for the root
		} else {
			// Remove leading slash for joining with staticDir
			requestedPath = strings.TrimPrefix(requestedPath, "/")
		}
		filePath := filepath.Join(staticDir, requestedPath)

		// Check if the file exists
		fileInfo, err := os.Stat(filePath)
		if err != nil {
			if os.IsNotExist(err) {
				// File doesn't exist, assume client-side routing and serve index.html
				// Avoid logging for every potential client-side route
				// log.Printf("Static file %s not found, serving index.html for client-side routing", filePath)
				indexPath := filepath.Join(staticDir, "index.html")
				http.ServeFile(w, r, indexPath)
			} else {
				// Other error (e.g., permission denied)
				log.Printf("ERROR: Error accessing static file %s: %v", filePath, err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			}
			return
		}

		// Check if it's a directory
		if fileInfo.IsDir() {
			// Don't serve directories, serve index.html instead (or 404/403 if preferred)
			indexPath := filepath.Join(staticDir, "index.html")
			http.ServeFile(w, r, indexPath)
			return
		}

		// File exists and is not a directory, serve it
		// http.ServeFile automatically sets Content-Type based on extension
		http.ServeFile(w, r, filePath)
	})
}

// ListDriveVideosHandler lists videos from a Google Drive folder.
func (h *Handler) ListDriveVideosHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.sendErrorResponse(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	folderID := r.URL.Query().Get("folderId")
	if folderID == "" {
		h.sendErrorResponse(w, "Missing 'folderId' query parameter", http.StatusBadRequest)
		return
	}
	if !driveIDPattern.MatchString(folderID) {
		h.sendErrorResponse(w, "Invalid 'folderId' query parameter", http.StatusBadRequest)
		return
	}

	log.Printf("Listing videos for folder: %s", folderID)
	videos, err := h.Drive.ListVideos(folderID)
	if err != nil {
		genericErrMsg := "Failed to list videos from Google Drive"
		log.Printf("ERROR: %s: %v", genericErrMsg, err)
		h.sendErrorResponse(w, genericErrMsg, http.StatusInternalServerError)
		return
	}

	h.sendJSONResponse(w, videos, http.StatusOK)
}

var (
	errInvalidFilename = errors.New("invalid filename")
	errNotRegularFile  = errors.New("not a regular file")
)

// convertedFile returns the path of a converted file whose name comes from a client. Only
// regular files directly in the converted directory have one. If there is no such file, the
// error is fs.ErrNotExist.
func (h *Handler) convertedFile(filename string) (string, error) {
	if filename == "" || strings.Contains(filename, "..") || strings.ContainsAny(filename, `/\`) {
		return "", errInvalidFilename
	}
	path := filepath.Join(h.Config.ConvertedDir, filename)
	info, err := os.Lstat(path) // Not Stat, which would follow a symlink out of the directory
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errNotRegularFile
	}
	return path, nil
}

// jobPaths returns the paths of the input and output of a job. fileName must be sanitized, so
// that both are in their directories.
func (h *Handler) jobPaths(fileName, targetFormat, conversionID string) (inputPath, outputPath string) {
	inputPath = filepath.Join(h.Config.UploadsDir, conversion.InputFileName(conversionID, fileName))
	// The first 8 characters of the UUID keep output names short and collisions very unlikely
	outputName := fmt.Sprintf("%s-%s.%s", strings.TrimSuffix(fileName, filepath.Ext(fileName)), conversionID[:8], targetFormat)
	return inputPath, filepath.Join(h.Config.ConvertedDir, outputName)
}

func (h *Handler) ConvertFromDriveHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.sendErrorResponse(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request models.DriveConversionRequest
	r.Body = http.MaxBytesReader(w, r.Body, constants.MaxJSONRequestSize)
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		errMsg := fmt.Sprintf("Failed to parse request: %v", err)
		log.Printf("WARN: %s", errMsg)
		h.sendErrorResponse(w, errMsg, http.StatusBadRequest)
		return
	}

	if request.FileID == "" || request.FileName == "" || request.TargetFormat == "" {
		h.sendErrorResponse(w, "Missing required fields: fileId, fileName, targetFormat", http.StatusBadRequest)
		return
	}
	if !driveIDPattern.MatchString(request.FileID) {
		h.sendErrorResponse(w, "Invalid fileId", http.StatusBadRequest)
		return
	}

	if _, ok := conversion.MediaType(request.TargetFormat); !ok {
		h.sendErrorResponse(w, "Invalid target format specified", http.StatusBadRequest)
		return
	}

	qualitySetting := conversion.ResolveQualitySetting(request.Quality)

	sanitizedBaseName := filestore.SanitizeFilename(request.FileName)
	if sanitizedBaseName == "" {
		sanitizedBaseName = fmt.Sprintf("gdrive-video-%s", request.FileID) // Fallback
	}

	// Generate a unique Conversion ID using UUID
	conversionID := uuid.NewString()

	uploadedFilePath, outputFilePath := h.jobPaths(sanitizedBaseName, request.TargetFormat, conversionID)

	job := conversion.Job{
		ID:           conversionID,
		InputPath:    uploadedFilePath,
		OutputPath:   outputFilePath,
		TargetFormat: request.TargetFormat,
		Quality:      qualitySetting,
		ReverseVideo: request.ReverseVideo,
		RemoveSound:  request.RemoveSound,
		Download: func(ctx context.Context, path string) error {
			return h.Drive.DownloadFile(ctx, request.FileID, path, h.Config.MaxFileSize)
		},
	}
	if err := h.Store.Enqueue(job); err != nil {
		h.sendQueueError(w, err)
		return
	}
	log.Printf("Job %s queued (Drive file ID: %s)", conversionID, request.FileID)

	response := models.ConversionResponse{
		Success:      true,
		Message:      "Conversion job queued successfully",
		ConversionID: conversionID,
	}
	h.sendJSONResponse(w, response, http.StatusAccepted)
}

// UploadConvertHandler handles requests to upload a video file and convert it.
func (h *Handler) UploadConvertHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.sendErrorResponse(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Refuse an upload that cannot be queued before it is transferred
	place, err := h.Store.Reserve()
	if err != nil {
		h.sendQueueError(w, err)
		return
	}
	defer place.Release()

	// Set max upload size using MaxFileSize from config (ensure it's reasonable for uploads)
	// Add a buffer for other form fields
	maxUploadSize := h.Config.MaxFileSize + constants.UploadSizeBuffer
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)

	// Parse the multipart form data
	// Use a reasonable limit for memory usage during parsing (e.g., 32MB)
	if err := r.ParseMultipartForm(constants.MultipartMemoryLimit); err != nil {
		if errors.Is(err, http.ErrMissingBoundary) {
			h.sendErrorResponse(w, "Invalid request: Missing multipart boundary", http.StatusBadRequest)
		} else if errors.Is(err, http.ErrNotMultipart) {
			h.sendErrorResponse(w, "Invalid request: Not a multipart request", http.StatusBadRequest)
		} else if strings.Contains(err.Error(), "request body too large") {
			h.sendErrorResponse(w, fmt.Sprintf("Upload failed: File exceeds maximum allowed size (%d MB)", h.Config.MaxFileSize/(1024*1024)), http.StatusRequestEntityTooLarge)
		} else {
			errMsg := fmt.Sprintf("Failed to parse multipart form: %v", err)
			log.Printf("WARN: %s", errMsg)
			h.sendErrorResponse(w, errMsg, http.StatusBadRequest)
		}
		return
	}
	defer func() {
		if err := r.MultipartForm.RemoveAll(); err != nil {
			log.Printf("WARN: Error removing multipart temp files: %v", err)
		}
	}()

	// Get the file from the form
	file, handler, err := r.FormFile("videoFile")
	if err != nil {
		if errors.Is(err, http.ErrMissingFile) {
			h.sendErrorResponse(w, "Missing 'videoFile' part in form data", http.StatusBadRequest)
		} else {
			errMsg := fmt.Sprintf("Failed to get file from form: %v", err)
			log.Printf("WARN: %s", errMsg)
			h.sendErrorResponse(w, errMsg, http.StatusBadRequest)
		}
		return
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			log.Printf("WARN: Error closing uploaded file handle: %v", closeErr)
		}
	}()

	// Get conversion options from form values
	targetFormat := r.FormValue("targetFormat")
	reverseVideoStr := r.FormValue("reverseVideo")
	removeSoundStr := r.FormValue("removeSound")
	qualityStr := r.FormValue("quality")

	if targetFormat == "" {
		h.sendErrorResponse(w, "Missing required field: targetFormat", http.StatusBadRequest)
		return
	}
	if _, ok := conversion.MediaType(targetFormat); !ok {
		h.sendErrorResponse(w, "Invalid target format specified", http.StatusBadRequest)
		return
	}

	reverseVideo := reverseVideoStr == "true"
	removeSound := removeSoundStr == "true"
	qualitySetting := conversion.ResolveQualitySetting(qualityStr)

	// --- Prepare file paths and job details ---
	originalFileName := filepath.Base(handler.Filename)
	sanitizedBaseName := filestore.SanitizeFilename(originalFileName)
	// Generate a unique Conversion ID using UUID
	conversionID := uuid.NewString()
	if sanitizedBaseName == "" {
		// Use the generated conversionID for a unique fallback name
		sanitizedBaseName = fmt.Sprintf("upload-%s", conversionID)
		log.Printf("WARN: Sanitized filename was empty for original '%s', using fallback: %s", originalFileName, sanitizedBaseName)
	}

	uploadedFilePath, outputFilePath := h.jobPaths(sanitizedBaseName, targetFormat, conversionID)

	// --- Save the uploaded file ---
	log.Printf("Saving uploaded file for job %s: %s -> %s", conversionID, originalFileName, uploadedFilePath)
	outFile, err := os.Create(uploadedFilePath)
	if err != nil {
		errMsg := fmt.Sprintf("Failed to create file for saving upload: %v", err)
		log.Printf("ERROR [job %s]: %s", conversionID, errMsg)
		h.sendErrorResponse(w, errMsg, http.StatusInternalServerError)
		return
	}
	defer func() {
		if closeErr := outFile.Close(); closeErr != nil {
			log.Printf("WARN [job %s]: Error closing saved upload file %s: %v", conversionID, uploadedFilePath, closeErr)
		}
	}()

	// Copy the file content, respecting MaxFileSize again just in case
	limitedReader := &io.LimitedReader{R: file, N: h.Config.MaxFileSize + 1}
	written, err := io.Copy(outFile, limitedReader)
	if err != nil {
		// Clean up partially written file
		filestore.Remove(uploadedFilePath)

		errMsg := fmt.Sprintf("Failed to save uploaded file: %v", err)
		log.Printf("ERROR [job %s]: %s", conversionID, errMsg)
		h.sendErrorResponse(w, errMsg, http.StatusInternalServerError)
		return
	}

	// Check if the limit was hit during copy
	if limitedReader.N <= 0 {
		// Clean up oversized file
		filestore.Remove(uploadedFilePath)

		h.sendErrorResponse(w, fmt.Sprintf("Upload failed: File exceeds maximum allowed size (%d MB)", h.Config.MaxFileSize/(1024*1024)), http.StatusRequestEntityTooLarge)
		return
	}
	log.Printf("Successfully saved %s for job %s from upload %s", utils.FormatBytesToMB(written), conversionID, originalFileName)

	// --- Queue the conversion job ---
	job := conversion.Job{
		ID:           conversionID,
		InputPath:    uploadedFilePath,
		OutputPath:   outputFilePath,
		TargetFormat: targetFormat,
		Quality:      qualitySetting,
		ReverseVideo: reverseVideo,
		RemoveSound:  removeSound,
	}
	if err := place.Enqueue(job); err != nil {
		// Attempt to remove the saved uploaded file
		filestore.Remove(uploadedFilePath)
		h.sendQueueError(w, err)
		return
	}
	log.Printf("Job %s queued (File: %s)", conversionID, filepath.Base(uploadedFilePath))

	response := models.ConversionResponse{
		Success:      true,
		Message:      "Upload successful, conversion job queued",
		ConversionID: conversionID,
	}
	h.sendJSONResponse(w, response, http.StatusAccepted)
}

// sendQueueError tells the client why its job was not accepted.
func (h *Handler) sendQueueError(w http.ResponseWriter, err error) {
	errMsg := "Server busy, conversion queue is full"
	if errors.Is(err, conversion.ErrStopped) {
		errMsg = "Server is shutting down"
	}
	h.sendErrorResponse(w, errMsg, http.StatusServiceUnavailable)
}

// StatusHandler returns the status of a conversion job.
func (h *Handler) StatusHandler(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, RouteConversionStatus)
	if id == "" {
		h.sendErrorResponse(w, "Conversion ID not specified", http.StatusBadRequest)
		return
	}

	status, exists := h.Store.Status(id)
	if !exists {
		h.sendErrorResponse(w, "Conversion not found or expired", http.StatusNotFound)
		return
	}

	h.sendJSONResponse(w, statusResponse(status), http.StatusOK)
}

// DownloadHandler serves the converted file.
func (h *Handler) DownloadHandler(w http.ResponseWriter, r *http.Request) {
	filename := strings.TrimPrefix(r.URL.Path, RouteDownload)
	path, err := h.convertedFile(filename)
	if err != nil {
		log.Printf("WARN: Cannot serve %q: %v", filename, err)
		switch {
		case errors.Is(err, errInvalidFilename):
			http.Error(w, "invalid filename", http.StatusBadRequest)
		case errors.Is(err, errNotRegularFile):
			http.Error(w, "Invalid file request", http.StatusBadRequest)
		case errors.Is(err, fs.ErrNotExist):
			http.Error(w, "File not found", http.StatusNotFound)
		default:
			http.Error(w, "Internal server error", http.StatusInternalServerError)
		}
		return
	}

	contentType, ok := conversion.MediaType(strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), ".")))
	if !ok {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	http.ServeFile(w, r, path)
}

// ListFilesHandler returns a list of available converted files.
func (h *Handler) ListFilesHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.sendErrorResponse(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	entries, err := os.ReadDir(h.Config.ConvertedDir)
	if err != nil {
		if os.IsNotExist(err) {
			log.Printf("INFO: Converted directory not found, returning empty list: %s", h.Config.ConvertedDir)
			h.sendJSONResponse(w, []models.FileInfo{}, http.StatusOK)
			return
		}
		errMsg := fmt.Sprintf("Failed to list files: %v", err)
		log.Printf("ERROR: %s", errMsg)
		h.sendErrorResponse(w, errMsg, http.StatusInternalServerError)
		return
	}

	fileInfos := make([]models.FileInfo, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			info, err := entry.Info()
			if err != nil {
				log.Printf("WARN: Could not get info for file %s: %v", entry.Name(), err)
				continue
			}
			fileInfos = append(fileInfos, models.FileInfo{
				Name:    entry.Name(),
				Size:    info.Size(),
				ModTime: info.ModTime(),
				URL:     fmt.Sprintf("%s%s", RouteDownload, entry.Name()),
			})
		}
	}

	sort.Slice(fileInfos, func(i, j int) bool {
		return fileInfos[i].ModTime.After(fileInfos[j].ModTime)
	})

	h.sendJSONResponse(w, fileInfos, http.StatusOK)
}

// DeleteFileHandler handles deleting a converted file.
func (h *Handler) DeleteFileHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		h.sendErrorResponse(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	filename := strings.TrimPrefix(r.URL.Path, RouteDeleteFile)
	path, err := h.convertedFile(filename)
	if err == nil {
		err = os.Remove(path)
	}
	switch {
	case err == nil:
		log.Printf("Deleted file: %s", path)
	case errors.Is(err, fs.ErrNotExist): // Then there is nothing left to do
	case errors.Is(err, errInvalidFilename):
		h.sendErrorResponse(w, "invalid filename", http.StatusBadRequest)
		return
	default:
		log.Printf("ERROR: Failed to delete %q: %v", filename, err)
		h.sendErrorResponse(w, "Failed to delete file", http.StatusInternalServerError)
		return
	}
	h.sendJSONResponse(w, map[string]interface{}{"success": true, "message": fmt.Sprintf("File '%s' deleted successfully", filename)}, http.StatusOK)
}

// AbortConversionHandler handles requests to abort a conversion job.
func (h *Handler) AbortConversionHandler(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, RouteConversionAbort)
	if r.Method != http.MethodPost {
		h.sendErrorResponse(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if id == "" {
		h.sendErrorResponse(w, "Missing conversion ID", http.StatusBadRequest)
		return
	}

	err := h.Converter.Abort(id)
	if errors.Is(err, conversion.ErrNotFound) {
		h.sendErrorResponse(w, "Conversion not found", http.StatusNotFound)
		return
	}
	if err != nil {
		h.sendErrorResponse(w, "Conversion already complete or aborted", http.StatusConflict)
		return
	}

	response := models.ConversionResponse{
		Success:      true,
		Message:      "Conversion abort requested successfully",
		ConversionID: id,
	}
	h.sendJSONResponse(w, response, http.StatusOK)
}

// ActiveConversionsHandler returns the conversions that have not ended, oldest first.
func (h *Handler) ActiveConversionsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.sendErrorResponse(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	active := []models.ConversionStatusResponse{} // Not nil, so that an empty list is sent as []
	for _, status := range h.Store.Active() {
		active = append(active, statusResponse(status))
	}
	h.sendJSONResponse(w, active, http.StatusOK)
}

// ActiveConversionsStreamHandler streams conversion updates to clients via Server-Sent Events (SSE).
func (h *Handler) ActiveConversionsStreamHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.sendErrorResponse(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		h.sendErrorResponse(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	// Send a connection confirmation event immediately
	if err := writeSSEEvent(w, flusher, "connection_established", map[string]string{"message": "SSE connection established"}); err != nil {
		log.Printf("WARN: Could not send SSE connection confirmation: %v", err)
		return
	}

	subscription := h.Store.Subscribe() // Starts with the active conversions
	defer subscription.Close()

	heartbeat := time.NewTicker(constants.SSEHeartbeatInterval)
	defer heartbeat.Stop()

	for open := true; open; {
		select {
		case <-subscription.Ready():
		case <-heartbeat.C:
			if err := writeSSEHeartbeat(w, flusher); err != nil {
				log.Printf("WARN: SSE heartbeat failed: %v", err)
				return
			}
		case <-r.Context().Done():
			// If the server is shutting down, the client still has to learn how its jobs ended.
			open = false
		}

		for _, event := range subscription.Take() {
			if err := writeStreamEvent(w, flusher, event); err != nil {
				log.Printf("WARN: SSE send error for conversion %s: %v", event.Status.ID, err)
				return
			}
		}
	}
}

func writeSSEEvent(w http.ResponseWriter, flusher http.Flusher, eventType string, payload interface{}) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	if eventType != "" {
		if _, err := fmt.Fprintf(w, "event: %s\n", eventType); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
		return err
	}

	flusher.Flush()
	return nil
}

func writeSSEHeartbeat(w http.ResponseWriter, flusher http.Flusher) error {
	if _, err := w.Write([]byte(": keep-alive\n\n")); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

// streamEvent is the data of an event in the event stream. Its type is "status" for a new or
// changed conversion, or "removed" when the status of an old one is not available any more.
type streamEvent struct {
	Type         string                           `json:"type"`
	ConversionID string                           `json:"conversionId"`
	Status       *models.ConversionStatusResponse `json:"status,omitempty"`
}

func writeStreamEvent(w http.ResponseWriter, flusher http.Flusher, event conversion.Event) error {
	payload := streamEvent{Type: "removed", ConversionID: event.Status.ID}
	if !event.Removed {
		response := statusResponse(event.Status)
		payload.Type, payload.Status = "status", &response
	}
	return writeSSEEvent(w, flusher, payload.Type, payload)
}

// statusResponse is how the API describes a conversion, in every response and event.
func statusResponse(status conversion.Status) models.ConversionStatusResponse {
	response := models.ConversionStatusResponse{
		ID:       status.ID,
		FileName: status.FileName,
		State:    string(status.State),
		Progress: status.Progress,
		Complete: status.State.Terminal(),
		Error:    status.Error,
		Format:   status.Format,
		Quality:  status.Quality,
	}
	if status.State == conversion.StateDone {
		response.DownloadURL = RouteDownload + status.FileName
	}
	return response
}

// ConfigHandler returns relevant configuration values to the client.
func (h *Handler) ConfigHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.sendErrorResponse(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	response := struct {
		DefaultDriveFolderId string `json:"defaultDriveFolderId"`
	}{
		DefaultDriveFolderId: h.Config.DefaultDriveFolderId,
	}

	h.sendJSONResponse(w, response, http.StatusOK)
}

// sendJSONResponse sends a JSON response with appropriate headers.
func (h *Handler) sendJSONResponse(w http.ResponseWriter, data interface{}, statusCode int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("Error encoding JSON response: %v", err)
	}
}

// sendErrorResponse sends a standardized JSON error response.
func (h *Handler) sendErrorResponse(w http.ResponseWriter, errMsg string, statusCode int) {
	response := models.ConversionResponse{
		Success: false,
		Error:   errMsg,
	}
	// Log the error being sent to the client
	log.Printf("WARN: Sending error response (status %d): %s", statusCode, errMsg)
	h.sendJSONResponse(w, response, statusCode)
}
