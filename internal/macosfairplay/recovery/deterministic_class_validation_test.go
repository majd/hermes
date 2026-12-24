package recovery

import (
	"context"
	"testing"
)

func TestRecoveryContextDefaults(t *testing.T) {
	var ctx context.Context
	if recoveryContext(ctx) == nil {
		t.Error("nil context was not defaulted")
	}
}
