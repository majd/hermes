package unicorn

import (
	"context"
	"testing"
)

func TestOpenLibraryHonorsCancellation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := openLibrary(ctx); err == nil {
		t.Error("canceled context accepted")
	}
}
