package fairplay

import "testing"

func TestValidMutationRanges(t *testing.T) {
	if !validMutationRanges(0, 4, 8, 8) || validMutationRanges(1, 4, 9, 8) {
		t.Error("range validation failed")
	}
}
