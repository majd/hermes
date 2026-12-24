package recovery

import "testing"

func TestAdvanceSelectionStateChangesState(t *testing.T) {
	var state [16]byte
	advanceSelectionState(&state, make([]byte, 16))
	if state == [16]byte{} {
		t.Error("state did not advance")
	}
}
