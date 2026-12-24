package assets

import (
	"context"
	"testing"
)

func TestOpenRemoteStoreCacheRejectsNilContext(t *testing.T) {
	var ctx context.Context
	if _, err := OpenRemoteStoreCache(ctx); err == nil {
		t.Error("nil context accepted")
	}
}
