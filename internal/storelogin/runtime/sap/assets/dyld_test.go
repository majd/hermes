package assets

import "testing"

func TestValidDyldRange(t *testing.T) {
	if !validDyldRange(10, 2, 8) || validDyldRange(10, 2, 9) {
		t.Error("dyld range misclassified")
	}
}
