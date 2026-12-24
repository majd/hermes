package assets

import "testing"

func TestDecompressBlockRejectsMethod(t *testing.T) {
	if _, err := decompressBlock([]byte{0}, 0, 1); err == nil {
		t.Error("unknown compression accepted")
	}
}
