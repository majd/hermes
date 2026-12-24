package recovery

import "testing"

func TestOuterPostRoundRejectsNilState(t *testing.T) {
	seed := uint32(0)
	if applyOuterPostRoundWithSeed(nil, 0, nil, &seed) {
		t.Error("nil post-round state accepted")
	}
}
