package recovery

import "testing"

func TestOuterLane2TransitionGolden(t *testing.T) {
	if got := outerTableLane2NextS0(0, 0, 0, 0); got != 0x5de927cd {
		t.Fatalf("state = %#x", got)
	}
}
