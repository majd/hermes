package sap

import (
	"context"
	"testing"
)

func TestNewSignerRejectsNilContext(t *testing.T) {
	var ctx context.Context
	if _, err := NewSigner(ctx, Config{}); err == nil {
		t.Error("nil context accepted")
	}
}
