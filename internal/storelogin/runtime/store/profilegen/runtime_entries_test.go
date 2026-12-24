package profilegen

import "testing"

func TestMainEntryOffsetRejectsEmptyImage(t *testing.T) {
	if _, err := mainEntryOffset(nil); err == nil {
		t.Error("empty image accepted")
	}
}
