package http

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestUploadBodyEndsItsCopyWhenTheReaderEnds reads a body to the end, as the
// transport does for an upload the director accepts, and checks that the
// goroutine copying the reader has finished and the context hook is gone.
func TestUploadBodyEndsItsCopyWhenTheReaderEnds(t *testing.T) {
	t.Parallel()

	payload := bytes.Repeat([]byte("u"), 100*1024)
	body := newUploadBody(context.Background(), bytes.NewReader(payload), int64(len(payload)))

	got, err := io.ReadAll(body)
	require.NoError(t, err)
	assert.Equal(t, payload, got)

	select {
	case <-body.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the copy goroutine was still running after the reader ended")
	}

	body.finish(context.Background())
	assert.False(t, body.stopAfterFunc(), "finish left the context hook in place")
}

// TestUploadBodyThatIsNeverReadLeavesTheReaderUntouched finishes a body the
// transport never read, as after a dial failure, and checks that finish
// returns at once without starting a copy.
func TestUploadBodyThatIsNeverReadLeavesTheReaderUntouched(t *testing.T) {
	t.Parallel()

	source := &untouchedReader{}
	body := newUploadBody(context.Background(), source, 8)

	body.finish(context.Background())

	_, err := body.Read(make([]byte, 8))
	require.ErrorIs(t, err, errStreamFinished)
	assert.False(t, source.read, "the reader was read although the transport never asked for the body")
}

type untouchedReader struct {
	read bool
}

func (r *untouchedReader) Read([]byte) (int, error) {
	r.read = true

	return 0, io.EOF
}
