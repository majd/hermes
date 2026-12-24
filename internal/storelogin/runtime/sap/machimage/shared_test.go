package machimage

import (
	"io"
	"testing"
)

func TestImageInputReadAtBounds(t *testing.T) {
	input := imageInput{image: &Image{data: []byte{1}}}
	buffer := make([]byte, 2)
	if n, err := input.ReadAt(buffer, 0); n != 1 || err != io.EOF {
		t.Fatalf("%d %v", n, err)
	}
}
