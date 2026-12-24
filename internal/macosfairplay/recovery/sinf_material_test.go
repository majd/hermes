package recovery

import "testing"

func TestCurrentSINFModelKeyMask(t *testing.T) {
	if got := currentSINFModelKeyFromPrecursor([16]byte{}); got[0] != 0x1b || got[15] != 0x1b {
		t.Fatalf("unexpected key %x", got)
	}
}
