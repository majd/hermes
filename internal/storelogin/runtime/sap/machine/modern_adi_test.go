package machine

import (
	"context"
	"testing"

	"github.com/majd/hermes/internal/storelogin/runtime/sap/assets"
)

func TestOpenModernADIRejectsEmptyIdentifier(t *testing.T) {
	if _, err := OpenModernADI(context.Background(), assets.Bundle{}, nil, nil); err == nil {
		t.Error("empty identifier accepted")
	}
}
