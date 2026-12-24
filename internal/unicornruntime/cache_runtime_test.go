//go:build !ios

package unicornruntime

import (
	"context"
	"testing"
)

func TestCachedRuntimePathsHonorsCancellation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := cachedRuntimePaths(ctx); err == nil {
		t.Error("canceled context accepted")
	}
}
