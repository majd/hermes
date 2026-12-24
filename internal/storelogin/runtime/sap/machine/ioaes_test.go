package machine

import "testing"

func TestEmulateIOAESRejectsInvalidInput(t *testing.T) {
	if _, _, err := emulateIOAES(nil, nil, 0, nil); err == nil {
		t.Error("invalid AES input accepted")
	}
}
