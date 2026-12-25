package profilegen

import (
	"encoding/binary"
	"testing"
)

func TestClassNamePreservesObjCName(t *testing.T) {
	if got := className("NSObject"); got != "NSObject" {
		t.Fatal(got)
	}
}

func TestRelativeMethodSelectors(t *testing.T) {
	page := make([]byte, 4096)
	s := source{pages: map[uint64][]byte{0x1000: page}, selectorBase: 0x8000}
	binary.LittleEndian.PutUint64(page, 0x1234)
	for _, tt := range []struct {
		flags, offset uint32
		want          uint64
	}{
		{0x80000000, 0xfffffff8, 0x1234}, // Pointer eight bytes before the entry.
		{0xc0000000, 0x3000, 0xb000},     // Direct offset with no pointer in the cache.
	} {
		binary.LittleEndian.PutUint32(page[8:], tt.offset)
		if got, _, _ := s.methodEntry(0x1008, tt.flags); got != tt.want {
			t.Fatalf("flags %#x: selector %#x, want %#x", tt.flags, got, tt.want)
		}
	}
}
