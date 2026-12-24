package storeauth

import (
	"context"
	"testing"
)

func TestStoreAMDHeadersRejectsNilContext(t *testing.T) {
	var ctx context.Context
	if _, _, err := StoreAMDHeaders(ctx, nil, "", nil); err == nil {
		t.Error("nil context accepted")
	}
}
