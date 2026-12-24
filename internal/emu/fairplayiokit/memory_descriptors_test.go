package fairplayiokit

import "testing"

func TestByteHelpers(t *testing.T) {
	if got := bytesRepeat(7, 3); len(got) != 3 || bytesIndexByte(got, 7) != 0 || bytesIndexByte(got, 8) != -1 {
		t.Fatalf("unexpected bytes %v", got)
	}
}
