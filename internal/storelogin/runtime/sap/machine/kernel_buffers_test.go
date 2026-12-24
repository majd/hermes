package machine

import "testing"

func TestValidIOAESRange(t *testing.T) {
	if !validIOAESRange(0, 4, 0, 4, 4) || validIOAESRange(1, 4, 0, 4, 4) {
		t.Error("AES range validation failed")
	}
}
