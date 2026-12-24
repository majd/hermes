package machine

import (
	"context"
	"testing"

	"github.com/majd/hermes/internal/storelogin/runtime/sap/assets"
)

func TestOpenFairPlayRuntimeRejectsNilContext(t *testing.T) {
	var ctx context.Context
	if _, err := OpenFairPlayRuntime(ctx, assets.Bundle{}, nil); err == nil {
		t.Error("nil context accepted")
	}
}
