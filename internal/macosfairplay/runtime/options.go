package macosruntime

import (
	"context"
	"errors"
	"io"

	"github.com/majd/hermes/internal/macosfairplay/fairplay"
)

type Options struct {
	InputPath  string
	OutputPath string
	Progress   io.Writer
}

type EnrollmentNotFoundError struct {
	Selector string
}

// StateError reports that SIDB state cannot recover the IPA's enrollment.
// Callers may refresh cached state and retry without repeating a failed IPA
// write or decryption operation.
type StateError struct {
	Err error
}

func (e *StateError) Error() string { return e.Err.Error() }
func (e *StateError) Unwrap() error { return e.Err }

// IsStateError reports whether decryption stopped before touching the output
// because the supplied SIDB could not recover every required enrollment.
func IsStateError(err error) bool {
	var stateErr *StateError
	return errors.As(err, &stateErr)
}

func (e *EnrollmentNotFoundError) Error() string {
	return "no matching macOS FairPlay enrollment for IPA selector " + e.Selector +
		"; authenticate with the Apple Account that owns this app, then retry"
}

// DecryptWithState decrypts with caller-owned SIDB and machine bytes that
// exist only for the current process. It does not read or write macOS fpsd.
func DecryptWithState(ctx context.Context, options Options, sidb, hardware []byte) (*fairplay.DecryptResult, error) {
	return decryptWithState(ctx, options, sidb, hardware)
}
