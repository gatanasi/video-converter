package middleware

import (
	"io"
	"net/http"
	"time"

	"github.com/gatanasi/video-converter/internal/constants"
)

// Deadlines limits how long a request may wait for its client. It does not limit how long
// the handler works or how long a transfer takes, as long as bytes keep moving:
//   - Every write gets HTTPStallTimeout, on all routes.
//   - A request body must arrive within HTTPRequestBodyTimeout. On uploadPath, every read by
//     the handler gets HTTPStallTimeout instead.
//
// net/http clears the read deadline at the end of the body and the write deadline at the end
// of the response, so nothing carries over to the next request on the connection.
func Deadlines(uploadPath string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn := http.NewResponseController(w)

		// Without a body, net/http is already reading to notice a disconnect. A read deadline
		// would then cancel the request.
		if r.Body != http.NoBody {
			// Also for uploads: if the handler answers without reading the body, net/http reads
			// what is left of it, and does not use the body below for that.
			_ = conn.SetReadDeadline(time.Now().Add(constants.HTTPRequestBodyTimeout))
			if r.URL.Path == uploadPath {
				r = r.WithContext(r.Context()) // Copy: handlers must not modify the server's request
				r.Body = &stallLimitedBody{ReadCloser: r.Body, conn: conn}
			}
		}
		next.ServeHTTP(&stallLimitedWriter{ResponseWriter: w, conn: conn}, r)
	})
}

// stallLimitedBody gives every read of a request body its own deadline.
type stallLimitedBody struct {
	io.ReadCloser
	conn *http.ResponseController
	done bool
}

func (b *stallLimitedBody) Read(p []byte) (int, error) {
	if !b.done { // See Deadlines: no read deadline once the body has ended
		_ = b.conn.SetReadDeadline(time.Now().Add(constants.HTTPStallTimeout))
	}
	n, err := b.ReadCloser.Read(p)
	b.done = err != nil
	return n, err
}

// stallLimitedWriter gives every write of a response its own deadline. It leaves out
// io.ReaderFrom on purpose: that would send a whole file as a single write.
type stallLimitedWriter struct {
	http.ResponseWriter
	conn *http.ResponseController
}

func (w *stallLimitedWriter) extendDeadline() {
	_ = w.conn.SetWriteDeadline(time.Now().Add(constants.HTTPStallTimeout))
}

func (w *stallLimitedWriter) WriteHeader(statusCode int) {
	w.extendDeadline()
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
