package assets

import (
	"bytes"
	"testing"
)

func TestReadDyldCString(t *testing.T) {
	if got, err := readDyldCString(bytes.NewReader([]byte{'x', 0}), 2, 0); err != nil || got != "x" {
		t.Fatalf("%q %v", got, err)
	}
}
