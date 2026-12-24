package machineruntime

import (
	"context"
	"testing"
)

func TestRuntimeHelpers(t *testing.T) {
	var ctx context.Context
	if err := ValidateContext(ctx); err == nil {
		t.Error("nil context accepted")
	}
	if err := ValidateContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	block, err := HardwareBlock([]byte{1, 2, 3})
	if err != nil || len(block) != 24 || block[0] != 3 {
		t.Fatalf("HardwareBlock() = %v, %v", block, err)
	}
	if got := Align(17, 16); got != 32 {
		t.Fatalf("Align() = %d", got)
	}
}
