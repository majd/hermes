package machine

import (
	"context"
	"testing"

	"github.com/majd/hermes/internal/storelogin/runtime/sap/assets"
)

func TestGenerateKBSyncRejectsNilContext(t *testing.T) {
	var ctx context.Context
	if _, err := GenerateKBSync(ctx, assets.Bundle{}, nil, 0); err == nil {
		t.Error("nil context accepted")
	}
}
