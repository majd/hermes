package assets

import "testing"

func TestPadLZFSEStreamsRejectsTrailingBytes(t *testing.T) {
	if _, err := padLZFSEStreams([]byte{1}); err == nil {
		t.Error("trailing bytes accepted")
	}
}
