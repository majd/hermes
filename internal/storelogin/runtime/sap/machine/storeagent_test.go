package machine

import (
	"context"
	"testing"

	"github.com/majd/hermes/internal/storelogin/runtime/sap/assets"
)

func TestOpenStoreAgentRejectsNilContext(t *testing.T) {
	var ctx context.Context
	if _, _, err := openStoreAgentGlobal(ctx, assets.Bundle{}, nil); err == nil {
		t.Error("nil context accepted")
	}
}
