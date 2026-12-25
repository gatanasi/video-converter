package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gatanasi/video-converter/internal/constants"
	"github.com/gatanasi/video-converter/internal/conversion"
	"github.com/gatanasi/video-converter/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// formPart is one part of an upload form. It is a file if it has a fileName.
type formPart struct{ name, fileName, content string }

func newFormRequest(t *testing.T, parts ...formPart) *http.Request {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, part := range parts {
		create := func() (io.Writer, error) { return form.CreateFormField(part.name) }
		if part.fileName != "" {
			create = func() (io.Writer, error) { return form.CreateFormFile(part.name, part.fileName) }
		}
		w, err := create()
		require.NoError(t, err)
		_, err = io.WriteString(w, part.content)
		require.NoError(t, err)
	}
	require.NoError(t, form.Close())

	req := httptest.NewRequest(http.MethodPost, RouteConvertUpload, &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	return req
}

// newUploadRequest is what the frontend sends: the video first, then the options.
func newUploadRequest(t *testing.T) *http.Request {
	t.Helper()
	return newFormRequest(t,
		formPart{"videoFile", "test-video.mov", "fake video content"},
		formPart{name: "targetFormat", content: "mp4"},
		formPart{name: "quality", content: "default"},
		formPart{name: "reverseVideo", content: "false"},
		formPart{name: "removeSound", content: "false"},
	)
}

func TestUploadConvertHandler(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		env := newHandlerTestEnv(t)

		req := newUploadRequest(t)
		res := httptest.NewRecorder()

		env.handler.UploadConvertHandler(res, req)

		assert.Equal(t, http.StatusAccepted, res.Code)

		var payload models.ConversionResponse
		decodeErr := json.NewDecoder(res.Body).Decode(&payload)
		assert.NoError(t, decodeErr)
		assert.True(t, payload.Success)
		assert.NotEmpty(t, payload.ConversionID)
	})

	t.Run("missing file", func(t *testing.T) {
		env := newHandlerTestEnv(t)

		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		assert.NoError(t, writer.WriteField("targetFormat", "mp4"))
		assert.NoError(t, writer.Close())

		req := httptest.NewRequest(http.MethodPost, RouteConvertUpload, &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		res := httptest.NewRecorder()

		env.handler.UploadConvertHandler(res, req)

		assert.Equal(t, http.StatusBadRequest, res.Code)

		var payload models.ConversionResponse
		decodeErr := json.NewDecoder(res.Body).Decode(&payload)
		assert.NoError(t, decodeErr)
		assert.False(t, payload.Success)
		assert.Contains(t, payload.Error, "videoFile")
	})
}

// unreadBody fails the test if anyone reads it.
type unreadBody struct{ t *testing.T }

func (b unreadBody) Read([]byte) (int, error) {
	b.t.Error("the upload was received before it was refused")
	return 0, io.ErrUnexpectedEOF
}

// fillQueue adds jobs that wait for a worker, as if somebody had selected a large Drive folder.
func fillQueue(t *testing.T, store *conversion.Store, places int) {
	t.Helper()
	for i := range places {
		require.NoError(t, store.Enqueue(conversion.Job{
			ID:       fmt.Sprintf("filler-%d", i),
			Download: func(context.Context, string) error { return nil },
		}))
	}
}

func TestConvertHandlers_RefuseBeforeTransfer(t *testing.T) {
	tests := []struct {
		name      string
		prepare   func(env *handlerTestEnv)
		wantError string
	}{
		{"queue is full", func(env *handlerTestEnv) { fillQueue(t, env.store, constants.MaxQueuedJobs) },
			"Server busy, conversion queue is full"},
		{"server is stopping", func(env *handlerTestEnv) { env.handler.Converter.Stop() }, "Server is shutting down"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newHandlerTestEnv(t)
			tt.prepare(env)
			env.useFakeDrive(t, func(http.ResponseWriter, *http.Request) { t.Error("the file was downloaded") })
			jobs := len(env.store.Active())

			upload := httptest.NewRequest(http.MethodPost, RouteConvertUpload, unreadBody{t})
			upload.Header.Set("Content-Type", newUploadRequest(t).Header.Get("Content-Type"))
			for req, handle := range map[*http.Request]http.HandlerFunc{
				upload:                          env.handler.UploadConvertHandler,
				newConvertRequest(t, "file-id"): env.handler.ConvertFromDriveHandler,
			} {
				res := httptest.NewRecorder()
				handle(res, req)

				assert.Equal(t, http.StatusServiceUnavailable, res.Code)
				var response models.ConversionResponse
				require.NoError(t, json.NewDecoder(res.Body).Decode(&response))
				assert.Equal(t, tt.wantError, response.Error)
			}
			assert.Len(t, env.store.Active(), jobs)
			assertNoUploads(t, env)
		})
	}
}

// callbackReader calls onRead before the first read.
type callbackReader struct {
	io.Reader
	onRead func()
}

func (r *callbackReader) Read(p []byte) (int, error) {
	if r.onRead != nil {
		r.onRead()
		r.onRead = nil
	}
	return r.Reader.Read(p)
}

// Once an upload has started, jobs that arrive in the meantime cannot take its place.
func TestUploadConvertHandler_KeepsItsPlaceInTheQueue(t *testing.T) {
	env := newHandlerTestEnv(t)
	req := newUploadRequest(t)
	req.Body = io.NopCloser(&callbackReader{req.Body, func() {
		fillQueue(t, env.store, constants.MaxQueuedJobs-1)
		assert.ErrorIs(t, env.store.Enqueue(conversion.Job{ID: "one too many"}), conversion.ErrQueueFull)
	}})
	res := httptest.NewRecorder()

	env.handler.UploadConvertHandler(res, req)

	assert.Equal(t, http.StatusAccepted, res.Code)
	assert.Len(t, env.store.Active(), constants.MaxQueuedJobs)
}

// uploadOrders returns the same form with its first part, the video, in different places.
func uploadOrders(video formPart, options ...formPart) map[string][]formPart {
	orders := map[string][]formPart{
		"video first": append([]formPart{video}, options...),
		"video last":  append(slices.Clone(options), video),
	}
	if len(options) > 1 {
		orders["video between"] = slices.Insert(slices.Clone(options), 1, video)
	}
	return orders
}

// useEmptyTempDir replaces the system's directory for temporary files.
func useEmptyTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	require.Equal(t, dir, os.TempDir())
	return dir
}

func assertEmptyDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestUploadConvertHandler_OptionsInAnyOrder(t *testing.T) {
	for name, parts := range uploadOrders(
		formPart{"videoFile", "clip.avi", "fake video content"},
		formPart{name: "removeSound", content: "true"},
		formPart{name: "unknown", content: "ignored"},
		formPart{name: "quality", content: "high"},
		formPart{name: "targetFormat", content: "mov"},
	) {
		t.Run(name, func(t *testing.T) {
			live := startLiveAPI(t)

			status := live.waitForSuccess(live.start(newFormRequest(t, parts...)))

			assert.Equal(t, "mov", status.Format)
			assert.Equal(t, "high", status.Quality)
			args, err := os.ReadFile(live.tools.runsFile("ffmpeg"))
			require.NoError(t, err)
			assert.Contains(t, string(args), "-an")
			live.requireStoredFiles(status.FileName)
		})
	}
}

// An upload may be as large as the free space on the disk, so there must be only one copy of it.
func TestUploadConvertHandler_StreamsToItsDestination(t *testing.T) {
	content := strings.Repeat("0123456789abcdef", 32<<10) // 512 KB
	for name, parts := range uploadOrders(
		formPart{"videoFile", "clip.mov", content},
		formPart{name: "targetFormat", content: "mp4"},
	) {
		t.Run(name, func(t *testing.T) {
			env := newHandlerTestEnv(t)
			tempDir := useEmptyTempDir(t)
			req := newFormRequest(t, parts...)
			firstHalf := io.LimitReader(req.Body, int64(len(content)/2))
			secondHalf := &callbackReader{req.Body, func() {
				uploads, err := os.ReadDir(env.uploadsDir)
				require.NoError(t, err)
				if assert.Len(t, uploads, 1, "the first half is not in its destination yet") {
					info, err := uploads[0].Info()
					require.NoError(t, err)
					assert.Greater(t, info.Size(), int64(len(content)/4))
				}
				assertEmptyDir(t, tempDir)
			}}
			req.Body = io.NopCloser(io.MultiReader(firstHalf, secondHalf))
			res := httptest.NewRecorder()

			env.handler.UploadConvertHandler(res, req)

			require.Equal(t, http.StatusAccepted, res.Code)
			var response models.ConversionResponse
			require.NoError(t, json.NewDecoder(res.Body).Decode(&response))
			saved, err := os.ReadFile(filepath.Join(env.uploadsDir, response.ConversionID+"-clip.mov"))
			require.NoError(t, err)
			assert.True(t, content == string(saved), "the saved video differs from the upload")
			assertEmptyDir(t, tempDir)
		})
	}
}

// Only the first of several values counts, as with http.Request.FormValue and FormFile.
func TestUploadConvertHandler_RepeatedParts(t *testing.T) {
	env := newHandlerTestEnv(t)
	req := newFormRequest(t,
		formPart{"videoFile", "first.mov", "first"},
		formPart{name: "targetFormat", content: "mp4"},
		formPart{"videoFile", "second.mov", "second"},
		formPart{name: "targetFormat", content: "mov"},
	)
	req.URL.RawQuery = "quality=fast"
	res := httptest.NewRecorder()

	env.handler.UploadConvertHandler(res, req)

	require.Equal(t, http.StatusAccepted, res.Code)
	active := env.store.Active()
	require.Len(t, active, 1)
	assert.Equal(t, "first-"+active[0].ID[:8]+".mp4", active[0].FileName)
	assert.Equal(t, "fast", active[0].Quality)
	uploads, err := os.ReadDir(env.uploadsDir)
	require.NoError(t, err)
	assert.Len(t, uploads, 1)
}

func TestUploadConvertHandler_RejectedUploadLeavesNothing(t *testing.T) {
	const maxFileSize = 1000
	video := func(size int) formPart { return formPart{"videoFile", "clip.mov", strings.Repeat("x", size)} }
	mp4 := formPart{name: "targetFormat", content: "mp4"}
	const tooLarge = "exceeds maximum allowed size"

	tests := []struct {
		name      string
		video     formPart
		option    formPart
		change    func(env *handlerTestEnv, req *http.Request)
		wantCode  int
		wantError string
	}{
		{"file one byte too large", video(maxFileSize + 1), mp4, nil, http.StatusRequestEntityTooLarge, tooLarge},
		{"file far too large", video(maxFileSize + 2*constants.UploadSizeBuffer), mp4, nil, http.StatusRequestEntityTooLarge, tooLarge},
		{"other part too large", video(10), formPart{name: "x", content: strings.Repeat("x", 2*constants.UploadSizeBuffer)}, nil,
			http.StatusRequestEntityTooLarge, tooLarge},
		{"no format", video(10), formPart{name: "quality", content: "high"}, nil, http.StatusBadRequest, "targetFormat"},
		{"unknown format", video(10), formPart{name: "targetFormat", content: "avi"}, nil, http.StatusBadRequest, "Invalid target format"},
		{"endless format", video(10), formPart{name: "targetFormat", content: strings.Repeat("mp4", 1000)}, nil, http.StatusBadRequest, "too long"},
		{"text instead of a file", formPart{name: "videoFile", content: "text"}, mp4, nil, http.StatusBadRequest, "videoFile"},
		{"cut off", video(maxFileSize), mp4, func(_ *handlerTestEnv, req *http.Request) {
			req.Body = io.NopCloser(io.LimitReader(req.Body, maxFileSize/2))
		}, http.StatusBadRequest, "Failed to parse multipart form"},
		{"cut off at the very end", video(10), mp4, func(_ *handlerTestEnv, req *http.Request) {
			req.Body = io.NopCloser(io.LimitReader(req.Body, req.ContentLength-int64(len("--\r\n"))))
		}, http.StatusBadRequest, "Failed to parse multipart form"},
		{"server stops during the upload", video(10), mp4, func(env *handlerTestEnv, req *http.Request) {
			req.Body = io.NopCloser(&callbackReader{req.Body, env.handler.Converter.Stop})
		}, http.StatusServiceUnavailable, "Server is shutting down"},
	}

	for _, tt := range tests {
		for order, parts := range uploadOrders(tt.video, tt.option) {
			t.Run(tt.name+"/"+order, func(t *testing.T) {
				env := newHandlerTestEnv(t)
				env.handler.Config.MaxFileSize = maxFileSize
				tempDir := useEmptyTempDir(t)
				req := newFormRequest(t, parts...)
				if tt.change != nil {
					tt.change(env, req)
				}
				res := httptest.NewRecorder()

				env.handler.UploadConvertHandler(res, req)

				assert.Equal(t, tt.wantCode, res.Code)
				var response models.ConversionResponse
				require.NoError(t, json.NewDecoder(res.Body).Decode(&response))
				assert.False(t, response.Success)
				assert.Contains(t, response.Error, tt.wantError)
				assert.Empty(t, env.store.Active())
				assertNoUploads(t, env)
				assertEmptyDir(t, tempDir)
			})
		}
	}
}

// An option is kept in memory, so its size must not depend on the client.
func TestUploadConvertHandler_StopsReadingALongOption(t *testing.T) {
	env := newHandlerTestEnv(t)
	req := newFormRequest(t, formPart{name: "targetFormat", content: strings.Repeat("x", constants.UploadSizeBuffer/2)})
	size := req.ContentLength
	unread := req.Body
	res := httptest.NewRecorder()

	env.handler.UploadConvertHandler(res, req)

	assert.Equal(t, http.StatusBadRequest, res.Code)
	rest, err := io.Copy(io.Discard, unread)
	require.NoError(t, err)
	assert.Greater(t, rest, size/2)
}

func TestUploadConvertHandler_RejectsOtherContentTypes(t *testing.T) {
	for contentType, wantError := range map[string]string{
		"":                    "Not a multipart request",
		"application/json":    "Not a multipart request",
		"multipart/form-data": "Missing multipart boundary",
	} {
		t.Run(contentType, func(t *testing.T) {
			env := newHandlerTestEnv(t)
			req := newUploadRequest(t)
			req.Header.Set("Content-Type", contentType)
			res := httptest.NewRecorder()

			env.handler.UploadConvertHandler(res, req)

			assert.Equal(t, http.StatusBadRequest, res.Code)
			assert.Contains(t, res.Body.String(), wantError)
		})
	}
}

func TestUploadConvertHandler_FailedUploadGivesItsPlaceBack(t *testing.T) {
	env := newHandlerTestEnv(t)
	fillQueue(t, env.store, constants.MaxQueuedJobs-1)
	for range 3 {
		req := newUploadRequest(t)
		req.Body = io.NopCloser(io.LimitReader(req.Body, 100))
		res := httptest.NewRecorder()
		env.handler.UploadConvertHandler(res, req)
		assert.Equal(t, http.StatusBadRequest, res.Code)
	}

	res := httptest.NewRecorder()
	env.handler.UploadConvertHandler(res, newUploadRequest(t))

	assert.Equal(t, http.StatusAccepted, res.Code)
}
