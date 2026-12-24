package emulator

import "testing"

func TestBoolValue(t *testing.T) {
	if boolValue(true) != 1 || boolValue(false) != 0 {
		t.Error("bool encoding failed")
	}
}
