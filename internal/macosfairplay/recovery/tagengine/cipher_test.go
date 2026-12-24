package tagengine

import (
	"context"
	"testing"
)

func TestTransformConstructorStateRejectsContext(t *testing.T) {
	var state [256]byte
	var ctx context.Context
	if err := transformConstructorState(ctx, &state); err == nil {
		t.Error("nil context accepted")
	}
}
