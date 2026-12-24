package recovery

import "testing"

func TestSelectionSIDBRejectsEmptyContainer(t *testing.T) {
	if _, err := decodeSelectionSIDBContainerWithLayout(nil, currentSIDBLayout{}); err == nil {
		t.Error("empty container accepted")
	}
}
