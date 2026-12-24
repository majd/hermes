package fairplayiokit

import "testing"

func TestUnsupportedIOAESKey(t *testing.T) {
	if err := unsupportedIOAESKey(nil); err == nil {
		t.Error("empty key accepted")
	}
}
