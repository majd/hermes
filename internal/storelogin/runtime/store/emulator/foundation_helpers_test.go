package emulator

import "testing"

func TestFormatWidth(t *testing.T) {
	if width, next := formatWidth("%08x", 1); width != "08" || next != 3 {
		t.Fatalf("%q %d", width, next)
	}
}
