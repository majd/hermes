package recovery

import "testing"

func TestOuterHookSeedsRejectNilState(t *testing.T) {
	if _, ok := deriveOuterHookSeedsWithCore(nil, 0, nil, 0); ok {
		t.Error("nil hook state accepted")
	}
}
