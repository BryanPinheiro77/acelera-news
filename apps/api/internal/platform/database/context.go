package database

import (
	"context"
	"errors"
)

// WithContextCause adds only the standard context sentinel to an already
// sanitized storage error. It does not expose a driver error or cancel reason.
func WithContextCause(ctx context.Context, sanitized error) error {
	if cause := ctx.Err(); cause != nil {
		return errors.Join(sanitized, cause)
	}
	return sanitized
}
