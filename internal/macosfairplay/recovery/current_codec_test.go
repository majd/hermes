package recovery

import "testing"

func TestCurrentFairPlayByteMaskIsReversible(t *testing.T) {
	if applyCurrentFairPlayByteMask(applyCurrentFairPlayByteMask(7)) != 7 {
		t.Error("mask is not reversible")
	}
}
