//go:build (darwin && !ios) || linux

package unicornruntime

import (
	"context"
	"testing"
)

func TestOpenLibraryHonorsCancellation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Open(ctx, ""); err == nil {
		t.Error("canceled context accepted")
	}
}

func TestOpenLibraryOverrideHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Open(ctx, t.TempDir()); err == nil || err.Error() != "load Unicorn library: context canceled" {
		t.Fatalf("override must bypass the cache and honor cancellation: %v", err)
	}
}
