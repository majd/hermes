package recovery

import "testing"

func TestSelectionSourceRejectsNilState(t *testing.T) {
	if _, err := selectionSourceFromOuterState(nil, 1); err == nil {
		t.Error("nil state accepted")
	}
}
