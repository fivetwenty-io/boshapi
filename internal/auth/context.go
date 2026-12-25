package auth

import (
	"context"
	"errors"
	"fmt"
)

// WithContextErr returns err so that it also matches the error of ctx. When
// a context that was canceled with a cause ends a request, net/http returns
// the cause alone, and a caller that checks for context.Canceled would not
// recognize its own cancellation. An error that the end of ctx did not
// bring about is returned as it is.
func WithContextErr(ctx context.Context, err error) error {
	contextErr := ctx.Err()
	if contextErr == nil || errors.Is(err, contextErr) || !errors.Is(err, context.Cause(ctx)) {
		return err
	}

	return fmt.Errorf("%w: %w", contextErr, err)
}
