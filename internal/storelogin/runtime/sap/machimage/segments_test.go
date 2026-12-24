package machimage

import "testing"

func TestEmptyImageRejectsPointerWrite(t *testing.T) {
	if err := (&Image{}).putPointer(0, 1); err == nil {
		t.Error("out-of-range pointer write accepted")
	}
}
