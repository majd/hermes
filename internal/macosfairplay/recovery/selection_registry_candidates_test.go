package recovery

import "testing"

func TestSelectionSourceLayoutsRejectsEmptyInput(t *testing.T) {
	if _, err := selectionSourceLayouts(nil); err == nil {
		t.Error("empty source accepted")
	}
}
