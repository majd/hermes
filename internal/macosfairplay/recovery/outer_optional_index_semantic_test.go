package recovery

import "testing"

func TestOuterOptionalIndexDomain(t *testing.T) {
	if outerOptionalFirstIndex(0) >= outerWriterSeedStates {
		t.Error("optional index exceeds domain")
	}
}
