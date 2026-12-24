package fairplayiokit

import "testing"

func TestZeroHardwareAESRejectsInvalidInput(t *testing.T) {
	if _, _, err := newZeroHardwareAES().performAES(nil, nil, 0, nil); err == nil {
		t.Error("invalid AES input accepted")
	}
}
