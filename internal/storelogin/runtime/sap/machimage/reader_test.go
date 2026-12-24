package machimage

import (
	"bytes"
	"testing"
)

func TestReadARM64RejectsEmptyImage(t *testing.T) {
	if _, err := ReadARM64(bytes.NewReader([]byte{1}), 4); err == nil {
		t.Error("truncated image accepted")
	}
}
