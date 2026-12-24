package machimage

import (
	"bytes"
	"testing"
)

func TestThreadedRelocationReaders(t *testing.T) {
	if got, err := readULEB(bytes.NewReader([]byte{0x7f})); err != nil || got != 127 {
		t.Fatalf("%d %v", got, err)
	}
	if got, err := readCString(bytes.NewReader([]byte{'x', 0})); err != nil || got != "x" {
		t.Fatalf("%q %v", got, err)
	}
}
