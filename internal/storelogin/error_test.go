package storelogin

import (
	"errors"
	"testing"
)

func TestErrorUnwrap(t *testing.T) {
	cause := errors.New("cause")
	wrapped := NewErrorWithMetadata(cause, nil)
	if !errors.Is(wrapped, cause) {
		t.Error("cause was lost")
	}
}
