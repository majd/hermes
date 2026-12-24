package recovery

import "testing"

func TestOuterPendingS2Golden(t *testing.T) {
	if got := outerTablePendingS2(0, 0, 0, 0); got != 0x739060ae {
		t.Fatalf("pending state = %#x", got)
	}
}
