package http

import (
	"errors"
	"testing"
)

func TestTransportErrorUnwrap(t *testing.T) {
	cause := errors.New("cause")
	err := &TransportError{Err: cause}
	if !errors.Is(err, cause) || err.Error() == "" {
		t.Error("transport error lost cause")
	}
}
