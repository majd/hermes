package machimage

import (
	"bytes"
	"testing"
)

func TestWithoutPointerAuthenticationPreservesNOP(t *testing.T) {
	const nop = uint32(0xd503201f)
	if got := WithoutPointerAuthentication(nop); got != nop {
		t.Fatalf("instruction = %#x", got)
	}
}

func TestARM64SlicePreservesSelectionAndAliasing(t *testing.T) {
	fat := []byte{0xca, 0xfe, 0xba, 0xbe, 0, 0, 0, 1, 1, 0, 0, 12, 0, 0, 0, 2, 0, 0, 0, 28, 0, 0, 0, 4, 0, 0, 0, 0, 1, 2, 3, 4}
	for _, tc := range []struct {
		input        []byte
		offset, size int
		fail         bool
	}{
		{nil, 0, 0, false}, {fat[28:], 0, 4, false}, {fat, 28, 4, false},
		{fat[:7], 0, 0, true}, {fat[:8], 0, 0, true}, {fat[:31], 0, 0, true},
	} {
		got, err := ARM64Slice(tc.input)
		if (err != nil) != tc.fail || !bytes.Equal(got, tc.input[tc.offset:tc.offset+tc.size]) {
			t.Fatalf("ARM64Slice(%x) = %x, %v", tc.input, got, err)
		}
		if len(got) != 0 && &got[0] != &tc.input[tc.offset] {
			t.Fatal("slice no longer aliases input")
		}
	}
}
