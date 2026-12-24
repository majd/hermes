package emulator

import "testing"

func TestSipRoundChangesState(t *testing.T) {
	state := [4]uint64{1, 2, 3, 4}
	sipRound(&state)
	if state == [4]uint64{1, 2, 3, 4} {
		t.Error("SipHash state unchanged")
	}
}
