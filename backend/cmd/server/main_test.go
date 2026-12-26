package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gatanasi/video-converter/internal/api"
	"github.com/gatanasi/video-converter/internal/constants"
	"github.com/gatanasi/video-converter/internal/conversion"
	"github.com/gatanasi/video-converter/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests in this file run in synctest bubbles: the clock is fake, so they exercise the
// real timeouts without waiting for them. That needs in-memory connections, because a
// goroutine blocked on a socket stops the fake clock.

// pipeListener is a net.Listener for in-memory connections.
type pipeListener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conns:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *pipeListener) Addr() net.Addr { return &net.TCPAddr{} }

func (l *pipeListener) dial() (net.Conn, error) {
	client, server := net.Pipe()
	select {
	case l.conns <- server:
		return client, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

const maxFileSize = 2 << 20

type testServer struct {
	*appServer
	listener  *pipeListener
	client    *http.Client
	converter *conversion.VideoConverter
	conf      models.Config
}

// startServer runs the real server in the current bubble. A nil handler means the real API.
func startServer(t *testing.T, handler http.Handler) *testServer {
	t.Helper()
	dir := t.TempDir()
	conf := models.Config{
		MaxFileSize:  maxFileSize,
		UploadsDir:   filepath.Join(dir, "uploads"),
		ConvertedDir: filepath.Join(dir, "converted"),
		WorkerCount:  1,
	}
	require.NoError(t, os.Mkdir(conf.UploadsDir, 0o755))
	require.NoError(t, os.Mkdir(conf.ConvertedDir, 0o755))

	store := conversion.NewStore()
	converter := conversion.NewVideoConverter(conf.WorkerCount, conf.ReverseMemoryLimit, store)
	if handler == nil {
		mux := http.NewServeMux()
		api.NewHandler(conf, converter, store).SetupRoutes(mux)
		handler = mux
	}

	listener := &pipeListener{conns: make(chan net.Conn), closed: make(chan struct{})}
	transport := &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
		return listener.dial()
	}}
	server := newServer(handler)
	served := make(chan struct{})
	go func() {
		defer close(served)
		_ = server.Serve(listener)
	}()
	t.Cleanup(func() {
		transport.CloseIdleConnections()
		_ = server.Close()
		<-served
		time.Sleep(time.Second) // net/http lingers for 500ms after it cuts off a request body
	})
	return &testServer{server, listener, &http.Client{Transport: transport}, converter, conf}
}

// steadyReader returns up to chunk bytes at a time, with a pause before each read.
type steadyReader struct {
	io.Reader
	chunk int
	pause time.Duration
}

func (r steadyReader) Read(p []byte) (int, error) {
	time.Sleep(r.pause)
	return r.Reader.Read(p[:min(len(p), r.chunk)])
}

func uploadBody(t *testing.T, size int) (body *bytes.Buffer, contentType string) {
	t.Helper()
	body = &bytes.Buffer{}
	form := multipart.NewWriter(body)
	require.NoError(t, form.WriteField("targetFormat", "mp4"))
	file, err := form.CreateFormFile("videoFile", "clip.mov")
	require.NoError(t, err)
	_, err = file.Write(make([]byte, size))
	require.NoError(t, err)
	require.NoError(t, form.Close())
	return body, form.FormDataContentType()
}

func TestServer_SlowUploadIsNotCutOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server := startServer(t, nil)
		body, contentType := uploadBody(t, 1<<20)

		start := time.Now()
		res, err := server.client.Post("http://server"+api.RouteConvertUpload, contentType,
			steadyReader{body, 32 << 10, 30 * time.Second})
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()

		assert.Equal(t, http.StatusAccepted, res.StatusCode)
		assert.Greater(t, time.Since(start), 15*time.Minute, "the upload was not slow enough to prove anything")
	})
}

func TestServer_SlowDownloadIsNotCutOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server := startServer(t, nil)
		const size = 1 << 20
		require.NoError(t, os.WriteFile(filepath.Join(server.conf.ConvertedDir, "clip.mp4"), make([]byte, size), 0o600))

		start := time.Now()
		res, err := server.client.Get("http://server" + api.RouteDownload + "clip.mp4")
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		received, err := io.Copy(io.Discard, steadyReader{res.Body, 32 << 10, 30 * time.Second})

		require.NoError(t, err)
		assert.EqualValues(t, size, received)
		assert.Greater(t, time.Since(start), 15*time.Minute, "the download was not slow enough to prove anything")
	})
}

// /api/videos/drive waits for Google before it answers.
func TestServer_SlowHandlerCanStillAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server := startServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			time.Sleep(constants.DriveAPIDownloadTimeout)
			assert.NoError(t, r.Context().Err(), "the request was cancelled while the handler was working")
			_, _ = io.WriteString(w, "done")
		}))

		res, err := server.client.Post("http://server"+api.RouteConvertFromDrive, "application/json", strings.NewReader("{}"))
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		answer, err := io.ReadAll(res.Body)

		require.NoError(t, err)
		assert.Equal(t, "done", string(answer))
	})
}

// A client that stops moving bytes, or sends a small request very slowly, is disconnected.
func TestServer_DisconnectsStalledClients(t *testing.T) {
	const partialUpload = "POST " + api.RouteConvertUpload + " HTTP/1.1\r\nHost: server\r\n" +
		"Content-Type: multipart/form-data; boundary=x\r\nContent-Length: 1000000\r\n\r\n--x\r\n"
	const jsonHeader = "POST " + api.RouteConvertFromDrive + " HTTP/1.1\r\nHost: server\r\n" +
		"Content-Type: application/json\r\nContent-Length: 1000\r\n\r\n"

	tests := []struct {
		name  string
		send  string
		drip  bool // keep sending one byte every 5 seconds
		limit time.Duration
	}{
		{"Unfinished headers", "GET / HTTP/1.1\r\nHost: server\r\nX-Slow: ", true, constants.HTTPReadHeaderTimeout},
		{"Dripped JSON body", jsonHeader, true, constants.HTTPRequestBodyTimeout},
		{"Stalled upload", partialUpload, false, constants.HTTPStallTimeout},
		// The handler refuses these without reading the body. net/http then waits for the body.
		{"Upload with a wrong method", "GET " + api.RouteConvertUpload + " HTTP/1.1\r\nHost: server\r\n" +
			"Content-Length: 10\r\n\r\n", false, constants.HTTPRequestBodyTimeout},
		{"Upload that is not a form", "POST " + api.RouteConvertUpload + " HTTP/1.1\r\nHost: server\r\n" +
			"Content-Type: text/plain\r\nTransfer-Encoding: chunked\r\n\r\n", false, constants.HTTPRequestBodyTimeout},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				server := startServer(t, nil)
				conn, err := server.listener.dial()
				require.NoError(t, err)
				defer func() { _ = conn.Close() }()

				start := time.Now()
				sent := make(chan struct{})
				go func() {
					defer close(sent)
					_, err := io.WriteString(conn, tt.send)
					for err == nil && tt.drip {
						time.Sleep(5 * time.Second)
						_, err = io.WriteString(conn, " ")
					}
				}()
				_, _ = io.Copy(io.Discard, conn) // Returns when the server closes the connection

				elapsed := time.Since(start)
				<-sent

				assert.InDelta(t, tt.limit.Seconds(), elapsed.Seconds(), 1)
			})
		})
	}

	t.Run("Stalled download", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			server := startServer(t, nil)
			const size = 1 << 20
			require.NoError(t, os.WriteFile(filepath.Join(server.conf.ConvertedDir, "clip.mp4"), make([]byte, size), 0o600))

			res, err := server.client.Get("http://server" + api.RouteDownload + "clip.mp4")
			require.NoError(t, err)
			defer func() { _ = res.Body.Close() }()
			time.Sleep(constants.HTTPStallTimeout + time.Second)

			received, err := io.Copy(io.Discard, res.Body)
			assert.Error(t, err)
			assert.Less(t, received, int64(size))
		})
	})
}

// The server often refuses a request while the client is still sending it. The answer must not wait
// for the rest, and must still arrive.
func TestServer_AnswersBeforeTheBodyEnds(t *testing.T) {
	video, videoType := uploadBody(t, maxFileSize+1)
	form, formType := uploadBody(t, maxFileSize+constants.UploadSizeBuffer)
	formWithoutVideo := strings.Replace(form.String(), "videoFile", "unknown", 1) // Only the limit of the whole form applies

	tests := []struct {
		name, route, contentType, body string
		status                         int
	}{
		{"video", api.RouteConvertUpload, videoType, video.String(), http.StatusRequestEntityTooLarge},
		{"form", api.RouteConvertUpload, formType, formWithoutVideo, http.StatusRequestEntityTooLarge},
		{"JSON", api.RouteConvertFromDrive, "application/json",
			strings.Repeat(" ", constants.MaxJSONRequestSize+1), http.StatusBadRequest},
		{"unread body", api.RouteListFiles, "text/plain", "x", http.StatusMethodNotAllowed},
	}

	// In both cases, the end of the body never arrives
	framings := []struct {
		name    string
		headers func(size int) string
	}{
		{"chunked", func(size int) string {
			return fmt.Sprintf("Transfer-Encoding: chunked\r\n\r\n%x\r\n", size)
		}},
		{"as nginx sends it", func(size int) string {
			return fmt.Sprintf("Connection: close\r\nContent-Length: %d\r\n\r\n", size+1)
		}},
	}

	for _, tt := range tests {
		for _, framing := range framings {
			t.Run(tt.name+" "+framing.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					server := startServer(t, nil)
					conn, err := server.listener.dial()
					require.NoError(t, err)
					sent := make(chan struct{})
					defer func() {
						_ = conn.Close()
						<-sent
					}()

					start := time.Now()
					go func() {
						defer close(sent)
						_, _ = fmt.Fprintf(conn, "POST %s HTTP/1.1\r\nHost: server\r\nContent-Type: %s\r\n%s%s",
							tt.route, tt.contentType, framing.headers(len(tt.body)), tt.body)
					}()
					answer := bufio.NewReader(conn)
					res, err := http.ReadResponse(answer, nil)
					require.NoError(t, err)
					defer func() { _ = res.Body.Close() }()

					assert.Equal(t, tt.status, res.StatusCode)
					assert.True(t, res.Close, "the answer has no Connection: close")
					_, err = io.Copy(io.Discard, res.Body)
					require.NoError(t, err)
					assert.Zero(t, time.Since(start))

					// If the server closed at once, a client that still sends could lose the answer
					_, err = answer.ReadByte()
					assert.ErrorIs(t, err, io.EOF)
					assert.NotZero(t, time.Since(start), "the connection was closed at once")
				})
			})
		}
	}
}

func TestServer_KeepsConnectionAfterTheBodyEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server := startServer(t, nil)

		res, err := server.client.Post("http://server"+api.RouteConvertFromDrive, "application/json", strings.NewReader("{}"))
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()

		assert.Equal(t, http.StatusBadRequest, res.StatusCode)
		assert.False(t, res.Close, "a refusal closed the connection of a client that had sent everything")
	})
}

func TestServer_EventStreamStaysOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server := startServer(t, nil)
		res, err := server.client.Get("http://server" + api.RouteActiveConversionsStream)
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()

		start := time.Now()
		lines := bufio.NewScanner(res.Body)
		for time.Since(start) < time.Hour && lines.Scan() {
		}
		assert.NoError(t, lines.Err())
		assert.GreaterOrEqual(t, time.Since(start), time.Hour, "the stream ended early")
	})
}

func TestShutdown_EndsEventStreamsPromptly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server := startServer(t, nil)
		res, err := server.client.Get("http://server" + api.RouteActiveConversionsStream)
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		streamEnd := make(chan error)
		go func() {
			_, err := io.Copy(io.Discard, res.Body)
			streamEnd <- err
		}()
		synctest.Wait() // The client has read everything so far and waits for the next event

		start := time.Now()
		shutdown(server.appServer, server.converter)

		assert.Less(t, time.Since(start), time.Second)
		assert.NoError(t, <-streamEnd, "the stream was cut off instead of ended")
	})
}

func TestShutdown_TellsClientsThatTheirJobsFailed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server := startServer(t, nil)
		body, contentType := uploadBody(t, 1<<10)
		upload, err := server.client.Post("http://server"+api.RouteConvertUpload, contentType, body)
		require.NoError(t, err)
		require.Equal(t, http.StatusAccepted, upload.StatusCode)
		_ = upload.Body.Close()
		stream, err := server.client.Get("http://server" + api.RouteActiveConversionsStream)
		require.NoError(t, err)
		defer func() { _ = stream.Body.Close() }()
		received := make(chan string)
		go func() {
			events, _ := io.ReadAll(stream.Body)
			received <- string(events)
		}()
		synctest.Wait()

		shutdown(server.appServer, server.converter)

		assert.Contains(t, <-received, "the server is shutting down")
	})
}

// A transfer that outlasts the timeout is cut off. It must not end the process with an error.
func TestShutdown_TimeoutCutsOffRemainingTransfers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server := startServer(t, nil)
		require.NoError(t, os.WriteFile(filepath.Join(server.conf.ConvertedDir, "clip.mp4"), make([]byte, 1<<20), 0o600))
		res, err := server.client.Get("http://server" + api.RouteDownload + "clip.mp4")
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()

		start := time.Now()
		shutdown(server.appServer, server.converter)

		assert.InDelta(t, constants.ShutdownTimeout.Seconds(), time.Since(start).Seconds(), 1)
		_, err = io.Copy(io.Discard, res.Body)
		assert.Error(t, err)
	})
}

// A handler that was cut off still has to remove its files. The process must not exit before.
func TestShutdown_WaitsForHandlersThatWereCutOff(t *testing.T) {
	for name, tt := range map[string]struct {
		cleanup      time.Duration
		wantFinished bool
		wantDuration time.Duration
	}{
		"handler that cleans up": {time.Second, true, constants.ShutdownTimeout + time.Second},
		"handler that is stuck":  {time.Hour, false, constants.ShutdownTimeout + constants.HandlerExitTimeout},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var logs bytes.Buffer
				original := log.Writer()
				log.SetOutput(&logs)
				t.Cleanup(func() { log.SetOutput(original) })
				var finished atomic.Bool
				server := startServer(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
					_, err := io.Copy(io.Discard, r.Body)
					assert.Error(t, err)
					time.Sleep(tt.cleanup)
					finished.Store(true)
				}))
				conn, err := server.listener.dial()
				require.NoError(t, err)
				defer func() { _ = conn.Close() }()
				_, err = io.WriteString(conn, "POST "+api.RouteConvertUpload+" HTTP/1.1\r\nHost: server\r\nContent-Length: 1000000\r\n\r\n")
				require.NoError(t, err)
				synctest.Wait() // The handler is reading the body

				start := time.Now()
				shutdown(server.appServer, server.converter)

				assert.Equal(t, tt.wantFinished, finished.Load())
				assert.InDelta(t, tt.wantDuration.Seconds(), time.Since(start).Seconds(), 0.5)
				assert.Equal(t, !tt.wantFinished, strings.Contains(logs.String(), "1 request handler(s) still running"), logs.String())
				time.Sleep(tt.cleanup) // A goroutine must not outlive its bubble
			})
		})
	}
}

// Starting the server twice must not remove the files that the first process is working on.
func TestStart_RemovesLeftoversOnlyIfThePortIsFree(t *testing.T) {
	conf := models.Config{UploadsDir: t.TempDir(), ConvertedDir: t.TempDir()}
	upload := filepath.Join(conf.UploadsDir, conversion.InputFileName(uuid.NewString(), "clip.mov"))
	require.NoError(t, os.WriteFile(upload, []byte("video"), 0o600))
	converter := conversion.NewVideoConverter(1, 0, conversion.NewStore())
	t.Cleanup(converter.Stop)

	other, err := net.Listen("tcp", ":0")
	require.NoError(t, err)
	defer func() { _ = other.Close() }()
	_, conf.Port, err = net.SplitHostPort(other.Addr().String())
	require.NoError(t, err)
	_, err = start(conf, converter)
	require.Error(t, err)
	assert.FileExists(t, upload)

	conf.Port = "0" // Any free port
	listener, err := start(conf, converter)
	require.NoError(t, err)
	require.NoError(t, listener.Close())
	assert.NoFileExists(t, upload)
}

// A job can wait in the queue for longer than converted files are kept.
func TestCleanupFiles_KeepsOldUploads(t *testing.T) {
	conf := models.Config{UploadsDir: t.TempDir(), ConvertedDir: t.TempDir()}
	upload, converted := filepath.Join(conf.UploadsDir, "clip.mov"), filepath.Join(conf.ConvertedDir, "clip.mp4")
	old := time.Now().Add(-2 * constants.FileMaxAge)
	for _, path := range []string{upload, converted} {
		require.NoError(t, os.WriteFile(path, []byte("video"), 0o600))
		require.NoError(t, os.Chtimes(path, old, old))
	}

	cleanupFiles(conf)

	assert.FileExists(t, upload)
	assert.NoFileExists(t, converted)
}
