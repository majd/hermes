package fairplay

import "testing"

func TestHashCodePageRejectsUnknownHash(t *testing.T) {
	if _, err := hashCodePage(0xff, nil); err == nil {
		t.Error("unknown hash accepted")
	}
}
