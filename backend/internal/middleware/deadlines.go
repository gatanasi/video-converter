package middleware

import (
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gatanasi/video-converter/internal/constants"
)

// Deadlines limits how long a request may wait for its client. It does not limit how long
// the handler works or how long a transfer takes, as long as bytes keep moving:
//   - Every write gets HTTPStallTimeout, on all routes.
//   - A request body must arrive within HTTPRequestBodyTimeout. On uploadPath, every read by
//     the handler gets HTTPStallTimeout instead.
//   - A refusal does not wait for the rest of the body, see refuseRest.
//
// net/http clears the read deadline at the end of the body and the write deadline at the end
// of the response, so nothing carries over to the next request on the connection.
func Deadlines(uploadPath string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn := http.NewResponseController(w)
		body := &watchedBody{ReadCloser: r.Body, conn: conn, ended: r.Body == http.NoBody}

		// Without a body, net/http is already reading to notice a disconnect. A read deadline
		// would then cancel the request.
		if !body.ended {
			// Also for uploads: if the handler answers without reading the body, net/http reads
			// what is left of it, and does not use the body below for that.
			_ = conn.SetReadDeadline(time.Now().Add(constants.HTTPRequestBodyTimeout))
			body.limitReads = r.URL.Path == uploadPath
			r = r.WithContext(r.Context()) // Copy: handlers must not modify the server's request
			r.Body = body
		}
		next.ServeHTTP(&stallLimitedWriter{ResponseWriter: w, conn: conn, body: body}, r)
	})
}

// watchedBody knows whether a request body has ended. With limitReads, it gives every read its own
// deadline.
type watchedBody struct {
	io.ReadCloser
	conn       *http.ResponseController
	limitReads bool
	ended      bool
}

func (b *watchedBody) Read(p []byte) (int, error) {
	if b.limitReads && !b.ended { // See Deadlines: no read deadline once the body has ended
		_ = b.conn.SetReadDeadline(time.Now().Add(constants.HTTPStallTimeout))
	}
	n, err := b.ReadCloser.Read(p)
	b.ended = err != nil
	return n, err
}

// stallLimitedWriter gives every write of a response its own deadline. It leaves out
// io.ReaderFrom on purpose: that would send a whole file as a single write.
type stallLimitedWriter struct {
	http.ResponseWriter
	conn *http.ResponseController
	body *watchedBody
}

// refuseRest is for an answer to a client that may still be sending. It makes net/http answer
// without waiting for the rest, which may never come. It also makes net/http wait a moment before
// it closes the connection, because closing it at once can destroy the answer on its way.
//
// net/http does this when an http.MaxBytesReader reaches its limit and has net/http's own
// ResponseWriter. There is no direct way to ask for it, so this reaches a limit on purpose.
func (w *stallLimitedWriter) refuseRest() {
	_, _ = http.MaxBytesReader(w.ResponseWriter, io.NopCloser(strings.NewReader("x")), 0).Read(make([]byte, 1))
}

func (w *stallLimitedWriter) extendDeadline() {
	_ = w.conn.SetWriteDeadline(time.Now().Add(constants.HTTPStallTimeout))
}

func (w *stallLimitedWriter) WriteHeader(statusCode int) {
	w.extendDeadline()
	// After a success, only the end of the body can be missing, and net/http waits for that
	if statusCode >= http.StatusBadRequest && !w.body.ended {
		w.refuseRest()
	}
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *stallLimitedWriter) Write(p []byte) (int, error) {
	w.extendDeadline()
	return w.ResponseWriter.Write(p)
}

// Flush implements http.Flusher, which the event stream needs.
func (w *stallLimitedWriter) Flush() {
	w.extendDeadline()
	_ = w.conn.Flush()
}

// Unwrap lets http.ResponseController reach the server's own writer.
func (w *stallLimitedWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
