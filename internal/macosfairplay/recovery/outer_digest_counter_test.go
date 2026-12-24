package recovery

import "testing"

func TestOuterDigestCounterRejectsControl(t *testing.T) {
	if _, ok := outerDigestInitialCounter(0, 0); ok {
		t.Error("invalid control accepted")
	}
}
