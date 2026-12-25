package http

import (
	"fmt"
	"io"
	"sync/atomic"
	"time"
)

// maxErrorBody is the most of an error answer's body that the client reads
// to build an APIError. A director's JSON error is far smaller, and the
// description is cut to maxErrorDescription, or to maxDiffErrorDescription,
// after the credentials are hidden. Reading more than the description keeps
// matters, because a token that straddles the cut would otherwise survive in
// part.
const maxErrorBody = 128 * 1024

// bodyTimeoutError reports a body that stopped arriving. It implements
// net.Error, as the timeouts of net/http do.
type bodyTimeoutError struct {
	window time.Duration
}

func (e *bodyTimeoutError) Error() string {
	return fmt.Sprintf("the whole body did not arrive within %s of the response headers", e.window)
}

// Timeout reports true, so the failure counts as a timeout.
func (e *bodyTimeoutError) Timeout() bool { return true }

// Temporary reports true, because a later request may get its whole body.
func (e *bodyTimeoutError) Temporary() bool { return true }

// readBounded reads at most limit bytes of body and gives up once window has
// passed, or 60 seconds when window is not above zero. Closing the body is
// what ends a Read that blocks, so the body is closed when the time is up. It
// returns the bytes that arrived along with any error.
func readBounded(body io.ReadCloser, limit int64, window time.Duration) ([]byte, error) {
	if window <= 0 {
		window = defaultRequestWindow
	}

	var expired atomic.Bool

	timer := time.AfterFunc(window, func() {
		expired.Store(true)

		_ = body.Close()
	})
	defer timer.Stop()

	data, err := io.ReadAll(io.LimitReader(body, limit))

	switch {
	case err == nil:
		return data, nil
	case expired.Load():
		return data, &bodyTimeoutError{window: window}
	default:
		return data, fmt.Errorf("reading the body: %w", err)
	}
}

// readErrorBody returns what arrives within window of the body of an answer
// that is not a success, up to maxErrorBody bytes. A body that breaks off or
// stalls only shortens the description in the error, so the read error is not
// reported.
func readErrorBody(body io.ReadCloser, window time.Duration) []byte {
	data, _ := readBounded(body, maxErrorBody, window)

	return data
}
