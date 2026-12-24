package recovery

import "testing"

func TestOuterLane7MaskGolden(t *testing.T) {
	if got := outerTableLane7Mask(0, 0, 0, 0, 0); got != 0xcac4ea7e {
		t.Fatalf("mask = %#x", got)
	}
}
