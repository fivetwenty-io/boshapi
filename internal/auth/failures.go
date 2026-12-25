package auth

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
)

// Failures lets callers that wait their turn for the same authentication
// share one failure. Without it, each caller in line would send a request of
// its own to a server that has just refused the one before, one after the
// other. A caller takes a Mark before it waits, and once its turn comes, asks
// Since whether an attempt failed in the meantime. A caller that arrives
// after a failure tries again. The zero value is ready to use.
type Failures struct {
	last atomic.Pointer[Failure]
}

// Failure is one failed attempt.
type Failure struct {
	err error
	// single is true when the attempt was made without retries.
	single bool
}

// Mark returns the last failure so far, for Since to compare with.
func (f *Failures) Mark() *Failure {
	return f.last.Load()
}

// Since returns the error of an attempt that failed after mark was taken, or
// nil when there is none. A caller that allows retries does not take the
// failure of an attempt that made none.
func (f *Failures) Since(ctx context.Context, mark *Failure) error {
	last := f.last.Load()
	if last == mark || (last.single && !boshapi.RetriesDisabled(ctx)) {
		return nil
	}

	return last.err
}

// Record keeps err for the callers that wait, unless the context of the
// caller that made the attempt has ended, because that says nothing about
// the attempts of the others.
func (f *Failures) Record(ctx context.Context, err error) {
	deadline, ok := ctx.Deadline()
	if ctx.Err() != nil || (ok && !time.Now().Before(deadline)) {
		return
	}

	f.last.Store(&Failure{err: err, single: boshapi.RetriesDisabled(ctx)})
}
