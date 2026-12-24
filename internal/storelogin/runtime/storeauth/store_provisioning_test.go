package storeauth

import (
	"context"
	"testing"
)

func TestProvisionStoreAnisetteRejectsNilClient(t *testing.T) {
	if _, err := ProvisionStoreAnisette(context.Background(), nil, nil, "", "", "", "", nil, nil); err == nil {
		t.Error("nil client accepted")
	}
}
