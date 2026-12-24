package recovery

import "testing"

func TestOuterDigestRejectsNilState(t *testing.T) {
	if applyOuterDigestAtHardwareBase(nil, nil, nil, 0) {
		t.Error("nil digest accepted")
	}
}
