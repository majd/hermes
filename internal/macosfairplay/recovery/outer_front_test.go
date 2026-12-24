package recovery

import "testing"

func TestOuterFrontRejectsNilState(t *testing.T) {
	if applyOuterFront(nil, 0, nil, 0, 0, nil) {
		t.Error("nil front state accepted")
	}
}
