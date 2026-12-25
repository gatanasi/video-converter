// Package constants defines application-wide constant values
package constants

import (
	"os"
	"time"
)

// HTTP Server Configuration
const (
	// DefaultPort is the default server port
	DefaultPort = "3000"

	// HTTPReadHeaderTimeout is the maximum duration for reading the request headers
	HTTPReadHeaderTimeout = 10 * time.Second

	// HTTPRequestBodyTimeout is the maximum duration for reading a whole request body,
	// except on the upload route
	HTTPRequestBodyTimeout = 60 * time.Second

	// HTTPStallTimeout is how long one read of an upload, or one write of any response, may
	// wait for the client. The kernel buffers about 1 MB between two writes of a slow
	// download, so a short limit would cut off slow clients that are still reading.
	HTTPStallTimeout = 5 * time.Minute

	// HTTPIdleTimeout is the maximum amount of time to wait for the next request
	HTTPIdleTimeout = 180 * time.Second

	// ShutdownTimeout is how long open requests may take to finish during shutdown. Together
	// with ProcessKillDelay and HandlerExitTimeout it must stay below stop_grace_period in
	// compose.yaml.
	ShutdownTimeout = 10 * time.Second

	// HandlerExitTimeout is how long the handlers of requests that were cut off during shutdown
	// may take to clean up
	HandlerExitTimeout = 2 * time.Second
)

// Request Size Limits
const (
	// MaxJSONRequestSize is the maximum size for JSON request bodies
	MaxJSONRequestSize = 1 * 1024 * 1024 // 1 MB

	// UploadOptionMaxLength is how long an option in an upload form may be, in bytes. All valid
	// values are shorter.
	UploadOptionMaxLength = 100

	// UploadSizeBuffer is how much larger than the video an upload form may be
	UploadSizeBuffer = 1 * 1024 * 1024 // 1 MB
)

// File Cleanup Configuration
const (
	// FileCleanupInitialDelay is the delay before the first cleanup run
	FileCleanupInitialDelay = 5 * time.Minute

	// FileCleanupInterval is the interval between cleanup runs
	FileCleanupInterval = 4 * time.Hour

	// FileMaxAge is the maximum age of files before cleanup
	FileMaxAge = 24 * time.Hour * 3 // 3 days
)

// Server-Sent Events Configuration
const (
	// SSEHeartbeatInterval is the interval between SSE heartbeat messages
	SSEHeartbeatInterval = 30 * time.Second
)

// Video Conversion Configuration
const (
	// MaxQueuedJobs is how many jobs may wait for a worker, including uploads that are still
	// arriving. A user can select a whole Google Drive folder at once.
	MaxQueuedJobs = 1000

	// MaxQueuedUploads is how many of these jobs may be uploads. Each of them holds up to
	// MAX_FILE_SIZE_MB of disk space while it waits, unlike a video on Google Drive.
	MaxQueuedUploads = 10

	// EndedJobRetention is how long the status of a job can still be read after the job has
	// ended. A browser that lost its connection needs it to find out what happened.
	EndedJobRetention = time.Hour

	// FFprobeTimeout is the timeout for ffprobe operations
	FFprobeTimeout = 15 * time.Second

	// FFprobeCountTimeout is the timeout for ffprobe if it has to read the whole file
	FFprobeCountTimeout = 2 * time.Minute

	// ProcessKillDelay is how long an interrupted ffmpeg or exiftool may take to exit before
	// it is killed
	ProcessKillDelay = 5 * time.Second

	// MaxOutputLineLength is how much of one line of ffmpeg's output is processed
	MaxOutputLineLength = 4 * 1024

	// ProgressUpdateThrottle is the minimum time between progress updates
	ProgressUpdateThrottle = 500 * time.Millisecond

	// ProgressIncrementStep is the progress increment for unknown duration videos
	ProgressIncrementStep = 0.5

	// ProgressMaxBeforeCompletion is the maximum progress before marking as complete
	ProgressMaxBeforeCompletion = 99.0
)

// Google Drive API Configuration
const (
	// DriveAPIRequestTimeout is the timeout for standard Drive API requests
	DriveAPIRequestTimeout = 30 * time.Second

	// DriveAPIListTimeout is the timeout for listing a folder, which can take many requests
	DriveAPIListTimeout = 2 * time.Minute

	// DriveAPIDownloadTimeout is the timeout for file download operations
	DriveAPIDownloadTimeout = 20 * time.Minute
)

// File System Configuration
const (
	// DirectoryPermissions is the default permission mode for created directories
	DirectoryPermissions os.FileMode = 0755

	// TempDirName is the directory in the converted directory that holds unfinished videos
	TempDirName = ".tmp"

	// MaxFilenameLength is the maximum length for sanitized filenames
	MaxFilenameLength = 100
)

// Default Configuration Values
const (
	// DefaultMaxFileSizeMB is the default maximum file size in megabytes
	DefaultMaxFileSizeMB = 2000

	// DefaultWorkerCount is how many conversions run at the same time by default. More of them
	// need more memory, but are hardly faster, because they share the CPU cores.
	DefaultWorkerCount = 2

	// DefaultReverseMemoryLimitMB is how much memory the frames of a reversed video may need by
	// default, in megabytes. This is enough for about 10 seconds in 1080p.
	DefaultReverseMemoryLimitMB = 1024

	// DefaultUploadsDir is the default directory for uploaded files
	DefaultUploadsDir = "uploads"

	// DefaultConvertedDir is the default directory for converted files
	DefaultConvertedDir = "converted"
)
