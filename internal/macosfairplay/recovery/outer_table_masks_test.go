package recovery

import "testing"

func TestOuterBooleanMaskEmpty(t *testing.T) {
	if outerBooleanMask(nil, nil) != 0 {
		t.Error("empty mask was nonzero")
	}
}
