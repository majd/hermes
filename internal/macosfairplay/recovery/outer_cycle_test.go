package recovery

import "testing"

func TestOuterCycleRejectsNilState(t *testing.T) {
	if applyOuterCycleWithByte(nil, 0) {
		t.Error("nil state accepted")
	}
}
