package machimage

import "testing"

func TestEmptyImageContainsNoAddress(t *testing.T) {
	if (&Image{}).containsAddress(1) {
		t.Error("empty image contained address")
	}
}
