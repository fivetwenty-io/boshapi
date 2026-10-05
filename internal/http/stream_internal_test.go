package http

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// failingBody is a response body whose Read fails with err.
type failingBody struct{ err error }

func (f failingBody) Read([]byte) (int, error) { return 0, f.err }
func (f failingBody) Close() error             { return nil }

var (
	errResetByPeer  = errors.New("read tcp 10.0.0.1:443: connection reset by peer")
	errShutdownCall = errors.New("the process is shutting down")
)

func readFailure(ctx context.Context, err error) error {
	body := &streamBody{
		body:    failingBody{err: err},
		ctx:     ctx,
		method:  "GET",
		path:    "/resources/abc",
		baseURL: "https://director.example.com",
	}

	_, readErr := body.Read(make([]byte, 8))

	return readErr
}

func TestStreamBodyLabelsOnlyTheContextsOwnErrorAsEnded(t *testing.T) {
	t.Parallel()

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	expired, expire := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer expire()

	caused, cancelCause := context.WithCancelCause(context.Background())
	cancelCause(errShutdownCall)

	tests := map[string]struct {
		ctx       context.Context //nolint:containedctx // the table holds one context per case
		err       error
		want      []string
		wantNot   []string
		wantMatch error
	}{
		"the read ended with the cancellation": {
			ctx: cancelled, err: context.Canceled,
			want:      []string{"context was cancelled"},
			wantMatch: context.Canceled,
		},
		"the read ended with the deadline": {
			ctx: expired, err: context.DeadlineExceeded,
			want:      []string{"context deadline passed"},
			wantMatch: context.DeadlineExceeded,
		},
		"the read ended with the cancellation cause": {
			ctx: caused, err: errShutdownCall,
			want:      []string{"context was cancelled"},
			wantMatch: errShutdownCall,
		},
		"a reset came before the cancellation": {
			ctx: cancelled, err: errResetByPeer,
			want:      []string{"connection reset by peer", "connection broke or stalled"},
			wantNot:   []string{"was cancelled", "deadline passed"},
			wantMatch: errResetByPeer,
		},
		"a truncated body came before the deadline": {
			ctx: expired, err: io.ErrUnexpectedEOF,
			want:      []string{"unexpected EOF", "connection broke or stalled"},
			wantNot:   []string{"was cancelled", "deadline passed"},
			wantMatch: io.ErrUnexpectedEOF,
		},
		"a reset with a live context": {
			ctx: context.Background(), err: errResetByPeer,
			want:      []string{"connection broke or stalled"},
			wantNot:   []string{"was cancelled", "deadline passed"},
			wantMatch: errResetByPeer,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := readFailure(test.ctx, test.err)
			require.Error(t, err)
			require.ErrorIs(t, err, test.wantMatch)

			for _, text := range test.want {
				assert.Contains(t, err.Error(), text)
			}

			for _, text := range test.wantNot {
				assert.False(t, strings.Contains(err.Error(), text), "%q must not label this error", text)
			}
		})
	}
}
