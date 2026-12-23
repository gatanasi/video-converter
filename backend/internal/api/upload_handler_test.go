package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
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

	t.Run("file exceeds max size", func(t *testing.T) {
		env := newHandlerTestEnv(t)

		var body bytes.Buffer
		writer := multipart.NewWriter(&body)

		fileWriter, fileErr := writer.CreateFormFile("videoFile", "huge-video.mov")
		assert.NoError(t, fileErr)

		// Create a file larger than MaxFileSize (100 MB in test config)
		// Write 101 MB of data
		largeData := make([]byte, 101*1024*1024)
		_, writeErr := fileWriter.Write(largeData)
		assert.NoError(t, writeErr)

		assert.NoError(t, writer.WriteField("targetFormat", "mp4"))
		assert.NoError(t, writer.Close())

		req := httptest.NewRequest(http.MethodPost, RouteConvertUpload, &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		res := httptest.NewRecorder()

		env.handler.UploadConvertHandler(res, req)

		assert.Equal(t, http.StatusRequestEntityTooLarge, res.Code)

		var payload models.ConversionResponse
		decodeErr := json.NewDecoder(res.Body).Decode(&payload)
		assert.NoError(t, decodeErr)
		assert.False(t, payload.Success)
		assert.Contains(t, payload.Error, "exceeds maximum allowed size")
	})
}

// unreadBody fails the test if anyone reads it.
type unreadBody struct{ t *testing.T }

func (b unreadBody) Read([]byte) (int, error) {
	b.t.Error("the upload was received before it was refused")
	return 0, io.ErrUnexpectedEOF
}

func fillQueue(t *testing.T, store *conversion.Store, places int) {
	t.Helper()
	for i := range places {
		require.NoError(t, store.Enqueue(conversion.Job{ID: fmt.Sprintf("filler-%d", i)}))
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
