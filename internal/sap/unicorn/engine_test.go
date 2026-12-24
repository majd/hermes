package unicorn

import (
	"context"
	"testing"
)

func TestNewRejectsNilContext(t *testing.T) {
	var ctx context.Context
	if _, err := New(ctx); err == nil {
		t.Error("nil context accepted")
	}
}
