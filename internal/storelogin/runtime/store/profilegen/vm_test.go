package profilegen

import (
	"context"
	"testing"
)

func TestNewBootstrapVMRejectsNilContext(t *testing.T) {
	var ctx context.Context
	if _, err := newBootstrapVM(ctx, nil); err == nil {
		t.Error("nil context accepted")
	}
}

func TestBootstrapRegion(t *testing.T) {
	contains := func(base, size uint64) bool { return base >= 0x3000 && base+size <= 0x20000 }
	for _, tt := range []struct{ page, base, size uint64 }{
		{0x3000, 0x3000, 0x1000},
		{0x5000, 0x4000, 0x4000},
		{0x10000, 0x10000, 0x10000},
		{0x1f000, 0x10000, 0x10000},
	} {
		if base, size := bootstrapRegion(tt.page, contains); base != tt.base || size != tt.size {
			t.Fatalf("page %#x mapped to %#x with size %#x", tt.page, base, size)
		}
	}
}
