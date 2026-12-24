package tagengine

import "testing"

func TestMixStepChangesState(t *testing.T) {
	var state [256]byte
	mixStep(&state, 1)
	if state == [256]byte{} {
		t.Error("mixer did not change state")
	}
}
