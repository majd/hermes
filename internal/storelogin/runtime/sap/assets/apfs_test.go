package assets

import "testing"

func TestNewAPFSExtractorRejectsEmptyImage(t *testing.T) {
	if _, _, err := newAPFSExtractor(nil, 0); err == nil {
		t.Error("empty APFS image accepted")
	}
}
