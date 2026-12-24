package emulator

import (
	"context"
	"testing"

	storeprofile "github.com/majd/hermes/internal/storelogin/runtime/store/profile"
)

func TestRuntimeInputsRejectsNilContext(t *testing.T) {
	var ctx context.Context
	if _, _, err := runtimeInputs(ctx, nil, storeprofile.Data{}); err == nil {
		t.Error("nil context accepted")
	}
}
