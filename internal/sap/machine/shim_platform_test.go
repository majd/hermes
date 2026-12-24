package machine

import "testing"

func TestAbortReturnsError(t *testing.T) {
	if err := (&shims{}).abort(); err == nil {
		t.Error("abort succeeded")
	}
}
