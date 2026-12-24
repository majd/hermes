package recovery

import (
	"context"
	"testing"
)

func TestTaggedSelectionRejectsEmptyInput(t *testing.T) {
	if _, err := authenticateTaggedSelection(context.Background(), nil, nil, nil, nil, 0, 0, 0, nil); err == nil {
		t.Error("empty selection accepted")
	}
}
