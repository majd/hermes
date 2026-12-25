//go:build !ios

package unicornruntime

import (
	"context"
	"errors"
	"testing"
)

func TestCachedRuntimePathsHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := cachedRuntimePaths(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cachedRuntimePaths returned %v, want context.Canceled", err)
	}
}
