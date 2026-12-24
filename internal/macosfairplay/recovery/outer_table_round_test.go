package recovery

import "testing"

func TestOuterRoundRejectsNilState(t *testing.T) {
	if validOuterRoundState(nil, nil) {
		t.Error("nil round state accepted")
	}
}
