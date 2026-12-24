package fairplay

import "testing"

func TestPageFoldDeterministic(t *testing.T) {
	input := [16]byte{1}
	got := pageFold(input)
	if got == input || got == ([16]byte{}) {
		t.Errorf("pageFold() = %x", got)
	}
}
