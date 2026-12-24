package profilegen

import "testing"

func TestADRPKeepsPageAlignment(t *testing.T) {
	if got := adrp(0x90000000, 0x1234); got&0xfff != 0 {
		t.Fatalf("address = %#x", got)
	}
}
