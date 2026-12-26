# Backend Testing Documentation

## Overview

This document describes the comprehensive test suite for the video converter backend, following Go testing best practices with the testify framework.

### Go Testing Conventions

- ✅ Test files are named `*_test.go` and remain in the same package for white-box access
- ✅ Table-driven tests are preferred for input matrix coverage
- ✅ Shared setup lives in lightweight helpers instead of testify suites
- ✅ Documentation lives in `docs/` to guide contributors

## Test Framework

- **Framework**: [testify](https://github.com/stretchr/testify) v1.12.1 for `assert`/`require`
- **Pattern**: Table-driven tests plus focused helpers; no testify suite dependency
- **Environment**: Each handler test constructs fresh temp directories, config, store, and converter instances

## Endpoint Test Coverage

### 1. Config Endpoint (`/api/config`)

- `TestConfigHandler/success` — GET returns the default folder ID and the largest accepted upload in bytes
- `TestConfigHandler/method not allowed` — POST returns 405

### 2. Status Endpoint (`/api/conversion/status/{id}`)

- Returns the status of a running and of a finished conversion, including its `state`
- A missing ID yields 400, and an unknown or expired one 404
- Methods other than GET receive 405 responses. `routes_test.go` checks this for every route

### 3. File Management (`/api/files`, `/api/file/delete/{filename}`, `/download/{filename}`)

- List handler sorts by modification time and returns empty results safely
- Delete handler is idempotent, returning success whether or not the file exists
- Download handler sets headers correctly and supports GET, HEAD and ranges
- Both refuse names that are not a plain file name, directories and symbolic links

### 4. Active Conversions (`/api/conversions/active`)

- Returns every conversion that has not ended (queued, downloading, running or finalizing), oldest first
- Non-GET requests receive 405 responses
- The event stream (`/api/conversions/stream`) starts with a list of the same conversions (`activeIds` in the event `connection_established`) and the status of each. A client that reconnects knows from the list which of its conversions ended in the meantime. A client that reads too slowly gets merged progress but always sees how a conversion ended

### 5. Upload Convert (`/api/convert/upload`)

- Uploads are written straight to the uploads directory. Nothing goes to the system's temporary directory
- The options may come before or after the video
- A missing file, an unsupported format, a file above the maximum size or an incomplete form is refused, and no file is left
- With a full queue or during shutdown, responds 503 without reading the upload

### 6. Convert From Drive (`/api/convert/drive`)

- Validates required fields and the file ID, and restricts target format to `mp4` or `mov`
- Unknown quality names are logged, defaulting to safe presets
- `convert_options_test.go` checks that uploads and Drive requests treat options, file names and the memory limit for reversed videos alike. Whatever the name of the video is, the result can be downloaded and deleted
- Responds 202 before the file is downloaded. A worker downloads it, and the conversion status reports a failure
- With a full queue or during shutdown, responds 503

### 7. Abort Conversion (`/api/conversion/abort/{id}`)

- Covers nonexistent jobs (404) and conversions that have ended (409)
- Aborts a conversion in every other state and checks that no file is left and the worker continues

### 8. Drive Video Listing (`/api/videos/drive`)

- Rejects a missing or invalid `folderId`
- Restricts to GET with appropriate error messaging
- Returns the videos from every result page and gives up if the pages never end
- For this endpoint and `/api/convert/drive`: the API key never appears in a response or log line when Google Drive fails

Tests point `Handler.Drive.BaseURL` at an `httptest` server (see `useFakeDrive`). They must never call Google.

### 9. Frontend (`/`)

- `/` serves `index.html`. Any other path that is not a file yields 404, and directories are not listed

### 10. Error Messages

- Clients get a short message without paths of the server or addresses. The cause is in the log (`error_messages_test.go`)
- A failed conversion shows the first and the last error of `ffmpeg`, except errors that name a file and damage that a video decoder survived. If `ffmpeg` was killed, it says that instead

## Test Coverage of Other Packages

- `config`: directories are absolute, and `WORKER_COUNT` and `REVERSE_MEMORY_LIMIT_MB` use their defaults when they are missing or invalid
- `middleware`: the CORS rules, for normal and preflight requests. The server's own page may always use the API, other pages only if `ALLOWED_ORIGINS` lists them
- `filestore`: names of saved files are safe and never contain `..`, incomplete files are removed, old files are cleaned up
- `drive`: the API key is only sent in a header, and the list leaves out videos that are in the trash
- `conversion`: the states of a conversion, the event stream, shutdown and the FFmpeg arguments. Also:
  - `threads_test.go` — the workers share the CPU cores
  - `reverse_test.go` — the estimate of the memory that a reversed video needs, and that a video above the limit is refused before FFmpeg starts

## Test Patterns and Best Practices

### 1. Table-Driven Pattern
Tests cover both success and error cases for each endpoint.

Tests of whole conversions (`job_lifecycle_test.go`) run a real worker with scripts in place of `ffprobe`, `ffmpeg` and `exiftool` (see `installFakeTools`). A script can be held to keep a conversion in one state.

### 2. Isolation
Each test runs inside a fresh `t.TempDir()` with brand-new handler instances and no shared state.

### 3. Realistic Testing
Handlers interact with real filesystem operations against temp directories and multipart form encoding for uploads.

### 4. Security Testing
Coverage includes path sanitization, filename validation, and rejection of unsupported formats.

### 5. Assertions
`assert` and `require` keep tests readable while failing fast on setup problems.

## Running the Tests

```bash
# Run all tests, as CI does
cd backend && go test -race -v ./...

# Run all API tests
cd backend && go test ./internal/api -v

# Run with coverage
cd backend && go test ./internal/api -cover

# Run specific subtest
cd backend && go test ./internal/api -run 'TestConfigHandler/success' -v

# Run with race detection
cd backend && go test ./internal/api -race -v
```

## Dependencies

```
require (
    github.com/google/uuid v1.6.0
    github.com/stretchr/testify v1.12.1
)
```

## Notes

- Tests follow the official Go testing best practices
- Relies on a shared helper for consistent handler setup
- All file operations use temporary directories for safety
- Tests are independent and can run in any order
- Google Drive is never called. Some tests in `conversion` run the real `ffmpeg` and `ffprobe` on clips of 1 second. Without these programs they are skipped, but in CI they fail
