//go:build ios

package unicornruntime

import (
	"context"
	"testing"
)

func TestOpenLibraryHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Open(ctx, ""); err == nil {
		t.Error("canceled context accepted")
	}
}
