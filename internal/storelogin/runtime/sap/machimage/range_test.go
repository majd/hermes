package machimage

import "testing"

func TestFatArchitectureCountBounds(t *testing.T) {
	if !validFatArchitectureCount(1, 4096) || validFatArchitectureCount(0, 4096) {
		t.Error("architecture count misclassified")
	}
}
