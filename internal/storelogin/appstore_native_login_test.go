package storelogin

import (
	"context"
	"testing"
)

func TestProvisionNativeLoginRejectsNilContext(t *testing.T) {
	var ctx context.Context
	if _, err := (&appstore{}).provisionNativeLogin(ctx, LoginInput{}, "", nil); err == nil {
		t.Error("nil context accepted")
	}
}
