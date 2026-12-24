package recovery

import "testing"

func TestOuterTableScheduleBounds(t *testing.T) {
	if _, ok := outerTableIndexes(outerTableWords); ok {
		t.Error("out-of-range base accepted")
	}
}
