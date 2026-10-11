package http

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// ErrStreamBodyInvalid is returned, before anything is sent, for a streamed
// body that has no reader or no positive size.
var ErrStreamBodyInvalid = errors.New("streamed body is not valid")

// PostStream performs a POST whose body is read from body as it is sent, for
// an upload that may be gigabytes long. The body is never held in memory, and
// it goes out with the given content type and a Content-Length of size, as
// bosh-cli sends a local tarball. The caller keeps ownership
// of body and closes it.
//
// The request goes through the stream client, so HTTPTimeout bounds only the
// wait for the response headers after the body is written, and ctx bounds
// the whole upload. A reader cannot be replayed, so the request is sent at
// most once: it is never retried, whatever failed, and a 401 does not
// trigger the token refresh and resend that other requests get. The failure
// is returned for the caller to act on. A zero or negative size, or a nil
// body, returns an error wrapping ErrStreamBodyInvalid.
func (c *Client) PostStream(
	ctx context.Context, path string, query url.Values, contentType string, body io.Reader, size int64,
) (*Response, error) {
	if body == nil || size <= 0 {
		return nil, fmt.Errorf("%w: POST %s needs a reader and a size above zero, and got size %d; nothing was sent",
			ErrStreamBodyInvalid, path, size)
	}

	return c.Do(ctx, &Request{
		Method:      http.MethodPost,
		Path:        path,
		Query:       query,
		ContentType: contentType,
		Stream:      body,
		StreamSize:  size,
	})
}
