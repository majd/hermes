package recovery

import "testing"

func TestOuterPreRoundRejectsNilState(t *testing.T) {
	if applyOuterPreRound(nil, 0, nil) {
		t.Error("nil pre-round state accepted")
	}
}
