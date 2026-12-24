package fairplay

import "testing"

func TestUniversalEncryptedRange(t *testing.T) {
	slice := machoSlice{offset: 0x1000, size: 0x3000, layout: machoLayout{cryptOffset: 0x1000, cryptSize: 0x1000}}
	if start, end, ok := universalEncryptedRange(slice, 0x1000); !ok || start != 0x2000 || end != 0x3000 {
		t.Fatalf("%#x %#x %v", start, end, ok)
	}
}
